package authorcrowd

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mcnlDefaultPreset       = "venetian"
	mcnlDefaultLength       = 12.0
	mcnlDefaultChannelWidth = 4.8
	mcnlDefaultWallHeight   = 2.2
	mcnlDefaultQuayWidth    = 2.4
	mcnlDefaultWaterLevel   = 0.55
	mcnlDefaultBridge       = true
	mcnlDefaultBollards     = true
	mcnlDefaultSegments     = 16
	mcnlDefaultSeed         = int64(1)

	mcnlMinSegments = 6
	mcnlMaxSegments = 64
	mcnlMinWater    = 0.10
	mcnlMaxWater    = 0.95
)

// MeshCanalOptions configures BuildMeshCanal and WriteMeshCanalGLB.
type MeshCanalOptions struct {
	Preset       string
	Length       float64
	ChannelWidth float64
	WallHeight   float64
	QuayWidth    float64
	WaterLevel   float64
	Bridge       bool
	Bollards     bool
	Segments     int
	Seed         int64
	WallColor    string
	QuayColor    string
	WaterColor   string
	TrimColor    string
}

// DefaultMeshCanalOptions returns the default procedural canal environment generator options.
func DefaultMeshCanalOptions() MeshCanalOptions {
	return MeshCanalOptions{
		Preset:       mcnlDefaultPreset,
		Length:       mcnlDefaultLength,
		ChannelWidth: mcnlDefaultChannelWidth,
		WallHeight:   mcnlDefaultWallHeight,
		QuayWidth:    mcnlDefaultQuayWidth,
		WaterLevel:   mcnlDefaultWaterLevel,
		Bridge:       mcnlDefaultBridge,
		Bollards:     mcnlDefaultBollards,
		Segments:     mcnlDefaultSegments,
		Seed:         mcnlDefaultSeed,
	}
}

// MeshCanalReport summarizes a BuildMeshCanal or WriteMeshCanalGLB run.
type MeshCanalReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	ChannelWidth float64    `json:"channelWidth"`
	WallHeight   float64    `json:"wallHeight"`
	QuayWidth    float64    `json:"quayWidth"`
	WaterLevel   float64    `json:"waterLevel"`
	Bridge       bool       `json:"bridge"`
	Bollards     bool       `json:"bollards"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	WallColor    string     `json:"wallColor"`
	QuayColor    string     `json:"quayColor"`
	WaterColor   string     `json:"waterColor"`
	TrimColor    string     `json:"trimColor"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mcnlNormalizedOpts struct {
	preset        string
	length        float64
	channelWidth  float64
	wallHeight    float64
	quayWidth     float64
	waterLevel    float64
	bridge        bool
	bollards      bool
	segments      int
	seed          int64
	wallColor     [3]float64
	wallColorHex  string
	quayColor     [3]float64
	quayColorHex  string
	waterColor    [3]float64
	waterColorHex string
	trimColor     [3]float64
	trimColorHex  string
}

func mcnlDefaultColorsForPreset(preset string) (wallHex, quayHex, waterHex, trimHex string) {
	switch preset {
	case "amsterdam":
		return "#8c3b2b", "#7a7670", "#1f4042", "#262b30"
	case "lock":
		return "#7d8285", "#5f6569", "#1e3a4c", "#e5b822"
	case "japanese":
		return "#6f6d67", "#9a9488", "#2d7d78", "#b82920"
	case "scifi":
		return "#2a313c", "#434c59", "#00e5ff", "#36d9ff"
	default: // venetian
		return "#c8bea8", "#968e80", "#1c6b6a", "#2b3036"
	}
}

func mcnlNormalizeOptions(opts MeshCanalOptions) (mcnlNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcnlDefaultPreset
	}
	switch preset {
	case "venetian", "amsterdam", "lock", "japanese", "scifi":
	default:
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: unsupported preset %q (want venetian, amsterdam, lock, japanese, or scifi)", opts.Preset)
	}

	if !mcnlIsFinite(opts.Length) || opts.Length <= 0 {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: length must be finite and > 0, got %v", opts.Length)
	}
	if !mcnlIsFinite(opts.ChannelWidth) || opts.ChannelWidth <= 0 {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: channel-width must be finite and > 0, got %v", opts.ChannelWidth)
	}
	if !mcnlIsFinite(opts.WallHeight) || opts.WallHeight <= 0 {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: wall-height must be finite and > 0, got %v", opts.WallHeight)
	}
	if !mcnlIsFinite(opts.QuayWidth) || opts.QuayWidth <= 0 {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: quay-width must be finite and > 0, got %v", opts.QuayWidth)
	}
	if !mcnlIsFinite(opts.WaterLevel) || opts.WaterLevel < mcnlMinWater || opts.WaterLevel > mcnlMaxWater {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: water-level must be in [%.2f, %.2f], got %v", mcnlMinWater, mcnlMaxWater, opts.WaterLevel)
	}
	if opts.Segments < mcnlMinSegments || opts.Segments > mcnlMaxSegments {
		return mcnlNormalizedOpts{}, fmt.Errorf("gen mesh canal: segments must be in [%d, %d], got %d", mcnlMinSegments, mcnlMaxSegments, opts.Segments)
	}

	defWall, defQuay, defWater, defTrim := mcnlDefaultColorsForPreset(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, string, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		rgb, canon, err := mcnlParseHexColor(s)
		if err != nil {
			return [3]float64{}, "", diag.Usagef("-%s: %v", label, err)
		}
		return rgb, canon, nil
	}

	wallColor, wallHex, err := parseOrDefault(opts.WallColor, defWall, "wall-color")
	if err != nil {
		return mcnlNormalizedOpts{}, err
	}
	quayColor, quayHex, err := parseOrDefault(opts.QuayColor, defQuay, "quay-color")
	if err != nil {
		return mcnlNormalizedOpts{}, err
	}
	waterColor, waterHex, err := parseOrDefault(opts.WaterColor, defWater, "water-color")
	if err != nil {
		return mcnlNormalizedOpts{}, err
	}
	trimColor, trimHex, err := parseOrDefault(opts.TrimColor, defTrim, "trim-color")
	if err != nil {
		return mcnlNormalizedOpts{}, err
	}

	return mcnlNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		channelWidth:  opts.ChannelWidth,
		wallHeight:    opts.WallHeight,
		quayWidth:     opts.QuayWidth,
		waterLevel:    opts.WaterLevel,
		bridge:        opts.Bridge,
		bollards:      opts.Bollards,
		segments:      opts.Segments,
		seed:          opts.Seed,
		wallColor:     wallColor,
		wallColorHex:  wallHex,
		quayColor:     quayColor,
		quayColorHex:  quayHex,
		waterColor:    waterColor,
		waterColorHex: waterHex,
		trimColor:     trimColor,
		trimColorHex:  trimHex,
	}, nil
}

// BuildMeshCanal constructs a deterministic procedural modular canal environment model.
func BuildMeshCanal(opts MeshCanalOptions) (*scenemodel.Built, MeshCanalReport, error) {
	cfg, err := mcnlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCanalReport{}, err
	}

	rng := mcnlNewRNG(cfg.seed)
	wall := &mcnlSubmesh{}
	quay := &mcnlSubmesh{}
	water := &mcnlSubmesh{}
	bridge := &mcnlSubmesh{}
	trim := &mcnlSubmesh{}
	glow := &mcnlSubmesh{}

	switch cfg.preset {
	case "venetian":
		mcnlBuildVenetian(cfg, rng, wall, quay, water, bridge, trim, glow)
	case "amsterdam":
		mcnlBuildAmsterdam(cfg, rng, wall, quay, water, bridge, trim, glow)
	case "lock":
		mcnlBuildLock(cfg, rng, wall, quay, water, bridge, trim, glow)
	case "japanese":
		mcnlBuildJapanese(cfg, rng, wall, quay, water, bridge, trim, glow)
	case "scifi":
		mcnlBuildScifi(cfg, rng, wall, quay, water, bridge, trim, glow)
	}

	submeshes := []*mcnlSubmesh{wall, quay, water, bridge, trim, glow}
	bMin, bMax, ok := mcnlCombinedBounds(submeshes...)
	if !ok {
		return nil, MeshCanalReport{}, fmt.Errorf("gen mesh canal: preset %q produced empty geometry", cfg.preset)
	}

	// Ground strictly at Y = 0.
	if bMin[1] != 0 {
		shiftY := -bMin[1]
		for _, sm := range submeshes {
			sm.TranslateY(shiftY)
		}
		bMin, bMax, _ = mcnlCombinedBounds(submeshes...)
	}
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	wallMat, quayMat, waterMat, bridgeMat, trimMat, glowMat := mcnlBuildMaterials(cfg)

	type mcnlLayer struct {
		buf *mcnlSubmesh
		mat scenemodel.Material
	}
	layers := []mcnlLayer{
		{wall, wallMat},
		{quay, quayMat},
		{water, waterMat},
		{bridge, bridgeMat},
		{trim, trimMat},
		{glow, glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(layers))
	totalVerts := 0
	totalTris := 0
	nextID := uint32(0)
	for _, layer := range layers {
		if len(layer.buf.positions) == 0 || len(layer.buf.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: layer.buf.positions,
				Normals:   layer.buf.normals,
				UVs:       layer.buf.uvs,
				Indices:   layer.buf.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   layer.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(layer.buf.indices) / 3
		nextID++
	}

	nodeName := "canal_" + cfg.preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshCanalReport{}, fmt.Errorf("gen mesh canal: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshCanalReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		ChannelWidth: cfg.channelWidth,
		WallHeight:   cfg.wallHeight,
		QuayWidth:    cfg.quayWidth,
		WaterLevel:   cfg.waterLevel,
		Bridge:       cfg.bridge,
		Bollards:     cfg.bollards,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		WallColor:    cfg.wallColorHex,
		QuayColor:    cfg.quayColorHex,
		WaterColor:   cfg.waterColorHex,
		TrimColor:    cfg.trimColorHex,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mcnlCleanVec3(bMin),
		BoundsMax:    mcnlCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCanalGLB generates a procedural canal environment model and writes it atomically to outPath.
func WriteMeshCanalGLB(outPath string, opts MeshCanalOptions) (MeshCanalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCanalReport{}, errors.New("gen mesh canal: output path is required")
	}

	built, rep, err := BuildMeshCanal(opts)
	if err != nil {
		return MeshCanalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCanalReport{}, fmt.Errorf("gen mesh canal: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCanalReport{}, fmt.Errorf("gen mesh canal: mkdir: %w", err)
	}
	if err := mcnlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCanalReport{}, fmt.Errorf("gen mesh canal: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcnlBuildMaterials(cfg mcnlNormalizedOpts) (
	wallMat, quayMat, waterMat, bridgeMat, trimMat, glowMat scenemodel.Material,
) {
	wallRough, wallMetal := float32(0.84), float32(0.0)
	quayRough, quayMetal := float32(0.80), float32(0.0)
	waterRough, waterMetal := float32(0.06), float32(0.02)
	waterEmissive := math3d.Vec3{}

	bridgeColor := cfg.wallColor
	bridgeRough, bridgeMetal := float32(0.76), float32(0.05)

	trimRough, trimMetal := float32(0.36), float32(0.75)
	glowColor := [3]float64{1.0, 0.78, 0.42}
	glowStrength := 2.4

	switch cfg.preset {
	case "venetian":
		wallRough = 0.82
		quayRough = 0.78
		waterRough = 0.06
		bridgeColor = mcnlTintRGB(cfg.wallColor, 1.06)
		bridgeRough = 0.78
		bridgeMetal = 0.0
		trimRough = 0.34
		trimMetal = 0.78
		glowColor = [3]float64{1.0, 0.76, 0.38}
		glowStrength = 2.2
	case "amsterdam":
		wallRough = 0.86
		quayRough = 0.82
		waterRough = 0.07
		bridgeColor = mcnlTintRGB(cfg.wallColor, 0.92)
		bridgeRough = 0.84
		bridgeMetal = 0.0
		trimRough = 0.36
		trimMetal = 0.80
		glowColor = [3]float64{1.0, 0.80, 0.45}
		glowStrength = 2.0
	case "lock":
		wallRough = 0.90
		quayRough = 0.86
		waterRough = 0.08
		bridgeColor = [3]float64{0.12, 0.14, 0.16} // heavy riveted steel lock gates
		bridgeRough = 0.42
		bridgeMetal = 0.82
		trimRough = 0.38
		trimMetal = 0.45
		glowColor = [3]float64{1.0, 0.56, 0.12} // amber marine signal beacon
		glowStrength = 2.8
	case "japanese":
		wallRough = 0.88
		quayRough = 0.82
		waterRough = 0.05
		bridgeColor = cfg.trimColor // vermilion/red timber bridge
		bridgeRough = 0.62
		bridgeMetal = 0.0
		trimRough = 0.72
		trimMetal = 0.05
		glowColor = [3]float64{1.0, 0.82, 0.48} // warm paper lantern core
		glowStrength = 2.2
	case "scifi":
		wallRough = 0.38
		wallMetal = 0.78
		quayRough = 0.34
		quayMetal = 0.84
		waterRough = 0.12
		waterMetal = 0.0
		waterEmissive = math3d.Vec3{
			X: float32(cfg.waterColor[0] * 2.2),
			Y: float32(cfg.waterColor[1] * 2.2),
			Z: float32(cfg.waterColor[2] * 2.2),
		}
		bridgeColor = mcnlTintRGB(cfg.quayColor, 0.86)
		bridgeRough = 0.32
		bridgeMetal = 0.86
		trimRough = 0.30
		trimMetal = 0.82
		glowColor = cfg.trimColor
		glowStrength = 3.0
	}

	wallMat = scenemodel.Material{
		Name:      "canal_wall",
		BaseColor: math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1.0},
		Roughness: wallRough,
		Metallic:  wallMetal,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	quayMat = scenemodel.Material{
		Name:      "canal_quay",
		BaseColor: math3d.Vec4{X: float32(cfg.quayColor[0]), Y: float32(cfg.quayColor[1]), Z: float32(cfg.quayColor[2]), W: 1.0},
		Roughness: quayRough,
		Metallic:  quayMetal,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	waterMat = scenemodel.Material{
		Name:      "canal_water",
		BaseColor: math3d.Vec4{X: float32(cfg.waterColor[0]), Y: float32(cfg.waterColor[1]), Z: float32(cfg.waterColor[2]), W: 1.0},
		Roughness: waterRough,
		Metallic:  waterMetal,
		Emissive:  waterEmissive,
		IOR:       1.33,
		AlphaMode: render3d.AlphaOpaque,
	}
	bridgeMat = scenemodel.Material{
		Name:      "canal_bridge",
		BaseColor: math3d.Vec4{X: float32(bridgeColor[0]), Y: float32(bridgeColor[1]), Z: float32(bridgeColor[2]), W: 1.0},
		Roughness: bridgeRough,
		Metallic:  bridgeMetal,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	trimMat = scenemodel.Material{
		Name:      "canal_trim",
		BaseColor: math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1.0},
		Roughness: trimRough,
		Metallic:  trimMetal,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	glowMat = scenemodel.Material{
		Name:      "canal_glow",
		BaseColor: math3d.Vec4{X: float32(glowColor[0]), Y: float32(glowColor[1]), Z: float32(glowColor[2]), W: 1.0},
		Roughness: 0.16,
		Metallic:  0.0,
		Emissive: math3d.Vec3{
			X: float32(glowColor[0] * glowStrength),
			Y: float32(glowColor[1] * glowStrength),
			Z: float32(glowColor[2] * glowStrength),
		},
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	return
}

// --- Preset 1: Venetian stone embankment canal ---

func mcnlBuildVenetian(cfg mcnlNormalizedOpts, rng *mcnlRNG, wall, quay, water, bridge, trim, glow *mcnlSubmesh) {
	L := cfg.length
	halfL := 0.5 * L
	halfW := 0.5 * cfg.channelWidth
	H := cfg.wallHeight
	Q := cfg.quayWidth
	waterY := H * cfg.waterLevel
	bedH := math.Min(0.24, H*0.14)
	outerX := halfW + Q

	// Solid canal bed slab grounded at Y = 0.
	mcnlAddBox(wall, -outerX, 0, -halfL, outerX, bedH, halfL, 0.5)

	// Carved Istrian stone embankment walls with recessed water steps on +X side.
	stepLen := math.Min(2.4, L*0.24)
	stepZ0 := halfL*0.28 - 0.5*stepLen
	stepZ1 := stepZ0 + stepLen
	stepDepth := math.Min(0.65, Q*0.32)

	// Left embankment wall (-X): continuous carved masonry + waterline plinth + projecting coping.
	mcnlAddBox(wall, -outerX, bedH, -halfL, -halfW, H-0.14, halfL, 0.5)
	mcnlAddBox(wall, -halfW-0.04, bedH, -halfL, -halfW+0.12, math.Min(waterY+0.16, H*0.82), halfL, 0.5)

	// Right embankment wall (+X): split around recessed water steps.
	if stepZ0 > -halfL+0.1 {
		mcnlAddBox(wall, halfW, bedH, -halfL, outerX, H-0.14, stepZ0, 0.5)
		mcnlAddBox(wall, halfW-0.12, bedH, -halfL, halfW+0.04, math.Min(waterY+0.16, H*0.82), stepZ0, 0.5)
	}
	if stepZ1 < halfL-0.1 {
		mcnlAddBox(wall, halfW, bedH, stepZ1, outerX, H-0.14, halfL, 0.5)
		mcnlAddBox(wall, halfW-0.12, bedH, stepZ1, halfW+0.04, math.Min(waterY+0.16, H*0.82), halfL, 0.5)
	}
	// Back wall behind recessed water steps + stepped stone treads descending to waterline.
	mcnlAddBox(wall, halfW+stepDepth, bedH, stepZ0, outerX, H-0.14, stepZ1, 0.5)
	numSteps := 5
	stepTopY := H - 0.14
	stepBotY := math.Max(bedH+0.05, waterY-0.08)
	for i := 0; i < numSteps; i++ {
		t0 := float64(i) / float64(numSteps)
		t1 := float64(i+1) / float64(numSteps)
		sx0 := halfW + stepDepth*t0
		sx1 := halfW + stepDepth*t1
		sy := stepBotY + (stepTopY-stepBotY)*t1
		mcnlAddBox(wall, sx0, bedH, stepZ0, sx1, sy, stepZ1, 0.5)
	}

	// Ashlar stone pilasters along both canal walls.
	pilasterCount := mcnlMaxInt(2, int(math.Round(L/3.2)))
	for i := 0; i <= pilasterCount; i++ {
		z := -halfL + 0.35 + (L-0.70)*float64(i)/float64(pilasterCount)
		// Left wall pilaster.
		mcnlAddBeveledBox(wall, -halfW+0.05, 0.5*(bedH+H-0.14), z, 0.14, H-0.14-bedH, 0.32, 0.02, 0.5)
		// Right wall pilaster (skip recessed steps).
		if z < stepZ0-0.22 || z > stepZ1+0.22 {
			mcnlAddBeveledBox(wall, halfW-0.05, 0.5*(bedH+H-0.14), z, 0.14, H-0.14-bedH, 0.32, 0.02, 0.5)
		}
	}

	// Heavy beveled stone coping stones along both canal edges.
	copingCount := mcnlMaxInt(4, int(math.Round(L/1.1)))
	copingStep := L / float64(copingCount)
	for i := 0; i < copingCount; i++ {
		zc := -halfL + (float64(i)+0.5)*copingStep
		jitter := (rng.Float64() - 0.5) * 0.008
		mcnlAddBeveledBox(wall, -halfW-0.18, H-0.07+jitter, zc, 0.44, 0.14, copingStep-0.02, 0.02, 0.5)
		if zc < stepZ0 || zc > stepZ1 {
			mcnlAddBeveledBox(wall, halfW+0.18, H-0.07-jitter, zc, 0.44, 0.14, copingStep-0.02, 0.02, 0.5)
		}
	}

	// Cobbled promenade quays with deterministic paver relief.
	quayY := H
	mcnlAddBox(quay, -outerX, H-0.14, -halfL, -halfW-0.38, quayY, halfL, 0.5)
	mcnlAddBox(quay, halfW+0.38, H-0.14, -halfL, outerX, quayY, halfL, 0.5)
	// Outer promenade curb stones.
	mcnlAddBox(wall, -outerX, H-0.14, -halfL, -outerX+0.18, quayY+0.04, halfL, 0.5)
	mcnlAddBox(wall, outerX-0.18, H-0.14, -halfL, outerX, quayY+0.04, halfL, 0.5)

	// Cobble relief strips along promenades.
	paverRows := mcnlMaxInt(6, int(math.Round(L/1.4)))
	for i := 0; i < paverRows; i++ {
		z0 := -halfL + L*float64(i)/float64(paverRows)
		z1 := -halfL + L*float64(i+1)/float64(paverRows) - 0.03
		hVar := 0.012 + rng.Float64()*0.014
		mcnlAddBox(quay, -outerX+0.22, quayY, z0, -halfW-0.42, quayY+hVar, z1, 0.5)
		if z0 < stepZ0 || z0 > stepZ1 {
			mcnlAddBox(quay, halfW+0.42, quayY, z0, outerX-0.22, quayY+hVar, z1, 0.5)
		}
	}

	// Glossy canal water surface.
	segsX := mcnlClampInt(cfg.segments/2, 4, 24)
	segsZ := mcnlClampInt(cfg.segments, 8, 48)
	mcnlAddWaterSurface(water, -halfW+0.01, halfW-0.01, -halfL, halfL, waterY, segsX, segsZ, 0.022, cfg.seed)

	// Optional Venetian humpback stone arch footbridge.
	if cfg.bridge {
		bridgeW := math.Min(2.4, L*0.26)
		archRise := math.Min(1.35, cfg.channelWidth*0.26)
		mcnlAddArchedBridge(bridge, trim, -halfW, halfW, quayY, archRise, bridgeW, -halfL*0.18, 0.24, cfg.segments, true, true)
	}

	// Optional Venetian striped mooring poles (pali da casada) + wrought-iron lamp posts.
	if cfg.bollards {
		poleSegs := mcnlClampInt(cfg.segments, 8, 24)
		poleCount := mcnlMaxInt(2, int(math.Round(L/3.8)))
		for i := 0; i < poleCount; i++ {
			z := -halfL + 1.0 + (L-2.0)*float64(i)/float64(mcnlMaxInt(1, poleCount-1))
			if cfg.bridge && math.Abs(z-(-halfL*0.18)) < 1.5 {
				continue
			}
			for _, side := range []float64{-1, 1} {
				if side > 0 && z >= stepZ0-0.3 && z <= stepZ1+0.3 {
					continue
				}
				px := side * (halfW - 0.32)
				leanX := (rng.Float64() - 0.5) * 0.06
				leanZ := (rng.Float64() - 0.5) * 0.06
				topY := quayY + 0.65 + rng.Float64()*0.25
				p0 := mcnlVec3{px, bedH, z}
				p1 := mcnlVec3{px + leanX, topY, z + leanZ}
				// Alternating stone/painted pole shaft with trim bands and finial cap.
				mcnlAddCylinder(bridge, p0, p1, 0.095, 0.082, poleSegs, 0, false, false, true)
				// Striped bands along upper pole.
				for b := 0; b < 3; b++ {
					tb0 := 0.55 + float64(b)*0.14
					tb1 := tb0 + 0.07
					bp0 := mcnlLerp3(p0, p1, tb0)
					bp1 := mcnlLerp3(p0, p1, tb1)
					mcnlAddCylinder(trim, bp0, bp1, 0.098, 0.096, poleSegs, 0, false, true, true)
				}
				// Finial knob.
				mcnlAddCylinder(trim, p1, mcnlAdd3(p1, mcnlVec3{0, 0.11, 0}), 0.092, 0.025, poleSegs, 0, false, true, true)
			}
		}

		// Ornate wrought-iron lamp posts on both quays.
		lampOffsets := []float64{-halfL * 0.65, halfL * 0.62}
		for _, lz := range lampOffsets {
			for _, side := range []float64{-1, 1} {
				lx := side * (halfW + math.Min(0.62, Q*0.42))
				mcnlAddLampPost(trim, glow, lx, quayY, lz, 2.75, -side, poleSegs)
			}
		}
	}
}

// --- Preset 2: Amsterdam red-brick embankment canal ---

func mcnlBuildAmsterdam(cfg mcnlNormalizedOpts, rng *mcnlRNG, wall, quay, water, bridge, trim, glow *mcnlSubmesh) {
	L := cfg.length
	halfL := 0.5 * L
	halfW := 0.5 * cfg.channelWidth
	H := cfg.wallHeight
	Q := cfg.quayWidth
	waterY := H * cfg.waterLevel
	bedH := math.Min(0.24, H*0.14)
	outerX := halfW + Q

	// Canal bed.
	mcnlAddBox(wall, -outerX, 0, -halfL, outerX, bedH, halfL, 0.5)

	// Red-brick embankment walls on both sides.
	mcnlAddBox(wall, -outerX, bedH, -halfL, -halfW, H-0.12, halfL, 0.5)
	mcnlAddBox(wall, halfW, bedH, -halfL, outerX, H-0.12, halfL, 0.5)

	// Brick vertical buttress piers along water face.
	pierCount := mcnlMaxInt(3, int(math.Round(L/2.6)))
	for i := 0; i <= pierCount; i++ {
		z := -halfL + 0.3 + (L-0.6)*float64(i)/float64(pierCount)
		for _, side := range []float64{-1, 1} {
			mcnlAddBox(wall, side*(halfW-0.06), bedH, z-0.14, side*(halfW+0.04), H-0.12, z+0.14, 0.5)
		}
	}

	// Contrasting granite coping stones along the brick wall tops (in quay material for crisp contrast).
	copingCount := mcnlMaxInt(5, int(math.Round(L/0.95)))
	copingStep := L / float64(copingCount)
	for i := 0; i < copingCount; i++ {
		zc := -halfL + (float64(i)+0.5)*copingStep
		jitter := (rng.Float64() - 0.5) * 0.006
		for _, side := range []float64{-1, 1} {
			mcnlAddBeveledBox(quay, side*(halfW+0.18), H-0.05+jitter, zc, 0.42, 0.14, copingStep-0.015, 0.018, 0.5)
		}
	}

	// Canal-side clinker quay pavement.
	quayY := H
	mcnlAddBox(quay, -outerX, H-0.12, -halfL, -halfW-0.36, quayY, halfL, 0.5)
	mcnlAddBox(quay, halfW+0.36, H-0.12, -halfL, outerX, quayY, halfL, 0.5)
	// Outer sidewalk curb.
	mcnlAddBeveledBox(quay, -outerX+0.12, quayY+0.03, 0, 0.24, 0.08, L, 0.015, 0.5)
	mcnlAddBeveledBox(quay, outerX-0.12, quayY+0.03, 0, 0.24, 0.08, L, 0.015, 0.5)

	// Reflective green-slate canal water.
	segsX := mcnlClampInt(cfg.segments/2, 4, 24)
	segsZ := mcnlClampInt(cfg.segments, 8, 48)
	mcnlAddWaterSurface(water, -halfW+0.01, halfW-0.01, -halfL, halfL, waterY, segsX, segsZ, 0.016, cfg.seed)

	// Low arched brick footbridge with iron railings.
	if cfg.bridge {
		bridgeW := math.Min(2.8, L*0.28)
		archRise := math.Min(0.85, cfg.channelWidth*0.18)
		mcnlAddArchedBridge(bridge, trim, -halfW, halfW, quayY, archRise, bridgeW, 0, 0.22, cfg.segments, false, true)
		// Stone keystone accents on both bridge faces.
		crownY := quayY + archRise + 0.06
		for _, sideZ := range []float64{-1, 1} {
			mcnlAddBeveledBox(quay, 0, crownY, sideZ*(0.5*bridgeW+0.02), 0.26, 0.30, 0.12, 0.02, 0.5)
		}
	}

	// Classic Amsterdam iron bollards (Amsterdammertjes) + heritage iron lamp posts.
	if cfg.bollards {
		segs := mcnlClampInt(cfg.segments, 8, 24)
		bollardCount := mcnlMaxInt(3, int(math.Round(L/2.2)))
		for i := 0; i < bollardCount; i++ {
			z := -halfL + 0.75 + (L-1.5)*float64(i)/float64(mcnlMaxInt(1, bollardCount-1))
			if cfg.bridge && math.Abs(z) < 1.6 {
				continue
			}
			for _, side := range []float64{-1, 1} {
				bx := side * (halfW + 0.32)
				// Tapered cast-iron post with domed cap and three collar rings.
				mcnlAddCylinder(trim, mcnlVec3{bx, quayY, z}, mcnlVec3{bx, quayY + 0.08, z}, 0.085, 0.082, segs, 0, false, false, true)
				mcnlAddCylinder(trim, mcnlVec3{bx, quayY + 0.08, z}, mcnlVec3{bx, quayY + 0.78, z}, 0.072, 0.056, segs, 0, false, false, true)
				mcnlAddCylinder(trim, mcnlVec3{bx, quayY + 0.78, z}, mcnlVec3{bx, quayY + 0.85, z}, 0.056, 0.024, segs, 0, false, false, true)
				for _, ry := range []float64{0.34, 0.48, 0.62} {
					mcnlAddCylinder(trim, mcnlVec3{bx, quayY + ry, z}, mcnlVec3{bx, quayY + ry + 0.024, z}, 0.074, 0.074, segs, 0, false, true, true)
				}
			}
		}

		// Canal-side iron lamp posts.
		for _, lz := range []float64{-halfL * 0.62, halfL * 0.62} {
			for _, side := range []float64{-1, 1} {
				lx := side * (halfW + math.Min(0.75, Q*0.48))
				mcnlAddLampPost(trim, glow, lx, quayY, lz, 2.65, -side, segs)
			}
		}
	}
}

// --- Preset 3: Industrial concrete shipping canal lock chamber ---

func mcnlBuildLock(cfg mcnlNormalizedOpts, rng *mcnlRNG, wall, quay, water, bridge, trim, glow *mcnlSubmesh) {
	L := cfg.length
	halfL := 0.5 * L
	halfW := 0.5 * cfg.channelWidth
	H := cfg.wallHeight
	Q := cfg.quayWidth
	bedH := math.Min(0.28, H*0.15)
	outerX := halfW + Q

	// Stepped water levels: upstream (Z < 0) higher, downstream (Z > 0) lower.
	upWaterY := H * math.Min(0.88, cfg.waterLevel+0.22)
	downWaterY := H * math.Max(0.16, cfg.waterLevel-0.18)
	if upWaterY-downWaterY < H*0.15 {
		upWaterY = H * 0.78
		downWaterY = H * 0.34
	}

	// Concrete lock chamber floor with raised upstream miter sill at Z <= 0.
	mcnlAddBox(wall, -outerX, 0, -halfL, outerX, bedH, halfL, 0.5)
	mcnlAddBox(wall, -halfW, bedH, -halfL, halfW, bedH+0.18, 0.05, 0.5)

	// Heavy concrete chamber walls.
	mcnlAddBox(wall, -outerX, bedH, -halfL, -halfW, H-0.10, halfL, 0.5)
	mcnlAddBox(wall, halfW, bedH, -halfL, outerX, H-0.10, halfL, 0.5)

	// Concrete buttress ribs and steel rubbing strakes along lock walls.
	ribCount := mcnlMaxInt(3, int(math.Round(L/2.8)))
	for i := 0; i <= ribCount; i++ {
		z := -halfL + 0.4 + (L-0.8)*float64(i)/float64(ribCount)
		if math.Abs(z) < 0.8 {
			continue
		}
		for _, side := range []float64{-1, 1} {
			mcnlAddBeveledBox(wall, side*(halfW+0.02), 0.5*(bedH+H-0.10), z, 0.16, H-0.10-bedH, 0.28, 0.02, 0.5)
		}
	}
	// Horizontal steel rubbing strakes on inner walls.
	for _, sy := range []float64{downWaterY + 0.12, upWaterY + 0.10} {
		if sy < H-0.25 {
			mcnlAddBox(bridge, -halfW-0.02, sy, -halfL, -halfW+0.05, sy+0.09, halfL, 0.5)
			mcnlAddBox(bridge, halfW-0.05, sy, -halfL, halfW+0.02, sy+0.09, halfL, 0.5)
		}
	}

	// Industrial concrete service quays.
	quayY := H
	mcnlAddBox(quay, -outerX, H-0.10, -halfL, -halfW, quayY, halfL, 0.5)
	mcnlAddBox(quay, halfW, H-0.10, -halfL, outerX, quayY, halfL, 0.5)

	// Stepped water surfaces (upstream and downstream separated at the miter gate apex).
	segsX := mcnlClampInt(cfg.segments/2, 4, 24)
	segsZ := mcnlClampInt(cfg.segments/2, 4, 24)
	miterDepth := math.Min(halfW*0.38, L*0.12)
	mcnlAddWaterSurface(water, -halfW+0.01, halfW-0.01, -halfL, -miterDepth*0.15, upWaterY, segsX, segsZ, 0.014, cfg.seed)
	mcnlAddWaterSurface(water, -halfW+0.01, halfW-0.01, miterDepth*0.15, halfL, downWaterY, segsX, segsZ, 0.022, cfg.seed+17)

	// Heavy twin mitered steel lock gates angled into a V pointing upstream (-Z).
	gateTopY := quayY + 0.08
	gateBotY := bedH + 0.04
	gateThick := 0.24
	for _, side := range []float64{-1, 1} {
		hingeX := side * halfW
		hingeZ := miterDepth * 0.55
		tipX := 0.0
		tipZ := -miterDepth * 0.55
		mcnlAddOrientedWallPanel(bridge, hingeX, hingeZ, tipX, tipZ, gateBotY, gateTopY, gateThick)

		// Horizontal steel stiffening girders across each gate leaf.
		girderCount := 4
		for g := 0; g < girderCount; g++ {
			gy := gateBotY + (gateTopY-gateBotY)*float64(g+1)/float64(girderCount+1)
			mcnlAddOrientedWallPanel(bridge, hingeX, hingeZ, tipX, tipZ, gy-0.06, gy+0.06, gateThick+0.12)
		}

		// Vertical steel heel pivot post at wall recess.
		mcnlAddCylinder(bridge, mcnlVec3{hingeX, gateBotY, hingeZ}, mcnlVec3{hingeX, gateTopY + 0.22, hingeZ}, 0.16, 0.16, mcnlClampInt(cfg.segments, 8, 20), 0, false, false, true)

		// Top gate walkway grating & safety yellow handrail.
		mcnlAddOrientedWallPanel(quay, hingeX, hingeZ, tipX, tipZ, gateTopY, gateTopY+0.05, gateThick+0.32)
		mcnlAddOrientedRail(trim, hingeX, hingeZ, tipX, tipZ, gateTopY+0.05, 0.92, 4)
	}

	// Optional industrial steel service gantry bridge over the lock chamber.
	if cfg.bridge {
		gantryZ := halfL * 0.42
		gantryY := quayY + 0.18
		gantryW := math.Min(1.35, L*0.16)
		mcnlAddBox(bridge, -halfW-0.35, gantryY, gantryZ-0.5*gantryW, halfW+0.35, gantryY+0.14, gantryZ+0.5*gantryW, 0.5)
		// Twin side I-beam trusses + safety yellow railings.
		for _, dz := range []float64{-0.5 * gantryW, 0.5 * gantryW} {
			mcnlAddBox(bridge, -halfW-0.35, gantryY-0.12, gantryZ+dz-0.05, halfW+0.35, gantryY+0.18, gantryZ+dz+0.05, 0.5)
			mcnlAddOrientedRail(trim, -halfW-0.30, gantryZ+dz, halfW+0.30, gantryZ+dz, gantryY+0.14, 0.96, 6)
		}
	}

	// Optional hydraulic winches, safety yellow railings, heavy mooring bollards, and amber beacons.
	if cfg.bollards {
		segs := mcnlClampInt(cfg.segments, 8, 20)
		// Hydraulic gate-actuating winch housings & push rams on both quays near the gates.
		for _, side := range []float64{-1, 1} {
			wx := side * (halfW + math.Min(0.95, Q*0.52))
			wz := miterDepth*0.55 + 0.45
			// Winch housing box.
			mcnlAddBeveledBox(bridge, wx, quayY+0.38, wz, 0.72, 0.76, 0.88, 0.03, 0.5)
			// Safety yellow control hood.
			mcnlAddBeveledBox(trim, wx, quayY+0.82, wz, 0.56, 0.14, 0.68, 0.02, 0.5)
			// Hydraulic piston rod extending toward gate leaf.
			p0 := mcnlVec3{wx - side*0.32, quayY + 0.42, wz - 0.20}
			p1 := mcnlVec3{side * halfW * 0.62, gateTopY - 0.10, miterDepth * 0.18}
			pMid := mcnlLerp3(p0, p1, 0.55)
			mcnlAddCylinder(bridge, p0, pMid, 0.085, 0.085, segs, 0, false, true, true)
			mcnlAddCylinder(trim, pMid, p1, 0.048, 0.048, segs, 0, false, true, true)

			// Amber marine signal beacon post.
			bx := side * (halfW + 0.36)
			bz := -miterDepth*0.55 - 0.65
			mcnlAddCylinder(bridge, mcnlVec3{bx, quayY, bz}, mcnlVec3{bx, quayY + 1.45, bz}, 0.05, 0.045, segs, 0, false, false, true)
			mcnlAddCylinder(glow, mcnlVec3{bx, quayY + 1.45, bz}, mcnlVec3{bx, quayY + 1.65, bz}, 0.08, 0.08, segs, 0, false, true, true)
			mcnlAddCylinder(trim, mcnlVec3{bx, quayY + 1.65, bz}, mcnlVec3{bx, quayY + 1.70, bz}, 0.095, 0.04, segs, 0, false, true, true)
		}

		// Heavy cast-iron T-head mooring cleats along both quays.
		cleatCount := mcnlMaxInt(2, int(math.Round(L/3.8)))
		for i := 0; i < cleatCount; i++ {
			z := -halfL + 0.9 + (L-1.8)*float64(i)/float64(mcnlMaxInt(1, cleatCount-1))
			if math.Abs(z) < 1.2 {
				continue
			}
			for _, side := range []float64{-1, 1} {
				cx := side * (halfW + 0.34)
				mcnlAddBeveledBox(bridge, cx, quayY+0.04, z, 0.34, 0.08, 0.42, 0.015, 0.5)
				mcnlAddCylinder(bridge, mcnlVec3{cx, quayY + 0.08, z}, mcnlVec3{cx, quayY + 0.36, z}, 0.09, 0.08, segs, 0, false, false, true)
				mcnlAddCylinder(trim, mcnlVec3{cx, quayY + 0.32, z - 0.18}, mcnlVec3{cx, quayY + 0.32, z + 0.18}, 0.055, 0.055, segs, 0, false, true, true)
			}
		}

		// Safety yellow tubular railings along outer quay edges.
		for _, side := range []float64{-1, 1} {
			rx := side * (outerX - 0.16)
			mcnlAddOrientedRail(trim, rx, -halfL+0.25, rx, halfL-0.25, quayY, 1.02, mcnlMaxInt(4, int(math.Round(L/2.0))))
		}
	}
	_ = rng
}

// --- Preset 4: Japanese koi-stream stone town canal ---

func mcnlBuildJapanese(cfg mcnlNormalizedOpts, rng *mcnlRNG, wall, quay, water, bridge, trim, glow *mcnlSubmesh) {
	L := cfg.length
	halfL := 0.5 * L
	halfW := 0.5 * cfg.channelWidth
	H := cfg.wallHeight
	Q := cfg.quayWidth
	waterY := H * math.Min(cfg.waterLevel, 0.55)
	bedH := math.Min(0.20, H*0.12)
	outerX := halfW + Q

	// Shallow clear pebble/stone stream bed.
	mcnlAddBox(wall, -outerX, 0, -halfL, outerX, bedH, halfL, 0.5)

	// Submerged river boulders & stepping stones visible through shallow stream.
	stoneCount := mcnlMaxInt(5, int(math.Round(L*0.85)))
	for i := 0; i < stoneCount; i++ {
		sz := -halfL + 0.6 + (L-1.2)*float64(i)/float64(mcnlMaxInt(1, stoneCount-1))
		sx := (rng.Float64() - 0.5) * (cfg.channelWidth - 0.9)
		sw := 0.34 + rng.Float64()*0.32
		sd := 0.32 + rng.Float64()*0.30
		sh := math.Min(waterY-bedH+0.04, 0.16+rng.Float64()*0.18)
		if sh > 0.06 {
			mcnlAddBeveledBox(quay, sx, bedH+0.5*sh, sz, sw, sh, sd, 0.04, 0.5)
		}
	}

	// Battered traditional dry-laid stone (ishigaki) terraced canal walls.
	courses := 3
	for c := 0; c < courses; c++ {
		t0 := float64(c) / float64(courses)
		t1 := float64(c+1) / float64(courses)
		y0 := bedH + (H-0.10-bedH)*t0
		y1 := bedH + (H-0.10-bedH)*t1
		inset := 0.16 * (1.0 - t0)
		mcnlAddBox(wall, -outerX, y0, -halfL, -halfW+inset, y1, halfL, 0.5)
		mcnlAddBox(wall, halfW-inset, y0, -halfL, outerX, y1, halfL, 0.5)
	}

	// Individual dressed stone blocks along the bank face for ishigaki texture.
	blockCols := mcnlMaxInt(6, int(math.Round(L/1.15)))
	blockStep := L / float64(blockCols)
	for i := 0; i < blockCols; i++ {
		zc := -halfL + (float64(i)+0.5)*blockStep
		for _, side := range []float64{-1, 1} {
			jitter := (rng.Float64() - 0.5) * 0.025
			mcnlAddBeveledBox(wall, side*(halfW+0.12), H-0.08+jitter*0.4, zc, 0.36, 0.16, blockStep-0.02, 0.025, 0.5)
		}
	}

	// Flagstone & gravel promenade quays.
	quayY := H
	mcnlAddBox(quay, -outerX, H-0.10, -halfL, -halfW-0.28, quayY, halfL, 0.5)
	mcnlAddBox(quay, halfW+0.28, H-0.10, -halfL, outerX, quayY, halfL, 0.5)

	// Shallow clear glossy stream water.
	segsX := mcnlClampInt(cfg.segments/2, 4, 24)
	segsZ := mcnlClampInt(cfg.segments, 8, 48)
	mcnlAddWaterSurface(water, -halfW+0.14, halfW-0.14, -halfL, halfL, waterY, segsX, segsZ, 0.012, cfg.seed)

	// Red timber arched footbridge (taikobashi style).
	if cfg.bridge {
		bridgeW := math.Min(2.2, L*0.24)
		archRise := math.Min(1.15, cfg.channelWidth*0.24)
		mcnlAddArchedBridge(bridge, bridge, -halfW, halfW, quayY, archRise, bridgeW, 0, 0.18, cfg.segments, false, true)
		// Decorative giboshi-style dark finial caps on bridge corner posts.
		segs := mcnlClampInt(cfg.segments, 8, 16)
		for _, sx := range []float64{-halfW - 0.12, halfW + 0.12} {
			for _, sz := range []float64{-0.5 * bridgeW, 0.5 * bridgeW} {
				mcnlAddCylinder(wall, mcnlVec3{sx, quayY + 0.92, sz}, mcnlVec3{sx, quayY + 1.08, sz}, 0.075, 0.035, segs, 0, false, true, true)
			}
		}
	}

	// Wooden canal-side railings + traditional granite stone lanterns (toro).
	if cfg.bollards {
		// Wooden railings split around the bridge opening.
		bridgeHalf := 0.0
		if cfg.bridge {
			bridgeHalf = math.Min(2.2, L*0.24)*0.5 + 0.25
		}
		for _, side := range []float64{-1, 1} {
			rx := side * (halfW + 0.24)
			if cfg.bridge {
				if -halfL+0.2 < -bridgeHalf {
					mcnlAddWoodenRail(trim, rx, -halfL+0.2, -bridgeHalf, quayY, 0.88)
				}
				if bridgeHalf < halfL-0.2 {
					mcnlAddWoodenRail(trim, rx, bridgeHalf, halfL-0.2, quayY, 0.88)
				}
			} else {
				mcnlAddWoodenRail(trim, rx, -halfL+0.2, halfL-0.2, quayY, 0.88)
			}
		}

		// Carved granite stone lanterns (toro) with warm glowing paper fire-boxes.
		lanternZs := []float64{-halfL * 0.56, halfL * 0.56}
		segs := mcnlClampInt(cfg.segments, 6, 16)
		for _, lz := range lanternZs {
			for _, side := range []float64{-1, 1} {
				lx := side * (halfW + math.Min(0.82, Q*0.46))
				mcnlAddStoneLantern(wall, glow, lx, quayY, lz, 1.65, segs)
			}
		}
	}
}

// --- Preset 5: Sci-fi glowing coolant aqueduct canal ---

func mcnlBuildScifi(cfg mcnlNormalizedOpts, rng *mcnlRNG, wall, quay, water, bridge, trim, glow *mcnlSubmesh) {
	L := cfg.length
	halfL := 0.5 * L
	halfW := 0.5 * cfg.channelWidth
	H := cfg.wallHeight
	Q := cfg.quayWidth
	waterY := H * cfg.waterLevel
	bedH := math.Min(0.24, H*0.14)
	outerX := halfW + Q

	// Armored containment trough base.
	mcnlAddBox(wall, -outerX, 0, -halfL, outerX, bedH, halfL, 0.5)

	// Beveled armored drainage walls with angled bulkhead ribs.
	mcnlAddBox(wall, -outerX, bedH, -halfL, -halfW, H-0.16, halfL, 0.5)
	mcnlAddBox(wall, halfW, bedH, -halfL, outerX, H-0.16, halfL, 0.5)

	// Beveled armor containment curbs along channel rim.
	mcnlAddBeveledBox(wall, -halfW-0.16, H-0.08, 0, 0.36, 0.16, L, 0.04, 0.5)
	mcnlAddBeveledBox(wall, halfW+0.16, H-0.08, 0, 0.36, 0.16, L, 0.04, 0.5)

	// Angled structural bulkhead ribs along inner channel walls.
	ribCount := mcnlMaxInt(4, int(math.Round(L/2.0)))
	for i := 0; i <= ribCount; i++ {
		z := -halfL + 0.35 + (L-0.70)*float64(i)/float64(ribCount)
		for _, side := range []float64{-1, 1} {
			mcnlAddBeveledBox(wall, side*(halfW-0.08), 0.5*(bedH+H-0.16), z, 0.22, H-0.16-bedH, 0.24, 0.03, 0.5)
			// Glowing status strip inlaid into each bulkhead rib.
			mcnlAddBox(glow, side*(halfW-0.20), waterY+0.14, z-0.04, side*(halfW-0.17), H-0.28, z+0.04, 0.5)
		}
	}

	// Grated metal catwalks on both sides with longitudinal rib slats & kick-plates.
	quayY := H
	mcnlAddBox(quay, -outerX, H-0.16, -halfL, -halfW-0.32, quayY-0.05, halfL, 0.5)
	mcnlAddBox(quay, halfW+0.32, H-0.16, -halfL, outerX, quayY-0.05, halfL, 0.5)
	slatCount := mcnlMaxInt(8, int(math.Round(L*2.2)))
	slatStep := L / float64(slatCount)
	for i := 0; i < slatCount; i++ {
		z0 := -halfL + float64(i)*slatStep
		z1 := z0 + slatStep*0.62
		mcnlAddBox(quay, -outerX+0.12, quayY-0.05, z0, -halfW-0.34, quayY, z1, 0.5)
		mcnlAddBox(quay, halfW+0.34, quayY-0.05, z0, outerX-0.12, quayY, z1, 0.5)
	}
	// Outer containment kick-plates.
	mcnlAddBeveledBox(wall, -outerX+0.08, quayY+0.06, 0, 0.16, 0.14, L, 0.02, 0.5)
	mcnlAddBeveledBox(wall, outerX-0.08, quayY+0.06, 0, 0.16, 0.14, L, 0.02, 0.5)

	// Glowing cyan coolant fluid stream.
	segsX := mcnlClampInt(cfg.segments/2, 4, 24)
	segsZ := mcnlClampInt(cfg.segments, 8, 48)
	mcnlAddWaterSurface(water, -halfW+0.02, halfW-0.02, -halfL, halfL, waterY, segsX, segsZ, 0.028, cfg.seed)

	// Overhead pressurized coolant pipe conduits & armored crossing gantry.
	if cfg.bridge {
		pipeSegs := mcnlClampInt(cfg.segments, 8, 28)
		gantryY := quayY + 2.35
		// Twin overhead conduit arches at two Z stations.
		pipeZs := []float64{-halfL * 0.32, halfL * 0.32}
		for _, pz := range pipeZs {
			// Vertical support columns on both quays.
			for _, side := range []float64{-1, 1} {
				px := side * (halfW + 0.42)
				mcnlAddBeveledBox(bridge, px, quayY+0.5*(gantryY-quayY), pz, 0.28, gantryY-quayY, 0.34, 0.03, 0.5)
				// Glowing vertical conduit ring.
				mcnlAddBox(glow, px-0.15, quayY+0.8, pz-0.18, px+0.15, quayY+0.92, pz+0.18, 0.5)
			}
			// Overhead twin pressurized coolant pipes spanning the channel.
			for _, dz := range []float64{-0.22, 0.22} {
				p0 := mcnlVec3{-halfW - 0.52, gantryY, pz + dz}
				p1 := mcnlVec3{halfW + 0.52, gantryY, pz + dz}
				mcnlAddCylinder(bridge, p0, p1, 0.15, 0.15, pipeSegs, 0, false, true, true)
				// Pipe flange collars.
				for _, ft := range []float64{0.15, 0.50, 0.85} {
					fp0 := mcnlLerp3(p0, p1, ft-0.025)
					fp1 := mcnlLerp3(p0, p1, ft+0.025)
					mcnlAddCylinder(trim, fp0, fp1, 0.19, 0.19, pipeSegs, 0, false, true, true)
				}
			}
			// Structural truss beam between the twin pipes.
			mcnlAddBeveledBox(bridge, 0, gantryY+0.26, pz, cfg.channelWidth+1.1, 0.12, 0.62, 0.02, 0.5)
		}

		// Mid-span grated crossing catwalk bridge at Z = 0.
		mcnlAddBeveledBox(bridge, 0, quayY+0.12, 0, cfg.channelWidth+0.8, 0.18, 1.55, 0.03, 0.5)
		mcnlAddOrientedRail(trim, -halfW-0.3, -0.72, halfW+0.3, -0.72, quayY+0.21, 0.92, 5)
		mcnlAddOrientedRail(trim, -halfW-0.3, 0.72, halfW+0.3, 0.72, quayY+0.21, 0.92, 5)
	}

	// Sci-fi deck stanchions, hazard pylons, and glowing cyan edge strips.
	if cfg.bollards {
		segs := mcnlClampInt(cfg.segments, 6, 20)
		// Continuous glowing coolant-edge strips along both inner catwalk rims.
		mcnlAddBox(glow, -halfW-0.08, quayY+0.005, -halfL+0.1, -halfW-0.02, quayY+0.035, halfL-0.1, 0.5)
		mcnlAddBox(glow, halfW+0.02, quayY+0.005, -halfL+0.1, halfW+0.08, quayY+0.035, halfL-0.1, 0.5)

		// Pressurized valve pylons & stanchions along catwalks.
		pylonCount := mcnlMaxInt(3, int(math.Round(L/2.6)))
		for i := 0; i < pylonCount; i++ {
			z := -halfL + 0.8 + (L-1.6)*float64(i)/float64(mcnlMaxInt(1, pylonCount-1))
			if cfg.bridge && math.Abs(z) < 1.1 {
				continue
			}
			for _, side := range []float64{-1, 1} {
				px := side * (halfW + 0.34)
				mcnlAddBeveledBox(bridge, px, quayY+0.42, z, 0.18, 0.84, 0.22, 0.025, 0.5)
				mcnlAddCylinder(glow, mcnlVec3{px, quayY + 0.84, z}, mcnlVec3{px, quayY + 0.96, z}, 0.055, 0.04, segs, 0, false, true, true)
			}
		}

		// Outer catwalk safety rails.
		for _, side := range []float64{-1, 1} {
			rx := side * (outerX - 0.18)
			mcnlAddOrientedRail(trim, rx, -halfL+0.2, rx, halfL-0.2, quayY+0.12, 0.96, mcnlMaxInt(4, int(math.Round(L/2.0))))
		}
	}
	_ = rng
}

// --- Architectural component helpers ---

// mcnlAddArchedBridge builds a curved masonry/timber arched footbridge spanning X in [x0, x1] centered at centerZ.
func mcnlAddArchedBridge(body, rail *mcnlSubmesh, x0, x1, baseY, archRise, widthZ, centerZ, deckThick float64, segs int, stoneBalustrade, addRails bool) {
	span := x1 - x0
	if span <= 0 || widthZ <= 0 {
		return
	}
	archSegs := mcnlClampInt(segs, 8, 48)
	halfZ := 0.5 * widthZ
	z0 := centerZ - halfZ
	z1 := centerZ + halfZ

	// Approach abutments extending slightly onto both quays.
	abutW := 0.45
	mcnlAddBox(body, x0-abutW, baseY-0.06, z0, x0+0.05, baseY+deckThick, z1, 0.5)
	mcnlAddBox(body, x1-0.05, baseY-0.06, z0, x1+abutW, baseY+deckThick, z1, 0.5)

	// Arch profile along X using sine curve for smooth vault soffit and crowned deck.
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		xa := x0 + span*t0
		xb := x0 + span*t1

		// Soffit (underside) arch curve and upper deck curve.
		s0 := math.Sin(math.Pi * t0)
		s1 := math.Sin(math.Pi * t1)
		bot0 := baseY - 0.12 + archRise*s0
		bot1 := baseY - 0.12 + archRise*s1
		top0 := baseY + deckThick + archRise*0.88*s0
		top1 := baseY + deckThick + archRise*0.88*s1

		// Build solid arch segment prism between xa and xb.
		mcnlAddArchSegment(body, xa, xb, bot0, top0, bot1, top1, z0, z1, 0.5)

		if addRails {
			railH := 0.88
			for _, rz := range []float64{z0 + 0.08, z1 - 0.08} {
				if stoneBalustrade {
					// Solid carved stone parapet + top coping rail.
					mcnlAddArchSegment(body, xa, xb, top0, top0+railH*0.72, top1, top1+railH*0.72, rz-0.07, rz+0.07, 0.5)
					mcnlAddArchSegment(rail, xa, xb, top0+railH*0.72, top0+railH, top1+railH*0.72, top1+railH, rz-0.095, rz+0.095, 0.5)
				} else {
					// Top and mid handrail bars following the arch curve.
					p0Top := mcnlVec3{xa, top0 + railH, rz}
					p1Top := mcnlVec3{xb, top1 + railH, rz}
					mcnlAddCylinder(rail, p0Top, p1Top, 0.036, 0.036, 6, 0, false, true, true)
					p0Mid := mcnlVec3{xa, top0 + railH*0.52, rz}
					p1Mid := mcnlVec3{xb, top1 + railH*0.52, rz}
					mcnlAddCylinder(rail, p0Mid, p1Mid, 0.024, 0.024, 6, 0, false, true, true)
				}
			}
			// Vertical rail posts at regular intervals.
			if !stoneBalustrade && (i%mcnlMaxInt(1, archSegs/6) == 0 || i == archSegs-1) {
				for _, rz := range []float64{z0 + 0.08, z1 - 0.08} {
					mcnlAddCylinder(rail, mcnlVec3{xa, top0, rz}, mcnlVec3{xa, top0 + railH + 0.06, rz}, 0.045, 0.042, 6, 0, false, false, true)
				}
			}
		}
	}

	// End newel piers on both quays.
	if addRails {
		for _, px := range []float64{x0 - abutW*0.65, x1 + abutW*0.65} {
			for _, pz := range []float64{z0 + 0.08, z1 - 0.08} {
				mcnlAddBeveledBox(rail, px, baseY+deckThick+0.48, pz, 0.18, 0.96, 0.18, 0.02, 0.5)
			}
		}
	}
}

// mcnlAddArchSegment adds a closed hexahedral arch slice between xa and xb with sloped top and bottom faces.
func mcnlAddArchSegment(m *mcnlSubmesh, xa, xb, botA, topA, botB, topB, z0, z1, uvScale float64) {
	// 8 corners:
	p000 := mcnlVec3{xa, botA, z0}
	p100 := mcnlVec3{xb, botB, z0}
	p110 := mcnlVec3{xb, topB, z0}
	p010 := mcnlVec3{xa, topA, z0}

	p001 := mcnlVec3{xa, botA, z1}
	p101 := mcnlVec3{xb, botB, z1}
	p111 := mcnlVec3{xb, topB, z1}
	p011 := mcnlVec3{xa, topA, z1}

	dx := math.Abs(xb - xa)
	dz := math.Abs(z1 - z0)
	hAvg := 0.5 * ((topA - botA) + (topB - botB))

	// Top face (+Y outward).
	mcnlAddFlatQuad(m, p010, p011, p111, p110, dx*uvScale, dz*uvScale)
	// Bottom soffit (-Y outward).
	mcnlAddFlatQuad(m, p000, p100, p101, p001, dx*uvScale, dz*uvScale)
	// -Z side face.
	mcnlAddFlatQuad(m, p000, p010, p110, p100, dx*uvScale, hAvg*uvScale)
	// +Z side face.
	mcnlAddFlatQuad(m, p101, p111, p011, p001, dx*uvScale, hAvg*uvScale)
	// -X end cap.
	mcnlAddFlatQuad(m, p001, p011, p010, p000, dz*uvScale, (topA-botA)*uvScale)
	// +X end cap.
	mcnlAddFlatQuad(m, p100, p110, p111, p101, dz*uvScale, (topB-botB)*uvScale)
}

// mcnlAddLampPost builds a canal-side wrought-iron lamp post with scrolled bracket and glowing glass lantern.
func mcnlAddLampPost(iron, glow *mcnlSubmesh, x, baseY, z, height, armDirX float64, segs int) {
	s := mcnlClampInt(segs, 8, 20)
	// Fluted cast-iron base pedestal & tapered column.
	mcnlAddCylinder(iron, mcnlVec3{x, baseY, z}, mcnlVec3{x, baseY + 0.14, z}, 0.15, 0.13, s, 0, false, false, true)
	mcnlAddCylinder(iron, mcnlVec3{x, baseY + 0.14, z}, mcnlVec3{x, baseY + 0.55, z}, 0.11, 0.075, s, 0, false, false, true)
	mcnlAddCylinder(iron, mcnlVec3{x, baseY + 0.55, z}, mcnlVec3{x, baseY + height, z}, 0.058, 0.038, s, 0, false, false, true)
	// Decorative collar ring & top finial.
	mcnlAddCylinder(iron, mcnlVec3{x, baseY + height*0.55, z}, mcnlVec3{x, baseY + height*0.55 + 0.06, z}, 0.072, 0.072, s, 0, false, true, true)
	mcnlAddCylinder(iron, mcnlVec3{x, baseY + height, z}, mcnlVec3{x, baseY + height + 0.16, z}, 0.045, 0.012, s, 0, false, true, true)

	// Cantilevered bracket arm toward the canal.
	armStart := mcnlVec3{x, baseY + height - 0.14, z}
	armEnd := mcnlVec3{x + armDirX*0.42, baseY + height + 0.02, z}
	mcnlAddCylinder(iron, armStart, armEnd, 0.024, 0.022, 6, 0, false, true, true)
	// Diagonal scroll brace.
	mcnlAddCylinder(iron, mcnlVec3{x, baseY + height - 0.44, z}, mcnlLerp3(armStart, armEnd, 0.65), 0.018, 0.018, 6, 0, false, true, true)

	// Hexagonal hanging lantern housing + glowing glass core.
	lx := armEnd.x
	ly := armEnd.y - 0.24
	mcnlAddCylinder(glow, mcnlVec3{lx, ly, z}, mcnlVec3{lx, ly + 0.22, z}, 0.085, 0.105, 6, 0, true, true, true)
	mcnlAddCylinder(iron, mcnlVec3{lx, ly + 0.22, z}, mcnlVec3{lx, ly + 0.34, z}, 0.13, 0.025, 6, 0, true, true, true)
	mcnlAddCylinder(iron, mcnlVec3{lx, ly - 0.05, z}, mcnlVec3{lx, ly, z}, 0.04, 0.085, 6, 0, true, true, true)
}

// mcnlAddStoneLantern builds a traditional Japanese granite stone lantern (toro) with warm paper core.
func mcnlAddStoneLantern(stone, glow *mcnlSubmesh, x, baseY, z, height float64, segs int) {
	s := mcnlClampInt(segs, 6, 16)
	// Hexagonal base plinth (kiso).
	mcnlAddCylinder(stone, mcnlVec3{x, baseY, z}, mcnlVec3{x, baseY + height*0.12, z}, 0.26, 0.22, 6, 0, true, false, true)
	// Cylindrical column (sao).
	mcnlAddCylinder(stone, mcnlVec3{x, baseY + height*0.12, z}, mcnlVec3{x, baseY + height*0.54, z}, 0.11, 0.095, s, 0, false, false, true)
	// Middle platform (chudai).
	mcnlAddCylinder(stone, mcnlVec3{x, baseY + height*0.54, z}, mcnlVec3{x, baseY + height*0.62, z}, 0.14, 0.24, 6, 0, true, true, true)
	// Glowing paper fire-box (hibukuro).
	mcnlAddCylinder(glow, mcnlVec3{x, baseY + height*0.62, z}, mcnlVec3{x, baseY + height*0.80, z}, 0.15, 0.15, 6, 0, true, true, true)
	// Flared pagoda roof (kasa) + top jewel (hoju).
	mcnlAddCylinder(stone, mcnlVec3{x, baseY + height*0.80, z}, mcnlVec3{x, baseY + height*0.93, z}, 0.34, 0.09, 6, 0, true, true, true)
	mcnlAddCylinder(stone, mcnlVec3{x, baseY + height*0.93, z}, mcnlVec3{x, baseY + height, z}, 0.065, 0.015, s, 0, false, true, true)
}

// mcnlAddWoodenRail builds a traditional Japanese timber railing along Z from z0 to z1 at x.
func mcnlAddWoodenRail(m *mcnlSubmesh, x, z0, z1, baseY, height float64) {
	span := z1 - z0
	if span < 0.25 {
		return
	}
	posts := mcnlMaxInt(2, int(math.Round(span/1.4))+1)
	for i := 0; i < posts; i++ {
		z := z0 + span*float64(i)/float64(posts-1)
		mcnlAddBox(m, x-0.045, baseY, z-0.045, x+0.045, baseY+height, z+0.045, 0.5)
	}
	// Top and middle timber rails.
	mcnlAddBox(m, x-0.055, baseY+height-0.07, z0-0.04, x+0.055, baseY+height+0.02, z1+0.04, 0.5)
	mcnlAddBox(m, x-0.035, baseY+height*0.48, z0, x+0.035, baseY+height*0.48+0.06, z1, 0.5)
}

// mcnlAddOrientedWallPanel builds a vertical rectangular wall/gate slab from (x0,z0) to (x1,z1) with thickness thick.
func mcnlAddOrientedWallPanel(m *mcnlSubmesh, x0, z0, x1, z1, y0, y1, thick float64) {
	dx := x1 - x0
	dz := z1 - z0
	l := math.Hypot(dx, dz)
	if l < 1e-6 || y1 <= y0 {
		return
	}
	nx := -dz / l * (0.5 * thick)
	nz := dx / l * (0.5 * thick)

	a0 := mcnlVec3{x0 + nx, y0, z0 + nz}
	b0 := mcnlVec3{x1 + nx, y0, z1 + nz}
	c0 := mcnlVec3{x1 - nx, y0, z1 - nz}
	d0 := mcnlVec3{x0 - nx, y0, z0 - nz}

	a1 := mcnlVec3{x0 + nx, y1, z0 + nz}
	b1 := mcnlVec3{x1 + nx, y1, z1 + nz}
	c1 := mcnlVec3{x1 - nx, y1, z1 - nz}
	d1 := mcnlVec3{x0 - nx, y1, z0 - nz}

	h := y1 - y0
	mcnlAddFlatQuad(m, a0, b0, b1, a1, l*0.5, h*0.5)
	mcnlAddFlatQuad(m, c0, d0, d1, c1, l*0.5, h*0.5)
	mcnlAddFlatQuad(m, b0, c0, c1, b1, thick*0.5, h*0.5)
	mcnlAddFlatQuad(m, d0, a0, a1, d1, thick*0.5, h*0.5)
	mcnlAddFlatQuad(m, a1, b1, c1, d1, l*0.5, thick*0.5)
	mcnlAddFlatQuad(m, d0, c0, b0, a0, l*0.5, thick*0.5)
}

// mcnlAddOrientedRail builds a tubular industrial handrail from (x0,z0) to (x1,z1) at baseY with posts.
func mcnlAddOrientedRail(m *mcnlSubmesh, x0, z0, x1, z1, baseY, height float64, bays int) {
	if bays < 1 {
		bays = 1
	}
	for i := 0; i <= bays; i++ {
		t := float64(i) / float64(bays)
		px := x0 + (x1-x0)*t
		pz := z0 + (z1-z0)*t
		if m.addPost(px, baseY, pz) {
			mcnlAddCylinder(m, mcnlVec3{px, baseY, pz}, mcnlVec3{px, baseY + height, pz}, 0.028, 0.028, 6, 0, false, false, true)
		}
	}
	mcnlAddCylinder(m, mcnlVec3{x0, baseY + height, z0}, mcnlVec3{x1, baseY + height, z1}, 0.030, 0.030, 6, 0, false, true, true)
	mcnlAddCylinder(m, mcnlVec3{x0, baseY + height*0.52, z0}, mcnlVec3{x1, baseY + height*0.52, z1}, 0.022, 0.022, 6, 0, false, true, true)
}

// mcnlAddWaterSurface builds a rippled water grid with smooth upward normals and clean UVs.
func mcnlAddWaterSurface(m *mcnlSubmesh, minX, maxX, minZ, maxZ, y float64, segsX, segsZ int, waveAmp float64, seed int64) {
	if maxX <= minX || maxZ <= minZ || segsX < 1 || segsZ < 1 {
		return
	}
	phase := float64(seed%97) * 0.37
	w := maxX - minX
	l := maxZ - minZ

	evalHeight := func(x, z float64) float64 {
		return y + waveAmp*(0.6*math.Sin(z*2.1+phase)*math.Cos(x*1.6+phase*0.5)+0.4*math.Sin(z*4.3-x*2.4+phase))
	}

	cols := segsX + 1
	rows := segsZ + 1
	grid := make([]uint32, cols*rows)
	eps := 0.02
	for iz := 0; iz <= segsZ; iz++ {
		vz := float64(iz) / float64(segsZ)
		z := minZ + l*vz
		for ix := 0; ix <= segsX; ix++ {
			ux := float64(ix) / float64(segsX)
			x := minX + w*ux
			hy := evalHeight(x, z)
			dhdx := (evalHeight(x+eps, z) - evalHeight(x-eps, z)) / (2 * eps)
			dhdz := (evalHeight(x, z+eps) - evalHeight(x, z-eps)) / (2 * eps)
			nx, ny, nz := mcnlNormalize3(-dhdx, 1.0, -dhdz)
			grid[iz*cols+ix] = m.AddVertex(x, hy, z, nx, ny, nz, ux*w*0.25, vz*l*0.25)
		}
	}

	for iz := 0; iz < segsZ; iz++ {
		for ix := 0; ix < segsX; ix++ {
			a := grid[iz*cols+ix]
			b := grid[iz*cols+ix+1]
			c := grid[(iz+1)*cols+ix+1]
			d := grid[(iz+1)*cols+ix]
			// Upward-facing (+Y) CCW winding: a -> d -> c and a -> c -> b.
			m.AddTri(a, d, c)
			m.AddTri(a, c, b)
		}
	}
}

// --- Core mesh builder & geometric primitives ---

type mcnlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	posts     map[[3]int64]bool // feet of the rail posts already standing
}

// addPost reports whether no rail post stands at (x, y, z) yet, and remembers it: two rails that meet share the post between them.
func (m *mcnlSubmesh) addPost(x, y, z float64) bool {
	key := [3]int64{int64(math.Round(x * 1e4)), int64(math.Round(y * 1e4)), int64(math.Round(z * 1e4))}
	if m.posts[key] {
		return false
	}
	if m.posts == nil {
		m.posts = map[[3]int64]bool{}
	}
	m.posts[key] = true
	return true
}

func (m *mcnlSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnlNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnlSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcnlSubmesh) TranslateY(dy float64) {
	d := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += d
	}
}

type mcnlVec3 struct {
	x, y, z float64
}

func mcnlAdd3(a, b mcnlVec3) mcnlVec3 { return mcnlVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcnlSub3(a, b mcnlVec3) mcnlVec3 { return mcnlVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcnlScale3(a mcnlVec3, s float64) mcnlVec3 { return mcnlVec3{a.x * s, a.y * s, a.z * s} }

func mcnlLerp3(a, b mcnlVec3, t float64) mcnlVec3 {
	return mcnlVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mcnlCross3(a, b mcnlVec3) mcnlVec3 {
	return mcnlVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcnlUnit3(a mcnlVec3) mcnlVec3 {
	nx, ny, nz := mcnlNormalize3(a.x, a.y, a.z)
	return mcnlVec3{nx, ny, nz}
}

func mcnlOrthoBasis(axis mcnlVec3) (mcnlVec3, mcnlVec3, mcnlVec3) {
	w := mcnlUnit3(axis)
	ref := mcnlVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcnlVec3{1, 0, 0}
	}
	u := mcnlUnit3(mcnlCross3(ref, w))
	v := mcnlUnit3(mcnlCross3(w, u))
	return u, v, w
}

// mcnlAddFlatQuad emits a flat-shaded quad (a -> b -> c -> d) with outward normal computed via cross(b-a, c-a).
func mcnlAddFlatQuad(m *mcnlSubmesh, a, b, c, d mcnlVec3, uLen, vLen float64) {
	n := mcnlUnit3(mcnlCross3(mcnlSub3(b, a), mcnlSub3(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mcnlAddBox appends an axis-aligned box with outward unit normals and world-scaled UVs.
func mcnlAddBox(m *mcnlSubmesh, minX, minY, minZ, maxX, maxY, maxZ, uvScale float64) {
	if maxX <= minX || maxY <= minY || maxZ <= minZ {
		return
	}
	dx := (maxX - minX) * uvScale
	dy := (maxY - minY) * uvScale
	dz := (maxZ - minZ) * uvScale

	p000 := mcnlVec3{minX, minY, minZ}
	p100 := mcnlVec3{maxX, minY, minZ}
	p110 := mcnlVec3{maxX, maxY, minZ}
	p010 := mcnlVec3{minX, maxY, minZ}
	p001 := mcnlVec3{minX, minY, maxZ}
	p101 := mcnlVec3{maxX, minY, maxZ}
	p111 := mcnlVec3{maxX, maxY, maxZ}
	p011 := mcnlVec3{minX, maxY, maxZ}

	// +Y top
	mcnlAddFlatQuad(m, p010, p011, p111, p110, dx, dz)
	// -Y bottom
	mcnlAddFlatQuad(m, p000, p100, p101, p001, dx, dz)
	// +Z front
	mcnlAddFlatQuad(m, p001, p101, p111, p011, dx, dy)
	// -Z back
	mcnlAddFlatQuad(m, p100, p000, p010, p110, dx, dy)
	// +X right
	mcnlAddFlatQuad(m, p101, p100, p110, p111, dz, dy)
	// -X left
	mcnlAddFlatQuad(m, p000, p001, p011, p010, dz, dy)
}

// mcnlAddBeveledBox builds a chamfered box centered at (cx,cy,cz) with dimensions (sx,sy,sz) and top/side bevel.
func mcnlAddBeveledBox(m *mcnlSubmesh, cx, cy, cz, sx, sy, sz, bevel, uvScale float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.28)
	if b < 1e-4 {
		mcnlAddBox(m, cx-0.5*sx, cy-0.5*sy, cz-0.5*sz, cx+0.5*sx, cy+0.5*sy, cz+0.5*sz, uvScale)
		return
	}
	// Core body + slightly inset top and bottom caps for crisp chamfer silhouette.
	mcnlAddBox(m, cx-0.5*sx, cy-0.5*sy+b, cz-0.5*sz, cx+0.5*sx, cy+0.5*sy-b, cz+0.5*sz, uvScale)
	mcnlAddBox(m, cx-0.5*sx+b, cy+0.5*sy-b, cz-0.5*sz+b, cx+0.5*sx-b, cy+0.5*sy, cz+0.5*sz-b, uvScale)
	mcnlAddBox(m, cx-0.5*sx+b, cy-0.5*sy, cz-0.5*sz+b, cx+0.5*sx-b, cy-0.5*sy+b, cz+0.5*sz-b, uvScale)
}

// mcnlAddCylinder builds an oriented frustum or prism from p0 to p1 with outward normals and UVs.
func mcnlAddCylinder(m *mcnlSubmesh, p0, p1 mcnlVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mcnlSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcnlOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcnlVec3, rad, angle float64) mcnlVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcnlAdd3(base, mcnlAdd3(mcnlScale3(uAxis, rad*c), mcnlScale3(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcnlVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcnlAdd3(mcnlScale3(uAxis, c), mcnlScale3(vAxis, s))
		return mcnlUnit3(mcnlAdd3(mcnlScale3(radDir, nr), mcnlScale3(wAxis, nw)))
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
		nStart := mcnlScale3(wAxis, -1)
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

// --- Math, color, RNG, bounds, and atomic file helpers ---

func mcnlCombinedBounds(subs ...*mcnlSubmesh) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range subs {
		for _, v := range sm.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mcnlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcnlTintRGB(rgb [3]float64, factor float64) [3]float64 {
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return [3]float64{clamp(rgb[0] * factor), clamp(rgb[1] * factor), clamp(rgb[2] * factor)}
}

func mcnlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcnlMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type mcnlRNG struct {
	state uint64
}

func mcnlNewRNG(seed int64) *mcnlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnlRNG{state: s}
}

func (r *mcnlRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnlRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcnlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcnlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnlCleanZero(v[0]), mcnlCleanZero(v[1]), mcnlCleanZero(v[2])}
}

func mcnlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcnlParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	canon := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	return [3]float64{
		mcnlSRGBToLinear(float64(r) / 255.0),
		mcnlSRGBToLinear(float64(g) / 255.0),
		mcnlSRGBToLinear(float64(b) / 255.0),
	}, canon, nil
}

func mcnlSRGBToLinear(c float64) float64 {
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

func mcnlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcanal-*.tmp")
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
