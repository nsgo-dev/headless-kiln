package meshbar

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbrbDefaultPreset      = "olympic"
	mbrbDefaultScale       = 1.0
	mbrbDefaultPlates      = 3
	mbrbDefaultDumbbells   = 5
	mbrbDefaultKettlebells = 6
	mbrbDefaultBumper      = "competition"
	mbrbDefaultSeed        = int64(1)
)

var MeshbarbellCommand = &clikit.Command{
	Name:    "meshbarbell",
	Summary: "Generate procedural Olympic barbell, lifting platform, dumbbell rack, kettlebell rack, plate tree, and EZ-curl stand GLBs",
	Define:  mbrbDefine,
}

type mbrbOptions struct {
	Preset      string
	Scale       float64
	Plates      int
	Dumbbells   int
	Kettlebells int
	Chalk       bool
	Bumper      string
	Seed        int64
}

type mbrbReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Bumper      string     `json:"bumper"`
	Scale       float64    `json:"scale"`
	Plates      int        `json:"plates"`
	Dumbbells   int        `json:"dumbbells"`
	Kettlebells int        `json:"kettlebells"`
	Chalk       bool       `json:"chalk"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbrbResult struct {
	clikit.Result
	mbrbReport
}

func mbrbDefaultOptions() mbrbOptions {
	return mbrbOptions{
		Preset:      mbrbDefaultPreset,
		Scale:       mbrbDefaultScale,
		Plates:      mbrbDefaultPlates,
		Dumbbells:   mbrbDefaultDumbbells,
		Kettlebells: mbrbDefaultKettlebells,
		Chalk:       false,
		Bumper:      mbrbDefaultBumper,
		Seed:        mbrbDefaultSeed,
	}
}

func mbrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mbrbDefaultOptions()
	var (
		outPath     string
		preset      string
		scale       float64
		plates      int
		dumbbells   int
		kettlebells int
		chalk       bool
		bumper      string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "gym prop `style`: olympic, platform, dumbbellrack, kettlebell, platetree, or curlbar")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&plates, "plates", defaults.Plates, "number of bumper/iron `plates` per side (1..6)")
	fs.IntVar(&dumbbells, "dumbbells", defaults.Dumbbells, "number of graduated hex dumbbell `pairs` for dumbbellrack (1..12)")
	fs.IntVar(&kettlebells, "kettlebells", defaults.Kettlebells, "number of graduated cast-iron `kettlebells` for kettlebell style (1..16)")
	fs.BoolVar(&chalk, "chalk", defaults.Chalk, "include a freestanding chalk bowl stand")
	fs.StringVar(&bumper, "bumper", defaults.Bumper, "plate `style`: competition, black, iron, or chrome")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh barbell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh barbell needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "olympic", "platform", "dumbbellrack", "kettlebell", "platetree", "curlbar":
		default:
			return clikit.Usagef("-style must be olympic, platform, dumbbellrack, kettlebell, platetree, or curlbar, got %q", preset)
		}

		bumper = strings.ToLower(strings.TrimSpace(bumper))
		switch bumper {
		case "competition", "black", "iron", "chrome":
		default:
			return clikit.Usagef("-bumper must be competition, black, iron, or chrome, got %q", bumper)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if plates < 1 || plates > 6 {
			return clikit.Usagef("-plates must be in [1, 6], got %d", plates)
		}
		if dumbbells < 1 || dumbbells > 12 {
			return clikit.Usagef("-dumbbells must be in [1, 12], got %d", dumbbells)
		}
		if kettlebells < 1 || kettlebells > 16 {
			return clikit.Usagef("-kettlebells must be in [1, 16], got %d", kettlebells)
		}

		opts := mbrbOptions{
			Preset:      preset,
			Scale:       scale,
			Plates:      plates,
			Dumbbells:   dumbbells,
			Kettlebells: kettlebells,
			Chalk:       chalk,
			Bumper:      bumper,
			Seed:        seed,
		}

		rep, err := mbrbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbarbell"},
			mbrbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, bumper=%s, plates=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Bumper, rep.Plates, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mbrbMaterials struct {
	chrome *mbrbSubmesh
	knurl  *mbrbSubmesh
	red    *mbrbSubmesh
	blue   *mbrbSubmesh
	yellow *mbrbSubmesh
	green  *mbrbSubmesh
	iron   *mbrbSubmesh
	oak    *mbrbSubmesh
	rubber *mbrbSubmesh
	frame  *mbrbSubmesh
	pad    *mbrbSubmesh
	chalk  *mbrbSubmesh
}

func mbrbNewMaterials() *mbrbMaterials {
	return &mbrbMaterials{
		chrome: &mbrbSubmesh{},
		knurl:  &mbrbSubmesh{},
		red:    &mbrbSubmesh{},
		blue:   &mbrbSubmesh{},
		yellow: &mbrbSubmesh{},
		green:  &mbrbSubmesh{},
		iron:   &mbrbSubmesh{},
		oak:    &mbrbSubmesh{},
		rubber: &mbrbSubmesh{},
		frame:  &mbrbSubmesh{},
		pad:    &mbrbSubmesh{},
		chalk:  &mbrbSubmesh{},
	}
}

func (m *mbrbMaterials) plateSubmesh(bumper string, slot int) *mbrbSubmesh {
	switch bumper {
	case "black":
		return m.rubber
	case "iron":
		return m.iron
	case "chrome":
		return m.chrome
	default: // competition
		switch slot % 6 {
		case 0:
			return m.red
		case 1:
			return m.blue
		case 2:
			return m.yellow
		case 3:
			return m.green
		case 4:
			return m.rubber
		default:
			return m.iron
		}
	}
}

func (m *mbrbMaterials) plateHubSubmesh(bumper string) *mbrbSubmesh {
	switch bumper {
	case "iron":
		return m.iron
	default:
		return m.chrome
	}
}

func mbrbBuild(opts mbrbOptions) (*scenemodel.Built, mbrbReport, error) {
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, mbrbReport{}, errors.New("gen mesh barbell: scale must be finite and > 0")
	}

	rng := mbrbNewRNG(opts.Seed)
	mats := mbrbNewMaterials()

	includeChalk := opts.Chalk
	switch opts.Preset {
	case "olympic":
		mbrbBuildOlympic(mats, opts, rng)
		if includeChalk {
			mbrbAddChalkStand(mats, mbrbVec3{1.48, 0, -0.32}, rng)
		}
	case "platform":
		mbrbBuildPlatform(mats, opts, rng)
		// Platform preset always includes a chalk stand beside the drop zone.
		includeChalk = true
		mbrbAddChalkStand(mats, mbrbVec3{1.82, 0, -0.58}, rng)
	case "dumbbellrack":
		rackW := mbrbBuildDumbbellRack(mats, opts, rng)
		if includeChalk {
			mbrbAddChalkStand(mats, mbrbVec3{rackW*0.5 + 0.42, 0, -0.18}, rng)
		}
	case "kettlebell":
		rackW := mbrbBuildKettlebellRack(mats, opts, rng)
		if includeChalk {
			mbrbAddChalkStand(mats, mbrbVec3{rackW*0.5 + 0.42, 0, -0.18}, rng)
		}
	case "platetree":
		mbrbBuildPlateTree(mats, opts, rng)
		if includeChalk {
			mbrbAddChalkStand(mats, mbrbVec3{0.82, 0, -0.25}, rng)
		}
	case "curlbar":
		mbrbBuildCurlBar(mats, opts, rng)
		if includeChalk {
			mbrbAddChalkStand(mats, mbrbVec3{0.85, 0, -0.22}, rng)
		}
	default:
		return nil, mbrbReport{}, fmt.Errorf("gen mesh barbell: unknown style %q", opts.Preset)
	}

	type matEntry struct {
		sub *mbrbSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "barbell_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.knurl,
			mat: scenemodel.Material{
				Name:      "barbell_knurl",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.56, Z: 0.60, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.red,
			mat: scenemodel.Material{
				Name:      "barbell_red",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.14, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.blue,
			mat: scenemodel.Material{
				Name:      "barbell_blue",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.34, Z: 0.72, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.yellow,
			mat: scenemodel.Material{
				Name:      "barbell_yellow",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.10, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.green,
			mat: scenemodel.Material{
				Name:      "barbell_green",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.55, Z: 0.27, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:        "barbell_iron",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness:   0.54,
				Metallic:    0.78,
			},
		},
		{
			sub: mats.oak,
			mat: scenemodel.Material{
				Name:      "barbell_oak",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.48, Z: 0.29, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:        "barbell_rubber",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness:   0.78,
				Metallic:    0.02,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "barbell_frame",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.58,
			},
		},
		{
			sub: mats.pad,
			mat: scenemodel.Material{
				Name:      "barbell_pad",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.chalk,
			mat: scenemodel.Material{
				Name:      "barbell_chalk",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.92, W: 1.0},
				Roughness: 0.94,
				Metallic:  0.0,
			},
		},
	}

	// Apply uniform scale and ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, e := range entries {
		for i := range e.sub.positions {
			v := e.sub.positions[i]
			v.X = float32(float64(v.X) * opts.Scale)
			v.Y = float32(float64(v.Y) * opts.Scale)
			v.Z = float32(float64(v.Z) * opts.Scale)
			e.sub.positions[i] = v
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barbell_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mbrbReport{}, fmt.Errorf("gen mesh barbell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"barbell_" + opts.Preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "barbell_" + opts.Preset,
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

	rep := mbrbReport{
		Preset:      opts.Preset,
		Bumper:      opts.Bumper,
		Scale:       opts.Scale,
		Plates:      opts.Plates,
		Dumbbells:   opts.Dumbbells,
		Kettlebells: opts.Kettlebells,
		Chalk:       includeChalk,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbrbCleanVec3(bMin),
		BoundsMax:   mbrbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbrbWriteGLB(outPath string, opts mbrbOptions) (mbrbReport, error) {
	built, rep, err := mbrbBuild(opts)
	if err != nil {
		return mbrbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrbReport{}, fmt.Errorf("gen mesh barbell: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrbReport{}, fmt.Errorf("gen mesh barbell: mkdir: %w", err)
	}
	if err := mbrbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrbReport{}, fmt.Errorf("gen mesh barbell: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbrbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbarbell-*.tmp")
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

// --- Preset builders ---

type mbrbPlateSpec struct {
	radius    float64
	thickness float64
	hubR      float64
}

func mbrbOlympicPlateSpec(bumper string, slot int) mbrbPlateSpec {
	if bumper == "iron" {
		specs := []mbrbPlateSpec{
			{radius: 0.225, thickness: 0.036, hubR: 0.052},
			{radius: 0.205, thickness: 0.032, hubR: 0.050},
			{radius: 0.185, thickness: 0.028, hubR: 0.048},
			{radius: 0.160, thickness: 0.025, hubR: 0.045},
			{radius: 0.135, thickness: 0.021, hubR: 0.042},
			{radius: 0.112, thickness: 0.018, hubR: 0.040},
		}
		return specs[slot%len(specs)]
	}
	specs := []mbrbPlateSpec{
		{radius: 0.225, thickness: 0.056, hubR: 0.068}, // 25 kg
		{radius: 0.225, thickness: 0.048, hubR: 0.068}, // 20 kg
		{radius: 0.225, thickness: 0.040, hubR: 0.068}, // 15 kg
		{radius: 0.225, thickness: 0.032, hubR: 0.068}, // 10 kg
		{radius: 0.165, thickness: 0.024, hubR: 0.052}, // 5 kg
		{radius: 0.125, thickness: 0.019, hubR: 0.046}, // 2.5 kg
	}
	return specs[slot%len(specs)]
}

func mbrbBuildOlympic(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) {
	// Rubber lifting mat underneath the loaded barbell.
	matH := 0.024
	mbrbAddBox(mats.rubber, mbrbVec3{0, matH * 0.5, 0}, mbrbVec3{2.50, matH, 0.92})
	// Subtle perimeter bevel strips along front/back edges.
	mbrbAddBox(mats.frame, mbrbVec3{0, matH * 0.35, 0.468}, mbrbVec3{2.52, matH * 0.7, 0.018})
	mbrbAddBox(mats.frame, mbrbVec3{0, matH * 0.35, -0.468}, mbrbVec3{2.52, matH * 0.7, 0.018})
	mbrbAddBox(mats.frame, mbrbVec3{1.258, matH * 0.35, 0}, mbrbVec3{0.018, matH * 0.7, 0.954})
	mbrbAddBox(mats.frame, mbrbVec3{-1.258, matH * 0.35, 0}, mbrbVec3{0.018, matH * 0.7, 0.954})

	maxR := mbrbOlympicPlateSpec(opts.Bumper, 0).radius
	barY := matH + maxR
	mbrbAddOlympicBarbell(mats, mbrbVec3{0, barY, 0}, opts.Plates, opts.Bumper, rng)
}

func mbrbAddOlympicBarbell(mats *mbrbMaterials, center mbrbVec3, plates int, bumper string, rng *mbrbRNG) {
	const (
		shaftHalfLen = 0.655 // 1.31 m between collars
		shaftR       = 0.014 // 28 mm standard men's bar
		flangeW      = 0.030
		flangeR      = 0.038
		sleeveLen    = 0.415
		sleeveR      = 0.025 // 50 mm Olympic sleeve
		segs         = 20
	)

	y := center.y
	z := center.z
	cx := center.x

	// Segmented shaft with center knurl and twin outer grip knurls.
	type span struct {
		x0, x1 float64
		knurl  bool
	}
	spans := []span{
		{-shaftHalfLen, -0.58, false},
		{-0.58, -0.22, true},
		{-0.22, -0.06, false},
		{-0.06, 0.06, true},
		{0.06, 0.22, false},
		{0.22, 0.58, true},
		{0.58, shaftHalfLen, false},
	}
	for _, sp := range spans {
		target := mats.chrome
		r := shaftR
		if sp.knurl {
			target = mats.knurl
			r = shaftR + 0.0007
		}
		mbrbAddCylinder(target, mbrbVec3{cx + sp.x0, y, z}, mbrbVec3{cx + sp.x1, y, z}, r, r, segs, false, false)
	}

	// Symmetric sleeves, inner flange collars, bumper plates, and lock collars.
	for _, sign := range []float64{-1, 1} {
		flangeStart := cx + sign*shaftHalfLen
		flangeEnd := cx + sign*(shaftHalfLen+flangeW)
		mbrbAddCylinder(mats.chrome, mbrbVec3{flangeStart, y, z}, mbrbVec3{flangeEnd, y, z}, flangeR, flangeR, segs, true, true)
		// Brass/iron bushing groove accent ring.
		mbrbAddCylinder(mats.iron, mbrbVec3{flangeStart + sign*0.006, y, z}, mbrbVec3{flangeStart + sign*0.012, y, z}, flangeR+0.001, flangeR+0.001, segs, false, false)

		sleeveStart := flangeEnd
		sleeveEnd := flangeEnd + sign*sleeveLen
		mbrbAddCylinder(mats.chrome, mbrbVec3{sleeveStart, y, z}, mbrbVec3{sleeveEnd, y, z}, sleeveR, sleeveR, segs, false, true)
		// End cap snap-ring detail.
		mbrbAddCylinder(mats.iron, mbrbVec3{sleeveEnd - sign*0.006, y, z}, mbrbVec3{sleeveEnd + sign*0.002, y, z}, sleeveR*0.72, sleeveR*0.72, segs, false, true)

		// Load plates outward along sleeve.
		cursor := sleeveStart + sign*0.005
		for i := 0; i < plates; i++ {
			spec := mbrbOlympicPlateSpec(bumper, i)
			if math.Abs((cursor+sign*spec.thickness)-sleeveStart) > sleeveLen-0.042 {
				break
			}
			plateCenterX := cursor + sign*(spec.thickness*0.5)
			subPlate := mats.plateSubmesh(bumper, i)
			subHub := mats.plateHubSubmesh(bumper)
			angleOff := rng.rangeF(0, 2*math.Pi)
			mbrbAddBumperPlate(subPlate, subHub, mbrbVec3{plateCenterX, y, z}, mbrbVec3{1, 0, 0}, spec.radius, spec.thickness, spec.hubR, sleeveR+0.001, 24, angleOff)
			cursor += sign * (spec.thickness + 0.003)
		}

		// Competition quick-lock clamp collar outboard of plates.
		collarW := 0.036
		collarCenter := cursor + sign*(collarW*0.5+0.003)
		mbrbAddLockCollar(mats, mbrbVec3{collarCenter, y, z}, sign, sleeveR, collarW)
	}
}

func mbrbAddLockCollar(mats *mbrbMaterials, center mbrbVec3, sign, sleeveR, width float64) {
	p0 := mbrbVec3{center.x - width*0.5, center.y, center.z}
	p1 := mbrbVec3{center.x + width*0.5, center.y, center.z}
	mbrbAddCylinder(mats.frame, p0, p1, sleeveR+0.016, sleeveR+0.016, 16, true, true)
	// Chrome tightening latch lever protruding upward-forward.
	leverBase := mbrbVec3{center.x, center.y + sleeveR + 0.012, center.z + 0.014}
	leverTip := mbrbVec3{center.x + sign*0.008, center.y + sleeveR + 0.056, center.z + 0.028}
	mbrbAddCylinder(mats.chrome, leverBase, leverTip, 0.006, 0.005, 10, true, true)
}

func mbrbBuildPlatform(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) {
	const (
		platW   = 3.00
		platD   = 2.00
		platH   = 0.052
		frameT  = 0.036
		oakW    = 1.20
		wingW   = (platW - oakW - 2*frameT) * 0.5
		innerD  = platD - 2*frameT
		planks  = 6
		tileRow = 4
		tileCol = 2
	)

	// Matte-black steel angle-iron perimeter frame.
	mbrbAddBox(mats.frame, mbrbVec3{0, platH * 0.5, platD*0.5 - frameT*0.5}, mbrbVec3{platW, platH, frameT})
	mbrbAddBox(mats.frame, mbrbVec3{0, platH * 0.5, -platD*0.5 + frameT*0.5}, mbrbVec3{platW, platH, frameT})
	mbrbAddBox(mats.frame, mbrbVec3{-platW*0.5 + frameT*0.5, platH * 0.5, 0}, mbrbVec3{frameT, platH, innerD})
	mbrbAddBox(mats.frame, mbrbVec3{platW*0.5 - frameT*0.5, platH * 0.5, 0}, mbrbVec3{frameT, platH, innerD})

	// Corner gusset steel plates on top edge.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbrbAddBox(mats.chrome, mbrbVec3{sx * (platW*0.5 - 0.045), platH + 0.002, sz * (platD*0.5 - 0.045)}, mbrbVec3{0.07, 0.004, 0.07})
		}
	}

	// Center oak hardwood deck planks.
	plankW := oakW / float64(planks)
	for i := 0; i < planks; i++ {
		px := -oakW*0.5 + (float64(i)+0.5)*plankW
		mbrbAddBox(mats.oak, mbrbVec3{px, platH * 0.5, 0}, mbrbVec3{plankW - 0.004, platH, innerD - 0.004})
	}

	// Left and right vulcanized rubber drop-zone tile wings.
	tileW := wingW / float64(tileCol)
	tileD := innerD / float64(tileRow)
	for _, sx := range []float64{-1, 1} {
		wingInnerX := sx * (oakW * 0.5)
		for c := 0; c < tileCol; c++ {
			tx := wingInnerX + sx*((float64(c)+0.5)*tileW)
			for r := 0; r < tileRow; r++ {
				tz := -innerD*0.5 + (float64(r)+0.5)*tileD
				mbrbAddBox(mats.rubber, mbrbVec3{tx, platH * 0.5, tz}, mbrbVec3{tileW - 0.005, platH, tileD - 0.005})
			}
		}
	}

	// Loaded Olympic barbell resting centered on the platform.
	maxR := mbrbOlympicPlateSpec(opts.Bumper, 0).radius
	barY := platH + maxR
	mbrbAddOlympicBarbell(mats, mbrbVec3{0, barY, 0.10}, opts.Plates, opts.Bumper, rng)
}

func mbrbBuildDumbbellRack(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) float64 {
	pairs := opts.Dumbbells
	lowerPairs := (pairs + 1) / 2
	upperPairs := pairs - lowerPairs
	if upperPairs == 0 {
		upperPairs = 1
		if pairs == 1 {
			lowerPairs = 1
			upperPairs = 0
		}
	}

	maxSlotsPerTier := lowerPairs * 2
	if upperPairs*2 > maxSlotsPerTier {
		maxSlotsPerTier = upperPairs * 2
	}
	slotPitch := 0.21
	rackW := math.Max(1.05, float64(maxSlotsPerTier)*slotPitch+0.26)
	rackD := 0.62
	lowerY := 0.36
	upperY := 0.74
	uprightH := 0.84

	// Number of A-frame uprights (2 for compact racks, 3 for wide racks).
	uprightXs := []float64{-rackW*0.5 + 0.06, rackW*0.5 - 0.06}
	if pairs >= 6 {
		uprightXs = []float64{-rackW*0.5 + 0.06, 0, rackW*0.5 - 0.06}
	}

	for _, ux := range uprightXs {
		// Rubber leveling feet.
		mbrbAddBox(mats.rubber, mbrbVec3{ux, 0.012, -rackD*0.5 + 0.05}, mbrbVec3{0.075, 0.024, 0.10})
		mbrbAddBox(mats.rubber, mbrbVec3{ux, 0.012, rackD*0.5 - 0.05}, mbrbVec3{0.075, 0.024, 0.10})
		// Base runner tube.
		mbrbAddBox(mats.frame, mbrbVec3{ux, 0.044, 0}, mbrbVec3{0.052, 0.048, rackD})
		// Rear vertical-angled post and front angled leg.
		mbrbAddBeam(mats.frame, mbrbVec3{ux, 0.05, -rackD*0.5 + 0.08}, mbrbVec3{ux, uprightH, -0.06}, 0.050, 0.050)
		mbrbAddBeam(mats.frame, mbrbVec3{ux, 0.05, rackD*0.5 - 0.08}, mbrbVec3{ux, uprightH - 0.06, 0.04}, 0.050, 0.050)
		// Mid horizontal gusset brace.
		mbrbAddBox(mats.frame, mbrbVec3{ux, 0.34, 0.02}, mbrbVec3{0.044, 0.042, 0.34})
	}

	// Lower and upper angled dumbbell trays.
	trayYs := []float64{lowerY, upperY}
	trayZs := []float64{0.07, -0.03}
	for ti := 0; ti < 2; ti++ {
		ty := trayYs[ti]
		tz := trayZs[ti]
		// Back tray rail and front tray rail (tilted slightly forward).
		mbrbAddBox(mats.frame, mbrbVec3{0, ty + 0.022, tz - 0.11}, mbrbVec3{rackW, 0.032, 0.044})
		mbrbAddBox(mats.frame, mbrbVec3{0, ty - 0.012, tz + 0.11}, mbrbVec3{rackW, 0.032, 0.044})
		// Front retaining lip.
		mbrbAddBox(mats.frame, mbrbVec3{0, ty + 0.012, tz + 0.138}, mbrbVec3{rackW, 0.052, 0.016})
		// Vulcanized rubber protective strips on top of rails.
		mbrbAddBox(mats.rubber, mbrbVec3{0, ty + 0.040, tz - 0.11}, mbrbVec3{rackW - 0.04, 0.008, 0.046})
		mbrbAddBox(mats.rubber, mbrbVec3{0, ty + 0.006, tz + 0.11}, mbrbVec3{rackW - 0.04, 0.008, 0.046})
	}

	// Rear lower stabilizer bar.
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.14, -rackD*0.5 + 0.10}, mbrbVec3{rackW - 0.12, 0.042, 0.042})

	// Populate lower tier with heavier pairs, upper tier with lighter pairs.
	headMat := mats.iron
	if opts.Bumper == "black" || opts.Bumper == "competition" {
		headMat = mats.rubber
	} else if opts.Bumper == "chrome" {
		headMat = mats.chrome
	}

	placeTier := func(tierIdx, pairCount, weightStart int) {
		if pairCount <= 0 {
			return
		}
		count := pairCount * 2
		ty := trayYs[tierIdx] + 0.024
		tz := trayZs[tierIdx]
		usableW := rackW - 0.24
		step := usableW / float64(count)
		for i := 0; i < count; i++ {
			pairIdx := i / 2
			weightRank := weightStart + pairIdx
			t := 0.0
			if pairs > 1 {
				t = float64(weightRank) / float64(pairs-1)
			}
			// Heavier dumbbells have larger hex radius and thicker heads.
			hexR := 0.056 + 0.034*(1.0-t)
			headLen := 0.046 + 0.036*(1.0-t)
			handleLen := 0.125
			dx := -usableW*0.5 + (float64(i)+0.5)*step
			yaw := rng.rangeF(-0.04, 0.04)
			mbrbAddHexDumbbell(mats, headMat, mbrbVec3{dx, ty + hexR*0.866, tz}, hexR, headLen, handleLen, yaw)
		}
	}

	// Lower tier holds heavier weights (ranks 0..lowerPairs-1); upper tier holds lighter weights.
	placeTier(0, lowerPairs, 0)
	placeTier(1, upperPairs, lowerPairs)

	return rackW
}

func mbrbAddHexDumbbell(mats *mbrbMaterials, headMat *mbrbSubmesh, center mbrbVec3, hexR, headLen, handleLen, yaw float64) {
	// Axis along Z (front-to-back on the rack tray), with slight yaw jitter around Y.
	dir := mbrbVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	halfHandle := handleLen * 0.5
	pNeg := mbrbAdd(center, mbrbScale(dir, -halfHandle))
	pPos := mbrbAdd(center, mbrbScale(dir, halfHandle))

	// Chrome ergonomic handle with center knurl band.
	mbrbAddCylinder(mats.chrome, pNeg, pPos, 0.0155, 0.0155, 14, false, false)
	knurlNeg := mbrbAdd(center, mbrbScale(dir, -halfHandle*0.65))
	knurlPos := mbrbAdd(center, mbrbScale(dir, halfHandle*0.65))
	mbrbAddCylinder(mats.knurl, knurlNeg, knurlPos, 0.0165, 0.0165, 14, false, false)

	// Two chamfered hexagonal heads.
	for _, s := range []float64{-1, 1} {
		h0 := mbrbAdd(center, mbrbScale(dir, s*halfHandle))
		h1 := mbrbAdd(center, mbrbScale(dir, s*(halfHandle+headLen)))
		mbrbAddHexPrism(headMat, h0, h1, hexR, 0.008)
		// Steel end cap emblem.
		cap0 := mbrbAdd(center, mbrbScale(dir, s*(halfHandle+headLen)))
		cap1 := mbrbAdd(center, mbrbScale(dir, s*(halfHandle+headLen+0.003)))
		mbrbAddCylinder(mats.chrome, cap0, cap1, hexR*0.42, hexR*0.38, 12, false, true)
	}
}

func mbrbBuildKettlebellRack(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) float64 {
	total := opts.Kettlebells
	lowerCount := (total + 1) / 2
	upperCount := total - lowerCount
	maxRow := lowerCount
	if upperCount > maxRow {
		maxRow = upperCount
	}
	if maxRow < 2 {
		maxRow = 2
	}

	rackW := math.Max(0.95, float64(maxRow)*0.27+0.24)
	rackD := 0.54
	lowerY := 0.24
	upperY := 0.66
	topH := 0.72

	uprightXs := []float64{-rackW*0.5 + 0.055, rackW*0.5 - 0.055}
	if total >= 10 {
		uprightXs = []float64{-rackW*0.5 + 0.055, 0, rackW*0.5 - 0.055}
	}

	for _, ux := range uprightXs {
		mbrbAddBox(mats.rubber, mbrbVec3{ux, 0.012, -rackD*0.5 + 0.05}, mbrbVec3{0.072, 0.024, 0.09})
		mbrbAddBox(mats.rubber, mbrbVec3{ux, 0.012, rackD*0.5 - 0.05}, mbrbVec3{0.072, 0.024, 0.09})
		mbrbAddBox(mats.frame, mbrbVec3{ux, 0.044, 0}, mbrbVec3{0.050, 0.044, rackD})
		mbrbAddBeam(mats.frame, mbrbVec3{ux, 0.05, -rackD*0.5 + 0.07}, mbrbVec3{ux, topH, -rackD*0.5 + 0.11}, 0.048, 0.048)
		mbrbAddBeam(mats.frame, mbrbVec3{ux, 0.05, rackD*0.5 - 0.07}, mbrbVec3{ux, topH - 0.04, rackD*0.5 - 0.12}, 0.048, 0.048)
	}

	// Two flat steel shelves with vulcanized rubber mats.
	shelves := []struct {
		y float64
		d float64
	}{
		{y: lowerY, d: 0.44},
		{y: upperY, d: 0.38},
	}
	for _, sh := range shelves {
		mbrbAddBox(mats.frame, mbrbVec3{0, sh.y - 0.022, 0}, mbrbVec3{rackW, 0.036, sh.d})
		mbrbAddBox(mats.frame, mbrbVec3{0, sh.y + 0.008, sh.d*0.5 - 0.008}, mbrbVec3{rackW, 0.028, 0.016})
		mbrbAddBox(mats.frame, mbrbVec3{0, sh.y + 0.008, -sh.d*0.5 + 0.008}, mbrbVec3{rackW, 0.028, 0.016})
		mbrbAddBox(mats.rubber, mbrbVec3{0, sh.y, 0}, mbrbVec3{rackW - 0.04, 0.010, sh.d - 0.032})
	}
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.10, -rackD*0.5 + 0.08}, mbrbVec3{rackW - 0.10, 0.038, 0.038})

	placeKB := func(shelfY float64, count, startRank int) {
		if count <= 0 {
			return
		}
		usableW := rackW - 0.22
		step := usableW / float64(count)
		for i := 0; i < count; i++ {
			rank := startRank + i
			t := 0.0
			if total > 1 {
				t = float64(rank) / float64(total-1)
			}
			bodyR := 0.068 + 0.038*(1.0-t)
			kx := -usableW*0.5 + (float64(i)+0.5)*step
			yaw := rng.rangeF(-0.18, 0.18)
			accent := mats.plateSubmesh(opts.Bumper, rank)
			mbrbAddKettlebell(mats, accent, mbrbVec3{kx, shelfY + 0.005, 0}, bodyR, yaw)
		}
	}

	placeKB(lowerY, lowerCount, 0)
	placeKB(upperY, upperCount, lowerCount)
	return rackW
}

func mbrbAddKettlebell(mats *mbrbMaterials, bandMat *mbrbSubmesh, basePos mbrbVec3, bodyR, yaw float64) {
	// Flat-bottomed cast-iron sphere.
	flatCut := bodyR * 0.24
	sphereCenterY := basePos.y + bodyR - flatCut
	center := mbrbVec3{basePos.x, sphereCenterY, basePos.z}
	mbrbAddSphere(mats.iron, center, bodyR, 18, 12, basePos.y)

	// Arched handle swept in local XY plane then rotated by yaw.
	handleR := math.Max(0.014, bodyR*0.18)
	archHalfW := bodyR * 0.88
	archTopY := sphereCenterY + bodyR*1.68
	archBaseY := sphereCenterY + bodyR*0.62

	const pts = 15
	curve := make([]mbrbVec3, pts)
	cosY := math.Cos(yaw)
	sinY := math.Sin(yaw)
	for i := 0; i < pts; i++ {
		u := float64(i) / float64(pts-1) // 0..1
		ang := math.Pi * (1.0 - u)       // pi -> 0
		lx := math.Cos(ang) * archHalfW
		// Slightly squared-arch kettlebell handle profile.
		sinA := math.Sin(ang)
		ly := archBaseY + (archTopY-archBaseY)*math.Pow(sinA, 0.72)
		wx := basePos.x + lx*cosY
		wz := basePos.z + lx*sinY
		curve[i] = mbrbVec3{wx, ly, wz}
	}
	mbrbAddTube(mats.iron, curve, handleR, 12, false)

	// Color-coded competition collar rings at both handle roots.
	for _, idx := range []int{1, pts - 2} {
		p := curve[idx]
		pNext := curve[idx+1]
		if idx == pts-2 {
			pNext = curve[idx-1]
		}
		dir := mbrbUnit(mbrbSub(pNext, p))
		c0 := mbrbAdd(p, mbrbScale(dir, -0.008))
		c1 := mbrbAdd(p, mbrbScale(dir, 0.008))
		mbrbAddCylinder(bandMat, c0, c1, handleR+0.003, handleR+0.003, 12, true, true)
	}
}

func mbrbBuildPlateTree(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) {
	const (
		baseW = 0.76
		baseD = 0.68
		treeH = 1.18
	)

	// Rubber feet under the H-shaped base.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbrbAddBox(mats.rubber, mbrbVec3{sx * (baseW*0.5 - 0.04), 0.012, sz * (baseD*0.5 - 0.04)}, mbrbVec3{0.08, 0.024, 0.08})
		}
	}

	// Base H-frame rails.
	mbrbAddBox(mats.frame, mbrbVec3{-baseW*0.5 + 0.04, 0.048, 0}, mbrbVec3{0.056, 0.052, baseD})
	mbrbAddBox(mats.frame, mbrbVec3{baseW*0.5 - 0.04, 0.048, 0}, mbrbVec3{0.056, 0.052, baseD})
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.048, 0}, mbrbVec3{baseW - 0.08, 0.052, 0.064})
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.048, -baseD*0.5 + 0.07}, mbrbVec3{baseW - 0.08, 0.048, 0.050})

	// Twin A-frame angled columns converging toward the top cap.
	mbrbAddBeam(mats.frame, mbrbVec3{-0.22, 0.06, 0}, mbrbVec3{-0.07, treeH, 0}, 0.060, 0.060)
	mbrbAddBeam(mats.frame, mbrbVec3{0.22, 0.06, 0}, mbrbVec3{0.07, treeH, 0}, 0.060, 0.060)
	// Front-to-back A-frame stabilizer gussets.
	mbrbAddBeam(mats.frame, mbrbVec3{0, 0.06, baseD*0.5 - 0.07}, mbrbVec3{0, 0.42, 0.03}, 0.044, 0.044)
	mbrbAddBeam(mats.frame, mbrbVec3{0, 0.06, -baseD*0.5 + 0.07}, mbrbVec3{0, 0.42, -0.03}, 0.044, 0.044)
	// Top bridge plate and mid cross-brace.
	mbrbAddBox(mats.frame, mbrbVec3{0, treeH + 0.018, 0}, mbrbVec3{0.22, 0.036, 0.082})
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.56, 0}, mbrbVec3{0.28, 0.044, 0.056})

	// 2 vertical Olympic bar sleeve holders at rear base corners.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (baseW*0.5 - 0.04)
		hz := -baseD*0.5 + 0.07
		mbrbAddCylinder(mats.frame, mbrbVec3{hx, 0.06, hz}, mbrbVec3{hx, 0.27, hz}, 0.034, 0.034, 16, true, true)
		mbrbAddCylinder(mats.chrome, mbrbVec3{hx, 0.265, hz}, mbrbVec3{hx, 0.280, hz}, 0.031, 0.031, 16, false, true)
	}

	// 6 chrome storage pegs (3 levels x 2 sides) angled 4 degrees upward.
	pegHeights := []float64{0.31, 0.68, 1.02}
	pegLens := []float64{0.28, 0.25, 0.21}
	pegR := 0.024

	// Distribute opts.Plates across the 3 peg levels per side.
	for level := 0; level < 3; level++ {
		py := pegHeights[level]
		tCol := (py - 0.06) / (treeH - 0.06)
		colX := 0.22*(1.0-tCol) + 0.07*tCol

		for _, sx := range []float64{-1, 1} {
			p0 := mbrbVec3{sx * (colX + 0.025), py, 0}
			dir := mbrbUnit(mbrbVec3{sx, 0.07, 0})
			p1 := mbrbAdd(p0, mbrbScale(dir, pegLens[level]))

			// Rubber bumper stopper ring at peg root.
			mbrbAddCylinder(mats.rubber, p0, mbrbAdd(p0, mbrbScale(dir, 0.018)), 0.042, 0.042, 16, true, true)
			// Chrome weight peg.
			mbrbAddCylinder(mats.chrome, p0, p1, pegR, pegR, 16, false, true)

			// Compute how many plates sit on this peg level.
			platesOnPeg := 0
			switch level {
			case 0:
				platesOnPeg = (opts.Plates + 1) / 2
				if platesOnPeg > 3 {
					platesOnPeg = 3
				}
			case 1:
				if opts.Plates >= 2 {
					platesOnPeg = opts.Plates / 2
					if platesOnPeg > 2 {
						platesOnPeg = 2
					}
				}
			case 2:
				if opts.Plates >= 4 {
					platesOnPeg = opts.Plates - 3
					if platesOnPeg > 2 {
						platesOnPeg = 2
					}
				}
			}

			cursor := 0.022
			for k := 0; k < platesOnPeg; k++ {
				slot := level*2 + k
				spec := mbrbOlympicPlateSpec(opts.Bumper, slot)
				if cursor+spec.thickness > pegLens[level]-0.015 {
					break
				}
				pc := mbrbAdd(p0, mbrbScale(dir, cursor+spec.thickness*0.5))
				subPlate := mats.plateSubmesh(opts.Bumper, slot)
				subHub := mats.plateHubSubmesh(opts.Bumper)
				mbrbAddBumperPlate(subPlate, subHub, pc, dir, spec.radius, spec.thickness, spec.hubR, pegR+0.001, 22, rng.rangeF(0, 2*math.Pi))
				cursor += spec.thickness + 0.004
			}
		}
	}
}

func mbrbBuildCurlBar(mats *mbrbMaterials, opts mbrbOptions, rng *mbrbRNG) {
	// Preacher curl stand: matte black steel frame, angled arm pad, rear seat, front bar catches.
	const (
		baseW = 0.72
		baseD = 1.02
	)

	// Rubber feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbrbAddBox(mats.rubber, mbrbVec3{sx * (baseW*0.5 - 0.04), 0.012, sz * (baseD*0.5 - 0.05)}, mbrbVec3{0.075, 0.024, 0.09})
		}
	}

	// Base H-frame.
	mbrbAddBox(mats.frame, mbrbVec3{-baseW*0.5 + 0.04, 0.048, 0}, mbrbVec3{0.052, 0.050, baseD})
	mbrbAddBox(mats.frame, mbrbVec3{baseW*0.5 - 0.04, 0.048, 0}, mbrbVec3{0.052, 0.050, baseD})
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.048, -0.10}, mbrbVec3{baseW - 0.08, 0.050, 0.060})
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.048, 0.28}, mbrbVec3{baseW - 0.08, 0.050, 0.060})

	// Center spine connecting seat post and arm-pad post.
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.052, 0.06}, mbrbVec3{0.064, 0.056, baseD - 0.14})

	// Rear seat post and padded seat cushion.
	mbrbAddBeam(mats.frame, mbrbVec3{0, 0.06, -0.34}, mbrbVec3{0, 0.44, -0.30}, 0.054, 0.054)
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.445, -0.30}, mbrbVec3{0.28, 0.020, 0.24})
	mbrbAddBox(mats.pad, mbrbVec3{0, 0.485, -0.30}, mbrbVec3{0.32, 0.064, 0.28})

	// Front angled preacher arm-pad column and support plate.
	mbrbAddBeam(mats.frame, mbrbVec3{0, 0.06, 0.18}, mbrbVec3{0, 0.84, 0.04}, 0.058, 0.058)
	// Angled arm-rest cushion (42 deg slope facing seated lifter toward -Z/+Y).
	ang := 42.0 * math.Pi / 180.0
	axX := mbrbVec3{1, 0, 0}
	axY := mbrbVec3{0, math.Cos(ang), math.Sin(ang)}  // pad surface normal
	axZ := mbrbVec3{0, -math.Sin(ang), math.Cos(ang)} // along pad slope
	padCenter := mbrbVec3{0, 0.85, 0.08}
	// Steel backing plate under pad.
	mbrbAddOrientedBox(mats.frame, mbrbAdd(padCenter, mbrbScale(axY, -0.042)), mbrbVec3{0.27, 0.012, 0.16}, axX, axY, axZ)
	// Upholstered vinyl arm cushion.
	mbrbAddOrientedBox(mats.pad, padCenter, mbrbVec3{0.30, 0.036, 0.19}, axX, axY, axZ)

	// Twin front bar-catch uprights and J-hooks cradling the EZ-curl bar.
	barY := 0.65
	barZ := 0.34
	for _, sx := range []float64{-1, 1} {
		ux := sx * 0.26
		mbrbAddBeam(mats.frame, mbrbVec3{ux, 0.06, 0.30}, mbrbVec3{ux, barY - 0.03, barZ}, 0.046, 0.046)
		// J-hook saddle.
		mbrbAddBox(mats.frame, mbrbVec3{ux, barY - 0.025, barZ}, mbrbVec3{0.042, 0.024, 0.090})
		mbrbAddBox(mats.frame, mbrbVec3{ux, barY + 0.012, barZ + 0.040}, mbrbVec3{0.042, 0.072, 0.018})
		mbrbAddBox(mats.rubber, mbrbVec3{ux, barY - 0.011, barZ}, mbrbVec3{0.046, 0.008, 0.070})
	}
	mbrbAddBox(mats.frame, mbrbVec3{0, 0.36, 0.32}, mbrbVec3{0.52, 0.040, 0.040})

	// EZ-curl cambered bar resting in the catches.
	mbrbAddEZCurlBar(mats, mbrbVec3{0, barY + 0.008, barZ}, opts.Plates, opts.Bumper, rng)
}

func mbrbAddEZCurlBar(mats *mbrbMaterials, center mbrbVec3, plates int, bumper string, rng *mbrbRNG) {
	const (
		shaftR    = 0.014
		sleeveR   = 0.025
		sleeveLen = 0.21
		flangeW   = 0.024
		flangeR   = 0.036
		innerHalf = 0.40 // inner cambered span = 0.80 m
	)

	// Multi-bend cambered W-shaped inner shaft polyline.
	// Symmetric zig-zag along X with Z camber bends.
	raw := []struct{ x, z float64 }{
		{-innerHalf, 0.0},
		{-0.31, 0.0},
		{-0.23, 0.055},
		{-0.13, -0.045},
		{-0.04, 0.025},
		{0.04, 0.025},
		{0.13, -0.045},
		{0.23, 0.055},
		{0.31, 0.0},
		{innerHalf, 0.0},
	}
	pts := make([]mbrbVec3, len(raw))
	for i, r := range raw {
		pts[i] = mbrbVec3{center.x + r.x, center.y, center.z + r.z}
	}
	mbrbAddTube(mats.chrome, pts, shaftR, 14, false)

	// Knurled grip sleeves over the angled grip segments.
	for _, segIdx := range []int{1, 2, 6, 7} {
		pA := pts[segIdx]
		pB := pts[segIdx+1]
		d := mbrbSub(pB, pA)
		k0 := mbrbAdd(pA, mbrbScale(d, 0.12))
		k1 := mbrbAdd(pA, mbrbScale(d, 0.88))
		mbrbAddCylinder(mats.knurl, k0, k1, shaftR+0.001, shaftR+0.001, 14, false, false)
	}

	// Sleeves, smaller curl-bar plates, and lock collars.
	curlPlateSpecs := []mbrbPlateSpec{
		{radius: 0.160, thickness: 0.028, hubR: 0.046},
		{radius: 0.145, thickness: 0.025, hubR: 0.044},
		{radius: 0.130, thickness: 0.022, hubR: 0.042},
		{radius: 0.115, thickness: 0.020, hubR: 0.040},
		{radius: 0.102, thickness: 0.018, hubR: 0.038},
		{radius: 0.090, thickness: 0.016, hubR: 0.036},
	}

	for _, sign := range []float64{-1, 1} {
		flangeStart := center.x + sign*innerHalf
		flangeEnd := flangeStart + sign*flangeW
		mbrbAddCylinder(mats.chrome, mbrbVec3{flangeStart, center.y, center.z}, mbrbVec3{flangeEnd, center.y, center.z}, flangeR, flangeR, 16, true, true)
		sleeveEnd := flangeEnd + sign*sleeveLen
		mbrbAddCylinder(mats.chrome, mbrbVec3{flangeEnd, center.y, center.z}, mbrbVec3{sleeveEnd, center.y, center.z}, sleeveR, sleeveR, 16, false, true)

		cursor := flangeEnd + sign*0.004
		for i := 0; i < plates; i++ {
			spec := curlPlateSpecs[i%len(curlPlateSpecs)]
			if math.Abs((cursor+sign*spec.thickness)-flangeEnd) > sleeveLen-0.038 {
				break
			}
			pc := mbrbVec3{cursor + sign*(spec.thickness*0.5), center.y, center.z}
			// Curl bar defaults to iron/bumper plates according to -bumper.
			subPlate := mats.plateSubmesh(bumper, i)
			subHub := mats.plateHubSubmesh(bumper)
			mbrbAddBumperPlate(subPlate, subHub, pc, mbrbVec3{1, 0, 0}, spec.radius, spec.thickness, spec.hubR, sleeveR+0.001, 20, rng.rangeF(0, 2*math.Pi))
			cursor += sign * (spec.thickness + 0.003)
		}

		collarW := 0.030
		mbrbAddLockCollar(mats, mbrbVec3{cursor + sign*(collarW*0.5+0.002), center.y, center.z}, sign, sleeveR, collarW)
	}
}

func mbrbAddChalkStand(mats *mbrbMaterials, basePos mbrbVec3, rng *mbrbRNG) {
	// Weighted cast-iron base with rubber ring foot.
	mbrbAddCylinder(mats.rubber, mbrbVec3{basePos.x, basePos.y, basePos.z}, mbrbVec3{basePos.x, basePos.y + 0.012, basePos.z}, 0.20, 0.20, 20, true, false)
	mbrbAddCylinder(mats.frame, mbrbVec3{basePos.x, basePos.y + 0.012, basePos.z}, mbrbVec3{basePos.x, basePos.y + 0.044, basePos.z}, 0.195, 0.14, 20, false, true)
	// Vertical pedestal post.
	postTopY := basePos.y + 0.84
	mbrbAddCylinder(mats.frame, mbrbVec3{basePos.x, basePos.y + 0.044, basePos.z}, mbrbVec3{basePos.x, postTopY, basePos.z}, 0.026, 0.022, 16, false, true)
	// Mounting flange beneath bowl.
	mbrbAddCylinder(mats.frame, mbrbVec3{basePos.x, postTopY - 0.01, basePos.z}, mbrbVec3{basePos.x, postTopY + 0.015, basePos.z}, 0.085, 0.095, 16, true, true)

	// Spun chrome chalk bowl (outer tapered wall + rolled rim).
	bowlBottomY := postTopY + 0.015
	bowlTopY := bowlBottomY + 0.145
	mbrbAddCylinder(mats.chrome, mbrbVec3{basePos.x, bowlBottomY, basePos.z}, mbrbVec3{basePos.x, bowlTopY, basePos.z}, 0.115, 0.175, 22, true, true)
	// Rolled rim ring using closed tube.
	const rimPts = 22
	rim := make([]mbrbVec3, rimPts)
	for i := 0; i < rimPts; i++ {
		a := 2 * math.Pi * float64(i) / float64(rimPts)
		rim[i] = mbrbVec3{basePos.x + math.Cos(a)*0.175, bowlTopY, basePos.z + math.Sin(a)*0.175}
	}
	mbrbAddTube(mats.chrome, rim, 0.011, 8, true)

	// Mounded white magnesium carbonate chalk pile + 2 small chalk cubes.
	mbrbAddSphere(mats.chalk, mbrbVec3{basePos.x, bowlTopY - 0.035, basePos.z}, 0.125, 16, 10, bowlTopY-0.045)
	for i := 0; i < 2; i++ {
		ox := rng.rangeF(-0.045, 0.045)
		oz := rng.rangeF(-0.045, 0.045)
		mbrbAddBox(mats.chalk, mbrbVec3{basePos.x + ox, bowlTopY + 0.045 + float64(i)*0.012, basePos.z + oz}, mbrbVec3{0.056, 0.034, 0.052})
	}
}

// --- Geometry primitives ---

type mbrbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbrbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbrbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbrbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbrbSubmesh) addQuad(a, b, c, d, n mbrbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

type mbrbVec3 struct {
	x, y, z float64
}

func mbrbAdd(a, b mbrbVec3) mbrbVec3           { return mbrbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbrbSub(a, b mbrbVec3) mbrbVec3           { return mbrbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbrbScale(a mbrbVec3, s float64) mbrbVec3 { return mbrbVec3{a.x * s, a.y * s, a.z * s} }
func mbrbDot(a, b mbrbVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mbrbCross(a, b mbrbVec3) mbrbVec3 {
	return mbrbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbrbLen(a mbrbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbrbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbrbUnit(a mbrbVec3) mbrbVec3 {
	nx, ny, nz := mbrbNormalize3(a.x, a.y, a.z)
	return mbrbVec3{nx, ny, nz}
}

func mbrbOrthoBasis(axis mbrbVec3) (u, v mbrbVec3) {
	w := mbrbUnit(axis)
	ref := mbrbVec3{0, 1, 0}
	if math.Abs(mbrbDot(w, ref)) > 0.92 {
		ref = mbrbVec3{1, 0, 0}
	}
	u = mbrbUnit(mbrbCross(ref, w))
	v = mbrbUnit(mbrbCross(w, u))
	return u, v
}

func mbrbAddBox(sub *mbrbSubmesh, center, size mbrbVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	mbrbAddOrientedBox(sub, center, mbrbVec3{hx, hy, hz}, mbrbVec3{1, 0, 0}, mbrbVec3{0, 1, 0}, mbrbVec3{0, 0, 1})
}

func mbrbAddOrientedBox(sub *mbrbSubmesh, center, half, axX, axY, axZ mbrbVec3) {
	pt := func(sx, sy, sz float64) mbrbVec3 {
		return mbrbAdd(center,
			mbrbAdd(mbrbScale(axX, sx*half.x),
				mbrbAdd(mbrbScale(axY, sy*half.y), mbrbScale(axZ, sz*half.z))))
	}
	// +Z
	sub.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ, 0, 0, 1, 1)
	// -Z
	sub.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mbrbScale(axZ, -1), 0, 0, 1, 1)
	// +X
	sub.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX, 0, 0, 1, 1)
	// -X
	sub.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mbrbScale(axX, -1), 0, 0, 1, 1)
	// +Y
	sub.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY, 0, 0, 1, 1)
	// -Y
	sub.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mbrbScale(axY, -1), 0, 0, 1, 1)
}

func mbrbAddBeam(sub *mbrbSubmesh, p0, p1 mbrbVec3, width, depth float64) {
	d := mbrbSub(p1, p0)
	l := mbrbLen(d)
	if l < 1e-6 {
		return
	}
	axY := mbrbUnit(d)
	axX, axZ := mbrbOrthoBasis(axY)
	center := mbrbScale(mbrbAdd(p0, p1), 0.5)
	mbrbAddOrientedBox(sub, center, mbrbVec3{width * 0.5, l * 0.5, depth * 0.5}, axX, axY, axZ)
}

func mbrbAddCylinder(sub *mbrbSubmesh, p0, p1 mbrbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mbrbSub(p1, p0)
	l := mbrbLen(d)
	if l < 1e-6 || segs < 3 {
		return
	}
	axis := mbrbUnit(d)
	u, v := mbrbOrthoBasis(axis)

	slope := (r0 - r1) / l
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbrbAdd(mbrbScale(u, ca), mbrbScale(v, sa))
		n := mbrbUnit(mbrbAdd(rad, mbrbScale(axis, slope)))
		q0 := mbrbAdd(p0, mbrbScale(rad, r0))
		q1 := mbrbAdd(p1, mbrbScale(rad, r1))
		ring0[i] = sub.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = sub.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbrbScale(axis, -1)
		ci := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbrbAdd(mbrbScale(u, ca), mbrbScale(v, sa))
			q := mbrbAdd(p0, mbrbScale(rad, r0))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i+1], rim[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		ci := sub.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbrbAdd(mbrbScale(u, ca), mbrbScale(v, sa))
			q := mbrbAdd(p1, mbrbScale(rad, r1))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i], rim[i+1])
		}
	}
}

type mbrbProfPt struct {
	ax float64
	r  float64
}

// mbrbAddBumperPlate builds a chamfered annular bumper plate with a metallic center hub collar.
func mbrbAddBumperPlate(subPlate, subHub *mbrbSubmesh, center, axis mbrbVec3, outerR, thickness, hubR, boreR float64, segs int, angleOffset float64) {
	if segs < 8 || thickness <= 0 || outerR <= hubR {
		return
	}
	w := mbrbUnit(axis)
	u, v := mbrbOrthoBasis(w)
	halfT := thickness * 0.5
	chamfer := math.Min(thickness*0.18, 0.008)
	rimR := outerR - chamfer
	recessT := halfT * 0.80

	// Lathe profile around w: (axialOffset, radius) for the outer rubber/iron body.
	profile := []mbrbProfPt{
		{-recessT, hubR},
		{-recessT, rimR * 0.78},
		{-halfT, rimR * 0.84},
		{-halfT, rimR},
		{-halfT + chamfer, outerR},
		{halfT - chamfer, outerR},
		{halfT, rimR},
		{halfT, rimR * 0.84},
		{recessT, rimR * 0.78},
		{recessT, hubR},
	}
	mbrbAddLathe(subPlate, center, w, u, v, profile, segs, angleOffset)

	// Metallic center hub ring (annular collar from boreR to hubR).
	hubHalf := halfT * 0.86
	hubProfile := []mbrbProfPt{
		{-hubHalf, boreR},
		{-hubHalf, hubR},
		{hubHalf, hubR},
		{hubHalf, boreR},
		{-hubHalf, boreR},
	}
	mbrbAddLathe(subHub, center, w, u, v, hubProfile, segs, angleOffset)
}

func mbrbAddLathe(sub *mbrbSubmesh, center, w, u, v mbrbVec3, profile []mbrbProfPt, segs int, angleOffset float64) {
	for s := 0; s < len(profile)-1; s++ {
		pA := profile[s]
		pB := profile[s+1]
		dAx := pB.ax - pA.ax
		dR := pB.r - pA.r
		segLen := math.Hypot(dAx, dR)
		if segLen < 1e-7 {
			continue
		}
		// Outward 2D normal for CCW profile in (ax, r) space.
		nAx := -dR / segLen
		nR := dAx / segLen

		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := angleOffset + 2*math.Pi*t
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbrbAdd(mbrbScale(u, ca), mbrbScale(v, sa))
			n := mbrbUnit(mbrbAdd(mbrbScale(w, nAx), mbrbScale(rad, nR)))

			qA := mbrbAdd(center, mbrbAdd(mbrbScale(w, pA.ax), mbrbScale(rad, pA.r)))
			qB := mbrbAdd(center, mbrbAdd(mbrbScale(w, pB.ax), mbrbScale(rad, pB.r)))
			rowA[i] = sub.addVertex(qA.x, qA.y, qA.z, n.x, n.y, n.z, t, 0)
			rowB[i] = sub.addVertex(qB.x, qB.y, qB.z, n.x, n.y, n.z, t, 1)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(rowA[i], rowA[i+1], rowB[i+1])
			sub.addTri(rowA[i], rowB[i+1], rowB[i])
		}
	}
}

func mbrbAddHexPrism(sub *mbrbSubmesh, p0, p1 mbrbVec3, radius, chamfer float64) {
	d := mbrbSub(p1, p0)
	l := mbrbLen(d)
	if l < 1e-6 {
		return
	}
	w := mbrbUnit(d)
	u, v := mbrbOrthoBasis(w)
	c := math.Min(chamfer, math.Min(l*0.25, radius*0.2))
	center := mbrbScale(mbrbAdd(p0, p1), 0.5)
	halfL := l * 0.5

	profile := []mbrbProfPt{
		{-halfL, radius - c},
		{-halfL + c, radius},
		{halfL - c, radius},
		{halfL, radius - c},
	}
	// 6-sided lathe with 30 deg offset so flat faces sit cleanly on bottom/top.
	mbrbAddLathe(sub, center, w, u, v, profile, 6, math.Pi/6.0)

	// End caps.
	for _, end := range []struct {
		pos mbrbVec3
		n   mbrbVec3
		rev bool
	}{
		{p0, mbrbScale(w, -1), true},
		{p1, w, false},
	} {
		ci := sub.addVertex(end.pos.x, end.pos.y, end.pos.z, end.n.x, end.n.y, end.n.z, 0.5, 0.5)
		rim := make([]uint32, 7)
		for i := 0; i <= 6; i++ {
			ang := math.Pi/6.0 + 2*math.Pi*float64(i)/6.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbrbAdd(mbrbScale(u, ca), mbrbScale(v, sa))
			q := mbrbAdd(end.pos, mbrbScale(rad, radius-c))
			rim[i] = sub.addVertex(q.x, q.y, q.z, end.n.x, end.n.y, end.n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < 6; i++ {
			if end.rev {
				sub.addTri(ci, rim[i+1], rim[i])
			} else {
				sub.addTri(ci, rim[i], rim[i+1])
			}
		}
	}
}

// mbrbAddSphere builds a UV sphere with an optional flat cut at flatBottomY (pass -Inf for full sphere).
func mbrbAddSphere(sub *mbrbSubmesh, center mbrbVec3, radius float64, segs, rings int, flatBottomY float64) {
	if segs < 6 || rings < 4 || radius <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v // 0 (top) to pi (bottom)
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			px := center.x + radius*nx
			py := center.y + radius*ny
			pz := center.z + radius*nz
			if py < flatBottomY {
				py = flatBottomY
				nx, ny, nz = 0, -1, 0
			}
			grid[r][s] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sub.addTri(a, c, b)
			}
			if r < rings-1 {
				sub.addTri(a, d, c)
			}
		}
	}
}

// mbrbAddTube sweeps a circular cross-section along points using parallel-transport frames.
func mbrbAddTube(sub *mbrbSubmesh, points []mbrbVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mbrbVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mbrbVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else {
			if idx == 0 {
				prev = points[0]
				next = points[1]
			} else if idx == n-1 {
				prev = points[n-2]
				next = points[n-1]
			} else {
				prev = points[idx-1]
				next = points[idx+1]
			}
		}
		tangents[i] = mbrbUnit(mbrbSub(next, prev))
	}

	// Parallel-transport frame along the polyline.
	us := make([]mbrbVec3, ringCount)
	vs := make([]mbrbVec3, ringCount)
	us[0], vs[0] = mbrbOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Project previous u onto plane perpendicular to tCur.
		uProj := mbrbSub(us[i-1], mbrbScale(tCur, mbrbDot(us[i-1], tCur)))
		if mbrbLen(uProj) < 1e-6 {
			us[i], vs[i] = mbrbOrthoBasis(tCur)
		} else {
			us[i] = mbrbUnit(uProj)
			vs[i] = mbrbUnit(mbrbCross(tCur, us[i]))
			if mbrbDot(mbrbCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mbrbScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbrbAdd(mbrbScale(us[i], ca), mbrbScale(vs[i], sa))
			q := mbrbAdd(p, mbrbScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

// --- Deterministic PRNG & helpers ---

type mbrbRNG struct {
	state uint64
}

func mbrbNewRNG(seed int64) *mbrbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbrbRNG{state: s}
}

func (r *mbrbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mbrbRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mbrbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

func mbrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}
