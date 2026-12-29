package authormeshlightmap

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

// Supported procedural kitchen prop styles for BuildMeshKitchen and WriteMeshKitchenGLB.
const (
	MeshKitchenStyleCounter = "counter"
	MeshKitchenStyleStove   = "stove"
	MeshKitchenStyleFridge  = "fridge"
	MeshKitchenStyleIsland  = "island"
	MeshKitchenStyleBar     = "bar"
)

const (
	mktnDefaultStyle      = MeshKitchenStyleCounter
	mktnDefaultBodyColor  = "#d8d2c5"
	mktnDefaultTopColor   = "#8c6239"
	mktnDefaultMetalColor = "#c8cfd6"
	mktnDefaultSeed       = int64(1)
)

// MeshKitchenStyles returns all supported kitchen prop styles in canonical order.
func MeshKitchenStyles() []string {
	return []string{
		MeshKitchenStyleCounter,
		MeshKitchenStyleStove,
		MeshKitchenStyleFridge,
		MeshKitchenStyleIsland,
		MeshKitchenStyleBar,
	}
}

// MeshKitchenOptions configures procedural kitchen counter, stove, fridge, island, and bar prop generation.
type MeshKitchenOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	BodyColor  string
	TopColor   string
	MetalColor string
	Seed       int64
}

// DefaultMeshKitchenOptions returns the default options for procedural kitchen prop generation.
// Zero Width, Depth, or Height values resolve to architectural defaults for the selected style.
func DefaultMeshKitchenOptions() MeshKitchenOptions {
	return MeshKitchenOptions{
		Style:      mktnDefaultStyle,
		Width:      0,
		Depth:      0,
		Height:     0,
		BodyColor:  mktnDefaultBodyColor,
		TopColor:   mktnDefaultTopColor,
		MetalColor: mktnDefaultMetalColor,
		Seed:       mktnDefaultSeed,
	}
}

// MeshKitchenReport summarizes a BuildMeshKitchen or WriteMeshKitchenGLB run.
type MeshKitchenReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Meshes    int        `json:"meshes"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mktnNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	height     float64
	bodyColor  [3]float64
	topColor   [3]float64
	metalColor [3]float64
	seed       int64
}

func mktnStyleDefaultDims(style string) (w, d, h float64) {
	switch style {
	case MeshKitchenStyleCounter:
		return 1.60, 0.65, 0.90
	case MeshKitchenStyleStove:
		return 0.80, 0.68, 0.92
	case MeshKitchenStyleFridge:
		return 0.82, 0.74, 1.82
	case MeshKitchenStyleIsland:
		return 1.80, 0.95, 0.92
	case MeshKitchenStyleBar:
		return 2.20, 0.78, 1.08
	default:
		return 1.60, 0.65, 0.90
	}
}

func mktnNormalizeOptions(opts MeshKitchenOptions) (mktnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mktnDefaultStyle
	}
	switch style {
	case MeshKitchenStyleCounter, MeshKitchenStyleStove, MeshKitchenStyleFridge, MeshKitchenStyleIsland, MeshKitchenStyleBar:
	default:
		return mktnNormalizedOpts{}, fmt.Errorf("gen mesh kitchen: unsupported style %q (want counter, stove, fridge, island, or bar)", opts.Style)
	}

	defW, defD, defH := mktnStyleDefaultDims(style)

	if !mktnIsNonNegFinite(opts.Width) {
		return mktnNormalizedOpts{}, fmt.Errorf("gen mesh kitchen: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mktnIsNonNegFinite(opts.Depth) {
		return mktnNormalizedOpts{}, fmt.Errorf("gen mesh kitchen: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mktnIsNonNegFinite(opts.Height) {
		return mktnNormalizedOpts{}, fmt.Errorf("gen mesh kitchen: height must be finite and >= 0, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = mktnDefaultBodyColor
	}
	bodyColor, err := mktnParseHexRGBLinear(bodyHex)
	if err != nil {
		return mktnNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	topHex := strings.TrimSpace(opts.TopColor)
	if topHex == "" {
		topHex = mktnDefaultTopColor
	}
	topColor, err := mktnParseHexRGBLinear(topHex)
	if err != nil {
		return mktnNormalizedOpts{}, diag.Usagef("-top-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = mktnDefaultMetalColor
	}
	metalColor, err := mktnParseHexRGBLinear(metalHex)
	if err != nil {
		return mktnNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	return mktnNormalizedOpts{
		style:      style,
		width:      w,
		depth:      d,
		height:     h,
		bodyColor:  bodyColor,
		topColor:   topColor,
		metalColor: metalColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshKitchen constructs a deterministic procedural kitchen counter, stove,
// refrigerator, prep island, or tavern bar scene model grounded at Y = 0.
func BuildMeshKitchen(opts MeshKitchenOptions) (*scenemodel.Built, MeshKitchenReport, error) {
	cfg, err := mktnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshKitchenReport{}, err
	}

	rng := mktnNewRNG(cfg.seed)
	var bs mktnBuilderSet

	switch cfg.style {
	case MeshKitchenStyleCounter:
		mktnBuildCounter(&bs, cfg, rng)
	case MeshKitchenStyleStove:
		mktnBuildStove(&bs, cfg, rng)
	case MeshKitchenStyleFridge:
		mktnBuildFridge(&bs, cfg, rng)
	case MeshKitchenStyleIsland:
		mktnBuildIsland(&bs, cfg, rng)
	case MeshKitchenStyleBar:
		mktnBuildBar(&bs, cfg, rng)
	}

	mktnGroundAll(&bs)

	bodyRough := float32(0.66)
	bodyMetal := float32(0.0)
	if cfg.style == MeshKitchenStyleFridge || cfg.style == MeshKitchenStyleStove {
		bodyRough = 0.30
		bodyMetal = 0.08
	}

	topRough := float32(0.42)
	if cfg.style == MeshKitchenStyleIsland {
		topRough = 0.56
	}

	type mktnSlot struct {
		name        string
		builder     *mktnMeshBuilder
		color       [3]float64
		roughness   float32
		metallic    float32
		doubleSided bool
	}

	slots := []mktnSlot{
		{
			name:        "kitchen_body",
			builder:     &bs.body,
			color:       cfg.bodyColor,
			roughness:   bodyRough,
			metallic:    bodyMetal,
			doubleSided: false,
		},
		{
			name:        "kitchen_top",
			builder:     &bs.top,
			color:       cfg.topColor,
			roughness:   topRough,
			metallic:    0.0,
			doubleSided: false,
		},
		{
			name:        "kitchen_metal",
			builder:     &bs.metal,
			color:       cfg.metalColor,
			roughness:   0.24,
			metallic:    0.90,
			doubleSided: false,
		},
		{
			name:        "kitchen_dark",
			builder:     &bs.dark,
			color:       [3]float64{0.022, 0.024, 0.028},
			roughness:   0.52,
			metallic:    0.58,
			doubleSided: false,
		},
		{
			name:        "kitchen_glass",
			builder:     &bs.glass,
			color:       [3]float64{0.015, 0.022, 0.032},
			roughness:   0.10,
			metallic:    0.18,
			doubleSided: false,
		},
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
		hasBounds  bool
		bMin, bMax [3]float64
		nextID     uint32
	)

	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		for _, p := range mesh.Positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if !hasBounds {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				hasBounds = true
				continue
			}
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}

		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			DoubleSided: sl.doubleSided,
		}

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
		return nil, MeshKitchenReport{}, fmt.Errorf("gen mesh kitchen: style %q produced no geometry", cfg.style)
	}

	nodeName := "kitchen_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshKitchenReport{}, fmt.Errorf("gen mesh kitchen: build scene graph: %w", err)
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

	rep := MeshKitchenReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Seed:      cfg.seed,
		Meshes:    len(parts),
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mktnCleanVec3(bMin),
		BoundsMax: mktnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshKitchenGLB generates a procedural kitchen prop mesh and writes it atomically to outPath.
func WriteMeshKitchenGLB(outPath string, opts MeshKitchenOptions) (MeshKitchenReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshKitchenReport{}, errors.New("gen mesh kitchen: output path is required")
	}

	built, rep, err := BuildMeshKitchen(opts)
	if err != nil {
		return MeshKitchenReport{}, err
	}

	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshKitchenReport{}, fmt.Errorf("gen mesh kitchen: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshKitchenReport{}, fmt.Errorf("gen mesh kitchen: mkdir: %w", err)
	}
	if err := mktnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshKitchenReport{}, fmt.Errorf("gen mesh kitchen: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Meshes = glbRep.Meshes
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// mktnBuildCounter constructs a modular kitchen sink-and-counter unit with
// recessed toe-kick, left drawer stack, right double-door sink cabinet,
// overhanging countertop with cutout, recessed stainless sink basin, and
// curved gooseneck chrome faucet.
func mktnBuildCounter(bs *mktnBuilderSet, cfg mktnNormalizedOpts, rng *mktnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topT := mktnClamp(h*0.046, 0.025, 0.06)
	toeH := mktnClamp(h*0.11, 0.05, 0.14)
	toeRecess := mktnClamp(d*0.09, 0.03, 0.08)
	frontOverhang := mktnClamp(d*0.045, 0.015, 0.04)
	sideOverhang := mktnClamp(w*0.012, 0.008, 0.025)

	cabW := w - 2*sideOverhang
	cabD := d - frontOverhang
	cabZ := -frontOverhang * 0.5
	cabFrontZ := cabZ + cabD*0.5
	cabH := h - topT - toeH
	cabBotY := toeH
	cabTopY := h - topT

	// Toe-kick plinth recessed at front.
	kickD := cabD - toeRecess
	kickZ := cabZ - toeRecess*0.5
	bs.body.AddBox(0, toeH*0.5, kickZ, cabW*0.99, toeH, kickD, 1.5)

	// Main lower cabinet carcass.
	bs.body.AddBox(0, cabBotY+cabH*0.5, cabZ, cabW, cabH, cabD, 1.5)

	// Split cabinet into left drawer stack and right sink double-door bay.
	splitRatio := rng.RangeF(0.34, 0.39)
	leftW := cabW * splitRatio
	rightW := cabW - leftW
	leftCX := -cabW*0.5 + leftW*0.5
	rightCX := -cabW*0.5 + leftW + rightW*0.5

	gap := mktnClamp(w*0.008, 0.006, 0.014)
	doorT := mktnClamp(d*0.028, 0.014, 0.024)
	frameW := mktnClamp(w*0.026, 0.022, 0.045)

	// Left stack: 3 drawers (top shallow, middle and bottom deeper).
	drawerWeights := [3]float64{0.24, 0.38, 0.38}
	usableH := cabH - 4*gap
	curY := cabTopY - gap
	for i := 0; i < 3; i++ {
		dh := usableH * drawerWeights[i]
		cy := curY - dh*0.5
		dw := leftW - 2*gap
		mktnAddShakerPanel(&bs.body, leftCX, cy, cabFrontZ+doorT*0.5, dw, dh, doorT, frameW*0.75)

		// Horizontal chrome pull handle.
		pullW := mktnClamp(dw*rng.RangeF(0.32, 0.42), 0.08, 0.22)
		pullR := mktnClamp(doorT*0.28, 0.004, 0.008)
		mktnAddBarHandleH(&bs.metal, leftCX, cy, cabFrontZ+doorT, pullW, pullR*4.5, pullR)
		curY -= dh + gap
	}

	// Right bay: twin shaker doors beneath sink.
	doorW := (rightW - 3*gap) * 0.5
	doorH := cabH - 2*gap
	doorCY := cabBotY + cabH*0.5
	handleH := mktnClamp(doorH*0.24, 0.10, 0.22)
	handleR := mktnClamp(doorT*0.28, 0.004, 0.008)

	leftDoorCX := rightCX - rightW*0.5 + gap + doorW*0.5
	rightDoorCX := rightCX + rightW*0.5 - gap - doorW*0.5
	mktnAddShakerPanel(&bs.body, leftDoorCX, doorCY, cabFrontZ+doorT*0.5, doorW, doorH, doorT, frameW)
	mktnAddShakerPanel(&bs.body, rightDoorCX, doorCY, cabFrontZ+doorT*0.5, doorW, doorH, doorT, frameW)

	// Vertical chrome pulls near center seam of the twin doors.
	handleInset := mktnClamp(doorW*0.16, 0.028, 0.06)
	handleCY := cabTopY - gap - frameW - handleH*0.5
	mktnAddBarHandleV(&bs.metal, leftDoorCX+doorW*0.5-handleInset, handleCY, cabFrontZ+doorT, handleH, handleR*4.5, handleR)
	mktnAddBarHandleV(&bs.metal, rightDoorCX-doorW*0.5+handleInset, handleCY, cabFrontZ+doorT, handleH, handleR*4.5, handleR)

	// Overhanging countertop with genuine rectangular sink cutout on the right bay.
	sinkW := mktnClamp(rightW*0.68, 0.34, min(rightW*0.80, 0.78))
	sinkD := mktnClamp(d*0.64, 0.28, d*0.72)
	sinkCX := rightCX
	sinkCZ := cabZ + d*0.03
	sinkMinX := sinkCX - sinkW*0.5
	sinkMaxX := sinkCX + sinkW*0.5
	sinkMinZ := sinkCZ - sinkD*0.5
	sinkMaxZ := sinkCZ + sinkD*0.5

	topMinX, topMaxX := -w*0.5, w*0.5
	topMinZ, topMaxZ := -d*0.5, d*0.5
	topCY := h - topT*0.5

	// 4 countertop slabs surrounding the sink cutout.
	if lw := sinkMinX - topMinX; lw > 0.005 {
		bs.top.AddBox(topMinX+lw*0.5, topCY, 0, lw, topT, d, 1.5)
	}
	if rw := topMaxX - sinkMaxX; rw > 0.005 {
		bs.top.AddBox(sinkMaxX+rw*0.5, topCY, 0, rw, topT, d, 1.5)
	}
	if bd := sinkMinZ - topMinZ; bd > 0.005 {
		bs.top.AddBox(sinkCX, topCY, topMinZ+bd*0.5, sinkW, topT, bd, 1.5)
	}
	if fd := topMaxZ - sinkMaxZ; fd > 0.005 {
		bs.top.AddBox(sinkCX, topCY, sinkMaxZ+fd*0.5, sinkW, topT, fd, 1.5)
	}

	// Low rear countertop backsplash strip.
	splashH := mktnClamp(h*0.075, 0.04, 0.10)
	splashT := mktnClamp(d*0.032, 0.014, 0.025)
	bs.top.AddBox(0, h+splashH*0.5, topMinZ+splashT*0.5, w, splashH, splashT, 1.5)

	// Recessed stainless sink basin + raised rim lip + drain.
	basinDepth := mktnClamp(h*0.21, 0.12, 0.22)
	wallT := mktnClamp(sinkW*0.028, 0.010, 0.018)
	rimW := mktnClamp(sinkW*0.045, 0.016, 0.028)
	rimH := 0.008
	basinTopY := h + rimH*0.5
	basinBotY := h - basinDepth

	// Raised rim lip around cutout.
	bs.metal.AddBox(sinkCX, basinTopY, sinkMinZ-rimW*0.35, sinkW+rimW*1.3, rimH, rimW, 2.0)
	bs.metal.AddBox(sinkCX, basinTopY, sinkMaxZ+rimW*0.35, sinkW+rimW*1.3, rimH, rimW, 2.0)
	bs.metal.AddBox(sinkMinX-rimW*0.35, basinTopY, sinkCZ, rimW, rimH, sinkD, 2.0)
	bs.metal.AddBox(sinkMaxX+rimW*0.35, basinTopY, sinkCZ, rimW, rimH, sinkD, 2.0)

	// Inner basin walls and floor.
	innerH := basinDepth
	innerCY := h - innerH*0.5
	bs.metal.AddBox(sinkMinX+wallT*0.5, innerCY, sinkCZ, wallT, innerH, sinkD, 2.0)
	bs.metal.AddBox(sinkMaxX-wallT*0.5, innerCY, sinkCZ, wallT, innerH, sinkD, 2.0)
	bs.metal.AddBox(sinkCX, innerCY, sinkMinZ+wallT*0.5, sinkW-2*wallT, innerH, wallT, 2.0)
	bs.metal.AddBox(sinkCX, innerCY, sinkMaxZ-wallT*0.5, sinkW-2*wallT, innerH, wallT, 2.0)
	bs.metal.AddBox(sinkCX, basinBotY+wallT*0.5, sinkCZ, sinkW, wallT, sinkD, 2.0)

	// Sink drain strainer ring and dark center.
	drainR := mktnClamp(min(sinkW, sinkD)*0.095, 0.028, 0.048)
	bs.metal.AddTorusRing(sinkCX, basinBotY+wallT+0.003, sinkCZ, drainR, 0.004, 16, 8, 3.0)
	bs.dark.AddCylinder([3]float64{sinkCX, basinBotY + wallT, sinkCZ}, [3]float64{sinkCX, basinBotY + wallT + 0.004, sinkCZ}, drainR*0.78, drainR*0.78, 16, false, true, 2.0)

	// Curved gooseneck chrome faucet behind sink.
	faucetZ := sinkMinZ - max(rimW*1.2, (sinkMinZ-topMinZ)*0.45)
	if faucetZ < topMinZ+splashT+0.025 {
		faucetZ = topMinZ + splashT + 0.025
	}
	faucetR := mktnClamp(min(w, d)*0.016, 0.008, 0.014)
	archH := mktnClamp(h*rng.RangeF(0.27, 0.33), 0.18, 0.34)
	reachZ := mktnClamp(sinkD*0.36, 0.10, 0.22)

	// Deck escutcheon plate and vertical riser collar.
	bs.metal.AddCylinder([3]float64{sinkCX, h, faucetZ}, [3]float64{sinkCX, h + 0.014, faucetZ}, faucetR*2.4, faucetR*2.2, 16, false, true, 2.5)
	bs.metal.AddCylinder([3]float64{sinkCX, h + 0.014, faucetZ}, [3]float64{sinkCX, h + archH*0.55, faucetZ}, faucetR*1.45, faucetR*1.2, 14, false, true, 2.5)

	// Swept gooseneck spout curve.
	var spoutPts [][3]float64
	spoutPts = append(spoutPts, [3]float64{sinkCX, h + archH*0.52, faucetZ})
	const archSteps = 12
	arcCenterY := h + archH*0.72
	arcCenterZ := faucetZ + reachZ*0.5
	arcRadZ := reachZ * 0.5
	arcRadY := archH * 0.28
	for i := 0; i <= archSteps; i++ {
		ang := math.Pi - math.Pi*float64(i)/float64(archSteps)
		py := arcCenterY + math.Sin(ang)*arcRadY
		pz := arcCenterZ + math.Cos(ang)*arcRadZ
		spoutPts = append(spoutPts, [3]float64{sinkCX, py, pz})
	}
	spoutPts = append(spoutPts, [3]float64{sinkCX, arcCenterY - archH*0.14, faucetZ + reachZ})
	bs.metal.AddTube(spoutPts, faucetR, 12, false, true, 3.0)

	// Side mixer lever handle.
	leverY := h + archH*0.26
	bs.metal.AddCylinder(
		[3]float64{sinkCX + faucetR*1.2, leverY, faucetZ},
		[3]float64{sinkCX + faucetR*3.4, leverY, faucetZ},
		faucetR*0.85, faucetR*0.75, 10, false, true, 3.0,
	)
	bs.metal.AddCylinder(
		[3]float64{sinkCX + faucetR*3.2, leverY, faucetZ},
		[3]float64{sinkCX + faucetR*3.2, leverY + 0.045, faucetZ + 0.045},
		faucetR*0.55, faucetR*0.42, 10, true, true, 3.0,
	)
}

// mktnBuildStove constructs a freestanding 4-burner gas range stove and oven
// with glass oven window door, tubular pull bar, 4 cast-iron burner grates,
// front control knob strip, and rear backsplash panel.
func mktnBuildStove(bs *mktnBuilderSet, cfg mktnNormalizedOpts, rng *mktnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	footH := mktnClamp(h*0.035, 0.018, 0.045)
	footR := mktnClamp(min(w, d)*0.035, 0.015, 0.032)

	// 4 corner leveling feet.
	fx := w*0.5 - footR*1.8
	fz := d*0.5 - footR*1.8
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.dark.AddCylinder(
				[3]float64{sx * fx, 0, sz * fz},
				[3]float64{sx * fx, footH, sz * fz},
				footR, footR*0.85, 12, true, true, 2.0,
			)
		}
	}

	// Main chassis up to cooktop deck.
	cookLipH := mktnClamp(h*0.025, 0.014, 0.028)
	bodyBotY := footH
	bodyTopY := h - cookLipH
	bodyH := bodyTopY - bodyBotY
	bs.body.AddBox(0, bodyBotY+bodyH*0.5, 0, w, bodyH, d, 1.5)

	frontZ := d * 0.5
	doorT := mktnClamp(d*0.04, 0.020, 0.036)

	// Bottom storage / broiler drawer.
	drawerH := bodyH * 0.16
	drawerCY := bodyBotY + drawerH*0.5 + 0.012
	bs.body.AddBox(0, drawerCY, frontZ+doorT*0.45, w*0.92, drawerH*0.86, doorT*0.9, 1.8)
	bs.metal.AddBox(0, drawerCY+drawerH*0.24, frontZ+doorT*0.95, w*0.44, 0.012, 0.014, 2.5)

	// Front control fascia strip at top of front face.
	ctrlH := bodyH * 0.15
	ctrlTopY := bodyTopY - 0.008
	ctrlBotY := ctrlTopY - ctrlH
	ctrlCY := (ctrlTopY + ctrlBotY) * 0.5
	bs.metal.AddBox(0, ctrlCY, frontZ+doorT*0.4, w*0.96, ctrlH, doorT*0.8, 2.0)

	// 5 rotary control knobs across fascia (4 burners + center oven dial).
	knobCount := 5
	knobR := mktnClamp(min(w/float64(knobCount)*0.22, ctrlH*0.28), 0.014, 0.028)
	knobD := mktnClamp(knobR*0.95, 0.016, 0.028)
	knobSpan := w * 0.78
	for i := 0; i < knobCount; i++ {
		t := float64(i) / float64(knobCount-1)
		kx := -knobSpan*0.5 + t*knobSpan
		kBaseZ := frontZ + doorT*0.8
		bs.dark.AddCylinder(
			[3]float64{kx, ctrlCY, kBaseZ},
			[3]float64{kx, ctrlCY, kBaseZ + knobD*0.45},
			knobR*1.08, knobR*1.02, 14, false, true, 3.0,
		)
		bs.metal.AddCylinder(
			[3]float64{kx, ctrlCY, kBaseZ + knobD*0.45},
			[3]float64{kx, ctrlCY, kBaseZ + knobD},
			knobR*0.92, knobR*0.82, 14, false, true, 3.0,
		)
		// Tactile indicator ridge on knob face.
		ang := rng.RangeF(-0.35, 0.35)
		rx := math.Sin(ang) * knobR * 0.45
		ry := math.Cos(ang) * knobR * 0.45
		bs.dark.AddCylinder(
			[3]float64{kx - rx*0.5, ctrlCY - ry*0.5, kBaseZ + knobD + 0.003},
			[3]float64{kx + rx, ctrlCY + ry, kBaseZ + knobD + 0.003},
			knobR*0.16, knobR*0.16, 8, true, true, 3.0,
		)
	}

	// Main oven door with genuine perimeter frame around dark glass window.
	ovenBotY := bodyBotY + drawerH + 0.022
	ovenTopY := ctrlBotY - 0.014
	ovenH := ovenTopY - ovenBotY
	ovenCY := (ovenBotY + ovenTopY) * 0.5
	ovenW := w * 0.92

	winW := ovenW * 0.68
	winH := ovenH * 0.48
	winCY := ovenCY - ovenH*0.04
	sideRailW := (ovenW - winW) * 0.5
	topRailH := (ovenTopY) - (winCY + winH*0.5)
	botRailH := (winCY - winH*0.5) - ovenBotY

	doorCenterZ := frontZ + doorT*0.5
	// Perimeter rails of the oven door.
	bs.body.AddBox(0, ovenTopY-topRailH*0.5, doorCenterZ, ovenW, topRailH, doorT, 1.8)
	bs.body.AddBox(0, ovenBotY+botRailH*0.5, doorCenterZ, ovenW, botRailH, doorT, 1.8)
	bs.body.AddBox(-ovenW*0.5+sideRailW*0.5, winCY, doorCenterZ, sideRailW, winH, doorT, 1.8)
	bs.body.AddBox(ovenW*0.5-sideRailW*0.5, winCY, doorCenterZ, sideRailW, winH, doorT, 1.8)

	// Oven glass window recessed slightly inside frame + dark oven interior backing.
	bs.dark.AddBox(0, winCY, frontZ+doorT*0.18, winW, winH, doorT*0.32, 2.0)
	bs.glass.AddBox(0, winCY, frontZ+doorT*0.62, winW*0.98, winH*0.98, doorT*0.24, 2.0)

	// Tubular chrome oven pull bar spanning upper door rail.
	barW := ovenW * 0.78
	barR := mktnClamp(doorT*0.34, 0.008, 0.014)
	barY := ovenTopY - topRailH*0.48
	barZ := frontZ + doorT + barR*3.4
	mktnAddBarHandleH(&bs.metal, 0, barY, frontZ+doorT, barW, barZ-(frontZ+doorT), barR)

	// Cooktop raised perimeter rim + recessed dark drip pan.
	rimT := mktnClamp(min(w, d)*0.055, 0.025, 0.048)
	cookY := h - cookLipH*0.5
	bs.body.AddBox(0, cookY, -d*0.5+rimT*0.5, w, cookLipH, rimT, 2.0)
	bs.body.AddBox(0, cookY, d*0.5-rimT*0.5, w, cookLipH, rimT, 2.0)
	bs.body.AddBox(-w*0.5+rimT*0.5, cookY, 0, rimT, cookLipH, d-2*rimT, 2.0)
	bs.body.AddBox(w*0.5-rimT*0.5, cookY, 0, rimT, cookLipH, d-2*rimT, 2.0)
	bs.dark.AddBox(0, bodyTopY+cookLipH*0.28, 0, w-2*rimT, cookLipH*0.56, d-2*rimT, 2.0)

	// 4 gas burners + cast-iron grates in a 2x2 layout.
	burnerDeckY := bodyTopY + cookLipH*0.56
	grateH := mktnClamp(h*0.032, 0.018, 0.034)
	cellW := (w - 2*rimT) * 0.46
	cellD := (d - 2*rimT) * 0.44
	burnerCoords := [4][2]float64{
		{-cellW * 0.52, -cellD * 0.50},
		{cellW * 0.52, -cellD * 0.50},
		{-cellW * 0.52, cellD * 0.52},
		{cellW * 0.52, cellD * 0.52},
	}
	burnerScale := [4]float64{0.84, 1.0, 1.04, 0.88}
	for i, bc := range burnerCoords {
		bx, bz := bc[0], bc[1]
		sc := burnerScale[i] * rng.RangeF(0.96, 1.04)
		bR := mktnClamp(min(cellW, cellD)*0.24*sc, 0.032, 0.068)

		// Metallic burner body + dark cap.
		bs.metal.AddCylinder([3]float64{bx, burnerDeckY, bz}, [3]float64{bx, burnerDeckY + grateH*0.48, bz}, bR, bR*0.92, 16, false, true, 3.0)
		bs.dark.AddCylinder([3]float64{bx, burnerDeckY + grateH*0.48, bz}, [3]float64{bx, burnerDeckY + grateH*0.68, bz}, bR*1.04, bR*0.96, 16, false, true, 3.0)

		// Cast-iron square grate frame + 4 radial pot-support fingers.
		gw := cellW * 0.86
		gd := cellD * 0.84
		barT := mktnClamp(min(gw, gd)*0.055, 0.009, 0.016)
		grateTopY := burnerDeckY + grateH
		grateMidY := burnerDeckY + grateH*0.5

		// 4 corner legs of grate.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bs.dark.AddBox(bx+sx*(gw*0.5-barT*0.5), grateMidY, bz+sz*(gd*0.5-barT*0.5), barT, grateH, barT, 3.0)
			}
		}
		// Outer perimeter bars of grate.
		bs.dark.AddBox(bx, grateTopY-barT*0.5, bz-gd*0.5+barT*0.5, gw, barT, barT, 3.0)
		bs.dark.AddBox(bx, grateTopY-barT*0.5, bz+gd*0.5-barT*0.5, gw, barT, barT, 3.0)
		bs.dark.AddBox(bx-gw*0.5+barT*0.5, grateTopY-barT*0.5, bz, barT, barT, gd-2*barT, 3.0)
		bs.dark.AddBox(bx+gw*0.5-barT*0.5, grateTopY-barT*0.5, bz, barT, barT, gd-2*barT, 3.0)

		// 4 diagonal pot-support fingers pointing toward burner center.
		innerStop := bR * 0.72
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p0 := [3]float64{bx + sx*(gw*0.5-barT), grateTopY - barT*0.45, bz + sz*(gd*0.5-barT)}
				p1 := [3]float64{bx + sx*innerStop*0.7, grateTopY - barT*0.35, bz + sz*innerStop*0.7}
				bs.dark.AddCylinder(p0, p1, barT*0.42, barT*0.36, 8, true, true, 3.0)
			}
		}
	}

	// Rear backsplash panel rising above the cooktop.
	splashH := mktnClamp(h*0.20, 0.12, 0.24)
	splashD := mktnClamp(d*0.09, 0.045, 0.08)
	splashCZ := -d*0.5 + splashD*0.5
	bs.body.AddBox(0, h+splashH*0.5, splashCZ, w, splashH, splashD, 1.8)
	// Top metallic cap rail and centered clock/timer display bezel.
	bs.metal.AddBox(0, h+splashH+0.008, splashCZ, w*1.005, 0.016, splashD*1.05, 2.0)
	bs.dark.AddBox(0, h+splashH*0.55, splashCZ+splashD*0.5+0.006, w*0.26, splashH*0.38, 0.012, 2.5)
}

// mktnBuildFridge constructs a classic 2-door retro/modern refrigerator-freezer
// with beveled rounded edges, vertical chrome handles, nameplate trim, and base vent grille.
func mktnBuildFridge(bs *mktnBuilderSet, cfg mktnNormalizedOpts, rng *mktnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseH := mktnClamp(h*0.055, 0.06, 0.12)
	cornerR := mktnClamp(min(w, d)*0.075, 0.03, 0.075)
	bevelY := mktnClamp(h*0.014, 0.012, 0.032)

	// Recessed base kickplate + horizontal vent grille louvers.
	baseRecess := mktnClamp(d*0.06, 0.025, 0.055)
	baseD := d - baseRecess
	baseZ := -baseRecess * 0.5
	bs.dark.AddBox(0, baseH*0.5, baseZ, w*0.94, baseH, baseD*0.96, 2.0)

	ventFrontZ := baseZ + baseD*0.48
	louverCount := 4
	louverGap := baseH * 0.16
	for i := 0; i < louverCount; i++ {
		ly := baseH*0.22 + float64(i)*louverGap
		bs.metal.AddBox(0, ly, ventFrontZ+0.005, w*0.78, baseH*0.055, 0.012, 2.5)
	}

	// Main rounded refrigerator cabinet body.
	doorT := mktnClamp(d*0.10, 0.055, 0.095)
	cabD := d - doorT
	cabZ := -doorT * 0.5
	cabH := h - baseH
	bs.body.addRoundedBoxY(0, baseH+cabH*0.5, cabZ, w, cabH, cabD, cornerR, 6, bevelY, 1.4)

	// Dark recessed door gasket behind door gap.
	doorGap := mktnClamp(h*0.009, 0.010, 0.020)
	freezerRatio := rng.RangeF(0.30, 0.34)
	freezerH := (cabH - 2*doorGap) * freezerRatio
	fridgeH := (cabH - 2*doorGap) - freezerH
	gasketZ := cabZ + cabD*0.5 + doorT*0.12
	bs.dark.AddBox(0, baseH+cabH*0.5, gasketZ, w*0.95, cabH*0.96, doorT*0.24, 2.0)

	// Two beveled/rounded front doors: lower fresh-food door and upper freezer door.
	doorW := w * 0.985
	doorCornerR := cornerR * 0.85
	doorBevel := bevelY * 0.85
	doorCZ := cabZ + cabD*0.5 + doorT*0.5

	fridgeCY := baseH + doorGap*0.5 + fridgeH*0.5
	freezerCY := baseH + doorGap*1.5 + fridgeH + freezerH*0.5

	bs.body.addRoundedBoxY(0, fridgeCY, doorCZ, doorW, fridgeH, doorT, doorCornerR, 6, doorBevel, 1.4)
	bs.body.addRoundedBoxY(0, freezerCY, doorCZ, doorW, freezerH, doorT, doorCornerR, 6, doorBevel, 1.4)

	// Vertical chrome handles on the left side of both doors (hinged on right).
	doorFrontZ := doorCZ + doorT*0.5
	handleX := -doorW*0.5 + mktnClamp(doorW*0.11, 0.055, 0.11)
	handleR := mktnClamp(doorW*0.016, 0.009, 0.016)
	handleProj := mktnClamp(doorT*0.55, 0.032, 0.055)

	freezerHandleH := mktnClamp(freezerH*0.48, 0.16, 0.34)
	fridgeHandleH := mktnClamp(fridgeH*0.36, 0.28, 0.52)
	freezerHandleCY := freezerCY - freezerH*0.08
	fridgeHandleCY := fridgeCY + fridgeH*0.22

	mktnAddRetroHandleV(&bs.metal, handleX, freezerHandleCY, doorFrontZ, freezerHandleH, handleProj, handleR)
	mktnAddRetroHandleV(&bs.metal, handleX, fridgeHandleCY, doorFrontZ, fridgeHandleH, handleProj, handleR)

	// Subtle chrome retro nameplate badge on upper freezer door.
	badgeW := doorW * rng.RangeF(0.24, 0.32)
	badgeH := mktnClamp(freezerH*0.065, 0.020, 0.036)
	bs.metal.AddBox(0, freezerCY+freezerH*0.26, doorFrontZ+0.005, badgeW, badgeH, 0.010, 3.0)

	// Right-side chrome hinge caps at top, middle seam, and bottom.
	hingeX := doorW*0.5 - 0.025
	hingeZ := cabZ + cabD*0.5 + 0.008
	for _, hy := range []float64{baseH + 0.018, baseH + fridgeH + doorGap, h - 0.018} {
		bs.metal.AddBox(hingeX, hy, hingeZ, 0.036, 0.022, 0.032, 3.0)
	}
}

// mktnBuildIsland constructs a center kitchen butcher-block prep island with
// overhanging breakfast counter edge, lower slatted open shelf, twin side drawers,
// and a side chrome towel bar.
func mktnBuildIsland(bs *mktnBuilderSet, cfg mktnNormalizedOpts, rng *mktnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topT := mktnClamp(h*0.062, 0.040, 0.075)
	breakfastOverhang := mktnClamp(d*0.24, 0.14, 0.28)
	sideOverhang := mktnClamp(w*0.035, 0.035, 0.08)
	frontOverhang := mktnClamp(d*0.045, 0.025, 0.055)

	frameW := w - 2*sideOverhang
	frameD := d - breakfastOverhang - frontOverhang
	// Shift frame toward +Z (work side) so -Z has the generous breakfast overhang.
	frameZ := (breakfastOverhang - frontOverhang) * 0.5
	legW := mktnClamp(min(frameW, frameD)*0.10, 0.055, 0.095)
	legH := h - topT

	// 4 sturdy corner legs with subtle bottom foot collars.
	lx := frameW*0.5 - legW*0.5
	lzFront := frameZ + frameD*0.5 - legW*0.5
	lzBack := frameZ - frameD*0.5 + legW*0.5
	for _, sx := range []float64{-1, 1} {
		for _, lz := range []float64{lzBack, lzFront} {
			bs.body.AddBox(sx*lx, legH*0.5, lz, legW, legH, legW, 1.5)
			bs.body.AddBox(sx*lx, 0.025, lz, legW*1.12, 0.05, legW*1.12, 2.0)
		}
	}

	// Lower open slatted shelf between the 4 legs.
	shelfY := h * 0.20
	railH := mktnClamp(h*0.05, 0.032, 0.055)
	railT := legW * 0.55
	bs.body.AddBox(0, shelfY, lzFront, frameW-2*legW, railH, railT, 1.8)
	bs.body.AddBox(0, shelfY, lzBack, frameW-2*legW, railH, railT, 1.8)
	bs.body.AddBox(-lx, shelfY, frameZ, railT, railH, frameD-2*legW, 1.8)
	bs.body.AddBox(lx, shelfY, frameZ, railT, railH, frameD-2*legW, 1.8)

	slatCount := 7 + int(rng.NextUint64()%4)
	slatSpan := frameW - 2*legW - 0.04
	slatW := (slatSpan / float64(slatCount)) * 0.68
	slatT := railH * 0.45
	slatD := frameD - legW*0.6
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		sx := -slatSpan*0.5 + t*slatSpan
		bs.body.AddBox(sx, shelfY+railH*0.25, frameZ, slatW, slatT, slatD, 1.8)
	}

	// Upper apron cabinet box below the butcher-block top.
	apronH := mktnClamp(h*0.28, 0.18, 0.30)
	apronBotY := legH - apronH
	apronCY := apronBotY + apronH*0.5
	bs.body.AddBox(0, apronCY, frameZ, frameW-legW*0.3, apronH, frameD-legW*0.3, 1.5)

	// Twin drawers on the main work face (+Z).
	workFrontZ := frameZ + frameD*0.5 - legW*0.15
	gap := mktnClamp(frameW*0.015, 0.012, 0.024)
	drawerW := (frameW - 2*legW - 3*gap) * 0.5
	drawerH := apronH - 2*gap
	drawerT := 0.020
	frameTrim := mktnClamp(drawerH*0.14, 0.018, 0.032)

	for _, sign := range []float64{-1, 1} {
		dx := sign * (drawerW*0.5 + gap*0.5)
		mktnAddShakerPanel(&bs.body, dx, apronCY, workFrontZ+drawerT*0.5, drawerW, drawerH, drawerT, frameTrim)
		pullW := mktnClamp(drawerW*0.32, 0.10, 0.22)
		pullR := 0.007
		mktnAddBarHandleH(&bs.metal, dx, apronCY, workFrontZ+drawerT, pullW, 0.032, pullR)
	}

	// Decorative support corbels beneath the breakfast overhang (-Z).
	corbelH := apronH * 0.85
	corbelD := breakfastOverhang * 0.72
	corbelW := legW * 0.75
	corbelZ := frameZ - frameD*0.5 - corbelD*0.45
	for _, sx := range []float64{-1, 1} {
		bs.body.AddBox(sx*lx, legH-corbelH*0.32, corbelZ, corbelW, corbelH*0.64, corbelD, 1.8)
		bs.body.AddBox(sx*lx, legH-corbelH*0.72, corbelZ+corbelD*0.22, corbelW, corbelH*0.32, corbelD*0.55, 1.8)
	}

	// Side chrome towel bar mounted on +X end of apron.
	towelX := frameW*0.5 + 0.005
	towelLen := mktnClamp(frameD*0.68, 0.28, 0.58)
	towelProj := 0.055
	towelR := 0.009
	bs.metal.AddCylinder(
		[3]float64{towelX, apronCY, frameZ - towelLen*0.5},
		[3]float64{towelX + towelProj, apronCY, frameZ - towelLen*0.5},
		towelR*0.95, towelR*0.95, 10, false, true, 3.0,
	)
	bs.metal.AddCylinder(
		[3]float64{towelX, apronCY, frameZ + towelLen*0.5},
		[3]float64{towelX + towelProj, apronCY, frameZ + towelLen*0.5},
		towelR*0.95, towelR*0.95, 10, false, true, 3.0,
	)
	bs.metal.AddCylinder(
		[3]float64{towelX + towelProj, apronCY, frameZ - towelLen*0.52},
		[3]float64{towelX + towelProj, apronCY, frameZ + towelLen*0.52},
		towelR, towelR, 12, true, true, 3.0,
	)

	// Thick overhanging butcher-block countertop with subtle beveled edge.
	bs.top.addRoundedBoxY(0, h-topT*0.5, 0, w, topT, d, 0.018, 4, topT*0.14, 1.5)
}

// mktnBuildBar constructs a classic RPG/diner tavern or pub serving bar counter
// with raised front serving ledge, paneled wood front, brass foot rail along the
// base, and rear recessed work shelf with under-counter storage.
func mktnBuildBar(bs *mktnBuilderSet, cfg mktnNormalizedOpts, rng *mktnRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topT := mktnClamp(h*0.048, 0.036, 0.065)
	ledgeD := mktnClamp(d*0.44, 0.24, 0.42)
	frontOverhang := mktnClamp(d*0.16, 0.08, 0.16)
	sideOverhang := mktnClamp(w*0.025, 0.03, 0.07)

	wallW := w - 2*sideOverhang
	wallT := mktnClamp(d*0.14, 0.08, 0.14)
	// Front face of the main bar wall sits behind the serving ledge overhang.
	wallFrontZ := d*0.5 - frontOverhang
	wallCZ := wallFrontZ - wallT*0.5
	wallH := h - topT

	// Base plinth molding along front and ends.
	plinthH := mktnClamp(h*0.10, 0.07, 0.13)
	bs.body.AddBox(0, plinthH*0.5, wallCZ+0.015, wallW+0.03, plinthH, wallT+0.03, 1.5)

	// Main front counter wall.
	bs.body.AddBox(0, wallH*0.5, wallCZ, wallW, wallH, wallT, 1.5)

	// Side return wing walls enclosing the rear bartender station.
	rearD := d - frontOverhang - wallT
	wingCZ := wallFrontZ - wallT - rearD*0.5
	wingT := mktnClamp(wallT*0.85, 0.065, 0.11)
	bs.body.AddBox(-wallW*0.5+wingT*0.5, wallH*0.5, wingCZ, wingT, wallH, rearD, 1.5)
	bs.body.AddBox(wallW*0.5-wingT*0.5, wallH*0.5, wingCZ, wingT, wallH, rearD, 1.5)

	// Paneled wood front wainscot bays + vertical pilasters + upper frieze molding.
	bayCount := max(3, min(5, int(math.Round(wallW/0.55))))
	if rng.Float64() > 0.65 && bayCount < 5 && wallW > 1.8 {
		bayCount++
	}
	pilasterW := mktnClamp(wallW*0.036, 0.045, 0.085)
	panelBotY := plinthH + 0.035
	panelTopY := wallH - mktnClamp(h*0.09, 0.065, 0.12)
	panelH := panelTopY - panelBotY
	panelCY := (panelBotY + panelTopY) * 0.5
	baySpan := (wallW - float64(bayCount+1)*pilasterW) / float64(bayCount)

	for i := 0; i <= bayCount; i++ {
		px := -wallW*0.5 + pilasterW*0.5 + float64(i)*(pilasterW+baySpan)
		bs.body.AddBox(px, wallH*0.5, wallFrontZ+0.014, pilasterW, wallH-plinthH*0.6, 0.028, 1.8)
	}
	for i := 0; i < bayCount; i++ {
		bx := -wallW*0.5 + pilasterW + baySpan*0.5 + float64(i)*(pilasterW+baySpan)
		mktnAddShakerPanel(&bs.body, bx, panelCY, wallFrontZ+0.011, baySpan*0.92, panelH, 0.022, mktnClamp(baySpan*0.14, 0.024, 0.048))
	}

	// Horizontal top frieze molding & brackets under the front serving ledge overhang.
	friezeH := wallH - panelTopY
	bs.body.AddBox(0, panelTopY+friezeH*0.5, wallFrontZ+0.016, wallW+0.03, friezeH*0.85, 0.032, 1.8)

	bracketCount := bayCount + 1
	for i := 0; i < bracketCount; i++ {
		bx := -wallW*0.5 + pilasterW*0.5 + float64(i)*(pilasterW+baySpan)
		bs.body.AddBox(bx, wallH-friezeH*0.55, wallFrontZ+frontOverhang*0.42, pilasterW*0.65, friezeH*0.95, frontOverhang*0.78, 2.0)
	}

	// Raised front serving ledge with beveled edge.
	ledgeCZ := d*0.5 - ledgeD*0.5
	bs.top.addRoundedBoxY(0, h-topT*0.5, ledgeCZ, w, topT, ledgeD, 0.022, 4, topT*0.16, 1.4)

	// Rear recessed bartender work counter + lower bottle/glassware storage shelf.
	workH := mktnClamp(h*0.80, 0.72, h-topT-0.08)
	workT := topT * 0.78
	innerW := wallW - 2*wingT
	workD := rearD
	workCZ := wingCZ
	bs.top.AddBox(0, workH-workT*0.5, workCZ, innerW, workT, workD, 1.5)

	// Lower rear storage shelf + vertical cubby dividers.
	shelfY := h * 0.30
	shelfT := 0.028
	bs.body.AddBox(0, shelfY, workCZ, innerW, shelfT, workD*0.92, 1.5)
	divCount := max(1, bayCount-2)
	divH := workH - workT - shelfY
	for i := 1; i <= divCount; i++ {
		dx := -innerW*0.5 + float64(i)*innerW/float64(divCount+1)
		bs.body.AddBox(dx, shelfY+divH*0.5, workCZ, 0.026, divH, workD*0.88, 1.6)
	}

	// Brass foot rail along the front base with return brackets and floor flanges.
	railY := mktnClamp(h*0.15, 0.12, 0.20)
	railR := mktnClamp(h*0.017, 0.014, 0.024)
	railZ := wallFrontZ + mktnClamp(frontOverhang*1.05, 0.11, 0.17)
	railLen := wallW * 0.94

	bs.metal.AddCylinder(
		[3]float64{-railLen * 0.5, railY, railZ},
		[3]float64{railLen * 0.5, railY, railZ},
		railR, railR, 14, true, true, 3.0,
	)

	supportCount := max(3, min(5, bayCount))
	for i := 0; i < supportCount; i++ {
		t := float64(i) / float64(supportCount-1)
		sx := -railLen*0.46 + t*(railLen*0.92)
		// Horizontal strut from plinth to foot rail.
		bs.metal.AddCylinder(
			[3]float64{sx, railY, wallFrontZ + 0.015},
			[3]float64{sx, railY, railZ},
			railR*0.65, railR*0.65, 10, false, true, 3.0,
		)
		// Vertical leg from foot rail down to floor flange.
		bs.metal.AddCylinder(
			[3]float64{sx, 0, railZ},
			[3]float64{sx, railY, railZ},
			railR*0.65, railR*0.65, 10, true, true, 3.0,
		)
		// Floor and wall circular flanges.
		bs.metal.AddCylinder(
			[3]float64{sx, 0, railZ},
			[3]float64{sx, 0.014, railZ},
			railR*1.65, railR*1.4, 12, true, true, 3.0,
		)
		bs.metal.AddCylinder(
			[3]float64{sx, railY, wallFrontZ + 0.012},
			[3]float64{sx, railY, wallFrontZ + 0.026},
			railR*1.5, railR*1.3, 12, false, true, 3.0,
		)
	}
}

// -----------------------------------------------------------------------------
// Shared detail helpers
// -----------------------------------------------------------------------------

// mktnAddShakerPanel adds a recessed shaker-style cabinet door or drawer front
// facing +Z with 4 perimeter rails and an inset center panel.
func mktnAddShakerPanel(b *mktnMeshBuilder, cx, cy, cz, w, h, thickness, frameW float64) {
	fw := min(frameW, min(w*0.28, h*0.28))
	innerW := w - 2*fw
	innerH := h - 2*fw
	// Inset center panel.
	if innerW > 0.004 && innerH > 0.004 {
		b.AddBox(cx, cy, cz-thickness*0.18, innerW, innerH, thickness*0.64, 2.0)
	}
	// 4 perimeter rails.
	b.AddBox(cx, cy+h*0.5-fw*0.5, cz, w, fw, thickness, 2.0)
	b.AddBox(cx, cy-h*0.5+fw*0.5, cz, w, fw, thickness, 2.0)
	b.AddBox(cx-w*0.5+fw*0.5, cy, cz, fw, innerH, thickness, 2.0)
	b.AddBox(cx+w*0.5-fw*0.5, cy, cz, fw, innerH, thickness, 2.0)
}

// mktnAddBarHandleH adds a horizontal tubular bar pull mounted on a +Z surface.
func mktnAddBarHandleH(b *mktnMeshBuilder, cx, cy, surfaceZ, width, proj, r float64) {
	postX := width * 0.36
	barZ := surfaceZ + proj
	b.AddCylinder([3]float64{cx - postX, cy, surfaceZ}, [3]float64{cx - postX, cy, barZ}, r*0.85, r*0.85, 8, false, true, 3.0)
	b.AddCylinder([3]float64{cx + postX, cy, surfaceZ}, [3]float64{cx + postX, cy, barZ}, r*0.85, r*0.85, 8, false, true, 3.0)
	b.AddCylinder([3]float64{cx - width*0.5, cy, barZ}, [3]float64{cx + width*0.5, cy, barZ}, r, r, 10, true, true, 3.0)
}

// mktnAddBarHandleV adds a vertical tubular bar pull mounted on a +Z surface.
func mktnAddBarHandleV(b *mktnMeshBuilder, cx, cy, surfaceZ, height, proj, r float64) {
	postY := height * 0.36
	barZ := surfaceZ + proj
	b.AddCylinder([3]float64{cx, cy - postY, surfaceZ}, [3]float64{cx, cy - postY, barZ}, r*0.85, r*0.85, 8, false, true, 3.0)
	b.AddCylinder([3]float64{cx, cy + postY, surfaceZ}, [3]float64{cx, cy + postY, barZ}, r*0.85, r*0.85, 8, false, true, 3.0)
	b.AddCylinder([3]float64{cx, cy - height*0.5, barZ}, [3]float64{cx, cy + height*0.5, barZ}, r, r, 10, true, true, 3.0)
}

// mktnAddRetroHandleV adds a swept arched vertical chrome handle with mounting escutcheons.
func mktnAddRetroHandleV(b *mktnMeshBuilder, cx, cy, surfaceZ, height, proj, r float64) {
	halfH := height * 0.5
	// Escutcheon mounts at top and bottom.
	b.AddCylinder([3]float64{cx, cy - halfH, surfaceZ}, [3]float64{cx, cy - halfH, surfaceZ + 0.008}, r*1.7, r*1.4, 10, false, true, 3.0)
	b.AddCylinder([3]float64{cx, cy + halfH, surfaceZ}, [3]float64{cx, cy + halfH, surfaceZ + 0.008}, r*1.7, r*1.4, 10, false, true, 3.0)

	pts := [][3]float64{
		{cx, cy - halfH, surfaceZ + 0.005},
		{cx, cy - halfH*0.88, surfaceZ + proj*0.72},
		{cx, cy - halfH*0.65, surfaceZ + proj},
		{cx, cy, surfaceZ + proj*1.04},
		{cx, cy + halfH*0.65, surfaceZ + proj},
		{cx, cy + halfH*0.88, surfaceZ + proj*0.72},
		{cx, cy + halfH, surfaceZ + 0.005},
	}
	b.AddTube(pts, r, 10, false, false, 3.0)
}

// -----------------------------------------------------------------------------
// Geometry builders
// -----------------------------------------------------------------------------

type mktnMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mktnBuilderSet struct {
	body  mktnMeshBuilder
	top   mktnMeshBuilder
	metal mktnMeshBuilder
	dark  mktnMeshBuilder
	glass mktnMeshBuilder
}

func (bs *mktnBuilderSet) All() []*mktnMeshBuilder {
	return []*mktnMeshBuilder{&bs.body, &bs.top, &bs.metal, &bs.dark, &bs.glass}
}

func mktnGroundAll(bs *mktnBuilderSet) {
	minY := math.Inf(1)
	for _, b := range bs.All() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, b := range bs.All() {
		for i := range b.pos {
			b.pos[i].Y += shift
		}
	}
}

func (b *mktnMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := mktnSub(c, a)
	ac := mktnSub(d, a)
	cr := mktnCross(ab, ac)
	if mktnLen(cr) < 1e-12 {
		return
	}
	n := mktnNorm(cr)
	base := uint32(len(b.pos))
	nv := mktnToVec3(n)
	b.pos = append(b.pos, mktnToVec3(a), mktnToVec3(c), mktnToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		mktnPlanarUV(a, n, uvScale),
		mktnPlanarUV(c, n, uvScale),
		mktnPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mktnMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := mktnSub(c, a)
	ad := mktnSub(e, a)
	cr := mktnCross(ab, ad)
	if mktnLen(cr) < 1e-12 {
		return
	}
	n := mktnNorm(cr)
	base := uint32(len(b.pos))
	nv := mktnToVec3(n)
	b.pos = append(b.pos, mktnToVec3(a), mktnToVec3(c), mktnToVec3(d), mktnToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		mktnPlanarUV(a, n, uvScale),
		mktnPlanarUV(c, n, uvScale),
		mktnPlanarUV(d, n, uvScale),
		mktnPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz) and outward normals.
func (b *mktnMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz, uvScale float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uvScale)
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uvScale)
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uvScale)
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uvScale)
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uvScale)
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uvScale)
}

// addRoundedBoxY appends a vertically extruded box with rounded XZ corners and
// optional top/bottom chamfered bevels.
func (b *mktnMeshBuilder) addRoundedBoxY(cx, cy, cz, sx, sy, sz, radius float64, cornerSegs int, bevelY, uvScale float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	if cornerSegs < 2 {
		cornerSegs = 2
	}
	r := min(radius, min(sx*0.45, sz*0.45))
	by := min(bevelY, min(sy*0.25, r*0.75))

	makeLoop := func(hw, hd, cr float64) [][2]float64 {
		ix := max(0.0, hw-cr)
		iz := max(0.0, hd-cr)
		corners := [4]struct {
			cx, cz     float64
			startAngle float64
		}{
			{ix, iz, 0},              // +X, +Z
			{-ix, iz, math.Pi * 0.5}, // -X, +Z
			{-ix, -iz, math.Pi},      // -X, -Z
			{ix, -iz, math.Pi * 1.5}, // +X, -Z
		}
		pts := make([][2]float64, 0, 4*(cornerSegs+1))
		for _, c := range corners {
			for s := 0; s <= cornerSegs; s++ {
				ang := c.startAngle + (math.Pi*0.5)*float64(s)/float64(cornerSegs)
				px := c.cx + math.Cos(ang)*cr
				pz := c.cz + math.Sin(ang)*cr
				// Skip duplicate adjacent points when ix or iz is zero.
				if len(pts) > 0 {
					dx := px - pts[len(pts)-1][0]
					dz := pz - pts[len(pts)-1][1]
					if dx*dx+dz*dz < 1e-12 {
						continue
					}
				}
				pts = append(pts, [2]float64{px, pz})
			}
		}
		return pts
	}

	yBot := cy - sy*0.5
	yTop := cy + sy*0.5
	outer := makeLoop(sx*0.5, sz*0.5, r)
	if len(outer) < 3 {
		b.AddBox(cx, cy, cz, sx, sy, sz, uvScale)
		return
	}

	type ring struct {
		y   float64
		pts [][2]float64
	}
	var rings []ring
	if by > 1e-5 {
		inner := makeLoop(sx*0.5-by, sz*0.5-by, max(0.002, r-by))
		if len(inner) == len(outer) {
			rings = []ring{
				{yBot, inner},
				{yBot + by, outer},
				{yTop - by, outer},
				{yTop, inner},
			}
		}
	}
	if len(rings) == 0 {
		rings = []ring{
			{yBot, outer},
			{yTop, outer},
		}
	}

	// Connect adjacent rings with outward-facing quads.
	// Note: outer loop winds CCW in (X, Z) from +X -> +Z -> -X -> -Z, which is CW
	// when viewed from +Y. So stepping i -> i+1 goes right-to-left on the +Z face;
	// reversing quad order ensures outward normals.
	n := len(rings[0].pts)
	for ri := 0; ri < len(rings)-1; ri++ {
		r0, r1 := rings[ri], rings[ri+1]
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			p00 := [3]float64{cx + r0.pts[i][0], r0.y, cz + r0.pts[i][1]}
			p01 := [3]float64{cx + r0.pts[j][0], r0.y, cz + r0.pts[j][1]}
			p11 := [3]float64{cx + r1.pts[j][0], r1.y, cz + r1.pts[j][1]}
			p10 := [3]float64{cx + r1.pts[i][0], r1.y, cz + r1.pts[i][1]}
			b.AddQuad(p01, p00, p10, p11, uvScale)
		}
	}

	// Top cap (+Y outward normal).
	topR := rings[len(rings)-1]
	topC := [3]float64{cx, topR.y, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := [3]float64{cx + topR.pts[i][0], topR.y, cz + topR.pts[i][1]}
		p1 := [3]float64{cx + topR.pts[j][0], topR.y, cz + topR.pts[j][1]}
		b.AddTri(topC, p1, p0, uvScale)
	}

	// Bottom cap (-Y outward normal).
	botR := rings[0]
	botC := [3]float64{cx, botR.y, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := [3]float64{cx + botR.pts[i][0], botR.y, cz + botR.pts[i][1]}
		p1 := [3]float64{cx + botR.pts[j][0], botR.y, cz + botR.pts[j][1]}
		b.AddTri(botC, p0, p1, uvScale)
	}
}

// addCylinder appends a frustum/cylinder from p0 to p1 with radii r0 and r1.
func (b *mktnMeshBuilder) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool, uvScale float64) {
	axis := mktnSub(p1, p0)
	h := mktnLen(axis)
	if h < 1e-9 || segs < 3 {
		return
	}
	dir := mktnScale(axis, 1.0/h)
	u, v := mktnBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	radDir := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mktnAdd(mktnScale(u, ca), mktnScale(v, sa))
		radDir[i] = rd
		ring0[i] = mktnAdd(p0, mktnScale(rd, r0))
		ring1[i] = mktnAdd(p1, mktnScale(rd, r1))
	}

	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		n0 := mktnNorm(mktnAdd(radDir[i], mktnScale(dir, slope)))
		n1 := mktnNorm(mktnAdd(radDir[j], mktnScale(dir, slope)))
		u0 := float32(float64(i) / float64(segs) * uvScale)
		u1 := float32(float64(i+1) / float64(segs) * uvScale)
		v1 := float32(h * uvScale)

		base := uint32(len(b.pos))
		b.pos = append(b.pos,
			mktnToVec3(ring0[i]),
			mktnToVec3(ring0[j]),
			mktnToVec3(ring1[j]),
			mktnToVec3(ring1[i]),
		)
		b.nrm = append(b.nrm,
			mktnToVec3(n0),
			mktnToVec3(n1),
			mktnToVec3(n1),
			mktnToVec3(n0),
		)
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u0, Y: v1},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
	}

	if cap0 && r0 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], uvScale)
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], uvScale)
		}
	}
}

// addTube sweeps a circular cross-section along a 3D polyline.
func (b *mktnMeshBuilder) AddTube(pts [][3]float64, radius float64, segs int, capStart, capEnd bool, uvScale float64) {
	if len(pts) < 2 || radius <= 1e-9 || segs < 3 {
		return
	}

	tangents := make([][3]float64, len(pts))
	for i := range pts {
		switch i {
		case 0:
			tangents[i] = mktnNorm(mktnSub(pts[1], pts[0]))
		case len(pts) - 1:
			tangents[i] = mktnNorm(mktnSub(pts[i], pts[i-1]))
		default:
			t0 := mktnNorm(mktnSub(pts[i], pts[i-1]))
			t1 := mktnNorm(mktnSub(pts[i+1], pts[i]))
			sum := mktnAdd(t0, t1)
			if mktnLen(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = mktnNorm(sum)
			}
		}
	}

	u, v := mktnBasis(tangents[0])
	rings := make([][][3]float64, len(pts))
	norms := make([][][3]float64, len(pts))
	dist := make([]float64, len(pts))

	for i, p := range pts {
		if i > 0 {
			dist[i] = dist[i-1] + mktnLen(mktnSub(p, pts[i-1]))
			// Parallel transport frame.
			t := tangents[i]
			u = mktnSub(u, mktnScale(t, mktnDot(u, t)))
			if mktnLen(u) < 1e-6 {
				u, v = mktnBasis(t)
			} else {
				u = mktnNorm(u)
				v = mktnNorm(mktnCross(t, u))
			}
		}
		rings[i] = make([][3]float64, segs)
		norms[i] = make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			rd := mktnAdd(mktnScale(u, math.Cos(ang)), mktnScale(v, math.Sin(ang)))
			norms[i][s] = mktnNorm(rd)
			rings[i][s] = mktnAdd(p, mktnScale(rd, radius))
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		v0 := float32(dist[i] * uvScale)
		v1 := float32(dist[i+1] * uvScale)
		for s := 0; s < segs; s++ {
			s1 := (s + 1) % segs
			u0 := float32(float64(s) / float64(segs) * uvScale)
			u1 := float32(float64(s+1) / float64(segs) * uvScale)
			base := uint32(len(b.pos))
			b.pos = append(b.pos,
				mktnToVec3(rings[i][s]),
				mktnToVec3(rings[i][s1]),
				mktnToVec3(rings[i+1][s1]),
				mktnToVec3(rings[i+1][s]),
			)
			b.nrm = append(b.nrm,
				mktnToVec3(norms[i][s]),
				mktnToVec3(norms[i][s1]),
				mktnToVec3(norms[i+1][s1]),
				mktnToVec3(norms[i+1][s]),
			)
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	if capStart {
		for s := 0; s < segs; s++ {
			s1 := (s + 1) % segs
			b.AddTri(pts[0], rings[0][s1], rings[0][s], uvScale)
		}
	}
	if capEnd {
		last := len(pts) - 1
		for s := 0; s < segs; s++ {
			s1 := (s + 1) % segs
			b.AddTri(pts[last], rings[last][s], rings[last][s1], uvScale)
		}
	}
}

// addTorusRing appends a horizontal torus lying in the XZ plane around (cx, cy, cz).
func (b *mktnMeshBuilder) AddTorusRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, uvScale float64) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	for i := 0; i < majorSegs; i++ {
		i1 := (i + 1) % majorSegs
		th0 := 2 * math.Pi * float64(i) / float64(majorSegs)
		th1 := 2 * math.Pi * float64(i1) / float64(majorSegs)
		c0, s0 := math.Cos(th0), math.Sin(th0)
		c1, s1 := math.Cos(th1), math.Sin(th1)

		for j := 0; j < minorSegs; j++ {
			j1 := (j + 1) % minorSegs
			ph0 := 2 * math.Pi * float64(j) / float64(minorSegs)
			ph1 := 2 * math.Pi * float64(j1) / float64(minorSegs)

			pt := func(c, s, ph float64) ([3]float64, [3]float64) {
				cp, sp := math.Cos(ph), math.Sin(ph)
				rad := majorR + minorR*cp
				p := [3]float64{cx + rad*c, cy + minorR*sp, cz + rad*s}
				n := mktnNorm([3]float64{cp * c, sp, cp * s})
				return p, n
			}

			p00, n00 := pt(c0, s0, ph0)
			p10, n10 := pt(c1, s1, ph0)
			p11, n11 := pt(c1, s1, ph1)
			p01, n01 := pt(c0, s0, ph1)

			u0 := float32(float64(i) / float64(majorSegs) * uvScale)
			u1 := float32(float64(i+1) / float64(majorSegs) * uvScale)
			v0 := float32(float64(j) / float64(minorSegs) * uvScale)
			v1 := float32(float64(j+1) / float64(minorSegs) * uvScale)

			base := uint32(len(b.pos))
			b.pos = append(b.pos, mktnToVec3(p00), mktnToVec3(p01), mktnToVec3(p11), mktnToVec3(p10))
			b.nrm = append(b.nrm, mktnToVec3(n00), mktnToVec3(n01), mktnToVec3(n11), mktnToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and I/O helpers
// -----------------------------------------------------------------------------

type mktnRNG struct {
	state uint64
}

func mktnNewRNG(seed int64) *mktnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mktnRNG{state: s}
}

func (r *mktnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mktnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mktnRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mktnAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mktnSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mktnScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mktnDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mktnCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mktnLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mktnNorm(a [3]float64) [3]float64 {
	l := mktnLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mktnBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mktnDot(dir, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u = mktnNorm(mktnCross(ref, dir))
	v = mktnNorm(mktnCross(dir, u))
	return u, v
}

func mktnToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mktnPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func mktnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mktnIsNonNegFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func mktnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mktnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mktnCleanZero(v[0]), mktnCleanZero(v[1]), mktnCleanZero(v[2])}
}

func mktnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mktnSRGBToLinear(float64(r) / 255.0),
		mktnSRGBToLinear(float64(g) / 255.0),
		mktnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mktnSRGBToLinear(c float64) float64 {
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

func mktnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshkitchen-*.tmp")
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
