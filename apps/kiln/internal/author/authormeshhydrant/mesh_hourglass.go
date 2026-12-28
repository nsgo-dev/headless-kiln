package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhrgDefaultStyle    = "brass"
	mhrgDefaultProgress = 0.35
	mhrgDefaultPillars  = 4
	mhrgMinPillars      = 3
	mhrgMaxPillars      = 6

	mhrgDefaultGlassColor = "#cfe8f5"
	mhrgGlowStrength      = 2.2
)

// MeshHourglassOptions configures BuildMeshHourglass and WriteMeshHourglassGLB.
type MeshHourglassOptions struct {
	Style      string
	Height     float64
	Progress   float64
	Pillars    int
	Glow       bool
	GlowSet    bool
	FrameColor string
	SandColor  string
	GlassColor string
}

// DefaultMeshHourglassOptions returns the default procedural hourglass prop options.
func DefaultMeshHourglassOptions() MeshHourglassOptions {
	return MeshHourglassOptions{
		Style:      mhrgDefaultStyle,
		Height:     0,
		Progress:   mhrgDefaultProgress,
		Pillars:    mhrgDefaultPillars,
		Glow:       false,
		GlowSet:    false,
		FrameColor: "",
		SandColor:  "",
		GlassColor: mhrgDefaultGlassColor,
	}
}

// MeshHourglassReport summarizes a BuildMeshHourglass or WriteMeshHourglassGLB run.
type MeshHourglassReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	Progress   float64    `json:"progress"`
	Pillars    int        `json:"pillars"`
	Glow       bool       `json:"glow"`
	FrameColor string     `json:"frameColor"`
	SandColor  string     `json:"sandColor"`
	GlassColor string     `json:"glassColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhrgNormalizedOpts struct {
	style         string
	height        float64
	progress      float64
	pillars       int
	glow          bool
	frameColor    [3]float64
	frameColorHex string
	sandColor     [3]float64
	sandColorHex  string
	glassColor    [3]float64
	glassColorHex string
}

func mhrgDefaultHeightForStyle(style string) float64 {
	if style == "giant" {
		return 2.2
	}
	return 0.28
}

func mhrgDefaultFrameColorForStyle(style string) string {
	switch style {
	case "wood":
		return "#5c3a21"
	case "gothic":
		return "#2a2c32"
	case "giant":
		return "#4e4439"
	case "modern":
		return "#c0c6cc"
	default:
		return "#b88a3b"
	}
}

func mhrgDefaultSandColorForStyle(style string) string {
	switch style {
	case "wood":
		return "#e6cfa0"
	case "gothic":
		return "#52e5ff"
	case "giant":
		return "#c89d5c"
	case "modern":
		return "#e8e0cf"
	default:
		return "#d9b978"
	}
}

func mhrgNormalizeOptions(opts MeshHourglassOptions) (mhrgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhrgDefaultStyle
	}
	switch style {
	case "brass", "wood", "gothic", "giant", "modern":
	default:
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: unsupported style %q (want brass, wood, gothic, giant, or modern)", opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mhrgDefaultHeightForStyle(style)
	}

	progress := opts.Progress
	if math.IsNaN(progress) || math.IsInf(progress, 0) || progress < 0 || progress > 1 {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: progress must be between 0 and 1, got %v", opts.Progress)
	}

	pillars := opts.Pillars
	if pillars == 0 {
		pillars = mhrgDefaultPillars
	}
	if pillars < mhrgMinPillars || pillars > mhrgMaxPillars {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: pillars must be between %d and %d, got %d", mhrgMinPillars, mhrgMaxPillars, pillars)
	}

	glow := opts.Glow
	if !opts.GlowSet && style == "gothic" {
		glow = true
	}

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = mhrgDefaultFrameColorForStyle(style)
	}
	frameColor, frameCanon, err := mhrgParseHexColor(frameHex)
	if err != nil {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: invalid frame-color %q: %w", opts.FrameColor, err)
	}

	sandHex := strings.TrimSpace(opts.SandColor)
	if sandHex == "" {
		sandHex = mhrgDefaultSandColorForStyle(style)
	}
	sandColor, sandCanon, err := mhrgParseHexColor(sandHex)
	if err != nil {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: invalid sand-color %q: %w", opts.SandColor, err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = mhrgDefaultGlassColor
	}
	glassColor, glassCanon, err := mhrgParseHexColor(glassHex)
	if err != nil {
		return mhrgNormalizedOpts{}, fmt.Errorf("gen mesh hourglass: invalid glass-color %q: %w", opts.GlassColor, err)
	}

	return mhrgNormalizedOpts{
		style:         style,
		height:        height,
		progress:      progress,
		pillars:       pillars,
		glow:          glow,
		frameColor:    frameColor,
		frameColorHex: frameCanon,
		sandColor:     sandColor,
		sandColorHex:  sandCanon,
		glassColor:    glassColor,
		glassColorHex: glassCanon,
	}, nil
}

// BuildMeshHourglass builds a grounded multi-material procedural hourglass prop.
func BuildMeshHourglass(opts MeshHourglassOptions) (*scenemodel.Built, MeshHourglassReport, error) {
	cfg, err := mhrgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHourglassReport{}, err
	}

	frame := &mhrgBuilder{}
	plinth := &mhrgBuilder{}
	glass := &mhrgBuilder{}
	sand := &mhrgBuilder{}

	var bulbSpec mhrgBulbSpec
	reportedPillars := cfg.pillars

	switch cfg.style {
	case "brass":
		bulbSpec = mhrgBuildBrass(frame, cfg.pillars)
	case "wood":
		bulbSpec = mhrgBuildWood(frame, cfg.pillars)
	case "gothic":
		bulbSpec = mhrgBuildGothic(frame, cfg.pillars)
	case "giant":
		bulbSpec = mhrgBuildGiant(frame, plinth, cfg.pillars)
	case "modern":
		bulbSpec = mhrgBuildModern(frame)
		reportedPillars = 0
	}

	mhrgBuildGlass(glass, bulbSpec)
	mhrgBuildSand(sand, bulbSpec, cfg.progress)

	if len(frame.pos) == 0 || len(glass.pos) == 0 || len(sand.pos) == 0 {
		return nil, MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly to target height.
	allBuilders := []*mhrgBuilder{frame, glass, sand}
	if len(plinth.pos) > 0 {
		allBuilders = append(allBuilders, plinth)
	}
	bMin, bMax := mhrgCombinedBounds(allBuilders...)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	for _, b := range allBuilders {
		b.GroundAndScale(shiftY, scale)
	}

	bMin, bMax = mhrgCombinedBounds(allBuilders...)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	frameMat, plinthMat, glassMat, sandMat := mhrgBuildMaterials(cfg)

	parts := make([]scenemodel.Part, 0, 4)
	nextID := uint32(1)
	appendPart := func(b *mhrgBuilder, mat scenemodel.Material) {
		if len(b.pos) == 0 {
			return
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.ToMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		nextID++
	}
	appendPart(frame, frameMat)
	if len(plinth.pos) > 0 {
		appendPart(plinth, plinthMat)
	}
	appendPart(glass, glassMat)
	appendPart(sand, sandMat)

	nodeName := "hourglass_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: attach node: %w", err)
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

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := MeshHourglassReport{
		Style:      cfg.style,
		Height:     cfg.height,
		Progress:   cfg.progress,
		Pillars:    reportedPillars,
		Glow:       cfg.glow,
		FrameColor: cfg.frameColorHex,
		SandColor:  cfg.sandColorHex,
		GlassColor: cfg.glassColorHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mhrgCleanVec3(bMin),
		BoundsMax:  mhrgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHourglassGLB generates an hourglass prop mesh and writes it atomically to outPath.
func WriteMeshHourglassGLB(outPath string, opts MeshHourglassOptions) (MeshHourglassReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHourglassReport{}, errors.New("gen mesh hourglass: output path is required")
	}

	built, rep, err := BuildMeshHourglass(opts)
	if err != nil {
		return MeshHourglassReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: mkdir: %w", err)
	}
	if err := mhrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHourglassReport{}, fmt.Errorf("gen mesh hourglass: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhrgBuildMaterials(cfg mhrgNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	frameMetallic := float32(0.88)
	frameRoughness := float32(0.28)
	switch cfg.style {
	case "wood":
		frameMetallic = 0.05
		frameRoughness = 0.62
	case "gothic":
		frameMetallic = 0.82
		frameRoughness = 0.40
	case "giant":
		frameMetallic = 0.60
		frameRoughness = 0.52
	case "modern":
		frameMetallic = 0.90
		frameRoughness = 0.22
	}

	frameMat := scenemodel.Material{
		Name: "hourglass_frame",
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

	plinthMat := scenemodel.Material{
		Name: "hourglass_plinth",
		BaseColor: math3d.Vec4{
			X: float32(mhrgSRGBToLinear(0.35)),
			Y: float32(mhrgSRGBToLinear(0.36)),
			Z: float32(mhrgSRGBToLinear(0.38)),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: 0.86,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	glassMat := scenemodel.Material{
		Name: "hourglass_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: 0.30,
		},
		Metallic:    0.0,
		Roughness:   0.06,
		IOR:         1.52,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	sandRoughness := float32(0.88)
	var sandEmissive math3d.Vec3
	if cfg.glow {
		sandRoughness = 0.45
		sandEmissive = math3d.Vec3{
			X: float32(cfg.sandColor[0] * mhrgGlowStrength),
			Y: float32(cfg.sandColor[1] * mhrgGlowStrength),
			Z: float32(cfg.sandColor[2] * mhrgGlowStrength),
		}
	}
	sandMat := scenemodel.Material{
		Name: "hourglass_sand",
		BaseColor: math3d.Vec4{
			X: float32(cfg.sandColor[0]),
			Y: float32(cfg.sandColor[1]),
			Z: float32(cfg.sandColor[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: sandRoughness,
		Emissive:  sandEmissive,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return frameMat, plinthMat, glassMat, sandMat
}

// -----------------------------------------------------------------------------
// Dual-bulb glass & sand parametric specification (canonical units)
// -----------------------------------------------------------------------------

type mhrgBulbSpec struct {
	yBot       float64
	yTop       float64
	rNeck      float64
	rMax       float64
	rEnd       float64
	roundedCap bool
	radialSegs int
}

func mhrgBulbRadius(s, rNeck, rMax, rEnd float64) float64 {
	if s < 0 {
		s = -s
	}
	if s > 1 {
		s = 1
	}
	const belly = 0.62
	if s <= belly {
		t := s / belly
		w := 0.5 - 0.5*math.Cos(math.Pi*t)
		w = math.Pow(w, 0.85)
		return rNeck + (rMax-rNeck)*w
	}
	t := (s - belly) / (1.0 - belly)
	w := 0.5 - 0.5*math.Cos(math.Pi*t)
	return rMax - (rMax-rEnd)*w
}

func mhrgBuildGlass(b *mhrgBuilder, spec mhrgBulbSpec) {
	yMid := 0.5 * (spec.yBot + spec.yTop)
	halfH := 0.5 * (spec.yTop - spec.yBot)
	segs := spec.radialSegs
	if segs < 16 {
		segs = 28
	}

	const halfSteps = 18
	pts := make([]mhrgProfilePt, 0, 2*halfSteps+7)

	if spec.roundedCap {
		// Smooth blown-glass rounded bottom dome.
		const domeSteps = 4
		for i := 0; i < domeSteps; i++ {
			t := float64(i) / float64(domeSteps) // 0 at pole -> <1 at rim
			angle := t * (math.Pi * 0.5)
			r := spec.rEnd * math.Sin(angle)
			y := spec.yBot - spec.rEnd*0.18*(1.0-math.Cos(angle))
			if i == 0 {
				r = 0
			}
			pts = append(pts, mhrgProfilePt{r: r, y: y})
		}
	} else {
		pts = append(pts,
			mhrgProfilePt{r: 0, y: spec.yBot, sharp: true},
			mhrgProfilePt{r: spec.rEnd, y: spec.yBot, sharp: true},
		)
	}

	for i := -halfSteps; i <= halfSteps; i++ {
		u := float64(i) / float64(halfSteps)
		r := mhrgBulbRadius(u, spec.rNeck, spec.rMax, spec.rEnd)
		y := yMid + u*halfH
		pts = append(pts, mhrgProfilePt{r: r, y: y})
	}

	if spec.roundedCap {
		const domeSteps = 4
		for i := 1; i <= domeSteps; i++ {
			t := float64(i) / float64(domeSteps)
			angle := (1.0 - t) * (math.Pi * 0.5)
			r := spec.rEnd * math.Sin(angle)
			y := spec.yTop + spec.rEnd*0.18*(1.0-math.Cos(angle))
			if i == domeSteps {
				r = 0
			}
			pts = append(pts, mhrgProfilePt{r: r, y: y})
		}
	} else {
		pts = append(pts,
			mhrgProfilePt{r: spec.rEnd, y: spec.yTop, sharp: true},
			mhrgProfilePt{r: 0, y: spec.yTop, sharp: true},
		)
	}

	b.AddLathe(0, 0, pts, segs)
}

func mhrgBuildSand(b *mhrgBuilder, spec mhrgBulbSpec, progress float64) {
	yMid := 0.5 * (spec.yBot + spec.yTop)
	halfH := 0.5 * (spec.yTop - spec.yBot)
	segs := spec.radialSegs
	if segs < 16 {
		segs = 24
	}
	const inset = 0.88

	// 1. Upper bulb sand (when progress < 1).
	if progress < 1.0-1e-6 {
		rem := 1.0 - progress
		sBot := 0.025
		sTop := 0.14 + 0.68*math.Pow(rem, 0.55)
		if sTop <= sBot+0.04 {
			sTop = sBot + 0.04
		}

		const steps = 12
		pts := make([]mhrgProfilePt, 0, steps+6)
		yStart := yMid + sBot*halfH
		rStart := inset * mhrgBulbRadius(sBot, spec.rNeck, spec.rMax, spec.rEnd)
		pts = append(pts,
			mhrgProfilePt{r: 0, y: yStart, sharp: true},
			mhrgProfilePt{r: rStart, y: yStart, sharp: true},
		)
		for i := 1; i <= steps; i++ {
			t := float64(i) / float64(steps)
			s := sBot + (sTop-sBot)*t
			r := inset * mhrgBulbRadius(s, spec.rNeck, spec.rMax, spec.rEnd)
			y := yMid + s*halfH
			pts = append(pts, mhrgProfilePt{r: r, y: y, sharp: i == steps})
		}

		// Top surface: flat/slightly crowned at progress==0, funnel dimple while flowing.
		yTop := yMid + sTop*halfH
		rTop := inset * mhrgBulbRadius(sTop, spec.rNeck, spec.rMax, spec.rEnd)
		if progress > 1e-6 {
			dip := math.Min(0.18*halfH, (sTop-sBot)*0.55*halfH)
			yCenter := yTop - dip
			pts = append(pts,
				mhrgProfilePt{r: rTop * 0.55, y: yTop - dip*0.42},
				mhrgProfilePt{r: rTop * 0.18, y: yTop - dip*0.84},
				mhrgProfilePt{r: 0, y: yCenter, sharp: true},
			)
		} else {
			crown := 0.025 * halfH
			pts = append(pts,
				mhrgProfilePt{r: rTop * 0.5, y: yTop + crown*0.6},
				mhrgProfilePt{r: 0, y: yTop + crown, sharp: true},
			)
		}
		b.AddLathe(0, 0, pts, segs)
	}

	// 2. Lower bulb sand cone (when progress > 0).
	yPileApex := spec.yBot + 0.04*halfH
	if progress > 1e-6 {
		sBot := -0.96
		sEdge := sBot + 0.52*math.Pow(progress, 0.65)
		coneRise := 0.26 * math.Pow(progress, 0.45)
		if progress >= 1.0-1e-6 {
			coneRise = 0.16
		}
		sApex := sEdge + coneRise
		if sApex > -0.09 {
			sApex = -0.09
		}
		if sEdge >= sApex-0.02 {
			sEdge = sApex - 0.02
		}
		yPileApex = yMid + sApex*halfH

		const wallSteps = 10
		pts := make([]mhrgProfilePt, 0, wallSteps+8)
		yStart := yMid + sBot*halfH
		rStart := inset * mhrgBulbRadius(sBot, spec.rNeck, spec.rMax, spec.rEnd)
		pts = append(pts,
			mhrgProfilePt{r: 0, y: yStart, sharp: true},
			mhrgProfilePt{r: rStart, y: yStart, sharp: true},
		)
		for i := 1; i <= wallSteps; i++ {
			t := float64(i) / float64(wallSteps)
			s := sBot + (sEdge-sBot)*t
			r := inset * mhrgBulbRadius(s, spec.rNeck, spec.rMax, spec.rEnd)
			y := yMid + s*halfH
			pts = append(pts, mhrgProfilePt{r: r, y: y, sharp: i == wallSteps})
		}

		// Conical pile slope rising to center apex.
		yEdge := yMid + sEdge*halfH
		rEdge := inset * mhrgBulbRadius(sEdge, spec.rNeck, spec.rMax, spec.rEnd)
		pts = append(pts,
			mhrgProfilePt{r: rEdge * 0.62, y: yEdge + (yPileApex-yEdge)*0.42},
			mhrgProfilePt{r: rEdge * 0.24, y: yEdge + (yPileApex-yEdge)*0.82},
			mhrgProfilePt{r: 0, y: yPileApex, sharp: true},
		)
		b.AddLathe(0, 0, pts, segs)
	}

	// 3. Thin falling sand stream between waist and lower pile apex (0 < progress < 1).
	if progress > 1e-6 && progress < 1.0-1e-6 {
		yStreamTop := yMid + 0.03*halfH
		yStreamBot := yPileApex - 0.01*halfH
		if yStreamTop > yStreamBot+1e-4 {
			rTop := spec.rNeck * 0.34
			rBot := spec.rNeck * 0.22
			b.AddPrism(0, 0, yStreamBot, yStreamTop, rBot, rTop, 10, 0, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style builders (canonical units; grounded and scaled to opts.Height afterwards)
// -----------------------------------------------------------------------------

// mhrgBuildBrass builds a classic antique nautical/study brass hourglass.
func mhrgBuildBrass(frame *mhrgBuilder, pillars int) mhrgBulbSpec {
	const segs = 32
	// Turned circular bottom end-cap (y: 0.00 -> 0.11).
	botCap := []mhrgProfilePt{
		{r: 0, y: 0.000, sharp: true},
		{r: 0.300, y: 0.000, sharp: true},
		{r: 0.305, y: 0.018, sharp: true},
		{r: 0.292, y: 0.030},
		{r: 0.285, y: 0.052, sharp: true},
		{r: 0.268, y: 0.068},
		{r: 0.268, y: 0.088, sharp: true},
		{r: 0.175, y: 0.095},
		{r: 0.165, y: 0.112, sharp: true},
		{r: 0, y: 0.112, sharp: true},
	}
	frame.AddLathe(0, 0, botCap, segs)

	// Turned circular top end-cap (y: 0.89 -> 1.00), mirrored profile.
	topCap := []mhrgProfilePt{
		{r: 0, y: 0.888, sharp: true},
		{r: 0.165, y: 0.888, sharp: true},
		{r: 0.175, y: 0.905},
		{r: 0.268, y: 0.912, sharp: true},
		{r: 0.268, y: 0.932},
		{r: 0.285, y: 0.948, sharp: true},
		{r: 0.292, y: 0.970},
		{r: 0.305, y: 0.982, sharp: true},
		{r: 0.300, y: 1.000, sharp: true},
		{r: 0, y: 1.000, sharp: true},
	}
	frame.AddLathe(0, 0, topCap, segs)

	// Slender turned brass pillars arranged evenly around the perimeter.
	rPillarRing := 0.235
	for i := 0; i < pillars; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(pillars)
		px := rPillarRing * math.Cos(ang)
		pz := rPillarRing * math.Sin(ang)
		mhrgAddTurnedPillar(frame, px, pz, 0.086, 0.914, 0.017, 14)
	}

	return mhrgBulbSpec{
		yBot:       0.105,
		yTop:       0.895,
		rNeck:      0.019,
		rMax:       0.195,
		rEnd:       0.135,
		radialSegs: 32,
	}
}

// mhrgAddTurnedPillar adds a classic lathe-turned brass baluster column.
func mhrgAddTurnedPillar(b *mhrgBuilder, cx, cz, y0, y1, rBase float64, segs int) {
	h := y1 - y0
	pts := []mhrgProfilePt{
		{r: 0, y: y0, sharp: true},
		{r: rBase * 1.45, y: y0, sharp: true},
		{r: rBase * 1.45, y: y0 + 0.04*h, sharp: true},
		{r: rBase * 1.10, y: y0 + 0.07*h},
		{r: rBase * 0.85, y: y0 + 0.14*h},
		{r: rBase * 0.95, y: y0 + 0.42*h},
		{r: rBase * 1.38, y: y0 + 0.47*h},
		{r: rBase * 1.50, y: y0 + 0.50*h},
		{r: rBase * 1.38, y: y0 + 0.53*h},
		{r: rBase * 0.95, y: y0 + 0.58*h},
		{r: rBase * 0.85, y: y0 + 0.86*h},
		{r: rBase * 1.10, y: y0 + 0.93*h},
		{r: rBase * 1.45, y: y0 + 0.96*h, sharp: true},
		{r: rBase * 1.45, y: y1, sharp: true},
		{r: 0, y: y1, sharp: true},
	}
	b.AddLathe(cx, cz, pts, segs)
}

// mhrgBuildWood builds a medieval dark-oak hexagonal end-plate desk sandglass.
func mhrgBuildWood(frame *mhrgBuilder, pillars int) mhrgBulbSpec {
	// Hexagonal stepped bottom oak plate (y: 0.00 -> 0.115).
	frame.AddPrism(0, 0, 0.000, 0.042, 0.340, 0.332, 6, math.Pi/6, true, true)
	frame.AddPrism(0, 0, 0.042, 0.088, 0.315, 0.305, 6, math.Pi/6, true, true)
	// Circular recessed wooden seating ring for the glass.
	frame.AddPrism(0, 0, 0.088, 0.116, 0.178, 0.164, 24, 0, true, true)

	// Hexagonal stepped top oak plate (y: 0.884 -> 1.000).
	frame.AddPrism(0, 0, 0.884, 0.912, 0.164, 0.178, 24, 0, true, true)
	frame.AddPrism(0, 0, 0.912, 0.958, 0.305, 0.315, 6, math.Pi/6, true, true)
	frame.AddPrism(0, 0, 0.958, 1.000, 0.332, 0.340, 6, math.Pi/6, true, true)

	// Carved wooden balusters with square plinth blocks.
	rPillarRing := 0.242
	for i := 0; i < pillars; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(pillars)
		px := rPillarRing * math.Cos(ang)
		pz := rPillarRing * math.Sin(ang)
		frame.AddBox(px, 0.112, pz, 0.056, 0.050, 0.056)
		frame.AddBox(px, 0.888, pz, 0.056, 0.050, 0.056)
		mhrgAddTurnedPillar(frame, px, pz, 0.135, 0.865, 0.022, 10)
	}

	return mhrgBulbSpec{
		yBot:       0.108,
		yTop:       0.892,
		rNeck:      0.021,
		rMax:       0.195,
		rEnd:       0.138,
		radialSegs: 28,
	}
}

// mhrgBuildGothic builds an ornate dark-iron cathedral/wizard hourglass with pointed finial crown and spiked pillar rings.
func mhrgBuildGothic(frame *mhrgBuilder, pillars int) mhrgBulbSpec {
	// Octagonal stepped dark-iron base (y: 0.00 -> 0.11).
	frame.AddPrism(0, 0, 0.000, 0.030, 0.320, 0.305, 8, math.Pi/8, true, true)
	frame.AddPrism(0, 0, 0.030, 0.075, 0.285, 0.265, 8, math.Pi/8, true, true)
	frame.AddPrism(0, 0, 0.075, 0.108, 0.185, 0.165, 16, 0, true, true)

	// Ornate upper octagonal iron crown (y: 0.82 -> 0.91).
	frame.AddPrism(0, 0, 0.820, 0.852, 0.165, 0.185, 16, 0, true, true)
	frame.AddPrism(0, 0, 0.852, 0.895, 0.265, 0.285, 8, math.Pi/8, true, true)
	frame.AddPrism(0, 0, 0.895, 0.922, 0.305, 0.255, 8, math.Pi/8, true, true)

	// Pointed gothic finial spire crowning the top (y: 0.922 -> 1.12).
	spire := []mhrgProfilePt{
		{r: 0, y: 0.920, sharp: true},
		{r: 0.110, y: 0.920, sharp: true},
		{r: 0.070, y: 0.945},
		{r: 0.052, y: 0.965, sharp: true},
		{r: 0.068, y: 0.980},
		{r: 0.042, y: 1.000, sharp: true},
		{r: 0.018, y: 1.065},
		{r: 0.000, y: 1.125, sharp: true},
	}
	frame.AddLathe(0, 0, spire, 8)

	// Decorative iron pillars with spiked pillar rings.
	rPillarRing := 0.238
	for i := 0; i < pillars; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(pillars)
		px := rPillarRing * math.Cos(ang)
		pz := rPillarRing * math.Sin(ang)
		mhrgAddTurnedPillar(frame, px, pz, 0.072, 0.856, 0.018, 8)

		// Mid-height and upper/lower spiked rings around each pillar.
		for _, ry := range []float64{0.27, 0.464, 0.66} {
			frame.AddPrism(px, pz, ry-0.016, ry+0.016, 0.032, 0.032, 8, ang, true, true)
			// Outward-pointing gothic spike on each ring.
			dir := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
			base := [3]float64{px + dir[0]*0.028, ry, pz + dir[2]*0.028}
			tip := [3]float64{px + dir[0]*0.072, ry, pz + dir[2]*0.072}
			frame.addConeSegment(base, tip, 0.014, 0.001, 6)
		}

		// Pointed gothic turret finial atop each pillar on the crown rim.
		frame.AddPrism(px, pz, 0.918, 0.990, 0.024, 0.002, 6, ang, true, true)
	}

	return mhrgBulbSpec{
		yBot:       0.100,
		yTop:       0.828,
		rNeck:      0.018,
		rMax:       0.188,
		rEnd:       0.130,
		radialSegs: 28,
	}
}

// mhrgBuildGiant builds a monumental dungeon floor-standing colossal hourglass on a stepped stone plinth.
func mhrgBuildGiant(frame, plinth *mhrgBuilder, pillars int) mhrgBulbSpec {
	// Heavy 3-tier stepped octagonal stone plinth (y: 0.00 -> 0.30).
	plinth.AddPrism(0, 0, 0.000, 0.110, 0.620, 0.600, 8, math.Pi/8, true, true)
	plinth.AddPrism(0, 0, 0.110, 0.210, 0.540, 0.515, 8, math.Pi/8, true, true)
	plinth.AddPrism(0, 0, 0.210, 0.300, 0.465, 0.445, 8, math.Pi/8, true, true)

	// Cast-bronze lower and upper monumental rings (y: 0.30 -> 0.42 and 1.46 -> 1.58).
	frame.AddPrism(0, 0, 0.300, 0.370, 0.425, 0.415, 16, 0, true, true)
	frame.AddPrism(0, 0, 0.370, 0.420, 0.375, 0.355, 24, 0, true, true)

	frame.AddPrism(0, 0, 1.460, 1.510, 0.355, 0.375, 24, 0, true, true)
	frame.AddPrism(0, 0, 1.510, 1.590, 0.425, 0.435, 16, 0, true, true)
	frame.AddPrism(0, 0, 1.590, 1.650, 0.360, 0.240, 8, math.Pi/8, true, true)
	// Heavy dungeon crown finial orb.
	frame.AddSphere(0, 1.715, 0, 0.085, 0.085, 0.085, 16, 10)

	// Central equatorial waist reinforcement band.
	const yMid = 0.940
	frame.AddTorus([3]float64{0, yMid, 0}, [3]float64{0, 1, 0}, 0.345, 0.022, 28, 10)

	// Monumental columns with heavy capitals, bases, and struts to the waist ring.
	rPillarRing := 0.345
	for i := 0; i < pillars; i++ {
		ang := (2.0 * math.Pi * float64(i)) / float64(pillars)
		px := rPillarRing * math.Cos(ang)
		pz := rPillarRing * math.Sin(ang)
		mhrgAddTurnedPillar(frame, px, pz, 0.365, 1.515, 0.036, 12)
		frame.AddPrism(px, pz, 0.365, 0.435, 0.058, 0.052, 8, ang, true, true)
		frame.AddPrism(px, pz, 1.445, 1.515, 0.052, 0.058, 8, ang, true, true)
	}

	return mhrgBulbSpec{
		yBot:       0.405,
		yTop:       1.475,
		rNeck:      0.028,
		rMax:       0.275,
		rEnd:       0.195,
		radialSegs: 32,
	}
}

// mhrgBuildModern builds a minimalist frameless blown-glass laboratory hourglass on a sleek circular metal base ring.
func mhrgBuildModern(frame *mhrgBuilder) mhrgBulbSpec {
	// Sleek circular metal base ring cradling the lower bulb (y: 0.00 -> 0.065).
	baseRing := []mhrgProfilePt{
		{r: 0, y: 0.000, sharp: true},
		{r: 0.210, y: 0.000, sharp: true},
		{r: 0.215, y: 0.012},
		{r: 0.210, y: 0.044, sharp: true},
		{r: 0.192, y: 0.058},
		{r: 0.155, y: 0.058, sharp: true},
		{r: 0.145, y: 0.032, sharp: true},
		{r: 0, y: 0.032, sharp: true},
	}
	frame.AddLathe(0, 0, baseRing, 36)

	return mhrgBulbSpec{
		yBot:       0.060,
		yTop:       0.975,
		rNeck:      0.018,
		rMax:       0.215,
		rEnd:       0.140,
		roundedCap: true,
		radialSegs: 36,
	}
}

// -----------------------------------------------------------------------------
// Geometry builder (outward unit normals, clean UVs, watertight primitives)
// -----------------------------------------------------------------------------

type mhrgProfilePt struct {
	r     float64
	y     float64
	sharp bool
}

type mhrgBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mhrgBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	nn := mhrgVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mhrgBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mhrgBuilder) GroundAndScale(shiftY, scale float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * scale)
		b.pos[i].Y = float32((float64(b.pos[i].Y) + shiftY) * scale)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * scale)
	}
}

func (b *mhrgBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

// addLathe revolves a profile (ordered from bottom to top) around the vertical axis (cx, *, cz).
// Outward normals follow (dy, -dr) in the radial-vertical plane.
func (b *mhrgBuilder) AddLathe(cx, cz float64, pts []mhrgProfilePt, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}

	// Compute cumulative arc length for clean V coordinates.
	arc := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		dr := pts[i].r - pts[i-1].r
		dy := pts[i].y - pts[i-1].y
		arc[i] = arc[i-1] + math.Hypot(dr, dy)
	}
	totalArc := arc[len(arc)-1]
	if totalArc < 1e-9 {
		totalArc = 1
	}

	segNormal := func(i int) (nr, ny float64) {
		dr := pts[i+1].r - pts[i].r
		dy := pts[i+1].y - pts[i].y
		l := math.Hypot(dr, dy)
		if l < 1e-12 {
			return 1, 0
		}
		return dy / l, -dr / l
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		if math.Hypot(p1.r-p0.r, p1.y-p0.y) < 1e-9 {
			continue
		}
		snr, sny := segNormal(i)

		nr0, ny0 := snr, sny
		if !p0.sharp && i > 0 {
			pr, py := segNormal(i - 1)
			l := math.Hypot(snr+pr, sny+py)
			if l > 1e-9 {
				nr0, ny0 = (snr+pr)/l, (sny+py)/l
			}
		}

		nr1, ny1 := snr, sny
		if !p1.sharp && i+1 < len(pts)-1 {
			qr, qy := segNormal(i + 1)
			l := math.Hypot(snr+qr, sny+qy)
			if l > 1e-9 {
				nr1, ny1 = (snr+qr)/l, (sny+qy)/l
			}
		}

		v0 := arc[i] / totalArc
		v1 := arc[i+1] / totalArc

		row0 := make([]uint32, segs+1)
		row1 := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			n0 := [3]float64{nr0 * ct, ny0, nr0 * st}
			n1 := [3]float64{nr1 * ct, ny1, nr1 * st}
			if p0.r < 1e-9 {
				if ny0 >= 0 {
					n0 = [3]float64{0, 1, 0}
				} else {
					n0 = [3]float64{0, -1, 0}
				}
			}
			if p1.r < 1e-9 {
				if ny1 >= 0 {
					n1 = [3]float64{0, 1, 0}
				} else {
					n1 = [3]float64{0, -1, 0}
				}
			}

			row0[j] = b.AddVert([3]float64{cx + p0.r*ct, p0.y, cz + p0.r*st}, n0, u, v0)
			row1[j] = b.AddVert([3]float64{cx + p1.r*ct, p1.y, cz + p1.r*st}, n1, u, v1)
		}

		for j := 0; j < segs; j++ {
			if p0.r > 1e-9 {
				b.AddTri(row0[j], row1[j], row0[j+1])
			}
			if p1.r > 1e-9 {
				b.AddTri(row0[j+1], row1[j], row1[j+1])
			}
		}
	}
}

func (b *mhrgBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, phase float64, capBot, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	dr := r1 - r0
	sideLen := math.Hypot(dr, dy)
	nr := dy / sideLen
	ny := -dr / sideLen

	// Flat-shaded faceted faces for low-poly prisms (<= 10 sides), smooth for cylinders.
	if sides <= 10 {
		for i := 0; i < sides; i++ {
			a0 := phase + 2.0*math.Pi*float64(i)/float64(sides)
			a1 := phase + 2.0*math.Pi*float64(i+1)/float64(sides)
			am := 0.5 * (a0 + a1)
			n := [3]float64{nr * math.Cos(am), ny, nr * math.Sin(am)}
			u0 := float64(i) / float64(sides)
			u1 := float64(i+1) / float64(sides)

			v00 := b.AddVert([3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}, n, u0, 0)
			v10 := b.AddVert([3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}, n, u1, 0)
			v01 := b.AddVert([3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}, n, u0, 1)
			v11 := b.AddVert([3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}, n, u1, 1)
			b.AddTri(v00, v01, v10)
			b.AddTri(v10, v01, v11)
		}
	} else {
		row0 := make([]uint32, sides+1)
		row1 := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			a := phase + u*2.0*math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			n := [3]float64{nr * ca, ny, nr * sa}
			row0[i] = b.AddVert([3]float64{cx + r0*ca, y0, cz + r0*sa}, n, u, 0)
			row1[i] = b.AddVert([3]float64{cx + r1*ca, y1, cz + r1*sa}, n, u, 1)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(row0[i], row1[i], row0[i+1])
			b.AddTri(row0[i+1], row1[i], row1[i+1])
		}
	}

	if capBot && r0 > 1e-9 {
		c := b.AddVert([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := phase + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*ca, y0, cz + r0*sa}, [3]float64{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(c, ring[i], ring[(i+1)%sides])
		}
	}

	if capTop && r1 > 1e-9 {
		c := b.AddVert([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := phase + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*ca, y1, cz + r1*sa}, [3]float64{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(c, ring[(i+1)%sides], ring[i])
		}
	}
}

func (b *mhrgBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			p := [3]float64{cx + f.v[i][0], cy + f.v[i][1], cz + f.v[i][2]}
			ids[i] = b.AddVert(p, f.n, uvs[i][0], uvs[i][1])
		}
		b.AddTri(ids[0], ids[1], ids[2])
		b.AddTri(ids[0], ids[2], ids[3])
	}
}

func (b *mhrgBuilder) addConeSegment(p0, p1 [3]float64, r0, r1 float64, sides int) {
	axis := mhrgVecSub(p1, p0)
	length := mhrgVecLen(axis)
	if length < 1e-9 || sides < 3 {
		return
	}
	dir := mhrgVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhrgVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mhrgVecNorm(mhrgVecCross(ref, dir))
	vAxis := mhrgVecNorm(mhrgVecCross(dir, uAxis))

	dr := r1 - r0
	sl := math.Hypot(dr, length)
	nr := length / sl
	na := -dr / sl

	row0 := make([]uint32, sides+1)
	row1 := make([]uint32, sides+1)
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		radial := mhrgVecAdd(mhrgVecScale(uAxis, math.Cos(ang)), mhrgVecScale(vAxis, math.Sin(ang)))
		n := mhrgVecAdd(mhrgVecScale(radial, nr), mhrgVecScale(dir, na))
		q0 := mhrgVecAdd(p0, mhrgVecScale(radial, r0))
		q1 := mhrgVecAdd(p1, mhrgVecScale(radial, r1))
		row0[i] = b.AddVert(q0, n, u, 0)
		row1[i] = b.AddVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		b.AddTri(row0[i], row0[i+1], row1[i])
		b.AddTri(row0[i+1], row1[i+1], row1[i])
	}
}

func (b *mhrgBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 {
		slices = 4
	}
	if stacks < 3 {
		stacks = 3
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, stt := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*stt
			p := [3]float64{cx + rx*dx, cy + ry*dy, cz + rz*dz}
			n := [3]float64{dx / rx, dy / ry, dz / rz}
			row[sl] = b.AddVert(p, n, u, 1.0-v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.AddTri(v00, v10, v01)
			}
			if st < stacks-1 {
				b.AddTri(v10, v11, v01)
			}
		}
	}
}

func (b *mhrgBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mhrgVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhrgVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mhrgVecNorm(mhrgVecCross(ref, axis))
	vAxis := mhrgVecNorm(mhrgVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mhrgVecAdd(mhrgVecScale(uAxis, math.Cos(theta)), mhrgVecScale(vAxis, math.Sin(theta)))
		ringCenter := mhrgVecAdd(center, mhrgVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mhrgVecAdd(mhrgVecScale(radial, math.Cos(phi)), mhrgVecScale(axis, math.Sin(phi)))
			p := mhrgVecAdd(ringCenter, mhrgVecScale(n, minorR))
			row[j] = b.AddVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i][j]
			v10 := grid[i+1][j]
			v01 := grid[i][j+1]
			v11 := grid[i+1][j+1]
			b.AddTri(v00, v10, v11)
			b.AddTri(v00, v11, v01)
		}
	}
}

func mhrgCombinedBounds(builders ...*mhrgBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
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
	return bMin, bMax
}

func mhrgParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mhrgSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mhrgSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mhrgSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mhrgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhrgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mhrgVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mhrgVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mhrgVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mhrgVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mhrgVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mhrgVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mhrgVecNorm(a [3]float64) [3]float64 {
	l := mhrgVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mhrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshhourglass-*.tmp")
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
