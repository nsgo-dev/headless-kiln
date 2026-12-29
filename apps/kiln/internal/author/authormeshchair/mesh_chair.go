package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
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
	mchrDefaultStyle      = "tavern"
	mchrDefaultWidth      = 0.50
	mchrDefaultDepth      = 0.50
	mchrDefaultSeatHeight = 0.46
	mchrDefaultBackHeight = 0.95
	mchrDefaultSeed       = int64(1)

	mchrMinDimension = 0.15
	mchrMaxDimension = 4.0
)

// MeshChairOptions configures BuildMeshChair and WriteMeshChairGLB.
type MeshChairOptions struct {
	// Style selects the chair archetype: tavern, stool, throne, armchair, or scifi.
	Style string
	// Width is the seat footprint width along X in meters (default 0.50).
	Width float64
	// Depth is the seat footprint depth along Z in meters (default 0.50).
	Depth float64
	// SeatHeight is the seat top height above Y=0 in meters (default 0.46).
	SeatHeight float64
	// BackHeight is the total chair height including backrest in meters (default 0.95).
	BackHeight float64
	// Armrests overrides whether armrests are generated; nil uses the style default
	// (false for tavern/stool, true for throne/armchair/scifi).
	Armrests *bool
	// Cushion overrides whether an upholstered cushion submesh is generated; nil uses
	// the style default (false for tavern/stool, true for throne/armchair/scifi).
	Cushion *bool
	// FrameColor is an optional #RRGGBB sRGB hex override for the primary frame material.
	FrameColor string
	// CushionColor is an optional #RRGGBB sRGB hex override for the upholstery/cushion material.
	CushionColor string
	// AccentColor is an optional #RRGGBB sRGB hex override for trim, metal, or emissive accents.
	AccentColor string
	// Seed controls deterministic procedural variation (default 1).
	Seed int64
}

// DefaultMeshChairOptions returns the default procedural chair generator options.
func DefaultMeshChairOptions() MeshChairOptions {
	return MeshChairOptions{
		Style:      mchrDefaultStyle,
		Width:      mchrDefaultWidth,
		Depth:      mchrDefaultDepth,
		SeatHeight: mchrDefaultSeatHeight,
		BackHeight: mchrDefaultBackHeight,
		Seed:       mchrDefaultSeed,
	}
}

// MeshChairReport summarizes a BuildMeshChair or WriteMeshChairGLB run.
type MeshChairReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	SeatHeight float64    `json:"seatHeight"`
	BackHeight float64    `json:"backHeight"`
	Armrests   bool       `json:"armrests"`
	Cushion    bool       `json:"cushion"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mchrMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type mchrNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	seatHeight float64
	backHeight float64
	armrests   bool
	cushion    bool
	frameMat   mchrMatSpec
	cushionMat mchrMatSpec
	accentMat  mchrMatSpec
	seed       int64
}

func mchrDefaultBoolForStyle(style string) bool {
	switch style {
	case "throne", "armchair", "scifi":
		return true
	default:
		return false
	}
}

func mchrStyleMaterials(style string) (frameHex, cushionHex, accentHex string, frameRough, frameMetal, cushRough, cushMetal, accRough, accMetal float32, accEmissiveScale float32) {
	switch style {
	case "tavern":
		return "#6b4423", "#8c3b2b", "#3a3d42", 0.78, 0.0, 0.88, 0.0, 0.45, 0.85, 0.0
	case "stool":
		return "#5c3a21", "#6e3226", "#b8924a", 0.72, 0.0, 0.65, 0.0, 0.32, 0.88, 0.0
	case "throne":
		return "#3d332c", "#7a1622", "#d4a63a", 0.68, 0.05, 0.85, 0.0, 0.25, 0.92, 0.0
	case "armchair":
		return "#5a3921", "#3e5c4e", "#b8924a", 0.65, 0.0, 0.90, 0.0, 0.35, 0.85, 0.0
	case "scifi":
		return "#2d333b", "#1e2329", "#22d3ee", 0.38, 0.78, 0.72, 0.12, 0.25, 0.20, 1.4
	default:
		return "#6b4423", "#8c3b2b", "#3a3d42", 0.78, 0.0, 0.88, 0.0, 0.45, 0.85, 0.0
	}
}

func mchrNormalizeOptions(opts MeshChairOptions) (mchrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchrDefaultStyle
	}
	switch style {
	case "tavern", "stool", "throne", "armchair", "scifi":
	default:
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: unsupported style %q (want tavern, stool, throne, armchair, or scifi)", opts.Style)
	}

	if !mchrIsFinite(opts.Width) || opts.Width < mchrMinDimension || opts.Width > mchrMaxDimension {
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: width must be in [%.2f, %.2f], got %v", mchrMinDimension, mchrMaxDimension, opts.Width)
	}
	if !mchrIsFinite(opts.Depth) || opts.Depth < mchrMinDimension || opts.Depth > mchrMaxDimension {
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: depth must be in [%.2f, %.2f], got %v", mchrMinDimension, mchrMaxDimension, opts.Depth)
	}
	if !mchrIsFinite(opts.SeatHeight) || opts.SeatHeight < mchrMinDimension || opts.SeatHeight > mchrMaxDimension {
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: seat-height must be in [%.2f, %.2f], got %v", mchrMinDimension, mchrMaxDimension, opts.SeatHeight)
	}
	if !mchrIsFinite(opts.BackHeight) || opts.BackHeight < mchrMinDimension || opts.BackHeight > mchrMaxDimension {
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: back-height must be in [%.2f, %.2f], got %v", mchrMinDimension, mchrMaxDimension, opts.BackHeight)
	}
	if style != "stool" && opts.BackHeight <= opts.SeatHeight+0.05 {
		return mchrNormalizedOpts{}, fmt.Errorf("gen mesh chair: back-height (%g) must exceed seat-height (%g) by at least 0.05m for style %q", opts.BackHeight, opts.SeatHeight, style)
	}

	armrests := mchrDefaultBoolForStyle(style)
	if opts.Armrests != nil {
		armrests = *opts.Armrests
	}
	cushion := mchrDefaultBoolForStyle(style)
	if opts.Cushion != nil {
		cushion = *opts.Cushion
	}

	defFrame, defCush, defAcc, fR, fM, cR, cM, aR, aM, aEm := mchrStyleMaterials(style)

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = defFrame
	}
	frameRGB, err := mchrParseHexRGBLinear(frameHex)
	if err != nil {
		return mchrNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	cushHex := strings.TrimSpace(opts.CushionColor)
	if cushHex == "" {
		cushHex = defCush
	}
	cushRGB, err := mchrParseHexRGBLinear(cushHex)
	if err != nil {
		return mchrNormalizedOpts{}, diag.Usagef("-cushion-color: %v", err)
	}

	accHex := strings.TrimSpace(opts.AccentColor)
	if accHex == "" {
		accHex = defAcc
	}
	accRGB, err := mchrParseHexRGBLinear(accHex)
	if err != nil {
		return mchrNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	var accEmissive math3d.Vec3
	if aEm > 0 {
		accEmissive = math3d.Vec3{
			X: float32(accRGB[0]) * aEm,
			Y: float32(accRGB[1]) * aEm,
			Z: float32(accRGB[2]) * aEm,
		}
	}

	backH := opts.BackHeight
	if style == "stool" {
		backH = opts.SeatHeight
	}

	return mchrNormalizedOpts{
		style:      style,
		width:      opts.Width,
		depth:      opts.Depth,
		seatHeight: opts.SeatHeight,
		backHeight: backH,
		armrests:   armrests,
		cushion:    cushion,
		frameMat: mchrMatSpec{
			name:      "chair_frame",
			color:     frameRGB,
			roughness: fR,
			metallic:  fM,
		},
		cushionMat: mchrMatSpec{
			name:      "chair_cushion",
			color:     cushRGB,
			roughness: cR,
			metallic:  cM,
		},
		accentMat: mchrMatSpec{
			name:      "chair_accent",
			color:     accRGB,
			roughness: aR,
			metallic:  aM,
			emissive:  accEmissive,
		},
		seed: opts.Seed,
	}, nil
}

// BuildMeshChair constructs a deterministic procedural chair scene model according to opts.
func BuildMeshChair(opts MeshChairOptions) (*scenemodel.Built, MeshChairReport, error) {
	cfg, err := mchrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChairReport{}, err
	}

	rng := mchrNewRNG(cfg.seed)
	frame := &mchrBuilder{}
	cushion := &mchrBuilder{}
	accent := &mchrBuilder{}

	switch cfg.style {
	case "tavern":
		mchrBuildTavern(cfg, rng, frame, cushion, accent)
	case "stool":
		mchrBuildStool(cfg, rng, frame, cushion, accent)
	case "throne":
		mchrBuildThrone(cfg, rng, frame, cushion, accent)
	case "armchair":
		mchrBuildArmchair(cfg, rng, frame, cushion, accent)
	case "scifi":
		mchrBuildSciFi(cfg, rng, frame, cushion, accent)
	}

	type mchrSlot struct {
		builder *mchrBuilder
		spec    mchrMatSpec
	}
	slots := []mchrSlot{
		{builder: frame, spec: cfg.frameMat},
		{builder: cushion, spec: cfg.cushionMat},
		{builder: accent, spec: cfg.accentMat},
	}

	// Ground the entire chair assembly so the lowest vertex sits exactly at Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.positions {
				sl.builder.positions[i].Y = mchrCleanZero32(sl.builder.positions[i].Y + shift)
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
		bMin       = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bMax       = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		nextID     uint32
	)

	for _, sl := range slots {
		if len(sl.builder.positions) == 0 || len(sl.builder.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.positions,
			Normals:   sl.builder.normals,
			UVs:       sl.builder.uvs,
			Indices:   sl.builder.indices,
		})
		_ = authorcore.GenerateGLTFAwareTangents(&mesh)

		for _, p := range mesh.Positions {
			bMin[0] = min(bMin[0], float64(p.X))
			bMin[1] = min(bMin[1], float64(p.Y))
			bMin[2] = min(bMin[2], float64(p.Z))
			bMax[0] = max(bMax[0], float64(p.X))
			bMax[1] = max(bMax[1], float64(p.Y))
			bMax[2] = max(bMax[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name: sl.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.spec.color[0]),
				Y: float32(sl.spec.color[1]),
				Z: float32(sl.spec.color[2]),
				W: 1.0,
			},
			Roughness: sl.spec.roughness,
			Metallic:  sl.spec.metallic,
			Emissive:  sl.spec.emissive,
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshChairReport{}, fmt.Errorf("gen mesh chair: style %q produced no geometry", cfg.style)
	}

	nodeName := "chair_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshChairReport{}, fmt.Errorf("gen mesh chair: build scene graph: %w", err)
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

	rep := MeshChairReport{
		Style:      cfg.style,
		Width:      cfg.width,
		Depth:      cfg.depth,
		SeatHeight: cfg.seatHeight,
		BackHeight: cfg.backHeight,
		Armrests:   cfg.armrests,
		Cushion:    cfg.cushion,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  matNames,
		BoundsMin:  mchrCleanVec3(bMin),
		BoundsMax:  mchrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshChairGLB generates a procedural chair mesh and writes it atomically to outPath.
func WriteMeshChairGLB(outPath string, opts MeshChairOptions) (MeshChairReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChairReport{}, errors.New("gen mesh chair: output path is required")
	}

	built, rep, err := BuildMeshChair(opts)
	if err != nil {
		return MeshChairReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChairReport{}, fmt.Errorf("gen mesh chair: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChairReport{}, fmt.Errorf("gen mesh chair: mkdir: %w", err)
	}
	if err := mchrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChairReport{}, fmt.Errorf("gen mesh chair: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style builders
// ---------------------------------------------------------------------------

// mchrBuildTavern builds a classic medieval wooden ladder-back tavern chair.
func mchrBuildTavern(cfg mchrNormalizedOpts, rng *mchrRNG, frame, cushion, accent *mchrBuilder) {
	w, d := cfg.width, cfg.depth
	seatH, backH := cfg.seatHeight, cfg.backHeight
	seatThick := mchrClamp64(seatH*0.095, 0.03, 0.065)
	seatBottom := seatH - seatThick

	splay := 0.015 + rng.RangeFloat(0, 0.012)
	legR := mchrClamp64(min(w, d)*0.048, 0.018, 0.036)
	insetX := w*0.5 - legR*1.4
	insetZ := d*0.5 - legR*1.4

	// Four braced tapered legs.
	legCorners := [4][2]float64{
		{-1, 1},  // front-left
		{1, 1},   // front-right
		{-1, -1}, // rear-left
		{1, -1},  // rear-right
	}
	var topPts, botPts [4][3]float64
	for i, c := range legCorners {
		topPts[i] = [3]float64{c[0] * insetX, seatBottom + seatThick*0.2, c[1] * insetZ}
		botPts[i] = [3]float64{c[0] * (insetX + splay), 0, c[1] * (insetZ + splay)}
		frame.AddTaperedCylinder(botPts[i], topPts[i], legR*0.82, legR, 8, true, true)
	}

	// Horizontal stretcher rungs bracing the legs.
	sideFrac := 0.30 + rng.RangeFloat(-0.03, 0.03)
	frontFrac := 0.38 + rng.RangeFloat(-0.03, 0.03)
	rungR := legR * 0.56
	// Left & right stretchers.
	frame.AddTaperedCylinder(mchrLerp3(botPts[0], topPts[0], sideFrac), mchrLerp3(botPts[2], topPts[2], sideFrac), rungR, rungR, 6, true, true)
	frame.AddTaperedCylinder(mchrLerp3(botPts[1], topPts[1], sideFrac), mchrLerp3(botPts[3], topPts[3], sideFrac), rungR, rungR, 6, true, true)
	// Front & rear stretchers.
	frame.AddTaperedCylinder(mchrLerp3(botPts[0], topPts[0], frontFrac), mchrLerp3(botPts[1], topPts[1], frontFrac), rungR, rungR, 6, true, true)
	frame.AddTaperedCylinder(mchrLerp3(botPts[2], topPts[2], sideFrac), mchrLerp3(botPts[3], topPts[3], sideFrac), rungR, rungR, 6, true, true)

	// Under-seat apron rails.
	apronH := seatThick * 1.15
	apronY := seatBottom - apronH*0.45
	apronT := legR * 0.9
	frame.AddBox(0, apronY, insetZ, insetX*2, apronH, apronT)
	frame.AddBox(0, apronY, -insetZ, insetX*2, apronH, apronT)
	frame.AddBox(-insetX, apronY, 0, apronT, apronH, insetZ*2)
	frame.AddBox(insetX, apronY, 0, apronT, apronH, insetZ*2)

	// Thick plank seat (3 beveled planks across Z).
	plankCount := 3
	gap := 0.004
	plankD := (d - float64(plankCount-1)*gap) / float64(plankCount)
	bevel := min(seatThick*0.22, 0.008)
	for i := 0; i < plankCount; i++ {
		pz := -d*0.5 + plankD*0.5 + float64(i)*(plankD+gap)
		frame.AddBeveledBox(0, seatBottom+seatThick*0.5, pz, w, seatThick, plankD, bevel)
	}

	// Forged iron corner studs along seat apron.
	studSize := legR * 0.45
	for _, sx := range []float64{-insetX, insetX} {
		accent.AddBox(sx, apronY, insetZ+apronT*0.55, studSize, studSize, studSize*0.5)
	}

	// Rear backrest stiles extending above the seat with slight recline.
	recline := 0.045 + rng.RangeFloat(0, 0.02)
	stileTopY := backH - legR*0.6
	for _, sx := range []float64{-insetX, insetX} {
		p0 := [3]float64{sx, seatH - seatThick*0.3, -insetZ}
		p1 := [3]float64{sx, stileTopY, -insetZ - recline}
		frame.AddTaperedCylinder(p0, p1, legR*0.95, legR*0.85, 8, true, true)
		// Carved finial cap on top of each stile.
		frame.AddBeveledBox(p1[0], backH-legR*0.5, p1[2], legR*2.0, legR*1.4, legR*2.0, legR*0.35)
	}

	// Horizontal ladder-back slats (3 slats).
	slatCount := 3
	spanH := backH - seatH
	slatH := mchrClamp64(spanH*0.16, 0.045, 0.11)
	slatT := legR * 0.72
	slatW := insetX*2 - legR*0.4
	for i := 0; i < slatCount; i++ {
		frac := 0.24 + float64(i)*0.27
		if frac > 0.86 {
			frac = 0.86
		}
		sy := seatH + spanH*frac
		sz := -insetZ - recline*frac
		tilt := math.Atan2(recline, spanH)
		up := [3]float64{0, math.Cos(tilt), -math.Sin(tilt)}
		fwd := [3]float64{0, math.Sin(tilt), math.Cos(tilt)}
		frame.AddOrientedBox([3]float64{0, sy, sz}, [3]float64{slatW * 0.5, slatH * 0.5, slatT * 0.5}, [3]float64{1, 0, 0}, up, fwd)
		// Forged iron rivets at slat ends.
		accent.AddBox(-slatW*0.46, sy, sz+slatT*0.55, studSize*0.7, studSize*0.7, studSize*0.4)
		accent.AddBox(slatW*0.46, sy, sz+slatT*0.55, studSize*0.7, studSize*0.7, studSize*0.4)
	}

	// Optional wooden armrests.
	if cfg.armrests {
		armY := seatH + mchrClamp64(spanH*0.38, 0.14, 0.24)
		armT := legR * 1.15
		armW := legR * 1.65
		armZ0 := -insetZ - recline*((armY-seatH)/spanH)
		armZ1 := insetZ * 0.88
		armLen := armZ1 - armZ0
		for _, sx := range []float64{-insetX, insetX} {
			frame.AddBeveledBox(sx, armY, (armZ0+armZ1)*0.5, armW, armT, armLen, armT*0.25)
			frame.AddTaperedCylinder([3]float64{sx, seatH, armZ1 - armW*0.35}, [3]float64{sx, armY - armT*0.4, armZ1 - armW*0.35}, legR*0.72, legR*0.65, 8, true, true)
		}
	}

	// Optional upholstered seat cushion.
	if cfg.cushion {
		cushH := mchrClamp64(seatThick*1.1, 0.035, 0.07)
		cushW := w * 0.86
		cushD := d * 0.82
		cushion.AddBeveledBox(0, seatH+cushH*0.5, d*0.03, cushW, cushH, cushD, min(cushH*0.35, 0.018))
	}
}

// mchrBuildStool builds a round 3- or 4-legged pub/bar stool with beveled seat and radial rungs.
func mchrBuildStool(cfg mchrNormalizedOpts, rng *mchrRNG, frame, cushion, accent *mchrBuilder) {
	radius := 0.5 * min(cfg.width, cfg.depth)
	seatH := cfg.seatHeight
	seatThick := mchrClamp64(seatH*0.09, 0.03, 0.065)
	seatBottom := seatH - seatThick

	// Deterministic 4-legged (odd seed) or 3-legged (even seed) pub stool.
	legCount := 4
	if cfg.seed%2 == 0 {
		legCount = 3
	}

	topRingR := radius * 0.64
	splay := radius * (0.24 + rng.RangeFloat(0, 0.08))
	botRingR := topRingR + splay
	legR := mchrClamp64(radius*0.105, 0.016, 0.034)
	phase := math.Pi / float64(legCount)

	// Beveled circular wooden seat via lathe.
	bev := min(seatThick*0.28, 0.012)
	seatProfile := [][2]float64{
		{0, seatBottom},
		{radius - bev, seatBottom},
		{radius, seatBottom + bev},
		{radius, seatH - bev},
		{radius - bev, seatH},
		{0, seatH},
	}
	frame.AddLathe(0, 0, seatProfile, 24)

	// Under-seat mounting apron ring.
	apronH := seatThick * 0.8
	apronProfile := [][2]float64{
		{0, seatBottom - apronH},
		{topRingR + legR*0.6, seatBottom - apronH},
		{topRingR + legR*0.6, seatBottom},
		{0, seatBottom},
	}
	frame.AddLathe(0, 0, apronProfile, 16)

	// Splayed tapered legs + radial stretcher rungs.
	rungFrac := 0.30 + rng.RangeFloat(-0.03, 0.03)
	rungR := legR * 0.58
	rungY := seatBottom * rungFrac
	ringPts := make([][3]float64, legCount)

	for i := 0; i < legCount; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := [3]float64{botRingR * ca, 0, botRingR * sa}
		pTop := [3]float64{topRingR * ca, seatBottom + seatThick*0.15, topRingR * sa}
		frame.AddTaperedCylinder(pBot, pTop, legR*0.78, legR, 8, true, true)

		pMid := mchrLerp3(pBot, pTop, rungFrac)
		ringPts[i] = pMid
		// Radial spoke to center hub.
		frame.AddTaperedCylinder([3]float64{0, rungY, 0}, pMid, rungR*0.9, rungR, 6, true, true)
	}
	// Center stretcher hub.
	frame.AddTaperedCylinder([3]float64{0, rungY - rungR*1.1, 0}, [3]float64{0, rungY + rungR*1.1, 0}, rungR*1.7, rungR*1.7, 10, true, true)

	// Metallic foot-rest ring connecting the legs.
	footRingSegs := 24
	footR := (botRingR*(1-rungFrac) + topRingR*rungFrac) * 1.03
	footTubeR := rungR * 0.72
	for i := 0; i < footRingSegs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(footRingSegs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(footRingSegs)
		p0 := [3]float64{footR * math.Cos(a0), rungY + rungR*0.35, footR * math.Sin(a0)}
		p1 := [3]float64{footR * math.Cos(a1), rungY + rungR*0.35, footR * math.Sin(a1)}
		accent.AddTaperedCylinder(p0, p1, footTubeR, footTubeR, 6, true, true)
	}

	// Optional low wrap-around pub stool rail armrests.
	if cfg.armrests {
		railH := mchrClamp64(radius*0.7, 0.12, 0.22)
		railR := radius * 0.92
		postR := legR * 0.65
		arcSegs := 10
		startAng := math.Pi * 0.15
		endAng := math.Pi * 0.85
		for i := 0; i < arcSegs; i++ {
			t0 := startAng + (endAng-startAng)*float64(i)/float64(arcSegs)
			t1 := startAng + (endAng-startAng)*float64(i+1)/float64(arcSegs)
			p0 := [3]float64{railR * math.Cos(t0), seatH + railH, -railR * math.Sin(t0)}
			p1 := [3]float64{railR * math.Cos(t1), seatH + railH, -railR * math.Sin(t1)}
			frame.AddTaperedCylinder(p0, p1, postR*1.15, postR*1.15, 8, true, true)
			if i == 0 || i == arcSegs/2 || i == arcSegs-1 {
				ang := t0
				if i == arcSegs-1 {
					ang = t1
				}
				base := [3]float64{railR * math.Cos(ang), seatH, -railR * math.Sin(ang)}
				top := [3]float64{railR * math.Cos(ang), seatH + railH, -railR * math.Sin(ang)}
				frame.AddTaperedCylinder(base, top, postR, postR, 8, true, true)
			}
		}
	}

	// Optional round upholstered cushion.
	if cfg.cushion {
		cushH := mchrClamp64(seatThick*1.35, 0.04, 0.085)
		cushR := radius * 0.93
		cBev := min(cushH*0.42, 0.024)
		cushProfile := [][2]float64{
			{0, seatH},
			{cushR, seatH},
			{cushR, seatH + cushH - cBev},
			{cushR - cBev*0.8, seatH + cushH},
			{0, seatH + cushH + cBev*0.18},
		}
		cushion.AddLathe(0, 0, cushProfile, 24)
	}
}

// mchrBuildThrone builds a high-backed ornate medieval/fantasy royal throne.
func mchrBuildThrone(cfg mchrNormalizedOpts, rng *mchrRNG, frame, cushion, accent *mchrBuilder) {
	w, d := cfg.width, cfg.depth
	seatH, backH := cfg.seatHeight, cfg.backHeight
	spanH := backH - seatH

	// Stepped stone/timber plinth base grounded at Y=0.
	step1H := mchrClamp64(seatH*0.14, 0.04, 0.09)
	step2H := mchrClamp64(seatH*0.12, 0.035, 0.08)
	frame.AddBeveledBox(0, step1H*0.5, 0, w*1.16, step1H, d*1.18, min(step1H*0.18, 0.012))
	frame.AddBeveledBox(0, step1H+step2H*0.5, -d*0.02, w*1.04, step2H, d*1.04, min(step2H*0.18, 0.010))
	// Gilded accent trim band around the upper plinth.
	accent.AddBox(0, step1H+step2H*0.5, d*0.50, w*1.05, step2H*0.28, 0.014)

	// Heavy seat pedestal box and carved corner pillars.
	baseTop := step1H + step2H
	seatSlabH := mchrClamp64(seatH*0.14, 0.045, 0.09)
	seatBottom := seatH - seatSlabH
	frame.AddBox(0, (baseTop+seatBottom)*0.5, -d*0.02, w*0.86, seatBottom-baseTop, d*0.84)

	colR := mchrClamp64(min(w, d)*0.075, 0.026, 0.055)
	cx := w * 0.46
	cz := d * 0.44
	for _, sx := range []float64{-cx, cx} {
		for _, sz := range []float64{-cz, cz} {
			frame.AddTaperedCylinder([3]float64{sx, baseTop, sz}, [3]float64{sx, seatH, sz}, colR*1.08, colR, 10, true, true)
		}
	}

	// Heavy seat slab.
	frame.AddBeveledBox(0, seatBottom+seatSlabH*0.5, 0, w*1.02, seatSlabH, d*1.02, min(seatSlabH*0.22, 0.014))

	// High-backed ornate backrest slab & flanking gothic pillars.
	backT := mchrClamp64(d*0.13, 0.045, 0.095)
	backZ := -d * 0.44
	crestH := mchrClamp64(spanH*0.22, 0.08, 0.22)
	mainBackH := spanH - crestH
	frame.AddBeveledBox(0, seatH+mainBackH*0.5, backZ, w*0.92, mainBackH, backT, min(backT*0.22, 0.014))

	// Flanking backrest columns topped with gilded finials.
	finialR := colR * (0.95 + rng.RangeFloat(-0.06, 0.06))
	for _, sx := range []float64{-w * 0.46, w * 0.46} {
		frame.AddTaperedCylinder([3]float64{sx, seatH, backZ}, [3]float64{sx, seatH + mainBackH, backZ}, colR, colR*0.88, 10, true, true)
		// Gilded collar + finial spire.
		accent.AddTaperedCylinder([3]float64{sx, seatH + mainBackH, backZ}, [3]float64{sx, seatH + mainBackH + crestH*0.35, backZ}, finialR*1.15, finialR*0.85, 10, true, true)
		accent.AddTaperedCylinder([3]float64{sx, seatH + mainBackH + crestH*0.35, backZ}, [3]float64{sx, seatH + mainBackH + crestH*0.78, backZ}, finialR*0.85, finialR*0.12, 10, true, true)
	}

	// Crowned finial arch top centered at backH.
	crownBaseY := seatH + mainBackH
	frame.AddBeveledBox(0, crownBaseY+crestH*0.25, backZ, w*0.66, crestH*0.5, backT*0.92, min(backT*0.2, 0.012))
	// Central gilded crown crest + spire reaching backH.
	accent.AddBeveledBox(0, crownBaseY+crestH*0.55, backZ, w*0.36, crestH*0.34, backT*0.78, min(backT*0.18, 0.01))
	accent.AddTaperedCylinder([3]float64{0, crownBaseY + crestH*0.68, backZ}, [3]float64{0, backH, backZ}, colR*0.95, colR*0.14, 10, true, true)

	// Carved armrests with front support columns & gilded boss endcaps.
	if cfg.armrests {
		armH := mchrClamp64(spanH*0.36, 0.16, 0.28)
		armY := seatH + armH
		armW := mchrClamp64(w*0.15, 0.055, 0.11)
		armT := mchrClamp64(armH*0.24, 0.038, 0.068)
		armLen := d * 0.88
		armCZ := backZ + armLen*0.5
		for _, sx := range []float64{-w * 0.46, w * 0.46} {
			frame.AddBeveledBox(sx, armY, armCZ, armW, armT, armLen, min(armT*0.25, 0.012))
			// Front carved support column.
			frontZ := backZ + armLen - armW*0.45
			frame.AddTaperedCylinder([3]float64{sx, seatH, frontZ}, [3]float64{sx, armY - armT*0.45, frontZ}, colR*0.9, colR*0.8, 10, true, true)
			// Gilded armrest endcap boss.
			accent.AddTaperedCylinder([3]float64{sx, armY, backZ + armLen + 0.002}, [3]float64{sx, armY, backZ + armLen + armT*0.45}, armT*0.42, armT*0.22, 10, true, true)
		}
	}

	// Plush royal velvet seat and backrest cushions.
	if cfg.cushion {
		cushH := mchrClamp64(seatSlabH*1.05, 0.045, 0.085)
		cushW := w * 0.78
		cushD := d * 0.78
		cushion.AddBeveledBox(0, seatH+cushH*0.5, d*0.04, cushW, cushH, cushD, min(cushH*0.35, 0.02))

		// Backrest velvet panel.
		backPadT := mchrClamp64(backT*0.55, 0.025, 0.055)
		backPadH := mainBackH * 0.82
		cushion.AddBeveledBox(0, seatH+cushH*0.6+backPadH*0.5, backZ+backT*0.5+backPadT*0.45, w*0.72, backPadH, backPadT, min(backPadT*0.32, 0.016))
		// Gilded medallion emblem on upper backrest.
		accent.AddTaperedCylinder([3]float64{0, seatH + mainBackH*0.84, backZ + backT*0.5 + backPadT*0.85}, [3]float64{0, seatH + mainBackH*0.84, backZ + backT*0.5 + backPadT*1.12}, colR*0.85, colR*0.65, 12, true, true)
	}
}

// mchrBuildArmchair builds a cozy padded lounge/study armchair with rolled armrests and tapered legs.
func mchrBuildArmchair(cfg mchrNormalizedOpts, rng *mchrRNG, frame, cushion, accent *mchrBuilder) {
	w, d := cfg.width, cfg.depth
	seatH, backH := cfg.seatHeight, cfg.backHeight
	spanH := backH - seatH

	legH := mchrClamp64(seatH*0.36, 0.10, 0.22)
	legR := mchrClamp64(min(w, d)*0.052, 0.018, 0.036)
	splay := 0.018 + rng.RangeFloat(0, 0.01)
	lx := w * 0.42
	lz := d * 0.40

	// Short tapered wooden legs with brass caster tips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := [3]float64{sx * (lx + splay), 0, sz * (lz + splay)}
			pMid := [3]float64{sx * (lx + splay*0.78), legH * 0.22, sz * (lz + splay*0.78)}
			pTop := [3]float64{sx * lx, legH + 0.01, sz * lz}
			accent.AddTaperedCylinder(pBot, pMid, legR*0.68, legR*0.76, 8, true, true)
			frame.AddTaperedCylinder(pMid, pTop, legR*0.76, legR*1.05, 8, true, true)
		}
	}

	// Upholstered lower base deck box.
	cushH := mchrClamp64(seatH*0.26, 0.075, 0.15)
	deckTop := seatH - cushH
	if deckTop < legH+0.04 {
		deckTop = legH + 0.04
		cushH = seatH - deckTop
	}
	deckH := deckTop - legH
	frame.AddBeveledBox(0, legH+deckH*0.5, 0, w*0.96, deckH, d*0.94, min(deckH*0.16, 0.015))

	// Decorative brass tack strip along the lower front apron.
	tackCount := 7
	tackR := mchrClamp64(w*0.012, 0.005, 0.01)
	for i := 0; i < tackCount; i++ {
		tx := -w*0.38 + float64(i)*(w*0.76)/float64(tackCount-1)
		accent.AddTaperedCylinder([3]float64{tx, legH + deckH*0.35, d * 0.47}, [3]float64{tx, legH + deckH*0.35, d*0.47 + tackR*0.9}, tackR, tackR*0.6, 8, true, true)
	}

	// Plush seat cushion (uses cushion submesh if enabled, otherwise frame).
	seatTarget := frame
	if cfg.cushion {
		seatTarget = cushion
	}
	seatInnerW := w * 0.80
	if !cfg.armrests {
		seatInnerW = w * 0.94
	}
	seatTarget.AddBeveledBox(0, deckTop+cushH*0.5, d*0.03, seatInnerW, cushH, d*0.84, min(cushH*0.38, 0.032))

	// Angled upholstered backrest reclined smoothly toward -Z.
	recline := mchrClamp64(d*0.18, 0.06, 0.14)
	backT := mchrClamp64(d*0.20, 0.07, 0.14)
	backY0 := deckTop + cushH*0.3
	backY1 := backH
	backMidY := (backY0 + backY1) * 0.5
	backLen := math.Hypot(backY1-backY0, recline)
	tilt := math.Atan2(recline, backY1-backY0)
	up := [3]float64{0, math.Cos(tilt), -math.Sin(tilt)}
	fwd := [3]float64{0, math.Sin(tilt), math.Cos(tilt)}
	backCenterZ := -d*0.36 - recline*0.45

	// Thin wooden back shell behind the upholstered backrest.
	frame.AddOrientedBox(
		[3]float64{0, backMidY, backCenterZ - backT*0.42},
		[3]float64{w * 0.45, backLen * 0.48, backT * 0.14},
		[3]float64{1, 0, 0}, up, fwd,
	)
	// Plush upholstered backrest cushion.
	seatTarget.AddOrientedBox(
		[3]float64{0, backMidY, backCenterZ + backT*0.06},
		[3]float64{seatInnerW * 0.5, backLen * 0.49, backT * 0.42},
		[3]float64{1, 0, 0}, up, fwd,
	)
	// Rounded top bolster across the headrest crest.
	bolsterR := backT * 0.46
	seatTarget.AddTaperedCylinder(
		[3]float64{-seatInnerW * 0.46, backH - bolsterR*0.65, -d*0.36 - recline*0.82},
		[3]float64{seatInnerW * 0.46, backH - bolsterR*0.65, -d*0.36 - recline*0.82},
		bolsterR, bolsterR, 12, true, true,
	)

	// Rolled/beveled padded armrests.
	if cfg.armrests {
		armH := mchrClamp64(spanH*0.44, 0.16, 0.28)
		armW := mchrClamp64(w*0.18, 0.065, 0.13)
		armTopY := seatH + armH
		rollR := armW * 0.56
		sideBodyH := armTopY - deckTop - rollR*0.5
		if sideBodyH < 0.04 {
			sideBodyH = 0.04
		}
		armZ0 := -d * 0.40
		armZ1 := d * 0.44
		armLen := armZ1 - armZ0
		for _, sx := range []float64{-w*0.5 + armW*0.5, w*0.5 - armW*0.5} {
			// Side wall panel.
			seatTarget.AddBeveledBox(sx, deckTop+sideBodyH*0.5, (armZ0+armZ1)*0.5, armW*0.92, sideBodyH, armLen, min(armW*0.2, 0.015))
			// Rolled cylindrical top bolster.
			seatTarget.AddTaperedCylinder(
				[3]float64{sx, armTopY - rollR*0.5, armZ0},
				[3]float64{sx, armTopY - rollR*0.5, armZ1},
				rollR, rollR, 12, true, true,
			)
			// Brass decorative front arm medallion.
			accent.AddTaperedCylinder(
				[3]float64{sx, armTopY - rollR*0.5, armZ1},
				[3]float64{sx, armTopY - rollR*0.5, armZ1 + 0.008},
				rollR*0.55, rollR*0.45, 10, true, true,
			)
		}
	}
}

// mchrBuildSciFi builds a futuristic bridge/cockpit command chair on a central swivel pedestal.
func mchrBuildSciFi(cfg mchrNormalizedOpts, rng *mchrRNG, frame, cushion, accent *mchrBuilder) {
	w, d := cfg.width, cfg.depth
	seatH, backH := cfg.seatHeight, cfg.backHeight
	spanH := backH - seatH

	// Central swivel pedestal base grounded at Y=0.
	baseR := min(w, d) * (0.48 + rng.RangeFloat(-0.02, 0.02))
	baseH := mchrClamp64(seatH*0.13, 0.04, 0.08)
	baseProfile := [][2]float64{
		{0, 0},
		{baseR, 0},
		{baseR * 0.96, baseH * 0.55},
		{baseR * 0.62, baseH},
		{0, baseH},
	}
	frame.AddLathe(0, 0, baseProfile, 16)

	// Glowing emissive ring embedded in pedestal base.
	ringProfile := [][2]float64{
		{baseR * 0.78, baseH * 0.70},
		{baseR * 0.88, baseH * 0.70},
		{baseR * 0.86, baseH * 0.84},
		{baseR * 0.78, baseH * 0.84},
		{baseR * 0.78, baseH * 0.70},
	}
	accent.AddLathe(0, 0, ringProfile, 16)

	// Central armored hydraulic swivel column + gimbal cradle.
	colR := mchrClamp64(min(w, d)*0.12, 0.042, 0.085)
	seatShellH := mchrClamp64(seatH*0.14, 0.045, 0.09)
	seatBottom := seatH - seatShellH
	frame.AddTaperedCylinder([3]float64{0, baseH * 0.85, 0}, [3]float64{0, seatBottom, 0}, colR*1.12, colR*0.88, 12, true, true)
	// Emissive collar band on the swivel column.
	colMidY := (baseH + seatBottom) * 0.52
	accent.AddTaperedCylinder([3]float64{0, colMidY - 0.012, 0}, [3]float64{0, colMidY + 0.012, 0}, colR*1.04, colR*1.04, 12, true, true)

	// Contoured armored bucket seat shell.
	frame.AddBeveledBox(0, seatBottom+seatShellH*0.5, 0, w*0.98, seatShellH, d*0.96, min(seatShellH*0.3, 0.018))
	// Raised thigh side bolsters.
	bolsterH := seatShellH * 0.85
	bolsterW := mchrClamp64(w*0.12, 0.04, 0.08)
	for _, sx := range []float64{-w * 0.44, w * 0.44} {
		frame.AddBeveledBox(sx, seatH+bolsterH*0.28, d*0.04, bolsterW, bolsterH, d*0.78, min(bolsterW*0.25, 0.012))
	}

	// Contoured armored backrest reclined backward.
	recline := mchrClamp64(d*0.20, 0.07, 0.16)
	backT := mchrClamp64(d*0.13, 0.045, 0.09)
	backY0 := seatH - seatShellH*0.3
	headH := mchrClamp64(spanH*0.24, 0.09, 0.18)
	torsoTopY := backH - headH*0.7
	torsoLen := math.Hypot(torsoTopY-backY0, recline)
	tilt := math.Atan2(recline, torsoTopY-backY0)
	up := [3]float64{0, math.Cos(tilt), -math.Sin(tilt)}
	fwd := [3]float64{0, math.Sin(tilt), math.Cos(tilt)}
	torsoMidY := (backY0 + torsoTopY) * 0.5
	torsoMidZ := -d*0.40 - recline*0.5

	// Main armored torso backplate.
	frame.AddOrientedBox(
		[3]float64{0, torsoMidY, torsoMidZ},
		[3]float64{w * 0.44, torsoLen * 0.5, backT * 0.46},
		[3]float64{1, 0, 0}, up, fwd,
	)
	// Angled side shoulder wings wrapping slightly forward.
	wingW := mchrClamp64(w*0.14, 0.045, 0.095)
	for _, side := range []float64{-1, 1} {
		wingRight := mchrNormalize3Arr([3]float64{math.Cos(0.35), 0, side * math.Sin(0.35)})
		wingFwdApprox := mchrNormalize3Arr([3]float64{-side * math.Sin(0.35), math.Sin(tilt), math.Cos(0.35) * math.Cos(tilt)})
		wingUp := mchrNormalize3Arr(mchrCross3Arr(wingFwdApprox, wingRight))
		wingFwd := mchrNormalize3Arr(mchrCross3Arr(wingRight, wingUp))
		frame.AddOrientedBox(
			[3]float64{side * (w*0.44 + wingW*0.32), torsoMidY + torsoLen*0.08, torsoMidZ + backT*0.42},
			[3]float64{wingW * 0.5, torsoLen * 0.38, backT * 0.34},
			wingRight, wingUp, wingFwd,
		)
	}

	// Sculpted headrest reaching backH.
	headCenterY := backH - headH*0.5
	headCenterZ := -d*0.40 - recline*0.95
	frame.AddBeveledBox(0, headCenterY, headCenterZ, w*0.52, headH, backT*0.95, min(backT*0.25, 0.016))

	// Emissive vertical spine accent strip on the rear of the backrest.
	accent.AddOrientedBox(
		[3]float64{0, torsoMidY, torsoMidZ - backT*0.52},
		[3]float64{w * 0.055, torsoLen * 0.38, backT * 0.10},
		[3]float64{1, 0, 0}, up, fwd,
	)

	// Ergonomic segmented seat & spine cushions.
	if cfg.cushion {
		padH := mchrClamp64(seatShellH*0.65, 0.028, 0.055)
		cushion.AddBeveledBox(0, seatH+padH*0.45, d*0.04, w*0.74, padH, d*0.78, min(padH*0.32, 0.014))
		// Segmented lumbar & upper back pads.
		for _, frac := range []float64{0.28, 0.66} {
			py := backY0 + (torsoTopY-backY0)*frac
			pz := -d*0.40 - recline*frac + backT*0.56
			cushion.AddOrientedBox(
				[3]float64{0, py, pz},
				[3]float64{w * 0.33, torsoLen * 0.16, backT * 0.28},
				[3]float64{1, 0, 0}, up, fwd,
			)
		}
		// Headrest cushion pad.
		cushion.AddBeveledBox(0, headCenterY, headCenterZ+backT*0.50, w*0.38, headH*0.70, backT*0.36, min(backT*0.18, 0.01))
	}

	// Side control-console armrests with glowing emissive interface strips.
	if cfg.armrests {
		armH := mchrClamp64(spanH*0.38, 0.15, 0.25)
		armY := seatH + armH
		armW := mchrClamp64(w*0.20, 0.07, 0.13)
		armT := mchrClamp64(armH*0.26, 0.038, 0.068)
		armLen := d * 0.84
		armCZ := d * 0.04
		for _, side := range []float64{-1, 1} {
			ax := side * (w*0.5 + armW*0.32)
			// Cantilevered support strut from under-seat shell.
			frame.AddTaperedCylinder(
				[3]float64{side * w * 0.38, seatBottom + seatShellH*0.4, -d * 0.14},
				[3]float64{ax, armY - armT*0.4, -d * 0.16},
				colR*0.45, colR*0.38, 8, true, true,
			)
			// Console housing.
			frame.AddBeveledBox(ax, armY, armCZ, armW, armT, armLen, min(armT*0.24, 0.012))
			// Emissive touch-console strip on top of each armrest.
			accent.AddBox(ax, armY+armT*0.52, armCZ+armLen*0.18, armW*0.62, armT*0.12, armLen*0.42)
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry builder primitives
// ---------------------------------------------------------------------------

type mchrBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mchrBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	u := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	v := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mchrNormalize3Arr(mchrCross3Arr(u, v))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	b.normals = append(b.normals, nv, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mchrBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	u := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	v := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	n := mchrNormalize3Arr(mchrCross3Arr(u, v))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.normals = append(b.normals, nv, nv, nv)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mchrBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{sx * 0.5, sy * 0.5, sz * 0.5},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
	)
}

func (b *mchrBuilder) AddOrientedBox(center, half, right, up, fwd [3]float64) {
	if half[0] <= 1e-6 || half[1] <= 1e-6 || half[2] <= 1e-6 {
		return
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + right[0]*sx*half[0] + up[0]*sy*half[1] + fwd[0]*sz*half[2],
			center[1] + right[1]*sx*half[0] + up[1]*sy*half[1] + fwd[1]*sz*half[2],
			center[2] + right[2]*sx*half[0] + up[2]*sy*half[1] + fwd[2]*sz*half[2],
		}
	}
	u00, u10, u11, u01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z (front)
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), u00, u10, u11, u01)
	// -Z (back)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), u00, u10, u11, u01)
	// +X (right)
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u00, u10, u11, u01)
	// -X (left)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), u00, u10, u11, u01)
	// +Y (top)
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), u00, u10, u11, u01)
	// -Y (bottom)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), u00, u10, u11, u01)
}

// addBeveledBox builds a closed, outward-normal chamfered box by lofting an octagonal
// cross-section across 4 vertical rings (bottom cap, lower bevel, upper bevel, top cap).
func (b *mchrBuilder) AddBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	maxB := min(sx, min(sy, sz)) * 0.42
	if bevel <= 1e-5 {
		b.AddBox(cx, cy, cz, sx, sy, sz)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ring := func(y, inset float64) [8][3]float64 {
		ix := hx - inset
		iz := hz - inset
		// 8-point chamfered rectangle in CCW order when viewed from +Y.
		c := bevel * 0.85
		if c > ix {
			c = ix * 0.5
		}
		if c > iz {
			c = iz * 0.5
		}
		return [8][3]float64{
			{cx - ix + c, cy + y, cz + iz},
			{cx + ix - c, cy + y, cz + iz},
			{cx + ix, cy + y, cz + iz - c},
			{cx + ix, cy + y, cz - iz + c},
			{cx + ix - c, cy + y, cz - iz},
			{cx - ix + c, cy + y, cz - iz},
			{cx - ix, cy + y, cz - iz + c},
			{cx - ix, cy + y, cz + iz - c},
		}
	}

	r0 := ring(-hy, bevel)
	r1 := ring(-hy+bevel, 0)
	r2 := ring(hy-bevel, 0)
	r3 := ring(hy, bevel)
	rings := [4][8][3]float64{r0, r1, r2, r3}

	// Side bands between consecutive rings.
	for ri := 0; ri < 3; ri++ {
		v0 := float64(ri) / 3.0
		v1 := float64(ri+1) / 3.0
		for i := 0; i < 8; i++ {
			j := (i + 1) % 8
			u0 := float64(i) / 8.0
			u1 := float64(i+1) / 8.0
			b.AddQuad(
				rings[ri][i], rings[ri][j], rings[ri+1][j], rings[ri+1][i],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}

	// Top cap (+Y).
	topCenter := [3]float64{cx, cy + hy, cz}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		b.AddTri(topCenter, r3[i], r3[j], [2]float64{0.5, 0.5}, [2]float64{float64(i) / 8.0, 1}, [2]float64{float64(i+1) / 8.0, 1})
	}
	// Bottom cap (-Y).
	botCenter := [3]float64{cx, cy - hy, cz}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		b.AddTri(botCenter, r0[j], r0[i], [2]float64{0.5, 0.5}, [2]float64{float64(i+1) / 8.0, 0}, [2]float64{float64(i) / 8.0, 0})
	}
}

// addTaperedCylinder builds a cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (b *mchrBuilder) AddTaperedCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	up := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(up[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := mchrNormalize3Arr(mchrCross3Arr(up, ref))
	fwd := mchrNormalize3Arr(mchrCross3Arr(right, up))

	slope := (r0 - r1) / length
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	sideNorms := make([][3]float64, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			right[0]*ca + fwd[0]*sa,
			right[1]*ca + fwd[1]*sa,
			right[2]*ca + fwd[2]*sa,
		}
		ring0[i] = [3]float64{p0[0] + rad[0]*r0, p0[1] + rad[1]*r0, p0[2] + rad[2]*r0}
		ring1[i] = [3]float64{p1[0] + rad[0]*r1, p1[1] + rad[1]*r1, p1[2] + rad[2]*r1}
		sideNorms[i] = mchrNormalize3Arr([3]float64{
			rad[0] + up[0]*slope,
			rad[1] + up[1]*slope,
			rad[2] + up[2]*slope,
		})
	}

	// Smooth-normal side surface.
	base := uint32(len(b.positions))
	for i := 0; i <= segs; i++ {
		idx := i % segs
		u := float32(i) / float32(segs)
		n := math3d.Vec3{X: float32(sideNorms[idx][0]), Y: float32(sideNorms[idx][1]), Z: float32(sideNorms[idx][2])}
		b.positions = append(b.positions,
			math3d.Vec3{X: float32(ring0[idx][0]), Y: float32(ring0[idx][1]), Z: float32(ring0[idx][2])},
			math3d.Vec3{X: float32(ring1[idx][0]), Y: float32(ring1[idx][1]), Z: float32(ring1[idx][2])},
		)
		b.normals = append(b.normals, n, n)
		b.uvs = append(b.uvs, math3d.Vec2{X: u, Y: 0}, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Check orientation: (ring0[i+1]-ring0[i]) x (ring1[i]-ring0[i]) should align with sideNorm.
		// With right x up = fwd, increasing ang moves from right toward fwd (CW around +up),
		// so (i0 -> i1 -> i3) has outward normal.
		b.indices = append(b.indices, i0, i1, i3, i0, i3, i2)
	}

	if cap0 && r0 > 1e-6 {
		nBot := math3d.Vec3{X: float32(-up[0]), Y: float32(-up[1]), Z: float32(-up[2])}
		cIdx := uint32(len(b.positions))
		b.positions = append(b.positions, math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])})
		b.normals = append(b.normals, nBot)
		b.uvs = append(b.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			b.positions = append(b.positions, math3d.Vec3{X: float32(ring0[i][0]), Y: float32(ring0[i][1]), Z: float32(ring0[i][2])})
			b.normals = append(b.normals, nBot)
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.indices = append(b.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(next))
		}
	}

	if cap1 && r1 > 1e-6 {
		nTop := math3d.Vec3{X: float32(up[0]), Y: float32(up[1]), Z: float32(up[2])}
		cIdx := uint32(len(b.positions))
		b.positions = append(b.positions, math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])})
		b.normals = append(b.normals, nTop)
		b.uvs = append(b.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			b.positions = append(b.positions, math3d.Vec3{X: float32(ring1[i][0]), Y: float32(ring1[i][1]), Z: float32(ring1[i][2])})
			b.normals = append(b.normals, nTop)
			b.uvs = append(b.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.indices = append(b.indices, cIdx, cIdx+1+uint32(next), cIdx+1+uint32(i))
		}
	}
}

// addLathe revolves a 2D profile (radius, y) from bottom to top around vertical axis (cx, cz).
func (b *mchrBuilder) AddLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for pi := 0; pi < len(profile)-1; pi++ {
		r0, y0 := profile[pi][0], profile[pi][1]
		r1, y1 := profile[pi+1][0], profile[pi+1][1]
		if math.Abs(r1-r0) < 1e-7 && math.Abs(y1-y0) < 1e-7 {
			continue
		}
		v0 := float64(pi) / float64(len(profile)-1)
		v1 := float64(pi+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			// Counter-clockwise when viewed from +Y: (cos a, -sin a) gives outward normals
			// when traversing from profile[pi] to profile[pi+1] going upward.
			c0, s0 := math.Cos(a0), -math.Sin(a0)
			c1, s1 := math.Cos(a1), -math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			switch {
			case r0 <= 1e-7:
				b.AddTri(p00, p11, p01, [2]float64{0.5, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			case r1 <= 1e-7:
				b.AddTri(p00, p10, p01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{0.5, v1})
			default:
				b.AddQuad(p00, p10, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, RNG & IO helpers
// ---------------------------------------------------------------------------

type mchrRNG struct {
	state uint64
}

func mchrNewRNG(seed int64) *mchrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchrRNG{state: s}
}

func (r *mchrRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mchrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mchrRNG) RangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func mchrParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mchrSRGBToLinear(r), mchrSRGBToLinear(g), mchrSRGBToLinear(b)}, nil
}

func mchrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mchrCross3Arr(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mchrNormalize3Arr(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mchrLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mchrClamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mchrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mchrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mchrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchair-*.tmp")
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
