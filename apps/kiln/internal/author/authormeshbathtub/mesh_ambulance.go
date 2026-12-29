package authormeshbathtub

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
	mambDefaultPreset      = "box"
	mambDefaultLength      = 6.8
	mambDefaultWidth       = 2.4
	mambDefaultHeight      = 2.9
	mambDefaultDoorOpen    = 0.0
	mambDefaultWheelRadius = 0.44
	mambDefaultSegments    = 20
	mambDefaultSeed        = int64(1)

	mambMinSegments = 8
	mambMaxSegments = 64
)

// MeshAmbulanceOptions configures BuildMeshAmbulance and WriteMeshAmbulanceGLB.
type MeshAmbulanceOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	DoorOpen    float64
	WheelRadius float64
	Segments    int
	Seed        int64
	PaintColor  string
	StripeColor string
	CrossColor  string
	TireColor   string
	LightColor  string
}

// DefaultMeshAmbulanceOptions returns the default procedural ambulance generator options.
func DefaultMeshAmbulanceOptions() MeshAmbulanceOptions {
	return MeshAmbulanceOptions{
		Preset:      mambDefaultPreset,
		Length:      mambDefaultLength,
		Width:       mambDefaultWidth,
		Height:      mambDefaultHeight,
		DoorOpen:    mambDefaultDoorOpen,
		WheelRadius: mambDefaultWheelRadius,
		Segments:    mambDefaultSegments,
		Seed:        mambDefaultSeed,
	}
}

// MeshAmbulanceReport summarizes a BuildMeshAmbulance or WriteMeshAmbulanceGLB run.
type MeshAmbulanceReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	DoorOpen    float64    `json:"doorOpen"`
	WheelRadius float64    `json:"wheelRadius"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mambPresetPalette struct {
	paintHex      string
	stripeHex     string
	crossHex      string
	tireHex       string
	chromeHex     string
	glassHex      string
	lightHex      string
	whiteLightHex string
	paintRough    float32
	paintMetal    float32
	stripeRough   float32
	stripeMetal   float32
	crossRough    float32
	crossMetal    float32
	crossEmissive float32
	lightEmissive float32
}

func mambPaletteForPreset(preset string) mambPresetPalette {
	switch preset {
	case "van":
		return mambPresetPalette{
			paintHex:      "#e8dc2a",
			stripeHex:     "#199e44",
			crossHex:      "#15853a",
			tireHex:       "#1e2024",
			chromeHex:     "#c8cfd6",
			glassHex:      "#14202b",
			lightHex:      "#1a66ff",
			whiteLightHex: "#f5f8ff",
			paintRough:    0.26,
			paintMetal:    0.12,
			stripeRough:   0.30,
			stripeMetal:   0.10,
			crossRough:    0.28,
			crossMetal:    0.12,
			crossEmissive: 0.0,
			lightEmissive: 2.6,
		}
	case "military":
		return mambPresetPalette{
			paintHex:      "#4b563c",
			stripeHex:     "#e6e8e3",
			crossHex:      "#b8201c",
			tireHex:       "#1c1d1a",
			chromeHex:     "#4c504a",
			glassHex:      "#161f22",
			lightHex:      "#e0301e",
			whiteLightHex: "#f0e8c8",
			paintRough:    0.68,
			paintMetal:    0.18,
			stripeRough:   0.54,
			stripeMetal:   0.06,
			crossRough:    0.48,
			crossMetal:    0.08,
			crossEmissive: 0.0,
			lightEmissive: 2.0,
		}
	case "vintage":
		return mambPresetPalette{
			paintHex:      "#ede9dd",
			stripeHex:     "#b5221e",
			crossHex:      "#c4231d",
			tireHex:       "#1b1c1f",
			chromeHex:     "#dde3ea",
			glassHex:      "#172630",
			lightHex:      "#ff221a",
			whiteLightHex: "#fff2cc",
			paintRough:    0.22,
			paintMetal:    0.16,
			stripeRough:   0.26,
			stripeMetal:   0.14,
			crossRough:    0.26,
			crossMetal:    0.12,
			crossEmissive: 0.0,
			lightEmissive: 2.5,
		}
	case "cyberpunk":
		return mambPresetPalette{
			paintHex:      "#d4dae2",
			stripeHex:     "#242b36",
			crossHex:      "#ff1f38",
			tireHex:       "#181d24",
			chromeHex:     "#7b8796",
			glassHex:      "#0c1724",
			lightHex:      "#ff2442",
			whiteLightHex: "#d8f6ff",
			paintRough:    0.34,
			paintMetal:    0.58,
			stripeRough:   0.40,
			stripeMetal:   0.62,
			crossRough:    0.18,
			crossMetal:    0.20,
			crossEmissive: 2.2,
			lightEmissive: 3.2,
		}
	default: // "box"
		return mambPresetPalette{
			paintHex:      "#f2f4f7",
			stripeHex:     "#cc1f26",
			crossHex:      "#d61a24",
			tireHex:       "#1d1f23",
			chromeHex:     "#d2d8df",
			glassHex:      "#14212c",
			lightHex:      "#ff2424",
			whiteLightHex: "#f6f9ff",
			paintRough:    0.24,
			paintMetal:    0.12,
			stripeRough:   0.28,
			stripeMetal:   0.10,
			crossRough:    0.26,
			crossMetal:    0.10,
			crossEmissive: 0.0,
			lightEmissive: 2.8,
		}
	}
}

type mambNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	doorOpen    float64
	wheelRadius float64
	segments    int
	seed        int64
	paintColor  [3]float64
	stripeColor [3]float64
	crossColor  [3]float64
	tireColor   [3]float64
	chromeColor [3]float64
	glassColor  [3]float64
	lightColor  [3]float64
	whiteColor  [3]float64
	palette     mambPresetPalette
}

func mambNormalizeOptions(opts MeshAmbulanceOptions) (mambNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mambDefaultPreset
	}
	switch preset {
	case "box", "van", "military", "vintage", "cyberpunk":
	default:
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: unsupported preset %q (want box, van, military, vintage, or cyberpunk)", opts.Preset)
	}

	if !mambIsFinite(opts.Length) || opts.Length <= 0 {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: length must be finite and > 0, got %v", opts.Length)
	}
	if !mambIsFinite(opts.Width) || opts.Width <= 0 {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: width must be finite and > 0, got %v", opts.Width)
	}
	if !mambIsFinite(opts.Height) || opts.Height <= 0 {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: height must be finite and > 0, got %v", opts.Height)
	}
	if !mambIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: door-open must be in [0, 1], got %v", opts.DoorOpen)
	}
	if !mambIsFinite(opts.WheelRadius) || opts.WheelRadius <= 0 {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if opts.Segments < mambMinSegments || opts.Segments > mambMaxSegments {
		return mambNormalizedOpts{}, fmt.Errorf("gen mesh ambulance: segments must be in [%d, %d], got %d", mambMinSegments, mambMaxSegments, opts.Segments)
	}

	pal := mambPaletteForPreset(preset)
	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		col, err := mambParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return col, nil
	}

	paintCol, err := parseColor(opts.PaintColor, pal.paintHex, "paint-color")
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	stripeCol, err := parseColor(opts.StripeColor, pal.stripeHex, "stripe-color")
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	crossCol, err := parseColor(opts.CrossColor, pal.crossHex, "cross-color")
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	tireCol, err := parseColor(opts.TireColor, pal.tireHex, "tire-color")
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	lightCol, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	chromeCol, err := mambParseHexRGBLinear(pal.chromeHex)
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	glassCol, err := mambParseHexRGBLinear(pal.glassHex)
	if err != nil {
		return mambNormalizedOpts{}, err
	}
	whiteCol, err := mambParseHexRGBLinear(pal.whiteLightHex)
	if err != nil {
		return mambNormalizedOpts{}, err
	}

	return mambNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		doorOpen:    opts.DoorOpen,
		wheelRadius: opts.WheelRadius,
		segments:    opts.Segments,
		seed:        opts.Seed,
		paintColor:  paintCol,
		stripeColor: stripeCol,
		crossColor:  crossCol,
		tireColor:   tireCol,
		chromeColor: chromeCol,
		glassColor:  glassCol,
		lightColor:  lightCol,
		whiteColor:  whiteCol,
		palette:     pal,
	}, nil
}

type mambRig struct {
	paint      *mambSubmesh
	stripe     *mambSubmesh
	cross      *mambSubmesh
	tire       *mambSubmesh
	chrome     *mambSubmesh
	glass      *mambSubmesh
	lightRed   *mambSubmesh
	lightWhite *mambSubmesh
}

// BuildMeshAmbulance constructs a deterministic procedural multi-material emergency ambulance model.
func BuildMeshAmbulance(opts MeshAmbulanceOptions) (*scenemodel.Built, MeshAmbulanceReport, error) {
	cfg, err := mambNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAmbulanceReport{}, err
	}

	rig := &mambRig{
		paint:      &mambSubmesh{},
		stripe:     &mambSubmesh{},
		cross:      &mambSubmesh{},
		tire:       &mambSubmesh{},
		chrome:     &mambSubmesh{},
		glass:      &mambSubmesh{},
		lightRed:   &mambSubmesh{},
		lightWhite: &mambSubmesh{},
	}
	rng := mambNewRNG(cfg.seed)

	switch cfg.preset {
	case "box":
		mambBuildBox(cfg, rng, rig)
	case "van":
		mambBuildVan(cfg, rng, rig)
	case "military":
		mambBuildMilitary(cfg, rng, rig)
	case "vintage":
		mambBuildVintage(cfg, rng, rig)
	case "cyberpunk":
		mambBuildCyberpunk(cfg, rng, rig)
	}

	// Ground cleanly at Y = 0.
	allSubmeshes := []*mambSubmesh{
		rig.paint, rig.stripe, rig.cross, rig.tire,
		rig.chrome, rig.glass, rig.lightRed, rig.lightWhite,
	}
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshAmbulanceReport{}, fmt.Errorf("gen mesh ambulance: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := cfg.palette
	var crossEmissive math3d.Vec3
	if pal.crossEmissive > 0 {
		crossEmissive = math3d.Vec3{
			X: float32(cfg.crossColor[0]) * pal.crossEmissive,
			Y: float32(cfg.crossColor[1]) * pal.crossEmissive,
			Z: float32(cfg.crossColor[2]) * pal.crossEmissive,
		}
	}

	type mambSlot struct {
		name string
		mesh *mambSubmesh
		mat  scenemodel.Material
	}
	slots := []mambSlot{
		{
			name: "ambulance_paint",
			mesh: rig.paint,
			mat: scenemodel.Material{
				Name:        "ambulance_paint",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.paintColor[0]), Y: float32(cfg.paintColor[1]), Z: float32(cfg.paintColor[2]), W: 1.0},
				Roughness:   pal.paintRough,
				Metallic:    pal.paintMetal,
			},
		},
		{
			name: "ambulance_stripe",
			mesh: rig.stripe,
			mat: scenemodel.Material{
				Name:      "ambulance_stripe",
				BaseColor: math3d.Vec4{X: float32(cfg.stripeColor[0]), Y: float32(cfg.stripeColor[1]), Z: float32(cfg.stripeColor[2]), W: 1.0},
				Roughness: pal.stripeRough,
				Metallic:  pal.stripeMetal,
			},
		},
		{
			name: "ambulance_cross",
			mesh: rig.cross,
			mat: scenemodel.Material{
				Name:      "ambulance_cross",
				BaseColor: math3d.Vec4{X: float32(cfg.crossColor[0]), Y: float32(cfg.crossColor[1]), Z: float32(cfg.crossColor[2]), W: 1.0},
				Emissive:  crossEmissive,
				Roughness: pal.crossRough,
				Metallic:  pal.crossMetal,
			},
		},
		{
			name: "ambulance_tire",
			mesh: rig.tire,
			mat: scenemodel.Material{
				Name:      "ambulance_tire",
				BaseColor: math3d.Vec4{X: float32(cfg.tireColor[0]), Y: float32(cfg.tireColor[1]), Z: float32(cfg.tireColor[2]), W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			name: "ambulance_chrome",
			mesh: rig.chrome,
			mat: scenemodel.Material{
				Name:      "ambulance_chrome",
				BaseColor: math3d.Vec4{X: float32(cfg.chromeColor[0]), Y: float32(cfg.chromeColor[1]), Z: float32(cfg.chromeColor[2]), W: 1.0},
				Roughness: 0.20,
				Metallic:  0.88,
			},
		},
		{
			name: "ambulance_glass",
			mesh: rig.glass,
			mat: scenemodel.Material{
				Name:      "ambulance_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1.0},
				Roughness: 0.08,
				Metallic:  0.18,
			},
		},
		{
			name: "ambulance_light_primary",
			mesh: rig.lightRed,
			mat: scenemodel.Material{
				Name:      "ambulance_light_primary",
				BaseColor: math3d.Vec4{X: float32(cfg.lightColor[0]), Y: float32(cfg.lightColor[1]), Z: float32(cfg.lightColor[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * pal.lightEmissive,
					Y: float32(cfg.lightColor[1]) * pal.lightEmissive,
					Z: float32(cfg.lightColor[2]) * pal.lightEmissive,
				},
				Roughness: 0.14,
				Metallic:  0.10,
			},
		},
		{
			name: "ambulance_light_white",
			mesh: rig.lightWhite,
			mat: scenemodel.Material{
				Name:      "ambulance_light_white",
				BaseColor: math3d.Vec4{X: float32(cfg.whiteColor[0]), Y: float32(cfg.whiteColor[1]), Z: float32(cfg.whiteColor[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(cfg.whiteColor[0]) * (pal.lightEmissive * 0.9),
					Y: float32(cfg.whiteColor[1]) * (pal.lightEmissive * 0.9),
					Z: float32(cfg.whiteColor[2]) * (pal.lightEmissive * 0.9),
				},
				Roughness: 0.12,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, slot := range slots {
		if len(slot.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: slot.mesh.positions,
				Normals:   slot.mesh.normals,
				UVs:       slot.mesh.uvs,
				Indices:   authorwinding.FaceOutward(slot.mesh.positions, slot.mesh.normals, slot.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   slot.mat,
		})
		matNames = append(matNames, slot.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ambulance")
	if err := root.AddChild(node); err != nil {
		return nil, MeshAmbulanceReport{}, fmt.Errorf("gen mesh ambulance: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ambulance": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ambulance",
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

	rep := MeshAmbulanceReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		DoorOpen:    cfg.doorOpen,
		WheelRadius: cfg.wheelRadius,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mambCleanVec3(bMin),
		BoundsMax:   mambCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshAmbulanceGLB generates a procedural ambulance model and writes it atomically to outPath.
func WriteMeshAmbulanceGLB(outPath string, opts MeshAmbulanceOptions) (MeshAmbulanceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshAmbulanceReport{}, errors.New("gen mesh ambulance: output path is required")
	}

	built, rep, err := BuildMeshAmbulance(opts)
	if err != nil {
		return MeshAmbulanceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAmbulanceReport{}, fmt.Errorf("gen mesh ambulance: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAmbulanceReport{}, fmt.Errorf("gen mesh ambulance: mkdir: %w", err)
	}
	if err := mambWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshAmbulanceReport{}, fmt.Errorf("gen mesh ambulance: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mambBuildBox constructs a classic white-and-red American Type-I modular box EMS ambulance.
func mambBuildBox(cfg mambNormalizedOpts, rng *mambRNG, r *mambRig) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wr := math.Min(cfg.wheelRadius, math.Min(H*0.24, L*0.11))
	segs := cfg.segments

	halfL := L * 0.5
	chassisY := wr * 1.08
	boxZMin := -halfL + L*0.03
	boxZMax := L * 0.14
	boxLen := boxZMax - boxZMin
	boxMidZ := 0.5 * (boxZMin + boxZMax)
	boxTopY := H - H*0.055
	boxH := boxTopY - chassisY

	cabW := W * 0.86
	cabTopY := chassisY + boxH*0.78
	cabFrontZ := halfL - L*0.04
	hoodZStart := boxZMax + L*0.16
	hoodTopY := chassisY + boxH*0.42

	// Chassis rails, underbody, and axles.
	mambAddBox(r.tire, 0, chassisY*0.68, 0, W*0.64, chassisY*0.36, L*0.86)
	frontAxleZ := hoodZStart + (cabFrontZ-hoodZStart)*0.48
	rearAxleZ := boxZMin + boxLen*0.30
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, frontAxleZ}, mambVec3{W * 0.44, wr, frontAxleZ}, wr*0.14, wr*0.14, 10, 0, false, true, true)
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, rearAxleZ}, mambVec3{W * 0.44, wr, rearAxleZ}, wr*0.16, wr*0.16, 10, 0, false, true, true)

	// Modular patient box (recessed rear face for double loading doors).
	mambAddBox(r.paint, 0, chassisY+boxH*0.5, boxMidZ+0.02, W, boxH, boxLen-0.04)
	// Chamfered roof crown and roof AC unit.
	mambAddTrapezoidZ(r.paint, boxZMin+0.05, boxZMax-0.05, boxTopY, boxTopY+H*0.03, W*0.98, W*0.90, boxTopY, boxTopY+H*0.03, W*0.98, W*0.90)
	mambAddBox(r.paint, 0, boxTopY+H*0.045, boxMidZ-boxLen*0.10, W*0.44, H*0.045, boxLen*0.24)
	mambAddBox(r.chrome, 0, boxTopY+H*0.045, boxMidZ-boxLen*0.10, W*0.45, H*0.015, boxLen*0.25)

	// Recessed side equipment compartments with chrome latches.
	for _, sign := range []float64{-1, 1} {
		compX := sign * (W*0.5 + 0.008)
		for _, frac := range []float64{0.18, 0.56, 0.80} {
			cz := boxZMin + boxLen*frac
			cw := boxLen * 0.18
			ch := boxH * 0.34
			cy := chassisY + ch*0.5 + boxH*0.05
			mambAddBox(r.chrome, compX, cy, cz, 0.014, ch, cw)
			mambAddBox(r.paint, compX+sign*0.004, cy, cz, 0.010, ch-0.04, cw-0.04)
			// Handle
			mambAddBox(r.chrome, compX+sign*0.014, cy+ch*0.22, cz, 0.018, 0.04, 0.10)
		}
		// Side patient window in upper right/left box.
		mambAddBox(r.glass, sign*(W*0.5+0.006), chassisY+boxH*0.72, boxMidZ+boxLen*0.18, 0.016, boxH*0.24, boxLen*0.22)
		mambAddBox(r.tire, sign*(W*0.5+0.004), chassisY+boxH*0.72, boxMidZ+boxLen*0.18, 0.012, boxH*0.27, boxLen*0.24)
	}

	// Truck cab: lower cabin + angled windshield + engine hood.
	mambAddBox(r.paint, 0, chassisY+(cabTopY-chassisY)*0.5, 0.5*(boxZMax+hoodZStart), cabW, cabTopY-chassisY, hoodZStart-boxZMax+0.04)
	// Angled windshield section.
	mambAddTrapezoidZ(r.paint, hoodZStart-0.02, hoodZStart+L*0.07, chassisY, cabTopY, cabW, cabW*0.92, chassisY, hoodTopY, cabW, cabW*0.95)
	mambAddTrapezoidZ(r.glass, hoodZStart+0.01, hoodZStart+L*0.072, hoodTopY+0.04, cabTopY-0.07, cabW*0.86, cabW*0.82, hoodTopY+0.04, hoodTopY+0.06, cabW*0.88, cabW*0.88)
	// Side cab windows & mirrors.
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.glass, sign*(cabW*0.5+0.006), hoodTopY+(cabTopY-hoodTopY)*0.48, 0.5*(boxZMax+hoodZStart), 0.016, (cabTopY-hoodTopY)*0.68, (hoodZStart-boxZMax)*0.78)
		// Mirror arm & housing.
		mambAddBox(r.chrome, sign*(cabW*0.5+W*0.07), hoodTopY+0.18, hoodZStart-0.04, W*0.14, 0.03, 0.03)
		mambAddBox(r.chrome, sign*(cabW*0.5+W*0.13), hoodTopY+0.20, hoodZStart-0.05, 0.05, 0.28, 0.10)
	}

	// Sculpted truck engine hood.
	mambAddTrapezoidZ(r.paint, hoodZStart, cabFrontZ, chassisY, hoodTopY, cabW, cabW*0.94, chassisY, hoodTopY*0.92, cabW*0.94, cabW*0.88)

	// Chrome front grille with slats & heavy chrome front bumper.
	grilleH := (hoodTopY*0.90 - chassisY) * 0.68
	grilleY := chassisY + grilleH*0.58
	mambAddBox(r.tire, 0, grilleY, cabFrontZ+0.01, cabW*0.62, grilleH, 0.04)
	for i := 0; i < 4; i++ {
		sy := grilleY - grilleH*0.36 + float64(i)*(grilleH*0.24)
		mambAddBox(r.chrome, 0, sy, cabFrontZ+0.032, cabW*0.64, 0.028, 0.03)
	}
	// Chrome grille surround.
	mambAddBox(r.chrome, 0, grilleY+grilleH*0.5, cabFrontZ+0.025, cabW*0.66, 0.04, 0.04)
	mambAddBox(r.chrome, 0, grilleY-grilleH*0.5, cabFrontZ+0.025, cabW*0.66, 0.04, 0.04)

	// Front chrome bumper & rubber bumperettes.
	mambAddBox(r.chrome, 0, chassisY*0.96, cabFrontZ+0.09, cabW*1.02, H*0.085, 0.16)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.tire, sign*cabW*0.28, chassisY*0.96, cabFrontZ+0.175, 0.11, H*0.075, 0.05)
		// Headlights + turn markers.
		mambAddBox(r.lightWhite, sign*cabW*0.39, grilleY+0.03, cabFrontZ+0.02, cabW*0.14, grilleH*0.34, 0.05)
		mambAddBox(r.lightRed, sign*cabW*0.39, grilleY-grilleH*0.26, cabFrontZ+0.02, cabW*0.14, grilleH*0.18, 0.05)
	}

	// Bold horizontal red EMS stripe wrapping box sides and hood.
	stripeY := chassisY + boxH*0.44
	stripeH := boxH * 0.14
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.stripe, sign*(W*0.5+0.012), stripeY, boxMidZ, 0.016, stripeH, boxLen*0.98)
		mambAddBox(r.stripe, sign*(cabW*0.5+0.010), chassisY+(hoodTopY-chassisY)*0.55, 0.5*(boxZMax+cabFrontZ), 0.014, stripeH*0.72, (cabFrontZ-boxZMax)*0.96)
	}

	// Raised 3D red medical crosses on both box sides, roof, and front cab overhang.
	crossSize := math.Min(boxH*0.40, boxLen*0.24)
	for _, sign := range []float64{-1, 1} {
		mambAddMedicalCross(r.cross,
			mambVec3{sign * (W*0.5 + 0.024), chassisY + boxH*0.56, boxMidZ - boxLen*0.12},
			mambVec3{sign, 0, 0}, mambVec3{0, 1, 0},
			crossSize, crossSize*0.30, 0.026)
	}
	// Roof cross.
	mambAddMedicalCross(r.cross,
		mambVec3{0, boxTopY + H*0.034, boxMidZ + boxLen*0.20},
		mambVec3{0, 1, 0}, mambVec3{0, 0, 1},
		W*0.52, W*0.15, 0.024)
	// Front box header cross above cab.
	headerY := cabTopY + (boxTopY-cabTopY)*0.50
	mambAddMedicalCross(r.cross,
		mambVec3{0, headerY, boxZMax + 0.02},
		mambVec3{0, 0, 1}, mambVec3{0, 1, 0},
		(boxTopY-cabTopY)*0.72, (boxTopY-cabTopY)*0.22, 0.024)

	// Double rear patient loading doors with step bumper.
	doorH := boxH * 0.84
	doorW := W * 0.42
	doorBotY := chassisY + boxH*0.06
	// Dark interior backing plate behind doors so opening reveals interior bay.
	mambAddBox(r.tire, 0, doorBotY+doorH*0.5, boxZMin+0.06, W*0.86, doorH*0.96, 0.08)
	mambAddRearDoubleDoors(r, boxZMin, doorBotY, doorH, doorW, cfg.doorOpen, true, true)
	// Rear chrome diamond-plate step bumper.
	mambAddBox(r.chrome, 0, chassisY*0.90, boxZMin-0.11, W*0.96, H*0.075, 0.22)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.tire, sign*W*0.42, chassisY*0.90, boxZMin-0.22, 0.14, H*0.07, 0.05)
		// Rear taillights.
		mambAddBox(r.lightRed, sign*W*0.45, chassisY+boxH*0.16, boxZMin-0.015, 0.09, 0.24, 0.035)
		mambAddBox(r.lightWhite, sign*W*0.45, chassisY+boxH*0.08, boxZMin-0.015, 0.09, 0.08, 0.035)
	}

	// Emergency lightbars & box perimeter strobes.
	mambAddLightbar(r.chrome, r.lightRed, r.lightWhite, cabTopY+0.02, boxZMax+L*0.08, cabW*0.78, H*0.065, 0.26, segs, false)
	// Front box header strobes (flanking the header cross).
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.lightRed, sign*W*0.36, headerY, boxZMax+0.022, W*0.14, (boxTopY-cabTopY)*0.34, 0.04)
		mambAddBox(r.lightWhite, sign*W*0.21, headerY, boxZMax+0.022, W*0.10, (boxTopY-cabTopY)*0.30, 0.04)
		// Side box upper perimeter strobes.
		mambAddBox(r.lightRed, sign*(W*0.5+0.018), boxTopY-H*0.05, boxZMin+boxLen*0.12, 0.03, 0.10, 0.26)
		mambAddBox(r.lightRed, sign*(W*0.5+0.018), boxTopY-H*0.05, boxZMax-boxLen*0.12, 0.03, 0.10, 0.26)
		mambAddBox(r.lightWhite, sign*(W*0.5+0.018), boxTopY-H*0.05, boxMidZ, 0.03, 0.10, 0.28)
		// Rear upper strobes + scene floodlight.
		mambAddBox(r.lightRed, sign*W*0.38, boxTopY-H*0.05, boxZMin-0.018, 0.22, 0.10, 0.035)
	}
	mambAddBox(r.lightWhite, 0, boxTopY-H*0.05, boxZMin-0.018, 0.34, 0.09, 0.035)

	// 4 wheels with mudflaps.
	wheelW := wr * 0.56
	for _, zPos := range []float64{frontAxleZ, rearAxleZ} {
		trackX := W*0.5 - wheelW*0.52
		if zPos == frontAxleZ {
			trackX = cabW*0.5 - wheelW*0.38
		}
		for _, sign := range []float64{-1, 1} {
			mambAddWheel(r.tire, r.chrome, sign*trackX, wr, zPos, wr, wheelW, segs, false, rng)
		}
	}
	// Rear mudflaps.
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.tire, sign*(W*0.40), wr*0.62, rearAxleZ-wr*1.12, wheelW*1.05, wr*0.80, 0.03)
	}
}

// mambBuildVan constructs a streamlined European high-visibility yellow-and-green high-roof van ambulance.
func mambBuildVan(cfg mambNormalizedOpts, rng *mambRNG, r *mambRig) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wr := math.Min(cfg.wheelRadius, math.Min(H*0.24, L*0.11))
	segs := cfg.segments

	halfL := L * 0.5
	floorY := wr * 0.96
	beltY := floorY + (H-floorY)*0.46
	roofY := H - H*0.07

	rearZ := -halfL + L*0.02
	windshieldTopZ := halfL - L*0.25
	windshieldBotZ := halfL - L*0.13
	noseZ := halfL - L*0.02

	// Underbody sill & axles.
	mambAddBox(r.tire, 0, floorY*0.72, 0, W*0.86, floorY*0.36, L*0.88)
	frontAxleZ := halfL - L*0.20
	rearAxleZ := -halfL + L*0.24
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, frontAxleZ}, mambVec3{W * 0.44, wr, frontAxleZ}, wr*0.12, wr*0.12, 10, 0, false, true, true)
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, rearAxleZ}, mambVec3{W * 0.44, wr, rearAxleZ}, wr*0.12, wr*0.12, 10, 0, false, true, true)

	// Main streamlined van body (lower + curved high-roof upper).
	mambAddTrapezoidZ(r.paint, rearZ+0.04, windshieldBotZ, floorY, beltY, W, W*0.98, floorY, beltY, W*0.98, W*0.96)
	mambAddTrapezoidZ(r.paint, rearZ+0.04, windshieldTopZ, beltY, roofY, W*0.98, W*0.82, beltY, roofY, W*0.96, W*0.80)
	// Rounded high-roof cap.
	mambAddTrapezoidZ(r.paint, rearZ+0.10, windshieldTopZ-0.06, roofY, roofY+H*0.03, W*0.82, W*0.66, roofY, roofY+H*0.03, W*0.80, W*0.64)
	// Sloped European van windshield & short aerodynamic hood.
	mambAddTrapezoidZ(r.paint, windshieldTopZ, windshieldBotZ, beltY, roofY, W*0.96, W*0.80, beltY, beltY+0.08, W*0.96, W*0.92)
	mambAddTrapezoidZ(r.glass, windshieldTopZ+0.02, windshieldBotZ+0.02, beltY+0.06, roofY-0.08, W*0.88, W*0.74, beltY+0.07, beltY+0.11, W*0.88, W*0.86)
	// Aerodynamic nose/hood.
	mambAddTrapezoidZ(r.paint, windshieldBotZ, noseZ, floorY, beltY+0.06, W*0.98, W*0.94, floorY+0.06, beltY*0.86, W*0.90, W*0.84)

	// Front black grille, bumper, and wrap-around headlights.
	mambAddBox(r.tire, 0, floorY+0.16, noseZ+0.04, W*0.92, H*0.10, 0.12)
	mambAddBox(r.tire, 0, floorY+(beltY*0.82-floorY)*0.58, noseZ+0.015, W*0.48, H*0.14, 0.05)
	for i := 0; i < 3; i++ {
		mambAddBox(r.chrome, 0, floorY+H*0.11+float64(i)*0.055, noseZ+0.042, W*0.46, 0.018, 0.02)
	}
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.lightWhite, sign*W*0.34, floorY+H*0.17, noseZ+0.01, W*0.18, H*0.09, 0.06)
		// Flush grille blue/primary LED strobes.
		mambAddBox(r.lightRed, sign*W*0.15, floorY+H*0.16, noseZ+0.046, W*0.10, H*0.035, 0.025)
		// Side mirrors.
		mambAddBox(r.tire, sign*(W*0.5+0.09), beltY+0.10, windshieldBotZ-0.08, 0.14, 0.22, 0.09)
		// Cab side windows + sliding door window.
		mambAddBox(r.glass, sign*(W*0.495), beltY+(roofY-beltY)*0.36, 0.5*(windshieldTopZ+windshieldBotZ)-0.15, 0.02, (roofY-beltY)*0.56, L*0.16)
		mambAddBox(r.glass, sign*(W*0.495), beltY+(roofY-beltY)*0.36, 0.05*L, 0.02, (roofY-beltY)*0.48, L*0.20)
	}

	// European Battenburg high-visibility alternating checkerboard green blocks along both flanks.
	blockCount := 8
	bZStart := rearZ + L*0.06
	bZEnd := windshieldBotZ - L*0.04
	bStep := (bZEnd - bZStart) / float64(blockCount)
	bH := (beltY - floorY) * 0.22
	for _, sign := range []float64{-1, 1} {
		bx := sign * (W * 0.502)
		for i := 0; i < blockCount; i++ {
			cz := bZStart + (float64(i)+0.5)*bStep
			// Two staggered rows (classic Battenburg checkerboard).
			if i%2 == 0 {
				mambAddBox(r.stripe, bx, floorY+(beltY-floorY)*0.56, cz, 0.016, bH, bStep*0.94)
			} else {
				mambAddBox(r.stripe, bx, floorY+(beltY-floorY)*0.56-bH*1.04, cz, 0.016, bH, bStep*0.94)
			}
		}
		// Upper accent stripe along roof line.
		mambAddBox(r.stripe, sign*(W*0.46), roofY-H*0.04, 0.5*(rearZ+windshieldTopZ), 0.016, H*0.045, (windshieldTopZ-rearZ)*0.92)
		// Side medical cross.
		mambAddMedicalCross(r.cross,
			mambVec3{sign * (W*0.498 + 0.012), beltY + (roofY-beltY)*0.44, -L * 0.20},
			mambVec3{sign, 0, 0}, mambVec3{0, 1, 0},
			math.Min(H*0.24, L*0.13), math.Min(H*0.24, L*0.13)*0.30, 0.022)
	}
	// Roof medical cross.
	mambAddMedicalCross(r.cross,
		mambVec3{0, roofY + H*0.036, -L * 0.05},
		mambVec3{0, 1, 0}, mambVec3{0, 0, 1},
		W*0.48, W*0.14, 0.02)

	// Curved aerodynamic roof lightbars (front brow & rear spoiler).
	mambAddLightbar(r.chrome, r.lightRed, r.lightWhite, roofY+0.015, windshieldTopZ-0.14, W*0.72, H*0.055, 0.24, segs, true)
	mambAddLightbar(r.chrome, r.lightRed, r.lightWhite, roofY+0.01, rearZ+0.26, W*0.68, H*0.045, 0.20, segs, true)

	// Rear double glass-upper doors opening with doorOpen.
	doorH := (roofY - floorY) * 0.86
	doorW := W * 0.43
	mambAddBox(r.tire, 0, floorY+doorH*0.5, rearZ+0.07, W*0.84, doorH*0.94, 0.08)
	mambAddRearDoubleDoors(r, rearZ, floorY+0.06, doorH, doorW, cfg.doorOpen, true, false)
	// Rear bumper & vertical taillights.
	mambAddBox(r.tire, 0, floorY+0.08, rearZ-0.08, W*0.96, H*0.075, 0.16)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.lightRed, sign*W*0.45, floorY+H*0.24, rearZ-0.01, 0.08, H*0.20, 0.035)
	}

	// 4 road wheels.
	wheelW := wr * 0.52
	trackX := W*0.5 - wheelW*0.48
	for _, zPos := range []float64{frontAxleZ, rearAxleZ} {
		for _, sign := range []float64{-1, 1} {
			mambAddWheel(r.tire, r.chrome, sign*trackX, wr, zPos, wr, wheelW, segs, false, rng)
		}
	}
}

// mambBuildMilitary constructs an olive-drab 4x4 armored tactical field medevac ambulance.
func mambBuildMilitary(cfg mambNormalizedOpts, rng *mambRNG, r *mambRig) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wr := math.Min(cfg.wheelRadius*1.16, math.Min(H*0.28, L*0.125))
	segs := cfg.segments

	halfL := L * 0.5
	chassisY := wr * 1.24
	shelterZMin := -halfL + L*0.04
	shelterZMax := L * 0.12
	shelterLen := shelterZMax - shelterZMin
	shelterMidZ := 0.5 * (shelterZMin + shelterZMax)
	shelterTopY := H - H*0.04
	shelterH := shelterTopY - chassisY

	cabW := W * 0.88
	cabTopY := chassisY + shelterH*0.76
	hoodZ := shelterZMax + L*0.17
	frontZ := halfL - L*0.06
	hoodTopY := chassisY + shelterH*0.44

	// Heavy 4x4 ladder chassis, skid plate, and axles.
	mambAddBox(r.tire, 0, chassisY*0.72, 0, W*0.62, chassisY*0.34, L*0.86)
	frontAxleZ := hoodZ + (frontZ-hoodZ)*0.45
	rearAxleZ := shelterZMin + shelterLen*0.34
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.45, wr, frontAxleZ}, mambVec3{W * 0.45, wr, frontAxleZ}, wr*0.16, wr*0.16, 10, 0, false, true, true)
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.45, wr, rearAxleZ}, mambVec3{W * 0.45, wr, rearAxleZ}, wr*0.16, wr*0.16, 10, 0, false, true, true)

	// Armored bevel-edged medevac shelter box.
	mambAddTrapezoidZ(r.paint, shelterZMin+0.04, shelterZMax, chassisY, shelterTopY-H*0.07, W, W, chassisY, shelterTopY-H*0.07, W, W)
	mambAddTrapezoidZ(r.paint, shelterZMin+0.04, shelterZMax, shelterTopY-H*0.07, shelterTopY, W, W*0.86, shelterTopY-H*0.07, shelterTopY, W, W*0.86)
	// Armored corner reinforcement ribs.
	for _, sign := range []float64{-1, 1} {
		for _, rz := range []float64{shelterZMin + 0.14, shelterMidZ, shelterZMax - 0.14} {
			mambAddBox(r.chrome, sign*(W*0.5+0.015), chassisY+shelterH*0.45, rz, 0.03, shelterH*0.86, 0.08)
		}
	}

	// Slanted armored cab + ballistic flat two-piece windshield + sloped hood.
	mambAddBox(r.paint, 0, chassisY+(cabTopY-chassisY)*0.5, 0.5*(shelterZMax+hoodZ), cabW, cabTopY-chassisY, hoodZ-shelterZMax+0.04)
	mambAddTrapezoidZ(r.paint, hoodZ-0.02, hoodZ+L*0.05, chassisY, cabTopY, cabW, cabW*0.92, chassisY, hoodTopY, cabW, cabW*0.94)
	// Split ballistic windshield panes.
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.glass, sign*cabW*0.21, hoodTopY+(cabTopY-hoodTopY)*0.52, hoodZ+L*0.026, cabW*0.36, (cabTopY-hoodTopY)*0.62, 0.04)
		mambAddBox(r.glass, sign*(cabW*0.5+0.008), hoodTopY+(cabTopY-hoodTopY)*0.52, 0.5*(shelterZMax+hoodZ), 0.02, (cabTopY-hoodTopY)*0.58, (hoodZ-shelterZMax)*0.72)
	}
	// Armored sloped hood.
	mambAddTrapezoidZ(r.paint, hoodZ+L*0.04, frontZ, chassisY, hoodTopY, cabW*0.96, cabW*0.90, chassisY+0.06, hoodTopY*0.92, cabW*0.92, cabW*0.86)

	// Heavy steel front brush guard / bullbar & tow shackles.
	mambAddBox(r.chrome, 0, chassisY*0.96, frontZ+0.12, cabW*1.04, H*0.09, 0.18)
	// Brush guard vertical uprights & horizontal bars.
	for _, sign := range []float64{-1, 1} {
		mambAddCylinderOriented(r.chrome, mambVec3{sign * cabW * 0.44, chassisY * 0.96, frontZ + 0.16}, mambVec3{sign * cabW * 0.42, hoodTopY * 0.92, frontZ + 0.12}, 0.032, 0.032, 8, 0, false, true, true)
		mambAddCylinderOriented(r.chrome, mambVec3{sign * cabW * 0.20, chassisY * 0.96, frontZ + 0.16}, mambVec3{sign * cabW * 0.20, hoodTopY * 0.92, frontZ + 0.12}, 0.032, 0.032, 8, 0, false, true, true)
		// Headlights behind brush guard.
		mambAddCylinderOriented(r.lightWhite, mambVec3{sign * cabW * 0.34, chassisY + 0.28, frontZ - 0.01}, mambVec3{sign * cabW * 0.34, chassisY + 0.28, frontZ + 0.04}, 0.095, 0.095, 12, 0, false, false, true)
	}
	for _, frac := range []float64{0.35, 0.65, 0.92} {
		by := chassisY + (hoodTopY*0.92-chassisY)*frac
		mambAddCylinderOriented(r.chrome, mambVec3{-cabW * 0.44, by, frontZ + 0.14}, mambVec3{cabW * 0.44, by, frontZ + 0.14}, 0.026, 0.026, 8, 0, false, true, true)
	}

	// White square panels with bold red medical crosses on both sides and roof.
	panelSize := math.Min(shelterH*0.56, shelterLen*0.42)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.stripe, sign*(W*0.5+0.012), chassisY+shelterH*0.48, shelterMidZ, 0.018, panelSize, panelSize)
		mambAddMedicalCross(r.cross,
			mambVec3{sign * (W*0.5 + 0.028), chassisY + shelterH*0.48, shelterMidZ},
			mambVec3{sign, 0, 0}, mambVec3{0, 1, 0},
			panelSize*0.74, panelSize*0.24, 0.024)
	}
	// Roof white panel + red cross.
	roofPanel := math.Min(W*0.66, shelterLen*0.46)
	mambAddBox(r.stripe, 0, shelterTopY+0.012, shelterMidZ, roofPanel, 0.02, roofPanel)
	mambAddMedicalCross(r.cross,
		mambVec3{0, shelterTopY + 0.028, shelterMidZ},
		mambVec3{0, 1, 0}, mambVec3{0, 0, 1},
		roofPanel*0.74, roofPanel*0.24, 0.024)

	// Tactical roof beacon & whip comms antenna.
	mambAddCylinderOriented(r.chrome, mambVec3{0, cabTopY, shelterZMax + L*0.06}, mambVec3{0, cabTopY + 0.08, shelterZMax + L*0.06}, 0.10, 0.09, segs, 0, false, false, true)
	mambAddDome(r.lightRed, mambVec3{0, cabTopY + 0.08, shelterZMax + L*0.06}, 0.085, 0.11, 0.085, segs, 6)
	antX := W * 0.36
	antTilt := (rng.Float64() - 0.5) * 0.06
	mambAddCylinderOriented(r.chrome, mambVec3{antX, shelterTopY, shelterZMax - 0.16}, mambVec3{antX + antTilt, shelterTopY + H*0.22, shelterZMax - 0.24}, 0.018, 0.008, 6, 0, false, true, true)

	// Rear armored double doors & boarding step.
	doorH := shelterH * 0.80
	doorW := W * 0.40
	mambAddBox(r.tire, 0, chassisY+doorH*0.5+0.04, shelterZMin+0.08, W*0.82, doorH*0.92, 0.08)
	mambAddRearDoubleDoors(r, shelterZMin, chassisY+0.06, doorH, doorW, cfg.doorOpen, false, true)
	mambAddBox(r.chrome, 0, chassisY*0.78, shelterZMin-0.14, W*0.72, 0.06, 0.24)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.lightRed, sign*W*0.42, chassisY+0.20, shelterZMin-0.015, 0.12, 0.10, 0.04)
	}

	// 4 oversized lugged off-road tires.
	wheelW := wr * 0.62
	trackX := W*0.5 - wheelW*0.36
	for _, zPos := range []float64{frontAxleZ, rearAxleZ} {
		for _, sign := range []float64{-1, 1} {
			mambAddWheel(r.tire, r.chrome, sign*trackX, wr, zPos, wr, wheelW, segs, true, rng)
		}
	}
}

// mambBuildVintage constructs a retro 1960s finned Cadillac-style wagon ambulance with roof cherry beacon & spotlights.
func mambBuildVintage(cfg mambNormalizedOpts, rng *mambRNG, r *mambRig) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wr := math.Min(cfg.wheelRadius*0.92, math.Min(H*0.24, L*0.10))
	segs := cfg.segments

	halfL := L * 0.5
	floorY := wr * 0.88
	beltY := floorY + (H-floorY)*0.40
	roofY := H - H*0.14

	rearZ := -halfL + L*0.04
	cPillarZ := -halfL + L*0.14
	aPillarZ := halfL - L*0.36
	hoodEndZ := halfL - L*0.04

	// Underbody & axles.
	mambAddBox(r.tire, 0, floorY*0.72, 0, W*0.80, floorY*0.34, L*0.88)
	frontAxleZ := halfL - L*0.21
	rearAxleZ := -halfL + L*0.24
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, frontAxleZ}, mambVec3{W * 0.44, wr, frontAxleZ}, wr*0.11, wr*0.11, 10, 0, false, true, true)
	mambAddCylinderOriented(r.tire, mambVec3{-W * 0.44, wr, rearAxleZ}, mambVec3{W * 0.44, wr, rearAxleZ}, wr*0.11, wr*0.11, 10, 0, false, true, true)

	// Long sleek 1960s lower body + sculpted hood.
	mambAddTrapezoidZ(r.paint, rearZ+0.04, hoodEndZ, floorY, beltY, W*0.96, W*0.98, floorY, beltY*0.94, W*0.96, W*0.90)
	// Swept 1960s Cadillac-style rear tailfins!
	finLen := L * 0.34
	for _, sign := range []float64{-1, 1} {
		fx := sign * (W * 0.46)
		mambAddBox(r.paint, fx, beltY+H*0.065, rearZ+finLen*0.5, W*0.08, H*0.13, finLen)
		// Chrome fin top trim blade.
		mambAddBox(r.chrome, fx, beltY+H*0.132, rearZ+finLen*0.5, W*0.04, 0.025, finLen*1.02)
		// Bullet taillight embedded in rear of tailfin.
		mambAddCylinderOriented(r.chrome, mambVec3{fx, beltY + H*0.06, rearZ + 0.04}, mambVec3{fx, beltY + H*0.06, rearZ - 0.04}, 0.065, 0.055, 12, 0, false, false, true)
		mambAddDome(r.lightRed, mambVec3{fx, beltY + H*0.06, rearZ - 0.04}, 0.052, 0.052, 0.07, 12, 5)
	}

	// Panoramic wagon greenhouse + curved roof.
	mambAddTrapezoidZ(r.paint, cPillarZ, aPillarZ, beltY, roofY, W*0.94, W*0.80, beltY, roofY, W*0.92, W*0.78)
	mambAddTrapezoidZ(r.paint, cPillarZ+0.06, aPillarZ-0.06, roofY, roofY+H*0.03, W*0.80, W*0.66, roofY, roofY+H*0.03, W*0.78, W*0.64)
	// Sloped rear wagon hatch & front wrap-around windshield.
	mambAddTrapezoidZ(r.paint, rearZ+0.06, cPillarZ, beltY, beltY+0.08, W*0.90, W*0.86, beltY, roofY, W*0.94, W*0.80)
	mambAddTrapezoidZ(r.glass, aPillarZ, aPillarZ+L*0.09, beltY+0.05, roofY-0.06, W*0.86, W*0.74, beltY+0.04, beltY+0.08, W*0.88, W*0.86)
	// Side panoramic windows.
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.glass, sign*(W*0.445), beltY+(roofY-beltY)*0.48, 0.5*(cPillarZ+aPillarZ), 0.03, (roofY-beltY)*0.68, (aPillarZ-cPillarZ)*0.86)
		// Chrome full-length side spear trim & retro red accent stripe.
		mambAddBox(r.chrome, sign*(W*0.496), beltY-0.06, 0.0, 0.022, 0.045, L*0.90)
		mambAddBox(r.stripe, sign*(W*0.494), beltY-0.16, 0.0, 0.016, 0.12, L*0.88)
		// Raised medical cross on rear side panel.
		mambAddMedicalCross(r.cross,
			mambVec3{sign * (W * 0.465), beltY + (roofY-beltY)*0.48, -L * 0.14},
			mambVec3{sign, 0, 0}, mambVec3{0, 1, 0},
			math.Min((roofY-beltY)*0.62, L*0.10), math.Min((roofY-beltY)*0.62, L*0.10)*0.28, 0.025)
	}
	// Roof medical cross.
	mambAddMedicalCross(r.cross,
		mambVec3{0, roofY + H*0.034, -L * 0.12},
		mambVec3{0, 1, 0}, mambVec3{0, 0, 1},
		W*0.44, W*0.13, 0.02)

	// Iconic wrap-around chrome front & rear bumpers with bumper bullets.
	mambAddBox(r.chrome, 0, floorY+0.12, hoodEndZ+0.10, W*1.00, H*0.085, 0.18)
	mambAddBox(r.chrome, 0, floorY+0.12, rearZ-0.08, W*0.98, H*0.085, 0.16)
	// Wide chrome egg-crate grille & quad round headlights.
	mambAddBox(r.chrome, 0, floorY+(beltY-floorY)*0.52, hoodEndZ+0.02, W*0.72, (beltY-floorY)*0.42, 0.05)
	for _, sign := range []float64{-1, 1} {
		// Bumper bullets.
		mambAddDome(r.chrome, mambVec3{sign * W * 0.24, floorY + 0.12, hoodEndZ + 0.19}, 0.055, 0.055, 0.09, 10, 5)
		// Dual quad round headlights per side.
		for _, hOff := range []float64{0.31, 0.41} {
			mambAddCylinderOriented(r.chrome, mambVec3{sign * W * hOff, beltY - 0.16, hoodEndZ - 0.02}, mambVec3{sign * W * hOff, beltY - 0.16, hoodEndZ + 0.03}, 0.085, 0.085, 12, 0, false, false, true)
			mambAddCylinderOriented(r.lightWhite, mambVec3{sign * W * hOff, beltY - 0.16, hoodEndZ + 0.02}, mambVec3{sign * W * hOff, beltY - 0.16, hoodEndZ + 0.045}, 0.072, 0.072, 12, 0, false, false, true)
		}
		// A-pillar chrome side spotlights.
		spX := sign * (W*0.46 + 0.08)
		spY := beltY + 0.14
		spZ := aPillarZ + 0.04
		mambAddCylinderOriented(r.chrome, mambVec3{sign * W * 0.44, spY - 0.04, spZ}, mambVec3{spX, spY, spZ}, 0.02, 0.02, 8, 0, false, true, true)
		mambAddCylinderOriented(r.chrome, mambVec3{spX, spY, spZ - 0.07}, mambVec3{spX, spY, spZ + 0.05}, 0.055, 0.085, 12, 0, false, true, true)
		mambAddCylinderOriented(r.lightWhite, mambVec3{spX, spY, spZ + 0.045}, mambVec3{spX, spY, spZ + 0.065}, 0.075, 0.075, 12, 0, false, false, true)
	}

	// Iconic roof red cherry-beacon dome on chrome pedestal flanked by dual chrome roof sirens.
	beaconZ := aPillarZ - L*0.08
	beaconBaseY := roofY + H*0.03
	mambAddCylinderOriented(r.chrome, mambVec3{0, beaconBaseY, beaconZ}, mambVec3{0, beaconBaseY + H*0.045, beaconZ}, 0.13, 0.11, segs, 0, false, false, true)
	mambAddDome(r.lightRed, mambVec3{0, beaconBaseY + H*0.045, beaconZ}, 0.105, H*0.075, 0.105, segs, 8)
	for _, sign := range []float64{-1, 1} {
		sx := sign * W * 0.24
		mambAddCylinderOriented(r.chrome, mambVec3{sx, beaconBaseY + 0.06, beaconZ - 0.16}, mambVec3{sx, beaconBaseY + 0.06, beaconZ + 0.12}, 0.045, 0.075, 12, 0, false, true, true)
		mambAddDome(r.lightRed, mambVec3{sx, beaconBaseY + 0.06, beaconZ + 0.12}, 0.065, 0.065, 0.05, 12, 5)
	}

	// Rear tailgate/door opening with doorOpen.
	doorH := (roofY - floorY) * 0.72
	doorW := W * 0.36
	mambAddBox(r.tire, 0, floorY+doorH*0.5+0.05, rearZ+0.08, W*0.74, doorH*0.90, 0.08)
	mambAddRearDoubleDoors(r, rearZ+0.02, floorY+0.08, doorH, doorW, cfg.doorOpen, true, false)

	// 4 retro wheels with gleaming chrome hubcaps.
	wheelW := wr * 0.48
	trackX := W*0.5 - wheelW*0.46
	for _, zPos := range []float64{frontAxleZ, rearAxleZ} {
		for _, sign := range []float64{-1, 1} {
			mambAddWheel(r.tire, r.chrome, sign*trackX, wr, zPos, wr, wheelW, segs, false, rng)
		}
	}
}

// mambBuildCyberpunk constructs an armored futuristic Trauma-Team VTOL hover-ambulance with ducted tilt-thrusters,
// glowing red/white medical holo-cross, and hydraulic rear drop-ramp.
func mambBuildCyberpunk(cfg mambNormalizedOpts, rng *mambRNG, r *mambRig) {
	L, W, H := cfg.length, cfg.width, cfg.height
	thrusterR := math.Min(cfg.wheelRadius*0.95, math.Min(H*0.24, W*0.22))
	segs := cfg.segments

	halfL := L * 0.5
	skidH := H * 0.14
	bellyY := skidH + H*0.06
	midY := bellyY + (H-bellyY)*0.48
	roofY := H - H*0.05

	rearZ := -halfL + L*0.08
	cabinFrontZ := halfL - L*0.28
	noseZ := halfL - L*0.02

	// Armored landing skids grounded at Y = 0.
	for _, sign := range []float64{-1, 1} {
		skX := sign * W * 0.34
		mambAddBox(r.tire, skX, 0.04, 0, 0.12, 0.08, L*0.64)
		// Struts connecting skids to armored belly.
		for _, sz := range []float64{-L * 0.22, L * 0.22} {
			mambAddCylinderOriented(r.chrome, mambVec3{skX, 0.06, sz}, mambVec3{sign * W * 0.26, bellyY + 0.04, sz}, 0.045, 0.045, 8, 0, false, true, true)
		}
	}

	// Faceted armored AV fuselage (lower chine + upper stealth carapace + forward visor cockpit).
	mambAddTrapezoidZ(r.stripe, rearZ, cabinFrontZ, bellyY, midY, W*0.66, W*0.78, bellyY, midY, W*0.68, W*0.80)
	mambAddTrapezoidZ(r.paint, rearZ, cabinFrontZ, midY, roofY, W*0.78, W*0.62, midY, roofY, W*0.80, W*0.64)
	// Forward faceted cockpit & chin sensor pod.
	mambAddTrapezoidZ(r.paint, cabinFrontZ, noseZ, bellyY+0.08, midY, W*0.78, W*0.80, bellyY+0.24, midY*0.90, W*0.44, W*0.52)
	mambAddTrapezoidZ(r.glass, cabinFrontZ, noseZ-L*0.04, midY-0.06, roofY-0.06, W*0.76, W*0.60, midY*0.90, midY*0.96, W*0.48, W*0.46)
	// Chin sensor turret & twin forward searchlights.
	mambAddCylinderOriented(r.tire, mambVec3{0, bellyY + 0.06, noseZ - L*0.10}, mambVec3{0, bellyY + 0.22, noseZ - L*0.10}, 0.16, 0.14, 12, 0, false, true, true)
	for _, sign := range []float64{-1, 1} {
		mambAddBox(r.lightWhite, sign*W*0.18, bellyY+0.32, noseZ+0.01, 0.14, 0.06, 0.05)
	}

	// Dorsal spine & glowing emergency beacon strip.
	mambAddBox(r.stripe, 0, roofY+0.04, -L*0.04, W*0.24, 0.08, L*0.54)
	mambAddBox(r.lightRed, 0, roofY+0.09, L*0.14, W*0.36, 0.05, 0.16)
	mambAddBox(r.lightWhite, 0, roofY+0.09, L*0.05, W*0.28, 0.04, 0.10)
	mambAddBox(r.lightRed, 0, roofY+0.09, -L*0.24, W*0.36, 0.05, 0.16)

	// 4 outrigger arms with ducted VTOL tilt-thrusters (2 forward, 2 aft).
	thrusterTilt := 0.12 + (rng.Float64()-0.5)*0.08
	for _, tz := range []float64{L * 0.20, -L * 0.24} {
		for _, sign := range []float64{-1, 1} {
			armInner := mambVec3{sign * W * 0.36, midY, tz}
			armOuter := mambVec3{sign * (W*0.5 + thrusterR*0.55), midY, tz}
			// Armored outrigger pylon.
			mambAddBox(r.stripe, 0.5*(armInner.x+armOuter.x), midY, tz, math.Abs(armOuter.x-armInner.x), 0.18, 0.32)

			// Tilted thruster axis (mostly vertical, slightly canted backward for forward thrust).
			axis := mambUnit(mambVec3{0, math.Cos(thrusterTilt), -math.Sin(thrusterTilt)})
			nacelleH := thrusterR * 1.15
			pTop := mambAdd(armOuter, mambScale(axis, nacelleH*0.5))
			pBot := mambAdd(armOuter, mambScale(axis, -nacelleH*0.5))
			// Outer armored shroud + metallic lip rings.
			mambAddCylinderOriented(r.paint, pBot, pTop, thrusterR*1.04, thrusterR*0.96, segs, 0, false, false, false)
			mambAddTorusOriented(r.chrome, pTop, axis, thrusterR*0.96, thrusterR*0.10, segs, 8)
			mambAddTorusOriented(r.chrome, pBot, axis, thrusterR*1.02, thrusterR*0.10, segs, 8)
			// Inner glowing hover thruster core.
			mambAddCylinderOriented(r.lightWhite, mambAdd(pBot, mambScale(axis, nacelleH*0.15)), mambAdd(pBot, mambScale(axis, nacelleH*0.42)), thrusterR*0.76, thrusterR*0.64, segs, 0, false, true, true)
			mambAddCylinderOriented(r.lightRed, pBot, mambAdd(pBot, mambScale(axis, nacelleH*0.18)), thrusterR*0.80, thrusterR*0.76, segs, 0, false, true, false)
		}
	}

	// Glowing red/white medical holo-crosses on flanks and dorsal roof.
	holoSize := math.Min(H*0.26, L*0.12)
	for _, sign := range []float64{-1, 1} {
		// White illuminated backing frame + glowing red holo-cross floating slightly proud.
		mambAddBox(r.lightWhite, sign*(W*0.405), midY+0.12, -L*0.02, 0.018, holoSize*1.12, holoSize*1.12)
		mambAddMedicalCross(r.cross,
			mambVec3{sign * (W * 0.422), midY + 0.12, -L * 0.02},
			mambVec3{sign, 0, 0}, mambVec3{0, 1, 0},
			holoSize*0.86, holoSize*0.28, 0.024)
		// Side neon perimeter trim strip.
		mambAddBox(r.lightRed, sign*(W*0.40), midY-0.16, -L*0.02, 0.02, 0.04, L*0.58)
	}
	// Dorsal holo-cross.
	mambAddMedicalCross(r.cross,
		mambVec3{0, roofY + 0.10, -L * 0.04},
		mambVec3{0, 1, 0}, mambVec3{0, 0, 1},
		W*0.42, W*0.13, 0.025)

	// Hydraulic rear armored drop-ramp hinged at bottom edge (drops down with doorOpen).
	rampW := W * 0.54
	rampH := (roofY - bellyY) * 0.72
	// Interior bay dark backing + illuminated bay frame.
	mambAddBox(r.tire, 0, bellyY+rampH*0.5+0.04, rearZ+0.06, rampW*0.96, rampH*0.92, 0.08)
	mambAddBox(r.lightWhite, 0, bellyY+rampH+0.04, rearZ-0.01, rampW*0.80, 0.04, 0.04)

	// Ramp rotation around X-axis at bottom hinge (y = bellyY, z = rearZ).
	// doorOpen = 0 => upright (angle = 0); doorOpen = 1 => lowered to ground (~78 deg).
	rampAngle := cfg.doorOpen * (78.0 * math.Pi / 180.0)
	upDir := mambVec3{0, math.Cos(rampAngle), -math.Sin(rampAngle)}
	outDir := mambVec3{0, -math.Sin(rampAngle), -math.Cos(rampAngle)}
	rightDir := mambVec3{1, 0, 0}
	hinge := mambVec3{0, bellyY + 0.04, rearZ}
	rampCenter := mambAdd(hinge, mambAdd(mambScale(upDir, rampH*0.5), mambScale(outDir, 0.04)))
	mambAddOrientedBox(r.stripe, rampCenter, rightDir, upDir, outDir, rampW, rampH, 0.08)
	// Ramp traction treads.
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		tc := mambAdd(hinge, mambAdd(mambScale(upDir, rampH*frac), mambScale(outDir, 0.005)))
		mambAddOrientedBox(r.chrome, tc, rightDir, upDir, outDir, rampW*0.86, 0.04, 0.03)
	}
}

// mambAddRearDoubleDoors builds hinged left/right rear loading doors that swing open by doorOpen in [0, 1].
func mambAddRearDoubleDoors(r *mambRig, zRear, yBot, doorH, doorW, doorOpen float64, withGlass, withCross bool) {
	openAngle := doorOpen * (110.0 * math.Pi / 180.0)
	thickness := 0.055
	for _, sign := range []float64{-1, 1} {
		// Hinge at x = sign * doorW, z = zRear.
		// When closed (angle=0), door extends inward from hinge toward x = 0.
		// When swinging open, door rotates outward toward -Z.
		theta := openAngle
		inwardDir := mambVec3{-sign * math.Cos(theta), 0, -math.Sin(theta)}
		outwardNormal := mambVec3{-sign * math.Sin(theta), 0, -math.Cos(theta)}
		upDir := mambVec3{0, 1, 0}

		hinge := mambVec3{sign * doorW, yBot + doorH*0.5, zRear}
		center := mambAdd(hinge, mambAdd(mambScale(inwardDir, doorW*0.485), mambScale(outwardNormal, thickness*0.5)))

		mambAddOrientedBox(r.paint, center, inwardDir, upDir, outwardNormal, doorW*0.97, doorH, thickness)
		// Chrome handle near inner seam.
		handlePos := mambAdd(hinge, mambAdd(mambScale(inwardDir, doorW*0.86), mambScale(outwardNormal, thickness+0.015)))
		mambAddOrientedBox(r.chrome, handlePos, inwardDir, upDir, outwardNormal, 0.04, 0.14, 0.03)
		// Horizontal stripe band on lower door.
		stripePos := mambAdd(center, mambAdd(mambScale(upDir, -doorH*0.14), mambScale(outwardNormal, thickness*0.5+0.006)))
		mambAddOrientedBox(r.stripe, stripePos, inwardDir, upDir, outwardNormal, doorW*0.94, doorH*0.15, 0.014)

		if withGlass {
			glassPos := mambAdd(center, mambAdd(mambScale(upDir, doorH*0.24), mambScale(outwardNormal, thickness*0.5+0.006)))
			mambAddOrientedBox(r.glass, glassPos, inwardDir, upDir, outwardNormal, doorW*0.66, doorH*0.32, 0.014)
		}
		if withCross && sign > 0 {
			// Small raised medical cross on the right rear door.
			crossPos := mambAdd(center, mambAdd(mambScale(upDir, -doorH*0.02), mambScale(outwardNormal, thickness*0.5+0.014)))
			cs := math.Min(doorW*0.46, doorH*0.24)
			mambAddMedicalCross(r.cross, crossPos, outwardNormal, upDir, cs, cs*0.30, 0.018)
		}
	}
}

// mambAddLightbar builds a roof emergency lightbar with mounting feet, red/blue outer pods, and white center pod.
func mambAddLightbar(chrome, primaryLight, whiteLight *mambSubmesh, baseY, z, width, height, depth float64, segs int, curved bool) {
	// Mounting brackets.
	for _, sign := range []float64{-1, 1} {
		mambAddBox(chrome, sign*width*0.38, baseY+height*0.18, z, 0.08, height*0.36, depth*0.65)
	}
	barY := baseY + height*0.62
	// Center white strobe pod.
	mambAddBox(whiteLight, 0, barY, z, width*0.28, height*0.72, depth*0.92)
	// Outer primary red/blue strobe pods.
	for _, sign := range []float64{-1, 1} {
		px := sign * width * 0.32
		mambAddBox(primaryLight, px, barY, z, width*0.34, height*0.74, depth)
		if curved {
			// Rounded aerodynamic endcaps.
			mambAddCylinderOriented(primaryLight,
				mambVec3{sign * width * 0.49, barY - height*0.36, z},
				mambVec3{sign * width * 0.49, barY + height*0.36, z},
				depth*0.5, depth*0.46, segs/2+4, 0, false, true, true)
		}
	}
	// Thin metallic top/bottom trim frame.
	mambAddBox(chrome, 0, barY-height*0.38, z, width*0.98, 0.018, depth*0.96)
}

// mambAddWheel constructs a tire + metallic rim + lug nuts wheel assembly centered at (cx, cy, cz) with axle along X.
func mambAddWheel(tire, chrome *mambSubmesh, cx, cy, cz, radius, width float64, segs int, offroad bool, rng *mambRNG) {
	rot := rng.Float64() * (2.0 * math.Pi / 6.0)
	p0 := mambVec3{cx - width*0.5, cy, cz}
	p1 := mambVec3{cx + width*0.5, cy, cz}
	// Outer rubber tire barrel.
	mambAddCylinderOriented(tire, p0, p1, radius, radius, segs, rot, false, true, true)
	// Rounded tire sidewall shoulders.
	for _, s := range []float64{-1, 1} {
		mambAddTorusOriented(tire, mambVec3{cx + s*width*0.36, cy, cz}, mambVec3{1, 0, 0}, radius*0.84, width*0.14, segs, 6)
	}
	// Metallic rim & recessed hub cap.
	rimR := radius * 0.56
	mambAddCylinderOriented(chrome,
		mambVec3{cx - width*0.53, cy, cz},
		mambVec3{cx + width*0.53, cy, cz},
		rimR, rimR, segs, rot, false, true, true)
	// Center hub boss.
	mambAddCylinderOriented(chrome,
		mambVec3{cx - width*0.56, cy, cz},
		mambVec3{cx + width*0.56, cy, cz},
		rimR*0.34, rimR*0.34, 10, rot, false, true, true)

	// Optional chunky off-road tread lugs for military 4x4 preset.
	if offroad {
		lugCount := segs
		if lugCount > 24 {
			lugCount = 24
		}
		for i := 0; i < lugCount; i++ {
			a := rot + 2.0*math.Pi*float64(i)/float64(lugCount)
			radDir := mambVec3{0, math.Cos(a), math.Sin(a)}
			tanDir := mambVec3{0, -math.Sin(a), math.Cos(a)}
			lugCenter := mambVec3{cx, cy + radDir.y*(radius+0.015), cz + radDir.z*(radius+0.015)}
			mambAddOrientedBox(tire, lugCenter, mambVec3{1, 0, 0}, radDir, tanDir, width*0.90, 0.036, 2.0*math.Pi*radius/float64(lugCount)*0.48)
		}
	}
}

// mambAddMedicalCross adds a bold raised 3D plus-shaped medical cross centered at center with outward normal and up axis.
func mambAddMedicalCross(m *mambSubmesh, center, normal, up mambVec3, size, barThick, depth float64) {
	n := mambUnit(normal)
	u := mambUnit(mambSub(up, mambScale(n, mambDot(up, n))))
	r := mambUnit(mambCross(u, n))
	// Vertical bar.
	mambAddOrientedBox(m, center, r, u, n, barThick, size, depth)
	// Horizontal bar (slightly thinner depth by 1e-4 to avoid coplanar z-fighting).
	mambAddOrientedBox(m, center, r, u, n, size, barThick, depth*0.98)
}

// mambSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mambSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mambSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mambNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mambSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mambSubmesh) AddQuad(a, b, c, d mambVec3) {
	nx, ny, nz := mambTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mambVec3 struct {
	x, y, z float64
}

func mambAdd(a, b mambVec3) mambVec3 { return mambVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mambSub(a, b mambVec3) mambVec3 { return mambVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mambScale(a mambVec3, s float64) mambVec3 { return mambVec3{a.x * s, a.y * s, a.z * s} }

func mambDot(a, b mambVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mambCross(a, b mambVec3) mambVec3 {
	return mambVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mambUnit(a mambVec3) mambVec3 {
	nx, ny, nz := mambNormalize3(a.x, a.y, a.z)
	return mambVec3{nx, ny, nz}
}

func mambOrthoBasis(axis mambVec3) (mambVec3, mambVec3, mambVec3) {
	w := mambUnit(axis)
	ref := mambVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mambVec3{1, 0, 0}
	}
	u := mambUnit(mambCross(ref, w))
	v := mambUnit(mambCross(w, u))
	return u, v, w
}

// mambAddBox adds an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mambAddBox(m *mambSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mambAddOrientedBox(m, mambVec3{cx, cy, cz}, mambVec3{1, 0, 0}, mambVec3{0, 1, 0}, mambVec3{0, 0, 1}, sx, sy, sz)
}

// mambAddOrientedBox adds a box oriented by orthonormal axes (ux, uy, uz) with extents (sx, sy, sz).
func mambAddOrientedBox(m *mambSubmesh, center, ux, uy, uz mambVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	// Ensure right-handed frame so face winding is always outward.
	if mambDot(mambCross(ux, uy), uz) < 0 {
		uz = mambScale(uz, -1)
	}
	hx := mambScale(ux, sx*0.5)
	hy := mambScale(uy, sy*0.5)
	hz := mambScale(uz, sz*0.5)

	pt := func(ix, iy, iz float64) mambVec3 {
		return mambAdd(center, mambAdd(mambScale(hx, ix), mambAdd(mambScale(hy, iy), mambScale(hz, iz))))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// +Z front
	m.AddQuad(p001, p101, p111, p011)
	// -Z back
	m.AddQuad(p100, p000, p010, p110)
	// +X right
	m.AddQuad(p101, p100, p110, p111)
	// -X left
	m.AddQuad(p000, p001, p011, p010)
	// +Y top
	m.AddQuad(p011, p111, p110, p010)
	// -Y bottom
	m.AddQuad(p000, p100, p101, p001)
}

// mambAddTrapezoidZ adds a 6-sided tapered prism extending from z0 to z1 (with z1 > z0).
func mambAddTrapezoidZ(m *mambSubmesh, z0, z1, yBot0, yTop0, wBot0, wTop0, yBot1, yTop1, wBot1, wTop1 float64) {
	if z1 <= z0+1e-8 {
		return
	}
	p000 := mambVec3{-wBot0 * 0.5, yBot0, z0}
	p100 := mambVec3{wBot0 * 0.5, yBot0, z0}
	p110 := mambVec3{wTop0 * 0.5, yTop0, z0}
	p010 := mambVec3{-wTop0 * 0.5, yTop0, z0}

	p001 := mambVec3{-wBot1 * 0.5, yBot1, z1}
	p101 := mambVec3{wBot1 * 0.5, yBot1, z1}
	p111 := mambVec3{wTop1 * 0.5, yTop1, z1}
	p011 := mambVec3{-wTop1 * 0.5, yTop1, z1}

	// +Z front
	m.AddQuad(p001, p101, p111, p011)
	// -Z back
	m.AddQuad(p100, p000, p010, p110)
	// +X right
	m.AddQuad(p101, p100, p110, p111)
	// -X left
	m.AddQuad(p000, p001, p011, p010)
	// +Y top
	m.AddQuad(p011, p111, p110, p010)
	// -Y bottom
	m.AddQuad(p000, p100, p101, p001)
}

// mambAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mambAddCylinderOriented(m *mambSubmesh, p0, p1 mambVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mambSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mambOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mambVec3, rad, angle float64) mambVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mambAdd(base, mambAdd(mambScale(uAxis, rad*c), mambScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mambVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mambAdd(mambScale(uAxis, c), mambScale(vAxis, s))
		return mambUnit(mambAdd(mambScale(radDir, nr), mambScale(wAxis, nw)))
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
		nStart := mambScale(wAxis, -1)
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

// mambAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mambAddTorusOriented(m *mambSubmesh, center, axis mambVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mambOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mambVec3, mambVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mambAdd(mambScale(uAxis, ca), mambScale(vAxis, sa))
		n := mambUnit(mambAdd(mambScale(radDir, cb), mambScale(wAxis, sb)))
		p := mambAdd(center, mambAdd(mambScale(radDir, majorR+minorR*cb), mambScale(wAxis, minorR*sb)))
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

// mambAddDome builds an upper-hemisphere ellipsoidal dome centered at center with radii (rx, ry, rz).
func mambAddDome(m *mambSubmesh, center mambVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 6 || rings < 2 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	evalPtNorm := func(phi, theta float64) (mambVec3, mambVec3) {
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		p := mambVec3{
			x: center.x + rx*cp*ct,
			y: center.y + ry*sp,
			z: center.z + rz*cp*st,
		}
		n := mambUnit(mambVec3{cp * ct / rx, sp / ry, cp * st / rz})
		return p, n
	}

	for r := 0; r < rings; r++ {
		p0 := 0.5 * math.Pi * float64(r) / float64(rings)
		p1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			a, na := evalPtNorm(p0, t0)
			b, nb := evalPtNorm(p0, t1)
			c, nc := evalPtNorm(p1, t1)
			d, nd := evalPtNorm(p1, t0)

			va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0)
			vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0)
			vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1)
			vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1)

			m.AddTri(va, vd, vc)
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

func mambTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mambNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mambNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mambRNG struct {
	state uint64
}

func mambNewRNG(seed int64) *mambRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mambRNG{state: s}
}

func (r *mambRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mambRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mambCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mambCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mambCleanZero(v[0]), mambCleanZero(v[1]), mambCleanZero(v[2])}
}

func mambIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mambParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mambSRGBToLinear(float64(r) / 255.0),
		mambSRGBToLinear(float64(g) / 255.0),
		mambSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mambSRGBToLinear(c float64) float64 {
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

func mambWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshambulance-*.tmp")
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
