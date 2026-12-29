package authormeshlightmap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mjbkDefaultPreset   = "wurlitzer"
	mjbkDefaultSegments = 20
	mjbkDefaultSeed     = int64(1)

	mjbkMinButtons  = 4
	mjbkMaxButtons  = 40
	mjbkMinRecords  = 1
	mjbkMaxRecords  = 24
	mjbkMinSegments = 8
	mjbkMaxSegments = 64
)

// MeshJukeboxOptions configures BuildMeshJukebox and WriteMeshJukeboxGLB.
type MeshJukeboxOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Buttons     int
	Records     int
	Segments    int
	Seed        int64
	WoodColor   string
	ChromeColor string
	GrilleColor string
	NeonAColor  string
	NeonBColor  string
}

// DefaultMeshJukeboxOptions returns the default procedural jukebox options.
func DefaultMeshJukeboxOptions() MeshJukeboxOptions {
	return MeshJukeboxOptions{
		Preset:   mjbkDefaultPreset,
		Segments: mjbkDefaultSegments,
		Seed:     mjbkDefaultSeed,
	}
}

// MeshJukeboxReport summarizes a BuildMeshJukebox or WriteMeshJukeboxGLB run.
type MeshJukeboxReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Buttons   int        `json:"buttons"`
	Records   int        `json:"records"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mjbkPresetSpec struct {
	width       float64
	depth       float64
	height      float64
	buttons     int
	records     int
	woodColor   string
	chromeColor string
	grilleColor string
	neonAColor  string
	neonBColor  string
}

func mjbkSpecForPreset(preset string) (mjbkPresetSpec, bool) {
	switch preset {
	case "wurlitzer":
		return mjbkPresetSpec{
			width:       0.84,
			depth:       0.68,
			height:      1.54,
			buttons:     24,
			records:     12,
			woodColor:   "#5e2612",
			chromeColor: "#dce2e8",
			grilleColor: "#8c6d38",
			neonAColor:  "#ffaa22",
			neonBColor:  "#e82438",
		}, true
	case "chrome":
		return mjbkPresetSpec{
			width:       0.92,
			depth:       0.72,
			height:      1.48,
			buttons:     20,
			records:     16,
			woodColor:   "#1ca6a6",
			chromeColor: "#e4eaf0",
			grilleColor: "#263038",
			neonAColor:  "#22f0d8",
			neonBColor:  "#fff0b8",
		}, true
	case "wallbox":
		return mjbkPresetSpec{
			width:       0.32,
			depth:       0.18,
			height:      0.36,
			buttons:     20,
			records:     6,
			woodColor:   "#cfd6de",
			chromeColor: "#e8eef4",
			grilleColor: "#1e242b",
			neonAColor:  "#ff3c28",
			neonBColor:  "#fff4d0",
		}, true
	case "cyberpunk":
		return mjbkPresetSpec{
			width:       0.96,
			depth:       0.64,
			height:      1.82,
			buttons:     16,
			records:     10,
			woodColor:   "#1b1f2a",
			chromeColor: "#525e70",
			grilleColor: "#12151d",
			neonAColor:  "#ff1ee0",
			neonBColor:  "#1ef0ff",
		}, true
	case "steampunk":
		return mjbkPresetSpec{
			width:       0.88,
			depth:       0.66,
			height:      1.78,
			buttons:     12,
			records:     8,
			woodColor:   "#4b2412",
			chromeColor: "#c89b3c",
			grilleColor: "#3a2818",
			neonAColor:  "#ff9428",
			neonBColor:  "#ffd068",
		}, true
	default:
		return mjbkPresetSpec{}, false
	}
}

type mjbkNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	buttons     int
	records     int
	segments    int
	seed        int64
	woodColor   [3]float64
	chromeColor [3]float64
	grilleColor [3]float64
	neonAColor  [3]float64
	neonBColor  [3]float64
}

func mjbkNormalizeOptions(opts MeshJukeboxOptions) (mjbkNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mjbkDefaultPreset
	}
	spec, ok := mjbkSpecForPreset(preset)
	if !ok {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: unsupported preset %q (want wurlitzer, chrome, wallbox, cyberpunk, or steampunk)", opts.Preset)
	}

	width := opts.Width
	if width == 0 {
		width = spec.width
	}
	if !mjbkIsFinite(width) || width <= 0 {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: width must be finite and > 0, got %v", opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = spec.depth
	}
	if !mjbkIsFinite(depth) || depth <= 0 {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: depth must be finite and > 0, got %v", opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = spec.height
	}
	if !mjbkIsFinite(height) || height <= 0 {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: height must be finite and > 0, got %v", opts.Height)
	}

	buttons := opts.Buttons
	if buttons == 0 {
		buttons = spec.buttons
	}
	if buttons < mjbkMinButtons || buttons > mjbkMaxButtons {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: buttons must be in [%d, %d], got %d", mjbkMinButtons, mjbkMaxButtons, buttons)
	}

	records := opts.Records
	if records == 0 {
		records = spec.records
	}
	if records < mjbkMinRecords || records > mjbkMaxRecords {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: records must be in [%d, %d], got %d", mjbkMinRecords, mjbkMaxRecords, records)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mjbkDefaultSegments
	}
	if segments < mjbkMinSegments || segments > mjbkMaxSegments {
		return mjbkNormalizedOpts{}, fmt.Errorf("gen mesh jukebox: segments must be in [%d, %d], got %d", mjbkMinSegments, mjbkMaxSegments, segments)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = spec.woodColor
	}
	woodColor, err := mjbkParseHexRGBLinear(woodHex)
	if err != nil {
		return mjbkNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	chromeHex := strings.TrimSpace(opts.ChromeColor)
	if chromeHex == "" {
		chromeHex = spec.chromeColor
	}
	chromeColor, err := mjbkParseHexRGBLinear(chromeHex)
	if err != nil {
		return mjbkNormalizedOpts{}, diag.Usagef("-chrome-color: %v", err)
	}

	grilleHex := strings.TrimSpace(opts.GrilleColor)
	if grilleHex == "" {
		grilleHex = spec.grilleColor
	}
	grilleColor, err := mjbkParseHexRGBLinear(grilleHex)
	if err != nil {
		return mjbkNormalizedOpts{}, diag.Usagef("-grille-color: %v", err)
	}

	neonAHex := strings.TrimSpace(opts.NeonAColor)
	if neonAHex == "" {
		neonAHex = spec.neonAColor
	}
	neonAColor, err := mjbkParseHexRGBLinear(neonAHex)
	if err != nil {
		return mjbkNormalizedOpts{}, diag.Usagef("-neon-a-color: %v", err)
	}

	neonBHex := strings.TrimSpace(opts.NeonBColor)
	if neonBHex == "" {
		neonBHex = spec.neonBColor
	}
	neonBColor, err := mjbkParseHexRGBLinear(neonBHex)
	if err != nil {
		return mjbkNormalizedOpts{}, diag.Usagef("-neon-b-color: %v", err)
	}

	return mjbkNormalizedOpts{
		preset:      preset,
		width:       width,
		depth:       depth,
		height:      height,
		buttons:     buttons,
		records:     records,
		segments:    segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		chromeColor: chromeColor,
		grilleColor: grilleColor,
		neonAColor:  neonAColor,
		neonBColor:  neonBColor,
	}, nil
}

type mjbkParts struct {
	wood   *mjbkSubmesh
	chrome *mjbkSubmesh
	grille *mjbkSubmesh
	glass  *mjbkSubmesh
	vinyl  *mjbkSubmesh
	neonA  *mjbkSubmesh
	neonB  *mjbkSubmesh
}

// BuildMeshJukebox constructs a deterministic procedural jukebox hero prop model.
func BuildMeshJukebox(opts MeshJukeboxOptions) (*scenemodel.Built, MeshJukeboxReport, error) {
	cfg, err := mjbkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshJukeboxReport{}, err
	}

	rng := mjbkNewRNG(cfg.seed)
	mp := &mjbkParts{
		wood:   &mjbkSubmesh{},
		chrome: &mjbkSubmesh{},
		grille: &mjbkSubmesh{},
		glass:  &mjbkSubmesh{},
		vinyl:  &mjbkSubmesh{},
		neonA:  &mjbkSubmesh{},
		neonB:  &mjbkSubmesh{},
	}

	switch cfg.preset {
	case "wurlitzer":
		mjbkBuildWurlitzer(cfg, rng, mp)
	case "chrome":
		mjbkBuildChrome(cfg, rng, mp)
	case "wallbox":
		mjbkBuildWallbox(cfg, rng, mp)
	case "cyberpunk":
		mjbkBuildCyberpunk(cfg, rng, mp)
	case "steampunk":
		mjbkBuildSteampunk(cfg, rng, mp)
	}

	// Ground cleanly at Y = 0 and rescale height if top detail overshot slightly.
	allSubmeshes := []*mjbkSubmesh{mp.wood, mp.chrome, mp.grille, mp.glass, mp.vinyl, mp.neonA, mp.neonB}
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			py := float64(p.Y)
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	if !math.IsInf(minY, 1) {
		spanY := maxY - minY
		scaleY := 1.0
		if spanY > 1e-6 && math.Abs(spanY-cfg.height) > 1e-4 {
			scaleY = cfg.height / spanY
		}
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * scaleY)
			}
		}
	}

	// Configure preset-tuned PBR materials.
	woodRough, woodMetal, woodCoat := float32(0.28), float32(0.04), float32(0.55)
	chromeRough, chromeMetal := float32(0.10), float32(0.96)
	grilleRough, grilleMetal := float32(0.72), float32(0.15)
	neonAEmissive := float32(2.4)
	neonBEmissive := float32(2.0)

	switch cfg.preset {
	case "chrome":
		woodRough, woodMetal, woodCoat = 0.20, 0.14, 0.72
		chromeRough, chromeMetal = 0.08, 0.98
	case "wallbox":
		woodRough, woodMetal, woodCoat = 0.16, 0.88, 0.35
		chromeRough, chromeMetal = 0.08, 0.98
	case "cyberpunk":
		woodRough, woodMetal, woodCoat = 0.42, 0.45, 0.18
		chromeRough, chromeMetal = 0.24, 0.88
		neonAEmissive = 3.0
		neonBEmissive = 2.8
	case "steampunk":
		woodRough, woodMetal, woodCoat = 0.34, 0.03, 0.42
		chromeRough, chromeMetal = 0.20, 0.92
		grilleRough, grilleMetal = 0.65, 0.35
		neonAEmissive = 2.6
		neonBEmissive = 1.9
	}

	woodMat := scenemodel.Material{
		Name: "jukebox_wood",
		BaseColor: math3d.Vec4{
			X: float32(cfg.woodColor[0]),
			Y: float32(cfg.woodColor[1]),
			Z: float32(cfg.woodColor[2]),
			W: 1.0,
		},
		Roughness:          woodRough,
		Metallic:           woodMetal,
		Clearcoat:          woodCoat,
		ClearcoatRoughness: 0.12,
	}
	chromeMat := scenemodel.Material{
		Name:        "jukebox_chrome",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.chromeColor[0]),
			Y: float32(cfg.chromeColor[1]),
			Z: float32(cfg.chromeColor[2]),
			W: 1.0,
		},
		Roughness: chromeRough,
		Metallic:  chromeMetal,
	}
	grilleMat := scenemodel.Material{
		Name: "jukebox_grille",
		BaseColor: math3d.Vec4{
			X: float32(cfg.grilleColor[0]),
			Y: float32(cfg.grilleColor[1]),
			Z: float32(cfg.grilleColor[2]),
			W: 1.0,
		},
		Roughness: grilleRough,
		Metallic:  grilleMetal,
	}
	glassMat := scenemodel.Material{
		Name:               "jukebox_glass",
		BaseColor:          math3d.Vec4{X: 0.78, Y: 0.86, Z: 0.92, W: 0.32},
		Roughness:          0.06,
		Metallic:           0.04,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.04,
		AlphaMode:          render3d.AlphaBlend,
	}
	vinylMat := scenemodel.Material{
		Name:               "jukebox_vinyl",
		BaseColor:          math3d.Vec4{X: 0.025, Y: 0.026, Z: 0.030, W: 1.0},
		Roughness:          0.16,
		Metallic:           0.08,
		Clearcoat:          0.65,
		ClearcoatRoughness: 0.10,
	}
	neonAMat := scenemodel.Material{
		Name: "jukebox_neon_a",
		BaseColor: math3d.Vec4{
			X: float32(cfg.neonAColor[0]),
			Y: float32(cfg.neonAColor[1]),
			Z: float32(cfg.neonAColor[2]),
			W: 1.0,
		},
		Roughness:          0.14,
		Metallic:           0.0,
		Clearcoat:          0.55,
		ClearcoatRoughness: 0.08,
		Emissive: math3d.Vec3{
			X: float32(cfg.neonAColor[0]) * neonAEmissive,
			Y: float32(cfg.neonAColor[1]) * neonAEmissive,
			Z: float32(cfg.neonAColor[2]) * neonAEmissive,
		},
	}
	neonBMat := scenemodel.Material{
		Name: "jukebox_neon_b",
		BaseColor: math3d.Vec4{
			X: float32(cfg.neonBColor[0]),
			Y: float32(cfg.neonBColor[1]),
			Z: float32(cfg.neonBColor[2]),
			W: 1.0,
		},
		Roughness:          0.16,
		Metallic:           0.0,
		Clearcoat:          0.45,
		ClearcoatRoughness: 0.10,
		Emissive: math3d.Vec3{
			X: float32(cfg.neonBColor[0]) * neonBEmissive,
			Y: float32(cfg.neonBColor[1]) * neonBEmissive,
			Z: float32(cfg.neonBColor[2]) * neonBEmissive,
		},
	}

	entries := []struct {
		sm  *mjbkSubmesh
		mat scenemodel.Material
	}{
		{mp.wood, woodMat},
		{mp.chrome, chromeMat},
		{mp.grille, grilleMat},
		{mp.glass, glassMat},
		{mp.vinyl, vinylMat},
		{mp.neonA, neonAMat},
		{mp.neonB, neonBMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jukebox_" + cfg.preset)
	if err := root.AddChild(node); err != nil {
		return nil, MeshJukeboxReport{}, fmt.Errorf("gen mesh jukebox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jukebox_" + cfg.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jukebox_" + cfg.preset,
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

	rep := MeshJukeboxReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Buttons:   cfg.buttons,
		Records:   cfg.records,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mjbkCleanVec3(bMin),
		BoundsMax: mjbkCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshJukeboxGLB generates a procedural jukebox prop and writes it atomically to outPath.
func WriteMeshJukeboxGLB(outPath string, opts MeshJukeboxOptions) (MeshJukeboxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshJukeboxReport{}, errors.New("gen mesh jukebox: output path is required")
	}

	built, rep, err := BuildMeshJukebox(opts)
	if err != nil {
		return MeshJukeboxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshJukeboxReport{}, fmt.Errorf("gen mesh jukebox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshJukeboxReport{}, fmt.Errorf("gen mesh jukebox: mkdir: %w", err)
	}
	if err := mjbkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshJukeboxReport{}, fmt.Errorf("gen mesh jukebox: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: 1946 Wurlitzer Neon-Arch Diner Jukebox
// -----------------------------------------------------------------------------

func mjbkBuildWurlitzer(cfg mjbkNormalizedOpts, rng *mjbkRNG, mp *mjbkParts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	tubeSegs := mjbkClampInt(segs/2, 6, 16)

	// Stepped base plinth and chrome kickplate bumper.
	plinthH := h * 0.065
	mp.wood.AddBox(0, plinthH*0.5, 0, w*0.98, plinthH, d*0.98)
	mp.chrome.AddBox(0, plinthH*0.42, d*0.495, w*0.94, plinthH*0.52, d*0.03)
	mp.chrome.AddBox(-w*0.495, plinthH*0.42, 0, w*0.02, plinthH*0.52, d*0.92)
	mp.chrome.AddBox(w*0.495, plinthH*0.42, 0, w*0.02, plinthH*0.52, d*0.92)

	// Main arched-top mahogany cabinet.
	archRx := w * 0.46
	archRy := h * 0.25
	ySpring := h - archRy - h*0.02
	mjbkAddArchedPrism(mp.wood, 0, plinthH, ySpring, archRx, archRy, -d*0.48, d*0.36, segs)

	// Side burlwood pilaster moldings.
	pilW := w * 0.08
	pilH := ySpring - plinthH
	for _, side := range []float64{-1, 1} {
		mp.wood.AddBox(side*(w*0.44), plinthH+pilH*0.5, d*0.37, pilW, pilH, d*0.14)
		mp.chrome.AddBox(side*(w*0.485), plinthH+pilH*0.5, d*0.38, w*0.018, pilH*0.96, d*0.05)
	}

	// Outer glowing amber neon bubble-tube pilaster arches.
	outerR := math.Min(w, h) * 0.028
	zNeonOuter := d * 0.435
	archOuterRx := w * 0.445
	archOuterRy := h * 0.245
	for _, side := range []float64{-1, 1} {
		px := side * archOuterRx
		mp.neonA.AddCylinderY(px, plinthH+h*0.02, ySpring, zNeonOuter, outerR, outerR, tubeSegs, true, true)
		// Chrome collar bands along the bubble pilasters.
		ringCount := 6
		phase := rng.RangeFloat(-0.008, 0.008) * h
		for i := 0; i < ringCount; i++ {
			t := (float64(i) + 0.5) / float64(ringCount)
			ry := plinthH + h*0.03 + t*(ySpring-plinthH-h*0.05) + phase
			mp.chrome.AddCylinderY(px, ry-outerR*0.35, ry+outerR*0.35, zNeonOuter, outerR*1.28, outerR*1.28, tubeSegs, true, true)
		}
	}
	mjbkAddTorusArcXY(mp.neonA, 0, ySpring, zNeonOuter, archOuterRx, archOuterRy, outerR, 0, math.Pi, segs, tubeSegs)
	// Crown chrome keystone & arch collar ribs.
	for i := 1; i < 6; i++ {
		ang := math.Pi * float64(i) / 6.0
		cx := math.Cos(ang) * archOuterRx
		cy := ySpring + math.Sin(ang)*archOuterRy
		mp.chrome.AddBox(cx, cy, zNeonOuter, outerR*2.5, outerR*1.4, outerR*2.5)
	}

	// Inner glowing crimson neon arch framing turntable & speaker.
	innerR := outerR * 0.72
	zNeonInner := d * 0.415
	archInnerRx := w * 0.355
	archInnerRy := h * 0.195
	for _, side := range []float64{-1, 1} {
		px := side * archInnerRx
		mp.neonB.AddCylinderY(px, plinthH+h*0.04, ySpring, zNeonInner, innerR, innerR, tubeSegs, true, true)
	}
	mjbkAddTorusArcXY(mp.neonB, 0, ySpring, zNeonInner, archInnerRx, archInnerRy, innerR, 0, math.Pi, segs, tubeSegs)

	// Recessed upper turntable display alcove + glass window.
	ttY0 := h * 0.62
	ttY1 := ySpring + archInnerRy*0.72
	ttW := w * 0.58
	ttH := ttY1 - ttY0
	// Dark interior backing.
	mp.grille.AddBox(0, (ttY0+ttY1)*0.5, d*0.26, ttW, ttH, d*0.03)
	// Turntable deck shelf.
	mp.chrome.AddBox(0, ttY0+h*0.015, d*0.33, ttW*0.96, h*0.025, d*0.16)
	// Spinning vinyl platter and tonearm.
	platR := math.Min(ttW*0.30, d*0.14)
	platY := ttY0 + h*0.032
	mp.vinyl.AddCylinderY(-ttW*0.08, platY, platY+h*0.012, d*0.33, platR, platR, segs, true, true)
	mp.neonA.AddCylinderY(-ttW*0.08, platY+h*0.012, platY+h*0.014, d*0.33, platR*0.32, platR*0.32, tubeSegs, false, true)
	mp.chrome.AddCylinderY(-ttW*0.08, platY+h*0.012, platY+h*0.032, d*0.33, platR*0.05, platR*0.04, 8, false, true)
	// Tonearm pivot & arm.
	armPivotX := ttW * 0.30
	armYaw := rng.RangeFloat(-0.18, 0.12)
	mp.chrome.AddCylinderY(armPivotX, platY, platY+h*0.04, d*0.31, platR*0.12, platR*0.10, 10, true, true)
	mp.chrome.AddBox(armPivotX-platR*0.55, platY+h*0.034, d*0.32+armYaw*platR*0.3, platR*1.05, h*0.008, d*0.016)

	// Stacked visible vinyl record carousel behind/beside turntable.
	recW := ttW * 0.72
	recR := math.Min(ttH*0.26, d*0.09)
	recThick := math.Min(recW/float64(cfg.records)*0.45, 0.008)
	for i := 0; i < cfg.records; i++ {
		t := 0.5
		if cfg.records > 1 {
			t = float64(i) / float64(cfg.records-1)
		}
		rx := -recW*0.45 + t*recW*0.90
		ry := ttY0 + ttH*0.58 + rng.RangeFloat(-0.004, 0.004)*h
		mp.vinyl.AddCylinderX(rx-recThick*0.5, rx+recThick*0.5, ry, d*0.30, recR, recR, tubeSegs, true, true)
	}
	// Curved/flat display glass pane covering the turntable window.
	mp.glass.AddBox(0, (ttY0+ttY1)*0.5, d*0.405, ttW*0.98, ttH*0.94, d*0.012)

	// Backlit title-strip window across mid-chest.
	titleY := h * 0.545
	titleH := h * 0.085
	titleW := w * 0.62
	mp.chrome.AddBox(0, titleY, d*0.395, titleW+w*0.04, titleH+h*0.02, d*0.04)
	mp.neonB.AddBox(0, titleY, d*0.412, titleW, titleH, d*0.015)
	// Vertical chrome mullions dividing title strips.
	for i := -2; i <= 2; i++ {
		mx := float64(i) * (titleW * 0.22)
		mp.chrome.AddBox(mx, titleY, d*0.422, w*0.012, titleH*0.98, d*0.012)
	}

	// Push-button bank and coin slot deck.
	deckY := h * 0.455
	deckW := w * 0.64
	mp.chrome.AddBox(0, deckY, d*0.41, deckW, h*0.052, d*0.08)
	mjbkAddButtonBank(mp.chrome, mp.neonA, -deckW*0.40, deckW*0.24, deckY+h*0.005, d*0.455, cfg.buttons, h*0.016, d*0.022)
	// Coin slot plate & return cup on right side of deck.
	coinX := deckW * 0.37
	mp.chrome.AddBox(coinX, deckY+h*0.004, d*0.455, w*0.075, h*0.048, d*0.022)
	mp.grille.AddBox(coinX, deckY+h*0.010, d*0.467, w*0.012, h*0.024, d*0.008)

	// Lower central speaker grille with mirror-chrome ribs.
	spkY0 := plinthH + h*0.03
	spkY1 := deckY - h*0.045
	spkW := w * 0.56
	spkH := spkY1 - spkY0
	spkCY := (spkY0 + spkY1) * 0.5
	mp.grille.AddBox(0, spkCY, d*0.365, spkW, spkH, d*0.03)
	mp.chrome.AddBox(0, spkY0, d*0.39, spkW+w*0.04, h*0.02, d*0.04)
	mp.chrome.AddBox(0, spkY1, d*0.39, spkW+w*0.04, h*0.02, d*0.04)

	ribCount := 7
	for i := 0; i < ribCount; i++ {
		t := float64(i)/float64(ribCount-1) - 0.5
		rx := t * spkW * 0.86
		ribH := spkH * (0.96 - math.Abs(t)*0.16)
		mp.chrome.AddCylinderY(rx, spkCY-ribH*0.5, spkCY+ribH*0.5, d*0.395, w*0.012, w*0.012, 8, true, true)
	}
	// Central chrome medallion on grille.
	mp.chrome.AddCylinderZ(0, spkCY+spkH*0.05, d*0.385, d*0.415, spkW*0.14, spkW*0.11, segs, true, true)
	mp.neonA.AddCylinderZ(0, spkCY+spkH*0.05, d*0.412, d*0.422, spkW*0.07, spkW*0.07, tubeSegs, false, true)
}

// -----------------------------------------------------------------------------
// Preset 2: 1950s Chrome-Winged Seeburg Visible-Record Jukebox
// -----------------------------------------------------------------------------

func mjbkBuildChrome(cfg mjbkNormalizedOpts, rng *mjbkRNG, mp *mjbkParts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	tubeSegs := mjbkClampInt(segs/2, 6, 16)

	// Heavy wrap-around chrome bumper base.
	baseH := h * 0.08
	mp.grille.AddBox(0, baseH*0.25, 0, w*0.92, baseH*0.5, d*0.92)
	mp.chrome.AddBox(0, baseH*0.65, d*0.02, w*0.98, baseH*0.72, d*0.96)

	// Lower turquoise lacquered cabinet.
	lowY0 := baseH
	lowY1 := h * 0.56
	lowH := lowY1 - lowY0
	mp.wood.AddBox(0, (lowY0+lowY1)*0.5, -d*0.02, w*0.90, lowH, d*0.86)

	// Swept 1950s chrome tailfin side wings & teal accent strips.
	for _, side := range []float64{-1, 1} {
		fx := side * w * 0.48
		mp.chrome.AddBox(fx, lowY0+lowH*0.55, d*0.06, w*0.055, lowH*0.92, d*0.78)
		mp.chrome.AddBox(side*w*0.505, lowY1+h*0.05, d*0.12, w*0.032, h*0.18, d*0.52)
		mp.neonA.AddBox(side*w*0.465, lowY0+lowH*0.52, d*0.44, w*0.026, lowH*0.82, d*0.03)
	}

	// Lower wide speaker grille with horizontal chrome speed-bars.
	spkW := w * 0.74
	spkH := lowH * 0.72
	spkY := lowY0 + lowH*0.46
	mp.grille.AddBox(0, spkY, d*0.415, spkW, spkH, d*0.03)
	for i := 0; i < 6; i++ {
		t := float64(i)/5.0 - 0.5
		by := spkY + t*spkH*0.82
		mp.chrome.AddBox(0, by, d*0.435, spkW*0.98, h*0.012, d*0.025)
	}
	// Center chrome V-crest medallion.
	mp.chrome.AddCylinderZ(0, spkY+spkH*0.12, d*0.42, d*0.46, w*0.08, w*0.055, segs, true, true)
	mp.neonA.AddCylinderZ(0, spkY+spkH*0.12, d*0.455, d*0.468, w*0.04, w*0.04, tubeSegs, false, true)

	// Cantilevered mid-deck with backlit song-title strips & push-button console.
	deckY := lowY1 + h*0.035
	mp.chrome.AddBox(0, deckY, d*0.12, w*0.96, h*0.075, d*0.92)
	// Angled title-strip lightbox.
	titleY := deckY + h*0.048
	mp.neonB.AddBox(-w*0.10, titleY, d*0.46, w*0.56, h*0.052, d*0.08)
	mp.chrome.AddBox(-w*0.10, titleY, d*0.505, w*0.58, h*0.01, d*0.015)
	// Push-button row + coin slot.
	mjbkAddButtonBank(mp.chrome, mp.neonA, -w*0.36, w*0.16, deckY-h*0.005, d*0.585, cfg.buttons, h*0.015, d*0.024)
	mp.chrome.AddBox(w*0.32, deckY+h*0.02, d*0.52, w*0.14, h*0.075, d*0.10)
	mp.grille.AddBox(w*0.32, deckY+h*0.025, d*0.572, w*0.015, h*0.028, d*0.01)

	// Upper rear turquoise hood & glowing teal backdrop.
	domeY0 := deckY + h*0.04
	domeH := h - domeY0
	mp.wood.AddBox(0, domeY0+domeH*0.44, -d*0.24, w*0.88, domeH*0.86, d*0.40)
	mp.neonA.AddBox(0, domeY0+domeH*0.45, -d*0.03, w*0.76, domeH*0.66, d*0.02)

	// Visible horizontal carousel of vinyl records inside the showcase dome.
	railY := domeY0 + domeH*0.22
	mp.chrome.AddCylinderX(-w*0.38, w*0.38, railY, d*0.14, h*0.014, h*0.014, tubeSegs, true, true)
	recR := math.Min(domeH*0.30, d*0.20)
	recSpan := w * 0.68
	recThick := math.Min(recSpan/float64(cfg.records)*0.42, 0.009)
	activeIdx := rng.Intn(cfg.records)
	for i := 0; i < cfg.records; i++ {
		t := 0.5
		if cfg.records > 1 {
			t = float64(i) / float64(cfg.records-1)
		}
		rx := -recSpan*0.5 + t*recSpan
		lift := 0.0
		if i == activeIdx {
			lift = domeH * 0.14
		}
		ry := railY + recR*0.82 + lift
		mp.vinyl.AddCylinderX(rx-recThick*0.5, rx+recThick*0.5, ry, d*0.16, recR, recR, tubeSegs, true, true)
		mp.neonB.AddCylinderX(rx-recThick*0.62, rx+recThick*0.62, ry, d*0.16, recR*0.30, recR*0.30, 8, true, true)
	}

	// Curved glass showcase dome + chrome structural ribs.
	domeRx := w * 0.44
	domeRy := domeH * 0.96
	domeRz := d * 0.42
	mjbkAddFrontGlassDome(mp.glass, 0, domeY0, d*0.02, domeRx, domeRy, domeRz, segs, mjbkClampInt(segs/2, 6, 16))
	// Chrome arch ribs framing the glass dome.
	for _, zOff := range []float64{0.02, 0.22} {
		scale := math.Sqrt(math.Max(0.25, 1.0-(zOff/0.44)*(zOff/0.44)))
		mjbkAddTorusArcXY(mp.chrome, 0, domeY0, d*zOff, domeRx*scale, domeRy*scale, w*0.018, 0, math.Pi, segs, 8)
	}
	// Top chrome crest bar.
	mp.chrome.AddBox(0, domeY0+domeRy*0.97, -d*0.08, w*0.60, h*0.028, d*0.16)
}

// -----------------------------------------------------------------------------
// Preset 3: 1950s Diner Booth Tabletop Wallbox Selector
// -----------------------------------------------------------------------------

func mjbkBuildWallbox(cfg mjbkNormalizedOpts, rng *mjbkRNG, mp *mjbkParts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	tubeSegs := mjbkClampInt(segs/2, 6, 16)

	// Rubberized tabletop base pad.
	baseH := h * 0.06
	mp.grille.AddBox(0, baseH*0.5, 0, w*0.94, baseH, d*0.94)

	// Compact arched die-cast polished-chrome housing.
	archRx := w * 0.47
	archRy := h * 0.22
	ySpring := h - archRy - h*0.02
	mjbkAddArchedPrism(mp.wood, 0, baseH, ySpring, archRx, archRy, -d*0.46, d*0.36, segs)

	// Art-Deco vertical chrome crown ribs & perimeter bezel.
	for i := -3; i <= 3; i++ {
		rx := float64(i) * w * 0.105
		topY := ySpring + archRy*math.Sqrt(math.Max(0, 1.0-(rx/archRx)*(rx/archRx)))
		mp.chrome.AddBox(rx, topY-h*0.02, d*0.38, w*0.024, h*0.06, d*0.08)
	}
	mjbkAddTorusArcXY(mp.chrome, 0, ySpring, d*0.38, archRx*0.96, archRy*0.94, w*0.024, 0, math.Pi, segs, 8)

	// Top coin chute housing & illuminated red jewel indicators.
	coinY := ySpring + archRy*0.42
	mp.chrome.AddBox(0, coinY, d*0.42, w*0.36, h*0.09, d*0.12)
	for _, ox := range []float64{-w * 0.09, 0, w * 0.09} {
		mp.grille.AddBox(ox, coinY+h*0.01, d*0.482, w*0.018, h*0.042, d*0.012)
	}
	for _, side := range []float64{-1, 1} {
		mp.neonA.AddSphere(side*w*0.28, coinY, d*0.41, w*0.032, h*0.032, d*0.038, tubeSegs, 8)
	}

	// Recessed backlit flip-page song-title window.
	winY0 := h * 0.34
	winY1 := ySpring + archRy*0.12
	winH := winY1 - winY0
	winW := w * 0.74
	winCY := (winY0 + winY1) * 0.5
	mp.chrome.AddBox(0, winCY, d*0.38, winW+w*0.07, winH+h*0.05, d*0.06)
	mp.neonB.AddBox(0, winCY, d*0.405, winW, winH, d*0.02)

	// Flip-page title card divider leaves inside window.
	pageCount := cfg.records
	pageSpan := winW * 0.84
	for i := 0; i < pageCount; i++ {
		t := 0.5
		if pageCount > 1 {
			t = float64(i) / float64(pageCount-1)
		}
		px := -pageSpan*0.5 + t*pageSpan
		jitter := rng.RangeFloat(-0.01, 0.01) * w
		mp.vinyl.AddBox(px+jitter, winCY, d*0.425, w*0.012, winH*0.88, d*0.03)
	}
	// Front protective glass pane.
	mp.glass.AddBox(0, winCY, d*0.445, winW*0.98, winH*0.96, d*0.012)

	// Lower angled push-button selection deck.
	deckY := baseH + h*0.13
	mp.chrome.AddBox(0, deckY, d*0.40, w*0.84, h*0.20, d*0.16)
	mjbkAddButtonBank(mp.chrome, mp.neonA, -w*0.34, w*0.34, deckY+h*0.01, d*0.485, cfg.buttons, h*0.024, d*0.035)

	// Side chrome page-flipper levers.
	for _, side := range []float64{-1, 1} {
		mp.chrome.AddCylinderX(side*w*0.46, side*w*0.53, winCY, d*0.10, h*0.032, h*0.024, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Cyberpunk Holographic Synth-Jukebox Terminal
// -----------------------------------------------------------------------------

func mjbkBuildCyberpunk(cfg mjbkNormalizedOpts, rng *mjbkRNG, mp *mjbkParts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	tubeSegs := mjbkClampInt(segs/2, 6, 16)

	// Heavy armored pedestal base.
	baseH := h * 0.08
	mp.wood.AddBox(0, baseH*0.5, 0, w*0.96, baseH, d*0.94)
	mp.chrome.AddBox(0, baseH*0.5, d*0.47, w*0.88, baseH*0.55, d*0.04)

	// Main monolithic dark armored chassis.
	bodyY0 := baseH
	bodyY1 := h * 0.92
	bodyH := bodyY1 - bodyY0
	mp.wood.AddBox(0, (bodyY0+bodyY1)*0.5, -d*0.06, w*0.80, bodyH, d*0.72)

	// Side titanium armor fins with vertical neon-magenta edge strips.
	for _, side := range []float64{-1, 1} {
		mp.chrome.AddBox(side*w*0.44, bodyY0+bodyH*0.48, d*0.02, w*0.09, bodyH*0.94, d*0.64)
		mp.neonA.AddBox(side*w*0.46, bodyY0+bodyH*0.48, d*0.35, w*0.022, bodyH*0.88, d*0.03)
		// Angled shoulder wing at top.
		mp.chrome.AddBox(side*w*0.46, bodyY1+h*0.02, d*0.04, w*0.08, h*0.12, d*0.56)
	}

	// Overhead holographic projector canopy.
	mp.wood.AddBox(0, h-h*0.04, d*0.06, w*0.92, h*0.08, d*0.88)
	mp.neonB.AddBox(0, h-h*0.082, d*0.36, w*0.72, h*0.015, d*0.04)

	// Dual stacked lower subwoofer enclosures with glowing neon-magenta rings.
	subR := math.Min(w*0.19, h*0.115)
	for _, fy := range []float64{0.20, 0.36} {
		sy := h * fy
		mp.grille.AddCylinderZ(0, sy, d*0.28, d*0.33, subR*0.92, subR*0.62, segs, true, true)
		mp.vinyl.AddCylinderZ(0, sy, d*0.32, d*0.35, subR*0.30, subR*0.26, tubeSegs, false, true)
		mjbkAddTorusArcXY(mp.neonA, 0, sy, d*0.335, subR*1.02, subR*1.02, subR*0.09, 0, 2*math.Pi, segs, 8)
		mjbkAddTorusArcXY(mp.chrome, 0, sy, d*0.325, subR*1.16, subR*1.16, subR*0.07, 0, 2*math.Pi, segs, 8)
	}

	// Cantilevered cyber-console touch deck with glowing buttons.
	deckY := h * 0.49
	mp.chrome.AddBox(0, deckY, d*0.22, w*0.84, h*0.055, d*0.56)
	mjbkAddButtonBank(mp.neonB, mp.chrome, -w*0.34, w*0.22, deckY+h*0.03, d*0.44, cfg.buttons, h*0.014, d*0.030)
	// Credit-chip reader slot on right.
	mp.wood.AddBox(w*0.32, deckY+h*0.032, d*0.42, w*0.10, h*0.025, d*0.09)
	mp.neonA.AddBox(w*0.32, deckY+h*0.045, d*0.42, w*0.06, h*0.008, d*0.014)

	// Upper holographic bay with floating cyan equalizer light bars & disc ring.
	bayY0 := h * 0.55
	bayY1 := h * 0.89
	bayH := bayY1 - bayY0
	bayW := w * 0.70
	bayCY := (bayY0 + bayY1) * 0.5
	mp.grille.AddBox(0, bayCY, d*0.26, bayW, bayH, d*0.03)

	// Floating equalizer light bars (count = cfg.records).
	barSpan := bayW * 0.84
	barW := math.Min(barSpan/float64(cfg.records)*0.62, w*0.055)
	for i := 0; i < cfg.records; i++ {
		t := 0.5
		if cfg.records > 1 {
			t = float64(i) / float64(cfg.records-1)
		}
		bx := -barSpan*0.5 + t*barSpan
		level := 0.28 + 0.62*rng.Float64()
		barH := bayH * 0.78 * level
		mp.neonB.AddBox(bx, bayY0+h*0.03+barH*0.5, d*0.34, barW, barH, d*0.03)
		// Peak cap segment in neonA.
		mp.neonA.AddBox(bx, bayY0+h*0.04+barH+h*0.012, d*0.345, barW*1.04, h*0.014, d*0.032)
	}
	// Floating holographic turntable ring in center of bay.
	holoR := math.Min(bayW, bayH) * 0.28
	mjbkAddTorusArcXY(mp.neonA, 0, bayCY+bayH*0.08, d*0.39, holoR, holoR, w*0.012, 0, 2*math.Pi, segs, 8)
	// Front holographic glass viewport.
	mp.glass.AddBox(0, bayCY, d*0.43, bayW*1.02, bayH*0.96, d*0.014)
}

// -----------------------------------------------------------------------------
// Preset 5: Steampunk Brass Phonograph-Horn Jukebox
// -----------------------------------------------------------------------------

func mjbkBuildSteampunk(cfg mjbkNormalizedOpts, rng *mjbkRNG, mp *mjbkParts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	tubeSegs := mjbkClampInt(segs/2, 6, 16)

	// Carved mahogany cabinet occupies lower 68% of total height; twin brass horns rise to 100%.
	cabH := h * 0.68
	plinthH := cabH * 0.10
	mp.wood.AddBox(0, plinthH*0.5, 0, w*0.96, plinthH, d*0.96)
	mp.chrome.AddBox(0, plinthH, 0, w*0.98, plinthH*0.18, d*0.98)

	// Main mahogany body.
	bodyY0 := plinthH
	bodyY1 := cabH - cabH*0.06
	bodyH := bodyY1 - bodyY0
	mp.wood.AddBox(0, (bodyY0+bodyY1)*0.5, 0, w*0.86, bodyH, d*0.86)
	// Stepped mahogany cornice crown + brass trim band.
	mp.wood.AddBox(0, cabH-cabH*0.03, 0, w*0.94, cabH*0.06, d*0.94)
	mp.chrome.AddBox(0, bodyY1, 0, w*0.90, cabH*0.025, d*0.90)

	// Ornate brass corner columns & rivets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.chrome.AddCylinderY(sx*w*0.44, bodyY0, bodyY1, sz*d*0.44, w*0.026, w*0.026, 10, true, true)
		}
	}

	// Lower acoustic grille with brass lattice ribs.
	spkY0 := bodyY0 + bodyH*0.05
	spkY1 := bodyY0 + bodyH*0.42
	spkH := spkY1 - spkY0
	spkW := w * 0.64
	spkCY := (spkY0 + spkY1) * 0.5
	mp.grille.AddBox(0, spkCY, d*0.425, spkW, spkH, d*0.03)
	mp.chrome.AddBox(0, spkY0, d*0.44, spkW+w*0.04, h*0.016, d*0.04)
	mp.chrome.AddBox(0, spkY1, d*0.44, spkW+w*0.04, h*0.016, d*0.04)
	for i := -2; i <= 2; i++ {
		mp.chrome.AddBox(float64(i)*spkW*0.20, spkCY, d*0.445, w*0.016, spkH, d*0.02)
	}

	// Mechanical brass key ledge & coin funnel.
	ledgeY := spkY1 + bodyH*0.07
	mp.wood.AddBox(0, ledgeY, d*0.46, w*0.82, h*0.04, d*0.14)
	mjbkAddButtonBank(mp.chrome, mp.neonB, -w*0.32, w*0.22, ledgeY+h*0.022, d*0.50, cfg.buttons, h*0.016, d*0.028)
	// Brass coin funnel on right.
	mp.chrome.AddCylinderY(w*0.32, ledgeY+h*0.01, ledgeY+h*0.065, d*0.49, w*0.016, w*0.042, tubeSegs, true, true)

	// Exposed clockwork gear & vinyl cylinder bay on upper front.
	bayY0 := ledgeY + h*0.045
	bayY1 := bodyY1 - bodyH*0.04
	bayH := bayY1 - bayY0
	bayW := w * 0.68
	bayCY := (bayY0 + bayY1) * 0.5
	mp.grille.AddBox(0, bayCY, d*0.36, bayW, bayH, d*0.03)

	// Exposed brass gears (count driven by cfg.records).
	gearCount := mjbkClampInt(cfg.records, 2, 12)
	for i := 0; i < gearCount; i++ {
		t := float64(i) / float64(gearCount)
		gx := -bayW*0.34 + (t+0.08)*bayW*0.68
		gy := bayY0 + bayH*(0.28+0.44*math.Mod(float64(i)*0.6180339, 1.0))
		gr := math.Min(bayW, bayH) * (0.14 + 0.08*rng.Float64())
		teeth := 10 + (i%3)*2
		mjbkAddGearZ(mp.chrome, gx, gy, d*0.385, d*0.415, gr*0.72, gr, teeth, rng.RangeFloat(0, math.Pi))
		mp.vinyl.AddCylinderZ(gx, gy, d*0.41, d*0.425, gr*0.22, gr*0.22, 8, false, true)
	}
	// Rotating vinyl music drum at center of clockwork bay.
	mp.vinyl.AddCylinderX(-bayW*0.24, bayW*0.24, bayCY-bayH*0.18, d*0.40, bayH*0.14, bayH*0.14, tubeSegs, true, true)
	// Backlit amber tempo gauge dial.
	dialR := math.Min(bayW, bayH) * 0.15
	mp.chrome.AddCylinderZ(bayW*0.30, bayY1-dialR*1.2, d*0.38, d*0.425, dialR*1.12, dialR*1.08, segs, true, true)
	mp.neonB.AddCylinderZ(bayW*0.30, bayY1-dialR*1.2, d*0.422, d*0.430, dialR*0.92, dialR*0.92, tubeSegs, false, true)
	// Front glass inspection window.
	mp.glass.AddBox(0, bayCY, d*0.445, bayW*0.98, bayH*0.94, d*0.012)

	// Glowing Edison vacuum tubes along the top deck shelf.
	tubeCount := 4
	tubeR := w * 0.032
	tubeH := h * 0.09
	for i := 0; i < tubeCount; i++ {
		t := float64(i)/float64(tubeCount-1) - 0.5
		tx := t * w * 0.56
		mp.chrome.AddCylinderY(tx, cabH, cabH+tubeH*0.26, d*0.28, tubeR*1.15, tubeR*1.05, tubeSegs, true, true)
		mp.neonA.AddCylinderY(tx, cabH+tubeH*0.26, cabH+tubeH*0.78, d*0.28, tubeR*0.35, tubeR*0.22, 8, false, true)
		mp.glass.AddCylinderY(tx, cabH+tubeH*0.24, cabH+tubeH*0.86, d*0.28, tubeR, tubeR*0.92, tubeSegs, false, false)
		mp.glass.AddSphere(tx, cabH+tubeH*0.86, d*0.28, tubeR*0.92, tubeR*0.92, tubeR*0.92, tubeSegs, 8)
	}

	// Twin flared brass phonograph horns rising from the crown.
	hornLen := h - cabH
	rThroat := w * 0.038
	rMouth := math.Min(w*0.24, hornLen*0.46)
	for _, side := range []float64{-1, 1} {
		// Brass acoustic elbow pedestal.
		mp.chrome.AddCylinderY(side*w*0.15, cabH, cabH+hornLen*0.22, -d*0.05, rThroat*1.45, rThroat*1.15, tubeSegs, true, true)
		mjbkAddFlaredHorn(mp.chrome, side*w*0.15, cabH+hornLen*0.20, -d*0.05,
			side*0.42, 0.76, 0.50, hornLen*0.92, rThroat, rMouth, 12, segs)
	}
}

// -----------------------------------------------------------------------------
// Shared Geometry Primitives (mjbk*)
// -----------------------------------------------------------------------------

type mjbkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mjbkSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mjbkNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mjbkSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mjbkSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mjbkSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	a := m.AddVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := m.AddVertex(x1, y0, z1, 0, 0, 1, 1, 0)
	c := m.AddVertex(x1, y1, z1, 0, 0, 1, 1, 1)
	d := m.AddVertex(x0, y1, z1, 0, 0, 1, 0, 1)
	m.AddQuad(a, b, c, d)

	// -Z back
	a = m.AddVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = m.AddVertex(x0, y0, z0, 0, 0, -1, 1, 0)
	c = m.AddVertex(x0, y1, z0, 0, 0, -1, 1, 1)
	d = m.AddVertex(x1, y1, z0, 0, 0, -1, 0, 1)
	m.AddQuad(a, b, c, d)

	// +X right
	a = m.AddVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = m.AddVertex(x1, y0, z0, 1, 0, 0, 1, 0)
	c = m.AddVertex(x1, y1, z0, 1, 0, 0, 1, 1)
	d = m.AddVertex(x1, y1, z1, 1, 0, 0, 0, 1)
	m.AddQuad(a, b, c, d)

	// -X left
	a = m.AddVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = m.AddVertex(x0, y0, z1, -1, 0, 0, 1, 0)
	c = m.AddVertex(x0, y1, z1, -1, 0, 0, 1, 1)
	d = m.AddVertex(x0, y1, z0, -1, 0, 0, 0, 1)
	m.AddQuad(a, b, c, d)

	// +Y top
	a = m.AddVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = m.AddVertex(x1, y1, z1, 0, 1, 0, 1, 0)
	c = m.AddVertex(x1, y1, z0, 0, 1, 0, 1, 1)
	d = m.AddVertex(x0, y1, z0, 0, 1, 0, 0, 1)
	m.AddQuad(a, b, c, d)

	// -Y bottom
	a = m.AddVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = m.AddVertex(x1, y0, z0, 0, -1, 0, 1, 0)
	c = m.AddVertex(x1, y0, z1, 0, -1, 0, 1, 1)
	d = m.AddVertex(x0, y0, z1, 0, -1, 0, 0, 1)
	m.AddQuad(a, b, c, d)
}

func (m *mjbkSubmesh) AddCylinderY(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := rBot - rTop
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mjbkNormalize3(ca*dy, dr, sa*dy)
		m.AddVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		m.AddVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.AddQuad(i0, i0+1, i0+3, i0+2)
	}
	if capTop && rTop > 1e-9 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i+1), ring+uint32(i))
		}
	}
	if capBot && rBot > 1e-9 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

func (m *mjbkSubmesh) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dz := z1 - z0
	dr := r0 - r1
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mjbkNormalize3(ca*dz, sa*dz, dr)
		m.AddVertex(cx+ca*r0, cy+sa*r0, z0, nx, ny, nz, u, 0)
		m.AddVertex(cx+ca*r1, cy+sa*r1, z1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.AddQuad(i0, i0+2, i0+3, i0+1)
	}
	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+ca*r1, cy+sa*r1, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i), ring+uint32(i+1))
		}
	}
	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(cx+ca*r0, cy+sa*r0, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i+1), ring+uint32(i))
		}
	}
}

func (m *mjbkSubmesh) AddCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx := x1 - x0
	dr := r0 - r1
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mjbkNormalize3(dr, ca*dx, sa*dx)
		m.AddVertex(x0, cy+ca*r0, cz+sa*r0, nx, ny, nz, u, 0)
		m.AddVertex(x1, cy+ca*r1, cz+sa*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		m.AddQuad(i0, i0+2, i0+3, i0+1)
	}
	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(x1, cy+ca*r1, cz+sa*r1, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i), ring+uint32(i+1))
		}
	}
	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.AddVertex(x0, cy+ca*r0, cz+sa*r0, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring+uint32(i+1), ring+uint32(i))
		}
	}
}

func (m *mjbkSubmesh) AddSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 4 {
		segsU = 4
	}
	if segsV < 3 {
		segsV = 3
	}
	base := uint32(len(m.positions))
	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.AddVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segsU + 1)
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			i0 := base + uint32(j)*stride + uint32(i)
			m.AddQuad(i0, i0+1, i0+stride+1, i0+stride)
		}
	}
}

// mjbkAddArchedPrism builds a closed extruded prism with flat base, vertical sides, and an elliptical arch crown.
func mjbkAddArchedPrism(m *mjbkSubmesh, cx, yBase, ySpring, archRx, archRy, z0, z1 float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	// Profile points around perimeter in counter-clockwise order in XY plane.
	type pt2 struct{ x, y float64 }
	pts := make([]pt2, 0, segs+3)
	pts = append(pts, pt2{cx - archRx, yBase})
	pts = append(pts, pt2{cx + archRx, yBase})
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		pts = append(pts, pt2{cx + math.Cos(ang)*archRx, ySpring + math.Sin(ang)*archRy})
	}

	n := len(pts)
	// Front (+Z) cap fan around center.
	midY := (yBase + ySpring + archRy*0.5) * 0.5
	fCenter := m.AddVertex(cx, midY, z1, 0, 0, 1, 0.5, 0.5)
	fStart := uint32(len(m.positions))
	for _, p := range pts {
		u := (p.x - (cx - archRx)) / (2 * archRx)
		v := (p.y - yBase) / (ySpring + archRy - yBase)
		m.AddVertex(p.x, p.y, z1, 0, 0, 1, u, v)
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		m.AddTri(fCenter, fStart+uint32(i), fStart+uint32(next))
	}

	// Back (-Z) cap fan.
	bCenter := m.AddVertex(cx, midY, z0, 0, 0, -1, 0.5, 0.5)
	bStart := uint32(len(m.positions))
	for _, p := range pts {
		u := 1.0 - (p.x-(cx-archRx))/(2*archRx)
		v := (p.y - yBase) / (ySpring + archRy - yBase)
		m.AddVertex(p.x, p.y, z0, 0, 0, -1, u, v)
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		m.AddTri(bCenter, bStart+uint32(next), bStart+uint32(i))
	}

	// Side perimeter strip.
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		ex, ey := p1.x-p0.x, p1.y-p0.y
		// Outward normal for CCW profile in XY is (ey, -ex, 0).
		nx, ny, nz := mjbkNormalize3(ey, -ex, 0)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		v0 := m.AddVertex(p0.x, p0.y, z1, nx, ny, nz, u0, 1)
		v1 := m.AddVertex(p1.x, p1.y, z1, nx, ny, nz, u1, 1)
		v2 := m.AddVertex(p1.x, p1.y, z0, nx, ny, nz, u1, 0)
		v3 := m.AddVertex(p0.x, p0.y, z0, nx, ny, nz, u0, 0)
		m.AddQuad(v0, v3, v2, v1)
	}
}

// mjbkAddTorusArcXY adds a tubular arch or closed ring in the XY plane centered at (cx, cy, cz).
func mjbkAddTorusArcXY(m *mjbkSubmesh, cx, cy, cz, majorRx, majorRy, minorR, a0, a1 float64, arcSegs, tubeSegs int) {
	if arcSegs < 4 {
		arcSegs = 4
	}
	if tubeSegs < 4 {
		tubeSegs = 4
	}
	base := uint32(len(m.positions))
	for i := 0; i <= arcSegs; i++ {
		u := float64(i) / float64(arcSegs)
		ang := a0 + u*(a1-a0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + ca*majorRx
		py := cy + sa*majorRy
		// Outward radial direction in XY plane.
		rx, ry, _ := mjbkNormalize3(ca*majorRy, sa*majorRx, 0)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := rx * cp
			ny := ry * cp
			nz := sp
			m.AddVertex(px+nx*minorR, py+ny*minorR, cz+nz*minorR, nx, ny, nz, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			m.AddQuad(i0, i0+stride, i0+stride+1, i0+1)
		}
	}
}

// mjbkAddFrontGlassDome builds a curved front-facing quarter-ellipsoid showcase dome.
func mjbkAddFrontGlassDome(m *mjbkSubmesh, cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	base := uint32(len(m.positions))
	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV)
		// Latitude from front-equator (0) to arch-crown (pi/2).
		elev := v * (math.Pi * 0.5)
		ce, se := math.Cos(elev), math.Sin(elev)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			// Azimuth from right (+X, 0) through front (+Z, pi/2) to left (-X, pi).
			az := u * math.Pi
			ca, sa := math.Cos(az), math.Sin(az)
			nx := ce * ca
			ny := se
			nz := ce * sa
			m.AddVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segsU + 1)
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			i0 := base + uint32(j)*stride + uint32(i)
			m.AddQuad(i0, i0+stride, i0+stride+1, i0+1)
		}
	}
}

// mjbkAddButtonBank places a neat two-row grid of push-buttons along the X span [x0, x1].
func mjbkAddButtonBank(primary, accent *mjbkSubmesh, x0, x1, cy, cz float64, count int, keyH, keyD float64) {
	if count <= 0 {
		return
	}
	cols := (count + 1) / 2
	span := x1 - x0
	stepX := span / float64(cols)
	keyW := math.Min(stepX*0.72, keyH*1.35)
	for i := 0; i < count; i++ {
		row := i / cols
		col := i % cols
		bx := x0 + (float64(col)+0.5)*stepX
		by := cy + (0.5-float64(row))*keyH*1.35
		target := primary
		if i%2 == 1 {
			target = accent
		}
		target.AddBox(bx, by, cz, keyW, keyH*0.82, keyD)
	}
}

// mjbkAddGearZ builds an extruded toothed clockwork gear facing +Z.
func mjbkAddGearZ(m *mjbkSubmesh, cx, cy, z0, z1, rInner, rOuter float64, teeth int, phase float64) {
	if teeth < 4 {
		teeth = 4
	}
	steps := teeth * 4
	type pt2 struct{ x, y float64 }
	pts := make([]pt2, steps)
	for i := 0; i < steps; i++ {
		ang := phase + float64(i)/float64(steps)*2*math.Pi
		r := rInner
		if i%4 == 1 || i%4 == 2 {
			r = rOuter
		}
		pts[i] = pt2{cx + math.Cos(ang)*r, cy + math.Sin(ang)*r}
	}

	fCenter := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	fStart := uint32(len(m.positions))
	for _, p := range pts {
		m.AddVertex(p.x, p.y, z1, 0, 0, 1, 0.5+(p.x-cx)/(2*rOuter), 0.5+(p.y-cy)/(2*rOuter))
	}
	for i := 0; i < steps; i++ {
		next := (i + 1) % steps
		m.AddTri(fCenter, fStart+uint32(i), fStart+uint32(next))
	}

	bCenter := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	bStart := uint32(len(m.positions))
	for _, p := range pts {
		m.AddVertex(p.x, p.y, z0, 0, 0, -1, 0.5+(p.x-cx)/(2*rOuter), 0.5+(p.y-cy)/(2*rOuter))
	}
	for i := 0; i < steps; i++ {
		next := (i + 1) % steps
		m.AddTri(bCenter, bStart+uint32(next), bStart+uint32(i))
	}

	for i := 0; i < steps; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%steps]
		nx, ny, nz := mjbkNormalize3(p1.y-p0.y, -(p1.x - p0.x), 0)
		u0 := float64(i) / float64(steps)
		u1 := float64(i+1) / float64(steps)
		v0 := m.AddVertex(p0.x, p0.y, z1, nx, ny, nz, u0, 1)
		v1 := m.AddVertex(p1.x, p1.y, z1, nx, ny, nz, u1, 1)
		v2 := m.AddVertex(p1.x, p1.y, z0, nx, ny, nz, u1, 0)
		v3 := m.AddVertex(p0.x, p0.y, z0, nx, ny, nz, u0, 0)
		m.AddQuad(v0, v3, v2, v1)
	}
}

// mjbkAddFlaredHorn builds a curved exponential brass phonograph horn along a gentle arc.
func mjbkAddFlaredHorn(m *mjbkSubmesh, x0, y0, z0, dirX, dirY, dirZ, length, rThroat, rMouth float64, segsLen, segsRad int) {
	if segsLen < 4 {
		segsLen = 4
	}
	if segsRad < 6 {
		segsRad = 6
	}
	dx, dy, dz := mjbkNormalize3(dirX, dirY, dirZ)
	// Orthonormal basis perpendicular to axis.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(dy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mjbkNormalize3(
		refY*dz-refZ*dy,
		refZ*dx-refX*dz,
		refX*dy-refY*dx,
	)
	vx, vy, vz := mjbkNormalize3(
		dy*uz-dz*uy,
		dz*ux-dx*uz,
		dx*uy-dy*ux,
	)

	// Outer shell + inner throat bell rim for solid appearance.
	base := uint32(len(m.positions))
	for i := 0; i <= segsLen; i++ {
		t := float64(i) / float64(segsLen)
		// Exponential flare profile.
		r := rThroat + (rMouth-rThroat)*math.Pow(t, 2.35)
		px := x0 + dx*length*t
		py := y0 + dy*length*t
		pz := z0 + dz*length*t
		for j := 0; j <= segsRad; j++ {
			u := float64(j) / float64(segsRad)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := ux*ca + vx*sa
			ny := uy*ca + vy*sa
			nz := uz*ca + vz*sa
			m.AddVertex(px+nx*r, py+ny*r, pz+nz*r, nx, ny, nz, u, t)
		}
	}
	stride := uint32(segsRad + 1)
	for i := 0; i < segsLen; i++ {
		for j := 0; j < segsRad; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			m.AddQuad(i0, i0+1, i0+stride+1, i0+stride)
		}
	}
	// Recessed dark inner bell cap near the mouth so the horn is closed.
	mouthX := x0 + dx*length*0.94
	mouthY := y0 + dy*length*0.94
	mouthZ := z0 + dz*length*0.94
	center := m.AddVertex(x0+dx*length*0.55, y0+dy*length*0.55, z0+dz*length*0.55, dx, dy, dz, 0.5, 0.5)
	ring := uint32(len(m.positions))
	for j := 0; j <= segsRad; j++ {
		u := float64(j) / float64(segsRad)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		m.AddVertex(mouthX+rx*rMouth*0.92, mouthY+ry*rMouth*0.92, mouthZ+rz*rMouth*0.92, dx, dy, dz, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for j := 0; j < segsRad; j++ {
		m.AddTri(center, ring+uint32(j), ring+uint32(j+1))
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers (mjbk*)
// -----------------------------------------------------------------------------

type mjbkRNG struct {
	state uint64
}

func mjbkNewRNG(seed int64) *mjbkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjbkRNG{state: s}
}

func (r *mjbkRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mjbkRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(1<<53)
}

func (r *mjbkRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func (r *mjbkRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

func mjbkNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mjbkClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mjbkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mjbkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mjbkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mjbkParseHexRGBLinear(s string) ([3]float64, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, err := strconv.ParseUint(trimmed[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(trimmed[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(trimmed[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mjbkSRGBToLinear(float64(r) / 255.0),
		mjbkSRGBToLinear(float64(g) / 255.0),
		mjbkSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mjbkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshjukebox-*.tmp")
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
