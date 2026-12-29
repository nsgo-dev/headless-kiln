package authormeshfiretruck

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
	// DefaultMeshExcavatorPreset is the default procedural excavator archetype.
	DefaultMeshExcavatorPreset = "crawler"
	// DefaultMeshExcavatorSegments is the default radial tessellation for cylinders, wheels and beacons.
	DefaultMeshExcavatorSegments = 16
	// DefaultMeshExcavatorSeed is the default deterministic PRNG seed.
	DefaultMeshExcavatorSeed int64 = 1

	mexcMinDim      = 0.4
	mexcMaxDim      = 30.0
	mexcMinSegments = 6
	mexcMaxSegments = 48

	mexcMinBoomAngle   = -15.0
	mexcMaxBoomAngle   = 85.0
	mexcMinStickAngle  = -150.0
	mexcMaxStickAngle  = 30.0
	mexcMinBucketAngle = -140.0
	mexcMaxBucketAngle = 60.0
	mexcMinCabYaw      = -360.0
	mexcMaxCabYaw      = 360.0
)

var mexcValidPresets = []string{"crawler", "mini", "mining", "demolition", "wheeled"}

// MeshExcavatorPresets returns the supported excavator presets.
func MeshExcavatorPresets() []string {
	out := make([]string, len(mexcValidPresets))
	copy(out, mexcValidPresets)
	return out
}

// ParseMeshExcavatorPreset validates and normalizes an excavator preset name.
func ParseMeshExcavatorPreset(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "" {
		return DefaultMeshExcavatorPreset, nil
	}
	for _, valid := range mexcValidPresets {
		if norm == valid {
			return valid, nil
		}
	}
	return "", fmt.Errorf("gen mesh excavator: unknown preset %q (want one of: %s)", s, strings.Join(mexcValidPresets, ", "))
}

type mexcPresetDefaults struct {
	length      float64
	width       float64
	height      float64
	boomAngle   float64
	stickAngle  float64
	bucketAngle float64
	paintColor  string
	trackColor  string
	steelColor  string
	glassColor  string
	lightColor  string
}

func mexcDefaultsForPreset(preset string) mexcPresetDefaults {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "mini":
		return mexcPresetDefaults{
			length:      2.4,
			width:       1.5,
			height:      2.3,
			boomAngle:   45,
			stickAngle:  -65,
			bucketAngle: -42,
			paintColor:  "#f07c19",
			trackColor:  "#26292e",
			steelColor:  "#cfd5dc",
			glassColor:  "#1e3342",
			lightColor:  "#ff9d1a",
		}
	case "mining":
		return mexcPresetDefaults{
			length:      7.2,
			width:       5.2,
			height:      5.8,
			boomAngle:   38,
			stickAngle:  -62,
			bucketAngle: -40,
			paintColor:  "#d99b14",
			trackColor:  "#22252a",
			steelColor:  "#c8cfd8",
			glassColor:  "#192b3a",
			lightColor:  "#ffaa22",
		}
	case "demolition":
		return mexcPresetDefaults{
			length:      4.8,
			width:       3.2,
			height:      3.4,
			boomAngle:   58,
			stickAngle:  -52,
			bucketAngle: -25,
			paintColor:  "#d8521c",
			trackColor:  "#24272c",
			steelColor:  "#d2d7de",
			glassColor:  "#1b2e3d",
			lightColor:  "#ff9414",
		}
	case "wheeled":
		return mexcPresetDefaults{
			length:      4.2,
			width:       2.5,
			height:      3.2,
			boomAngle:   44,
			stickAngle:  -66,
			bucketAngle: -44,
			paintColor:  "#e8b018",
			trackColor:  "#202328",
			steelColor:  "#d0d6dd",
			glassColor:  "#1e3444",
			lightColor:  "#ffa21c",
		}
	default: // crawler
		return mexcPresetDefaults{
			length:      4.4,
			width:       2.8,
			height:      3.1,
			boomAngle:   42,
			stickAngle:  -68,
			bucketAngle: -45,
			paintColor:  "#e5a418",
			trackColor:  "#26292e",
			steelColor:  "#cfd5dc",
			glassColor:  "#1e3342",
			lightColor:  "#ff9d1a",
		}
	}
}

// ParseMeshExcavatorColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseMeshExcavatorColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh excavator: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh excavator: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mexcSRGBToLinear(r)),
		float32(mexcSRGBToLinear(g)),
		float32(mexcSRGBToLinear(b)),
	}, nil
}

func mexcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// MeshExcavatorOptions configures BuildMeshExcavator and WriteMeshExcavatorGLB.
type MeshExcavatorOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	BoomAngle   float64
	StickAngle  float64
	BucketAngle float64
	CabYaw      float64
	Segments    int
	Seed        int64
	PaintColor  string
	TrackColor  string
	SteelColor  string
	GlassColor  string
	LightColor  string

	// Set flags indicate whether angle fields were explicitly provided by the caller;
	// when false and zero, preset defaults are used.
	BoomAngleSet   bool
	StickAngleSet  bool
	BucketAngleSet bool
}

// DefaultMeshExcavatorOptions returns default options for the crawler excavator preset.
func DefaultMeshExcavatorOptions() MeshExcavatorOptions {
	d := mexcDefaultsForPreset(DefaultMeshExcavatorPreset)
	return MeshExcavatorOptions{
		Preset:      DefaultMeshExcavatorPreset,
		Length:      d.length,
		Width:       d.width,
		Height:      d.height,
		BoomAngle:   d.boomAngle,
		StickAngle:  d.stickAngle,
		BucketAngle: d.bucketAngle,
		CabYaw:      0,
		Segments:    DefaultMeshExcavatorSegments,
		Seed:        DefaultMeshExcavatorSeed,
		PaintColor:  d.paintColor,
		TrackColor:  d.trackColor,
		SteelColor:  d.steelColor,
		GlassColor:  d.glassColor,
		LightColor:  d.lightColor,
	}
}

// MeshExcavatorReport summarizes a BuildMeshExcavator or WriteMeshExcavatorGLB run.
type MeshExcavatorReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	BoomAngle   float64    `json:"boomAngle"`
	StickAngle  float64    `json:"stickAngle"`
	BucketAngle float64    `json:"bucketAngle"`
	CabYaw      float64    `json:"cabYaw"`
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

type mexcConfig struct {
	preset      string
	length      float64
	width       float64
	height      float64
	boomAngle   float64
	stickAngle  float64
	bucketAngle float64
	cabYaw      float64
	segments    int
	seed        int64

	paintHex string
	trackHex string
	steelHex string
	glassHex string
	lightHex string

	paintLin [3]float32
	trackLin [3]float32
	steelLin [3]float32
	glassLin [3]float32
	lightLin [3]float32
}

func mexcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mexcNormalizeOptions(opts MeshExcavatorOptions) (mexcConfig, error) {
	preset, err := ParseMeshExcavatorPreset(opts.Preset)
	if err != nil {
		return mexcConfig{}, err
	}
	def := mexcDefaultsForPreset(preset)

	length := opts.Length
	if !mexcIsFinite(length) || length < 0 {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: length must be finite and >= 0, got %v", length)
	}
	if length == 0 {
		length = def.length
	}
	if length < mexcMinDim || length > mexcMaxDim {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: length must be in [%.1f, %.1f], got %v", mexcMinDim, mexcMaxDim, length)
	}

	width := opts.Width
	if !mexcIsFinite(width) || width < 0 {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: width must be finite and >= 0, got %v", width)
	}
	if width == 0 {
		width = def.width
	}
	if width < mexcMinDim || width > mexcMaxDim {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: width must be in [%.1f, %.1f], got %v", mexcMinDim, mexcMaxDim, width)
	}

	height := opts.Height
	if !mexcIsFinite(height) || height < 0 {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: height must be finite and >= 0, got %v", height)
	}
	if height == 0 {
		height = def.height
	}
	if height < mexcMinDim || height > mexcMaxDim {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: height must be in [%.1f, %.1f], got %v", mexcMinDim, mexcMaxDim, height)
	}

	boomAngle := opts.BoomAngle
	if !opts.BoomAngleSet && boomAngle == 0 {
		boomAngle = def.boomAngle
	}
	if !mexcIsFinite(boomAngle) || boomAngle < mexcMinBoomAngle || boomAngle > mexcMaxBoomAngle {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: boom-angle must be in [%.0f, %.0f], got %v", mexcMinBoomAngle, mexcMaxBoomAngle, boomAngle)
	}

	stickAngle := opts.StickAngle
	if !opts.StickAngleSet && stickAngle == 0 {
		stickAngle = def.stickAngle
	}
	if !mexcIsFinite(stickAngle) || stickAngle < mexcMinStickAngle || stickAngle > mexcMaxStickAngle {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: stick-angle must be in [%.0f, %.0f], got %v", mexcMinStickAngle, mexcMaxStickAngle, stickAngle)
	}

	bucketAngle := opts.BucketAngle
	if !opts.BucketAngleSet && bucketAngle == 0 {
		bucketAngle = def.bucketAngle
	}
	if !mexcIsFinite(bucketAngle) || bucketAngle < mexcMinBucketAngle || bucketAngle > mexcMaxBucketAngle {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: bucket-angle must be in [%.0f, %.0f], got %v", mexcMinBucketAngle, mexcMaxBucketAngle, bucketAngle)
	}

	cabYaw := opts.CabYaw
	if !mexcIsFinite(cabYaw) || cabYaw < mexcMinCabYaw || cabYaw > mexcMaxCabYaw {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: cab-yaw must be in [%.0f, %.0f], got %v", mexcMinCabYaw, mexcMaxCabYaw, cabYaw)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = DefaultMeshExcavatorSegments
	}
	if segments < mexcMinSegments || segments > mexcMaxSegments {
		return mexcConfig{}, fmt.Errorf("gen mesh excavator: segments must be in [%d, %d], got %d", mexcMinSegments, mexcMaxSegments, segments)
	}

	paintHex := strings.TrimSpace(opts.PaintColor)
	if paintHex == "" {
		paintHex = def.paintColor
	}
	paintLin, err := ParseMeshExcavatorColor(paintHex)
	if err != nil {
		return mexcConfig{}, diag.Usagef("-paint-color: %v", err)
	}

	trackHex := strings.TrimSpace(opts.TrackColor)
	if trackHex == "" {
		trackHex = def.trackColor
	}
	trackLin, err := ParseMeshExcavatorColor(trackHex)
	if err != nil {
		return mexcConfig{}, diag.Usagef("-track-color: %v", err)
	}

	steelHex := strings.TrimSpace(opts.SteelColor)
	if steelHex == "" {
		steelHex = def.steelColor
	}
	steelLin, err := ParseMeshExcavatorColor(steelHex)
	if err != nil {
		return mexcConfig{}, diag.Usagef("-steel-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = def.glassColor
	}
	glassLin, err := ParseMeshExcavatorColor(glassHex)
	if err != nil {
		return mexcConfig{}, diag.Usagef("-glass-color: %v", err)
	}

	lightHex := strings.TrimSpace(opts.LightColor)
	if lightHex == "" {
		lightHex = def.lightColor
	}
	lightLin, err := ParseMeshExcavatorColor(lightHex)
	if err != nil {
		return mexcConfig{}, diag.Usagef("-light-color: %v", err)
	}

	return mexcConfig{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		boomAngle:   boomAngle,
		stickAngle:  stickAngle,
		bucketAngle: bucketAngle,
		cabYaw:      cabYaw,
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

// BuildMeshExcavator constructs a deterministic procedural excavator heavy-equipment vehicle model.
func BuildMeshExcavator(opts MeshExcavatorOptions) (*scenemodel.Built, MeshExcavatorReport, error) {
	cfg, err := mexcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshExcavatorReport{}, err
	}

	mats := mexcBuffers{
		paint: &mexcSubmesh{},
		track: &mexcSubmesh{},
		steel: &mexcSubmesh{},
		glass: &mexcSubmesh{},
		light: &mexcSubmesh{},
	}
	rng := mexcNewRNG(cfg.seed)

	// Build undercarriage (always grounded, aligned with +Z forward).
	var deckY float64
	switch cfg.preset {
	case "wheeled":
		deckY = mexcBuildWheeledUndercarriage(&mats, cfg, rng)
	case "mini":
		deckY = mexcBuildTrackedUndercarriage(&mats, cfg, rng, true, false)
	case "mining":
		deckY = mexcBuildTrackedUndercarriage(&mats, cfg, rng, false, true)
	default: // crawler, demolition
		deckY = mexcBuildTrackedUndercarriage(&mats, cfg, rng, false, false)
	}

	// Build rotating upper house, cab, boom, stick, hydraulics and attachment.
	yawRad := cfg.cabYaw * math.Pi / 180.0
	tr := mexcTransform{yaw: yawRad}
	boomFoot := mexcBuildUpperHouse(&mats, cfg, rng, deckY, tr)
	mexcBuildArmAndAttachment(&mats, cfg, rng, deckY, boomFoot, tr)

	// Ground strictly at Y = 0 so tracks/tires/outriggers sit flush on the ground plane.
	allBufs := []*mexcSubmesh{mats.paint, mats.track, mats.steel, mats.glass, mats.light}
	minY := mexcCombinedMinY(allBufs)
	if math.IsInf(minY, 0) || math.IsNaN(minY) {
		return nil, MeshExcavatorReport{}, errors.New("gen mesh excavator: generated empty geometry")
	}
	if minY != 0 {
		for _, b := range allBufs {
			b.TranslateY(-minY)
		}
	}

	// Build multi-material PBR parts.
	type matSpec struct {
		buf *mexcSubmesh
		mat scenemodel.Material
	}
	trackRough := float32(0.62)
	trackMetal := float32(0.45)
	if cfg.preset == "wheeled" {
		trackRough = 0.78
		trackMetal = 0.12
	}
	specs := []matSpec{
		{
			buf: mats.paint,
			mat: scenemodel.Material{
				Name:      "excavator_paint",
				BaseColor: math3d.Vec4{X: cfg.paintLin[0], Y: cfg.paintLin[1], Z: cfg.paintLin[2], W: 1},
				Roughness: 0.36,
				Metallic:  0.18,
			},
		},
		{
			buf: mats.track,
			mat: scenemodel.Material{
				Name:      "excavator_track",
				BaseColor: math3d.Vec4{X: cfg.trackLin[0], Y: cfg.trackLin[1], Z: cfg.trackLin[2], W: 1},
				Roughness: trackRough,
				Metallic:  trackMetal,
			},
		},
		{
			buf: mats.steel,
			mat: scenemodel.Material{
				Name:      "excavator_steel",
				BaseColor: math3d.Vec4{X: cfg.steelLin[0], Y: cfg.steelLin[1], Z: cfg.steelLin[2], W: 1},
				Roughness: 0.20,
				Metallic:  0.90,
			},
		},
		{
			buf: mats.glass,
			mat: scenemodel.Material{
				Name:      "excavator_glass",
				BaseColor: math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: 1},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			buf: mats.light,
			mat: scenemodel.Material{
				Name:      "excavator_light",
				BaseColor: math3d.Vec4{X: cfg.lightLin[0], Y: cfg.lightLin[1], Z: cfg.lightLin[2], W: 1},
				Roughness: 0.15,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: cfg.lightLin[0] * 2.2,
					Y: cfg.lightLin[1] * 2.2,
					Z: cfg.lightLin[2] * 2.2,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	localBounds := math3d.AABBEmpty()

	for _, sp := range specs {
		if len(sp.buf.positions) == 0 || len(sp.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.buf.positions,
			Normals:   sp.buf.normals,
			UVs:       sp.buf.uvs,
			Indices:   sp.buf.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		for _, v := range mesh.Positions {
			localBounds = localBounds.ExpandPoint(v)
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
		return nil, MeshExcavatorReport{}, errors.New("gen mesh excavator: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	nodeName := "excavator_" + cfg.preset
	node := scene3d.NewNode(nodeName)
	node.SetLocalBounds(localBounds)
	if err := root.AddChild(node); err != nil {
		return nil, MeshExcavatorReport{}, fmt.Errorf("gen mesh excavator: build scene graph: %w", err)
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

	rep := MeshExcavatorReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		BoomAngle:   cfg.boomAngle,
		StickAngle:  cfg.stickAngle,
		BucketAngle: cfg.bucketAngle,
		CabYaw:      cfg.cabYaw,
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
		BoundsMin:   mexcCleanVec3(bMin),
		BoundsMax:   mexcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshExcavatorGLB generates a procedural excavator and writes a deterministic GLB atomically to outPath.
func WriteMeshExcavatorGLB(outPath string, opts MeshExcavatorOptions) (MeshExcavatorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshExcavatorReport{}, errors.New("gen mesh excavator: output path is required")
	}
	built, rep, err := BuildMeshExcavator(opts)
	if err != nil {
		return MeshExcavatorReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshExcavatorReport{}, fmt.Errorf("gen mesh excavator: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshExcavatorReport{}, fmt.Errorf("gen mesh excavator: mkdir: %w", err)
	}
	if err := mexcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshExcavatorReport{}, fmt.Errorf("gen mesh excavator: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// ---------------------------------------------------------------------------
// Undercarriage builders
// ---------------------------------------------------------------------------

type mexcBuffers struct {
	paint *mexcSubmesh
	track *mexcSubmesh
	steel *mexcSubmesh
	glass *mexcSubmesh
	light *mexcSubmesh
}

// mexcBuildTrackedUndercarriage builds twin caterpillar tracks, X-frame carbody, slew ring,
// optional front dozer leveling blade (mini), and optional mining boarding steps.
// Returns the Y height of the upper house floor deck.
func mexcBuildTrackedUndercarriage(b *mexcBuffers, cfg mexcConfig, rng *mexcRNG, isMini, isMining bool) float64 {
	id := mexcTransform{}
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	// Track proportions relative to undercarriage width/length/height.
	trackH := math.Min(H*0.28, L*0.22)
	if isMini {
		trackH = math.Min(H*0.22, L*0.24)
	} else if isMining {
		trackH = math.Min(H*0.26, L*0.23)
	}
	trackR := trackH * 0.44
	shoeThick := trackH * 0.08
	trackW := W * 0.23
	if isMining {
		trackW = W * 0.27
	}
	trackCenterX := W*0.5 - trackW*0.5
	trackHalfLen := L*0.5 - trackR - shoeThick
	if trackHalfLen < trackR {
		trackHalfLen = trackR
	}
	wheelY := trackR + shoeThick

	// Subtle deterministic seed variation in grouser lug phase and step detail.
	grouserPhase := rng.RangeF(0, 0.06)

	for _, side := range []float64{-1, 1} {
		cx := side * trackCenterX

		// Main side track beam frame.
		b.track.AddBox(
			mexcV(cx, wheelY, 0),
			mexcV(trackW*0.72, trackR*1.05, trackHalfLen*1.85),
			id,
		)
		// Guard skirt strip along outer side of track frame.
		b.track.AddBox(
			mexcV(cx+side*trackW*0.38, wheelY+trackR*0.18, 0),
			mexcV(trackW*0.10, trackR*0.52, trackHalfLen*1.75),
			id,
		)

		// Rear drive sprocket (-Z) and front idler wheel (+Z).
		for _, endZ := range []float64{-trackHalfLen, trackHalfLen} {
			p0 := mexcV(cx-trackW*0.44, wheelY, endZ)
			p1 := mexcV(cx+trackW*0.44, wheelY, endZ)
			b.track.AddCylinder(p0, p1, trackR*0.92, trackR*0.92, segs, true, id)
			// Steel central hub cap & axle bolt ring.
			h0 := mexcV(cx-trackW*0.48, wheelY, endZ)
			h1 := mexcV(cx+trackW*0.48, wheelY, endZ)
			b.steel.AddCylinder(h0, h1, trackR*0.42, trackR*0.42, segs, true, id)
		}

		// Sprocket teeth lugs on rear drive sprocket.
		numLugs := 10
		if isMining {
			numLugs = 12
		}
		for i := 0; i < numLugs; i++ {
			ang := 2*math.Pi*float64(i)/float64(numLugs) + grouserPhase
			ly := wheelY + math.Sin(ang)*trackR*0.94
			lz := -trackHalfLen + math.Cos(ang)*trackR*0.94
			b.steel.AddBox(
				mexcV(cx, ly, lz),
				mexcV(trackW*0.78, trackR*0.16, trackR*0.16),
				id,
			)
		}

		// Bottom track rollers & top carrier rollers.
		numBottom := 6
		numTop := 2
		if isMini {
			numBottom = 4
			numTop = 1
		} else if isMining {
			numBottom = 8
			numTop = 3
		}
		rollerR := trackR * 0.34
		for i := 0; i < numBottom; i++ {
			t := -0.78 + 1.56*float64(i)/float64(numBottom-1)
			rz := t * trackHalfLen
			b.steel.AddCylinder(
				mexcV(cx-trackW*0.40, shoeThick+rollerR, rz),
				mexcV(cx+trackW*0.40, shoeThick+rollerR, rz),
				rollerR, rollerR, max(6, segs/2), true, id,
			)
		}
		for i := 0; i < numTop; i++ {
			var t float64
			if numTop == 1 {
				t = 0
			} else {
				t = -0.5 + float64(i)/float64(numTop-1)
			}
			rz := t * trackHalfLen
			b.steel.AddCylinder(
				mexcV(cx-trackW*0.36, wheelY+trackR*0.76, rz),
				mexcV(cx+trackW*0.36, wheelY+trackR*0.76, rz),
				rollerR*0.78, rollerR*0.78, max(6, segs/2), true, id,
			)
		}

		// Continuous track belt top and bottom runs.
		beltTopY := wheelY + trackR + shoeThick*0.5
		beltBotY := shoeThick * 0.5
		b.track.AddBox(mexcV(cx, beltTopY, 0), mexcV(trackW, shoeThick, trackHalfLen*2.02), id)
		b.track.AddBox(mexcV(cx, beltBotY, 0), mexcV(trackW, shoeThick, trackHalfLen*2.02), id)

		// Individual grouser tread pads along top, bottom, and semicircular front/rear arcs.
		padSpacing := trackR * 0.42
		numFlat := max(5, int(math.Round((trackHalfLen*2)/padSpacing)))
		padDepth := padSpacing * 0.76
		grouserH := shoeThick * 0.55
		for i := 0; i < numFlat; i++ {
			z := -trackHalfLen + (float64(i)+0.5)*(trackHalfLen*2)/float64(numFlat)
			// Top grouser rib.
			b.track.AddBox(mexcV(cx, beltTopY+shoeThick*0.5+grouserH*0.5, z), mexcV(trackW*1.02, grouserH, padDepth*0.38), id)
			// Bottom grouser rib (contacts ground at Y = 0).
			b.track.AddBox(mexcV(cx, grouserH*0.5, z), mexcV(trackW*1.02, grouserH, padDepth*0.38), id)
		}
		// Curved end track shoes wrapping front idler and rear sprocket.
		arcSteps := max(6, segs/2)
		for _, endSign := range []float64{-1, 1} {
			endZ := endSign * trackHalfLen
			for i := 0; i < arcSteps; i++ {
				t := (float64(i) + 0.5) / float64(arcSteps)
				ang := -math.Pi*0.5 + t*math.Pi // -pi/2 (bottom) to +pi/2 (top)
				rz := endZ + endSign*math.Cos(ang)*(trackR+shoeThick*0.55)
				ry := wheelY + math.Sin(ang)*(trackR+shoeThick*0.55)
				nOut := mexcV(0, math.Sin(ang), endSign*math.Cos(ang))
				tang := mexcV(0, math.Cos(ang), -endSign*math.Sin(ang))
				b.track.AddOrientedBox(
					mexcV(cx, ry, rz),
					mexcV(1, 0, 0),
					nOut,
					tang,
					trackW*1.02, shoeThick*1.05, padDepth*0.85,
					id,
				)
			}
		}
	}

	// Central X-frame carbody connecting left and right track beams.
	carbodyY := wheelY + trackR*0.22
	carbodyH := trackR * 0.72
	innerSpan := trackCenterX*2 - trackW*0.6
	b.track.AddBox(mexcV(0, carbodyY, 0), mexcV(innerSpan*0.62, carbodyH, L*0.42), id)
	// Four diagonal X-legs to the track frames.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mexcV(sx*innerSpan*0.18, carbodyY, sz*L*0.12)
			p1 := mexcV(sx*(trackCenterX-trackW*0.28), wheelY, sz*trackHalfLen*0.58)
			b.track.AddTaperedBox(p0, p1, trackW*0.48, carbodyH*0.78, trackW*0.42, carbodyH*0.66, id)
		}
	}

	// Slew ring turret pedestal (track steel lower race + polished steel bearing ring).
	slewBaseY := carbodyY + carbodyH*0.5
	slewH := trackR * 0.62
	slewR := math.Min(W*0.26, L*0.20)
	b.track.AddCylinder(
		mexcV(0, slewBaseY, 0),
		mexcV(0, slewBaseY+slewH*0.72, 0),
		slewR*1.05, slewR*0.98, segs, true, id,
	)
	b.steel.AddCylinder(
		mexcV(0, slewBaseY+slewH*0.70, 0),
		mexcV(0, slewBaseY+slewH, 0),
		slewR*0.94, slewR*0.94, segs, true, id,
	)

	// Mini excavator front dozer leveling blade with twin push arms & lift cylinder.
	if isMini {
		bladeZ := L*0.5 + L*0.14
		bladeW := W * 1.04
		bladeH := trackH * 0.68
		bladeY := bladeH * 0.50

		// Curved moldboard (2 angled segments) + hardened steel cutting edge.
		b.paint.AddBox(mexcV(0, bladeY+bladeH*0.12, bladeZ), mexcV(bladeW, bladeH*0.68, L*0.045), id)
		b.paint.AddTaperedBox(
			mexcV(0, bladeH*0.16, bladeZ+L*0.02),
			mexcV(0, bladeH*0.88, bladeZ-L*0.02),
			bladeW, L*0.035, bladeW, L*0.04, id,
		)
		b.steel.AddBox(mexcV(0, bladeH*0.06, bladeZ+L*0.03), mexcV(bladeW*1.01, bladeH*0.12, L*0.03), id)
		// Twin push arms connecting carbody front to blade back.
		for _, side := range []float64{-1, 1} {
			p0 := mexcV(side*W*0.24, wheelY*0.78, L*0.18)
			p1 := mexcV(side*bladeW*0.34, bladeY*0.72, bladeZ-L*0.03)
			b.paint.AddTaperedBox(p0, p1, W*0.06, trackH*0.14, W*0.055, trackH*0.12, id)
		}
		// Central hydraulic blade lift cylinder.
		mexcAddHydraulicCylinder(
			b.paint, b.steel,
			mexcV(0, carbodyY+carbodyH*0.1, L*0.20),
			mexcV(0, bladeY+bladeH*0.28, bladeZ-L*0.03),
			W*0.032, max(8, segs/2), id,
		)
	}

	// Mining excavator undercarriage boarding steps on left side.
	if isMining {
		stepX := -(trackCenterX + trackW*0.54)
		for i := 0; i < 3; i++ {
			sy := trackH * (0.28 + 0.24*float64(i))
			b.steel.AddBox(mexcV(stepX, sy, 0), mexcV(trackW*0.16, trackH*0.04, L*0.14), id)
		}
	}

	return slewBaseY + slewH
}

// mexcBuildWheeledUndercarriage builds a rubber-tired municipal excavator chassis with
// 4 twin-wheel tire assemblies, axles, fenders, deployable outrigger stabilizer legs, and work lights.
func mexcBuildWheeledUndercarriage(b *mexcBuffers, cfg mexcConfig, rng *mexcRNG) float64 {
	id := mexcTransform{}
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	wheelR := math.Min(H*0.19, L*0.145)
	tireW := W * 0.115
	axleZ := L * 0.30
	chassisH := wheelR * 0.56
	chassisY := wheelR + chassisH*0.42
	chassisW := W * 0.56

	// Main welded chassis box frame.
	b.track.AddBox(mexcV(0, chassisY, 0), mexcV(chassisW, chassisH, L*0.86), id)
	// Painted side skirts / toolboxes between axles.
	b.paint.AddBox(mexcV(0, chassisY, 0), mexcV(W*0.76, chassisH*0.76, L*0.30), id)

	// Front and rear solid axles with differential pumpkins + 4 twin-tire wheel assemblies.
	treadPhase := rng.RangeF(0, 0.25)
	for _, zSign := range []float64{-1, 1} {
		az := zSign * axleZ
		// Axle beam & differential housing.
		b.track.AddCylinder(mexcV(-W*0.42, wheelR, az), mexcV(W*0.42, wheelR, az), wheelR*0.18, wheelR*0.18, max(8, segs/2), true, id)
		b.track.AddCylinder(mexcV(0, wheelR, az-wheelR*0.24), mexcV(0, wheelR, az+wheelR*0.24), wheelR*0.32, wheelR*0.32, max(8, segs/2), true, id)

		for _, xSign := range []float64{-1, 1} {
			// Twin rubber tires (inner + outer dual wheels).
			outerX := xSign * (W*0.5 - tireW*0.5)
			innerX := xSign * (W*0.5 - tireW*1.65)
			for _, wx := range []float64{innerX, outerX} {
				b.track.AddCylinder(
					mexcV(wx-tireW*0.46, wheelR, az),
					mexcV(wx+tireW*0.46, wheelR, az),
					wheelR, wheelR, segs, true, id,
				)
				// Steel wheel rim & lug hub.
				b.steel.AddCylinder(
					mexcV(wx-tireW*0.49, wheelR, az),
					mexcV(wx+tireW*0.49, wheelR, az),
					wheelR*0.56, wheelR*0.56, segs, true, id,
				)
				// Tire tread lugs around circumference.
				numTreads := max(10, segs)
				for ti := 0; ti < numTreads; ti++ {
					ang := 2*math.Pi*float64(ti)/float64(numTreads) + treadPhase
					ty := wheelR + math.Sin(ang)*wheelR*0.99
					tz := az + math.Cos(ang)*wheelR*0.99
					nOut := mexcV(0, math.Sin(ang), math.Cos(ang))
					tang := mexcV(0, math.Cos(ang), -math.Sin(ang))
					b.track.AddOrientedBox(
						mexcV(wx, ty, tz),
						mexcV(1, 0, 0),
						nOut,
						tang,
						tireW*0.86, wheelR*0.055, wheelR*0.11,
						id,
					)
				}
			}
			// Painted mudguard fender over each twin-wheel set.
			fenderX := (innerX + outerX) * 0.5
			b.paint.AddBox(mexcV(fenderX, wheelR*2.04, az), mexcV(tireW*2.25, wheelR*0.08, wheelR*1.45), id)
		}
	}

	// 4 outrigger stabilizer legs (front & rear corners) with hydraulic cylinders and ground foot pads.
	padH := wheelR * 0.14
	padW := W * 0.18
	padL := L * 0.11
	for _, zSign := range []float64{-1, 1} {
		outZ := zSign * (L * 0.43)
		// Transverse outrigger crossbeam.
		b.paint.AddBox(mexcV(0, chassisY-chassisH*0.1, outZ), mexcV(W*0.86, chassisH*0.55, L*0.09), id)

		for _, xSign := range []float64{-1, 1} {
			hip := mexcV(xSign*W*0.40, chassisY, outZ)
			footTop := mexcV(xSign*W*0.62, padH, outZ+zSign*L*0.07)
			// Stabilizer arm.
			b.paint.AddTaperedBox(hip, footTop, W*0.065, chassisH*0.42, W*0.055, chassisH*0.30, id)
			// Stabilizer hydraulic jack cylinder.
			mexcAddHydraulicCylinder(
				b.paint, b.steel,
				mexcV(xSign*W*0.46, chassisY+chassisH*0.24, outZ),
				mexcV(xSign*W*0.58, padH*1.5, outZ+zSign*L*0.05),
				W*0.028, max(8, segs/2), id,
			)
			// Steel ground-contact foot pad at Y = 0.
			b.steel.AddBox(mexcV(footTop.x, padH*0.5, footTop.z), mexcV(padW, padH, padL), id)
		}

		// Front and rear road/work floodlights mounted on bumper ends.
		for _, xSign := range []float64{-1, 1} {
			lx := xSign * W * 0.30
			lz := zSign * (L*0.45 + L*0.015)
			b.track.AddBox(mexcV(lx, chassisY+chassisH*0.08, lz), mexcV(W*0.09, chassisH*0.34, L*0.03), id)
			b.light.AddBox(mexcV(lx, chassisY+chassisH*0.08, lz+zSign*L*0.018), mexcV(W*0.072, chassisH*0.24, L*0.012), id)
		}
	}

	// Slew ring turret pedestal.
	slewBaseY := chassisY + chassisH*0.5
	slewH := wheelR * 0.44
	slewR := math.Min(W*0.28, L*0.18)
	b.track.AddCylinder(mexcV(0, slewBaseY, 0), mexcV(0, slewBaseY+slewH*0.72, 0), slewR*1.04, slewR*0.98, segs, true, id)
	b.steel.AddCylinder(mexcV(0, slewBaseY+slewH*0.70, 0), mexcV(0, slewBaseY+slewH, 0), slewR*0.94, slewR*0.94, segs, true, id)

	return slewBaseY + slewH
}

// ---------------------------------------------------------------------------
// Upper rotating house, counterweight, engine hood, cab, beacon & handrails
// ---------------------------------------------------------------------------

// mexcBuildUpperHouse builds the rotating superstructure and returns the boom foot pivot point
// in upper-house local coordinates (before cabYaw).
func mexcBuildUpperHouse(b *mexcBuffers, cfg mexcConfig, rng *mexcRNG, deckY float64, tr mexcTransform) mexcVec3 {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	isMini := cfg.preset == "mini"
	isMining := cfg.preset == "mining"
	isDemo := cfg.preset == "demolition"

	// Target top of cab roof aligns cleanly with cfg.height.
	upperAvailH := math.Max(H-deckY, H*0.52)

	houseW := W * 0.94
	houseL := L * 0.84
	if isMini {
		houseW = W * 0.90
		houseL = L * 0.72
	} else if isMining {
		houseW = W * 0.96
		houseL = L * 0.94
	} else if isDemo {
		houseW = W * 0.94
		houseL = L * 0.92
	}

	deckThick := upperAvailH * 0.10
	houseCenterZ := -L * 0.08
	if isMini {
		houseCenterZ = -L * 0.03 // compact zero-tail-swing
	} else if isMining || isDemo {
		houseCenterZ = -L * 0.14 // heavy rear overhang for counterweight
	}

	// Main steel turntable deck plate.
	b.track.AddBox(mexcV(0, deckY+deckThick*0.5, houseCenterZ), mexcV(houseW*0.98, deckThick, houseL*0.96), tr)

	// Engine compartment / rear body block (right & rear portion of house).
	engH := upperAvailH * 0.44
	if isMini {
		engH = upperAvailH * 0.34
	} else if isMining {
		engH = upperAvailH * 0.48
	}
	engY := deckY + deckThick + engH*0.5
	engZ := houseCenterZ - houseL*0.14
	engL := houseL * 0.62
	b.paint.AddBox(mexcV(houseW*0.04, engY, engZ), mexcV(houseW*0.88, engH, engL), tr)

	// Sloped upper engine hood cover.
	hoodH := engH * 0.24
	hoodY := deckY + deckThick + engH + hoodH*0.5
	b.paint.AddBox(mexcV(houseW*0.10, hoodY, engZ-engL*0.04), mexcV(houseW*0.64, hoodH, engL*0.76), tr)

	// Engine hood cooling louver slats (steel) on right side and top.
	louverCount := 5
	if isMining {
		louverCount = 7
	}
	for i := 0; i < louverCount; i++ {
		lz := engZ - engL*0.30 + engL*0.60*float64(i)/float64(louverCount-1)
		b.steel.AddBox(
			mexcV(houseW*0.49, engY+engH*0.08, lz),
			mexcV(houseW*0.025, engH*0.42, engL*0.045),
			tr,
		)
	}
	// Top radiator grille panel.
	b.track.AddBox(mexcV(houseW*0.10, hoodY+hoodH*0.52, engZ-engL*0.04), mexcV(houseW*0.42, hoodH*0.12, engL*0.44), tr)

	// Heavy rear counterweight block (rounded stepped profile).
	cwDepth := houseL * 0.24
	if isMining || isDemo {
		cwDepth = houseL * 0.30
	} else if isMini {
		cwDepth = houseL * 0.22
	}
	cwH := engH * 1.06
	cwZ := houseCenterZ - houseL*0.5 - cwDepth*0.28
	cwY := deckY + deckThick + cwH*0.46
	b.paint.AddBox(mexcV(0, cwY, cwZ), mexcV(houseW*0.96, cwH, cwDepth), tr)
	// Rounded rear counterweight corners (vertical cylinders).
	cwCornerR := cwDepth * 0.44
	for _, side := range []float64{-1, 1} {
		b.paint.AddCylinder(
			mexcV(side*(houseW*0.48-cwCornerR*0.6), cwY-cwH*0.46, cwZ-cwDepth*0.15),
			mexcV(side*(houseW*0.48-cwCornerR*0.6), cwY+cwH*0.46, cwZ-cwDepth*0.15),
			cwCornerR, cwCornerR, max(8, segs/2), true, tr,
		)
	}
	// Dark steel counterweight bumper band & rear warning lights.
	b.track.AddBox(mexcV(0, cwY-cwH*0.18, cwZ-cwDepth*0.52), mexcV(houseW*0.82, cwH*0.18, cwDepth*0.08), tr)
	for _, side := range []float64{-1, 1} {
		b.light.AddBox(mexcV(side*houseW*0.36, cwY+cwH*0.20, cwZ-cwDepth*0.52), mexcV(houseW*0.08, cwH*0.12, cwDepth*0.06), tr)
	}
	// Mining oversized upper counterweight ballast tier.
	if isMining {
		b.paint.AddBox(mexcV(0, cwY+cwH*0.62, cwZ+cwDepth*0.04), mexcV(houseW*0.86, cwH*0.32, cwDepth*0.82), tr)
	}

	// Exhaust muffler stack(s) with angled rain cap.
	exStackCount := 1
	if isMining {
		exStackCount = 2
	}
	exBaseY := hoodY + hoodH*0.45
	exH := upperAvailH * 0.28
	exR := houseW * 0.032
	for ei := 0; ei < exStackCount; ei++ {
		exX := houseW * 0.22
		if exStackCount == 2 {
			exX = houseW * (0.14 + 0.16*float64(ei))
		}
		exZ := engZ - engL*0.24
		b.track.AddCylinder(mexcV(exX, exBaseY, exZ), mexcV(exX, exBaseY+exH*0.82, exZ), exR, exR*0.92, max(8, segs/2), true, tr)
		// Angled tip pointing rearward.
		b.steel.AddCylinder(
			mexcV(exX, exBaseY+exH*0.80, exZ),
			mexcV(exX, exBaseY+exH, exZ-exR*1.6),
			exR*0.90, exR*0.82, max(8, segs/2), true, tr,
		)
	}
	// Air filter intake drum.
	b.track.AddCylinder(
		mexcV(houseW*0.32, exBaseY, engZ+engL*0.08),
		mexcV(houseW*0.32, exBaseY+exH*0.45, engZ+engL*0.08),
		exR*1.65, exR*1.65, max(8, segs/2), true, tr,
	)

	// Right-side front hydraulic tank & valve bay housing.
	tankH := engH * 0.88
	b.paint.AddBox(
		mexcV(houseW*0.30, deckY+deckThick+tankH*0.5, houseCenterZ+houseL*0.26),
		mexcV(houseW*0.34, tankH, houseL*0.34),
		tr,
	)

	// Safety handrails along engine deck (crawler, mining, demolition, wheeled).
	if !isMini {
		railY := hoodY + hoodH*0.5 + upperAvailH*0.18
		railR := houseW * 0.011
		railX := houseW * 0.44
		railZ0 := engZ - engL*0.34
		railZ1 := houseCenterZ + houseL*0.38
		b.steel.AddCylinder(mexcV(railX, railY, railZ0), mexcV(railX, railY, railZ1), railR, railR, 6, true, tr)
		for _, pz := range []float64{railZ0, (railZ0 + railZ1) * 0.5, railZ1} {
			b.steel.AddCylinder(mexcV(railX, hoodY, pz), mexcV(railX, railY, pz), railR, railR, 6, true, tr)
		}
	}

	// Operator cab on the left (-X) side of the upper house.
	cabW := houseW * 0.40
	cabL := houseL * 0.46
	cabX := -houseW*0.5 + cabW*0.52
	cabZ := houseCenterZ + houseL*0.22
	cabFloorY := deckY + deckThick
	cabH := upperAvailH * 0.78

	if isMining {
		// Elevated dual-deck pedestal & access catwalk for open-pit mining cab.
		pedH := upperAvailH * 0.28
		b.paint.AddBox(mexcV(cabX, cabFloorY+pedH*0.5, cabZ), mexcV(cabW*1.04, pedH, cabL*1.06), tr)
		// Catwalk grating alongside cab.
		b.steel.AddBox(mexcV(-houseW*0.54, cabFloorY+pedH, houseCenterZ), mexcV(houseW*0.14, deckThick*0.45, houseL*0.76), tr)
		// Catwalk safety handrail.
		cwRailX := -houseW * 0.60
		cwRailTop := cabFloorY + pedH + upperAvailH*0.22
		cwRailR := houseW * 0.010
		b.steel.AddCylinder(mexcV(cwRailX, cwRailTop, houseCenterZ-houseL*0.36), mexcV(cwRailX, cwRailTop, houseCenterZ+houseL*0.36), cwRailR, cwRailR, 6, true, tr)
		for _, pz := range []float64{houseCenterZ - houseL*0.36, houseCenterZ, houseCenterZ + houseL*0.36} {
			b.steel.AddCylinder(mexcV(cwRailX, cabFloorY+pedH, pz), mexcV(cwRailX, cwRailTop, pz), cwRailR, cwRailR, 6, true, tr)
		}
		cabFloorY += pedH
		cabH = upperAvailH * 0.54
	}

	if isMini {
		// Open 4-post ROPS canopy frame for urban mini-excavator.
		mexcBuildOpenROPSCab(b, cabX, cabFloorY, cabZ, cabW, cabH, cabL, segs, tr)
	} else {
		// Glazed operator cab with pillars, tinted windows, seat, roof guard & amber beacon.
		mexcBuildGlazedCab(b, cabX, cabFloorY, cabZ, cabW, cabH, cabL, segs, isDemo, tr)
	}

	// Boom foot mounting twin lug brackets on front center-right of upper house.
	boomX := houseW * 0.07
	if isMini {
		boomX = 0 // centered swing-post on mini
	}
	boomFootY := deckY + deckThick + engH*0.42
	boomFootZ := houseCenterZ + houseL*0.44
	lugSpread := houseW * 0.11
	for _, side := range []float64{-1, 1} {
		b.paint.AddBox(
			mexcV(boomX+side*lugSpread, boomFootY-engH*0.08, boomFootZ-houseL*0.05),
			mexcV(houseW*0.045, engH*0.54, houseL*0.20),
			tr,
		)
	}
	// Steel boom foot pivot pin.
	b.steel.AddCylinder(
		mexcV(boomX-lugSpread*1.35, boomFootY, boomFootZ),
		mexcV(boomX+lugSpread*1.35, boomFootY, boomFootZ),
		houseW*0.032, houseW*0.032, max(8, segs/2), true, tr,
	)

	// Mini excavator swing-post swivel casting.
	if isMini {
		b.track.AddCylinder(
			mexcV(boomX, deckY+deckThick, boomFootZ-houseL*0.03),
			mexcV(boomX, boomFootY+engH*0.24, boomFootZ-houseL*0.03),
			houseW*0.095, houseW*0.095, max(8, segs/2), true, tr,
		)
	}

	// Subtle deterministic antenna mast on rear roof of house.
	antZ := engZ - engL*0.32 + rng.RangeF(-0.04, 0.04)*L
	b.steel.AddCylinder(
		mexcV(houseW*0.36, hoodY+hoodH*0.45, antZ),
		mexcV(houseW*0.36, cabFloorY+cabH+upperAvailH*0.14, antZ),
		houseW*0.006, houseW*0.004, 6, true, tr,
	)

	return mexcV(boomX, boomFootY, boomFootZ)
}

func mexcBuildGlazedCab(b *mexcBuffers, cx, floorY, cz, cw, ch, cl float64, segs int, isDemo bool, tr mexcTransform) {
	lowerH := ch * 0.34
	upperH := ch * 0.58
	roofH := ch * 0.08
	pillar := math.Min(cw, cl) * 0.075

	// Lower painted cab tub.
	b.paint.AddBox(mexcV(cx, floorY+lowerH*0.5, cz), mexcV(cw, lowerH, cl), tr)

	// 4 vertical corner pillars (front pillars slightly tilted inward at top via tapered box).
	winBot := floorY + lowerH
	winTop := winBot + upperH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(cw*0.5-pillar*0.5)
			pzBot := cz + sz*(cl*0.5-pillar*0.5)
			pzTop := pzBot
			if sz > 0 {
				pzTop -= cl * 0.06 // slight aerodynamic front windshield rake
			}
			b.paint.AddTaperedBox(
				mexcV(px, winBot, pzBot),
				mexcV(px, winTop, pzTop),
				pillar, pillar, pillar*0.92, pillar*0.92, tr,
			)
		}
	}

	// Roof cap with slight front visor overhang.
	roofY := winTop + roofH*0.5
	b.paint.AddBox(mexcV(cx, roofY, cz-cl*0.01), mexcV(cw*1.02, roofH, cl*0.98), tr)
	// Dark interior seat & console silhouette visible behind glass.
	b.track.AddBox(mexcV(cx, winBot+upperH*0.18, cz-cl*0.10), mexcV(cw*0.46, upperH*0.52, cl*0.34), tr)

	// Recessed tinted glass panels: front windshield, left/right windows, rear window, roof skylight.
	glassThick := pillar * 0.28
	// Front windshield (raked to match front pillars).
	b.glass.AddTaperedBox(
		mexcV(cx, winBot+pillar*0.2, cz+cl*0.5-pillar*0.45),
		mexcV(cx, winTop-pillar*0.2, cz+cl*0.44-pillar*0.45),
		cw-pillar*2.05, glassThick, cw-pillar*2.05, glassThick, tr,
	)
	// Rear window.
	b.glass.AddBox(mexcV(cx, winBot+upperH*0.5, cz-cl*0.5+pillar*0.45), mexcV(cw-pillar*2.05, upperH-pillar*0.4, glassThick), tr)
	// Left & right side windows.
	for _, sx := range []float64{-1, 1} {
		b.glass.AddBox(
			mexcV(cx+sx*(cw*0.5-pillar*0.45), winBot+upperH*0.5, cz-cl*0.02),
			mexcV(glassThick, upperH-pillar*0.4, cl*0.90-pillar*1.9),
			tr,
		)
	}
	// Roof skylight glass.
	b.glass.AddBox(mexcV(cx, roofY+roofH*0.48, cz+cl*0.08), mexcV(cw*0.56, roofH*0.16, cl*0.34), tr)

	// FOPS roof guard frame & cab front work floodlights.
	guardY := roofY + roofH*0.75
	barR := pillar * 0.24
	b.track.AddBox(mexcV(cx, roofY+roofH*0.15, cz+cl*0.50), mexcV(cw*0.86, roofH*0.65, cl*0.05), tr)
	for _, sx := range []float64{-1, 1} {
		// Cab-front emissive work floodlights.
		b.light.AddBox(mexcV(cx+sx*cw*0.32, roofY+roofH*0.15, cz+cl*0.535), mexcV(cw*0.16, roofH*0.52, cl*0.03), tr)
		// Roof guard side rails.
		b.steel.AddCylinder(
			mexcV(cx+sx*cw*0.44, guardY, cz-cl*0.40),
			mexcV(cx+sx*cw*0.44, guardY, cz+cl*0.40),
			barR, barR, 6, true, tr,
		)
	}

	// Demolition cab reinforced front steel debris-guard grille.
	if isDemo {
		grilleZ := cz + cl*0.52
		for i := 0; i < 5; i++ {
			t := float64(i) / 4.0
			gy := winBot + upperH*(0.10+0.80*t)
			gz := grilleZ - cl*0.06*t
			b.steel.AddCylinder(
				mexcV(cx-cw*0.46, gy, gz),
				mexcV(cx+cw*0.46, gy, gz),
				barR*1.15, barR*1.15, 6, true, tr,
			)
		}
		for _, sx := range []float64{-1, 0, 1} {
			b.steel.AddCylinder(
				mexcV(cx+sx*cw*0.42, winBot, grilleZ),
				mexcV(cx+sx*cw*0.42, winTop, grilleZ-cl*0.06),
				barR*1.25, barR*1.25, 6, true, tr,
			)
		}
	}

	// Rotating amber roof safety beacon.
	beaconBaseY := roofY + roofH*0.5
	beaconR := cw * 0.085
	beaconH := ch * 0.12
	b.track.AddCylinder(
		mexcV(cx-cw*0.26, beaconBaseY, cz-cl*0.24),
		mexcV(cx-cw*0.26, beaconBaseY+beaconH*0.32, cz-cl*0.24),
		beaconR*1.15, beaconR*1.05, max(8, segs/2), true, tr,
	)
	b.light.AddCylinder(
		mexcV(cx-cw*0.26, beaconBaseY+beaconH*0.30, cz-cl*0.24),
		mexcV(cx-cw*0.26, beaconBaseY+beaconH, cz-cl*0.24),
		beaconR, beaconR*0.86, max(8, segs/2), true, tr,
	)
}

func mexcBuildOpenROPSCab(b *mexcBuffers, cx, floorY, cz, cw, ch, cl float64, segs int, tr mexcTransform) {
	postR := math.Min(cw, cl) * 0.042
	roofH := ch * 0.075
	roofY := floorY + ch - roofH*0.5

	// Operator seat & backrest.
	seatH := ch * 0.24
	b.track.AddBox(mexcV(cx, floorY+seatH*0.5, cz-cl*0.14), mexcV(cw*0.56, seatH, cl*0.38), tr)
	b.track.AddBox(mexcV(cx, floorY+seatH+ch*0.18, cz-cl*0.28), mexcV(cw*0.52, ch*0.34, cl*0.12), tr)

	// Twin joystick consoles & front steering/control console with gauge glass.
	for _, sx := range []float64{-1, 1} {
		b.track.AddBox(mexcV(cx+sx*cw*0.34, floorY+seatH*1.05, cz+cl*0.02), mexcV(cw*0.14, seatH*0.65, cl*0.24), tr)
		b.steel.AddCylinder(
			mexcV(cx+sx*cw*0.34, floorY+seatH*1.35, cz+cl*0.04),
			mexcV(cx+sx*cw*0.34, floorY+seatH*1.75, cz+cl*0.08),
			postR*0.45, postR*0.65, 6, true, tr,
		)
	}
	b.track.AddBox(mexcV(cx, floorY+ch*0.24, cz+cl*0.36), mexcV(cw*0.56, ch*0.36, cl*0.18), tr)
	// Instrument gauge cluster glass.
	b.glass.AddBox(mexcV(cx, floorY+ch*0.42, cz+cl*0.34), mexcV(cw*0.36, ch*0.05, cl*0.12), tr)

	// 4-post ROPS roll cage bars.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(cw*0.48)
			pz := cz + sz*(cl*0.46)
			b.track.AddCylinder(mexcV(px, floorY, pz), mexcV(px, roofY, pz), postR, postR, 8, true, tr)
		}
	}
	// Canopy roof.
	b.paint.AddBox(mexcV(cx, roofY, cz), mexcV(cw*1.08, roofH, cl*1.04), tr)

	// Front canopy work light & roof amber beacon.
	b.light.AddBox(mexcV(cx, roofY, cz+cl*0.53), mexcV(cw*0.28, roofH*0.65, cl*0.04), tr)
	beaconR := cw * 0.095
	beaconH := ch * 0.11
	b.track.AddCylinder(
		mexcV(cx, roofY+roofH*0.5, cz-cl*0.24),
		mexcV(cx, roofY+roofH*0.5+beaconH*0.30, cz-cl*0.24),
		beaconR*1.1, beaconR, max(8, segs/2), true, tr,
	)
	b.light.AddCylinder(
		mexcV(cx, roofY+roofH*0.5+beaconH*0.28, cz-cl*0.24),
		mexcV(cx, roofY+roofH*0.5+beaconH, cz-cl*0.24),
		beaconR, beaconR*0.85, max(8, segs/2), true, tr,
	)
}

// ---------------------------------------------------------------------------
// Articulated boom, stick, hydraulic cylinders, hoses & bucket / breaker
// ---------------------------------------------------------------------------

func mexcBuildArmAndAttachment(b *mexcBuffers, cfg mexcConfig, rng *mexcRNG, deckY float64, foot mexcVec3, tr mexcTransform) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	isMini := cfg.preset == "mini"
	isMining := cfg.preset == "mining"
	isDemo := cfg.preset == "demolition"

	// Boom and stick lengths proportional to vehicle scale & preset.
	boomLowerLen := L * 0.56
	boomUpperLen := L * 0.48
	stickLen := L * 0.56
	boomW := W * 0.13
	boomH := H * 0.14
	if isMini {
		boomLowerLen = L * 0.52
		boomUpperLen = L * 0.44
		stickLen = L * 0.50
		boomW = W * 0.12
		boomH = H * 0.10
	} else if isMining {
		boomLowerLen = L * 0.62
		boomUpperLen = L * 0.54
		stickLen = L * 0.56
		boomW = W * 0.16
		boomH = H * 0.17
	} else if isDemo {
		// High-reach demolition boom is notably longer and sleeker.
		boomLowerLen = L * 0.78
		boomUpperLen = L * 0.72
		stickLen = L * 0.70
		boomW = W * 0.12
		boomH = H * 0.13
	}

	// Articulation angles in radians (in the Y-Z plane, +Z forward, +Y up).
	boomRad := cfg.boomAngle * math.Pi / 180.0
	doglegDrop := 26.0 * math.Pi / 180.0
	if isDemo {
		doglegDrop = 16.0 * math.Pi / 180.0
	}
	upperBoomRad := boomRad - doglegDrop
	stickWorldRad := upperBoomRad + cfg.stickAngle*math.Pi/180.0
	bucketWorldRad := stickWorldRad + cfg.bucketAngle*math.Pi/180.0

	// Key kinematic joint positions in upper-house local space.
	boomDir1 := mexcV(0, math.Sin(boomRad), math.Cos(boomRad))
	boomKnee := mexcAdd(foot, mexcScale(boomDir1, boomLowerLen))

	boomDir2 := mexcV(0, math.Sin(upperBoomRad), math.Cos(upperBoomRad))
	boomTip := mexcAdd(boomKnee, mexcScale(boomDir2, boomUpperLen))

	stickDir := mexcV(0, math.Sin(stickWorldRad), math.Cos(stickWorldRad))
	stickTip := mexcAdd(boomTip, mexcScale(stickDir, stickLen))

	// Lower & upper boom box-beam segments.
	b.paint.AddTaperedBox(foot, boomKnee, boomW, boomH*0.92, boomW*1.08, boomH*1.12, tr)
	b.paint.AddTaperedBox(boomKnee, boomTip, boomW*1.04, boomH*1.06, boomW*0.76, boomH*0.66, tr)

	// Boom knee gusset reinforcement & pivot boss.
	b.paint.AddBox(boomKnee, mexcV(boomW*1.12, boomH*1.14, boomH*0.95), tr)
	// Boom work floodlight mounted on left side of lower boom.
	boomMid := mexcAdd(foot, mexcScale(boomDir1, boomLowerLen*0.55))
	b.track.AddBox(mexcAdd(boomMid, mexcV(-boomW*0.64, boomH*0.18, 0)), mexcV(boomW*0.20, boomH*0.26, boomH*0.26), tr)
	b.light.AddBox(mexcAdd(boomMid, mexcV(-boomW*0.64, boomH*0.18, boomH*0.15)), mexcV(boomW*0.16, boomH*0.20, boomH*0.06), tr)

	// Boom lift hydraulic cylinder(s) connecting upper house front to boom knee.
	cylR := boomW * 0.24
	if isMini {
		pA := mexcV(foot.x, deckY+boomH*0.72, foot.z+L*0.06)
		pB := mexcAdd(boomKnee, mexcV(0, -boomH*0.56, 0))
		mexcAddHydraulicCylinder(b.paint, b.steel, pA, pB, cylR*1.05, max(8, segs/2), tr)
	} else {
		cylSpread := boomW * 0.78
		for _, side := range []float64{-1, 1} {
			pA := mexcV(foot.x+side*cylSpread, deckY+boomH*0.76, foot.z+L*0.05)
			pB := mexcAdd(boomKnee, mexcV(side*cylSpread, -boomH*0.36, -boomH*0.15))
			mexcAddHydraulicCylinder(b.paint, b.steel, pA, pB, cylR, max(8, segs/2), tr)
		}
	}

	// Stick (dipper arm) with heel extension for stick cylinder clevis.
	stickHeel := mexcAdd(boomTip, mexcScale(stickDir, -stickLen*0.20))
	stickW := boomW * 0.72
	stickH := boomH * 0.70
	b.paint.AddTaperedBox(stickHeel, boomTip, stickW*0.90, stickH*0.92, stickW*1.02, stickH*1.04, tr)
	b.paint.AddTaperedBox(boomTip, stickTip, stickW*0.98, stickH*0.96, stickW*0.68, stickH*0.56, tr)

	// Steel boom-to-stick pivot pin.
	b.steel.AddCylinder(
		mexcAdd(boomTip, mexcV(-boomW*0.64, 0, 0)),
		mexcAdd(boomTip, mexcV(boomW*0.64, 0, 0)),
		boomW*0.18, boomW*0.18, max(8, segs/2), true, tr,
	)

	// Stick hydraulic cylinder mounted on top of boom, driving stick heel.
	boomNormal1 := mexcV(0, math.Cos(boomRad), -math.Sin(boomRad))
	stickCylBase := mexcAdd(boomKnee, mexcScale(boomNormal1, boomH*0.68))
	mexcAddHydraulicCylinder(b.paint, b.steel, stickCylBase, stickHeel, cylR*0.92, max(8, segs/2), tr)

	// Bucket / breaker curl hydraulic cylinder along top/front of stick.
	stickNormal := mexcV(0, math.Cos(stickWorldRad), -math.Sin(stickWorldRad))
	bktCylBase := mexcAdd(boomTip, mexcAdd(mexcScale(stickDir, stickLen*0.06), mexcScale(stickNormal, stickH*0.68)))
	bktLinkJoint := mexcAdd(stickTip, mexcAdd(mexcScale(stickDir, -stickLen*0.16), mexcScale(stickNormal, stickH*0.58)))
	mexcAddHydraulicCylinder(b.paint, b.steel, bktCylBase, bktLinkJoint, cylR*0.78, max(8, segs/2), tr)

	// 4-bar linkage struts from stick to H-link to attachment ear.
	linkAnchor := mexcAdd(stickTip, mexcScale(stickDir, -stickLen*0.18))
	b.track.AddTaperedBox(linkAnchor, bktLinkJoint, stickW*0.74, stickH*0.24, stickW*0.74, stickH*0.24, tr)

	// Steel attachment pivot pin at stick tip.
	b.steel.AddCylinder(
		mexcAdd(stickTip, mexcV(-stickW*0.82, 0, 0)),
		mexcAdd(stickTip, mexcV(stickW*0.82, 0, 0)),
		stickW*0.18, stickW*0.18, max(8, segs/2), true, tr,
	)

	// Curved dark hydraulic hoses along boom and across boom-to-stick joint.
	hoseR := math.Max(0.012, boomW*0.055)
	hoseSag := rng.RangeF(0.10, 0.16) * boomH
	for _, side := range []float64{-1, 1} {
		h0 := mexcAdd(foot, mexcV(side*boomW*0.42, boomH*0.45, 0))
		h1 := mexcAdd(boomKnee, mexcV(side*boomW*0.44, boomH*0.52, 0))
		h2 := mexcAdd(boomTip, mexcV(side*stickW*0.44, stickH*0.52, 0))
		mexcAddHose(b.track, h0, h1, -hoseSag*0.5, hoseR, 6, tr)
		mexcAddHose(b.track, h1, h2, hoseSag, hoseR, 6, tr)
	}

	// End attachment: hydraulic breaker for demolition, toothed digging bucket for all others.
	if isDemo {
		mexcBuildHydraulicBreaker(b, cfg, stickTip, bucketWorldRad, bktLinkJoint, segs, tr)
	} else {
		mexcBuildDiggingBucket(b, cfg, stickTip, bucketWorldRad, bktLinkJoint, tr)
	}
}

func mexcBuildDiggingBucket(b *mexcBuffers, cfg mexcConfig, pivot mexcVec3, worldRad float64, linkJoint mexcVec3, tr mexcTransform) {
	W := cfg.width
	L := cfg.length
	isMini := cfg.preset == "mini"
	isMining := cfg.preset == "mining"

	bktW := W * 0.42
	bktRadius := L * 0.135
	teethCount := 5
	if isMini {
		bktW = W * 0.36
		bktRadius = L * 0.125
		teethCount = 4
	} else if isMining {
		bktW = W * 0.56
		bktRadius = L * 0.175
		teethCount = 6
	}
	wallT := bktRadius * 0.12

	// Local bucket basis in Y-Z plane: fwd along bucketWorldRad, up perpendicular.
	fwd := mexcV(0, math.Sin(worldRad), math.Cos(worldRad))
	up := mexcV(0, math.Cos(worldRad), -math.Sin(worldRad))
	right := mexcV(1, 0, 0)

	// Bucket mounting ear bracket & H-link connection to curl cylinder.
	earPos := mexcAdd(pivot, mexcAdd(mexcScale(fwd, bktRadius*0.30), mexcScale(up, bktRadius*0.42)))
	b.track.AddTaperedBox(linkJoint, earPos, bktW*0.28, wallT*1.6, bktW*0.28, wallT*1.6, tr)
	for _, side := range []float64{-1, 1} {
		b.track.AddOrientedBox(
			mexcAdd(pivot, mexcAdd(mexcScale(right, side*bktW*0.24), mexcScale(fwd, bktRadius*0.18))),
			right, up, fwd,
			wallT*1.1, bktRadius*0.65, bktRadius*0.75, tr,
		)
	}

	// Curved bucket shell composed of 6 faceted arc plates around the scoop cavity.
	center := mexcAdd(pivot, mexcAdd(mexcScale(fwd, bktRadius*0.72), mexcScale(up, -bktRadius*0.48)))
	arcSteps := 6
	angStart := 0.25 * math.Pi // top back
	angEnd := 1.48 * math.Pi   // bottom cutting lip
	var lipPos, lipFwd, lipUp mexcVec3
	for i := 0; i < arcSteps; i++ {
		t0 := float64(i) / float64(arcSteps)
		t1 := float64(i+1) / float64(arcSteps)
		a0 := angStart + (angEnd-angStart)*t0
		a1 := angStart + (angEnd-angStart)*t1
		am := 0.5 * (a0 + a1)
		p0 := mexcAdd(center, mexcAdd(mexcScale(fwd, math.Cos(a0)*bktRadius), mexcScale(up, math.Sin(a0)*bktRadius)))
		p1 := mexcAdd(center, mexcAdd(mexcScale(fwd, math.Cos(a1)*bktRadius), mexcScale(up, math.Sin(a1)*bktRadius)))
		mid := mexcScale(mexcAdd(p0, p1), 0.5)
		segLen := mexcLen(mexcSub(p1, p0)) * 1.06
		nOut := mexcAdd(mexcScale(fwd, math.Cos(am)), mexcScale(up, math.Sin(am)))
		tang := mexcNorm(mexcSub(p1, p0))
		b.track.AddOrientedBox(mid, right, nOut, tang, bktW, wallT, segLen, tr)
		if i == arcSteps-1 {
			lipPos = p1
			lipFwd = tang
			lipUp = nOut
		}
	}

	// Left & right bucket side cheek plates.
	for _, side := range []float64{-1, 1} {
		cheekCenter := mexcAdd(center, mexcAdd(mexcScale(right, side*(bktW*0.5-wallT*0.4)), mexcScale(fwd, -bktRadius*0.18)))
		b.track.AddOrientedBox(cheekCenter, right, up, fwd, wallT*1.05, bktRadius*1.55, bktRadius*1.45, tr)
	}

	// Hardened steel cutting lip & forged digging teeth.
	b.steel.AddOrientedBox(
		mexcAdd(lipPos, mexcScale(lipFwd, wallT*0.9)),
		right, lipUp, lipFwd,
		bktW*1.03, wallT*1.15, wallT*2.2, tr,
	)
	toothLen := bktRadius * 0.42
	if isMining {
		toothLen = bktRadius * 0.52
	}
	toothW := bktW / float64(teethCount) * 0.42
	for i := 0; i < teethCount; i++ {
		tx := -bktW*0.42 + bktW*0.84*float64(i)/float64(teethCount-1)
		tBase := mexcAdd(lipPos, mexcAdd(mexcScale(right, tx), mexcScale(lipFwd, wallT*1.6)))
		tTip := mexcAdd(tBase, mexcScale(lipFwd, toothLen))
		b.steel.AddTaperedBox(tBase, tTip, toothW, wallT*1.1, toothW*0.32, wallT*0.28, tr)
	}
}

func mexcBuildHydraulicBreaker(b *mexcBuffers, cfg mexcConfig, pivot mexcVec3, worldRad float64, linkJoint mexcVec3, segs int, tr mexcTransform) {
	W := cfg.width
	L := cfg.length

	// Breaker points roughly downward/forward along worldRad.
	axis := mexcNorm(mexcV(0, math.Sin(worldRad), math.Cos(worldRad)))
	up := mexcV(0, math.Cos(worldRad), -math.Sin(worldRad))
	right := mexcV(1, 0, 0)

	bodyW := W * 0.16
	bodyD := W * 0.19
	bodyLen := L * 0.34
	chiselLen := L * 0.22

	// Mounting bracket head & link connection.
	earPos := mexcAdd(pivot, mexcScale(up, bodyD*0.55))
	b.track.AddTaperedBox(linkJoint, earPos, bodyW*0.75, bodyD*0.26, bodyW*0.75, bodyD*0.26, tr)
	b.track.AddOrientedBox(mexcAdd(pivot, mexcScale(axis, bodyLen*0.08)), right, up, axis, bodyW*1.08, bodyD*1.05, bodyLen*0.22, tr)

	// Main armored painted breaker housing.
	p0 := mexcAdd(pivot, mexcScale(axis, bodyLen*0.18))
	p1 := mexcAdd(pivot, mexcScale(axis, bodyLen*0.95))
	b.paint.AddTaperedBox(p0, p1, bodyW, bodyD, bodyW*0.88, bodyD*0.88, tr)

	// Top nitrogen accumulator dome & lower dust-seal collar.
	accBase := mexcAdd(pivot, mexcScale(axis, bodyLen*0.20))
	accTop := mexcAdd(accBase, mexcScale(up, bodyD*0.72))
	b.track.AddCylinder(accBase, accTop, bodyW*0.28, bodyW*0.22, max(8, segs/2), true, tr)

	collarEnd := mexcAdd(pivot, mexcScale(axis, bodyLen*1.08))
	b.track.AddCylinder(p1, collarEnd, bodyW*0.42, bodyW*0.36, max(8, segs/2), true, tr)

	// External steel tie-rods along the sides of the breaker housing.
	for _, side := range []float64{-1, 1} {
		r0 := mexcAdd(p0, mexcScale(right, side*bodyW*0.54))
		r1 := mexcAdd(p1, mexcScale(right, side*bodyW*0.48))
		b.steel.AddCylinder(r0, r1, bodyW*0.07, bodyW*0.07, 6, true, tr)
	}

	// Heavy tapered forged-steel chisel / moil point.
	chiselMid := mexcAdd(collarEnd, mexcScale(axis, chiselLen*0.65))
	chiselTip := mexcAdd(collarEnd, mexcScale(axis, chiselLen))
	b.steel.AddCylinder(collarEnd, chiselMid, bodyW*0.20, bodyW*0.18, max(8, segs/2), true, tr)
	b.steel.AddCylinder(chiselMid, chiselTip, bodyW*0.18, bodyW*0.03, max(8, segs/2), true, tr)

	// Dual hydraulic hoses feeding the breaker.
	hoseR := math.Max(0.014, bodyW*0.065)
	for _, side := range []float64{-1, 1} {
		h0 := mexcAdd(linkJoint, mexcScale(right, side*bodyW*0.42))
		h1 := mexcAdd(p0, mexcAdd(mexcScale(right, side*bodyW*0.48), mexcScale(axis, bodyLen*0.15)))
		mexcAddHose(b.track, h0, h1, bodyD*0.22, hoseR, 6, tr)
	}
}

// ---------------------------------------------------------------------------
// Kinematic helpers & geometry primitives
// ---------------------------------------------------------------------------

func mexcAddHydraulicCylinder(paint, steel *mexcSubmesh, pA, pB mexcVec3, rBarrel float64, segs int, tr mexcTransform) {
	d := mexcSub(pB, pA)
	dist := mexcLen(d)
	if dist < 1e-4 {
		return
	}
	dir := mexcScale(d, 1.0/dist)
	barrelLen := dist * 0.56
	barrelEnd := mexcAdd(pA, mexcScale(dir, barrelLen))
	collarStart := mexcAdd(pA, mexcScale(dir, barrelLen*0.88))

	// Painted hydraulic barrel + gland collar.
	paint.AddCylinder(pA, barrelEnd, rBarrel, rBarrel, segs, true, tr)
	paint.AddCylinder(collarStart, barrelEnd, rBarrel*1.18, rBarrel*1.18, segs, true, tr)

	// Polished chrome piston rod extending to pB.
	rodStart := mexcAdd(pA, mexcScale(dir, barrelLen*0.84))
	steel.AddCylinder(rodStart, pB, rBarrel*0.52, rBarrel*0.52, segs, true, tr)

	// Transverse clevis pins at both ends.
	pinHalf := rBarrel * 1.35
	pinR := rBarrel * 0.48
	steel.AddCylinder(mexcAdd(pA, mexcV(-pinHalf, 0, 0)), mexcAdd(pA, mexcV(pinHalf, 0, 0)), pinR, pinR, 6, true, tr)
	steel.AddCylinder(mexcAdd(pB, mexcV(-pinHalf, 0, 0)), mexcAdd(pB, mexcV(pinHalf, 0, 0)), pinR, pinR, 6, true, tr)
}

func mexcAddHose(track *mexcSubmesh, p0, p1 mexcVec3, sag, radius float64, segs int, tr mexcTransform) {
	mid := mexcScale(mexcAdd(p0, p1), 0.5)
	mid.y += sag
	const steps = 6
	prev := p0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1 - t
		cur := mexcV(
			mt*mt*p0.x+2*mt*t*mid.x+t*t*p1.x,
			mt*mt*p0.y+2*mt*t*mid.y+t*t*p1.y,
			mt*mt*p0.z+2*mt*t*mid.z+t*t*p1.z,
		)
		track.AddCylinder(prev, cur, radius, radius, segs, i == 1 || i == steps, tr)
		prev = cur
	}
}

type mexcVec3 struct {
	x, y, z float64
}

func mexcV(x, y, z float64) mexcVec3 { return mexcVec3{x: x, y: y, z: z} }

func mexcAdd(a, b mexcVec3) mexcVec3 { return mexcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mexcSub(a, b mexcVec3) mexcVec3 { return mexcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mexcScale(a mexcVec3, s float64) mexcVec3 { return mexcVec3{a.x * s, a.y * s, a.z * s} }

func mexcDot(a, b mexcVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mexcCross(a, b mexcVec3) mexcVec3 {
	return mexcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mexcLen(a mexcVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mexcNorm(a mexcVec3) mexcVec3 {
	l := mexcLen(a)
	if l < 1e-12 {
		return mexcVec3{0, 1, 0}
	}
	return mexcVec3{a.x / l, a.y / l, a.z / l}
}

type mexcTransform struct {
	yaw float64
}

func (t mexcTransform) Point(p mexcVec3) mexcVec3 {
	if t.yaw == 0 {
		return p
	}
	c, s := math.Cos(t.yaw), math.Sin(t.yaw)
	return mexcVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

func (t mexcTransform) Normal(n mexcVec3) mexcVec3 {
	return mexcNorm(t.Point(n))
}

type mexcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mexcSubmesh) AddVertex(p, n mexcVec3, u, v float64) uint32 {
	n = mexcNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mexcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad emits a flat-shaded quad with verified outward CCW winding matching expectedNormal.
func (m *mexcSubmesh) AddQuad(p0, p1, p2, p3, expectedNormal mexcVec3, uScale, vScale float64) {
	n := mexcNorm(expectedNormal)
	if mexcDot(mexcCross(mexcSub(p1, p0), mexcSub(p2, p0)), n) < 0 {
		p1, p3 = p3, p1
	}
	i0 := m.AddVertex(p0, n, 0, 0)
	i1 := m.AddVertex(p1, n, uScale, 0)
	i2 := m.AddVertex(p2, n, uScale, vScale)
	i3 := m.AddVertex(p3, n, 0, vScale)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func (m *mexcSubmesh) AddBox(center, size mexcVec3, tr mexcTransform) {
	m.AddOrientedBox(center, mexcV(1, 0, 0), mexcV(0, 1, 0), mexcV(0, 0, 1), size.x, size.y, size.z, tr)
}

func (m *mexcSubmesh) AddOrientedBox(center, axX, axY, axZ mexcVec3, sx, sy, sz float64, tr mexcTransform) {
	ux := mexcNorm(axX)
	uy := mexcNorm(axY)
	uz := mexcNorm(axZ)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	corner := func(dx, dy, dz float64) mexcVec3 {
		p := mexcAdd(center, mexcAdd(mexcScale(ux, dx*hx), mexcAdd(mexcScale(uy, dy*hy), mexcScale(uz, dz*hz))))
		return tr.Point(p)
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	nx := tr.Normal(ux)
	ny := tr.Normal(uy)
	nz := tr.Normal(uz)

	m.AddQuad(c001, c101, c111, c011, nz, sx, sy)
	m.AddQuad(c100, c000, c010, c110, mexcScale(nz, -1), sx, sy)
	m.AddQuad(c101, c100, c110, c111, nx, sz, sy)
	m.AddQuad(c000, c001, c011, c010, mexcScale(nx, -1), sz, sy)
	m.AddQuad(c011, c111, c110, c010, ny, sx, sz)
	m.AddQuad(c000, c100, c101, c001, mexcScale(ny, -1), sx, sz)
}

func (m *mexcSubmesh) AddTaperedBox(p0, p1 mexcVec3, w0, h0, w1, h1 float64, tr mexcTransform) {
	d := mexcSub(p1, p0)
	length := mexcLen(d)
	if length < 1e-6 {
		return
	}
	fwd := mexcScale(d, 1.0/length)
	// Build stable orthonormal basis around fwd.
	ref := mexcV(1, 0, 0)
	if math.Abs(mexcDot(fwd, ref)) > 0.92 {
		ref = mexcV(0, 1, 0)
	}
	up := mexcNorm(mexcCross(fwd, ref))
	right := mexcNorm(mexcCross(up, fwd))

	ring := func(c mexcVec3, w, h float64) [4]mexcVec3 {
		hw, hh := w*0.5, h*0.5
		return [4]mexcVec3{
			tr.Point(mexcAdd(c, mexcAdd(mexcScale(right, -hw), mexcScale(up, -hh)))),
			tr.Point(mexcAdd(c, mexcAdd(mexcScale(right, hw), mexcScale(up, -hh)))),
			tr.Point(mexcAdd(c, mexcAdd(mexcScale(right, hw), mexcScale(up, hh)))),
			tr.Point(mexcAdd(c, mexcAdd(mexcScale(right, -hw), mexcScale(up, hh)))),
		}
	}

	r0 := ring(p0, w0, h0)
	r1 := ring(p1, w1, h1)
	tRight := tr.Normal(right)
	tUp := tr.Normal(up)
	tFwd := tr.Normal(fwd)

	// 4 side faces.
	m.AddQuad(r0[0], r0[1], r1[1], r1[0], mexcScale(tUp, -1), w0, length)
	m.AddQuad(r0[1], r0[2], r1[2], r1[1], tRight, h0, length)
	m.AddQuad(r0[2], r0[3], r1[3], r1[2], tUp, w0, length)
	m.AddQuad(r0[3], r0[0], r1[0], r1[3], mexcScale(tRight, -1), h0, length)
	// End caps.
	m.AddQuad(r0[3], r0[2], r0[1], r0[0], mexcScale(tFwd, -1), w0, h0)
	m.AddQuad(r1[0], r1[1], r1[2], r1[3], tFwd, w1, h1)
}

func (m *mexcSubmesh) AddCylinder(p0, p1 mexcVec3, r0, r1 float64, segs int, caps bool, tr mexcTransform) {
	d := mexcSub(p1, p0)
	length := mexcLen(d)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := mexcScale(d, 1.0/length)
	ref := mexcV(0, 1, 0)
	if math.Abs(mexcDot(axis, ref)) > 0.92 {
		ref = mexcV(1, 0, 0)
	}
	uAx := mexcNorm(mexcCross(ref, axis))
	vAx := mexcNorm(mexcCross(axis, uAx))

	// Side wall with smooth radial normals (accounting for frustum slope).
	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mexcAdd(mexcScale(uAx, ca), mexcScale(vAx, sa))
		nLoc := mexcNorm(mexcAdd(radDir, mexcScale(axis, slope)))
		w0 := tr.Point(mexcAdd(p0, mexcScale(radDir, r0)))
		w1 := tr.Point(mexcAdd(p1, mexcScale(radDir, r1)))
		wn := tr.Normal(nLoc)
		ring0[i] = m.AddVertex(w0, wn, u, 0)
		ring1[i] = m.AddVertex(w1, wn, u, length)
	}
	for i := 0; i < segs; i++ {
		// Verify outward winding for first triangle and emit consistent quads.
		a, b, c, dIdx := ring0[i], ring0[i+1], ring1[i+1], ring1[i]
		m.AddTri(a, b, c)
		m.AddTri(a, c, dIdx)
	}

	if caps {
		// Bottom cap at p0 (normal -axis).
		if r0 > 1e-6 {
			nBot := tr.Normal(mexcScale(axis, -1))
			cIdx := m.AddVertex(tr.Point(p0), nBot, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mexcAdd(mexcScale(uAx, ca), mexcScale(vAx, sa))
				capRing[i] = m.AddVertex(tr.Point(mexcAdd(p0, mexcScale(radDir, r0))), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.AddTri(cIdx, capRing[i+1], capRing[i])
			}
		}
		// Top cap at p1 (normal +axis).
		if r1 > 1e-6 {
			nTop := tr.Normal(axis)
			cIdx := m.AddVertex(tr.Point(p1), nTop, 0.5, 0.5)
			capRing := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				ang := 2 * math.Pi * float64(i) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mexcAdd(mexcScale(uAx, ca), mexcScale(vAx, sa))
				capRing[i] = m.AddVertex(tr.Point(mexcAdd(p1, mexcScale(radDir, r1))), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.AddTri(cIdx, capRing[i], capRing[i+1])
			}
		}
	}
}

func (m *mexcSubmesh) TranslateY(dy float64) {
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func mexcCombinedMinY(bufs []*mexcSubmesh) float64 {
	minY := math.Inf(1)
	for _, b := range bufs {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	return minY
}

func mexcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

// mexcRNG is a deterministic splitmix64-based PRNG for subtle hardware detail variation.
type mexcRNG struct {
	state uint64
}

func mexcNewRNG(seed int64) *mexcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mexcRNG{state: s}
}

func (r *mexcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mexcRNG) Unit() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

func (r *mexcRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func mexcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshexcavator-*.tmp")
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
