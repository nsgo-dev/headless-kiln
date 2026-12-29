package authorcrowd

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
	mbstDefaultStyle  = "modern"
	mbstDefaultWidth  = 3.4
	mbstDefaultDepth  = 1.6
	mbstDefaultHeight = 2.5
	mbstDefaultSeed   = int64(1)
)

// MeshBusstopOptions configures BuildMeshBusstop and WriteMeshBusstopGLB.
type MeshBusstopOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Bench      bool
	Lit        bool
	FrameColor string
	RoofColor  string
	GlowColor  string
	Seed       int64
}

// DefaultMeshBusstopOptions returns the default procedural bus stop shelter options.
func DefaultMeshBusstopOptions() MeshBusstopOptions {
	return MeshBusstopOptions{
		Style:  mbstDefaultStyle,
		Width:  mbstDefaultWidth,
		Depth:  mbstDefaultDepth,
		Height: mbstDefaultHeight,
		Bench:  true,
		Lit:    true,
		Seed:   mbstDefaultSeed,
	}
}

// MeshBusstopReport summarizes a BuildMeshBusstop or WriteMeshBusstopGLB run.
type MeshBusstopReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	Bench      bool       `json:"bench"`
	Lit        bool       `json:"lit"`
	FrameColor string     `json:"frameColor"`
	RoofColor  string     `json:"roofColor"`
	GlowColor  string     `json:"glowColor"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mbstNormalizedOpts struct {
	style         string
	width         float64
	depth         float64
	height        float64
	bench         bool
	lit           bool
	frameColor    [3]float64
	frameColorHex string
	roofColor     [3]float64
	roofColorHex  string
	glowColor     [3]float64
	glowColorHex  string
	seed          int64
}

func mbstDefaultColorsForStyle(style string) (frameHex, roofHex, glowHex string) {
	switch style {
	case "rural":
		return "#7b5538", "#4e3c34", "#ffdd99"
	case "retro":
		return "#b8b2a6", "#5a7678", "#ffe6a8"
	case "cyberpunk":
		return "#1f242d", "#2a3140", "#00e5ff"
	case "signpost":
		return "#2e4a7d", "#d9483b", "#fff5dc"
	default: // modern
		return "#3a404a", "#545c68", "#fff4d8"
	}
}

func mbstNormalizeOptions(opts MeshBusstopOptions) (mbstNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbstDefaultStyle
	}
	switch style {
	case "modern", "rural", "retro", "cyberpunk", "signpost":
	default:
		return mbstNormalizedOpts{}, fmt.Errorf("gen mesh busstop: unsupported style %q (want modern, rural, retro, cyberpunk, or signpost)", opts.Style)
	}

	if !mbstIsFinite(opts.Width) || opts.Width <= 0 {
		return mbstNormalizedOpts{}, fmt.Errorf("gen mesh busstop: width must be finite and > 0, got %v", opts.Width)
	}
	if !mbstIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mbstNormalizedOpts{}, fmt.Errorf("gen mesh busstop: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mbstIsFinite(opts.Height) || opts.Height <= 0 {
		return mbstNormalizedOpts{}, fmt.Errorf("gen mesh busstop: height must be finite and > 0, got %v", opts.Height)
	}

	defFrame, defRoof, defGlow := mbstDefaultColorsForStyle(style)

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = defFrame
	}
	frameColor, frameCanon, err := mbstParseHexColor(frameHex)
	if err != nil {
		return mbstNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = defRoof
	}
	roofColor, roofCanon, err := mbstParseHexColor(roofHex)
	if err != nil {
		return mbstNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = defGlow
	}
	glowColor, glowCanon, err := mbstParseHexColor(glowHex)
	if err != nil {
		return mbstNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mbstNormalizedOpts{
		style:         style,
		width:         opts.Width,
		depth:         opts.Depth,
		height:        opts.Height,
		bench:         opts.Bench,
		lit:           opts.Lit,
		frameColor:    frameColor,
		frameColorHex: frameCanon,
		roofColor:     roofColor,
		roofColorHex:  roofCanon,
		glowColor:     glowColor,
		glowColorHex:  glowCanon,
		seed:          opts.Seed,
	}, nil
}

// BuildMeshBusstop builds a grounded multi-material procedural bus stop shelter or transit signpost.
func BuildMeshBusstop(opts MeshBusstopOptions) (*scenemodel.Built, MeshBusstopReport, error) {
	cfg, err := mbstNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBusstopReport{}, err
	}

	rng := mbstNewRNG(cfg.seed)
	frame := &mbstBuilder{}
	roof := &mbstBuilder{}
	accent := &mbstBuilder{}
	glass := &mbstBuilder{}
	glow := &mbstBuilder{}

	switch cfg.style {
	case "modern":
		mbstBuildModern(cfg, rng, frame, roof, accent, glass, glow)
	case "rural":
		mbstBuildRural(cfg, rng, frame, roof, accent, glass, glow)
	case "retro":
		mbstBuildRetro(cfg, rng, frame, roof, accent, glass, glow)
	case "cyberpunk":
		mbstBuildCyberpunk(cfg, rng, frame, roof, accent, glass, glow)
	case "signpost":
		mbstBuildSignpost(cfg, rng, frame, roof, accent, glass, glow)
	}

	builders := []*mbstBuilder{frame, roof, accent, glass, glow}
	bMin, bMax, ok := mbstCombinedBounds(builders...)
	if !ok {
		return nil, MeshBusstopReport{}, fmt.Errorf("gen mesh busstop: style %q produced empty geometry", cfg.style)
	}

	// Ground strictly at Y = 0.
	if bMin[1] != 0 {
		shiftY := -bMin[1]
		for _, b := range builders {
			b.TranslateY(shiftY)
		}
		bMin, bMax, _ = mbstCombinedBounds(builders...)
	}
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	frameMat, roofMat, accentMat, glassMat, glowMat := mbstBuildMaterials(cfg)

	type mbstLayer struct {
		buf *mbstBuilder
		mat scenemodel.Material
	}
	layers := []mbstLayer{
		{frame, frameMat},
		{roof, roofMat},
		{accent, accentMat},
		{glass, glassMat},
		{glow, glowMat},
	}

	var (
		parts      []scenemodel.Part
		totalVerts int
		totalTris  int
	)
	nextID := uint32(1)
	for _, layer := range layers {
		if len(layer.buf.pos) == 0 || len(layer.buf.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       layer.buf.ToMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   layer.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(layer.buf.idx) / 3
		nextID++
	}

	nodeName := "busstop_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshBusstopReport{}, fmt.Errorf("gen mesh busstop: attach node: %w", err)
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

	rep := MeshBusstopReport{
		Style:      cfg.style,
		Width:      cfg.width,
		Depth:      cfg.depth,
		Height:     cfg.height,
		Bench:      cfg.bench,
		Lit:        cfg.lit,
		FrameColor: cfg.frameColorHex,
		RoofColor:  cfg.roofColorHex,
		GlowColor:  cfg.glowColorHex,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mbstCleanVec3(bMin),
		BoundsMax:  mbstCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBusstopGLB generates a bus stop shelter mesh and writes it atomically to outPath.
func WriteMeshBusstopGLB(outPath string, opts MeshBusstopOptions) (MeshBusstopReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBusstopReport{}, errors.New("gen mesh busstop: output path is required")
	}

	built, rep, err := BuildMeshBusstop(opts)
	if err != nil {
		return MeshBusstopReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBusstopReport{}, fmt.Errorf("gen mesh busstop: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBusstopReport{}, fmt.Errorf("gen mesh busstop: mkdir: %w", err)
	}
	if err := mbstWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBusstopReport{}, fmt.Errorf("gen mesh busstop: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbstBuildMaterials(cfg mbstNormalizedOpts) (
	frameMat, roofMat, accentMat, glassMat, glowMat scenemodel.Material,
) {
	frameMetallic := float32(0.76)
	frameRoughness := float32(0.35)
	roofMetallic := float32(0.70)
	roofRoughness := float32(0.38)
	accentColor := [3]float64{0.34, 0.22, 0.13} // warm bench wood
	accentMetallic := float32(0.0)
	accentRoughness := float32(0.68)
	glassTint := [3]float64{0.72, 0.86, 0.92}
	glassAlpha := float32(0.34)
	glowStrength := 2.4

	switch cfg.style {
	case "rural":
		frameMetallic = 0.0
		frameRoughness = 0.78
		roofMetallic = 0.0
		roofRoughness = 0.84
		accentColor = [3]float64{0.36, 0.35, 0.33} // stone footing & weathered timber accent
		accentRoughness = 0.86
		glowStrength = 1.9
	case "retro":
		frameMetallic = 0.0
		frameRoughness = 0.85
		roofMetallic = 0.65
		roofRoughness = 0.44
		accentColor = [3]float64{0.38, 0.22, 0.11} // mid-century teak bench slats
		accentRoughness = 0.62
		glassTint = [3]float64{0.78, 0.86, 0.82}
		glowStrength = 2.0
	case "cyberpunk":
		frameMetallic = 0.86
		frameRoughness = 0.28
		roofMetallic = 0.76
		roofRoughness = 0.32
		accentColor = [3]float64{0.10, 0.12, 0.16} // armored dark metal trim
		accentMetallic = 0.82
		accentRoughness = 0.30
		glassTint = [3]float64{0.20, 0.65, 0.85}
		glassAlpha = 0.38
		glowStrength = 3.2
	case "signpost":
		frameMetallic = 0.65
		frameRoughness = 0.38
		roofMetallic = 0.25
		roofRoughness = 0.42
		accentColor = [3]float64{0.42, 0.42, 0.40} // concrete footing + wood seat
		accentRoughness = 0.78
		glowStrength = 2.0
	}

	frameMat = scenemodel.Material{
		Name: "busstop_frame",
		BaseColor: math3d.Vec4{
			X: float32(cfg.frameColor[0]),
			Y: float32(cfg.frameColor[1]),
			Z: float32(cfg.frameColor[2]),
			W: 1.0,
		},
		Metallic:  frameMetallic,
		Roughness: frameRoughness,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	roofMat = scenemodel.Material{
		Name: "busstop_roof",
		BaseColor: math3d.Vec4{
			X: float32(cfg.roofColor[0]),
			Y: float32(cfg.roofColor[1]),
			Z: float32(cfg.roofColor[2]),
			W: 1.0,
		},
		Metallic:  roofMetallic,
		Roughness: roofRoughness,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	accentMat = scenemodel.Material{
		Name: "busstop_accent",
		BaseColor: math3d.Vec4{
			X: float32(accentColor[0]),
			Y: float32(accentColor[1]),
			Z: float32(accentColor[2]),
			W: 1.0,
		},
		Metallic:  accentMetallic,
		Roughness: accentRoughness,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	glassMat = scenemodel.Material{
		Name: "busstop_glass",
		BaseColor: math3d.Vec4{
			X: float32(glassTint[0]),
			Y: float32(glassTint[1]),
			Z: float32(glassTint[2]),
			W: glassAlpha,
		},
		Metallic:    0.0,
		Roughness:   0.08,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	glowBase := cfg.glowColor
	emissive := math3d.Vec3{}
	glowRough := float32(0.16)
	if cfg.lit {
		emissive = math3d.Vec3{
			X: float32(cfg.glowColor[0] * glowStrength),
			Y: float32(cfg.glowColor[1] * glowStrength),
			Z: float32(cfg.glowColor[2] * glowStrength),
		}
	} else {
		// Unlit panel appears as a muted frosted glass/acrylic diffuser.
		glowBase = [3]float64{
			0.18 + 0.25*cfg.glowColor[0],
			0.18 + 0.25*cfg.glowColor[1],
			0.18 + 0.25*cfg.glowColor[2],
		}
		glowRough = 0.38
	}

	glowMat = scenemodel.Material{
		Name: "busstop_glow",
		BaseColor: math3d.Vec4{
			X: float32(glowBase[0]),
			Y: float32(glowBase[1]),
			Z: float32(glowBase[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: glowRough,
		Emissive:  emissive,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return frameMat, roofMat, accentMat, glassMat, glowMat
}

// -----------------------------------------------------------------------------
// Style 1: Modern urban steel-and-glass bus shelter
// -----------------------------------------------------------------------------

func mbstBuildModern(cfg mbstNormalizedOpts, rng *mbstRNG, frame, roof, accent, glass, glow *mbstBuilder) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5
	rearZ := -halfD + 0.14
	postR := mbstClamp(math.Min(w, h)*0.022, 0.032, 0.055)
	roofThick := mbstClamp(h*0.032, 0.06, 0.10)
	roofBaseY := h - roofThick*1.6

	// Subtle deterministic seed variation for ad-box side (+1 right or -1 left) and canopy arch.
	adSide := 1.0
	if rng.Intn(2) == 1 {
		adSide = -1.0
	}
	archRise := 0.06 + rng.Float64()*0.04

	// Rear structural columns (3 posts along the rear line) with grounded base plates.
	rearXs := []float64{-halfW + 0.16, 0, halfW - 0.16}
	for _, x := range rearXs {
		accent.AddBox(x, 0.015, rearZ, postR*3.4, 0.03, postR*3.4)
		frame.AddPrism(x, rearZ, 0.03, roofBaseY, postR, postR*0.95, 12, 0, true, true)
		// Cantilevered steel roof bracket arm extending forward from each rear column.
		frame.AddRotatedBox(x, roofBaseY-0.02, 0.02, postR*1.6, 0.06, d*0.88, -0.04, 0, 0)
	}

	// Curved/sloped cantilevered canopy roof built from segmented arched slats + side fascia.
	const roofSegs = 6
	roofW := w + 0.24
	for i := 0; i < roofSegs; i++ {
		t0 := float64(i) / float64(roofSegs)
		t1 := float64(i+1) / float64(roofSegs)
		tm := 0.5 * (t0 + t1)
		z0 := -halfD - 0.06 + t0*(d+0.20)
		z1 := -halfD - 0.06 + t1*(d+0.20)
		zm := 0.5 * (z0 + z1)
		segD := (z1 - z0) * 1.03

		// Gentle convex arch higher near the front-middle, sloping slightly down to rear drainage.
		y0 := roofBaseY + archRise*math.Sin(t0*math.Pi) + 0.06*t0
		y1 := roofBaseY + archRise*math.Sin(t1*math.Pi) + 0.06*t1
		ym := 0.5*(y0+y1) + roofThick*0.5
		pitch := -math.Atan2(y1-y0, z1-z0)
		_ = tm
		roof.AddRotatedBox(0, ym, zm, roofW, roofThick, segD, pitch, 0, 0)
	}
	// Front and rear slim fascia trim bars.
	frame.AddBox(0, roofBaseY+0.06+roofThick*0.4, halfD+0.14, roofW+0.02, roofThick*1.15, 0.05)
	frame.AddBox(0, roofBaseY+roofThick*0.4, -halfD-0.06, roofW+0.02, roofThick*1.15, 0.05)

	// Overhead LED ceiling light strip under the canopy.
	glow.addBoxUV01(0, roofBaseY-0.015, -0.05, w*0.72, 0.024, 0.12)

	// Rear horizontal glazing rails (top and bottom) and 2 translucent glass windscreens.
	glassBottomY := 0.22
	glassTopY := roofBaseY - 0.14
	glassH := math.Max(0.4, glassTopY-glassBottomY)
	glassMidY := 0.5 * (glassBottomY + glassTopY)
	frame.AddBox(0, glassBottomY, rearZ, w-0.32, 0.045, 0.05)
	frame.AddBox(0, glassTopY, rearZ, w-0.32, 0.045, 0.05)

	paneW := (w-0.32)*0.5 - postR*1.4
	glass.addBoxUV01(-halfW*0.5+0.08, glassMidY, rearZ, paneW, glassH-0.05, 0.016)
	glass.addBoxUV01(halfW*0.5-0.08, glassMidY, rearZ, paneW, glassH-0.05, 0.016)

	// Opposite side windscreen glass panel.
	openSideX := -adSide * (halfW - 0.16)
	sideFrontZ := halfD - 0.22
	accent.AddBox(openSideX, 0.015, sideFrontZ, postR*3.2, 0.03, postR*3.2)
	frame.AddPrism(openSideX, sideFrontZ, 0.03, roofBaseY, postR*0.9, postR*0.85, 12, 0, true, true)
	sideSpan := math.Max(0.3, sideFrontZ-rearZ)
	sideMidZ := 0.5 * (rearZ + sideFrontZ)
	frame.AddBox(openSideX, glassBottomY, sideMidZ, 0.045, 0.045, sideSpan)
	frame.AddBox(openSideX, glassTopY, sideMidZ, 0.045, 0.045, sideSpan)
	glass.addBoxUV01(openSideX, glassMidY, sideMidZ, 0.016, glassH-0.05, sideSpan-postR*2.2)

	// Illuminated side ad-lightbox cabinet with exact [0, 1]^2 UVs on both glowing faces.
	adX := adSide * (halfW - 0.16)
	adThick := 0.18
	adDepth := math.Min(d*0.76, 1.24)
	adH := math.Min(roofBaseY-0.22, 1.88)
	adBaseY := 0.18
	adMidY := adBaseY + adH*0.5
	adMidZ := rearZ + adDepth*0.5 + 0.08

	// Lightbox plinth leg & perimeter steel frame.
	accent.AddBox(adX, adBaseY*0.5, adMidZ, adThick*1.15, adBaseY, adDepth*0.82)
	frame.AddBox(adX, adBaseY+0.045, adMidZ, adThick, 0.09, adDepth)
	frame.AddBox(adX, adBaseY+adH-0.045, adMidZ, adThick, 0.09, adDepth)
	frame.AddBox(adX, adMidY, adMidZ-adDepth*0.5+0.045, adThick, adH, 0.09)
	frame.AddBox(adX, adMidY, adMidZ+adDepth*0.5-0.045, adThick, adH, 0.09)
	// Inner glowing poster box (exact [0, 1]^2 UV on every face).
	glow.addBoxUV01(adX, adMidY, adMidZ, adThick-0.025, adH-0.16, adDepth-0.16)

	// Integrated waiting bench inside the shelter.
	if cfg.bench {
		benchW := w * 0.56
		benchX := -adSide * (w * 0.08)
		benchZ := rearZ + 0.34
		seatY := 0.45
		// Two cantilevered steel leg supports grounded at Y = 0.
		for _, sx := range []float64{-benchW * 0.36, benchW * 0.36} {
			frame.AddBox(benchX+sx, seatY*0.5, benchZ, 0.055, seatY, 0.08)
			accent.AddBox(benchX+sx, 0.015, benchZ, 0.14, 0.03, 0.16)
			frame.AddBox(benchX+sx, seatY-0.03, benchZ, 0.045, 0.045, 0.40)
		}
		// 4 wooden/composite seat slats + 2 backrest slats.
		for i := 0; i < 4; i++ {
			sz := benchZ - 0.15 + float64(i)*0.10
			accent.AddBox(benchX, seatY+0.02, sz, benchW, 0.032, 0.075)
		}
		for i := 0; i < 2; i++ {
			by := seatY + 0.22 + float64(i)*0.12
			accent.AddRotatedBox(benchX, by, rearZ+0.13, benchW, 0.075, 0.028, 0.14, 0, 0)
		}
	}

	// Curbside route signpole next to the open end.
	poleX := -adSide * (halfW + 0.34)
	poleZ := halfD - 0.12
	poleH := h * 1.06
	accent.AddPrism(poleX, poleZ, 0, 0.08, 0.11, 0.09, 10, 0, true, true)
	frame.AddPrism(poleX, poleZ, 0.08, poleH, 0.032, 0.028, 12, 0, true, true)
	// Route sign header blade.
	frame.AddBox(poleX+adSide*0.18, poleH-0.22, poleZ, 0.42, 0.26, 0.04)
	glow.addBoxUV01(poleX+adSide*0.18, poleH-0.22, poleZ, 0.36, 0.20, 0.046)
	// Small timetable case on pole.
	frame.AddBox(poleX, 1.38, poleZ+0.055, 0.28, 0.42, 0.055)
	glow.addBoxUV01(poleX, 1.38, poleZ+0.065, 0.22, 0.36, 0.045)
}

// -----------------------------------------------------------------------------
// Style 2: Rural nostalgic wooden plank bus stop hut
// -----------------------------------------------------------------------------

func mbstBuildRural(cfg mbstNormalizedOpts, rng *mbstRNG, frame, roof, accent, glass, glow *mbstBuilder) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5
	eaveY := h * 0.76
	ridgeY := h
	postSize := mbstClamp(math.Min(w, h)*0.045, 0.09, 0.13)

	// 4 stone footing blocks grounded at Y = 0 and timber corner posts.
	corners := [][2]float64{
		{-halfW + postSize*0.6, -halfD + postSize*0.6},
		{halfW - postSize*0.6, -halfD + postSize*0.6},
		{-halfW + postSize*0.6, halfD - postSize*0.6},
		{halfW - postSize*0.6, halfD - postSize*0.6},
	}
	for _, c := range corners {
		accent.AddBox(c[0], 0.08, c[1], postSize*1.75, 0.16, postSize*1.75)
		frame.AddBox(c[0], 0.16+(eaveY-0.16)*0.5, c[1], postSize, eaveY-0.16, postSize)
	}
	// Timber deck/threshold planks along the base.
	accent.AddBox(0, 0.04, 0, w-0.06, 0.08, d-0.06)

	// Horizontal wooden plank rear wall with subtle deterministic plank relief.
	const plankRows = 9
	wallBottom := 0.10
	wallSpan := eaveY - wallBottom - 0.08
	plankH := wallSpan / float64(plankRows)
	for i := 0; i < plankRows; i++ {
		py := wallBottom + (float64(i)+0.5)*plankH
		jitterZ := (rng.Float64() - 0.5) * 0.008
		frame.AddBox(0, py, -halfD+0.07+jitterZ, w-postSize*1.3, plankH*0.92, 0.036)
	}

	// Side wooden plank wainscoting (lower half solid, upper half framed open window with mullions).
	halfWallRows := 5
	for _, side := range []float64{-1, 1} {
		sx := side * (halfW - 0.07)
		for i := 0; i < halfWallRows; i++ {
			py := wallBottom + (float64(i)+0.5)*plankH
			jitterX := (rng.Float64() - 0.5) * 0.008
			frame.AddBox(sx+jitterX, py, 0, 0.036, plankH*0.92, d-postSize*1.3)
		}
		// Window sill & top header rail on each side.
		sillY := wallBottom + float64(halfWallRows)*plankH + 0.025
		frame.AddBox(sx, sillY, 0, 0.08, 0.05, d-postSize*1.1)
		frame.AddBox(sx, eaveY-0.05, 0, postSize*0.9, 0.10, d)
		// Central wooden window mullion.
		frame.AddBox(sx, 0.5*(sillY+eaveY-0.05), 0, 0.045, eaveY-0.05-sillY, 0.045)
	}
	// Front & rear top eave header beams + diagonal knee braces.
	frame.AddBox(0, eaveY-0.05, halfD-postSize*0.6, w, 0.10, postSize*0.9)
	frame.AddBox(0, eaveY-0.05, -halfD+postSize*0.6, w, 0.10, postSize*0.9)
	for _, side := range []float64{-1, 1} {
		bx := side * (halfW - postSize*0.6 - 0.22)
		frame.AddRotatedBox(bx, eaveY-0.22, halfD-postSize*0.6, 0.34, 0.06, 0.06, 0, 0, side*0.78)
	}

	// Pitched gabled shingled roof with layered shingle courses and ridge cap.
	overhangX := 0.26
	overhangZ := 0.24
	roofW := w + overhangX*2
	slopeRun := halfD + overhangZ
	slopeRise := ridgeY - eaveY
	slopeLen := math.Hypot(slopeRun, slopeRise)
	slopeAngle := math.Atan2(slopeRise, slopeRun)

	for _, sideZ := range []float64{-1, 1} {
		// Main roof deck board.
		cz := sideZ * slopeRun * 0.5
		cy := eaveY + slopeRise*0.5
		roof.AddRotatedBox(0, cy, cz, roofW, 0.065, slopeLen, sideZ*slopeAngle, 0, 0)
		// 4 layered overlapping shingle courses for rich rural silhouette.
		const courses = 4
		for c := 0; c < courses; c++ {
			t := (float64(c) + 0.5) / float64(courses)
			sz := sideZ * (slopeRun * (1.0 - t))
			sy := eaveY + slopeRise*t + 0.045
			roof.AddRotatedBox(0, sy, sz, roofW+0.02, 0.032, slopeLen/float64(courses)*1.12, sideZ*slopeAngle, 0, 0)
		}
	}
	// Ridge cap beam.
	roof.AddBox(0, ridgeY+0.035, 0, roofW+0.04, 0.08, 0.12)
	// Triangular gable infill timbers on left and right sides (stepped horizontal gable boards).
	const gableSteps = 4
	for _, sideX := range []float64{-1, 1} {
		gx := sideX * (halfW - postSize*0.5)
		for s := 0; s < gableSteps; s++ {
			t := (float64(s) + 0.5) / float64(gableSteps)
			gy := eaveY + t*slopeRise*0.92
			spanZ := d * (1.0 - t*0.88)
			frame.AddBox(gx, gy, 0, 0.05, slopeRise/float64(gableSteps), spanZ)
		}
	}

	// Small warm rustic lamp mounted under the front eave beam.
	frame.AddBox(0, eaveY-0.14, halfD-0.12, 0.18, 0.05, 0.18)
	glow.addBoxUV01(0, eaveY-0.22, halfD-0.12, 0.13, 0.12, 0.13)

	// Interior rustic wooden bench.
	if cfg.bench {
		benchW := w - postSize*3.2
		benchZ := -halfD + 0.36
		seatY := 0.44
		frame.AddBox(0, seatY, benchZ, benchW, 0.055, 0.38)
		for _, lx := range []float64{-benchW * 0.38, 0, benchW * 0.38} {
			frame.AddBox(lx, 0.08+(seatY-0.08)*0.5, benchZ, 0.075, seatY-0.08, 0.32)
		}
	}

	// Classic round countryside/Japanese bus-stop signpost next to the hut.
	signX := halfW + 0.42
	signZ := halfD - 0.14
	poleH := math.Min(h*0.96, 2.25)
	accent.AddPrism(signX, signZ, 0, 0.18, 0.19, 0.16, 8, math.Pi/8, true, true)
	frame.AddPrism(signX, signZ, 0.18, poleH-0.22, 0.032, 0.028, 12, 0, true, true)
	// Round bus-stop sign disc facing +Z/-Z.
	discR := 0.23
	discY := poleH - discR
	roof.addDiscZ(signX, discY, signZ, discR, 0.038, 20)
	glow.addDiscZ(signX, discY, signZ, discR*0.80, 0.044, 20)
	// Wooden timetable box mounted mid-pole.
	frame.AddBox(signX, 1.24, signZ+0.05, 0.28, 0.38, 0.06)
	glow.addBoxUV01(signX, 1.24, signZ+0.06, 0.22, 0.32, 0.048)
}

// -----------------------------------------------------------------------------
// Style 3: Retro mid-century concrete & corrugated-metal transit shelter
// -----------------------------------------------------------------------------

func mbstBuildRetro(cfg mbstNormalizedOpts, rng *mbstRNG, frame, roof, accent, glass, glow *mbstBuilder) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5
	slabH := 0.10
	roofY := h - 0.14

	// Grounded concrete foundation slab.
	frame.AddBox(0, slabH*0.5, 0, w+0.16, slabH, d+0.16)

	// Rear solid concrete wall up to transom height + upper horizontal glass transom strip.
	rearZ := -halfD + 0.12
	wallH := (roofY - slabH) * 0.74
	frame.AddBox(0, slabH+wallH*0.5, rearZ, w-0.12, wallH, 0.16)
	// Horizontal mid-century reveal bands on the concrete rear wall.
	accent.AddBox(0, slabH+wallH*0.45, rearZ+0.085, w-0.20, 0.045, 0.02)
	accent.AddBox(0, slabH+wallH, rearZ, w-0.08, 0.06, 0.20)
	// Upper transom glass pane between concrete wall and canopy roof.
	transomBottom := slabH + wallH + 0.03
	transomH := math.Max(0.20, roofY-0.06-transomBottom)
	glass.addBoxUV01(0, transomBottom+transomH*0.5, rearZ, w-0.28, transomH, 0.02)

	// Angled mid-century concrete wing-wall fins on left and right sides.
	finTilt := 0.10 + rng.Float64()*0.04
	for _, side := range []float64{-1, 1} {
		fx := side * (halfW - 0.09)
		finH := roofY - slabH
		// Tapered/angled wing-wall fin leaning outward slightly at the top.
		frame.AddRotatedBox(fx, slabH+finH*0.5, -0.04, 0.16, finH, d*0.86, 0, 0, -side*finTilt)
		// Decorative square breeze-block cutouts emulated with contrasting recessed/protruding ribs.
		for k := 0; k < 3; k++ {
			ry := slabH + finH*(0.30+float64(k)*0.22)
			accent.AddBox(fx-side*0.02, ry, halfD*0.26, 0.19, 0.05, 0.24)
		}
	}

	// Sloped corrugated-metal canopy roof (tilted up toward the front for mid-century flair).
	roofPitch := -0.09
	roofW := w + 0.36
	roofD := d + 0.34
	// Heavy side fascia beams.
	for _, side := range []float64{-1, 1} {
		frame.AddRotatedBox(side*(roofW*0.5-0.05), roofY+0.02, 0.06, 0.10, 0.14, roofD, roofPitch, 0, 0)
	}
	// Base roof sheet + corrugated metal ribs across the width.
	roof.AddRotatedBox(0, roofY+0.04, 0.06, roofW-0.12, 0.045, roofD, roofPitch, 0, 0)
	ribCount := int(math.Max(8, math.Round(roofW/0.22)))
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rx := -roofW*0.46 + t*(roofW*0.92)
		roof.AddRotatedBox(rx, roofY+0.075, 0.06, 0.075, 0.042, roofD+0.02, roofPitch, 0, 0)
	}

	// Recessed fluorescent tube fixture under the canopy.
	frame.AddBox(0, roofY-0.04, -0.04, w*0.64, 0.04, 0.16)
	glow.addBoxUV01(0, roofY-0.065, -0.04, w*0.58, 0.03, 0.11)

	// Slatted wooden bench on concrete piers.
	if cfg.bench {
		benchW := w * 0.68
		benchZ := rearZ + 0.38
		seatY := slabH + 0.36
		for _, px := range []float64{-benchW * 0.38, benchW * 0.38} {
			frame.AddBox(px, slabH+(seatY-slabH)*0.5, benchZ, 0.12, seatY-slabH, 0.36)
		}
		for i := 0; i < 4; i++ {
			sz := benchZ - 0.15 + float64(i)*0.10
			accent.AddBox(0, seatY+0.02, sz, benchW, 0.036, 0.072)
		}
		for i := 0; i < 2; i++ {
			by := seatY + 0.20 + float64(i)*0.12
			accent.AddRotatedBox(0, by, rearZ+0.13, benchW, 0.08, 0.032, 0.12, 0, 0)
		}
	}

	// Mid-century rectangular route pylon beside the shelter.
	pylonX := halfW + 0.38
	pylonZ := halfD - 0.14
	pylonH := h * 0.96
	frame.AddBox(pylonX, pylonH*0.5, pylonZ, 0.22, pylonH, 0.12)
	roof.AddBox(pylonX, pylonH+0.03, pylonZ, 0.28, 0.06, 0.16)
	glow.addBoxUV01(pylonX, pylonH*0.62, pylonZ+0.055, 0.16, 0.54, 0.03)
}

// -----------------------------------------------------------------------------
// Style 4: Cyberpunk dark-alloy cantilevered hover-bus shelter
// -----------------------------------------------------------------------------

func mbstBuildCyberpunk(cfg mbstNormalizedOpts, rng *mbstRNG, frame, roof, accent, glass, glow *mbstBuilder) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	halfW := w * 0.5
	halfD := d * 0.5
	rearZ := -halfD + 0.18
	roofY := h - 0.18

	holoSide := 1.0
	if rng.Intn(2) == 1 {
		holoSide = -1.0
	}

	// Armored base plinths and angled C-frame dark-alloy structural ribs.
	ribXs := []float64{-halfW + 0.22, 0, halfW - 0.22}
	for _, rx := range ribXs {
		// Heavy chamfered base block grounded at Y = 0.
		accent.AddBox(rx, 0.06, rearZ+0.06, 0.28, 0.12, 0.42)
		// Lower forward-leaning spine strut.
		frame.AddRotatedBox(rx, h*0.30, rearZ-0.02, 0.14, h*0.56, 0.18, 0.12, 0, 0)
		// Upper reverse-cantilevered spine strut.
		frame.AddRotatedBox(rx, h*0.72, rearZ+0.04, 0.14, h*0.44, 0.18, -0.14, 0, 0)
		// Cantilevered upper wing arm reaching forward over the waiting zone.
		frame.AddRotatedBox(rx, roofY+0.02, 0.08, 0.12, 0.12, d*0.96, -0.08, 0, 0)
	}

	// Faceted cantilevered composite canopy roof.
	roofW := w + 0.34
	roof.AddRotatedBox(0, roofY+0.08, 0.04, roofW, 0.09, d*0.92, -0.07, 0, 0)
	// Raised central aero-fin on top of the canopy.
	accent.AddRotatedBox(0, roofY+0.15, -0.08, roofW*0.72, 0.06, d*0.42, -0.07, 0, 0)

	// Angled neon roof edge strips (front, left, right).
	glow.addBoxUV01(0, roofY+0.11, halfD+0.02, roofW+0.04, 0.042, 0.045)
	for _, side := range []float64{-1, 1} {
		glow.AddRotatedBox(side*(roofW*0.5+0.01), roofY+0.08, 0.04, 0.04, 0.045, d*0.92, -0.07, 0, 0)
	}

	// Tinted cyber-glass rear panels with angled alloy framing.
	glassBottom := 0.26
	glassTop := roofY - 0.16
	glassH := math.Max(0.4, glassTop-glassBottom)
	glassMidY := 0.5 * (glassBottom + glassTop)
	accent.AddBox(0, glassBottom, rearZ+0.02, w-0.36, 0.06, 0.08)
	accent.AddBox(0, glassTop, rearZ+0.02, w-0.36, 0.06, 0.08)
	paneW := (w-0.44)*0.5 - 0.08
	glass.addBoxUV01(-halfW*0.46, glassMidY, rearZ+0.02, paneW, glassH-0.06, 0.02)
	glass.addBoxUV01(halfW*0.46, glassMidY, rearZ+0.02, paneW, glassH-0.06, 0.02)

	// Glowing holographic route timetable panel (center-mounted floating holo-display, [0, 1]^2 UV).
	holoW := math.Min(w*0.36, 1.15)
	holoH := math.Min(glassH*0.58, 0.88)
	holoY := glassMidY + 0.08
	frame.AddBox(0, holoY-holoH*0.5-0.045, rearZ+0.14, holoW+0.08, 0.05, 0.08)
	frame.AddBox(0, holoY+holoH*0.5+0.045, rearZ+0.14, holoW+0.08, 0.05, 0.08)
	glow.addBoxUV01(0, holoY, rearZ+0.15, holoW, holoH, 0.024)

	// Side vertical holographic ad pylon.
	pylonX := holoSide * (halfW + 0.18)
	pylonZ := 0.14
	pylonH := h * 0.88
	accent.AddBox(pylonX, 0.08, pylonZ, 0.26, 0.16, 0.62)
	frame.AddBox(pylonX, pylonH*0.5, pylonZ-0.26, 0.14, pylonH, 0.08)
	frame.AddBox(pylonX, pylonH*0.5, pylonZ+0.26, 0.14, pylonH, 0.08)
	frame.AddBox(pylonX, pylonH-0.04, pylonZ, 0.16, 0.08, 0.60)
	glow.addBoxUV01(pylonX, 0.16+(pylonH-0.24)*0.5, pylonZ, 0.09, pylonH-0.28, 0.44)

	// Minimalist cantilevered dark-alloy perch bench with under-seat neon accent strip.
	if cfg.bench {
		benchW := w * 0.58
		benchZ := rearZ + 0.36
		seatY := 0.48
		for _, sx := range []float64{-benchW * 0.34, benchW * 0.34} {
			frame.AddRotatedBox(sx, seatY*0.5, benchZ-0.06, 0.08, seatY, 0.12, -0.18, 0, 0)
			accent.AddBox(sx, 0.02, benchZ-0.10, 0.18, 0.04, 0.24)
		}
		frame.AddRotatedBox(0, seatY+0.02, benchZ, benchW, 0.055, 0.34, 0.08, 0, 0)
		// Under-seat neon accent strip.
		glow.addBoxUV01(0, seatY-0.025, benchZ+0.12, benchW*0.86, 0.022, 0.028)
	}
}

// -----------------------------------------------------------------------------
// Style 5: Minimalist street-corner transit signpost
// -----------------------------------------------------------------------------

func mbstBuildSignpost(cfg mbstNormalizedOpts, rng *mbstRNG, frame, roof, accent, _ *mbstBuilder, glow *mbstBuilder) {
	w, h := cfg.width, cfg.height
	poleH := math.Max(h, 2.2)
	poleX := 0.0
	if cfg.bench {
		// Offset pole slightly so pole + standalone waiting bench are balanced around X = 0.
		poleX = -math.Min(w*0.28, 0.85)
	}

	// Grounded concrete plinth + stepped cast-iron collar.
	accent.AddPrism(poleX, 0, 0, 0.14, 0.18, 0.15, 10, 0, true, true)
	frame.AddPrism(poleX, 0, 0.14, 0.28, 0.095, 0.065, 12, 0, true, true)
	// Main vertical transit pole with decorative mid collar.
	frame.AddPrism(poleX, 0, 0.28, poleH, 0.036, 0.032, 14, 0, true, true)
	frame.AddPrism(poleX, 0, 1.05, 1.11, 0.048, 0.048, 14, 0, true, true)
	// Decorative finial cap.
	roof.AddPrism(poleX, 0, poleH, poleH+0.08, 0.048, 0.015, 12, 0, true, true)

	// Top circular route emblem disc.
	discR := 0.24
	discY := poleH - discR - 0.04
	roof.addDiscZ(poleX, discY, 0, discR, 0.042, 24)
	glow.addDiscZ(poleX, discY, 0, discR*0.78, 0.048, 24)

	// Rectangular street/route sign blades extending from the pole.
	bladeAngle := (rng.Float64() - 0.5) * 0.25
	bladeY1 := discY - discR - 0.18
	frame.AddRotatedBox(poleX+0.26, bladeY1, 0, 0.54, 0.18, 0.036, 0, bladeAngle, 0)
	glow.AddRotatedBox(poleX+0.26, bladeY1, 0, 0.46, 0.12, 0.042, 0, bladeAngle, 0)

	bladeY2 := bladeY1 - 0.22
	frame.AddRotatedBox(poleX-0.20, bladeY2, 0, 0.42, 0.14, 0.032, 0, -bladeAngle*0.7, 0)

	// Mid-height illuminated timetable display box ([0, 1]^2 UV).
	ttY := math.Min(1.32, bladeY2-0.34)
	if ttY < 0.92 {
		ttY = 0.92
	}
	frame.AddBox(poleX, ttY, 0.065, 0.34, 0.48, 0.075)
	glow.addBoxUV01(poleX, ttY, 0.078, 0.27, 0.40, 0.058)

	// Standalone small street-corner waiting bench beside the signpost.
	if cfg.bench {
		benchW := mbstClamp(w*0.48, 1.1, 1.8)
		benchX := poleX + 0.42 + benchW*0.5
		seatY := 0.45
		for _, lx := range []float64{-benchW * 0.38, benchW * 0.38} {
			frame.AddBox(benchX+lx, seatY*0.5, 0, 0.055, seatY, 0.38)
			accent.AddBox(benchX+lx, 0.015, 0, 0.12, 0.03, 0.44)
			frame.AddBox(benchX+lx, seatY+0.22, -0.18, 0.045, 0.44, 0.045)
		}
		for i := 0; i < 3; i++ {
			sz := -0.12 + float64(i)*0.12
			accent.AddBox(benchX, seatY+0.02, sz, benchW, 0.034, 0.09)
		}
		accent.AddRotatedBox(benchX, seatY+0.30, -0.16, benchW, 0.14, 0.032, 0.10, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Mesh builder primitives (grounded, outward unit normals, clean UVs)
// -----------------------------------------------------------------------------

type mbstBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbstBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	nn := mbstVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mbstBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mbstBuilder) AddQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	v0 := b.AddVert(p0, n, uv0[0], uv0[1])
	v1 := b.AddVert(p1, n, uv1[0], uv1[1])
	v2 := b.AddVert(p2, n, uv2[0], uv2[1])
	v3 := b.AddVert(p3, n, uv3[0], uv3[1])
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mbstBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.addBoxInternal(cx, cy, cz, sx, sy, sz, 0, 0, 0, false)
}

func (b *mbstBuilder) addBoxUV01(cx, cy, cz, sx, sy, sz float64) {
	b.addBoxInternal(cx, cy, cz, sx, sy, sz, 0, 0, 0, true)
}

func (b *mbstBuilder) AddRotatedBox(cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	b.addBoxInternal(cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ, false)
}

func (b *mbstBuilder) addBoxInternal(cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64, unitUV bool) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xformP := func(x, y, z float64) [3]float64 {
		p := mbstRotateXYZ([3]float64{x, y, z}, rotX, rotY, rotZ)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	xformN := func(nx, ny, nz float64) [3]float64 {
		return mbstVecNorm(mbstRotateXYZ([3]float64{nx, ny, nz}, rotX, rotY, rotZ))
	}
	uvPair := func(u, v float64) (float64, float64) {
		if unitUV {
			return 1, 1
		}
		return u, v
	}

	type faceSpec struct {
		pts [4][3]float64
		n   [3]float64
		u   float64
		v   float64
	}
	faces := []faceSpec{
		// +Z front
		{
			pts: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   [3]float64{0, 0, 1}, u: sx, v: sy,
		},
		// -Z back
		{
			pts: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   [3]float64{0, 0, -1}, u: sx, v: sy,
		},
		// +X right
		{
			pts: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   [3]float64{1, 0, 0}, u: sz, v: sy,
		},
		// -X left
		{
			pts: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   [3]float64{-1, 0, 0}, u: sz, v: sy,
		},
		// +Y top
		{
			pts: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   [3]float64{0, 1, 0}, u: sx, v: sz,
		},
		// -Y bottom
		{
			pts: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   [3]float64{0, -1, 0}, u: sx, v: sz,
		},
	}

	for _, f := range faces {
		um, vm := uvPair(f.u, f.v)
		b.AddQuad(
			xformP(f.pts[0][0], f.pts[0][1], f.pts[0][2]),
			xformP(f.pts[1][0], f.pts[1][1], f.pts[1][2]),
			xformP(f.pts[2][0], f.pts[2][1], f.pts[2][2]),
			xformP(f.pts[3][0], f.pts[3][1], f.pts[3][2]),
			xformN(f.n[0], f.n[1], f.n[2]),
			[2]float64{0, 0}, [2]float64{um, 0}, [2]float64{um, vm}, [2]float64{0, vm},
		)
	}
}

func (b *mbstBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, segs int, phase float64, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := phase + t0*2.0*math.Pi
		a1 := phase + t1*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := mbstVecNorm([3]float64{c0 * dy, dr, s0 * dy})
		n1 := mbstVecNorm([3]float64{c1 * dy, dr, s1 * dy})

		v00 := b.AddVert(p00, n0, t0, 0)
		v10 := b.AddVert(p10, n1, t1, 0)
		v11 := b.AddVert(p11, n1, t1, 1)
		v01 := b.AddVert(p01, n0, t0, 1)
		// Outward winding when sweeping a0 -> a1 in XZ plane (clockwise from +Y, so outward is v00, v01, v11).
		b.AddTri(v00, v01, v11)
		b.AddTri(v00, v11, v10)
	}

	if capBottom && r0 > 0 {
		center := b.AddVert([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := phase + float64(i)/float64(segs)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*c, y0, cz + r0*s}, [3]float64{0, -1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if capTop && r1 > 0 {
		center := b.AddVert([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := phase + float64(i)/float64(segs)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, [3]float64{0, 1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

// addDiscZ builds a circular bus-stop sign disc centered at (cx, cy, cz) facing +Z and -Z with [0, 1]^2 face UVs.
func (b *mbstBuilder) addDiscZ(cx, cy, cz, radius, thickness float64, segs int) {
	if radius <= 0 || thickness <= 0 || segs < 6 {
		return
	}
	hz := thickness * 0.5
	zFront := cz + hz
	zBack := cz - hz

	// Front face (+Z)
	cf := b.AddVert([3]float64{cx, cy, zFront}, [3]float64{0, 0, 1}, 0.5, 0.5)
	frontRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		a := float64(i) / float64(segs) * 2.0 * math.Pi
		c, s := math.Cos(a), math.Sin(a)
		frontRing[i] = b.AddVert([3]float64{cx + radius*c, cy + radius*s, zFront}, [3]float64{0, 0, 1}, 0.5+0.5*c, 0.5+0.5*s)
	}
	for i := 0; i < segs; i++ {
		b.AddTri(cf, frontRing[i], frontRing[(i+1)%segs])
	}

	// Back face (-Z)
	cb := b.AddVert([3]float64{cx, cy, zBack}, [3]float64{0, 0, -1}, 0.5, 0.5)
	backRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		a := float64(i) / float64(segs) * 2.0 * math.Pi
		c, s := math.Cos(a), math.Sin(a)
		backRing[i] = b.AddVert([3]float64{cx + radius*c, cy + radius*s, zBack}, [3]float64{0, 0, -1}, 0.5-0.5*c, 0.5+0.5*s)
	}
	for i := 0; i < segs; i++ {
		b.AddTri(cb, backRing[(i+1)%segs], backRing[i])
	}

	// Cylindrical rim
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		n0 := [3]float64{c0, s0, 0}
		n1 := [3]float64{c1, s1, 0}

		vf0 := b.AddVert([3]float64{cx + radius*c0, cy + radius*s0, zFront}, n0, t0, 1)
		vf1 := b.AddVert([3]float64{cx + radius*c1, cy + radius*s1, zFront}, n1, t1, 1)
		vb1 := b.AddVert([3]float64{cx + radius*c1, cy + radius*s1, zBack}, n1, t1, 0)
		vb0 := b.AddVert([3]float64{cx + radius*c0, cy + radius*s0, zBack}, n0, t0, 0)
		b.AddTri(vb0, vf1, vf0)
		b.AddTri(vb0, vb1, vf1)
	}
}

func (b *mbstBuilder) TranslateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mbstBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

// -----------------------------------------------------------------------------
// Math, RNG, color, bounds, and atomic file helpers
// -----------------------------------------------------------------------------

type mbstRNG struct {
	state uint64
}

func mbstNewRNG(seed int64) *mbstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbstRNG{state: s}
}

func (r *mbstRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbstRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbstRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextUint64() % uint64(n))
}

func mbstRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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
	return [3]float64{x, y, z}
}

func mbstVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbstCombinedBounds(builders ...*mbstBuilder) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, b := range builders {
		for _, p := range b.pos {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mbstParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mbstSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mbstSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mbstSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mbstSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbstCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mbstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbusstop-*.tmp")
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
