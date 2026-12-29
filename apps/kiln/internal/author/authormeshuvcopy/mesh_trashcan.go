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
	mtrsDefaultStyle   = "metal"
	mtrsMaxOpenAngle   = 120.0
	mtrsMetalHeight    = 0.78
	mtrsDumpsterHeight = 1.35
	mtrsWheelieHeight  = 1.05
	mtrsParkHeight     = 0.95
	mtrsOfficeHeight   = 0.35
	mtrsRadialSegs     = 32
	mtrsWheelSegs      = 20
	mtrsTorusMinorSegs = 10
	mtrsDomeRings      = 8
)

// MeshTrashcanOptions configures BuildMeshTrashcan and WriteMeshTrashcanGLB.
type MeshTrashcanOptions struct {
	Style     string
	Height    float64
	OpenAngle float64
	Lid       bool
	BodyColor string
	LidColor  string
	Seed      int64
}

// DefaultMeshTrashcanOptions returns the default urban trash can prop generator options.
func DefaultMeshTrashcanOptions() MeshTrashcanOptions {
	return MeshTrashcanOptions{
		Style:     mtrsDefaultStyle,
		Height:    0,
		OpenAngle: 0,
		Lid:       true,
		Seed:      0,
	}
}

// MeshTrashcanReport summarizes a BuildMeshTrashcan or WriteMeshTrashcanGLB run.
type MeshTrashcanReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	OpenAngle float64    `json:"openAngle"`
	Lid       bool       `json:"lid"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrsNormalizedOpts struct {
	style     string
	height    float64
	openAngle float64
	lid       bool
	bodyColor [3]float64
	lidColor  [3]float64
	seed      int64
}

type mtrsStylePalette struct {
	defaultHeight float64
	bodyHex       string
	bodyMetallic  float32
	bodyRoughness float32
	lidHex        string
	lidMetallic   float32
	lidRoughness  float32
	hwHex         string
	hwMetallic    float32
	hwRoughness   float32
}

func mtrsPaletteForStyle(style string) mtrsStylePalette {
	switch style {
	case "dumpster":
		return mtrsStylePalette{
			defaultHeight: mtrsDumpsterHeight,
			bodyHex:       "#2d5a3c",
			bodyMetallic:  0.45,
			bodyRoughness: 0.52,
			lidHex:        "#1f2328",
			lidMetallic:   0.05,
			lidRoughness:  0.65,
			hwHex:         "#181a1d",
			hwMetallic:    0.25,
			hwRoughness:   0.78,
		}
	case "wheelie":
		return mtrsStylePalette{
			defaultHeight: mtrsWheelieHeight,
			bodyHex:       "#2e6b3e",
			bodyMetallic:  0.02,
			bodyRoughness: 0.55,
			lidHex:        "#22262b",
			lidMetallic:   0.02,
			lidRoughness:  0.58,
			hwHex:         "#1b1d20",
			hwMetallic:    0.15,
			hwRoughness:   0.82,
		}
	case "park":
		return mtrsStylePalette{
			defaultHeight: mtrsParkHeight,
			bodyHex:       "#7c5333",
			bodyMetallic:  0.0,
			bodyRoughness: 0.78,
			lidHex:        "#2c3e35",
			lidMetallic:   0.65,
			lidRoughness:  0.44,
			hwHex:         "#25292e",
			hwMetallic:    0.72,
			hwRoughness:   0.46,
		}
	case "office":
		return mtrsStylePalette{
			defaultHeight: mtrsOfficeHeight,
			bodyHex:       "#3b4048",
			bodyMetallic:  0.65,
			bodyRoughness: 0.42,
			lidHex:        "#23272c",
			lidMetallic:   0.75,
			lidRoughness:  0.36,
			hwHex:         "#1c1f24",
			hwMetallic:    0.70,
			hwRoughness:   0.40,
		}
	default: // metal
		return mtrsStylePalette{
			defaultHeight: mtrsMetalHeight,
			bodyHex:       "#9ba4ad",
			bodyMetallic:  0.85,
			bodyRoughness: 0.38,
			lidHex:        "#8e97a0",
			lidMetallic:   0.85,
			lidRoughness:  0.36,
			hwHex:         "#5d646b",
			hwMetallic:    0.88,
			hwRoughness:   0.42,
		}
	}
}

func mtrsNormalizeOptions(opts MeshTrashcanOptions) (mtrsNormalizedOpts, mtrsStylePalette, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrsDefaultStyle
	}
	switch style {
	case "metal", "dumpster", "wheelie", "park", "office":
	default:
		return mtrsNormalizedOpts{}, mtrsStylePalette{}, fmt.Errorf("gen mesh trashcan: unsupported style %q (want metal, dumpster, wheelie, park, or office)", opts.Style)
	}

	pal := mtrsPaletteForStyle(style)

	if !mtrsIsFinite(opts.Height) || opts.Height < 0 {
		return mtrsNormalizedOpts{}, mtrsStylePalette{}, fmt.Errorf("gen mesh trashcan: height must be finite and >= 0, got %v", opts.Height)
	}
	height := opts.Height
	if height == 0 {
		height = pal.defaultHeight
	}

	if !mtrsIsFinite(opts.OpenAngle) || opts.OpenAngle < 0 || opts.OpenAngle > mtrsMaxOpenAngle {
		return mtrsNormalizedOpts{}, mtrsStylePalette{}, fmt.Errorf("gen mesh trashcan: open-angle must be finite and in [0, %g], got %v", mtrsMaxOpenAngle, opts.OpenAngle)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = pal.bodyHex
	}
	bodyColor, err := mtrsParseHexRGBLinear(bodyHex)
	if err != nil {
		return mtrsNormalizedOpts{}, mtrsStylePalette{}, diag.Usagef("-body-color: %v", err)
	}

	lidHex := strings.TrimSpace(opts.LidColor)
	if lidHex == "" {
		lidHex = pal.lidHex
	}
	lidColor, err := mtrsParseHexRGBLinear(lidHex)
	if err != nil {
		return mtrsNormalizedOpts{}, mtrsStylePalette{}, diag.Usagef("-lid-color: %v", err)
	}

	return mtrsNormalizedOpts{
		style:     style,
		height:    height,
		openAngle: opts.OpenAngle,
		lid:       opts.Lid,
		bodyColor: bodyColor,
		lidColor:  lidColor,
		seed:      opts.Seed,
	}, pal, nil
}

// BuildMeshTrashcan constructs a deterministic procedural urban waste container scene model grounded at Y = 0.
func BuildMeshTrashcan(opts MeshTrashcanOptions) (*scenemodel.Built, MeshTrashcanReport, error) {
	cfg, pal, err := mtrsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTrashcanReport{}, err
	}

	rng := mtrsNewRNG(cfg.seed)
	var body, lid, hardware mtrsMeshBuf

	switch cfg.style {
	case "metal":
		mtrsBuildMetalCan(&body, &lid, &hardware, cfg.height, cfg.openAngle, cfg.lid, &rng)
	case "dumpster":
		mtrsBuildDumpster(&body, &lid, &hardware, cfg.height, cfg.openAngle, cfg.lid, &rng)
	case "wheelie":
		mtrsBuildWheelie(&body, &lid, &hardware, cfg.height, cfg.openAngle, cfg.lid, &rng)
	case "park":
		mtrsBuildParkBin(&body, &lid, &hardware, cfg.height, &rng)
	case "office":
		mtrsBuildOfficeBin(&body, &lid, cfg.height, &rng)
	}

	hwColor, _ := mtrsParseHexRGBLinear(pal.hwHex)

	type submeshSpec struct {
		buf *mtrsMeshBuf
		mat scenemodel.Material
	}
	specs := []submeshSpec{
		{
			buf: &body,
			mat: scenemodel.Material{
				Name: "body",
				BaseColor: math3d.Vec4{
					X: float32(cfg.bodyColor[0]),
					Y: float32(cfg.bodyColor[1]),
					Z: float32(cfg.bodyColor[2]),
					W: 1.0,
				},
				Metallic:  pal.bodyMetallic,
				Roughness: pal.bodyRoughness,
			},
		},
		{
			buf: &lid,
			mat: scenemodel.Material{
				Name:        "lid",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.lidColor[0]),
					Y: float32(cfg.lidColor[1]),
					Z: float32(cfg.lidColor[2]),
					W: 1.0,
				},
				Metallic:  pal.lidMetallic,
				Roughness: pal.lidRoughness,
			},
		},
		{
			buf: &hardware,
			mat: scenemodel.Material{
				Name: "hardware",
				BaseColor: math3d.Vec4{
					X: float32(hwColor[0]),
					Y: float32(hwColor[1]),
					Z: float32(hwColor[2]),
					W: 1.0,
				},
				Metallic:  pal.hwMetallic,
				Roughness: pal.hwRoughness,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for _, sp := range specs {
		if len(sp.buf.positions) == 0 {
			continue
		}
		pMin, pMax := mtrsComputeBounds(sp.buf.positions)
		if !hasBounds {
			bMin, bMax = pMin, pMax
			hasBounds = true
		} else {
			for axis := 0; axis < 3; axis++ {
				if pMin[axis] < bMin[axis] {
					bMin[axis] = pMin[axis]
				}
				if pMax[axis] > bMax[axis] {
					bMax[axis] = pMax[axis]
				}
			}
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.buf.positions,
				Normals:   sp.buf.normals,
				UVs:       sp.buf.uvs,
				Indices:   authorwinding.FaceOutward(sp.buf.positions, sp.buf.normals, sp.buf.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	nodeName := "meshtrashcan_" + cfg.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshTrashcanReport{}, fmt.Errorf("gen mesh trashcan: build scene graph: %w", err)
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

	rep := MeshTrashcanReport{
		Style:     cfg.style,
		Height:    cfg.height,
		OpenAngle: cfg.openAngle,
		Lid:       cfg.lid,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtrsCleanVec3(bMin),
		BoundsMax: mtrsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTrashcanGLB generates a procedural trash can mesh and writes it atomically to outPath.
func WriteMeshTrashcanGLB(outPath string, opts MeshTrashcanOptions) (MeshTrashcanReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTrashcanReport{}, errors.New("gen mesh trashcan: output path is required")
	}

	built, rep, err := BuildMeshTrashcan(opts)
	if err != nil {
		return MeshTrashcanReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTrashcanReport{}, fmt.Errorf("gen mesh trashcan: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTrashcanReport{}, fmt.Errorf("gen mesh trashcan: mkdir: %w", err)
	}
	if err := mtrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTrashcanReport{}, fmt.Errorf("gen mesh trashcan: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mtrsBuildMetalCan constructs a classic corrugated galvanized steel urban alley trash can
// with rolled rim, side bail handles, and an optional tiltable domed handle lid.
func mtrsBuildMetalCan(body, lid, hw *mtrsMeshBuf, h, openAngle float64, withLid bool, rng *mtrsRNG) {
	// Proportions relative to total closed height h (default 0.78m).
	rBot := h * 0.27
	rTop := h * 0.33
	baseRimH := h * 0.045
	bodyTopY := h * 0.84
	rimMinorR := h * 0.018
	if !withLid {
		bodyTopY = h - rimMinorR
	}

	flutePhase := rng.RangeF(0, 2*math.Pi)
	fluteAmp := rTop * 0.028

	// Grounded bottom base collar and recessed floor.
	body.AddFrustum(0, 0, 0, baseRimH, rBot*1.02, rBot*1.01, mtrsRadialSegs, true, false)

	// Main fluted/corrugated galvanized body.
	body.addCorrugatedFrustum(0, 0, baseRimH, bodyTopY-rimMinorR, rBot, rTop, 64, 24, fluteAmp, flutePhase, false, false)

	// Smooth upper collar band and rolled top rim lip.
	body.AddFrustum(0, 0, bodyTopY-rimMinorR*1.6, bodyTopY, rTop*0.995, rTop*1.01, mtrsRadialSegs, false, true)
	body.AddTorusRing(0, bodyTopY, 0, rTop*1.01, rimMinorR, mtrsRadialSegs, mtrsTorusMinorSegs)

	// Two reinforcing circumferential beads near top and bottom of fluted wall.
	beadR := rimMinorR * 0.45
	yLowBead := baseRimH + (bodyTopY-baseRimH)*0.12
	rLowBead := mtrsLerp(rBot, rTop, 0.12) + fluteAmp*0.6
	body.AddTorusRing(0, yLowBead, 0, rLowBead, beadR, mtrsRadialSegs, 8)

	yHighBead := baseRimH + (bodyTopY-baseRimH)*0.86
	rHighBead := mtrsLerp(rBot, rTop, 0.86) + fluteAmp*0.6
	body.AddTorusRing(0, yHighBead, 0, rHighBead, beadR, mtrsRadialSegs, 8)

	// Side bail handles on +X and -X.
	handleY := baseRimH + (bodyTopY-baseRimH)*0.74
	handleR := mtrsLerp(rBot, rTop, 0.74) + fluteAmp
	plateH := h * 0.075
	plateW := h * 0.10
	plateT := h * 0.014
	gripOut := h * 0.055
	gripDrop := h * 0.045
	gripRad := h * 0.011
	bailTilt := rng.RangeF(-0.08, 0.08)

	for _, sign := range []float64{-1, 1} {
		// Riveted mounting plate.
		px0 := sign * (handleR - plateT*0.4)
		px1 := sign * (handleR + plateT*0.6)
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		hw.AddBox(px0, handleY-plateH*0.5, -plateW*0.5, px1, handleY+plateH*0.5, plateW*0.5)

		// U-shaped bail handle hanging slightly downward.
		xMount := sign * (handleR + plateT*0.5)
		xOut := sign * (handleR + gripOut)
		yOut := handleY - gripDrop + bailTilt*h*0.05
		zSpan := plateW * 0.36
		hw.AddTubeSegment([3]float64{xMount, handleY, -zSpan}, [3]float64{xOut, yOut, -zSpan}, gripRad, 8)
		hw.AddTubeSegment([3]float64{xOut, yOut, -zSpan}, [3]float64{xOut, yOut, zSpan}, gripRad, 8)
		hw.AddTubeSegment([3]float64{xOut, yOut, zSpan}, [3]float64{xMount, handleY, zSpan}, gripRad, 8)
	}

	if !withLid {
		return
	}

	// Fitted domed lid with rolled skirt lip and arched top handle.
	var lidTmp mtrsMeshBuf
	lidSkirtY0 := bodyTopY - rimMinorR*0.4
	lidSkirtY1 := bodyTopY + h*0.032
	lidR := rTop*1.045 + rimMinorR*0.6
	domeH := h * 0.085
	handlePeakY := h

	// Outer lid skirt and slight stepped crown.
	lidTmp.AddFrustum(0, 0, lidSkirtY0, lidSkirtY1, lidR, lidR*0.97, mtrsRadialSegs, true, false)
	lidTmp.AddTorusRing(0, lidSkirtY0+rimMinorR*0.45, 0, lidR, rimMinorR*0.55, mtrsRadialSegs, 8)

	// Domed cap.
	domeBaseY := lidSkirtY1
	lidTmp.AddDome(0, domeBaseY, 0, lidR*0.97, domeH, mtrsRadialSegs, mtrsDomeRings)

	// Top arched strap handle reaching closed height h.
	domeTopY := domeBaseY + domeH
	archSpan := lidR * 0.34
	archRad := math.Min(h*0.012, (handlePeakY-domeTopY)*0.32)
	if archRad < h*0.006 {
		archRad = h * 0.006
	}
	barY := handlePeakY - archRad
	if barY < domeTopY+archRad*1.2 {
		barY = domeTopY + archRad*1.2
	}
	lidTmp.AddTubeSegment([3]float64{-archSpan, domeTopY - domeH*0.18, 0}, [3]float64{-archSpan * 0.85, barY, 0}, archRad, 8)
	lidTmp.AddTubeSegment([3]float64{-archSpan * 0.85, barY, 0}, [3]float64{archSpan * 0.85, barY, 0}, archRad, 8)
	lidTmp.AddTubeSegment([3]float64{archSpan * 0.85, barY, 0}, [3]float64{archSpan, domeTopY - domeH*0.18, 0}, archRad, 8)

	if openAngle > 0 {
		mtrsRotateBufX(&lidTmp, [3]float64{0, bodyTopY, -lidR * 0.96}, openAngle)
	}
	lid.appendBuf(&lidTmp)
}

// mtrsBuildDumpster constructs a heavy commercial front-loader steel dumpster with sloped front wall,
// side fork pockets, reinforcing ribs, caster wheels, and split dual hinged plastic lids.
func mtrsBuildDumpster(body, lid, hw *mtrsMeshBuf, h, openAngle float64, withLid bool, rng *mtrsRNG) {
	// Realistic 2-yard commercial dumpster proportions relative to closed height h (default 1.35m).
	w := h * 1.38 // X width
	d := h * 0.86 // Z depth
	hwX := w * 0.5
	hdZ := d * 0.5

	wheelR := h * 0.068
	wheelW := h * 0.036
	casterH := wheelR * 2.25
	tubBotY := casterH
	backTopY := h * 0.94
	if !withLid {
		backTopY = h
	}
	frontTopY := tubBotY + (backTopY-tubBotY)*0.78
	slopeStartZ := -hdZ * 0.15 // Top slopes down from mid-rear toward front (+Z)

	// 4 caster assemblies grounded at Y = 0.
	casterInsetX := hwX * 0.78
	casterInsetZ := hdZ * 0.70
	plateW := wheelR * 1.6
	plateT := h * 0.015
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * casterInsetX
			cz := sz * casterInsetZ
			swivel := rng.RangeF(-0.45, 0.45)
			// Top mounting plate.
			hw.AddBox(cx-plateW*0.5, tubBotY-plateT, cz-plateW*0.5, cx+plateW*0.5, tubBotY, cz+plateW*0.5)
			// Fork yoke arms.
			yokeT := wheelR * 0.25
			hw.AddBox(cx-wheelW*0.65-yokeT, wheelR, cz-yokeT, cx-wheelW*0.65, tubBotY-plateT, cz+yokeT)
			hw.AddBox(cx+wheelW*0.65, wheelR, cz-yokeT, cx+wheelW*0.65+yokeT, tubBotY-plateT, cz+yokeT)
			// Rubber caster wheel grounded at Y = 0.
			hw.addWheelYSwivel(cx, wheelR, cz, wheelR, wheelW, swivel, mtrsWheelSegs)
		}
	}

	// Bottom structural skid channels under tub.
	skidH := h * 0.03
	body.AddBox(-hwX*0.92, tubBotY-skidH*0.5, -hdZ*0.86, hwX*0.92, tubBotY+skidH*0.5, -hdZ*0.68)
	body.AddBox(-hwX*0.92, tubBotY-skidH*0.5, hdZ*0.68, hwX*0.92, tubBotY+skidH*0.5, hdZ*0.86)

	// Main steel tub with sloped top profile (side profile extruded along X).
	// Profile vertices in (Z, Y) CCW order viewed from +X:
	// (-hdZ, tubBotY) -> (+hdZ, tubBotY) -> (+hdZ, frontTopY) -> (slopeStartZ, backTopY) -> (-hdZ, backTopY)
	body.addSlopedBoxX(-hwX, hwX, tubBotY, frontTopY, backTopY, -hdZ, hdZ, slopeStartZ)

	// Top perimeter reinforcing lip rail.
	railT := h * 0.032
	railOut := h * 0.025
	// Rear top rail.
	body.AddBox(-hwX-railOut, backTopY-railT, -hdZ-railOut, hwX+railOut, backTopY, -hdZ+railT)
	// Front top lip rail.
	body.AddBox(-hwX-railOut, frontTopY-railT, hdZ-railT, hwX+railOut, frontTopY, hdZ+railOut)
	// Horizontal side rails along rear flat top section.
	for _, sx := range []float64{-1, 1} {
		x0, x1 := sx*hwX, sx*(hwX+railOut)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		body.AddBox(x0, backTopY-railT, -hdZ-railOut, x1, backTopY, slopeStartZ)
	}

	// Vertical reinforcing ribs on front (+Z) and back (-Z) walls.
	ribW := w * 0.032
	ribD := h * 0.022
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		frac := (float64(i) + 0.5) / float64(ribCount)
		rx := mtrsLerp(-hwX*0.82, hwX*0.82, frac)
		// Front wall vertical rib.
		body.AddBox(rx-ribW*0.5, tubBotY+h*0.04, hdZ, rx+ribW*0.5, frontTopY-railT, hdZ+ribD)
		// Back wall vertical rib.
		body.AddBox(rx-ribW*0.5, tubBotY+h*0.04, -hdZ-ribD, rx+ribW*0.5, backTopY-railT, -hdZ)
	}

	// Side fork pockets (heavy steel rectangular sleeves on -X and +X).
	pocketH := h * 0.14
	pocketOut := h * 0.085
	pocketY0 := tubBotY + (frontTopY-tubBotY)*0.36
	pocketY1 := pocketY0 + pocketH
	pocketZ0 := -hdZ * 0.72
	pocketZ1 := hdZ * 0.72
	wallT := h * 0.016

	for _, sx := range []float64{-1, 1} {
		xInner := sx * hwX
		xOuter := sx * (hwX + pocketOut)
		x0, x1 := xInner, xOuter
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Top, bottom, and outer wall of hollow fork channel.
		body.AddBox(x0, pocketY1-wallT, pocketZ0, x1, pocketY1, pocketZ1)
		body.AddBox(x0, pocketY0, pocketZ0, x1, pocketY0+wallT, pocketZ1)
		xWall0, xWall1 := sx*(hwX+pocketOut-wallT), sx*(hwX+pocketOut)
		if xWall0 > xWall1 {
			xWall0, xWall1 = xWall1, xWall0
		}
		body.AddBox(xWall0, pocketY0+wallT, pocketZ0, xWall1, pocketY1-wallT, pocketZ1)

		// Vertical side stiffener rib above fork pocket.
		body.AddBox(x0, pocketY1, -ribW*0.5, sx*(hwX+ribD), backTopY-railT*2, ribW*0.5)
	}

	// Rear hinge rod across the back top edge.
	hingeY := backTopY + h*0.012
	hingeZ := -hdZ - railOut*0.5
	hw.AddTubeSegment([3]float64{-hwX * 0.96, hingeY, hingeZ}, [3]float64{hwX * 0.96, hingeY, hingeZ}, h*0.012, 10)

	if !withLid {
		return
	}

	// Split dual hinged plastic lids (left -X and right +X).
	lidThick := h - backTopY
	if lidThick < h*0.035 {
		lidThick = h * 0.035
	}
	gapX := w * 0.016
	halfLidW := hwX - gapX*0.5

	// Slope angle from rear top edge to front top edge.
	dzSlope := hdZ - slopeStartZ
	dySlope := backTopY - frontTopY
	slopeLen := math.Hypot(dzSlope, dySlope)
	// Unit vectors along the sloped front lid plane.
	slopeZ := dzSlope / slopeLen
	slopeY := -dySlope / slopeLen
	normZ := dySlope / slopeLen
	normY := dzSlope / slopeLen

	for idx, sx := range []float64{-1, 1} {
		var lidTmp mtrsMeshBuf
		x0 := gapX * 0.5
		x1 := x0 + halfLidW + railOut*0.6
		if sx < 0 {
			x0, x1 = -x1, -x0
		}

		// Rear flat lid section.
		lidSlabH := lidThick * 0.78
		lidTmp.AddBox(x0, backTopY, -hdZ-railOut*0.6, x1, backTopY+lidSlabH, slopeStartZ)
		// Molded stiffness ribs on rear lid section reaching exact closed height h.
		for r := 0; r < 3; r++ {
			rx := mtrsLerp(x0+(x1-x0)*0.18, x0+(x1-x0)*0.82, float64(r)/2.0)
			lidTmp.AddBox(rx-ribW*0.35, backTopY+lidSlabH, -hdZ*0.88, rx+ribW*0.35, backTopY+lidThick, slopeStartZ-h*0.02)
		}

		// Sloped front lid panel.
		cX := (x0 + x1) * 0.5
		cZ := (slopeStartZ+hdZ+railOut*0.8)*0.5 + normZ*(lidThick*0.5)
		cY := (backTopY+frontTopY)*0.5 + normY*(lidThick*0.5)
		lidTmp.AddOrientedBox(
			[3]float64{cX, cY, cZ},
			[3]float64{1, 0, 0},
			[3]float64{0, normY, normZ},
			[3]float64{0, slopeY, slopeZ},
			x1-x0, lidThick, slopeLen+railOut*0.9,
		)

		// Front lip drop flange.
		lidTmp.AddBox(x0, frontTopY-railT*0.9, hdZ+railOut*0.4, x1, frontTopY+lidThick*0.85, hdZ+railOut*1.2)

		// Subtle per-lid angle variation when openAngle > 0.
		lidAngle := openAngle
		if openAngle > 0 && idx == 1 {
			delta := rng.RangeF(-4.0, 4.0)
			lidAngle = math.Max(0, math.Min(mtrsMaxOpenAngle, openAngle+delta))
		}
		if lidAngle > 0 {
			mtrsRotateBufX(&lidTmp, [3]float64{0, hingeY, hingeZ}, lidAngle)
		}
		lid.appendBuf(&lidTmp)
	}
}

// mtrsBuildWheelie constructs a modern plastic wheeled curbside trash/recycling bin
// with rear handle bar, 2 rubber wheels, front catch bar, and a hinged flat lid.
func mtrsBuildWheelie(body, lid, hw *mtrsMeshBuf, h, openAngle float64, withLid bool, rng *mtrsRNG) {
	// Realistic 240L residential wheelie bin proportions relative to closed height h (default 1.05m).
	botW := h * 0.44
	topW := h * 0.54
	botD := h * 0.48
	topD := h * 0.60

	wheelR := h * 0.105
	wheelW := h * 0.044
	bodyBotY := h * 0.04
	lidH := h * 0.075
	bodyTopY := h - lidH
	if !withLid {
		bodyTopY = h
	}

	// Front base feet resting cleanly at Y = 0.
	footH := bodyBotY
	footW := botW * 0.16
	footD := botD * 0.22
	for _, sx := range []float64{-1, 1} {
		fx := sx * (botW*0.5 - footW*0.65)
		body.AddBox(fx-footW*0.5, 0, botD*0.5-footD*1.1, fx+footW*0.5, footH, botD*0.5-footD*0.1)
	}
	// Rear bottom support pad slightly above axle.
	body.AddBox(-botW*0.36, bodyBotY*0.6, -botD*0.48, botW*0.36, bodyBotY, -botD*0.24)

	// Tapered rectangular bin body.
	body.AddTaperedBox(0, 0, bodyBotY, bodyTopY-h*0.045, botW, botD, topW, topD)

	// Molded upper collar / rim flange.
	rimH := h * 0.045
	rimW := topW * 1.08
	rimD := topD * 1.08
	body.AddBox(-rimW*0.5, bodyTopY-rimH, -rimD*0.5, rimW*0.5, bodyTopY, rimD*0.5)

	// Front lifting catch bar pocket (+Z) used by garbage trucks.
	catchY := bodyTopY - rimH - h*0.09
	catchW := topW * 0.58
	catchD := h * 0.032
	body.AddBox(-catchW*0.5, catchY, topD*0.48, catchW*0.5, catchY+h*0.028, topD*0.48+catchD)

	// Molded vertical stiffness ribs on front and sides.
	ribT := h * 0.012
	ribSpacing := rng.RangeF(0.24, 0.28)
	for _, sx := range []float64{-1, 1} {
		rx := sx * topW * ribSpacing
		body.AddBox(rx-ribT, bodyBotY+h*0.12, botD*0.48, rx+ribT, bodyTopY-rimH-h*0.12, topD*0.49)
	}

	// Rear axle and 2 rubber wheels grounded at Y = 0.
	axleZ := -botD * 0.42
	axleHalfLen := botW*0.5 + wheelW*1.15
	hw.AddTubeSegment([3]float64{-axleHalfLen, wheelR, axleZ}, [3]float64{axleHalfLen, wheelR, axleZ}, h*0.012, 10)
	for _, sx := range []float64{-1, 1} {
		wx := sx * (botW*0.5 + wheelW*0.62)
		hw.addWheelX(wx, wheelR, axleZ, wheelR, wheelW, mtrsWheelSegs)
	}

	// Rear handle bar brackets and cylindrical grab bar (-Z).
	handleZ := -rimD*0.5 - h*0.07
	handleY := bodyTopY - rimH*0.35
	armSpan := rimW * 0.38
	for _, sx := range []float64{-1, 1} {
		ax := sx * armSpan
		hw.AddBox(ax-h*0.015, handleY-h*0.022, handleZ, ax+h*0.015, handleY+h*0.018, -rimD*0.46)
	}
	hw.AddTubeSegment([3]float64{-armSpan - h*0.015, handleY, handleZ}, [3]float64{armSpan + h*0.015, handleY, handleZ}, h*0.016, 10)

	if !withLid {
		return
	}

	// Hinged flat/slightly-crowned plastic lid.
	var lidTmp mtrsMeshBuf
	lidW := rimW * 1.02
	lidD := rimD * 1.02
	skirtH := lidH * 0.45

	// Lid outer skirt.
	lidTmp.AddBox(-lidW*0.5, bodyTopY, -lidD*0.5, lidW*0.5, bodyTopY+skirtH, lidD*0.5)
	// Slightly tapered raised crown.
	lidTmp.AddTaperedBox(0, 0, bodyTopY+skirtH, bodyTopY+lidH, lidW*0.96, lidD*0.96, lidW*0.86, lidD*0.86)
	// Front finger-lift overhang lip (+Z).
	lidTmp.AddBox(-lidW*0.28, bodyTopY-h*0.012, lidD*0.5, lidW*0.28, bodyTopY+skirtH*0.85, lidD*0.5+h*0.028)

	if openAngle > 0 {
		mtrsRotateBufX(&lidTmp, [3]float64{0, bodyTopY, -rimD * 0.5}, openAngle)
	}
	lid.appendBuf(&lidTmp)
}

// mtrsBuildParkBin constructs a public park/sidewalk hooded litter bin with grounded pedestal,
// slatted cylindrical body, steel bands, and domed side-opening rain hood.
func mtrsBuildParkBin(body, lid, hw *mtrsMeshBuf, h float64, rng *mtrsRNG) {
	// Proportions relative to total height h (default 0.95m).
	outerR := h * 0.25
	innerR := outerR * 0.84
	baseH := h * 0.065
	bodyTopY := h * 0.68
	hoodBaseY := h * 0.83
	hoodDomeH := h - hoodBaseY

	// Grounded cast-metal pedestal base at Y = 0.
	hw.AddFrustum(0, 0, 0, baseH, outerR*1.04, outerR*0.94, mtrsRadialSegs, true, true)

	// Inner dark perforated/solid metal liner drum.
	hw.AddFrustum(0, 0, baseH, bodyTopY, innerR, innerR, mtrsRadialSegs, false, true)

	// Exterior ring of vertical wooden/composite slats.
	slatCount := 16
	slatPhase := rng.RangeF(0, 2*math.Pi/float64(slatCount))
	slatW := (2 * math.Pi * outerR / float64(slatCount)) * 0.68
	slatT := outerR - innerR*0.96
	slatY0 := baseH + h*0.015
	slatY1 := bodyTopY - h*0.015
	slatMidY := (slatY0 + slatY1) * 0.5
	slatH := slatY1 - slatY0
	slatRad := innerR + slatT*0.45

	for i := 0; i < slatCount; i++ {
		ang := slatPhase + float64(i)*2*math.Pi/float64(slatCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * slatRad
		cz := sa * slatRad
		// Outward radial = (ca, 0, sa), tangent = (-sa, 0, ca), up = (0, 1, 0).
		body.AddOrientedBox(
			[3]float64{cx, slatMidY, cz},
			[3]float64{-sa, 0, ca},
			[3]float64{0, 1, 0},
			[3]float64{ca, 0, sa},
			slatW, slatH, slatT,
		)
	}

	// Lower and upper structural steel retention bands.
	bandH := h * 0.032
	bandR := outerR * 1.02
	hw.AddFrustum(0, 0, slatY0+h*0.05, slatY0+h*0.05+bandH, bandR, bandR, mtrsRadialSegs, true, true)
	hw.AddFrustum(0, 0, bodyTopY-bandH, bodyTopY, bandR*1.02, bandR*1.02, mtrsRadialSegs, true, true)

	// Hood support side walls / pillars on -X and +X leaving front (+Z) and back (-Z) disposal openings.
	pillarW := outerR * 0.42
	pillarT := h * 0.028
	for _, sx := range []float64{-1, 1} {
		px := sx * (outerR*0.96 - pillarT*0.5)
		hw.AddBox(px-pillarT*0.5, bodyTopY, -pillarW*0.5, px+pillarT*0.5, hoodBaseY, pillarW*0.5)
	}

	// Domed rain hood collar + dome roof + small top cap.
	hoodR := outerR * 1.07
	hoodCollarH := h * 0.035
	lid.AddFrustum(0, 0, hoodBaseY-hoodCollarH*0.4, hoodBaseY+hoodCollarH*0.6, hoodR, hoodR*0.98, mtrsRadialSegs, true, false)
	lid.AddDome(0, hoodBaseY+hoodCollarH*0.6, 0, hoodR*0.98, hoodDomeH-hoodCollarH*0.6, mtrsRadialSegs, mtrsDomeRings)
}

// mtrsBuildOfficeBin constructs a compact tapered indoor wastebasket with rolled top lip
// and subtle ribbed band detail.
func mtrsBuildOfficeBin(body, lid *mtrsMeshBuf, h float64, rng *mtrsRNG) {
	// Proportions relative to total height h (default 0.35m).
	rBot := h * 0.28
	rTop := h * 0.39
	rimMinorR := h * 0.024
	baseH := h * 0.045
	bodyTopY := h - rimMinorR

	ribPhase := rng.RangeF(0, 2*math.Pi)
	ribAmp := rTop * 0.012

	// Grounded bottom foot ring (lid/accent material) at Y = 0.
	lid.AddFrustum(0, 0, 0, baseH, rBot*1.01, rBot*1.02, mtrsRadialSegs, true, false)

	// Tapered wastebasket body with subtle fine vertical fluting.
	body.addCorrugatedFrustum(0, 0, baseH, bodyTopY, rBot, rTop, 48, 32, ribAmp, ribPhase, false, true)

	// Rolled top lip rim (lid/accent material) reaching exact height h.
	lid.AddTorusRing(0, bodyTopY, 0, rTop, rimMinorR, mtrsRadialSegs, mtrsTorusMinorSegs)
}

// --- Mesh Builder & Geometry Primitives ---

type mtrsMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrsMeshBuf) appendBuf(other *mtrsMeshBuf) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, other.positions...)
	m.normals = append(m.normals, other.normals...)
	m.uvs = append(m.uvs, other.uvs...)
	for _, idx := range other.indices {
		m.indices = append(m.indices, base+idx)
	}
}

func (m *mtrsMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mtrsNormalize3(mtrsCross3(e1, e2))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(m.positions))
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	m.normals = append(m.normals, nv, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mtrsMeshBuf) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mtrsNormalize3(mtrsCross3(e1, e2))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(m.positions))
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	m.normals = append(m.normals, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mtrsMeshBuf) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	// +Z front
	m.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, 0, 1, 1)
}

func (m *mtrsMeshBuf) AddOrientedBox(center, ux, uy, uz [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) [3]float64 {
		return [3]float64{
			center[0] + ux[0]*ax + uy[0]*ay + uz[0]*az,
			center[1] + ux[1]*ax + uy[1]*ay + uz[1]*az,
			center[2] + ux[2]*ax + uy[2]*ay + uz[2]*az,
		}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// +Z, -Z, +X, -X, +Y, -Y in local basis.
	m.AddQuad(p101, p001, p011, p111, 1, 0, 0, 1)
	m.AddQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	m.AddQuad(p100, p101, p111, p110, 1, 0, 0, 1)
	m.AddQuad(p001, p000, p010, p011, 1, 0, 0, 1)
	m.AddQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	m.AddQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func (m *mtrsMeshBuf) AddTaperedBox(cx, cz, y0, y1, botW, botD, topW, topD float64) {
	bx0, bx1 := cx-botW*0.5, cx+botW*0.5
	bz0, bz1 := cz-botD*0.5, cz+botD*0.5
	tx0, tx1 := cx-topW*0.5, cx+topW*0.5
	tz0, tz1 := cz-topD*0.5, cz+topD*0.5

	// +Z front
	m.AddQuad([3]float64{bx0, y0, bz1}, [3]float64{bx1, y0, bz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx0, y1, tz1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad([3]float64{bx1, y0, bz0}, [3]float64{bx0, y0, bz0}, [3]float64{tx0, y1, tz0}, [3]float64{tx1, y1, tz0}, 0, 0, 1, 1)
	// +X right
	m.AddQuad([3]float64{bx1, y0, bz1}, [3]float64{bx1, y0, bz0}, [3]float64{tx1, y1, tz0}, [3]float64{tx1, y1, tz1}, 0, 0, 1, 1)
	// -X left
	m.AddQuad([3]float64{bx0, y0, bz0}, [3]float64{bx0, y0, bz1}, [3]float64{tx0, y1, tz1}, [3]float64{tx0, y1, tz0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad([3]float64{tx0, y1, tz1}, [3]float64{tx1, y1, tz1}, [3]float64{tx1, y1, tz0}, [3]float64{tx0, y1, tz0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad([3]float64{bx0, y0, bz0}, [3]float64{bx1, y0, bz0}, [3]float64{bx1, y0, bz1}, [3]float64{bx0, y0, bz1}, 0, 0, 1, 1)
}

// addSlopedBoxX builds a dumpster tub extruded from x0 to x1 with a flat back top
// from z0 to slopeZ (at yBack) sloping down to z1 (at yFront).
func (m *mtrsMeshBuf) addSlopedBoxX(x0, x1, y0, yFront, yBack, z0, z1, slopeZ float64) {
	// Bottom (-Y)
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, 0, 1, 1)
	// Front (+Z)
	m.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, yFront, z1}, [3]float64{x0, yFront, z1}, 0, 0, 1, 1)
	// Back (-Z)
	m.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, yBack, z0}, [3]float64{x1, yBack, z0}, 0, 0, 1, 1)
	// Top flat rear (+Y)
	m.AddQuad([3]float64{x0, yBack, slopeZ}, [3]float64{x1, yBack, slopeZ}, [3]float64{x1, yBack, z0}, [3]float64{x0, yBack, z0}, 0, 0, 1, 1)
	// Top sloped front
	m.AddQuad([3]float64{x0, yFront, z1}, [3]float64{x1, yFront, z1}, [3]float64{x1, yBack, slopeZ}, [3]float64{x0, yBack, slopeZ}, 0, 0, 1, 1)

	// Right side (+X) split into lower rectangle + upper trapezoid.
	m.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, yFront, z0}, [3]float64{x1, yFront, z1}, 0, 0, 1, 0.7)
	m.AddQuad([3]float64{x1, yFront, z1}, [3]float64{x1, yFront, z0}, [3]float64{x1, yBack, z0}, [3]float64{x1, yBack, slopeZ}, 0, 0.7, 1, 1)

	// Left side (-X) split into lower rectangle + upper trapezoid.
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, yFront, z1}, [3]float64{x0, yFront, z0}, 0, 0, 1, 0.7)
	m.AddQuad([3]float64{x0, yFront, z0}, [3]float64{x0, yFront, z1}, [3]float64{x0, yBack, slopeZ}, [3]float64{x0, yBack, z0}, 0, 0.7, 1, 1)
}

func (m *mtrsMeshBuf) AddFrustum(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	m.addCorrugatedFrustum(cx, cz, y0, y1, r0, r1, segs, 0, 0, 0, capBottom, capTop)
}

func (m *mtrsMeshBuf) addCorrugatedFrustum(cx, cz, y0, y1, r0, r1 float64, segs, flutes int, fluteAmp, phase float64, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	radiusAt := func(baseR, ang float64) float64 {
		if flutes <= 0 || fluteAmp == 0 {
			return baseR
		}
		return baseR + fluteAmp*math.Sin(float64(flutes)*ang+phase)
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi

		rb0, rb1 := radiusAt(r0, a0), radiusAt(r0, a1)
		rt0, rt1 := radiusAt(r1, a0), radiusAt(r1, a1)

		// Angle increases from +X toward -Z (counter-clockwise when viewed from +Y) so (p00 -> p01 -> p11 -> p10) faces outward.
		c0, s0 := math.Cos(a0), -math.Sin(a0)
		c1, s1 := math.Cos(a1), -math.Sin(a1)

		p00 := [3]float64{cx + rb0*c0, y0, cz + rb0*s0}
		p01 := [3]float64{cx + rb1*c1, y0, cz + rb1*s1}
		p11 := [3]float64{cx + rt1*c1, y1, cz + rt1*s1}
		p10 := [3]float64{cx + rt0*c0, y1, cz + rt0*s0}
		m.AddQuad(p00, p01, p11, p10, u0, 0, u1, 1)

		if capTop {
			center := [3]float64{cx, y1, cz}
			m.AddTri(center, p10, p11, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
		if capBottom {
			center := [3]float64{cx, y0, cz}
			m.AddTri(center, p01, p00, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
	}
}

func (m *mtrsMeshBuf) AddTorusRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	pt := func(u, v float64) [3]float64 {
		a := u * 2 * math.Pi
		b := v * 2 * math.Pi
		ca, sa := math.Cos(a), -math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		r := majorR + minorR*cb
		return [3]float64{cx + r*ca, cy + minorR*sb, cz + r*sa}
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			p00 := pt(u0, v0)
			p01 := pt(u1, v0)
			p11 := pt(u1, v1)
			p10 := pt(u0, v1)
			m.AddQuad(p00, p01, p11, p10, u0, v0, u1, v1)
		}
	}
}

func (m *mtrsMeshBuf) AddDome(cx, baseY, cz, radius, height float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 2 {
		rings = 2
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi * 0.5
		phi1 := v1 * math.Pi * 0.5
		rad0 := radius * math.Cos(phi0)
		rad1 := radius * math.Cos(phi1)
		y0 := baseY + height*math.Sin(phi0)
		y1 := baseY + height*math.Sin(phi1)

		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a0 := u0 * 2 * math.Pi
			a1 := u1 * 2 * math.Pi
			c0, s0 := math.Cos(a0), -math.Sin(a0)
			c1, s1 := math.Cos(a1), -math.Sin(a1)

			p00 := [3]float64{cx + rad0*c0, y0, cz + rad0*s0}
			p01 := [3]float64{cx + rad0*c1, y0, cz + rad0*s1}
			if r == rings-1 {
				apex := [3]float64{cx, baseY + height, cz}
				m.AddTri(p00, p01, apex, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{(u0 + u1) * 0.5, 1})
			} else {
				p11 := [3]float64{cx + rad1*c1, y1, cz + rad1*s1}
				p10 := [3]float64{cx + rad1*c0, y1, cz + rad1*s0}
				m.AddQuad(p00, p01, p11, p10, u0, v0, u1, v1)
			}
		}
	}
}

func (m *mtrsMeshBuf) AddTubeSegment(a, b [3]float64, radius float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	dir := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-7 {
		return
	}
	uz := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(uz[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux := mtrsNormalize3(mtrsCross3(ref, uz))
	uy := mtrsCross3(uz, ux)

	ringPt := func(origin [3]float64, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			origin[0] + radius*(ux[0]*c+uy[0]*s),
			origin[1] + radius*(ux[1]*c+uy[1]*s),
			origin[2] + radius*(ux[2]*c+uy[2]*s),
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi

		p00 := ringPt(a, a0)
		p01 := ringPt(a, a1)
		p11 := ringPt(b, a1)
		p10 := ringPt(b, a0)
		// With ux x uy = uz, (p00 -> p10 -> p11 -> p01) faces outward radially.
		m.AddQuad(p00, p10, p11, p01, u0, 0, u1, 1)
		m.AddTri(a, p01, p00, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		m.AddTri(b, p10, p11, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

func (m *mtrsMeshBuf) addWheelX(cx, cy, cz, radius, width float64, segs int) {
	a := [3]float64{cx - width*0.5, cy, cz}
	b := [3]float64{cx + width*0.5, cy, cz}
	m.AddTubeSegment(a, b, radius, segs)
}

func (m *mtrsMeshBuf) addWheelYSwivel(cx, cy, cz, radius, width, swivelRad float64, segs int) {
	axX := math.Cos(swivelRad)
	axZ := math.Sin(swivelRad)
	hw := width * 0.5
	a := [3]float64{cx - axX*hw, cy, cz - axZ*hw}
	b := [3]float64{cx + axX*hw, cy, cz + axZ*hw}
	m.AddTubeSegment(a, b, radius, segs)
}

// mtrsRotateBufX rotates all positions and normals in buf around the X-axis passing through pivot
// so that a positive angleDeg swings front (+Z) points upward (+Y) and backward (-Z).
func mtrsRotateBufX(buf *mtrsMeshBuf, pivot [3]float64, angleDeg float64) {
	rad := angleDeg * math.Pi / 180.0
	c := math.Cos(rad)
	s := math.Sin(rad)

	for i := range buf.positions {
		p := buf.positions[i]
		dy := float64(p.Y) - pivot[1]
		dz := float64(p.Z) - pivot[2]
		buf.positions[i] = math3d.Vec3{
			X: p.X,
			Y: float32(pivot[1] + dy*c + dz*s),
			Z: float32(pivot[2] - dy*s + dz*c),
		}
		n := buf.normals[i]
		ny := float64(n.Y)
		nz := float64(n.Z)
		rn := mtrsNormalize3([3]float64{float64(n.X), ny*c + nz*s, -ny*s + nz*c})
		buf.normals[i] = math3d.Vec3{X: float32(rn[0]), Y: float32(rn[1]), Z: float32(rn[2])}
	}
}

// --- Math, Color, RNG, and IO Helpers ---

type mtrsRNG struct {
	state uint64
}

func mtrsNewRNG(seed int64) mtrsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return mtrsRNG{state: s}
}

func (r *mtrsRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrsRNG) unitF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtrsRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unitF()
}

func mtrsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mtrsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtrsNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mtrsComputeBounds(positions []math3d.Vec3) ([3]float64, [3]float64) {
	bMin := [3]float64{float64(positions[0].X), float64(positions[0].Y), float64(positions[0].Z)}
	bMax := bMin
	for _, p := range positions[1:] {
		coords := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for i := 0; i < 3; i++ {
			if coords[i] < bMin[i] {
				bMin[i] = coords[i]
			}
			if coords[i] > bMax[i] {
				bMax[i] = coords[i]
			}
		}
	}
	return bMin, bMax
}

func mtrsCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mtrsParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mtrsSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mtrsSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mtrsSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mtrsSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtrashcan-*.tmp")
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
