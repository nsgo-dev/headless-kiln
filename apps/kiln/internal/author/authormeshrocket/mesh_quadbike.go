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
	mqdbDefaultPreset      = "utility"
	mqdbDefaultLength      = 2.15
	mqdbDefaultWidth       = 1.18
	mqdbDefaultHeight      = 1.18
	mqdbDefaultWheelRadius = 0.31
	mqdbDefaultRacks       = true
	mqdbDefaultSteerAngle  = 0.0
	mqdbDefaultSegments    = 16
	mqdbDefaultSeed        = int64(1)

	mqdbMinSegments   = 8
	mqdbMaxSegments   = 48
	mqdbMaxSteerAngle = 35.0
)

// MeshQuadbikeOptions configures BuildMeshQuadbike and WriteMeshQuadbikeGLB.
type MeshQuadbikeOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	WheelRadius float64
	Racks       bool
	SteerAngle  float64
	Segments    int
	Seed        int64
	PaintColor  string
	FrameColor  string
	TireColor   string
	SeatColor   string
	LightColor  string
}

// DefaultMeshQuadbikeOptions returns the default off-road ATV quadbike generator options.
func DefaultMeshQuadbikeOptions() MeshQuadbikeOptions {
	return MeshQuadbikeOptions{
		Preset:      mqdbDefaultPreset,
		Length:      mqdbDefaultLength,
		Width:       mqdbDefaultWidth,
		Height:      mqdbDefaultHeight,
		WheelRadius: mqdbDefaultWheelRadius,
		Racks:       mqdbDefaultRacks,
		SteerAngle:  mqdbDefaultSteerAngle,
		Segments:    mqdbDefaultSegments,
		Seed:        mqdbDefaultSeed,
	}
}

// MeshQuadbikeReport summarizes a BuildMeshQuadbike or WriteMeshQuadbikeGLB run.
type MeshQuadbikeReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	Racks       bool       `json:"racks"`
	SteerAngle  float64    `json:"steerAngle"`
	Segments    int        `json:"segments"`
	Wheels      int        `json:"wheels"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mqdbPalette struct {
	paintHex   string
	frameHex   string
	metalHex   string
	tireHex    string
	seatHex    string
	lightHex   string
	paintRough float32
	paintMetal float32
	lightGlow  float32
}

func mqdbPresetPalette(preset string) mqdbPalette {
	switch preset {
	case "sport":
		return mqdbPalette{
			paintHex:   "#d4261c",
			frameHex:   "#20242a",
			metalHex:   "#c8cfd6",
			tireHex:    "#1e2022",
			seatHex:    "#222226",
			lightHex:   "#fff5dc",
			paintRough: 0.24,
			paintMetal: 0.22,
			lightGlow:  2.2,
		}
	case "military":
		return mqdbPalette{
			paintHex:   "#535b3c",
			frameHex:   "#2b2e26",
			metalHex:   "#6d7066",
			tireHex:    "#1d1e1b",
			seatHex:    "#3b3629",
			lightHex:   "#e8c97a",
			paintRough: 0.78,
			paintMetal: 0.08,
			lightGlow:  1.4,
		}
	case "amphibious":
		return mqdbPalette{
			paintHex:   "#d98a1c",
			frameHex:   "#23272c",
			metalHex:   "#b8c0c8",
			tireHex:    "#1c1e20",
			seatHex:    "#272625",
			lightHex:   "#fff2cf",
			paintRough: 0.36,
			paintMetal: 0.16,
			lightGlow:  2.0,
		}
	case "scifi":
		return mqdbPalette{
			paintHex:   "#d2d8e0",
			frameHex:   "#272d38",
			metalHex:   "#9aa7b8",
			tireHex:    "#323945",
			seatHex:    "#1f2530",
			lightHex:   "#38e8ff",
			paintRough: 0.28,
			paintMetal: 0.48,
			lightGlow:  2.8,
		}
	default: // utility
		return mqdbPalette{
			paintHex:   "#2c5e34",
			frameHex:   "#222529",
			metalHex:   "#bfc6ce",
			tireHex:    "#1e2022",
			seatHex:    "#2c241e",
			lightHex:   "#fff4d4",
			paintRough: 0.38,
			paintMetal: 0.15,
			lightGlow:  2.0,
		}
	}
}

type mqdbNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	racks       bool
	steerAngle  float64
	steerRad    float64
	segments    int
	seed        int64
	paintColor  [3]float64
	frameColor  [3]float64
	metalColor  [3]float64
	tireColor   [3]float64
	seatColor   [3]float64
	lightColor  [3]float64
	palette     mqdbPalette
}

func mqdbNormalizeOptions(opts MeshQuadbikeOptions) (mqdbNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mqdbDefaultPreset
	}
	switch preset {
	case "utility", "sport", "military", "amphibious", "scifi":
	default:
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: unsupported preset %q (want utility, sport, military, amphibious, or scifi)", opts.Preset)
	}

	if !mqdbIsFinite(opts.Length) || opts.Length <= 0 {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: length must be finite and > 0, got %v", opts.Length)
	}
	if !mqdbIsFinite(opts.Width) || opts.Width <= 0 {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: width must be finite and > 0, got %v", opts.Width)
	}
	if !mqdbIsFinite(opts.Height) || opts.Height <= 0 {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: height must be finite and > 0, got %v", opts.Height)
	}
	if !mqdbIsFinite(opts.WheelRadius) || opts.WheelRadius <= 0 {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if opts.WheelRadius >= opts.Height*0.65 || opts.WheelRadius >= opts.Length*0.40 {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: wheel-radius %v is too large for length=%v height=%v", opts.WheelRadius, opts.Length, opts.Height)
	}
	if !mqdbIsFinite(opts.SteerAngle) || math.Abs(opts.SteerAngle) > mqdbMaxSteerAngle {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: steer-angle must be in [-%.0f, %.0f], got %v", mqdbMaxSteerAngle, mqdbMaxSteerAngle, opts.SteerAngle)
	}
	if opts.Segments < mqdbMinSegments || opts.Segments > mqdbMaxSegments {
		return mqdbNormalizedOpts{}, fmt.Errorf("gen mesh quadbike: segments must be in [%d, %d], got %d", mqdbMinSegments, mqdbMaxSegments, opts.Segments)
	}

	pal := mqdbPresetPalette(preset)
	pickColor := func(override, fallback, label string) ([3]float64, error) {
		raw := strings.TrimSpace(override)
		if raw == "" {
			raw = fallback
		}
		rgb, err := mqdbParseHexRGBLinear(raw)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	paintColor, err := pickColor(opts.PaintColor, pal.paintHex, "paint-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}
	frameColor, err := pickColor(opts.FrameColor, pal.frameHex, "frame-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}
	metalColor, err := pickColor("", pal.metalHex, "metal-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}
	tireColor, err := pickColor(opts.TireColor, pal.tireHex, "tire-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}
	seatColor, err := pickColor(opts.SeatColor, pal.seatHex, "seat-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}
	lightColor, err := pickColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mqdbNormalizedOpts{}, err
	}

	return mqdbNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		wheelRadius: opts.WheelRadius,
		racks:       opts.Racks,
		steerAngle:  opts.SteerAngle,
		steerRad:    opts.SteerAngle * math.Pi / 180.0,
		segments:    opts.Segments,
		seed:        opts.Seed,
		paintColor:  paintColor,
		frameColor:  frameColor,
		metalColor:  metalColor,
		tireColor:   tireColor,
		seatColor:   seatColor,
		lightColor:  lightColor,
		palette:     pal,
	}, nil
}

type mqdbBuilder struct {
	cfg   mqdbNormalizedOpts
	rng   *mqdbRNG
	paint *mqdbSubmesh
	frame *mqdbSubmesh
	metal *mqdbSubmesh
	tire  *mqdbSubmesh
	seat  *mqdbSubmesh
	light *mqdbSubmesh
}

// BuildMeshQuadbike constructs a deterministic procedural ATV / quadbike 3D model.
func BuildMeshQuadbike(opts MeshQuadbikeOptions) (*scenemodel.Built, MeshQuadbikeReport, error) {
	cfg, err := mqdbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshQuadbikeReport{}, err
	}

	b := &mqdbBuilder{
		cfg:   cfg,
		rng:   mqdbNewRNG(cfg.seed),
		paint: &mqdbSubmesh{},
		frame: &mqdbSubmesh{},
		metal: &mqdbSubmesh{},
		tire:  &mqdbSubmesh{},
		seat:  &mqdbSubmesh{},
		light: &mqdbSubmesh{},
	}

	wheelCount := 4
	switch cfg.preset {
	case "utility":
		b.buildUtility()
	case "sport":
		b.buildSport()
	case "military":
		b.buildMilitary()
	case "amphibious":
		wheelCount = 6
		b.buildAmphibious()
	case "scifi":
		b.buildSciFi()
	}

	// Ground the assembled quadbike cleanly at Y = 0.
	allMeshes := []*mqdbSubmesh{b.paint, b.frame, b.metal, b.tire, b.seat, b.light}
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	slots := []struct {
		mesh *mqdbSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.paint,
			mat: scenemodel.Material{
				Name: "quadbike_paint",
				BaseColor: math3d.Vec4{
					X: float32(cfg.paintColor[0]),
					Y: float32(cfg.paintColor[1]),
					Z: float32(cfg.paintColor[2]),
					W: 1.0,
				},
				Roughness: cfg.palette.paintRough,
				Metallic:  cfg.palette.paintMetal,
			},
		},
		{
			mesh: b.frame,
			mat: scenemodel.Material{
				Name: "quadbike_frame",
				BaseColor: math3d.Vec4{
					X: float32(cfg.frameColor[0]),
					Y: float32(cfg.frameColor[1]),
					Z: float32(cfg.frameColor[2]),
					W: 1.0,
				},
				Roughness: 0.48,
				Metallic:  0.65,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name: "quadbike_metal",
				BaseColor: math3d.Vec4{
					X: float32(cfg.metalColor[0]),
					Y: float32(cfg.metalColor[1]),
					Z: float32(cfg.metalColor[2]),
					W: 1.0,
				},
				Roughness: 0.28,
				Metallic:  0.86,
			},
		},
		{
			mesh: b.tire,
			mat: scenemodel.Material{
				Name: "quadbike_tire",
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
			mesh: b.seat,
			mat: scenemodel.Material{
				Name: "quadbike_seat",
				BaseColor: math3d.Vec4{
					X: float32(cfg.seatColor[0]),
					Y: float32(cfg.seatColor[1]),
					Z: float32(cfg.seatColor[2]),
					W: 1.0,
				},
				Roughness: 0.64,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.light,
			mat: scenemodel.Material{
				Name: "quadbike_lights",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * cfg.palette.lightGlow,
					Y: float32(cfg.lightColor[1]) * cfg.palette.lightGlow,
					Z: float32(cfg.lightColor[2]) * cfg.palette.lightGlow,
				},
				Roughness: 0.16,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("quadbike")
	if err := root.AddChild(node); err != nil {
		return nil, MeshQuadbikeReport{}, fmt.Errorf("gen mesh quadbike: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quadbike": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "quadbike",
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

	rep := MeshQuadbikeReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		Racks:       cfg.racks,
		SteerAngle:  cfg.steerAngle,
		Segments:    cfg.segments,
		Wheels:      wheelCount,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mqdbCleanVec3(bMin),
		BoundsMax:   mqdbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshQuadbikeGLB generates a procedural ATV / quadbike and writes it atomically to outPath.
func WriteMeshQuadbikeGLB(outPath string, opts MeshQuadbikeOptions) (MeshQuadbikeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshQuadbikeReport{}, errors.New("gen mesh quadbike: output path is required")
	}

	built, rep, err := BuildMeshQuadbike(opts)
	if err != nil {
		return MeshQuadbikeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshQuadbikeReport{}, fmt.Errorf("gen mesh quadbike: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshQuadbikeReport{}, fmt.Errorf("gen mesh quadbike: mkdir: %w", err)
	}
	if err := mqdbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshQuadbikeReport{}, fmt.Errorf("gen mesh quadbike: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

type mqdbLayout struct {
	L, W, H       float64
	wheelR        float64
	tireWFront    float64
	tireWRear     float64
	frontZ        float64
	rearZ         float64
	trackFront    float64
	trackRear     float64
	chassisY      float64
	deckY         float64
	seatY         float64
	handleY       float64
	handleZ       float64
	steerBaseZ    float64
	tubeR         float64
	fenderClear   float64
	sportStance   bool
	airlessWheels bool
}

func (b *mqdbBuilder) layoutFor(preset string) mqdbLayout {
	L, W, H, R := b.cfg.length, b.cfg.width, b.cfg.height, b.cfg.wheelRadius
	lay := mqdbLayout{
		L:           L,
		W:           W,
		H:           H,
		wheelR:      R,
		tireWFront:  math.Min(W*0.21, R*0.84),
		tireWRear:   math.Min(W*0.24, R*0.95),
		frontZ:      L * 0.305,
		rearZ:       -L * 0.315,
		chassisY:    R * 0.96,
		deckY:       R*2.0 + math.Max(0.06, H*0.08),
		seatY:       H * 0.72,
		handleY:     H * 0.94,
		handleZ:     L * 0.145,
		steerBaseZ:  L * 0.23,
		tubeR:       math.Max(0.014, math.Min(L, W)*0.015),
		fenderClear: math.Max(0.055, R*0.20),
	}
	switch preset {
	case "sport":
		lay.sportStance = true
		lay.tireWFront = math.Min(W*0.18, R*0.74)
		lay.tireWRear = math.Min(W*0.22, R*0.90)
		lay.frontZ = L * 0.32
		lay.rearZ = -L * 0.31
		lay.chassisY = R * 0.84
		lay.deckY = R*1.92 + math.Max(0.04, H*0.05)
		lay.seatY = H * 0.67
		lay.handleY = H * 0.91
		lay.handleZ = L * 0.13
		lay.steerBaseZ = L * 0.22
	case "military":
		lay.tireWFront = math.Min(W*0.22, R*0.88)
		lay.tireWRear = math.Min(W*0.24, R*0.96)
		lay.frontZ = L * 0.30
		lay.rearZ = -L * 0.32
		lay.chassisY = R * 1.02
		lay.deckY = R*2.05 + math.Max(0.06, H*0.08)
		lay.seatY = H * 0.73
		lay.handleY = H * 0.93
	case "amphibious":
		lay.tireWFront = math.Min(W*0.23, R*0.92)
		lay.tireWRear = math.Min(W*0.23, R*0.92)
		lay.frontZ = L * 0.325
		lay.rearZ = -L * 0.325
		lay.chassisY = R * 0.88
		lay.deckY = R*2.02 + math.Max(0.06, H*0.07)
		lay.seatY = H * 0.74
		lay.handleY = H * 0.95
		lay.handleZ = L * 0.19
		lay.steerBaseZ = L * 0.26
	case "scifi":
		lay.airlessWheels = true
		lay.tireWFront = math.Min(W*0.20, R*0.82)
		lay.tireWRear = math.Min(W*0.22, R*0.88)
		lay.frontZ = L * 0.315
		lay.rearZ = -L * 0.315
		lay.chassisY = R * 1.04
		lay.deckY = R*2.06 + math.Max(0.06, H*0.07)
		lay.seatY = H * 0.72
		lay.handleY = H * 0.94
	}
	// Ensure deckY never exceeds seatY - 0.04.
	if lay.deckY > lay.seatY-0.04 {
		lay.deckY = lay.seatY - 0.04
	}
	lay.trackFront = math.Max(W*0.44, W-lay.tireWFront)
	lay.trackRear = math.Max(W*0.44, W-lay.tireWRear)
	return lay
}

func (b *mqdbBuilder) buildUtility() {
	lay := b.layoutFor("utility")

	b.addCoreChassis(lay, false)
	b.addFourWheelSuspension(lay)
	b.addFourWheels(lay)
	b.addUtilityBodywork(lay)
	b.addSaddleSeat(lay, -lay.L*0.06, lay.L*0.05, lay.L*0.36, lay.W*0.27, lay.seatY)
	b.addHandlebars(lay, true, false)
	b.addExhaust(lay, -1)

	// Bull-bar front bumper with integrated winch.
	b.addBullBarWithWinch(lay)

	// Dual round/rectangular utility headlights and rear taillight.
	b.addTwinHeadlights(lay, lay.L*0.455, lay.deckY+0.025, lay.W*0.22, 0.068, 0.052)
	b.addRearTaillight(lay, -lay.L*0.455, lay.deckY-0.02, lay.W*0.24, 0.042)

	// Front and rear tubular steel cargo racks.
	if b.cfg.racks {
		b.addCargoRack(lay.L*0.20, lay.L*0.45, lay.deckY+0.095, lay.W*0.74, lay.tubeR*0.82, true)
		b.addCargoRack(-lay.L*0.45, -lay.L*0.18, lay.deckY+0.085, lay.W*0.78, lay.tubeR*0.82, false)
	}

	// Rear tow hitch.
	b.addRearHitch(lay)
}

func (b *mqdbBuilder) buildSport() {
	lay := b.layoutFor("sport")

	b.addCoreChassis(lay, true)
	b.addFourWheelSuspension(lay)
	b.addFourWheels(lay)
	b.addSportBodywork(lay)
	b.addSaddleSeat(lay, -lay.L*0.08, lay.L*0.04, lay.L*0.37, lay.W*0.23, lay.seatY)
	b.addHandlebars(lay, false, true)
	b.addExhaust(lay, 1)

	// Compact sport front bumper & nerf bars.
	b.addSportBumper(lay)
	b.addNerfBars(lay)

	// Aggressive swept twin race headlights + narrow LED taillight.
	b.addTwinHeadlights(lay, lay.L*0.43, lay.deckY+0.03, lay.W*0.16, 0.062, 0.038)
	b.addRearTaillight(lay, -lay.L*0.43, lay.deckY-0.01, lay.W*0.18, 0.030)

	// Lightweight rear grab bar / compact race tail rack.
	if b.cfg.racks {
		b.addSportGrabBar(lay)
	}
}

func (b *mqdbBuilder) buildMilitary() {
	lay := b.layoutFor("military")

	b.addCoreChassis(lay, false)
	b.addFourWheelSuspension(lay)
	b.addFourWheels(lay)
	b.addUtilityBodywork(lay)
	b.addSaddleSeat(lay, -lay.L*0.05, lay.L*0.06, lay.L*0.35, lay.W*0.27, lay.seatY)
	b.addHandlebars(lay, true, false)
	b.addExhaust(lay, -1)

	// Heavy tactical brush guard with vertical grille bars.
	b.addBrushGuard(lay)

	// Blackout hooded headlights + shielded rear marker.
	b.addBlackoutLights(lay)
	b.addRearTaillight(lay, -lay.L*0.455, lay.deckY-0.02, lay.W*0.18, 0.032)

	// Radio whip antenna mounted on rear-left fender.
	b.addWhipAntenna(lay)

	// Tactical racks + strapped ammo crate & fuel jerrycan.
	if b.cfg.racks {
		b.addCargoRack(lay.L*0.21, lay.L*0.45, lay.deckY+0.095, lay.W*0.72, lay.tubeR*0.86, true)
		b.addCargoRack(-lay.L*0.46, -lay.L*0.18, lay.deckY+0.085, lay.W*0.78, lay.tubeR*0.86, false)
		b.addAmmoCrate(lay)
	}

	b.addRearHitch(lay)
}

func (b *mqdbBuilder) buildAmphibious() {
	lay := b.layoutFor("amphibious")

	// 6x6 wheels (front, middle, rear axles).
	axles := [3]float64{lay.frontZ, 0.0, lay.rearZ}
	for i, z := range axles {
		steer := 0.0
		if i == 0 {
			steer = b.cfg.steerRad
		}
		for _, side := range []float64{-1, 1} {
			cx := side * (lay.trackFront * 0.5)
			b.AddWheel(mqdbVec3{cx, lay.wheelR, z}, lay.wheelR, lay.tireWFront, side, steer, false)
			// Axle stub & suspension strut into bathtub hull.
			innerX := side * (lay.W * 0.25)
			mqdbAddTube(b.frame, mqdbVec3{innerX, lay.wheelR, z}, mqdbVec3{cx - side*lay.tireWFront*0.35, lay.wheelR, z}, lay.tubeR*1.25, lay.tubeR*1.1, 10, true, true)
			mqdbAddTube(b.frame, mqdbVec3{innerX, lay.wheelR + 0.14, z}, mqdbVec3{cx - side*lay.tireWFront*0.42, lay.wheelR + 0.05, z}, lay.tubeR*0.9, lay.tubeR*0.9, 8, true, true)
		}
	}

	// Watertight chamfered bathtub hull + rear expedition cargo bed.
	b.addAmphibiousHull(lay)
	b.addSaddleSeat(lay, lay.L*0.02, lay.L*0.10, lay.L*0.28, lay.W*0.28, lay.seatY)
	b.addHandlebars(lay, true, false)

	// Raised engine air snorkel on right side.
	b.addSnorkel(lay)

	// Dual waterproof headlights + rear light bar.
	b.addTwinHeadlights(lay, lay.L*0.465, lay.deckY+0.01, lay.W*0.21, 0.068, 0.052)
	b.addRearTaillight(lay, -lay.L*0.465, lay.deckY-0.01, lay.W*0.34, 0.038)

	// Front expedition brush bar & rear cargo bed tie-down rails.
	b.addBullBarWithWinch(lay)
	if b.cfg.racks {
		b.addCargoBedRails(lay)
	}
}

func (b *mqdbBuilder) buildSciFi() {
	lay := b.layoutFor("scifi")

	b.addCoreChassis(lay, false)
	b.addFourWheelSuspension(lay)
	b.addFourWheels(lay)
	b.addSciFiBodywork(lay)
	b.addSaddleSeat(lay, -lay.L*0.06, lay.L*0.05, lay.L*0.34, lay.W*0.25, lay.seatY)
	b.addHandlebars(lay, true, false)

	// Glowing cyan visor headlamp + side accent strips + rear telemetry bar.
	b.addSciFiVisorLights(lay)

	// Rear modular battery / power-cell pack with cooling fins and roll-cage frame.
	if b.cfg.racks {
		b.addSciFiBatteryPack(lay)
	}
}

// --- Shared chassis, suspension, wheel, and detail builders ---

func (b *mqdbBuilder) addCoreChassis(lay mqdbLayout, sport bool) {
	L, W := lay.L, lay.W
	railX := W * 0.145
	if sport {
		railX = W * 0.125
	}
	yLo := lay.chassisY
	yHi := lay.deckY - 0.05
	zF := lay.frontZ + lay.wheelR*0.35
	zR := lay.rearZ - lay.wheelR*0.25

	// Left and right main longitudinal frame rails (lower + upper).
	for _, side := range []float64{-1, 1} {
		x := side * railX
		mqdbAddTube(b.frame, mqdbVec3{x, yLo, zR}, mqdbVec3{x, yLo, zF}, lay.tubeR, lay.tubeR, 10, true, true)
		mqdbAddTube(b.frame, mqdbVec3{x * 0.92, yHi, zR * 0.92}, mqdbVec3{x * 0.92, yHi, zF * 0.88}, lay.tubeR*0.92, lay.tubeR*0.92, 10, true, true)
		// Vertical/diagonal frame struts.
		for _, z := range []float64{zR * 0.88, -L * 0.08, L * 0.10, zF * 0.82} {
			mqdbAddTube(b.frame, mqdbVec3{x, yLo, z}, mqdbVec3{x * 0.92, yHi, z}, lay.tubeR*0.82, lay.tubeR*0.82, 8, true, true)
		}
	}
	// Crossmembers.
	for _, z := range []float64{zR, -L * 0.12, L * 0.08, zF} {
		mqdbAddTube(b.frame, mqdbVec3{-railX, yLo, z}, mqdbVec3{railX, yLo, z}, lay.tubeR*0.9, lay.tubeR*0.9, 8, true, true)
	}

	// Skid plate under the chassis.
	mqdbAddBox(b.frame, 0, yLo-lay.tubeR*0.9, (zF+zR)*0.5, railX*2.1, 0.018, (zF-zR)*0.86, 0, 0, 0)

	// Central engine block + cylinder head + cooling fins.
	engH := math.Max(0.18, (yHi-yLo)*0.85)
	engY := yLo + engH*0.52
	mqdbAddBox(b.frame, 0, engY, L*0.02, railX*1.75, engH, L*0.24, 0, 0, 0)
	// Metallic cylinder head and crankcase side covers.
	mqdbAddBox(b.metal, 0, engY+engH*0.32, L*0.03, railX*1.35, engH*0.42, L*0.16, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		mqdbAddTube(b.metal,
			mqdbVec3{side * (railX * 0.85), engY - engH*0.12, L * 0.01},
			mqdbVec3{side * (railX * 1.12), engY - engH*0.12, L * 0.01},
			engH*0.28, engH*0.24, 12, true, true)
	}

	// Front and rear differential housings.
	mqdbAddBox(b.frame, 0, lay.wheelR, lay.frontZ, W*0.18, lay.wheelR*0.42, lay.wheelR*0.44, 0, 0, 0)
	mqdbAddBox(b.frame, 0, lay.wheelR, lay.rearZ, W*0.20, lay.wheelR*0.44, lay.wheelR*0.44, 0, 0, 0)
	// Driveshaft linking engine to differentials.
	mqdbAddTube(b.metal, mqdbVec3{0, lay.wheelR, lay.rearZ}, mqdbVec3{0, lay.wheelR, lay.frontZ}, lay.tubeR*0.95, lay.tubeR*0.95, 8, false, false)

	// Footpegs / running boards.
	if !sport {
		for _, side := range []float64{-1, 1} {
			fx := side * (W * 0.28)
			mqdbAddBox(b.frame, fx, yLo+0.025, -L*0.02, W*0.22, 0.024, L*0.28, 0, 0, 0)
			// Textured rubber footpad grip strips.
			mqdbAddBox(b.tire, fx, yLo+0.042, -L*0.02, W*0.17, 0.012, L*0.22, 0, 0, 0)
		}
	}
}

func (b *mqdbBuilder) addFourWheelSuspension(lay mqdbLayout) {
	railX := lay.W * 0.145
	if lay.sportStance {
		railX = lay.W * 0.125
	}
	yLo := lay.chassisY + 0.01
	yHi := lay.deckY - 0.07

	type axleSpec struct {
		z     float64
		track float64
		tireW float64
	}
	axles := [2]axleSpec{
		{z: lay.frontZ, track: lay.trackFront, tireW: lay.tireWFront},
		{z: lay.rearZ, track: lay.trackRear, tireW: lay.tireWRear},
	}

	for _, ax := range axles {
		for _, side := range []float64{-1, 1} {
			hubX := side * (ax.track*0.5 - ax.tireW*0.36)
			hubY := lay.wheelR
			inX := side * railX

			// Lower A-arm (two converging wishbone tubes).
			mqdbAddTube(b.frame, mqdbVec3{inX, yLo, ax.z - 0.08}, mqdbVec3{hubX, hubY - 0.045, ax.z}, lay.tubeR*0.78, lay.tubeR*0.72, 8, true, true)
			mqdbAddTube(b.frame, mqdbVec3{inX, yLo, ax.z + 0.08}, mqdbVec3{hubX, hubY - 0.045, ax.z}, lay.tubeR*0.78, lay.tubeR*0.72, 8, true, true)

			// Upper A-arm.
			mqdbAddTube(b.frame, mqdbVec3{inX, yLo + 0.11, ax.z - 0.065}, mqdbVec3{hubX, hubY + 0.065, ax.z}, lay.tubeR*0.72, lay.tubeR*0.68, 8, true, true)
			mqdbAddTube(b.frame, mqdbVec3{inX, yLo + 0.11, ax.z + 0.065}, mqdbVec3{hubX, hubY + 0.065, ax.z}, lay.tubeR*0.72, lay.tubeR*0.68, 8, true, true)

			// Drive half-shaft (CV axle).
			mqdbAddTube(b.metal, mqdbVec3{side * (lay.W * 0.08), lay.wheelR, ax.z}, mqdbVec3{hubX, hubY, ax.z}, lay.tubeR*0.85, lay.tubeR*0.85, 8, false, false)

			// Shock absorber damper + helical coil spring.
			shockTop := mqdbVec3{side * (railX * 1.15), yHi, ax.z}
			shockBot := mqdbVec3{hubX - side*0.03, hubY - 0.02, ax.z}
			mqdbAddTube(b.frame, shockTop, shockBot, lay.tubeR*0.62, lay.tubeR*0.55, 8, true, true)
			mqdbAddCoilSpring(b.metal, mqdbLerp3(shockTop, shockBot, 0.16), mqdbLerp3(shockTop, shockBot, 0.84), lay.tubeR*1.65, lay.tubeR*0.30, 6, 8)
		}
	}
}

func (b *mqdbBuilder) addFourWheels(lay mqdbLayout) {
	// Front steerable wheels.
	for _, side := range []float64{-1, 1} {
		cx := side * (lay.trackFront * 0.5)
		b.AddWheel(mqdbVec3{cx, lay.wheelR, lay.frontZ}, lay.wheelR, lay.tireWFront, side, b.cfg.steerRad, lay.airlessWheels)
	}
	// Rear drive wheels.
	for _, side := range []float64{-1, 1} {
		cx := side * (lay.trackRear * 0.5)
		b.AddWheel(mqdbVec3{cx, lay.wheelR, lay.rearZ}, lay.wheelR, lay.tireWRear, side, 0.0, lay.airlessWheels)
	}
}

func (b *mqdbBuilder) AddWheel(center mqdbVec3, radius, width, sideSign, steerRad float64, airless bool) {
	segs := b.cfg.segments
	cosS, sinS := math.Cos(steerRad), math.Sin(steerRad)

	// Transform local wheel point (lx along axle, ly up, lz forward) into world space.
	toWorld := func(lx, ly, lz float64) mqdbVec3 {
		wx := lx*cosS + lz*sinS
		wz := -lx*sinS + lz*cosS
		return mqdbVec3{center.x + wx, center.y + ly, center.z + wz}
	}

	halfW := width * 0.5
	rimR := radius * 0.52
	carcassR := radius * 0.945

	if airless {
		// Sci-fi airless mesh wheel: outer tread ring + inner hub + radial flex spokes.
		outerInR := radius * 0.84
		b.addWheelLatheRing(toWorld, segs, []mqdbWheelProf{
			{x: -halfW * 0.92, r: outerInR},
			{x: -halfW, r: carcassR * 0.96},
			{x: -halfW * 0.82, r: carcassR},
			{x: halfW * 0.82, r: carcassR},
			{x: halfW, r: carcassR * 0.96},
			{x: halfW * 0.92, r: outerInR},
			{x: -halfW * 0.92, r: outerInR},
		}, b.tire)

		// Inner metallic drum.
		b.addWheelLatheRing(toWorld, segs, []mqdbWheelProf{
			{x: -halfW * 0.65, r: rimR * 0.35},
			{x: -halfW * 0.65, r: rimR},
			{x: halfW * 0.65, r: rimR},
			{x: halfW * 0.65, r: rimR * 0.35},
		}, b.metal)

		// Curved/angled radial flex ribs connecting rim to outer tread ring.
		ribCount := max(10, segs)
		phase := b.rng.Float64() * 0.2
		for i := 0; i < ribCount; i++ {
			a0 := phase + 2*math.Pi*float64(i)/float64(ribCount)
			a1 := a0 + 0.28
			pIn := toWorld(0, math.Sin(a0)*rimR*0.96, math.Cos(a0)*rimR*0.96)
			pOut := toWorld(0, math.Sin(a1)*outerInR*1.02, math.Cos(a1)*outerInR*1.02)
			mqdbAddTube(b.frame, pIn, pOut, width*0.09, width*0.08, 6, true, true)
			// Cross-brace in opposite direction.
			a2 := a0 - 0.28
			pOut2 := toWorld(0, math.Sin(a2)*outerInR*1.02, math.Cos(a2)*outerInR*1.02)
			mqdbAddTube(b.metal, pIn, pOut2, width*0.05, width*0.05, 6, true, true)
		}
	} else {
		// Balloon knobby off-road tire carcass.
		b.addWheelLatheRing(toWorld, segs, []mqdbWheelProf{
			{x: -halfW * 0.66, r: rimR * 0.96},
			{x: -halfW * 0.96, r: rimR + (carcassR-rimR)*0.32},
			{x: -halfW, r: rimR + (carcassR-rimR)*0.72},
			{x: -halfW * 0.78, r: carcassR},
			{x: 0, r: carcassR * 1.01},
			{x: halfW * 0.78, r: carcassR},
			{x: halfW, r: rimR + (carcassR-rimR)*0.72},
			{x: halfW * 0.96, r: rimR + (carcassR-rimR)*0.32},
			{x: halfW * 0.66, r: rimR * 0.96},
		}, b.tire)

		// Deep-dish alloy rim barrel.
		b.addWheelLatheRing(toWorld, segs, []mqdbWheelProf{
			{x: -halfW * 0.68, r: rimR * 0.20},
			{x: -halfW * 0.68, r: rimR},
			{x: -halfW * 0.22, r: rimR * 0.92},
			{x: halfW * 0.22, r: rimR * 0.92},
			{x: halfW * 0.68, r: rimR},
			{x: halfW * 0.68, r: rimR * 0.20},
		}, b.metal)

		// 5-spoke alloy wheel face on the outboard side.
		spokeX := sideSign * halfW * 0.42
		for i := 0; i < 5; i++ {
			ang := 2 * math.Pi * float64(i) / 5.0
			p0 := toWorld(spokeX, math.Sin(ang)*rimR*0.18, math.Cos(ang)*rimR*0.18)
			p1 := toWorld(spokeX, math.Sin(ang)*rimR*0.92, math.Cos(ang)*rimR*0.92)
			mqdbAddTube(b.metal, p0, p1, rimR*0.12, rimR*0.095, 6, true, true)
		}
	}

	// Central hub cap.
	hubA := toWorld(-sideSign*halfW*0.30, 0, 0)
	hubB := toWorld(sideSign*halfW*0.58, 0, 0)
	mqdbAddTube(b.metal, hubA, hubB, rimR*0.28, rimR*0.22, 10, true, true)

	// Staggered chunky knobby tread lugs around the tire circumference.
	lugCount := max(12, segs)
	lugPhase := b.rng.Float64() * (2 * math.Pi / float64(lugCount))
	lugH := radius - carcassR
	lugLen := (2 * math.Pi * carcassR / float64(lugCount)) * 0.46
	lugW := width * 0.34
	for i := 0; i < lugCount; i++ {
		for row := 0; row < 2; row++ {
			ang := lugPhase + (float64(i)+0.5*float64(row))*2*math.Pi/float64(lugCount)
			xOff := -width*0.23 + float64(row)*width*0.46
			b.addTreadLug(toWorld, xOff, carcassR-0.004, radius, ang, lugW, lugLen)
		}
	}
	_ = lugH
}

type mqdbWheelProf struct {
	x float64
	r float64
}

func (b *mqdbBuilder) addWheelLatheRing(toWorld func(lx, ly, lz float64) mqdbVec3, segs int, prof []mqdbWheelProf, dst *mqdbSubmesh) {
	if len(prof) < 2 || segs < 3 {
		return
	}
	vCoord := make([]float64, len(prof))
	total := 0.0
	for i := 1; i < len(prof); i++ {
		total += math.Hypot(prof[i].x-prof[i-1].x, prof[i].r-prof[i-1].r)
		vCoord[i] = total
	}
	if total < 1e-9 {
		total = 1
	}
	for i := range vCoord {
		vCoord[i] /= total
	}

	for i := 0; i < len(prof)-1; i++ {
		p0, p1 := prof[i], prof[i+1]
		dx := p1.x - p0.x
		dr := p1.r - p0.r
		// Outward normal in (x, r) profile plane; profiles run towards +x.
		nx2, nr2 := -dr, dx
		if nlen := math.Hypot(nx2, nr2); nlen > 1e-9 {
			nx2 /= nlen
			nr2 /= nlen
		} else {
			nx2, nr2 = 0, 1
		}

		ring0 := make([]uint32, segs+1)
		ring1 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			w0 := toWorld(p0.x, st*p0.r, ct*p0.r)
			w1 := toWorld(p1.x, st*p1.r, ct*p1.r)
			// Transform normal direction (difference from origin).
			orig := toWorld(0, 0, 0)
			wn := mqdbSub(toWorld(nx2, st*nr2, ct*nr2), orig)

			ring0[s] = dst.AddVertex(w0.x, w0.y, w0.z, wn.x, wn.y, wn.z, u, vCoord[i])
			ring1[s] = dst.AddVertex(w1.x, w1.y, w1.z, wn.x, wn.y, wn.z, u, vCoord[i+1])
		}
		for s := 0; s < segs; s++ {
			dst.AddTri(ring0[s], ring1[s], ring1[s+1])
			dst.AddTri(ring0[s], ring1[s+1], ring0[s+1])
		}
	}
}

func (b *mqdbBuilder) addTreadLug(toWorld func(lx, ly, lz float64) mqdbVec3, xCenter, rIn, rOut, theta, width, arcLen float64) {
	halfW := width * 0.5
	halfT := (arcLen * 0.5) / math.Max(rIn, 0.05)

	pt := func(lx, r, ang float64) mqdbVec3 {
		return toWorld(lx, math.Sin(ang)*r, math.Cos(ang)*r)
	}
	// 8 corners of curved lug block.
	b00 := pt(xCenter-halfW, rIn, theta-halfT)
	b10 := pt(xCenter+halfW, rIn, theta-halfT)
	b11 := pt(xCenter+halfW, rIn, theta+halfT)
	b01 := pt(xCenter-halfW, rIn, theta+halfT)

	t00 := pt(xCenter-halfW*0.86, rOut, theta-halfT*0.78)
	t10 := pt(xCenter+halfW*0.86, rOut, theta-halfT*0.78)
	t11 := pt(xCenter+halfW*0.86, rOut, theta+halfT*0.78)
	t01 := pt(xCenter-halfW*0.86, rOut, theta+halfT*0.78)

	// Top face (outward).
	b.tire.AddFlatQuad(t01, t00, t10, t11, 1, 0, 0, 1)
	// Four side faces.
	b.tire.AddFlatQuad(t00, b00, b10, t10, 1, 0, 0, 1)
	b.tire.AddFlatQuad(t11, b11, b01, t01, 1, 0, 0, 1)
	b.tire.AddFlatQuad(t01, b01, b00, t00, 1, 0, 0, 1)
	b.tire.AddFlatQuad(t10, b10, b11, t11, 1, 0, 0, 1)
}

// --- Bodywork builders ---

func (b *mqdbBuilder) addUtilityBodywork(lay mqdbLayout) {
	L, W := lay.L, lay.W
	yDeck := lay.deckY
	yBase := lay.chassisY + 0.06

	// Central nose hood / front cowling.
	b.addLoftedHullBody(b.paint, []mqdbSection{
		{z: L * 0.455, yBot: yDeck - 0.10, yTop: yDeck + 0.04, wBot: W * 0.34, wTop: W * 0.40},
		{z: L * 0.34, yBot: yDeck - 0.14, yTop: yDeck + 0.075, wBot: W * 0.44, wTop: W * 0.50},
		{z: L * 0.17, yBot: yBase + 0.05, yTop: lay.seatY + 0.05, wBot: W * 0.34, wTop: W * 0.30},
		{z: L * 0.03, yBot: yBase + 0.04, yTop: lay.seatY - 0.01, wBot: W * 0.30, wTop: W * 0.25},
		{z: -L * 0.20, yBot: yBase + 0.06, yTop: lay.seatY - 0.02, wBot: W * 0.32, wTop: W * 0.28},
		{z: -L * 0.445, yBot: yDeck - 0.09, yTop: yDeck + 0.04, wBot: W * 0.38, wTop: W * 0.46},
	})

	// Wide angular front and rear fenders arching over the tires.
	for _, side := range []float64{-1, 1} {
		// Front fender wing.
		b.addFenderWing(lay, side, lay.frontZ, L*0.26, W*0.47, yDeck+0.045, true)
		// Rear fender wing.
		b.addFenderWing(lay, side, lay.rearZ, L*0.28, W*0.49, yDeck+0.040, false)
		// Side mudguard skirt connecting front and rear fenders.
		mqdbAddBox(b.paint, side*(W*0.33), yBase+0.06, -L*0.01, W*0.18, 0.035, L*0.28, 0, 0, side*0.14)
	}
}

func (b *mqdbBuilder) addSportBodywork(lay mqdbLayout) {
	L, W := lay.L, lay.W
	yDeck := lay.deckY
	yBase := lay.chassisY + 0.05

	// Sleek tapered race nose & sculpted high-shoulder fuel tank.
	b.addLoftedHullBody(b.paint, []mqdbSection{
		{z: L * 0.45, yBot: yDeck - 0.05, yTop: yDeck + 0.015, wBot: W * 0.18, wTop: W * 0.22},
		{z: L * 0.33, yBot: yDeck - 0.10, yTop: yDeck + 0.065, wBot: W * 0.30, wTop: W * 0.36},
		{z: L * 0.14, yBot: yBase + 0.06, yTop: lay.seatY + 0.085, wBot: W * 0.28, wTop: W * 0.24},
		{z: L * 0.01, yBot: yBase + 0.05, yTop: lay.seatY - 0.01, wBot: W * 0.24, wTop: W * 0.20},
		{z: -L * 0.24, yBot: yBase + 0.08, yTop: lay.seatY - 0.02, wBot: W * 0.26, wTop: W * 0.22},
		{z: -L * 0.43, yBot: yDeck - 0.04, yTop: yDeck + 0.03, wBot: W * 0.24, wTop: W * 0.34},
	})

	// Flared swept motocross race fenders.
	for _, side := range []float64{-1, 1} {
		// Angled front race wing.
		mqdbAddBox(b.paint, side*(W*0.32), yDeck+0.035, lay.frontZ-0.02, W*0.30, 0.026, L*0.22, side*0.18, -0.14, side*0.16)
		// Flared rear race fender.
		mqdbAddBox(b.paint, side*(W*0.34), yDeck+0.03, lay.rearZ+0.01, W*0.32, 0.028, L*0.25, -side*0.12, 0.10, side*0.14)
	}
}

func (b *mqdbBuilder) addAmphibiousHull(lay mqdbLayout) {
	L, W := lay.L, lay.W
	yKeel := lay.wheelR * 0.56
	yDeck := lay.deckY + 0.02

	// Watertight chamfered bathtub hull from bow to stern.
	b.addLoftedHullBody(b.paint, []mqdbSection{
		{z: L * 0.47, yBot: yKeel + 0.16, yTop: yDeck + 0.01, wBot: W * 0.46, wTop: W * 0.62},
		{z: L * 0.36, yBot: yKeel, yTop: yDeck + 0.04, wBot: W * 0.52, wTop: W * 0.68},
		{z: L * 0.15, yBot: yKeel, yTop: yDeck + 0.06, wBot: W * 0.54, wTop: W * 0.70},
		{z: -L * 0.06, yBot: yKeel, yTop: yDeck + 0.03, wBot: W * 0.54, wTop: W * 0.70},
		{z: -L * 0.46, yBot: yKeel + 0.05, yTop: yDeck + 0.03, wBot: W * 0.52, wTop: W * 0.68},
	})

	// Wide overhanging wheel arch fenders along both sides covering all 3 axles.
	for _, side := range []float64{-1, 1} {
		mqdbAddBox(b.paint, side*(W*0.40), yDeck+0.035, 0, W*0.22, 0.036, L*0.86, 0, 0, side*0.08)
		// Rubber rub-rail strip along hull side.
		mqdbAddBox(b.tire, side*(W*0.36), yDeck-0.02, 0, 0.028, 0.042, L*0.82, 0, 0, 0)
	}

	// Recessed rear cargo bed floor and side walls.
	bedZ := -L * 0.26
	bedLen := L * 0.34
	mqdbAddBox(b.frame, 0, yDeck+0.038, bedZ, W*0.58, 0.025, bedLen, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		mqdbAddBox(b.paint, side*(W*0.31), yDeck+0.095, bedZ, 0.042, 0.11, bedLen, 0, 0, 0)
	}
	mqdbAddBox(b.paint, 0, yDeck+0.095, bedZ-bedLen*0.5, W*0.64, 0.11, 0.042, 0, 0, 0)
}

func (b *mqdbBuilder) addSciFiBodywork(lay mqdbLayout) {
	L, W := lay.L, lay.W
	yDeck := lay.deckY
	yBase := lay.chassisY + 0.06

	// Angular faceted planetary rover armor cowling.
	b.addLoftedHullBody(b.paint, []mqdbSection{
		{z: L * 0.465, yBot: yDeck - 0.06, yTop: yDeck + 0.025, wBot: W * 0.32, wTop: W * 0.42},
		{z: L * 0.31, yBot: yDeck - 0.12, yTop: yDeck + 0.09, wBot: W * 0.46, wTop: W * 0.52},
		{z: L * 0.14, yBot: yBase + 0.05, yTop: lay.seatY + 0.06, wBot: W * 0.38, wTop: W * 0.32},
		{z: -L * 0.08, yBot: yBase + 0.05, yTop: lay.seatY - 0.02, wBot: W * 0.36, wTop: W * 0.30},
		{z: -L * 0.44, yBot: yDeck - 0.08, yTop: yDeck + 0.05, wBot: W * 0.40, wTop: W * 0.48},
	})

	// Armored angled fender shields over each wheel.
	for _, side := range []float64{-1, 1} {
		mqdbAddBox(b.paint, side*(W*0.36), yDeck+0.055, lay.frontZ, W*0.28, 0.032, L*0.24, side*0.08, -0.06, side*0.14)
		mqdbAddBox(b.paint, side*(W*0.36), yDeck+0.050, lay.rearZ, W*0.28, 0.032, L*0.25, -side*0.06, 0.06, side*0.14)
		// Metallic side armor plates & intake louvers.
		mqdbAddBox(b.metal, side*(W*0.24), yBase+0.13, L*0.04, 0.04, 0.12, L*0.28, 0, 0, side*0.15)
	}
}

func (b *mqdbBuilder) addFenderWing(lay mqdbLayout, side, wheelZ, spanZ, outerX, topY float64, isFront bool) {
	innerX := lay.W * 0.19
	w := outerX - innerX
	cx := side * (innerX + w*0.5)
	thick := 0.032

	// Main horizontal top fender deck.
	mqdbAddBox(b.paint, cx, topY, wheelZ, w, thick, spanZ, 0, 0, side*0.06)

	// Angled outer lip / mud flare.
	lipZ := wheelZ + spanZ*0.48
	pitch := -0.45
	if !isFront {
		lipZ = wheelZ - spanZ*0.48
		pitch = 0.45
	}
	mqdbAddBox(b.paint, cx, topY-0.04, lipZ, w*0.96, thick, spanZ*0.28, 0, pitch, side*0.06)

	// Rubber mudflap trim on outer edge.
	mqdbAddBox(b.tire, side*(outerX+0.008), topY-0.015, wheelZ, 0.024, 0.042, spanZ*0.92, 0, 0, side*0.12)
}

type mqdbSection struct {
	z    float64
	yBot float64
	yTop float64
	wBot float64
	wTop float64
}

func (b *mqdbBuilder) addLoftedHullBody(dst *mqdbSubmesh, secs []mqdbSection) {
	if len(secs) < 2 {
		return
	}
	rings := make([][]mqdbVec3, len(secs))
	for i, s := range secs {
		hb := s.wBot * 0.5
		ht := s.wTop * 0.5
		ym := (s.yBot + s.yTop) * 0.5
		wm := math.Max(hb, ht) * 1.04
		// 6-point symmetric hexagonal cross-section (CCW looking toward +Z).
		rings[i] = []mqdbVec3{
			{-hb, s.yBot, s.z},
			{hb, s.yBot, s.z},
			{wm, ym, s.z},
			{ht, s.yTop, s.z},
			{-ht, s.yTop, s.z},
			{-wm, ym, s.z},
		}
	}
	mqdbAddLoft(dst, rings, true, true, true)
}

func (b *mqdbBuilder) addSaddleSeat(lay mqdbLayout, zMid, zFrontOff, seatLen, seatW, seatY float64) {
	zF := zMid + seatLen*0.5 + zFrontOff
	zR := zMid - seatLen*0.5
	h := math.Max(0.085, lay.H*0.085)

	// Sculpted 4-station contoured saddle seat.
	secs := []mqdbSection{
		{z: zF, yBot: seatY - h*0.6, yTop: seatY + h*0.35, wBot: seatW * 0.72, wTop: seatW * 0.56},
		{z: zMid + seatLen*0.12, yBot: seatY - h*0.7, yTop: seatY + h*0.12, wBot: seatW * 0.92, wTop: seatW * 0.80},
		{z: zMid - seatLen*0.18, yBot: seatY - h*0.65, yTop: seatY + h*0.26, wBot: seatW * 1.04, wTop: seatW * 0.94},
		{z: zR, yBot: seatY - h*0.5, yTop: seatY + h*0.42, wBot: seatW * 0.92, wTop: seatW * 0.78},
	}
	b.addLoftedHullBody(b.seat, secs)
}

func (b *mqdbBuilder) addHandlebars(lay mqdbLayout, handguards bool, crossPad bool) {
	pivot := mqdbVec3{0, lay.deckY + 0.02, lay.steerBaseZ}
	top := mqdbVec3{0, lay.handleY - 0.025, lay.handleZ}
	cosS, sinS := math.Cos(b.cfg.steerRad), math.Sin(b.cfg.steerRad)

	// Rotate point around steering pivot (Y axis).
	rotSteer := func(p mqdbVec3) mqdbVec3 {
		dx := p.x - pivot.x
		dz := p.z - pivot.z
		return mqdbVec3{
			x: pivot.x + dx*cosS + dz*sinS,
			y: p.y,
			z: pivot.z - dx*sinS + dz*cosS,
		}
	}

	// Steering column stem.
	stemBot := mqdbVec3{0, lay.chassisY + 0.08, lay.steerBaseZ + 0.03}
	mqdbAddTube(b.frame, stemBot, rotSteer(top), lay.tubeR*1.05, lay.tubeR*0.95, 10, true, true)

	// Handlebar clamp & digital instrument dash pod.
	dashPos := rotSteer(mqdbVec3{0, top.y + 0.025, top.z + 0.04})
	mqdbAddBox(b.frame, dashPos.x, dashPos.y, dashPos.z, lay.W*0.15, 0.048, 0.075, b.cfg.steerRad, -0.35, 0)
	// Instrument screen glow (small emissive display).
	scrPos := rotSteer(mqdbVec3{0, top.y + 0.042, top.z + 0.032})
	mqdbAddBox(b.light, scrPos.x, scrPos.y, scrPos.z, lay.W*0.10, 0.012, 0.042, b.cfg.steerRad, -0.35, 0)

	// Swept tubular handlebar left and right.
	barHalfW := lay.W * 0.34
	barR := lay.tubeR * 0.72
	for _, side := range []float64{-1, 1} {
		p0 := rotSteer(mqdbVec3{0, top.y, top.z})
		p1 := rotSteer(mqdbVec3{side * barHalfW * 0.35, top.y + 0.04, top.z + 0.01})
		p2 := rotSteer(mqdbVec3{side * barHalfW * 0.72, top.y + 0.05, top.z - 0.035})
		p3 := rotSteer(mqdbVec3{side * barHalfW, top.y + 0.042, top.z - 0.075})

		mqdbAddPipePath(b.frame, []mqdbVec3{p0, p1, p2}, barR, 8, true)
		// Rubber handgrip on outer segment.
		mqdbAddTube(b.tire, p2, p3, barR*1.45, barR*1.42, 10, true, true)

		// Brake / clutch lever ahead of grip.
		levA := rotSteer(mqdbVec3{side * barHalfW * 0.74, top.y + 0.035, top.z - 0.01})
		levB := rotSteer(mqdbVec3{side * barHalfW * 0.96, top.y + 0.030, top.z - 0.025})
		mqdbAddTube(b.metal, levA, levB, barR*0.42, barR*0.35, 6, true, true)

		// Handguards for utility/military/amphibious/scifi.
		if handguards {
			hgPos := rotSteer(mqdbVec3{side * barHalfW * 0.88, top.y + 0.045, top.z + 0.018})
			mqdbAddBox(b.paint, hgPos.x, hgPos.y, hgPos.z, barHalfW*0.32, 0.068, 0.026, b.cfg.steerRad-side*0.22, 0, 0)
		}
	}

	if crossPad {
		cL := rotSteer(mqdbVec3{-barHalfW * 0.34, top.y + 0.042, top.z + 0.01})
		cR := rotSteer(mqdbVec3{barHalfW * 0.34, top.y + 0.042, top.z + 0.01})
		mqdbAddTube(b.seat, cL, cR, barR*1.6, barR*1.6, 8, true, true)
	}
}

func (b *mqdbBuilder) addExhaust(lay mqdbLayout, side float64) {
	x := side * (lay.W * 0.16)
	p0 := mqdbVec3{x * 0.7, lay.chassisY + 0.14, lay.L * 0.02}
	p1 := mqdbVec3{x, lay.chassisY + 0.16, -lay.L * 0.14}
	p2 := mqdbVec3{x * 1.15, lay.deckY - 0.08, -lay.L * 0.28}
	p3 := mqdbVec3{x * 1.15, lay.deckY - 0.07, -lay.L * 0.44}
	mqdbAddPipePath(b.metal, []mqdbVec3{p0, p1, p2}, lay.tubeR*1.15, 8, true)
	// Rear muffler canister + chrome tailpipe tip.
	mqdbAddTube(b.frame, p2, p3, lay.tubeR*2.4, lay.tubeR*2.4, 12, true, true)
	p4 := mqdbVec3{p3.x, p3.y, p3.z - 0.045}
	mqdbAddTube(b.metal, p3, p4, lay.tubeR*1.15, lay.tubeR*1.05, 10, true, true)
}

func (b *mqdbBuilder) addBullBarWithWinch(lay mqdbLayout) {
	zFront := lay.L * 0.485
	wHalf := lay.W * 0.32
	yLo := lay.chassisY + 0.05
	yHi := lay.deckY + 0.02
	r := lay.tubeR * 1.05

	// Main tubular hoop.
	mqdbAddPipePath(b.frame, []mqdbVec3{
		{-wHalf * 0.72, yLo, zFront - 0.06},
		{-wHalf, yLo + 0.05, zFront},
		{-wHalf * 0.88, yHi, zFront - 0.02},
		{wHalf * 0.88, yHi, zFront - 0.02},
		{wHalf, yLo + 0.05, zFront},
		{wHalf * 0.72, yLo, zFront - 0.06},
	}, r, 8, true)
	// Lower horizontal bar.
	mqdbAddTube(b.frame, mqdbVec3{-wHalf, yLo + 0.05, zFront}, mqdbVec3{wHalf, yLo + 0.05, zFront}, r, r, 8, true, true)
	// Vertical stanchions.
	for _, side := range []float64{-1, 1} {
		mqdbAddTube(b.frame, mqdbVec3{side * wHalf * 0.38, yLo + 0.05, zFront}, mqdbVec3{side * wHalf * 0.38, yHi, zFront - 0.02}, r*0.85, r*0.85, 8, true, true)
	}

	// Winch drum & fairlead roller centered behind lower bar.
	mqdbAddTube(b.metal, mqdbVec3{-0.075, yLo + 0.08, zFront - 0.04}, mqdbVec3{0.075, yLo + 0.08, zFront - 0.04}, 0.042, 0.042, 12, true, true)
	mqdbAddBox(b.frame, 0, yLo+0.08, zFront+0.008, 0.13, 0.052, 0.024, 0, 0, 0)
}

func (b *mqdbBuilder) addBrushGuard(lay mqdbLayout) {
	b.addBullBarWithWinch(lay)
	// Extra heavy vertical grille bars and upper headlight guard hoop.
	zFront := lay.L * 0.485
	wHalf := lay.W * 0.34
	yLo := lay.chassisY + 0.10
	yHi := lay.deckY + 0.065
	r := lay.tubeR * 0.78
	for i := -2; i <= 2; i++ {
		x := float64(i) * (wHalf * 0.36)
		mqdbAddTube(b.frame, mqdbVec3{x, yLo, zFront}, mqdbVec3{x, yHi, zFront - 0.02}, r, r, 6, true, true)
	}
	mqdbAddTube(b.frame, mqdbVec3{-wHalf * 0.85, yHi, zFront - 0.02}, mqdbVec3{wHalf * 0.85, yHi, zFront - 0.02}, r*1.1, r*1.1, 8, true, true)
}

func (b *mqdbBuilder) addSportBumper(lay mqdbLayout) {
	zFront := lay.L * 0.47
	wHalf := lay.W * 0.22
	yLo := lay.chassisY + 0.04
	yHi := lay.deckY - 0.03
	r := lay.tubeR * 0.95
	mqdbAddPipePath(b.metal, []mqdbVec3{
		{-wHalf * 0.6, yLo, zFront - 0.07},
		{-wHalf, yLo + 0.04, zFront},
		{-wHalf * 0.7, yHi, zFront - 0.01},
		{wHalf * 0.7, yHi, zFront - 0.01},
		{wHalf, yLo + 0.04, zFront},
		{wHalf * 0.6, yLo, zFront - 0.07},
	}, r, 8, true)
	mqdbAddTube(b.metal, mqdbVec3{-wHalf * 0.82, (yLo + yHi) * 0.5, zFront}, mqdbVec3{wHalf * 0.82, (yLo + yHi) * 0.5, zFront}, r*0.85, r*0.85, 8, true, true)
}

func (b *mqdbBuilder) addNerfBars(lay mqdbLayout) {
	y := lay.chassisY + 0.02
	zF := lay.L * 0.14
	zR := -lay.L * 0.16
	r := lay.tubeR * 0.85
	for _, side := range []float64{-1, 1} {
		xIn := side * (lay.W * 0.14)
		xOut := side * (lay.W * 0.36)
		mqdbAddPipePath(b.metal, []mqdbVec3{
			{xIn, y, zF},
			{xOut, y, zF * 0.85},
			{xOut, y, zR * 0.85},
			{xIn, y, zR},
		}, r, 8, true)
		// Footpeg bar.
		mqdbAddTube(b.frame, mqdbVec3{xIn, y + 0.01, -lay.L * 0.03}, mqdbVec3{xOut * 0.94, y + 0.01, -lay.L * 0.03}, r*1.1, r*1.1, 8, true, true)
		// Heel guard webbing straps.
		mqdbAddBox(b.tire, side*(lay.W*0.26), y, -lay.L*0.02, lay.W*0.18, 0.010, lay.L*0.18, 0, 0, 0)
	}
}

func (b *mqdbBuilder) addSportGrabBar(lay mqdbLayout) {
	zA := -lay.L * 0.36
	zB := -lay.L * 0.48
	wHalf := lay.W * 0.16
	y := lay.deckY + 0.025
	r := lay.tubeR * 0.82
	mqdbAddPipePath(b.metal, []mqdbVec3{
		{-wHalf, y - 0.02, zA},
		{-wHalf * 0.85, y + 0.02, zB},
		{wHalf * 0.85, y + 0.02, zB},
		{wHalf, y - 0.02, zA},
	}, r, 8, true)
}

func (b *mqdbBuilder) addCargoRack(zMin, zMax, yTop, width, r float64, isFront bool) {
	hw := width * 0.5
	// Perimeter tubular rectangle.
	corners := []mqdbVec3{
		{-hw, yTop, zMin},
		{hw, yTop, zMin},
		{hw, yTop, zMax},
		{-hw, yTop, zMax},
		{-hw, yTop, zMin},
	}
	mqdbAddPipePath(b.frame, corners, r, 8, false)

	// Crossbars across the rack deck.
	bars := 4
	for i := 1; i < bars; i++ {
		t := float64(i) / float64(bars)
		z := zMin + (zMax-zMin)*t
		mqdbAddTube(b.frame, mqdbVec3{-hw, yTop, z}, mqdbVec3{hw, yTop, z}, r*0.78, r*0.78, 6, false, false)
	}
	// Support legs down to fenders.
	legH := 0.055
	for _, sx := range []float64{-hw * 0.85, hw * 0.85} {
		for _, sz := range []float64{zMin + 0.04, zMax - 0.04} {
			mqdbAddTube(b.frame, mqdbVec3{sx, yTop, sz}, mqdbVec3{sx, yTop - legH, sz}, r*0.85, r*0.85, 6, true, true)
		}
	}
	// Raised guard lip at the outer edge.
	lipZ := zMax
	if !isFront {
		lipZ = zMin
	}
	mqdbAddPipePath(b.frame, []mqdbVec3{
		{-hw, yTop, lipZ},
		{-hw * 0.92, yTop + 0.055, lipZ},
		{hw * 0.92, yTop + 0.055, lipZ},
		{hw, yTop, lipZ},
	}, r*0.85, 6, true)
}

func (b *mqdbBuilder) addAmmoCrate(lay mqdbLayout) {
	yBase := lay.deckY + 0.095
	zMid := -lay.L * 0.32
	crateW := lay.W * 0.38
	crateH := math.Max(0.16, lay.H*0.16)
	crateL := lay.L * 0.21

	// Olive military ammo crate on left-center of rear rack.
	cx := -lay.W * 0.12
	mqdbAddBox(b.paint, cx, yBase+crateH*0.5, zMid, crateW, crateH, crateL, 0, 0, 0)
	// Lid overhang & metal latches.
	mqdbAddBox(b.frame, cx, yBase+crateH+0.012, zMid, crateW*1.04, 0.026, crateL*1.04, 0, 0, 0)
	// Tie-down leather/webbing straps.
	mqdbAddBox(b.seat, cx-crateW*0.26, yBase+crateH*0.52, zMid, 0.028, crateH*1.08, crateL*1.06, 0, 0, 0)
	mqdbAddBox(b.seat, cx+crateW*0.26, yBase+crateH*0.52, zMid, 0.028, crateH*1.08, crateL*1.06, 0, 0, 0)

	// Tactical jerrycan beside the ammo crate.
	jx := lay.W * 0.22
	mqdbAddBox(b.frame, jx, yBase+crateH*0.58, zMid, lay.W*0.14, crateH*1.16, crateL*0.78, 0, 0, 0)
	mqdbAddTube(b.metal, mqdbVec3{jx, yBase + crateH*1.16, zMid + 0.03}, mqdbVec3{jx, yBase + crateH*1.28, zMid + 0.03}, 0.018, 0.018, 8, true, true)
}

func (b *mqdbBuilder) addWhipAntenna(lay mqdbLayout) {
	baseX := -lay.W * 0.34
	baseZ := -lay.L * 0.42
	baseY := lay.deckY + 0.04
	topY := math.Max(lay.H*1.08, baseY+0.48)
	// Spring mount base.
	mqdbAddTube(b.metal, mqdbVec3{baseX, baseY, baseZ}, mqdbVec3{baseX, baseY + 0.06, baseZ}, 0.018, 0.014, 8, true, true)
	// Slightly swept whip rod.
	mqdbAddPipePath(b.frame, []mqdbVec3{
		{baseX, baseY + 0.06, baseZ},
		{baseX - 0.01, (baseY + topY) * 0.55, baseZ - 0.03},
		{baseX - 0.02, topY, baseZ - 0.08},
	}, 0.0055, 6, true)
}

func (b *mqdbBuilder) addCargoBedRails(lay mqdbLayout) {
	bedZ := -lay.L * 0.26
	bedLen := lay.L * 0.34
	yTop := lay.deckY + 0.21
	hw := lay.W * 0.31
	r := lay.tubeR * 0.80
	for _, side := range []float64{-1, 1} {
		x := side * hw
		mqdbAddTube(b.frame, mqdbVec3{x, yTop, bedZ - bedLen*0.48}, mqdbVec3{x, yTop, bedZ + bedLen*0.48}, r, r, 8, true, true)
		for _, dz := range []float64{-bedLen * 0.45, 0, bedLen * 0.45} {
			mqdbAddTube(b.frame, mqdbVec3{x, lay.deckY + 0.14, bedZ + dz}, mqdbVec3{x, yTop, bedZ + dz}, r*0.85, r*0.85, 6, true, true)
		}
	}
	mqdbAddTube(b.frame, mqdbVec3{-hw, yTop, bedZ - bedLen*0.48}, mqdbVec3{hw, yTop, bedZ - bedLen*0.48}, r, r, 8, true, true)
}

func (b *mqdbBuilder) addSnorkel(lay mqdbLayout) {
	x := lay.W * 0.28
	z := lay.L * 0.16
	y0 := lay.deckY + 0.02
	y1 := lay.handleY - 0.02
	r := lay.tubeR * 1.35
	mqdbAddPipePath(b.frame, []mqdbVec3{
		{x, y0, z},
		{x + 0.02, y1, z - 0.02},
		{x + 0.02, y1 + 0.03, z - 0.08},
	}, r, 8, true)
}

func (b *mqdbBuilder) addSciFiBatteryPack(lay mqdbLayout) {
	yBase := lay.deckY + 0.045
	zMid := -lay.L * 0.30
	packW := lay.W * 0.48
	packH := math.Max(0.16, lay.H*0.15)
	packL := lay.L * 0.26

	// Armored power-cell housing.
	mqdbAddBox(b.frame, 0, yBase+packH*0.5, zMid, packW, packH, packL, 0, 0, 0)
	// Metallic cooling fins on top.
	for i := -2; i <= 2; i++ {
		fx := float64(i) * (packW * 0.17)
		mqdbAddBox(b.metal, fx, yBase+packH+0.014, zMid, 0.018, 0.028, packL*0.84, 0, 0, 0)
	}
	// Glowing power status core strip on back of battery pack.
	mqdbAddBox(b.light, 0, yBase+packH*0.55, zMid-packL*0.51, packW*0.64, 0.024, 0.014, 0, 0, 0)

	// Protective tubular roll-cage frame around battery pack.
	r := lay.tubeR * 0.85
	hw := packW * 0.58
	for _, side := range []float64{-1, 1} {
		mqdbAddPipePath(b.metal, []mqdbVec3{
			{side * hw, yBase, zMid + packL*0.55},
			{side * hw, yBase + packH + 0.045, zMid + packL*0.42},
			{side * hw, yBase + packH + 0.045, zMid - packL*0.42},
			{side * hw, yBase, zMid - packL*0.55},
		}, r, 8, true)
	}
	mqdbAddTube(b.metal, mqdbVec3{-hw, yBase + packH + 0.045, zMid - packL*0.42}, mqdbVec3{hw, yBase + packH + 0.045, zMid - packL*0.42}, r, r, 8, true, true)
}

func (b *mqdbBuilder) addTwinHeadlights(lay mqdbLayout, zPos, yPos, xOff, w, h float64) {
	for _, side := range []float64{-1, 1} {
		x := side * xOff
		// Housing bezel.
		mqdbAddBox(b.frame, x, yPos, zPos-0.012, w*1.18, h*1.20, 0.042, side*0.14, 0, 0)
		// Emissive lens.
		mqdbAddBox(b.light, x, yPos, zPos+0.010, w, h, 0.016, side*0.14, 0, 0)
	}
}

func (b *mqdbBuilder) addBlackoutLights(lay mqdbLayout) {
	zPos := lay.L * 0.455
	yPos := lay.deckY + 0.025
	xOff := lay.W * 0.21
	for _, side := range []float64{-1, 1} {
		x := side * xOff
		// Hooded blackout shroud.
		mqdbAddBox(b.frame, x, yPos, zPos-0.008, 0.078, 0.056, 0.055, 0, 0, 0)
		// Narrow hooded light slit.
		mqdbAddBox(b.light, x, yPos-0.008, zPos+0.022, 0.054, 0.014, 0.012, 0, 0, 0)
	}
}

func (b *mqdbBuilder) addSciFiVisorLights(lay mqdbLayout) {
	zFront := lay.L * 0.465
	yPos := lay.deckY + 0.015
	visorW := lay.W * 0.44
	// Visor bezel + full-width glowing cyan visor bar.
	mqdbAddBox(b.frame, 0, yPos, zFront-0.010, visorW*1.08, 0.054, 0.036, 0, 0, 0)
	mqdbAddBox(b.light, 0, yPos, zFront+0.010, visorW, 0.030, 0.016, 0, 0, 0)
	// Rear telemetry light bar.
	mqdbAddBox(b.frame, 0, lay.deckY-0.01, -lay.L*0.445, lay.W*0.36, 0.042, 0.026, 0, 0, 0)
	mqdbAddBox(b.light, 0, lay.deckY-0.01, -lay.L*0.458, lay.W*0.32, 0.020, 0.014, 0, 0, 0)
}

func (b *mqdbBuilder) addRearTaillight(lay mqdbLayout, zPos, yPos, w, h float64) {
	mqdbAddBox(b.frame, 0, yPos, zPos+0.010, w*1.12, h*1.25, 0.032, 0, 0, 0)
	mqdbAddBox(b.light, 0, yPos, zPos-0.008, w, h, 0.014, 0, 0, 0)
}

func (b *mqdbBuilder) addRearHitch(lay mqdbLayout) {
	z := lay.rearZ - lay.wheelR*0.42
	y := lay.chassisY + 0.01
	mqdbAddBox(b.frame, 0, y, z, 0.06, 0.05, 0.12, 0, 0, 0)
	mqdbAddTube(b.metal, mqdbVec3{0, y + 0.02, z - 0.04}, mqdbVec3{0, y + 0.075, z - 0.04}, 0.018, 0.022, 10, true, true)
}

// --- Geometry primitives ---

type mqdbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mqdbSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mqdbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mqdbSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mqdbSubmesh) AddFlatQuad(p0, p1, p2, p3 mqdbVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mqdbTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	i0 := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	i1 := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	i2 := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	i3 := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

type mqdbVec3 struct {
	x, y, z float64
}

func mqdbAdd(a, b mqdbVec3) mqdbVec3 { return mqdbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mqdbSub(a, b mqdbVec3) mqdbVec3 { return mqdbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mqdbScale(a mqdbVec3, s float64) mqdbVec3 { return mqdbVec3{a.x * s, a.y * s, a.z * s} }

func mqdbLerp3(a, b mqdbVec3, t float64) mqdbVec3 {
	return mqdbVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mqdbCross(a, b mqdbVec3) mqdbVec3 {
	return mqdbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mqdbUnit(a mqdbVec3) mqdbVec3 {
	nx, ny, nz := mqdbNormalize3(a.x, a.y, a.z)
	return mqdbVec3{nx, ny, nz}
}

func mqdbOrthoBasis(axis mqdbVec3) (mqdbVec3, mqdbVec3, mqdbVec3) {
	w := mqdbUnit(axis)
	ref := mqdbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mqdbVec3{1, 0, 0}
	}
	u := mqdbUnit(mqdbCross(ref, w))
	v := mqdbUnit(mqdbCross(w, u))
	return u, v, w
}

func mqdbRotateEuler(p mqdbVec3, yaw, pitch, roll float64) mqdbVec3 {
	// Roll (Z), Pitch (X), Yaw (Y).
	if roll != 0 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		p = mqdbVec3{p.x*cr - p.y*sr, p.x*sr + p.y*cr, p.z}
	}
	if pitch != 0 {
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		p = mqdbVec3{p.x, p.y*cp - p.z*sp, p.y*sp + p.z*cp}
	}
	if yaw != 0 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		p = mqdbVec3{p.x*cy + p.z*sy, p.y, -p.x*sy + p.z*cy}
	}
	return p
}

func mqdbAddBox(m *mqdbSubmesh, cx, cy, cz, sx, sy, sz, yaw, pitch, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := mqdbVec3{cx, cy, cz}
	corner := func(x, y, z float64) mqdbVec3 {
		return mqdbAdd(c, mqdbRotateEuler(mqdbVec3{x, y, z}, yaw, pitch, roll))
	}

	p000 := corner(-hx, -hy, -hz)
	p100 := corner(hx, -hy, -hz)
	p110 := corner(hx, hy, -hz)
	p010 := corner(-hx, hy, -hz)
	p001 := corner(-hx, -hy, hz)
	p101 := corner(hx, -hy, hz)
	p111 := corner(hx, hy, hz)
	p011 := corner(-hx, hy, hz)

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func mqdbAddTube(m *mqdbSubmesh, a, b mqdbVec3, rA, rB float64, segs int, capA, capB bool) {
	axis := mqdbSub(b, a)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || segs < 3 {
		return
	}
	u, v, w := mqdbOrthoBasis(axis)
	slope := (rA - rB) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		uf := float64(s) / float64(segs)
		theta := uf * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mqdbAdd(mqdbScale(u, ct), mqdbScale(v, st))
		n := mqdbUnit(mqdbAdd(radDir, mqdbScale(w, slope)))

		pA := mqdbAdd(a, mqdbScale(radDir, rA))
		pB := mqdbAdd(b, mqdbScale(radDir, rB))
		ringA[s] = m.AddVertex(pA.x, pA.y, pA.z, n.x, n.y, n.z, uf, 0)
		ringB[s] = m.AddVertex(pB.x, pB.y, pB.z, n.x, n.y, n.z, uf, 1)
	}
	for s := 0; s < segs; s++ {
		m.AddTri(ringA[s], ringB[s+1], ringB[s])
		m.AddTri(ringA[s], ringA[s+1], ringB[s+1])
	}

	if capA && rA > 1e-8 {
		n := mqdbScale(w, -1)
		cIdx := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mqdbAdd(a, mqdbAdd(mqdbScale(u, ct*rA), mqdbScale(v, st*rA)))
			capRing[s] = m.AddVertex(p.x, p.y, p.z, n.x, n.y, n.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(cIdx, capRing[s+1], capRing[s])
		}
	}
	if capB && rB > 1e-8 {
		n := w
		cIdx := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mqdbAdd(b, mqdbAdd(mqdbScale(u, ct*rB), mqdbScale(v, st*rB)))
			capRing[s] = m.AddVertex(p.x, p.y, p.z, n.x, n.y, n.z, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(cIdx, capRing[s], capRing[s+1])
		}
	}
}

func mqdbAddPipePath(m *mqdbSubmesh, pts []mqdbVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		cA := capEnds && i == 0
		cB := capEnds && i == len(pts)-2
		mqdbAddTube(m, pts[i], pts[i+1], radius, radius, segs, cA, cB)
	}
}

func mqdbAddCoilSpring(m *mqdbSubmesh, a, b mqdbVec3, outerR, wireR float64, coils, segsPerCoil int) {
	axis := mqdbSub(b, a)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 || coils < 1 || segsPerCoil < 4 {
		return
	}
	u, v, _ := mqdbOrthoBasis(axis)
	totalSteps := coils * segsPerCoil
	pts := make([]mqdbVec3, totalSteps+1)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := t * float64(coils) * 2 * math.Pi
		base := mqdbLerp3(a, b, t)
		off := mqdbAdd(mqdbScale(u, math.Cos(ang)*outerR), mqdbScale(v, math.Sin(ang)*outerR))
		pts[i] = mqdbAdd(base, off)
	}
	mqdbAddPipePath(m, pts, wireR, 5, true)
}

func mqdbAddLoft(m *mqdbSubmesh, rings [][]mqdbVec3, closedRing, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nPts := len(rings[0])
	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		v0 := float64(i) / float64(len(rings)-1)
		v1 := float64(i+1) / float64(len(rings)-1)
		limit := nPts - 1
		if closedRing {
			limit = nPts
		}
		for j := 0; j < limit; j++ {
			jn := (j + 1) % nPts
			u0 := float64(j) / float64(nPts)
			u1 := float64(j+1) / float64(nPts)
			m.AddFlatQuad(r0[j], r1[j], r1[jn], r0[jn], u0, v0, u1, v1)
		}
	}

	capRing := func(ring []mqdbVec3, flip bool) {
		var c mqdbVec3
		for _, p := range ring {
			c = mqdbAdd(c, p)
		}
		c = mqdbScale(c, 1.0/float64(len(ring)))
		for j := 0; j < len(ring); j++ {
			jn := (j + 1) % len(ring)
			pA, pB := ring[j], ring[jn]
			if flip {
				pA, pB = pB, pA
			}
			nx, ny, nz := mqdbTriNormal(c.x, c.y, c.z, pA.x, pA.y, pA.z, pB.x, pB.y, pB.z)
			iC := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 0.5, 0.5)
			iA := m.AddVertex(pA.x, pA.y, pA.z, nx, ny, nz, 1, 0)
			iB := m.AddVertex(pB.x, pB.y, pB.z, nx, ny, nz, 1, 1)
			m.AddTri(iC, iA, iB)
		}
	}
	if capStart {
		capRing(rings[0], false)
	}
	if capEnd {
		capRing(rings[len(rings)-1], true)
	}
}

// --- Math, color, RNG, and file I/O helpers ---

func mqdbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mqdbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mqdbNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mqdbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mqdbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mqdbParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := mqdbSRGBToLinear(float64((val>>16)&0xff) / 255.0)
	g := mqdbSRGBToLinear(float64((val>>8)&0xff) / 255.0)
	b := mqdbSRGBToLinear(float64(val&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mqdbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mqdbRNG struct {
	state uint64
}

func mqdbNewRNG(seed int64) *mqdbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mqdbRNG{state: s}
}

func (r *mqdbRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mqdbRNG) Float64() float64 {
	return float64(r.Uint64()>>11) / (1 << 53)
}

func mqdbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshquadbike-*.tmp")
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
