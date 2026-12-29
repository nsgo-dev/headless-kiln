package meshce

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
	mcntfDefaultPreset = "bench"
	mcntfDefaultScale  = 1.0
	mcntfDefaultOpen   = false
	mcntfDefaultTubes  = 8
	mcntfDefaultGlow   = true
	mcntfDefaultFinish = ""
	mcntfDefaultSeed   = int64(1)

	mcntfMinTubes = 4
	mcntfMaxTubes = 12
)

var MeshcentrifugeCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcentrifuge",
	Summary: "Generate procedural laboratory, industrial, aerospace, and sci-fi centrifuge GLBs (bench, floor, industrial, aerospace, vintage, scifi, and three lab centrifuges with a hinged lid)",
	Define:  mcntfDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"benchtop", "benchtop"}, {"floor-cabinet", "floor"}, {"domed-scifi", "scifi"}},
	Command: mlbcfCommand,
})

type mcntfReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Tubes     int        `json:"tubes"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcntfResult struct {
	clikit.Result
	mcntfReport
}

type mcntfOptions struct {
	preset string
	scale  float64
	open   bool
	tubes  int
	glow   bool
	finish string
	seed   int64
}

func mcntfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		tubes   int
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcntfDefaultPreset, "centrifuge `style`: bench, floor, industrial, aerospace, vintage, or scifi; the last three take -width, -depth, -height and -material instead of -scale and -finish, and open part way")
	fs.Float64Var(&scale, "scale", mcntfDefaultScale, "uniform overall `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", mcntfDefaultOpen, "open `fraction`, 0 or 1: open lid, door, hatch, or canopy revealing rotor and sample tubes")
	fs.IntVar(&tubes, "tubes", mcntfDefaultTubes, "number of sample vials in rotor (`4..12`)")
	fs.BoolVar(&glow, "lit", mcntfDefaultGlow, "enable backlit LED display, indicator lights, and glowing sample vials")
	fs.StringVar(&finish, "finish", mcntfDefaultFinish, "material `finish`: clinical, steel, industrial, vintage, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mcntfDefaultSeed, "deterministic PRNG `seed` for rotor angle and sample variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh centrifuge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh centrifuge needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "bench", "floor", "industrial", "aerospace", "vintage", "scifi":
		default:
			return clikit.Usagef("-style must be bench, floor, industrial, aerospace, vintage, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if tubes < mcntfMinTubes || tubes > mcntfMaxTubes {
			return clikit.Usagef("-tubes must be in [%d, %d], got %d", mcntfMinTubes, mcntfMaxTubes, tubes)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm == "" {
			finishNorm = mcntfDefaultFinishForPreset(presetNorm)
		}
		switch finishNorm {
		case "clinical", "steel", "industrial", "vintage", "scifi":
		default:
			return clikit.Usagef("-finish must be clinical, steel, industrial, vintage, or scifi, got %q", finish)
		}

		opts := mcntfOptions{
			preset: presetNorm,
			scale:  scale,
			open:   open,
			tubes:  tubes,
			glow:   glow,
			finish: finishNorm,
			seed:   seed,
		}

		rep, err := mcntfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcntfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcentrifuge"},
			mcntfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, open=%t, tubes=%d, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Open, rep.Tubes, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcntfDefaultFinishForPreset(preset string) string {
	switch preset {
	case "bench", "floor":
		return "clinical"
	case "industrial":
		return "industrial"
	case "aerospace":
		return "steel"
	case "vintage":
		return "vintage"
	case "scifi":
		return "scifi"
	default:
		return "clinical"
	}
}

type mcntfPalette struct {
	housing      [3]float64
	housingRough float32
	housingMetal float32

	accent      [3]float64
	accentRough float32
	accentMetal float32

	rotor      [3]float64
	rotorRough float32
	rotorMetal float32

	glass      [3]float64
	glassAlpha float32
	glassRough float32

	sample      [3]float64
	sampleRough float32
	sampleGlow  float32

	display     [3]float64
	displayGlow float32
}

func mcntfPaletteForFinish(finish string, glow bool) mcntfPalette {
	var p mcntfPalette
	switch finish {
	case "steel":
		p = mcntfPalette{
			housing:      mcntfRGB(0.68, 0.72, 0.76),
			housingRough: 0.34,
			housingMetal: 0.78,
			accent:       mcntfRGB(0.16, 0.28, 0.44),
			accentRough:  0.46,
			accentMetal:  0.18,
			rotor:        mcntfRGB(0.24, 0.27, 0.31),
			rotorRough:   0.26,
			rotorMetal:   0.88,
			glass:        mcntfRGB(0.76, 0.88, 0.96),
			glassAlpha:   0.36,
			glassRough:   0.08,
			sample:       mcntfRGB(0.84, 0.20, 0.24),
			sampleRough:  0.22,
			sampleGlow:   0.35,
			display:      mcntfRGB(0.22, 0.86, 0.96),
			displayGlow:  1.85,
		}
	case "industrial":
		p = mcntfPalette{
			housing:      mcntfRGB(0.62, 0.65, 0.68),
			housingRough: 0.40,
			housingMetal: 0.82,
			accent:       mcntfRGB(0.82, 0.60, 0.14),
			accentRough:  0.52,
			accentMetal:  0.20,
			rotor:        mcntfRGB(0.28, 0.30, 0.32),
			rotorRough:   0.32,
			rotorMetal:   0.86,
			glass:        mcntfRGB(0.78, 0.84, 0.88),
			glassAlpha:   0.34,
			glassRough:   0.12,
			sample:       mcntfRGB(0.32, 0.86, 0.42),
			sampleRough:  0.25,
			sampleGlow:   0.55,
			display:      mcntfRGB(0.95, 0.68, 0.18),
			displayGlow:  1.70,
		}
	case "vintage":
		p = mcntfPalette{
			housing:      mcntfRGB(0.20, 0.24, 0.23),
			housingRough: 0.64,
			housingMetal: 0.62,
			accent:       mcntfRGB(0.46, 0.26, 0.14),
			accentRough:  0.58,
			accentMetal:  0.10,
			rotor:        mcntfRGB(0.76, 0.58, 0.24),
			rotorRough:   0.30,
			rotorMetal:   0.88,
			glass:        mcntfRGB(0.84, 0.90, 0.86),
			glassAlpha:   0.36,
			glassRough:   0.10,
			sample:       mcntfRGB(0.74, 0.18, 0.16),
			sampleRough:  0.24,
			sampleGlow:   0.15,
			display:      mcntfRGB(0.92, 0.82, 0.56),
			displayGlow:  0.90,
		}
	case "scifi":
		p = mcntfPalette{
			housing:      mcntfRGB(0.18, 0.21, 0.27),
			housingRough: 0.32,
			housingMetal: 0.68,
			accent:       mcntfRGB(0.10, 0.42, 0.56),
			accentRough:  0.34,
			accentMetal:  0.52,
			rotor:        mcntfRGB(0.32, 0.37, 0.45),
			rotorRough:   0.22,
			rotorMetal:   0.92,
			glass:        mcntfRGB(0.56, 0.92, 0.98),
			glassAlpha:   0.32,
			glassRough:   0.06,
			sample:       mcntfRGB(0.18, 0.95, 0.72),
			sampleRough:  0.18,
			sampleGlow:   1.65,
			display:      mcntfRGB(0.16, 0.88, 1.00),
			displayGlow:  2.25,
		}
	default: // clinical
		p = mcntfPalette{
			housing:      mcntfRGB(0.90, 0.92, 0.95),
			housingRough: 0.36,
			housingMetal: 0.08,
			accent:       mcntfRGB(0.14, 0.42, 0.74),
			accentRough:  0.42,
			accentMetal:  0.12,
			rotor:        mcntfRGB(0.24, 0.27, 0.32),
			rotorRough:   0.28,
			rotorMetal:   0.86,
			glass:        mcntfRGB(0.76, 0.88, 0.96),
			glassAlpha:   0.36,
			glassRough:   0.08,
			sample:       mcntfRGB(0.84, 0.16, 0.22),
			sampleRough:  0.22,
			sampleGlow:   0.45,
			display:      mcntfRGB(0.20, 0.90, 0.76),
			displayGlow:  1.75,
		}
	}
	if !glow {
		p.sampleGlow = 0
		p.displayGlow = 0
		p.display = mcntfRGB(0.10, 0.13, 0.16)
	}
	return p
}

func mcntfRGB(r, g, b float64) [3]float64 {
	return [3]float64{mcntfSRGBToLinear(r), mcntfSRGBToLinear(g), mcntfSRGBToLinear(b)}
}

func mcntfSRGBToLinear(c float64) float64 {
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

func mcntfBuildScene(opts mcntfOptions) (*scenemodel.Built, mcntfReport, error) {
	rng := mcntfNewRNG(opts.seed)

	housing := &mcntfSubmesh{}
	accent := &mcntfSubmesh{}
	rotor := &mcntfSubmesh{}
	glass := &mcntfSubmesh{}
	sample := &mcntfSubmesh{}
	display := &mcntfSubmesh{}

	switch opts.preset {
	case "bench":
		mcntfBuildBench(opts, rng, housing, accent, rotor, glass, sample, display)
	case "floor":
		mcntfBuildFloor(opts, rng, housing, accent, rotor, glass, sample, display)
	case "industrial":
		mcntfBuildIndustrial(opts, rng, housing, accent, rotor, glass, sample, display)
	case "aerospace":
		mcntfBuildAerospace(opts, rng, housing, accent, rotor, glass, sample, display)
	case "vintage":
		mcntfBuildVintage(opts, rng, housing, accent, rotor, glass, sample, display)
	case "scifi":
		mcntfBuildSciFi(opts, rng, housing, accent, rotor, glass, sample, display)
	default:
		return nil, mcntfReport{}, fmt.Errorf("gen mesh centrifuge: unsupported style %q", opts.preset)
	}

	allSubs := []*mcntfSubmesh{housing, accent, rotor, glass, sample, display}

	// Apply uniform scale and ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for i := range sub.positions {
			sub.positions[i].X *= float32(opts.scale)
			sub.positions[i].Y *= float32(opts.scale)
			sub.positions[i].Z *= float32(opts.scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	pal := mcntfPaletteForFinish(opts.finish, opts.glow)
	type mcntfMatSpec struct {
		name        string
		sub         *mcntfSubmesh
		color       [3]float64
		alpha       float32
		rough       float32
		metal       float32
		emissive    [3]float64
		emissiveMul float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	specs := []mcntfMatSpec{
		{
			name:      "centrifuge_housing",
			sub:       housing,
			color:     pal.housing,
			alpha:     1,
			rough:     pal.housingRough,
			metal:     pal.housingMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "centrifuge_accent",
			sub:       accent,
			color:     pal.accent,
			alpha:     1,
			rough:     pal.accentRough,
			metal:     pal.accentMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "centrifuge_rotor",
			sub:       rotor,
			color:     pal.rotor,
			alpha:     1,
			rough:     pal.rotorRough,
			metal:     pal.rotorMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:        "centrifuge_glass",
			sub:         glass,
			color:       pal.glass,
			alpha:       pal.glassAlpha,
			rough:       pal.glassRough,
			metal:       0.05,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:        "centrifuge_sample",
			sub:         sample,
			color:       pal.sample,
			alpha:       1,
			rough:       pal.sampleRough,
			metal:       0.08,
			emissive:    pal.sample,
			emissiveMul: pal.sampleGlow,
			alphaMode:   render3d.AlphaOpaque,
		},
		{
			name:        "centrifuge_display",
			sub:         display,
			color:       pal.display,
			alpha:       1,
			rough:       0.18,
			metal:       0.10,
			emissive:    pal.display,
			emissiveMul: pal.displayGlow,
			alphaMode:   render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: sp.alpha,
			},
			Roughness:   sp.rough,
			Metallic:    sp.metal,
			AlphaMode:   sp.alphaMode,
			DoubleSided: sp.doubleSided,
		}
		if sp.emissiveMul > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sp.emissive[0]) * sp.emissiveMul,
				Y: float32(sp.emissive[1]) * sp.emissiveMul,
				Z: float32(sp.emissive[2]) * sp.emissiveMul,
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("centrifuge")
	if err := root.AddChild(node); err != nil {
		return nil, mcntfReport{}, fmt.Errorf("gen mesh centrifuge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"centrifuge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "centrifuge",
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

	rep := mcntfReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Open:      opts.open,
		Tubes:     opts.tubes,
		Glow:      opts.glow,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcntfCleanVec3(bMin),
		BoundsMax: mcntfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcntfWriteGLB(outPath string, opts mcntfOptions) (mcntfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcntfReport{}, errors.New("gen mesh centrifuge: output path is required")
	}

	built, rep, err := mcntfBuildScene(opts)
	if err != nil {
		return mcntfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcntfReport{}, fmt.Errorf("gen mesh centrifuge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcntfReport{}, fmt.Errorf("gen mesh centrifuge: mkdir: %w", err)
	}
	if err := mcntfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcntfReport{}, fmt.Errorf("gen mesh centrifuge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mcntfBuildBench builds a modern clinical benchtop microcentrifuge.
func mcntfBuildBench(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	const (
		bodyW = 0.36
		bodyD = 0.42
		footH = 0.018
		baseH = 0.175
	)

	// 4 rubber vibration-damping feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			accent.addCylinder(sx*0.135, 0, sz*0.155, 0.024, 0.020, footH, 12, true, true)
		}
	}

	// Main lower clinical housing block + upper tapered collar.
	housing.addBox(0, footH+baseH*0.42, -0.02, bodyW, baseH*0.84, bodyD*0.84)
	accent.addBox(0, footH+baseH*0.20, -0.02, bodyW+0.008, 0.022, bodyD*0.84+0.008)

	// Side ventilation louvers.
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 4; i++ {
			z := -0.10 + float64(i)*0.042
			rotor.addBox(sx*(bodyW*0.5+0.002), footH+0.085, z, 0.006, 0.048, 0.016)
		}
	}

	// Slanted front control panel wedge.
	housing.addWedge(0, footH+0.062, 0.195, bodyW*0.92, 0.124, 0.095)

	// Recessed digital RPM & timer LED screen on the slanted panel.
	panelNormal := mcntfVec3{0, 0.62, 0.78}.norm()
	panelRight := mcntfVec3{1, 0, 0}
	panelUp := mcntfCross(panelNormal, panelRight).norm()
	screenCenter := mcntfVec3{-0.035, footH + 0.082, 0.206}
	rotor.addOrientedBox(screenCenter, panelRight, panelUp, panelNormal, 0.165, 0.056, 0.010)
	displayCenter := mcntfAdd(screenCenter, mcntfScale(panelNormal, 0.0055))
	display.addOrientedBox(displayCenter, panelRight, panelUp, panelNormal, 0.148, 0.042, 0.004)

	// Control keypad buttons & rotary speed dial on the right side of the panel.
	for i := 0; i < 3; i++ {
		bx := 0.072 + float64(i)*0.026
		bc := mcntfVec3{bx, footH + 0.065, 0.218}
		accent.addOrientedBox(bc, panelRight, panelUp, panelNormal, 0.018, 0.014, 0.008)
	}
	dialBase := mcntfVec3{0.098, footH + 0.095, 0.198}
	dialTop := mcntfAdd(dialBase, mcntfScale(panelNormal, 0.018))
	rotor.addTube(dialBase, dialTop, 0.018, 0.015, 14, true, true)

	// Recessed cylindrical rotor bowl rim at top of chassis.
	topY := footH + baseH*0.84
	bowlCenterZ := -0.025
	rotor.addCylinder(0, topY-0.018, bowlCenterZ, 0.132, 0.136, 0.022, 24, true, true)
	accent.addTorus(0, topY+0.004, bowlCenterZ, 0.138, 0.009, 24, 8)

	// Radial machined aluminum rotor head with sample vials.
	rotorAngle := rng.float64() * 2 * math.Pi
	mcntfAddRotorHead(0, topY+0.006, bowlCenterZ, 0.105, 0.052, opts.tubes, 0.56, rotorAngle, rotor, glass, sample, rng)

	// Rear stainless hinge assembly.
	hingeY := topY + 0.012
	hingeZ := -0.192
	rotor.addTube(mcntfVec3{-0.085, hingeY, hingeZ}, mcntfVec3{0.085, hingeY, hingeZ}, 0.011, 0.011, 12, true, true)

	// Hinged lid with translucent viewing window.
	lidAngle := 0.0
	if opts.open {
		lidAngle = -1.32 // ~76 degrees open around rear hinge
	}
	lidCenterLocal := mcntfVec3{0, 0.024, 0.168}
	lidPivot := mcntfVec3{0, hingeY, hingeZ}
	lidUx := mcntfVec3{1, 0, 0}
	lidUy := mcntfVec3{0, math.Cos(lidAngle), math.Sin(lidAngle)}
	lidUz := mcntfVec3{0, -math.Sin(lidAngle), math.Cos(lidAngle)}
	lidPos := mcntfAdd(lidPivot, mcntfAdd(mcntfScale(lidUy, lidCenterLocal.y), mcntfScale(lidUz, lidCenterLocal.z)))

	// Lid outer shell + front latch + translucent viewing dome window.
	housing.addOrientedBox(lidPos, lidUx, lidUy, lidUz, bodyW*0.95, 0.036, 0.345)
	latchPos := mcntfAdd(lidPivot, mcntfAdd(mcntfScale(lidUy, 0.010), mcntfScale(lidUz, 0.342)))
	accent.addOrientedBox(latchPos, lidUx, lidUy, lidUz, 0.064, 0.018, 0.018)

	winPos := mcntfAdd(lidPos, mcntfScale(lidUy, 0.018))
	rotor.addOrientedBox(winPos, lidUx, lidUy, lidUz, 0.175, 0.012, 0.175)
	glass.addOrientedBox(mcntfAdd(winPos, mcntfScale(lidUy, 0.004)), lidUx, lidUy, lidUz, 0.155, 0.010, 0.155)
}

// mcntfBuildFloor builds a heavy floor-standing refrigerated lab ultracentrifuge cabinet.
func mcntfBuildFloor(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	const (
		cabW  = 0.74
		cabD  = 0.80
		footH = 0.055
		cabH  = 0.88
	)

	// Heavy steel plinth and 4 leveling casters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			rotor.addCylinder(sx*0.29, 0, sz*0.32, 0.036, 0.036, footH, 12, true, true)
		}
	}
	rotor.addBox(0, footH+0.025, 0, cabW*0.96, 0.050, cabD*0.96)

	// Main insulated cabinet body.
	bodyY0 := footH + 0.050
	housing.addBox(0, bodyY0+cabH*0.5, 0, cabW, cabH, cabD)

	// Lower accent bumper & front access refrigeration grille.
	accent.addBox(0, bodyY0+0.11, 0, cabW+0.012, 0.045, cabD+0.012)
	for i := 0; i < 6; i++ {
		y := bodyY0 + 0.19 + float64(i)*0.038
		rotor.addBox(0, y, cabD*0.5+0.005, cabW*0.72, 0.014, 0.012)
	}

	// Side heat-exchanger vent slots.
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 5; i++ {
			y := bodyY0 + 0.22 + float64(i)*0.055
			rotor.addBox(sx*(cabW*0.5+0.004), y, 0.04, 0.010, 0.022, 0.42)
		}
	}

	// Upper angled instrument console on the front face.
	topY := bodyY0 + cabH
	consoleY := topY - 0.08
	housing.addWedge(0, consoleY+0.055, cabD*0.5+0.055, cabW*0.94, 0.15, 0.11)
	panelNormal := mcntfVec3{0, 0.62, 0.78}.norm()
	panelRight := mcntfVec3{1, 0, 0}
	panelUp := mcntfCross(panelNormal, panelRight).norm()
	dispPos := mcntfVec3{-0.08, consoleY + 0.075, cabD*0.5 + 0.068}
	rotor.addOrientedBox(dispPos, panelRight, panelUp, panelNormal, 0.34, 0.075, 0.014)
	display.addOrientedBox(mcntfAdd(dispPos, mcntfScale(panelNormal, 0.008)), panelRight, panelUp, panelNormal, 0.31, 0.058, 0.005)

	// Status LED strip & keypad buttons.
	statusPos := mcntfVec3{0.18, consoleY + 0.095, cabD*0.5 + 0.054}
	display.addOrientedBox(statusPos, panelRight, panelUp, panelNormal, 0.11, 0.016, 0.008)
	for i := 0; i < 4; i++ {
		bx := 0.13 + float64(i)*0.036
		accent.addOrientedBox(mcntfVec3{bx, consoleY + 0.058, cabD*0.5 + 0.082}, panelRight, panelUp, panelNormal, 0.024, 0.018, 0.010)
	}

	// Top armored vacuum chamber bowl + sliding rails.
	bowlZ := -0.02
	rotor.addCylinder(0, topY-0.025, bowlZ, 0.26, 0.27, 0.032, 28, true, true)
	accent.addTorus(0, topY+0.010, bowlZ, 0.275, 0.014, 28, 10)

	// Internal high-capacity ultracentrifuge rotor head.
	rotorAngle := rng.float64() * 2 * math.Pi
	mcntfAddRotorHead(0, topY+0.012, bowlZ, 0.215, 0.095, opts.tubes, 0.44, rotorAngle, rotor, glass, sample, rng)

	// Twin stainless slide rails along top edges.
	for _, sx := range []float64{-1, 1} {
		rotor.addBox(sx*0.32, topY+0.022, -0.02, 0.032, 0.028, cabD*0.92)
	}

	// Heavy armored sliding top door.
	doorZ := bowlZ
	if opts.open {
		doorZ = -0.36 // slid back along rails to reveal rotor bowl
	}
	housing.addBox(0, topY+0.056, doorZ, cabW*0.84, 0.055, 0.56)
	accent.addBox(0, topY+0.088, doorZ+0.22, 0.26, 0.020, 0.034) // heavy pull handle
	// Armored observation port on sliding door.
	rotor.addCylinder(0, topY+0.072, doorZ-0.02, 0.105, 0.105, 0.018, 20, true, true)
	glass.addCylinder(0, topY+0.080, doorZ-0.02, 0.088, 0.088, 0.012, 20, true, true)
}

// mcntfBuildIndustrial builds an isotope gas-centrifuge cascade of 3-6 linked vertical cylinders.
func mcntfBuildIndustrial(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	colCount := opts.tubes / 2
	if colCount < 3 {
		colCount = 3
	}
	if colCount > 6 {
		colCount = 6
	}

	const (
		spacing = 0.46
		plinthH = 0.16
		colH    = 2.35
		colR    = 0.135
	)

	spanX := float64(colCount-1) * spacing
	plinthW := spanX + 0.92

	// Concrete/steel foundation plinth with hazard accent trim.
	rotor.addBox(0, plinthH*0.5, 0, plinthW, plinthH, 0.86)
	accent.addBox(0, plinthH-0.025, 0.435, plinthW*0.96, 0.036, 0.014)

	// Vertical gas-centrifuge columns.
	for i := 0; i < colCount; i++ {
		cx := -spanX*0.5 + float64(i)*spacing
		baseY := plinthH

		// Heavy flanged motor drive base.
		rotor.addCylinder(cx, baseY, 0, colR*1.28, colR*1.22, 0.18, 20, true, true)
		accent.addTorus(cx, baseY+0.18, 0, colR*1.24, 0.016, 20, 8)

		if opts.open {
			// Translucent inspection shroud revealing spinning inner rotor drum and feed tubes.
			glass.addCylinder(cx, baseY+0.18, 0, colR, colR, colH-0.36, 20, false, false)
			// Internal spinning rotor cylinder and glowing isotope core.
			rotor.addCylinder(cx, baseY+0.24, 0, colR*0.64, colR*0.64, colH-0.48, 18, true, true)
			sample.addCylinder(cx, baseY+0.30, 0, colR*0.30, colR*0.30, colH-0.60, 12, true, true)
			// Structural side ribs around the open casing.
			for k := 0; k < 4; k++ {
				ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
				rx := cx + math.Cos(ang)*(colR+0.008)
				rz := math.Sin(ang) * (colR + 0.008)
				housing.addTube(mcntfVec3{rx, baseY + 0.18, rz}, mcntfVec3{rx, baseY + colH - 0.18, rz}, 0.012, 0.012, 8, true, true)
			}
		} else {
			// Solid brushed-aluminum vacuum cylinder casing with reinforcement rings.
			housing.addCylinder(cx, baseY+0.18, 0, colR, colR, colH-0.36, 22, true, true)
			for _, frac := range []float64{0.35, 0.65} {
				rotor.addTorus(cx, baseY+colH*frac, 0, colR+0.008, 0.012, 22, 8)
			}
		}

		// Upper magnetic bearing cap and top outlet flange.
		capY := baseY + colH - 0.18
		rotor.addCylinder(cx, capY, 0, colR*1.12, colR*0.86, 0.18, 20, true, true)

		// Analog/digital pressure gauge mounted near upper third of each cylinder.
		gaugeY := baseY + colH*0.76
		rotor.addTube(mcntfVec3{cx, gaugeY, colR}, mcntfVec3{cx, gaugeY, colR + 0.065}, 0.012, 0.012, 10, true, true)
		rotor.addTube(mcntfVec3{cx, gaugeY, colR + 0.060}, mcntfVec3{cx, gaugeY, colR + 0.082}, 0.044, 0.044, 16, true, true)
		display.addTube(mcntfVec3{cx, gaugeY, colR + 0.082}, mcntfVec3{cx, gaugeY, colR + 0.087}, 0.036, 0.036, 16, true, true)
	}

	// Overhead triple-header manifold piping (feed, product, tails) + vertical drop tees.
	topY := plinthH + colH
	headerZ := []float64{-0.16, 0.0, 0.16}
	headerY := []float64{topY + 0.24, topY + 0.38, topY + 0.24}
	for h := 0; h < 3; h++ {
		p0 := mcntfVec3{-spanX*0.5 - 0.28, headerY[h], headerZ[h]}
		p1 := mcntfVec3{spanX*0.5 + 0.28, headerY[h], headerZ[h]}
		rotor.addTube(p0, p1, 0.028, 0.028, 12, true, true)
	}

	for i := 0; i < colCount; i++ {
		cx := -spanX*0.5 + float64(i)*spacing
		for h := 0; h < 3; h++ {
			rotor.addTube(mcntfVec3{cx, topY, headerZ[h] * 0.45}, mcntfVec3{cx, headerY[h], headerZ[h]}, 0.018, 0.018, 10, true, true)
		}
		// Handwheel valve on center drop pipe.
		accent.addTorus(cx, topY+0.16, 0.055, 0.034, 0.007, 14, 6)
	}

	// Side vertical telemetry control cabinet with backlit cascade readout.
	cabX := spanX*0.5 + 0.34
	housing.addBox(cabX, plinthH+0.68, 0.14, 0.28, 1.36, 0.36)
	rotor.addBox(cabX, plinthH+1.06, 0.325, 0.22, 0.26, 0.016)
	display.addBox(cabX, plinthH+1.06, 0.335, 0.19, 0.22, 0.006)
	// Subtle status beacons on top of telemetry rack.
	sample.addCylinder(cabX-0.06, plinthH+1.36, 0.14, 0.022, 0.022, 0.055, 12, true, true)
	_ = rng.float64()
}

// mcntfBuildAerospace builds a space-agency rotating G-force astronaut training centrifuge arm.
func mcntfBuildAerospace(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	// Circular floor safety platform + warning perimeter ring.
	housing.addCylinder(0, 0, 0, 1.05, 1.02, 0.12, 28, true, true)
	accent.addTorus(0, 0.125, 0, 1.00, 0.024, 28, 8)

	// Central heavy drive pedestal & planetary gearbox tower.
	housing.addCylinder(0, 0.12, 0, 0.62, 0.52, 0.92, 16, true, true)
	rotor.addCylinder(0, 1.04, 0, 0.44, 0.44, 0.46, 20, true, true)
	// Top slip-ring telemetry column.
	rotor.addCylinder(0, 1.50, 0, 0.22, 0.18, 0.56, 16, true, true)
	display.addTorus(0, 1.92, 0, 0.19, 0.020, 18, 8)

	// Boom orientation from seed (rotated slightly in XZ plane for natural pose).
	yaw := (rng.float64() - 0.5) * 0.5
	dirX, dirZ := math.Cos(yaw), math.Sin(yaw)
	perpX, perpZ := -dirZ, dirX

	armY := 1.28
	armLen := 3.65
	counterLen := 1.45

	pt := func(along, y, side float64) mcntfVec3 {
		return mcntfVec3{
			along*dirX + side*perpX,
			y,
			along*dirZ + side*perpZ,
		}
	}

	// Main truss boom: 4 longitudinal chords + diagonal cross-bracing bays.
	bays := 6
	for _, sy := range []float64{-0.22, 0.22} {
		for _, ss := range []float64{-0.20, 0.20} {
			rotor.addTube(pt(-counterLen, armY+sy, ss), pt(armLen, armY+sy, ss), 0.036, 0.026, 10, true, true)
		}
	}
	for b := 0; b <= bays; b++ {
		t := float64(b) / float64(bays)
		along := -counterLen + t*(armLen+counterLen)
		// Vertical and horizontal bay frames.
		for _, ss := range []float64{-0.20, 0.20} {
			rotor.addTube(pt(along, armY-0.22, ss), pt(along, armY+0.22, ss), 0.020, 0.020, 8, true, true)
		}
		for _, sy := range []float64{-0.22, 0.22} {
			rotor.addTube(pt(along, armY+sy, -0.20), pt(along, armY+sy, 0.20), 0.020, 0.020, 8, true, true)
		}
		if b < bays {
			nextAlong := -counterLen + (float64(b+1)/float64(bays))*(armLen+counterLen)
			// Diagonal truss braces on both sides.
			for _, ss := range []float64{-0.20, 0.20} {
				rotor.addTube(pt(along, armY-0.22, ss), pt(nextAlong, armY+0.22, ss), 0.016, 0.016, 8, true, true)
			}
		}
	}

	// Heavy stacked counterweight block on short arm end.
	cwUx := mcntfVec3{dirX, 0, dirZ}
	cwUy := mcntfVec3{0, 1, 0}
	cwUz := mcntfVec3{perpX, 0, perpZ}
	cwCenter := pt(-counterLen-0.28, armY, 0)
	housing.addOrientedBox(cwCenter, cwUx, cwUy, cwUz, 0.62, 0.68, 0.72)
	accent.addOrientedBox(pt(-counterLen-0.59, armY, 0), cwUx, cwUy, cwUz, 0.04, 0.60, 0.66)

	// Dual-axis gimbal fork at long arm tip.
	gondolaCenter := pt(armLen+0.55, armY, 0)
	for _, ss := range []float64{-0.58, 0.58} {
		rotor.addTube(pt(armLen, armY, ss*0.35), pt(armLen+0.55, armY, ss), 0.045, 0.040, 10, true, true)
		rotor.addTube(pt(armLen+0.55, armY, ss), pt(armLen+0.55, armY, ss*0.78), 0.055, 0.055, 12, true, true)
	}

	// Spherical astronaut cockpit gondola.
	housing.addSphere(gondolaCenter.x, gondolaCenter.y, gondolaCenter.z, 0.56, 0.54, 0.52, 14, 20)
	// Equatorial structural roll-cage ring.
	rotor.addTorus(gondolaCenter.x, gondolaCenter.y, gondolaCenter.z, 0.57, 0.028, 22, 8)

	// Curved cockpit viewport canopy (pivoted upward when open).
	canopyOffsetY := 0.14
	canopyOffsetAlong := 0.34
	if opts.open {
		canopyOffsetY = 0.58
		canopyOffsetAlong = 0.10
	}
	canopyPos := pt(armLen+0.55+canopyOffsetAlong, armY+canopyOffsetY, 0)
	glass.addSphere(canopyPos.x, canopyPos.y, canopyPos.z, 0.32, 0.28, 0.34, 10, 14)

	// Biomedical telemetry vial carousel mounted on the gimbal deck.
	mcntfAddRotorHead(gondolaCenter.x, gondolaCenter.y+0.52, gondolaCenter.z, 0.18, 0.06, opts.tubes, 0.32, yaw, rotor, glass, sample, rng)

	// Flight-surgeon telemetry console grounded beside pedestal.
	consPos := pt(0, 0.52, 1.38)
	housing.addOrientedBox(consPos, cwUx, cwUy, cwUz, 0.72, 1.04, 0.44)
	dispPos := pt(0, 0.84, 1.15)
	display.addOrientedBox(dispPos, cwUx, cwUy, cwUz, 0.54, 0.28, 0.03)
}

// mcntfBuildVintage builds a retro 1950s cast-iron hand-crank clamp lab centrifuge.
func mcntfBuildVintage(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	// Cast-iron C-clamp bench mount grounded on y=0.
	housing.addBox(0, 0.016, 0, 0.14, 0.032, 0.12)      // lower foot plate
	housing.addBox(-0.055, 0.070, 0, 0.030, 0.11, 0.10) // vertical C-clamp spine
	housing.addBox(0, 0.125, 0, 0.15, 0.028, 0.11)      // upper bench lip

	// Threaded clamping screw with T-bar handle under the clamp.
	rotor.addCylinder(0.02, 0.008, 0, 0.012, 0.012, 0.105, 10, true, true)
	rotor.addTube(mcntfVec3{0.02, 0.028, -0.055}, mcntfVec3{0.02, 0.028, 0.055}, 0.007, 0.007, 8, true, true)

	// Cast-iron bevel-gear housing dome.
	gearBaseY := 0.139
	housing.addCylinder(0, gearBaseY, 0, 0.072, 0.062, 0.095, 18, true, true)
	housing.addSphere(0, gearBaseY+0.095, 0, 0.062, 0.042, 0.062, 10, 18)

	// Vintage brass tachometer nameplate on front of gear dome.
	rotor.addBox(0, gearBaseY+0.048, 0.068, 0.054, 0.036, 0.008)
	display.addCylinder(0, gearBaseY+0.048, 0.074, 0.014, 0.014, 0.004, 14, true, true)

	// Side hand-crank gear shaft, crank arm, and turned wooden handle.
	crankY := gearBaseY + 0.052
	crankAngle := rng.float64() * 2 * math.Pi
	rotor.addTube(mcntfVec3{0.062, crankY, 0}, mcntfVec3{0.115, crankY, 0}, 0.012, 0.012, 10, true, true)
	armEndY := crankY + math.Sin(crankAngle)*0.095
	armEndZ := math.Cos(crankAngle) * 0.095
	rotor.addTube(mcntfVec3{0.112, crankY, 0}, mcntfVec3{0.112, armEndY, armEndZ}, 0.009, 0.008, 8, true, true)
	accent.addTube(mcntfVec3{0.112, armEndY, armEndZ}, mcntfVec3{0.185, armEndY, armEndZ}, 0.013, 0.015, 12, true, true)

	// Vertical machined central spindle rising from gear dome.
	spindleTopY := gearBaseY + 0.255
	rotor.addCylinder(0, gearBaseY+0.12, 0, 0.014, 0.012, 0.135, 14, true, true)
	rotor.addCylinder(0, spindleTopY-0.015, 0, 0.028, 0.024, 0.032, 16, true, true)

	// Spider arms + angled brass swing-out tube buckets & glass test tubes.
	tilt := 0.58 // resting outward splay (~33 deg)
	if opts.open {
		tilt = 1.05 // swung outward (~60 deg) as during spinning/inspection
	}
	baseAng := rng.float64() * 2 * math.Pi
	armR := 0.068
	bucketLen := 0.115
	for i := 0; i < opts.tubes; i++ {
		ang := baseAng + float64(i)*(2*math.Pi/float64(opts.tubes))
		ca, sa := math.Cos(ang), math.Sin(ang)

		pivot := mcntfVec3{ca * armR, spindleTopY, sa * armR}
		rotor.addTube(mcntfVec3{0, spindleTopY, 0}, pivot, 0.007, 0.007, 8, true, true)

		// Bucket direction: swings outward & downward from pivot.
		bDir := mcntfVec3{ca * math.Sin(tilt), -math.Cos(tilt), sa * math.Sin(tilt)}.norm()
		bEnd := mcntfAdd(pivot, mcntfScale(bDir, bucketLen))
		// Brass bucket sleeve.
		rotor.addTube(pivot, mcntfAdd(pivot, mcntfScale(bDir, bucketLen*0.72)), 0.015, 0.013, 12, true, true)
		// Glass test tube protruding from top & bottom of sleeve.
		tubeTop := mcntfAdd(pivot, mcntfScale(bDir, -0.028))
		glass.addTube(tubeTop, bEnd, 0.011, 0.010, 12, true, true)
		// Sample reagent liquid inside lower half + stopper at top.
		sample.addTube(mcntfAdd(pivot, mcntfScale(bDir, bucketLen*0.25)), mcntfAdd(pivot, mcntfScale(bDir, bucketLen*0.92)), 0.0085, 0.008, 10, true, true)
		accent.addTube(mcntfAdd(tubeTop, mcntfScale(bDir, -0.012)), mcntfAdd(tubeTop, mcntfScale(bDir, 0.006)), 0.012, 0.010, 10, true, true)
	}
}

// mcntfBuildSciFi builds a futuristic bio-synthesis rotary centrifuge pod with holographic display.
func mcntfBuildSciFi(opts mcntfOptions, rng *mcntfRNG, housing, accent, rotor, glass, sample, display *mcntfSubmesh) {
	// Octagonal/cylindrical armored bio-containment base + 4 stabilizer legs.
	housing.addCylinder(0, 0, 0, 0.56, 0.48, 0.18, 8, true, true)
	accent.addCylinder(0, 0.18, 0, 0.46, 0.42, 0.24, 8, true, true)
	display.addTorus(0, 0.21, 0, 0.465, 0.016, 24, 8) // glowing energy ring

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := mcntfVec3{ca * 0.62, 0.04, sa * 0.62}
		hip := mcntfVec3{ca * 0.42, 0.34, sa * 0.42}
		housing.addTube(foot, hip, 0.055, 0.042, 8, true, true)
		rotor.addCylinder(foot.x, 0, foot.z, 0.075, 0.062, 0.045, 8, true, true)
	}

	// Central magnetic levitation rotor column.
	deckY := 0.42
	rotor.addCylinder(0, deckY, 0, 0.11, 0.09, 0.72, 16, true, true)
	display.addTorus(0, deckY+0.04, 0, 0.30, 0.012, 24, 8)
	display.addTorus(0, deckY+0.68, 0, 0.28, 0.012, 24, 8)

	// Rotary specimen carousel with vertical translucent glowing bio-vials.
	baseAng := rng.float64() * 2 * math.Pi
	carouselR := 0.26
	rotor.addCylinder(0, deckY+0.06, 0, carouselR+0.06, carouselR+0.05, 0.036, 24, true, true)
	rotor.addCylinder(0, deckY+0.58, 0, carouselR+0.05, carouselR+0.04, 0.032, 24, true, true)

	for i := 0; i < opts.tubes; i++ {
		ang := baseAng + float64(i)*(2*math.Pi/float64(opts.tubes))
		vx := math.Cos(ang) * carouselR
		vz := math.Sin(ang) * carouselR
		// Lower and upper metallic vial caps.
		rotor.addCylinder(vx, deckY+0.09, vz, 0.036, 0.036, 0.045, 12, true, true)
		rotor.addCylinder(vx, deckY+0.535, vz, 0.036, 0.036, 0.045, 12, true, true)
		// Translucent glass containment tube.
		glass.addCylinder(vx, deckY+0.135, vz, 0.032, 0.032, 0.40, 12, true, true)
		// Glowing bio-specimen liquid core (varied fill level by seed).
		fillH := 0.22 + rng.float64()*0.13
		sample.addCylinder(vx, deckY+0.145, vz, 0.022, 0.022, fillH, 10, true, true)
	}

	// Upper bio-containment cap & segmented translucent canopy.
	capY := deckY + 0.72
	if opts.open {
		// Raised crown + splayed open containment petals exposing the specimen carousel.
		housing.addCylinder(0, capY+0.26, 0, 0.32, 0.20, 0.14, 8, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := mcntfVec3{ca * 0.34, capY + 0.24, sa * 0.34}
			p1 := mcntfVec3{ca * 0.58, capY - 0.12, sa * 0.58}
			housing.addTube(p0, p1, 0.026, 0.020, 8, true, true)
			glass.addTube(mcntfVec3{ca * 0.36, capY + 0.20, sa * 0.36}, mcntfVec3{ca * 0.54, capY - 0.08, sa * 0.54}, 0.085, 0.075, 6, true, true)
		}
	} else {
		// Closed translucent containment cylinder + domed armored cap.
		glass.addCylinder(0, deckY+0.04, 0, 0.38, 0.36, 0.70, 24, false, false)
		housing.addCylinder(0, capY, 0, 0.38, 0.24, 0.16, 8, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			housing.addTube(mcntfVec3{ca * 0.39, deckY + 0.04, sa * 0.39}, mcntfVec3{ca * 0.37, capY + 0.02, sa * 0.37}, 0.022, 0.022, 8, true, true)
		}
	}

	// Front holographic display emitter pedestal & floating holo screen.
	accent.addBox(0, 0.42, 0.54, 0.26, 0.10, 0.14)
	rotor.addCylinder(0, 0.47, 0.56, 0.042, 0.032, 0.035, 12, true, true)
	holoNormal := mcntfVec3{0, 0.35, 0.94}.norm()
	holoRight := mcntfVec3{1, 0, 0}
	holoUp := mcntfCross(holoNormal, holoRight).norm()
	holoPos := mcntfVec3{0, 0.74, 0.62}
	display.addOrientedBox(holoPos, holoRight, holoUp, holoNormal, 0.38, 0.22, 0.008)
	display.addTorus(0, 0.53, 0.56, 0.075, 0.008, 16, 6)
}

// mcntfAddRotorHead constructs a detailed machined radial rotor head with angled sample vials.
func mcntfAddRotorHead(cx, cy, cz, outerR, height float64, tubes int, tiltRad, angleOffset float64, rotor, glass, sample *mcntfSubmesh, rng *mcntfRNG) {
	// Machined anodized rotor disc + central spindle & locking knob.
	rotor.addCylinder(cx, cy, cz, outerR, outerR*0.86, height*0.72, 24, true, true)
	rotor.addCylinder(cx, cy+height*0.72, cz, outerR*0.26, outerR*0.20, height*0.52, 16, true, true)

	ringR := outerR * 0.66
	vialLen := height * 1.45
	vialR := math.Min(outerR*0.14, (2*math.Pi*ringR/float64(tubes))*0.34)
	if vialR < 0.008 {
		vialR = 0.008
	}

	for i := 0; i < tubes; i++ {
		ang := angleOffset + float64(i)*(2*math.Pi/float64(tubes))
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Sample tube leans outward from center towards bottom.
		topPt := mcntfVec3{cx + ca*(ringR-vialLen*0.35*math.Sin(tiltRad)), cy + height*0.95, cz + sa*(ringR-vialLen*0.35*math.Sin(tiltRad))}
		dir := mcntfVec3{ca * math.Sin(tiltRad), -math.Cos(tiltRad), sa * math.Sin(tiltRad)}.norm()
		botPt := mcntfAdd(topPt, mcntfScale(dir, vialLen))

		// Translucent glass/polymer vial body.
		glass.addTube(topPt, botPt, vialR, vialR*0.82, 10, true, true)

		// Colored liquid fill inside lower portion of vial.
		fillFrac := 0.42 + rng.float64()*0.30
		liqStart := mcntfAdd(topPt, mcntfScale(dir, vialLen*(1.0-fillFrac)))
		sample.addTube(liqStart, mcntfAdd(topPt, mcntfScale(dir, vialLen*0.94)), vialR*0.76, vialR*0.64, 8, true, true)

		// Color-coded snap cap at top of vial.
		capTop := mcntfAdd(topPt, mcntfScale(dir, -vialR*0.95))
		capBot := mcntfAdd(topPt, mcntfScale(dir, vialR*0.35))
		sample.addTube(capTop, capBot, vialR*1.18, vialR*1.14, 10, true, true)
	}
}

// ---------------------------------------------------------------------------
// Submesh & primitive geometry helpers
// ---------------------------------------------------------------------------

type mcntfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcntfSubmesh) addVert(p, n mcntfVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcntfSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcntfSubmesh) addQuad(p0, p1, p2, p3 mcntfVec3) {
	n := mcntfTriNormal(p0, p1, p2)
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 1, 1)
	i3 := s.addVert(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcntfSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		mcntfVec3{cx, cy, cz},
		mcntfVec3{1, 0, 0},
		mcntfVec3{0, 1, 0},
		mcntfVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (s *mcntfSubmesh) addOrientedBox(center, ux, uy, uz mcntfVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mcntfVec3 {
		return mcntfAdd(center, mcntfAdd(mcntfScale(ux, ax*hx), mcntfAdd(mcntfScale(uy, ay*hy), mcntfScale(uz, az*hz))))
	}
	// +Z front
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1))
	// -Z back
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1))
	// +X right
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1))
	// -X left
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1))
	// +Y top
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1))
	// -Y bottom
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1))
}

// addWedge adds a control-panel wedge sloping downward toward +Z.
func (s *mcntfSubmesh) addWedge(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// Back top is full height; front top is 35% height.
	yBot := cy - hy
	yTopBack := cy + hy
	yTopFront := cy - hy + sy*0.35

	b0 := mcntfVec3{cx - hx, yBot, cz - hz}
	b1 := mcntfVec3{cx + hx, yBot, cz - hz}
	b2 := mcntfVec3{cx + hx, yBot, cz + hz}
	b3 := mcntfVec3{cx - hx, yBot, cz + hz}

	t0 := mcntfVec3{cx - hx, yTopBack, cz - hz}
	t1 := mcntfVec3{cx + hx, yTopBack, cz - hz}
	t2 := mcntfVec3{cx + hx, yTopFront, cz + hz}
	t3 := mcntfVec3{cx - hx, yTopFront, cz + hz}

	s.addQuad(b3, b2, t2, t3) // front vertical lip
	s.addQuad(b1, b0, t0, t1) // back
	s.addQuad(t3, t2, t1, t0) // sloped top panel
	s.addQuad(b0, b1, b2, b3) // bottom
	s.addQuad(b2, b1, t1, t2) // right
	s.addQuad(b0, b3, t3, t0) // left
}

func (s *mcntfSubmesh) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	s.addTube(mcntfVec3{cx, y0, cz}, mcntfVec3{cx, y0 + height, cz}, rBot, rTop, segs, capBot, capTop)
}

func (s *mcntfSubmesh) addTube(p0, p1 mcntfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcntfSub(p1, p0)
	length := axis.len()
	if length <= 1e-9 || segs < 3 {
		return
	}
	dir := mcntfScale(axis, 1.0/length)
	u, v := mcntfOrthonormalBasis(dir)

	ring0 := make([]mcntfVec3, segs)
	ring1 := make([]mcntfVec3, segs)
	radN := make([]mcntfVec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcntfAdd(mcntfScale(u, ca), mcntfScale(v, sa))
		ring0[i] = mcntfAdd(p0, mcntfScale(radial, r0))
		ring1[i] = mcntfAdd(p1, mcntfScale(radial, r1))
		radN[i] = mcntfAdd(radial, mcntfScale(dir, slope)).norm()
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v0 := s.addVert(ring0[i], radN[i], u0, 0)
		v1 := s.addVert(ring0[j], radN[j], u1, 0)
		v2 := s.addVert(ring1[j], radN[j], u1, 1)
		v3 := s.addVert(ring1[i], radN[i], u0, 1)
		s.addTri(v0, v1, v2)
		s.addTri(v0, v2, v3)
	}

	if cap0 && r0 > 1e-9 {
		n0 := mcntfScale(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			capVerts[i] = s.addVert(ring0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(cIdx, capVerts[j], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-9 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			capVerts[i] = s.addVert(ring1[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(cIdx, capVerts[i], capVerts[j])
		}
	}
}

func (s *mcntfSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mcntfVec3{cx + r*ct, cy + minorR*sp, cz + r*st}
			n := mcntfVec3{cp * ct, sp, cp * st}.norm()
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := baseIdx + uint32(i+1)*stride + uint32(j+1)
			d := baseIdx + uint32(i)*stride + uint32(j+1)
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}
}

func (s *mcntfSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 3 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mcntfVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := mcntfVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}.norm()
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := baseIdx + uint32(i+1)*stride + uint32(j+1)
			d := baseIdx + uint32(i)*stride + uint32(j+1)
			if i > 0 {
				s.addTri(a, b, d)
			}
			if i < latSegs-1 {
				s.addTri(b, c, d)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, and file I/O helpers
// ---------------------------------------------------------------------------

type mcntfVec3 struct {
	x, y, z float64
}

func (v mcntfVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcntfVec3) norm() mcntfVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mcntfVec3{0, 1, 0}
	}
	return mcntfVec3{v.x / l, v.y / l, v.z / l}
}

func mcntfAdd(a, b mcntfVec3) mcntfVec3 {
	return mcntfVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mcntfSub(a, b mcntfVec3) mcntfVec3 {
	return mcntfVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mcntfScale(a mcntfVec3, s float64) mcntfVec3 {
	return mcntfVec3{a.x * s, a.y * s, a.z * s}
}

func mcntfCross(a, b mcntfVec3) mcntfVec3 {
	return mcntfVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcntfTriNormal(a, b, c mcntfVec3) mcntfVec3 {
	return mcntfCross(mcntfSub(b, a), mcntfSub(c, a)).norm()
}

func mcntfOrthonormalBasis(dir mcntfVec3) (mcntfVec3, mcntfVec3) {
	ref := mcntfVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.9 {
		ref = mcntfVec3{1, 0, 0}
	}
	u := mcntfCross(ref, dir).norm()
	v := mcntfCross(dir, u).norm()
	return u, v
}

type mcntfRNG struct {
	state uint64
}

func mcntfNewRNG(seed int64) *mcntfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcntfRNG{state: s}
}

func (r *mcntfRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcntfRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcntfCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcntfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcntfCleanZero(v[0]), mcntfCleanZero(v[1]), mcntfCleanZero(v[2])}
}

func mcntfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcentrifuge-*.tmp")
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
