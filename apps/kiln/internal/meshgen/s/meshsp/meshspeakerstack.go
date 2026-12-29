package meshsp

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mspsDefaultPreset = "guitar"
	mspsDefaultScale  = 1.0
	mspsDefaultCabs   = 2
	mspsDefaultGrille = true
	mspsDefaultLit    = true
	mspsDefaultColor  = "black"
	mspsDefaultSeed   = int64(1)

	mspsMinCabs = 1
	mspsMaxCabs = 4
)

var MeshspeakerstackCommand = &clikit.Command{
	Name:    "meshspeakerstack",
	Summary: "Generate procedural guitar amp full-stack, concert PA line-array, reggae sound system, studio monitor, stage wedge, and boombox GLBs",
	Define:  mspsDefine,
}

type mspsResult struct {
	clikit.Result
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Cabs      int        `json:"cabs"`
	Grille    bool       `json:"grille"`
	Lit       bool       `json:"lit"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mspsOptions struct {
	preset string
	scale  float64
	cabs   int
	grille bool
	lit    bool
	color  string
	seed   int64
}

func mspsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		cabs    int
		grille  bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mspsDefaultPreset, "speaker stack `style`: guitar, festival, reggae, studio, wedge, or boombox; boombox stands on stacked crates, and kiln gen mesh radio -style boombox makes one alone")
	fs.Float64Var(&scale, "scale", mspsDefaultScale, "uniform world `scale` multiplier (> 0)")
	fs.IntVar(&cabs, "cabs", mspsDefaultCabs, "number of stacked speaker `cabinets` or units (1..4)")
	fs.BoolVar(&grille, "grille", mspsDefaultGrille, "include protective mesh grilles (false exposes woofer cones)")
	fs.BoolVar(&lit, "lit", mspsDefaultLit, "include glowing power, status, and clip LEDs")
	fs.StringVar(&color, "color", mspsDefaultColor, "cabinet finish `color`: black, tweed, red, wood, or chrome")
	fs.Int64Var(&seed, "seed", mspsDefaultSeed, "deterministic PRNG `seed` for cable routing and subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh speakerstack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh speakerstack needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "guitar", "festival", "reggae", "studio", "wedge", "boombox":
		default:
			return clikit.Usagef("-style must be guitar, festival, reggae, studio, wedge, or boombox, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if cabs < mspsMinCabs || cabs > mspsMaxCabs {
			return clikit.Usagef("-cabs must be in [%d, %d], got %d", mspsMinCabs, mspsMaxCabs, cabs)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "black", "tweed", "red", "wood", "chrome":
		default:
			return clikit.Usagef("-color must be black, tweed, red, wood, or chrome, got %q", color)
		}

		opts := mspsOptions{
			preset: preset,
			scale:  scale,
			cabs:   cabs,
			grille: grille,
			lit:    lit,
			color:  color,
			seed:   seed,
		}

		rep, err := mspsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspsResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshspeakerstack"},
			Output:    rep.Output,
			Preset:    rep.Preset,
			Scale:     rep.Scale,
			Cabs:      rep.Cabs,
			Grille:    rep.Grille,
			Lit:       rep.Lit,
			Color:     rep.Color,
			Seed:      rep.Seed,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			Submeshes: rep.Submeshes,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, cabs=%d, grille=%t, lit=%t, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Cabs, rep.Grille, rep.Lit, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mspsPalette struct {
	cabinetColor [3]float64
	cabinetRough float32
	cabinetMetal float32

	grilleColor [3]float64
	grilleRough float32
	grilleMetal float32

	coneColor [3]float64
	coneRough float32
	coneMetal float32

	brassColor [3]float64
	brassRough float32
	brassMetal float32

	chromeColor [3]float64
	chromeRough float32
	chromeMetal float32

	accentColor [3]float64
	accentRough float32
	accentMetal float32

	ledColor    [3]float64
	ledEmissive math3d.Vec3
}

func mspsResolvePalette(colorName, preset string, lit bool) mspsPalette {
	p := mspsPalette{
		cabinetColor: mspsMustHex("#1c1d20"),
		cabinetRough: 0.72,
		cabinetMetal: 0.06,

		grilleColor: mspsMustHex("#252422"),
		grilleRough: 0.84,
		grilleMetal: 0.14,

		coneColor: mspsMustHex("#17181b"),
		coneRough: 0.56,
		coneMetal: 0.08,

		brassColor: mspsMustHex("#d4a843"),
		brassRough: 0.24,
		brassMetal: 0.88,

		chromeColor: mspsMustHex("#d6dce2"),
		chromeRough: 0.16,
		chromeMetal: 0.94,

		accentColor: mspsMustHex("#2c2e33"),
		accentRough: 0.68,
		accentMetal: 0.08,

		ledColor: mspsMustHex("#3a1214"),
	}

	switch colorName {
	case "tweed":
		p.cabinetColor = mspsMustHex("#c8a15a")
		p.cabinetRough = 0.86
		p.cabinetMetal = 0.02
		p.grilleColor = mspsMustHex("#5c4430")
		p.grilleRough = 0.88
		p.grilleMetal = 0.04
		p.accentColor = mspsMustHex("#dfd4ba")
	case "red":
		p.cabinetColor = mspsMustHex("#7e1820")
		p.cabinetRough = 0.66
		p.cabinetMetal = 0.06
		p.grilleColor = mspsMustHex("#221e1d")
		p.accentColor = mspsMustHex("#e6dec8")
	case "wood":
		p.cabinetColor = mspsMustHex("#9a6b3e")
		p.cabinetRough = 0.78
		p.cabinetMetal = 0.02
		p.grilleColor = mspsMustHex("#26221e")
		p.accentColor = mspsMustHex("#3e2b1a")
	case "chrome":
		p.cabinetColor = mspsMustHex("#adb5bd")
		p.cabinetRough = 0.26
		p.cabinetMetal = 0.86
		p.grilleColor = mspsMustHex("#2b3036")
		p.grilleRough = 0.36
		p.grilleMetal = 0.78
		p.accentColor = mspsMustHex("#1e2126")
	default:
		// black tolex / matte acoustic cabinet
		if preset == "guitar" {
			p.accentColor = mspsMustHex("#e4e1d8") // crisp white piping
		}
	}

	switch preset {
	case "festival", "wedge":
		p.grilleRough = 0.42
		p.grilleMetal = 0.65
	case "reggae":
		if colorName == "black" {
			// Classic Jamaican sound system plywood trim accent while keeping black shell if requested.
			p.brassColor = mspsMustHex("#c88a3c")
			p.brassRough = 0.65
			p.brassMetal = 0.12
		}
	case "studio":
		// Signature yellow kevlar woofer cones for nearfield studio reference monitors.
		p.coneColor = mspsMustHex("#d9a91c")
		p.coneRough = 0.48
		p.coneMetal = 0.08
	case "boombox":
		p.grilleRough = 0.34
		p.grilleMetal = 0.72
	}

	if lit {
		switch preset {
		case "festival":
			p.ledColor = mspsMustHex("#26e068")
			p.ledEmissive = math3d.Vec3{X: 0.15, Y: 1.85, Z: 0.35}
		case "studio":
			p.ledColor = mspsMustHex("#38b6ff")
			p.ledEmissive = math3d.Vec3{X: 0.18, Y: 1.15, Z: 2.0}
		case "boombox":
			p.ledColor = mspsMustHex("#ff5a1f")
			p.ledEmissive = math3d.Vec3{X: 2.1, Y: 0.55, Z: 0.12}
		default:
			// Classic glowing red amp power jewel / clip LED.
			p.ledColor = mspsMustHex("#ff2424")
			p.ledEmissive = math3d.Vec3{X: 2.2, Y: 0.18, Z: 0.14}
		}
	}

	return p
}

type mspsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mspsBuckets struct {
	cabinet *mspsSubmesh
	grille  *mspsSubmesh
	cone    *mspsSubmesh
	brass   *mspsSubmesh
	chrome  *mspsSubmesh
	accent  *mspsSubmesh
	led     *mspsSubmesh
}

func mspsBuild(opts mspsOptions) (*scenemodel.Built, mspsResult, error) {
	b := &mspsBuckets{
		cabinet: &mspsSubmesh{},
		grille:  &mspsSubmesh{},
		cone:    &mspsSubmesh{},
		brass:   &mspsSubmesh{},
		chrome:  &mspsSubmesh{},
		accent:  &mspsSubmesh{},
		led:     &mspsSubmesh{},
	}
	rng := mspsNewRNG(opts.seed)

	switch opts.preset {
	case "guitar":
		mspsBuildGuitar(opts, rng, b)
	case "festival":
		mspsBuildFestival(opts, rng, b)
	case "reggae":
		mspsBuildReggae(opts, rng, b)
	case "studio":
		mspsBuildStudio(opts, rng, b)
	case "wedge":
		mspsBuildWedge(opts, rng, b)
	case "boombox":
		mspsBuildBoombox(opts, rng, b)
	default:
		return nil, mspsResult{}, fmt.Errorf("gen mesh speakerstack: unsupported style %q", opts.preset)
	}

	// Scale uniformly and ground lowest vertex cleanly on Y = 0.
	mspsScaleAndGround(b, opts.scale)

	pal := mspsResolvePalette(opts.color, opts.preset, opts.lit)

	type mspsMatSpec struct {
		sub       *mspsSubmesh
		name      string
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	specs := []mspsMatSpec{
		{sub: b.cabinet, name: "speakerstack_cabinet", color: pal.cabinetColor, roughness: pal.cabinetRough, metallic: pal.cabinetMetal},
		{sub: b.grille, name: "speakerstack_grille", color: pal.grilleColor, roughness: pal.grilleRough, metallic: pal.grilleMetal},
		{sub: b.cone, name: "speakerstack_cone", color: pal.coneColor, roughness: pal.coneRough, metallic: pal.coneMetal},
		{sub: b.brass, name: "speakerstack_brass", color: pal.brassColor, roughness: pal.brassRough, metallic: pal.brassMetal},
		{sub: b.chrome, name: "speakerstack_chrome", color: pal.chromeColor, roughness: pal.chromeRough, metallic: pal.chromeMetal},
		{sub: b.accent, name: "speakerstack_accent", color: pal.accentColor, roughness: pal.accentRough, metallic: pal.accentMetal},
		{sub: b.led, name: "speakerstack_led", color: pal.ledColor, roughness: 0.14, metallic: 0.05, emissive: pal.ledEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: sp.name,
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.roughness,
				Metallic:  sp.metallic,
				Emissive:  sp.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("speakerstack")
	if err := root.AddChild(node); err != nil {
		return nil, mspsResult{}, fmt.Errorf("gen mesh speakerstack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"speakerstack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "speakerstack",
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

	rep := mspsResult{
		Preset:    opts.preset,
		Scale:     opts.scale,
		Cabs:      opts.cabs,
		Grille:    opts.grille,
		Lit:       opts.lit,
		Color:     opts.color,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mspsCleanVec3(bMin),
		BoundsMax: mspsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspsWriteGLB(outPath string, opts mspsOptions) (mspsResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspsResult{}, errors.New("gen mesh speakerstack: output path is required")
	}

	built, rep, err := mspsBuild(opts)
	if err != nil {
		return mspsResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspsResult{}, fmt.Errorf("gen mesh speakerstack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspsResult{}, fmt.Errorf("gen mesh speakerstack: mkdir: %w", err)
	}
	if err := mspsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspsResult{}, fmt.Errorf("gen mesh speakerstack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: Guitar Amp Full-Stack (British rock 4x12 cabinets + tube amp head)
// -----------------------------------------------------------------------------

func mspsBuildGuitar(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	const (
		cabW = 0.76
		cabH = 0.75
		cabD = 0.36
	)

	// Rubber caster feet beneath bottom cabinet.
	footH := 0.032
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (cabW*0.5 - 0.07)
			fz := sz * (cabD*0.5 - 0.06)
			mspsAddCylinder(b.accent, mspsVec3{fx, 0, fz}, mspsVec3{fx, footH, fz}, 0.024, 0.028, 12, true, true)
		}
	}

	curY := footH
	// Lower straight 4x12 cabinets (cabs-1 straight cabs, topped by 1 angled cab).
	for i := 0; i < opts.cabs-1; i++ {
		jitterX := (rng.float64() - 0.5) * 0.008
		jitterZ := (rng.float64() - 0.5) * 0.006
		center := mspsVec3{jitterX, curY + cabH*0.5, jitterZ}

		mspsAddGuitarStraightCab(b, center, cabW, cabH, cabD, opts.grille)
		curY += cabH + 0.004
	}

	// Top angled 4x12 cabinet (lower half vertical, upper half slanted backward ~11 degrees).
	topJitterX := (rng.float64() - 0.5) * 0.006
	mspsAddGuitarAngledCab(b, mspsVec3{topJitterX, curY, 0}, cabW, cabH, cabD, opts.grille)
	curY += cabH

	// Iconic British tube amp head sitting on top of the angled cabinet.
	headW := 0.72
	headH := 0.28
	headD := 0.25
	headFootH := 0.016
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := topJitterX + sx*(headW*0.5-0.06)
			fz := -0.02 + sz*(headD*0.5-0.04)
			mspsAddCylinder(b.accent, mspsVec3{fx, curY, fz}, mspsVec3{fx, curY + headFootH, fz}, 0.018, 0.02, 10, true, true)
		}
	}
	headY := curY + headFootH
	headCenter := mspsVec3{topJitterX, headY + headH*0.5, -0.02}
	mspsAddBox(b.cabinet, headCenter, mspsVec3{headW, headH, headD})
	mspsAddCornerProtectors(b.chrome, headCenter, mspsVec3{headW, headH, headD}, 0.026)

	// Top strap carry handle on the amp head.
	handleY := headY + headH
	mspsAddBox(b.chrome, mspsVec3{topJitterX - 0.11, handleY + 0.008, -0.02}, mspsVec3{0.036, 0.016, 0.032})
	mspsAddBox(b.chrome, mspsVec3{topJitterX + 0.11, handleY + 0.008, -0.02}, mspsVec3{0.036, 0.016, 0.032})
	mspsAddBox(b.accent, mspsVec3{topJitterX, handleY + 0.022, -0.02}, mspsVec3{0.20, 0.014, 0.026})

	// Upper vent grille panel on amp head front & white piping border.
	frontZ := headCenter.z + headD*0.5
	mspsAddBox(b.grille, mspsVec3{topJitterX, headY + headH*0.66, frontZ + 0.003}, mspsVec3{headW - 0.07, headH * 0.42, 0.008})
	mspsAddFrontPiping(b.accent, mspsVec3{topJitterX, headY + headH*0.5, frontZ + 0.006}, headW-0.05, headH-0.04, 0.009)
	// Script nameplate logo bar on amp head.
	mspsAddBox(b.brass, mspsVec3{topJitterX, headY + headH*0.68, frontZ + 0.011}, mspsVec3{0.18, 0.028, 0.008})

	// Brushed brass control faceplate along the lower front of the amp head.
	plateH := 0.088
	plateY := headY + 0.068
	mspsAddBox(b.brass, mspsVec3{topJitterX, plateY, frontZ + 0.006}, mspsVec3{headW - 0.07, plateH, 0.01})

	// Glowing red rocker power switch + standby toggle on left side of faceplate.
	swX := topJitterX - headW*0.37
	mspsAddBox(b.chrome, mspsVec3{swX, plateY, frontZ + 0.014}, mspsVec3{0.032, 0.040, 0.010})
	mspsAddBox(b.led, mspsVec3{swX, plateY, frontZ + 0.021}, mspsVec3{0.022, 0.028, 0.012})
	// Standby switch + jewel pilot indicator.
	mspsAddBox(b.chrome, mspsVec3{swX + 0.046, plateY, frontZ + 0.014}, mspsVec3{0.024, 0.036, 0.010})
	mspsAddCylinder(b.led, mspsVec3{swX + 0.088, plateY, frontZ + 0.011}, mspsVec3{swX + 0.088, plateY, frontZ + 0.024}, 0.009, 0.007, 10, true, true)

	// 7 rotary control knobs across the brass faceplate.
	knobStart := topJitterX - 0.14
	knobSpacing := 0.052
	for k := 0; k < 7; k++ {
		kx := knobStart + float64(k)*knobSpacing
		mspsAddCylinder(b.accent, mspsVec3{kx, plateY, frontZ + 0.010}, mspsVec3{kx, plateY, frontZ + 0.028}, 0.015, 0.013, 12, true, true)
		mspsAddCylinder(b.brass, mspsVec3{kx, plateY, frontZ + 0.027}, mspsVec3{kx, plateY, frontZ + 0.031}, 0.011, 0.010, 12, true, true)
	}

	// Four 1/4-inch chrome input jacks on the right side of the faceplate.
	jackX0 := topJitterX + headW*0.32
	for r := 0; r < 2; r++ {
		for c := 0; c < 2; c++ {
			jx := jackX0 + float64(c)*0.032
			jy := plateY + (float64(r)-0.5)*0.030
			mspsAddCylinder(b.chrome, mspsVec3{jx, jy, frontZ + 0.010}, mspsVec3{jx, jy, frontZ + 0.020}, 0.008, 0.007, 10, true, true)
		}
	}

	// Plugged-in 1/4-inch chrome jack and coiled guitar cable resting on the floor to the right.
	plugPos := mspsVec3{jackX0, plateY - 0.015, frontZ + 0.020}
	mspsAddCylinder(b.chrome, plugPos, mspsVec3{plugPos.x, plugPos.y, plugPos.z + 0.042}, 0.007, 0.006, 10, true, true)
	cablePts := mspsBuildGuitarCablePath(plugPos, cabW*0.5+0.24, rng)
	mspsAddTubePath(b.accent, cablePts, 0.0065, 8)
}

func mspsAddGuitarStraightCab(b *mspsBuckets, center mspsVec3, w, h, d float64, withGrille bool) {
	mspsAddBox(b.cabinet, center, mspsVec3{w, h, d})
	mspsAddCornerProtectors(b.chrome, center, mspsVec3{w, h, d}, 0.032)
	mspsAddCarryHandle(b, mspsVec3{center.x - w*0.5, center.y, center.z}, -1, 0.14, 0.11)
	mspsAddCarryHandle(b, mspsVec3{center.x + w*0.5, center.y, center.z}, 1, 0.14, 0.11)

	frontZ := center.z + d*0.5
	mspsAddFrontPiping(b.accent, mspsVec3{center.x, center.y, frontZ + 0.004}, w-0.055, h-0.055, 0.010)

	// 4x12 woofer layout (2x2 grid).
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			dc := mspsVec3{center.x + sx*0.165, center.y + sy*0.165, frontZ + 0.002}
			mspsAddSpeakerDriver(b, dc, mspsVec3{0, 0, 1}, 0.142, 18, false)
		}
	}
	if withGrille {
		mspsAddGrilleMesh(b.grille, mspsVec3{center.x, center.y, frontZ + 0.012}, w-0.075, h-0.075, 0.008, 0.085, 0, 0, 0)
	}
}

func mspsAddGuitarAngledCab(b *mspsBuckets, base mspsVec3, w, h, d float64, withGrille bool) {
	lowerH := h * 0.48
	upperH := h - lowerH
	topD := d * 0.78
	shiftZ := -(d - topD) * 0.5

	// Lower straight half.
	lowCenter := mspsVec3{base.x, base.y + lowerH*0.5, base.z}
	mspsAddBox(b.cabinet, lowCenter, mspsVec3{w, lowerH, d})

	// Upper slanted-front half.
	mspsAddSlantedBox(b.cabinet, mspsVec3{base.x, base.y + lowerH, base.z}, w, d, w, topD, upperH, shiftZ)

	// Side handles & corners.
	mspsAddCarryHandle(b, mspsVec3{base.x - w*0.5, base.y + h*0.46, base.z}, -1, 0.14, 0.11)
	mspsAddCarryHandle(b, mspsVec3{base.x + w*0.5, base.y + h*0.46, base.z}, 1, 0.14, 0.11)
	mspsAddCornerProtectors(b.chrome, mspsVec3{base.x, base.y + lowerH*0.5, base.z}, mspsVec3{w, lowerH, d}, 0.030)
	// Top corners on slanted top face.
	topY := base.y + h
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := base.x + sx*(w*0.5-0.014)
			cz := base.z + shiftZ + sz*(topD*0.5-0.014)
			mspsAddBox(b.chrome, mspsVec3{cx, topY - 0.014, cz}, mspsVec3{0.032, 0.032, 0.032})
		}
	}

	// Lower 2 speakers facing forward.
	frontZ := base.z + d*0.5
	for _, sx := range []float64{-1, 1} {
		dc := mspsVec3{base.x + sx*0.165, base.y + lowerH*0.5, frontZ + 0.002}
		mspsAddSpeakerDriver(b, dc, mspsVec3{0, 0, 1}, 0.142, 18, false)
	}
	if withGrille {
		mspsAddGrilleMesh(b.grille, mspsVec3{base.x, base.y + lowerH*0.5, frontZ + 0.012}, w-0.075, lowerH-0.04, 0.008, 0.085, 0, 0, 0)
	}

	// Upper 2 speakers tilted backward along the slanted baffle.
	dz := d - topD
	slantAngle := math.Atan2(dz, upperH) // positive angle tilts top back around X
	upperMidY := base.y + lowerH + upperH*0.5
	upperFrontZ := base.z + d*0.5 - dz*0.5
	slantNorm := mspsNorm(mspsVec3{0, math.Sin(slantAngle), math.Cos(slantAngle)})
	for _, sx := range []float64{-1, 1} {
		dc := mspsVec3{base.x + sx*0.165, upperMidY, upperFrontZ + 0.002}
		mspsAddSpeakerDriver(b, dc, slantNorm, 0.142, 18, false)
	}
	if withGrille {
		slantLen := math.Hypot(upperH, dz)
		mspsAddGrilleMesh(b.grille, mspsVec3{base.x, upperMidY, upperFrontZ + 0.012}, w-0.075, slantLen-0.04, 0.008, 0.085, -slantAngle, 0, 0)
	}

	// Brass script logo bar on upper slanted front.
	mspsAddOrientedBox(b.brass, mspsVec3{base.x, upperMidY + 0.12, upperFrontZ + 0.018}, mspsVec3{0.20, 0.030, 0.009}, -slantAngle, 0, 0)
	// Piping strip separating lower and upper baffles.
	mspsAddBox(b.accent, mspsVec3{base.x, base.y + lowerH, frontZ + 0.008}, mspsVec3{w - 0.06, 0.012, 0.012})
}

func mspsBuildGuitarCablePath(plug mspsVec3, sideX float64, rng *mspsRNG) []mspsVec3 {
	pts := []mspsVec3{
		{plug.x, plug.y, plug.z + 0.040},
		{plug.x + 0.08, plug.y - 0.08, plug.z + 0.09},
		{sideX + 0.04, plug.y * 0.65, plug.z + 0.05},
		{sideX + 0.09, plug.y * 0.30, 0.12},
		{sideX + 0.06, 0.04, 0.16},
	}
	// Add a coiled loop resting cleanly on the floor beside the amp stack.
	coilCX := sideX + 0.18
	coilCZ := 0.08 + (rng.float64()-0.5)*0.04
	coilR := 0.13
	const steps = 28
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * 2.0 * math.Pi * 2.2
		r := coilR * (1.0 - 0.18*t)
		y := 0.008 + 0.008*t
		pts = append(pts, mspsVec3{
			coilCX + math.Cos(ang)*r,
			y,
			coilCZ + math.Sin(ang)*r,
		})
	}
	return pts
}

// -----------------------------------------------------------------------------
// Preset 2: Festival Concert PA Stack (Twin 18" subs + curved line-array tower)
// -----------------------------------------------------------------------------

func mspsBuildFestival(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	// Twin massive ported 18-inch floor subwoofers side-by-side.
	subW := 0.78
	subH := 0.64
	subD := 0.86
	gap := 0.03
	skidH := 0.035

	for _, side := range []float64{-1, 1} {
		cx := side * (subW*0.5 + gap*0.5)
		// Heavy rubber floor skids.
		mspsAddBox(b.accent, mspsVec3{cx - subW*0.36, skidH * 0.5, 0}, mspsVec3{0.08, skidH, subD - 0.08})
		mspsAddBox(b.accent, mspsVec3{cx + subW*0.36, skidH * 0.5, 0}, mspsVec3{0.08, skidH, subD - 0.08})

		sc := mspsVec3{cx, skidH + subH*0.5, 0}
		mspsAddBox(b.cabinet, sc, mspsVec3{subW, subH, subD})
		mspsAddCornerProtectors(b.chrome, sc, mspsVec3{subW, subH, subD}, 0.038)
		mspsAddCarryHandle(b, mspsVec3{cx + side*subW*0.5, sc.y, 0}, side, 0.18, 0.12)

		// Front bass-reflex port slot at bottom of each sub.
		frontZ := subD * 0.5
		mspsAddBox(b.accent, mspsVec3{cx, skidH + 0.08, frontZ - 0.01}, mspsVec3{subW - 0.14, 0.075, 0.05})
		// Massive 18-inch subwoofer driver.
		mspsAddSpeakerDriver(b, mspsVec3{cx, skidH + subH*0.58, frontZ + 0.002}, mspsVec3{0, 0, 1}, 0.225, 22, false)
		if opts.grille {
			mspsAddGrilleMesh(b.grille, mspsVec3{cx, skidH + subH*0.54, frontZ + 0.014}, subW-0.08, subH-0.14, 0.010, 0.075, 0, 0, 0)
		}
		// Status/clip LED bar on sub upper corner.
		mspsAddBox(b.led, mspsVec3{cx + side*(subW*0.38), skidH + subH - 0.05, frontZ + 0.016}, mspsVec3{0.024, 0.012, 0.012})
	}

	// Steel ground-stack rigging bumper frame on top of the twin subwoofers.
	rigBaseY := skidH + subH
	frameW := 1.18
	frameD := 0.68
	mspsAddBox(b.chrome, mspsVec3{0, rigBaseY + 0.025, 0}, mspsVec3{frameW, 0.05, 0.08})
	mspsAddBox(b.chrome, mspsVec3{0, rigBaseY + 0.025, frameD * 0.42}, mspsVec3{frameW, 0.04, 0.05})
	mspsAddBox(b.chrome, mspsVec3{0, rigBaseY + 0.025, -frameD * 0.42}, mspsVec3{frameW, 0.04, 0.05})
	for _, sx := range []float64{-1, 1} {
		mspsAddBox(b.chrome, mspsVec3{sx * (frameW*0.5 - 0.03), rigBaseY + 0.025, 0}, mspsVec3{0.06, 0.05, frameD})
	}

	// Curved line-array mid/high cabinets stacked above the rigging frame.
	arrW := 1.08
	arrH := 0.34
	arrD := 0.54
	curY := rigBaseY + 0.06
	curZ := 0.0
	for i := 0; i < opts.cabs; i++ {
		// Progressive J-array splay tilt upward from bottom to top.
		tilt := -0.04 + float64(i)*0.075 + (rng.float64()-0.5)*0.01
		cabCenter := mspsVec3{0, curY + arrH*0.5, curZ}
		mspsAddOrientedBox(b.cabinet, cabCenter, mspsVec3{arrW, arrH, arrD}, tilt, 0, 0)

		// Side articulated metal rigging plates and quick-release locking pins.
		for _, sx := range []float64{-1, 1} {
			rx := sx * (arrW*0.5 + 0.016)
			mspsAddOrientedBox(b.chrome, mspsVec3{rx, cabCenter.y, cabCenter.z + 0.14}, mspsVec3{0.024, arrH + 0.04, 0.055}, tilt, 0, 0)
			mspsAddOrientedBox(b.chrome, mspsVec3{rx, cabCenter.y, cabCenter.z - 0.16}, mspsVec3{0.024, arrH + 0.04, 0.055}, tilt, 0, 0)
			// Locking pin heads.
			mspsAddCylinder(b.brass, mspsVec3{rx, cabCenter.y, cabCenter.z + 0.14}, mspsVec3{rx + sx*0.028, cabCenter.y, cabCenter.z + 0.14}, 0.010, 0.010, 8, true, true)
		}

		// Front drivers: dual 10-inch woofers flanking a central vertical waveguide horn.
		fNorm := mspsNorm(mspsVec3{0, -math.Sin(tilt), math.Cos(tilt)})
		fCenter := mspsAdd(cabCenter, mspsScale(fNorm, arrD*0.5+0.002))
		for _, sx := range []float64{-1, 1} {
			dc := mspsVec3{sx * 0.31, fCenter.y, fCenter.z}
			mspsAddSpeakerDriver(b, dc, fNorm, 0.125, 16, false)
		}
		// Central high-frequency ribbon/waveguide throat.
		mspsAddOrientedBox(b.brass, fCenter, mspsVec3{0.11, arrH * 0.72, 0.024}, tilt, 0, 0)
		if opts.grille {
			gPos := mspsAdd(cabCenter, mspsScale(fNorm, arrD*0.5+0.012))
			mspsAddGrilleMesh(b.grille, gPos, arrW-0.08, arrH-0.05, 0.010, 0.070, tilt, 0, 0)
		}

		// Telemetry LED strip on right side of line-array element.
		ledPos := mspsAdd(cabCenter, mspsScale(fNorm, arrD*0.5+0.018))
		mspsAddOrientedBox(b.led, mspsVec3{arrW * 0.44, ledPos.y, ledPos.z}, mspsVec3{0.026, 0.014, 0.010}, tilt, 0, 0)

		// Rear power/Speakon link jumper cable between adjacent cabinets.
		if i > 0 {
			rearZ := curZ - arrD*0.5 - 0.02
			linkPts := []mspsVec3{
				{0.26, curY - 0.12, rearZ},
				{0.31, curY - 0.04, rearZ - 0.09},
				{0.26, curY + 0.12, rearZ},
			}
			mspsAddTubePath(b.accent, linkPts, 0.009, 8)
		}

		curY += arrH + 0.025
		curZ -= math.Sin(tilt) * arrH * 0.55
	}

	// Top flying bumper bar over the array tower.
	mspsAddBox(b.chrome, mspsVec3{0, curY + 0.03, curZ}, mspsVec3{arrW + 0.08, 0.045, 0.07})
	mspsAddCylinder(b.chrome, mspsVec3{0, curY + 0.05, curZ}, mspsVec3{0, curY + 0.14, curZ}, 0.016, 0.016, 10, true, true)
}

// -----------------------------------------------------------------------------
// Preset 3: Reggae Sound-System Wall (Jamaican wooden scoop-horn speaker wall)
// -----------------------------------------------------------------------------

func mspsBuildReggae(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	// Twin massive bass scoop-horn bins on the ground.
	scoopW := 0.78
	scoopH := 0.92
	scoopD := 0.74
	gap := 0.03

	for _, side := range []float64{-1, 1} {
		cx := side * (scoopW*0.5 + gap*0.5)
		sc := mspsVec3{cx, scoopH * 0.5, 0}
		mspsAddBox(b.cabinet, sc, mspsVec3{scoopW, scoopH, scoopD})

		// Wooden side bracing strips and recessed handles.
		mspsAddBox(b.brass, mspsVec3{cx - scoopW*0.5 - 0.008, scoopH * 0.5, 0}, mspsVec3{0.018, scoopH - 0.06, 0.08})
		mspsAddBox(b.brass, mspsVec3{cx + scoopW*0.5 + 0.008, scoopH * 0.5, 0}, mspsVec3{0.018, scoopH - 0.06, 0.08})
		mspsAddCarryHandle(b, mspsVec3{cx + side*scoopW*0.5, scoopH * 0.55, 0}, side, 0.16, 0.11)

		frontZ := scoopD * 0.5
		// Deep folded-horn scoop mouth cavity at the bottom front.
		mspsAddBox(b.accent, mspsVec3{cx, 0.20, frontZ - 0.02}, mspsVec3{scoopW - 0.14, 0.28, 0.09})
		// Curved inner scoop ramp plate.
		mspsAddOrientedBox(b.brass, mspsVec3{cx, 0.22, frontZ - 0.03}, mspsVec3{scoopW - 0.16, 0.24, 0.02}, 0.42, 0, 0)

		// Large exposed 18-inch circular woofer cone in upper baffle.
		mspsAddSpeakerDriver(b, mspsVec3{cx, 0.64, frontZ + 0.002}, mspsVec3{0, 0, 1}, 0.235, 22, false)
		if opts.grille {
			mspsAddGrilleMesh(b.grille, mspsVec3{cx, 0.64, frontZ + 0.015}, scoopW-0.12, 0.48, 0.008, 0.08, 0, 0, 0)
		}
	}

	curY := scoopH
	// Additional stacked mid-bass kick bins & mid-top boxes for cabs 2..4.
	if opts.cabs >= 2 {
		midW := 0.72
		midH := 0.52
		midD := 0.58
		for layer := 0; layer < opts.cabs-1; layer++ {
			scaleF := 1.0 - float64(layer)*0.08
			lw := midW * scaleF
			lh := midH * (1.0 - float64(layer)*0.06)
			ld := midD * scaleF
			for _, side := range []float64{-1, 1} {
				cx := side * (lw*0.5 + 0.025)
				jx := (rng.float64() - 0.5) * 0.008
				mc := mspsVec3{cx + jx, curY + lh*0.5, 0}
				mspsAddBox(b.cabinet, mc, mspsVec3{lw, lh, ld})
				mspsAddCornerProtectors(b.chrome, mc, mspsVec3{lw, lh, ld}, 0.028)

				fz := ld * 0.5
				r := math.Min(lw, lh) * 0.34
				mspsAddSpeakerDriver(b, mspsVec3{mc.x, mc.y, fz + 0.002}, mspsVec3{0, 0, 1}, r, 18, false)
				if opts.grille {
					mspsAddGrilleMesh(b.grille, mspsVec3{mc.x, mc.y, fz + 0.014}, lw-0.10, lh-0.10, 0.008, 0.075, 0, 0, 0)
				}
			}
			curY += lh + 0.004
		}
	}

	// Top compression horn tweeter array box.
	hornBoxW := 1.24
	hornBoxH := 0.28
	hornBoxD := 0.42
	hc := mspsVec3{0, curY + hornBoxH*0.5, 0}
	mspsAddBox(b.cabinet, hc, mspsVec3{hornBoxW, hornBoxH, hornBoxD})
	mspsAddCornerProtectors(b.chrome, hc, mspsVec3{hornBoxW, hornBoxH, hornBoxD}, 0.024)

	// Four flared compression horn tweeters across the top box.
	for i := 0; i < 4; i++ {
		hx := -0.42 + float64(i)*0.28
		mspsAddHornTweeter(b, mspsVec3{hx, hc.y, hornBoxD*0.5 + 0.004}, mspsVec3{0, 0, 1}, 0.22, 0.16, 0.08)
	}

	// Compact crossover/preamp rack unit resting on top center with glowing status LEDs.
	preW := 0.52
	preH := 0.12
	preD := 0.30
	preY := curY + hornBoxH
	mspsAddBox(b.cabinet, mspsVec3{0, preY + preH*0.5, 0}, mspsVec3{preW, preH, preD})
	mspsAddBox(b.brass, mspsVec3{0, preY + preH*0.5, preD*0.5 + 0.004}, mspsVec3{preW - 0.04, preH - 0.03, 0.008})
	for k := 0; k < 5; k++ {
		kx := -0.16 + float64(k)*0.065
		mspsAddCylinder(b.accent, mspsVec3{kx, preY + preH*0.5, preD*0.5 + 0.008}, mspsVec3{kx, preY + preH*0.5, preD*0.5 + 0.024}, 0.014, 0.012, 10, true, true)
	}
	mspsAddBox(b.led, mspsVec3{0.19, preY + preH*0.5, preD*0.5 + 0.012}, mspsVec3{0.026, 0.018, 0.010})
}

// -----------------------------------------------------------------------------
// Preset 4: Studio Reference Monitors on Acoustic Isolation Floor Stands
// -----------------------------------------------------------------------------

func mspsBuildStudio(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	// Studio monitor stand count: 1 -> single monitor; 2..4 -> stereo pair, plus 1-2 floor subwoofers for cabs 3..4.
	var standXs []float64
	if opts.cabs == 1 {
		standXs = []float64{0}
	} else {
		standXs = []float64{-0.68, 0.68}
	}

	standH := 0.96
	for _, sx := range standXs {
		// Subtle toe-in angle toward center listening position.
		toeY := 0.0
		if sx < 0 {
			toeY = 0.20 + (rng.float64()-0.5)*0.03
		} else if sx > 0 {
			toeY = -0.20 + (rng.float64()-0.5)*0.03
		}

		// Heavy weighted steel base plate + 3 leveling spikes.
		baseY := 0.028
		mspsAddOrientedBox(b.accent, mspsVec3{sx, baseY + 0.012, 0}, mspsVec3{0.34, 0.024, 0.34}, 0, toeY, 0)
		for _, fx := range []float64{-0.13, 0.13} {
			for _, fz := range []float64{-0.13, 0.13} {
				mspsAddCylinder(b.chrome, mspsVec3{sx + fx, 0, fz}, mspsVec3{sx + fx, baseY, fz}, 0.006, 0.014, 8, true, true)
			}
		}

		// Vertical anodized stand column + cable clip collars.
		mspsAddCylinder(b.chrome, mspsVec3{sx, baseY + 0.024, 0}, mspsVec3{sx, standH, 0}, 0.026, 0.024, 14, true, true)
		mspsAddCylinder(b.accent, mspsVec3{sx, standH * 0.45, 0}, mspsVec3{sx, standH*0.45 + 0.04, 0}, 0.032, 0.032, 12, true, true)

		// Top isolation plate + dense acoustic foam pad.
		mspsAddOrientedBox(b.chrome, mspsVec3{sx, standH + 0.008, 0}, mspsVec3{0.26, 0.016, 0.28}, 0, toeY, 0)
		mspsAddOrientedBox(b.accent, mspsVec3{sx, standH + 0.028, 0}, mspsVec3{0.24, 0.024, 0.26}, 0, toeY, 0)

		// Bi-amped nearfield studio monitor enclosure.
		monW := 0.24
		monH := 0.36
		monD := 0.27
		monY := standH + 0.040 + monH*0.5
		monCenter := mspsVec3{sx, monY, 0}
		mspsAddOrientedBox(b.cabinet, monCenter, mspsVec3{monW, monH, monD}, 0, toeY, 0)

		// Forward normal rotated by toeY around Y axis.
		fNorm := mspsVec3{math.Sin(toeY), 0, math.Cos(toeY)}
		rNorm := mspsVec3{math.Cos(toeY), 0, -math.Sin(toeY)}

		// Signature yellow/kevlar 6.5-inch woofer cone.
		wooferCenter := mspsAdd(mspsVec3{sx, monY - 0.055, 0}, mspsScale(fNorm, monD*0.5+0.002))
		mspsAddSpeakerDriver(b, wooferCenter, fNorm, 0.082, 20, false)

		// Soft-dome tweeter in circular waveguide above woofer.
		tweeterCenter := mspsAdd(mspsVec3{sx, monY + 0.095, 0}, mspsScale(fNorm, monD*0.5+0.002))
		mspsAddCylinder(b.brass, tweeterCenter, mspsAdd(tweeterCenter, mspsScale(fNorm, 0.010)), 0.044, 0.034, 16, true, true)
		mspsAddCylinder(b.accent, mspsAdd(tweeterCenter, mspsScale(fNorm, 0.006)), mspsAdd(tweeterCenter, mspsScale(fNorm, 0.015)), 0.018, 0.010, 12, true, true)

		// Horizontal front bass-reflex port slot near bottom.
		portCenter := mspsAdd(mspsVec3{sx, monY - 0.148, 0}, mspsScale(fNorm, monD*0.5+0.003))
		mspsAddOrientedBox(b.accent, portCenter, mspsVec3{monW * 0.68, 0.022, 0.012}, 0, toeY, 0)

		// Optional protective mesh grille over monitor front.
		if opts.grille {
			gPos := mspsAdd(monCenter, mspsScale(fNorm, monD*0.5+0.014))
			mspsAddGrilleMesh(b.grille, gPos, monW-0.03, monH-0.04, 0.007, 0.055, 0, toeY, 0)
		}

		// Power indicator LED on top-right corner of front baffle.
		ledPos := mspsAdd(mspsAdd(mspsVec3{sx, monY + 0.148, 0}, mspsScale(fNorm, monD*0.5+0.016)), mspsScale(rNorm, 0.075))
		mspsAddOrientedBox(b.led, ledPos, mspsVec3{0.018, 0.008, 0.008}, 0, toeY, 0)

		// Rear aluminum amplifier heatsink fins.
		for fin := -3; fin <= 3; fin++ {
			finOff := mspsScale(rNorm, float64(fin)*0.024)
			finPos := mspsAdd(mspsAdd(monCenter, mspsScale(fNorm, -(monD*0.5+0.010))), finOff)
			mspsAddOrientedBox(b.chrome, finPos, mspsVec3{0.007, monH * 0.64, 0.020}, 0, toeY, 0)
		}
	}

	// Studio floor subwoofer(s) when cabs >= 3.
	if opts.cabs >= 3 {
		subXs := []float64{0}
		if opts.cabs >= 4 {
			subXs = []float64{-0.26, 0.26}
		}
		for _, sx := range subXs {
			subW := 0.38
			subH := 0.40
			subD := 0.40
			sc := mspsVec3{sx, 0.02 + subH*0.5, -0.05}
			mspsAddBox(b.cabinet, sc, mspsVec3{subW, subH, subD})
			mspsAddSpeakerDriver(b, mspsVec3{sx, sc.y + 0.02, sc.z + subD*0.5 + 0.002}, mspsVec3{0, 0, 1}, 0.135, 18, false)
			if opts.grille {
				mspsAddGrilleMesh(b.grille, mspsVec3{sx, sc.y + 0.02, sc.z + subD*0.5 + 0.014}, subW-0.05, subH-0.06, 0.008, 0.06, 0, 0, 0)
			}
			mspsAddBox(b.led, mspsVec3{sx + subW*0.36, sc.y + subH*0.40, sc.z + subD*0.5 + 0.016}, mspsVec3{0.018, 0.008, 0.008})
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Stage Floor Monitor Wedges (angled carpet-covered wedges + XLR)
// -----------------------------------------------------------------------------

func mspsBuildWedge(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	wedgeW := 0.62
	wedgeH := 0.36
	wedgeD := 0.44
	spacing := 0.78

	startX := -float64(opts.cabs-1) * spacing * 0.5
	for i := 0; i < opts.cabs; i++ {
		cx := startX + float64(i)*spacing
		cz := (rng.float64() - 0.5) * 0.04
		yaw := (rng.float64() - 0.5) * 0.12
		if opts.cabs >= 2 {
			// Subtle inward focus toward performer.
			yaw += -cx * 0.14
		}

		// Rubber feet on the stage floor.
		footH := 0.018
		for _, fx := range []float64{-0.24, 0.24} {
			for _, fz := range []float64{-0.16, 0.16} {
				p := mspsRotY(mspsVec3{fx, 0, fz}, yaw)
				mspsAddCylinder(b.accent, mspsVec3{cx + p.x, 0, cz + p.z}, mspsVec3{cx + p.x, footH, cz + p.z}, 0.018, 0.020, 8, true, true)
			}
		}

		// Angled wedge enclosure: sloped front monitor face tilted ~38 degrees upward.
		// Built from an oriented main cabinet body + angled bottom wedge base.
		pitch := -0.66 // ~38 deg upward tilt
		bodyCenter := mspsVec3{cx, footH + wedgeH*0.48, cz}
		mspsAddOrientedBox(b.cabinet, bodyCenter, mspsVec3{wedgeW, wedgeH * 0.72, wedgeD * 0.86}, pitch, yaw, 0)
		// Rear stabilizing wedge block resting flat on feet.
		rearOff := mspsRotY(mspsVec3{0, 0, -0.04}, yaw)
		mspsAddOrientedBox(b.cabinet, mspsVec3{cx + rearOff.x, footH + 0.09, cz + rearOff.z}, mspsVec3{wedgeW - 0.02, 0.18, wedgeD * 0.76}, 0, yaw, 0)

		// Chrome side carry handles & corner protectors.
		for _, sx := range []float64{-1, 1} {
			hOff := mspsRotY(mspsVec3{sx * (wedgeW*0.5 + 0.002), 0.15, 0}, yaw)
			mspsAddOrientedBox(b.chrome, mspsVec3{cx + hOff.x, footH + hOff.y, cz + hOff.z}, mspsVec3{0.014, 0.09, 0.14}, 0, yaw, 0)
		}

		// Local upward-tilted front face normal.
		localNorm := mspsVec3{0, -math.Sin(pitch), math.Cos(pitch)}
		faceNorm := mspsNorm(mspsRotY(localNorm, yaw))
		faceRight := mspsNorm(mspsRotY(mspsVec3{1, 0, 0}, yaw))
		faceCenter := mspsAdd(bodyCenter, mspsScale(faceNorm, wedgeD*0.43+0.002))

		// 12-inch woofer + horn tweeter side-by-side on the slanted monitor baffle.
		wooferPos := mspsAdd(faceCenter, mspsScale(faceRight, -0.12))
		mspsAddSpeakerDriver(b, wooferPos, faceNorm, 0.115, 18, false)
		tweeterPos := mspsAdd(faceCenter, mspsScale(faceRight, 0.16))
		mspsAddHornTweeter(b, tweeterPos, faceNorm, 0.14, 0.10, 0.05)

		if opts.grille {
			gPos := mspsAdd(bodyCenter, mspsScale(faceNorm, wedgeD*0.43+0.014))
			mspsAddGrilleMesh(b.grille, gPos, wedgeW-0.06, wedgeH*0.64, 0.009, 0.065, pitch, yaw, 0)
		}

		// Side XLR jack plate & glowing clip/power LED.
		jackOff := mspsRotY(mspsVec3{wedgeW*0.5 + 0.005, 0.09, -0.10}, yaw)
		jackPos := mspsVec3{cx + jackOff.x, footH + jackOff.y, cz + jackOff.z}
		mspsAddOrientedBox(b.chrome, jackPos, mspsVec3{0.010, 0.065, 0.085}, 0, yaw, 0)
		ledOff := mspsRotY(mspsVec3{wedgeW*0.5 + 0.012, 0.11, -0.075}, yaw)
		mspsAddOrientedBox(b.led, mspsVec3{cx + ledOff.x, footH + ledOff.y, cz + ledOff.z}, mspsVec3{0.010, 0.014, 0.014}, 0, yaw, 0)

		// XLR stage cable snaking from the side jack onto the stage floor.
		c0 := jackPos
		c1 := mspsAdd(jackPos, mspsRotY(mspsVec3{0.08, -0.05, -0.04}, yaw))
		c2 := mspsAdd(mspsVec3{cx, 0.010, cz}, mspsRotY(mspsVec3{wedgeW*0.5 + 0.18, 0, -0.14}, yaw))
		c3 := mspsAdd(mspsVec3{cx, 0.010, cz}, mspsRotY(mspsVec3{wedgeW*0.5 + 0.06, 0, -0.34}, yaw))
		c4 := mspsAdd(mspsVec3{cx, 0.010, cz}, mspsRotY(mspsVec3{-0.10, 0, -0.40}, yaw))
		mspsAddTubePath(b.accent, []mspsVec3{c0, c1, c2, c3, c4}, 0.007, 8)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: Retro 1980s Street Boombox Ghetto-Blaster on Stacked Crates
// -----------------------------------------------------------------------------

func mspsBuildBoombox(opts mspsOptions, rng *mspsRNG, b *mspsBuckets) {
	// Stacked wooden milk/record crates underneath (height controlled by opts.cabs).
	crateW := 0.88
	crateH := 0.32
	crateD := 0.36
	curY := 0.0

	for i := 0; i < opts.cabs; i++ {
		jx := (rng.float64() - 0.5) * 0.014
		jz := (rng.float64() - 0.5) * 0.010
		mspsAddRecordCrate(b, mspsVec3{jx, curY, jz}, crateW, crateH, crateD)
		curY += crateH
	}

	// Oversized 1980s dual-cassette ghetto-blaster resting on top of the crate stack.
	bbW := 0.84
	bbH := 0.40
	bbD := 0.22
	bbFootH := 0.016
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mspsAddCylinder(b.accent, mspsVec3{sx * 0.34, curY, sz * 0.07}, mspsVec3{sx * 0.34, curY + bbFootH, sz * 0.07}, 0.018, 0.020, 10, true, true)
		}
	}

	bbBaseY := curY + bbFootH
	bbCenter := mspsVec3{0, bbBaseY + bbH*0.5, 0}
	mspsAddBox(b.cabinet, bbCenter, mspsVec3{bbW, bbH, bbD})

	// Gleaming chrome outer perimeter bezel trim on the front face.
	frontZ := bbD * 0.5
	mspsAddFrontPiping(b.chrome, mspsVec3{0, bbCenter.y, frontZ + 0.004}, bbW-0.02, bbH-0.02, 0.014)

	// Twin oversized left & right woofer speakers with thick chrome bezels + upper tweeters.
	for _, sx := range []float64{-1, 1} {
		wx := sx * 0.275
		wy := bbBaseY + 0.175
		// Thick chrome ring surround.
		mspsAddCylinder(b.chrome, mspsVec3{wx, wy, frontZ}, mspsVec3{wx, wy, frontZ + 0.018}, 0.132, 0.126, 22, true, true)
		mspsAddSpeakerDriver(b, mspsVec3{wx, wy, frontZ + 0.010}, mspsVec3{0, 0, 1}, 0.114, 20, false)
		if opts.grille {
			mspsAddGrilleMesh(b.grille, mspsVec3{wx, wy, frontZ + 0.020}, 0.22, 0.22, 0.008, 0.048, 0, 0, 0)
		}
		// Upper corner piezo tweeter.
		tx := sx * 0.355
		ty := bbBaseY + 0.335
		mspsAddCylinder(b.chrome, mspsVec3{tx, ty, frontZ}, mspsVec3{tx, ty, frontZ + 0.012}, 0.032, 0.028, 14, true, true)
		mspsAddCylinder(b.cone, mspsVec3{tx, ty, frontZ + 0.008}, mspsVec3{tx, ty, frontZ + 0.016}, 0.022, 0.012, 12, true, true)
	}

	// Central dual-cassette tape decks.
	for _, sx := range []float64{-1, 1} {
		dx := sx * 0.072
		dy := bbBaseY + 0.145
		mspsAddBox(b.chrome, mspsVec3{dx, dy, frontZ + 0.005}, mspsVec3{0.128, 0.145, 0.012})
		mspsAddBox(b.accent, mspsVec3{dx, dy + 0.012, frontZ + 0.011}, mspsVec3{0.106, 0.072, 0.008})
		// Twin cassette reel hubs inside window.
		for _, rx := range []float64{-0.026, 0.026} {
			mspsAddCylinder(b.chrome, mspsVec3{dx + rx, dy + 0.012, frontZ + 0.013}, mspsVec3{dx + rx, dy + 0.012, frontZ + 0.019}, 0.013, 0.012, 10, true, true)
		}
		// Mechanical tape transport piano keys below each deck.
		for k := 0; k < 4; k++ {
			kx := dx - 0.042 + float64(k)*0.028
			mspsAddBox(b.chrome, mspsVec3{kx, dy - 0.056, frontZ + 0.014}, mspsVec3{0.020, 0.018, 0.016})
		}
	}

	// Upper radio tuning dial & 5-band graphic EQ strip.
	mspsAddBox(b.brass, mspsVec3{0, bbBaseY + 0.305, frontZ + 0.006}, mspsVec3{0.29, 0.088, 0.010})
	// Tuning frequency window + glowing LED VU meter bar.
	mspsAddBox(b.accent, mspsVec3{0, bbBaseY + 0.326, frontZ + 0.012}, mspsVec3{0.25, 0.030, 0.008})
	for seg := 0; seg < 6; seg++ {
		lx := -0.095 + float64(seg)*0.038
		mspsAddBox(b.led, mspsVec3{lx, bbBaseY + 0.326, frontZ + 0.017}, mspsVec3{0.026, 0.014, 0.006})
	}
	// 5 EQ slider faders.
	for s := 0; s < 5; s++ {
		sx := -0.072 + float64(s)*0.036
		sy := bbBaseY + 0.278 + (rng.float64()-0.5)*0.018
		mspsAddBox(b.chrome, mspsVec3{sx, sy, frontZ + 0.018}, mspsVec3{0.014, 0.014, 0.014})
	}

	// Top rotary volume & tuning knobs.
	topY := bbBaseY + bbH
	for _, kx := range []float64{-0.26, 0.26} {
		mspsAddCylinder(b.chrome, mspsVec3{kx, topY, 0.02}, mspsVec3{kx, topY + 0.028, 0.02}, 0.026, 0.024, 14, true, true)
	}

	// Hinged chrome carry handle arched across the top.
	handlePts := []mspsVec3{
		{-0.30, topY, -0.01},
		{-0.30, topY + 0.095, -0.01},
		{0.30, topY + 0.095, -0.01},
		{0.30, topY, -0.01},
	}
	mspsAddTubePath(b.chrome, handlePts, 0.013, 10)

	// Extended telescoping chrome whip antenna rising at an angle from top-right rear.
	antBase := mspsVec3{bbW * 0.42, topY, -bbD * 0.36}
	antTip := mspsVec3{bbW*0.42 + 0.22, topY + 0.56, -bbD*0.36 - 0.08}
	mspsAddCylinder(b.chrome, antBase, antTip, 0.007, 0.003, 10, true, true)
	mspsAddCylinder(b.chrome, antTip, mspsAdd(antTip, mspsVec3{0.006, 0.014, -0.002}), 0.008, 0.006, 10, true, true)
}

func mspsAddRecordCrate(b *mspsBuckets, base mspsVec3, w, h, d float64) {
	post := 0.036
	// 4 vertical corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mspsAddBox(b.brass, mspsVec3{
				base.x + sx*(w*0.5-post*0.5),
				base.y + h*0.5,
				base.z + sz*(d*0.5-post*0.5),
			}, mspsVec3{post, h, post})
		}
	}
	// Bottom deck & top rim planks.
	mspsAddBox(b.brass, mspsVec3{base.x, base.y + 0.014, base.z}, mspsVec3{w - 0.02, 0.028, d - 0.02})
	// 3 horizontal slats on front, back, left, and right.
	slatH := 0.062
	for s := 0; s < 3; s++ {
		sy := base.y + 0.055 + float64(s)*0.105
		mspsAddBox(b.brass, mspsVec3{base.x, sy, base.z + d*0.5 - 0.012}, mspsVec3{w, slatH, 0.022})
		mspsAddBox(b.brass, mspsVec3{base.x, sy, base.z - d*0.5 + 0.012}, mspsVec3{w, slatH, 0.022})
		mspsAddBox(b.brass, mspsVec3{base.x - w*0.5 + 0.012, sy, base.z}, mspsVec3{0.022, slatH, d})
		mspsAddBox(b.brass, mspsVec3{base.x + w*0.5 - 0.012, sy, base.z}, mspsVec3{0.022, slatH, d})
	}
}

// -----------------------------------------------------------------------------
// Reusable Speaker & Hardware Geometry Helpers (all msps-prefixed)
// -----------------------------------------------------------------------------

func mspsAddSpeakerDriver(b *mspsBuckets, center, normal mspsVec3, radius float64, segs int, withGrille bool) {
	n := mspsNorm(normal)
	// Outer chrome mounting ring.
	mspsAddCylinder(b.chrome, mspsAdd(center, mspsScale(n, -0.004)), mspsAdd(center, mspsScale(n, 0.008)), radius*1.04, radius*1.00, segs, false, true)
	// Ribbed rubber surround ring.
	mspsAddCylinder(b.accent, mspsAdd(center, mspsScale(n, 0.002)), mspsAdd(center, mspsScale(n, 0.012)), radius*0.95, radius*0.86, segs, false, true)
	// Recessed concave woofer cone.
	mspsAddCylinder(b.cone, mspsAdd(center, mspsScale(n, 0.008)), mspsAdd(center, mspsScale(n, -radius*0.20)), radius*0.86, radius*0.30, segs, false, true)
	// Central convex dustcap.
	mspsAddCylinder(b.cone, mspsAdd(center, mspsScale(n, -radius*0.20)), mspsAdd(center, mspsScale(n, -radius*0.04)), radius*0.30, radius*0.14, segs, false, true)
	if withGrille {
		mspsAddCylinder(b.grille, mspsAdd(center, mspsScale(n, 0.014)), mspsAdd(center, mspsScale(n, 0.020)), radius*1.01, radius*1.01, segs, true, true)
	}
}

func mspsAddHornTweeter(b *mspsBuckets, center, normal mspsVec3, w, h, depth float64) {
	n := mspsNorm(normal)
	u, v := mspsOrthoBasis(n)
	// Outer flare lip.
	hw, hh := w*0.5, h*0.5
	iw, ih := w*0.22, h*0.20
	front := mspsAdd(center, mspsScale(n, 0.010))
	back := mspsAdd(center, mspsScale(n, -depth))

	fCorners := [4]mspsVec3{
		mspsAdd(front, mspsAdd(mspsScale(u, -hw), mspsScale(v, -hh))),
		mspsAdd(front, mspsAdd(mspsScale(u, hw), mspsScale(v, -hh))),
		mspsAdd(front, mspsAdd(mspsScale(u, hw), mspsScale(v, hh))),
		mspsAdd(front, mspsAdd(mspsScale(u, -hw), mspsScale(v, hh))),
	}
	bCorners := [4]mspsVec3{
		mspsAdd(back, mspsAdd(mspsScale(u, -iw), mspsScale(v, -ih))),
		mspsAdd(back, mspsAdd(mspsScale(u, iw), mspsScale(v, -ih))),
		mspsAdd(back, mspsAdd(mspsScale(u, iw), mspsScale(v, ih))),
		mspsAdd(back, mspsAdd(mspsScale(u, -iw), mspsScale(v, ih))),
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mspsAddQuadAutoNormal(b.brass, fCorners[i], fCorners[j], bCorners[j], bCorners[i])
	}
	// Throat cap & central phase plug.
	mspsAddQuadAutoNormal(b.accent, bCorners[0], bCorners[1], bCorners[2], bCorners[3])
	mspsAddCylinder(b.chrome, back, mspsAdd(center, mspsScale(n, -depth*0.25)), math.Min(w, h)*0.14, math.Min(w, h)*0.08, 10, true, true)
}

func mspsAddCornerProtectors(sub *mspsSubmesh, center, size mspsVec3, cornerSize float64) {
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p := mspsVec3{
					center.x + sx*(size.x*0.5-cornerSize*0.35),
					center.y + sy*(size.y*0.5-cornerSize*0.35),
					center.z + sz*(size.z*0.5-cornerSize*0.35),
				}
				mspsAddBox(sub, p, mspsVec3{cornerSize, cornerSize, cornerSize})
			}
		}
	}
}

func mspsAddCarryHandle(b *mspsBuckets, center mspsVec3, sideX, width, height float64) {
	// Recessed handle plate + horizontal chrome grab bar.
	mspsAddBox(b.accent, mspsVec3{center.x + sideX*0.005, center.y, center.z}, mspsVec3{0.012, height, width})
	p0 := mspsVec3{center.x + sideX*0.016, center.y, center.z - width*0.36}
	p1 := mspsVec3{center.x + sideX*0.016, center.y, center.z + width*0.36}
	mspsAddCylinder(b.chrome, p0, p1, 0.010, 0.010, 8, true, true)
}

func mspsAddFrontPiping(sub *mspsSubmesh, center mspsVec3, w, h, thick float64) {
	// Top, bottom, left, right thin border trim frame.
	mspsAddBox(sub, mspsVec3{center.x, center.y + h*0.5, center.z}, mspsVec3{w + thick, thick, thick})
	mspsAddBox(sub, mspsVec3{center.x, center.y - h*0.5, center.z}, mspsVec3{w + thick, thick, thick})
	mspsAddBox(sub, mspsVec3{center.x - w*0.5, center.y, center.z}, mspsVec3{thick, h, thick})
	mspsAddBox(sub, mspsVec3{center.x + w*0.5, center.y, center.z}, mspsVec3{thick, h, thick})
}

func mspsAddGrilleMesh(sub *mspsSubmesh, center mspsVec3, w, h, d, pitch, rx, ry, rz float64) {
	// Main acoustic grille cloth / perforated screen sheet + raised woven/ribbed mesh bars.
	mspsAddOrientedBox(sub, center, mspsVec3{w, h, d}, rx, ry, rz)
	if pitch <= 0.01 {
		return
	}
	barT := math.Max(0.005, pitch*0.10)
	nx := int(w / pitch)
	if nx > 12 {
		nx = 12
	}
	ny := int(h / pitch)
	if ny > 12 {
		ny = 12
	}
	for i := 1; i < nx; i++ {
		lx := -w*0.5 + float64(i)*w/float64(nx)
		off := mspsRotateEuler(mspsVec3{lx, 0, d * 0.55}, rx, ry, rz)
		mspsAddOrientedBox(sub, mspsAdd(center, off), mspsVec3{barT, h - 0.01, barT}, rx, ry, rz)
	}
	for j := 1; j < ny; j++ {
		ly := -h*0.5 + float64(j)*h/float64(ny)
		off := mspsRotateEuler(mspsVec3{0, ly, d * 0.55}, rx, ry, rz)
		mspsAddOrientedBox(sub, mspsAdd(center, off), mspsVec3{w - 0.01, barT, barT}, rx, ry, rz)
	}
}

// -----------------------------------------------------------------------------
// Low-level Procedural Mesh Primitives & Math Helpers
// -----------------------------------------------------------------------------

type mspsVec3 struct {
	x, y, z float64
}

func mspsAdd(a, b mspsVec3) mspsVec3 { return mspsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mspsSub(a, b mspsVec3) mspsVec3 { return mspsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mspsScale(a mspsVec3, s float64) mspsVec3 {
	return mspsVec3{a.x * s, a.y * s, a.z * s}
}
func mspsDot(a, b mspsVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mspsCross(a, b mspsVec3) mspsVec3 {
	return mspsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mspsNorm(v mspsVec3) mspsVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l <= 1e-12 {
		return mspsVec3{0, 1, 0}
	}
	return mspsVec3{v.x / l, v.y / l, v.z / l}
}

func mspsOrthoBasis(n mspsVec3) (mspsVec3, mspsVec3) {
	ref := mspsVec3{0, 1, 0}
	if math.Abs(mspsDot(n, ref)) > 0.92 {
		ref = mspsVec3{0, 0, 1}
	}
	u := mspsNorm(mspsCross(ref, n))
	v := mspsNorm(mspsCross(n, u))
	return u, v
}

func mspsRotY(v mspsVec3, angle float64) mspsVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mspsVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mspsRotateEuler(v mspsVec3, rx, ry, rz float64) mspsVec3 {
	// X rotation
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		v = mspsVec3{v.x, v.y*cx - v.z*sx, v.y*sx + v.z*cx}
	}
	// Y rotation
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		v = mspsVec3{v.x*cy + v.z*sy, v.y, -v.x*sy + v.z*cy}
	}
	// Z rotation
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		v = mspsVec3{v.x*cz - v.y*sz, v.x*sz + v.y*cz, v.z}
	}
	return v
}

func (s *mspsSubmesh) addVertex(p, n mspsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mspsAddQuad(s *mspsSubmesh, p0, p1, p2, p3, n mspsVec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mspsAddQuadAutoNormal(s *mspsSubmesh, p0, p1, p2, p3 mspsVec3) {
	n := mspsNorm(mspsCross(mspsSub(p1, p0), mspsSub(p2, p0)))
	mspsAddQuad(s, p0, p1, p2, p3, n)
}

func mspsAddBox(s *mspsSubmesh, center, size mspsVec3) {
	mspsAddOrientedBox(s, center, size, 0, 0, 0)
}

func mspsAddOrientedBox(s *mspsSubmesh, center, size mspsVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mspsVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = mspsAdd(center, mspsRotateEuler(corners[i], rx, ry, rz))
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z front
		{1, 0, 3, 2}, // -Z back
		{5, 1, 2, 6}, // +X right
		{0, 4, 7, 3}, // -X left
		{7, 6, 2, 3}, // +Y top
		{0, 1, 5, 4}, // -Y bottom
	}
	for _, f := range faces {
		mspsAddQuadAutoNormal(s, corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

func mspsAddSlantedBox(s *mspsSubmesh, baseCenter mspsVec3, botW, botD, topW, topD, height, topShiftZ float64) {
	bHW, bHD := botW*0.5, botD*0.5
	tHW, tHD := topW*0.5, topD*0.5
	y0, y1 := baseCenter.y, baseCenter.y+height
	cx, cz := baseCenter.x, baseCenter.z
	tz := cz + topShiftZ

	c := [8]mspsVec3{
		{cx - bHW, y0, cz - bHD},
		{cx + bHW, y0, cz - bHD},
		{cx + tHW, y1, tz - tHD},
		{cx - tHW, y1, tz - tHD},
		{cx - bHW, y0, cz + bHD},
		{cx + bHW, y0, cz + bHD},
		{cx + tHW, y1, tz + tHD},
		{cx - tHW, y1, tz + tHD},
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z front
		{1, 0, 3, 2}, // -Z back
		{5, 1, 2, 6}, // +X right
		{0, 4, 7, 3}, // -X left
		{7, 6, 2, 3}, // +Y top
		{0, 1, 5, 4}, // -Y bottom
	}
	for _, f := range faces {
		mspsAddQuadAutoNormal(s, c[f[0]], c[f[1]], c[f[2]], c[f[3]])
	}
}

func mspsAddCylinder(s *mspsSubmesh, p0, p1 mspsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	axis := mspsSub(p1, p0)
	axisLen := math.Sqrt(mspsDot(axis, axis))
	if axisLen <= 1e-9 {
		return
	}
	n := mspsScale(axis, 1.0/axisLen)
	u, v := mspsOrthoBasis(n)

	ring0 := make([]mspsVec3, segs)
	ring1 := make([]mspsVec3, segs)
	radDir := make([]mspsVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mspsAdd(mspsScale(u, ca), mspsScale(v, sa))
		radDir[i] = dir
		ring0[i] = mspsAdd(p0, mspsScale(dir, r0))
		ring1[i] = mspsAdd(p1, mspsScale(dir, r1))
	}

	// Side faces.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mspsAddQuadAutoNormal(s, ring0[i], ring0[j], ring1[j], ring1[i])
	}

	// Bottom cap.
	if cap0 && r0 > 1e-6 {
		bn := mspsScale(n, -1)
		cIdx := s.addVertex(p0, bn, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capVerts[i] = s.addVertex(ring0[i], bn, 0.5+0.5*math.Cos(float64(i)), 0.5+0.5*math.Sin(float64(i)))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capVerts[j], capVerts[i])
		}
	}

	// Top cap.
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVertex(p1, n, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capVerts[i] = s.addVertex(ring1[i], n, 0.5+0.5*math.Cos(float64(i)), 0.5+0.5*math.Sin(float64(i)))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.indices = append(s.indices, cIdx, capVerts[i], capVerts[j])
		}
	}
}

func mspsAddTubePath(s *mspsSubmesh, pts []mspsVec3, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	rings := make([][]mspsVec3, len(pts))
	for i := range pts {
		var tangent mspsVec3
		switch {
		case i == 0:
			tangent = mspsNorm(mspsSub(pts[1], pts[0]))
		case i == len(pts)-1:
			tangent = mspsNorm(mspsSub(pts[i], pts[i-1]))
		default:
			t1 := mspsNorm(mspsSub(pts[i], pts[i-1]))
			t2 := mspsNorm(mspsSub(pts[i+1], pts[i]))
			tangent = mspsNorm(mspsAdd(t1, t2))
		}
		u, v := mspsOrthoBasis(tangent)
		ring := make([]mspsVec3, segs)
		for k := 0; k < segs; k++ {
			ang := 2.0 * math.Pi * float64(k) / float64(segs)
			dir := mspsAdd(mspsScale(u, math.Cos(ang)), mspsScale(v, math.Sin(ang)))
			ring[k] = mspsAdd(pts[i], mspsScale(dir, radius))
		}
		rings[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		for k := 0; k < segs; k++ {
			kn := (k + 1) % segs
			mspsAddQuadAutoNormal(s, rings[i][k], rings[i][kn], rings[i+1][kn], rings[i+1][k])
		}
	}
}

func mspsScaleAndGround(b *mspsBuckets, scale float64) {
	subs := []*mspsSubmesh{b.cabinet, b.grille, b.cone, b.brass, b.chrome, b.accent, b.led}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sf := float32(scale)
	offY := float32(minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X *= sf
			s.positions[i].Y = (s.positions[i].Y - offY) * sf
			s.positions[i].Z *= sf
		}
	}
}

type mspsRNG struct {
	state uint64
}

func mspsNewRNG(seed int64) *mspsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspsRNG{state: s}
}

func (r *mspsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mspsMustHex(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mspsSRGBToLinear(float64(r) / 255.0),
		mspsSRGBToLinear(float64(g) / 255.0),
		mspsSRGBToLinear(float64(b) / 255.0),
	}
}

func mspsSRGBToLinear(c float64) float64 {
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

func mspsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mspsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mspsCleanZero(v[0]), mspsCleanZero(v[1]), mspsCleanZero(v[2])}
}

func mspsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspeakerstack-*.tmp")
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
