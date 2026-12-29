package authorseamrepair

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
	mbikDefaultStyle      = "bicycle"
	mbikDefaultFrameColor = "#c82b24"
	mbikDefaultTrimColor  = "#cfd5dc"
	mbikDefaultGlowColor  = "#38e8ff"
	mbikDefaultLit        = true
	mbikDefaultBasket     = false

	mbikMinLength = 0.4
	mbikMaxLength = 10.0

	mbikEmissiveStrength = 2.8
	mbikTailEmissive     = 2.2
)

// MeshBikeOptions configures BuildMeshBike and WriteMeshBikeGLB.
type MeshBikeOptions struct {
	Style      string
	Length     float64
	Lit        bool
	Basket     bool
	FrameColor string
	TrimColor  string
	GlowColor  string
}

// DefaultMeshBikeOptions returns the default procedural two-wheel vehicle options.
func DefaultMeshBikeOptions() MeshBikeOptions {
	return MeshBikeOptions{
		Style:      mbikDefaultStyle,
		Length:     0,
		Lit:        mbikDefaultLit,
		Basket:     mbikDefaultBasket,
		FrameColor: mbikDefaultFrameColor,
		TrimColor:  mbikDefaultTrimColor,
		GlowColor:  mbikDefaultGlowColor,
	}
}

// MeshBikeReport summarizes a BuildMeshBike or WriteMeshBikeGLB run.
type MeshBikeReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Lit         bool       `json:"lit"`
	Basket      bool       `json:"basket"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbikNormalizedOpts struct {
	style      string
	length     float64
	lit        bool
	basket     bool
	frameColor math3d.Vec4
	trimColor  math3d.Vec4
	glowColor  math3d.Vec4
}

func mbikDefaultLengthForStyle(style string) float64 {
	switch style {
	case "bicycle":
		return 1.80
	case "sport":
		return 2.08
	case "chopper":
		return 2.25
	case "scooter":
		return 1.86
	case "lightcycle":
		return 2.20
	default:
		return 1.90
	}
}

func mbikNormalizeOptions(opts MeshBikeOptions) (mbikNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbikDefaultStyle
	}
	switch style {
	case "bicycle", "sport", "chopper", "scooter", "lightcycle":
	default:
		return mbikNormalizedOpts{}, fmt.Errorf("gen mesh bike: unsupported style %q (want bicycle, sport, chopper, scooter, or lightcycle)", opts.Style)
	}

	if !mbikIsFinite(opts.Length) || opts.Length < 0 {
		return mbikNormalizedOpts{}, fmt.Errorf("gen mesh bike: length must be finite and >= 0, got %v", opts.Length)
	}
	length := opts.Length
	if length == 0 {
		length = mbikDefaultLengthForStyle(style)
	} else if length < mbikMinLength || length > mbikMaxLength {
		return mbikNormalizedOpts{}, fmt.Errorf("gen mesh bike: length must be 0 or in [%.1f, %.1f], got %v", mbikMinLength, mbikMaxLength, opts.Length)
	}

	rawFrame := strings.TrimSpace(opts.FrameColor)
	if rawFrame == "" {
		rawFrame = mbikDefaultFrameColor
	}
	frameColor, err := mbikParseHexLinearVec4(rawFrame)
	if err != nil {
		return mbikNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = mbikDefaultTrimColor
	}
	trimColor, err := mbikParseHexLinearVec4(rawTrim)
	if err != nil {
		return mbikNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = mbikDefaultGlowColor
	}
	glowColor, err := mbikParseHexLinearVec4(rawGlow)
	if err != nil {
		return mbikNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mbikNormalizedOpts{
		style:      style,
		length:     length,
		lit:        opts.Lit,
		basket:     opts.Basket,
		frameColor: frameColor,
		trimColor:  trimColor,
		glowColor:  glowColor,
	}, nil
}

// BuildMeshBike constructs a deterministic procedural two-wheel vehicle model grounded at Y=0 and facing +Z.
func BuildMeshBike(opts MeshBikeOptions) (*scenemodel.Built, MeshBikeReport, error) {
	cfg, err := mbikNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBikeReport{}, err
	}

	frame := &mbikMesh{}
	trim := &mbikMesh{}
	rubber := &mbikMesh{}
	glass := &mbikMesh{}
	glow := &mbikMesh{}
	tail := &mbikMesh{}

	switch cfg.style {
	case "bicycle":
		mbikBuildBicycle(cfg, frame, trim, rubber, glow, tail)
	case "sport":
		mbikBuildSport(cfg, frame, trim, rubber, glass, glow, tail)
	case "chopper":
		mbikBuildChopper(cfg, frame, trim, rubber, glow, tail)
	case "scooter":
		mbikBuildScooter(cfg, frame, trim, rubber, glass, glow, tail)
	case "lightcycle":
		mbikBuildLightcycle(cfg, frame, trim, rubber, glass, glow, tail)
	}

	allMeshes := []*mbikMesh{frame, trim, rubber, glass, glow, tail}
	mbikNormalizePlacement(allMeshes, cfg.length)

	frameRough := 0.28
	frameMetal := 0.35
	if cfg.style == "lightcycle" {
		frameRough = 0.16
		frameMetal = 0.58
	} else if cfg.style == "scooter" {
		frameRough = 0.22
		frameMetal = 0.20
	}

	glowBase := cfg.glowColor
	glowEmissive := math3d.Vec3{}
	tailBase := math3d.Vec4{X: 0.45, Y: 0.03, Z: 0.03, W: 1}
	tailEmissive := math3d.Vec3{}
	if cfg.lit {
		glowEmissive = math3d.Vec3{
			X: cfg.glowColor.X * mbikEmissiveStrength,
			Y: cfg.glowColor.Y * mbikEmissiveStrength,
			Z: cfg.glowColor.Z * mbikEmissiveStrength,
		}
		tailBase = math3d.Vec4{X: 0.85, Y: 0.06, Z: 0.05, W: 1}
		tailEmissive = math3d.Vec3{
			X: 0.90 * mbikTailEmissive,
			Y: 0.08 * mbikTailEmissive,
			Z: 0.05 * mbikTailEmissive,
		}
	} else {
		glowBase = math3d.Vec4{
			X: cfg.glowColor.X * 0.22,
			Y: cfg.glowColor.Y * 0.22,
			Z: cfg.glowColor.Z * 0.22,
			W: 1,
		}
	}

	type mbikSlot struct {
		name      string
		mesh      *mbikMesh
		color     math3d.Vec4
		roughness float64
		metallic  float64
		emissive  math3d.Vec3
	}

	slots := []mbikSlot{
		{
			name:      "frame",
			mesh:      frame,
			color:     cfg.frameColor,
			roughness: frameRough,
			metallic:  frameMetal,
		},
		{
			name:      "trim",
			mesh:      trim,
			color:     cfg.trimColor,
			roughness: 0.20,
			metallic:  0.90,
		},
		{
			name:      "rubber",
			mesh:      rubber,
			color:     math3d.Vec4{X: 0.025, Y: 0.027, Z: 0.030, W: 1},
			roughness: 0.86,
			metallic:  0.04,
		},
		{
			name:      "glass",
			mesh:      glass,
			color:     math3d.Vec4{X: 0.025, Y: 0.045, Z: 0.075, W: 1},
			roughness: 0.10,
			metallic:  0.15,
		},
		{
			name:      "glow",
			mesh:      glow,
			color:     glowBase,
			roughness: 0.15,
			metallic:  0.05,
			emissive:  glowEmissive,
		},
		{
			name:      "taillight",
			mesh:      tail,
			color:     tailBase,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  tailEmissive,
		},
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.mesh.Empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.pos,
			Normals:   sl.mesh.nrm,
			UVs:       sl.mesh.uv,
			Indices:   sl.mesh.idx,
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: float32(sl.roughness),
				Metallic:  float32(sl.metallic),
				Emissive:  sl.emissive,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mbikCleanZero(bMin[axis])
		bMax[axis] = mbikCleanZero(bMax[axis])
	}

	nodeName := "bike_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshBikeReport{}, err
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

	report := MeshBikeReport{
		Style:       cfg.style,
		Length:      bMax[2] - bMin[2],
		Lit:         cfg.lit,
		Basket:      cfg.basket,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshBikeGLB generates a procedural two-wheel vehicle and writes it atomically as a GLB file.
func WriteMeshBikeGLB(outPath string, opts MeshBikeOptions) (MeshBikeReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshBikeReport{}, errors.New("gen mesh bike: output path is required")
	}
	built, report, err := BuildMeshBike(opts)
	if err != nil {
		return MeshBikeReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBikeReport{}, fmt.Errorf("gen mesh bike: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBikeReport{}, err
	}
	if err := mbikWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBikeReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// ---------------------------------------------------------------------------
// Style 1: Classic diamond-frame commuter bicycle
// ---------------------------------------------------------------------------

func mbikBuildBicycle(cfg mbikNormalizedOpts, frame, trim, rubber, glow, tail *mbikMesh) {
	const (
		wheelR  = 0.34
		tireR   = 0.026
		rearZ   = -0.56
		frontZ  = 0.56
		axleY   = wheelR
		bbZ     = -0.10
		bbY     = 0.30
		seatZ   = -0.24
		seatY   = 0.78
		headBot = 0.64
		headTop = 0.80
		headZ   = 0.42
	)

	// Rear and front spoked wheels.
	mbikAddSpokedWheel(rubber, trim, mbikV(0, axleY, rearZ), wheelR, tireR, 1.0, 14, 0.028)
	mbikAddSpokedWheel(rubber, trim, mbikV(0, axleY, frontZ), wheelR, tireR, 1.0, 14, 0.024)

	// Fenders wrapping upper wheel arcs.
	mbikAddFenderArc(frame, mbikV(0, axleY, rearZ), wheelR+0.015, 0.052, 0.010, -0.35*math.Pi, 0.52*math.Pi, 14)
	mbikAddFenderArc(frame, mbikV(0, axleY, frontZ), wheelR+0.015, 0.050, 0.010, 0.38*math.Pi, 0.92*math.Pi, 12)

	// Classic diamond frame tubes.
	pBB := mbikV(0, bbY, bbZ)
	pSeat := mbikV(0, seatY, seatZ)
	pHeadBot := mbikV(0, headBot, headZ)
	pHeadTop := mbikV(0, headTop, headZ-0.05)

	mbikAddTube(frame, pBB, pSeat, 0.017, 0.016, 10, true, true)
	mbikAddTube(frame, pBB, pHeadBot, 0.018, 0.017, 10, true, true)
	mbikAddTube(frame, pSeat, pHeadTop, 0.015, 0.015, 10, true, true)
	mbikAddTube(frame, pHeadBot, pHeadTop, 0.020, 0.020, 10, true, true)

	// Rear chainstays and seatstays (left & right).
	for _, side := range []float64{-1, 1} {
		rearHub := mbikV(side*0.055, axleY, rearZ)
		bbSide := mbikV(side*0.032, bbY, bbZ)
		seatSide := mbikV(side*0.022, seatY-0.02, seatZ)
		mbikAddTube(frame, bbSide, rearHub, 0.010, 0.008, 8, true, true)
		mbikAddTube(frame, seatSide, rearHub, 0.009, 0.007, 8, true, true)

		// Front fork blades from head tube bottom to front axle.
		crown := mbikV(side*0.036, headBot-0.02, headZ)
		frontHub := mbikV(side*0.048, axleY, frontZ)
		mbikAddTube(frame, crown, frontHub, 0.012, 0.009, 8, true, true)
	}
	// Fork crown bridge.
	mbikAddTube(trim, mbikV(-0.040, headBot-0.02, headZ), mbikV(0.040, headBot-0.02, headZ), 0.015, 0.015, 8, true, true)

	// Stem and swept commuter handlebars.
	stemTop := mbikV(0, 0.94, headZ-0.08)
	mbikAddTube(trim, pHeadTop, stemTop, 0.013, 0.013, 8, true, true)
	mbikAddTube(trim, stemTop, mbikV(0, 0.95, headZ-0.02), 0.014, 0.014, 8, true, true)
	barCenter := mbikV(0, 0.95, headZ-0.02)
	for _, side := range []float64{-1, 1} {
		barMid := mbikV(side*0.18, 0.96, headZ-0.06)
		barEnd := mbikV(side*0.29, 0.94, headZ-0.15)
		mbikAddTube(trim, barCenter, barMid, 0.011, 0.011, 8, true, true)
		mbikAddTube(trim, barMid, barEnd, 0.011, 0.011, 8, true, true)
		// Rubber grips.
		gripStart := mbikLerp3(barMid, barEnd, 0.25)
		mbikAddTube(rubber, gripStart, barEnd, 0.015, 0.015, 8, true, true)
	}

	// Seat post and sculpted saddle.
	saddlePos := mbikV(0, 0.91, seatZ-0.04)
	mbikAddTube(trim, pSeat, saddlePos, 0.012, 0.011, 8, true, true)
	mbikAddSweepProfile(rubber,
		[]math3d.Vec3{
			mbikV(0, 0.92, seatZ-0.16),
			mbikV(0, 0.915, seatZ-0.06),
			mbikV(0, 0.918, seatZ+0.03),
			mbikV(0, 0.915, seatZ+0.10),
		},
		[]float64{0.085, 0.075, 0.042, 0.022},
		[]float64{0.024, 0.022, 0.018, 0.014},
		10,
	)

	// Pedal crankset, chainring, and pedals.
	mbikAddCylinderX(trim, pBB, 0.024, 0.08, 12)
	mbikAddCylinderX(trim, mbikV(0.048, bbY, bbZ), 0.092, 0.008, 18)
	// Chain guard / chain run to rear hub.
	mbikAddOrientedBox(trim, mbikV(0.052, bbY+0.045, bbZ), mbikV(0.052, axleY+0.025, rearZ), 0.010, 0.014)
	mbikAddOrientedBox(trim, mbikV(0.052, bbY-0.045, bbZ), mbikV(0.052, axleY-0.025, rearZ), 0.010, 0.014)

	// Crank arms (left up-forward, right down-back) + rubber pedals.
	leftPedal := mbikV(-0.085, bbY+0.13, bbZ+0.09)
	rightPedal := mbikV(0.085, bbY-0.13, bbZ-0.09)
	mbikAddTube(trim, mbikV(-0.055, bbY, bbZ), leftPedal, 0.009, 0.008, 6, true, true)
	mbikAddTube(trim, mbikV(0.055, bbY, bbZ), rightPedal, 0.009, 0.008, 6, true, true)
	mbikAddBox(rubber, math3d.Vec3{X: -0.125, Y: leftPedal.Y, Z: leftPedal.Z}, mbikV(0.085, 0.022, 0.065))
	mbikAddBox(rubber, math3d.Vec3{X: 0.125, Y: rightPedal.Y, Z: rightPedal.Z}, mbikV(0.085, 0.022, 0.065))

	// Front round lamp & rear reflector/taillight.
	lampCenter := mbikV(0, 0.77, headZ+0.08)
	mbikAddCylinderZ(trim, lampCenter, 0.034, 0.055, 12)
	mbikAddCylinderZ(glow, mbikV(0, 0.77, headZ+0.108), 0.030, 0.012, 12)
	mbikAddBox(tail, mbikV(0, 0.64, rearZ-0.25), mbikV(0.028, 0.042, 0.020))

	// Rear luggage rack.
	mbikAddTube(trim, mbikV(-0.07, 0.72, rearZ+0.18), mbikV(-0.07, 0.72, rearZ-0.16), 0.007, 0.007, 6, true, true)
	mbikAddTube(trim, mbikV(0.07, 0.72, rearZ+0.18), mbikV(0.07, 0.72, rearZ-0.16), 0.007, 0.007, 6, true, true)
	mbikAddTube(trim, mbikV(-0.07, 0.72, rearZ-0.16), mbikV(0.07, 0.72, rearZ-0.16), 0.007, 0.007, 6, true, true)
	for _, side := range []float64{-1, 1} {
		mbikAddTube(trim, mbikV(side*0.07, 0.72, rearZ-0.14), mbikV(side*0.055, axleY, rearZ), 0.006, 0.006, 6, true, true)
	}

	// Optional front wire basket.
	if cfg.basket {
		basketCenter := mbikV(0, 0.80, headZ+0.17)
		mbikAddWireBasket(trim, basketCenter, 0.30, 0.20, 0.22)
		// Stays connecting basket bottom to front axle.
		for _, side := range []float64{-1, 1} {
			mbikAddTube(trim, mbikV(side*0.10, 0.70, headZ+0.15), mbikV(side*0.048, axleY, frontZ), 0.006, 0.006, 6, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Modern aerodynamic sportbike motorcycle
// ---------------------------------------------------------------------------

func mbikBuildSport(cfg mbikNormalizedOpts, frame, trim, rubber, glass, glow, tail *mbikMesh) {
	const (
		wheelR = 0.31
		tireR  = 0.075
		rearZ  = -0.68
		frontZ = 0.70
		axleY  = wheelR
	)

	// Wide sport tires & 5-spoke mag wheels.
	mbikAddMagWheel(rubber, trim, mbikV(0, axleY, rearZ), wheelR, tireR, 1.35, 5, 0.08)
	mbikAddMagWheel(rubber, trim, mbikV(0, axleY, frontZ), wheelR, tireR*0.88, 1.10, 5, 0.075)

	// Dual front brake rotors & inverted telescopic front forks.
	for _, side := range []float64{-1, 1} {
		mbikAddCylinderX(trim, mbikV(side*0.072, axleY, frontZ), 0.145, 0.010, 18)
		forkTop := mbikV(side*0.095, 0.84, 0.45)
		forkBot := mbikV(side*0.095, axleY, frontZ)
		mbikAddTube(trim, forkTop, forkBot, 0.024, 0.020, 10, true, true)
		// Clip-on sport handlebars + rubber grips.
		barEnd := mbikV(side*0.30, 0.81, 0.34)
		mbikAddTube(trim, forkTop, barEnd, 0.014, 0.013, 8, true, true)
		mbikAddTube(rubber, mbikLerp3(forkTop, barEnd, 0.45), barEnd, 0.018, 0.018, 8, true, true)
	}
	// Front fender.
	mbikAddFenderArc(frame, mbikV(0, axleY, frontZ), wheelR+0.012, 0.14, 0.016, 0.32*math.Pi, 0.82*math.Pi, 12)

	// Rear swingarm & engine block core.
	for _, side := range []float64{-1, 1} {
		mbikAddOrientedBox(trim, mbikV(side*0.12, axleY, rearZ), mbikV(side*0.11, 0.40, -0.18), 0.036, 0.055)
	}
	mbikAddBox(trim, mbikV(0, 0.43, 0.06), mbikV(0.32, 0.30, 0.42))
	// Twin spar perimeter frame rails.
	for _, side := range []float64{-1, 1} {
		mbikAddOrientedBox(trim, mbikV(side*0.15, 0.56, -0.18), mbikV(side*0.12, 0.74, 0.42), 0.032, 0.052)
	}

	// Sculpted aerodynamic front nose fairing & side fairings.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.62, 0.08),
			mbikV(0, 0.66, 0.32),
			mbikV(0, 0.72, 0.56),
			mbikV(0, 0.73, 0.78),
			mbikV(0, 0.68, 0.90),
		},
		[]float64{0.21, 0.23, 0.21, 0.14, 0.06},
		[]float64{0.24, 0.25, 0.20, 0.11, 0.05},
		14,
	)
	// Lower belly pan fairing.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.26, -0.16),
			mbikV(0, 0.25, 0.12),
			mbikV(0, 0.30, 0.40),
			mbikV(0, 0.44, 0.58),
		},
		[]float64{0.15, 0.18, 0.16, 0.10},
		[]float64{0.08, 0.10, 0.10, 0.07},
		12,
	)

	// Raked aerodynamic tinted windscreen.
	mbikAddSweepProfile(glass,
		[]math3d.Vec3{
			mbikV(0, 0.78, 0.75),
			mbikV(0, 0.90, 0.58),
			mbikV(0, 0.98, 0.42),
			mbikV(0, 1.00, 0.32),
		},
		[]float64{0.13, 0.16, 0.15, 0.11},
		[]float64{0.025, 0.032, 0.028, 0.018},
		10,
	)

	// Sculpted fuel tank.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.76, -0.18),
			mbikV(0, 0.85, 0.00),
			mbikV(0, 0.88, 0.18),
			mbikV(0, 0.82, 0.36),
		},
		[]float64{0.14, 0.21, 0.20, 0.12},
		[]float64{0.08, 0.13, 0.12, 0.07},
		14,
	)

	// Rider seat & stepped tail cowl.
	mbikAddSweepProfile(rubber,
		[]math3d.Vec3{
			mbikV(0, 0.76, -0.52),
			mbikV(0, 0.73, -0.34),
			mbikV(0, 0.74, -0.16),
		},
		[]float64{0.13, 0.14, 0.11},
		[]float64{0.045, 0.042, 0.036},
		10,
	)
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.90, -0.92),
			mbikV(0, 0.86, -0.72),
			mbikV(0, 0.79, -0.50),
			mbikV(0, 0.72, -0.26),
		},
		[]float64{0.06, 0.12, 0.15, 0.14},
		[]float64{0.045, 0.075, 0.085, 0.07},
		12,
	)

	// Dual upswept exhaust pipes & mufflers.
	for _, side := range []float64{-1, 1} {
		mbikAddTube(trim, mbikV(side*0.14, 0.30, 0.18), mbikV(side*0.18, 0.28, -0.26), 0.022, 0.024, 10, true, true)
		mbikAddTube(trim, mbikV(side*0.18, 0.28, -0.26), mbikV(side*0.20, 0.48, -0.76), 0.030, 0.042, 12, true, true)
	}

	// Dual aggressive glowing headlights & LED tail strip.
	for _, side := range []float64{-1, 1} {
		mbikAddOrientedBox(glow, mbikV(side*0.075, 0.71, 0.84), mbikV(side*0.125, 0.74, 0.78), 0.038, 0.032)
	}
	mbikAddBox(tail, mbikV(0, 0.89, -0.92), mbikV(0.11, 0.036, 0.026))
}

// ---------------------------------------------------------------------------
// Style 3: Classic chrome chopper cruiser motorcycle
// ---------------------------------------------------------------------------

func mbikBuildChopper(cfg mbikNormalizedOpts, frame, trim, rubber, glow, tail *mbikMesh) {
	const (
		rearR  = 0.30
		frontR = 0.34
		rearZ  = -0.72
		frontZ = 0.86
	)

	// Fat rear cruiser tire & tall narrow front spoked wheel.
	mbikAddSpokedWheel(rubber, trim, mbikV(0, rearR, rearZ), rearR, 0.095, 1.55, 12, 0.065)
	mbikAddSpokedWheel(rubber, trim, mbikV(0, frontR, frontZ), frontR, 0.048, 1.05, 16, 0.045)

	// Deep cruiser fenders.
	mbikAddFenderArc(frame, mbikV(0, rearR, rearZ), rearR+0.015, 0.22, 0.018, -0.18*math.Pi, 0.65*math.Pi, 14)
	mbikAddFenderArc(frame, mbikV(0, frontR, frontZ), frontR+0.012, 0.11, 0.014, 0.35*math.Pi, 0.80*math.Pi, 12)

	// Extended raked chrome front forks.
	neckPos := mbikV(0, 0.90, 0.36)
	for _, side := range []float64{-1, 1} {
		top := mbikV(side*0.10, 0.98, 0.30)
		bot := mbikV(side*0.09, frontR, frontZ)
		mbikAddTube(trim, top, bot, 0.022, 0.019, 10, true, true)
	}
	// Triple tree clamps.
	mbikAddBox(trim, mbikV(0, 0.94, 0.33), mbikV(0.24, 0.032, 0.065))
	mbikAddBox(trim, mbikV(0, 0.80, 0.44), mbikV(0.24, 0.032, 0.065))

	// High ape-hanger handlebars.
	for _, side := range []float64{-1, 1} {
		riser := mbikV(side*0.06, 1.05, 0.27)
		elbow := mbikV(side*0.24, 1.06, 0.24)
		top := mbikV(side*0.28, 1.32, 0.16)
		gripEnd := mbikV(side*0.40, 1.30, 0.04)
		mbikAddTube(trim, mbikV(side*0.06, 0.95, 0.32), riser, 0.014, 0.014, 8, true, true)
		mbikAddTube(trim, riser, elbow, 0.014, 0.014, 8, true, true)
		mbikAddTube(trim, elbow, top, 0.014, 0.014, 8, true, true)
		mbikAddTube(trim, top, gripEnd, 0.014, 0.014, 8, true, true)
		mbikAddTube(rubber, mbikLerp3(top, gripEnd, 0.35), gripEnd, 0.020, 0.020, 8, true, true)
	}

	// Hardtail chopper cradle frame.
	mbikAddTube(frame, neckPos, mbikV(0, 0.62, -0.28), 0.022, 0.020, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mbikAddTube(frame, mbikV(side*0.04, 0.84, 0.38), mbikV(side*0.11, 0.24, 0.24), 0.018, 0.018, 8, true, true)
		mbikAddTube(frame, mbikV(side*0.11, 0.24, 0.24), mbikV(side*0.14, 0.24, -0.26), 0.018, 0.018, 8, true, true)
		mbikAddTube(frame, mbikV(side*0.14, 0.24, -0.26), mbikV(side*0.14, rearR, rearZ), 0.018, 0.016, 8, true, true)
		mbikAddTube(frame, mbikV(side*0.08, 0.62, -0.28), mbikV(side*0.14, rearR, rearZ), 0.016, 0.015, 8, true, true)
	}

	// V-Twin chrome engine cylinders & crankcase.
	mbikAddCylinderX(trim, mbikV(0, 0.34, 0.02), 0.12, 0.28, 14)
	mbikAddTube(trim, mbikV(0, 0.36, 0.02), mbikV(0, 0.60, 0.16), 0.085, 0.078, 12, true, true)
	mbikAddTube(trim, mbikV(0, 0.36, 0.02), mbikV(0, 0.60, -0.12), 0.085, 0.078, 12, true, true)

	// Teardrop fuel tank.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.66, -0.14),
			mbikV(0, 0.78, 0.02),
			mbikV(0, 0.86, 0.20),
			mbikV(0, 0.88, 0.34),
		},
		[]float64{0.09, 0.18, 0.19, 0.11},
		[]float64{0.06, 0.11, 0.11, 0.06},
		14,
	)

	// Low slung cruiser saddle & sissy bar backrest.
	mbikAddSweepProfile(rubber,
		[]math3d.Vec3{
			mbikV(0, 0.64, -0.60),
			mbikV(0, 0.58, -0.40),
			mbikV(0, 0.60, -0.18),
		},
		[]float64{0.15, 0.17, 0.11},
		[]float64{0.048, 0.045, 0.038},
		10,
	)
	for _, side := range []float64{-1, 1} {
		mbikAddTube(trim, mbikV(side*0.11, 0.56, -0.66), mbikV(side*0.09, 0.96, -0.78), 0.010, 0.010, 8, true, true)
	}
	mbikAddTube(trim, mbikV(-0.09, 0.96, -0.78), mbikV(0.09, 0.96, -0.78), 0.010, 0.010, 8, true, true)
	mbikAddBox(rubber, mbikV(0, 0.84, -0.74), mbikV(0.16, 0.14, 0.055))

	// Twin long chrome shotgun exhaust pipes.
	for _, side := range []float64{-1, 1} {
		mbikAddTube(trim, mbikV(side*0.14, 0.44, 0.14), mbikV(side*0.21, 0.26, -0.05), 0.024, 0.026, 10, true, true)
		mbikAddTube(trim, mbikV(side*0.21, 0.26, -0.05), mbikV(side*0.22, 0.26, -0.96), 0.028, 0.032, 12, true, true)
		mbikAddTube(trim, mbikV(side*0.14, 0.42, -0.06), mbikV(side*0.21, 0.34, -0.25), 0.022, 0.024, 10, true, true)
		mbikAddTube(trim, mbikV(side*0.21, 0.34, -0.25), mbikV(side*0.22, 0.34, -0.92), 0.026, 0.030, 12, true, true)
	}

	// Bullet chrome headlight & rear fender taillight.
	mbikAddCylinderZ(trim, mbikV(0, 0.87, 0.49), 0.072, 0.12, 14)
	mbikAddCylinderZ(glow, mbikV(0, 0.87, 0.555), 0.064, 0.018, 14)
	mbikAddCylinderZ(tail, mbikV(0, 0.54, rearZ-0.31), 0.036, 0.034, 10)
}

// ---------------------------------------------------------------------------
// Style 4: Retro European/Japanese Vespa-style step-through moped scooter
// ---------------------------------------------------------------------------

func mbikBuildScooter(cfg mbikNormalizedOpts, frame, trim, rubber, glass, glow, tail *mbikMesh) {
	const (
		wheelR = 0.22
		tireR  = 0.058
		rearZ  = -0.58
		frontZ = 0.62
		axleY  = wheelR
	)

	// Compact chunky scooter wheels.
	mbikAddMagWheel(rubber, trim, mbikV(0, axleY, rearZ), wheelR, tireR, 1.20, 5, 0.055)
	mbikAddMagWheel(rubber, trim, mbikV(0, axleY, frontZ), wheelR, tireR, 1.15, 5, 0.055)

	// Sculpted front fender dome over front wheel.
	mbikAddFenderArc(frame, mbikV(0, axleY, frontZ), wheelR+0.014, 0.15, 0.020, 0.25*math.Pi, 0.90*math.Pi, 14)

	// Single-sided/twin front fork column.
	mbikAddTube(trim, mbikV(0, axleY, frontZ), mbikV(0, 0.88, 0.44), 0.024, 0.024, 10, true, true)

	// Flat step-through floorboard with rubber foot mat.
	mbikAddBox(frame, mbikV(0, 0.26, 0.06), mbikV(0.42, 0.055, 0.62))
	mbikAddBox(rubber, mbikV(0, 0.295, 0.06), mbikV(0.36, 0.016, 0.52))

	// Iconic curved front Vespa legshield.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.28, 0.36),
			mbikV(0, 0.48, 0.44),
			mbikV(0, 0.68, 0.46),
			mbikV(0, 0.86, 0.42),
			mbikV(0, 0.92, 0.38),
		},
		[]float64{0.22, 0.24, 0.23, 0.19, 0.12},
		[]float64{0.055, 0.065, 0.065, 0.055, 0.045},
		12,
	)

	// Bulbous retro rear body cowl covering engine & rear wheel.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.56, -0.84),
			mbikV(0, 0.56, -0.62),
			mbikV(0, 0.54, -0.36),
			mbikV(0, 0.44, -0.18),
		},
		[]float64{0.15, 0.25, 0.24, 0.16},
		[]float64{0.14, 0.21, 0.20, 0.15},
		14,
	)

	// Flat bench scooter seat.
	mbikAddSweepProfile(rubber,
		[]math3d.Vec3{
			mbikV(0, 0.77, -0.72),
			mbikV(0, 0.77, -0.46),
			mbikV(0, 0.75, -0.22),
		},
		[]float64{0.14, 0.16, 0.13},
		[]float64{0.065, 0.070, 0.060},
		10,
	)

	// Handlebar nacelle, handlebars, mirrors, and round headlight.
	mbikAddBox(frame, mbikV(0, 0.96, 0.39), mbikV(0.24, 0.11, 0.15))
	for _, side := range []float64{-1, 1} {
		barEnd := mbikV(side*0.32, 0.96, 0.34)
		mbikAddTube(trim, mbikV(side*0.10, 0.96, 0.38), barEnd, 0.014, 0.014, 8, true, true)
		mbikAddTube(rubber, mbikLerp3(mbikV(side*0.10, 0.96, 0.38), barEnd, 0.40), barEnd, 0.019, 0.019, 8, true, true)
		// Retro round mirrors on stalks.
		stalkTop := mbikV(side*0.24, 1.14, 0.36)
		mbikAddTube(trim, mbikV(side*0.18, 1.00, 0.38), stalkTop, 0.006, 0.006, 6, true, true)
		mbikAddCylinderZ(trim, stalkTop, 0.045, 0.014, 12)
	}
	// Small retro flyscreen.
	mbikAddBox(glass, mbikV(0, 1.10, 0.43), mbikV(0.26, 0.18, 0.014))

	// Round chrome-rimmed headlight & rear taillight.
	mbikAddCylinderZ(trim, mbikV(0, 0.96, 0.47), 0.068, 0.045, 14)
	mbikAddCylinderZ(glow, mbikV(0, 0.96, 0.495), 0.058, 0.014, 14)
	mbikAddBox(trim, mbikV(0, 0.62, -0.84), mbikV(0.11, 0.075, 0.038))
	mbikAddBox(tail, mbikV(0, 0.62, -0.862), mbikV(0.088, 0.055, 0.018))

	// Compact side exhaust muffler.
	mbikAddTube(trim, mbikV(0.18, 0.24, -0.30), mbikV(0.22, 0.27, -0.76), 0.028, 0.036, 10, true, true)

	// Optional rear delivery cargo box.
	if cfg.basket {
		mbikAddDeliveryBox(frame, trim, mbikV(0, 0.94, -0.86), 0.42, 0.34, 0.38)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Futuristic Tron/Akira cyberpunk hubless light-cycle
// ---------------------------------------------------------------------------

func mbikBuildLightcycle(cfg mbikNormalizedOpts, frame, trim, rubber, glass, glow, tail *mbikMesh) {
	const (
		wheelR = 0.35
		tireR  = 0.095
		rearZ  = -0.72
		frontZ = 0.72
		axleY  = wheelR
	)

	// Hubless oversized glowing-rim wheels.
	mbikAddHublessWheel(rubber, trim, glow, mbikV(0, axleY, rearZ), wheelR, tireR, 1.65)
	mbikAddHublessWheel(rubber, trim, glow, mbikV(0, axleY, frontZ), wheelR, tireR, 1.45)

	// Enclosed sleek aerodynamic monocoque body & wheel cowls.
	mbikAddSweepProfile(frame,
		[]math3d.Vec3{
			mbikV(0, 0.56, -1.04),
			mbikV(0, 0.64, -0.72),
			mbikV(0, 0.68, -0.25),
			mbikV(0, 0.64, 0.22),
			mbikV(0, 0.62, 0.68),
			mbikV(0, 0.44, 1.04),
		},
		[]float64{0.18, 0.26, 0.28, 0.27, 0.24, 0.14},
		[]float64{0.16, 0.24, 0.26, 0.25, 0.22, 0.11},
		16,
	)

	// Low underbelly chassis spine linking both hubless wheel arches.
	mbikAddBox(trim, mbikV(0, 0.24, 0.0), mbikV(0.32, 0.14, 0.96))

	// Aerodynamic enclosed rider canopy (dark glass visor dome).
	mbikAddSweepProfile(glass,
		[]math3d.Vec3{
			mbikV(0, 0.76, -0.62),
			mbikV(0, 0.89, -0.22),
			mbikV(0, 0.92, 0.18),
			mbikV(0, 0.78, 0.58),
			mbikV(0, 0.60, 0.88),
		},
		[]float64{0.16, 0.22, 0.21, 0.17, 0.09},
		[]float64{0.09, 0.14, 0.14, 0.10, 0.04},
		14,
	)

	// Glowing neon side light-strips along the sleek fairing flanks.
	for _, side := range []float64{-1, 1} {
		mbikAddTube(glow, mbikV(side*0.26, 0.56, -0.76), mbikV(side*0.28, 0.60, -0.15), 0.014, 0.015, 8, true, true)
		mbikAddTube(glow, mbikV(side*0.28, 0.60, -0.15), mbikV(side*0.25, 0.54, 0.58), 0.015, 0.014, 8, true, true)
		mbikAddTube(glow, mbikV(side*0.25, 0.54, 0.58), mbikV(side*0.16, 0.44, 0.96), 0.014, 0.011, 8, true, true)
	}

	// Front neon visor slit headlight & rear light-ribbon emitter.
	mbikAddBox(glow, mbikV(0, 0.46, 1.03), mbikV(0.22, 0.036, 0.030))
	mbikAddBox(tail, mbikV(0, 0.56, -1.04), mbikV(0.24, 0.042, 0.030))
}

// ---------------------------------------------------------------------------
// Wheel, fender, basket, and cargo box builders
// ---------------------------------------------------------------------------

func mbikAddSpokedWheel(rubber, trim *mbikMesh, center math3d.Vec3, outerR, tireR, widthScale float64, spokes int, hubR float64) {
	majorR := outerR - tireR
	mbikAddTorusX(rubber, center, majorR, tireR, widthScale, 28, 12)
	rimR := majorR - tireR*0.72
	mbikAddTorusX(trim, center, rimR, tireR*0.42, widthScale*0.85, 24, 8)
	mbikAddCylinderX(trim, center, hubR, tireR*2.2*widthScale, 12)

	spokeR := math.Max(0.0025, tireR*0.09)
	for i := range spokes {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		cy := math.Cos(ang)
		cz := math.Sin(ang)
		flangeX := tireR * 0.65 * widthScale
		if i%2 == 1 {
			flangeX = -flangeX
		}
		p0 := math3d.Vec3{
			X: center.X + float32(flangeX),
			Y: center.Y + float32(cy*hubR*0.8),
			Z: center.Z + float32(cz*hubR*0.8),
		}
		p1 := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(cy*rimR),
			Z: center.Z + float32(cz*rimR),
		}
		mbikAddTube(trim, p0, p1, spokeR, spokeR, 6, false, false)
	}
}

func mbikAddMagWheel(rubber, trim *mbikMesh, center math3d.Vec3, outerR, tireR, widthScale float64, spokes int, hubR float64) {
	majorR := outerR - tireR
	mbikAddTorusX(rubber, center, majorR, tireR, widthScale, 28, 12)
	rimR := majorR - tireR*0.65
	mbikAddTorusX(trim, center, rimR, tireR*0.36, widthScale*0.80, 24, 8)
	mbikAddCylinderX(trim, center, hubR, tireR*1.8*widthScale, 14)

	spokeR := math.Max(0.012, tireR*0.24)
	for i := range spokes {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		p0 := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(math.Cos(ang)*hubR*0.7),
			Z: center.Z + float32(math.Sin(ang)*hubR*0.7),
		}
		p1 := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(math.Cos(ang)*rimR),
			Z: center.Z + float32(math.Sin(ang)*rimR),
		}
		mbikAddTube(trim, p0, p1, spokeR, spokeR*0.78, 6, false, false)
	}
}

func mbikAddHublessWheel(rubber, trim, glow *mbikMesh, center math3d.Vec3, outerR, tireR, widthScale float64) {
	majorR := outerR - tireR
	// Wide outer rubber tire ring.
	mbikAddTorusX(rubber, center, majorR, tireR, widthScale, 32, 14)
	// Inner metallic shroud ring leaving the center completely hollow (hubless).
	innerR := majorR - tireR*0.75
	mbikAddTorusX(trim, center, innerR, tireR*0.32, widthScale*1.05, 28, 10)
	// Twin glowing neon rim rings on left and right wheel faces.
	glowOffset := tireR * widthScale * 0.72
	for _, side := range []float64{-1, 1} {
		c := math3d.Vec3{
			X: center.X + float32(side*glowOffset),
			Y: center.Y,
			Z: center.Z,
		}
		mbikAddTorusX(glow, c, innerR+tireR*0.08, tireR*0.18, 0.75, 28, 8)
	}
}

func mbikAddFenderArc(m *mbikMesh, center math3d.Vec3, radius, width, thickness, startAng, endAng float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	for i := range segs {
		t0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		t1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		p0 := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(math.Sin(t0)*radius),
			Z: center.Z + float32(math.Cos(t0)*radius),
		}
		p1 := math3d.Vec3{
			X: center.X,
			Y: center.Y + float32(math.Sin(t1)*radius),
			Z: center.Z + float32(math.Cos(t1)*radius),
		}
		mbikAddOrientedBox(m, p0, p1, width, thickness)
	}
}

func mbikAddWireBasket(trim *mbikMesh, center math3d.Vec3, w, h, d float64) {
	hw, hh, hd := float32(w*0.5), float32(h*0.5), float32(d*0.5)
	cx, cy, cz := center.X, center.Y, center.Z
	r := 0.0055

	// Horizontal wire rings (bottom, middle, top rim).
	levels := []float32{cy - hh, cy, cy + hh}
	for li, y := range levels {
		scale := float32(1.0)
		if li == 0 {
			scale = 0.86
		} else if li == 1 {
			scale = 0.93
		}
		x0, x1 := cx-hw*scale, cx+hw*scale
		z0, z1 := cz-hd*scale, cz+hd*scale
		c00 := math3d.Vec3{X: x0, Y: y, Z: z0}
		c10 := math3d.Vec3{X: x1, Y: y, Z: z0}
		c11 := math3d.Vec3{X: x1, Y: y, Z: z1}
		c01 := math3d.Vec3{X: x0, Y: y, Z: z1}
		mbikAddTube(trim, c00, c10, r, r, 6, true, true)
		mbikAddTube(trim, c10, c11, r, r, 6, true, true)
		mbikAddTube(trim, c11, c01, r, r, 6, true, true)
		mbikAddTube(trim, c01, c00, r, r, 6, true, true)
	}

	// Vertical corner & side ribs.
	for i := range 4 {
		t := float32(i) / 3.0
		bx := (cx - hw*0.86) + (2*hw*0.86)*t
		tx := (cx - hw) + (2*hw)*t
		mbikAddTube(trim, math3d.Vec3{X: bx, Y: cy - hh, Z: cz - hd*0.86}, math3d.Vec3{X: tx, Y: cy + hh, Z: cz - hd}, r*0.85, r*0.85, 6, true, true)
		mbikAddTube(trim, math3d.Vec3{X: bx, Y: cy - hh, Z: cz + hd*0.86}, math3d.Vec3{X: tx, Y: cy + hh, Z: cz + hd}, r*0.85, r*0.85, 6, true, true)
	}
	for i := range 3 {
		t := float32(i) / 2.0
		bz := (cz - hd*0.86) + (2*hd*0.86)*t
		tz := (cz - hd) + (2*hd)*t
		mbikAddTube(trim, math3d.Vec3{X: cx - hw*0.86, Y: cy - hh, Z: bz}, math3d.Vec3{X: cx - hw, Y: cy + hh, Z: tz}, r*0.85, r*0.85, 6, true, true)
		mbikAddTube(trim, math3d.Vec3{X: cx + hw*0.86, Y: cy - hh, Z: bz}, math3d.Vec3{X: cx + hw, Y: cy + hh, Z: tz}, r*0.85, r*0.85, 6, true, true)
	}
	// Bottom floor cross wires.
	for i := range 4 {
		t := float32(i) / 3.0
		bx := (cx - hw*0.86) + (2*hw*0.86)*t
		mbikAddTube(trim, math3d.Vec3{X: bx, Y: cy - hh, Z: cz - hd*0.86}, math3d.Vec3{X: bx, Y: cy - hh, Z: cz + hd*0.86}, r*0.8, r*0.8, 6, true, true)
	}
}

func mbikAddDeliveryBox(frame, trim *mbikMesh, center math3d.Vec3, w, h, d float64) {
	// Main cargo box body.
	mbikAddBox(frame, center, mbikV(w, h, d))
	// Lid overhang rim.
	lidY := float64(center.Y) + h*0.5 + 0.015
	mbikAddBox(trim, math3d.Vec3{X: center.X, Y: float32(lidY), Z: center.Z}, mbikV(w+0.03, 0.032, d+0.03))
	// Rear chrome latch.
	mbikAddBox(trim, math3d.Vec3{X: center.X, Y: float32(lidY - 0.03), Z: center.Z - float32(d*0.5+0.014)}, mbikV(0.06, 0.045, 0.022))
	// Mounting rack under box.
	rackY := float64(center.Y) - h*0.5 - 0.025
	mbikAddBox(trim, math3d.Vec3{X: center.X, Y: float32(rackY), Z: center.Z + 0.04}, mbikV(w*0.72, 0.024, d*0.82))
}

// ---------------------------------------------------------------------------
// Placement normalization (uniform scale to target length, grounded at Y=0)
// ---------------------------------------------------------------------------

func mbikNormalizePlacement(meshes []*mbikMesh, targetLength float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)

	for _, m := range meshes {
		for _, p := range m.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !mbikIsFinite(minY) || !mbikIsFinite(maxZ) {
		return
	}

	rawLen := maxZ - minZ
	scale := 1.0
	if rawLen > 1e-6 && targetLength > 0 {
		scale = targetLength / rawLen
	}
	midZ := (minZ + maxZ) * 0.5

	for _, m := range meshes {
		for i, p := range m.pos {
			m.pos[i] = math3d.Vec3{
				X: float32(float64(p.X) * scale),
				Y: float32((float64(p.Y) - minY) * scale),
				Z: float32((float64(p.Z) - midZ) * scale),
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Mesh builder & geometric primitives
// ---------------------------------------------------------------------------

type mbikMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mbikMesh) Empty() bool {
	return len(m.pos) == 0 || len(m.idx) == 0
}

func (m *mbikMesh) AddVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	id := uint32(len(m.pos))
	m.pos = append(m.pos, p)
	m.nrm = append(m.nrm, mbikUnit(n))
	m.uv = append(m.uv, uv)
	return id
}

func (m *mbikMesh) AddTri(a, b, c uint32) {
	pa, pb, pc := m.pos[a], m.pos[b], m.pos[c]
	faceN := mbikCross(mbikSub(pb, pa), mbikSub(pc, pa))
	avgN := mbikAdd(mbikAdd(m.nrm[a], m.nrm[b]), m.nrm[c])
	if mbikDot(faceN, avgN) < 0 {
		b, c = c, b
	}
	m.idx = append(m.idx, a, b, c)
}

func (m *mbikMesh) AddQuad(a, b, c, d uint32) {
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

func mbikAddBox(m *mbikMesh, center, size math3d.Vec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	cx, cy, cz := center.X, center.Y, center.Z

	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: cx + hx, Y: cy - hy, Z: cz + hz}, {X: cx + hx, Y: cy - hy, Z: cz - hz}, {X: cx + hx, Y: cy + hy, Z: cz - hz}, {X: cx + hx, Y: cy + hy, Z: cz + hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: cx - hx, Y: cy - hy, Z: cz - hz}, {X: cx - hx, Y: cy - hy, Z: cz + hz}, {X: cx - hx, Y: cy + hy, Z: cz + hz}, {X: cx - hx, Y: cy + hy, Z: cz - hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: cx - hx, Y: cy + hy, Z: cz + hz}, {X: cx + hx, Y: cy + hy, Z: cz + hz}, {X: cx + hx, Y: cy + hy, Z: cz - hz}, {X: cx - hx, Y: cy + hy, Z: cz - hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: cx - hx, Y: cy - hy, Z: cz - hz}, {X: cx + hx, Y: cy - hy, Z: cz - hz}, {X: cx + hx, Y: cy - hy, Z: cz + hz}, {X: cx - hx, Y: cy - hy, Z: cz + hz}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: cx - hx, Y: cy - hy, Z: cz + hz}, {X: cx + hx, Y: cy - hy, Z: cz + hz}, {X: cx + hx, Y: cy + hy, Z: cz + hz}, {X: cx - hx, Y: cy + hy, Z: cz + hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: cx + hx, Y: cy - hy, Z: cz - hz}, {X: cx - hx, Y: cy - hy, Z: cz - hz}, {X: cx - hx, Y: cy + hy, Z: cz - hz}, {X: cx + hx, Y: cy + hy, Z: cz - hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		i0 := m.AddVert(f.v[0], f.n, uvs[0])
		i1 := m.AddVert(f.v[1], f.n, uvs[1])
		i2 := m.AddVert(f.v[2], f.n, uvs[2])
		i3 := m.AddVert(f.v[3], f.n, uvs[3])
		m.AddQuad(i0, i1, i2, i3)
	}
}

func mbikAddOrientedBox(m *mbikMesh, p0, p1 math3d.Vec3, width, height float64) {
	axis := mbikSub(p1, p0)
	length := mbikLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mbikScale(axis, 1.0/length)
	u, v := mbikBasisFromDir(dir)
	hw := float32(width * 0.5)
	hh := float32(height * 0.5)

	// Align u roughly with X if dir is in YZ plane.
	if math.Abs(float64(dir.X)) < 0.9 {
		u = mbikUnit(mbikCross(math3d.Vec3{Y: 1}, dir))
		if mbikLen(u) < 1e-5 {
			u = math3d.Vec3{X: 1}
		}
		v = mbikUnit(mbikCross(dir, u))
	}

	c := func(p math3d.Vec3, sx, sy float32) math3d.Vec3 {
		return mbikAdd(p, mbikAdd(mbikScale(u, sx*hw), mbikScale(v, sy*hh)))
	}
	b00, b10, b11, b01 := c(p0, -1, -1), c(p0, 1, -1), c(p0, 1, 1), c(p0, -1, 1)
	t00, t10, t11, t01 := c(p1, -1, -1), c(p1, 1, -1), c(p1, 1, 1), c(p1, -1, 1)

	addFace := func(q0, q1, q2, q3, n math3d.Vec3) {
		i0 := m.AddVert(q0, n, math3d.Vec2{X: 0, Y: 0})
		i1 := m.AddVert(q1, n, math3d.Vec2{X: 1, Y: 0})
		i2 := m.AddVert(q2, n, math3d.Vec2{X: 1, Y: 1})
		i3 := m.AddVert(q3, n, math3d.Vec2{X: 0, Y: 1})
		m.AddQuad(i0, i1, i2, i3)
	}

	addFace(b10, t10, t11, b11, u)
	addFace(b01, t01, t00, b00, mbikNeg(u))
	addFace(b11, t11, t01, b01, v)
	addFace(b00, t00, t10, b10, mbikNeg(v))
	addFace(t00, t10, t11, t01, dir)
	addFace(b01, b11, b10, b00, mbikNeg(dir))
}

func mbikAddTube(m *mbikMesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbikSub(p1, p0)
	length := mbikLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mbikScale(axis, 1.0/length)
	u, v := mbikBasisFromDir(dir)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mbikAdd(mbikScale(u, ca), mbikScale(v, sa))
		pos0 := mbikAdd(p0, mbikScale(radial, float32(r0)))
		pos1 := mbikAdd(p1, mbikScale(radial, float32(r1)))
		uCoord := float32(i) / float32(segs)
		ring0[i] = m.AddVert(pos0, radial, math3d.Vec2{X: uCoord, Y: 0})
		ring1[i] = m.AddVert(pos1, radial, math3d.Vec2{X: uCoord, Y: 1})
	}
	for i := 0; i < segs; i++ {
		m.AddQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbikNeg(dir)
		c0 := m.AddVert(p0, n0, math3d.Vec2{X: 0.5, Y: 0.5})
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mbikAdd(mbikScale(u, ca), mbikScale(v, sa))
			pos := mbikAdd(p0, mbikScale(radial, float32(r0)))
			capRing[i] = m.AddVert(pos, n0, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c0, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		c1 := m.AddVert(p1, n1, math3d.Vec2{X: 0.5, Y: 0.5})
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radial := mbikAdd(mbikScale(u, ca), mbikScale(v, sa))
			pos := mbikAdd(p1, mbikScale(radial, float32(r1)))
			capRing[i] = m.AddVert(pos, n1, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c1, capRing[i], capRing[i+1])
		}
	}
}

func mbikAddCylinderX(m *mbikMesh, center math3d.Vec3, radius, width float64, segs int) {
	hw := float32(width * 0.5)
	p0 := math3d.Vec3{X: center.X - hw, Y: center.Y, Z: center.Z}
	p1 := math3d.Vec3{X: center.X + hw, Y: center.Y, Z: center.Z}
	mbikAddTube(m, p0, p1, radius, radius, segs, true, true)
}

func mbikAddCylinderZ(m *mbikMesh, center math3d.Vec3, radius, length float64, segs int) {
	hl := float32(length * 0.5)
	p0 := math3d.Vec3{X: center.X, Y: center.Y, Z: center.Z - hl}
	p1 := math3d.Vec3{X: center.X, Y: center.Y, Z: center.Z + hl}
	mbikAddTube(m, p0, p1, radius, radius, segs, true, true)
}

// mbikAddTorusX adds a torus in the YZ plane (wheel axis along X).
func mbikAddTorusX(m *mbikMesh, center math3d.Vec3, majorR, minorR, xScale float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)

			ringR := majorR + minorR*cp
			px := center.X + float32(minorR*sp*xScale)
			py := center.Y + float32(ringR*ct)
			pz := center.Z + float32(ringR*st)

			nx := float32(sp / math.Max(xScale, 1e-4))
			ny := float32(cp * ct)
			nz := float32(cp * st)

			row[j] = m.AddVert(
				math3d.Vec3{X: px, Y: py, Z: pz},
				math3d.Vec3{X: nx, Y: ny, Z: nz},
				math3d.Vec2{X: float32(u), Y: float32(v)},
			)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.AddQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mbikAddSweepProfile lofts a closed elliptical tube along a 3D spine with per-station X half-widths and Y half-heights.
func mbikAddSweepProfile(m *mbikMesh, spine []math3d.Vec3, widths, heights []float64, segs int) {
	n := len(spine)
	if n < 2 || len(widths) != n || len(heights) != n || segs < 4 {
		return
	}

	rings := make([][]uint32, n)
	for i := range n {
		var tangent math3d.Vec3
		switch {
		case i == 0:
			tangent = mbikSub(spine[1], spine[0])
		case i == n-1:
			tangent = mbikSub(spine[n-1], spine[n-2])
		default:
			tangent = mbikSub(spine[i+1], spine[i-1])
		}
		tangent = mbikUnit(tangent)
		right := math3d.Vec3{X: 1}
		up := mbikUnit(mbikCross(tangent, right))
		if mbikLen(up) < 1e-4 {
			up = math3d.Vec3{Y: 1}
		}
		right = mbikUnit(mbikCross(up, tangent))

		rx := float32(widths[i])
		ry := float32(heights[i])
		vCoord := float32(i) / float32(n-1)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			offset := mbikAdd(mbikScale(right, ca*rx), mbikScale(up, sa*ry))
			pos := mbikAdd(spine[i], offset)
			nrm := mbikAdd(mbikScale(right, ca/float32(math.Max(widths[i], 1e-4))), mbikScale(up, sa/float32(math.Max(heights[i], 1e-4))))
			row[j] = m.AddVert(pos, nrm, math3d.Vec2{X: float32(j) / float32(segs), Y: vCoord})
		}
		rings[i] = row
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			m.AddQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	// End caps.
	startDir := mbikUnit(mbikSub(spine[0], spine[1]))
	c0 := m.AddVert(spine[0], startDir, math3d.Vec2{X: 0.5, Y: 0.5})
	cap0 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		cap0[j] = m.AddVert(m.pos[rings[0][j]], startDir, math3d.Vec2{X: float32(j) / float32(segs), Y: 0})
	}
	for j := 0; j < segs; j++ {
		m.AddTri(c0, cap0[j+1], cap0[j])
	}

	endDir := mbikUnit(mbikSub(spine[n-1], spine[n-2]))
	c1 := m.AddVert(spine[n-1], endDir, math3d.Vec2{X: 0.5, Y: 0.5})
	cap1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		cap1[j] = m.AddVert(m.pos[rings[n-1][j]], endDir, math3d.Vec2{X: float32(j) / float32(segs), Y: 1})
	}
	for j := 0; j < segs; j++ {
		m.AddTri(c1, cap1[j], cap1[j+1])
	}
}

// ---------------------------------------------------------------------------
// Math, color, and file helpers
// ---------------------------------------------------------------------------

func mbikV(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mbikAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mbikSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbikNeg(a math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: -a.X, Y: -a.Y, Z: -a.Z}
}

func mbikScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mbikLerp3(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func mbikDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mbikCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbikLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func mbikUnit(a math3d.Vec3) math3d.Vec3 {
	l := mbikLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	return mbikScale(a, 1.0/l)
}

func mbikBasisFromDir(dir math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u := mbikUnit(mbikCross(ref, dir))
	v := mbikUnit(mbikCross(dir, u))
	return u, v
}

func mbikIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbikCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mbikSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbikParseHexLinearVec4(s string) (math3d.Vec4, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return math3d.Vec4{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mbikSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mbikSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mbikSRGBToLinear(float64(v&0xff) / 255.0)
	return math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: 1}, nil
}

func mbikWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbike-*.tmp")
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
