package authormeshdam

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
	mclkDefaultStyle     = "grandfather"
	mclkDefaultHour      = 10.0
	mclkDefaultMinute    = 10.0
	mclkDefaultDialColor = "#f5eedc"
	mclkDefaultHandColor = "#c89d4c"
	mclkDialGlowStrength = 1.8
)

// MeshClockOptions configures BuildMeshClock and WriteMeshClockGLB.
type MeshClockOptions struct {
	Style     string
	Hour      float64
	Minute    float64
	Height    float64
	Lit       bool
	LitSet    bool
	CaseColor string
	DialColor string
	HandColor string
}

// DefaultMeshClockOptions returns the default procedural clock options.
func DefaultMeshClockOptions() MeshClockOptions {
	return MeshClockOptions{
		Style:     mclkDefaultStyle,
		Hour:      mclkDefaultHour,
		Minute:    mclkDefaultMinute,
		Height:    0,
		Lit:       false,
		LitSet:    false,
		CaseColor: "",
		DialColor: mclkDefaultDialColor,
		HandColor: mclkDefaultHandColor,
	}
}

// MeshClockReport summarizes a BuildMeshClock or WriteMeshClockGLB run.
type MeshClockReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Hour      float64    `json:"hour"`
	Minute    float64    `json:"minute"`
	Lit       bool       `json:"lit"`
	CaseColor string     `json:"caseColor"`
	DialColor string     `json:"dialColor"`
	HandColor string     `json:"handColor"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclkNormalizedOpts struct {
	style        string
	hour         float64
	minute       float64
	height       float64
	lit          bool
	caseColorHex string
	caseColor    [3]float64
	dialColorHex string
	dialColor    [3]float64
	handColorHex string
	handColor    [3]float64
}

func mclkDefaultHeightForStyle(style string) float64 {
	switch style {
	case "grandfather":
		return 2.15
	case "street":
		return 3.2
	case "wall":
		return 0.42
	case "mantel":
		return 0.28
	case "alarm":
		return 0.16
	default:
		return 2.15
	}
}

func mclkDefaultCaseColorForStyle(style string) string {
	switch style {
	case "grandfather":
		return "#4a2c1d"
	case "street":
		return "#23272c"
	case "wall":
		return "#3b2a1f"
	case "mantel":
		return "#4e2f1e"
	case "alarm":
		return "#9e2a2b"
	default:
		return "#4a2c1d"
	}
}

func mclkNormalizeOptions(opts MeshClockOptions) (mclkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mclkDefaultStyle
	}
	switch style {
	case "grandfather", "street", "wall", "mantel", "alarm":
	default:
		return mclkNormalizedOpts{}, fmt.Errorf("gen mesh clock: unsupported style %q (want grandfather, street, wall, mantel, or alarm)", opts.Style)
	}

	if math.IsNaN(opts.Hour) || math.IsInf(opts.Hour, 0) || opts.Hour < 0 || opts.Hour > 12 {
		return mclkNormalizedOpts{}, fmt.Errorf("gen mesh clock: hour must be finite and in [0, 12], got %v", opts.Hour)
	}
	if math.IsNaN(opts.Minute) || math.IsInf(opts.Minute, 0) || opts.Minute < 0 || opts.Minute > 60 {
		return mclkNormalizedOpts{}, fmt.Errorf("gen mesh clock: minute must be finite and in [0, 60], got %v", opts.Minute)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mclkNormalizedOpts{}, fmt.Errorf("gen mesh clock: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mclkDefaultHeightForStyle(style)
	}

	lit := opts.Lit
	if !opts.LitSet && !opts.Lit && style == "street" {
		lit = true
	}

	caseHex := strings.TrimSpace(opts.CaseColor)
	if caseHex == "" {
		caseHex = mclkDefaultCaseColorForStyle(style)
	}
	caseColor, caseCanon, err := mclkParseHexColor(caseHex)
	if err != nil {
		return mclkNormalizedOpts{}, diag.Usagef("-case-color: %v", err)
	}

	dialHex := strings.TrimSpace(opts.DialColor)
	if dialHex == "" {
		dialHex = mclkDefaultDialColor
	}
	dialColor, dialCanon, err := mclkParseHexColor(dialHex)
	if err != nil {
		return mclkNormalizedOpts{}, diag.Usagef("-dial-color: %v", err)
	}

	handHex := strings.TrimSpace(opts.HandColor)
	if handHex == "" {
		handHex = mclkDefaultHandColor
	}
	handColor, handCanon, err := mclkParseHexColor(handHex)
	if err != nil {
		return mclkNormalizedOpts{}, diag.Usagef("-hand-color: %v", err)
	}

	return mclkNormalizedOpts{
		style:        style,
		hour:         opts.Hour,
		minute:       opts.Minute,
		height:       height,
		lit:          lit,
		caseColorHex: caseCanon,
		caseColor:    caseColor,
		dialColorHex: dialCanon,
		dialColor:    dialColor,
		handColorHex: handCanon,
		handColor:    handColor,
	}, nil
}

// BuildMeshClock builds a grounded multi-material procedural clock prop with poseable 3D hands.
func BuildMeshClock(opts MeshClockOptions) (*scenemodel.Built, MeshClockReport, error) {
	cfg, err := mclkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshClockReport{}, err
	}

	caseB := &mclkBuilder{}
	dialB := &mclkBuilder{}
	handB := &mclkBuilder{}

	switch cfg.style {
	case "grandfather":
		mclkBuildGrandfather(caseB, dialB, handB, cfg.hour, cfg.minute)
	case "street":
		mclkBuildStreet(caseB, dialB, handB, cfg.hour, cfg.minute)
	case "wall":
		mclkBuildWall(caseB, dialB, handB, cfg.hour, cfg.minute)
	case "mantel":
		mclkBuildMantel(caseB, dialB, handB, cfg.hour, cfg.minute)
	case "alarm":
		mclkBuildAlarm(caseB, dialB, handB, cfg.hour, cfg.minute)
	}

	if len(caseB.pos) == 0 || len(dialB.pos) == 0 || len(handB.pos) == 0 {
		return nil, MeshClockReport{}, fmt.Errorf("gen mesh clock: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly to target height.
	bMin, bMax := mclkCombinedBounds(caseB, dialB, handB)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshClockReport{}, fmt.Errorf("gen mesh clock: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	caseB.GroundAndScale(shiftY, scale)
	dialB.GroundAndScale(shiftY, scale)
	handB.GroundAndScale(shiftY, scale)

	bMin, bMax = mclkCombinedBounds(caseB, dialB, handB)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	caseMetallic := float32(0.08)
	caseRoughness := float32(0.50)
	switch cfg.style {
	case "street":
		caseMetallic = 0.80
		caseRoughness = 0.36
	case "alarm":
		caseMetallic = 0.45
		caseRoughness = 0.32
	}

	caseMat := scenemodel.Material{
		Name: "clock_case",
		BaseColor: math3d.Vec4{
			X: float32(cfg.caseColor[0]),
			Y: float32(cfg.caseColor[1]),
			Z: float32(cfg.caseColor[2]),
			W: 1,
		},
		Metallic:  caseMetallic,
		Roughness: caseRoughness,
	}

	dialRoughness := float32(0.42)
	var dialEmissive math3d.Vec3
	if cfg.lit {
		dialRoughness = 0.22
		dialEmissive = math3d.Vec3{
			X: float32(cfg.dialColor[0] * mclkDialGlowStrength),
			Y: float32(cfg.dialColor[1] * mclkDialGlowStrength),
			Z: float32(cfg.dialColor[2] * mclkDialGlowStrength),
		}
	}
	dialMat := scenemodel.Material{
		Name: "clock_dial",
		BaseColor: math3d.Vec4{
			X: float32(cfg.dialColor[0]),
			Y: float32(cfg.dialColor[1]),
			Z: float32(cfg.dialColor[2]),
			W: 1,
		},
		Metallic:  0.0,
		Roughness: dialRoughness,
		Emissive:  dialEmissive,
	}

	handMat := scenemodel.Material{
		Name: "clock_hand",
		BaseColor: math3d.Vec4{
			X: float32(cfg.handColor[0]),
			Y: float32(cfg.handColor[1]),
			Z: float32(cfg.handColor[2]),
			W: 1,
		},
		Metallic:  0.88,
		Roughness: 0.24,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       caseB.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   caseMat,
		},
		{
			Mesh:       dialB.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   dialMat,
		},
		{
			Mesh:       handB.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   handMat,
		},
	}

	nodeName := "clock_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshClockReport{}, fmt.Errorf("gen mesh clock: attach node: %w", err)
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

	rep := MeshClockReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Hour:      cfg.hour,
		Minute:    cfg.minute,
		Lit:       cfg.lit,
		CaseColor: cfg.caseColorHex,
		DialColor: cfg.dialColorHex,
		HandColor: cfg.handColorHex,
		Vertices:  len(caseB.pos) + len(dialB.pos) + len(handB.pos),
		Triangles: (len(caseB.idx) + len(dialB.idx) + len(handB.idx)) / 3,
		Submeshes: len(parts),
		BoundsMin: mclkCleanVec3(bMin),
		BoundsMax: mclkCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshClockGLB generates a clock prop mesh and writes it atomically to outPath.
func WriteMeshClockGLB(outPath string, opts MeshClockOptions) (MeshClockReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshClockReport{}, errors.New("gen mesh clock: output path is required")
	}

	built, rep, err := BuildMeshClock(opts)
	if err != nil {
		return MeshClockReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshClockReport{}, fmt.Errorf("gen mesh clock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshClockReport{}, fmt.Errorf("gen mesh clock: mkdir: %w", err)
	}
	if err := mclkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshClockReport{}, fmt.Errorf("gen mesh clock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Shared dial face, 12 hour tick markers, and poseable 3D hands
// -----------------------------------------------------------------------------

// mclkAddDialAssembly adds a circular dial disk, brass bezel ring, 12 hour tick markers,
// central hub cap, and poseable 3D hour & minute hands facing along faceSign * +Z.
func mclkAddDialAssembly(dialB, handB *mclkBuilder, cx, cy, faceZ, radius, faceSign, hour, minute float64, addBezel bool) {
	// Circular dial disk recessed slightly behind faceZ.
	diskDepth := radius * 0.06
	z0 := faceZ - faceSign*diskDepth
	z1 := faceZ
	dialB.AddTube([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, radius, radius, 32, true, true)

	if addBezel {
		bezelMinor := radius * 0.055
		handB.AddTorus([3]float64{cx, cy, faceZ + faceSign*bezelMinor*0.35}, [3]float64{0, 0, faceSign}, radius*1.01, bezelMinor, 32, 10)
	}

	// Local right and up axes when looking directly at the dial face.
	axR := [3]float64{faceSign, 0, 0}
	axU := [3]float64{0, 1, 0}
	axF := [3]float64{0, 0, faceSign}

	// 12 hour tick markers around the dial perimeter.
	tickZ := faceZ + faceSign*(radius*0.018)
	for i := 0; i < 12; i++ {
		angle := float64(i) * (math.Pi / 6.0)
		radial := mclkVecAdd(mclkVecScale(axR, math.Sin(angle)), mclkVecScale(axU, math.Cos(angle)))
		tangent := mclkVecAdd(mclkVecScale(axR, math.Cos(angle)), mclkVecScale(axU, -math.Sin(angle)))

		isCardinal := i%3 == 0
		tickLen := radius * 0.12
		tickHalfW := radius * 0.016
		if isCardinal {
			tickLen = radius * 0.18
			tickHalfW = radius * 0.026
		}
		tickCenterR := radius*0.87 - 0.5*tickLen
		center := mclkVecAdd([3]float64{cx, cy, tickZ}, mclkVecScale(radial, tickCenterR))
		handB.AddOrientedBox(center, tangent, radial, axF, tickHalfW, 0.5*tickLen, radius*0.015)
	}

	// Hour and minute angles (clockwise from 12 o'clock).
	minAngle := (minute / 60.0) * 2.0 * math.Pi
	hourAngle := ((math.Mod(hour, 12.0) + minute/60.0) / 12.0) * 2.0 * math.Pi

	// Hour hand (shorter, wider, closer to dial).
	mclkAddHand(handB, cx, cy, faceZ+faceSign*(radius*0.045), axR, axU, axF, hourAngle, radius*0.54, radius*0.12, radius*0.036, radius*0.014)

	// Minute hand (longer, sleeker, slightly in front of hour hand).
	mclkAddHand(handB, cx, cy, faceZ+faceSign*(radius*0.078), axR, axU, axF, minAngle, radius*0.78, radius*0.15, radius*0.024, radius*0.013)

	// Central brass hub pin & cap.
	handB.AddTube(
		[3]float64{cx, cy, faceZ},
		[3]float64{cx, cy, faceZ + faceSign*(radius*0.115)},
		radius*0.055, radius*0.035, 14, false, true,
	)
}

func mclkAddHand(b *mclkBuilder, cx, cy, z float64, axR, axU, axF [3]float64, angle, fwdLen, tailLen, halfW, halfD float64) {
	dir := mclkVecAdd(mclkVecScale(axR, math.Sin(angle)), mclkVecScale(axU, math.Cos(angle)))
	perp := mclkVecAdd(mclkVecScale(axR, math.Cos(angle)), mclkVecScale(axU, -math.Sin(angle)))

	// Main shaft from tail to forward tip base.
	shaftLen := fwdLen*0.80 + tailLen
	shaftCenterOffset := 0.5 * (fwdLen*0.80 - tailLen)
	shaftCenter := mclkVecAdd([3]float64{cx, cy, z}, mclkVecScale(dir, shaftCenterOffset))
	b.AddOrientedBox(shaftCenter, perp, dir, axF, halfW, 0.5*shaftLen, halfD)

	// Tapered pointer tip from 0.80*fwdLen to fwdLen.
	tipBase := mclkVecAdd([3]float64{cx, cy, z}, mclkVecScale(dir, fwdLen*0.80))
	tipEnd := mclkVecAdd([3]float64{cx, cy, z}, mclkVecScale(dir, fwdLen))
	b.AddTube(tipBase, tipEnd, halfW*0.95, halfW*0.15, 6, true, true)
}

// -----------------------------------------------------------------------------
// Style builders (canonical meters; grounded and scaled to opts.Height after)
// -----------------------------------------------------------------------------

// mclkBuildGrandfather builds a tall antique wooden longcase grandfather clock (~2.15m).
func mclkBuildGrandfather(caseB, dialB, handB *mclkBuilder, hour, minute float64) {
	// 1. Stepped plinth base (Y: 0.00 -> 0.52).
	caseB.AddBox(-0.27, 0.00, -0.17, 0.27, 0.07, 0.17)
	caseB.AddBox(-0.25, 0.07, -0.155, 0.25, 0.12, 0.155)
	caseB.AddBox(-0.23, 0.12, -0.145, 0.23, 0.46, 0.145)
	// Decorative recessed front panel molding on the plinth.
	caseB.AddBox(-0.17, 0.18, 0.145, 0.17, 0.40, 0.16)
	// Upper plinth molding lip.
	caseB.AddBox(-0.255, 0.46, -0.16, 0.255, 0.52, 0.16)

	// 2. Glazed pendulum trunk (Y: 0.52 -> 1.50).
	// Back wall and side walls enclose an open front display bay for the brass pendulum & weights.
	caseB.AddBox(-0.18, 0.52, -0.125, 0.18, 1.50, -0.065) // back panel
	caseB.AddBox(-0.18, 0.52, -0.065, -0.135, 1.50, 0.12) // left wall
	caseB.AddBox(0.135, 0.52, -0.065, 0.18, 1.50, 0.12)   // right wall
	// Front window frame rails (bottom & top) and corner pilasters.
	caseB.AddBox(-0.18, 0.52, 0.095, 0.18, 0.59, 0.128)
	caseB.AddBox(-0.18, 1.43, 0.095, 0.18, 1.50, 0.128)
	caseB.AddPrism(-0.165, 0.125, 0.54, 1.48, 0.018, 0.018, 10, 0, true, true)
	caseB.AddPrism(0.165, 0.125, 0.54, 1.48, 0.018, 0.018, 10, 0, true, true)

	// Brass pendulum rod & lenticular brass bob inside the trunk.
	handB.AddTube([3]float64{0, 1.44, 0.01}, [3]float64{0, 0.74, 0.01}, 0.0055, 0.0055, 8, true, true)
	handB.AddSphere(0, 0.73, 0.01, 0.058, 0.058, 0.020, 16, 10)
	// Two hanging brass cylindrical weights flanking the pendulum.
	handB.AddTube([3]float64{-0.082, 1.44, -0.015}, [3]float64{-0.082, 1.12, -0.015}, 0.0035, 0.0035, 6, true, true)
	handB.AddPrism(-0.082, -0.015, 0.92, 1.12, 0.024, 0.024, 12, 0, true, true)
	handB.AddTube([3]float64{0.082, 1.44, -0.015}, [3]float64{0.082, 1.04, -0.015}, 0.0035, 0.0035, 6, true, true)
	handB.AddPrism(0.082, -0.015, 0.84, 1.04, 0.024, 0.024, 12, 0, true, true)

	// 3. Bonnet hood & dial housing (Y: 1.50 -> 2.15).
	// Stepped lower hood cornice.
	caseB.AddBox(-0.23, 1.50, -0.145, 0.23, 1.56, 0.145)
	// Main hood box housing the dial.
	caseB.AddBox(-0.21, 1.56, -0.135, 0.21, 1.94, 0.125)
	// Hood side decorative columns.
	caseB.AddPrism(-0.20, 0.125, 1.56, 1.94, 0.022, 0.020, 12, 0, true, true)
	caseB.AddPrism(0.20, 0.125, 1.56, 1.94, 0.022, 0.020, 12, 0, true, true)
	// Upper cornice molding.
	caseB.AddBox(-0.245, 1.94, -0.155, 0.245, 1.99, 0.155)

	// Arched pediment crown above the cornice (segmented half-arch along Z).
	const archSegs = 12
	archR := 0.14
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := 0.5 * (a0 + a1)
		x0, y0 := archR*math.Cos(a0), 1.98+archR*math.Sin(a0)*0.78
		x1, y1 := archR*math.Cos(a1), 1.98+archR*math.Sin(a1)*0.78
		segLen := math.Hypot(x1-x0, y1-y0)
		cx := 0.5 * (x0 + x1)
		cy := 0.5 * (y0 + y1)
		tang := [3]float64{-math.Sin(am), math.Cos(am) * 0.78, 0}
		norm := [3]float64{math.Cos(am), math.Sin(am) * 0.78, 0}
		caseB.AddOrientedBox([3]float64{cx, cy, 0}, tang, norm, [3]float64{0, 0, 1}, 0.55*segLen, 0.022, 0.135)
	}
	// Solid tympanum fill inside the arch.
	caseB.AddBox(-0.12, 1.98, -0.12, 0.12, 2.07, 0.12)

	// Three brass finials crowning the bonnet (center + left/right corners).
	handB.AddPrism(0, 0, 2.08, 2.11, 0.016, 0.008, 10, 0, true, true)
	handB.AddSphere(0, 2.13, 0, 0.022, 0.026, 0.022, 12, 8)
	for _, sx := range []float64{-0.21, 0.21} {
		handB.AddPrism(sx, 0.02, 1.99, 2.03, 0.014, 0.008, 10, 0, true, true)
		handB.AddSphere(sx, 2.05, 0.02, 0.018, 0.022, 0.018, 10, 8)
	}

	// Dial assembly centered on the bonnet front.
	mclkAddDialAssembly(dialB, handB, 0, 1.75, 0.132, 0.145, 1, hour, minute, true)
}

// mclkBuildStreet builds a Victorian cast-iron double-faced town-square pillar post clock (~3.2m).
func mclkBuildStreet(caseB, dialB, handB *mclkBuilder, hour, minute float64) {
	// 1. Stepped octagonal cast-iron plinth base (Y: 0.00 -> 0.68).
	caseB.AddPrism(0, 0, 0.00, 0.14, 0.28, 0.26, 8, math.Pi/8, true, true)
	caseB.AddPrism(0, 0, 0.14, 0.38, 0.22, 0.18, 8, math.Pi/8, true, true)
	caseB.AddPrism(0, 0, 0.38, 0.48, 0.20, 0.17, 8, math.Pi/8, true, true)
	caseB.AddPrism(0, 0, 0.48, 0.68, 0.15, 0.11, 8, math.Pi/8, true, true)

	// 2. Fluted cast-iron column (Y: 0.68 -> 2.38).
	caseB.AddPrism(0, 0, 0.68, 2.38, 0.095, 0.068, 16, 0, false, true)
	// Decorative vertical flute ribs around the shaft.
	const flutes = 12
	for i := 0; i < flutes; i++ {
		a := float64(i) * (2.0 * math.Pi / float64(flutes))
		c, s := math.Cos(a), math.Sin(a)
		p0 := [3]float64{0.094 * c, 0.72, 0.094 * s}
		p1 := [3]float64{0.068 * c, 2.34, 0.068 * s}
		caseB.AddTube(p0, p1, 0.010, 0.007, 6, true, true)
	}
	// Decorative collar rings along the post.
	caseB.AddPrism(0, 0, 1.48, 1.56, 0.105, 0.105, 16, 0, true, true)
	caseB.AddPrism(0, 0, 2.28, 2.38, 0.115, 0.100, 16, 0, true, true)

	// 3. Ornate collar & twin curved scroll brackets supporting the clock head (Y: 2.38 -> 2.75).
	caseB.AddPrism(0, 0, 2.38, 2.48, 0.135, 0.115, 12, 0, true, true)
	for _, side := range []float64{-1, 1} {
		caseB.AddTube(
			[3]float64{side * 0.08, 2.36, 0},
			[3]float64{side * 0.28, 2.66, 0},
			0.022, 0.016, 8, true, true,
		)
		caseB.AddTube(
			[3]float64{side * 0.28, 2.66, 0},
			[3]float64{side * 0.30, 2.78, 0},
			0.016, 0.014, 8, true, true,
		)
		// Decorative scroll ring under each bracket.
		caseB.AddTorus([3]float64{side * 0.19, 2.49, 0}, [3]float64{0, 0, 1}, 0.042, 0.011, 16, 8)
	}

	// 4. Double-faced round cast-iron clock drum (centered at Y = 2.76, radius 0.32).
	headY := 2.76
	headR := 0.32
	headHalfD := 0.11
	caseB.AddTube([3]float64{0, headY, -headHalfD}, [3]float64{0, headY, headHalfD}, headR, headR, 32, true, true)
	// Outer cast-iron bezel collars on both faces.
	caseB.AddTorus([3]float64{0, headY, headHalfD}, [3]float64{0, 0, 1}, headR*0.97, 0.026, 32, 10)
	caseB.AddTorus([3]float64{0, headY, -headHalfD}, [3]float64{0, 0, -1}, headR*0.97, 0.026, 32, 10)

	// Victorian top finial spire on top of the drum (Y: 3.08 -> 3.20).
	caseB.AddPrism(0, 0, headY+headR-0.01, headY+headR+0.05, 0.055, 0.028, 12, 0, true, true)
	handB.AddSphere(0, headY+headR+0.075, 0, 0.030, 0.030, 0.030, 12, 8)
	handB.AddPrism(0, 0, headY+headR+0.10, headY+headR+0.16, 0.016, 0.003, 10, 0, true, true)

	// Dual glowing dials facing +Z and -Z.
	mclkAddDialAssembly(dialB, handB, 0, headY, headHalfD+0.008, headR*0.86, 1, hour, minute, true)
	mclkAddDialAssembly(dialB, handB, 0, headY, -(headHalfD + 0.008), headR*0.86, -1, hour, minute, true)
}

// mclkBuildWall builds a classic circular school/station/tavern wall clock (~0.42m).
func mclkBuildWall(caseB, dialB, handB *mclkBuilder, hour, minute float64) {
	r := 0.21
	cy := r
	depth := 0.068

	// Solid backplate & stepped cylindrical wooden/metal rim.
	caseB.AddTube([3]float64{0, cy, -depth * 0.5}, [3]float64{0, cy, depth * 0.28}, r, r, 36, true, true)
	// Front beveled bezel torus ring.
	caseB.AddTorus([3]float64{0, cy, depth * 0.34}, [3]float64{0, 0, 1}, r*0.94, r*0.085, 36, 12)
	// Inner brass trim ring.
	handB.AddTorus([3]float64{0, cy, depth * 0.36}, [3]float64{0, 0, 1}, r*0.86, r*0.028, 36, 10)

	// Recessed dial face with 12 ticks and crisp 3D hands.
	mclkAddDialAssembly(dialB, handB, 0, cy, depth*0.30, r*0.85, 1, hour, minute, false)
}

// mclkBuildMantel builds a curved tambour/dome antique fireplace mantel clock (~0.28m).
func mclkBuildMantel(caseB, dialB, handB *mclkBuilder, hour, minute float64) {
	// 1. Four small turned brass feet grounded at Y = 0.
	for _, fx := range []float64{-0.21, 0.21} {
		for _, fz := range []float64{-0.055, 0.055} {
			handB.AddPrism(fx, fz, 0.00, 0.022, 0.018, 0.012, 10, 0, true, true)
		}
	}

	// 2. Stepped horizontal wooden base plinth (Y: 0.020 -> 0.060).
	caseB.AddBox(-0.25, 0.020, -0.082, 0.25, 0.044, 0.082)
	caseB.AddBox(-0.235, 0.044, -0.074, 0.235, 0.060, 0.074)

	// 3. Curved Napoleon-hat / tambour wooden arch body swept along Z.
	// Smooth bell-shaped profile: y(x) = 0.06 + 0.05 + 0.17 * exp(-(x/0.115)^2), clamped neatly into shoulders.
	const cols = 28
	halfW := 0.225
	halfD := 0.066
	yBase := 0.060
	for i := 0; i < cols; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(cols)
		t1 := -1.0 + 2.0*float64(i+1)/float64(cols)
		x0, x1 := t0*halfW, t1*halfW
		xm := 0.5 * (x0 + x1)

		// Bell dome + smooth shoulder curve.
		hProfile := func(x float64) float64 {
			u := x / 0.115
			dome := 0.165 * math.Exp(-u*u)
			shoulder := 0.055 * math.Cos(math.Min(1.0, math.Abs(x)/halfW)*math.Pi*0.46)
			return yBase + dome + shoulder
		}
		yTop := hProfile(xm)
		// Slightly overlap adjacent slices to keep surface continuous.
		caseB.AddBox(x0-0.001, yBase, -halfD, x1+0.001, yTop, halfD)
	}

	// 4. Recessed dial with beveled brass dial ring centered in the dome.
	mclkAddDialAssembly(dialB, handB, 0, 0.168, halfD+0.006, 0.082, 1, hour, minute, true)
}

// mclkBuildAlarm builds a retro twin-bell tabletop bedside alarm clock (~0.16m).
func mclkBuildAlarm(caseB, dialB, handB *mclkBuilder, hour, minute float64) {
	// Clock body center and radius.
	r := 0.054
	cy := 0.072
	halfD := 0.026

	// 1. Two angled brass legs grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		foot := [3]float64{side * 0.034, 0.004, 0.004}
		top := [3]float64{side * 0.024, cy - r*0.72, 0.002}
		handB.AddTube(foot, top, 0.0065, 0.005, 10, true, true)
		handB.AddSphere(foot[0], 0.006, foot[2], 0.007, 0.006, 0.007, 10, 6)
	}

	// 2. Cylindrical retro metal clock case + beveled bezel.
	caseB.AddTube([3]float64{0, cy, -halfD}, [3]float64{0, cy, halfD}, r, r, 32, true, true)
	handB.AddTorus([3]float64{0, cy, halfD}, [3]float64{0, 0, 1}, r*0.96, 0.0055, 32, 10)
	// Rear winding knob.
	handB.AddTube([3]float64{0, cy, -halfD}, [3]float64{0, cy, -halfD - 0.012}, 0.008, 0.010, 12, false, true)

	// 3. Twin top metal bells mounted on angled brass posts at +-38 degrees.
	bellAngle := 38.0 * math.Pi / 180.0
	for _, side := range []float64{-1, 1} {
		sa := side * math.Sin(bellAngle)
		ca := math.Cos(bellAngle)
		p0 := [3]float64{sa * (r * 0.92), cy + ca*(r*0.92), 0}
		p1 := [3]float64{sa * (r + 0.022), cy + ca*(r+0.022), 0}
		handB.AddTube(p0, p1, 0.004, 0.004, 8, true, true)

		// Bell dome cap (flattened metallic dome aligned along the post).
		bellCenter := [3]float64{sa * (r + 0.018), cy + ca*(r+0.018), 0}
		handB.AddSphere(bellCenter[0], bellCenter[1], 0, 0.023, 0.020, 0.023, 16, 10)
		// Top nut securing the bell.
		nutPos := [3]float64{sa * (r + 0.038), cy + ca*(r+0.038), 0}
		handB.AddSphere(nutPos[0], nutPos[1], 0, 0.0045, 0.0045, 0.0045, 8, 6)
	}

	// 4. Arched brass wire carry handle connecting the two bell posts.
	const handleSegs = 12
	handlePts := make([][3]float64, handleSegs+1)
	for i := 0; i <= handleSegs; i++ {
		t := float64(i) / float64(handleSegs)
		a := -bellAngle + t*(2.0*bellAngle)
		hr := r + 0.032 + 0.012*math.Cos(a*2.0)
		handlePts[i] = [3]float64{math.Sin(a) * hr, cy + math.Cos(a)*hr, -0.004}
	}
	for i := 0; i < handleSegs; i++ {
		handB.AddTube(handlePts[i], handlePts[i+1], 0.0028, 0.0028, 8, i == 0, i == handleSegs-1)
	}

	// 5. Central hammer striker between the twin bells.
	handB.AddTube([3]float64{0, cy + r*0.92, 0}, [3]float64{0, cy + r + 0.026, 0}, 0.0028, 0.0028, 8, true, true)
	handB.AddSphere(0, cy+r+0.029, 0, 0.0065, 0.0065, 0.0065, 10, 8)

	// 6. Luminous/cream dial face with 12 tick markers and 3D hands.
	mclkAddDialAssembly(dialB, handB, 0, cy, halfD+0.002, r*0.86, 1, hour, minute, false)
}

// -----------------------------------------------------------------------------
// Pure-Go procedural mesh builder (outward unit normals, clean UVs)
// -----------------------------------------------------------------------------

type mclkBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mclkBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mclkBuilder) GroundAndScale(shiftY, scale float64) {
	for i, p := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (b *mclkBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	n = mclkVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

// addTri appends a triangle and enforces outward winding relative to the average vertex normal.
func (b *mclkBuilder) AddTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mclkVecCross(mclkVecSub(p1, p0), mclkVecSub(p2, p0))
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mclkVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mclkBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mclkBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hy := 0.5 * math.Abs(y1-y0)
	hz := 0.5 * math.Abs(z1-z0)
	b.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, hx, hy, hz)
}

func (b *mclkBuilder) AddOrientedBox(center, axX, axY, axZ [3]float64, hx, hy, hz float64) {
	axX = mclkVecNorm(axX)
	axY = mclkVecNorm(axY)
	axZ = mclkVecNorm(axZ)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := mclkVecAdd(center, mclkVecScale(axX, sx*hx))
		p = mclkVecAdd(p, mclkVecScale(axY, sy*hy))
		p = mclkVecAdd(p, mclkVecScale(axZ, sz*hz))
		return p
	}

	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mclkVecScale(axX, -1))
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mclkVecScale(axY, -1))
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mclkVecScale(axZ, -1))
}

func (b *mclkBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	for i := 0; i < sides; i++ {
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		a0 := angleOffset + u0*2.0*math.Pi
		a1 := angleOffset + u1*2.0*math.Pi

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := [3]float64{nr * c0, ny, nr * s0}
		n1 := [3]float64{nr * c1, ny, nr * s1}

		v00 := b.AddVert(p00, n0, u0, 0)
		v10 := b.AddVert(p10, n1, u1, 0)
		v11 := b.AddVert(p11, n1, u1, 1)
		v01 := b.AddVert(p01, n0, u0, 1)
		b.AddTri(v00, v11, v10)
		b.AddTri(v00, v01, v11)
	}

	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := b.AddVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*c, y0, cz + r0*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}

	if capTop && r1 > 1e-6 {
		n := [3]float64{0, 1, 0}
		center := b.AddVert([3]float64{cx, y1, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}
}

func (b *mclkBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mclkVecSub(p1, p0)
	length := mclkVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mclkVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mclkVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mclkVecNorm(mclkVecCross(ref, axis))
	vAxis := mclkVecNorm(mclkVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mclkVecAdd(mclkVecScale(uAxis, math.Cos(a0)), mclkVecScale(vAxis, math.Sin(a0)))
		dir1 := mclkVecAdd(mclkVecScale(uAxis, math.Cos(a1)), mclkVecScale(vAxis, math.Sin(a1)))

		q00 := mclkVecAdd(p0, mclkVecScale(dir0, r0))
		q10 := mclkVecAdd(p0, mclkVecScale(dir1, r0))
		q11 := mclkVecAdd(p1, mclkVecScale(dir1, r1))
		q01 := mclkVecAdd(p1, mclkVecScale(dir0, r1))

		n0 := mclkVecAdd(mclkVecScale(dir0, nRadial), mclkVecScale(axis, nAxial))
		n1 := mclkVecAdd(mclkVecScale(dir1, nRadial), mclkVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mclkVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mclkVecAdd(mclkVecScale(uAxis, c), mclkVecScale(vAxis, s))
			ring[i] = b.AddVert(mclkVecAdd(p0, mclkVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		n := axis
		center := b.AddVert(p1, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mclkVecAdd(mclkVecScale(uAxis, c), mclkVecScale(vAxis, s))
			ring[i] = b.AddVert(mclkVecAdd(p1, mclkVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mclkBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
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
			dx := sp * ct
			dy := cp
			dz := sp * stt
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
				b.AddTri(v00, v01, v10)
			}
			if st < stacks-1 {
				b.AddTri(v10, v01, v11)
			}
		}
	}
}

func (b *mclkBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mclkVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mclkVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mclkVecNorm(mclkVecCross(ref, axis))
	vAxis := mclkVecNorm(mclkVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mclkVecAdd(mclkVecScale(uAxis, math.Cos(theta)), mclkVecScale(vAxis, math.Sin(theta)))
		ringCenter := mclkVecAdd(center, mclkVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mclkVecAdd(mclkVecScale(radial, math.Cos(phi)), mclkVecScale(axis, math.Sin(phi)))
			p := mclkVecAdd(ringCenter, mclkVecScale(n, minorR))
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

func mclkCombinedBounds(builders ...*mclkBuilder) ([3]float64, [3]float64) {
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

func mclkParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mclkSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mclkSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mclkSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mclkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mclkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mclkVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mclkVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mclkVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mclkVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mclkVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mclkVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mclkVecNorm(a [3]float64) [3]float64 {
	l := mclkVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mclkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshclock-*.tmp")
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
