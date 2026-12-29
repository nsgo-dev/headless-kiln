package authormeshsplit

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
	msfaDefaultStyle   = "modern"
	msfaDefaultLength  = 2.1
	msfaDefaultDepth   = 0.9
	msfaDefaultHeight  = 0.85
	msfaDefaultSeats   = 3
	msfaDefaultPillows = 2
	msfaDefaultSeed    = int64(1)

	msfaMinLength  = 1.0
	msfaMaxLength  = 5.0
	msfaMinDepth   = 0.6
	msfaMaxDepth   = 2.5
	msfaMinHeight  = 0.55
	msfaMaxHeight  = 1.4
	msfaMinSeats   = 2
	msfaMaxSeats   = 4
	msfaMinPillows = 0
	msfaMaxPillows = 4
)

// MeshSofaOptions configures BuildMeshSofa and WriteMeshSofaGLB.
type MeshSofaOptions struct {
	Style       string
	Length      float64
	Depth       float64
	Height      float64
	Seats       int
	Pillows     int
	FabricColor string
	PillowColor string
	LegColor    string
	Seed        int64
}

// DefaultMeshSofaOptions returns the default procedural sofa generator options.
func DefaultMeshSofaOptions() MeshSofaOptions {
	return MeshSofaOptions{
		Style:   msfaDefaultStyle,
		Length:  msfaDefaultLength,
		Depth:   msfaDefaultDepth,
		Height:  msfaDefaultHeight,
		Seats:   msfaDefaultSeats,
		Pillows: msfaDefaultPillows,
		Seed:    msfaDefaultSeed,
	}
}

// MeshSofaReport summarizes a BuildMeshSofa or WriteMeshSofaGLB run.
type MeshSofaReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seats     int        `json:"seats"`
	Pillows   int        `json:"pillows"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msfaNormalizedOpts struct {
	style       string
	length      float64
	depth       float64
	height      float64
	seats       int
	pillows     int
	fabricColor [3]float64
	pillowColor [3]float64
	legColor    [3]float64
	seed        int64
}

type msfaStyleSpec struct {
	defaultFabricHex string
	defaultPillowHex string
	defaultLegHex    string
	fabricMatName    string
	pillowMatName    string
	legMatName       string
	fabricRoughness  float32
	fabricMetallic   float32
	pillowRoughness  float32
	pillowMetallic   float32
	legRoughness     float32
	legMetallic      float32
}

func msfaStyleDefaults(style string) (msfaStyleSpec, bool) {
	switch style {
	case "modern":
		return msfaStyleSpec{
			defaultFabricHex: "#6e757d",
			defaultPillowHex: "#c97b4b",
			defaultLegHex:    "#8c6239",
			fabricMatName:    "sofa_fabric",
			pillowMatName:    "sofa_pillow",
			legMatName:       "sofa_legs",
			fabricRoughness:  0.88,
			fabricMetallic:   0.0,
			pillowRoughness:  0.84,
			pillowMetallic:   0.0,
			legRoughness:     0.62,
			legMetallic:      0.0,
		}, true
	case "chesterfield":
		return msfaStyleSpec{
			defaultFabricHex: "#5a281d",
			defaultPillowHex: "#9c7a3c",
			defaultLegHex:    "#3a2115",
			fabricMatName:    "sofa_leather",
			pillowMatName:    "sofa_pillow",
			legMatName:       "sofa_legs",
			fabricRoughness:  0.42,
			fabricMetallic:   0.05,
			pillowRoughness:  0.76,
			pillowMetallic:   0.0,
			legRoughness:     0.50,
			legMetallic:      0.0,
		}, true
	case "sectional":
		return msfaStyleSpec{
			defaultFabricHex: "#595d62",
			defaultPillowHex: "#4d7c75",
			defaultLegHex:    "#2c2e32",
			fabricMatName:    "sofa_fabric",
			pillowMatName:    "sofa_pillow",
			legMatName:       "sofa_legs",
			fabricRoughness:  0.86,
			fabricMetallic:   0.0,
			pillowRoughness:  0.82,
			pillowMetallic:   0.0,
			legRoughness:     0.45,
			legMetallic:      0.40,
		}, true
	case "loveseat":
		return msfaStyleSpec{
			defaultFabricHex: "#6f8074",
			defaultPillowHex: "#d8c5ae",
			defaultLegHex:    "#6e472b",
			fabricMatName:    "sofa_fabric",
			pillowMatName:    "sofa_pillow",
			legMatName:       "sofa_legs",
			fabricRoughness:  0.85,
			fabricMetallic:   0.0,
			pillowRoughness:  0.82,
			pillowMetallic:   0.0,
			legRoughness:     0.58,
			legMetallic:      0.0,
		}, true
	case "daybed":
		return msfaStyleSpec{
			defaultFabricHex: "#5c2434",
			defaultPillowHex: "#c9a96e",
			defaultLegHex:    "#5e3b1e",
			fabricMatName:    "sofa_velvet",
			pillowMatName:    "sofa_pillow",
			legMatName:       "sofa_legs",
			fabricRoughness:  0.74,
			fabricMetallic:   0.0,
			pillowRoughness:  0.60,
			pillowMetallic:   0.05,
			legRoughness:     0.48,
			legMetallic:      0.12,
		}, true
	default:
		return msfaStyleSpec{}, false
	}
}

func msfaNormalizeOptions(opts MeshSofaOptions) (msfaNormalizedOpts, msfaStyleSpec, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msfaDefaultStyle
	}
	spec, ok := msfaStyleDefaults(style)
	if !ok {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: unsupported style %q (want modern, chesterfield, sectional, loveseat, or daybed)", opts.Style)
	}

	if !msfaIsFinite(opts.Length) || opts.Length < msfaMinLength || opts.Length > msfaMaxLength {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: length must be in [%.2f, %.2f], got %v", msfaMinLength, msfaMaxLength, opts.Length)
	}
	if !msfaIsFinite(opts.Depth) || opts.Depth < msfaMinDepth || opts.Depth > msfaMaxDepth {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: depth must be in [%.2f, %.2f], got %v", msfaMinDepth, msfaMaxDepth, opts.Depth)
	}
	if !msfaIsFinite(opts.Height) || opts.Height < msfaMinHeight || opts.Height > msfaMaxHeight {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: height must be in [%.2f, %.2f], got %v", msfaMinHeight, msfaMaxHeight, opts.Height)
	}
	if opts.Seats < msfaMinSeats || opts.Seats > msfaMaxSeats {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: seats must be in [%d, %d], got %d", msfaMinSeats, msfaMaxSeats, opts.Seats)
	}
	if opts.Pillows < msfaMinPillows || opts.Pillows > msfaMaxPillows {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, fmt.Errorf("gen mesh sofa: pillows must be in [%d, %d], got %d", msfaMinPillows, msfaMaxPillows, opts.Pillows)
	}

	fabricHex := strings.TrimSpace(opts.FabricColor)
	if fabricHex == "" {
		fabricHex = spec.defaultFabricHex
	}
	fabricColor, err := msfaParseHexRGBLinear(fabricHex)
	if err != nil {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, diag.Usagef("-fabric-color: %v", err)
	}

	pillowHex := strings.TrimSpace(opts.PillowColor)
	if pillowHex == "" {
		pillowHex = spec.defaultPillowHex
	}
	pillowColor, err := msfaParseHexRGBLinear(pillowHex)
	if err != nil {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, diag.Usagef("-pillow-color: %v", err)
	}

	legHex := strings.TrimSpace(opts.LegColor)
	if legHex == "" {
		legHex = spec.defaultLegHex
	}
	legColor, err := msfaParseHexRGBLinear(legHex)
	if err != nil {
		return msfaNormalizedOpts{}, msfaStyleSpec{}, diag.Usagef("-leg-color: %v", err)
	}

	return msfaNormalizedOpts{
		style:       style,
		length:      opts.Length,
		depth:       opts.Depth,
		height:      opts.Height,
		seats:       opts.Seats,
		pillows:     opts.Pillows,
		fabricColor: fabricColor,
		pillowColor: pillowColor,
		legColor:    legColor,
		seed:        opts.Seed,
	}, spec, nil
}

// BuildMeshSofa constructs a deterministic procedural sofa, sectional, loveseat, or daybed
// scene model grounded at Y = 0 with outward unit normals, UVs, and multi-material PBR assignment.
func BuildMeshSofa(opts MeshSofaOptions) (*scenemodel.Built, MeshSofaReport, error) {
	cfg, spec, err := msfaNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSofaReport{}, err
	}

	rng := msfaNewRNG(cfg.seed)
	fabric := &msfaBuilder{}
	pillow := &msfaBuilder{}
	legs := &msfaBuilder{}

	switch cfg.style {
	case "modern":
		msfaBuildModern(fabric, pillow, legs, cfg, rng)
	case "chesterfield":
		msfaBuildChesterfield(fabric, pillow, legs, cfg, rng)
	case "sectional":
		msfaBuildSectional(fabric, pillow, legs, cfg, rng)
	case "loveseat":
		msfaBuildLoveseat(fabric, pillow, legs, cfg, rng)
	case "daybed":
		msfaBuildDaybed(fabric, pillow, legs, cfg, rng)
	}

	// Ground all geometry strictly at Y = 0.
	minY := math.Inf(1)
	for _, b := range []*msfaBuilder{fabric, pillow, legs} {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, b := range []*msfaBuilder{fabric, pillow, legs} {
			for i := range b.positions {
				y := b.positions[i].Y + shift
				if math.Abs(float64(y)) < 1e-6 {
					y = 0
				}
				b.positions[i].Y = y
			}
		}
	}

	type msfaSlot struct {
		name      string
		builder   *msfaBuilder
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []msfaSlot{
		{
			name:      spec.fabricMatName,
			builder:   fabric,
			color:     cfg.fabricColor,
			roughness: spec.fabricRoughness,
			metallic:  spec.fabricMetallic,
		},
		{
			name:      spec.pillowMatName,
			builder:   pillow,
			color:     cfg.pillowColor,
			roughness: spec.pillowRoughness,
			metallic:  spec.pillowMetallic,
		},
		{
			name:      spec.legMatName,
			builder:   legs,
			color:     cfg.legColor,
			roughness: spec.legRoughness,
			metallic:  spec.legMetallic,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.builder.positions) == 0 || len(sl.builder.indices) == 0 {
			continue
		}
		for _, p := range sl.builder.positions {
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

		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.positions,
			Normals:   sl.builder.normals,
			UVs:       sl.builder.uvs,
			Indices:   sl.builder.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshSofaReport{}, errors.New("gen mesh sofa: generated empty mesh")
	}

	nodeName := "sofa_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshSofaReport{}, fmt.Errorf("gen mesh sofa: build scene graph: %w", err)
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

	rep := MeshSofaReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Seats:     cfg.seats,
		Pillows:   cfg.pillows,
		Seed:      cfg.seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: msfaCleanVec3(bMin),
		BoundsMax: msfaCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSofaGLB generates a sofa GLB and writes it atomically to outPath.
func WriteMeshSofaGLB(outPath string, opts MeshSofaOptions) (MeshSofaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSofaReport{}, errors.New("gen mesh sofa: output path is required")
	}

	built, rep, err := BuildMeshSofa(opts)
	if err != nil {
		return MeshSofaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSofaReport{}, fmt.Errorf("gen mesh sofa: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSofaReport{}, fmt.Errorf("gen mesh sofa: mkdir: %w", err)
	}
	if err := msfaWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSofaReport{}, fmt.Errorf("gen mesh sofa: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// msfaBuildModern builds a clean contemporary fabric sofa with rounded plush seat
// cushions, angled back cushions, slim track armrests, throw pillows, and tapered wooden legs.
func msfaBuildModern(fabric, pillow, legs *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	L, D, H := cfg.length, cfg.depth, cfg.height
	legH := math.Min(0.16, H*0.18)
	deckH := math.Min(0.14, H*0.16)
	armW := math.Min(0.13, L*0.07)
	backThick := math.Min(0.14, D*0.16)
	seatTopY := legH + deckH + math.Min(0.16, H*0.18)
	seatH := seatTopY - (legH + deckH)
	armTopY := math.Min(H*0.74, seatTopY+0.20)
	backFrameTopY := H * 0.88

	// Tapered splayed wooden legs.
	legInsetX := armW*0.5 + 0.04
	legInsetZ := 0.09
	xPositions := []float64{-L*0.5 + legInsetX, L*0.5 - legInsetX}
	if L >= 2.6 {
		xPositions = []float64{-L*0.5 + legInsetX, 0, L*0.5 - legInsetX}
	}
	for _, lx := range xPositions {
		splayX := 0.0
		if lx < -0.1 {
			splayX = -0.025
		} else if lx > 0.1 {
			splayX = 0.025
		}
		for _, sz := range []float64{-1, 1} {
			lz := sz * (D*0.5 - legInsetZ)
			p0 := msfaVec3{lx + splayX, 0, lz + sz*0.022}
			p1 := msfaVec3{lx, legH + 0.015, lz}
			legs.AddCylinder(p0, p1, 0.016, 0.028, 10)
		}
	}

	// Upholstered lower base deck.
	fabric.AddBeveledBox(msfaVec3{0, legH + deckH*0.5, 0}, L, deckH, D*0.96, 0.018)

	// Slim track armrests (left & right).
	armH := armTopY - legH
	for _, sx := range []float64{-1, 1} {
		ax := sx * (L*0.5 - armW*0.5)
		fabric.AddBeveledBox(msfaVec3{ax, legH + armH*0.5, 0}, armW, armH, D*0.97, 0.022)
	}

	// Upholstered rear back frame.
	backH := backFrameTopY - legH
	backCenterZ := -D*0.5 + backThick*0.5
	fabric.AddBeveledBox(msfaVec3{0, legH + backH*0.5, backCenterZ}, L-armW*1.92, backH, backThick, 0.020)

	// Plush rounded seat cushions.
	innerW := L - 2.0*armW
	gap := 0.012
	seatW := (innerW - gap*float64(cfg.seats-1)) / float64(cfg.seats)
	seatDepth := D - backThick + 0.02
	seatCenterZ := backThick*0.5 + 0.01
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		jY := rng.Jitter(0.004)
		jPitch := rng.Jitter(0.015)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, legH + deckH + seatH*0.5 + jY, seatCenterZ},
			seatW*0.5, seatH*0.54, seatDepth*0.5,
			0.38, 0.42, 0.38,
			jPitch, 0, 0, 14, 10,
		)
	}

	// Angled plush back cushions.
	backCushH := H - seatTopY + 0.02
	backCushThick := math.Min(0.18, D*0.21)
	backCushZ := -D*0.5 + backThick + backCushThick*0.42
	backCushY := seatTopY + backCushH*0.48
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		jPitch := -0.16 + rng.Jitter(0.03)
		jYaw := rng.Jitter(0.025)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, backCushY, backCushZ},
			seatW*0.49, backCushH*0.5, backCushThick*0.5,
			0.42, 0.45, 0.50,
			jPitch, jYaw, 0, 14, 10,
		)
	}

	// Optional angled throw pillows tucked in the corners.
	msfaPlaceThrowPillows(pillow, cfg.pillows, innerW, seatTopY, backCushZ+backCushThick*0.52, D*0.24, rng)
}

// msfaBuildChesterfield builds a classic antique leather library/manor sofa with thick
// rolled cylindrical armrests, equal-height deep rolled tufted back, and turned bun feet.
func msfaBuildChesterfield(fabric, pillow, legs *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	L, D, H := cfg.length, cfg.depth, cfg.height
	legH := math.Min(0.10, H*0.12)
	deckH := math.Min(0.16, H*0.19)
	rollR := math.Min(0.115, math.Min(L*0.065, H*0.14))
	armBaseW := rollR * 1.95
	backThick := rollR * 1.85
	seatH := math.Min(0.15, H*0.18)
	seatTopY := legH + deckH + seatH
	crestCenterY := H - rollR

	// Turned wooden bun feet.
	footInsetX := armBaseW * 0.55
	footInsetZ := 0.11
	xPositions := []float64{-L*0.5 + footInsetX, L*0.5 - footInsetX}
	if L >= 2.6 {
		xPositions = []float64{-L*0.5 + footInsetX, 0, L*0.5 - footInsetX}
	}
	bunProfile := [][2]float64{
		{0.022, 0.00},
		{0.038, 0.18},
		{0.048, 0.48},
		{0.044, 0.72},
		{0.028, 0.88},
		{0.036, 1.00},
	}
	for _, lx := range xPositions {
		for _, sz := range []float64{-1, 1} {
			lz := sz * (D*0.5 - footInsetZ)
			legs.AddLathe(msfaVec3{lx, 0, lz}, legH+0.01, bunProfile, 12)
		}
	}

	// Lower leather base apron.
	fabric.AddBeveledBox(msfaVec3{0, legH + deckH*0.5, 0}, L-rollR*0.6, deckH, D*0.94, 0.024)

	// Thick rolled cylindrical armrests (equal height to back).
	armWallH := crestCenterY - legH
	for _, sx := range []float64{-1, 1} {
		// Lower flared arm body.
		ax := sx * (L*0.5 - armBaseW*0.5)
		fabric.AddBeveledBox(msfaVec3{ax, legH + armWallH*0.5, 0}, armBaseW*0.88, armWallH, D*0.95, 0.028)
		// Prominent front-to-back rolled leather cylinder along arm crest.
		rollX := sx * (L*0.5 - rollR)
		fabric.AddCylinder(
			msfaVec3{rollX, crestCenterY, -D*0.5 + rollR*0.4},
			msfaVec3{rollX, crestCenterY, D*0.5 - rollR*0.1},
			rollR, rollR, 14,
		)
	}

	// Equal-height deep rolled back wall + horizontal crest roll.
	innerW := L - 2.0*armBaseW
	backWallZ := -D*0.5 + backThick*0.5
	fabric.AddBeveledBox(msfaVec3{0, legH + armWallH*0.5, backWallZ}, L-rollR*2.0, armWallH, backThick, 0.026)
	fabric.AddCylinder(
		msfaVec3{-L*0.5 + rollR, crestCenterY, -D*0.5 + rollR},
		msfaVec3{L*0.5 - rollR, crestCenterY, -D*0.5 + rollR},
		rollR, rollR, 14,
	)

	// Diamond-tufted leather back cushion grid along inner back face.
	tuftCols := cfg.seats * 2
	tuftRows := 2
	tuftSpanW := innerW + 0.04
	tuftSpanH := (crestCenterY - rollR*0.3) - (seatTopY - 0.02)
	if tuftSpanH > 0.14 {
		cellW := tuftSpanW / float64(tuftCols)
		cellH := tuftSpanH / float64(tuftRows)
		tuftZ := -D*0.5 + backThick + 0.02
		for r := 0; r < tuftRows; r++ {
			cy := seatTopY + cellH*(float64(r)+0.48)
			for c := 0; c < tuftCols; c++ {
				cx := -tuftSpanW*0.5 + cellW*(float64(c)+0.5)
				fabric.addSuperEllipsoid(
					msfaVec3{cx, cy, tuftZ},
					cellW*0.52, cellH*0.52, 0.055,
					0.65, 0.65, 0.72,
					rng.Jitter(0.02), rng.Jitter(0.02), 0, 10, 8,
				)
			}
		}
	}

	// Firm leather seat cushions.
	gap := 0.010
	seatW := (innerW - gap*float64(cfg.seats-1)) / float64(cfg.seats)
	seatDepth := D - backThick + 0.01
	seatCenterZ := backThick * 0.5
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, legH + deckH + seatH*0.5 + rng.Jitter(0.003), seatCenterZ},
			seatW*0.5, seatH*0.54, seatDepth*0.5,
			0.36, 0.40, 0.36,
			rng.Jitter(0.012), 0, 0, 14, 10,
		)
	}

	// Optional accent throw pillows.
	msfaPlaceThrowPillows(pillow, cfg.pillows, innerW, seatTopY, -D*0.5+backThick+0.12, D*0.22, rng)
}

// msfaBuildSectional builds an L-shaped corner sectional couch with an extended chaise
// lounge wing on the right (+X) side and plush modular cushions.
func msfaBuildSectional(fabric, pillow, legs *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	L, D, H := cfg.length, cfg.depth, cfg.height
	legH := math.Min(0.09, H*0.11)
	deckH := math.Min(0.15, H*0.18)
	armW := math.Min(0.14, L*0.07)
	backThick := math.Min(0.15, D*0.17)
	seatH := math.Min(0.16, H*0.19)
	seatTopY := legH + deckH + seatH
	armTopY := math.Min(H*0.72, seatTopY+0.20)
	backFrameTopY := H * 0.87

	// Chaise wing extends forward in +Z on the +X side.
	innerW := L - 2.0*armW
	gap := 0.012
	seatW := (innerW - gap*float64(cfg.seats-1)) / float64(cfg.seats)
	chaiseW := seatW + armW
	chaiseExt := math.Max(0.45, D*0.72)
	chaiseTotalD := D + chaiseExt
	chaiseCenterX := L*0.5 - chaiseW*0.5
	chaiseCenterZ := -D*0.5 + chaiseTotalD*0.5

	// Low modern block legs under main body and chaise extension.
	footInset := 0.08
	footCoords := [][2]float64{
		{-L*0.5 + footInset, -D*0.5 + footInset},
		{-L*0.5 + footInset, D*0.5 - footInset},
		{0, -D*0.5 + footInset},
		{0, D*0.5 - footInset},
		{L*0.5 - footInset, -D*0.5 + footInset},
		{L*0.5 - footInset, D*0.5 + chaiseExt - footInset},
		{L*0.5 - chaiseW + footInset, D*0.5 + chaiseExt - footInset},
	}
	for _, fc := range footCoords {
		legs.AddBeveledBox(msfaVec3{fc[0], legH * 0.5, fc[1]}, 0.055, legH+0.01, 0.055, 0.008)
	}

	// Main sofa base deck + chaise extension deck.
	mainW := L - chaiseW
	fabric.AddBeveledBox(msfaVec3{-L*0.5 + mainW*0.5, legH + deckH*0.5, 0}, mainW, deckH, D*0.97, 0.018)
	fabric.AddBeveledBox(msfaVec3{chaiseCenterX, legH + deckH*0.5, chaiseCenterZ}, chaiseW, deckH, chaiseTotalD*0.98, 0.018)

	// Left track armrest + right chaise outer armrest.
	armH := armTopY - legH
	fabric.AddBeveledBox(msfaVec3{-L*0.5 + armW*0.5, legH + armH*0.5, 0}, armW, armH, D*0.97, 0.022)
	fabric.AddBeveledBox(msfaVec3{L*0.5 - armW*0.5, legH + armH*0.5, -D*0.5 + D*0.55}, armW, armH, D*1.08, 0.022)

	// Full-width rear back frame.
	backH := backFrameTopY - legH
	fabric.AddBeveledBox(msfaVec3{0, legH + backH*0.5, -D*0.5 + backThick*0.5}, L-armW*1.92, backH, backThick, 0.020)

	// Modular seat cushions (regular seats on left, extended chaise cushion on right).
	seatDepth := D - backThick + 0.02
	seatCenterZ := backThick*0.5 + 0.01
	for i := 0; i < cfg.seats-1; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, legH + deckH + seatH*0.5 + rng.Jitter(0.004), seatCenterZ},
			seatW*0.5, seatH*0.54, seatDepth*0.5,
			0.38, 0.42, 0.38,
			rng.Jitter(0.015), 0, 0, 14, 10,
		)
	}
	// Extended chaise cushion on the +X seat slot.
	chaiseCushX := -innerW*0.5 + seatW*0.5 + float64(cfg.seats-1)*(seatW+gap)
	chaiseCushD := chaiseTotalD - backThick + 0.02
	chaiseCushZ := -D*0.5 + backThick + chaiseCushD*0.5
	fabric.addSuperEllipsoid(
		msfaVec3{chaiseCushX, legH + deckH + seatH*0.5 + rng.Jitter(0.003), chaiseCushZ},
		seatW*0.5, seatH*0.54, chaiseCushD*0.5,
		0.36, 0.42, 0.34,
		rng.Jitter(0.010), 0, 0, 14, 12,
	)

	// Plush modular back cushions.
	backCushH := H - seatTopY + 0.02
	backCushThick := math.Min(0.18, D*0.21)
	backCushZ := -D*0.5 + backThick + backCushThick*0.42
	backCushY := seatTopY + backCushH*0.48
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, backCushY, backCushZ},
			seatW*0.49, backCushH*0.5, backCushThick*0.5,
			0.42, 0.45, 0.50,
			-0.15+rng.Jitter(0.03), rng.Jitter(0.025), 0, 14, 10,
		)
	}

	// Optional accent throw pillows.
	msfaPlaceThrowPillows(pillow, cfg.pillows, innerW, seatTopY, backCushZ+backCushThick*0.52, D*0.24, rng)
}

// msfaBuildLoveseat builds a cozy compact parlor sofa with gently flared armrests,
// rounded back pillows, and slender tapered wooden legs.
func msfaBuildLoveseat(fabric, pillow, legs *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	L, D, H := cfg.length, cfg.depth, cfg.height
	legH := math.Min(0.17, H*0.20)
	deckH := math.Min(0.13, H*0.15)
	armW := math.Min(0.14, L*0.085)
	backThick := math.Min(0.13, D*0.15)
	seatH := math.Min(0.16, H*0.19)
	seatTopY := legH + deckH + seatH
	armTopY := math.Min(H*0.76, seatTopY+0.21)
	backFrameTopY := H * 0.86

	// 4 slender tapered parlor legs.
	legInsetX := armW*0.8 + 0.04
	legInsetZ := 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (L*0.5 - legInsetX)
			lz := sz * (D*0.5 - legInsetZ)
			legs.AddCylinder(
				msfaVec3{lx + sx*0.028, 0, lz + sz*0.024},
				msfaVec3{lx, legH + 0.015, lz},
				0.014, 0.025, 10,
			)
		}
	}

	// Upholstered base deck.
	fabric.AddBeveledBox(msfaVec3{0, legH + deckH*0.5, 0}, L-armW*0.7, deckH, D*0.94, 0.022)

	// Gently flared armrests (tilted outward around Z + soft rounded top cap).
	armH := armTopY - legH
	for _, sx := range []float64{-1, 1} {
		flareRoll := -sx * 0.16
		ax := sx * (L*0.5 - armW*0.62)
		fabric.AddOrientedBox(
			msfaVec3{ax, legH + armH*0.48, 0},
			armW*0.85, armH*0.95, D*0.92,
			0, 0, flareRoll,
		)
		// Soft rounded arm pad along top edge.
		topX := sx * (L*0.5 - armW*0.42)
		fabric.addSuperEllipsoid(
			msfaVec3{topX, armTopY - 0.02, 0},
			armW*0.55, 0.055, D*0.47,
			0.52, 0.60, 0.40,
			0, 0, flareRoll*0.5, 12, 10,
		)
	}

	// Upholstered rear back frame.
	innerW := L - 2.0*armW*1.12
	backH := backFrameTopY - legH
	fabric.AddBeveledBox(msfaVec3{0, legH + backH*0.5, -D*0.5 + backThick*0.5}, innerW+armW*0.4, backH, backThick, 0.024)

	// Plush seat cushions.
	gap := 0.012
	seatW := (innerW - gap*float64(cfg.seats-1)) / float64(cfg.seats)
	seatDepth := D - backThick + 0.01
	seatCenterZ := backThick*0.5 + 0.005
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, legH + deckH + seatH*0.5 + rng.Jitter(0.004), seatCenterZ},
			seatW*0.5, seatH*0.56, seatDepth*0.5,
			0.42, 0.48, 0.42,
			rng.Jitter(0.015), 0, 0, 14, 10,
		)
	}

	// Rounded parlor back pillows.
	backCushH := H - seatTopY + 0.03
	backCushThick := math.Min(0.19, D*0.22)
	backCushZ := -D*0.5 + backThick + backCushThick*0.44
	backCushY := seatTopY + backCushH*0.47
	for i := 0; i < cfg.seats; i++ {
		cx := -innerW*0.5 + seatW*0.5 + float64(i)*(seatW+gap)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, backCushY, backCushZ},
			seatW*0.49, backCushH*0.5, backCushThick*0.5,
			0.55, 0.58, 0.62,
			-0.17+rng.Jitter(0.03), rng.Jitter(0.03), 0, 14, 10,
		)
	}

	// Cozy corner throw pillows.
	msfaPlaceThrowPillows(pillow, cfg.pillows, innerW, seatTopY, backCushZ+backCushThick*0.50, D*0.23, rng)
}

// msfaBuildDaybed builds a Victorian/fantasy lounge chaise-daybed with one elevated
// scrolled headrest bolster, sweeping asymmetric back rail, and curved wooden base trim.
func msfaBuildDaybed(fabric, pillow, legs *msfaBuilder, cfg msfaNormalizedOpts, rng *msfaRNG) {
	L, D, H := cfg.length, cfg.depth, cfg.height
	legH := math.Min(0.18, H*0.21)
	trimH := math.Min(0.09, H*0.11)
	mattressH := math.Min(0.16, H*0.19)
	seatTopY := legH + trimH + mattressH
	scrollR := math.Min(0.10, H*0.12)

	// Carved turned wooden legs.
	legInsetX := 0.14
	legInsetZ := 0.09
	xPositions := []float64{-L*0.5 + legInsetX, L*0.5 - legInsetX}
	if L >= 2.4 {
		xPositions = []float64{-L*0.5 + legInsetX, 0, L*0.5 - legInsetX}
	}
	legProfile := [][2]float64{
		{0.015, 0.00},
		{0.022, 0.12},
		{0.016, 0.30},
		{0.028, 0.58},
		{0.034, 0.78},
		{0.024, 0.90},
		{0.032, 1.00},
	}
	for _, lx := range xPositions {
		for _, sz := range []float64{-1, 1} {
			lz := sz * (D*0.5 - legInsetZ)
			legs.AddLathe(msfaVec3{lx, 0, lz}, legH+0.01, legProfile, 12)
		}
	}

	// Curved wooden base frame & scalloped decorative front/back apron trim.
	legs.AddBeveledBox(msfaVec3{0, legH + trimH*0.5, 0}, L-0.08, trimH, D*0.92, 0.014)
	trimSegs := 14
	segW := (L - 0.14) / float64(trimSegs)
	for i := 0; i < trimSegs; i++ {
		t := (float64(i) + 0.5) / float64(trimSegs)
		cx := -(L-0.14)*0.5 + (float64(i)+0.5)*segW
		// Gentle scalloped arch along the bottom of the wooden apron.
		arch := 0.022 * math.Abs(math.Sin(t*math.Pi*3.0))
		for _, sz := range []float64{-1, 1} {
			legs.AddBeveledBox(
				msfaVec3{cx, legH + trimH*0.35 - arch*0.5, sz * (D * 0.465)},
				segW*1.04, trimH*0.65+arch, 0.026, 0.006,
			)
		}
	}

	// Quilted plush lounge mattress divided into cfg.seats segments.
	matSpan := L - 0.22
	segLen := matSpan / float64(cfg.seats)
	for i := 0; i < cfg.seats; i++ {
		cx := -matSpan*0.5 + segLen*(float64(i)+0.5)
		fabric.addSuperEllipsoid(
			msfaVec3{cx, legH + trimH + mattressH*0.5 + rng.Jitter(0.003), 0},
			segLen*0.51, mattressH*0.54, D*0.46,
			0.44, 0.48, 0.44,
			rng.Jitter(0.010), 0, 0, 14, 10,
		)
	}

	// Elevated scrolled headrest on the -X end.
	headBaseX := -L*0.5 + 0.16
	headTopX := -L*0.5 + scrollR
	headTopY := H - scrollR
	headMid := msfaVec3{(headBaseX + headTopX) * 0.5, (seatTopY + headTopY) * 0.5, 0}
	headLen := math.Hypot(headTopX-headBaseX, headTopY-seatTopY) + 0.10
	headAngle := math.Atan2(headTopX-headBaseX, headTopY-seatTopY)
	fabric.AddOrientedBox(headMid, 0.11, headLen, D*0.88, 0, 0, -headAngle)
	// Carved wooden side trim rails flanking the headrest.
	for _, sz := range []float64{-1, 1} {
		legs.AddOrientedBox(
			msfaVec3{headMid.x, headMid.y, sz * (D * 0.455)},
			0.036, headLen*0.98, 0.032, 0, 0, -headAngle,
		)
	}
	// Rolled cylindrical crest at the top of the headrest.
	fabric.AddCylinder(
		msfaVec3{headTopX, headTopY, -D * 0.46},
		msfaVec3{headTopX, headTopY, D * 0.46},
		scrollR, scrollR, 14,
	)
	// Decorative wooden scroll end-caps on the headrest roll.
	for _, sz := range []float64{-1, 1} {
		legs.AddCylinder(
			msfaVec3{headTopX, headTopY, sz * (D * 0.46)},
			msfaVec3{headTopX, headTopY, sz * (D*0.46 + 0.022)},
			scrollR*0.92, scrollR*0.78, 12,
		)
	}

	// Subtle low upturned wooden foot-end lip on +X.
	legs.AddCylinder(
		msfaVec3{L*0.5 - 0.05, legH + trimH + 0.03, -D * 0.46},
		msfaVec3{L*0.5 - 0.05, legH + trimH + 0.03, D * 0.46},
		0.035, 0.035, 10,
	)

	// Sweeping asymmetric Victorian back rail descending from headrest toward foot end.
	backSpan := L * 0.62
	backSegs := 10
	for i := 0; i < backSegs; i++ {
		t := (float64(i) + 0.5) / float64(backSegs)
		cx := headTopX + scrollR*0.6 + t*backSpan
		// Smooth cosine sweep from full headrest height down to seat top.
		sweep := 0.5 * (1.0 + math.Cos(t*math.Pi))
		segH := math.Max(0.06, (headTopY-seatTopY)*sweep)
		cy := seatTopY + segH*0.5
		segW := (backSpan / float64(backSegs)) * 1.06
		fabric.AddBeveledBox(msfaVec3{cx, cy, -D*0.5 + 0.075}, segW, segH, 0.09, 0.018)
		// Wooden top crest molding along the sweeping back rail.
		legs.AddBeveledBox(msfaVec3{cx, cy + segH*0.5 + 0.012, -D*0.5 + 0.075}, segW, 0.028, 0.045, 0.006)
	}

	// Headrest cylindrical bolster + optional accent throw pillows.
	if cfg.pillows >= 1 {
		bolsterR := math.Min(0.095, D*0.12)
		bolsterX := headBaseX + bolsterR*0.85 + rng.Jitter(0.012)
		bolsterY := seatTopY + bolsterR*0.92
		pillow.AddCylinder(
			msfaVec3{bolsterX, bolsterY, -D * 0.36},
			msfaVec3{bolsterX, bolsterY, D * 0.36},
			bolsterR, bolsterR, 14,
		)
		// Rounded end caps on bolster.
		for _, sz := range []float64{-1, 1} {
			pillow.addSuperEllipsoid(
				msfaVec3{bolsterX, bolsterY, sz * (D * 0.36)},
				bolsterR*0.96, bolsterR*0.96, 0.035,
				0.95, 0.95, 0.95,
				0, 0, 0, 10, 8,
			)
		}
	}
	for i := 1; i < cfg.pillows; i++ {
		px := headBaseX + 0.24 + float64(i-1)*0.28 + rng.Jitter(0.02)
		if px > L*0.25 {
			px = L*0.25 - float64(i)*0.08
		}
		pz := -D*0.5 + 0.20 + rng.Jitter(0.015)
		pSize := math.Min(0.20, D*0.23)
		pillow.addSuperEllipsoid(
			msfaVec3{px, seatTopY + pSize*0.62, pz},
			pSize*0.85, pSize*0.78, pSize*0.30,
			0.55, 0.55, 0.80,
			-0.28+rng.Jitter(0.06), 0.35+rng.Jitter(0.12), rng.Jitter(0.08),
			12, 10,
		)
	}
}

// msfaPlaceThrowPillows places 0..4 angled accent throw pillows tucked into the sofa corners.
func msfaPlaceThrowPillows(pillow *msfaBuilder, count int, innerW, seatTopY, backFrontZ, size float64, rng *msfaRNG) {
	if count <= 0 {
		return
	}
	pHalf := math.Max(0.13, math.Min(0.21, size))
	pThick := pHalf * 0.36

	type placement struct {
		x, z, yaw, pitch, roll float64
	}
	cornerX := math.Max(0.12, innerW*0.5-pHalf*0.92)
	innerX := cornerX * 0.42
	spots := []placement{
		{-cornerX, backFrontZ + pThick*0.65, 0.52, -0.22, -0.10},
		{cornerX, backFrontZ + pThick*0.65, -0.52, -0.22, 0.10},
		{-innerX, backFrontZ + pThick*0.55, 0.24, -0.25, -0.05},
		{innerX, backFrontZ + pThick*0.55, -0.24, -0.25, 0.05},
	}

	for i := 0; i < count && i < len(spots); i++ {
		sp := spots[i]
		px := sp.x + rng.Jitter(0.018)
		pz := sp.z + rng.Jitter(0.014)
		py := seatTopY + pHalf*0.76 + rng.Jitter(0.008)
		pitch := sp.pitch + rng.Jitter(0.06)
		yaw := sp.yaw + rng.Jitter(0.10)
		roll := sp.roll + rng.Jitter(0.06)
		pillow.addSuperEllipsoid(
			msfaVec3{px, py, pz},
			pHalf, pHalf*0.92, pThick,
			0.52, 0.52, 0.82,
			pitch, yaw, roll, 12, 10,
		)
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh builder (msfa-prefixed)
// -----------------------------------------------------------------------------

type msfaVec3 struct {
	x, y, z float64
}

func (v msfaVec3) Add(o msfaVec3) msfaVec3 { return msfaVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v msfaVec3) Sub(o msfaVec3) msfaVec3 { return msfaVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v msfaVec3) Scale(s float64) msfaVec3 {
	return msfaVec3{v.x * s, v.y * s, v.z * s}
}

func (v msfaVec3) Dot(o msfaVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v msfaVec3) Cross(o msfaVec3) msfaVec3 {
	return msfaVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v msfaVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v msfaVec3) Norm() msfaVec3 {
	l := v.Len()
	if l <= 1e-12 {
		return msfaVec3{0, 1, 0}
	}
	return msfaVec3{v.x / l, v.y / l, v.z / l}
}

func msfaRotateEuler(v msfaVec3, pitchX, yawY, rollZ float64) msfaVec3 {
	// Roll around Z.
	if rollZ != 0 {
		cz, sz := math.Cos(rollZ), math.Sin(rollZ)
		v = msfaVec3{v.x*cz - v.y*sz, v.x*sz + v.y*cz, v.z}
	}
	// Pitch around X.
	if pitchX != 0 {
		cx, sx := math.Cos(pitchX), math.Sin(pitchX)
		v = msfaVec3{v.x, v.y*cx - v.z*sx, v.y*sx + v.z*cx}
	}
	// Yaw around Y.
	if yawY != 0 {
		cy, sy := math.Cos(yawY), math.Sin(yawY)
		v = msfaVec3{v.x*cy + v.z*sy, v.y, -v.x*sy + v.z*cy}
	}
	return v
}

type msfaBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *msfaBuilder) AddVert(p, n msfaVec3, uv [2]float64) uint32 {
	nn := n.Norm()
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *msfaBuilder) AddTri(p0, p1, p2, n msfaVec3, uv0, uv1, uv2 [2]float64) {
	nn := n.Norm()
	geo := p1.Sub(p0).Cross(p2.Sub(p0))
	if geo.Len() <= 1e-12 {
		return
	}
	if geo.Dot(nn) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	i0 := b.AddVert(p0, nn, uv0)
	i1 := b.AddVert(p1, nn, uv1)
	i2 := b.AddVert(p2, nn, uv2)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *msfaBuilder) AddQuad(p0, p1, p2, p3, n msfaVec3, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, n, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, n, uv0, uv2, uv3)
}

// addBeveledBox adds an axis-aligned rectangular box with 45-degree beveled edges.
func (b *msfaBuilder) AddBeveledBox(center msfaVec3, sx, sy, sz, bevel float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	maxB := math.Min(hx, math.Min(hy, hz)) * 0.45
	if bevel > maxB {
		bevel = maxB
	}
	if bevel < 1e-5 {
		b.AddOrientedBox(center, sx, sy, sz, 0, 0, 0)
		return
	}
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	ring := func(rx, y, rz float64) [4]msfaVec3 {
		return [4]msfaVec3{
			center.Add(msfaVec3{-rx, y, rz}),
			center.Add(msfaVec3{rx, y, rz}),
			center.Add(msfaVec3{rx, y, -rz}),
			center.Add(msfaVec3{-rx, y, -rz}),
		}
	}
	r0 := ring(ix, -hy, iz)
	r1 := ring(hx, -iy, hz)
	r2 := ring(hx, iy, hz)
	r3 := ring(ix, hy, iz)

	// Bottom and top caps.
	b.AddQuad(r0[0], r0[3], r0[2], r0[1], msfaVec3{0, -1, 0},
		[2]float64{0, 0}, [2]float64{0, iz * 2}, [2]float64{ix * 2, iz * 2}, [2]float64{ix * 2, 0})
	b.AddQuad(r3[0], r3[1], r3[2], r3[3], msfaVec3{0, 1, 0},
		[2]float64{0, 0}, [2]float64{ix * 2, 0}, [2]float64{ix * 2, iz * 2}, [2]float64{0, iz * 2})

	sideNormals := [4]msfaVec3{{0, 0, 1}, {1, 0, 0}, {0, 0, -1}, {-1, 0, 0}}
	diag := 0.7071067811865475
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		sn := sideNormals[i]
		nBot := msfaVec3{sn.x * diag, -diag, sn.z * diag}
		nTop := msfaVec3{sn.x * diag, diag, sn.z * diag}
		edgeLen := r1[j].Sub(r1[i]).Len()

		b.AddQuad(r0[i], r0[j], r1[j], r1[i], nBot,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
		b.AddQuad(r1[i], r1[j], r2[j], r2[i], sn,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, iy * 2}, [2]float64{0, iy * 2})
		b.AddQuad(r2[i], r2[j], r3[j], r3[i], nTop,
			[2]float64{0, 0}, [2]float64{edgeLen, 0}, [2]float64{edgeLen, bevel}, [2]float64{0, bevel})
	}
}

// addOrientedBox adds a rotated box centered at center with extents (sx, sy, sz).
func (b *msfaBuilder) AddOrientedBox(center msfaVec3, sx, sy, sz, pitchX, yawY, rollZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) msfaVec3 {
		return center.Add(msfaRotateEuler(msfaVec3{lx, ly, lz}, pitchX, yawY, rollZ))
	}
	xn := func(nx, ny, nz float64) msfaVec3 {
		return msfaRotateEuler(msfaVec3{nx, ny, nz}, pitchX, yawY, rollZ).Norm()
	}

	c000 := xf(-hx, -hy, -hz)
	c100 := xf(hx, -hy, -hz)
	c110 := xf(hx, hy, -hz)
	c010 := xf(-hx, hy, -hz)
	c001 := xf(-hx, -hy, hz)
	c101 := xf(hx, -hy, hz)
	c111 := xf(hx, hy, hz)
	c011 := xf(-hx, hy, hz)

	b.AddQuad(c001, c101, c111, c011, xn(0, 0, 1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(c100, c000, c010, c110, xn(0, 0, -1), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	b.AddQuad(c101, c100, c110, c111, xn(1, 0, 0), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(c000, c001, c011, c010, xn(-1, 0, 0), [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	b.AddQuad(c011, c111, c110, c010, xn(0, 1, 0), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	b.AddQuad(c000, c100, c101, c001, xn(0, -1, 0), [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addSuperEllipsoid builds a strictly convex rounded cushion/pillow mesh with smooth
// outward vertex normals derived from area-weighted incident triangle normals.
// Exponents ex, ey, ez in (0, 1] control squareness (0.35 = rounded cushion, 1.0 = ellipsoid).
func (b *msfaBuilder) addSuperEllipsoid(
	center msfaVec3,
	rx, ry, rz float64,
	ex, ey, ez float64,
	pitchX, yawY, rollZ float64,
	lonSegs, latSegs int,
) {
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	spow := func(v, e float64) float64 {
		if v < 0 {
			return -math.Pow(-v, e)
		}
		return math.Pow(v, e)
	}
	eval := func(lat, lon float64) msfaVec3 {
		cl, sl := math.Cos(lat), math.Sin(lat)
		cp, sp := math.Cos(lon), math.Sin(lon)
		local := msfaVec3{
			rx * spow(cl*cp, ex),
			ry * spow(sl, ey),
			rz * spow(cl*sp, ez),
		}
		return center.Add(msfaRotateEuler(local, pitchX, yawY, rollZ))
	}

	// Build vertex grid: bottom pole + (latSegs-1) rings of lonSegs + top pole.
	ringCount := latSegs - 1
	numVerts := 2 + ringCount*lonSegs
	pts := make([]msfaVec3, numVerts)
	uvs := make([][2]float64, numVerts)
	norms := make([]msfaVec3, numVerts)

	botIdx := 0
	topIdx := numVerts - 1
	pts[botIdx] = eval(-math.Pi*0.5, 0)
	uvs[botIdx] = [2]float64{0.5, 0.0}
	pts[topIdx] = eval(math.Pi*0.5, 0)
	uvs[topIdx] = [2]float64{0.5, 1.0}

	ringIdx := func(r, c int) int {
		return 1 + r*lonSegs + (c % lonSegs)
	}
	for r := 0; r < ringCount; r++ {
		vFrac := float64(r+1) / float64(latSegs)
		lat := -math.Pi*0.5 + vFrac*math.Pi
		for c := 0; c < lonSegs; c++ {
			uFrac := float64(c) / float64(lonSegs)
			lon := uFrac * 2.0 * math.Pi
			idx := ringIdx(r, c)
			pts[idx] = eval(lat, lon)
			uvs[idx] = [2]float64{uFrac, vFrac}
		}
	}

	type tri struct{ a, b, c int }
	tris := make([]tri, 0, lonSegs*latSegs*2)
	addLocalTri := func(i0, i1, i2 int) {
		p0, p1, p2 := pts[i0], pts[i1], pts[i2]
		geo := p1.Sub(p0).Cross(p2.Sub(p0))
		if geo.Len() <= 1e-12 {
			return
		}
		// Ensure outward orientation relative to center.
		centroid := p0.Add(p1).Add(p2).Scale(1.0 / 3.0)
		if geo.Dot(centroid.Sub(center)) < 0 {
			i1, i2 = i2, i1
			geo = geo.Scale(-1)
		}
		tris = append(tris, tri{i0, i1, i2})
		norms[i0] = norms[i0].Add(geo)
		norms[i1] = norms[i1].Add(geo)
		norms[i2] = norms[i2].Add(geo)
	}

	// Bottom cap.
	for c := 0; c < lonSegs; c++ {
		addLocalTri(botIdx, ringIdx(0, c+1), ringIdx(0, c))
	}
	// Middle quads.
	for r := 0; r < ringCount-1; r++ {
		for c := 0; c < lonSegs; c++ {
			a := ringIdx(r, c)
			bIdx := ringIdx(r, c+1)
			cIdx := ringIdx(r+1, c+1)
			d := ringIdx(r+1, c)
			addLocalTri(a, bIdx, cIdx)
			addLocalTri(a, cIdx, d)
		}
	}
	// Top cap.
	for c := 0; c < lonSegs; c++ {
		addLocalTri(topIdx, ringIdx(ringCount-1, c), ringIdx(ringCount-1, c+1))
	}

	base := uint32(len(b.positions))
	for i := 0; i < numVerts; i++ {
		b.AddVert(pts[i], norms[i], uvs[i])
	}
	for _, t := range tris {
		b.indices = append(b.indices, base+uint32(t.a), base+uint32(t.b), base+uint32(t.c))
	}
}

// addCylinder adds a capped tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (b *msfaBuilder) AddCylinder(p0, p1 msfaVec3, r0, r1 float64, segs int) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length <= 1e-6 || segs < 3 {
		return
	}
	uAxis := dir.Scale(1.0 / length)
	ref := msfaVec3{0, 1, 0}
	if math.Abs(uAxis.Dot(ref)) > 0.92 {
		ref = msfaVec3{1, 0, 0}
	}
	vAxis := ref.Cross(uAxis).Norm()
	wAxis := uAxis.Cross(vAxis).Norm()

	ring0 := make([]msfaVec3, segs)
	ring1 := make([]msfaVec3, segs)
	radials := make([]msfaVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := vAxis.Scale(ca).Add(wAxis.Scale(sa)).Norm()
		radials[i] = rad
		ring0[i] = p0.Add(rad.Scale(r0))
		ring1[i] = p1.Add(rad.Scale(r1))
	}

	circum := math.Pi * (r0 + r1)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circum
		u1 := float64(i+1) / float64(segs) * circum
		nMid := radials[i].Add(radials[j]).Norm()
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], nMid,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddTri(p0, ring0[j], ring0[i], uAxis.Scale(-1), [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		b.AddTri(p1, ring1[i], ring1[j], uAxis, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// addLathe adds a vertically oriented turned surface of revolution along +Y
// from base with total height h, given profile points (radius, t in [0,1]).
func (b *msfaBuilder) AddLathe(base msfaVec3, h float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 || h <= 1e-6 {
		return
	}
	rings := make([][]msfaVec3, len(profile))
	radials := make([]msfaVec3, segs)
	for c := 0; c < segs; c++ {
		ang := 2.0 * math.Pi * float64(c) / float64(segs)
		radials[c] = msfaVec3{math.Cos(ang), 0, math.Sin(ang)}
	}
	for r, pt := range profile {
		rad, y := pt[0], base.y+pt[1]*h
		rings[r] = make([]msfaVec3, segs)
		for c := 0; c < segs; c++ {
			rings[r][c] = msfaVec3{base.x + radials[c].x*rad, y, base.z + radials[c].z*rad}
		}
	}

	for r := 0; r < len(profile)-1; r++ {
		v0, v1 := profile[r][1], profile[r+1][1]
		for c := 0; c < segs; c++ {
			cn := (c + 1) % segs
			p0, p1, p2, p3 := rings[r][c], rings[r][cn], rings[r+1][cn], rings[r+1][c]
			// Compute outward face normal.
			n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
			nMidRad := radials[c].Add(radials[cn]).Norm()
			if n.Dot(nMidRad) < 0 {
				n = n.Scale(-1)
			}
			u0 := float64(c) / float64(segs)
			u1 := float64(c+1) / float64(segs)
			b.AddQuad(p0, p1, p2, p3, n,
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	// Bottom and top caps.
	pBot := msfaVec3{base.x, base.y + profile[0][1]*h, base.z}
	pTop := msfaVec3{base.x, base.y + profile[len(profile)-1][1]*h, base.z}
	for c := 0; c < segs; c++ {
		cn := (c + 1) % segs
		b.AddTri(pBot, rings[0][cn], rings[0][c], msfaVec3{0, -1, 0}, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		b.AddTri(pTop, rings[len(profile)-1][c], rings[len(profile)-1][cn], msfaVec3{0, 1, 0}, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & utility helpers (msfa-prefixed)
// -----------------------------------------------------------------------------

type msfaRNG struct {
	state uint64
}

func msfaNewRNG(seed int64) *msfaRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msfaRNG{state: s}
}

func (r *msfaRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msfaRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *msfaRNG) Jitter(amplitude float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amplitude
}

func msfaIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msfaCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func msfaCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msfaCleanZero(v[0]), msfaCleanZero(v[1]), msfaCleanZero(v[2])}
}

func msfaParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msfaSRGBToLinear(float64(r) / 255.0),
		msfaSRGBToLinear(float64(g) / 255.0),
		msfaSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msfaSRGBToLinear(c float64) float64 {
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

func msfaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsofa-*.tmp")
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
