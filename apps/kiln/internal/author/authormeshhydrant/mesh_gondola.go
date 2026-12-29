package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgondDefaultPreset   = "alpine"
	mgondDefaultSegments = 20
	mgondDefaultSeed     = int64(1)

	mgondMinSegments = 8
	mgondMaxSegments = 64
	mgondMinSeats    = 2
	mgondMaxSeats    = 32
)

// MeshGondolaOptions configures BuildMeshGondola and WriteMeshGondolaGLB.
type MeshGondolaOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	HangerHeight float64
	CableLength  float64
	Seats        int
	Segments     int
	Seed         int64
	BodyColor    string
	TrimColor    string
	GlassColor   string
	MetalColor   string
	AccentColor  string
}

// DefaultMeshGondolaOptions returns default options for the Alpine ski-resort gondola preset.
// Zero-valued dimensions, seat count, and empty hex colors resolve to each preset's defaults.
func DefaultMeshGondolaOptions() MeshGondolaOptions {
	return MeshGondolaOptions{
		Preset:   mgondDefaultPreset,
		Segments: mgondDefaultSegments,
		Seed:     mgondDefaultSeed,
	}
}

// MeshGondolaReport summarizes a BuildMeshGondola or WriteMeshGondolaGLB run.
type MeshGondolaReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	HangerHeight float64    `json:"hangerHeight"`
	CableLength  float64    `json:"cableLength"`
	Seats        int        `json:"seats"`
	Segments     int        `json:"segments"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	Materials    []string   `json:"materials"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mgondPresetDefaults struct {
	length       float64
	width        float64
	height       float64
	hangerHeight float64
	cableLength  float64
	seats        int
	bodyColor    string
	trimColor    string
	glassColor   string
	metalColor   string
	accentColor  string
}

func mgondDefaultsForPreset(preset string) (mgondPresetDefaults, bool) {
	switch preset {
	case "alpine":
		return mgondPresetDefaults{
			length:       2.40,
			width:        1.85,
			height:       2.20,
			hangerHeight: 1.45,
			cableLength:  5.20,
			seats:        8,
			bodyColor:    "#c82420",
			trimColor:    "#d6dce2",
			glassColor:   "#1d3548",
			metalColor:   "#9aa3ad",
			accentColor:  "#ffe4a8",
		}, true
	case "venetian":
		return mgondPresetDefaults{
			length:       10.80,
			width:        1.38,
			height:       0.72,
			hangerHeight: 0.0,
			cableLength:  0.0,
			seats:        4,
			bodyColor:    "#141518",
			trimColor:    "#9e1b26",
			glassColor:   "#d8e6f0",
			metalColor:   "#cfd6de",
			accentColor:  "#ffbe55",
		}, true
	case "tramway":
		return mgondPresetDefaults{
			length:       5.40,
			width:        2.55,
			height:       2.45,
			hangerHeight: 2.10,
			cableLength:  8.40,
			seats:        16,
			bodyColor:    "#1f5a96",
			trimColor:    "#e4e8ec",
			glassColor:   "#1b3042",
			metalColor:   "#8d96a0",
			accentColor:  "#ffd98a",
		}, true
	case "vintage":
		return mgondPresetDefaults{
			length:       2.05,
			width:        1.70,
			height:       2.15,
			hangerHeight: 1.35,
			cableLength:  4.60,
			seats:        4,
			bodyColor:    "#d96b27",
			trimColor:    "#f2e8cf",
			glassColor:   "#27414d",
			metalColor:   "#8e959c",
			accentColor:  "#ffcf70",
		}, true
	case "scifi":
		return mgondPresetDefaults{
			length:       3.60,
			width:        2.05,
			height:       2.10,
			hangerHeight: 1.25,
			cableLength:  6.40,
			seats:        6,
			bodyColor:    "#e8eef4",
			trimColor:    "#2b3440",
			glassColor:   "#0d2233",
			metalColor:   "#a4b0bc",
			accentColor:  "#00e5ff",
		}, true
	default:
		return mgondPresetDefaults{}, false
	}
}

type mgondNormalizedOpts struct {
	preset       string
	length       float64
	width        float64
	height       float64
	hangerHeight float64
	cableLength  float64
	seats        int
	segments     int
	seed         int64
	bodyColor    [3]float64
	trimColor    [3]float64
	glassColor   [3]float64
	metalColor   [3]float64
	accentColor  [3]float64
}

func mgondNormalizeOptions(opts MeshGondolaOptions) (mgondNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgondDefaultPreset
	}
	def, ok := mgondDefaultsForPreset(preset)
	if !ok {
		return mgondNormalizedOpts{}, fmt.Errorf("gen mesh gondola: unsupported preset %q (want alpine, venetian, tramway, vintage, or scifi)", opts.Preset)
	}

	resolvePositive := func(name string, v, fallback float64) (float64, error) {
		if !mgondIsFinite(v) || v < 0 {
			return 0, fmt.Errorf("gen mesh gondola: %s must be finite and >= 0, got %v", name, v)
		}
		if v == 0 {
			return fallback, nil
		}
		return v, nil
	}

	length, err := resolvePositive("length", opts.Length, def.length)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	width, err := resolvePositive("width", opts.Width, def.width)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	height, err := resolvePositive("height", opts.Height, def.height)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	hangerHeight, err := resolvePositive("hanger-height", opts.HangerHeight, def.hangerHeight)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	cableLength, err := resolvePositive("cable-length", opts.CableLength, def.cableLength)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}

	seats := opts.Seats
	if seats == 0 {
		seats = def.seats
	}
	if seats < mgondMinSeats || seats > mgondMaxSeats {
		return mgondNormalizedOpts{}, fmt.Errorf("gen mesh gondola: seats must be in [%d, %d], got %d", mgondMinSeats, mgondMaxSeats, seats)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mgondDefaultSegments
	}
	if segments < mgondMinSegments || segments > mgondMaxSegments {
		return mgondNormalizedOpts{}, fmt.Errorf("gen mesh gondola: segments must be in [%d, %d], got %d", mgondMinSegments, mgondMaxSegments, segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mgondParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	bodyColor, err := parseColor("body-color", opts.BodyColor, def.bodyColor)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	trimColor, err := parseColor("trim-color", opts.TrimColor, def.trimColor)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	glassColor, err := parseColor("glass-color", opts.GlassColor, def.glassColor)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	metalColor, err := parseColor("metal-color", opts.MetalColor, def.metalColor)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}
	accentColor, err := parseColor("accent-color", opts.AccentColor, def.accentColor)
	if err != nil {
		return mgondNormalizedOpts{}, err
	}

	return mgondNormalizedOpts{
		preset:       preset,
		length:       length,
		width:        width,
		height:       height,
		hangerHeight: hangerHeight,
		cableLength:  cableLength,
		seats:        seats,
		segments:     segments,
		seed:         opts.Seed,
		bodyColor:    bodyColor,
		trimColor:    trimColor,
		glassColor:   glassColor,
		metalColor:   metalColor,
		accentColor:  accentColor,
	}, nil
}

type mgondBuilders struct {
	body   mgondSubmesh
	trim   mgondSubmesh
	glass  mgondSubmesh
	metal  mgondSubmesh
	accent mgondSubmesh
	wood   mgondSubmesh
}

// BuildMeshGondola constructs a deterministic procedural aerial gondola, Venetian canal boat,
// sky-tram, vintage cable car, or sci-fi transit sky-pod model.
func BuildMeshGondola(opts MeshGondolaOptions) (*scenemodel.Built, MeshGondolaReport, error) {
	cfg, err := mgondNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGondolaReport{}, err
	}

	bs := &mgondBuilders{}
	rng := mgondNewRNG(cfg.seed)

	switch cfg.preset {
	case "alpine":
		mgondBuildAlpine(cfg, rng, bs)
	case "venetian":
		mgondBuildVenetian(cfg, rng, bs)
	case "tramway":
		mgondBuildTramway(cfg, rng, bs)
	case "vintage":
		mgondBuildVintage(cfg, rng, bs)
	case "scifi":
		mgondBuildScifi(cfg, rng, bs)
	}

	// Ground the entire assembly cleanly at Y = 0.
	allMeshes := []*mgondSubmesh{&bs.body, &bs.trim, &bs.glass, &bs.metal, &bs.accent, &bs.wood}
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	bodyRough := float32(0.24)
	bodyMetal := float32(0.22)
	trimRough := float32(0.54)
	trimMetal := float32(0.12)
	metalRough := float32(0.24)
	metalMetallic := float32(0.90)
	glassAlpha := float32(0.42)
	emissiveGain := float32(1.45)

	switch cfg.preset {
	case "venetian":
		bodyRough = 0.14
		bodyMetal = 0.12
		trimRough = 0.78 // crimson velvet armchair & cushions
		trimMetal = 0.04
		metalRough = 0.16 // polished steel ferro
		metalMetallic = 0.96
		glassAlpha = 0.35
		emissiveGain = 1.65
	case "tramway":
		bodyRough = 0.28
		bodyMetal = 0.30
		trimRough = 0.42
		trimMetal = 0.24
		metalRough = 0.30
		metalMetallic = 0.86
	case "vintage":
		bodyRough = 0.34
		bodyMetal = 0.28
		trimRough = 0.46
		trimMetal = 0.18
		metalRough = 0.34
		metalMetallic = 0.84
	case "scifi":
		bodyRough = 0.18
		bodyMetal = 0.20
		trimRough = 0.36
		trimMetal = 0.45
		metalRough = 0.20
		metalMetallic = 0.92
		glassAlpha = 0.48
		emissiveGain = 2.10
	}

	type matSlot struct {
		name      string
		sub       *mgondSubmesh
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
		alphaMode render3d.AlphaMode
	}

	slots := []matSlot{
		{
			name:      "gondola_body",
			sub:       &bs.body,
			baseColor: math3d.Vec4{X: float32(cfg.bodyColor[0]), Y: float32(cfg.bodyColor[1]), Z: float32(cfg.bodyColor[2]), W: 1.0},
			roughness: bodyRough,
			metallic:  bodyMetal,
		},
		{
			name:      "gondola_trim",
			sub:       &bs.trim,
			baseColor: math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1.0},
			roughness: trimRough,
			metallic:  trimMetal,
		},
		{
			name:      "gondola_glass",
			sub:       &bs.glass,
			baseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: glassAlpha},
			roughness: 0.08,
			metallic:  0.12,
			alphaMode: render3d.AlphaBlend,
		},
		{
			name:      "gondola_metal",
			sub:       &bs.metal,
			baseColor: math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1.0},
			roughness: metalRough,
			metallic:  metalMetallic,
		},
		{
			name:      "gondola_accent",
			sub:       &bs.accent,
			baseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1.0},
			roughness: 0.22,
			metallic:  0.10,
			emissive: math3d.Vec3{
				X: float32(cfg.accentColor[0]) * emissiveGain,
				Y: float32(cfg.accentColor[1]) * emissiveGain,
				Z: float32(cfg.accentColor[2]) * emissiveGain,
			},
		},
		{
			name:      "gondola_wood",
			sub:       &bs.wood,
			baseColor: math3d.Vec4{X: 0.26, Y: 0.14, Z: 0.065, W: 1.0},
			roughness: 0.56,
			metallic:  0.04,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.baseColor,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
			AlphaMode: sl.alphaMode,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	if len(parts) == 0 {
		return nil, MeshGondolaReport{}, fmt.Errorf("gen mesh gondola: preset %q produced no geometry", cfg.preset)
	}

	root := scene3d.NewNode("main")
	nodeName := "gondola_" + cfg.preset
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGondolaReport{}, fmt.Errorf("gen mesh gondola: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := MeshGondolaReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		Width:        cfg.width,
		Height:       cfg.height,
		HangerHeight: cfg.hangerHeight,
		CableLength:  cfg.cableLength,
		Seats:        cfg.seats,
		Segments:     cfg.segments,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		Materials:    matNames,
		BoundsMin:    mgondCleanVec3(bMin),
		BoundsMax:    mgondCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGondolaGLB generates a procedural gondola GLB and writes it atomically to outPath.
func WriteMeshGondolaGLB(outPath string, opts MeshGondolaOptions) (MeshGondolaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGondolaReport{}, errors.New("gen mesh gondola: output path is required")
	}

	built, rep, err := BuildMeshGondola(opts)
	if err != nil {
		return MeshGondolaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGondolaReport{}, fmt.Errorf("gen mesh gondola: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGondolaReport{}, fmt.Errorf("gen mesh gondola: mkdir: %w", err)
	}
	if err := mgondWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGondolaReport{}, fmt.Errorf("gen mesh gondola: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: Alpine ski-resort aerial cable-car gondola cabin
// ---------------------------------------------------------------------------

func mgondBuildAlpine(cfg mgondNormalizedOpts, rng *mgondRNG, bs *mgondBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	halfL := L * 0.5
	halfW := W * 0.5
	jitter := 1.0 + (rng.Float64()-0.5)*0.02

	// Lower sculpted red cabin hull from Y=0 to beltline (0.42*H).
	hullLevels := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.00 * H, 0.80, 0.78, 3.2},
		{0.06 * H, 0.92, 0.90, 3.4},
		{0.18 * H, 1.00 * jitter, 0.99, 3.6},
		{0.34 * H, 1.00 * jitter, 1.00, 3.8},
		{0.42 * H, 0.98 * jitter, 0.98, 3.8},
	}
	hullRings := make([][]mgondVec3, len(hullLevels))
	for i, lv := range hullLevels {
		hullRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.body, hullRings, true, true, true, false)

	// Silver bumper & beltline rub-rail around cabin perimeter.
	beltRings := [][]mgondVec3{
		mgondSuperellipseRing(0.405*H, halfL*1.015, halfW*1.015, 3.8, segs),
		mgondSuperellipseRing(0.445*H, halfL*1.015, halfW*1.015, 3.8, segs),
	}
	mgondAddLoft(&bs.trim, beltRings, true, true, true, false)

	// Lower chassis skid / shock bumper pads under floor.
	mgondAddBox(&bs.metal, 0, 0.015*H, 0, L*0.72, 0.03*H, W*0.70)

	// Wraparound panoramic tinted glass shell (0.43*H to 0.84*H).
	glassLevels := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.43 * H, 0.955, 0.955, 3.8},
		{0.64 * H, 0.945, 0.945, 3.6},
		{0.84 * H, 0.885, 0.885, 3.4},
	}
	glassRings := make([][]mgondVec3, len(glassLevels))
	for i, lv := range glassLevels {
		glassRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.glass, glassRings, true, false, false, false)

	// Four structural corner pillars and door mullions bridging hull to roof.
	pillarAngles := []float64{
		0.22 * math.Pi, 0.78 * math.Pi,
		1.22 * math.Pi, 1.78 * math.Pi,
		0.50 * math.Pi, 1.50 * math.Pi,
	}
	for idx, ang := range pillarAngles {
		pBot := mgondSuperellipsePt(0.41*H, halfL*0.975, halfW*0.975, 3.8, ang)
		pTop := mgondSuperellipsePt(0.85*H, halfL*0.895, halfW*0.895, 3.4, ang)
		rad := 0.038 * math.Min(L, W)
		if idx >= 4 {
			rad *= 0.65 // slimmer center door seam mullion
		}
		mgondAddCylinder(&bs.body, pBot, pTop, rad, rad*0.92, 8, false, true, true)
	}

	// Curved aerodynamic red roof cap (0.83*H to 1.00*H).
	roofLevels := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.83 * H, 0.91, 0.91, 3.4},
		{0.91 * H, 0.83, 0.83, 3.2},
		{0.97 * H, 0.66, 0.66, 3.0},
		{1.00 * H, 0.44, 0.44, 2.8},
	}
	roofRings := make([][]mgondVec3, len(roofLevels))
	for i, lv := range roofLevels {
		roofRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.body, roofRings, true, true, true, false)

	// Silver roof collar and mounting boss for hanger arm.
	mgondAddCylinder(&bs.trim,
		mgondVec3{0, 0.98 * H, 0},
		mgondVec3{0, 1.03 * H, 0},
		0.14*W, 0.12*W, max(10, segs/2), false, true, true)

	// Exterior ski/snowboard rack baskets mounted on both +Z and -Z doors.
	rackW := L * 0.48
	rackH := H * 0.34
	rackD := W * 0.11
	for _, side := range []float64{-1, 1} {
		rz := side * (halfW + rackD*0.52)
		// Bottom slotted basket tray.
		mgondAddBox(&bs.metal, 0, 0.14*H, rz, rackW, 0.025*H, rackD)
		// Outer front/back retainer rails.
		mgondAddBox(&bs.metal, 0, 0.14*H+rackH*0.5, side*(halfW+rackD*0.98), rackW, 0.022*H, 0.018*W)
		mgondAddBox(&bs.metal, 0, 0.14*H+rackH, side*(halfW+rackD*0.98), rackW, 0.022*H, 0.018*W)
		// Vertical divider bars for individual ski slots.
		divCount := 5
		for d := 0; d < divCount; d++ {
			t := -0.5 + float64(d)/float64(divCount-1)
			dx := t * rackW * 0.94
			mgondAddCylinder(&bs.metal,
				mgondVec3{dx, 0.14 * H, side * (halfW + rackD*0.96)},
				mgondVec3{dx, 0.14*H + rackH, side * (halfW + rackD*0.96)},
				0.010*W, 0.010*W, 6, false, true, true)
			// Mounting bracket back to hull.
			mgondAddBox(&bs.metal, dx, 0.14*H+rackH*0.85, side*(halfW+rackD*0.48), 0.018*L, 0.018*H, rackD)
		}
	}

	// Interior facing benches along -X and +X ends, scaled by Seats.
	perSide := max(1, cfg.seats/2)
	benchW := W * 0.72
	benchD := L * 0.22
	benchY := 0.24 * H
	for _, end := range []float64{-1, 1} {
		bx := end * (halfL*0.86 - benchD*0.5)
		// Bench seat plank.
		mgondAddBox(&bs.trim, bx, benchY, 0, benchD, 0.04*H, benchW)
		// Bench backrest cushion.
		mgondAddBox(&bs.trim, end*(halfL*0.87), benchY+0.12*H, 0, 0.035*L, 0.18*H, benchW*0.96)
		// Seat divider ribs matching passenger count.
		for s := 0; s < perSide; s++ {
			tz := -0.42 + 0.84*(float64(s)+0.5)/float64(perSide)
			mgondAddBox(&bs.wood, bx, benchY+0.026*H, tz*benchW, benchD*0.82, 0.012*H, benchW/float64(perSide)*0.78)
		}
	}
	// Central vertical grab pole inside cabin.
	mgondAddCylinder(&bs.metal,
		mgondVec3{0, 0.05 * H, 0},
		mgondVec3{0, 0.94 * H, 0},
		0.018*W, 0.018*W, 8, false, true, true)

	// Warm interior ceiling lamp dome.
	mgondAddEllipsoid(&bs.accent, mgondVec3{0, 0.94 * H, 0}, 0.14*L, 0.035*H, 0.14*W, 12, 6)

	// Curved gooseneck steel hanger arm, twin-wheel cable grip carriage, and taut haul-rope cable.
	if cfg.hangerHeight > 0 {
		topY := H + cfg.hangerHeight
		armR := 0.042 * math.Min(L, W)
		armPts := []mgondVec3{
			{0, 1.01 * H, 0},
			{0, H + cfg.hangerHeight*0.24, -halfW * 0.22},
			{0, H + cfg.hangerHeight*0.56, -halfW * 0.42},
			{0, H + cfg.hangerHeight*0.82, -halfW * 0.26},
			{0, topY - 0.12*cfg.hangerHeight, -halfW * 0.06},
			{0, topY - 0.04*cfg.hangerHeight, 0},
		}
		armRadii := []float64{armR * 1.25, armR * 1.12, armR, armR * 0.96, armR * 0.92, armR * 0.85}
		mgondAddTube(&bs.metal, armPts, armRadii, max(8, segs/2), true, true)

		// Overhead detachable cable-grip carriage box & shock damper.
		gripLen := L * 0.36
		gripH := math.Max(0.14, cfg.hangerHeight*0.14)
		gripW := math.Max(0.14, W*0.11)
		mgondAddBox(&bs.metal, 0, topY-gripH*0.35, 0, gripLen, gripH*0.7, gripW)
		// Twin grooved guide wheels / sheaves along X.
		wheelR := gripH * 0.58
		wheelMinor := wheelR * 0.24
		for _, sx := range []float64{-1, 1} {
			wx := sx * gripLen * 0.36
			mgondAddTorus(&bs.metal, mgondVec3{wx, topY + wheelR*0.25, 0}, mgondVec3{0, 0, 1}, wheelR, wheelMinor, max(12, segs), 8)
			mgondAddCylinder(&bs.trim,
				mgondVec3{wx, topY + wheelR*0.25, -gripW * 0.65},
				mgondVec3{wx, topY + wheelR*0.25, gripW * 0.65},
				wheelR*0.32, wheelR*0.32, 8, false, true, true)
		}
		// Taut steel haul-rope cable segment along X.
		if cfg.cableLength > 0 {
			cableY := topY + wheelR*0.25
			cableR := math.Max(0.018, 0.012*W)
			mgondAddCylinder(&bs.metal,
				mgondVec3{-cfg.cableLength * 0.5, cableY, 0},
				mgondVec3{cfg.cableLength * 0.5, cableY, 0},
				cableR, cableR, max(8, segs/2), false, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Venetian black-lacquered canal gondola boat
// ---------------------------------------------------------------------------

func mgondBuildVenetian(cfg mgondNormalizedOpts, rng *mgondRNG, bs *mgondBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	halfL := L * 0.5
	halfW := W * 0.5
	asym := 0.025 * W * (1.0 + (rng.Float64()-0.5)*0.1) // subtle traditional Venetian hull asymmetry

	// Build slender curved hull along X from stern (-halfL) to bow (+halfL).
	stations := max(14, segs)
	crossPts := 12 // U-shaped open hull cross section (exterior & interior)
	outerRings := make([][]mgondVec3, stations+1)
	innerRings := make([][]mgondVec3, stations+1)
	wallThick := math.Max(0.028, W*0.032)

	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations) // 0 = stern (-X), 1 = bow (+X)
		u := 2.0*t - 1.0                    // -1..+1
		x := u * halfL

		// Width tapers gracefully to fine points at bow & stern.
		beamFactor := math.Pow(math.Max(0.0, 1.0-u*u), 0.72)
		if beamFactor < 0.025 {
			beamFactor = 0.025
		}
		hw := halfW * beamFactor

		// Rocker keel rises smoothly toward stern and bow.
		rocker := 0.0
		if math.Abs(u) > 0.35 {
			r := (math.Abs(u) - 0.35) / 0.65
			rocker = r * r * H * 0.78
			if u < 0 {
				rocker *= 1.18 // stern rises slightly higher
			}
		}
		sheer := H * (0.68 + 0.42*u*u)
		if u < 0 {
			sheer += H * 0.14 * math.Pow(math.Max(0, -u-0.4)/0.6, 2)
		}

		// Slight traditional banana-curve offset along Z.
		zOff := asym * (1.0 - u*u)

		oRing := make([]mgondVec3, crossPts)
		iRing := make([]mgondVec3, crossPts)
		for j := 0; j < crossPts; j++ {
			// s goes from -1 (port gunwale) through 0 (keel) to +1 (starboard gunwale).
			s := -1.0 + 2.0*float64(j)/float64(crossPts-1)
			absS := math.Abs(s)
			// Flat bottom transitioning smoothly into flared gunwales.
			zOut := zOff + s*hw*(0.68+0.32*math.Pow(absS, 0.55))
			yOut := rocker + sheer*math.Pow(absS, 1.85)
			oRing[j] = mgondVec3{x, yOut, zOut}

			// Inner shell inset slightly for hull thickness.
			insetZ := wallThick * s
			if math.Abs(insetZ) > hw*0.45 {
				insetZ = hw * 0.45 * s
			}
			yIn := yOut + wallThick*(1.0-0.65*absS)
			iRing[j] = mgondVec3{x, yIn, zOut - insetZ}
		}
		outerRings[i] = oRing
		innerRings[i] = iRing
	}

	// Loft outer hull (outward normals) and inner hull (inward normals).
	mgondAddLoft(&bs.body, outerRings, false, false, false, false)
	mgondAddLoft(&bs.body, innerRings, false, false, false, true)

	// Gunwale cap rails joining outer and inner edges along port and starboard sides.
	portOuter := make([]mgondVec3, stations+1)
	portInner := make([]mgondVec3, stations+1)
	stbdOuter := make([]mgondVec3, stations+1)
	stbdInner := make([]mgondVec3, stations+1)
	for i := 0; i <= stations; i++ {
		portOuter[i] = outerRings[i][0]
		portInner[i] = innerRings[i][0]
		stbdOuter[i] = outerRings[i][crossPts-1]
		stbdInner[i] = innerRings[i][crossPts-1]
	}
	mgondAddStrip(&bs.body, portOuter, portInner, false)
	mgondAddStrip(&bs.body, stbdInner, stbdOuter, false)

	// Foredeck and aft rowing platform (dark walnut/mahogany wood decking).
	mgondAddBox(&bs.wood, halfL*0.64, H*0.64, 0, L*0.24, 0.04*H, W*0.44)
	mgondAddBox(&bs.wood, -halfL*0.66, H*0.72, 0, L*0.24, 0.04*H, W*0.42)
	// Interior wooden floorboards in passenger well.
	mgondAddBox(&bs.wood, 0.02*L, 0.08*H, 0, L*0.46, 0.03*H, W*0.58)
	// Interior curved hull ribs.
	for r := -3; r <= 3; r++ {
		rx := float64(r) * L * 0.068
		mgondAddBox(&bs.wood, rx, 0.11*H, 0, 0.025*L, 0.03*H, W*0.66)
	}

	// Distinctive polished-steel Venetian `ferro` bow ornament at +X prow.
	bowTip := outerRings[stations][crossPts/2]
	ferroBase := mgondVec3{bowTip.x - 0.03*L, bowTip.y + 0.05*H, 0}
	ferroH := H * 1.48
	ferroNeck := []mgondVec3{
		ferroBase,
		{ferroBase.x + 0.030*L, ferroBase.y + ferroH*0.26, 0},
		{ferroBase.x + 0.026*L, ferroBase.y + ferroH*0.56, 0},
		{ferroBase.x + 0.008*L, ferroBase.y + ferroH*0.80, 0},
		{ferroBase.x + 0.036*L, ferroBase.y + ferroH*0.95, 0},
	}
	ferroR := []float64{0.024 * W, 0.020 * W, 0.018 * W, 0.018 * W, 0.016 * W}
	mgondAddTube(&bs.metal, ferroNeck, ferroR, 8, true, true)
	// Iconic broad curved top blade (Doge's cap / corno) of the ferro.
	mgondAddBox(&bs.metal, ferroBase.x+0.058*L, ferroBase.y+ferroH*0.92, 0, 0.068*L, ferroH*0.26, 0.022*W)
	// 6 forward horizontal prongs (the six sestieri of Venice).
	for p := 0; p < 6; p++ {
		py := ferroBase.y + ferroH*(0.24+float64(p)*0.095)
		px := ferroBase.x + 0.044*L
		mgondAddBox(&bs.metal, px, py, 0, 0.044*L, ferroH*0.032, 0.018*W)
	}
	// 1 rear prong facing aft (Giudecca island).
	mgondAddBox(&bs.metal, ferroBase.x+0.002*L, ferroBase.y+ferroH*0.48, 0, 0.038*L, ferroH*0.038, 0.018*W)

	// Upturned decorative stern post (poppa) at -X.
	sternTip := outerRings[0][crossPts/2]
	sternPts := []mgondVec3{
		{sternTip.x + 0.02*L, sternTip.y, 0},
		{sternTip.x - 0.01*L, sternTip.y + 0.35*H, 0},
		{sternTip.x + 0.01*L, sternTip.y + 0.62*H, 0},
	}
	mgondAddTube(&bs.body, sternPts, []float64{0.032 * W, 0.024 * W, 0.016 * W}, 8, true, true)

	// Crimson velvet passenger armchair (poltrona) & side cushions scaled by Seats.
	chairX := -0.04 * L
	chairW := W * 0.62
	chairD := L * 0.085
	// Main plush velvet seat base & tall curved-style backrest.
	mgondAddBox(&bs.trim, chairX, 0.30*H, 0, chairD, 0.16*H, chairW)
	mgondAddBox(&bs.trim, chairX-chairD*0.44, 0.60*H, 0, 0.022*L, 0.50*H, chairW)
	// Plush velvet armrests with gilded brass trim finials.
	for _, side := range []float64{-1, 1} {
		az := side * (chairW*0.5 - 0.04*W)
		mgondAddBox(&bs.trim, chairX, 0.44*H, az, chairD*0.92, 0.16*H, 0.075*W)
		// Gilded brass seahorse / scrollwork side trim on gunwales.
		mgondAddBox(&bs.accent, chairX+0.06*L, 0.72*H, side*(halfW*0.92), L*0.22, 0.04*H, 0.024*W)
	}
	// Additional facing passenger stools/side benches when seats > 2.
	extraPairs := max(1, (cfg.seats-2)/2)
	for p := 0; p < extraPairs; p++ {
		sx := chairX + chairD*1.15 + float64(p)*L*0.072
		if sx > halfL*0.42 {
			break
		}
		for _, side := range []float64{-1, 1} {
			mgondAddBox(&bs.trim, sx, 0.28*H, side*(W*0.24), L*0.058, 0.14*H, W*0.22)
		}
	}

	// Sculpted wooden `forcola` rowlock on starboard aft quarter + wooden oar (`remo`).
	forcolaBase := mgondVec3{-halfL * 0.56, H * 0.80, halfW * 0.58}
	forcolaPts := []mgondVec3{
		forcolaBase,
		{forcolaBase.x + 0.01*L, forcolaBase.y + 0.22*H, forcolaBase.z + 0.03*W},
		{forcolaBase.x - 0.01*L, forcolaBase.y + 0.44*H, forcolaBase.z + 0.06*W},
		{forcolaBase.x + 0.02*L, forcolaBase.y + 0.56*H, forcolaBase.z + 0.02*W},
	}
	mgondAddTube(&bs.wood, forcolaPts, []float64{0.032 * W, 0.028 * W, 0.034 * W, 0.022 * W}, 8, true, true)
	// Wooden oar resting across the forcola and angling down toward water.
	oarTop := mgondVec3{forcolaBase.x - 0.14*L, forcolaBase.y + 0.92*H, forcolaBase.z - 0.16*W}
	oarPivot := mgondVec3{forcolaBase.x, forcolaBase.y + 0.44*H, forcolaBase.z + 0.08*W}
	oarBladeStart := mgondVec3{forcolaBase.x + 0.11*L, forcolaBase.y + 0.02*H, forcolaBase.z + 0.34*W}
	oarBladeEnd := mgondVec3{forcolaBase.x + 0.19*L, 0.06 * H, forcolaBase.z + 0.52*W}
	mgondAddCylinder(&bs.wood, oarTop, oarBladeStart, 0.016*W, 0.020*W, 8, false, true, true)
	// Flattened oar blade.
	bladeDir := mgondUnit(mgondSub(oarBladeEnd, oarBladeStart))
	bladeU, bladeV, bladeW := mgondOrthoBasis(bladeDir)
	bladeMid := mgondScale(mgondAdd(oarBladeStart, oarBladeEnd), 0.5)
	bladeLen := mgondLen(mgondSub(oarBladeEnd, oarBladeStart))
	mgondAddRotBox(&bs.wood, bladeMid, bladeW, bladeU, bladeV, bladeLen, 0.09*W, 0.014*W)
	_ = oarPivot

	// Bow brass lantern mounted on foredeck with warm emissive globe.
	lanX := halfL * 0.72
	lanY := H * 0.74
	mgondAddCylinder(&bs.metal,
		mgondVec3{lanX, lanY, 0},
		mgondVec3{lanX, lanY + 0.24*H, 0},
		0.016*W, 0.014*W, 8, false, true, true)
	// Lantern brass base and domed hood.
	mgondAddCylinder(&bs.metal,
		mgondVec3{lanX, lanY + 0.24*H, 0},
		mgondVec3{lanX, lanY + 0.29*H, 0},
		0.062*W, 0.072*W, 10, false, true, true)
	mgondAddCylinder(&bs.metal,
		mgondVec3{lanX, lanY + 0.45*H, 0},
		mgondVec3{lanX, lanY + 0.54*H, 0},
		0.076*W, 0.018*W, 10, false, true, true)
	// Glass lantern housing + warm glowing inner flame core.
	mgondAddCylinder(&bs.glass,
		mgondVec3{lanX, lanY + 0.29*H, 0},
		mgondVec3{lanX, lanY + 0.45*H, 0},
		0.056*W, 0.062*W, 10, false, false, false)
	mgondAddEllipsoid(&bs.accent, mgondVec3{lanX, lanY + 0.37*H, 0}, 0.032*W, 0.052*H, 0.032*W, 10, 6)
}

// ---------------------------------------------------------------------------
// Preset 3: Urban / mountain large boxy aerial sky-tram cabin
// ---------------------------------------------------------------------------

func mgondBuildTramway(cfg mgondNormalizedOpts, rng *mgondRNG, bs *mgondBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	halfL := L * 0.5
	halfW := W * 0.5
	jitter := 1.0 + (rng.Float64()-0.5)*0.02

	// Lower chassis skirt & painted cabin base (0..0.38*H).
	mgondAddBox(&bs.metal, 0, 0.03*H, 0, L*0.96*jitter, 0.06*H, W*0.94)
	mgondAddBox(&bs.body, 0, 0.22*H, 0, L*jitter, 0.34*H, W)
	// Crisp contrast stripe along beltline.
	mgondAddBox(&bs.trim, 0, 0.39*H, 0, L*1.01, 0.045*H, W*1.01)

	// Upper panoramic window band (0.41*H..0.86*H).
	winY := 0.635 * H
	winH := 0.45 * H
	mgondAddBox(&bs.glass, 0, winY, 0, L*0.965, winH, W*0.965)

	// Structural corner posts and window mullions.
	postW := math.Max(0.08, L*0.024)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgondAddBox(&bs.body, sx*(halfL-postW*0.5), winY, sz*(halfW-postW*0.5), postW*1.3, winH*1.02, postW*1.3)
		}
	}
	// Side window mullions and twin sliding passenger door frames on +Z and -Z.
	bayCount := 5
	for b := 1; b < bayCount; b++ {
		bx := -halfL + L*float64(b)/float64(bayCount)
		for _, sz := range []float64{-1, 1} {
			mgondAddBox(&bs.trim, bx, winY, sz*(halfW-0.015), postW*0.75, winH, 0.045)
		}
	}
	// Twin sliding passenger doors centered on each long side.
	doorW := L * 0.24
	for _, sz := range []float64{-1, 1} {
		// Upper sliding door track rail.
		mgondAddBox(&bs.metal, 0, 0.87*H, sz*(halfW+0.025), doorW*1.55, 0.035*H, 0.04)
		// Twin door leaf trim frames.
		for _, dx := range []float64{-0.25, 0.25} {
			mgondAddBox(&bs.trim, dx*doorW, 0.44*H, sz*(halfW+0.012), doorW*0.47, 0.78*H, 0.018)
		}
	}

	// Slightly crowned rooftop deck (0.86*H..1.00*H).
	mgondAddBox(&bs.trim, 0, 0.90*H, 0, L*1.01, 0.08*H, W*1.01)
	mgondAddBox(&bs.body, 0, 0.965*H, 0, L*0.92, 0.07*H, W*0.88)

	// Rooftop maintenance safety railing around perimeter.
	railY := 1.00 * H
	railH := 0.24 * H
	railR := 0.018
	rHalfL := halfL * 0.86
	rHalfW := halfW * 0.82
	corners := [][2]float64{
		{-rHalfL, -rHalfW}, {rHalfL, -rHalfW},
		{rHalfL, rHalfW}, {-rHalfL, rHalfW},
	}
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		mgondAddCylinder(&bs.metal, mgondVec3{c0[0], railY, c0[1]}, mgondVec3{c0[0], railY + railH, c0[1]}, railR, railR, 6, false, true, true)
		mgondAddCylinder(&bs.metal, mgondVec3{c0[0], railY + railH, c0[1]}, mgondVec3{c1[0], railY + railH, c1[1]}, railR, railR, 6, false, true, true)
		mgondAddCylinder(&bs.metal, mgondVec3{c0[0], railY + railH*0.52, c0[1]}, mgondVec3{c1[0], railY + railH*0.52, c1[1]}, railR*0.8, railR*0.8, 6, false, true, true)
	}
	// Intermediate railing stanchions along long sides.
	for _, sx := range []float64{-0.33, 0.33} {
		for _, sz := range []float64{-1, 1} {
			mgondAddCylinder(&bs.metal,
				mgondVec3{sx * rHalfL, railY, sz * rHalfW},
				mgondVec3{sx * rHalfL, railY + railH, sz * rHalfW},
				railR*0.9, railR*0.9, 6, false, true, true)
		}
	}

	// Interior perimeter facing benches scaled with Seats.
	benchY := 0.22 * H
	perEnd := max(2, cfg.seats/4)
	for _, end := range []float64{-1, 1} {
		mgondAddBox(&bs.trim, end*(halfL-0.28), benchY, 0, 0.38, 0.045*H, W*0.80)
		for s := 0; s < perEnd; s++ {
			tz := -0.36 + 0.72*(float64(s)+0.5)/float64(perEnd)
			mgondAddBox(&bs.wood, end*(halfL-0.28), benchY+0.03*H, tz*W*0.80, 0.32, 0.016*H, W*0.70/float64(perEnd))
		}
	}
	// Overhead interior grab rail & warm ceiling light strip.
	mgondAddCylinder(&bs.metal, mgondVec3{-halfL * 0.75, 0.80 * H, 0}, mgondVec3{halfL * 0.75, 0.80 * H, 0}, 0.02, 0.02, 8, false, true, true)
	mgondAddBox(&bs.accent, 0, 0.855*H, 0, L*0.66, 0.025*H, 0.14*W)
	// Roof warning beacon.
	mgondAddEllipsoid(&bs.accent, mgondVec3{halfL * 0.78, 1.03 * H, 0}, 0.06, 0.06, 0.06, 10, 6)

	// Multi-wheel articulated carriage hanger + dual heavy suspension arms + track/haul cables.
	if cfg.hangerHeight > 0 {
		topY := H + cfg.hangerHeight
		armSpanX := L * 0.30
		armR := 0.055 * math.Min(W, H)
		for _, sx := range []float64{-1, 1} {
			// Heavy twin A-frame suspension legs from cabin roof to overhead spreader beam.
			mgondAddCylinder(&bs.metal,
				mgondVec3{sx * armSpanX, 0.98 * H, -W * 0.22},
				mgondVec3{sx * armSpanX * 0.72, topY - 0.18*cfg.hangerHeight, 0},
				armR, armR*0.88, 10, false, true, true)
			mgondAddCylinder(&bs.metal,
				mgondVec3{sx * armSpanX, 0.98 * H, W * 0.22},
				mgondVec3{sx * armSpanX * 0.72, topY - 0.18*cfg.hangerHeight, 0},
				armR, armR*0.88, 10, false, true, true)
		}
		// Horizontal articulated bogie beam.
		bogieLen := L * 0.76
		mgondAddBox(&bs.metal, 0, topY-0.16*cfg.hangerHeight, 0, bogieLen, 0.16, 0.20)
		// 6 articulated track-rope sheaves / wheels along the bogie carriage.
		wheelCount := 6
		wheelR := math.Max(0.14, cfg.hangerHeight*0.09)
		for w := 0; w < wheelCount; w++ {
			t := -0.45 + 0.90*float64(w)/float64(wheelCount-1)
			wx := t * bogieLen
			mgondAddTorus(&bs.metal, mgondVec3{wx, topY, 0}, mgondVec3{0, 0, 1}, wheelR, wheelR*0.24, max(12, segs), 8)
			mgondAddCylinder(&bs.trim,
				mgondVec3{wx, topY, -0.16},
				mgondVec3{wx, topY, 0.16},
				wheelR*0.30, wheelR*0.30, 8, false, true, true)
		}
		// Twin track & haul cables.
		if cfg.cableLength > 0 {
			cableR := 0.028
			mgondAddCylinder(&bs.metal,
				mgondVec3{-cfg.cableLength * 0.5, topY + wheelR*0.85, 0},
				mgondVec3{cfg.cableLength * 0.5, topY + wheelR*0.85, 0},
				cableR, cableR, max(8, segs/2), false, true, true)
			mgondAddCylinder(&bs.metal,
				mgondVec3{-cfg.cableLength * 0.5, topY - wheelR*1.15, 0},
				mgondVec3{cfg.cableLength * 0.5, topY - wheelR*1.15, 0},
				cableR*0.72, cableR*0.72, max(8, segs/2), false, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Retro 1960s rounded painted-metal Alpine egg cabin
// ---------------------------------------------------------------------------

func mgondBuildVintage(cfg mgondNormalizedOpts, rng *mgondRNG, bs *mgondBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	halfL := L * 0.5
	halfW := W * 0.5
	bulge := 1.0 + (rng.Float64()-0.5)*0.03

	// Classic 1960s bulbous egg-shaped lower painted-metal hull (0..0.46*H).
	eggLower := []struct {
		y  float64
		sx float64
		sz float64
	}{
		{0.00 * H, 0.58, 0.58},
		{0.08 * H, 0.78, 0.78},
		{0.20 * H, 0.94 * bulge, 0.94 * bulge},
		{0.34 * H, 1.00 * bulge, 1.00 * bulge},
		{0.46 * H, 0.98 * bulge, 0.98 * bulge},
	}
	lowerRings := make([][]mgondVec3, len(eggLower))
	for i, lv := range eggLower {
		lowerRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, 2.2, segs)
	}
	mgondAddLoft(&bs.body, lowerRings, true, true, true, false)

	// Retro cream two-tone beltline molding.
	beltRings := [][]mgondVec3{
		mgondSuperellipseRing(0.44*H, halfL*1.015*bulge, halfW*1.015*bulge, 2.2, segs),
		mgondSuperellipseRing(0.50*H, halfL*1.005*bulge, halfW*1.005*bulge, 2.2, segs),
	}
	mgondAddLoft(&bs.trim, beltRings, true, true, true, false)

	// Rounded panoramic vintage window band (0.49*H..0.80*H).
	winRings := [][]mgondVec3{
		mgondSuperellipseRing(0.49*H, halfL*0.96, halfW*0.96, 2.2, segs),
		mgondSuperellipseRing(0.65*H, halfL*0.93, halfW*0.93, 2.1, segs),
		mgondSuperellipseRing(0.80*H, halfL*0.84, halfW*0.84, 2.1, segs),
	}
	mgondAddLoft(&bs.glass, winRings, true, false, false, false)

	// Cream window pillar dividers around the egg cabin.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p0 := mgondSuperellipsePt(0.47*H, halfL*0.98, halfW*0.98, 2.2, ang)
		p1 := mgondSuperellipsePt(0.81*H, halfL*0.86, halfW*0.86, 2.1, ang)
		mgondAddCylinder(&bs.trim, p0, p1, 0.032*W, 0.028*W, 8, false, true, true)
	}

	// Domed painted-metal egg roof (0.79*H..1.00*H).
	eggRoof := []struct {
		y  float64
		sx float64
		sz float64
	}{
		{0.79 * H, 0.87, 0.87},
		{0.87 * H, 0.74, 0.74},
		{0.94 * H, 0.54, 0.54},
		{0.985 * H, 0.30, 0.30},
		{1.00 * H, 0.14, 0.14},
	}
	roofRings := make([][]mgondVec3, len(eggRoof))
	for i, lv := range eggRoof {
		roofRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, 2.1, segs)
	}
	mgondAddLoft(&bs.body, roofRings, true, true, true, false)

	// Vintage curved wooden benches inside cabin.
	for _, end := range []float64{-1, 1} {
		mgondAddBox(&bs.wood, end*halfL*0.52, 0.28*H, 0, L*0.20, 0.04*H, W*0.64)
		mgondAddBox(&bs.wood, end*halfL*0.64, 0.38*H, 0, L*0.04, 0.16*H, W*0.60)
	}
	// Warm glowing retro ceiling dome lamp.
	mgondAddEllipsoid(&bs.accent, mgondVec3{0, 0.90 * H, 0}, 0.13*L, 0.055*H, 0.13*W, 12, 8)
	// Brass lamp bezel ring.
	mgondAddTorus(&bs.trim, mgondVec3{0, 0.93 * H, 0}, mgondVec3{0, 1, 0}, 0.135*W, 0.015*W, 12, 6)

	// Classic tubular steel hanger arm & compact overhead grip carriage.
	if cfg.hangerHeight > 0 {
		topY := H + cfg.hangerHeight
		armR := 0.036 * math.Min(L, W)
		armPts := []mgondVec3{
			{0, 0.99 * H, 0},
			{0, H + cfg.hangerHeight*0.35, -halfW * 0.28},
			{0, H + cfg.hangerHeight*0.75, -halfW * 0.24},
			{0, topY - 0.05*cfg.hangerHeight, 0},
		}
		mgondAddTube(&bs.metal, armPts, []float64{armR * 1.15, armR, armR * 0.95, armR * 0.85}, max(8, segs/2), true, true)

		// Compact vintage grip clamp and guide pulley.
		mgondAddBox(&bs.metal, 0, topY-0.06, 0, L*0.26, 0.14, 0.14)
		wheelR := math.Max(0.08, cfg.hangerHeight*0.075)
		mgondAddTorus(&bs.metal, mgondVec3{0, topY + wheelR*0.2, 0}, mgondVec3{0, 0, 1}, wheelR, wheelR*0.26, max(12, segs), 8)
		if cfg.cableLength > 0 {
			mgondAddCylinder(&bs.metal,
				mgondVec3{-cfg.cableLength * 0.5, topY + wheelR*0.2, 0},
				mgondVec3{cfg.cableLength * 0.5, topY + wheelR*0.2, 0},
				0.020, 0.020, max(8, segs/2), false, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 5: Sleek white-and-cyan futuristic suspended city transit sky-pod
// ---------------------------------------------------------------------------

func mgondBuildScifi(cfg mgondNormalizedOpts, rng *mgondRNG, bs *mgondBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments
	halfL := L * 0.5
	halfW := W * 0.5
	jitter := 1.0 + (rng.Float64()-0.5)*0.02

	// Sleek aerodynamic white composite lower pod hull (0..0.44*H).
	podLower := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.00 * H, 0.62, 0.56, 2.4},
		{0.08 * H, 0.82, 0.78, 2.6},
		{0.22 * H, 0.98 * jitter, 0.96, 2.8},
		{0.38 * H, 1.00 * jitter, 1.00, 3.0},
		{0.44 * H, 0.98 * jitter, 0.98, 3.0},
	}
	lowerRings := make([][]mgondVec3, len(podLower))
	for i, lv := range podLower {
		lowerRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.body, lowerRings, true, true, true, false)

	// Dark carbon-fiber lower keel diffuser & aerodynamic side chines.
	mgondAddBox(&bs.trim, 0, 0.03*H, 0, L*0.58, 0.05*H, W*0.48)

	// Wraparound dark-tinted futuristic canopy visor (0.43*H..0.84*H).
	canopyLevels := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.43 * H, 0.95, 0.95, 3.0},
		{0.64 * H, 0.91, 0.92, 2.8},
		{0.84 * H, 0.78, 0.82, 2.6},
	}
	canopyRings := make([][]mgondVec3, len(canopyLevels))
	for i, lv := range canopyLevels {
		canopyRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.glass, canopyRings, true, false, false, false)

	// Sculpted white aero dorsal canopy spine & roof cowling (0.82*H..1.00*H).
	roofLevels := []struct {
		y  float64
		sx float64
		sz float64
		p  float64
	}{
		{0.82 * H, 0.80, 0.84, 2.6},
		{0.91 * H, 0.70, 0.72, 2.5},
		{0.97 * H, 0.52, 0.50, 2.4},
		{1.00 * H, 0.34, 0.30, 2.2},
	}
	roofRings := make([][]mgondVec3, len(roofLevels))
	for i, lv := range roofLevels {
		roofRings[i] = mgondSuperellipseRing(lv.y, halfL*lv.sx, halfW*lv.sz, lv.p, segs)
	}
	mgondAddLoft(&bs.body, roofRings, true, true, true, false)

	// Sleek dark carbon-fiber diagonal aero pillars.
	for _, ang := range []float64{0.28 * math.Pi, 0.72 * math.Pi, 1.28 * math.Pi, 1.72 * math.Pi} {
		p0 := mgondSuperellipsePt(0.42*H, halfL*0.97, halfW*0.97, 3.0, ang)
		p1 := mgondSuperellipsePt(0.84*H, halfL*0.80, halfW*0.84, 2.6, ang)
		mgondAddCylinder(&bs.trim, p0, p1, 0.032*W, 0.026*W, 8, false, true, true)
	}

	// Glowing cyan navigation light strips along beltline sides, nose, and tail.
	stripRings := [][]mgondVec3{
		mgondSuperellipseRing(0.405*H, halfL*1.012, halfW*1.012, 3.0, segs),
		mgondSuperellipseRing(0.432*H, halfL*1.012, halfW*1.012, 3.0, segs),
	}
	mgondAddLoft(&bs.accent, stripRings, true, false, false, false)
	// Nose and tail aerodynamic running light chevrons.
	for _, sx := range []float64{-1, 1} {
		mgondAddBox(&bs.accent, sx*(halfL*0.97), 0.24*H, 0, 0.04*L, 0.04*H, W*0.42)
	}

	// Minimalist futuristic interior contour seats scaled with Seats.
	perSide := max(1, cfg.seats/2)
	for _, end := range []float64{-1, 1} {
		for s := 0; s < perSide; s++ {
			tz := -0.34 + 0.68*(float64(s)+0.5)/float64(perSide)
			mgondAddBox(&bs.trim, end*halfL*0.48, 0.24*H, tz*W*0.72, L*0.16, 0.045*H, W*0.62/float64(perSide))
			mgondAddBox(&bs.trim, end*halfL*0.56, 0.36*H, tz*W*0.72, L*0.04, 0.22*H, W*0.58/float64(perSide))
		}
	}

	// Sleek magnetic rail grip pylon, inverted C-channel maglev clamp, and overhead guideway rail.
	if cfg.hangerHeight > 0 {
		topY := H + cfg.hangerHeight
		// Aerodynamic swept titanium pylon strut.
		mgondAddBox(&bs.body, 0, H+cfg.hangerHeight*0.42, 0, L*0.22, cfg.hangerHeight*0.84, W*0.10)
		// Maglev clamp housing (inverted U-channel wrapping guideway rail).
		clampLen := L * 0.44
		clampH := math.Max(0.18, cfg.hangerHeight*0.22)
		clampW := math.Max(0.28, W*0.20)
		mgondAddBox(&bs.metal, 0, topY-clampH*0.42, 0, clampLen, clampH*0.36, clampW)
		for _, sz := range []float64{-1, 1} {
			// Side electromagnetic stator shoes wrapping around guideway.
			mgondAddBox(&bs.metal, 0, topY+clampH*0.10, sz*(clampW*0.44), clampLen*0.96, clampH*0.72, clampW*0.16)
			// Glowing cyan maglev field status strip along clamp flanks.
			mgondAddBox(&bs.accent, 0, topY+clampH*0.08, sz*(clampW*0.53), clampLen*0.84, clampH*0.18, 0.018)
		}
		// Overhead maglev guideway beam / rail along X.
		if cfg.cableLength > 0 {
			mgondAddBox(&bs.metal, 0, topY+clampH*0.16, 0, cfg.cableLength, clampH*0.38, clampW*0.46)
			mgondAddBox(&bs.trim, 0, topY+clampH*0.42, 0, cfg.cableLength, clampH*0.14, clampW*0.34)
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry & math helpers (unique prefix mgond)
// ---------------------------------------------------------------------------

type mgondSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgondSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgondNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgondSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mgondVec3 struct {
	x, y, z float64
}

func mgondAdd(a, b mgondVec3) mgondVec3 { return mgondVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mgondSub(a, b mgondVec3) mgondVec3 { return mgondVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mgondScale(a mgondVec3, s float64) mgondVec3 { return mgondVec3{a.x * s, a.y * s, a.z * s} }

func mgondDot(a, b mgondVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mgondLen(a mgondVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mgondCross(a, b mgondVec3) mgondVec3 {
	return mgondVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgondUnit(a mgondVec3) mgondVec3 {
	nx, ny, nz := mgondNormalize3(a.x, a.y, a.z)
	return mgondVec3{nx, ny, nz}
}

func mgondOrthoBasis(axis mgondVec3) (mgondVec3, mgondVec3, mgondVec3) {
	w := mgondUnit(axis)
	ref := mgondVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgondVec3{1, 0, 0}
	}
	u := mgondUnit(mgondCross(ref, w))
	v := mgondUnit(mgondCross(w, u))
	return u, v, w
}

func mgondSuperellipsePt(y, rx, rz, p, angle float64) mgondVec3 {
	c := math.Cos(angle)
	s := math.Sin(angle)
	exp := 2.0 / p
	signC := 1.0
	if c < 0 {
		signC = -1.0
	}
	signS := 1.0
	if s < 0 {
		signS = -1.0
	}
	x := rx * signC * math.Pow(math.Abs(c), exp)
	z := -rz * signS * math.Pow(math.Abs(s), exp)
	return mgondVec3{x, y, z}
}

func mgondSuperellipseRing(y, rx, rz, p float64, segs int) []mgondVec3 {
	ring := make([]mgondVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = mgondSuperellipsePt(y, rx, rz, p, ang)
	}
	return ring
}

// mgondAddBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mgondAddBox(m *mgondSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgondAddRotBox(m, mgondVec3{cx, cy, cz}, mgondVec3{1, 0, 0}, mgondVec3{0, 1, 0}, mgondVec3{0, 0, 1}, sx, sy, sz)
}

// mgondAddRotBox appends an oriented box centered at c with orthonormal axes (ux, uy, uz) and extents (sx, sy, sz).
func mgondAddRotBox(m *mgondSubmesh, c, ux, uy, uz mgondVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mgondVec3 {
		return mgondAdd(c, mgondAdd(mgondScale(ux, ax*hx), mgondAdd(mgondScale(uy, ay*hy), mgondScale(uz, az*hz))))
	}
	face := func(a, b, d, e mgondVec3, n mgondVec3) {
		ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 1, 1)
		ie := m.AddVertex(e.x, e.y, e.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(ia, ib, id)
		m.AddTri(ia, id, ie)
	}
	// +Z, -Z, +X, -X, +Y, -Y
	face(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	face(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mgondScale(uz, -1))
	face(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	face(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mgondScale(ux, -1))
	face(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	face(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mgondScale(uy, -1))
}

// mgondAddStrip joins two equal-length polylines a and b with outward quad strips.
func mgondAddStrip(m *mgondSubmesh, a, b []mgondVec3, flip bool) {
	n := len(a)
	if n < 2 || len(b) != n {
		return
	}
	for i := 0; i < n-1; i++ {
		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)
		p00, p01 := a[i], b[i]
		p10, p11 := a[i+1], b[i+1]
		norm := mgondUnit(mgondCross(mgondSub(p01, p00), mgondSub(p10, p00)))
		if flip {
			norm = mgondScale(norm, -1)
		}
		va := m.AddVertex(p00.x, p00.y, p00.z, norm.x, norm.y, norm.z, u0, 0)
		vb := m.AddVertex(p01.x, p01.y, p01.z, norm.x, norm.y, norm.z, u0, 1)
		vc := m.AddVertex(p11.x, p11.y, p11.z, norm.x, norm.y, norm.z, u1, 1)
		vd := m.AddVertex(p10.x, p10.y, p10.z, norm.x, norm.y, norm.z, u1, 0)
		if flip {
			m.AddTri(va, vc, vb)
			m.AddTri(va, vd, vc)
		} else {
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mgondAddLoft lofts smoothly across an ordered slice of equal-length cross-section rings.
func mgondAddLoft(m *mgondSubmesh, rings [][]mgondVec3, closedRing, capStart, capEnd, flip bool) {
	R := len(rings)
	if R < 2 {
		return
	}
	S := len(rings[0])
	if S < 2 {
		return
	}
	segCount := S - 1
	if closedRing {
		segCount = S
	}

	// Precompute smooth vertex normals by averaging adjacent tangent cross products.
	norms := make([][]mgondVec3, R)
	for i := 0; i < R; i++ {
		norms[i] = make([]mgondVec3, S)
		for j := 0; j < S; j++ {
			var tRow mgondVec3
			if i == 0 {
				tRow = mgondSub(rings[1][j], rings[0][j])
			} else if i == R-1 {
				tRow = mgondSub(rings[R-1][j], rings[R-2][j])
			} else {
				tRow = mgondSub(rings[i+1][j], rings[i-1][j])
			}

			var tCol mgondVec3
			if closedRing {
				jPrev := (j - 1 + S) % S
				jNext := (j + 1) % S
				tCol = mgondSub(rings[i][jNext], rings[i][jPrev])
			} else if j == 0 {
				tCol = mgondSub(rings[i][1], rings[i][0])
			} else if j == S-1 {
				tCol = mgondSub(rings[i][S-1], rings[i][S-2])
			} else {
				tCol = mgondSub(rings[i][j+1], rings[i][j-1])
			}

			n := mgondUnit(mgondCross(tCol, tRow))
			if flip {
				n = mgondScale(n, -1)
			}
			norms[i][j] = n
		}
	}

	for i := 0; i < R-1; i++ {
		v0 := float64(i) / float64(R-1)
		v1 := float64(i+1) / float64(R-1)
		for j := 0; j < segCount; j++ {
			j1 := (j + 1) % S
			u0 := float64(j) / float64(segCount)
			u1 := float64(j+1) / float64(segCount)

			p00, n00 := rings[i][j], norms[i][j]
			p01, n01 := rings[i][j1], norms[i][j1]
			p11, n11 := rings[i+1][j1], norms[i+1][j1]
			p10, n10 := rings[i+1][j], norms[i+1][j]

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)

			if flip {
				m.AddTri(va, vc, vb)
				m.AddTri(va, vd, vc)
			} else {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		}
	}

	if closedRing && capStart {
		c := mgondRingCenter(rings[0])
		nCap := mgondVec3{0, -1, 0}
		if flip {
			nCap = mgondVec3{0, 1, 0}
		}
		ic := m.AddVertex(c.x, c.y, c.z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		ringIdx := make([]uint32, S)
		for j := 0; j < S; j++ {
			p := rings[0][j]
			ringIdx[j] = m.AddVertex(p.x, p.y, p.z, nCap.x, nCap.y, nCap.z, float64(j)/float64(S), 0)
		}
		for j := 0; j < S; j++ {
			j1 := (j + 1) % S
			if flip {
				m.AddTri(ic, ringIdx[j], ringIdx[j1])
			} else {
				m.AddTri(ic, ringIdx[j1], ringIdx[j])
			}
		}
	}

	if closedRing && capEnd {
		last := rings[R-1]
		c := mgondRingCenter(last)
		nCap := mgondVec3{0, 1, 0}
		if flip {
			nCap = mgondVec3{0, -1, 0}
		}
		ic := m.AddVertex(c.x, c.y, c.z, nCap.x, nCap.y, nCap.z, 0.5, 0.5)
		ringIdx := make([]uint32, S)
		for j := 0; j < S; j++ {
			p := last[j]
			ringIdx[j] = m.AddVertex(p.x, p.y, p.z, nCap.x, nCap.y, nCap.z, float64(j)/float64(S), 1)
		}
		for j := 0; j < S; j++ {
			j1 := (j + 1) % S
			if flip {
				m.AddTri(ic, ringIdx[j1], ringIdx[j])
			} else {
				m.AddTri(ic, ringIdx[j], ringIdx[j1])
			}
		}
	}
}

func mgondRingCenter(ring []mgondVec3) mgondVec3 {
	var sum mgondVec3
	for _, p := range ring {
		sum = mgondAdd(sum, p)
	}
	if len(ring) == 0 {
		return sum
	}
	return mgondScale(sum, 1.0/float64(len(ring)))
}

// mgondAddCylinder adds an oriented frustum or cylinder from p0 to p1.
func mgondAddCylinder(m *mgondSubmesh, p0, p1 mgondVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	axis := mgondSub(p1, p0)
	length := mgondLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mgondOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mgondVec3, rad, angle float64) mgondVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mgondAdd(base, mgondAdd(mgondScale(uAxis, rad*c), mgondScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mgondVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mgondAdd(mgondScale(uAxis, c), mgondScale(vAxis, s))
		return mgondUnit(mgondAdd(mgondScale(radDir, nr), mgondScale(wAxis, nw)))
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
		nStart := mgondScale(wAxis, -1)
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

// mgondAddTube sweeps a circular tube along a 3D polyline with parallel-transport frames.
func mgondAddTube(m *mgondSubmesh, pts []mgondVec3, radii []float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || len(radii) != len(pts) || sides < 3 {
		return
	}
	rings := make([][]mgondVec3, len(pts))
	tang0 := mgondUnit(mgondSub(pts[1], pts[0]))
	u, v, prevT := mgondOrthoBasis(tang0)

	for i, p := range pts {
		var t mgondVec3
		if i == 0 {
			t = tang0
		} else if i == len(pts)-1 {
			t = mgondUnit(mgondSub(pts[i], pts[i-1]))
		} else {
			t = mgondUnit(mgondSub(pts[i+1], pts[i-1]))
		}
		// Parallel transport u, v from prevT to t.
		uProj := mgondSub(u, mgondScale(t, mgondDot(u, t)))
		if mgondLen(uProj) > 1e-6 {
			u = mgondUnit(uProj)
			v = mgondUnit(mgondCross(t, u))
		} else {
			u, v, _ = mgondOrthoBasis(t)
		}
		prevT = t
		_ = prevT

		r := radii[i]
		ring := make([]mgondVec3, sides)
		for s := 0; s < sides; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(sides)
			ring[s] = mgondAdd(p, mgondAdd(mgondScale(u, r*math.Cos(ang)), mgondScale(v, r*math.Sin(ang))))
		}
		rings[i] = ring
	}
	mgondAddLoft(m, rings, true, capStart, capEnd, false)
}

// mgondAddTorus adds a closed torus centered at center with normal along axis.
func mgondAddTorus(m *mgondSubmesh, center, axis mgondVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mgondOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mgondVec3, mgondVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mgondAdd(mgondScale(uAxis, ca), mgondScale(vAxis, sa))
		n := mgondUnit(mgondAdd(mgondScale(radDir, cb), mgondScale(wAxis, sb)))
		p := mgondAdd(center, mgondAdd(mgondScale(radDir, majorR+minorR*cb), mgondScale(wAxis, minorR*sb)))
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

// mgondAddEllipsoid adds a UV ellipsoid centered at center with radii (rx, ry, rz).
func mgondAddEllipsoid(m *mgondSubmesh, center mgondVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 6 || vSegs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	eval := func(uFrac, vFrac float64) (mgondVec3, mgondVec3) {
		theta := uFrac * 2.0 * math.Pi
		phi := (vFrac - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		px := center.x + rx*cp*ct
		py := center.y + ry*sp
		pz := center.z - rz*cp*st
		nx, ny, nz := mgondNormalize3(cp*ct/rx, sp/ry, -cp*st/rz)
		return mgondVec3{px, py, pz}, mgondVec3{nx, ny, nz}
	}

	for j := 0; j < vSegs; j++ {
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		for i := 0; i < uSegs; i++ {
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			p00, n00 := eval(u0, v0)
			p10, n10 := eval(u1, v0)
			p11, n11 := eval(u1, v1)
			p01, n01 := eval(u0, v1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			if j > 0 {
				m.AddTri(va, vb, vc)
			}
			if j < vSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

func mgondNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgondRNG struct {
	state uint64
}

func mgondNewRNG(seed int64) *mgondRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgondRNG{state: s}
}

func (r *mgondRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgondRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mgondCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgondCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgondCleanZero(v[0]), mgondCleanZero(v[1]), mgondCleanZero(v[2])}
}

func mgondIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgondParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgondSRGBToLinear(float64(r) / 255.0),
		mgondSRGBToLinear(float64(g) / 255.0),
		mgondSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgondSRGBToLinear(c float64) float64 {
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

func mgondWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgondola-*.tmp")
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
