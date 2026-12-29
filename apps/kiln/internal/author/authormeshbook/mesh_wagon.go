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
	MeshWagonPresetCovered  = "covered"
	MeshWagonPresetMerchant = "merchant"
	MeshWagonPresetVardo    = "vardo"
	MeshWagonPresetPrisoner = "prisoner"
	MeshWagonPresetPeddler  = "peddler"

	mwgnDefaultPreset   = MeshWagonPresetCovered
	mwgnDefaultCargo    = true
	mwgnDefaultSegments = 16
	mwgnDefaultSeed     = int64(1)

	mwgnMinLength      = 1.5
	mwgnMaxLength      = 8.0
	mwgnMinWidth       = 0.8
	mwgnMaxWidth       = 3.5
	mwgnMinHeight      = 1.0
	mwgnMaxHeight      = 4.5
	mwgnMinWheelRadius = 0.25
	mwgnMaxWheelRadius = 1.2
	mwgnMinHoops       = 3
	mwgnMaxHoops       = 12
	mwgnMinSpokes      = 6
	mwgnMaxSpokes      = 20
	mwgnMinSegments    = 8
	mwgnMaxSegments    = 48

	mwgnEmissiveScale = float32(2.4)
)

// MeshWagonOptions configures BuildMeshWagon and WriteMeshWagonGLB.
type MeshWagonOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	WheelRadius float64
	Hoops       int
	Spokes      int
	Cargo       bool
	Segments    int
	Seed        int64
	WoodColor   string
	CanvasColor string
	IronColor   string
	AccentColor string
	LightColor  string
}

// DefaultMeshWagonOptions returns the default procedural wagon generator options.
func DefaultMeshWagonOptions() MeshWagonOptions {
	return MeshWagonOptions{
		Preset:   mwgnDefaultPreset,
		Cargo:    mwgnDefaultCargo,
		Segments: mwgnDefaultSegments,
		Seed:     mwgnDefaultSeed,
	}
}

// MeshWagonReport summarizes a BuildMeshWagon or WriteMeshWagonGLB run.
type MeshWagonReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	Hoops       int        `json:"hoops"`
	Spokes      int        `json:"spokes"`
	Cargo       bool       `json:"cargo"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwgnPresetDefaults struct {
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	hoops       int
	spokes      int
	woodColor   string
	canvasColor string
	ironColor   string
	accentColor string
	lightColor  string
}

func mwgnDefaultsForPreset(preset string) (mwgnPresetDefaults, bool) {
	switch preset {
	case MeshWagonPresetCovered:
		return mwgnPresetDefaults{
			length:      3.6,
			width:       1.55,
			height:      2.65,
			wheelRadius: 0.62,
			hoops:       6,
			spokes:      12,
			woodColor:   "#7a5230",
			canvasColor: "#ebe3cf",
			ironColor:   "#32353a",
			accentColor: "#5a3c22",
			lightColor:  "#ffb85c",
		}, true
	case MeshWagonPresetMerchant:
		return mwgnPresetDefaults{
			length:      3.4,
			width:       1.60,
			height:      1.95,
			wheelRadius: 0.58,
			hoops:       4,
			spokes:      10,
			woodColor:   "#6e4a2b",
			canvasColor: "#c8b38a",
			ironColor:   "#36383c",
			accentColor: "#8c6239",
			lightColor:  "#ffae42",
		}, true
	case MeshWagonPresetVardo:
		return mwgnPresetDefaults{
			length:      3.5,
			width:       1.75,
			height:      2.85,
			wheelRadius: 0.56,
			hoops:       6,
			spokes:      14,
			woodColor:   "#8c2420",
			canvasColor: "#d8a842",
			ironColor:   "#2d3036",
			accentColor: "#1e5c4c",
			lightColor:  "#ffd074",
		}, true
	case MeshWagonPresetPrisoner:
		return mwgnPresetDefaults{
			length:      3.3,
			width:       1.55,
			height:      2.45,
			wheelRadius: 0.58,
			hoops:       5,
			spokes:      10,
			woodColor:   "#3d2c20",
			canvasColor: "#595248",
			ironColor:   "#2a2d32",
			accentColor: "#4e3928",
			lightColor:  "#ff7a2e",
		}, true
	case MeshWagonPresetPeddler:
		return mwgnPresetDefaults{
			length:      3.6,
			width:       1.70,
			height:      2.80,
			wheelRadius: 0.58,
			hoops:       5,
			spokes:      12,
			woodColor:   "#5c3e2b",
			canvasColor: "#d64236",
			ironColor:   "#32353d",
			accentColor: "#3e6b7a",
			lightColor:  "#52e8c4",
		}, true
	default:
		return mwgnPresetDefaults{}, false
	}
}

type mwgnNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	hoops       int
	spokes      int
	cargo       bool
	segments    int
	seed        int64
	woodColor   [3]float64
	canvasColor [3]float64
	ironColor   [3]float64
	accentColor [3]float64
	lightColor  [3]float64
}

func mwgnNormalizeOptions(opts MeshWagonOptions) (mwgnNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwgnDefaultPreset
	}
	def, ok := mwgnDefaultsForPreset(preset)
	if !ok {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: unsupported preset %q (want covered, merchant, vardo, prisoner, or peddler)", opts.Preset)
	}

	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if !mwgnIsFinite(length) || length < mwgnMinLength || length > mwgnMaxLength {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: length must be 0 or in [%g, %g], got %v", mwgnMinLength, mwgnMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = def.width
	}
	if !mwgnIsFinite(width) || width < mwgnMinWidth || width > mwgnMaxWidth {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: width must be 0 or in [%g, %g], got %v", mwgnMinWidth, mwgnMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = def.height
	}
	if !mwgnIsFinite(height) || height < mwgnMinHeight || height > mwgnMaxHeight {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: height must be 0 or in [%g, %g], got %v", mwgnMinHeight, mwgnMaxHeight, opts.Height)
	}

	wheelRadius := opts.WheelRadius
	if wheelRadius == 0 {
		wheelRadius = def.wheelRadius
	}
	if !mwgnIsFinite(wheelRadius) || wheelRadius < mwgnMinWheelRadius || wheelRadius > mwgnMaxWheelRadius {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: wheel-radius must be 0 or in [%g, %g], got %v", mwgnMinWheelRadius, mwgnMaxWheelRadius, opts.WheelRadius)
	}
	if wheelRadius*2.0 >= height*0.85 {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: wheel-radius (%v) is too large for height (%v)", wheelRadius, height)
	}

	hoops := opts.Hoops
	if hoops == 0 {
		hoops = def.hoops
	}
	if hoops < mwgnMinHoops || hoops > mwgnMaxHoops {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: hoops must be 0 or in [%d, %d], got %d", mwgnMinHoops, mwgnMaxHoops, opts.Hoops)
	}

	spokes := opts.Spokes
	if spokes == 0 {
		spokes = def.spokes
	}
	if spokes < mwgnMinSpokes || spokes > mwgnMaxSpokes {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: spokes must be 0 or in [%d, %d], got %d", mwgnMinSpokes, mwgnMaxSpokes, opts.Spokes)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mwgnDefaultSegments
	}
	if segments < mwgnMinSegments || segments > mwgnMaxSegments {
		return mwgnNormalizedOpts{}, fmt.Errorf("gen mesh wagon: segments must be in [%d, %d], got %d", mwgnMinSegments, mwgnMaxSegments, opts.Segments)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = def.woodColor
	}
	woodColor, err := mwgnParseHexRGBLinear(woodHex)
	if err != nil {
		return mwgnNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	canvasHex := strings.TrimSpace(opts.CanvasColor)
	if canvasHex == "" {
		canvasHex = def.canvasColor
	}
	canvasColor, err := mwgnParseHexRGBLinear(canvasHex)
	if err != nil {
		return mwgnNormalizedOpts{}, diag.Usagef("-canvas-color: %v", err)
	}

	ironHex := strings.TrimSpace(opts.IronColor)
	if ironHex == "" {
		ironHex = def.ironColor
	}
	ironColor, err := mwgnParseHexRGBLinear(ironHex)
	if err != nil {
		return mwgnNormalizedOpts{}, diag.Usagef("-iron-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = def.accentColor
	}
	accentColor, err := mwgnParseHexRGBLinear(accentHex)
	if err != nil {
		return mwgnNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	lightHex := strings.TrimSpace(opts.LightColor)
	if lightHex == "" {
		lightHex = def.lightColor
	}
	lightColor, err := mwgnParseHexRGBLinear(lightHex)
	if err != nil {
		return mwgnNormalizedOpts{}, diag.Usagef("-light-color: %v", err)
	}

	return mwgnNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		wheelRadius: wheelRadius,
		hoops:       hoops,
		spokes:      spokes,
		cargo:       opts.Cargo,
		segments:    segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		canvasColor: canvasColor,
		ironColor:   ironColor,
		accentColor: accentColor,
		lightColor:  lightColor,
	}, nil
}

type mwgnBuckets struct {
	wood   *mwgnSubmesh
	canvas *mwgnSubmesh
	iron   *mwgnSubmesh
	accent *mwgnSubmesh
	light  *mwgnSubmesh
}

// BuildMeshWagon constructs a deterministic procedural wagon GLB scene model.
func BuildMeshWagon(opts MeshWagonOptions) (*scenemodel.Built, MeshWagonReport, error) {
	cfg, err := mwgnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWagonReport{}, err
	}

	b := &mwgnBuckets{
		wood:   &mwgnSubmesh{},
		canvas: &mwgnSubmesh{},
		iron:   &mwgnSubmesh{},
		accent: &mwgnSubmesh{},
		light:  &mwgnSubmesh{},
	}
	rng := mwgnNewRNG(cfg.seed)

	// Shared undercarriage: 4 spoked iron-rimmed wheels, axles, bolster, reach beams, and front hitch pole.
	bedBottomY := mwgnBuildUndercarriage(cfg, rng, b)

	switch cfg.preset {
	case MeshWagonPresetCovered:
		mwgnBuildCovered(cfg, rng, b, bedBottomY)
	case MeshWagonPresetMerchant:
		mwgnBuildMerchant(cfg, rng, b, bedBottomY)
	case MeshWagonPresetVardo:
		mwgnBuildVardo(cfg, rng, b, bedBottomY)
	case MeshWagonPresetPrisoner:
		mwgnBuildPrisoner(cfg, rng, b, bedBottomY)
	case MeshWagonPresetPeddler:
		mwgnBuildPeddler(cfg, rng, b, bedBottomY)
	}

	woodRough := float32(0.76)
	accentRough := float32(0.64)
	if cfg.preset == MeshWagonPresetVardo {
		woodRough = 0.50
		accentRough = 0.46
	} else if cfg.preset == MeshWagonPresetPrisoner {
		woodRough = 0.82
	}

	type mwgnMatSpec struct {
		sub  *mwgnSubmesh
		mat  scenemodel.Material
		emit bool
	}

	specs := []mwgnMatSpec{
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name: "wagon_wood",
				BaseColor: math3d.Vec4{
					X: float32(cfg.woodColor[0]),
					Y: float32(cfg.woodColor[1]),
					Z: float32(cfg.woodColor[2]),
					W: 1.0,
				},
				Roughness: woodRough,
				Metallic:  0.02,
			},
		},
		{
			sub: b.canvas,
			mat: scenemodel.Material{
				Name:        "wagon_canvas",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.canvasColor[0]),
					Y: float32(cfg.canvasColor[1]),
					Z: float32(cfg.canvasColor[2]),
					W: 1.0,
				},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: b.iron,
			mat: scenemodel.Material{
				Name: "wagon_iron",
				BaseColor: math3d.Vec4{
					X: float32(cfg.ironColor[0]),
					Y: float32(cfg.ironColor[1]),
					Z: float32(cfg.ironColor[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.85,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name: "wagon_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: accentRough,
				Metallic:  0.08,
			},
		},
		{
			sub: b.light,
			mat: scenemodel.Material{
				Name: "wagon_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * mwgnEmissiveScale,
					Y: float32(cfg.lightColor[1]) * mwgnEmissiveScale,
					Z: float32(cfg.lightColor[2]) * mwgnEmissiveScale,
				},
				Roughness: 0.20,
				Metallic:  0.0,
			},
			emit: true,
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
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
		matNames = append(matNames, sp.mat.Name)
		if sp.emit {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wagon")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWagonReport{}, fmt.Errorf("gen mesh wagon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wagon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "wagon",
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

	rep := MeshWagonReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		Hoops:       cfg.hoops,
		Spokes:      cfg.spokes,
		Cargo:       cfg.cargo,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mwgnCleanVec3(bMin),
		BoundsMax:   mwgnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshWagonGLB generates a procedural wagon model and writes it atomically to outPath.
func WriteMeshWagonGLB(outPath string, opts MeshWagonOptions) (MeshWagonReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWagonReport{}, errors.New("gen mesh wagon: output path is required")
	}

	built, rep, err := BuildMeshWagon(opts)
	if err != nil {
		return MeshWagonReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWagonReport{}, fmt.Errorf("gen mesh wagon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWagonReport{}, fmt.Errorf("gen mesh wagon: mkdir: %w", err)
	}
	if err := mwgnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWagonReport{}, fmt.Errorf("gen mesh wagon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mwgnBuildUndercarriage constructs the 4 spoked iron-rimmed wheels, front/rear axles,
// bolster, reach beams, hound braces, and front hitch pole. Returns the bed bottom Y coordinate.
func mwgnBuildUndercarriage(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets) float64 {
	rRear := cfg.wheelRadius
	rFront := rRear * 0.84
	halfW := cfg.width * 0.5
	halfL := cfg.length * 0.5

	wheelTrack := halfW + 0.14
	rearZ := -halfL * 0.62
	frontZ := halfL * 0.58

	wheelRimWidth := math.Max(0.065, rRear*0.13)
	axleThick := math.Max(0.08, rRear*0.14)
	bedBottomY := rRear + axleThick*1.15

	// Four spoked wheels grounded cleanly at Y = 0.
	for _, sign := range []float64{-1, 1} {
		rearPhase := rng.Float64() * (2.0 * math.Pi / float64(cfg.spokes))
		frontPhase := rng.Float64() * (2.0 * math.Pi / float64(cfg.spokes))
		mwgnAddWheel(b.wood, b.iron, sign*wheelTrack, rRear, rearZ, rRear, wheelRimWidth, cfg.spokes, cfg.segments, rearPhase)
		mwgnAddWheel(b.wood, b.iron, sign*wheelTrack, rFront, frontZ, rFront, wheelRimWidth*0.92, cfg.spokes, cfg.segments, frontPhase)
	}

	// Rear axle beam + bolster.
	axleSpan := (wheelTrack - wheelRimWidth*0.45) * 2.0
	mwgnAddBox(b.wood, 0, rRear, rearZ, axleSpan, axleThick, axleThick)
	mwgnAddBox(b.wood, 0, rRear+axleThick*0.68, rearZ, cfg.width*0.92, axleThick*0.58, axleThick*1.1)
	// Iron axle straps on rear axle.
	for _, sx := range []float64{-halfW * 0.72, halfW * 0.72} {
		mwgnAddBox(b.iron, sx, rRear+axleThick*0.35, rearZ, 0.04, axleThick*1.45, axleThick*1.25)
	}

	// Front axle beam + raised bolster + iron fifth-wheel turntable ring.
	mwgnAddBox(b.wood, 0, rFront, frontZ, axleSpan, axleThick*0.95, axleThick*0.95)
	bolsterH := math.Max(0.06, bedBottomY-rFront-axleThick*0.45)
	mwgnAddBox(b.wood, 0, rFront+axleThick*0.45+bolsterH*0.5, frontZ, cfg.width*0.86, bolsterH, axleThick*1.15)
	mwgnAddTorus(b.iron, 0, rFront+axleThick*0.55, frontZ, math.Min(0.28, halfW*0.36), 0.018, cfg.segments, 8, 1)
	for _, sx := range []float64{-halfW * 0.65, halfW * 0.65} {
		mwgnAddBox(b.iron, sx, rFront+axleThick*0.25, frontZ, 0.038, axleThick*1.2, axleThick*1.15)
	}

	// Longitudinal chassis reach beams connecting rear and front axles.
	reachLen := frontZ - rearZ
	reachY := rRear + axleThick*0.28
	reachZ := (rearZ + frontZ) * 0.5
	for _, sx := range []float64{-halfW * 0.44, halfW * 0.44} {
		mwgnAddBox(b.wood, sx, reachY, reachZ, 0.075, 0.08, reachLen+0.12)
	}
	// Central reach spine & diagonal hound braces.
	mwgnAddBox(b.wood, 0, reachY-0.02, reachZ, 0.07, 0.07, reachLen+0.18)
	mwgnAddCylinder(b.wood, -halfW*0.55, rRear+0.02, rearZ, 0, reachY, rearZ+reachLen*0.38, 0.028, 0.028, 8, true, true)
	mwgnAddCylinder(b.wood, halfW*0.55, rRear+0.02, rearZ, 0, reachY, rearZ+reachLen*0.38, 0.028, 0.028, 8, true, true)

	// Front hitch pole (tongue), doubletree crossbar, and forged iron hitch ring.
	poleLen := math.Max(1.35, cfg.length*0.48)
	poleStartZ := frontZ
	poleEndZ := frontZ + poleLen
	poleY0 := rFront + 0.02
	poleY1 := math.Max(0.28, rFront*0.72)
	mwgnAddCylinder(b.wood, 0, poleY0, poleStartZ, 0, poleY1, poleEndZ, 0.042, 0.028, 10, true, true)

	// Diagonal tongue hounds bracing the hitch pole to the front axle.
	for _, sign := range []float64{-1, 1} {
		mwgnAddCylinder(b.wood, sign*halfW*0.46, rFront+0.02, frontZ, sign*0.03, (poleY0+poleY1)*0.5+0.02, frontZ+poleLen*0.34, 0.026, 0.022, 8, true, true)
	}
	// Doubletree & singletree crossbars near base of hitch pole.
	dtZ := frontZ + poleLen*0.24
	dtY := poleY0 + (poleY1-poleY0)*0.24 + 0.045
	mwgnAddBox(b.wood, 0, dtY, dtZ, cfg.width*0.74, 0.048, 0.068)
	mwgnAddBox(b.iron, 0, dtY, dtZ, 0.06, 0.065, 0.085)
	// Iron hitch ring / clevis at tip of tongue.
	mwgnAddCylinder(b.iron, 0, poleY1, poleEndZ-0.10, 0, poleY1, poleEndZ+0.02, 0.032, 0.030, 10, true, true)
	mwgnAddTorus(b.iron, 0, poleY1, poleEndZ+0.06, 0.048, 0.011, 12, 8, 1)

	return bedBottomY
}

// mwgnBuildCovered constructs the American frontier Conestoga covered pioneer wagon.
func mwgnBuildCovered(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets, bedBottomY float64) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	deckThick := 0.065
	deckTopY := bedBottomY + deckThick

	// Planked wooden bed floor.
	mwgnAddPlankedDeck(b.wood, 0, bedBottomY, 0, cfg.width, cfg.length, deckThick, 7, rng)

	// Flared Conestoga sideboards (angled outward ~8 degrees).
	sideH := math.Min(0.56, (cfg.height-deckTopY)*0.34)
	sideThick := 0.045
	flareX := 0.08
	sideMidY := deckTopY + sideH*0.5
	flareAngle := math.Atan2(flareX, sideH)

	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW - sideThick*0.5 + flareX*0.5)
		mwgnAddRotBox(b.wood, sx, sideMidY, 0, sideThick, sideH, cfg.length, 0, 0, -sign*flareAngle)
		// Top rail cap along sideboard.
		topX := sign * (halfW + flareX)
		mwgnAddBox(b.accent, topX, deckTopY+sideH, 0, sideThick*1.45, 0.055, cfg.length+0.04)

		// Vertical wooden rib battens + iron hoop sockets along the exterior.
		for i := 0; i < cfg.hoops; i++ {
			t := float64(i) / float64(cfg.hoops-1)
			z := -halfL*0.92 + t*cfg.length*0.92
			mwgnAddRotBox(b.accent, sx+sign*0.028, sideMidY, z, 0.032, sideH*0.96, 0.052, 0, 0, -sign*flareAngle)
			mwgnAddBox(b.iron, topX+sign*0.02, deckTopY+sideH-0.06, z, 0.036, 0.065, 0.068)
		}
	}

	// Front bulkhead & rear hinged tailgate with iron strap hinges.
	mwgnAddBox(b.wood, 0, sideMidY, halfL-sideThick*0.5, cfg.width+flareX, sideH, sideThick)
	mwgnAddBox(b.wood, 0, sideMidY, -halfL+sideThick*0.5, cfg.width+flareX, sideH, sideThick)
	for _, sign := range []float64{-1, 1} {
		// Iron corner brackets.
		mwgnAddBox(b.iron, sign*(halfW+flareX*0.8), deckTopY+sideH*0.82, halfL, 0.07, 0.05, 0.07)
		mwgnAddBox(b.iron, sign*(halfW+flareX*0.8), deckTopY+sideH*0.82, -halfL, 0.07, 0.05, 0.07)
		// Rear tailgate strap hinges.
		mwgnAddBox(b.iron, sign*halfW*0.55, deckTopY+0.08, -halfL-0.015, 0.045, 0.22, 0.018)
	}

	// Driver's wooden bench seat and footboard at the front.
	seatZ := halfL - 0.34
	seatY := deckTopY + sideH + 0.04
	mwgnAddBox(b.wood, 0, seatY, seatZ, cfg.width+flareX*1.6, 0.045, 0.34)
	mwgnAddBox(b.accent, 0, seatY+0.18, seatZ-0.16, cfg.width+flareX*1.5, 0.24, 0.035)
	mwgnAddRotBox(b.wood, 0, deckTopY+0.18, halfL+0.18, cfg.width*0.72, 0.035, 0.28, -0.35, 0, 0)

	// Arched bentwood canvas hoops + ribbed cream linen canvas canopy.
	hoopBaseY := deckTopY + sideH
	canopySpanL := cfg.length * 0.96
	hoopZs := make([]float64, cfg.hoops)
	hoopHalfWs := make([]float64, cfg.hoops)
	hoopBaseYs := make([]float64, cfg.hoops)
	hoopPeakYs := make([]float64, cfg.hoops)

	for i := 0; i < cfg.hoops; i++ {
		t := float64(i) / float64(cfg.hoops-1)
		// Classic Conestoga bow: front & rear hoops flare slightly higher and wider.
		endBow := math.Pow(math.Abs(t*2.0-1.0), 2.0)
		z := -canopySpanL*0.5 + t*canopySpanL
		hw := halfW + flareX + 0.02 + endBow*0.05
		peakY := cfg.height - 0.04 + endBow*0.04
		hoopZs[i] = z
		hoopHalfWs[i] = hw
		hoopBaseYs[i] = hoopBaseY
		hoopPeakYs[i] = peakY

		mwgnAddHoopArch(b.accent, z, hw-0.015, hoopBaseY-0.02, peakY-0.015, 0.019, cfg.segments, 8)
	}

	// Lofted canvas canopy with realistic scallop sag between hoops.
	mwgnAddCanopyLoft(b.canvas, hoopZs, hoopHalfWs, hoopBaseYs, hoopPeakYs, cfg.segments, 0.014, 0.038)

	// Gathered/tied front and rear end-flaps + tie-down ropes.
	mwgnAddCanopyEndFlap(b.canvas, hoopZs[0], hoopHalfWs[0], hoopBaseYs[0], hoopPeakYs[0], -1, cfg.segments, 0.42)
	mwgnAddCanopyEndFlap(b.canvas, hoopZs[cfg.hoops-1], hoopHalfWs[cfg.hoops-1], hoopBaseYs[cfg.hoops-1], hoopPeakYs[cfg.hoops-1], 1, cfg.segments, 0.56)

	// Tie-down ropes along the lower canvas hem to iron hooks.
	for i := 0; i < cfg.hoops; i++ {
		for _, sign := range []float64{-1, 1} {
			z := hoopZs[i]
			xTop := sign * hoopHalfWs[i]
			xBot := sign * (halfW + flareX*0.4)
			mwgnAddCylinder(b.accent, xTop, hoopBaseY+0.02, z, xBot, deckTopY+sideH*0.45, z, 0.008, 0.008, 6, true, true)
		}
	}

	if cfg.cargo {
		// Side-mounted hanging water barrel strapped to the right sideboard.
		barrelR := math.Min(0.20, sideH*0.38)
		barrelH := math.Min(0.54, cfg.length*0.18)
		bx := halfW + flareX*0.8 + barrelR*0.92
		by := deckTopY + sideH*0.52
		bz := -halfL*0.12 + (rng.Float64()-0.5)*0.12
		mwgnAddBarrel(b.accent, b.iron, bx, by, bz, barrelR, barrelH, 1, cfg.segments)
		// Mounting bracket cradling the water barrel.
		mwgnAddBox(b.wood, halfW+flareX*0.6+barrelR*0.4, by-barrelH*0.52, bz, barrelR*1.4, 0.04, 0.14)
		mwgnAddBox(b.iron, bx, by+barrelH*0.18, bz, barrelR*2.05, 0.03, 0.04)

		// Interior supply chest and feed sacks visible at rear.
		mwgnAddCrate(b.wood, b.accent, -halfW*0.32, deckTopY+0.22, -halfL*0.52, 0.48, 0.44, 0.44, (rng.Float64()-0.5)*0.18)
		mwgnAddSphere(b.canvas, halfW*0.30, deckTopY+0.19, -halfL*0.46, 0.24, 0.19, 0.30, 12, 8)
		mwgnAddSphere(b.canvas, halfW*0.24, deckTopY+0.36, -halfL*0.52, 0.20, 0.16, 0.24, 12, 8)

		// Front brass/iron coach lantern hanging beside the driver's bench.
		mwgnAddLantern(b.iron, b.light, -(halfW + flareX + 0.10), seatY+0.28, halfL-0.12, 1.0)
	}
}

// mwgnBuildMerchant constructs the open-bed medieval wooden merchant cargo hay-wagon.
func mwgnBuildMerchant(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets, bedBottomY float64) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	deckThick := 0.07
	deckTopY := bedBottomY + deckThick

	mwgnAddPlankedDeck(b.wood, 0, bedBottomY, 0, cfg.width, cfg.length, deckThick, 7, rng)

	// Sturdy slatted side rails with vertical stakes and horizontal rails.
	railH := math.Min(0.72, (cfg.height-deckTopY)*0.68)
	postCount := cfg.hoops + 1
	if postCount < 4 {
		postCount = 4
	}
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW - 0.03)
		for i := 0; i < postCount; i++ {
			t := float64(i) / float64(postCount-1)
			z := -halfL*0.94 + t*cfg.length*0.94
			mwgnAddBox(b.wood, sx, deckTopY+railH*0.5, z, 0.055, railH, 0.055)
			mwgnAddBox(b.iron, sx+sign*0.025, deckTopY+0.06, z, 0.02, 0.10, 0.065)
		}
		// Three horizontal wooden slats along each side.
		for _, frac := range []float64{0.25, 0.58, 0.92} {
			mwgnAddBox(b.wood, sx-sign*0.015, deckTopY+railH*frac, 0, 0.032, 0.085, cfg.length*0.98)
		}
		// Diagonal side brace.
		mwgnAddCylinder(b.accent, sx, deckTopY+0.08, -halfL*0.85, sx, deckTopY+railH*0.88, -halfL*0.20, 0.024, 0.024, 6, true, true)
		mwgnAddCylinder(b.accent, sx, deckTopY+0.08, halfL*0.85, sx, deckTopY+railH*0.88, halfL*0.20, 0.024, 0.024, 6, true, true)
	}

	// Front & rear slatted boards.
	for _, zSign := range []float64{-1, 1} {
		z := zSign * (halfL - 0.03)
		for _, frac := range []float64{0.25, 0.58, 0.90} {
			mwgnAddBox(b.wood, 0, deckTopY+railH*frac, z, cfg.width-0.06, 0.085, 0.035)
		}
		for _, sx := range []float64{-halfW + 0.04, halfW - 0.04} {
			mwgnAddBox(b.iron, sx, deckTopY+railH*0.90, z+zSign*0.015, 0.065, 0.05, 0.04)
		}
	}

	// Front driver's plank bench seat.
	seatY := deckTopY + railH + 0.04
	mwgnAddBox(b.accent, 0, seatY, halfL-0.28, cfg.width+0.08, 0.05, 0.30)

	// Wrought-iron lantern crook post at the front-right corner.
	postX := halfW + 0.02
	postZ := halfL - 0.14
	postTopY := math.Min(cfg.height, deckTopY+railH+0.78)
	mwgnAddCylinder(b.iron, postX, deckTopY+railH*0.5, postZ, postX, postTopY, postZ, 0.018, 0.015, 8, true, true)
	mwgnAddCylinder(b.iron, postX, postTopY, postZ, postX+0.20, postTopY-0.04, postZ+0.08, 0.014, 0.012, 8, true, true)
	mwgnAddLantern(b.iron, b.light, postX+0.20, postTopY-0.18, postZ+0.08, 1.05)

	if cfg.cargo {
		// Piled medieval merchant crates, oak barrels, and plump tied grain sacks.
		cW := cfg.width * 0.38
		cH := math.Min(0.52, railH*0.82)
		mwgnAddCrate(b.wood, b.accent, -halfW*0.42, deckTopY+cH*0.5, -halfL*0.46, cW, cH, cW, 0.08*(rng.Float64()-0.5))
		mwgnAddCrate(b.wood, b.accent, halfW*0.36, deckTopY+cH*0.45, -halfL*0.44, cW*0.92, cH*0.90, cW*0.92, 0.18*(rng.Float64()-0.5))
		mwgnAddCrate(b.wood, b.accent, -halfW*0.18, deckTopY+cH*1.36, -halfL*0.44, cW*0.82, cH*0.72, cW*0.82, 0.25*(rng.Float64()-0.5))

		// Standing and reclining banded oak barrels.
		bR := math.Min(0.24, halfW*0.32)
		bH := math.Min(0.62, railH*0.96)
		mwgnAddBarrel(b.accent, b.iron, -halfW*0.40, deckTopY+bH*0.5, halfL*0.08, bR, bH, 1, cfg.segments)
		mwgnAddBarrel(b.accent, b.iron, halfW*0.36, deckTopY+bR, halfL*0.14, bR*0.94, bH*0.95, 2, cfg.segments)

		// Plump burlap grain/flour sacks stacked near the middle and front.
		mwgnAddSphere(b.canvas, halfW*0.12, deckTopY+0.20, -halfL*0.04, 0.26, 0.20, 0.34, 12, 8)
		mwgnAddSphere(b.canvas, -halfW*0.12, deckTopY+0.20, halfL*0.40, 0.28, 0.19, 0.25, 12, 8)
		mwgnAddSphere(b.canvas, halfW*0.26, deckTopY+0.44, -halfL*0.06, 0.22, 0.17, 0.28, 12, 8)
		// Tied cloth bundle roll on top of crates.
		mwgnAddCylinder(b.canvas, -halfW*0.55, deckTopY+cH*1.08, halfL*0.08, halfW*0.18, deckTopY+cH*1.12, halfL*0.24, 0.11, 0.10, 10, true, true)
	}
}

// mwgnBuildVardo constructs the ornate painted Romani gypsy caravan wagon.
func mwgnBuildVardo(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets, bedBottomY float64) {
	halfW := cfg.width * 0.5
	deckThick := 0.075
	deckTopY := bedBottomY + deckThick

	// Heavy base deck + ornate painted wainscoting skirt.
	mwgnAddPlankedDeck(b.wood, 0, bedBottomY, 0, cfg.width*0.94, cfg.length, deckThick, 6, rng)

	cabinL := cfg.length * 0.84
	cabinZ := -cfg.length * 0.05
	cabinHalfL := cabinL * 0.5
	wallH := math.Max(0.85, (cfg.height-deckTopY)*0.58)
	eaveY := deckTopY + wallH
	archPeakY := cfg.height - 0.12

	// Lower paneled body (inset slightly above wheels) and upper wider crimson cabin walls.
	lowerH := wallH * 0.36
	upperH := wallH - lowerH
	mwgnAddBox(b.accent, 0, deckTopY+lowerH*0.5, cabinZ, cfg.width*0.88, lowerH, cabinL)
	mwgnAddBox(b.wood, 0, deckTopY+lowerH+upperH*0.5, cabinZ, cfg.width, upperH, cabinL)

	// Carved decorative corner pilasters and waist belt moldings.
	mwgnAddBox(b.canvas, 0, deckTopY+lowerH, cabinZ, cfg.width+0.04, 0.055, cabinL+0.04)
	mwgnAddBox(b.canvas, 0, eaveY, cabinZ, cfg.width+0.07, 0.06, cabinL+0.06)
	for _, sx := range []float64{-halfW - 0.01, halfW + 0.01} {
		for _, sz := range []float64{cabinZ - cabinHalfL, cabinZ + cabinHalfL} {
			mwgnAddBox(b.accent, sx, deckTopY+wallH*0.5, sz, 0.06, wallH+0.04, 0.06)
		}
	}

	// Graceful arched barrel-vault wooden roof with overhanging front & rear eaves.
	roofOverhang := 0.24
	roofZs := make([]float64, cfg.hoops)
	roofWs := make([]float64, cfg.hoops)
	roofBaseYs := make([]float64, cfg.hoops)
	roofPeakYs := make([]float64, cfg.hoops)
	roofStartZ := cabinZ - cabinHalfL - roofOverhang*0.65
	roofEndZ := cabinZ + cabinHalfL + roofOverhang
	for i := 0; i < cfg.hoops; i++ {
		t := float64(i) / float64(cfg.hoops-1)
		z := roofStartZ + t*(roofEndZ-roofStartZ)
		roofZs[i] = z
		roofWs[i] = halfW + 0.10
		roofBaseYs[i] = eaveY
		roofPeakYs[i] = archPeakY
		// Carved exterior roof ribs.
		mwgnAddHoopArch(b.accent, z, halfW+0.115, eaveY-0.01, archPeakY+0.015, 0.022, cfg.segments, 8)
	}
	mwgnAddCanopyLoft(b.wood, roofZs, roofWs, roofBaseYs, roofPeakYs, cfg.segments, 0.036, 0.0)
	// Solid arched front and rear gable lunettes closing the barrel roof.
	mwgnAddArchGable(b.wood, cabinZ-cabinHalfL, halfW, eaveY, archPeakY, -1, cfg.segments)
	mwgnAddArchGable(b.wood, cabinZ+cabinHalfL, halfW, eaveY, archPeakY, 1, cfg.segments)
	// Decorative scalloped eave fascia trim along both sides.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < cfg.hoops*2; i++ {
			t := (float64(i) + 0.5) / float64(cfg.hoops*2)
			z := roofStartZ + t*(roofEndZ-roofStartZ)
			mwgnAddBox(b.canvas, sign*(halfW+0.10), eaveY-0.035, z, 0.022, 0.065, 0.08)
		}
	}

	// Cylindrical cast-iron chimney stovepipe with conical rain cap.
	chimX := -halfW * 0.42
	chimZ := cabinZ - cabinHalfL*0.35
	chimBaseY := archPeakY - 0.16
	chimTopY := cfg.height + 0.34
	mwgnAddCylinder(b.iron, chimX, chimBaseY, chimZ, chimX, chimTopY, chimZ, 0.062, 0.056, 12, true, true)
	mwgnAddCylinder(b.iron, chimX, chimTopY+0.04, chimZ, chimX, chimTopY+0.14, chimZ, 0.12, 0.012, 12, true, true)
	// Chimney collar ring.
	mwgnAddCylinder(b.iron, chimX, chimBaseY+0.06, chimZ, chimX, chimBaseY+0.14, chimZ, 0.095, 0.085, 12, true, true)

	// Glowing curtained side windows on both sides.
	winY := deckTopY + lowerH + upperH*0.52
	winH := upperH * 0.54
	winW := math.Min(0.46, cabinL*0.20)
	for _, sign := range []float64{-1, 1} {
		wx := sign * (halfW + 0.015)
		for _, wz := range []float64{cabinZ - cabinHalfL*0.34, cabinZ + cabinHalfL*0.32} {
			// Window frame & sill.
			mwgnAddBox(b.accent, wx, winY, wz, 0.045, winH+0.08, winW+0.08)
			mwgnAddBox(b.canvas, wx+sign*0.025, winY-winH*0.5-0.04, wz, 0.06, 0.035, winW+0.12)
			// Warm emissive glowing window pane.
			mwgnAddBox(b.light, wx+sign*0.012, winY, wz, 0.025, winH-0.02, winW-0.02)
			// Parted curtains flanking the window.
			mwgnAddBox(b.canvas, wx+sign*0.028, winY+0.02, wz-winW*0.38, 0.022, winH*0.92, winW*0.24)
			mwgnAddBox(b.canvas, wx+sign*0.028, winY+0.02, wz+winW*0.38, 0.022, winH*0.92, winW*0.24)
			// Window mullion crossbars.
			mwgnAddBox(b.accent, wx+sign*0.026, winY, wz, 0.018, 0.024, winW)
			mwgnAddBox(b.accent, wx+sign*0.026, winY, wz, 0.018, winH, 0.024)
		}
	}

	// Rear paneled door + wooden entrance steps descending toward the ground.
	rearDoorZ := cabinZ - cabinHalfL - 0.02
	doorW := cfg.width * 0.44
	doorH := wallH * 0.88
	mwgnAddBox(b.accent, 0, deckTopY+doorH*0.5, rearDoorZ, doorW+0.08, doorH+0.06, 0.04)
	mwgnAddBox(b.wood, 0, deckTopY+doorH*0.5, rearDoorZ-0.015, doorW, doorH, 0.03)
	mwgnAddBox(b.light, 0, deckTopY+doorH*0.72, rearDoorZ-0.025, doorW*0.55, doorH*0.28, 0.02)
	mwgnAddSphere(b.iron, doorW*0.36, deckTopY+doorH*0.44, rearDoorZ-0.05, 0.025, 0.025, 0.025, 8, 6)

	// Three rear entrance steps with iron stringer brackets.
	stepCount := 3
	for i := 0; i < stepCount; i++ {
		frac := float64(i+1) / float64(stepCount+1)
		sy := deckTopY * (1.0 - frac*0.72)
		sz := rearDoorZ - 0.14 - float64(i)*0.18
		mwgnAddBox(b.wood, 0, sy, sz, doorW*1.05, 0.038, 0.18)
	}
	for _, sx := range []float64{-doorW * 0.52, doorW * 0.52} {
		mwgnAddCylinder(b.iron, sx, deckTopY, rearDoorZ-0.04, sx, deckTopY*0.26, rearDoorZ-0.54, 0.016, 0.016, 6, true, true)
	}

	// Front driver's bench porch under overhanging roof.
	porchZ := cabinZ + cabinHalfL + 0.18
	mwgnAddBox(b.wood, 0, deckTopY+0.34, porchZ, cfg.width*0.86, 0.05, 0.28)
	mwgnAddBox(b.accent, 0, deckTopY+0.16, porchZ+0.16, cfg.width*0.74, 0.28, 0.04)

	if cfg.cargo {
		// Twin hanging brass/iron porch lanterns at front corners.
		for _, sign := range []float64{-1, 1} {
			mwgnAddLantern(b.iron, b.light, sign*(halfW+0.08), eaveY-0.14, cabinZ+cabinHalfL+0.12, 0.95)
		}
		// Under-chassis wooden firewood/tool locker box.
		mwgnAddCrate(b.accent, b.wood, 0, bedBottomY-0.18, cabinZ-0.08, cfg.width*0.58, 0.28, 0.54, 0)
	}
}

// mwgnBuildPrisoner constructs the armored dark-oak medieval prisoner iron-cage wagon.
func mwgnBuildPrisoner(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets, bedBottomY float64) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	deckThick := 0.095
	deckTopY := bedBottomY + deckThick

	// Heavy armored dark-oak base deck with iron perimeter strapping.
	mwgnAddPlankedDeck(b.wood, 0, bedBottomY, 0, cfg.width, cfg.length, deckThick, 6, rng)
	mwgnAddBox(b.iron, 0, bedBottomY+deckThick*0.5, halfL+0.01, cfg.width+0.04, deckThick*0.85, 0.025)
	mwgnAddBox(b.iron, 0, bedBottomY+deckThick*0.5, -halfL-0.01, cfg.width+0.04, deckThick*0.85, 0.025)
	for _, sign := range []float64{-1, 1} {
		mwgnAddBox(b.iron, sign*(halfW+0.01), bedBottomY+deckThick*0.5, 0, 0.025, deckThick*0.85, cfg.length+0.02)
	}

	cageL := cfg.length * 0.78
	cageZ := -cfg.length * 0.08
	cageHalfL := cageL * 0.5
	cageH := math.Max(1.0, cfg.height-deckTopY-0.12)
	roofY := deckTopY + cageH

	// Solid armored front bulkhead separating driver from prisoners.
	frontWallZ := cageZ + cageHalfL
	mwgnAddBox(b.wood, 0, deckTopY+cageH*0.5, frontWallZ, cfg.width, cageH, 0.08)
	// Iron reinforcement bands across front bulkhead.
	for _, frac := range []float64{0.2, 0.5, 0.85} {
		mwgnAddBox(b.iron, 0, deckTopY+cageH*frac, frontWallZ+0.042, cfg.width+0.02, 0.055, 0.02)
	}
	// Driver's bench in front of armored bulkhead.
	seatZ := frontWallZ + 0.24
	mwgnAddBox(b.accent, 0, deckTopY+0.42, seatZ, cfg.width*0.92, 0.05, 0.30)
	mwgnAddBox(b.wood, 0, deckTopY+0.20, halfL-0.06, cfg.width*0.84, 0.36, 0.05)

	// Heavy oak roof slab with forged iron strapping.
	roofThick := 0.10
	mwgnAddBox(b.wood, 0, roofY+roofThick*0.5, cageZ+0.06, cfg.width+0.12, roofThick, cageL+0.22)
	for i := 0; i < cfg.hoops; i++ {
		t := float64(i) / float64(cfg.hoops-1)
		z := cageZ - cageHalfL + t*cageL
		mwgnAddBox(b.iron, 0, roofY+roofThick+0.012, z, cfg.width+0.16, 0.026, 0.065)
	}

	// Four heavy corner iron pillars.
	for _, sx := range []float64{-halfW + 0.04, halfW - 0.04} {
		for _, sz := range []float64{cageZ - cageHalfL + 0.04, frontWallZ - 0.04} {
			mwgnAddBox(b.iron, sx, deckTopY+cageH*0.5, sz, 0.075, cageH, 0.075)
		}
	}

	// Vertical forged-iron barred cage walls along both sides + horizontal crossbars.
	barCount := cfg.hoops*2 + 2
	barR := 0.019
	for _, sign := range []float64{-1, 1} {
		bx := sign * (halfW - 0.04)
		for i := 1; i < barCount; i++ {
			t := float64(i) / float64(barCount)
			z := (cageZ - cageHalfL + 0.06) + t*(cageL-0.12)
			mwgnAddCylinder(b.iron, bx, deckTopY, z, bx, roofY, z, barR, barR, 8, true, true)
		}
		// Horizontal iron reinforcement crossbars.
		for _, frac := range []float64{0.33, 0.67} {
			mwgnAddBox(b.iron, bx, deckTopY+cageH*frac, cageZ, 0.048, 0.042, cageL)
		}
	}

	// Padlocked rear iron-barred gate.
	rearGateZ := cageZ - cageHalfL + 0.04
	rearBars := 7
	for i := 1; i < rearBars; i++ {
		t := float64(i) / float64(rearBars)
		x := (-halfW + 0.08) + t*(cfg.width-0.16)
		mwgnAddCylinder(b.iron, x, deckTopY+0.04, rearGateZ, x, roofY-0.04, rearGateZ, barR, barR, 8, true, true)
	}
	// Gate frame rails & heavy iron hinges on left side.
	mwgnAddBox(b.iron, 0, deckTopY+0.06, rearGateZ, cfg.width-0.10, 0.055, 0.045)
	mwgnAddBox(b.iron, 0, roofY-0.06, rearGateZ, cfg.width-0.10, 0.055, 0.045)
	mwgnAddBox(b.iron, 0, deckTopY+cageH*0.5, rearGateZ, cfg.width-0.10, 0.055, 0.045)
	for _, frac := range []float64{0.25, 0.75} {
		mwgnAddBox(b.iron, -halfW+0.06, deckTopY+cageH*frac, rearGateZ-0.03, 0.14, 0.065, 0.045)
	}
	// Oversized forged padlock & hasp on right side of rear gate.
	lockX := halfW - 0.12
	lockY := deckTopY + cageH*0.5
	lockZ := rearGateZ - 0.05
	mwgnAddBox(b.iron, lockX, lockY, rearGateZ-0.025, 0.18, 0.055, 0.025)
	mwgnAddBox(b.iron, lockX, lockY-0.09, lockZ, 0.11, 0.13, 0.055)
	mwgnAddTorus(b.iron, lockX, lockY-0.01, lockZ, 0.04, 0.012, 10, 6, 2)
	mwgnAddBox(b.accent, lockX, lockY-0.09, lockZ-0.03, 0.022, 0.045, 0.01)

	if cfg.cargo {
		// Interior wooden prisoner bench along both sides.
		for _, sign := range []float64{-1, 1} {
			mwgnAddBox(b.accent, sign*(halfW-0.22), deckTopY+0.36, cageZ, 0.24, 0.04, cageL*0.80)
		}
		// Hanging forged-iron chains draped on exterior sides.
		for _, sign := range []float64{-1, 1} {
			cx := sign * (halfW + 0.02)
			for i := 0; i < 6; i++ {
				t := float64(i) / 5.0
				cz := cageZ - 0.35 + t*0.70
				cy := deckTopY + cageH*0.64 - math.Sin(t*math.Pi)*0.22
				axis := i % 2
				mwgnAddTorus(b.iron, cx, cy, cz, 0.038, 0.011, 10, 6, axis)
			}
		}
		// Guard lantern hanging on front bulkhead beside driver.
		mwgnAddLantern(b.iron, b.light, halfW+0.08, roofY-0.18, frontWallZ+0.12, 1.0)
	}
}

// mwgnBuildPeddler constructs the eccentric fantasy alchemist/apothecary peddler wagon.
func mwgnBuildPeddler(cfg mwgnNormalizedOpts, rng *mwgnRNG, b *mwgnBuckets, bedBottomY float64) {
	halfW := cfg.width * 0.5
	deckThick := 0.07
	deckTopY := bedBottomY + deckThick

	mwgnAddPlankedDeck(b.wood, 0, bedBottomY, 0, cfg.width*0.96, cfg.length, deckThick, 7, rng)

	cabinL := cfg.length * 0.80
	cabinZ := -cfg.length * 0.06
	cabinHalfL := cabinL * 0.5
	wallH := math.Max(0.85, (cfg.height-deckTopY)*0.56)
	eaveY := deckTopY + wallH
	ridgeY := cfg.height - 0.08

	// Timber-framed apothecary cabin body.
	mwgnAddBox(b.accent, 0, deckTopY+wallH*0.5, cabinZ, cfg.width*0.92, wallH, cabinL)
	// Exterior dark timber framing posts and beams.
	for _, sx := range []float64{-halfW * 0.94, halfW * 0.94} {
		mwgnAddBox(b.wood, sx, deckTopY+0.05, cabinZ, 0.06, 0.08, cabinL+0.04)
		mwgnAddBox(b.wood, sx, eaveY-0.04, cabinZ, 0.06, 0.08, cabinL+0.04)
		for i := 0; i < cfg.hoops; i++ {
			t := float64(i) / float64(cfg.hoops-1)
			z := cabinZ - cabinHalfL + t*cabinL
			mwgnAddBox(b.wood, sx, deckTopY+wallH*0.5, z, 0.065, wallH, 0.065)
		}
	}

	// Steep pitched cottage roof with overhanging eaves and ridge beam.
	roofOver := 0.20
	roofL := cabinL + roofOver*2.0
	roofRun := halfW + 0.18
	roofRise := math.Max(0.25, ridgeY-eaveY)
	slopeLen := math.Hypot(roofRun, roofRise)
	slopeAng := math.Atan2(roofRise, roofRun)
	for _, sign := range []float64{-1, 1} {
		mwgnAddRotBox(b.wood, sign*roofRun*0.5, eaveY+roofRise*0.5, cabinZ, slopeLen, 0.055, roofL, 0, 0, -sign*slopeAng)
	}
	// Ridge beam & decorative gable triangles.
	mwgnAddBox(b.accent, 0, ridgeY+0.02, cabinZ, 0.09, 0.09, roofL+0.08)
	mwgnAddGableTriangle(b.wood, cabinZ-cabinHalfL, halfW*0.94, eaveY, ridgeY, -1)
	mwgnAddGableTriangle(b.wood, cabinZ+cabinHalfL, halfW*0.94, eaveY, ridgeY, 1)

	// Crooked alchemical stovepipe chimney on the left roof slope.
	chimX := -halfW * 0.45
	chimZ := cabinZ - cabinHalfL*0.30
	mwgnAddCylinder(b.iron, chimX, eaveY+roofRise*0.45, chimZ, chimX-0.06, ridgeY+0.26, chimZ-0.04, 0.052, 0.045, 10, true, true)
	mwgnAddCylinder(b.iron, chimX-0.06, ridgeY+0.26, chimZ-0.04, chimX+0.02, ridgeY+0.44, chimZ-0.02, 0.045, 0.068, 10, true, true)

	// Fold-out side display counter and tiered apothecary shelves on right side (+X).
	counterW := 0.42
	counterY := deckTopY + wallH*0.48
	counterX := halfW*0.92 + counterW*0.5
	mwgnAddBox(b.wood, counterX, counterY, cabinZ, counterW, 0.045, cabinL*0.86)
	// Angled wooden support struts under fold-out counter.
	for _, sz := range []float64{cabinZ - cabinHalfL*0.65, cabinZ + cabinHalfL*0.65} {
		mwgnAddCylinder(b.wood, halfW*0.92, deckTopY+0.12, sz, counterX+counterW*0.35, counterY-0.02, sz, 0.024, 0.024, 8, true, true)
	}
	// Upper apothecary display shelf.
	shelfX := halfW*0.92 + 0.14
	shelfY := deckTopY + wallH*0.74
	mwgnAddBox(b.accent, shelfX, shelfY, cabinZ, 0.24, 0.035, cabinL*0.82)

	// Striped sloped canvas awning projecting over the right-side display counter.
	awningRun := 0.78
	awningDrop := 0.26
	awningLen := cabinL * 0.94
	awningAng := math.Atan2(awningDrop, awningRun)
	awningSlope := math.Hypot(awningRun, awningDrop)
	stripes := cfg.hoops*2 + 1
	stripeZ := awningLen / float64(stripes)
	for i := 0; i < stripes; i++ {
		z := (cabinZ - awningLen*0.5) + (float64(i)+0.5)*stripeZ
		target := b.canvas
		if i%2 == 1 {
			target = b.accent
		}
		mwgnAddRotBox(target, halfW*0.92+awningRun*0.5, eaveY-awningDrop*0.5, z, awningSlope, 0.024, stripeZ*0.98, 0, 0, -awningAng)
	}
	// Front & rear awning support poles.
	for _, sz := range []float64{cabinZ - awningLen*0.46, cabinZ + awningLen*0.46} {
		mwgnAddCylinder(b.wood, counterX+counterW*0.38, counterY, sz, halfW*0.92+awningRun*0.94, eaveY-awningDrop, sz, 0.020, 0.018, 8, true, true)
	}

	// Front driver's seat.
	seatZ := cabinZ + cabinHalfL + 0.24
	mwgnAddBox(b.wood, 0, deckTopY+0.38, seatZ, cfg.width*0.86, 0.048, 0.28)

	if cfg.cargo {
		// Glowing potion bottles lined up on the fold-out counter & upper shelf.
		bottleCount := 5
		for i := 0; i < bottleCount; i++ {
			t := (float64(i) + 0.5) / float64(bottleCount)
			bz := (cabinZ - cabinL*0.38) + t*(cabinL*0.76) + (rng.Float64()-0.5)*0.04
			bx := counterX + (rng.Float64()-0.5)*0.10
			// Bulbous glowing potion flask + cork stopper.
			mwgnAddSphere(b.light, bx, counterY+0.09, bz, 0.055, 0.065, 0.055, 10, 8)
			mwgnAddCylinder(b.wood, bx, counterY+0.15, bz, bx, counterY+0.20, bz, 0.020, 0.024, 8, true, true)
			// Smaller vial on upper shelf.
			mwgnAddSphere(b.light, shelfX+0.02, shelfY+0.065, bz*0.94, 0.040, 0.052, 0.040, 8, 6)
		}

		// Hanging glowing potion lanterns along the outer awning eave.
		eaveOuterX := halfW*0.92 + awningRun*0.94
		eaveOuterY := eaveY - awningDrop
		for i := 0; i < 3; i++ {
			t := (float64(i) + 0.5) / 3.0
			lz := (cabinZ - awningLen*0.40) + t*(awningLen*0.80)
			mwgnAddLantern(b.iron, b.light, eaveOuterX, eaveOuterY-0.16, lz, 0.90)
		}

		// Stacked herb crate and rolled cloth bundle on rear luggage rack.
		rearZ := cabinZ - cabinHalfL - 0.24
		mwgnAddBox(b.wood, 0, deckTopY+0.02, rearZ, cfg.width*0.80, 0.04, 0.36)
		mwgnAddCrate(b.wood, b.accent, -halfW*0.24, deckTopY+0.22, rearZ, 0.38, 0.36, 0.32, 0.05)
		mwgnAddCylinder(b.canvas, halfW*0.04, deckTopY+0.14, rearZ, halfW*0.36, deckTopY+0.14, rearZ, 0.10, 0.10, 10, true, true)
	}
}

// --- Shared high-level prop builders ---

func mwgnAddWheel(wood, iron *mwgnSubmesh, cx, cy, cz, outerR, rimWidth float64, spokes, segs int, phase float64) {
	tireThick := math.Max(0.016, outerR*0.032)
	felloeOuterR := outerR - tireThick
	felloeInnerR := felloeOuterR - math.Max(0.045, outerR*0.11)
	hubR := math.Max(0.075, outerR*0.16)
	hubHalfW := rimWidth * 1.15

	// Forged iron outer tire band (grounded at Y = cy - outerR = 0).
	mwgnAddAnnulusX(iron, cx, cy, cz, felloeOuterR, outerR, rimWidth*0.50, segs)
	// Wooden felloe rim inside the iron tire.
	mwgnAddAnnulusX(wood, cx, cy, cz, felloeInnerR, felloeOuterR+0.002, rimWidth*0.48, segs)

	// Wooden wheel hub + forged iron hub bands + end cap.
	mwgnAddCylinder(wood, cx-hubHalfW, cy, cz, cx+hubHalfW, cy, cz, hubR*0.82, hubR*0.82, segs, true, true)
	mwgnAddCylinder(wood, cx-hubHalfW*0.45, cy, cz, cx+hubHalfW*0.45, cy, cz, hubR, hubR, segs, false, false)
	mwgnAddCylinder(iron, cx-hubHalfW*0.82, cy, cz, cx-hubHalfW*0.64, cy, cz, hubR*0.92, hubR*0.92, segs, false, false)
	mwgnAddCylinder(iron, cx+hubHalfW*0.64, cy, cz, cx+hubHalfW*0.82, cy, cz, hubR*0.92, hubR*0.92, segs, false, false)
	outSign := 1.0
	if cx < 0 {
		outSign = -1.0
	}
	mwgnAddCylinder(iron, cx+outSign*hubHalfW, cy, cz, cx+outSign*(hubHalfW+0.035), cy, cz, hubR*0.46, hubR*0.36, 10, true, true)

	// Radial wooden spokes connecting hub to inner felloe rim.
	spokeR0 := math.Max(0.018, outerR*0.034)
	spokeR1 := spokeR0 * 0.78
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(spokes)
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		y0 := cy + dy*(hubR*0.80)
		z0 := cz + dz*(hubR*0.80)
		y1 := cy + dy*(felloeInnerR+0.01)
		z1 := cz + dz*(felloeInnerR+0.01)
		mwgnAddCylinder(wood, cx, y0, z0, cx, y1, z1, spokeR0, spokeR1, 6, false, false)
	}
}

func mwgnAddPlankedDeck(m *mwgnSubmesh, cx, bottomY, cz, width, length, thick float64, planks int, rng *mwgnRNG) {
	if planks < 2 {
		planks = 2
	}
	gap := 0.008
	plankW := (width - gap*float64(planks-1)) / float64(planks)
	for i := 0; i < planks; i++ {
		x := cx - width*0.5 + plankW*0.5 + float64(i)*(plankW+gap)
		jitterY := (rng.Float64() - 0.5) * 0.003
		mwgnAddBox(m, x, bottomY+thick*0.5+jitterY, cz, plankW, thick, length)
	}
}

func mwgnAddBarrel(wood, iron *mwgnSubmesh, cx, cy, cz, radius, height float64, axis, segs int) {
	// Axis: 1 = Y (upright), 2 = Z (horizontal along Z).
	rings := 5
	for i := 0; i < rings; i++ {
		t0 := float64(i) / float64(rings)
		t1 := float64(i+1) / float64(rings)
		r0 := radius * (0.82 + 0.18*math.Sin(t0*math.Pi))
		r1 := radius * (0.82 + 0.18*math.Sin(t1*math.Pi))
		d0 := (t0 - 0.5) * height
		d1 := (t1 - 0.5) * height
		cap0 := i == 0
		cap1 := i == rings-1
		if axis == 1 {
			mwgnAddCylinder(wood, cx, cy+d0, cz, cx, cy+d1, cz, r0, r1, segs, cap0, cap1)
		} else {
			mwgnAddCylinder(wood, cx, cy, cz+d0, cx, cy, cz+d1, r0, r1, segs, cap0, cap1)
		}
	}
	// Two forged-iron barrel hoops.
	for _, frac := range []float64{0.22, 0.78} {
		r := radius*(0.82+0.18*math.Sin(frac*math.Pi)) + 0.008
		d := (frac - 0.5) * height
		if axis == 1 {
			mwgnAddCylinder(iron, cx, cy+d-0.018, cz, cx, cy+d+0.018, cz, r, r, segs, false, false)
		} else {
			mwgnAddCylinder(iron, cx, cy, cz+d-0.018, cx, cy, cz+d+0.018, r, r, segs, false, false)
		}
	}
}

func mwgnAddCrate(wood, accent *mwgnSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	mwgnAddRotBox(wood, cx, cy, cz, sx*0.92, sy*0.92, sz*0.92, 0, yaw, 0)
	// Frame rails on top and bottom edges.
	mwgnAddRotBox(accent, cx, cy+sy*0.46, cz, sx, sy*0.08, sz, 0, yaw, 0)
	mwgnAddRotBox(accent, cx, cy-sy*0.46, cz, sx, sy*0.08, sz, 0, yaw, 0)
}

func mwgnAddLantern(iron, light *mwgnSubmesh, x, y, z, scale float64) {
	r := 0.065 * scale
	h := 0.15 * scale
	// Iron cap, base, hanging hook, and 4 corner cage struts.
	mwgnAddCylinder(iron, x, y+h*0.5, z, x, y+h*0.5+0.06*scale, z, r*1.25, r*0.35, 8, true, true)
	mwgnAddCylinder(iron, x, y-h*0.5-0.025*scale, z, x, y-h*0.5, z, r*1.1, r*1.15, 8, true, true)
	mwgnAddTorus(iron, x, y+h*0.5+0.085*scale, z, 0.026*scale, 0.007*scale, 10, 6, 2)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := x + math.Cos(ang)*r*0.96
		pz := z + math.Sin(ang)*r*0.96
		mwgnAddCylinder(iron, px, y-h*0.5, pz, px, y+h*0.5, pz, 0.008*scale, 0.008*scale, 6, false, false)
	}
	// Warm glowing emissive lantern glass core.
	mwgnAddCylinder(light, x, y-h*0.46, z, x, y+h*0.46, z, r*0.78, r*0.84, 8, true, true)
}

// mwgnAddHoopArch builds a bentwood semicircular/elliptical arch hoop in the XY plane at z.
func mwgnAddHoopArch(m *mwgnSubmesh, z, halfW, baseY, peakY, tubeR float64, archSegs, tubeSegs int) {
	rise := math.Max(0.1, peakY-baseY)
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		x0 := math.Cos(a0) * halfW
		y0 := baseY + math.Sin(a0)*rise
		x1 := math.Cos(a1) * halfW
		y1 := baseY + math.Sin(a1)*rise
		mwgnAddCylinder(m, x0, y0, z, x1, y1, z, tubeR, tubeR, tubeSegs, i == 0, i == archSegs-1)
	}
}

// mwgnAddCanopyLoft lofts a thickened canopy shell over the given hoop profiles with optional catenary sag between hoops.
func mwgnAddCanopyLoft(m *mwgnSubmesh, zs, halfWs, baseYs, peakYs []float64, archSegs int, thickness, sag float64) {
	if len(zs) < 2 {
		return
	}
	subSteps := 3
	if sag <= 0 {
		subSteps = 1
	}

	type mwgnProfile struct {
		z, hw, by, py float64
	}
	var profs []mwgnProfile
	for i := 0; i < len(zs)-1; i++ {
		for s := 0; s < subSteps; s++ {
			t := float64(s) / float64(subSteps)
			dip := math.Sin(t*math.Pi) * sag
			profs = append(profs, mwgnProfile{
				z:  zs[i] + (zs[i+1]-zs[i])*t,
				hw: halfWs[i] + (halfWs[i+1]-halfWs[i])*t - dip*0.35,
				by: baseYs[i] + (baseYs[i+1]-baseYs[i])*t,
				py: peakYs[i] + (peakYs[i+1]-peakYs[i])*t - dip,
			})
		}
	}
	last := len(zs) - 1
	profs = append(profs, mwgnProfile{z: zs[last], hw: halfWs[last], by: baseYs[last], py: peakYs[last]})

	cols := archSegs + 1
	rows := len(profs)
	outerIdx := make([]uint32, rows*cols)
	innerIdx := make([]uint32, rows*cols)

	for r, p := range profs {
		rise := math.Max(0.1, p.py-p.by)
		v := float64(r) / float64(rows-1)
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(archSegs)
			ang := math.Pi * (1.0 - u) // left (-X) to right (+X)
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := ca * p.hw
			py := p.by + sa*rise
			// Outward normal for ellipse (ca/hw, sa/rise, 0).
			nx, ny, nz := mwgnNormalize3(ca/p.hw, sa/rise, 0)
			outerIdx[r*cols+c] = m.AddVertex(px+nx*thickness*0.5, py+ny*thickness*0.5, p.z, nx, ny, nz, u, v)
			innerIdx[r*cols+c] = m.AddVertex(px-nx*thickness*0.5, py-ny*thickness*0.5, p.z, -nx, -ny, -nz, u, v)
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < archSegs; c++ {
			a := outerIdx[r*cols+c]
			b := outerIdx[(r+1)*cols+c]
			d := outerIdx[(r+1)*cols+(c+1)]
			e := outerIdx[r*cols+(c+1)]
			m.AddTri(a, b, d)
			m.AddTri(a, d, e)

			ia := innerIdx[r*cols+c]
			ib := innerIdx[(r+1)*cols+c]
			id := innerIdx[(r+1)*cols+(c+1)]
			ie := innerIdx[r*cols+(c+1)]
			m.AddTri(ia, id, ib)
			m.AddTri(ia, ie, id)
		}
	}
}

// mwgnAddCanopyEndFlap builds a gathered canvas end-skirt with an open central oval at the front or rear hoop.
func mwgnAddCanopyEndFlap(m *mwgnSubmesh, z, halfW, baseY, peakY, zDir float64, archSegs int, openFrac float64) {
	rise := math.Max(0.1, peakY-baseY)
	cx := 0.0
	cy := baseY + rise*0.42
	for i := 0; i < archSegs; i++ {
		u0 := float64(i) / float64(archSegs)
		u1 := float64(i+1) / float64(archSegs)
		a0 := math.Pi * (1.0 - u0)
		a1 := math.Pi * (1.0 - u1)

		ox0, oy0 := math.Cos(a0)*halfW, baseY+math.Sin(a0)*rise
		ox1, oy1 := math.Cos(a1)*halfW, baseY+math.Sin(a1)*rise
		ix0, iy0 := cx+(ox0-cx)*openFrac, cy+(oy0-cy)*openFrac
		ix1, iy1 := cx+(ox1-cx)*openFrac, cy+(oy1-cy)*openFrac

		zOut := z + zDir*0.008
		zIn := z - zDir*0.008
		if zDir < 0 {
			m.AddFlatQuad(ox0, oy0, zOut, ox1, oy1, zOut, ix1, iy1, zOut, ix0, iy0, zOut)
			m.AddFlatQuad(ox1, oy1, zIn, ox0, oy0, zIn, ix0, iy0, zIn, ix1, iy1, zIn)
		} else {
			m.AddFlatQuad(ox1, oy1, zOut, ox0, oy0, zOut, ix0, iy0, zOut, ix1, iy1, zOut)
			m.AddFlatQuad(ox0, oy0, zIn, ox1, oy1, zIn, ix1, iy1, zIn, ix0, iy0, zIn)
		}
	}
}

// mwgnAddArchGable closes the arched lunette gable of a barrel-vault roof.
func mwgnAddArchGable(m *mwgnSubmesh, z, halfW, baseY, peakY, zDir float64, archSegs int) {
	rise := math.Max(0.1, peakY-baseY)
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * (1.0 - float64(i)/float64(archSegs))
		a1 := math.Pi * (1.0 - float64(i+1)/float64(archSegs))
		x0, y0 := math.Cos(a0)*halfW, baseY+math.Sin(a0)*rise
		x1, y1 := math.Cos(a1)*halfW, baseY+math.Sin(a1)*rise
		if zDir > 0 {
			m.AddFlatTri(0, baseY, z, x1, y1, z, x0, y0, z, 0.5, 0, 1, 1, 0, 1)
		} else {
			m.AddFlatTri(0, baseY, z, x0, y0, z, x1, y1, z, 0.5, 0, 0, 1, 1, 1)
		}
	}
}

// mwgnAddGableTriangle closes a pitched triangular roof gable.
func mwgnAddGableTriangle(m *mwgnSubmesh, z, halfW, baseY, ridgeY, zDir float64) {
	if zDir > 0 {
		m.AddFlatTri(-halfW, baseY, z, halfW, baseY, z, 0, ridgeY, z, 0, 0, 1, 0, 0.5, 1)
	} else {
		m.AddFlatTri(halfW, baseY, z, -halfW, baseY, z, 0, ridgeY, z, 1, 0, 0, 0, 0.5, 1)
	}
}

// --- Low-level geometry primitives ---

type mwgnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwgnSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwgnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwgnSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwgnSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mwgnTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mwgnSubmesh) AddFlatQuad(ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64) {
	nx, ny, nz := mwgnTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, 1, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, 1, 1)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func mwgnAddBox(m *mwgnSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mwgnAddRotBox(m, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mwgnAddRotBox(m *mwgnSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]face{
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := mwgnRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mwgnRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			idx[i] = m.AddVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}
}

func mwgnAddCylinder(m *mwgnSubmesh, ax, ay, az, bx, by, bz, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Build orthonormal basis (vx, vy, vz) and (wx, wy, wz) perpendicular to axis u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	vx, vy, vz := mwgnNormalize3(uy*refZ-uz*refY, uz*refX-ux*refZ, ux*refY-uy*refX)
	wx, wy, wz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := vx*ca + wx*sa
		ry := vy*ca + wy*sa
		rz := vz*ca + wz*sa
		nx, ny, nz := mwgnNormalize3(rx+ux*slope, ry+uy*slope, rz+uz*slope)
		ring0[i] = m.AddVertex(ax+rx*r0, ay+ry*r0, az+rz*r0, nx, ny, nz, u, 0)
		ring1[i] = m.AddVertex(bx+rx*r1, by+ry*r1, bz+rz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.AddVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := vx*ca + wx*sa
			ry := vy*ca + wy*sa
			rz := vz*ca + wz*sa
			capRing[i] = m.AddVertex(ax+rx*r0, ay+ry*r0, az+rz*r0, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.AddVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := vx*ca + wx*sa
			ry := vy*ca + wy*sa
			rz := vz*ca + wz*sa
			capRing[i] = m.AddVertex(bx+rx*r1, by+ry*r1, bz+rz*r1, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mwgnAddAnnulusX builds a solid ring (wheel felloe or iron tire) centered at (cx,cy,cz) with axle along X.
func mwgnAddAnnulusX(m *mwgnSubmesh, cx, cy, cz, innerR, outerR, halfW float64, segs int) {
	xL, xR := cx-halfW, cx+halfW
	outL := make([]uint32, segs+1)
	outR := make([]uint32, segs+1)
	inL := make([]uint32, segs+1)
	inR := make([]uint32, segs+1)
	sideLO := make([]uint32, segs+1)
	sideLI := make([]uint32, segs+1)
	sideRO := make([]uint32, segs+1)
	sideRI := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		oy, oz := cy+ca*outerR, cz+sa*outerR
		iy, iz := cy+ca*innerR, cz+sa*innerR

		outL[i] = m.AddVertex(xL, oy, oz, 0, ca, sa, u, 0)
		outR[i] = m.AddVertex(xR, oy, oz, 0, ca, sa, u, 1)
		inL[i] = m.AddVertex(xL, iy, iz, 0, -ca, -sa, u, 0)
		inR[i] = m.AddVertex(xR, iy, iz, 0, -ca, -sa, u, 1)

		sideLO[i] = m.AddVertex(xL, oy, oz, -1, 0, 0, u, 1)
		sideLI[i] = m.AddVertex(xL, iy, iz, -1, 0, 0, u, 0)
		sideRO[i] = m.AddVertex(xR, oy, oz, 1, 0, 0, u, 1)
		sideRI[i] = m.AddVertex(xR, iy, iz, 1, 0, 0, u, 0)
	}
	for i := 0; i < segs; i++ {
		// Outer cylinder face (+radial).
		m.AddTri(outL[i], outR[i+1], outR[i])
		m.AddTri(outL[i], outL[i+1], outR[i+1])
		// Inner cylinder face (-radial).
		m.AddTri(inL[i], inR[i], inR[i+1])
		m.AddTri(inL[i], inR[i+1], inL[i+1])
		// Left (-X) face.
		m.AddTri(sideLI[i], sideLO[i+1], sideLO[i])
		m.AddTri(sideLI[i], sideLI[i+1], sideLO[i+1])
		// Right (+X) face.
		m.AddTri(sideRI[i], sideRO[i], sideRO[i+1])
		m.AddTri(sideRI[i], sideRO[i+1], sideRI[i+1])
	}
}

func mwgnAddSphere(m *mwgnSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	cols := segs + 1
	idx := make([]uint32, (rings+1)*cols)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			nx, ny, nz := mwgnNormalize3(dx/rx, dy/ry, dz/rz)
			idx[r*cols+s] = m.AddVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := idx[r*cols+s]
			b := idx[(r+1)*cols+s]
			c := idx[(r+1)*cols+(s+1)]
			d := idx[r*cols+(s+1)]
			if r > 0 {
				m.AddTri(a, c, b)
			}
			if r < rings-1 {
				m.AddTri(a, d, c)
			}
		}
	}
}

// mwgnAddTorus builds a torus centered at (cx,cy,cz). axis: 0=X, 1=Y, 2=Z.
func mwgnAddTorus(m *mwgnSubmesh, cx, cy, cz, majorR, minorR float64, segU, segV, axis int) {
	cols := segV + 1
	idx := make([]uint32, (segU+1)*cols)
	for i := 0; i <= segU; i++ {
		u := float64(i) / float64(segU)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= segV; j++ {
			v := float64(j) / float64(segV)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st
			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // torus normal along X
				px, py, pz = ly, lx, lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // torus normal along Z
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default: // torus normal along Y
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			idx[i*cols+j] = m.AddVertex(cx+px, cy+py, cz+pz, rnx, rny, rnz, u, v)
		}
	}
	for i := 0; i < segU; i++ {
		for j := 0; j < segV; j++ {
			a := idx[i*cols+j]
			b := idx[(i+1)*cols+j]
			c := idx[(i+1)*cols+(j+1)]
			d := idx[i*cols+(j+1)]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// --- Math, RNG, color, and atomic file helpers ---

func mwgnRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mwgnTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mwgnNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mwgnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mwgnRNG struct {
	state uint64
}

func mwgnNewRNG(seed int64) *mwgnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwgnRNG{state: s}
}

func (r *mwgnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwgnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mwgnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwgnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwgnCleanZero(v[0]), mwgnCleanZero(v[1]), mwgnCleanZero(v[2])}
}

func mwgnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwgnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mwgnSRGBToLinear(float64(r) / 255.0),
		mwgnSRGBToLinear(float64(g) / 255.0),
		mwgnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwgnSRGBToLinear(c float64) float64 {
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

func mwgnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwagon-*.tmp")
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
