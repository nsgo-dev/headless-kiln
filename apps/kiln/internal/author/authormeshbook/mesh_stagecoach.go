package authormeshbook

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
	MeshStagecoachPresetWestern = "western"
	MeshStagecoachPresetRoyal   = "royal"
	MeshStagecoachPresetGothic  = "gothic"
	MeshStagecoachPresetArmored = "armored"
	MeshStagecoachPresetMail    = "mail"

	mstcDefaultPreset   = MeshStagecoachPresetWestern
	mstcDefaultLanterns = true
	mstcDefaultLuggage  = true
	mstcDefaultSegments = 20
	mstcDefaultSeed     = int64(1)

	mstcMinLength   = 2.0
	mstcMaxLength   = 12.0
	mstcMinWidth    = 1.2
	mstcMaxWidth    = 4.5
	mstcMinHeight   = 1.6
	mstcMaxHeight   = 5.0
	mstcMinWheelR   = 0.25
	mstcMaxWheelR   = 1.50
	mstcMinSpokes   = 6
	mstcMaxSpokes   = 24
	mstcMinSegments = 8
	mstcMaxSegments = 48
)

// MeshStagecoachOptions configures BuildStagecoach and WriteStagecoachGLB.
type MeshStagecoachOptions struct {
	Preset           string
	Length           float64
	Width            float64
	Height           float64
	RearWheelRadius  float64
	FrontWheelRadius float64
	Spokes           int
	Lanterns         bool
	Luggage          bool
	Segments         int
	Seed             int64
	BodyColor        string
	TrimColor        string
	WoodColor        string
	IronColor        string
	GlassColor       string
	LightColor       string
}

// DefaultMeshStagecoachOptions returns the default Wild West Concord stagecoach options.
func DefaultMeshStagecoachOptions() MeshStagecoachOptions {
	return MeshStagecoachOptions{
		Preset:           mstcDefaultPreset,
		Length:           0,
		Width:            0,
		Height:           0,
		RearWheelRadius:  0,
		FrontWheelRadius: 0,
		Spokes:           0,
		Lanterns:         mstcDefaultLanterns,
		Luggage:          mstcDefaultLuggage,
		Segments:         mstcDefaultSegments,
		Seed:             mstcDefaultSeed,
	}
}

// MeshStagecoachReport summarizes a BuildStagecoach or WriteStagecoachGLB run.
type MeshStagecoachReport struct {
	Output           string     `json:"output,omitempty"`
	Preset           string     `json:"preset"`
	Length           float64    `json:"length"`
	Width            float64    `json:"width"`
	Height           float64    `json:"height"`
	RearWheelRadius  float64    `json:"rearWheelRadius"`
	FrontWheelRadius float64    `json:"frontWheelRadius"`
	Spokes           int        `json:"spokes"`
	Lanterns         bool       `json:"lanterns"`
	Luggage          bool       `json:"luggage"`
	Segments         int        `json:"segments"`
	Seed             int64      `json:"seed"`
	Vertices         int        `json:"vertices"`
	Triangles        int        `json:"triangles"`
	Submeshes        int        `json:"submeshes"`
	Materials        []string   `json:"materials"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

type mstcPresetSpec struct {
	length       float64
	width        float64
	height       float64
	rearWheelR   float64
	frontWheelR  float64
	spokes       int
	bodyColor    string
	trimColor    string
	woodColor    string
	ironColor    string
	leatherColor string
	glassColor   string
	lightColor   string
	bodyRough    float32
	bodyMetal    float32
	trimRough    float32
	trimMetal    float32
}

func mstcPresetDefaults(preset string) mstcPresetSpec {
	switch preset {
	case MeshStagecoachPresetRoyal:
		return mstcPresetSpec{
			length:       4.80,
			width:        2.20,
			height:       2.95,
			rearWheelR:   0.80,
			frontWheelR:  0.58,
			spokes:       16,
			bodyColor:    "#ece3cf",
			trimColor:    "#e2b642",
			woodColor:    "#7a532e",
			ironColor:    "#383430",
			leatherColor: "#7d1624",
			glassColor:   "#263a4a",
			lightColor:   "#ffe088",
			bodyRough:    0.26,
			bodyMetal:    0.10,
			trimRough:    0.22,
			trimMetal:    0.92,
		}
	case MeshStagecoachPresetGothic:
		return mstcPresetSpec{
			length:       4.50,
			width:        2.00,
			height:       2.85,
			rearWheelR:   0.76,
			frontWheelR:  0.56,
			spokes:       12,
			bodyColor:    "#17181c",
			trimColor:    "#9a8b6c",
			woodColor:    "#2b201c",
			ironColor:    "#1e2024",
			leatherColor: "#6e1018",
			glassColor:   "#1c1218",
			lightColor:   "#78e8b4",
			bodyRough:    0.20,
			bodyMetal:    0.14,
			trimRough:    0.34,
			trimMetal:    0.82,
		}
	case MeshStagecoachPresetArmored:
		return mstcPresetSpec{
			length:       4.10,
			width:        2.15,
			height:       2.45,
			rearWheelR:   0.68,
			frontWheelR:  0.58,
			spokes:       10,
			bodyColor:    "#543c2a",
			trimColor:    "#8c7648",
			woodColor:    "#453020",
			ironColor:    "#2e3238",
			leatherColor: "#3a2618",
			glassColor:   "#1c2226",
			lightColor:   "#ff9c3a",
			bodyRough:    0.72,
			bodyMetal:    0.06,
			trimRough:    0.42,
			trimMetal:    0.76,
		}
	case MeshStagecoachPresetMail:
		return mstcPresetSpec{
			length:       3.80,
			width:        1.92,
			height:       2.40,
			rearWheelR:   0.68,
			frontWheelR:  0.52,
			spokes:       12,
			bodyColor:    "#a81d22",
			trimColor:    "#d8ac3c",
			woodColor:    "#262220",
			ironColor:    "#24272b",
			leatherColor: "#382317",
			glassColor:   "#24323e",
			lightColor:   "#ffc966",
			bodyRough:    0.34,
			bodyMetal:    0.08,
			trimRough:    0.26,
			trimMetal:    0.88,
		}
	default: // western
		return mstcPresetSpec{
			length:       4.20,
			width:        2.05,
			height:       2.55,
			rearWheelR:   0.72,
			frontWheelR:  0.56,
			spokes:       14,
			bodyColor:    "#9e1f1b",
			trimColor:    "#d4a238",
			woodColor:    "#6e4427",
			ironColor:    "#282a2e",
			leatherColor: "#4a2d1b",
			glassColor:   "#22303c",
			lightColor:   "#ffbe55",
			bodyRough:    0.42,
			bodyMetal:    0.08,
			trimRough:    0.28,
			trimMetal:    0.86,
		}
	}
}

type mstcNormalizedOpts struct {
	preset       string
	spec         mstcPresetSpec
	length       float64
	width        float64
	height       float64
	rearWheelR   float64
	frontWheelR  float64
	spokes       int
	lanterns     bool
	luggage      bool
	segments     int
	seed         int64
	bodyColor    [3]float64
	trimColor    [3]float64
	woodColor    [3]float64
	ironColor    [3]float64
	leatherColor [3]float64
	glassColor   [3]float64
	lightColor   [3]float64
}

func mstcNormalizeOptions(opts MeshStagecoachOptions) (mstcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mstcDefaultPreset
	}
	switch preset {
	case MeshStagecoachPresetWestern,
		MeshStagecoachPresetRoyal,
		MeshStagecoachPresetGothic,
		MeshStagecoachPresetArmored,
		MeshStagecoachPresetMail:
	default:
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: unsupported preset %q (want western, royal, gothic, armored, or mail)", opts.Preset)
	}

	spec := mstcPresetDefaults(preset)

	length := opts.Length
	if length == 0 {
		length = spec.length
	}
	if !mstcIsFinite(length) || length < mstcMinLength || length > mstcMaxLength {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: length must be 0 or finite in [%.1f, %.1f], got %v", mstcMinLength, mstcMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = spec.width
	}
	if !mstcIsFinite(width) || width < mstcMinWidth || width > mstcMaxWidth {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: width must be 0 or finite in [%.1f, %.1f], got %v", mstcMinWidth, mstcMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = spec.height
	}
	if !mstcIsFinite(height) || height < mstcMinHeight || height > mstcMaxHeight {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: height must be 0 or finite in [%.1f, %.1f], got %v", mstcMinHeight, mstcMaxHeight, opts.Height)
	}

	rearR := opts.RearWheelRadius
	if rearR == 0 {
		rearR = spec.rearWheelR
	}
	if !mstcIsFinite(rearR) || rearR < mstcMinWheelR || rearR > mstcMaxWheelR {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: rear-wheel-radius must be 0 or finite in [%.2f, %.2f], got %v", mstcMinWheelR, mstcMaxWheelR, opts.RearWheelRadius)
	}

	frontR := opts.FrontWheelRadius
	if frontR == 0 {
		frontR = spec.frontWheelR
	}
	if !mstcIsFinite(frontR) || frontR < mstcMinWheelR || frontR > mstcMaxWheelR {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: front-wheel-radius must be 0 or finite in [%.2f, %.2f], got %v", mstcMinWheelR, mstcMaxWheelR, opts.FrontWheelRadius)
	}

	spokes := opts.Spokes
	if spokes == 0 {
		spokes = spec.spokes
	}
	if spokes < mstcMinSpokes || spokes > mstcMaxSpokes {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: spokes must be 0 or in [%d, %d], got %d", mstcMinSpokes, mstcMaxSpokes, opts.Spokes)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mstcDefaultSegments
	}
	if segments < mstcMinSegments || segments > mstcMaxSegments {
		return mstcNormalizedOpts{}, fmt.Errorf("gen mesh stagecoach: segments must be in [%d, %d], got %d", mstcMinSegments, mstcMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mstcParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	bodyColor, err := parseColor(opts.BodyColor, spec.bodyColor, "body-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	trimColor, err := parseColor(opts.TrimColor, spec.trimColor, "trim-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	woodColor, err := parseColor(opts.WoodColor, spec.woodColor, "wood-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	ironColor, err := parseColor(opts.IronColor, spec.ironColor, "iron-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	leatherColor, err := parseColor("", spec.leatherColor, "leather-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, spec.glassColor, "glass-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, spec.lightColor, "light-color")
	if err != nil {
		return mstcNormalizedOpts{}, err
	}

	return mstcNormalizedOpts{
		preset:       preset,
		spec:         spec,
		length:       length,
		width:        width,
		height:       height,
		rearWheelR:   rearR,
		frontWheelR:  frontR,
		spokes:       spokes,
		lanterns:     opts.Lanterns,
		luggage:      opts.Luggage,
		segments:     segments,
		seed:         opts.Seed,
		bodyColor:    bodyColor,
		trimColor:    trimColor,
		woodColor:    woodColor,
		ironColor:    ironColor,
		leatherColor: leatherColor,
		glassColor:   glassColor,
		lightColor:   lightColor,
	}, nil
}

type mstcSlot int

const (
	mstcSlotBody mstcSlot = iota
	mstcSlotTrim
	mstcSlotWood
	mstcSlotIron
	mstcSlotLeather
	mstcSlotGlass
	mstcSlotLight
	mstcSlotCount
)

type mstcBuilder struct {
	slots [mstcSlotCount]mstcSubmesh
}

func (b *mstcBuilder) Mesh(slot mstcSlot) *mstcSubmesh {
	return &b.slots[slot]
}

// BuildStagecoach constructs a deterministic procedural historical/RPG stagecoach or carriage model.
func BuildStagecoach(opts MeshStagecoachOptions) (*scenemodel.Built, MeshStagecoachReport, error) {
	cfg, err := mstcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshStagecoachReport{}, err
	}

	b := &mstcBuilder{}
	rng := mstcNewRNG(cfg.seed)

	mstcBuildCoach(b, cfg, rng)

	matSpecs := [mstcSlotCount]scenemodel.Material{
		mstcSlotBody: {
			Name: "stagecoach_body",
			BaseColor: math3d.Vec4{
				X: float32(cfg.bodyColor[0]),
				Y: float32(cfg.bodyColor[1]),
				Z: float32(cfg.bodyColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.bodyRough,
			Metallic:  cfg.spec.bodyMetal,
		},
		mstcSlotTrim: {
			Name: "stagecoach_trim",
			BaseColor: math3d.Vec4{
				X: float32(cfg.trimColor[0]),
				Y: float32(cfg.trimColor[1]),
				Z: float32(cfg.trimColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.trimRough,
			Metallic:  cfg.spec.trimMetal,
		},
		mstcSlotWood: {
			Name: "stagecoach_wood",
			BaseColor: math3d.Vec4{
				X: float32(cfg.woodColor[0]),
				Y: float32(cfg.woodColor[1]),
				Z: float32(cfg.woodColor[2]),
				W: 1.0,
			},
			Roughness: 0.64,
			Metallic:  0.04,
		},
		mstcSlotIron: {
			Name: "stagecoach_iron",
			BaseColor: math3d.Vec4{
				X: float32(cfg.ironColor[0]),
				Y: float32(cfg.ironColor[1]),
				Z: float32(cfg.ironColor[2]),
				W: 1.0,
			},
			Roughness: 0.44,
			Metallic:  0.84,
		},
		mstcSlotLeather: {
			Name: "stagecoach_leather",
			BaseColor: math3d.Vec4{
				X: float32(cfg.leatherColor[0]),
				Y: float32(cfg.leatherColor[1]),
				Z: float32(cfg.leatherColor[2]),
				W: 1.0,
			},
			Roughness: 0.58,
			Metallic:  0.04,
		},
		mstcSlotGlass: {
			Name: "stagecoach_glass",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glassColor[0]),
				Y: float32(cfg.glassColor[1]),
				Z: float32(cfg.glassColor[2]),
				W: 1.0,
			},
			Roughness: 0.10,
			Metallic:  0.18,
		},
		mstcSlotLight: {
			Name: "stagecoach_light",
			BaseColor: math3d.Vec4{
				X: float32(cfg.lightColor[0]),
				Y: float32(cfg.lightColor[1]),
				Z: float32(cfg.lightColor[2]),
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0] * 2.2),
				Y: float32(cfg.lightColor[1] * 2.2),
				Z: float32(cfg.lightColor[2] * 2.2),
			},
			Roughness: 0.18,
			Metallic:  0.0,
		},
	}

	parts := make([]scenemodel.Part, 0, int(mstcSlotCount))
	matNames := make([]string, 0, int(mstcSlotCount))
	for s := mstcSlot(0); s < mstcSlotCount; s++ {
		sub := &b.slots[s]
		if len(sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   matSpecs[s],
		})
		matNames = append(matNames, matSpecs[s].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stagecoach")
	if err := root.AddChild(node); err != nil {
		return nil, MeshStagecoachReport{}, fmt.Errorf("gen mesh stagecoach: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stagecoach": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stagecoach",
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

	rep := MeshStagecoachReport{
		Preset:           cfg.preset,
		Length:           cfg.length,
		Width:            cfg.width,
		Height:           cfg.height,
		RearWheelRadius:  cfg.rearWheelR,
		FrontWheelRadius: cfg.frontWheelR,
		Spokes:           cfg.spokes,
		Lanterns:         cfg.lanterns,
		Luggage:          cfg.luggage,
		Segments:         cfg.segments,
		Seed:             cfg.seed,
		Vertices:         totalVerts,
		Triangles:        totalTris,
		Submeshes:        len(parts),
		Materials:        matNames,
		BoundsMin:        mstcCleanVec3(bMin),
		BoundsMax:        mstcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteStagecoachGLB generates a procedural stagecoach GLB and writes it atomically to outPath.
func WriteStagecoachGLB(outPath string, opts MeshStagecoachOptions) (MeshStagecoachReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshStagecoachReport{}, errors.New("gen mesh stagecoach: output path is required")
	}

	built, rep, err := BuildStagecoach(opts)
	if err != nil {
		return MeshStagecoachReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStagecoachReport{}, fmt.Errorf("gen mesh stagecoach: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStagecoachReport{}, fmt.Errorf("gen mesh stagecoach: mkdir: %w", err)
	}
	if err := mstcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshStagecoachReport{}, fmt.Errorf("gen mesh stagecoach: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mstcLayout holds derived coach dimensions so every assembly shares exact mounting points.
type mstcLayout struct {
	L, W, H    float64
	trackHalfX float64
	cabinHalfX float64
	zRearAxle  float64
	zFrontAxle float64
	yRearAxle  float64
	yFrontAxle float64
	yFloor     float64
	yBelt      float64
	yRoofBase  float64
	yRoofTop   float64
	zCabinBack float64
	zCabinFore float64
}

func mstcComputeLayout(cfg mstcNormalizedOpts) mstcLayout {
	L := cfg.length
	W := cfg.width
	H := cfg.height

	trackHalfX := W * 0.44
	cabinHalfX := W * 0.34
	if cfg.preset == MeshStagecoachPresetArmored {
		cabinHalfX = W * 0.36
	}

	zRearAxle := -L * 0.30
	zFrontAxle := L * 0.31
	yRearAxle := cfg.rearWheelR
	yFrontAxle := cfg.frontWheelR

	baseClearance := math.Max(yRearAxle, yFrontAxle) * 0.92
	yFloor := math.Max(baseClearance, H*0.27)
	if cfg.preset == MeshStagecoachPresetRoyal {
		yFloor = math.Max(baseClearance*1.04, H*0.30)
	}
	if yFloor > H*0.42 {
		yFloor = H * 0.42
	}

	yRoofTop := H * 0.88
	switch cfg.preset {
	case MeshStagecoachPresetRoyal:
		yRoofTop = H * 0.84
	case MeshStagecoachPresetGothic:
		yRoofTop = H * 0.87
	case MeshStagecoachPresetArmored:
		yRoofTop = H * 0.90
	case MeshStagecoachPresetMail:
		yRoofTop = H * 0.86
	}
	yRoofBase := yFloor + (yRoofTop-yFloor)*0.84
	yBelt := yFloor + (yRoofBase-yFloor)*0.48

	zCabinBack := -L * 0.25
	zCabinFore := L * 0.24
	if cfg.preset == MeshStagecoachPresetMail {
		zCabinBack = -L * 0.23
		zCabinFore = L * 0.20
	} else if cfg.preset == MeshStagecoachPresetArmored {
		zCabinBack = -L * 0.29
		zCabinFore = L * 0.25
	}

	return mstcLayout{
		L:          L,
		W:          W,
		H:          H,
		trackHalfX: trackHalfX,
		cabinHalfX: cabinHalfX,
		zRearAxle:  zRearAxle,
		zFrontAxle: zFrontAxle,
		yRearAxle:  yRearAxle,
		yFrontAxle: yFrontAxle,
		yFloor:     yFloor,
		yBelt:      yBelt,
		yRoofBase:  yRoofBase,
		yRoofTop:   yRoofTop,
		zCabinBack: zCabinBack,
		zCabinFore: zCabinFore,
	}
}

func mstcBuildCoach(b *mstcBuilder, cfg mstcNormalizedOpts, rng *mstcRNG) {
	lay := mstcComputeLayout(cfg)

	// 1. Undercarriage: axles, reach poles, fifth-wheel bolster, drawbar tongue, and 4 spoked wheels.
	mstcBuildUndercarriage(b, cfg, lay, rng)

	// 2. Suspension system (thoroughbraces, scrolled C-springs, or elliptic leaf springs).
	mstcBuildSuspension(b, cfg, lay)

	// 3. Preset-specific passenger cabin, windows, doors, roof, driver box, and rear boot/guard seat.
	switch cfg.preset {
	case MeshStagecoachPresetRoyal:
		mstcBuildRoyalCabin(b, cfg, lay, rng)
	case MeshStagecoachPresetGothic:
		mstcBuildGothicCabin(b, cfg, lay, rng)
	case MeshStagecoachPresetArmored:
		mstcBuildArmoredCabin(b, cfg, lay, rng)
	case MeshStagecoachPresetMail:
		mstcBuildMailCabin(b, cfg, lay, rng)
	default:
		mstcBuildWesternCabin(b, cfg, lay, rng)
	}

	// 4. Rooftop luggage rack & cargo trunks.
	mstcBuildRoofRackAndLuggage(b, cfg, lay, rng)

	// 5. Carriage lanterns with warm or eerie emissive glow.
	if cfg.lanterns {
		mstcBuildLanterns(b, cfg, lay)
	}
}

func mstcBuildUndercarriage(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout, rng *mstcRNG) {
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	trim := b.Mesh(mstcSlotTrim)

	axleThick := 0.085
	if cfg.preset == MeshStagecoachPresetArmored {
		axleThick = 0.125
	}

	// Rear and front axle beams spanning between wheel hubs.
	hubSpan := lay.trackHalfX * 2.04
	mstcAddBox(wood, 0, lay.yRearAxle, lay.zRearAxle, hubSpan, axleThick, axleThick)
	mstcAddBox(wood, 0, lay.yFrontAxle, lay.zFrontAxle, hubSpan, axleThick*0.92, axleThick*0.92)

	// Iron axle straps and end spindles.
	for _, zAx := range []struct {
		z, y float64
	}{
		{lay.zRearAxle, lay.yRearAxle},
		{lay.zFrontAxle, lay.yFrontAxle},
	} {
		mstcAddBox(iron, 0, zAx.y-axleThick*0.48, zAx.z, hubSpan*0.92, axleThick*0.24, axleThick*0.75)
		for _, sx := range []float64{-1, 1} {
			mstcAddBox(iron, sx*lay.trackHalfX*0.72, zAx.y, zAx.z, 0.05, axleThick*1.16, axleThick*1.16)
			if cfg.preset == MeshStagecoachPresetArmored {
				// Extra reinforcement collar on armored axles.
				mstcAddBox(iron, sx*lay.trackHalfX*0.45, zAx.y, zAx.z, 0.07, axleThick*1.28, axleThick*1.28)
			}
		}
	}

	// Fifth-wheel turning ring and kingpin bolster above front axle.
	bolsterY := lay.yFrontAxle + axleThick*0.85
	mstcAddBox(wood, 0, bolsterY, lay.zFrontAxle, lay.cabinHalfX*1.65, axleThick*0.8, axleThick*1.1)
	fifthR := math.Min(lay.cabinHalfX*0.58, lay.L*0.09)
	mstcAddTorusY(iron, 0, bolsterY+axleThick*0.45, lay.zFrontAxle, fifthR, 0.022, cfg.segments, 6)
	mstcAddCylinderOriented(iron,
		mstcVec3{0, lay.yFrontAxle, lay.zFrontAxle},
		mstcVec3{0, bolsterY + axleThick*0.9, lay.zFrontAxle},
		0.028, 0.028, 8, 0, false, true, true)

	// Twin longitudinal reach poles (perch beams) connecting front and rear axles.
	reachX := lay.cabinHalfX * 0.56
	for _, sx := range []float64{-1, 1} {
		pRear := mstcVec3{sx * reachX, lay.yRearAxle + axleThick*0.55, lay.zRearAxle}
		pFront := mstcVec3{sx * reachX, bolsterY + axleThick*0.35, lay.zFrontAxle}
		mstcAddCylinderOriented(wood, pRear, pFront, 0.042, 0.040, 8, 0, true, true, true)
		// Diagonal hound braces to front bolster.
		pMid := mstcLerp(pRear, pFront, 0.68)
		pBrace := mstcVec3{sx * lay.cabinHalfX * 0.85, bolsterY, lay.zFrontAxle}
		mstcAddCylinderOriented(iron, pMid, pBrace, 0.018, 0.018, 6, 0, false, true, true)
	}
	// Cross transom beams between reach poles.
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		yT := lay.yRearAxle + (bolsterY-lay.yRearAxle)*frac + axleThick*0.5
		zT := lay.zRearAxle + (lay.zFrontAxle-lay.zRearAxle)*frac
		mstcAddBox(wood, 0, yT, zT, reachX*2.15, 0.06, 0.07)
	}

	// Front drawbar tongue + singletree evener bar + iron trace rings.
	tongueLen := lay.L * 0.42
	pTongue0 := mstcVec3{0, lay.yFrontAxle + axleThick*0.15, lay.zFrontAxle + axleThick*0.4}
	pTongue1 := mstcVec3{0, lay.yFrontAxle + axleThick*0.42, lay.zFrontAxle + tongueLen}
	mstcAddCylinderOriented(wood, pTongue0, pTongue1, 0.042, 0.026, 8, 0, false, true, true)
	// Brass/iron tip cap on drawbar tongue.
	mstcAddCylinderOriented(trim,
		mstcLerp(pTongue0, pTongue1, 0.92),
		mstcAdd(pTongue1, mstcVec3{0, 0, 0.04}),
		0.030, 0.024, 8, 0, false, true, true)
	// Evener / whippletree crossbar and diagonal futchels.
	evenerZ := lay.zFrontAxle + tongueLen*0.24
	evenerY := lay.yFrontAxle + axleThick*0.24
	evenerHalfW := lay.trackHalfX * 0.68
	mstcAddBox(wood, 0, evenerY, evenerZ, evenerHalfW*2.0, 0.045, 0.065)
	for _, sx := range []float64{-1, 1} {
		mstcAddCylinderOriented(wood,
			mstcVec3{sx * lay.cabinHalfX * 0.42, lay.yFrontAxle + axleThick*0.2, lay.zFrontAxle},
			mstcVec3{sx * evenerHalfW * 0.55, evenerY, evenerZ},
			0.026, 0.022, 6, 0, false, true, true)
		mstcAddTorusY(iron, sx*evenerHalfW*0.95, evenerY, evenerZ+0.04, 0.032, 0.008, 10, 5)
	}

	// Four spoked wheels grounded at Y = 0.
	wheelRimW := 0.078
	if cfg.preset == MeshStagecoachPresetArmored {
		wheelRimW = 0.11
	} else if cfg.preset == MeshStagecoachPresetRoyal {
		wheelRimW = 0.085
	}
	for _, side := range []float64{-1, 1} {
		// Rear wheel
		mstcAddSpokedWheel(b, cfg,
			mstcVec3{side * lay.trackHalfX, lay.yRearAxle, lay.zRearAxle},
			cfg.rearWheelR, wheelRimW, side, rng.Float64()*2.0*math.Pi)
		// Front wheel
		mstcAddSpokedWheel(b, cfg,
			mstcVec3{side * lay.trackHalfX, lay.yFrontAxle, lay.zFrontAxle},
			cfg.frontWheelR, wheelRimW*0.92, side, rng.Float64()*2.0*math.Pi)
	}
}

func mstcAddSpokedWheel(b *mstcBuilder, cfg mstcNormalizedOpts, center mstcVec3, outerR, rimW, sideSign, angleOffset float64) {
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	trim := b.Mesh(mstcSlotTrim)

	tireThick := math.Max(0.016, outerR*0.035)
	if cfg.preset == MeshStagecoachPresetArmored {
		tireThick = math.Max(0.026, outerR*0.052)
	}
	felloeOuterR := outerR - tireThick
	felloeThick := math.Max(0.045, outerR*0.105)
	felloeInnerR := felloeOuterR - felloeThick
	hubR := math.Max(0.075, outerR*0.155)
	hubLen := rimW * 2.35

	// Outer forged-iron tire band (exact outer radius = outerR so bottom touches Y = 0).
	mstcAddWheelRingX(iron, center, felloeOuterR, outerR, rimW*1.04, cfg.segments)

	// Wooden felloe rim.
	mstcAddWheelRingX(wood, center, felloeInnerR, felloeOuterR+0.002, rimW, cfg.segments)

	// Royal/Western decorative gold rim accent band on outside face.
	if cfg.preset == MeshStagecoachPresetRoyal || cfg.preset == MeshStagecoachPresetWestern {
		accentX := center.x + sideSign*(rimW*0.52)
		mstcAddWheelRingX(trim, mstcVec3{accentX, center.y, center.z}, felloeInnerR+felloeThick*0.35, felloeInnerR+felloeThick*0.65, 0.008, cfg.segments)
	}

	// Turned wooden hub along X.
	hubIn := mstcVec3{center.x - sideSign*hubLen*0.42, center.y, center.z}
	hubOut := mstcVec3{center.x + sideSign*hubLen*0.58, center.y, center.z}
	hubMid := mstcVec3{center.x, center.y, center.z}
	mstcAddCylinderOriented(wood, hubIn, hubMid, hubR*0.86, hubR, cfg.segments, 0, false, true, false)
	mstcAddCylinderOriented(wood, hubMid, hubOut, hubR, hubR*0.72, cfg.segments, 0, false, false, true)

	// Iron hub bands & brass outer hub cap.
	mstcAddCylinderOriented(iron,
		mstcLerp(hubIn, hubMid, 0.12),
		mstcLerp(hubIn, hubMid, 0.34),
		hubR*0.95, hubR*0.98, cfg.segments, 0, false, true, true)
	mstcAddCylinderOriented(trim,
		hubOut,
		mstcVec3{center.x + sideSign*(hubLen*0.72), center.y, center.z},
		hubR*0.66, hubR*0.44, cfg.segments, 0, false, false, true)

	// Radial wooden spokes with subtle outward dish.
	spokeR0 := math.Max(0.014, outerR*0.032)
	spokeR1 := spokeR0 * 0.78
	if cfg.preset == MeshStagecoachPresetArmored {
		spokeR0 *= 1.35
		spokeR1 *= 1.30
	}
	dishX := sideSign * rimW * 0.16
	for i := 0; i < cfg.spokes; i++ {
		ang := angleOffset + 2.0*math.Pi*float64(i)/float64(cfg.spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mstcVec3{
			center.x + dishX,
			center.y + (hubR*0.78)*ca,
			center.z + (hubR*0.78)*sa,
		}
		p1 := mstcVec3{
			center.x,
			center.y + (felloeInnerR+0.015)*ca,
			center.z + (felloeInnerR+0.015)*sa,
		}
		mstcAddCylinderOriented(wood, p0, p1, spokeR0, spokeR1, 8, 0, false, false, false)
	}
}

func mstcBuildSuspension(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout) {
	iron := b.Mesh(mstcSlotIron)
	leather := b.Mesh(mstcSlotLeather)
	trim := b.Mesh(mstcSlotTrim)

	suspX := lay.cabinHalfX * 0.92
	switch cfg.preset {
	case MeshStagecoachPresetWestern:
		// Iconic Concord leather thoroughbraces slung longitudinally between front & rear C-jacks.
		for _, sx := range []float64{-1, 1} {
			x := sx * suspX
			// Rear C-jack bracket.
			rearJack := []mstcVec3{
				{x, lay.yRearAxle + 0.06, lay.zRearAxle},
				{x, lay.yRearAxle + 0.24, lay.zRearAxle - 0.12},
				{x, lay.yFloor + 0.14, lay.zRearAxle - 0.18},
				{x, lay.yFloor + 0.22, lay.zRearAxle - 0.04},
			}
			mstcAddTubePath(iron, rearJack, 0.028, 8)
			// Front C-jack bracket.
			frontJack := []mstcVec3{
				{x, lay.yFrontAxle + 0.14, lay.zFrontAxle},
				{x, lay.yFrontAxle + 0.30, lay.zFrontAxle + 0.12},
				{x, lay.yFloor + 0.14, lay.zFrontAxle + 0.16},
				{x, lay.yFloor + 0.22, lay.zFrontAxle + 0.03},
			}
			mstcAddTubePath(iron, frontJack, 0.028, 8)

			// Thick leather thoroughbrace strap sagging under the cabin belly.
			const steps = 10
			strap := make([]mstcVec3, steps+1)
			z0 := lay.zRearAxle - 0.04
			z1 := lay.zFrontAxle + 0.03
			for i := 0; i <= steps; i++ {
				t := float64(i) / float64(steps)
				z := z0 + (z1-z0)*t
				sag := 4.0 * t * (1.0 - t)
				y := lay.yFloor + 0.20 - sag*0.30
				strap[i] = mstcVec3{x, y, z}
			}
			mstcAddTubePath(leather, strap, 0.034, 8)
		}

	case MeshStagecoachPresetRoyal, MeshStagecoachPresetGothic:
		// Sweeping scrolled C-springs at all 4 corners with suspension straps.
		springMat := iron
		if cfg.preset == MeshStagecoachPresetRoyal {
			springMat = trim
		}
		for _, sx := range []float64{-1, 1} {
			x := sx * suspX
			// Rear C-spring.
			rearC := []mstcVec3{
				{x, lay.yRearAxle + 0.06, lay.zRearAxle},
				{x, lay.yRearAxle + 0.28, lay.zRearAxle - 0.16},
				{x, lay.yFloor + 0.28, lay.zRearAxle - 0.28},
				{x, lay.yFloor + 0.50, lay.zRearAxle - 0.16},
				{x, lay.yFloor + 0.44, lay.zRearAxle + 0.02},
			}
			mstcAddTubePath(springMat, rearC, 0.030, 8)
			mstcAddCylinderOriented(leather,
				mstcVec3{x, lay.yFloor + 0.42, lay.zRearAxle + 0.02},
				mstcVec3{x, lay.yFloor + 0.06, lay.zCabinBack + 0.08},
				0.022, 0.022, 6, 0, false, true, true)

			// Front C-spring.
			frontC := []mstcVec3{
				{x, lay.yFrontAxle + 0.14, lay.zFrontAxle},
				{x, lay.yFrontAxle + 0.34, lay.zFrontAxle + 0.15},
				{x, lay.yFloor + 0.26, lay.zFrontAxle + 0.25},
				{x, lay.yFloor + 0.48, lay.zFrontAxle + 0.14},
				{x, lay.yFloor + 0.42, lay.zFrontAxle - 0.02},
			}
			mstcAddTubePath(springMat, frontC, 0.030, 8)
			mstcAddCylinderOriented(leather,
				mstcVec3{x, lay.yFloor + 0.40, lay.zFrontAxle - 0.02},
				mstcVec3{x, lay.yFloor + 0.06, lay.zCabinFore - 0.08},
				0.022, 0.022, 6, 0, false, true, true)
		}

	default:
		// Heavy elliptic leaf springs (armored & mail).
		leafR := 0.024
		if cfg.preset == MeshStagecoachPresetArmored {
			leafR = 0.034
		}
		for _, sx := range []float64{-1, 1} {
			x := sx * suspX * 0.92
			for _, ax := range []struct {
				z, y float64
			}{
				{lay.zRearAxle, lay.yRearAxle + 0.06},
				{lay.zFrontAxle, lay.yFrontAxle + 0.14},
			} {
				span := lay.L * 0.13
				yMid := 0.5 * (ax.y + lay.yFloor)
				upper := []mstcVec3{
					{x, yMid, ax.z - span},
					{x, lay.yFloor + 0.02, ax.z},
					{x, yMid, ax.z + span},
				}
				lower := []mstcVec3{
					{x, yMid, ax.z - span},
					{x, ax.y, ax.z},
					{x, yMid, ax.z + span},
				}
				mstcAddTubePath(iron, upper, leafR, 6)
				mstcAddTubePath(iron, lower, leafR, 6)
			}
		}
	}
}

// mstcBuildWesternCabin builds the iconic Concord Wells-Fargo stagecoach cabin:
// curved oval-bottomed wooden passenger cabin, gold pinstripe moldings, side doors & windows,
// elevated front driver's box seat with footrest, and rear triangular leather luggage boot.
func mstcBuildWesternCabin(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout, _ *mstcRNG) {
	body := b.Mesh(mstcSlotBody)
	trim := b.Mesh(mstcSlotTrim)
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	leather := b.Mesh(mstcSlotLeather)
	glass := b.Mesh(mstcSlotGlass)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)

	// Curved oval-bottomed (boat-shaped) Concord cabin hull.
	// Side profile in (z, y) with tumblehome half-width per station.
	mstcAddConcordHull(body, lay, 0.22, 0.14)

	// Gently crowned wooden roof cap over cabin.
	mstcAddCrownedRoof(body, trim, cabMidZ, lay.yRoofBase, lay.yRoofTop, lay.cabinHalfX*1.06, cabLen*1.05, 8)

	// Gold trim beltline & cornice bands around the cabin.
	mstcAddBox(trim, 0, lay.yBelt, cabMidZ, lay.cabinHalfX*2.04, 0.045, cabLen*0.98)
	mstcAddBox(trim, 0, lay.yRoofBase-0.02, cabMidZ, lay.cabinHalfX*2.06, 0.04, cabLen*1.02)

	// Side doors, brass handles, recessed windows, and hanging iron stirrup steps.
	doorW := cabLen * 0.36
	winH := (lay.yRoofBase - lay.yBelt) * 0.68
	winY := lay.yBelt + (lay.yRoofBase-lay.yBelt)*0.52
	for _, sx := range []float64{-1, 1} {
		wallX := sx * (lay.cabinHalfX + 0.01)
		// Door frame molding.
		mstcAddBox(trim, wallX, lay.yFloor+(lay.yRoofBase-lay.yFloor)*0.45, cabMidZ, 0.025, (lay.yRoofBase-lay.yFloor)*0.78, doorW)
		mstcAddBox(body, wallX-sx*0.004, lay.yFloor+(lay.yBelt-lay.yFloor)*0.52, cabMidZ, 0.028, (lay.yBelt-lay.yFloor)*0.76, doorW*0.86)
		// Brass door handle.
		mstcAddBox(trim, wallX+sx*0.025, lay.yBelt-0.04, cabMidZ+doorW*0.32, 0.04, 0.025, 0.08)

		// Three windows per side (center door window + front/rear quarter windows).
		for _, wz := range []float64{cabMidZ - cabLen*0.31, cabMidZ, cabMidZ + cabLen*0.31} {
			ww := cabLen * 0.22
			if wz == cabMidZ {
				ww = doorW * 0.72
			}
			mstcAddBox(wood, wallX, winY, wz, 0.036, winH+0.05, ww+0.05)
			mstcAddBox(glass, wallX+sx*0.008, winY, wz, 0.022, winH, ww)
		}

		// Hanging forged-iron entry stirrup step below each door.
		stepY := lay.yFloor - 0.24
		if stepY < 0.20 {
			stepY = 0.20
		}
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.95), stepY, cabMidZ, 0.22, 0.025, 0.28)
		for _, dz := range []float64{-0.11, 0.11} {
			mstcAddCylinderOriented(iron,
				mstcVec3{sx * lay.cabinHalfX * 0.88, lay.yFloor + 0.04, cabMidZ + dz},
				mstcVec3{sx * lay.cabinHalfX * 0.96, stepY, cabMidZ + dz},
				0.014, 0.014, 6, 0, false, true, true)
		}
	}

	// Elevated front driver's box seat with leather cushion, armrests, dashboard, and iron footrest.
	boxZ := lay.zCabinFore + lay.L*0.09
	boxW := lay.cabinHalfX * 1.62
	boxSeatY := lay.yBelt + (lay.yRoofBase-lay.yBelt)*0.22
	// Front boot box under driver's seat.
	mstcAddBox(leather, 0, lay.yFloor+(boxSeatY-lay.yFloor)*0.5, boxZ, boxW*0.94, boxSeatY-lay.yFloor, lay.L*0.18)
	// Driver's wooden seat deck + tufted leather cushion + backrest.
	mstcAddBox(wood, 0, boxSeatY, boxZ-0.02, boxW, 0.06, lay.L*0.15)
	mstcAddBox(leather, 0, boxSeatY+0.065, boxZ-0.02, boxW*0.92, 0.08, lay.L*0.13)
	mstcAddBox(wood, 0, boxSeatY+0.20, lay.zCabinFore+0.03, boxW*0.96, 0.28, 0.05)
	for _, sx := range []float64{-1, 1} {
		mstcAddBox(iron, sx*(boxW*0.48), boxSeatY+0.16, boxZ-0.02, 0.035, 0.20, lay.L*0.13)
	}
	// Slanted wooden footboard & iron footrest rail.
	footZ := boxZ + lay.L*0.13
	footY := boxSeatY - 0.16
	mstcAddBox(wood, 0, footY, footZ, boxW*0.88, 0.04, 0.26)
	mstcAddBox(iron, 0, footY+0.12, footZ+0.12, boxW*0.90, 0.22, 0.035)

	// Rear triangular leather luggage boot strapped to back of cabin.
	bootZ := lay.zCabinBack - lay.L*0.095
	bootH := (lay.yBelt - lay.yFloor) * 1.15
	bootY := lay.yFloor + bootH*0.52
	mstcAddBox(leather, 0, bootY, bootZ, lay.cabinHalfX*1.64, bootH, lay.L*0.19)
	// Leather straps & brass buckles across rear boot.
	for _, sx := range []float64{-0.45, 0.45} {
		mstcAddBox(iron, sx*lay.cabinHalfX, bootY, bootZ-lay.L*0.098, 0.05, bootH*0.92, 0.025)
		mstcAddBox(trim, sx*lay.cabinHalfX, bootY-bootH*0.18, bootZ-lay.L*0.105, 0.07, 0.06, 0.025)
	}
}

// mstcBuildRoyalCabin builds an ornate gilded European royal state coronation carriage
// with arched crown-topped roof, plush velvet interior benches, and gilded pilasters.
func mstcBuildRoyalCabin(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout, _ *mstcRNG) {
	body := b.Mesh(mstcSlotBody)
	trim := b.Mesh(mstcSlotTrim)
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	velvet := b.Mesh(mstcSlotLeather)
	glass := b.Mesh(mstcSlotGlass)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)

	// Curved gilded royal body hull.
	mstcAddConcordHull(body, lay, 0.18, 0.12)

	// Grand arched coronation roof with gilded molding cornice.
	mstcAddCrownedRoof(body, trim, cabMidZ, lay.yRoofBase, lay.yRoofTop, lay.cabinHalfX*1.08, cabLen*1.06, 12)

	// Ornate gilded royal crown finial mounted at the peak of the arched roof.
	crownH := math.Max(0.24, lay.H-lay.yRoofTop)
	mstcAddRoyalCrown(trim, velvet, mstcVec3{0, lay.yRoofTop - 0.02, cabMidZ}, crownH, lay.cabinHalfX*0.32, cfg.segments)

	// Corner gilded pilaster columns & ornate lower scrollwork rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (lay.cabinHalfX * 1.02)
			pz := cabMidZ + sz*(cabLen*0.47)
			mstcAddCylinderOriented(trim,
				mstcVec3{px, lay.yFloor + 0.08, pz},
				mstcVec3{px, lay.yRoofBase + 0.02, pz},
				0.042, 0.036, 8, 0, false, true, true)
			// Roof corner finial orb.
			mstcAddCylinderOriented(trim,
				mstcVec3{px, lay.yRoofBase + 0.02, pz},
				mstcVec3{px, lay.yRoofBase + 0.16, pz},
				0.045, 0.012, 8, 0, false, true, true)
		}
	}

	// Plush crimson velvet interior bench seats visible through the large royal windows.
	mstcAddBox(velvet, 0, lay.yFloor+0.26, cabMidZ-cabLen*0.26, lay.cabinHalfX*1.65, 0.14, cabLen*0.28)
	mstcAddBox(velvet, 0, lay.yFloor+0.26, cabMidZ+cabLen*0.26, lay.cabinHalfX*1.65, 0.14, cabLen*0.28)
	mstcAddBox(velvet, 0, lay.yFloor+0.48, cabMidZ-cabLen*0.40, lay.cabinHalfX*1.60, 0.36, 0.08)
	mstcAddBox(velvet, 0, lay.yFloor+0.48, cabMidZ+cabLen*0.40, lay.cabinHalfX*1.60, 0.36, 0.08)

	// Large gilded-frame royal windows, sculpted door crest, and folding gilded steps.
	winH := (lay.yRoofBase - lay.yBelt) * 0.78
	winY := lay.yBelt + (lay.yRoofBase-lay.yBelt)*0.50
	for _, sx := range []float64{-1, 1} {
		wx := sx * (lay.cabinHalfX + 0.015)
		// Gilded beltline and coat-of-arms medallion on door center.
		mstcAddBox(trim, wx, lay.yBelt, cabMidZ, 0.04, 0.075, cabLen*0.98)
		mstcAddCylinderOriented(trim,
			mstcVec3{wx, lay.yFloor + (lay.yBelt-lay.yFloor)*0.55, cabMidZ},
			mstcVec3{wx + sx*0.035, lay.yFloor + (lay.yBelt-lay.yFloor)*0.55, cabMidZ},
			0.14, 0.11, 12, 0, false, true, true)
		// Panoramic glazed windows with gilded mullions.
		for _, wz := range []float64{cabMidZ - cabLen*0.30, cabMidZ, cabMidZ + cabLen*0.30} {
			ww := cabLen * 0.24
			mstcAddBox(trim, wx, winY, wz, 0.045, winH+0.07, ww+0.07)
			mstcAddBox(glass, wx+sx*0.01, winY, wz, 0.022, winH, ww)
		}
		// Double-tier royal entry step.
		stepY := math.Max(0.22, lay.yFloor-0.26)
		mstcAddBox(trim, sx*(lay.cabinHalfX*0.96), stepY, cabMidZ, 0.24, 0.03, 0.34)
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.92), stepY+0.12, cabMidZ, 0.16, 0.20, 0.03)
	}

	// Draped velvet coachman's hammercloth box seat in front.
	boxZ := lay.zCabinFore + lay.L*0.12
	boxW := lay.cabinHalfX * 1.48
	boxY := lay.yBelt + 0.10
	mstcAddBox(velvet, 0, boxY-0.14, boxZ, boxW, 0.36, lay.L*0.16)
	mstcAddBox(trim, 0, boxY-0.30, boxZ, boxW*1.04, 0.06, lay.L*0.17)
	mstcAddBox(wood, 0, boxY-0.28, boxZ+lay.L*0.12, boxW*0.86, 0.045, 0.22)
	// Rear footmen's standing platform with gilded grab rail.
	footZ := lay.zCabinBack - lay.L*0.11
	mstcAddBox(wood, 0, lay.yFloor+0.04, footZ, lay.cabinHalfX*1.52, 0.06, lay.L*0.14)
	mstcAddBox(trim, 0, lay.yFloor+0.55, lay.zCabinBack-0.03, lay.cabinHalfX*1.35, 0.035, 0.035)
}

// mstcBuildGothicCabin builds a tall black-lacquered Victorian Gothic hearse/vampire coach
// with pointed arched windows, crimson curtains, and wrought-iron roof cresting.
func mstcBuildGothicCabin(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout, _ *mstcRNG) {
	body := b.Mesh(mstcSlotBody)
	trim := b.Mesh(mstcSlotTrim)
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	curtain := b.Mesh(mstcSlotLeather)
	glass := b.Mesh(mstcSlotGlass)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)
	cabH := lay.yRoofBase - lay.yFloor

	// Tall black-lacquered gothic coach body with stepped lower skirt.
	mstcAddBox(body, 0, lay.yFloor+cabH*0.5, cabMidZ, lay.cabinHalfX*1.96, cabH, cabLen)
	mstcAddBox(trim, 0, lay.yFloor+0.05, cabMidZ, lay.cabinHalfX*2.04, 0.08, cabLen*1.03)
	mstcAddBox(trim, 0, lay.yBelt, cabMidZ, lay.cabinHalfX*2.04, 0.055, cabLen*1.02)
	mstcAddBox(body, 0, lay.yRoofBase+0.02, cabMidZ, lay.cabinHalfX*2.10, 0.08, cabLen*1.06)

	// High arched gothic roof.
	mstcAddCrownedRoof(body, iron, cabMidZ, lay.yRoofBase+0.04, lay.yRoofTop, lay.cabinHalfX*1.04, cabLen*1.04, 10)

	// Wrought-iron roof cresting & corner gothic spires reaching lay.H.
	spireTop := lay.H
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (lay.cabinHalfX * 1.00)
			pz := cabMidZ + sz*(cabLen*0.48)
			mstcAddCylinderOriented(iron,
				mstcVec3{px, lay.yRoofBase + 0.04, pz},
				mstcVec3{px, spireTop, pz},
				0.042, 0.006, 6, 0, true, true, true)
			mstcAddCylinderOriented(trim,
				mstcVec3{px, lay.yRoofBase + 0.14, pz},
				mstcVec3{px, lay.yRoofBase + 0.22, pz},
				0.055, 0.055, 6, 0, true, true, true)
		}
		// Side wrought-iron roof cresting pickets.
		const pickets = 9
		for i := 0; i < pickets; i++ {
			t := float64(i) / float64(pickets-1)
			pz := lay.zCabinBack + 0.14 + (cabLen-0.28)*t
			px := sx * (lay.cabinHalfX * 0.96)
			mstcAddCylinderOriented(iron,
				mstcVec3{px, lay.yRoofBase + 0.06, pz},
				mstcVec3{px, lay.yRoofTop + 0.14, pz},
				0.012, 0.004, 5, 0, true, true, true)
		}
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.96), lay.yRoofTop+0.06, cabMidZ, 0.022, 0.024, cabLen*0.92)
	}

	// Pointed gothic arched windows with crimson curtains flanking each pane.
	winH := (lay.yRoofBase - lay.yBelt) * 0.78
	winBaseY := lay.yBelt + 0.05
	for _, sx := range []float64{-1, 1} {
		wx := sx * (lay.cabinHalfX + 0.006)
		for _, wz := range []float64{cabMidZ - cabLen*0.30, cabMidZ, cabMidZ + cabLen*0.30} {
			ww := cabLen * 0.22
			// Pointed arch mullion surround.
			mstcAddPointedArchWindow(iron, glass, curtain, wx, winBaseY, wz, ww, winH, sx)
		}
		// Hanging wrought-iron step.
		stepY := math.Max(0.22, lay.yFloor-0.24)
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.95), stepY, cabMidZ, 0.22, 0.025, 0.28)
	}

	// High gothic driver's perch in front with wrought-iron rails.
	boxZ := lay.zCabinFore + lay.L*0.10
	boxW := lay.cabinHalfX * 1.56
	boxY := lay.yBelt + 0.16
	mstcAddBox(body, 0, lay.yFloor+(boxY-lay.yFloor)*0.5, boxZ, boxW*0.90, boxY-lay.yFloor, lay.L*0.16)
	mstcAddBox(curtain, 0, boxY+0.05, boxZ-0.02, boxW*0.86, 0.09, lay.L*0.13)
	mstcAddBox(wood, 0, boxY-0.18, boxZ+lay.L*0.12, boxW*0.84, 0.04, 0.22)
	for _, sx := range []float64{-1, 1} {
		mstcAddCylinderOriented(iron,
			mstcVec3{sx * boxW * 0.46, boxY, boxZ - 0.06},
			mstcVec3{sx * boxW * 0.46, boxY + 0.24, boxZ - 0.06},
			0.016, 0.010, 6, 0, false, true, true)
	}
}

// mstcBuildArmoredCabin builds a heavy medieval iron-banded timber bullion-transport coach
// with barred gun-slit shutters, rivet-studded iron plates, and armored vault door.
func mstcBuildArmoredCabin(b *mstcBuilder, _ mstcNormalizedOpts, lay mstcLayout, _ *mstcRNG) {
	body := b.Mesh(mstcSlotBody)
	trim := b.Mesh(mstcSlotTrim)
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	leather := b.Mesh(mstcSlotLeather)
	glass := b.Mesh(mstcSlotGlass)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)
	cabH := lay.yRoofBase - lay.yFloor

	// Heavy timber vault hull.
	mstcAddBox(body, 0, lay.yFloor+cabH*0.5, cabMidZ, lay.cabinHalfX*1.98, cabH, cabLen)
	// Sloped armored timber roof with iron ridge plate.
	mstcAddCrownedRoof(body, iron, cabMidZ, lay.yRoofBase, lay.yRoofTop, lay.cabinHalfX*1.04, cabLen*1.03, 4)
	mstcAddBox(iron, 0, lay.yRoofTop+0.01, cabMidZ, 0.16, 0.04, cabLen*1.04)

	// Heavy horizontal & vertical forged-iron armor bands with bronze rivets.
	for _, yBand := range []float64{lay.yFloor + 0.08, lay.yBelt, lay.yRoofBase - 0.06} {
		mstcAddBox(iron, 0, yBand, cabMidZ, lay.cabinHalfX*2.06, 0.09, cabLen*1.03)
	}
	for _, zFrac := range []float64{-0.48, -0.18, 0.18, 0.48} {
		zb := cabMidZ + zFrac*cabLen
		mstcAddBox(iron, 0, lay.yFloor+cabH*0.5, zb, lay.cabinHalfX*2.07, cabH*1.02, 0.085)
		// Rivet studs along vertical armor bands.
		for _, sx := range []float64{-1, 1} {
			for r := 0; r < 5; r++ {
				ry := lay.yFloor + cabH*(0.14+0.18*float64(r))
				mstcAddBox(trim, sx*(lay.cabinHalfX*1.045), ry, zb, 0.03, 0.03, 0.03)
			}
		}
	}

	// Barred gun-slit windows with hinged iron shutters on both sides.
	slitY := lay.yBelt + (lay.yRoofBase-lay.yBelt)*0.48
	slitH := (lay.yRoofBase - lay.yBelt) * 0.42
	slitW := cabLen * 0.20
	for _, sx := range []float64{-1, 1} {
		wx := sx * (lay.cabinHalfX + 0.015)
		for _, wz := range []float64{cabMidZ - cabLen*0.32, cabMidZ, cabMidZ + cabLen*0.32} {
			// Iron embrasure frame & dark armored slit glass.
			mstcAddBox(iron, wx, slitY, wz, 0.05, slitH+0.07, slitW+0.07)
			mstcAddBox(glass, wx+sx*0.012, slitY, wz, 0.02, slitH, slitW)
			// Vertical iron prison/gun-slit bars.
			for bi := -1; bi <= 1; bi++ {
				mstcAddCylinderOriented(iron,
					mstcVec3{wx + sx*0.028, slitY - slitH*0.5, wz + float64(bi)*slitW*0.28},
					mstcVec3{wx + sx*0.028, slitY + slitH*0.5, wz + float64(bi)*slitW*0.28},
					0.012, 0.012, 6, 0, false, true, true)
			}
			// Hinged armored shutter above slit.
			mstcAddBox(iron, wx+sx*0.035, slitY+slitH*0.5+0.04, wz, 0.025, 0.06, slitW+0.04)
		}
		// Heavy iron stirrup step.
		stepY := math.Max(0.22, lay.yFloor-0.22)
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.96), stepY, cabMidZ, 0.24, 0.035, 0.30)
	}

	// Rear reinforced bullion vault door with iron cross-straps and brass lock plate.
	rearZ := lay.zCabinBack - 0.02
	mstcAddBox(iron, 0, lay.yFloor+cabH*0.48, rearZ, lay.cabinHalfX*1.25, cabH*0.76, 0.05)
	mstcAddBox(wood, 0, lay.yFloor+cabH*0.48, rearZ-0.015, lay.cabinHalfX*1.08, cabH*0.64, 0.04)
	mstcAddBox(iron, 0, lay.yFloor+cabH*0.48, rearZ-0.03, lay.cabinHalfX*1.16, 0.08, 0.03)
	mstcAddBox(trim, lay.cabinHalfX*0.36, lay.yFloor+cabH*0.48, rearZ-0.045, 0.12, 0.14, 0.04)

	// Armored front driver's seat behind a sloped iron shield bulkhead.
	boxZ := lay.zCabinFore + lay.L*0.09
	boxW := lay.cabinHalfX * 1.68
	boxY := lay.yBelt + 0.06
	mstcAddBox(wood, 0, lay.yFloor+(boxY-lay.yFloor)*0.5, boxZ, boxW*0.92, boxY-lay.yFloor, lay.L*0.16)
	mstcAddBox(leather, 0, boxY+0.05, boxZ-0.02, boxW*0.88, 0.08, lay.L*0.12)
	mstcAddBox(iron, 0, boxY+0.12, boxZ+lay.L*0.085, boxW*0.94, 0.44, 0.045)
}

// mstcBuildMailCabin builds a compact 19th-century British Royal Mail four-in-hand
// scarlet-and-black post coach with rear guard's dickey seat and brass post-horn box.
func mstcBuildMailCabin(b *mstcBuilder, _ mstcNormalizedOpts, lay mstcLayout, _ *mstcRNG) {
	body := b.Mesh(mstcSlotBody)
	trim := b.Mesh(mstcSlotTrim)
	wood := b.Mesh(mstcSlotWood)
	iron := b.Mesh(mstcSlotIron)
	leather := b.Mesh(mstcSlotLeather)
	glass := b.Mesh(mstcSlotGlass)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)
	lowerH := lay.yBelt - lay.yFloor
	upperH := lay.yRoofBase - lay.yBelt

	// Classic two-tone British Royal Mail coach: scarlet lower body + black upper quarters.
	mstcAddBox(body, 0, lay.yFloor+lowerH*0.5, cabMidZ, lay.cabinHalfX*1.94, lowerH, cabLen)
	mstcAddBox(wood, 0, lay.yBelt+upperH*0.5, cabMidZ, lay.cabinHalfX*1.98, upperH, cabLen*1.02)
	mstcAddCrownedRoof(wood, trim, cabMidZ, lay.yRoofBase, lay.yRoofTop, lay.cabinHalfX*1.04, cabLen*1.04, 6)

	// Crisp gold pinstripe beltline and Royal Mail door badge.
	mstcAddBox(trim, 0, lay.yBelt, cabMidZ, lay.cabinHalfX*2.04, 0.05, cabLen*1.03)

	winH := upperH * 0.70
	winY := lay.yBelt + upperH*0.52
	for _, sx := range []float64{-1, 1} {
		wx := sx * (lay.cabinHalfX + 0.01)
		// Brass Royal Mail door insignia plaque.
		mstcAddBox(trim, wx+sx*0.01, lay.yFloor+lowerH*0.55, cabMidZ, 0.025, lowerH*0.32, cabLen*0.24)
		// Twin side windows + central door window.
		for _, wz := range []float64{cabMidZ - cabLen*0.30, cabMidZ, cabMidZ + cabLen*0.30} {
			ww := cabLen * 0.22
			mstcAddBox(trim, wx, winY, wz, 0.035, winH+0.04, ww+0.04)
			mstcAddBox(glass, wx+sx*0.010, winY, wz, 0.020, winH, ww)
		}
		// Side entry step.
		stepY := math.Max(0.20, lay.yFloor-0.22)
		mstcAddBox(iron, sx*(lay.cabinHalfX*0.94), stepY, cabMidZ, 0.20, 0.025, 0.26)
	}

	// Front coachman's box seat.
	fBoxZ := lay.zCabinFore + lay.L*0.10
	fBoxW := lay.cabinHalfX * 1.62
	fBoxY := lay.yBelt + upperH*0.20
	mstcAddBox(body, 0, lay.yFloor+(fBoxY-lay.yFloor)*0.5, fBoxZ, fBoxW*0.92, fBoxY-lay.yFloor, lay.L*0.18)
	mstcAddBox(leather, 0, fBoxY+0.05, fBoxZ-0.02, fBoxW*0.90, 0.08, lay.L*0.13)
	mstcAddBox(wood, 0, fBoxY-0.16, fBoxZ+lay.L*0.12, fBoxW*0.86, 0.04, 0.22)

	// Signature rear mail guard's elevated dickey seat + mail boot + brass post-horn box.
	rBootZ := lay.zCabinBack - lay.L*0.11
	rBootW := lay.cabinHalfX * 1.56
	rBootH := lowerH * 1.05
	mstcAddBox(body, 0, lay.yFloor+rBootH*0.5, rBootZ, rBootW, rBootH, lay.L*0.20)
	// Guard's elevated dickey seat on top of rear mail boot.
	seatY := lay.yFloor + rBootH + 0.04
	mstcAddBox(leather, 0, seatY, rBootZ-0.01, rBootW*0.82, 0.08, lay.L*0.13)
	mstcAddBox(iron, 0, seatY+0.14, rBootZ-lay.L*0.075, rBootW*0.86, 0.22, 0.03)
	// Brass Royal Mail horn box & long coach horn mounted beside guard's seat.
	hornX := rBootW * 0.48
	mstcAddBox(trim, hornX, seatY-0.04, rBootZ, 0.12, 0.26, 0.12)
	mstcAddCylinderOriented(trim,
		mstcVec3{hornX + 0.02, seatY + 0.06, rBootZ},
		mstcVec3{hornX + 0.06, seatY + 0.42, rBootZ - 0.06},
		0.014, 0.048, 10, 0, false, true, true)
}

func mstcBuildRoofRackAndLuggage(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout, rng *mstcRNG) {
	iron := b.Mesh(mstcSlotIron)
	wood := b.Mesh(mstcSlotWood)
	leather := b.Mesh(mstcSlotLeather)
	trim := b.Mesh(mstcSlotTrim)

	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)
	rackY := lay.yRoofTop
	rackHalfX := lay.cabinHalfX * 0.88
	rackHalfZ := cabLen * 0.42

	// Rooftop iron gallery rail for western, armored, and mail coaches.
	if cfg.preset == MeshStagecoachPresetWestern || cfg.preset == MeshStagecoachPresetMail || cfg.preset == MeshStagecoachPresetArmored {
		railH := math.Max(0.14, (lay.H-rackY)*0.58)
		railTopY := rackY + railH
		// Perimeter top rail bars.
		mstcAddBox(iron, 0, railTopY, cabMidZ-rackHalfZ, rackHalfX*2.0, 0.024, 0.024)
		mstcAddBox(iron, 0, railTopY, cabMidZ+rackHalfZ, rackHalfX*2.0, 0.024, 0.024)
		for _, sx := range []float64{-1, 1} {
			mstcAddBox(iron, sx*rackHalfX, railTopY, cabMidZ, 0.024, 0.024, rackHalfZ*2.0)
			// Vertical stanchions.
			for i := 0; i < 4; i++ {
				t := float64(i) / 3.0
				pz := cabMidZ - rackHalfZ + 2.0*rackHalfZ*t
				mstcAddCylinderOriented(iron,
					mstcVec3{sx * rackHalfX, rackY - 0.02, pz},
					mstcVec3{sx * rackHalfX, railTopY, pz},
					0.012, 0.012, 6, 0, false, true, true)
			}
		}
	}

	if !cfg.luggage {
		return
	}

	// Deterministic luggage placement jitter from seed.
	jx := (rng.Float64() - 0.5) * 0.06
	jz := (rng.Float64() - 0.5) * 0.06

	switch cfg.preset {
	case MeshStagecoachPresetRoyal:
		// Ornate gilded royal travel chest strapped to rear luggage rack.
		chestZ := lay.zCabinBack - lay.L*0.11
		chestY := lay.yFloor + 0.24
		cw, ch, cd := lay.cabinHalfX*1.12, 0.34, lay.L*0.13
		mstcAddBox(wood, jx*0.5, chestY, chestZ, cw, ch, cd)
		mstcAddBox(trim, jx*0.5, chestY+ch*0.42, chestZ, cw*1.04, 0.05, cd*1.04)
		for _, sx := range []float64{-0.32, 0.32} {
			mstcAddBox(trim, sx*cw+jx*0.5, chestY, chestZ, 0.04, ch*1.04, cd*1.04)
		}

	case MeshStagecoachPresetGothic:
		// Iron-bound gothic travel coffer on rear rack.
		chestZ := lay.zCabinBack - lay.L*0.10
		chestY := lay.yFloor + 0.26
		cw, ch, cd := lay.cabinHalfX*1.18, 0.36, lay.L*0.15
		mstcAddBox(wood, jx*0.5, chestY, chestZ, cw, ch, cd)
		for _, sx := range []float64{-0.38, 0.0, 0.38} {
			mstcAddBox(iron, sx*cw+jx*0.5, chestY, chestZ, 0.045, ch*1.05, cd*1.05)
		}

	case MeshStagecoachPresetArmored:
		// Heavy iron-bound bullion strongbox + supply crate on roof rack.
		boxH := math.Max(0.24, lay.H-rackY)
		mstcAddBox(wood, -0.18+jx, rackY+boxH*0.48, cabMidZ-0.12+jz, rackHalfX*1.05, boxH*0.92, rackHalfZ*0.88)
		mstcAddBox(iron, -0.18+jx, rackY+boxH*0.48, cabMidZ-0.12+jz, rackHalfX*1.09, 0.05, rackHalfZ*0.92)
		mstcAddBox(trim, -0.18+jx, rackY+boxH*0.50, cabMidZ-0.12+rackHalfZ*0.46+jz, 0.10, 0.12, 0.03)
		// Secondary strapped iron crate.
		mstcAddBox(iron, 0.24-jx*0.5, rackY+boxH*0.36, cabMidZ+0.26-jz, rackHalfX*0.65, boxH*0.70, rackHalfZ*0.55)

	default:
		// Western / Mail: stacked wooden & leather-strapped travel trunks + rolled bedroll on roof.
		trunkH := math.Max(0.24, lay.H-rackY)
		// Main large travel trunk.
		t1W, t1H, t1D := rackHalfX*1.18, trunkH*0.86, rackHalfZ*0.82
		t1X, t1Z := -rackHalfX*0.16+jx, cabMidZ-rackHalfZ*0.24+jz
		mstcAddBox(wood, t1X, rackY+t1H*0.5, t1Z, t1W, t1H, t1D)
		// Leather straps and brass corner clasps.
		for _, sx := range []float64{-0.32, 0.32} {
			mstcAddBox(leather, t1X+sx*t1W, rackY+t1H*0.5, t1Z, 0.045, t1H*1.04, t1D*1.04)
		}
		mstcAddBox(trim, t1X, rackY+t1H*0.52, t1Z+t1D*0.51, 0.09, 0.08, 0.025)

		// Smaller leather valise / mail chest beside it.
		t2W, t2H, t2D := rackHalfX*0.82, trunkH*0.66, rackHalfZ*0.62
		t2X, t2Z := rackHalfX*0.30-jx*0.5, cabMidZ+rackHalfZ*0.32-jz
		mstcAddBox(leather, t2X, rackY+t2H*0.5, t2Z, t2W, t2H, t2D)
		mstcAddBox(trim, t2X, rackY+t2H*0.5, t2Z, 0.04, t2H*1.04, t2D*1.04)

		// Rolled canvas/leather bedroll across the front of the rack.
		mstcAddCylinderOriented(leather,
			mstcVec3{-rackHalfX * 0.72, rackY + 0.09, cabMidZ + rackHalfZ*0.62},
			mstcVec3{rackHalfX * 0.72, rackY + 0.09, cabMidZ + rackHalfZ*0.62},
			0.085, 0.085, 10, 0, false, true, true)
	}
}

func mstcBuildLanterns(b *mstcBuilder, cfg mstcNormalizedOpts, lay mstcLayout) {
	trim := b.Mesh(mstcSlotTrim)
	iron := b.Mesh(mstcSlotIron)
	glass := b.Mesh(mstcSlotGlass)
	light := b.Mesh(mstcSlotLight)

	housingMat := trim
	if cfg.preset == MeshStagecoachPresetGothic || cfg.preset == MeshStagecoachPresetArmored {
		housingMat = iron
	}

	lanternZ := lay.zCabinFore + lay.L*0.04
	lanternY := lay.yBelt + (lay.yRoofBase-lay.yBelt)*0.62
	lanternX := lay.cabinHalfX + 0.16

	addSingleLantern := func(side float64, lz, ly float64) {
		lx := side * lanternX
		mountX := side * lay.cabinHalfX
		// Curved wrought-iron mounting bracket.
		bracket := []mstcVec3{
			{mountX, ly - 0.14, lz - 0.04},
			{mountX + side*0.08, ly - 0.12, lz},
			{lx, ly - 0.08, lz},
		}
		mstcAddTubePath(iron, bracket, 0.012, 6)

		// Lower tapered finial.
		mstcAddCylinderOriented(housingMat,
			mstcVec3{lx, ly - 0.18, lz},
			mstcVec3{lx, ly - 0.07, lz},
			0.008, 0.048, 6, 0, true, true, true)

		// Glazed lantern body + glowing emissive core.
		mstcAddCylinderOriented(glass,
			mstcVec3{lx, ly - 0.07, lz},
			mstcVec3{lx, ly + 0.10, lz},
			0.052, 0.068, 6, 0, true, true, true)
		mstcAddCylinderOriented(light,
			mstcVec3{lx, ly - 0.045, lz},
			mstcVec3{lx, ly + 0.075, lz},
			0.036, 0.044, 8, 0, false, true, true)

		// Corner vertical mullions.
		for k := 0; k < 4; k++ {
			a := math.Pi*0.25 + 0.5*math.Pi*float64(k)
			ca, sa := math.Cos(a), math.Sin(a)
			mstcAddCylinderOriented(housingMat,
				mstcVec3{lx + 0.054*ca, ly - 0.07, lz + 0.054*sa},
				mstcVec3{lx + 0.070*ca, ly + 0.10, lz + 0.070*sa},
				0.006, 0.006, 5, 0, false, false, false)
		}

		// Tiered vented brass/iron chimney cap.
		mstcAddCylinderOriented(housingMat,
			mstcVec3{lx, ly + 0.10, lz},
			mstcVec3{lx, ly + 0.16, lz},
			0.082, 0.042, 6, 0, true, true, true)
		mstcAddCylinderOriented(trim,
			mstcVec3{lx, ly + 0.16, lz},
			mstcVec3{lx, ly + 0.22, lz},
			0.034, 0.010, 6, 0, true, true, true)
	}

	// Front twin carriage lanterns on all presets.
	for _, sx := range []float64{-1, 1} {
		addSingleLantern(sx, lanternZ, lanternY)
	}
	// Royal and Gothic coaches also mount twin rear corner lamps.
	if cfg.preset == MeshStagecoachPresetRoyal || cfg.preset == MeshStagecoachPresetGothic {
		for _, sx := range []float64{-1, 1} {
			addSingleLantern(sx, lay.zCabinBack-0.02, lanternY)
		}
	}
}

// mstcAddConcordHull constructs a curved oval-bottomed (boat-shaped) wooden coach hull
// with flared tumblehome sides, flat ends, outward unit normals, and clean UVs.
func mstcAddConcordHull(m *mstcSubmesh, lay mstcLayout, lowerCurve, flare float64) {
	cabLen := lay.zCabinFore - lay.zCabinBack
	cabMidZ := 0.5 * (lay.zCabinBack + lay.zCabinFore)
	halfL := cabLen * 0.5

	// Vertical rings from belly bottom up to roof cornice.
	type ringSpec struct {
		y     float64
		halfX float64
		halfZ float64
	}
	rings := []ringSpec{
		{lay.yFloor, lay.cabinHalfX * (1.0 - flare), halfL * (1.0 - lowerCurve)},
		{lay.yFloor + (lay.yBelt-lay.yFloor)*0.35, lay.cabinHalfX * (1.0 - flare*0.45), halfL * (1.0 - lowerCurve*0.42)},
		{lay.yBelt, lay.cabinHalfX, halfL},
		{lay.yRoofBase, lay.cabinHalfX * 1.02, halfL * 1.02},
	}

	// Build each lofted ring quad strip (4 sides: +X, +Z, -X, -Z).
	ringPts := func(r ringSpec) [4]mstcVec3 {
		return [4]mstcVec3{
			{r.halfX, r.y, cabMidZ - r.halfZ},
			{r.halfX, r.y, cabMidZ + r.halfZ},
			{-r.halfX, r.y, cabMidZ + r.halfZ},
			{-r.halfX, r.y, cabMidZ - r.halfZ},
		}
	}

	for i := 0; i < len(rings)-1; i++ {
		p0 := ringPts(rings[i])
		p1 := ringPts(rings[i+1])
		v0 := float64(i) / float64(len(rings)-1)
		v1 := float64(i+1) / float64(len(rings)-1)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			// Outward CCW quad: p0[next], p0[side], p1[side], p1[next]
			a, b, c, d := p0[next], p0[side], p1[side], p1[next]
			mstcAddFlatQuad(m, a, b, c, d, 0, v0, 1, v0, 1, v1, 0, v1)
		}
	}

	// Bottom cap (outward normal -Y).
	bot := ringPts(rings[0])
	mstcAddFlatQuad(m, bot[0], bot[1], bot[2], bot[3], 0, 0, 1, 0, 1, 1, 0, 1)

	// Top cap (outward normal +Y).
	top := ringPts(rings[len(rings)-1])
	mstcAddFlatQuad(m, top[0], top[3], top[2], top[1], 0, 0, 1, 0, 1, 1, 0, 1)
}

// mstcAddCrownedRoof adds a smoothly arched roof over the cabin with a trim eaves molding.
func mstcAddCrownedRoof(body, trim *mstcSubmesh, midZ, yBase, yTop, halfX, length float64, archSteps int) {
	if archSteps < 2 {
		archSteps = 2
	}
	z0 := midZ - length*0.5
	z1 := midZ + length*0.5
	rise := yTop - yBase
	if rise < 0.02 {
		rise = 0.02
	}

	// Trim eaves rail around perimeter.
	mstcAddBox(trim, 0, yBase, midZ, halfX*2.02, 0.036, length*1.01)

	// Arched roof vault swept along Z.
	pts := make([]mstcVec3, archSteps+1)
	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps)
		u := -1.0 + 2.0*t // -1 .. +1
		x := u * halfX
		y := yBase + rise*(1.0-u*u)
		pts[i] = mstcVec3{x, y, 0}
	}

	for i := 0; i < archSteps; i++ {
		a := mstcVec3{pts[i].x, pts[i].y, z0}
		b := mstcVec3{pts[i+1].x, pts[i+1].y, z0}
		c := mstcVec3{pts[i+1].x, pts[i+1].y, z1}
		d := mstcVec3{pts[i].x, pts[i].y, z1}
		u0 := float64(i) / float64(archSteps)
		u1 := float64(i+1) / float64(archSteps)
		// Outward normal points +Y: check (d-a) x (b-a) = (0,0,+L) x (+dx,dy,0) = (-L*dy, +L*dx, 0) -> +Y!
		mstcAddFlatQuad(body, a, d, c, b, u0, 0, u0, 1, u1, 1, u1, 0)
	}

	// Front (+Z) and rear (-Z) gable end caps.
	for i := 0; i < archSteps; i++ {
		// Rear cap (-Z): outward normal -Z.
		r0 := mstcVec3{0, yBase, z0}
		r1 := mstcVec3{pts[i].x, pts[i].y, z0}
		r2 := mstcVec3{pts[i+1].x, pts[i+1].y, z0}
		body.AddFlatTri(r0.x, r0.y, r0.z, r1.x, r1.y, r1.z, r2.x, r2.y, r2.z, 0.5, 0, 0, 1, 1, 1)

		// Front cap (+Z): outward normal +Z.
		f0 := mstcVec3{0, yBase, z1}
		f1 := mstcVec3{pts[i+1].x, pts[i+1].y, z1}
		f2 := mstcVec3{pts[i].x, pts[i].y, z1}
		body.AddFlatTri(f0.x, f0.y, f0.z, f1.x, f1.y, f1.z, f2.x, f2.y, f2.z, 0.5, 0, 1, 1, 0, 1)
	}
}

// mstcAddRoyalCrown builds a gilded imperial coronation crown finial on the roof of the royal coach.
func mstcAddRoyalCrown(trim, velvet *mstcSubmesh, base mstcVec3, height, radius float64, segs int) {
	// Velvet cushion base.
	mstcAddCylinderOriented(velvet,
		base,
		mstcVec3{base.x, base.y + height*0.24, base.z},
		radius*1.08, radius*0.95, segs, 0, false, true, true)
	// Gilded circlet band.
	mstcAddCylinderOriented(trim,
		mstcVec3{base.x, base.y + height*0.20, base.z},
		mstcVec3{base.x, base.y + height*0.42, base.z},
		radius*0.96, radius*1.04, segs, 0, false, true, true)
	// Velvet dome cap inside crown.
	mstcAddCylinderOriented(velvet,
		mstcVec3{base.x, base.y + height*0.42, base.z},
		mstcVec3{base.x, base.y + height*0.72, base.z},
		radius*0.88, radius*0.35, segs, 0, false, false, true)
	// 4 arched golden crown ribs meeting at top orb.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		arch := []mstcVec3{
			{base.x + radius*0.98*ca, base.y + height*0.40, base.z + radius*0.98*sa},
			{base.x + radius*1.05*ca, base.y + height*0.64, base.z + radius*1.05*sa},
			{base.x + radius*0.45*ca, base.y + height*0.80, base.z + radius*0.45*sa},
			{base.x, base.y + height*0.82, base.z},
		}
		mstcAddTubePath(trim, arch, radius*0.09, 6)
	}
	// Top orb and cross finial reaching base.y + height.
	orbY := base.y + height*0.84
	mstcAddCylinderOriented(trim,
		mstcVec3{base.x, orbY - height*0.04, base.z},
		mstcVec3{base.x, orbY + height*0.06, base.z},
		radius*0.20, radius*0.18, 10, 0, false, true, true)
	mstcAddBox(trim, base.x, base.y+height*0.94, base.z, radius*0.08, height*0.12, radius*0.08)
	mstcAddBox(trim, base.x, base.y+height*0.95, base.z, radius*0.30, height*0.04, radius*0.08)
}

// mstcAddPointedArchWindow builds a Victorian Gothic pointed-arch window with flanking crimson curtains.
func mstcAddPointedArchWindow(iron, glass, curtain *mstcSubmesh, wallX, baseY, centerZ, width, height, sideSign float64) {
	rectH := height * 0.66
	archH := height * 0.34
	halfW := width * 0.5

	// Recessed dark glass lower pane.
	mstcAddBox(glass, wallX+sideSign*0.008, baseY+rectH*0.5, centerZ, 0.02, rectH, width)
	// Pointed gothic arch upper glass triangle.
	gx := wallX + sideSign*0.018
	a := mstcVec3{gx, baseY + rectH, centerZ - halfW}
	b := mstcVec3{gx, baseY + rectH, centerZ + halfW}
	c := mstcVec3{gx, baseY + rectH + archH, centerZ}
	if sideSign > 0 {
		glass.AddFlatTri(a.x, a.y, a.z, c.x, c.y, c.z, b.x, b.y, b.z, 0, 0, 0.5, 1, 1, 0)
	} else {
		glass.AddFlatTri(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z, 0, 0, 1, 0, 0.5, 1)
	}

	// Crimson draped curtains along left and right edges of the window.
	for _, dz := range []float64{-1, 1} {
		mstcAddBox(curtain, wallX+sideSign*0.014, baseY+rectH*0.52, centerZ+dz*(halfW*0.76), 0.018, rectH*0.92, width*0.22)
	}

	// Wrought-iron surround frame and pointed arch ribs.
	mstcAddBox(iron, wallX+sideSign*0.018, baseY, centerZ, 0.032, 0.032, width+0.06)
	for _, dz := range []float64{-1, 1} {
		mstcAddBox(iron, wallX+sideSign*0.018, baseY+rectH*0.5, centerZ+dz*(halfW+0.015), 0.032, rectH, 0.032)
		mstcAddCylinderOriented(iron,
			mstcVec3{wallX + sideSign*0.020, baseY + rectH, centerZ + dz*halfW},
			mstcVec3{wallX + sideSign*0.020, baseY + rectH + archH + 0.01, centerZ},
			0.018, 0.016, 6, 0, false, true, true)
	}
}

// --- Geometry primitives ---

type mstcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mstcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mstcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstcSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mstcTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func mstcAddFlatQuad(m *mstcSubmesh, a, b, c, d mstcVec3, au, av, bu, bv, cu, cv, du, dv float64) {
	nx, ny, nz := mstcTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mstcAddBox adds an axis-aligned box centered at (cx, cy, cz) with full extents (sx, sy, sz).
func mstcAddBox(m *mstcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(nx, ny, nz float64, a, b, c, d mstcVec3) {
		ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
		ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
		id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	}

	// +X
	addFace(1, 0, 0, mstcVec3{x1, y0, z1}, mstcVec3{x1, y0, z0}, mstcVec3{x1, y1, z0}, mstcVec3{x1, y1, z1})
	// -X
	addFace(-1, 0, 0, mstcVec3{x0, y0, z0}, mstcVec3{x0, y0, z1}, mstcVec3{x0, y1, z1}, mstcVec3{x0, y1, z0})
	// +Y
	addFace(0, 1, 0, mstcVec3{x0, y1, z1}, mstcVec3{x1, y1, z1}, mstcVec3{x1, y1, z0}, mstcVec3{x0, y1, z0})
	// -Y
	addFace(0, -1, 0, mstcVec3{x0, y0, z0}, mstcVec3{x1, y0, z0}, mstcVec3{x1, y0, z1}, mstcVec3{x0, y0, z1})
	// +Z
	addFace(0, 0, 1, mstcVec3{x0, y0, z1}, mstcVec3{x1, y0, z1}, mstcVec3{x1, y1, z1}, mstcVec3{x0, y1, z1})
	// -Z
	addFace(0, 0, -1, mstcVec3{x1, y0, z0}, mstcVec3{x0, y0, z0}, mstcVec3{x0, y1, z0}, mstcVec3{x1, y1, z0})
}

// mstcAddWheelRingX builds a hollow cylindrical ring centered at center with axle along X.
func mstcAddWheelRingX(m *mstcSubmesh, center mstcVec3, innerR, outerR, width float64, segs int) {
	if segs < 6 || innerR <= 0 || outerR <= innerR || width <= 0 {
		return
	}
	x0 := center.x - width*0.5
	x1 := center.x + width*0.5

	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		// Outer cylindrical surface (outward normal = (0, cos t, sin t)).
		o00 := m.AddVertex(x0, center.y+outerR*c0, center.z+outerR*s0, 0, c0, s0, u0, 0)
		o10 := m.AddVertex(x1, center.y+outerR*c0, center.z+outerR*s0, 0, c0, s0, u0, 1)
		o11 := m.AddVertex(x1, center.y+outerR*c1, center.z+outerR*s1, 0, c1, s1, u1, 1)
		o01 := m.AddVertex(x0, center.y+outerR*c1, center.z+outerR*s1, 0, c1, s1, u1, 0)
		m.AddTri(o00, o01, o11)
		m.AddTri(o00, o11, o10)

		// Inner cylindrical surface (inward normal = (0, -cos t, -sin t)).
		i00 := m.AddVertex(x0, center.y+innerR*c0, center.z+innerR*s0, 0, -c0, -s0, u0, 0)
		i10 := m.AddVertex(x1, center.y+innerR*c0, center.z+innerR*s0, 0, -c0, -s0, u0, 1)
		i11 := m.AddVertex(x1, center.y+innerR*c1, center.z+innerR*s1, 0, -c1, -s1, u1, 1)
		i01 := m.AddVertex(x0, center.y+innerR*c1, center.z+innerR*s1, 0, -c1, -s1, u1, 0)
		m.AddTri(i00, i10, i11)
		m.AddTri(i00, i11, i01)

		// +X side annulus.
		pIn0 := m.AddVertex(x1, center.y+innerR*c0, center.z+innerR*s0, 1, 0, 0, 0.5+0.3*c0, 0.5+0.3*s0)
		pOut0 := m.AddVertex(x1, center.y+outerR*c0, center.z+outerR*s0, 1, 0, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		pOut1 := m.AddVertex(x1, center.y+outerR*c1, center.z+outerR*s1, 1, 0, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		pIn1 := m.AddVertex(x1, center.y+innerR*c1, center.z+innerR*s1, 1, 0, 0, 0.5+0.3*c1, 0.5+0.3*s1)
		m.AddTri(pIn0, pOut0, pOut1)
		m.AddTri(pIn0, pOut1, pIn1)

		// -X side annulus.
		mIn0 := m.AddVertex(x0, center.y+innerR*c0, center.z+innerR*s0, -1, 0, 0, 0.5+0.3*c0, 0.5+0.3*s0)
		mOut0 := m.AddVertex(x0, center.y+outerR*c0, center.z+outerR*s0, -1, 0, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		mOut1 := m.AddVertex(x0, center.y+outerR*c1, center.z+outerR*s1, -1, 0, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		mIn1 := m.AddVertex(x0, center.y+innerR*c1, center.z+innerR*s1, -1, 0, 0, 0.5+0.3*c1, 0.5+0.3*s1)
		m.AddTri(mIn0, mIn1, mOut1)
		m.AddTri(mIn0, mOut1, mOut0)
	}
}

// mstcAddTorusY builds a horizontal torus ring centered at (cx, cy, cz) with axis +Y.
func mstcAddTorusY(m *mstcSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	eval := func(a, b float64) (mstcVec3, mstcVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		n := mstcVec3{ca * cb, sb, sa * cb}
		p := mstcVec3{
			cx + (majorR+minorR*cb)*ca,
			cy + minorR*sb,
			cz + (majorR+minorR*cb)*sa,
		}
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

			p00, n00 := eval(a0, b0)
			p10, n10 := eval(a1, b0)
			p11, n11 := eval(a1, b1)
			p01, n01 := eval(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
			m.AddTri(va, vd, vc)
			m.AddTri(va, vc, vb)
		}
	}
}

// mstcAddTubePath sweeps cylindrical segments along a 3D polyline.
func mstcAddTubePath(m *mstcSubmesh, pts []mstcVec3, radius float64, sides int) {
	if len(pts) < 2 || radius <= 0 || sides < 4 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mstcAddCylinderOriented(m, pts[i], pts[i+1], radius, radius, sides, 0, false, i == 0, i == len(pts)-2)
	}
}

// mstcAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mstcAddCylinderOriented(m *mstcSubmesh, p0, p1 mstcVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mstcSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mstcOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mstcVec3, rad, angle float64) mstcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mstcAdd(base, mstcAdd(mstcScale(uAxis, rad*c), mstcScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mstcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mstcAdd(mstcScale(uAxis, c), mstcScale(vAxis, s))
		return mstcUnit(mstcAdd(mstcScale(radDir, nr), mstcScale(wAxis, nw)))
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
		nStart := mstcScale(wAxis, -1)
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

// --- Math, RNG, Color & I/O helpers ---

type mstcVec3 struct {
	x, y, z float64
}

func mstcAdd(a, b mstcVec3) mstcVec3 { return mstcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mstcSub(a, b mstcVec3) mstcVec3 { return mstcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mstcScale(a mstcVec3, s float64) mstcVec3 { return mstcVec3{a.x * s, a.y * s, a.z * s} }

func mstcLerp(a, b mstcVec3, t float64) mstcVec3 {
	return mstcVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mstcCross(a, b mstcVec3) mstcVec3 {
	return mstcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mstcUnit(a mstcVec3) mstcVec3 {
	nx, ny, nz := mstcNormalize3(a.x, a.y, a.z)
	return mstcVec3{nx, ny, nz}
}

func mstcOrthoBasis(axis mstcVec3) (mstcVec3, mstcVec3, mstcVec3) {
	w := mstcUnit(axis)
	ref := mstcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mstcVec3{1, 0, 0}
	}
	u := mstcUnit(mstcCross(ref, w))
	v := mstcUnit(mstcCross(w, u))
	return u, v, w
}

func mstcTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mstcNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mstcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mstcRNG struct {
	state uint64
}

func mstcNewRNG(seed int64) *mstcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstcRNG{state: s}
}

func (r *mstcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mstcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstcCleanZero(v[0]), mstcCleanZero(v[1]), mstcCleanZero(v[2])}
}

func mstcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstcParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mstcSRGBToLinear(float64(r) / 255.0),
		mstcSRGBToLinear(float64(g) / 255.0),
		mstcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mstcSRGBToLinear(c float64) float64 {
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

func mstcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstagecoach-*.tmp")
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
