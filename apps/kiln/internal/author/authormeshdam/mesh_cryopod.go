package authormeshdam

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
	mcrypPresetStasis     = "stasis"
	mcrypPresetHypersleep = "hypersleep"
	mcrypPresetMedtank    = "medtank"
	mcrypPresetSpecimen   = "specimen"
	mcrypPresetCapsule    = "capsule"

	mcrypDefaultPreset       = mcrypPresetStasis
	mcrypDefaultRadius       = 0.55
	mcrypDefaultHeight       = 2.35
	mcrypDefaultLength       = 2.20
	mcrypDefaultLidOpen      = 0.0
	mcrypDefaultPipeCount    = 4
	mcrypDefaultSegments     = 24
	mcrypDefaultSeed         = int64(1)
	mcrypDefaultChassisColor = "#4a5562"
	mcrypDefaultGlassColor   = "#8cd4e8"
	mcrypDefaultFluidColor   = "#2be4ff"
	mcrypDefaultAccentColor  = "#f0a824"

	mcrypMinPipeCount = 0
	mcrypMaxPipeCount = 12
	mcrypMinSegments  = 8
	mcrypMaxSegments  = 64
)

// MeshCryopodOptions configures BuildMeshCryopod and WriteMeshCryopodGLB.
type MeshCryopodOptions struct {
	Preset       string  `json:"preset,omitempty"`
	Radius       float64 `json:"radius,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Length       float64 `json:"length,omitempty"`
	LidOpen      float64 `json:"lidOpen,omitempty"`
	PipeCount    int     `json:"pipeCount,omitempty"`
	Segments     int     `json:"segments,omitempty"`
	Seed         int64   `json:"seed,omitempty"`
	ChassisColor string  `json:"chassisColor,omitempty"`
	GlassColor   string  `json:"glassColor,omitempty"`
	FluidColor   string  `json:"fluidColor,omitempty"`
	AccentColor  string  `json:"accentColor,omitempty"`
}

// DefaultMeshCryopodOptions returns the default sci-fi cryopod generator options.
func DefaultMeshCryopodOptions() MeshCryopodOptions {
	return MeshCryopodOptions{
		Preset:       mcrypDefaultPreset,
		Radius:       mcrypDefaultRadius,
		Height:       mcrypDefaultHeight,
		Length:       mcrypDefaultLength,
		LidOpen:      mcrypDefaultLidOpen,
		PipeCount:    mcrypDefaultPipeCount,
		Segments:     mcrypDefaultSegments,
		Seed:         mcrypDefaultSeed,
		ChassisColor: mcrypDefaultChassisColor,
		GlassColor:   mcrypDefaultGlassColor,
		FluidColor:   mcrypDefaultFluidColor,
		AccentColor:  mcrypDefaultAccentColor,
	}
}

// MeshCryopodReport summarizes a BuildMeshCryopod or WriteMeshCryopodGLB run.
type MeshCryopodReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"style"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Length    float64    `json:"length"`
	LidOpen   float64    `json:"lidOpen"`
	PipeCount int        `json:"pipeCount"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrypNormalizedOpts struct {
	preset       string
	radius       float64
	height       float64
	length       float64
	lidOpen      float64
	pipeCount    int
	segments     int
	seed         int64
	chassisColor [3]float64
	glassColor   [3]float64
	fluidColor   [3]float64
	accentColor  [3]float64
}

func mcrypNormalizeOptions(opts MeshCryopodOptions) (mcrypNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrypDefaultPreset
	}
	switch preset {
	case mcrypPresetStasis, mcrypPresetHypersleep, mcrypPresetMedtank, mcrypPresetSpecimen, mcrypPresetCapsule:
	default:
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: unsupported style %q (want stasis, hypersleep, medtank, specimen, or capsule)", opts.Preset)
	}

	if !mcrypIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mcrypIsFinite(opts.Height) || opts.Height <= 0 {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: height must be finite and > 0, got %v", opts.Height)
	}
	if !mcrypIsFinite(opts.Length) || opts.Length <= 0 {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: length must be finite and > 0, got %v", opts.Length)
	}
	if !mcrypIsFinite(opts.LidOpen) || opts.LidOpen < 0 || opts.LidOpen > 1 {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: open must be in [0, 1], got %v", opts.LidOpen)
	}
	if opts.PipeCount < mcrypMinPipeCount || opts.PipeCount > mcrypMaxPipeCount {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: pipe-count must be in [%d, %d], got %d", mcrypMinPipeCount, mcrypMaxPipeCount, opts.PipeCount)
	}
	if opts.Segments < mcrypMinSegments || opts.Segments > mcrypMaxSegments {
		return mcrypNormalizedOpts{}, fmt.Errorf("gen mesh stasis: segments must be in [%d, %d], got %d", mcrypMinSegments, mcrypMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = def
		}
		rgb, err := mcrypParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	chassisColor, err := parseOrDefault(opts.ChassisColor, mcrypDefaultChassisColor, "chassis-color")
	if err != nil {
		return mcrypNormalizedOpts{}, err
	}
	glassColor, err := parseOrDefault(opts.GlassColor, mcrypDefaultGlassColor, "glass-color")
	if err != nil {
		return mcrypNormalizedOpts{}, err
	}
	fluidColor, err := parseOrDefault(opts.FluidColor, mcrypDefaultFluidColor, "fluid-color")
	if err != nil {
		return mcrypNormalizedOpts{}, err
	}
	accentColor, err := parseOrDefault(opts.AccentColor, mcrypDefaultAccentColor, "accent-color")
	if err != nil {
		return mcrypNormalizedOpts{}, err
	}

	return mcrypNormalizedOpts{
		preset:       preset,
		radius:       opts.Radius,
		height:       opts.Height,
		length:       opts.Length,
		lidOpen:      opts.LidOpen,
		pipeCount:    opts.PipeCount,
		segments:     opts.Segments,
		seed:         opts.Seed,
		chassisColor: chassisColor,
		glassColor:   glassColor,
		fluidColor:   fluidColor,
		accentColor:  accentColor,
	}, nil
}

type mcrypBuckets struct {
	chassis  *mcrypSubmesh
	glass    *mcrypSubmesh
	fluid    *mcrypSubmesh
	hardware *mcrypSubmesh
	accent   *mcrypSubmesh
}

// BuildMeshCryopod constructs a deterministic procedural sci-fi cryopod, stasis tube,
// hypersleep chamber, medical regeneration tank, specimen vat, or drop-pod cryo-capsule.
func BuildMeshCryopod(opts MeshCryopodOptions) (*scenemodel.Built, MeshCryopodReport, error) {
	cfg, err := mcrypNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCryopodReport{}, err
	}

	b := mcrypBuckets{
		chassis:  &mcrypSubmesh{},
		glass:    &mcrypSubmesh{},
		fluid:    &mcrypSubmesh{},
		hardware: &mcrypSubmesh{},
		accent:   &mcrypSubmesh{},
	}
	rng := mcrypNewRNG(cfg.seed)

	switch cfg.preset {
	case mcrypPresetStasis:
		mcrypBuildStasis(cfg, rng, b)
	case mcrypPresetHypersleep:
		mcrypBuildHypersleep(cfg, rng, b)
	case mcrypPresetMedtank:
		mcrypBuildMedtank(cfg, rng, b)
	case mcrypPresetSpecimen:
		mcrypBuildSpecimen(cfg, rng, b)
	case mcrypPresetCapsule:
		mcrypBuildCapsule(cfg, rng, b)
	}

	// Tune PBR material response per preset.
	chassisRough := float32(0.36)
	chassisMetal := float32(0.68)
	glassAlpha := float32(0.38)
	glassRough := float32(0.18)
	fluidAlpha := float32(0.88)
	fluidEmissiveScale := float32(1.75)
	accentEmissiveScale := float32(0.35)

	switch cfg.preset {
	case mcrypPresetStasis:
		// Frosted cryo-glass with strong interior glow.
		glassRough = 0.26
		glassAlpha = 0.44
	case mcrypPresetHypersleep:
		// Sleek spacecraft alloy with clear glossy canopy.
		chassisRough = 0.30
		chassisMetal = 0.74
		glassRough = 0.10
		glassAlpha = 0.34
		fluidEmissiveScale = 1.55
	case mcrypPresetMedtank:
		// Clean biomedical lab enamel and luminous healing fluid.
		chassisRough = 0.28
		chassisMetal = 0.56
		glassRough = 0.08
		glassAlpha = 0.30
		fluidAlpha = 0.90
		fluidEmissiveScale = 1.95
	case mcrypPresetSpecimen:
		// Heavy industrial containment cage and intense bio-core.
		chassisRough = 0.44
		chassisMetal = 0.72
		glassRough = 0.16
		glassAlpha = 0.36
		fluidEmissiveScale = 2.10
		accentEmissiveScale = 0.25
	case mcrypPresetCapsule:
		// Rugged heat-shielded drop-pod armor.
		chassisRough = 0.48
		chassisMetal = 0.76
		glassRough = 0.14
		glassAlpha = 0.42
		fluidEmissiveScale = 1.85
	}

	type mcrypMatSpec struct {
		sub *mcrypSubmesh
		mat scenemodel.Material
	}

	specs := []mcrypMatSpec{
		{
			sub: b.chassis,
			mat: scenemodel.Material{
				Name: "cryopod_chassis",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chassisColor[0]),
					Y: float32(cfg.chassisColor[1]),
					Z: float32(cfg.chassisColor[2]),
					W: 1.0,
				},
				Roughness: chassisRough,
				Metallic:  chassisMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name: "cryopod_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: glassAlpha,
				},
				Roughness:   glassRough,
				Metallic:    0.06,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.fluid,
			mat: scenemodel.Material{
				Name: "cryopod_fluid",
				BaseColor: math3d.Vec4{
					X: float32(cfg.fluidColor[0]),
					Y: float32(cfg.fluidColor[1]),
					Z: float32(cfg.fluidColor[2]),
					W: fluidAlpha,
				},
				Roughness: 0.14,
				Metallic:  0.04,
				AlphaMode: render3d.AlphaBlend,
				Emissive: math3d.Vec3{
					X: float32(cfg.fluidColor[0]) * fluidEmissiveScale,
					Y: float32(cfg.fluidColor[1]) * fluidEmissiveScale,
					Z: float32(cfg.fluidColor[2]) * fluidEmissiveScale,
				},
			},
		},
		{
			sub: b.hardware,
			mat: scenemodel.Material{
				Name: "cryopod_hardware",
				BaseColor: math3d.Vec4{
					X: 0.022,
					Y: 0.026,
					Z: 0.032,
					W: 1.0,
				},
				Roughness: 0.72,
				Metallic:  0.26,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name: "cryopod_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: 0.36,
				Metallic:  0.34,
				AlphaMode: render3d.AlphaOpaque,
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * accentEmissiveScale,
					Y: float32(cfg.accentColor[1]) * accentEmissiveScale,
					Z: float32(cfg.accentColor[2]) * accentEmissiveScale,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cryopod")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCryopodReport{}, fmt.Errorf("gen mesh stasis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cryopod": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cryopod",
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

	rep := MeshCryopodReport{
		Preset:    cfg.preset,
		Radius:    cfg.radius,
		Height:    cfg.height,
		Length:    cfg.length,
		LidOpen:   cfg.lidOpen,
		PipeCount: cfg.pipeCount,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcrypCleanVec3(bMin),
		BoundsMax: mcrypCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCryopodGLB generates a procedural sci-fi cryopod prop and writes it atomically to outPath.
func WriteMeshCryopodGLB(outPath string, opts MeshCryopodOptions) (MeshCryopodReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCryopodReport{}, errors.New("gen mesh stasis: output path is required")
	}

	built, rep, err := BuildMeshCryopod(opts)
	if err != nil {
		return MeshCryopodReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCryopodReport{}, fmt.Errorf("gen mesh stasis: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCryopodReport{}, fmt.Errorf("gen mesh stasis: mkdir: %w", err)
	}
	if err := mcrypWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCryopodReport{}, fmt.Errorf("gen mesh stasis: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// mcrypBuildStasis builds a vertical cylindrical frosted-glass stasis tube with armored
// top/bottom bulkhead caps, side coolant hoses, pressure gauge console, and interior pedestal glow.
func mcrypBuildStasis(cfg mcrypNormalizedOpts, rng *mcrypRNG, b mcrypBuckets) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	baseTopY := 0.175 * H
	topCapY := 0.825 * H
	glassR := R * 0.78

	// Armored bottom bulkhead pedestal (grounded at Y = 0).
	baseProfile := []mcrypProfilePt{
		{y: 0.000 * H, r: R * 1.06},
		{y: 0.045 * H, r: R * 1.06},
		{y: 0.072 * H, r: R * 0.96},
		{y: 0.125 * H, r: R * 0.94},
		{y: 0.155 * H, r: R * 0.88},
		{y: baseTopY, r: R * 0.82},
	}
	mcrypAddLathe(b.chassis, baseProfile, segs, 0, 2*math.Pi, true, true)

	// Floor anchor clamp pads around base skirt.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		cx := math.Cos(ang) * R * 1.04
		cz := math.Sin(ang) * R * 1.04
		mcrypAddBoxRotY(b.hardware, mcrypVec3{cx, 0.025 * H, cz}, R*0.24, 0.05*H, R*0.18, -ang)
	}

	// Glowing interior pedestal emitter disc and cryo-mist inner column.
	mcrypAddCylinderOriented(b.fluid,
		mcrypVec3{0, baseTopY - 0.005*H, 0},
		mcrypVec3{0, baseTopY + 0.022*H, 0},
		glassR*0.86, glassR*0.82, segs, 0, false, false, true)
	mcrypAddTorusOriented(b.fluid, mcrypVec3{0, baseTopY + 0.024*H, 0}, mcrypVec3{0, 1, 0}, glassR*0.76, R*0.024, segs, 8)
	// Subtle glowing inner cryo-column.
	mcrypAddCylinderOriented(b.fluid,
		mcrypVec3{0, baseTopY + 0.02*H, 0},
		mcrypVec3{0, topCapY - 0.03*H, 0},
		glassR*0.26, glassR*0.22, mcrypMaxInt(10, segs/2), 0, false, false, true)

	// Frosted cylindrical stasis glass tube: fixed rear 240° arc + openable front 120° shroud.
	// Rear static glass shell (from +150° to +390° around Y, leaving front +Z window).
	rearStart := math.Pi * 5.0 / 6.0
	rearEnd := math.Pi * 13.0 / 6.0
	glassProfile := []mcrypProfilePt{
		{y: baseTopY, r: glassR},
		{y: topCapY, r: glassR},
	}
	mcrypAddLathe(b.glass, glassProfile, mcrypMaxInt(8, segs*2/3), rearStart, rearEnd, false, false)

	// Front glass door arc (around +Z, angle +30°..+150°), swings open around right hinge when lidOpen > 0.
	doorStart := math.Pi / 6.0
	doorEnd := math.Pi * 5.0 / 6.0
	doorAngle := cfg.lidOpen * 1.15
	doorPivot := mcrypVec3{glassR * math.Cos(doorStart), 0, glassR * math.Sin(doorStart)}
	mcrypAddArcDoor(b.glass, baseTopY, topCapY, glassR, doorStart, doorEnd, mcrypMaxInt(6, segs/3), doorPivot, doorAngle)
	// Vertical latch handle on the front glass door.
	handleAng := doorEnd - 0.10
	handleLocal := mcrypVec3{(glassR + R*0.03) * math.Cos(handleAng), 0.50 * H, (glassR + R*0.03) * math.Sin(handleAng)}
	handlePos := mcrypRotateAroundPivotY(handleLocal, doorPivot, doorAngle)
	mcrypAddBoxRotY(b.hardware, handlePos, R*0.05, 0.22*H, R*0.06, -(handleAng + doorAngle))

	// Armored top bulkhead cap reaching exact Y = H.
	topProfile := []mcrypProfilePt{
		{y: topCapY, r: R * 0.84},
		{y: 0.855 * H, r: R * 0.94},
		{y: 0.915 * H, r: R * 0.94},
		{y: 0.955 * H, r: R * 0.78},
		{y: 0.985 * H, r: R * 0.52},
		{y: 1.000 * H, r: R * 0.44},
	}
	mcrypAddLathe(b.chassis, topProfile, segs, 0, 2*math.Pi, true, true)

	// Accent collar rings on top and bottom bulkheads.
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, baseTopY - 0.015*H, 0}, mcrypVec3{0, 1, 0}, R*0.89, R*0.022, segs, 8)
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, topCapY + 0.025*H, 0}, mcrypVec3{0, 1, 0}, R*0.95, R*0.022, segs, 8)

	// Twin rear/side structural spine ribs.
	for _, ang := range []float64{math.Pi * 5.0 / 6.0, math.Pi * 3.0 / 2.0, math.Pi / 6.0} {
		rx := math.Cos(ang) * R * 0.86
		rz := math.Sin(ang) * R * 0.86
		mcrypAddBoxRotY(b.chassis, mcrypVec3{rx, 0.50 * H, rz}, R*0.10, topCapY-baseTopY+0.04*H, R*0.12, -ang)
	}

	// Side coolant hoses sweeping from upper bulkhead to lower intake ports.
	if cfg.pipeCount > 0 {
		pipeSegs := mcrypClampInt(segs/3, 6, 12)
		for i := 0; i < cfg.pipeCount; i++ {
			// Distribute hoses around rear/sides, keeping front viewport clear.
			t := 0.5
			if cfg.pipeCount > 1 {
				t = float64(i) / float64(cfg.pipeCount-1)
			}
			ang := math.Pi*0.78 + t*math.Pi*1.44
			jitter := (rng.Float64() - 0.5) * 0.06
			ang += jitter
			c, s := math.Cos(ang), math.Sin(ang)
			outR := R * (1.02 + rng.Float64()*0.10)
			hoseR := R * 0.042

			pts := []mcrypVec3{
				{c * R * 0.84, 0.89 * H, s * R * 0.84},
				{c * outR, 0.84 * H, s * outR},
				{c * (outR + R*0.06), 0.55 * H, s * (outR + R*0.06)},
				{c * outR, 0.22 * H, s * outR},
				{c * R * 0.86, 0.11 * H, s * R * 0.86},
			}
			mcrypAddTubePath(b.hardware, pts, hoseR, pipeSegs, true)
			// Hose clamp collars.
			mcrypAddCylinderOriented(b.chassis, pts[0], pts[1], hoseR*1.45, hoseR*1.35, 8, 0, false, true, true)
			mcrypAddCylinderOriented(b.chassis, pts[3], pts[4], hoseR*1.35, hoseR*1.45, 8, 0, false, true, true)
		}
	}

	// Front-right pressure gauge console pedestal.
	conAng := math.Pi * 0.28
	conDist := R * 1.18
	conX := math.Cos(conAng) * conDist
	conZ := math.Sin(conAng) * conDist
	// Stand column grounded at Y = 0.
	mcrypAddCylinderOriented(b.chassis,
		mcrypVec3{conX, 0, conZ},
		mcrypVec3{conX, 0.44 * H, conZ},
		R*0.10, R*0.075, 10, 0, false, true, true)
	// Angled console housing.
	mcrypAddBoxRotY(b.chassis, mcrypVec3{conX, 0.47 * H, conZ}, R*0.26, 0.14*H, R*0.18, -conAng)
	// Pressure gauge bezel and glowing readout screen.
	faceX := conX + math.Cos(conAng)*R*0.095
	faceZ := conZ + math.Sin(conAng)*R*0.095
	mcrypAddBoxRotY(b.accent, mcrypVec3{faceX, 0.48 * H, faceZ}, R*0.03, 0.10*H, R*0.14, -conAng)
	mcrypAddBoxRotY(b.fluid, mcrypVec3{faceX + math.Cos(conAng)*R*0.012, 0.48 * H, faceZ + math.Sin(conAng)*R*0.012}, R*0.02, 0.075*H, R*0.11, -conAng)
}

// mcrypBuildHypersleep builds a horizontal reclined space-ship hypersleep sarcophagus with
// hinged translucent canopy lid, cushioned interior bed, and side biometric display.
func mcrypBuildHypersleep(cfg mcrypNormalizedOpts, rng *mcrypRNG, b mcrypBuckets) {
	R := cfg.radius
	L := cfg.length
	// Horizontal sarcophagus scales height proportionally so default Height=2.35 yields a sleek ~1.13m tall berth.
	baseH := cfg.height * 0.48
	hullTopY := baseH * 0.52
	halfL := L * 0.5

	// Floor support skids (grounded at Y = 0).
	for _, sx := range []float64{-R * 0.72, R * 0.72} {
		mcrypAddBox(b.hardware, mcrypVec3{sx, baseH * 0.045, 0}, R*0.22, baseH*0.09, L*0.84)
	}
	// Cross-member struts between skids.
	for _, sz := range []float64{-halfL * 0.62, 0, halfL * 0.62} {
		mcrypAddBox(b.chassis, mcrypVec3{0, baseH * 0.09, sz}, R*1.58, baseH*0.08, L*0.08)
	}

	// Armored lower sarcophagus tub (outer walls + floor + beveled bow/stern bulkheads).
	tubFloorY := baseH * 0.14
	tubThick := R * 0.16
	// Tub bottom plate.
	mcrypAddBox(b.chassis, mcrypVec3{0, tubFloorY + baseH*0.06, 0}, R*1.92, baseH*0.12, L*0.92)
	// Left & right armored side walls.
	wallH := hullTopY - (tubFloorY + baseH*0.10)
	wallMidY := tubFloorY + baseH*0.10 + wallH*0.5
	for _, sign := range []float64{-1, 1} {
		mcrypAddBox(b.chassis, mcrypVec3{sign * (R*0.96 - tubThick*0.5), wallMidY, 0}, tubThick, wallH, L*0.92)
		// Exterior armor bolster ribs along sides.
		for _, rz := range []float64{-halfL * 0.55, -halfL * 0.18, halfL * 0.18, halfL * 0.55} {
			mcrypAddBox(b.chassis, mcrypVec3{sign * (R * 1.00), wallMidY, rz}, R*0.09, wallH*0.88, L*0.06)
		}
		// Side accent trim strip.
		mcrypAddBox(b.accent, mcrypVec3{sign * (R * 0.99), tubFloorY + baseH*0.18, 0}, R*0.04, baseH*0.05, L*0.84)
	}
	// Head (-Z) and foot (+Z) armored end bulkheads.
	mcrypAddBox(b.chassis, mcrypVec3{0, wallMidY, -halfL*0.92 + tubThick*0.5}, R*1.92, wallH, tubThick*1.2)
	mcrypAddBox(b.chassis, mcrypVec3{0, wallMidY, halfL*0.92 - tubThick*0.5}, R*1.80, wallH, tubThick*1.2)
	// Tapered nose/tail bumpers reaching full L.
	mcrypAddBox(b.chassis, mcrypVec3{0, tubFloorY + baseH*0.14, -halfL * 0.96}, R*1.48, baseH*0.24, L*0.08)
	mcrypAddBox(b.chassis, mcrypVec3{0, tubFloorY + baseH*0.14, halfL * 0.96}, R*1.38, baseH*0.24, L*0.08)

	// Cushioned interior bed (recessed inside tub) with segmented mattress & headrest pillow.
	bedY := tubFloorY + baseH*0.16
	bedW := R * 1.48
	for i := 0; i < 4; i++ {
		segZ := -halfL*0.36 + float64(i)*L*0.17
		mcrypAddBox(b.hardware, mcrypVec3{0, bedY, segZ}, bedW, baseH*0.09, L*0.15)
	}
	// Contoured headrest pillow at -Z end.
	mcrypAddBox(b.hardware, mcrypVec3{0, bedY + baseH*0.07, -halfL * 0.68}, bedW*0.72, baseH*0.11, L*0.16)
	// Interior emissive cryo-bed rim light strips.
	for _, sign := range []float64{-1, 1} {
		mcrypAddBox(b.fluid, mcrypVec3{sign * (R * 0.77), hullTopY - baseH*0.04, 0}, R*0.04, baseH*0.035, L*0.76)
	}

	// Hinged translucent curved canopy lid (hinges on -X edge, rotates open by lidOpen * 72°).
	hingePivot := mcrypVec3{-R * 0.92, hullTopY, 0}
	openAngle := cfg.lidOpen * 1.25
	canopyR := R * 0.92
	canopyH := baseH * 0.48
	canopyLen := L * 0.86
	archSegs := mcrypMaxInt(8, cfg.segments/2)

	// Translucent glass arch shell.
	mcrypAddHingedCanopy(b.glass, canopyR, canopyH, canopyLen, hullTopY, archSegs, hingePivot, openAngle)
	// Armored canopy frame ribs (head, mid, foot) & front latch handle.
	for _, rz := range []float64{-canopyLen * 0.48, 0, canopyLen * 0.48} {
		mcrypAddHingedArchRib(b.chassis, canopyR*1.02, canopyH*1.02, L*0.05, hullTopY, rz, archSegs, hingePivot, openAngle)
	}
	// Hinge knuckles along -X side.
	for _, hz := range []float64{-canopyLen * 0.34, canopyLen * 0.34} {
		mcrypAddCylinderOriented(b.hardware,
			mcrypVec3{-R * 0.94, hullTopY, hz - L*0.05},
			mcrypVec3{-R * 0.94, hullTopY, hz + L*0.05},
			R*0.055, R*0.055, 8, 0, false, true, true)
	}

	// Side biometric display console on +X flank.
	dispX := R * 1.10
	dispZ := -halfL * 0.25
	mcrypAddBox(b.chassis, mcrypVec3{dispX, hullTopY * 0.72, dispZ}, R*0.18, baseH*0.26, L*0.24)
	mcrypAddBox(b.accent, mcrypVec3{dispX + R*0.09, hullTopY * 0.72, dispZ}, R*0.03, baseH*0.20, L*0.20)
	mcrypAddBox(b.fluid, mcrypVec3{dispX + R*0.105, hullTopY * 0.74, dispZ}, R*0.02, baseH*0.14, L*0.16)

	// Coolant hoses connecting rear (-Z) bulkhead to floor couplings.
	if cfg.pipeCount > 0 {
		pipeSegs := mcrypClampInt(cfg.segments/3, 6, 10)
		for i := 0; i < cfg.pipeCount; i++ {
			t := 0.5
			if cfg.pipeCount > 1 {
				t = float64(i) / float64(cfg.pipeCount-1)
			}
			px := (t - 0.5) * R * 1.30
			sag := (0.04 + rng.Float64()*0.05) * baseH
			pts := []mcrypVec3{
				{px, hullTopY * 0.85, -halfL * 0.92},
				{px, hullTopY * 0.62, -halfL * 1.06},
				{px, baseH*0.16 + sag, -halfL * 1.04},
				{px, baseH * 0.06, -halfL * 0.90},
			}
			mcrypAddTubePath(b.hardware, pts, R*0.036, pipeSegs, true)
		}
	}
}

// mcrypBuildMedtank builds a biomedical cloning/healing fluid cylinder with upper neural
// cable bundle, bubbling fluid sheen, and twin support pylons.
func mcrypBuildMedtank(cfg mcrypNormalizedOpts, rng *mcrypRNG, b mcrypBuckets) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	baseTopY := 0.16 * H
	liftOffset := cfg.lidOpen * 0.08 * H
	tankTopY := 0.80 * H
	glassR := R * 0.76
	fluidR := R * 0.69

	// Stepped clinical base plinth (grounded at Y = 0).
	baseProfile := []mcrypProfilePt{
		{y: 0.000 * H, r: R * 1.08},
		{y: 0.040 * H, r: R * 1.08},
		{y: 0.065 * H, r: R * 0.96},
		{y: 0.125 * H, r: R * 0.92},
		{y: baseTopY, r: R * 0.82},
	}
	mcrypAddLathe(b.chassis, baseProfile, segs, 0, 2*math.Pi, true, true)
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, 0.125 * H, 0}, mcrypVec3{0, 1, 0}, R*0.93, R*0.022, segs, 8)

	// Clear cylindrical glass containment tank.
	glassProfile := []mcrypProfilePt{
		{y: baseTopY, r: glassR},
		{y: tankTopY, r: glassR},
	}
	mcrypAddLathe(b.glass, glassProfile, segs, 0, 2*math.Pi, false, false)

	// Glowing biomedical healing fluid column with meniscus ring and rising procedural bubbles.
	fluidTopY := tankTopY - 0.05*H
	mcrypAddCylinderOriented(b.fluid,
		mcrypVec3{0, baseTopY + 0.01*H, 0},
		mcrypVec3{0, fluidTopY, 0},
		fluidR, fluidR, segs, 0, false, false, true)
	// Meniscus sheen ring at top of liquid.
	mcrypAddTorusOriented(b.fluid, mcrypVec3{0, fluidTopY, 0}, mcrypVec3{0, 1, 0}, fluidR*0.92, R*0.028, segs, 8)

	// Rising bubbles inside fluid column (seeded deterministically).
	bubbleCount := 14
	for i := 0; i < bubbleCount; i++ {
		ang := rng.Float64() * 2.0 * math.Pi
		rad := fluidR * (0.25 + rng.Float64()*0.62)
		by := baseTopY + 0.04*H + rng.Float64()*(fluidTopY-baseTopY-0.08*H)
		br := R * (0.022 + rng.Float64()*0.036)
		mcrypAddSphere(b.glass, mcrypVec3{math.Cos(ang) * rad, by, math.Sin(ang) * rad}, br, 8, 6)
	}

	// Twin structural support pylons (-X and +X) rising from base to upper yoke.
	for _, sign := range []float64{-1, 1} {
		px := sign * R * 0.96
		// Main pylon column.
		mcrypAddBox(b.chassis, mcrypVec3{px, 0.48 * H, 0}, R*0.20, 0.82*H, R*0.24)
		// Base foot gusset.
		mcrypAddBox(b.chassis, mcrypVec3{sign * R * 1.04, 0.08 * H, 0}, R*0.24, 0.16*H, R*0.30)
		// Upper and lower clamping rings gripping the glass cylinder.
		for _, cy := range []float64{baseTopY + 0.04*H, tankTopY - 0.04*H} {
			mcrypAddBox(b.hardware, mcrypVec3{sign * R * 0.86, cy, 0}, R*0.18, 0.05*H, R*0.26)
		}
		// Vertical biometric status bar along outer pylon face.
		mcrypAddBox(b.accent, mcrypVec3{sign * R * 1.07, 0.50 * H, 0}, R*0.03, 0.42*H, R*0.07)
	}

	// Upper injector canopy dome (lifts slightly when lidOpen > 0, keeping cap <= H when closed).
	capBaseY := tankTopY + liftOffset
	capTopY := H + liftOffset
	topProfile := []mcrypProfilePt{
		{y: capBaseY, r: R * 0.86},
		{y: capBaseY + 0.05*H, r: R * 0.96},
		{y: capBaseY + 0.10*H, r: R * 0.92},
		{y: capBaseY + 0.15*H, r: R * 0.62},
		{y: capTopY, r: R * 0.34},
	}
	mcrypAddLathe(b.chassis, topProfile, segs, 0, 2*math.Pi, true, true)
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, capBaseY + 0.05*H, 0}, mcrypVec3{0, 1, 0}, R*0.97, R*0.022, segs, 8)

	// Upper neural cable bundle arching from the top injector hub into the twin pylons and rear manifold.
	if cfg.pipeCount > 0 {
		cableSegs := mcrypClampInt(segs/3, 6, 10)
		for i := 0; i < cfg.pipeCount; i++ {
			t := float64(i) / float64(mcrypMaxInt(1, cfg.pipeCount))
			ang := t*2.0*math.Pi + (rng.Float64()-0.5)*0.15
			c, s := math.Cos(ang), math.Sin(ang)
			cableR := R * 0.034
			midR := R * (0.85 + rng.Float64()*0.20)
			// Arch gracefully from crown down to side collar / pylon junction.
			pts := []mcrypVec3{
				{c * R * 0.24, capTopY - 0.02*H, s * R * 0.24},
				{c * R * 0.62, capTopY - 0.01*H + 0.03*H*rng.Float64(), s * R * 0.62},
				{c * midR, capBaseY - 0.04*H, s * midR},
				{c * R * 0.92, tankTopY - 0.16*H, s * R * 0.92},
			}
			mcrypAddTubePath(b.hardware, pts, cableR, cableSegs, true)
		}
	}
}

// mcrypBuildSpecimen builds a tall alien containment vat with hexagonal rib cage frame,
// hazard caution base, and suspended glowing bio-core.
func mcrypBuildSpecimen(cfg mcrypNormalizedOpts, rng *mcrypRNG, b mcrypBuckets) {
	R := cfg.radius
	H := cfg.height
	hexSides := 6

	baseTopY := 0.20 * H
	vatTopY := 0.82 * H
	liftOffset := cfg.lidOpen * 0.08 * H

	// Heavy hexagonal hazard caution base (grounded at Y = 0).
	baseProfile := []mcrypProfilePt{
		{y: 0.000 * H, r: R * 1.12},
		{y: 0.055 * H, r: R * 1.12},
		{y: 0.095 * H, r: R * 0.98},
		{y: 0.165 * H, r: R * 0.94},
		{y: baseTopY, r: R * 0.84},
	}
	mcrypAddLathe(b.chassis, baseProfile, hexSides, 0, 2*math.Pi, true, true)

	// Alternating hazard caution plates around the 6 base faces.
	for i := 0; i < hexSides; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(hexSides)
		dist := R * 0.92
		mcrypAddBoxRotY(b.accent, mcrypVec3{math.Cos(ang) * dist, 0.125 * H, math.Sin(ang) * dist}, R*0.05, 0.065*H, R*0.54, -ang)
		// Lower dark rubber bumper strip.
		mcrypAddBoxRotY(b.hardware, mcrypVec3{math.Cos(ang) * R * 1.02, 0.03 * H, math.Sin(ang) * R * 1.02}, R*0.06, 0.04*H, R*0.60, -ang)
	}

	// Hexagonal tinted glass containment vat.
	vatProfile := []mcrypProfilePt{
		{y: baseTopY, r: R * 0.74},
		{y: vatTopY, r: R * 0.74},
	}
	mcrypAddLathe(b.glass, vatProfile, hexSides, 0, 2*math.Pi, false, false)

	// Hexagonal exterior rib cage frame: 6 vertical corner ribs + 3 horizontal hex collar rings.
	for i := 0; i < hexSides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(hexSides)
		rx := math.Cos(ang) * R * 0.82
		rz := math.Sin(ang) * R * 0.82
		mcrypAddCylinderOriented(b.chassis,
			mcrypVec3{rx, baseTopY - 0.02*H, rz},
			mcrypVec3{rx, vatTopY + 0.02*H, rz},
			R*0.055, R*0.055, 6, ang, true, true, true)
	}
	for _, ry := range []float64{0.36 * H, 0.52 * H, 0.68 * H} {
		mcrypAddTorusOriented(b.chassis, mcrypVec3{0, ry, 0}, mcrypVec3{0, 1, 0}, R*0.84, R*0.032, hexSides, 6)
	}

	// Upper hexagonal containment crown (lifts when lidOpen > 0).
	capBaseY := vatTopY + liftOffset
	capTopY := H + liftOffset
	topProfile := []mcrypProfilePt{
		{y: capBaseY, r: R * 0.88},
		{y: capBaseY + 0.05*H, r: R * 0.96},
		{y: capBaseY + 0.11*H, r: R * 0.84},
		{y: capBaseY + 0.15*H, r: R * 0.56},
		{y: capTopY, r: R * 0.42},
	}
	mcrypAddLathe(b.chassis, topProfile, hexSides, 0, 2*math.Pi, true, true)
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, capBaseY + 0.05*H, 0}, mcrypVec3{0, 1, 0}, R*0.97, R*0.024, hexSides, 6)

	// Suspended glowing bio-core at mid-height with orbital plasma rings and containment tethers.
	coreY := 0.51 * H
	coreR := R * 0.30
	mcrypAddSphere(b.fluid, mcrypVec3{0, coreY, 0}, coreR, mcrypMaxInt(12, cfg.segments/2), 10)
	// Organic bio-lobes protruding deterministically from the bio-core.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.Float64()*0.35
		elev := (rng.Float64() - 0.5) * 0.8
		lx := math.Cos(ang) * math.Cos(elev) * coreR * 0.82
		ly := coreY + math.Sin(elev)*coreR*0.82
		lz := math.Sin(ang) * math.Cos(elev) * coreR * 0.82
		mcrypAddSphere(b.fluid, mcrypVec3{lx, ly, lz}, coreR*(0.36+rng.Float64()*0.18), 10, 8)
	}
	// Glowing plasma containment rings around the bio-core.
	mcrypAddTorusOriented(b.fluid, mcrypVec3{0, coreY, 0}, mcrypVec3{0.35, 1.0, 0.2}, coreR*1.45, R*0.022, cfg.segments, 8)
	mcrypAddTorusOriented(b.fluid, mcrypVec3{0, coreY, 0}, mcrypVec3{-0.35, 1.0, -0.25}, coreR*1.32, R*0.018, cfg.segments, 8)

	// Upper & lower mechanical containment tether stalks holding the bio-core.
	mcrypAddCylinderOriented(b.hardware, mcrypVec3{0, baseTopY, 0}, mcrypVec3{0, coreY - coreR*0.8, 0}, R*0.06, R*0.035, 8, 0, false, true, true)
	mcrypAddCylinderOriented(b.hardware, mcrypVec3{0, coreY + coreR*0.8, 0}, mcrypVec3{0, vatTopY, 0}, R*0.035, R*0.06, 8, 0, false, true, true)

	// External bio-containment conduits.
	if cfg.pipeCount > 0 {
		pipeSegs := mcrypClampInt(cfg.segments/3, 6, 10)
		for i := 0; i < cfg.pipeCount; i++ {
			ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(cfg.pipeCount)
			c, s := math.Cos(ang), math.Sin(ang)
			outR := R * (0.98 + rng.Float64()*0.08)
			pts := []mcrypVec3{
				{c * R * 0.86, capBaseY + 0.04*H, s * R * 0.86},
				{c * outR, vatTopY - 0.02*H, s * outR},
				{c * outR, baseTopY + 0.04*H, s * outR},
				{c * R * 0.88, 0.12 * H, s * R * 0.88},
			}
			mcrypAddTubePath(b.hardware, pts, R*0.034, pipeSegs, true)
		}
	}
}

// mcrypBuildCapsule builds a rugged drop-pod cryo-berth with beveled armored shell,
// locking clamps, thruster vents, and viewport slit.
func mcrypBuildCapsule(cfg mcrypNormalizedOpts, rng *mcrypRNG, b mcrypBuckets) {
	R := cfg.radius
	H := cfg.height
	octSides := 8

	// Beveled octagonal armored drop-pod shell (grounded at Y = 0, heat-shielded nose cone at Y = H).
	shellProfile := []mcrypProfilePt{
		{y: 0.000 * H, r: R * 1.05},
		{y: 0.060 * H, r: R * 1.08},
		{y: 0.140 * H, r: R * 0.98},
		{y: 0.240 * H, r: R * 1.02},
		{y: 0.680 * H, r: R * 0.96},
		{y: 0.800 * H, r: R * 0.82},
		{y: 0.900 * H, r: R * 0.58},
		{y: 0.965 * H, r: R * 0.32},
		{y: 1.000 * H, r: R * 0.18},
	}
	mcrypAddLathe(b.chassis, shellProfile, octSides, math.Pi/8.0, 2*math.Pi+math.Pi/8.0, true, true)

	// Exterior vertical armor ribs around the drop-pod hull (excluding front hatch face +Z).
	for i := 0; i < octSides; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		// Skip the two corners directly straddling +Z front hatch.
		if math.Sin(ang) > 0.85 {
			continue
		}
		rx := math.Cos(ang) * R * 0.98
		rz := math.Sin(ang) * R * 0.98
		mcrypAddBoxRotY(b.chassis, mcrypVec3{rx, 0.46 * H, rz}, R*0.11, 0.56*H, R*0.14, -ang)
	}

	// Tactical accent warning bands & nose beacon collar.
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, 0.79 * H, 0}, mcrypVec3{0, 1, 0}, R*0.84, R*0.028, octSides, 6)
	mcrypAddTorusOriented(b.accent, mcrypVec3{0, 0.15 * H, 0}, mcrypVec3{0, 1, 0}, R*0.99, R*0.025, octSides, 6)

	// Recessed interior cryo-berth glow behind the front (+Z) hatch.
	mcrypAddBox(b.fluid, mcrypVec3{0, 0.49 * H, R * 0.86}, R*0.62, 0.44*H, R*0.10)
	// Interior padded headrest visible when hatch opens.
	mcrypAddBox(b.hardware, mcrypVec3{0, 0.62 * H, R * 0.78}, R*0.42, 0.12*H, R*0.14)

	// Front armored hatch door with recessed horizontal viewport slit; swings open around +X hinge when lidOpen > 0.
	hatchPivot := mcrypVec3{R * 0.46, 0.48 * H, R * 0.95}
	hatchAngle := -cfg.lidOpen * 1.15
	hatchW := R * 0.92
	hatchH := 0.54 * H

	// Lower and upper armored hatch plates framing the viewport slit.
	mcrypAddBoxAroundPivotY(b.chassis, mcrypVec3{0, 0.36 * H, R * 0.96}, hatchW, hatchH*0.52, R*0.12, hatchPivot, hatchAngle)
	mcrypAddBoxAroundPivotY(b.chassis, mcrypVec3{0, 0.67 * H, R * 0.96}, hatchW*0.92, hatchH*0.24, R*0.12, hatchPivot, hatchAngle)
	// Left & right viewport frame pillars.
	for _, sx := range []float64{-hatchW * 0.38, hatchW * 0.38} {
		mcrypAddBoxAroundPivotY(b.chassis, mcrypVec3{sx, 0.555 * H, R * 0.96}, hatchW*0.22, hatchH*0.24, R*0.12, hatchPivot, hatchAngle)
	}
	// Recessed tinted glass viewport slit.
	mcrypAddBoxAroundPivotY(b.glass, mcrypVec3{0, 0.555 * H, R * 0.97}, hatchW*0.58, hatchH*0.20, R*0.05, hatchPivot, hatchAngle)
	// Accent stripe across hatch brow.
	mcrypAddBoxAroundPivotY(b.accent, mcrypVec3{0, 0.72 * H, R * 1.02}, hatchW*0.76, 0.035*H, R*0.03, hatchPivot, hatchAngle)

	// Heavy mechanical locking clamps gripping the hatch perimeter.
	for _, cy := range []float64{0.30 * H, 0.55 * H, 0.70 * H} {
		for _, sx := range []float64{-R * 0.48, R * 0.48} {
			mcrypAddBox(b.hardware, mcrypVec3{sx, cy, R * 0.96}, R*0.14, 0.055*H, R*0.16)
		}
	}

	// Lower retro-thruster vent nozzles around the base skirt (count controlled by PipeCount).
	if cfg.pipeCount > 0 {
		nozzleSegs := mcrypClampInt(cfg.segments/2, 8, 16)
		for i := 0; i < cfg.pipeCount; i++ {
			ang := float64(i)*2.0*math.Pi/float64(cfg.pipeCount) + math.Pi/8.0
			ang += (rng.Float64() - 0.5) * 0.04
			c, s := math.Cos(ang), math.Sin(ang)
			p0 := mcrypVec3{c * R * 0.92, 0.16 * H, s * R * 0.92}
			p1 := mcrypVec3{c * R * 1.18, 0.045 * H, s * R * 1.18}
			// Dark thruster nozzle bell.
			mcrypAddCylinderOriented(b.hardware, p0, p1, R*0.085, R*0.125, nozzleSegs, 0, false, true, true)
			// Accent heat-warning collar around nozzle root.
			pMid := mcrypVec3{c * R * 1.00, 0.125 * H, s * R * 1.00}
			mcrypAddCylinderOriented(b.accent, p0, pMid, R*0.105, R*0.105, nozzleSegs, 0, false, false, true)
		}
	}
}

// --- Geometry accumulation & primitives ---

type mcrypSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrypSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrypNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrypSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mcrypVec3 struct {
	x, y, z float64
}

func mcrypAdd(a, b mcrypVec3) mcrypVec3 { return mcrypVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrypSub(a, b mcrypVec3) mcrypVec3 { return mcrypVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcrypScale(a mcrypVec3, s float64) mcrypVec3 { return mcrypVec3{a.x * s, a.y * s, a.z * s} }

func mcrypDot(a, b mcrypVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mcrypCross(a, b mcrypVec3) mcrypVec3 {
	return mcrypVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrypUnit(a mcrypVec3) mcrypVec3 {
	nx, ny, nz := mcrypNormalize3(a.x, a.y, a.z)
	return mcrypVec3{nx, ny, nz}
}

func mcrypOrthoBasis(axis mcrypVec3) (mcrypVec3, mcrypVec3, mcrypVec3) {
	w := mcrypUnit(axis)
	ref := mcrypVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcrypVec3{1, 0, 0}
	}
	u := mcrypUnit(mcrypCross(ref, w))
	v := mcrypUnit(mcrypCross(w, u))
	return u, v, w
}

func mcrypRotateAroundPivotY(p, pivot mcrypVec3, angle float64) mcrypVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	c, s := math.Cos(angle), math.Sin(angle)
	return mcrypVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func mcrypRotateVecY(v mcrypVec3, angle float64) mcrypVec3 {
	if math.Abs(angle) < 1e-12 {
		return v
	}
	c, s := math.Cos(angle), math.Sin(angle)
	return mcrypVec3{x: v.x*c + v.z*s, y: v.y, z: -v.x*s + v.z*c}
}

func mcrypRotateAroundPivotZ(p, pivot mcrypVec3, angle float64) mcrypVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dy := p.y - pivot.y
	c, s := math.Cos(angle), math.Sin(angle)
	return mcrypVec3{
		x: pivot.x + dx*c - dy*s,
		y: pivot.y + dx*s + dy*c,
		z: p.z,
	}
}

func mcrypRotateVecZ(v mcrypVec3, angle float64) mcrypVec3 {
	if math.Abs(angle) < 1e-12 {
		return v
	}
	c, s := math.Cos(angle), math.Sin(angle)
	return mcrypVec3{x: v.x*c - v.y*s, y: v.x*s + v.y*c, z: v.z}
}

type mcrypProfilePt struct {
	y float64
	r float64
}

// mcrypAddLathe revolves a vertical profile around the Y axis from startAng to endAng.
func mcrypAddLathe(m *mcrypSubmesh, pts []mcrypProfilePt, segments int, startAng, endAng float64, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}
	span := endAng - startAng
	if math.Abs(span) < 1e-6 {
		return
	}
	fullCircle := math.Abs(math.Abs(span)-2.0*math.Pi) < 1e-4

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := startAng + span*float64(s)/float64(segments)
			t1 := startAng + span*float64(s+1)/float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(p0.r*c0, p0.y, p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(p0.r*c1, p0.y, p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(p1.r*c1, p1.y, p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(p1.r*c0, p1.y, p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if fullCircle && capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := startAng + span*float64(s)/float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(pts[0].r*c, y0, pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if fullCircle && capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := startAng + span*float64(s)/float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(last.r*c, y1, last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mcrypAddArcDoor builds a cylindrical glass arc panel that rotates around a vertical hinge pivot.
func mcrypAddArcDoor(m *mcrypSubmesh, y0, y1, r, startAng, endAng float64, segs int, pivot mcrypVec3, rotY float64) {
	if segs < 2 || y1 <= y0 || r <= 0 {
		return
	}
	span := endAng - startAng
	for s := 0; s < segs; s++ {
		t0 := startAng + span*float64(s)/float64(segs)
		t1 := startAng + span*float64(s+1)/float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		p00 := mcrypRotateAroundPivotY(mcrypVec3{r * c0, y0, r * s0}, pivot, rotY)
		p01 := mcrypRotateAroundPivotY(mcrypVec3{r * c1, y0, r * s1}, pivot, rotY)
		p11 := mcrypRotateAroundPivotY(mcrypVec3{r * c1, y1, r * s1}, pivot, rotY)
		p10 := mcrypRotateAroundPivotY(mcrypVec3{r * c0, y1, r * s0}, pivot, rotY)

		n0 := mcrypRotateVecY(mcrypVec3{c0, 0, s0}, rotY)
		n1 := mcrypRotateVecY(mcrypVec3{c1, 0, s1}, rotY)

		va := m.AddVertex(p00.x, p00.y, p00.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(p01.x, p01.y, p01.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(p11.x, p11.y, p11.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(p10.x, p10.y, p10.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	}
}

// mcrypAddHingedCanopy builds a curved semi-elliptical canopy shell along Z hinged around hingePivot (Z axis).
func mcrypAddHingedCanopy(m *mcrypSubmesh, halfW, archH, length, baseY float64, segs int, hingePivot mcrypVec3, openAngle float64) {
	if segs < 4 {
		segs = 4
	}
	z0 := -length * 0.5
	z1 := length * 0.5

	evalArch := func(t float64) (float64, float64, float64, float64) {
		ang := math.Pi * t // 0 (+X) -> Pi (-X)
		c, s := math.Cos(ang), math.Sin(ang)
		x := halfW * c
		y := baseY + archH*s
		nx, ny, _ := mcrypNormalize3(c/halfW, s/archH, 0)
		return x, y, nx, ny
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0, y0, nx0, ny0 := evalArch(t0)
		x1, y1, nx1, ny1 := evalArch(t1)

		p00 := mcrypRotateAroundPivotZ(mcrypVec3{x0, y0, z0}, hingePivot, openAngle)
		p01 := mcrypRotateAroundPivotZ(mcrypVec3{x1, y1, z0}, hingePivot, openAngle)
		p11 := mcrypRotateAroundPivotZ(mcrypVec3{x1, y1, z1}, hingePivot, openAngle)
		p10 := mcrypRotateAroundPivotZ(mcrypVec3{x0, y0, z1}, hingePivot, openAngle)

		n0 := mcrypRotateVecZ(mcrypVec3{nx0, ny0, 0}, openAngle)
		n1 := mcrypRotateVecZ(mcrypVec3{nx1, ny1, 0}, openAngle)

		va := m.AddVertex(p00.x, p00.y, p00.z, n0.x, n0.y, n0.z, t0, 0)
		vb := m.AddVertex(p01.x, p01.y, p01.z, n1.x, n1.y, n1.z, t1, 0)
		vc := m.AddVertex(p11.x, p11.y, p11.z, n1.x, n1.y, n1.z, t1, 1)
		vd := m.AddVertex(p10.x, p10.y, p10.z, n0.x, n0.y, n0.z, t0, 1)
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	}

	// End caps at z0 and z1 so canopy is sealed at head and foot.
	for _, endSpec := range []struct {
		z    float64
		nz   float64
		flip bool
	}{
		{z0, -1, false},
		{z1, 1, true},
	} {
		centerP := mcrypRotateAroundPivotZ(mcrypVec3{0, baseY, endSpec.z}, hingePivot, openAngle)
		ci := m.AddVertex(centerP.x, centerP.y, centerP.z, 0, 0, endSpec.nz, 0.5, 0.0)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			x, y, _, _ := evalArch(t)
			p := mcrypRotateAroundPivotZ(mcrypVec3{x, y, endSpec.z}, hingePivot, openAngle)
			ring[i] = m.AddVertex(p.x, p.y, p.z, 0, 0, endSpec.nz, t, 1.0)
		}
		for i := 0; i < segs; i++ {
			if endSpec.flip {
				m.AddTri(ci, ring[i], ring[i+1])
			} else {
				m.AddTri(ci, ring[i+1], ring[i])
			}
		}
	}
}

// mcrypAddHingedArchRib adds a structural arch rib along the hinged canopy at position zCenter.
func mcrypAddHingedArchRib(m *mcrypSubmesh, halfW, archH, depth, baseY, zCenter float64, segs int, hingePivot mcrypVec3, openAngle float64) {
	if segs < 4 {
		segs = 4
	}
	pts := make([]mcrypVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		p := mcrypVec3{halfW * math.Cos(ang), baseY + archH*math.Sin(ang), zCenter}
		pts[i] = mcrypRotateAroundPivotZ(p, hingePivot, openAngle)
	}
	mcrypAddTubePath(m, pts, depth*0.48, 6, true)
}

// mcrypAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mcrypAddCylinderOriented(m *mcrypSubmesh, p0, p1 mcrypVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mcrypSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcrypOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcrypVec3, rad, angle float64) mcrypVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcrypAdd(base, mcrypAdd(mcrypScale(uAxis, rad*c), mcrypScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcrypVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcrypAdd(mcrypScale(uAxis, c), mcrypScale(vAxis, s))
		return mcrypUnit(mcrypAdd(mcrypScale(radDir, nr), mcrypScale(wAxis, nw)))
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
		nStart := mcrypScale(wAxis, -1)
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

// mcrypAddBox adds an axis-aligned box centered at center with full dimensions (sx, sy, sz).
func mcrypAddBox(m *mcrypSubmesh, center mcrypVec3, sx, sy, sz float64) {
	mcrypAddBoxRotY(m, center, sx, sy, sz, 0)
}

// mcrypAddBoxRotY adds a box centered at center rotated around its own Y axis by rotY.
func mcrypAddBoxRotY(m *mcrypSubmesh, center mcrypVec3, sx, sy, sz, rotY float64) {
	mcrypAddBoxAroundPivotY(m, center, sx, sy, sz, center, rotY)
}

// mcrypAddBoxAroundPivotY adds a box centered at center, then rotates all vertices around pivot by rotY.
func mcrypAddBoxAroundPivotY(m *mcrypSubmesh, center mcrypVec3, sx, sy, sz float64, pivot mcrypVec3, rotY float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	type faceSpec struct {
		n mcrypVec3
		v [4]mcrypVec3
	}
	faces := []faceSpec{
		// +X
		{mcrypVec3{1, 0, 0}, [4]mcrypVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X
		{mcrypVec3{-1, 0, 0}, [4]mcrypVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y
		{mcrypVec3{0, 1, 0}, [4]mcrypVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y
		{mcrypVec3{0, -1, 0}, [4]mcrypVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		// +Z
		{mcrypVec3{0, 0, 1}, [4]mcrypVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z
		{mcrypVec3{0, 0, -1}, [4]mcrypVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		rn := mcrypRotateVecY(f.n, rotY)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			wp := mcrypAdd(center, f.v[i])
			wp = mcrypRotateAroundPivotY(wp, pivot, rotY)
			idx[i] = m.AddVertex(wp.x, wp.y, wp.z, rn.x, rn.y, rn.z, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}
}

// mcrypAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mcrypAddTorusOriented(m *mcrypSubmesh, center, axis mcrypVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcrypOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mcrypVec3, mcrypVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcrypAdd(mcrypScale(uAxis, ca), mcrypScale(vAxis, sa))
		n := mcrypUnit(mcrypAdd(mcrypScale(radDir, cb), mcrypScale(wAxis, sb)))
		p := mcrypAdd(center, mcrypAdd(mcrypScale(radDir, majorR+minorR*cb), mcrypScale(wAxis, minorR*sb)))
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

// mcrypAddSphere builds a UV sphere centered at center with radius r.
func mcrypAddSphere(m *mcrypSubmesh, center mcrypVec3, r float64, lonSegs, latSegs int) {
	if r <= 0 || lonSegs < 6 || latSegs < 4 {
		return
	}
	for lat := 0; lat < latSegs; lat++ {
		th0 := math.Pi * float64(lat) / float64(latSegs)
		th1 := math.Pi * float64(lat+1) / float64(latSegs)
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		st0, ct0 := math.Sin(th0), math.Cos(th0)
		st1, ct1 := math.Sin(th1), math.Cos(th1)

		for lon := 0; lon < lonSegs; lon++ {
			ph0 := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			ph1 := 2.0 * math.Pi * float64(lon+1) / float64(lonSegs)
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)

			cp0, sp0 := math.Cos(ph0), math.Sin(ph0)
			cp1, sp1 := math.Cos(ph1), math.Sin(ph1)

			n00 := mcrypVec3{st0 * cp0, ct0, st0 * sp0}
			n10 := mcrypVec3{st0 * cp1, ct0, st0 * sp1}
			n11 := mcrypVec3{st1 * cp1, ct1, st1 * sp1}
			n01 := mcrypVec3{st1 * cp0, ct1, st1 * sp0}

			va := m.AddVertex(center.x+r*n00.x, center.y+r*n00.y, center.z+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(center.x+r*n10.x, center.y+r*n10.y, center.z+r*n10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(center.x+r*n11.x, center.y+r*n11.y, center.z+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(center.x+r*n01.x, center.y+r*n01.y, center.z+r*n01.z, n01.x, n01.y, n01.z, u0, v1)

			if lat > 0 {
				m.AddTri(va, vb, vc)
			}
			if lat < latSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mcrypAddTubePath sweeps a circular tube of radius r along a polyline with parallel-transport frames.
func mcrypAddTubePath(m *mcrypSubmesh, pts []mcrypVec3, r float64, sides int, capEnds bool) {
	if len(pts) < 2 || r <= 0 || sides < 4 {
		return
	}
	nPts := len(pts)
	tangents := make([]mcrypVec3, nPts)
	for i := 0; i < nPts; i++ {
		var d mcrypVec3
		switch {
		case i == 0:
			d = mcrypSub(pts[1], pts[0])
		case i == nPts-1:
			d = mcrypSub(pts[nPts-1], pts[nPts-2])
		default:
			d = mcrypSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mcrypUnit(d)
	}

	uFrames := make([]mcrypVec3, nPts)
	vFrames := make([]mcrypVec3, nPts)
	u0, v0, _ := mcrypOrthoBasis(tangents[0])
	uFrames[0], vFrames[0] = u0, v0
	for i := 1; i < nPts; i++ {
		prevU := uFrames[i-1]
		t := tangents[i]
		// Project previous U orthogonal to new tangent.
		proj := mcrypSub(prevU, mcrypScale(t, mcrypDot(prevU, t)))
		if math.Sqrt(mcrypDot(proj, proj)) < 1e-6 {
			uFrames[i], vFrames[i], _ = mcrypOrthoBasis(t)
		} else {
			uFrames[i] = mcrypUnit(proj)
			vFrames[i] = mcrypUnit(mcrypCross(t, uFrames[i]))
		}
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			n := mcrypUnit(mcrypAdd(mcrypScale(uFrames[i], c), mcrypScale(vFrames[i], sn)))
			p := mcrypAdd(pts[i], mcrypScale(n, r))
			rings[i][s] = m.AddVertex(p.x, p.y, p.z, n.x, n.y, n.z, float64(s)/float64(sides), vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for s := 0; s < sides; s++ {
			m.AddTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			m.AddTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}

	if capEnds {
		// Start cap.
		nStart := mcrypScale(tangents[0], -1)
		c0 := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		capRing := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			p := mcrypAdd(pts[0], mcrypAdd(mcrypScale(uFrames[0], r*c), mcrypScale(vFrames[0], r*sn)))
			capRing[s] = m.AddVertex(p.x, p.y, p.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(c0, capRing[s+1], capRing[s])
		}

		// End cap.
		last := nPts - 1
		nEnd := tangents[last]
		c1 := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			p := mcrypAdd(pts[last], mcrypAdd(mcrypScale(uFrames[last], r*c), mcrypScale(vFrames[last], r*sn)))
			capRing[s] = m.AddVertex(p.x, p.y, p.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(c1, capRing[s], capRing[s+1])
		}
	}
}

// --- Math, PRNG, color & IO helpers ---

func mcrypNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrypMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mcrypClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mcrypRNG struct {
	state uint64
}

func mcrypNewRNG(seed int64) *mcrypRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrypRNG{state: s}
}

func (r *mcrypRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrypRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcrypCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrypCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrypCleanZero(v[0]), mcrypCleanZero(v[1]), mcrypCleanZero(v[2])}
}

func mcrypIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrypParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrypSRGBToLinear(float64(r) / 255.0),
		mcrypSRGBToLinear(float64(g) / 255.0),
		mcrypSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrypSRGBToLinear(c float64) float64 {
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

func mcrypWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcryopod-*.tmp")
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
