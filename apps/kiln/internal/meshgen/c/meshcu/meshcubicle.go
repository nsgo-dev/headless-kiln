package meshcu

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcblDefaultPreset   = "standard"
	mcblDefaultScale    = 1.0
	mcblDefaultChair    = true
	mcblDefaultMonitors = 2
	mcblDefaultLit      = true
	mcblDefaultColor    = "gray"
	mcblDefaultSeed     = int64(1)

	mcblMinMonitors = 1
	mcblMaxMonitors = 3
)

var MeshcubicleCommand = &clikit.Command{
	Name:    "meshcubicle",
	Summary: "Generate procedural modular corporate office cubicle workstation GLBs (standard, quad, retro, modern, callcenter, security)",
	Define:  mcblDefine,
}

type mcblOptions struct {
	Preset   string
	Scale    float64
	Chair    bool
	Monitors int
	Lit      bool
	Color    string
	Seed     int64
}

type mcblReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Chair     bool       `json:"chair"`
	Monitors  int        `json:"monitors"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcblResult struct {
	clikit.Result
	mcblReport
}

func mcblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		chair    bool
		monitors int
		lit      bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcblDefaultPreset, "cubicle `style`: standard, quad, retro, modern, callcenter, or security")
	fs.Float64Var(&scale, "scale", mcblDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&chair, "chair", mcblDefaultChair, "include ergonomic rolling office chair")
	fs.IntVar(&monitors, "monitors", mcblDefaultMonitors, "number of computer `monitors` per workstation (1..3)")
	fs.BoolVar(&lit, "lit", mcblDefaultLit, "enable emissive computer screens, task lights, and badge readers")
	fs.StringVar(&color, "color", mcblDefaultColor, "acoustic fabric partition `color`: gray, blue, beige, charcoal, or green")
	fs.Int64Var(&seed, "seed", mcblDefaultSeed, "deterministic PRNG `seed` for prop, binder, and sticky note variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cubicle takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cubicle needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mcblValidPreset(preset) {
			return clikit.Usagef("-style must be standard, quad, retro, modern, callcenter, or security, got %q", preset)
		}

		if !mcblIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if monitors < mcblMinMonitors || monitors > mcblMaxMonitors {
			return clikit.Usagef("-monitors must be in [%d, %d], got %d", mcblMinMonitors, mcblMaxMonitors, monitors)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if !mcblValidColor(color) {
			return clikit.Usagef("-color must be gray, blue, beige, charcoal, or green, got %q", color)
		}

		opts := mcblOptions{
			Preset:   preset,
			Scale:    scale,
			Chair:    chair,
			Monitors: monitors,
			Lit:      lit,
			Color:    color,
			Seed:     seed,
		}

		rep, err := mcblWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcblResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcubicle"},
			mcblReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, chair=%t, monitors=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Chair, rep.Monitors, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcblValidPreset(p string) bool {
	switch p {
	case "standard", "quad", "retro", "modern", "callcenter", "security":
		return true
	default:
		return false
	}
}

func mcblValidColor(c string) bool {
	switch c {
	case "gray", "blue", "beige", "charcoal", "green":
		return true
	default:
		return false
	}
}

func mcblNormalizeOptions(opts mcblOptions) (mcblOptions, error) {
	opts.Preset = strings.ToLower(strings.TrimSpace(opts.Preset))
	if opts.Preset == "" {
		opts.Preset = mcblDefaultPreset
	}
	if !mcblValidPreset(opts.Preset) {
		return mcblOptions{}, fmt.Errorf("gen mesh cubicle: unknown style %q", opts.Preset)
	}
	if !mcblIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mcblOptions{}, fmt.Errorf("gen mesh cubicle: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Monitors < mcblMinMonitors || opts.Monitors > mcblMaxMonitors {
		return mcblOptions{}, fmt.Errorf("gen mesh cubicle: monitors must be in [%d, %d], got %d", mcblMinMonitors, mcblMaxMonitors, opts.Monitors)
	}
	opts.Color = strings.ToLower(strings.TrimSpace(opts.Color))
	if opts.Color == "" {
		opts.Color = mcblDefaultColor
	}
	if !mcblValidColor(opts.Color) {
		return mcblOptions{}, fmt.Errorf("gen mesh cubicle: unknown color %q", opts.Color)
	}
	return opts, nil
}

type mcblMaterials struct {
	fabric  *mcblSubmesh
	trim    *mcblSubmesh
	glass   *mcblSubmesh
	desktop *mcblSubmesh
	dark    *mcblSubmesh
	screen  *mcblSubmesh
	notes   *mcblSubmesh
	props   *mcblSubmesh
}

func mcblBuild(opts mcblOptions) (*scenemodel.Built, mcblReport, error) {
	cfg, err := mcblNormalizeOptions(opts)
	if err != nil {
		return nil, mcblReport{}, err
	}

	mats := &mcblMaterials{
		fabric:  &mcblSubmesh{},
		trim:    &mcblSubmesh{},
		glass:   &mcblSubmesh{},
		desktop: &mcblSubmesh{},
		dark:    &mcblSubmesh{},
		screen:  &mcblSubmesh{},
		notes:   &mcblSubmesh{},
		props:   &mcblSubmesh{},
	}
	rng := mcblNewRNG(cfg.Seed)

	switch cfg.Preset {
	case "standard":
		mcblBuildStandard(cfg, rng, mats, mcblIdentityFrame())
	case "quad":
		mcblBuildQuad(cfg, rng, mats)
	case "retro":
		mcblBuildRetro(cfg, rng, mats)
	case "modern":
		mcblBuildModern(cfg, rng, mats)
	case "callcenter":
		mcblBuildCallCenter(cfg, rng, mats)
	case "security":
		mcblBuildSecurity(cfg, rng, mats)
	}

	allMeshes := []*mcblSubmesh{
		mats.fabric, mats.trim, mats.glass, mats.desktop,
		mats.dark, mats.screen, mats.notes, mats.props,
	}
	mcblGroundAndScale(allMeshes, cfg.Scale)

	specs := mcblBuildMaterialSpecs(cfg, mats)
	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   sp.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cubicle")
	if err := root.AddChild(node); err != nil {
		return nil, mcblReport{}, fmt.Errorf("gen mesh cubicle: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cubicle": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cubicle",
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

	rep := mcblReport{
		Preset:    cfg.Preset,
		Color:     cfg.Color,
		Scale:     cfg.Scale,
		Chair:     cfg.Chair,
		Monitors:  cfg.Monitors,
		Lit:       cfg.Lit,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcblCleanVec3(bMin),
		BoundsMax: mcblCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcblWriteGLB(outPath string, opts mcblOptions) (mcblReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcblReport{}, errors.New("gen mesh cubicle: output path is required")
	}

	built, rep, err := mcblBuild(opts)
	if err != nil {
		return mcblReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcblReport{}, fmt.Errorf("gen mesh cubicle: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcblReport{}, fmt.Errorf("gen mesh cubicle: mkdir: %w", err)
	}
	if err := mcblWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcblReport{}, fmt.Errorf("gen mesh cubicle: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mcblPartSpec struct {
	mesh *mcblSubmesh
	mat  scenemodel.Material
}

func mcblFabricLinearRGB(color string) [3]float32 {
	switch color {
	case "blue":
		return mcblSRGB(0.24, 0.36, 0.52)
	case "beige":
		return mcblSRGB(0.68, 0.62, 0.52)
	case "charcoal":
		return mcblSRGB(0.22, 0.24, 0.27)
	case "green":
		return mcblSRGB(0.28, 0.44, 0.36)
	default: // gray
		return mcblSRGB(0.48, 0.50, 0.53)
	}
}

func mcblBuildMaterialSpecs(cfg mcblOptions, mats *mcblMaterials) []mcblPartSpec {
	fabricRGB := mcblFabricLinearRGB(cfg.Color)
	trimRGB := mcblSRGB(0.72, 0.74, 0.77)
	glassRGB := mcblSRGB(0.76, 0.86, 0.91)
	desktopRGB := mcblSRGB(0.78, 0.70, 0.58) // light oak laminate
	darkRGB := mcblSRGB(0.14, 0.15, 0.17)
	notesRGB := mcblSRGB(0.96, 0.84, 0.28)
	propsRGB := mcblSRGB(0.74, 0.26, 0.22)
	screenBase := mcblSRGB(0.08, 0.10, 0.13)
	screenGlow := mcblSRGB(0.32, 0.66, 0.96)
	glowGain := float32(1.9)

	switch cfg.Preset {
	case "retro":
		desktopRGB = mcblSRGB(0.76, 0.73, 0.65)
		trimRGB = mcblSRGB(0.56, 0.54, 0.48)
		darkRGB = mcblSRGB(0.66, 0.63, 0.55) // 1990s putty-beige plastics
		propsRGB = mcblSRGB(0.24, 0.44, 0.52)
		screenGlow = mcblSRGB(0.28, 0.86, 0.48) // green phosphor CRT glow
		glowGain = 1.8
	case "modern":
		desktopRGB = mcblSRGB(0.84, 0.74, 0.58) // warm Scandinavian oak
		trimRGB = mcblSRGB(0.82, 0.83, 0.85)
		propsRGB = mcblSRGB(0.26, 0.54, 0.30) // potted plant & accents
		screenGlow = mcblSRGB(0.42, 0.74, 0.98)
		glowGain = 2.0
	case "callcenter":
		desktopRGB = mcblSRGB(0.84, 0.85, 0.87) // crisp white-gray laminate
		propsRGB = mcblSRGB(0.20, 0.48, 0.72)
		screenGlow = mcblSRGB(0.34, 0.70, 0.94)
		glowGain = 1.8
	case "security":
		desktopRGB = mcblSRGB(0.24, 0.26, 0.30) // dark tactical console laminate
		trimRGB = mcblSRGB(0.36, 0.39, 0.44)
		glassRGB = mcblSRGB(0.62, 0.78, 0.86)
		propsRGB = mcblSRGB(0.82, 0.34, 0.16)
		screenGlow = mcblSRGB(0.18, 0.84, 0.92) // tactical cyan CCTV feed
		glowGain = 2.3
	}

	screenMat := scenemodel.Material{
		Name:      "cubicle_screen",
		BaseColor: math3d.Vec4{X: screenBase[0], Y: screenBase[1], Z: screenBase[2], W: 1.0},
		Roughness: 0.14,
		Metallic:  0.08,
	}
	if cfg.Lit {
		screenMat.BaseColor = math3d.Vec4{X: screenGlow[0], Y: screenGlow[1], Z: screenGlow[2], W: 1.0}
		screenMat.Emissive = math3d.Vec3{
			X: screenGlow[0] * glowGain,
			Y: screenGlow[1] * glowGain,
			Z: screenGlow[2] * glowGain,
		}
	}

	return []mcblPartSpec{
		{
			mesh: mats.fabric,
			mat: scenemodel.Material{
				Name:      "cubicle_fabric",
				BaseColor: math3d.Vec4{X: fabricRGB[0], Y: fabricRGB[1], Z: fabricRGB[2], W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			mesh: mats.trim,
			mat: scenemodel.Material{
				Name:      "cubicle_trim",
				BaseColor: math3d.Vec4{X: trimRGB[0], Y: trimRGB[1], Z: trimRGB[2], W: 1.0},
				Roughness: 0.30,
				Metallic:  0.84,
			},
		},
		{
			mesh: mats.glass,
			mat: scenemodel.Material{
				Name:      "cubicle_glass",
				BaseColor: math3d.Vec4{X: glassRGB[0], Y: glassRGB[1], Z: glassRGB[2], W: 1.0},
				Roughness: 0.22,
				Metallic:  0.06,
			},
		},
		{
			mesh: mats.desktop,
			mat: scenemodel.Material{
				Name:      "cubicle_desktop",
				BaseColor: math3d.Vec4{X: desktopRGB[0], Y: desktopRGB[1], Z: desktopRGB[2], W: 1.0},
				Roughness: 0.46,
				Metallic:  0.04,
			},
		},
		{
			mesh: mats.dark,
			mat: scenemodel.Material{
				Name:      "cubicle_dark",
				BaseColor: math3d.Vec4{X: darkRGB[0], Y: darkRGB[1], Z: darkRGB[2], W: 1.0},
				Roughness: 0.54,
				Metallic:  0.12,
			},
		},
		{
			mesh: mats.screen,
			mat:  screenMat,
		},
		{
			mesh: mats.notes,
			mat: scenemodel.Material{
				Name:      "cubicle_notes",
				BaseColor: math3d.Vec4{X: notesRGB[0], Y: notesRGB[1], Z: notesRGB[2], W: 1.0},
				Roughness: 0.72,
				Metallic:  0.0,
			},
		},
		{
			mesh: mats.props,
			mat: scenemodel.Material{
				Name:      "cubicle_props",
				BaseColor: math3d.Vec4{X: propsRGB[0], Y: propsRGB[1], Z: propsRGB[2], W: 1.0},
				Roughness: 0.44,
				Metallic:  0.06,
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Preset Builders
// -----------------------------------------------------------------------------

// mcblBuildStandard builds a classic 3-sided aluminum-framed fabric cubicle with
// L-shaped workdesk, overhead binder hutch, rolling file pedestal, dual/multi
// widescreen monitors, keyboard/mouse, desk phone, coffee mug, pinned sticky
// notes, and optional ergonomic mesh rolling swivel chair.
func mcblBuildStandard(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials, f mcblFrame) {
	const (
		bayW    = 1.82
		bayD    = 1.72
		wallH   = 1.24
		glassH  = 0.24
		panelT  = 0.065
		deskY   = 0.74
		deskT   = 0.036
		mainD   = 0.68
		returnW = 0.56
	)

	halfW := bayW * 0.5
	backZ := -bayD * 0.5

	// Back partition wall + frosted glass topper.
	mcblAddPartitionWall(f, mats, 0, backZ, bayW, wallH, panelT, glassH, true, 0)
	// Left partition wall (full depth).
	mcblAddPartitionWall(f, mats, -halfW, 0, bayD, wallH, panelT, glassH, true, math.Pi*0.5)
	// Right partition wall (partial depth for ergonomic entry).
	rightLen := bayD * 0.72
	rightZ := backZ + rightLen*0.5
	mcblAddPartitionWall(f, mats, halfW, rightZ, rightLen, wallH, panelT, glassH, true, math.Pi*0.5)

	// Corner anodized posts.
	postH := wallH + glassH + 0.02
	f.addBox(mats.trim, -halfW, postH*0.5, backZ, panelT+0.014, postH, panelT+0.014)
	f.addBox(mats.trim, halfW, postH*0.5, backZ, panelT+0.014, postH, panelT+0.014)
	f.addBox(mats.trim, -halfW, postH*0.5, bayD*0.5, panelT+0.014, postH, panelT+0.014)
	f.addBox(mats.trim, halfW, postH*0.5, backZ+rightLen, panelT+0.014, postH, panelT+0.014)

	// L-shaped laminate workdesk.
	mainW := bayW - panelT*1.2
	mainZ := backZ + panelT*0.5 + mainD*0.5
	f.addBox(mats.desktop, 0, deskY-deskT*0.5, mainZ, mainW, deskT, mainD)

	// Left return wing extending forward.
	returnLen := bayD - panelT - mainD - 0.14
	returnX := -halfW + panelT*0.5 + returnW*0.5
	returnZ := backZ + panelT*0.5 + mainD + returnLen*0.5
	f.addBox(mats.desktop, returnX, deskY-deskT*0.5, returnZ, returnW, deskT, returnLen)

	// Desk aluminum support legs and under-desk modesty crossbar.
	legH := deskY - deskT
	f.addBox(mats.trim, -halfW+0.12, legH*0.5, returnZ+returnLen*0.5-0.06, 0.045, legH, 0.045)
	f.addBox(mats.trim, returnX+returnW*0.5-0.05, legH*0.5, returnZ+returnLen*0.5-0.06, 0.045, legH, 0.045)
	f.addBox(mats.trim, halfW-0.09, legH*0.5, mainZ+mainD*0.5-0.06, 0.045, legH, 0.045)
	f.addBox(mats.trim, 0, deskY-0.14, backZ+panelT*0.5+0.06, mainW-0.12, 0.18, 0.024)

	// Overhead binder hutch mounted along back partition.
	mcblAddOverheadHutch(f, mats, rng, 0.06, 1.12, backZ+panelT*0.5+0.16, 1.24, 0.28, 0.30, cfg.Lit)

	// Rolling 3-drawer file pedestal under right side of main desk.
	mcblAddFilePedestal(f, mats, halfW-panelT*0.5-0.24, 0, mainZ+0.04, 0.42, 0.62, 0.52)

	// Computer monitors (1..3) along back desk.
	mcblAddMonitorArray(f, mats, 0.08, deskY, backZ+panelT*0.5+0.18, cfg.Monitors, false, false)

	// Keyboard and mouse centered in front of monitors.
	mcblAddKeyboardMouse(f, mats, 0.08, deskY, mainZ+0.14, 0)

	// Desk phone on left return wing.
	mcblAddDeskPhone(f, mats, returnX+0.02, deskY, returnZ-0.06, 0.38)

	// Coffee mug on right front corner of desk.
	mcblAddCoffeeMug(f, mats, 0.56+rng.rangeFloat(-0.04, 0.04), deskY, mainZ+0.16+rng.rangeFloat(-0.03, 0.03))

	// Pinned sticky notes on back and left fabric partitions.
	mcblAddStickyNotesWall(f, mats, rng, -0.58, 0.94, backZ+panelT*0.5+0.004, 5, 0)
	mcblAddStickyNotesWall(f, mats, rng, -halfW+panelT*0.5+0.004, 0.96, returnZ-0.10, 4, math.Pi*0.5)

	// Optional ergonomic rolling swivel chair.
	if cfg.Chair {
		chairYaw := -0.18 + rng.rangeFloat(-0.22, 0.22)
		chairFrame := f.compose(0.14+rng.rangeFloat(-0.04, 0.04), 0, mainZ+0.58+rng.rangeFloat(-0.04, 0.04), chairYaw)
		mcblAddOfficeChair(chairFrame, mats, 1.0, false)
	}
}

// mcblBuildQuad builds a 4-seat modular back-to-back corporate floor-plan cubicle
// island cluster around a central partition cross.
func mcblBuildQuad(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials) {
	const (
		bayW   = 1.72
		bayD   = 1.62
		wallH  = 1.24
		glassH = 0.24
		panelT = 0.065
	)

	// Central cross spine partitions (X axis and Z axis).
	mcblAddPartitionWall(mcblIdentityFrame(), mats, 0, 0, bayW*2+panelT, wallH, panelT, glassH, true, 0)
	mcblAddPartitionWall(mcblIdentityFrame(), mats, 0, 0, bayD*2+panelT, wallH, panelT, glassH, true, math.Pi*0.5)

	// Central and perimeter aluminum posts.
	postH := wallH + glassH + 0.02
	id := mcblIdentityFrame()
	id.addBox(mats.trim, 0, postH*0.5, 0, panelT+0.02, postH, panelT+0.02)
	id.addBox(mats.trim, -bayW, postH*0.5, 0, panelT+0.014, postH, panelT+0.014)
	id.addBox(mats.trim, bayW, postH*0.5, 0, panelT+0.014, postH, panelT+0.014)
	id.addBox(mats.trim, 0, postH*0.5, -bayD, panelT+0.014, postH, panelT+0.014)
	id.addBox(mats.trim, 0, postH*0.5, bayD, panelT+0.014, postH, panelT+0.014)

	// Populate four modular quadrant workstations facing outward from the spine.
	quadrants := []struct {
		ox, oz, yaw float64
	}{
		{-bayW * 0.5, bayD * 0.5, 0},
		{bayW * 0.5, bayD * 0.5, 0},
		{-bayW * 0.5, -bayD * 0.5, math.Pi},
		{bayW * 0.5, -bayD * 0.5, math.Pi},
	}

	for i, q := range quadrants {
		qf := mcblFrameFrom(q.ox, 0, q.oz, q.yaw)
		mcblBuildQuadBay(cfg, rng, mats, qf, bayW, bayD, panelT, i%2 == 0)
	}
}

func mcblBuildQuadBay(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials, f mcblFrame, bayW, bayD, panelT float64, leftSpine bool) {
	const (
		deskY   = 0.74
		deskT   = 0.036
		mainD   = 0.64
		returnW = 0.52
	)
	halfW := bayW * 0.5
	backZ := -bayD * 0.5

	// Main desk along central spine.
	mainW := bayW - panelT*1.1
	mainZ := backZ + panelT*0.5 + mainD*0.5
	f.addBox(mats.desktop, 0, deskY-deskT*0.5, mainZ, mainW, deskT, mainD)

	// Return wing hugs the perpendicular center wall.
	sideSign := 1.0
	if leftSpine {
		sideSign = -1.0
	}
	returnLen := bayD - panelT - mainD - 0.16
	returnX := sideSign * (halfW - panelT*0.5 - returnW*0.5)
	returnZ := backZ + panelT*0.5 + mainD + returnLen*0.5
	f.addBox(mats.desktop, returnX, deskY-deskT*0.5, returnZ, returnW, deskT, returnLen)

	// Support legs.
	legH := deskY - deskT
	f.addBox(mats.trim, returnX, legH*0.5, returnZ+returnLen*0.5-0.06, 0.042, legH, 0.042)
	f.addBox(mats.trim, -sideSign*(halfW-0.10), legH*0.5, mainZ+mainD*0.5-0.06, 0.042, legH, 0.042)

	// Overhead hutch & binders.
	mcblAddOverheadHutch(f, mats, rng, -sideSign*0.06, 1.12, backZ+panelT*0.5+0.15, 1.12, 0.26, 0.28, cfg.Lit)

	// Rolling file pedestal on outer side.
	mcblAddFilePedestal(f, mats, -sideSign*(halfW-0.28), 0, mainZ+0.04, 0.40, 0.62, 0.50)

	// Monitors, keyboard, phone, mug, sticky notes.
	mcblAddMonitorArray(f, mats, -sideSign*0.04, deskY, backZ+panelT*0.5+0.18, cfg.Monitors, false, false)
	mcblAddKeyboardMouse(f, mats, -sideSign*0.04, deskY, mainZ+0.12, 0)
	mcblAddDeskPhone(f, mats, returnX, deskY, returnZ-0.04, sideSign*-0.35)
	mcblAddCoffeeMug(f, mats, -sideSign*0.48+rng.rangeFloat(-0.03, 0.03), deskY, mainZ+0.16)
	mcblAddStickyNotesWall(f, mats, rng, sideSign*0.48, 0.94, backZ+panelT*0.5+0.004, 4, 0)

	if cfg.Chair {
		chairYaw := rng.rangeFloat(-0.28, 0.28)
		cf := f.compose(-sideSign*0.08+rng.rangeFloat(-0.04, 0.04), 0, mainZ+0.54+rng.rangeFloat(-0.03, 0.03), chairYaw)
		mcblAddOfficeChair(cf, mats, 1.0, false)
	}
}

// mcblBuildRetro builds a 1990s beige-fabric cubicle with chunky CRT monitors,
// beige desktop tower, rotary rolodex, corded desk phone, and binders.
func mcblBuildRetro(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials) {
	f := mcblIdentityFrame()
	const (
		bayW   = 1.76
		bayD   = 1.66
		wallH  = 1.44
		panelT = 0.08
		deskY  = 0.73
		deskT  = 0.042
		mainD  = 0.76
	)

	halfW := bayW * 0.5
	backZ := -bayD * 0.5

	// Thick solid 1990s fabric partitions (no modern glass topper).
	mcblAddPartitionWall(f, mats, 0, backZ, bayW, wallH, panelT, 0, false, 0)
	mcblAddPartitionWall(f, mats, -halfW, 0, bayD, wallH, panelT, 0, false, math.Pi*0.5)
	mcblAddPartitionWall(f, mats, halfW, backZ+bayD*0.40, bayD*0.80, wallH, panelT, 0, false, math.Pi*0.5)

	// Corner trim posts.
	f.addBox(mats.trim, -halfW, wallH*0.5, backZ, panelT+0.016, wallH+0.01, panelT+0.016)
	f.addBox(mats.trim, halfW, wallH*0.5, backZ, panelT+0.016, wallH+0.01, panelT+0.016)
	f.addBox(mats.trim, -halfW, wallH*0.5, bayD*0.5, panelT+0.016, wallH+0.01, panelT+0.016)
	f.addBox(mats.trim, halfW, wallH*0.5, backZ+bayD*0.80, panelT+0.016, wallH+0.01, panelT+0.016)

	// Heavy laminate desk + side return shelf.
	mainW := bayW - panelT*1.15
	mainZ := backZ + panelT*0.5 + mainD*0.5
	f.addBox(mats.desktop, 0, deskY-deskT*0.5, mainZ, mainW, deskT, mainD)
	f.addBox(mats.desktop, -halfW+panelT*0.5+0.26, deskY-deskT*0.5, mainZ+mainD*0.5+0.34, 0.52, deskT, 0.68)

	// Slide-out under-desk keyboard tray.
	f.addBox(mats.desktop, -0.02, deskY-0.085, mainZ+mainD*0.5+0.06, 0.64, 0.024, 0.28)
	f.addBox(mats.trim, -0.32, deskY-0.06, mainZ+mainD*0.5, 0.02, 0.05, 0.24)
	f.addBox(mats.trim, 0.28, deskY-0.06, mainZ+mainD*0.5, 0.02, 0.05, 0.24)

	// Full pedestal + legs.
	mcblAddFilePedestal(f, mats, halfW-panelT*0.5-0.24, 0, mainZ+0.02, 0.44, 0.66, 0.58)
	f.addBox(mats.desktop, -halfW+panelT*0.5+0.04, (deskY-deskT)*0.5, mainZ+mainD*0.5+0.64, 0.04, deskY-deskT, 0.48)

	// Overhead binder shelf with task light.
	mcblAddOverheadHutch(f, mats, rng, 0, 1.14, backZ+panelT*0.5+0.17, 1.32, 0.30, 0.30, cfg.Lit)

	// Chunky CRT monitor(s).
	mcblAddMonitorArray(f, mats, -0.04, deskY, backZ+panelT*0.5+0.26, cfg.Monitors, true, false)

	// Beige 1990s desktop PC tower sitting on right desk corner.
	towerX := halfW - panelT*0.5 - 0.16
	towerZ := backZ + panelT*0.5 + 0.28
	f.addBox(mats.dark, towerX, deskY+0.21, towerZ, 0.20, 0.42, 0.44)
	// 5.25" optical & 3.5" floppy drive bays + power LED.
	f.addBox(mats.trim, towerX, deskY+0.34, towerZ+0.222, 0.15, 0.04, 0.008)
	f.addBox(mats.trim, towerX, deskY+0.28, towerZ+0.222, 0.15, 0.04, 0.008)
	f.addBox(mats.trim, towerX, deskY+0.22, towerZ+0.222, 0.11, 0.022, 0.008)
	f.addBox(mats.screen, towerX+0.06, deskY+0.12, towerZ+0.223, 0.016, 0.016, 0.008)

	// Mechanical keyboard on tray + mouse on desk.
	mcblAddKeyboardMouse(f, mats, -0.02, deskY-0.072, mainZ+mainD*0.5+0.07, 0)

	// Rotary rolodex on left return.
	mcblAddRolodex(f, mats, -halfW+panelT*0.5+0.24, deskY, mainZ+mainD*0.5+0.18)

	// Corded desk phone + coffee mug + sticky notes.
	mcblAddDeskPhone(f, mats, -halfW+panelT*0.5+0.24, deskY, mainZ+mainD*0.5+0.48, 0.45)
	mcblAddCoffeeMug(f, mats, 0.42+rng.rangeFloat(-0.04, 0.04), deskY, mainZ+0.22)
	mcblAddStickyNotesWall(f, mats, rng, -0.54, 0.96, backZ+panelT*0.5+0.005, 6, 0)

	if cfg.Chair {
		chairYaw := -0.10 + rng.rangeFloat(-0.20, 0.20)
		cf := f.compose(-0.02+rng.rangeFloat(-0.04, 0.04), 0, mainZ+0.68, chairYaw)
		mcblAddOfficeChair(cf, mats, 0.98, false)
	}
}

// mcblBuildModern builds a sleek open-plan wood-and-frosted-glass low-partition
// standing-desk tech workstation with ultrawide curved monitor and potted plant.
func mcblBuildModern(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials) {
	f := mcblIdentityFrame()
	const (
		bayW   = 1.80
		bayD   = 1.18
		lowH   = 0.88
		glassH = 0.44
		panelT = 0.048
		deskY  = 0.98 // standing desk height
		deskT  = 0.034
		deskD  = 0.74
	)

	halfW := bayW * 0.5
	backZ := -bayD * 0.5

	// Low acoustic fabric base with tall frosted-glass architectural screen.
	mcblAddPartitionWall(f, mats, 0, backZ, bayW, lowH, panelT, glassH, true, 0)
	// Short glass-and-fabric side acoustic wings.
	mcblAddPartitionWall(f, mats, -halfW, backZ+0.44, 0.88, lowH, panelT, glassH*0.85, true, math.Pi*0.5)
	mcblAddPartitionWall(f, mats, halfW, backZ+0.44, 0.88, lowH, panelT, glassH*0.85, true, math.Pi*0.5)

	// Sleek anodized stanchions.
	postH := lowH + glassH + 0.02
	f.addBox(mats.trim, -halfW, postH*0.5, backZ, 0.056, postH, 0.056)
	f.addBox(mats.trim, halfW, postH*0.5, backZ, 0.056, postH, 0.056)

	// Motorized standing desk desktop (warm wood laminate).
	deskZ := backZ + panelT*0.5 + deskD*0.5 + 0.03
	f.addBox(mats.desktop, 0, deskY-deskT*0.5, deskZ, bayW-0.14, deskT, deskD)

	// Dual T-column motorized lift legs + feet + crossbar.
	for _, sx := range []float64{-0.70, 0.70} {
		// Floor runner foot.
		f.addBox(mats.trim, sx, 0.018, deskZ, 0.07, 0.036, 0.62)
		// Outer lower lift column.
		f.addBox(mats.trim, sx, 0.30, deskZ-0.02, 0.068, 0.56, 0.088)
		// Inner telescoping upper column.
		f.addBox(mats.dark, sx, 0.76, deskZ-0.02, 0.054, 0.40, 0.072)
		// Top support bracket.
		f.addBox(mats.trim, sx, deskY-deskT-0.015, deskZ, 0.06, 0.03, 0.52)
	}
	f.addBox(mats.dark, 0, deskY-deskT-0.04, deskZ-0.10, 1.34, 0.04, 0.045)
	// Under-desk height controller pad.
	f.addBox(mats.dark, 0.62, deskY-deskT-0.022, deskZ+deskD*0.5-0.03, 0.11, 0.024, 0.055)
	if cfg.Lit {
		f.addBox(mats.screen, 0.62, deskY-deskT-0.022, deskZ+deskD*0.5-0.001, 0.04, 0.012, 0.006)
	}

	// Curved ultrawide monitor (1) or multi-screen sleek display array (2..3).
	mcblAddMonitorArray(f, mats, -0.04, deskY, backZ+panelT*0.5+0.20, cfg.Monitors, false, true)

	// Minimalist keyboard & mouse.
	mcblAddKeyboardMouse(f, mats, -0.04, deskY, deskZ+0.14, 0)

	// Potted desk plant on left side of desk.
	mcblAddPottedPlant(f, mats, rng, -0.68, deskY, deskZ-0.14)

	// Coffee mug on right side.
	mcblAddCoffeeMug(f, mats, 0.54+rng.rangeFloat(-0.04, 0.04), deskY, deskZ+0.12)

	// Minimal sticky notes along lower fabric strip.
	mcblAddStickyNotesWall(f, mats, rng, 0.56, 0.76, backZ+panelT*0.5+0.004, 3, 0)

	if cfg.Chair {
		chairYaw := 0.12 + rng.rangeFloat(-0.20, 0.20)
		cf := f.compose(-0.02+rng.rangeFloat(-0.04, 0.04), 0, deskZ+0.56, chairYaw)
		mcblAddOfficeChair(cf, mats, 1.30, true)
	}
}

// mcblBuildCallCenter builds a compact narrow-bay linear acoustic desk row with
// privacy fins, headset stands, VoIP phones, and twin operator stations.
func mcblBuildCallCenter(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials) {
	f := mcblIdentityFrame()
	const (
		totalW = 2.40
		bayW   = 1.20
		bayD   = 1.12
		wallH  = 1.18
		glassH = 0.18
		panelT = 0.05
		deskY  = 0.74
		deskT  = 0.034
		deskD  = 0.62
	)

	backZ := -bayD * 0.5

	// Shared back acoustic wall with glass acoustic baffle.
	mcblAddPartitionWall(f, mats, 0, backZ, totalW, wallH, panelT, glassH, true, 0)

	// Three compact privacy fins (left, center divider, right).
	finLen := 0.78
	finZ := backZ + finLen*0.5
	for _, fx := range []float64{-totalW * 0.5, 0, totalW * 0.5} {
		mcblAddPartitionWall(f, mats, fx, finZ, finLen, wallH, panelT, glassH*0.8, true, math.Pi*0.5)
		f.addBox(mats.trim, fx, (wallH+glassH)*0.5, backZ, panelT+0.012, wallH+glassH+0.01, panelT+0.012)
		f.addBox(mats.trim, fx, (wallH+glassH*0.8)*0.5, backZ+finLen, panelT+0.012, wallH+glassH*0.8+0.01, panelT+0.012)
	}

	// Continuous linear workdesk.
	deskZ := backZ + panelT*0.5 + deskD*0.5
	f.addBox(mats.desktop, 0, deskY-deskT*0.5, deskZ, totalW-panelT, deskT, deskD)

	// Under-desk legs & central shared file pedestal.
	legH := deskY - deskT
	f.addBox(mats.trim, -totalW*0.5+0.07, legH*0.5, deskZ+deskD*0.5-0.06, 0.04, legH, 0.04)
	f.addBox(mats.trim, totalW*0.5-0.07, legH*0.5, deskZ+deskD*0.5-0.06, 0.04, legH, 0.04)
	mcblAddFilePedestal(f, mats, 0, 0, deskZ+0.02, 0.36, 0.60, 0.48)

	// Two compact call-center operator stations.
	for i, cx := range []float64{-bayW * 0.5, bayW * 0.5} {
		bf := mcblFrameFrom(cx, 0, 0, 0)
		// Under-baffle slim task light strip.
		if cfg.Lit {
			bf.addBox(mats.screen, 0, wallH-0.04, backZ+panelT*0.5+0.02, 0.72, 0.018, 0.024)
		}
		mcblAddMonitorArray(bf, mats, 0, deskY, backZ+panelT*0.5+0.16, cfg.Monitors, false, false)
		mcblAddKeyboardMouse(bf, mats, -0.02, deskY, deskZ+0.12, 0)
		mcblAddDeskPhone(bf, mats, -0.38, deskY, deskZ+0.08, 0.25)
		mcblAddHeadsetStand(bf, mats, 0.40, deskY, deskZ+0.04)
		mcblAddCoffeeMug(bf, mats, 0.36+rng.rangeFloat(-0.02, 0.02), deskY, deskZ+0.20)
		mcblAddStickyNotesWall(bf, mats, rng, -0.32+float64(i)*0.12, 0.95, backZ+panelT*0.5+0.004, 3, 0)

		if cfg.Chair {
			chairYaw := rng.rangeFloat(-0.22, 0.22)
			cf := bf.compose(rng.rangeFloat(-0.03, 0.03), 0, deskZ+0.52, chairYaw)
			mcblAddOfficeChair(cf, mats, 0.96, false)
		}
	}
}

// mcblBuildSecurity builds an elevated corporate/heist security desk cubicle
// with a 4-screen CCTV monitor wall, operator console, and glowing badge reader.
func mcblBuildSecurity(cfg mcblOptions, rng *mcblRNG, mats *mcblMaterials) {
	f := mcblIdentityFrame()
	const (
		bayW    = 2.12
		bayD    = 1.62
		plinthH = 0.10
		wallH   = 1.08
		glassH  = 0.48
		panelT  = 0.075
		deskT   = 0.044
		deskD   = 0.68
	)

	halfW := bayW * 0.5
	backZ := -bayD * 0.5

	// Raised security plinth floor with metallic edge trim.
	f.addBox(mats.dark, 0, plinthH*0.5, 0, bayW+0.10, plinthH, bayD+0.06)
	f.addBox(mats.trim, 0, plinthH-0.012, bayD*0.5+0.03, bayW+0.12, 0.024, 0.02)

	pf := mcblFrameFrom(0, plinthH, 0, 0)

	// Armored front/back & side security partitions with tall glass shield.
	mcblAddPartitionWall(pf, mats, 0, backZ, bayW, wallH, panelT, glassH, true, 0)
	mcblAddPartitionWall(pf, mats, -halfW, 0, bayD, wallH, panelT, glassH*0.75, true, math.Pi*0.5)
	mcblAddPartitionWall(pf, mats, halfW, backZ+bayD*0.36, bayD*0.72, wallH, panelT, glassH*0.75, true, math.Pi*0.5)

	// Heavy corner posts.
	postH := wallH + glassH + 0.02
	pf.addBox(mats.trim, -halfW, postH*0.5, backZ, 0.09, postH, 0.09)
	pf.addBox(mats.trim, halfW, postH*0.5, backZ, 0.09, postH, 0.09)
	pf.addBox(mats.trim, -halfW, (wallH+glassH*0.75)*0.5, bayD*0.5, 0.09, wallH+glassH*0.75+0.02, 0.09)
	pf.addBox(mats.trim, halfW, (wallH+glassH*0.75)*0.5, backZ+bayD*0.72, 0.09, wallH+glassH*0.75+0.02, 0.09)

	// Wrap-around dark console desk.
	mainW := bayW - panelT*1.2
	mainZ := backZ + panelT*0.5 + deskD*0.5
	pf.addBox(mats.desktop, 0, 0.74-deskT*0.5, mainZ, mainW, deskT, deskD)
	pf.addBox(mats.desktop, -halfW+panelT*0.5+0.28, 0.74-deskT*0.5, mainZ+deskD*0.5+0.32, 0.56, deskT, 0.64)

	// Sloped tactical button console strip along front edge of back desk.
	pf.addTiltedBox(mats.dark, 0, 0.76, mainZ-0.14, 1.38, 0.06, 0.16, 0.28, 0)
	if cfg.Lit {
		for i := -3; i <= 3; i++ {
			pf.addTiltedBox(mats.screen, float64(i)*0.16, 0.79, mainZ-0.13, 0.055, 0.012, 0.036, 0.28, 0)
		}
	}

	// Under-desk security equipment pedestal & support leg.
	mcblAddFilePedestal(pf, mats, halfW-panelT*0.5-0.24, 0, mainZ+0.04, 0.44, 0.64, 0.54)
	pf.addBox(mats.trim, -halfW+panelT*0.5+0.10, 0.35, mainZ+deskD*0.5+0.58, 0.05, 0.70, 0.05)

	// 4-screen CCTV monitor wall (2x2 grid) mounted on aluminum gantry above back desk.
	gantryZ := backZ + panelT*0.5 + 0.12
	for _, gx := range []float64{-0.62, 0.62} {
		pf.addBox(mats.trim, gx, 1.14, gantryZ, 0.045, 0.80, 0.045)
	}
	pf.addBox(mats.trim, 0, 1.48, gantryZ, 1.34, 0.04, 0.04)
	pf.addBox(mats.trim, 0, 1.12, gantryZ, 1.34, 0.04, 0.04)

	cctvCols := []float64{-0.33, 0.33}
	cctvRows := []float64{1.14, 1.48}
	for _, cy := range cctvRows {
		for _, cx := range cctvCols {
			yaw := -cx * 0.18
			pf.addTiltedBox(mats.dark, cx, cy, gantryZ+0.05, 0.58, 0.30, 0.04, 0.08, yaw)
			pf.addTiltedBox(mats.screen, cx, cy, gantryZ+0.072, 0.53, 0.25, 0.008, 0.08, yaw)
		}
	}

	// Operator primary desktop monitors (1..3) tucked neatly on the left wing/desk.
	mcblAddMonitorArray(pf, mats, 0, 0.74, mainZ-0.06, cfg.Monitors, false, false)

	// Glowing badge reader mounted on the front-left security pillar.
	mcblAddBadgeReader(pf, mats, -halfW-0.055, 1.06, bayD*0.5-0.02, cfg.Lit)

	// Keyboard, mouse, radio phone, coffee mug, notes.
	mcblAddKeyboardMouse(pf, mats, 0, 0.74, mainZ+0.16, 0)
	mcblAddDeskPhone(pf, mats, -halfW+panelT*0.5+0.26, 0.74, mainZ+deskD*0.5+0.26, 0.42)
	mcblAddCoffeeMug(pf, mats, 0.64+rng.rangeFloat(-0.04, 0.04), 0.74, mainZ+0.14)
	mcblAddStickyNotesWall(pf, mats, rng, -halfW+panelT*0.5+0.005, 0.96, mainZ+0.20, 4, math.Pi*0.5)

	if cfg.Chair {
		chairYaw := rng.rangeFloat(-0.24, 0.24)
		cf := pf.compose(rng.rangeFloat(-0.04, 0.04), 0, mainZ+0.58, chairYaw)
		mcblAddOfficeChair(cf, mats, 1.0, false)
	}
}

// -----------------------------------------------------------------------------
// Reusable Office Component Builders
// -----------------------------------------------------------------------------

func mcblAddPartitionWall(f mcblFrame, mats *mcblMaterials, cx, cz, length, wallH, thick, glassH float64, withGlass bool, yaw float64) {
	wf := f.compose(cx, 0, cz, yaw)

	// Base kickplate / raceway.
	const baseH = 0.09
	wf.addBox(mats.trim, 0, baseH*0.5, 0, length, baseH, thick+0.006)

	// Main acoustic fabric panel core.
	fabH := wallH - baseH - 0.04
	wf.addBox(mats.fabric, 0, baseH+fabH*0.5, 0, length-0.02, fabH, thick)

	// Top anodized aluminum cap rail.
	wf.addBox(mats.trim, 0, wallH-0.02, 0, length, 0.04, thick+0.008)

	// Optional frosted glass topper strip with slim top channel.
	if withGlass && glassH > 0.02 {
		wf.addBox(mats.glass, 0, wallH+glassH*0.5, 0, length-0.04, glassH, 0.016)
		wf.addBox(mats.trim, 0, wallH+glassH+0.01, 0, length, 0.02, 0.026)
	}
}

func mcblAddOverheadHutch(f mcblFrame, mats *mcblMaterials, rng *mcblRNG, cx, yBottom, cz, width, height, depth float64, lit bool) {
	// Outer cabinet shell.
	f.addBox(mats.desktop, cx, yBottom+0.015, cz, width, 0.03, depth)
	f.addBox(mats.desktop, cx, yBottom+height-0.015, cz, width, 0.03, depth)
	f.addBox(mats.desktop, cx-width*0.5+0.015, yBottom+height*0.5, cz, 0.03, height, depth)
	f.addBox(mats.desktop, cx+width*0.5-0.015, yBottom+height*0.5, cz, 0.03, height, depth)
	f.addBox(mats.trim, cx, yBottom+height*0.5, cz-depth*0.5+0.01, width-0.04, height-0.04, 0.018)

	// Side mounting brackets.
	f.addBox(mats.trim, cx-width*0.5+0.02, yBottom-0.04, cz-depth*0.5+0.03, 0.024, 0.08, 0.05)
	f.addBox(mats.trim, cx+width*0.5-0.02, yBottom-0.04, cz-depth*0.5+0.03, 0.024, 0.08, 0.05)

	// Under-hutch task light fixture.
	f.addBox(mats.trim, cx, yBottom-0.014, cz-0.02, width*0.64, 0.024, 0.05)
	if lit {
		f.addBox(mats.screen, cx, yBottom-0.027, cz-0.02, width*0.58, 0.008, 0.034)
	}

	// Row of vertical office binders sitting on the hutch shelf.
	innerW := width - 0.12
	xCursor := cx - innerW*0.5 + 0.03
	for i := 0; i < 8 && xCursor < cx+innerW*0.5-0.06; i++ {
		bw := 0.042 + rng.rangeFloat(0, 0.018)
		bh := height*0.72 + rng.rangeFloat(-0.02, 0.02)
		bd := depth * 0.78
		target := mats.props
		if i%3 == 1 {
			target = mats.dark
		} else if i%3 == 2 {
			target = mats.notes
		}
		f.addBox(target, xCursor+bw*0.5, yBottom+0.03+bh*0.5, cz+0.01, bw, bh, bd)
		// Spine label tab.
		f.addBox(mats.trim, xCursor+bw*0.5, yBottom+0.03+bh*0.68, cz+0.01+bd*0.5+0.003, bw*0.65, 0.042, 0.006)
		xCursor += bw + 0.008 + rng.rangeFloat(0, 0.015)
	}
}

func mcblAddFilePedestal(f mcblFrame, mats *mcblMaterials, cx, yBase, cz, w, h, d float64) {
	const casterH = 0.048
	bodyH := h - casterH

	// 4 small casters touching yBase.
	for _, sx := range []float64{-w*0.5 + 0.05, w*0.5 - 0.05} {
		for _, sz := range []float64{-d*0.5 + 0.06, d*0.5 - 0.06} {
			f.addCylinder(mats.dark, cx+sx, yBase, yBase+casterH, cz+sz, 0.022, 0.022, 8)
		}
	}

	// Cabinet carcass.
	f.addBox(mats.desktop, cx, yBase+casterH+bodyH*0.5, cz, w, bodyH, d)

	// 3 stacked drawer fronts with metallic handles.
	drawerHeights := []float64{bodyH * 0.24, bodyH * 0.24, bodyH * 0.44}
	yCur := yBase + casterH + bodyH - 0.015
	for _, dh := range drawerHeights {
		cy := yCur - dh*0.5
		f.addBox(mats.desktop, cx, cy, cz+d*0.5+0.008, w-0.02, dh-0.012, 0.016)
		f.addBox(mats.trim, cx, cy+dh*0.20, cz+d*0.5+0.022, w*0.36, 0.014, 0.016)
		yCur -= dh
	}
}

func mcblAddMonitorArray(f mcblFrame, mats *mcblMaterials, cx, deskY, cz float64, count int, crt, curved bool) {
	if count < 1 {
		count = 1
	}
	if count > 3 {
		count = 3
	}

	if crt {
		spacing := 0.48
		startX := cx - float64(count-1)*spacing*0.5
		for i := 0; i < count; i++ {
			mx := startX + float64(i)*spacing
			yaw := (cx - mx) * 0.22
			mcblAddCRTMonitor(f.compose(mx, deskY, cz, yaw), mats)
		}
		return
	}

	if curved && count == 1 {
		mcblAddUltrawideMonitor(f.compose(cx, deskY, cz, 0), mats)
		return
	}

	w := 0.54
	h := 0.32
	spacing := 0.56
	if count == 3 {
		w = 0.46
		h = 0.28
		spacing = 0.47
	}
	startX := cx - float64(count-1)*spacing*0.5
	for i := 0; i < count; i++ {
		mx := startX + float64(i)*spacing
		offset := mx - cx
		yaw := -offset * 0.34
		zPull := math.Abs(offset) * 0.14
		mcblAddFlatMonitor(f.compose(mx, deskY, cz+zPull, yaw), mats, w, h)
	}
}

func mcblAddFlatMonitor(f mcblFrame, mats *mcblMaterials, w, h float64) {
	// Stand base & vertical neck.
	f.addBox(mats.trim, 0, 0.010, 0, 0.22, 0.020, 0.16)
	f.addBox(mats.trim, 0, 0.14, -0.04, 0.042, 0.24, 0.032)

	// Slim monitor chassis & inset glowing screen.
	cy := 0.14 + h*0.5
	f.addTiltedBox(mats.dark, 0, cy, 0, w, h, 0.026, -0.05, 0)
	f.addTiltedBox(mats.screen, 0, cy+0.004, 0.015, w-0.028, h-0.032, 0.006, -0.05, 0)
}

func mcblAddUltrawideMonitor(f mcblFrame, mats *mcblMaterials) {
	// Articulated aluminum desk clamp arm.
	f.addCylinder(mats.trim, 0, 0, 0.26, -0.08, 0.022, 0.022, 10)
	f.addBox(mats.trim, 0, 0.014, -0.08, 0.10, 0.028, 0.10)
	f.addBox(mats.trim, 0, 0.24, -0.03, 0.04, 0.032, 0.12)

	// Three gently angled segments forming a curved ultrawide panel.
	segW := 0.32
	segH := 0.34
	cy := 0.31
	segs := []struct {
		x, z, yaw float64
	}{
		{-segW + 0.01, 0.032, 0.20},
		{0, 0, 0},
		{segW - 0.01, 0.032, -0.20},
	}
	for _, s := range segs {
		sf := f.compose(s.x, cy, s.z, s.yaw)
		sf.addBox(mats.dark, 0, 0, 0, segW+0.01, segH, 0.026)
		sf.addBox(mats.screen, 0, 0.003, 0.015, segW-0.006, segH-0.03, 0.006)
	}
}

func mcblAddCRTMonitor(f mcblFrame, mats *mcblMaterials) {
	// Swivel pedestal base.
	f.addBox(mats.dark, 0, 0.018, 0, 0.28, 0.036, 0.26)
	f.addCylinder(mats.dark, 0, 0.036, 0.075, 0, 0.09, 0.07, 10)

	// Front CRT bezel box.
	f.addBox(mats.dark, 0, 0.26, 0.04, 0.42, 0.36, 0.16)
	// Tapered rear cathode-ray tube housing.
	f.addBox(mats.dark, 0, 0.25, -0.10, 0.30, 0.26, 0.18)
	// Recessed glowing phosphor display glass.
	f.addBox(mats.screen, 0, 0.265, 0.122, 0.34, 0.26, 0.010)
}

func mcblAddKeyboardMouse(f mcblFrame, mats *mcblMaterials, cx, deskY, cz, yaw float64) {
	kf := f.compose(cx, deskY, cz, yaw)
	// Keyboard base + keycap deck.
	kf.addTiltedBox(mats.dark, -0.05, 0.012, 0, 0.42, 0.018, 0.14, 0.08, 0)
	kf.addTiltedBox(mats.trim, -0.05, 0.022, -0.004, 0.39, 0.008, 0.11, 0.08, 0)

	// Mouse pad + ergonomic mouse.
	kf.addBox(mats.fabric, 0.26, 0.003, 0.01, 0.20, 0.006, 0.18)
	kf.addBox(mats.dark, 0.26, 0.018, 0.01, 0.062, 0.026, 0.105)
}

func mcblAddDeskPhone(f mcblFrame, mats *mcblMaterials, cx, deskY, cz, yaw float64) {
	pf := f.compose(cx, deskY, cz, yaw)
	// Angled phone console body.
	pf.addTiltedBox(mats.dark, 0, 0.036, 0, 0.18, 0.065, 0.19, 0.32, 0)
	// Small LCD readout & keypad area.
	pf.addTiltedBox(mats.trim, 0.025, 0.070, -0.035, 0.08, 0.010, 0.04, 0.32, 0)
	// Cradle handset resting on left side.
	pf.addBox(mats.dark, -0.06, 0.082, 0, 0.044, 0.032, 0.195)
	pf.addBox(mats.dark, -0.06, 0.070, -0.075, 0.048, 0.042, 0.048)
	pf.addBox(mats.dark, -0.06, 0.070, 0.075, 0.048, 0.042, 0.048)
}

func mcblAddCoffeeMug(f mcblFrame, mats *mcblMaterials, cx, deskY, cz float64) {
	const (
		r = 0.042
		h = 0.095
	)
	f.addCylinder(mats.props, cx, deskY, deskY+h, cz, r, r*1.03, 12)
	// Dark coffee surface inset at top.
	f.addCylinder(mats.dark, cx, deskY+h-0.014, deskY+h-0.006, cz, r*0.86, r*0.86, 10)
	// D-shaped mug handle.
	f.addBox(mats.props, cx+r+0.018, deskY+h*0.50, cz, 0.014, h*0.52, 0.016)
	f.addBox(mats.props, cx+r+0.008, deskY+h*0.72, cz, 0.026, 0.014, 0.016)
	f.addBox(mats.props, cx+r+0.008, deskY+h*0.28, cz, 0.026, 0.014, 0.016)
}

func mcblAddStickyNotesWall(f mcblFrame, mats *mcblMaterials, rng *mcblRNG, cx, cy, cz float64, count int, wallYaw float64) {
	wf := f.compose(cx, cy, cz, wallYaw)
	for i := 0; i < count; i++ {
		col := i % 3
		row := i / 3
		lx := float64(col-1)*0.092 + rng.rangeFloat(-0.014, 0.014)
		ly := float64(row)*-0.092 + rng.rangeFloat(-0.012, 0.012)
		tilt := rng.rangeFloat(-0.14, 0.14)
		nf := wf.compose(lx, ly, 0, 0)
		// Slight in-plane roll approximated via small offset box.
		nf.addTiltedBox(mats.notes, 0, 0, 0.002, 0.072, 0.072, 0.004, tilt*0.3, 0)
	}
}

func mcblAddPottedPlant(f mcblFrame, mats *mcblMaterials, rng *mcblRNG, cx, deskY, cz float64) {
	// Ceramic pot & soil.
	f.addCylinder(mats.trim, cx, deskY, deskY+0.13, cz, 0.062, 0.082, 12)
	f.addCylinder(mats.dark, cx, deskY+0.12, deskY+0.132, cz, 0.072, 0.072, 10)
	// Stylized multi-blade indoor foliage leaves.
	for i := 0; i < 7; i++ {
		ang := float64(i)*(2.0*math.Pi/7.0) + rng.rangeFloat(-0.18, 0.18)
		pitch := 0.32 + rng.rangeFloat(0, 0.34)
		lh := 0.14 + rng.rangeFloat(0, 0.08)
		lf := f.compose(cx+math.Cos(ang)*0.024, deskY+0.13, cz+math.Sin(ang)*0.024, ang)
		lf.addTiltedBox(mats.props, 0, lh*0.5, 0.02, 0.042, lh, 0.010, pitch, 0)
	}
}

func mcblAddHeadsetStand(f mcblFrame, mats *mcblMaterials, cx, deskY, cz float64) {
	// Weighted stand base + post.
	f.addCylinder(mats.trim, cx, deskY, deskY+0.016, cz, 0.055, 0.050, 10)
	f.addCylinder(mats.trim, cx, deskY+0.016, deskY+0.23, cz, 0.010, 0.010, 8)
	// Over-ear headset headband & earcups.
	f.addBox(mats.dark, cx, deskY+0.235, cz, 0.11, 0.020, 0.028)
	f.addBox(mats.dark, cx-0.060, deskY+0.17, cz, 0.028, 0.075, 0.062)
	f.addBox(mats.dark, cx+0.060, deskY+0.17, cz, 0.028, 0.075, 0.062)
	// Boom mic arm.
	f.addBox(mats.trim, cx-0.065, deskY+0.145, cz+0.055, 0.008, 0.008, 0.095)
}

func mcblAddRolodex(f mcblFrame, mats *mcblMaterials, cx, deskY, cz float64) {
	// Side frames & base.
	f.addBox(mats.dark, cx, deskY+0.012, cz, 0.16, 0.024, 0.14)
	f.addBox(mats.dark, cx-0.072, deskY+0.065, cz, 0.016, 0.095, 0.09)
	f.addBox(mats.dark, cx+0.072, deskY+0.065, cz, 0.016, 0.095, 0.09)
	// Card drum + rotary knobs.
	f.addHorizCylinder(mats.notes, cx-0.060, deskY+0.082, cz, cx+0.060, cz, 0.052, 12)
	f.addHorizCylinder(mats.trim, cx-0.095, deskY+0.082, cz, cx+0.095, cz, 0.018, 10)
}

func mcblAddBadgeReader(f mcblFrame, mats *mcblMaterials, cx, cy, cz float64, lit bool) {
	// Dark security RFID reader body.
	f.addBox(mats.dark, cx, cy, cz, 0.045, 0.15, 0.09)
	// Glowing RFID tap pad & LED bar.
	if lit {
		f.addBox(mats.screen, cx-0.024, cy+0.045, cz, 0.008, 0.016, 0.062)
		f.addBox(mats.screen, cx-0.024, cy-0.018, cz, 0.008, 0.068, 0.058)
	} else {
		f.addBox(mats.trim, cx-0.024, cy-0.010, cz, 0.008, 0.068, 0.058)
	}
}

// mcblAddOfficeChair builds an ergonomic mesh rolling swivel chair with 5-star
// chrome caster base, pneumatic cylinder, seat, reclined backrest, and armrests.
func mcblAddOfficeChair(f mcblFrame, mats *mcblMaterials, heightScale float64, footRing bool) {
	const (
		casterR = 0.026
		hubY    = 0.085
	)
	seatY := 0.46 * heightScale

	// 5-star chrome base with 5 rolling casters touching y=0.
	f.addCylinder(mats.trim, 0, hubY-0.025, hubY+0.03, 0, 0.042, 0.036, 10)
	for i := 0; i < 5; i++ {
		ang := float64(i) * (2.0 * math.Pi / 5.0)
		ex := math.Cos(ang) * 0.29
		ez := math.Sin(ang) * 0.29
		// Star spoke.
		f.addHorizCylinder(mats.trim, 0, hubY, 0, ex, ez, 0.016, 6)
		// Caster stem + wheel touching y=0.
		f.addCylinder(mats.trim, ex, casterR*1.6, hubY, ez, 0.010, 0.010, 6)
		f.addCylinder(mats.dark, ex, 0, casterR*2.0, ez, casterR, casterR, 10)
	}

	// Pneumatic gas lift cylinder.
	f.addCylinder(mats.dark, 0, hubY, seatY-0.04, 0, 0.026, 0.022, 10)

	// Optional chrome drafting foot-ring for tall standing-desk chair.
	if footRing {
		ringY := seatY * 0.42
		const segs = 16
		const ringR = 0.22
		for i := 0; i < segs; i++ {
			a0 := float64(i) * (2.0 * math.Pi / segs)
			a1 := float64(i+1) * (2.0 * math.Pi / segs)
			f.addHorizCylinder(mats.trim,
				math.Cos(a0)*ringR, ringY, math.Sin(a0)*ringR,
				math.Cos(a1)*ringR, math.Sin(a1)*ringR,
				0.010, 6)
		}
		for i := 0; i < 4; i++ {
			a := float64(i) * (math.Pi * 0.5)
			f.addHorizCylinder(mats.trim, 0, ringY, 0, math.Cos(a)*ringR, math.Sin(a)*ringR, 0.008, 6)
		}
	}

	// Under-seat tilt mechanism + contoured seat cushion.
	f.addBox(mats.dark, 0, seatY-0.035, 0, 0.24, 0.048, 0.24)
	f.addBox(mats.dark, 0, seatY, 0.01, 0.48, 0.068, 0.46)

	// Rear spine bar connecting seat to reclined mesh backrest.
	f.addTiltedBox(mats.trim, 0, seatY+0.14, 0.24, 0.075, 0.26, 0.032, -0.22, 0)

	// Ergonomic reclined mesh backrest + lumbar support bar.
	backY := seatY + 0.34
	backZ := 0.23
	f.addTiltedBox(mats.dark, 0, backY, backZ, 0.44, 0.48, 0.042, -0.14, 0)
	f.addTiltedBox(mats.trim, 0, backY-0.08, backZ+0.024, 0.40, 0.052, 0.016, -0.14, 0)

	// T-shaped ergonomic armrests.
	for _, sx := range []float64{-0.26, 0.26} {
		f.addBox(mats.trim, sx, seatY+0.09, 0.02, 0.028, 0.18, 0.036)
		f.addBox(mats.dark, sx, seatY+0.19, 0.01, 0.064, 0.028, 0.24)
	}
}

// -----------------------------------------------------------------------------
// Local Coordinate Frame & Procedural Submesh Builder
// -----------------------------------------------------------------------------

type mcblFrame struct {
	ox, oy, oz float64
	cosY, sinY float64
}

func mcblIdentityFrame() mcblFrame {
	return mcblFrame{cosY: 1, sinY: 0}
}

func mcblFrameFrom(ox, oy, oz, yaw float64) mcblFrame {
	return mcblFrame{
		ox:   ox,
		oy:   oy,
		oz:   oz,
		cosY: math.Cos(yaw),
		sinY: math.Sin(yaw),
	}
}

func (f mcblFrame) compose(lx, ly, lz, yaw float64) mcblFrame {
	wx, wy, wz := f.toWorld(lx, ly, lz)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mcblFrame{
		ox:   wx,
		oy:   wy,
		oz:   wz,
		cosY: f.cosY*cy - f.sinY*sy,
		sinY: f.sinY*cy + f.cosY*sy,
	}
}

func (f mcblFrame) toWorld(lx, ly, lz float64) (float64, float64, float64) {
	wx := f.ox + lx*f.cosY + lz*f.sinY
	wy := f.oy + ly
	wz := f.oz - lx*f.sinY + lz*f.cosY
	return wx, wy, wz
}

func (f mcblFrame) dirWorld(nx, ny, nz float64) (float64, float64, float64) {
	wx := nx*f.cosY + nz*f.sinY
	wy := ny
	wz := -nx*f.sinY + nz*f.cosY
	return wx, wy, wz
}

func (f mcblFrame) addBox(m *mcblSubmesh, cx, cy, cz, sx, sy, sz float64) {
	f.addTiltedBox(m, cx, cy, cz, sx, sy, sz, 0, 0)
}

func (f mcblFrame) addTiltedBox(m *mcblSubmesh, cx, cy, cz, sx, sy, sz, pitchRad, yawRad float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	cyw, syw := math.Cos(yawRad), math.Sin(yawRad)

	xformPt := func(lx, ly, lz float64) (float64, float64, float64) {
		// Pitch around X.
		py := ly*cp - lz*sp
		pz := ly*sp + lz*cp
		// Yaw around Y.
		rx := lx*cyw + pz*syw
		rz := -lx*syw + pz*cyw
		return f.toWorld(cx+rx, cy+py, cz+rz)
	}
	xformNorm := func(nx, ny, nz float64) (float64, float64, float64) {
		py := ny*cp - nz*sp
		pz := ny*sp + nz*cp
		rx := nx*cyw + pz*syw
		rz := -nx*syw + pz*cyw
		return f.dirWorld(rx, py, rz)
	}

	type face struct {
		n    [3]float64
		quad [4][3]float64
	}
	faces := [6]face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, fc := range faces {
		nx, ny, nz := xformNorm(fc.n[0], fc.n[1], fc.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xformPt(fc.quad[i][0], fc.quad[i][1], fc.quad[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addTri(idx[0], idx[1], idx[2])
		m.addTri(idx[0], idx[2], idx[3])
	}
}

func (f mcblFrame) addCylinder(m *mcblSubmesh, cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 5 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	nLen := math.Hypot(dy, dr)
	nySlope := dr / nLen
	nrSlope := dy / nLen

	bottom := make([]uint32, segs+1)
	top := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := f.dirWorld(ca*nrSlope, nySlope, sa*nrSlope)
		bx, by, bz := f.toWorld(cx+ca*r0, y0, cz+sa*r0)
		tx, ty, tz := f.toWorld(cx+ca*r1, y1, cz+sa*r1)
		bottom[i] = m.addVertex(bx, by, bz, nx, ny, nz, u, 0)
		top[i] = m.addVertex(tx, ty, tz, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(bottom[i], top[i], top[i+1])
		m.addTri(bottom[i], top[i+1], bottom[i+1])
	}

	// Top cap.
	if r1 > 1e-6 {
		tx, ty, tz := f.toWorld(cx, y1, cz)
		nx, ny, nz := f.dirWorld(0, 1, 0)
		center := m.addVertex(tx, ty, tz, nx, ny, nz, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			px, py, pz := f.toWorld(cx+ca*r1, y1, cz+sa*r1)
			ring[i] = m.addVertex(px, py, pz, nx, ny, nz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i+1], ring[i])
		}
	}

	// Bottom cap.
	if r0 > 1e-6 {
		bx, by, bz := f.toWorld(cx, y0, cz)
		nx, ny, nz := f.dirWorld(0, -1, 0)
		center := m.addVertex(bx, by, bz, nx, ny, nz, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			px, py, pz := f.toWorld(cx+ca*r0, y0, cz+sa*r0)
			ring[i] = m.addVertex(px, py, pz, nx, ny, nz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring[i], ring[i+1])
		}
	}
}

func (f mcblFrame) addHorizCylinder(m *mcblSubmesh, x0, y, z0, x1, z1, r float64, segs int) {
	dx, dz := x1-x0, z1-z0
	length := math.Hypot(dx, dz)
	if length < 1e-6 || r <= 0 || segs < 5 {
		return
	}
	tx, tz := dx/length, dz/length
	// Perpendicular horizontal basis vector in XZ plane.
	px, pz := -tz, tx

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		lnx, lny, lnz := px*ca, sa, pz*ca
		nx, ny, nz := f.dirWorld(lnx, lny, lnz)
		ax, ay, az := f.toWorld(x0+lnx*r, y+lny*r, z0+lnz*r)
		bx, by, bz := f.toWorld(x1+lnx*r, y+lny*r, z1+lnz*r)
		ring0[i] = m.addVertex(ax, ay, az, nx, ny, nz, 0, u)
		ring1[i] = m.addVertex(bx, by, bz, nx, ny, nz, 1, u)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring0[i+1])
	}
}

type mcblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcblSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcblNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcblSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mcblGroundAndScale(meshes []*mcblSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, m := range meshes {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return
	}
	s := float32(scale)
	shiftY := float32(minY)
	for _, m := range meshes {
		for i := range m.positions {
			m.positions[i].X *= s
			m.positions[i].Y = (m.positions[i].Y - shiftY) * s
			m.positions[i].Z *= s
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers
// -----------------------------------------------------------------------------

type mcblRNG struct {
	state uint64
}

func mcblNewRNG(seed int64) *mcblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mcblRNG{state: s}
}

func (r *mcblRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcblRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mcblRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mcblIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcblNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || !mcblIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcblCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mcblSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mcblSRGB(r, g, b float64) [3]float32 {
	return [3]float32{mcblSRGBToLinear(r), mcblSRGBToLinear(g), mcblSRGBToLinear(b)}
}

func mcblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcubicle-*.tmp")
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
