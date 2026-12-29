package authormeshtelevision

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
	mtlvDefaultPreset   = "vintage"
	mtlvDefaultScreenOn = true
	mtlvDefaultAntenna  = true
	mtlvDefaultLegs     = true
	mtlvDefaultSegments = 16
	mtlvDefaultSeed     = int64(1)

	mtlvMinDim      = 0.05
	mtlvMaxDim      = 20.0
	mtlvMinSegments = 8
	mtlvMaxSegments = 48

	mtlvEmissiveStrength = 1.45
)

// MeshTelevisionOptions configures BuildTelevision and WriteMeshTelevisionGLB.
type MeshTelevisionOptions struct {
	// Preset selects the television archetype:
	// vintage, crt80s, oled, spaceage, or stack.
	Preset string
	// Width is the optional overall X width in meters (0 uses the preset default; otherwise 0.05..20).
	Width float64
	// Height is the optional overall Y height in meters (0 uses the preset default; otherwise 0.05..20).
	Height float64
	// Depth is the optional overall Z depth in meters (0 uses the preset default; otherwise 0.05..20).
	Depth float64
	// ScreenOn enables emissive phosphor/OLED screen glow and status indicator lights.
	ScreenOn bool
	// Antenna toggles the rabbit-ear / dipole television antenna.
	Antenna bool
	// Legs toggles legs, pedestal stand, rubber feet, or rack base.
	Legs bool
	// Segments controls curved screen, cylinder, dial, and cable tessellation (8..48).
	Segments int
	// Seed controls deterministic PRNG variation (dial angles, antenna spread, stack tilt, cable drape).
	Seed int64
	// CabinetColor optionally overrides the main cabinet hex color (#RRGGBB).
	CabinetColor string
	// BezelColor optionally overrides the bezel/controls/cables hex color (#RRGGBB).
	BezelColor string
	// ChromeColor optionally overrides the chrome/brass/aluminum hardware hex color (#RRGGBB).
	ChromeColor string
	// ScreenColor optionally overrides the dark screen glass hex color (#RRGGBB).
	ScreenColor string
	// GlowColor optionally overrides the emissive screen glow hex color (#RRGGBB).
	GlowColor string
}

// DefaultMeshTelevisionOptions returns the default procedural television generator options.
func DefaultMeshTelevisionOptions() MeshTelevisionOptions {
	return MeshTelevisionOptions{
		Preset:   mtlvDefaultPreset,
		Width:    0,
		Height:   0,
		Depth:    0,
		ScreenOn: mtlvDefaultScreenOn,
		Antenna:  mtlvDefaultAntenna,
		Legs:     mtlvDefaultLegs,
		Segments: mtlvDefaultSegments,
		Seed:     mtlvDefaultSeed,
	}
}

// MeshTelevisionReport summarizes a BuildTelevision or WriteMeshTelevisionGLB run.
type MeshTelevisionReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Depth       float64    `json:"depth"`
	ScreenOn    bool       `json:"screenOn"`
	Antenna     bool       `json:"antenna"`
	Legs        bool       `json:"legs"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtlvPresetDefaults struct {
	width        float64
	height       float64
	depth        float64
	cabinetHex   string
	cabinetRough float32
	cabinetMetal float32
	bezelHex     string
	bezelRough   float32
	bezelMetal   float32
	chromeHex    string
	chromeRough  float32
	chromeMetal  float32
	grilleHex    string
	grilleRough  float32
	grilleMetal  float32
	screenHex    string
	glowHex      string
}

func mtlvDefaultsForPreset(preset string) mtlvPresetDefaults {
	switch preset {
	case "crt80s":
		return mtlvPresetDefaults{
			width:        0.64,
			height:       0.62,
			depth:        0.52,
			cabinetHex:   "#3a3e44",
			cabinetRough: 0.48,
			cabinetMetal: 0.06,
			bezelHex:     "#1e2024",
			bezelRough:   0.62,
			bezelMetal:   0.08,
			chromeHex:    "#bcc4cc",
			chromeRough:  0.22,
			chromeMetal:  0.88,
			grilleHex:    "#282b30",
			grilleRough:  0.82,
			grilleMetal:  0.08,
			screenHex:    "#151c22",
			glowHex:      "#5ce1e6",
		}
	case "oled":
		return mtlvPresetDefaults{
			width:        1.28,
			height:       0.80,
			depth:        0.22,
			cabinetHex:   "#1b1e23",
			cabinetRough: 0.28,
			cabinetMetal: 0.72,
			bezelHex:     "#101215",
			bezelRough:   0.45,
			bezelMetal:   0.18,
			chromeHex:    "#cfd4dc",
			chromeRough:  0.20,
			chromeMetal:  0.90,
			grilleHex:    "#262930",
			grilleRough:  0.85,
			grilleMetal:  0.05,
			screenHex:    "#0a0d12",
			glowHex:      "#58b0ff",
		}
	case "spaceage":
		return mtlvPresetDefaults{
			width:        0.66,
			height:       0.98,
			depth:        0.44,
			cabinetHex:   "#7a4828",
			cabinetRough: 0.40,
			cabinetMetal: 0.04,
			bezelHex:     "#e6dcc8",
			bezelRough:   0.36,
			bezelMetal:   0.04,
			chromeHex:    "#d8c27a",
			chromeRough:  0.20,
			chromeMetal:  0.90,
			grilleHex:    "#b8a484",
			grilleRough:  0.86,
			grilleMetal:  0.04,
			screenHex:    "#182628",
			glowHex:      "#7cf0d4",
		}
	case "stack":
		return mtlvPresetDefaults{
			width:        0.92,
			height:       1.18,
			depth:        0.54,
			cabinetHex:   "#363a3e",
			cabinetRough: 0.56,
			cabinetMetal: 0.26,
			bezelHex:     "#1c1f22",
			bezelRough:   0.68,
			bezelMetal:   0.10,
			chromeHex:    "#98a0a8",
			chromeRough:  0.34,
			chromeMetal:  0.82,
			grilleHex:    "#2a2d30",
			grilleRough:  0.84,
			grilleMetal:  0.12,
			screenHex:    "#141e1c",
			glowHex:      "#60ff98",
		}
	default: // vintage
		return mtlvPresetDefaults{
			width:        0.78,
			height:       0.92,
			depth:        0.48,
			cabinetHex:   "#6b3e26",
			cabinetRough: 0.42,
			cabinetMetal: 0.04,
			bezelHex:     "#d8ccb4",
			bezelRough:   0.50,
			bezelMetal:   0.04,
			chromeHex:    "#d4be74",
			chromeRough:  0.22,
			chromeMetal:  0.88,
			grilleHex:    "#a68e68",
			grilleRough:  0.88,
			grilleMetal:  0.04,
			screenHex:    "#1a2422",
			glowHex:      "#8cd8ff",
		}
	}
}

type mtlvNormalizedOpts struct {
	preset       string
	width        float64
	height       float64
	depth        float64
	screenOn     bool
	antenna      bool
	legs         bool
	segments     int
	seed         int64
	defaults     mtlvPresetDefaults
	cabinetColor [3]float64
	bezelColor   [3]float64
	chromeColor  [3]float64
	grilleColor  [3]float64
	screenColor  [3]float64
	glowColor    [3]float64
}

func mtlvNormalizeOptions(opts MeshTelevisionOptions) (mtlvNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtlvDefaultPreset
	}
	switch preset {
	case "vintage", "crt80s", "oled", "spaceage", "stack":
	default:
		return mtlvNormalizedOpts{}, fmt.Errorf("gen mesh television: unsupported preset %q (want vintage, crt80s, oled, spaceage, or stack)", opts.Preset)
	}

	def := mtlvDefaultsForPreset(preset)

	w := opts.Width
	if w == 0 {
		w = def.width
	} else if !mtlvIsFinite(w) || w < mtlvMinDim || w > mtlvMaxDim {
		return mtlvNormalizedOpts{}, fmt.Errorf("gen mesh television: width must be 0 or in [%v, %v], got %v", mtlvMinDim, mtlvMaxDim, opts.Width)
	}

	h := opts.Height
	if h == 0 {
		h = def.height
	} else if !mtlvIsFinite(h) || h < mtlvMinDim || h > mtlvMaxDim {
		return mtlvNormalizedOpts{}, fmt.Errorf("gen mesh television: height must be 0 or in [%v, %v], got %v", mtlvMinDim, mtlvMaxDim, opts.Height)
	}

	d := opts.Depth
	if d == 0 {
		d = def.depth
	} else if !mtlvIsFinite(d) || d < mtlvMinDim || d > mtlvMaxDim {
		return mtlvNormalizedOpts{}, fmt.Errorf("gen mesh television: depth must be 0 or in [%v, %v], got %v", mtlvMinDim, mtlvMaxDim, opts.Depth)
	}

	segs := opts.Segments
	if segs == 0 {
		segs = mtlvDefaultSegments
	}
	if segs < mtlvMinSegments || segs > mtlvMaxSegments {
		return mtlvNormalizedOpts{}, fmt.Errorf("gen mesh television: segments must be in [%d, %d], got %d", mtlvMinSegments, mtlvMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mtlvParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	cabinetColor, err := parseOrDefault(opts.CabinetColor, def.cabinetHex, "cabinet-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}
	bezelColor, err := parseOrDefault(opts.BezelColor, def.bezelHex, "bezel-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}
	chromeColor, err := parseOrDefault(opts.ChromeColor, def.chromeHex, "chrome-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}
	grilleColor, err := parseOrDefault("", def.grilleHex, "grille-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}
	screenColor, err := parseOrDefault(opts.ScreenColor, def.screenHex, "screen-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}
	glowColor, err := parseOrDefault(opts.GlowColor, def.glowHex, "glow-color")
	if err != nil {
		return mtlvNormalizedOpts{}, err
	}

	return mtlvNormalizedOpts{
		preset:       preset,
		width:        w,
		height:       h,
		depth:        d,
		screenOn:     opts.ScreenOn,
		antenna:      opts.Antenna,
		legs:         opts.Legs,
		segments:     segs,
		seed:         opts.Seed,
		defaults:     def,
		cabinetColor: cabinetColor,
		bezelColor:   bezelColor,
		chromeColor:  chromeColor,
		grilleColor:  grilleColor,
		screenColor:  screenColor,
		glowColor:    glowColor,
	}, nil
}

type mtlvParts struct {
	cabinet *mtlvSubmesh
	bezel   *mtlvSubmesh
	chrome  *mtlvSubmesh
	grille  *mtlvSubmesh
	screen  *mtlvSubmesh
}

// BuildTelevision constructs a deterministic procedural television prop model.
func BuildTelevision(opts MeshTelevisionOptions) (*scenemodel.Built, MeshTelevisionReport, error) {
	cfg, err := mtlvNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTelevisionReport{}, err
	}

	p := &mtlvParts{
		cabinet: &mtlvSubmesh{},
		bezel:   &mtlvSubmesh{},
		chrome:  &mtlvSubmesh{},
		grille:  &mtlvSubmesh{},
		screen:  &mtlvSubmesh{},
	}
	rng := mtlvNewRNG(cfg.seed)

	switch cfg.preset {
	case "vintage":
		mtlvBuildVintage(cfg, rng, p)
	case "crt80s":
		mtlvBuildCRT80s(cfg, rng, p)
	case "oled":
		mtlvBuildOLED(cfg, rng, p)
	case "spaceage":
		mtlvBuildSpaceAge(cfg, rng, p)
	case "stack":
		mtlvBuildStack(cfg, rng, p)
	}

	// Ground all submeshes cleanly at Y = 0.
	allSubs := []*mtlvSubmesh{p.cabinet, p.bezel, p.chrome, p.grille, p.screen}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].Y += shift
			}
		}
	}

	var screenEmissive math3d.Vec3
	screenBase := math3d.Vec4{
		X: float32(cfg.screenColor[0]),
		Y: float32(cfg.screenColor[1]),
		Z: float32(cfg.screenColor[2]),
		W: 1.0,
	}
	screenRough := float32(0.08)
	if cfg.screenOn {
		screenEmissive = math3d.Vec3{
			X: float32(cfg.glowColor[0] * mtlvEmissiveStrength),
			Y: float32(cfg.glowColor[1] * mtlvEmissiveStrength),
			Z: float32(cfg.glowColor[2] * mtlvEmissiveStrength),
		}
		// Blend base color slightly toward glow for realistic lit phosphor/OLED response.
		screenBase = math3d.Vec4{
			X: float32(cfg.screenColor[0]*0.35 + cfg.glowColor[0]*0.65),
			Y: float32(cfg.screenColor[1]*0.35 + cfg.glowColor[1]*0.65),
			Z: float32(cfg.screenColor[2]*0.35 + cfg.glowColor[2]*0.65),
			W: 1.0,
		}
		screenRough = 0.10
	}

	type mtlvSlot struct {
		name      string
		sub       *mtlvSubmesh
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mtlvSlot{
		{
			name: "tv_cabinet",
			sub:  p.cabinet,
			baseColor: math3d.Vec4{
				X: float32(cfg.cabinetColor[0]),
				Y: float32(cfg.cabinetColor[1]),
				Z: float32(cfg.cabinetColor[2]),
				W: 1.0,
			},
			roughness: cfg.defaults.cabinetRough,
			metallic:  cfg.defaults.cabinetMetal,
		},
		{
			name: "tv_bezel",
			sub:  p.bezel,
			baseColor: math3d.Vec4{
				X: float32(cfg.bezelColor[0]),
				Y: float32(cfg.bezelColor[1]),
				Z: float32(cfg.bezelColor[2]),
				W: 1.0,
			},
			roughness: cfg.defaults.bezelRough,
			metallic:  cfg.defaults.bezelMetal,
		},
		{
			name: "tv_chrome",
			sub:  p.chrome,
			baseColor: math3d.Vec4{
				X: float32(cfg.chromeColor[0]),
				Y: float32(cfg.chromeColor[1]),
				Z: float32(cfg.chromeColor[2]),
				W: 1.0,
			},
			roughness: cfg.defaults.chromeRough,
			metallic:  cfg.defaults.chromeMetal,
		},
		{
			name: "tv_grille",
			sub:  p.grille,
			baseColor: math3d.Vec4{
				X: float32(cfg.grilleColor[0]),
				Y: float32(cfg.grilleColor[1]),
				Z: float32(cfg.grilleColor[2]),
				W: 1.0,
			},
			roughness: cfg.defaults.grilleRough,
			metallic:  cfg.defaults.grilleMetal,
		},
		{
			name:      "tv_screen",
			sub:       p.screen,
			baseColor: screenBase,
			roughness: screenRough,
			metallic:  0.10,
			emissive:  screenEmissive,
		},
	}

	modelParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.sub.positions,
			Normals:   sl.sub.normals,
			UVs:       sl.sub.uvs,
			Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
		})
		for _, v := range mesh.Positions {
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "tv_screen", // seen from both sides
				BaseColor:   sl.baseColor,
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				Emissive:    sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "television_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshTelevisionReport{}, fmt.Errorf("gen mesh television: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	rep := MeshTelevisionReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Height:      cfg.height,
		Depth:       cfg.depth,
		ScreenOn:    cfg.screenOn,
		Antenna:     cfg.antenna,
		Legs:        cfg.legs,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(modelParts),
		Materials:   matNames,
		BoundsMin:   mtlvCleanVec3(bMin),
		BoundsMax:   mtlvCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTelevisionGLB generates a procedural television prop and writes it atomically to outPath.
func WriteMeshTelevisionGLB(outPath string, opts MeshTelevisionOptions) (MeshTelevisionReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTelevisionReport{}, errors.New("gen mesh television: output path is required")
	}

	built, rep, err := BuildTelevision(opts)
	if err != nil {
		return MeshTelevisionReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTelevisionReport{}, fmt.Errorf("gen mesh television: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTelevisionReport{}, fmt.Errorf("gen mesh television: mkdir: %w", err)
	}
	if err := mtlvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTelevisionReport{}, fmt.Errorf("gen mesh television: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Preset builders
// =============================================================================

// mtlvBuildVintage constructs a classic 1950s walnut-veneer wooden console CRT TV
// on splayed tapered legs with brass tips, curved glass screen, side rotary VHF/UHF
// channel dials, slatted fabric speaker grille, and V-shaped chrome rabbit-ear antenna.
func mtlvBuildVintage(cfg mtlvNormalizedOpts, rng *mtlvRNG, p *mtlvParts) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments

	legH := 0.0
	if cfg.legs {
		legH = h * 0.28
		mtlvAddSplayedLegs(p, w, d, legH, w*0.026, w*0.015, segs, true)
	}

	cabH := h - legH
	if cfg.legs {
		cabH = h * 0.72
	}
	cabY := legH + cabH*0.5

	// Main walnut cabinet box with decorative top overhang and bottom molding rail.
	p.cabinet.AddBox(0, cabY, 0, w, cabH, d)
	p.cabinet.AddBox(0, legH+cabH+h*0.012, d*0.01, w*1.03, h*0.024, d*1.03)
	p.cabinet.AddBox(0, legH+h*0.012, d*0.01, w*1.02, h*0.024, d*1.02)

	// Rear hardboard back cover and protruding cathode-ray tube neck housing.
	p.bezel.AddBox(0, cabY, -d*0.5-d*0.03, w*0.86, cabH*0.84, d*0.06)
	p.bezel.AddCylinder(0, cabY, -d*0.55, 0, cabY, -d*0.55-d*0.14, cabH*0.16, cabH*0.11, segs, true, true)

	frontZ := d * 0.5

	// Front left: cream/ivory CRT mask bezel framing the convex curved screen.
	scrW := w * 0.58
	scrH := cabH * 0.76
	scrCX := -w * 0.14
	scrCY := cabY

	bezelPad := math.Min(w, cabH) * 0.055
	p.bezel.AddBox(scrCX, scrCY, frontZ+d*0.012, scrW+bezelPad*2, scrH+bezelPad*2, d*0.026)
	// Inner chrome trim lip around CRT mask.
	mtlvAddFrame(p.chrome, scrCX, scrCY, frontZ+d*0.026, scrW+bezelPad*0.5, scrH+bezelPad*0.5, bezelPad*0.32, d*0.016)

	// Convex curved 4:3 CRT glass screen.
	bulge := d * 0.085
	p.screen.AddCurvedScreen(scrCX, scrCY, frontZ+d*0.024, scrW, scrH, bulge, segs, segs, 0, 0, 0)

	// Front right upper: control panel with 2 large rotary VHF/UHF dials and 3 small knobs.
	ctrlX := w * 0.31
	ctrlW := w * 0.24
	ctrlTopY := legH + cabH*0.72
	ctrlTopH := cabH * 0.38
	p.bezel.AddBox(ctrlX, ctrlTopY, frontZ+d*0.012, ctrlW, ctrlTopH, d*0.022)
	mtlvAddFrame(p.chrome, ctrlX, ctrlTopY, frontZ+d*0.024, ctrlW, ctrlTopH, w*0.012, d*0.012)

	// VHF and UHF rotary channel dials.
	dialR := ctrlW * 0.28
	for i := 0; i < 2; i++ {
		dy := ctrlTopY + ctrlTopH*0.20 - float64(i)*ctrlTopH*0.42
		mtlvAddRotaryDial(p, ctrlX, dy, frontZ+d*0.024, dialR, d*0.048, rng.RangeFloat(-math.Pi, math.Pi), segs)
	}

	// 3 smaller tone/volume/brightness knobs along the bottom of the control panel.
	for i := -1; i <= 1; i++ {
		kx := ctrlX + float64(i)*ctrlW*0.28
		ky := ctrlTopY - ctrlTopH*0.40
		p.chrome.AddCylinder(kx, ky, frontZ+d*0.022, kx, ky, frontZ+d*0.048, ctrlW*0.075, ctrlW*0.065, max(8, segs/2), true, true)
	}
	// Small glowing power indicator jewel.
	p.screen.AddSphere(ctrlX+ctrlW*0.34, ctrlTopY+ctrlTopH*0.38, frontZ+d*0.028, w*0.010, w*0.010, w*0.008, 8, 6)

	// Front right lower: slatted woven fabric speaker grille.
	grX := ctrlX
	grY := legH + cabH*0.27
	grW := ctrlW
	grH := cabH * 0.36
	mtlvAddSlattedGrille(p, grX, grY, frontZ+d*0.012, grW, grH, d*0.020, 6, 0, 0, 0)

	// V-shaped chrome telescoping rabbit-ear antenna on top.
	if cfg.antenna {
		mtlvAddRabbitEars(p, rng, 0, legH+cabH+h*0.024, -d*0.06, w*0.44, h*0.36, segs, false)
	}
}

// mtlvBuildCRT80s constructs a chunky dark-gray 1980s/90s CRT bedroom gaming TV
// with integrated VCR deck, front RCA jacks, channel pushbuttons, side carry handles,
// and glowing retro screen.
func mtlvBuildCRT80s(cfg mtlvNormalizedOpts, rng *mtlvRNG, p *mtlvParts) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments

	footH := 0.0
	if cfg.legs {
		footH = h * 0.045
		footR := w * 0.055
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fx := sx * (w*0.5 - footR*1.4)
				fz := sz * (d*0.5 - footR*1.5)
				p.bezel.AddCylinder(fx, 0, fz, fx, footH, fz, footR*0.85, footR, max(8, segs/2), true, true)
			}
		}
	}

	bodyH := h - footH
	vcrH := bodyH * 0.20
	crtH := bodyH - vcrH

	// Bottom integrated VCR chassis & fascia.
	vcrY := footH + vcrH*0.5
	p.cabinet.AddBox(0, vcrY, d*0.02, w*0.98, vcrH, d*0.88)
	p.bezel.AddBox(0, vcrY, d*0.46, w*0.94, vcrH*0.82, d*0.04)
	// VHS cassette slot recess.
	slotW := w * 0.42
	slotH := vcrH * 0.30
	p.cabinet.AddBox(-w*0.18, vcrY+vcrH*0.10, d*0.485, slotW, slotH, d*0.015)
	p.chrome.AddBox(-w*0.18, vcrY+vcrH*0.10, d*0.492, slotW*0.92, slotH*0.22, d*0.008)
	// VCR transport pushbuttons (play, stop, rew, ff, eject).
	for i := 0; i < 5; i++ {
		bx := w*0.14 + float64(i)*w*0.052
		p.chrome.AddBox(bx, vcrY-vcrH*0.12, d*0.486, w*0.036, vcrH*0.22, d*0.018)
	}
	// Digital VCR clock display strip.
	p.screen.AddBox(w*0.24, vcrY+vcrH*0.16, d*0.486, w*0.16, vcrH*0.20, d*0.010)

	// Main chunky CRT upper housing (front cube + stepped tapered rear shell).
	crtY := footH + vcrH + crtH*0.5
	p.cabinet.AddBox(0, crtY, d*0.14, w, crtH, d*0.56)
	p.cabinet.AddBox(0, crtY+crtH*0.02, -d*0.22, w*0.78, crtH*0.82, d*0.32)
	p.bezel.AddBox(0, crtY+crtH*0.02, -d*0.42, w*0.52, crtH*0.56, d*0.14)

	// Side recessed carry handles on left and right flanks.
	for _, side := range []float64{-1, 1} {
		hx := side * (w*0.5 + w*0.012)
		p.bezel.AddBox(hx, crtY+crtH*0.08, d*0.10, w*0.024, crtH*0.24, d*0.22)
		p.cabinet.AddBox(hx+side*w*0.012, crtY+crtH*0.08, d*0.10, w*0.018, crtH*0.05, d*0.16)
	}

	frontZ := d * 0.42
	// Deep-set matte black CRT bezel + curved retro 4:3 screen.
	scrW := w * 0.78
	scrH := crtH * 0.72
	scrY := crtY + crtH*0.08
	p.bezel.AddBox(0, scrY, frontZ+d*0.018, scrW+w*0.09, scrH+crtH*0.09, d*0.036)
	p.screen.AddCurvedScreen(0, scrY, frontZ+d*0.034, scrW, scrH, d*0.085, segs, segs, 0, 0, 0)

	// Lower-front control strip: speaker grille, channel pushbuttons, and 3 composite RCA jacks.
	stripY := footH + vcrH + crtH*0.09
	// Left speaker grille.
	mtlvAddSlattedGrille(p, -w*0.30, stripY, frontZ+d*0.016, w*0.24, crtH*0.11, d*0.022, 4, 0, 0, 0)

	// Center channel/volume pushbuttons + power button.
	for i := 0; i < 6; i++ {
		bx := -w*0.10 + float64(i)*w*0.044
		p.bezel.AddBox(bx, stripY, frontZ+d*0.024, w*0.030, crtH*0.055, d*0.022)
	}
	p.chrome.AddBox(-w*0.10, stripY, frontZ+d*0.036, w*0.032, crtH*0.058, d*0.008)

	// Right front composite RCA jacks (Video / Audio L / Audio R).
	for i := 0; i < 3; i++ {
		rx := w*0.22 + float64(i)*w*0.055
		p.chrome.AddCylinder(rx, stripY, frontZ+d*0.014, rx, stripY, frontZ+d*0.038, w*0.016, w*0.014, max(8, segs/2), true, true)
		p.bezel.AddCylinder(rx, stripY, frontZ+d*0.036, rx, stripY, frontZ+d*0.042, w*0.008, w*0.008, max(8, segs/2), true, true)
	}

	// Compact 80s rabbit-ear antenna on top deck.
	if cfg.antenna {
		mtlvAddRabbitEars(p, rng, 0, footH+bodyH, -d*0.04, w*0.38, h*0.30, segs, false)
	}
}

// mtlvBuildOLED constructs a razor-thin modern widescreen flat-panel smart TV
// on a minimalist brushed aluminum pedestal stand with a front soundbar and glowing display.
func mtlvBuildOLED(cfg mtlvNormalizedOpts, rng *mtlvRNG, p *mtlvParts) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments

	panelThick := math.Max(0.012, d*0.075)
	panelH := h * 0.84
	standH := h * 0.16

	if cfg.legs {
		// Minimalist brushed aluminum pedestal base plate + curved central neck.
		baseW := w * 0.42
		baseD := d * 0.92
		baseThick := math.Max(0.010, h*0.016)
		p.chrome.AddBox(0, baseThick*0.5, 0, baseW, baseThick, baseD)
		// Slim central neck column up to rear VESA mount.
		neckW := w * 0.075
		neckD := d * 0.14
		p.chrome.AddBox(0, baseThick+standH*0.65, -d*0.14, neckW, standH*1.30, neckD)
		// Rear VESA mounting plate.
		p.chrome.AddBox(0, standH+panelH*0.32, -d*0.11, w*0.22, panelH*0.26, panelThick*0.8)

		// Sleek front soundbar resting in front of the aluminum base.
		sbW := w * 0.72
		sbH := math.Max(0.045, standH*0.44)
		sbD := d * 0.34
		sbZ := d*0.26 + rng.RangeFloat(-0.004, 0.004)
		p.bezel.AddBox(0, sbH*0.5, sbZ, sbW, sbH, sbD)
		// Acoustic fabric wrap on front face of soundbar.
		p.grille.AddBox(0, sbH*0.5, sbZ+sbD*0.5+0.002, sbW*0.96, sbH*0.86, 0.005)
		// Brushed aluminum end caps.
		for _, side := range []float64{-1, 1} {
			p.chrome.AddBox(side*(sbW*0.5+0.005), sbH*0.5, sbZ, 0.010, sbH*0.96, sbD*0.96)
		}
		// Tiny glowing soundbar status LED.
		p.screen.AddBox(0, sbH*0.5, sbZ+sbD*0.5+0.005, sbW*0.03, sbH*0.12, 0.004)
	} else {
		// Wall-mount mode: panel starts near ground with rear VESA rails and compact under-bar.
		standH = h * 0.08
		panelH = h * 0.92
		for _, sx := range []float64{-1, 1} {
			p.chrome.AddBox(sx*w*0.18, standH+panelH*0.50, -d*0.16, w*0.03, panelH*0.42, panelThick*1.1)
		}
		// Compact floating soundbar beneath panel.
		sbW := w * 0.62
		sbH := standH * 0.72
		sbD := d * 0.24
		p.bezel.AddBox(0, sbH*0.5, 0, sbW, sbH, sbD)
		p.grille.AddBox(0, sbH*0.5, sbD*0.5+0.002, sbW*0.95, sbH*0.82, 0.005)
	}

	panelY := standH + panelH*0.5
	panelZ := -d * 0.04

	// Razor-thin anodized aluminum rear panel.
	p.cabinet.AddBox(0, panelY, panelZ, w, panelH, panelThick)
	// Slim lower-rear electronics & ports housing bump.
	p.bezel.AddBox(0, standH+panelH*0.24, panelZ-panelThick*0.95, w*0.72, panelH*0.38, panelThick*1.6)

	// Ultra-thin perimeter bezel framing the OLED glass.
	bezelBorder := math.Min(w, panelH) * 0.014
	mtlvAddFrame(p.bezel, 0, panelY, panelZ+panelThick*0.55, w, panelH, bezelBorder, panelThick*0.35)
	// Subtle brushed chrome chin accent bar.
	p.chrome.AddBox(0, standH+bezelBorder*0.5, panelZ+panelThick*0.65, w*0.18, bezelBorder*0.7, panelThick*0.25)

	// Flat glossy widescreen OLED display glass (minimal curvature = 0.003*d).
	scrW := w - bezelBorder*2
	scrH := panelH - bezelBorder*2
	p.screen.AddCurvedScreen(0, panelY, panelZ+panelThick*0.55, scrW, scrH, d*0.008, max(8, segs/2), max(8, segs/2), 0, 0, 0)

	// Optional slim indoor HDTV antenna fin tucked behind upper-right corner.
	if cfg.antenna {
		ax := w * 0.36
		ay := standH + panelH + h*0.05
		az := panelZ - panelThick*0.8
		p.bezel.AddBox(ax, ay, az, w*0.12, h*0.10, panelThick*0.5)
		p.chrome.AddCylinder(ax, standH+panelH*0.85, az, ax, ay, az, panelThick*0.22, panelThick*0.18, max(8, segs/2), true, true)
	}
}

// mtlvBuildSpaceAge constructs an iconic 1958 Philco Predicta-style swivel-mounted
// floating oval CRT screen atop a mid-century wooden cabinet.
func mtlvBuildSpaceAge(cfg mtlvNormalizedOpts, rng *mtlvRNG, p *mtlvParts) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments

	legH := 0.0
	if cfg.legs {
		legH = h * 0.24
		mtlvAddSplayedLegs(p, w*0.92, d*0.88, legH, w*0.025, w*0.014, segs, true)
	}

	// Lower mid-century wooden console cabinet.
	cabH := h * 0.30
	cabW := w * 0.94
	cabD := d * 0.86
	cabY := legH + cabH*0.5
	p.cabinet.AddBox(0, cabY, 0, cabW, cabH, cabD)
	// Brass trim strips along top and bottom of wooden cabinet.
	p.chrome.AddBox(0, legH+cabH, cabD*0.5+0.003, cabW*0.96, cabH*0.05, 0.008)
	p.chrome.AddBox(0, legH+cabH*0.04, cabD*0.5+0.003, cabW*0.96, cabH*0.05, 0.008)

	// Front slatted acoustic cloth speaker grille across cabinet face.
	mtlvAddSlattedGrille(p, 0, cabY, cabD*0.5+0.006, cabW*0.64, cabH*0.72, 0.014, 7, 0, 0, 0)

	// Two side-mounted rotary tuning dials on the front flanking the grille.
	for _, side := range []float64{-1, 1} {
		dx := side * cabW * 0.40
		mtlvAddRotaryDial(p, dx, cabY, cabD*0.5+0.008, cabH*0.19, d*0.045, rng.RangeFloat(-math.Pi, math.Pi), segs)
	}

	// Chrome/brass swivel pedestal neck rising from top center of cabinet.
	neckBaseY := legH + cabH
	neckH := h * 0.085
	neckTopY := neckBaseY + neckH
	p.chrome.AddCylinder(0, neckBaseY, 0, 0, neckBaseY+neckH*0.25, 0, w*0.13, w*0.09, segs, true, true)
	p.chrome.AddCylinder(0, neckBaseY+neckH*0.20, 0, 0, neckTopY+h*0.02, 0, w*0.055, w*0.045, segs, true, true)

	// Floating swivel-mounted Predicta oval CRT head (subtle yaw from seed).
	swivelYaw := rng.RangeFloat(-0.18, 0.18)
	headH := h * 0.36
	headW := w * 0.96
	headD := d * 0.62
	headY := neckTopY + headH*0.50

	// Sculpted cream oval/ellipsoidal CRT housing shell.
	p.bezel.addRotatedEllipsoid(0, headY, -headD*0.04, headW*0.50, headH*0.50, headD*0.44, segs, max(8, segs/2), 0, swivelYaw, 0)
	// Tapered rear cathode-ray tube cone behind the oval shell.
	rxOff := -math.Sin(swivelYaw) * headD * 0.36
	rzOff := -math.Cos(swivelYaw) * headD * 0.36
	rxEnd := -math.Sin(swivelYaw) * headD * 0.68
	rzEnd := -math.Cos(swivelYaw) * headD * 0.68
	p.cabinet.AddCylinder(rxOff, headY, rzOff, rxEnd, headY, rzEnd, headH*0.24, headH*0.12, segs, true, true)

	// Brass perimeter collar ring around front of the floating CRT head.
	frontOffX := math.Sin(swivelYaw) * headD * 0.30
	frontOffZ := math.Cos(swivelYaw) * headD * 0.30
	mtlvAddRotatedFrame(p.chrome, frontOffX, headY, frontOffZ, headW*0.86, headH*0.80, w*0.026, d*0.04, 0, swivelYaw, 0)

	// Prominent convex curved CRT glass screen floating in front.
	scrOffX := math.Sin(swivelYaw) * headD * 0.34
	scrOffZ := math.Cos(swivelYaw) * headD * 0.34
	p.screen.AddCurvedScreen(scrOffX, headY, scrOffZ, headW*0.80, headH*0.74, headD*0.18, segs, segs, 0, swivelYaw, 0)

	// Classic atomic-age V-shaped rabbit-ear antenna mounted on rear of wooden cabinet.
	if cfg.antenna {
		mtlvAddRabbitEars(p, rng, 0, neckBaseY, -cabD*0.34, w*0.46, h*0.44, segs, false)
	}
}

// mtlvBuildStack constructs a cyberpunk/dystopian stack of 3 mismatched battered CRT
// surveillance monitors tied together with metal straps, trailing cables, and glowing static screens.
func mtlvBuildStack(cfg mtlvNormalizedOpts, rng *mtlvRNG, p *mtlvParts) {
	w, h, d := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments

	baseY := 0.0
	if cfg.legs {
		// Industrial welded steel pallet/rack frame at ground level.
		baseY = h * 0.07
		railH := baseY * 0.45
		p.chrome.AddBox(0, baseY-railH*0.5, d*0.36, w*0.96, railH, d*0.08)
		p.chrome.AddBox(0, baseY-railH*0.5, -d*0.36, w*0.96, railH, d*0.08)
		for _, sx := range []float64{-1, 1} {
			p.chrome.AddBox(sx*w*0.44, baseY-railH*0.5, 0, w*0.08, railH, d*0.78)
			for _, sz := range []float64{-1, 1} {
				p.bezel.AddBox(sx*w*0.44, baseY*0.28, sz*d*0.36, w*0.09, baseY*0.56, d*0.09)
			}
		}
	}

	stackH := h - baseY

	// Monitor 1 (bottom-left): wide heavy broadcast CRT monitor.
	m1W, m1H, m1D := w*0.54, stackH*0.48, d*0.86
	m1X := -w*0.21 + rng.RangeFloat(-0.015, 0.015)
	m1Y := baseY + m1H*0.5
	m1Z := rng.RangeFloat(-0.02, 0.02)
	m1Yaw := rng.RangeFloat(-0.12, 0.06)
	mtlvAddMonitorUnit(p, m1X, m1Y, m1Z, m1W, m1H, m1D, 0, m1Yaw, 0, segs, rng)

	// Monitor 2 (bottom-right): narrower tall-aspect CCTV security monitor.
	m2W, m2H, m2D := w*0.40, stackH*0.42, d*0.78
	m2X := w*0.27 + rng.RangeFloat(-0.015, 0.015)
	m2Y := baseY + m2H*0.5
	m2Z := rng.RangeFloat(-0.03, 0.03)
	m2Yaw := rng.RangeFloat(-0.06, 0.14)
	mtlvAddMonitorUnit(p, m2X, m2Y, m2Z, m2W, m2H, m2D, 0, m2Yaw, 0, segs, rng)

	// Monitor 3 (top-center): battered angled CRT balanced across the lower two monitors.
	m3W, m3H, m3D := w*0.52, stackH*0.44, d*0.80
	m3X := rng.RangeFloat(-0.04, 0.04) * w
	m3Y := baseY + math.Max(m1H, m2H) + m3H*0.46
	m3Z := rng.RangeFloat(-0.02, 0.02)
	m3Yaw := rng.RangeFloat(-0.18, 0.18)
	m3Pitch := rng.RangeFloat(-0.04, 0.05)
	mtlvAddMonitorUnit(p, m3X, m3Y, m3Z, m3W, m3H, m3D, m3Pitch, m3Yaw, 0, segs, rng)

	// Steel tie-down strap brackets binding the top monitor to the lower pair.
	strapW := w * 0.032
	strapT := d * 0.016
	p.chrome.AddRotatedBox(m3X-m3W*0.46, baseY+m1H*0.92, m3Z, strapW, m3H*0.65, strapT, 0, m3Yaw, 0.18)
	p.chrome.AddRotatedBox(m3X+m3W*0.46, baseY+m2H*0.92, m3Z, strapW, m3H*0.65, strapT, 0, m3Yaw, -0.18)

	// Trailing rubber power & BNC coaxial cables draping down the sides and coiling on the floor.
	cableR := math.Max(0.008, w*0.012)
	cSegs := max(6, segs/2)
	cable1 := [][3]float64{
		{m3X - m3W*0.25, m3Y - m3H*0.10, m3Z - m3D*0.48},
		{m3X - m3W*0.48, m3Y - m3H*0.35, m3Z - m3D*0.56},
		{m1X - m1W*0.48, m1Y + m1H*0.10, m1Z - m1D*0.44},
		{m1X - m1W*0.54, baseY + cableR*2.5, m1Z - m1D*0.22},
		{m1X - m1W*0.40, baseY + cableR, m1Z + m1D*0.18},
		{m1X - m1W*0.16, baseY + cableR, m1Z + m1D*0.34},
	}
	p.bezel.AddTube(cable1, cableR, cSegs)

	cable2 := [][3]float64{
		{m3X + m3W*0.22, m3Y - m3H*0.12, m3Z - m3D*0.46},
		{m2X + m2W*0.32, m2Y + m2H*0.48, m2Z - m2D*0.50},
		{m2X + m2W*0.46, m2Y, m2Z - m2D*0.42},
		{m2X + m2W*0.44, baseY + cableR*1.5, m2Z - m2D*0.10},
		{m2X + m2W*0.24, baseY + cableR, m2Z + m2D*0.28},
	}
	p.bezel.AddTube(cable2, cableR*0.85, cSegs)

	// Optional bent asymmetric rabbit-ear antenna clamped to the top monitor.
	if cfg.antenna {
		mtlvAddRabbitEars(p, rng, m3X, m3Y+m3H*0.50, m3Z-m3D*0.10, w*0.36, h*0.22, segs, true)
	}
}

// =============================================================================
// Composite sub-assemblies
// =============================================================================

func mtlvAddSplayedLegs(p *mtlvParts, w, d, legH, topR, botR float64, segs int, brassTips bool) {
	inX := w * 0.40
	inZ := d * 0.38
	outX := w * 0.46
	outZ := d * 0.44
	lSegs := max(8, segs/2)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			x0, y0, z0 := sx*outX, 0.0, sz*outZ
			x1, y1, z1 := sx*inX, legH, sz*inZ
			if brassTips {
				tSplit := 0.20
				xm := x0 + (x1-x0)*tSplit
				ym := y0 + (y1-y0)*tSplit
				zm := z0 + (z1-z0)*tSplit
				rm := botR + (topR-botR)*tSplit
				p.chrome.AddCylinder(x0, y0, z0, xm, ym, zm, botR, rm*1.04, lSegs, true, true)
				p.cabinet.AddCylinder(xm, ym, zm, x1, y1, z1, rm, topR, lSegs, false, true)
			} else {
				p.cabinet.AddCylinder(x0, y0, z0, x1, y1, z1, botR, topR, lSegs, true, true)
			}
		}
	}
}

func mtlvAddRotaryDial(p *mtlvParts, cx, cy, z0, radius, depth, angle float64, segs int) {
	dSegs := max(10, segs)
	// Outer chrome bezel ring.
	p.chrome.AddCylinder(cx, cy, z0, cx, cy, z0+depth*0.42, radius, radius*0.92, dSegs, true, true)
	// Recessed dial face.
	p.bezel.AddCylinder(cx, cy, z0+depth*0.40, cx, cy, z0+depth*0.62, radius*0.76, radius*0.72, dSegs, false, true)
	// Chrome pointer grip bar rotated by angle.
	p.chrome.AddRotatedBox(cx, cy, z0+depth*0.78, radius*1.32, radius*0.24, depth*0.42, 0, 0, angle)
}

func mtlvAddSlattedGrille(p *mtlvParts, cx, cy, cz, w, h, d float64, slats int, rx, ry, rz float64) {
	// Acoustic fabric backing.
	p.grille.AddRotatedBox(cx, cy, cz, w, h, d*0.5, rx, ry, rz)
	// Horizontal wooden/bezel louver slats across front of cloth.
	if slats < 2 {
		slats = 2
	}
	slatH := (h / float64(slats)) * 0.34
	for i := 0; i < slats; i++ {
		t := (float64(i)+0.5)/float64(slats) - 0.5
		lx, ly, lz := mtlvRotateXYZ(0, t*h, d*0.35, rx, ry, rz)
		p.cabinet.AddRotatedBox(cx+lx, cy+ly, cz+lz, w*0.98, slatH, d*0.35, rx, ry, rz)
	}
}

func mtlvAddRabbitEars(p *mtlvParts, rng *mtlvRNG, cx, cy, cz, spanW, height float64, segs int, bent bool) {
	rSegs := max(8, segs/2)
	baseR := math.Max(0.025, spanW*0.14)
	baseH := math.Max(0.018, height*0.10)

	// Swivel antenna base puck.
	p.bezel.AddCylinder(cx, cy, cz, cx, cy+baseH, cz, baseR, baseR*0.82, rSegs, true, true)
	p.chrome.AddCylinder(cx, cy+baseH, cz, cx, cy+baseH*1.35, cz, baseR*0.55, baseR*0.45, rSegs, false, true)

	// Two V-shaped telescoping chrome dipoles.
	rodBaseY := cy + baseH*1.25
	rodR := math.Max(0.004, spanW*0.016)
	for _, side := range []float64{-1, 1} {
		spread := spanW * (0.48 + rng.RangeFloat(-0.06, 0.08))
		tipH := height * (0.95 + rng.RangeFloat(-0.08, 0.08))
		leanZ := rng.RangeFloat(-0.05, 0.04) * spanW
		if bent && side > 0 {
			// Battered asymmetric bend for dystopian stack.
			midX := cx + side*spread*0.45
			midY := rodBaseY + tipH*0.55
			midZ := cz + leanZ*0.5
			tipX := cx + side*spread*1.12
			tipY := rodBaseY + tipH*0.72
			tipZ := cz + leanZ + spanW*0.12
			p.chrome.AddCylinder(cx+side*baseR*0.25, rodBaseY, cz, midX, midY, midZ, rodR, rodR*0.75, rSegs, true, true)
			p.chrome.AddCylinder(midX, midY, midZ, tipX, tipY, tipZ, rodR*0.75, rodR*0.45, rSegs, false, true)
			p.chrome.AddSphere(tipX, tipY, tipZ, rodR*1.6, rodR*1.6, rodR*1.6, 8, 6)
			continue
		}

		// Two-stage telescoping rod + spherical tip ball.
		x0, y0, z0 := cx+side*baseR*0.25, rodBaseY, cz
		x1, y1, z1 := cx+side*spread*0.55, rodBaseY+tipH*0.55, cz+leanZ*0.55
		x2, y2, z2 := cx+side*spread, rodBaseY+tipH, cz+leanZ
		p.chrome.AddCylinder(x0, y0, z0, x1, y1, z1, rodR, rodR*0.80, rSegs, true, true)
		p.chrome.AddCylinder(x1, y1, z1, x2, y2, z2, rodR*0.62, rodR*0.42, rSegs, false, true)
		p.chrome.AddSphere(x2, y2, z2, rodR*1.5, rodR*1.5, rodR*1.5, 8, 6)
	}

	// Circular UHF dipole loop centered above the base.
	loopR := math.Min(spanW, height) * 0.22
	loopCY := rodBaseY + loopR*1.15
	loopPts := make([][3]float64, 0, rSegs+1)
	for i := 0; i <= rSegs; i++ {
		th := 2 * math.Pi * float64(i) / float64(rSegs)
		loopPts = append(loopPts, [3]float64{
			cx + math.Cos(th)*loopR,
			loopCY + math.Sin(th)*loopR,
			cz - baseR*0.25,
		})
	}
	p.chrome.AddTube(loopPts, rodR*0.65, max(6, rSegs/2))
}

func mtlvAddMonitorUnit(p *mtlvParts, cx, cy, cz, w, h, d, rx, ry, rz float64, segs int, rng *mtlvRNG) {
	// Main monitor housing + tapered rear CRT housing.
	p.cabinet.AddRotatedBox(cx, cy, cz, w, h, d*0.64, rx, ry, rz)
	bx, by, bz := mtlvRotateXYZ(0, 0, -d*0.40, rx, ry, rz)
	p.bezel.AddRotatedBox(cx+bx, cy+by, cz+bz, w*0.76, h*0.74, d*0.24, rx, ry, rz)

	// Front recessed bezel + convex static CRT screen.
	fx, fy, fz := mtlvRotateXYZ(0, h*0.06, d*0.33, rx, ry, rz)
	scrW := w * 0.78
	scrH := h * 0.68
	p.bezel.AddRotatedBox(cx+fx, cy+fy, cz+fz, scrW+w*0.09, scrH+h*0.09, d*0.04, rx, ry, rz)

	sx, sy, sz := mtlvRotateXYZ(0, h*0.06, d*0.35, rx, ry, rz)
	p.screen.AddCurvedScreen(cx+sx, cy+sy, cz+sz, scrW, scrH, d*0.075, max(8, segs/2), max(8, segs/2), rx, ry, rz)

	// Lower control strip: speaker grille + knobs.
	gx, gy, gz := mtlvRotateXYZ(-w*0.22, -h*0.38, d*0.33, rx, ry, rz)
	p.grille.AddRotatedBox(cx+gx, cy+gy, cz+gz, w*0.36, h*0.10, d*0.025, rx, ry, rz)

	for i := 0; i < 3; i++ {
		kx, ky, kz := mtlvRotateXYZ(w*0.14+float64(i)*w*0.11, -h*0.38, d*0.34, rx, ry, rz)
		p.chrome.AddRotatedBox(cx+kx, cy+ky, cz+kz, w*0.055, h*0.055, d*0.035, rx, ry, rz+rng.RangeFloat(-0.4, 0.4))
	}
}

func mtlvAddFrame(sub *mtlvSubmesh, cx, cy, cz, w, h, border, depth float64) {
	mtlvAddRotatedFrame(sub, cx, cy, cz, w, h, border, depth, 0, 0, 0)
}

func mtlvAddRotatedFrame(sub *mtlvSubmesh, cx, cy, cz, w, h, border, depth, rx, ry, rz float64) {
	// Top & bottom bars.
	for _, sy := range []float64{-1, 1} {
		ox, oy, oz := mtlvRotateXYZ(0, sy*(h*0.5-border*0.5), 0, rx, ry, rz)
		sub.AddRotatedBox(cx+ox, cy+oy, cz+oz, w, border, depth, rx, ry, rz)
	}
	// Left & right bars.
	innerH := math.Max(1e-4, h-border*2)
	for _, sx := range []float64{-1, 1} {
		ox, oy, oz := mtlvRotateXYZ(sx*(w*0.5-border*0.5), 0, 0, rx, ry, rz)
		sub.AddRotatedBox(cx+ox, cy+oy, cz+oz, border, innerH, depth, rx, ry, rz)
	}
}

// =============================================================================
// Submesh geometry primitives
// =============================================================================

type mtlvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtlvSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtlvNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtlvSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, c, b)
}

func (m *mtlvSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mtlvSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mtlvSubmesh) AddRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]face{
		// +Z front
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mtlvRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mtlvRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			idx[i] = m.AddVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.AddQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addCurvedScreen emits a convex pillow-curved glass screen patch facing +Z (before Euler rotation).
func (m *mtlvSubmesh) AddCurvedScreen(cx, cy, cz, w, h, bulge float64, segsU, segsV int, rx, ry, rz float64) {
	if segsU < 2 {
		segsU = 2
	}
	if segsV < 2 {
		segsV = 2
	}
	hw, hh := w*0.5, h*0.5
	cols := segsU + 1
	base := uint32(len(m.positions))

	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV)
		vn := v*2 - 1 // -1..1
		cyCos := math.Cos(vn * math.Pi * 0.5)
		cySin := math.Sin(vn * math.Pi * 0.5)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			un := u*2 - 1 // -1..1
			cxCos := math.Cos(un * math.Pi * 0.5)
			cxSin := math.Sin(un * math.Pi * 0.5)

			lx := un * hw
			ly := vn * hh
			lz := bulge * cxCos * cyCos

			// Analytical surface partial derivatives for smooth outward normal:
			// dP/dun = (hw, 0, -bulge*(pi/2)*sin(un*pi/2)*cos(vn*pi/2))
			// dP/dvn = (0, hh, -bulge*(pi/2)*cos(un*pi/2)*sin(vn*pi/2))
			dzdu := -bulge * (math.Pi * 0.5) * cxSin * cyCos
			dzdv := -bulge * (math.Pi * 0.5) * cxCos * cySin
			// Normal = dP/dun x dP/dvn = (-hh*dzdu, -hw*dzdv, hw*hh)
			lnx, lny, lnz := mtlvNormalize3(-hh*dzdu, -hw*dzdv, hw*hh)

			px, py, pz := mtlvRotateXYZ(lx, ly, lz, rx, ry, rz)
			nx, ny, nz := mtlvRotateXYZ(lnx, lny, lnz, rx, ry, rz)
			m.AddVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}

	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			a := base + uint32(j*cols+i)
			b := base + uint32(j*cols+i+1)
			c := base + uint32((j+1)*cols+i+1)
			d := base + uint32((j+1)*cols+i)
			m.AddQuad(a, b, c, d)
		}
	}
}

func (m *mtlvSubmesh) AddCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mtlvNormalize3(mtlvCross(refX, refY, refZ, ax, ay, az))
	vx, vy, vz := mtlvCross(ax, ay, az, ux, uy, uz)

	// Side surface.
	slope := (r0 - r1) / length
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		th := 2 * math.Pi * t
		ct, st := math.Cos(th), math.Sin(th)
		rx := ct*ux + st*vx
		ry := ct*uy + st*vy
		rz := ct*uz + st*vz
		nx, ny, nz := mtlvNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		m.AddVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, t, 0)
		m.AddVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := base + uint32(i*2+1)
		c := base + uint32((i+1)*2+1)
		d := base + uint32((i+1)*2)
		m.AddQuad(a, d, c, b)
	}

	if cap0 && r0 > 1e-9 {
		center := m.AddVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			th := 2 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(th), math.Sin(th)
			rx := ct*ux + st*vx
			ry := ct*uy + st*vy
			rz := ct*uz + st*vz
			m.AddVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	if cap1 && r1 > 1e-9 {
		center := m.AddVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			th := 2 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(th), math.Sin(th)
			rx := ct*ux + st*vx
			ry := ct*uy + st*vy
			rz := ct*uz + st*vz
			m.AddVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func (m *mtlvSubmesh) AddSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	m.addRotatedEllipsoid(cx, cy, cz, rx, ry, rz, segsU, segsV, 0, 0, 0)
}

func (m *mtlvSubmesh) addRotatedEllipsoid(cx, cy, cz, sx, sy, sz float64, segsU, segsV int, rotX, rotY, rotZ float64) {
	if segsU < 4 {
		segsU = 4
	}
	if segsV < 3 {
		segsV = 3
	}
	cols := segsU + 1
	base := uint32(len(m.positions))
	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			th := u * 2 * math.Pi
			st, ct := math.Sin(th), math.Cos(th)

			lx := sp * ct * sx
			ly := cp * sy
			lz := sp * st * sz

			lnx, lny, lnz := mtlvNormalize3(sp*ct/math.Max(sx, 1e-6), cp/math.Max(sy, 1e-6), sp*st/math.Max(sz, 1e-6))
			px, py, pz := mtlvRotateXYZ(lx, ly, lz, rotX, rotY, rotZ)
			nx, ny, nz := mtlvRotateXYZ(lnx, lny, lnz, rotX, rotY, rotZ)
			m.AddVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			a := base + uint32(j*cols+i)
			b := base + uint32(j*cols+i+1)
			c := base + uint32((j+1)*cols+i+1)
			d := base + uint32((j+1)*cols+i)
			m.AddQuad(a, b, c, d)
		}
	}
}

// addTube sweeps a circular cross-section along a 3D polyline using parallel-transport frames.
func (m *mtlvSubmesh) AddTube(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([][3]float64, len(pts))
	for i := range pts {
		var dx, dy, dz float64
		if i == 0 {
			dx, dy, dz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		} else if i == len(pts)-1 {
			dx, dy, dz = pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1], pts[i][2]-pts[i-1][2]
		} else {
			dx, dy, dz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz := mtlvNormalize3(dx, dy, dz)
		tangents[i] = [3]float64{tx, ty, tz}
	}

	// Initial normal frame.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(tangents[0][1]) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	nx, ny, nz := mtlvNormalize3(mtlvCross(refX, refY, refZ, tangents[0][0], tangents[0][1], tangents[0][2]))

	cols := segs + 1
	base := uint32(len(m.positions))
	for i, pt := range pts {
		tx, ty, tz := tangents[i][0], tangents[i][1], tangents[i][2]
		if i > 0 {
			// Project previous normal orthogonal to current tangent.
			dot := nx*tx + ny*ty + nz*tz
			nx, ny, nz = mtlvNormalize3(nx-dot*tx, ny-dot*ty, nz-dot*tz)
		}
		bx, by, bz := mtlvCross(tx, ty, tz, nx, ny, nz)
		v := float64(i) / float64(len(pts)-1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			th := u * 2 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			rx := ct*nx + st*bx
			ry := ct*ny + st*by
			rz := ct*nz + st*bz
			m.AddVertex(pt[0]+rx*radius, pt[1]+ry*radius, pt[2]+rz*radius, rx, ry, rz, u, v)
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i*cols+j)
			b := base + uint32(i*cols+j+1)
			c := base + uint32((i+1)*cols+j+1)
			d := base + uint32((i+1)*cols+j)
			m.AddQuad(a, b, c, d)
		}
	}
}

// =============================================================================
// Math, PRNG, color, and I/O helpers
// =============================================================================

func mtlvRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mtlvCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtlvNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mtlvRNG struct {
	state uint64
}

func mtlvNewRNG(seed int64) *mtlvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtlvRNG{state: s}
}

func (r *mtlvRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtlvRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mtlvRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mtlvCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtlvCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtlvCleanZero(v[0]), mtlvCleanZero(v[1]), mtlvCleanZero(v[2])}
}

func mtlvIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtlvParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtlvSRGBToLinear(float64(r) / 255.0),
		mtlvSRGBToLinear(float64(g) / 255.0),
		mtlvSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtlvSRGBToLinear(c float64) float64 {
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

func mtlvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtelevision-*.tmp")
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
