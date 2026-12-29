package meshse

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

var MeshsewingmachineCommand = &clikit.Command{
	Name:    "meshsewingmachine",
	Summary: "Generate procedural vintage Singer treadle, tabletop, modern electric, industrial Juki, tailor table, and serger sewing machine GLBs",
	Define:  mswgSewDefine,
}

const (
	mswgDefaultPreset = "treadle"
	mswgDefaultScale  = 1.0
	mswgDefaultCloth  = true
	mswgDefaultSpools = 2
	mswgDefaultSeed   = int64(1)

	mswgMinSpools = 1
	mswgMaxSpools = 6
)

type mswgOptions struct {
	Preset string
	Scale  float64
	Cloth  bool
	Spools int
	Finish string
	Seed   int64
}

type mswgReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Cloth     bool       `json:"cloth"`
	Spools    int        `json:"spools"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswgSewResult struct {
	clikit.Result
	mswgReport
}

func mswgSewDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		cloth   bool
		spools  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mswgDefaultPreset, "sewing machine `style`: treadle, vintage, modern, industrial, tailor, or serger")
	fs.Float64Var(&scale, "scale", mswgDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&cloth, "cloth", mswgDefaultCloth, "include draped fabric swatch feeding under the presser foot")
	fs.IntVar(&spools, "spools", mswgDefaultSpools, "number of colorful thread `spools` or cones (1..6)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: blackgold, white, mint, industrial, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mswgDefaultSeed, "deterministic PRNG `seed` for cloth drape and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sewingmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sewingmachine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "treadle", "vintage", "modern", "industrial", "tailor", "serger":
		default:
			return clikit.Usagef("-style must be treadle, vintage, modern, industrial, tailor, or serger, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if !visited["spools"] {
			switch preset {
			case "serger", "tailor":
				spools = 4
			case "industrial":
				spools = 3
			default:
				spools = mswgDefaultSpools
			}
		}
		if spools < mswgMinSpools || spools > mswgMaxSpools {
			return clikit.Usagef("-spools must be in [%d, %d], got %d", mswgMinSpools, mswgMaxSpools, spools)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "blackgold", "white", "mint", "industrial", "weathered":
			default:
				return clikit.Usagef("-finish must be blackgold, white, mint, industrial, or weathered, got %q", finish)
			}
		}

		opts := mswgOptions{
			Preset: preset,
			Scale:  scale,
			Cloth:  cloth,
			Spools: spools,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mswgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswgSewResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsewingmachine"},
			mswgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, cloth=%t, spools=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Cloth, rep.Spools, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mswgRNG struct {
	state uint64
}

func mswgNewRNG(seed int64) *mswgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mswgRNG{state: s}
}

func (r *mswgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mswgRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mswgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mswgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mswgParts struct {
	head    *mswgSubmesh
	trim    *mswgSubmesh
	chrome  *mswgSubmesh
	wood    *mswgSubmesh
	iron    *mswgSubmesh
	leather *mswgSubmesh
	spoolA  *mswgSubmesh
	spoolB  *mswgSubmesh
	fabric  *mswgSubmesh
}

type mswgMaterialSet struct {
	head    scenemodel.Material
	trim    scenemodel.Material
	chrome  scenemodel.Material
	wood    scenemodel.Material
	iron    scenemodel.Material
	leather scenemodel.Material
	spoolA  scenemodel.Material
	spoolB  scenemodel.Material
	fabric  scenemodel.Material
}

func mswgDefaultFinishForPreset(preset string) string {
	switch preset {
	case "modern", "serger":
		return "white"
	case "industrial":
		return "industrial"
	default:
		return "blackgold"
	}
}

func mswgNormalizeOptions(opts mswgOptions) (mswgOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mswgDefaultPreset
	}
	switch preset {
	case "treadle", "vintage", "modern", "industrial", "tailor", "serger":
	default:
		return mswgOptions{}, fmt.Errorf("gen mesh sewingmachine: unknown style %q", opts.Preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mswgDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mswgOptions{}, fmt.Errorf("gen mesh sewingmachine: scale must be finite and > 0, got %v", opts.Scale)
	}

	spools := opts.Spools
	if spools == 0 {
		spools = mswgDefaultSpools
	}
	if spools < mswgMinSpools || spools > mswgMaxSpools {
		return mswgOptions{}, fmt.Errorf("gen mesh sewingmachine: spools must be in [%d, %d], got %d", mswgMinSpools, mswgMaxSpools, opts.Spools)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mswgDefaultFinishForPreset(preset)
	}
	switch finish {
	case "blackgold", "white", "mint", "industrial", "weathered":
	default:
		return mswgOptions{}, fmt.Errorf("gen mesh sewingmachine: unknown finish %q", opts.Finish)
	}

	return mswgOptions{
		Preset: preset,
		Scale:  scale,
		Cloth:  opts.Cloth,
		Spools: spools,
		Finish: finish,
		Seed:   opts.Seed,
	}, nil
}

func mswgBuildMaterials(cfg mswgOptions) mswgMaterialSet {
	// Default: glossy lacquered black cast-iron with burnished gold filigree.
	headColor := math3d.Vec4{X: 0.022, Y: 0.023, Z: 0.026, W: 1.0}
	headRough := float32(0.16)
	headMetal := float32(0.28)
	headCoat := float32(0.85)

	trimColor := math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.16, W: 1.0}
	trimRough := float32(0.26)
	trimMetal := float32(0.88)

	chromeColor := math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0}
	chromeRough := float32(0.12)
	chromeMetal := float32(0.95)

	woodColor := math3d.Vec4{X: 0.22, Y: 0.11, Z: 0.055, W: 1.0}
	woodRough := float32(0.38)
	woodCoat := float32(0.35)

	ironColor := math3d.Vec4{X: 0.045, Y: 0.048, Z: 0.052, W: 1.0}
	ironRough := float32(0.46)
	ironMetal := float32(0.78)

	leatherColor := math3d.Vec4{X: 0.18, Y: 0.09, Z: 0.045, W: 1.0}
	leatherRough := float32(0.62)

	spoolAColor := math3d.Vec4{X: 0.68, Y: 0.06, Z: 0.08, W: 1.0}
	spoolBColor := math3d.Vec4{X: 0.12, Y: 0.34, Z: 0.62, W: 1.0}
	fabricColor := math3d.Vec4{X: 0.64, Y: 0.16, Z: 0.19, W: 1.0}

	switch cfg.Preset {
	case "vintage":
		woodColor = math3d.Vec4{X: 0.34, Y: 0.19, Z: 0.085, W: 1.0}
		fabricColor = math3d.Vec4{X: 0.78, Y: 0.70, Z: 0.56, W: 1.0}
	case "modern":
		woodColor = math3d.Vec4{X: 0.42, Y: 0.29, Z: 0.17, W: 1.0}
		leatherColor = math3d.Vec4{X: 0.06, Y: 0.065, Z: 0.075, W: 1.0}
		fabricColor = math3d.Vec4{X: 0.14, Y: 0.46, Z: 0.52, W: 1.0}
	case "industrial":
		woodColor = math3d.Vec4{X: 0.66, Y: 0.62, Z: 0.54, W: 1.0}
		woodRough = 0.30
		ironColor = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.28, W: 1.0}
		leatherColor = math3d.Vec4{X: 0.05, Y: 0.055, Z: 0.06, W: 1.0}
		fabricColor = math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.38, W: 1.0}
	case "tailor":
		woodColor = math3d.Vec4{X: 0.30, Y: 0.17, Z: 0.08, W: 1.0}
		fabricColor = math3d.Vec4{X: 0.16, Y: 0.36, Z: 0.24, W: 1.0}
	case "serger":
		leatherColor = math3d.Vec4{X: 0.055, Y: 0.06, Z: 0.065, W: 1.0}
		fabricColor = math3d.Vec4{X: 0.58, Y: 0.22, Z: 0.40, W: 1.0}
	}

	switch cfg.Finish {
	case "white":
		headColor = math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.85, W: 1.0}
		headRough = 0.22
		headMetal = 0.04
		headCoat = 0.45
		trimColor = math3d.Vec4{X: 0.07, Y: 0.46, Z: 0.48, W: 1.0}
		trimRough = 0.32
		trimMetal = 0.10
		chromeRough = 0.16
	case "mint":
		headColor = math3d.Vec4{X: 0.42, Y: 0.72, Z: 0.60, W: 1.0}
		headRough = 0.20
		headMetal = 0.12
		headCoat = 0.72
		trimColor = math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.74, W: 1.0}
		trimRough = 0.26
		trimMetal = 0.15
	case "industrial":
		headColor = math3d.Vec4{X: 0.74, Y: 0.75, Z: 0.73, W: 1.0}
		headRough = 0.32
		headMetal = 0.22
		headCoat = 0.25
		trimColor = math3d.Vec4{X: 0.14, Y: 0.32, Z: 0.56, W: 1.0}
		trimRough = 0.35
		trimMetal = 0.25
		chromeRough = 0.20
		chromeMetal = 0.90
	case "weathered":
		headColor = math3d.Vec4{X: 0.075, Y: 0.072, Z: 0.068, W: 1.0}
		headRough = 0.62
		headMetal = 0.42
		headCoat = 0.05
		trimColor = math3d.Vec4{X: 0.50, Y: 0.38, Z: 0.16, W: 1.0}
		trimRough = 0.52
		trimMetal = 0.72
		chromeColor = math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.58, W: 1.0}
		chromeRough = 0.38
		chromeMetal = 0.82
		woodColor = math3d.Vec4{X: 0.16, Y: 0.10, Z: 0.06, W: 1.0}
		woodRough = 0.68
		woodCoat = 0.0
		ironRough = 0.72
	}

	return mswgMaterialSet{
		head: scenemodel.Material{
			Name:               "sewing_head",
			BaseColor:          headColor,
			Roughness:          headRough,
			Metallic:           headMetal,
			Clearcoat:          headCoat,
			ClearcoatRoughness: 0.10,
		},
		trim: scenemodel.Material{
			Name:      "sewing_trim",
			BaseColor: trimColor,
			Roughness: trimRough,
			Metallic:  trimMetal,
		},
		chrome: scenemodel.Material{
			Name:      "sewing_chrome",
			BaseColor: chromeColor,
			Roughness: chromeRough,
			Metallic:  chromeMetal,
		},
		wood: scenemodel.Material{
			Name:               "sewing_wood",
			BaseColor:          woodColor,
			Roughness:          woodRough,
			Metallic:           0.0,
			Clearcoat:          woodCoat,
			ClearcoatRoughness: 0.18,
		},
		iron: scenemodel.Material{
			Name:      "sewing_iron",
			BaseColor: ironColor,
			Roughness: ironRough,
			Metallic:  ironMetal,
		},
		leather: scenemodel.Material{
			Name:      "sewing_leather",
			BaseColor: leatherColor,
			Roughness: leatherRough,
			Metallic:  0.04,
		},
		spoolA: scenemodel.Material{
			Name:      "sewing_spool_primary",
			BaseColor: spoolAColor,
			Roughness: 0.74,
			Metallic:  0.0,
		},
		spoolB: scenemodel.Material{
			Name:      "sewing_spool_secondary",
			BaseColor: spoolBColor,
			Roughness: 0.74,
			Metallic:  0.0,
		},
		fabric: scenemodel.Material{
			Name:        "sewing_fabric",
			BaseColor:   fabricColor,
			Roughness:   0.86,
			Metallic:    0.0,
			DoubleSided: true,
		},
	}
}

func mswgBuild(opts mswgOptions) (*scenemodel.Built, mswgReport, error) {
	cfg, err := mswgNormalizeOptions(opts)
	if err != nil {
		return nil, mswgReport{}, err
	}

	rng := mswgNewRNG(cfg.Seed)
	mp := &mswgParts{
		head:    &mswgSubmesh{},
		trim:    &mswgSubmesh{},
		chrome:  &mswgSubmesh{},
		wood:    &mswgSubmesh{},
		iron:    &mswgSubmesh{},
		leather: &mswgSubmesh{},
		spoolA:  &mswgSubmesh{},
		spoolB:  &mswgSubmesh{},
		fabric:  &mswgSubmesh{},
	}

	switch cfg.Preset {
	case "treadle":
		mswgBuildTreadle(cfg, rng, mp)
	case "vintage":
		mswgBuildVintage(cfg, rng, mp)
	case "modern":
		mswgBuildModern(cfg, rng, mp)
	case "industrial":
		mswgBuildIndustrial(cfg, rng, mp)
	case "tailor":
		mswgBuildTailor(cfg, rng, mp)
	case "serger":
		mswgBuildSerger(cfg, rng, mp)
	}

	allSubs := []*mswgSubmesh{
		mp.head, mp.trim, mp.chrome, mp.wood, mp.iron,
		mp.leather, mp.spoolA, mp.spoolB, mp.fabric,
	}

	// Apply uniform scale.
	if math.Abs(cfg.Scale-1.0) > 1e-9 {
		sf := float32(cfg.Scale)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X *= sf
				sm.positions[i].Y *= sf
				sm.positions[i].Z *= sf
			}
		}
	}

	// Ground cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mswgBuildMaterials(cfg)
	type subEntry struct {
		sub *mswgSubmesh
		mat scenemodel.Material
	}
	entries := []subEntry{
		{mp.head, mats.head},
		{mp.trim, mats.trim},
		{mp.chrome, mats.chrome},
		{mp.wood, mats.wood},
		{mp.iron, mats.iron},
		{mp.leather, mats.leather},
		{mp.spoolA, mats.spoolA},
		{mp.spoolB, mats.spoolB},
		{mp.fabric, mats.fabric},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sewingmachine")
	if err := root.AddChild(node); err != nil {
		return nil, mswgReport{}, fmt.Errorf("gen mesh sewingmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sewingmachine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sewingmachine",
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

	rep := mswgReport{
		Preset:    cfg.Preset,
		Finish:    cfg.Finish,
		Scale:     cfg.Scale,
		Cloth:     cfg.Cloth,
		Spools:    cfg.Spools,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mswgCleanVec3(bMin),
		BoundsMax: mswgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mswgWriteGLB(outPath string, opts mswgOptions) (mswgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mswgReport{}, errors.New("gen mesh sewingmachine: output path is required")
	}
	built, rep, err := mswgBuild(opts)
	if err != nil {
		return mswgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mswgReport{}, fmt.Errorf("gen mesh sewingmachine: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mswgReport{}, fmt.Errorf("gen mesh sewingmachine: mkdir: %w", err)
	}
	if err := mswgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mswgReport{}, fmt.Errorf("gen mesh sewingmachine: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mswgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsewingmachine-*.tmp")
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

func mswgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

func mswgBuildTreadle(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	const tableY = 0.76
	const topThick = 0.032

	// Walnut tabletop with hinged drop-leaf extension on the left (-X).
	mswgAddBox(mp.wood, 0.0, tableY-topThick*0.5, 0.0, 0.88, topThick, 0.46)
	// Decorative beveled molding rail under the tabletop.
	mswgAddBox(mp.wood, 0.0, tableY-topThick-0.014, 0.0, 0.84, 0.028, 0.42)
	// Hinged drop-leaf extension folded outward on the left.
	mswgAddBox(mp.wood, -0.57, tableY-topThick*0.5, 0.0, 0.24, topThick*0.92, 0.44)
	// Brass drop-leaf hinges.
	mswgAddBox(mp.trim, -0.445, tableY-topThick*0.5, -0.14, 0.024, 0.012, 0.035)
	mswgAddBox(mp.trim, -0.445, tableY-topThick*0.5, 0.14, 0.024, 0.012, 0.035)
	// Swing-out wooden leaf support bracket underneath.
	mswgAddRotBox(mp.wood, -0.47, tableY-topThick-0.04, 0.0, 0.18, 0.024, 0.024, 0, 0, 0.26)

	// Side storage drawer cabinets (2 stacked drawers on each side).
	for _, side := range []float64{-1, 1} {
		dx := side * 0.35
		mswgAddBox(mp.wood, dx, tableY-topThick-0.12, 0.0, 0.15, 0.21, 0.38)
		for row := 0; row < 2; row++ {
			dy := tableY - topThick - 0.065 - float64(row)*0.10
			mswgAddBox(mp.wood, dx, dy, 0.195, 0.135, 0.082, 0.016)
			mswgAddSphere(mp.trim, dx, dy, 0.212, 0.010, 0.010, 0.008, 8, 12)
		}
	}

	// Ornate cast-iron A-frame treadle side legs at x = +/- 0.34.
	for _, side := range []float64{-1, 1} {
		lx := side * 0.34
		// Foot pads on Y = 0.
		mswgAddBox(mp.iron, lx, 0.012, -0.19, 0.044, 0.024, 0.06)
		mswgAddBox(mp.iron, lx, 0.012, 0.19, 0.044, 0.024, 0.06)
		// Splayed front and rear legs rising to tabletop.
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.02, Z: -0.19}, math3d.Vec3{X: float32(lx), Y: float32(tableY - topThick), Z: -0.14}, 0.015, 0.013, 10)
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.02, Z: 0.19}, math3d.Vec3{X: float32(lx), Y: float32(tableY - topThick), Z: 0.14}, 0.015, 0.013, 10)
		// Horizontal side bars.
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.12, Z: -0.18}, math3d.Vec3{X: float32(lx), Y: 0.12, Z: 0.18}, 0.011, 0.011, 10)
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.42, Z: -0.16}, math3d.Vec3{X: float32(lx), Y: 0.42, Z: 0.16}, 0.010, 0.010, 10)
		// Ornate lattice X-scrolls inside each side standard.
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.12, Z: -0.17}, math3d.Vec3{X: float32(lx), Y: 0.42, Z: 0.15}, 0.008, 0.008, 8)
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.12, Z: 0.17}, math3d.Vec3{X: float32(lx), Y: 0.42, Z: -0.15}, 0.008, 0.008, 8)
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.42, Z: -0.15}, math3d.Vec3{X: float32(lx), Y: 0.68, Z: 0.13}, 0.007, 0.007, 8)
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(lx), Y: 0.42, Z: 0.15}, math3d.Vec3{X: float32(lx), Y: 0.68, Z: -0.13}, 0.007, 0.007, 8)
		// Central cast-iron medallion ring in the lattice.
		mswgAddTorusX(mp.iron, lx, 0.27, 0.0, 0.055, 0.009, 18, 8)
	}

	// Cross-frame braces linking left and right standards.
	mswgAddCylX(mp.iron, -0.34, 0.34, 0.12, 0.0, 0.011, 0.011, 12)
	mswgAddCylX(mp.iron, -0.34, 0.34, 0.44, -0.14, 0.010, 0.010, 12)
	// Rear decorative cast-iron lattice arch.
	mswgAddTube(mp.iron, math3d.Vec3{X: -0.33, Y: 0.12, Z: -0.15}, math3d.Vec3{X: 0.0, Y: 0.44, Z: -0.14}, 0.009, 0.009, 8)
	mswgAddTube(mp.iron, math3d.Vec3{X: 0.33, Y: 0.12, Z: -0.15}, math3d.Vec3{X: 0.0, Y: 0.44, Z: -0.14}, 0.009, 0.009, 8)

	// Rocking foot treadle pedal with lattice grille ribs.
	pedalTilt := -0.20 + rng.rangeF(-0.04, 0.04)
	mswgAddRotBox(mp.iron, -0.02, 0.125, 0.02, 0.30, 0.014, 0.22, pedalTilt, 0, 0)
	for i := -3; i <= 3; i++ {
		rx := -0.02 + float64(i)*0.038
		mswgAddRotBox(mp.trim, rx, 0.133, 0.02, 0.008, 0.005, 0.18, pedalTilt, 0, 0)
	}

	// Spoked cast-iron flywheel on the right side.
	fwX, fwY, fwZ := 0.24, 0.31, -0.02
	fwR := 0.165
	mswgAddTorusX(mp.iron, fwX, fwY, fwZ, fwR, 0.013, 28, 10)
	mswgAddCylX(mp.iron, fwX-0.018, fwX+0.018, fwY, fwZ, 0.024, 0.024, 14)
	for i := 0; i < 5; i++ {
		ang := float64(i) * 2.0 * math.Pi / 5.0
		p1 := math3d.Vec3{
			X: float32(fwX),
			Y: float32(fwY + math.Cos(ang)*fwR),
			Z: float32(fwZ + math.Sin(ang)*fwR),
		}
		mswgAddTube(mp.iron, math3d.Vec3{X: float32(fwX), Y: float32(fwY), Z: float32(fwZ)}, p1, 0.009, 0.007, 8)
	}
	// Pitman connecting rod from treadle pedal corner to flywheel crank pin.
	mswgAddTube(mp.iron, math3d.Vec3{X: 0.13, Y: 0.13, Z: 0.06}, math3d.Vec3{X: float32(fwX - 0.02), Y: float32(fwY - 0.06), Z: float32(fwZ + 0.05)}, 0.008, 0.008, 8)

	// Singer sewing machine head mounted on the walnut tabletop.
	mswgAddClassicHead(mp, 0.0, tableY, -0.02, false)

	// Leather drive belt looping from the lower flywheel up to the handwheel pulley.
	hwX, hwY, hwZ := 0.215, tableY+0.155, -0.02
	mswgAddTube(mp.leather, math3d.Vec3{X: float32(fwX), Y: float32(fwY), Z: float32(fwZ - fwR + 0.01)}, math3d.Vec3{X: float32(hwX), Y: float32(hwY), Z: float32(hwZ - 0.058)}, 0.0045, 0.0045, 8)
	mswgAddTube(mp.leather, math3d.Vec3{X: float32(fwX), Y: float32(fwY), Z: float32(fwZ + fwR - 0.01)}, math3d.Vec3{X: float32(hwX), Y: float32(hwY), Z: float32(hwZ + 0.058)}, 0.0045, 0.0045, 8)

	// Thread spools: first on the top spool pin, extras arranged neatly on the tabletop.
	mswgAddThreadSpool(mp, 0.10, tableY+0.228, -0.045, 0.015, 0.042, 0)
	for i := 1; i < cfg.Spools; i++ {
		sx := 0.28 + float64((i-1)%2)*0.055
		sz := 0.09 + float64((i-1)/2)*0.055
		mswgAddThreadSpool(mp, sx, tableY, sz, 0.016, 0.044, i)
	}

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.24, -0.03, -0.08, 0.28, tableY+0.029, tableY, rng)
	}
}

func mswgBuildVintage(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	const baseH = 0.072

	// Four small rubber feet on Y = 0.
	for _, sx := range []float64{-0.21, 0.21} {
		for _, sz := range []float64{-0.095, 0.095} {
			mswgAddCylY(mp.leather, sx, 0.0, 0.012, sz, 0.014, 0.016, 12)
		}
	}

	// Beveled oak box base with stepped lower plinth and upper molding.
	mswgAddBox(mp.wood, 0.0, 0.012+0.014, 0.0, 0.50, 0.028, 0.24)
	mswgAddBox(mp.wood, 0.0, 0.012+0.048, 0.0, 0.47, 0.044, 0.215)
	// Brass latch clasp on the front of the oak base.
	mswgAddBox(mp.trim, 0.0, 0.046, 0.112, 0.034, 0.022, 0.010)
	mswgAddCylZ(mp.chrome, 0.0, 0.046, 0.115, 0.121, 0.004, 0.004, 10)

	// Glossy black cast-iron hand-crank sewing machine head.
	mswgAddClassicHead(mp, 0.0, 0.012+baseH, 0.0, true)

	// Thread spools: first on the spool pin, extras lined beside the oak box.
	mswgAddThreadSpool(mp, 0.10, 0.012+baseH+0.228, -0.025, 0.015, 0.042, 0)
	for i := 1; i < cfg.Spools; i++ {
		sx := -0.29 - float64((i-1)%2)*0.048
		sz := -0.06 + float64((i-1)/2)*0.052
		mswgAddThreadSpool(mp, sx, 0.0, sz, 0.016, 0.044, i)
	}

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.23, -0.03, -0.06, 0.19, 0.012+baseH+0.029, 0.012+baseH, rng)
	}
}

func mswgBuildModern(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	// Rubber feet.
	for _, sx := range []float64{-0.17, 0.17} {
		for _, sz := range []float64{-0.065, 0.065} {
			mswgAddCylY(mp.leather, sx, 0.0, 0.010, sz, 0.012, 0.013, 12)
		}
	}

	baseY := 0.010
	// Free-arm flat bed base.
	mswgAddBox(mp.head, 0.0, baseY+0.032, 0.0, 0.40, 0.064, 0.16)
	// Removable teal accent extension trim panel on the front bed.
	mswgAddBox(mp.trim, -0.05, baseY+0.032, 0.081, 0.22, 0.046, 0.008)

	// Right-side boxy-rounded pillar housing.
	mswgAddBox(mp.head, 0.135, baseY+0.165, 0.0, 0.13, 0.21, 0.155)
	// Horizontal upper arm bridging left.
	mswgAddBox(mp.head, -0.02, baseY+0.238, 0.0, 0.26, 0.082, 0.145)
	// Left head nose overhanging the needle plate.
	mswgAddBox(mp.head, -0.145, baseY+0.205, 0.0, 0.09, 0.145, 0.135)
	// Top recessed carry handle.
	mswgAddTube(mp.head, math3d.Vec3{X: -0.06, Y: float32(baseY + 0.285), Z: 0.0}, math3d.Vec3{X: 0.08, Y: float32(baseY + 0.285), Z: 0.0}, 0.010, 0.010, 10)
	mswgAddCylY(mp.head, -0.06, baseY+0.275, baseY+0.292, 0.0, 0.009, 0.009, 10)
	mswgAddCylY(mp.head, 0.08, baseY+0.275, baseY+0.292, 0.0, 0.009, 0.009, 10)

	// Teal front control panel bezel + stitch selector dial + tension dial.
	mswgAddBox(mp.trim, 0.135, baseY+0.168, 0.079, 0.105, 0.14, 0.008)
	// Stitch selector dial (large lower knob).
	mswgAddCylZ(mp.head, 0.135, baseY+0.135, 0.082, 0.102, 0.024, 0.021, 18)
	mswgAddBox(mp.trim, 0.135, baseY+0.135, 0.103, 0.036, 0.007, 0.005)
	// Stitch length & width dials.
	mswgAddCylZ(mp.chrome, 0.112, baseY+0.205, 0.082, 0.096, 0.013, 0.012, 16)
	mswgAddCylZ(mp.chrome, 0.158, baseY+0.205, 0.082, 0.096, 0.013, 0.012, 16)
	// Reverse stitch lever button.
	mswgAddBox(mp.trim, 0.075, baseY+0.145, 0.078, 0.022, 0.032, 0.012)
	// Recessed thread tension dial on left front arm.
	mswgAddCylZ(mp.chrome, -0.085, baseY+0.235, 0.070, 0.084, 0.014, 0.013, 16)

	// Right-side recessed handwheel.
	mswgAddCylX(mp.head, 0.200, 0.235, baseY+0.195, 0.0, 0.044, 0.040, 20)
	mswgAddCylX(mp.chrome, 0.235, 0.244, baseY+0.195, 0.0, 0.018, 0.018, 16)

	// Chrome needle plate, presser foot, and needle bar.
	mswgAddBox(mp.chrome, -0.145, baseY+0.066, 0.0, 0.082, 0.005, 0.075)
	mswgAddCylY(mp.chrome, -0.145, baseY+0.092, baseY+0.145, 0.0, 0.005, 0.005, 10)
	mswgAddCylY(mp.chrome, -0.145, baseY+0.068, baseY+0.095, 0.0, 0.0016, 0.0010, 8)
	mswgAddBox(mp.chrome, -0.145, baseY+0.072, 0.006, 0.018, 0.005, 0.032)

	// Electric foot pedal + curved dark cord on the front-right.
	pedX, pedZ := 0.30, 0.11
	mswgAddBox(mp.iron, pedX, 0.014, pedZ, 0.095, 0.028, 0.135)
	mswgAddRotBox(mp.leather, pedX, 0.034, pedZ+0.005, 0.086, 0.012, 0.12, -0.16, 0, 0)
	mswgAddTube(mp.leather, math3d.Vec3{X: 0.20, Y: float32(baseY + 0.04), Z: 0.02}, math3d.Vec3{X: 0.26, Y: 0.012, Z: 0.03}, 0.004, 0.004, 8)
	mswgAddTube(mp.leather, math3d.Vec3{X: 0.26, Y: 0.012, Z: 0.03}, math3d.Vec3{X: float32(pedX), Y: 0.016, Z: float32(pedZ - 0.065)}, 0.004, 0.004, 8)

	// Thread spools: up to 2 on top spool pins, remaining neatly beside the machine.
	mswgAddCylY(mp.chrome, 0.11, baseY+0.278, baseY+0.335, -0.02, 0.003, 0.003, 8)
	mswgAddThreadSpool(mp, 0.11, baseY+0.280, -0.02, 0.015, 0.042, 0)
	if cfg.Spools >= 2 {
		mswgAddCylY(mp.chrome, 0.155, baseY+0.278, baseY+0.335, -0.02, 0.003, 0.003, 8)
		mswgAddThreadSpool(mp, 0.155, baseY+0.280, -0.02, 0.015, 0.042, 1)
	}
	for i := 2; i < cfg.Spools; i++ {
		sx := -0.25 - float64((i-2)%2)*0.048
		sz := -0.04 + float64((i-2)/2)*0.052
		mswgAddThreadSpool(mp, sx, 0.0, sz, 0.015, 0.042, i)
	}

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.22, -0.06, -0.05, 0.16, baseY+0.069, baseY, rng)
	}
}

func mswgBuildIndustrial(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	const tableY = 0.78
	const topThick = 0.044

	// Heavy laminated industrial tabletop.
	mswgAddBox(mp.wood, 0.0, tableY-topThick*0.5, 0.0, 1.18, topThick, 0.56)
	// Edge banding trim around tabletop.
	mswgAddBox(mp.iron, 0.0, tableY-topThick*0.5, 0.282, 1.18, topThick, 0.006)
	mswgAddBox(mp.iron, 0.0, tableY-topThick*0.5, -0.282, 1.18, topThick, 0.006)

	// Tubular steel H-frame legs.
	for _, side := range []float64{-1, 1} {
		lx := side * 0.49
		// Horizontal foot runner bar.
		mswgAddBox(mp.iron, lx, 0.022, 0.0, 0.044, 0.036, 0.50)
		// Rubber leveling feet.
		mswgAddCylY(mp.leather, lx, 0.0, 0.010, -0.22, 0.022, 0.022, 12)
		mswgAddCylY(mp.leather, lx, 0.0, 0.010, 0.22, 0.022, 0.022, 12)
		// Vertical steel column posts.
		mswgAddBox(mp.iron, lx, tableY*0.5, -0.16, 0.042, tableY-topThick, 0.042)
		mswgAddBox(mp.iron, lx, tableY*0.5, 0.16, 0.042, tableY-topThick, 0.042)
		// Top mounting bracket.
		mswgAddBox(mp.iron, lx, tableY-topThick-0.018, 0.0, 0.048, 0.032, 0.44)
	}
	// Rear horizontal stretcher & lower pedal pivot bar.
	mswgAddBox(mp.iron, 0.0, 0.28, -0.16, 0.98, 0.032, 0.032)
	mswgAddCylX(mp.iron, -0.49, 0.49, 0.10, 0.04, 0.012, 0.012, 12)

	// Large textured steel treadle foot pedal.
	mswgAddRotBox(mp.iron, 0.0, 0.115, 0.05, 0.36, 0.016, 0.22, -0.15, 0, 0)
	mswgAddRotBox(mp.leather, 0.0, 0.125, 0.05, 0.32, 0.006, 0.18, -0.15, 0, 0)

	// Under-table clutch motor + control switch box + knee-lifter lever.
	mswgAddCylX(mp.iron, 0.08, 0.30, 0.56, -0.06, 0.095, 0.095, 18)
	mswgAddBox(mp.iron, 0.19, 0.66, -0.06, 0.12, 0.08, 0.10)
	// Motor belt up to industrial head handwheel.
	mswgAddTube(mp.leather, math3d.Vec3{X: 0.26, Y: 0.56, Z: -0.14}, math3d.Vec3{X: 0.26, Y: float32(tableY + 0.15), Z: -0.08}, 0.005, 0.005, 8)
	mswgAddTube(mp.leather, math3d.Vec3{X: 0.26, Y: 0.56, Z: 0.02}, math3d.Vec3{X: 0.26, Y: float32(tableY + 0.15), Z: 0.04}, 0.005, 0.005, 8)
	// Knee-lifter rod and padded paddle.
	mswgAddCylY(mp.chrome, 0.09, 0.52, tableY-topThick, 0.16, 0.007, 0.007, 10)
	mswgAddBox(mp.leather, 0.09, 0.52, 0.18, 0.08, 0.09, 0.025)
	// Under-table drawer on the left.
	mswgAddBox(mp.iron, -0.34, tableY-topThick-0.065, 0.04, 0.18, 0.11, 0.36)
	mswgAddBox(mp.chrome, -0.34, tableY-topThick-0.065, 0.228, 0.06, 0.012, 0.012)

	// Heavy-duty industrial Juki lockstitch head set into the tabletop.
	mswgAddBox(mp.head, 0.0, tableY+0.012, -0.02, 0.48, 0.024, 0.19)
	// Thick cast pillar on the right.
	mswgAddBox(mp.head, 0.165, tableY+0.135, -0.02, 0.12, 0.22, 0.12)
	// Long horizontal arm.
	mswgAddBox(mp.head, -0.02, tableY+0.215, -0.02, 0.34, 0.085, 0.105)
	// Accent stripe badge along the horizontal arm.
	mswgAddBox(mp.trim, 0.01, tableY+0.218, 0.034, 0.22, 0.022, 0.006)
	// Left vertical needle housing.
	mswgAddBox(mp.head, -0.19, tableY+0.175, -0.02, 0.08, 0.165, 0.098)
	// Chrome oil sight glass dome on top.
	mswgAddSphere(mp.chrome, 0.06, tableY+0.262, -0.02, 0.014, 0.010, 0.014, 8, 12)
	// Stitch-length dial & reverse lever.
	mswgAddCylZ(mp.chrome, 0.165, tableY+0.135, 0.040, 0.066, 0.024, 0.022, 18)
	mswgAddRotBox(mp.chrome, 0.165, tableY+0.085, 0.055, 0.016, 0.048, 0.010, 0.25, 0, 0)
	// Heavy-duty handwheel + belt guard on the right.
	mswgAddCylX(mp.head, 0.225, 0.275, tableY+0.165, -0.02, 0.064, 0.060, 22)
	mswgAddCylX(mp.chrome, 0.275, 0.285, tableY+0.165, -0.02, 0.024, 0.024, 16)
	// Chrome stitch plate, needle bar, needle, presser foot.
	mswgAddBox(mp.chrome, -0.19, tableY+0.026, -0.02, 0.095, 0.006, 0.085)
	mswgAddCylY(mp.chrome, -0.19, tableY+0.055, tableY+0.105, -0.02, 0.0055, 0.0055, 10)
	mswgAddCylY(mp.chrome, -0.19, tableY+0.028, tableY+0.058, -0.02, 0.0018, 0.0010, 8)
	mswgAddBox(mp.chrome, -0.19, tableY+0.032, -0.014, 0.020, 0.006, 0.038)

	// Overhead thread-cone rack at back-right corner.
	rackX, rackZ := 0.45, -0.16
	mswgAddBox(mp.iron, rackX, tableY+0.010, rackZ, 0.22, 0.020, 0.16)
	mswgAddCylY(mp.chrome, rackX, tableY+0.020, tableY+0.72, rackZ, 0.008, 0.008, 12)
	mswgAddCylX(mp.chrome, rackX-0.11, rackX+0.11, tableY+0.70, rackZ, 0.005, 0.005, 10)
	for i := 0; i < cfg.Spools; i++ {
		cols := 3
		cx := rackX - 0.075 + float64(i%cols)*0.075
		cz := rackZ - 0.035 + float64(i/cols)*0.070
		mswgAddThreadCone(mp, cx, tableY+0.020, cz, 0.028, 0.015, 0.11, i)
		// Overhead guide eyelet above the cone.
		mswgAddTorusZ(mp.chrome, cx, tableY+0.68, rackZ, 0.009, 0.0025, 12, 6)
	}

	// Articulated gooseneck flex task lamp arching over the needle area.
	lampBase := math3d.Vec3{X: 0.05, Y: float32(tableY + 0.01), Z: -0.22}
	lampMid1 := math3d.Vec3{X: 0.02, Y: float32(tableY + 0.34), Z: -0.22}
	lampMid2 := math3d.Vec3{X: -0.08, Y: float32(tableY + 0.42), Z: -0.10}
	lampHead := math3d.Vec3{X: -0.14, Y: float32(tableY + 0.34), Z: -0.01}
	mswgAddCylY(mp.iron, float64(lampBase.X), tableY, tableY+0.035, float64(lampBase.Z), 0.028, 0.024, 14)
	mswgAddTube(mp.iron, lampBase, lampMid1, 0.008, 0.008, 10)
	mswgAddTube(mp.iron, lampMid1, lampMid2, 0.007, 0.007, 10)
	mswgAddTube(mp.iron, lampMid2, lampHead, 0.007, 0.007, 10)
	// Conical lamp shade.
	mswgAddCylY(mp.leather, float64(lampHead.X), float64(lampHead.Y)-0.055, float64(lampHead.Y)+0.01, float64(lampHead.Z), 0.042, 0.018, 16)

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.32, -0.06, -0.09, 0.32, tableY+0.029, tableY, rng)
	}
}

func mswgBuildTailor(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	const tableY = 0.76
	const topThick = 0.042

	// Broad solid-wood tailor worktable.
	mswgAddBox(mp.wood, 0.0, tableY-topThick*0.5, 0.0, 1.32, topThick, 0.68)
	// Apron frame rails under the tabletop.
	mswgAddBox(mp.wood, 0.0, tableY-topThick-0.045, 0.28, 1.18, 0.09, 0.028)
	mswgAddBox(mp.wood, 0.0, tableY-topThick-0.045, -0.28, 1.18, 0.09, 0.028)
	mswgAddBox(mp.wood, -0.58, tableY-topThick-0.045, 0.0, 0.028, 0.09, 0.56)
	mswgAddBox(mp.wood, 0.58, tableY-topThick-0.045, 0.0, 0.028, 0.09, 0.56)

	// Four tapered wooden legs + lower H-stretcher.
	for _, sx := range []float64{-0.58, 0.58} {
		for _, sz := range []float64{-0.28, 0.28} {
			mswgAddCylY(mp.wood, sx, 0.0, tableY-topThick, sz, 0.024, 0.032, 8)
		}
		mswgAddBox(mp.wood, sx, 0.18, 0.0, 0.030, 0.034, 0.56)
	}
	mswgAddBox(mp.wood, 0.0, 0.18, -0.10, 1.16, 0.030, 0.038)

	// Vintage sewing machine positioned left-of-center on the worktable.
	mswgAddClassicHead(mp, -0.22, tableY, -0.02, false)

	// Folded bolts of cloth stacked on the right side of the worktable.
	mswgAddBox(mp.fabric, 0.40, tableY+0.036, -0.10, 0.30, 0.072, 0.24)
	mswgAddRotBox(mp.spoolB, 0.39, tableY+0.102, -0.09, 0.28, 0.060, 0.22, 0, 0.09, 0)
	// Rolled cloth bolt lying alongside.
	mswgAddCylX(mp.spoolA, 0.26, 0.56, tableY+0.034, 0.14, 0.034, 0.034, 18)
	mswgAddCylX(mp.wood, 0.25, 0.57, tableY+0.034, 0.14, 0.011, 0.011, 12)

	// Domed tomato-style pincushion with pinheads.
	pcX, pcZ := 0.11, 0.16
	mswgAddCylY(mp.wood, pcX, tableY, tableY+0.010, pcZ, 0.038, 0.036, 16)
	mswgAddSphere(mp.spoolA, pcX, tableY+0.028, pcZ, 0.036, 0.026, 0.036, 10, 16)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.rangeF(-0.15, 0.15)
		pr := 0.018
		p0 := math3d.Vec3{X: float32(pcX + math.Cos(ang)*pr*0.5), Y: float32(tableY + 0.044), Z: float32(pcZ + math.Sin(ang)*pr*0.5)}
		p1 := math3d.Vec3{X: float32(pcX + math.Cos(ang)*pr*1.3), Y: float32(tableY + 0.072), Z: float32(pcZ + math.Sin(ang)*pr*1.3)}
		mswgAddTube(mp.chrome, p0, p1, 0.0012, 0.0012, 6)
		mswgAddSphere(mp.trim, float64(p1.X), float64(p1.Y), float64(p1.Z), 0.0038, 0.0038, 0.0038, 6, 8)
	}

	// Brass tailor's shears resting at the front-center-right.
	shX, shY, shZ := 0.14, tableY+0.007, 0.24
	mswgAddRotBox(mp.chrome, shX-0.04, shY, shZ-0.004, 0.13, 0.005, 0.016, 0, 0.14, 0)
	mswgAddRotBox(mp.chrome, shX-0.04, shY+0.004, shZ+0.004, 0.13, 0.005, 0.016, 0, -0.10, 0)
	mswgAddCylY(mp.trim, shX+0.005, tableY+0.004, tableY+0.015, shZ, 0.005, 0.005, 10)
	// Brass handle loops.
	mswgAddTorusY(mp.trim, shX+0.055, shY+0.002, shZ-0.018, 0.018, 0.0045, 16, 8)
	mswgAddTorusY(mp.trim, shX+0.058, shY+0.002, shZ+0.020, 0.022, 0.0045, 16, 8)

	// Stacked & racked thread spools at back-center-right.
	mswgAddThreadSpool(mp, -0.12, tableY+0.228, -0.045, 0.015, 0.042, 0)
	for i := 1; i < cfg.Spools; i++ {
		sx := 0.06 + float64((i-1)%3)*0.052
		sz := -0.22 + float64((i-1)/3)*0.055
		mswgAddThreadSpool(mp, sx, tableY, sz, 0.016, 0.044, i)
	}

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.46, -0.24, -0.08, 0.36, tableY+0.029, tableY, rng)
	}
}

func mswgBuildSerger(cfg mswgOptions, rng *mswgRNG, mp *mswgParts) {
	// Rubber feet.
	for _, sx := range []float64{-0.14, 0.14} {
		for _, sz := range []float64{-0.11, 0.11} {
			mswgAddCylY(mp.leather, sx, 0.0, 0.012, sz, 0.013, 0.014, 12)
		}
	}

	baseY := 0.012
	// Main compact stepped overlock body.
	mswgAddBox(mp.head, 0.0, baseY+0.042, 0.0, 0.32, 0.084, 0.24)
	// Right-side upper housing.
	mswgAddBox(mp.head, 0.045, baseY+0.155, -0.01, 0.23, 0.16, 0.21)
	// Front looper-cover access door with recessed groove.
	mswgAddBox(mp.trim, 0.045, baseY+0.048, 0.121, 0.20, 0.068, 0.008)
	// Sloped front tension-dial fascia.
	mswgAddRotBox(mp.head, 0.045, baseY+0.175, 0.095, 0.22, 0.11, 0.032, -0.24, 0, 0)

	// Four front tension dials in a neat row (classic 4-thread serger layout).
	for i := 0; i < 4; i++ {
		dx := -0.030 + float64(i)*0.048
		mswgAddCylZ(mp.chrome, dx, baseY+0.180, 0.104, 0.126, 0.014, 0.013, 16)
		// Color-coded tension ring collar.
		ringSub := mp.spoolA
		if i%2 == 1 {
			ringSub = mp.spoolB
		}
		mswgAddCylZ(ringSub, dx, baseY+0.180, 0.124, 0.129, 0.011, 0.011, 14)
	}

	// Left overhanging needle head + overlock presser foot + twin needles.
	mswgAddBox(mp.head, -0.105, baseY+0.180, 0.0, 0.09, 0.11, 0.12)
	mswgAddBox(mp.chrome, -0.105, baseY+0.086, 0.0, 0.085, 0.006, 0.10)
	mswgAddCylY(mp.chrome, -0.105, baseY+0.102, baseY+0.135, 0.0, 0.005, 0.005, 10)
	mswgAddCylY(mp.chrome, -0.110, baseY+0.088, baseY+0.110, 0.0, 0.0015, 0.0010, 8)
	mswgAddCylY(mp.chrome, -0.100, baseY+0.088, baseY+0.110, 0.0, 0.0015, 0.0010, 8)
	mswgAddBox(mp.chrome, -0.105, baseY+0.091, 0.008, 0.022, 0.005, 0.036)

	// Right-side handwheel and stitch-length dial.
	mswgAddCylX(mp.head, 0.160, 0.195, baseY+0.135, -0.01, 0.040, 0.036, 20)
	mswgAddCylX(mp.chrome, 0.195, 0.203, baseY+0.135, -0.01, 0.016, 0.016, 16)
	mswgAddCylX(mp.trim, 0.160, 0.174, baseY+0.065, 0.055, 0.016, 0.015, 14)

	// Rear cone tray extending behind the body.
	mswgAddBox(mp.head, 0.0, baseY+0.016, -0.195, 0.30, 0.032, 0.16)
	// Thread cones on the rear tray.
	for i := 0; i < cfg.Spools; i++ {
		cols := cfg.Spools
		if cols > 4 {
			cols = 4
		}
		col := i % cols
		row := i / cols
		span := float64(cols-1) * 0.068
		cx := -span*0.5 + float64(col)*0.068
		cz := -0.175 - float64(row)*0.062
		mswgAddThreadCone(mp, cx, baseY+0.032, cz, 0.025, 0.013, 0.105, i)
	}

	// Tall rear telescoping chrome antenna thread guide.
	antZ := -0.245
	mswgAddCylY(mp.chrome, 0.0, baseY+0.032, baseY+0.58, antZ, 0.0055, 0.0040, 12)
	mswgAddCylX(mp.chrome, -0.135, 0.135, baseY+0.575, antZ, 0.0045, 0.0045, 10)
	for i := 0; i < 4; i++ {
		gx := -0.105 + float64(i)*0.070
		mswgAddTorusZ(mp.chrome, gx, baseY+0.560, antZ, 0.0085, 0.0022, 12, 6)
	}

	if cfg.Cloth {
		mswgAddFabricDrape(mp.fabric, -0.19, -0.04, -0.05, 0.16, baseY+0.090, baseY, rng)
	}
}

// ---------------------------------------------------------------------------
// Shared component builders
// ---------------------------------------------------------------------------

// mswgAddClassicHead builds the iconic 1900s curved Singer cast-iron sewing machine head.
func mswgAddClassicHead(mp *mswgParts, ox, baseY, oz float64, withHandCrank bool) {
	// Flat cast-iron bed with beveled edges.
	mswgAddBox(mp.head, ox, baseY+0.014, oz, 0.42, 0.028, 0.18)
	// Gold filigree border stripe on the flat bed.
	mswgAddBox(mp.trim, ox, baseY+0.0285, oz+0.078, 0.39, 0.0025, 0.008)
	mswgAddBox(mp.trim, ox, baseY+0.0285, oz-0.078, 0.39, 0.0025, 0.008)

	// Chrome stitch plate & slide plate on the left side of the bed.
	mswgAddBox(mp.chrome, ox-0.14, baseY+0.029, oz, 0.10, 0.004, 0.088)

	// Curved cylindrical cast-iron pillar on the right (+X).
	mswgAddCylY(mp.head, ox+0.135, baseY+0.028, baseY+0.175, oz, 0.046, 0.036, 18)
	// Gold Singer medallion badge on the front of the pillar.
	mswgAddCylZ(mp.trim, ox+0.135, baseY+0.105, oz+0.034, oz+0.043, 0.020, 0.020, 16)

	// Rounded elbow joint transitioning pillar into horizontal upper arm.
	mswgAddSphere(mp.head, ox+0.132, baseY+0.178, oz, 0.040, 0.038, 0.038, 10, 16)
	// Horizontal tapered cast-iron upper arm extending left.
	mswgAddCylX(mp.head, ox-0.135, ox+0.132, baseY+0.182, oz, 0.028, 0.036, 18)
	// Gold filigree decal stripe along the front of the horizontal arm.
	mswgAddBox(mp.trim, ox-0.005, baseY+0.182, oz+0.031, 0.21, 0.012, 0.004)

	// Left-side cylindrical needle head housing.
	mswgAddCylY(mp.head, ox-0.140, baseY+0.118, baseY+0.212, oz, 0.030, 0.032, 18)
	mswgAddSphere(mp.head, ox-0.140, baseY+0.212, oz, 0.031, 0.014, 0.031, 8, 16)
	// Polished chrome faceplate on the left end of the head.
	mswgAddCylX(mp.chrome, ox-0.173, ox-0.166, baseY+0.165, oz, 0.026, 0.028, 16)
	// Front thread tension assembly & take-up lever.
	mswgAddCylZ(mp.chrome, ox-0.140, baseY+0.155, oz+0.028, oz+0.056, 0.013, 0.011, 16)
	mswgAddRotBox(mp.chrome, ox-0.155, baseY+0.205, oz+0.028, 0.008, 0.042, 0.008, 0.35, 0, 0.18)

	// Vertical chrome needle bar, needle, presser foot bar, and hinged presser foot.
	mswgAddCylY(mp.chrome, ox-0.140, baseY+0.062, baseY+0.122, oz, 0.005, 0.005, 10)
	mswgAddCylY(mp.chrome, ox-0.140, baseY+0.031, baseY+0.064, oz, 0.0016, 0.0010, 8)
	mswgAddCylY(mp.chrome, ox-0.128, baseY+0.038, baseY+0.120, oz, 0.004, 0.004, 10)
	mswgAddBox(mp.chrome, ox-0.138, baseY+0.034, oz+0.005, 0.018, 0.005, 0.034)

	// Spoked chrome handwheel on the right (+X).
	hwX, hwY, hwZ := ox+0.215, baseY+0.155, oz
	mswgAddCylX(mp.chrome, ox+0.165, hwX+0.016, hwY, hwZ, 0.016, 0.016, 14)
	mswgAddTorusX(mp.chrome, hwX, hwY, hwZ, 0.064, 0.009, 24, 10)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		p1 := math3d.Vec3{
			X: float32(hwX),
			Y: float32(hwY + math.Cos(ang)*0.062),
			Z: float32(hwZ + math.Sin(ang)*0.062),
		}
		mswgAddTube(mp.chrome, math3d.Vec3{X: float32(hwX), Y: float32(hwY), Z: float32(hwZ)}, p1, 0.006, 0.005, 8)
	}

	// Bobbin winder wheel & tension finger near the pillar base.
	mswgAddCylX(mp.chrome, ox+0.172, ox+0.188, baseY+0.088, oz+0.038, 0.016, 0.016, 14)
	mswgAddTube(mp.chrome, math3d.Vec3{X: float32(ox + 0.165), Y: float32(baseY + 0.055), Z: float32(oz + 0.025)}, math3d.Vec3{X: float32(ox + 0.180), Y: float32(baseY + 0.088), Z: float32(oz + 0.038)}, 0.0045, 0.0045, 8)

	// Vertical chrome spool pin on top of the right arm.
	mswgAddCylY(mp.chrome, ox+0.10, baseY+0.215, baseY+0.278, oz-0.025, 0.003, 0.003, 8)

	// Optional hand-crank mechanism attached to the right side of the handwheel.
	if withHandCrank {
		mswgAddBox(mp.head, ox+0.188, baseY+0.105, oz+0.028, 0.032, 0.065, 0.028)
		mswgAddTube(mp.chrome, math3d.Vec3{X: float32(hwX + 0.012), Y: float32(hwY), Z: float32(hwZ)}, math3d.Vec3{X: float32(hwX + 0.028), Y: float32(hwY + 0.065), Z: float32(hwZ + 0.028)}, 0.006, 0.005, 8)
		mswgAddCylX(mp.wood, hwX+0.026, hwX+0.082, hwY+0.065, hwZ+0.028, 0.009, 0.012, 12)
	}
}

func mswgAddThreadSpool(mp *mswgParts, cx, baseY, cz, r, h float64, idx int) {
	flangeH := h * 0.14
	mswgAddCylY(mp.wood, cx, baseY, baseY+flangeH, cz, r, r, 14)
	mswgAddCylY(mp.wood, cx, baseY+h-flangeH, baseY+h, cz, r, r, 14)
	threadSub := mp.spoolA
	if idx%2 == 1 {
		threadSub = mp.spoolB
	}
	mswgAddCylY(threadSub, cx, baseY+flangeH, baseY+h-flangeH, cz, r*0.86, r*0.86, 16)
}

func mswgAddThreadCone(mp *mswgParts, cx, baseY, cz, rBot, rTop, h float64, idx int) {
	mswgAddCylY(mp.wood, cx, baseY, baseY+0.008, cz, rBot*1.02, rBot, 14)
	threadSub := mp.spoolA
	if idx%2 == 1 {
		threadSub = mp.spoolB
	}
	mswgAddCylY(threadSub, cx, baseY+0.008, baseY+h-0.010, cz, rBot*0.96, rTop, 16)
	mswgAddCylY(mp.wood, cx, baseY+h-0.010, baseY+h, cz, rTop*0.82, rTop*0.76, 12)
}

// mswgAddFabricDrape creates an undulating fabric swatch feeding under the presser foot
// and draping smoothly down over the front edge of the bed/table.
func mswgAddFabricDrape(sm *mswgSubmesh, x0, x1, z0, z1, bedY, dropRefY float64, rng *mswgRNG) {
	const nx = 12
	const nz = 16
	phase := rng.rangeF(0, math.Pi*2)
	baseIdx := uint32(len(sm.positions))

	grid := make([][]math3d.Vec3, nz+1)
	for iz := 0; iz <= nz; iz++ {
		v := float64(iz) / float64(nz)
		z := z0 + (z1-z0)*v
		grid[iz] = make([]math3d.Vec3, nx+1)
		for ix := 0; ix <= nx; ix++ {
			u := float64(ix) / float64(nx)
			x := x0 + (x1-x0)*u

			// Gentle transverse ripples near the front edge.
			ripple := 0.0035 * math.Sin(u*math.Pi*3.0+phase) * math.Sin(v*math.Pi)
			y := bedY + ripple
			// Smooth drape drop past v = 0.68.
			if v > 0.68 {
				t := (v - 0.68) / 0.32
				drop := math.Min(0.11, dropRefY*0.35)
				if drop < 0.03 {
					drop = 0.03
				}
				y = bedY - drop*t*t + 0.004*math.Sin(u*math.Pi*4.0+phase)*t
				z = z0 + (z1-z0)*(0.68+0.32*math.Sin(t*math.Pi*0.48))
			}
			grid[iz][ix] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
	}

	for iz := 0; iz <= nz; iz++ {
		v := float32(iz) / float32(nz)
		for ix := 0; ix <= nx; ix++ {
			u := float32(ix) / float32(nx)
			p := grid[iz][ix]

			ix0, ix1 := ix-1, ix+1
			if ix0 < 0 {
				ix0 = 0
			}
			if ix1 > nx {
				ix1 = nx
			}
			iz0, iz1 := iz-1, iz+1
			if iz0 < 0 {
				iz0 = 0
			}
			if iz1 > nz {
				iz1 = nz
			}
			dx := mswgSub3(grid[iz][ix1], grid[iz][ix0])
			dz := mswgSub3(grid[iz1][ix], grid[iz0][ix])
			n := mswgNorm3(mswgCross3(dz, dx))
			sm.positions = append(sm.positions, p)
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: u, Y: v})
		}
	}

	stride := uint32(nx + 1)
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := baseIdx + uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.indices = append(sm.indices, a, c, b, b, c, d)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-level mesh primitives
// ---------------------------------------------------------------------------

func mswgAddBox(sm *mswgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mswgAddRotBox(sm, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mswgAddRotBox(sm *mswgSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n    [3]float64
		quad [4][3]float64
	}
	faces := []face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(sm.positions))
		rn := mswgNorm3(mswgRotEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz))
		for i, q := range f.quad {
			rp := mswgRotEuler(q[0], q[1], q[2], rx, ry, rz)
			sm.positions = append(sm.positions, math3d.Vec3{
				X: rp.X + float32(cx),
				Y: rp.Y + float32(cy),
				Z: rp.Z + float32(cz),
			})
			sm.normals = append(sm.normals, rn)
			sm.uvs = append(sm.uvs, uvs[i])
		}
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mswgAddCylY(sm *mswgSubmesh, cx, y0, y1, cz, r0, r1 float64, segs int) {
	mswgAddTube(sm, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, r0, r1, segs)
}

func mswgAddCylX(sm *mswgSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int) {
	mswgAddTube(sm, math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}, math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}, r0, r1, segs)
}

func mswgAddCylZ(sm *mswgSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int) {
	mswgAddTube(sm, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)}, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)}, r0, r1, segs)
}

func mswgAddTube(sm *mswgSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mswgSub3(p1, p0)
	length := mswgLen3(axis)
	if length < 1e-6 {
		return
	}
	dir := mswgScale3(axis, float32(1.0/length))
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mswgNorm3(mswgCross3(up, dir))
	fwd := mswgNorm3(mswgCross3(dir, right))

	// Side wall.
	slope := float32((r0 - r1) / length)
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := mswgAdd3(mswgScale3(right, ca), mswgScale3(fwd, sa))
		n := mswgNorm3(mswgAdd3(rad, mswgScale3(dir, slope)))

		v0 := mswgAdd3(p0, mswgScale3(rad, float32(r0)))
		v1 := mswgAdd3(p1, mswgScale3(rad, float32(r1)))
		sm.positions = append(sm.positions, v0, v1)
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i1, i1, i2, i3)
	}

	// Bottom cap (p0).
	if r0 > 1e-6 {
		nBot := mswgScale3(dir, -1)
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p0)
		sm.normals = append(sm.normals, nBot)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := mswgAdd3(mswgScale3(right, ca), mswgScale3(fwd, sa))
			sm.positions = append(sm.positions, mswgAdd3(p0, mswgScale3(rad, float32(r0))))
			sm.normals = append(sm.normals, nBot)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	// Top cap (p1).
	if r1 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p1)
		sm.normals = append(sm.normals, dir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := mswgAdd3(mswgScale3(right, ca), mswgScale3(fwd, sa))
			sm.positions = append(sm.positions, mswgAdd3(p1, mswgScale3(rad, float32(r1))))
			sm.normals = append(sm.normals, dir)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mswgAddTorusX(sm *mswgSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mswgAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 0)
}

func mswgAddTorusY(sm *mswgSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mswgAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 1)
}

func mswgAddTorusZ(sm *mswgSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	mswgAddTorusAxis(sm, cx, cy, cz, majorR, minorR, majSegs, minSegs, 2)
}

func mswgAddTorusAxis(sm *mswgSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs, axis int) {
	base := uint32(len(sm.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp

			// Local torus around Z axis: (r*ct, r*st, minorR*sp).
			lx, ly, lz := r*ct, r*st, minorR*sp
			nx, ny, nz := cp*ct, cp*st, sp

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // Around X axis (lies in YZ plane).
				px, py, pz = lz, lx, ly
				rnx, rny, rnz = nz, nx, ny
			case 1: // Around Y axis (lies in XZ plane).
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default: // Around Z axis (lies in XY plane).
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + py),
				Z: float32(cz + pz),
			})
			sm.normals = append(sm.normals, mswgNorm3(math3d.Vec3{
				X: float32(rnx),
				Y: float32(rny),
				Z: float32(rnz),
			}))
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			sm.indices = append(sm.indices, a, b, a+1, a+1, b, b+1)
		}
	}
}

func mswgAddSphere(sm *mswgSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	base := uint32(len(sm.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			})
			sm.normals = append(sm.normals, mswgNorm3(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-6)),
				Y: float32(ny / math.Max(ry, 1e-6)),
				Z: float32(nz / math.Max(rz, 1e-6)),
			}))
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			sm.indices = append(sm.indices, a, a+1, b, a+1, b+1, b)
		}
	}
}

// ---------------------------------------------------------------------------
// Small vector math helpers
// ---------------------------------------------------------------------------

func mswgRotEuler(x, y, z, rx, ry, rz float64) math3d.Vec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mswgAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mswgSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mswgScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mswgCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mswgLen3(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
}

func mswgNorm3(a math3d.Vec3) math3d.Vec3 {
	l := mswgLen3(a)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
