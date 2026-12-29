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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbwlDefaultPreset      = "lane"
	mbwlDefaultLength      = 14.0
	mbwlDefaultWidth       = 1.6
	mbwlDefaultPins        = 10
	mbwlDefaultBalls       = 4
	mbwlDefaultGutters     = true
	mbwlDefaultSegments    = 16
	mbwlDefaultSeed        = int64(1)
	mbwlDefaultWoodColor   = "#d8a45c"
	mbwlDefaultGutterColor = "#1e2026"
	mbwlDefaultPinColor    = "#f2efe8"
	mbwlDefaultStripeColor = "#cc2229"
	mbwlDefaultBallColor   = "#1b4fd8"
	mbwlDefaultNeonColor   = "#00e5ff"

	mbwlMinPins     = 0
	mbwlMaxPins     = 10
	mbwlMinBalls    = 0
	mbwlMaxBalls    = 12
	mbwlMinSegments = 8
	mbwlMaxSegments = 64
)

// MeshBowlingOptions configures BuildMeshBowling and WriteMeshBowlingGLB.
type MeshBowlingOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Pins        int
	Balls       int
	Gutters     bool
	Segments    int
	Seed        int64
	WoodColor   string
	GutterColor string
	PinColor    string
	StripeColor string
	BallColor   string
	NeonColor   string
}

// DefaultMeshBowlingOptions returns the default procedural bowling alley generator options.
func DefaultMeshBowlingOptions() MeshBowlingOptions {
	return MeshBowlingOptions{
		Preset:      mbwlDefaultPreset,
		Length:      mbwlDefaultLength,
		Width:       mbwlDefaultWidth,
		Pins:        mbwlDefaultPins,
		Balls:       mbwlDefaultBalls,
		Gutters:     mbwlDefaultGutters,
		Segments:    mbwlDefaultSegments,
		Seed:        mbwlDefaultSeed,
		WoodColor:   mbwlDefaultWoodColor,
		GutterColor: mbwlDefaultGutterColor,
		PinColor:    mbwlDefaultPinColor,
		StripeColor: mbwlDefaultStripeColor,
		BallColor:   mbwlDefaultBallColor,
		NeonColor:   mbwlDefaultNeonColor,
	}
}

// MeshBowlingReport summarizes a BuildMeshBowling or WriteMeshBowlingGLB run.
type MeshBowlingReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Pins      int        `json:"pins"`
	Balls     int        `json:"balls"`
	Gutters   bool       `json:"gutters"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbwlNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	pins        int
	balls       int
	gutters     bool
	segments    int
	seed        int64
	woodColor   [3]float64
	gutterColor [3]float64
	pinColor    [3]float64
	stripeColor [3]float64
	ballColor   [3]float64
	neonColor   [3]float64
}

func mbwlNormalizeOptions(opts MeshBowlingOptions) (mbwlNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbwlDefaultPreset
	}
	switch preset {
	case "lane", "cosmic", "pinset", "ballrack", "skittles":
	default:
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: unsupported preset %q (want lane, cosmic, pinset, ballrack, or skittles)", opts.Preset)
	}

	if !mbwlIsFinite(opts.Length) || opts.Length <= 0 {
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: length must be finite and > 0, got %v", opts.Length)
	}
	if !mbwlIsFinite(opts.Width) || opts.Width <= 0 {
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: width must be finite and > 0, got %v", opts.Width)
	}
	if opts.Pins < mbwlMinPins || opts.Pins > mbwlMaxPins {
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: pins must be in [%d, %d], got %d", mbwlMinPins, mbwlMaxPins, opts.Pins)
	}
	if opts.Balls < mbwlMinBalls || opts.Balls > mbwlMaxBalls {
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: balls must be in [%d, %d], got %d", mbwlMinBalls, mbwlMaxBalls, opts.Balls)
	}
	if opts.Segments < mbwlMinSegments || opts.Segments > mbwlMaxSegments {
		return mbwlNormalizedOpts{}, fmt.Errorf("gen mesh bowling: segments must be in [%d, %d], got %d", mbwlMinSegments, mbwlMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mbwlParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	woodColor, err := parseColor(opts.WoodColor, mbwlDefaultWoodColor, "wood-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}
	gutterColor, err := parseColor(opts.GutterColor, mbwlDefaultGutterColor, "gutter-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}
	pinColor, err := parseColor(opts.PinColor, mbwlDefaultPinColor, "pin-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}
	stripeColor, err := parseColor(opts.StripeColor, mbwlDefaultStripeColor, "stripe-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}
	ballColor, err := parseColor(opts.BallColor, mbwlDefaultBallColor, "ball-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}
	neonColor, err := parseColor(opts.NeonColor, mbwlDefaultNeonColor, "neon-color")
	if err != nil {
		return mbwlNormalizedOpts{}, err
	}

	return mbwlNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		pins:        opts.Pins,
		balls:       opts.Balls,
		gutters:     opts.Gutters,
		segments:    opts.Segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		gutterColor: gutterColor,
		pinColor:    pinColor,
		stripeColor: stripeColor,
		ballColor:   ballColor,
		neonColor:   neonColor,
	}, nil
}

type mbwlBuilderSet struct {
	wood     *mbwlSubmesh
	gutter   *mbwlSubmesh
	pin      *mbwlSubmesh
	stripe   *mbwlSubmesh
	ball     *mbwlSubmesh
	ballAlt  *mbwlSubmesh
	emissive *mbwlSubmesh
}

// BuildMeshBowling constructs a deterministic procedural bowling alley or bowling prop scene model.
func BuildMeshBowling(opts MeshBowlingOptions) (*scenemodel.Built, MeshBowlingReport, error) {
	cfg, err := mbwlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBowlingReport{}, err
	}

	b := &mbwlBuilderSet{
		wood:     &mbwlSubmesh{},
		gutter:   &mbwlSubmesh{},
		pin:      &mbwlSubmesh{},
		stripe:   &mbwlSubmesh{},
		ball:     &mbwlSubmesh{},
		ballAlt:  &mbwlSubmesh{},
		emissive: &mbwlSubmesh{},
	}
	rng := mbwlNewRNG(cfg.seed)

	switch cfg.preset {
	case "lane":
		mbwlBuildLane(cfg, rng, b, false)
	case "cosmic":
		mbwlBuildLane(cfg, rng, b, true)
	case "pinset":
		mbwlBuildPinset(cfg, rng, b)
	case "ballrack":
		mbwlBuildBallRack(cfg, rng, b)
	case "skittles":
		mbwlBuildSkittles(cfg, rng, b)
	}

	mats := mbwlMakeMaterials(cfg, rng)

	type partEntry struct {
		sub *mbwlSubmesh
		mat scenemodel.Material
	}
	entries := []partEntry{
		{b.wood, mats.wood},
		{b.gutter, mats.gutter},
		{b.pin, mats.pin},
		{b.stripe, mats.stripe},
		{b.ball, mats.ball},
		{b.ballAlt, mats.ballAlt},
		{b.emissive, mats.emissive},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bowling")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBowlingReport{}, fmt.Errorf("gen mesh bowling: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bowling": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bowling",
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

	rep := MeshBowlingReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Pins:      cfg.pins,
		Balls:     cfg.balls,
		Gutters:   cfg.gutters,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbwlCleanVec3(bMin),
		BoundsMax: mbwlCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBowlingGLB generates a procedural bowling alley/prop GLB and writes it atomically to outPath.
func WriteMeshBowlingGLB(outPath string, opts MeshBowlingOptions) (MeshBowlingReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBowlingReport{}, errors.New("gen mesh bowling: output path is required")
	}

	built, rep, err := BuildMeshBowling(opts)
	if err != nil {
		return MeshBowlingReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBowlingReport{}, fmt.Errorf("gen mesh bowling: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBowlingReport{}, fmt.Errorf("gen mesh bowling: mkdir: %w", err)
	}
	if err := mbwlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBowlingReport{}, fmt.Errorf("gen mesh bowling: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mbwlMaterialSet struct {
	wood     scenemodel.Material
	gutter   scenemodel.Material
	pin      scenemodel.Material
	stripe   scenemodel.Material
	ball     scenemodel.Material
	ballAlt  scenemodel.Material
	emissive scenemodel.Material
}

func mbwlMakeMaterials(cfg mbwlNormalizedOpts, rng *mbwlRNG) mbwlMaterialSet {
	woodCol := cfg.woodColor
	woodRough := float32(0.18)
	woodMetal := float32(0.02)

	gutterCol := cfg.gutterColor
	gutterRough := float32(0.60)
	gutterMetal := float32(0.32)

	pinCol := cfg.pinColor
	pinRough := float32(0.16)
	pinMetal := float32(0.04)
	pinEmissive := math3d.Vec3{}

	stripeCol := cfg.stripeColor
	stripeRough := float32(0.24)
	stripeMetal := float32(0.06)
	stripeEmissive := math3d.Vec3{}

	ballCol := cfg.ballColor
	ballRough := float32(0.10)
	ballMetal := float32(0.14)

	// Secondary vibrant bowling ball color deterministically derived from seed.
	altPalette := [][3]float64{
		{0.78, 0.06, 0.44}, // magenta rose
		{0.05, 0.56, 0.24}, // emerald green
		{0.82, 0.34, 0.03}, // burnt orange
		{0.42, 0.08, 0.78}, // royal violet
		{0.76, 0.56, 0.04}, // gold pearl
	}
	ballAltCol := altPalette[rng.Intn(len(altPalette))]

	neonCol := cfg.neonColor
	emissiveStrength := float32(2.2)

	switch cfg.preset {
	case "cosmic":
		// Dark UV-reactive polished alley deck.
		woodCol = [3]float64{woodCol[0] * 0.20, woodCol[1] * 0.16, math.Min(1.0, woodCol[2]*0.35+0.08)}
		woodRough = 0.22
		pinEmissive = math3d.Vec3{
			X: float32(pinCol[0]) * 0.65,
			Y: float32(pinCol[1]) * 0.70,
			Z: float32(pinCol[2]) * 0.85,
		}
		// Magenta/crimson neon glow on stripes and inlays.
		stripeEmissive = math3d.Vec3{
			X: float32(math.Min(1.0, stripeCol[0]*1.2+0.15)) * 2.1,
			Y: float32(stripeCol[1]*0.4) * 2.1,
			Z: float32(math.Min(1.0, stripeCol[2]*0.9+0.35)) * 2.1,
		}
		emissiveStrength = 2.8
	case "ballrack":
		gutterRough = 0.34
		gutterMetal = 0.78
		stripeRough = 0.42
		stripeMetal = 0.04
	case "skittles":
		// Rustic pub oak wood, matte wrought-iron trim, turned hardwood pins & lignum-vitae balls.
		woodCol = [3]float64{woodCol[0] * 0.68, woodCol[1] * 0.56, woodCol[2] * 0.44}
		woodRough = 0.58
		woodMetal = 0.0
		gutterRough = 0.72
		gutterMetal = 0.45
		pinCol = [3]float64{
			pinCol[0]*0.62 + 0.12,
			pinCol[1]*0.46 + 0.08,
			pinCol[2]*0.26 + 0.04,
		}
		pinRough = 0.48
		pinMetal = 0.0
		ballCol = [3]float64{
			ballCol[0]*0.20 + 0.14,
			ballCol[1]*0.15 + 0.07,
			ballCol[2]*0.10 + 0.03,
		}
		ballAltCol = [3]float64{0.20, 0.10, 0.04}
		ballRough = 0.28
		ballMetal = 0.04
	}

	return mbwlMaterialSet{
		wood: scenemodel.Material{
			Name:      "bowling_wood",
			BaseColor: math3d.Vec4{X: float32(woodCol[0]), Y: float32(woodCol[1]), Z: float32(woodCol[2]), W: 1},
			Roughness: woodRough,
			Metallic:  woodMetal,
		},
		gutter: scenemodel.Material{
			Name:      "bowling_gutter",
			BaseColor: math3d.Vec4{X: float32(gutterCol[0]), Y: float32(gutterCol[1]), Z: float32(gutterCol[2]), W: 1},
			Roughness: gutterRough,
			Metallic:  gutterMetal,
		},
		pin: scenemodel.Material{
			Name:      "bowling_pin",
			BaseColor: math3d.Vec4{X: float32(pinCol[0]), Y: float32(pinCol[1]), Z: float32(pinCol[2]), W: 1},
			Roughness: pinRough,
			Metallic:  pinMetal,
			Emissive:  pinEmissive,
		},
		stripe: scenemodel.Material{
			Name:      "bowling_stripe",
			BaseColor: math3d.Vec4{X: float32(stripeCol[0]), Y: float32(stripeCol[1]), Z: float32(stripeCol[2]), W: 1},
			Roughness: stripeRough,
			Metallic:  stripeMetal,
			Emissive:  stripeEmissive,
		},
		ball: scenemodel.Material{
			Name:      "bowling_ball",
			BaseColor: math3d.Vec4{X: float32(ballCol[0]), Y: float32(ballCol[1]), Z: float32(ballCol[2]), W: 1},
			Roughness: ballRough,
			Metallic:  ballMetal,
		},
		ballAlt: scenemodel.Material{
			Name:      "bowling_ball_alt",
			BaseColor: math3d.Vec4{X: float32(ballAltCol[0]), Y: float32(ballAltCol[1]), Z: float32(ballAltCol[2]), W: 1},
			Roughness: ballRough,
			Metallic:  ballMetal,
		},
		emissive: scenemodel.Material{
			Name:      "bowling_emissive",
			BaseColor: math3d.Vec4{X: float32(neonCol[0]), Y: float32(neonCol[1]), Z: float32(neonCol[2]), W: 1},
			Roughness: 0.15,
			Metallic:  0.10,
			Emissive: math3d.Vec3{
				X: float32(neonCol[0]) * emissiveStrength,
				Y: float32(neonCol[1]) * emissiveStrength,
				Z: float32(neonCol[2]) * emissiveStrength,
			},
		},
	}
}

// --- Preset builders ---

// mbwlBuildLane builds both the standard maple bowling alley ("lane") and retro neon ("cosmic") presets.
func mbwlBuildLane(cfg mbwlNormalizedOpts, rng *mbwlRNG, b *mbwlBuilderSet, cosmic bool) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5

	baseH := 0.08
	deckY := 0.14
	laneW := W * 0.64
	if !cfg.gutters {
		laneW = W * 0.88
	}
	halfLaneW := laneW * 0.5
	approachLen := L * 0.20
	foulZ := -halfL + approachLen
	pitLen := math.Min(L*0.14, 1.55)
	pinsetterZ := halfL - pitLen*0.5

	// 1. Subfloor foundation frame (grounded at Y=0).
	mbwlAddBox(b.gutter, 0, baseH*0.5, 0, W, baseH, L)

	// 2. Approach deck (full width wood behind foul line) + main polished maple lane planks.
	mbwlAddBox(b.wood, 0, (baseH+deckY)*0.5, -halfL+approachLen*0.5, W*0.96, deckY-baseH, approachLen)
	laneLen := L - approachLen - pitLen*0.35
	laneCenterZ := foulZ + laneLen*0.5
	// Build subtle lengthwise maple plank strips for crisp UVs and realistic specular breakups.
	plankCount := 5
	plankW := laneW / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -halfLaneW + (float64(i)+0.5)*plankW
		mbwlAddBox(b.wood, px, (baseH+deckY)*0.5, laneCenterZ, plankW*0.992, deckY-baseH, laneLen)
	}

	// 3. Twin recessed gutters & outer capping rails (from foul line to pinsetter).
	gutterStartZ := foulZ
	gutterEndZ := halfL - pitLen*0.25
	gutterLen := gutterEndZ - gutterStartZ
	gutterMidZ := (gutterStartZ + gutterEndZ) * 0.5
	railW := math.Max(0.06, (W-laneW)*0.18)
	gutterW := (W - laneW - 2*railW) * 0.5

	if cfg.gutters && gutterW > 0.02 {
		gutterSegs := mbwlClampInt(cfg.segments/2, 4, 12)
		for _, side := range []float64{-1, 1} {
			gx := side * (halfLaneW + gutterW*0.5)
			mbwlAddGutterTrough(b.gutter, gx, deckY, gutterW, 0.065, gutterStartZ, gutterEndZ, gutterSegs)
			// Outer raised capping rail.
			rx := side * (halfW - railW*0.5)
			mbwlAddBox(b.gutter, rx, (baseH+deckY+0.04)*0.5, gutterMidZ, railW, deckY-baseH+0.04, gutterLen)
			// Glowing neon gutter edge strips for cosmic preset.
			if cosmic {
				mbwlAddBox(b.emissive, side*(halfLaneW+0.012), deckY+0.008, gutterMidZ, 0.022, 0.016, gutterLen)
				mbwlAddBox(b.emissive, rx, deckY+0.046, gutterMidZ, railW*0.45, 0.014, gutterLen)
			}
		}
	} else {
		// Flat side aprons when gutters are disabled.
		apronW := (W - laneW) * 0.5
		if apronW > 0.01 {
			for _, side := range []float64{-1, 1} {
				ax := side * (halfLaneW + apronW*0.5)
				mbwlAddBox(b.gutter, ax, (baseH+deckY)*0.5, gutterMidZ, apronW, deckY-baseH, gutterLen)
			}
		}
	}

	// 4. Foul line strip, approach dots, and aiming arrows.
	foulH := 0.006
	if cosmic {
		mbwlAddBox(b.emissive, 0, deckY+foulH*0.5, foulZ, laneW, foulH, 0.045)
	} else {
		mbwlAddBox(b.gutter, 0, deckY+foulH*0.5, foulZ, laneW, foulH, 0.045)
	}

	// Approach guide dots (5 dots behind foul line).
	dotZ := foulZ - math.Min(0.55, approachLen*0.32)
	for i := -2; i <= 2; i++ {
		dx := float64(i) * (laneW * 0.16)
		dotSub := b.gutter
		if cosmic {
			dotSub = b.emissive
		}
		mbwlAddCylinder(dotSub, dx, deckY, dotZ, 0.014, 0.014, 0.004, 8, false, true)
	}

	// 7 aiming arrows in classic V-formation down the lane.
	arrowBaseZ := foulZ + laneLen*0.24
	arrowStepZ := math.Min(0.18, laneLen*0.02)
	for i := -3; i <= 3; i++ {
		ax := float64(i) * (laneW * 0.115)
		az := arrowBaseZ + float64(3-mbwlAbsInt(i))*arrowStepZ
		arrowSub := b.stripe
		if cosmic && (i%2 == 0) {
			arrowSub = b.emissive
		}
		mbwlAddChevron(arrowSub, ax, deckY+0.003, az, laneW*0.055, 0.16, 0.004)
	}

	// Extra cosmic star inlays down the mid-lane.
	if cosmic {
		for i := 0; i < 3; i++ {
			sz := foulZ + laneLen*(0.46+float64(i)*0.14)
			sx := (float64(i%2)*2 - 1) * laneW * 0.22
			if i == 1 {
				sx = 0
			}
			mbwlAddStarInlay(b.emissive, sx, deckY+0.004, sz, laneW*0.11, 0.004)
		}
	}

	// 5. Pinsetter masking fascia unit at far end (+Z).
	maskH := 1.48
	pitOpeningH := 0.54
	sidePillarW := math.Max(0.14, W*0.12)
	// Left & right structural walls of pinsetter housing.
	for _, side := range []float64{-1, 1} {
		px := side * (halfW - sidePillarW*0.5)
		mbwlAddBox(b.gutter, px, baseH+maskH*0.5, pinsetterZ, sidePillarW, maskH, pitLen)
	}
	// Back wall of pinsetter pit.
	mbwlAddBox(b.gutter, 0, baseH+maskH*0.5, halfL-0.06, W, maskH, 0.12)
	// Upper fascia box above the pin opening.
	fasciaH := maskH - pitOpeningH
	fasciaCenterY := baseH + pitOpeningH + fasciaH*0.5
	mbwlAddBox(b.gutter, 0, fasciaCenterY, pinsetterZ, W, fasciaH, pitLen)
	// Decorative angled fascia accent band & illuminated lane number panel.
	fasciaFrontZ := pinsetterZ - pitLen*0.5
	mbwlAddBox(b.stripe, 0, baseH+pitOpeningH+fasciaH*0.55, fasciaFrontZ-0.02, W*0.86, fasciaH*0.26, 0.04)
	mbwlAddBox(b.emissive, 0, baseH+pitOpeningH+fasciaH*0.24, fasciaFrontZ-0.025, W*0.62, fasciaH*0.18, 0.035)
	// Recessed pit light strip shining down on pins.
	mbwlAddBox(b.emissive, 0, baseH+pitOpeningH-0.015, fasciaFrontZ+pitLen*0.22, laneW*0.82, 0.02, 0.06)

	// Cosmic starburst neon arch framing the pinsetter.
	if cosmic {
		archSegs := mbwlClampInt(cfg.segments, 10, 24)
		mbwlAddNeonArch(b.emissive, 0, baseH+pitOpeningH*0.5, fasciaFrontZ-0.035, halfW*0.92, maskH*0.52, 0.035, archSegs)
		// Retro radial neon rays on the fascia.
		for i := -2; i <= 2; i++ {
			rx := float64(i) * (W * 0.16)
			mbwlAddBox(b.stripe, rx, baseH+pitOpeningH+fasciaH*0.82, fasciaFrontZ-0.03, 0.04, fasciaH*0.22, 0.03)
		}
	}

	// 6. 10-pin triangular rack on the pin deck.
	if cfg.pins > 0 {
		headPinZ := fasciaFrontZ - math.Min(0.88, laneLen*0.09)
		pinSpacing := math.Min(0.3048, laneW*0.24)
		pinSegs := mbwlClampInt(cfg.segments, 8, 24)
		mbwlAddPinRack(b.pin, b.stripe, 0, deckY, headPinZ, pinSpacing, cfg.pins, pinSegs, 1.0, rng)
	}

	// 7. Ball-return console & hood beside the approach (-X side).
	retX := -halfW + math.Max(0.18, W*0.13)
	retZ := -halfL + approachLen*0.42
	mbwlAddBallReturnConsole(b, retX, deckY, retZ, cfg.balls, cfg.segments, cosmic, rng)

	// 8. Overhead hanging dual-screen score monitor.
	scoreZ := foulZ + math.Min(1.6, laneLen*0.14)
	mbwlAddOverheadScoreboard(b, 0, 2.35, scoreZ, math.Min(W*0.88, 1.45), cosmic)
}

// mbwlBuildPinset builds a hero close-up prop of a 10-pin triangular cluster + rolling 3-hole bowling ball.
func mbwlBuildPinset(cfg mbwlNormalizedOpts, rng *mbwlRNG, b *mbwlBuilderSet) {
	scaleX := cfg.width / mbwlDefaultWidth
	scaleZ := cfg.length / mbwlDefaultLength
	scale := math.Sqrt(scaleX * scaleZ)
	if scale < 0.25 {
		scale = 0.25
	}

	plinthW := 1.42 * scaleX
	plinthL := 1.85 * scaleZ
	plinthH := 0.06 * scale

	// Grounded polished maple showcase deck with dark beveled border trim.
	mbwlAddBox(b.gutter, 0, plinthH*0.35, 0, plinthW+0.06*scale, plinthH*0.70, plinthL+0.06*scale)
	mbwlAddBox(b.wood, 0, plinthH*0.65, 0, plinthW, plinthH*0.70, plinthL)

	// Inlaid aiming arrow leading into the 1-3 pocket.
	mbwlAddChevron(b.stripe, 0.04*scaleX, plinthH+0.002, -plinthL*0.34, 0.11*scale, 0.22*scale, 0.004)

	// Triangular cluster of sculpted white-and-red-neck bowling pins.
	pinSegs := mbwlClampInt(cfg.segments, 10, 32)
	if cfg.pins > 0 {
		pinSpacing := math.Min(0.3048*scale, plinthW*0.23)
		headPinZ := -0.10 * scaleZ
		mbwlAddPinRack(b.pin, b.stripe, 0, plinthH, headPinZ, pinSpacing, cfg.pins, pinSegs, scale, rng)
	}

	// Hero glossy 3-hole bowling ball rolling toward the 1-3 pocket.
	ballR := 0.109 * scale
	ballSegs := mbwlClampInt(cfg.segments, 10, 32)
	if cfg.balls >= 1 {
		mbwlAddBowlingBall(b.ball, b.gutter, 0.075*scaleX, plinthH+ballR, -plinthL*0.30, ballR, ballSegs, 0.35, 0.55)
	}
	// Additional balls arranged neatly along the rear-left / rear-right corners if balls > 1.
	for i := 1; i < cfg.balls; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		idx := (i - 1) / 2
		bx := side * (plinthW*0.40 - float64(idx%2)*ballR*2.1)
		bz := -plinthL*0.38 + float64(idx)*ballR*2.25
		if bz > plinthL*0.42 {
			bz = plinthL * 0.42
		}
		target := b.ballAlt
		if i%2 == 0 {
			target = b.ball
		}
		mbwlAddBowlingBall(target, b.gutter, bx, plinthH+ballR, bz, ballR, ballSegs, rng.RangeFloat(-0.6, 0.6), rng.RangeFloat(0.2, 1.1))
	}
}

// mbwlBuildBallRack builds a modern curved steel ball-return & storage rack beside a retro vinyl seating bench.
func mbwlBuildBallRack(cfg mbwlNormalizedOpts, rng *mbwlRNG, b *mbwlBuilderSet) {
	scaleX := cfg.width / mbwlDefaultWidth
	scaleZ := cfg.length / mbwlDefaultLength
	scale := math.Sqrt(scaleX * scaleZ)
	if scale < 0.3 {
		scale = 0.3
	}

	// Grounded floor mat / platform (Y = 0).
	platW := 2.45 * scaleX
	platL := 1.55 * scaleZ
	platH := 0.04 * scale
	mbwlAddBox(b.wood, 0, platH*0.5, 0, platW, platH, platL)

	// --- Left half: Curved steel ball-return & 2-tier storage rack ---
	rackX := -platW * 0.25
	rackW := platW * 0.44
	rackH := 0.86 * scale
	railR := 0.018 * scale
	ballR := 0.109 * scale
	ballSegs := mbwlClampInt(cfg.segments, 10, 28)

	// Base feet & upright curved steel frames at left & right ends of the rack.
	for _, side := range []float64{-1, 1} {
		fx := rackX + side*(rackW*0.46)
		mbwlAddBox(b.gutter, fx, platH+0.02*scale, 0, 0.06*scale, 0.04*scale, 0.56*scale)
		// Swept arch upright leg.
		mbwlAddBox(b.gutter, fx, platH+rackH*0.5, -0.18*scale, 0.036*scale, rackH, 0.036*scale)
		mbwlAddBox(b.gutter, fx, platH+rackH*0.42, 0.18*scale, 0.036*scale, rackH*0.84, 0.036*scale)
		// Curved top brace bar.
		mbwlAddOrientedBox(b.gutter, fx, platH+rackH*0.92, 0, 0.036*scale, 0.036*scale, 0.42*scale, 0.22, 0, 0)
	}

	// Sleek ball-return hood attached to the rear of the rack.
	hoodZ := -0.36 * scale
	mbwlAddBox(b.gutter, rackX, platH+0.26*scale, hoodZ, 0.34*scale, 0.52*scale, 0.30*scale)
	mbwlAddBox(b.stripe, rackX, platH+0.52*scale, hoodZ+0.02*scale, 0.30*scale, 0.04*scale, 0.28*scale)
	mbwlAddBox(b.emissive, rackX, platH+0.44*scale, hoodZ+0.155*scale, 0.22*scale, 0.035*scale, 0.02*scale)

	// Two horizontal twin-rail ball tiers.
	tierYs := []float64{platH + 0.36*scale, platH + 0.72*scale}
	for _, ty := range tierYs {
		mbwlAddCylinderX(b.gutter, rackX-rackW*0.46, rackX+rackW*0.46, ty, -0.075*scale, railR, 10)
		mbwlAddCylinderX(b.gutter, rackX-rackW*0.46, rackX+rackW*0.46, ty, 0.075*scale, railR, 10)
	}

	// Populate rack tiers with multi-colored glossy 3-hole bowling balls.
	if cfg.balls > 0 {
		perTier := (cfg.balls + 1) / 2
		if perTier < 1 {
			perTier = 1
		}
		placed := 0
		for tIdx, ty := range tierYs {
			count := perTier
			if placed+count > cfg.balls {
				count = cfg.balls - placed
			}
			if count <= 0 {
				break
			}
			span := rackW * 0.76
			for i := 0; i < count; i++ {
				u := 0.5
				if count > 1 {
					u = float64(i) / float64(count-1)
				}
				bx := rackX - span*0.5 + u*span
				by := ty + ballR*0.86
				target := b.ball
				if (placed+tIdx)%2 == 1 {
					target = b.ballAlt
				}
				mbwlAddBowlingBall(target, b.gutter, bx, by, 0, ballR, ballSegs, rng.RangeFloat(-0.5, 0.5), rng.RangeFloat(0.2, 0.9))
				placed++
			}
		}
	}

	// --- Right half: Retro vinyl seating bench & shoe cubby ---
	benchX := platW * 0.24
	benchW := platW * 0.44
	benchD := 0.54 * scale
	seatY := platH + 0.44*scale

	// Tubular steel legs & cross stretchers.
	for _, sx := range []float64{-1, 1} {
		lx := benchX + sx*(benchW*0.43)
		for _, sz := range []float64{-1, 1} {
			lz := sz * (benchD * 0.38)
			mbwlAddCylinder(b.gutter, lx, platH, lz, 0.02*scale, 0.02*scale, seatY-platH, 10, true, true)
		}
		mbwlAddBox(b.gutter, lx, platH+0.14*scale, 0, 0.024*scale, 0.024*scale, benchD*0.76)
	}
	// Wooden shoe cubby shelf beneath seat.
	shelfY := platH + 0.16*scale
	mbwlAddBox(b.wood, benchX, shelfY, 0, benchW*0.86, 0.028*scale, benchD*0.70)

	// Stylized pairs of retro bowling shoes resting on the cubby shelf.
	for p := 0; p < 2; p++ {
		px := benchX + (float64(p)-0.5)*benchW*0.36
		for s := -1; s <= 1; s += 2 {
			sx := px + float64(s)*0.055*scale
			// Sole + upper vamp + toe cap.
			mbwlAddBox(b.gutter, sx, shelfY+0.024*scale, 0.02*scale, 0.08*scale, 0.02*scale, 0.24*scale)
			mbwlAddBox(b.pin, sx, shelfY+0.055*scale, 0.01*scale, 0.074*scale, 0.045*scale, 0.21*scale)
			mbwlAddBox(b.stripe, sx, shelfY+0.062*scale, 0.07*scale, 0.076*scale, 0.036*scale, 0.08*scale)
		}
	}

	// Retro vinyl cushioned seat & angled backrest.
	mbwlAddBox(b.stripe, benchX, seatY+0.04*scale, 0.02*scale, benchW, 0.08*scale, benchD)
	mbwlAddBox(b.pin, benchX, seatY+0.084*scale, 0.02*scale, benchW*0.92, 0.012*scale, benchD*0.82)
	// Backrest steel posts.
	for _, sx := range []float64{-1, 1} {
		lx := benchX + sx*(benchW*0.36)
		mbwlAddOrientedBox(b.gutter, lx, seatY+0.26*scale, -benchD*0.44, 0.028*scale, 0.42*scale, 0.028*scale, -0.14, 0, 0)
	}
	// Contoured vinyl backrest cushion.
	mbwlAddOrientedBox(b.stripe, benchX, seatY+0.36*scale, -benchD*0.46, benchW, 0.26*scale, 0.07*scale, -0.14, 0, 0)
	mbwlAddOrientedBox(b.pin, benchX, seatY+0.36*scale, -benchD*0.42, benchW*0.88, 0.05*scale, 0.016*scale, -0.14, 0, 0)
}

// mbwlBuildSkittles builds a vintage rustic pub oak wooden skittles alley with turned oak pins & lignum-vitae balls.
func mbwlBuildSkittles(cfg mbwlNormalizedOpts, rng *mbwlRNG, b *mbwlBuilderSet) {
	L := cfg.length * 0.72 // Pub skittles alleys are more compact than 10-pin lanes
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5

	sleeperH := 0.08
	deckH := 0.06
	deckTop := sleeperH + deckH
	laneW := W * 0.76
	if !cfg.gutters {
		laneW = W * 0.92
	}

	// 1. Heavy oak cross-sleepers resting on the ground (Y = 0).
	sleeperCount := mbwlClampInt(int(math.Round(L/1.4))+1, 4, 14)
	for i := 0; i < sleeperCount; i++ {
		u := float64(i) / float64(sleeperCount-1)
		sz := -halfL + 0.15 + u*(L-0.30)
		mbwlAddBox(b.gutter, 0, sleeperH*0.5, sz, W*0.98, sleeperH, 0.12)
	}

	// 2. Planked oak lane deck.
	plankCount := 6
	plankW := laneW / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -laneW*0.5 + (float64(i)+0.5)*plankW
		mbwlAddBox(b.wood, px, sleeperH+deckH*0.5, 0, plankW*0.985, deckH, L)
	}

	// 3. Wooden side kickboards & optional recessed side ball-return trough with wrought-iron brackets.
	boardH := 0.22
	boardThick := 0.055
	if cfg.gutters {
		for _, side := range []float64{-1, 1} {
			// Recessed wooden side trough floor.
			troughW := (W - laneW) * 0.5
			tx := side * (laneW*0.5 + troughW*0.5)
			mbwlAddBox(b.wood, tx, sleeperH+0.02, 0, troughW, 0.04, L)
			// Outer timber kickboard rail.
			rx := side * (halfW - boardThick*0.5)
			mbwlAddBox(b.wood, rx, sleeperH+boardH*0.5, 0, boardThick, boardH, L)
			// Wrought-iron corner brackets along the side rails.
			for j := 0; j < 4; j++ {
				bz := -halfL*0.75 + float64(j)*(halfL*0.5)
				mbwlAddBox(b.gutter, side*(halfW+0.005), sleeperH+boardH*0.48, bz, 0.02, boardH*0.75, 0.045)
			}
		}
	}

	// 4. Timber-framed wooden backstop buffer box at the far end (+Z).
	backH := 0.78
	backD := 0.24
	mbwlAddBox(b.wood, 0, sleeperH+backH*0.5, halfL-backD*0.5, W, backH, backD)
	// Padded leather/cloth backstop cushion panel inside the pit.
	mbwlAddBox(b.stripe, 0, sleeperH+backH*0.45, halfL-backD-0.025, laneW*0.94, backH*0.66, 0.05)
	// Corner iron reinforcement posts.
	for _, side := range []float64{-1, 1} {
		mbwlAddBox(b.gutter, side*(halfW-0.04), sleeperH+backH*0.52, halfL-0.04, 0.08, backH*1.04, 0.08)
	}

	// Foul/throwing line inlay bar near the front.
	foulZ := -halfL + L*0.18
	mbwlAddBox(b.stripe, 0, deckTop+0.004, foulZ, laneW, 0.008, 0.05)

	// 5. Turned oak skittle pins in traditional diamond / triangular cluster.
	if cfg.pins > 0 {
		pinSegs := mbwlClampInt(cfg.segments, 8, 24)
		pinSpacing := math.Min(0.28, laneW*0.24)
		headZ := halfL - backD - 0.95
		mbwlAddSkittleRack(b.pin, b.stripe, 0, deckTop, headZ, pinSpacing, cfg.pins, pinSegs, rng)
	}

	// 6. Heavy lignum-vitae wooden skittle balls resting in the side trough / approach.
	ballR := 0.088
	ballSegs := mbwlClampInt(cfg.segments, 8, 24)
	for i := 0; i < cfg.balls; i++ {
		var bx, by, bz float64
		if i == 0 {
			// Hero ball resting on the oak lane approach ready to bowl.
			bx = 0.06
			by = deckTop + ballR*0.86
			bz = foulZ - 0.35
		} else {
			// Remaining balls lined up along the left wooden return trough.
			troughX := -laneW*0.5 - (W-laneW)*0.25
			if !cfg.gutters {
				troughX = -laneW*0.5 + ballR*1.4
			}
			bx = troughX
			by = sleeperH + 0.04 + ballR*0.86
			if !cfg.gutters {
				by = deckTop + ballR*0.86
			}
			bz = -halfL + 0.45 + float64(i-1)*ballR*2.35
			if bz > halfL-0.6 {
				bz = halfL - 0.6
			}
		}
		target := b.ball
		if i%2 == 1 {
			target = b.ballAlt
		}
		// Classic skittles lignum-vitae balls are slightly oblate (cheese-shaped) hardwood spheres.
		mbwlAddEllipsoid(target, bx, by, bz, ballR, ballR*0.86, ballR, ballSegs/2+4, ballSegs)
	}
}

// --- Component builders ---

func mbwlAddBallReturnConsole(b *mbwlBuilderSet, cx, baseY, cz float64, balls int, segments int, cosmic bool, rng *mbwlRNG) {
	hoodW := 0.36
	hoodH := 0.58
	hoodL := 0.56
	// Rounded-top hood body.
	mbwlAddBox(b.gutter, cx, baseY+hoodH*0.42, cz, hoodW, hoodH*0.84, hoodL)
	mbwlAddCylinderX(b.gutter, cx-hoodW*0.48, cx+hoodW*0.48, baseY+hoodH*0.80, cz, hoodW*0.38, mbwlClampInt(segments/2, 8, 16))
	// Decorative racing stripe along hood crest.
	stripeSub := b.stripe
	if cosmic {
		stripeSub = b.emissive
	}
	mbwlAddBox(stripeSub, cx, baseY+hoodH*0.86, cz, 0.06, 0.05, hoodL*0.88)

	// Twin parallel steel ball-return rails extending forward from the hood.
	railLen := 1.15
	railY := baseY + 0.46
	railStartZ := cz - hoodL*0.45 - railLen
	railEndZ := cz - hoodL*0.35
	railSpacing := 0.14
	for _, side := range []float64{-1, 1} {
		mbwlAddCylinderZ(b.gutter, cx+side*railSpacing*0.5, railY, railStartZ, railEndZ, 0.016, 8)
	}
	// End support post under the return rails.
	mbwlAddBox(b.gutter, cx, baseY+(railY-baseY)*0.5, railStartZ+0.04, 0.22, railY-baseY, 0.05)

	// Place glossy 3-hole bowling balls along the return rails.
	ballR := 0.109
	ballSegs := mbwlClampInt(segments, 8, 24)
	maxOnRail := balls
	if maxOnRail > 5 {
		maxOnRail = 5
	}
	for i := 0; i < maxOnRail; i++ {
		bz := railEndZ - 0.16 - float64(i)*(ballR*2.05)
		if bz < railStartZ+ballR {
			bz = railStartZ + ballR
		}
		target := b.ball
		if i%2 == 1 {
			target = b.ballAlt
		}
		mbwlAddBowlingBall(target, b.gutter, cx, railY+ballR*0.84, bz, ballR, ballSegs, rng.RangeFloat(-0.4, 0.4), rng.RangeFloat(0.2, 0.9))
	}
	// Overflow balls (if > 5) placed on a lower return shelf.
	if balls > maxOnRail {
		lowerY := baseY + 0.16
		mbwlAddBox(b.gutter, cx, lowerY, (railStartZ+railEndZ)*0.5, 0.26, 0.025, railLen)
		for i := maxOnRail; i < balls; i++ {
			idx := i - maxOnRail
			bz := railEndZ - 0.14 - float64(idx)*(ballR*1.95)
			if bz < railStartZ+ballR {
				bz = railStartZ + ballR
			}
			target := b.ballAlt
			if idx%2 == 1 {
				target = b.ball
			}
			mbwlAddBowlingBall(target, b.gutter, cx, lowerY+0.012+ballR, bz, ballR, ballSegs, rng.RangeFloat(-0.4, 0.4), rng.RangeFloat(0.2, 0.9))
		}
	}
}

func mbwlAddOverheadScoreboard(b *mbwlBuilderSet, cx, bottomY, cz, totalW float64, cosmic bool) {
	boxH := 0.42
	boxD := 0.22
	rodH := 0.65

	// Twin vertical ceiling suspension rods & top mounting bar.
	for _, side := range []float64{-1, 1} {
		rx := cx + side*(totalW*0.36)
		mbwlAddCylinder(b.gutter, rx, bottomY+boxH, cz, 0.022, 0.022, rodH, 8, false, true)
	}
	mbwlAddBox(b.gutter, cx, bottomY+boxH+rodH, cz, totalW*0.82, 0.045, 0.06)

	// Main dual-monitor casing.
	mbwlAddBox(b.gutter, cx, bottomY+boxH*0.5, cz, totalW, boxH, boxD)
	// Accent trim bar across top of housing.
	accentSub := b.stripe
	if cosmic {
		accentSub = b.emissive
	}
	mbwlAddBox(accentSub, cx, bottomY+boxH+0.015, cz, totalW*0.96, 0.03, boxD*0.92)

	// Dual emissive score display screens facing the approach (-Z).
	screenW := totalW * 0.42
	screenH := boxH * 0.72
	for _, side := range []float64{-1, 1} {
		sx := cx + side*(totalW*0.24)
		mbwlAddBox(b.emissive, sx, bottomY+boxH*0.5, cz-boxD*0.5-0.008, screenW, screenH, 0.018)
	}
}

func mbwlAddPinRack(pinSub, stripeSub *mbwlSubmesh, cx, baseY, headZ, spacing float64, count, segments int, scale float64, rng *mbwlRNG) {
	rowStepZ := spacing * math.Sqrt(3) * 0.5
	placed := 0
	for row := 0; row < 4 && placed < count; row++ {
		cols := row + 1
		rz := headZ + float64(row)*rowStepZ
		for col := 0; col < cols && placed < count; col++ {
			rx := cx + (float64(col)-float64(cols-1)*0.5)*spacing
			// Subtle deterministic micro-jitter from seed so pins feel hand-set / realistic.
			jx := rng.RangeFloat(-0.002, 0.002) * scale
			jz := rng.RangeFloat(-0.002, 0.002) * scale
			mbwlAddBowlingPin(pinSub, stripeSub, rx+jx, baseY, rz+jz, scale, segments)
			placed++
		}
	}
}

func mbwlAddSkittleRack(pinSub, stripeSub *mbwlSubmesh, cx, baseY, headZ, spacing float64, count, segments int, rng *mbwlRNG) {
	// Traditional 9-pin diamond + 10th king pin or standard triangular pub skittle set.
	coords := [][2]float64{
		{0, 0},
		{-0.5, 1}, {0.5, 1},
		{-1.0, 2}, {0, 2}, {1.0, 2},
		{-0.5, 3}, {0.5, 3},
		{0, 4},
		{0, 2.0}, // fallback if 10th pin requested: placed slightly offset behind
	}
	coords[9] = [2]float64{0, 5}
	for i := 0; i < count && i < len(coords); i++ {
		px := cx + coords[i][0]*spacing + rng.RangeFloat(-0.003, 0.003)
		pz := headZ + coords[i][1]*spacing*0.82 + rng.RangeFloat(-0.003, 0.003)
		mbwlAddSkittlePin(pinSub, stripeSub, px, baseY, pz, segments)
	}
}

// mbwlAddBowlingPin builds a regulation lathe-turned bowling pin with twin crimson neck bands.
func mbwlAddBowlingPin(pinSub, stripeSub *mbwlSubmesh, cx, baseY, cz, scale float64, segments int) {
	lower := []mbwlProfilePt{
		{0.000 * scale, 0.0286 * scale},
		{0.035 * scale, 0.0430 * scale},
		{0.075 * scale, 0.0560 * scale},
		{0.114 * scale, 0.0605 * scale},
		{0.155 * scale, 0.0545 * scale},
		{0.195 * scale, 0.0395 * scale},
		{0.232 * scale, 0.0265 * scale},
	}
	band1 := []mbwlProfilePt{
		{0.232 * scale, 0.0268 * scale},
		{0.250 * scale, 0.0235 * scale},
	}
	midGap := []mbwlProfilePt{
		{0.250 * scale, 0.0232 * scale},
		{0.262 * scale, 0.0236 * scale},
	}
	band2 := []mbwlProfilePt{
		{0.262 * scale, 0.0239 * scale},
		{0.280 * scale, 0.0272 * scale},
	}
	head := []mbwlProfilePt{
		{0.280 * scale, 0.0270 * scale},
		{0.310 * scale, 0.0318 * scale},
		{0.340 * scale, 0.0323 * scale},
		{0.365 * scale, 0.0245 * scale},
		{0.378 * scale, 0.0110 * scale},
		{0.381 * scale, 0.0000},
	}

	mbwlAddLatheAt(pinSub, cx, baseY, cz, lower, segments, true, false)
	mbwlAddLatheAt(stripeSub, cx, baseY, cz, band1, segments, false, false)
	mbwlAddLatheAt(pinSub, cx, baseY, cz, midGap, segments, false, false)
	mbwlAddLatheAt(stripeSub, cx, baseY, cz, band2, segments, false, false)
	mbwlAddLatheAt(pinSub, cx, baseY, cz, head, segments, false, false)
}

// mbwlAddSkittlePin builds a stouter vintage wooden pub skittle pin.
func mbwlAddSkittlePin(pinSub, stripeSub *mbwlSubmesh, cx, baseY, cz float64, segments int) {
	lower := []mbwlProfilePt{
		{0.000, 0.036},
		{0.030, 0.048},
		{0.085, 0.062},
		{0.145, 0.060},
		{0.205, 0.044},
		{0.230, 0.037},
	}
	band := []mbwlProfilePt{
		{0.230, 0.0375},
		{0.252, 0.0345},
	}
	head := []mbwlProfilePt{
		{0.252, 0.0342},
		{0.285, 0.0330},
		{0.312, 0.0230},
		{0.326, 0.0000},
	}
	mbwlAddLatheAt(pinSub, cx, baseY, cz, lower, segments, true, false)
	mbwlAddLatheAt(stripeSub, cx, baseY, cz, band, segments, false, false)
	mbwlAddLatheAt(pinSub, cx, baseY, cz, head, segments, false, false)
}

// mbwlAddBowlingBall builds a glossy sphere with 3 recessed dark finger/thumb grip holes.
func mbwlAddBowlingBall(ballSub, holeSub *mbwlSubmesh, cx, cy, cz, radius float64, segments int, yaw, pitch float64) {
	latSegs := mbwlClampInt(segments/2+2, 6, 20)
	lonSegs := mbwlClampInt(segments, 8, 32)
	mbwlAddEllipsoid(ballSub, cx, cy, cz, radius, radius, radius, latSegs, lonSegs)

	// 3 grip holes (2 finger holes + 1 thumb hole) on the upper hemisphere.
	holes := [][3]float64{
		{-0.16, 0.96, 0.22}, // middle finger
		{0.16, 0.96, 0.22},  // ring finger
		{0.00, 0.86, -0.50}, // thumb
	}
	holeRadii := []float64{radius * 0.115, radius * 0.115, radius * 0.135}
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cpitch, spitch := math.Cos(pitch), math.Sin(pitch)

	for i, h := range holes {
		// Rotate grip direction by pitch (around X) then yaw (around Y).
		x1 := h[0]
		y1 := h[1]*cpitch - h[2]*spitch
		z1 := h[1]*spitch + h[2]*cpitch

		dx := x1*cyaw + z1*syaw
		dy := y1
		dz := -x1*syaw + z1*cyaw
		dx, dy, dz = mbwlNormalize3(dx, dy, dz)

		// Place a dark recessed grip cap slightly proud of the sphere surface for clean visual read.
		px := cx + dx*(radius*0.975)
		py := cy + dy*(radius*0.975)
		pz := cz + dz*(radius*0.975)
		mbwlAddOrientedCylinder(holeSub, mbwlVec3{px, py, pz}, mbwlVec3{dx, dy, dz}, holeRadii[i], radius*0.04, 8)
	}
}

// --- Primitive geometry helpers ---

type mbwlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbwlVec3 struct {
	x, y, z float64
}

type mbwlProfilePt struct {
	y float64
	r float64
}

func (m *mbwlSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbwlNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbwlSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbwlSubmesh) AddQuad(p0, p1, p2, p3 mbwlVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mbwlTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	i0 := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	i1 := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	i2 := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	i3 := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func mbwlAddBox(m *mbwlSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuad(mbwlVec3{x0, y0, z1}, mbwlVec3{x1, y0, z1}, mbwlVec3{x1, y1, z1}, mbwlVec3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z back
	m.AddQuad(mbwlVec3{x1, y0, z0}, mbwlVec3{x0, y0, z0}, mbwlVec3{x0, y1, z0}, mbwlVec3{x1, y1, z0}, 0, 0, sx, sy)
	// +X right
	m.AddQuad(mbwlVec3{x1, y0, z1}, mbwlVec3{x1, y0, z0}, mbwlVec3{x1, y1, z0}, mbwlVec3{x1, y1, z1}, 0, 0, sz, sy)
	// -X left
	m.AddQuad(mbwlVec3{x0, y0, z0}, mbwlVec3{x0, y0, z1}, mbwlVec3{x0, y1, z1}, mbwlVec3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y top
	m.AddQuad(mbwlVec3{x0, y1, z1}, mbwlVec3{x1, y1, z1}, mbwlVec3{x1, y1, z0}, mbwlVec3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y bottom
	m.AddQuad(mbwlVec3{x0, y0, z0}, mbwlVec3{x1, y0, z0}, mbwlVec3{x1, y0, z1}, mbwlVec3{x0, y0, z1}, 0, 0, sx, sz)
}

func mbwlAddOrientedBox(m *mbwlSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rot := func(x, y, z float64) mbwlVec3 {
		// Rx
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
		// Ry
		c, s = math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
		// Rz
		c, s = math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
		return mbwlVec3{cx + x, cy + y, cz + z}
	}
	v000 := rot(-hx, -hy, -hz)
	v100 := rot(hx, -hy, -hz)
	v010 := rot(-hx, hy, -hz)
	v110 := rot(hx, hy, -hz)
	v001 := rot(-hx, -hy, hz)
	v101 := rot(hx, -hy, hz)
	v011 := rot(-hx, hy, hz)
	v111 := rot(hx, hy, hz)

	m.AddQuad(v001, v101, v111, v011, 0, 0, sx, sy) // +Z
	m.AddQuad(v100, v000, v010, v110, 0, 0, sx, sy) // -Z
	m.AddQuad(v101, v100, v110, v111, 0, 0, sz, sy) // +X
	m.AddQuad(v000, v001, v011, v010, 0, 0, sz, sy) // -X
	m.AddQuad(v011, v111, v110, v010, 0, 0, sx, sz) // +Y
	m.AddQuad(v000, v100, v101, v001, 0, 0, sx, sz) // -Y
}

// mbwlAddGutterTrough builds a concave semi-cylindrical gutter channel running along Z.
func mbwlAddGutterTrough(m *mbwlSubmesh, cx, topY, width, depth, z0, z1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	halfW := width * 0.5
	length := z1 - z0
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := math.Pi * (1.0 - t0) // Pi -> 0 (left to right)
		a1 := math.Pi * (1.0 - t1)

		x0 := cx + halfW*math.Cos(a0)
		y0 := topY - depth*math.Sin(a0)
		x1 := cx + halfW*math.Cos(a1)
		y1 := topY - depth*math.Sin(a1)

		// Concave upward-facing quad along the trough interior.
		p0 := mbwlVec3{x0, y0, z1}
		p1 := mbwlVec3{x1, y1, z1}
		p2 := mbwlVec3{x1, y1, z0}
		p3 := mbwlVec3{x0, y0, z0}
		m.AddQuad(p0, p1, p2, p3, t0, 0, t1, length)
	}
}

// mbwlAddNeonArch builds an arched glowing strip in the XY plane facing -Z/+Z.
func mbwlAddNeonArch(m *mbwlSubmesh, cx, cy, cz, rx, ry, thickness float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	halfT := thickness * 0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ix0, iy0 := cx+(rx-halfT)*c0, cy+(ry-halfT)*s0
		ox0, oy0 := cx+(rx+halfT)*c0, cy+(ry+halfT)*s0
		ix1, iy1 := cx+(rx-halfT)*c1, cy+(ry-halfT)*s1
		ox1, oy1 := cx+(rx+halfT)*c1, cy+(ry+halfT)*s1

		zf := cz - halfT
		zb := cz + halfT
		// Front face (-Z)
		m.AddQuad(mbwlVec3{ox0, oy0, zf}, mbwlVec3{ix0, iy0, zf}, mbwlVec3{ix1, iy1, zf}, mbwlVec3{ox1, oy1, zf}, 0, 0, 1, 1)
		// Back face (+Z)
		m.AddQuad(mbwlVec3{ix0, iy0, zb}, mbwlVec3{ox0, oy0, zb}, mbwlVec3{ox1, oy1, zb}, mbwlVec3{ix1, iy1, zb}, 0, 0, 1, 1)
		// Outer rim
		m.AddQuad(mbwlVec3{ox0, oy0, zb}, mbwlVec3{ox0, oy0, zf}, mbwlVec3{ox1, oy1, zf}, mbwlVec3{ox1, oy1, zb}, 0, 0, 1, 1)
		// Inner rim
		m.AddQuad(mbwlVec3{ix0, iy0, zf}, mbwlVec3{ix0, iy0, zb}, mbwlVec3{ix1, iy1, zb}, mbwlVec3{ix1, iy1, zf}, 0, 0, 1, 1)
	}
}

// mbwlAddChevron builds a flat raised triangle aiming arrow pointing toward +Z.
func mbwlAddChevron(m *mbwlSubmesh, cx, y, cz, width, length, height float64) {
	hw := width * 0.5
	hl := length * 0.5
	y0, y1 := y, y+height
	// Tip at +Z, two base corners at -Z.
	tip0 := mbwlVec3{cx, y0, cz + hl}
	l0 := mbwlVec3{cx - hw, y0, cz - hl}
	r0 := mbwlVec3{cx + hw, y0, cz - hl}

	tip1 := mbwlVec3{cx, y1, cz + hl}
	l1 := mbwlVec3{cx - hw, y1, cz - hl}
	r1 := mbwlVec3{cx + hw, y1, cz - hl}

	// Top triangle (+Y normal: (r1-l1) x (tip1-l1) -> (2hw,0,0) x (hw,0,2hl) = (0,-...,0)? Wait:
	// (tip1 - r1) x (l1 - r1): (-hw, 0, 2hl) x (-2hw, 0, 0) = (0, -4hw*hl, 0). So CCW from +Y is (l1, tip1, r1)?
	// Check: (tip1 - l1) = (hw, 0, 2hl), (r1 - l1) = (2hw, 0, 0). Cross = (0, 4*hw*hl, 0) -> +Y!
	// Wait: i(0) - j(0 - 4*hw*hl) + k(0) = (0, +4*hw*hl, 0). Yes! (l1, tip1, r1) has +Y normal.
	ia := m.AddVertex(l1.x, l1.y, l1.z, 0, 1, 0, 0, 0)
	ib := m.AddVertex(tip1.x, tip1.y, tip1.z, 0, 1, 0, 0.5, 1)
	ic := m.AddVertex(r1.x, r1.y, r1.z, 0, 1, 0, 1, 0)
	m.AddTri(ia, ib, ic)

	// Side walls.
	m.AddQuad(r0, l0, l1, r1, 0, 0, 1, 1)
	m.AddQuad(l0, tip0, tip1, l1, 0, 0, 1, 1)
	m.AddQuad(tip0, r0, r1, tip1, 0, 0, 1, 1)
}

// mbwlAddStarInlay builds a 4-point retro cosmic star inlay resting on the lane deck.
func mbwlAddStarInlay(m *mbwlSubmesh, cx, y, cz, radius, height float64) {
	inner := radius * 0.34
	pts := 8
	y0, y1 := y, y+height
	centerTop := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	for i := 0; i < pts; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(pts)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(pts)
		r0 := radius
		if i%2 == 1 {
			r0 = inner
		}
		r1 := radius
		if (i+1)%2 == 1 {
			r1 = inner
		}
		x0, z0 := cx+r0*math.Cos(a0), cz+r0*math.Sin(a0)
		x1, z1 := cx+r1*math.Cos(a1), cz+r1*math.Sin(a1)
		// Top fan triangle (CCW when viewed from +Y: a1 before a0 since +X,+Z is clockwise in XZ).
		v1 := m.AddVertex(x1, y1, z1, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		v0 := m.AddVertex(x0, y1, z0, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		m.AddTri(centerTop, v1, v0)
		// Outer rim wall.
		m.AddQuad(mbwlVec3{x1, y0, z1}, mbwlVec3{x0, y0, z0}, mbwlVec3{x0, y1, z0}, mbwlVec3{x1, y1, z1}, 0, 0, 1, 1)
	}
}

// mbwlAddLatheAt revolves a vertical profile around (cx, baseY, cz) with outward unit normals and UVs.
func mbwlAddLatheAt(m *mbwlSubmesh, cx, baseY, cz float64, pts []mbwlProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}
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
		nr, ny := dy, -dr
		nLen := math.Hypot(nr, ny)
		if nLen < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nLen
			ny /= nLen
		}

		for s := 0; s < segments; s++ {
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)
			a0 := 2.0 * math.Pi * u0
			a1 := 2.0 * math.Pi * u1
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Outward normal at angle a: (nr*cos(a), ny, nr*sin(a)).
			x00, y00, z00 := cx+p0.r*c0, baseY+p0.y, cz+p0.r*s0
			x10, y10, z10 := cx+p0.r*c1, baseY+p0.y, cz+p0.r*s1
			x01, y01, z01 := cx+p1.r*c0, baseY+p1.y, cz+p1.r*s0
			x11, y11, z11 := cx+p1.r*c1, baseY+p1.y, cz+p1.r*s1

			nx0, nz0 := nr*c0, nr*s0
			nx1, nz1 := nr*c1, nr*s1

			if p0.r > 1e-6 && p1.r > 1e-6 {
				i00 := m.AddVertex(x00, y00, z00, nx0, ny, nz0, u0, vCoords[i])
				i10 := m.AddVertex(x10, y10, z10, nx1, ny, nz1, u1, vCoords[i])
				i01 := m.AddVertex(x01, y01, z01, nx0, ny, nz0, u0, vCoords[i+1])
				i11 := m.AddVertex(x11, y11, z11, nx1, ny, nz1, u1, vCoords[i+1])
				// Winding: (i01 - i00) x (i10 - i00) points outward.
				m.AddTri(i00, i01, i11)
				m.AddTri(i00, i11, i10)
			} else if p1.r <= 1e-6 && p0.r > 1e-6 {
				i00 := m.AddVertex(x00, y00, z00, nx0, ny, nz0, u0, vCoords[i])
				i10 := m.AddVertex(x10, y10, z10, nx1, ny, nz1, u1, vCoords[i])
				iTop := m.AddVertex(cx, baseY+p1.y, cz, 0, 1, 0, (u0+u1)*0.5, vCoords[i+1])
				m.AddTri(i00, iTop, i10)
			} else if p0.r <= 1e-6 && p1.r > 1e-6 {
				iBot := m.AddVertex(cx, baseY+p0.y, cz, 0, -1, 0, (u0+u1)*0.5, vCoords[i])
				i01 := m.AddVertex(x01, y01, z01, nx0, ny, nz0, u0, vCoords[i+1])
				i11 := m.AddVertex(x11, y11, z11, nx1, ny, nz1, u1, vCoords[i+1])
				m.AddTri(iBot, i01, i11)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		r := pts[0].r
		y := baseY + pts[0].y
		center := m.AddVertex(cx, y, cz, 0, -1, 0, 0.5, 0.5)
		for s := 0; s < segments; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segments)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			v0 := m.AddVertex(cx+r*math.Cos(a0), y, cz+r*math.Sin(a0), 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.AddVertex(cx+r*math.Cos(a1), y, cz+r*math.Sin(a1), 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.AddTri(center, v0, v1)
		}
	}
	if capTop && pts[len(pts)-1].r > 1e-6 {
		last := pts[len(pts)-1]
		r := last.r
		y := baseY + last.y
		center := m.AddVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
		for s := 0; s < segments; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segments)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			v0 := m.AddVertex(cx+r*math.Cos(a0), y, cz+r*math.Sin(a0), 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.AddVertex(cx+r*math.Cos(a1), y, cz+r*math.Sin(a1), 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.AddTri(center, v1, v0)
		}
	}
}

func mbwlAddCylinder(m *mbwlSubmesh, cx, baseY, cz, rBot, rTop, height float64, segments int, capBottom, capTop bool) {
	pts := []mbwlProfilePt{
		{0, rBot},
		{height, rTop},
	}
	mbwlAddLatheAt(m, cx, baseY, cz, pts, segments, capBottom, capTop)
}

func mbwlAddCylinderX(m *mbwlSubmesh, x0, x1, cy, cz, r float64, segments int) {
	if segments < 4 {
		segments = 4
	}
	length := x1 - x0
	for s := 0; s < segments; s++ {
		u0 := float64(s) / float64(segments)
		u1 := float64(s+1) / float64(segments)
		a0 := 2.0 * math.Pi * u0
		a1 := 2.0 * math.Pi * u1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i00 := m.AddVertex(x0, cy+r*c0, cz+r*s0, 0, c0, s0, 0, u0)
		i10 := m.AddVertex(x1, cy+r*c0, cz+r*s0, 0, c0, s0, length, u0)
		i01 := m.AddVertex(x0, cy+r*c1, cz+r*s1, 0, c1, s1, 0, u1)
		i11 := m.AddVertex(x1, cy+r*c1, cz+r*s1, 0, c1, s1, length, u1)
		m.AddTri(i00, i11, i10)
		m.AddTri(i00, i01, i11)
	}
}

func mbwlAddCylinderZ(m *mbwlSubmesh, cx, cy, z0, z1, r float64, segments int) {
	if segments < 4 {
		segments = 4
	}
	length := z1 - z0
	for s := 0; s < segments; s++ {
		u0 := float64(s) / float64(segments)
		u1 := float64(s+1) / float64(segments)
		a0 := 2.0 * math.Pi * u0
		a1 := 2.0 * math.Pi * u1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i00 := m.AddVertex(cx+r*c0, cy+r*s0, z0, c0, s0, 0, 0, u0)
		i10 := m.AddVertex(cx+r*c0, cy+r*s0, z1, c0, s0, 0, length, u0)
		i01 := m.AddVertex(cx+r*c1, cy+r*s1, z0, c1, s1, 0, 0, u1)
		i11 := m.AddVertex(cx+r*c1, cy+r*s1, z1, c1, s1, 0, length, u1)
		m.AddTri(i00, i01, i11)
		m.AddTri(i00, i11, i10)
	}
}

func mbwlAddOrientedCylinder(m *mbwlSubmesh, base, axis mbwlVec3, r, length float64, segments int) {
	if segments < 4 {
		segments = 4
	}
	u, v, w := mbwlOrthoBasis(axis)
	top := mbwlVec3{base.x + w.x*length, base.y + w.y*length, base.z + w.z*length}
	topCenter := m.AddVertex(top.x, top.y, top.z, w.x, w.y, w.z, 0.5, 0.5)
	for s := 0; s < segments; s++ {
		a0 := 2.0 * math.Pi * float64(s) / float64(segments)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := mbwlVec3{u.x*c0 + v.x*s0, u.y*c0 + v.y*s0, u.z*c0 + v.z*s0}
		n1 := mbwlVec3{u.x*c1 + v.x*s1, u.y*c1 + v.y*s1, u.z*c1 + v.z*s1}

		b0 := mbwlVec3{base.x + n0.x*r, base.y + n0.y*r, base.z + n0.z*r}
		b1 := mbwlVec3{base.x + n1.x*r, base.y + n1.y*r, base.z + n1.z*r}
		t0 := mbwlVec3{top.x + n0.x*r, top.y + n0.y*r, top.z + n0.z*r}
		t1 := mbwlVec3{top.x + n1.x*r, top.y + n1.y*r, top.z + n1.z*r}

		ib0 := m.AddVertex(b0.x, b0.y, b0.z, n0.x, n0.y, n0.z, float64(s)/float64(segments), 0)
		ib1 := m.AddVertex(b1.x, b1.y, b1.z, n1.x, n1.y, n1.z, float64(s+1)/float64(segments), 0)
		it0 := m.AddVertex(t0.x, t0.y, t0.z, n0.x, n0.y, n0.z, float64(s)/float64(segments), 1)
		it1 := m.AddVertex(t1.x, t1.y, t1.z, n1.x, n1.y, n1.z, float64(s+1)/float64(segments), 1)
		m.AddTri(ib0, ib1, it1)
		m.AddTri(ib0, it1, it0)

		ct0 := m.AddVertex(t0.x, t0.y, t0.z, w.x, w.y, w.z, 0.5+0.5*c0, 0.5+0.5*s0)
		ct1 := m.AddVertex(t1.x, t1.y, t1.z, w.x, w.y, w.z, 0.5+0.5*c1, 0.5+0.5*s1)
		m.AddTri(topCenter, ct0, ct1)
	}
}

func mbwlAddEllipsoid(m *mbwlSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	baseIdx := uint32(len(m.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		theta := math.Pi * v
		st, ct := math.Sin(theta), math.Cos(theta)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			phi := 2.0 * math.Pi * u
			sp, cp := math.Sin(phi), math.Cos(phi)

			nx := st * cp
			ny := ct
			nz := st * sp
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			// Ellipsoid outward normal is (nx/rx, ny/ry, nz/rz) normalized.
			m.AddVertex(px, py, pz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := baseIdx + uint32(lat)*stride + uint32(lon)
			b := a + 1
			c := a + stride
			d := c + 1
			if lat > 0 {
				m.AddTri(a, b, d)
			}
			if lat < latSegs-1 {
				m.AddTri(a, d, c)
			}
		}
	}
}

// --- Math, PRNG, color, and file helpers ---

type mbwlRNG struct {
	state uint64
}

func mbwlNewRNG(seed int64) *mbwlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mbwlRNG{state: s}
}

func (r *mbwlRNG) Next() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mbwlRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(1<<53)
}

func (r *mbwlRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func (r *mbwlRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Next() % uint64(n))
}

func mbwlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbwlTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mbwlNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mbwlOrthoBasis(axis mbwlVec3) (mbwlVec3, mbwlVec3, mbwlVec3) {
	wx, wy, wz := mbwlNormalize3(axis.x, axis.y, axis.z)
	w := mbwlVec3{wx, wy, wz}
	ref := mbwlVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbwlVec3{1, 0, 0}
	}
	ux, uy, uz := mbwlNormalize3(
		ref.y*w.z-ref.z*w.y,
		ref.z*w.x-ref.x*w.z,
		ref.x*w.y-ref.y*w.x,
	)
	u := mbwlVec3{ux, uy, uz}
	vx, vy, vz := mbwlNormalize3(
		w.y*u.z-w.z*u.y,
		w.z*u.x-w.x*u.z,
		w.x*u.y-w.y*u.x,
	)
	return u, mbwlVec3{vx, vy, vz}, w
}

func mbwlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbwlAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func mbwlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbwlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbwlParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mbwlSRGBToLinear(float64(r) / 255.0),
		mbwlSRGBToLinear(float64(g) / 255.0),
		mbwlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbwlSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbwlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbowling-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
