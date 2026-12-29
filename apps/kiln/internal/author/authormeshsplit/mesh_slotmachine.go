package authormeshsplit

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
	msltDefaultPreset     = "vegas"
	msltDefaultWidth      = 0.62
	msltDefaultDepth      = 0.56
	msltDefaultHeight     = 1.72
	msltDefaultReels      = 3
	msltDefaultLeverAngle = 22.0
	msltDefaultStool      = false
	msltDefaultSegments   = 20
	msltDefaultSeed       = int64(1)

	msltMinReels      = 1
	msltMaxReels      = 5
	msltMinLeverAngle = -15.0
	msltMaxLeverAngle = 75.0
	msltMinSegments   = 8
	msltMaxSegments   = 64
)

// MeshSlotmachineOptions configures BuildMeshSlotmachine and WriteMeshSlotmachineGLB.
type MeshSlotmachineOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	Reels        int
	LeverAngle   float64
	Stool        bool
	Segments     int
	Seed         int64
	CabinetColor string
	ChromeColor  string
	ReelColor    string
	NeonAColor   string
	NeonBColor   string
}

// DefaultMeshSlotmachineOptions returns the default procedural casino/arcade slot machine generator options.
func DefaultMeshSlotmachineOptions() MeshSlotmachineOptions {
	return MeshSlotmachineOptions{
		Preset:       msltDefaultPreset,
		Width:        msltDefaultWidth,
		Depth:        msltDefaultDepth,
		Height:       msltDefaultHeight,
		Reels:        msltDefaultReels,
		LeverAngle:   msltDefaultLeverAngle,
		Stool:        msltDefaultStool,
		Segments:     msltDefaultSegments,
		Seed:         msltDefaultSeed,
		CabinetColor: "",
		ChromeColor:  "",
		ReelColor:    "",
		NeonAColor:   "",
		NeonBColor:   "",
	}
}

// MeshSlotmachineReport summarizes a BuildMeshSlotmachine or WriteMeshSlotmachineGLB run.
type MeshSlotmachineReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Reels      int        `json:"reels"`
	LeverAngle float64    `json:"leverAngle"`
	Stool      bool       `json:"stool"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type msltNormalizedOpts struct {
	preset       string
	width        float64
	depth        float64
	height       float64
	reels        int
	leverAngle   float64
	stool        bool
	segments     int
	seed         int64
	cabinetColor [3]float64
	chromeColor  [3]float64
	reelColor    [3]float64
	neonAColor   [3]float64
	neonBColor   [3]float64
}

func msltPresetDefaults(preset string) (cabinet, chrome, reel, neonA, neonB string) {
	switch preset {
	case "modern":
		return "#181c24", "#cfd5de", "#101828", "#00d8ff", "#ff2a85"
	case "antique":
		return "#2b2824", "#c99b3b", "#ebe0c4", "#ffb838", "#c82c24"
	case "pachinko":
		return "#1e2a3a", "#d8dde4", "#1a2838", "#ff3868", "#ffd028"
	case "cyberpunk":
		return "#14161e", "#363d4a", "#0d1828", "#00f0ff", "#ff18a8"
	default: // vegas
		return "#b81820", "#e2e6ec", "#f5f0e2", "#ffaa18", "#ff2430"
	}
}

func msltNormalizeOptions(opts MeshSlotmachineOptions) (msltNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msltDefaultPreset
	}
	switch preset {
	case "vegas", "modern", "antique", "pachinko", "cyberpunk":
	default:
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: unsupported preset %q (want vegas, modern, antique, pachinko, or cyberpunk)", opts.Preset)
	}

	if !msltIsFinite(opts.Width) || opts.Width <= 0 {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: width must be finite and > 0, got %v", opts.Width)
	}
	if !msltIsFinite(opts.Depth) || opts.Depth <= 0 {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !msltIsFinite(opts.Height) || opts.Height <= 0 {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Reels < msltMinReels || opts.Reels > msltMaxReels {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: reels must be in [%d, %d], got %d", msltMinReels, msltMaxReels, opts.Reels)
	}
	if !msltIsFinite(opts.LeverAngle) || opts.LeverAngle < msltMinLeverAngle || opts.LeverAngle > msltMaxLeverAngle {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: lever-angle must be in [%.0f, %.0f], got %v", msltMinLeverAngle, msltMaxLeverAngle, opts.LeverAngle)
	}
	if opts.Segments < msltMinSegments || opts.Segments > msltMaxSegments {
		return msltNormalizedOpts{}, fmt.Errorf("gen mesh slotmachine: segments must be in [%d, %d], got %d", msltMinSegments, msltMaxSegments, opts.Segments)
	}

	defCab, defChr, defReel, defNA, defNB := msltPresetDefaults(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := msltParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	cabCol, err := parseOrDefault(opts.CabinetColor, defCab, "cabinet-color")
	if err != nil {
		return msltNormalizedOpts{}, err
	}
	chrCol, err := parseOrDefault(opts.ChromeColor, defChr, "chrome-color")
	if err != nil {
		return msltNormalizedOpts{}, err
	}
	reelCol, err := parseOrDefault(opts.ReelColor, defReel, "reel-color")
	if err != nil {
		return msltNormalizedOpts{}, err
	}
	neonACol, err := parseOrDefault(opts.NeonAColor, defNA, "neon-a")
	if err != nil {
		return msltNormalizedOpts{}, err
	}
	neonBCol, err := parseOrDefault(opts.NeonBColor, defNB, "neon-b")
	if err != nil {
		return msltNormalizedOpts{}, err
	}

	return msltNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		reels:        opts.Reels,
		leverAngle:   opts.LeverAngle,
		stool:        opts.Stool,
		segments:     opts.Segments,
		seed:         opts.Seed,
		cabinetColor: cabCol,
		chromeColor:  chrCol,
		reelColor:    reelCol,
		neonAColor:   neonACol,
		neonBColor:   neonBCol,
	}, nil
}

type msltParts struct {
	cabinet *msltSubmesh
	chrome  *msltSubmesh
	reel    *msltSubmesh
	glass   *msltSubmesh
	accent  *msltSubmesh
	neonA   *msltSubmesh
	neonB   *msltSubmesh
}

// BuildMeshSlotmachine constructs a deterministic procedural casino or arcade slot machine model.
func BuildMeshSlotmachine(opts MeshSlotmachineOptions) (*scenemodel.Built, MeshSlotmachineReport, error) {
	cfg, err := msltNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSlotmachineReport{}, err
	}

	rng := msltNewRNG(cfg.seed)
	mp := &msltParts{
		cabinet: &msltSubmesh{},
		chrome:  &msltSubmesh{},
		reel:    &msltSubmesh{},
		glass:   &msltSubmesh{},
		accent:  &msltSubmesh{},
		neonA:   &msltSubmesh{},
		neonB:   &msltSubmesh{},
	}

	switch cfg.preset {
	case "vegas":
		msltBuildVegas(cfg, rng, mp)
	case "modern":
		msltBuildModern(cfg, rng, mp)
	case "antique":
		msltBuildAntique(cfg, rng, mp)
	case "pachinko":
		msltBuildPachinko(cfg, rng, mp)
	case "cyberpunk":
		msltBuildCyberpunk(cfg, rng, mp)
	}

	if cfg.stool {
		seatH := math.Min(0.70, cfg.height*0.42)
		if seatH < 0.25 {
			seatH = cfg.height * 0.42
		}
		seatR := math.Min(0.20, cfg.width*0.30)
		stoolZ := cfg.depth*0.5 + seatR*1.45 + 0.14
		msltAddCasinoStool(mp.chrome, mp.accent, mp.neonA, 0, stoolZ, seatH, seatR, cfg.segments)
	}

	// Ground the entire assembly cleanly at Y = 0.
	allSubmeshes := []*msltSubmesh{mp.cabinet, mp.chrome, mp.reel, mp.glass, mp.accent, mp.neonA, mp.neonB}
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := msltBuildMaterials(cfg)
	type subMat struct {
		sub *msltSubmesh
		mat scenemodel.Material
	}
	entries := []subMat{
		{mp.cabinet, mats.cabinet},
		{mp.chrome, mats.chrome},
		{mp.reel, mats.reel},
		{mp.glass, mats.glass},
		{mp.accent, mats.accent},
		{mp.neonA, mats.neonA},
		{mp.neonB, mats.neonB},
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
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("slotmachine")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSlotmachineReport{}, fmt.Errorf("gen mesh slotmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"slotmachine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "slotmachine",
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

	rep := MeshSlotmachineReport{
		Preset:     cfg.preset,
		Width:      cfg.width,
		Depth:      cfg.depth,
		Height:     cfg.height,
		Reels:      cfg.reels,
		LeverAngle: cfg.leverAngle,
		Stool:      cfg.stool,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  msltCleanVec3(bMin),
		BoundsMax:  msltCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSlotmachineGLB generates a procedural slot machine prop and writes it atomically to outPath.
func WriteMeshSlotmachineGLB(outPath string, opts MeshSlotmachineOptions) (MeshSlotmachineReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSlotmachineReport{}, errors.New("gen mesh slotmachine: output path is required")
	}

	built, rep, err := BuildMeshSlotmachine(opts)
	if err != nil {
		return MeshSlotmachineReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSlotmachineReport{}, fmt.Errorf("gen mesh slotmachine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSlotmachineReport{}, fmt.Errorf("gen mesh slotmachine: mkdir: %w", err)
	}
	if err := msltWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSlotmachineReport{}, fmt.Errorf("gen mesh slotmachine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type msltMaterialSet struct {
	cabinet scenemodel.Material
	chrome  scenemodel.Material
	reel    scenemodel.Material
	glass   scenemodel.Material
	accent  scenemodel.Material
	neonA   scenemodel.Material
	neonB   scenemodel.Material
}

func msltBuildMaterials(cfg msltNormalizedOpts) msltMaterialSet {
	cabRough := float32(0.24)
	cabMetal := float32(0.18)
	cabCoat := float32(0.65)
	chrRough := float32(0.12)
	chrMetal := float32(0.94)
	reelRough := float32(0.32)
	reelMetal := float32(0.06)
	accentColor := math3d.Vec4{X: 0.04, Y: 0.042, Z: 0.048, W: 1.0}
	accentRough := float32(0.45)
	emissiveGain := float32(2.1)

	switch cfg.preset {
	case "modern":
		cabRough = 0.28
		cabMetal = 0.35
		cabCoat = 0.50
		chrRough = 0.18
		chrMetal = 0.88
		reelRough = 0.14
		reelMetal = 0.05
		emissiveGain = 2.4
	case "antique":
		cabRough = 0.56
		cabMetal = 0.62
		cabCoat = 0.08
		chrRough = 0.28
		chrMetal = 0.86
		reelRough = 0.52
		reelMetal = 0.04
		accentColor = math3d.Vec4{X: 0.12, Y: 0.06, Z: 0.03, W: 1.0}
		accentRough = 0.42
		emissiveGain = 1.4
	case "pachinko":
		cabRough = 0.30
		cabMetal = 0.22
		cabCoat = 0.55
		chrRough = 0.14
		chrMetal = 0.92
		reelRough = 0.36
		reelMetal = 0.10
		emissiveGain = 2.2
	case "cyberpunk":
		cabRough = 0.34
		cabMetal = 0.68
		cabCoat = 0.35
		chrRough = 0.24
		chrMetal = 0.86
		reelRough = 0.16
		reelMetal = 0.18
		accentColor = math3d.Vec4{X: 0.025, Y: 0.03, Z: 0.04, W: 1.0}
		accentRough = 0.38
		emissiveGain = 2.8
	}

	return msltMaterialSet{
		cabinet: scenemodel.Material{
			Name: "slotmachine_cabinet",
			BaseColor: math3d.Vec4{
				X: float32(cfg.cabinetColor[0]),
				Y: float32(cfg.cabinetColor[1]),
				Z: float32(cfg.cabinetColor[2]),
				W: 1.0,
			},
			Roughness:          cabRough,
			Metallic:           cabMetal,
			Clearcoat:          cabCoat,
			ClearcoatRoughness: 0.10,
		},
		chrome: scenemodel.Material{
			Name: "slotmachine_chrome",
			BaseColor: math3d.Vec4{
				X: float32(cfg.chromeColor[0]),
				Y: float32(cfg.chromeColor[1]),
				Z: float32(cfg.chromeColor[2]),
				W: 1.0,
			},
			Roughness: chrRough,
			Metallic:  chrMetal,
		},
		reel: scenemodel.Material{
			Name: "slotmachine_reel",
			BaseColor: math3d.Vec4{
				X: float32(cfg.reelColor[0]),
				Y: float32(cfg.reelColor[1]),
				Z: float32(cfg.reelColor[2]),
				W: 1.0,
			},
			Roughness:          reelRough,
			Metallic:           reelMetal,
			Clearcoat:          0.25,
			ClearcoatRoughness: 0.16,
		},
		glass: scenemodel.Material{
			Name:               "slotmachine_glass",
			BaseColor:          math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.94, W: 0.26},
			Roughness:          0.06,
			Metallic:           0.0,
			IOR:                1.5,
			Clearcoat:          0.85,
			ClearcoatRoughness: 0.05,
			AlphaMode:          render3d.AlphaBlend,
			DoubleSided:        true,
		},
		accent: scenemodel.Material{
			Name:               "slotmachine_accent",
			BaseColor:          accentColor,
			Roughness:          accentRough,
			Metallic:           0.06,
			Clearcoat:          0.22,
			ClearcoatRoughness: 0.18,
		},
		neonA: scenemodel.Material{
			Name: "slotmachine_neon_a",
			BaseColor: math3d.Vec4{
				X: float32(cfg.neonAColor[0]),
				Y: float32(cfg.neonAColor[1]),
				Z: float32(cfg.neonAColor[2]),
				W: 1.0,
			},
			Roughness:          0.14,
			Metallic:           0.0,
			Clearcoat:          0.45,
			ClearcoatRoughness: 0.08,
			Emissive: math3d.Vec3{
				X: float32(cfg.neonAColor[0]) * emissiveGain,
				Y: float32(cfg.neonAColor[1]) * emissiveGain,
				Z: float32(cfg.neonAColor[2]) * emissiveGain,
			},
		},
		neonB: scenemodel.Material{
			Name: "slotmachine_neon_b",
			BaseColor: math3d.Vec4{
				X: float32(cfg.neonBColor[0]),
				Y: float32(cfg.neonBColor[1]),
				Z: float32(cfg.neonBColor[2]),
				W: 1.0,
			},
			Roughness:          0.14,
			Metallic:           0.0,
			Clearcoat:          0.45,
			ClearcoatRoughness: 0.08,
			Emissive: math3d.Vec3{
				X: float32(cfg.neonBColor[0]) * emissiveGain,
				Y: float32(cfg.neonBColor[1]) * emissiveGain,
				Z: float32(cfg.neonBColor[2]) * emissiveGain,
			},
		},
	}
}

// msltBuildVegas constructs a classic glossy red-and-chrome Las Vegas one-armed bandit slot machine.
func msltBuildVegas(cfg msltNormalizedOpts, rng *msltRNG, mp *msltParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Weighted pedestal base with chrome kickplate.
	msltAddBox(mp.accent, 0, 0.020*H, 0, W*1.02, 0.040*H, D*1.02)
	msltAddBox(mp.chrome, 0, 0.048*H, 0, W*1.00, 0.018*H, D*1.00)
	msltAddTaperedBox(mp.cabinet, -W*0.48, W*0.48, 0.055*H, 0.38*H, -D*0.48, D*0.46, -D*0.46, D*0.42)
	// Front pedestal decorative chrome frame.
	msltAddBox(mp.chrome, 0, 0.22*H, D*0.445, W*0.76, 0.24*H, 0.016*D)
	msltAddBox(mp.accent, 0, 0.22*H, D*0.452, W*0.68, 0.20*H, 0.010*D)

	// 2. Lower belly cabinet and stainless-steel coin payout hopper tray.
	msltAddBox(mp.cabinet, 0, 0.45*H, -D*0.02, W*0.98, 0.15*H, D*0.92)
	msltAddPayoutTray(mp.chrome, mp.accent, 0, 0.37*H, 0.48*H, D*0.44, W*0.78, D*0.18)

	// 3. Slanted control deck with chrome bolster, spin buttons, and coin slot.
	msltAddTaperedBox(mp.cabinet, -W*0.49, W*0.49, 0.51*H, 0.58*H, -D*0.46, D*0.54, -D*0.46, D*0.42)
	// Rounded front chrome wrist bolster.
	msltAddCylinderOriented(mp.chrome,
		msltVec3{-W * 0.48, 0.525 * H, D * 0.53},
		msltVec3{W * 0.48, 0.525 * H, D * 0.53},
		0.022*H, 0.022*H, msltClampSegs(segs, 10, 24), 0, false, true, true)
	// Glowing spin / bet / cashout buttons along the deck.
	btnCount := 5
	for i := 0; i < btnCount; i++ {
		t := (float64(i) + 0.5) / float64(btnCount)
		bx := -W*0.34 + t*W*0.56
		by := 0.555*H + (rng.Float64()-0.5)*0.002*H
		bz := D * 0.475
		target := mp.neonA
		if i == btnCount-1 {
			target = mp.neonB
		}
		msltAddBox(mp.chrome, bx, by-0.004*H, bz, W*0.085, 0.012*H, D*0.065)
		msltAddBox(target, bx, by+0.005*H, bz, W*0.068, 0.010*H, D*0.050)
	}
	// Front chrome coin acceptor slot on right side of deck.
	msltAddBox(mp.chrome, W*0.34, 0.56*H, D*0.47, W*0.11, 0.028*H, D*0.08)
	msltAddBox(mp.accent, W*0.34, 0.576*H, D*0.47, W*0.018, 0.006*H, D*0.05)

	// 4. Main glossy reel housing with twin chrome side rails and recessed reel bank.
	msltAddBox(mp.cabinet, 0, 0.695*H, -D*0.05, W*0.96, 0.24*H, D*0.84)
	for _, sign := range []float64{-1, 1} {
		msltAddCylinderOriented(mp.chrome,
			msltVec3{sign * W * 0.48, 0.56 * H, D * 0.37},
			msltVec3{sign * W * 0.48, 0.82 * H, D * 0.37},
			0.022*W, 0.022*W, msltClampSegs(segs, 10, 20), 0, false, true, true)
	}
	msltAddReelBank(mp.reel, mp.chrome, mp.glass, mp.neonA, mp.neonB,
		-W*0.38, W*0.38, 0.605*H, 0.785*H, D*0.37, D*0.18, cfg.reels, segs, rng, false)

	// 5. Backlit upper jackpot marquee box.
	msltAddTaperedBox(mp.cabinet, -W*0.47, W*0.47, 0.81*H, 0.935*H, -D*0.45, D*0.38, -D*0.42, D*0.34)
	msltAddBox(mp.chrome, 0, 0.872*H, D*0.365, W*0.86, 0.105*H, 0.024*D)
	msltAddBox(mp.neonA, 0, 0.872*H, D*0.374, W*0.78, 0.084*H, 0.016*D)
	// Twin horizontal jackpot accent bars on marquee.
	msltAddBox(mp.neonB, 0, 0.902*H, D*0.384, W*0.66, 0.012*H, 0.008*D)
	msltAddBox(mp.neonB, 0, 0.842*H, D*0.384, W*0.66, 0.012*H, 0.008*D)

	// 6. Top spinning amber/red siren beacon reaching exact Y = H.
	beaconR := math.Min(W, D) * 0.13
	msltAddCylinderOriented(mp.chrome,
		msltVec3{0, 0.935 * H, 0},
		msltVec3{0, 0.955 * H, 0},
		beaconR*1.12, beaconR*1.04, segs, 0, false, true, true)
	msltAddCylinderOriented(mp.neonA,
		msltVec3{0, 0.955 * H, 0},
		msltVec3{0, 0.986 * H, 0},
		beaconR*0.92, beaconR*0.86, segs, 0, false, false, true)
	msltAddSphere(mp.neonB, 0, 0.984*H, 0, beaconR*0.84, 0.016*H, beaconR*0.84, segs, msltClampSegs(segs/2, 6, 16))

	// 7. Classic right-side chrome pull-lever arm with glossy red ball grip.
	msltAddPullLever(mp.chrome, mp.accent, mp.neonB,
		W*0.48, 0.62*H, D*0.06, 0.30*H, cfg.leverAngle, segs, false)
}

// msltBuildModern constructs a sleek ergonomic curved-OLED casino video slot cabinet with RGB side trim.
func msltBuildModern(cfg msltNormalizedOpts, rng *msltRNG, mp *msltParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Sleek dark cantilevered pedestal base with chrome footrest bar.
	msltAddBox(mp.accent, 0, 0.018*H, 0, W*0.96, 0.036*H, D*0.98)
	msltAddTaperedBox(mp.cabinet, -W*0.44, W*0.44, 0.036*H, 0.38*H, -D*0.46, D*0.38, -D*0.44, D*0.28)
	// Footrest bar.
	msltAddCylinderOriented(mp.chrome,
		msltVec3{-W * 0.38, 0.11 * H, D * 0.44},
		msltVec3{W * 0.38, 0.11 * H, D * 0.44},
		0.016*H, 0.016*H, msltClampSegs(segs, 8, 20), 0, false, true, true)
	for _, sign := range []float64{-1, 1} {
		msltAddCylinderOriented(mp.chrome,
			msltVec3{sign * W * 0.34, 0.11 * H, D * 0.34},
			msltVec3{sign * W * 0.34, 0.11 * H, D * 0.44},
			0.013*H, 0.013*H, 8, 0, false, true, true)
	}

	// 2. Ergonomic protruding button deck with padded wrist bolster & touch spin deck.
	msltAddTaperedBox(mp.cabinet, -W*0.48, W*0.48, 0.38*H, 0.465*H, -D*0.44, D*0.58, -D*0.44, D*0.48)
	msltAddCylinderOriented(mp.accent,
		msltVec3{-W * 0.47, 0.422 * H, D * 0.56},
		msltVec3{W * 0.47, 0.422 * H, D * 0.56},
		0.024*H, 0.024*H, msltClampSegs(segs, 10, 24), 0, false, true, true)
	// Illuminated OLED button deck strip + central spin button.
	msltAddBox(mp.neonA, -W*0.12, 0.468*H, D*0.47, W*0.44, 0.010*H, D*0.14)
	msltAddCylinderOriented(mp.chrome,
		msltVec3{W * 0.28, 0.465 * H, D * 0.47},
		msltVec3{W * 0.28, 0.482 * H, D * 0.47},
		0.052*W, 0.048*W, segs, 0, false, false, true)
	msltAddCylinderOriented(mp.neonB,
		msltVec3{W * 0.28, 0.480 * H, D * 0.47},
		msltVec3{W * 0.28, 0.490 * H, D * 0.47},
		0.040*W, 0.038*W, segs, 0, false, false, true)

	// 3. Tall sweeping dual-screen / curved-OLED upper chassis.
	msltAddTaperedBox(mp.cabinet, -W*0.48, W*0.48, 0.465*H, 0.76*H, -D*0.44, D*0.32, -D*0.40, D*0.26)
	msltAddTaperedBox(mp.cabinet, -W*0.47, W*0.47, 0.76*H, 0.96*H, -D*0.40, D*0.26, -D*0.32, D*0.34)

	// Lower curved-OLED reel display with digital reels behind curved glass.
	msltAddReelBank(mp.reel, mp.chrome, mp.glass, mp.neonA, mp.neonB,
		-W*0.41, W*0.41, 0.50*H, 0.74*H, D*0.31, D*0.10, cfg.reels, segs, rng, true)

	// Upper secondary curved OLED bonus screen.
	msltAddCurvedPanel(mp.reel, -W*0.40, W*0.40, 0.765*H, 0.935*H, D*0.30, -D*0.035, 0.015*D, msltClampSegs(segs, 10, 24))
	msltAddCurvedPanel(mp.glass, -W*0.41, W*0.41, 0.762*H, 0.938*H, D*0.318, -D*0.035, 0.008*D, msltClampSegs(segs, 10, 24))
	// Jackpot header glow bar on upper screen.
	msltAddBox(mp.neonB, 0, 0.905*H, D*0.315, W*0.64, 0.022*H, 0.010*D)
	msltAddBox(mp.neonA, 0, 0.800*H, D*0.305, W*0.58, 0.014*H, 0.008*D)

	// 4. Illuminated RGB side trim blades along left and right edges.
	for _, sign := range []float64{-1, 1} {
		xOut := sign * W * 0.495
		xIn := sign * W * 0.465
		msltAddBox(mp.chrome, xIn, 0.70*H, D*0.28, 0.020*W, 0.50*H, 0.040*D)
		msltAddBox(mp.neonA, xOut, 0.64*H, D*0.30, 0.018*W, 0.56*H, 0.028*D)
		msltAddBox(mp.neonB, sign*W*0.478, 0.85*H, D*0.31, 0.014*W, 0.20*H, 0.022*D)
	}

	// 5. Sleek top LED topper fin reaching exact Y = H.
	msltAddBox(mp.chrome, 0, 0.968*H, D*0.04, W*0.72, 0.016*H, D*0.22)
	msltAddBox(mp.neonA, 0, 0.988*H, D*0.04, W*0.64, 0.024*H, D*0.08)

	// 6. Low-profile ergonomic side spin handle controlled by leverAngle.
	msltAddPullLever(mp.chrome, mp.accent, mp.neonA,
		W*0.48, 0.52*H, D*0.14, 0.18*H, cfg.leverAngle, segs, false)
}

// msltBuildAntique constructs a vintage 1920s ornate cast-iron & brass tabletop Liberty Bell slot machine.
func msltBuildAntique(cfg msltNormalizedOpts, rng *msltRNG, mp *msltParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Four cast-iron corner feet grounded at Y = 0.
	footH := 0.065 * H
	footR := math.Min(W, D) * 0.085
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx, fz := sx*W*0.41, sz*D*0.40
			msltAddCylinderOriented(mp.cabinet,
				msltVec3{fx, 0, fz},
				msltVec3{fx, footH, fz},
				footR*1.10, footR*0.82, msltClampSegs(segs, 8, 16), 0, false, true, true)
		}
	}

	// 2. Stepped ornate cast-iron base plinth with brass beading trim.
	msltAddBox(mp.cabinet, 0, 0.115*H, 0, W*0.98, 0.10*H, D*0.96)
	msltAddBox(mp.chrome, 0, 0.170*H, 0, W*1.00, 0.018*H, D*0.98)

	// 3. Tapered cast-iron main body with fluted brass corner pilasters.
	msltAddTaperedBox(mp.cabinet, -W*0.46, W*0.46, 0.178*H, 0.80*H, -D*0.45, D*0.44, -D*0.40, D*0.36)
	for _, sx := range []float64{-1, 1} {
		msltAddCylinderOriented(mp.chrome,
			msltVec3{sx * W * 0.45, 0.178 * H, D * 0.41},
			msltVec3{sx * W * 0.43, 0.80 * H, D * 0.35},
			0.032*W, 0.028*W, msltClampSegs(segs, 8, 16), 0, false, true, true)
		// Decorative finial spheres on top of pilasters.
		msltAddSphere(mp.chrome, sx*W*0.43, 0.825*H, D*0.35, 0.038*W, 0.032*H, 0.038*W, msltClampSegs(segs, 8, 16), 8)
	}

	// 4. Ornate brass coin payout cup in lower front apron.
	msltAddPayoutTray(mp.chrome, mp.accent, 0, 0.19*H, 0.34*H, D*0.43, W*0.58, D*0.18)
	// Liberty Bell embossed medallion plate between cup and reels.
	msltAddCylinderOriented(mp.chrome,
		msltVec3{0, 0.39 * H, D * 0.40},
		msltVec3{0, 0.39 * H, D * 0.445},
		0.075*W, 0.068*W, segs, 0, false, false, true)
	msltAddBox(mp.neonB, 0, 0.39*H, D*0.450, 0.06*W, 0.04*H, 0.008*D)

	// 5. Mechanical reel drum window with brass bezel & curved glass.
	msltAddReelBank(mp.reel, mp.chrome, mp.glass, mp.neonA, mp.neonB,
		-W*0.35, W*0.35, 0.46*H, 0.72*H, D*0.38, D*0.18, cfg.reels, segs, rng, false)

	// 6. Ornate scalloped crown crest + central brass coin-entry funnel reaching Y = H.
	msltAddTaperedBox(mp.cabinet, -W*0.42, W*0.42, 0.80*H, 0.90*H, -D*0.38, D*0.34, -D*0.28, D*0.26)
	msltAddBox(mp.chrome, 0, 0.855*H, D*0.31, W*0.64, 0.065*H, 0.025*D)
	msltAddBox(mp.neonA, 0, 0.855*H, D*0.325, W*0.52, 0.044*H, 0.012*D)
	// Central coin entry tower & top finial reaching exact Y = H.
	msltAddCylinderOriented(mp.chrome,
		msltVec3{0, 0.90 * H, D * 0.04},
		msltVec3{0, 0.96 * H, D * 0.04},
		0.11*W, 0.085*W, segs, 0, false, true, true)
	msltAddSphere(mp.chrome, 0, 0.978*H, D*0.04, 0.068*W, 0.022*H, 0.068*W, segs, msltClampSegs(segs/2, 6, 14))

	// 7. Curved brass/cast-iron side pull-lever arm.
	msltAddPullLever(mp.chrome, mp.accent, mp.neonB,
		W*0.45, 0.48*H, D*0.02, 0.34*H, cfg.leverAngle, segs, true)
}

// msltBuildPachinko constructs an upright Japanese parlor pachinko cabinet with circular pin-board playfield.
func msltBuildPachinko(cfg msltNormalizedOpts, rng *msltRNG, mp *msltParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Parlor stand pedestal.
	msltAddBox(mp.accent, 0, 0.020*H, 0, W*0.98, 0.040*H, D*0.96)
	msltAddBox(mp.cabinet, 0, 0.20*H, -D*0.04, W*0.94, 0.32*H, D*0.86)
	msltAddBox(mp.chrome, 0, 0.365*H, D*0.02, W*0.98, 0.018*H, D*0.94)

	// 2. Lower & upper steel-ball trays with deterministic steel balls.
	msltAddPayoutTray(mp.chrome, mp.accent, -W*0.08, 0.37*H, 0.435*H, D*0.43, W*0.64, D*0.15)
	msltAddPayoutTray(mp.chrome, mp.accent, -W*0.06, 0.445*H, 0.505*H, D*0.45, W*0.72, D*0.14)
	ballR := math.Min(W, D) * 0.018
	for i := 0; i < 9; i++ {
		bx := -W*0.32 + (float64(i)+rng.Float64()*0.35)*W*0.062
		bz := D*0.49 + (rng.Float64()-0.5)*D*0.04
		msltAddSphere(mp.chrome, bx, 0.468*H, bz, ballR, ballR, ballR, 8, 6)
	}

	// 3. Bottom-right rotary launch knob rotated by leverAngle.
	knobCX, knobCY, knobCZ := W*0.36, 0.425*H, D*0.46
	knobR := W * 0.095
	msltAddCylinderOriented(mp.chrome,
		msltVec3{knobCX, knobCY, knobCZ - D*0.04},
		msltVec3{knobCX, knobCY, knobCZ + D*0.06},
		knobR*1.08, knobR*0.96, segs, 0, false, true, true)
	msltAddCylinderOriented(mp.accent,
		msltVec3{knobCX, knobCY, knobCZ + D*0.055},
		msltVec3{knobCX, knobCY, knobCZ + D*0.095},
		knobR*0.86, knobR*0.82, segs, 0, false, false, true)
	// Indicator spoke showing launch rotation angle.
	ang := cfg.leverAngle * math.Pi / 180.0
	ix := knobCX + math.Cos(ang)*knobR*0.58
	iy := knobCY + math.Sin(ang)*knobR*0.58
	msltAddCylinderOriented(mp.neonB,
		msltVec3{knobCX, knobCY, knobCZ + D*0.098},
		msltVec3{ix, iy, knobCZ + D*0.098},
		knobR*0.14, knobR*0.14, 8, 0, false, true, true)

	// 4. Upright pachinko cabinet frame & circular pin-board playfield.
	msltAddBox(mp.cabinet, 0, 0.725*H, -D*0.06, W*0.98, 0.45*H, D*0.80)
	// Illuminated side parlor light pillars.
	for _, sign := range []float64{-1, 1} {
		msltAddBox(mp.neonA, sign*W*0.465, 0.725*H, D*0.35, 0.032*W, 0.41*H, 0.035*D)
		msltAddBox(mp.neonB, sign*W*0.435, 0.725*H, D*0.355, 0.016*W, 0.37*H, 0.022*D)
	}

	boardCX, boardCY, boardZ := 0.0, 0.725*H, D*0.335
	boardR := math.Min(W*0.38, 0.195*H)
	// Recessed playfield backing disk.
	msltAddCylinderOriented(mp.reel,
		msltVec3{boardCX, boardCY, boardZ - D*0.05},
		msltVec3{boardCX, boardCY, boardZ},
		boardR, boardR, segs, 0, false, false, true)
	// Circular chrome outer playfield bezel ring.
	msltAddTorusOriented(mp.chrome, msltVec3{boardCX, boardCY, boardZ + D*0.025}, msltVec3{0, 0, 1},
		boardR*1.02, boardR*0.08, segs, msltClampSegs(segs/2, 6, 14))

	// Central mini digital reel jackpot cluster inside playfield.
	miniW := boardR * 0.86
	miniH := boardR * 0.46
	msltAddBox(mp.chrome, boardCX, boardCY+boardR*0.08, boardZ+D*0.012, miniW*1.10, miniH*1.14, 0.022*D)
	slotW := miniW / float64(cfg.reels)
	for i := 0; i < cfg.reels; i++ {
		sx := boardCX - miniW*0.5 + (float64(i)+0.5)*slotW
		target := mp.neonB
		if i%2 == 1 {
			target = mp.neonA
		}
		msltAddBox(target, sx, boardCY+boardR*0.08, boardZ+D*0.024, slotW*0.76, miniH*0.74, 0.012*D)
	}

	// Brass/chrome catch pockets (tulips) and deterministic nail pins on playfield.
	for _, px := range []float64{-0.48, 0.0, 0.48} {
		py := -0.52
		if px == 0 {
			py = -0.66
		}
		msltAddBox(mp.chrome, boardCX+px*boardR, boardCY+py*boardR, boardZ+D*0.022, boardR*0.20, boardR*0.14, 0.032*D)
		msltAddBox(mp.neonB, boardCX+px*boardR, boardCY+py*boardR, boardZ+D*0.038, boardR*0.12, boardR*0.06, 0.010*D)
	}
	// Two concentric arcs of brass/chrome pachinko pins.
	pinR := boardR * 0.022
	for ring := 0; ring < 2; ring++ {
		rr := boardR * (0.58 + float64(ring)*0.22)
		count := 10 + ring*4
		for i := 0; i < count; i++ {
			a := -math.Pi*0.15 + math.Pi*1.30*float64(i)/float64(count-1) + (rng.Float64()-0.5)*0.06
			px := boardCX + math.Cos(a)*rr
			py := boardCY + math.Sin(a)*rr
			// Skip pins overlapping the central mini reel box.
			if math.Abs(px-boardCX) < miniW*0.62 && math.Abs(py-(boardCY+boardR*0.08)) < miniH*0.68 {
				continue
			}
			msltAddCylinderOriented(mp.chrome,
				msltVec3{px, py, boardZ},
				msltVec3{px, py, boardZ + D*0.042},
				pinR, pinR*0.75, 6, 0, false, false, true)
		}
	}

	// Circular glass cover over playfield.
	msltAddCylinderOriented(mp.glass,
		msltVec3{boardCX, boardCY, boardZ + D*0.048},
		msltVec3{boardCX, boardCY, boardZ + D*0.058},
		boardR*0.99, boardR*0.99, segs, 0, false, true, true)

	// 5. Top parlor call-attendant lamp crown reaching exact Y = H.
	msltAddBox(mp.chrome, 0, 0.960*H, D*0.05, W*0.62, 0.020*H, D*0.24)
	msltAddBox(mp.neonA, -W*0.14, 0.985*H, D*0.06, W*0.24, 0.030*H, D*0.14)
	msltAddBox(mp.neonB, W*0.14, 0.985*H, D*0.06, W*0.24, 0.030*H, D*0.14)
}

// msltBuildCyberpunk constructs a dark armored neon-cyan/magenta holographic credit-jackpot kiosk.
func msltBuildCyberpunk(cfg msltNormalizedOpts, rng *msltRNG, mp *msltParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Heavy armored plinth with angled side stabilizer fins and glowing under-glow.
	msltAddBox(mp.accent, 0, 0.022*H, 0, W*1.04, 0.044*H, D*1.02)
	msltAddBox(mp.neonA, 0, 0.048*H, 0, W*0.98, 0.012*H, D*0.96)
	msltAddTaperedBox(mp.cabinet, -W*0.48, W*0.48, 0.054*H, 0.36*H, -D*0.48, D*0.44, -D*0.44, D*0.34)
	for _, sign := range []float64{-1, 1} {
		msltAddTaperedBox(mp.chrome, sign*W*0.46-0.04*W, sign*W*0.46+0.04*W, 0.06*H, 0.32*H, -D*0.34, D*0.36, -D*0.28, D*0.22)
	}

	// 2. Cantilevered armored touch-deck console.
	msltAddTaperedBox(mp.cabinet, -W*0.50, W*0.50, 0.38*H, 0.47*H, -D*0.44, D*0.56, -D*0.44, D*0.44)
	msltAddBox(mp.chrome, 0, 0.425*H, D*0.52, W*0.94, 0.024*H, 0.06*D)
	// Glowing holographic deck keys.
	for i := 0; i < 4; i++ {
		bx := -W*0.30 + float64(i)*W*0.20
		target := mp.neonA
		if i == 3 {
			target = mp.neonB
		}
		msltAddBox(target, bx, 0.474*H, D*0.45, W*0.13, 0.012*H, D*0.11)
	}

	// 3. Armored angled main chassis with vertical energy conduits & glowing digital reels.
	msltAddTaperedBox(mp.cabinet, -W*0.47, W*0.47, 0.47*H, 0.83*H, -D*0.44, D*0.34, -D*0.38, D*0.30)
	// Gunmetal horizontal armor ribs on sides.
	for r := 0; r < 4; r++ {
		ry := 0.52*H + float64(r)*0.085*H
		for _, sign := range []float64{-1, 1} {
			msltAddBox(mp.chrome, sign*W*0.485, ry, 0, 0.035*W, 0.024*H, D*0.62)
		}
	}
	// Dual vertical neon energy conduits (cyan left, magenta right).
	msltAddCylinderOriented(mp.neonA,
		msltVec3{-W * 0.455, 0.48 * H, D * 0.34},
		msltVec3{-W * 0.455, 0.82 * H, D * 0.32},
		0.018*W, 0.018*W, msltClampSegs(segs, 8, 16), 0, false, true, true)
	msltAddCylinderOriented(mp.neonB,
		msltVec3{W * 0.455, 0.48 * H, D * 0.34},
		msltVec3{W * 0.455, 0.82 * H, D * 0.32},
		0.018*W, 0.018*W, msltClampSegs(segs, 8, 16), 0, false, true, true)

	msltAddReelBank(mp.reel, mp.chrome, mp.glass, mp.neonA, mp.neonB,
		-W*0.39, W*0.39, 0.52*H, 0.78*H, D*0.33, D*0.14, cfg.reels, segs, rng, true)

	// 4. Floating holographic jackpot projector crown reaching exact Y = H.
	msltAddBox(mp.chrome, 0, 0.845*H, 0, W*0.72, 0.030*H, D*0.52)
	msltAddCylinderOriented(mp.accent,
		msltVec3{0, 0.860 * H, 0},
		msltVec3{0, 0.885 * H, 0},
		W*0.24, W*0.20, segs, 0, false, false, true)
	// Tilted holographic torus ring (neonA).
	holoR := math.Min(W*0.28, 0.055*H)
	msltAddTorusOriented(mp.neonA, msltVec3{0, 0.940 * H, 0}, msltVec3{0.18, 0.96, 0.20},
		holoR, holoR*0.12, segs, msltClampSegs(segs/2, 6, 14))
	// Central glowing holographic octahedron/diamond core reaching Y = H.
	coreR := holoR * 0.52
	msltAddCylinderOriented(mp.neonB,
		msltVec3{0, 0.895 * H, 0},
		msltVec3{0, 0.948 * H, 0},
		0.004*W, coreR, 6, 0, true, false, false)
	msltAddCylinderOriented(mp.neonB,
		msltVec3{0, 0.948 * H, 0},
		msltVec3{0, 1.000 * H, 0},
		coreR, 0.004*W, 6, 0, true, false, false)

	// 5. Cybernetic hydraulic side pull-lever with glowing core grip.
	msltAddPullLever(mp.chrome, mp.accent, mp.neonB,
		W*0.48, 0.56*H, D*0.08, 0.28*H, cfg.leverAngle, segs, false)
}

// msltAddReelBank builds a recessed reel bay with spinning cylindrical symbol drums, dividers, payline, and curved glass.
func msltAddReelBank(reel, chrome, glass, neonA, neonB *msltSubmesh, x0, x1, y0, y1, zFront, depth float64, count, segs int, rng *msltRNG, digital bool) {
	w := x1 - x0
	h := y1 - y0
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	frameT := math.Min(w, h) * 0.055

	// Outer chrome bezel frame (top, bottom, left, right).
	msltAddBox(chrome, cx, y1+frameT*0.5, zFront, w+frameT*2, frameT, 0.032)
	msltAddBox(chrome, cx, y0-frameT*0.5, zFront, w+frameT*2, frameT, 0.032)
	msltAddBox(chrome, x0-frameT*0.5, cy, zFront, frameT, h, 0.032)
	msltAddBox(chrome, x1+frameT*0.5, cy, zFront, frameT, h, 0.032)

	// Recessed backplate behind reels.
	msltAddBox(chrome, cx, cy, zFront-depth, w, h, 0.012)

	// Spinning cylindrical symbol reels along X axis.
	reelSpan := w / float64(count)
	reelR := math.Min(h*0.44, depth*0.78)
	reelSegs := msltClampSegs(segs, 12, 32)
	for i := 0; i < count; i++ {
		rx0 := x0 + float64(i)*reelSpan + reelSpan*0.09
		rx1 := x0 + float64(i+1)*reelSpan - reelSpan*0.09
		rcx := 0.5 * (rx0 + rx1)
		spinPhase := rng.Float64() * 2.0 * math.Pi
		msltAddCylinderOriented(reel,
			msltVec3{rx0, cy, zFront - reelR*0.72},
			msltVec3{rx1, cy, zFront - reelR*0.72},
			reelR, reelR, reelSegs, spinPhase, false, true, true)

		// Embossed symbol bands around each reel drum.
		symCount := 6
		for s := 0; s < symCount; s++ {
			a := spinPhase + 2.0*math.Pi*float64(s)/float64(symCount)
			if math.Cos(a) < -0.15 {
				continue // back side hidden inside cabinet
			}
			sy := cy + math.Sin(a)*reelR*1.015
			sz := (zFront - reelR*0.72) + math.Cos(a)*reelR*1.015
			symMat := neonB
			if (s+i)%2 == 0 {
				symMat = neonA
			}
			bandH := reelR * 0.24
			if digital {
				bandH = reelR * 0.30
			}
			msltAddBox(symMat, rcx, sy, sz, (rx1-rx0)*0.68, bandH, reelR*0.06)
		}

		// Chrome divider fin between adjacent reels.
		if i < count-1 {
			dx := x0 + float64(i+1)*reelSpan
			msltAddBox(chrome, dx, cy, zFront-depth*0.35, reelSpan*0.05, h*0.96, depth*0.65)
		}
	}

	// Horizontal glowing payline bar across the middle of the reel window.
	msltAddBox(neonB, cx, cy, zFront+0.004, w*0.98, h*0.025, 0.006)

	// Curved glossy glass window over the reel bay.
	msltAddCurvedPanel(glass, x0, x1, y0, y1, zFront+0.012, 0.018, 0.006, msltClampSegs(segs, 10, 24))
}

// msltAddPullLever builds a right-side chrome pull-lever arm rotated by angleDeg with glossy ball grip.
func msltAddPullLever(chrome, accent, grip *msltSubmesh, mountX, mountY, mountZ, armLen, angleDeg float64, segs int, ornate bool) {
	leverSegs := msltClampSegs(segs, 10, 24)
	bossR := armLen * 0.14
	shaftR := armLen * 0.042

	// Chrome mounting boss on cabinet side (+X).
	msltAddCylinderOriented(chrome,
		msltVec3{mountX - 0.01, mountY, mountZ},
		msltVec3{mountX + bossR*0.75, mountY, mountZ},
		bossR*1.12, bossR*0.92, leverSegs, 0, false, false, true)
	// Horizontal axle stub extending outward in +X.
	pivotX := mountX + bossR*1.25
	msltAddCylinderOriented(chrome,
		msltVec3{mountX + bossR*0.65, mountY, mountZ},
		msltVec3{pivotX, mountY, mountZ},
		shaftR*1.35, shaftR*1.15, leverSegs, 0, false, false, true)
	msltAddSphere(chrome, pivotX, mountY, mountZ, shaftR*1.35, shaftR*1.35, shaftR*1.35, leverSegs, 8)

	// Lever arm tilted forward (+Z) from vertical (+Y) by angleDeg.
	rad := angleDeg * math.Pi / 180.0
	dirY := math.Cos(rad)
	dirZ := math.Sin(rad)

	mid := msltVec3{pivotX + shaftR*1.1, mountY + dirY*armLen*0.52, mountZ + dirZ*armLen*0.52}
	tip := msltVec3{pivotX + shaftR*1.3, mountY + dirY*armLen, mountZ + dirZ*armLen}

	msltAddCylinderOriented(chrome, msltVec3{pivotX, mountY, mountZ}, mid, shaftR, shaftR*0.90, leverSegs, 0, false, false, true)
	msltAddCylinderOriented(chrome, mid, tip, shaftR*0.90, shaftR*0.78, leverSegs, 0, false, false, true)

	// Decorative ferrule collar below grip.
	collarStart := msltVec3{tip.x, tip.y - dirY*armLen*0.10, tip.z - dirZ*armLen*0.10}
	msltAddCylinderOriented(accent, collarStart, tip, shaftR*1.18, shaftR*1.25, leverSegs, 0, false, true, true)

	// Glossy ball grip (or turned antique handle).
	gripR := armLen * 0.135
	gripCenter := msltVec3{tip.x, tip.y + dirY*gripR*0.75, tip.z + dirZ*gripR*0.75}
	if ornate {
		msltAddSphere(grip, gripCenter.x, gripCenter.y, gripCenter.z, gripR*0.85, gripR*1.25, gripR*0.85, leverSegs, 10)
	} else {
		msltAddSphere(grip, gripCenter.x, gripCenter.y, gripCenter.z, gripR, gripR, gripR, leverSegs, 10)
	}
}

// msltAddPayoutTray builds a stainless-steel / brass coin payout hopper tray with recessed interior.
func msltAddPayoutTray(chrome, accent *msltSubmesh, cx, y0, y1, zFront, w, d float64) {
	h := y1 - y0
	wallT := math.Min(w, h) * 0.08
	// Bottom floor and front curved lip.
	msltAddBox(chrome, cx, y0+wallT*0.5, zFront+d*0.38, w, wallT, d*0.86)
	msltAddBox(chrome, cx, y0+h*0.24, zFront+d*0.78, w, h*0.42, wallT*1.1)
	// Side cheeks.
	msltAddBox(chrome, cx-w*0.5+wallT*0.5, y0+h*0.38, zFront+d*0.38, wallT, h*0.76, d*0.82)
	msltAddBox(chrome, cx+w*0.5-wallT*0.5, y0+h*0.38, zFront+d*0.38, wallT, h*0.76, d*0.82)
	// Recessed dark chute interior.
	msltAddBox(accent, cx, y0+h*0.52, zFront+d*0.04, w-wallT*2.2, h*0.62, d*0.12)
}

// msltAddCasinoStool builds a swivel casino stool grounded at Y = 0 in front of the cabinet.
func msltAddCasinoStool(chrome, accent, neonA *msltSubmesh, cx, cz, seatH, seatR float64, segs int) {
	sSegs := msltClampSegs(segs, 12, 32)
	baseR := seatR * 1.15
	// Weighted chrome trumpet base.
	msltAddCylinderOriented(chrome, msltVec3{cx, 0, cz}, msltVec3{cx, 0.025, cz}, baseR, baseR*0.92, sSegs, 0, false, true, true)
	msltAddCylinderOriented(chrome, msltVec3{cx, 0.025, cz}, msltVec3{cx, 0.085, cz}, baseR*0.72, seatR*0.22, sSegs, 0, false, false, true)
	// Pneumatic chrome column.
	msltAddCylinderOriented(chrome, msltVec3{cx, 0.080, cz}, msltVec3{cx, seatH - 0.07, cz}, seatR*0.18, seatR*0.16, sSegs, 0, false, false, true)
	// Footrest ring + 4 radial spokes.
	footY := seatH * 0.36
	msltAddTorusOriented(chrome, msltVec3{cx, footY, cz}, msltVec3{0, 1, 0}, seatR*0.92, 0.011, sSegs, 8)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		msltAddCylinderOriented(chrome,
			msltVec3{cx, footY, cz},
			msltVec3{cx + math.Cos(a)*seatR*0.92, footY, cz + math.Sin(a)*seatR*0.92},
			0.009, 0.009, 8, 0, false, false, false)
	}
	// Padded circular seat cushion + chrome piping trim.
	msltAddCylinderOriented(chrome, msltVec3{cx, seatH - 0.075, cz}, msltVec3{cx, seatH - 0.055, cz}, seatR*0.96, seatR*1.02, sSegs, 0, false, true, true)
	msltAddCylinderOriented(accent, msltVec3{cx, seatH - 0.055, cz}, msltVec3{cx, seatH, cz}, seatR, seatR*0.95, sSegs, 0, false, false, true)
	msltAddTorusOriented(neonA, msltVec3{cx, seatH - 0.055, cz}, msltVec3{0, 1, 0}, seatR*1.005, 0.007, sSegs, 6)
	// Low ergonomic backrest on +Z side (facing the cabinet at -Z).
	backPostZ := cz + seatR*0.94
	msltAddCylinderOriented(chrome, msltVec3{cx, seatH - 0.04, backPostZ}, msltVec3{cx, seatH + 0.16, backPostZ + 0.03}, 0.014, 0.014, 10, 0, false, true, true)
	msltAddBox(accent, cx, seatH+0.19, backPostZ+0.025, seatR*1.55, 0.11, 0.048)
}

// msltSubmesh accumulates indexed triangles with outward unit normals and UVs.
type msltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msltSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msltNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msltSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msltSubmesh) AddFlatQuad(a, b, c, d msltVec3) {
	nx, ny, nz := msltTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type msltVec3 struct {
	x, y, z float64
}

func msltAdd(a, b msltVec3) msltVec3 { return msltVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msltSub(a, b msltVec3) msltVec3 { return msltVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msltScale(a msltVec3, s float64) msltVec3 { return msltVec3{a.x * s, a.y * s, a.z * s} }

func msltCross(a, b msltVec3) msltVec3 {
	return msltVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msltUnit(a msltVec3) msltVec3 {
	nx, ny, nz := msltNormalize3(a.x, a.y, a.z)
	return msltVec3{nx, ny, nz}
}

func msltOrthoBasis(axis msltVec3) (msltVec3, msltVec3, msltVec3) {
	w := msltUnit(axis)
	ref := msltVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msltVec3{1, 0, 0}
	}
	u := msltUnit(msltCross(ref, w))
	v := msltUnit(msltCross(w, u))
	return u, v, w
}

func msltAddBox(m *msltSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddFlatQuad(msltVec3{x0, y0, z1}, msltVec3{x1, y0, z1}, msltVec3{x1, y1, z1}, msltVec3{x0, y1, z1})
	// -Z back
	m.AddFlatQuad(msltVec3{x1, y0, z0}, msltVec3{x0, y0, z0}, msltVec3{x0, y1, z0}, msltVec3{x1, y1, z0})
	// +X right
	m.AddFlatQuad(msltVec3{x1, y0, z1}, msltVec3{x1, y0, z0}, msltVec3{x1, y1, z0}, msltVec3{x1, y1, z1})
	// -X left
	m.AddFlatQuad(msltVec3{x0, y0, z0}, msltVec3{x0, y0, z1}, msltVec3{x0, y1, z1}, msltVec3{x0, y1, z0})
	// +Y top
	m.AddFlatQuad(msltVec3{x0, y1, z1}, msltVec3{x1, y1, z1}, msltVec3{x1, y1, z0}, msltVec3{x0, y1, z0})
	// -Y bottom
	m.AddFlatQuad(msltVec3{x0, y0, z0}, msltVec3{x1, y0, z0}, msltVec3{x1, y0, z1}, msltVec3{x0, y0, z1})
}

func msltAddTaperedBox(m *msltSubmesh, x0, x1, y0, y1, z0Bot, z1Bot, z0Top, z1Top float64) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	// +Z front
	m.AddFlatQuad(msltVec3{x0, y0, z1Bot}, msltVec3{x1, y0, z1Bot}, msltVec3{x1, y1, z1Top}, msltVec3{x0, y1, z1Top})
	// -Z back
	m.AddFlatQuad(msltVec3{x1, y0, z0Bot}, msltVec3{x0, y0, z0Bot}, msltVec3{x0, y1, z0Top}, msltVec3{x1, y1, z0Top})
	// +X right
	m.AddFlatQuad(msltVec3{x1, y0, z1Bot}, msltVec3{x1, y0, z0Bot}, msltVec3{x1, y1, z0Top}, msltVec3{x1, y1, z1Top})
	// -X left
	m.AddFlatQuad(msltVec3{x0, y0, z0Bot}, msltVec3{x0, y0, z1Bot}, msltVec3{x0, y1, z1Top}, msltVec3{x0, y1, z0Top})
	// +Y top
	m.AddFlatQuad(msltVec3{x0, y1, z1Top}, msltVec3{x1, y1, z1Top}, msltVec3{x1, y1, z0Top}, msltVec3{x0, y1, z0Top})
	// -Y bottom
	m.AddFlatQuad(msltVec3{x0, y0, z0Bot}, msltVec3{x1, y0, z0Bot}, msltVec3{x1, y0, z1Bot}, msltVec3{x0, y0, z1Bot})
}

// msltAddCurvedPanel builds a vertically-curved glass or OLED display panel facing +Z.
func msltAddCurvedPanel(m *msltSubmesh, x0, x1, y0, y1, zBase, bulge, thickness float64, segs int) {
	if segs < 4 || x1 <= x0 || y1 <= y0 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ya := y0 + (y1-y0)*t0
		yb := y0 + (y1-y0)*t1
		za := zBase + bulge*math.Sin(t0*math.Pi)
		zb := zBase + bulge*math.Sin(t1*math.Pi)

		// Front face (+Z)
		m.AddFlatQuad(
			msltVec3{x0, ya, za},
			msltVec3{x1, ya, za},
			msltVec3{x1, yb, zb},
			msltVec3{x0, yb, zb},
		)
		if thickness > 1e-6 {
			// Back face (-Z)
			m.AddFlatQuad(
				msltVec3{x1, ya, za - thickness},
				msltVec3{x0, ya, za - thickness},
				msltVec3{x0, yb, zb - thickness},
				msltVec3{x1, yb, zb - thickness},
			)
		}
	}
}

func msltAddCylinderOriented(m *msltSubmesh, p0, p1 msltVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := msltSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := msltOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base msltVec3, rad, angle float64) msltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return msltAdd(base, msltAdd(msltScale(uAxis, rad*c), msltScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) msltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := msltAdd(msltScale(uAxis, c), msltScale(vAxis, s))
		return msltUnit(msltAdd(msltScale(radDir, nr), msltScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := msltScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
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
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func msltAddSphere(m *msltSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 || rings < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := (v0 - 0.5) * math.Pi
		phi1 := (v1 - 0.5) * math.Pi
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) (float64, float64, float64, float64, float64, float64) {
				nx, ny, nz := cp*ct/rx, sp/ry, cp*st/rz
				return cx + rx*cp*ct, cy + ry*sp, cz + rz*cp*st, nx, ny, nz
			}
			ax, ay, az, anx, any, anz := pt(cp0, sp0, ct0, st0)
			bx, by, bz, bnx, bny, bnz := pt(cp0, sp0, ct1, st1)
			cxp, cyp, czp, cnx, cny, cnz := pt(cp1, sp1, ct1, st1)
			dx, dy, dz, dnx, dny, dnz := pt(cp1, sp1, ct0, st0)

			va := m.AddVertex(ax, ay, az, anx, any, anz, u0, v0)
			vb := m.AddVertex(bx, by, bz, bnx, bny, bnz, u1, v0)
			vc := m.AddVertex(cxp, cyp, czp, cnx, cny, cnz, u1, v1)
			vd := m.AddVertex(dx, dy, dz, dnx, dny, dnz, u0, v1)

			if r > 0 {
				m.AddTri(va, vd, vc)
			}
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

func msltAddTorusOriented(m *msltSubmesh, center, axis msltVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := msltOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (msltVec3, msltVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := msltAdd(msltScale(uAxis, ca), msltScale(vAxis, sa))
		n := msltUnit(msltAdd(msltScale(radDir, cb), msltScale(wAxis, sb)))
		p := msltAdd(center, msltAdd(msltScale(radDir, majorR+minorR*cb), msltScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

func msltClampSegs(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msltTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msltNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msltNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msltRNG struct {
	state uint64
}

func msltNewRNG(seed int64) *msltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msltRNG{state: s}
}

func (r *msltRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msltRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msltCleanZero(v[0]), msltCleanZero(v[1]), msltCleanZero(v[2])}
}

func msltIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msltParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msltSRGBToLinear(float64(r) / 255.0),
		msltSRGBToLinear(float64(g) / 255.0),
		msltSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msltSRGBToLinear(c float64) float64 {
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

func msltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshslotmachine-*.tmp")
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
