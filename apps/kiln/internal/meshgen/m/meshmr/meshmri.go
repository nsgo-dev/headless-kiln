package meshmr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmriDefaultPreset   = "mri"
	mmriDefaultScale    = 1.0
	mmriDefaultTablePos = 0.35
	mmriDefaultLit      = true
	mmriDefaultConsole  = false
	mmriDefaultSeed     = int64(1)
)

var MeshmriCommand = &clikit.Command{
	Name:    "meshmri",
	Summary: "Generate procedural hospital MRI, CT scanner, open-bore scanner, surgical C-arm, and sci-fi med-scanner GLBs",
	Define:  mmriDefine,
}

type mmriOptions struct {
	Preset   string
	Scale    float64
	TablePos float64
	Lit      bool
	Console  bool
	Finish   string
	Seed     int64
}

type mmriReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	TablePos  float64    `json:"tablePos"`
	Lit       bool       `json:"lit"`
	Console   bool       `json:"console"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmriResult struct {
	clikit.Result
	mmriReport
}

func mmriDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		tablePos float64
		lit      bool
		console  bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmriDefaultPreset, "scanner `style`: mri, ct, open, carm, scifi, or abandoned")
	fs.Float64Var(&scale, "scale", mmriDefaultScale, "uniform model `scale` multiplier (> 0)")
	fs.Float64Var(&tablePos, "table-pos", mmriDefaultTablePos, "patient table slide extension into bore (0.0..1.0)")
	fs.BoolVar(&lit, "lit", mmriDefaultLit, "include emissive bore LED ring and console screens")
	fs.BoolVar(&console, "console", mmriDefaultConsole, "include adjacent technician diagnostic monitor cart")
	fs.StringVar(&finish, "finish", "", "surface `finish`: clinical, blue, gray, weathered, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmriDefaultSeed, "deterministic PRNG `seed` for subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mri takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mri needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "mri", "ct", "open", "carm", "scifi", "abandoned":
		default:
			return clikit.Usagef("-style must be mri, ct, open, carm, scifi, or abandoned, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(tablePos) || math.IsInf(tablePos, 0) || tablePos < 0 || tablePos > 1 {
			return clikit.Usagef("-table-pos must be finite and in [0.0, 1.0], got %v", tablePos)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "clinical", "blue", "gray", "weathered", "scifi":
			default:
				return clikit.Usagef("-finish must be clinical, blue, gray, weathered, or scifi, got %q", finish)
			}
		}

		opts := mmriOptions{
			Preset:   preset,
			Scale:    scale,
			TablePos: tablePos,
			Lit:      lit,
			Console:  console,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mmriWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmriResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmri"},
			mmriReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, tablePos=%.2f, lit=%t, console=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.TablePos, rep.Lit, rep.Console, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mmriPalette struct {
	gantryHex   string
	trimHex     string
	metalHex    string
	cushionHex  string
	emissiveHex string
	gantryRough float32
	gantryMetal float32
	trimRough   float32
	trimMetal   float32
	metalRough  float32
	metalMetal  float32
	cushRough   float32
	cushMetal   float32
	emissiveStr float32
}

func mmriDefaultFinishForPreset(preset string) string {
	switch preset {
	case "scifi":
		return "scifi"
	case "abandoned":
		return "weathered"
	default:
		return "clinical"
	}
}

func mmriPaletteForFinish(finish string) mmriPalette {
	switch finish {
	case "blue":
		return mmriPalette{
			gantryHex: "#dce8f2", trimHex: "#1d4f8a", metalHex: "#323b45", cushionHex: "#4b6178", emissiveHex: "#4cc9ff",
			gantryRough: 0.24, gantryMetal: 0.04,
			trimRough: 0.30, trimMetal: 0.14,
			metalRough: 0.40, metalMetal: 0.78,
			cushRough: 0.78, cushMetal: 0.0,
			emissiveStr: 2.2,
		}
	case "gray":
		return mmriPalette{
			gantryHex: "#c8cfd6", trimHex: "#415663", metalHex: "#2c3238", cushionHex: "#525a63", emissiveHex: "#8ae8ff",
			gantryRough: 0.30, gantryMetal: 0.08,
			trimRough: 0.34, trimMetal: 0.22,
			metalRough: 0.38, metalMetal: 0.80,
			cushRough: 0.80, cushMetal: 0.0,
			emissiveStr: 2.0,
		}
	case "weathered":
		return mmriPalette{
			gantryHex: "#aba696", trimHex: "#4b6668", metalHex: "#3c3530", cushionHex: "#57564d", emissiveHex: "#5ea396",
			gantryRough: 0.68, gantryMetal: 0.04,
			trimRough: 0.72, trimMetal: 0.10,
			metalRough: 0.76, metalMetal: 0.62,
			cushRough: 0.88, cushMetal: 0.0,
			emissiveStr: 0.9,
		}
	case "scifi":
		return mmriPalette{
			gantryHex: "#eef4fa", trimHex: "#243447", metalHex: "#4e5d6c", cushionHex: "#2e3d4c", emissiveHex: "#18f0ff",
			gantryRough: 0.16, gantryMetal: 0.08,
			trimRough: 0.24, trimMetal: 0.45,
			metalRough: 0.30, metalMetal: 0.84,
			cushRough: 0.62, cushMetal: 0.05,
			emissiveStr: 3.0,
		}
	default: // clinical
		return mmriPalette{
			gantryHex: "#f0f3f6", trimHex: "#2b7fa8", metalHex: "#38414a", cushionHex: "#6e8599", emissiveHex: "#38d9ff",
			gantryRough: 0.22, gantryMetal: 0.04,
			trimRough: 0.28, trimMetal: 0.12,
			metalRough: 0.42, metalMetal: 0.76,
			cushRough: 0.78, cushMetal: 0.0,
			emissiveStr: 2.4,
		}
	}
}

type mmriSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmriParts struct {
	gantry   *mmriSubmesh
	trim     *mmriSubmesh
	metal    *mmriSubmesh
	cushion  *mmriSubmesh
	emissive *mmriSubmesh
}

func mmriNewParts() *mmriParts {
	return &mmriParts{
		gantry:   &mmriSubmesh{},
		trim:     &mmriSubmesh{},
		metal:    &mmriSubmesh{},
		cushion:  &mmriSubmesh{},
		emissive: &mmriSubmesh{},
	}
}

func (p *mmriParts) all() []*mmriSubmesh {
	return []*mmriSubmesh{p.gantry, p.trim, p.metal, p.cushion, p.emissive}
}

func mmriBuild(opts mmriOptions) (*scenemodel.Built, mmriReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmriDefaultPreset
	}
	switch preset {
	case "mri", "ct", "open", "carm", "scifi", "abandoned":
	default:
		return nil, mmriReport{}, fmt.Errorf("gen mesh mri: invalid style %q", opts.Preset)
	}

	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mmriReport{}, fmt.Errorf("gen mesh mri: scale must be finite and > 0, got %v", opts.Scale)
	}
	if math.IsNaN(opts.TablePos) || math.IsInf(opts.TablePos, 0) || opts.TablePos < 0 || opts.TablePos > 1 {
		return nil, mmriReport{}, fmt.Errorf("gen mesh mri: table-pos must be in [0, 1], got %v", opts.TablePos)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mmriDefaultFinishForPreset(preset)
	}
	switch finish {
	case "clinical", "blue", "gray", "weathered", "scifi":
	default:
		return nil, mmriReport{}, fmt.Errorf("gen mesh mri: invalid finish %q", opts.Finish)
	}

	rng := mmriNewRNG(opts.Seed)
	mp := mmriNewParts()

	switch preset {
	case "mri":
		mmriBuildMRI(mp, opts.TablePos, rng, false)
	case "ct":
		mmriBuildCT(mp, opts.TablePos, rng)
	case "open":
		mmriBuildOpen(mp, opts.TablePos, rng)
	case "carm":
		mmriBuildCArm(mp, opts.TablePos, rng)
	case "scifi":
		mmriBuildSciFi(mp, opts.TablePos, rng)
	case "abandoned":
		mmriBuildMRI(mp, opts.TablePos, rng, true)
	}

	if opts.Console {
		cartX := 1.65
		cartZ := 0.85
		cartYaw := -0.35
		if preset == "carm" {
			cartX = -1.25
			cartZ = 0.25
			cartYaw = 0.35
		} else if preset == "ct" {
			cartX = 1.55
			cartZ = 1.10
			cartYaw = -0.40
		}
		mmriBuildConsoleCart(mp, cartX, cartZ, cartYaw, rng)
	}

	// Ground all geometry cleanly on Y = 0 and apply uniform scale.
	allMeshes := mp.all()
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.Scale)
	shiftY := float32(-minY)
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].X *= sc
			sm.positions[i].Y = (sm.positions[i].Y + shiftY) * sc
			sm.positions[i].Z *= sc
		}
	}

	pal := mmriPaletteForFinish(finish)
	gantryCol := mmriMustHexLinear(pal.gantryHex)
	trimCol := mmriMustHexLinear(pal.trimHex)
	metalCol := mmriMustHexLinear(pal.metalHex)
	cushCol := mmriMustHexLinear(pal.cushionHex)
	emissiveCol := mmriMustHexLinear(pal.emissiveHex)

	makeMat := func(name string, col [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	emissiveMat := scenemodel.Material{
		Name:      "mri_emissive",
		Roughness: 0.16,
		Metallic:  0.05,
	}
	if opts.Lit {
		emissiveMat.BaseColor = math3d.Vec4{
			X: float32(emissiveCol[0]),
			Y: float32(emissiveCol[1]),
			Z: float32(emissiveCol[2]),
			W: 1.0,
		}
		emissiveMat.Emissive = math3d.Vec3{
			X: float32(emissiveCol[0]) * pal.emissiveStr,
			Y: float32(emissiveCol[1]) * pal.emissiveStr,
			Z: float32(emissiveCol[2]) * pal.emissiveStr,
		}
	} else {
		offCol := mmriMustHexLinear("#161d24")
		emissiveMat.BaseColor = math3d.Vec4{
			X: float32(offCol[0]),
			Y: float32(offCol[1]),
			Z: float32(offCol[2]),
			W: 1.0,
		}
	}

	matDefs := []struct {
		sm  *mmriSubmesh
		mat scenemodel.Material
	}{
		{mp.gantry, makeMat("mri_gantry", gantryCol, pal.gantryRough, pal.gantryMetal)},
		{mp.trim, makeMat("mri_trim", trimCol, pal.trimRough, pal.trimMetal)},
		{mp.metal, makeMat("mri_metal", metalCol, pal.metalRough, pal.metalMetal)},
		{mp.cushion, makeMat("mri_cushion", cushCol, pal.cushRough, pal.cushMetal)},
		{mp.emissive, emissiveMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 || len(md.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   md.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mri_scanner")
	if err := root.AddChild(node); err != nil {
		return nil, mmriReport{}, fmt.Errorf("gen mesh mri: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mri_scanner": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mri_scanner",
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

	rep := mmriReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		TablePos:  opts.TablePos,
		Lit:       opts.Lit,
		Console:   opts.Console,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmriCleanVec3(bMin),
		BoundsMax: mmriCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmriWriteGLB(outPath string, opts mmriOptions) (mmriReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmriReport{}, errors.New("gen mesh mri: output path is required")
	}

	built, rep, err := mmriBuild(opts)
	if err != nil {
		return mmriReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmriReport{}, fmt.Errorf("gen mesh mri: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmriReport{}, fmt.Errorf("gen mesh mri: mkdir: %w", err)
	}
	if err := mmriWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmriReport{}, fmt.Errorf("gen mesh mri: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mmriBuildMRI builds the iconic clinical white rounded-square superconducting MRI magnet
// gantry, or its weathered abandoned-hospital variant when abandoned is true.
func mmriBuildMRI(mp *mmriParts, tablePos float64, rng *mmriRNG, abandoned bool) {
	// Heavy grounded base plinth and isolation feet.
	mmriAddBox(mp.metal, 0, 0.04, -0.05, 1.88, 0.08, 1.72)
	mmriAddBox(mp.gantry, 0, 0.14, -0.05, 1.98, 0.14, 1.76)

	// Main rounded-square superconducting magnet gantry (deep circular patient bore).
	boreCY := 1.18
	boreR := 0.37
	mmriAddSuperellipseGantryZ(mp.gantry, 0, boreCY, -0.95, 0.85, 1.06, 1.02, 4.4, boreR, 40)

	// Flared front and rear entrance shroud rings.
	mmriAddTubeZ(mp.gantry, 0, boreCY, 0.85, 0.94, boreR+0.02, boreR+0.13, 36)
	mmriAddTubeZ(mp.gantry, 0, boreCY, -1.02, -0.95, boreR+0.02, boreR+0.11, 36)

	// Accent trim bands along flanks and bore entrance bezel.
	mmriAddTubeZ(mp.trim, 0, boreCY, 0.92, 0.96, boreR+0.04, boreR+0.09, 36)
	mmriAddTubeZ(mp.trim, 0, boreCY, -1.03, -1.00, boreR+0.04, boreR+0.08, 36)
	mmriAddBox(mp.trim, -1.07, 1.18, -0.05, 0.03, 0.18, 1.62)
	mmriAddBox(mp.trim, 1.07, 1.18, -0.05, 0.03, 0.18, 1.62)
	mmriAddBox(mp.trim, 0, 2.21, -0.05, 1.40, 0.04, 1.40)

	// Cryogen turret / quench vent chimney on top of the magnet.
	mmriAddCylinderY(mp.gantry, 0, 2.22, 2.48, -0.35, 0.24, 0.20, 24)
	mmriAddCylinderY(mp.metal, 0, 2.48, 2.66, -0.35, 0.11, 0.11, 20)
	mmriAddCylinderY(mp.trim, 0, 2.22, 2.30, -0.35, 0.26, 0.26, 24)

	// Ambient interior bore LED rings (front, middle, rear).
	mmriAddTorusZ(mp.emissive, 0, boreCY, 0.82, boreR+0.015, 0.018, 36, 10)
	mmriAddTorusZ(mp.emissive, 0, boreCY, -0.05, boreR+0.012, 0.014, 36, 10)
	mmriAddTorusZ(mp.emissive, 0, boreCY, -0.90, boreR+0.015, 0.016, 36, 10)

	// Front digital control display panel on the upper-right cheek of the gantry.
	mmriAddBox(mp.trim, 0.70, 1.56, 0.87, 0.34, 0.26, 0.05)
	mmriAddBox(mp.emissive, 0.70, 1.58, 0.896, 0.26, 0.16, 0.012)
	// Emergency stop button on left cheek.
	mmriAddBox(mp.metal, -0.70, 1.50, 0.87, 0.14, 0.14, 0.04)
	mmriAddCylinderZ(mp.trim, -0.70, 1.50, 0.89, 0.93, 0.035, 0.035, 16)

	// Motorized cantilevered patient sliding couch table.
	mmriBuildPatientCouch(mp, boreCY-0.25, 0.95, 2.45, tablePos, abandoned, rng)

	if abandoned {
		// Recessed dark service cavity on left flank with exposed internal coils and pipes.
		mmriAddBox(mp.metal, -1.03, 0.72, 0.10, 0.10, 0.64, 0.56)
		mmriAddCylinderZ(mp.trim, -1.01, 0.82, -0.10, 0.30, 0.06, 0.06, 14)
		mmriAddCylinderZ(mp.metal, -1.01, 0.64, -0.10, 0.30, 0.045, 0.045, 14)
		mmriAddCylinderY(mp.trim, -1.00, 0.44, 0.98, -0.02, 0.03, 0.03, 12)

		// Swung-open service access panel door hinged on the front-left edge.
		openAngle := 1.05 + (rng.float64()-0.5)*0.25
		axX := mmriVec3{math.Cos(openAngle), 0, -math.Sin(openAngle)}
		axY := mmriVec3{0, 1, 0}
		axZ := mmriVec3{math.Sin(openAngle), 0, math.Cos(openAngle)}
		doorCenter := mmriVec3{
			-1.08 - 0.26*math.Sin(openAngle),
			0.72,
			0.38 - 0.26*math.Cos(openAngle),
		}
		mmriAddOrientedBox(mp.gantry, doorCenter, axX, axY, axZ, 0.035, 0.66, 0.56)

		// Fallen loose housing cover & cable conduit on the floor.
		debrisYaw := 0.42 + rng.float64()*0.35
		dx := mmriVec3{math.Cos(debrisYaw), 0, -math.Sin(debrisYaw)}
		dz := mmriVec3{math.Sin(debrisYaw), 0, math.Cos(debrisYaw)}
		mmriAddOrientedBox(mp.gantry, mmriVec3{-1.38, 0.025, 0.88}, dx, axY, dz, 0.44, 0.04, 0.32)
		mmriAddCylinderX(mp.metal, -1.45, -0.95, 0.025, 0.45, 0.022, 0.022, 10)
	}
}

// mmriBuildCT builds a slimmer angled ring-donut CT scanner gantry with sliding patient
// table and integrated technician control console desk.
func mmriBuildCT(mp *mmriParts, tablePos float64, rng *mmriRNG) {
	// Grounded floor base and dual trunnion pivot stanchions.
	mmriAddBox(mp.metal, 0, 0.04, -0.05, 1.76, 0.08, 1.06)
	mmriAddBox(mp.gantry, 0, 0.16, -0.05, 1.84, 0.18, 1.12)
	mmriAddBox(mp.gantry, -0.82, 0.62, -0.05, 0.24, 0.78, 0.68)
	mmriAddBox(mp.gantry, 0.82, 0.62, -0.05, 0.24, 0.78, 0.68)

	// Slimmer tilted ring-donut CT gantry (tilted 8 degrees backward around X).
	tilt := -0.14
	boreCY := 1.12
	boreR := 0.42
	mmriAddTiltedSuperellipseGantryZ(mp.gantry, 0, boreCY, -0.05, 0.74, 1.02, 0.96, 3.2, boreR, tilt, 40)

	// Front and rear trim bezels around the wide CT bore.
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)
	frontZ := -0.05 + 0.38*cosT
	frontY := boreCY + 0.38*sinT
	mmriAddTiltedRing(mp.trim, 0, frontY, frontZ, boreR+0.02, boreR+0.09, 0.05, tilt, 36)
	mmriAddTiltedRing(mp.emissive, 0, frontY-0.02*sinT, frontZ-0.02*cosT, boreR-0.005, boreR+0.02, 0.022, tilt, 36)

	// Dual side digital control touchscreens on front cheeks.
	for _, side := range []float64{-1, 1} {
		mmriAddBox(mp.trim, side*0.72, 1.24, 0.34, 0.22, 0.20, 0.04)
		mmriAddBox(mp.emissive, side*0.72, 1.25, 0.365, 0.16, 0.13, 0.01)
	}

	// Top laser alignment visor.
	mmriAddBox(mp.trim, 0, 2.08, 0.06, 0.46, 0.08, 0.28)
	mmriAddBox(mp.emissive, 0, 2.05, 0.21, 0.26, 0.025, 0.02)

	// Cantilevered CT patient sliding table.
	mmriBuildPatientCouch(mp, boreCY-0.26, 0.42, 2.08, tablePos, false, rng)

	// Integrated compact control console desk positioned on the operator side.
	mmriAddBox(mp.metal, -1.52, 0.03, 1.22, 0.88, 0.06, 0.58)
	mmriAddBox(mp.gantry, -1.52, 0.40, 1.22, 0.82, 0.68, 0.52)
	mmriAddBox(mp.trim, -1.52, 0.76, 1.24, 0.94, 0.05, 0.64)
	// Keyboard & intercom pod.
	mmriAddBox(mp.metal, -1.52, 0.80, 1.38, 0.46, 0.03, 0.18)
	// Dual angled operator monitors.
	for _, ox := range []float64{-1.72, -1.32} {
		mmriAddCylinderY(mp.metal, ox, 0.78, 0.96, 1.06, 0.025, 0.025, 12)
		mmriAddBox(mp.trim, ox, 1.08, 1.06, 0.36, 0.25, 0.035)
		mmriAddBox(mp.emissive, ox, 1.08, 1.082, 0.32, 0.21, 0.01)
	}
}

// mmriBuildOpen builds a dual-pillar open-sided magnetic resonance scanner with a
// floating upper magnet disc and open-access sliding patient couch.
func mmriBuildOpen(mp *mmriParts, tablePos float64, rng *mmriRNG) {
	// Grounded floor plinth and lower circular magnet pole disc.
	mmriAddCylinderY(mp.metal, 0, 0.0, 0.08, -0.10, 0.96, 0.98, 36)
	mmriAddCylinderY(mp.gantry, 0, 0.08, 0.56, -0.10, 1.04, 1.02, 36)
	mmriAddCylinderY(mp.trim, 0, 0.28, 0.36, -0.10, 1.055, 1.055, 36)
	// Recessed lower pole emitter ring.
	mmriAddCylinderY(mp.emissive, 0, 0.555, 0.575, -0.10, 0.66, 0.66, 32)
	mmriAddCylinderY(mp.gantry, 0, 0.56, 0.585, -0.10, 0.60, 0.60, 32)

	// Dual structural rear/side support pillars holding the floating upper magnet disc.
	for _, side := range []float64{-1, 1} {
		px := side * 0.78
		pz := -0.44
		mmriAddCylinderY(mp.gantry, px, 0.50, 1.48, pz, 0.22, 0.22, 24)
		mmriAddCylinderY(mp.metal, px, 0.52, 1.46, pz, 0.23, 0.23, 24)
		mmriAddBox(mp.gantry, px, 0.99, pz-0.08, 0.30, 0.96, 0.30)
		mmriAddBox(mp.trim, px+side*0.155, 0.99, pz-0.06, 0.03, 0.86, 0.14)
	}
	// Rear structural bridge spine connecting the dual pillars.
	mmriAddBox(mp.gantry, 0, 0.99, -0.68, 1.56, 0.88, 0.24)
	mmriAddBox(mp.trim, 0, 0.99, -0.81, 1.22, 0.56, 0.04)

	// Floating upper magnet disc with ambient underside bore illumination ring.
	mmriAddCylinderY(mp.gantry, 0, 1.44, 1.94, -0.10, 1.02, 0.98, 36)
	mmriAddCylinderY(mp.trim, 0, 1.66, 1.74, -0.10, 1.035, 1.035, 36)
	mmriAddCylinderY(mp.emissive, 0, 1.425, 1.445, -0.10, 0.68, 0.68, 32)
	mmriAddCylinderY(mp.gantry, 0, 1.415, 1.44, -0.10, 0.62, 0.62, 32)
	// Top cryogen manifold dome.
	mmriAddCylinderY(mp.gantry, 0, 1.94, 2.12, -0.25, 0.34, 0.26, 24)
	mmriAddCylinderY(mp.metal, 0, 2.12, 2.26, -0.25, 0.12, 0.12, 18)

	// Front pillar touchscreen control interface.
	mmriAddBox(mp.trim, 0.78, 1.18, -0.20, 0.24, 0.20, 0.05)
	mmriAddBox(mp.emissive, 0.78, 1.19, -0.172, 0.18, 0.14, 0.01)

	// Open-access sliding patient couch positioned between the lower and upper poles.
	mmriBuildPatientCouch(mp, 0.76, 0.92, 2.15, tablePos, false, rng)
}

// mmriBuildCArm builds a wheeled surgical operating-room mobile C-arm X-ray fluoroscope
// arc with motorized boom and companion surgical monitor cart.
func mmriBuildCArm(mp *mmriParts, tablePos float64, rng *mmriRNG) {
	// Wheeled mobile chassis base with 4 caster assemblies grounded at Y = 0.
	chassisY := 0.15
	mmriAddBox(mp.metal, 0, chassisY, -0.35, 0.78, 0.12, 0.96)
	mmriAddBox(mp.gantry, 0, 0.42, -0.45, 0.68, 0.46, 0.78)
	mmriAddBox(mp.trim, 0, 0.66, -0.45, 0.70, 0.05, 0.80)

	// Four caster wheel assemblies.
	for _, wx := range []float64{-0.32, 0.32} {
		for _, wz := range []float64{-0.74, 0.04} {
			mmriAddCylinderY(mp.metal, wx, 0.06, 0.12, wz, 0.032, 0.032, 12)
			mmriAddCylinderX(mp.metal, wx-0.025, wx+0.025, 0.055, wz, 0.055, 0.055, 16)
		}
	}

	// Rear steering push handle.
	mmriAddCylinderY(mp.metal, -0.24, 0.66, 0.94, -0.80, 0.018, 0.018, 10)
	mmriAddCylinderY(mp.metal, 0.24, 0.66, 0.94, -0.80, 0.018, 0.018, 10)
	mmriAddCylinderX(mp.trim, -0.26, 0.26, 0.94, -0.80, 0.022, 0.022, 12)

	// Operator console keypad & status screen on top of main chassis.
	mmriAddBox(mp.trim, 0, 0.82, -0.58, 0.42, 0.18, 0.22)
	mmriAddBox(mp.emissive, 0, 0.915, -0.58, 0.32, 0.015, 0.14)

	// Vertical telescoping lift column + horizontal slide boom (extended by tablePos).
	mmriAddCylinderY(mp.metal, 0, 0.66, 1.24, -0.28, 0.095, 0.095, 20)
	mmriAddBox(mp.gantry, 0, 1.18, -0.18, 0.28, 0.24, 0.42)
	boomExt := tablePos * 0.32
	mmriAddBox(mp.metal, 0, 1.18, 0.10+boomExt*0.5, 0.14, 0.14, 0.46+boomExt)

	// Orbital C-arm clamp collar.
	arcCenterZ := 0.88 + boomExt
	arcCenterY := 1.18
	arcR := 0.68
	mmriAddBox(mp.trim, 0, arcCenterY, arcCenterZ-arcR, 0.20, 0.22, 0.18)

	// Swept C-arm fluoroscope arc in the Y-Z plane (spanning ~195 degrees).
	mmriAddCArmArc(mp.gantry, 0, arcCenterY, arcCenterZ, arcR, 0.048, -1.70, 1.70, 28, 14)
	mmriAddCArmArc(mp.metal, 0, arcCenterY, arcCenterZ, arcR-0.042, 0.016, -1.62, 1.62, 24, 10)

	// Upper cylindrical X-ray image intensifier / flat-panel detector drum.
	topAng := 1.65
	topY := arcCenterY + arcR*math.Sin(topAng)
	topZ := arcCenterZ - arcR*math.Cos(topAng)
	mmriAddCylinderY(mp.gantry, 0, topY-0.22, topY+0.12, topZ, 0.17, 0.15, 24)
	mmriAddCylinderY(mp.trim, 0, topY-0.24, topY-0.20, topZ, 0.18, 0.18, 24)
	mmriAddCylinderY(mp.emissive, 0, topY-0.25, topY-0.235, topZ, 0.08, 0.08, 20)

	// Lower X-ray tube tank & collimator assembly.
	botAng := -1.65
	botY := arcCenterY + arcR*math.Sin(botAng)
	botZ := arcCenterZ - arcR*math.Cos(botAng)
	mmriAddCylinderY(mp.gantry, 0, botY-0.12, botY+0.16, botZ, 0.14, 0.11, 20)
	mmriAddCylinderY(mp.metal, 0, botY+0.16, botY+0.24, botZ, 0.08, 0.07, 18)
	mmriAddCylinderY(mp.trim, 0, botY-0.02, botY+0.03, botZ, 0.15, 0.15, 20)

	// Companion surgical monitor cart next to the C-arm.
	mmriBuildConsoleCart(mp, 1.18, 0.18, -0.28, rng)
}

// mmriBuildSciFi builds a futuristic sleek white-and-cyan sci-fi neural/cellular
// scanner tunnel with hovering ring emitters and glowing holographic vitals display.
func mmriBuildSciFi(mp *mmriParts, tablePos float64, rng *mmriRNG) {
	// Sculpted beveled floor deck with recessed emissive light strips.
	mmriAddBox(mp.metal, 0, 0.04, 0.25, 2.04, 0.08, 3.10)
	mmriAddBox(mp.gantry, 0, 0.10, 0.25, 1.92, 0.06, 2.96)
	mmriAddBox(mp.emissive, -0.88, 0.132, 0.25, 0.035, 0.012, 2.72)
	mmriAddBox(mp.emissive, 0.88, 0.132, 0.25, 0.035, 0.012, 2.72)

	// Swept arched dorsal spine rail supporting the segmented scanner emitter rings.
	mmriAddBox(mp.trim, 0, 1.92, -0.25, 0.28, 0.14, 1.84)
	mmriAddBox(mp.metal, 0, 1.02, -1.12, 0.42, 1.84, 0.26)
	mmriAddBox(mp.gantry, 0, 1.075, -1.155, 0.56, 1.71, 0.17)

	// Three hovering ring emitters with glowing inner cyan plasma halos.
	boreCY := 1.10
	ringZs := []float64{-0.78, -0.18, 0.42}
	for i, rz := range ringZs {
		outerR := 0.82 - float64(i)*0.03
		innerR := 0.52
		mmriAddTubeZ(mp.gantry, 0, boreCY, rz-0.12, rz+0.12, innerR, outerR, 40)
		mmriAddTubeZ(mp.trim, 0, boreCY, rz-0.14, rz-0.11, innerR+0.04, outerR+0.02, 40)
		mmriAddTubeZ(mp.trim, 0, boreCY, rz+0.11, rz+0.14, innerR+0.04, outerR+0.02, 40)
		mmriAddTorusZ(mp.emissive, 0, boreCY, rz, innerR-0.01, 0.022, 40, 12)
		// Strut tie into dorsal spine.
		mmriAddBox(mp.metal, 0, boreCY+outerR+0.03, rz, 0.16, 0.14, 0.14)
	}

	// Cantilevered bio-bed pedestal and sliding contoured gel mattress.
	mmriAddCylinderY(mp.metal, 0, 0.12, 0.72, 1.25, 0.24, 0.18, 24)
	mmriAddCylinderY(mp.gantry, 0, 0.14, 0.68, 1.25, 0.30, 0.22, 24)
	mmriAddBox(mp.metal, 0, 0.75, 1.02, 0.44, 0.06, 1.24)

	slideZ := -tablePos * 1.15
	bedCenterZ := 1.05 + slideZ
	mmriAddBox(mp.gantry, 0, 0.81, bedCenterZ, 0.68, 0.07, 1.98)
	mmriAddBox(mp.trim, 0, 0.81, bedCenterZ, 0.71, 0.03, 1.88)
	mmriAddBox(mp.cushion, 0, 0.87, bedCenterZ+0.04, 0.58, 0.06, 1.76)
	// Neural halo scanner arch at the head end of the bio-bed.
	mmriAddTorusZ(mp.emissive, 0, 1.05, bedCenterZ-0.78, 0.22, 0.015, 28, 10)
	mmriAddBox(mp.trim, -0.22, 0.94, bedCenterZ-0.78, 0.04, 0.22, 0.06)
	mmriAddBox(mp.trim, 0.22, 0.94, bedCenterZ-0.78, 0.04, 0.22, 0.06)

	// Floating holographic vitals display panel on the right flank.
	mmriAddCylinderY(mp.trim, 0.92, 0.12, 0.96, 0.92, 0.10, 0.07, 20)
	mmriAddCylinderY(mp.emissive, 0.92, 0.96, 1.00, 0.92, 0.08, 0.08, 20)
	holoYaw := -0.45 + (rng.float64()-0.5)*0.08
	hx := mmriVec3{math.Cos(holoYaw), 0, -math.Sin(holoYaw)}
	hy := mmriVec3{0, 1, 0}
	hz := mmriVec3{math.Sin(holoYaw), 0, math.Cos(holoYaw)}
	mmriAddOrientedBox(mp.emissive, mmriVec3{0.92, 1.38, 0.92}, hx, hy, hz, 0.64, 0.42, 0.012)
	mmriAddOrientedBox(mp.trim, mmriVec3{0.92, 1.15, 0.92}, hx, hy, hz, 0.66, 0.025, 0.025)
	mmriAddOrientedBox(mp.trim, mmriVec3{0.92, 1.61, 0.92}, hx, hy, hz, 0.66, 0.025, 0.025)
}

// mmriBuildPatientCouch constructs the motorized cantilevered patient sliding couch table,
// dark matte rails, padded patient mattress, and head-coil cradle.
func mmriBuildPatientCouch(mp *mmriParts, topY, boreLipZ, tableEndZ, tablePos float64, skewed bool, rng *mmriRNG) {
	pedZ := (boreLipZ + tableEndZ) * 0.55
	pedH := topY - 0.12

	// Grounded motorized pedestal base and telescoping shroud.
	mmriAddBox(mp.metal, 0, 0.035, pedZ, 0.72, 0.07, 1.10)
	mmriAddBox(mp.gantry, 0, 0.07+pedH*0.48, pedZ, 0.56, pedH*0.92, 0.82)
	mmriAddBox(mp.trim, 0, 0.07+pedH*0.48, pedZ+0.415, 0.44, pedH*0.72, 0.025)

	// Fixed lower bridge rails connecting pedestal toward the bore lip.
	railLen := tableEndZ - boreLipZ + 0.15
	railCenterZ := (boreLipZ + tableEndZ) * 0.5
	mmriAddBox(mp.metal, -0.24, topY-0.06, railCenterZ, 0.07, 0.08, railLen)
	mmriAddBox(mp.metal, 0.24, topY-0.06, railCenterZ, 0.07, 0.08, railLen)
	mmriAddBox(mp.gantry, 0, topY-0.08, railCenterZ+0.12, 0.62, 0.06, railLen-0.22)

	// Sliding patient tabletop and padded mattress (slides along -Z into bore).
	slideOffset := -tablePos * 1.15
	topLen := 2.02
	topCenterZ := boreLipZ + topLen*0.46 + slideOffset
	mmriAddBox(mp.gantry, 0, topY, topCenterZ, 0.64, 0.06, topLen)
	mmriAddBox(mp.metal, -0.325, topY, topCenterZ, 0.025, 0.045, topLen-0.06)
	mmriAddBox(mp.metal, 0.325, topY, topCenterZ, 0.025, 0.045, topLen-0.06)

	// Padded patient mattress & head-coil cradle.
	if skewed {
		yaw := 0.11 + (rng.float64()-0.5)*0.06
		axX := mmriVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
		axY := mmriVec3{0, 1, 0}
		axZ := mmriVec3{math.Sin(yaw), 0, math.Cos(yaw)}
		mmriAddOrientedBox(mp.cushion, mmriVec3{0.03, topY + 0.065, topCenterZ + 0.08}, axX, axY, axZ, 0.54, 0.07, topLen-0.28)
		// Slightly askew head-coil resting near the bore end.
		mmriAddOrientedBox(mp.gantry, mmriVec3{-0.06, topY + 0.11, topCenterZ - topLen*0.36}, axX, axY, axZ, 0.28, 0.16, 0.28)
	} else {
		mmriAddBox(mp.cushion, 0, topY+0.065, topCenterZ+0.10, 0.54, 0.07, topLen-0.28)
		// Raised bolster / knee support pad.
		mmriAddBox(mp.cushion, 0, topY+0.115, topCenterZ+0.42, 0.46, 0.06, 0.20)
		// Birdcage head-coil cradle at the bore-facing end.
		coilZ := topCenterZ - topLen*0.39
		mmriAddBox(mp.gantry, 0, topY+0.06, coilZ, 0.34, 0.06, 0.32)
		mmriAddBox(mp.cushion, 0, topY+0.10, coilZ, 0.24, 0.04, 0.26)
		mmriAddTubeZ(mp.gantry, 0, topY+0.17, coilZ-0.14, coilZ+0.14, 0.135, 0.165, 24)
		mmriAddTubeZ(mp.trim, 0, topY+0.17, coilZ+0.13, coilZ+0.155, 0.135, 0.17, 24)
	}
}

// mmriBuildConsoleCart builds an adjacent wheeled technician diagnostic monitor cart.
func mmriBuildConsoleCart(mp *mmriParts, cx, cz, yaw float64, rng *mmriRNG) {
	_ = rng
	axX := mmriVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	axY := mmriVec3{0, 1, 0}
	axZ := mmriVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	toWorld := func(lx, ly, lz float64) mmriVec3 {
		return mmriVec3{
			cx + lx*axX.x + lz*axZ.x,
			ly,
			cz + lx*axX.z + lz*axZ.z,
		}
	}

	// Wheeled base + 4 casters grounded at Y = 0.
	mmriAddOrientedBox(mp.metal, toWorld(0, 0.12, 0), axX, axY, axZ, 0.66, 0.06, 0.56)
	for _, lx := range []float64{-0.26, 0.26} {
		for _, lz := range []float64{-0.22, 0.22} {
			p := toWorld(lx, 0.045, lz)
			mmriAddCylinderY(mp.metal, p.x, 0.0, 0.09, p.z, 0.045, 0.045, 14)
		}
	}

	// Vertical column and keyboard/worktop shelf.
	mmriAddOrientedBox(mp.gantry, toWorld(0, 0.62, -0.06), axX, axY, axZ, 0.16, 0.96, 0.14)
	mmriAddOrientedBox(mp.gantry, toWorld(0, 0.88, 0.06), axX, axY, axZ, 0.68, 0.05, 0.44)
	mmriAddOrientedBox(mp.trim, toWorld(0, 0.915, 0.14), axX, axY, axZ, 0.44, 0.025, 0.16)

	// Dual diagnostic LCD monitors on the upper crossbar.
	mmriAddOrientedBox(mp.metal, toWorld(0, 1.24, -0.06), axX, axY, axZ, 0.62, 0.04, 0.04)
	for _, lx := range []float64{-0.21, 0.21} {
		mmriAddOrientedBox(mp.trim, toWorld(lx, 1.28, -0.02), axX, axY, axZ, 0.38, 0.28, 0.035)
		mmriAddOrientedBox(mp.emissive, toWorld(lx, 1.28, 0.002), axX, axY, axZ, 0.34, 0.24, 0.01)
	}
}

// --- Geometry Primitives ---

type mmriVec3 struct {
	x, y, z float64
}

func (v mmriVec3) add(o mmriVec3) mmriVec3 { return mmriVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmriVec3) sub(o mmriVec3) mmriVec3 { return mmriVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmriVec3) scale(s float64) mmriVec3 {
	return mmriVec3{v.x * s, v.y * s, v.z * s}
}
func (v mmriVec3) cross(o mmriVec3) mmriVec3 {
	return mmriVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mmriVec3) normalize() mmriVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mmriVec3{0, 1, 0}
	}
	return mmriVec3{v.x / l, v.y / l, v.z / l}
}
func (v mmriVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func (sm *mmriSubmesh) addVert(pos, norm mmriVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos.to32())
	sm.normals = append(sm.normals, norm.normalize().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mmriSubmesh) addQuad(p0, p1, p2, p3, norm mmriVec3) {
	i0 := sm.addVert(p0, norm, 0, 0)
	i1 := sm.addVert(p1, norm, 1, 0)
	i2 := sm.addVert(p2, norm, 1, 1)
	i3 := sm.addVert(p3, norm, 0, 1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func mmriAddBox(sm *mmriSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mmriAddOrientedBox(sm, mmriVec3{cx, cy, cz}, mmriVec3{1, 0, 0}, mmriVec3{0, 1, 0}, mmriVec3{0, 0, 1}, sx, sy, sz)
}

func mmriAddOrientedBox(sm *mmriSubmesh, center, axX, axY, axZ mmriVec3, sx, sy, sz float64) {
	hx := axX.scale(sx * 0.5)
	hy := axY.scale(sy * 0.5)
	hz := axZ.scale(sz * 0.5)

	// 8 corners
	c := func(dx, dy, dz float64) mmriVec3 {
		return center.add(hx.scale(dx)).add(hy.scale(dy)).add(hz.scale(dz))
	}
	// +Z (front)
	sm.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), axZ)
	// -Z (back)
	sm.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), axZ.scale(-1))
	// +X (right)
	sm.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), axX)
	// -X (left)
	sm.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), axX.scale(-1))
	// +Y (top)
	sm.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), axY)
	// -Y (bottom)
	sm.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), axY.scale(-1))
}

func mmriAddCylinderY(sm *mmriSubmesh, cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	dy := y1 - y0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs) * 2 * math.Pi
		t1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p00 := mmriVec3{cx + r0*c0, y0, cz + r0*s0}
		p01 := mmriVec3{cx + r0*c1, y0, cz + r0*s1}
		p10 := mmriVec3{cx + r1*c0, y1, cz + r1*s0}
		p11 := mmriVec3{cx + r1*c1, y1, cz + r1*s1}

		n0 := mmriVec3{c0 * dy, dr, s0 * dy}.normalize()
		n1 := mmriVec3{c1 * dy, dr, s1 * dy}.normalize()
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := sm.addVert(p00, n0, u0, 0)
		i1 := sm.addVert(p10, n0, u0, 1)
		i2 := sm.addVert(p11, n1, u1, 1)
		i3 := sm.addVert(p01, n1, u1, 0)
		sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
	}
	// Top cap
	if r1 > 1e-6 {
		topCenter := sm.addVert(mmriVec3{cx, y1, cz}, mmriVec3{0, 1, 0}, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{cx + r1*c, y1, cz + r1*s}, mmriVec3{0, 1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, topCenter, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	// Bottom cap
	if r0 > 1e-6 {
		botCenter := sm.addVert(mmriVec3{cx, y0, cz}, mmriVec3{0, -1, 0}, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{cx + r0*c, y0, cz + r0*s}, mmriVec3{0, -1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, botCenter, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func mmriAddCylinderZ(sm *mmriSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
	}
	dz := z1 - z0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs) * 2 * math.Pi
		t1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p00 := mmriVec3{cx + r0*c0, cy + r0*s0, z0}
		p01 := mmriVec3{cx + r0*c1, cy + r0*s1, z0}
		p10 := mmriVec3{cx + r1*c0, cy + r1*s0, z1}
		p11 := mmriVec3{cx + r1*c1, cy + r1*s1, z1}

		n0 := mmriVec3{c0 * dz, s0 * dz, dr}.normalize()
		n1 := mmriVec3{c1 * dz, s1 * dz, dr}.normalize()
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := sm.addVert(p00, n0, u0, 0)
		i1 := sm.addVert(p01, n1, u1, 0)
		i2 := sm.addVert(p11, n1, u1, 1)
		i3 := sm.addVert(p10, n0, u0, 1)
		sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
	}
	if r1 > 1e-6 {
		fc := sm.addVert(mmriVec3{cx, cy, z1}, mmriVec3{0, 0, 1}, 0.5, 0.5)
		rs := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{cx + r1*c, cy + r1*s, z1}, mmriVec3{0, 0, 1}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, fc, rs+uint32(i), rs+uint32(i+1))
		}
	}
	if r0 > 1e-6 {
		bc := sm.addVert(mmriVec3{cx, cy, z0}, mmriVec3{0, 0, -1}, 0.5, 0.5)
		rs := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{cx + r0*c, cy + r0*s, z0}, mmriVec3{0, 0, -1}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, bc, rs+uint32(i+1), rs+uint32(i))
		}
	}
}

func mmriAddCylinderX(sm *mmriSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if x1 < x0 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	dx := x1 - x0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs) * 2 * math.Pi
		t1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p00 := mmriVec3{x0, cy + r0*c0, cz + r0*s0}
		p01 := mmriVec3{x0, cy + r0*c1, cz + r0*s1}
		p10 := mmriVec3{x1, cy + r1*c0, cz + r1*s0}
		p11 := mmriVec3{x1, cy + r1*c1, cz + r1*s1}

		n0 := mmriVec3{dr, c0 * dx, s0 * dx}.normalize()
		n1 := mmriVec3{dr, c1 * dx, s1 * dx}.normalize()
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := sm.addVert(p00, n0, u0, 0)
		i1 := sm.addVert(p10, n0, u0, 1)
		i2 := sm.addVert(p11, n1, u1, 1)
		i3 := sm.addVert(p01, n1, u1, 0)
		sm.indices = append(sm.indices, i0, i2, i1, i0, i3, i2)
	}
	if r1 > 1e-6 {
		rc := sm.addVert(mmriVec3{x1, cy, cz}, mmriVec3{1, 0, 0}, 0.5, 0.5)
		rs := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{x1, cy + r1*c, cz + r1*s}, mmriVec3{1, 0, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, rc, rs+uint32(i), rs+uint32(i+1))
		}
	}
	if r0 > 1e-6 {
		lc := sm.addVert(mmriVec3{x0, cy, cz}, mmriVec3{-1, 0, 0}, 0.5, 0.5)
		rs := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(t), math.Sin(t)
			sm.addVert(mmriVec3{x0, cy + r0*c, cz + r0*s}, mmriVec3{-1, 0, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, lc, rs+uint32(i+1), rs+uint32(i))
		}
	}
}

// mmriAddTubeZ creates a watertight annular cylinder along Z with outer wall, inner bore wall, and front/back caps.
func mmriAddTubeZ(sm *mmriSubmesh, cx, cy, z0, z1, rInner, rOuter float64, segs int) {
	mmriAddSuperellipseGantryZ(sm, cx, cy, z0, z1, rOuter, rOuter, 2.0, rInner, segs)
}

// mmriSuperellipsePoint evaluates a superellipse boundary point at angle theta.
func mmriSuperellipsePoint(theta, halfW, halfH, exp float64) (float64, float64) {
	c := math.Cos(theta)
	s := math.Sin(theta)
	ac := math.Abs(c)
	as := math.Abs(s)
	denom := math.Pow(math.Pow(ac, exp)+math.Pow(as, exp), 1.0/exp)
	if denom < 1e-12 {
		return halfW, 0
	}
	return halfW * c / denom, halfH * s / denom
}

// mmriAddSuperellipseGantryZ builds a watertight rounded-square (superellipse) outer housing
// with a circular bore tunnel along Z from z0 to z1.
func mmriAddSuperellipseGantryZ(sm *mmriSubmesh, cx, cy, z0, z1, halfW, halfH, exp, boreR float64, segs int) {
	if segs < 12 {
		segs = 12
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs) * 2 * math.Pi
		t1 := float64(i+1) / float64(segs) * 2 * math.Pi
		ox0, oy0 := mmriSuperellipsePoint(t0, halfW, halfH, exp)
		ox1, oy1 := mmriSuperellipsePoint(t1, halfW, halfH, exp)
		ix0, iy0 := boreR*math.Cos(t0), boreR*math.Sin(t0)
		ix1, iy1 := boreR*math.Cos(t1), boreR*math.Sin(t1)

		// Outer wall
		op00 := mmriVec3{cx + ox0, cy + oy0, z0}
		op01 := mmriVec3{cx + ox1, cy + oy1, z0}
		op10 := mmriVec3{cx + ox0, cy + oy0, z1}
		op11 := mmriVec3{cx + ox1, cy + oy1, z1}
		outNorm := op01.sub(op00).cross(op10.sub(op00)).normalize()
		sm.addQuad(op00, op01, op11, op10, outNorm)

		// Inner circular bore wall (normals face inward toward bore axis)
		ip00 := mmriVec3{cx + ix0, cy + iy0, z0}
		ip01 := mmriVec3{cx + ix1, cy + iy1, z0}
		ip10 := mmriVec3{cx + ix0, cy + iy0, z1}
		ip11 := mmriVec3{cx + ix1, cy + iy1, z1}
		inN0 := mmriVec3{-math.Cos(t0), -math.Sin(t0), 0}
		inN1 := mmriVec3{-math.Cos(t1), -math.Sin(t1), 0}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ii0 := sm.addVert(ip00, inN0, u0, 0)
		ii1 := sm.addVert(ip10, inN0, u0, 1)
		ii2 := sm.addVert(ip11, inN1, u1, 1)
		ii3 := sm.addVert(ip01, inN1, u1, 0)
		sm.indices = append(sm.indices, ii0, ii1, ii2, ii0, ii2, ii3)

		// Front annular cap (+Z)
		sm.addQuad(ip10, op10, op11, ip11, mmriVec3{0, 0, 1})
		// Back annular cap (-Z)
		sm.addQuad(ip00, ip01, op01, op00, mmriVec3{0, 0, -1})
	}
}

// mmriAddTiltedSuperellipseGantryZ builds a superellipse gantry tilted around the X axis.
func mmriAddTiltedSuperellipseGantryZ(sm *mmriSubmesh, cx, cy, cz, depth, halfW, halfH, exp, boreR, tilt float64, segs int) {
	if segs < 12 {
		segs = 12
	}
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)
	rot := func(x, y, z float64) mmriVec3 {
		ry := y*cosT - z*sinT
		rz := y*sinT + z*cosT
		return mmriVec3{cx + x, cy + ry, cz + rz}
	}
	rotN := func(x, y, z float64) mmriVec3 {
		return mmriVec3{x, y*cosT - z*sinT, y*sinT + z*cosT}.normalize()
	}
	hz := depth * 0.5
	frontN := rotN(0, 0, 1)
	backN := rotN(0, 0, -1)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs) * 2 * math.Pi
		t1 := float64(i+1) / float64(segs) * 2 * math.Pi
		ox0, oy0 := mmriSuperellipsePoint(t0, halfW, halfH, exp)
		ox1, oy1 := mmriSuperellipsePoint(t1, halfW, halfH, exp)
		ix0, iy0 := boreR*math.Cos(t0), boreR*math.Sin(t0)
		ix1, iy1 := boreR*math.Cos(t1), boreR*math.Sin(t1)

		op00 := rot(ox0, oy0, -hz)
		op01 := rot(ox1, oy1, -hz)
		op10 := rot(ox0, oy0, hz)
		op11 := rot(ox1, oy1, hz)
		outN := op01.sub(op00).cross(op10.sub(op00)).normalize()
		sm.addQuad(op00, op01, op11, op10, outN)

		ip00 := rot(ix0, iy0, -hz)
		ip01 := rot(ix1, iy1, -hz)
		ip10 := rot(ix0, iy0, hz)
		ip11 := rot(ix1, iy1, hz)
		inN0 := rotN(-math.Cos(t0), -math.Sin(t0), 0)
		inN1 := rotN(-math.Cos(t1), -math.Sin(t1), 0)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ii0 := sm.addVert(ip00, inN0, u0, 0)
		ii1 := sm.addVert(ip10, inN0, u0, 1)
		ii2 := sm.addVert(ip11, inN1, u1, 1)
		ii3 := sm.addVert(ip01, inN1, u1, 0)
		sm.indices = append(sm.indices, ii0, ii1, ii2, ii0, ii2, ii3)

		sm.addQuad(ip10, op10, op11, ip11, frontN)
		sm.addQuad(ip00, ip01, op01, op00, backN)
	}
}

func mmriAddTiltedRing(sm *mmriSubmesh, cx, cy, cz, rInner, rOuter, depth, tilt float64, segs int) {
	mmriAddTiltedSuperellipseGantryZ(sm, cx, cy, cz, depth, rOuter, rOuter, 2.0, rInner, tilt, segs)
}

func mmriAddTorusZ(sm *mmriSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	base := uint32(len(sm.positions))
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
			pos := mmriVec3{cx + r*ct, cy + r*st, cz + minorR*sp}
			norm := mmriVec3{cp * ct, cp * st, sp}
			sm.addVert(pos, norm, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := base + uint32(i+1)*stride + uint32(j)
			c := base + uint32(i+1)*stride + uint32(j+1)
			d := base + uint32(i)*stride + uint32(j+1)
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

// mmriAddCArmArc sweeps a circular cross-section along an arc in the Y-Z plane.
func mmriAddCArmArc(sm *mmriSubmesh, cx, cy, cz, majorR, minorR, startAng, endAng float64, arcSegs, tubeSegs int) {
	if arcSegs < 8 {
		arcSegs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	base := uint32(len(sm.positions))
	stride := uint32(tubeSegs + 1)
	for i := 0; i <= arcSegs; i++ {
		u := float64(i) / float64(arcSegs)
		ang := startAng + u*(endAng-startAng)
		ca, sa := math.Cos(ang), math.Sin(ang)
		center := mmriVec3{cx, cy + majorR*sa, cz - majorR*ca}
		radDir := mmriVec3{0, sa, -ca}
		sideDir := mmriVec3{1, 0, 0}
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			norm := radDir.scale(cp).add(sideDir.scale(sp))
			pos := center.add(norm.scale(minorR))
			sm.addVert(pos, norm, u, v)
		}
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := base + uint32(i+1)*stride + uint32(j)
			c := base + uint32(i+1)*stride + uint32(j+1)
			d := base + uint32(i)*stride + uint32(j+1)
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

// --- Deterministic PRNG & Utility Helpers ---

type mmriRNG struct {
	state uint64
}

func mmriNewRNG(seed int64) *mmriRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmriRNG{state: s}
}

func (r *mmriRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmriRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mmriCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmriCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmriCleanZero(v[0]), mmriCleanZero(v[1]), mmriCleanZero(v[2])}
}

func mmriMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mmriSRGBToLinear(float64(r) / 255.0),
		mmriSRGBToLinear(float64(g) / 255.0),
		mmriSRGBToLinear(float64(b) / 255.0),
	}
}

func mmriSRGBToLinear(c float64) float64 {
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

func mmriWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmri-*.tmp")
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
