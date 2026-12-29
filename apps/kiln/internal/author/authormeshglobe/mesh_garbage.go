package authormeshglobe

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
	mgrbDefaultPreset        = "rearloader"
	mgrbDefaultLength        = 8.4
	mgrbDefaultWidth         = 2.5
	mgrbDefaultHeight        = 3.3
	mgrbDefaultTailgateAngle = 0.0
	mgrbDefaultArmAngle      = 15.0
	mgrbDefaultWheelRadius   = 0.52
	mgrbDefaultSegments      = 18
	mgrbDefaultSeed          = int64(1)

	mgrbMinSegments      = 8
	mgrbMaxSegments      = 64
	mgrbMinTailgateAngle = 0.0
	mgrbMaxTailgateAngle = 75.0
	mgrbMinArmAngle      = -30.0
	mgrbMaxArmAngle      = 120.0
	mgrbEps              = 1e-12
)

// MeshGarbageOptions configures BuildMeshGarbage and WriteMeshGarbageGLB.
type MeshGarbageOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	TailgateAngle float64
	ArmAngle      float64
	WheelRadius   float64
	Segments      int
	Seed          int64
	CabColor      string
	BodyColor     string
	SteelColor    string
	TireColor     string
	GlassColor    string
	LightColor    string
}

// DefaultMeshGarbageOptions returns the default options for municipal waste-vehicle generation.
func DefaultMeshGarbageOptions() MeshGarbageOptions {
	return MeshGarbageOptions{
		Preset:        mgrbDefaultPreset,
		Length:        mgrbDefaultLength,
		Width:         mgrbDefaultWidth,
		Height:        mgrbDefaultHeight,
		TailgateAngle: mgrbDefaultTailgateAngle,
		ArmAngle:      mgrbDefaultArmAngle,
		WheelRadius:   mgrbDefaultWheelRadius,
		Segments:      mgrbDefaultSegments,
		Seed:          mgrbDefaultSeed,
	}
}

// MeshGarbageReport summarizes a BuildMeshGarbage or WriteMeshGarbageGLB run.
type MeshGarbageReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Length        float64    `json:"length"`
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	TailgateAngle float64    `json:"tailgateAngle"`
	ArmAngle      float64    `json:"armAngle"`
	WheelRadius   float64    `json:"wheelRadius"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Submeshes     int        `json:"submeshes"`
	Materials     []string   `json:"materials"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mgrbPalette struct {
	cabHex    string
	bodyHex   string
	steelHex  string
	chromeHex string
	tireHex   string
	glassHex  string
	lightHex  string
}

func mgrbPaletteForPreset(preset string) mgrbPalette {
	switch preset {
	case "rearloader":
		return mgrbPalette{
			cabHex:    "#eef2ee",
			bodyHex:   "#2b7a3d",
			steelHex:  "#383f47",
			chromeHex: "#cfd6dd",
			tireHex:   "#1a1c1f",
			glassHex:  "#1a2b38",
			lightHex:  "#ff9a14",
		}
	case "frontloader":
		return mgrbPalette{
			cabHex:    "#f0ede4",
			bodyHex:   "#1f5e3b",
			steelHex:  "#343b42",
			chromeHex: "#cfd6dd",
			tireHex:   "#191b1e",
			glassHex:  "#182834",
			lightHex:  "#ffa016",
		}
	case "recycling":
		return mgrbPalette{
			cabHex:    "#f2f5f8",
			bodyHex:   "#1e6bb8",
			steelHex:  "#3a424c",
			chromeHex: "#d2d9e0",
			tireHex:   "#1a1c1f",
			glassHex:  "#182c3d",
			lightHex:  "#ff9c18",
		}
	case "sweeper":
		return mgrbPalette{
			cabHex:    "#f3f5f7",
			bodyHex:   "#2c8c78",
			steelHex:  "#39414a",
			chromeHex: "#d0d7de",
			tireHex:   "#191b1e",
			glassHex:  "#192b3a",
			lightHex:  "#ffa214",
		}
	case "rolloff":
		return mgrbPalette{
			cabHex:    "#d98218",
			bodyHex:   "#35536b",
			steelHex:  "#323840",
			chromeHex: "#cfd6dd",
			tireHex:   "#191b1e",
			glassHex:  "#172632",
			lightHex:  "#ff9612",
		}
	default:
		return mgrbPaletteForPreset("rearloader")
	}
}

type mgrbNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	tailgateAngle float64
	tailgateRad   float64
	armAngle      float64
	armRad        float64
	wheelRadius   float64
	segments      int
	seed          int64
	cabColor      [3]float64
	bodyColor     [3]float64
	steelColor    [3]float64
	chromeColor   [3]float64
	tireColor     [3]float64
	glassColor    [3]float64
	lightColor    [3]float64
}

func mgrbNormalizeOptions(opts MeshGarbageOptions) (mgrbNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgrbDefaultPreset
	}
	switch preset {
	case "rearloader", "frontloader", "recycling", "sweeper", "rolloff":
	default:
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: unsupported preset %q (want rearloader, frontloader, recycling, sweeper, or rolloff)", opts.Preset)
	}

	if !mgrbIsFinite(opts.Length) || opts.Length <= 0 {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: length must be finite and > 0, got %v", opts.Length)
	}
	if !mgrbIsFinite(opts.Width) || opts.Width <= 0 {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgrbIsFinite(opts.Height) || opts.Height <= 0 {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: height must be finite and > 0, got %v", opts.Height)
	}
	if !mgrbIsFinite(opts.TailgateAngle) || opts.TailgateAngle < mgrbMinTailgateAngle || opts.TailgateAngle > mgrbMaxTailgateAngle {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: tailgate-angle must be in [%g, %g], got %v", mgrbMinTailgateAngle, mgrbMaxTailgateAngle, opts.TailgateAngle)
	}
	if !mgrbIsFinite(opts.ArmAngle) || opts.ArmAngle < mgrbMinArmAngle || opts.ArmAngle > mgrbMaxArmAngle {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: arm-angle must be in [%g, %g], got %v", mgrbMinArmAngle, mgrbMaxArmAngle, opts.ArmAngle)
	}
	if !mgrbIsFinite(opts.WheelRadius) || opts.WheelRadius <= 0 {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if opts.WheelRadius*2.4 >= opts.Height || opts.WheelRadius*4.0 >= opts.Length {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: wheel-radius %v is too large for length=%v height=%v", opts.WheelRadius, opts.Length, opts.Height)
	}
	if opts.Segments < mgrbMinSegments || opts.Segments > mgrbMaxSegments {
		return mgrbNormalizedOpts{}, fmt.Errorf("gen mesh garbage: segments must be in [%d, %d], got %d", mgrbMinSegments, mgrbMaxSegments, opts.Segments)
	}

	pal := mgrbPaletteForPreset(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mgrbParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	cabCol, err := parseOrDefault(opts.CabColor, pal.cabHex, "cab-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	bodyCol, err := parseOrDefault(opts.BodyColor, pal.bodyHex, "body-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	steelCol, err := parseOrDefault(opts.SteelColor, pal.steelHex, "steel-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	chromeCol, err := parseOrDefault("", pal.chromeHex, "chrome-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	tireCol, err := parseOrDefault(opts.TireColor, pal.tireHex, "tire-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	glassCol, err := parseOrDefault(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}
	lightCol, err := parseOrDefault(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mgrbNormalizedOpts{}, err
	}

	return mgrbNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		tailgateAngle: opts.TailgateAngle,
		tailgateRad:   opts.TailgateAngle * math.Pi / 180.0,
		armAngle:      opts.ArmAngle,
		armRad:        opts.ArmAngle * math.Pi / 180.0,
		wheelRadius:   opts.WheelRadius,
		segments:      opts.Segments,
		seed:          opts.Seed,
		cabColor:      cabCol,
		bodyColor:     bodyCol,
		steelColor:    steelCol,
		chromeColor:   chromeCol,
		tireColor:     tireCol,
		glassColor:    glassCol,
		lightColor:    lightCol,
	}, nil
}

type mgrbMats struct {
	cab    *mgrbBuilder
	body   *mgrbBuilder
	steel  *mgrbBuilder
	chrome *mgrbBuilder
	tire   *mgrbBuilder
	glass  *mgrbBuilder
	light  *mgrbBuilder
}

// BuildMeshGarbage generates a deterministic multi-material municipal waste-vehicle scene graph and report.
func BuildMeshGarbage(opts MeshGarbageOptions) (*scenemodel.Built, MeshGarbageReport, error) {
	cfg, err := mgrbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGarbageReport{}, err
	}

	m := &mgrbMats{
		cab:    &mgrbBuilder{},
		body:   &mgrbBuilder{},
		steel:  &mgrbBuilder{},
		chrome: &mgrbBuilder{},
		tire:   &mgrbBuilder{},
		glass:  &mgrbBuilder{},
		light:  &mgrbBuilder{},
	}
	rng := mgrbNewRNG(cfg.seed)

	switch cfg.preset {
	case "rearloader":
		mgrbBuildRearLoader(cfg, rng, m)
	case "frontloader":
		mgrbBuildFrontLoader(cfg, rng, m)
	case "recycling":
		mgrbBuildRecycling(cfg, rng, m)
	case "sweeper":
		mgrbBuildSweeper(cfg, rng, m)
	case "rolloff":
		mgrbBuildRollOff(cfg, rng, m)
	}

	allBuilders := []*mgrbBuilder{m.cab, m.body, m.steel, m.chrome, m.tire, m.glass, m.light}
	minY := math.Inf(1)
	for _, b := range allBuilders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range allBuilders {
			for i := range b.pos {
				b.pos[i].Y += shift
			}
		}
	}

	type mgrbSlot struct {
		name    string
		builder *mgrbBuilder
		mat     scenemodel.Material
	}

	slots := []mgrbSlot{
		{
			name:    "garbage_cab",
			builder: m.cab,
			mat: scenemodel.Material{
				Name: "garbage_cab",
				BaseColor: math3d.Vec4{
					X: float32(cfg.cabColor[0]),
					Y: float32(cfg.cabColor[1]),
					Z: float32(cfg.cabColor[2]),
					W: 1.0,
				},
				Roughness: 0.34,
				Metallic:  0.16,
			},
		},
		{
			name:    "garbage_body",
			builder: m.body,
			mat: scenemodel.Material{
				Name: "garbage_body",
				BaseColor: math3d.Vec4{
					X: float32(cfg.bodyColor[0]),
					Y: float32(cfg.bodyColor[1]),
					Z: float32(cfg.bodyColor[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.22,
			},
		},
		{
			name:    "garbage_steel",
			builder: m.steel,
			mat: scenemodel.Material{
				Name: "garbage_steel",
				BaseColor: math3d.Vec4{
					X: float32(cfg.steelColor[0]),
					Y: float32(cfg.steelColor[1]),
					Z: float32(cfg.steelColor[2]),
					W: 1.0,
				},
				Roughness: 0.38,
				Metallic:  0.78,
			},
		},
		{
			name:    "garbage_chrome",
			builder: m.chrome,
			mat: scenemodel.Material{
				Name: "garbage_chrome",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chromeColor[0]),
					Y: float32(cfg.chromeColor[1]),
					Z: float32(cfg.chromeColor[2]),
					W: 1.0,
				},
				Roughness: 0.18,
				Metallic:  0.92,
			},
		},
		{
			name:    "garbage_tire",
			builder: m.tire,
			mat: scenemodel.Material{
				Name: "garbage_tire",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tireColor[0]),
					Y: float32(cfg.tireColor[1]),
					Z: float32(cfg.tireColor[2]),
					W: 1.0,
				},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			name:    "garbage_glass",
			builder: m.glass,
			mat: scenemodel.Material{
				Name: "garbage_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.08,
				Metallic:  0.18,
			},
		},
		{
			name:    "garbage_light",
			builder: m.light,
			mat: scenemodel.Material{
				Name: "garbage_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.14,
				Metallic:  0.08,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * 2.4,
					Y: float32(cfg.lightColor[1]) * 2.4,
					Z: float32(cfg.lightColor[2]) * 2.4,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		for _, p := range sl.builder.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.builder.pos,
				Normals:   sl.builder.norm,
				UVs:       sl.builder.uv,
				Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.norm, sl.builder.idx),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("garbage_truck")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"garbage_truck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "garbage_truck",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshGarbageReport{
		Preset:        cfg.preset,
		Length:        cfg.length,
		Width:         cfg.width,
		Height:        cfg.height,
		TailgateAngle: cfg.tailgateAngle,
		ArmAngle:      cfg.armAngle,
		WheelRadius:   cfg.wheelRadius,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Submeshes:     len(parts),
		Materials:     matNames,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		BoundsMin:     mgrbCleanVec3(bMin),
		BoundsMax:     mgrbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGarbageGLB generates a procedural waste-vehicle GLB and writes it atomically to outPath.
func WriteMeshGarbageGLB(outPath string, opts MeshGarbageOptions) (MeshGarbageReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGarbageReport{}, errors.New("gen mesh garbage: output path is required")
	}

	built, rep, err := BuildMeshGarbage(opts)
	if err != nil {
		return MeshGarbageReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(filepath.Dir(outPath), ".meshgarbage-*.glb.tmp")
	if err != nil {
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: temp file: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: write glb: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: close temp glb: %w", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return MeshGarbageReport{}, fmt.Errorf("gen mesh garbage: rename glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Chassis & Cab Shared Foundation ---

type mgrbTruckLayout struct {
	chassisY  float64
	chassisH  float64
	cabFrontZ float64
	cabBackZ  float64
	cabTopY   float64
	bodyStart float64
	bodyEnd   float64
	bodyBotY  float64
	bodyTopY  float64
	bodyW     float64
	cabW      float64
}

func mgrbBuildChassisAndCab(
	cfg mgrbNormalizedOpts,
	rng *mgrbRNG,
	m *mgrbMats,
	tandemRear bool,
	cabLenFrac float64,
	cabHeightFrac float64,
	bodyStartGap float64,
	exhaustOnLeft bool,
) mgrbTruckLayout {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	R := cfg.wheelRadius
	segs := cfg.segments

	chassisY := R * 1.18
	chassisH := math.Max(0.18, H*0.065)
	railW := math.Max(0.10, W*0.055)
	railX := W * 0.24
	chassisFrontZ := L * 0.485
	chassisBackZ := -L * 0.465
	chassisLen := chassisFrontZ - chassisBackZ
	chassisMidZ := 0.5 * (chassisFrontZ + chassisBackZ)

	// Main longitudinal ladder-frame rails.
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.steel, sign*railX, chassisY, chassisMidZ, railW, chassisH, chassisLen)
	}
	// Crossmembers along frame.
	crossCount := 6
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		z := chassisBackZ + t*chassisLen
		mgrbAddBox(m.steel, 0, chassisY, z, railX*2.0, chassisH*0.72, railW*0.9)
	}

	// Cab-over-engine (COE) dimensions.
	cabW := W * 0.92
	cabLen := L * cabLenFrac
	cabFrontZ := L * 0.47
	cabBackZ := cabFrontZ - cabLen
	cabMidZ := 0.5 * (cabFrontZ + cabBackZ)
	cabBotY := chassisY + chassisH*0.45
	cabTopY := math.Min(H*cabHeightFrac, H-0.22)
	cabH := cabTopY - cabBotY
	if cabH < 1.0 {
		cabH = 1.0
		cabTopY = cabBotY + cabH
	}

	// Lower cab tub and tapered upper cab greenhouse.
	lowerH := cabH * 0.44
	upperH := cabH - lowerH
	lowerTopY := cabBotY + lowerH
	mgrbAddBox(m.cab, 0, cabBotY+lowerH*0.5, cabMidZ, cabW, lowerH, cabLen)

	// Upper cab with gently raked front windshield plane.
	rake := cabLen * 0.14
	mgrbAddHexahedron(m.cab, [8]mgrbV3{
		{-cabW * 0.5, lowerTopY, cabBackZ},
		{cabW * 0.5, lowerTopY, cabBackZ},
		{cabW * 0.5, lowerTopY, cabFrontZ},
		{-cabW * 0.5, lowerTopY, cabFrontZ},
		{-cabW * 0.48, cabTopY, cabBackZ},
		{cabW * 0.48, cabTopY, cabBackZ},
		{cabW * 0.48, cabTopY, cabFrontZ - rake},
		{-cabW * 0.48, cabTopY, cabFrontZ - rake},
	})

	// Windshield glass panel seated slightly proud of the raked front plane.
	wsBotY := lowerTopY + upperH*0.08
	wsTopY := cabTopY - upperH*0.10
	wsFrac0 := (wsBotY - lowerTopY) / upperH
	wsFrac1 := (wsTopY - lowerTopY) / upperH
	wsZ0 := cabFrontZ - rake*wsFrac0 + 0.015
	wsZ1 := cabFrontZ - rake*wsFrac1 + 0.015
	wsW := cabW * 0.84
	mgrbAddHexahedron(m.glass, [8]mgrbV3{
		{-wsW * 0.5, wsBotY, wsZ0 - 0.03},
		{wsW * 0.5, wsBotY, wsZ0 - 0.03},
		{wsW * 0.5, wsBotY, wsZ0},
		{-wsW * 0.5, wsBotY, wsZ0},
		{-wsW * 0.49, wsTopY, wsZ1 - 0.03},
		{wsW * 0.49, wsTopY, wsZ1 - 0.03},
		{wsW * 0.49, wsTopY, wsZ1},
		{-wsW * 0.49, wsTopY, wsZ1},
	})
	// Center windshield divider mullion & wipers.
	mgrbAddBox(m.steel, 0, 0.5*(wsBotY+wsTopY), 0.5*(wsZ0+wsZ1)+0.008, 0.035, upperH*0.80, 0.03)
	for _, sx := range []float64{-0.22, 0.22} {
		mgrbAddCylinder(m.steel,
			mgrbV3{sx * cabW, wsBotY + 0.03, wsZ0 + 0.02},
			mgrbV3{(sx + 0.16) * cabW, wsBotY + 0.30, wsZ0 - 0.04},
			0.012, 0.010, 6, true, true)
	}

	// Side cab windows (left & right).
	winLen := cabLen * 0.56
	winMidZ := cabBackZ + cabLen*0.54
	for _, sign := range []float64{-1, 1} {
		wx := sign * (cabW*0.49 + 0.01)
		mgrbAddBox(m.glass, wx, 0.5*(wsBotY+wsTopY), winMidZ, 0.03, upperH*0.72, winLen)
		// Door handle.
		mgrbAddBox(m.chrome, sign*(cabW*0.505), lowerTopY-lowerH*0.18, cabBackZ+cabLen*0.30, 0.035, 0.045, 0.16)
		// Entry step below door.
		mgrbAddBox(m.steel, sign*(cabW*0.47), cabBotY-0.12, cabMidZ+cabLen*0.05, 0.16, 0.05, cabLen*0.36)
		// Side-view mirror assembly.
		mirX := sign * (cabW*0.5 + 0.18)
		mirY := lowerTopY + upperH*0.32
		mirZ := cabFrontZ - cabLen*0.20
		mgrbAddBox(m.steel, mirX, mirY, mirZ, 0.05, 0.34, 0.14)
		mgrbAddBox(m.chrome, mirX-sign*0.026, mirY, mirZ-0.01, 0.015, 0.30, 0.11)
		mgrbAddCylinder(m.chrome, mgrbV3{sign * cabW * 0.49, mirY + 0.16, mirZ}, mgrbV3{mirX, mirY + 0.16, mirZ}, 0.016, 0.016, 8, true, true)
		mgrbAddCylinder(m.chrome, mgrbV3{sign * cabW * 0.49, mirY - 0.16, mirZ}, mgrbV3{mirX, mirY - 0.16, mirZ}, 0.016, 0.016, 8, true, true)
	}

	// Cab roof sun visor and twin amber warning beacons.
	visorZ := cabFrontZ - rake + 0.08
	mgrbAddBox(m.cab, 0, cabTopY-0.05, visorZ, cabW*0.92, 0.10, 0.24)
	beaconOffsetX := cabW * (0.30 + rng.RangeFloat(-0.03, 0.03))
	for _, sign := range []float64{-1, 1} {
		mgrbAddBeacon(m.steel, m.light, sign*beaconOffsetX, cabTopY, cabMidZ+cabLen*0.08, 0.085, 0.18, segs)
	}
	// Cab roof marker lights.
	for i := -1; i <= 1; i++ {
		mgrbAddBox(m.light, float64(i)*cabW*0.18, cabTopY+0.025, cabFrontZ-rake-0.04, 0.09, 0.045, 0.06)
	}

	// Heavy front chrome bumper & radiator grille.
	bumpY := chassisY + 0.02
	bumpH := math.Max(0.24, lowerH*0.36)
	bumpZ := cabFrontZ + 0.12
	mgrbAddBox(m.chrome, 0, bumpY, bumpZ, W*0.96, bumpH, 0.20)
	// Tow hooks on bumper.
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.steel, sign*W*0.24, bumpY, bumpZ+0.12, 0.07, 0.08, 0.10)
	}
	// Front radiator grille slats.
	grilleH := lowerH * 0.56
	grilleY := cabBotY + lowerH*0.52
	mgrbAddBox(m.steel, 0, grilleY, cabFrontZ+0.015, cabW*0.54, grilleH, 0.04)
	slatCount := 5
	for i := 0; i < slatCount; i++ {
		sy := grilleY - grilleH*0.38 + float64(i)*(grilleH*0.76/float64(slatCount-1))
		mgrbAddBox(m.chrome, 0, sy, cabFrontZ+0.04, cabW*0.50, 0.025, 0.025)
	}
	// Headlights & amber turn signals on front fascia.
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.light, sign*cabW*0.37, grilleY-grilleH*0.16, cabFrontZ+0.025, 0.24, 0.14, 0.04)
		mgrbAddBox(m.steel, sign*cabW*0.37, grilleY-grilleH*0.16, cabFrontZ+0.01, 0.28, 0.18, 0.03)
	}

	// Vertical chrome exhaust stack behind cab.
	exSign := 1.0
	if exhaustOnLeft {
		exSign = -1.0
	}
	exX := exSign * (cabW*0.46 + 0.07)
	exZ := cabBackZ - 0.10
	exTopY := math.Min(H-0.06, cabTopY+0.34+rng.RangeFloat(0, 0.08))
	mgrbAddCylinder(m.chrome, mgrbV3{exX, chassisY + 0.10, exZ}, mgrbV3{exX, exTopY, exZ}, 0.055, 0.055, segs, true, true)
	// Perforated heat shield sleeve around mid-stack.
	mgrbAddCylinder(m.steel, mgrbV3{exX, cabBotY + 0.15, exZ}, mgrbV3{exX, cabTopY - 0.15, exZ}, 0.082, 0.082, segs, true, true)
	// Curved exhaust tip.
	mgrbAddCylinder(m.chrome, mgrbV3{exX, exTopY, exZ}, mgrbV3{exX + exSign*0.11, exTopY + 0.10, exZ - 0.08}, 0.052, 0.048, segs, false, true)

	// Side-mounted hydraulic fluid & fuel tanks under body gap.
	tankZ := cabBackZ - bodyStartGap*0.5 - 0.35
	mgrbAddCylinder(m.steel,
		mgrbV3{-W * 0.40, chassisY - 0.05, tankZ - 0.42},
		mgrbV3{-W * 0.40, chassisY - 0.05, tankZ + 0.42},
		0.22, 0.22, segs, true, true)
	mgrbAddBox(m.steel, W*0.38, chassisY-0.04, tankZ, 0.38, 0.36, 0.72)

	// Axles and heavy truck wheels.
	frontAxleZ := cabMidZ + cabLen*0.08
	tireW := math.Max(0.24, W*0.125)
	frontWheelX := W*0.5 - tireW*0.52
	mgrbAddCylinder(m.steel, mgrbV3{-frontWheelX, R, frontAxleZ}, mgrbV3{frontWheelX, R, frontAxleZ}, 0.075, 0.075, 10, true, true)
	for _, sign := range []float64{-1, 1} {
		mgrbAddWheel(m.tire, m.chrome, m.steel, sign*frontWheelX, R, frontAxleZ, R, tireW, segs, false)
		// Front mudflap behind front tire.
		mgrbAddBox(m.tire, sign*frontWheelX, R*0.55, frontAxleZ-R*1.12, tireW*1.05, R*0.62, 0.03)
	}

	if tandemRear {
		rearAxle1Z := -L * 0.14
		rearAxle2Z := rearAxle1Z - R*2.32
		if rearAxle2Z < -L*0.42 {
			rearAxle2Z = -L * 0.38
			rearAxle1Z = rearAxle2Z + R*2.25
		}
		rearWheelX := W*0.5 - tireW*0.92
		for _, az := range []float64{rearAxle1Z, rearAxle2Z} {
			mgrbAddCylinder(m.steel, mgrbV3{-rearWheelX, R, az}, mgrbV3{rearWheelX, R, az}, 0.085, 0.085, 10, true, true)
			// Differential housing at center of rear axle.
			mgrbAddCylinder(m.steel, mgrbV3{0, R, az - 0.14}, mgrbV3{0, R, az + 0.14}, 0.16, 0.16, 10, true, true)
			for _, sign := range []float64{-1, 1} {
				mgrbAddWheel(m.tire, m.chrome, m.steel, sign*rearWheelX, R, az, R, tireW*0.86, segs, true)
			}
		}
		// Rear tandem fender skirts & mudflaps.
		for _, sign := range []float64{-1, 1} {
			mgrbAddBox(m.tire, sign*rearWheelX, R*0.52, rearAxle2Z-R*1.15, tireW*1.75, R*0.68, 0.035)
		}
	} else {
		rearAxleZ := -L * 0.24
		rearWheelX := W*0.5 - tireW*0.88
		mgrbAddCylinder(m.steel, mgrbV3{-rearWheelX, R, rearAxleZ}, mgrbV3{rearWheelX, R, rearAxleZ}, 0.08, 0.08, 10, true, true)
		mgrbAddCylinder(m.steel, mgrbV3{0, R, rearAxleZ - 0.13}, mgrbV3{0, R, rearAxleZ + 0.13}, 0.14, 0.14, 10, true, true)
		for _, sign := range []float64{-1, 1} {
			mgrbAddWheel(m.tire, m.chrome, m.steel, sign*rearWheelX, R, rearAxleZ, R, tireW*0.85, segs, true)
			mgrbAddBox(m.tire, sign*rearWheelX, R*0.52, rearAxleZ-R*1.12, tireW*1.65, R*0.65, 0.035)
		}
	}

	bodyStart := cabBackZ - bodyStartGap
	bodyEnd := -L * 0.48
	bodyBotY := chassisY + chassisH*0.55
	bodyTopY := H - 0.06
	if bodyTopY < bodyBotY+1.0 {
		bodyTopY = bodyBotY + 1.0
	}

	return mgrbTruckLayout{
		chassisY:  chassisY,
		chassisH:  chassisH,
		cabFrontZ: cabFrontZ,
		cabBackZ:  cabBackZ,
		cabTopY:   cabTopY,
		bodyStart: bodyStart,
		bodyEnd:   bodyEnd,
		bodyBotY:  bodyBotY,
		bodyTopY:  bodyTopY,
		bodyW:     W * 0.96,
		cabW:      cabW,
	}
}

// --- Preset 1: Rear-Loader Municipal Garbage Compactor Truck ---

func mgrbBuildRearLoader(cfg mgrbNormalizedOpts, rng *mgrbRNG, m *mgrbMats) {
	lay := mgrbBuildChassisAndCab(cfg, rng, m, true, 0.23, 0.86, 0.18, true)

	// Main compactor body occupies front 76% of cargo span; rear 24% is the angled hopper tailgate.
	cargoSpan := lay.bodyStart - lay.bodyEnd
	tailgateLen := cargoSpan * 0.26
	mainFrontZ := lay.bodyStart
	mainBackZ := lay.bodyEnd + tailgateLen
	mainLen := mainFrontZ - mainBackZ
	mainMidZ := 0.5 * (mainFrontZ + mainBackZ)
	bodyH := lay.bodyTopY - lay.bodyBotY
	bodyW := lay.bodyW

	// Chamfered main compactor body shell (octagonal-top cross-section).
	chamfer := math.Min(0.24, bodyW*0.10)
	mgrbAddBox(m.body, 0, lay.bodyBotY+bodyH*0.44, mainMidZ, bodyW, bodyH*0.88, mainLen)
	mgrbAddHexahedron(m.body, [8]mgrbV3{
		{-bodyW * 0.5, lay.bodyTopY - chamfer, mainBackZ},
		{bodyW * 0.5, lay.bodyTopY - chamfer, mainBackZ},
		{bodyW * 0.5, lay.bodyTopY - chamfer, mainFrontZ},
		{-bodyW * 0.5, lay.bodyTopY - chamfer, mainFrontZ},
		{-bodyW*0.5 + chamfer, lay.bodyTopY, mainBackZ},
		{bodyW*0.5 - chamfer, lay.bodyTopY, mainBackZ},
		{bodyW*0.5 - chamfer, lay.bodyTopY, mainFrontZ},
		{-bodyW*0.5 + chamfer, lay.bodyTopY, mainFrontZ},
	})

	// External vertical structural reinforcement ribs along both sides of the compactor body.
	ribCount := 5 + rng.Intn(3)
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := mainBackZ + t*mainLen
		for _, sign := range []float64{-1, 1} {
			mgrbAddBox(m.body, sign*(bodyW*0.5+0.03), lay.bodyBotY+bodyH*0.44, rz, 0.06, bodyH*0.84, 0.11)
		}
		// Roof transverse stiffener rib.
		mgrbAddBox(m.body, 0, lay.bodyTopY+0.025, rz, bodyW-chamfer*2.1, 0.05, 0.10)
	}
	// Longitudinal lower & upper rub rails.
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.steel, sign*(bodyW*0.5+0.045), lay.bodyBotY+0.12, mainMidZ, 0.05, 0.12, mainLen)
		mgrbAddBox(m.steel, sign*(bodyW*0.5+0.04), lay.bodyTopY-chamfer-0.06, mainMidZ, 0.04, 0.08, mainLen)
	}

	// Angled rear hopper tailgate pivoted around top hinge (Y = lay.bodyTopY - 0.12, Z = mainBackZ).
	hinge := mgrbV3{0, lay.bodyTopY - 0.12, mainBackZ}
	tgAng := cfg.tailgateRad

	addTailgateBox := func(b *mgrbBuilder, lx, ly, lz, sx, sy, sz float64) {
		mgrbAddRotatedBoxX(b, hinge, tgAng, mgrbV3{lx, ly, lz}, sx, sy, sz)
	}

	tgH := bodyH * 0.94
	// Tailgate side cheeks (painted body) & sloped back wall.
	for _, sign := range []float64{-1, 1} {
		addTailgateBox(m.body, sign*(bodyW*0.46), -tgH*0.44, -tailgateLen*0.46, 0.14, tgH*0.88, tailgateLen*0.92)
	}
	// Upper sloped tailgate hood.
	mgrbAddRotatedHexX(m.body, hinge, tgAng, [8]mgrbV3{
		{-bodyW * 0.48, -tgH * 0.48, -tailgateLen * 0.96},
		{bodyW * 0.48, -tgH * 0.48, -tailgateLen * 0.96},
		{bodyW * 0.48, -tgH * 0.48, 0},
		{-bodyW * 0.48, -tgH * 0.48, 0},
		{-bodyW*0.48 + chamfer, 0.10, -tailgateLen * 0.58},
		{bodyW*0.48 - chamfer, 0.10, -tailgateLen * 0.58},
		{bodyW*0.48 - chamfer, 0.10, 0},
		{-bodyW*0.48 + chamfer, 0.10, 0},
	})
	// Lower steel hopper loading trough.
	addTailgateBox(m.steel, 0, -tgH*0.86, -tailgateLen*0.52, bodyW*0.88, 0.14, tailgateLen*0.98)
	addTailgateBox(m.steel, 0, -tgH*0.72, -tailgateLen*0.98, bodyW*0.90, tgH*0.30, 0.12)
	// Rear steel loading sill bar.
	addTailgateBox(m.steel, 0, -tgH*0.56, -tailgateLen*1.02, bodyW*0.94, 0.08, 0.10)

	// Hydraulic compactor packer blade inside the rear hopper (articulated by armAngle).
	bladePivotLocal := mgrbV3{0, -tgH * 0.34, -tailgateLen * 0.35}
	bladePivotWorld := mgrbRotAroundX(hinge, tgAng, bladePivotLocal)
	bladeTotalAng := tgAng + (cfg.armRad - 0.25)
	mgrbAddRotatedBoxX(m.steel, bladePivotWorld, bladeTotalAng, mgrbV3{0, -tgH * 0.22, -0.06}, bodyW*0.78, tgH*0.44, 0.10)
	// Compactor hydraulic push rods.
	for _, sign := range []float64{-1, 1} {
		pStart := mgrbRotAroundX(hinge, tgAng, mgrbV3{sign * bodyW * 0.32, -0.06, -tailgateLen * 0.12})
		pEnd := mgrbRotAroundX(bladePivotWorld, bladeTotalAng, mgrbV3{sign * bodyW * 0.32, -tgH * 0.20, -0.04})
		mgrbAddCylinder(m.chrome, pStart, pEnd, 0.036, 0.036, cfg.segments, true, true)
	}

	// External tailgate hydraulic lift cylinders on both sides.
	for _, sign := range []float64{-1, 1} {
		cBase := mgrbV3{sign * (bodyW*0.5 + 0.09), lay.bodyTopY - 0.26, mainBackZ + 0.55}
		cTip := mgrbRotAroundX(hinge, tgAng, mgrbV3{sign * (bodyW*0.5 + 0.09), -0.34, -tailgateLen * 0.42})
		cMid := mgrbLerp3(cBase, cTip, 0.58)
		mgrbAddCylinder(m.steel, cBase, cMid, 0.055, 0.055, cfg.segments, true, true)
		mgrbAddCylinder(m.chrome, cMid, cTip, 0.034, 0.034, cfg.segments, true, true)
	}

	// Rear riding steps and vertical chrome grab handles on both rear corners.
	for _, sign := range []float64{-1, 1} {
		addTailgateBox(m.steel, sign*(bodyW*0.52), -tgH*0.86, -tailgateLen*0.74, 0.26, 0.06, 0.52)
		// Vertical chrome grab handle rail.
		gBot := mgrbRotAroundX(hinge, tgAng, mgrbV3{sign * (bodyW * 0.52), -tgH * 0.68, -tailgateLen * 0.86})
		gTop := mgrbRotAroundX(hinge, tgAng, mgrbV3{sign * (bodyW * 0.52), -tgH * 0.22, -tailgateLen * 0.72})
		mgrbAddCylinder(m.chrome, gBot, gTop, 0.022, 0.022, 10, true, true)
		// Rear work beacons and brake/marker lights.
		addTailgateBox(m.light, sign*(bodyW*0.36), 0.04, -tailgateLen*0.64, 0.14, 0.12, 0.08)
		addTailgateBox(m.light, sign*(bodyW*0.38), -tgH*0.74, -tailgateLen*1.04, 0.22, 0.09, 0.04)
	}
}

// --- Preset 2: Front-Loader Commercial Dumpster Truck ---

func mgrbBuildFrontLoader(cfg mgrbNormalizedOpts, rng *mgrbRNG, m *mgrbMats) {
	lay := mgrbBuildChassisAndCab(cfg, rng, m, true, 0.24, 0.80, 0.20, true)

	cargoSpan := lay.bodyStart - lay.bodyEnd
	bodyLen := cargoSpan * 0.86
	bodyFrontZ := lay.bodyStart
	bodyBackZ := bodyFrontZ - bodyLen
	bodyH := lay.bodyTopY - lay.bodyBotY
	bodyW := lay.bodyW

	// Heavy rectangular commercial compactor body with top-loading hopper cutout.
	hopperLen := bodyLen * 0.34
	closedLen := bodyLen - hopperLen
	closedMidZ := bodyBackZ + closedLen*0.5
	hopperMidZ := bodyFrontZ - hopperLen*0.5

	// Rear closed compactor section.
	mgrbAddBox(m.body, 0, lay.bodyBotY+bodyH*0.5, closedMidZ, bodyW, bodyH, closedLen)
	// Front top-hopper bay (floor + side walls + front bulkhead, open on top).
	mgrbAddBox(m.steel, 0, lay.bodyBotY+bodyH*0.20, hopperMidZ, bodyW*0.92, bodyH*0.40, hopperLen)
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.body, sign*(bodyW*0.45), lay.bodyBotY+bodyH*0.52, hopperMidZ, bodyW*0.10, bodyH*0.96, hopperLen)
	}
	mgrbAddBox(m.body, 0, lay.bodyBotY+bodyH*0.50, bodyFrontZ-0.08, bodyW, bodyH, 0.16)

	// Sliding/hinged steel top hopper hatch cover (partially open on top).
	mgrbAddBox(m.steel, 0, lay.bodyTopY+0.05, bodyBackZ+closedLen-0.25, bodyW*0.86, 0.08, hopperLen*0.65)
	// Side reinforcement ribs.
	ribCount := 5 + rng.Intn(2)
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := bodyBackZ + t*bodyLen
		for _, sign := range []float64{-1, 1} {
			mgrbAddBox(m.body, sign*(bodyW*0.5+0.035), lay.bodyBotY+bodyH*0.5, rz, 0.07, bodyH*0.92, 0.12)
		}
	}

	// Rear cleanout tailgate (pivoted by tailgateAngle).
	hinge := mgrbV3{0, lay.bodyTopY - 0.10, bodyBackZ}
	tgLen := cargoSpan - bodyLen
	mgrbAddRotatedBoxX(m.body, hinge, cfg.tailgateRad, mgrbV3{0, -bodyH * 0.48, -tgLen * 0.48}, bodyW*0.96, bodyH*0.94, tgLen*0.96)
	for _, sign := range []float64{-1, 1} {
		mgrbAddRotatedBoxX(m.light, hinge, cfg.tailgateRad, mgrbV3{sign * bodyW * 0.36, -bodyH * 0.78, -tgLen * 0.98}, 0.22, 0.10, 0.05)
	}

	// Cab roof steel debris-guard canopy.
	guardY := lay.cabTopY + 0.14
	cabMidZ := 0.5 * (lay.cabFrontZ + lay.cabBackZ)
	cabLen := lay.cabFrontZ - lay.cabBackZ
	mgrbAddBox(m.steel, 0, guardY, cabMidZ, lay.cabW*0.94, 0.06, cabLen*0.82)
	for _, sign := range []float64{-1, 1} {
		mgrbAddCylinder(m.steel, mgrbV3{sign * lay.cabW * 0.44, lay.cabTopY, lay.cabFrontZ - 0.22}, mgrbV3{sign * lay.cabW * 0.44, guardY, lay.cabFrontZ - 0.22}, 0.03, 0.03, 8, true, true)
		mgrbAddCylinder(m.steel, mgrbV3{sign * lay.cabW * 0.44, lay.cabTopY, lay.cabBackZ + 0.18}, mgrbV3{sign * lay.cabW * 0.44, guardY, lay.cabBackZ + 0.18}, 0.03, 0.03, 8, true, true)
	}

	// Heavy front hydraulic overhead dumpster-lifting fork arms arching over the cab.
	// Trunnion pivot mounted on sides of front hopper body; armAngle lifts arms overhead.
	pivotY := lay.bodyBotY + bodyH*0.64
	pivotZ := bodyFrontZ - hopperLen*0.32
	armX := bodyW*0.5 + 0.14
	armLift := -cfg.armRad // positive armAngle rotates arms upward/over the cab around X

	// Side trunnion pivot housings.
	for _, sign := range []float64{-1, 1} {
		mgrbAddCylinder(m.steel, mgrbV3{sign * (bodyW * 0.48), pivotY, pivotZ}, mgrbV3{sign * (armX + 0.08), pivotY, pivotZ}, 0.16, 0.16, cfg.segments, true, true)
	}

	// Arching arm segments in local frame relative to pivot (0, pivotY, pivotZ):
	// Segment 1: rise up and forward over cab roof.
	// Segment 2: angle down in front of windshield toward front bumper.
	// Segment 3: horizontal forward fork tines.
	upperReachZ := (lay.cabFrontZ - pivotZ) + 0.28
	upperClearY := (guardY - pivotY) + 0.34
	dropToBumperY := (lay.chassisY + 0.14) - pivotY
	forkReachZ := upperReachZ + 1.05

	pElbowLocal := mgrbV3{0, upperClearY, upperReachZ * 0.56}
	pWristLocal := mgrbV3{0, dropToBumperY + 0.18, upperReachZ + 0.14}
	pForkTipLocal := mgrbV3{0, dropToBumperY + 0.12, forkReachZ}

	pivotOrigin := mgrbV3{0, pivotY, pivotZ}
	for _, sign := range []float64{-1, 1} {
		p0 := mgrbV3{sign * armX, pivotY, pivotZ}
		p1 := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{sign * armX, pElbowLocal.y, pElbowLocal.z})
		p2 := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{sign * armX, pWristLocal.y, pWristLocal.z})
		p3 := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{sign * armX, pForkTipLocal.y, pForkTipLocal.z})

		// Upper arch beam & front drop beam.
		mgrbAddBeam(m.steel, p0, p1, 0.13, 0.18)
		mgrbAddBeam(m.steel, p1, p2, 0.13, 0.16)
		// Tapered steel dumpster fork tine.
		mgrbAddBeam(m.steel, p2, p3, 0.10, 0.12)
		// Joint pins.
		mgrbAddCylinder(m.chrome, mgrbV3{p1.x - 0.09, p1.y, p1.z}, mgrbV3{p1.x + 0.09, p1.y, p1.z}, 0.055, 0.055, 10, true, true)
		mgrbAddCylinder(m.chrome, mgrbV3{p2.x - 0.09, p2.y, p2.z}, mgrbV3{p2.x + 0.09, p2.y, p2.z}, 0.055, 0.055, 10, true, true)

		// Main hydraulic lift cylinder from lower chassis side mount to arm midpoint.
		cylBase := mgrbV3{sign * (bodyW*0.5 + 0.08), lay.bodyBotY + 0.16, bodyFrontZ - 0.12}
		cylAttach := mgrbLerp3(p0, p1, 0.55)
		cylMid := mgrbLerp3(cylBase, cylAttach, 0.56)
		mgrbAddCylinder(m.steel, cylBase, cylMid, 0.062, 0.062, cfg.segments, true, true)
		mgrbAddCylinder(m.chrome, cylMid, cylAttach, 0.038, 0.038, cfg.segments, true, true)
	}

	// Cross-torque tube connecting left and right lift arms at wrist and elbow.
	wL := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{-armX, pWristLocal.y, pWristLocal.z})
	wR := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{armX, pWristLocal.y, pWristLocal.z})
	mgrbAddCylinder(m.steel, wL, wR, 0.068, 0.068, cfg.segments, true, true)
	eL := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{-armX, pElbowLocal.y, pElbowLocal.z})
	eR := mgrbRotAroundX(pivotOrigin, armLift, mgrbV3{armX, pElbowLocal.y, pElbowLocal.z})
	mgrbAddCylinder(m.steel, eL, eR, 0.052, 0.052, cfg.segments, true, true)
}

// --- Preset 3: Blue-and-White Municipal Recycling Collection Truck ---

func mgrbBuildRecycling(cfg mgrbNormalizedOpts, rng *mgrbRNG, m *mgrbMats) {
	lay := mgrbBuildChassisAndCab(cfg, rng, m, true, 0.23, 0.85, 0.24, true)

	cargoSpan := lay.bodyStart - lay.bodyEnd
	bodyLen := cargoSpan * 0.88
	bodyFrontZ := lay.bodyStart
	bodyBackZ := bodyFrontZ - bodyLen
	bodyMidZ := 0.5 * (bodyFrontZ + bodyBackZ)
	bodyH := lay.bodyTopY - lay.bodyBotY
	bodyW := lay.bodyW

	// Clean partitioned municipal recycling collection body.
	mgrbAddBox(m.body, 0, lay.bodyBotY+bodyH*0.50, bodyMidZ, bodyW*0.94, bodyH*0.94, bodyLen)
	// Crisp white upper roof cap stripe (using cab material for blue-and-white livery).
	mgrbAddBox(m.cab, 0, lay.bodyTopY-0.12, bodyMidZ, bodyW*0.97, 0.22, bodyLen*0.98)

	// Partitioned side sorting chutes (3 or 4 distinct sorting bays along both sides).
	bays := 3 + rng.Intn(2)
	bayLen := (bodyLen * 0.86) / float64(bays)
	bayStartZ := bodyFrontZ - bodyLen*0.07
	for i := 0; i < bays; i++ {
		bz := bayStartZ - (float64(i)+0.5)*bayLen
		// Vertical steel partition divider between compartments.
		if i > 0 {
			divZ := bayStartZ - float64(i)*bayLen
			for _, sign := range []float64{-1, 1} {
				mgrbAddBox(m.steel, sign*(bodyW*0.49), lay.bodyBotY+bodyH*0.46, divZ, 0.06, bodyH*0.86, 0.07)
			}
		}
		// Recessed sorting chute trough & angled hopper lip on both sides.
		for _, sign := range []float64{-1, 1} {
			// Lower chute lip.
			mgrbAddBox(m.steel, sign*(bodyW*0.50), lay.bodyBotY+bodyH*0.30, bz, 0.14, 0.08, bayLen*0.80)
			// Recessed dark steel chute mouth.
			mgrbAddBox(m.steel, sign*(bodyW*0.475), lay.bodyBotY+bodyH*0.44, bz, 0.06, bodyH*0.24, bayLen*0.76)
			// White upper chute hood flap.
			mgrbAddBox(m.cab, sign*(bodyW*0.495), lay.bodyBotY+bodyH*0.60, bz, 0.09, 0.12, bayLen*0.80)
		}
	}

	// Rear discharge tailgate (pivoted by tailgateAngle).
	hinge := mgrbV3{0, lay.bodyTopY - 0.10, bodyBackZ}
	tgLen := cargoSpan - bodyLen
	mgrbAddRotatedBoxX(m.body, hinge, cfg.tailgateRad, mgrbV3{0, -bodyH * 0.48, -tgLen * 0.48}, bodyW*0.94, bodyH*0.92, tgLen*0.92)
	for _, sign := range []float64{-1, 1} {
		mgrbAddRotatedBoxX(m.light, hinge, cfg.tailgateRad, mgrbV3{sign * bodyW * 0.35, -bodyH * 0.78, -tgLen * 0.96}, 0.22, 0.09, 0.05)
		mgrbAddRotatedBoxX(m.light, hinge, cfg.tailgateRad, mgrbV3{sign * bodyW * 0.34, 0.02, -tgLen * 0.50}, 0.12, 0.11, 0.08)
	}

	// Side-loader mechanical grabber arm mounted on curbside (+X) right behind the cab.
	armMountX := bodyW*0.5 + 0.06
	armMountZ := bodyFrontZ - 0.42
	armBaseY := lay.bodyBotY + 0.22

	// Vertical steel lift track/mast on side of hopper.
	mgrbAddBox(m.steel, armMountX, lay.bodyBotY+bodyH*0.46, armMountZ, 0.14, bodyH*0.88, 0.26)
	mgrbAddBox(m.chrome, armMountX+0.06, lay.bodyBotY+bodyH*0.46, armMountZ, 0.04, bodyH*0.82, 0.10)

	// Articulated side-loader reach arm swinging outward (+X) and upward around Z by armAngle.
	// At armAngle=0 arm extends horizontally right; positive armAngle swings it up toward the top hopper.
	swingRad := cfg.armRad * 0.65
	carriageY := armBaseY + 0.45 + 0.45*math.Sin(math.Max(0, swingRad))
	pShoulder := mgrbV3{armMountX + 0.08, carriageY, armMountZ}
	reachLen := cfg.width * 0.42
	pElbow := mgrbV3{
		pShoulder.x + reachLen*math.Cos(swingRad),
		pShoulder.y + reachLen*math.Sin(swingRad),
		armMountZ,
	}
	pWrist := mgrbV3{
		pElbow.x + reachLen*0.45*math.Cos(swingRad*0.5),
		pElbow.y + reachLen*0.45*math.Sin(swingRad*0.5),
		armMountZ,
	}

	mgrbAddBeam(m.steel, pShoulder, pElbow, 0.11, 0.13)
	mgrbAddBeam(m.steel, pElbow, pWrist, 0.09, 0.11)
	// Hydraulic actuator cylinder under reach arm.
	cBase := mgrbV3{armMountX + 0.04, carriageY - 0.26, armMountZ}
	cTip := mgrbLerp3(pShoulder, pElbow, 0.62)
	cMid := mgrbLerp3(cBase, cTip, 0.55)
	mgrbAddCylinder(m.steel, cBase, cMid, 0.045, 0.045, cfg.segments, true, true)
	mgrbAddCylinder(m.chrome, cMid, cTip, 0.028, 0.028, cfg.segments, true, true)

	// Dual curved mechanical bin-grabber claws at the wrist.
	mgrbAddBox(m.steel, pWrist.x+0.04, pWrist.y, pWrist.z, 0.08, 0.26, 0.34)
	for _, zSign := range []float64{-1, 1} {
		clawBase := mgrbV3{pWrist.x + 0.06, pWrist.y, pWrist.z + zSign*0.16}
		clawMid := mgrbV3{pWrist.x + 0.36, pWrist.y, pWrist.z + zSign*0.24}
		clawTip := mgrbV3{pWrist.x + 0.54, pWrist.y, pWrist.z + zSign*0.10}
		mgrbAddBeam(m.steel, clawBase, clawMid, 0.06, 0.16)
		mgrbAddBeam(m.tire, clawMid, clawTip, 0.05, 0.15)
	}
}

// --- Preset 4: Compact Urban Street-Sweeper Vacuum Truck ---

func mgrbBuildSweeper(cfg mgrbNormalizedOpts, rng *mgrbRNG, m *mgrbMats) {
	lay := mgrbBuildChassisAndCab(cfg, rng, m, false, 0.28, 0.88, 0.16, false)

	cargoSpan := lay.bodyStart - lay.bodyEnd
	tankLen := cargoSpan * 0.28
	hopperLen := cargoSpan * 0.66
	bodyH := lay.bodyTopY - lay.bodyBotY
	bodyW := lay.bodyW

	// Forward pressurized water tank behind cab.
	tankMidZ := lay.bodyStart - tankLen*0.50
	tankR := math.Min(bodyH*0.34, tankLen*0.46)
	tankY := lay.bodyBotY + tankR + 0.08
	mgrbAddCylinder(m.cab,
		mgrbV3{-bodyW * 0.42, tankY, tankMidZ},
		mgrbV3{bodyW * 0.42, tankY, tankMidZ},
		tankR, tankR, cfg.segments, true, true)
	// Water tank mounting straps & top filler cap.
	for _, sx := range []float64{-0.26, 0.26} {
		mgrbAddCylinder(m.steel,
			mgrbV3{sx * bodyW, tankY, tankMidZ},
			mgrbV3{(sx + 0.04) * bodyW, tankY, tankMidZ},
			tankR+0.025, tankR+0.025, cfg.segments, false, false)
	}
	mgrbAddCylinder(m.chrome,
		mgrbV3{0, tankY + tankR - 0.02, tankMidZ},
		mgrbV3{0, tankY + tankR + 0.14, tankMidZ},
		0.09, 0.09, cfg.segments, true, true)

	// Rear vacuum debris hopper body.
	hopperFrontZ := lay.bodyStart - tankLen - 0.08
	hopperBackZ := hopperFrontZ - hopperLen
	hopperMidZ := 0.5 * (hopperFrontZ + hopperBackZ)
	chamfer := math.Min(0.22, bodyW*0.09)

	mgrbAddBox(m.body, 0, lay.bodyBotY+bodyH*0.44, hopperMidZ, bodyW*0.95, bodyH*0.84, hopperLen)
	mgrbAddHexahedron(m.body, [8]mgrbV3{
		{-bodyW * 0.475, lay.bodyTopY - chamfer, hopperBackZ},
		{bodyW * 0.475, lay.bodyTopY - chamfer, hopperBackZ},
		{bodyW * 0.475, lay.bodyTopY - chamfer, hopperFrontZ},
		{-bodyW * 0.475, lay.bodyTopY - chamfer, hopperFrontZ},
		{-bodyW*0.475 + chamfer, lay.bodyTopY, hopperBackZ + 0.10},
		{bodyW*0.475 - chamfer, lay.bodyTopY, hopperBackZ + 0.10},
		{bodyW*0.475 - chamfer, lay.bodyTopY, hopperFrontZ - 0.15},
		{-bodyW*0.475 + chamfer, lay.bodyTopY, hopperFrontZ - 0.15},
	})

	// Large vacuum intake duct / cyclone blower housing on side & roof of hopper.
	mgrbAddCylinder(m.steel,
		mgrbV3{bodyW * 0.34, lay.chassisY + 0.10, hopperFrontZ - 0.25},
		mgrbV3{bodyW * 0.34, lay.bodyTopY - 0.25, hopperFrontZ - 0.35},
		0.16, 0.16, cfg.segments, true, true)
	mgrbAddBox(m.steel, 0, lay.bodyTopY+0.08, hopperMidZ+hopperLen*0.18, bodyW*0.48, 0.18, hopperLen*0.44)

	// Rear vacuum hopper dump door (pivoted by tailgateAngle).
	hinge := mgrbV3{0, lay.bodyTopY - 0.14, hopperBackZ}
	mgrbAddRotatedBoxX(m.body, hinge, cfg.tailgateRad, mgrbV3{0, -bodyH * 0.44, -0.14}, bodyW*0.92, bodyH*0.86, 0.24)
	// Rear high-visibility amber arrow lightbar & taillights.
	mgrbAddRotatedBoxX(m.steel, hinge, cfg.tailgateRad, mgrbV3{0, -0.10, -0.28}, bodyW*0.64, 0.14, 0.08)
	for i := -2; i <= 2; i++ {
		mgrbAddRotatedBoxX(m.light, hinge, cfg.tailgateRad, mgrbV3{float64(i) * bodyW * 0.12, -0.10, -0.33}, 0.12, 0.09, 0.03)
	}
	for _, sign := range []float64{-1, 1} {
		mgrbAddRotatedBoxX(m.light, hinge, cfg.tailgateRad, mgrbV3{sign * bodyW * 0.34, -bodyH * 0.74, -0.28}, 0.20, 0.09, 0.04)
	}

	// Under-chassis central vacuum suction nozzle hood.
	mgrbAddBox(m.steel, 0, 0.16, hopperFrontZ-0.12, bodyW*0.64, 0.20, 0.56)
	mgrbAddBox(m.tire, 0, 0.05, hopperFrontZ-0.12, bodyW*0.68, 0.08, 0.60)

	// Dual spinning front circular gutter brushes on articulated swing arms.
	brushR := math.Max(0.32, cfg.width*0.17+rng.RangeFloat(-0.015, 0.015))
	armSpread := 0.10 * math.Sin(cfg.armRad)
	brushZ := lay.cabFrontZ - 0.18 + 0.12*math.Cos(cfg.armRad)
	for _, sign := range []float64{-1, 1} {
		bx := sign * (cfg.width*0.44 + armSpread)
		// Swing arm from front chassis rail to brush hub.
		armOrigin := mgrbV3{sign * cfg.width * 0.24, lay.chassisY - 0.04, lay.cabFrontZ - 0.45}
		armHub := mgrbV3{bx, 0.34, brushZ}
		mgrbAddBeam(m.steel, armOrigin, armHub, 0.075, 0.075)
		// Hydraulic brush drive motor on top of disc.
		mgrbAddCylinder(m.steel, mgrbV3{bx, 0.22, brushZ}, mgrbV3{bx, 0.42, brushZ}, 0.11, 0.09, cfg.segments, true, true)
		// Steel brush mounting plate.
		mgrbAddCylinder(m.chrome, mgrbV3{bx, 0.19, brushZ}, mgrbV3{bx, 0.23, brushZ}, brushR*0.86, brushR*0.86, cfg.segments, true, true)
		// Circular flared bristle skirt touching near ground (Y = 0.02..0.20).
		mgrbAddCylinder(m.tire, mgrbV3{bx, 0.02, brushZ}, mgrbV3{bx, 0.20, brushZ}, brushR, brushR*0.84, cfg.segments, true, true)
	}
}

// --- Preset 5: Heavy Roll-Off Skip-Bin Waste Hauler ---

func mgrbBuildRollOff(cfg mgrbNormalizedOpts, rng *mgrbRNG, m *mgrbMats) {
	lay := mgrbBuildChassisAndCab(cfg, rng, m, true, 0.24, 0.82, 0.26, true)

	cargoSpan := lay.bodyStart - lay.bodyEnd
	bodyW := lay.bodyW

	// Heavy flatbed deck & rear roller apron.
	deckMidZ := 0.5 * (lay.bodyStart + lay.bodyEnd)
	mgrbAddBox(m.steel, 0, lay.bodyBotY-0.02, deckMidZ, bodyW*0.94, 0.10, cargoSpan)

	// Hydraulic tilt rails hinged at the rear of the chassis.
	// Base tilt is 10 degrees so the skip bin rests visibly angled on the tilt rails; tailgateAngle tilts it further.
	tiltRad := (10.0 + cfg.tailgateAngle*0.65) * math.Pi / 180.0
	hinge := mgrbV3{0, lay.bodyBotY + 0.06, lay.bodyEnd + 0.12}
	railLen := cargoSpan * 0.94
	railSpanX := bodyW * 0.26

	// Rear hinge bar & heavy steel rollers.
	mgrbAddCylinder(m.steel, mgrbV3{-bodyW * 0.44, hinge.y, hinge.z}, mgrbV3{bodyW * 0.44, hinge.y, hinge.z}, 0.08, 0.08, cfg.segments, true, true)
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.light, sign*bodyW*0.36, lay.chassisY, lay.bodyEnd-0.03, 0.22, 0.09, 0.05)
	}

	// Twin longitudinal hydraulic tilt rails (rotated upward toward front around hinge).
	for _, sign := range []float64{-1, 1} {
		mgrbAddRotatedBoxX(m.steel, hinge, -tiltRad, mgrbV3{sign * railSpanX, 0.09, railLen * 0.50}, 0.14, 0.18, railLen)
	}
	// Tilt-rail crossbars.
	for _, frac := range []float64{0.15, 0.50, 0.88} {
		mgrbAddRotatedBoxX(m.steel, hinge, -tiltRad, mgrbV3{0, 0.08, railLen * frac}, railSpanX*2.0, 0.10, 0.12)
	}

	// Twin telescopic hydraulic lift cylinders underneath the tilt rails.
	for _, sign := range []float64{-1, 1} {
		cBase := mgrbV3{sign * (railSpanX * 0.72), lay.chassisY, lay.bodyEnd + cargoSpan*0.42}
		cTip := mgrbRotAroundX(hinge, -tiltRad, mgrbV3{sign * (railSpanX * 0.72), 0.04, railLen * 0.68})
		cMid := mgrbLerp3(cBase, cTip, 0.52)
		mgrbAddCylinder(m.steel, cBase, cMid, 0.070, 0.070, cfg.segments, true, true)
		mgrbAddCylinder(m.chrome, cMid, cTip, 0.045, 0.045, cfg.segments, true, true)
	}

	// Winch drum & hook gantry behind cab (hook arm articulated by armAngle).
	winchZ := lay.bodyStart - 0.16
	winchY := lay.bodyBotY + 0.52
	for _, sign := range []float64{-1, 1} {
		mgrbAddBox(m.steel, sign*0.42, lay.bodyBotY+0.42, winchZ, 0.12, 0.84, 0.22)
	}
	mgrbAddCylinder(m.chrome, mgrbV3{-0.38, winchY, winchZ}, mgrbV3{0.38, winchY, winchZ}, 0.18, 0.18, cfg.segments, true, true)
	// Cable / hook boom arm pivoted from winch gantry.
	hookOrigin := mgrbV3{0, winchY + 0.24, winchZ}
	hookAng := (cfg.armRad - 0.20) * 0.45
	hookTip := mgrbRotAroundX(hookOrigin, hookAng, mgrbV3{0, 0.20, -0.78})
	mgrbAddBeam(m.steel, hookOrigin, hookTip, 0.09, 0.09)
	mgrbAddCylinder(m.chrome, mgrbV3{0, winchY, winchZ}, hookTip, 0.025, 0.025, 8, true, true)

	// Open-top ribbed steel roll-off dumpster skip bin resting on the tilt rails.
	binLen := railLen * 0.86
	binW := bodyW * 0.94
	binH := math.Max(1.05, (lay.bodyTopY-lay.bodyBotY)*0.66)
	binWall := 0.09
	binBaseY := 0.20 // sits directly atop tilt rails
	binMidZ := railLen * 0.48

	addBinBox := func(b *mgrbBuilder, lx, ly, lz, sx, sy, sz float64) {
		mgrbAddRotatedBoxX(b, hinge, -tiltRad, mgrbV3{lx, ly, lz}, sx, sy, sz)
	}

	// Open-top bin floor (dark steel interior) + painted exterior side/end walls.
	addBinBox(m.steel, 0, binBaseY+0.06, binMidZ, binW-binWall*0.5, 0.12, binLen)
	// Left & right sidewalls.
	for _, sign := range []float64{-1, 1} {
		addBinBox(m.body, sign*(binW*0.5-binWall*0.5), binBaseY+binH*0.5, binMidZ, binWall, binH, binLen)
		// Top rim channel.
		addBinBox(m.steel, sign*(binW*0.5-0.02), binBaseY+binH+0.03, binMidZ, 0.14, 0.08, binLen+0.06)
	}
	// Front bulkhead & rear swing door of the skip bin.
	addBinBox(m.body, 0, binBaseY+binH*0.5, binMidZ+binLen*0.5-binWall*0.5, binW, binH, binWall)
	addBinBox(m.body, 0, binBaseY+binH*0.5, binMidZ-binLen*0.5+binWall*0.5, binW, binH, binWall)
	// Rear door vertical latch bar & steel hinges.
	addBinBox(m.steel, 0, binBaseY+binH*0.5, binMidZ-binLen*0.5-0.03, 0.08, binH*0.86, 0.06)
	// Exterior vertical structural ribs along both sides of the skip bin.
	ribCount := 5 + rng.Intn(3)
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := (binMidZ - binLen*0.5) + t*binLen
		for _, sign := range []float64{-1, 1} {
			addBinBox(m.body, sign*(binW*0.5+0.035), binBaseY+binH*0.5, rz, 0.07, binH*0.92, 0.10)
		}
	}
	// Rear steel skip-bin ground rollers.
	for _, sign := range []float64{-1, 1} {
		rP0 := mgrbRotAroundX(hinge, -tiltRad, mgrbV3{sign * (binW*0.42 - 0.12), binBaseY - 0.02, binMidZ - binLen*0.45})
		rP1 := mgrbRotAroundX(hinge, -tiltRad, mgrbV3{sign * (binW*0.42 + 0.12), binBaseY - 0.02, binMidZ - binLen*0.45})
		mgrbAddCylinder(m.steel, rP0, rP1, 0.11, 0.11, 10, true, true)
	}
}

// --- Wheel & Beacon Helpers ---

func mgrbAddWheel(tire, chrome, steel *mgrbBuilder, x, y, z, radius, width float64, segs int, dual bool) {
	offsets := []float64{0}
	if dual {
		gap := width * 0.58
		offsets = []float64{-gap, gap}
	}
	sign := 1.0
	if x < 0 {
		sign = -1.0
	}
	for _, off := range offsets {
		cx := x + off
		hw := width * 0.5
		// Main tire tread cylinder.
		mgrbAddCylinder(tire, mgrbV3{cx - hw, y, z}, mgrbV3{cx + hw, y, z}, radius, radius, segs, true, true)
		// Slightly inset steel wheel rim & chrome hubcap on outward-facing side.
		rimR := radius * 0.58
		mgrbAddCylinder(chrome, mgrbV3{cx - hw - 0.015, y, z}, mgrbV3{cx + hw + 0.015, y, z}, rimR, rimR, segs, true, true)
		hubR := radius * 0.24
		outX := cx + sign*(hw+0.015)
		mgrbAddCylinder(steel, mgrbV3{outX, y, z}, mgrbV3{outX + sign*0.045, y, z}, hubR, hubR*0.82, 10, true, true)
	}
}

func mgrbAddBeacon(steel, light *mgrbBuilder, x, y, z, radius, height float64, segs int) {
	baseH := height * 0.28
	mgrbAddCylinder(steel, mgrbV3{x, y, z}, mgrbV3{x, y + baseH, z}, radius*1.12, radius*1.04, segs, true, true)
	mgrbAddCylinder(light, mgrbV3{x, y + baseH, z}, mgrbV3{x, y + height*0.85, z}, radius*0.95, radius*0.86, segs, false, true)
	mgrbAddCylinder(light, mgrbV3{x, y + height*0.85, z}, mgrbV3{x, y + height, z}, radius*0.86, radius*0.42, segs, false, true)
}

// --- Geometry Primitives & Math Helpers ---

type mgrbV3 struct{ x, y, z float64 }

func (v mgrbV3) Add(o mgrbV3) mgrbV3 { return mgrbV3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mgrbV3) Sub(o mgrbV3) mgrbV3 { return mgrbV3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mgrbV3) Scale(s float64) mgrbV3 { return mgrbV3{v.x * s, v.y * s, v.z * s} }

func (v mgrbV3) Dot(o mgrbV3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mgrbV3) Cross(o mgrbV3) mgrbV3 {
	return mgrbV3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mgrbV3) Length() float64 { return math.Sqrt(v.Dot(v)) }

func (v mgrbV3) Norm() mgrbV3 {
	l := v.Length()
	if l < mgrbEps {
		return mgrbV3{0, 1, 0}
	}
	return v.Scale(1.0 / l)
}

func (v mgrbV3) vec3() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mgrbLerp3(a, b mgrbV3, t float64) mgrbV3 {
	return mgrbV3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mgrbRotAroundX(pivot mgrbV3, rad float64, local mgrbV3) mgrbV3 {
	c := math.Cos(rad)
	s := math.Sin(rad)
	return mgrbV3{
		pivot.x + local.x,
		pivot.y + local.y*c - local.z*s,
		pivot.z + local.y*s + local.z*c,
	}
}

type mgrbBuilder struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (b *mgrbBuilder) AddVert(p, n mgrbV3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p.vec3())
	b.norm = append(b.norm, n.Norm().vec3())
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func mgrbAddQuad(b *mgrbBuilder, p0, p1, p2, p3 mgrbV3) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	if n.Length() < mgrbEps {
		n = p3.Sub(p0).Cross(p2.Sub(p3))
		if n.Length() < mgrbEps {
			return
		}
	}
	n = n.Norm()
	uLen := e1.Length()
	vLen := p3.Sub(p0).Length()
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, uLen, 0)
	v2 := b.AddVert(p2, n, uLen, vLen)
	v3 := b.AddVert(p3, n, 0, vLen)
	b.idx = append(b.idx, v0, v1, v2, v0, v2, v3)
}

func mgrbAddHexahedron(b *mgrbBuilder, c [8]mgrbV3) {
	// c[0..3] bottom ring: (-x,-z), (+x,-z), (+x,+z), (-x,+z)
	// c[4..7] top ring:    (-x,-z), (+x,-z), (+x,+z), (-x,+z)
	mgrbAddQuad(b, c[0], c[1], c[2], c[3]) // bottom (-Y)
	mgrbAddQuad(b, c[7], c[6], c[5], c[4]) // top (+Y)
	mgrbAddQuad(b, c[3], c[2], c[6], c[7]) // front (+Z)
	mgrbAddQuad(b, c[1], c[0], c[4], c[5]) // back (-Z)
	mgrbAddQuad(b, c[2], c[1], c[5], c[6]) // right (+X)
	mgrbAddQuad(b, c[0], c[3], c[7], c[4]) // left (-X)
}

func mgrbAddBox(b *mgrbBuilder, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	mgrbAddHexahedron(b, [8]mgrbV3{
		{cx - hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz + hz},
		{cx - hx, cy - hy, cz + hz},
		{cx - hx, cy + hy, cz - hz},
		{cx + hx, cy + hy, cz - hz},
		{cx + hx, cy + hy, cz + hz},
		{cx - hx, cy + hy, cz + hz},
	})
}

func mgrbAddRotatedBoxX(b *mgrbBuilder, pivot mgrbV3, rad float64, localCenter mgrbV3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	raw := [8]mgrbV3{
		{localCenter.x - hx, localCenter.y - hy, localCenter.z - hz},
		{localCenter.x + hx, localCenter.y - hy, localCenter.z - hz},
		{localCenter.x + hx, localCenter.y - hy, localCenter.z + hz},
		{localCenter.x - hx, localCenter.y - hy, localCenter.z + hz},
		{localCenter.x - hx, localCenter.y + hy, localCenter.z - hz},
		{localCenter.x + hx, localCenter.y + hy, localCenter.z - hz},
		{localCenter.x + hx, localCenter.y + hy, localCenter.z + hz},
		{localCenter.x - hx, localCenter.y + hy, localCenter.z + hz},
	}
	mgrbAddRotatedHexX(b, pivot, rad, raw)
}

func mgrbAddRotatedHexX(b *mgrbBuilder, pivot mgrbV3, rad float64, local [8]mgrbV3) {
	var out [8]mgrbV3
	for i := 0; i < 8; i++ {
		out[i] = mgrbRotAroundX(pivot, rad, local[i])
	}
	mgrbAddHexahedron(b, out)
}

func mgrbAddBeam(b *mgrbBuilder, p0, p1 mgrbV3, w, h float64) {
	dir := p1.Sub(p0)
	if dir.Length() < mgrbEps {
		return
	}
	fwd := dir.Norm()
	upRef := mgrbV3{0, 1, 0}
	if math.Abs(fwd.Dot(upRef)) > 0.95 {
		upRef = mgrbV3{0, 0, 1}
	}
	right := fwd.Cross(upRef).Norm()
	up := right.Cross(fwd).Norm()

	rx := right.Scale(w * 0.5)
	uy := up.Scale(h * 0.5)

	mgrbAddHexahedron(b, [8]mgrbV3{
		p0.Sub(rx).Sub(uy),
		p0.Add(rx).Sub(uy),
		p1.Add(rx).Sub(uy),
		p1.Sub(rx).Sub(uy),
		p0.Sub(rx).Add(uy),
		p0.Add(rx).Add(uy),
		p1.Add(rx).Add(uy),
		p1.Sub(rx).Add(uy),
	})
}

func mgrbAddCylinder(b *mgrbBuilder, p0, p1 mgrbV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	delta := p1.Sub(p0)
	axisLen := delta.Length()
	if axisLen < mgrbEps {
		return
	}
	axis := delta.Scale(1.0 / axisLen)
	ref := mgrbV3{0, 1, 0}
	if math.Abs(axis.Dot(ref)) > 0.92 {
		ref = mgrbV3{1, 0, 0}
	}
	u := ref.Cross(axis).Norm()
	v := axis.Cross(u).Norm()

	slope := (r0 - r1) / axisLen

	// Side surface.
	baseStart := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		theta := frac * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := u.Scale(ct).Add(v.Scale(st))
		n := radDir.Add(axis.Scale(slope)).Norm()
		q0 := p0.Add(radDir.Scale(r0))
		q1 := p1.Add(radDir.Scale(r1))
		b.AddVert(q0, n, frac, 0)
		b.AddVert(q1, n, frac, axisLen)
	}
	for i := 0; i < segs; i++ {
		i0 := baseStart + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.idx = append(b.idx, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > mgrbEps {
		n0 := axis.Scale(-1)
		center := b.AddVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			q := p0.Add(u.Scale(ct * r0)).Add(v.Scale(st * r0))
			b.AddVert(q, n0, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.idx = append(b.idx, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > mgrbEps {
		n1 := axis
		center := b.AddVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			q := p1.Add(u.Scale(ct * r1)).Add(v.Scale(st * r1))
			b.AddVert(q, n1, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.idx = append(b.idx, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// --- Deterministic PRNG & Utility Helpers ---

type mgrbRNG struct {
	state uint64
}

func mgrbNewRNG(seed int64) *mgrbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgrbRNG{state: s}
}

func (r *mgrbRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mgrbRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrbRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.NextFloat()*(hi-lo)
}

func (r *mgrbRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextUint64() % uint64(n))
}

func mgrbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mgrbParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mgrbSRGBToLinear(r), mgrbSRGBToLinear(g), mgrbSRGBToLinear(b)}, nil
}

func mgrbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
