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
	msgnDefaultStyle      = "waypost"
	msgnDefaultBoards     = 3
	msgnMinBoards         = 1
	msgnMaxBoards         = 6
	msgnDefaultPostColor  = "#5a422e"
	msgnDefaultPanelColor = "#c4a47c"
	msgnDefaultSeed       = int64(1)

	msgnWaypostHeight     = 2.4
	msgnTavernHeight      = 2.4
	msgnNoticeboardHeight = 2.2
	msgnRoadsignHeight    = 2.4
	msgnBillboardHeight   = 4.5
)

// MeshSignOptions configures BuildMeshSign and WriteMeshSignGLB.
type MeshSignOptions struct {
	Style      string
	Height     float64
	Boards     int
	PostColor  string
	PanelColor string
	Seed       int64
}

// DefaultMeshSignOptions returns the default procedural game sign options.
func DefaultMeshSignOptions() MeshSignOptions {
	return MeshSignOptions{
		Style:      msgnDefaultStyle,
		Height:     0,
		Boards:     msgnDefaultBoards,
		PostColor:  msgnDefaultPostColor,
		PanelColor: msgnDefaultPanelColor,
		Seed:       msgnDefaultSeed,
	}
}

// MeshSignReport summarizes a BuildMeshSign or WriteMeshSignGLB run.
type MeshSignReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Boards    int        `json:"boards"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msgnNormalizedOpts struct {
	style      string
	height     float64
	boards     int
	postColor  [3]float64
	panelColor [3]float64
	seed       int64
}

func msgnDefaultHeightForStyle(style string) float64 {
	switch style {
	case "noticeboard":
		return msgnNoticeboardHeight
	case "billboard":
		return msgnBillboardHeight
	default:
		return msgnWaypostHeight
	}
}

func msgnNormalizeOptions(opts MeshSignOptions) (msgnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msgnDefaultStyle
	}
	switch style {
	case "waypost", "tavern", "noticeboard", "roadsign", "billboard":
	default:
		return msgnNormalizedOpts{}, fmt.Errorf("gen mesh sign: unsupported style %q (want waypost, tavern, noticeboard, roadsign, or billboard)", opts.Style)
	}

	if !msgnIsFinite(opts.Height) || opts.Height < 0 {
		return msgnNormalizedOpts{}, fmt.Errorf("gen mesh sign: height must be finite and >= 0, got %v", opts.Height)
	}
	height := opts.Height
	if height == 0 {
		height = msgnDefaultHeightForStyle(style)
	}

	boards := opts.Boards
	if boards == 0 {
		boards = msgnDefaultBoards
	}
	if boards < msgnMinBoards || boards > msgnMaxBoards {
		return msgnNormalizedOpts{}, fmt.Errorf("gen mesh sign: boards must be in [%d, %d], got %d", msgnMinBoards, msgnMaxBoards, opts.Boards)
	}

	postHex := strings.TrimSpace(opts.PostColor)
	if postHex == "" {
		postHex = msgnDefaultPostColor
	}
	postColor, err := msgnParseHexRGBLinear(postHex)
	if err != nil {
		return msgnNormalizedOpts{}, diag.Usagef("-post-color: %v", err)
	}

	panelHex := strings.TrimSpace(opts.PanelColor)
	if panelHex == "" {
		panelHex = msgnDefaultPanelColor
	}
	panelColor, err := msgnParseHexRGBLinear(panelHex)
	if err != nil {
		return msgnNormalizedOpts{}, diag.Usagef("-panel-color: %v", err)
	}

	return msgnNormalizedOpts{
		style:      style,
		height:     height,
		boards:     boards,
		postColor:  postColor,
		panelColor: panelColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshSign constructs a grounded, two-submesh procedural game signage prop
// with dedicated [0, 1] x [0, 1] UVs on the sign_panel face.
func BuildMeshSign(opts MeshSignOptions) (*scenemodel.Built, MeshSignReport, error) {
	cfg, err := msgnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSignReport{}, err
	}

	postB := &msgnBuilder{}
	panelB := &msgnBuilder{}
	rng := msgnNewRNG(cfg.seed)

	reportBoards := 1
	switch cfg.style {
	case "waypost":
		msgnBuildWaypost(postB, panelB, cfg, rng)
		reportBoards = cfg.boards
	case "tavern":
		msgnBuildTavern(postB, panelB, cfg, rng)
	case "noticeboard":
		msgnBuildNoticeboard(postB, panelB, cfg, rng)
	case "roadsign":
		msgnBuildRoadsign(postB, panelB, cfg, rng)
	case "billboard":
		msgnBuildBillboard(postB, panelB, cfg, rng)
	}

	// Ground exactly at Y = 0 and scale uniformly so BoundsMax[1] == cfg.height.
	msgnGroundAndScale(postB, panelB, cfg.height)

	postMesh := postB.ToMesh()
	panelMesh := panelB.ToMesh()

	bMin, bMax := msgnComputeCombinedBounds(postMesh.Positions, panelMesh.Positions)

	postMat, panelMat := msgnMaterials(cfg)

	postPart := scenemodel.Part{
		Mesh:       postMesh,
		MeshID:     0,
		MaterialID: 0,
		Material:   postMat,
	}
	panelPart := scenemodel.Part{
		Mesh:       panelMesh,
		MeshID:     1,
		MaterialID: 1,
		Material:   panelMat,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sign")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSignReport{}, fmt.Errorf("gen mesh sign: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sign": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sign",
			Parts:  []scenemodel.Part{postPart, panelPart},
		}},
		Meshes:    2,
		Materials: 2,
	}

	totalVerts := len(postMesh.Positions) + len(panelMesh.Positions)
	totalTris := (len(postMesh.Indices) + len(panelMesh.Indices)) / 3

	rep := MeshSignReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Boards:    reportBoards,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: 2,
		BoundsMin: msgnCleanVec3(bMin),
		BoundsMax: msgnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSignGLB generates a procedural game sign GLB and writes it atomically to outPath.
func WriteMeshSignGLB(outPath string, opts MeshSignOptions) (MeshSignReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSignReport{}, errors.New("gen mesh sign: output path is required")
	}

	built, rep, err := BuildMeshSign(opts)
	if err != nil {
		return MeshSignReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSignReport{}, fmt.Errorf("gen mesh sign: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSignReport{}, fmt.Errorf("gen mesh sign: mkdir: %w", err)
	}
	if err := msgnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSignReport{}, fmt.Errorf("gen mesh sign: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msgnMaterials(cfg msgnNormalizedOpts) (scenemodel.Material, scenemodel.Material) {
	postBase := math3d.Vec4{
		X: float32(cfg.postColor[0]),
		Y: float32(cfg.postColor[1]),
		Z: float32(cfg.postColor[2]),
		W: 1.0,
	}
	panelBase := math3d.Vec4{
		X: float32(cfg.panelColor[0]),
		Y: float32(cfg.panelColor[1]),
		Z: float32(cfg.panelColor[2]),
		W: 1.0,
	}

	postMat := scenemodel.Material{
		Name:      "sign_post",
		BaseColor: postBase,
		Roughness: 0.80,
		Metallic:  0.05,
	}
	panelMat := scenemodel.Material{
		Name:      "sign_panel",
		BaseColor: panelBase,
		Roughness: 0.72,
		Metallic:  0.0,
	}

	switch cfg.style {
	case "roadsign":
		postMat.Metallic = 0.80
		postMat.Roughness = 0.32
		panelMat.Metallic = 0.25
		panelMat.Roughness = 0.35
	case "billboard":
		postMat.Metallic = 0.78
		postMat.Roughness = 0.38
		panelMat.Metallic = 0.05
		panelMat.Roughness = 0.25
		panelMat.Emissive = math3d.Vec3{
			X: float32(cfg.panelColor[0] * 0.45),
			Y: float32(cfg.panelColor[1] * 0.45),
			Z: float32(cfg.panelColor[2] * 0.45),
		}
	}

	return postMat, panelMat
}

// --- Style builders ---

// msgnBuildWaypost builds a wooden crossroads signpost with pointed directional arrow boards.
func msgnBuildWaypost(postB, panelB *msgnBuilder, cfg msgnNormalizedOpts, rng *msgnRNG) {
	h := cfg.height
	postW := 0.055 * h

	// Grounded stepped timber plinth.
	postB.AddBox(0, 0.04*h, 0, postW*1.9, 0.08*h, postW*1.9)
	postB.AddBox(0, 0.10*h, 0, postW*1.45, 0.04*h, postW*1.45)

	// Main vertical octagonal wooden post.
	postB.AddCylinder(0, 0.08*h, 0, postW*0.62, postW*0.54, 0.86*h, 8)

	// Pyramidal cap finial reaching h.
	postB.AddPyramid(0, 0.94*h, 0, postW*1.25, 0.06*h, postW*1.25)

	// Staggered directional arrow boards.
	yLow := 0.46 * h
	yHigh := 0.86 * h
	boardH := 0.082 * h
	if cfg.boards > 4 {
		boardH = 0.068 * h
	}
	boardLen := 0.36 * h
	tipLen := 0.085 * h
	thick := 0.018 * h

	for i := 0; i < cfg.boards; i++ {
		t := 0.5
		if cfg.boards > 1 {
			t = float64(i) / float64(cfg.boards-1)
		}
		y := yLow + t*(yHigh-yLow)
		pointRight := i%2 == 0

		// Spread yaw deterministically around the post so boards point in distinct directions.
		baseYaw := (float64(i)*1.15 - 0.55) + (rng.Float64()-0.5)*0.35
		tilt := (rng.Float64() - 0.5) * 0.07 // slight weathered tilt (~±2 deg)

		// Small wooden mounting collar around post at board height.
		postB.AddCylinder(0, y-boardH*0.22, 0, postW*0.72, postW*0.72, boardH*0.44, 8)

		msgnAddArrowBoard(postB, panelB, [3]float64{0, y, 0}, boardLen, boardH, thick, tipLen, baseYaw, tilt, pointRight)
	}
}

// msgnBuildTavern builds a stout post with a horizontal iron bracket arm, dual suspension rings, and hanging signboard.
func msgnBuildTavern(postB, panelB *msgnBuilder, cfg msgnNormalizedOpts, rng *msgnRNG) {
	h := cfg.height
	postW := 0.068 * h

	// Grounded timber base plinth.
	postB.AddBox(0, 0.045*h, 0, postW*1.85, 0.09*h, postW*1.85)
	// Stout square vertical post.
	postB.AddBox(0, 0.515*h, 0, postW, 0.85*h, postW)
	// Decorative cap reaching h.
	postB.AddBox(0, 0.955*h, 0, postW*1.35, 0.03*h, postW*1.35)
	postB.AddPyramid(0, 0.97*h, 0, postW*1.05, 0.03*h, postW*1.05)

	// Horizontal iron bracket arm + diagonal brace strut + end finial.
	armY := 0.88 * h
	armLen := 0.50 * h
	armR := 0.013 * h
	postB.addCylBetween([3]float64{0, armY, 0}, [3]float64{armLen, armY, 0}, armR, 8)
	postB.addCylBetween([3]float64{postW * 0.45, 0.66 * h, 0}, [3]float64{armLen * 0.55, armY, 0}, armR*0.85, 8)
	postB.AddBox(armLen+armR, armY, 0, armR*2.2, armR*2.2, armR*2.2)

	// Hanging signboard dimensions and subtle deterministic swing around X axis.
	boardW := 0.34 * h
	boardH := 0.28 * h
	boardThick := 0.022 * h
	boardCenterX := 0.28 * h
	boardTopY := 0.78 * h
	boardCenterY := boardTopY - boardH*0.5
	swing := (rng.Float64() - 0.5) * 0.05

	// Dual iron suspension rings connecting bracket arm to top of signboard.
	ringR := (armY - boardTopY) * 0.48
	ringTube := 0.006 * h
	for _, rx := range []float64{boardCenterX - boardW*0.30, boardCenterX + boardW*0.30} {
		msgnAddRing(postB, [3]float64{rx, (armY + boardTopY) * 0.5, 0}, ringR, ringTube, 10)
	}

	// Outer wooden frame of the hanging signboard (in sign_post).
	frameT := 0.020 * h
	frameD := boardThick * 1.15
	// Top and bottom frame rails.
	postB.AddRotatedBox([3]float64{boardCenterX, boardCenterY + boardH*0.5 - frameT*0.5, 0}, [3]float64{boardW, frameT, frameD}, 0, swing, 0)
	postB.AddRotatedBox([3]float64{boardCenterX, boardCenterY - boardH*0.5 + frameT*0.5, 0}, [3]float64{boardW, frameT, frameD}, 0, swing, 0)
	// Left and right frame stiles.
	postB.AddRotatedBox([3]float64{boardCenterX - boardW*0.5 + frameT*0.5, boardCenterY, 0}, [3]float64{frameT, boardH - 2*frameT, frameD}, 0, swing, 0)
	postB.AddRotatedBox([3]float64{boardCenterX + boardW*0.5 - frameT*0.5, boardCenterY, 0}, [3]float64{frameT, boardH - 2*frameT, frameD}, 0, swing, 0)

	// Inner signboard front and back faces (in sign_panel) with clean [0, 1]^2 UVs.
	innerW := boardW - 2*frameT
	innerH := boardH - 2*frameT
	msgnAddDoublePanel(panelB, [3]float64{boardCenterX, boardCenterY, 0}, innerW, innerH, boardThick*0.5, 0, swing, 0)
}

// msgnBuildNoticeboard builds a medieval quest/bounty board with twin upright timber posts and a pitched shingled rain roof.
func msgnBuildNoticeboard(postB, panelB *msgnBuilder, cfg msgnNormalizedOpts, _ *msgnRNG) {
	h := cfg.height
	spanX := 0.42 * h
	postW := 0.052 * h

	// Twin upright timber posts with grounded foot blocks.
	for _, sx := range []float64{-spanX, spanX} {
		postB.AddBox(sx, 0.035*h, 0, postW*1.65, 0.07*h, postW*1.65)
		postB.AddBox(sx, 0.44*h, 0, postW, 0.84*h, postW)
	}

	// Board frame rails between twin posts.
	boardBottomY := 0.36 * h
	boardTopY := 0.78 * h
	boardCenterY := (boardBottomY + boardTopY) * 0.5
	boardW := spanX*2 - postW
	boardH := boardTopY - boardBottomY
	boardThick := 0.026 * h
	railH := 0.034 * h

	postB.AddBox(0, boardBottomY-railH*0.5, 0, boardW+postW*0.4, railH, postW*0.85)
	postB.AddBox(0, boardTopY+railH*0.5, 0, boardW+postW*0.4, railH, postW*0.85)
	// Solid backing rim for the notice board.
	postB.AddBox(0, boardCenterY, 0, boardW, boardH, boardThick*0.7)

	// Clean front and back quest board panel faces with [0, 1]^2 UVs.
	msgnAddDoublePanel(panelB, [3]float64{0, boardCenterY, 0}, boardW*0.96, boardH*0.94, boardThick*0.5, 0, 0, 0)

	// Pitched overhang rain canopy roof from y = 0.84*h to h.
	roofW := spanX*2 + 0.24*h
	ridgeY := 0.985 * h
	eaveY := 0.845 * h
	eaveZ := 0.19 * h
	slopeLen := math.Hypot(eaveZ, ridgeY-eaveY)
	slopePitch := math.Atan2(ridgeY-eaveY, eaveZ)

	// Ridge beam.
	postB.AddBox(0, ridgeY, 0, roofW, 0.03*h, 0.036*h)

	// Stepped shingled roof planes (front and back slopes).
	shingleRows := 3
	for row := 0; row < shingleRows; row++ {
		t0 := (float64(row) + 0.5) / float64(shingleRows)
		segLen := slopeLen/float64(shingleRows) + 0.015*h
		cy := ridgeY - t0*(ridgeY-eaveY)
		cz := t0 * eaveZ
		// Front slope (+Z).
		postB.AddRotatedBox([3]float64{0, cy, cz}, [3]float64{roofW, 0.022 * h, segLen}, 0, slopePitch, 0)
		// Back slope (-Z).
		postB.AddRotatedBox([3]float64{0, cy, -cz}, [3]float64{roofW, 0.022 * h, segLen}, 0, -slopePitch, 0)
	}

	// Gable end triangles under the roof.
	for _, gx := range []float64{-spanX, spanX} {
		postB.AddBox(gx, (eaveY+ridgeY)*0.5-0.01*h, 0, postW*0.7, (ridgeY-eaveY)*0.65, eaveZ*0.85)
	}
}

// msgnBuildRoadsign builds a slender metallic cylindrical pole with a clean square, octagonal, or diamond front sign plate.
func msgnBuildRoadsign(postB, panelB *msgnBuilder, cfg msgnNormalizedOpts, _ *msgnRNG) {
	h := cfg.height
	poleR := 0.018 * h

	// Circular metallic base flange plate.
	postB.AddCylinder(0, 0, 0, poleR*3.4, poleR*3.1, 0.022*h, 12)
	// Slender metallic cylindrical pole.
	postB.AddCylinder(0, 0.022*h, 0, poleR, poleR*0.92, 0.88*h, 12)

	// Sign plate center and size near top of pole.
	plateSize := 0.28 * h
	plateCenterY := h - plateSize*0.5
	plateThick := 0.010 * h
	plateZ := poleR + plateThick*0.5 + 0.004*h

	// Mounting clamps behind the plate.
	postB.AddBox(0, plateCenterY+plateSize*0.24, poleR*0.5, poleR*2.4, poleR*1.4, poleR*1.6)
	postB.AddBox(0, plateCenterY-plateSize*0.24, poleR*0.5, poleR*2.4, poleR*1.4, poleR*1.6)

	// Deterministic shape selection from seed: 0 = square, 1 = octagon, 2 = diamond.
	shape := ((cfg.seed % 3) + 3) % 3
	switch shape {
	case 0:
		// Square metallic backing bezel + clean front [0, 1]^2 panel face.
		postB.AddBox(0, plateCenterY, plateZ-plateThick*0.3, plateSize*1.04, plateSize*1.04, plateThick)
		msgnAddPanelQuad(panelB,
			[3]float64{-plateSize * 0.5, plateCenterY - plateSize*0.5, plateZ + plateThick*0.25},
			[3]float64{plateSize * 0.5, plateCenterY - plateSize*0.5, plateZ + plateThick*0.25},
			[3]float64{plateSize * 0.5, plateCenterY + plateSize*0.5, plateZ + plateThick*0.25},
			[3]float64{-plateSize * 0.5, plateCenterY + plateSize*0.5, plateZ + plateThick*0.25},
		)
	case 1:
		// Octagonal stop-sign style backing + clean octagonal [0, 1]^2 panel face.
		r := plateSize * 0.5
		msgnAddOctagonPrism(postB, 0, plateCenterY, plateZ-plateThick*0.3, r*1.04, plateThick)
		msgnAddOctagonPanel(panelB, 0, plateCenterY, plateZ+plateThick*0.25, r)
	default:
		// Diamond warning-sign style backing + clean rotated [0, 1]^2 panel face.
		side := plateSize * 0.70710678
		postB.AddRotatedBox([3]float64{0, plateCenterY, plateZ - plateThick*0.3}, [3]float64{side * 1.04, side * 1.04, plateThick}, 0, 0, math.Pi*0.25)
		msgnAddRotatedPanel(panelB, [3]float64{0, plateCenterY, plateZ + plateThick*0.25}, side, side, 0, 0, math.Pi*0.25)
	}
}

// msgnBuildBillboard builds a heavy steel-framed urban/cyberpunk billboard with twin truss legs, wide emissive-ready screen, and top floodlight bar.
func msgnBuildBillboard(postB, panelB *msgnBuilder, cfg msgnNormalizedOpts, _ *msgnRNG) {
	h := cfg.height
	legX := 0.30 * h
	legDepth := 0.09 * h
	colR := 0.018 * h
	braceR := 0.009 * h
	frameBottomY := 0.52 * h
	frameTopY := 0.92 * h
	frameW := 1.08 * h
	frameH := frameTopY - frameBottomY
	frameDepth := 0.08 * h

	// Twin steel truss legs with grounded concrete/steel footings and X-bracing.
	for _, sx := range []float64{-legX, legX} {
		// Footing pad at Y = 0.
		postB.AddBox(sx, 0.025*h, 0, 0.14*h, 0.05*h, legDepth*1.8)

		// Front and back vertical steel columns per leg.
		postB.AddCylinder(sx, 0.05*h, legDepth*0.5, colR, colR, frameBottomY-0.02*h, 8)
		postB.AddCylinder(sx, 0.05*h, -legDepth*0.5, colR, colR, frameBottomY-0.02*h, 8)

		// Horizontal rungs and diagonal X-braces between front and back columns.
		bays := 4
		bayH := (frameBottomY - 0.06*h) / float64(bays)
		for b := 0; b < bays; b++ {
			y0 := 0.06*h + float64(b)*bayH
			y1 := y0 + bayH
			postB.addCylBetween([3]float64{sx, y0, legDepth * 0.5}, [3]float64{sx, y0, -legDepth * 0.5}, braceR, 6)
			postB.addCylBetween([3]float64{sx, y0, legDepth * 0.5}, [3]float64{sx, y1, -legDepth * 0.5}, braceR, 6)
			postB.addCylBetween([3]float64{sx, y0, -legDepth * 0.5}, [3]float64{sx, y1, legDepth * 0.5}, braceR, 6)
		}
	}

	// Horizontal steel cross-tie beam between twin legs.
	postB.AddBox(0, frameBottomY*0.55, 0, legX*2, 0.028*h, 0.028*h)

	// Wide steel display housing & outer bezel frame.
	frameCenterY := (frameBottomY + frameTopY) * 0.5
	trim := 0.026 * h
	// Back housing box.
	postB.AddBox(0, frameCenterY, -frameDepth*0.2, frameW, frameH, frameDepth*0.6)
	// Outer bezel rim (top, bottom, left, right).
	postB.AddBox(0, frameTopY-trim*0.5, frameDepth*0.25, frameW, trim, frameDepth*0.5)
	postB.AddBox(0, frameBottomY+trim*0.5, frameDepth*0.25, frameW, trim, frameDepth*0.5)
	postB.AddBox(-frameW*0.5+trim*0.5, frameCenterY, frameDepth*0.25, trim, frameH-2*trim, frameDepth*0.5)
	postB.AddBox(frameW*0.5-trim*0.5, frameCenterY, frameDepth*0.25, trim, frameH-2*trim, frameDepth*0.5)

	// Wide framed display screen face in sign_panel with dedicated [0, 1] x [0, 1] UVs.
	screenW := frameW - 2*trim
	screenH := frameH - 2*trim
	screenZ := frameDepth * 0.36
	msgnAddPanelQuad(panelB,
		[3]float64{-screenW * 0.5, frameCenterY - screenH*0.5, screenZ},
		[3]float64{screenW * 0.5, frameCenterY - screenH*0.5, screenZ},
		[3]float64{screenW * 0.5, frameCenterY + screenH*0.5, screenZ},
		[3]float64{-screenW * 0.5, frameCenterY + screenH*0.5, screenZ},
	)

	// Top floodlight bar and 3 overhanging lamp fixtures reaching h.
	lightBarY := 0.965 * h
	postB.AddBox(0, lightBarY, frameDepth*0.1, frameW*0.86, 0.018*h, 0.018*h)
	for _, lx := range []float64{-frameW * 0.32, 0, frameW * 0.32} {
		// Vertical riser from frame top to light bar.
		postB.AddCylinder(lx, frameTopY, frameDepth*0.1, 0.010*h, 0.010*h, lightBarY-frameTopY, 6)
		// Forward overhanging arm.
		armTipZ := frameDepth*0.5 + 0.14*h
		postB.addCylBetween([3]float64{lx, lightBarY, frameDepth * 0.1}, [3]float64{lx, lightBarY + 0.015*h, armTipZ}, 0.008*h, 6)
		// Angled floodlight hood reaching h.
		postB.AddRotatedBox([3]float64{lx, h - 0.018*h, armTipZ}, [3]float64{0.075 * h, 0.032 * h, 0.048 * h}, 0, 0.35, 0)
	}
}

// --- Geometry primitives & helpers ---

type msgnBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	indices   []uint32
}

func (b *msgnBuilder) AddVertex(p, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, p)
	b.normals = append(b.normals, n)
	b.uvs = append(b.uvs, uv)
	return idx
}

func (b *msgnBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	n := msgnFaceNormal(p0, p1, p2)
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *msgnBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := msgnFaceNormal(p0, p1, p2)
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	i3 := b.AddVertex(p3, n, uv3)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *msgnBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, 0, 0, 0)
}

func (b *msgnBuilder) AddRotatedBox(center, size [3]float64, yaw, pitch, roll float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	local := [8][3]float64{
		{-hx, -hy, hz},  // 0 front-bottom-left
		{hx, -hy, hz},   // 1 front-bottom-right
		{hx, hy, hz},    // 2 front-top-right
		{-hx, hy, hz},   // 3 front-top-left
		{-hx, -hy, -hz}, // 4 back-bottom-left
		{hx, -hy, -hz},  // 5 back-bottom-right
		{hx, hy, -hz},   // 6 back-top-right
		{-hx, hy, -hz},  // 7 back-top-left
	}
	var w [8][3]float64
	for i, p := range local {
		r := msgnRotateYPR(p, yaw, pitch, roll)
		w[i] = [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}

	uv0 := [2]float64{0, 1}
	uv1 := [2]float64{1, 1}
	uv2 := [2]float64{1, 0}
	uv3 := [2]float64{0, 0}

	b.AddQuad(w[0], w[1], w[2], w[3], uv0, uv1, uv2, uv3) // +Z front
	b.AddQuad(w[5], w[4], w[7], w[6], uv0, uv1, uv2, uv3) // -Z back
	b.AddQuad(w[1], w[5], w[6], w[2], uv0, uv1, uv2, uv3) // +X right
	b.AddQuad(w[4], w[0], w[3], w[7], uv0, uv1, uv2, uv3) // -X left
	b.AddQuad(w[3], w[2], w[6], w[7], uv0, uv1, uv2, uv3) // +Y top
	b.AddQuad(w[4], w[5], w[1], w[0], uv0, uv1, uv2, uv3) // -Y bottom
}

func (b *msgnBuilder) AddPyramid(cx, y0, cz, sx, height, sz float64) {
	hx, hz := sx*0.5, sz*0.5
	apex := [3]float64{cx, y0 + height, cz}
	p0 := [3]float64{cx - hx, y0, cz + hz}
	p1 := [3]float64{cx + hx, y0, cz + hz}
	p2 := [3]float64{cx + hx, y0, cz - hz}
	p3 := [3]float64{cx - hx, y0, cz - hz}

	b.AddTri(p0, p1, apex, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0})
	b.AddTri(p1, p2, apex, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0})
	b.AddTri(p2, p3, apex, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0})
	b.AddTri(p3, p0, apex, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0})
	b.AddQuad(p3, p2, p1, p0, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
}

func (b *msgnBuilder) AddCylinder(cx, y0, cz, rBottom, rTop, height float64, segs int) {
	y1 := y0 + height
	slopeY := (rBottom - rTop) / math.Max(height, 1e-6)

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Right-handed outward radial points (counter-clockwise around +Y from above).
		p00 := [3]float64{cx + rBottom*c0, y0, cz - rBottom*s0}
		p10 := [3]float64{cx + rBottom*c1, y0, cz - rBottom*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz - rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz - rTop*s0}

		n0 := msgnNormalize3(c0, slopeY, -s0)
		n1 := msgnNormalize3(c1, slopeY, -s1)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i00 := b.AddVertex(p00, n0, [2]float64{u0, 1})
		i10 := b.AddVertex(p10, n1, [2]float64{u1, 1})
		i11 := b.AddVertex(p11, n1, [2]float64{u1, 0})
		i01 := b.AddVertex(p01, n0, [2]float64{u0, 0})
		b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)

		// Top cap.
		topCenter := [3]float64{cx, y1, cz}
		b.AddTri(topCenter, p01, p11, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 - 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 - 0.5*s1})

		// Bottom cap.
		botCenter := [3]float64{cx, y0, cz}
		b.AddTri(botCenter, p10, p00, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 - 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 - 0.5*s0})
	}
}

func (b *msgnBuilder) addCylBetween(a, c [3]float64, r float64, segs int) {
	dx, dy, dz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	axis := [3]float64{dx / length, dy / length, dz / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := msgnNormalize3Vec(msgnCross(axis, ref))
	v := msgnNormalize3Vec(msgnCross(axis, u))

	for i := 0; i < segs; i++ {
		t0 := 2 * math.Pi * float64(i) / float64(segs)
		t1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		d0 := [3]float64{u[0]*c0 + v[0]*s0, u[1]*c0 + v[1]*s0, u[2]*c0 + v[2]*s0}
		d1 := [3]float64{u[0]*c1 + v[0]*s1, u[1]*c1 + v[1]*s1, u[2]*c1 + v[2]*s1}

		p00 := [3]float64{a[0] + d0[0]*r, a[1] + d0[1]*r, a[2] + d0[2]*r}
		p10 := [3]float64{a[0] + d1[0]*r, a[1] + d1[1]*r, a[2] + d1[2]*r}
		p11 := [3]float64{c[0] + d1[0]*r, c[1] + d1[1]*r, c[2] + d1[2]*r}
		p01 := [3]float64{c[0] + d0[0]*r, c[1] + d0[1]*r, c[2] + d0[2]*r}

		n0 := msgnNormalize3Vec(d0)
		n1 := msgnNormalize3Vec(d1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Ensure CCW outward winding relative to d0.
		if msgnDot(msgnFaceNormal(p00, p10, p11), n0) < 0 {
			p00, p10 = p10, p00
			p01, p11 = p11, p01
			n0, n1 = n1, n0
			u0, u1 = u1, u0
		}

		i00 := b.AddVertex(p00, n0, [2]float64{u0, 1})
		i10 := b.AddVertex(p10, n1, [2]float64{u1, 1})
		i11 := b.AddVertex(p11, n1, [2]float64{u1, 0})
		i01 := b.AddVertex(p01, n0, [2]float64{u0, 0})
		b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)
	}
}

func msgnAddRing(b *msgnBuilder, center [3]float64, majorR, minorR float64, segs int) {
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{center[0], center[1] + majorR*math.Sin(a0), center[2] + majorR*math.Cos(a0)}
		p1 := [3]float64{center[0], center[1] + majorR*math.Sin(a1), center[2] + majorR*math.Cos(a1)}
		b.addCylBetween(p0, p1, minorR, 6)
	}
}

func msgnAddPanelQuad(panelB *msgnBuilder, p0, p1, p2, p3 [3]float64) {
	panelB.AddQuad(p0, p1, p2, p3,
		[2]float64{0, 1},
		[2]float64{1, 1},
		[2]float64{1, 0},
		[2]float64{0, 0},
	)
}

func msgnAddRotatedPanel(panelB *msgnBuilder, center [3]float64, w, h, yaw, pitch, roll float64) {
	hw, hh := w*0.5, h*0.5
	pts := [4][3]float64{
		{-hw, -hh, 0},
		{hw, -hh, 0},
		{hw, hh, 0},
		{-hw, hh, 0},
	}
	for i := range pts {
		r := msgnRotateYPR(pts[i], yaw, pitch, roll)
		pts[i] = [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	msgnAddPanelQuad(panelB, pts[0], pts[1], pts[2], pts[3])
}

func msgnAddDoublePanel(panelB *msgnBuilder, center [3]float64, w, h, halfThick, yaw, pitch, roll float64) {
	hw, hh := w*0.5, h*0.5
	front := [4][3]float64{
		{-hw, -hh, halfThick},
		{hw, -hh, halfThick},
		{hw, hh, halfThick},
		{-hw, hh, halfThick},
	}
	back := [4][3]float64{
		{hw, -hh, -halfThick},
		{-hw, -hh, -halfThick},
		{-hw, hh, -halfThick},
		{hw, hh, -halfThick},
	}
	for i := range front {
		rf := msgnRotateYPR(front[i], yaw, pitch, roll)
		front[i] = [3]float64{center[0] + rf[0], center[1] + rf[1], center[2] + rf[2]}
		rb := msgnRotateYPR(back[i], yaw, pitch, roll)
		back[i] = [3]float64{center[0] + rb[0], center[1] + rb[1], center[2] + rb[2]}
	}
	msgnAddPanelQuad(panelB, front[0], front[1], front[2], front[3])
	msgnAddPanelQuad(panelB, back[0], back[1], back[2], back[3])
}

// msgnAddArrowBoard adds a pointed directional arrow board: outer rim edges in postB, front & back faces in panelB with [0, 1] x [0, 1] UVs.
func msgnAddArrowBoard(postB, panelB *msgnBuilder, pivot [3]float64, length, height, thick, tipLen, yaw, tilt float64, pointRight bool) {
	bodyLen := length - tipLen
	hh := height * 0.5
	hz := thick * 0.5

	// 5-vertex 2D arrow profile in local XY plane (pointing +X, centered slightly offset from post).
	xBack := -length * 0.25
	xShoulder := xBack + bodyLen
	xTip := xBack + length
	sign := 1.0
	if !pointRight {
		sign = -1.0
	}

	// Profile points ordered counter-clockwise when sign == +1:
	// 0: back-bottom, 1: shoulder-bottom, 2: tip, 3: shoulder-top, 4: back-top.
	prof := [5][2]float64{
		{sign * xBack, -hh},
		{sign * xShoulder, -hh},
		{sign * xTip, 0},
		{sign * xShoulder, hh},
		{sign * xBack, hh},
	}
	if !pointRight {
		// Reverse order so front face stays counter-clockwise (+Z normal).
		prof = [5][2]float64{
			{sign * xBack, hh},
			{sign * xShoulder, hh},
			{sign * xTip, 0},
			{sign * xShoulder, -hh},
			{sign * xBack, -hh},
		}
	}

	transform := func(x, y, z float64) [3]float64 {
		r := msgnRotateYPR([3]float64{x, y, z}, yaw, 0, tilt)
		return [3]float64{pivot[0] + r[0], pivot[1] + r[1], pivot[2] + r[2]}
	}

	var front, back [5][3]float64
	for i := 0; i < 5; i++ {
		front[i] = transform(prof[i][0], prof[i][1], hz)
		back[i] = transform(prof[i][0], prof[i][1], -hz)
	}

	// Map profile X into [0, 1] and Y into [0, 1] cleanly for panel UVs.
	minX, maxX := prof[0][0], prof[0][0]
	for _, p := range prof[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
	}
	spanX := math.Max(maxX-minX, 1e-6)
	frontUV := func(p [2]float64) [2]float64 {
		u := (p[0] - minX) / spanX
		v := 1.0 - (p[1]+hh)/height
		return [2]float64{u, v}
	}
	backUV := func(p [2]float64) [2]float64 {
		u := 1.0 - (p[0]-minX)/spanX
		v := 1.0 - (p[1]+hh)/height
		return [2]float64{u, v}
	}

	// Front arrow face (sign_panel): 3 triangles covering the convex 5-gon.
	panelB.AddTri(front[0], front[1], front[3], frontUV(prof[0]), frontUV(prof[1]), frontUV(prof[3]))
	panelB.AddTri(front[0], front[3], front[4], frontUV(prof[0]), frontUV(prof[3]), frontUV(prof[4]))
	panelB.AddTri(front[1], front[2], front[3], frontUV(prof[1]), frontUV(prof[2]), frontUV(prof[3]))

	// Back arrow face (sign_panel): reversed winding for -Z outward normal.
	panelB.AddTri(back[3], back[1], back[0], backUV(prof[3]), backUV(prof[1]), backUV(prof[0]))
	panelB.AddTri(back[4], back[3], back[0], backUV(prof[4]), backUV(prof[3]), backUV(prof[0]))
	panelB.AddTri(back[3], back[2], back[1], backUV(prof[3]), backUV(prof[2]), backUV(prof[1]))

	// Perimeter rim edges in sign_post.
	for i := 0; i < 5; i++ {
		j := (i + 1) % 5
		postB.AddQuad(front[i], back[i], back[j], front[j],
			[2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

func msgnAddOctagonPrism(b *msgnBuilder, cx, cy, cz, r, thick float64) {
	hz := thick * 0.5
	var front, back [8][3]float64
	for i := 0; i < 8; i++ {
		a := math.Pi/8.0 + float64(i)*math.Pi/4.0
		x := cx + r*math.Cos(a)
		y := cy + r*math.Sin(a)
		front[i] = [3]float64{x, y, cz + hz}
		back[i] = [3]float64{x, y, cz - hz}
	}
	fCenter := [3]float64{cx, cy, cz + hz}
	bCenter := [3]float64{cx, cy, cz - hz}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		b.AddTri(fCenter, front[i], front[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		b.AddTri(bCenter, back[j], back[i], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
		b.AddQuad(front[i], back[i], back[j], front[j],
			[2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
	}
}

func msgnAddOctagonPanel(panelB *msgnBuilder, cx, cy, z, r float64) {
	var pts [8][3]float64
	var uvs [8][2]float64
	for i := 0; i < 8; i++ {
		a := math.Pi/8.0 + float64(i)*math.Pi/4.0
		ca, sa := math.Cos(a), math.Sin(a)
		pts[i] = [3]float64{cx + r*ca, cy + r*sa, z}
		uvs[i] = [2]float64{0.5 + 0.5*ca, 0.5 - 0.5*sa}
	}
	center := [3]float64{cx, cy, z}
	centerUV := [2]float64{0.5, 0.5}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		panelB.AddTri(center, pts[i], pts[j], centerUV, uvs[i], uvs[j])
	}
}

func msgnGroundAndScale(postB, panelB *msgnBuilder, targetH float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, p := range postB.positions {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	for _, p := range panelB.positions {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	if math.IsInf(minY, 1) || maxY <= minY {
		return
	}
	scale := targetH / (maxY - minY)
	for i := range postB.positions {
		postB.positions[i][0] *= scale
		postB.positions[i][1] = (postB.positions[i][1] - minY) * scale
		postB.positions[i][2] *= scale
	}
	for i := range panelB.positions {
		panelB.positions[i][0] *= scale
		panelB.positions[i][1] = (panelB.positions[i][1] - minY) * scale
		panelB.positions[i][2] *= scale
	}
}

func (b *msgnBuilder) ToMesh() render3d.Mesh {
	n := len(b.positions)
	pos := make([]math3d.Vec3, n)
	norm := make([]math3d.Vec3, n)
	uv := make([]math3d.Vec2, n)
	for i := 0; i < n; i++ {
		pos[i] = math3d.Vec3{X: float32(b.positions[i][0]), Y: float32(b.positions[i][1]), Z: float32(b.positions[i][2])}
		un := msgnNormalize3Vec(b.normals[i])
		norm[i] = math3d.Vec3{X: float32(un[0]), Y: float32(un[1]), Z: float32(un[2])}
		uv[i] = math3d.Vec2{X: float32(b.uvs[i][0]), Y: float32(b.uvs[i][1])}
	}
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: pos,
		Normals:   norm,
		UVs:       uv,
		Indices:   b.indices,
	})
}

// --- Math, RNG, color & IO helpers ---

type msgnRNG struct {
	state uint64
}

func msgnNewRNG(seed int64) *msgnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msgnRNG{state: s}
}

func (r *msgnRNG) NextUint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *msgnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msgnRotateYPR(p [3]float64, yaw, pitch, roll float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if roll != 0 {
		c, s := math.Cos(roll), math.Sin(roll)
		x, y = c*x-s*y, s*x+c*y
	}
	if pitch != 0 {
		c, s := math.Cos(pitch), math.Sin(pitch)
		y, z = c*y-s*z, s*y+c*z
	}
	if yaw != 0 {
		c, s := math.Cos(yaw), math.Sin(yaw)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func msgnCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msgnDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func msgnNormalize3(x, y, z float64) [3]float64 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{x / l, y / l, z / l}
}

func msgnNormalize3Vec(v [3]float64) [3]float64 {
	return msgnNormalize3(v[0], v[1], v[2])
}

func msgnFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	return msgnNormalize3Vec(msgnCross(e1, e2))
}

func msgnComputeCombinedBounds(a, b []math3d.Vec3) ([3]float64, [3]float64) {
	all := make([]math3d.Vec3, 0, len(a)+len(b))
	all = append(all, a...)
	all = append(all, b...)
	if len(all) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(all[0].X), float64(all[0].Y), float64(all[0].Z)}
	bMax := bMin
	for _, p := range all[1:] {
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
	return bMin, bMax
}

func msgnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msgnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msgnCleanZero(v[0]), msgnCleanZero(v[1]), msgnCleanZero(v[2])}
}

func msgnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msgnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msgnSRGBToLinear(float64(r) / 255.0),
		msgnSRGBToLinear(float64(g) / 255.0),
		msgnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msgnSRGBToLinear(c float64) float64 {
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

func msgnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsign-*.tmp")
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
