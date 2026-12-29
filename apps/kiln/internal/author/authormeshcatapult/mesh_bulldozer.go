package authormeshcatapult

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
	// DefaultMeshBulldozerPreset is the default bulldozer archetype.
	DefaultMeshBulldozerPreset = "crawler"
	// DefaultMeshBulldozerRipper enables the rear hydraulic ripper assembly by default.
	DefaultMeshBulldozerRipper = true
	// DefaultMeshBulldozerSegments is the default radial segment count for cylinders, rollers, and tires.
	DefaultMeshBulldozerSegments = 16
	// DefaultMeshBulldozerSeed is the default deterministic RNG seed.
	DefaultMeshBulldozerSeed int64 = 1

	mbldMinSegments = 8
	mbldMaxSegments = 48
	mbldMinDim      = 0.5
	mbldMaxDim      = 40.0
	mbldMaxLift     = 3.0
)

var mbldValidPresets = []string{"crawler", "mining", "military", "wheeled", "wasteland"}

// MeshBulldozerPresets returns the supported procedural bulldozer presets.
func MeshBulldozerPresets() []string {
	out := make([]string, len(mbldValidPresets))
	copy(out, mbldValidPresets)
	return out
}

// ParseMeshBulldozerPreset validates and normalizes a bulldozer preset name.
func ParseMeshBulldozerPreset(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "" {
		return DefaultMeshBulldozerPreset, nil
	}
	for _, valid := range mbldValidPresets {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("gen mesh bulldozer: unknown preset %q (want one of: %s)", s, strings.Join(mbldValidPresets, ", "))
}

type mbldPresetDefaults struct {
	length      float64
	width       float64
	height      float64
	bladeWidth  float64
	bladeHeight float64
	paintColor  string
	trackColor  string
	steelColor  string
	glassColor  string
	lightColor  string
}

func mbldDefaultsForPreset(preset string) mbldPresetDefaults {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "mining":
		return mbldPresetDefaults{
			length:      8.4,
			width:       4.2,
			height:      4.5,
			bladeWidth:  6.0,
			bladeHeight: 2.35,
			paintColor:  "#dfa112",
			trackColor:  "#23262b",
			steelColor:  "#4c535d",
			glassColor:  "#345266",
			lightColor:  "#ffaa22",
		}
	case "military":
		return mbldPresetDefaults{
			length:      6.0,
			width:       3.1,
			height:      3.25,
			bladeWidth:  3.9,
			bladeHeight: 1.55,
			paintColor:  "#4c583e",
			trackColor:  "#252826",
			steelColor:  "#3b4238",
			glassColor:  "#2b3d42",
			lightColor:  "#d97d1e",
		}
	case "wheeled":
		return mbldPresetDefaults{
			length:      6.4,
			width:       3.0,
			height:      3.4,
			bladeWidth:  3.8,
			bladeHeight: 1.45,
			paintColor:  "#d99616",
			trackColor:  "#1e2024",
			steelColor:  "#4a515a",
			glassColor:  "#36566a",
			lightColor:  "#ffb028",
		}
	case "wasteland":
		return mbldPresetDefaults{
			length:      5.8,
			width:       3.0,
			height:      3.15,
			bladeWidth:  3.75,
			bladeHeight: 1.60,
			paintColor:  "#6e3c26",
			trackColor:  "#2a2421",
			steelColor:  "#59473d",
			glassColor:  "#4a544f",
			lightColor:  "#ff7820",
		}
	default: // crawler
		return mbldPresetDefaults{
			length:      5.4,
			width:       2.8,
			height:      3.1,
			bladeWidth:  3.6,
			bladeHeight: 1.38,
			paintColor:  "#e2a814",
			trackColor:  "#25282d",
			steelColor:  "#4a515b",
			glassColor:  "#355568",
			lightColor:  "#ffaa22",
		}
	}
}

// ParseMeshBulldozerColor parses an sRGB #RRGGBB (or RRGGBB) hex color into linear RGB [0, 1].
func ParseMeshBulldozerColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh bulldozer: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh bulldozer: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mbldSRGBToLinear(r)),
		float32(mbldSRGBToLinear(g)),
		float32(mbldSRGBToLinear(b)),
	}, nil
}

func mbldSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// MeshBulldozerOptions configures BuildMeshBulldozer and WriteMeshBulldozerGLB.
type MeshBulldozerOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	BladeWidth  float64
	BladeHeight float64
	BladeLift   float64
	Ripper      bool
	Segments    int
	Seed        int64
	PaintColor  string
	TrackColor  string
	SteelColor  string
	GlassColor  string
	LightColor  string
}

// DefaultMeshBulldozerOptions returns the default procedural bulldozer generator options.
func DefaultMeshBulldozerOptions() MeshBulldozerOptions {
	def := mbldDefaultsForPreset(DefaultMeshBulldozerPreset)
	return MeshBulldozerOptions{
		Preset:      DefaultMeshBulldozerPreset,
		Length:      def.length,
		Width:       def.width,
		Height:      def.height,
		BladeWidth:  def.bladeWidth,
		BladeHeight: def.bladeHeight,
		BladeLift:   0,
		Ripper:      DefaultMeshBulldozerRipper,
		Segments:    DefaultMeshBulldozerSegments,
		Seed:        DefaultMeshBulldozerSeed,
		PaintColor:  def.paintColor,
		TrackColor:  def.trackColor,
		SteelColor:  def.steelColor,
		GlassColor:  def.glassColor,
		LightColor:  def.lightColor,
	}
}

// MeshBulldozerReport summarizes a BuildMeshBulldozer or WriteMeshBulldozerGLB run.
type MeshBulldozerReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	BladeWidth  float64    `json:"bladeWidth"`
	BladeHeight float64    `json:"bladeHeight"`
	BladeLift   float64    `json:"bladeLift"`
	Ripper      bool       `json:"ripper"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	PaintColor  string     `json:"paintColor"`
	TrackColor  string     `json:"trackColor"`
	SteelColor  string     `json:"steelColor"`
	GlassColor  string     `json:"glassColor"`
	LightColor  string     `json:"lightColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbldNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	bladeWidth  float64
	bladeHeight float64
	bladeLift   float64
	ripper      bool
	segments    int
	seed        int64
	paintHex    string
	trackHex    string
	steelHex    string
	glassHex    string
	lightHex    string
	paintLin    [3]float32
	trackLin    [3]float32
	steelLin    [3]float32
	glassLin    [3]float32
	lightLin    [3]float32
}

func mbldIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbldNormalizeOptions(opts MeshBulldozerOptions) (mbldNormalizedOpts, error) {
	preset, err := ParseMeshBulldozerPreset(opts.Preset)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	def := mbldDefaultsForPreset(preset)

	resolveDim := func(name string, val, fallback float64) (float64, error) {
		if !mbldIsFinite(val) || val < 0 {
			return 0, fmt.Errorf("gen mesh bulldozer: %s must be finite and >= 0, got %v", name, val)
		}
		if val == 0 {
			val = fallback
		}
		if val < mbldMinDim || val > mbldMaxDim {
			return 0, fmt.Errorf("gen mesh bulldozer: %s must be in [%.1f, %.1f], got %v", name, mbldMinDim, mbldMaxDim, val)
		}
		return val, nil
	}

	length, err := resolveDim("length", opts.Length, def.length)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	width, err := resolveDim("width", opts.Width, def.width)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	height, err := resolveDim("height", opts.Height, def.height)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	bladeWidth, err := resolveDim("blade-width", opts.BladeWidth, def.bladeWidth*(width/def.width))
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	bladeHeight, err := resolveDim("blade-height", opts.BladeHeight, def.bladeHeight*(height/def.height))
	if err != nil {
		return mbldNormalizedOpts{}, err
	}

	if !mbldIsFinite(opts.BladeLift) || opts.BladeLift < 0 || opts.BladeLift > mbldMaxLift {
		return mbldNormalizedOpts{}, fmt.Errorf("gen mesh bulldozer: blade-lift must be finite and in [0, %.1f], got %v", mbldMaxLift, opts.BladeLift)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = DefaultMeshBulldozerSegments
	}
	if segments < mbldMinSegments || segments > mbldMaxSegments {
		return mbldNormalizedOpts{}, fmt.Errorf("gen mesh bulldozer: segments must be in [%d, %d], got %d", mbldMinSegments, mbldMaxSegments, segments)
	}

	resolveColor := func(name, raw, fallback string) (string, [3]float32, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		lin, cErr := ParseMeshBulldozerColor(s)
		if cErr != nil {
			return "", [3]float32{}, diag.Usagef("-%s: %v", name, cErr)
		}
		if !strings.HasPrefix(s, "#") {
			s = "#" + s
		}
		return strings.ToLower(s), lin, nil
	}

	paintHex, paintLin, err := resolveColor("paint-color", opts.PaintColor, def.paintColor)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	trackHex, trackLin, err := resolveColor("track-color", opts.TrackColor, def.trackColor)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	steelHex, steelLin, err := resolveColor("steel-color", opts.SteelColor, def.steelColor)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	glassHex, glassLin, err := resolveColor("glass-color", opts.GlassColor, def.glassColor)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}
	lightHex, lightLin, err := resolveColor("light-color", opts.LightColor, def.lightColor)
	if err != nil {
		return mbldNormalizedOpts{}, err
	}

	return mbldNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		bladeWidth:  bladeWidth,
		bladeHeight: bladeHeight,
		bladeLift:   opts.BladeLift,
		ripper:      opts.Ripper,
		segments:    segments,
		seed:        opts.Seed,
		paintHex:    paintHex,
		trackHex:    trackHex,
		steelHex:    steelHex,
		glassHex:    glassHex,
		lightHex:    lightHex,
		paintLin:    paintLin,
		trackLin:    trackLin,
		steelLin:    steelLin,
		glassLin:    glassLin,
		lightLin:    lightLin,
	}, nil
}

// BuildMeshBulldozer constructs a deterministic procedural heavy bulldozer as an in-memory scenemodel.Built.
func BuildMeshBulldozer(opts MeshBulldozerOptions) (*scenemodel.Built, MeshBulldozerReport, error) {
	cfg, err := mbldNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBulldozerReport{}, err
	}

	mats := &mbldPartSet{
		paint:  &mbldBuilder{},
		track:  &mbldBuilder{},
		steel:  &mbldBuilder{},
		chrome: &mbldBuilder{},
		glass:  &mbldBuilder{},
		light:  &mbldBuilder{},
	}
	rng := mbldNewRNG(cfg.seed)

	switch cfg.preset {
	case "crawler":
		mbldBuildCrawler(cfg, rng, mats)
	case "mining":
		mbldBuildMining(cfg, rng, mats)
	case "military":
		mbldBuildMilitary(cfg, rng, mats)
	case "wheeled":
		mbldBuildWheeled(cfg, rng, mats)
	case "wasteland":
		mbldBuildWasteland(cfg, rng, mats)
	}

	allBufs := []*mbldBuilder{mats.paint, mats.track, mats.steel, mats.chrome, mats.glass, mats.light}
	minY, maxY := mbldCombinedYRange(allBufs...)
	if math.IsInf(minY, 0) || math.IsNaN(minY) || maxY <= minY {
		return nil, MeshBulldozerReport{}, errors.New("gen mesh bulldozer: generated empty geometry")
	}

	// Ground strictly at Y = 0.
	if minY != 0 {
		for _, b := range allBufs {
			b.Translate(0, -minY, 0)
		}
	}

	paintMat, trackMat, steelMat, chromeMat, glassMat, lightMat := mbldBuildMaterials(cfg)
	type mbldSubSpec struct {
		buf *mbldBuilder
		mat scenemodel.Material
	}
	specs := []mbldSubSpec{
		{buf: mats.paint, mat: paintMat},
		{buf: mats.track, mat: trackMat},
		{buf: mats.steel, mat: steelMat},
		{buf: mats.chrome, mat: chromeMat},
		{buf: mats.glass, mat: glassMat},
		{buf: mats.light, mat: lightMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	for _, sp := range specs {
		if len(sp.buf.positions) == 0 || len(sp.buf.indices) == 0 {
			continue
		}
		mesh := sp.buf.ToRender3DMesh()
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	localBounds := math3d.AABBEmpty()
	for i := range parts {
		for _, p := range parts[i].Mesh.Positions {
			localBounds = localBounds.ExpandPoint(p)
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
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	root := scene3d.NewNode("main")
	dozerNode := scene3d.NewNode("bulldozer_" + cfg.preset)
	dozerNode.SetLocalBounds(localBounds)
	if err := root.AddChild(dozerNode); err != nil {
		return nil, MeshBulldozerReport{}, fmt.Errorf("gen mesh bulldozer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{dozerNode.Name: dozerNode},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   dozerNode,
				Object: dozerNode.Name,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshBulldozerReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		BladeWidth:  cfg.bladeWidth,
		BladeHeight: cfg.bladeHeight,
		BladeLift:   cfg.bladeLift,
		Ripper:      cfg.ripper,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		PaintColor:  cfg.paintHex,
		TrackColor:  cfg.trackHex,
		SteelColor:  cfg.steelHex,
		GlassColor:  cfg.glassHex,
		LightColor:  cfg.lightHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbldCleanVec3(bMin),
		BoundsMax:   mbldCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBulldozerGLB generates a procedural bulldozer and writes a deterministic GLB atomically to outPath.
func WriteMeshBulldozerGLB(outPath string, opts MeshBulldozerOptions) (MeshBulldozerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBulldozerReport{}, errors.New("gen mesh bulldozer: output path is required")
	}

	built, rep, err := BuildMeshBulldozer(opts)
	if err != nil {
		return MeshBulldozerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBulldozerReport{}, fmt.Errorf("gen mesh bulldozer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBulldozerReport{}, fmt.Errorf("gen mesh bulldozer: mkdir: %w", err)
	}
	if err := mbldWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBulldozerReport{}, fmt.Errorf("gen mesh bulldozer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mbldBuildMaterials(cfg mbldNormalizedOpts) (paint, track, steel, chrome, glass, light scenemodel.Material) {
	paintMetal := float32(0.24)
	paintRough := float32(0.42)
	trackMetal := float32(0.32)
	trackRough := float32(0.76)
	steelMetal := float32(0.82)
	steelRough := float32(0.42)
	chromeMetal := float32(0.95)
	chromeRough := float32(0.16)
	glassAlpha := float32(0.42)
	lightBoost := float32(2.2)

	switch cfg.preset {
	case "mining":
		paintMetal, paintRough = 0.28, 0.46
		steelMetal, steelRough = 0.84, 0.44
	case "military":
		paintMetal, paintRough = 0.18, 0.64
		steelMetal, steelRough = 0.72, 0.54
		lightBoost = 1.6
	case "wheeled":
		trackMetal, trackRough = 0.04, 0.84
	case "wasteland":
		paintMetal, paintRough = 0.38, 0.76
		trackMetal, trackRough = 0.45, 0.78
		steelMetal, steelRough = 0.76, 0.58
		chromeMetal, chromeRough = 0.82, 0.34
		glassAlpha = 0.55
		lightBoost = 2.6
	}

	paint = scenemodel.Material{
		Name:      "bulldozer_paint",
		BaseColor: math3d.Vec4{X: cfg.paintLin[0], Y: cfg.paintLin[1], Z: cfg.paintLin[2], W: 1},
		Metallic:  paintMetal,
		Roughness: paintRough,
		AlphaMode: render3d.AlphaOpaque,
	}
	track = scenemodel.Material{
		Name:      "bulldozer_track",
		BaseColor: math3d.Vec4{X: cfg.trackLin[0], Y: cfg.trackLin[1], Z: cfg.trackLin[2], W: 1},
		Metallic:  trackMetal,
		Roughness: trackRough,
		AlphaMode: render3d.AlphaOpaque,
	}
	steel = scenemodel.Material{
		Name:      "bulldozer_steel",
		BaseColor: math3d.Vec4{X: cfg.steelLin[0], Y: cfg.steelLin[1], Z: cfg.steelLin[2], W: 1},
		Metallic:  steelMetal,
		Roughness: steelRough,
		AlphaMode: render3d.AlphaOpaque,
	}
	chrome = scenemodel.Material{
		Name:      "bulldozer_chrome",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1},
		Metallic:  chromeMetal,
		Roughness: chromeRough,
		AlphaMode: render3d.AlphaOpaque,
	}
	glass = scenemodel.Material{
		Name:        "bulldozer_glass",
		BaseColor:   math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: glassAlpha},
		Metallic:    0.05,
		Roughness:   0.08,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	light = scenemodel.Material{
		Name:      "bulldozer_light",
		BaseColor: math3d.Vec4{X: cfg.lightLin[0], Y: cfg.lightLin[1], Z: cfg.lightLin[2], W: 1},
		Metallic:  0.0,
		Roughness: 0.14,
		Emissive: math3d.Vec3{
			X: cfg.lightLin[0] * lightBoost,
			Y: cfg.lightLin[1] * lightBoost,
			Z: cfg.lightLin[2] * lightBoost,
		},
		AlphaMode: render3d.AlphaOpaque,
	}
	return paint, track, steel, chrome, glass, light
}

// ---------------------------------------------------------------------------
// Geometry Builder & Primitives
// ---------------------------------------------------------------------------

type mbldPartSet struct {
	paint  *mbldBuilder
	track  *mbldBuilder
	steel  *mbldBuilder
	chrome *mbldBuilder
	glass  *mbldBuilder
	light  *mbldBuilder
}

type mbldVec3 struct {
	x, y, z float64
}

func mbldAdd(a, b mbldVec3) mbldVec3 { return mbldVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbldSub(a, b mbldVec3) mbldVec3 { return mbldVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbldScale(a mbldVec3, s float64) mbldVec3 { return mbldVec3{a.x * s, a.y * s, a.z * s} }

func mbldLerp(a, b mbldVec3, t float64) mbldVec3 {
	return mbldVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mbldCross(a, b mbldVec3) mbldVec3 {
	return mbldVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbldLen(a mbldVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbldNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbldUnit(a mbldVec3) mbldVec3 {
	nx, ny, nz := mbldNormalize3(a.x, a.y, a.z)
	return mbldVec3{nx, ny, nz}
}

func mbldOrthoBasis(axis mbldVec3) (mbldVec3, mbldVec3, mbldVec3) {
	w := mbldUnit(axis)
	ref := mbldVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbldVec3{1, 0, 0}
	}
	u := mbldUnit(mbldCross(ref, w))
	v := mbldUnit(mbldCross(w, u))
	return u, v, w
}

type mbldBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mbldBuilder) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbldNormalize3(nx, ny, nz)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mbldBuilder) AddTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mbldBuilder) AddFlatQuad(p0, p1, p2, p3 mbldVec3, u0, v0, u1, v1 float64) {
	e1 := mbldSub(p1, p0)
	e2 := mbldSub(p2, p0)
	n := mbldUnit(mbldCross(e1, e2))
	a := b.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	bb := b.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	c := b.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	d := b.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	b.AddTri(a, bb, c)
	b.AddTri(a, c, d)
}

func (b *mbldBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if (x1-x0) < 1e-7 || (y1-y0) < 1e-7 || (z1-z0) < 1e-7 {
		return
	}
	// +Z front
	b.AddFlatQuad(mbldVec3{x0, y0, z1}, mbldVec3{x1, y0, z1}, mbldVec3{x1, y1, z1}, mbldVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	b.AddFlatQuad(mbldVec3{x1, y0, z0}, mbldVec3{x0, y0, z0}, mbldVec3{x0, y1, z0}, mbldVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	b.AddFlatQuad(mbldVec3{x1, y0, z1}, mbldVec3{x1, y0, z0}, mbldVec3{x1, y1, z0}, mbldVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	b.AddFlatQuad(mbldVec3{x0, y0, z0}, mbldVec3{x0, y0, z1}, mbldVec3{x0, y1, z1}, mbldVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	b.AddFlatQuad(mbldVec3{x0, y1, z1}, mbldVec3{x1, y1, z1}, mbldVec3{x1, y1, z0}, mbldVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	b.AddFlatQuad(mbldVec3{x0, y0, z0}, mbldVec3{x1, y0, z0}, mbldVec3{x1, y0, z1}, mbldVec3{x0, y0, z1}, 0, 0, 1, 1)
}

func (b *mbldBuilder) AddOrientedBox(center, right, up, fwd mbldVec3, hx, hy, hz float64) {
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	r := mbldUnit(right)
	u := mbldUnit(up)
	f := mbldUnit(fwd)
	pt := func(sx, sy, sz float64) mbldVec3 {
		return mbldAdd(center,
			mbldAdd(mbldScale(r, sx*hx),
				mbldAdd(mbldScale(u, sy*hy), mbldScale(f, sz*hz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	b.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +fwd
	b.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -fwd
	b.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +right
	b.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -right
	b.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +up
	b.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -up
}

// addBeam creates a rectangular beam connecting p0 to p1 with cross-section (width, height).
func (b *mbldBuilder) AddBeam(p0, p1 mbldVec3, width, height float64) {
	dir := mbldSub(p1, p0)
	l := mbldLen(dir)
	if l < 1e-7 {
		return
	}
	f := mbldScale(dir, 1.0/l)
	ref := mbldVec3{0, 1, 0}
	if math.Abs(f.y) > 0.94 {
		ref = mbldVec3{1, 0, 0}
	}
	r := mbldUnit(mbldCross(ref, f))
	u := mbldUnit(mbldCross(f, r))
	center := mbldLerp(p0, p1, 0.5)
	b.AddOrientedBox(center, r, u, f, width*0.5, height*0.5, l*0.5)
}

// addSlopedPrism creates a hexahedron with bottom rectangle at y0 and top rectangle at y1.
func (b *mbldBuilder) addSlopedPrism(bx0, bz0, bx1, bz1, y0, tx0, tz0, tx1, tz1, y1 float64) {
	p000 := mbldVec3{bx0, y0, bz0}
	p100 := mbldVec3{bx1, y0, bz0}
	p101 := mbldVec3{bx1, y0, bz1}
	p001 := mbldVec3{bx0, y0, bz1}

	p010 := mbldVec3{tx0, y1, tz0}
	p110 := mbldVec3{tx1, y1, tz0}
	p111 := mbldVec3{tx1, y1, tz1}
	p011 := mbldVec3{tx0, y1, tz1}

	b.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // front (+Z)
	b.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // back (-Z)
	b.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // right (+X)
	b.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // left (-X)
	b.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // top (+Y)
	b.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // bottom (-Y)
}

// addCylinder creates an oriented frustum/cylinder from p0 to p1 with radii r0, r1.
func (b *mbldBuilder) AddCylinder(p0, p1 mbldVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, cap0, cap1 bool) {
	axis := mbldSub(p1, p0)
	length := mbldLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mbldOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mbldVec3, rad, angle float64) mbldVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mbldAdd(base, mbldAdd(mbldScale(uAxis, rad*c), mbldScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mbldVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mbldAdd(mbldScale(uAxis, c), mbldScale(vAxis, s))
		return mbldUnit(mbldAdd(mbldScale(radDir, nr), mbldScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		pa := ringPt(p0, r0, t0)
		pb := ringPt(p0, r0, t1)
		pc := ringPt(p1, r1, t1)
		pd := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := b.AddVertex(pa.x, pa.y, pa.z, n.x, n.y, n.z, u0, 0)
			vb := b.AddVertex(pb.x, pb.y, pb.z, n.x, n.y, n.z, u1, 0)
			vc := b.AddVertex(pc.x, pc.y, pc.z, n.x, n.y, n.z, u1, 1)
			vd := b.AddVertex(pd.x, pd.y, pd.z, n.x, n.y, n.z, u0, 1)
			b.AddTri(va, vb, vc)
			b.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := b.AddVertex(pa.x, pa.y, pa.z, n0.x, n0.y, n0.z, u0, 0)
			vb := b.AddVertex(pb.x, pb.y, pb.z, n1.x, n1.y, n1.z, u1, 0)
			vc := b.AddVertex(pc.x, pc.y, pc.z, n1.x, n1.y, n1.z, u1, 1)
			vd := b.AddVertex(pd.x, pd.y, pd.z, n0.x, n0.y, n0.z, u0, 1)
			b.AddTri(va, vb, vc)
			b.AddTri(va, vc, vd)
		}
	}

	if cap0 && r0 > 1e-6 {
		nStart := mbldScale(wAxis, -1)
		center := b.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = b.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			b.AddTri(center, ring[s+1], ring[s])
		}
	}
	if cap1 && r1 > 1e-6 {
		center := b.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = b.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			b.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func (b *mbldBuilder) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range b.positions {
		b.positions[i].X += fx
		b.positions[i].Y += fy
		b.positions[i].Z += fz
	}
}

func (b *mbldBuilder) ToRender3DMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

func mbldCombinedYRange(bufs ...*mbldBuilder) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bufs {
		for _, p := range b.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// ---------------------------------------------------------------------------
// Shared Mechanical Sub-Assemblies
// ---------------------------------------------------------------------------

// mbldAddHydraulicActuator builds a hydraulic cylinder barrel (steel) + chrome piston rod + end pins.
func mbldAddHydraulicActuator(steel, chrome *mbldBuilder, p0, p1 mbldVec3, barrelR, rodR, barrelFrac float64, segs int) {
	cSegs := segs
	if cSegs > 14 {
		cSegs = 14
	}
	if cSegs < 8 {
		cSegs = 8
	}
	mid := mbldLerp(p0, p1, barrelFrac)
	collar := mbldLerp(p0, p1, math.Min(barrelFrac+0.04, 0.96))
	// Outer painted/steel cylinder barrel
	steel.AddCylinder(p0, mid, barrelR, barrelR, cSegs, 0, false, true, true)
	steel.AddCylinder(mid, collar, barrelR*1.12, barrelR*1.12, cSegs, 0, false, true, true)
	// Gleaming chrome piston rod
	chrome.AddCylinder(collar, p1, rodR, rodR, cSegs, 0, false, false, true)
	// End clevis bosses
	steel.AddCylinder(
		mbldVec3{p0.x - barrelR*1.2, p0.y, p0.z},
		mbldVec3{p0.x + barrelR*1.2, p0.y, p0.z},
		barrelR*0.75, barrelR*0.75, 8, 0, false, true, true)
	steel.AddCylinder(
		mbldVec3{p1.x - rodR*1.5, p1.y, p1.z},
		mbldVec3{p1.x + rodR*1.5, p1.y, p1.z},
		rodR*1.25, rodR*1.25, 8, 0, false, true, true)
}

type mbldTrackSpec struct {
	centerX    float64
	zRear      float64
	zFront     float64
	trackW     float64
	bottomY    float64
	topY       float64
	highDrive  bool // true: triangular elevated sprocket (CAT D8/D11 style); false: oval crawler track
	grousers   int
	rollers    int
	segs       int
	phaseShift float64
}

// mbldAddCaterpillarTrack builds a complete left or right tracked undercarriage:
// roller beam, drive sprocket with teeth, front idler, bottom road rollers, track belt, and raised grouser shoes.
func mbldAddCaterpillarTrack(mats *mbldPartSet, sp mbldTrackSpec) {
	cx := sp.centerX
	hw := sp.trackW * 0.5
	trackLen := sp.zFront - sp.zRear
	if trackLen <= 0.1 {
		return
	}

	wheelSegs := sp.segs
	if wheelSegs < 10 {
		wheelSegs = 10
	}

	rollerR := (sp.topY - sp.bottomY) * 0.22
	if !sp.highDrive {
		rollerR = (sp.topY - sp.bottomY) * 0.38
	}
	beltThick := math.Max(0.055, (sp.topY-sp.bottomY)*0.075)
	grouserH := beltThick * 0.55
	grouserD := math.Max(0.06, trackLen/float64(sp.grousers)*0.34)

	// Build closed 2D loop of (y, z) waypoints for the outer track path.
	type pt2 struct{ y, z float64 }
	var loop []pt2

	yGround := sp.bottomY + grouserH
	if sp.highDrive {
		// Triangular high-drive track path: elevated central-rear drive sprocket, front & rear ground idlers.
		sprocketY := sp.topY - rollerR*0.95
		sprocketZ := sp.zRear + trackLen*0.36
		idlerR := rollerR * 1.05
		frontIdlerY := yGround + idlerR
		rearIdlerY := yGround + idlerR
		frontIdlerZ := sp.zFront - idlerR
		rearIdlerZ := sp.zRear + idlerR

		// Sprocket wheel + hub + teeth
		mats.steel.AddCylinder(
			mbldVec3{cx - hw*0.72, sprocketY, sprocketZ},
			mbldVec3{cx + hw*0.72, sprocketY, sprocketZ},
			rollerR*1.08, rollerR*1.08, wheelSegs, 0, false, true, true)
		mats.chrome.AddCylinder(
			mbldVec3{cx - hw*0.86, sprocketY, sprocketZ},
			mbldVec3{cx + hw*0.86, sprocketY, sprocketZ},
			rollerR*0.42, rollerR*0.42, 10, 0, false, true, true)
		// Front & rear ground idlers
		for _, iz := range []float64{frontIdlerZ, rearIdlerZ} {
			mats.steel.AddCylinder(
				mbldVec3{cx - hw*0.70, frontIdlerY, iz},
				mbldVec3{cx + hw*0.70, frontIdlerY, iz},
				idlerR*0.92, idlerR*0.92, wheelSegs, 0, false, true, true)
			mats.chrome.AddCylinder(
				mbldVec3{cx - hw*0.82, frontIdlerY, iz},
				mbldVec3{cx + hw*0.82, frontIdlerY, iz},
				idlerR*0.34, idlerR*0.34, 8, 0, false, true, true)
		}

		// Heavy roller frame beam between idlers & angled struts up to sprocket
		beamH := idlerR * 0.85
		mats.steel.AddBox(cx-hw*0.58, frontIdlerY-beamH*0.45, rearIdlerZ, cx+hw*0.58, frontIdlerY+beamH*0.55, frontIdlerZ)
		mats.steel.AddBeam(mbldVec3{cx, frontIdlerY, rearIdlerZ + idlerR*0.4}, mbldVec3{cx, sprocketY, sprocketZ}, hw*0.95, beamH*0.7)
		mats.steel.AddBeam(mbldVec3{cx, frontIdlerY, frontIdlerZ - idlerR*0.4}, mbldVec3{cx, sprocketY, sprocketZ}, hw*0.95, beamH*0.7)

		// Bottom road rollers
		for i := 0; i < sp.rollers; i++ {
			t := float64(i+1) / float64(sp.rollers+1)
			rz := rearIdlerZ + (frontIdlerZ-rearIdlerZ)*t
			ry := yGround + idlerR*0.55
			mats.track.AddCylinder(
				mbldVec3{cx - hw*0.76, ry, rz},
				mbldVec3{cx + hw*0.76, ry, rz},
				idlerR*0.52, idlerR*0.52, 10, 0, false, true, true)
		}

		// Construct smooth-cornered triangular track loop (CCW in YZ plane: bottom -> front -> top sprocket -> rear).
		addArc := func(cy, cz, r, a0, a1 float64, steps int) {
			for i := 0; i <= steps; i++ {
				a := a0 + (a1-a0)*float64(i)/float64(steps)
				loop = append(loop, pt2{y: cy + r*math.Sin(a), z: cz + r*math.Cos(a)})
			}
		}
		// Front idler arc: from bottom (-pi/2) to front-upper (+0.42 rad)
		addArc(frontIdlerY, frontIdlerZ, idlerR, -math.Pi*0.5, 0.45, 5)
		// Top sprocket arc: from front-upper (+0.45) to rear-upper (pi - 0.55)
		addArc(sprocketY, sprocketZ, rollerR*1.12, 0.45, math.Pi-0.55, 6)
		// Rear idler arc: from rear-upper (pi - 0.55) to bottom (1.5*pi)
		addArc(rearIdlerY, rearIdlerZ, idlerR, math.Pi-0.55, math.Pi*1.5, 5)
	} else {
		// Oval crawler track path: rear drive sprocket, front tensioner idler, top carrier rollers, bottom rollers.
		endR := (sp.topY - yGround) * 0.5
		cy := yGround + endR
		frontZ := sp.zFront - endR
		rearZ := sp.zRear + endR

		// Front idler & rear drive sprocket
		for _, iz := range []float64{frontZ, rearZ} {
			mats.steel.AddCylinder(
				mbldVec3{cx - hw*0.72, cy, iz},
				mbldVec3{cx + hw*0.72, cy, iz},
				endR*0.88, endR*0.88, wheelSegs, 0, false, true, true)
			mats.chrome.AddCylinder(
				mbldVec3{cx - hw*0.84, cy, iz},
				mbldVec3{cx + hw*0.84, cy, iz},
				endR*0.34, endR*0.34, 8, 0, false, true, true)
		}
		// Longitudinal roller frame beam
		mats.steel.AddBox(cx-hw*0.56, cy-endR*0.42, rearZ, cx+hw*0.56, cy+endR*0.36, frontZ)
		// Bottom road rollers & top carrier rollers
		for i := 0; i < sp.rollers; i++ {
			t := float64(i+1) / float64(sp.rollers+1)
			rz := rearZ + (frontZ-rearZ)*t
			mats.track.AddCylinder(
				mbldVec3{cx - hw*0.76, yGround + endR*0.36, rz},
				mbldVec3{cx + hw*0.76, yGround + endR*0.36, rz},
				endR*0.34, endR*0.34, 10, 0, false, true, true)
		}
		for i := 0; i < 2; i++ {
			t := 0.30 + 0.40*float64(i)
			rz := rearZ + (frontZ-rearZ)*t
			mats.steel.AddCylinder(
				mbldVec3{cx - hw*0.66, sp.topY - endR*0.30, rz},
				mbldVec3{cx + hw*0.66, sp.topY - endR*0.30, rz},
				endR*0.24, endR*0.24, 8, 0, false, true, true)
		}

		// Oval loop
		addArc := func(cz, a0, a1 float64, steps int) {
			for i := 0; i <= steps; i++ {
				a := a0 + (a1-a0)*float64(i)/float64(steps)
				loop = append(loop, pt2{y: cy + endR*math.Sin(a), z: cz + endR*math.Cos(a)})
			}
		}
		addArc(frontZ, -math.Pi*0.5, math.Pi*0.5, 7)
		addArc(rearZ, math.Pi*0.5, math.Pi*1.5, 7)
	}

	// Build continuous track belt segments along loop.
	nPts := len(loop)
	cumLen := make([]float64, nPts+1)
	for i := 0; i < nPts; i++ {
		p0 := loop[i]
		p1 := loop[(i+1)%nPts]
		dy := p1.y - p0.y
		dz := p1.z - p0.z
		segLen := math.Hypot(dy, dz)
		cumLen[i+1] = cumLen[i] + segLen
		if segLen < 1e-6 {
			continue
		}
		// Tangent in YZ plane, outward normal points away from loop interior.
		ty, tz := dy/segLen, dz/segLen
		// For CCW loop (bottom->front->top->rear), right-hand normal (tz, -ty) points outward!
		ny, nz := tz, -ty
		midY := 0.5*(p0.y+p1.y) - ny*beltThick*0.45
		midZ := 0.5*(p0.z+p1.z) - nz*beltThick*0.45

		mats.track.AddOrientedBox(
			mbldVec3{cx, midY, midZ},
			mbldVec3{1, 0, 0},
			mbldVec3{0, ny, nz},
			mbldVec3{0, ty, tz},
			hw, beltThick*0.5, segLen*0.52,
		)
	}

	// Place evenly spaced grouser shoes around the track perimeter.
	totalPerim := cumLen[nPts]
	if totalPerim > 0 && sp.grousers > 0 {
		for g := 0; g < sp.grousers; g++ {
			s := math.Mod((float64(g)+sp.phaseShift)/float64(sp.grousers)*totalPerim, totalPerim)
			// Find segment containing arc length s.
			idx := 0
			for idx < nPts-1 && cumLen[idx+1] < s {
				idx++
			}
			segLen := cumLen[idx+1] - cumLen[idx]
			if segLen < 1e-6 {
				continue
			}
			frac := (s - cumLen[idx]) / segLen
			p0 := loop[idx]
			p1 := loop[(idx+1)%nPts]
			py := p0.y + (p1.y-p0.y)*frac
			pz := p0.z + (p1.z-p0.z)*frac
			ty, tz := (p1.y-p0.y)/segLen, (p1.z-p0.z)/segLen
			ny, nz := tz, -ty
			// Raised grouser bar protruding outward from track pad.
			mats.track.AddOrientedBox(
				mbldVec3{cx, py + ny*grouserH*0.45, pz + nz*grouserH*0.45},
				mbldVec3{1, 0, 0},
				mbldVec3{0, ny, nz},
				mbldVec3{0, ty, tz},
				hw*1.02, grouserH*0.55, grouserD*0.5,
			)
		}
	}
}

type mbldBladeSpec struct {
	zMount      float64 // rear pivot Z of push arms on track frame
	yMount      float64 // vertical pivot Y of push arms
	zBlade      float64 // front Z of blade cutting edge
	width       float64
	height      float64
	lift        float64
	armX        float64 // half-spacing of twin push arms
	cylTopY     float64 // upper lift cylinder anchor Y on hood/front frame
	cylTopZ     float64 // upper lift cylinder anchor Z
	uBladeWings bool    // oversized angled U-blade side wings (mining)
	mineTines   bool    // reinforced mine-clearing tines & debris shield (military)
	spikedRam   bool    // V-wedge spiked ram-plow (wasteland)
	angled      bool    // slightly angled C-frame dozer blade (wheeled)
	segs        int
}

// mbldAddDozerBlade builds the curved steel dozer blade, cutting edge, rear ribs, twin push arms,
// diagonal brace struts, and twin hydraulic lift cylinders.
func mbldAddDozerBlade(mats *mbldPartSet, sp mbldBladeSpec, rng *mbldRNG) {
	halfW := sp.width * 0.5
	bladeH := sp.height
	baseY := sp.lift
	curveDepth := bladeH * 0.24
	plateThick := math.Max(0.06, bladeH*0.055)

	angleRad := 0.0
	if sp.angled {
		angleRad = 0.14
	}
	cosA, sinA := math.Cos(angleRad), math.Sin(angleRad)

	// Map local blade (lx, ly, lz) -> world (x, y, z) with optional angle or wasteland V-wedge.
	toWorld := func(lx, ly, lz float64) mbldVec3 {
		zOff := lz
		if sp.spikedRam {
			// V-wedge plow: center projects forward, sides sweep back.
			zOff += (1.0 - math.Abs(lx)/halfW) * bladeH * 0.34
		}
		wx := lx*cosA + zOff*sinA
		wz := sp.zBlade - lx*sinA + zOff*cosA
		return mbldVec3{wx, baseY + ly, wz}
	}

	// Curved concave blade face composed of vertical strips across X and curved strips along Y.
	xCols := 8
	if sp.uBladeWings {
		xCols = 10
	}
	yRows := 6
	for ix := 0; ix < xCols; ix++ {
		u0 := float64(ix) / float64(xCols)
		u1 := float64(ix+1) / float64(xCols)
		lx0 := -halfW + u0*sp.width
		lx1 := -halfW + u1*sp.width

		// U-blade side wings angle forward at the outer 22% of width.
		wingZ := func(lx float64) float64 {
			if !sp.uBladeWings {
				return 0
			}
			ax := math.Abs(lx) / halfW
			if ax <= 0.72 {
				return 0
			}
			return (ax - 0.72) / 0.28 * (bladeH * 0.32)
		}

		for iy := 0; iy < yRows; iy++ {
			v0 := float64(iy) / float64(yRows)
			v1 := float64(iy+1) / float64(yRows)
			// Parabolic scoop curvature: bottom & top lean forward, middle scoops back.
			c0 := -curveDepth * 4.0 * v0 * (1.0 - v0)
			c1 := -curveDepth * 4.0 * v1 * (1.0 - v1)
			// Top edge leans slightly forward to hold earth.
			c0 += v0 * bladeH * 0.08
			c1 += v1 * bladeH * 0.08

			ly0 := v0 * bladeH
			ly1 := v1 * bladeH

			// Front face
			f00 := toWorld(lx0, ly0, c0+wingZ(lx0))
			f10 := toWorld(lx1, ly0, c0+wingZ(lx1))
			f11 := toWorld(lx1, ly1, c1+wingZ(lx1))
			f01 := toWorld(lx0, ly1, c1+wingZ(lx0))
			// Back face
			b00 := toWorld(lx0, ly0, c0+wingZ(lx0)-plateThick)
			b10 := toWorld(lx1, ly0, c0+wingZ(lx1)-plateThick)
			b11 := toWorld(lx1, ly1, c1+wingZ(lx1)-plateThick)
			b01 := toWorld(lx0, ly1, c1+wingZ(lx0)-plateThick)

			mats.steel.AddFlatQuad(f00, f10, f11, f01, u0, v0, u1, v1)
			mats.steel.AddFlatQuad(b10, b00, b01, b11, u0, v0, u1, v1)
			if iy == 0 {
				mats.steel.AddFlatQuad(b00, b10, f10, f00, u0, 0, u1, 1)
			}
			if iy == yRows-1 {
				mats.steel.AddFlatQuad(f01, f11, b11, b01, u0, 0, u1, 1)
			}
			if ix == 0 {
				mats.steel.AddFlatQuad(b00, f00, f01, b01, 0, v0, 1, v1)
			}
			if ix == xCols-1 {
				mats.steel.AddFlatQuad(f10, b10, b11, f11, 0, v0, 1, v1)
			}
		}
	}

	// Hardened bottom cutting edge bar
	ce0 := toWorld(-halfW*1.01, bladeH*0.03, plateThick*0.35)
	ce1 := toWorld(halfW*1.01, bladeH*0.03, plateThick*0.35)
	mats.chrome.AddBeam(ce0, ce1, bladeH*0.055, bladeH*0.075)

	// Side end-bit cheek plates
	for _, sx := range []float64{-1, 1} {
		lx := sx * halfW
		pBot := toWorld(lx, bladeH*0.12, -plateThick*0.4)
		pTop := toWorld(lx, bladeH*0.92, -plateThick*0.4)
		mats.steel.AddBeam(pBot, pTop, plateThick*1.6, bladeH*0.20)
	}

	// Rear structural box ribs & horizontal torque tube
	ribCount := 4
	if sp.uBladeWings {
		ribCount = 6
	}
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		lx := -halfW*0.76 + t*(sp.width*0.76)
		pBot := toWorld(lx, bladeH*0.14, -curveDepth-plateThick*1.4)
		pTop := toWorld(lx, bladeH*0.88, -curveDepth-plateThick*1.2)
		mats.steel.AddBeam(pBot, pTop, plateThick*1.4, plateThick*2.6)
	}
	// Upper & lower rear horizontal box beams
	mats.steel.AddBeam(
		toWorld(-halfW*0.86, bladeH*0.26, -curveDepth-plateThick*1.6),
		toWorld(halfW*0.86, bladeH*0.26, -curveDepth-plateThick*1.6),
		plateThick*2.2, plateThick*2.2)
	mats.steel.AddBeam(
		toWorld(-halfW*0.86, bladeH*0.76, -curveDepth-plateThick*1.3),
		toWorld(halfW*0.86, bladeH*0.76, -curveDepth-plateThick*1.3),
		plateThick*2.0, plateThick*2.0)

	// Top spill guard rack for mining/crawler
	if sp.uBladeWings {
		guardH := bladeH * 0.22
		pL := toWorld(-halfW*0.72, bladeH+guardH, 0)
		pR := toWorld(halfW*0.72, bladeH+guardH, 0)
		mats.steel.AddBeam(pL, pR, plateThick*1.1, plateThick*1.1)
		for i := 0; i <= 6; i++ {
			lx := -halfW*0.72 + float64(i)/6.0*(sp.width*0.72)
			mats.steel.AddBeam(toWorld(lx, bladeH, 0), toWorld(lx, bladeH+guardH, 0), plateThick*0.9, plateThick*0.9)
		}
	}

	// Military mine-clearing plow tines & upper armor debris shield
	if sp.mineTines {
		tineCount := 7
		for i := 0; i < tineCount; i++ {
			t := float64(i) / float64(tineCount-1)
			lx := -halfW*0.84 + t*(sp.width*0.84)
			pBase := toWorld(lx, bladeH*0.12, plateThick*0.4)
			pTip := toWorld(lx, bladeH*0.03, bladeH*0.48)
			mats.steel.AddBeam(pBase, pTip, bladeH*0.06, bladeH*0.10)
			mats.chrome.AddCylinder(pTip, toWorld(lx, bladeH*0.02, bladeH*0.58), bladeH*0.04, 0.008, 6, 0, true, true, true)
		}
		// Upper armored debris shield
		mats.paint.AddBeam(
			toWorld(-halfW*0.92, bladeH*1.10, -plateThick*0.2),
			toWorld(halfW*0.92, bladeH*1.10, -plateThick*0.2),
			plateThick*1.2, bladeH*0.22)
	}

	// Wasteland spiked ram teeth along top & front
	if sp.spikedRam {
		spikeCount := 9
		for i := 0; i < spikeCount; i++ {
			t := float64(i) / float64(spikeCount-1)
			lx := -halfW*0.90 + t*(sp.width*0.90)
			jLen := bladeH * (0.28 + rng.Float64()*0.18)
			// Forward jagged ram spikes
			pBase := toWorld(lx, bladeH*0.30+(float64(i%2)*bladeH*0.32), plateThick*0.3)
			pTip := toWorld(lx, bladeH*0.28+(float64(i%2)*bladeH*0.34), jLen+plateThick*0.3)
			mats.steel.AddCylinder(pBase, pTip, bladeH*0.055, 0.01, 6, rng.Float64()*math.Pi, true, true, true)
			// Top crown spikes
			tBase := toWorld(lx, bladeH*0.98, 0)
			tTip := toWorld(lx+(rng.Float64()-0.5)*0.08, bladeH+jLen*0.72, 0.06)
			mats.steel.AddCylinder(tBase, tTip, bladeH*0.045, 0.01, 5, rng.Float64()*math.Pi, true, true, true)
		}
	}

	// Twin heavy push arms, diagonal brace struts, and twin hydraulic lift cylinders
	for _, sx := range []float64{-1, 1} {
		armRear := mbldVec3{sx * sp.armX, sp.yMount, sp.zMount}
		armFront := toWorld(sx*math.Min(sp.armX*1.08, halfW*0.78), bladeH*0.24, -curveDepth-plateThick*1.6)
		mats.steel.AddBeam(armRear, armFront, bladeH*0.13, bladeH*0.16)

		// Rear trunnion ball joint
		mats.chrome.AddCylinder(
			mbldVec3{armRear.x - bladeH*0.08, armRear.y, armRear.z},
			mbldVec3{armRear.x + bladeH*0.08, armRear.y, armRear.z},
			bladeH*0.09, bladeH*0.09, 10, 0, false, true, true)

		// Diagonal pitch/tilt strut from mid-arm to upper blade
		midArm := mbldLerp(armRear, armFront, 0.45)
		upperBlade := toWorld(sx*math.Min(sp.armX*0.95, halfW*0.70), bladeH*0.78, -curveDepth-plateThick*1.4)
		mbldAddHydraulicActuator(mats.steel, mats.chrome, midArm, upperBlade, bladeH*0.052, bladeH*0.032, 0.56, sp.segs)

		// Diagonal sway bar toward center
		swayInner := toWorld(sx*halfW*0.22, bladeH*0.26, -curveDepth-plateThick*1.6)
		mats.steel.AddBeam(mbldLerp(armRear, armFront, 0.55), swayInner, bladeH*0.075, bladeH*0.075)

		// Vertical/angled hydraulic lift cylinder from front hood yoke to blade
		cylTop := mbldVec3{sx * (sp.armX * 0.46), sp.cylTopY, sp.cylTopZ}
		cylBot := toWorld(sx*(sp.armX*0.46), bladeH*0.48, -curveDepth-plateThick*1.5)
		mbldAddHydraulicActuator(mats.paint, mats.chrome, cylTop, cylBot, bladeH*0.068, bladeH*0.040, 0.54, sp.segs)
	}
}

type mbldCabSpec struct {
	zRear      float64
	zFront     float64
	width      float64
	floorY     float64
	roofY      float64
	slatArmor  bool // military slat-armor bar cage around cab
	rollSpikes bool // wasteland exposed roll-cage & spikes
	lightBar   bool // extra mining roof floodlight bar
	segs       int
}

// mbldAddOperatorCab builds the ROPS cab frame, tinted glazing, interior seat/controls,
// work floodlights, and amber roof beacon.
func mbldAddOperatorCab(mats *mbldPartSet, sp mbldCabSpec, rng *mbldRNG) {
	hw := sp.width * 0.5
	cabH := sp.roofY - sp.floorY
	if cabH <= 0.2 {
		return
	}
	postR := math.Max(0.055, sp.width*0.045)
	roofThick := math.Max(0.09, cabH*0.09)
	sillH := cabH * 0.28

	// Lower cab tub/sill
	mats.paint.AddBox(-hw, sp.floorY, sp.zRear, hw, sp.floorY+sillH, sp.zFront)

	// 4 ROPS structural corner pillars (slightly tapered inward toward roof)
	topHW := hw * 0.92
	topZRear := sp.zRear + (sp.zFront-sp.zRear)*0.06
	topZFront := sp.zFront - (sp.zFront-sp.zRear)*0.10

	cornersBot := [4]mbldVec3{
		{-hw + postR*0.6, sp.floorY + sillH, sp.zRear + postR*0.6},
		{hw - postR*0.6, sp.floorY + sillH, sp.zRear + postR*0.6},
		{hw - postR*0.6, sp.floorY + sillH, sp.zFront - postR*0.6},
		{-hw + postR*0.6, sp.floorY + sillH, sp.zFront - postR*0.6},
	}
	cornersTop := [4]mbldVec3{
		{-topHW + postR*0.6, sp.roofY - roofThick, topZRear + postR*0.6},
		{topHW - postR*0.6, sp.roofY - roofThick, topZRear + postR*0.6},
		{topHW - postR*0.6, sp.roofY - roofThick, topZFront - postR*0.6},
		{-topHW + postR*0.6, sp.roofY - roofThick, topZFront - postR*0.6},
	}
	for i := 0; i < 4; i++ {
		mats.paint.AddBeam(cornersBot[i], cornersTop[i], postR*1.5, postR*1.5)
	}

	// Heavy ROPS canopy roof with slight sun visor overhang at front
	mats.paint.addSlopedPrism(
		-topHW*1.04, topZRear-0.06, topHW*1.04, topZFront+0.14, sp.roofY-roofThick,
		-topHW*0.96, topZRear, topHW*0.96, topZFront+0.06, sp.roofY,
	)

	// Glazed tinted cab windows (front, rear, left, right)
	winY0 := sp.floorY + sillH + postR*0.3
	winY1 := sp.roofY - roofThick - postR*0.3
	glassInset := postR * 0.45
	// Front windshield
	mats.glass.AddFlatQuad(
		mbldVec3{-hw + glassInset, winY0, sp.zFront - glassInset},
		mbldVec3{hw - glassInset, winY0, sp.zFront - glassInset},
		mbldVec3{topHW - glassInset, winY1, topZFront - glassInset},
		mbldVec3{-topHW + glassInset, winY1, topZFront - glassInset},
		0, 0, 1, 1)
	// Rear window
	mats.glass.AddFlatQuad(
		mbldVec3{hw - glassInset, winY0, sp.zRear + glassInset},
		mbldVec3{-hw + glassInset, winY0, sp.zRear + glassInset},
		mbldVec3{-topHW + glassInset, winY1, topZRear + glassInset},
		mbldVec3{topHW - glassInset, winY1, topZRear + glassInset},
		0, 0, 1, 1)
	// Right window
	mats.glass.AddFlatQuad(
		mbldVec3{hw - glassInset, winY0, sp.zFront - glassInset},
		mbldVec3{hw - glassInset, winY0, sp.zRear + glassInset},
		mbldVec3{topHW - glassInset, winY1, topZRear + glassInset},
		mbldVec3{topHW - glassInset, winY1, topZFront - glassInset},
		0, 0, 1, 1)
	// Left window
	mats.glass.AddFlatQuad(
		mbldVec3{-hw + glassInset, winY0, sp.zRear + glassInset},
		mbldVec3{-hw + glassInset, winY0, sp.zFront - glassInset},
		mbldVec3{-topHW + glassInset, winY1, topZFront - glassInset},
		mbldVec3{-topHW + glassInset, winY1, topZRear + glassInset},
		0, 0, 1, 1)

	// Interior operator seat & dual control levers (visible through tinted glass)
	seatZ := sp.zRear + (sp.zFront-sp.zRear)*0.38
	mats.track.AddBox(-sp.width*0.18, sp.floorY+sillH*0.4, seatZ-0.18, sp.width*0.18, sp.floorY+sillH*0.95, seatZ+0.18)
	mats.track.AddBox(-sp.width*0.17, sp.floorY+sillH*0.95, seatZ-0.20, sp.width*0.17, sp.floorY+cabH*0.66, seatZ-0.08)
	// Control console & joysticks
	consoleZ := sp.zFront - (sp.zFront-sp.zRear)*0.22
	mats.track.AddBox(-sp.width*0.24, sp.floorY+sillH*0.5, consoleZ-0.12, sp.width*0.24, sp.floorY+sillH*1.15, consoleZ+0.12)
	for _, sx := range []float64{-0.12, 0.12} {
		mats.chrome.AddCylinder(
			mbldVec3{sx * sp.width, sp.floorY + sillH*1.1, consoleZ},
			mbldVec3{sx * sp.width, sp.floorY + sillH*1.45, consoleZ - 0.06},
			0.018, 0.018, 6, 0, false, true, true)
	}

	// Amber rotating roof beacon (pedestal + glowing dome)
	beaconZ := topZRear + (topZFront-topZRear)*0.45
	beaconR := math.Max(0.065, sp.width*0.048)
	beaconH := beaconR * 1.9
	mats.steel.AddCylinder(
		mbldVec3{0, sp.roofY, beaconZ},
		mbldVec3{0, sp.roofY + beaconH*0.35, beaconZ},
		beaconR*1.12, beaconR*1.04, 10, 0, false, true, true)
	mats.light.AddCylinder(
		mbldVec3{0, sp.roofY + beaconH*0.35, beaconZ},
		mbldVec3{0, sp.roofY + beaconH*0.95, beaconZ},
		beaconR*0.95, beaconR*0.78, 12, 0, false, false, true)
	mats.steel.AddCylinder(
		mbldVec3{0, sp.roofY + beaconH*0.95, beaconZ},
		mbldVec3{0, sp.roofY + beaconH, beaconZ},
		beaconR*0.78, beaconR*0.45, 10, 0, false, false, true)

	// Roof-mounted forward & rear work floodlights
	lampCount := 2
	if sp.lightBar {
		lampCount = 4
	}
	lampW := math.Max(0.11, sp.width*0.09)
	lampH := lampW * 0.72
	for i := 0; i < lampCount; i++ {
		var lx float64
		if lampCount == 2 {
			lx = (float64(i)*2 - 1) * topHW * 0.62
		} else {
			lx = -topHW*0.72 + float64(i)/float64(lampCount-1)*(topHW*1.44)
		}
		// Forward roof lamp housing + emissive lens
		mats.steel.AddBox(lx-lampW*0.5, sp.roofY-roofThick*0.1, topZFront+0.02, lx+lampW*0.5, sp.roofY+lampH, topZFront+0.12)
		mats.light.AddBox(lx-lampW*0.40, sp.roofY+lampH*0.12, topZFront+0.115, lx+lampW*0.40, sp.roofY+lampH*0.88, topZFront+0.145)
	}
	// Rear roof work lamps
	for _, sx := range []float64{-1, 1} {
		lx := sx * topHW * 0.58
		mats.steel.AddBox(lx-lampW*0.45, sp.roofY-roofThick*0.1, topZRear-0.10, lx+lampW*0.45, sp.roofY+lampH*0.85, topZRear)
		mats.light.AddBox(lx-lampW*0.36, sp.roofY+lampH*0.10, topZRear-0.125, lx+lampW*0.36, sp.roofY+lampH*0.74, topZRear-0.095)
	}

	// Military slat-armor cab cage
	if sp.slatArmor {
		cagePad := 0.14
		barT := 0.032
		slats := 5
		for i := 0; i < slats; i++ {
			t := float64(i) / float64(slats-1)
			y := winY0 + t*(winY1-winY0)
			// Left & right slat bars
			for _, sx := range []float64{-1, 1} {
				mats.steel.AddBox(sx*(hw+cagePad)-barT, y-barT*0.6, sp.zRear-cagePad, sx*(hw+cagePad)+barT, y+barT*0.6, sp.zFront+cagePad)
			}
			// Rear slat bars
			mats.steel.AddBox(-hw-cagePad, y-barT*0.6, sp.zRear-cagePad-barT, hw+cagePad, y+barT*0.6, sp.zRear-cagePad+barT)
			// Front slat bars (wider spacing for driver vision slit)
			if i == 0 || i == slats-1 || i == 2 {
				mats.steel.AddBox(-hw-cagePad, y-barT*0.6, sp.zFront+cagePad-barT, hw+cagePad, y+barT*0.6, sp.zFront+cagePad+barT)
			}
		}
		// Vertical cage stanchions
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{sp.zRear - cagePad, sp.zFront + cagePad} {
				mats.steel.AddBox(sx*(hw+cagePad)-barT, winY0-0.05, sz-barT, sx*(hw+cagePad)+barT, sp.roofY, sz+barT)
			}
		}
		// Armored roof hatch
		mats.paint.AddCylinder(
			mbldVec3{topHW * 0.25, sp.roofY, beaconZ},
			mbldVec3{topHW * 0.25, sp.roofY + 0.08, beaconZ},
			sp.width*0.22, sp.width*0.21, 12, 0, false, true, true)
	}

	// Wasteland external roll-cage bars & welded roof spikes
	if sp.rollSpikes {
		cageR := postR * 0.55
		for _, sx := range []float64{-1, 1} {
			p0 := mbldVec3{sx * (hw + 0.12), sp.floorY, sp.zRear - 0.10}
			p1 := mbldVec3{sx * (topHW + 0.12), sp.roofY + 0.08, topZRear - 0.08}
			p2 := mbldVec3{sx * (topHW + 0.12), sp.roofY + 0.08, topZFront + 0.10}
			p3 := mbldVec3{sx * (hw + 0.12), sp.floorY, sp.zFront + 0.10}
			mats.steel.AddCylinder(p0, p1, cageR, cageR, 8, 0, false, true, true)
			mats.steel.AddCylinder(p1, p2, cageR, cageR, 8, 0, false, true, true)
			mats.steel.AddCylinder(p2, p3, cageR, cageR, 8, 0, false, true, true)
			// Welded spikes along roof rails
			for k := 0; k < 4; k++ {
				t := float64(k) / 3.0
				base := mbldLerp(p1, p2, t)
				sH := 0.22 + rng.Float64()*0.16
				tip := mbldVec3{base.x + sx*0.09, base.y + sH, base.z + (rng.Float64()-0.5)*0.08}
				mats.steel.AddCylinder(base, tip, 0.036, 0.008, 5, rng.Float64()*math.Pi, true, true, true)
			}
		}
		// Front windshield armored mesh bars
		for i := -2; i <= 2; i++ {
			bx := float64(i) * hw * 0.34
			mats.steel.AddBeam(
				mbldVec3{bx, winY0, sp.zFront + 0.04},
				mbldVec3{bx * 0.92, winY1, topZFront + 0.04},
				0.028, 0.028)
		}
	}
}

type mbldRipperSpec struct {
	zMount  float64 // rear face of hull where ripper mounts
	yMount  float64 // mid-height of rear mounting bracket
	width   float64 // beam width
	shanks  int     // 1 for crawler/military/wheeled, 3 for mining, 2 for wasteland
	jagged  bool    // wasteland spiked hook style
	groundY float64 // clearance above ground (e.g., 0.18)
	segs    int
}

// mbldAddRearRipper builds a heavy rear hydraulic parallelogram ripper with shanks & hardened teeth.
func mbldAddRearRipper(mats *mbldPartSet, sp mbldRipperSpec) {
	if sp.shanks <= 0 {
		return
	}
	hw := sp.width * 0.5
	depth := math.Max(0.65, sp.width*0.42)
	beamZ := sp.zMount - depth
	beamY := sp.yMount * 0.92

	// Rear mounting plate bolted to hull
	mats.steel.AddBox(-hw*0.72, sp.yMount*0.42, sp.zMount-0.14, hw*0.72, sp.yMount*1.32, sp.zMount+0.04)

	// Parallelogram upper & lower lift arms
	for _, sx := range []float64{-1, 1} {
		ax := sx * hw * 0.56
		mats.steel.AddBeam(
			mbldVec3{ax, sp.yMount * 0.58, sp.zMount - 0.08},
			mbldVec3{ax, beamY - 0.12, beamZ},
			0.12, 0.15)
		mats.steel.AddBeam(
			mbldVec3{ax, sp.yMount * 1.12, sp.zMount - 0.08},
			mbldVec3{ax, beamY + 0.24, beamZ},
			0.10, 0.12)
		// Hydraulic lift cylinder
		mbldAddHydraulicActuator(
			mats.paint, mats.chrome,
			mbldVec3{ax * 0.72, sp.yMount * 1.28, sp.zMount - 0.06},
			mbldVec3{ax * 0.72, beamY + 0.02, beamZ + 0.06},
			0.075, 0.044, 0.54, sp.segs)
	}

	// Heavy transverse tool carrier box beam
	mats.steel.AddBox(-hw, beamY-0.18, beamZ-0.22, hw, beamY+0.26, beamZ+0.18)

	// Ripper shanks & curved forged teeth
	for i := 0; i < sp.shanks; i++ {
		var sx float64
		if sp.shanks == 1 {
			sx = 0
		} else {
			t := float64(i) / float64(sp.shanks-1)
			sx = -hw*0.74 + t*(sp.width*0.74)
		}
		shankW := math.Max(0.08, sp.width*0.055)
		shankD := shankW * 2.2

		// Upper shank pocket + vertical/curved leg
		topP := mbldVec3{sx, beamY + 0.34, beamZ}
		midP := mbldVec3{sx, sp.groundY + (beamY-sp.groundY)*0.45, beamZ - 0.12}
		tipP := mbldVec3{sx, sp.groundY + 0.05, beamZ + 0.14}

		mats.steel.AddBeam(topP, midP, shankW, shankD)
		mats.steel.AddBeam(midP, tipP, shankW*0.92, shankD*0.90)
		// Hardened chrome/forged tooth tip pointing forward-down
		toothTip := mbldVec3{sx, sp.groundY, tipP.z + 0.22}
		mats.chrome.AddCylinder(tipP, toothTip, shankW*0.68, 0.014, 6, 0, true, true, true)

		if sp.jagged {
			// Extra backward wasteland hook barb
			mats.steel.AddCylinder(midP, mbldVec3{sx, midP.y + 0.12, midP.z - 0.34}, shankW*0.55, 0.012, 5, 0, true, true, true)
		}
	}
}

// mbldAddExhaustAndIntake adds vertical exhaust stack(s) with rain cap and cyclone air pre-cleaner.
func mbldAddExhaustAndIntake(mats *mbldPartSet, x, baseY, z, stackH, radius float64, segs int, capTilt float64) {
	cSegs := segs
	if cSegs > 16 {
		cSegs = 16
	}
	// Lower muffler drum
	mats.steel.AddCylinder(
		mbldVec3{x, baseY, z},
		mbldVec3{x, baseY + stackH*0.34, z},
		radius*1.65, radius*1.65, cSegs, 0, false, true, true)
	// Chrome vertical pipe
	mats.chrome.AddCylinder(
		mbldVec3{x, baseY + stackH*0.32, z},
		mbldVec3{x, baseY + stackH*0.88, z},
		radius, radius, cSegs, 0, false, false, true)
	// Curved/angled top exhaust tip
	tipP := mbldVec3{x, baseY + stackH, z - radius*1.6}
	mats.chrome.AddCylinder(
		mbldVec3{x, baseY + stackH*0.86, z},
		tipP,
		radius*0.98, radius*0.92, cSegs, 0, false, false, true)
	// Hinged rain cap lid
	mats.steel.AddCylinder(
		mbldVec3{tipP.x, tipP.y + radius*0.2, tipP.z},
		mbldVec3{tipP.x, tipP.y + radius*0.35, tipP.z - radius*0.4*capTilt},
		radius*1.12, radius*1.08, cSegs, 0, false, true, true)
}

func mbldAddPreCleaner(mats *mbldPartSet, x, baseY, z, h, r float64, segs int) {
	cSegs := segs
	if cSegs > 14 {
		cSegs = 14
	}
	mats.steel.AddCylinder(mbldVec3{x, baseY, z}, mbldVec3{x, baseY + h*0.65, z}, r*0.55, r*0.55, cSegs, 0, false, true, true)
	mats.track.AddCylinder(mbldVec3{x, baseY + h*0.62, z}, mbldVec3{x, baseY + h*0.92, z}, r*1.35, r*1.35, cSegs, 0, false, true, true)
	mats.paint.AddCylinder(mbldVec3{x, baseY + h*0.92, z}, mbldVec3{x, baseY + h, z}, r*1.42, r*1.10, cSegs, 0, false, true, true)
}

// ---------------------------------------------------------------------------
// Preset 1: crawler — Classic construction-yellow tracked crawler dozer
// ---------------------------------------------------------------------------

func mbldBuildCrawler(cfg mbldNormalizedOpts, rng *mbldRNG, mats *mbldPartSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	trackW := W * 0.24
	trackX := W*0.5 - trackW*0.5
	trackTopY := H * 0.34
	zRear := -L * 0.42
	zFront := L * 0.30

	phase := rng.Float64()
	for _, sx := range []float64{-1, 1} {
		mbldAddCaterpillarTrack(mats, mbldTrackSpec{
			centerX:    sx * trackX,
			zRear:      zRear,
			zFront:     zFront,
			trackW:     trackW,
			bottomY:    0,
			topY:       trackTopY,
			highDrive:  true,
			grousers:   26,
			rollers:    6,
			segs:       cfg.segments,
			phaseShift: phase,
		})
	}

	// Main chassis undercarriage & belly pan
	hullHW := trackX - trackW*0.52
	chassisY0 := trackTopY * 0.38
	chassisY1 := trackTopY * 1.15
	mats.steel.AddBox(-hullHW, chassisY0, zRear+0.08, hullHW, chassisY1, zFront+0.12)
	// Side fenders & mudguards over tracks
	for _, sx := range []float64{-1, 1} {
		fx0 := sx * (trackX - trackW*0.48)
		fx1 := sx * (trackX + trackW*0.48)
		mats.paint.AddBox(fx0, trackTopY+0.06, zRear+0.12, fx1, trackTopY+0.16, zRear+(zFront-zRear)*0.48)
	}

	// Sloped front engine hood & radiator nose
	hoodZRear := zRear + (zFront-zRear)*0.44
	hoodZFront := zFront + L*0.06
	hoodYTopRear := H * 0.66
	hoodYTopFront := H * 0.56
	hoodHW := hullHW * 0.94
	mats.paint.addSlopedPrism(
		-hoodHW, hoodZRear, hoodHW, hoodZFront, chassisY1,
		-hoodHW*0.82, hoodZRear, hoodHW*0.82, hoodZFront-0.14, hoodYTopRear,
	)
	// Sloped nose cap tapering down toward radiator grille
	mats.paint.addSlopedPrism(
		-hoodHW*0.84, hoodZFront-0.20, hoodHW*0.84, hoodZFront+0.06, chassisY1,
		-hoodHW*0.76, hoodZFront-0.18, hoodHW*0.76, hoodZFront, hoodYTopFront,
	)
	// Heavy cast-steel radiator nose grille with horizontal louver bars
	mats.steel.AddBox(-hoodHW*0.72, chassisY1+0.06, hoodZFront-0.02, hoodHW*0.72, hoodYTopFront-0.06, hoodZFront+0.09)
	for i := 0; i < 6; i++ {
		ly := chassisY1 + 0.12 + float64(i)/5.0*(hoodYTopFront-chassisY1-0.24)
		mats.track.AddBox(-hoodHW*0.64, ly-0.022, hoodZFront+0.06, hoodHW*0.64, ly+0.022, hoodZFront+0.12)
	}
	// Side engine intake louvers
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < 5; i++ {
			lz := hoodZRear + 0.25 + float64(i)*((hoodZFront-hoodZRear-0.55)/4.0)
			mats.track.AddBox(sx*hoodHW*0.86, chassisY1+0.18, lz-0.05, sx*hoodHW*0.95, hoodYTopFront-0.12, lz+0.05)
		}
	}

	// Front hood headlights (steel pods + emissive lenses)
	for _, sx := range []float64{-1, 1} {
		lx := sx * hoodHW * 0.66
		ly := hoodYTopFront - 0.14
		mats.steel.AddBox(lx-0.10, ly-0.08, hoodZFront-0.04, lx+0.10, ly+0.08, hoodZFront+0.12)
		mats.light.AddBox(lx-0.075, ly-0.055, hoodZFront+0.11, lx+0.075, ly+0.055, hoodZFront+0.145)
	}

	// Vertical exhaust stack & air intake pre-cleaner on engine hood
	exZ := hoodZRear + (hoodZFront-hoodZRear)*0.34
	mbldAddExhaustAndIntake(mats, -hoodHW*0.42, hoodYTopRear-0.04, exZ, H*0.30, 0.068, cfg.segments, 0.4+rng.Float64()*0.6)
	mbldAddPreCleaner(mats, hoodHW*0.40, hoodYTopRear-0.04, exZ+0.26, H*0.18, 0.085, cfg.segments)

	// Rear fuel tank & hydraulic reservoir block behind cab
	cabZRear := zRear + L*0.06
	cabZFront := hoodZRear + 0.06
	mats.paint.AddBox(-hullHW*1.02, chassisY1, zRear, hullHW*1.02, H*0.58, cabZRear+0.06)

	// Glazed ROPS operator cab reaching exact height (including beacon)
	beaconReserve := math.Max(0.14, W*0.048*1.9)
	mbldAddOperatorCab(mats, mbldCabSpec{
		zRear:  cabZRear,
		zFront: cabZFront,
		width:  W * 0.56,
		floorY: chassisY1,
		roofY:  H - beaconReserve,
		segs:   cfg.segments,
	}, rng)

	// Heavy curved front dozer blade on twin push arms & hydraulic lift cylinders
	mbldAddDozerBlade(mats, mbldBladeSpec{
		zMount:  zRear + (zFront-zRear)*0.32,
		yMount:  trackTopY * 0.50,
		zBlade:  hoodZFront + L*0.20,
		width:   cfg.bladeWidth,
		height:  cfg.bladeHeight,
		lift:    cfg.bladeLift,
		armX:    trackX + trackW*0.56,
		cylTopY: hoodYTopFront + 0.14,
		cylTopZ: hoodZFront + 0.04,
		segs:    cfg.segments,
	}, rng)

	// Optional rear single-shank hydraulic ripper
	if cfg.ripper {
		mbldAddRearRipper(mats, mbldRipperSpec{
			zMount:  zRear,
			yMount:  trackTopY * 1.05,
			width:   hullHW * 1.65,
			shanks:  1,
			groundY: 0.16,
			segs:    cfg.segments,
		})
	}
}

// ---------------------------------------------------------------------------
// Preset 2: mining — Colossal D11-class quarry dozer with U-blade & 3-shank ripper
// ---------------------------------------------------------------------------

func mbldBuildMining(cfg mbldNormalizedOpts, rng *mbldRNG, mats *mbldPartSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	trackW := W * 0.25
	trackX := W*0.5 - trackW*0.5
	trackTopY := H * 0.38
	zRear := -L * 0.42
	zFront := L * 0.28

	phase := rng.Float64()
	for _, sx := range []float64{-1, 1} {
		mbldAddCaterpillarTrack(mats, mbldTrackSpec{
			centerX:    sx * trackX,
			zRear:      zRear,
			zFront:     zFront,
			trackW:     trackW,
			bottomY:    0,
			topY:       trackTopY,
			highDrive:  true,
			grousers:   32,
			rollers:    8,
			segs:       cfg.segments,
			phaseShift: phase,
		})
	}

	// Colossal armored chassis belly & deck
	hullHW := trackX - trackW*0.50
	chassisY0 := trackTopY * 0.34
	chassisY1 := trackTopY * 1.12
	mats.steel.AddBox(-hullHW, chassisY0, zRear+0.10, hullHW, chassisY1, zFront+0.16)

	// Wide side catwalk walkways & yellow safety handrails + access ladder
	walkY := trackTopY + 0.12
	railH := H * 0.18
	for _, sx := range []float64{-1, 1} {
		wx0 := sx * (trackX - trackW*0.55)
		wx1 := sx * (trackX + trackW*0.58)
		mats.steel.AddBox(wx0, walkY-0.08, zRear+0.15, wx1, walkY, zFront-0.15)
		// Handrail posts & top/mid rails along outer walkway edge
		outerX := sx * (trackX + trackW*0.54)
		for p := 0; p < 5; p++ {
			pz := zRear + 0.25 + float64(p)/4.0*(zFront-zRear-0.50)
			mats.paint.AddCylinder(
				mbldVec3{outerX, walkY, pz},
				mbldVec3{outerX, walkY + railH, pz},
				0.032, 0.032, 6, 0, false, true, true)
		}
		mats.paint.AddCylinder(
			mbldVec3{outerX, walkY + railH, zRear + 0.25},
			mbldVec3{outerX, walkY + railH, zFront - 0.25},
			0.032, 0.032, 6, 0, false, true, true)
		mats.paint.AddCylinder(
			mbldVec3{outerX, walkY + railH*0.52, zRear + 0.25},
			mbldVec3{outerX, walkY + railH*0.52, zFront - 0.25},
			0.026, 0.026, 6, 0, false, true, true)
	}
	// Rear-left access ladder rungs
	ladX := -(trackX + trackW*0.56)
	for r := 0; r < 4; r++ {
		ry := 0.35 + float64(r)*(walkY-0.45)/3.0
		mats.steel.AddBox(ladX-0.04, ry-0.025, zRear+0.35, ladX+0.04, ry+0.025, zRear+0.85)
	}

	// Massive engine cowling & tall oversized cooling nose
	hoodZRear := zRear + (zFront-zRear)*0.40
	hoodZFront := zFront + L*0.07
	hoodYTopRear := H * 0.70
	hoodYTopFront := H * 0.62
	hoodHW := hullHW * 0.96
	mats.paint.addSlopedPrism(
		-hoodHW, hoodZRear, hoodHW, hoodZFront, chassisY1,
		-hoodHW*0.86, hoodZRear, hoodHW*0.86, hoodZFront-0.16, hoodYTopRear,
	)
	mats.steel.AddBox(-hoodHW*0.80, chassisY1+0.10, hoodZFront-0.04, hoodHW*0.80, hoodYTopFront, hoodZFront+0.14)
	for i := 0; i < 8; i++ {
		ly := chassisY1 + 0.18 + float64(i)/7.0*(hoodYTopFront-chassisY1-0.28)
		mats.track.AddBox(-hoodHW*0.72, ly-0.03, hoodZFront+0.10, hoodHW*0.72, ly+0.03, hoodZFront+0.17)
	}

	// Twin chrome exhaust stacks & dual air pre-cleaners
	exZ := hoodZRear + (hoodZFront-hoodZRear)*0.36
	for _, sx := range []float64{-1, 1} {
		mbldAddExhaustAndIntake(mats, sx*hoodHW*0.48, hoodYTopRear-0.06, exZ, H*0.26, 0.095, cfg.segments, 0.5+rng.Float64()*0.5)
		mbldAddPreCleaner(mats, sx*hoodHW*0.46, hoodYTopRear-0.06, exZ+0.48, H*0.16, 0.11, cfg.segments)
		// Twin front nose floodlights
		lx := sx * hoodHW * 0.68
		ly := hoodYTopFront - 0.16
		mats.steel.AddBox(lx-0.14, ly-0.11, hoodZFront, lx+0.14, ly+0.11, hoodZFront+0.18)
		mats.light.AddBox(lx-0.11, ly-0.08, hoodZFront+0.17, lx+0.11, ly+0.08, hoodZFront+0.21)
	}

	// Rear fuel & hydraulic tank assembly
	cabZRear := zRear + L*0.07
	cabZFront := hoodZRear + 0.08
	mats.paint.AddBox(-hullHW*1.06, chassisY1, zRear, hullHW*1.06, H*0.60, cabZRear+0.08)

	// Elevated ROPS quarry cab with 4-lamp roof floodlight bar
	beaconReserve := math.Max(0.18, W*0.048*1.9)
	mbldAddOperatorCab(mats, mbldCabSpec{
		zRear:    cabZRear,
		zFront:   cabZFront,
		width:    W * 0.54,
		floorY:   chassisY1 + 0.10,
		roofY:    H - beaconReserve,
		lightBar: true,
		segs:     cfg.segments,
	}, rng)

	// Oversized U-blade with spill guard & heavy twin hydraulic cylinders
	mbldAddDozerBlade(mats, mbldBladeSpec{
		zMount:      zRear + (zFront-zRear)*0.30,
		yMount:      trackTopY * 0.48,
		zBlade:      hoodZFront + L*0.20,
		width:       cfg.bladeWidth,
		height:      cfg.bladeHeight,
		lift:        cfg.bladeLift,
		armX:        trackX + trackW*0.58,
		cylTopY:     hoodYTopFront + 0.22,
		cylTopZ:     hoodZFront + 0.06,
		uBladeWings: true,
		segs:        cfg.segments,
	}, rng)

	// Multi-shank (3-shank) quarry ripper array
	if cfg.ripper {
		mbldAddRearRipper(mats, mbldRipperSpec{
			zMount:  zRear,
			yMount:  trackTopY * 1.02,
			width:   hullHW * 1.90,
			shanks:  3,
			groundY: 0.20,
			segs:    cfg.segments,
		})
	}
}

// ---------------------------------------------------------------------------
// Preset 3: military — Olive-drab armored combat engineering bulldozer
// ---------------------------------------------------------------------------

func mbldBuildMilitary(cfg mbldNormalizedOpts, rng *mbldRNG, mats *mbldPartSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	trackW := W * 0.24
	trackX := W*0.5 - trackW*0.5
	trackTopY := H * 0.35
	zRear := -L * 0.42
	zFront := L * 0.30

	phase := rng.Float64()
	for _, sx := range []float64{-1, 1} {
		mbldAddCaterpillarTrack(mats, mbldTrackSpec{
			centerX:    sx * trackX,
			zRear:      zRear,
			zFront:     zFront,
			trackW:     trackW,
			bottomY:    0,
			topY:       trackTopY,
			highDrive:  true,
			grousers:   26,
			rollers:    6,
			segs:       cfg.segments,
			phaseShift: phase,
		})
		// Heavy ballistic armored track side skirts
		skirtX := sx * (trackX + trackW*0.54)
		mats.paint.AddBox(skirtX-0.04, trackTopY*0.48, zRear+0.08, skirtX+0.04, trackTopY+0.12, zFront-0.08)
	}

	hullHW := trackX - trackW*0.50
	chassisY0 := trackTopY * 0.36
	chassisY1 := trackTopY * 1.15
	mats.steel.AddBox(-hullHW, chassisY0, zRear+0.06, hullHW, chassisY1, zFront+0.14)

	// Sloped ballistic armored engine hood
	hoodZRear := zRear + (zFront-zRear)*0.42
	hoodZFront := zFront + L*0.07
	hoodYTopRear := H * 0.66
	hoodYTopFront := H * 0.56
	hoodHW := hullHW * 0.96
	mats.paint.addSlopedPrism(
		-hoodHW, hoodZRear, hoodHW, hoodZFront+0.06, chassisY1,
		-hoodHW*0.80, hoodZRear, hoodHW*0.80, hoodZFront-0.10, hoodYTopRear,
	)
	// Armored louvered radiator shield
	mats.steel.AddBox(-hoodHW*0.74, chassisY1+0.08, hoodZFront-0.02, hoodHW*0.74, hoodYTopFront-0.04, hoodZFront+0.10)
	for i := 0; i < 5; i++ {
		ly := chassisY1 + 0.14 + float64(i)/4.0*(hoodYTopFront-chassisY1-0.24)
		mats.paint.AddBox(-hoodHW*0.66, ly-0.025, hoodZFront+0.08, hoodHW*0.66, ly+0.025, hoodZFront+0.14)
	}

	// Recessed blackout headlights with protective hooded shields
	for _, sx := range []float64{-1, 1} {
		lx := sx * hoodHW * 0.64
		ly := hoodYTopFront - 0.12
		mats.steel.AddBox(lx-0.11, ly-0.07, hoodZFront, lx+0.11, ly+0.09, hoodZFront+0.16)
		mats.light.AddBox(lx-0.075, ly-0.025, hoodZFront+0.14, lx+0.075, ly+0.025, hoodZFront+0.17)
	}

	// Armored low-profile exhaust stack & radio whip antenna
	exZ := hoodZRear + (hoodZFront-hoodZRear)*0.32
	mbldAddExhaustAndIntake(mats, -hoodHW*0.44, hoodYTopRear-0.04, exZ, H*0.24, 0.07, cfg.segments, 0.5)
	// Rear armored stowage & winch housing
	cabZRear := zRear + L*0.06
	cabZFront := hoodZRear + 0.06
	mats.paint.AddBox(-hullHW*1.04, chassisY1, zRear, hullHW*1.04, H*0.58, cabZRear+0.08)
	// Comm antenna mast
	mats.steel.AddCylinder(
		mbldVec3{hullHW * 0.85, H * 0.58, zRear + 0.16},
		mbldVec3{hullHW * 0.85, H * 0.98, zRear + 0.10},
		0.018, 0.008, 6, 0, false, true, true)

	// Slat-armored cab cage
	beaconReserve := math.Max(0.14, W*0.048*1.9)
	mbldAddOperatorCab(mats, mbldCabSpec{
		zRear:     cabZRear,
		zFront:    cabZFront,
		width:     W * 0.56,
		floorY:    chassisY1,
		roofY:     H - beaconReserve,
		slatArmor: true,
		segs:      cfg.segments,
	}, rng)

	// Reinforced mine-clearing armored blade
	mbldAddDozerBlade(mats, mbldBladeSpec{
		zMount:    zRear + (zFront-zRear)*0.30,
		yMount:    trackTopY * 0.50,
		zBlade:    hoodZFront + L*0.20,
		width:     cfg.bladeWidth,
		height:    cfg.bladeHeight,
		lift:      cfg.bladeLift,
		armX:      trackX + trackW*0.58,
		cylTopY:   hoodYTopFront + 0.16,
		cylTopZ:   hoodZFront + 0.06,
		mineTines: true,
		segs:      cfg.segments,
	}, rng)

	if cfg.ripper {
		mbldAddRearRipper(mats, mbldRipperSpec{
			zMount:  zRear,
			yMount:  trackTopY * 1.05,
			width:   hullHW * 1.65,
			shanks:  1,
			groundY: 0.18,
			segs:    cfg.segments,
		})
	}
}

// ---------------------------------------------------------------------------
// Preset 4: wheeled — Rubber-tired articulated loader-dozer
// ---------------------------------------------------------------------------

func mbldAddKnobbyTire(mats *mbldPartSet, cx, cy, cz, outerR, width float64, segs int, lugOffset float64) {
	hw := width * 0.5
	rimR := outerR * 0.52
	tSegs := segs
	if tSegs < 12 {
		tSegs = 12
	}

	// Main rubber tire carcass (3-step beveled sidewall profile)
	mats.track.AddCylinder(
		mbldVec3{cx - hw*0.92, cy, cz},
		mbldVec3{cx + hw*0.92, cy, cz},
		outerR*0.94, outerR*0.94, tSegs, 0, false, true, true)
	mats.track.AddCylinder(
		mbldVec3{cx - hw*0.76, cy, cz},
		mbldVec3{cx + hw*0.76, cy, cz},
		outerR*0.97, outerR*0.97, tSegs, 0, false, false, false)

	// Deep-dish steel rim & planetary hub
	mats.steel.AddCylinder(
		mbldVec3{cx - hw*0.96, cy, cz},
		mbldVec3{cx + hw*0.96, cy, cz},
		rimR, rimR, tSegs, 0, false, true, true)
	mats.chrome.AddCylinder(
		mbldVec3{cx - hw*1.04, cy, cz},
		mbldVec3{cx + hw*1.04, cy, cz},
		rimR*0.44, rimR*0.44, 10, 0, false, true, true)

	// Knobby off-road chevron tread lugs around tire circumference
	lugs := 18
	lugH := outerR * 0.065
	lugD := (2.0 * math.Pi * outerR) / float64(lugs) * 0.42
	for i := 0; i < lugs; i++ {
		a := lugOffset + 2.0*math.Pi*float64(i)/float64(lugs)
		ca, sa := math.Cos(a), math.Sin(a)
		// Alternating left/right chevron tread blocks
		sideOff := hw * 0.42
		if i%2 == 0 {
			sideOff = -sideOff
		}
		radY := sa
		radZ := ca
		tangY := ca
		tangZ := -sa
		mats.track.AddOrientedBox(
			mbldVec3{cx + sideOff, cy + radY*(outerR-lugH*0.45), cz + radZ*(outerR-lugH*0.45)},
			mbldVec3{1, 0, 0},
			mbldVec3{0, radY, radZ},
			mbldVec3{0, tangY, tangZ},
			hw*0.48, lugH*0.55, lugD*0.5,
		)
	}
}

func mbldBuildWheeled(cfg mbldNormalizedOpts, rng *mbldRNG, mats *mbldPartSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	tireR := math.Min(H*0.26, L*0.145)
	tireW := W * 0.24
	wheelX := W*0.5 - tireW*0.5
	zRearAxle := -L * 0.28
	zFrontAxle := L * 0.20

	lugPhase := rng.Float64() * 0.5
	for _, sx := range []float64{-1, 1} {
		mbldAddKnobbyTire(mats, sx*wheelX, tireR, zRearAxle, tireR, tireW, cfg.segments, lugPhase)
		mbldAddKnobbyTire(mats, sx*wheelX, tireR, zFrontAxle, tireR, tireW, cfg.segments, lugPhase+0.2)
	}

	// Front & rear heavy axle housings
	for _, az := range []float64{zRearAxle, zFrontAxle} {
		mats.steel.AddCylinder(
			mbldVec3{-wheelX, tireR, az},
			mbldVec3{wheelX, tireR, az},
			tireR*0.20, tireR*0.20, 10, 0, false, true, true)
		// Differential pumpkin
		mats.steel.AddCylinder(
			mbldVec3{-0.22, tireR, az},
			mbldVec3{0.22, tireR, az},
			tireR*0.30, tireR*0.30, 10, 0, false, true, true)
	}

	// Articulated center-pivot steering hinge + twin hydraulic steering cylinders
	pivotZ := 0.5 * (zRearAxle + zFrontAxle)
	frameY0 := tireR * 0.92
	frameY1 := tireR * 1.62
	hullHW := wheelX - tireW*0.56

	// Rear chassis frame & engine compartment
	zRearEnd := zRearAxle - tireR*1.12
	mats.paint.AddBox(-hullHW, frameY0, zRearEnd, hullHW, frameY1, pivotZ-0.12)
	// Front chassis frame
	zFrontEnd := zFrontAxle + tireR*1.05
	mats.steel.AddBox(-hullHW*0.88, frameY0, pivotZ+0.12, hullHW*0.88, frameY1*0.96, zFrontEnd)

	// Center articulation clevis pins (upper & lower)
	mats.steel.AddBox(-hullHW*0.52, frameY0+0.05, pivotZ-0.22, hullHW*0.52, frameY1-0.05, pivotZ+0.22)
	mats.chrome.AddCylinder(
		mbldVec3{0, frameY0 - 0.04, pivotZ},
		mbldVec3{0, frameY1 + 0.04, pivotZ},
		0.09, 0.09, 10, 0, false, true, true)
	for _, sx := range []float64{-1, 1} {
		mbldAddHydraulicActuator(
			mats.steel, mats.chrome,
			mbldVec3{sx * hullHW * 0.78, frameY0 + 0.24, pivotZ - 0.58},
			mbldVec3{sx * hullHW * 0.72, frameY0 + 0.24, pivotZ + 0.55},
			0.065, 0.038, 0.54, cfg.segments)
	}

	// Heavy steel wheel mudguards/fenders over all 4 tires
	for _, sx := range []float64{-1, 1} {
		fx0 := sx * (wheelX - tireW*0.52)
		fx1 := sx * (wheelX + tireW*0.52)
		for _, az := range []float64{zRearAxle, zFrontAxle} {
			mats.paint.AddBox(fx0, tireR*2.06, az-tireR*0.65, fx1, tireR*2.15, az+tireR*0.65)
		}
	}

	// Rear engine hood & counterweight behind cab
	engineTopY := H * 0.68
	cabZRear := pivotZ - L*0.08
	cabZFront := pivotZ + L*0.16
	mats.paint.addSlopedPrism(
		-hullHW*1.02, zRearEnd, hullHW*1.02, cabZRear+0.08, frameY1,
		-hullHW*0.88, zRearEnd+0.18, hullHW*0.88, cabZRear+0.08, engineTopY,
	)
	// Rear radiator grille & counterweight bumper
	mats.steel.AddBox(-hullHW*0.95, frameY0+0.12, zRearEnd-0.14, hullHW*0.95, frameY1+0.22, zRearEnd+0.04)
	mats.track.AddBox(-hullHW*0.72, frameY1+0.24, zRearEnd-0.02, hullHW*0.72, engineTopY-0.10, zRearEnd+0.16)

	// Exhaust stack & air pre-cleaner on rear engine deck
	exZ := zRearEnd + (cabZRear-zRearEnd)*0.50
	mbldAddExhaustAndIntake(mats, -hullHW*0.48, engineTopY-0.04, exZ, H*0.26, 0.072, cfg.segments, 0.6)
	mbldAddPreCleaner(mats, hullHW*0.48, engineTopY-0.04, exZ, H*0.18, 0.088, cfg.segments)

	// Central elevated ROPS cab over articulation joint
	beaconReserve := math.Max(0.14, W*0.048*1.9)
	mbldAddOperatorCab(mats, mbldCabSpec{
		zRear:  cabZRear,
		zFront: cabZFront,
		width:  W * 0.56,
		floorY: frameY1,
		roofY:  H - beaconReserve,
		segs:   cfg.segments,
	}, rng)

	// Front bumper headlights
	for _, sx := range []float64{-1, 1} {
		lx := sx * hullHW * 0.72
		ly := frameY1 - 0.12
		mats.steel.AddBox(lx-0.10, ly-0.08, zFrontEnd-0.04, lx+0.10, ly+0.08, zFrontEnd+0.10)
		mats.light.AddBox(lx-0.075, ly-0.055, zFrontEnd+0.09, lx+0.075, ly+0.055, zFrontEnd+0.125)
	}

	// Hydraulic angle dozer blade mounted on front articulated frame
	mbldAddDozerBlade(mats, mbldBladeSpec{
		zMount:  zFrontAxle - tireR*0.20,
		yMount:  tireR * 0.85,
		zBlade:  zFrontEnd + L*0.18,
		width:   cfg.bladeWidth,
		height:  cfg.bladeHeight,
		lift:    cfg.bladeLift,
		armX:    hullHW * 0.92,
		cylTopY: frameY1 + 0.35,
		cylTopZ: zFrontEnd - 0.10,
		angled:  true,
		segs:    cfg.segments,
	}, rng)

	if cfg.ripper {
		mbldAddRearRipper(mats, mbldRipperSpec{
			zMount:  zRearEnd - 0.14,
			yMount:  frameY1 * 0.92,
			width:   hullHW * 1.65,
			shanks:  1,
			groundY: 0.18,
			segs:    cfg.segments,
		})
	}
}

// ---------------------------------------------------------------------------
// Preset 5: wasteland — Rusted bolted-plate Mad-Max spiked ram-dozer
// ---------------------------------------------------------------------------

func mbldBuildWasteland(cfg mbldNormalizedOpts, rng *mbldRNG, mats *mbldPartSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	trackW := W * 0.25
	trackX := W*0.5 - trackW*0.5
	trackTopY := H * 0.35
	zRear := -L * 0.42
	zFront := L * 0.30

	phase := rng.Float64()
	for _, sx := range []float64{-1, 1} {
		mbldAddCaterpillarTrack(mats, mbldTrackSpec{
			centerX:    sx * trackX,
			zRear:      zRear,
			zFront:     zFront,
			trackW:     trackW,
			bottomY:    0,
			topY:       trackTopY,
			highDrive:  false,
			grousers:   24,
			rollers:    6,
			segs:       cfg.segments,
			phaseShift: phase,
		})
		// Bolted-on jagged scrap armor fenders with outward spikes
		for p := 0; p < 3; p++ {
			pz0 := zRear + 0.15 + float64(p)*(zFront-zRear-0.30)/3.0
			pz1 := pz0 + (zFront-zRear-0.36)/3.0
			jitterY := (rng.Float64() - 0.5) * 0.08
			plateX := sx * (trackX + trackW*0.55)
			mats.paint.AddBox(plateX-0.035, trackTopY*0.45+jitterY, pz0, plateX+0.035, trackTopY+0.14+jitterY, pz1)
			// Side wheel-killer spike
			spikeBase := mbldVec3{plateX, trackTopY*0.75 + jitterY, 0.5 * (pz0 + pz1)}
			spikeTip := mbldVec3{plateX + sx*(0.24+rng.Float64()*0.12), trackTopY*0.78 + jitterY, 0.5 * (pz0 + pz1)}
			mats.steel.AddCylinder(spikeBase, spikeTip, 0.042, 0.01, 5, rng.Float64()*math.Pi, true, true, true)
		}
	}

	hullHW := trackX - trackW*0.50
	chassisY0 := trackTopY * 0.36
	chassisY1 := trackTopY * 1.15
	mats.steel.AddBox(-hullHW, chassisY0, zRear+0.06, hullHW, chassisY1, zFront+0.16)

	// Bolted-plate rusty engine hood with exposed supercharger scoop
	hoodZRear := zRear + (zFront-zRear)*0.40
	hoodZFront := zFront + L*0.07
	hoodYTopRear := H * 0.66
	hoodYTopFront := H * 0.58
	hoodHW := hullHW * 0.96
	mats.paint.addSlopedPrism(
		-hoodHW, hoodZRear, hoodHW, hoodZFront+0.05, chassisY1,
		-hoodHW*0.84, hoodZRear, hoodHW*0.84, hoodZFront-0.12, hoodYTopRear,
	)
	// Exposed blower / supercharger scoop on top of hood
	scoopZ := hoodZRear + (hoodZFront-hoodZRear)*0.52
	mats.chrome.AddBox(-hoodHW*0.34, hoodYTopRear-0.04, scoopZ-0.28, hoodHW*0.34, hoodYTopRear+0.24, scoopZ+0.30)
	mats.steel.AddBox(-hoodHW*0.30, hoodYTopRear+0.04, scoopZ+0.28, hoodHW*0.30, hoodYTopRear+0.20, scoopZ+0.36)

	// Bolted scrap armor plates on hood sides
	for _, sx := range []float64{-1, 1} {
		for k := 0; k < 2; k++ {
			pz := hoodZRear + 0.35 + float64(k)*0.85
			mats.steel.AddBox(sx*(hoodHW*0.92), chassisY1+0.12, pz-0.34, sx*(hoodHW*1.00), hoodYTopFront-0.06, pz+0.34)
		}
		// Twin side-swept wasteland exhaust pipes
		for e := 0; e < 2; e++ {
			ez := hoodZRear + 0.30 + float64(e)*0.34
			p0 := mbldVec3{sx * hoodHW * 0.86, hoodYTopFront - 0.08, ez}
			p1 := mbldVec3{sx * (hoodHW + 0.24), hoodYTopRear + 0.18, ez - 0.14}
			p2 := mbldVec3{sx * (hoodHW + 0.32), H * 0.94, ez - 0.22}
			mats.steel.AddCylinder(p0, p1, 0.055, 0.055, 10, 0, false, true, true)
			mats.chrome.AddCylinder(p1, p2, 0.055, 0.072, 10, 0, false, false, true)
		}
	}

	// Front armored grille bars & glowing twin work floodlights
	mats.steel.AddBox(-hoodHW*0.76, chassisY1+0.06, hoodZFront-0.02, hoodHW*0.76, hoodYTopFront-0.04, hoodZFront+0.10)
	for _, sx := range []float64{-1, 1} {
		lx := sx * hoodHW * 0.64
		ly := hoodYTopFront - 0.12
		mats.steel.AddCylinder(
			mbldVec3{lx, ly, hoodZFront + 0.02},
			mbldVec3{lx, ly, hoodZFront + 0.18},
			0.11, 0.12, 10, 0, false, true, true)
		mats.light.AddCylinder(
			mbldVec3{lx, ly, hoodZFront + 0.17},
			mbldVec3{lx, ly, hoodZFront + 0.21},
			0.095, 0.095, 10, 0, false, false, true)
	}

	// Rear fuel drums & scrap counterweight
	cabZRear := zRear + L*0.08
	cabZFront := hoodZRear + 0.06
	mats.paint.AddBox(-hullHW*1.02, chassisY1, zRear, hullHW*1.02, H*0.56, cabZRear+0.08)
	for _, sx := range []float64{-1, 1} {
		mats.steel.AddCylinder(
			mbldVec3{sx * hullHW * 0.52, H * 0.56, zRear + 0.24},
			mbldVec3{sx * hullHW * 0.52, H * 0.78, zRear + 0.24},
			0.18, 0.18, 12, 0, false, true, true)
	}

	// Spiked roll-cage cab with glowing roof floodlight bar
	beaconReserve := math.Max(0.16, W*0.048*1.9)
	mbldAddOperatorCab(mats, mbldCabSpec{
		zRear:      cabZRear,
		zFront:     cabZFront,
		width:      W * 0.56,
		floorY:     chassisY1,
		roofY:      H - beaconReserve,
		rollSpikes: true,
		lightBar:   true,
		segs:       cfg.segments,
	}, rng)

	// Spiked V-wedge wasteland ram-plow
	mbldAddDozerBlade(mats, mbldBladeSpec{
		zMount:    zRear + (zFront-zRear)*0.30,
		yMount:    trackTopY * 0.48,
		zBlade:    hoodZFront + L*0.20,
		width:     cfg.bladeWidth,
		height:    cfg.bladeHeight,
		lift:      cfg.bladeLift,
		armX:      trackX + trackW*0.58,
		cylTopY:   hoodYTopFront + 0.16,
		cylTopZ:   hoodZFront + 0.06,
		spikedRam: true,
		segs:      cfg.segments,
	}, rng)

	// Jagged dual-hook rear ripper
	if cfg.ripper {
		mbldAddRearRipper(mats, mbldRipperSpec{
			zMount:  zRear,
			yMount:  trackTopY * 1.05,
			width:   hullHW * 1.70,
			shanks:  2,
			jagged:  true,
			groundY: 0.16,
			segs:    cfg.segments,
		})
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Utilities
// ---------------------------------------------------------------------------

type mbldRNG struct {
	state uint64
}

func mbldNewRNG(seed int64) *mbldRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbldRNG{state: s}
}

func (r *mbldRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbldRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func mbldCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mbldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbulldozer-*.tmp")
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
