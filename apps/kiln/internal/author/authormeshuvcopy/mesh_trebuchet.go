package authormeshuvcopy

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
	mtrebDefaultPreset      = "counterweight"
	mtrebDefaultLength      = 5.6
	mtrebDefaultWidth       = 2.8
	mtrebDefaultHeight      = 4.8
	mtrebDefaultArmAngle    = 25.0
	mtrebDefaultWheelRadius = 0.55
	mtrebDefaultSegments    = 16
	mtrebDefaultSeed        = int64(1)

	mtrebMinLength      = 1.5
	mtrebMaxLength      = 40.0
	mtrebMinWidth       = 0.8
	mtrebMaxWidth       = 25.0
	mtrebMinHeight      = 1.5
	mtrebMaxHeight      = 40.0
	mtrebMinArmAngle    = -45.0
	mtrebMaxArmAngle    = 75.0
	mtrebMinWheelRadius = 0.15
	mtrebMaxWheelRadius = 2.5
	mtrebMinSegments    = 6
	mtrebMaxSegments    = 48
)

// MeshTrebuchetOptions configures BuildMeshTrebuchet and WriteMeshTrebuchetGLB.
type MeshTrebuchetOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	ArmAngle    float64
	WheelRadius float64
	Segments    int
	Seed        int64
	WoodColor   string
	IronColor   string
	StoneColor  string
	RopeColor   string
}

// DefaultMeshTrebuchetOptions returns the default procedural siege trebuchet options.
func DefaultMeshTrebuchetOptions() MeshTrebuchetOptions {
	return MeshTrebuchetOptions{
		Preset:      mtrebDefaultPreset,
		Length:      mtrebDefaultLength,
		Width:       mtrebDefaultWidth,
		Height:      mtrebDefaultHeight,
		ArmAngle:    mtrebDefaultArmAngle,
		WheelRadius: mtrebDefaultWheelRadius,
		Segments:    mtrebDefaultSegments,
		Seed:        mtrebDefaultSeed,
	}
}

// MeshTrebuchetReport summarizes a BuildMeshTrebuchet or WriteMeshTrebuchetGLB run.
type MeshTrebuchetReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	ArmAngle    float64    `json:"armAngle"`
	WheelRadius float64    `json:"wheelRadius"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtrebNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	armAngle    float64
	wheelRadius float64
	segments    int
	seed        int64
	woodColor   [3]float64
	ironColor   [3]float64
	stoneColor  [3]float64
	ropeColor   [3]float64
}

func mtrebPresetDefaultColors(preset string) (wood, iron, stone, rope string) {
	switch preset {
	case "warwolf":
		return "#5b3e26", "#383d44", "#827e76", "#ad9366"
	case "traction":
		return "#7d5a38", "#444950", "#8e8a82", "#bfa678"
	case "rampart":
		return "#64462c", "#3a3f46", "#86827b", "#b3986b"
	case "arcane":
		return "#2b2333", "#c89b3c", "#52d4ff", "#7a6898"
	default: // counterweight
		return "#6e4c2e", "#3d4248", "#8a867e", "#b59b6d"
	}
}

func mtrebNormalizeOptions(opts MeshTrebuchetOptions) (mtrebNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrebDefaultPreset
	}
	switch preset {
	case "counterweight", "warwolf", "traction", "rampart", "arcane":
	default:
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: unsupported preset %q (want counterweight, warwolf, traction, rampart, or arcane)", opts.Preset)
	}

	if !mtrebIsFinite(opts.Length) || opts.Length < mtrebMinLength || opts.Length > mtrebMaxLength {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: length must be in [%v, %v], got %v", mtrebMinLength, mtrebMaxLength, opts.Length)
	}
	if !mtrebIsFinite(opts.Width) || opts.Width < mtrebMinWidth || opts.Width > mtrebMaxWidth {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: width must be in [%v, %v], got %v", mtrebMinWidth, mtrebMaxWidth, opts.Width)
	}
	if !mtrebIsFinite(opts.Height) || opts.Height < mtrebMinHeight || opts.Height > mtrebMaxHeight {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: height must be in [%v, %v], got %v", mtrebMinHeight, mtrebMaxHeight, opts.Height)
	}
	if !mtrebIsFinite(opts.ArmAngle) || opts.ArmAngle < mtrebMinArmAngle || opts.ArmAngle > mtrebMaxArmAngle {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: arm-angle must be in [%v, %v], got %v", mtrebMinArmAngle, mtrebMaxArmAngle, opts.ArmAngle)
	}
	if !mtrebIsFinite(opts.WheelRadius) || opts.WheelRadius < mtrebMinWheelRadius || opts.WheelRadius > mtrebMaxWheelRadius {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: wheel-radius must be in [%v, %v], got %v", mtrebMinWheelRadius, mtrebMaxWheelRadius, opts.WheelRadius)
	}
	if opts.Segments < mtrebMinSegments || opts.Segments > mtrebMaxSegments {
		return mtrebNormalizedOpts{}, fmt.Errorf("gen mesh trebuchet: segments must be in [%d, %d], got %d", mtrebMinSegments, mtrebMaxSegments, opts.Segments)
	}

	defWood, defIron, defStone, defRope := mtrebPresetDefaultColors(preset)

	rawWood := strings.TrimSpace(opts.WoodColor)
	if rawWood == "" {
		rawWood = defWood
	}
	woodColor, err := mtrebParseHexRGBLinear(rawWood)
	if err != nil {
		return mtrebNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	rawIron := strings.TrimSpace(opts.IronColor)
	if rawIron == "" {
		rawIron = defIron
	}
	ironColor, err := mtrebParseHexRGBLinear(rawIron)
	if err != nil {
		return mtrebNormalizedOpts{}, diag.Usagef("-iron-color: %v", err)
	}

	rawStone := strings.TrimSpace(opts.StoneColor)
	if rawStone == "" {
		rawStone = defStone
	}
	stoneColor, err := mtrebParseHexRGBLinear(rawStone)
	if err != nil {
		return mtrebNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	rawRope := strings.TrimSpace(opts.RopeColor)
	if rawRope == "" {
		rawRope = defRope
	}
	ropeColor, err := mtrebParseHexRGBLinear(rawRope)
	if err != nil {
		return mtrebNormalizedOpts{}, diag.Usagef("-rope-color: %v", err)
	}

	return mtrebNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		armAngle:    opts.ArmAngle,
		wheelRadius: opts.WheelRadius,
		segments:    opts.Segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		ironColor:   ironColor,
		stoneColor:  stoneColor,
		ropeColor:   ropeColor,
	}, nil
}

// BuildMeshTrebuchet constructs a deterministic procedural medieval or fantasy trebuchet siege engine.
func BuildMeshTrebuchet(opts MeshTrebuchetOptions) (*scenemodel.Built, MeshTrebuchetReport, error) {
	cfg, err := mtrebNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTrebuchetReport{}, err
	}

	wood := &mtrebSubmesh{}
	iron := &mtrebSubmesh{}
	stone := &mtrebSubmesh{}
	rope := &mtrebSubmesh{}
	rng := mtrebNewRNG(cfg.seed)

	switch cfg.preset {
	case "counterweight":
		mtrebBuildCounterweight(cfg, rng, wood, iron, stone, rope)
	case "warwolf":
		mtrebBuildWarwolf(cfg, rng, wood, iron, stone, rope)
	case "traction":
		mtrebBuildTraction(cfg, rng, wood, iron, stone, rope)
	case "rampart":
		mtrebBuildRampart(cfg, rng, wood, iron, stone, rope)
	case "arcane":
		mtrebBuildArcane(cfg, rng, wood, iron, stone, rope)
	}

	woodMat := scenemodel.Material{
		Name: "trebuchet_wood",
		BaseColor: math3d.Vec4{
			X: float32(cfg.woodColor[0]),
			Y: float32(cfg.woodColor[1]),
			Z: float32(cfg.woodColor[2]),
			W: 1.0,
		},
		Roughness: 0.78,
		Metallic:  0.02,
	}
	ironMat := scenemodel.Material{
		Name: "trebuchet_iron",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ironColor[0]),
			Y: float32(cfg.ironColor[1]),
			Z: float32(cfg.ironColor[2]),
			W: 1.0,
		},
		Roughness: 0.42,
		Metallic:  0.82,
	}
	stoneMat := scenemodel.Material{
		Name: "trebuchet_stone",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	ropeMat := scenemodel.Material{
		Name: "trebuchet_rope",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ropeColor[0]),
			Y: float32(cfg.ropeColor[1]),
			Z: float32(cfg.ropeColor[2]),
			W: 1.0,
		},
		Roughness: 0.86,
		Metallic:  0.0,
	}

	if cfg.preset == "arcane" {
		woodMat.Roughness = 0.62
		ironMat.Name = "trebuchet_bronze"
		ironMat.Roughness = 0.26
		ironMat.Metallic = 0.88
		stoneMat.Name = "trebuchet_crystal"
		stoneMat.Roughness = 0.18
		stoneMat.Metallic = 0.12
		stoneMat.Emissive = math3d.Vec3{
			X: float32(cfg.stoneColor[0] * 0.65),
			Y: float32(cfg.stoneColor[1] * 0.65),
			Z: float32(cfg.stoneColor[2] * 0.65),
		}
		ropeMat.Roughness = 0.42
		ropeMat.Metallic = 0.45
	}

	type mtrebPartSpec struct {
		mesh *mtrebSubmesh
		mat  scenemodel.Material
	}
	specs := []mtrebPartSpec{
		{wood, woodMat},
		{iron, ironMat},
		{stone, stoneMat},
		{rope, ropeMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trebuchet")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTrebuchetReport{}, fmt.Errorf("gen mesh trebuchet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trebuchet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trebuchet",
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

	rep := MeshTrebuchetReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		ArmAngle:    cfg.armAngle,
		WheelRadius: cfg.wheelRadius,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mtrebCleanVec3(bMin),
		BoundsMax:   mtrebCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTrebuchetGLB generates a procedural trebuchet siege engine and writes it atomically to outPath.
func WriteMeshTrebuchetGLB(outPath string, opts MeshTrebuchetOptions) (MeshTrebuchetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTrebuchetReport{}, errors.New("gen mesh trebuchet: output path is required")
	}

	built, rep, err := BuildMeshTrebuchet(opts)
	if err != nil {
		return MeshTrebuchetReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTrebuchetReport{}, fmt.Errorf("gen mesh trebuchet: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTrebuchetReport{}, fmt.Errorf("gen mesh trebuchet: mkdir: %w", err)
	}
	if err := mtrebWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTrebuchetReport{}, fmt.Errorf("gen mesh trebuchet: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mtrebBuildCounterweight builds a classic heavy oak counterweight siege trebuchet.
func mtrebBuildCounterweight(cfg mtrebNormalizedOpts, rng *mtrebRNG, wood, iron, stone, rope *mtrebSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	sillH := math.Max(0.14, H*0.042)
	sillW := math.Max(0.14, W*0.072)
	halfW := W * 0.5
	halfL := L * 0.5
	railX := halfW - sillW*0.5
	pivotZ := L * 0.08
	pivotY := H * 0.72
	troughW := math.Max(0.42, W*0.24)
	troughY := sillH

	// Longitudinal oak sill beams grounded at Y = 0.
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*railX, sillH*0.5, 0, sillW, sillH, L)
		// Iron end caps & corner reinforcement straps.
		for _, zEnd := range []float64{-halfL + sillW*0.45, halfL - sillW*0.45} {
			mtrebAddBox(iron, sign*railX, sillH*0.52, zEnd, sillW*1.08, sillH*1.04, sillW*0.42)
		}
	}

	// Transverse crossbeams tying the base chassis together.
	crossZs := []float64{-halfL * 0.88, -halfL * 0.34, pivotZ, halfL * 0.78}
	for _, cz := range crossZs {
		mtrebAddBox(wood, 0, sillH*0.45, cz, W*0.96, sillH*0.86, sillW*0.88)
		for _, sign := range []float64{-1, 1} {
			mtrebAddIronBracket(iron, sign*railX, sillH*0.92, cz, sillW*0.85, sillW*0.28, rng)
		}
	}

	// Central wooden projectile trough running along Z.
	troughLen := L * 0.86
	troughZ := -L * 0.04
	plankCount := 4
	plankW := troughW / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -troughW*0.5 + (float64(i)+0.5)*plankW
		mtrebAddBox(wood, px, troughY+sillH*0.18, troughZ, plankW*0.94, sillH*0.32, troughLen)
	}
	wallH := sillH * 0.95
	wallT := sillW * 0.32
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*(troughW*0.5+wallT*0.5), troughY+wallH*0.5, troughZ, wallT, wallH, troughLen)
		// Iron slide strips along inner trough lip.
		mtrebAddBox(iron, sign*(troughW*0.5-wallT*0.08), troughY+wallH*0.85, troughZ, wallT*0.24, wallH*0.22, troughLen*0.96)
	}

	// Heavy A-frame trestle on left and right sides.
	innerTopX := troughW*0.62 + sillW*0.55
	if innerTopX > railX*0.76 {
		innerTopX = railX * 0.76
	}
	postW := sillW * 0.86
	for _, sign := range []float64{-1, 1} {
		peak := mtrebVec3{sign * innerTopX, pivotY, pivotZ}
		footFront := mtrebVec3{sign * railX, sillH * 0.85, halfL * 0.76}
		footRear := mtrebVec3{sign * railX, sillH * 0.85, -halfL * 0.56}
		footCenter := mtrebVec3{sign * railX, sillH * 0.85, pivotZ}

		// Main vertical/slightly canted upright and fore/aft A-frame legs.
		mtrebAddBeam(wood, footCenter, peak, postW, postW)
		mtrebAddBeam(wood, footFront, peak, postW*0.92, postW*0.92)
		mtrebAddBeam(wood, footRear, peak, postW*0.92, postW*0.92)

		// Mid-height horizontal tie beam between A-frame legs.
		midY := sillH + (pivotY-sillH)*0.44
		tMid := (midY - sillH*0.85) / (pivotY - sillH*0.85)
		midFront := mtrebLerp(footFront, peak, tMid)
		midRear := mtrebLerp(footRear, peak, tMid)
		mtrebAddBeam(wood, midRear, midFront, postW*0.66, postW*0.72)

		// Lateral buttress strut from outer sill rail to upper upright.
		strutTop := mtrebLerp(footCenter, peak, 0.72)
		strutFoot := mtrebVec3{sign * (railX + sillW*0.18), sillH * 0.5, pivotZ}
		mtrebAddBeam(wood, strutFoot, strutTop, postW*0.68, postW*0.68)

		// Iron pillow block cap and gusset straps at peak.
		mtrebAddBox(iron, peak.x, peak.y+postW*0.32, peak.z, postW*1.32, postW*0.52, postW*1.55)
		mtrebAddBox(iron, peak.x, peak.y-postW*0.48, peak.z, postW*1.24, postW*0.34, postW*1.42)
		mtrebAddIronBracket(iron, midFront.x, midFront.y, midFront.z, postW*0.82, postW*0.26, rng)
		mtrebAddIronBracket(iron, midRear.x, midRear.y, midRear.z, postW*0.82, postW*0.26, rng)
	}

	// Forged iron main pivot axle spanning between the two A-frame peaks.
	axleR := math.Max(0.045, postW*0.34)
	axleHalfSpan := innerTopX + postW*1.25
	mtrebAddCylinder(iron, mtrebVec3{-axleHalfSpan, pivotY, pivotZ}, mtrebVec3{axleHalfSpan, pivotY, pivotZ}, axleR, cfg.segments, true)
	for _, sign := range []float64{-1, 1} {
		// Retaining collars outside each A-frame peak.
		mtrebAddCylinder(iron,
			mtrebVec3{sign * (innerTopX + postW*0.72), pivotY, pivotZ},
			mtrebVec3{sign * (innerTopX + postW*1.02), pivotY, pivotZ},
			axleR*1.45, cfg.segments, true)
	}

	// Pivoted throwing arm, hinged counterweight box, sling, boulder, and windlass.
	armShort := L * 0.24
	armLong := L * 0.68
	armThick := postW * 0.92
	shortTip, longTip := mtrebAddThrowingArm(wood, iron, mtrebVec3{0, pivotY, pivotZ}, cfg.armAngle, armShort, armLong, armThick, cfg.segments)

	// Hinged trapezoidal stone-filled counterweight box hanging vertically from shortTip.
	boxW := math.Min(innerTopX*1.38, W*0.44)
	boxTopLen := L * 0.16
	boxBotLen := L * 0.24
	boxH := math.Min(H*0.26, math.Max(0.45, shortTip.y-troughY-0.55))
	hangerLen := math.Max(0.28, math.Min(H*0.18, shortTip.y-boxH-troughY-0.25))
	mtrebAddCounterweightBox(wood, iron, stone, shortTip, hangerLen, boxW, boxTopLen, boxBotLen, boxH, cfg.segments, rng, false)

	// Windlass winch wheel at rear of chassis.
	winchZ := -halfL * 0.78
	winchY := sillH + H*0.13
	winchSpan := railX * 0.88
	mtrebAddWindlass(wood, iron, rope, winchZ, winchY, sillH, winchSpan, H*0.12, cfg.segments)

	// Stone boulder resting in the trough and rope sling connecting to longTip.
	boulderR := math.Min(troughW*0.36, H*0.068)
	boulderPos := mtrebVec3{0, troughY + sillH*0.34 + boulderR*0.92, -halfL * 0.42}
	mtrebAddBoulder(stone, boulderPos, boulderR, cfg.segments, rng)
	mtrebAddSlingAndWindlassRope(rope, iron, longTip, boulderPos, boulderR, mtrebVec3{0, winchY, winchZ}, cfg.segments)
}

// mtrebBuildWarwolf builds a massive wheeled, double-braced heavy siege trebuchet.
func mtrebBuildWarwolf(cfg mtrebNormalizedOpts, rng *mtrebRNG, wood, iron, stone, rope *mtrebSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wheelR := math.Min(cfg.wheelRadius, H*0.26)
	wheelW := math.Max(0.12, wheelR*0.28)
	axleY := wheelR
	sillH := math.Max(0.18, H*0.048)
	sillW := math.Max(0.18, W*0.082)
	chassisY := axleY + wheelR*0.22
	halfW := W * 0.5
	halfL := L * 0.5
	railX := halfW - wheelW*0.85 - sillW*0.5
	if railX < W*0.24 {
		railX = W * 0.24
	}
	wheelX := railX + sillW*0.65 + wheelW*0.55

	// Four heavy spoked iron-rimmed transport wheels grounded at Y = 0.
	wheelZs := []float64{-halfL * 0.68, halfL * 0.68}
	for _, wz := range wheelZs {
		// Heavy iron axle and wooden axle bolster.
		mtrebAddCylinder(iron, mtrebVec3{-wheelX - wheelW*0.7, axleY, wz}, mtrebVec3{wheelX + wheelW*0.7, axleY, wz}, wheelR*0.11, cfg.segments, true)
		mtrebAddBox(wood, 0, axleY+(chassisY-axleY)*0.5, wz, railX*2.1, (chassisY-axleY)+sillH*0.2, sillW*1.15)
		mtrebAddBox(iron, 0, axleY, wz, railX*1.95, wheelR*0.18, sillW*0.6)
		for _, sign := range []float64{-1, 1} {
			mtrebAddSpokedWheel(wood, iron, mtrebVec3{sign * wheelX, axleY, wz}, wheelR, wheelW, 8, cfg.segments)
		}
	}

	// Double-stacked heavy chassis sills and crossbeams.
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*railX, chassisY+sillH*0.5, 0, sillW, sillH, L*1.04)
		// Side iron reinforcement plates along sills.
		for _, zPlate := range []float64{-halfL * 0.68, 0, halfL * 0.68} {
			mtrebAddBox(iron, sign*railX, chassisY+sillH*0.5, zPlate, sillW*1.12, sillH*1.08, sillW*0.9)
		}
	}
	for _, cz := range []float64{-halfL * 0.90, -halfL * 0.35, halfL * 0.12, halfL * 0.85} {
		mtrebAddBox(wood, 0, chassisY+sillH*0.48, cz, railX*2.05, sillH*0.92, sillW*0.95)
	}

	// Elevated central projectile trough.
	troughY := chassisY + sillH
	troughW := math.Max(0.46, railX*0.62)
	troughLen := L * 0.88
	mtrebAddBox(wood, 0, troughY+sillH*0.18, -L*0.03, troughW, sillH*0.34, troughLen)
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*(troughW*0.5+sillW*0.18), troughY+sillH*0.58, -L*0.03, sillW*0.34, sillH*0.95, troughLen)
		mtrebAddBox(iron, sign*(troughW*0.5+sillW*0.02), troughY+sillH*0.98, -L*0.03, sillW*0.12, sillH*0.22, troughLen*0.95)
	}

	// Double-braced massive A-frame trestle.
	pivotZ := L * 0.10
	pivotY := math.Max(chassisY+H*0.58, H*0.74)
	innerTopX := math.Min(railX*0.74, troughW*0.68+sillW*0.6)
	postW := sillW * 0.92
	for _, sign := range []float64{-1, 1} {
		peak := mtrebVec3{sign * innerTopX, pivotY, pivotZ}
		footCenter := mtrebVec3{sign * railX, troughY, pivotZ}
		footOuterFront := mtrebVec3{sign * railX, troughY, halfL * 0.82}
		footInnerFront := mtrebVec3{sign * railX, troughY, halfL * 0.46}
		footOuterRear := mtrebVec3{sign * railX, troughY, -halfL * 0.62}
		footInnerRear := mtrebVec3{sign * railX, troughY, -halfL * 0.28}

		// Primary & secondary double timber bracing.
		mtrebAddBeam(wood, footCenter, peak, postW, postW)
		mtrebAddBeam(wood, footOuterFront, peak, postW*0.94, postW*0.94)
		mtrebAddBeam(wood, footOuterRear, peak, postW*0.94, postW*0.94)
		mtrebAddBeam(wood, footInnerFront, mtrebLerp(footCenter, peak, 0.74), postW*0.72, postW*0.72)
		mtrebAddBeam(wood, footInnerRear, mtrebLerp(footCenter, peak, 0.74), postW*0.72, postW*0.72)

		// Double horizontal cross-ties.
		for _, frac := range []float64{0.34, 0.62} {
			pF := mtrebLerp(footOuterFront, peak, frac)
			pR := mtrebLerp(footOuterRear, peak, frac)
			mtrebAddBeam(wood, pR, pF, postW*0.64, postW*0.72)
			mtrebAddIronBracket(iron, pF.x, pF.y, pF.z, postW*0.86, postW*0.26, rng)
			mtrebAddIronBracket(iron, pR.x, pR.y, pR.z, postW*0.86, postW*0.26, rng)
		}

		// Heavy forged iron peak saddle.
		mtrebAddBox(iron, peak.x, peak.y+postW*0.35, peak.z, postW*1.4, postW*0.58, postW*1.75)
		mtrebAddBox(iron, peak.x, peak.y-postW*0.52, peak.z, postW*1.32, postW*0.40, postW*1.58)
	}

	// Main forged iron axle.
	axleR := math.Max(0.055, postW*0.38)
	axleHalfSpan := innerTopX + postW*1.35
	mtrebAddCylinder(iron, mtrebVec3{-axleHalfSpan, pivotY, pivotZ}, mtrebVec3{axleHalfSpan, pivotY, pivotZ}, axleR, cfg.segments, true)

	// Heavy throwing beam.
	armShort := L * 0.25
	armLong := L * 0.70
	shortTip, longTip := mtrebAddThrowingArm(wood, iron, mtrebVec3{0, pivotY, pivotZ}, cfg.armAngle, armShort, armLong, postW*1.04, cfg.segments)

	// Oversized counterweight basket loaded with stone boulders.
	boxW := math.Min(innerTopX*1.46, W*0.48)
	boxTopLen := L * 0.20
	boxBotLen := L * 0.30
	boxH := math.Min(H*0.29, math.Max(0.55, shortTip.y-troughY-0.55))
	hangerLen := math.Max(0.30, math.Min(H*0.16, shortTip.y-boxH-troughY-0.25))
	mtrebAddCounterweightBox(wood, iron, stone, shortTip, hangerLen, boxW, boxTopLen, boxBotLen, boxH, cfg.segments, rng, true)

	// Heavy twin-wheel windlass at rear.
	winchZ := -halfL * 0.84
	winchY := troughY + H*0.14
	mtrebAddWindlass(wood, iron, rope, winchZ, winchY, troughY, railX*0.92, H*0.14, cfg.segments)

	// Large siege boulder and sling.
	boulderR := math.Min(troughW*0.38, H*0.078)
	boulderPos := mtrebVec3{0, troughY + sillH*0.35 + boulderR*0.92, -halfL * 0.44}
	mtrebAddBoulder(stone, boulderPos, boulderR, cfg.segments, rng)
	mtrebAddSlingAndWindlassRope(rope, iron, longTip, boulderPos, boulderR, mtrebVec3{0, winchY, winchZ}, cfg.segments)
}

// mtrebBuildTraction builds a lighter medieval traction trebuchet with crew pulling-rope crossbars.
func mtrebBuildTraction(cfg mtrebNormalizedOpts, rng *mtrebRNG, wood, iron, stone, rope *mtrebSubmesh) {
	L, W, H := cfg.length*0.86, cfg.width*0.84, cfg.height*0.88
	sillH := math.Max(0.11, H*0.036)
	sillW := math.Max(0.11, W*0.064)
	halfW := W * 0.5
	halfL := L * 0.5
	railX := halfW - sillW*0.5
	pivotZ := L * 0.10
	pivotY := H * 0.72
	troughW := math.Max(0.34, W*0.22)
	troughY := sillH

	// Compact grounded timber skids with chamfered skid tips.
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*railX, sillH*0.5, 0, sillW, sillH, L)
		mtrebAddBox(iron, sign*railX, sillH*0.52, halfL-sillW*0.35, sillW*1.06, sillH*1.04, sillW*0.36)
		mtrebAddBox(iron, sign*railX, sillH*0.52, -halfL+sillW*0.35, sillW*1.06, sillH*1.04, sillW*0.36)
	}
	for _, cz := range []float64{-halfL * 0.78, pivotZ, halfL * 0.74} {
		mtrebAddBox(wood, 0, sillH*0.45, cz, W*0.95, sillH*0.84, sillW*0.82)
	}

	// Compact wooden projectile trough.
	troughLen := L * 0.74
	troughZ := -L * 0.08
	mtrebAddBox(wood, 0, troughY+sillH*0.16, troughZ, troughW, sillH*0.30, troughLen)
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*(troughW*0.5+sillW*0.14), troughY+sillH*0.48, troughZ, sillW*0.26, sillH*0.78, troughLen)
	}

	// Lightweight A-frame trestle.
	innerTopX := math.Min(railX*0.72, troughW*0.62+sillW*0.45)
	postW := sillW * 0.80
	for _, sign := range []float64{-1, 1} {
		peak := mtrebVec3{sign * innerTopX, pivotY, pivotZ}
		footFront := mtrebVec3{sign * railX, sillH * 0.85, halfL * 0.68}
		footRear := mtrebVec3{sign * railX, sillH * 0.85, -halfL * 0.54}
		footMid := mtrebVec3{sign * railX, sillH * 0.85, pivotZ}

		mtrebAddBeam(wood, footMid, peak, postW, postW)
		mtrebAddBeam(wood, footFront, peak, postW*0.86, postW*0.86)
		mtrebAddBeam(wood, footRear, peak, postW*0.86, postW*0.86)

		pF := mtrebLerp(footFront, peak, 0.42)
		pR := mtrebLerp(footRear, peak, 0.42)
		mtrebAddBeam(wood, pR, pF, postW*0.62, postW*0.66)

		mtrebAddBox(iron, peak.x, peak.y+postW*0.28, peak.z, postW*1.25, postW*0.42, postW*1.38)
	}

	// Iron pivot axle.
	axleR := math.Max(0.036, postW*0.32)
	mtrebAddCylinder(iron, mtrebVec3{-innerTopX - postW, pivotY, pivotZ}, mtrebVec3{innerTopX + postW, pivotY, pivotZ}, axleR, cfg.segments, true)

	// Lighter throwing beam.
	armShort := L * 0.26
	armLong := L * 0.66
	shortTip, longTip := mtrebAddThrowingArm(wood, iron, mtrebVec3{0, pivotY, pivotZ}, cfg.armAngle, armShort, armLong, postW*0.86, cfg.segments)

	// Pulling-rope iron yoke & twin wooden crossbars at shortTip.
	crossW := math.Max(0.90, W*0.62)
	barR := math.Max(0.032, postW*0.26)
	mtrebAddBox(iron, shortTip.x, shortTip.y, shortTip.z, postW*1.3, postW*1.1, postW*1.3)
	mtrebAddCylinder(wood, mtrebVec3{-crossW * 0.5, shortTip.y, shortTip.z}, mtrebVec3{crossW * 0.5, shortTip.y, shortTip.z}, barR, cfg.segments, true)

	// Secondary lower spreader bar hanging on two short ropes, with 6 crew pulling ropes.
	spreadY := math.Max(sillH+H*0.28, shortTip.y-H*0.22)
	mtrebAddCylinder(wood, mtrebVec3{-crossW * 0.46, spreadY, shortTip.z}, mtrebVec3{crossW * 0.46, spreadY, shortTip.z}, barR*0.85, cfg.segments, true)
	ropeR := math.Max(0.014, H*0.0042)
	for _, sign := range []float64{-1, 1} {
		mtrebAddCylinder(rope,
			mtrebVec3{sign * crossW * 0.42, shortTip.y, shortTip.z},
			mtrebVec3{sign * crossW * 0.42, spreadY, shortTip.z},
			ropeR*1.15, max(6, cfg.segments/2), true)
	}

	pullCount := 6
	for i := 0; i < pullCount; i++ {
		t := float64(i) / float64(pullCount-1)
		rx := -crossW*0.44 + t*(crossW*0.88)
		swayX := (rng.Float64()*2 - 1) * 0.08
		swayZ := (rng.Float64()*2 - 1) * 0.14
		top := mtrebVec3{rx, spreadY, shortTip.z}
		mid := mtrebVec3{rx + swayX*0.5, spreadY*0.55 + sillH*0.5, shortTip.z + 0.08 + swayZ*0.5}
		bot := mtrebVec3{rx + swayX, math.Max(sillH+0.12, H*0.10), shortTip.z + 0.16 + swayZ}
		mtrebAddRopeArc(rope, []mtrebVec3{top, mid, bot}, ropeR, max(6, cfg.segments/2))
		// Wooden toggle handle at bottom of each pulling rope.
		mtrebAddCylinder(wood,
			mtrebVec3{bot.x - 0.06, bot.y, bot.z},
			mtrebVec3{bot.x + 0.06, bot.y, bot.z},
			ropeR*1.8, max(6, cfg.segments/2), true)
	}

	// Stone boulder and rope sling (no heavy windlass on traction trebuchet).
	boulderR := math.Min(troughW*0.34, H*0.056)
	boulderPos := mtrebVec3{0, troughY + sillH*0.32 + boulderR*0.92, -halfL * 0.44}
	mtrebAddBoulder(stone, boulderPos, boulderR, cfg.segments, rng)
	mtrebAddSlingOnly(rope, iron, longTip, boulderPos, boulderR, cfg.segments)
}

// mtrebBuildRampart builds a castle-wall turntable trebuchet with crenellated shield mantelet.
func mtrebBuildRampart(cfg mtrebNormalizedOpts, rng *mtrebRNG, wood, iron, stone, rope *mtrebSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	turntableR := math.Max(L, W) * 0.46
	trackH := math.Max(0.10, H*0.028)
	deckH := math.Max(0.14, H*0.036)
	deckTopY := trackH + deckH

	// Grounded circular stone-and-iron slewing ring track at Y = 0.
	mtrebAddCylinder(stone, mtrebVec3{0, 0, 0}, mtrebVec3{0, trackH, 0}, turntableR*1.04, cfg.segments, true)
	mtrebAddTorusRing(iron, mtrebVec3{0, trackH, 0}, mtrebVec3{0, 1, 0}, turntableR*0.96, trackH*0.36, cfg.segments)

	// Rotating planked timber turntable platform.
	mtrebAddCylinder(wood, mtrebVec3{0, trackH, 0}, mtrebVec3{0, deckTopY, 0}, turntableR, cfg.segments, true)
	// Iron perimeter band and 8 radial roller brackets around turntable.
	mtrebAddTorusRing(iron, mtrebVec3{0, trackH + deckH*0.5, 0}, mtrebVec3{0, 1, 0}, turntableR*1.005, deckH*0.32, cfg.segments)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2 * math.Pi / 8)
		cx := math.Cos(ang) * turntableR * 0.94
		cz := math.Sin(ang) * turntableR * 0.94
		mtrebAddBox(iron, cx, trackH*0.55, cz, deckH*0.9, trackH*0.95, deckH*0.9)
	}

	// Rear aiming tiller bars extending off the back of the turntable.
	for _, sign := range []float64{-1, 1} {
		tStart := mtrebVec3{sign * W * 0.22, deckTopY + deckH*0.2, -turntableR * 0.72}
		tEnd := mtrebVec3{sign * W * 0.34, deckTopY + H*0.10, -turntableR * 1.18}
		mtrebAddBeam(wood, tStart, tEnd, deckH*0.55, deckH*0.55)
		mtrebAddBox(iron, tStart.x, tStart.y, tStart.z, deckH*0.8, deckH*0.7, deckH*0.8)
	}

	// Crenellated front shield mantelet protecting crew on the rampart wall.
	mantZ := turntableR * 0.76
	mantW := W * 0.88
	mantBaseH := H * 0.28
	mantThick := math.Max(0.12, deckH*0.9)
	mtrebAddBox(wood, 0, deckTopY+mantBaseH*0.5, mantZ, mantW, mantBaseH, mantThick)
	// Iron horizontal straps across mantelet face.
	for _, yf := range []float64{0.25, 0.72} {
		mtrebAddBox(iron, 0, deckTopY+mantBaseH*yf, mantZ+mantThick*0.52, mantW*1.01, deckH*0.42, mantThick*0.18)
	}
	// Battlement merlons along top of mantelet (leaving central embrasure clear for beam/box).
	merlonCount := 5
	merlonW := mantW / float64(merlonCount*2-1)
	merlonH := H * 0.11
	for i := 0; i < merlonCount; i++ {
		if i == merlonCount/2 {
			continue // Central firing embrasure.
		}
		mx := -mantW*0.5 + merlonW*0.5 + float64(i*2)*merlonW
		mtrebAddBox(wood, mx, deckTopY+mantBaseH+merlonH*0.5, mantZ, merlonW*0.96, merlonH, mantThick)
		mtrebAddBox(iron, mx, deckTopY+mantBaseH+merlonH, mantZ, merlonW*1.02, deckH*0.26, mantThick*1.08)
	}
	// Diagonal rear braces propping up the mantelet.
	for _, sign := range []float64{-1, 1} {
		mtrebAddBeam(wood,
			mtrebVec3{sign * mantW * 0.36, deckTopY, mantZ - H*0.22},
			mtrebVec3{sign * mantW * 0.36, deckTopY + mantBaseH*0.78, mantZ - mantThick*0.4},
			mantThick*0.72, mantThick*0.72)
	}

	// Compact rampart A-frame trestle mounted on the turntable deck.
	sillH := deckH * 0.92
	sillW := math.Max(0.13, W*0.068)
	railX := math.Min(W*0.38, turntableR*0.64)
	frameL := turntableR * 1.38
	pivotZ := turntableR * 0.06
	pivotY := deckTopY + H*0.66
	troughW := math.Max(0.38, railX*0.62)
	troughY := deckTopY + sillH

	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*railX, deckTopY+sillH*0.5, -turntableR*0.06, sillW, sillH, frameL)
	}
	mtrebAddBox(wood, 0, troughY+sillH*0.16, -turntableR*0.10, troughW, sillH*0.30, frameL*0.86)
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*(troughW*0.5+sillW*0.14), troughY+sillH*0.48, -turntableR*0.10, sillW*0.26, sillH*0.78, frameL*0.86)
	}

	innerTopX := math.Min(railX*0.76, troughW*0.64+sillW*0.5)
	postW := sillW * 0.88
	for _, sign := range []float64{-1, 1} {
		peak := mtrebVec3{sign * innerTopX, pivotY, pivotZ}
		footFront := mtrebVec3{sign * railX, troughY, turntableR * 0.50}
		footRear := mtrebVec3{sign * railX, troughY, -turntableR * 0.60}
		footMid := mtrebVec3{sign * railX, troughY, pivotZ}

		mtrebAddBeam(wood, footMid, peak, postW, postW)
		mtrebAddBeam(wood, footFront, peak, postW*0.90, postW*0.90)
		mtrebAddBeam(wood, footRear, peak, postW*0.90, postW*0.90)

		pF := mtrebLerp(footFront, peak, 0.45)
		pR := mtrebLerp(footRear, peak, 0.45)
		mtrebAddBeam(wood, pR, pF, postW*0.64, postW*0.68)
		mtrebAddBox(iron, peak.x, peak.y+postW*0.32, peak.z, postW*1.32, postW*0.48, postW*1.48)
	}

	// Main axle & throwing arm.
	axleR := math.Max(0.042, postW*0.34)
	mtrebAddCylinder(iron, mtrebVec3{-innerTopX - postW*1.2, pivotY, pivotZ}, mtrebVec3{innerTopX + postW*1.2, pivotY, pivotZ}, axleR, cfg.segments, true)

	armShort := L * 0.21
	armLong := L * 0.62
	shortTip, longTip := mtrebAddThrowingArm(wood, iron, mtrebVec3{0, pivotY, pivotZ}, cfg.armAngle, armShort, armLong, postW*0.90, cfg.segments)

	// Compact stone-filled counterweight box.
	boxW := math.Min(innerTopX*1.32, W*0.38)
	boxH := math.Min(H*0.24, math.Max(0.42, shortTip.y-troughY-0.50))
	hangerLen := math.Max(0.24, math.Min(H*0.16, shortTip.y-boxH-troughY-0.22))
	mtrebAddCounterweightBox(wood, iron, stone, shortTip, hangerLen, boxW, L*0.14, L*0.20, boxH, cfg.segments, rng, false)

	// Compact rear windlass on turntable.
	winchZ := -turntableR * 0.68
	winchY := troughY + H*0.12
	mtrebAddWindlass(wood, iron, rope, winchZ, winchY, troughY, railX*0.86, H*0.11, cfg.segments)

	// Stone boulder and sling.
	boulderR := math.Min(troughW*0.34, H*0.062)
	boulderPos := mtrebVec3{0, troughY + sillH*0.32 + boulderR*0.92, -turntableR * 0.36}
	mtrebAddBoulder(stone, boulderPos, boulderR, cfg.segments, rng)
	mtrebAddSlingAndWindlassRope(rope, iron, longTip, boulderPos, boulderR, mtrebVec3{0, winchY, winchZ}, cfg.segments)
}

// mtrebBuildArcane builds a dark-timber and gilded-bronze fantasy siege engine with crystal orb and chained energy counterweight.
func mtrebBuildArcane(cfg mtrebNormalizedOpts, rng *mtrebRNG, wood, iron, stone, rope *mtrebSubmesh) {
	L, W, H := cfg.length, cfg.width, cfg.height
	sillH := math.Max(0.15, H*0.044)
	sillW := math.Max(0.15, W*0.074)
	halfW := W * 0.5
	halfL := L * 0.5
	railX := halfW - sillW*0.5
	pivotZ := L * 0.08
	pivotY := H * 0.74
	troughW := math.Max(0.44, W*0.25)
	troughY := sillH

	// Grounded dark-timber gothic sled rails with gilded-bronze prow caps.
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*railX, sillH*0.5, 0, sillW, sillH, L)
		// Decorative bronze prow & stern trim.
		mtrebAddBox(iron, sign*railX, sillH*0.54, halfL-sillW*0.4, sillW*1.16, sillH*1.08, sillW*0.85)
		mtrebAddBox(iron, sign*railX, sillH*0.54, -halfL+sillW*0.4, sillW*1.16, sillH*1.08, sillW*0.85)
		// Gilded bronze top trim rail.
		mtrebAddBox(iron, sign*railX, sillH+sillH*0.08, 0, sillW*0.42, sillH*0.16, L*0.92)
	}
	for _, cz := range []float64{-halfL * 0.84, -halfL * 0.30, pivotZ, halfL * 0.76} {
		mtrebAddBox(wood, 0, sillH*0.46, cz, W*0.96, sillH*0.88, sillW*0.88)
	}

	// Bronze-trimmed arcane rune channel trough.
	troughLen := L * 0.84
	troughZ := -L * 0.04
	mtrebAddBox(wood, 0, troughY+sillH*0.18, troughZ, troughW, sillH*0.32, troughLen)
	mtrebAddBox(stone, 0, troughY+sillH*0.36, troughZ, troughW*0.14, sillH*0.06, troughLen*0.88)
	for _, sign := range []float64{-1, 1} {
		mtrebAddBox(wood, sign*(troughW*0.5+sillW*0.16), troughY+sillH*0.55, troughZ, sillW*0.30, sillH*0.88, troughLen)
		mtrebAddBox(iron, sign*(troughW*0.5+sillW*0.16), troughY+sillH*1.02, troughZ, sillW*0.36, sillH*0.16, troughLen*0.96)
	}

	// Gothic ribbed A-frame with gilded-bronze spire finials and concentric halo rings.
	innerTopX := math.Min(railX*0.76, troughW*0.64+sillW*0.55)
	postW := sillW * 0.86
	for _, sign := range []float64{-1, 1} {
		peak := mtrebVec3{sign * innerTopX, pivotY, pivotZ}
		footMid := mtrebVec3{sign * railX, sillH * 0.88, pivotZ}
		footFront := mtrebVec3{sign * railX, sillH * 0.88, halfL * 0.76}
		footRear := mtrebVec3{sign * railX, sillH * 0.88, -halfL * 0.56}

		mtrebAddBeam(wood, footMid, peak, postW, postW)
		mtrebAddBeam(wood, footFront, peak, postW*0.92, postW*0.92)
		mtrebAddBeam(wood, footRear, peak, postW*0.92, postW*0.92)

		// Arched/angled inner rib struts.
		midF := mtrebLerp(footFront, peak, 0.50)
		midR := mtrebLerp(footRear, peak, 0.50)
		mtrebAddBeam(wood, midR, midF, postW*0.64, postW*0.72)

		// Gilded bronze spire finial rising above each peak.
		finialBase := mtrebVec3{peak.x, peak.y + postW*0.45, peak.z}
		finialTip := mtrebVec3{peak.x, peak.y + H*0.13, peak.z}
		mtrebAddBox(iron, peak.x, peak.y+postW*0.34, peak.z, postW*1.36, postW*0.54, postW*1.60)
		mtrebAddCone(iron, finialBase, finialTip, postW*0.42, cfg.segments)

		// Concentric gilded-bronze arcane halo ring around each pivot bearing.
		mtrebAddTorusRing(iron, mtrebVec3{sign * (innerTopX + postW*0.72), pivotY, pivotZ}, mtrebVec3{1, 0, 0}, postW*1.45, postW*0.16, cfg.segments)
	}

	// Gilded bronze main axle.
	axleR := math.Max(0.048, postW*0.34)
	mtrebAddCylinder(iron, mtrebVec3{-innerTopX - postW*1.2, pivotY, pivotZ}, mtrebVec3{innerTopX + postW*1.2, pivotY, pivotZ}, axleR, cfg.segments, true)

	// Dark-timber throwing beam with gilded bronze bands & forked crystal prong.
	armShort := L * 0.24
	armLong := L * 0.68
	shortTip, longTip := mtrebAddThrowingArm(wood, iron, mtrebVec3{0, pivotY, pivotZ}, cfg.armAngle, armShort, armLong, postW*0.92, cfg.segments)

	// Chained arcane energy counterweight: bronze lantern cage suspended on twin chains enclosing glowing crystal core.
	cageR := math.Min(innerTopX*0.66, H*0.14)
	cageH := math.Min(H*0.28, math.Max(0.50, shortTip.y-troughY-0.55))
	chainLen := math.Max(0.28, math.Min(H*0.18, shortTip.y-cageH-troughY-0.25))
	mtrebAddArcaneCounterweight(iron, stone, rope, shortTip, chainLen, cageR, cageH, cfg.segments, rng)

	// Gilded-bronze rear windlass wheel.
	winchZ := -halfL * 0.78
	winchY := sillH + H*0.13
	mtrebAddWindlass(wood, iron, rope, winchZ, winchY, sillH, railX*0.86, H*0.12, cfg.segments)

	// Glowing rune-etched crystal orb in the trough with tilted bronze rune ring.
	orbR := math.Min(troughW*0.38, H*0.074)
	orbPos := mtrebVec3{0, troughY + sillH*0.38 + orbR*0.96, -halfL * 0.42}
	mtrebAddCrystalOrb(stone, iron, orbPos, orbR, cfg.segments, rng)
	mtrebAddSlingAndWindlassRope(rope, iron, longTip, orbPos, orbR, mtrebVec3{0, winchY, winchZ}, cfg.segments)
}

// -----------------------------------------------------------------------------
// Shared siege-engine assembly helpers
// -----------------------------------------------------------------------------

// mtrebAddThrowingArm adds the pivoted tapered throwing beam with iron collar bands and tip hardware.
// Returns the world positions of the short counterweight end and the long sling tip.
func mtrebAddThrowingArm(wood, iron *mtrebSubmesh, pivot mtrebVec3, armAngleDeg, shortLen, longLen, thick float64, segs int) (shortTip, longTip mtrebVec3) {
	rad := armAngleDeg * math.Pi / 180.0
	// Direction toward short front end (+Z when angle=0, pitching down as long rear end rises, or vice versa):
	// Positive armAngle raises the long throwing arm (-Z) upward toward firing and lowers the short counterweight arm (+Z).
	dirLong := mtrebVec3{0, math.Sin(rad), -math.Cos(rad)}
	dirShort := mtrebScale(dirLong, -1)

	shortTip = mtrebAdd(pivot, mtrebScale(dirShort, shortLen))
	longTip = mtrebAdd(pivot, mtrebScale(dirLong, longLen))

	// Main shaft in two segments (thick hub-to-short and tapered hub-to-long).
	mtrebAddTaperedBeam(wood, pivot, shortTip, thick*1.05, thick*1.12, thick*0.96, thick*1.02)
	mtrebAddTaperedBeam(wood, pivot, longTip, thick*1.05, thick*1.12, thick*0.52, thick*0.56)

	// Iron pivot collar and reinforcement bands along the throwing beam.
	mtrebAddTaperedBeam(iron,
		mtrebAdd(pivot, mtrebScale(dirShort, thick*0.85)),
		mtrebAdd(pivot, mtrebScale(dirLong, thick*0.85)),
		thick*1.18, thick*1.24, thick*1.18, thick*1.24)

	for _, frac := range []float64{0.28, 0.56, 0.82} {
		p0 := mtrebLerp(pivot, longTip, frac-0.025)
		p1 := mtrebLerp(pivot, longTip, frac+0.025)
		w := thick * (1.05*(1-frac) + 0.54*frac) * 1.12
		mtrebAddTaperedBeam(iron, p0, p1, w, w*1.06, w, w*1.06)
	}

	// Iron release prong / finger at the long throwing tip.
	prongEnd := mtrebAdd(longTip, mtrebScale(dirLong, thick*1.35))
	prongUp := mtrebVec3{0, math.Cos(rad), math.Sin(rad)}
	prongEnd = mtrebAdd(prongEnd, mtrebScale(prongUp, thick*0.42))
	mtrebAddCylinder(iron, longTip, prongEnd, thick*0.18, max(6, segs/2), true)

	// Iron counterweight hanger pin at the short tip.
	mtrebAddCylinder(iron,
		mtrebVec3{-thick * 0.95, shortTip.y, shortTip.z},
		mtrebVec3{thick * 0.95, shortTip.y, shortTip.z},
		thick*0.24, max(6, segs/2), true)

	return shortTip, longTip
}

// mtrebAddCounterweightBox builds a hinged trapezoidal stone-filled timber counterweight hopper hanging vertically.
func mtrebAddCounterweightBox(wood, iron, stone *mtrebSubmesh, hinge mtrebVec3, hangerLen, boxW, topLen, botLen, boxH float64, segs int, rng *mtrebRNG, oversized bool) {
	topY := hinge.y - hangerLen
	botY := topY - boxH
	if botY < 0.08 {
		shift := 0.08 - botY
		topY += shift
		botY = 0.08
	}
	barT := math.Max(0.038, boxW*0.045)

	// Twin forged iron hanger bars connecting hinge pin to top of counterweight box.
	for _, sign := range []float64{-1, 1} {
		hx := sign * (boxW*0.5 + barT*0.45)
		mtrebAddBeam(iron, mtrebVec3{sign * boxW * 0.24, hinge.y, hinge.z}, mtrebVec3{hx, topY, hinge.z}, barT, barT*1.4)
		mtrebAddBeam(iron, mtrebVec3{hx, topY, hinge.z}, mtrebVec3{hx, botY + boxH*0.12, hinge.z}, barT*0.9, barT*1.3)
	}

	// Trapezoidal timber box built from stacked horizontal plank tiers for clean silhouette.
	tiers := 5
	if oversized {
		tiers = 6
	}
	tierH := boxH / float64(tiers)
	for i := 0; i < tiers; i++ {
		f := (float64(i) + 0.5) / float64(tiers) // 0=top, 1=bottom
		curLen := topLen*(1-f) + botLen*f
		curW := boxW * (0.90 + 0.14*f)
		cy := topY - (float64(i)+0.5)*tierH
		mtrebAddBox(wood, hinge.x, cy, hinge.z, curW, tierH*0.92, curLen)
		if i == 0 || i == tiers-1 || (oversized && i == tiers/2) {
			mtrebAddBox(iron, hinge.x, cy, hinge.z, curW*1.04, tierH*0.32, curLen*1.04)
		}
	}

	// Seeded stone fill boulders mounded inside the open top of the counterweight hopper.
	fillCount := 6
	if oversized {
		fillCount = 10
	}
	for i := 0; i < fillCount; i++ {
		ang := float64(i)*(2*math.Pi/float64(fillCount)) + rng.Float64()*0.5
		radFrac := 0.25 + rng.Float64()*0.38
		sx := hinge.x + math.Cos(ang)*boxW*0.36*radFrac
		sz := hinge.z + math.Sin(ang)*topLen*0.36*radFrac
		sr := math.Min(boxW, topLen) * (0.20 + rng.Float64()*0.10)
		sy := topY + sr*0.35 + rng.Float64()*sr*0.25
		mtrebAddBoulder(stone, mtrebVec3{sx, sy, sz}, sr, max(6, segs/2), rng)
	}
}

// mtrebAddArcaneCounterweight builds a gilded-bronze lantern cage on twin chains holding a glowing crystal core.
func mtrebAddArcaneCounterweight(iron, crystal, rope *mtrebSubmesh, hinge mtrebVec3, chainLen, cageR, cageH float64, segs int, rng *mtrebRNG) {
	topY := hinge.y - chainLen
	botY := topY - cageH
	if botY < 0.10 {
		shift := 0.10 - botY
		topY += shift
		botY = 0.10
	}
	midY := (topY + botY) * 0.5

	// Twin chains from hinge to upper bronze crown ring.
	chainR := math.Max(0.022, cageR*0.055)
	for _, sign := range []float64{-1, 1} {
		topP := mtrebVec3{sign * cageR * 0.45, hinge.y, hinge.z}
		botP := mtrebVec3{sign * cageR * 0.78, topY, hinge.z}
		mtrebAddCylinder(rope, topP, botP, chainR, max(6, segs/2), true)
		links := 4
		for i := 0; i < links; i++ {
			lp := mtrebLerp(topP, botP, (float64(i)+0.5)/float64(links))
			mtrebAddTorusRing(iron, lp, mtrebVec3{1, 0, 0}, chainR*2.0, chainR*0.55, max(6, segs/2))
		}
	}

	// Bronze cage rings (top, middle, bottom) and 6 curved/angled cage ribs.
	mtrebAddTorusRing(iron, mtrebVec3{hinge.x, topY, hinge.z}, mtrebVec3{0, 1, 0}, cageR*0.86, cageR*0.10, segs)
	mtrebAddTorusRing(iron, mtrebVec3{hinge.x, midY, hinge.z}, mtrebVec3{0, 1, 0}, cageR*1.04, cageR*0.11, segs)
	mtrebAddTorusRing(iron, mtrebVec3{hinge.x, botY, hinge.z}, mtrebVec3{0, 1, 0}, cageR*0.62, cageR*0.10, segs)
	mtrebAddCone(iron, mtrebVec3{hinge.x, botY, hinge.z}, mtrebVec3{hinge.x, math.Max(0.04, botY-cageH*0.22), hinge.z}, cageR*0.52, segs)

	ribCount := 6
	ribT := math.Max(0.028, cageR*0.09)
	for i := 0; i < ribCount; i++ {
		ang := float64(i) * (2 * math.Pi / float64(ribCount))
		ca, sa := math.Cos(ang), math.Sin(ang)
		pTop := mtrebVec3{hinge.x + ca*cageR*0.86, topY, hinge.z + sa*cageR*0.86}
		pMid := mtrebVec3{hinge.x + ca*cageR*1.04, midY, hinge.z + sa*cageR*1.04}
		pBot := mtrebVec3{hinge.x + ca*cageR*0.62, botY, hinge.z + sa*cageR*0.62}
		mtrebAddBeam(iron, pTop, pMid, ribT, ribT)
		mtrebAddBeam(iron, pMid, pBot, ribT, ribT)
	}

	// Glowing faceted crystal energy core suspended inside the cage.
	mtrebAddCrystalOrb(crystal, iron, mtrebVec3{hinge.x, midY, hinge.z}, cageR*0.64, segs, rng)
}

// mtrebAddWindlass builds a rear windlass drum with twin spoked winch wheels, ratchet, and wound rope.
func mtrebAddWindlass(wood, iron, rope *mtrebSubmesh, z, y, baseY, halfSpan, wheelR float64, segs int) {
	postW := math.Max(0.08, wheelR*0.22)
	drumR := math.Max(0.06, wheelR*0.28)
	// Support stanchions rising from base sill to winch axle.
	for _, sign := range []float64{-1, 1} {
		sx := sign * halfSpan
		mtrebAddBox(wood, sx, baseY+(y-baseY)*0.5, z, postW, y-baseY+postW*0.4, postW*1.15)
		mtrebAddBox(iron, sx, y+postW*0.32, z, postW*1.18, postW*0.36, postW*1.25)
	}
	// Iron axle and wooden winding drum.
	mtrebAddCylinder(iron, mtrebVec3{-halfSpan - wheelR*0.35, y, z}, mtrebVec3{halfSpan + wheelR*0.35, y, z}, drumR*0.42, segs, true)
	mtrebAddCylinder(wood, mtrebVec3{-halfSpan * 0.84, y, z}, mtrebVec3{halfSpan * 0.84, y, z}, drumR, segs, true)
	// Wound hemp rope coils on the drum.
	coilCount := 5
	for i := 0; i < coilCount; i++ {
		cx := -halfSpan*0.42 + float64(i)*(halfSpan*0.84/float64(coilCount-1))
		mtrebAddTorusRing(rope, mtrebVec3{cx, y, z}, mtrebVec3{1, 0, 0}, drumR*1.12, drumR*0.18, max(8, segs))
	}
	// Twin spoked winch wheels on the outside of the stanchions.
	for _, sign := range []float64{-1, 1} {
		wx := sign * (halfSpan + postW*0.85)
		mtrebAddSpokedWheel(wood, iron, mtrebVec3{wx, y, z}, wheelR, postW*0.55, 6, segs)
	}
}

// mtrebAddSlingAndWindlassRope adds the twin sling ropes, pouch, and rear windlass pull rope.
func mtrebAddSlingAndWindlassRope(rope, iron *mtrebSubmesh, longTip, boulderPos mtrebVec3, boulderR float64, winchCenter mtrebVec3, segs int) {
	mtrebAddSlingOnly(rope, iron, longTip, boulderPos, boulderR, segs)
	ropeR := math.Max(0.014, boulderR*0.075)
	// Windlass tension rope leading from winch drum up to the throwing arm latch ring.
	latchPt := mtrebLerp(longTip, mtrebVec3{0, longTip.y * 0.85, longTip.z * 0.82}, 0.15)
	midPt := mtrebLerp(winchCenter, latchPt, 0.5)
	midPt.y -= boulderR * 0.35
	mtrebAddRopeArc(rope, []mtrebVec3{winchCenter, midPt, latchPt}, ropeR, max(6, segs/2))
}

func mtrebAddSlingOnly(rope, iron *mtrebSubmesh, longTip, boulderPos mtrebVec3, boulderR float64, segs int) {
	ropeR := math.Max(0.014, boulderR*0.075)
	rSegs := max(6, segs/2)

	// Twin hemp sling ropes from throwing arm tip down to left/right sides of the sling pouch.
	for _, sign := range []float64{-1, 1} {
		p0 := mtrebVec3{longTip.x + sign*ropeR*2.2, longTip.y, longTip.z}
		p2 := mtrebVec3{boulderPos.x + sign*boulderR*1.04, boulderPos.y, boulderPos.z}
		p1 := mtrebLerp(p0, p2, 0.5)
		p1.y -= boulderR * 0.55
		p1.x += sign * boulderR * 0.28
		mtrebAddRopeArc(rope, []mtrebVec3{p0, p1, p2}, ropeR, rSegs)
	}

	// Sling pouch cradle wrapping beneath the boulder.
	mtrebAddTorusRing(rope, mtrebVec3{boulderPos.x, boulderPos.y - boulderR*0.22, boulderPos.z}, mtrebVec3{0, 0, 1}, boulderR*1.06, ropeR*1.35, max(8, segs))
	// Release ring at the arm tip.
	mtrebAddTorusRing(iron, longTip, mtrebVec3{1, 0, 0}, ropeR*2.8, ropeR*0.85, rSegs)
}

// mtrebAddSpokedWheel builds a wooden spoked siege wheel with hub, felloe, and forged iron tire rim.
func mtrebAddSpokedWheel(wood, iron *mtrebSubmesh, center mtrebVec3, radius, width float64, spokes, segs int) {
	hubR := radius * 0.24
	rimInnerR := radius * 0.80
	rimOuterR := radius * 0.94
	tireR := radius

	// Wooden hub & iron hub bands.
	mtrebAddCylinder(wood, mtrebVec3{center.x - width*0.72, center.y, center.z}, mtrebVec3{center.x + width*0.72, center.y, center.z}, hubR, segs, true)
	mtrebAddCylinder(iron, mtrebVec3{center.x - width*0.76, center.y, center.z}, mtrebVec3{center.x - width*0.52, center.y, center.z}, hubR*1.08, segs, true)
	mtrebAddCylinder(iron, mtrebVec3{center.x + width*0.52, center.y, center.z}, mtrebVec3{center.x + width*0.76, center.y, center.z}, hubR*1.08, segs, true)

	// Radial wooden spokes.
	spokeW := math.Max(0.032, radius*0.095)
	for i := 0; i < spokes; i++ {
		ang := float64(i) * (2 * math.Pi / float64(spokes))
		p0 := mtrebVec3{center.x, center.y + math.Sin(ang)*hubR*0.85, center.z + math.Cos(ang)*hubR*0.85}
		p1 := mtrebVec3{center.x, center.y + math.Sin(ang)*rimInnerR*1.03, center.z + math.Cos(ang)*rimInnerR*1.03}
		mtrebAddBeam(wood, p0, p1, width*0.42, spokeW)
	}

	// Wooden felloe ring and outer forged iron tire band.
	mtrebAddHollowCylinderX(wood, center, rimInnerR, rimOuterR, width*0.92, segs)
	mtrebAddHollowCylinderX(iron, center, rimOuterR, tireR, width, segs)
}

func mtrebAddIronBracket(iron *mtrebSubmesh, cx, cy, cz, size, thickness float64, rng *mtrebRNG) {
	mtrebAddBox(iron, cx, cy, cz, size, thickness, size)
	boltR := math.Max(0.012, size*0.10)
	boltH := thickness * 0.65
	off := size * 0.30
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			jitter := (rng.Float64() - 0.5) * 0.004
			mtrebAddBox(iron, cx+sx*off+jitter, cy+thickness*0.5+boltH*0.5, cz+sz*off, boltR*2, boltH, boltR*2)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural geometry primitives
// -----------------------------------------------------------------------------

type mtrebSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrebSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrebNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrebSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtrebSubmesh) AddFlatQuad(p0, p1, p2, p3 mtrebVec3, uScale, vScale float64) {
	nx, ny, nz := mtrebTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	i0 := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	i1 := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, uScale, 0)
	i2 := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, uScale, vScale)
	i3 := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, vScale)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

// mtrebAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mtrebAddBox(m *mtrebSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	v000 := mtrebVec3{cx - hx, cy - hy, cz - hz}
	v100 := mtrebVec3{cx + hx, cy - hy, cz - hz}
	v110 := mtrebVec3{cx + hx, cy + hy, cz - hz}
	v010 := mtrebVec3{cx - hx, cy + hy, cz - hz}
	v001 := mtrebVec3{cx - hx, cy - hy, cz + hz}
	v101 := mtrebVec3{cx + hx, cy - hy, cz + hz}
	v111 := mtrebVec3{cx + hx, cy + hy, cz + hz}
	v011 := mtrebVec3{cx - hx, cy + hy, cz + hz}

	// Outward CCW faces.
	m.AddFlatQuad(v001, v101, v111, v011, sx, sy) // +Z
	m.AddFlatQuad(v100, v000, v010, v110, sx, sy) // -Z
	m.AddFlatQuad(v101, v100, v110, v111, sz, sy) // +X
	m.AddFlatQuad(v000, v001, v011, v010, sz, sy) // -X
	m.AddFlatQuad(v011, v111, v110, v010, sx, sz) // +Y
	m.AddFlatQuad(v000, v100, v101, v001, sx, sz) // -Y
}

// mtrebAddBeam adds a rectangular beam from p0 to p1 with cross-section (w, h).
func mtrebAddBeam(m *mtrebSubmesh, p0, p1 mtrebVec3, w, h float64) {
	mtrebAddTaperedBeam(m, p0, p1, w, h, w, h)
}

// mtrebAddTaperedBeam adds a tapered rectangular beam from p0 (w0, h0) to p1 (w1, h1).
func mtrebAddTaperedBeam(m *mtrebSubmesh, p0, p1 mtrebVec3, w0, h0, w1, h1 float64) {
	dir := mtrebSub(p1, p0)
	length := mtrebLen(dir)
	if length <= 1e-6 {
		return
	}
	fwd := mtrebScale(dir, 1.0/length)
	ref := mtrebVec3{1, 0, 0}
	if math.Abs(mtrebDot(fwd, ref)) > 0.92 {
		ref = mtrebVec3{0, 1, 0}
	}
	up := mtrebNorm(mtrebCross(fwd, ref))
	right := mtrebNorm(mtrebCross(up, fwd))

	r0 := mtrebScale(right, w0*0.5)
	u0 := mtrebScale(up, h0*0.5)
	r1 := mtrebScale(right, w1*0.5)
	u1 := mtrebScale(up, h1*0.5)

	a0 := mtrebAdd(mtrebSub(p0, r0), mtrebScale(u0, -1))
	b0 := mtrebAdd(mtrebAdd(p0, r0), mtrebScale(u0, -1))
	c0 := mtrebAdd(mtrebAdd(p0, r0), u0)
	d0 := mtrebAdd(mtrebSub(p0, r0), u0)

	a1 := mtrebAdd(mtrebSub(p1, r1), mtrebScale(u1, -1))
	b1 := mtrebAdd(mtrebAdd(p1, r1), mtrebScale(u1, -1))
	c1 := mtrebAdd(mtrebAdd(p1, r1), u1)
	d1 := mtrebAdd(mtrebSub(p1, r1), u1)

	// Side faces (ensure outward winding).
	m.AddFlatQuad(a0, b0, b1, a1, w0, length)
	m.AddFlatQuad(b0, c0, c1, b1, h0, length)
	m.AddFlatQuad(c0, d0, d1, c1, w0, length)
	m.AddFlatQuad(d0, a0, a1, d1, h0, length)
	// End caps.
	m.AddFlatQuad(d0, c0, b0, a0, w0, h0)
	m.AddFlatQuad(a1, b1, c1, d1, w1, h1)
}

// mtrebAddCylinder adds a smooth-sided cylinder from p0 to p1 with radius r.
func mtrebAddCylinder(m *mtrebSubmesh, p0, p1 mtrebVec3, r float64, segs int, capped bool) {
	dir := mtrebSub(p1, p0)
	length := mtrebLen(dir)
	if length <= 1e-6 || r <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := mtrebScale(dir, 1.0/length)
	ref := mtrebVec3{0, 1, 0}
	if math.Abs(mtrebDot(axis, ref)) > 0.92 {
		ref = mtrebVec3{1, 0, 0}
	}
	uAxis := mtrebNorm(mtrebCross(ref, axis))
	vAxis := mtrebNorm(mtrebCross(axis, uAxis))

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mtrebAdd(mtrebScale(uAxis, ca), mtrebScale(vAxis, sa))
		off := mtrebScale(n, r)
		q0 := mtrebAdd(p0, off)
		q1 := mtrebAdd(p1, off)
		ring0[i] = m.AddVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[i] = m.AddVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, length)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capped {
		negAxis := mtrebScale(axis, -1)
		c0 := m.AddVertex(p0.x, p0.y, p0.z, negAxis.x, negAxis.y, negAxis.z, 0.5, 0.5)
		c1 := m.AddVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		cap1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mtrebScale(mtrebAdd(mtrebScale(uAxis, ca), mtrebScale(vAxis, sa)), r)
			q0 := mtrebAdd(p0, off)
			q1 := mtrebAdd(p1, off)
			cap0[i] = m.AddVertex(q0.x, q0.y, q0.z, negAxis.x, negAxis.y, negAxis.z, 0.5+0.5*ca, 0.5+0.5*sa)
			cap1[i] = m.AddVertex(q1.x, q1.y, q1.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.AddTri(c0, cap0[j], cap0[i])
			m.AddTri(c1, cap1[i], cap1[j])
		}
	}
}

// mtrebAddCone adds a pointed cone from base center p0 (radius r) to tip p1.
func mtrebAddCone(m *mtrebSubmesh, p0, p1 mtrebVec3, r float64, segs int) {
	dir := mtrebSub(p1, p0)
	length := mtrebLen(dir)
	if length <= 1e-6 || r <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := mtrebScale(dir, 1.0/length)
	ref := mtrebVec3{1, 0, 0}
	if math.Abs(mtrebDot(axis, ref)) > 0.92 {
		ref = mtrebVec3{0, 0, 1}
	}
	uAxis := mtrebNorm(mtrebCross(ref, axis))
	vAxis := mtrebNorm(mtrebCross(axis, uAxis))

	pts := make([]mtrebVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		off := mtrebScale(mtrebAdd(mtrebScale(uAxis, math.Cos(ang)), mtrebScale(vAxis, math.Sin(ang))), r)
		pts[i] = mtrebAdd(p0, off)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		nx, ny, nz := mtrebTriNormal(pts[i].x, pts[i].y, pts[i].z, pts[j].x, pts[j].y, pts[j].z, p1.x, p1.y, p1.z)
		ia := m.AddVertex(pts[i].x, pts[i].y, pts[i].z, nx, ny, nz, float64(i)/float64(segs), 0)
		ib := m.AddVertex(pts[j].x, pts[j].y, pts[j].z, nx, ny, nz, float64(i+1)/float64(segs), 0)
		ic := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, (float64(i)+0.5)/float64(segs), 1)
		m.AddTri(ia, ib, ic)
	}
	// Base cap.
	negAxis := mtrebScale(axis, -1)
	c0 := m.AddVertex(p0.x, p0.y, p0.z, negAxis.x, negAxis.y, negAxis.z, 0.5, 0.5)
	capV := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		capV[i] = m.AddVertex(pts[i].x, pts[i].y, pts[i].z, negAxis.x, negAxis.y, negAxis.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		m.AddTri(c0, capV[j], capV[i])
	}
}

// mtrebAddHollowCylinderX adds a hollow wheel rim centered at center with axle along X.
func mtrebAddHollowCylinderX(m *mtrebSubmesh, center mtrebVec3, rIn, rOut, width float64, segs int) {
	if segs < 6 || rOut <= rIn || width <= 1e-6 {
		return
	}
	hx := width * 0.5
	outerL := make([]uint32, segs+1)
	outerR := make([]uint32, segs+1)
	innerL := make([]uint32, segs+1)
	innerR := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		cy, cz := math.Sin(ang), math.Cos(ang)
		outerL[i] = m.AddVertex(center.x-hx, center.y+cy*rOut, center.z+cz*rOut, 0, cy, cz, u, 0)
		outerR[i] = m.AddVertex(center.x+hx, center.y+cy*rOut, center.z+cz*rOut, 0, cy, cz, u, 1)
		innerL[i] = m.AddVertex(center.x-hx, center.y+cy*rIn, center.z+cz*rIn, 0, -cy, -cz, u, 0)
		innerR[i] = m.AddVertex(center.x+hx, center.y+cy*rIn, center.z+cz*rIn, 0, -cy, -cz, u, 1)
	}
	for i := 0; i < segs; i++ {
		// Outer rim surface.
		m.AddTri(outerL[i], outerR[i], outerR[i+1])
		m.AddTri(outerL[i], outerR[i+1], outerL[i+1])
		// Inner rim surface.
		m.AddTri(innerL[i], innerR[i+1], innerR[i])
		m.AddTri(innerL[i], innerL[i+1], innerR[i+1])
	}

	// Side annular faces (-X and +X).
	for i := 0; i < segs; i++ {
		ang0 := float64(i) * 2 * math.Pi / float64(segs)
		ang1 := float64(i+1) * 2 * math.Pi / float64(segs)
		s0, c0 := math.Sin(ang0), math.Cos(ang0)
		s1, c1 := math.Sin(ang1), math.Cos(ang1)

		// +X face.
		p0 := mtrebVec3{center.x + hx, center.y + s0*rIn, center.z + c0*rIn}
		p1 := mtrebVec3{center.x + hx, center.y + s0*rOut, center.z + c0*rOut}
		p2 := mtrebVec3{center.x + hx, center.y + s1*rOut, center.z + c1*rOut}
		p3 := mtrebVec3{center.x + hx, center.y + s1*rIn, center.z + c1*rIn}
		m.AddFlatQuad(p0, p3, p2, p1, 1, 1)

		// -X face.
		q0 := mtrebVec3{center.x - hx, center.y + s0*rIn, center.z + c0*rIn}
		q1 := mtrebVec3{center.x - hx, center.y + s1*rIn, center.z + c1*rIn}
		q2 := mtrebVec3{center.x - hx, center.y + s1*rOut, center.z + c1*rOut}
		q3 := mtrebVec3{center.x - hx, center.y + s0*rOut, center.z + c0*rOut}
		m.AddFlatQuad(q0, q3, q2, q1, 1, 1)
	}
}

// mtrebAddTorusRing adds a torus centered at center with symmetry axis normal, majorR, and tubeR.
func mtrebAddTorusRing(m *mtrebSubmesh, center, axis mtrebVec3, majorR, tubeR float64, segs int) {
	if majorR <= 1e-6 || tubeR <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	tubeSegs := max(6, segs/2)
	ax := mtrebNorm(axis)
	ref := mtrebVec3{0, 1, 0}
	if math.Abs(mtrebDot(ax, ref)) > 0.92 {
		ref = mtrebVec3{1, 0, 0}
	}
	uAxis := mtrebNorm(mtrebCross(ref, ax))
	vAxis := mtrebNorm(mtrebCross(ax, uAxis))

	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mtrebAdd(mtrebScale(uAxis, ct), mtrebScale(vAxis, st))
		ringCenter := mtrebAdd(center, mtrebScale(radial, majorR))

		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mtrebAdd(mtrebScale(radial, cp), mtrebScale(ax, sp))
			pt := mtrebAdd(ringCenter, mtrebScale(n, tubeR))
			grid[i][j] = m.AddVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, u, v)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// mtrebAddRopeArc sweeps a smooth cylinder along a 3D polyline.
func mtrebAddRopeArc(m *mtrebSubmesh, pts []mtrebVec3, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mtrebAddCylinder(m, pts[i], pts[i+1], radius, segs, i == 0 || i == len(pts)-2)
	}
}

// mtrebAddBoulder adds a seeded faceted stone boulder centered at center with nominal radius r.
func mtrebAddBoulder(m *mtrebSubmesh, center mtrebVec3, r float64, segs int, rng *mtrebRNG) {
	if r <= 1e-6 {
		return
	}
	lonSegs := max(8, segs)
	latSegs := max(5, segs/2)

	// Deterministic low-frequency rock perturbation harmonics from seed.
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi
	p3 := rng.Float64() * 2 * math.Pi
	displace := func(dx, dy, dz float64) mtrebVec3 {
		s := 1.0 + 0.08*math.Sin(dx*3.1+p1)*math.Cos(dz*2.7+p2) + 0.06*math.Sin(dy*4.3+p3)
		return mtrebVec3{
			x: center.x + dx*r*s,
			y: center.y + dy*r*s*0.92,
			z: center.z + dz*r*s,
		}
	}

	rings := make([][]mtrebVec3, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		theta := float64(lat) * math.Pi / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		rings[lat] = make([]mtrebVec3, lonSegs)
		for lon := 0; lon < lonSegs; lon++ {
			phi := float64(lon) * 2 * math.Pi / float64(lonSegs)
			rings[lat][lon] = displace(st*math.Cos(phi), ct, st*math.Sin(phi))
		}
	}

	topPole := displace(0, 1, 0)
	botPole := displace(0, -1, 0)

	for lon := 0; lon < lonSegs; lon++ {
		next := (lon + 1) % lonSegs
		// Top cap.
		a, b, c := topPole, rings[1][next], rings[1][lon]
		nx, ny, nz := mtrebTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
		ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0.5, 1)
		ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, float64(lon+1)/float64(lonSegs), 1-1.0/float64(latSegs))
		ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, float64(lon)/float64(lonSegs), 1-1.0/float64(latSegs))
		m.AddTri(ia, ib, ic)

		// Middle bands (faceted quads).
		for lat := 1; lat < latSegs-1; lat++ {
			p0 := rings[lat][lon]
			p1 := rings[lat][next]
			p2 := rings[lat+1][next]
			p3 := rings[lat+1][lon]
			m.AddFlatQuad(p0, p1, p2, p3, 1.0/float64(lonSegs), 1.0/float64(latSegs))
		}

		// Bottom cap.
		d, e, f := botPole, rings[latSegs-1][lon], rings[latSegs-1][next]
		nx, ny, nz = mtrebTriNormal(d.x, d.y, d.z, e.x, e.y, e.z, f.x, f.y, f.z)
		id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0.5, 0)
		ie := m.AddVertex(e.x, e.y, e.z, nx, ny, nz, float64(lon)/float64(lonSegs), 1.0/float64(latSegs))
		if_ := m.AddVertex(f.x, f.y, f.z, nx, ny, nz, float64(lon+1)/float64(lonSegs), 1.0/float64(latSegs))
		m.AddTri(id, ie, if_)
	}
}

// mtrebAddCrystalOrb builds a faceted arcane crystal gem orb with a tilted gilded-bronze rune ring.
func mtrebAddCrystalOrb(crystal, bronze *mtrebSubmesh, center mtrebVec3, r float64, segs int, rng *mtrebRNG) {
	facets := max(6, min(12, segs/2))
	spin := rng.Float64() * math.Pi / float64(facets)
	top := mtrebVec3{center.x, center.y + r*1.18, center.z}
	bot := mtrebVec3{center.x, center.y - r*1.18, center.z}

	upper := make([]mtrebVec3, facets)
	lower := make([]mtrebVec3, facets)
	for i := 0; i < facets; i++ {
		a0 := spin + float64(i)*2*math.Pi/float64(facets)
		a1 := a0 + math.Pi/float64(facets)
		upper[i] = mtrebVec3{center.x + math.Cos(a0)*r*0.92, center.y + r*0.36, center.z + math.Sin(a0)*r*0.92}
		lower[i] = mtrebVec3{center.x + math.Cos(a1)*r*0.92, center.y - r*0.36, center.z + math.Sin(a1)*r*0.92}
	}

	addFlatTri := func(a, b, c mtrebVec3) {
		nx, ny, nz := mtrebTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
		ia := crystal.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0.5, 1)
		ib := crystal.AddVertex(b.x, b.y, b.z, nx, ny, nz, 0, 0)
		ic := crystal.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 0)
		crystal.AddTri(ia, ib, ic)
	}
	for i := 0; i < facets; i++ {
		j := (i + 1) % facets
		addFlatTri(top, upper[j], upper[i])
		addFlatTri(upper[i], upper[j], lower[i])
		addFlatTri(lower[i], upper[j], lower[j])
		addFlatTri(bot, lower[i], lower[j])
	}

	// Tilted gilded-bronze rune ring orbiting the crystal orb.
	mtrebAddTorusRing(bronze, center, mtrebVec3{0.35, 0.88, 0.32}, r*1.28, r*0.09, max(8, segs))
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers (all prefixed with mtreb)
// -----------------------------------------------------------------------------

type mtrebVec3 struct {
	x, y, z float64
}

func mtrebAdd(a, b mtrebVec3) mtrebVec3 { return mtrebVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtrebSub(a, b mtrebVec3) mtrebVec3 { return mtrebVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtrebScale(a mtrebVec3, s float64) mtrebVec3 { return mtrebVec3{a.x * s, a.y * s, a.z * s} }

func mtrebDot(a, b mtrebVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mtrebLen(a mtrebVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mtrebLerp(a, b mtrebVec3, t float64) mtrebVec3 {
	return mtrebVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mtrebCross(a, b mtrebVec3) mtrebVec3 {
	return mtrebVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrebNorm(a mtrebVec3) mtrebVec3 {
	x, y, z := mtrebNormalize3(a.x, a.y, a.z)
	return mtrebVec3{x, y, z}
}

func mtrebTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mtrebNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mtrebNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mtrebRNG struct {
	state uint64
}

func mtrebNewRNG(seed int64) *mtrebRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrebRNG{state: s}
}

func (r *mtrebRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrebRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtrebCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrebCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrebCleanZero(v[0]), mtrebCleanZero(v[1]), mtrebCleanZero(v[2])}
}

func mtrebIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrebParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtrebSRGBToLinear(float64(r) / 255.0),
		mtrebSRGBToLinear(float64(g) / 255.0),
		mtrebSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtrebSRGBToLinear(c float64) float64 {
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

func mtrebWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrebuchet-*.tmp")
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
