package meshk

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshkatanaCommand = &clikit.Command{
	Name:    "meshkatana",
	Summary: "Generate procedural Japanese katana, daisho stand, nodachi, tanto, cyberpunk thermal blade, and naginata GLBs",
	Define:  mktnKatanaDefine,
}

const (
	mktnDefaultPreset = "katana"
	mktnDefaultScale  = 1.0
	mktnDefaultCurve  = 1.0
	mktnDefaultSaya   = true
	mktnDefaultStand  = false
	mktnDefaultTsuba  = "round"
	mktnDefaultWrap   = "black"
	mktnDefaultSeed   = int64(1)
)

const (
	mktnMatBlade    = 0
	mktnMatHamon    = 1
	mktnMatFittings = 2
	mktnMatTsuba    = 3
	mktnMatSamegawa = 4
	mktnMatIto      = 5
	mktnMatSaya     = 6
	mktnMatStand    = 7
	mktnMatCount    = 8
)

type mktnOptions struct {
	Preset string
	Scale  float64
	Curve  float64
	Saya   bool
	Stand  bool
	Tsuba  string
	Wrap   string
	Seed   int64
}

type mktnKatanaResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Curve     float64    `json:"curve"`
	Saya      bool       `json:"saya"`
	Stand     bool       `json:"stand"`
	Tsuba     string     `json:"tsuba"`
	Wrap      string     `json:"wrap"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Bytes     int        `json:"bytes"`
}

func mktnKatanaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		curve   float64
		saya    bool
		stand   bool
		tsuba   string
		wrap    string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mktnDefaultPreset, "weapon `style`: katana, daisho, nodachi, tanto, cyber, or naginata")
	fs.Float64Var(&scale, "scale", mktnDefaultScale, "uniform `scale` factor (> 0)")
	fs.Float64Var(&curve, "curve", mktnDefaultCurve, "blade sori curvature `factor` (0..2)")
	fs.BoolVar(&saya, "saya", mktnDefaultSaya, "include lacquered saya scabbard or blade sheath")
	fs.BoolVar(&stand, "stand", mktnDefaultStand, "include horizontal katanakake display stand (default true for daisho)")
	fs.StringVar(&tsuba, "tsuba", mktnDefaultTsuba, "tsuba handguard `shape`: round, square, floral, or tactical")
	fs.StringVar(&wrap, "wrap", mktnDefaultWrap, "tsuka silk ito `wrap`: black, crimson, indigo, white, or cyber")
	fs.Int64Var(&seed, "seed", mktnDefaultSeed, "deterministic PRNG `seed` for blade and cord details")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh katana takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh katana needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "katana", "daisho", "nodachi", "tanto", "cyber", "naginata":
		default:
			return clikit.Usagef("-style must be katana, daisho, nodachi, tanto, cyber, or naginata, got %q", preset)
		}

		if !mktnIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !mktnIsFinite(curve) || curve < 0 || curve > 2 {
			return clikit.Usagef("-curve must be finite and in [0, 2], got %v", curve)
		}

		standExplicit := false
		tsubaExplicit := false
		wrapExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "stand":
				standExplicit = true
			case "tsuba":
				tsubaExplicit = true
			case "wrap":
				wrapExplicit = true
			}
		})

		if preset == "daisho" && !standExplicit {
			stand = true
		}
		if preset == "cyber" && !tsubaExplicit {
			tsuba = "tactical"
		}
		if preset == "cyber" && !wrapExplicit {
			wrap = "cyber"
		}

		tsuba = strings.ToLower(strings.TrimSpace(tsuba))
		switch tsuba {
		case "round", "square", "floral", "tactical":
		default:
			return clikit.Usagef("-tsuba must be round, square, floral, or tactical, got %q", tsuba)
		}

		wrap = strings.ToLower(strings.TrimSpace(wrap))
		switch wrap {
		case "black", "crimson", "indigo", "white", "cyber":
		default:
			return clikit.Usagef("-wrap must be black, crimson, indigo, white, or cyber, got %q", wrap)
		}

		opts := mktnOptions{
			Preset: preset,
			Scale:  scale,
			Curve:  curve,
			Saya:   saya,
			Stand:  stand,
			Tsuba:  tsuba,
			Wrap:   wrap,
			Seed:   seed,
		}

		doc, err := mktnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshkatana"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, tsuba=%s, wrap=%s, saya=%t, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Tsuba, doc.Wrap, doc.Saya, doc.Stand, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mktnSwordSpec struct {
	bladeLen    float64
	bladeWidth  float64
	bladeThick  float64
	soriMax     float64
	tsukaLen    float64
	habakiLen   float64
	tsubaRadius float64
	tsubaThick  float64
	wrapCount   int
	isCyber     bool
	isNaginata  bool
	isTanto     bool
	shaftLen    float64
}

type mktnAssembly struct {
	builders [mktnMatCount]mktnMeshBuilder
	rng      *rand.Rand
	opts     mktnOptions
}

func mktnBuildScene(opts mktnOptions) (*scenemodel.Built, mktnKatanaResult, error) {
	asm := &mktnAssembly{
		rng:  rand.New(rand.NewSource(opts.Seed*7919 + 104729)),
		opts: opts,
	}

	switch opts.Preset {
	case "katana":
		spec := mktnKatanaSpec()
		asm.buildSingleWeaponProp(spec)
	case "daisho":
		asm.buildDaishoProp()
	case "nodachi":
		spec := mktnNodachiSpec()
		asm.buildSingleWeaponProp(spec)
	case "tanto":
		spec := mktnTantoSpec()
		asm.buildSingleWeaponProp(spec)
	case "cyber":
		spec := mktnCyberSpec()
		asm.buildSingleWeaponProp(spec)
	case "naginata":
		spec := mktnNaginataSpec()
		asm.buildNaginataProp(spec)
	default:
		return nil, mktnKatanaResult{}, fmt.Errorf("gen mesh katana: unsupported style %q", opts.Preset)
	}

	// Apply uniform scale and ground cleanly on Y=0.
	minY := math.Inf(1)
	for i := range asm.builders {
		b := &asm.builders[i]
		for j := range b.positions {
			b.positions[j].X *= float32(opts.Scale)
			b.positions[j].Y *= float32(opts.Scale)
			b.positions[j].Z *= float32(opts.Scale)
			if y := float64(b.positions[j].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shiftY := float32(-minY)
		for i := range asm.builders {
			b := &asm.builders[i]
			for j := range b.positions {
				b.positions[j].Y += shiftY
			}
		}
	}

	mats := mktnMaterials(opts)
	parts := make([]scenemodel.Part, 0, mktnMatCount)
	matNames := make([]string, 0, mktnMatCount)
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i := range asm.builders {
		if len(asm.builders[i].indices) == 0 {
			continue
		}
		mesh := asm.builders[i].toMesh()
		for _, p := range mesh.Positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("katana")
	if err := root.AddChild(node); err != nil {
		return nil, mktnKatanaResult{}, fmt.Errorf("gen mesh katana: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"katana": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "katana",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mktnKatanaResult{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Curve:     opts.Curve,
		Saya:      opts.Saya,
		Stand:     opts.Stand,
		Tsuba:     opts.Tsuba,
		Wrap:      opts.Wrap,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mktnCleanVec3(bMin),
		BoundsMax: mktnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mktnWriteGLB(outPath string, opts mktnOptions) (mktnKatanaResult, error) {
	built, rep, err := mktnBuildScene(opts)
	if err != nil {
		return mktnKatanaResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mktnKatanaResult{}, fmt.Errorf("gen mesh katana: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mktnKatanaResult{}, fmt.Errorf("gen mesh katana: mkdir: %w", err)
	}
	if err := mktnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mktnKatanaResult{}, fmt.Errorf("gen mesh katana: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// Weapon specifications

func mktnKatanaSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    0.73,
		bladeWidth:  0.032,
		bladeThick:  0.0075,
		soriMax:     0.024,
		tsukaLen:    0.27,
		habakiLen:   0.028,
		tsubaRadius: 0.040,
		tsubaThick:  0.006,
		wrapCount:   11,
	}
}

func mktnWakizashiSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    0.50,
		bladeWidth:  0.029,
		bladeThick:  0.0068,
		soriMax:     0.017,
		tsukaLen:    0.19,
		habakiLen:   0.024,
		tsubaRadius: 0.035,
		tsubaThick:  0.0055,
		wrapCount:   8,
	}
}

func mktnNodachiSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    1.18,
		bladeWidth:  0.038,
		bladeThick:  0.009,
		soriMax:     0.044,
		tsukaLen:    0.45,
		habakiLen:   0.036,
		tsubaRadius: 0.048,
		tsubaThick:  0.0075,
		wrapCount:   17,
	}
}

func mktnTantoSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    0.26,
		bladeWidth:  0.027,
		bladeThick:  0.0065,
		soriMax:     0.005,
		tsukaLen:    0.13,
		habakiLen:   0.020,
		tsubaRadius: 0.023,
		tsubaThick:  0.005,
		wrapCount:   5,
		isTanto:     true,
	}
}

func mktnCyberSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    0.76,
		bladeWidth:  0.036,
		bladeThick:  0.0085,
		soriMax:     0.020,
		tsukaLen:    0.28,
		habakiLen:   0.032,
		tsubaRadius: 0.044,
		tsubaThick:  0.010,
		wrapCount:   10,
		isCyber:     true,
	}
}

func mktnNaginataSpec() mktnSwordSpec {
	return mktnSwordSpec{
		bladeLen:    0.52,
		bladeWidth:  0.042,
		bladeThick:  0.0085,
		soriMax:     0.048,
		tsukaLen:    0.0,
		habakiLen:   0.032,
		tsubaRadius: 0.030,
		tsubaThick:  0.006,
		wrapCount:   0,
		isNaginata:  true,
		shaftLen:    1.48,
	}
}

// High-level prop layouts

func (a *mktnAssembly) buildSingleWeaponProp(spec mktnSwordSpec) {
	totalLen := spec.tsukaLen + spec.bladeLen
	// Center horizontally so tsuba sits slightly left of X=0 and blade extends to +X.
	baseX := -totalLen*0.5 + spec.tsukaLen

	if a.opts.Stand {
		tiers := 1
		if a.opts.Saya {
			tiers = 2
		}
		standWidth := math.Max(0.24, math.Min(0.56, totalLen*0.44))
		tierYs := a.buildKatanakakeStand(standWidth, tiers, spec.isTanto)
		topY := tierYs[len(tierYs)-1] + spec.bladeWidth*0.42
		a.buildSword(spec, [3]float64{baseX, topY, 0})
		if a.opts.Saya {
			sayaY := tierYs[0] + spec.bladeWidth*0.52
			a.buildSaya(spec, [3]float64{baseX, sayaY, 0})
		}
		return
	}

	// Grounded horizontal display pose (edge up).
	a.buildSword(spec, [3]float64{baseX, 0.05, 0})
	if a.opts.Saya {
		zOffset := math.Max(0.085, spec.tsubaRadius*2.3)
		a.buildSaya(spec, [3]float64{baseX, 0.05, zOffset})
	}
}

func (a *mktnAssembly) buildDaishoProp() {
	katana := mktnKatanaSpec()
	wakizashi := mktnWakizashiSpec()

	kBaseX := -(katana.tsukaLen+katana.bladeLen)*0.5 + katana.tsukaLen
	wBaseX := -(wakizashi.tsukaLen+wakizashi.bladeLen)*0.5 + wakizashi.tsukaLen

	if a.opts.Stand {
		tierYs := a.buildKatanakakeStand(0.44, 2, false)
		// Traditional daisho arrangement: katana on top tier, wakizashi on lower tier.
		a.buildSword(katana, [3]float64{kBaseX, tierYs[1] + katana.bladeWidth*0.42, 0})
		a.buildSword(wakizashi, [3]float64{wBaseX, tierYs[0] + wakizashi.bladeWidth*0.42, 0})
		if a.opts.Saya {
			// Place matched lacquered sayas cleanly in front of the stand base.
			a.buildSaya(katana, [3]float64{kBaseX, 0.025, 0.13})
			a.buildSaya(wakizashi, [3]float64{wBaseX, 0.025, 0.21})
		}
		return
	}

	// Without stand: lay katana and wakizashi parallel with optional sayas.
	a.buildSword(katana, [3]float64{kBaseX, 0.05, -0.06})
	a.buildSword(wakizashi, [3]float64{wBaseX, 0.05, 0.06})
	if a.opts.Saya {
		a.buildSaya(katana, [3]float64{kBaseX, 0.05, -0.15})
		a.buildSaya(wakizashi, [3]float64{wBaseX, 0.05, 0.15})
	}
}

func (a *mktnAssembly) buildNaginataProp(spec mktnSwordSpec) {
	totalLen := spec.shaftLen + spec.bladeLen
	baseX := -totalLen*0.5 + spec.shaftLen

	if a.opts.Stand {
		tierYs := a.buildKatanakakeStand(0.72, 1, false)
		yPos := tierYs[0] + spec.bladeWidth*0.38
		a.buildNaginata(spec, [3]float64{baseX, yPos, 0})
		if a.opts.Saya {
			a.buildSaya(spec, [3]float64{baseX, 0.025, 0.14})
		}
		return
	}

	a.buildNaginata(spec, [3]float64{baseX, 0.05, 0})
	if a.opts.Saya {
		a.buildSaya(spec, [3]float64{baseX, 0.05, 0.11})
	}
}

// Sword builder (origin is at the front face of the tsuba; blade goes +X, tsuka goes -X, edge faces +Y).

func (a *mktnAssembly) buildSword(spec mktnSwordSpec, origin [3]float64) {
	a.buildBlade(spec, origin)
	a.buildHabakiAndSeppa(spec, origin)
	a.buildTsuba(spec, origin)
	a.buildTsuka(spec, origin)
}

func (a *mktnAssembly) buildNaginata(spec mktnSwordSpec, origin [3]float64) {
	a.buildBlade(spec, origin)
	a.buildHabakiAndSeppa(spec, origin)
	a.buildTsuba(spec, origin)
	a.buildNaginataShaft(spec, origin)
}

func (a *mktnAssembly) soriY(spec mktnSwordSpec, t float64) float64 {
	if t <= 0 {
		return 0
	}
	exp := 1.85
	if spec.isNaginata {
		exp = 2.15
	}
	return spec.soriMax * a.opts.Curve * math.Pow(t, exp)
}

func (a *mktnAssembly) buildBlade(spec mktnSwordSpec, origin [3]float64) {
	const stations = 20
	bladeRings := make([][][3]float64, 0, stations)
	hamonRings := make([][][3]float64, 0, stations)

	// Deterministic subtle hamon wave phase.
	wavePhase := a.rng.Float64() * math.Pi * 2.0

	yokoteT := 0.90
	if spec.isTanto {
		yokoteT = 0.84
	} else if spec.isNaginata {
		yokoteT = 0.86
	}

	for i := 0; i < stations; i++ {
		t := float64(i) / float64(stations) * yokoteT
		x := origin[0] + spec.habakiLen*0.75 + t*(spec.bladeLen-spec.habakiLen*0.75)
		cy := origin[1] + a.soriY(spec, t)
		cz := origin[2]

		// Width and thickness taper along blade length.
		var wScale, thScale float64
		if spec.isNaginata {
			// Naginata widens gracefully near the belly before tapering to the tip.
			belly := 0.24 * math.Sin(math.Pow(t/yokoteT, 1.35)*math.Pi)
			wScale = 0.72 + 0.32*(t/yokoteT) + belly
			thScale = 1.0 - 0.30*(t/yokoteT)
		} else {
			wScale = 1.0 - 0.24*(t/yokoteT)
			thScale = 1.0 - 0.28*(t/yokoteT)
		}
		w := spec.bladeWidth * wScale
		halfT := spec.bladeThick * 0.5 * thScale

		// Shinogi-zukuri hexagonal profile: edge at +Y (ha), spine at -Y (mune).
		haY := cy + w*0.52
		shinogiY := cy - w*0.18
		muneShoulderY := cy - w*0.44
		muneCrestY := cy - w*0.48
		muneHalfT := halfT * 0.72

		// 6-point cross-section (CCW around +X looking from +X -> -X).
		ring := [][3]float64{
			{x, haY, cz},
			{x, shinogiY, cz + halfT},
			{x, muneShoulderY, cz + muneHalfT},
			{x, muneCrestY, cz},
			{x, muneShoulderY, cz - muneHalfT},
			{x, shinogiY, cz - halfT},
		}
		bladeRings = append(bladeRings, ring)

		// Hamon / cutting edge strip hugging the ha edge.
		hamonDepth := w * (0.20 + 0.03*math.Sin(t*18.0+wavePhase))
		if spec.isCyber {
			hamonDepth = w * 0.16
		}
		hamonBackY := haY - hamonDepth
		hamonHalfT := halfT * 0.42
		if spec.isCyber {
			hamonHalfT = halfT * 0.52
		}
		hamonRing := [][3]float64{
			{x, haY + 0.0005, cz},
			{x, hamonBackY, cz + hamonHalfT},
			{x, hamonBackY - 0.001, cz},
			{x, hamonBackY, cz - hamonHalfT},
		}
		hamonRings = append(hamonRings, hamonRing)
	}

	// Kissaki tip transition ring (halfway from yokote to apex) for curved fukura edge.
	midT := yokoteT + (1.0-yokoteT)*0.55
	midX := origin[0] + spec.habakiLen*0.75 + midT*(spec.bladeLen-spec.habakiLen*0.75)
	midY := origin[1] + a.soriY(spec, midT)
	midW := spec.bladeWidth * 0.48
	if spec.isNaginata {
		midW = spec.bladeWidth * 0.56
	}
	midHalfT := spec.bladeThick * 0.24
	kissakiRing := [][3]float64{
		{midX, midY + midW*0.45, origin[2]},
		{midX, midY - midW*0.12, origin[2] + midHalfT},
		{midX, midY - midW*0.36, origin[2] + midHalfT*0.65},
		{midX, midY - midW*0.40, origin[2]},
		{midX, midY - midW*0.36, origin[2] - midHalfT*0.65},
		{midX, midY - midW*0.12, origin[2] - midHalfT},
	}
	bladeRings = append(bladeRings, kissakiRing)

	hamonKissaki := [][3]float64{
		{midX, midY + midW*0.45 + 0.0004, origin[2]},
		{midX, midY + midW*0.18, origin[2] + midHalfT*0.45},
		{midX, midY + midW*0.14, origin[2]},
		{midX, midY + midW*0.18, origin[2] - midHalfT*0.45},
	}
	hamonRings = append(hamonRings, hamonKissaki)

	// Kissaki apex point.
	tipX := origin[0] + spec.bladeLen
	tipY := origin[1] + a.soriY(spec, 1.0) - spec.bladeWidth*0.16
	apex := [3]float64{tipX, tipY, origin[2]}
	hamonApex := [3]float64{tipX + 0.0006, tipY + 0.0004, origin[2]}

	a.builders[mktnMatBlade].addLoftToApex(bladeRings, apex, true)
	a.builders[mktnMatHamon].addLoftToApex(hamonRings, hamonApex, true)

	// Cyber preset gets an extra glowing spine channel and vent ribs along the blade back.
	if spec.isCyber {
		const vents = 6
		for i := 0; i < vents; i++ {
			t := 0.14 + float64(i)*0.11
			vx := origin[0] + spec.habakiLen + t*(spec.bladeLen-spec.habakiLen)
			vy := origin[1] + a.soriY(spec, t) - spec.bladeWidth*0.43
			a.builders[mktnMatHamon].addBox(vx, vy, origin[2], 0.036, 0.0032, spec.bladeThick*0.62)
		}
	}
}

func (a *mktnAssembly) buildHabakiAndSeppa(spec mktnSwordSpec, origin [3]float64) {
	// Tapered hexagonal brass habaki blade collar.
	x0 := origin[0] + spec.tsubaThick*0.5 + 0.003
	x1 := origin[0] + spec.habakiLen
	w0 := spec.bladeWidth * 0.56
	w1 := spec.bladeWidth * 0.51
	t0 := spec.bladeThick * 0.85
	t1 := spec.bladeThick * 0.68

	ring0 := [][3]float64{
		{x0, origin[1] + w0, origin[2]},
		{x0, origin[1] + w0*0.35, origin[2] + t0},
		{x0, origin[1] - w0*0.82, origin[2] + t0*0.82},
		{x0, origin[1] - w0*0.92, origin[2]},
		{x0, origin[1] - w0*0.82, origin[2] - t0*0.82},
		{x0, origin[1] + w0*0.35, origin[2] - t0},
	}
	ring1 := [][3]float64{
		{x1, origin[1] + w1, origin[2]},
		{x1, origin[1] + w1*0.35, origin[2] + t1},
		{x1, origin[1] - w1*0.82, origin[2] + t1*0.82},
		{x1, origin[1] - w1*0.92, origin[2]},
		{x1, origin[1] - w1*0.82, origin[2] - t1*0.82},
		{x1, origin[1] + w1*0.35, origin[2] - t1},
	}
	a.builders[mktnMatFittings].addLoft([][][3]float64{ring0, ring1}, true, true)

	// Twin oval seppa spacer washers flanking the tsuba.
	seppaRy := spec.bladeWidth * 0.68
	seppaRz := spec.bladeThick * 1.45
	seppaThick := 0.0024
	for _, dir := range []float64{-1, 1} {
		sx0 := origin[0] + dir*(spec.tsubaThick*0.5)
		sx1 := origin[0] + dir*(spec.tsubaThick*0.5+seppaThick)
		if sx0 > sx1 {
			sx0, sx1 = sx1, sx0
		}
		rA := mktnEllipseRingX(sx0, origin[1], origin[2], seppaRy, seppaRz, 14)
		rB := mktnEllipseRingX(sx1, origin[1], origin[2], seppaRy, seppaRz, 14)
		a.builders[mktnMatFittings].addLoft([][][3]float64{rA, rB}, true, true)
	}
}

func (a *mktnAssembly) buildTsuba(spec mktnSwordSpec, origin [3]float64) {
	rx := spec.tsubaThick * 0.5
	ry := spec.tsubaRadius
	rz := spec.tsubaRadius * 0.88
	x0 := origin[0] - rx
	x1 := origin[0] + rx

	switch a.opts.Tsuba {
	case "square":
		// Chamfered kaku-gata square guard with raised outer lip.
		inner := mktnChamferSquareRingX(x0, origin[1], origin[2], ry*0.92, rz*0.92, 0.24)
		outer0 := mktnChamferSquareRingX(x0-0.001, origin[1], origin[2], ry, rz, 0.24)
		outer1 := mktnChamferSquareRingX(x1+0.001, origin[1], origin[2], ry, rz, 0.24)
		inner1 := mktnChamferSquareRingX(x1, origin[1], origin[2], ry*0.92, rz*0.92, 0.24)
		a.builders[mktnMatTsuba].addLoft([][][3]float64{inner, outer0, outer1, inner1}, true, true)

		// Brass rim inlay accents on the four corners.
		a.builders[mktnMatFittings].addBox(origin[0], origin[1]+ry*0.78, origin[2], spec.tsubaThick*1.12, 0.004, rz*0.65)
		a.builders[mktnMatFittings].addBox(origin[0], origin[1]-ry*0.78, origin[2], spec.tsubaThick*1.12, 0.004, rz*0.65)

	case "floral":
		// Mokko-gata four-lobed floral samurai tsuba.
		const segs = 32
		rot := (a.rng.Float64() - 0.5) * 0.12
		r0 := mktnFloralRingX(x0, origin[1], origin[2], ry*0.94, rz*0.94, segs, rot)
		rM0 := mktnFloralRingX(x0-0.0012, origin[1], origin[2], ry*1.04, rz*1.04, segs, rot)
		rM1 := mktnFloralRingX(x1+0.0012, origin[1], origin[2], ry*1.04, rz*1.04, segs, rot)
		r1 := mktnFloralRingX(x1, origin[1], origin[2], ry*0.94, rz*0.94, segs, rot)
		a.builders[mktnMatTsuba].addLoft([][][3]float64{r0, rM0, rM1, r1}, true, true)

		// Decorative brass petal bosses around the tsuba face.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25 + rot
			by := origin[1] + math.Sin(ang)*ry*0.58
			bz := origin[2] + math.Cos(ang)*rz*0.58
			a.builders[mktnMatFittings].addBox(origin[0], by, bz, spec.tsubaThick*1.25, 0.006, 0.006)
		}

	case "tactical":
		// Angular faceted cyberpunk tactical guard with forward blade-catcher fins.
		ring0 := mktnTacticalGuardRingX(x0, origin[1], origin[2], ry, rz)
		ring1 := mktnTacticalGuardRingX(x1, origin[1], origin[2], ry, rz)
		a.builders[mktnMatTsuba].addLoft([][][3]float64{ring0, ring1}, true, true)

		// Forward angled cheek plates hugging the habaki.
		a.builders[mktnMatTsuba].addBox(origin[0]+spec.habakiLen*0.55, origin[1]+ry*0.32, origin[2]+rz*0.38, spec.habakiLen*0.9, 0.012, 0.006)
		a.builders[mktnMatTsuba].addBox(origin[0]+spec.habakiLen*0.55, origin[1]+ry*0.32, origin[2]-rz*0.38, spec.habakiLen*0.9, 0.012, 0.006)

		// Emissive status strip on tactical guard edge.
		a.builders[mktnMatHamon].addBox(origin[0], origin[1]+ry*0.98, origin[2], spec.tsubaThick*0.75, 0.004, rz*0.42)
		a.builders[mktnMatHamon].addBox(origin[0], origin[1]-ry*0.88, origin[2], spec.tsubaThick*0.75, 0.004, rz*0.36)

	default:
		// Classic maru-gata round/oval iron tsuba with raised outer mimi rim.
		const segs = 24
		r0 := mktnEllipseRingX(x0, origin[1], origin[2], ry*0.92, rz*0.92, segs)
		rM0 := mktnEllipseRingX(x0-0.001, origin[1], origin[2], ry, rz, segs)
		rM1 := mktnEllipseRingX(x1+0.001, origin[1], origin[2], ry, rz, segs)
		r1 := mktnEllipseRingX(x1, origin[1], origin[2], ry*0.92, rz*0.92, segs)
		a.builders[mktnMatTsuba].addLoft([][][3]float64{r0, rM0, rM1, r1}, true, true)

		// Twin decorative hitsu-ana rim accents on left and right sides.
		for _, side := range []float64{-1, 1} {
			a.builders[mktnMatFittings].addBox(origin[0], origin[1], origin[2]+side*rz*0.58, spec.tsubaThick*1.2, ry*0.36, 0.0045)
		}
	}
}

func (a *mktnAssembly) buildTsuka(spec mktnSwordSpec, origin [3]float64) {
	if spec.tsukaLen <= 0 {
		return
	}
	fuchiLen := 0.016
	kashiraLen := 0.018
	if spec.isTanto {
		fuchiLen = 0.012
		kashiraLen = 0.014
	}
	gripStartX := origin[0] - spec.tsubaThick*0.5 - 0.003
	gripEndX := gripStartX - spec.tsukaLen
	gripRy := spec.bladeWidth * 0.52
	gripRz := spec.bladeThick * 1.48

	// Slight ergonomic curve continuing the sori gently along the hilt.
	tsukaY := func(u float64) float64 {
		return origin[1] + spec.soriMax*0.18*a.opts.Curve*u*u
	}

	// Fuchi brass collar next to tsuba.
	fuchiRings := [][][3]float64{
		mktnEllipseRingX(gripStartX, tsukaY(0), origin[2], gripRy*1.06, gripRz*1.08, 14),
		mktnEllipseRingX(gripStartX-fuchiLen, tsukaY(fuchiLen/spec.tsukaLen), origin[2], gripRy*1.04, gripRz*1.05, 14),
	}
	a.builders[mktnMatFittings].addLoft(fuchiRings, true, true)

	// Underlying samegawa ray-skin core.
	coreStart := gripStartX - fuchiLen*0.85
	coreEnd := gripEndX + kashiraLen*0.85
	const coreSegs = 8
	coreRings := make([][][3]float64, 0, coreSegs+1)
	for i := 0; i <= coreSegs; i++ {
		u := float64(i) / float64(coreSegs)
		x := coreStart + u*(coreEnd-coreStart)
		// Subtle waist taper in the middle of the tsuka (rikko profile).
		waist := 1.0 - 0.06*math.Sin(u*math.Pi)
		coreRings = append(coreRings, mktnEllipseRingX(x, tsukaY(u), origin[2], gripRy*waist, gripRz*waist, 14))
	}
	a.builders[mktnMatSamegawa].addLoft(coreRings, true, true)

	// Diamond-wrapped silk ito bands (tsuka-maki) with raised alternating ribs.
	wrapSpan := coreStart - coreEnd
	wraps := spec.wrapCount
	if wraps < 3 {
		wraps = 3
	}
	step := wrapSpan / float64(wraps)
	for i := 0; i < wraps; i++ {
		u0 := (float64(i) + 0.12) / float64(wraps)
		uM := (float64(i) + 0.50) / float64(wraps)
		u1 := (float64(i) + 0.88) / float64(wraps)
		x0 := coreStart - float64(i)*step - step*0.12
		xM := coreStart - float64(i)*step - step*0.50
		x1 := coreStart - float64(i)*step - step*0.88

		waist := 1.0 - 0.06*math.Sin(uM*math.Pi)
		// Top and bottom ito straps slightly proud of the samegawa, creating classic diamond windows on the sides.
		rA := mktnItoBandRingX(x0, tsukaY(u0), origin[2], gripRy*waist*1.08, gripRz*waist*1.06)
		rB := mktnItoBandRingX(xM, tsukaY(uM), origin[2], gripRy*waist*1.14, gripRz*waist*1.12)
		rC := mktnItoBandRingX(x1, tsukaY(u1), origin[2], gripRy*waist*1.08, gripRz*waist*1.06)
		a.builders[mktnMatIto].addLoft([][][3]float64{rA, rB, rC}, true, true)
	}

	// Twin brass menuki ornaments tucked under the grip wrap (offset along traditional omote/ura positions).
	if !spec.isCyber {
		m1U := 0.32
		m2U := 0.62
		m1X := coreStart - wrapSpan*m1U
		m2X := coreStart - wrapSpan*m2U
		a.builders[mktnMatFittings].addBox(m1X, tsukaY(m1U), origin[2]+gripRz*1.06, 0.022, 0.008, 0.0035)
		a.builders[mktnMatFittings].addBox(m2X, tsukaY(m2U), origin[2]-gripRz*1.06, 0.022, 0.008, 0.0035)
	}

	// Kashira pommel cap at the butt of the hilt.
	kStart := gripEndX + kashiraLen
	kRings := [][][3]float64{
		mktnEllipseRingX(kStart, tsukaY(0.95), origin[2], gripRy*1.06, gripRz*1.08, 14),
		mktnEllipseRingX(gripEndX+kashiraLen*0.35, tsukaY(1.0), origin[2], gripRy*1.02, gripRz*1.04, 14),
		mktnEllipseRingX(gripEndX, tsukaY(1.02), origin[2], gripRy*0.76, gripRz*0.76, 14),
	}
	a.builders[mktnMatFittings].addLoft(kRings, true, true)

	// Cyber preset gets an angular pommel lanyard ring with emissive indicator.
	if spec.isCyber {
		a.builders[mktnMatTsuba].addBox(gripEndX-0.012, tsukaY(1.02), origin[2], 0.018, gripRy*1.3, gripRz*0.9)
		a.builders[mktnMatHamon].addBox(gripEndX-0.020, tsukaY(1.02), origin[2], 0.004, gripRy*0.9, gripRz*0.5)
	}
}

func (a *mktnAssembly) buildNaginataShaft(spec mktnSwordSpec, origin [3]float64) {
	shaftStartX := origin[0] - spec.tsubaThick*0.5 - 0.003
	shaftEndX := shaftStartX - spec.shaftLen
	ry := 0.017
	rz := 0.013

	// Lacquered oval hardwood shaft.
	const segs = 12
	shaftRings := make([][][3]float64, 0, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		x := shaftStartX + u*(shaftEndX-shaftStartX)
		taper := 1.0 - 0.10*u
		shaftRings = append(shaftRings, mktnEllipseRingX(x, origin[1], origin[2], ry*taper, rz*taper, 14))
	}
	a.builders[mktnMatSaya].addLoft(shaftRings, true, true)

	// Decorative silk grip wrap section near the upper shaft.
	wrapStart := shaftStartX - 0.05
	for i := 0; i < 8; i++ {
		wx := wrapStart - float64(i)*0.028
		rA := mktnEllipseRingX(wx, origin[1], origin[2], ry*1.08, rz*1.08, 14)
		rB := mktnEllipseRingX(wx-0.018, origin[1], origin[2], ry*1.08, rz*1.08, 14)
		a.builders[mktnMatIto].addLoft([][][3]float64{rA, rB}, true, true)
	}

	// Reinforcing brass metal rings (semegane) along the hardwood shaft.
	ringPositions := []float64{0.02, 0.20, 0.42, 0.68, 0.90}
	for _, u := range ringPositions {
		rx := shaftStartX + u*(shaftEndX-shaftStartX)
		taper := 1.0 - 0.10*u
		rA := mktnEllipseRingX(rx+0.012, origin[1], origin[2], ry*taper*1.12, rz*taper*1.12, 14)
		rB := mktnEllipseRingX(rx-0.012, origin[1], origin[2], ry*taper*1.12, rz*taper*1.12, 14)
		a.builders[mktnMatFittings].addLoft([][][3]float64{rA, rB}, true, true)
	}

	// Ishizuki brass butt-cap spear shoe at the bottom end of the shaft.
	shoeRings := [][][3]float64{
		mktnEllipseRingX(shaftEndX+0.02, origin[1], origin[2], ry*0.98, rz*0.98, 14),
		mktnEllipseRingX(shaftEndX-0.025, origin[1], origin[2], ry*1.12, rz*1.12, 14),
		mktnEllipseRingX(shaftEndX-0.055, origin[1], origin[2], ry*0.35, rz*0.35, 14),
	}
	a.builders[mktnMatFittings].addLoft(shoeRings, true, true)
}

// Lacquered Saya scabbard + Kojiri endcap + Kurigata knob + Sageo silk cord

func (a *mktnAssembly) buildSaya(spec mktnSwordSpec, origin [3]float64) {
	const stations = 18
	sayaLen := spec.bladeLen + 0.022
	startX := origin[0] + spec.tsubaThick*0.5
	sayaRings := make([][][3]float64, 0, stations+1)

	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations)
		x := startX + t*sayaLen
		cy := origin[1] + a.soriY(spec, math.Min(1.0, t))
		var wScale float64
		if spec.isNaginata {
			wScale = 0.85 + 0.30*math.Sin(math.Pow(t, 1.3)*math.Pi)
		} else {
			wScale = 1.0 - 0.14*t
		}
		ry := spec.bladeWidth * 0.64 * wScale
		rz := spec.bladeThick * 1.65 * (1.0 - 0.10*t)
		sayaRings = append(sayaRings, mktnEllipseRingX(x, cy, origin[2], ry, rz, 14))
	}
	a.builders[mktnMatSaya].addLoft(sayaRings, true, true)

	// Koiguchi mouth collar ring at scabbard opening.
	rMouth0 := mktnEllipseRingX(startX-0.002, origin[1], origin[2], spec.bladeWidth*0.68, spec.bladeThick*1.75, 14)
	rMouth1 := mktnEllipseRingX(startX+0.016, origin[1], origin[2], spec.bladeWidth*0.67, spec.bladeThick*1.72, 14)
	a.builders[mktnMatFittings].addLoft([][][3]float64{rMouth0, rMouth1}, true, true)

	// Kojiri brass endcap at tip of scabbard.
	tipX := startX + sayaLen
	tipY := origin[1] + a.soriY(spec, 1.0)
	tipRy := spec.bladeWidth * 0.56
	tipRz := spec.bladeThick * 1.50
	kojiriRings := [][][3]float64{
		mktnEllipseRingX(tipX-0.024, tipY, origin[2], tipRy*1.04, tipRz*1.04, 14),
		mktnEllipseRingX(tipX+0.004, tipY, origin[2], tipRy*0.94, tipRz*0.94, 14),
		mktnEllipseRingX(tipX+0.014, tipY, origin[2], tipRy*0.52, tipRz*0.52, 14),
	}
	a.builders[mktnMatFittings].addLoft(kojiriRings, true, true)

	// Kurigata cord knob + wrapped sageo silk cord on traditional and tanto sayas.
	if !spec.isNaginata {
		kT := 0.22
		kX := startX + kT*sayaLen
		kY := origin[1] + a.soriY(spec, kT)
		kRy := spec.bladeWidth * 0.65
		kRz := spec.bladeThick * 1.68

		// Kurigata knob on side.
		a.builders[mktnMatFittings].addBox(kX, kY, origin[2]+kRz+0.006, 0.026, 0.012, 0.014)

		// Coiled sageo silk cord wrapped neatly around the upper saya.
		for c := 0; c < 4; c++ {
			cx := kX + 0.024 + float64(c)*0.012
			cT := (cx - startX) / sayaLen
			cY := origin[1] + a.soriY(spec, cT)
			rA := mktnEllipseRingX(cx, cY, origin[2], kRy*1.09, kRz*1.12, 14)
			rB := mktnEllipseRingX(cx+0.008, cY, origin[2], kRy*1.09, kRz*1.12, 14)
			a.builders[mktnMatIto].addLoft([][][3]float64{rA, rB}, true, true)
		}
	}

	// Cyber sheath gets an emissive lock indicator near the mouth.
	if spec.isCyber {
		a.builders[mktnMatHamon].addBox(startX+0.045, origin[1]+spec.bladeWidth*0.64, origin[2], 0.042, 0.004, 0.008)
	}
}

// Horizontal Katanakake display stand (1-tier or 2-tier lacquered wooden rack)

func (a *mktnAssembly) buildKatanakakeStand(width float64, tiers int, compact bool) []float64 {
	if tiers < 1 {
		tiers = 1
	}
	baseDepth := 0.17
	footThick := 0.022
	postThick := 0.020
	postWidth := 0.032
	if compact {
		baseDepth = 0.12
		footThick = 0.016
		postThick = 0.015
		postWidth = 0.024
	}

	tierSpacing := 0.115
	firstTierY := 0.145
	if compact {
		tierSpacing = 0.085
		firstTierY = 0.10
	}
	topPostY := firstTierY + float64(tiers-1)*tierSpacing + 0.032

	halfW := width * 0.5

	// Twin flared horizontal base feet (left and right).
	for _, side := range []float64{-1, 1} {
		px := side * halfW
		// Main foot runner.
		a.builders[mktnMatStand].addBox(px, footThick*0.5, 0, postWidth*1.45, footThick, baseDepth)
		// Slightly stepped upper foot plinth.
		a.builders[mktnMatStand].addBox(px, footThick+0.008, 0, postWidth*1.2, 0.016, baseDepth*0.76)

		// Vertical side post rising from foot to top cradle.
		postH := topPostY - footThick
		a.builders[mktnMatStand].addBox(px, footThick+postH*0.5, 0, postThick, postH, postWidth)

		// Brass end-cap trims on feet.
		a.builders[mktnMatFittings].addBox(px, footThick*0.5, baseDepth*0.5+0.002, postWidth*1.48, footThick*0.7, 0.004)
		a.builders[mktnMatFittings].addBox(px, footThick*0.5, -baseDepth*0.5-0.002, postWidth*1.48, footThick*0.7, 0.004)
	}

	// Horizontal lower spreader bar + decorative center apron panel.
	a.builders[mktnMatStand].addBox(0, footThick+0.032, 0, width, 0.024, 0.018)
	if tiers >= 2 {
		a.builders[mktnMatStand].addBox(0, firstTierY-0.042, 0, width-postThick, 0.032, 0.012)
		// Brass mon crest medallion on the center apron.
		a.builders[mktnMatFittings].addBox(0, firstTierY-0.042, 0.008, 0.026, 0.026, 0.004)
	}

	// Build notched U-cradle brackets at each tier on both posts.
	tierYs := make([]float64, tiers)
	for t := 0; t < tiers; t++ {
		ty := firstTierY + float64(t)*tierSpacing
		tierYs[t] = ty
		for _, side := range []float64{-1, 1} {
			px := side * halfW
			// Saddle bottom + front/rear U-cradle horns.
			a.builders[mktnMatStand].addBox(px, ty-0.008, 0, postThick*1.15, 0.016, postWidth*1.45)
			a.builders[mktnMatStand].addBox(px, ty+0.010, postWidth*0.62, postThick*1.15, 0.024, 0.010)
			a.builders[mktnMatStand].addBox(px, ty+0.010, -postWidth*0.62, postThick*1.15, 0.024, 0.010)
			// Felt/brass cradle cushion strip.
			a.builders[mktnMatFittings].addBox(px, ty+0.001, 0, postThick*1.2, 0.004, postWidth*0.9)
		}
	}

	return tierYs
}

// Materials

func mktnMaterials(opts mktnOptions) [mktnMatCount]scenemodel.Material {
	isCyber := opts.Preset == "cyber"

	bladeColor := mktnRGB(0.84, 0.86, 0.89)
	bladeMetal := float32(0.95)
	bladeRough := float32(0.18)
	if isCyber {
		bladeColor = mktnRGB(0.24, 0.27, 0.31)
		bladeMetal = 0.90
		bladeRough = 0.25
	}

	hamonMat := scenemodel.Material{
		Name:      "hamon_edge",
		BaseColor: mktnRGB(0.94, 0.96, 0.98),
		Metallic:  0.96,
		Roughness: 0.12,
	}
	if isCyber {
		emColor := math3d.Vec3{X: 0.12, Y: 0.92, Z: 1.0}
		if opts.Wrap == "crimson" {
			emColor = math3d.Vec3{X: 1.0, Y: 0.18, Z: 0.32}
		} else if opts.Wrap == "indigo" {
			emColor = math3d.Vec3{X: 0.36, Y: 0.45, Z: 1.0}
		}
		hamonMat = scenemodel.Material{
			Name:      "hamon_edge",
			BaseColor: math3d.Vec4{X: emColor.X, Y: emColor.Y, Z: emColor.Z, W: 1.0},
			Metallic:  0.10,
			Roughness: 0.15,
			Emissive:  emColor,
		}
	}

	fittingsColor := mktnRGB(0.82, 0.65, 0.24)
	fittingsRough := float32(0.26)
	if isCyber {
		fittingsColor = mktnRGB(0.45, 0.49, 0.55)
		fittingsRough = 0.28
	}

	tsubaColor := mktnRGB(0.16, 0.15, 0.14)
	tsubaRough := float32(0.36)
	if isCyber {
		tsubaColor = mktnRGB(0.14, 0.16, 0.20)
		tsubaRough = 0.32
	}

	samegawaColor := mktnRGB(0.86, 0.83, 0.74)
	if isCyber {
		samegawaColor = mktnRGB(0.14, 0.15, 0.18)
	}

	var itoColor math3d.Vec4
	switch opts.Wrap {
	case "crimson":
		itoColor = mktnRGB(0.48, 0.07, 0.09)
	case "indigo":
		itoColor = mktnRGB(0.08, 0.15, 0.30)
	case "white":
		itoColor = mktnRGB(0.84, 0.82, 0.77)
	case "cyber":
		itoColor = mktnRGB(0.11, 0.14, 0.20)
	default:
		itoColor = mktnRGB(0.09, 0.09, 0.10)
	}

	sayaColor := mktnRGB(0.05, 0.04, 0.045)
	sayaRough := float32(0.14)
	sayaMetal := float32(0.08)
	if opts.Wrap == "crimson" && !isCyber {
		sayaColor = mktnRGB(0.20, 0.03, 0.04)
	} else if opts.Preset == "naginata" {
		sayaColor = mktnRGB(0.16, 0.07, 0.04)
		sayaRough = 0.24
	} else if isCyber {
		sayaColor = mktnRGB(0.12, 0.14, 0.17)
		sayaRough = 0.38
		sayaMetal = 0.22
	}

	return [mktnMatCount]scenemodel.Material{
		mktnMatBlade: {
			Name:      "blade_steel",
			BaseColor: bladeColor,
			Metallic:  bladeMetal,
			Roughness: bladeRough,
		},
		mktnMatHamon: hamonMat,
		mktnMatFittings: {
			Name:        "fittings_brass",
			DoubleSided: true,
			BaseColor:   fittingsColor,
			Metallic:    0.90,
			Roughness:   fittingsRough,
		},
		mktnMatTsuba: {
			Name:      "tsuba_guard",
			BaseColor: tsubaColor,
			Metallic:  0.85,
			Roughness: tsubaRough,
		},
		mktnMatSamegawa: {
			Name:      "samegawa_rayskin",
			BaseColor: samegawaColor,
			Metallic:  0.04,
			Roughness: 0.68,
		},
		mktnMatIto: {
			Name:      "ito_wrap",
			BaseColor: itoColor,
			Metallic:  0.02,
			Roughness: 0.84,
		},
		mktnMatSaya: {
			Name:      "saya_lacquer",
			BaseColor: sayaColor,
			Metallic:  sayaMetal,
			Roughness: sayaRough,
		},
		mktnMatStand: {
			Name:      "stand_lacquer",
			BaseColor: mktnRGB(0.06, 0.045, 0.04),
			Metallic:  0.06,
			Roughness: 0.20,
		},
	}
}

func mktnRGB(r, g, b float32) math3d.Vec4 {
	return math3d.Vec4{X: r, Y: g, Z: b, W: 1.0}
}

// Ring generators (cross-sections in YZ plane at given X)

func mktnEllipseRingX(x, cy, cz, ry, rz float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ring[i] = [3]float64{
			x,
			cy + math.Cos(ang)*ry,
			cz + math.Sin(ang)*rz,
		}
	}
	return ring
}

func mktnItoBandRingX(x, cy, cz, ry, rz float64) [][3]float64 {
	// 12-point ring that hugs top/bottom tightly and pinches slightly at the mid-sides for diamond wrap relief.
	const segs = 12
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		pinch := 1.0 - 0.07*math.Abs(math.Sin(ang))
		ring[i] = [3]float64{
			x,
			cy + math.Cos(ang)*ry,
			cz + math.Sin(ang)*rz*pinch,
		}
	}
	return ring
}

func mktnChamferSquareRingX(x, cy, cz, ry, rz, chamfer float64) [][3]float64 {
	c := 1.0 - chamfer
	pts := [][2]float64{
		{1, c},
		{c, 1},
		{-c, 1},
		{-1, c},
		{-1, -c},
		{-c, -1},
		{c, -1},
		{1, -c},
	}
	ring := make([][3]float64, len(pts))
	for i, p := range pts {
		ring[i] = [3]float64{x, cy + p[0]*ry, cz + p[1]*rz}
	}
	return ring
}

func mktnFloralRingX(x, cy, cz, ry, rz float64, segs int, rot float64) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i)/float64(segs)*2.0*math.Pi + rot
		lobe := 0.88 + 0.14*math.Cos(4.0*(ang-rot))
		ring[i] = [3]float64{
			x,
			cy + math.Cos(ang)*ry*lobe,
			cz + math.Sin(ang)*rz*lobe,
		}
	}
	return ring
}

func mktnTacticalGuardRingX(x, cy, cz, ry, rz float64) [][3]float64 {
	// Asymmetric angular cyberpunk guard profile (longer upper edge guard, beveled lower chin).
	pts := [][2]float64{
		{1.15, 0.28},
		{0.78, 0.88},
		{0.15, 1.05},
		{-0.62, 0.82},
		{-0.95, 0.32},
		{-0.95, -0.32},
		{-0.62, -0.82},
		{0.15, -1.05},
		{0.78, -0.88},
		{1.15, -0.28},
	}
	ring := make([][3]float64, len(pts))
	for i, p := range pts {
		ring[i] = [3]float64{x, cy + p[0]*ry, cz + p[1]*rz}
	}
	return ring
}

// Low-level mesh builder

type mktnMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mktnMeshBuilder) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := mktnSub(p1, p0)
	e2 := mktnSub(p2, p0)
	n := mktnCross(e1, e2)
	nl := mktnLen(n)
	if nl < 1e-12 {
		return
	}
	inv := 1.0 / nl
	nv := math3d.Vec3{X: float32(n[0] * inv), Y: float32(n[1] * inv), Z: float32(n[2] * inv)}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.normals = append(b.normals, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mktnMeshBuilder) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	b.addTri(p0, p1, p2, uv0, uv1, uv2)
	b.addTri(p0, p2, p3, uv0, uv2, uv3)
}

// mktnRingCenter returns the mean of the ring's points.
func mktnRingCenter(ring [][3]float64) (c [3]float64) {
	for _, p := range ring {
		c[0] += p[0] / float64(len(ring))
		c[1] += p[1] / float64(len(ring))
		c[2] += p[2] / float64(len(ring))
	}
	return c
}

// mktnRunsAlong reports whether ring turns counter-clockwise seen from the end of a loft that runs from it to the point end. The hilts are lofted towards -X and the blades towards +X from the same rings, so the loft's faces have to follow.
func mktnRunsAlong(ring [][3]float64, end [3]float64) bool {
	c := mktnRingCenter(ring)
	var n [3]float64
	for i, p := range ring {
		m := mktnCross(mktnSub(p, c), mktnSub(ring[(i+1)%len(ring)], c))
		n[0], n[1], n[2] = n[0]+m[0], n[1]+m[1], n[2]+m[2]
	}
	d := mktnSub(end, c)
	return n[0]*d[0]+n[1]*d[1]+n[2]*d[2] > 0
}

func (b *mktnMeshBuilder) addLoft(rings [][][3]float64, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	last := rings[len(rings)-1]
	along := mktnRunsAlong(rings[0], mktnRingCenter(last))
	for r := 0; r < len(rings)-1; r++ {
		v0 := float64(r) / float64(len(rings)-1)
		v1 := float64(r+1) / float64(len(rings)-1)
		for i := 0; i < nSeg; i++ {
			next := (i + 1) % nSeg
			u0 := float64(i) / float64(nSeg)
			u1 := float64(i+1) / float64(nSeg)
			if along {
				b.addQuad(
					rings[r][i], rings[r][next], rings[r+1][next], rings[r+1][i],
					[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
				)
				continue
			}
			b.addQuad(
				rings[r][i], rings[r+1][i], rings[r+1][next], rings[r][next],
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0},
			)
		}
	}
	if capStart {
		b.addCap(rings[0], !along)
	}
	if capEnd {
		b.addCap(last, along)
	}
}

func (b *mktnMeshBuilder) addLoftToApex(rings [][][3]float64, apex [3]float64, capStart bool) {
	if len(rings) == 0 || len(rings[0]) < 3 {
		return
	}
	along := mktnRunsAlong(rings[0], apex)
	if len(rings) >= 2 {
		b.addLoft(rings, capStart, false)
	} else if capStart {
		b.addCap(rings[0], !along)
	}
	last := rings[len(rings)-1]
	nSeg := len(last)
	for i := 0; i < nSeg; i++ {
		next := (i + 1) % nSeg
		u0 := float64(i) / float64(nSeg)
		u1 := float64(i+1) / float64(nSeg)
		if along {
			b.addTri(
				last[i], last[next], apex,
				[2]float64{u0, 0.95}, [2]float64{u1, 0.95}, [2]float64{(u0 + u1) * 0.5, 1.0},
			)
			continue
		}
		b.addTri(
			last[i], apex, last[next],
			[2]float64{u0, 0.95}, [2]float64{(u0 + u1) * 0.5, 1.0}, [2]float64{u1, 0.95},
		)
	}
}

func (b *mktnMeshBuilder) addCap(ring [][3]float64, reverse bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	var c [3]float64
	for _, p := range ring {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1.0 / float64(n)
	c[0] *= inv
	c[1] *= inv
	c[2] *= inv
	uvC := [2]float64{0.5, 0.5}

	for i := 0; i < n; i++ {
		next := (i + 1) % n
		ang0 := float64(i) / float64(n) * 2.0 * math.Pi
		ang1 := float64(next) / float64(n) * 2.0 * math.Pi
		uv0 := [2]float64{0.5 + 0.5*math.Cos(ang0), 0.5 + 0.5*math.Sin(ang0)}
		uv1 := [2]float64{0.5 + 0.5*math.Cos(ang1), 0.5 + 0.5*math.Sin(ang1)}
		if reverse {
			b.addTri(c, ring[i], ring[next], uvC, uv0, uv1)
		} else {
			b.addTri(c, ring[next], ring[i], uvC, uv1, uv0)
		}
	}
}

func (b *mktnMeshBuilder) addBox(cx, cy, cz, sx, sy, sz float64) {
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5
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

func (b *mktnMeshBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

// Math and file helpers

func mktnSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mktnCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mktnLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mktnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mktnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mktnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mktnCleanZero(v[0]), mktnCleanZero(v[1]), mktnCleanZero(v[2])}
}

func mktnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshkatana-*.tmp")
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
