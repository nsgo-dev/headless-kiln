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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mfrkDefaultPreset    = "warehouse"
	mfrkDefaultSegments  = 20
	mfrkDefaultSeed      = int64(1)
	mfrkDefaultTiltAngle = -2.0

	mfrkMinSegments = 8
	mfrkMaxSegments = 64
	mfrkMinTiltDeg  = -20.0
	mfrkMaxTiltDeg  = 20.0
)

// MeshForkliftOptions configures BuildMeshForklift and WriteMeshForkliftGLB.
type MeshForkliftOptions struct {
	Preset     string
	Length     float64
	Width      float64
	Height     float64
	MastHeight float64
	ForkHeight float64
	ForkSpread float64
	TiltAngle  float64
	Segments   int
	Seed       int64
	PaintColor string
	SteelColor string
	TireColor  string
	SeatColor  string
	LightColor string
}

// DefaultMeshForkliftOptions returns the default industrial forklift generator options.
func DefaultMeshForkliftOptions() MeshForkliftOptions {
	return MeshForkliftOptions{
		Preset:    mfrkDefaultPreset,
		TiltAngle: mfrkDefaultTiltAngle,
		Segments:  mfrkDefaultSegments,
		Seed:      mfrkDefaultSeed,
	}
}

// MeshForkliftPresets returns the supported forklift preset names.
func MeshForkliftPresets() []string {
	return []string{"warehouse", "reach", "terrain", "container", "pallet"}
}

// MeshForkliftReport summarizes a BuildMeshForklift or WriteMeshForkliftGLB run.
type MeshForkliftReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	MastHeight float64    `json:"mastHeight"`
	ForkHeight float64    `json:"forkHeight"`
	ForkSpread float64    `json:"forkSpread"`
	TiltAngle  float64    `json:"tiltAngle"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Bytes      int        `json:"bytes,omitempty"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mfrkPresetSpec struct {
	length     float64
	width      float64
	height     float64
	mastHeight float64
	forkHeight float64
	forkSpread float64
	paintHex   string
	steelHex   string
	tireHex    string
	seatHex    string
	lightHex   string
}

func mfrkPresetDefaults(preset string) (mfrkPresetSpec, bool) {
	switch preset {
	case "warehouse":
		return mfrkPresetSpec{
			length:     2.35,
			width:      1.16,
			height:     2.12,
			mastHeight: 2.25,
			forkHeight: 0.12,
			forkSpread: 0.52,
			paintHex:   "#e8a818",
			steelHex:   "#2c3138",
			tireHex:    "#1c1e22",
			seatHex:    "#26282c",
			lightHex:   "#ffaa18",
		}, true
	case "reach":
		return mfrkPresetSpec{
			length:     1.95,
			width:      1.08,
			height:     2.28,
			mastHeight: 3.10,
			forkHeight: 0.14,
			forkSpread: 0.48,
			paintHex:   "#d9581c",
			steelHex:   "#30363e",
			tireHex:    "#202226",
			seatHex:    "#2a2c30",
			lightHex:   "#ffb820",
		}, true
	case "terrain":
		return mfrkPresetSpec{
			length:     3.10,
			width:      1.78,
			height:     2.48,
			mastHeight: 2.85,
			forkHeight: 0.22,
			forkSpread: 0.84,
			paintHex:   "#d89614",
			steelHex:   "#2a2d32",
			tireHex:    "#191b1e",
			seatHex:    "#2c2824",
			lightHex:   "#ffd24a",
		}, true
	case "container":
		return mfrkPresetSpec{
			length:     4.80,
			width:      2.45,
			height:     3.15,
			mastHeight: 4.20,
			forkHeight: 0.30,
			forkSpread: 1.45,
			paintHex:   "#c83424",
			steelHex:   "#24282e",
			tireHex:    "#181a1d",
			seatHex:    "#232528",
			lightHex:   "#ff9c14",
		}, true
	case "pallet":
		return mfrkPresetSpec{
			length:     1.55,
			width:      0.82,
			height:     1.38,
			mastHeight: 1.85,
			forkHeight: 0.09,
			forkSpread: 0.42,
			paintHex:   "#2878c4",
			steelHex:   "#323840",
			tireHex:    "#222428",
			seatHex:    "#282a2e",
			lightHex:   "#ffaa18",
		}, true
	default:
		return mfrkPresetSpec{}, false
	}
}

type mfrkNormalizedOpts struct {
	preset     string
	length     float64
	width      float64
	height     float64
	mastHeight float64
	forkHeight float64
	forkSpread float64
	tiltAngle  float64
	segments   int
	seed       int64
	paintColor [3]float64
	steelColor [3]float64
	tireColor  [3]float64
	seatColor  [3]float64
	lightColor [3]float64
}

func mfrkNormalizeOptions(opts MeshForkliftOptions) (mfrkNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfrkDefaultPreset
	}
	spec, ok := mfrkPresetDefaults(preset)
	if !ok {
		return mfrkNormalizedOpts{}, fmt.Errorf("gen mesh forklift: unsupported preset %q (want warehouse, reach, terrain, container, or pallet)", opts.Preset)
	}

	resolvePos := func(name string, v, def float64) (float64, error) {
		if !mfrkIsFinite(v) || v < 0 {
			return 0, fmt.Errorf("gen mesh forklift: %s must be finite and >= 0, got %v", name, v)
		}
		if v == 0 {
			return def, nil
		}
		return v, nil
	}

	length, err := resolvePos("length", opts.Length, spec.length)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	width, err := resolvePos("width", opts.Width, spec.width)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	height, err := resolvePos("height", opts.Height, spec.height)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	mastHeight, err := resolvePos("mast-height", opts.MastHeight, spec.mastHeight)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	forkHeight, err := resolvePos("fork-height", opts.ForkHeight, spec.forkHeight)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	forkSpread, err := resolvePos("fork-spread", opts.ForkSpread, spec.forkSpread)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}

	maxForkH := mastHeight * 0.85
	if forkHeight > maxForkH {
		forkHeight = maxForkH
	}
	maxSpread := width * 0.88
	if forkSpread > maxSpread {
		forkSpread = maxSpread
	}

	if !mfrkIsFinite(opts.TiltAngle) || opts.TiltAngle < mfrkMinTiltDeg || opts.TiltAngle > mfrkMaxTiltDeg {
		return mfrkNormalizedOpts{}, fmt.Errorf("gen mesh forklift: tilt-angle must be in [%.0f, %.0f], got %v", mfrkMinTiltDeg, mfrkMaxTiltDeg, opts.TiltAngle)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mfrkDefaultSegments
	}
	if segments < mfrkMinSegments || segments > mfrkMaxSegments {
		return mfrkNormalizedOpts{}, fmt.Errorf("gen mesh forklift: segments must be in [%d, %d], got %d", mfrkMinSegments, mfrkMaxSegments, segments)
	}

	resolveColor := func(name, raw, def string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mfrkParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	paintColor, err := resolveColor("paint-color", opts.PaintColor, spec.paintHex)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	steelColor, err := resolveColor("steel-color", opts.SteelColor, spec.steelHex)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	tireColor, err := resolveColor("tire-color", opts.TireColor, spec.tireHex)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	seatColor, err := resolveColor("seat-color", opts.SeatColor, spec.seatHex)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}
	lightColor, err := resolveColor("light-color", opts.LightColor, spec.lightHex)
	if err != nil {
		return mfrkNormalizedOpts{}, err
	}

	return mfrkNormalizedOpts{
		preset:     preset,
		length:     length,
		width:      width,
		height:     height,
		mastHeight: mastHeight,
		forkHeight: forkHeight,
		forkSpread: forkSpread,
		tiltAngle:  opts.TiltAngle,
		segments:   segments,
		seed:       opts.Seed,
		paintColor: paintColor,
		steelColor: steelColor,
		tireColor:  tireColor,
		seatColor:  seatColor,
		lightColor: lightColor,
	}, nil
}

type mfrkMeshSet struct {
	paint  *mfrkSubmesh
	steel  *mfrkSubmesh
	tire   *mfrkSubmesh
	seat   *mfrkSubmesh
	chrome *mfrkSubmesh
	light  *mfrkSubmesh
}

// BuildMeshForklift constructs a deterministic procedural industrial forklift vehicle prop model.
func BuildMeshForklift(opts MeshForkliftOptions) (*scenemodel.Built, MeshForkliftReport, error) {
	cfg, err := mfrkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshForkliftReport{}, err
	}

	ms := &mfrkMeshSet{
		paint:  &mfrkSubmesh{},
		steel:  &mfrkSubmesh{},
		tire:   &mfrkSubmesh{},
		seat:   &mfrkSubmesh{},
		chrome: &mfrkSubmesh{},
		light:  &mfrkSubmesh{},
	}
	rng := mfrkNewRNG(cfg.seed)

	switch cfg.preset {
	case "warehouse":
		mfrkBuildWarehouse(cfg, rng, ms)
	case "reach":
		mfrkBuildReach(cfg, rng, ms)
	case "terrain":
		mfrkBuildTerrain(cfg, rng, ms)
	case "container":
		mfrkBuildContainer(cfg, rng, ms)
	case "pallet":
		mfrkBuildPallet(cfg, rng, ms)
	}

	// Ensure exact grounding at Y = 0 across all submeshes.
	minY := math.Inf(1)
	allSubs := []*mfrkSubmesh{ms.paint, ms.steel, ms.tire, ms.seat, ms.chrome, ms.light}
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	paintMat := scenemodel.Material{
		Name: "forklift_paint",
		BaseColor: math3d.Vec4{
			X: float32(cfg.paintColor[0]),
			Y: float32(cfg.paintColor[1]),
			Z: float32(cfg.paintColor[2]),
			W: 1.0,
		},
		Roughness: 0.36,
		Metallic:  0.18,
	}
	steelMat := scenemodel.Material{
		Name: "forklift_steel",
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: 0.42,
		Metallic:  0.78,
	}
	tireMat := scenemodel.Material{
		Name: "forklift_tire",
		BaseColor: math3d.Vec4{
			X: float32(cfg.tireColor[0]),
			Y: float32(cfg.tireColor[1]),
			Z: float32(cfg.tireColor[2]),
			W: 1.0,
		},
		Roughness: 0.88,
		Metallic:  0.04,
	}
	seatMat := scenemodel.Material{
		Name: "forklift_seat",
		BaseColor: math3d.Vec4{
			X: float32(cfg.seatColor[0]),
			Y: float32(cfg.seatColor[1]),
			Z: float32(cfg.seatColor[2]),
			W: 1.0,
		},
		Roughness: 0.72,
		Metallic:  0.06,
	}
	chromeMat := scenemodel.Material{
		Name: "forklift_chrome",
		BaseColor: math3d.Vec4{
			X: 0.82,
			Y: 0.85,
			Z: 0.88,
			W: 1.0,
		},
		Roughness: 0.14,
		Metallic:  0.95,
	}
	lightMat := scenemodel.Material{
		Name: "forklift_light",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.lightColor[0] * 1.8),
			Y: float32(cfg.lightColor[1] * 1.8),
			Z: float32(cfg.lightColor[2] * 1.8),
		},
		Roughness: 0.18,
		Metallic:  0.05,
	}

	entries := []struct {
		sm  *mfrkSubmesh
		mat scenemodel.Material
	}{
		{ms.paint, paintMat},
		{ms.steel, steelMat},
		{ms.tire, tireMat},
		{ms.seat, seatMat},
		{ms.chrome, chromeMat},
		{ms.light, lightMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("forklift")
	if err := root.AddChild(node); err != nil {
		return nil, MeshForkliftReport{}, fmt.Errorf("gen mesh forklift: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"forklift": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "forklift",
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

	rep := MeshForkliftReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		MastHeight: cfg.mastHeight,
		ForkHeight: cfg.forkHeight,
		ForkSpread: cfg.forkSpread,
		TiltAngle:  cfg.tiltAngle,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mfrkCleanVec3(bMin),
		BoundsMax:  mfrkCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshForkliftGLB generates a procedural forklift prop and writes it atomically to outPath.
func WriteMeshForkliftGLB(outPath string, opts MeshForkliftOptions) (MeshForkliftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshForkliftReport{}, errors.New("gen mesh forklift: output path is required")
	}

	built, rep, err := BuildMeshForklift(opts)
	if err != nil {
		return MeshForkliftReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshForkliftReport{}, fmt.Errorf("gen mesh forklift: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshForkliftReport{}, fmt.Errorf("gen mesh forklift: mkdir: %w", err)
	}
	if err := mfrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshForkliftReport{}, fmt.Errorf("gen mesh forklift: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Preset builders ---

// mfrkBuildWarehouse constructs a classic yellow/orange counterbalance warehouse forklift.
func mfrkBuildWarehouse(cfg mfrkNormalizedOpts, rng *mfrkRNG, ms *mfrkMeshSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	frontR := math.Min(0.28*H*0.65, 0.30)
	if frontR < 0.22 {
		frontR = 0.22
	}
	rearR := frontR * 0.78
	frontTireW := W * 0.17
	rearTireW := W * 0.14

	// Chassis spans roughly from -0.52*L to +0.34*L; forks extend forward past +0.34*L.
	rearZ := -0.50 * L
	frontAxleZ := 0.24 * L
	rearAxleZ := -0.34 * L
	chassisBottomY := frontR * 0.56
	deckY := frontR*1.45 + 0.08
	bodyW := W * 0.82

	// Lower steel underframe & axles.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.07, -0.06*L, bodyW*0.72, 0.14, 0.76*L)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.44, frontR, frontAxleZ}, mfrkVec3{W * 0.44, frontR, frontAxleZ}, 0.055, 0.055, 10, 0, false, true, true)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.42, rearR, rearAxleZ}, mfrkVec3{W * 0.42, rearR, rearAxleZ}, 0.045, 0.045, 10, 0, false, true, true)

	// Main painted side body panels & wheel arches.
	sideH := deckY - chassisBottomY
	mfrkAddBox(ms.paint, 0, chassisBottomY+sideH*0.5, -0.04*L, bodyW, sideH, 0.58*L)
	// Side step cutouts / entry steps.
	for _, sign := range []float64{-1, 1} {
		mfrkAddBox(ms.steel, sign*(bodyW*0.52), chassisBottomY+0.08, 0.02*L, 0.07, 0.04, 0.28*L)
		// Front fenders over drive tires.
		mfrkAddBox(ms.paint, sign*(W*0.40), frontR*1.92, frontAxleZ, frontTireW*1.12, 0.05, frontR*1.45)
	}

	// Rounded cast-iron rear counterweight block.
	cwTopY := deckY + 0.36*(H-deckY)
	cwDepth := 0.26 * L
	mfrkAddCounterweight(ms.paint, 0, chassisBottomY+0.02, rearZ+cwDepth*0.45, bodyW*1.04, cwTopY-chassisBottomY-0.02, cwDepth, segs)
	// Rear tow pin & rubber bumper strip.
	mfrkAddBox(ms.tire, 0, chassisBottomY+0.12, rearZ-cwDepth*0.32, bodyW*0.64, 0.08, 0.06)
	mfrkAddCylinder(ms.chrome, mfrkVec3{0, chassisBottomY + 0.16, rearZ - cwDepth*0.20}, mfrkVec3{0, chassisBottomY + 0.30, rearZ - cwDepth*0.20}, 0.022, 0.022, 8, 0, false, true, true)

	// Engine hood & operator floorboard.
	hoodY := deckY + 0.16
	mfrkAddBox(ms.paint, 0, deckY+0.08, -0.14*L, bodyW*0.76, 0.16, 0.36*L)
	mfrkAddBox(ms.seat, 0, deckY+0.02, 0.11*L, bodyW*0.72, 0.04, 0.24*L)

	// Operator seat, steering column, and hydraulic control levers.
	mfrkAddOperatorStation(ms, 0, hoodY, -0.12*L, 0.18*L, bodyW*0.55, segs, rng)

	// Open steel ROPS overhead safety guard cage.
	cageTopY := H - 0.08
	mfrkAddROPSCage(ms.steel, 0, deckY, cageTopY, -0.34*L, 0.24*L, bodyW*0.92, 0.042, false)

	// Rooftop amber safety beacon & front/rear lights.
	mfrkAddBeacon(ms.steel, ms.light, 0, cageTopY+0.025, -0.26*L, 0.052, 0.10, segs)
	for _, sign := range []float64{-1, 1} {
		// Front headlights mounted on ROPS front pillars.
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.48, cageTopY - 0.26, 0.25 * L}, mfrkVec3{0, 0, 1}, 0.055, 0.045, 0.05)
		// Rear taillights on counterweight.
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.36, cwTopY - 0.14, rearZ - cwDepth*0.26}, mfrkVec3{0, 0, -1}, 0.07, 0.04, 0.03)
	}

	// Solid rubber wheels (front drive + rear steer).
	wheelPhase := rng.Float64() * math.Pi * 2.0
	for _, sign := range []float64{-1, 1} {
		mfrkAddWheel(ms, mfrkVec3{sign * (W*0.5 - frontTireW*0.5), frontR, frontAxleZ}, frontR, frontTireW, segs, false, wheelPhase)
		mfrkAddWheel(ms, mfrkVec3{sign * (W*0.5 - rearTireW*0.5 - 0.03), rearR, rearAxleZ}, rearR, rearTireW, segs, false, wheelPhase+0.4)
	}

	// Front twin-rail hydraulic lifting mast, tilt cylinders, backrest carriage, and forged L-forks.
	mastBaseZ := frontAxleZ + frontR*0.62
	forkLen := math.Max(0.85, 0.44*L)
	mfrkAddMastAssembly(ms, mfrkMastParams{
		pivotY:       chassisBottomY + 0.10,
		baseZ:        mastBaseZ,
		mastHeight:   cfg.mastHeight,
		mastWidth:    bodyW * 0.68,
		railDepth:    0.11,
		railWidth:    0.065,
		stages:       2,
		tiltDeg:      cfg.tiltAngle,
		forkHeight:   cfg.forkHeight,
		forkSpread:   cfg.forkSpread,
		forkLength:   forkLen,
		forkWidth:    0.10,
		forkThick:    0.042,
		backrestH:    0.62,
		chassisTiltZ: 0.04 * L,
		chassisTiltY: deckY + 0.06,
		dualLiftCyl:  false,
		segs:         segs,
	})
}

// mfrkBuildReach constructs a compact electric stand-up narrow-aisle reach truck with tall telescoping mast and outrigger straddle legs.
func mfrkBuildReach(cfg mfrkNormalizedOpts, rng *mfrkRNG, ms *mfrkMeshSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	driveR := 0.16
	loadR := 0.10
	chassisBottomY := 0.07
	bodyW := W * 0.90
	rearZ := -0.46 * L
	frontBodyZ := 0.04 * L
	bodyLen := frontBodyZ - rearZ
	bodyMidZ := 0.5 * (rearZ + frontBodyZ)
	deckY := 0.92

	// Compact electric powerhead & battery compartment.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.06, bodyMidZ, bodyW*0.92, 0.12, bodyLen*0.95)
	mfrkAddBox(ms.paint, 0, chassisBottomY+0.42, bodyMidZ, bodyW, 0.72, bodyLen)
	// Battery pack top cover & ventilation louvers.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.80, bodyMidZ+0.06*L, bodyW*0.86, 0.08, bodyLen*0.52)

	// Stand-up operator compartment at rear-right with padded backrest & floor mat.
	mfrkAddBox(ms.seat, 0, chassisBottomY+0.14, rearZ+0.20*L, bodyW*0.62, 0.04, 0.28*L)
	mfrkAddBox(ms.seat, -bodyW*0.34, deckY+0.18, rearZ+0.22*L, 0.09, 0.42, 0.32*L)
	// Joystick control pod & steering tiller knob.
	mfrkAddCylinder(ms.steel, mfrkVec3{bodyW * 0.24, deckY - 0.10, frontBodyZ - 0.12*L}, mfrkVec3{bodyW * 0.24, deckY + 0.18, frontBodyZ - 0.16*L}, 0.025, 0.025, 8, 0, false, true, true)
	mfrkAddBox(ms.seat, bodyW*0.24, deckY+0.20, frontBodyZ-0.16*L, 0.14, 0.08, 0.16)
	mfrkAddCylinder(ms.chrome, mfrkVec3{bodyW * 0.24, deckY + 0.24, frontBodyZ - 0.14*L}, mfrkVec3{bodyW * 0.24, deckY + 0.34, frontBodyZ - 0.14*L}, 0.012, 0.015, 8, 0, false, true, true)

	// Forward outrigger straddle legs extending to +0.50*L with small dual load wheels.
	legLen := 0.48 * L
	legMidZ := frontBodyZ + legLen*0.5
	legX := W*0.5 - 0.075
	for _, sign := range []float64{-1, 1} {
		mfrkAddBox(ms.steel, sign*legX, loadR+0.04, legMidZ, 0.12, 0.11, legLen)
		mfrkAddBox(ms.paint, sign*legX, loadR+0.10, frontBodyZ+0.12*L, 0.13, 0.06, 0.24*L)
		// Front straddle load wheels.
		mfrkAddWheel(ms, mfrkVec3{sign * legX, loadR, frontBodyZ + legLen - 0.11}, loadR, 0.08, segs, false, rng.Float64()*math.Pi)
	}
	// Rear drive/caster wheels tucked under powerhead.
	for _, sign := range []float64{-1, 1} {
		mfrkAddWheel(ms, mfrkVec3{sign * (bodyW * 0.36), driveR, rearZ + 0.16*L}, driveR, 0.11, segs, false, rng.Float64()*math.Pi)
	}

	// Tall narrow overhead safety guard cage.
	cageTopY := H - 0.06
	mfrkAddROPSCage(ms.steel, 0, deckY-0.06, cageTopY, rearZ+0.08*L, frontBodyZ-0.04*L, bodyW*0.90, 0.038, false)
	mfrkAddBeacon(ms.steel, ms.light, 0, cageTopY+0.02, rearZ+0.16*L, 0.046, 0.09, segs)
	for _, sign := range []float64{-1, 1} {
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.42, cageTopY - 0.16, frontBodyZ}, mfrkVec3{0, 0, 1}, 0.05, 0.04, 0.045)
	}

	// Tall 3-stage telescoping narrow-aisle mast + scissor reach pantograph arms.
	mastBaseZ := frontBodyZ + 0.10
	mfrkAddMastAssembly(ms, mfrkMastParams{
		pivotY:       chassisBottomY + 0.08,
		baseZ:        mastBaseZ,
		mastHeight:   cfg.mastHeight,
		mastWidth:    bodyW * 0.64,
		railDepth:    0.10,
		railWidth:    0.058,
		stages:       3,
		tiltDeg:      cfg.tiltAngle,
		forkHeight:   cfg.forkHeight,
		forkSpread:   cfg.forkSpread,
		forkLength:   math.Max(0.95, 0.50*L),
		forkWidth:    0.095,
		forkThick:    0.038,
		backrestH:    0.72,
		chassisTiltZ: frontBodyZ - 0.18*L,
		chassisTiltY: deckY - 0.10,
		dualLiftCyl:  false,
		segs:         segs,
	})
}

// mfrkBuildTerrain constructs a heavy rough-terrain construction forklift with knobby tires, high clearance, enclosed cab, and floodlights.
func mfrkBuildTerrain(cfg mfrkNormalizedOpts, rng *mfrkRNG, ms *mfrkMeshSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	frontR := math.Min(0.46, 0.22*H)
	rearR := frontR * 0.78
	frontTireW := W * 0.21
	rearTireW := W * 0.17

	rearZ := -0.48 * L
	frontAxleZ := 0.24 * L
	rearAxleZ := -0.32 * L
	// High ground clearance for rough terrain.
	chassisBottomY := frontR * 0.78
	deckY := frontR*1.65 + 0.16
	bodyW := W * 0.68

	// Heavy tubular steel chassis & differential axles.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.11, -0.05*L, bodyW*0.86, 0.22, 0.78*L)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.44, frontR, frontAxleZ}, mfrkVec3{W * 0.44, frontR, frontAxleZ}, 0.08, 0.08, 12, 0, false, true, true)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.42, rearR, rearAxleZ}, mfrkVec3{W * 0.42, rearR, rearAxleZ}, 0.068, 0.068, 12, 0, false, true, true)

	// Painted main body & mudguards.
	mfrkAddBox(ms.paint, 0, chassisBottomY+0.42, -0.06*L, bodyW, 0.56, 0.68*L)
	for _, sign := range []float64{-1, 1} {
		// Rugged steel side steps & wide fender flares.
		mfrkAddBox(ms.steel, sign*(bodyW*0.56), chassisBottomY+0.06, 0.02*L, 0.11, 0.05, 0.24*L)
		mfrkAddBox(ms.paint, sign*(W*0.39), frontR*2.04, frontAxleZ, frontTireW*1.08, 0.06, frontR*1.40)
		mfrkAddBox(ms.paint, sign*(W*0.39), rearR*2.04, rearAxleZ, rearTireW*1.08, 0.055, rearR*1.35)
	}

	// Heavy rounded counterweight + vertical exhaust stack.
	cwDepth := 0.24 * L
	cwTopY := deckY + 0.32*(H-deckY)
	mfrkAddCounterweight(ms.paint, 0, chassisBottomY+0.08, rearZ+cwDepth*0.42, bodyW*1.08, cwTopY-chassisBottomY-0.08, cwDepth, segs)
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.18, rearZ-cwDepth*0.28, bodyW*0.72, 0.12, 0.08)
	// Vertical exhaust muffler & chrome stack.
	mfrkAddCylinder(ms.steel, mfrkVec3{-bodyW * 0.44, cwTopY - 0.12, rearZ + 0.12*L}, mfrkVec3{-bodyW * 0.44, cwTopY + 0.42, rearZ + 0.12*L}, 0.052, 0.052, 10, 0, false, true, true)
	mfrkAddCylinder(ms.chrome, mfrkVec3{-bodyW * 0.44, cwTopY + 0.40, rearZ + 0.12*L}, mfrkVec3{-bodyW * 0.44, H - 0.10, rearZ + 0.12*L}, 0.030, 0.030, 10, 0, false, false, true)

	// Operator station inside enclosed cab.
	mfrkAddOperatorStation(ms, 0, deckY+0.06, -0.06*L, 0.18*L, bodyW*0.64, segs, rng)

	// Enclosed ROPS cab with solid roof, framed window rails & floodlight bar.
	cageTopY := H - 0.08
	mfrkAddROPSCage(ms.steel, 0, deckY-0.04, cageTopY, -0.26*L, 0.22*L, bodyW*0.96, 0.052, true)
	// Painted cab roof cap.
	mfrkAddBox(ms.paint, 0, cageTopY+0.045, -0.02*L, bodyW*1.02, 0.07, 0.52*L)

	// Rooftop beacon + 4 roof work floodlights (2 front, 2 rear).
	mfrkAddBeacon(ms.steel, ms.light, 0, cageTopY+0.08, -0.18*L, 0.058, 0.11, segs)
	for _, sign := range []float64{-1, 1} {
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.34, cageTopY + 0.03, 0.24 * L}, mfrkVec3{0, -0.12, 1}, 0.11, 0.07, 0.065)
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.32, cageTopY + 0.03, -0.28 * L}, mfrkVec3{0, -0.10, -1}, 0.09, 0.06, 0.055)
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.42, deckY + 0.12, frontAxleZ + 0.06*L}, mfrkVec3{0, 0, 1}, 0.08, 0.06, 0.055)
	}

	// Oversized knobby pneumatic tires.
	wheelPhase := rng.Float64() * math.Pi * 2.0
	for _, sign := range []float64{-1, 1} {
		mfrkAddWheel(ms, mfrkVec3{sign * (W*0.5 - frontTireW*0.5), frontR, frontAxleZ}, frontR, frontTireW, segs, true, wheelPhase)
		mfrkAddWheel(ms, mfrkVec3{sign * (W*0.5 - rearTireW*0.5), rearR, rearAxleZ}, rearR, rearTireW, segs, true, wheelPhase+0.35)
	}

	// Heavy rough-terrain mast with dual lift cylinders.
	mastBaseZ := frontAxleZ + frontR*0.64
	mfrkAddMastAssembly(ms, mfrkMastParams{
		pivotY:       chassisBottomY + 0.12,
		baseZ:        mastBaseZ,
		mastHeight:   cfg.mastHeight,
		mastWidth:    bodyW * 0.82,
		railDepth:    0.14,
		railWidth:    0.082,
		stages:       2,
		tiltDeg:      cfg.tiltAngle,
		forkHeight:   cfg.forkHeight,
		forkSpread:   cfg.forkSpread,
		forkLength:   math.Max(1.15, 0.42*L),
		forkWidth:    0.12,
		forkThick:    0.050,
		backrestH:    0.78,
		chassisTiltZ: 0.04 * L,
		chassisTiltY: deckY + 0.08,
		dualLiftCyl:  true,
		segs:         segs,
	})
}

// mfrkBuildContainer constructs a massive port heavy-lift container forklift with dual front wheels and reinforced mast.
func mfrkBuildContainer(cfg mfrkNormalizedOpts, rng *mfrkRNG, ms *mfrkMeshSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	frontR := math.Min(0.66, 0.22*H)
	rearR := frontR * 0.88
	singleTireW := W * 0.135
	rearTireW := W * 0.16

	rearZ := -0.50 * L
	frontAxleZ := 0.24 * L
	rearAxleZ := -0.34 * L
	chassisBottomY := frontR * 0.62
	deckY := frontR*1.85 + 0.24
	bodyW := W * 0.72

	// Massive steel box-girder chassis & heavy axles.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.18, -0.06*L, bodyW*0.86, 0.36, 0.80*L)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.46, frontR, frontAxleZ}, mfrkVec3{W * 0.46, frontR, frontAxleZ}, 0.12, 0.12, 14, 0, false, true, true)
	mfrkAddCylinder(ms.steel, mfrkVec3{-W * 0.42, rearR, rearAxleZ}, mfrkVec3{W * 0.42, rearR, rearAxleZ}, 0.10, 0.10, 14, 0, false, true, true)

	// Painted main industrial hull & side engine bays.
	mfrkAddBox(ms.paint, 0, chassisBottomY+0.68, -0.08*L, bodyW, 0.92, 0.70*L)
	// Side access ladders & walkways.
	for _, sign := range []float64{-1, 1} {
		mfrkAddBox(ms.steel, sign*(bodyW*0.54), chassisBottomY+0.25, 0.0, 0.14, 0.06, 0.30*L)
		mfrkAddBox(ms.steel, sign*(bodyW*0.54), chassisBottomY+0.55, 0.0, 0.14, 0.06, 0.30*L)
		mfrkAddBox(ms.paint, sign*(W*0.36), frontR*2.06, frontAxleZ, singleTireW*2.20, 0.08, frontR*1.45)
	}

	// Massive multi-tier cast-iron rear counterweight.
	cwDepth := 0.25 * L
	cwTopY := deckY + 0.26*(H-deckY)
	mfrkAddCounterweight(ms.paint, 0, chassisBottomY+0.10, rearZ+cwDepth*0.44, bodyW*1.12, cwTopY-chassisBottomY-0.10, cwDepth, segs)
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.28, rearZ-cwDepth*0.30, bodyW*0.84, 0.16, 0.12)

	// Twin vertical exhaust stacks behind cab.
	for _, sign := range []float64{-1, 1} {
		exX := sign * bodyW * 0.42
		exZ := rearZ + 0.14*L
		mfrkAddCylinder(ms.steel, mfrkVec3{exX, cwTopY - 0.12, exZ}, mfrkVec3{exX, cwTopY + 0.60, exZ}, 0.068, 0.068, 10, 0, false, true, true)
		mfrkAddCylinder(ms.chrome, mfrkVec3{exX, cwTopY + 0.58, exZ}, mfrkVec3{exX, H - 0.12, exZ}, 0.042, 0.042, 10, 0, false, false, true)
	}

	// High-visibility elevated enclosed cab.
	cabTopY := H - 0.10
	mfrkAddOperatorStation(ms, 0, deckY+0.08, -0.02*L, 0.16*L, bodyW*0.58, segs, rng)
	mfrkAddROPSCage(ms.steel, 0, deckY-0.02, cabTopY, -0.20*L, 0.22*L, bodyW*0.88, 0.068, true)
	mfrkAddBox(ms.paint, 0, cabTopY+0.06, 0.01*L, bodyW*0.94, 0.09, 0.46*L)

	// Dual rooftop beacons + heavy port floodlights.
	for _, sign := range []float64{-1, 1} {
		mfrkAddBeacon(ms.steel, ms.light, sign*bodyW*0.28, cabTopY+0.10, -0.12*L, 0.068, 0.13, segs)
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.34, cabTopY + 0.02, 0.24 * L}, mfrkVec3{0, -0.10, 1}, 0.14, 0.09, 0.08)
		mfrkAddWorkLight(ms.steel, ms.light, mfrkVec3{sign * bodyW * 0.38, cwTopY - 0.18, rearZ - cwDepth*0.26}, mfrkVec3{0, 0, -1}, 0.12, 0.07, 0.05)
	}

	// Dual front drive tires per side + heavy rear steer tires.
	wheelPhase := rng.Float64() * math.Pi * 2.0
	for _, sign := range []float64{-1, 1} {
		outerX := sign * (W*0.5 - singleTireW*0.5)
		innerX := sign * (W*0.5 - singleTireW*1.62)
		mfrkAddWheel(ms, mfrkVec3{outerX, frontR, frontAxleZ}, frontR, singleTireW, segs, true, wheelPhase)
		mfrkAddWheel(ms, mfrkVec3{innerX, frontR, frontAxleZ}, frontR, singleTireW, segs, true, wheelPhase)
		mfrkAddWheel(ms, mfrkVec3{sign * (W*0.5 - rearTireW*0.5 - 0.04), rearR, rearAxleZ}, rearR, rearTireW, segs, true, wheelPhase+0.25)
	}

	// Wide reinforced port lifting mast & oversized twin container forks.
	mastBaseZ := frontAxleZ + frontR*0.66
	mfrkAddMastAssembly(ms, mfrkMastParams{
		pivotY:       chassisBottomY + 0.18,
		baseZ:        mastBaseZ,
		mastHeight:   cfg.mastHeight,
		mastWidth:    W * 0.72,
		railDepth:    0.22,
		railWidth:    0.13,
		stages:       2,
		tiltDeg:      cfg.tiltAngle,
		forkHeight:   cfg.forkHeight,
		forkSpread:   cfg.forkSpread,
		forkLength:   math.Max(2.10, 0.48*L),
		forkWidth:    0.22,
		forkThick:    0.095,
		backrestH:    1.05,
		chassisTiltZ: 0.02 * L,
		chassisTiltY: deckY + 0.16,
		dualLiftCyl:  true,
		segs:         segs,
	})
}

// mfrkBuildPallet constructs a compact electric walk-behind/ride-on warehouse pallet stacker with handle tiller and compact mast.
func mfrkBuildPallet(cfg mfrkNormalizedOpts, rng *mfrkRNG, ms *mfrkMeshSet) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	driveR := 0.115
	rollerR := 0.055
	chassisBottomY := 0.045
	bodyW := W * 0.92
	rearZ := -0.46 * L
	frontBodyZ := 0.02 * L
	bodyLen := frontBodyZ - rearZ
	bodyMidZ := 0.5 * (rearZ + frontBodyZ)
	bodyH := math.Min(0.76, H*0.58)

	// Compact steel skirt + painted battery enclosure.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.05, bodyMidZ, bodyW*0.98, 0.10, bodyLen*0.98)
	mfrkAddBox(ms.paint, 0, chassisBottomY+0.10+bodyH*0.5, bodyMidZ, bodyW, bodyH, bodyLen)
	// Top dashboard tray & emergency stop button.
	topY := chassisBottomY + 0.10 + bodyH
	mfrkAddBox(ms.seat, 0, topY+0.03, bodyMidZ+0.03*L, bodyW*0.82, 0.06, bodyLen*0.72)
	mfrkAddCylinder(ms.light, mfrkVec3{bodyW * 0.26, topY + 0.06, bodyMidZ - 0.04*L}, mfrkVec3{bodyW * 0.26, topY + 0.11, bodyMidZ - 0.04*L}, 0.026, 0.026, 10, 0, false, false, true)

	// Ergonomic walk-behind tiller steering arm angled toward rear operator.
	tillerPivot := mfrkVec3{0, topY - 0.06, rearZ + 0.08*L}
	tillerTop := mfrkVec3{0, H - 0.06, rearZ - 0.28*L}
	mfrkAddCylinder(ms.steel, tillerPivot, tillerTop, 0.022, 0.018, 10, 0, false, true, true)
	// Tiller control head & dual rubberized butterfly grips.
	mfrkAddBox(ms.seat, tillerTop.x, tillerTop.y, tillerTop.z, 0.28, 0.065, 0.09)
	for _, sign := range []float64{-1, 1} {
		mfrkAddCylinder(ms.chrome,
			mfrkVec3{sign * 0.12, tillerTop.y, tillerTop.z},
			mfrkVec3{sign * 0.19, tillerTop.y, tillerTop.z},
			0.018, 0.018, 8, 0, false, true, true)
		mfrkAddCylinder(ms.tire,
			mfrkVec3{sign * 0.15, tillerTop.y, tillerTop.z},
			mfrkVec3{sign * 0.23, tillerTop.y, tillerTop.z},
			0.022, 0.022, 8, 0, false, true, true)
	}

	// Fold-down ride-on rear operator platform pad.
	mfrkAddBox(ms.steel, 0, chassisBottomY+0.04, rearZ-0.14*L, bodyW*0.66, 0.045, 0.24*L)
	mfrkAddBox(ms.seat, 0, chassisBottomY+0.07, rearZ-0.14*L, bodyW*0.60, 0.022, 0.21*L)

	// Forward straddle base forks/legs with tandem load rollers.
	legLen := 0.56 * L
	legMidZ := frontBodyZ + legLen*0.5
	legX := math.Min(W*0.42, cfg.forkSpread*0.5)
	if legX < 0.14 {
		legX = 0.14
	}
	for _, sign := range []float64{-1, 1} {
		mfrkAddBox(ms.steel, sign*legX, rollerR+0.02, legMidZ, 0.095, 0.06, legLen)
		mfrkAddWheel(ms, mfrkVec3{sign * legX, rollerR, frontBodyZ + legLen - 0.10}, rollerR, 0.065, segs, false, rng.Float64()*math.Pi)
	}
	// Rear central drive wheel + twin stabilizer casters.
	mfrkAddWheel(ms, mfrkVec3{0, driveR, rearZ + 0.16*L}, driveR, 0.085, segs, false, rng.Float64()*math.Pi)
	for _, sign := range []float64{-1, 1} {
		mfrkAddWheel(ms, mfrkVec3{sign * (bodyW * 0.36), rollerR * 1.15, rearZ + 0.18*L}, rollerR*1.15, 0.05, segs, false, rng.Float64()*math.Pi)
	}

	// Compact warning beacon mounted on mast top rail + front work lamp.
	mastBaseZ := frontBodyZ + 0.06
	mfrkAddBeacon(ms.steel, ms.light, bodyW*0.32, topY+0.06, frontBodyZ-0.06*L, 0.036, 0.075, segs)

	// Compact twin-rail stacker mast & forks.
	mfrkAddMastAssembly(ms, mfrkMastParams{
		pivotY:       chassisBottomY + 0.05,
		baseZ:        mastBaseZ,
		mastHeight:   cfg.mastHeight,
		mastWidth:    bodyW * 0.72,
		railDepth:    0.075,
		railWidth:    0.048,
		stages:       2,
		tiltDeg:      cfg.tiltAngle,
		forkHeight:   cfg.forkHeight,
		forkSpread:   cfg.forkSpread,
		forkLength:   math.Max(0.78, 0.54*L),
		forkWidth:    0.085,
		forkThick:    0.034,
		backrestH:    0.44,
		chassisTiltZ: bodyMidZ,
		chassisTiltY: topY - 0.18,
		dualLiftCyl:  false,
		segs:         segs,
	})
}

// --- Shared sub-assemblies ---

type mfrkMastParams struct {
	pivotY       float64
	baseZ        float64
	mastHeight   float64
	mastWidth    float64
	railDepth    float64
	railWidth    float64
	stages       int
	tiltDeg      float64
	forkHeight   float64
	forkSpread   float64
	forkLength   float64
	forkWidth    float64
	forkThick    float64
	backrestH    float64
	chassisTiltZ float64
	chassisTiltY float64
	dualLiftCyl  bool
	segs         int
}

func mfrkAddMastAssembly(ms *mfrkMeshSet, p mfrkMastParams) {
	// Tilt rotates around +X axis: negative tiltDeg tilts mast top toward -Z (back).
	rad := p.tiltDeg * math.Pi / 180.0
	ct, st := math.Cos(rad), math.Sin(rad)
	right := mfrkVec3{1, 0, 0}
	up := mfrkVec3{0, ct, st}
	fwd := mfrkVec3{0, -st, ct}

	pivot := mfrkVec3{0, p.pivotY, p.baseZ}
	toWorld := func(lx, ly, lz float64) mfrkVec3 {
		return mfrkAdd(pivot, mfrkAdd(mfrkScale(right, lx), mfrkAdd(mfrkScale(up, ly), mfrkScale(fwd, lz))))
	}

	railX := p.mastWidth*0.5 - p.railWidth*0.5
	// Outer twin C-channel rails.
	for _, sign := range []float64{-1, 1} {
		cx := sign * railX
		// Main rail web & flanges.
		mfrkAddOrientedBox(ms.steel, toWorld(cx, p.mastHeight*0.5, 0), right, up, fwd, p.railWidth, p.mastHeight, p.railDepth)
		// Inner telescoping stage rail (slightly inset in X and extended if forks are raised).
		innerExtend := math.Max(0, p.forkHeight-p.mastHeight*0.42)
		innerH := p.mastHeight*0.86 + innerExtend*0.85
		mfrkAddOrientedBox(ms.steel, toWorld(cx-sign*p.railWidth*0.82, innerH*0.5+0.08, p.railDepth*0.18), right, up, fwd, p.railWidth*0.72, innerH, p.railDepth*0.76)
		if p.stages >= 3 {
			stage3H := p.mastHeight*0.72 + innerExtend
			mfrkAddOrientedBox(ms.steel, toWorld(cx-sign*p.railWidth*1.45, stage3H*0.5+0.16, p.railDepth*0.32), right, up, fwd, p.railWidth*0.55, stage3H, p.railDepth*0.60)
		}
	}

	// Cross-tie structural bars across outer mast rails.
	crossFracs := []float64{0.08, 0.48, 0.94}
	for _, frac := range crossFracs {
		mfrkAddOrientedBox(ms.steel, toWorld(0, p.mastHeight*frac, -p.railDepth*0.20), right, up, fwd, p.mastWidth-p.railWidth, p.railWidth*1.15, p.railDepth*0.48)
	}

	// Hydraulic lifting cylinder(s): outer dark steel barrel + inner polished chrome rod.
	cylR := math.Max(0.026, p.railWidth*0.48)
	rodR := cylR * 0.62
	cylH := p.mastHeight * 0.78
	rodTop := math.Min(p.mastHeight*0.96, cylH+p.forkHeight*0.65+0.15)
	cylOffsets := []float64{0}
	if p.dualLiftCyl {
		cylOffsets = []float64{-railX * 0.58, railX * 0.58}
	}
	for _, ox := range cylOffsets {
		mfrkAddCylinder(ms.steel, toWorld(ox, 0.06, -p.railDepth*0.10), toWorld(ox, cylH, -p.railDepth*0.10), cylR, cylR, p.segs/2+4, 0, false, true, true)
		mfrkAddCylinder(ms.chrome, toWorld(ox, cylH-0.04, -p.railDepth*0.10), toWorld(ox, rodTop, -p.railDepth*0.10), rodR, rodR, p.segs/2+4, 0, false, false, true)
	}

	// Twin hydraulic tilt cylinders connecting chassis to mast lower-mid rails.
	tiltAttachY := math.Min(p.mastHeight*0.34, 0.58)
	for _, sign := range []float64{-1, 1} {
		tx := sign * (railX * 0.85)
		pChassis := mfrkVec3{tx, p.chassisTiltY, p.chassisTiltZ}
		pMast := toWorld(tx, tiltAttachY, -p.railDepth*0.52)
		mid := mfrkAdd(pChassis, mfrkScale(mfrkSub(pMast, pChassis), 0.58))
		mfrkAddCylinder(ms.steel, pChassis, mid, cylR*0.68, cylR*0.68, 10, 0, false, true, true)
		mfrkAddCylinder(ms.chrome, mid, pMast, cylR*0.42, cylR*0.42, 10, 0, false, false, true)
	}

	// Sliding fork carriage & load backrest guard at forkHeight.
	carriageY := math.Max(0.06, p.forkHeight-p.pivotY)
	carriageZ := p.railDepth*0.56 + 0.04
	carriageW := math.Max(p.mastWidth*1.08, p.forkSpread+p.forkWidth*1.6)
	carriageH := math.Max(0.28, p.backrestH*0.48)

	// Upper & lower horizontal fork carriage bars.
	mfrkAddOrientedBox(ms.steel, toWorld(0, carriageY+carriageH*0.20, carriageZ), right, up, fwd, carriageW, 0.065, 0.055)
	mfrkAddOrientedBox(ms.steel, toWorld(0, carriageY+carriageH*0.82, carriageZ), right, up, fwd, carriageW, 0.065, 0.055)
	// Load backrest frame & vertical guard bars.
	backTopY := carriageY + carriageH*0.82 + p.backrestH
	mfrkAddOrientedBox(ms.steel, toWorld(0, backTopY, carriageZ-0.01), right, up, fwd, carriageW, 0.042, 0.036)
	barCount := 5
	for i := 0; i < barCount; i++ {
		t := -0.5 + float64(i)/float64(barCount-1)
		bx := t * (carriageW - 0.05)
		barH := p.backrestH + carriageH*0.65
		mfrkAddOrientedBox(ms.steel, toWorld(bx, carriageY+carriageH*0.20+barH*0.5, carriageZ-0.01), right, up, fwd, 0.032, barH, 0.032)
	}

	// Dual forged steel L-forks.
	shankH := carriageH*0.88 + 0.08
	for _, sign := range []float64{-1, 1} {
		fx := sign * (p.forkSpread * 0.5)
		// Vertical fork shank + heel.
		mfrkAddOrientedBox(ms.steel, toWorld(fx, carriageY+shankH*0.5, carriageZ+0.045), right, up, fwd, p.forkWidth, shankH, p.forkThick)
		// Horizontal fork blade (main thick section + tapered tip section).
		mainLen := p.forkLength * 0.72
		tipLen := p.forkLength * 0.28
		bladeY := carriageY + p.forkThick*0.5
		bladeStartZ := carriageZ + 0.045 + p.forkThick*0.5
		mfrkAddOrientedBox(ms.steel, toWorld(fx, bladeY, bladeStartZ+mainLen*0.5), right, up, fwd, p.forkWidth, p.forkThick, mainLen)
		// Tapered fork tip.
		mfrkAddOrientedBox(ms.steel, toWorld(fx, carriageY+p.forkThick*0.28, bladeStartZ+mainLen+tipLen*0.5), right, up, fwd, p.forkWidth*0.92, p.forkThick*0.52, tipLen)
	}
}

func mfrkAddCounterweight(m *mfrkSubmesh, cx, baseY, centerZ, width, height, depth float64, segs int) {
	// Swept rounded D-profile cast-iron rear counterweight (flat front, curved rear).
	halfW := width * 0.5
	arcSegs := segs / 2
	if arcSegs < 6 {
		arcSegs = 6
	}
	// Build 2D perimeter in (X, Z): flat front at Z = centerZ + depth*0.35, rounded rear arc curving to Z = centerZ - depth*0.65.
	type pt2 struct{ x, z float64 }
	frontZ := centerZ + depth*0.35
	backStartZ := centerZ - depth*0.15
	backRadiusZ := depth * 0.50

	pts := make([]pt2, 0, arcSegs+3)
	pts = append(pts, pt2{-halfW, frontZ})
	pts = append(pts, pt2{halfW, frontZ})
	for i := 0; i <= arcSegs; i++ {
		// Angle from 0 (+X) to Pi (-X) curving toward -Z.
		a := math.Pi * float64(i) / float64(arcSegs)
		pts = append(pts, pt2{
			x: halfW * math.Cos(a),
			z: backStartZ - backRadiusZ*math.Sin(a),
		})
	}

	y0 := baseY
	y1 := baseY + height
	n := len(pts)

	// Extruded vertical side walls.
	for i := 0; i < n; i++ {
		a := pts[i]
		b := pts[(i+1)%n]
		p0 := mfrkVec3{cx + a.x, y0, a.z}
		p1 := mfrkVec3{cx + b.x, y0, b.z}
		p2 := mfrkVec3{cx + b.x, y1, b.z}
		p3 := mfrkVec3{cx + a.x, y1, a.z}
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		m.AddQuad(p0, p1, p2, p3, u0, 0, u1, 1)
	}

	// Top cap (+Y).
	topCenter := m.AddVertex(cx, y1, centerZ, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, n)
	for i, p := range pts {
		topRing[i] = m.AddVertex(cx+p.x, y1, p.z, 0, 1, 0, 0.5+p.x/width, 0.5+(p.z-centerZ)/depth)
	}
	for i := 0; i < n; i++ {
		m.AddTri(topCenter, topRing[i], topRing[(i+1)%n])
	}

	// Bottom cap (-Y).
	botCenter := m.AddVertex(cx, y0, centerZ, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, n)
	for i, p := range pts {
		botRing[i] = m.AddVertex(cx+p.x, y0, p.z, 0, -1, 0, 0.5+p.x/width, 0.5+(p.z-centerZ)/depth)
	}
	for i := 0; i < n; i++ {
		m.AddTri(botCenter, botRing[(i+1)%n], botRing[i])
	}
}

func mfrkAddOperatorStation(ms *mfrkMeshSet, cx, baseY, seatZ, dashZ, width float64, segs int, rng *mfrkRNG) {
	// Suspension seat pedestal.
	mfrkAddBox(ms.steel, cx, baseY+0.05, seatZ, width*0.42, 0.10, 0.24)
	// Seat cushion & angled backrest with side bolsters.
	seatY := baseY + 0.14
	mfrkAddBox(ms.seat, cx, seatY, seatZ, width*0.72, 0.09, 0.38)
	backTilt := -0.22
	right := mfrkVec3{1, 0, 0}
	up := mfrkVec3{0, math.Cos(backTilt), math.Sin(backTilt)}
	fwd := mfrkVec3{0, -math.Sin(backTilt), math.Cos(backTilt)}
	mfrkAddOrientedBox(ms.seat, mfrkVec3{cx, seatY + 0.25, seatZ - 0.19}, right, up, fwd, width*0.68, 0.44, 0.085)

	// Dashboard console & tilted steering column.
	mfrkAddBox(ms.steel, cx, baseY+0.18, dashZ, width*0.78, 0.34, 0.18)
	colBase := mfrkVec3{cx, baseY + 0.22, dashZ}
	colTop := mfrkVec3{cx, baseY + 0.56, dashZ - 0.14}
	mfrkAddCylinder(ms.steel, colBase, colTop, 0.032, 0.026, 10, 0, false, true, true)

	// Steering wheel rim & spokes.
	wheelAxis := mfrkUnit(mfrkSub(colTop, colBase))
	mfrkAddTorus(ms.seat, colTop, wheelAxis, 0.145, 0.018, segs, 6)
	mfrkAddCylinder(ms.chrome, mfrkAdd(colTop, mfrkScale(wheelAxis, -0.02)), mfrkAdd(colTop, mfrkScale(wheelAxis, 0.025)), 0.036, 0.036, 10, 0, false, true, true)
	// Two hydraulic control levers beside dashboard.
	for i := 0; i < 3; i++ {
		lx := cx + width*0.28 + float64(i)*0.048
		tilt := (rng.Float64() - 0.5) * 0.06
		p0 := mfrkVec3{lx, baseY + 0.32, dashZ - 0.02}
		p1 := mfrkVec3{lx, baseY + 0.48, dashZ - 0.06 + tilt}
		mfrkAddCylinder(ms.chrome, p0, p1, 0.008, 0.008, 6, 0, false, true, true)
		mfrkAddCylinder(ms.seat, p1, mfrkAdd(p1, mfrkVec3{0, 0.035, 0}), 0.016, 0.014, 8, 0, false, true, true)
	}
}

func mfrkAddROPSCage(steel *mfrkSubmesh, cx, baseY, topY, rearZ, frontZ, width, tubeR float64, enclosed bool) {
	halfW := width * 0.5
	topFrontZ := frontZ - 0.06
	topRearZ := rearZ + 0.08

	// Four corner ROPS pillars.
	for _, sign := range []float64{-1, 1} {
		x := cx + sign*halfW
		// Front angled pillar.
		mfrkAddCylinder(steel, mfrkVec3{x, baseY, frontZ}, mfrkVec3{x, topY, topFrontZ}, tubeR, tubeR*0.92, 8, 0, false, true, true)
		// Rear vertical/slight-angled pillar.
		mfrkAddCylinder(steel, mfrkVec3{x, baseY, rearZ}, mfrkVec3{x, topY, topRearZ}, tubeR, tubeR*0.92, 8, 0, false, true, true)
		// Top longitudinal rail.
		mfrkAddCylinder(steel, mfrkVec3{x, topY, topRearZ}, mfrkVec3{x, topY, topFrontZ}, tubeR*0.92, tubeR*0.92, 8, 0, false, true, true)
		if enclosed {
			// Mid window sill rail for enclosed cab.
			midY := baseY + (topY-baseY)*0.42
			mfrkAddBox(steel, x, midY, 0.5*(rearZ+frontZ), tubeR*1.4, 0.055, frontZ-rearZ)
		}
	}

	// Front & rear top header beams.
	mfrkAddBox(steel, cx, topY, topFrontZ, width+tubeR*2, tubeR*1.8, tubeR*2.0)
	mfrkAddBox(steel, cx, topY, topRearZ, width+tubeR*2, tubeR*1.8, tubeR*2.0)

	// Overhead falling-object protective guard slats.
	slatCount := 5
	for i := 1; i < slatCount; i++ {
		t := float64(i) / float64(slatCount)
		z := topRearZ + t*(topFrontZ-topRearZ)
		mfrkAddBox(steel, cx, topY, z, width, tubeR*1.1, tubeR*0.9)
	}
}

func mfrkAddWheel(ms *mfrkMeshSet, center mfrkVec3, radius, width float64, segs int, knobby bool, phase float64) {
	halfW := width * 0.5
	p0 := mfrkVec3{center.x - halfW, center.y, center.z}
	p1 := mfrkVec3{center.x + halfW, center.y, center.z}
	// Outer tire tread cylinder + slightly inset sidewalls.
	mfrkAddCylinder(ms.tire, p0, p1, radius, radius, segs, phase, false, true, true)

	// Steel rim & hub cap on outer face.
	rimR := radius * 0.56
	rimP0 := mfrkVec3{center.x - halfW*1.03, center.y, center.z}
	rimP1 := mfrkVec3{center.x + halfW*1.03, center.y, center.z}
	mfrkAddCylinder(ms.steel, rimP0, rimP1, rimR, rimR, segs, phase, false, true, true)

	// Lug bolts & hub boss in chrome on outer side.
	outSign := 1.0
	if center.x < 0 {
		outSign = -1.0
	}
	hubBase := mfrkVec3{center.x + outSign*halfW*1.02, center.y, center.z}
	hubTip := mfrkVec3{center.x + outSign*(halfW*1.02+0.025), center.y, center.z}
	mfrkAddCylinder(ms.chrome, hubBase, hubTip, rimR*0.34, rimR*0.28, 8, phase, false, false, true)

	lugCount := 6
	for i := 0; i < lugCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(lugCount)
		ly := center.y + rimR*0.64*math.Cos(a)
		lz := center.z + rimR*0.64*math.Sin(a)
		mfrkAddCylinder(ms.chrome,
			mfrkVec3{center.x + outSign*halfW*1.01, ly, lz},
			mfrkVec3{center.x + outSign*(halfW*1.01+0.018), ly, lz},
			rimR*0.08, rimR*0.08, 6, a, true, false, true)
	}

	// Knobby pneumatic tread lugs for rough-terrain and heavy port tires.
	if knobby {
		lugRing := 14
		lugH := radius * 0.055
		lugW := width * 0.88
		lugLen := 2.0 * math.Pi * radius / float64(lugRing) * 0.42
		right := mfrkVec3{1, 0, 0}
		for i := 0; i < lugRing; i++ {
			a := phase + 2.0*math.Pi*float64(i)/float64(lugRing)
			ca, sa := math.Cos(a), math.Sin(a)
			up := mfrkVec3{0, ca, sa}
			fwd := mfrkVec3{0, -sa, ca}
			lugCenter := mfrkVec3{center.x, center.y + (radius-lugH*0.2)*ca, center.z + (radius-lugH*0.2)*sa}
			mfrkAddOrientedBox(ms.tire, lugCenter, right, up, fwd, lugW, lugH, lugLen)
		}
	}
}

func mfrkAddBeacon(steel, light *mfrkSubmesh, cx, baseY, cz, radius, height float64, segs int) {
	bSegs := segs / 2
	if bSegs < 8 {
		bSegs = 8
	}
	// Steel mounting collar.
	mfrkAddCylinder(steel, mfrkVec3{cx, baseY, cz}, mfrkVec3{cx, baseY + height*0.30, cz}, radius*1.08, radius*1.02, bSegs, 0, false, true, true)
	// Emissive amber beacon lens + domed cap.
	mfrkAddCylinder(light, mfrkVec3{cx, baseY + height*0.28, cz}, mfrkVec3{cx, baseY + height*0.82, cz}, radius*0.92, radius*0.84, bSegs, 0, false, false, false)
	mfrkAddCylinder(light, mfrkVec3{cx, baseY + height*0.82, cz}, mfrkVec3{cx, baseY + height, cz}, radius*0.84, radius*0.32, bSegs, 0, false, false, true)
}

func mfrkAddWorkLight(steel, light *mfrkSubmesh, pos, dir mfrkVec3, w, h, depth float64) {
	fwd := mfrkUnit(dir)
	right, up, _ := mfrkOrthoBasis(fwd)
	// Housing.
	mfrkAddOrientedBox(steel, pos, right, up, fwd, w, h, depth)
	// Glowing lens face slightly proud on front.
	lensPos := mfrkAdd(pos, mfrkScale(fwd, depth*0.48))
	mfrkAddOrientedBox(light, lensPos, right, up, fwd, w*0.82, h*0.78, depth*0.18)
}

// --- Geometry primitives & math utilities ---

type mfrkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfrkSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfrkNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfrkSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfrkSubmesh) AddQuad(p0, p1, p2, p3 mfrkVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mfrkTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	va := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	vc := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	vd := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mfrkVec3 struct {
	x, y, z float64
}

func mfrkAdd(a, b mfrkVec3) mfrkVec3 { return mfrkVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mfrkSub(a, b mfrkVec3) mfrkVec3 { return mfrkVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mfrkScale(a mfrkVec3, s float64) mfrkVec3 { return mfrkVec3{a.x * s, a.y * s, a.z * s} }

func mfrkCross(a, b mfrkVec3) mfrkVec3 {
	return mfrkVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfrkUnit(a mfrkVec3) mfrkVec3 {
	nx, ny, nz := mfrkNormalize3(a.x, a.y, a.z)
	return mfrkVec3{nx, ny, nz}
}

func mfrkOrthoBasis(axis mfrkVec3) (mfrkVec3, mfrkVec3, mfrkVec3) {
	w := mfrkUnit(axis)
	ref := mfrkVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfrkVec3{1, 0, 0}
	}
	u := mfrkUnit(mfrkCross(ref, w))
	v := mfrkUnit(mfrkCross(w, u))
	return u, v, w
}

func mfrkAddBox(m *mfrkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mfrkAddOrientedBox(m, mfrkVec3{cx, cy, cz}, mfrkVec3{1, 0, 0}, mfrkVec3{0, 1, 0}, mfrkVec3{0, 0, 1}, sx, sy, sz)
}

func mfrkAddOrientedBox(m *mfrkSubmesh, center, right, up, fwd mfrkVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	rx := mfrkScale(right, sx*0.5)
	uy := mfrkScale(up, sy*0.5)
	fz := mfrkScale(fwd, sz*0.5)

	corner := func(dx, dy, dz float64) mfrkVec3 {
		return mfrkAdd(center, mfrkAdd(mfrkScale(rx, dx), mfrkAdd(mfrkScale(uy, dy), mfrkScale(fz, dz))))
	}

	// +Z (front)
	m.AddQuad(corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), 0, 0, 1, 1)
	// -Z (back)
	m.AddQuad(corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), 0, 0, 1, 1)
	// +X (right)
	m.AddQuad(corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), 0, 0, 1, 1)
	// -X (left)
	m.AddQuad(corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), 0, 0, 1, 1)
	// +Y (top)
	m.AddQuad(corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1), 0, 0, 1, 1)
	// -Y (bottom)
	m.AddQuad(corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1), 0, 0, 1, 1)
}

func mfrkAddCylinder(m *mfrkSubmesh, p0, p1 mfrkVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mfrkSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mfrkOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mfrkVec3, rad, angle float64) mfrkVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mfrkAdd(base, mfrkAdd(mfrkScale(uAxis, rad*c), mfrkScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mfrkVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mfrkAdd(mfrkScale(uAxis, c), mfrkScale(vAxis, s))
		return mfrkUnit(mfrkAdd(mfrkScale(radDir, nr), mfrkScale(wAxis, nw)))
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
		nStart := mfrkScale(wAxis, -1)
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

func mfrkAddTorus(m *mfrkSubmesh, center, axis mfrkVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mfrkOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mfrkVec3, mfrkVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mfrkAdd(mfrkScale(uAxis, ca), mfrkScale(vAxis, sa))
		n := mfrkUnit(mfrkAdd(mfrkScale(radDir, cb), mfrkScale(wAxis, sb)))
		p := mfrkAdd(center, mfrkAdd(mfrkScale(radDir, majorR+minorR*cb), mfrkScale(wAxis, minorR*sb)))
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

func mfrkTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mfrkNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mfrkNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mfrkRNG struct {
	state uint64
}

func mfrkNewRNG(seed int64) *mfrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrkRNG{state: s}
}

func (r *mfrkRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrkRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfrkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfrkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfrkCleanZero(v[0]), mfrkCleanZero(v[1]), mfrkCleanZero(v[2])}
}

func mfrkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfrkParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfrkSRGBToLinear(float64(r) / 255.0),
		mfrkSRGBToLinear(float64(g) / 255.0),
		mfrkSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfrkSRGBToLinear(c float64) float64 {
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

func mfrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshforklift-*.tmp")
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
