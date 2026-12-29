package meshgr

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
	mgrpDefaultPreset   = "medieval"
	mgrpDefaultScale    = 1.0
	mgrpDefaultProngs   = 0
	mgrpDefaultRope     = true
	mgrpDefaultDeployed = true
	mgrpDefaultFinish   = ""
	mgrpDefaultSeed     = int64(1)

	mgrpMinProngs = 3
	mgrpMaxProngs = 5
)

var MeshgrappleCommand = &clikit.Command{
	Name:    "meshgrapple",
	Summary: "Generate procedural grappling hook and grapple launcher prop GLBs (medieval, launcher, ninja, steampunk, scifi, boarding)",
	Define:  mgrpDefine,
}

type mgrpOptions struct {
	preset   string
	scale    float64
	prongs   int
	rope     bool
	deployed bool
	finish   string
	seed     int64
}

type mgrpReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Prongs    int        `json:"prongs"`
	Rope      bool       `json:"rope"`
	Deployed  bool       `json:"deployed"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrpResult struct {
	clikit.Result
	mgrpReport
}

func mgrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		prongs   int
		rope     bool
		deployed bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgrpDefaultPreset, "grapple `style`: medieval, launcher, ninja, steampunk, scifi, or boarding")
	fs.Float64Var(&scale, "scale", mgrpDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.IntVar(&prongs, "prongs", mgrpDefaultProngs, "number of grapple flukes/prongs (3..5; 0 uses style default)")
	fs.BoolVar(&rope, "rope", mgrpDefaultRope, "include coiled climbing rope or tether cable")
	fs.BoolVar(&deployed, "deployed", mgrpDefaultDeployed, "open/spread grapple prongs (false folds prongs compactly)")
	fs.StringVar(&finish, "finish", mgrpDefaultFinish, "material `finish`: iron, tactical, brass, scifi, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgrpDefaultSeed, "deterministic PRNG `seed` for subtle coil and craft variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grapple takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grapple needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mgrpValidPreset(presetNorm) {
			return clikit.Usagef("-style must be medieval, launcher, ninja, steampunk, scifi, or boarding, got %q", preset)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if prongs != 0 && (prongs < mgrpMinProngs || prongs > mgrpMaxProngs) {
			return clikit.Usagef("-prongs must be 0 or in [%d, %d], got %d", mgrpMinProngs, mgrpMaxProngs, prongs)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mgrpValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be iron, tactical, brass, scifi, or weathered, got %q", finish)
		}

		opts := mgrpOptions{
			preset:   presetNorm,
			scale:    scale,
			prongs:   prongs,
			rope:     rope,
			deployed: deployed,
			finish:   finishNorm,
			seed:     seed,
		}

		rep, err := mgrpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgrapple"},
			mgrpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, prongs=%d, rope=%t, deployed=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Prongs, rep.Rope, rep.Deployed, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrpValidPreset(p string) bool {
	switch p {
	case "medieval", "launcher", "ninja", "steampunk", "scifi", "boarding":
		return true
	default:
		return false
	}
}

func mgrpValidFinish(f string) bool {
	switch f {
	case "iron", "tactical", "brass", "scifi", "weathered":
		return true
	default:
		return false
	}
}

func mgrpResolveOptions(opts mgrpOptions) mgrpOptions {
	if opts.preset == "" {
		opts.preset = mgrpDefaultPreset
	}
	if opts.scale <= 0 {
		opts.scale = mgrpDefaultScale
	}
	if opts.prongs == 0 {
		switch opts.preset {
		case "medieval", "boarding":
			opts.prongs = 4
		default:
			opts.prongs = 3
		}
	}
	if opts.finish == "" {
		switch opts.preset {
		case "medieval":
			opts.finish = "iron"
		case "launcher", "ninja":
			opts.finish = "tactical"
		case "steampunk":
			opts.finish = "brass"
		case "scifi":
			opts.finish = "scifi"
		case "boarding":
			opts.finish = "weathered"
		default:
			opts.finish = "iron"
		}
	}
	return opts
}

type mgrpPalette struct {
	metal   scenemodel.Material
	rope    scenemodel.Material
	grip    scenemodel.Material
	winch   scenemodel.Material
	emitter scenemodel.Material
}

func mgrpMaterialsForFinish(finish, preset string) mgrpPalette {
	var pal mgrpPalette

	switch finish {
	case "tactical":
		pal.metal = scenemodel.Material{
			Name:      "grapple_metal",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.82,
		}
		pal.rope = scenemodel.Material{
			Name:      "grapple_rope",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.28, W: 1.0},
			Roughness: 0.55,
			Metallic:  0.65,
		}
		pal.grip = scenemodel.Material{
			Name:      "grapple_grip",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.04,
		}
		pal.winch = scenemodel.Material{
			Name:      "grapple_winch",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.35, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.88,
		}
		pal.emitter = scenemodel.Material{
			Name:      "grapple_emitter",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.18, Z: 0.14, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.10,
			Emissive:  math3d.Vec3{X: 1.8, Y: 0.25, Z: 0.18},
		}
	case "brass":
		pal.metal = scenemodel.Material{
			Name:      "grapple_metal",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.54, Z: 0.24, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.90,
		}
		pal.rope = scenemodel.Material{
			Name:      "grapple_rope",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.43, Z: 0.28, W: 1.0},
			Roughness: 0.85,
			Metallic:  0.05,
		}
		pal.grip = scenemodel.Material{
			Name:      "grapple_grip",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.15, Z: 0.09, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.04,
		}
		pal.winch = scenemodel.Material{
			Name:      "grapple_winch",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.38, Z: 0.22, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.88,
		}
		pal.emitter = scenemodel.Material{
			Name:      "grapple_emitter",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.88, Z: 0.66, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.08,
			Emissive:  math3d.Vec3{X: 0.95, Y: 0.78, Z: 0.42},
		}
	case "scifi":
		pal.metal = scenemodel.Material{
			Name:      "grapple_metal",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.72, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.88,
		}
		pal.rope = scenemodel.Material{
			Name:      "grapple_rope",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.32, Z: 0.38, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.72,
		}
		pal.grip = scenemodel.Material{
			Name:      "grapple_grip",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.18, W: 1.0},
			Roughness: 0.76,
			Metallic:  0.12,
		}
		pal.winch = scenemodel.Material{
			Name:      "grapple_winch",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		pal.emitter = scenemodel.Material{
			Name:      "grapple_emitter",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.86, Z: 1.0, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.08,
			Emissive:  math3d.Vec3{X: 0.35, Y: 1.95, Z: 2.40},
		}
	case "weathered":
		pal.metal = scenemodel.Material{
			Name:      "grapple_metal",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.23, Z: 0.21, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.72,
		}
		pal.rope = scenemodel.Material{
			Name:      "grapple_rope",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.41, Z: 0.29, W: 1.0},
			Roughness: 0.92,
			Metallic:  0.02,
		}
		pal.grip = scenemodel.Material{
			Name:      "grapple_grip",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.12, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.04,
		}
		pal.winch = scenemodel.Material{
			Name:      "grapple_winch",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.25, Z: 0.18, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.58,
		}
		pal.emitter = scenemodel.Material{
			Name:      "grapple_emitter",
			BaseColor: math3d.Vec4{X: 0.85, Y: 0.56, Z: 0.22, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.15,
			Emissive:  math3d.Vec3{X: 0.9, Y: 0.5, Z: 0.15},
		}
	default: // iron
		pal.metal = scenemodel.Material{
			Name:      "grapple_metal",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.86,
		}
		pal.rope = scenemodel.Material{
			Name:      "grapple_rope",
			BaseColor: math3d.Vec4{X: 0.60, Y: 0.50, Z: 0.34, W: 1.0},
			Roughness: 0.90,
			Metallic:  0.02,
		}
		pal.grip = scenemodel.Material{
			Name:      "grapple_grip",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.18, Z: 0.11, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.04,
		}
		pal.winch = scenemodel.Material{
			Name:      "grapple_winch",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.37, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.88,
		}
		pal.emitter = scenemodel.Material{
			Name:      "grapple_emitter",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.30, W: 1.0},
			Roughness: 0.25,
			Metallic:  0.10,
			Emissive:  math3d.Vec3{X: 1.1, Y: 0.72, Z: 0.25},
		}
	}

	// Preset-specific rope tint adjustments when using default silk cord on ninja.
	if preset == "ninja" && finish == "tactical" {
		pal.rope.BaseColor = math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.14, W: 1.0}
		pal.rope.Roughness = 0.82
		pal.rope.Metallic = 0.06
	}

	return pal
}

type mgrpBuilder struct {
	metal   *mgrpSubmesh
	rope    *mgrpSubmesh
	grip    *mgrpSubmesh
	winch   *mgrpSubmesh
	emitter *mgrpSubmesh
	rng     *rand.Rand
}

func mgrpNewBuilder(seed int64) *mgrpBuilder {
	return &mgrpBuilder{
		metal:   &mgrpSubmesh{},
		rope:    &mgrpSubmesh{},
		grip:    &mgrpSubmesh{},
		winch:   &mgrpSubmesh{},
		emitter: &mgrpSubmesh{},
		rng:     rand.New(rand.NewSource(seed)),
	}
}

func mgrpBuildScene(opts mgrpOptions) (*scenemodel.Built, mgrpReport, error) {
	cfg := mgrpResolveOptions(opts)
	b := mgrpNewBuilder(cfg.seed)

	switch cfg.preset {
	case "medieval":
		b.buildMedieval(cfg)
	case "launcher":
		b.buildLauncher(cfg)
	case "ninja":
		b.buildNinja(cfg)
	case "steampunk":
		b.buildSteampunk(cfg)
	case "scifi":
		b.buildSciFi(cfg)
	case "boarding":
		b.buildBoarding(cfg)
	default:
		return nil, mgrpReport{}, fmt.Errorf("gen mesh grapple: unsupported style %q", cfg.preset)
	}

	pal := mgrpMaterialsForFinish(cfg.finish, cfg.preset)
	type mgrpGroup struct {
		mesh *mgrpSubmesh
		mat  scenemodel.Material
	}
	groups := []mgrpGroup{
		{b.metal, pal.metal},
		{b.rope, pal.rope},
		{b.grip, pal.grip},
		{b.winch, pal.winch},
		{b.emitter, pal.emitter},
	}

	// Apply uniform scale first, then ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			g.mesh.positions[i].X = float32(float64(g.mesh.positions[i].X) * cfg.scale)
			g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) * cfg.scale)
			g.mesh.positions[i].Z = float32(float64(g.mesh.positions[i].Z) * cfg.scale)
			if y := float64(g.mesh.positions[i].Y); y < minY {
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
	node := scene3d.NewNode("grapple")
	if err := root.AddChild(node); err != nil {
		return nil, mgrpReport{}, fmt.Errorf("gen mesh grapple: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grapple": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grapple",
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

	rep := mgrpReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Prongs:    cfg.prongs,
		Rope:      cfg.rope,
		Deployed:  cfg.deployed,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgrpCleanVec3(bMin),
		BoundsMax: mgrpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrpWriteGLB(outPath string, opts mgrpOptions) (mgrpReport, error) {
	built, rep, err := mgrpBuildScene(opts)
	if err != nil {
		return mgrpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrpReport{}, fmt.Errorf("gen mesh grapple: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrpReport{}, fmt.Errorf("gen mesh grapple: mkdir: %w", err)
	}
	if err := mgrpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrpReport{}, fmt.Errorf("gen mesh grapple: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgrapple-*.tmp")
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

func mgrpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// buildMedieval constructs a forged iron grappling hook with central shank,
// barbed flukes, heavy eyelet ring, leather wrap, and optional coiled hemp rope.
func (b *mgrpBuilder) buildMedieval(cfg mgrpOptions) {
	shankLen := 0.34
	shankR := 0.015

	// Central forged octagonal shank standing along +Y.
	b.metal.addCylinder(mgrpVec3{0, 0.04, 0}, mgrpVec3{0, 0.04 + shankLen, 0}, shankR*1.12, shankR*0.95, 8, true, true)
	// Crown cap & decorative forged finial.
	b.metal.addCylinder(mgrpVec3{0, 0.04 + shankLen, 0}, mgrpVec3{0, 0.04 + shankLen + 0.035, 0}, shankR*1.35, 0.004, 8, true, true)
	// Hammered collar bands.
	b.winch.addCylinder(mgrpVec3{0, 0.04 + shankLen - 0.045, 0}, mgrpVec3{0, 0.04 + shankLen - 0.012, 0}, shankR*1.45, shankR*1.45, 10, true, true)
	b.winch.addCylinder(mgrpVec3{0, 0.055, 0}, mgrpVec3{0, 0.080, 0}, shankR*1.38, shankR*1.38, 10, true, true)

	// Leather grip wrap around mid-shank.
	b.grip.addCylinder(mgrpVec3{0, 0.11, 0}, mgrpVec3{0, 0.25, 0}, shankR*1.28, shankR*1.28, 12, true, true)
	for i := 0; i < 6; i++ {
		y := 0.12 + float64(i)*0.022
		b.grip.addTorus(mgrpVec3{0, y, 0}, mgrpVec3{0, 1, 0}, shankR*1.26, 0.0045, 12, 6)
	}

	// Heavy forged eyelet ring at base of shank.
	b.metal.addTorus(mgrpVec3{0, 0.028, 0}, mgrpVec3{0, 0, 1}, 0.028, 0.009, 16, 8)
	// Rivet collars around prong hub.
	b.winch.addTorus(mgrpVec3{0, 0.04 + shankLen - 0.028, 0}, mgrpVec3{0, 1, 0}, shankR*1.52, 0.006, 12, 6)

	// Forged barbed flukes radiating from the crown.
	crownY := 0.04 + shankLen - 0.018
	for i := 0; i < cfg.prongs; i++ {
		ang := 2*math.Pi*float64(i)/float64(cfg.prongs) + b.jitter(0.03)
		b.addForgedProng(crownY, ang, 0.145, 0.011, cfg.deployed, true)
	}

	if cfg.rope {
		b.addCoiledRope(mgrpVec3{0.28, 0.0, 0.02}, 0.095, 0.010, 4, 2, mgrpVec3{0.028, 0.028, 0})
	}
}

// buildNinja constructs a compact blackened-steel kaginawa climbing claw with
// slender curved prongs, wrapped handle, and optional dark silk cord coil.
func (b *mgrpBuilder) buildNinja(cfg mgrpOptions) {
	shankLen := 0.23
	shankR := 0.010

	// Compact tapered steel shank.
	b.metal.addCylinder(mgrpVec3{0, 0.03, 0}, mgrpVec3{0, 0.03 + shankLen, 0}, shankR*1.05, shankR*0.85, 8, true, true)
	// Sharp finial point.
	b.metal.addCylinder(mgrpVec3{0, 0.03 + shankLen, 0}, mgrpVec3{0, 0.03 + shankLen + 0.028, 0}, shankR*1.15, 0.002, 8, true, true)
	// Locking sleeve collar.
	b.winch.addCylinder(mgrpVec3{0, 0.03 + shankLen - 0.032, 0}, mgrpVec3{0, 0.03 + shankLen - 0.008, 0}, shankR*1.40, shankR*1.40, 10, true, true)

	// Tsuka-style wrapped cord handle.
	b.grip.addCylinder(mgrpVec3{0, 0.065, 0}, mgrpVec3{0, 0.185, 0}, shankR*1.26, shankR*1.26, 10, true, true)
	for i := 0; i < 7; i++ {
		y := 0.072 + float64(i)*0.017
		b.grip.addTorus(mgrpVec3{0, y, 0}, mgrpVec3{0, 1, 0}, shankR*1.26, 0.0032, 10, 6)
	}

	// Small iron attachment ring.
	b.metal.addTorus(mgrpVec3{0, 0.020, 0}, mgrpVec3{0, 0, 1}, 0.019, 0.0055, 14, 6)

	// Slender curved ninja claws.
	crownY := 0.03 + shankLen - 0.012
	for i := 0; i < cfg.prongs; i++ {
		ang := 2*math.Pi*float64(i)/float64(cfg.prongs) + b.jitter(0.02)
		b.addForgedProng(crownY, ang, 0.105, 0.0075, cfg.deployed, false)
	}

	if cfg.rope {
		b.addCoiledRope(mgrpVec3{0.21, 0.0, 0.0}, 0.072, 0.0065, 5, 2, mgrpVec3{0.019, 0.020, 0})
	}
}

// buildBoarding constructs a heavy naval pirate boarding grapnel with thick
// barbed flukes, iron chain leader, and optional heavy hawser coil.
func (b *mgrpBuilder) buildBoarding(cfg mgrpOptions) {
	shankLen := 0.44
	shankR := 0.020

	// Heavy octagonal iron shank.
	b.metal.addCylinder(mgrpVec3{0, 0.05, 0}, mgrpVec3{0, 0.05 + shankLen, 0}, shankR*1.15, shankR*0.95, 8, true, true)
	b.metal.addCylinder(mgrpVec3{0, 0.05 + shankLen, 0}, mgrpVec3{0, 0.05 + shankLen + 0.045, 0}, shankR*1.38, 0.006, 8, true, true)

	// Reinforced forged bands.
	b.winch.addCylinder(mgrpVec3{0, 0.05 + shankLen - 0.06, 0}, mgrpVec3{0, 0.05 + shankLen - 0.015, 0}, shankR*1.48, shankR*1.48, 8, true, true)
	b.winch.addCylinder(mgrpVec3{0, 0.07, 0}, mgrpVec3{0, 0.105, 0}, shankR*1.42, shankR*1.42, 8, true, true)

	// Tarred hemp grip binding.
	b.grip.addCylinder(mgrpVec3{0, 0.13, 0}, mgrpVec3{0, 0.30, 0}, shankR*1.25, shankR*1.25, 10, true, true)

	// Oversized naval shackle ring.
	b.metal.addTorus(mgrpVec3{0, 0.035, 0}, mgrpVec3{0, 0, 1}, 0.036, 0.011, 16, 8)

	// Heavy barbed boarding flukes.
	crownY := 0.05 + shankLen - 0.024
	for i := 0; i < cfg.prongs; i++ {
		ang := 2*math.Pi*float64(i)/float64(cfg.prongs) + b.jitter(0.03)
		b.addForgedProng(crownY, ang, 0.185, 0.015, cfg.deployed, true)
	}

	// Interlocking iron chain leader extending along +X on the ground.
	linkCount := 5
	for i := 0; i < linkCount; i++ {
		cx := 0.065 + float64(i)*0.044
		cy := 0.022 + b.jitter(0.002)
		cz := 0.008 * math.Sin(float64(i)*0.6)
		axis := mgrpVec3{0, 1, 0}
		if i%2 == 1 {
			axis = mgrpVec3{0, 0, 1}
		}
		b.metal.addTorus(mgrpVec3{cx, cy, cz}, axis, 0.024, 0.0075, 14, 6)
	}

	if cfg.rope {
		chainEnd := mgrpVec3{0.065 + float64(linkCount-1)*0.044 + 0.024, 0.022, 0.0}
		b.addCoiledRope(mgrpVec3{0.44, 0.0, 0.04}, 0.125, 0.015, 4, 2, chainEnd)
	}
}

// buildLauncher constructs a tactical matte-black handheld pneumatic grappling
// launcher pistol with folding prong head, motorized winch spool, and grip.
func (b *mgrpBuilder) buildLauncher(cfg mgrpOptions) {
	// Main receiver housing along X (x in [-0.14, 0.14], y around 0.19).
	b.metal.addBox(mgrpVec3{0.0, 0.195, 0.0}, mgrpVec3{0.28, 0.068, 0.054})
	// Upper receiver chamfered shroud.
	b.metal.addBox(mgrpVec3{0.01, 0.236, 0.0}, mgrpVec3{0.24, 0.024, 0.044})
	// Picatinny top rail teeth.
	for i := 0; i < 8; i++ {
		x := -0.09 + float64(i)*0.026
		b.winch.addBox(mgrpVec3{x, 0.252, 0.0}, mgrpVec3{0.014, 0.009, 0.022})
	}
	// Rear iron sight & reflex hood.
	b.metal.addBox(mgrpVec3{-0.115, 0.262, 0.0}, mgrpVec3{0.024, 0.020, 0.032})

	// Pneumatic barrel extending forward (+X).
	b.metal.addCylinder(mgrpVec3{0.13, 0.205, 0.0}, mgrpVec3{0.31, 0.205, 0.0}, 0.022, 0.020, 14, true, true)
	// Ventilated barrel shroud collars.
	for i := 0; i < 3; i++ {
		x := 0.16 + float64(i)*0.042
		b.winch.addCylinder(mgrpVec3{x, 0.205, 0.0}, mgrpVec3{x + 0.014, 0.205, 0.0}, 0.026, 0.026, 12, true, true)
	}

	// Pneumatic gas canister under rear receiver.
	b.winch.addCylinder(mgrpVec3{-0.14, 0.152, 0.0}, mgrpVec3{-0.03, 0.152, 0.0}, 0.018, 0.018, 12, true, true)

	// Ergonomic angled rubberized pistol grip.
	gripAxisX := mgrpVec3{0.96, 0.28, 0.0}.norm()
	gripAxisY := mgrpVec3{-0.28, 0.96, 0.0}.norm()
	gripAxisZ := mgrpVec3{0.0, 0.0, 1.0}
	b.grip.addOrientedBox(mgrpVec3{-0.085, 0.088, 0.0}, gripAxisX, gripAxisY, gripAxisZ, mgrpVec3{0.028, 0.072, 0.022})
	// Butt plate.
	b.metal.addOrientedBox(mgrpVec3{-0.106, 0.018, 0.0}, gripAxisX, gripAxisY, gripAxisZ, mgrpVec3{0.032, 0.010, 0.024})

	// Trigger guard & trigger.
	b.metal.addBox(mgrpVec3{-0.018, 0.118, 0.0}, mgrpVec3{0.078, 0.009, 0.016})
	b.metal.addBox(mgrpVec3{0.018, 0.140, 0.0}, mgrpVec3{0.009, 0.046, 0.016})
	b.winch.addBox(mgrpVec3{-0.030, 0.144, 0.0}, mgrpVec3{0.010, 0.026, 0.008})

	// Under-barrel motorized winch drum & spool.
	b.winch.addCylinder(mgrpVec3{0.095, 0.140, -0.042}, mgrpVec3{0.095, 0.140, 0.042}, 0.036, 0.036, 14, true, true)
	b.metal.addCylinder(mgrpVec3{0.095, 0.140, -0.046}, mgrpVec3{0.095, 0.140, -0.038}, 0.044, 0.044, 14, true, true)
	b.metal.addCylinder(mgrpVec3{0.095, 0.140, 0.038}, mgrpVec3{0.095, 0.140, 0.046}, 0.044, 0.044, 14, true, true)
	// Winch motor casing on right side (+Z).
	b.metal.addCylinder(mgrpVec3{0.095, 0.140, 0.046}, mgrpVec3{0.095, 0.140, 0.072}, 0.026, 0.022, 12, true, true)

	// Wound braided steel cable on the winch drum.
	if cfg.rope {
		for i := 0; i < 5; i++ {
			z := -0.028 + float64(i)*0.014
			b.rope.addTorus(mgrpVec3{0.095, 0.140, z}, mgrpVec3{0, 0, 1}, 0.037, 0.005, 16, 6)
		}
	}

	// Tactical side status LED / laser module.
	b.metal.addBox(mgrpVec3{0.18, 0.205, 0.034}, mgrpVec3{0.055, 0.022, 0.020})
	b.emitter.addCylinder(mgrpVec3{0.206, 0.205, 0.034}, mgrpVec3{0.214, 0.205, 0.034}, 0.006, 0.006, 10, true, true)

	// Grapple head seated at the muzzle (+X).
	b.addMuzzleGrappleHead(mgrpVec3{0.31, 0.205, 0.0}, cfg.prongs, 0.115, 0.009, cfg.deployed, false)

	// Spare neatly coiled steel tether cable beside the launcher.
	if cfg.rope {
		b.addCoiledRope(mgrpVec3{0.06, 0.0, 0.21}, 0.078, 0.0065, 4, 2, mgrpVec3{0.095, 0.104, 0.04})
	}
}

// buildSteampunk constructs an ornate brass/copper spring-loaded grapple gun
// with pressure gauge, exposed gear reel, wooden grip, and barbed harpoon head.
func (b *mgrpBuilder) buildSteampunk(cfg mgrpOptions) {
	// Main brass boiler-style receiver cylinder.
	b.metal.addCylinder(mgrpVec3{-0.13, 0.20, 0.0}, mgrpVec3{0.12, 0.20, 0.0}, 0.036, 0.034, 16, true, true)
	// Decorative brass reinforcement rings.
	for _, x := range []float64{-0.11, -0.02, 0.08} {
		b.winch.addTorus(mgrpVec3{x, 0.20, 0.0}, mgrpVec3{1, 0, 0}, 0.037, 0.006, 16, 6)
	}
	// Fluted brass barrel + flared blunderbuss muzzle collar.
	b.metal.addCylinder(mgrpVec3{0.12, 0.20, 0.0}, mgrpVec3{0.32, 0.20, 0.0}, 0.023, 0.020, 14, true, true)
	b.winch.addCylinder(mgrpVec3{0.28, 0.20, 0.0}, mgrpVec3{0.33, 0.20, 0.0}, 0.024, 0.034, 14, true, true)

	// External copper pressure pipe arching along top of receiver.
	pipePts := []mgrpVec3{
		{-0.09, 0.232, 0.0},
		{-0.07, 0.268, 0.0},
		{0.08, 0.268, 0.0},
		{0.15, 0.222, 0.0},
	}
	pipeRadii := []float64{0.007, 0.007, 0.007, 0.007}
	b.winch.addTube(pipePts, pipeRadii, 8, true, true)

	// Pressure gauge mounted on top-left of receiver.
	b.winch.addCylinder(mgrpVec3{-0.02, 0.235, -0.028}, mgrpVec3{-0.02, 0.278, -0.038}, 0.006, 0.006, 8, true, true)
	b.metal.addCylinder(mgrpVec3{-0.02, 0.285, -0.052}, mgrpVec3{-0.02, 0.285, -0.032}, 0.026, 0.026, 16, true, true)
	b.emitter.addCylinder(mgrpVec3{-0.02, 0.285, -0.055}, mgrpVec3{-0.02, 0.285, -0.051}, 0.021, 0.021, 14, true, true)

	// Carved dark-wood pistol grip with brass pommel cap.
	gripAxisX := mgrpVec3{0.93, 0.36, 0.0}.norm()
	gripAxisY := mgrpVec3{-0.36, 0.93, 0.0}.norm()
	gripAxisZ := mgrpVec3{0.0, 0.0, 1.0}
	b.grip.addOrientedBox(mgrpVec3{-0.095, 0.092, 0.0}, gripAxisX, gripAxisY, gripAxisZ, mgrpVec3{0.026, 0.075, 0.021})
	b.metal.addSphere(mgrpVec3{-0.125, 0.022, 0.0}, 0.024, 0.018, 0.022, 8, 12)

	// Brass trigger guard loop.
	b.metal.addTorus(mgrpVec3{-0.025, 0.142, 0.0}, mgrpVec3{0, 0, 1}, 0.028, 0.0055, 14, 6)

	// Side-mounted exposed brass gear reel + hand crank.
	b.winch.addGear(mgrpVec3{0.08, 0.145, 0.044}, mgrpVec3{0, 0, 1}, 0.032, 0.046, 0.014, 12)
	b.winch.addGear(mgrpVec3{0.08, 0.145, -0.044}, mgrpVec3{0, 0, 1}, 0.032, 0.046, 0.014, 12)
	b.metal.addCylinder(mgrpVec3{0.08, 0.145, -0.044}, mgrpVec3{0.08, 0.145, 0.044}, 0.024, 0.024, 12, true, true)
	// Crank arm & wooden handle knob.
	b.metal.addBox(mgrpVec3{0.105, 0.145, 0.062}, mgrpVec3{0.052, 0.012, 0.008})
	b.grip.addCylinder(mgrpVec3{0.128, 0.145, 0.066}, mgrpVec3{0.128, 0.145, 0.098}, 0.009, 0.010, 10, true, true)

	if cfg.rope {
		for i := 0; i < 4; i++ {
			z := -0.024 + float64(i)*0.016
			b.rope.addTorus(mgrpVec3{0.08, 0.145, z}, mgrpVec3{0, 0, 1}, 0.029, 0.006, 14, 6)
		}
	}

	// Ornate barbed brass harpoon-grapple head at muzzle.
	b.addMuzzleGrappleHead(mgrpVec3{0.33, 0.20, 0.0}, cfg.prongs, 0.125, 0.010, cfg.deployed, false)

	if cfg.rope {
		b.addCoiledRope(mgrpVec3{0.06, 0.0, 0.22}, 0.085, 0.0085, 4, 2, mgrpVec3{0.08, 0.116, 0.03})
	}
}

// buildSciFi constructs a sleek wrist-mounted magnetic energy-tether grapple
// launcher with glowing plasma prongs, energy rails, and forearm bracket.
func (b *mgrpBuilder) buildSciFi(cfg mgrpOptions) {
	// Sleek main alloy body along +X.
	b.metal.addBox(mgrpVec3{0.02, 0.145, 0.0}, mgrpVec3{0.30, 0.052, 0.068})
	// Tapered nose cowling.
	b.metal.addBox(mgrpVec3{0.19, 0.145, 0.0}, mgrpVec3{0.08, 0.040, 0.054})
	// Twin electromagnetic projector rails.
	b.winch.addBox(mgrpVec3{0.25, 0.158, 0.024}, mgrpVec3{0.12, 0.014, 0.012})
	b.winch.addBox(mgrpVec3{0.25, 0.158, -0.024}, mgrpVec3{0.12, 0.014, 0.012})

	// Glowing energy core strips on both flanks.
	b.emitter.addBox(mgrpVec3{0.04, 0.148, 0.036}, mgrpVec3{0.19, 0.012, 0.006})
	b.emitter.addBox(mgrpVec3{0.04, 0.148, -0.036}, mgrpVec3{0.19, 0.012, 0.006})
	// Top capacitor node dome.
	b.winch.addCylinder(mgrpVec3{-0.03, 0.171, 0.0}, mgrpVec3{-0.03, 0.186, 0.0}, 0.022, 0.018, 12, true, true)
	b.emitter.addSphere(mgrpVec3{-0.03, 0.188, 0.0}, 0.015, 0.010, 0.015, 8, 12)

	// Recessed electromagnetic tether spool.
	b.winch.addCylinder(mgrpVec3{0.06, 0.112, -0.032}, mgrpVec3{0.06, 0.112, 0.032}, 0.026, 0.026, 14, true, true)

	// Ergonomic curved wrist-mount C-bracket & forearm cuff underneath.
	for _, xOff := range []float64{-0.08, 0.05} {
		// Semi-cylindrical wrist cuff arc (bottom open slightly or full padded ring).
		pts := make([]mgrpVec3, 11)
		radii := make([]float64, 11)
		for i := 0; i < 11; i++ {
			t := float64(i) / 10.0
			ang := -0.25*math.Pi + t*1.50*math.Pi
			pts[i] = mgrpVec3{
				x: xOff,
				y: 0.068 + 0.044*math.Sin(ang),
				z: 0.048 * math.Cos(ang),
			}
			radii[i] = 0.011
		}
		b.grip.addTube(pts, radii, 8, true, true)
		// Outer alloy bracket clamp.
		b.metal.addBox(mgrpVec3{xOff, 0.115, 0.0}, mgrpVec3{0.028, 0.014, 0.072})
	}
	// Forearm base pad rail.
	b.grip.addBox(mgrpVec3{-0.015, 0.026, 0.0}, mgrpVec3{0.17, 0.014, 0.052})

	// Articulated magnetic plasma grapple head at the muzzle.
	b.addMuzzleGrappleHead(mgrpVec3{0.27, 0.145, 0.0}, cfg.prongs, 0.115, 0.0085, cfg.deployed, true)

	if cfg.rope {
		b.addCoiledRope(mgrpVec3{0.02, 0.0, 0.20}, 0.074, 0.0055, 4, 2, mgrpVec3{0.06, 0.092, 0.032})
	}
}

// -----------------------------------------------------------------------------
// Shared component builders
// -----------------------------------------------------------------------------

// addForgedProng sweeps a curved vertical-axis grapple fluke radiating at azimuth angle.
func (b *mgrpBuilder) addForgedProng(crownY, angle, length, baseR float64, deployed, barbed bool) {
	dirX := math.Cos(angle)
	dirZ := math.Sin(angle)

	// Spread radius and drop depend on deployed state.
	spread := 0.92 * length
	drop := 0.58 * length
	if !deployed {
		spread = 0.24 * length
		drop = 0.96 * length
	}

	steps := 8
	pts := make([]mgrpVec3, steps+1)
	radii := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		var rOut, yOff float64
		if deployed {
			// Arch outward from crown, crest slightly, then hook downward and inward at tip.
			rOut = spread * math.Sin(t*math.Pi*0.68)
			yOff = 0.18*length*math.Sin(t*math.Pi) - drop*t*t
		} else {
			// Fold tightly downward along shank.
			rOut = 0.014 + spread*math.Sin(t*math.Pi*0.55)
			yOff = -drop * t
		}
		pts[i] = mgrpVec3{
			x: dirX * rOut,
			y: crownY + yOff,
			z: dirZ * rOut,
		}
		radii[i] = baseR * (1.0 - 0.78*t*t)
		if radii[i] < 0.0022 {
			radii[i] = 0.0022
		}
	}
	b.metal.addTube(pts, radii, 8, true, true)

	if barbed {
		// Forged triangular barb near the fluke tip pointing back toward the crown.
		tip := pts[steps]
		prev := pts[steps-2]
		tangent := tip.sub(prev).norm()
		radial := mgrpVec3{dirX, 0, dirZ}.norm()
		barbBase := pts[steps-1]
		barbTip := barbBase.sub(tangent.scale(length * 0.20)).add(radial.scale(length * 0.10))
		b.metal.addCylinder(barbBase, barbTip, baseR*0.62, 0.002, 6, true, true)
	}
}

// addMuzzleGrappleHead builds a horizontal (+X) detachable grapple head with
// articulated folding/deployed prongs and optional glowing plasma tips.
func (b *mgrpBuilder) addMuzzleGrappleHead(origin mgrpVec3, prongs int, length, baseR float64, deployed, plasma bool) {
	// Central nose hub & pointed tip along +X.
	b.metal.addCylinder(origin, origin.add(mgrpVec3{0.055, 0, 0}), baseR*2.2, baseR*1.4, 12, true, true)
	b.metal.addCylinder(origin.add(mgrpVec3{0.055, 0, 0}), origin.add(mgrpVec3{0.095, 0, 0}), baseR*1.4, 0.003, 10, true, true)
	b.winch.addTorus(origin.add(mgrpVec3{0.018, 0, 0}), mgrpVec3{1, 0, 0}, baseR*2.15, baseR*0.55, 12, 6)

	for i := 0; i < prongs; i++ {
		ang := 2*math.Pi*float64(i)/float64(prongs) + math.Pi/6.0 + b.jitter(0.02)
		dirY := math.Cos(ang)
		dirZ := math.Sin(ang)

		steps := 7
		pts := make([]mgrpVec3, steps+1)
		radii := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			var xOff, rOut float64
			if deployed {
				// Flare outward radially and sweep backward like deployed claws.
				xOff = 0.045 + 0.022*math.Sin(t*math.Pi) - 0.62*length*t*t
				rOut = baseR*1.4 + 0.88*length*math.Sin(t*math.Pi*0.65)
			} else {
				// Fold sleekly backward along the barrel exterior.
				xOff = 0.040 - 0.92*length*t
				rOut = baseR*1.8 + 0.16*length*math.Sin(t*math.Pi*0.5)
			}
			pts[s] = origin.add(mgrpVec3{xOff, dirY * rOut, dirZ * rOut})
			radii[s] = baseR * (1.0 - 0.72*t*t)
			if radii[s] < 0.0022 {
				radii[s] = 0.0022
			}
		}
		b.metal.addTube(pts, radii, 8, true, true)

		if plasma {
			// Glowing plasma tip emitter along the outer claw tip.
			b.emitter.addCylinder(pts[steps-2], pts[steps], radii[steps-2]*1.18, 0.003, 8, true, true)
		}
	}
}

// addCoiledRope builds a neatly coiled multi-turn climbing rope resting on the
// ground plane, with a short leader segment reaching toward attachPt.
func (b *mgrpBuilder) addCoiledRope(center mgrpVec3, innerR, ropeR float64, turns, layers int, attachPt mgrpVec3) {
	stepsPerTurn := 24
	totalSteps := turns * stepsPerTurn
	for layer := 0; layer < layers; layer++ {
		pts := make([]mgrpVec3, totalSteps+1)
		radii := make([]float64, totalSteps+1)
		yBase := ropeR + float64(layer)*ropeR*1.78
		for i := 0; i <= totalSteps; i++ {
			t := float64(i) / float64(stepsPerTurn)
			ang := 2 * math.Pi * t
			r := innerR + t*ropeR*2.05 + b.jitter(ropeR*0.14)
			y := yBase + b.jitter(ropeR*0.10)
			pts[i] = mgrpVec3{
				x: center.x + r*math.Cos(ang),
				y: y,
				z: center.z + r*math.Sin(ang),
			}
			radii[i] = ropeR
		}
		b.rope.addTube(pts, radii, 8, true, true)
	}

	// Short leader line connecting inner coil edge toward the hook eyelet / winch.
	start := mgrpVec3{
		x: center.x - innerR,
		y: ropeR * 1.1,
		z: center.z,
	}
	mid := start.lerp(attachPt, 0.5)
	mid.y = math.Max(ropeR*1.1, mid.y*0.65)
	leaderPts := []mgrpVec3{start, mid, attachPt}
	leaderRadii := []float64{ropeR, ropeR * 0.96, ropeR * 0.92}
	b.rope.addTube(leaderPts, leaderRadii, 8, true, true)
}

func (b *mgrpBuilder) jitter(amp float64) float64 {
	return (b.rng.Float64()*2.0 - 1.0) * amp
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh primitives
// -----------------------------------------------------------------------------

type mgrpVec3 struct {
	x, y, z float64
}

func (v mgrpVec3) add(o mgrpVec3) mgrpVec3  { return mgrpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgrpVec3) sub(o mgrpVec3) mgrpVec3  { return mgrpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgrpVec3) scale(s float64) mgrpVec3 { return mgrpVec3{v.x * s, v.y * s, v.z * s} }
func (v mgrpVec3) dot(o mgrpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgrpVec3) len() float64             { return math.Sqrt(v.dot(v)) }
func (v mgrpVec3) lerp(o mgrpVec3, t float64) mgrpVec3 {
	return mgrpVec3{v.x + (o.x-v.x)*t, v.y + (o.y-v.y)*t, v.z + (o.z-v.z)*t}
}

func (v mgrpVec3) cross(o mgrpVec3) mgrpVec3 {
	return mgrpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mgrpVec3) norm() mgrpVec3 {
	l := v.len()
	if l < 1e-12 {
		return mgrpVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mgrpOrthoBasis(axis mgrpVec3) (u, v mgrpVec3) {
	a := axis.norm()
	ref := mgrpVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mgrpVec3{1, 0, 0}
	}
	u = ref.cross(a).norm()
	v = a.cross(u).norm()
	return u, v
}

type mgrpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrpSubmesh) addVertex(p, n mgrpVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrpSubmesh) addQuad(a, b, c, d, n mgrpVec3, uScale, vScale float64) {
	va := m.addVertex(a, n, 0, 0)
	vb := m.addVertex(b, n, uScale, 0)
	vc := m.addVertex(c, n, uScale, vScale)
	vd := m.addVertex(d, n, 0, vScale)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func (m *mgrpSubmesh) addBox(center, size mgrpVec3) {
	m.addOrientedBox(center, mgrpVec3{1, 0, 0}, mgrpVec3{0, 1, 0}, mgrpVec3{0, 0, 1}, size.scale(0.5))
}

func (m *mgrpSubmesh) addOrientedBox(center, xAxis, yAxis, zAxis, half mgrpVec3) {
	hx := xAxis.scale(half.x)
	hy := yAxis.scale(half.y)
	hz := zAxis.scale(half.z)

	p := func(sx, sy, sz float64) mgrpVec3 {
		return center.add(hx.scale(sx)).add(hy.scale(sy)).add(hz.scale(sz))
	}

	// +X, -X, +Y, -Y, +Z, -Z faces with outward CCW winding.
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), xAxis, 1, 1)
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), xAxis.scale(-1), 1, 1)
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), yAxis, 1, 1)
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), yAxis.scale(-1), 1, 1)
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), zAxis, 1, 1)
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), zAxis.scale(-1), 1, 1)
}

func (m *mgrpSubmesh) addCylinder(p0, p1 mgrpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-9 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mgrpOrthoBasis(dir)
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
			next := (i + 1) % segs
			m.addTri(c0, pts[next], pts[i])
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
			next := (i + 1) % segs
			m.addTri(c1, pts[i], pts[next])
		}
	}
}

func (m *mgrpSubmesh) addTorus(center, axis mgrpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	a := axis.norm()
	u, v := mgrpOrthoBasis(a)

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
func (m *mgrpSubmesh) addTube(pts []mgrpVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mgrpVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mgrpVec3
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

	normals := make([]mgrpVec3, nPts)
	binormals := make([]mgrpVec3, nPts)
	normals[0], binormals[0] = mgrpOrthoBasis(tangents[0])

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
			// Rodrigues rotation of normals[i-1] around axis by angle.
			v0 := normals[i-1]
			normals[i] = v0.scale(math.Cos(angle)).
				add(axis.cross(v0).scale(math.Sin(angle))).
				add(axis.scale(axis.dot(v0) * (1 - math.Cos(angle)))).norm()
		}
		// Re-orthogonalize against currT.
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

func (m *mgrpSubmesh) addGear(center, axis mgrpVec3, innerR, outerR, width float64, teeth int) {
	a := axis.norm()
	u, v := mgrpOrthoBasis(a)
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
		m.addOrientedBox(tc, radial, tang, a, mgrpVec3{toothDepth * 0.55, toothWidth * 0.5, width * 0.48})
	}
}

func (m *mgrpSubmesh) addSphere(center mgrpVec3, rx, ry, rz float64, stacks, slices int) {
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
			p := mgrpVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mgrpVec3{nx / rx, ny / ry, nz / rz}.norm()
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
