package authormeshrocket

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
	mrfnDefaultPreset      = "petrochem"
	mrfnDefaultLength      = 28.0
	mrfnDefaultWidth       = 18.0
	mrfnDefaultTowerHeight = 24.0
	mrfnDefaultTowers      = 3
	mrfnDefaultTanks       = 3
	mrfnDefaultPipeCount   = 5
	mrfnDefaultSegments    = 20
	mrfnDefaultSeed        = int64(1)

	mrfnMinTowers    = 1
	mrfnMaxTowers    = 8
	mrfnMinTanks     = 1
	mrfnMaxTanks     = 8
	mrfnMinPipeCount = 1
	mrfnMaxPipeCount = 12
	mrfnMinSegments  = 8
	mrfnMaxSegments  = 64
)

// MeshRefineryOptions configures BuildMeshRefinery and WriteMeshRefineryGLB.
type MeshRefineryOptions struct {
	Preset      string
	Length      float64
	Width       float64
	TowerHeight float64
	Towers      int
	Tanks       int
	PipeCount   int
	Segments    int
	Seed        int64
	SteelColor  string
	TankColor   string
	PipeColor   string
	AccentColor string
	FlameColor  string
}

// DefaultMeshRefineryOptions returns the default procedural industrial refinery generator options.
func DefaultMeshRefineryOptions() MeshRefineryOptions {
	return MeshRefineryOptions{
		Preset:      mrfnDefaultPreset,
		Length:      mrfnDefaultLength,
		Width:       mrfnDefaultWidth,
		TowerHeight: mrfnDefaultTowerHeight,
		Towers:      mrfnDefaultTowers,
		Tanks:       mrfnDefaultTanks,
		PipeCount:   mrfnDefaultPipeCount,
		Segments:    mrfnDefaultSegments,
		Seed:        mrfnDefaultSeed,
	}
}

// MeshRefineryReport summarizes a BuildMeshRefinery or WriteMeshRefineryGLB run.
type MeshRefineryReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	TowerHeight float64    `json:"towerHeight"`
	Towers      int        `json:"towers"`
	Tanks       int        `json:"tanks"`
	PipeCount   int        `json:"pipeCount"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrfnPalette struct {
	steelHex   string
	tankHex    string
	pipeHex    string
	accentHex  string
	flameHex   string
	steelRough float32
	steelMetal float32
	tankRough  float32
	tankMetal  float32
	pipeRough  float32
	pipeMetal  float32
	accRough   float32
	accMetal   float32
	emissive   float32
}

func mrfnPresetPalette(preset string) mrfnPalette {
	switch preset {
	case "offshore":
		return mrfnPalette{
			steelHex:   "#586a7c",
			tankHex:    "#cfd6dc",
			pipeHex:    "#eab308",
			accentHex:  "#d94826",
			flameHex:   "#ff7a18",
			steelRough: 0.48, steelMetal: 0.72,
			tankRough: 0.38, tankMetal: 0.35,
			pipeRough: 0.42, pipeMetal: 0.40,
			accRough: 0.45, accMetal: 0.25,
			emissive: 2.2,
		}
	case "scifi":
		return mrfnPalette{
			steelHex:   "#36404f",
			tankHex:    "#9aa8ba",
			pipeHex:    "#4c5c70",
			accentHex:  "#22d3ee",
			flameHex:   "#00e8ff",
			steelRough: 0.34, steelMetal: 0.85,
			tankRough: 0.28, tankMetal: 0.78,
			pipeRough: 0.36, pipeMetal: 0.75,
			accRough: 0.30, accMetal: 0.55,
			emissive: 2.6,
		}
	case "smelter":
		return mrfnPalette{
			steelHex:   "#4c4a47",
			tankHex:    "#6e6962",
			pipeHex:    "#7a4e38",
			accentHex:  "#d98a1c",
			flameHex:   "#ff5214",
			steelRough: 0.68, steelMetal: 0.62,
			tankRough: 0.62, tankMetal: 0.55,
			pipeRough: 0.60, pipeMetal: 0.58,
			accRough: 0.52, accMetal: 0.30,
			emissive: 2.4,
		}
	case "rusted":
		return mrfnPalette{
			steelHex:   "#5c463c",
			tankHex:    "#8c4c32",
			pipeHex:    "#6b5242",
			accentHex:  "#b88428",
			flameHex:   "#ff3b14",
			steelRough: 0.82, steelMetal: 0.42,
			tankRough: 0.85, tankMetal: 0.35,
			pipeRough: 0.78, pipeMetal: 0.45,
			accRough: 0.72, accMetal: 0.25,
			emissive: 2.0,
		}
	default: // petrochem
		return mrfnPalette{
			steelHex:   "#8f99a3",
			tankHex:    "#dce1e6",
			pipeHex:    "#4a657d",
			accentHex:  "#eab308",
			flameHex:   "#ff6a14",
			steelRough: 0.40, steelMetal: 0.80,
			tankRough: 0.34, tankMetal: 0.42,
			pipeRough: 0.42, pipeMetal: 0.65,
			accRough: 0.44, accMetal: 0.28,
			emissive: 2.5,
		}
	}
}

type mrfnNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	towerHeight float64
	towers      int
	tanks       int
	pipeCount   int
	segments    int
	seed        int64
	steelColor  [3]float64
	tankColor   [3]float64
	pipeColor   [3]float64
	accentColor [3]float64
	flameColor  [3]float64
	palette     mrfnPalette
}

func mrfnNormalizeOptions(opts MeshRefineryOptions) (mrfnNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrfnDefaultPreset
	}
	switch preset {
	case "petrochem", "offshore", "scifi", "smelter", "rusted":
	default:
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: unsupported preset %q (want petrochem, offshore, scifi, smelter, or rusted)", opts.Preset)
	}

	if !mrfnIsFinite(opts.Length) || opts.Length <= 0 {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: length must be finite and > 0, got %v", opts.Length)
	}
	if !mrfnIsFinite(opts.Width) || opts.Width <= 0 {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: width must be finite and > 0, got %v", opts.Width)
	}
	if !mrfnIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.Towers < mrfnMinTowers || opts.Towers > mrfnMaxTowers {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: towers must be in [%d, %d], got %d", mrfnMinTowers, mrfnMaxTowers, opts.Towers)
	}
	if opts.Tanks < mrfnMinTanks || opts.Tanks > mrfnMaxTanks {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: tanks must be in [%d, %d], got %d", mrfnMinTanks, mrfnMaxTanks, opts.Tanks)
	}
	if opts.PipeCount < mrfnMinPipeCount || opts.PipeCount > mrfnMaxPipeCount {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: pipe-count must be in [%d, %d], got %d", mrfnMinPipeCount, mrfnMaxPipeCount, opts.PipeCount)
	}
	if opts.Segments < mrfnMinSegments || opts.Segments > mrfnMaxSegments {
		return mrfnNormalizedOpts{}, fmt.Errorf("gen mesh refinery: segments must be in [%d, %d], got %d", mrfnMinSegments, mrfnMaxSegments, opts.Segments)
	}

	pal := mrfnPresetPalette(preset)
	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mrfnParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	steelColor, err := parseColor(opts.SteelColor, pal.steelHex, "steel-color")
	if err != nil {
		return mrfnNormalizedOpts{}, err
	}
	tankColor, err := parseColor(opts.TankColor, pal.tankHex, "tank-color")
	if err != nil {
		return mrfnNormalizedOpts{}, err
	}
	pipeColor, err := parseColor(opts.PipeColor, pal.pipeHex, "pipe-color")
	if err != nil {
		return mrfnNormalizedOpts{}, err
	}
	accentColor, err := parseColor(opts.AccentColor, pal.accentHex, "accent-color")
	if err != nil {
		return mrfnNormalizedOpts{}, err
	}
	flameColor, err := parseColor(opts.FlameColor, pal.flameHex, "flame-color")
	if err != nil {
		return mrfnNormalizedOpts{}, err
	}

	return mrfnNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		towerHeight: opts.TowerHeight,
		towers:      opts.Towers,
		tanks:       opts.Tanks,
		pipeCount:   opts.PipeCount,
		segments:    opts.Segments,
		seed:        opts.Seed,
		steelColor:  steelColor,
		tankColor:   tankColor,
		pipeColor:   pipeColor,
		accentColor: accentColor,
		flameColor:  flameColor,
		palette:     pal,
	}, nil
}

type mrfnBuckets struct {
	steel  *mrfnSubmesh
	tank   *mrfnSubmesh
	pipe   *mrfnSubmesh
	accent *mrfnSubmesh
	flame  *mrfnSubmesh
}

// BuildMeshRefinery constructs a deterministic procedural industrial refinery GLB scene model.
func BuildMeshRefinery(opts MeshRefineryOptions) (*scenemodel.Built, MeshRefineryReport, error) {
	cfg, err := mrfnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRefineryReport{}, err
	}

	b := &mrfnBuckets{
		steel:  &mrfnSubmesh{},
		tank:   &mrfnSubmesh{},
		pipe:   &mrfnSubmesh{},
		accent: &mrfnSubmesh{},
		flame:  &mrfnSubmesh{},
	}
	rng := mrfnNewRNG(cfg.seed)

	switch cfg.preset {
	case "petrochem":
		mrfnBuildPetrochem(cfg, rng, b)
	case "offshore":
		mrfnBuildOffshore(cfg, rng, b)
	case "scifi":
		mrfnBuildSciFi(cfg, rng, b)
	case "smelter":
		mrfnBuildSmelter(cfg, rng, b)
	case "rusted":
		mrfnBuildRusted(cfg, rng, b)
	}

	pal := cfg.palette
	specs := []struct {
		name      string
		sub       *mrfnSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  float32
	}{
		{"refinery_steel", b.steel, cfg.steelColor, pal.steelRough, pal.steelMetal, 0},
		{"refinery_tank", b.tank, cfg.tankColor, pal.tankRough, pal.tankMetal, 0},
		{"refinery_pipe", b.pipe, cfg.pipeColor, pal.pipeRough, pal.pipeMetal, 0},
		{"refinery_accent", b.accent, cfg.accentColor, pal.accRough, pal.accMetal, 0},
		{"refinery_flame", b.flame, cfg.flameColor, 0.20, 0.0, pal.emissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        sp.name,
			DoubleSided: sp.name == "refinery_tank", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
		}
		if sp.emissive > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sp.color[0]) * sp.emissive,
				Y: float32(sp.color[1]) * sp.emissive,
				Z: float32(sp.color[2]) * sp.emissive,
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("refinery")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRefineryReport{}, fmt.Errorf("gen mesh refinery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"refinery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "refinery",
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

	rep := MeshRefineryReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		TowerHeight: cfg.towerHeight,
		Towers:      cfg.towers,
		Tanks:       cfg.tanks,
		PipeCount:   cfg.pipeCount,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mrfnCleanVec3(bMin),
		BoundsMax:   mrfnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRefineryGLB generates a procedural refinery landmark and writes it atomically to outPath.
func WriteMeshRefineryGLB(outPath string, opts MeshRefineryOptions) (MeshRefineryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRefineryReport{}, errors.New("gen mesh refinery: output path is required")
	}

	built, rep, err := BuildMeshRefinery(opts)
	if err != nil {
		return MeshRefineryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRefineryReport{}, fmt.Errorf("gen mesh refinery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRefineryReport{}, fmt.Errorf("gen mesh refinery: mkdir: %w", err)
	}
	if err := mrfnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRefineryReport{}, fmt.Errorf("gen mesh refinery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// mrfnBuildPetrochem constructs a petrochemical oil refinery cracking unit with tall silver
// fractional distillation towers, circumferential catwalk rings & caged ladders, spherical
// Horton LPG storage tanks on braced legs, overhead multi-pipe manifold rack, and a tall
// flare stack with glowing orange pilot flame.
func mrfnBuildPetrochem(cfg mrfnNormalizedOpts, rng *mrfnRNG, b *mrfnBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	padH := math.Min(0.45, H*0.03)

	// Grounded concrete/steel industrial plinth.
	mrfnAddBox(b.steel, 0, padH*0.5, 0, L, padH, W)
	// Safety yellow perimeter curb stripe along front & back edges.
	curbH := padH * 0.35
	mrfnAddBox(b.accent, 0, padH+curbH*0.5, W*0.49, L*0.98, curbH, W*0.016)
	mrfnAddBox(b.accent, 0, padH+curbH*0.5, -W*0.49, L*0.98, curbH, W*0.016)

	// Fractional distillation towers along -Z side.
	towerZoneX0 := -L * 0.38
	towerZoneX1 := L * 0.22
	towerZ := -W * 0.26
	maxTowerR := math.Min(W*0.13, (towerZoneX1-towerZoneX0)/(float64(cfg.towers)*2.6+1.0))
	maxTowerR = math.Max(maxTowerR, math.Min(L, W)*0.045)

	towerTops := make([]mrfnVec3, cfg.towers)
	for i := 0; i < cfg.towers; i++ {
		t := 0.5
		if cfg.towers > 1 {
			t = float64(i) / float64(cfg.towers-1)
		}
		cx := towerZoneX0 + (towerZoneX1-towerZoneX0)*t
		cz := towerZ + (rng.Float64()-0.5)*W*0.04
		// Stagger tower heights with the central/first tower tallest (up to 0.86*H).
		scale := 0.72 + 0.14*math.Sin(math.Pi*float64(i+1)/float64(cfg.towers+1)) + (rng.Float64()-0.5)*0.05
		th := math.Max(H*0.45, math.Min(H*0.88, H*scale))
		rBase := maxTowerR * (0.88 + 0.22*(1.0-t*0.3))

		// Base skirt and bolted plinth.
		skirtTop := padH + th*0.14
		mrfnAddVerticalCylinder(b.steel, cx, cz, padH, padH+th*0.04, rBase*1.18, rBase*1.15, segs, false, true)
		mrfnAddVerticalCylinder(b.steel, cx, cz, padH+th*0.04, skirtTop, rBase*1.08, rBase, segs, false, false)

		// Lower stripping section.
		midY := padH + th*0.58
		mrfnAddVerticalCylinder(b.steel, cx, cz, skirtTop, midY, rBase, rBase*0.96, segs, false, false)
		// Taper transition.
		taperTop := padH + th*0.64
		mrfnAddVerticalCylinder(b.steel, cx, cz, midY, taperTop, rBase*0.96, rBase*0.74, segs, false, false)
		// Upper rectifying section.
		domeBase := padH + th - rBase*0.74
		if domeBase < taperTop+0.2 {
			domeBase = taperTop + 0.2
		}
		mrfnAddVerticalCylinder(b.steel, cx, cz, taperTop, domeBase, rBase*0.74, rBase*0.74, segs, false, false)
		// Hemispherical top dome.
		mrfnAddDome(b.steel, cx, domeBase, cz, rBase*0.74, rBase*0.74, segs, math.Max(6, float64(segs/3)))

		// Insulation/flange rings.
		for _, frac := range []float64{0.25, 0.42, 0.58, 0.76} {
			ry := padH + th*frac
			rr := rBase
			if frac > 0.60 {
				rr = rBase * 0.74
			}
			mrfnAddVerticalCylinder(b.accent, cx, cz, ry-0.08, ry+0.08, rr*1.05, rr*1.05, segs, true, true)
		}

		// Circumferential catwalk rings with handrails.
		catwalkLevels := []float64{0.34, 0.62, 0.84}
		for _, frac := range catwalkLevels {
			cy := padH + th*frac
			innerR := rBase * 1.02
			if frac > 0.62 {
				innerR = rBase * 0.76
			}
			outerR := innerR + math.Max(0.65, rBase*0.48)
			mrfnAddRing(b.steel, cx, cy, cz, innerR, outerR, 0.10, segs)
			mrfnAddHandrailRing(b.accent, cx, cy+0.10, cz, outerR-0.04, 0.95, 10, segs)
		}

		// Vertical caged ladder running up the +Z or -X side.
		ladAng := math.Pi*0.5 + (rng.Float64()-0.5)*0.4
		mrfnAddCagedLadder(b.accent, b.steel, cx, cz, padH, padH+th*0.85, ladAng, rBase*1.08, 0.035)

		// Overhead vapor outlet gooseneck pipe down toward pipe rack.
		topPt := mrfnVec3{cx, domeBase + rBase*0.74, cz}
		towerTops[i] = topPt
		rackY := padH + math.Min(H*0.24, 5.2)
		pipePts := []mrfnVec3{
			topPt,
			{cx, topPt.y + rBase*0.65, cz},
			{cx, topPt.y + rBase*0.65, cz + rBase*1.25},
			{cx, rackY, cz + rBase*1.25},
			{cx, rackY, 0},
		}
		mrfnAddPipeRun(b.pipe, pipePts, math.Max(0.10, rBase*0.14), mrfnClampSegs(segs/2, 8, 16), true)
	}

	// Spherical Horton LPG pressure storage tanks along +Z side.
	tankZoneX0 := -L * 0.36
	tankZoneX1 := L * 0.36
	tankZ := W * 0.27
	sphereR := math.Min(W*0.16, (tankZoneX1-tankZoneX0)/(float64(cfg.tanks)*2.3+0.6))
	sphereR = math.Min(sphereR, H*0.18)
	sphereR = math.Max(sphereR, math.Min(L, W)*0.055)
	sphereCenterY := padH + sphereR*1.48

	for i := 0; i < cfg.tanks; i++ {
		t := 0.5
		if cfg.tanks > 1 {
			t = float64(i) / float64(cfg.tanks-1)
		}
		cx := tankZoneX0 + (tankZoneX1-tankZoneX0)*t
		cz := tankZ + (rng.Float64()-0.5)*W*0.03

		// Main spherical pressure vessel.
		mrfnAddSphere(b.tank, cx, sphereCenterY, cz, sphereR, sphereR, sphereR, segs, mrfnClampSegs(segs/2, 8, 24))
		// Equatorial weld & inspection band.
		mrfnAddRing(b.accent, cx, sphereCenterY-0.06, cz, sphereR*0.97, sphereR*1.04, 0.12, segs)
		// Top pressure relief dome & ladder stub.
		mrfnAddVerticalCylinder(b.steel, cx, cz, sphereCenterY+sphereR*0.92, sphereCenterY+sphereR*1.16, sphereR*0.16, sphereR*0.14, mrfnClampSegs(segs/2, 8, 16), false, true)
		mrfnAddRing(b.accent, cx, sphereCenterY+sphereR*1.05, cz, sphereR*0.18, sphereR*0.36, 0.06, mrfnClampSegs(segs/2, 8, 16))

		// 6 braced tubular steel legs supporting the equator.
		legCount := 6
		legR := math.Max(0.08, sphereR*0.075)
		braceR := legR * 0.52
		legFootR := sphereR * 0.98
		legTopR := sphereR * 0.94
		legTopY := sphereCenterY - sphereR*0.05
		legPtsBot := make([]mrfnVec3, legCount)
		legPtsMid := make([]mrfnVec3, legCount)
		for k := 0; k < legCount; k++ {
			a := 2.0*math.Pi*float64(k)/float64(legCount) + float64(i)*0.25
			pBot := mrfnVec3{cx + legFootR*math.Cos(a), padH, cz + legFootR*math.Sin(a)}
			pTop := mrfnVec3{cx + legTopR*math.Cos(a), legTopY, cz + legTopR*math.Sin(a)}
			legPtsBot[k] = pBot
			legPtsMid[k] = mrfnVec3{
				0.5 * (pBot.x + pTop.x),
				0.5 * (pBot.y + pTop.y),
				0.5 * (pBot.z + pTop.z),
			}
			mrfnAddCylinder(b.steel, pBot, pTop, legR*1.15, legR, 8, false, true)
		}
		// Horizontal ring struts and X-bracing between adjacent legs.
		for k := 0; k < legCount; k++ {
			kn := (k + 1) % legCount
			mrfnAddCylinder(b.steel, legPtsMid[k], legPtsMid[kn], braceR, braceR, 6, true, true)
			mrfnAddCylinder(b.steel, legPtsBot[k], legPtsMid[kn], braceR*0.8, braceR*0.8, 6, true, true)
		}

		// Bottom feed pipe connecting tank to central pipe rack.
		rackY := padH + math.Min(H*0.24, 5.2)
		feedPts := []mrfnVec3{
			{cx, sphereCenterY - sphereR*0.95, cz},
			{cx, padH + sphereR*0.28, cz},
			{cx, padH + sphereR*0.28, cz - sphereR*0.85},
			{cx, rackY, cz - sphereR*0.85},
			{cx, rackY, 0},
		}
		mrfnAddPipeRun(b.pipe, feedPts, math.Max(0.09, sphereR*0.08), 8, true)
	}

	// Central overhead multi-pipe manifold rack running along X at Z = 0.
	rackY := padH + math.Min(H*0.24, 5.2)
	rackHalfW := math.Max(1.0, W*0.10)
	rackX0 := -L * 0.44
	rackX1 := L * 0.42
	bents := 5
	postR := math.Max(0.11, math.Min(L, W)*0.008)
	for i := 0; i < bents; i++ {
		bx := rackX0 + (rackX1-rackX0)*float64(i)/float64(bents-1)
		mrfnAddBox(b.steel, bx, padH+(rackY-padH)*0.5, -rackHalfW, postR*2, rackY-padH, postR*2)
		mrfnAddBox(b.steel, bx, padH+(rackY-padH)*0.5, rackHalfW, postR*2, rackY-padH, postR*2)
		mrfnAddBox(b.steel, bx, rackY-postR, 0, postR*2.2, postR*2.2, rackHalfW*2.2)
		mrfnAddBox(b.steel, bx, padH+(rackY-padH)*0.55, 0, postR*1.4, postR*1.4, rackHalfW*2.0)
	}
	// Longitudinal stringers on pipe rack.
	mrfnAddBox(b.steel, 0.5*(rackX0+rackX1), rackY-postR, -rackHalfW, rackX1-rackX0, postR*1.4, postR*1.4)
	mrfnAddBox(b.steel, 0.5*(rackX0+rackX1), rackY-postR, rackHalfW, rackX1-rackX0, postR*1.4, postR*1.4)

	// Parallel manifold pipes along the rack.
	pipeSegs := mrfnClampSegs(segs/2, 8, 16)
	for p := 0; p < cfg.pipeCount; p++ {
		frac := 0.5
		if cfg.pipeCount > 1 {
			frac = float64(p) / float64(cfg.pipeCount-1)
		}
		pz := -rackHalfW*0.82 + rackHalfW*1.64*frac
		pr := math.Max(0.08, math.Min(0.24, rackHalfW*0.55/float64(cfg.pipeCount+1)))
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{rackX0, rackY + pr + 0.04, pz},
			{rackX1, rackY + pr + 0.04, pz},
		}, pr, pipeSegs, true)
	}

	// Tall flare stack at (+X, -Z) corner reaching exact TowerHeight (with glowing orange pilot flame).
	flareX := L * 0.40
	flareZ := -W * 0.32
	flameH := math.Max(1.6, H*0.11)
	stackTopY := H - flameH
	if stackTopY < padH+2.0 {
		stackTopY = padH + 2.0
		flameH = math.Max(0.5, H-stackTopY)
	}
	derrickW := math.Max(0.75, math.Min(L, W)*0.055)
	mrfnAddTrussColumn(b.steel, flareX, flareZ, padH, stackTopY*0.86, derrickW, math.Max(0.06, derrickW*0.09), 7)
	// Central flare riser pipe and nozzle tip.
	flareR := math.Max(0.16, derrickW*0.24)
	mrfnAddVerticalCylinder(b.pipe, flareX, flareZ, padH, stackTopY-0.35, flareR, flareR*0.82, pipeSegs, false, false)
	mrfnAddVerticalCylinder(b.accent, flareX, flareZ, stackTopY-0.35, stackTopY, flareR*0.96, flareR*0.74, pipeSegs, true, true)
	// Connect pipe rack to flare stack base.
	mrfnAddPipeRun(b.pipe, []mrfnVec3{
		{rackX1, rackY + 0.14, 0},
		{flareX, rackY + 0.14, 0},
		{flareX, rackY + 0.14, flareZ},
	}, flareR*0.75, 8, true)
	// Glowing orange pilot flame plume reaching exact Y = H.
	mrfnAddFlamePlume(b.flame, flareX, stackTopY, flareZ, flareR*1.15, flameH, pipeSegs, rng)
}

// mrfnBuildOffshore constructs a compact steel-truss offshore rig processing module with
// twin/multi horizontal separators, vertical scrubber columns, cantilevered vent boom,
// and safety-yellow pipework.
func mrfnBuildOffshore(cfg mrfnNormalizedOpts, rng *mrfnRNG, b *mrfnBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	pipeSegs := mrfnClampSegs(segs/2, 8, 16)

	deck1Y := H * 0.24
	deck2Y := H * 0.44
	deckT := math.Max(0.32, H*0.022)

	// 4 tubular jacket legs grounded at Y = 0 with cross-bracing.
	legR := math.Max(0.35, math.Min(L, W)*0.035)
	lx := L * 0.42
	lz := W * 0.40
	corners := [][2]float64{{-lx, -lz}, {lx, -lz}, {lx, lz}, {-lx, lz}}
	for _, c := range corners {
		mrfnAddVerticalCylinder(b.steel, c[0], c[1], 0, deck2Y, legR*1.08, legR, pipeSegs, true, true)
		// Footing collar at Y = 0.
		mrfnAddVerticalCylinder(b.accent, c[0], c[1], 0, deckT*1.2, legR*1.32, legR*1.24, pipeSegs, true, true)
	}
	// X-bracing between jacket legs below deck 1.
	braceR := legR * 0.36
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		mrfnAddCylinder(b.steel, mrfnVec3{c0[0], legR * 0.5, c0[1]}, mrfnVec3{c1[0], deck1Y - deckT, c1[1]}, braceR, braceR, 8, true, true)
		mrfnAddCylinder(b.steel, mrfnVec3{c1[0], legR * 0.5, c1[1]}, mrfnVec3{c0[0], deck1Y - deckT, c0[1]}, braceR, braceR, 8, true, true)
	}

	// Main steel deck & upper mezzanine deck.
	mrfnAddBox(b.steel, 0, deck1Y-deckT*0.5, 0, L, deckT, W)
	mrfnAddBox(b.steel, -L*0.12, deck2Y-deckT*0.5, -W*0.04, L*0.72, deckT*0.85, W*0.86)
	// Perimeter safety handrails on both decks.
	mrfnAddRectHandrail(b.accent, 0, deck1Y, 0, L*0.98, W*0.98, 1.05, 0.04)
	mrfnAddRectHandrail(b.accent, -L*0.12, deck2Y, -W*0.04, L*0.70, W*0.84, 1.05, 0.04)

	// Horizontal separator tanks on main deck (+Z side).
	sepLen := L * 0.34
	sepR := math.Min(W*0.12, (deck2Y-deck1Y)*0.30)
	sepR = math.Max(sepR, 0.55)
	for i := 0; i < cfg.tanks; i++ {
		frac := 0.5
		if cfg.tanks > 1 {
			frac = float64(i) / float64(cfg.tanks-1)
		}
		sz := -W*0.26 + W*0.52*frac
		sx := L * 0.14
		sy := deck1Y + sepR*1.32
		mrfnAddCylinder(b.tank, mrfnVec3{sx - sepLen*0.5, sy, sz}, mrfnVec3{sx + sepLen*0.5, sy, sz}, sepR, sepR, segs, false, false)
		mrfnAddSphere(b.tank, sx-sepLen*0.5, sy, sz, sepR*0.65, sepR, sepR, pipeSegs, 8)
		mrfnAddSphere(b.tank, sx+sepLen*0.5, sy, sz, sepR*0.65, sepR, sepR, pipeSegs, 8)
		// Twin steel saddle cradles.
		for _, off := range []float64{-sepLen * 0.28, sepLen * 0.28} {
			mrfnAddBox(b.steel, sx+off, deck1Y+sepR*0.42, sz, sepR*0.32, sepR*0.84, sepR*1.75)
		}
		// Safety-yellow manifold outlet pipe.
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{sx - sepLen*0.35, sy + sepR, sz},
			{sx - sepLen*0.35, deck2Y - deckT - 0.25, sz},
			{-L * 0.25, deck2Y - deckT - 0.25, sz},
		}, math.Max(0.10, sepR*0.15), 8, true)
	}

	// Vertical gas scrubbers / processing columns rising through upper deck.
	colX0 := -L * 0.36
	colX1 := -L * 0.04
	colR := math.Min(W*0.10, (colX1-colX0)/(float64(cfg.towers)*2.4+0.6))
	colR = math.Max(colR, 0.45)
	for i := 0; i < cfg.towers; i++ {
		frac := 0.5
		if cfg.towers > 1 {
			frac = float64(i) / float64(cfg.towers-1)
		}
		cx := colX0 + (colX1-colX0)*frac
		cz := -W*0.18 + (rng.Float64()-0.5)*W*0.10
		colH := deck2Y + (H-deck2Y)*(0.45+0.25*math.Sin(math.Pi*float64(i+1)/float64(cfg.towers+1)))
		mrfnAddVerticalCylinder(b.steel, cx, cz, deck1Y, colH-colR, colR, colR*0.94, segs, false, false)
		mrfnAddDome(b.steel, cx, colH-colR, cz, colR*0.94, colR*0.94, segs, 6)
		mrfnAddRing(b.accent, cx, deck2Y+(colH-deck2Y)*0.55, cz, colR*0.96, colR*1.45, 0.08, pipeSegs)
		mrfnAddHandrailRing(b.accent, cx, deck2Y+(colH-deck2Y)*0.55+0.08, cz, colR*1.42, 0.90, 8, pipeSegs)
	}

	// Overhead safety-yellow pipework manifold across the upper deck.
	for p := 0; p < cfg.pipeCount; p++ {
		frac := 0.5
		if cfg.pipeCount > 1 {
			frac = float64(p) / float64(cfg.pipeCount-1)
		}
		pz := -W*0.30 + W*0.60*frac
		pr := math.Max(0.08, math.Min(0.20, W*0.045/float64(cfg.pipeCount+1)+0.06))
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{-L * 0.42, deck2Y + 0.55 + pr, pz},
			{L * 0.22, deck2Y + 0.55 + pr, pz},
		}, pr, 8, true)
	}

	// Cantilevered lattice vent/flare boom rising from (+X, -Z) deck edge to exact TowerHeight.
	boomBase := mrfnVec3{L * 0.34, deck2Y, -W * 0.24}
	flameH := math.Max(1.4, H*0.10)
	boomTip := mrfnVec3{L * 0.62, H - flameH, -W * 0.44}
	mrfnAddTrussBeam(b.steel, boomBase, boomTip, math.Max(0.55, math.Min(L, W)*0.04), 0.07, 6)
	mrfnAddPipeRun(b.pipe, []mrfnVec3{
		{L * 0.20, deck2Y + 0.65, -W * 0.24},
		boomBase,
		boomTip,
	}, 0.14, 8, true)
	mrfnAddFlamePlume(b.flame, boomTip.x, boomTip.y, boomTip.z, 0.32, flameH, pipeSegs, rng)

	// Corner navigation beacons on upper deck.
	for _, c := range [][2]float64{{-L * 0.45, -W * 0.44}, {-L * 0.45, W * 0.44}} {
		mrfnAddVerticalCylinder(b.steel, c[0], c[1], deck2Y, deck2Y+1.6, 0.08, 0.06, 8, false, true)
		mrfnAddSphere(b.flame, c[0], deck2Y+1.75, c[1], 0.16, 0.16, 0.16, 10, 6)
	}
}

// mrfnBuildSciFi constructs a sleek off-world helium-3 / fuel harvester refinery with glowing
// cyan plasma-cracking columns, armored spherical cryo-tanks, and illuminated service gantry.
func mrfnBuildSciFi(cfg mrfnNormalizedOpts, rng *mrfnRNG, b *mrfnBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	pipeSegs := mrfnClampSegs(segs/2, 8, 16)
	baseH := math.Min(0.65, H*0.04)

	// Stepped armored foundation deck grounded at Y = 0.
	mrfnAddBox(b.steel, 0, baseH*0.35, 0, L, baseH*0.7, W)
	mrfnAddBox(b.steel, 0, baseH*0.85, 0, L*0.92, baseH*0.3, W*0.90)
	// Illuminated plasma trim strips along foundation edges.
	mrfnAddBox(b.flame, 0, baseH*0.74, W*0.46, L*0.88, 0.08, 0.08)
	mrfnAddBox(b.flame, 0, baseH*0.74, -W*0.46, L*0.88, 0.08, 0.08)

	// Glowing cyan plasma-cracking columns along -Z side.
	colX0 := -L * 0.36
	colX1 := L * 0.36
	colZ := -W * 0.24
	colR := math.Min(W*0.13, (colX1-colX0)/(float64(cfg.towers)*2.5+0.8))
	colR = math.Max(colR, math.Min(L, W)*0.05)

	for i := 0; i < cfg.towers; i++ {
		frac := 0.5
		if cfg.towers > 1 {
			frac = float64(i) / float64(cfg.towers-1)
		}
		cx := colX0 + (colX1-colX0)*frac
		// Center column reaches full TowerHeight.
		distFromCenter := math.Abs(frac - 0.5)
		th := H * (1.0 - 0.24*distFromCenter)
		if cfg.towers == 1 {
			th = H
		}

		// Heavy armored base pedestal.
		pedTop := baseH + th*0.15
		mrfnAddVerticalCylinder(b.steel, cx, colZ, baseH, pedTop, colR*1.32, colR*1.08, 8, false, true)

		// Glowing cyan plasma core cylinder.
		coreTop := th - colR*0.85
		if coreTop < pedTop+1.0 {
			coreTop = pedTop + 1.0
		}
		mrfnAddVerticalCylinder(b.flame, cx, colZ, pedTop, coreTop, colR*0.56, colR*0.52, segs, false, true)

		// 4 external armored exoskeleton ribs framing the glowing core.
		for k := 0; k < 4; k++ {
			a := math.Pi*0.25 + float64(k)*math.Pi*0.5 + (rng.Float64()-0.5)*0.02
			rx := cx + colR*0.92*math.Cos(a)
			rz := colZ + colR*0.92*math.Sin(a)
			mrfnAddOrientedBox(b.steel, mrfnVec3{rx, pedTop, rz}, mrfnVec3{rx, coreTop, rz}, colR*0.24, colR*0.28)
		}

		// Magnetic containment rings spaced along the plasma column.
		for rIdx := 1; rIdx <= 4; rIdx++ {
			ry := pedTop + (coreTop-pedTop)*float64(rIdx)/5.0
			mrfnAddRing(b.steel, cx, ry-0.14, colZ, colR*0.72, colR*1.18, 0.28, segs)
			mrfnAddRing(b.accent, cx, ry-0.05, colZ, colR*1.16, colR*1.24, 0.10, segs)
		}

		// Emitter crown spire reaching exact th.
		mrfnAddVerticalCylinder(b.steel, cx, colZ, coreTop, th-colR*0.35, colR*0.88, colR*0.36, 8, true, true)
		mrfnAddVerticalCylinder(b.flame, cx, colZ, th-colR*0.35, th, colR*0.22, colR*0.04, pipeSegs, false, true)
	}

	// Armored spherical cryo-tanks along +Z side.
	tankX0 := -L * 0.36
	tankX1 := L * 0.36
	tankZ := W * 0.26
	sphereR := math.Min(W*0.16, (tankX1-tankX0)/(float64(cfg.tanks)*2.3+0.6))
	sphereR = math.Min(sphereR, H*0.17)
	sphereR = math.Max(sphereR, math.Min(L, W)*0.055)
	tankY := baseH + sphereR*1.42

	for i := 0; i < cfg.tanks; i++ {
		frac := 0.5
		if cfg.tanks > 1 {
			frac = float64(i) / float64(cfg.tanks-1)
		}
		cx := tankX0 + (tankX1-tankX0)*frac
		mrfnAddSphere(b.tank, cx, tankY, tankZ, sphereR, sphereR, sphereR, segs, mrfnClampSegs(segs/2, 8, 24))
		// Equatorial armored collar and glowing cryo ring.
		mrfnAddRing(b.steel, cx, tankY-0.16, tankZ, sphereR*0.95, sphereR*1.12, 0.32, 12)
		mrfnAddRing(b.flame, cx, tankY-0.05, tankZ, sphereR*1.10, sphereR*1.16, 0.10, pipeSegs)
		// 4 heavy angled armored cradle struts.
		for k := 0; k < 4; k++ {
			a := math.Pi*0.25 + float64(k)*math.Pi*0.5
			pBot := mrfnVec3{cx + sphereR*1.08*math.Cos(a), baseH, tankZ + sphereR*1.08*math.Sin(a)}
			pTop := mrfnVec3{cx + sphereR*0.92*math.Cos(a), tankY - sphereR*0.15, tankZ + sphereR*0.92*math.Sin(a)}
			mrfnAddOrientedBox(b.steel, pBot, pTop, sphereR*0.22, sphereR*0.22)
		}
	}

	// Illuminated service gantry spanning across X at Z = 0.
	gantryY := baseH + math.Min(H*0.28, 6.2)
	gantryW := math.Max(1.8, W*0.13)
	mrfnAddBox(b.steel, 0, gantryY, 0, L*0.86, 0.28, gantryW)
	mrfnAddBox(b.flame, 0, gantryY+0.16, gantryW*0.46, L*0.84, 0.08, 0.08)
	mrfnAddBox(b.flame, 0, gantryY+0.16, -gantryW*0.46, L*0.84, 0.08, 0.08)
	mrfnAddRectHandrail(b.accent, 0, gantryY+0.14, 0, L*0.84, gantryW*0.94, 1.0, 0.04)
	// Gantry support pylons.
	for _, px := range []float64{-L * 0.38, 0, L * 0.38} {
		mrfnAddBox(b.steel, px, baseH+(gantryY-baseH)*0.5, -gantryW*0.42, 0.45, gantryY-baseH, 0.35)
		mrfnAddBox(b.steel, px, baseH+(gantryY-baseH)*0.5, gantryW*0.42, 0.45, gantryY-baseH, 0.35)
	}

	// Pressurized fuel transfer conduits suspended beneath the gantry.
	for p := 0; p < cfg.pipeCount; p++ {
		frac := 0.5
		if cfg.pipeCount > 1 {
			frac = float64(p) / float64(cfg.pipeCount-1)
		}
		pz := -gantryW*0.36 + gantryW*0.72*frac
		pr := math.Max(0.08, math.Min(0.20, gantryW*0.25/float64(cfg.pipeCount+1)+0.05))
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{-L * 0.42, gantryY - 0.45, pz},
			{L * 0.42, gantryY - 0.45, pz},
		}, pr, 8, true)
	}
}

// mrfnBuildSmelter constructs a heavy mining ore refinery with rotary kiln drums, hopper silos,
// inclined conveyor chute, exhaust scrubbers, and furnace discharge glow.
func mrfnBuildSmelter(cfg mrfnNormalizedOpts, rng *mrfnRNG, b *mrfnBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	pipeSegs := mrfnClampSegs(segs/2, 8, 16)
	padH := math.Min(0.55, H*0.03)

	// Heavy industrial slab grounded at Y = 0.
	mrfnAddBox(b.steel, 0, padH*0.5, 0, L, padH, W)

	// Twin (or scaled) rotary kiln drums along the front-center (+Z) section.
	kilnCount := 2
	if cfg.towers == 1 {
		kilnCount = 1
	} else if cfg.towers >= 5 {
		kilnCount = 3
	}
	kilnLen := L * 0.48
	kilnR := math.Min(W*0.11, H*0.10)
	kilnR = math.Max(kilnR, 0.65)
	for k := 0; k < kilnCount; k++ {
		frac := 0.5
		if kilnCount > 1 {
			frac = float64(k) / float64(kilnCount-1)
		}
		kz := W*0.08 + W*0.28*frac
		pLow := mrfnVec3{L * 0.14, padH + kilnR*1.55, kz}
		pHigh := mrfnVec3{L*0.14 - kilnLen, padH + kilnR*2.15, kz}
		mrfnAddCylinder(b.steel, pLow, pHigh, kilnR, kilnR, segs, true, true)
		// Riding tire rings & support roller piers.
		for _, tf := range []float64{0.22, 0.55, 0.82} {
			pt := mrfnVec3{
				pLow.x + (pHigh.x-pLow.x)*tf,
				pLow.y + (pHigh.y-pLow.y)*tf,
				kz,
			}
			dir := mrfnUnit(mrfnSub(pHigh, pLow))
			mrfnAddCylinder(b.accent, mrfnSub(pt, mrfnScale(dir, 0.25)), mrfnAdd(pt, mrfnScale(dir, 0.25)), kilnR*1.12, kilnR*1.12, segs, true, true)
			mrfnAddBox(b.steel, pt.x, padH+(pt.y-kilnR-padH)*0.5, kz, 0.9, pt.y-kilnR-padH+0.2, kilnR*2.1)
		}
		// Molten ore discharge hood & glowing slag port at low end.
		hoodX := pLow.x + kilnR*0.65
		mrfnAddBox(b.steel, hoodX, padH+kilnR*1.6, kz, kilnR*1.3, kilnR*2.4, kilnR*2.2)
		mrfnAddBox(b.flame, hoodX+kilnR*0.66, padH+kilnR*1.2, kz, 0.12, kilnR*0.85, kilnR*1.1)
	}

	// Ore hopper silos along -X / -Z quadrant.
	siloX0 := -L * 0.40
	siloX1 := -L * 0.04
	siloZ := -W * 0.26
	siloR := math.Min(W*0.14, (siloX1-siloX0)/(float64(cfg.tanks)*2.3+0.5))
	siloR = math.Max(siloR, math.Min(L, W)*0.05)
	siloTopY := padH + math.Min(H*0.58, H*0.44+siloR*2.2)
	coneBotY := padH + siloR*1.35
	coneTopY := coneBotY + siloR*1.05

	for i := 0; i < cfg.tanks; i++ {
		frac := 0.5
		if cfg.tanks > 1 {
			frac = float64(i) / float64(cfg.tanks-1)
		}
		cx := siloX0 + (siloX1-siloX0)*frac
		// Conical hopper bottom + cylindrical bin + conical roof.
		mrfnAddVerticalCylinder(b.tank, cx, siloZ, coneBotY, coneTopY, siloR*0.24, siloR, segs, true, false)
		mrfnAddVerticalCylinder(b.tank, cx, siloZ, coneTopY, siloTopY, siloR, siloR, segs, false, false)
		mrfnAddVerticalCylinder(b.steel, cx, siloZ, siloTopY, siloTopY+siloR*0.42, siloR*1.04, siloR*0.18, segs, true, true)
		// 4 steel support legs under silo.
		for k := 0; k < 4; k++ {
			a := math.Pi*0.25 + float64(k)*math.Pi*0.5
			lx := cx + siloR*0.85*math.Cos(a)
			lz := siloZ + siloR*0.85*math.Sin(a)
			mrfnAddBox(b.steel, lx, padH+(coneTopY-padH)*0.5, lz, 0.24, coneTopY-padH, 0.24)
		}
		mrfnAddHandrailRing(b.accent, cx, siloTopY, siloZ, siloR*0.95, 0.95, 8, pipeSegs)
	}

	// Inclined truss conveyor chute climbing from receiving pit to silo tops.
	convStart := mrfnVec3{-L * 0.44, padH + 0.8, W * 0.34}
	convEnd := mrfnVec3{siloX0 + (siloX1-siloX0)*0.5, siloTopY + siloR*0.55, siloZ}
	mrfnAddTrussBeam(b.steel, convStart, convEnd, 0.75, 0.08, 7)
	mrfnAddOrientedBox(b.pipe, mrfnAdd(convStart, mrfnVec3{0, 0.35, 0}), mrfnAdd(convEnd, mrfnVec3{0, 0.35, 0}), 0.85, 0.22)
	mrfnAddOrientedBox(b.accent, mrfnAdd(convStart, mrfnVec3{0, 0.62, 0}), mrfnAdd(convEnd, mrfnVec3{0, 0.62, 0}), 0.96, 0.08)

	// Exhaust scrubbers and tall stacks reaching TowerHeight on +X / -Z side.
	stackX0 := L * 0.14
	stackX1 := L * 0.40
	stackZ := -W * 0.24
	for i := 0; i < cfg.towers; i++ {
		frac := 0.5
		if cfg.towers > 1 {
			frac = float64(i) / float64(cfg.towers-1)
		}
		cx := stackX0 + (stackX1-stackX0)*frac
		cz := stackZ + (rng.Float64()-0.5)*W*0.06
		sh := H * (0.82 + 0.18*frac)
		if i == cfg.towers-1 {
			sh = H
		}
		sr := math.Max(0.45, math.Min(W*0.07, (stackX1-stackX0)/(float64(cfg.towers)*2.4+0.6)))
		// Lower scrubber drum + tall chimney stack.
		mrfnAddVerticalCylinder(b.steel, cx, cz, padH, padH+sh*0.32, sr*1.45, sr*1.38, segs, false, true)
		mrfnAddVerticalCylinder(b.steel, cx, cz, padH+sh*0.32, sh-0.35, sr*0.92, sr*0.72, pipeSegs, false, true)
		mrfnAddVerticalCylinder(b.accent, cx, cz, sh-1.4, sh-0.35, sr*0.78, sr*0.76, pipeSegs, true, true)
		// Warning beacon at stack crown reaching exact sh.
		mrfnAddSphere(b.flame, cx, sh-0.18, cz, 0.18, 0.18, 0.18, 10, 6)
	}

	// Exhaust & slurry duct pipes linking kilns to scrubbers.
	for p := 0; p < cfg.pipeCount; p++ {
		frac := 0.5
		if cfg.pipeCount > 1 {
			frac = float64(p) / float64(cfg.pipeCount-1)
		}
		px := L*0.02 + L*0.26*frac
		py := padH + math.Min(H*0.26, 4.8) + float64(p%2)*0.45
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{px, py, W * 0.22},
			{px, py, stackZ},
		}, 0.18, 8, true)
	}
}

// mrfnBuildRusted constructs a post-apocalyptic weathered wasteland fuel refinery with
// corroded corrugated vertical tanks, patched pipes, improvised cracking towers, and
// glowing red-amber warning beacons.
func mrfnBuildRusted(cfg mrfnNormalizedOpts, rng *mrfnRNG, b *mrfnBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	pipeSegs := mrfnClampSegs(segs/2, 8, 16)
	padH := math.Min(0.38, H*0.025)

	// Weathered steel-plate pad grounded at Y = 0.
	mrfnAddBox(b.steel, 0, padH*0.5, 0, L, padH, W)

	// Improvised weathered cracking towers along -Z side.
	tX0 := -L * 0.36
	tX1 := L * 0.18
	tZ := -W * 0.24
	tR := math.Min(W*0.12, (tX1-tX0)/(float64(cfg.towers)*2.5+0.8))
	tR = math.Max(tR, math.Min(L, W)*0.045)

	for i := 0; i < cfg.towers; i++ {
		frac := 0.5
		if cfg.towers > 1 {
			frac = float64(i) / float64(cfg.towers-1)
		}
		cx := tX0 + (tX1-tX0)*frac
		cz := tZ + (rng.Float64()-0.5)*W*0.08
		th := H * (0.58 + 0.24*rng.Float64())
		// Slightly crooked/weathered tower top offset.
		leanX := (rng.Float64() - 0.5) * 0.28
		leanZ := (rng.Float64() - 0.5) * 0.28
		p0 := mrfnVec3{cx, padH, cz}
		p1 := mrfnVec3{cx + leanX, padH + th, cz + leanZ}
		mrfnAddCylinder(b.steel, p0, p1, tR, tR*0.86, segs, false, true)

		// Welded patch bands in accent color.
		for k := 0; k < 3; k++ {
			pf := 0.22 + 0.25*float64(k) + (rng.Float64()-0.5)*0.05
			py := padH + th*pf
			mrfnAddVerticalCylinder(b.accent, cx+leanX*pf, cz+leanZ*pf, py-0.24, py+0.24, tR*1.04, tR*1.04, pipeSegs, true, true)
		}
		// Partial catwalk & diagonal scrap buttress struts.
		cwY := padH + th*0.55
		mrfnAddRing(b.steel, cx+leanX*0.55, cwY, cz+leanZ*0.55, tR*0.95, tR*1.48, 0.09, pipeSegs)
		mrfnAddCagedLadder(b.accent, b.steel, cx, cz, padH, padH+th*0.82, rng.Float64()*math.Pi*2, tR*1.06, 0.035)
		mrfnAddCylinder(b.steel, mrfnVec3{cx - tR*1.8, padH, cz + tR*0.6}, mrfnVec3{cx, padH + th*0.42, cz}, 0.10, 0.09, 6, false, true)
	}

	// Corroded corrugated vertical storage tanks along +Z side.
	tankX0 := -L * 0.36
	tankX1 := L * 0.36
	tankZ := W * 0.25
	tankR := math.Min(W*0.16, (tankX1-tankX0)/(float64(cfg.tanks)*2.2+0.6))
	tankR = math.Max(tankR, math.Min(L, W)*0.055)
	tankH := math.Min(H*0.36, tankR*2.4)

	for i := 0; i < cfg.tanks; i++ {
		frac := 0.5
		if cfg.tanks > 1 {
			frac = float64(i) / float64(cfg.tanks-1)
		}
		cx := tankX0 + (tankX1-tankX0)*frac
		cz := tankZ + (rng.Float64()-0.5)*W*0.05
		th := tankH * (0.85 + 0.25*rng.Float64())
		// Corrugated fluted cylinder body.
		mrfnAddCorrugatedCylinder(b.tank, cx, cz, padH, padH+th, tankR, segs, 14, tankR*0.035)
		// Conical weathered roof & top vent.
		mrfnAddVerticalCylinder(b.steel, cx, cz, padH+th, padH+th+tankR*0.32, tankR*1.05, tankR*0.12, pipeSegs, true, true)
		// Welded repair patch plates on tank wall.
		patchAng := rng.Float64() * math.Pi * 2.0
		px := cx + tankR*1.02*math.Cos(patchAng)
		pz := cz + tankR*1.02*math.Sin(patchAng)
		mrfnAddBox(b.accent, px, padH+th*0.48, pz, tankR*0.45, th*0.28, tankR*0.45)
	}

	// Patched pipework running across the yard with oversized repair sleeves.
	rackY := padH + math.Min(H*0.20, 4.0)
	for p := 0; p < cfg.pipeCount; p++ {
		frac := 0.5
		if cfg.pipeCount > 1 {
			frac = float64(p) / float64(cfg.pipeCount-1)
		}
		pz := -W*0.08 + W*0.16*frac
		py := rackY + (rng.Float64()-0.5)*0.45
		pr := math.Max(0.09, math.Min(0.22, W*0.03))
		mrfnAddPipeRun(b.pipe, []mrfnVec3{
			{-L * 0.42, py, pz},
			{0, py + (rng.Float64()-0.5)*0.25, pz},
			{L * 0.40, py, pz},
		}, pr, 8, true)
		// Patched repair sleeve collar in accent color.
		sleeveX := -L*0.30 + L*0.60*rng.Float64()
		mrfnAddCylinder(b.accent, mrfnVec3{sleeveX - 0.45, py, pz}, mrfnVec3{sleeveX + 0.45, py, pz}, pr*1.32, pr*1.32, 8, true, true)
	}
	// Scrap pipe-rack supports.
	for _, bx := range []float64{-L * 0.36, -L * 0.12, L * 0.12, L * 0.36} {
		mrfnAddBox(b.steel, bx, padH+(rackY-padH)*0.5, -W*0.10, 0.22, rackY-padH, 0.22)
		mrfnAddBox(b.steel, bx, padH+(rackY-padH)*0.5, W*0.10, 0.22, rackY-padH, 0.22)
		mrfnAddBox(b.steel, bx, rackY-0.18, 0, 0.24, 0.24, W*0.22)
	}

	// Tall rusted lattice beacon/flare mast at (+X, -Z) reaching exact TowerHeight.
	mastX := L * 0.38
	mastZ := -W * 0.30
	flameH := math.Max(1.2, H*0.09)
	mastTopY := H - flameH
	mrfnAddTrussColumn(b.steel, mastX, mastZ, padH, mastTopY, math.Max(0.65, math.Min(L, W)*0.048), 0.065, 6)
	mrfnAddVerticalCylinder(b.pipe, mastX, mastZ, padH, mastTopY, 0.18, 0.14, 8, false, true)
	// Sputtering pilot flame at top reaching exact Y = H.
	mrfnAddFlamePlume(b.flame, mastX, mastTopY, mastZ, 0.28, flameH, pipeSegs, rng)
	// Red-amber warning beacons mounted along the mast & yard corner.
	for _, frac := range []float64{0.45, 0.72} {
		by := padH + mastTopY*frac
		mrfnAddSphere(b.flame, mastX+0.85, by, mastZ, 0.20, 0.20, 0.20, 10, 6)
		mrfnAddBox(b.accent, mastX+0.42, by, mastZ, 0.85, 0.10, 0.10)
	}
}

// --- Geometry primitives ---

type mrfnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrfnSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrfnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrfnSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrfnSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mrfnVec3 struct {
	x, y, z float64
}

func mrfnAdd(a, b mrfnVec3) mrfnVec3 { return mrfnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrfnSub(a, b mrfnVec3) mrfnVec3 { return mrfnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrfnScale(a mrfnVec3, s float64) mrfnVec3 { return mrfnVec3{a.x * s, a.y * s, a.z * s} }

func mrfnCross(a, b mrfnVec3) mrfnVec3 {
	return mrfnVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrfnUnit(a mrfnVec3) mrfnVec3 {
	nx, ny, nz := mrfnNormalize3(a.x, a.y, a.z)
	return mrfnVec3{nx, ny, nz}
}

func mrfnOrthoBasis(axis mrfnVec3) (mrfnVec3, mrfnVec3, mrfnVec3) {
	w := mrfnUnit(axis)
	ref := mrfnVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrfnVec3{1, 0, 0}
	}
	u := mrfnUnit(mrfnCross(ref, w))
	v := mrfnUnit(mrfnCross(w, u))
	return u, v, w
}

// mrfnAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mrfnAddBox(m *mrfnSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 [3]float64, nx, ny, nz float64) {
		va := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		vb := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		vc := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
		vd := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
		m.AddQuad(va, vb, vc, vd)
	}

	// +X
	addFace([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1, 0, 0)
	// -X
	addFace([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, -1, 0, 0)
	// +Y
	addFace([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 1, 0)
	// -Y
	addFace([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, -1, 0)
	// +Z
	addFace([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, 1)
	// -Z
	addFace([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, -1)
}

// mrfnAddOrientedBox appends a rectangular beam from p0 to p1 with cross-section (width x height).
func mrfnAddOrientedBox(m *mrfnSubmesh, p0, p1 mrfnVec3, width, height float64) {
	axis := mrfnSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 1e-8 || height <= 1e-8 {
		return
	}
	u, v, w := mrfnOrthoBasis(axis)
	hu := mrfnScale(u, width*0.5)
	hv := mrfnScale(v, height*0.5)

	c00 := mrfnSub(mrfnSub(p0, hu), hv)
	c10 := mrfnSub(mrfnAdd(p0, hu), hv)
	c11 := mrfnAdd(mrfnAdd(p0, hu), hv)
	c01 := mrfnAdd(mrfnSub(p0, hu), hv)

	d00 := mrfnSub(mrfnSub(p1, hu), hv)
	d10 := mrfnSub(mrfnAdd(p1, hu), hv)
	d11 := mrfnAdd(mrfnAdd(p1, hu), hv)
	d01 := mrfnAdd(mrfnSub(p1, hu), hv)

	addFace := func(a, b, c, d, n mrfnVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddQuad(va, vd, vc, vb)
	}

	// Four side faces + two end caps.
	addFace(c10, d10, d11, c11, u)
	addFace(d00, c00, c01, d01, mrfnScale(u, -1))
	addFace(c01, c11, d11, d01, v)
	addFace(d00, d10, c10, c00, mrfnScale(v, -1))
	addFace(d00, d01, d11, d10, w)
	addFace(c00, c10, c11, c01, mrfnScale(w, -1))
}

// mrfnAddCylinder appends an oriented cylinder/frustum along p0 -> p1 with outward normals and UVs.
func mrfnAddCylinder(m *mrfnSubmesh, p0, p1 mrfnVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mrfnSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mrfnOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mrfnVec3, rad, angle float64) mrfnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mrfnAdd(base, mrfnAdd(mrfnScale(uAxis, rad*c), mrfnScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mrfnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mrfnAdd(mrfnScale(uAxis, c), mrfnScale(vAxis, s))
		return mrfnUnit(mrfnAdd(mrfnScale(radDir, nr), mrfnScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddQuad(va, vb, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mrfnScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func mrfnAddVerticalCylinder(m *mrfnSubmesh, cx, cz, y0, y1, r0, r1 float64, sides int, capBottom, capTop bool) {
	mrfnAddCylinder(m, mrfnVec3{cx, y0, cz}, mrfnVec3{cx, y1, cz}, r0, r1, sides, capBottom, capTop)
}

// mrfnAddCorrugatedCylinder builds a vertical cylindrical tank with corrugated ribs.
func mrfnAddCorrugatedCylinder(m *mrfnSubmesh, cx, cz, y0, y1, baseR float64, segs, flutes int, amp float64) {
	if segs < 8 || y1 <= y0 {
		return
	}
	steps := segs * 2
	if steps > 64 {
		steps = 64
	}
	for s := 0; s < steps; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(steps)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(steps)
		u0 := float64(s) / float64(steps)
		u1 := float64(s+1) / float64(steps)
		r0 := baseR + amp*math.Cos(float64(flutes)*t0)
		r1 := baseR + amp*math.Cos(float64(flutes)*t1)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		va := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, c0, 0, s0, u0, 0)
		vb := m.AddVertex(cx+r1*c1, y0, cz+r1*s1, c1, 0, s1, u1, 0)
		vc := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, c1, 0, s1, u1, 1)
		vd := m.AddVertex(cx+r0*c0, y1, cz+r0*s0, c0, 0, s0, u0, 1)
		m.AddQuad(va, vd, vc, vb)
	}
}

// mrfnAddSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mrfnAddSphere(m *mrfnSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 || rings < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(r)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(r+1)/float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			n00x, n00y, n00z := cp0*ct0, sp0, cp0*st0
			n10x, n10y, n10z := cp0*ct1, sp0, cp0*st1
			n11x, n11y, n11z := cp1*ct1, sp1, cp1*st1
			n01x, n01y, n01z := cp1*ct0, sp1, cp1*st0

			va := m.AddVertex(cx+rx*n00x, cy+ry*n00y, cz+rz*n00z, n00x/rx, n00y/ry, n00z/rz, u0, v0)
			vb := m.AddVertex(cx+rx*n10x, cy+ry*n10y, cz+rz*n10z, n10x/rx, n10y/ry, n10z/rz, u1, v0)
			vc := m.AddVertex(cx+rx*n11x, cy+ry*n11y, cz+rz*n11z, n11x/rx, n11y/ry, n11z/rz, u1, v1)
			vd := m.AddVertex(cx+rx*n01x, cy+ry*n01y, cz+rz*n01z, n01x/rx, n01y/ry, n01z/rz, u0, v1)

			if r > 0 {
				m.AddTri(va, vd, vc)
			}
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mrfnAddDome appends an upper hemispherical dome with base at y0.
func mrfnAddDome(m *mrfnSubmesh, cx, y0, cz, r, h float64, segs int, ringsF float64) {
	rings := int(ringsF)
	if rings < 3 {
		rings = 3
	}
	for ri := 0; ri < rings; ri++ {
		phi0 := 0.5 * math.Pi * float64(ri) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(ri+1) / float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(ri) / float64(rings)
		v1 := float64(ri+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+r*cp0*c0, y0+h*sp0, cz+r*cp0*s0, cp0*c0, sp0, cp0*s0, u0, v0)
			vb := m.AddVertex(cx+r*cp0*c1, y0+h*sp0, cz+r*cp0*s1, cp0*c1, sp0, cp0*s1, u1, v0)
			vc := m.AddVertex(cx+r*cp1*c1, y0+h*sp1, cz+r*cp1*s1, cp1*c1, sp1, cp1*s1, u1, v1)
			vd := m.AddVertex(cx+r*cp1*c0, y0+h*sp1, cz+r*cp1*s0, cp1*c0, sp1, cp1*s0, u0, v1)

			m.AddTri(va, vd, vc)
			if ri < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mrfnAddRing appends a flat annular horizontal ring (catwalk/collar) from y to y+thickness.
func mrfnAddRing(m *mrfnSubmesh, cx, y, cz, innerR, outerR, thickness float64, segs int) {
	if outerR <= innerR || thickness <= 0 || segs < 6 {
		return
	}
	y1 := y + thickness
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		// Top face (+Y)
		ta := m.AddVertex(cx+innerR*c0, y1, cz+innerR*s0, 0, 1, 0, u0, 0)
		tb := m.AddVertex(cx+outerR*c0, y1, cz+outerR*s0, 0, 1, 0, u0, 1)
		tc := m.AddVertex(cx+outerR*c1, y1, cz+outerR*s1, 0, 1, 0, u1, 1)
		td := m.AddVertex(cx+innerR*c1, y1, cz+innerR*s1, 0, 1, 0, u1, 0)
		m.AddQuad(ta, td, tc, tb)

		// Bottom face (-Y)
		ba := m.AddVertex(cx+innerR*c0, y, cz+innerR*s0, 0, -1, 0, u0, 0)
		bb := m.AddVertex(cx+outerR*c0, y, cz+outerR*s0, 0, -1, 0, u0, 1)
		bc := m.AddVertex(cx+outerR*c1, y, cz+outerR*s1, 0, -1, 0, u1, 1)
		bd := m.AddVertex(cx+innerR*c1, y, cz+innerR*s1, 0, -1, 0, u1, 0)
		m.AddQuad(ba, bb, bc, bd)

		// Outer rim
		oa := m.AddVertex(cx+outerR*c0, y, cz+outerR*s0, c0, 0, s0, u0, 0)
		ob := m.AddVertex(cx+outerR*c1, y, cz+outerR*s1, c1, 0, s1, u1, 0)
		oc := m.AddVertex(cx+outerR*c1, y1, cz+outerR*s1, c1, 0, s1, u1, 1)
		od := m.AddVertex(cx+outerR*c0, y1, cz+outerR*s0, c0, 0, s0, u0, 1)
		m.AddQuad(oa, od, oc, ob)

		// Inner rim
		ia := m.AddVertex(cx+innerR*c0, y, cz+innerR*s0, -c0, 0, -s0, u0, 0)
		ib := m.AddVertex(cx+innerR*c1, y, cz+innerR*s1, -c1, 0, -s1, u1, 0)
		ic := m.AddVertex(cx+innerR*c1, y1, cz+innerR*s1, -c1, 0, -s1, u1, 1)
		id := m.AddVertex(cx+innerR*c0, y1, cz+innerR*s0, -c0, 0, -s0, u0, 1)
		m.AddQuad(ia, ib, ic, id)
	}
}

// mrfnAddHandrailRing adds circular safety handrails (stanchions + top/mid rails).
func mrfnAddHandrailRing(m *mrfnSubmesh, cx, y, cz, radius, height float64, posts, segs int) {
	if posts < 4 {
		posts = 4
	}
	railR := 0.032
	for i := 0; i < posts; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(posts)
		px := cx + radius*math.Cos(a)
		pz := cz + radius*math.Sin(a)
		mrfnAddVerticalCylinder(m, px, pz, y, y+height, railR, railR, 6, false, true)
	}
	railSegs := mrfnClampSegs(segs, 8, 24)
	for _, frac := range []float64{0.52, 1.0} {
		ry := y + height*frac
		for s := 0; s < railSegs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(railSegs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(railSegs)
			p0 := mrfnVec3{cx + radius*math.Cos(a0), ry, cz + radius*math.Sin(a0)}
			p1 := mrfnVec3{cx + radius*math.Cos(a1), ry, cz + radius*math.Sin(a1)}
			mrfnAddCylinder(m, p0, p1, railR*0.85, railR*0.85, 6, false, false)
		}
	}
}

// mrfnAddRectHandrail adds perimeter safety rails around a rectangular deck.
func mrfnAddRectHandrail(m *mrfnSubmesh, cx, y, cz, sx, sz, height, railR float64) {
	hx, hz := sx*0.5, sz*0.5
	corners := []mrfnVec3{
		{cx - hx, y, cz - hz},
		{cx + hx, y, cz - hz},
		{cx + hx, y, cz + hz},
		{cx - hx, y, cz + hz},
	}
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		for _, frac := range []float64{0.52, 1.0} {
			p0 := mrfnVec3{c0.x, y + height*frac, c0.z}
			p1 := mrfnVec3{c1.x, y + height*frac, c1.z}
			mrfnAddCylinder(m, p0, p1, railR, railR, 6, true, true)
		}
		// Intermediate stanchions every ~2.5m.
		edgeLen := math.Hypot(c1.x-c0.x, c1.z-c0.z)
		steps := int(math.Max(2, math.Round(edgeLen/2.5)))
		for k := 0; k < steps; k++ {
			t := float64(k) / float64(steps)
			px := c0.x + (c1.x-c0.x)*t
			pz := c0.z + (c1.z-c0.z)*t
			mrfnAddVerticalCylinder(m, px, pz, y, y+height, railR, railR, 6, false, true)
		}
	}
}

// mrfnAddCagedLadder adds a vertical industrial ladder with rungs and safety cage hoops.
func mrfnAddCagedLadder(cageM, railM *mrfnSubmesh, cx, cz, y0, y1, angle, offsetR, railR float64) {
	if y1 <= y0+0.5 {
		return
	}
	dx, dz := math.Cos(angle), math.Sin(angle)
	tx, tz := -dz, dx
	halfW := 0.24
	baseX := cx + dx*offsetR
	baseZ := cz + dz*offsetR

	// Twin side stiles.
	for _, sign := range []float64{-1, 1} {
		sx := baseX + tx*halfW*sign
		sz := baseZ + tz*halfW*sign
		mrfnAddVerticalCylinder(railM, sx, sz, y0, y1, railR, railR, 6, false, true)
	}
	// Horizontal rungs every 0.45m.
	rungStep := 0.45
	for y := y0 + 0.35; y < y1-0.1; y += rungStep {
		p0 := mrfnVec3{baseX - tx*halfW, y, baseZ - tz*halfW}
		p1 := mrfnVec3{baseX + tx*halfW, y, baseZ + tz*halfW}
		mrfnAddCylinder(railM, p0, p1, railR*0.72, railR*0.72, 6, false, false)
	}
	// Safety cage hoops starting above 2.2m.
	cageStart := y0 + 2.2
	if cageStart < y1-0.6 {
		cageR := 0.38
		cageCX := baseX + dx*cageR*0.85
		cageCZ := baseZ + dz*cageR*0.85
		for y := cageStart; y <= y1-0.2; y += 1.35 {
			mrfnAddRing(cageM, cageCX, y, cageCZ, cageR-0.03, cageR+0.03, 0.05, 10)
		}
		// 3 vertical cage straps.
		for _, offAng := range []float64{-0.7, 0.0, 0.7} {
			a := angle + offAng
			px := cageCX + cageR*math.Cos(a)
			pz := cageCZ + cageR*math.Sin(a)
			mrfnAddVerticalCylinder(cageM, px, pz, cageStart, y1-0.1, 0.022, 0.022, 6, false, true)
		}
	}
}

// mrfnAddPipeRun builds a multi-segment cylindrical pipe with joint spheres and optional flanges.
func mrfnAddPipeRun(m *mrfnSubmesh, pts []mrfnVec3, radius float64, segs int, flanges bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		mrfnAddCylinder(m, p0, p1, radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			mrfnAddSphere(m, p0.x, p0.y, p0.z, radius*1.04, radius*1.04, radius*1.04, segs, 6)
		}
		if flanges {
			seg := mrfnSub(p1, p0)
			segLen := math.Sqrt(seg.x*seg.x + seg.y*seg.y + seg.z*seg.z)
			if segLen > radius*6.0 {
				dir := mrfnUnit(seg)
				for _, frac := range []float64{0.25, 0.75} {
					fc := mrfnAdd(p0, mrfnScale(seg, frac))
					mrfnAddCylinder(m, mrfnSub(fc, mrfnScale(dir, radius*0.28)), mrfnAdd(fc, mrfnScale(dir, radius*0.28)), radius*1.32, radius*1.32, segs, true, true)
				}
			}
		}
	}
}

// mrfnAddTrussColumn builds a 4-post open steel lattice tower with X-bracing.
func mrfnAddTrussColumn(m *mrfnSubmesh, cx, cz, y0, y1, halfW, memberR float64, bays int) {
	if y1 <= y0 || bays < 1 {
		return
	}
	offs := [][2]float64{{-halfW, -halfW}, {halfW, -halfW}, {halfW, halfW}, {-halfW, halfW}}
	for _, o := range offs {
		mrfnAddCylinder(m, mrfnVec3{cx + o[0], y0, cz + o[1]}, mrfnVec3{cx + o[0]*0.72, y1, cz + o[1]*0.72}, memberR, memberR*0.85, 6, true, true)
	}
	bayH := (y1 - y0) / float64(bays)
	for b := 0; b < bays; b++ {
		by0 := y0 + float64(b)*bayH
		by1 := y0 + float64(b+1)*bayH
		s0 := 1.0 - 0.28*float64(b)/float64(bays)
		s1 := 1.0 - 0.28*float64(b+1)/float64(bays)
		for f := 0; f < 4; f++ {
			o0 := offs[f]
			o1 := offs[(f+1)%4]
			p00 := mrfnVec3{cx + o0[0]*s0, by0, cz + o0[1]*s0}
			p10 := mrfnVec3{cx + o1[0]*s0, by0, cz + o1[1]*s0}
			p01 := mrfnVec3{cx + o0[0]*s1, by1, cz + o0[1]*s1}
			p11 := mrfnVec3{cx + o1[0]*s1, by1, cz + o1[1]*s1}
			mrfnAddCylinder(m, p01, p11, memberR*0.7, memberR*0.7, 6, false, false)
			mrfnAddCylinder(m, p00, p11, memberR*0.6, memberR*0.6, 6, false, false)
			mrfnAddCylinder(m, p10, p01, memberR*0.6, memberR*0.6, 6, false, false)
		}
	}
}

// mrfnAddTrussBeam builds an inclined 4-chord open lattice boom/truss between p0 and p1.
func mrfnAddTrussBeam(m *mrfnSubmesh, p0, p1 mrfnVec3, halfW, memberR float64, bays int) {
	axis := mrfnSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 || bays < 1 {
		return
	}
	u, v, _ := mrfnOrthoBasis(axis)
	corner := func(base mrfnVec3, su, sv, scale float64) mrfnVec3 {
		return mrfnAdd(base, mrfnAdd(mrfnScale(u, su*halfW*scale), mrfnScale(v, sv*halfW*scale)))
	}
	signs := [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range signs {
		mrfnAddCylinder(m, corner(p0, s[0], s[1], 1.0), corner(p1, s[0], s[1], 0.65), memberR, memberR*0.85, 6, true, true)
	}
	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		c0 := mrfnAdd(p0, mrfnScale(axis, t0))
		c1 := mrfnAdd(p0, mrfnScale(axis, t1))
		sc0 := 1.0 - 0.35*t0
		sc1 := 1.0 - 0.35*t1
		for f := 0; f < 4; f++ {
			sA := signs[f]
			sB := signs[(f+1)%4]
			q00 := corner(c0, sA[0], sA[1], sc0)
			q10 := corner(c0, sB[0], sB[1], sc0)
			q01 := corner(c1, sA[0], sA[1], sc1)
			q11 := corner(c1, sB[0], sB[1], sc1)
			mrfnAddCylinder(m, q01, q11, memberR*0.65, memberR*0.65, 6, false, false)
			mrfnAddCylinder(m, q00, q11, memberR*0.55, memberR*0.55, 6, false, false)
			mrfnAddCylinder(m, q10, q01, memberR*0.55, memberR*0.55, 6, false, false)
		}
	}
}

// mrfnAddFlamePlume appends a sculpted multi-tiered emissive pilot flame plume reaching y0 + height.
func mrfnAddFlamePlume(m *mrfnSubmesh, cx, y0, cz, baseR, height float64, segs int, rng *mrfnRNG) {
	if height <= 0 || baseR <= 0 {
		return
	}
	tiers := 5
	twist := rng.Float64() * math.Pi * 2.0
	profileR := []float64{0.45, 1.0, 0.82, 0.48, 0.18, 0.0}
	for i := 0; i < tiers; i++ {
		f0 := float64(i) / float64(tiers)
		f1 := float64(i+1) / float64(tiers)
		off0X := baseR * 0.16 * math.Sin(f0*math.Pi+twist)
		off0Z := baseR * 0.16 * math.Cos(f0*math.Pi+twist)
		off1X := baseR * 0.16 * math.Sin(f1*math.Pi+twist)
		off1Z := baseR * 0.16 * math.Cos(f1*math.Pi+twist)
		if i == tiers-1 {
			off1X, off1Z = 0, 0
		}
		p0 := mrfnVec3{cx + off0X, y0 + height*f0, cz + off0Z}
		p1 := mrfnVec3{cx + off1X, y0 + height*f1, cz + off1Z}
		mrfnAddCylinder(m, p0, p1, baseR*profileR[i], baseR*profileR[i+1], segs, i == 0, false)
	}
}

// --- Helpers ---

func mrfnClampSegs(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrfnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mrfnRNG struct {
	state uint64
}

func mrfnNewRNG(seed int64) *mrfnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrfnRNG{state: s}
}

func (r *mrfnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrfnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrfnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrfnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrfnCleanZero(v[0]), mrfnCleanZero(v[1]), mrfnCleanZero(v[2])}
}

func mrfnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrfnParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mrfnSRGBToLinear(float64(r) / 255.0),
		mrfnSRGBToLinear(float64(g) / 255.0),
		mrfnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrfnSRGBToLinear(c float64) float64 {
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

func mrfnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrefinery-*.tmp")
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
