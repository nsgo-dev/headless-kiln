package meshtr

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtrdDefaultPreset  = "commercial"
	mtrdDefaultFinish  = "charcoal"
	mtrdDefaultScale   = 1.0
	mtrdDefaultIncline = 0.0
	mtrdDefaultConsole = true
	mtrdDefaultBottle  = false
	mtrdDefaultSeed    = int64(1)

	mtrdMinIncline = 0.0
	mtrdMaxIncline = 15.0
)

var MeshtreadmillCommand = &clikit.Command{
	Name:    "meshtreadmill",
	Summary: "Generate procedural commercial treadmill, curved runner, folding treadmill, VR treadmill, rower, and elliptical GLBs",
	Define:  mtrdDefine,
}

type mtrdOptions struct {
	preset  string
	scale   float64
	incline float64
	console bool
	bottle  bool
	finish  string
	seed    int64
}

type mtrdResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Incline   float64    `json:"incline"`
	Console   bool       `json:"console"`
	Bottle    bool       `json:"bottle"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mtrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		incline float64
		console bool
		bottle  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtrdDefaultPreset, "cardio machine `style`: commercial, curved, folding, vr, rower, or elliptical; kiln gen mesh vrmachine is the full version of vr")
	fs.Float64Var(&scale, "scale", mtrdDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&incline, "incline", mtrdDefaultIncline, "deck incline angle in `degrees` (0..15)")
	fs.BoolVar(&console, "console", mtrdDefaultConsole, "include display console and telemetry screen")
	fs.BoolVar(&bottle, "bottle", mtrdDefaultBottle, "include sport water bottle and draped gym towel accent")
	fs.StringVar(&finish, "finish", mtrdDefaultFinish, "frame `finish`: charcoal, silver, red, or cyber")
	fs.Int64Var(&seed, "seed", mtrdDefaultSeed, "deterministic PRNG `seed` for subtle mechanical variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh treadmill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh treadmill needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "commercial", "curved", "folding", "vr", "rower", "elliptical":
		default:
			return clikit.Usagef("-style must be commercial, curved, folding, vr, rower, or elliptical, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "charcoal", "silver", "red", "cyber":
		default:
			return clikit.Usagef("-finish must be charcoal, silver, red, or cyber, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(incline) || math.IsInf(incline, 0) || incline < mtrdMinIncline || incline > mtrdMaxIncline {
			return clikit.Usagef("-incline must be finite and in [0, 15], got %v", incline)
		}

		opts := mtrdOptions{
			preset:  preset,
			scale:   scale,
			incline: incline,
			console: console,
			bottle:  bottle,
			finish:  finish,
			seed:    seed,
		}

		rep, err := mtrdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrdResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshtreadmill"},
			Output:    rep.Output,
			Preset:    rep.Preset,
			Finish:    rep.Finish,
			Scale:     rep.Scale,
			Incline:   rep.Incline,
			Console:   rep.Console,
			Bottle:    rep.Bottle,
			Seed:      rep.Seed,
			Materials: rep.Materials,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.3g, incline=%.3gdeg, console=%t, bottle=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Scale, doc.Incline, doc.Console, doc.Bottle,
				doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrdWriteGLB(outPath string, opts mtrdOptions) (mtrdResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrdResult{}, errors.New("gen mesh treadmill: output path is required")
	}

	built, rep, err := mtrdBuildScene(opts)
	if err != nil {
		return mtrdResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrdResult{}, fmt.Errorf("gen mesh treadmill: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrdResult{}, fmt.Errorf("gen mesh treadmill: mkdir: %w", err)
	}
	if err := mtrdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrdResult{}, fmt.Errorf("gen mesh treadmill: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtreadmill-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

type mtrdMaterialSet struct {
	frame    *mtrdSubmesh
	belt     *mtrdSubmesh
	aluminum *mtrdSubmesh
	screen   *mtrdSubmesh
	grip     *mtrdSubmesh
	accent   *mtrdSubmesh
}

func mtrdNewMaterialSet() *mtrdMaterialSet {
	return &mtrdMaterialSet{
		frame:    &mtrdSubmesh{},
		belt:     &mtrdSubmesh{},
		aluminum: &mtrdSubmesh{},
		screen:   &mtrdSubmesh{},
		grip:     &mtrdSubmesh{},
		accent:   &mtrdSubmesh{},
	}
}

func (ms *mtrdMaterialSet) all() []*mtrdSubmesh {
	return []*mtrdSubmesh{ms.frame, ms.belt, ms.aluminum, ms.screen, ms.grip, ms.accent}
}

type mtrdPalette struct {
	frameColor    [3]float32
	frameRough    float32
	frameMetal    float32
	accentColor   [3]float32
	accentEmit    [3]float32
	screenColor   [3]float32
	screenEmit    [3]float32
	gripColor     [3]float32
	aluminumColor [3]float32
}

func mtrdFinishPalette(finish string) mtrdPalette {
	switch finish {
	case "silver":
		return mtrdPalette{
			frameColor:    [3]float32{0.68, 0.71, 0.75},
			frameRough:    0.34,
			frameMetal:    0.72,
			accentColor:   [3]float32{0.23, 0.51, 0.96},
			accentEmit:    [3]float32{0.20, 0.48, 0.95},
			screenColor:   [3]float32{0.05, 0.08, 0.13},
			screenEmit:    [3]float32{0.05, 0.10, 0.18},
			gripColor:     [3]float32{0.14, 0.15, 0.17},
			aluminumColor: [3]float32{0.79, 0.81, 0.84},
		}
	case "red":
		return mtrdPalette{
			frameColor:    [3]float32{0.68, 0.12, 0.12},
			frameRough:    0.42,
			frameMetal:    0.28,
			accentColor:   [3]float32{0.96, 0.62, 0.04},
			accentEmit:    [3]float32{0.90, 0.52, 0.05},
			screenColor:   [3]float32{0.06, 0.06, 0.08},
			screenEmit:    [3]float32{0.12, 0.07, 0.04},
			gripColor:     [3]float32{0.11, 0.11, 0.12},
			aluminumColor: [3]float32{0.76, 0.78, 0.80},
		}
	case "cyber":
		return mtrdPalette{
			frameColor:    [3]float32{0.09, 0.11, 0.15},
			frameRough:    0.30,
			frameMetal:    0.66,
			accentColor:   [3]float32{0.00, 0.94, 1.00},
			accentEmit:    [3]float32{0.00, 1.15, 1.35},
			screenColor:   [3]float32{0.03, 0.09, 0.14},
			screenEmit:    [3]float32{0.04, 0.24, 0.34},
			gripColor:     [3]float32{0.14, 0.12, 0.18},
			aluminumColor: [3]float32{0.62, 0.68, 0.74},
		}
	default: // charcoal
		return mtrdPalette{
			frameColor:    [3]float32{0.15, 0.17, 0.20},
			frameRough:    0.50,
			frameMetal:    0.36,
			accentColor:   [3]float32{0.22, 0.74, 0.97},
			accentEmit:    [3]float32{0.18, 0.65, 0.92},
			screenColor:   [3]float32{0.05, 0.07, 0.10},
			screenEmit:    [3]float32{0.04, 0.09, 0.14},
			gripColor:     [3]float32{0.12, 0.13, 0.14},
			aluminumColor: [3]float32{0.76, 0.78, 0.81},
		}
	}
}

func mtrdBuildScene(opts mtrdOptions) (*scenemodel.Built, mtrdResult, error) {
	ms := mtrdNewMaterialSet()
	rng := rand.New(rand.NewSource(opts.seed*7919 + 131))

	switch opts.preset {
	case "commercial":
		mtrdBuildCommercial(ms, opts, rng)
	case "curved":
		mtrdBuildCurved(ms, opts, rng)
	case "folding":
		mtrdBuildFolding(ms, opts, rng)
	case "vr":
		mtrdBuildVR(ms, opts, rng)
	case "rower":
		mtrdBuildRower(ms, opts, rng)
	case "elliptical":
		mtrdBuildElliptical(ms, opts, rng)
	default:
		return nil, mtrdResult{}, fmt.Errorf("gen mesh treadmill: unsupported style %q", opts.preset)
	}

	// Apply uniform scale and ground the entire model cleanly on y=0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * opts.scale)
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) * opts.scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * opts.scale)
			if y := float64(sub.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mtrdFinishPalette(opts.finish)
	type mtrdMatEntry struct {
		sub *mtrdSubmesh
		mat scenemodel.Material
	}
	entries := []mtrdMatEntry{
		{
			sub: ms.frame,
			mat: scenemodel.Material{
				Name:      "treadmill_frame",
				BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: ms.belt,
			mat: scenemodel.Material{
				Name:      "treadmill_belt",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.09, W: 1},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.aluminum,
			mat: scenemodel.Material{
				Name:      "treadmill_aluminum",
				BaseColor: math3d.Vec4{X: pal.aluminumColor[0], Y: pal.aluminumColor[1], Z: pal.aluminumColor[2], W: 1},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.screen,
			mat: scenemodel.Material{
				Name:      "treadmill_screen",
				BaseColor: math3d.Vec4{X: pal.screenColor[0], Y: pal.screenColor[1], Z: pal.screenColor[2], W: 1},
				Roughness: 0.12,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: pal.screenEmit[0], Y: pal.screenEmit[1], Z: pal.screenEmit[2]},
			},
		},
		{
			sub: ms.grip,
			mat: scenemodel.Material{
				Name:      "treadmill_grip",
				BaseColor: math3d.Vec4{X: pal.gripColor[0], Y: pal.gripColor[1], Z: pal.gripColor[2], W: 1},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name:      "treadmill_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: 0.24,
				Metallic:  0.18,
				Emissive:  math3d.Vec3{X: pal.accentEmit[0], Y: pal.accentEmit[1], Z: pal.accentEmit[2]},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("treadmill")
	if err := root.AddChild(node); err != nil {
		return nil, mtrdResult{}, fmt.Errorf("gen mesh treadmill: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"treadmill": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "treadmill",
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

	rep := mtrdResult{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Incline:   opts.incline,
		Console:   opts.console,
		Bottle:    opts.bottle,
		Seed:      opts.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mtrdCleanVec3(bMin),
		BoundsMax: mtrdCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: Commercial gym treadmill
// ---------------------------------------------------------------------------

func mtrdBuildCommercial(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	pivot := mtrdVec3{0, 0.14, -0.92}

	// Grounded lower base rails and leveling feet.
	for _, sx := range []float64{-0.40, 0.40} {
		mtrdAddBox(ms.frame, mtrdVec3{sx, 0.055, 0.06}, 0.065, 0.07, 1.98)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, -0.88}, mtrdVec3{sx, 0.03, -0.88}, 0.042, 0.042, 10)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, 0.96}, mtrdVec3{sx, 0.03, 0.96}, 0.042, 0.042, 10)
		// Front transport wheels.
		mtrdAddCylinder(ms.belt, mtrdVec3{sx - 0.025, 0.048, 1.02}, mtrdVec3{sx + 0.025, 0.048, 1.02}, 0.048, 0.048, 12)
	}
	// Crossbars on base frame.
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.05, 0.92}, 0.84, 0.06, 0.08)
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.05, -0.86}, 0.84, 0.06, 0.08)

	// Incline transformation around rear pivot.
	deckFrame := func(local mtrdVec3) mtrdVec3 {
		return mtrdRotatePitchAround(local, pivot, incRad)
	}
	ux, uy, uz := mtrdPitchBasis(incRad)

	// Main running deck chassis (cushioned elastomer mounts + deck frame).
	mtrdAddBoxOriented(ms.frame, deckFrame(mtrdVec3{0, 0.16, -0.05}), ux, uy, uz, 0.84, 0.11, 1.78)
	// Rear roller end-cap shroud.
	mtrdAddBoxOriented(ms.frame, deckFrame(mtrdVec3{0, 0.175, -0.96}), ux, uy, uz, 0.86, 0.12, 0.11)
	mtrdAddCylinder(ms.aluminum, deckFrame(mtrdVec3{-0.33, 0.17, -0.95}), deckFrame(mtrdVec3{0.33, 0.17, -0.95}), 0.042, 0.042, 12)

	// Running belt surface + subtle transverse tread slats.
	mtrdAddBoxOriented(ms.belt, deckFrame(mtrdVec3{0, 0.222, -0.10}), ux, uy, uz, 0.56, 0.022, 1.56)
	treadCount := 14 + rng.Intn(4)
	for i := 0; i < treadCount; i++ {
		t := float64(i) / float64(treadCount-1)
		z := -0.84 + t*1.48
		mtrdAddBoxOriented(ms.belt, deckFrame(mtrdVec3{0, 0.235, z}), ux, uy, uz, 0.54, 0.006, 0.018)
	}

	// Brushed aluminum side foot rails with safety bevel trim.
	for _, sx := range []float64{-0.355, 0.355} {
		mtrdAddBoxOriented(ms.aluminum, deckFrame(mtrdVec3{sx, 0.232, -0.10}), ux, uy, uz, 0.125, 0.024, 1.60)
		mtrdAddBoxOriented(ms.grip, deckFrame(mtrdVec3{sx, 0.246, -0.10}), ux, uy, uz, 0.085, 0.008, 1.52)
	}

	// Front incline lift actuator piston connecting base to deck.
	actBot := mtrdVec3{0, 0.07, 0.64}
	actTop := deckFrame(mtrdVec3{0, 0.14, 0.64})
	actMid := mtrdLerp(actBot, actTop, 0.45)
	mtrdAddCylinder(ms.frame, actBot, actMid, 0.036, 0.036, 10)
	mtrdAddCylinder(ms.aluminum, actMid, actTop, 0.022, 0.022, 10)

	// Front contoured motor hood + ventilation louvers + LED accent strip.
	mtrdAddBoxOriented(ms.frame, deckFrame(mtrdVec3{0, 0.27, 0.82}), ux, uy, uz, 0.86, 0.17, 0.38)
	mtrdAddBoxOriented(ms.frame, deckFrame(mtrdVec3{0, 0.365, 0.87}), ux, uy, uz, 0.78, 0.05, 0.24)
	for i := 0; i < 4; i++ {
		z := 0.71 + float64(i)*0.055
		mtrdAddBoxOriented(ms.aluminum, deckFrame(mtrdVec3{0, 0.358, z}), ux, uy, uz, 0.52, 0.012, 0.018)
	}
	mtrdAddBoxOriented(ms.accent, deckFrame(mtrdVec3{0, 0.28, 1.012}), ux, uy, uz, 0.62, 0.022, 0.014)

	// Dual heavy-duty angled steel uprights.
	for _, sx := range []float64{-0.40, 0.40} {
		mtrdAddTubePath(ms.frame, []mtrdVec3{
			{sx, 0.09, 0.90},
			{sx, 0.72, 0.86},
			{sx, 1.24, 0.74},
		}, 0.040, 10)
		// Upright aluminum side accent stripe.
		mtrdAddTubePath(ms.aluminum, []mtrdVec3{
			{sx * 1.06, 0.28, 0.88},
			{sx * 1.06, 1.12, 0.76},
		}, 0.010, 8)

		// Sweeping ergonomic safety handrails with soft foam grips.
		railPts := []mtrdVec3{
			{sx, 1.12, 0.76},
			{sx, 1.02, 0.52},
			{sx, 0.96, 0.18},
			{sx, 0.88, 0.08},
		}
		mtrdAddTubePath(ms.frame, railPts[:2], 0.024, 10)
		mtrdAddTubePath(ms.grip, railPts[1:], 0.029, 10)
	}
	// Front structural bridge & heart-rate pulse crossbar.
	mtrdAddCylinder(ms.frame, mtrdVec3{-0.40, 1.08, 0.77}, mtrdVec3{0.40, 1.08, 0.77}, 0.024, 0.024, 10)
	mtrdAddCylinder(ms.grip, mtrdVec3{-0.26, 1.02, 0.66}, mtrdVec3{0.26, 1.02, 0.66}, 0.022, 0.022, 10)
	for _, sx := range []float64{-0.14, 0.14} {
		mtrdAddCylinder(ms.aluminum, mtrdVec3{sx - 0.05, 1.02, 0.66}, mtrdVec3{sx + 0.05, 1.02, 0.66}, 0.025, 0.025, 10)
	}
	// Emergency stop clip.
	mtrdAddBox(ms.accent, mtrdVec3{0, 1.045, 0.64}, 0.045, 0.032, 0.022)

	// Optional touchscreen console with cup holders.
	if opts.console {
		cux, cuy, cuz := mtrdPitchBasis(-0.48)
		consoleCenter := mtrdVec3{0, 1.29, 0.71}
		mtrdAddBoxOriented(ms.frame, consoleCenter, cux, cuy, cuz, 0.86, 0.34, 0.09)
		// Wide glossy touchscreen display.
		screenCenter := mtrdAdd(consoleCenter, mtrdScale(cuz, -0.047))
		mtrdAddBoxOriented(ms.screen, screenCenter, cux, cuy, cuz, 0.54, 0.25, 0.012)
		// Emissive UI telemetry bar & quick-start controls.
		mtrdAddBoxOriented(ms.accent, mtrdAdd(screenCenter, mtrdAdd(mtrdScale(cuy, 0.085), mtrdScale(cuz, -0.008))), cux, cuy, cuz, 0.44, 0.024, 0.006)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(screenCenter, mtrdAdd(mtrdScale(cuy, -0.10), mtrdScale(cuz, -0.008))), cux, cuy, cuz, 0.16, 0.028, 0.008)
		// Left and right recessed cup holder pods.
		for _, sx := range []float64{-0.35, 0.35} {
			mtrdAddCylinder(ms.frame, mtrdVec3{sx, 1.15, 0.68}, mtrdVec3{sx, 1.25, 0.68}, 0.054, 0.058, 12)
			mtrdAddCylinder(ms.aluminum, mtrdVec3{sx, 1.245, 0.68}, mtrdVec3{sx, 1.258, 0.68}, 0.058, 0.058, 12)
		}
	}

	// Optional water bottle & gym towel accent.
	if opts.bottle {
		mtrdAddWaterBottle(ms, mtrdVec3{0.35, 1.20, 0.68})
		mtrdAddDrapedTowel(ms, mtrdVec3{-0.40, 0.99, 0.34}, 0.18, 0.24)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Curved non-motorized manual sprint runner
// ---------------------------------------------------------------------------

func mtrdBuildCurved(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	pivot := mtrdVec3{0, 0.16, -0.82}

	// Heavy steel curved-runner base skids with leveling pads and front wheels.
	for _, sx := range []float64{-0.39, 0.39} {
		mtrdAddBox(ms.frame, mtrdVec3{sx, 0.05, 0.0}, 0.07, 0.07, 1.72)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, -0.78}, mtrdVec3{sx, 0.026, -0.78}, 0.044, 0.044, 10)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, 0.78}, mtrdVec3{sx, 0.026, 0.78}, 0.044, 0.044, 10)
		mtrdAddCylinder(ms.belt, mtrdVec3{sx - 0.022, 0.05, 0.88}, mtrdVec3{sx + 0.022, 0.05, 0.88}, 0.05, 0.05, 12)
	}
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.05, 0.78}, 0.80, 0.055, 0.07)
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.05, -0.78}, 0.80, 0.055, 0.07)

	// Parabolic curved deck profile function y(z).
	curveY := func(z float64) float64 {
		// Dips in the center (z=0 -> y=0.22), rises at front & rear ends (z=±0.82 -> y=0.41).
		return 0.22 + 0.28*z*z
	}
	curveSlope := func(z float64) float64 {
		return math.Atan(0.56 * z)
	}

	// Curved side rails & aluminum edge tracks.
	const railSegs = 18
	for _, sx := range []float64{-0.37, 0.37} {
		railPts := make([]mtrdVec3, railSegs+1)
		trackPts := make([]mtrdVec3, railSegs+1)
		for i := 0; i <= railSegs; i++ {
			t := float64(i) / float64(railSegs)
			z := -0.84 + t*1.68
			y := curveY(z)
			railPts[i] = mtrdRotatePitchAround(mtrdVec3{sx, y - 0.03, z}, pivot, incRad)
			trackPts[i] = mtrdRotatePitchAround(mtrdVec3{sx * 0.86, y + 0.01, z}, pivot, incRad)
		}
		mtrdAddTubePath(ms.frame, railPts, 0.046, 10)
		mtrdAddTubePath(ms.aluminum, trackPts, 0.018, 8)
		// Vertical gusset struts connecting base skid to curved side rail.
		for _, gz := range []float64{-0.68, 0.0, 0.68} {
			top := mtrdRotatePitchAround(mtrdVec3{sx, curveY(gz) - 0.04, gz}, pivot, incRad)
			mtrdAddCylinder(ms.frame, mtrdVec3{sx, 0.07, gz}, top, 0.032, 0.032, 8)
		}
	}

	// Segmented rubber slat-belt following the concave curve.
	slatCount := 26 + rng.Intn(4)
	for i := 0; i < slatCount; i++ {
		t := float64(i) / float64(slatCount-1)
		z := -0.78 + t*1.56
		y := curveY(z)
		pitch := curveSlope(z) + incRad
		ux, uy, uz := mtrdPitchBasis(pitch)
		pos := mtrdRotatePitchAround(mtrdVec3{0, y, z}, pivot, incRad)
		mtrdAddBoxOriented(ms.belt, pos, ux, uy, uz, 0.56, 0.026, 0.044)
	}
	// Front and rear curved belt rollers.
	for _, rz := range []float64{-0.82, 0.82} {
		ry := curveY(rz) - 0.04
		mtrdAddCylinder(ms.aluminum,
			mtrdRotatePitchAround(mtrdVec3{-0.32, ry, rz}, pivot, incRad),
			mtrdRotatePitchAround(mtrdVec3{0.32, ry, rz}, pivot, incRad),
			0.052, 0.052, 12)
	}

	// Sweeping curved sprint handrails + sprint push-bars.
	for _, sx := range []float64{-0.39, 0.39} {
		handPts := []mtrdVec3{
			{sx, 0.38, 0.78},
			{sx, 0.92, 0.82},
			{sx, 1.36, 0.66},
			{sx, 1.34, 0.34},
			{sx, 1.12, 0.02},
			{sx, 0.86, -0.26},
			{sx, 0.30, -0.34},
		}
		mtrdAddTubePath(ms.frame, handPts[:3], 0.028, 10)
		mtrdAddTubePath(ms.grip, handPts[2:6], 0.032, 10)
		mtrdAddTubePath(ms.frame, handPts[5:], 0.024, 10)
	}
	// Front upper sprint bridge crossbar.
	mtrdAddCylinder(ms.frame, mtrdVec3{-0.39, 1.32, 0.68}, mtrdVec3{0.39, 1.32, 0.68}, 0.026, 0.026, 10)
	mtrdAddBox(ms.accent, mtrdVec3{0, 0.38, 0.86}, 0.48, 0.022, 0.018)

	// Optional articulated performance LCD monitor.
	if opts.console {
		mtrdAddCylinder(ms.aluminum, mtrdVec3{0, 1.32, 0.68}, mtrdVec3{0, 1.44, 0.62}, 0.018, 0.018, 8)
		cux, cuy, cuz := mtrdPitchBasis(-0.42)
		cc := mtrdVec3{0, 1.50, 0.59}
		mtrdAddBoxOriented(ms.frame, cc, cux, cuy, cuz, 0.34, 0.22, 0.055)
		sc := mtrdAdd(cc, mtrdScale(cuz, -0.030))
		mtrdAddBoxOriented(ms.screen, sc, cux, cuy, cuz, 0.28, 0.16, 0.010)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cuy, -0.06), mtrdScale(cuz, -0.007))), cux, cuy, cuz, 0.22, 0.018, 0.006)
	}

	if opts.bottle {
		mtrdAddCylinder(ms.frame, mtrdVec3{0.39, 0.96, 0.72}, mtrdVec3{0.39, 1.06, 0.72}, 0.048, 0.048, 10)
		mtrdAddWaterBottle(ms, mtrdVec3{0.39, 1.00, 0.72})
		mtrdAddDrapedTowel(ms, mtrdVec3{-0.39, 1.24, 0.18}, 0.16, 0.22)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: Compact folding home treadmill
// ---------------------------------------------------------------------------

func mtrdBuildFolding(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	pivot := mtrdVec3{0, 0.10, -0.74}

	// Compact low-profile base stabilizers.
	for _, sx := range []float64{-0.33, 0.33} {
		mtrdAddBox(ms.frame, mtrdVec3{sx, 0.035, 0.04}, 0.05, 0.045, 1.54)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, -0.68}, mtrdVec3{sx, 0.018, -0.68}, 0.034, 0.034, 8)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, 0.74}, mtrdVec3{sx, 0.018, 0.74}, 0.034, 0.034, 8)
	}
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.035, 0.72}, 0.68, 0.045, 0.06)

	deckPos := func(local mtrdVec3) mtrdVec3 {
		return mtrdRotatePitchAround(local, pivot, incRad)
	}
	ux, uy, uz := mtrdPitchBasis(incRad)

	// Slim deck chassis + folding hinge knuckles + hydraulic soft-drop cylinder.
	mtrdAddBoxOriented(ms.frame, deckPos(mtrdVec3{0, 0.11, -0.02}), ux, uy, uz, 0.68, 0.075, 1.48)
	mtrdAddCylinder(ms.aluminum, mtrdVec3{-0.36, 0.10, 0.56}, mtrdVec3{0.36, 0.10, 0.56}, 0.024, 0.024, 10)
	// Soft-drop hydraulic cylinder angled under the folding deck.
	hydBot := mtrdVec3{0, 0.05, 0.44}
	hydTop := deckPos(mtrdVec3{0, 0.09, -0.18})
	hydMid := mtrdLerp(hydBot, hydTop, 0.52)
	mtrdAddCylinder(ms.frame, hydBot, hydMid, 0.024, 0.024, 10)
	mtrdAddCylinder(ms.aluminum, hydMid, hydTop, 0.013, 0.013, 10)

	// Narrow running belt & brushed aluminum side rails.
	mtrdAddBoxOriented(ms.belt, deckPos(mtrdVec3{0, 0.152, -0.08}), ux, uy, uz, 0.46, 0.018, 1.28)
	ribCount := 10 + rng.Intn(3)
	for i := 0; i < ribCount; i++ {
		z := -0.68 + float64(i)/float64(ribCount-1)*1.20
		mtrdAddBoxOriented(ms.belt, deckPos(mtrdVec3{0, 0.163, z}), ux, uy, uz, 0.44, 0.005, 0.015)
	}
	for _, sx := range []float64{-0.29, 0.29} {
		mtrdAddBoxOriented(ms.aluminum, deckPos(mtrdVec3{sx, 0.158, -0.08}), ux, uy, uz, 0.09, 0.018, 1.32)
	}

	// Low-profile front motor cover with glowing LED strip.
	mtrdAddBoxOriented(ms.frame, deckPos(mtrdVec3{0, 0.175, 0.66}), ux, uy, uz, 0.70, 0.11, 0.26)
	mtrdAddBoxOriented(ms.accent, deckPos(mtrdVec3{0, 0.185, 0.794}), ux, uy, uz, 0.48, 0.016, 0.010)

	// Twin folding uprights with rotary pivot lock knobs.
	for _, sx := range []float64{-0.33, 0.33} {
		mtrdAddCylinder(ms.aluminum, mtrdVec3{sx - 0.03, 0.12, 0.70}, mtrdVec3{sx + 0.03, 0.12, 0.70}, 0.036, 0.036, 10)
		mtrdAddTubePath(ms.frame, []mtrdVec3{
			{sx, 0.12, 0.70},
			{sx, 0.68, 0.66},
			{sx, 1.12, 0.56},
		}, 0.028, 10)
		// Short folding side grab bars.
		mtrdAddTubePath(ms.grip, []mtrdVec3{
			{sx, 1.06, 0.57},
			{sx, 0.96, 0.26},
		}, 0.022, 8)
	}

	// Minimalist LED console bar spanning the top of uprights.
	if opts.console {
		cux, cuy, cuz := mtrdPitchBasis(-0.55)
		cc := mtrdVec3{0, 1.14, 0.55}
		mtrdAddBoxOriented(ms.frame, cc, cux, cuy, cuz, 0.72, 0.14, 0.055)
		sc := mtrdAdd(cc, mtrdScale(cuz, -0.030))
		mtrdAddBoxOriented(ms.screen, sc, cux, cuy, cuz, 0.58, 0.095, 0.010)
		// Minimalist segmented LED readout bars.
		for _, lx := range []float64{-0.18, 0.0, 0.18} {
			mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cux, lx), mtrdScale(cuz, -0.007))), cux, cuy, cuz, 0.11, 0.026, 0.006)
		}
		// Phone/tablet dock lip.
		mtrdAddBoxOriented(ms.aluminum, mtrdAdd(cc, mtrdAdd(mtrdScale(cuy, -0.075), mtrdScale(cuz, -0.04))), cux, cuy, cuz, 0.28, 0.014, 0.036)
	} else {
		// Plain crossbar when console is disabled.
		mtrdAddCylinder(ms.frame, mtrdVec3{-0.33, 1.12, 0.56}, mtrdVec3{0.33, 1.12, 0.56}, 0.024, 0.024, 10)
	}

	if opts.bottle {
		mtrdAddCylinder(ms.frame, mtrdVec3{0.33, 0.88, 0.62}, mtrdVec3{0.33, 0.97, 0.62}, 0.044, 0.044, 10)
		mtrdAddWaterBottle(ms, mtrdVec3{0.33, 0.92, 0.62})
		mtrdAddDrapedTowel(ms, mtrdVec3{-0.33, 1.00, 0.38}, 0.14, 0.20)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Sci-fi omnidirectional VR treadmill
// ---------------------------------------------------------------------------

func mtrdBuildVR(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	pivot := mtrdVec3{0, 0.12, 0}

	// Grounded octagonal/circular base pedestal with 6 stabilizer pods.
	mtrdAddCylinder(ms.frame, mtrdVec3{0, 0.02, 0}, mtrdVec3{0, 0.15, 0}, 0.76, 0.72, 24)
	// Glowing emissive base rim ring.
	mtrdAddTorusRing(ms.accent, mtrdVec3{0, 0.135, 0}, 0.735, 0.016, 28, 8)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		px, pz := math.Cos(ang)*0.74, math.Sin(ang)*0.74
		mtrdAddCylinder(ms.grip, mtrdVec3{px, 0.0, pz}, mtrdVec3{px, 0.032, pz}, 0.062, 0.052, 10)
		mtrdAddBox(ms.aluminum, mtrdVec3{px * 0.94, 0.09, pz * 0.94}, 0.08, 0.05, 0.08)
	}

	// Concave low-friction sliding dish (optionally gimbal-tilted by incline).
	mtrdAddConcaveDish(ms.belt, pivot, 0.64, 0.055, 0.11, 24, 6, incRad)
	// Concentric brushed aluminum sensor/low-friction track rings inside dish.
	for _, r := range []float64{0.24, 0.46} {
		yDish := 0.14 + 0.11*(r/0.64)*(r/0.64)
		ringCenter := mtrdRotatePitchAround(mtrdVec3{0, yDish, 0}, pivot, incRad)
		mtrdAddTorusRing(ms.aluminum, ringCenter, r, 0.008, 24, 6)
	}

	// Rear curved C-arm support gantry + waist harness support ring.
	gantryPts := []mtrdVec3{
		{0, 0.12, -0.70},
		{0, 0.44, -0.82},
		{0, 0.86, -0.78},
		{0, 1.06, -0.58},
		{0, 1.06, -0.34},
	}
	mtrdAddTubePath(ms.frame, gantryPts, 0.046, 12)
	// Side hydraulic stabilizing struts from base to waist ring.
	for _, sx := range []float64{-0.46, 0.46} {
		mtrdAddCylinder(ms.aluminum, mtrdVec3{sx * 1.42, 0.13, -0.22}, mtrdVec3{sx * 0.88, 1.04, -0.06}, 0.020, 0.020, 10)
		mtrdAddCylinder(ms.frame, mtrdVec3{sx * 1.42, 0.13, -0.22}, mtrdVec3{sx * 1.24, 0.46, -0.16}, 0.032, 0.032, 10)
	}

	// Circular waist harness support ring (outer metal ring + inner padded grip + emissive accents).
	ringY := 1.06 + (rng.Float64()-0.5)*0.02
	mtrdAddTorusRing(ms.frame, mtrdVec3{0, ringY, 0}, 0.42, 0.026, 28, 10)
	mtrdAddTorusRing(ms.grip, mtrdVec3{0, ringY, 0}, 0.39, 0.020, 28, 8)
	mtrdAddTorusRing(ms.accent, mtrdVec3{0, ringY + 0.022, 0}, 0.435, 0.007, 28, 6)

	// Overhead HMD cable management boom arching up from rear gantry.
	boomPts := []mtrdVec3{
		{0, 0.88, -0.78},
		{0, 1.48, -0.74},
		{0, 1.92, -0.44},
		{0, 2.02, -0.04},
	}
	mtrdAddTubePath(ms.aluminum, boomPts, 0.016, 8)
	mtrdAddCylinder(ms.accent, mtrdVec3{0, 1.96, -0.04}, mtrdVec3{0, 2.02, -0.04}, 0.026, 0.026, 10)

	// Optional sci-fi curved telemetry kiosk panel on front-right strut.
	if opts.console {
		mtrdAddTubePath(ms.frame, []mtrdVec3{
			{0.52, 0.12, 0.52},
			{0.58, 0.82, 0.56},
			{0.52, 1.24, 0.52},
		}, 0.026, 10)
		cux, cuy, cuz := mtrdYawPitchBasis(-0.78, -0.35)
		cc := mtrdVec3{0.48, 1.28, 0.48}
		mtrdAddBoxOriented(ms.frame, cc, cux, cuy, cuz, 0.42, 0.28, 0.045)
		sc := mtrdAdd(cc, mtrdScale(cuz, -0.026))
		mtrdAddBoxOriented(ms.screen, sc, cux, cuy, cuz, 0.36, 0.22, 0.009)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cuy, 0.095), mtrdScale(cuz, -0.006))), cux, cuy, cuz, 0.32, 0.016, 0.005)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cuy, -0.095), mtrdScale(cuz, -0.006))), cux, cuy, cuz, 0.32, 0.016, 0.005)
	}

	if opts.bottle {
		mtrdAddCylinder(ms.frame, mtrdVec3{-0.52, 0.88, -0.10}, mtrdVec3{-0.52, 0.98, -0.10}, 0.046, 0.046, 10)
		mtrdAddWaterBottle(ms, mtrdVec3{-0.52, 0.92, -0.10})
		mtrdAddDrapedTowel(ms, mtrdVec3{-0.36, ringY + 0.01, -0.22}, 0.15, 0.22)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: Air-resistance indoor rowing machine
// ---------------------------------------------------------------------------

func mtrdBuildRower(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	pivot := mtrdVec3{0, 0.34, -1.04}

	// Front and rear stabilizer legs with rubber feet.
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.045, 0.84}, 0.60, 0.055, 0.065)
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.045, -1.04}, 0.48, 0.055, 0.065)
	for _, sx := range []float64{-0.27, 0.27} {
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, 0.84}, mtrdVec3{sx, 0.022, 0.84}, 0.036, 0.036, 8)
		mtrdAddCylinder(ms.belt, mtrdVec3{sx - 0.018, 0.045, 0.92}, mtrdVec3{sx + 0.018, 0.045, 0.92}, 0.042, 0.042, 10)
		mtrdAddCylinder(ms.frame, mtrdVec3{sx * 0.85, 0.06, 0.84}, mtrdVec3{sx * 0.25, 0.44, 0.72}, 0.026, 0.024, 8)
	}
	for _, sx := range []float64{-0.21, 0.21} {
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, -1.04}, mtrdVec3{sx, 0.022, -1.04}, 0.034, 0.034, 8)
		mtrdAddCylinder(ms.frame, mtrdVec3{sx * 0.82, 0.06, -1.04}, mtrdVec3{0, 0.35, -1.00}, 0.024, 0.022, 8)
	}

	// Long brushed aluminum monorail (tilted slightly by incline).
	railPos := func(local mtrdVec3) mtrdVec3 {
		return mtrdRotatePitchAround(local, pivot, incRad)
	}
	ux, uy, uz := mtrdPitchBasis(incRad)
	mtrdAddBoxOriented(ms.aluminum, railPos(mtrdVec3{0, 0.36, -0.18}), ux, uy, uz, 0.085, 0.075, 1.66)
	mtrdAddBoxOriented(ms.frame, railPos(mtrdVec3{0, 0.32, -0.18}), ux, uy, uz, 0.065, 0.028, 1.62)

	// Contoured sliding seat + under-rail roller carriage.
	seatZ := -0.32 + (rng.Float64()-0.5)*0.22
	mtrdAddBoxOriented(ms.frame, railPos(mtrdVec3{0, 0.38, seatZ}), ux, uy, uz, 0.13, 0.065, 0.18)
	mtrdAddBoxOriented(ms.grip, railPos(mtrdVec3{0, 0.44, seatZ}), ux, uy, uz, 0.32, 0.055, 0.24)
	for _, sx := range []float64{-0.09, 0.09} {
		mtrdAddBoxOriented(ms.grip, railPos(mtrdVec3{sx, 0.465, seatZ - 0.03}), ux, uy, uz, 0.12, 0.022, 0.18)
	}

	// Twin angled adjustable footplates with heel cups & straps.
	fux, fuy, fuz := mtrdPitchBasis(0.75 + incRad)
	for _, sx := range []float64{-0.14, 0.14} {
		fp := railPos(mtrdVec3{sx, 0.41, 0.56})
		mtrdAddBoxOriented(ms.belt, fp, fux, fuy, fuz, 0.12, 0.022, 0.30)
		mtrdAddBoxOriented(ms.frame, mtrdAdd(fp, mtrdScale(fuy, -0.018)), fux, fuy, fuz, 0.11, 0.018, 0.28)
		mtrdAddBoxOriented(ms.grip, mtrdAdd(fp, mtrdScale(fuy, 0.022)), fux, fuy, fuz, 0.125, 0.016, 0.045)
	}

	// Front air-resistance flywheel housing (perforated drum + damper ring + hub).
	fwCenter := railPos(mtrdVec3{0, 0.49, 0.94})
	mtrdAddCylinder(ms.frame, mtrdAdd(fwCenter, mtrdVec3{-0.075, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.075, 0, 0}), 0.26, 0.26, 20)
	mtrdAddCylinder(ms.aluminum, mtrdAdd(fwCenter, mtrdVec3{-0.082, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.082, 0, 0}), 0.17, 0.17, 16)
	mtrdAddCylinder(ms.accent, mtrdAdd(fwCenter, mtrdVec3{-0.090, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.090, 0, 0}), 0.062, 0.062, 12)
	// Neck frame joining monorail to flywheel housing.
	mtrdAddBoxOriented(ms.frame, railPos(mtrdVec3{0, 0.43, 0.72}), ux, uy, uz, 0.12, 0.11, 0.32)

	// Chain and ergonomic T-bar rowing handle resting in handle hook.
	handlePos := railPos(mtrdVec3{0, 0.56, 0.52})
	mtrdAddCylinder(ms.aluminum, railPos(mtrdVec3{0, 0.53, 0.80}), handlePos, 0.008, 0.008, 8)
	mtrdAddCylinder(ms.grip, mtrdAdd(handlePos, mtrdVec3{-0.22, 0, 0}), mtrdAdd(handlePos, mtrdVec3{0.22, 0, 0}), 0.018, 0.018, 10)
	mtrdAddCylinder(ms.aluminum, mtrdAdd(handlePos, mtrdVec3{-0.03, 0, 0}), mtrdAdd(handlePos, mtrdVec3{0.03, 0, 0}), 0.022, 0.022, 10)

	// Optional performance monitor on articulated arm.
	if opts.console {
		armBase := railPos(mtrdVec3{0, 0.56, 0.82})
		armTop := railPos(mtrdVec3{0, 0.88, 0.66})
		mtrdAddCylinder(ms.frame, armBase, armTop, 0.018, 0.016, 8)
		cux, cuy, cuz := mtrdPitchBasis(-0.38)
		cc := mtrdAdd(armTop, mtrdVec3{0, 0.06, -0.02})
		mtrdAddBoxOriented(ms.frame, cc, cux, cuy, cuz, 0.22, 0.17, 0.042)
		sc := mtrdAdd(cc, mtrdScale(cuz, -0.023))
		mtrdAddBoxOriented(ms.screen, sc, cux, cuy, cuz, 0.17, 0.12, 0.008)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cuy, -0.048), mtrdScale(cuz, -0.006))), cux, cuy, cuz, 0.14, 0.014, 0.005)
	}

	if opts.bottle {
		mtrdAddCylinder(ms.frame, mtrdVec3{0.24, 0.18, 0.82}, mtrdVec3{0.24, 0.28, 0.82}, 0.046, 0.046, 10)
		mtrdAddWaterBottle(ms, mtrdVec3{0.24, 0.22, 0.82})
		mtrdAddDrapedTowel(ms, railPos(mtrdVec3{0, 0.39, -0.94}), 0.16, 0.20)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: Rear-drive cross-trainer elliptical
// ---------------------------------------------------------------------------

func mtrdBuildElliptical(ms *mtrdMaterialSet, opts mtrdOptions, rng *rand.Rand) {
	incRad := opts.incline * math.Pi / 180.0
	crankPhase := rng.Float64() * math.Pi * 0.5

	// Heavy steel base frame with front & rear stabilizer bars and leveling feet.
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.06, 0.0}, 0.16, 0.075, 1.72)
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.055, 0.82}, 0.68, 0.065, 0.08)
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.055, -0.82}, 0.72, 0.065, 0.08)
	for _, sx := range []float64{-0.31, 0.31} {
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, 0.82}, mtrdVec3{sx, 0.025, 0.82}, 0.042, 0.042, 10)
		mtrdAddCylinder(ms.grip, mtrdVec3{sx, 0.0, -0.82}, mtrdVec3{sx, 0.025, -0.82}, 0.042, 0.042, 10)
	}

	// Rear flywheel shroud & aluminum crank disc.
	fwCenter := mtrdVec3{0, 0.42, -0.62}
	mtrdAddCylinder(ms.frame, mtrdAdd(fwCenter, mtrdVec3{-0.12, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.12, 0, 0}), 0.32, 0.32, 20)
	mtrdAddCylinder(ms.aluminum, mtrdAdd(fwCenter, mtrdVec3{-0.135, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.135, 0, 0}), 0.21, 0.21, 16)
	mtrdAddCylinder(ms.accent, mtrdAdd(fwCenter, mtrdVec3{-0.145, 0, 0}), mtrdAdd(fwCenter, mtrdVec3{0.145, 0, 0}), 0.075, 0.075, 12)
	// Rear shroud support neck.
	mtrdAddBox(ms.frame, mtrdVec3{0, 0.24, -0.62}, 0.18, 0.32, 0.24)

	// Inclined guide rails & twin articulated pedal arms with oversized rubber foot pedals.
	pux, puy, puz := mtrdPitchBasis(incRad)
	for i, sx := range []float64{-0.22, 0.22} {
		ph := crankPhase + float64(i)*math.Pi
		rearPin := mtrdVec3{sx, fwCenter.y + math.Sin(ph)*0.16, fwCenter.z + math.Cos(ph)*0.16}
		frontJoint := mtrdVec3{sx, 0.32 + math.Sin(incRad)*0.45, 0.56}
		mtrdAddCylinder(ms.aluminum, rearPin, frontJoint, 0.020, 0.020, 8)

		pedalPos := mtrdLerp(rearPin, frontJoint, 0.52)
		mtrdAddBoxOriented(ms.frame, pedalPos, pux, puy, puz, 0.16, 0.026, 0.40)
		mtrdAddBoxOriented(ms.belt, mtrdAdd(pedalPos, mtrdScale(puy, 0.020)), pux, puy, puz, 0.145, 0.018, 0.37)
		// Raised front toe lip.
		mtrdAddBoxOriented(ms.frame, mtrdAdd(pedalPos, mtrdAdd(mtrdScale(puy, 0.036), mtrdScale(puz, 0.185))), pux, puy, puz, 0.15, 0.045, 0.025)
	}

	// Tall front mast rising from front base.
	mtrdAddTubePath(ms.frame, []mtrdVec3{
		{0, 0.08, 0.74},
		{0, 0.78, 0.68},
		{0, 1.38, 0.58},
	}, 0.056, 12)
	mtrdAddBox(ms.accent, mtrdVec3{0, 0.76, 0.742}, 0.04, 0.52, 0.014)

	// Dual pivoting moving arm handles linked to pedal arms.
	pivotH := mtrdVec3{0, 1.06, 0.63}
	mtrdAddCylinder(ms.aluminum, mtrdVec3{-0.30, pivotH.y, pivotH.z}, mtrdVec3{0.30, pivotH.y, pivotH.z}, 0.028, 0.028, 10)
	for i, sx := range []float64{-0.28, 0.28} {
		swing := 0.09
		if i == 1 {
			swing = -0.09
		}
		armPts := []mtrdVec3{
			{sx * 0.80, 0.34, 0.56},
			{sx, pivotH.y, pivotH.z},
			{sx * 1.12, 1.34, 0.44 + swing},
			{sx * 1.14, 1.62, 0.36 + swing},
		}
		mtrdAddTubePath(ms.frame, armPts[:3], 0.022, 10)
		mtrdAddTubePath(ms.grip, armPts[2:], 0.028, 10)
	}

	// Stationary center pulse handlebars.
	for _, sx := range []float64{-0.15, 0.15} {
		mtrdAddTubePath(ms.grip, []mtrdVec3{
			{0, 1.18, 0.60},
			{sx, 1.18, 0.44},
			{sx, 1.14, 0.30},
		}, 0.018, 8)
		mtrdAddCylinder(ms.aluminum, mtrdVec3{sx, 1.16, 0.38}, mtrdVec3{sx, 1.15, 0.32}, 0.021, 0.021, 8)
	}

	// Optional fitness console on top of front mast.
	if opts.console {
		cux, cuy, cuz := mtrdPitchBasis(-0.46)
		cc := mtrdVec3{0, 1.44, 0.55}
		mtrdAddBoxOriented(ms.frame, cc, cux, cuy, cuz, 0.48, 0.30, 0.075)
		sc := mtrdAdd(cc, mtrdScale(cuz, -0.040))
		mtrdAddBoxOriented(ms.screen, sc, cux, cuy, cuz, 0.38, 0.21, 0.010)
		mtrdAddBoxOriented(ms.accent, mtrdAdd(sc, mtrdAdd(mtrdScale(cuy, 0.07), mtrdScale(cuz, -0.007))), cux, cuy, cuz, 0.32, 0.022, 0.006)
		// Mast cup holder tray.
		mtrdAddCylinder(ms.frame, mtrdVec3{0.12, 1.18, 0.54}, mtrdVec3{0.12, 1.27, 0.54}, 0.048, 0.052, 10)
	}

	if opts.bottle {
		mtrdAddWaterBottle(ms, mtrdVec3{0.12, 1.22, 0.54})
		mtrdAddDrapedTowel(ms, mtrdVec3{-0.15, 1.16, 0.36}, 0.14, 0.22)
	}
}

// ---------------------------------------------------------------------------
// Shared prop accents: water bottle and draped gym towel
// ---------------------------------------------------------------------------

func mtrdAddWaterBottle(ms *mtrdMaterialSet, baseCenter mtrdVec3) {
	// Translucent/colored sport bottle body + brushed aluminum cap + spout.
	p0 := baseCenter
	p1 := mtrdAdd(p0, mtrdVec3{0, 0.17, 0})
	p2 := mtrdAdd(p0, mtrdVec3{0, 0.20, 0})
	p3 := mtrdAdd(p0, mtrdVec3{0, 0.23, 0})
	mtrdAddCylinder(ms.accent, p0, p1, 0.036, 0.036, 12)
	mtrdAddCylinder(ms.aluminum, p1, p2, 0.036, 0.024, 12)
	mtrdAddCylinder(ms.grip, p2, p3, 0.016, 0.014, 10)
}

func mtrdAddDrapedTowel(ms *mtrdMaterialSet, topCenter mtrdVec3, width, drop float64) {
	// Folded gym towel draped over a rail (top arch + two hanging flaps).
	mtrdAddBox(ms.grip, mtrdAdd(topCenter, mtrdVec3{0, 0.034, 0}), 0.072, 0.018, width)
	mtrdAddBox(ms.grip, mtrdAdd(topCenter, mtrdVec3{-0.034, -drop*0.45 + 0.02, 0}), 0.018, drop, width)
	mtrdAddBox(ms.grip, mtrdAdd(topCenter, mtrdVec3{0.034, -drop*0.40 + 0.02, 0}), 0.018, drop*0.88, width)
}

// ---------------------------------------------------------------------------
// Geometry & vector primitives (all prefixed with mtrd)
// ---------------------------------------------------------------------------

type mtrdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrdVec3 struct {
	x, y, z float64
}

func mtrdAdd(a, b mtrdVec3) mtrdVec3           { return mtrdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtrdSub(a, b mtrdVec3) mtrdVec3           { return mtrdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtrdScale(a mtrdVec3, s float64) mtrdVec3 { return mtrdVec3{a.x * s, a.y * s, a.z * s} }
func mtrdLen(a mtrdVec3) float64               { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mtrdLerp(a, b mtrdVec3, t float64) mtrdVec3 {
	return mtrdVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mtrdCross(a, b mtrdVec3) mtrdVec3 {
	return mtrdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrdUnit(a mtrdVec3) mtrdVec3 {
	nx, ny, nz := mtrdNormalize3(a.x, a.y, a.z)
	return mtrdVec3{nx, ny, nz}
}

func mtrdOrthoBasis(axis mtrdVec3) (mtrdVec3, mtrdVec3, mtrdVec3) {
	w := mtrdUnit(axis)
	ref := mtrdVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mtrdVec3{1, 0, 0}
	}
	u := mtrdUnit(mtrdCross(ref, w))
	v := mtrdUnit(mtrdCross(w, u))
	return u, v, w
}

// mtrdPitchBasis returns a right-handed basis pitched upward by rad around +X
// so positive Z rises in +Y when rad > 0.
func mtrdPitchBasis(rad float64) (mtrdVec3, mtrdVec3, mtrdVec3) {
	c := math.Cos(rad)
	s := math.Sin(rad)
	ux := mtrdVec3{1, 0, 0}
	uy := mtrdVec3{0, c, -s}
	uz := mtrdVec3{0, s, c}
	return ux, uy, uz
}

func mtrdYawPitchBasis(yaw, pitch float64) (mtrdVec3, mtrdVec3, mtrdVec3) {
	ux0, uy0, uz0 := mtrdPitchBasis(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	rotY := func(v mtrdVec3) mtrdVec3 {
		return mtrdVec3{
			x: v.x*cy + v.z*sy,
			y: v.y,
			z: -v.x*sy + v.z*cy,
		}
	}
	return rotY(ux0), rotY(uy0), rotY(uz0)
}

func mtrdRotatePitchAround(p, pivot mtrdVec3, rad float64) mtrdVec3 {
	if math.Abs(rad) < 1e-12 {
		return p
	}
	d := mtrdSub(p, pivot)
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mtrdVec3{
		x: pivot.x + d.x,
		y: pivot.y + d.y*c + d.z*s,
		z: pivot.z - d.y*s + d.z*c,
	}
}

func mtrdTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mtrdNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mtrdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func (m *mtrdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtrdSubmesh) addFlatQuad(p0, p1, p2, p3 mtrdVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mtrdTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	ia := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	id := m.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func mtrdAddBox(m *mtrdSubmesh, center mtrdVec3, sx, sy, sz float64) {
	mtrdAddBoxOriented(m, center, mtrdVec3{1, 0, 0}, mtrdVec3{0, 1, 0}, mtrdVec3{0, 0, 1}, sx, sy, sz)
}

func mtrdAddBoxOriented(m *mtrdSubmesh, center, ux, uy, uz mtrdVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ex := mtrdScale(ux, 0.5*sx)
	ey := mtrdScale(uy, 0.5*sy)
	ez := mtrdScale(uz, 0.5*sz)

	c000 := mtrdSub(mtrdSub(mtrdSub(center, ex), ey), ez)
	c100 := mtrdSub(mtrdSub(mtrdAdd(center, ex), ey), ez)
	c110 := mtrdSub(mtrdAdd(mtrdAdd(center, ex), ey), ez)
	c010 := mtrdSub(mtrdAdd(mtrdSub(center, ex), ey), ez)
	c001 := mtrdAdd(mtrdSub(mtrdSub(center, ex), ey), ez)
	c101 := mtrdAdd(mtrdSub(mtrdAdd(center, ex), ey), ez)
	c111 := mtrdAdd(mtrdAdd(mtrdAdd(center, ex), ey), ez)
	c011 := mtrdAdd(mtrdAdd(mtrdSub(center, ex), ey), ez)

	// +Z front
	m.addFlatQuad(c001, c101, c111, c011, 0, 0, sx, sy)
	// -Z back
	m.addFlatQuad(c100, c000, c010, c110, 0, 0, sx, sy)
	// +X right
	m.addFlatQuad(c101, c100, c110, c111, 0, 0, sz, sy)
	// -X left
	m.addFlatQuad(c000, c001, c011, c010, 0, 0, sz, sy)
	// +Y top
	m.addFlatQuad(c011, c111, c110, c010, 0, 0, sx, sz)
	// -Y bottom
	m.addFlatQuad(c000, c100, c101, c001, 0, 0, sx, sz)
}

func mtrdAddCylinder(m *mtrdSubmesh, a, b mtrdVec3, rA, rB float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mtrdSub(b, a)
	length := mtrdLen(axis)
	if length < 1e-6 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	u, v, w := mtrdOrthoBasis(axis)

	ringA := make([]mtrdVec3, segs)
	ringB := make([]mtrdVec3, segs)
	radDir := make([]mtrdVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mtrdAdd(mtrdScale(u, ca), mtrdScale(v, sa))
		radDir[i] = dir
		ringA[i] = mtrdAdd(a, mtrdScale(dir, rA))
		ringB[i] = mtrdAdd(b, mtrdScale(dir, rB))
	}

	// Side wall.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ia := m.addVertex(ringA[i].x, ringA[i].y, ringA[i].z, radDir[i].x, radDir[i].y, radDir[i].z, u0, 0)
		ib := m.addVertex(ringA[j].x, ringA[j].y, ringA[j].z, radDir[j].x, radDir[j].y, radDir[j].z, u1, 0)
		ic := m.addVertex(ringB[j].x, ringB[j].y, ringB[j].z, radDir[j].x, radDir[j].y, radDir[j].z, u1, length)
		id := m.addVertex(ringB[i].x, ringB[i].y, ringB[i].z, radDir[i].x, radDir[i].y, radDir[i].z, u0, length)
		m.addTri(ia, ib, ic)
		m.addTri(ia, ic, id)
	}

	// Bottom cap (-w).
	if rA > 1e-6 {
		nw := mtrdScale(w, -1)
		cIdx := m.addVertex(a.x, a.y, a.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ringA[i].x, ringA[i].y, ringA[i].z, nw.x, nw.y, nw.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}

	// Top cap (+w).
	if rB > 1e-6 {
		cIdx := m.addVertex(b.x, b.y, b.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ringB[i].x, ringB[i].y, ringB[i].z, w.x, w.y, w.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

func mtrdAddTubePath(m *mtrdSubmesh, pts []mtrdVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mtrdAddCylinder(m, pts[i], pts[i+1], radius, radius, segs)
		if i > 0 {
			mtrdAddJointSphere(m, pts[i], radius*1.04, 8, 6)
		}
	}
}

func mtrdAddJointSphere(m *mtrdSubmesh, center mtrdVec3, r float64, lonSegs, latSegs int) {
	if r <= 1e-6 || lonSegs < 4 || latSegs < 3 {
		return
	}
	ringVerts := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		ringVerts[lat] = make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			ringVerts[lat][lon] = m.addVertex(
				center.x+nx*r, center.y+ny*r, center.z+nz*r,
				nx, ny, nz, u, v,
			)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := ringVerts[lat][lon]
			b := ringVerts[lat+1][lon]
			c := ringVerts[lat+1][lon+1]
			d := ringVerts[lat][lon+1]
			if lat > 0 {
				m.addTri(a, d, b)
			}
			if lat < latSegs-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// mtrdAddTorusRing builds a horizontal torus ring in the XZ plane around center.
func mtrdAddTorusRing(m *mtrdSubmesh, center mtrdVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := center.x + r*ct
			py := center.y + minorR*sp
			pz := center.z + r*st
			nx := cp * ct
			ny := sp
			nz := cp * st
			grid[i][j] = m.addVertex(px, py, pz, nx, ny, nz, u*4.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// mtrdAddConcaveDish builds a closed thick parabolic concave sliding dish for the VR treadmill.
func mtrdAddConcaveDish(m *mtrdSubmesh, pivot mtrdVec3, outerR, thickness, depth float64, radialSegs, rings int, pitchRad float64) {
	if radialSegs < 8 || rings < 2 {
		return
	}
	topRings := make([][]mtrdVec3, rings+1)
	botRings := make([][]mtrdVec3, rings+1)
	for r := 0; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		rad := frac * outerR
		yTop := 0.14 + depth*frac*frac
		yBot := yTop - thickness
		topRings[r] = make([]mtrdVec3, radialSegs)
		botRings[r] = make([]mtrdVec3, radialSegs)
		for s := 0; s < radialSegs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(radialSegs)
			px, pz := rad*math.Cos(ang), rad*math.Sin(ang)
			topRings[r][s] = mtrdRotatePitchAround(mtrdVec3{px, yTop, pz}, pivot, pitchRad)
			botRings[r][s] = mtrdRotatePitchAround(mtrdVec3{px, yBot, pz}, pivot, pitchRad)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < radialSegs; s++ {
			sn := (s + 1) % radialSegs
			u0, u1 := float64(s)/float64(radialSegs), float64(s+1)/float64(radialSegs)
			v0, v1 := float64(r)/float64(rings), float64(r+1)/float64(rings)
			if r == 0 {
				// Center fan triangle on top (+Y) and bottom (-Y).
				p0, p1, p2 := topRings[0][0], topRings[1][sn], topRings[1][s]
				nx, ny, nz := mtrdTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
				ia := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0.5, 0.5)
				ib := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v1)
				ic := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, u0, v1)
				m.addTri(ia, ib, ic)

				b0, b1, b2 := botRings[0][0], botRings[1][s], botRings[1][sn]
				bnx, bny, bnz := mtrdTriNormal(b0.x, b0.y, b0.z, b1.x, b1.y, b1.z, b2.x, b2.y, b2.z)
				bia := m.addVertex(b0.x, b0.y, b0.z, bnx, bny, bnz, 0.5, 0.5)
				bib := m.addVertex(b1.x, b1.y, b1.z, bnx, bny, bnz, u0, v1)
				bic := m.addVertex(b2.x, b2.y, b2.z, bnx, bny, bnz, u1, v1)
				m.addTri(bia, bib, bic)
			} else {
				m.addFlatQuad(topRings[r][s], topRings[r][sn], topRings[r+1][sn], topRings[r+1][s], u0, v0, u1, v1)
				m.addFlatQuad(botRings[r][sn], botRings[r][s], botRings[r+1][s], botRings[r+1][sn], u0, v0, u1, v1)
			}
		}
	}
	// Outer rim wall closing top and bottom.
	for s := 0; s < radialSegs; s++ {
		sn := (s + 1) % radialSegs
		u0, u1 := float64(s)/float64(radialSegs), float64(s+1)/float64(radialSegs)
		m.addFlatQuad(botRings[rings][sn], botRings[rings][s], topRings[rings][s], topRings[rings][sn], u1, 0, u0, 1)
	}
}
