package meshfl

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
	mflkDefaultPreset = "pistol"
	mflkDefaultFinish = "brass"
	mflkDefaultScale  = 1.0
	mflkDefaultSeed   = int64(1)
)

var MeshflintlockCommand = &clikit.Command{
	Name:    "meshflintlock",
	Summary: "Generate procedural flintlock weapon GLBs (pistol, blunderbuss, musket, dueling, double, steampunk)",
	Define:  mflkDefine,
}

type mflkOptions struct {
	Preset  string
	Scale   float64
	Ramrod  bool
	Bayonet bool
	Stand   bool
	Finish  string
	Seed    int64
}

type mflkReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Ramrod    bool       `json:"ramrod"`
	Bayonet   bool       `json:"bayonet"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mflkResult struct {
	clikit.Result
	mflkReport
}

func mflkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		ramrod  bool
		bayonet bool
		stand   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mflkDefaultPreset, "flintlock `style`: pistol, blunderbuss, musket, dueling, double, or steampunk")
	fs.Float64Var(&scale, "scale", mflkDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&ramrod, "ramrod", true, "include under-barrel wooden ramrod")
	fs.BoolVar(&bayonet, "bayonet", false, "attach triangular socket bayonet")
	fs.BoolVar(&stand, "stand", false, "include tabletop display stand")
	fs.StringVar(&finish, "finish", mflkDefaultFinish, "metal fittings `finish`: brass, silver, iron, weathered, or gilded")
	fs.Int64Var(&seed, "seed", mflkDefaultSeed, "deterministic PRNG `seed` for subtle wood, flint, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flintlock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flintlock needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mflkValidPreset(preset) {
			return clikit.Usagef("-style must be pistol, blunderbuss, musket, dueling, double, or steampunk, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mflkValidFinish(finish) {
			return clikit.Usagef("-finish must be brass, silver, iron, weathered, or gilded, got %q", finish)
		}

		if !mflkIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mflkOptions{
			Preset:  preset,
			Scale:   scale,
			Ramrod:  ramrod,
			Bayonet: bayonet,
			Stand:   stand,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mflkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshflintlock"},
			mflkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflkValidPreset(preset string) bool {
	switch preset {
	case "pistol", "blunderbuss", "musket", "dueling", "double", "steampunk":
		return true
	default:
		return false
	}
}

func mflkValidFinish(finish string) bool {
	switch finish {
	case "brass", "silver", "iron", "weathered", "gilded":
		return true
	default:
		return false
	}
}

// mflkRNG is a deterministic splitmix64 PRNG for subtle geometry and finish variation.
type mflkRNG struct {
	state uint64
}

func mflkNewRNG(seed int64) *mflkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	return &mflkRNG{state: s}
}

func (r *mflkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mflkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mflkRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// mflkParts holds per-material procedural mesh builders.
type mflkParts struct {
	stock    mflkBuilder
	barrel   mflkBuilder
	fittings mflkBuilder
	flint    mflkBuilder
	ramrod   mflkBuilder
	velvet   mflkBuilder
	aether   mflkBuilder
}

func mflkBuildScene(opts mflkOptions) (*scenemodel.Built, mflkReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mflkDefaultPreset
	}
	if !mflkValidPreset(preset) {
		return nil, mflkReport{}, fmt.Errorf("gen mesh flintlock: unsupported style %q", opts.Preset)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mflkDefaultFinish
	}
	if !mflkValidFinish(finish) {
		return nil, mflkReport{}, fmt.Errorf("gen mesh flintlock: unsupported finish %q", opts.Finish)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mflkDefaultScale
	}
	if !mflkIsFinite(scale) || scale <= 0 {
		return nil, mflkReport{}, fmt.Errorf("gen mesh flintlock: scale must be finite and > 0, got %v", opts.Scale)
	}

	rng := mflkNewRNG(opts.Seed)
	var p mflkParts

	switch preset {
	case "pistol":
		mflkBuildPistol(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	case "blunderbuss":
		mflkBuildBlunderbuss(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	case "musket":
		mflkBuildMusket(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	case "dueling":
		mflkBuildDueling(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	case "double":
		mflkBuildDouble(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	case "steampunk":
		mflkBuildSteampunk(&p, opts.Ramrod, opts.Bayonet, opts.Stand, rng)
	}

	builders := []*mflkBuilder{
		&p.stock, &p.barrel, &p.fittings, &p.flint, &p.ramrod, &p.velvet, &p.aether,
	}

	// Ground cleanly on y=0 and center horizontally on X/Z, then apply uniform scale.
	var minV, maxV [3]float64
	hasVerts := false
	for _, b := range builders {
		for _, pos := range b.positions {
			x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if !hasVerts {
				minV = [3]float64{x, y, z}
				maxV = minV
				hasVerts = true
			} else {
				if x < minV[0] {
					minV[0] = x
				}
				if y < minV[1] {
					minV[1] = y
				}
				if z < minV[2] {
					minV[2] = z
				}
				if x > maxV[0] {
					maxV[0] = x
				}
				if y > maxV[1] {
					maxV[1] = y
				}
				if z > maxV[2] {
					maxV[2] = z
				}
			}
		}
	}
	if !hasVerts {
		return nil, mflkReport{}, errors.New("gen mesh flintlock: generated empty mesh")
	}

	cx := 0.5 * (minV[0] + maxV[0])
	cz := 0.5 * (minV[2] + maxV[2])
	shiftY := -minV[1]

	for _, b := range builders {
		for i := range b.positions {
			x := (float64(b.positions[i].X) - cx) * scale
			y := (float64(b.positions[i].Y) + shiftY) * scale
			z := (float64(b.positions[i].Z) - cz) * scale
			b.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
	}

	mats := mflkMaterials(preset, finish, rng)
	slots := []struct {
		builder *mflkBuilder
		mat     scenemodel.Material
	}{
		{&p.stock, mats.stock},
		{&p.barrel, mats.barrel},
		{&p.fittings, mats.fittings},
		{&p.flint, mats.flint},
		{&p.ramrod, mats.ramrod},
		{&p.velvet, mats.velvet},
		{&p.aether, mats.aether},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	var bMin, bMax [3]float64
	hasBounds := false

	for _, s := range slots {
		if len(s.builder.indices) == 0 {
			continue
		}
		mesh := s.builder.toMesh()
		for _, pos := range mesh.Positions {
			x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if !hasBounds {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				hasBounds = true
			} else {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("flintlock_" + preset)
	if err := root.AddChild(node); err != nil {
		return nil, mflkReport{}, fmt.Errorf("gen mesh flintlock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mflkReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Ramrod:    opts.Ramrod,
		Bayonet:   opts.Bayonet,
		Stand:     opts.Stand,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mflkCleanVec3(bMin),
		BoundsMax: mflkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mflkWriteGLB(outPath string, opts mflkOptions) (mflkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mflkReport{}, errors.New("gen mesh flintlock: output path is required")
	}

	built, rep, err := mflkBuildScene(opts)
	if err != nil {
		return mflkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflkReport{}, fmt.Errorf("gen mesh flintlock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflkReport{}, fmt.Errorf("gen mesh flintlock: mkdir: %w", err)
	}
	if err := mflkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflkReport{}, fmt.Errorf("gen mesh flintlock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mflkMaterialSet struct {
	stock    scenemodel.Material
	barrel   scenemodel.Material
	fittings scenemodel.Material
	flint    scenemodel.Material
	ramrod   scenemodel.Material
	velvet   scenemodel.Material
	aether   scenemodel.Material
}

func mflkMaterials(preset, finish string, rng *mflkRNG) mflkMaterialSet {
	woodTint := rng.rangeF(-0.015, 0.015)

	// Varnished walnut stock, or rich mahogany for dueling presentation sets.
	stockRGB := [3]float64{0.19 + woodTint, 0.085 + woodTint*0.5, 0.038}
	stockRough := float32(0.46)
	if preset == "dueling" {
		stockRGB = [3]float64{0.22 + woodTint, 0.068 + woodTint*0.4, 0.032}
		stockRough = 0.36
	}
	if finish == "weathered" {
		stockRGB = [3]float64{0.15 + woodTint, 0.082 + woodTint*0.4, 0.048}
		stockRough = 0.68
	}

	// Blued/burnished steel barrel.
	barrelRGB := [3]float64{0.20, 0.22, 0.25}
	barrelMetal := float32(0.90)
	barrelRough := float32(0.28)
	if finish == "weathered" {
		barrelRGB = [3]float64{0.18, 0.17, 0.16}
		barrelMetal = 0.74
		barrelRough = 0.54
	} else if finish == "gilded" {
		barrelRGB = [3]float64{0.14, 0.16, 0.21}
		barrelMetal = 0.94
		barrelRough = 0.20
	}

	// Fittings finish: brass, silver, iron, weathered, gilded.
	var fitRGB [3]float64
	var fitMetal, fitRough float32
	switch finish {
	case "silver":
		fitRGB = [3]float64{0.76, 0.79, 0.82}
		fitMetal, fitRough = 0.95, 0.20
	case "iron":
		fitRGB = [3]float64{0.24, 0.26, 0.29}
		fitMetal, fitRough = 0.86, 0.42
	case "weathered":
		fitRGB = [3]float64{0.34, 0.27, 0.17}
		fitMetal, fitRough = 0.70, 0.58
	case "gilded":
		fitRGB = [3]float64{0.85, 0.64, 0.18}
		fitMetal, fitRough = 0.96, 0.17
	default: // brass
		fitRGB = [3]float64{0.72, 0.53, 0.18}
		fitMetal, fitRough = 0.92, 0.26
	}

	return mflkMaterialSet{
		stock: scenemodel.Material{
			Name:      "stock_wood",
			BaseColor: mflkVec4(stockRGB),
			Metallic:  0.04,
			Roughness: stockRough,
		},
		barrel: scenemodel.Material{
			Name:        "barrel_steel",
			DoubleSided: true,
			BaseColor:   mflkVec4(barrelRGB),
			Metallic:    barrelMetal,
			Roughness:   barrelRough,
		},
		fittings: scenemodel.Material{
			Name:        "fittings_" + finish,
			DoubleSided: true,
			BaseColor:   mflkVec4(fitRGB),
			Metallic:    fitMetal,
			Roughness:   fitRough,
		},
		flint: scenemodel.Material{
			Name:        "flint_stone",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
			Metallic:    0.06,
			Roughness:   0.74,
		},
		ramrod: scenemodel.Material{
			Name:      "ramrod_wood",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.27, Z: 0.14, W: 1.0},
			Metallic:  0.03,
			Roughness: 0.56,
		},
		velvet: scenemodel.Material{
			Name:      "velvet_lining",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.025, Z: 0.045, W: 1.0},
			Metallic:  0.0,
			Roughness: 0.92,
		},
		aether: scenemodel.Material{
			Name:        "aether_glow",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.14, Y: 0.76, Z: 0.92, W: 1.0},
			Metallic:    0.08,
			Roughness:   0.14,
			Emissive:    math3d.Vec3{X: 0.18, Y: 0.85, Z: 1.0},
		},
	}
}

func mflkVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mflkClamp01(rgb[0])),
		Y: float32(mflkClamp01(rgb[1])),
		Z: float32(mflkClamp01(rgb[2])),
		W: 1.0,
	}
}

// ============================================================================
// Preset builders
// ============================================================================

// mflkBuildPistol builds a classic 18th-century buccaneer flintlock pistol (~0.42m long).
func mflkBuildPistol(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	mflkAddPistolBody(p, [3]float64{0, 0, 0}, 1.0, 1.0, ramrod, rng)
	if bayonet {
		mflkAddSocketBayonet(p, 0.255, 0.042, 0.0, 0.0115, 0.17)
	}
	if stand {
		mflkAddDisplayStand(p, -0.06, 0.13, -0.072, 0.012, 0.024, 0.10)
	}
}

// mflkAddPistolBody builds a complete single-barrel flintlock pistol with optional yaw flip (dirX = +1 or -1).
func mflkAddPistolBody(p *mflkParts, offset [3]float64, lengthScale, dirX float64, ramrod bool, rng *mflkRNG) {
	// Transform helper that applies dirX mirroring around offset.
	tx := func(x, y, z float64) [3]float64 {
		return [3]float64{offset[0] + x*lengthScale*dirX, offset[1] + y, offset[2] + z*dirX}
	}
	side := dirX

	// Curved walnut stock spine from pommel butt to forend nose.
	centers := [][3]float64{
		tx(-0.155, -0.056, 0),
		tx(-0.132, -0.036, 0),
		tx(-0.105, -0.012, 0),
		tx(-0.072, 0.008, 0),
		tx(-0.036, 0.020, 0),
		tx(0.000, 0.024, 0),
		tx(0.055, 0.024, 0),
		tx(0.135, 0.024, 0),
		tx(0.215, 0.024, 0),
		tx(0.242, 0.025, 0),
	}
	halfW := []float64{0.0175, 0.0155, 0.014, 0.0135, 0.015, 0.0175, 0.0165, 0.0145, 0.0125, 0.011}
	halfH := []float64{0.019, 0.0165, 0.0145, 0.014, 0.0155, 0.0185, 0.017, 0.0145, 0.012, 0.010}
	p.stock.addSweptLoft(centers, halfW, halfH, 12)

	// Rounded brass buttcap pommel with decorative side straps.
	buttDir := mflkNorm([3]float64{-0.68 * dirX, -0.73, 0})
	buttProfile := [][2]float64{
		{0.000, 0.0175},
		{0.008, 0.0195},
		{0.016, 0.0180},
		{0.023, 0.0125},
		{0.027, 0.0045},
	}
	p.fittings.addRevolvedProfile(tx(-0.152, -0.053, 0), buttDir, buttProfile, 12, true, true)
	// Pommel cap button.
	p.fittings.addTube(tx(-0.168, -0.071, 0), tx(-0.173, -0.076, 0), 0.005, 0.0025, 10, true, true)
	// Side tang straps running up grip from pommel.
	for _, s := range []float64{-1, 1} {
		p.fittings.addTube(tx(-0.150, -0.052, s*0.0165), tx(-0.118, -0.022, s*0.014), 0.0032, 0.002, 6, true, true)
	}

	// Octagonal-to-round blued steel barrel.
	barrelY := 0.042
	bStart := tx(-0.022, barrelY, 0)
	bMid := tx(0.088, barrelY, 0)
	bEnd := tx(0.258, barrelY, 0)
	bDir := [3]float64{dirX, 0, 0}

	// Rear octagonal breech section (8-sided).
	octProf := [][2]float64{
		{0.000, 0.0142},
		{0.012, 0.0142},
		{0.105 * lengthScale, 0.0122},
	}
	p.barrel.addRevolvedProfile(bStart, bDir, octProf, 8, true, false)

	// Transition ring + round tapered barrel + muzzle swell (16-sided).
	rndLen := (0.258 - 0.083) * lengthScale
	rndProf := [][2]float64{
		{0.000, 0.0126},
		{0.008, 0.0114},
		{rndLen - 0.020, 0.0098},
		{rndLen - 0.010, 0.0112},
		{rndLen - 0.003, 0.0116},
		{rndLen, 0.0106},
	}
	p.barrel.addRevolvedProfile(bMid, bDir, rndProf, 16, false, true)
	// Dark recessed muzzle bore rim.
	p.flint.addTube(tx(0.254, barrelY, 0), tx(0.259, barrelY, 0), 0.0068, 0.0068, 12, false, true)

	// Breech tang screw strip on top of wrist.
	p.barrel.addBox(offset[0]-0.040*lengthScale*dirX, offset[1]+0.036, offset[2], 0.040*lengthScale, 0.004, 0.011)
	// Brass bead front sight near muzzle.
	p.fittings.addTube(tx(0.244, barrelY+0.010, 0), tx(0.244, barrelY+0.0155, 0), 0.0022, 0.0012, 8, true, true)
	// Nose cap collar at forend tip.
	p.fittings.addTube(tx(0.232, 0.026, 0), tx(0.246, 0.026, 0), 0.0122, 0.0112, 10, true, true)
	// Left-side decorative serpentine sideplate.
	p.fittings.addBox(offset[0]+0.008*lengthScale*dirX, offset[1]+0.028, offset[2]-0.0175*dirX, 0.072*lengthScale, 0.016, 0.003)

	// Flintlock mechanism (lockplate, pan, frizzen, S-cock with flint stone, trigger & guard).
	mflkAddFlintlockMechanism(p, offset[0]+0.005*lengthScale*dirX, offset[1]+0.028, offset[2], side, 1.0, rng)
	mflkAddTriggerAndGuard(p, offset[0]-0.018*lengthScale*dirX, offset[1]+0.005, offset[2], dirX, 1.0, false)

	// Optional under-barrel wooden ramrod + two brass thimbles/pipes.
	if ramrod {
		rodY := 0.012
		p.ramrod.addTube(tx(0.042, rodY, 0), tx(0.250, rodY, 0), 0.0042, 0.0038, 10, true, true)
		// Brass ramrod tip & two thimbles.
		p.fittings.addTube(tx(0.244, rodY, 0), tx(0.256, rodY, 0), 0.0045, 0.0052, 10, true, true)
		p.fittings.addTube(tx(0.088, rodY+0.001, 0), tx(0.112, rodY+0.001, 0), 0.0062, 0.0062, 10, true, true)
		p.fittings.addTube(tx(0.188, rodY+0.001, 0), tx(0.212, rodY+0.001, 0), 0.0060, 0.0060, 10, true, true)
	}
	_ = bEnd
}

// mflkBuildBlunderbuss builds a short wide-flared brass trumpet-muzzle naval boarding blunderbuss (~0.58m long).
func mflkBuildBlunderbuss(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	// Heavy flared walnut shoulder/hip stock.
	centers := [][3]float64{
		{-0.275, -0.050, 0},
		{-0.220, -0.032, 0},
		{-0.160, -0.012, 0},
		{-0.105, 0.008, 0},
		{-0.055, 0.019, 0},
		{0.000, 0.024, 0},
		{0.075, 0.025, 0},
		{0.165, 0.025, 0},
		{0.220, 0.026, 0},
	}
	halfW := []float64{0.021, 0.020, 0.0185, 0.016, 0.0165, 0.020, 0.019, 0.017, 0.015}
	halfH := []float64{0.044, 0.036, 0.027, 0.018, 0.017, 0.021, 0.020, 0.017, 0.015}
	p.stock.addSweptLoft(centers, halfW, halfH, 12)

	// Heavy brass buttplate wrapping the rear of the stock.
	p.fittings.addBox(-0.280, -0.050, 0, 0.012, 0.090, 0.044)
	p.fittings.addBox(-0.264, -0.006, 0, 0.036, 0.006, 0.034)

	// Heavy breech (blued steel) transitioning to a dramatic brass trumpet-flared barrel.
	barrelY := 0.046
	breechProf := [][2]float64{
		{0.000, 0.0185},
		{0.015, 0.0185},
		{0.115, 0.0162},
	}
	p.barrel.addRevolvedProfile([3]float64{-0.025, barrelY, 0}, [3]float64{1, 0, 0}, breechProf, 8, true, false)

	// Trumpet bell barrel in fittings metal (brass by default).
	bellProf := [][2]float64{
		{0.000, 0.0172},
		{0.012, 0.0155},
		{0.075, 0.0148},
		{0.130, 0.0180},
		{0.175, 0.0255},
		{0.205, 0.0345},
		{0.222, 0.0405},
		{0.230, 0.0415},
		{0.234, 0.0360},
	}
	p.fittings.addRevolvedProfile([3]float64{0.088, barrelY, 0}, [3]float64{1, 0, 0}, bellProf, 20, false, true)
	// Deep recessed wide blunderbuss bore.
	p.flint.addTube([3]float64{0.312, barrelY, 0}, [3]float64{0.323, barrelY, 0}, 0.028, 0.033, 18, false, true)

	// Barrel reinforcing band at forend.
	p.fittings.addTube([3]float64{0.185, 0.036, 0}, [3]float64{0.205, 0.036, 0}, 0.021, 0.021, 14, true, true)

	// Naval flintlock mechanism & oversized trigger guard.
	mflkAddFlintlockMechanism(p, 0.008, 0.030, 0, 1.0, 1.15, rng)
	mflkAddTriggerAndGuard(p, -0.022, 0.004, 0, 1.0, 1.18, false)

	if ramrod {
		rodY := 0.012
		p.ramrod.addTube([3]float64{0.045, rodY, 0}, [3]float64{0.245, rodY, 0}, 0.0052, 0.0048, 10, true, true)
		p.fittings.addTube([3]float64{0.240, rodY, 0}, [3]float64{0.256, rodY, 0}, 0.0055, 0.0068, 10, true, true)
		p.fittings.addTube([3]float64{0.105, rodY + 0.001, 0}, [3]float64{0.132, rodY + 0.001, 0}, 0.0074, 0.0074, 10, true, true)
	}

	if bayonet {
		// Underslung naval spring bayonet below the bell.
		mflkAddSocketBayonet(p, 0.255, 0.014, 0.0, 0.012, 0.22)
	}
	if stand {
		mflkAddDisplayStand(p, -0.14, 0.16, -0.095, 0.012, 0.028, 0.12)
	}
}

// mflkBuildMusket builds a long 18th-century infantry flintlock musket (~1.38m long) with optional socket bayonet.
func mflkBuildMusket(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	// Full-length walnut infantry stock.
	centers := [][3]float64{
		{-0.520, -0.056, 0},
		{-0.420, -0.036, 0},
		{-0.310, -0.015, 0},
		{-0.220, 0.008, 0},
		{-0.155, 0.019, 0},
		{-0.090, 0.024, 0},
		{0.050, 0.025, 0},
		{0.260, 0.026, 0},
		{0.500, 0.027, 0},
		{0.720, 0.028, 0},
		{0.780, 0.028, 0},
	}
	halfW := []float64{0.021, 0.020, 0.019, 0.0155, 0.016, 0.0195, 0.018, 0.0165, 0.015, 0.0135, 0.0125}
	halfH := []float64{0.054, 0.044, 0.033, 0.0185, 0.0175, 0.0205, 0.019, 0.0165, 0.0145, 0.013, 0.012}
	p.stock.addSweptLoft(centers, halfW, halfH, 12)

	// Brass buttplate + heel tang.
	p.fittings.addBox(-0.526, -0.056, 0, 0.012, 0.110, 0.044)
	p.fittings.addBox(-0.505, -0.002, 0, 0.045, 0.006, 0.034)

	// Long octagonal-to-round steel barrel (~1.00m).
	barrelY := 0.044
	octProf := [][2]float64{
		{0.000, 0.0155},
		{0.015, 0.0155},
		{0.180, 0.0136},
	}
	p.barrel.addRevolvedProfile([3]float64{-0.115, barrelY, 0}, [3]float64{1, 0, 0}, octProf, 8, true, false)

	rndProf := [][2]float64{
		{0.000, 0.0138},
		{0.012, 0.0128},
		{0.780, 0.0108},
		{0.810, 0.0114},
		{0.820, 0.0106},
	}
	p.barrel.addRevolvedProfile([3]float64{0.062, barrelY, 0}, [3]float64{1, 0, 0}, rndProf, 16, false, true)
	// Muzzle bore.
	p.flint.addTube([3]float64{0.876, barrelY, 0}, [3]float64{0.883, barrelY, 0}, 0.0074, 0.0074, 12, false, true)

	// Three brass barrel bands (rear, middle, double-strapped nose cap).
	bandXs := []float64{0.18, 0.48, 0.75}
	for i, bx := range bandXs {
		bw := 0.022
		if i == 2 {
			bw = 0.042
		}
		p.fittings.addTube([3]float64{bx - bw*0.5, 0.034, 0}, [3]float64{bx + bw*0.5, 0.034, 0}, 0.0172, 0.0168, 14, true, true)
	}

	// Sling swivels (at middle barrel band and in front of trigger guard).
	mflkAddSlingSwivel(p, 0.48, 0.010, 0)
	mflkAddSlingSwivel(p, -0.055, -0.002, 0)

	// Bayonet stud / front sight lug near muzzle.
	p.fittings.addBox(0.845, barrelY+0.012, 0, 0.012, 0.007, 0.005)

	// Infantry flintlock mechanism & trigger guard.
	mflkAddFlintlockMechanism(p, -0.085, 0.029, 0, 1.0, 1.12, rng)
	mflkAddTriggerAndGuard(p, -0.115, 0.004, 0, 1.0, 1.10, false)

	// Optional full-length ramrod seated beneath the barrel.
	if ramrod {
		rodY := 0.014
		p.ramrod.addTube([3]float64{0.040, rodY, 0}, [3]float64{0.855, rodY, 0}, 0.0044, 0.0040, 10, true, true)
		// Trumpet-shaped steel rammer head.
		p.barrel.addTube([3]float64{0.850, rodY, 0}, [3]float64{0.875, rodY, 0}, 0.0044, 0.0064, 10, true, true)
	}

	// Optional triangular socket bayonet slipped over the muzzle.
	if bayonet {
		mflkAddSocketBayonet(p, 0.878, barrelY, 0, 0.0125, 0.36)
	}

	if stand {
		mflkAddDisplayStand(p, -0.26, 0.46, -0.115, 0.014, 0.030, 0.14)
	}
}

// mflkBuildDueling builds a matched pair of ornate long-barreled dueling pistols nestled in a velvet-lined mahogany case with a brass powder flask.
func mflkBuildDueling(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	// Presentation mahogany case dimensions.
	boxL := 0.56
	boxW := 0.30
	baseH := 0.052
	wallT := 0.016

	// Outer bottom & 4 walls of presentation box.
	p.stock.addBox(0, 0.008, 0, boxL, 0.016, boxW)
	p.stock.addBox(0, baseH*0.5, boxW*0.5-wallT*0.5, boxL, baseH, wallT)
	p.stock.addBox(0, baseH*0.5, -boxW*0.5+wallT*0.5, boxL, baseH, wallT)
	p.stock.addBox(boxL*0.5-wallT*0.5, baseH*0.5, 0, wallT, baseH, boxW-wallT*2)
	p.stock.addBox(-boxL*0.5+wallT*0.5, baseH*0.5, 0, wallT, baseH, boxW-wallT*2)

	// Crimson velvet interior bed & compartment dividers.
	p.velvet.addBox(0, 0.022, 0, boxL-wallT*2-0.002, 0.014, boxW-wallT*2-0.002)
	// Compartment divider for powder flask & shot tray on one corner.
	p.stock.addBox(0.16, 0.036, 0.055, 0.008, 0.024, 0.14)
	p.velvet.addBox(0.16, 0.038, 0.055, 0.010, 0.022, 0.136)

	// Brass corner protectors, front clasp, and rear hinges.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.fittings.addBox(sx*(boxL*0.5-0.014), baseH*0.5, sz*(boxW*0.5-0.014), 0.032, baseH+0.002, 0.032)
		}
	}
	// Front keyhole escutcheon & clasp.
	p.fittings.addBox(0, baseH*0.55, boxW*0.5+0.002, 0.044, 0.024, 0.005)
	// Two brass hinges along the back edge (-Z).
	for _, hx := range []float64{-0.16, 0.16} {
		p.fittings.addTube([3]float64{hx - 0.018, baseH, -boxW * 0.5}, [3]float64{hx + 0.018, baseH, -boxW * 0.5}, 0.005, 0.005, 10, true, true)
	}

	// Open hinged mahogany lid propped back at ~100 degrees with velvet inner lining.
	lidAng := 1.72 // radians (~98.5 deg open from closed)
	lidThick := 0.020
	lidPivotY := baseH
	lidPivotZ := -boxW * 0.5
	dirUp := [3]float64{0, math.Sin(lidAng), math.Cos(lidAng)}
	dirOut := [3]float64{0, -math.Cos(lidAng), math.Sin(lidAng)}
	lidCenter := [3]float64{
		0,
		lidPivotY + dirUp[1]*(boxW*0.5) + dirOut[1]*(lidThick*0.5),
		lidPivotZ + dirUp[2]*(boxW*0.5) + dirOut[2]*(lidThick*0.5),
	}
	p.stock.addOrientedBox(lidCenter, [3]float64{1, 0, 0}, dirOut, dirUp, boxL*0.5, lidThick*0.5, boxW*0.5)
	// Inner velvet lining on the open lid.
	velvetLidCenter := [3]float64{
		0,
		lidPivotY + dirUp[1]*(boxW*0.5) + dirOut[1]*(-0.002),
		lidPivotZ + dirUp[2]*(boxW*0.5) + dirOut[2]*(-0.002),
	}
	p.velvet.addOrientedBox(velvetLidCenter, [3]float64{1, 0, 0}, dirOut, dirUp, boxL*0.46, 0.004, boxW*0.44)
	// Brass nameplate inlaid on lid interior.
	plateCenter := [3]float64{
		0,
		lidPivotY + dirUp[1]*(boxW*0.5) + dirOut[1]*(-0.007),
		lidPivotZ + dirUp[2]*(boxW*0.5) + dirOut[2]*(-0.007),
	}
	p.fittings.addOrientedBox(plateCenter, [3]float64{1, 0, 0}, dirOut, dirUp, 0.065, 0.002, 0.022)

	// Matched pair of ornate long-barreled dueling pistols arranged head-to-tail in the case.
	mflkAddPistolBody(p, [3]float64{-0.04, 0.095, -0.062}, 1.05, 1.0, ramrod, rng)
	mflkAddPistolBody(p, [3]float64{0.01, 0.095, 0.045}, 1.05, -1.0, ramrod, rng)

	// Pear-shaped brass powder flask in the right-front compartment.
	flaskBase := [3]float64{0.215, 0.044, 0.065}
	flaskProf := [][2]float64{
		{0.000, 0.014},
		{0.012, 0.025},
		{0.032, 0.027},
		{0.054, 0.020},
		{0.070, 0.011},
		{0.080, 0.007},
		{0.098, 0.005},
	}
	p.fittings.addRevolvedProfile(flaskBase, [3]float64{0, 0, -1}, flaskProf, 14, true, true)
	// Lead shot balls resting beside the powder flask.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		bx := 0.212 + 0.016*math.Cos(ang)
		bz := 0.098 + 0.016*math.Sin(ang)
		p.barrel.addSphere([3]float64{bx, 0.036, bz}, 0.0065, 10, 6)
	}

	if bayonet {
		// Presentation dagger-bayonet laid along the front rim.
		mflkAddSocketBayonet(p, -0.02, 0.042, 0.105, 0.009, 0.16)
	}
	if stand {
		// Low stepped mahogany display plinth under the presentation box.
		p.stock.addBox(0, -0.014, 0, boxL+0.04, 0.028, boxW+0.04)
		p.fittings.addBox(0, -0.014, boxW*0.5+0.021, 0.10, 0.014, 0.003)
	}
}

// mflkBuildDouble builds a side-by-side twin-barrel pirate captain flintlock pistol (~0.44m long).
func mflkBuildDouble(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	// Wider carved walnut stock accommodating twin parallel barrels.
	centers := [][3]float64{
		{-0.160, -0.058, 0},
		{-0.135, -0.037, 0},
		{-0.106, -0.012, 0},
		{-0.072, 0.009, 0},
		{-0.034, 0.021, 0},
		{0.005, 0.025, 0},
		{0.068, 0.025, 0},
		{0.155, 0.025, 0},
		{0.235, 0.025, 0},
		{0.256, 0.026, 0},
	}
	halfW := []float64{0.021, 0.019, 0.0175, 0.017, 0.021, 0.026, 0.025, 0.023, 0.021, 0.019}
	halfH := []float64{0.020, 0.0175, 0.0155, 0.015, 0.0165, 0.019, 0.0175, 0.015, 0.0125, 0.011}
	p.stock.addSweptLoft(centers, halfW, halfH, 12)

	// Heavy ornate captain's buttcap pommel.
	buttDir := mflkNorm([3]float64{-0.68, -0.73, 0})
	buttProfile := [][2]float64{
		{0.000, 0.021},
		{0.010, 0.023},
		{0.019, 0.021},
		{0.027, 0.014},
		{0.031, 0.005},
	}
	p.fittings.addRevolvedProfile([3]float64{-0.157, -0.055, 0}, buttDir, buttProfile, 14, true, true)
	p.fittings.addTube([3]float64{-0.175, -0.075, 0}, [3]float64{-0.181, -0.081, 0}, 0.006, 0.003, 10, true, true)

	// Twin side-by-side steel barrels at Z = ±0.0145.
	barrelY := 0.043
	for _, bz := range []float64{-0.0145, 0.0145} {
		octProf := [][2]float64{
			{0.000, 0.0130},
			{0.012, 0.0130},
			{0.105, 0.0114},
		}
		p.barrel.addRevolvedProfile([3]float64{-0.022, barrelY, bz}, [3]float64{1, 0, 0}, octProf, 8, true, false)

		rndProf := [][2]float64{
			{0.000, 0.0116},
			{0.008, 0.0108},
			{0.165, 0.0094},
			{0.178, 0.0106},
			{0.184, 0.0098},
		}
		p.barrel.addRevolvedProfile([3]float64{0.082, barrelY, bz}, [3]float64{1, 0, 0}, rndProf, 16, false, true)
		p.flint.addTube([3]float64{0.261, barrelY, bz}, [3]float64{0.267, barrelY, bz}, 0.0062, 0.0062, 12, false, true)
	}

	// Central sighting rib between twin barrels + brass bead sight.
	p.barrel.addBox(0.122, barrelY+0.006, 0, 0.280, 0.006, 0.008)
	p.fittings.addTube([3]float64{0.252, barrelY + 0.009, 0}, [3]float64{0.252, barrelY + 0.0145, 0}, 0.0022, 0.0012, 8, true, true)
	// Brass nose cap.
	p.fittings.addBox(0.246, 0.026, 0, 0.016, 0.022, 0.040)

	// Dual opposing flintlock mechanisms (+Z right and -Z left).
	mflkAddFlintlockMechanism(p, 0.008, 0.029, 0.009, 1.0, 1.0, rng)
	mflkAddFlintlockMechanism(p, 0.008, 0.029, -0.009, -1.0, 1.0, rng)

	// Dual triggers inside an elongated trigger guard bow.
	mflkAddTriggerAndGuard(p, -0.018, 0.004, 0, 1.0, 1.08, true)

	if ramrod {
		rodY := 0.012
		p.ramrod.addTube([3]float64{0.045, rodY, 0}, [3]float64{0.258, rodY, 0}, 0.0044, 0.0040, 10, true, true)
		p.fittings.addTube([3]float64{0.252, rodY, 0}, [3]float64{0.264, rodY, 0}, 0.0046, 0.0054, 10, true, true)
		p.fittings.addTube([3]float64{0.095, rodY + 0.001, 0}, [3]float64{0.120, rodY + 0.001, 0}, 0.0064, 0.0064, 10, true, true)
		p.fittings.addTube([3]float64{0.195, rodY + 0.001, 0}, [3]float64{0.220, rodY + 0.001, 0}, 0.0062, 0.0062, 10, true, true)
	}

	if bayonet {
		mflkAddSocketBayonet(p, 0.262, 0.024, 0, 0.010, 0.18)
	}
	if stand {
		mflkAddDisplayStand(p, -0.06, 0.14, -0.076, 0.012, 0.032, 0.11)
	}
}

// mflkBuildSteampunk builds an ornate brass/copper coil-wrapped flintlock hand-cannon with pressure gauge and glowing aether vial (~0.50m long).
func mflkBuildSteampunk(p *mflkParts, ramrod, bayonet, stand bool, rng *mflkRNG) {
	// Reinforced walnut hand-cannon stock.
	centers := [][3]float64{
		{-0.172, -0.065, 0},
		{-0.145, -0.042, 0},
		{-0.112, -0.014, 0},
		{-0.075, 0.008, 0},
		{-0.035, 0.022, 0},
		{0.010, 0.026, 0},
		{0.085, 0.026, 0},
		{0.185, 0.026, 0},
		{0.255, 0.027, 0},
	}
	halfW := []float64{0.020, 0.018, 0.0165, 0.016, 0.018, 0.022, 0.021, 0.019, 0.017}
	halfH := []float64{0.022, 0.019, 0.017, 0.016, 0.018, 0.022, 0.021, 0.018, 0.016}
	p.stock.addSweptLoft(centers, halfW, halfH, 12)

	// Heavy brass pommel cap with gear collar.
	buttDir := mflkNorm([3]float64{-0.68, -0.73, 0})
	buttProfile := [][2]float64{
		{0.000, 0.020},
		{0.010, 0.0235},
		{0.022, 0.0215},
		{0.030, 0.014},
		{0.034, 0.006},
	}
	p.fittings.addRevolvedProfile([3]float64{-0.168, -0.062, 0}, buttDir, buttProfile, 14, true, true)

	// Thick-walled heavy hand-cannon steel barrel with flanged muzzle brake.
	barrelY := 0.052
	barrelProf := [][2]float64{
		{0.000, 0.022},
		{0.020, 0.022},
		{0.080, 0.020},
		{0.250, 0.018},
		{0.275, 0.024},
		{0.295, 0.025},
		{0.312, 0.021},
		{0.320, 0.026},
		{0.330, 0.026},
		{0.334, 0.019},
	}
	p.barrel.addRevolvedProfile([3]float64{-0.025, barrelY, 0}, [3]float64{1, 0, 0}, barrelProf, 16, true, true)
	// Deep cannon bore.
	p.flint.addTube([3]float64{0.300, barrelY, 0}, [3]float64{0.310, barrelY, 0}, 0.0135, 0.0135, 14, false, true)

	// 4 ornate brass/copper induction coil rings wrapped around the barrel.
	for i := 0; i < 4; i++ {
		cx := 0.075 + float64(i)*0.048
		p.fittings.addTorusArc([3]float64{cx, barrelY, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.0225, 0.0048, 0, math.Pi*2, 16, 8)
	}
	// Longitudinal copper busbars bridging the coils on top and sides.
	for _, ang := range []float64{0.0, math.Pi * 0.5, -math.Pi * 0.5} {
		ry := barrelY + 0.025*math.Cos(ang)
		rz := 0.025 * math.Sin(ang)
		p.fittings.addTube([3]float64{0.060, ry, rz}, [3]float64{0.235, ry, rz}, 0.0032, 0.0032, 8, true, true)
	}

	// Top-mounted brass pressure gauge with glowing dial face & needle.
	gaugeCenter := [3]float64{0.020, barrelY + 0.036, 0.0}
	// Stem connecting barrel breech to gauge housing.
	p.fittings.addTube([3]float64{0.020, barrelY + 0.018, 0}, [3]float64{0.020, barrelY + 0.026, 0}, 0.0055, 0.0055, 10, true, true)
	// Cylindrical gauge body facing +Z (side-readable).
	p.fittings.addTube([3]float64{gaugeCenter[0], gaugeCenter[1], -0.010}, [3]float64{gaugeCenter[0], gaugeCenter[1], 0.010}, 0.018, 0.018, 16, true, true)
	// Bezel ring & glowing dial face on +Z and -Z.
	p.aether.addTube([3]float64{gaugeCenter[0], gaugeCenter[1], 0.009}, [3]float64{gaugeCenter[0], gaugeCenter[1], 0.012}, 0.0145, 0.0145, 16, false, true)
	p.aether.addTube([3]float64{gaugeCenter[0], gaugeCenter[1], -0.012}, [3]float64{gaugeCenter[0], gaugeCenter[1], -0.009}, 0.0145, 0.0145, 16, true, false)
	// Gauge needle on +Z face.
	p.flint.addOrientedBox([3]float64{gaugeCenter[0] + 0.004, gaugeCenter[1] + 0.004, 0.013}, mflkNorm([3]float64{1, 1, 0}), mflkNorm([3]float64{-1, 1, 0}), [3]float64{0, 0, 1}, 0.008, 0.0014, 0.001)

	// Side-mounted glowing aether vial caged in brass end caps and 3 guard rods.
	vialX0, vialX1 := 0.080, 0.195
	vialY := 0.034
	vialZ := -0.034
	p.aether.addTube([3]float64{vialX0 + 0.010, vialY, vialZ}, [3]float64{vialX1 - 0.010, vialY, vialZ}, 0.0115, 0.0115, 16, true, true)
	p.fittings.addTube([3]float64{vialX0, vialY, vialZ}, [3]float64{vialX0 + 0.014, vialY, vialZ}, 0.0145, 0.0145, 14, true, true)
	p.fittings.addTube([3]float64{vialX1 - 0.014, vialY, vialZ}, [3]float64{vialX1, vialY, vialZ}, 0.0145, 0.0145, 14, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + 0.3
		gy := vialY + 0.014*math.Cos(ang)
		gz := vialZ + 0.014*math.Sin(ang)
		p.fittings.addTube([3]float64{vialX0 + 0.006, gy, gz}, [3]float64{vialX1 - 0.006, gy, gz}, 0.0020, 0.0020, 6, true, true)
	}
	// Curved brass conduit pipe from vial rear cap into breech.
	p.fittings.addTube([3]float64{vialX0, vialY, vialZ}, [3]float64{0.025, barrelY - 0.006, -0.020}, 0.0036, 0.0036, 8, true, true)
	p.fittings.addTube([3]float64{vialX1, vialY, vialZ}, [3]float64{0.220, barrelY - 0.004, -0.018}, 0.0036, 0.0036, 8, true, true)

	// Heavy clockwork flintlock igniter & trigger guard.
	mflkAddFlintlockMechanism(p, 0.008, 0.032, 0.003, 1.0, 1.15, rng)
	mflkAddTriggerAndGuard(p, -0.020, 0.003, 0, 1.0, 1.15, false)

	if ramrod {
		rodY := 0.008
		p.ramrod.addTube([3]float64{0.055, rodY, 0}, [3]float64{0.280, rodY, 0}, 0.0048, 0.0044, 10, true, true)
		p.fittings.addTube([3]float64{0.275, rodY, 0}, [3]float64{0.292, rodY, 0}, 0.0052, 0.0068, 10, true, true)
		p.fittings.addTube([3]float64{0.125, rodY + 0.001, 0}, [3]float64{0.155, rodY + 0.001, 0}, 0.0070, 0.0070, 10, true, true)
	}
	if bayonet {
		mflkAddSocketBayonet(p, 0.305, barrelY, 0, 0.021, 0.22)
	}
	if stand {
		mflkAddDisplayStand(p, -0.06, 0.17, -0.088, 0.012, 0.032, 0.12)
	}
}

// ============================================================================
// Shared flintlock mechanical assemblies
// ============================================================================

// mflkAddFlintlockMechanism adds the lockplate, priming pan, frizzen, S-curved cock hammer, and clamped flint stone.
// side is +1 for right side (+Z) or -1 for left side (-Z).
func mflkAddFlintlockMechanism(p *mflkParts, lockX, lockY, baseZ, side, s float64, rng *mflkRNG) {
	plateZ := baseZ + side*(0.0165*s)
	dirX := 1.0
	if side < 0 && baseZ == 0 {
		// Mirrored pistol in dueling case points along -X when side == -1 and baseZ == 0.
		dirX = -1.0
	}
	// Note: for double-barrel pistol, baseZ != 0 so both locks point along +X.
	if baseZ != 0 {
		dirX = 1.0
	}

	// Teardrop/beveled lockplate flush against the stock.
	p.fittings.addBox(lockX, lockY, plateZ, 0.088*s, 0.022*s, 0.0045*s)
	// Tapered rear tail of lockplate.
	p.fittings.addTube(
		[3]float64{lockX - 0.042*s*dirX, lockY, plateZ},
		[3]float64{lockX - 0.062*s*dirX, lockY - 0.002*s, plateZ},
		0.0085*s, 0.0025*s, 8, true, true,
	)

	// Priming pan (flash pan) protruding outward below touch-hole.
	panX := lockX + 0.012*s*dirX
	panY := lockY + 0.008*s
	panZ := plateZ + side*(0.008*s)
	p.fittings.addBox(panX, panY, panZ, 0.018*s, 0.006*s, 0.012*s)

	// Frizzen (L-shaped hardened steel striking battery) hinged forward of the pan.
	frizX := lockX + 0.028*s*dirX
	frizY := lockY + 0.024*s
	p.barrel.addBox(frizX-0.007*s*dirX, panY+0.004*s, panZ, 0.018*s, 0.0035*s, 0.010*s)
	p.barrel.addOrientedBox(
		[3]float64{frizX, frizY, panZ},
		mflkNorm([3]float64{0.22 * dirX, 0.97, 0}),
		mflkNorm([3]float64{-0.97 * dirX, 0.22, 0}),
		[3]float64{0, 0, 1},
		0.017*s, 0.003*s, 0.0055*s,
	)
	// Frizzen spring leaf beneath the pivot.
	p.fittings.addTube(
		[3]float64{frizX + 0.008*s*dirX, lockY - 0.003*s, plateZ + side*(0.005*s)},
		[3]float64{frizX - 0.014*s*dirX, lockY - 0.005*s, plateZ + side*(0.005*s)},
		0.0025*s, 0.0020*s, 6, true, true,
	)

	// Cock (S-curved gooseneck hammer) pivoted behind the pan.
	cockX := lockX - 0.016*s*dirX
	cockY := lockY + 0.002*s
	cockZ := plateZ + side*(0.0075*s)
	// Pivot boss screw.
	p.fittings.addTube(
		[3]float64{cockX, cockY, plateZ},
		[3]float64{cockX, cockY, cockZ + side*(0.004*s)},
		0.0065*s, 0.0050*s, 10, true, true,
	)
	// Lower S-neck rising up and backward, then curving forward toward the frizzen.
	p.fittings.addTube(
		[3]float64{cockX, cockY, cockZ},
		[3]float64{cockX - 0.012*s*dirX, cockY + 0.022*s, cockZ},
		0.0050*s, 0.0042*s, 8, true, true,
	)
	p.fittings.addTube(
		[3]float64{cockX - 0.012*s*dirX, cockY + 0.022*s, cockZ},
		[3]float64{cockX - 0.002*s*dirX, cockY + 0.036*s, cockZ},
		0.0042*s, 0.0046*s, 8, true, true,
	)
	// Lower and upper clamping jaws.
	jawX := cockX + 0.002*s*dirX
	jawY := cockY + 0.037*s
	p.fittings.addBox(jawX, jawY-0.003*s, cockZ, 0.016*s, 0.004*s, 0.011*s)
	p.fittings.addBox(jawX, jawY+0.006*s, cockZ, 0.015*s, 0.004*s, 0.011*s)
	// Vertical jaw clamping screw with ringed top.
	p.fittings.addTube(
		[3]float64{jawX - 0.002*s*dirX, jawY - 0.004*s, cockZ},
		[3]float64{jawX - 0.002*s*dirX, jawY + 0.018*s, cockZ},
		0.0024*s, 0.0022*s, 8, true, true,
	)
	p.fittings.addTorusArc([3]float64{jawX - 0.002*s*dirX, jawY + 0.021*s, cockZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, 0.0045*s, 0.0014*s, 0, math.Pi*2, 10, 6)

	// Knapped dark flint stone clamped in the cock jaws, angled toward the frizzen.
	flintJitter := rng.rangeF(-0.0008, 0.0008) * s
	p.flint.addOrientedBox(
		[3]float64{jawX + 0.008*s*dirX, jawY + 0.0015*s + flintJitter, cockZ},
		mflkNorm([3]float64{0.96 * dirX, -0.28, 0}),
		mflkNorm([3]float64{0.28 * dirX, 0.96, 0}),
		[3]float64{0, 0, 1},
		0.0085*s, 0.0030*s, 0.0055*s,
	)
}

// mflkAddTriggerAndGuard adds the trigger blade(s) and sweeping metal trigger guard bow under the stock.
func mflkAddTriggerAndGuard(p *mflkParts, x, y, z, dirX, s float64, doubleTrigger bool) {
	// Front and rear guard tangs pinned to underside of stock.
	p.fittings.addBox(x+0.044*s*dirX, y+0.002*s, z, 0.036*s, 0.0035*s, 0.010*s)
	p.fittings.addBox(x-0.046*s*dirX, y-0.006*s, z, 0.036*s, 0.0035*s, 0.010*s)

	// Sweeping curved trigger guard bow.
	bowCenter := [3]float64{x, y - 0.001*s, z}
	p.fittings.addTorusArc(bowCenter, [3]float64{dirX, 0, 0}, [3]float64{0, -1, 0}, 0.028*s, 0.0034*s, 0.15, math.Pi-0.15, 14, 8)

	// Curved finger trigger(s).
	if doubleTrigger {
		for _, dx := range []float64{-0.008, 0.008} {
			p.barrel.addOrientedBox(
				[3]float64{x + dx*s*dirX, y - 0.011*s, z},
				mflkNorm([3]float64{-0.30 * dirX, -0.95, 0}),
				mflkNorm([3]float64{0.95 * dirX, -0.30, 0}),
				[3]float64{0, 0, 1},
				0.011*s, 0.0020*s, 0.0028*s,
			)
		}
	} else {
		p.barrel.addOrientedBox(
			[3]float64{x - 0.002*s*dirX, y - 0.011*s, z},
			mflkNorm([3]float64{-0.32 * dirX, -0.94, 0}),
			mflkNorm([3]float64{0.94 * dirX, -0.32, 0}),
			[3]float64{0, 0, 1},
			0.012*s, 0.0022*s, 0.0030*s,
		)
	}
}

// mflkAddSlingSwivel adds a small iron/brass sling swivel loop below the musket.
func mflkAddSlingSwivel(p *mflkParts, x, y, z float64) {
	p.fittings.addBox(x, y+0.004, z, 0.008, 0.008, 0.008)
	p.fittings.addTorusArc([3]float64{x, y - 0.010, z}, [3]float64{0, 0, 1}, [3]float64{0, -1, 0}, 0.012, 0.0022, 0, math.Pi*2, 12, 6)
}

// mflkAddSocketBayonet attaches a classic 18th-century triangular socket bayonet at the muzzle.
func mflkAddSocketBayonet(p *mflkParts, muzzleX, barrelY, z, socketR, bladeLen float64) {
	// Cylindrical locking socket around the muzzle.
	p.barrel.addTube([3]float64{muzzleX - 0.055, barrelY, z}, [3]float64{muzzleX - 0.004, barrelY, z}, socketR+0.0028, socketR+0.0026, 14, true, true)
	// Locking ring collar.
	p.fittings.addTube([3]float64{muzzleX - 0.048, barrelY, z}, [3]float64{muzzleX - 0.038, barrelY, z}, socketR+0.0045, socketR+0.0045, 14, true, true)

	// Cranked offset elbow neck moving blade clear of the bore (below and slightly right).
	neckStart := [3]float64{muzzleX - 0.006, barrelY - socketR - 0.001, z}
	neckMid := [3]float64{muzzleX + 0.022, barrelY - socketR - 0.014, z + 0.010}
	p.barrel.addTube(neckStart, neckMid, 0.0052, 0.0046, 8, true, true)

	// Long tapered triangular-section bayonet blade (3-sided fluted needle spike).
	bladeProf := [][2]float64{
		{0.000, 0.0082},
		{bladeLen * 0.35, 0.0072},
		{bladeLen * 0.72, 0.0048},
		{bladeLen, 0.0006},
	}
	p.barrel.addRevolvedProfile(neckMid, [3]float64{1, 0, 0}, bladeProf, 3, true, true)
}

// mflkAddDisplayStand adds a beveled tabletop walnut display stand with velvet-lined cradle notches.
func mflkAddDisplayStand(p *mflkParts, xRear, xFront, baseY, cradleY, cradleW, baseDepth float64) {
	span := xFront - xRear
	midX := 0.5 * (xRear + xFront)
	baseLen := span + 0.12

	// Stepped rectangular plinth base.
	p.stock.addBox(midX, baseY+0.007, 0, baseLen, 0.014, baseDepth)
	p.stock.addBox(midX, baseY+0.018, 0, baseLen-0.018, 0.008, baseDepth-0.016)
	// Decorative brass plaque on front edge.
	p.fittings.addBox(midX, baseY+0.008, baseDepth*0.5+0.0015, 0.056, 0.010, 0.0025)

	// Two notched upright Y-cradle posts.
	for _, ux := range []float64{xRear, xFront} {
		postH := cradleY - (baseY + 0.020)
		if postH < 0.025 {
			postH = 0.025
		}
		postMidY := baseY + 0.020 + postH*0.5
		p.stock.addBox(ux, postMidY, 0, 0.018, postH, cradleW+0.014)
		// Left and right cradle ears forming the U-notch.
		earY := baseY + 0.020 + postH + 0.011
		for _, sz := range []float64{-1, 1} {
			p.stock.addBox(ux, earY, sz*(cradleW*0.5+0.005), 0.018, 0.022, 0.008)
		}
		// Crimson velvet cushion pad inside the cradle notch.
		p.velvet.addBox(ux, baseY+0.020+postH+0.002, 0, 0.020, 0.005, cradleW+0.002)
	}
}

// ============================================================================
// Low-level procedural mesh builder (mflkBuilder)
// ============================================================================

type mflkBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mflkBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

func (b *mflkBuilder) addTri(a, c, d [3]float64, uva, uvc, uvd [2]float64) {
	ab := mflkSub(c, a)
	ac := mflkSub(d, a)
	n := mflkCross(ab, ac)
	l := mflkLen(n)
	if l < 1e-10 {
		return
	}
	inv := 1.0 / l
	nf := math3d.Vec3{X: float32(n[0] * inv), Y: float32(n[1] * inv), Z: float32(n[2] * inv)}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
	)
	b.normals = append(b.normals, nf, nf, nf)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
		math3d.Vec2{X: float32(uvd[0]), Y: float32(uvd[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mflkBuilder) addQuad(a, c, d, e [3]float64, uva, uvc, uvd, uve [2]float64) {
	b.addTri(a, c, d, uva, uvc, uvd)
	b.addTri(a, d, e, uva, uvd, uve)
}

func (b *mflkBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Z
	b.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, u00, u10, u11, u01)
	// -Z
	b.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, u00, u10, u11, u01)
	// +X
	b.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, u00, u10, u11, u01)
	// -X
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// +Y
	b.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, u00, u10, u11, u01)
	// -Y
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, u00, u10, u11, u01)
}

func (b *mflkBuilder) addOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	ax = mflkNorm(ax)
	ay = mflkNorm(ay)
	az = mflkNorm(az)
	// Ensure right-handed frame so outward winding holds.
	if mflkDot(mflkCross(ax, ay), az) < 0 {
		az = mflkScale(az, -1)
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*sx*hx + ay[0]*sy*hy + az[0]*sz*hz,
			center[1] + ax[1]*sx*hx + ay[1]*sy*hy + az[1]*sz*hz,
			center[2] + ax[2]*sx*hx + ay[2]*sy*hy + az[2]*sz*hz,
		}
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	b.addQuad(p001, p101, p111, p011, u00, u10, u11, u01)
	b.addQuad(p100, p000, p010, p110, u00, u10, u11, u01)
	b.addQuad(p101, p100, p110, p111, u00, u10, u11, u01)
	b.addQuad(p000, p001, p011, p010, u00, u10, u11, u01)
	b.addQuad(p011, p111, p110, p010, u00, u10, u11, u01)
	b.addQuad(p000, p100, p101, p001, u00, u10, u11, u01)
}

func (b *mflkBuilder) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := mflkSub(p1, p0)
	length := mflkLen(dir)
	if length < 1e-8 || segs < 3 {
		return
	}
	b.addRevolvedProfile(p0, mflkScale(dir, 1.0/length), [][2]float64{{0, r0}, {length, r1}}, segs, cap0, cap1)
}

func (b *mflkBuilder) addRevolvedProfile(p0, dir [3]float64, profile [][2]float64, segs int, capStart, capEnd bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	axis := mflkNorm(dir)
	u, v := mflkBasis(axis)

	ringPt := func(t, r float64, seg int) [3]float64 {
		ang := 2 * math.Pi * float64(seg) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			p0[0] + axis[0]*t + (u[0]*ca+v[0]*sa)*r,
			p0[1] + axis[1]*t + (u[1]*ca+v[1]*sa)*r,
			p0[2] + axis[2]*t + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < len(profile)-1; i++ {
		t0, r0 := profile[i][0], profile[i][1]
		t1, r1 := profile[i+1][0], profile[i+1][1]
		v0 := float64(i) / float64(len(profile)-1)
		v1 := float64(i+1) / float64(len(profile)-1)
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			q00 := ringPt(t0, r0, s)
			q10 := ringPt(t0, r0, sNext)
			q11 := ringPt(t1, r1, sNext)
			q01 := ringPt(t1, r1, s)
			// Outward normal: (q10 - q00) x (q01 - q00) points radially outward when u x v = axis.
			b.addQuad(q00, q10, q11, q01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	if capStart && profile[0][1] > 1e-6 {
		t0, r0 := profile[0][0], profile[0][1]
		c := [3]float64{p0[0] + axis[0]*t0, p0[1] + axis[1]*t0, p0[2] + axis[2]*t0}
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := ringPt(t0, r0, s)
			d := ringPt(t0, r0, sNext)
			b.addTri(c, d, a, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd && profile[len(profile)-1][1] > 1e-6 {
		last := profile[len(profile)-1]
		t1, r1 := last[0], last[1]
		c := [3]float64{p0[0] + axis[0]*t1, p0[1] + axis[1]*t1, p0[2] + axis[2]*t1}
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := ringPt(t1, r1, s)
			d := ringPt(t1, r1, sNext)
			b.addTri(c, a, d, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

func (b *mflkBuilder) addSweptLoft(centers [][3]float64, halfWidths, halfHeights []float64, segs int) {
	n := len(centers)
	if n < 2 || len(halfWidths) != n || len(halfHeights) != n || segs < 4 {
		return
	}

	rings := make([][][3]float64, n)
	for i := 0; i < n; i++ {
		var tangent [3]float64
		if i == 0 {
			tangent = mflkSub(centers[1], centers[0])
		} else if i == n-1 {
			tangent = mflkSub(centers[n-1], centers[n-2])
		} else {
			tangent = mflkSub(centers[i+1], centers[i-1])
		}
		tangent = mflkNorm(tangent)
		// Z is always the lateral width axis for our XY-plane weapon stocks.
		sideZ := [3]float64{0, 0, 1}
		upY := mflkNorm(mflkCross(sideZ, tangent))

		ring := make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			// Slightly squared super-ellipse for ergonomic carved wood stock feel.
			ca, sa := math.Cos(ang), math.Sin(ang)
			wz := math.Copysign(math.Pow(math.Abs(ca), 0.82), ca) * halfWidths[i]
			wy := math.Copysign(math.Pow(math.Abs(sa), 0.82), sa) * halfHeights[i]
			ring[s] = [3]float64{
				centers[i][0] + sideZ[0]*wz + upY[0]*wy,
				centers[i][1] + sideZ[1]*wz + upY[1]*wy,
				centers[i][2] + sideZ[2]*wz + upY[2]*wy,
			}
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			b.addQuad(rings[i][s], rings[i+1][s], rings[i+1][sNext], rings[i][sNext],
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Cap start & end.
	for s := 0; s < segs; s++ {
		sNext := (s + 1) % segs
		b.addTri(centers[0], rings[0][s], rings[0][sNext], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		b.addTri(centers[n-1], rings[n-1][sNext], rings[n-1][s], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

func (b *mflkBuilder) addTorusArc(center, axisU, axisV [3]float64, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	u := mflkNorm(axisU)
	v := mflkNorm(axisV)
	w := mflkNorm(mflkCross(u, v))
	v = mflkNorm(mflkCross(w, u))

	closed := math.Abs((endAng-startAng)-2*math.Pi) < 1e-4
	steps := majorSegs
	if !closed {
		steps = majorSegs + 1
	}

	rings := make([][][3]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(majorSegs)
		ang := startAng + t*(endAng-startAng)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		rc := [3]float64{
			center[0] + radial[0]*majorR,
			center[1] + radial[1]*majorR,
			center[2] + radial[2]*majorR,
		}
		ring := make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			ring[j] = [3]float64{
				rc[0] + (radial[0]*cp+w[0]*sp)*minorR,
				rc[1] + (radial[1]*cp+w[1]*sp)*minorR,
				rc[2] + (radial[2]*cp+w[2]*sp)*minorR,
			}
		}
		rings[i] = ring
	}

	segCount := majorSegs
	for i := 0; i < segCount; i++ {
		iNext := i + 1
		if closed {
			iNext = (i + 1) % majorSegs
		}
		v0 := float64(i) / float64(majorSegs)
		v1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			jNext := (j + 1) % minorSegs
			u0 := float64(j) / float64(minorSegs)
			u1 := float64(j+1) / float64(minorSegs)
			b.addQuad(rings[i][j], rings[iNext][j], rings[iNext][jNext], rings[i][jNext],
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *mflkBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 || stacks < 4 || radius <= 0 {
		return
	}
	pt := func(st, sl int) [3]float64 {
		phi := math.Pi * float64(st) / float64(stacks)
		theta := 2 * math.Pi * float64(sl) / float64(slices)
		sp := math.Sin(phi)
		return [3]float64{
			center[0] + radius*sp*math.Cos(theta),
			center[1] + radius*math.Cos(phi),
			center[2] + radius*sp*math.Sin(theta),
		}
	}
	for st := 0; st < stacks; st++ {
		v0 := float64(st) / float64(stacks)
		v1 := float64(st+1) / float64(stacks)
		for sl := 0; sl < slices; sl++ {
			slNext := (sl + 1) % slices
			u0 := float64(sl) / float64(slices)
			u1 := float64(sl+1) / float64(slices)
			p00 := pt(st, sl)
			p10 := pt(st+1, sl)
			p11 := pt(st+1, slNext)
			p01 := pt(st, slNext)
			if st == 0 {
				b.addTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if st == stacks-1 {
				b.addTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				b.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// ============================================================================
// Math and I/O helpers
// ============================================================================

func mflkSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mflkScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mflkDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mflkCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mflkLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mflkNorm(a [3]float64) [3]float64 {
	l := mflkLen(a)
	if l < 1e-12 {
		return [3]float64{1, 0, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mflkBasis(axis [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mflkDot(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u = mflkNorm(mflkCross(ref, axis))
	v = mflkNorm(mflkCross(axis, u))
	return u, v
}

func mflkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mflkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mflkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mflkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mflkCleanZero(v[0]), mflkCleanZero(v[1]), mflkCleanZero(v[2])}
}

func mflkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshflintlock-*.tmp")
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
