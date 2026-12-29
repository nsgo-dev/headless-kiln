package meshtr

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

const (
	mtspDefaultPreset   = "hoard"
	mtspDefaultScale    = 1.0
	mtspDefaultGems     = 12
	mtspDefaultChalices = 3
	mtspDefaultSeed     = int64(1)

	mtspMinGems     = 4
	mtspMaxGems     = 24
	mtspMinChalices = 0
	mtspMaxChalices = 6
)

var MeshtreasurepileCommand = &clikit.Command{
	Name:    "meshtreasurepile",
	Summary: "Generate procedural dragon gold hoard, pirate treasure cave pile, bullion stack, relic cluster, and cursed treasure mound GLBs",
	Define:  mtspDefine,
}

type mtspOptions struct {
	Preset   string
	Scale    float64
	Radius   float64
	Gems     int
	Chalices int
	Chest    bool
	Seed     int64
}

type mtspReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	Radius      float64    `json:"radius"`
	Gems        int        `json:"gems"`
	Chalices    int        `json:"chalices"`
	Chest       bool       `json:"chest"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtspResult struct {
	clikit.Result
	mtspReport
}

func mtspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		radius   float64
		gems     int
		chalices int
		chest    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtspDefaultPreset, "treasure pile `style`: hoard, pirate, bullion, relics, small, or cursed")
	fs.Float64Var(&scale, "scale", mtspDefaultScale, "uniform output `scale` multiplier (> 0)")
	fs.Float64Var(&radius, "radius", 0, "mound spread `radius` in meters (0 selects style default)")
	fs.IntVar(&gems, "gems", mtspDefaultGems, "number of faceted `gemstones` (4..24)")
	fs.IntVar(&chalices, "chalices", mtspDefaultChalices, "number of golden `chalices` or goblets (0..6)")
	fs.BoolVar(&chest, "chest", false, "include a half-buried open treasure chest")
	fs.Int64Var(&seed, "seed", mtspDefaultSeed, "deterministic PRNG `seed` for scatter and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh treasurepile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh treasurepile needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "hoard", "pirate", "bullion", "relics", "small", "cursed":
		default:
			return clikit.Usagef("-style must be hoard, pirate, bullion, relics, small, or cursed, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if gems < mtspMinGems || gems > mtspMaxGems {
			return clikit.Usagef("-gems must be in [%d, %d], got %d", mtspMinGems, mtspMaxGems, gems)
		}
		if chalices < mtspMinChalices || chalices > mtspMaxChalices {
			return clikit.Usagef("-chalices must be in [%d, %d], got %d", mtspMinChalices, mtspMaxChalices, chalices)
		}

		opts := mtspOptions{
			Preset:   preset,
			Scale:    scale,
			Radius:   radius,
			Gems:     gems,
			Chalices: chalices,
			Chest:    chest,
			Seed:     seed,
		}

		rep, err := mtspWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtspResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtreasurepile"},
			mtspReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, scale=%.2f, gems=%d, chalices=%d, chest=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Scale, rep.Gems, rep.Chalices, rep.Chest, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtspDefaultRadiusForPreset(preset string) float64 {
	switch preset {
	case "pirate":
		return 2.0
	case "bullion":
		return 1.6
	case "relics":
		return 1.5
	case "small":
		return 0.75
	case "cursed":
		return 1.9
	default: // hoard
		return 2.2
	}
}

type mtspNormalized struct {
	preset   string
	scale    float64
	radius   float64
	gems     int
	chalices int
	chest    bool
	seed     int64
}

func mtspNormalize(opts mtspOptions) (mtspNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtspDefaultPreset
	}
	switch preset {
	case "hoard", "pirate", "bullion", "relics", "small", "cursed":
	default:
		return mtspNormalized{}, fmt.Errorf("gen mesh treasurepile: unsupported style %q", opts.Preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mtspDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mtspNormalized{}, fmt.Errorf("gen mesh treasurepile: scale must be finite and > 0, got %v", opts.Scale)
	}
	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
		return mtspNormalized{}, fmt.Errorf("gen mesh treasurepile: radius must be finite and >= 0, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = mtspDefaultRadiusForPreset(preset)
	}
	gems := opts.Gems
	if gems < mtspMinGems || gems > mtspMaxGems {
		return mtspNormalized{}, fmt.Errorf("gen mesh treasurepile: gems must be in [%d, %d], got %d", mtspMinGems, mtspMaxGems, opts.Gems)
	}
	chalices := opts.Chalices
	if chalices < mtspMinChalices || chalices > mtspMaxChalices {
		return mtspNormalized{}, fmt.Errorf("gen mesh treasurepile: chalices must be in [%d, %d], got %d", mtspMinChalices, mtspMaxChalices, opts.Chalices)
	}
	return mtspNormalized{
		preset:   preset,
		scale:    scale,
		radius:   radius,
		gems:     gems,
		chalices: chalices,
		chest:    opts.Chest,
		seed:     opts.Seed,
	}, nil
}

// mtspRNG is a deterministic SplitMix64 PRNG so output is identical across platforms.
type mtspRNG struct {
	state uint64
}

func mtspNewRNG(seed int64) *mtspRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mtspRNG{state: s}
}

func (r *mtspRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtspRNG) float() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mtspRNG) rangef(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float()
}

type mtspSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtspBuckets struct {
	gold     *mtspSubmesh
	silver   *mtspSubmesh
	ruby     *mtspSubmesh
	emerald  *mtspSubmesh
	sapphire *mtspSubmesh
	wood     *mtspSubmesh
	iron     *mtspSubmesh
	relic    *mtspSubmesh
	stone    *mtspSubmesh
}

func mtspNewBuckets() mtspBuckets {
	return mtspBuckets{
		gold:     &mtspSubmesh{},
		silver:   &mtspSubmesh{},
		ruby:     &mtspSubmesh{},
		emerald:  &mtspSubmesh{},
		sapphire: &mtspSubmesh{},
		wood:     &mtspSubmesh{},
		iron:     &mtspSubmesh{},
		relic:    &mtspSubmesh{},
		stone:    &mtspSubmesh{},
	}
}

func mtspBuild(opts mtspOptions) (*scenemodel.Built, mtspReport, error) {
	cfg, err := mtspNormalize(opts)
	if err != nil {
		return nil, mtspReport{}, err
	}

	b := mtspNewBuckets()
	rng := mtspNewRNG(cfg.seed)

	switch cfg.preset {
	case "hoard":
		mtspBuildHoard(cfg, rng, b)
	case "pirate":
		mtspBuildPirate(cfg, rng, b)
	case "bullion":
		mtspBuildBullion(cfg, rng, b)
	case "relics":
		mtspBuildRelics(cfg, rng, b)
	case "small":
		mtspBuildSmall(cfg, rng, b)
	case "cursed":
		mtspBuildCursed(cfg, rng, b)
	}

	all := []*mtspSubmesh{b.gold, b.silver, b.ruby, b.emerald, b.sapphire, b.wood, b.iron, b.relic, b.stone}

	// Apply uniform scale.
	if math.Abs(cfg.scale-1.0) > 1e-9 {
		sf := float32(cfg.scale)
		for _, sm := range all {
			for i := range sm.positions {
				sm.positions[i].X *= sf
				sm.positions[i].Y *= sf
				sm.positions[i].Z *= sf
			}
		}
	}

	// Ground cleanly so boundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range all {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range all {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	// Build PBR materials for each material slot.
	goldMat := scenemodel.Material{
		Name:      "treasure_gold",
		BaseColor: math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.16, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.94,
	}
	if cfg.preset == "cursed" {
		goldMat.BaseColor = math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.12, W: 1.0}
		goldMat.Roughness = 0.36
		goldMat.Metallic = 0.85
	}

	silverMat := scenemodel.Material{
		Name:      "treasure_silver",
		BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.92,
	}
	rubyMat := scenemodel.Material{
		Name:      "treasure_ruby",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.04, Z: 0.10, W: 1.0},
		Roughness: 0.10,
		Metallic:  0.05,
	}
	emeraldMat := scenemodel.Material{
		Name:      "treasure_emerald",
		BaseColor: math3d.Vec4{X: 0.05, Y: 0.62, Z: 0.24, W: 1.0},
		Roughness: 0.10,
		Metallic:  0.05,
	}
	emeraldEmissive := false
	if cfg.preset == "cursed" {
		emeraldMat.BaseColor = math3d.Vec4{X: 0.08, Y: 0.82, Z: 0.34, W: 1.0}
		emeraldMat.Emissive = math3d.Vec3{X: 0.16, Y: 2.35, Z: 0.68}
		emeraldEmissive = true
	}
	sapphireMat := scenemodel.Material{
		Name:      "treasure_sapphire",
		BaseColor: math3d.Vec4{X: 0.05, Y: 0.18, Z: 0.78, W: 1.0},
		Roughness: 0.10,
		Metallic:  0.05,
	}
	woodMat := scenemodel.Material{
		Name:      "treasure_wood",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.06, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.04,
	}
	ironMat := scenemodel.Material{
		Name:      "treasure_iron",
		BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
		Roughness: 0.44,
		Metallic:  0.84,
	}
	relicMat := scenemodel.Material{
		Name:        "treasure_relic",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.88, Y: 0.62, Z: 0.14, W: 1.0},
		Roughness:   0.26,
		Metallic:    0.90,
	}
	if cfg.preset == "cursed" {
		relicMat.BaseColor = math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.14, W: 1.0}
		relicMat.Roughness = 0.42
	}
	stoneMat := scenemodel.Material{
		Name:      "treasure_stone",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.48, Z: 0.34, W: 1.0},
		Roughness: 0.84,
		Metallic:  0.04,
	}
	if cfg.preset == "cursed" {
		stoneMat.BaseColor = math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.25, W: 1.0}
		stoneMat.Roughness = 0.88
	} else if cfg.preset == "relics" {
		stoneMat.BaseColor = math3d.Vec4{X: 0.42, Y: 0.40, Z: 0.37, W: 1.0}
	}

	type mtspSlot struct {
		mesh *mtspSubmesh
		mat  scenemodel.Material
		emis bool
	}
	slots := []mtspSlot{
		{b.gold, goldMat, false},
		{b.silver, silverMat, false},
		{b.ruby, rubyMat, false},
		{b.emerald, emeraldMat, emeraldEmissive},
		{b.sapphire, sapphireMat, false},
		{b.wood, woodMat, false},
		{b.iron, ironMat, false},
		{b.relic, relicMat, false},
		{b.stone, stoneMat, false},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		if sl.emis {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("treasure_pile")
	if err := root.AddChild(node); err != nil {
		return nil, mtspReport{}, fmt.Errorf("gen mesh treasurepile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"treasure_pile": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "treasure_pile",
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

	rep := mtspReport{
		Preset:      cfg.preset,
		Scale:       cfg.scale,
		Radius:      cfg.radius,
		Gems:        cfg.gems,
		Chalices:    cfg.chalices,
		Chest:       cfg.chest || cfg.preset == "pirate",
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mtspCleanVec3(bMin),
		BoundsMax:   mtspCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtspWriteGLB(outPath string, opts mtspOptions) (mtspReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtspReport{}, errors.New("gen mesh treasurepile: output path is required")
	}
	built, rep, err := mtspBuild(opts)
	if err != nil {
		return mtspReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtspReport{}, fmt.Errorf("gen mesh treasurepile: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtspReport{}, fmt.Errorf("gen mesh treasurepile: mkdir: %w", err)
	}
	if err := mtspWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtspReport{}, fmt.Errorf("gen mesh treasurepile: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtreasurepile-*.tmp")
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

func mtspCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// ============================================================================
// Preset Builders
// ============================================================================

// mtspBuildHoard builds a dragon's sculpted undulating gold coin mound studded with
// oversized coin stacks, jeweled chalices, an ornate crown, faceted gems, and a half-buried gilded sword.
func mtspBuildHoard(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	H := R * 0.44
	phase := rng.rangef(0, math.Pi*2)

	heightAt := func(x, z float64) float64 {
		return mtspMoundHeight(x, z, R, H, phase, 0.14)
	}

	// Main sculpted gold coin mound.
	mtspAddSculptedMound(b.gold, R, H, 28, 12, phase, 0.14)

	// Scattered oversized coin stacks across the mound slopes and perimeter.
	stackCount := 26
	for i := 0; i < stackCount; i++ {
		ang := float64(i)*2.3999632 + rng.rangef(-0.18, 0.18)
		dist := R * math.Sqrt(rng.rangef(0.12, 0.94))
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		cy := heightAt(cx, cz) - 0.02
		if cy < 0 {
			cy = 0
		}
		coins := 3 + int(rng.nextUint64()%7)
		coinR := R * rng.rangef(0.032, 0.052)
		mtspAddCoinStack(b.gold, cx, cy, cz, coinR, coinR*0.26, coins, rng)
	}

	// Royal ornate crown perched near the summit.
	crownX := R * 0.10
	crownZ := R * 0.12
	crownY := heightAt(crownX, crownZ) - 0.02
	mtspAddCrown(b, crownX, crownY, crownZ, R*0.14, rng.rangef(0, math.Pi*2), 0.22, -0.14)

	// Half-buried gilded broadsword plunging diagonally out of the upper slope.
	swordX := -R * 0.24
	swordZ := -R * 0.14
	swordY := heightAt(swordX, swordZ) - R*0.08
	mtspAddGildedSword(b, swordX, swordY, swordZ, R*0.72, 0.55, 0.42, -0.30)

	// Jeweled royal chalices tilted naturally into the gold coins.
	for i := 0; i < cfg.chalices; i++ {
		ang := float64(i)*(math.Pi*2/math.Max(1, float64(cfg.chalices))) + 0.65 + rng.rangef(-0.22, 0.22)
		dist := R * rng.rangef(0.32, 0.66)
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		y := heightAt(x, z) - 0.02
		target := b.relic
		if i%2 == 1 {
			target = b.silver
		}
		mtspAddChalice(target, b, x, y, z, R*0.16, ang+0.4, rng.rangef(0.28, 0.78), rng.rangef(-0.22, 0.22))
	}

	// Faceted rubies, emeralds, and sapphires scattered over the mound.
	mtspScatterGems(b, cfg.gems, R*0.18, R*0.86, heightAt, R*0.062, false, rng)

	// Optional half-buried open treasure chest.
	if cfg.chest {
		chestX := R * 0.42
		chestZ := -R * 0.34
		chestY := heightAt(chestX, chestZ) - R*0.06
		if chestY < 0 {
			chestY = 0
		}
		mtspAddOpenChest(b, chestX, chestY, chestZ, R*0.42, -0.75, 0.14, -0.10, rng)
	}
}

// mtspBuildPirate builds an overflowing open iron-banded wooden pirate chest pouring
// gold doubloons, pearl necklaces, spyglass, and silver chalices onto a cave sand mound.
func mtspBuildPirate(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	H := R * 0.30
	phase := rng.rangef(0, math.Pi*2)

	sandHeight := func(x, z float64) float64 {
		return mtspMoundHeight(x, z, R, H, phase, 0.10)
	}

	// Coastal cave sand/stone mound base.
	mtspAddSculptedMound(b.stone, R, H, 26, 10, phase, 0.10)

	// Cascading apron of gold doubloons pouring forward (+Z) from the chest.
	coinApronR := R * 0.72
	coinApronH := R * 0.20
	apronCX := 0.0
	apronCZ := R * 0.22
	mtspAddSculptedMoundAt(b.gold, apronCX, H*0.26, apronCZ, coinApronR, coinApronH, 22, 8, phase+1.1, 0.16)

	surfaceHeight := func(x, z float64) float64 {
		hSand := sandHeight(x, z)
		hCoin := H*0.26 + mtspMoundHeight(x-apronCX, z-apronCZ, coinApronR, coinApronH, phase+1.1, 0.16)
		if hCoin > hSand {
			return hCoin
		}
		return hSand
	}

	// Main overflowing open iron-banded wooden pirate chest tilted slightly forward.
	chestY := sandHeight(0, -R*0.18) - R*0.04
	if chestY < 0.02 {
		chestY = 0.02
	}
	mtspAddOpenChest(b, 0, chestY, -R*0.18, R*0.56, 0.12, 0.10, 0.05, rng)

	// Draped pearl necklaces spilling over the chest rim onto the coin cascade.
	mtspAddPearlNecklace(b.silver, -R*0.16, chestY+R*0.22, R*0.04, R*0.22, surfaceHeight(-R*0.18, R*0.26), R*0.28, 12, R*0.022)
	mtspAddPearlNecklace(b.silver, R*0.18, chestY+R*0.20, R*0.02, R*0.24, surfaceHeight(R*0.22, R*0.24), R*0.24, 11, R*0.020)

	// Telescoping brass & silver spyglass resting on the sand/coins.
	sgX := -R * 0.44
	sgZ := R * 0.34
	mtspAddSpyglass(b, sgX, surfaceHeight(sgX, sgZ)+R*0.025, sgZ, R*0.42, 0.58)

	// Scattered gold doubloon stacks along the cascade.
	for i := 0; i < 20; i++ {
		ang := rng.rangef(-0.35, math.Pi+0.35)
		dist := R * rng.rangef(0.24, 0.86)
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist * 0.92
		cy := surfaceHeight(cx, cz) - 0.015
		if cy < 0 {
			cy = 0
		}
		coins := 3 + int(rng.nextUint64()%6)
		coinR := R * rng.rangef(0.030, 0.048)
		mtspAddCoinStack(b.gold, cx, cy, cz, coinR, coinR*0.26, coins, rng)
	}

	// Silver and gilded chalices spilled around the chest.
	for i := 0; i < cfg.chalices; i++ {
		ang := rng.rangef(0.15, math.Pi-0.15)
		dist := R * rng.rangef(0.36, 0.72)
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		y := surfaceHeight(x, z) - 0.015
		target := b.silver
		if i%3 == 2 {
			target = b.relic
		}
		mtspAddChalice(target, b, x, y, z, R*0.15, ang, rng.rangef(0.55, 1.15), rng.rangef(-0.2, 0.2))
	}

	// Faceted gemstones glittering in the coin cascade.
	mtspScatterGems(b, cfg.gems, R*0.16, R*0.80, surfaceHeight, R*0.056, false, rng)

	// Secondary half-buried coffer if -chest is explicitly enabled.
	if cfg.chest {
		sx := R * 0.50
		sz := -R * 0.36
		sy := sandHeight(sx, sz) - R*0.04
		if sy < 0 {
			sy = 0
		}
		mtspAddOpenChest(b, sx, sy, sz, R*0.34, -0.85, 0.16, -0.12, rng)
	}
}

// mtspBuildBullion builds a bank/vault pyramid stack of beveled gleaming gold bullion bars
// on a wooden shipping pallet surrounded by scattered coins and optional chalices/chest.
func mtspBuildBullion(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	palletW := R * 1.12
	palletD := R * 1.12
	palletH := R * 0.11

	// Slatted wooden pallet grounded at y=0.
	mtspAddWoodenPallet(b.wood, b.iron, 0, 0, 0, palletW, palletH, palletD)

	// Multi-tier staggered pyramid of beveled 24k gold bullion bars.
	barL := palletW * 0.23
	barW := palletW * 0.12
	barH := palletW * 0.075
	gap := palletW * 0.014

	tiers := []struct {
		rows int
		cols int
		rotY float64
	}{
		{4, 3, 0},
		{3, 3, math.Pi * 0.5},
		{2, 2, 0},
		{1, 2, math.Pi * 0.5},
		{1, 1, 0},
	}

	yCursor := palletH
	for _, tier := range tiers {
		stepX := barL + gap
		stepZ := barW + gap
		if math.Abs(tier.rotY) > 0.1 {
			stepX, stepZ = stepZ, stepX
		}
		for r := 0; r < tier.rows; r++ {
			for c := 0; c < tier.cols; c++ {
				ox := (float64(c) - float64(tier.cols-1)*0.5) * stepX
				oz := (float64(r) - float64(tier.rows-1)*0.5) * stepZ
				jitterY := rng.rangef(-0.03, 0.03)
				mtspAddBeveledBar(b.gold, ox, yCursor, oz, barL, barH, barW, tier.rotY+jitterY)
			}
		}
		yCursor += barH * 0.98
	}

	// Loose gold bullion bars and coin stacks scattered around the pallet perimeter.
	for i := 0; i < 6; i++ {
		ang := float64(i)*(math.Pi*2/6.0) + 0.35 + rng.rangef(-0.18, 0.18)
		dist := R * rng.rangef(0.72, 0.94)
		bx := math.Cos(ang) * dist
		bz := math.Sin(ang) * dist
		mtspAddBeveledBar(b.gold, bx, 0, bz, barL*0.95, barH*0.95, barW*0.95, ang+rng.rangef(-0.5, 0.5))
	}

	for i := 0; i < 16; i++ {
		ang := float64(i)*2.3999632 + rng.rangef(-0.15, 0.15)
		dist := R * rng.rangef(0.66, 0.98)
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		coins := 3 + int(rng.nextUint64()%7)
		mtspAddCoinStack(b.gold, cx, 0, cz, R*0.042, R*0.012, coins, rng)
	}

	// Chalices placed on the pallet corners or floor.
	for i := 0; i < cfg.chalices; i++ {
		ang := float64(i)*(math.Pi*2/math.Max(1, float64(cfg.chalices))) + 0.78
		dist := R * 0.76
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		target := b.silver
		if i%2 == 0 {
			target = b.relic
		}
		mtspAddChalice(target, b, x, 0, z, R*0.18, ang, 0, 0)
	}

	// Scattered faceted gemstones around the vault pallet.
	floorHeight := func(x, z float64) float64 {
		if math.Abs(x) < palletW*0.48 && math.Abs(z) < palletD*0.48 {
			return palletH
		}
		return 0
	}
	mtspScatterGems(b, cfg.gems, R*0.64, R*0.96, floorHeight, R*0.055, false, rng)

	if cfg.chest {
		mtspAddOpenChest(b, R*0.72, 0, -R*0.62, R*0.44, -0.78, 0, 0, rng)
	}
}

// mtspBuildRelics builds a clustered museum/dungeon stepped stone pedestal hoard of
// gilded amphorae, jeweled crown, ornate chalices, and gemstone clusters.
func mtspBuildRelics(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	tier1H := R * 0.16
	tier2H := R * 0.18
	tier1R := R * 0.92
	tier2R := R * 0.56

	// Stepped octagonal stone pedestal.
	mtspAddCylinder(b.stone, 0, 0, 0, tier1R, tier1R*0.96, tier1H, 8, true, true)
	mtspAddCylinder(b.stone, 0, tier1H, 0, tier2R, tier2R*0.94, tier2H, 8, true, true)

	// Shallow golden coin bed across the upper pedestal.
	topY := tier1H + tier2H
	mtspAddSculptedMoundAt(b.gold, 0, topY-0.01, 0, tier2R*0.86, R*0.12, 20, 6, 0.4, 0.08)

	// Central ornate jeweled crown resting on the summit.
	mtspAddCrown(b, 0, topY+R*0.10, 0, R*0.20, 0.25, 0.06, -0.04)

	// Classical gilded amphorae arranged around the lower pedestal tier.
	amphoraCount := 4
	for i := 0; i < amphoraCount; i++ {
		ang := float64(i)*(math.Pi*2/float64(amphoraCount)) + 0.35
		dist := (tier2R + tier1R) * 0.50
		ax := math.Cos(ang) * dist
		az := math.Sin(ang) * dist
		mtspAddAmphora(b.relic, b.gold, ax, tier1H, az, R*0.30, ang+rng.rangef(-0.2, 0.2))
	}

	// Ornate chalices alternating on the lower and upper tiers.
	for i := 0; i < cfg.chalices; i++ {
		ang := float64(i)*(math.Pi*2/math.Max(1, float64(cfg.chalices))) + 0.95
		dist := (tier2R + tier1R) * 0.48
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		target := b.relic
		if i%2 == 1 {
			target = b.silver
		}
		mtspAddChalice(target, b, x, tier1H, z, R*0.19, ang, 0, 0)
	}

	// Coin stacks around the lower tier.
	for i := 0; i < 14; i++ {
		ang := float64(i)*2.3999632 + 0.5
		dist := R * rng.rangef(0.58, 0.86)
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		coins := 3 + int(rng.nextUint64()%6)
		mtspAddCoinStack(b.gold, cx, tier1H, cz, R*0.044, R*0.013, coins, rng)
	}

	// Gemstone clusters across both pedestal tiers.
	pedestalHeight := func(x, z float64) float64 {
		d := math.Hypot(x, z)
		if d < tier2R*0.88 {
			return topY + mtspMoundHeight(x, z, tier2R*0.86, R*0.12, 0.4, 0.08)
		}
		if d < tier1R*0.92 {
			return tier1H
		}
		return 0
	}
	mtspScatterGems(b, cfg.gems, R*0.24, R*0.84, pedestalHeight, R*0.068, false, rng)

	if cfg.chest {
		mtspAddOpenChest(b, R*0.78, 0, R*0.52, R*0.42, 0.65, 0, 0, rng)
	}
}

// mtspBuildSmall builds a compact tabletop/corner scatter pile of stacked gold coins,
// faceted ruby/emerald/sapphire gems, and silver/golden goblets.
func mtspBuildSmall(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	H := R * 0.34
	phase := rng.rangef(0, math.Pi*2)

	heightAt := func(x, z float64) float64 {
		return mtspMoundHeight(x, z, R, H, phase, 0.12)
	}

	mtspAddSculptedMound(b.gold, R, H, 20, 8, phase, 0.12)

	// Crisp stacked gold coin columns.
	for i := 0; i < 14; i++ {
		ang := float64(i)*2.3999632 + rng.rangef(-0.14, 0.14)
		dist := R * math.Sqrt(rng.rangef(0.10, 0.90))
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		cy := heightAt(cx, cz) - 0.01
		if cy < 0 {
			cy = 0
		}
		coins := 4 + int(rng.nextUint64()%7)
		coinR := R * rng.rangef(0.055, 0.082)
		mtspAddCoinStack(b.gold, cx, cy, cz, coinR, coinR*0.25, coins, rng)
	}

	// Silver goblet(s) tucked into the compact pile.
	for i := 0; i < cfg.chalices; i++ {
		ang := float64(i)*(math.Pi*2/math.Max(1, float64(cfg.chalices))) + 0.4
		dist := R * rng.rangef(0.32, 0.68)
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		y := heightAt(x, z) - 0.01
		target := b.silver
		if i%2 == 1 {
			target = b.relic
		}
		mtspAddChalice(target, b, x, y, z, R*0.28, ang, rng.rangef(0.35, 0.90), rng.rangef(-0.15, 0.15))
	}

	// Faceted gemstones around the tabletop pile.
	mtspScatterGems(b, cfg.gems, R*0.16, R*0.86, heightAt, R*0.092, false, rng)

	if cfg.chest {
		mtspAddOpenChest(b, -R*0.42, 0, -R*0.36, R*0.52, 0.55, 0.08, 0.06, rng)
	}
}

// mtspBuildCursed builds a dark tarnished Aztec/pirate gold coin mound around a carved
// stone skull medallion with eerie glowing emerald gems.
func mtspBuildCursed(cfg mtspNormalized, rng *mtspRNG, b mtspBuckets) {
	R := cfg.radius
	H := R * 0.40
	phase := rng.rangef(0, math.Pi*2)

	heightAt := func(x, z float64) float64 {
		return mtspMoundHeight(x, z, R, H, phase, 0.16)
	}

	// Dark tarnished gold coin mound.
	mtspAddSculptedMound(b.gold, R, H, 26, 11, phase, 0.16)

	// Carved stone skull medallion tilted prominently at the summit with glowing emerald eyes.
	skullY := heightAt(0, 0) - R*0.02
	mtspAddSkullMedallion(b, 0, skullY, 0, R*0.34, 0.18, -0.45)

	// Ring of weathered obsidian/stone ritual border slabs around the mound base.
	for i := 0; i < 8; i++ {
		ang := float64(i)*(math.Pi*2/8.0) + rng.rangef(-0.12, 0.12)
		dist := R * rng.rangef(0.84, 0.98)
		sx := math.Cos(ang) * dist
		sz := math.Sin(ang) * dist
		mtspAddBox(b.stone, sx, R*0.04, sz, R*0.11, R*0.05, R*0.07, ang+0.4, rng.rangef(-0.15, 0.15), rng.rangef(-0.15, 0.15))
	}

	// Ancient tarnished coin stacks.
	for i := 0; i < 22; i++ {
		ang := float64(i)*2.3999632 + rng.rangef(-0.16, 0.16)
		dist := R * math.Sqrt(rng.rangef(0.22, 0.90))
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		cy := heightAt(cx, cz) - 0.015
		if cy < 0 {
			cy = 0
		}
		coins := 3 + int(rng.nextUint64()%7)
		coinR := R * rng.rangef(0.034, 0.052)
		mtspAddCoinStack(b.gold, cx, cy, cz, coinR, coinR*0.26, coins, rng)
	}

	// Tarnished ceremonial chalices.
	for i := 0; i < cfg.chalices; i++ {
		ang := float64(i)*(math.Pi*2/math.Max(1, float64(cfg.chalices))) + 0.55
		dist := R * rng.rangef(0.38, 0.68)
		x := math.Cos(ang) * dist
		z := math.Sin(ang) * dist
		y := heightAt(x, z) - 0.02
		mtspAddChalice(b.relic, b, x, y, z, R*0.16, ang, rng.rangef(0.35, 0.85), rng.rangef(-0.2, 0.2))
	}

	// Glowing cursed emerald gems (dominant) plus a few dark rubies/sapphires.
	mtspScatterGems(b, cfg.gems, R*0.24, R*0.86, heightAt, R*0.068, true, rng)

	if cfg.chest {
		chestX := -R * 0.44
		chestZ := -R * 0.36
		chestY := heightAt(chestX, chestZ) - R*0.05
		if chestY < 0 {
			chestY = 0
		}
		mtspAddOpenChest(b, chestX, chestY, chestZ, R*0.42, 0.72, 0.14, 0.10, rng)
	}
}

// ============================================================================
// Prop & Sub-Assembly Builders
// ============================================================================

func mtspMoundHeight(x, z, radius, height, phase, ripple float64) float64 {
	if radius <= 0 {
		return 0
	}
	d := math.Hypot(x, z) / radius
	if d >= 1.0 {
		return 0
	}
	// Smooth cosine dome with multi-harmonic organic undulations.
	base := 0.5 * (1.0 + math.Cos(math.Pi*d))
	ang := math.Atan2(z, x)
	und := 1.0 + ripple*(0.55*math.Sin(3.0*ang+phase)*d*(1.0-d)*4.0+
		0.30*math.Cos(5.0*ang-phase*1.7)*d*(1.0-d)*4.0+
		0.15*math.Sin(d*math.Pi*4.0+phase))
	h := height * base * und
	if h < 0 {
		return 0
	}
	return h
}

func mtspAddSculptedMound(sm *mtspSubmesh, radius, height float64, radialSegs, ringSegs int, phase, ripple float64) {
	mtspAddSculptedMoundAt(sm, 0, 0, 0, radius, height, radialSegs, ringSegs, phase, ripple)
}

func mtspAddSculptedMoundAt(sm *mtspSubmesh, cx, cy, cz, radius, height float64, radialSegs, ringSegs int, phase, ripple float64) {
	if radialSegs < 8 {
		radialSegs = 8
	}
	if ringSegs < 3 {
		ringSegs = 3
	}

	ringPt := func(ring, seg int) math3d.Vec3 {
		t := float64(ring) / float64(ringSegs)
		ang := float64(seg%radialSegs) * (math.Pi * 2 / float64(radialSegs))
		r := radius * t
		lx := math.Cos(ang) * r
		lz := math.Sin(ang) * r
		ly := mtspMoundHeight(lx, lz, radius, height, phase, ripple)
		if ring == ringSegs {
			ly = 0
		}
		return math3d.Vec3{X: float32(cx + lx), Y: float32(cy + ly), Z: float32(cz + lz)}
	}

	centerTop := math3d.Vec3{X: float32(cx), Y: float32(cy + mtspMoundHeight(0, 0, radius, height, phase, ripple)), Z: float32(cz)}
	centerBot := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}

	// Inner fan from apex to ring 1.
	for s := 0; s < radialSegs; s++ {
		p1 := ringPt(1, s)
		p2 := ringPt(1, s+1)
		mtspAddTri(sm, centerTop, p2, p1)
	}

	// Concentric rings from 1..ringSegs.
	for r := 1; r < ringSegs; r++ {
		for s := 0; s < radialSegs; s++ {
			a := ringPt(r, s)
			b := ringPt(r, s+1)
			c := ringPt(r+1, s+1)
			d := ringPt(r+1, s)
			mtspAddQuad(sm, a, b, c, d)
		}
	}

	// Flat bottom cap closing the mound.
	for s := 0; s < radialSegs; s++ {
		p1 := ringPt(ringSegs, s)
		p2 := ringPt(ringSegs, s+1)
		mtspAddTri(sm, centerBot, p1, p2)
	}
}

func mtspAddCoinStack(sm *mtspSubmesh, x, y, z, coinR, coinH float64, count int, rng *mtspRNG) {
	if count < 1 {
		count = 1
	}
	ox, oz := x, z
	for i := 0; i < count; i++ {
		if i > 0 {
			ox += rng.rangef(-coinR*0.14, coinR*0.14)
			oz += rng.rangef(-coinR*0.14, coinR*0.14)
		}
		mtspAddCylinder(sm, ox, y+float64(i)*coinH, oz, coinR, coinR*0.98, coinH*0.94, 10, true, i == 0)
	}
}

func mtspAddFacetedGem(sm *mtspSubmesh, cx, cy, cz, radius, yaw, pitch, roll float64) {
	// Brilliant-cut hexagonal gemstone: flat crown table, sloped crown facets, girdle, pointed pavilion.
	sides := 6
	tableR := radius * 0.52
	girdleR := radius
	tableY := radius * 0.42
	girdleY := radius * 0.08
	pavilionY := -radius * 0.58

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, roll)
	}

	topCenter := xf(0, tableY, 0)
	botApex := xf(0, pavilionY, 0)

	for i := 0; i < sides; i++ {
		a0 := float64(i) * (math.Pi * 2 / float64(sides))
		a1 := float64(i+1) * (math.Pi * 2 / float64(sides))

		t0 := xf(math.Cos(a0)*tableR, tableY, math.Sin(a0)*tableR)
		t1 := xf(math.Cos(a1)*tableR, tableY, math.Sin(a1)*tableR)
		g0 := xf(math.Cos(a0)*girdleR, girdleY, math.Sin(a0)*girdleR)
		g1 := xf(math.Cos(a1)*girdleR, girdleY, math.Sin(a1)*girdleR)

		// Crown table fan.
		mtspAddTri(sm, topCenter, t1, t0)
		// Crown bevel quad.
		mtspAddQuad(sm, t0, t1, g1, g0)
		// Pavilion facet triangle.
		mtspAddTri(sm, g0, g1, botApex)
	}
}

func mtspScatterGems(b mtspBuckets, count int, minR, maxR float64, heightAt func(x, z float64) float64, gemSize float64, preferEmerald bool, rng *mtspRNG) {
	for i := 0; i < count; i++ {
		ang := float64(i)*2.3999632 + rng.rangef(-0.22, 0.22)
		t := float64(i+1) / float64(count+1)
		dist := minR + (maxR-minR)*math.Sqrt(t)
		gx := math.Cos(ang) * dist
		gz := math.Sin(ang) * dist
		gy := heightAt(gx, gz) + gemSize*0.22
		sz := gemSize * rng.rangef(0.76, 1.32)

		var target *mtspSubmesh
		if preferEmerald {
			switch i % 5 {
			case 3:
				target = b.ruby
			case 4:
				target = b.sapphire
			default:
				target = b.emerald
			}
		} else {
			switch i % 3 {
			case 0:
				target = b.ruby
			case 1:
				target = b.emerald
			default:
				target = b.sapphire
			}
		}
		mtspAddFacetedGem(target, gx, gy, gz, sz, rng.rangef(0, math.Pi*2), rng.rangef(-0.5, 0.5), rng.rangef(-0.5, 0.5))
	}
}

func mtspAddChalice(body *mtspSubmesh, b mtspBuckets, cx, cy, cz, height, yaw, pitch, roll float64) {
	// Ornate goblet lathe profile: wide foot, stem with knop, flared cup bowl, lip rim.
	profile := [][2]float64{
		{height * 0.26, 0.00},
		{height * 0.24, height * 0.05},
		{height * 0.11, height * 0.12},
		{height * 0.06, height * 0.24},
		{height * 0.11, height * 0.34}, // stem knop
		{height * 0.06, height * 0.44},
		{height * 0.16, height * 0.56},
		{height * 0.28, height * 0.78},
		{height * 0.32, height * 0.96},
		{height * 0.28, height * 1.00},
		{height * 0.24, height * 0.88},
		{height * 0.14, height * 0.62},
	}
	mtspAddLathe(body, profile, 14, cx, cy, cz, yaw, pitch, roll, true, true)

	// 4 small inset gemstones around the cup belly.
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi * 0.5)
		p := mtspTransformPoint(math.Cos(ang)*height*0.29, height*0.80, math.Sin(ang)*height*0.29, cx, cy, cz, yaw, pitch, roll)
		gemBucket := b.ruby
		if i%2 == 1 {
			gemBucket = b.emerald
		}
		mtspAddFacetedGem(gemBucket, float64(p.X), float64(p.Y), float64(p.Z), height*0.055, ang, 0.2, 0)
	}
}

func mtspAddCrown(b mtspBuckets, cx, cy, cz, radius, yaw, pitch, roll float64) {
	bandH := radius * 0.48
	profile := [][2]float64{
		{radius * 0.96, 0},
		{radius * 1.03, bandH * 0.14},
		{radius * 0.98, bandH * 0.30},
		{radius * 1.04, bandH * 0.82},
		{radius * 1.06, bandH},
		{radius * 0.90, bandH},
		{radius * 0.88, 0},
	}
	mtspAddLathe(b.relic, profile, 18, cx, cy, cz, yaw, pitch, roll, false, false)

	// 6 royal spires around the upper crown rim with alternating gemstones.
	spires := 6
	for i := 0; i < spires; i++ {
		ang := float64(i) * (math.Pi * 2 / float64(spires))
		lx := math.Cos(ang) * radius * 0.98
		lz := math.Sin(ang) * radius * 0.98
		tip := mtspTransformPoint(lx*1.04, bandH+radius*0.42, lz*1.04, cx, cy, cz, yaw, pitch, roll)
		aL := ang - 0.22
		aR := ang + 0.22
		baseL := mtspTransformPoint(math.Cos(aL)*radius*0.98, bandH*0.92, math.Sin(aL)*radius*0.98, cx, cy, cz, yaw, pitch, roll)
		baseR := mtspTransformPoint(math.Cos(aR)*radius*0.98, bandH*0.92, math.Sin(aR)*radius*0.98, cx, cy, cz, yaw, pitch, roll)
		inL := mtspTransformPoint(math.Cos(aL)*radius*0.90, bandH*0.92, math.Sin(aL)*radius*0.90, cx, cy, cz, yaw, pitch, roll)
		inR := mtspTransformPoint(math.Cos(aR)*radius*0.90, bandH*0.92, math.Sin(aR)*radius*0.90, cx, cy, cz, yaw, pitch, roll)
		mtspAddTri(b.relic, baseL, baseR, tip)
		mtspAddTri(b.relic, inR, tip, inL)

		gp := mtspTransformPoint(math.Cos(ang)*radius*1.05, bandH*0.52, math.Sin(ang)*radius*1.05, cx, cy, cz, yaw, pitch, roll)
		gemBucket := b.ruby
		if i%3 == 1 {
			gemBucket = b.sapphire
		} else if i%3 == 2 {
			gemBucket = b.emerald
		}
		mtspAddFacetedGem(gemBucket, float64(gp.X), float64(gp.Y), float64(gp.Z), radius*0.14, ang, 0, 0)
	}
}

func mtspAddGildedSword(b mtspBuckets, cx, cy, cz, length, yaw, pitch, roll float64) {
	// Blade extending from y=0 (buried in hoard) up to crossguard at y=0.68*length, hilt above.
	bladeH := length * 0.68
	guardY := bladeH
	gripH := length * 0.24

	// Tapered diamond-section silver blade.
	bladeW := length * 0.048
	bladeT := length * 0.016
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, roll)
	}
	b0 := xf(-bladeW*0.6, 0, 0)
	b1 := xf(0, 0, bladeT*0.7)
	b2 := xf(bladeW*0.6, 0, 0)
	b3 := xf(0, 0, -bladeT*0.7)
	t0 := xf(-bladeW, bladeH, 0)
	t1 := xf(0, bladeH, bladeT)
	t2 := xf(bladeW, bladeH, 0)
	t3 := xf(0, bladeH, -bladeT)
	mtspAddQuad(b.silver, b0, b1, t1, t0)
	mtspAddQuad(b.silver, b1, b2, t2, t1)
	mtspAddQuad(b.silver, b2, b3, t3, t2)
	mtspAddQuad(b.silver, b3, b0, t0, t3)

	// Ornate gilded crossguard.
	guardCenter := xf(0, guardY, 0)
	mtspAddBox(b.relic, float64(guardCenter.X), float64(guardCenter.Y), float64(guardCenter.Z), length*0.16, length*0.024, length*0.028, yaw, pitch, roll)

	// Leather/iron wrapped grip.
	gripCenter := xf(0, guardY+gripH*0.5, 0)
	mtspAddBox(b.iron, float64(gripCenter.X), float64(gripCenter.Y), float64(gripCenter.Z), length*0.022, gripH*0.5, length*0.020, yaw, pitch, roll)

	// Gilded pommel with ruby inset.
	pommelCenter := xf(0, guardY+gripH+length*0.035, 0)
	mtspAddFacetedGem(b.relic, float64(pommelCenter.X), float64(pommelCenter.Y), float64(pommelCenter.Z), length*0.048, yaw, pitch, roll)
	mtspAddFacetedGem(b.ruby, float64(pommelCenter.X), float64(pommelCenter.Y)+length*0.02, float64(pommelCenter.Z), length*0.028, yaw, pitch, roll)
}

func mtspAddOpenChest(b mtspBuckets, cx, cy, cz, width, yaw, pitch, roll float64, rng *mtspRNG) {
	// Open iron-banded oak treasure chest with overflowing gold coins inside and open curved lid.
	W := width
	D := width * 0.64
	H := width * 0.46
	wall := width * 0.055

	xfBox := func(sm *mtspSubmesh, lx, ly, lz, hx, hy, hz float64) {
		p := mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, roll)
		mtspAddBox(sm, float64(p.X), float64(p.Y), float64(p.Z), hx, hy, hz, yaw, pitch, roll)
	}

	// Chest bottom + 4 walls (open top so coins overflow).
	xfBox(b.wood, 0, wall*0.5, 0, W*0.5, wall*0.5, D*0.5)
	xfBox(b.wood, 0, H*0.5, D*0.5-wall*0.5, W*0.5, H*0.5, wall*0.5)  // front wall
	xfBox(b.wood, 0, H*0.5, -D*0.5+wall*0.5, W*0.5, H*0.5, wall*0.5) // back wall
	xfBox(b.wood, -W*0.5+wall*0.5, H*0.5, 0, wall*0.5, H*0.5, D*0.5) // left wall
	xfBox(b.wood, W*0.5-wall*0.5, H*0.5, 0, wall*0.5, H*0.5, D*0.5)  // right wall

	// Forged iron vertical bands, rim trim, and front lockplate.
	for _, bx := range []float64{-W * 0.44, -W * 0.16, W * 0.16, W * 0.44} {
		xfBox(b.iron, bx, H*0.5, D*0.5+wall*0.08, W*0.032, H*0.50, wall*0.18)
		xfBox(b.iron, bx, H*0.5, -D*0.5-wall*0.08, W*0.032, H*0.50, wall*0.18)
	}
	xfBox(b.iron, 0, H*0.95, D*0.5+wall*0.10, W*0.51, wall*0.32, wall*0.18)
	xfBox(b.iron, 0, H*0.72, D*0.5+wall*0.22, W*0.09, H*0.18, wall*0.20) // lockplate

	// Open barrel-vaulted lid hinged at the back upper edge (tilted back ~102 deg).
	lidHingeY := H
	lidHingeZ := -D * 0.5
	lidLen := D * 0.96
	lidThick := H * 0.28
	// Propped back and upward behind the chest.
	lidCenterY := lidHingeY + lidLen*0.48
	lidCenterZ := lidHingeZ - lidLen*0.18
	lidP := mtspTransformPoint(0, lidCenterY, lidCenterZ, cx, cy, cz, yaw, pitch, roll)
	mtspAddBox(b.wood, float64(lidP.X), float64(lidP.Y), float64(lidP.Z), W*0.50, lidLen*0.5, lidThick*0.5, yaw, pitch-0.34, roll)

	// Iron straps on the open lid.
	for _, bx := range []float64{-W * 0.44, 0, W * 0.44} {
		sp := mtspTransformPoint(bx, lidCenterY, lidCenterZ-lidThick*0.52, cx, cy, cz, yaw, pitch, roll)
		mtspAddBox(b.iron, float64(sp.X), float64(sp.Y), float64(sp.Z), W*0.036, lidLen*0.51, wall*0.22, yaw, pitch-0.34, roll)
	}

	// Overflowing mound of gold coins heaped inside the chest and spilling over the front rim.
	coinHeapP := mtspTransformPoint(0, H*0.78, D*0.04, cx, cy, cz, yaw, pitch, roll)
	mtspAddSculptedMoundAt(b.gold, float64(coinHeapP.X), float64(coinHeapP.Y), float64(coinHeapP.Z), W*0.46, H*0.46, 16, 6, 0.7, 0.14)

	// Several jewel gems glittering right atop the chest coin heap.
	for i := 0; i < 4; i++ {
		lx := rng.rangef(-W*0.30, W*0.30)
		lz := rng.rangef(-D*0.22, D*0.28)
		gp := mtspTransformPoint(lx, H*1.12, lz, cx, cy, cz, yaw, pitch, roll)
		gemBucket := b.ruby
		if i%2 == 1 {
			gemBucket = b.emerald
		}
		mtspAddFacetedGem(gemBucket, float64(gp.X), float64(gp.Y), float64(gp.Z), W*0.065, rng.rangef(0, math.Pi*2), 0.25, -0.2)
	}
}

func mtspAddAmphora(body, trim *mtspSubmesh, cx, cy, cz, height, yaw float64) {
	profile := [][2]float64{
		{height * 0.16, 0.00},
		{height * 0.13, height * 0.08},
		{height * 0.24, height * 0.30},
		{height * 0.30, height * 0.52},
		{height * 0.24, height * 0.68},
		{height * 0.11, height * 0.78},
		{height * 0.10, height * 0.90},
		{height * 0.16, height * 0.98},
		{height * 0.13, height * 1.00},
		{height * 0.09, height * 0.88},
	}
	mtspAddLathe(body, profile, 14, cx, cy, cz, yaw, 0, 0, true, true)

	// Twin arched handles on left and right sides.
	for _, side := range []float64{-1.0, 1.0} {
		hx := side * height * 0.28
		p1 := mtspTransformPoint(hx*0.78, height*0.58, 0, cx, cy, cz, yaw, 0, 0)
		p2 := mtspTransformPoint(hx, height*0.76, 0, cx, cy, cz, yaw, 0, 0)
		p3 := mtspTransformPoint(side*height*0.13, height*0.88, 0, cx, cy, cz, yaw, 0, 0)
		mtspAddTubeSegment(trim, p1, p2, height*0.028, 6)
		mtspAddTubeSegment(trim, p2, p3, height*0.026, 6)
	}
}

func mtspAddSpyglass(b mtspBuckets, cx, cy, cz, length, yaw float64) {
	// Three telescoping brass/gold tubes with silver collar rings lying horizontally.
	segs := []struct {
		off float64
		len float64
		r   float64
	}{
		{-length * 0.32, length * 0.38, length * 0.075},
		{length * 0.02, length * 0.32, length * 0.060},
		{length * 0.30, length * 0.26, length * 0.045},
	}
	for _, s := range segs {
		p0 := mtspTransformPoint(s.off-s.len*0.5, 0, 0, cx, cy, cz, yaw, 0, 0)
		p1 := mtspTransformPoint(s.off+s.len*0.5, 0, 0, cx, cy, cz, yaw, 0, 0)
		mtspAddTubeSegment(b.relic, p0, p1, s.r, 10)
		ringEnd := mtspTransformPoint(s.off+s.len*0.5+length*0.025, 0, 0, cx, cy, cz, yaw, 0, 0)
		mtspAddTubeSegment(b.silver, p1, ringEnd, s.r*1.12, 10)
	}
}

func mtspAddPearlNecklace(sm *mtspSubmesh, x0, y0, z0, x1, y1, z1 float64, pearls int, pearlR float64) {
	if pearls < 4 {
		pearls = 4
	}
	for i := 0; i < pearls; i++ {
		t := float64(i) / float64(pearls-1)
		sag := math.Sin(math.Pi*t) * 0.08
		px := x0 + (x1-x0)*t
		py := y0 + (y1-y0)*t - sag
		pz := z0 + (z1-z0)*t + math.Sin(math.Pi*t)*0.06
		if py < pearlR {
			py = pearlR
		}
		mtspAddFacetedGem(sm, px, py, pz, pearlR, float64(i)*0.5, 0, 0)
	}
}

func mtspAddWoodenPallet(wood, iron *mtspSubmesh, cx, cy, cz, w, h, d float64) {
	runnerH := h * 0.58
	slatH := h - runnerH
	// 3 bottom stringer runners.
	for _, rx := range []float64{-w * 0.42, 0, w * 0.42} {
		mtspAddBox(wood, cx+rx, cy+runnerH*0.5, cz, w*0.055, runnerH*0.5, d*0.48, 0, 0, 0)
	}
	// 6 top deck slats.
	slatCount := 6
	for i := 0; i < slatCount; i++ {
		t := float64(i)/float64(slatCount-1) - 0.5
		sz := cz + t*(d*0.86)
		mtspAddBox(wood, cx, cy+runnerH+slatH*0.5, sz, w*0.50, slatH*0.5, d*0.068, 0, 0, 0)
	}
	// Corner iron reinforcement brackets.
	for _, sx := range []float64{-w * 0.49, w * 0.49} {
		for _, sz := range []float64{-d * 0.48, d * 0.48} {
			mtspAddBox(iron, cx+sx, cy+h*0.5, cz+sz, w*0.025, h*0.48, d*0.025, 0, 0, 0)
		}
	}
}

func mtspAddBeveledBar(sm *mtspSubmesh, cx, cy, cz, length, height, width, yaw float64) {
	// Trapezoidal gold ingot: wider flat base, tapered sloped sides, beveled top face.
	hx0, hz0 := length*0.50, width*0.50
	hx1, hz1 := length*0.38, width*0.36
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, 0, 0)
	}
	b0 := xf(-hx0, 0, -hz0)
	b1 := xf(hx0, 0, -hz0)
	b2 := xf(hx0, 0, hz0)
	b3 := xf(-hx0, 0, hz0)
	t0 := xf(-hx1, height, -hz1)
	t1 := xf(hx1, height, -hz1)
	t2 := xf(hx1, height, hz1)
	t3 := xf(-hx1, height, hz1)

	mtspAddQuad(sm, b3, b2, b1, b0) // bottom
	mtspAddQuad(sm, t0, t1, t2, t3) // top
	mtspAddQuad(sm, b0, b1, t1, t0) // -Z slope
	mtspAddQuad(sm, b1, b2, t2, t1) // +X slope
	mtspAddQuad(sm, b2, b3, t3, t2) // +Z slope
	mtspAddQuad(sm, b3, b0, t0, t3) // -X slope
}

func mtspAddSkullMedallion(b mtspBuckets, cx, cy, cz, radius, yaw, pitch float64) {
	// Carved Aztec stone medallion disc tilted toward the viewer.
	thick := radius * 0.24
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, 0)
	}

	// Octagonal relief disc.
	sides := 12
	for i := 0; i < sides; i++ {
		a0 := float64(i) * (math.Pi * 2 / float64(sides))
		a1 := float64(i+1) * (math.Pi * 2 / float64(sides))
		p0f := xf(math.Cos(a0)*radius, math.Sin(a0)*radius, thick*0.5)
		p1f := xf(math.Cos(a1)*radius, math.Sin(a1)*radius, thick*0.5)
		p0b := xf(math.Cos(a0)*radius, math.Sin(a0)*radius, -thick*0.5)
		p1b := xf(math.Cos(a1)*radius, math.Sin(a1)*radius, -thick*0.5)
		cf := xf(0, 0, thick*0.5)
		cb := xf(0, 0, -thick*0.5)
		mtspAddTri(b.stone, cf, p0f, p1f)
		mtspAddTri(b.stone, cb, p1b, p0b)
		mtspAddQuad(b.stone, p0b, p1b, p1f, p0f)
	}

	// Raised carved stone skull cranium, brow ridge, cheekbones, and jaw teeth.
	cran := xf(0, radius*0.24, thick*0.72)
	mtspAddBox(b.stone, float64(cran.X), float64(cran.Y), float64(cran.Z), radius*0.46, radius*0.28, thick*0.35, yaw, pitch, 0)
	jaw := xf(0, -radius*0.38, thick*0.68)
	mtspAddBox(b.stone, float64(jaw.X), float64(jaw.Y), float64(jaw.Z), radius*0.34, radius*0.18, thick*0.30, yaw, pitch, 0)

	// Gilded Aztec sun-ring trim around the medallion.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi * 0.25)
		tp := xf(math.Cos(ang)*radius*0.92, math.Sin(ang)*radius*0.92, thick*0.56)
		mtspAddBox(b.relic, float64(tp.X), float64(tp.Y), float64(tp.Z), radius*0.10, radius*0.10, thick*0.18, yaw, pitch, ang)
	}

	// Twin eerie glowing emerald gems set into the skull eye sockets.
	for _, side := range []float64{-1.0, 1.0} {
		ep := xf(side*radius*0.24, radius*0.12, thick*0.98)
		mtspAddFacetedGem(b.emerald, float64(ep.X), float64(ep.Y), float64(ep.Z), radius*0.16, yaw, pitch, 0)
	}
}

// ============================================================================
// Low-Level Geometry Primitives
// ============================================================================

func mtspTransformPoint(lx, ly, lz, tx, ty, tz, yaw, pitch, roll float64) math3d.Vec3 {
	// Apply roll (Z), pitch (X), yaw (Y), then translate.
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := lx*cr - ly*sr
	y1 := lx*sr + ly*cr
	z1 := lz

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	x3 := x2*cy + z2*sy
	y3 := y2
	z3 := -x2*sy + z2*cy

	return math3d.Vec3{
		X: float32(x3 + tx),
		Y: float32(y3 + ty),
		Z: float32(z3 + tz),
	}
}

func mtspAddTri(sm *mtspSubmesh, a, b, c math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := math3d.Vec3{
		X: ab.Y*ac.Z - ab.Z*ac.Y,
		Y: ab.Z*ac.X - ab.X*ac.Z,
		Z: ab.X*ac.Y - ab.Y*ac.X,
	}
	l := float32(math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z)))
	if l < 1e-8 {
		return
	}
	n.X /= l
	n.Y /= l
	n.Z /= l

	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: a.X, Y: a.Z},
		math3d.Vec2{X: b.X, Y: b.Z},
		math3d.Vec2{X: c.X, Y: c.Z},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mtspAddQuad(sm *mtspSubmesh, a, b, c, d math3d.Vec3) {
	mtspAddTri(sm, a, b, c)
	mtspAddTri(sm, a, c, d)
}

func mtspAddBox(sm *mtspSubmesh, cx, cy, cz, hx, hy, hz, yaw, pitch, roll float64) {
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, roll)
	}
	v000 := xf(-hx, -hy, -hz)
	v100 := xf(hx, -hy, -hz)
	v110 := xf(hx, hy, -hz)
	v010 := xf(-hx, hy, -hz)
	v001 := xf(-hx, -hy, hz)
	v101 := xf(hx, -hy, hz)
	v111 := xf(hx, hy, hz)
	v011 := xf(-hx, hy, hz)

	mtspAddQuad(sm, v001, v101, v111, v011) // +Z
	mtspAddQuad(sm, v100, v000, v010, v110) // -Z
	mtspAddQuad(sm, v101, v100, v110, v111) // +X
	mtspAddQuad(sm, v000, v001, v011, v010) // -X
	mtspAddQuad(sm, v011, v111, v110, v010) // +Y
	mtspAddQuad(sm, v000, v100, v101, v001) // -Y
}

func mtspAddCylinder(sm *mtspSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int, capTop, capBot bool) {
	if segs < 3 {
		segs = 3
	}
	topCenter := math3d.Vec3{X: float32(cx), Y: float32(cy + height), Z: float32(cz)}
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * (math.Pi * 2 / float64(segs))
		a1 := float64(i+1) * (math.Pi * 2 / float64(segs))
		b0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*rBot), Y: float32(cy), Z: float32(cz + math.Sin(a0)*rBot)}
		b1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*rBot), Y: float32(cy), Z: float32(cz + math.Sin(a1)*rBot)}
		t0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*rTop), Y: float32(cy + height), Z: float32(cz + math.Sin(a0)*rTop)}
		t1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*rTop), Y: float32(cy + height), Z: float32(cz + math.Sin(a1)*rTop)}
		mtspAddQuad(sm, b0, t0, t1, b1)
		if capTop {
			mtspAddTri(sm, topCenter, t1, t0)
		}
		if capBot {
			mtspAddTri(sm, botCenter, b0, b1)
		}
	}
}

func mtspAddLathe(sm *mtspSubmesh, profile [][2]float64, segs int, cx, cy, cz, yaw, pitch, roll float64, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mtspTransformPoint(lx, ly, lz, cx, cy, cz, yaw, pitch, roll)
	}
	for r := 0; r < len(profile)-1; r++ {
		r0, y0 := profile[r][0], profile[r][1]
		r1, y1 := profile[r+1][0], profile[r+1][1]
		for s := 0; s < segs; s++ {
			a0 := float64(s) * (math.Pi * 2 / float64(segs))
			a1 := float64(s+1) * (math.Pi * 2 / float64(segs))
			p00 := xf(math.Cos(a0)*r0, y0, math.Sin(a0)*r0)
			p01 := xf(math.Cos(a1)*r0, y0, math.Sin(a1)*r0)
			p11 := xf(math.Cos(a1)*r1, y1, math.Sin(a1)*r1)
			p10 := xf(math.Cos(a0)*r1, y1, math.Sin(a0)*r1)
			mtspAddQuad(sm, p00, p10, p11, p01)
		}
	}
	if capBot {
		r0, y0 := profile[0][0], profile[0][1]
		bc := xf(0, y0, 0)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * (math.Pi * 2 / float64(segs))
			a1 := float64(s+1) * (math.Pi * 2 / float64(segs))
			mtspAddTri(sm, bc, xf(math.Cos(a0)*r0, y0, math.Sin(a0)*r0), xf(math.Cos(a1)*r0, y0, math.Sin(a1)*r0))
		}
	}
	if capTop {
		rN, yN := profile[len(profile)-1][0], profile[len(profile)-1][1]
		tc := xf(0, yN, 0)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * (math.Pi * 2 / float64(segs))
			a1 := float64(s+1) * (math.Pi * 2 / float64(segs))
			mtspAddTri(sm, tc, xf(math.Cos(a1)*rN, yN, math.Sin(a1)*rN), xf(math.Cos(a0)*rN, yN, math.Sin(a0)*rN))
		}
	}
}

func mtspAddTubeSegment(sm *mtspSubmesh, p0, p1 math3d.Vec3, radius float64, segs int) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	L := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if L < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/L, dy/L, dz/L
	// Choose a non-parallel reference axis to build an orthonormal basis.
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux := ay*rz - az*ry
	uy := az*rx - ax*rz
	uz := ax*ry - ay*rx
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ring := func(p math3d.Vec3, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang)*radius, math.Sin(ang)*radius
		return math3d.Vec3{
			X: p.X + float32(ux*c+vx*s),
			Y: p.Y + float32(uy*c+vy*s),
			Z: p.Z + float32(uz*c+vz*s),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * (math.Pi * 2 / float64(segs))
		a1 := float64(i+1) * (math.Pi * 2 / float64(segs))
		q00 := ring(p0, a0)
		q01 := ring(p0, a1)
		q11 := ring(p1, a1)
		q10 := ring(p1, a0)
		mtspAddQuad(sm, q00, q10, q11, q01)
		mtspAddTri(sm, p0, q00, q01)
		mtspAddTri(sm, p1, q11, q10)
	}
}
