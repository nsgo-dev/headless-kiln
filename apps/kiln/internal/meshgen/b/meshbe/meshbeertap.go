package meshbe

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

const (
	mbtpDefaultPreset = "tbar"
	mbtpDefaultScale  = 1.0
	mbtpDefaultTaps   = 4
	mbtpDefaultPints  = 2
	mbtpDefaultLit    = true
	mbtpDefaultSeed   = int64(1)

	mbtpMinTaps  = 2
	mbtpMaxTaps  = 6
	mbtpMinPints = 0
	mbtpMaxPints = 4
)

var MeshbeertapCommand = &clikit.Command{
	Name:    "meshbeertap",
	Summary: "Generate procedural pub draft-beer tap tower, kegerator, cask pump, tavern keg, and cyberpunk bar dispenser GLBs (tbar, bridge, kegerator, cask, tavern, cyber)",
	Define:  mbtpDefine,
}

type mbtpOptions struct {
	Preset string
	Scale  float64
	Taps   int
	Pints  int
	Lit    bool
	Finish string
	Seed   int64
}

type mbtpReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Taps        int        `json:"taps"`
	Pints       int        `json:"pints"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbtpResult struct {
	clikit.Result
	mbtpReport
}

func mbtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		taps    int
		pints   int
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbtpDefaultPreset, "beer tap `style`: tbar, bridge, kegerator, cask, tavern, or cyber")
	fs.Float64Var(&scale, "scale", mbtpDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&taps, "taps", mbtpDefaultTaps, "number of draft `faucets` (2..6)")
	fs.IntVar(&pints, "pints", mbtpDefaultPints, "number of foaming pint glasses or wooden tankards on drip tray (0..4)")
	fs.BoolVar(&lit, "lit", mbtpDefaultLit, "include backlit glowing tap medallions and neon accents")
	fs.StringVar(&finish, "finish", "", "metallic `finish`: brass, chrome, copper, black, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbtpDefaultSeed, "deterministic PRNG `seed` for handle profiles, foam variation, and pint placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beertap takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beertap needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mbtpValidPreset(preset) {
			return clikit.Usagef("-style must be tbar, bridge, kegerator, cask, tavern, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if taps < mbtpMinTaps || taps > mbtpMaxTaps {
			return clikit.Usagef("-taps must be in [%d, %d], got %d", mbtpMinTaps, mbtpMaxTaps, taps)
		}
		if pints < mbtpMinPints || pints > mbtpMaxPints {
			return clikit.Usagef("-pints must be in [%d, %d], got %d", mbtpMinPints, mbtpMaxPints, pints)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mbtpValidFinish(finish) {
			return clikit.Usagef("-finish must be brass, chrome, copper, black, or cyber, got %q", finish)
		}

		opts := mbtpOptions{
			Preset: preset,
			Scale:  scale,
			Taps:   taps,
			Pints:  pints,
			Lit:    lit,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mbtpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbtpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbeertap"},
			mbtpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, taps=%d, pints=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Taps, rep.Pints, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbtpValidPreset(p string) bool {
	switch p {
	case "tbar", "bridge", "kegerator", "cask", "tavern", "cyber":
		return true
	default:
		return false
	}
}

func mbtpValidFinish(f string) bool {
	switch f {
	case "brass", "chrome", "copper", "black", "cyber":
		return true
	default:
		return false
	}
}

func mbtpDefaultFinishForPreset(preset string) string {
	switch preset {
	case "tbar", "cask", "tavern":
		return "brass"
	case "bridge":
		return "chrome"
	case "kegerator":
		return "black"
	case "cyber":
		return "cyber"
	default:
		return "brass"
	}
}

type mbtpNormalizedOpts struct {
	preset string
	finish string
	scale  float64
	taps   int
	pints  int
	lit    bool
	seed   int64
}

func mbtpNormalizeOptions(opts mbtpOptions) (mbtpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbtpDefaultPreset
	}
	if !mbtpValidPreset(preset) {
		return mbtpNormalizedOpts{}, fmt.Errorf("gen mesh beertap: invalid style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return mbtpNormalizedOpts{}, fmt.Errorf("gen mesh beertap: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Taps < mbtpMinTaps || opts.Taps > mbtpMaxTaps {
		return mbtpNormalizedOpts{}, fmt.Errorf("gen mesh beertap: taps must be in [%d, %d], got %d", mbtpMinTaps, mbtpMaxTaps, opts.Taps)
	}
	if opts.Pints < mbtpMinPints || opts.Pints > mbtpMaxPints {
		return mbtpNormalizedOpts{}, fmt.Errorf("gen mesh beertap: pints must be in [%d, %d], got %d", mbtpMinPints, mbtpMaxPints, opts.Pints)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mbtpDefaultFinishForPreset(preset)
	}
	if !mbtpValidFinish(finish) {
		return mbtpNormalizedOpts{}, fmt.Errorf("gen mesh beertap: invalid finish %q", opts.Finish)
	}
	return mbtpNormalizedOpts{
		preset: preset,
		finish: finish,
		scale:  opts.Scale,
		taps:   opts.Taps,
		pints:  opts.Pints,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

// mbtpBuilders holds separate submeshes per material slot.
type mbtpBuilders struct {
	metal   mbtpSubmesh
	tray    mbtpSubmesh
	wood    mbtpSubmesh
	accent  mbtpSubmesh
	dark    mbtpSubmesh
	glass   mbtpSubmesh
	ale     mbtpSubmesh
	foam    mbtpSubmesh
	emissiv mbtpSubmesh
}

func (b *mbtpBuilders) allSubmeshes() []*mbtpSubmesh {
	return []*mbtpSubmesh{
		&b.metal, &b.tray, &b.wood, &b.accent, &b.dark,
		&b.glass, &b.ale, &b.foam, &b.emissiv,
	}
}

func mbtpBuild(opts mbtpOptions) (*scenemodel.Built, mbtpReport, error) {
	cfg, err := mbtpNormalizeOptions(opts)
	if err != nil {
		return nil, mbtpReport{}, err
	}

	bs := &mbtpBuilders{}
	rng := mbtpNewRNG(cfg.seed)

	switch cfg.preset {
	case "tbar":
		mbtpBuildTBar(cfg, rng, bs)
	case "bridge":
		mbtpBuildBridge(cfg, rng, bs)
	case "kegerator":
		mbtpBuildKegerator(cfg, rng, bs)
	case "cask":
		mbtpBuildCask(cfg, rng, bs)
	case "tavern":
		mbtpBuildTavern(cfg, rng, bs)
	case "cyber":
		mbtpBuildCyber(cfg, rng, bs)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range bs.allSubmeshes() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		sc := float32(cfg.scale)
		dy := float32(minY)
		for _, sub := range bs.allSubmeshes() {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: p.X * sc,
					Y: (p.Y - dy) * sc,
					Z: p.Z * sc,
				}
			}
		}
	}

	slots := mbtpMaterialSlots(cfg, bs)
	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	nodeName := "beertap_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbtpReport{}, fmt.Errorf("gen mesh beertap: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mbtpReport{
		Preset:      cfg.preset,
		Finish:      cfg.finish,
		Scale:       cfg.scale,
		Taps:        cfg.taps,
		Pints:       cfg.pints,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mbtpCleanVec3(bMin),
		BoundsMax:   mbtpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbtpWriteGLB(outPath string, opts mbtpOptions) (mbtpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbtpReport{}, errors.New("gen mesh beertap: output path is required")
	}
	built, rep, err := mbtpBuild(opts)
	if err != nil {
		return mbtpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbtpReport{}, fmt.Errorf("gen mesh beertap: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbtpReport{}, fmt.Errorf("gen mesh beertap: mkdir: %w", err)
	}
	if err := mbtpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbtpReport{}, fmt.Errorf("gen mesh beertap: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mbtpSlot struct {
	sub *mbtpSubmesh
	mat scenemodel.Material
}

func mbtpMaterialSlots(cfg mbtpNormalizedOpts, bs *mbtpBuilders) []mbtpSlot {
	// Finish-driven primary metal material.
	metalColor := math3d.Vec4{X: 0.80, Y: 0.60, Z: 0.22, W: 1.0} // polished brass
	metalRough := float32(0.20)
	metalMetallic := float32(0.92)
	switch cfg.finish {
	case "chrome":
		metalColor = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0}
		metalRough = 0.14
		metalMetallic = 0.96
	case "copper":
		metalColor = math3d.Vec4{X: 0.82, Y: 0.42, Z: 0.26, W: 1.0}
		metalRough = 0.22
		metalMetallic = 0.92
	case "black":
		metalColor = math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.095, W: 1.0}
		metalRough = 0.40
		metalMetallic = 0.72
	case "cyber":
		metalColor = math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.17, W: 1.0}
		metalRough = 0.28
		metalMetallic = 0.88
	}

	// Drip tray brushed stainless steel (or gunmetal in cyber).
	trayColor := math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0}
	trayRough := float32(0.28)
	trayMetallic := float32(0.90)
	if cfg.preset == "cyber" {
		trayColor = math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.24, W: 1.0}
		trayRough = 0.30
		trayMetallic = 0.85
	} else if cfg.preset == "tavern" {
		trayColor = math3d.Vec4{X: 0.24, Y: 0.15, Z: 0.09, W: 1.0}
		trayRough = 0.66
		trayMetallic = 0.05
	}

	// Turned wood / oak staves / mahogany housing.
	woodColor := math3d.Vec4{X: 0.22, Y: 0.11, Z: 0.055, W: 1.0}
	woodRough := float32(0.42)
	woodClearcoat := float32(0.35)
	if cfg.preset == "tavern" {
		woodColor = math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.08, W: 1.0}
		woodRough = 0.62
		woodClearcoat = 0.08
	} else if cfg.preset == "cyber" {
		woodColor = math3d.Vec4{X: 0.06, Y: 0.07, Z: 0.10, W: 1.0}
		woodRough = 0.36
		woodClearcoat = 0.45
	}

	// Tap handle colored acrylic / ceramic sleeve accent.
	accentColor := math3d.Vec4{X: 0.58, Y: 0.09, Z: 0.08, W: 1.0} // deep pub crimson
	accentRough := float32(0.22)
	accentClearcoat := float32(0.55)
	switch cfg.preset {
	case "bridge":
		accentColor = math3d.Vec4{X: 0.07, Y: 0.34, Z: 0.22, W: 1.0} // craft emerald
	case "kegerator":
		accentColor = math3d.Vec4{X: 0.09, Y: 0.24, Z: 0.54, W: 1.0} // cobalt resin
	case "cask":
		accentColor = math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.78, W: 1.0} // British pub cream ceramic
		accentRough = 0.16
		accentClearcoat = 0.70
	case "tavern":
		accentColor = math3d.Vec4{X: 0.42, Y: 0.24, Z: 0.10, W: 1.0} // carved oak bung/trim
		accentRough = 0.54
		accentClearcoat = 0.10
	case "cyber":
		accentColor = math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.52, W: 1.0} // synth magenta acrylic
		accentRough = 0.16
		accentClearcoat = 0.75
	}

	// Dark rubber / cabinet / wrought iron.
	darkColor := math3d.Vec4{X: 0.055, Y: 0.058, Z: 0.065, W: 1.0}
	darkRough := float32(0.54)
	darkMetallic := float32(0.32)
	if cfg.preset == "tavern" {
		darkColor = math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0}
		darkRough = 0.48
		darkMetallic = 0.78
	}

	// Clear pint glass / cyber fluid tube shell.
	glassColor := math3d.Vec4{X: 0.88, Y: 0.94, Z: 0.96, W: 0.28}
	if cfg.preset == "cyber" {
		glassColor = math3d.Vec4{X: 0.70, Y: 0.94, Z: 1.0, W: 0.32}
	}

	// Golden amber ale (or glowing synth-amber/cyan drink in cyber).
	aleColor := math3d.Vec4{X: 0.68, Y: 0.30, Z: 0.03, W: 0.92}
	aleEmissive := math3d.Vec3{}
	if cfg.preset == "cyber" {
		aleColor = math3d.Vec4{X: 0.08, Y: 0.82, Z: 0.95, W: 0.90}
		if cfg.lit {
			aleEmissive = math3d.Vec3{X: 0.12, Y: 1.15, Z: 1.45}
		}
	}

	// Creamy white beer foam head.
	foamColor := math3d.Vec4{X: 0.92, Y: 0.88, Z: 0.78, W: 1.0}
	if cfg.preset == "cyber" {
		foamColor = math3d.Vec4{X: 0.82, Y: 0.96, Z: 1.0, W: 1.0}
	}

	// Backlit medallions & neon strips.
	emBase := math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.12, W: 1.0}
	emGlow := math3d.Vec3{}
	emRough := float32(0.24)
	if cfg.lit {
		switch cfg.preset {
		case "cyber":
			emBase = math3d.Vec4{X: 0.10, Y: 0.92, Z: 1.0, W: 1.0}
			emGlow = math3d.Vec3{X: 0.20, Y: 1.85, Z: 2.20}
		case "bridge":
			emBase = math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.35, W: 1.0}
			emGlow = math3d.Vec3{X: 1.75, Y: 1.25, Z: 0.45}
		default:
			emBase = math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.46, W: 1.0}
			emGlow = math3d.Vec3{X: 1.65, Y: 1.22, Z: 0.55}
		}
		emRough = 0.14
	}

	return []mbtpSlot{
		{
			sub: &bs.metal,
			mat: scenemodel.Material{
				Name:      "beertap_metal",
				BaseColor: metalColor,
				Roughness: metalRough,
				Metallic:  metalMetallic,
			},
		},
		{
			sub: &bs.tray,
			mat: scenemodel.Material{
				Name:      "beertap_tray",
				BaseColor: trayColor,
				Roughness: trayRough,
				Metallic:  trayMetallic,
			},
		},
		{
			sub: &bs.wood,
			mat: scenemodel.Material{
				Name:               "beertap_wood",
				BaseColor:          woodColor,
				Roughness:          woodRough,
				Metallic:           0.04,
				Clearcoat:          woodClearcoat,
				ClearcoatRoughness: 0.24,
			},
		},
		{
			sub: &bs.accent,
			mat: scenemodel.Material{
				Name:               "beertap_handle_accent",
				BaseColor:          accentColor,
				Roughness:          accentRough,
				Metallic:           0.06,
				Clearcoat:          accentClearcoat,
				ClearcoatRoughness: 0.16,
			},
		},
		{
			sub: &bs.dark,
			mat: scenemodel.Material{
				Name:      "beertap_dark",
				BaseColor: darkColor,
				Roughness: darkRough,
				Metallic:  darkMetallic,
			},
		},
		{
			sub: &bs.glass,
			mat: scenemodel.Material{
				Name:               "beertap_glass",
				BaseColor:          glassColor,
				Roughness:          0.08,
				Metallic:           0.05,
				Clearcoat:          0.90,
				ClearcoatRoughness: 0.06,
				Transmission:       0.72,
				IOR:                1.52,
				AlphaMode:          render3d.AlphaBlend,
				DoubleSided:        true,
			},
		},
		{
			sub: &bs.ale,
			mat: scenemodel.Material{
				Name:               "beertap_ale",
				BaseColor:          aleColor,
				Roughness:          0.14,
				Metallic:           0.02,
				Clearcoat:          0.50,
				ClearcoatRoughness: 0.12,
				Emissive:           aleEmissive,
			},
		},
		{
			sub: &bs.foam,
			mat: scenemodel.Material{
				Name:      "beertap_foam",
				BaseColor: foamColor,
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: &bs.emissiv,
			mat: scenemodel.Material{
				Name:      "beertap_emissive",
				BaseColor: emBase,
				Roughness: emRough,
				Metallic:  0.05,
				Emissive:  emGlow,
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Preset 1: tbar — Classic Irish/craft-pub T-bar draft tower
// -----------------------------------------------------------------------------

func mbtpBuildTBar(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	tapSpacing := 0.088
	barLen := float64(cfg.taps-1)*tapSpacing + 0.14
	if barLen < 0.28 {
		barLen = 0.28
	}
	colZ := -0.095
	barY := 0.365

	// Rubber gasket ring under mounting flange.
	mbtpAddCylinder(&bs.dark, mbtpV3(0, 0, colZ), mbtpV3(0, 0.006, colZ), 0.078, 0.078, 24, true, true)

	// Turned flanged mounting base & central riser column.
	baseProfile := [][2]float64{
		{0.006, 0.075},
		{0.018, 0.073},
		{0.024, 0.062},
		{0.036, 0.055},
		{0.048, 0.044},
		{0.065, 0.040},
		{0.180, 0.038},
		{0.190, 0.044},
		{0.200, 0.038},
		{0.315, 0.038},
		{0.330, 0.046},
		{0.345, 0.042},
	}
	mbtpAddLatheY(&bs.metal, 0, colZ, baseProfile, 24, true, true)

	// 4 mounting bolts around the base flange.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		bx := math.Cos(ang) * 0.062
		bz := colZ + math.Sin(ang)*0.062
		mbtpAddCylinder(&bs.dark, mbtpV3(bx, 0.016, bz), mbtpV3(bx, 0.024, bz), 0.006, 0.006, 6, false, true)
	}

	// Horizontal T-bar manifold cylinder.
	halfBar := barLen * 0.5
	mbtpAddCylinder(&bs.metal, mbtpV3(-halfBar, barY, colZ), mbtpV3(halfBar, barY, colZ), 0.042, 0.042, 24, true, true)

	// Decorative turned end caps on left and right of T-bar.
	for _, sign := range []float64{-1, 1} {
		endX := sign * halfBar
		mbtpAddCylinder(&bs.metal, mbtpV3(endX, barY, colZ), mbtpV3(endX+sign*0.016, barY, colZ), 0.047, 0.044, 24, true, true)
		mbtpAddCylinder(&bs.metal, mbtpV3(endX+sign*0.016, barY, colZ), mbtpV3(endX+sign*0.030, barY, colZ), 0.038, 0.022, 20, false, true)
		mbtpAddCylinder(&bs.dark, mbtpV3(endX+sign*0.030, barY, colZ), mbtpV3(endX+sign*0.036, barY, colZ), 0.016, 0.010, 16, false, true)
	}

	// Recessed perforated stainless drip tray in front of the tower.
	trayW := barLen + 0.08
	trayD := 0.185
	trayH := 0.026
	trayZ := 0.065
	mbtpAddDripTray(bs, 0, 0, trayZ, trayW, trayH, trayD, 10)

	// Draft faucets + distinct turned tap handles + backlit medallions.
	for i := 0; i < cfg.taps; i++ {
		tx := mbtpTapX(i, cfg.taps, tapSpacing)
		mbtpAddFaucetAssembly(bs, rng, tx, barY, colZ+0.038, i, cfg.lit, false)
	}

	// Foaming pint glasses resting on the drip tray grate.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, trayH, trayZ+0.005, trayW-0.08, false)
}

// -----------------------------------------------------------------------------
// Preset 2: bridge — Grand twin-pillar arch-bridge craft-brewery bar font
// -----------------------------------------------------------------------------

func mbtpBuildBridge(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	tapSpacing := 0.092
	span := float64(cfg.taps-1)*tapSpacing + 0.22
	if span < 0.42 {
		span = 0.42
	}
	halfSpan := span * 0.5
	colZ := -0.090
	archBaseY := 0.310
	archRise := 0.095

	// Twin flared cylindrical pillars.
	pillarProfile := [][2]float64{
		{0.005, 0.066},
		{0.018, 0.064},
		{0.028, 0.052},
		{0.044, 0.042},
		{0.060, 0.036},
		{0.270, 0.034},
		{0.285, 0.042},
		{0.310, 0.038},
	}
	for _, sign := range []float64{-1, 1} {
		px := sign * halfSpan
		mbtpAddCylinder(&bs.dark, mbtpV3(px, 0, colZ), mbtpV3(px, 0.005, colZ), 0.068, 0.068, 22, true, true)
		mbtpAddLatheY(&bs.metal, px, colZ, pillarProfile, 22, true, true)
	}

	// Sweeping arch-bridge manifold tube connecting the two pillars.
	archSteps := 20
	archPts := make([]mbtpVec3, archSteps+1)
	for s := 0; s <= archSteps; s++ {
		t := float64(s) / float64(archSteps)
		x := -halfSpan + t*span
		u := 2*t - 1 // -1..1
		y := archBaseY + archRise*(1.0-u*u)
		archPts[s] = mbtpV3(x, y, colZ)
	}
	mbtpAddTube(&bs.metal, archPts, 0.036, 18, true)

	// Central crown collar & glowing brewery crest strip at top of arch.
	crownY := archBaseY + archRise
	mbtpAddCylinder(&bs.metal, mbtpV3(-0.042, crownY, colZ), mbtpV3(0.042, crownY, colZ), 0.043, 0.043, 20, true, true)
	mbtpAddBox(&bs.dark, mbtpV3(0, crownY+0.044, colZ+0.012), mbtpV3(0.11, 0.028, 0.024))
	mbtpAddBox(&bs.emissiv, mbtpV3(0, crownY+0.044, colZ+0.025), mbtpV3(0.096, 0.018, 0.005))

	// Wide perforated stainless drip tray spanning between pillars.
	trayW := span + 0.10
	trayD := 0.200
	trayH := 0.026
	trayZ := 0.068
	mbtpAddDripTray(bs, 0, 0, trayZ, trayW, trayH, trayD, 14)

	// Draft faucets mounted along the arch curve.
	for i := 0; i < cfg.taps; i++ {
		tx := mbtpTapX(i, cfg.taps, tapSpacing)
		u := tx / halfSpan
		ty := archBaseY + archRise*(1.0-u*u)
		mbtpAddFaucetAssembly(bs, rng, tx, ty, colZ+0.034, i, cfg.lit, false)
	}

	// Foaming pint glasses on the wide drip grate.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, trayH, trayZ+0.006, trayW-0.10, false)
}

// -----------------------------------------------------------------------------
// Preset 3: kegerator — Freestanding under-counter bar kegerator fridge
// -----------------------------------------------------------------------------

func mbtpBuildKegerator(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	cabW := 0.62
	cabD := 0.60
	cabH := 0.86
	footH := 0.030
	topY := footH + cabH

	// 4 rubber leveling feet grounded at y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (cabW*0.5 - 0.055)
			fz := sz * (cabD*0.5 - 0.055)
			mbtpAddCylinder(&bs.dark, mbtpV3(fx, 0, fz), mbtpV3(fx, footH, fz), 0.024, 0.020, 14, true, true)
		}
	}

	// Main matte-black cabinet body.
	mbtpAddBox(&bs.dark, mbtpV3(0, footH+cabH*0.5, -0.015), mbtpV3(cabW, cabH, cabD-0.03))

	// Stainless steel front door panel with recessed perimeter gasket.
	doorZ := cabD*0.5 - 0.012
	mbtpAddBox(&bs.tray, mbtpV3(0, footH+cabH*0.5+0.04, doorZ), mbtpV3(cabW-0.018, cabH-0.11, 0.032))

	// Lower front ventilation louver grille.
	mbtpAddBox(&bs.dark, mbtpV3(0, footH+0.052, doorZ+0.002), mbtpV3(cabW-0.024, 0.088, 0.024))
	for s := 0; s < 5; s++ {
		ly := footH + 0.024 + float64(s)*0.014
		mbtpAddBox(&bs.metal, mbtpV3(0, ly, doorZ+0.015), mbtpV3(cabW-0.070, 0.005, 0.006))
	}

	// Vertical tubular stainless door handle on right side of door.
	hx := cabW*0.5 - 0.068
	mbtpAddCylinder(&bs.tray, mbtpV3(hx, footH+0.36, doorZ+0.048), mbtpV3(hx, footH+0.78, doorZ+0.048), 0.011, 0.011, 14, true, true)
	mbtpAddCylinder(&bs.tray, mbtpV3(hx, footH+0.40, doorZ+0.014), mbtpV3(hx, footH+0.40, doorZ+0.048), 0.008, 0.008, 10, true, true)
	mbtpAddCylinder(&bs.tray, mbtpV3(hx, footH+0.74, doorZ+0.014), mbtpV3(hx, footH+0.74, doorZ+0.048), 0.008, 0.008, 10, true, true)

	// Brushed stainless top work surface.
	mbtpAddBox(&bs.tray, mbtpV3(0, topY+0.012, 0), mbtpV3(cabW+0.012, 0.024, cabD+0.012))
	counterY := topY + 0.024

	// Chrome 3-sided wrap-around guard rail on top surface.
	railY := counterY + 0.052
	rx := cabW*0.5 - 0.028
	rzBack := -cabD*0.5 + 0.028
	rzFront := cabD*0.5 - 0.14
	railPosts := [][2]float64{
		{-rx, rzFront}, {-rx, rzBack}, {0, rzBack}, {rx, rzBack}, {rx, rzFront},
	}
	for _, p := range railPosts {
		mbtpAddCylinder(&bs.metal, mbtpV3(p[0], counterY, p[1]), mbtpV3(p[0], railY+0.008, p[1]), 0.007, 0.007, 10, true, true)
	}
	mbtpAddCylinder(&bs.metal, mbtpV3(-rx, railY, rzFront), mbtpV3(-rx, railY, rzBack), 0.006, 0.006, 10, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(-rx, railY, rzBack), mbtpV3(rx, railY, rzBack), 0.006, 0.006, 10, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(rx, railY, rzBack), mbtpV3(rx, railY, rzFront), 0.006, 0.006, 10, true, true)

	// Top-mounted draft tower column (widens into a mini T-head if taps > 2).
	colZ := -0.055
	colH := 0.34
	mbtpAddCylinder(&bs.dark, mbtpV3(0, counterY, colZ), mbtpV3(0, counterY+0.006, colZ), 0.068, 0.068, 20, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(0, counterY+0.006, colZ), mbtpV3(0, counterY+colH, colZ), 0.044, 0.042, 22, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(0, counterY+colH, colZ), mbtpV3(0, counterY+colH+0.016, colZ), 0.046, 0.036, 22, false, true)

	tapSpacing := 0.078
	faucetY := counterY + colH - 0.045
	if cfg.taps > 2 {
		barW := float64(cfg.taps-1)*tapSpacing + 0.10
		mbtpAddCylinder(&bs.metal, mbtpV3(-barW*0.5, faucetY, colZ), mbtpV3(barW*0.5, faucetY, colZ), 0.034, 0.034, 18, true, true)
	}
	for i := 0; i < cfg.taps; i++ {
		tx := mbtpTapX(i, cfg.taps, tapSpacing)
		mbtpAddFaucetAssembly(bs, rng, tx, faucetY, colZ+0.038, i, cfg.lit, false)
	}

	// Recessed drip tray on kegerator top.
	trayW := math.Max(0.32, float64(cfg.taps-1)*tapSpacing+0.14)
	if trayW > cabW-0.12 {
		trayW = cabW - 0.12
	}
	trayH := 0.020
	trayZ := 0.105
	mbtpAddDripTray(bs, 0, counterY, trayZ, trayW, trayH, 0.165, 10)

	// Side-mounted CO2 cylinder + dual-gauge regulator + gas hose.
	co2X := -cabW*0.5 - 0.088
	co2Z := -0.06
	mbtpAddCylinder(&bs.dark, mbtpV3(co2X, 0, co2Z), mbtpV3(co2X, 0.015, co2Z), 0.068, 0.068, 20, true, true)
	co2Profile := [][2]float64{
		{0.015, 0.066},
		{0.440, 0.066},
		{0.495, 0.056},
		{0.535, 0.028},
		{0.565, 0.016},
	}
	mbtpAddLatheY(&bs.tray, co2X, co2Z, co2Profile, 20, true, true)
	// Mounting bracket strap holding CO2 tank to cabinet side.
	mbtpAddBox(&bs.dark, mbtpV3(-cabW*0.5-0.022, 0.30, co2Z), mbtpV3(0.05, 0.026, 0.12))
	// Brass neck valve and handwheel.
	mbtpAddCylinder(&bs.metal, mbtpV3(co2X, 0.565, co2Z), mbtpV3(co2X, 0.625, co2Z), 0.014, 0.014, 12, true, true)
	mbtpAddCylinder(&bs.dark, mbtpV3(co2X, 0.625, co2Z), mbtpV3(co2X, 0.640, co2Z), 0.032, 0.032, 16, true, true)
	// Dual-gauge regulator body and two dial faces.
	regX := co2X + 0.040
	regY := 0.595
	mbtpAddCylinder(&bs.metal, mbtpV3(co2X, regY, co2Z), mbtpV3(regX+0.020, regY, co2Z), 0.012, 0.012, 12, true, true)
	for _, gOff := range [][2]float64{{0.005, 0.045}, {0.042, 0.018}} {
		gx := regX + gOff[0]
		gy := regY + gOff[1]
		mbtpAddCylinder(&bs.metal, mbtpV3(gx, gy, co2Z-0.010), mbtpV3(gx, gy, co2Z+0.012), 0.024, 0.024, 16, true, true)
		mbtpAddCylinder(&bs.foam, mbtpV3(gx, gy, co2Z+0.012), mbtpV3(gx, gy, co2Z+0.015), 0.019, 0.019, 16, false, true)
	}
	// Curved CO2 gas line entering cabinet side.
	hosePts := []mbtpVec3{
		mbtpV3(regX+0.012, regY-0.015, co2Z),
		mbtpV3(regX+0.010, regY-0.095, co2Z-0.04),
		mbtpV3(-cabW*0.5-0.02, regY-0.125, co2Z-0.07),
		mbtpV3(-cabW*0.5+0.005, regY-0.130, co2Z-0.06),
	}
	mbtpAddTube(&bs.accent, hosePts, 0.006, 10, true)

	// Foaming pint glasses on the top drip tray.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, counterY+trayH, trayZ+0.004, trayW-0.06, false)
}

// -----------------------------------------------------------------------------
// Preset 4: cask — Traditional British pub hand-pull swan-neck beer-engine set
// -----------------------------------------------------------------------------

func mbtpBuildCask(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	tapSpacing := 0.130
	plinthW := float64(cfg.taps-1)*tapSpacing + 0.16
	plinthH := 0.145
	plinthD := 0.115
	plinthZ := -0.075

	// Heavy mahogany bar-clamp housing plinth with brass front fascia and top lip.
	mbtpAddBox(&bs.wood, mbtpV3(0, plinthH*0.5, plinthZ), mbtpV3(plinthW, plinthH, plinthD))
	mbtpAddBox(&bs.metal, mbtpV3(0, plinthH*0.5, plinthZ+plinthD*0.5+0.004), mbtpV3(plinthW-0.012, plinthH-0.016, 0.008))
	mbtpAddBox(&bs.wood, mbtpV3(0, plinthH+0.010, plinthZ), mbtpV3(plinthW+0.018, 0.020, plinthD+0.018))

	// Low brass-trimmed drip tray in front of the cask housing.
	trayW := plinthW + 0.04
	trayD := 0.195
	trayH := 0.024
	trayZ := 0.090
	mbtpAddDripTray(bs, 0, 0, trayZ, trayW, trayH, trayD, 12)

	// Individual British hand-pull beer-engine pumps with ceramic handles and swan-neck spouts.
	for i := 0; i < cfg.taps; i++ {
		tx := mbtpTapX(i, cfg.taps, tapSpacing)
		pivotY := plinthH + 0.020

		// Brass pivot turret housing atop the plinth.
		mbtpAddCylinder(&bs.metal, mbtpV3(tx, pivotY, plinthZ), mbtpV3(tx, pivotY+0.036, plinthZ), 0.026, 0.022, 16, true, true)

		// Tall hand-pull lever tilted slightly back-to-front.
		tilt := -0.14 + rng.rangeFloat(-0.04, 0.04)
		dirY := math.Cos(tilt)
		dirZ := math.Sin(tilt)
		p0 := mbtpV3(tx, pivotY+0.028, plinthZ)
		pGrip0 := mbtpV3(tx, p0.y+0.075*dirY, p0.z+0.075*dirZ)
		pGrip1 := mbtpV3(tx, p0.y+0.255*dirY, p0.z+0.255*dirZ)
		pTop := mbtpV3(tx, p0.y+0.295*dirY, p0.z+0.295*dirZ)

		// Lower brass shaft.
		mbtpAddCylinder(&bs.metal, p0, pGrip0, 0.009, 0.011, 14, true, true)
		// Turned cream-ceramic pub grip cylinder with brass ferrules.
		mbtpAddCylinder(&bs.metal, pGrip0, mbtpLerp3(pGrip0, pGrip1, 0.08), 0.016, 0.018, 16, true, true)
		mbtpAddCylinder(&bs.accent, mbtpLerp3(pGrip0, pGrip1, 0.08), mbtpLerp3(pGrip0, pGrip1, 0.92), 0.018, 0.021, 18, true, true)
		mbtpAddCylinder(&bs.metal, mbtpLerp3(pGrip0, pGrip1, 0.92), pGrip1, 0.020, 0.015, 16, true, true)
		// Turned brass finial knob.
		mbtpAddCylinder(&bs.metal, pGrip1, pTop, 0.013, 0.016, 16, true, true)
		mbtpAddCylinder(&bs.metal, pTop, mbtpV3(tx, pTop.y+0.012*dirY, pTop.z+0.012*dirZ), 0.014, 0.004, 14, false, true)

		// Oval pump-clip medallion badge mounted on the front of the hand-pull shaft.
		clipC := mbtpLerp3(pGrip0, pGrip1, 0.45)
		clipFront := mbtpV3(clipC.x, clipC.y, clipC.z+0.026)
		mbtpAddCylinder(&bs.metal, mbtpV3(clipFront.x, clipFront.y, clipFront.z-0.008), clipFront, 0.034, 0.034, 18, true, true)
		if cfg.lit {
			mbtpAddCylinder(&bs.emissiv, clipFront, mbtpV3(clipFront.x, clipFront.y, clipFront.z+0.005), 0.028, 0.028, 18, false, true)
		} else {
			mbtpAddCylinder(&bs.wood, clipFront, mbtpV3(clipFront.x, clipFront.y, clipFront.z+0.005), 0.028, 0.028, 18, false, true)
		}

		// Graceful curving brass swan-neck spout arcing forward over the drip tray.
		spoutBaseZ := plinthZ + plinthD*0.5 + 0.008
		swanPts := []mbtpVec3{
			mbtpV3(tx, plinthH*0.62, spoutBaseZ),
			mbtpV3(tx, plinthH*0.88, spoutBaseZ+0.032),
			mbtpV3(tx, plinthH*1.45, spoutBaseZ+0.056),
			mbtpV3(tx, plinthH*1.82, spoutBaseZ+0.090),
			mbtpV3(tx, plinthH*1.74, spoutBaseZ+0.128),
			mbtpV3(tx, plinthH*1.38, spoutBaseZ+0.142),
		}
		mbtpAddTube(&bs.metal, swanPts, 0.0075, 12, true)
		// Sparkler nozzle tip.
		tip := swanPts[len(swanPts)-1]
		mbtpAddCylinder(&bs.dark, tip, mbtpV3(tip.x, tip.y-0.018, tip.z), 0.010, 0.008, 12, true, true)
	}

	// Foaming British pint glasses on the drip tray.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, trayH, trayZ+0.005, trayW-0.08, false)
}

// -----------------------------------------------------------------------------
// Preset 5: tavern — Medieval oak ale keg on timber counter cradle with tankards
// -----------------------------------------------------------------------------

func mbtpBuildTavern(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	kegLen := 0.44
	kegR := 0.165
	kegCenterY := 0.255
	kegZ := -0.085

	// Heavy oak timber cradle (two notched saddle beams + 2 longitudinal rails).
	cradleW := 0.30
	cradleD := 0.30
	for _, sz := range []float64{-0.11, 0.11} {
		// Left and right angled saddle legs.
		mbtpAddOrientedBox(&bs.wood, mbtpV3(-0.105, 0.090, kegZ+sz), mbtpV3(0.044, 0.180, 0.044), 0.30)
		mbtpAddOrientedBox(&bs.wood, mbtpV3(0.105, 0.090, kegZ+sz), mbtpV3(0.044, 0.180, 0.044), -0.30)
		// Horizontal tie beam near bottom.
		mbtpAddBox(&bs.wood, mbtpV3(0, 0.042, kegZ+sz), mbtpV3(cradleW-0.03, 0.036, 0.036))
	}
	// Twin base skids grounded at y = 0.
	mbtpAddBox(&bs.wood, mbtpV3(-0.125, 0.018, kegZ), mbtpV3(0.048, 0.036, cradleD))
	mbtpAddBox(&bs.wood, mbtpV3(0.125, 0.018, kegZ), mbtpV3(0.048, 0.036, cradleD))

	// Coopered bulging oak ale keg lying horizontally along Z.
	kegProfile := [][2]float64{
		{-kegLen * 0.50, kegR * 0.78},
		{-kegLen * 0.46, kegR * 0.80},
		{-kegLen * 0.35, kegR * 0.92},
		{-kegLen * 0.18, kegR * 0.98},
		{0.0, kegR},
		{kegLen * 0.18, kegR * 0.98},
		{kegLen * 0.35, kegR * 0.92},
		{kegLen * 0.46, kegR * 0.80},
		{kegLen * 0.50, kegR * 0.78},
	}
	mbtpAddLatheZ(&bs.wood, 0, kegCenterY, kegZ, kegProfile, 24, true, true)

	// 4 iron/brass barrel hoops bound around the oak keg.
	hoopOffsets := []float64{-kegLen * 0.42, -kegLen * 0.18, kegLen * 0.18, kegLen * 0.42}
	hoopRadii := []float64{kegR*0.84 + 0.005, kegR*0.98 + 0.005, kegR*0.98 + 0.005, kegR*0.84 + 0.005}
	for idx, hz := range hoopOffsets {
		hr := hoopRadii[idx]
		mbtpAddCylinder(&bs.dark, mbtpV3(0, kegCenterY, kegZ+hz-0.012), mbtpV3(0, kegCenterY, kegZ+hz+0.012), hr, hr, 24, true, true)
	}

	// Top wooden bung stopper.
	mbtpAddCylinder(&bs.accent, mbtpV3(0, kegCenterY+kegR-0.004, kegZ), mbtpV3(0, kegCenterY+kegR+0.022, kegZ), 0.020, 0.024, 14, true, true)

	// Front barrel head brass crest / warm lantern-lit tavern medallion.
	frontZ := kegZ + kegLen*0.50
	mbtpAddCylinder(&bs.metal, mbtpV3(0, kegCenterY+0.036, frontZ), mbtpV3(0, kegCenterY+0.036, frontZ+0.010), 0.044, 0.042, 18, true, true)
	if cfg.lit {
		mbtpAddCylinder(&bs.emissiv, mbtpV3(0, kegCenterY+0.036, frontZ+0.010), mbtpV3(0, kegCenterY+0.036, frontZ+0.015), 0.034, 0.034, 18, false, true)
	} else {
		mbtpAddCylinder(&bs.accent, mbtpV3(0, kegCenterY+0.036, frontZ+0.010), mbtpV3(0, kegCenterY+0.036, frontZ+0.015), 0.034, 0.034, 18, false, true)
	}

	// Brass spigot manifold across lower front of barrel head (scales with -taps).
	spigotY := kegCenterY - 0.068
	if cfg.taps <= 2 {
		for i := 0; i < cfg.taps; i++ {
			sx := mbtpTapX(i, cfg.taps, 0.075)
			mbtpAddTavernSpigot(bs, sx, spigotY, frontZ)
		}
	} else {
		// Brass distribution header pipe mounted across front head.
		tapSpacing := 0.064
		manW := float64(cfg.taps-1)*tapSpacing + 0.05
		mbtpAddCylinder(&bs.metal, mbtpV3(0, spigotY, frontZ-0.008), mbtpV3(0, spigotY, frontZ+0.036), 0.016, 0.014, 14, true, true)
		mbtpAddCylinder(&bs.metal, mbtpV3(-manW*0.5, spigotY, frontZ+0.036), mbtpV3(manW*0.5, spigotY, frontZ+0.036), 0.014, 0.014, 14, true, true)
		for i := 0; i < cfg.taps; i++ {
			sx := mbtpTapX(i, cfg.taps, tapSpacing)
			mbtpAddTavernSpigot(bs, sx, spigotY, frontZ+0.036)
		}
	}

	// Rustic timber drip trough / coaster plank in front of cradle.
	trayW := math.Max(0.36, float64(cfg.taps)*0.075+0.12)
	trayD := 0.165
	trayH := 0.022
	trayZ := frontZ + 0.115
	mbtpAddDripTray(bs, 0, 0, trayZ, trayW, trayH, trayD, 8)

	// Foaming wooden tavern tankards on the drip plank.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, trayH, trayZ+0.004, trayW-0.06, true)
}

func mbtpAddTavernSpigot(bs *mbtpBuilders, x, y, z float64) {
	// Tapered brass tap body.
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y, z-0.006), mbtpV3(x, y, z+0.062), 0.014, 0.010, 12, true, true)
	// Downward pouring spout.
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y, z+0.054), mbtpV3(x, y-0.042, z+0.060), 0.008, 0.006, 10, true, true)
	// Vertical turnkey spindle and cross T-handle.
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y+0.008, z+0.032), mbtpV3(x, y+0.044, z+0.032), 0.007, 0.006, 10, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(x-0.024, y+0.042, z+0.032), mbtpV3(x+0.024, y+0.042, z+0.032), 0.0055, 0.0055, 10, true, true)
}

// -----------------------------------------------------------------------------
// Preset 6: cyber — Sleek glowing neon-trimmed cyberpunk synth-drink dispenser
// -----------------------------------------------------------------------------

func mbtpBuildCyber(cfg mbtpNormalizedOpts, rng *mbtpRNG, bs *mbtpBuilders) {
	tapSpacing := 0.094
	span := float64(cfg.taps-1)*tapSpacing + 0.24
	if span < 0.44 {
		span = 0.44
	}
	halfSpan := span * 0.5
	pylonZ := -0.095
	gantryY := 0.385

	// Angular matte-carbon base plinth with glowing underglow accent strip.
	mbtpAddBox(&bs.dark, mbtpV3(0, 0.014, 0.0), mbtpV3(span+0.12, 0.028, 0.34))
	if cfg.lit {
		mbtpAddBox(&bs.emissiv, mbtpV3(0, 0.005, 0.171), mbtpV3(span+0.10, 0.006, 0.004))
		mbtpAddBox(&bs.emissiv, mbtpV3(0, 0.028, -0.168), mbtpV3(span+0.10, 0.006, 0.004))
	}

	// Twin canted futuristic monolith pylons.
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfSpan - 0.02)
		mbtpAddOrientedBox(&bs.metal, mbtpV3(px, 0.205, pylonZ), mbtpV3(0.056, 0.365, 0.090), sign*0.10)
		// Glowing neon edge blade on inner side of each pylon.
		if cfg.lit {
			mbtpAddOrientedBox(&bs.emissiv, mbtpV3(px-sign*0.030, 0.205, pylonZ+0.036), mbtpV3(0.006, 0.320, 0.010), sign*0.10)
		}
	}

	// Overhanging beveled dispenser bridge gantry.
	mbtpAddBox(&bs.metal, mbtpV3(0, gantryY, pylonZ+0.028), mbtpV3(span+0.08, 0.072, 0.115))
	mbtpAddBox(&bs.dark, mbtpV3(0, gantryY+0.042, pylonZ+0.022), mbtpV3(span+0.04, 0.016, 0.095))
	if cfg.lit {
		// Twin horizontal neon light bars across front of gantry.
		mbtpAddBox(&bs.emissiv, mbtpV3(0, gantryY+0.026, pylonZ+0.087), mbtpV3(span+0.05, 0.008, 0.006))
		mbtpAddBox(&bs.emissiv, mbtpV3(0, gantryY-0.026, pylonZ+0.087), mbtpV3(span+0.05, 0.006, 0.006))
	}

	// Rear pressurized synth-drink canisters + translucent glowing fluid feed tubes.
	canCount := cfg.taps
	for i := 0; i < canCount; i++ {
		cx := mbtpTapX(i, canCount, tapSpacing)
		canZ := pylonZ - 0.075
		// Canister cap + glass cylinder + inner glowing fluid core.
		mbtpAddCylinder(&bs.dark, mbtpV3(cx, 0.028, canZ), mbtpV3(cx, 0.048, canZ), 0.028, 0.028, 14, true, true)
		mbtpAddCylinder(&bs.glass, mbtpV3(cx, 0.048, canZ), mbtpV3(cx, 0.255, canZ), 0.026, 0.026, 16, false, false)
		mbtpAddCylinder(&bs.ale, mbtpV3(cx, 0.052, canZ), mbtpV3(cx, 0.232, canZ), 0.020, 0.020, 14, true, true)
		mbtpAddCylinder(&bs.dark, mbtpV3(cx, 0.255, canZ), mbtpV3(cx, 0.274, canZ), 0.028, 0.022, 14, true, true)

		// Arching translucent fluid feed tube from canister top into overhead gantry.
		tubePts := []mbtpVec3{
			mbtpV3(cx, 0.272, canZ),
			mbtpV3(cx, 0.340, canZ-0.012),
			mbtpV3(cx, 0.405, canZ+0.032),
			mbtpV3(cx, gantryY+0.015, pylonZ+0.015),
		}
		mbtpAddTube(&bs.glass, tubePts, 0.011, 10, true)
		mbtpAddTube(&bs.ale, tubePts, 0.0065, 8, true)
	}

	// Slotted dark-metal drip tray on base plinth.
	trayW := span - 0.04
	trayD := 0.165
	trayH := 0.020
	trayZ := 0.068
	mbtpAddDripTray(bs, 0, 0.028, trayZ, trayW, trayH, trayD, 12)

	// Sleek cyber faucets with angled synth-paddles and backlit hex badges.
	for i := 0; i < cfg.taps; i++ {
		tx := mbtpTapX(i, cfg.taps, tapSpacing)
		mbtpAddFaucetAssembly(bs, rng, tx, gantryY-0.005, pylonZ+0.084, i, cfg.lit, true)
	}

	// Neon-rimmed tumblers with glowing synth-drink on drip grate.
	mbtpPlacePintsOnTray(bs, rng, cfg.pints, 0, 0.028+trayH, trayZ+0.004, trayW-0.08, false)
}

// -----------------------------------------------------------------------------
// Shared assemblies: drip tray, draft faucet + tap handle, pint glasses & tankards
// -----------------------------------------------------------------------------

func mbtpTapX(index, total int, spacing float64) float64 {
	if total <= 1 {
		return 0
	}
	return (float64(index) - float64(total-1)*0.5) * spacing
}

func mbtpAddDripTray(bs *mbtpBuilders, cx, baseY, cz, width, height, depth float64, grateBars int) {
	wallT := 0.012
	// Outer recessed frame walls.
	mbtpAddBox(&bs.tray, mbtpV3(cx, baseY+0.004, cz), mbtpV3(width, 0.008, depth))
	mbtpAddBox(&bs.tray, mbtpV3(cx, baseY+height*0.5, cz+depth*0.5-wallT*0.5), mbtpV3(width, height, wallT))
	mbtpAddBox(&bs.tray, mbtpV3(cx, baseY+height*0.5, cz-depth*0.5+wallT*0.5), mbtpV3(width, height, wallT))
	mbtpAddBox(&bs.tray, mbtpV3(cx-width*0.5+wallT*0.5, baseY+height*0.5, cz), mbtpV3(wallT, height, depth-2*wallT))
	mbtpAddBox(&bs.tray, mbtpV3(cx+width*0.5-wallT*0.5, baseY+height*0.5, cz), mbtpV3(wallT, height, depth-2*wallT))

	// Dark recessed basin floor inside tray.
	mbtpAddBox(&bs.dark, mbtpV3(cx, baseY+0.010, cz), mbtpV3(width-2*wallT, 0.004, depth-2*wallT))

	// Perforated grate slats flush with top of drip tray.
	if grateBars < 3 {
		grateBars = 3
	}
	innerW := width - 2*wallT - 0.006
	innerD := depth - 2*wallT - 0.006
	barW := innerW / float64(grateBars*2)
	if barW > 0.012 {
		barW = 0.012
	}
	for i := 0; i < grateBars; i++ {
		u := (float64(i) + 0.5) / float64(grateBars)
		bx := cx - innerW*0.5 + u*innerW
		mbtpAddBox(&bs.tray, mbtpV3(bx, baseY+height-0.002, cz), mbtpV3(barW, 0.004, innerD))
	}
	// Cross tie-bars for grid look.
	for _, zf := range []float64{-0.28, 0.28} {
		mbtpAddBox(&bs.tray, mbtpV3(cx, baseY+height-0.003, cz+innerD*zf), mbtpV3(innerW, 0.003, 0.006))
	}
}

func mbtpAddFaucetAssembly(bs *mbtpBuilders, rng *mbtpRNG, x, y, z float64, tapIdx int, lit, cyber bool) {
	// Mounting collar flange + hex nut.
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y, z-0.006), mbtpV3(x, y, z+0.014), 0.022, 0.018, 16, true, true)
	mbtpAddCylinder(&bs.dark, mbtpV3(x, y, z+0.014), mbtpV3(x, y, z+0.026), 0.016, 0.016, 6, true, true)

	// Horizontal faucet body shank.
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y, z+0.024), mbtpV3(x, y, z+0.074), 0.013, 0.011, 14, true, true)

	// Curved downward pouring spout.
	spoutPts := []mbtpVec3{
		mbtpV3(x, y-0.004, z+0.064),
		mbtpV3(x, y-0.016, z+0.076),
		mbtpV3(x, y-0.044, z+0.080),
		mbtpV3(x, y-0.068, z+0.080),
	}
	mbtpAddTube(&bs.metal, spoutPts, 0.0065, 10, true)

	// Lever bonnet collar on top of faucet body.
	bonnetZ := z + 0.048
	mbtpAddCylinder(&bs.metal, mbtpV3(x, y+0.008, bonnetZ), mbtpV3(x, y+0.028, bonnetZ), 0.010, 0.008, 12, true, true)

	// Tap handle: distinct silhouette per tap index + seed.
	handleLen := 0.145 + rng.rangeFloat(-0.012, 0.018)
	leanZ := 0.018 + rng.rangeFloat(-0.005, 0.006)
	hBase := mbtpV3(x, y+0.026, bonnetZ)
	hTop := mbtpV3(x, y+0.026+handleLen, bonnetZ+leanZ)

	if cyber {
		// Angular cyber synth-paddle handle with glowing core strip.
		mid := mbtpLerp3(hBase, hTop, 0.52)
		mbtpAddCylinder(&bs.metal, hBase, mbtpLerp3(hBase, hTop, 0.18), 0.007, 0.009, 8, true, true)
		mbtpAddOrientedBox(&bs.dark, mid, mbtpV3(0.026, handleLen*0.72, 0.016), 0.0)
		mbtpAddOrientedBox(&bs.accent, mbtpLerp3(hBase, hTop, 0.72), mbtpV3(0.030, handleLen*0.36, 0.018), 0.0)
		if lit {
			mbtpAddBox(&bs.emissiv, mbtpV3(x, mid.y+0.008, mid.z+0.010), mbtpV3(0.018, handleLen*0.44, 0.004))
		}
		return
	}

	// Classic pub turned tap handle: alternate between wood body + accent sleeve/finial.
	primary := &bs.wood
	secondary := &bs.accent
	if (tapIdx+int(rng.nextUint64()%2))%2 == 1 {
		primary = &bs.accent
		secondary = &bs.wood
	}

	// Ferrule stem.
	p1 := mbtpLerp3(hBase, hTop, 0.15)
	mbtpAddCylinder(&bs.metal, hBase, p1, 0.007, 0.011, 14, true, true)

	// Select handle profile silhouette (0: tulip, 1: ringed baton, 2: pub paddle, 3: crowned finial).
	style := (tapIdx + int(rng.nextUint64()%4)) % 4
	switch style {
	case 0: // Classic turned tulip.
		mbtpAddCylinder(primary, p1, mbtpLerp3(hBase, hTop, 0.60), 0.011, 0.019, 16, true, true)
		mbtpAddCylinder(secondary, mbtpLerp3(hBase, hTop, 0.60), mbtpLerp3(hBase, hTop, 0.88), 0.019, 0.015, 16, true, true)
		mbtpAddCylinder(&bs.metal, mbtpLerp3(hBase, hTop, 0.88), hTop, 0.014, 0.005, 14, false, true)
	case 1: // Ringed craft baton.
		mbtpAddCylinder(primary, p1, mbtpLerp3(hBase, hTop, 0.48), 0.012, 0.016, 16, true, true)
		mbtpAddCylinder(&bs.metal, mbtpLerp3(hBase, hTop, 0.48), mbtpLerp3(hBase, hTop, 0.56), 0.019, 0.019, 16, true, true)
		mbtpAddCylinder(secondary, mbtpLerp3(hBase, hTop, 0.56), mbtpLerp3(hBase, hTop, 0.92), 0.016, 0.018, 16, true, true)
		mbtpAddCylinder(&bs.metal, mbtpLerp3(hBase, hTop, 0.92), hTop, 0.018, 0.010, 14, false, true)
	case 2: // Flattened craft-beer pub paddle.
		mid := mbtpLerp3(hBase, hTop, 0.58)
		mbtpAddBox(primary, mid, mbtpV3(0.032, handleLen*0.66, 0.016))
		mbtpAddBox(secondary, mbtpLerp3(hBase, hTop, 0.88), mbtpV3(0.036, handleLen*0.18, 0.018))
	default: // Barrel-knob finial.
		mbtpAddCylinder(primary, p1, mbtpLerp3(hBase, hTop, 0.68), 0.010, 0.015, 16, true, true)
		mbtpAddCylinder(secondary, mbtpLerp3(hBase, hTop, 0.68), mbtpLerp3(hBase, hTop, 0.90), 0.021, 0.021, 16, true, true)
		mbtpAddCylinder(&bs.metal, mbtpLerp3(hBase, hTop, 0.90), hTop, 0.016, 0.006, 14, false, true)
	}

	// Illuminated circular tap badge medallion mounted on the front face of the handle.
	badgeC := mbtpLerp3(hBase, hTop, 0.70)
	badgeZ := badgeC.z + 0.018
	mbtpAddCylinder(&bs.metal, mbtpV3(x, badgeC.y, badgeZ-0.007), mbtpV3(x, badgeC.y, badgeZ), 0.024, 0.024, 18, true, true)
	if lit {
		mbtpAddCylinder(&bs.emissiv, mbtpV3(x, badgeC.y, badgeZ), mbtpV3(x, badgeC.y, badgeZ+0.004), 0.019, 0.019, 18, false, true)
	} else {
		mbtpAddCylinder(&bs.dark, mbtpV3(x, badgeC.y, badgeZ), mbtpV3(x, badgeC.y, badgeZ+0.004), 0.019, 0.019, 18, false, true)
	}
}

func mbtpPlacePintsOnTray(bs *mbtpBuilders, rng *mbtpRNG, count int, cx, surfaceY, cz, usableW float64, tankard bool) {
	if count <= 0 {
		return
	}
	spacing := 0.095
	if count > 1 && float64(count-1)*spacing > usableW {
		spacing = usableW / float64(count-1)
	}
	for i := 0; i < count; i++ {
		px := cx + mbtpTapX(i, count, spacing) + rng.rangeFloat(-0.006, 0.006)
		pz := cz + rng.rangeFloat(-0.012, 0.012)
		fillFrac := 0.76 + rng.rangeFloat(-0.04, 0.05)
		if tankard {
			mbtpAddWoodenTankard(bs, rng, px, surfaceY, pz, fillFrac)
		} else {
			mbtpAddPintGlass(bs, rng, px, surfaceY, pz, fillFrac)
		}
	}
}

func mbtpAddPintGlass(bs *mbtpBuilders, rng *mbtpRNG, cx, baseY, cz, fillFrac float64) {
	h := 0.155
	// Clear tulip / nonic pint glass outer wall.
	glassProfile := [][2]float64{
		{baseY, 0.029},
		{baseY + 0.012, 0.030},
		{baseY + 0.065, 0.034},
		{baseY + 0.112, 0.041}, // characteristic nonic bulge
		{baseY + 0.130, 0.039},
		{baseY + h, 0.041},
	}
	mbtpAddLatheY(&bs.glass, cx, cz, glassProfile, 20, true, false)

	// Golden amber ale column inside glass.
	aleTop := baseY + 0.016 + (h-0.024)*fillFrac
	aleProfile := [][2]float64{
		{baseY + 0.014, 0.026},
		{baseY + 0.065, 0.030},
		{math.Min(aleTop, baseY+0.112), 0.036},
		{aleTop, 0.035},
	}
	mbtpAddLatheY(&bs.ale, cx, cz, aleProfile, 18, true, true)

	// Creamy white domed foam head crowning the pint.
	foamH := 0.028 + rng.rangeFloat(0.0, 0.010)
	foamProfile := [][2]float64{
		{aleTop - 0.002, 0.0355},
		{baseY + h - 0.002, 0.0385},
		{baseY + h + foamH*0.45, 0.034},
		{baseY + h + foamH*0.85, 0.022},
		{baseY + h + foamH, 0.006},
	}
	mbtpAddLatheY(&bs.foam, cx, cz, foamProfile, 18, false, true)
}

func mbtpAddWoodenTankard(bs *mbtpBuilders, rng *mbtpRNG, cx, baseY, cz, fillFrac float64) {
	h := 0.135
	// Tapered coopered oak stave mug.
	mugProfile := [][2]float64{
		{baseY, 0.044},
		{baseY + 0.045, 0.042},
		{baseY + 0.095, 0.039},
		{baseY + h, 0.037},
	}
	mbtpAddLatheY(&bs.wood, cx, cz, mugProfile, 16, true, true)

	// Twin metal hoop bands around the tankard.
	mbtpAddCylinder(&bs.metal, mbtpV3(cx, baseY+0.020, cz), mbtpV3(cx, baseY+0.034, cz), 0.045, 0.0445, 16, true, true)
	mbtpAddCylinder(&bs.metal, mbtpV3(cx, baseY+h-0.030, cz), mbtpV3(cx, baseY+h-0.016, cz), 0.0395, 0.039, 16, true, true)

	// Curved side C-handle.
	hPts := []mbtpVec3{
		mbtpV3(cx+0.034, baseY+h-0.024, cz),
		mbtpV3(cx+0.068, baseY+h-0.028, cz),
		mbtpV3(cx+0.072, baseY+h*0.50, cz),
		mbtpV3(cx+0.068, baseY+0.026, cz),
		mbtpV3(cx+0.038, baseY+0.024, cz),
	}
	mbtpAddTube(&bs.wood, hPts, 0.0085, 10, true)

	// Amber ale surface and overflowing foam crown.
	aleY := baseY + h - 0.010*math.Max(0.2, 1.0-fillFrac)
	mbtpAddCylinder(&bs.ale, mbtpV3(cx, baseY+h-0.016, cz), mbtpV3(cx, aleY, cz), 0.033, 0.033, 16, false, true)
	foamH := 0.026 + rng.rangeFloat(0.0, 0.010)
	foamProfile := [][2]float64{
		{baseY + h - 0.004, 0.036},
		{baseY + h + foamH*0.40, 0.033},
		{baseY + h + foamH*0.80, 0.022},
		{baseY + h + foamH, 0.006},
	}
	mbtpAddLatheY(&bs.foam, cx, cz, foamProfile, 16, false, true)
}

// -----------------------------------------------------------------------------
// Low-level deterministic mesh builders & math utilities
// -----------------------------------------------------------------------------

type mbtpVec3 struct {
	x, y, z float64
}

func mbtpV3(x, y, z float64) mbtpVec3 { return mbtpVec3{x: x, y: y, z: z} }

func mbtpAdd3(a, b mbtpVec3) mbtpVec3 { return mbtpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbtpSub3(a, b mbtpVec3) mbtpVec3 { return mbtpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbtpMul3(a mbtpVec3, s float64) mbtpVec3 {
	return mbtpVec3{a.x * s, a.y * s, a.z * s}
}
func mbtpLerp3(a, b mbtpVec3, t float64) mbtpVec3 {
	return mbtpVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}
func mbtpDot3(a, b mbtpVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mbtpCross3(a, b mbtpVec3) mbtpVec3 {
	return mbtpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mbtpLen3(a mbtpVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mbtpNorm3(a mbtpVec3) mbtpVec3 {
	l := mbtpLen3(a)
	if l < 1e-12 {
		return mbtpVec3{0, 1, 0}
	}
	return mbtpVec3{a.x / l, a.y / l, a.z / l}
}

func mbtpOrthoBasis(axis mbtpVec3) (mbtpVec3, mbtpVec3) {
	u := mbtpNorm3(axis)
	ref := mbtpVec3{0, 1, 0}
	if math.Abs(mbtpDot3(u, ref)) > 0.92 {
		ref = mbtpVec3{1, 0, 0}
	}
	right := mbtpNorm3(mbtpCross3(ref, u))
	fwd := mbtpNorm3(mbtpCross3(u, right))
	return right, fwd
}

type mbtpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbtpSubmesh) addVertex(p, n mbtpVec3, u, v float64) uint32 {
	nn := mbtpNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbtpSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || a == c {
		return
	}
	m.indices = append(m.indices, a, b, c)
}

func (m *mbtpSubmesh) addQuad(a, b, c, d uint32) {
	m.addTri(a, b, c)
	m.addTri(a, c, d)
}

func mbtpAddBox(m *mbtpSubmesh, center, size mbtpVec3) {
	mbtpAddOrientedBox(m, center, size, 0)
}

// mbtpAddOrientedBox appends a box rotated around the Z axis by rollZ radians.
func mbtpAddOrientedBox(m *mbtpSubmesh, center, size mbtpVec3, rollZ float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	c, s := math.Cos(rollZ), math.Sin(rollZ)
	ax := mbtpVec3{c, s, 0}
	ay := mbtpVec3{-s, c, 0}
	az := mbtpVec3{0, 0, 1}

	pt := func(sx, sy, sz float64) mbtpVec3 {
		return mbtpAdd3(center, mbtpAdd3(mbtpMul3(ax, sx*hx), mbtpAdd3(mbtpMul3(ay, sy*hy), mbtpMul3(az, sz*hz))))
	}

	type face struct {
		n     mbtpVec3
		verts [4]mbtpVec3
	}
	faces := []face{
		{az, [4]mbtpVec3{pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1)}},
		{mbtpMul3(az, -1), [4]mbtpVec3{pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1)}},
		{ax, [4]mbtpVec3{pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1)}},
		{mbtpMul3(ax, -1), [4]mbtpVec3{pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1)}},
		{ay, [4]mbtpVec3{pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1)}},
		{mbtpMul3(ay, -1), [4]mbtpVec3{pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1)}},
	}
	for _, f := range faces {
		i0 := m.addVertex(f.verts[0], f.n, 0, 0)
		i1 := m.addVertex(f.verts[1], f.n, 1, 0)
		i2 := m.addVertex(f.verts[2], f.n, 1, 1)
		i3 := m.addVertex(f.verts[3], f.n, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
}

func mbtpAddCylinder(m *mbtpSubmesh, p0, p1 mbtpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mbtpSub3(p1, p0)
	length := mbtpLen3(axis)
	if length < 1e-9 {
		return
	}
	uAxis := mbtpMul3(axis, 1.0/length)
	right, fwd := mbtpOrthoBasis(uAxis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbtpAdd3(mbtpMul3(right, ca), mbtpMul3(fwd, sa))
		n := mbtpNorm3(mbtpAdd3(radial, mbtpMul3(uAxis, slope)))
		q0 := mbtpAdd3(p0, mbtpMul3(radial, r0))
		q1 := mbtpAdd3(p1, mbtpMul3(radial, r1))
		ring0[i] = m.addVertex(q0, n, frac, 0)
		ring1[i] = m.addVertex(q1, n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbtpMul3(uAxis, -1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbtpAdd3(mbtpMul3(right, ca), mbtpMul3(fwd, sa))
			capRing[i] = m.addVertex(mbtpAdd3(p0, mbtpMul3(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[(i+1)%segs], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := uAxis
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbtpAdd3(mbtpMul3(right, ca), mbtpMul3(fwd, sa))
			capRing[i] = m.addVertex(mbtpAdd3(p1, mbtpMul3(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[i], capRing[(i+1)%segs])
		}
	}
}

func mbtpAddLatheY(m *mbtpSubmesh, cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		y0, r0 := profile[i][0], profile[i][1]
		y1, r1 := profile[i+1][0], profile[i+1][1]
		mbtpAddCylinder(m, mbtpV3(cx, y0, cz), mbtpV3(cx, y1, cz), r0, r1, segs, i == 0 && capBottom, i == len(profile)-2 && capTop)
	}
}

func mbtpAddLatheZ(m *mbtpSubmesh, cx, cy, cz float64, profile [][2]float64, segs int, capBack, capFront bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for i := 0; i < len(profile)-1; i++ {
		z0, r0 := cz+profile[i][0], profile[i][1]
		z1, r1 := cz+profile[i+1][0], profile[i+1][1]
		mbtpAddCylinder(m, mbtpV3(cx, cy, z0), mbtpV3(cx, cy, z1), r0, r1, segs, i == 0 && capBack, i == len(profile)-2 && capFront)
	}
}

// mbtpAddTube sweeps a circular cross-section along a polyline using parallel-transport frames.
func mbtpAddTube(m *mbtpSubmesh, pts []mbtpVec3, radius float64, segs int, capped bool) {
	if len(pts) < 2 || segs < 3 || radius <= 1e-6 {
		return
	}
	n := len(pts)
	tangents := make([]mbtpVec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = mbtpNorm3(mbtpSub3(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = mbtpNorm3(mbtpSub3(pts[n-1], pts[n-2]))
		default:
			t0 := mbtpNorm3(mbtpSub3(pts[i], pts[i-1]))
			t1 := mbtpNorm3(mbtpSub3(pts[i+1], pts[i]))
			sum := mbtpAdd3(t0, t1)
			if mbtpLen3(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = mbtpNorm3(sum)
			}
		}
	}

	rights := make([]mbtpVec3, n)
	fwds := make([]mbtpVec3, n)
	rights[0], fwds[0] = mbtpOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		// Parallel transport previous right vector onto new tangent plane.
		prevR := rights[i-1]
		proj := mbtpSub3(prevR, mbtpMul3(tangents[i], mbtpDot3(prevR, tangents[i])))
		if mbtpLen3(proj) < 1e-6 {
			rights[i], fwds[i] = mbtpOrthoBasis(tangents[i])
		} else {
			rights[i] = mbtpNorm3(proj)
			fwds[i] = mbtpNorm3(mbtpCross3(tangents[i], rights[i]))
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		v := float64(i) / float64(n-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbtpAdd3(mbtpMul3(rights[i], ca), mbtpMul3(fwds[i], sa))
			pos := mbtpAdd3(pts[i], mbtpMul3(rad, radius))
			ring[j] = m.addVertex(pos, rad, u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
	if capped {
		// Start cap.
		n0 := mbtpMul3(tangents[0], -1)
		c0 := m.addVertex(pts[0], n0, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbtpAdd3(mbtpMul3(rights[0], ca), mbtpMul3(fwds[0], sa))
			cap0[j] = m.addVertex(mbtpAdd3(pts[0], mbtpMul3(rad, radius)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, cap0[(j+1)%segs], cap0[j])
		}
		// End cap.
		n1 := tangents[n-1]
		c1 := m.addVertex(pts[n-1], n1, 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbtpAdd3(mbtpMul3(rights[n-1], ca), mbtpMul3(fwds[n-1], sa))
			cap1[j] = m.addVertex(mbtpAdd3(pts[n-1], mbtpMul3(rad, radius)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, cap1[j], cap1[(j+1)%segs])
		}
	}
}

// mbtpRNG is a deterministic splitmix64 PRNG.
type mbtpRNG struct {
	state uint64
}

func mbtpNewRNG(seed int64) *mbtpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbtpRNG{state: s}
}

func (r *mbtpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbtpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mbtpRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mbtpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbtpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbeertap-*.tmp")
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
