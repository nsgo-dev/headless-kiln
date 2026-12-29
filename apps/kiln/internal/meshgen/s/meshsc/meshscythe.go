package meshsc

import (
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
	mscyDefaultPreset = "reaper"
	mscyDefaultScale  = 1.0
	mscyDefaultWraps  = true
	mscyDefaultGlow   = false
	mscyDefaultSeed   = int64(1)
)

var MeshscytheCommand = &clikit.Command{
	Name:    "meshscythe",
	Summary: "Generate procedural scythe, war-scythe, bone reaper, kama sickle, and altar display GLBs (reaper, farm, warscythe, bone, kama, display)",
	Define:  mscyDefine,
}

type mscyOptions struct {
	Preset   string
	Scale    float64
	BladeLen float64
	Wraps    bool
	Glow     bool
	GlowSet  bool
	Finish   string
	Seed     int64
}

type mscyReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	BladeLen  float64    `json:"bladeLen"`
	Wraps     bool       `json:"wraps"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mscyResult struct {
	clikit.Result
	mscyReport
}

func mscyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		bladeLen float64
		wraps    bool
		glow     bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mscyDefaultPreset, "scythe `style`: reaper, farm, warscythe, bone, kama, or display")
	fs.Float64Var(&scale, "scale", mscyDefaultScale, "overall uniform `scale` multiplier (> 0)")
	fs.Float64Var(&bladeLen, "blade-len", 0, "blade sweep `length` in meters (0 uses style default)")
	fs.BoolVar(&wraps, "wraps", mscyDefaultWraps, "include cloth or leather shaft wrappings")
	fs.BoolVar(&glow, "lit", mscyDefaultGlow, "include emissive blade edge and rune highlight")
	fs.StringVar(&finish, "finish", "", "blade and trim `finish`: steel, rusted, obsidian, bone, or arcane (empty uses style default)")
	fs.Int64Var(&seed, "seed", mscyDefaultSeed, "deterministic PRNG `seed` for subtle organic and cloth variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh scythe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh scythe needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "reaper", "farm", "warscythe", "bone", "kama", "display":
		default:
			return clikit.Usagef("-style must be reaper, farm, warscythe, bone, kama, or display, got %q", preset)
		}

		if !mscyIsFinite(scale) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite and in (0, 100], got %v", scale)
		}
		if !mscyIsFinite(bladeLen) || bladeLen < 0 || bladeLen > 10 {
			return clikit.Usagef("-blade-len must be finite and in [0, 10], got %v", bladeLen)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "steel", "rusted", "obsidian", "bone", "arcane":
			default:
				return clikit.Usagef("-finish must be steel, rusted, obsidian, bone, or arcane, got %q", finish)
			}
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				glowSet = true
			}
		})

		opts := mscyOptions{
			Preset:   preset,
			Scale:    scale,
			BladeLen: bladeLen,
			Wraps:    wraps,
			Glow:     glow,
			GlowSet:  glowSet,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mscyWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mscyResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshscythe"},
			mscyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, bladeLen=%.2f, wraps=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.BladeLen, rep.Wraps, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mscyConfig struct {
	preset   string
	finish   string
	scale    float64
	bladeLen float64
	wraps    bool
	glow     bool
	seed     int64
}

func mscyResolveConfig(opts mscyOptions) (mscyConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mscyDefaultPreset
	}
	switch preset {
	case "reaper", "farm", "warscythe", "bone", "kama", "display":
	default:
		return mscyConfig{}, fmt.Errorf("gen mesh scythe: unsupported style %q", opts.Preset)
	}

	if !mscyIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mscyConfig{}, fmt.Errorf("gen mesh scythe: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mscyIsFinite(opts.BladeLen) || opts.BladeLen < 0 {
		return mscyConfig{}, fmt.Errorf("gen mesh scythe: blade-len must be finite and >= 0, got %v", opts.BladeLen)
	}

	bladeLen := opts.BladeLen
	if bladeLen == 0 {
		switch preset {
		case "reaper", "display":
			bladeLen = 0.92
		case "farm":
			bladeLen = 0.84
		case "warscythe":
			bladeLen = 0.72
		case "bone":
			bladeLen = 0.96
		case "kama":
			bladeLen = 0.24
		}
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		switch preset {
		case "bone":
			finish = "bone"
		default:
			finish = "steel"
		}
	} else {
		switch finish {
		case "steel", "rusted", "obsidian", "bone", "arcane":
		default:
			return mscyConfig{}, fmt.Errorf("gen mesh scythe: unsupported finish %q", opts.Finish)
		}
	}

	glow := opts.Glow
	if !opts.GlowSet && (preset == "bone" || finish == "arcane") {
		glow = true
	}

	return mscyConfig{
		preset:   preset,
		finish:   finish,
		scale:    opts.Scale,
		bladeLen: bladeLen,
		wraps:    opts.Wraps,
		glow:     glow,
		seed:     opts.Seed,
	}, nil
}

type mscySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mscySubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mscySubmesh) addTri(a, b, c [3]float64, uvA, uvB, uvC [2]float64) {
	ab := mscySub3(b, a)
	ac := mscySub3(c, a)
	n := mscyNormalize3(mscyCross3(ab, ac))
	ia := s.addVertex(a, n, uvA[0], uvA[1])
	ib := s.addVertex(b, n, uvB[0], uvB[1])
	ic := s.addVertex(c, n, uvC[0], uvC[1])
	s.indices = append(s.indices, ia, ib, ic)
}

func (s *mscySubmesh) addQuad(a, b, c, d [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	ab := mscySub3(b, a)
	ac := mscySub3(c, a)
	n := mscyNormalize3(mscyCross3(ab, ac))
	ia := s.addVertex(a, n, uvA[0], uvA[1])
	ib := s.addVertex(b, n, uvB[0], uvB[1])
	ic := s.addVertex(c, n, uvC[0], uvC[1])
	id := s.addVertex(d, n, uvD[0], uvD[1])
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mscySubmesh) scaleAndTranslate(scale, dy float64) {
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32(float64(p.Y)*scale + dy),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

type mscyParts struct {
	blade  *mscySubmesh
	collar *mscySubmesh
	snath  *mscySubmesh
	wrap   *mscySubmesh
	cap    *mscySubmesh
	glow   *mscySubmesh
	stand  *mscySubmesh
}

func mscyNewParts() *mscyParts {
	return &mscyParts{
		blade:  &mscySubmesh{},
		collar: &mscySubmesh{},
		snath:  &mscySubmesh{},
		wrap:   &mscySubmesh{},
		cap:    &mscySubmesh{},
		glow:   &mscySubmesh{},
		stand:  &mscySubmesh{},
	}
}

func (p *mscyParts) all() []*mscySubmesh {
	return []*mscySubmesh{p.blade, p.collar, p.snath, p.wrap, p.cap, p.glow, p.stand}
}

func mscyBuild(opts mscyOptions) (*scenemodel.Built, mscyReport, error) {
	cfg, err := mscyResolveConfig(opts)
	if err != nil {
		return nil, mscyReport{}, err
	}

	parts := mscyNewParts()
	rng := mscyNewRNG(cfg.seed)

	switch cfg.preset {
	case "reaper":
		mscyBuildReaper(cfg, rng, parts, [3]float64{0, 0, 0})
	case "farm":
		mscyBuildFarm(cfg, rng, parts)
	case "warscythe":
		mscyBuildWarScythe(cfg, rng, parts)
	case "bone":
		mscyBuildBone(cfg, rng, parts)
	case "kama":
		mscyBuildKamaPair(cfg, rng, parts)
	case "display":
		mscyBuildDisplay(cfg, rng, parts)
	}

	// Ground cleanly on y=0 after applying uniform scale.
	minY := math.Inf(1)
	for _, sub := range parts.all() {
		for _, v := range sub.positions {
			y := float64(v.Y) * cfg.scale
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for _, sub := range parts.all() {
		sub.scaleAndTranslate(cfg.scale, -minY)
	}

	mats := mscyBuildMaterials(cfg)
	type mscyPartSpec struct {
		sub *mscySubmesh
		mat scenemodel.Material
	}
	specs := []mscyPartSpec{
		{parts.blade, mats.blade},
		{parts.collar, mats.collar},
		{parts.snath, mats.snath},
		{parts.wrap, mats.wrap},
		{parts.cap, mats.cap},
		{parts.glow, mats.glow},
		{parts.stand, mats.stand},
	}

	modelParts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("scythe")
	if err := root.AddChild(node); err != nil {
		return nil, mscyReport{}, fmt.Errorf("gen mesh scythe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"scythe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "scythe",
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, mp := range modelParts {
		totalVerts += len(mp.Mesh.Positions)
		totalTris += len(mp.Mesh.Indices) / 3
		for _, v := range mp.Mesh.Positions {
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

	rep := mscyReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		BladeLen:  cfg.bladeLen,
		Wraps:     cfg.wraps,
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(modelParts),
		BoundsMin: mscyCleanVec3(bMin),
		BoundsMax: mscyCleanVec3(bMax),
	}
	return built, rep, nil
}

func mscyWriteGLB(outPath string, opts mscyOptions) (mscyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mscyReport{}, fmt.Errorf("gen mesh scythe: output path is required")
	}

	built, rep, err := mscyBuild(opts)
	if err != nil {
		return mscyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mscyReport{}, fmt.Errorf("gen mesh scythe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mscyReport{}, fmt.Errorf("gen mesh scythe: mkdir: %w", err)
	}
	if err := mscyWriteFileAtomic(outPath, glbBytes); err != nil {
		return mscyReport{}, fmt.Errorf("gen mesh scythe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mscyMaterials struct {
	blade  scenemodel.Material
	collar scenemodel.Material
	snath  scenemodel.Material
	wrap   scenemodel.Material
	cap    scenemodel.Material
	glow   scenemodel.Material
	stand  scenemodel.Material
}

func mscyBuildMaterials(cfg mscyConfig) mscyMaterials {
	// Blade finish determines primary blade PBR properties and emissive tint.
	var bladeCol [3]float64
	var bladeRough, bladeMetal float32
	var glowCol [3]float64
	var glowGain float32 = 2.2

	switch cfg.finish {
	case "rusted":
		bladeCol = mscyHexRGBLinear(0x6b, 0x3b, 0x26)
		bladeRough, bladeMetal = 0.74, 0.56
		glowCol = mscyHexRGBLinear(0xe8, 0x6c, 0x24)
	case "obsidian":
		bladeCol = mscyHexRGBLinear(0x16, 0x15, 0x1c)
		bladeRough, bladeMetal = 0.14, 0.22
		glowCol = mscyHexRGBLinear(0xb4, 0x38, 0xff)
		glowGain = 2.6
	case "bone":
		bladeCol = mscyHexRGBLinear(0xd4, 0xc9, 0xb0)
		bladeRough, bladeMetal = 0.62, 0.06
		glowCol = mscyHexRGBLinear(0x46, 0xf0, 0xb4)
		glowGain = 2.4
	case "arcane":
		bladeCol = mscyHexRGBLinear(0x3a, 0x45, 0x68)
		bladeRough, bladeMetal = 0.26, 0.88
		glowCol = mscyHexRGBLinear(0x3c, 0xc8, 0xff)
		glowGain = 2.8
	default: // steel
		bladeCol = mscyHexRGBLinear(0x9a, 0xa2, 0xab)
		bladeRough, bladeMetal = 0.30, 0.90
		glowCol = mscyHexRGBLinear(0x60, 0xd8, 0xff)
	}

	collarCol := mscyHexRGBLinear(0x36, 0x38, 0x3d)
	collarRough, collarMetal := float32(0.48), float32(0.84)
	snathCol := mscyHexRGBLinear(0x3a, 0x27, 0x1b)
	snathRough, snathMetal := float32(0.76), float32(0.03)
	wrapCol := mscyHexRGBLinear(0x2d, 0x24, 0x20)
	wrapRough, wrapMetal := float32(0.88), float32(0.02)
	capCol := mscyHexRGBLinear(0x8e, 0x7a, 0x4a)
	capRough, capMetal := float32(0.36), float32(0.86)
	standCol := mscyHexRGBLinear(0x52, 0x54, 0x58)
	standRough, standMetal := float32(0.86), float32(0.05)

	switch cfg.preset {
	case "farm":
		snathCol = mscyHexRGBLinear(0x7c, 0x58, 0x36)
		wrapCol = mscyHexRGBLinear(0x8c, 0x76, 0x54)
		capCol = mscyHexRGBLinear(0x4c, 0x4e, 0x52)
		capRough, capMetal = 0.54, 0.78
	case "warscythe":
		snathCol = mscyHexRGBLinear(0x4c, 0x34, 0x22)
		wrapCol = mscyHexRGBLinear(0x4a, 0x2c, 0x1e)
		capCol = mscyHexRGBLinear(0x5a, 0x5e, 0x64)
		capRough, capMetal = 0.42, 0.85
	case "bone":
		collarCol = mscyHexRGBLinear(0xd9, 0xce, 0xb8)
		collarRough, collarMetal = 0.66, 0.04
		snathCol = mscyHexRGBLinear(0x29, 0x22, 0x20)
		wrapCol = mscyHexRGBLinear(0x1f, 0x1c, 0x24)
		capCol = mscyHexRGBLinear(0xc9, 0xbe, 0xa8)
		capRough, capMetal = 0.64, 0.05
	case "kama":
		snathCol = mscyHexRGBLinear(0x5c, 0x37, 0x20)
		snathRough = 0.58
		wrapCol = mscyHexRGBLinear(0x28, 0x24, 0x22)
		capCol = mscyHexRGBLinear(0xb4, 0x92, 0x46)
	case "display":
		standCol = mscyHexRGBLinear(0x48, 0x4a, 0x50)
	}

	if cfg.finish == "rusted" {
		collarCol = mscyHexRGBLinear(0x54, 0x33, 0x24)
		collarRough, collarMetal = 0.76, 0.52
	} else if cfg.finish == "obsidian" {
		collarCol = mscyHexRGBLinear(0x22, 0x20, 0x28)
		collarRough, collarMetal = 0.34, 0.70
	}

	return mscyMaterials{
		blade: scenemodel.Material{
			Name:      "scythe_blade",
			BaseColor: mscyVec4(bladeCol),
			Roughness: bladeRough,
			Metallic:  bladeMetal,
		},
		collar: scenemodel.Material{
			Name:      "scythe_collar",
			BaseColor: mscyVec4(collarCol),
			Roughness: collarRough,
			Metallic:  collarMetal,
		},
		snath: scenemodel.Material{
			Name:      "scythe_snath",
			BaseColor: mscyVec4(snathCol),
			Roughness: snathRough,
			Metallic:  snathMetal,
		},
		wrap: scenemodel.Material{
			Name:      "scythe_wrap",
			BaseColor: mscyVec4(wrapCol),
			Roughness: wrapRough,
			Metallic:  wrapMetal,
		},
		cap: scenemodel.Material{
			Name:      "scythe_cap",
			BaseColor: mscyVec4(capCol),
			Roughness: capRough,
			Metallic:  capMetal,
		},
		glow: scenemodel.Material{
			Name:      "scythe_glow",
			BaseColor: mscyVec4(glowCol),
			Emissive: math3d.Vec3{
				X: float32(glowCol[0]) * glowGain,
				Y: float32(glowCol[1]) * glowGain,
				Z: float32(glowCol[2]) * glowGain,
			},
			Roughness: 0.16,
			Metallic:  0.05,
		},
		stand: scenemodel.Material{
			Name:      "scythe_stand",
			BaseColor: mscyVec4(standCol),
			Roughness: standRough,
			Metallic:  standMetal,
		},
	}
}

// mscyBuildReaper builds a tall dark-fantasy war scythe with sweeping crescent blade,
// dorsal spine rib, spiked collar tang, curved dark-ash snath, cloth wraps, and steel heel spike.
func mscyBuildReaper(cfg mscyConfig, rng *mscyRNG, p *mscyParts, offset [3]float64) {
	snathH := 1.92
	jitterX := (rng.float64() - 0.5) * 0.015
	jitterZ := (rng.float64() - 0.5) * 0.015

	const snathSteps = 28
	pts := make([][3]float64, snathSteps+1)
	rads := make([]float64, snathSteps+1)
	for i := 0; i <= snathSteps; i++ {
		t := float64(i) / float64(snathSteps)
		y := t * snathH
		// Subtle S-curve snath: leans slightly back near grip, sweeps forward at head.
		x := 0.055*math.Sin(t*math.Pi*1.15) - 0.03*math.Sin(t*math.Pi*2.0) + jitterX*math.Sin(t*math.Pi)
		z := 0.025*math.Sin(t*math.Pi) + jitterZ*math.Sin(t*math.Pi)
		pts[i] = mscyAdd3(offset, [3]float64{x, y, z})
		// Gently swells near top collar.
		rads[i] = 0.019 + 0.004*math.Sin(t*math.Pi*0.7) + 0.005*math.Pow(t, 3)
	}
	mscyAddTube(p.snath, pts, rads, 14, true, true)

	// Butt ferrule and steel heel spike.
	baseDir := mscyNormalize3(mscySub3(pts[1], pts[0]))
	mscyAddButtCap(p.cap, pts[0], baseDir, rads[0], true)

	// Cloth / leather shaft wrappings at lower grip, upper grip, and collar neck.
	if cfg.wraps {
		mscyAddWrappedBands(p.wrap, pts, rads, 0.18, 0.34, 9, 14, 0.004)
		mscyAddWrappedBands(p.wrap, pts, rads, 0.56, 0.70, 8, 14, 0.004)
		mscyAddWrappedBands(p.wrap, pts, rads, 0.85, 0.93, 5, 14, 0.0045)
	}

	// Spiked iron tang collar at the upper snath.
	topPt := pts[snathSteps]
	topDir := mscyNormalize3(mscySub3(pts[snathSteps], pts[snathSteps-1]))
	mscyAddTangCollar(p.collar, p.cap, topPt, topDir, 1.0, true, false)

	// Sweeping crescent steel blade with dorsal spine rib.
	mscyAddCrescentBlade(p.blade, p.collar, p.glow, mscyBladeSpec{
		origin:     mscyAdd3(topPt, [3]float64{0.01, -0.02, 0}),
		length:     cfg.bladeLen,
		rootWidth:  0.145,
		spineThick: 0.018,
		archHeight: 0.22 * (cfg.bladeLen / 0.92),
		dropTip:    0.26 * (cfg.bladeLen / 0.92),
		cantZ:      0.03,
		steps:      28,
		dorsalRib:  true,
		glow:       cfg.glow,
		runeCount:  5,
	})
}

// mscyBuildFarm builds a traditional agricultural harvesting scythe with an ergonomic
// double-curved wooden snath, dual projecting wooden nib handles, iron ring clamp, and grain blade.
func mscyBuildFarm(cfg mscyConfig, rng *mscyRNG, p *mscyParts) {
	snathH := 1.66
	jitter := (rng.float64() - 0.5) * 0.012

	const snathSteps = 30
	pts := make([][3]float64, snathSteps+1)
	rads := make([]float64, snathSteps+1)
	for i := 0; i <= snathSteps; i++ {
		t := float64(i) / float64(snathSteps)
		y := t * snathH
		// Classic ergonomic agricultural snath S-bend in X and slight sweep in Z.
		x := 0.11*math.Sin(t*math.Pi*1.35) - 0.04*t + jitter*math.Sin(t*math.Pi)
		z := 0.06 * math.Sin(t*math.Pi*1.1)
		pts[i] = [3]float64{x, y, z}
		rads[i] = 0.020 + 0.003*math.Sin(t*math.Pi)
	}
	mscyAddTube(p.snath, pts, rads, 14, true, true)

	// Simple iron butt ferrule (no war spike).
	baseDir := mscyNormalize3(mscySub3(pts[1], pts[0]))
	mscyAddButtCap(p.cap, pts[0], baseDir, rads[0], false)

	// Dual projecting wooden nib handles with iron ring clamps.
	mscyAddFarmNib(p.snath, p.collar, pts[10], [3]float64{0.35, 0.15, 0.92}, 0.16, 0.016)
	mscyAddFarmNib(p.snath, p.collar, pts[19], [3]float64{-0.45, 0.12, 0.88}, 0.15, 0.016)

	if cfg.wraps {
		mscyAddWrappedBands(p.wrap, pts, rads, 0.30, 0.38, 5, 12, 0.0035)
		mscyAddWrappedBands(p.wrap, pts, rads, 0.60, 0.68, 5, 12, 0.0035)
	}

	// Forged iron ring clamp and wedge at blade tang.
	topPt := pts[snathSteps]
	topDir := mscyNormalize3(mscySub3(pts[snathSteps], pts[snathSteps-1]))
	mscyAddFarmRingClamp(p.collar, topPt, topDir, rads[snathSteps])

	// Slender hammered agricultural grain blade.
	mscyAddCrescentBlade(p.blade, p.collar, p.glow, mscyBladeSpec{
		origin:     mscyAdd3(topPt, [3]float64{0.01, -0.025, 0}),
		length:     cfg.bladeLen,
		rootWidth:  0.095,
		spineThick: 0.013,
		archHeight: 0.10 * (cfg.bladeLen / 0.84),
		dropTip:    0.11 * (cfg.bladeLen / 0.84),
		cantZ:      0.08,
		steps:      26,
		dorsalRib:  true,
		glow:       cfg.glow,
		runeCount:  3,
	})
}

// mscyBuildWarScythe builds a historical upright polearm war-scythe with a re-mounted
// upward-curving blade and long riveted iron langets strapping down the upper shaft.
func mscyBuildWarScythe(cfg mscyConfig, rng *mscyRNG, p *mscyParts) {
	poleH := 1.62
	jitter := (rng.float64() - 0.5) * 0.008

	const poleSteps = 22
	pts := make([][3]float64, poleSteps+1)
	rads := make([]float64, poleSteps+1)
	for i := 0; i <= poleSteps; i++ {
		t := float64(i) / float64(poleSteps)
		y := t * poleH
		x := 0.012*math.Sin(t*math.Pi) + jitter*t
		pts[i] = [3]float64{x, y, 0}
		rads[i] = 0.021 + 0.002*t
	}
	mscyAddTube(p.snath, pts, rads, 14, true, true)

	// Iron butt spike.
	baseDir := mscyNormalize3(mscySub3(pts[1], pts[0]))
	mscyAddButtCap(p.cap, pts[0], baseDir, rads[0], true)

	if cfg.wraps {
		mscyAddWrappedBands(p.wrap, pts, rads, 0.22, 0.40, 10, 14, 0.0035)
		mscyAddWrappedBands(p.wrap, pts, rads, 0.56, 0.68, 7, 14, 0.0035)
	}

	topPt := pts[poleSteps]
	// Socket sleeve and dual iron langets running down both sides of the upper pole.
	socketPts := [][3]float64{
		mscyAdd3(topPt, [3]float64{0, -0.14, 0}),
		mscyAdd3(topPt, [3]float64{0, 0.04, 0}),
	}
	mscyAddTube(p.collar, socketPts, []float64{0.027, 0.029}, 14, true, true)

	// Cross-lug parry bar at the socket base.
	mscyAddBox(p.collar, mscyAdd3(topPt, [3]float64{0, 0.015, 0}), [3]float64{0.075, 0.012, 0.014})

	// Left and right iron langets with rivets.
	langetLen := 0.36
	for _, side := range []float64{-1, 1} {
		mscyAddBox(p.collar, mscyAdd3(topPt, [3]float64{side * 0.024, -0.14 - langetLen*0.5, 0}), [3]float64{0.005, langetLen * 0.5, 0.012})
		for r := 0; r < 4; r++ {
			ry := topPt[1] - 0.18 - float64(r)*0.09
			mscyAddBox(p.cap, [3]float64{topPt[0] + side*0.029, ry, topPt[2]}, [3]float64{0.004, 0.005, 0.005})
		}
	}

	// Upright re-mounted curved war-scythe blade extending vertically upward with forward sweep.
	mscyAddUprightWarBlade(p.blade, p.collar, p.glow, mscyAdd3(topPt, [3]float64{0, 0.03, 0}), cfg.bladeLen, cfg.glow)
}

// mscyBuildBone builds a gothic necromancer scythe with sculpted pale bone spine collar,
// gnarled darkwood snath, tattered dark cloth wrappings, and ethereal glowing blade edge.
func mscyBuildBone(cfg mscyConfig, rng *mscyRNG, p *mscyParts) {
	snathH := 1.98
	const snathSteps = 32
	pts := make([][3]float64, snathSteps+1)
	rads := make([]float64, snathSteps+1)
	for i := 0; i <= snathSteps; i++ {
		t := float64(i) / float64(snathSteps)
		y := t * snathH
		// Gnarled gothic twist.
		x := 0.075*math.Sin(t*math.Pi*1.45) + 0.016*math.Sin(t*math.Pi*4.0)
		z := 0.032*math.Cos(t*math.Pi*1.2) - 0.032 + 0.012*math.Sin(t*math.Pi*3.0)
		pts[i] = [3]float64{x, y, z}
		// Knobby bone-like joints along the upper half.
		knuckle := 0.003 * math.Pow(math.Sin(t*math.Pi*6.0), 2)
		rads[i] = 0.018 + 0.005*math.Pow(t, 2.2) + knuckle
	}
	mscyAddTube(p.snath, pts, rads, 14, true, true)

	// Bone talon pommel cap at bottom.
	baseDir := mscyNormalize3(mscySub3(pts[1], pts[0]))
	mscyAddButtCap(p.cap, pts[0], baseDir, rads[0], true)

	// Sculpted pale bone spine collar (vertebrae knuckles + rib spurs clasping the blade).
	topPt := pts[snathSteps]
	topDir := mscyNormalize3(mscySub3(pts[snathSteps], pts[snathSteps-1]))
	mscyAddTangCollar(p.collar, p.cap, topPt, topDir, 1.15, true, true)

	// Tattered dark cloth wrappings and draping cloth strips.
	if cfg.wraps {
		mscyAddWrappedBands(p.wrap, pts, rads, 0.20, 0.36, 9, 14, 0.0045)
		mscyAddWrappedBands(p.wrap, pts, rads, 0.68, 0.86, 11, 14, 0.005)
		mscyAddTatteredStrips(p.wrap, mscyAdd3(topPt, [3]float64{-0.01, -0.10, 0}), rng, 4, 0.44)
	}

	// Sweeping gothic bone/ethereal crescent blade.
	mscyAddCrescentBlade(p.blade, p.collar, p.glow, mscyBladeSpec{
		origin:     mscyAdd3(topPt, [3]float64{0.015, -0.02, 0}),
		length:     cfg.bladeLen,
		rootWidth:  0.16,
		spineThick: 0.021,
		archHeight: 0.25 * (cfg.bladeLen / 0.96),
		dropTip:    0.31 * (cfg.bladeLen / 0.96),
		cantZ:      0.02,
		steps:      30,
		dorsalRib:  true,
		glow:       cfg.glow,
		runeCount:  6,
	})
}

// mscyBuildKamaPair builds a matched pair of compact one-handed Okinawan martial-arts kama sickles.
func mscyBuildKamaPair(cfg mscyConfig, rng *mscyRNG, p *mscyParts) {
	for idx, side := range []float64{-1.0, 1.0} {
		baseX := side * 0.16
		baseZ := side * 0.02
		handleH := 0.40
		jitter := (rng.float64() - 0.5) * 0.004

		const steps = 14
		pts := make([][3]float64, steps+1)
		rads := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			pts[i] = [3]float64{baseX + jitter*t, t * handleH, baseZ}
			rads[i] = 0.0145 + 0.002*t
		}
		mscyAddTube(p.snath, pts, rads, 12, true, true)

		// Brass/iron pommel ferrule.
		mscyAddButtCap(p.cap, pts[0], [3]float64{0, 1, 0}, rads[0], false)

		// Braided cord grip wrap.
		if cfg.wraps {
			mscyAddWrappedBands(p.wrap, pts, rads, 0.12, 0.58, 10, 12, 0.0028)
		}

		// Compact iron ferrule collar at top.
		topPt := pts[steps]
		collarPts := [][3]float64{
			mscyAdd3(topPt, [3]float64{0, -0.045, 0}),
			mscyAdd3(topPt, [3]float64{0, 0.008, 0}),
		}
		mscyAddTube(p.collar, collarPts, []float64{0.017, 0.0185}, 12, true, true)

		// Compact curved sickle blade facing inward/outward symmetrically.
		dirSign := 1.0
		if idx == 0 {
			dirSign = -1.0
		}
		mscyAddCrescentBlade(p.blade, p.collar, p.glow, mscyBladeSpec{
			origin:     mscyAdd3(topPt, [3]float64{0, -0.012, 0}),
			length:     cfg.bladeLen,
			dirX:       dirSign,
			rootWidth:  0.056,
			spineThick: 0.0075,
			archHeight: 0.032 * (cfg.bladeLen / 0.24),
			dropTip:    0.055 * (cfg.bladeLen / 0.24),
			cantZ:      0.005 * side,
			steps:      20,
			dorsalRib:  false,
			glow:       cfg.glow,
			runeCount:  2,
		})
	}
}

// mscyBuildDisplay builds a reaper scythe resting upright on a carved stone and wood altar stand.
func mscyBuildDisplay(cfg mscyConfig, rng *mscyRNG, p *mscyParts) {
	// Stepped octagonal stone altar plinth grounded at y=0.
	mscyAddCylinder(p.stand, [3]float64{0, 0.0, 0}, [3]float64{0, 0.09, 0}, 0.38, 0.35, 8)
	mscyAddCylinder(p.stand, [3]float64{0, 0.09, 0}, [3]float64{0, 0.17, 0}, 0.30, 0.27, 8)
	mscyAddCylinder(p.stand, [3]float64{0, 0.17, 0}, [3]float64{0, 0.22, 0}, 0.15, 0.13, 8)

	// Twin vertical dark-wood support pillars and iron cradle yoke holding the snath.
	for _, zSide := range []float64{-0.14, 0.14} {
		pillarPts := [][3]float64{
			{0.0, 0.17, zSide},
			{0.01, 0.62, zSide * 0.72},
		}
		mscyAddTube(p.snath, pillarPts, []float64{0.026, 0.020}, 10, true, true)
		mscyAddBox(p.collar, [3]float64{0.005, 0.19, zSide}, [3]float64{0.036, 0.018, 0.034})
	}
	// Cradle crossbar and U-yoke collar at y=0.60.
	mscyAddBox(p.collar, [3]float64{0.012, 0.61, 0.0}, [3]float64{0.028, 0.022, 0.125})
	mscyAddBox(p.cap, [3]float64{0.012, 0.61, 0.115}, [3]float64{0.016, 0.016, 0.016})
	mscyAddBox(p.cap, [3]float64{0.012, 0.61, -0.115}, [3]float64{0.016, 0.016, 0.016})

	// Reaper scythe seated upright in the stone altar socket at y=0.18.
	mscyBuildReaper(cfg, rng, p, [3]float64{0, 0.18, 0})
}

type mscyBladeSpec struct {
	origin     [3]float64
	length     float64
	dirX       float64 // +1 or -1; 0 defaults to +1
	rootWidth  float64
	spineThick float64
	archHeight float64
	dropTip    float64
	cantZ      float64
	steps      int
	dorsalRib  bool
	glow       bool
	runeCount  int
}

func mscyAddCrescentBlade(bladeSub, collarSub, glowSub *mscySubmesh, spec mscyBladeSpec) {
	dirX := spec.dirX
	if dirX == 0 {
		dirX = 1.0
	}
	steps := spec.steps
	if steps < 8 {
		steps = 8
	}

	// Each station along the blade has 6 profile vertices forming a beveled scythe cross-section:
	// 0: dorsal top ridge, 1: upper-back cheek (+Z), 2: lower-back cheek (+Z),
	// 3: razor cutting edge, 4: lower-front cheek (-Z), 5: upper-front cheek (-Z).
	ringPts := make([][6][3]float64, steps+1)
	spinePts := make([][3]float64, steps+1)
	spineRads := make([]float64, steps+1)
	edgePts := make([][3]float64, steps+1)

	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Crescent arc: rises smoothly to archHeight then sweeps downward to dropTip.
		x := spec.origin[0] + dirX*t*spec.length
		arch := math.Sin(t * math.Pi * 0.88)
		drop := math.Pow(t, 2.2)
		y := spec.origin[1] + spec.archHeight*arch - spec.dropTip*drop
		z := spec.origin[2] + spec.cantZ*math.Sin(t*math.Pi*0.75)
		spine := [3]float64{x, y, z}
		spinePts[i] = spine

		// Blade chord width swells slightly past the tang, then tapers cleanly to a sharp tip.
		wFactor := (1.0 + 0.12*math.Sin(t*math.Pi)) * math.Pow(1.0-t, 0.72)
		if i == steps {
			wFactor = 0.0
		}
		chord := spec.rootWidth * wFactor
		thick := spec.spineThick * (0.35 + 0.65*math.Pow(1.0-t, 0.65))
		if i == steps {
			thick = 0.001
		}
		spineRads[i] = thick * 0.55

		// Compute local downward/inward blade chord direction perpendicular to spine tangent.
		tNext := math.Min(1.0, t+0.02)
		tPrev := math.Max(0.0, t-0.02)
		dx := dirX * (tNext - tPrev) * spec.length
		dy := spec.archHeight*(math.Sin(tNext*math.Pi*0.88)-math.Sin(tPrev*math.Pi*0.88)) -
			spec.dropTip*(math.Pow(tNext, 2.2)-math.Pow(tPrev, 2.2))
		tan2D := mscyNormalize3([3]float64{dx, dy, 0})
		// Inward concave normal pointing toward -Y (for dirX > 0: (tan.y, -tan.x, 0)).
		inward := [3]float64{dirX * tan2D[1], -dirX * tan2D[0], 0}
		if inward[1] > 0 {
			inward = mscyScale3(inward, -1)
		}
		sideZ := [3]float64{0, 0, 1}

		p0 := spine
		p1 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.24)), mscyScale3(sideZ, thick*0.50))
		p2 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.66)), mscyScale3(sideZ, thick*0.26))
		p3 := mscyAdd3(spine, mscyScale3(inward, chord))
		p4 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.66)), mscyScale3(sideZ, -thick*0.26))
		p5 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.24)), mscyScale3(sideZ, -thick*0.50))

		ringPts[i] = [6][3]float64{p0, p1, p2, p3, p4, p5}
		edgePts[i] = p3
	}

	// Stitch quads along blade length with consistent outward winding.
	for i := 0; i < steps; i++ {
		u0 := float64(i) / float64(steps)
		u1 := float64(i+1) / float64(steps)
		for k := 0; k < 6; k++ {
			kn := (k + 1) % 6
			v0 := float64(k) / 6.0
			v1 := float64(k+1) / 6.0
			a, b, c, d := ringPts[i][k], ringPts[i+1][k], ringPts[i+1][kn], ringPts[i][kn]
			if dirX < 0 {
				bladeSub.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else {
				bladeSub.addQuad(a, d, c, b, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}

	// Cap the root end of the blade.
	rootCenter := mscyScale3(mscyAdd3(ringPts[0][0], ringPts[0][3]), 0.5)
	for k := 0; k < 6; k++ {
		kn := (k + 1) % 6
		if dirX < 0 {
			bladeSub.addTri(rootCenter, ringPts[0][k], ringPts[0][kn], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		} else {
			bladeSub.addTri(rootCenter, ringPts[0][kn], ringPts[0][k], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}

	// Reinforced dorsal spine rib along the upper ridge.
	if spec.dorsalRib {
		ribEnd := int(float64(steps) * 0.82)
		if ribEnd < 4 {
			ribEnd = 4
		}
		mscyAddTube(collarSub, spinePts[:ribEnd+1], spineRads[:ribEnd+1], 8, true, true)
	}

	// Optional emissive edge highlight and carved rune inlays along both blade cheeks.
	if spec.glow {
		edgeRads := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			edgeRads[i] = 0.0022 + 0.0022*math.Sin(t*math.Pi)
		}
		mscyAddTube(glowSub, edgePts, edgeRads, 6, true, true)

		for r := 0; r < spec.runeCount; r++ {
			rt := 0.14 + 0.56*(float64(r)/float64(max(1, spec.runeCount-1)))
			idx := int(rt * float64(steps))
			if idx < 1 {
				idx = 1
			}
			if idx >= steps {
				idx = steps - 1
			}
			cFront := mscyScale3(mscyAdd3(ringPts[idx][1], ringPts[idx][2]), 0.5)
			cBack := mscyScale3(mscyAdd3(ringPts[idx][4], ringPts[idx][5]), 0.5)
			mscyAddBox(glowSub, mscyAdd3(cFront, [3]float64{0, 0, 0.0018}), [3]float64{0.012, 0.0045, 0.0018})
			mscyAddBox(glowSub, mscyAdd3(cBack, [3]float64{0, 0, -0.0018}), [3]float64{0.012, 0.0045, 0.0018})
		}
	}
}

func mscyAddUprightWarBlade(bladeSub, collarSub, glowSub *mscySubmesh, origin [3]float64, length float64, glow bool) {
	const steps = 24
	ringPts := make([][6][3]float64, steps+1)
	spinePts := make([][3]float64, steps+1)
	spineRads := make([]float64, steps+1)
	edgePts := make([][3]float64, steps+1)

	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := origin[1] + t*length
		// Gentle forward saber/war-scythe curve in +X.
		x := origin[0] + 0.11*math.Pow(t, 1.85)
		z := origin[2]
		spine := [3]float64{x, y, z}
		spinePts[i] = spine

		chord := 0.088 * (1.0 - 0.18*t) * math.Pow(1.0-t, 0.58)
		if i == steps {
			chord = 0
		}
		thick := 0.014 * (0.35 + 0.65*(1.0-t))
		spineRads[i] = thick * 0.52

		inward := [3]float64{1, -0.15 * t, 0}
		inward = mscyNormalize3(inward)
		sideZ := [3]float64{0, 0, 1}

		p0 := spine
		p1 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.25)), mscyScale3(sideZ, thick*0.5))
		p2 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.65)), mscyScale3(sideZ, thick*0.24))
		p3 := mscyAdd3(spine, mscyScale3(inward, chord))
		p4 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.65)), mscyScale3(sideZ, -thick*0.24))
		p5 := mscyAdd3(mscyAdd3(spine, mscyScale3(inward, chord*0.25)), mscyScale3(sideZ, -thick*0.5))
		ringPts[i] = [6][3]float64{p0, p1, p2, p3, p4, p5}
		edgePts[i] = p3
	}

	for i := 0; i < steps; i++ {
		u0 := float64(i) / float64(steps)
		u1 := float64(i+1) / float64(steps)
		for k := 0; k < 6; k++ {
			kn := (k + 1) % 6
			v0 := float64(k) / 6.0
			v1 := float64(k+1) / 6.0
			bladeSub.addQuad(ringPts[i][kn], ringPts[i+1][kn], ringPts[i+1][k], ringPts[i][k],
				[2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0}, [2]float64{u0, v0})
		}
	}

	mscyAddTube(collarSub, spinePts[:steps-3], spineRads[:steps-3], 8, true, true)

	if glow {
		edgeRads := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			edgeRads[i] = 0.002 + 0.002*math.Sin(t*math.Pi)
		}
		mscyAddTube(glowSub, edgePts, edgeRads, 6, true, true)
	}
}

func mscyAddTangCollar(collarSub, accentSub *mscySubmesh, topPt, topDir [3]float64, scale float64, spiked, boneMode bool) {
	// Main sleeve wrapping the upper end of the snath.
	p0 := mscySub3(topPt, mscyScale3(topDir, 0.14*scale))
	p1 := mscySub3(topPt, mscyScale3(topDir, 0.05*scale))
	p2 := mscyAdd3(topPt, mscyScale3(topDir, 0.03*scale))
	mscyAddTube(collarSub, [][3]float64{p0, p1, p2}, []float64{0.028 * scale, 0.034 * scale, 0.030 * scale}, 14, true, true)

	// Reinforcing clamp rings with rivets.
	for _, off := range []float64{-0.11, -0.04} {
		rc := mscyAdd3(topPt, mscyScale3(topDir, off*scale))
		r0 := mscySub3(rc, mscyScale3(topDir, 0.012*scale))
		r1 := mscyAdd3(rc, mscyScale3(topDir, 0.012*scale))
		mscyAddTube(collarSub, [][3]float64{r0, r1}, []float64{0.036 * scale, 0.036 * scale}, 14, true, true)
		for _, side := range []float64{-1, 1} {
			mscyAddBox(accentSub, mscyAdd3(rc, [3]float64{0, 0, side * 0.036 * scale}), [3]float64{0.006 * scale, 0.006 * scale, 0.006 * scale})
		}
	}

	if spiked {
		// Dorsal crest spike projecting opposite the blade.
		spikePts := [][3]float64{
			mscyAdd3(topPt, [3]float64{-0.01 * scale, 0.01 * scale, 0}),
			mscyAdd3(topPt, [3]float64{-0.09 * scale, 0.07 * scale, 0}),
			mscyAdd3(topPt, [3]float64{-0.16 * scale, 0.14 * scale, 0}),
		}
		mscyAddTube(collarSub, spikePts, []float64{0.020 * scale, 0.011 * scale, 0.002 * scale}, 8, true, true)
	}

	if boneMode {
		// Sculpted pale bone vertebral spurs and rib clasps gripping the blade root.
		for k := 0; k < 3; k++ {
			fk := float64(k)
			spurBase := mscyAdd3(topPt, [3]float64{0.02 * scale, (-0.09 + fk*0.045) * scale, 0})
			for _, side := range []float64{-1, 1} {
				ribPts := [][3]float64{
					spurBase,
					mscyAdd3(spurBase, [3]float64{0.05 * scale, 0.015 * scale, side * 0.042 * scale}),
					mscyAdd3(spurBase, [3]float64{0.11 * scale, 0.025 * scale, side * 0.016 * scale}),
				}
				mscyAddTube(collarSub, ribPts, []float64{0.013 * scale, 0.010 * scale, 0.004 * scale}, 8, true, true)
			}
		}
	}
}

func mscyAddFarmRingClamp(collarSub *mscySubmesh, topPt, topDir [3]float64, shaftRad float64) {
	p0 := mscySub3(topPt, mscyScale3(topDir, 0.065))
	p1 := mscyAdd3(topPt, mscyScale3(topDir, 0.015))
	mscyAddTube(collarSub, [][3]float64{p0, p1}, []float64{shaftRad + 0.008, shaftRad + 0.009}, 14, true, true)
	// Clamping bolt lug.
	mscyAddBox(collarSub, mscyAdd3(topPt, [3]float64{-shaftRad - 0.015, -0.025, 0}), [3]float64{0.014, 0.016, 0.014})
}

func mscyAddFarmNib(snathSub, collarSub *mscySubmesh, attach [3]float64, dir [3]float64, length, rad float64) {
	d := mscyNormalize3(dir)
	// Iron clamp band around the snath at the nib mount.
	mscyAddCylinder(collarSub, mscyAdd3(attach, [3]float64{0, -0.018, 0}), mscyAdd3(attach, [3]float64{0, 0.018, 0}), 0.028, 0.028, 12)
	// Turned wooden nib handle projecting out from the clamp.
	pts := [][3]float64{
		attach,
		mscyAdd3(attach, mscyScale3(d, length*0.45)),
		mscyAdd3(attach, mscyScale3(d, length*0.85)),
		mscyAdd3(attach, mscyScale3(d, length)),
	}
	rads := []float64{rad * 0.85, rad * 1.15, rad * 1.05, rad * 0.65}
	mscyAddTube(snathSub, pts, rads, 10, true, true)
}

func mscyAddButtCap(capSub *mscySubmesh, basePt, shaftDir [3]float64, rad float64, spiked bool) {
	down := mscyScale3(mscyNormalize3(shaftDir), -1)
	if spiked {
		pts := [][3]float64{
			mscySub3(basePt, mscyScale3(down, 0.065)),
			basePt,
			mscyAdd3(basePt, mscyScale3(down, 0.055)),
			mscyAdd3(basePt, mscyScale3(down, 0.145)),
		}
		rads := []float64{rad + 0.004, rad + 0.006, rad * 0.65, 0.0025}
		mscyAddTube(capSub, pts, rads, 12, true, true)
	} else {
		pts := [][3]float64{
			mscySub3(basePt, mscyScale3(down, 0.045)),
			basePt,
			mscyAdd3(basePt, mscyScale3(down, 0.018)),
		}
		rads := []float64{rad + 0.003, rad + 0.004, rad * 0.85}
		mscyAddTube(capSub, pts, rads, 12, true, true)
	}
}

func mscyAddTatteredStrips(wrapSub *mscySubmesh, anchor [3]float64, rng *mscyRNG, count int, length float64) {
	for i := 0; i < count; i++ {
		ang := (float64(i)/float64(count))*math.Pi*2.0 + (rng.float64()-0.5)*0.4
		stripLen := length * (0.72 + 0.45*rng.float64())
		w := 0.022 + 0.008*rng.float64()
		const segs = 8
		var prevL, prevR [3]float64
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			sway := 0.04*t + 0.025*math.Sin(t*math.Pi*1.7+float64(i))
			cx := anchor[0] + math.Cos(ang)*(0.032+sway)
			cy := anchor[1] - t*stripLen
			cz := anchor[2] + math.Sin(ang)*(0.032+sway)
			tw := w * (1.0 - 0.65*t)
			tx, tz := -math.Sin(ang)*tw, math.Cos(ang)*tw
			curL := [3]float64{cx - tx, cy, cz - tz}
			curR := [3]float64{cx + tx, cy, cz + tz}
			if s > 0 {
				v0 := float64(s-1) / float64(segs)
				v1 := float64(s) / float64(segs)
				// Double-sided ribbon so cloth strip is visible from all angles.
				wrapSub.addQuad(prevL, prevR, curR, curL, [2]float64{0, v0}, [2]float64{1, v0}, [2]float64{1, v1}, [2]float64{0, v1})
				wrapSub.addQuad(prevR, prevL, curL, curR, [2]float64{1, v0}, [2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1})
			}
			prevL, prevR = curL, curR
		}
	}
}

func mscyAddWrappedBands(wrapSub *mscySubmesh, spine [][3]float64, spineRads []float64, tStart, tEnd float64, bands, segs int, thickness float64) {
	if bands <= 0 || len(spine) < 2 {
		return
	}
	for b := 0; b < bands; b++ {
		f0 := tStart + (tEnd-tStart)*(float64(b)/float64(bands))
		f1 := tStart + (tEnd-tStart)*(float64(b)+0.78)/float64(bands)
		p0, r0 := mscySampleSpine(spine, spineRads, f0)
		p1, r1 := mscySampleSpine(spine, spineRads, f1)
		pm, rm := mscySampleSpine(spine, spineRads, (f0+f1)*0.5)
		mscyAddTube(wrapSub, [][3]float64{p0, pm, p1}, []float64{r0 + thickness*0.65, rm + thickness, r1 + thickness*0.65}, segs, true, true)
	}
}

func mscySampleSpine(pts [][3]float64, rads []float64, t float64) ([3]float64, float64) {
	if t <= 0 {
		return pts[0], rads[0]
	}
	if t >= 1 {
		last := len(pts) - 1
		return pts[last], rads[last]
	}
	scaled := t * float64(len(pts)-1)
	i := int(scaled)
	if i >= len(pts)-1 {
		last := len(pts) - 1
		return pts[last], rads[last]
	}
	frac := scaled - float64(i)
	return mscyLerp3(pts[i], pts[i+1], frac), rads[i]*(1-frac) + rads[i+1]*frac
}

func mscyAddCylinder(sub *mscySubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	mscyAddTube(sub, [][3]float64{p0, p1}, []float64{r0, r1}, segs, true, true)
}

func mscyAddTube(sub *mscySubmesh, pts [][3]float64, rads []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	nPts := len(pts)
	rings := make([][][3]float64, nPts)
	norms := make([][][3]float64, nPts)

	// Parallel-transport frame along the polyline to avoid twist singularities.
	t0 := mscyNormalize3(mscySub3(pts[1], pts[0]))
	up := [3]float64{0, 0, 1}
	if math.Abs(mscyDot3(t0, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	nVec := mscyNormalize3(mscyCross3(t0, up))
	bVec := mscyNormalize3(mscyCross3(t0, nVec))
	prevTan := t0

	for i := 0; i < nPts; i++ {
		var tan [3]float64
		switch i {
		case 0:
			tan = mscyNormalize3(mscySub3(pts[1], pts[0]))
		case nPts - 1:
			tan = mscyNormalize3(mscySub3(pts[nPts-1], pts[nPts-2]))
		default:
			tan = mscyNormalize3(mscySub3(pts[i+1], pts[i-1]))
		}

		if i > 0 {
			// Project previous normal orthogonal to new tangent.
			proj := mscySub3(nVec, mscyScale3(tan, mscyDot3(nVec, tan)))
			if mscyLen3(proj) > 1e-9 {
				nVec = mscyNormalize3(proj)
			} else {
				axis := mscyCross3(prevTan, tan)
				if mscyLen3(axis) > 1e-9 {
					nVec = mscyNormalize3(axis)
				}
			}
			bVec = mscyNormalize3(mscyCross3(tan, nVec))
			prevTan = tan
		}

		rings[i] = make([][3]float64, segs)
		norms[i] = make([][3]float64, segs)
		r := rads[i]
		for s := 0; s < segs; s++ {
			ang := (float64(s) / float64(segs)) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mscyAdd3(mscyScale3(nVec, ca), mscyScale3(bVec, sa))
			norms[i][s] = dir
			rings[i][s] = mscyAdd3(pts[i], mscyScale3(dir, r))
		}
	}

	// Emit smooth-shaded side quads.
	for i := 0; i < nPts-1; i++ {
		v0 := float64(i) / float64(nPts-1)
		v1 := float64(i+1) / float64(nPts-1)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			ia := sub.addVertex(rings[i][s], norms[i][s], u0, v0)
			ib := sub.addVertex(rings[i][sn], norms[i][sn], u1, v0)
			ic := sub.addVertex(rings[i+1][sn], norms[i+1][sn], u1, v1)
			id := sub.addVertex(rings[i+1][s], norms[i+1][s], u0, v1)
			sub.indices = append(sub.indices, ia, ib, ic, ia, ic, id)
		}
	}

	if capStart {
		cNorm := mscyScale3(mscyNormalize3(mscySub3(pts[1], pts[0])), -1)
		cIdx := sub.addVertex(pts[0], cNorm, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			i0 := sub.addVertex(rings[0][sn], cNorm, 0.5, 0.5)
			i1 := sub.addVertex(rings[0][s], cNorm, 0.5, 0.5)
			sub.indices = append(sub.indices, cIdx, i0, i1)
		}
	}

	if capEnd {
		last := nPts - 1
		cNorm := mscyNormalize3(mscySub3(pts[last], pts[last-1]))
		cIdx := sub.addVertex(pts[last], cNorm, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			i0 := sub.addVertex(rings[last][s], cNorm, 0.5, 0.5)
			i1 := sub.addVertex(rings[last][sn], cNorm, 0.5, 0.5)
			sub.indices = append(sub.indices, cIdx, i0, i1)
		}
	}
}

func mscyAddBox(sub *mscySubmesh, center, half [3]float64) {
	x0, x1 := center[0]-half[0], center[0]+half[0]
	y0, y1 := center[1]-half[1], center[1]+half[1]
	z0, z1 := center[2]-half[2], center[2]+half[2]

	uv00 := [2]float64{0, 0}
	uv10 := [2]float64{1, 0}
	uv11 := [2]float64{1, 1}
	uv01 := [2]float64{0, 1}

	// +Z
	sub.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z
	sub.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
	// +X
	sub.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X
	sub.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y
	sub.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y
	sub.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
}

func mscyAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mscySub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mscyScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mscyLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0]*(1-t) + b[0]*t,
		a[1]*(1-t) + b[1]*t,
		a[2]*(1-t) + b[2]*t,
	}
}

func mscyDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mscyCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mscyLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mscyNormalize3(a [3]float64) [3]float64 {
	l := mscyLen3(a)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mscyHexRGBLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mscySRGBToLinear(float64(r) / 255.0),
		mscySRGBToLinear(float64(g) / 255.0),
		mscySRGBToLinear(float64(b) / 255.0),
	}
}

func mscySRGBToLinear(c float64) float64 {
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

func mscyVec4(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0}
}

type mscyRNG struct {
	state uint64
}

func mscyNewRNG(seed int64) *mscyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mscyRNG{state: s}
}

func (r *mscyRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mscyRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mscyIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mscyCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mscyCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mscyCleanZero(v[0]), mscyCleanZero(v[1]), mscyCleanZero(v[2])}
}

func mscyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshscythe-*.tmp")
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
