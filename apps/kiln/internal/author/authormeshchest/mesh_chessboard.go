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
	mchbDefaultPreset     = "staunton"
	mchbDefaultBoardSize  = 0.48
	mchbDefaultHeight     = 0.0
	mchbDefaultPieceScale = 1.0
	mchbDefaultPieces     = true
	mchbDefaultClock      = true
	mchbDefaultSegments   = 16
	mchbDefaultSeed       = int64(1)

	mchbMinSegments = 8
	mchbMaxSegments = 64
)

// MeshChessboardOptions configures BuildMeshChessboard and WriteMeshChessboardGLB.
type MeshChessboardOptions struct {
	Preset           string
	BoardSize        float64
	Height           float64
	PieceScale       float64
	Pieces           bool
	Clock            bool
	Segments         int
	Seed             int64
	LightSquareColor string
	DarkSquareColor  string
	FrameColor       string
	LightPieceColor  string
	DarkPieceColor   string
}

// DefaultMeshChessboardOptions returns the default procedural chessboard prop generator options.
func DefaultMeshChessboardOptions() MeshChessboardOptions {
	return MeshChessboardOptions{
		Preset:     mchbDefaultPreset,
		BoardSize:  mchbDefaultBoardSize,
		Height:     mchbDefaultHeight,
		PieceScale: mchbDefaultPieceScale,
		Pieces:     mchbDefaultPieces,
		Clock:      mchbDefaultClock,
		Segments:   mchbDefaultSegments,
		Seed:       mchbDefaultSeed,
	}
}

// MeshChessboardReport summarizes a BuildMeshChessboard or WriteMeshChessboardGLB run.
type MeshChessboardReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	BoardSize  float64    `json:"boardSize"`
	Height     float64    `json:"height"`
	PieceScale float64    `json:"pieceScale"`
	Pieces     bool       `json:"pieces"`
	Clock      bool       `json:"clock"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mchbPresetPalette struct {
	defaultHeight float64
	lightSquare   string
	darkSquare    string
	frame         string
	lightPiece    string
	darkPiece     string
}

func mchbPaletteForPreset(preset string) mchbPresetPalette {
	switch preset {
	case "table":
		return mchbPresetPalette{
			defaultHeight: 0.76,
			lightSquare:   "#e2c89c",
			darkSquare:    "#522f1a",
			frame:         "#3a1e12",
			lightPiece:    "#ebd7b2",
			darkPiece:     "#231a16",
		}
	case "marble":
		return mchbPresetPalette{
			defaultHeight: 0.048,
			lightSquare:   "#ecebe6",
			darkSquare:    "#1c1e22",
			frame:         "#c8a248",
			lightPiece:    "#e8e4da",
			darkPiece:     "#202228",
		}
	case "holo":
		return mchbPresetPalette{
			defaultHeight: 0.78,
			lightSquare:   "#28e0ff",
			darkSquare:    "#ff9a2e",
			frame:         "#363d48",
			lightPiece:    "#42f0ff",
			darkPiece:     "#ffaa38",
		}
	case "medieval":
		return mchbPresetPalette{
			defaultHeight: 0.055,
			lightSquare:   "#9e8768",
			darkSquare:    "#4a3726",
			frame:         "#3c2b1c",
			lightPiece:    "#dfd3bc",
			darkPiece:     "#43484e",
		}
	default: // staunton
		return mchbPresetPalette{
			defaultHeight: 0.045,
			lightSquare:   "#e6cfa8",
			darkSquare:    "#5c3820",
			frame:         "#3b2214",
			lightPiece:    "#edd8b4",
			darkPiece:     "#241c18",
		}
	}
}

type mchbNormalizedOpts struct {
	preset      string
	boardSize   float64
	height      float64
	pieceScale  float64
	pieces      bool
	clock       bool
	segments    int
	seed        int64
	lightSquare [3]float64
	darkSquare  [3]float64
	frame       [3]float64
	lightPiece  [3]float64
	darkPiece   [3]float64
}

func mchbNormalizeOptions(opts MeshChessboardOptions) (mchbNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mchbDefaultPreset
	}
	switch preset {
	case "staunton", "table", "marble", "holo", "medieval":
	default:
		return mchbNormalizedOpts{}, fmt.Errorf("gen mesh chessboard: unsupported preset %q (want staunton, table, marble, holo, or medieval)", opts.Preset)
	}

	if !mchbIsFinite(opts.BoardSize) || opts.BoardSize <= 0 {
		return mchbNormalizedOpts{}, fmt.Errorf("gen mesh chessboard: board-size must be finite and > 0, got %v", opts.BoardSize)
	}
	if !mchbIsFinite(opts.Height) || opts.Height < 0 {
		return mchbNormalizedOpts{}, fmt.Errorf("gen mesh chessboard: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mchbIsFinite(opts.PieceScale) || opts.PieceScale <= 0 {
		return mchbNormalizedOpts{}, fmt.Errorf("gen mesh chessboard: piece-scale must be finite and > 0, got %v", opts.PieceScale)
	}
	if opts.Segments < mchbMinSegments || opts.Segments > mchbMaxSegments {
		return mchbNormalizedOpts{}, fmt.Errorf("gen mesh chessboard: segments must be in [%d, %d], got %d", mchbMinSegments, mchbMaxSegments, opts.Segments)
	}

	pal := mchbPaletteForPreset(preset)
	effHeight := opts.Height
	if effHeight == 0 {
		effHeight = pal.defaultHeight
	}

	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mchbParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	lightSq, err := resolveColor(opts.LightSquareColor, pal.lightSquare, "light-square-color")
	if err != nil {
		return mchbNormalizedOpts{}, err
	}
	darkSq, err := resolveColor(opts.DarkSquareColor, pal.darkSquare, "dark-square-color")
	if err != nil {
		return mchbNormalizedOpts{}, err
	}
	frameCol, err := resolveColor(opts.FrameColor, pal.frame, "frame-color")
	if err != nil {
		return mchbNormalizedOpts{}, err
	}
	lightPc, err := resolveColor(opts.LightPieceColor, pal.lightPiece, "light-piece-color")
	if err != nil {
		return mchbNormalizedOpts{}, err
	}
	darkPc, err := resolveColor(opts.DarkPieceColor, pal.darkPiece, "dark-piece-color")
	if err != nil {
		return mchbNormalizedOpts{}, err
	}

	return mchbNormalizedOpts{
		preset:      preset,
		boardSize:   opts.BoardSize,
		height:      effHeight,
		pieceScale:  opts.PieceScale,
		pieces:      opts.Pieces,
		clock:       opts.Clock,
		segments:    opts.Segments,
		seed:        opts.Seed,
		lightSquare: lightSq,
		darkSquare:  darkSq,
		frame:       frameCol,
		lightPiece:  lightPc,
		darkPiece:   darkPc,
	}, nil
}

// BuildMeshChessboard constructs a deterministic procedural chessboard or chess table prop model.
func BuildMeshChessboard(opts MeshChessboardOptions) (*scenemodel.Built, MeshChessboardReport, error) {
	cfg, err := mchbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChessboardReport{}, err
	}

	lightSq := &mchbSubmesh{}
	darkSq := &mchbSubmesh{}
	frame := &mchbSubmesh{}
	lightPc := &mchbSubmesh{}
	darkPc := &mchbSubmesh{}
	rng := mchbNewRNG(cfg.seed)

	switch cfg.preset {
	case "staunton":
		mchbBuildStaunton(cfg, rng, lightSq, darkSq, frame, lightPc, darkPc)
	case "table":
		mchbBuildTable(cfg, rng, lightSq, darkSq, frame, lightPc, darkPc)
	case "marble":
		mchbBuildMarble(cfg, rng, lightSq, darkSq, frame, lightPc, darkPc)
	case "holo":
		mchbBuildHolo(cfg, rng, lightSq, darkSq, frame, lightPc, darkPc)
	case "medieval":
		mchbBuildMedieval(cfg, rng, lightSq, darkSq, frame, lightPc, darkPc)
	}

	mats := mchbBuildMaterials(cfg)
	submeshes := []*mchbSubmesh{lightSq, darkSq, frame, lightPc, darkPc}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	for i, sm := range submeshes {
		if len(sm.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chessboard")
	if err := root.AddChild(node); err != nil {
		return nil, MeshChessboardReport{}, fmt.Errorf("gen mesh chessboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chessboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chessboard",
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

	rep := MeshChessboardReport{
		Preset:     cfg.preset,
		BoardSize:  cfg.boardSize,
		Height:     cfg.height,
		PieceScale: cfg.pieceScale,
		Pieces:     cfg.pieces,
		Clock:      cfg.clock,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mchbCleanVec3(bMin),
		BoundsMax:  mchbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshChessboardGLB generates a procedural chessboard prop and writes it atomically to outPath.
func WriteMeshChessboardGLB(outPath string, opts MeshChessboardOptions) (MeshChessboardReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChessboardReport{}, errors.New("gen mesh chessboard: output path is required")
	}

	built, rep, err := BuildMeshChessboard(opts)
	if err != nil {
		return MeshChessboardReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChessboardReport{}, fmt.Errorf("gen mesh chessboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChessboardReport{}, fmt.Errorf("gen mesh chessboard: mkdir: %w", err)
	}
	if err := mchbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChessboardReport{}, fmt.Errorf("gen mesh chessboard: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

func mchbBuildMaterials(cfg mchbNormalizedOpts) [5]scenemodel.Material {
	mk := func(name string, col [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	switch cfg.preset {
	case "table":
		return [5]scenemodel.Material{
			mk("chessboard_light_squares", cfg.lightSquare, 0.28, 0.02),
			mk("chessboard_dark_squares", cfg.darkSquare, 0.28, 0.02),
			mk("chessboard_frame", cfg.frame, 0.32, 0.06),
			mk("chessboard_light_pieces", cfg.lightPiece, 0.30, 0.02),
			mk("chessboard_dark_pieces", cfg.darkPiece, 0.25, 0.04),
		}
	case "marble":
		return [5]scenemodel.Material{
			mk("chessboard_light_squares", cfg.lightSquare, 0.14, 0.04),
			mk("chessboard_dark_squares", cfg.darkSquare, 0.12, 0.06),
			mk("chessboard_frame", cfg.frame, 0.24, 0.78),
			mk("chessboard_light_pieces", cfg.lightPiece, 0.16, 0.04),
			mk("chessboard_dark_pieces", cfg.darkPiece, 0.14, 0.06),
		}
	case "holo":
		lightSq := mk("chessboard_light_squares", cfg.lightSquare, 0.20, 0.10)
		lightSq.Emissive = math3d.Vec3{
			X: float32(cfg.lightSquare[0] * 0.75),
			Y: float32(cfg.lightSquare[1] * 0.75),
			Z: float32(cfg.lightSquare[2] * 0.75),
		}
		darkSq := mk("chessboard_dark_squares", cfg.darkSquare, 0.20, 0.10)
		darkSq.Emissive = math3d.Vec3{
			X: float32(cfg.darkSquare[0] * 0.75),
			Y: float32(cfg.darkSquare[1] * 0.75),
			Z: float32(cfg.darkSquare[2] * 0.75),
		}
		frameMat := mk("chessboard_frame", cfg.frame, 0.34, 0.72)
		lightPc := mk("chessboard_light_pieces", cfg.lightPiece, 0.18, 0.05)
		lightPc.BaseColor.W = 0.78
		lightPc.AlphaMode = render3d.AlphaBlend
		lightPc.Emissive = math3d.Vec3{
			X: float32(cfg.lightPiece[0] * 0.85),
			Y: float32(cfg.lightPiece[1] * 0.85),
			Z: float32(cfg.lightPiece[2] * 0.85),
		}
		darkPc := mk("chessboard_dark_pieces", cfg.darkPiece, 0.18, 0.05)
		darkPc.BaseColor.W = 0.78
		darkPc.AlphaMode = render3d.AlphaBlend
		darkPc.Emissive = math3d.Vec3{
			X: float32(cfg.darkPiece[0] * 0.85),
			Y: float32(cfg.darkPiece[1] * 0.85),
			Z: float32(cfg.darkPiece[2] * 0.85),
		}
		return [5]scenemodel.Material{lightSq, darkSq, frameMat, lightPc, darkPc}
	case "medieval":
		return [5]scenemodel.Material{
			mk("chessboard_light_squares", cfg.lightSquare, 0.72, 0.02),
			mk("chessboard_dark_squares", cfg.darkSquare, 0.76, 0.02),
			mk("chessboard_frame", cfg.frame, 0.78, 0.06),
			mk("chessboard_light_pieces", cfg.lightPiece, 0.54, 0.02),
			mk("chessboard_dark_pieces", cfg.darkPiece, 0.68, 0.04),
		}
	default: // staunton
		return [5]scenemodel.Material{
			mk("chessboard_light_squares", cfg.lightSquare, 0.34, 0.02),
			mk("chessboard_dark_squares", cfg.darkSquare, 0.36, 0.02),
			mk("chessboard_frame", cfg.frame, 0.30, 0.08),
			mk("chessboard_light_pieces", cfg.lightPiece, 0.32, 0.02),
			mk("chessboard_dark_pieces", cfg.darkPiece, 0.26, 0.04),
		}
	}
}

// ============================================================================
// Preset Builders
// ============================================================================

// mchbBuildStaunton builds a beveled walnut-and-maple tournament chessboard with
// corner inlays, 32 turned Staunton pieces, and an optional analog dual-dial chess clock.
func mchbBuildStaunton(cfg mchbNormalizedOpts, rng *mchbRNG, lightSq, darkSq, frame, lightPc, darkPc *mchbSubmesh) {
	B := cfg.boardSize
	H := cfg.height
	border := B * 0.11
	outer := B + 2*border
	footH := math.Min(H*0.16, 0.008)
	tileH := math.Min(H*0.18, 0.006)
	frameTopY := H - tileH*0.5

	// Corner felt feet grounded at Y=0.
	footInset := outer*0.5 - border*0.55
	footSize := border * 0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			frame.AddBox(sx*footInset, footH*0.5, sz*footInset, footSize, footH, footSize)
		}
	}

	// Beveled walnut board frame.
	frame.AddFrustumBox(0, footH, frameTopY, 0, outer*1.02, outer*1.02, outer, outer)
	// Raised perimeter rim around the inlaid field.
	rimThick := border * 0.32
	rimY0 := frameTopY
	rimY1 := H + tileH*0.15
	rimHalf := outer*0.5 - rimThick*0.5
	frame.AddBox(0, (rimY0+rimY1)*0.5, rimHalf, outer, rimY1-rimY0, rimThick)
	frame.AddBox(0, (rimY0+rimY1)*0.5, -rimHalf, outer, rimY1-rimY0, rimThick)
	frame.AddBox(rimHalf, (rimY0+rimY1)*0.5, 0, rimThick, rimY1-rimY0, outer-2*rimThick)
	frame.AddBox(-rimHalf, (rimY0+rimY1)*0.5, 0, rimThick, rimY1-rimY0, outer-2*rimThick)

	// Corner inlay accents on the frame corners.
	inlayOff := outer*0.5 - border*0.52
	inlaySz := border * 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lightSq.AddBox(sx*inlayOff, frameTopY+tileH*0.28, sz*inlayOff, inlaySz, tileH*0.55, inlaySz)
		}
	}

	// 8x8 inlaid playing grid.
	mchbAddGrid8x8(lightSq, darkSq, B, frameTopY, H, 0.0006, 0, rng)

	if cfg.pieces {
		mchbPlaceStandardPieces(cfg, rng, lightPc, darkPc, H, B/8.0, "staunton")
	}

	if cfg.clock {
		clockW := B * 0.32
		clockX := outer*0.5 + clockW*0.62
		mchbAddAnalogClock(frame, lightPc, darkPc, clockX, 0, 0, B*0.18, cfg.segments, rng)
	}
}

// mchbBuildTable builds a Victorian turned-pedestal parlor chess table with side piece drawers,
// inlaid board top, full 32-piece Staunton set, and optional twin parlor chess clocks.
func mchbBuildTable(cfg mchbNormalizedOpts, rng *mchbRNG, lightSq, darkSq, frame, lightPc, darkPc *mchbSubmesh) {
	B := cfg.boardSize
	H := cfg.height
	border := B * 0.18
	outer := B + 2*border
	tileH := math.Min(H*0.012, 0.008)
	apronH := math.Min(H*0.12, 0.095)
	topSlabH := math.Min(H*0.045, 0.032)
	apronBottomY := H - topSlabH - apronH
	if apronBottomY < H*0.25 {
		apronBottomY = H * 0.25
		apronH = math.Max(0.01, (H-apronBottomY)*0.65)
		topSlabH = math.Max(0.008, H-apronBottomY-apronH)
	}
	pedestalTopY := apronBottomY
	segs := cfg.segments

	// Four splayed cabriole-style pedestal feet grounded at Y=0.
	footFootprint := outer * 0.44
	footBaseH := pedestalTopY * 0.14
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Splayed leg beam from center hub to outer foot pad.
		legMidR := footFootprint * 0.52
		legLen := footFootprint * 0.96
		legW := outer * 0.075
		frame.AddRotatedBox(ca*legMidR, footBaseH*0.62, sa*legMidR, legLen, footBaseH*0.65, legW, -ang)
		// Outer lion-paw foot pad touching Y=0.
		padR := footFootprint * 0.92
		frame.AddLathe(ca*padR, 0, sa*padR, []mchbProfilePt{
			{y: 0, r: legW * 0.72},
			{y: footBaseH * 0.35, r: legW * 0.80},
			{y: footBaseH * 0.85, r: legW * 0.55},
		}, mchbClampInt(segs/2, 8, 16), true, true)
	}

	// Victorian lathe-turned central baluster pedestal column.
	colR := outer * 0.115
	pedProfile := []mchbProfilePt{
		{y: footBaseH * 0.25, r: colR * 1.45},
		{y: footBaseH * 0.90, r: colR * 1.35},
		{y: pedestalTopY * 0.22, r: colR * 1.08},
		{y: pedestalTopY * 0.30, r: colR * 0.78},
		{y: pedestalTopY * 0.44, r: colR * 1.28},
		{y: pedestalTopY * 0.56, r: colR * 1.18},
		{y: pedestalTopY * 0.68, r: colR * 0.72},
		{y: pedestalTopY * 0.82, r: colR * 0.88},
		{y: pedestalTopY * 0.92, r: colR * 1.32},
		{y: pedestalTopY, r: colR * 1.55},
	}
	frame.AddLathe(0, 0, 0, pedProfile, segs, true, true)

	// Under-table apron box with twin side piece drawers (+X and -X).
	apronW := outer * 0.86
	frame.AddBox(0, apronBottomY+apronH*0.5, 0, apronW, apronH, apronW)
	drawerW := apronW * 0.62
	drawerH := apronH * 0.64
	drawerProtrude := outer * 0.028
	for _, sign := range []float64{-1, 1} {
		dx := sign * (apronW*0.5 + drawerProtrude*0.5)
		dy := apronBottomY + apronH*0.5
		frame.AddBox(dx, dy, 0, drawerProtrude, drawerH, drawerW)
		// Turned brass/light drawer pull knob.
		knobX := sign * (apronW*0.5 + drawerProtrude + drawerH*0.22)
		lightSq.AddEllipsoid(knobX, dy, 0, drawerH*0.20, drawerH*0.20, drawerH*0.20, 8, 6)
	}

	// Molded tabletop slab with beveled underside.
	topY0 := H - topSlabH
	frameTopY := H - tileH*0.5
	frame.AddFrustumBox(0, topY0, frameTopY, 0, outer*0.95, outer*0.95, outer, outer)

	// Inlaid 8x8 playing grid.
	mchbAddGrid8x8(lightSq, darkSq, B, frameTopY, H, 0.0006, 0, rng)

	if cfg.pieces {
		mchbPlaceStandardPieces(cfg, rng, lightPc, darkPc, H, B/8.0, "staunton")
	}

	if cfg.clock {
		// Twin parlor chess clocks resting neatly on the wide border sides (+X and -X).
		clockScale := B * 0.135
		clockX := B*0.5 + border*0.54
		mchbAddAnalogClock(frame, lightPc, darkPc, clockX, frameTopY, 0, clockScale, segs, rng)
		mchbAddAnalogClock(frame, lightPc, darkPc, -clockX, frameTopY, 0, clockScale, segs, rng)
	}
}

// mchbBuildMarble builds a polished Carrara marble & black onyx board with gilded brass rim,
// heavy stone-carved chess pieces, and optional marble-and-brass chess clock.
func mchbBuildMarble(cfg mchbNormalizedOpts, rng *mchbRNG, lightSq, darkSq, frame, lightPc, darkPc *mchbSubmesh) {
	B := cfg.boardSize
	H := cfg.height
	border := B * 0.13
	outer := B + 2*border
	plinthH := H * 0.42
	tileH := math.Min(H*0.22, 0.008)
	slabTopY := H - tileH*0.5

	// Heavy stepped stone plinth grounded at Y=0.
	darkSq.AddFrustumBox(0, 0, plinthH, 0, outer*1.04, outer*1.04, outer*0.99, outer*0.99)
	// Polished light marble upper slab.
	lightSq.AddFrustumBox(0, plinthH, slabTopY, 0, outer*0.99, outer*0.99, outer*0.97, outer*0.97)

	// Gilded brass perimeter rim and inner inlay pinstripe.
	rimW := border * 0.24
	rimY0 := plinthH * 0.85
	rimY1 := H + tileH*0.18
	rimOff := outer*0.5 - rimW*0.5
	frame.AddBox(0, (rimY0+rimY1)*0.5, rimOff, outer, rimY1-rimY0, rimW)
	frame.AddBox(0, (rimY0+rimY1)*0.5, -rimOff, outer, rimY1-rimY0, rimW)
	frame.AddBox(rimOff, (rimY0+rimY1)*0.5, 0, rimW, rimY1-rimY0, outer-2*rimW)
	frame.AddBox(-rimOff, (rimY0+rimY1)*0.5, 0, rimW, rimY1-rimY0, outer-2*rimW)

	// Thin gilded brass fillet framing the 8x8 playing grid.
	filletW := border * 0.09
	filletOff := B*0.5 + filletW*0.55
	frame.AddBox(0, slabTopY+tileH*0.25, filletOff, B+2*filletW, tileH*0.65, filletW)
	frame.AddBox(0, slabTopY+tileH*0.25, -filletOff, B+2*filletW, tileH*0.65, filletW)
	frame.AddBox(filletOff, slabTopY+tileH*0.25, 0, filletW, tileH*0.65, B)
	frame.AddBox(-filletOff, slabTopY+tileH*0.25, 0, filletW, tileH*0.65, B)

	// 8x8 Carrara marble & black onyx inlaid squares.
	mchbAddGrid8x8(lightSq, darkSq, B, slabTopY, H, 0.0005, 0, rng)

	if cfg.pieces {
		mchbPlaceStandardPieces(cfg, rng, lightPc, darkPc, H, B/8.0, "marble")
	}

	if cfg.clock {
		clockW := B * 0.30
		clockX := outer*0.5 + clockW*0.64
		mchbAddAnalogClock(frame, lightPc, darkPc, clockX, 0, 0, B*0.17, cfg.segments, rng)
	}
}

// mchbBuildHolo builds a circular sci-fi starship lounge Dejarik-style holographic chess table
// with checkered glowing cyan/amber concentric ring grid and translucent glowing pieces.
func mchbBuildHolo(cfg mchbNormalizedOpts, rng *mchbRNG, lightSq, darkSq, frame, lightPc, darkPc *mchbSubmesh) {
	D := cfg.boardSize
	R := D * 0.5
	H := cfg.height
	segs := cfg.segments
	outerR := R * 1.24
	rimH := math.Min(H*0.14, 0.095)
	pedTopY := math.Max(H*0.2, H-rimH)

	// Circular sci-fi flanged pedestal grounded at Y=0.
	pedProfile := []mchbProfilePt{
		{y: 0, r: outerR * 0.72},
		{y: pedTopY * 0.06, r: outerR * 0.72},
		{y: pedTopY * 0.12, r: outerR * 0.52},
		{y: pedTopY * 0.16, r: outerR * 0.36},
		{y: pedTopY * 0.72, r: outerR * 0.30},
		{y: pedTopY * 0.84, r: outerR * 0.44},
		{y: pedTopY, r: outerR * 0.86},
	}
	frame.AddLathe(0, 0, 0, pedProfile, segs, true, true)

	// Glowing cyan ring accent around mid-pedestal.
	lightSq.AddLathe(0, 0, 0, []mchbProfilePt{
		{y: pedTopY * 0.44, r: outerR * 0.325},
		{y: pedTopY * 0.49, r: outerR * 0.335},
		{y: pedTopY * 0.54, r: outerR * 0.325},
	}, segs, false, false)

	// Circular table deck and raised outer metallic bezel.
	deckY := H - rimH*0.12
	frame.AddLathe(0, 0, 0, []mchbProfilePt{
		{y: pedTopY, r: outerR * 0.86},
		{y: pedTopY + rimH*0.45, r: outerR},
		{y: H, r: outerR * 0.98},
		{y: H, r: R * 1.03},
		{y: deckY, r: R * 1.02},
	}, segs, false, true)
	// Solid dark metallic base plate under the holo grid.
	frame.AddCylinder(0, pedTopY, deckY, 0, R*1.02, R*1.02, segs)

	// Central glowing emitter hub.
	hubR := R * 0.22
	lightSq.AddCylinder(0, deckY, H+0.002, 0, hubR*0.92, hubR*0.78, segs)
	frame.AddCylinder(0, deckY, H+0.004, 0, hubR*0.42, hubR*0.36, segs)

	// Two concentric rings of 12 checkered glowing cyan/amber sectors (24 sectors total).
	ringInner0 := hubR * 1.06
	ringMid := R * 0.62
	ringOuter1 := R * 0.98
	sectorCount := 12
	arcSegs := mchbClampInt(segs/6, 2, 6)
	gapAng := 0.016
	tileTopY := H + 0.003

	for ring := 0; ring < 2; ring++ {
		r0, r1 := ringInner0, ringMid-R*0.025
		if ring == 1 {
			r0, r1 = ringMid+R*0.025, ringOuter1
		}
		for s := 0; s < sectorCount; s++ {
			a0 := float64(s)*(2*math.Pi/float64(sectorCount)) + gapAng
			a1 := float64(s+1)*(2*math.Pi/float64(sectorCount)) - gapAng
			target := lightSq
			if (ring+s)%2 == 1 {
				target = darkSq
			}
			target.addSectorRing(0, deckY, tileTopY, 0, r0, r1, a0, a1, arcSegs)
		}
	}

	if cfg.pieces {
		// Place 16 light and 16 dark translucent holographic pieces across the two concentric rings.
		sqScale := (R / 4.2) * cfg.pieceScale
		ringRadii := [2]float64{(ringInner0 + ringMid) * 0.5, (ringMid + ringOuter1) * 0.5}
		pieceKinds := [8]mchbPieceKind{
			mchbRook, mchbKnight, mchbBishop, mchbQueen, mchbKing, mchbBishop, mchbKnight, mchbRook,
		}
		// Light faction on -Z / +X half, dark faction on +Z / -X half.
		for side := 0; side < 2; side++ {
			sm := lightPc
			baseAng := 0.0
			if side == 1 {
				sm = darkPc
				baseAng = math.Pi
			}
			// 8 inner-ring vanguard pawns.
			for i := 0; i < 8; i++ {
				ang := baseAng + (float64(i)+0.5)*(math.Pi/8.0) + (rng.Float64()-0.5)*0.04
				px := math.Cos(ang) * ringRadii[0]
				pz := math.Sin(ang) * ringRadii[0]
				yaw := -ang + math.Pi + (rng.Float64()-0.5)*0.12
				mchbAddHoloPiece(sm, px, tileTopY, pz, sqScale, mchbPawn, yaw, segs)
			}
			// 8 outer-ring major holo units.
			for i := 0; i < 8; i++ {
				ang := baseAng + (float64(i)+0.5)*(math.Pi/8.0) + (rng.Float64()-0.5)*0.04
				px := math.Cos(ang) * ringRadii[1]
				pz := math.Sin(ang) * ringRadii[1]
				yaw := -ang + math.Pi + (rng.Float64()-0.5)*0.12
				mchbAddHoloPiece(sm, px, tileTopY, pz, sqScale, pieceKinds[i], yaw, segs)
			}
		}
	}

	if cfg.clock {
		// Sleek sci-fi holographic turn-timer console mounted on the +X table bezel.
		cx := outerR * 0.94
		cy := H + rimH*0.24
		cw := D * 0.14
		ch := D * 0.075
		cd := D * 0.22
		frame.AddBox(cx, cy, 0, cw, ch, cd)
		lightPc.AddBox(cx-cw*0.18, cy+ch*0.52, -cd*0.24, cw*0.42, ch*0.12, cd*0.34)
		darkPc.AddBox(cx-cw*0.18, cy+ch*0.52, cd*0.24, cw*0.42, ch*0.12, cd*0.34)
	}
}

// mchbBuildMedieval builds a rustic weathered oak tavern chessboard with iron corner brackets,
// chunky carved Viking Lewis-style bone/ivory and slate pieces, and an optional tavern turn timer.
func mchbBuildMedieval(cfg mchbNormalizedOpts, rng *mchbRNG, lightSq, darkSq, frame, lightPc, darkPc *mchbSubmesh) {
	B := cfg.boardSize
	H := cfg.height
	border := B * 0.14
	outer := B + 2*border
	footH := math.Min(H*0.22, 0.012)
	tileH := math.Min(H*0.20, 0.008)
	frameTopY := H - tileH*0.5

	// Chunky hand-hewn corner feet grounded at Y=0.
	footOff := outer*0.5 - border*0.48
	footW := border * 0.62
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			frame.AddBox(sx*footOff, footH*0.5, sz*footOff, footW, footH, footW)
		}
	}

	// Thick rustic oak plank frame.
	frame.AddFrustumBox(0, footH, frameTopY, 0, outer*1.03, outer*1.03, outer, outer)

	// Raised rustic border strips with iron-style corner strap brackets.
	rimW := border * 0.42
	rimY1 := H + tileH*0.22
	rimOff := outer*0.5 - rimW*0.5
	frame.AddBox(0, (frameTopY+rimY1)*0.5, rimOff, outer, rimY1-frameTopY, rimW)
	frame.AddBox(0, (frameTopY+rimY1)*0.5, -rimOff, outer, rimY1-frameTopY, rimW)
	frame.AddBox(rimOff, (frameTopY+rimY1)*0.5, 0, rimW, rimY1-frameTopY, outer-2*rimW)
	frame.AddBox(-rimOff, (frameTopY+rimY1)*0.5, 0, rimW, rimY1-frameTopY, outer-2*rimW)

	// Dark slate/iron corner strap brackets with studs.
	brLen := border * 0.88
	brThick := tileH * 0.45
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (outer*0.5 - brLen*0.48)
			cz := sz * (outer*0.5 - rimW*0.48)
			darkPc.AddBox(cx, rimY1+brThick*0.4, cz, brLen, brThick, rimW*0.55)
			cx2 := sx * (outer*0.5 - rimW*0.48)
			cz2 := sz * (outer*0.5 - brLen*0.48)
			darkPc.AddBox(cx2, rimY1+brThick*0.4, cz2, rimW*0.55, brThick, brLen)
		}
	}

	// 8x8 weathered oak squares with subtle hand-carved height jitter.
	mchbAddGrid8x8(lightSq, darkSq, B, frameTopY, H, 0.0014, 0.0007, rng)

	if cfg.pieces {
		mchbPlaceStandardPieces(cfg, rng, lightPc, darkPc, H, B/8.0, "medieval")
	}

	if cfg.clock {
		// Rustic wooden dual-dial / tavern turn-timer box beside the board.
		clockW := B * 0.30
		clockX := outer*0.5 + clockW*0.64
		mchbAddAnalogClock(frame, lightPc, darkPc, clockX, 0, 0, B*0.18, mchbClampInt(cfg.segments, 8, 16), rng)
	}
}

// ============================================================================
// Board Grid & Clock Helpers
// ============================================================================

func mchbAddGrid8x8(lightSq, darkSq *mchbSubmesh, boardSize, baseY, topY, gap, heightJitter float64, rng *mchbRNG) {
	sq := boardSize / 8.0
	tileW := sq - gap
	if tileW <= 0 {
		tileW = sq * 0.96
	}
	half := boardSize * 0.5
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			cx := -half + (float64(col)+0.5)*sq
			cz := -half + (float64(row)+0.5)*sq
			jitter := 0.0
			if heightJitter > 0 {
				jitter = (rng.Float64() - 0.5) * 2.0 * heightJitter
			}
			y1 := topY + jitter
			if y1 <= baseY+1e-4 {
				y1 = baseY + 1e-4
			}
			h := y1 - baseY
			if (row+col)%2 == 0 {
				lightSq.AddBox(cx, baseY+h*0.5, cz, tileW, h, tileW)
			} else {
				darkSq.AddBox(cx, baseY+h*0.5, cz, tileW, h, tileW)
			}
		}
	}
}

func mchbAddAnalogClock(frame, lightPc, darkPc *mchbSubmesh, cx, baseY, cz, scale float64, segs int, rng *mchbRNG) {
	w := scale * 0.72
	h := scale * 0.88
	d := scale * 1.75
	footH := h * 0.08

	// Small rubber/wood clock feet grounded at baseY.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			frame.AddBox(cx+sx*w*0.36, baseY+footH*0.5, cz+sz*d*0.38, w*0.18, footH, d*0.12)
		}
	}

	// Beveled clock casing.
	bodyY0 := baseY + footH
	bodyY1 := baseY + h
	frame.AddFrustumBox(cx, bodyY0, bodyY1, cz, w, d, w*0.92, d*0.96)

	// Twin circular clock dials on the -X face (facing the board).
	dialR := h * 0.31
	dialFaceX := cx - w*0.485
	dialY := bodyY0 + (bodyY1-bodyY0)*0.52
	dialSegs := mchbClampInt(segs, 10, 24)
	for i, sz := range []float64{-d * 0.25, d * 0.25} {
		// Dark bezel ring & light dial face (thin boxes/octagons oriented on -X face).
		mchbAddHorizontalDiskX(darkPc, dialFaceX-w*0.02, dialY, cz+sz, dialR*1.10, w*0.035, dialSegs)
		mchbAddHorizontalDiskX(lightPc, dialFaceX-w*0.032, dialY, cz+sz, dialR*0.94, w*0.02, dialSegs)
		// Clock hands.
		handAng := 0.6 + float64(i)*1.3 + rng.Float64()*0.8
		handLen := dialR * 0.68
		darkPc.AddBox(dialFaceX-w*0.048, dialY+math.Cos(handAng)*handLen*0.35, cz+sz+math.Sin(handAng)*handLen*0.35, w*0.015, handLen*0.12, handLen*0.70)
		darkPc.AddBox(dialFaceX-w*0.050, dialY+dialR*0.22, cz+sz, w*0.015, dialR*0.50, dialR*0.09)
	}

	// Twin rocker plunger buttons on top of the clock (one pressed lower than the other).
	for i, sz := range []float64{-d * 0.22, d * 0.22} {
		btnH := h * 0.14
		if i == 1 {
			btnH = h * 0.07
		}
		darkPc.AddCylinder(cx, bodyY1, bodyY1+btnH, cz+sz, w*0.16, w*0.14, mchbClampInt(segs/2, 8, 16))
	}
}

// ============================================================================
// Chess Piece Sculptors (All 32 Pieces)
// ============================================================================

type mchbPieceKind int

const (
	mchbPawn mchbPieceKind = iota
	mchbRook
	mchbKnight
	mchbBishop
	mchbQueen
	mchbKing
)

func mchbPlaceStandardPieces(cfg mchbNormalizedOpts, rng *mchbRNG, lightPc, darkPc *mchbSubmesh, boardY, sqSize float64, style string) {
	backRank := [8]mchbPieceKind{
		mchbRook, mchbKnight, mchbBishop, mchbQueen, mchbKing, mchbBishop, mchbKnight, mchbRook,
	}
	half := sqSize * 4.0
	pieceUnit := sqSize * cfg.pieceScale
	jitterPos := sqSize * 0.025

	place := func(sm *mchbSubmesh, row, col int, kind mchbPieceKind, facingYaw float64) {
		cx := -half + (float64(col)+0.5)*sqSize + (rng.Float64()-0.5)*2.0*jitterPos
		cz := -half + (float64(row)+0.5)*sqSize + (rng.Float64()-0.5)*2.0*jitterPos
		yaw := facingYaw + (rng.Float64()-0.5)*0.16
		if style == "medieval" {
			mchbAddMedievalPiece(sm, cx, boardY, cz, pieceUnit, kind, yaw, cfg.segments)
		} else {
			mchbAddStauntonPiece(sm, cx, boardY, cz, pieceUnit, kind, yaw, cfg.segments, style == "marble")
		}
	}

	// White pieces on rows 0 (back rank) and 1 (pawns), facing +Z (yaw=0).
	for col := 0; col < 8; col++ {
		place(lightPc, 0, col, backRank[col], 0)
		place(lightPc, 1, col, mchbPawn, 0)
	}
	// Black pieces on rows 7 (back rank) and 6 (pawns), facing -Z (yaw=Pi).
	for col := 0; col < 8; col++ {
		place(darkPc, 7, col, backRank[col], math.Pi)
		place(darkPc, 6, col, mchbPawn, math.Pi)
	}
}

func mchbAddStauntonPiece(sm *mchbSubmesh, cx, baseY, cz, sq float64, kind mchbPieceKind, yaw float64, segs int, heavyMarble bool) {
	baseBoost := 1.0
	if heavyMarble {
		baseBoost = 1.08
	}
	rBase := sq * 0.34 * baseBoost

	switch kind {
	case mchbPawn:
		h := sq * 0.92
		r := rBase * 0.88
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.09 * h, r: r * 1.00},
			{y: 0.16 * h, r: r * 0.82},
			{y: 0.24 * h, r: r * 0.62},
			{y: 0.50 * h, r: r * 0.38},
			{y: 0.60 * h, r: r * 0.56},
			{y: 0.66 * h, r: r * 0.34},
			{y: 0.78 * h, r: r * 0.50},
			{y: 0.90 * h, r: r * 0.44},
			{y: 0.98 * h, r: r * 0.20},
			{y: 1.00 * h, r: 0.00},
		}, segs, true, false)

	case mchbRook:
		h := sq * 1.08
		r := rBase * 0.96
		parapetY := 0.84 * h
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.10 * h, r: r * 1.00},
			{y: 0.18 * h, r: r * 0.84},
			{y: 0.26 * h, r: r * 0.68},
			{y: 0.66 * h, r: r * 0.54},
			{y: 0.73 * h, r: r * 0.76},
			{y: parapetY, r: r * 0.76},
		}, segs, true, true)
		// 6 crenellated battlements around the rook crown.
		merlonCount := 6
		merlonH := h - parapetY
		merlonR := r * 0.62
		merlonW := r * 0.34
		merlonD := r * 0.24
		for i := 0; i < merlonCount; i++ {
			a := yaw + float64(i)*(2*math.Pi/float64(merlonCount))
			mx := cx + math.Cos(a)*merlonR
			mz := cz + math.Sin(a)*merlonR
			sm.AddRotatedBox(mx, baseY+parapetY+merlonH*0.5, mz, merlonD, merlonH, merlonW, -a)
		}

	case mchbKnight:
		h := sq * 1.20
		r := rBase * 0.96
		collarY := 0.36 * h
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.09 * h, r: r * 1.00},
			{y: 0.17 * h, r: r * 0.84},
			{y: 0.25 * h, r: r * 0.66},
			{y: 0.31 * h, r: r * 0.74},
			{y: collarY, r: r * 0.56},
		}, segs, true, true)

		// Sculpted horse neck, arched mane, forward muzzle, and twin pointed ears.
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		rotXZ := func(lx, lz float64) (float64, float64) {
			return cx + lx*ca + lz*sa, cz - lx*sa + lz*ca
		}
		// Lower chest & neck column.
		nx, nz := rotXZ(0, -r*0.04)
		sm.AddRotatedBox(nx, baseY+0.56*h, nz, r*0.76, 0.42*h, r*0.86, yaw)
		// Arched upper neck & mane ridge.
		mx, mz := rotXZ(0, -r*0.24)
		sm.AddRotatedBox(mx, baseY+0.72*h, mz, r*0.44, 0.38*h, r*0.56, yaw)
		// Forward-projecting horse head & snout.
		hx, hz := rotXZ(0, r*0.28)
		sm.AddRotatedBox(hx, baseY+0.79*h, hz, r*0.56, 0.24*h, r*0.88, yaw)
		// Tapered muzzle tip.
		tx, tz := rotXZ(0, r*0.64)
		sm.AddRotatedBox(tx, baseY+0.73*h, tz, r*0.40, 0.16*h, r*0.36, yaw)
		// Twin pointed ears on top of the crown.
		for _, sx := range []float64{-1, 1} {
			ex, ez := rotXZ(sx*r*0.20, -r*0.06)
			sm.AddRotatedBox(ex, baseY+0.95*h, ez, r*0.16, 0.12*h, r*0.20, yaw)
		}

	case mchbBishop:
		h := sq * 1.34
		r := rBase * 0.96
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.08 * h, r: r * 1.00},
			{y: 0.15 * h, r: r * 0.82},
			{y: 0.23 * h, r: r * 0.58},
			{y: 0.52 * h, r: r * 0.38},
			{y: 0.58 * h, r: r * 0.62},
			{y: 0.63 * h, r: r * 0.38},
			{y: 0.74 * h, r: r * 0.54},
			{y: 0.84 * h, r: r * 0.42},
			{y: 0.91 * h, r: r * 0.18},
			{y: 0.95 * h, r: r * 0.22},
			{y: 1.00 * h, r: 0.00},
		}, segs, true, false)

	case mchbQueen:
		h := sq * 1.54
		r := rBase * 1.02
		crownY := 0.84 * h
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.08 * h, r: r * 1.00},
			{y: 0.14 * h, r: r * 0.84},
			{y: 0.22 * h, r: r * 0.60},
			{y: 0.56 * h, r: r * 0.38},
			{y: 0.62 * h, r: r * 0.68},
			{y: 0.67 * h, r: r * 0.46},
			{y: 0.76 * h, r: r * 0.56},
			{y: crownY, r: r * 0.72},
		}, segs, true, true)
		// Coronet crown points around the top rim.
		ptCount := 8
		ptH := 0.09 * h
		for i := 0; i < ptCount; i++ {
			a := yaw + float64(i)*(2*math.Pi/float64(ptCount))
			px := cx + math.Cos(a)*r*0.60
			pz := cz + math.Sin(a)*r*0.60
			sm.AddCylinder(px, baseY+crownY, baseY+crownY+ptH, pz, r*0.11, r*0.03, 6)
		}
		// Central domed finial orb reaching h.
		sm.AddEllipsoid(cx, baseY+crownY+0.08*h, cz, r*0.32, 0.08*h, r*0.32, mchbClampInt(segs/2, 8, 16), 6)

	case mchbKing:
		h := sq * 1.72
		r := rBase * 1.06
		domeY := 0.84 * h
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 1.00},
			{y: 0.07 * h, r: r * 1.00},
			{y: 0.14 * h, r: r * 0.84},
			{y: 0.21 * h, r: r * 0.62},
			{y: 0.54 * h, r: r * 0.40},
			{y: 0.60 * h, r: r * 0.72},
			{y: 0.65 * h, r: r * 0.48},
			{y: 0.75 * h, r: r * 0.64},
			{y: domeY, r: r * 0.54},
			{y: 0.87 * h, r: r * 0.22},
		}, segs, true, true)
		// Imperial cross finial on top of the king's crown.
		crossH := h - domeY
		barW := r * 0.20
		sm.AddRotatedBox(cx, baseY+domeY+crossH*0.50, cz, barW, crossH, barW, yaw)
		sm.AddRotatedBox(cx, baseY+domeY+crossH*0.64, cz, r*0.64, barW*0.95, barW*0.95, yaw)
	}
}

func mchbAddMedievalPiece(sm *mchbSubmesh, cx, baseY, cz, sq float64, kind mchbPieceKind, yaw float64, segs int) {
	// Chunky Viking Lewis-style carved bone/slate silhouettes with faceted 8-sided bases.
	facetSegs := mchbClampInt(segs/2, 8, 12)
	rBase := sq * 0.36

	switch kind {
	case mchbPawn:
		h := sq * 0.84
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: rBase * 0.92},
			{y: 0.16 * h, r: rBase * 0.88},
			{y: 0.58 * h, r: rBase * 0.62},
			{y: 0.82 * h, r: rBase * 0.70},
			{y: 1.00 * h, r: rBase * 0.34},
		}, facetSegs, true, true)

	case mchbRook:
		h := sq * 1.04
		parapetY := 0.80 * h
		sm.AddFrustumBox(cx, baseY, baseY+parapetY, cz, rBase*1.72, rBase*1.72, rBase*1.46, rBase*1.46)
		// 4 chunky corner battlements.
		off := rBase * 0.50
		bSz := rBase * 0.46
		bH := h - parapetY
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				sm.AddBox(cx+sx*off, baseY+parapetY+bH*0.5, cz+sz*off, bSz, bH, bSz)
			}
		}

	case mchbKnight:
		h := sq * 1.16
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: rBase * 0.98},
			{y: 0.24 * h, r: rBase * 0.90},
			{y: 0.42 * h, r: rBase * 0.74},
		}, facetSegs, true, true)
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		rotXZ := func(lx, lz float64) (float64, float64) {
			return cx + lx*ca + lz*sa, cz - lx*sa + lz*ca
		}
		nx, nz := rotXZ(0, 0)
		sm.AddRotatedBox(nx, baseY+0.64*h, nz, rBase*1.12, 0.48*h, rBase*1.08, yaw)
		hx, hz := rotXZ(0, rBase*0.36)
		sm.AddRotatedBox(hx, baseY+0.84*h, hz, rBase*0.80, 0.28*h, rBase*0.95, yaw)

	case mchbBishop:
		h := sq * 1.28
		sm.AddLathe(cx, baseY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: rBase * 0.98},
			{y: 0.20 * h, r: rBase * 0.92},
			{y: 0.62 * h, r: rBase * 0.76},
			{y: 0.84 * h, r: rBase * 0.62},
			{y: 1.00 * h, r: rBase * 0.16},
		}, facetSegs, true, true)

	case mchbQueen:
		h := sq * 1.42
		sm.AddFrustumBox(cx, baseY, baseY+0.68*h, cz, rBase*1.82, rBase*1.82, rBase*1.52, rBase*1.52)
		sm.AddCylinder(cx, baseY+0.68*h, baseY+0.90*h, cz, rBase*0.66, rBase*0.72, facetSegs)
		sm.AddEllipsoid(cx, baseY+0.93*h, cz, rBase*0.42, 0.07*h, rBase*0.42, 8, 6)

	case mchbKing:
		h := sq * 1.58
		sm.AddFrustumBox(cx, baseY, baseY+0.68*h, cz, rBase*1.90, rBase*1.90, rBase*1.60, rBase*1.60)
		sm.AddCylinder(cx, baseY+0.68*h, baseY+0.86*h, cz, rBase*0.72, rBase*0.78, facetSegs)
		// Bold carved cross crown.
		crossH := 0.14 * h
		sm.AddRotatedBox(cx, baseY+0.86*h+crossH*0.5, cz, rBase*0.30, crossH, rBase*0.30, yaw)
		sm.AddRotatedBox(cx, baseY+0.86*h+crossH*0.6, cz, rBase*0.86, rBase*0.26, rBase*0.28, yaw)
	}
}

func mchbAddHoloPiece(sm *mchbSubmesh, cx, baseY, cz, sq float64, kind mchbPieceKind, yaw float64, segs int) {
	// Hovering holographic projector ring base + stylized sci-fi Dejarik creature/unit silhouette.
	holoSegs := mchbClampInt(segs/2, 8, 16)
	r := sq * 0.34
	hoverY := baseY + sq*0.06
	sm.AddCylinder(cx, baseY, hoverY, cz, r*0.92, r*0.74, holoSegs)

	switch kind {
	case mchbPawn:
		h := sq * 0.90
		sm.AddLathe(cx, hoverY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 0.72},
			{y: 0.35 * h, r: r * 0.42},
			{y: 0.70 * h, r: r * 0.64},
			{y: 1.00 * h, r: 0.00},
		}, holoSegs, true, false)

	case mchbRook:
		h := sq * 1.12
		sm.AddCylinder(cx, hoverY, hoverY+h*0.82, cz, r*0.72, r*0.58, 6)
		for i := 0; i < 3; i++ {
			a := yaw + float64(i)*(2*math.Pi/3.0)
			sm.AddRotatedBox(cx+math.Cos(a)*r*0.56, hoverY+h*0.86, cz+math.Sin(a)*r*0.56, r*0.26, h*0.28, r*0.30, -a)
		}

	case mchbKnight:
		h := sq * 1.24
		sm.AddRotatedBox(cx, hoverY+h*0.42, cz, r*0.80, h*0.84, r*0.70, yaw)
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		sm.AddRotatedBox(cx+sa*r*0.45, hoverY+h*0.82, cz+ca*r*0.45, r*0.64, h*0.28, r*0.86, yaw)

	case mchbBishop:
		h := sq * 1.32
		sm.AddLathe(cx, hoverY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 0.78},
			{y: 0.45 * h, r: r * 0.34},
			{y: 0.72 * h, r: r * 0.68},
			{y: 1.00 * h, r: 0.00},
		}, holoSegs, true, false)

	case mchbQueen:
		h := sq * 1.50
		sm.AddLathe(cx, hoverY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 0.84},
			{y: 0.50 * h, r: r * 0.36},
			{y: 0.76 * h, r: r * 0.76},
			{y: 0.90 * h, r: r * 0.40},
		}, holoSegs, true, true)
		sm.AddEllipsoid(cx, hoverY+h*0.94, cz, r*0.36, h*0.09, r*0.36, 8, 6)

	case mchbKing:
		h := sq * 1.66
		sm.AddLathe(cx, hoverY, cz, []mchbProfilePt{
			{y: 0.00 * h, r: r * 0.88},
			{y: 0.48 * h, r: r * 0.40},
			{y: 0.76 * h, r: r * 0.82},
			{y: 0.88 * h, r: r * 0.36},
		}, holoSegs, true, true)
		sm.AddRotatedBox(cx, hoverY+h*0.92, cz, r*0.22, h*0.18, r*0.22, yaw)
		sm.AddRotatedBox(cx, hoverY+h*0.94, cz, r*0.76, r*0.18, r*0.18, yaw)
	}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type mchbProfilePt struct {
	y float64
	r float64
}

type mchbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mchbSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mchbNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mchbSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, u0, v0, u1, v1, u2, v2 float64) {
	nx, ny, nz := mchbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	i0 := s.AddVertex(ax, ay, az, nx, ny, nz, u0, v0)
	i1 := s.AddVertex(bx, by, bz, nx, ny, nz, u1, v1)
	i2 := s.AddVertex(cx, cy, cz, nx, ny, nz, u2, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mchbSubmesh) AddFlatQuad(ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64) {
	nx, ny, nz := mchbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	i0 := s.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	i1 := s.AddVertex(bx, by, bz, nx, ny, nz, 1, 0)
	i2 := s.AddVertex(cx, cy, cz, nx, ny, nz, 1, 1)
	i3 := s.AddVertex(dx, dy, dz, nx, ny, nz, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mchbSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z
	s.AddFlatQuad(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1)
	// -Z
	s.AddFlatQuad(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0)
	// +X
	s.AddFlatQuad(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1)
	// -X
	s.AddFlatQuad(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0)
	// +Y
	s.AddFlatQuad(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0)
	// -Y
	s.AddFlatQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1)
}

func (s *mchbSubmesh) AddRotatedBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*ca + lz*sa, cy + ly, cz - lx*sa + lz*ca
	}
	v000x, v000y, v000z := pt(-hx, -hy, -hz)
	v100x, v100y, v100z := pt(hx, -hy, -hz)
	v110x, v110y, v110z := pt(hx, hy, -hz)
	v010x, v010y, v010z := pt(-hx, hy, -hz)
	v001x, v001y, v001z := pt(-hx, -hy, hz)
	v101x, v101y, v101z := pt(hx, -hy, hz)
	v111x, v111y, v111z := pt(hx, hy, hz)
	v011x, v011y, v011z := pt(-hx, hy, hz)

	// +Z
	s.AddFlatQuad(v001x, v001y, v001z, v101x, v101y, v101z, v111x, v111y, v111z, v011x, v011y, v011z)
	// -Z
	s.AddFlatQuad(v100x, v100y, v100z, v000x, v000y, v000z, v010x, v010y, v010z, v110x, v110y, v110z)
	// +X
	s.AddFlatQuad(v101x, v101y, v101z, v100x, v100y, v100z, v110x, v110y, v110z, v111x, v111y, v111z)
	// -X
	s.AddFlatQuad(v000x, v000y, v000z, v001x, v001y, v001z, v011x, v011y, v011z, v010x, v010y, v010z)
	// +Y
	s.AddFlatQuad(v011x, v011y, v011z, v111x, v111y, v111z, v110x, v110y, v110z, v010x, v010y, v010z)
	// -Y
	s.AddFlatQuad(v000x, v000y, v000z, v100x, v100y, v100z, v101x, v101y, v101z, v001x, v001y, v001z)
}

func (s *mchbSubmesh) AddFrustumBox(cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	// +Z
	s.AddFlatQuad(cx-hx0, y0, cz+hz0, cx+hx0, y0, cz+hz0, cx+hx1, y1, cz+hz1, cx-hx1, y1, cz+hz1)
	// -Z
	s.AddFlatQuad(cx+hx0, y0, cz-hz0, cx-hx0, y0, cz-hz0, cx-hx1, y1, cz-hz1, cx+hx1, y1, cz-hz1)
	// +X
	s.AddFlatQuad(cx+hx0, y0, cz+hz0, cx+hx0, y0, cz-hz0, cx+hx1, y1, cz-hz1, cx+hx1, y1, cz+hz1)
	// -X
	s.AddFlatQuad(cx-hx0, y0, cz-hz0, cx-hx0, y0, cz+hz0, cx-hx1, y1, cz+hz1, cx-hx1, y1, cz-hz1)
	// +Y
	s.AddFlatQuad(cx-hx1, y1, cz+hz1, cx+hx1, y1, cz+hz1, cx+hx1, y1, cz-hz1, cx-hx1, y1, cz-hz1)
	// -Y
	s.AddFlatQuad(cx-hx0, y0, cz-hz0, cx+hx0, y0, cz-hz0, cx+hx0, y0, cz+hz0, cx-hx0, y0, cz+hz0)
}

func (s *mchbSubmesh) AddCylinder(cx, y0, y1, cz, r0, r1 float64, segs int) {
	s.AddLathe(cx, 0, cz, []mchbProfilePt{{y: y0, r: r0}, {y: y1, r: r1}}, segs, true, true)
}

func (s *mchbSubmesh) AddLathe(cx, baseY, cz float64, profile []mchbProfilePt, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Compute cumulative arc length for clean V coordinates.
	vCoords := make([]float64, rings)
	totalLen := 0.0
	for i := 1; i < rings; i++ {
		dy := profile[i].y - profile[i-1].y
		dr := profile[i].r - profile[i-1].r
		totalLen += math.Hypot(dy, dr)
		vCoords[i] = totalLen
	}
	if totalLen > 1e-9 {
		for i := range vCoords {
			vCoords[i] /= totalLen
		}
	}

	// Compute smooth profile normals in (r, y) plane.
	nr := make([]float64, rings)
	ny := make([]float64, rings)
	for i := 0; i < rings; i++ {
		var dy, dr float64
		switch i {
		case 0:
			dy = profile[1].y - profile[0].y
			dr = profile[1].r - profile[0].r
		case rings - 1:
			dy = profile[rings-1].y - profile[rings-2].y
			dr = profile[rings-1].r - profile[rings-2].r
		default:
			dy = profile[i+1].y - profile[i-1].y
			dr = profile[i+1].r - profile[i-1].r
		}
		l := math.Hypot(dy, dr)
		if l <= 1e-12 {
			nr[i], ny[i] = 1, 0
		} else {
			nr[i] = dy / l
			ny[i] = -dr / l
		}
	}

	cols := segs + 1
	baseIdx := uint32(len(s.positions))
	for i := 0; i < rings; i++ {
		py := baseY + profile[i].y
		pr := profile[i].r
		for j := 0; j < cols; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + ca*pr
			pz := cz + sa*pr
			nnx := ca * nr[i]
			nny := ny[i]
			nnz := sa * nr[i]
			if pr <= 1e-9 && i == rings-1 {
				nnx, nny, nnz = 0, 1, 0
			} else if pr <= 1e-9 && i == 0 {
				nnx, nny, nnz = 0, -1, 0
			}
			s.AddVertex(px, py, pz, nnx, nny, nnz, u, vCoords[i])
		}
	}

	for i := 0; i < rings-1; i++ {
		for j := 0; j < segs; j++ {
			a := baseIdx + uint32(i*cols+j)
			b := baseIdx + uint32(i*cols+j+1)
			c := baseIdx + uint32((i+1)*cols+j+1)
			d := baseIdx + uint32((i+1)*cols+j)
			// Outward CCW winding around +Y axis (angle increases from +X toward +Z).
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}

	if capBottom && profile[0].r > 1e-7 {
		py := baseY + profile[0].y
		pr := profile[0].r
		center := s.AddVertex(cx, py, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.AddVertex(cx+ca*pr, py, cz+sa*pr, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			s.indices = append(s.indices, center, ringStart+uint32(j), ringStart+uint32(next))
		}
	}

	if capTop && profile[rings-1].r > 1e-7 {
		py := baseY + profile[rings-1].y
		pr := profile[rings-1].r
		center := s.AddVertex(cx, py, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.AddVertex(cx+ca*pr, py, cz+sa*pr, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			s.indices = append(s.indices, center, ringStart+uint32(next), ringStart+uint32(j))
		}
	}
}

func (s *mchbSubmesh) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
	}
	cols := segs + 1
	baseIdx := uint32(len(s.positions))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j < cols; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			s.AddVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := baseIdx + uint32(i*cols+j)
			b := baseIdx + uint32(i*cols+j+1)
			c := baseIdx + uint32((i+1)*cols+j+1)
			d := baseIdx + uint32((i+1)*cols+j)
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

func (s *mchbSubmesh) addSectorRing(cx, y0, y1, cz, rInner, rOuter, a0, a1 float64, arcSegs int) {
	if arcSegs < 1 {
		arcSegs = 1
	}
	for i := 0; i < arcSegs; i++ {
		t0 := float64(i) / float64(arcSegs)
		t1 := float64(i+1) / float64(arcSegs)
		ang0 := a0 + (a1-a0)*t0
		ang1 := a0 + (a1-a0)*t1
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		in0x, in0z := cx+c0*rInner, cz+s0*rInner
		in1x, in1z := cx+c1*rInner, cz+s1*rInner
		out0x, out0z := cx+c0*rOuter, cz+s0*rOuter
		out1x, out1z := cx+c1*rOuter, cz+s1*rOuter

		// Top face (+Y)
		s.AddFlatQuad(in0x, y1, in0z, out0x, y1, out0z, out1x, y1, out1z, in1x, y1, in1z)
		// Bottom face (-Y)
		s.AddFlatQuad(in0x, y0, in0z, in1x, y0, in1z, out1x, y0, out1z, out0x, y0, out0z)
		// Outer arc wall
		s.AddFlatQuad(out0x, y0, out0z, out1x, y0, out1z, out1x, y1, out1z, out0x, y1, out0z)
		// Inner arc wall
		s.AddFlatQuad(in1x, y0, in1z, in0x, y0, in0z, in0x, y1, in0z, in1x, y1, in1z)
	}
	// Start and end radial end-caps.
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	s.AddFlatQuad(cx+c0*rInner, y0, cz+s0*rInner, cx+c0*rOuter, y0, cz+s0*rOuter, cx+c0*rOuter, y1, cz+s0*rOuter, cx+c0*rInner, y1, cz+s0*rInner)
	s.AddFlatQuad(cx+c1*rOuter, y0, cz+s1*rOuter, cx+c1*rInner, y0, cz+s1*rInner, cx+c1*rInner, y1, cz+s1*rInner, cx+c1*rOuter, y1, cz+s1*rOuter)
}

func mchbAddHorizontalDiskX(s *mchbSubmesh, cx, cy, cz, radius, thickness float64, segs int) {
	x0 := cx - thickness*0.5
	x1 := cx + thickness*0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		y0a, z0a := cy+math.Cos(a0)*radius, cz+math.Sin(a0)*radius
		y1a, z1a := cy+math.Cos(a1)*radius, cz+math.Sin(a1)*radius
		// -X face
		s.AddFlatTri(x0, cy, cz, x0, y1a, z1a, x0, y0a, z0a, 0.5, 0.5, 1, 0, 0, 0)
		// +X face
		s.AddFlatTri(x1, cy, cz, x1, y0a, z0a, x1, y1a, z1a, 0.5, 0.5, 0, 0, 1, 0)
		// Rim
		s.AddFlatQuad(x0, y0a, z0a, x0, y1a, z1a, x1, y1a, z1a, x1, y0a, z0a)
	}
}

// ============================================================================
// Math, RNG, Color & Atomic File Utilities
// ============================================================================

func mchbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mchbNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mchbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchbClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mchbRNG struct {
	state uint64
}

func mchbNewRNG(seed int64) *mchbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchbRNG{state: s}
}

func (r *mchbRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchbRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mchbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchbCleanZero(v[0]), mchbCleanZero(v[1]), mchbCleanZero(v[2])}
}

func mchbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchbParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mchbSRGBToLinear(float64(r) / 255.0),
		mchbSRGBToLinear(float64(g) / 255.0),
		mchbSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mchbSRGBToLinear(c float64) float64 {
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

func mchbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshchessboard-*.tmp")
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
