package meshlo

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
	mltbDefaultPreset = "scifi"
	mltbDefaultRarity = "rare"
	mltbDefaultScale  = 1.0
	mltbDefaultSeed   = int64(1)
)

var MeshlootboxCommand = &clikit.Command{
	Name:    "meshlootbox",
	Summary: "Generate procedural supply-drop crates, sci-fi rarity loot pods, battle-royale air-drops, tactical weapon cases, and relic lockbox GLBs",
	Define:  mltbDefine,
}

type mltbOptions struct {
	Preset string
	Rarity string
	Scale  float64
	Open   bool
	Beacon bool
	Seed   int64
}

type mltbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Rarity    string     `json:"rarity"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Beacon    bool       `json:"beacon"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mltbResult struct {
	clikit.Result
	mltbReport
}

func mltbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		rarity  string
		beacon  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mltbDefaultPreset, "lootbox `style`: scifi, airdrop, weaponcase, legendary, cyber, or open; kiln gen mesh supplydrop is the full version of airdrop")
	fs.Float64Var(&scale, "scale", mltbDefaultScale, "uniform scale `factor` (> 0)")
	clikit.OpenSwitchVar(fs, &openLid, "open", false, "open `fraction`, 0 or 1: hinge lid open at an angle revealing interior tray and loot")
	fs.StringVar(&rarity, "rarity", mltbDefaultRarity, "rarity emissive `tier`: common, rare, epic, legendary, or mythic")
	fs.BoolVar(&beacon, "beacon", false, "attach a vertical signal antenna and strobe beacon")
	fs.Int64Var(&seed, "seed", mltbDefaultSeed, "deterministic PRNG `seed` for micro-detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lootbox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lootbox needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mltbValidPreset(presetNorm) {
			return clikit.Usagef("-style must be scifi, airdrop, weaponcase, legendary, cyber, or open, got %q", preset)
		}

		rarityNorm := strings.ToLower(strings.TrimSpace(rarity))
		if !mltbValidRarity(rarityNorm) {
			return clikit.Usagef("-rarity must be common, rare, epic, legendary, or mythic, got %q", rarity)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		effectiveOpen := openLid || presetNorm == "open"
		opts := mltbOptions{
			Preset: presetNorm,
			Rarity: rarityNorm,
			Scale:  scale,
			Open:   effectiveOpen,
			Beacon: beacon,
			Seed:   seed,
		}

		rep, err := mltbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mltbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlootbox"},
			mltbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, rarity=%s, open=%t, beacon=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Rarity, rep.Open, rep.Beacon, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mltbValidPreset(p string) bool {
	switch p {
	case "scifi", "airdrop", "weaponcase", "legendary", "cyber", "open":
		return true
	default:
		return false
	}
}

func mltbValidRarity(r string) bool {
	switch r {
	case "common", "rare", "epic", "legendary", "mythic":
		return true
	default:
		return false
	}
}

// mltbRarityColor returns linear RGB for the rarity-colored emissive LED strips and core.
func mltbRarityColor(rarity string) [3]float64 {
	switch rarity {
	case "common":
		return mltbHexLinear(0xdc, 0xe6, 0xf2)
	case "rare":
		return mltbHexLinear(0x28, 0x9c, 0xff)
	case "epic":
		return mltbHexLinear(0xb4, 0x48, 0xff)
	case "legendary":
		return mltbHexLinear(0xff, 0xaa, 0x18)
	case "mythic":
		return mltbHexLinear(0xff, 0x2a, 0x4a)
	default:
		return mltbHexLinear(0x28, 0x9c, 0xff)
	}
}

type mltbPalette struct {
	shellName     string
	shellColor    [3]float64
	shellRough    float32
	shellMetal    float32
	bumperName    string
	bumperColor   [3]float64
	bumperRough   float32
	bumperMetal   float32
	hardwareName  string
	hardwareColor [3]float64
	hardwareRough float32
	hardwareMetal float32
	interiorName  string
	interiorColor [3]float64
	interiorRough float32
	interiorMetal float32
	accName       string
	accColor      [3]float64
	accRough      float32
	accMetal      float32
}

func mltbPaletteForPreset(preset string) mltbPalette {
	switch preset {
	case "airdrop":
		return mltbPalette{
			shellName:     "lootbox_shell_steel",
			shellColor:    mltbHexLinear(0x3b, 0x52, 0x3c),
			shellRough:    0.58,
			shellMetal:    0.45,
			bumperName:    "lootbox_bumper_hazard",
			bumperColor:   mltbHexLinear(0xd4, 0x8d, 0x1e),
			bumperRough:   0.52,
			bumperMetal:   0.25,
			hardwareName:  "lootbox_hardware_steel",
			hardwareColor: mltbHexLinear(0x28, 0x2c, 0x30),
			hardwareRough: 0.40,
			hardwareMetal: 0.85,
			interiorName:  "lootbox_interior_foam",
			interiorColor: mltbHexLinear(0x22, 0x24, 0x28),
			interiorRough: 0.88,
			interiorMetal: 0.02,
			accName:       "lootbox_parachute_canvas",
			accColor:      mltbHexLinear(0xc8, 0x44, 0x2a),
			accRough:      0.84,
			accMetal:      0.02,
		}
	case "weaponcase":
		return mltbPalette{
			shellName:     "lootbox_shell_polymer",
			shellColor:    mltbHexLinear(0x2b, 0x30, 0x34),
			shellRough:    0.66,
			shellMetal:    0.12,
			bumperName:    "lootbox_bumper_rubber",
			bumperColor:   mltbHexLinear(0x18, 0x1a, 0x1d),
			bumperRough:   0.78,
			bumperMetal:   0.05,
			hardwareName:  "lootbox_hardware_clasp",
			hardwareColor: mltbHexLinear(0x4a, 0x50, 0x56),
			hardwareRough: 0.36,
			hardwareMetal: 0.82,
			interiorName:  "lootbox_interior_foam",
			interiorColor: mltbHexLinear(0x1d, 0x20, 0x24),
			interiorRough: 0.92,
			interiorMetal: 0.01,
			accName:       "lootbox_weapon_module",
			accColor:      mltbHexLinear(0x52, 0x5c, 0x4c),
			accRough:      0.46,
			accMetal:      0.65,
		}
	case "legendary":
		return mltbPalette{
			shellName:     "lootbox_shell_obsidian",
			shellColor:    mltbHexLinear(0x1b, 0x19, 0x24),
			shellRough:    0.26,
			shellMetal:    0.35,
			bumperName:    "lootbox_filigree_gold",
			bumperColor:   mltbHexLinear(0xd8, 0xa8, 0x38),
			bumperRough:   0.24,
			bumperMetal:   0.92,
			hardwareName:  "lootbox_hardware_bronze",
			hardwareColor: mltbHexLinear(0x6e, 0x52, 0x28),
			hardwareRough: 0.34,
			hardwareMetal: 0.86,
			interiorName:  "lootbox_interior_velvet",
			interiorColor: mltbHexLinear(0x4a, 0x10, 0x22),
			interiorRough: 0.90,
			interiorMetal: 0.02,
			accName:       "lootbox_relic_accent",
			accColor:      mltbHexLinear(0xc4, 0x98, 0x44),
			accRough:      0.28,
			accMetal:      0.88,
		}
	case "cyber":
		return mltbPalette{
			shellName:     "lootbox_shell_carbon",
			shellColor:    mltbHexLinear(0x1c, 0x20, 0x2a),
			shellRough:    0.34,
			shellMetal:    0.58,
			bumperName:    "lootbox_bumper_titanium",
			bumperColor:   mltbHexLinear(0x3a, 0x42, 0x52),
			bumperRough:   0.32,
			bumperMetal:   0.78,
			hardwareName:  "lootbox_hardware_dark",
			hardwareColor: mltbHexLinear(0x14, 0x16, 0x1c),
			hardwareRough: 0.42,
			hardwareMetal: 0.80,
			interiorName:  "lootbox_interior_foam",
			interiorColor: mltbHexLinear(0x18, 0x1c, 0x24),
			interiorRough: 0.86,
			interiorMetal: 0.05,
			accName:       "lootbox_holo_emitter",
			accColor:      mltbHexLinear(0x5c, 0x68, 0x7a),
			accRough:      0.28,
			accMetal:      0.85,
		}
	case "open":
		return mltbPalette{
			shellName:     "lootbox_shell_tactical",
			shellColor:    mltbHexLinear(0x3d, 0x46, 0x52),
			shellRough:    0.44,
			shellMetal:    0.55,
			bumperName:    "lootbox_bumper_armor",
			bumperColor:   mltbHexLinear(0x23, 0x28, 0x30),
			bumperRough:   0.62,
			bumperMetal:   0.30,
			hardwareName:  "lootbox_hardware_gunmetal",
			hardwareColor: mltbHexLinear(0x30, 0x34, 0x3c),
			hardwareRough: 0.36,
			hardwareMetal: 0.84,
			interiorName:  "lootbox_interior_foam",
			interiorColor: mltbHexLinear(0x1e, 0x22, 0x2a),
			interiorRough: 0.90,
			interiorMetal: 0.02,
			accName:       "lootbox_loot_canister",
			accColor:      mltbHexLinear(0xb8, 0xc2, 0xcc),
			accRough:      0.32,
			accMetal:      0.78,
		}
	default: // scifi
		return mltbPalette{
			shellName:     "lootbox_shell_alloy",
			shellColor:    mltbHexLinear(0x8c, 0x96, 0xa4),
			shellRough:    0.36,
			shellMetal:    0.68,
			bumperName:    "lootbox_bumper_armor",
			bumperColor:   mltbHexLinear(0x26, 0x2c, 0x36),
			bumperRough:   0.54,
			bumperMetal:   0.40,
			hardwareName:  "lootbox_hardware_pneumatic",
			hardwareColor: mltbHexLinear(0x38, 0x3e, 0x48),
			hardwareRough: 0.32,
			hardwareMetal: 0.88,
			interiorName:  "lootbox_interior_foam",
			interiorColor: mltbHexLinear(0x1c, 0x20, 0x28),
			interiorRough: 0.88,
			interiorMetal: 0.02,
			accName:       "lootbox_module_casing",
			accColor:      mltbHexLinear(0x5a, 0x66, 0x76),
			accRough:      0.38,
			accMetal:      0.72,
		}
	}
}

type mltbMaterials struct {
	shell     *mltbSubmesh
	bumper    *mltbSubmesh
	hardware  *mltbSubmesh
	emissive  *mltbSubmesh
	interior  *mltbSubmesh
	accessory *mltbSubmesh
}

func mltbNewMaterials() *mltbMaterials {
	return &mltbMaterials{
		shell:     &mltbSubmesh{},
		bumper:    &mltbSubmesh{},
		hardware:  &mltbSubmesh{},
		emissive:  &mltbSubmesh{},
		interior:  &mltbSubmesh{},
		accessory: &mltbSubmesh{},
	}
}

func (m *mltbMaterials) all() []*mltbSubmesh {
	return []*mltbSubmesh{m.shell, m.bumper, m.hardware, m.emissive, m.interior, m.accessory}
}

func (m *mltbMaterials) marks() [6]int {
	return [6]int{
		len(m.shell.positions),
		len(m.bumper.positions),
		len(m.hardware.positions),
		len(m.emissive.positions),
		len(m.interior.positions),
		len(m.accessory.positions),
	}
}

// mltbRotateSince pivots all vertices added after marks around a horizontal hinge line (0, pivotY, pivotZ) by rotX radians.
func (m *mltbMaterials) rotateSince(marks [6]int, pivotY, pivotZ, rotX float64) {
	subs := m.all()
	for i, s := range subs {
		s.rotateXFrom(marks[i], pivotY, pivotZ, rotX)
	}
}

func mltbBuild(opts mltbOptions) (*scenemodel.Built, mltbReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mltbDefaultPreset
	}
	if !mltbValidPreset(preset) {
		return nil, mltbReport{}, fmt.Errorf("gen mesh lootbox: unsupported style %q", opts.Preset)
	}
	rarity := strings.ToLower(strings.TrimSpace(opts.Rarity))
	if rarity == "" {
		rarity = mltbDefaultRarity
	}
	if !mltbValidRarity(rarity) {
		return nil, mltbReport{}, fmt.Errorf("gen mesh lootbox: unsupported rarity %q", opts.Rarity)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mltbReport{}, fmt.Errorf("gen mesh lootbox: scale must be finite and > 0, got %v", opts.Scale)
	}
	openLid := opts.Open || preset == "open"

	mats := mltbNewMaterials()
	rng := mltbNewRNG(opts.Seed)

	var beaconAnchor [3]float64
	switch preset {
	case "scifi":
		beaconAnchor = mltbBuildSciFi(mats, rng, openLid)
	case "airdrop":
		beaconAnchor = mltbBuildAirdrop(mats, rng, openLid)
	case "weaponcase":
		beaconAnchor = mltbBuildWeaponCase(mats, rng, openLid)
	case "legendary":
		beaconAnchor = mltbBuildLegendary(mats, rng, openLid)
	case "cyber":
		beaconAnchor = mltbBuildCyber(mats, rng, openLid)
	case "open":
		beaconAnchor = mltbBuildOpenCrate(mats, rng)
	}

	if opts.Beacon {
		mltbAddSignalBeacon(mats, beaconAnchor[0], beaconAnchor[1], beaconAnchor[2], rng)
	}

	// Scale uniformly and ground cleanly on y = 0.
	mltbScaleAndGround(mats.all(), opts.Scale)

	pal := mltbPaletteForPreset(preset)
	emissiveRGB := mltbRarityColor(rarity)

	matDefs := []struct {
		sub *mltbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.shell,
			mat: scenemodel.Material{
				Name:      pal.shellName,
				BaseColor: math3d.Vec4{X: float32(pal.shellColor[0]), Y: float32(pal.shellColor[1]), Z: float32(pal.shellColor[2]), W: 1},
				Roughness: pal.shellRough,
				Metallic:  pal.shellMetal,
			},
		},
		{
			sub: mats.bumper,
			mat: scenemodel.Material{
				Name:      pal.bumperName,
				BaseColor: math3d.Vec4{X: float32(pal.bumperColor[0]), Y: float32(pal.bumperColor[1]), Z: float32(pal.bumperColor[2]), W: 1},
				Roughness: pal.bumperRough,
				Metallic:  pal.bumperMetal,
			},
		},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name:      pal.hardwareName,
				BaseColor: math3d.Vec4{X: float32(pal.hardwareColor[0]), Y: float32(pal.hardwareColor[1]), Z: float32(pal.hardwareColor[2]), W: 1},
				Roughness: pal.hardwareRough,
				Metallic:  pal.hardwareMetal,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "lootbox_emissive_" + rarity,
				BaseColor: math3d.Vec4{X: float32(emissiveRGB[0]), Y: float32(emissiveRGB[1]), Z: float32(emissiveRGB[2]), W: 1},
				Emissive:  math3d.Vec3{X: float32(emissiveRGB[0] * 2.2), Y: float32(emissiveRGB[1] * 2.2), Z: float32(emissiveRGB[2] * 2.2)},
				Roughness: 0.16,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.interior,
			mat: scenemodel.Material{
				Name:      pal.interiorName,
				BaseColor: math3d.Vec4{X: float32(pal.interiorColor[0]), Y: float32(pal.interiorColor[1]), Z: float32(pal.interiorColor[2]), W: 1},
				Roughness: pal.interiorRough,
				Metallic:  pal.interiorMetal,
			},
		},
		{
			sub: mats.accessory,
			mat: scenemodel.Material{
				Name:      pal.accName,
				BaseColor: math3d.Vec4{X: float32(pal.accColor[0]), Y: float32(pal.accColor[1]), Z: float32(pal.accColor[2]), W: 1},
				Roughness: pal.accRough,
				Metallic:  pal.accMetal,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lootbox")
	if err := root.AddChild(node); err != nil {
		return nil, mltbReport{}, fmt.Errorf("gen mesh lootbox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lootbox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lootbox",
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

	rep := mltbReport{
		Preset:    preset,
		Rarity:    rarity,
		Scale:     opts.Scale,
		Open:      openLid,
		Beacon:    opts.Beacon,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mltbCleanVec3(bMin),
		BoundsMax: mltbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mltbWriteGLB(outPath string, opts mltbOptions) (mltbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mltbReport{}, errors.New("gen mesh lootbox: output path is required")
	}
	built, rep, err := mltbBuild(opts)
	if err != nil {
		return mltbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mltbReport{}, fmt.Errorf("gen mesh lootbox: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mltbReport{}, fmt.Errorf("gen mesh lootbox: mkdir: %w", err)
	}
	if err := mltbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mltbReport{}, fmt.Errorf("gen mesh lootbox: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Preset Builders
// =============================================================================

// mltbBuildSciFi builds a beveled futuristic armored supply pod with pneumatic
// side struts, glowing rarity LED trim strips, recessed digital keypad, and angled split lid.
func mltbBuildSciFi(m *mltbMaterials, rng *mltbRNG, openLid bool) [3]float64 {
	const (
		w     = 1.16
		d     = 0.72
		baseH = 0.42
		lidH  = 0.22
		footH = 0.05
	)

	// Grounded corner feet pads.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.40), footH*0.5, sz*(d*0.38), 0.18, footH, 0.16, 0.015)
		}
	}

	// Lower armored hull (chamfered pod body).
	bodyCenterY := footH + baseH*0.5
	m.shell.addChamferBox(0, bodyCenterY, 0, w, baseH, d, 0.06)

	// Upper rim collar around the split line.
	rimY := footH + baseH
	m.bumper.addChamferBox(0, rimY-0.024, 0, w+0.03, 0.052, d+0.03, 0.015)

	// Corner armor bumpers on lower hull.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.46), bodyCenterY, sz*(d*0.44), 0.14, baseH*0.82, 0.14, 0.02)
		}
	}

	// Pneumatic side struts (left and right exterior pistons).
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 + 0.045)
		for _, sz := range []float64{-0.18, 0.18} {
			// Lower mount bracket.
			m.hardware.addBox(sx*(w*0.5+0.018), footH+0.10, sz, 0.05, 0.07, 0.07)
			// Outer cylinder sleeve.
			m.hardware.addCylinder(px, footH+0.09, sz, px, footH+0.28, sz, 0.026, 0.026, 10, true, true)
			// Inner chrome piston rod.
			m.accessory.addCylinder(px, footH+0.28, sz, px, rimY+0.02, sz, 0.015, 0.015, 10, true, true)
		}
		// Side carry rail.
		m.hardware.addCylinder(sx*(w*0.5+0.05), bodyCenterY, -0.22, sx*(w*0.5+0.05), bodyCenterY, 0.22, 0.014, 0.014, 8, true, true)
	}

	// Glowing rarity LED trim strips along front, back, and sides.
	ledY := footH + baseH*0.64
	m.emissive.addBox(0, ledY, d*0.5+0.008, w*0.66, 0.024, 0.016)
	m.emissive.addBox(0, ledY, -(d*0.5 + 0.008), w*0.66, 0.024, 0.016)
	for _, sx := range []float64{-1, 1} {
		m.emissive.addBox(sx*(w*0.5+0.008), ledY, 0, 0.016, 0.024, d*0.44)
	}

	// Recessed digital keypad assembly on front face.
	kpZ := d*0.5 + 0.012
	m.hardware.addChamferBox(0, footH+baseH*0.36, kpZ, 0.24, 0.17, 0.028, 0.008)
	// Illuminated screen readout strip.
	m.emissive.addBox(0, footH+baseH*0.41, kpZ+0.015, 0.16, 0.032, 0.008)
	// 3x3 tactile keypad buttons.
	for row := 0; row < 3; row++ {
		for col := -1; col <= 1; col++ {
			bx := float64(col) * 0.044
			by := footH + baseH*0.30 + float64(row)*0.032
			if (row+col+int(rng.nextUint64()%3))%4 == 0 {
				m.emissive.addBox(bx, by, kpZ+0.016, 0.028, 0.018, 0.010)
			} else {
				m.bumper.addBox(bx, by, kpZ+0.016, 0.028, 0.018, 0.010)
			}
		}
	}

	// Rear heavy hinges.
	for _, hx := range []float64{-0.34, 0.34} {
		m.hardware.addCylinder(hx-0.05, rimY, -(d*0.5 + 0.02), hx+0.05, rimY, -(d*0.5 + 0.02), 0.024, 0.024, 10, true, true)
	}

	// Interior foam tray and loot items (always present so open state is rich).
	mltbAddInteriorTrayAndLoot(m, w*0.86, d*0.80, rimY-0.04, rng, true)

	// Angled split lid (hinged at rear edge).
	marks := m.marks()
	lidCenterY := rimY + lidH*0.46
	// Main split armored hood (two angled halves with a central spine channel).
	m.shell.addChamferBox(-w*0.245, lidCenterY, 0, w*0.47, lidH, d*0.92, 0.045)
	m.shell.addChamferBox(w*0.245, lidCenterY, 0, w*0.47, lidH, d*0.92, 0.045)
	// Central spine bridge and glowing seam.
	m.bumper.addChamferBox(0, rimY+lidH*0.78, 0, 0.12, 0.06, d*0.86, 0.012)
	m.emissive.addBox(0, rimY+lidH*0.92, 0, 0.04, 0.022, d*0.74)
	// Front locking latches on lid.
	for _, lx := range []float64{-0.30, 0.30} {
		m.hardware.addBox(lx, rimY+0.04, d*0.46, 0.08, 0.10, 0.04)
		m.emissive.addBox(lx, rimY+0.04, d*0.485, 0.036, 0.016, 0.008)
	}
	// Recessed lid lining.
	m.interior.addBox(0, rimY+0.012, 0, w*0.82, 0.02, d*0.76)

	if openLid {
		m.rotateSince(marks, rimY, -(d * 0.5), -1.18) // ~68 degrees open
		return [3]float64{w * 0.36, rimY, -(d * 0.38)}
	}
	return [3]float64{w * 0.30, rimY + lidH, -(d * 0.24)}
}

// mltbBuildAirdrop builds a battle-royale heavy steel/canvas parachute supply crate
// with reinforced corner bumpers, tie-down D-rings, flare beacon, and collapsed chute bundle on top.
func mltbBuildAirdrop(m *mltbMaterials, rng *mltbRNG, openLid bool) [3]float64 {
	const (
		s     = 1.04 // near-cubic heavy drop crate
		baseH = 0.72
		lidH  = 0.16
		skidH = 0.07
	)

	// Heavy pallet skids on ground.
	for _, sx := range []float64{-0.36, 0, 0.36} {
		m.bumper.addBox(sx, skidH*0.5, 0, 0.14, skidH, s*0.96)
	}

	// Main heavy steel cube body.
	bodyY := skidH + baseH*0.5
	m.shell.addBox(0, bodyY, 0, s, baseH, s)

	// Corrugated steel side ribs.
	for _, side := range []float64{-1, 1} {
		for _, off := range []float64{-0.24, 0, 0.24} {
			m.shell.addBox(side*(s*0.5+0.014), bodyY, off, 0.028, baseH*0.76, 0.07)
			m.shell.addBox(off, bodyY, side*(s*0.5+0.014), 0.07, baseH*0.76, 0.028)
		}
	}

	// Reinforced yellow/hazard corner bumpers (8 corners of lower body).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Vertical corner angle iron.
			m.bumper.addBox(sx*(s*0.5+0.008), bodyY, sz*(s*0.5+0.008), 0.11, baseH+0.02, 0.11)
			// Heavy lower & upper corner caps.
			m.bumper.addChamferBox(sx*(s*0.5+0.016), skidH+0.06, sz*(s*0.5+0.016), 0.15, 0.12, 0.15, 0.015)
			m.bumper.addChamferBox(sx*(s*0.5+0.016), skidH+baseH-0.06, sz*(s*0.5+0.016), 0.15, 0.12, 0.15, 0.015)
		}
	}

	// Tie-down D-rings on all four sides.
	dRingY := skidH + baseH*0.72
	for _, side := range []float64{-1, 1} {
		for _, off := range []float64{-0.30, 0.30} {
			// X-face D-ring.
			m.hardware.addBox(side*(s*0.5+0.022), dRingY, off, 0.036, 0.06, 0.06)
			m.hardware.addPrismRing(side*(s*0.5+0.048), dRingY-0.02, off, 0.042, 0.026, 0.018, 8)
			// Z-face D-ring.
			m.hardware.addBox(off, dRingY, side*(s*0.5+0.022), 0.06, 0.06, 0.036)
			m.hardware.addPrismRing(off, dRingY-0.02, side*(s*0.5+0.048), 0.042, 0.026, 0.018, 8)
		}
	}

	// Rarity status beacon strips near top rim.
	rimY := skidH + baseH
	m.emissive.addBox(0, rimY-0.05, s*0.5+0.018, s*0.42, 0.032, 0.016)
	m.emissive.addBox(0, rimY-0.05, -(s*0.5 + 0.018), s*0.42, 0.032, 0.016)

	// Rear hinges.
	for _, hx := range []float64{-0.30, 0.30} {
		m.hardware.addCylinder(hx-0.06, rimY, -(s*0.5 + 0.026), hx+0.06, rimY, -(s*0.5 + 0.026), 0.026, 0.026, 10, true, true)
	}

	// Interior foam tray and loot.
	mltbAddInteriorTrayAndLoot(m, s*0.84, s*0.84, rimY-0.04, rng, true)

	// Heavy lid + collapsed parachute bundle + flare beacon.
	marks := m.marks()
	m.shell.addChamferBox(0, rimY+lidH*0.5, 0, s+0.04, lidH, s+0.04, 0.03)
	m.interior.addBox(0, rimY+0.012, 0, s*0.82, 0.02, s*0.82)
	// Front heavy clasps.
	for _, lx := range []float64{-0.28, 0.28} {
		m.hardware.addBox(lx, rimY+0.02, s*0.5+0.03, 0.09, 0.14, 0.045)
	}

	lidTopY := rimY + lidH
	// Collapsed parachute bundle strapped on top (organic lumpy folded canvas pack).
	jitterX := (rng.float64() - 0.5) * 0.04
	jitterZ := (rng.float64() - 0.5) * 0.04
	m.accessory.addSphere(-0.10+jitterX, lidTopY+0.11, 0.02+jitterZ, 0.28, 0.14, 0.24, 12, 8)
	m.accessory.addSphere(0.08+jitterX, lidTopY+0.09, -0.06+jitterZ, 0.22, 0.11, 0.20, 10, 8)
	// Parachute harness straps across lid.
	m.hardware.addBox(-0.04, lidTopY+0.02, 0, 0.05, 0.03, s*0.92)
	m.hardware.addBox(0, lidTopY+0.02, 0.02, s*0.92, 0.03, 0.05)

	// Built-in compact flare beacon canister on lid corner.
	fx, fz := 0.34, 0.30
	m.hardware.addCylinder(fx, lidTopY, fz, fx, lidTopY+0.11, fz, 0.045, 0.040, 10, true, true)
	m.emissive.addCylinder(fx, lidTopY+0.11, fz, fx, lidTopY+0.18, fz, 0.036, 0.030, 10, true, true)
	m.emissive.addSphere(fx, lidTopY+0.19, fz, 0.032, 0.024, 0.032, 10, 6)

	if openLid {
		m.rotateSince(marks, rimY, -(s * 0.5), -1.15)
		return [3]float64{s * 0.38, rimY, -(s * 0.38)}
	}
	return [3]float64{0.34, lidTopY, -0.30}
}

// mltbBuildWeaponCase builds a long hard-shell tactical rifle/gear pelican case
// with ribbed lid, pressure valve, and 4 locking clasps.
func mltbBuildWeaponCase(m *mltbMaterials, rng *mltbRNG, openLid bool) [3]float64 {
	const (
		w     = 1.48
		d     = 0.54
		baseH = 0.20
		lidH  = 0.12
		footH = 0.025
	)

	// Rubberized feet strips.
	for _, fx := range []float64{-0.56, 0, 0.56} {
		m.bumper.addBox(fx, footH*0.5, 0, 0.12, footH, d*0.86)
	}

	// Lower hard-shell polymer tub.
	bodyY := footH + baseH*0.5
	m.shell.addChamferBox(0, bodyY, 0, w, baseH, d, 0.032)

	// Corner rubber bumpers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.47), bodyY, sz*(d*0.45), 0.12, baseH*0.92, 0.10, 0.015)
		}
	}

	// Gasket seal lip around perimeter.
	rimY := footH + baseH
	m.bumper.addBox(0, rimY-0.011, 0, w+0.02, 0.026, d+0.02)

	// Front molded carry handle.
	m.hardware.addBox(-0.14, bodyY, d*0.5+0.025, 0.032, 0.04, 0.05)
	m.hardware.addBox(0.14, bodyY, d*0.5+0.025, 0.032, 0.04, 0.05)
	m.hardware.addCylinder(-0.15, bodyY, d*0.5+0.052, 0.15, bodyY, d*0.5+0.052, 0.018, 0.018, 10, true, true)

	// Pressure equalization valve on front-left lower face.
	vx := -0.44
	m.hardware.addCylinder(vx, bodyY, d*0.5, vx, bodyY, d*0.5+0.032, 0.030, 0.028, 12, true, true)
	m.emissive.addCylinder(vx, bodyY, d*0.5+0.032, vx, bodyY, d*0.5+0.038, 0.014, 0.014, 10, true, true)

	// Rarity ID light strip on front-right.
	m.emissive.addBox(0.46, bodyY+0.02, d*0.5+0.008, 0.18, 0.018, 0.012)

	// 4 rear hinges.
	for _, hx := range []float64{-0.54, -0.20, 0.20, 0.54} {
		m.hardware.addCylinder(hx-0.04, rimY, -(d*0.5 + 0.018), hx+0.04, rimY, -(d*0.5 + 0.018), 0.018, 0.018, 10, true, true)
	}

	// Cushioned pick-and-pluck foam tray + tactical rifle/weapon modules inside.
	m.interior.addBox(0, rimY-0.025, 0, w*0.92, 0.045, d*0.84)
	mltbAddWeaponTrayContents(m, rimY-0.002, rng)

	// Ribbed lid with 4 locking clasps.
	marks := m.marks()
	lidY := rimY + lidH*0.5
	m.shell.addChamferBox(0, lidY, 0, w, lidH, d, 0.03)
	// Convoluted egg-crate foam lining under lid.
	m.interior.addBox(0, rimY+0.012, 0, w*0.90, 0.022, d*0.82)

	// Structural reinforcement ribs across top of lid.
	lidTopY := rimY + lidH
	for i := -3; i <= 3; i++ {
		rx := float64(i) * 0.18
		m.bumper.addChamferBox(rx, lidTopY+0.010, 0, 0.055, 0.024, d*0.80, 0.006)
	}
	// Longitudinal rarity accent channel on lid.
	m.emissive.addBox(0, lidTopY+0.006, d*0.30, w*0.76, 0.012, 0.016)
	m.emissive.addBox(0, lidTopY+0.006, -d*0.30, w*0.76, 0.012, 0.016)

	// 4 locking clasps along the front edge.
	for _, cx := range []float64{-0.56, -0.26, 0.26, 0.56} {
		m.hardware.addChamferBox(cx, rimY+0.01, d*0.5+0.020, 0.075, 0.11, 0.036, 0.006)
		m.bumper.addBox(cx, rimY+0.01, d*0.5+0.040, 0.044, 0.032, 0.012)
	}

	if openLid {
		m.rotateSince(marks, rimY, -(d * 0.5), -1.32) // ~76 degrees open
		return [3]float64{w * 0.40, rimY, -(d * 0.36)}
	}
	return [3]float64{w * 0.38, lidTopY, -(d * 0.24)}
}

// mltbBuildLegendary builds an ornate chamfered gold-and-obsidian relic loot vault
// with glowing crystal core and filigree clasps.
func mltbBuildLegendary(m *mltbMaterials, rng *mltbRNG, openLid bool) [3]float64 {
	const (
		w       = 1.12
		d       = 0.76
		baseH   = 0.44
		lidH    = 0.26
		plinthH = 0.07
	)

	// Stepped obsidian & gilded plinth base.
	m.bumper.addChamferBox(0, plinthH*0.5, 0, w+0.08, plinthH, d+0.08, 0.025)

	// Chamfered obsidian vault body.
	bodyY := plinthH + baseH*0.5
	m.shell.addChamferBox(0, bodyY, 0, w, baseH, d, 0.07)

	// Ornate gold filigree corner pilasters and horizontal bands.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.46), bodyY, sz*(d*0.44), 0.13, baseH+0.02, 0.13, 0.022)
			// Decorative gold finial stud.
			m.bumper.addOctaCrystal(sx*(w*0.47), plinthH+baseH*0.5, sz*(d*0.46), 0.045, 0.07, 0.045)
		}
	}
	// Gold trim bands encircling the vault.
	rimY := plinthH + baseH
	m.bumper.addChamferBox(0, rimY-0.024, 0, w+0.04, 0.052, d+0.04, 0.014)
	m.bumper.addBox(0, plinthH+0.06, 0, w+0.02, 0.032, d+0.02)

	// Front glowing crystal lock core set into gold filigree bezel.
	coreZ := d*0.5 + 0.018
	m.bumper.addChamferBox(0, bodyY+0.02, coreZ, 0.22, 0.22, 0.04, 0.02)
	m.emissive.addOctaCrystal(0, bodyY+0.02, coreZ+0.028, 0.065, 0.095, 0.042)
	// Side glowing rune inlays.
	for _, sx := range []float64{-1, 1} {
		m.emissive.addBox(sx*(w*0.5+0.008), bodyY, 0, 0.016, 0.032, d*0.48)
	}
	// Front filigree clasps.
	for _, lx := range []float64{-0.32, 0.32} {
		m.hardware.addChamferBox(lx, rimY-0.01, d*0.5+0.018, 0.08, 0.14, 0.036, 0.008)
		m.bumper.addOctaCrystal(lx, rimY-0.01, d*0.5+0.042, 0.028, 0.044, 0.018)
	}

	// Rear hinges.
	for _, hx := range []float64{-0.32, 0.32} {
		m.hardware.addCylinder(hx-0.05, rimY, -(d*0.5 + 0.022), hx+0.05, rimY, -(d*0.5 + 0.022), 0.024, 0.024, 10, true, true)
	}

	// Velvet interior tray and glowing relic core / loot inside.
	m.interior.addBox(0, rimY-0.03, 0, w*0.84, 0.05, d*0.78)
	// Central floating/mounted crystal relic core inside vault.
	m.accessory.addCylinder(0, rimY-0.01, 0, 0, rimY+0.05, 0, 0.14, 0.10, 8, true, true)
	m.emissive.addOctaCrystal(0, rimY+0.13, 0, 0.09, 0.13, 0.09)
	// Flanking gilded relic ingots / shards.
	for _, sx := range []float64{-0.28, 0.28} {
		m.accessory.addChamferBox(sx, rimY+0.035, 0.04*(rng.float64()-0.5), 0.16, 0.06, 0.26, 0.012)
		m.emissive.addBox(sx, rimY+0.068, 0, 0.04, 0.014, 0.18)
	}

	// Vaulted chamfered crown lid.
	marks := m.marks()
	m.shell.addChamferBox(0, rimY+lidH*0.38, 0, w*0.98, lidH*0.72, d*0.96, 0.06)
	m.shell.addChamferBox(0, rimY+lidH*0.80, 0, w*0.74, lidH*0.36, d*0.70, 0.04)
	// Gold ribs arching over the lid.
	for _, rx := range []float64{-0.32, 0, 0.32} {
		m.bumper.addChamferBox(rx, rimY+lidH*0.54, 0, 0.055, lidH*0.92, d*0.94, 0.012)
	}
	// Top crown glowing crystal finial.
	lidTopY := rimY + lidH
	m.bumper.addPrismRing(0, lidTopY+0.015, 0, 0.14, 0.09, 0.03, 8)
	m.emissive.addOctaCrystal(0, lidTopY+0.075, 0, 0.065, 0.09, 0.065)
	m.interior.addBox(0, rimY+0.012, 0, w*0.80, 0.02, d*0.74)

	if openLid {
		m.rotateSince(marks, rimY, -(d * 0.5), -1.16)
		return [3]float64{w * 0.36, rimY, -(d * 0.38)}
	}
	return [3]float64{w * 0.30, lidTopY, -(d * 0.24)}
}

// mltbBuildCyber builds a neon-trimmed dark-carbon hexagonal loot canister
// with holographic projection emitter.
func mltbBuildCyber(m *mltbMaterials, rng *mltbRNG, openLid bool) [3]float64 {
	const (
		radius = 0.44
		baseH  = 0.68
		capH   = 0.14
		footH  = 0.06
	)

	// Grounded hexagonal pedestal ring + 6 stabilizer feet.
	m.bumper.addCylinder(0, 0, 0, 0, footH, 0, radius*1.06, radius*1.02, 6, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		fx := math.Cos(ang) * radius * 0.96
		fz := math.Sin(ang) * radius * 0.96
		m.hardware.addRotBox(fx, footH*0.5, fz, 0.12, footH, 0.08, 0, -ang, 0)
	}

	// Main dark-carbon hexagonal canister core.
	m.shell.addCylinder(0, footH, 0, 0, footH+baseH, 0, radius, radius*0.96, 6, true, true)

	// 6 vertical armored corner ribs + neon LED edge strips.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		rx := math.Cos(ang) * radius * 0.99
		rz := math.Sin(ang) * radius * 0.99
		m.bumper.addRotBox(rx, footH+baseH*0.5, rz, 0.065, baseH*0.92, 0.065, 0, -ang, 0)

		// Neon strip inset on each vertical rib.
		nx := math.Cos(ang) * (radius + 0.028)
		nz := math.Sin(ang) * (radius + 0.028)
		m.emissive.addRotBox(nx, footH+baseH*0.5, nz, 0.022, baseH*0.72, 0.022, 0, -ang, 0)
	}

	// Horizontal neon collar bands.
	rimY := footH + baseH
	m.emissive.addPrismRing(0, footH+0.12, 0, radius*1.02, radius*0.94, 0.026, 6)
	m.emissive.addPrismRing(0, rimY-0.06, 0, radius*1.00, radius*0.92, 0.026, 6)

	// Interior energy cells & tray inside canister top.
	m.interior.addCylinder(0, rimY-0.05, 0, 0, rimY-0.01, 0, radius*0.80, radius*0.80, 6, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + float64(rng.nextUint64()%3)*0.15
		cx := math.Cos(ang) * 0.16
		cz := math.Sin(ang) * 0.16
		m.accessory.addCylinder(cx, rimY-0.01, cz, cx, rimY+0.09, cz, 0.055, 0.055, 10, true, true)
		m.emissive.addCylinder(cx, rimY+0.02, cz, cx, rimY+0.075, cz, 0.060, 0.060, 10, true, true)
	}

	// Rear hinge for top hexagonal cap.
	m.hardware.addCylinder(-0.10, rimY, -(radius * 0.92), 0.10, rimY, -(radius * 0.92), 0.024, 0.024, 10, true, true)

	// Top hexagonal lid cap + holographic projection emitter.
	marks := m.marks()
	m.bumper.addCylinder(0, rimY, 0, 0, rimY+capH*0.55, 0, radius*1.02, radius*0.88, 6, true, true)
	m.shell.addCylinder(0, rimY+capH*0.55, 0, 0, rimY+capH, 0, radius*0.84, radius*0.64, 6, true, true)
	// Holographic emitter ring & floating projected crystal hologram.
	capTopY := rimY + capH
	m.accessory.addPrismRing(0, capTopY+0.02, 0, 0.22, 0.15, 0.04, 12)
	m.emissive.addCylinder(0, capTopY, 0, 0, capTopY+0.035, 0, 0.13, 0.11, 12, true, true)
	// Projected holographic icon (suspended octahedron + halo ring).
	m.emissive.addOctaCrystal(0, capTopY+0.17, 0, 0.085, 0.11, 0.085)
	m.emissive.addPrismRing(0, capTopY+0.17, 0, 0.16, 0.145, 0.012, 12)

	if openLid {
		m.rotateSince(marks, rimY, -(radius * 0.90), -1.12)
		return [3]float64{radius * 0.65, rimY, -(radius * 0.55)}
	}
	return [3]float64{radius * 0.50, capTopY, -(radius * 0.40)}
}

// mltbBuildOpenCrate builds an opened sci-fi/tactical supply crate revealing
// glowing energy canisters, weapon modules, and cushioned foam tray.
func mltbBuildOpenCrate(m *mltbMaterials, rng *mltbRNG) [3]float64 {
	const (
		w     = 1.24
		d     = 0.78
		baseH = 0.44
		lidH  = 0.18
		footH = 0.05
	)

	// Grounded heavy feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.41), footH*0.5, sz*(d*0.38), 0.18, footH, 0.16, 0.015)
		}
	}

	// Lower tactical crate walls (hollowed upper tray lip).
	bodyY := footH + baseH*0.5
	m.shell.addChamferBox(0, bodyY, 0, w, baseH, d, 0.045)

	// Corner armor guards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.bumper.addChamferBox(sx*(w*0.47), bodyY, sz*(d*0.45), 0.13, baseH*0.92, 0.13, 0.018)
		}
	}

	// Rim collar and rarity LED strip.
	rimY := footH + baseH
	m.bumper.addChamferBox(0, rimY-0.021, 0, w+0.03, 0.046, d+0.03, 0.012)
	m.emissive.addBox(0, footH+baseH*0.66, d*0.5+0.008, w*0.70, 0.024, 0.014)
	m.emissive.addBox(0, footH+baseH*0.66, -(d*0.5 + 0.008), w*0.70, 0.024, 0.014)

	// Side carry handles.
	for _, sx := range []float64{-1, 1} {
		m.hardware.addCylinder(sx*(w*0.5+0.04), bodyY, -0.18, sx*(w*0.5+0.04), bodyY, 0.18, 0.016, 0.016, 8, true, true)
	}

	// Rear hinges + open hydraulic lid support arms.
	for _, hx := range []float64{-0.38, 0.38} {
		m.hardware.addCylinder(hx-0.05, rimY, -(d*0.5 + 0.02), hx+0.05, rimY, -(d*0.5 + 0.02), 0.024, 0.024, 10, true, true)
	}
	// Hydraulic stay rods propping open lid.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w * 0.44)
		m.hardware.addCylinder(px, rimY-0.02, 0.05, px, rimY+0.34, -(d * 0.36), 0.014, 0.014, 8, true, true)
	}

	// Rich cushioned foam tray + glowing energy canisters + tactical weapon module.
	mltbAddInteriorTrayAndLoot(m, w*0.88, d*0.82, rimY-0.03, rng, true)
	mltbAddWeaponTrayContents(m, rimY+0.01, rng)

	// Lid swung open at 74 degrees.
	marks := m.marks()
	m.shell.addChamferBox(0, rimY+lidH*0.5, 0, w, lidH, d, 0.04)
	m.interior.addBox(0, rimY+0.016, 0, w*0.86, 0.026, d*0.78)
	// Lid interior status light bar.
	m.emissive.addBox(0, rimY+0.004, 0, w*0.56, 0.014, 0.04)
	// Exterior lid ribs and front clasps.
	for _, rx := range []float64{-0.36, 0, 0.36} {
		m.bumper.addChamferBox(rx, rimY+lidH+0.012, 0, 0.08, 0.026, d*0.82, 0.008)
	}
	for _, lx := range []float64{-0.34, 0.34} {
		m.hardware.addBox(lx, rimY+0.02, d*0.5+0.022, 0.08, 0.11, 0.04)
	}
	m.rotateSince(marks, rimY, -(d * 0.5), -1.29)

	return [3]float64{w * 0.40, rimY, -(d * 0.38)}
}

// =============================================================================
// Shared Sub-Assemblies (Interior Tray, Loot Items, Signal Beacon)
// =============================================================================

func mltbAddInteriorTrayAndLoot(m *mltbMaterials, trayW, trayD, trayTopY float64, rng *mltbRNG, withCanisters bool) {
	// Cushioned foam tray slab with raised perimeter border.
	m.interior.addBox(0, trayTopY-0.025, 0, trayW, 0.05, trayD)
	borderH := 0.045
	borderT := 0.05
	m.interior.addBox(0, trayTopY+borderH*0.5, trayD*0.5-borderT*0.5, trayW, borderH, borderT)
	m.interior.addBox(0, trayTopY+borderH*0.5, -(trayD*0.5 - borderT*0.5), trayW, borderH, borderT)
	m.interior.addBox(trayW*0.5-borderT*0.5, trayTopY+borderH*0.5, 0, borderT, borderH, trayD-2*borderT)
	m.interior.addBox(-(trayW*0.5 - borderT*0.5), trayTopY+borderH*0.5, 0, borderT, borderH, trayD-2*borderT)

	if !withCanisters {
		return
	}

	// Row of 3 glowing energy canisters nestled in foam cutouts on the rear half.
	canY := trayTopY + 0.045
	canZ := -trayD * 0.22
	spacing := trayW * 0.24
	for i := -1; i <= 1; i++ {
		cx := float64(i) * spacing
		jitter := (rng.float64() - 0.5) * 0.015
		// End caps.
		m.accessory.addCylinder(cx-0.09, canY, canZ+jitter, cx-0.055, canY, canZ+jitter, 0.042, 0.042, 10, true, true)
		m.accessory.addCylinder(cx+0.055, canY, canZ+jitter, cx+0.09, canY, canZ+jitter, 0.042, 0.042, 10, true, true)
		// Glowing energy core cylinder.
		m.emissive.addCylinder(cx-0.055, canY, canZ+jitter, cx+0.055, canY, canZ+jitter, 0.036, 0.036, 10, true, true)
	}

	// Front-left tactical data / ammo pack.
	m.accessory.addChamferBox(-trayW*0.22, trayTopY+0.042, trayD*0.18, trayW*0.30, 0.068, trayD*0.28, 0.012)
	m.emissive.addBox(-trayW*0.22, trayTopY+0.078, trayD*0.18, trayW*0.14, 0.010, 0.022)

	// Front-right rarity power cell.
	m.hardware.addChamferBox(trayW*0.22, trayTopY+0.042, trayD*0.18, trayW*0.28, 0.064, trayD*0.26, 0.012)
	m.emissive.addOctaCrystal(trayW*0.22, trayTopY+0.095, trayD*0.18, 0.042, 0.042, 0.042)
}

func mltbAddWeaponTrayContents(m *mltbMaterials, trayTopY float64, rng *mltbRNG) {
	// Compact tactical rifle / weapon receiver + barrel + optic + spare magazines.
	y := trayTopY + 0.036
	// Receiver body.
	m.hardware.addChamferBox(-0.08, y, 0.02, 0.42, 0.058, 0.11, 0.01)
	// Stock.
	m.accessory.addChamferBox(-0.42, y, 0.02, 0.24, 0.052, 0.085, 0.01)
	// Barrel + handguard + muzzle brake.
	m.accessory.addChamferBox(0.24, y, 0.02, 0.24, 0.046, 0.064, 0.008)
	m.hardware.addCylinder(0.36, y, 0.02, 0.56, y, 0.02, 0.016, 0.015, 10, true, true)
	m.hardware.addCylinder(0.56, y, 0.02, 0.61, y, 0.02, 0.022, 0.020, 8, true, true)
	// Optic sight with rarity-colored lens.
	m.hardware.addCylinder(-0.08, y+0.044, 0.02, 0.08, y+0.044, 0.02, 0.024, 0.024, 10, true, true)
	m.emissive.addCylinder(0.08, y+0.044, 0.02, 0.09, y+0.044, 0.02, 0.018, 0.018, 10, true, true)
	// Two spare magazines seated neatly beside the rifle.
	for i := 0; i < 2; i++ {
		mx := -0.22 + float64(i)*0.22 + (rng.float64()-0.5)*0.01
		m.hardware.addChamferBox(mx, y-0.006, -0.14, 0.14, 0.044, 0.058, 0.006)
		m.emissive.addBox(mx, y+0.018, -0.14, 0.05, 0.008, 0.018)
	}
}

func mltbAddSignalBeacon(m *mltbMaterials, ax, ay, az float64, rng *mltbRNG) {
	// Mounting collar base.
	m.hardware.addCylinder(ax, ay-0.01, az, ax, ay+0.07, az, 0.055, 0.046, 12, true, true)
	// Telescoping signal mast (3 stepped segments).
	mastH := 0.72 + rng.float64()*0.06
	m.accessory.addCylinder(ax, ay+0.07, az, ax, ay+0.07+mastH*0.42, az, 0.024, 0.020, 10, true, true)
	m.accessory.addCylinder(ax, ay+0.07+mastH*0.42, az, ax, ay+0.07+mastH*0.80, az, 0.016, 0.013, 10, true, true)
	m.hardware.addCylinder(ax, ay+0.07+mastH*0.80, az, ax, ay+0.07+mastH, az, 0.010, 0.008, 8, true, true)
	// Mid-mast signal fins.
	finY := ay + 0.07 + mastH*0.66
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		fx := ax + math.Cos(ang)*0.045
		fz := az + math.Sin(ang)*0.045
		m.hardware.addRotBox(fx, finY, fz, 0.07, 0.022, 0.010, 0, -ang, 0)
	}
	// Glowing rarity strobe emitter dome at mast tip.
	tipY := ay + 0.07 + mastH
	m.hardware.addCylinder(ax, tipY-0.02, az, ax, tipY+0.02, az, 0.026, 0.026, 10, true, true)
	m.emissive.addSphere(ax, tipY+0.05, az, 0.036, 0.044, 0.036, 12, 8)
	m.emissive.addPrismRing(ax, tipY+0.05, az, 0.062, 0.050, 0.012, 12)
}

// =============================================================================
// Submesh & Procedural Geometry Primitives
// =============================================================================

type mltbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mltbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mltbNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mltbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mltbSubmesh) addQuadFlat(p0, p1, p2, p3 [3]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx, ny, nz := mltbCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	nx, ny, nz = mltbNormalize3(nx, ny, nz)
	i0 := s.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := s.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
	i3 := s.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mltbSubmesh) addTriFlat(p0, p1, p2 [3]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx, ny, nz := mltbCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	nx, ny, nz = mltbNormalize3(nx, ny, nz)
	i0 := s.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := s.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
	i2 := s.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 0.5, 1)
	s.addTri(i0, i1, i2)
}

func (s *mltbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mltbSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var w [8][3]float64
	for i, p := range local {
		x, y, z := mltbRotateEuler(p[0], p[1], p[2], rx, ry, rz)
		w[i] = [3]float64{cx + x, cy + y, cz + z}
	}
	// Outward-facing CCW quads.
	s.addQuadFlat(w[4], w[5], w[6], w[7]) // +Z
	s.addQuadFlat(w[1], w[0], w[3], w[2]) // -Z
	s.addQuadFlat(w[5], w[1], w[2], w[6]) // +X
	s.addQuadFlat(w[0], w[4], w[7], w[3]) // -X
	s.addQuadFlat(w[7], w[6], w[2], w[3]) // +Y
	s.addQuadFlat(w[0], w[1], w[5], w[4]) // -Y
}

// addChamferBox builds an octagonal-chamfered box with beveled vertical corners and beveled top/bottom rims.
func (s *mltbSubmesh) addChamferBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(math.Min(sx, sy), sz) * 0.35
	if bevel > maxB {
		bevel = maxB
	}
	if bevel <= 1e-5 {
		s.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// 4 vertical rings: bottom inner, bottom outer, top outer, top inner.
	type ringSpec struct {
		y  float64
		ix float64 // inset from hx
		iz float64 // inset from hz
		c  float64 // corner chamfer
	}
	rings := [4]ringSpec{
		{y: cy - hy, ix: bevel, iz: bevel, c: bevel * 0.7},
		{y: cy - hy + bevel, ix: 0, iz: 0, c: bevel},
		{y: cy + hy - bevel, ix: 0, iz: 0, c: bevel},
		{y: cy + hy, ix: bevel, iz: bevel, c: bevel * 0.7},
	}
	var pts [4][8][3]float64
	for r, sp := range rings {
		ox := hx - sp.ix
		oz := hz - sp.iz
		c := sp.c
		// 8 points CCW in XZ when viewed from +Y.
		pts[r] = [8][3]float64{
			{cx + ox - c, sp.y, cz + oz},
			{cx + ox, sp.y, cz + oz - c},
			{cx + ox, sp.y, cz - oz + c},
			{cx + ox - c, sp.y, cz - oz},
			{cx - ox + c, sp.y, cz - oz},
			{cx - ox, sp.y, cz - oz + c},
			{cx - ox, sp.y, cz + oz - c},
			{cx - ox + c, sp.y, cz + oz},
		}
	}
	// Side strips between consecutive rings.
	for r := 0; r < 3; r++ {
		for i := 0; i < 8; i++ {
			ni := (i + 1) % 8
			s.addQuadFlat(pts[r][i], pts[r][ni], pts[r+1][ni], pts[r+1][i])
		}
	}
	// Top cap (+Y).
	topC := [3]float64{cx, cy + hy, cz}
	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		s.addTriFlat(topC, pts[3][i], pts[3][ni])
	}
	// Bottom cap (-Y).
	botC := [3]float64{cx, cy - hy, cz}
	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		s.addTriFlat(botC, pts[0][ni], pts[0][i])
	}
}

func (s *mltbSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal basis (u, v) perpendicular to axis a.
	var refX, refY, refZ float64
	if math.Abs(ay) < 0.9 {
		refY = 1
	} else {
		refX = 1
	}
	ux, uy, uz := mltbCross3(ax, ay, az, refX, refY, refZ)
	ux, uy, uz = mltbNormalize3(ux, uy, uz)
	vx, vy, vz := mltbCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mltbNormalize3(vx, vy, vz)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	radDir := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		radDir[i] = [3]float64{rx, ry, rz}
		ring0[i] = [3]float64{x0 + rx*r0, y0 + ry*r0, z0 + rz*r0}
		ring1[i] = [3]float64{x1 + rx*r1, y1 + ry*r1, z1 + rz*r1}
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0x, n0y, n0z := mltbNormalize3(radDir[i][0]+ax*slope, radDir[i][1]+ay*slope, radDir[i][2]+az*slope)
		n1x, n1y, n1z := mltbNormalize3(radDir[ni][0]+ax*slope, radDir[ni][1]+ay*slope, radDir[ni][2]+az*slope)
		v0 := s.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], n0x, n0y, n0z, u0, 0)
		v1 := s.addVertex(ring0[ni][0], ring0[ni][1], ring0[ni][2], n1x, n1y, n1z, u1, 0)
		v2 := s.addVertex(ring1[ni][0], ring1[ni][1], ring1[ni][2], n1x, n1y, n1z, u1, 1)
		v3 := s.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], n0x, n0y, n0z, u0, 1)
		s.addTri(v0, v1, v2)
		s.addTri(v0, v2, v3)
	}

	if cap0 && r0 > 1e-7 {
		cIdx := s.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			capVerts[i] = s.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], -ax, -ay, -az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(cIdx, capVerts[ni], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := s.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			capVerts[i] = s.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], ax, ay, az, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			s.addTri(cIdx, capVerts[i], capVerts[ni])
		}
	}
}

func (s *mltbSubmesh) addPrismRing(cx, cy, cz, rOuter, rInner, h float64, segs int) {
	if segs < 3 || rOuter <= rInner {
		return
	}
	hy := h * 0.5
	outBot := make([][3]float64, segs)
	outTop := make([][3]float64, segs)
	inBot := make([][3]float64, segs)
	inTop := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		outBot[i] = [3]float64{cx + ca*rOuter, cy - hy, cz + sa*rOuter}
		outTop[i] = [3]float64{cx + ca*rOuter, cy + hy, cz + sa*rOuter}
		inBot[i] = [3]float64{cx + ca*rInner, cy - hy, cz + sa*rInner}
		inTop[i] = [3]float64{cx + ca*rInner, cy + hy, cz + sa*rInner}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		// Outer wall.
		s.addQuadFlat(outBot[i], outTop[i], outTop[ni], outBot[ni])
		// Inner wall.
		s.addQuadFlat(inBot[ni], inBot[i], inTop[i], inTop[ni])
		// Top ring.
		s.addQuadFlat(outTop[i], inTop[i], inTop[ni], outTop[ni])
		// Bottom ring.
		s.addQuadFlat(inBot[i], inBot[ni], outBot[ni], outBot[i])
	}
}

func (s *mltbSubmesh) addOctaCrystal(cx, cy, cz, rx, ry, rz float64) {
	top := [3]float64{cx, cy + ry, cz}
	bot := [3]float64{cx, cy - ry, cz}
	eq := [4][3]float64{
		{cx + rx, cy, cz},
		{cx, cy, cz - rz},
		{cx - rx, cy, cz},
		{cx, cy, cz + rz},
	}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		s.addTriFlat(top, eq[i], eq[ni])
		s.addTriFlat(bot, eq[ni], eq[i])
	}
}

func (s *mltbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	grid := make([][]uint32, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		vFrac := float64(iv) / float64(vSegs)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iv] = make([]uint32, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			uFrac := float64(iu) / float64(uSegs)
			theta := uFrac * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			px := cx + nx*rx
			py := cy + ny*ry
			pz := cz + nz*rz
			grid[iv][iu] = s.addVertex(px, py, pz, nx/rx, ny/ry, nz/rz, uFrac, vFrac)
		}
	}
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := grid[iv][iu]
			b := grid[iv+1][iu]
			c := grid[iv+1][iu+1]
			d := grid[iv][iu+1]
			if iv > 0 {
				s.addTri(a, d, b)
			}
			if iv < vSegs-1 {
				s.addTri(b, d, c)
			}
		}
	}
}

func (s *mltbSubmesh) rotateXFrom(start int, pivotY, pivotZ, angle float64) {
	c, sn := math.Cos(angle), math.Sin(angle)
	for i := start; i < len(s.positions); i++ {
		p := s.positions[i]
		dy := float64(p.Y) - pivotY
		dz := float64(p.Z) - pivotZ
		ny := pivotY + dy*c - dz*sn
		nz := pivotZ + dy*sn + dz*c
		s.positions[i] = math3d.Vec3{X: p.X, Y: float32(ny), Z: float32(nz)}

		n := s.normals[i]
		nny := float64(n.Y)*c - float64(n.Z)*sn
		nnz := float64(n.Y)*sn + float64(n.Z)*c
		ux, uy, uz := mltbNormalize3(float64(n.X), nny, nnz)
		s.normals[i] = math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)}
	}
}

func mltbScaleAndGround(subs []*mltbSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			p.X = float32(float64(p.X) * scale)
			p.Y = float32(float64(p.Y) * scale)
			p.Z = float32(float64(p.Z) * scale)
			s.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y = float32(float64(s.positions[i].Y) - minY)
		}
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Helpers
// =============================================================================

func mltbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mltbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mltbRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mltbSRGBToLinear(c float64) float64 {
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

func mltbHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mltbSRGBToLinear(float64(r) / 255.0),
		mltbSRGBToLinear(float64(g) / 255.0),
		mltbSRGBToLinear(float64(b) / 255.0),
	}
}

func mltbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mltbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mltbCleanZero(v[0]), mltbCleanZero(v[1]), mltbCleanZero(v[2])}
}

type mltbRNG struct {
	state uint64
}

func mltbNewRNG(seed int64) *mltbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mltbRNG{state: s}
}

func (r *mltbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mltbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mltbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlootbox-*.tmp")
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
