package authormeshbook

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
	mchseDefaultPreset      = "classical"
	mchseDefaultLength      = 24.0
	mchseDefaultWidth       = 16.0
	mchseDefaultHeight      = 10.5
	mchseDefaultTowerHeight = 11.0
	mchseDefaultColumns     = 6
	mchseDefaultSteps       = 7
	mchseDefaultSegments    = 16
	mchseDefaultSeed        = int64(1)

	mchseMinColumns  = 2
	mchseMaxColumns  = 12
	mchseMinSteps    = 1
	mchseMaxSteps    = 16
	mchseMinSegments = 8
	mchseMaxSegments = 48
)

// MeshCourthouseOptions configures BuildCourthouse and WriteCourthouseGLB.
type MeshCourthouseOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	TowerHeight float64
	Columns     int
	Steps       int
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	TrimColor   string
	ClockColor  string
	GlassColor  string
}

// DefaultMeshCourthouseOptions returns the default civic courthouse generator options.
func DefaultMeshCourthouseOptions() MeshCourthouseOptions {
	return MeshCourthouseOptions{
		Preset:      mchseDefaultPreset,
		Length:      mchseDefaultLength,
		Width:       mchseDefaultWidth,
		Height:      mchseDefaultHeight,
		TowerHeight: mchseDefaultTowerHeight,
		Columns:     mchseDefaultColumns,
		Steps:       mchseDefaultSteps,
		Segments:    mchseDefaultSegments,
		Seed:        mchseDefaultSeed,
	}
}

// MeshCourthouseReport summarizes a BuildCourthouse or WriteCourthouseGLB run.
type MeshCourthouseReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	TowerHeight float64    `json:"towerHeight"`
	Columns     int        `json:"columns"`
	Steps       int        `json:"steps"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mchsePalette struct {
	stoneHex string
	roofHex  string
	trimHex  string
	clockHex string
	glassHex string

	stoneRough float32
	stoneMetal float32
	roofRough  float32
	roofMetal  float32
	trimRough  float32
	trimMetal  float32
	clockRough float32
	clockMetal float32
	glassRough float32
	glassMetal float32
}

func mchsePaletteForPreset(preset string) mchsePalette {
	switch preset {
	case "colonial":
		return mchsePalette{
			stoneHex:   "#9b3b2c",
			roofHex:    "#3c434a",
			trimHex:    "#eceae2",
			clockHex:   "#c59e48",
			glassHex:   "#2f4556",
			stoneRough: 0.84, stoneMetal: 0.02,
			roofRough: 0.78, roofMetal: 0.05,
			trimRough: 0.58, trimMetal: 0.02,
			clockRough: 0.30, clockMetal: 0.85,
			glassRough: 0.14, glassMetal: 0.12,
		}
	case "artdeco":
		return mchsePalette{
			stoneHex:   "#cec8bc",
			roofHex:    "#3e4248",
			trimHex:    "#ddd8cd",
			clockHex:   "#a8803c",
			glassHex:   "#283d4f",
			stoneRough: 0.76, stoneMetal: 0.02,
			roofRough: 0.68, roofMetal: 0.15,
			trimRough: 0.68, trimMetal: 0.04,
			clockRough: 0.28, clockMetal: 0.90,
			glassRough: 0.12, glassMetal: 0.18,
		}
	case "victorian":
		return mchsePalette{
			stoneHex:   "#9c7154",
			roofHex:    "#393d46",
			trimHex:    "#bfa182",
			clockHex:   "#bd9845",
			glassHex:   "#334659",
			stoneRough: 0.86, stoneMetal: 0.02,
			roofRough: 0.72, roofMetal: 0.12,
			trimRough: 0.80, trimMetal: 0.02,
			clockRough: 0.32, clockMetal: 0.84,
			glassRough: 0.14, glassMetal: 0.15,
		}
	case "courtroom":
		return mchsePalette{
			stoneHex:   "#5a2e1a",
			roofHex:    "#d8d1c4",
			trimHex:    "#7a4728",
			clockHex:   "#cfa748",
			glassHex:   "#e8d49a",
			stoneRough: 0.42, stoneMetal: 0.02,
			roofRough: 0.75, roofMetal: 0.02,
			trimRough: 0.46, trimMetal: 0.02,
			clockRough: 0.24, clockMetal: 0.92,
			glassRough: 0.18, glassMetal: 0.05,
		}
	default: // classical
		return mchsePalette{
			stoneHex:   "#d6cfc2",
			roofHex:    "#4c8574",
			trimHex:    "#e5dfd2",
			clockHex:   "#c8a24a",
			glassHex:   "#2e465c",
			stoneRough: 0.80, stoneMetal: 0.02,
			roofRough: 0.42, roofMetal: 0.65,
			trimRough: 0.72, trimMetal: 0.02,
			clockRough: 0.26, clockMetal: 0.88,
			glassRough: 0.12, glassMetal: 0.15,
		}
	}
}

type mchseNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	towerHeight float64
	columns     int
	steps       int
	segments    int
	seed        int64
	palette     mchsePalette
	stoneColor  [3]float64
	roofColor   [3]float64
	trimColor   [3]float64
	clockColor  [3]float64
	glassColor  [3]float64
}

func mchseNormalizeOptions(opts MeshCourthouseOptions) (mchseNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mchseDefaultPreset
	}
	switch preset {
	case "classical", "colonial", "artdeco", "victorian", "courtroom":
	default:
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: unsupported preset %q (want classical, colonial, artdeco, victorian, or courtroom)", opts.Preset)
	}

	if !mchseIsFinite(opts.Length) || opts.Length <= 0 {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: length must be finite and > 0, got %v", opts.Length)
	}
	if !mchseIsFinite(opts.Width) || opts.Width <= 0 {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: width must be finite and > 0, got %v", opts.Width)
	}
	if !mchseIsFinite(opts.Height) || opts.Height <= 0 {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: height must be finite and > 0, got %v", opts.Height)
	}
	if !mchseIsFinite(opts.TowerHeight) || opts.TowerHeight < 0 {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: tower-height must be finite and >= 0, got %v", opts.TowerHeight)
	}
	if opts.Columns < mchseMinColumns || opts.Columns > mchseMaxColumns {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: columns must be in [%d, %d], got %d", mchseMinColumns, mchseMaxColumns, opts.Columns)
	}
	if opts.Steps < mchseMinSteps || opts.Steps > mchseMaxSteps {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: steps must be in [%d, %d], got %d", mchseMinSteps, mchseMaxSteps, opts.Steps)
	}
	if opts.Segments < mchseMinSegments || opts.Segments > mchseMaxSegments {
		return mchseNormalizedOpts{}, fmt.Errorf("gen mesh courthouse: segments must be in [%d, %d], got %d", mchseMinSegments, mchseMaxSegments, opts.Segments)
	}

	pal := mchsePaletteForPreset(preset)
	resolve := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mchseParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := resolve(opts.StoneColor, pal.stoneHex, "stone-color")
	if err != nil {
		return mchseNormalizedOpts{}, err
	}
	roofColor, err := resolve(opts.RoofColor, pal.roofHex, "roof-color")
	if err != nil {
		return mchseNormalizedOpts{}, err
	}
	trimColor, err := resolve(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return mchseNormalizedOpts{}, err
	}
	clockColor, err := resolve(opts.ClockColor, pal.clockHex, "clock-color")
	if err != nil {
		return mchseNormalizedOpts{}, err
	}
	glassColor, err := resolve(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mchseNormalizedOpts{}, err
	}

	return mchseNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		towerHeight: opts.TowerHeight,
		columns:     opts.Columns,
		steps:       opts.Steps,
		segments:    opts.Segments,
		seed:        opts.Seed,
		palette:     pal,
		stoneColor:  stoneColor,
		roofColor:   roofColor,
		trimColor:   trimColor,
		clockColor:  clockColor,
		glassColor:  glassColor,
	}, nil
}

type mchseMaterials struct {
	stone *mchseSubmesh
	roof  *mchseSubmesh
	trim  *mchseSubmesh
	clock *mchseSubmesh
	glass *mchseSubmesh
}

// BuildCourthouse constructs a deterministic procedural courthouse or courtroom diorama model.
func BuildCourthouse(opts MeshCourthouseOptions) (*scenemodel.Built, MeshCourthouseReport, error) {
	cfg, err := mchseNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCourthouseReport{}, err
	}

	mats := &mchseMaterials{
		stone: &mchseSubmesh{},
		roof:  &mchseSubmesh{},
		trim:  &mchseSubmesh{},
		clock: &mchseSubmesh{},
		glass: &mchseSubmesh{},
	}
	rng := mchseNewRNG(cfg.seed)

	switch cfg.preset {
	case "classical":
		mchseBuildClassical(cfg, rng, mats)
	case "colonial":
		mchseBuildColonial(cfg, rng, mats)
	case "artdeco":
		mchseBuildArtDeco(cfg, rng, mats)
	case "victorian":
		mchseBuildVictorian(cfg, rng, mats)
	case "courtroom":
		mchseBuildCourtroom(cfg, rng, mats)
	}

	mchseGroundAll(mats)

	type partSpec struct {
		name  string
		mesh  *mchseSubmesh
		color [3]float64
		rough float32
		metal float32
	}
	specs := []partSpec{
		{"courthouse_structure", mats.stone, cfg.stoneColor, cfg.palette.stoneRough, cfg.palette.stoneMetal},
		{"courthouse_roof", mats.roof, cfg.roofColor, cfg.palette.roofRough, cfg.palette.roofMetal},
		{"courthouse_trim", mats.trim, cfg.trimColor, cfg.palette.trimRough, cfg.palette.trimMetal},
		{"courthouse_metal", mats.clock, cfg.clockColor, cfg.palette.clockRough, cfg.palette.clockMetal},
		{"courthouse_glass", mats.glass, cfg.glassColor, cfg.palette.glassRough, cfg.palette.glassMetal},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.WithArea(sp.mesh.positions, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sp.name,
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.rough,
				Metallic:  sp.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("courthouse")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCourthouseReport{}, fmt.Errorf("gen mesh courthouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"courthouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "courthouse",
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

	rep := MeshCourthouseReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		TowerHeight: cfg.towerHeight,
		Columns:     cfg.columns,
		Steps:       cfg.steps,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mchseCleanVec3(bMin),
		BoundsMax:   mchseCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteCourthouseGLB generates a procedural courthouse model and writes it atomically to outPath.
func WriteCourthouseGLB(outPath string, opts MeshCourthouseOptions) (MeshCourthouseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCourthouseReport{}, errors.New("gen mesh courthouse: output path is required")
	}

	built, rep, err := BuildCourthouse(opts)
	if err != nil {
		return MeshCourthouseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCourthouseReport{}, fmt.Errorf("gen mesh courthouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCourthouseReport{}, fmt.Errorf("gen mesh courthouse: mkdir: %w", err)
	}
	if err := mchseWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCourthouseReport{}, fmt.Errorf("gen mesh courthouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mchseGroundAll(mats *mchseMaterials) {
	all := []*mchseSubmesh{mats.stone, mats.roof, mats.trim, mats.clock, mats.glass}
	minY := math.Inf(1)
	for _, sm := range all {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	dy := float32(-minY)
	for _, sm := range all {
		for i := range sm.positions {
			sm.positions[i].Y += dy
		}
	}
}

// ============================================================================
// Preset 1: Neoclassical Domed County Courthouse with Clock Tower
// ============================================================================

func mchseBuildClassical(cfg mchseNormalizedOpts, rng *mchseRNG, mats *mchseMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(1.0, H*0.16)
	wallH := H - plinthH
	porticoD := math.Min(W*0.28, 4.4)
	porticoW := math.Min(L*0.56, math.Max(6.5, float64(cfg.columns)*1.85))
	frontZ := W * 0.5

	// Stepped rusticated granite/limestone plinth under main building and portico.
	mats.trim.AddBox(0, plinthH*0.5, 0, L+0.6, plinthH, W+0.6)
	mats.trim.AddBox(0, plinthH*0.5, frontZ+porticoD*0.5, porticoW+0.5, plinthH, porticoD+0.4)
	// Base molding band.
	mats.trim.AddBox(0, plinthH+0.12, 0, L+0.8, 0.24, W+0.8)

	// Broad front staircase leading up to portico deck.
	stairDepth := math.Max(2.2, float64(cfg.steps)*0.34)
	mchseAddStairs(mats.trim, mats.stone, 0, 0, frontZ+porticoD+0.2, porticoW*0.92, plinthH, stairDepth, cfg.steps)

	// Main limestone civic block.
	mats.stone.AddBox(0, plinthH+wallH*0.5, 0, L, wallH, W)

	// Rusticated corner pilasters and mid-level stringcourse.
	pilW := math.Max(0.55, L*0.032)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mats.trim.AddBox(sx*(L*0.5-pilW*0.35), plinthH+wallH*0.5, sz*(W*0.5-pilW*0.35), pilW, wallH, pilW)
		}
	}
	beltY := plinthH + wallH*0.48
	mats.trim.AddBox(0, beltY, 0, L+0.35, 0.28, W+0.35)

	// Projecting entablature cornice and parapet balustrade.
	corniceY := H
	mats.trim.AddBox(0, corniceY+0.22, 0, L+0.9, 0.44, W+0.9)
	mats.trim.AddBox(0, corniceY+0.55, 0, L+1.25, 0.22, W+1.25)
	// Parapet wall around roof edge.
	parapetH := math.Max(0.55, H*0.065)
	parapetT := 0.35
	mats.trim.AddBox(0, corniceY+0.66+parapetH*0.5, frontZ-parapetT*0.5, L+0.4, parapetH, parapetT)
	mats.trim.AddBox(0, corniceY+0.66+parapetH*0.5, -frontZ+parapetT*0.5, L+0.4, parapetH, parapetT)
	mats.trim.AddBox(-L*0.5+parapetT*0.5, corniceY+0.66+parapetH*0.5, 0, parapetT, parapetH, W-parapetT*2)
	mats.trim.AddBox(L*0.5-parapetT*0.5, corniceY+0.66+parapetH*0.5, 0, parapetT, parapetH, W-parapetT*2)

	// Portico columns, architrave, and triangular pediment.
	colZ := frontZ + porticoD - 0.55
	colBaseY := plinthH
	colH := wallH - 0.35
	colR := math.Min(0.42, (porticoW/float64(cfg.columns))*0.21)
	span := porticoW - 1.2
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -span*0.5 + t*span
		mchseAddClassicalColumn(mats.trim, cx, colBaseY, colZ, colR, colH, segs)
	}
	// Portico architrave & ceiling slab.
	entabY := colBaseY + colH
	mats.trim.AddBox(0, entabY+0.38, frontZ+porticoD*0.5, porticoW+0.55, 0.76, porticoD+0.55)
	// Triangular pediment.
	pedH := math.Max(1.6, porticoW*0.19)
	pedBaseY := entabY + 0.76
	mats.trim.addTriangularPrismZ(0, pedBaseY, frontZ+porticoD*0.5, porticoW+0.8, pedH, porticoD+0.55)
	// Recessed tympanum face & bronze justice medallion.
	mats.stone.addTriangularPrismZ(0, pedBaseY+0.12, frontZ+porticoD+0.12, porticoW*0.82, pedH*0.74, 0.24)
	mats.clock.AddCylinderZ(0, pedBaseY+pedH*0.36, frontZ+porticoD+0.22, frontZ+porticoD+0.38, pedH*0.20, pedH*0.18, segs, true, true)

	// Recessed bronze entrance portal on +Z behind portico.
	doorW := math.Min(3.4, porticoW*0.32)
	doorH := math.Min(wallH*0.44, 3.8)
	mchseAddPortalDoor(mats.trim, mats.clock, mats.glass, 0, plinthH, frontZ, 1, doorW, doorH, segs)

	// Symmetrical tall arched windows on front wings, rear, and sides.
	wingSpan := (L - porticoW) * 0.5
	winH1 := wallH * 0.34
	winW := math.Min(1.55, math.Max(0.95, L*0.062))
	yRow1 := plinthH + wallH*0.09
	yRow2 := plinthH + wallH*0.54
	if wingSpan > 2.2 {
		wingBays := mchseClampInt(int(wingSpan/2.8), 1, 4)
		for _, side := range []float64{-1, 1} {
			startX := side * (porticoW*0.5 + 0.6)
			endX := side * (L*0.5 - 0.9)
			for b := 0; b < wingBays; b++ {
				u := (float64(b) + 0.5) / float64(wingBays)
				wx := startX + (endX-startX)*u
				mchseAddArchedWindowZ(mats.trim, mats.glass, wx, yRow1, frontZ, 1, winW, winH1, segs)
				mchseAddArchedWindowZ(mats.trim, mats.glass, wx, yRow2, frontZ, 1, winW, winH1, segs)
			}
		}
	}
	// Rear facade windows.
	rearBays := mchseClampInt(cfg.columns+1, 3, 9)
	for b := 0; b < rearBays; b++ {
		u := (float64(b) + 0.5) / float64(rearBays)
		wx := -L*0.44 + u*L*0.88
		mchseAddArchedWindowZ(mats.trim, mats.glass, wx, yRow1, -frontZ, -1, winW, winH1, segs)
		mchseAddArchedWindowZ(mats.trim, mats.glass, wx, yRow2, -frontZ, -1, winW, winH1, segs)
	}
	// Side facade windows.
	sideBays := mchseClampInt(int(W/3.0), 2, 6)
	for _, sideX := range []float64{-1, 1} {
		xFace := sideX * L * 0.5
		for b := 0; b < sideBays; b++ {
			u := (float64(b) + 0.5) / float64(sideBays)
			wz := -W*0.42 + u*W*0.84
			mchseAddArchedWindowX(mats.trim, mats.glass, xFace, yRow1, wz, sideX, winW, winH1, segs)
			mchseAddArchedWindowX(mats.trim, mats.glass, xFace, yRow2, wz, sideX, winW, winH1, segs)
		}
	}

	// Hipped copper main roof.
	roofBaseY := corniceY + 0.66
	roofH := math.Max(1.6, W*0.14)
	mats.roof.addHipRoof(0, roofBaseY, 0, L-0.4, W-0.4, L*0.45, W*0.35, roofH)

	// Tall square central clock tower topped by a copper cupola dome & finial.
	if cfg.towerHeight > 0 {
		tH := cfg.towerHeight
		tBaseY := roofBaseY + roofH*0.55
		tW := math.Min(L, W) * 0.28
		tW = math.Max(3.2, math.Min(tW, 6.2))

		// Stage 1: square rusticated clock shaft.
		shaftH := tH * 0.50
		mats.stone.AddBox(0, tBaseY+shaftH*0.5, 0, tW, shaftH, tW)
		// Corner pilasters on tower.
		tp := tW * 0.13
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mats.trim.AddBox(sx*(tW*0.5-tp*0.35), tBaseY+shaftH*0.5, sz*(tW*0.5-tp*0.35), tp, shaftH, tp)
			}
		}
		// Tower cornice.
		mats.trim.AddBox(0, tBaseY+shaftH+0.18, 0, tW+0.65, 0.36, tW+0.65)

		// 4 gilded clock faces on N/S/E/W.
		clockY := tBaseY + shaftH*0.60
		clockR := tW * 0.28
		hourAng := rng.Float64() * 2 * math.Pi
		minAng := rng.Float64() * 2 * math.Pi
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, tW*0.5, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, -tW*0.5, -1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, tW*0.5, clockY, 0, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, -tW*0.5, clockY, 0, -1, clockR, segs, hourAng, minAng)

		// Stage 2: cylindrical colonnaded cupola drum.
		drumBaseY := tBaseY + shaftH + 0.36
		drumH := tH * 0.22
		drumR := tW * 0.38
		mats.stone.AddCylinder(0, drumBaseY, drumBaseY+drumH, 0, drumR*0.78, drumR*0.78, segs, true, true)
		mats.trim.AddCylinder(0, drumBaseY, drumBaseY+0.25, 0, drumR*1.06, drumR*1.02, segs, true, true)
		mats.trim.AddCylinder(0, drumBaseY+drumH-0.25, drumBaseY+drumH, 0, drumR*1.04, drumR*1.08, segs, true, true)
		cupolaCols := 8
		for i := 0; i < cupolaCols; i++ {
			ang := float64(i) * 2 * math.Pi / float64(cupolaCols)
			cx := math.Cos(ang) * drumR * 0.92
			cz := math.Sin(ang) * drumR * 0.92
			mats.trim.AddCylinder(cx, drumBaseY+0.25, drumBaseY+drumH-0.25, cz, drumR*0.09, drumR*0.08, 10, true, true)
		}

		// Stage 3: copper cupola dome + lantern + gilded finial spire.
		domeBaseY := drumBaseY + drumH
		domeH := tH * 0.18
		mats.roof.AddDome(0, domeBaseY, 0, drumR*1.02, domeH, drumR*1.02, segs, mchseClampInt(segs/2, 6, 16))
		lanternBaseY := domeBaseY + domeH*0.92
		lanternH := tH * 0.06
		mats.trim.AddCylinder(0, lanternBaseY, lanternBaseY+lanternH, 0, drumR*0.24, drumR*0.22, segs, true, true)
		finialBaseY := lanternBaseY + lanternH
		finialH := tH * 0.12
		mats.clock.AddDome(0, finialBaseY, 0, drumR*0.18, drumR*0.18, drumR*0.18, 12, 6)
		mats.clock.AddCylinder(0, finialBaseY+drumR*0.12, finialBaseY+finialH, 0, drumR*0.07, 0.02, 10, true, true)
	}
}

// ============================================================================
// Preset 2: 18th-Century Red-Brick Colonial Town-Square Courthouse
// ============================================================================

func mchseBuildColonial(cfg mchseNormalizedOpts, rng *mchseRNG, mats *mchseMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(0.85, H*0.11)
	wallH := H - plinthH
	frontZ := W * 0.5

	// Stone foundation plinth.
	mats.trim.AddBox(0, plinthH*0.5, 0, L+0.35, plinthH, W+0.35)

	// Main red-brick block.
	mats.stone.AddBox(0, plinthH+wallH*0.5, 0, L, wallH, W)

	// Alternating white timber quoins on all 4 vertical corners.
	quoinRows := mchseClampInt(int(wallH/0.65), 6, 18)
	rowH := wallH / float64(quoinRows)
	for r := 0; r < quoinRows; r++ {
		qy := plinthH + (float64(r)+0.5)*rowH
		longX := 0.72
		longZ := 0.42
		if r%2 == 1 {
			longX, longZ = longZ, longX
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mats.trim.AddBox(sx*(L*0.5-longX*0.5+0.08), qy, sz*(W*0.5-longZ*0.5+0.08), longX, rowH*0.86, longZ)
			}
		}
	}

	// White timber cornice and eave trim.
	mats.trim.AddBox(0, H+0.18, 0, L+0.75, 0.36, W+0.75)
	mats.trim.AddBox(0, H+0.44, 0, L+1.05, 0.18, W+1.05)

	// Palladian entry portico on +Z.
	porchW := math.Min(L*0.34, math.Max(4.2, float64(cfg.columns)*0.95))
	porchD := math.Min(W*0.18, 2.5)
	mats.trim.AddBox(0, plinthH*0.5, frontZ+porchD*0.5, porchW+0.3, plinthH, porchD+0.2)
	stairDepth := math.Max(1.6, float64(cfg.steps)*0.30)
	mchseAddStairs(mats.trim, mats.stone, 0, 0, frontZ+porchD+0.1, porchW*0.88, plinthH, stairDepth, cfg.steps)

	// Paired white timber columns supporting Palladian pediment.
	porchH := math.Min(wallH*0.58, 4.8)
	colR := 0.22
	pairX := porchW * 0.42
	for _, sx := range []float64{-1, 1} {
		mchseAddClassicalColumn(mats.trim, sx*pairX, plinthH, frontZ+porchD-0.35, colR, porchH, segs)
		if cfg.columns >= 4 {
			mchseAddClassicalColumn(mats.trim, sx*(pairX-0.55), plinthH, frontZ+porchD-0.35, colR*0.92, porchH, segs)
		}
	}
	mats.trim.AddBox(0, plinthH+porchH+0.24, frontZ+porchD*0.5, porchW+0.4, 0.48, porchD+0.4)
	mats.trim.addTriangularPrismZ(0, plinthH+porchH+0.48, frontZ+porchD*0.5, porchW+0.6, porchW*0.26, porchD+0.45)

	// Palladian arched fanlight door.
	mchseAddPortalDoor(mats.trim, mats.clock, mats.glass, 0, plinthH, frontZ, 1, math.Min(2.4, porchW*0.52), math.Min(porchH*0.82, 3.2), segs)

	// Upper Palladian triple window centered above porch.
	palY := plinthH + wallH*0.56
	if wallH > 5.0 {
		mchseAddArchedWindowZ(mats.trim, mats.glass, 0, palY, frontZ, 1, 1.35, wallH*0.30, segs)
		mchseAddRectWindowZ(mats.trim, mats.glass, -1.25, palY, frontZ, 1, 0.72, wallH*0.23)
		mchseAddRectWindowZ(mats.trim, mats.glass, 1.25, palY, frontZ, 1, 0.72, wallH*0.23)
	}

	// Colonial multi-pane windows on front wings, rear, and sides.
	winW := 1.15
	winH := wallH * 0.30
	y1 := plinthH + wallH*0.12
	y2 := plinthH + wallH*0.56
	wingSpan := (L - porchW) * 0.5
	if wingSpan > 2.0 {
		bays := mchseClampInt(int(wingSpan/2.6), 1, 4)
		for _, side := range []float64{-1, 1} {
			s0 := side * (porchW*0.5 + 0.65)
			s1 := side * (L*0.5 - 1.0)
			for b := 0; b < bays; b++ {
				u := (float64(b) + 0.5) / float64(bays)
				wx := s0 + (s1-s0)*u
				mchseAddRectWindowZ(mats.trim, mats.glass, wx, y1, frontZ, 1, winW, winH)
				mchseAddRectWindowZ(mats.trim, mats.glass, wx, y2, frontZ, 1, winW, winH)
			}
		}
	}
	rearBays := mchseClampInt(cfg.columns+1, 3, 9)
	for b := 0; b < rearBays; b++ {
		u := (float64(b) + 0.5) / float64(rearBays)
		wx := -L*0.42 + u*L*0.84
		mchseAddRectWindowZ(mats.trim, mats.glass, wx, y1, -frontZ, -1, winW, winH)
		mchseAddRectWindowZ(mats.trim, mats.glass, wx, y2, -frontZ, -1, winW, winH)
	}
	sideBays := mchseClampInt(int(W/3.2), 2, 5)
	for _, sideX := range []float64{-1, 1} {
		for b := 0; b < sideBays; b++ {
			u := (float64(b) + 0.5) / float64(sideBays)
			wz := -W*0.38 + u*W*0.76
			mchseAddRectWindowX(mats.trim, mats.glass, sideX*L*0.5, y1, wz, sideX, winW, winH)
			mchseAddRectWindowX(mats.trim, mats.glass, sideX*L*0.5, y2, wz, sideX, winW, winH)
		}
	}

	// Steep hipped slate roof.
	roofBaseY := H + 0.52
	roofH := math.Max(2.6, W*0.24)
	mats.roof.addHipRoof(0, roofBaseY, 0, L+0.6, W+0.6, L*0.42, W*0.18, roofH)

	// Roof dormers on front and rear slopes.
	dormerW := 1.45
	dormerH := math.Min(1.75, roofH*0.56)
	for _, sz := range []float64{-1, 1} {
		for _, dx := range []float64{-L * 0.26, L * 0.26} {
			dz := sz * (W * 0.34)
			dy := roofBaseY + roofH*0.22
			mats.trim.AddBox(dx, dy+dormerH*0.45, dz, dormerW, dormerH*0.9, 1.4)
			mats.roof.addTriangularPrismZ(dx, dy+dormerH*0.9, dz, dormerW+0.25, dormerW*0.42, 1.65)
			mats.glass.AddBox(dx, dy+dormerH*0.45, dz+sz*0.72, dormerW*0.62, dormerH*0.58, 0.08)
		}
	}

	// Octagonal white timber belfry spire.
	if cfg.towerHeight > 0 {
		tH := cfg.towerHeight
		baseY := roofBaseY + roofH*0.72
		pedW := math.Min(L, W) * 0.22
		pedW = math.Max(2.6, math.Min(pedW, 4.6))

		// Square white base pedestal with clock dials.
		pedH := tH * 0.28
		mats.trim.AddBox(0, baseY+pedH*0.5, 0, pedW, pedH, pedW)
		mats.trim.AddBox(0, baseY+pedH+0.12, 0, pedW+0.4, 0.24, pedW+0.4)

		clockY := baseY + pedH*0.55
		clockR := pedW * 0.28
		hourAng := rng.Float64() * 2 * math.Pi
		minAng := rng.Float64() * 2 * math.Pi
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, pedW*0.5, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, -pedW*0.5, -1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, pedW*0.5, clockY, 0, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, -pedW*0.5, clockY, 0, -1, clockR, segs, hourAng, minAng)

		// Open octagonal belfry stage with 8 colonnettes and bronze bell.
		belfryY := baseY + pedH + 0.24
		belfryH := tH * 0.30
		octR := pedW * 0.42
		mats.trim.AddCylinder(0, belfryY, belfryY+0.25, 0, octR*1.08, octR*1.05, 8, true, true)
		mats.trim.AddCylinder(0, belfryY+belfryH-0.25, belfryY+belfryH, 0, octR*1.06, octR*1.12, 8, true, true)
		for i := 0; i < 8; i++ {
			ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
			cx := math.Cos(ang) * octR * 0.88
			cz := math.Sin(ang) * octR * 0.88
			mats.trim.AddCylinder(cx, belfryY+0.25, belfryY+belfryH-0.25, cz, octR*0.10, octR*0.09, 8, true, true)
		}
		// Hanging bronze bell inside belfry.
		bellTopY := belfryY + belfryH*0.76
		bellBotY := belfryY + belfryH*0.28
		mats.clock.AddCylinder(0, bellBotY, bellTopY, 0, octR*0.42, octR*0.22, segs, true, true)

		// Octagonal spire cap and weathervane finial.
		spireY := belfryY + belfryH
		spireH := tH * 0.34
		mats.roof.AddCylinder(0, spireY, spireY+spireH, 0, octR*1.04, 0.08, 8, true, true)
		finY := spireY + spireH
		finH := tH * 0.14
		mats.clock.AddCylinder(0, finY, finY+finH, 0, 0.06, 0.02, 8, true, true)
		// Weathervane crossbar.
		mats.clock.AddBox(0, finY+finH*0.65, 0, octR*0.95, 0.06, 0.06)
	}
}

// ============================================================================
// Preset 3: Monumental Art Deco Federal Hall of Justice
// ============================================================================

func mchseBuildArtDeco(cfg mchseNormalizedOpts, rng *mchseRNG, mats *mchseMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(1.2, H*0.15)
	mainH := H - plinthH
	frontZ := W * 0.5

	// Broad stepped limestone podium.
	mats.trim.AddBox(0, plinthH*0.30, 0, L+1.8, plinthH*0.60, W+1.8)
	mats.trim.AddBox(0, plinthH*0.80, 0, L+0.8, plinthH*0.40, W+0.8)

	// Monumental entrance stairs with flanking Art Deco pylons and bronze sconces.
	entryW := math.Min(L*0.44, 9.5)
	stairDepth := math.Max(2.4, float64(cfg.steps)*0.34)
	mchseAddStairs(mats.trim, mats.stone, 0, 0, frontZ+0.4, entryW, plinthH, stairDepth, cfg.steps)
	for _, sx := range []float64{-1, 1} {
		px := sx * (entryW*0.5 + 0.85)
		pz := frontZ + stairDepth*0.48
		mats.trim.AddBox(px, plinthH*0.75, pz, 1.2, plinthH*1.5, 1.4)
		mats.clock.AddBox(px, plinthH*1.5+0.25, pz, 0.72, 0.5, 0.72)
		mats.glass.AddBox(px, plinthH*1.5+0.68, pz, 0.48, 0.42, 0.48)
		mats.clock.AddBox(px, plinthH*1.5+0.96, pz, 0.58, 0.14, 0.58)
	}

	// Main monolithic limestone mass with stepped side wings.
	mats.stone.AddBox(0, plinthH+mainH*0.45, 0, L, mainH*0.90, W)
	// Stepped upper setback crown.
	crownH := mainH * 0.24
	mats.stone.AddBox(0, plinthH+mainH*0.90+crownH*0.5, 0, L*0.84, crownH, W*0.82)
	mats.trim.AddBox(0, plinthH+mainH*0.90+0.18, 0, L+0.45, 0.36, W+0.45)
	mats.trim.AddBox(0, plinthH+mainH*0.90+crownH+0.18, 0, L*0.84+0.45, 0.36, W*0.82+0.45)

	// Flat architectural roof deck.
	roofTopY := plinthH + mainH*0.90 + crownH + 0.36
	mats.roof.AddBox(0, roofTopY+0.15, 0, L*0.82, 0.30, W*0.80)

	// Soaring vertical fluted piers across front and rear facades.
	pierCount := cfg.columns + 2
	pierW := math.Max(0.42, (L/float64(pierCount))*0.34)
	pierD := 0.65
	pierH := mainH * 0.88
	for i := 0; i < pierCount; i++ {
		t := float64(i) / float64(pierCount-1)
		px := -L*0.46 + t*L*0.92
		// Main fluted pier front & rear.
		mats.trim.AddBox(px, plinthH+pierH*0.5, frontZ+pierD*0.32, pierW, pierH, pierD)
		mats.trim.AddBox(px, plinthH+pierH*0.5, -frontZ-pierD*0.32, pierW, pierH, pierD)
		// Stepped pier cap.
		mats.trim.AddBox(px, plinthH+pierH+0.25, frontZ+pierD*0.22, pierW*0.72, 0.50, pierD*0.8)
		mats.trim.AddBox(px, plinthH+pierH+0.25, -frontZ-pierD*0.22, pierW*0.72, 0.50, pierD*0.8)
	}

	// Vertical glass window bays & bronze spandrel panels between piers.
	bayCount := pierCount - 1
	bayStep := (L * 0.92) / float64(bayCount)
	bayW := math.Max(0.45, bayStep-pierW-0.18)
	for i := 0; i < bayCount; i++ {
		bx := -L*0.46 + (float64(i)+0.5)*bayStep
		isCenterEntry := math.Abs(bx) < entryW*0.42
		// Rear always gets full-height window bays.
		mchseAddDecoWindowBayZ(mats.glass, mats.clock, bx, plinthH+0.8, -frontZ, -1, bayW, pierH-1.6)
		if !isCenterEntry {
			mchseAddDecoWindowBayZ(mats.glass, mats.clock, bx, plinthH+0.8, frontZ, 1, bayW, pierH-1.6)
		}
	}

	// Side facade vertical piers & dark-tinted ribbon windows.
	sidePiers := mchseClampInt(int(W/2.8), 3, 7)
	for _, sideX := range []float64{-1, 1} {
		xFace := sideX * L * 0.5
		for i := 0; i < sidePiers; i++ {
			t := float64(i) / float64(sidePiers-1)
			pz := -W*0.44 + t*W*0.88
			mats.trim.AddBox(xFace+sideX*pierD*0.3, plinthH+pierH*0.5, pz, pierD, pierH, pierW)
			if i < sidePiers-1 {
				bz := -W*0.44 + (float64(i)+0.5)*(W*0.88/float64(sidePiers-1))
				bw := math.Max(0.45, (W*0.88/float64(sidePiers-1))-pierW-0.18)
				mats.glass.AddBox(xFace+sideX*0.06, plinthH+pierH*0.5, bz, 0.14, pierH-1.6, bw)
				mats.clock.AddBox(xFace+sideX*0.14, plinthH+pierH*0.5, bz, 0.16, 0.55, bw*0.92)
			}
		}
	}

	// Monumental recessed bronze entrance grille & carved justice frieze.
	grilleH := math.Min(mainH*0.58, 5.2)
	grilleW := math.Min(entryW*0.82, 6.4)
	mats.trim.AddBox(0, plinthH+grilleH*0.5, frontZ+0.12, grilleW+0.8, grilleH+0.4, 0.5)
	mats.glass.AddBox(0, plinthH+grilleH*0.5, frontZ+0.36, grilleW, grilleH, 0.12)
	// Vertical bronze grille bars and geometric chevrons.
	bars := 7
	for i := 0; i < bars; i++ {
		t := float64(i) / float64(bars-1)
		bx := -grilleW*0.46 + t*grilleW*0.92
		mats.clock.AddBox(bx, plinthH+grilleH*0.5, frontZ+0.44, 0.11, grilleH, 0.14)
	}
	mats.clock.AddBox(0, plinthH+grilleH*0.64, frontZ+0.46, grilleW, 0.22, 0.18)
	mats.clock.AddBox(0, plinthH+grilleH*0.96, frontZ+0.46, grilleW+0.2, 0.26, 0.20)
	// Carved frieze panel above bronze grille.
	friezeY := plinthH + grilleH + 0.85
	mats.trim.AddBox(0, friezeY, frontZ+0.34, grilleW+1.2, 1.15, 0.32)
	friezeBlocks := 9
	for i := 0; i < friezeBlocks; i++ {
		t := (float64(i) + 0.5) / float64(friezeBlocks)
		fx := -(grilleW+0.4)*0.5 + t*(grilleW+0.4)
		hMod := 0.55 + 0.25*math.Sin(t*math.Pi)
		mats.clock.AddBox(fx, friezeY, frontZ+0.52, 0.24, hMod, 0.12)
	}

	// Stepped Art Deco central tower (ziggurat setbacks + bronze clock medallions).
	if cfg.towerHeight > 0 {
		tH := cfg.towerHeight
		tW := math.Min(L, W) * 0.32
		tW = math.Max(3.6, math.Min(tW, 7.2))

		s1H := tH * 0.48
		s2H := tH * 0.30
		s3H := tH * 0.14
		s4H := tH * 0.08

		y1 := roofTopY + 0.30
		mats.stone.AddBox(0, y1+s1H*0.5, 0, tW, s1H, tW)
		// Corner fins.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mats.trim.AddBox(sx*tW*0.48, y1+s1H*0.52, sz*tW*0.48, tW*0.16, s1H*1.04, tW*0.16)
			}
		}

		// Bronze Art Deco clock faces on all 4 sides of stage 1.
		clockY := y1 + s1H*0.62
		clockR := tW * 0.25
		hourAng := rng.Float64() * 2 * math.Pi
		minAng := rng.Float64() * 2 * math.Pi
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, tW*0.5, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, -tW*0.5, -1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, tW*0.5, clockY, 0, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, -tW*0.5, clockY, 0, -1, clockR, segs, hourAng, minAng)

		y2 := y1 + s1H
		mats.trim.AddBox(0, y2+s2H*0.5, 0, tW*0.74, s2H, tW*0.74)
		mats.glass.AddBox(0, y2+s2H*0.5, 0, tW*0.76, s2H*0.55, tW*0.36)
		mats.glass.AddBox(0, y2+s2H*0.5, 0, tW*0.36, s2H*0.55, tW*0.76)

		y3 := y2 + s2H
		mats.roof.AddBox(0, y3+s3H*0.5, 0, tW*0.48, s3H, tW*0.48)

		y4 := y3 + s3H
		mats.clock.AddBox(0, y4+s4H*0.5, 0, tW*0.24, s4H, tW*0.24)
		mats.clock.AddCylinder(0, y4+s4H, y4+s4H+tH*0.12, 0, tW*0.06, 0.02, 8, true, true)
	}
}

// ============================================================================
// Preset 4: Victorian Richardsonian Romanesque Stone Courthouse
// ============================================================================

func mchseBuildVictorian(cfg mchseNormalizedOpts, rng *mchseRNG, mats *mchseMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(1.1, H*0.14)
	wallH := H - plinthH
	frontZ := W * 0.5

	// Heavy rusticated sandstone plinth.
	mats.trim.AddBox(0, plinthH*0.5, 0, L+0.7, plinthH, W+0.7)

	// Main sandstone block & horizontal Romanesque belt courses.
	mats.stone.AddBox(0, plinthH+wallH*0.5, 0, L, wallH, W)
	mats.trim.AddBox(0, plinthH+wallH*0.46, 0, L+0.42, 0.34, W+0.42)
	mats.trim.AddBox(0, H+0.20, 0, L+0.85, 0.42, W+0.85)

	// Four corner cylindrical turrets with conical slate roofs & gilded finials.
	turretR := math.Min(math.Min(L, W)*0.12, 2.15)
	turretH := H + 1.4
	coneH := turretR * 2.45
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := sx * (L*0.5 - turretR*0.25)
			tz := sz * (W*0.5 - turretR*0.25)
			mats.stone.AddCylinder(tx, 0, turretH, tz, turretR, turretR*0.97, segs, true, true)
			// Belt collars.
			mats.trim.AddCylinder(tx, plinthH-0.15, plinthH+0.18, tz, turretR*1.08, turretR*1.08, segs, true, true)
			mats.trim.AddCylinder(tx, turretH-0.45, turretH+0.05, tz, turretR*1.12, turretR*1.16, segs, true, true)
			// Narrow turret slit windows.
			mats.glass.AddBox(tx+sx*turretR*0.92, plinthH+wallH*0.68, tz+sz*turretR*0.32, 0.24, 1.35, 0.42)
			// Conical slate roof & gilded finial.
			mats.roof.AddCylinder(tx, turretH+0.05, turretH+0.05+coneH, tz, turretR*1.20, 0.05, segs, true, true)
			mats.clock.AddCylinder(tx, turretH+0.05+coneH, turretH+0.05+coneH+0.95, tz, 0.07, 0.015, 8, true, true)
		}
	}

	// Deep-set Romanesque arched entrance porch & steps on +Z.
	porchW := math.Min(L*0.42, math.Max(5.4, float64(cfg.columns)*1.25))
	porchD := math.Min(W*0.20, 3.0)
	porchH := math.Min(wallH*0.55, 4.8)
	mats.trim.AddBox(0, plinthH*0.5, frontZ+porchD*0.5, porchW+0.4, plinthH, porchD+0.3)
	stairDepth := math.Max(2.0, float64(cfg.steps)*0.32)
	mchseAddStairs(mats.trim, mats.stone, 0, 0, frontZ+porchD+0.15, porchW*0.90, plinthH, stairDepth, cfg.steps)

	// Syrian Romanesque triple-arch arcade piers.
	arches := 3
	archSpan := porchW / float64(arches)
	for i := 0; i <= arches; i++ {
		px := -porchW*0.5 + float64(i)*archSpan
		mats.trim.AddCylinder(px, plinthH, plinthH+porchH*0.62, frontZ+porchD-0.35, 0.34, 0.30, segs, true, true)
		mats.trim.AddBox(px, plinthH+porchH*0.62+0.14, frontZ+porchD-0.35, 0.82, 0.28, 0.82)
	}
	// Heavy arch spandrel & gable roof over porch.
	mats.stone.AddBox(0, plinthH+porchH*0.82, frontZ+porchD*0.5, porchW+0.3, porchH*0.36, porchD)
	mats.roof.addTriangularPrismZ(0, plinthH+porchH, frontZ+porchD*0.5, porchW+0.7, porchW*0.24, porchD+0.5)
	mchseAddPortalDoor(mats.trim, mats.clock, mats.glass, 0, plinthH, frontZ, 1, math.Min(2.8, porchW*0.44), math.Min(porchH*0.76, 3.4), segs)

	// Deep-set Romanesque arched windows on all facades.
	winW := 1.25
	winH := wallH * 0.32
	y1 := plinthH + wallH*0.09
	y2 := plinthH + wallH*0.53
	wingSpan := (L - porchW - turretR*2.2) * 0.5
	if wingSpan > 1.8 {
		bays := mchseClampInt(int(wingSpan/2.5), 1, 3)
		for _, side := range []float64{-1, 1} {
			s0 := side * (porchW*0.5 + 0.6)
			s1 := side * (L*0.5 - turretR - 0.6)
			for b := 0; b < bays; b++ {
				u := (float64(b) + 0.5) / float64(bays)
				wx := s0 + (s1-s0)*u
				mchseAddArchedWindowZ(mats.trim, mats.glass, wx, y1, frontZ, 1, winW, winH, segs)
				mchseAddArchedWindowZ(mats.trim, mats.glass, wx, y2, frontZ, 1, winW, winH, segs)
			}
		}
	}
	rearBays := mchseClampInt(cfg.columns, 3, 8)
	for b := 0; b < rearBays; b++ {
		u := (float64(b) + 0.5) / float64(rearBays)
		wx := -(L*0.5 - turretR - 0.8) + u*(L-turretR*2-1.6)
		mchseAddArchedWindowZ(mats.trim, mats.glass, wx, y1, -frontZ, -1, winW, winH, segs)
		mchseAddArchedWindowZ(mats.trim, mats.glass, wx, y2, -frontZ, -1, winW, winH, segs)
	}
	sideBays := mchseClampInt(int((W-turretR*2)/2.8), 2, 5)
	for _, sideX := range []float64{-1, 1} {
		for b := 0; b < sideBays; b++ {
			u := (float64(b) + 0.5) / float64(sideBays)
			wz := -(W*0.5 - turretR - 0.8) + u*(W-turretR*2-1.6)
			mchseAddArchedWindowX(mats.trim, mats.glass, sideX*L*0.5, y1, wz, sideX, winW, winH, segs)
			mchseAddArchedWindowX(mats.trim, mats.glass, sideX*L*0.5, y2, wz, sideX, winW, winH, segs)
		}
	}

	// Steep dormered slate roof with wrought-iron ridge cresting.
	roofBaseY := H + 0.42
	roofH := math.Max(3.2, W*0.28)
	mats.roof.addHipRoof(0, roofBaseY, 0, L+0.5, W+0.5, L*0.48, W*0.14, roofH)
	// Ridge cresting bar.
	mats.clock.AddBox(0, roofBaseY+roofH+0.22, 0, L*0.46, 0.44, 0.12)
	// Steep gabled dormers on front and rear slopes.
	for _, sz := range []float64{-1, 1} {
		for _, dx := range []float64{-L * 0.25, L * 0.25} {
			dz := sz * W * 0.32
			dy := roofBaseY + roofH*0.20
			mats.stone.AddBox(dx, dy+0.85, dz, 1.8, 1.7, 1.6)
			mats.roof.addTriangularPrismZ(dx, dy+1.7, dz, 2.05, 1.25, 1.85)
			mats.glass.AddBox(dx, dy+0.85, dz+sz*0.82, 0.95, 1.15, 0.10)
		}
	}

	// Towering central Romanesque clock belfry with pyramidal spire.
	if cfg.towerHeight > 0 {
		tH := cfg.towerHeight
		tBaseY := roofBaseY + roofH*0.55
		tW := math.Min(L, W) * 0.27
		tW = math.Max(3.4, math.Min(tW, 5.8))

		shaftH := tH * 0.54
		mats.stone.AddBox(0, tBaseY+shaftH*0.5, 0, tW, shaftH, tW)
		mats.trim.AddBox(0, tBaseY+shaftH*0.55, 0, tW+0.35, 0.30, tW+0.35)
		mats.trim.AddBox(0, tBaseY+shaftH+0.16, 0, tW+0.60, 0.34, tW+0.60)

		// Corner tourelles on the belfry.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				tx := sx * tW * 0.48
				tz := sz * tW * 0.48
				mats.trim.AddCylinder(tx, tBaseY+shaftH*0.45, tBaseY+shaftH+0.8, tz, tW*0.13, tW*0.12, 10, true, true)
				mats.roof.AddCylinder(tx, tBaseY+shaftH+0.8, tBaseY+shaftH+2.1, tz, tW*0.16, 0.03, 10, true, true)
			}
		}

		// 4 large gilded clock faces.
		clockY := tBaseY + shaftH*0.76
		clockR := tW * 0.27
		hourAng := rng.Float64() * 2 * math.Pi
		minAng := rng.Float64() * 2 * math.Pi
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, tW*0.5, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceZ(mats.trim, mats.clock, mats.glass, 0, clockY, -tW*0.5, -1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, tW*0.5, clockY, 0, 1, clockR, segs, hourAng, minAng)
		mchseAddClockFaceX(mats.trim, mats.clock, mats.glass, -tW*0.5, clockY, 0, -1, clockR, segs, hourAng, minAng)

		// Steep pyramidal slate spire + gilded finial.
		spireY := tBaseY + shaftH + 0.33
		spireH := tH * 0.42
		mats.roof.addHipRoof(0, spireY, 0, tW+0.45, tW+0.45, 0.14, 0.14, spireH)
		mats.clock.AddCylinder(0, spireY+spireH, spireY+spireH+tH*0.14, 0, 0.09, 0.02, 8, true, true)
	}
}

// ============================================================================
// Preset 5: Interior Mahogany-Paneled Judicial Courtroom Diorama
// ============================================================================

func mchseBuildCourtroom(cfg mchseNormalizedOpts, rng *mchseRNG, mats *mchseMaterials) {
	L := cfg.length
	W := cfg.width
	H := math.Min(cfg.height, 9.0)
	segs := cfg.segments

	floorT := 0.35
	wallT := 0.45
	innerL := L - wallT*2
	innerW := W - wallT

	// Hardwood / marble floor slab grounded at Y=0.
	mats.roof.AddBox(0, floorT*0.5, 0, L, floorT, W)

	// Mahogany-paneled back wall (-Z) and side walls (-X, +X); +Z stays open for diorama view.
	wallH := H - floorT
	backZ := -W*0.5 + wallT*0.5
	mats.stone.AddBox(0, floorT+wallH*0.5, backZ, L, wallH, wallT)
	mats.stone.AddBox(-L*0.5+wallT*0.5, floorT+wallH*0.5, 0, wallT, wallH, W)
	mats.stone.AddBox(L*0.5-wallT*0.5, floorT+wallH*0.5, 0, wallT, wallH, W)

	// Wainscoting chair rail & crown cornice along interior walls.
	wainH := math.Min(2.4, wallH*0.36)
	mats.trim.AddBox(0, floorT+wainH, backZ+wallT*0.5+0.06, innerL, 0.16, 0.14)
	mats.trim.AddBox(-L*0.5+wallT+0.06, floorT+wainH, 0, 0.14, 0.16, W-wallT)
	mats.trim.AddBox(L*0.5-wallT-0.06, floorT+wainH, 0, 0.14, 0.16, W-wallT)
	// Crown molding and coffered ceiling beams.
	mats.roof.AddBox(0, H-0.18, backZ+0.15, L, 0.36, wallT+0.4)
	beamCount := mchseClampInt(cfg.columns/2+1, 2, 5)
	for i := 0; i < beamCount; i++ {
		t := (float64(i) + 0.5) / float64(beamCount)
		bz := -W*0.42 + t*W*0.84
		mats.roof.AddBox(0, H-0.22, bz, L, 0.44, 0.38)
	}

	// Fluted pilasters on back wall and tall arched clerestory windows on side walls.
	pilCount := mchseClampInt(cfg.columns, 2, 8)
	for i := 0; i < pilCount; i++ {
		t := float64(i) / float64(pilCount-1)
		px := -innerL*0.44 + t*innerL*0.88
		mats.trim.AddBox(px, floorT+wallH*0.5, backZ+wallT*0.5+0.10, 0.34, wallH-0.3, 0.22)
	}
	winCount := mchseClampInt(int(W/3.6), 2, 5)
	for _, sideX := range []float64{-1, 1} {
		xWall := sideX * (L*0.5 - wallT)
		for i := 0; i < winCount; i++ {
			u := (float64(i) + 0.5) / float64(winCount)
			wz := -W*0.38 + u*W*0.76
			mchseAddArchedWindowX(mats.trim, mats.glass, xWall, floorT+wainH+0.35, wz, -sideX, 1.35, wallH*0.44, segs)
		}
	}

	// Elevated Judge's Dais and Bench at -Z center.
	daisSteps := mchseClampInt(cfg.steps, 2, 5)
	daisH := math.Min(0.75, float64(daisSteps)*0.18)
	benchW := math.Min(innerL*0.38, 6.2)
	benchD := math.Min(innerW*0.20, 2.8)
	benchZ := -W*0.5 + wallT + benchD*0.65 + 0.4
	// Dais platform + side steps.
	mats.trim.AddBox(0, floorT+daisH*0.5, benchZ, benchW+1.4, daisH, benchD+0.8)
	for s := 0; s < daisSteps; s++ {
		sh := daisH * float64(s+1) / float64(daisSteps)
		offset := (benchW*0.5 + 0.7) + float64(daisSteps-s)*0.28
		mats.trim.AddBox(-offset, floorT+sh*0.5, benchZ, 0.28, sh, 1.1)
		mats.trim.AddBox(offset, floorT+sh*0.5, benchZ, 0.28, sh, 1.1)
	}
	// Mahogany Judge's Bench front & return wings.
	benchH := 1.22
	benchBaseY := floorT + daisH
	mats.stone.AddBox(0, benchBaseY+benchH*0.5, benchZ+benchD*0.36, benchW, benchH, 0.42)
	mats.trim.AddBox(0, benchBaseY+benchH+0.05, benchZ+benchD*0.24, benchW+0.22, 0.10, 0.78)
	mats.stone.AddBox(-benchW*0.5+0.20, benchBaseY+benchH*0.5, benchZ, 0.40, benchH, benchD*0.72)
	mats.stone.AddBox(benchW*0.5-0.20, benchBaseY+benchH*0.5, benchZ, 0.40, benchH, benchD*0.72)
	// Gilded judicial seal medallion on back wall & bench front.
	mats.clock.AddCylinderZ(0, floorT+wallH*0.66, backZ+wallT*0.5, backZ+wallT*0.5+0.14, 0.78, 0.74, segs, true, true)
	mats.clock.AddCylinderZ(0, benchBaseY+benchH*0.56, benchZ+benchD*0.57, benchZ+benchD*0.57+0.08, 0.34, 0.32, segs, true, true)
	// Judge's high-back chair & brass desk lamp.
	mchseAddChair(mats.trim, mats.stone, 0, benchBaseY, benchZ-0.35, 0.72, 1.38)
	mats.clock.AddCylinder(benchW*0.32, benchBaseY+benchH+0.10, benchBaseY+benchH+0.52, benchZ+benchD*0.22, 0.08, 0.03, 10, true, true)
	mats.glass.AddDome(benchW*0.32, benchBaseY+benchH+0.48, benchZ+benchD*0.22, 0.18, 0.14, 0.18, 12, 6)

	// Witness Box to the right of the Judge's Bench (+X).
	witX := benchW*0.5 + 1.9
	witZ := benchZ + 0.45
	if witX+1.0 < innerL*0.5 {
		witDaisH := daisH * 0.65
		mats.trim.AddBox(witX, floorT+witDaisH*0.5, witZ, 1.8, witDaisH, 1.8)
		mats.stone.AddBox(witX, floorT+witDaisH+0.52, witZ+0.78, 1.7, 1.04, 0.18)
		mats.stone.AddBox(witX+0.78, floorT+witDaisH+0.52, witZ, 0.18, 1.04, 1.65)
		mats.trim.AddBox(witX, floorT+witDaisH+1.08, witZ+0.78, 1.84, 0.09, 0.30)
		mchseAddChair(mats.trim, mats.stone, witX, floorT+witDaisH, witZ-0.15, 0.56, 1.02)
	}

	// Jury Box along the left wall (-X) with two tiered rows of pews.
	juryW := math.Min(innerL*0.22, 3.0)
	juryLen := math.Min(innerW*0.42, 6.4)
	juryX := -innerL*0.5 + juryW*0.5 + 0.25
	juryZ := -W * 0.04
	mats.trim.AddBox(juryX-juryW*0.22, floorT+0.18, juryZ, juryW*0.52, 0.36, juryLen)
	// Jury box front mahogany enclosure rail.
	mats.stone.AddBox(juryX+juryW*0.48, floorT+0.54, juryZ, 0.18, 1.08, juryLen)
	mats.stone.AddBox(juryX, floorT+0.54, juryZ-juryLen*0.5, juryW, 1.08, 0.18)
	mats.stone.AddBox(juryX, floorT+0.54, juryZ+juryLen*0.5, juryW, 1.08, 0.18)
	mats.trim.AddBox(juryX+juryW*0.48, floorT+1.12, juryZ, 0.28, 0.09, juryLen+0.16)
	// Two rows of jury benches.
	mchseAddPewX(mats.trim, mats.stone, juryX+juryW*0.14, floorT, juryZ, juryLen*0.86)
	mchseAddPewX(mats.trim, mats.stone, juryX-juryW*0.24, floorT+0.36, juryZ, juryLen*0.86)

	// Counsel Tables (Plaintiff & Defense) in the well of the court.
	tableZ := W * 0.02
	tableW := math.Min(innerL*0.22, 3.2)
	tableD := 1.15
	for _, sx := range []float64{-1, 1} {
		tx := sx * (tableW*0.62 + 0.4)
		if tx-tableW*0.5 > juryX+juryW*0.5+0.4 || sx > 0 {
			mchseAddTable(mats.trim, mats.stone, tx, floorT, tableZ, tableW, 0.78, tableD)
			mchseAddChair(mats.trim, mats.stone, tx-tableW*0.24, floorT, tableZ+0.78, 0.54, 0.98)
			mchseAddChair(mats.trim, mats.stone, tx+tableW*0.24, floorT, tableZ+0.78, 0.54, 0.98)
		}
	}

	// Brass & Mahogany Bar Railing dividing the well from the spectator gallery.
	barZ := W * 0.18
	gateGap := 1.8
	railH := 0.98
	for _, sx := range []float64{-1, 1} {
		segStart := sx * gateGap * 0.5
		segEnd := sx * (innerL*0.5 - 0.15)
		segLen := math.Abs(segEnd - segStart)
		segMid := (segStart + segEnd) * 0.5
		if segLen > 0.5 {
			mats.stone.AddBox(segMid, floorT+railH*0.36, barZ, segLen, railH*0.72, 0.14)
			mats.clock.AddCylinderX(segStart, segEnd, floorT+railH, barZ, 0.045, 0.045, 10, true, true)
			// Brass stanchion posts & finials.
			posts := mchseClampInt(int(segLen/1.4)+1, 2, 7)
			for p := 0; p < posts; p++ {
				u := float64(p) / float64(posts-1)
				px := segStart + (segEnd-segStart)*u
				mats.clock.AddCylinder(px, floorT, floorT+railH+0.12, barZ, 0.055, 0.045, 10, true, true)
				mats.clock.AddDome(px, floorT+railH+0.10, barZ, 0.075, 0.075, 0.075, 10, 5)
			}
		}
	}

	// Spectator Pews in the rear gallery (+Z half).
	pewRows := mchseClampInt(int((W*0.5-barZ-1.2)/1.35), 2, 4)
	pewLen := math.Min(innerL*0.38, 6.0)
	for r := 0; r < pewRows; r++ {
		pz := barZ + 1.15 + float64(r)*1.25
		if pz+0.5 > W*0.5-0.25 {
			break
		}
		for _, sx := range []float64{-1, 1} {
			px := sx * (gateGap*0.5 + pewLen*0.5 + 0.15)
			mchseAddPewZ(mats.trim, mats.stone, px, floorT, pz, pewLen)
		}
	}

	// Hanging brass & frosted-glass pendant chandeliers (seed modulates drop height slightly).
	lampDrop := math.Min(1.8, wallH*0.24) + (rng.Float64()-0.5)*0.16
	for _, lx := range []float64{-innerL * 0.24, innerL * 0.24} {
		for _, lz := range []float64{-W * 0.12, W * 0.24} {
			topY := H - 0.42
			botY := topY - lampDrop
			mats.clock.AddCylinder(lx, botY+0.25, topY, lz, 0.035, 0.035, 8, true, true)
			mats.clock.AddCylinder(lx, botY+0.18, botY+0.28, lz, 0.42, 0.28, segs, true, true)
			mats.glass.AddDome(lx, botY, lz, 0.34, 0.26, 0.34, segs, 6)
			mats.clock.AddDome(lx, botY-0.06, lz, 0.09, 0.09, 0.09, 8, 4)
		}
	}
}

// ============================================================================
// Reusable Architectural Component Builders
// ============================================================================

func mchseAddClassicalColumn(m *mchseSubmesh, cx, baseY, cz, radius, height float64, segs int) {
	plinthH := math.Min(0.45, height*0.06)
	capH := math.Min(0.55, height*0.075)
	shaftBot := baseY + plinthH
	shaftTop := baseY + height - capH
	if shaftTop <= shaftBot+0.1 {
		shaftTop = baseY + height
	}
	// Square plinth & molded torus base.
	m.AddBox(cx, baseY+plinthH*0.5, cz, radius*2.7, plinthH, radius*2.7)
	m.AddCylinder(cx, shaftBot, shaftBot+plinthH*0.45, cz, radius*1.24, radius*1.04, segs, true, true)
	// Tapered entasis shaft.
	m.AddCylinder(cx, shaftBot+plinthH*0.45, shaftTop, cz, radius, radius*0.86, segs, true, true)
	// Necking ring, echinus & square abacus capital.
	m.AddCylinder(cx, shaftTop-0.08, shaftTop+capH*0.55, cz, radius*0.88, radius*1.28, segs, true, true)
	m.AddBox(cx, shaftTop+capH*0.78, cz, radius*2.75, capH*0.44, radius*2.75)
}

func mchseAddStairs(stepMat, cheekMat *mchseSubmesh, cx, baseY, zBack, width, totalRise, runDepth float64, steps int) {
	if steps < 1 {
		steps = 1
	}
	stepRise := totalRise / float64(steps)
	stepRun := runDepth / float64(steps)
	for i := 0; i < steps; i++ {
		h := stepRise * float64(steps-i)
		z0 := zBack + float64(i)*stepRun
		stepMat.AddBox(cx, baseY+h*0.5, z0+stepRun*0.5, width, h, stepRun+0.02)
	}
	// Flanking cheek walls.
	cheekW := math.Max(0.42, width*0.055)
	for _, sx := range []float64{-1, 1} {
		cheekMat.AddBox(cx+sx*(width*0.5+cheekW*0.5), baseY+totalRise*0.55, zBack+runDepth*0.5, cheekW, totalRise*1.1, runDepth+0.25)
	}
}

func mchseAddPortalDoor(trimMat, metalMat, glassMat *mchseSubmesh, cx, baseY, zFace, faceSign, width, height float64, segs int) {
	// Outer stone door surround & lintel.
	frameT := 0.28
	zOut := zFace + faceSign*0.14
	trimMat.AddBox(cx-(width*0.5+frameT*0.5), baseY+height*0.5, zOut, frameT, height, 0.32)
	trimMat.AddBox(cx+(width*0.5+frameT*0.5), baseY+height*0.5, zOut, frameT, height, 0.32)
	trimMat.AddBox(cx, baseY+height+frameT*0.5, zOut, width+frameT*2+0.2, frameT*1.2, 0.42)

	// Double bronze/metal door leaves with center astragal & handles.
	doorH := height * 0.74
	metalMat.AddBox(cx, baseY+doorH*0.5, zFace+faceSign*0.06, width, doorH, 0.14)
	trimMat.AddBox(cx, baseY+doorH*0.5, zFace+faceSign*0.14, 0.12, doorH, 0.10)
	// Fanlight glass transom above doors.
	transomH := height - doorH
	glassMat.AddBox(cx, baseY+doorH+transomH*0.5, zFace+faceSign*0.05, width*0.92, transomH*0.86, 0.10)
	trimMat.AddBox(cx, baseY+doorH, zFace+faceSign*0.14, width+0.12, 0.16, 0.18)
	// Semicircular fanlight arch trim.
	r := width * 0.48
	archSegs := mchseClampInt(segs/2, 6, 16)
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := 0.5 * (a0 + a1)
		ax := cx + math.Cos(am)*r
		ay := baseY + doorH + math.Sin(am)*transomH*0.85
		trimMat.AddBox(ax, ay, zFace+faceSign*0.16, 0.14, 0.14, 0.16)
	}
}

func mchseAddArchedWindowZ(trimMat, glassMat *mchseSubmesh, cx, baseY, zFace, faceSign, w, h float64, segs int) {
	rectH := h * 0.72
	archR := w * 0.5
	// Sill & jambs.
	trimMat.AddBox(cx, baseY-0.08, zFace+faceSign*0.14, w+0.34, 0.18, 0.30)
	trimMat.AddBox(cx-w*0.5-0.07, baseY+rectH*0.5, zFace+faceSign*0.09, 0.14, rectH, 0.20)
	trimMat.AddBox(cx+w*0.5+0.07, baseY+rectH*0.5, zFace+faceSign*0.09, 0.14, rectH, 0.20)
	// Recessed glass pane (rect + arch crown).
	glassMat.AddBox(cx, baseY+rectH*0.5, zFace+faceSign*0.04, w, rectH, 0.08)
	glassMat.AddCylinderZ(cx, baseY+rectH, zFace, zFace+faceSign*0.08, archR*0.95, archR*0.95, mchseClampInt(segs/2, 8, 16), true, true)
	// Mullion crossbars.
	trimMat.AddBox(cx, baseY+rectH*0.5, zFace+faceSign*0.09, 0.06, rectH, 0.08)
	trimMat.AddBox(cx, baseY+rectH*0.52, zFace+faceSign*0.09, w, 0.06, 0.08)
	// Arch voussoir keystone cap.
	trimMat.AddBox(cx, baseY+rectH+archR+0.04, zFace+faceSign*0.14, 0.22, 0.26, 0.24)
}

func mchseAddArchedWindowX(trimMat, glassMat *mchseSubmesh, xFace, baseY, cz, faceSign, w, h float64, segs int) {
	rectH := h * 0.72
	archR := w * 0.5
	trimMat.AddBox(xFace+faceSign*0.14, baseY-0.08, cz, 0.30, 0.18, w+0.34)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+rectH*0.5, cz-w*0.5-0.07, 0.20, rectH, 0.14)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+rectH*0.5, cz+w*0.5+0.07, 0.20, rectH, 0.14)
	glassMat.AddBox(xFace+faceSign*0.04, baseY+rectH*0.5, cz, 0.08, rectH, w)
	glassMat.AddCylinderX(xFace, xFace+faceSign*0.08, baseY+rectH, cz, archR*0.95, archR*0.95, mchseClampInt(segs/2, 8, 16), true, true)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+rectH*0.5, cz, 0.08, rectH, 0.06)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+rectH*0.52, cz, 0.08, 0.06, w)
	trimMat.AddBox(xFace+faceSign*0.14, baseY+rectH+archR+0.04, cz, 0.24, 0.26, 0.22)
}

func mchseAddRectWindowZ(trimMat, glassMat *mchseSubmesh, cx, baseY, zFace, faceSign, w, h float64) {
	trimMat.AddBox(cx, baseY-0.08, zFace+faceSign*0.12, w+0.28, 0.16, 0.26)
	trimMat.AddBox(cx, baseY+h+0.09, zFace+faceSign*0.12, w+0.32, 0.18, 0.26)
	trimMat.AddBox(cx-w*0.5-0.06, baseY+h*0.5, zFace+faceSign*0.08, 0.12, h, 0.18)
	trimMat.AddBox(cx+w*0.5+0.06, baseY+h*0.5, zFace+faceSign*0.08, 0.12, h, 0.18)
	glassMat.AddBox(cx, baseY+h*0.5, zFace+faceSign*0.04, w, h, 0.08)
	trimMat.AddBox(cx, baseY+h*0.5, zFace+faceSign*0.09, 0.05, h, 0.07)
	trimMat.AddBox(cx, baseY+h*0.5, zFace+faceSign*0.09, w, 0.05, 0.07)
}

func mchseAddRectWindowX(trimMat, glassMat *mchseSubmesh, xFace, baseY, cz, faceSign, w, h float64) {
	trimMat.AddBox(xFace+faceSign*0.12, baseY-0.08, cz, 0.26, 0.16, w+0.28)
	trimMat.AddBox(xFace+faceSign*0.12, baseY+h+0.09, cz, 0.26, 0.18, w+0.32)
	trimMat.AddBox(xFace+faceSign*0.08, baseY+h*0.5, cz-w*0.5-0.06, 0.18, h, 0.12)
	trimMat.AddBox(xFace+faceSign*0.08, baseY+h*0.5, cz+w*0.5+0.06, 0.18, h, 0.12)
	glassMat.AddBox(xFace+faceSign*0.04, baseY+h*0.5, cz, 0.08, h, w)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+h*0.5, cz, 0.07, h, 0.05)
	trimMat.AddBox(xFace+faceSign*0.09, baseY+h*0.5, cz, 0.07, 0.05, w)
}

func mchseAddDecoWindowBayZ(glassMat, metalMat *mchseSubmesh, cx, baseY, zFace, faceSign, w, h float64) {
	glassMat.AddBox(cx, baseY+h*0.5, zFace+faceSign*0.06, w, h, 0.12)
	// Bronze Art Deco spandrel panels at mid-height & top.
	metalMat.AddBox(cx, baseY+h*0.48, zFace+faceSign*0.14, w*0.96, 0.62, 0.14)
	metalMat.AddBox(cx, baseY+h*0.96, zFace+faceSign*0.14, w*0.96, 0.32, 0.14)
	metalMat.AddBox(cx, baseY+h*0.5, zFace+faceSign*0.13, 0.07, h, 0.10)
}

func mchseAddClockFaceZ(trimMat, clockMat, glassMat *mchseSubmesh, cx, cy, zFace, faceSign, radius float64, segs int, hourAng, minAng float64) {
	z0 := zFace
	z1 := zFace + faceSign*0.14
	z2 := zFace + faceSign*0.20
	// Outer bezel ring & bright dial backing.
	clockMat.AddCylinderZ(cx, cy, z0, z1, radius*1.12, radius*1.08, segs, true, true)
	trimMat.AddCylinderZ(cx, cy, z1, z1+faceSign*0.03, radius*0.92, radius*0.92, segs, true, true)
	glassMat.AddCylinderZ(cx, cy, z1+faceSign*0.02, z2, radius*0.86, radius*0.86, segs, true, true)
	// Center hub & hour/minute hands.
	clockMat.AddCylinderZ(cx, cy, z2, z2+faceSign*0.06, radius*0.10, radius*0.08, 10, true, true)
	mchseAddClockHandZ(clockMat, cx, cy, z2+faceSign*0.04, hourAng, radius*0.52, radius*0.07)
	mchseAddClockHandZ(clockMat, cx, cy, z2+faceSign*0.05, minAng, radius*0.74, radius*0.05)
}

func mchseAddClockFaceX(trimMat, clockMat, glassMat *mchseSubmesh, xFace, cy, cz, faceSign, radius float64, segs int, hourAng, minAng float64) {
	x0 := xFace
	x1 := xFace + faceSign*0.14
	x2 := xFace + faceSign*0.20
	clockMat.AddCylinderX(x0, x1, cy, cz, radius*1.12, radius*1.08, segs, true, true)
	trimMat.AddCylinderX(x1, x1+faceSign*0.03, cy, cz, radius*0.92, radius*0.92, segs, true, true)
	glassMat.AddCylinderX(x1+faceSign*0.02, x2, cy, cz, radius*0.86, radius*0.86, segs, true, true)
	clockMat.AddCylinderX(x2, x2+faceSign*0.06, cy, cz, radius*0.10, radius*0.08, 10, true, true)
	mchseAddClockHandX(clockMat, x2+faceSign*0.04, cy, cz, hourAng, radius*0.52, radius*0.07)
	mchseAddClockHandX(clockMat, x2+faceSign*0.05, cy, cz, minAng, radius*0.74, radius*0.05)
}

func mchseAddClockHandZ(m *mchseSubmesh, cx, cy, cz, angle, length, width float64) {
	dx := math.Cos(angle)
	dy := math.Sin(angle)
	px := -dy * width * 0.5
	py := dx * width * 0.5
	ex := cx + dx*length
	ey := cy + dy*length
	// Oriented quad prism along Z thickness 0.04.
	tz := 0.02
	m.AddFlatQuad(cx+px, cy+py, cz+tz, ex+px, ey+py, cz+tz, ex-px, ey-py, cz+tz, cx-px, cy-py, cz+tz)
	m.AddFlatQuad(cx-px, cy-py, cz-tz, ex-px, ey-py, cz-tz, ex+px, ey+py, cz-tz, cx+px, cy+py, cz-tz)
}

func mchseAddClockHandX(m *mchseSubmesh, cx, cy, cz, angle, length, width float64) {
	dz := math.Cos(angle)
	dy := math.Sin(angle)
	pz := -dy * width * 0.5
	py := dz * width * 0.5
	ez := cz + dz*length
	ey := cy + dy*length
	tx := 0.02
	m.AddFlatQuad(cx+tx, cy+py, cz+pz, cx+tx, ey+py, ez+pz, cx+tx, ey-py, ez-pz, cx+tx, cy-py, cz-pz)
	m.AddFlatQuad(cx-tx, cy-py, cz-pz, cx-tx, ey-py, ez-pz, cx-tx, ey+py, ez+pz, cx-tx, cy+py, cz+pz)
}

func mchseAddTable(trimMat, topMat *mchseSubmesh, cx, baseY, cz, w, h, d float64) {
	topMat.AddBox(cx, baseY+h-0.05, cz, w, 0.10, d)
	legH := h - 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			trimMat.AddBox(cx+sx*(w*0.5-0.12), baseY+legH*0.5, cz+sz*(d*0.5-0.12), 0.10, legH, 0.10)
		}
	}
	// Modesty front apron.
	trimMat.AddBox(cx, baseY+h*0.56, cz-d*0.42, w-0.24, h*0.52, 0.06)
}

func mchseAddChair(trimMat, seatMat *mchseSubmesh, cx, baseY, cz, w, h float64) {
	seatY := baseY + 0.46
	seatMat.AddBox(cx, seatY, cz, w, 0.09, w*0.92)
	seatMat.AddBox(cx, seatY+(h-0.46)*0.5, cz-w*0.42, w*0.92, h-0.46, 0.09)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			trimMat.AddBox(cx+sx*(w*0.42), baseY+0.22, cz+sz*(w*0.38), 0.07, 0.44, 0.07)
		}
	}
}

func mchseAddPewZ(trimMat, woodMat *mchseSubmesh, cx, baseY, cz, length float64) {
	woodMat.AddBox(cx, baseY+0.44, cz, length, 0.08, 0.52)
	woodMat.AddBox(cx, baseY+0.78, cz+0.24, length, 0.64, 0.08)
	for _, sx := range []float64{-1, 1} {
		trimMat.AddBox(cx+sx*(length*0.5-0.06), baseY+0.52, cz, 0.12, 1.04, 0.62)
	}
}

func mchseAddPewX(trimMat, woodMat *mchseSubmesh, cx, baseY, cz, length float64) {
	woodMat.AddBox(cx, baseY+0.44, cz, 0.52, 0.08, length)
	woodMat.AddBox(cx-0.24, baseY+0.78, cz, 0.08, 0.64, length)
	for _, sz := range []float64{-1, 1} {
		trimMat.AddBox(cx, baseY+0.52, cz+sz*(length*0.5-0.06), 0.62, 1.04, 0.12)
	}
}

// ============================================================================
// Low-Level Indexed Mesh Primitives (Outward Unit Normals & Clean UVs)
// ============================================================================

type mchseSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mchseSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mchseNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mchseSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mchseSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz float64) {
	abx, aby, abz := bx-ax, by-ay, bz-az
	acx, acy, acz := cx-ax, cy-ay, cz-az
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	if nx*nx+ny*ny+nz*nz <= 1e-18 {
		return
	}
	nx, ny, nz = mchseNormalize3(nx, ny, nz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, 1, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, 0.5, 1)
	m.AddTri(ia, ib, ic)
}

func (m *mchseSubmesh) AddFlatQuad(ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64) {
	abx, aby, abz := bx-ax, by-ay, bz-az
	adx, ady, adz := dx-ax, dy-ay, dz-az
	nx := aby*adz - abz*ady
	ny := abz*adx - abx*adz
	nz := abx*ady - aby*adx
	if nx*nx+ny*ny+nz*nz <= 1e-18 {
		return
	}
	nx, ny, nz = mchseNormalize3(nx, ny, nz)
	uLen := math.Sqrt(abx*abx + aby*aby + abz*abz)
	vLen := math.Sqrt(adx*adx + ady*ady + adz*adz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, 0, 0)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, uLen, 0)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, uLen, vLen)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mchseSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddFlatQuad(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1)
	// -Z back
	m.AddFlatQuad(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0)
	// +X right
	m.AddFlatQuad(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1)
	// -X left
	m.AddFlatQuad(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0)
	// +Y top
	m.AddFlatQuad(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0)
	// -Y bottom
	m.AddFlatQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1)
}

func (m *mchseSubmesh) addTriangularPrismZ(cx, baseY, cz, width, height, depth float64) {
	if width <= 1e-9 || height <= 1e-9 || depth <= 1e-9 {
		return
	}
	x0, x1 := cx-width*0.5, cx+width*0.5
	y0, y1 := baseY, baseY+height
	z0, z1 := cz-depth*0.5, cz+depth*0.5

	// Front (+Z) and back (-Z) triangular faces.
	m.AddFlatTri(x0, y0, z1, x1, y0, z1, cx, y1, z1)
	m.AddFlatTri(x1, y0, z0, x0, y0, z0, cx, y1, z0)
	// Right slope (+X, +Y).
	m.AddFlatQuad(x1, y0, z1, x1, y0, z0, cx, y1, z0, cx, y1, z1)
	// Left slope (-X, +Y).
	m.AddFlatQuad(x0, y0, z0, x0, y0, z1, cx, y1, z1, cx, y1, z0)
	// Bottom (-Y).
	m.AddFlatQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1)
}

func (m *mchseSubmesh) addHipRoof(cx, baseY, cz, botL, botW, topL, topW, height float64) {
	if botL <= 1e-9 || botW <= 1e-9 || height <= 1e-9 {
		return
	}
	bx0, bx1 := cx-botL*0.5, cx+botL*0.5
	bz0, bz1 := cz-botW*0.5, cz+botW*0.5
	tx0, tx1 := cx-topL*0.5, cx+topL*0.5
	tz0, tz1 := cz-topW*0.5, cz+topW*0.5
	y0, y1 := baseY, baseY+height

	// +Z slope
	m.AddFlatQuad(bx0, y0, bz1, bx1, y0, bz1, tx1, y1, tz1, tx0, y1, tz1)
	// -Z slope
	m.AddFlatQuad(bx1, y0, bz0, bx0, y0, bz0, tx0, y1, tz0, tx1, y1, tz0)
	// +X slope
	m.AddFlatQuad(bx1, y0, bz1, bx1, y0, bz0, tx1, y1, tz0, tx1, y1, tz1)
	// -X slope
	m.AddFlatQuad(bx0, y0, bz0, bx0, y0, bz1, tx0, y1, tz1, tx0, y1, tz0)
	// Top deck (+Y)
	m.AddFlatQuad(tx0, y1, tz1, tx1, y1, tz1, tx1, y1, tz0, tx0, y1, tz0)
	// Bottom (-Y)
	m.AddFlatQuad(bx0, y0, bz0, bx1, y0, bz0, bx1, y0, bz1, bx0, y0, bz1)
}

func (m *mchseSubmesh) AddCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+1e-9 {
		return
	}
	h := y1 - y0
	slopeY := (rBot - rTop) / h
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mchseNormalize3(ca, slopeY, sa)
		ringBot[i] = m.AddVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		ringTop[i] = m.AddVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ringBot[i], ringTop[i], ringTop[i+1])
		m.AddTri(ringBot[i], ringTop[i+1], ringBot[i+1])
	}
	if capTop && rTop > 1e-6 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, pts[(i+1)%segs], pts[i])
		}
	}
	if capBot && rBot > 1e-6 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, pts[i], pts[(i+1)%segs])
		}
	}
}

func (m *mchseSubmesh) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if z0 > z1 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
		cap0, cap1 = cap1, cap0
	}
	if segs < 3 || z1 <= z0+1e-9 {
		return
	}
	dz := z1 - z0
	slopeZ := (r0 - r1) / dz
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mchseNormalize3(ca, sa, slopeZ)
		ring0[i] = m.AddVertex(cx+ca*r0, cy+sa*r0, z0, nx, ny, nz, u, 0)
		ring1[i] = m.AddVertex(cx+ca*r1, cy+sa*r1, z1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
	}
	if cap1 && r1 > 1e-6 {
		c := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(cx+ca*r1, cy+sa*r1, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c, pts[i], pts[(i+1)%segs])
		}
	}
	if cap0 && r0 > 1e-6 {
		c := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(cx+ca*r0, cy+sa*r0, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c, pts[(i+1)%segs], pts[i])
		}
	}
}

func (m *mchseSubmesh) AddCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
		cap0, cap1 = cap1, cap0
	}
	if segs < 3 || x1 <= x0+1e-9 {
		return
	}
	dx := x1 - x0
	slopeX := (r0 - r1) / dx
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mchseNormalize3(slopeX, sa, ca)
		ring0[i] = m.AddVertex(x0, cy+sa*r0, cz+ca*r0, nx, ny, nz, u, 0)
		ring1[i] = m.AddVertex(x1, cy+sa*r1, cz+ca*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring1[i+1], ring0[i+1])
		m.AddTri(ring0[i], ring1[i], ring1[i+1])
	}
	if cap1 && r1 > 1e-6 {
		c := m.AddVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(x1, cy+sa*r1, cz+ca*r1, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c, pts[(i+1)%segs], pts[i])
		}
	}
	if cap0 && r0 > 1e-6 {
		c := m.AddVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.AddVertex(x0, cy+sa*r0, cz+ca*r0, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(c, pts[i], pts[(i+1)%segs])
		}
	}
}

func (m *mchseSubmesh) AddDome(cx, baseY, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 2 || rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := baseY + ry*sp
			pz := cz + rz*cp*st
			nx := (cp * ct) / rx
			ny := sp / ry
			nz := (cp * st) / rz
			if r == rings {
				nx, ny, nz = 0, 1, 0
			}
			row[s] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// ============================================================================
// Math, RNG, Color & Atomic File Utilities
// ============================================================================

func mchseNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchseClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mchseRNG struct {
	state uint64
}

func mchseNewRNG(seed int64) *mchseRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchseRNG{state: s}
}

func (r *mchseRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchseRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mchseCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchseCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchseCleanZero(v[0]), mchseCleanZero(v[1]), mchseCleanZero(v[2])}
}

func mchseIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchseParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mchseSRGBToLinear(float64(r) / 255.0),
		mchseSRGBToLinear(float64(g) / 255.0),
		mchseSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mchseSRGBToLinear(c float64) float64 {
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

func mchseWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcourthouse-*.tmp")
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
