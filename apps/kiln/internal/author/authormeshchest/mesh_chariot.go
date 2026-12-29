package authormeshchest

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

// Supported procedural chariot and historical vehicle styles.
const (
	MeshChariotStyleRoman      = "roman"
	MeshChariotStyleCarriage   = "carriage"
	MeshChariotStyleStagecoach = "stagecoach"
	MeshChariotStyleSled       = "sled"
	MeshChariotStyleRickshaw   = "rickshaw"
)

const (
	mchtDefaultStyle   = MeshChariotStyleRoman
	mchtDefaultSpokes  = 10
	mchtDefaultScythes = false
	mchtDefaultSeed    = int64(1)

	mchtMinLength = 0.8
	mchtMaxLength = 12.0
	mchtMinSpokes = 6
	mchtMaxSpokes = 16
)

// MeshChariotStyles returns all supported chariot/vehicle styles in canonical order.
func MeshChariotStyles() []string {
	return []string{
		MeshChariotStyleRoman,
		MeshChariotStyleCarriage,
		MeshChariotStyleStagecoach,
		MeshChariotStyleSled,
		MeshChariotStyleRickshaw,
	}
}

// MeshChariotStyleDefaultLength returns the realistic default body length in meters for style.
func MeshChariotStyleDefaultLength(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case MeshChariotStyleCarriage:
		return 3.2
	case MeshChariotStyleStagecoach:
		return 3.4
	case MeshChariotStyleSled:
		return 2.4
	case MeshChariotStyleRickshaw:
		return 1.8
	default: // roman
		return 1.6
	}
}

// MeshChariotOptions configures BuildMeshChariot and WriteMeshChariotGLB for
// procedural Roman war chariots, Victorian royal carriages, frontier stagecoaches,
// Nordic snow sleds, and East-Asian rickshaws.
type MeshChariotOptions struct {
	// Style selects the vehicle archetype:
	// roman, carriage, stagecoach, sled, or rickshaw (default "roman").
	Style string
	// Length is the overall body length in meters; 0 uses a realistic default per style.
	Length float64
	// Spokes is the wheel spoke count in [6, 16] (default 10).
	Spokes int
	// Scythes adds bronze hub scythe blades to roman chariot wheels (default false).
	Scythes bool
	// BodyColor overrides the body wood/lacquer base color in #RRGGBB hex (empty uses style default).
	BodyColor string
	// TrimColor overrides the bronze/gilded/iron trim color in #RRGGBB hex (empty uses style default).
	TrimColor string
	// WheelColor overrides the spoked wheel/runner base color in #RRGGBB hex (empty uses style default).
	WheelColor string
	// Seed controls deterministic subtle variation (default 1).
	Seed int64
}

// DefaultMeshChariotOptions returns the default options for BuildMeshChariot and WriteMeshChariotGLB.
func DefaultMeshChariotOptions() MeshChariotOptions {
	return MeshChariotOptions{
		Style:   mchtDefaultStyle,
		Length:  0,
		Spokes:  mchtDefaultSpokes,
		Scythes: mchtDefaultScythes,
		Seed:    mchtDefaultSeed,
	}
}

// MeshChariotReport summarizes a BuildMeshChariot or WriteMeshChariotGLB run.
type MeshChariotReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Spokes    int        `json:"spokes"`
	Scythes   bool       `json:"scythes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchtNormalizedOpts struct {
	style      string
	length     float64
	spokes     int
	scythes    bool
	bodyColor  [3]float64
	trimColor  [3]float64
	wheelColor [3]float64
	seed       int64
}

func mchtStyleDefaultColors(style string) (bodyHex, trimHex, wheelHex string) {
	switch style {
	case MeshChariotStyleCarriage:
		return "#3c1420", "#d4af37", "#2a1d17"
	case MeshChariotStyleStagecoach:
		return "#8c4620", "#3a3d42", "#b88635"
	case MeshChariotStyleSled:
		return "#785233", "#42474e", "#5e3e24"
	case MeshChariotStyleRickshaw:
		return "#6e1919", "#c49a3a", "#2e2926"
	default: // roman
		return "#7d4a28", "#c89b3c", "#5c3a21"
	}
}

func mchtNormalizeOptions(opts MeshChariotOptions) (mchtNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchtDefaultStyle
	}
	switch style {
	case MeshChariotStyleRoman,
		MeshChariotStyleCarriage,
		MeshChariotStyleStagecoach,
		MeshChariotStyleSled,
		MeshChariotStyleRickshaw:
	default:
		return mchtNormalizedOpts{}, fmt.Errorf(
			"gen mesh chariot: style must be roman, carriage, stagecoach, sled, or rickshaw, got %q", opts.Style)
	}

	length := opts.Length
	if !mchtIsFinite(length) {
		return mchtNormalizedOpts{}, fmt.Errorf("gen mesh chariot: length must be finite, got %v", opts.Length)
	}
	if length == 0 {
		length = MeshChariotStyleDefaultLength(style)
	} else if length < mchtMinLength || length > mchtMaxLength {
		return mchtNormalizedOpts{}, fmt.Errorf(
			"gen mesh chariot: length must be 0 or in [%v, %v], got %v", mchtMinLength, mchtMaxLength, opts.Length)
	}

	spokes := opts.Spokes
	if spokes == 0 {
		spokes = mchtDefaultSpokes
	}
	if spokes < mchtMinSpokes || spokes > mchtMaxSpokes {
		return mchtNormalizedOpts{}, fmt.Errorf(
			"gen mesh chariot: spokes must be in [%d, %d], got %d", mchtMinSpokes, mchtMaxSpokes, opts.Spokes)
	}

	defBody, defTrim, defWheel := mchtStyleDefaultColors(style)
	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBody
	}
	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrim
	}
	wheelHex := strings.TrimSpace(opts.WheelColor)
	if wheelHex == "" {
		wheelHex = defWheel
	}

	bodyCol, err := mchtParseHexRGBLinear(bodyHex)
	if err != nil {
		return mchtNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	trimCol, err := mchtParseHexRGBLinear(trimHex)
	if err != nil {
		return mchtNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}
	wheelCol, err := mchtParseHexRGBLinear(wheelHex)
	if err != nil {
		return mchtNormalizedOpts{}, diag.Usagef("-wheel-color: %v", err)
	}

	return mchtNormalizedOpts{
		style:      style,
		length:     length,
		spokes:     spokes,
		scythes:    opts.Scythes,
		bodyColor:  bodyCol,
		trimColor:  trimCol,
		wheelColor: wheelCol,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshChariot procedurally constructs a multi-material historical vehicle prop as a scenemodel.Built.
func BuildMeshChariot(opts MeshChariotOptions) (*scenemodel.Built, MeshChariotReport, error) {
	cfg, err := mchtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChariotReport{}, err
	}

	rng := mchtNewRNG(cfg.seed)
	b := mchtNewBuilder(cfg)

	switch cfg.style {
	case MeshChariotStyleRoman:
		mchtBuildRoman(b, cfg, rng)
	case MeshChariotStyleCarriage:
		mchtBuildCarriage(b, cfg, rng)
	case MeshChariotStyleStagecoach:
		mchtBuildStagecoach(b, cfg, rng)
	case MeshChariotStyleSled:
		mchtBuildSled(b, cfg, rng)
	case MeshChariotStyleRickshaw:
		mchtBuildRickshaw(b, cfg, rng)
	}

	return b.Finalize(cfg)
}

// WriteMeshChariotGLB generates a procedural vehicle prop and writes it atomically to outPath.
func WriteMeshChariotGLB(outPath string, opts MeshChariotOptions) (MeshChariotReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChariotReport{}, errors.New("gen mesh chariot: output path is required")
	}

	built, rep, err := BuildMeshChariot(opts)
	if err != nil {
		return MeshChariotReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChariotReport{}, fmt.Errorf("gen mesh chariot: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChariotReport{}, fmt.Errorf("gen mesh chariot: mkdir: %w", err)
	}
	if err := mchtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChariotReport{}, fmt.Errorf("gen mesh chariot: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mchtMatSlot int

const (
	mchtMatBody mchtMatSlot = iota
	mchtMatTrim
	mchtMatWheel
	mchtMatTire
	mchtMatUpholstery
	mchtMatGlass
	mchtMatCount
)

type mchtBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mchtBuilder struct {
	buckets [mchtMatCount]*mchtBucket
}

func mchtNewBuilder(cfg mchtNormalizedOpts) *mchtBuilder {
	bodyRough := float32(0.72)
	trimRough := float32(0.32)
	trimMetal := float32(0.86)
	wheelRough := float32(0.64)
	wheelMetal := float32(0.15)
	upholsteryHex := "#6b2626"

	switch cfg.style {
	case MeshChariotStyleCarriage:
		bodyRough = 0.34
		trimRough = 0.24
		trimMetal = 0.92
		upholsteryHex = "#6e1824"
	case MeshChariotStyleStagecoach:
		bodyRough = 0.70
		trimRough = 0.44
		trimMetal = 0.80
		upholsteryHex = "#543822"
	case MeshChariotStyleSled:
		bodyRough = 0.78
		trimRough = 0.46
		trimMetal = 0.82
		upholsteryHex = "#4f3a2b"
	case MeshChariotStyleRickshaw:
		bodyRough = 0.38
		trimRough = 0.28
		trimMetal = 0.88
		upholsteryHex = "#262228"
	}

	upholsteryCol, _ := mchtParseHexRGBLinear(upholsteryHex)
	tireCol := [3]float64{
		mchtSRGBToLinear(0.16),
		mchtSRGBToLinear(0.17),
		mchtSRGBToLinear(0.19),
	}
	glassCol := [3]float64{
		mchtSRGBToLinear(0.14),
		mchtSRGBToLinear(0.20),
		mchtSRGBToLinear(0.25),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mchtBucket {
		return &mchtBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
			},
		}
	}

	b := &mchtBuilder{}
	b.buckets[mchtMatBody] = makeBucket("chariot_body", cfg.bodyColor, bodyRough, 0.0)
	b.buckets[mchtMatTrim] = makeBucket("chariot_trim", cfg.trimColor, trimRough, trimMetal)
	b.buckets[mchtMatWheel] = makeBucket("chariot_wheel", cfg.wheelColor, wheelRough, wheelMetal)
	b.buckets[mchtMatTire] = makeBucket("chariot_tire", tireCol, 0.38, 0.88)
	b.buckets[mchtMatUpholstery] = makeBucket("chariot_upholstery", upholsteryCol, 0.84, 0.0)
	b.buckets[mchtMatGlass] = makeBucket("chariot_glass", glassCol, 0.12, 0.10)
	return b
}

func (b *mchtBuilder) Finalize(cfg mchtNormalizedOpts) (*scenemodel.Built, MeshChariotReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshChariotReport{}, errors.New("gen mesh chariot: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chariot")
	if err := root.AddChild(node); err != nil {
		return nil, MeshChariotReport{}, fmt.Errorf("gen mesh chariot: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chariot": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chariot",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshChariotReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Spokes:    cfg.spokes,
		Scythes:   cfg.scythes,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mchtCleanVec3(bMin),
		BoundsMax: mchtCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Roman War Chariot
// ---------------------------------------------------------------------------

func mchtBuildRoman(b *mchtBuilder, cfg mchtNormalizedOpts, rng *mchtRNG) {
	L := cfg.length
	W := L * 0.68
	wheelR := L * 0.36
	axleZ := -L * 0.14
	axleY := wheelR
	wheelX := W*0.5 + L*0.11
	phaseL := rng.Float64() * 2 * math.Pi
	phaseR := rng.Float64() * 2 * math.Pi

	// Heavy timber axle beam with bronze end collars.
	mchtAddCylinder(b.buckets[mchtMatWheel],
		[3]float64{-wheelX - L*0.04, axleY, axleZ},
		[3]float64{wheelX + L*0.04, axleY, axleZ},
		L*0.036, L*0.036, 12, true, true)
	for _, side := range []float64{-1, 1} {
		mchtAddCylinder(b.buckets[mchtMatTrim],
			[3]float64{side * (W * 0.50), axleY, axleZ},
			[3]float64{side * (wheelX - L*0.05), axleY, axleZ},
			L*0.042, L*0.042, 12, true, true)
	}

	// Left and right bronze-trimmed spoked wheels, with optional hub scythe blades.
	mchtAddSpokedWheel(b, -wheelX, axleY, axleZ, wheelR, L*0.045, L*0.048, cfg.spokes, phaseL, cfg.scythes, -1)
	mchtAddSpokedWheel(b, wheelX, axleY, axleZ, wheelR, L*0.045, L*0.048, cfg.spokes, phaseR, cfg.scythes, 1)

	// Standing floor deck (slatted planks + perimeter frame) mounted above axle.
	deckY := axleY + L*0.045
	deckThick := L * 0.036
	deckHalfW := W * 0.46
	deckBackZ := axleZ - L*0.26
	deckFrontZ := axleZ + L*0.34
	deckLen := deckFrontZ - deckBackZ
	deckCenterZ := 0.5 * (deckBackZ + deckFrontZ)

	// Under-deck chassis rails.
	for _, sx := range []float64{-deckHalfW * 0.72, 0, deckHalfW * 0.72} {
		mchtAddBox(b.buckets[mchtMatWheel], sx, deckY-deckThick*0.65, deckCenterZ, L*0.045, deckThick*0.75, deckLen*0.95)
	}
	// Slatted standing planks.
	plankCount := 7
	plankGap := L * 0.008
	plankW := (deckHalfW*2 - float64(plankCount-1)*plankGap) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -deckHalfW + plankW*0.5 + float64(i)*(plankW+plankGap)
		jitterY := (rng.Float64() - 0.5) * L * 0.003
		mchtAddBox(b.buckets[mchtMatBody], px, deckY+jitterY, deckCenterZ, plankW, deckThick, deckLen)
	}
	// Rear bronze threshold bar.
	mchtAddBox(b.buckets[mchtMatTrim], 0, deckY+deckThick*0.55, deckBackZ+L*0.02, deckHalfW*2.02, L*0.025, L*0.035)

	// Curved U-shaped front & side breastwork shield (open at rear -Z).
	wallBaseY := deckY + deckThick*0.45
	wallFrontH := L * 0.56
	wallRearH := L * 0.34
	wallThick := L * 0.042
	arcSegs := 18
	uRadiusX := deckHalfW
	uRadiusZ := L * 0.30
	arcCenterZ := deckFrontZ - uRadiusZ*0.18

	// Build U-shaped path points in XZ from rear-left (-X, back) -> front arc -> rear-right (+X, back).
	type pt2 struct{ x, z, h float64 }
	var uPts []pt2
	// Left straight flank from rear to arc tangent.
	sideSteps := 4
	for i := 0; i < sideSteps; i++ {
		t := float64(i) / float64(sideSteps)
		z := deckBackZ + t*(arcCenterZ-deckBackZ)
		h := wallRearH + t*(wallFrontH-wallRearH)*0.45
		uPts = append(uPts, pt2{-uRadiusX, z, h})
	}
	// Front semicircular arc from angle pi (left) through pi/2 (+Z front) to 0 (right).
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := math.Pi * (1.0 - t)
		x := math.Cos(ang) * uRadiusX
		z := arcCenterZ + math.Sin(ang)*uRadiusZ
		crest := math.Sin(ang)
		h := wallRearH + (wallFrontH-wallRearH)*(0.45+0.55*crest)
		uPts = append(uPts, pt2{x, z, h})
	}
	// Right straight flank from arc tangent back to rear.
	for i := 1; i <= sideSteps; i++ {
		t := float64(i) / float64(sideSteps)
		z := arcCenterZ - t*(arcCenterZ-deckBackZ)
		h := wallRearH + (1.0-t)*(wallFrontH-wallRearH)*0.45
		uPts = append(uPts, pt2{uRadiusX, z, h})
	}

	for i := 0; i+1 < len(uPts); i++ {
		p0, p1 := uPts[i], uPts[i+1]
		dx, dz := p1.x-p0.x, p1.z-p0.z
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-6 {
			continue
		}
		// Outward normal for path going left -> front -> right.
		nx, nz := -dz/segLen, dx/segLen
		tx, tz := dx/segLen, dz/segLen
		midX, midZ := 0.5*(p0.x+p1.x), 0.5*(p0.z+p1.z)
		midH := 0.5 * (p0.h + p1.h)

		// Main wooden shield panel.
		mchtAddOrientedBox(b.buckets[mchtMatBody],
			[3]float64{midX, wallBaseY + midH*0.5, midZ},
			[3]float64{tx, 0, tz},
			[3]float64{0, 1, 0},
			[3]float64{nx, 0, nz},
			segLen*1.03, midH, wallThick)

		// Top bronze coping rail.
		mchtAddOrientedBox(b.buckets[mchtMatTrim],
			[3]float64{midX, wallBaseY + midH + L*0.018, midZ},
			[3]float64{tx, 0, tz},
			[3]float64{0, 1, 0},
			[3]float64{nx, 0, nz},
			segLen*1.05, L*0.036, wallThick*1.35)

		// Lower bronze skirt band.
		mchtAddOrientedBox(b.buckets[mchtMatTrim],
			[3]float64{midX, wallBaseY + L*0.04, midZ},
			[3]float64{tx, 0, tz},
			[3]float64{0, 1, 0},
			[3]float64{nx, 0, nz},
			segLen*1.04, L*0.045, wallThick*1.18)

		// Vertical bronze reinforcement ribs at intervals.
		if i%3 == 0 {
			mchtAddOrientedBox(b.buckets[mchtMatTrim],
				[3]float64{midX + nx*wallThick*0.42, wallBaseY + midH*0.5, midZ + nz*wallThick*0.42},
				[3]float64{tx, 0, tz},
				[3]float64{0, 1, 0},
				[3]float64{nx, 0, nz},
				L*0.028, midH*0.92, L*0.022)
		}
	}

	// Front embossed bronze eagle/sun medallion shield boss.
	frontZ := arcCenterZ + uRadiusZ + wallThick*0.6
	bossY := wallBaseY + wallFrontH*0.56
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{0, bossY, frontZ - L*0.01},
		[3]float64{0, bossY, frontZ + L*0.035},
		L*0.13, L*0.08, 16, false, true)

	// Rear hand-grip loops at the two open side rails.
	for _, side := range []float64{-1, 1} {
		mchtAddCylinder(b.buckets[mchtMatTrim],
			[3]float64{side * uRadiusX, wallBaseY, deckBackZ},
			[3]float64{side * uRadiusX, wallBaseY + wallRearH + L*0.04, deckBackZ},
			L*0.024, L*0.024, 10, true, true)
	}

	// Curved forward draft pole extending toward +Z to the horse yoke.
	poleSegs := 10
	poleStartZ := axleZ
	poleEndZ := deckFrontZ + L*1.18
	poleBaseY := axleY - L*0.02
	poleTipY := axleY + L*0.26
	var prev [3]float64
	for i := 0; i <= poleSegs; i++ {
		t := float64(i) / float64(poleSegs)
		z := poleStartZ + t*(poleEndZ-poleStartZ)
		y := poleBaseY + (poleTipY-poleBaseY)*math.Pow(t, 1.35)
		cur := [3]float64{0, y, z}
		if i > 0 {
			r0 := L * (0.038 - 0.010*float64(i-1)/float64(poleSegs))
			r1 := L * (0.038 - 0.010*t)
			mchtAddCylinder(b.buckets[mchtMatBody], prev, cur, r0, r1, 10, i == 1, i == poleSegs)
		}
		prev = cur
	}
	// Bronze finial cap on draft pole tip.
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{0, poleTipY, poleEndZ - L*0.04},
		[3]float64{0, poleTipY + L*0.01, poleEndZ + L*0.06},
		L*0.032, L*0.014, 10, true, true)

	// Cross-yoke bar with curved horse neck arches and bronze rings.
	yokeZ := poleEndZ - L*0.10
	yokeY := poleTipY - L*0.01
	yokeHalfW := L * 0.48
	mchtAddCylinder(b.buckets[mchtMatBody],
		[3]float64{-yokeHalfW, yokeY, yokeZ},
		[3]float64{yokeHalfW, yokeY, yokeZ},
		L*0.028, L*0.028, 10, true, true)
	for _, side := range []float64{-1, 1} {
		archCenterX := side * yokeHalfW * 0.58
		archR := L * 0.13
		archSegs := 8
		for i := 0; i < archSegs; i++ {
			a0 := math.Pi * float64(i) / float64(archSegs)
			a1 := math.Pi * float64(i+1) / float64(archSegs)
			p0 := [3]float64{archCenterX + math.Cos(a0)*archR, yokeY - math.Sin(a0)*archR*0.75, yokeZ}
			p1 := [3]float64{archCenterX + math.Cos(a1)*archR, yokeY - math.Sin(a1)*archR*0.75, yokeZ}
			mchtAddCylinder(b.buckets[mchtMatTrim], p0, p1, L*0.016, L*0.016, 8, i == 0, i == archSegs-1)
		}
	}

	// Floor leather/rug standing mat for visual contrast.
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, deckY+deckThick*0.58, deckCenterZ+L*0.02, deckHalfW*1.55, L*0.014, deckLen*0.78)
}

// ---------------------------------------------------------------------------
// Style 2: Victorian Royal Carriage
// ---------------------------------------------------------------------------

func mchtBuildCarriage(b *mchtBuilder, cfg mchtNormalizedOpts, rng *mchtRNG) {
	L := cfg.length
	W := L * 0.44
	rearR := L * 0.24
	frontR := L * 0.17
	rearZ := -L * 0.34
	frontZ := L * 0.34
	wheelX := W*0.5 + L*0.075

	// Front and rear axles.
	mchtAddCylinder(b.buckets[mchtMatTire],
		[3]float64{-wheelX - L*0.02, rearR, rearZ},
		[3]float64{wheelX + L*0.02, rearR, rearZ},
		L*0.020, L*0.020, 10, true, true)
	mchtAddCylinder(b.buckets[mchtMatTire],
		[3]float64{-wheelX - L*0.02, frontR, frontZ},
		[3]float64{wheelX + L*0.02, frontR, frontZ},
		L*0.018, L*0.018, 10, true, true)

	// 4 spoked wheels (large rear, smaller front).
	mchtAddSpokedWheel(b, -wheelX, rearR, rearZ, rearR, L*0.026, L*0.028, cfg.spokes, rng.Float64()*6.28, false, -1)
	mchtAddSpokedWheel(b, wheelX, rearR, rearZ, rearR, L*0.026, L*0.028, cfg.spokes, rng.Float64()*6.28, false, 1)
	mchtAddSpokedWheel(b, -wheelX, frontR, frontZ, frontR, L*0.024, L*0.024, cfg.spokes, rng.Float64()*6.28, false, -1)
	mchtAddSpokedWheel(b, wheelX, frontR, frontZ, frontR, L*0.024, L*0.024, cfg.spokes, rng.Float64()*6.28, false, 1)

	// Undercarriage chassis rails and curved C-springs.
	chassisY := frontR + L*0.08
	for _, side := range []float64{-1, 1} {
		rx := side * W * 0.38
		mchtAddCylinder(b.buckets[mchtMatTire],
			[3]float64{rx, rearR + L*0.02, rearZ},
			[3]float64{rx, frontR + L*0.02, frontZ},
			L*0.022, L*0.022, 8, true, true)
		// Rear & front ornate C-spring arcs.
		mchtAddCSpring(b.buckets[mchtMatTrim], rx, rearR+L*0.02, rearZ, -1, L*0.14, L*0.016)
		mchtAddCSpring(b.buckets[mchtMatTrim], rx, frontR+L*0.02, frontZ, 1, L*0.12, L*0.015)
	}

	// Curved royal cabin body (boat-shaped tapered lower hull + vertical upper cabin).
	cabBaseY := chassisY + L*0.05
	cabLowerH := L * 0.22
	cabUpperH := L * 0.24
	cabLen := L * 0.46
	cabCenterZ := -L * 0.03

	// Lower curved boat hull in 4 vertical slices tapering wider upward.
	hullSlices := 4
	for i := 0; i < hullSlices; i++ {
		t := float64(i) / float64(hullSlices)
		tNext := float64(i+1) / float64(hullSlices)
		tMid := 0.5 * (t + tNext)
		sy := cabLowerH / float64(hullSlices)
		y := cabBaseY + tMid*cabLowerH
		wSlice := W * (0.76 + 0.24*math.Sin(tMid*math.Pi*0.5))
		lSlice := cabLen * (0.78 + 0.22*math.Sin(tMid*math.Pi*0.5))
		mchtAddBox(b.buckets[mchtMatBody], 0, y, cabCenterZ, wSlice, sy*1.04, lSlice)
	}

	// Gilded waist molding belt wrapping the cabin.
	waistY := cabBaseY + cabLowerH
	mchtAddBox(b.buckets[mchtMatTrim], 0, waistY, cabCenterZ, W*1.04, L*0.026, cabLen*1.03)

	// Upper cabin corner pillars, front/back walls, and side window cutouts.
	roofBaseY := waistY + cabUpperH
	pillarW := L * 0.042
	// Front and rear upper walls.
	mchtAddBox(b.buckets[mchtMatBody], 0, waistY+cabUpperH*0.5, cabCenterZ-cabLen*0.47, W*0.98, cabUpperH, L*0.036)
	mchtAddBox(b.buckets[mchtMatBody], 0, waistY+cabUpperH*0.5, cabCenterZ+cabLen*0.47, W*0.98, cabUpperH, L*0.036)
	// Four corner posts + two mid door posts per side.
	for _, sx := range []float64{-1, 1} {
		px := sx * (W*0.5 - pillarW*0.45)
		for _, pz := range []float64{-0.46, -0.17, 0.17, 0.46} {
			mchtAddBox(b.buckets[mchtMatBody], px, waistY+cabUpperH*0.5, cabCenterZ+cabLen*pz, pillarW, cabUpperH, pillarW)
		}
		// Side window glass panes (3 bays: rear quarter, door window, front quarter).
		for _, wz := range []float64{-0.315, 0.0, 0.315} {
			winL := cabLen * 0.24
			if wz == 0 {
				winL = cabLen * 0.28
			}
			mchtAddBox(b.buckets[mchtMatGlass], sx*(W*0.48), waistY+cabUpperH*0.52, cabCenterZ+cabLen*wz, L*0.012, cabUpperH*0.74, winL)
			// Gilded window surround frame.
			mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.505), waistY+cabUpperH*0.90, cabCenterZ+cabLen*wz, L*0.016, L*0.016, winL*1.04)
			mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.505), waistY+cabUpperH*0.14, cabCenterZ+cabLen*wz, L*0.016, L*0.016, winL*1.04)
		}
		// Door handle and lower gilded molding scroll.
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.52), waistY-L*0.03, cabCenterZ+cabLen*0.12, L*0.022, L*0.014, L*0.045)
		// Entry stirrup step below door.
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.54), cabBaseY-L*0.04, cabCenterZ, L*0.09, L*0.016, L*0.14)
		// Ornate carriage brass side lanterns near front corners.
		lanternX := sx * (W*0.5 + L*0.045)
		lanternY := roofBaseY - L*0.05
		lanternZ := cabCenterZ + cabLen*0.48
		mchtAddBox(b.buckets[mchtMatTrim], lanternX, lanternY, lanternZ, L*0.048, L*0.075, L*0.048)
		mchtAddBox(b.buckets[mchtMatGlass], lanternX, lanternY, lanternZ, L*0.038, L*0.045, L*0.052)
	}

	// Crowned royal roof with gilded cornice trim and central finial.
	roofPeakH := L * 0.095
	roofSteps := 4
	for i := 0; i < roofSteps; i++ {
		t := float64(i) / float64(roofSteps)
		y := roofBaseY + (t+0.5/float64(roofSteps))*roofPeakH
		shrink := 1.0 - 0.18*t*t
		mchtAddBox(b.buckets[mchtMatBody], 0, y, cabCenterZ, W*1.04*shrink, roofPeakH/float64(roofSteps)*1.1, cabLen*1.04*shrink)
	}
	// Gilded roof cornice molding & central crown orb finial.
	mchtAddBox(b.buckets[mchtMatTrim], 0, roofBaseY+L*0.012, cabCenterZ, W*1.08, L*0.026, cabLen*1.08)
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{0, roofBaseY + roofPeakH, cabCenterZ},
		[3]float64{0, roofBaseY + roofPeakH + L*0.065, cabCenterZ},
		L*0.045, L*0.022, 12, true, true)

	// Elevated front driver's box seat + upholstered cushion + footboard.
	driverZ := frontZ - L*0.02
	driverBaseY := chassisY + L*0.14
	mchtAddBox(b.buckets[mchtMatBody], 0, driverBaseY, driverZ, W*0.76, L*0.16, L*0.18)
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, driverBaseY+L*0.10, driverZ, W*0.72, L*0.048, L*0.16)
	mchtAddBox(b.buckets[mchtMatTrim], 0, driverBaseY+L*0.13, driverZ-L*0.08, W*0.78, L*0.06, L*0.022)
	// Angled footboard in front of driver box.
	mchtAddOrientedBox(b.buckets[mchtMatBody],
		[3]float64{0, driverBaseY - L*0.02, driverZ + L*0.16},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.866, -0.5},
		[3]float64{0, 0.5, 0.866},
		W*0.70, L*0.12, L*0.024)

	// Rear footman's standing platform.
	mchtAddBox(b.buckets[mchtMatBody], 0, cabBaseY+L*0.02, rearZ-L*0.06, W*0.72, L*0.032, L*0.16)
	mchtAddBox(b.buckets[mchtMatTrim], 0, cabBaseY+L*0.05, rearZ-L*0.13, W*0.74, L*0.024, L*0.022)

	// Front draft pole & whiffletree crossbar.
	mchtAddCylinder(b.buckets[mchtMatWheel],
		[3]float64{0, frontR + L*0.03, frontZ},
		[3]float64{0, frontR + L*0.11, frontZ + L*0.42},
		L*0.022, L*0.016, 8, true, true)
	mchtAddBox(b.buckets[mchtMatTrim], 0, frontR+L*0.05, frontZ+L*0.18, W*0.86, L*0.024, L*0.028)
}

// ---------------------------------------------------------------------------
// Style 3: Frontier / Wild-West Stagecoach
// ---------------------------------------------------------------------------

func mchtBuildStagecoach(b *mchtBuilder, cfg mchtNormalizedOpts, rng *mchtRNG) {
	L := cfg.length
	W := L * 0.45
	rearR := L * 0.24
	frontR := L * 0.19
	rearZ := -L * 0.35
	frontZ := L * 0.35
	wheelX := W*0.5 + L*0.075

	// Front and rear heavy wooden axles.
	mchtAddBox(b.buckets[mchtMatWheel], 0, rearR, rearZ, wheelX*2+L*0.04, L*0.042, L*0.042)
	mchtAddBox(b.buckets[mchtMatWheel], 0, frontR, frontZ, wheelX*2+L*0.04, L*0.040, L*0.040)

	// 4 sturdy spoked wooden wheels with iron tires.
	mchtAddSpokedWheel(b, -wheelX, rearR, rearZ, rearR, L*0.030, L*0.030, cfg.spokes, rng.Float64()*6.28, false, -1)
	mchtAddSpokedWheel(b, wheelX, rearR, rearZ, rearR, L*0.030, L*0.030, cfg.spokes, rng.Float64()*6.28, false, 1)
	mchtAddSpokedWheel(b, -wheelX, frontR, frontZ, frontR, L*0.028, L*0.026, cfg.spokes, rng.Float64()*6.28, false, -1)
	mchtAddSpokedWheel(b, wheelX, frontR, frontZ, frontR, L*0.028, L*0.026, cfg.spokes, rng.Float64()*6.28, false, 1)

	// Undercarriage reach beams and thoroughbrace leather suspension straps.
	chassisY := frontR + L*0.07
	for _, side := range []float64{-1, 1} {
		rx := side * W * 0.40
		mchtAddBox(b.buckets[mchtMatWheel], rx, chassisY, 0, L*0.040, L*0.040, frontZ-rearZ)
		// Leather thoroughbrace strap loops.
		mchtAddBox(b.buckets[mchtMatUpholstery], rx, chassisY+L*0.04, 0, L*0.032, L*0.018, L*0.56)
	}

	// Main wooden passenger cabin (slightly tapered lower rocker + vertical window cabin).
	cabBaseY := chassisY + L*0.05
	cabLowerH := L * 0.21
	cabUpperH := L * 0.23
	cabLen := L * 0.48
	cabCenterZ := -L * 0.02

	mchtAddBox(b.buckets[mchtMatBody], 0, cabBaseY+cabLowerH*0.25, cabCenterZ, W*0.92, cabLowerH*0.52, cabLen*0.92)
	mchtAddBox(b.buckets[mchtMatBody], 0, cabBaseY+cabLowerH*0.75, cabCenterZ, W, cabLowerH*0.52, cabLen)

	waistY := cabBaseY + cabLowerH
	roofBaseY := waistY + cabUpperH

	// Front and rear solid plank walls.
	mchtAddBox(b.buckets[mchtMatBody], 0, waistY+cabUpperH*0.5, cabCenterZ-cabLen*0.47, W, cabUpperH, L*0.038)
	mchtAddBox(b.buckets[mchtMatBody], 0, waistY+cabUpperH*0.5, cabCenterZ+cabLen*0.47, W, cabUpperH, L*0.038)

	// Side entry doors, window openings, iron hinges, and side step stirrups.
	postW := L * 0.040
	for _, sx := range []float64{-1, 1} {
		px := sx * (W*0.5 - postW*0.45)
		for _, pz := range []float64{-0.46, -0.18, 0.18, 0.46} {
			mchtAddBox(b.buckets[mchtMatBody], px, waistY+cabUpperH*0.5, cabCenterZ+cabLen*pz, postW, cabUpperH, postW)
		}
		// Door outline molding & iron hinges.
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.505), cabBaseY+cabLowerH*0.5, cabCenterZ-cabLen*0.18, L*0.012, cabLowerH*0.9, L*0.016)
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.505), cabBaseY+cabLowerH*0.5, cabCenterZ+cabLen*0.18, L*0.012, cabLowerH*0.9, L*0.016)
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.515), waistY-L*0.03, cabCenterZ+cabLen*0.12, L*0.020, L*0.014, L*0.040)
		// Recessed dark window glass in the 3 side bays.
		for _, wz := range []float64{-0.32, 0.0, 0.32} {
			winL := cabLen * 0.25
			mchtAddBox(b.buckets[mchtMatGlass], sx*(W*0.48), waistY+cabUpperH*0.54, cabCenterZ+cabLen*wz, L*0.012, cabUpperH*0.72, winL)
		}
		// Iron entry step stirrup below door.
		mchtAddBox(b.buckets[mchtMatTrim], sx*(W*0.53), cabBaseY-L*0.05, cabCenterZ, L*0.085, L*0.015, L*0.12)
	}

	// Flat-crowned wooden roof.
	roofThick := L * 0.045
	mchtAddBox(b.buckets[mchtMatBody], 0, roofBaseY+roofThick*0.5, cabCenterZ, W*1.04, roofThick, cabLen*1.04)

	// Iconic rooftop luggage rack railing around back & left/right sides.
	railY := roofBaseY + roofThick
	railH := L * 0.095
	railR := L * 0.010
	railX := W * 0.49
	railBackZ := cabCenterZ - cabLen*0.48
	railFrontZ := cabCenterZ + cabLen*0.42
	// Top horizontal iron rails.
	mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{-railX, railY + railH, railBackZ}, [3]float64{-railX, railY + railH, railFrontZ}, railR, railR, 8, true, true)
	mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{railX, railY + railH, railBackZ}, [3]float64{railX, railY + railH, railFrontZ}, railR, railR, 8, true, true)
	mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{-railX, railY + railH, railBackZ}, [3]float64{railX, railY + railH, railBackZ}, railR, railR, 8, true, true)
	// Vertical railing pickets.
	for i := 0; i <= 5; i++ {
		tz := railBackZ + float64(i)/5.0*(railFrontZ-railBackZ)
		mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{-railX, railY, tz}, [3]float64{-railX, railY + railH, tz}, railR*0.85, railR*0.85, 6, true, true)
		mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{railX, railY, tz}, [3]float64{railX, railY + railH, tz}, railR*0.85, railR*0.85, 6, true, true)
	}
	for i := 1; i <= 3; i++ {
		tx := -railX + float64(i)/4.0*(railX*2)
		mchtAddCylinder(b.buckets[mchtMatTrim], [3]float64{tx, railY, railBackZ}, [3]float64{tx, railY + railH, railBackZ}, railR*0.85, railR*0.85, 6, true, true)
	}

	// Front elevated driver's bench + leather seat + angled footboard + iron grab rails.
	benchZ := cabCenterZ + cabLen*0.5 + L*0.09
	benchY := waistY + L*0.04
	mchtAddBox(b.buckets[mchtMatBody], 0, benchY-L*0.05, benchZ, W*0.92, L*0.10, L*0.16)
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, benchY+L*0.025, benchZ, W*0.86, L*0.045, L*0.15)
	for _, sx := range []float64{-1, 1} {
		mchtAddBox(b.buckets[mchtMatTrim], sx*W*0.45, benchY+L*0.06, benchZ, L*0.018, L*0.08, L*0.14)
	}
	mchtAddOrientedBox(b.buckets[mchtMatBody],
		[3]float64{0, benchY - L*0.09, benchZ + L*0.14},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.85, -0.52},
		[3]float64{0, 0.52, 0.85},
		W*0.84, L*0.13, L*0.025)

	// Rear trapezoidal leather luggage boot trunk.
	bootZ := cabCenterZ - cabLen*0.5 - L*0.10
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, cabBaseY+cabLowerH*0.45, bootZ, W*0.84, cabLowerH*0.85, L*0.18)
	mchtAddBox(b.buckets[mchtMatTrim], 0, cabBaseY+cabLowerH*0.45, bootZ-L*0.092, W*0.86, L*0.022, L*0.012)

	// Forward draft pole & doubletree yoke.
	mchtAddCylinder(b.buckets[mchtMatWheel],
		[3]float64{0, frontR + L*0.03, frontZ},
		[3]float64{0, frontR + L*0.10, frontZ + L*0.44},
		L*0.024, L*0.018, 8, true, true)
	mchtAddBox(b.buckets[mchtMatWheel], 0, frontR+L*0.05, frontZ+L*0.16, W*0.92, L*0.028, L*0.032)
}

// ---------------------------------------------------------------------------
// Style 4: Nordic / Winter Snow Sled & Dogsled
// ---------------------------------------------------------------------------

func mchtBuildSled(b *mchtBuilder, cfg mchtNormalizedOpts, rng *mchtRNG) {
	L := cfg.length
	W := L * 0.42
	runnerX := W * 0.46
	runnerThick := L * 0.026
	runnerWidth := L * 0.040
	shoeThick := L * 0.008
	deckY := L * 0.16

	// Twin curved wooden ski runners with forged steel underside shoes and upswept front tips.
	flatBackZ := -L * 0.50
	flatFrontZ := L * 0.24
	curveSegs := 12
	curveLen := L * 0.26
	curveRise := L * 0.22

	for _, side := range []float64{-1, 1} {
		rx := side * runnerX
		// Flat ground-contact runner section.
		flatLen := flatFrontZ - flatBackZ
		flatMidZ := 0.5 * (flatBackZ + flatFrontZ)
		mchtAddBox(b.buckets[mchtMatTire], rx, shoeThick*0.5, flatMidZ, runnerWidth*0.95, shoeThick, flatLen)
		mchtAddBox(b.buckets[mchtMatWheel], rx, shoeThick+runnerThick*0.5, flatMidZ, runnerWidth, runnerThick, flatLen)

		// Upswept front curve of runner.
		prevZ, prevY := flatFrontZ, shoeThick+runnerThick*0.5
		for i := 1; i <= curveSegs; i++ {
			t := float64(i) / float64(curveSegs)
			ang := t * math.Pi * 0.52
			z := flatFrontZ + math.Sin(ang)*curveLen
			y := shoeThick + runnerThick*0.5 + (1.0-math.Cos(ang))*curveRise
			dz := z - prevZ
			dy := y - prevY
			segLen := math.Hypot(dz, dy)
			if segLen > 1e-6 {
				tz, ty := dz/segLen, dy/segLen
				nz, ny := -ty, tz
				midZ, midY := 0.5*(prevZ+z), 0.5*(prevY+y)
				mchtAddOrientedBox(b.buckets[mchtMatWheel],
					[3]float64{rx, midY, midZ},
					[3]float64{1, 0, 0},
					[3]float64{0, ny, nz},
					[3]float64{0, ty, tz},
					runnerWidth, runnerThick, segLen*1.08)
				// Steel shoe along underside of curve.
				mchtAddOrientedBox(b.buckets[mchtMatTire],
					[3]float64{rx, midY - ny*runnerThick*0.55, midZ - nz*runnerThick*0.55},
					[3]float64{1, 0, 0},
					[3]float64{0, ny, nz},
					[3]float64{0, ty, tz},
					runnerWidth*0.92, shoeThick, segLen*1.06)
			}
			prevZ, prevY = z, y
		}
	}

	// Front curved brush bow connecting the two upswept runner tips.
	tipZ := flatFrontZ + math.Sin(math.Pi*0.52)*curveLen
	tipY := shoeThick + runnerThick*0.5 + (1.0-math.Cos(math.Pi*0.52))*curveRise
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{-runnerX, tipY, tipZ},
		[3]float64{runnerX, tipY, tipZ},
		L*0.016, L*0.016, 10, true, true)
	// Swept brush bow arch slightly ahead of runner tips.
	bowSegs := 10
	for i := 0; i < bowSegs; i++ {
		t0 := float64(i) / float64(bowSegs)
		t1 := float64(i+1) / float64(bowSegs)
		a0 := math.Pi * (1.0 - t0)
		a1 := math.Pi * (1.0 - t1)
		p0 := [3]float64{math.Cos(a0) * runnerX, tipY + L*0.03*math.Sin(a0), tipZ + L*0.08*math.Sin(a0)}
		p1 := [3]float64{math.Cos(a1) * runnerX, tipY + L*0.03*math.Sin(a1), tipZ + L*0.08*math.Sin(a1)}
		mchtAddCylinder(b.buckets[mchtMatTrim], p0, p1, L*0.015, L*0.015, 8, i == 0, i == bowSegs-1)
	}

	// Vertical stanchions and cross-stretchers supporting the slatted cargo deck.
	deckBackZ := -L * 0.34
	deckFrontZ := L * 0.28
	stanchionZs := []float64{-0.30, -0.10, 0.10, 0.25}
	for _, zFrac := range stanchionZs {
		sz := L * zFrac
		for _, side := range []float64{-1, 1} {
			mchtAddBox(b.buckets[mchtMatWheel], side*runnerX, (shoeThick+runnerThick+deckY)*0.5, sz, L*0.028, deckY-shoeThick-runnerThick, L*0.032)
			// Iron corner bracket.
			mchtAddBox(b.buckets[mchtMatTrim], side*runnerX, deckY-L*0.015, sz, L*0.034, L*0.022, L*0.038)
		}
		// Crossbar stretcher.
		mchtAddBox(b.buckets[mchtMatWheel], 0, deckY-L*0.016, sz, runnerX*2+L*0.03, L*0.026, L*0.032)
	}

	// Slatted wooden cargo deck.
	deckLen := deckFrontZ - deckBackZ
	deckMidZ := 0.5 * (deckBackZ + deckFrontZ)
	slatCount := 6
	slatGap := L * 0.012
	slatW := (W - float64(slatCount-1)*slatGap) / float64(slatCount)
	for i := 0; i < slatCount; i++ {
		sx := -W*0.5 + slatW*0.5 + float64(i)*(slatW+slatGap)
		jitter := (rng.Float64() - 0.5) * L * 0.002
		mchtAddBox(b.buckets[mchtMatBody], sx, deckY+L*0.012+jitter, deckMidZ, slatW, L*0.020, deckLen)
	}

	// Side cargo rails + rear musher's tall push handlebar.
	railTopY := deckY + L*0.18
	handleTopY := deckY + L*0.36
	handleZ := deckBackZ - L*0.02
	for _, side := range []float64{-1, 1} {
		sx := side * (W*0.5 - L*0.015)
		// Top longitudinal side rail curving down to front brush bow.
		mchtAddCylinder(b.buckets[mchtMatBody],
			[3]float64{sx, railTopY, deckBackZ},
			[3]float64{sx, railTopY - L*0.02, deckFrontZ},
			L*0.016, L*0.016, 8, true, true)
		mchtAddCylinder(b.buckets[mchtMatBody],
			[3]float64{sx, railTopY - L*0.02, deckFrontZ},
			[3]float64{side * runnerX, tipY, tipZ},
			L*0.015, L*0.014, 8, true, true)
		// Mid side rail.
		mchtAddCylinder(b.buckets[mchtMatBody],
			[3]float64{sx, deckY + L*0.095, deckBackZ},
			[3]float64{sx, deckY + L*0.095, deckFrontZ},
			L*0.012, L*0.012, 8, true, true)
		// Side stanchion posts up to rail.
		for _, zFrac := range stanchionZs {
			mchtAddCylinder(b.buckets[mchtMatBody],
				[3]float64{sx, deckY + L*0.01, L * zFrac},
				[3]float64{sx, railTopY, L * zFrac},
				L*0.013, L*0.012, 8, true, true)
		}
		// Tall rear push handlebar upright angled slightly back.
		mchtAddCylinder(b.buckets[mchtMatBody],
			[3]float64{sx, deckY + L*0.01, deckBackZ + L*0.02},
			[3]float64{sx, handleTopY, handleZ - L*0.05},
			L*0.018, L*0.016, 10, true, true)
		// Diagonal brace from rear runner to handlebar upright.
		mchtAddCylinder(b.buckets[mchtMatWheel],
			[3]float64{side * runnerX, shoeThick + runnerThick, flatBackZ + L*0.06},
			[3]float64{sx, deckY + L*0.16, handleZ - L*0.01},
			L*0.013, L*0.013, 8, true, true)
	}

	// Horizontal musher push crossbar with iron end collars.
	mchtAddCylinder(b.buckets[mchtMatBody],
		[3]float64{-W*0.5 + L*0.01, handleTopY, handleZ - L*0.05},
		[3]float64{W*0.5 - L*0.01, handleTopY, handleZ - L*0.05},
		L*0.018, L*0.018, 10, true, true)
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{-W * 0.24, handleTopY, handleZ - L*0.05},
		[3]float64{W * 0.24, handleTopY, handleZ - L*0.05},
		L*0.021, L*0.021, 10, true, true)

	// Padded blanket / cargo pack resting on the slatted bed.
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, deckY+L*0.065, deckMidZ-L*0.04, W*0.74, L*0.085, deckLen*0.54)
}

// ---------------------------------------------------------------------------
// Style 5: East-Asian Passenger Rickshaw
// ---------------------------------------------------------------------------

func mchtBuildRickshaw(b *mchtBuilder, cfg mchtNormalizedOpts, rng *mchtRNG) {
	L := cfg.length
	W := L * 0.50
	wheelR := L * 0.34
	axleZ := -L * 0.08
	axleY := wheelR
	wheelX := W*0.5 + L*0.085

	// Light steel axle + elliptic leaf springs.
	mchtAddCylinder(b.buckets[mchtMatTire],
		[3]float64{-wheelX - L*0.02, axleY, axleZ},
		[3]float64{wheelX + L*0.02, axleY, axleZ},
		L*0.018, L*0.018, 10, true, true)
	for _, side := range []float64{-1, 1} {
		sx := side * W * 0.44
		mchtAddBox(b.buckets[mchtMatTire], sx, axleY+L*0.035, axleZ, L*0.024, L*0.022, L*0.36)
	}

	// 2 tall thin spoked rickshaw wheels.
	mchtAddSpokedWheel(b, -wheelX, axleY, axleZ, wheelR, L*0.024, L*0.026, cfg.spokes, rng.Float64()*6.28, false, -1)
	mchtAddSpokedWheel(b, wheelX, axleY, axleZ, wheelR, L*0.024, L*0.026, cfg.spokes, rng.Float64()*6.28, false, 1)

	// Lacquered passenger cab body (seat box, sloped footboard, curved armrests).
	cabBaseY := axleY + L*0.055
	seatBackZ := axleZ - L*0.20
	seatFrontZ := axleZ + L*0.18
	seatCenterZ := 0.5 * (seatBackZ + seatFrontZ)
	seatLen := seatFrontZ - seatBackZ

	// Under-seat box & lacquered side skirts.
	mchtAddBox(b.buckets[mchtMatBody], 0, cabBaseY+L*0.075, seatCenterZ, W*0.92, L*0.15, seatLen)
	// Rear curved lacquered backrest shell.
	mchtAddOrientedBox(b.buckets[mchtMatBody],
		[3]float64{0, cabBaseY + L*0.31, seatBackZ - L*0.03},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.96, -0.28},
		[3]float64{0, 0.28, 0.96},
		W*0.94, L*0.34, L*0.035)
	// Side armrests & brass rail trim.
	for _, side := range []float64{-1, 1} {
		sx := side * (W * 0.46)
		mchtAddBox(b.buckets[mchtMatBody], sx, cabBaseY+L*0.21, seatCenterZ+L*0.01, L*0.032, L*0.16, seatLen*0.96)
		mchtAddCylinder(b.buckets[mchtMatTrim],
			[3]float64{sx, cabBaseY + L*0.30, seatBackZ},
			[3]float64{sx, cabBaseY + L*0.28, seatFrontZ + L*0.02},
			L*0.014, L*0.014, 8, true, true)
		// Small brass carriage lantern on each front armrest corner.
		mchtAddBox(b.buckets[mchtMatTrim], side*(W*0.50), cabBaseY+L*0.26, seatFrontZ+L*0.03, L*0.038, L*0.062, L*0.038)
	}

	// Sloped passenger footboard & front kickplate.
	footZ := seatFrontZ + L*0.16
	mchtAddBox(b.buckets[mchtMatBody], 0, cabBaseY+L*0.015, footZ, W*0.86, L*0.028, L*0.28)
	mchtAddOrientedBox(b.buckets[mchtMatBody],
		[3]float64{0, cabBaseY + L*0.09, footZ + L*0.14},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.88, 0.47},
		[3]float64{0, -0.47, 0.88},
		W*0.86, L*0.16, L*0.026)
	mchtAddBox(b.buckets[mchtMatTrim], 0, cabBaseY+L*0.16, footZ+L*0.17, W*0.88, L*0.018, L*0.020)

	// Plush padded passenger seat cushion & tufted backrest.
	mchtAddBox(b.buckets[mchtMatUpholstery], 0, cabBaseY+L*0.175, seatCenterZ+L*0.01, W*0.82, L*0.065, seatLen*0.88)
	mchtAddOrientedBox(b.buckets[mchtMatUpholstery],
		[3]float64{0, cabBaseY + L*0.31, seatBackZ + L*0.01},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.96, -0.28},
		[3]float64{0, 0.28, 0.96},
		W*0.82, L*0.28, L*0.055)

	// Curved folding accordion canopy hood overarching the passenger seat.
	hoodPivotY := cabBaseY + L*0.28
	hoodPivotZ := seatBackZ + L*0.06
	hoodRadius := L * 0.44
	hoodSegs := 8
	startAng := -0.18 * math.Pi // slightly behind vertical
	endAng := 0.56 * math.Pi    // arching forward over passenger
	for i := 0; i < hoodSegs; i++ {
		t0 := float64(i) / float64(hoodSegs)
		t1 := float64(i+1) / float64(hoodSegs)
		a0 := startAng + t0*(endAng-startAng)
		a1 := startAng + t1*(endAng-startAng)
		y0 := hoodPivotY + math.Cos(a0)*hoodRadius
		z0 := hoodPivotZ + math.Sin(a0)*hoodRadius
		y1 := hoodPivotY + math.Cos(a1)*hoodRadius
		z1 := hoodPivotZ + math.Sin(a1)*hoodRadius
		dy, dz := y1-y0, z1-z0
		segLen := math.Hypot(dy, dz)
		if segLen < 1e-6 {
			continue
		}
		ty, tz := dy/segLen, dz/segLen
		ny, nz := tz, -ty
		if ny < 0 && math.Abs(ny) > math.Abs(nz) {
			ny, nz = -ny, -nz
		}
		midY, midZ := 0.5*(y0+y1), 0.5*(z0+z1)
		// Top canopy cloth segment.
		mchtAddOrientedBox(b.buckets[mchtMatUpholstery],
			[3]float64{0, midY, midZ},
			[3]float64{1, 0, 0},
			[3]float64{0, ny, nz},
			[3]float64{0, ty, tz},
			W*0.98, L*0.022, segLen*1.06)
		// Side canopy flaps (upper half).
		for _, side := range []float64{-1, 1} {
			mchtAddOrientedBox(b.buckets[mchtMatUpholstery],
				[3]float64{side * W * 0.485, midY - L*0.06, midZ},
				[3]float64{1, 0, 0},
				[3]float64{0, ny, nz},
				[3]float64{0, ty, tz},
				L*0.018, L*0.14, segLen*1.04)
		}
		// Folding brass hood ribs at alternate joints.
		if i%2 == 0 || i == hoodSegs-1 {
			for _, side := range []float64{-1, 1} {
				mchtAddCylinder(b.buckets[mchtMatTrim],
					[3]float64{side * W * 0.47, hoodPivotY, hoodPivotZ},
					[3]float64{side * W * 0.47, y1, z1},
					L*0.010, L*0.010, 6, true, true)
			}
		}
	}

	// Long twin forward pull shafts extending toward +Z with brass ferrules and front crossbar.
	shaftStartZ := seatCenterZ
	shaftEndZ := footZ + L*0.86
	shaftStartY := cabBaseY + L*0.02
	shaftEndY := cabBaseY + L*0.16
	for _, side := range []float64{-1, 1} {
		sxStart := side * W * 0.40
		sxEnd := side * W * 0.34
		mchtAddCylinder(b.buckets[mchtMatBody],
			[3]float64{sxStart, shaftStartY, shaftStartZ},
			[3]float64{sxEnd, shaftEndY, shaftEndZ},
			L*0.022, L*0.017, 10, true, true)
		// Brass tip ferrule.
		mchtAddCylinder(b.buckets[mchtMatTrim],
			[3]float64{sxEnd, shaftEndY, shaftEndZ - L*0.02},
			[3]float64{sxEnd, shaftEndY + L*0.008, shaftEndZ + L*0.05},
			L*0.019, L*0.014, 10, true, true)
	}
	// Front pull crossbar.
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{-W * 0.34, shaftEndY, shaftEndZ - L*0.02},
		[3]float64{W * 0.34, shaftEndY, shaftEndZ - L*0.02},
		L*0.015, L*0.015, 8, true, true)
}

// ---------------------------------------------------------------------------
// Shared Vehicle Sub-Assemblies
// ---------------------------------------------------------------------------

// mchtAddSpokedWheel builds a wooden spoked wheel with outer forged-iron tire,
// turned hub, radial spokes, and optional bronze hub scythe blades.
// sideSign is -1 for left (-X) wheel and +1 for right (+X) wheel.
func mchtAddSpokedWheel(
	b *mchtBuilder,
	xCenter, yCenter, zCenter float64,
	radius, rimWidth, rimDepth float64,
	spokes int,
	phaseAngle float64,
	withScythes bool,
	sideSign float64,
) {
	ringSegs := spokes * 2
	if ringSegs < 20 {
		ringSegs = 20
	}
	tireThick := rimDepth * 0.24
	woodOuterR := radius - tireThick
	woodInnerR := woodOuterR - rimDepth

	// Wooden felloe rim.
	mchtAddWheelRingX(b.buckets[mchtMatWheel], xCenter, yCenter, zCenter, woodInnerR, woodOuterR, rimWidth, ringSegs)
	// Outer forged-iron tire band.
	mchtAddWheelRingX(b.buckets[mchtMatTire], xCenter, yCenter, zCenter, woodOuterR, radius, rimWidth*1.04, ringSegs)

	// Turned wooden hub barrel + bronze hubcap collars.
	hubR := math.Max(radius*0.16, rimDepth*1.1)
	hubHalfW := rimWidth * 0.95
	mchtAddCylinder(b.buckets[mchtMatWheel],
		[3]float64{xCenter - hubHalfW, yCenter, zCenter},
		[3]float64{xCenter + hubHalfW, yCenter, zCenter},
		hubR, hubR, 14, true, true)
	mchtAddCylinder(b.buckets[mchtMatTrim],
		[3]float64{xCenter + sideSign*hubHalfW, yCenter, zCenter},
		[3]float64{xCenter + sideSign*(hubHalfW+rimWidth*0.45), yCenter, zCenter},
		hubR*0.78, hubR*0.58, 12, true, true)

	// Radial tapered spokes.
	spokeR0 := math.Max(rimWidth*0.24, radius*0.025)
	spokeR1 := spokeR0 * 0.72
	for i := 0; i < spokes; i++ {
		ang := phaseAngle + 2.0*math.Pi*float64(i)/float64(spokes)
		cy, cz := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{xCenter, yCenter + cy*(hubR*0.85), zCenter + cz*(hubR*0.85)}
		p1 := [3]float64{xCenter, yCenter + cy*(woodInnerR+rimDepth*0.15), zCenter + cz*(woodInnerR+rimDepth*0.15)}
		mchtAddCylinder(b.buckets[mchtMatWheel], p0, p1, spokeR0, spokeR1, 8, false, false)
	}

	// Optional spinning bronze hub scythe blades (Roman war chariot).
	if withScythes {
		sleeveStart := xCenter + sideSign*(hubHalfW+rimWidth*0.25)
		sleeveLen := radius * 0.34
		sleeveEnd := sleeveStart + sideSign*sleeveLen
		mchtAddCylinder(b.buckets[mchtMatTrim],
			[3]float64{sleeveStart, yCenter, zCenter},
			[3]float64{sleeveEnd, yCenter, zCenter},
			hubR*0.64, hubR*0.36, 12, true, true)

		// Dual curved bronze scythe blades extending outward from the hub sleeve.
		bladeBaseX := sleeveStart + sideSign*sleeveLen*0.55
		for k := 0; k < 2; k++ {
			baseAng := phaseAngle + float64(k)*math.Pi
			bladeSegs := 6
			bladeOut := radius * 0.62
			for s := 0; s < bladeSegs; s++ {
				t0 := float64(s) / float64(bladeSegs)
				t1 := float64(s+1) / float64(bladeSegs)
				tm := 0.5 * (t0 + t1)

				// Sweeps outward along X and curves forward/around in YZ.
				ang0 := baseAng + t0*0.85
				ang1 := baseAng + t1*0.85
				r0 := hubR*0.45 + t0*radius*0.32
				r1 := hubR*0.45 + t1*radius*0.32
				p0 := [3]float64{bladeBaseX + sideSign*t0*bladeOut, yCenter + math.Cos(ang0)*r0, zCenter + math.Sin(ang0)*r0}
				p1 := [3]float64{bladeBaseX + sideSign*t1*bladeOut, yCenter + math.Cos(ang1)*r1, zCenter + math.Sin(ang1)*r1}

				dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
				segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if segLen < 1e-6 {
					continue
				}
				tx, ty, tz := dx/segLen, dy/segLen, dz/segLen
				// Blade width tapers to a sharp tip.
				bWidth := radius * 0.14 * (1.0 - 0.72*tm)
				bThick := radius * 0.022 * (1.0 - 0.55*tm)
				// Orthogonal axes for blade flat face.
				ux, uy, uz := mchtCross3(tx, ty, tz, sideSign, 0, 0)
				ux, uy, uz = mchtNormalize3(ux, uy, uz)
				vx, vy, vz := mchtCross3(tx, ty, tz, ux, uy, uz)
				vx, vy, vz = mchtNormalize3(vx, vy, vz)

				mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}
				mchtAddOrientedBox(b.buckets[mchtMatTrim], mid,
					[3]float64{tx, ty, tz},
					[3]float64{ux, uy, uz},
					[3]float64{vx, vy, vz},
					segLen*1.08, bWidth, bThick)
			}
		}
	}
}

// mchtAddWheelRingX builds a hollow cylindrical ring centered at (cx, cy, cz) with axis along X.
func mchtAddWheelRingX(bk *mchtBucket, cx, cy, cz, innerR, outerR, width float64, segs int) {
	halfW := width * 0.5
	x0 := cx - halfW
	x1 := cx + halfW

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o00 := [3]float64{x0, cy + c0*outerR, cz + s0*outerR}
		o01 := [3]float64{x0, cy + c1*outerR, cz + s1*outerR}
		o10 := [3]float64{x1, cy + c0*outerR, cz + s0*outerR}
		o11 := [3]float64{x1, cy + c1*outerR, cz + s1*outerR}

		i00 := [3]float64{x0, cy + c0*innerR, cz + s0*innerR}
		i01 := [3]float64{x0, cy + c1*innerR, cz + s1*innerR}
		i10 := [3]float64{x1, cy + c0*innerR, cz + s0*innerR}
		i11 := [3]float64{x1, cy + c1*innerR, cz + s1*innerR}

		// Outer tread surface.
		mchtAddQuad(bk, o00, o10, o11, o01, [3]float64{0, cm, sm},
			[2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
		// Inner rim surface.
		mchtAddQuad(bk, i00, i01, i11, i10, [3]float64{0, -cm, -sm},
			[2]float64{0, u0}, [2]float64{0, u1}, [2]float64{1, u1}, [2]float64{1, u0})
		// Left (-X) cheek.
		mchtAddQuad(bk, i00, o00, o01, i01, [3]float64{-1, 0, 0},
			[2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
		// Right (+X) cheek.
		mchtAddQuad(bk, i10, i11, o11, o10, [3]float64{1, 0, 0},
			[2]float64{0, u0}, [2]float64{0, u1}, [2]float64{1, u1}, [2]float64{1, u0})
	}
}

// mchtAddCSpring builds a stylized curved carriage C-spring arc in the YZ plane.
func mchtAddCSpring(bk *mchtBucket, x, baseY, baseZ, dirZ, radius, tubeR float64) {
	segs := 8
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := -0.35*math.Pi + t0*1.15*math.Pi
		a1 := -0.35*math.Pi + t1*1.15*math.Pi
		p0 := [3]float64{x, baseY + radius + math.Sin(a0)*radius, baseZ + dirZ*math.Cos(a0)*radius*0.65}
		p1 := [3]float64{x, baseY + radius + math.Sin(a1)*radius, baseZ + dirZ*math.Cos(a1)*radius*0.65}
		mchtAddCylinder(bk, p0, p1, tubeR, tubeR, 6, i == 0, i == segs-1)
	}
}

// ---------------------------------------------------------------------------
// Primitive Mesh Builders
// ---------------------------------------------------------------------------

func mchtAddTri(bk *mchtBucket, a, b, c, n [3]float64, uva, uvb, uvc [2]float64) {
	nx, ny, nz := mchtNormalize3(n[0], n[1], n[2])
	// Ensure triangle winding agrees with the outward normal.
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	cx, cy, cz := mchtCross3(e1x, e1y, e1z, e2x, e2y, e2z)
	if cx*nx+cy*ny+cz*nz < 0 {
		b, c = c, b
		uvb, uvc = uvc, uvb
	}
	base := uint32(len(bk.positions))
	norm := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	bk.normals = append(bk.normals, norm, norm, norm)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mchtAddQuad(bk *mchtBucket, a, b, c, d, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	mchtAddTri(bk, a, b, c, n, uva, uvb, uvc)
	mchtAddTri(bk, a, c, d, n, uva, uvc, uvd)
}

func mchtAddBox(bk *mchtBucket, cx, cy, cz, sx, sy, sz float64) {
	mchtAddOrientedBox(bk,
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz)
}

func mchtAddOrientedBox(bk *mchtBucket, center, xAxis, yAxis, zAxis [3]float64, sx, sy, sz float64) {
	xx, xy, xz := mchtNormalize3(xAxis[0], xAxis[1], xAxis[2])
	yx, yy, yz := mchtNormalize3(yAxis[0], yAxis[1], yAxis[2])
	zx, zy, zz := mchtNormalize3(zAxis[0], zAxis[1], zAxis[2])
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	corner := func(dx, dy, dz float64) [3]float64 {
		return [3]float64{
			center[0] + dx*xx + dy*yx + dz*zx,
			center[1] + dx*xy + dy*yy + dz*zy,
			center[2] + dx*xz + dy*yz + dz*zz,
		}
	}

	p000 := corner(-hx, -hy, -hz)
	p100 := corner(hx, -hy, -hz)
	p110 := corner(hx, hy, -hz)
	p010 := corner(-hx, hy, -hz)
	p001 := corner(-hx, -hy, hz)
	p101 := corner(hx, -hy, hz)
	p111 := corner(hx, hy, hz)
	p011 := corner(-hx, hy, hz)

	// +Z face
	mchtAddQuad(bk, p001, p101, p111, p011, [3]float64{zx, zy, zz},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z face
	mchtAddQuad(bk, p100, p000, p010, p110, [3]float64{-zx, -zy, -zz},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X face
	mchtAddQuad(bk, p101, p100, p110, p111, [3]float64{xx, xy, xz},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X face
	mchtAddQuad(bk, p000, p001, p011, p010, [3]float64{-xx, -xy, -xz},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y face
	mchtAddQuad(bk, p011, p111, p110, p010, [3]float64{yx, yy, yz},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y face
	mchtAddQuad(bk, p000, p100, p101, p001, [3]float64{-yx, -yy, -yz},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func mchtAddCylinder(bk *mchtBucket, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v) perpendicular to axis a.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mchtCross3(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mchtNormalize3(ux, uy, uz)
	vx, vy, vz := mchtCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mchtNormalize3(vx, vy, vz)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		d0x, d0y, d0z := c0*ux+s0*vx, c0*uy+s0*vy, c0*uz+s0*vz
		d1x, d1y, d1z := c1*ux+s1*vx, c1*uy+s1*vy, c1*uz+s1*vz
		nm := [3]float64{cm*ux + sm*vx, cm*uy + sm*vy, cm*uz + sm*vz}

		q00 := [3]float64{p0[0] + d0x*r0, p0[1] + d0y*r0, p0[2] + d0z*r0}
		q01 := [3]float64{p0[0] + d1x*r0, p0[1] + d1y*r0, p0[2] + d1z*r0}
		q10 := [3]float64{p1[0] + d0x*r1, p1[1] + d0y*r1, p1[2] + d0z*r1}
		q11 := [3]float64{p1[0] + d1x*r1, p1[1] + d1y*r1, p1[2] + d1z*r1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mchtAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})

		if cap0 && r0 > 1e-6 {
			mchtAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az},
				[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if cap1 && r1 > 1e-6 {
			mchtAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az},
				[2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mchtCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mchtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchtCleanZero(v[0]), mchtCleanZero(v[1]), mchtCleanZero(v[2])}
}

func mchtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mchtRNG struct {
	state uint64
}

func mchtNewRNG(seed int64) *mchtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchtRNG{state: s}
}

func (r *mchtRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchtRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mchtParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mchtSRGBToLinear(float64(r) / 255.0),
		mchtSRGBToLinear(float64(g) / 255.0),
		mchtSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mchtSRGBToLinear(c float64) float64 {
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

func mchtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshchariot-*.tmp")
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
