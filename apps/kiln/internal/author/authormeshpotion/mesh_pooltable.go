package authormeshpotion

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
	mpltDefaultPreset   = "classic"
	mpltDefaultSegments = 16
	mpltDefaultBalls    = true
	mpltDefaultCues     = true
	mpltDefaultRack     = true
	mpltDefaultSeed     = int64(1)

	mpltMinSegments = 8
	mpltMaxSegments = 48
)

// MeshPooltableOptions configures BuildMeshPooltable and WriteMeshPooltableGLB.
type MeshPooltableOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Balls       bool
	Cues        bool
	Rack        bool
	Segments    int
	Seed        int64
	WoodColor   string
	FeltColor   string
	BrassColor  string
	CueColor    string
	PocketColor string
}

// DefaultMeshPooltableOptions returns the default tavern billiard table generator options.
func DefaultMeshPooltableOptions() MeshPooltableOptions {
	return MeshPooltableOptions{
		Preset:   mpltDefaultPreset,
		Length:   0,
		Width:    0,
		Height:   0,
		Balls:    mpltDefaultBalls,
		Cues:     mpltDefaultCues,
		Rack:     mpltDefaultRack,
		Segments: mpltDefaultSegments,
		Seed:     mpltDefaultSeed,
	}
}

// MeshPooltableReport summarizes a BuildMeshPooltable or WriteMeshPooltableGLB run.
type MeshPooltableReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Balls     bool       `json:"balls"`
	Cues      bool       `json:"cues"`
	Rack      bool       `json:"rack"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpltPresetSpec struct {
	length      float64
	width       float64
	height      float64
	woodColor   string
	feltColor   string
	brassColor  string
	cueColor    string
	pocketColor string
	frameRough  float32
	frameMetal  float32
	metalRough  float32
	metalMetal  float32
}

func mpltPresetDefaults(preset string) mpltPresetSpec {
	switch preset {
	case "snooker":
		return mpltPresetSpec{
			length:      3.66,
			width:       1.88,
			height:      0.86,
			woodColor:   "#4d1f14",
			feltColor:   "#1b5e94",
			brassColor:  "#cfa244",
			cueColor:    "#d8b589",
			pocketColor: "#24140e",
			frameRough:  0.30,
			frameMetal:  0.04,
			metalRough:  0.24,
			metalMetal:  0.90,
		}
	case "barbox":
		return mpltPresetSpec{
			length:      2.24,
			width:       1.27,
			height:      0.80,
			woodColor:   "#362218",
			feltColor:   "#1d7540",
			brassColor:  "#c4ccd4",
			cueColor:    "#d4ae7e",
			pocketColor: "#1d1f24",
			frameRough:  0.42,
			frameMetal:  0.06,
			metalRough:  0.22,
			metalMetal:  0.92,
		}
	case "modern":
		return mpltPresetSpec{
			length:      2.60,
			width:       1.44,
			height:      0.79,
			woodColor:   "#22252b",
			feltColor:   "#535b64",
			brassColor:  "#cfd5dc",
			cueColor:    "#cdb28d",
			pocketColor: "#181a1f",
			frameRough:  0.36,
			frameMetal:  0.84,
			metalRough:  0.20,
			metalMetal:  0.94,
		}
	case "carom":
		return mpltPresetSpec{
			length:      2.84,
			width:       1.52,
			height:      0.78,
			woodColor:   "#662918",
			feltColor:   "#18588e",
			brassColor:  "#d4a84c",
			cueColor:    "#dab88c",
			pocketColor: "#261812",
			frameRough:  0.28,
			frameMetal:  0.04,
			metalRough:  0.24,
			metalMetal:  0.90,
		}
	default: // classic
		return mpltPresetSpec{
			length:      2.54,
			width:       1.42,
			height:      0.80,
			woodColor:   "#5a2416",
			feltColor:   "#186b3a",
			brassColor:  "#d2a648",
			cueColor:    "#d8b589",
			pocketColor: "#2b1810",
			frameRough:  0.30,
			frameMetal:  0.04,
			metalRough:  0.24,
			metalMetal:  0.90,
		}
	}
}

type mpltNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	balls       bool
	cues        bool
	rack        bool
	segments    int
	seed        int64
	woodColor   [3]float64
	feltColor   [3]float64
	brassColor  [3]float64
	cueColor    [3]float64
	pocketColor [3]float64
	spec        mpltPresetSpec
}

func mpltNormalizeOptions(opts MeshPooltableOptions) (mpltNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpltDefaultPreset
	}
	switch preset {
	case "classic", "snooker", "barbox", "modern", "carom":
	default:
		return mpltNormalizedOpts{}, fmt.Errorf("gen mesh pooltable: unsupported preset %q (want classic, snooker, barbox, modern, or carom)", opts.Preset)
	}

	spec := mpltPresetDefaults(preset)

	length := opts.Length
	if !mpltIsFinite(length) || length < 0 {
		return mpltNormalizedOpts{}, fmt.Errorf("gen mesh pooltable: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.length
	}

	width := opts.Width
	if !mpltIsFinite(width) || width < 0 {
		return mpltNormalizedOpts{}, fmt.Errorf("gen mesh pooltable: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	height := opts.Height
	if !mpltIsFinite(height) || height < 0 {
		return mpltNormalizedOpts{}, fmt.Errorf("gen mesh pooltable: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	if opts.Segments < mpltMinSegments || opts.Segments > mpltMaxSegments {
		return mpltNormalizedOpts{}, fmt.Errorf("gen mesh pooltable: segments must be in [%d, %d], got %d", mpltMinSegments, mpltMaxSegments, opts.Segments)
	}

	resolveColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mpltParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	woodColor, err := resolveColor(opts.WoodColor, spec.woodColor, "wood-color")
	if err != nil {
		return mpltNormalizedOpts{}, err
	}
	feltColor, err := resolveColor(opts.FeltColor, spec.feltColor, "felt-color")
	if err != nil {
		return mpltNormalizedOpts{}, err
	}
	brassColor, err := resolveColor(opts.BrassColor, spec.brassColor, "brass-color")
	if err != nil {
		return mpltNormalizedOpts{}, err
	}
	cueColor, err := resolveColor(opts.CueColor, spec.cueColor, "cue-color")
	if err != nil {
		return mpltNormalizedOpts{}, err
	}
	pocketColor, err := resolveColor(opts.PocketColor, spec.pocketColor, "pocket-color")
	if err != nil {
		return mpltNormalizedOpts{}, err
	}

	return mpltNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		balls:       opts.Balls,
		cues:        opts.Cues,
		rack:        opts.Rack,
		segments:    opts.Segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		feltColor:   feltColor,
		brassColor:  brassColor,
		cueColor:    cueColor,
		pocketColor: pocketColor,
		spec:        spec,
	}, nil
}

type mpltMeshSet struct {
	frame      *mpltSubmesh
	felt       *mpltSubmesh
	metal      *mpltSubmesh
	pocket     *mpltSubmesh
	cue        *mpltSubmesh
	ballWhite  *mpltSubmesh
	ballRed    *mpltSubmesh
	ballYellow *mpltSubmesh
	ballBlue   *mpltSubmesh
	ballBlack  *mpltSubmesh
}

// BuildMeshPooltable constructs a deterministic procedural billiard/pool/snooker/carom table prop model.
func BuildMeshPooltable(opts MeshPooltableOptions) (*scenemodel.Built, MeshPooltableReport, error) {
	cfg, err := mpltNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPooltableReport{}, err
	}

	ms := &mpltMeshSet{
		frame:      &mpltSubmesh{},
		felt:       &mpltSubmesh{},
		metal:      &mpltSubmesh{},
		pocket:     &mpltSubmesh{},
		cue:        &mpltSubmesh{},
		ballWhite:  &mpltSubmesh{},
		ballRed:    &mpltSubmesh{},
		ballYellow: &mpltSubmesh{},
		ballBlue:   &mpltSubmesh{},
		ballBlack:  &mpltSubmesh{},
	}
	rng := mpltNewRNG(cfg.seed)

	switch cfg.preset {
	case "classic":
		mpltBuildClassic(cfg, rng, ms)
	case "snooker":
		mpltBuildSnooker(cfg, rng, ms)
	case "barbox":
		mpltBuildBarbox(cfg, rng, ms)
	case "modern":
		mpltBuildModern(cfg, rng, ms)
	case "carom":
		mpltBuildCarom(cfg, rng, ms)
	}

	makeMat := func(name string, rgb [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(rgb[0]),
				Y: float32(rgb[1]),
				Z: float32(rgb[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	whiteRGB, _ := mpltParseHexRGBLinear("#f4f1e6")
	redRGB, _ := mpltParseHexRGBLinear("#c82220")
	yellowRGB, _ := mpltParseHexRGBLinear("#e5b81a")
	blueRGB, _ := mpltParseHexRGBLinear("#1e52a8")
	blackRGB, _ := mpltParseHexRGBLinear("#16181c")

	entries := []struct {
		mesh *mpltSubmesh
		mat  scenemodel.Material
	}{
		{ms.frame, makeMat("pooltable_frame", cfg.woodColor, cfg.spec.frameRough, cfg.spec.frameMetal)},
		{ms.felt, makeMat("pooltable_felt", cfg.feltColor, 0.88, 0.0)},
		{ms.metal, makeMat("pooltable_metal", cfg.brassColor, cfg.spec.metalRough, cfg.spec.metalMetal)},
		{ms.pocket, makeMat("pooltable_pocket", cfg.pocketColor, 0.62, 0.05)},
		{ms.cue, makeMat("pooltable_cue", cfg.cueColor, 0.32, 0.04)},
		{ms.ballWhite, makeMat("pooltable_ball_white", whiteRGB, 0.08, 0.02)},
		{ms.ballRed, makeMat("pooltable_ball_red", redRGB, 0.08, 0.02)},
		{ms.ballYellow, makeMat("pooltable_ball_yellow", yellowRGB, 0.08, 0.02)},
		{ms.ballBlue, makeMat("pooltable_ball_blue", blueRGB, 0.10, 0.02)},
		{ms.ballBlack, makeMat("pooltable_ball_black", blackRGB, 0.08, 0.02)},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   e.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pooltable")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPooltableReport{}, fmt.Errorf("gen mesh pooltable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pooltable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pooltable",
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

	rep := MeshPooltableReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Balls:     cfg.balls,
		Cues:      cfg.cues,
		Rack:      cfg.rack,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mpltCleanVec3(bMin),
		BoundsMax: mpltCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPooltableGLB generates a procedural billiard table prop and writes it atomically to outPath.
func WriteMeshPooltableGLB(outPath string, opts MeshPooltableOptions) (MeshPooltableReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPooltableReport{}, errors.New("gen mesh pooltable: output path is required")
	}

	built, rep, err := BuildMeshPooltable(opts)
	if err != nil {
		return MeshPooltableReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPooltableReport{}, fmt.Errorf("gen mesh pooltable: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPooltableReport{}, fmt.Errorf("gen mesh pooltable: mkdir: %w", err)
	}
	if err := mpltWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPooltableReport{}, fmt.Errorf("gen mesh pooltable: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mpltTableGeom holds derived layout dimensions for a billiard table.
type mpltTableGeom struct {
	L         float64 // total length along X
	W         float64 // total width along Z
	H         float64 // top of rails Y
	railW     float64 // wooden rail frame width
	cushW     float64 // inner cloth cushion width
	railH     float64 // rail height above bed
	bedY      float64 // playing cloth surface Y
	apronH    float64 // cabinet apron height below rail bottom
	apronBotY float64 // bottom of cabinet apron
	playHalfL float64 // half playing length inside cushions
	playHalfW float64 // half playing width inside cushions
	pocketR   float64 // pocket opening radius
	ballR     float64 // billiard ball radius
}

func mpltComputeGeom(cfg mpltNormalizedOpts, railFrac, apronFrac, pocketScale, ballScale float64) mpltTableGeom {
	L, W, H := cfg.length, cfg.width, cfg.height
	minPlan := math.Min(L, W)
	railW := minPlan * railFrac
	cushW := railW * 0.34
	railH := H * 0.058
	bedY := H - railH
	apronH := H * apronFrac
	apronBotY := bedY - apronH
	if apronBotY < H*0.12 {
		apronBotY = H * 0.12
		apronH = bedY - apronBotY
	}
	playHalfL := L*0.5 - railW - cushW
	playHalfW := W*0.5 - railW - cushW
	if playHalfL < L*0.2 {
		playHalfL = L * 0.2
	}
	if playHalfW < W*0.2 {
		playHalfW = W * 0.2
	}
	pocketR := minPlan * 0.042 * pocketScale
	ballR := math.Min(minPlan*0.020*ballScale, railH*0.56)
	return mpltTableGeom{
		L:         L,
		W:         W,
		H:         H,
		railW:     railW,
		cushW:     cushW,
		railH:     railH,
		bedY:      bedY,
		apronH:    apronH,
		apronBotY: apronBotY,
		playHalfL: playHalfL,
		playHalfW: playHalfW,
		pocketR:   pocketR,
		ballR:     ballR,
	}
}

// mpltBuildClassic builds a rich mahogany 8-foot tavern pool table with 4 turned legs,
// emerald baize bed, inlaid ivory sights, 6 leather-webbed drop pockets with brass corner
// castings, racked 15 billiard balls + cue ball, 2 resting cues, and blue chalk cube.
func mpltBuildClassic(cfg mpltNormalizedOpts, rng *mpltRNG, ms *mpltMeshSet) {
	g := mpltComputeGeom(cfg, 0.088, 0.20, 1.0, 1.0)
	segs := cfg.segments

	// Slate playing bed & sub-frame.
	mpltAddPlayingBed(ms.felt, ms.frame, g)

	// Deep mahogany cabinet apron with lower molding & decorative side panels.
	mpltAddCabinetApron(ms.frame, g, true)

	// 4 turned mahogany Victorian legs with brass leveling feet.
	legOffX := g.L*0.5 - g.railW*1.35
	legOffZ := g.W*0.5 - g.railW*1.35
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpltAddTurnedLeg(ms.frame, ms.metal, sx*legOffX, sz*legOffZ, g.apronBotY+g.apronH*0.25, g.railW*0.72, segs, false)
		}
	}

	// Segmented cushion rails around 6 pockets + ivory diamond sights.
	mpltAddPocketedRails(ms.frame, ms.felt, ms.ballWhite, g, true)

	// 6 brass castings + leather-webbed drop pockets.
	mpltAddDropPockets(ms.metal, ms.pocket, g, segs, true, true)

	// Racked 15 billiard balls + cue ball + wooden triangle rack.
	if cfg.balls {
		mpltAddPoolBalls(ms, g, cfg.rack, segs, rng)
	} else if cfg.rack {
		mpltAddTriangleRack(ms.cue, g.playHalfL*0.42, g.bedY, 0, g.ballR)
	}

	// 2 resting pool cues + blue chalk cube.
	if cfg.cues {
		mpltAddRestingCues(ms.cue, ms.ballWhite, ms.ballBlack, ms.ballBlue, g, segs, rng)
	}
}

// mpltBuildSnooker builds a 12-foot championship snooker table on 6 turned legs with
// tournament blue baize, rounded brass pocket plates, baulk-line markings, and snooker ball setup.
func mpltBuildSnooker(cfg mpltNormalizedOpts, rng *mpltRNG, ms *mpltMeshSet) {
	g := mpltComputeGeom(cfg, 0.072, 0.19, 0.86, 0.90)
	segs := cfg.segments

	// Slate playing bed & sub-frame.
	mpltAddPlayingBed(ms.felt, ms.frame, g)

	// Baulk line & D-zone cloth marking strips (thin raised white cloth lines).
	baulkX := -g.playHalfL * 0.54
	lineW := g.ballR * 0.18
	lineH := 0.0012
	mpltAddBox(ms.ballWhite, baulkX, g.bedY+lineH*0.5, 0, lineW, lineH, g.playHalfW*1.96)
	// Semicircular D-zone arc on baulk side.
	dRad := g.playHalfW * 0.34
	dSegs := segs
	for i := 0; i < dSegs; i++ {
		a0 := math.Pi*0.5 + math.Pi*float64(i)/float64(dSegs)
		a1 := math.Pi*0.5 + math.Pi*float64(i+1)/float64(dSegs)
		p0 := mpltVec3{baulkX + dRad*math.Cos(a0), g.bedY + lineH*0.5, dRad * math.Sin(a0)}
		p1 := mpltVec3{baulkX + dRad*math.Cos(a1), g.bedY + lineH*0.5, dRad * math.Sin(a1)}
		mpltAddOrientedBox(ms.ballWhite, p0, p1, lineW*0.5, lineH*0.5)
	}

	// Reinforced tournament mahogany apron.
	mpltAddCabinetApron(ms.frame, g, true)

	// 6 heavy turned tournament legs (4 corners + 2 center under side pockets).
	legOffX := g.L*0.5 - g.railW*1.40
	legOffZ := g.W*0.5 - g.railW*1.40
	for _, lx := range []float64{-legOffX, 0, legOffX} {
		for _, sz := range []float64{-1, 1} {
			mpltAddTurnedLeg(ms.frame, ms.metal, lx, sz*legOffZ, g.apronBotY+g.apronH*0.25, g.railW*0.76, segs, true)
		}
	}

	// Segmented cushion rails with brass sights.
	mpltAddPocketedRails(ms.frame, ms.felt, ms.metal, g, false)

	// 6 snooker pockets with brass plates, hanging nets, and brass return runners.
	mpltAddDropPockets(ms.metal, ms.pocket, g, segs, true, true)

	// Snooker ball setup: 15 red balls in triangle + 6 colors + white cue ball.
	if cfg.balls {
		mpltAddSnookerBalls(ms, g, cfg.rack, segs, rng)
	} else if cfg.rack {
		mpltAddTriangleRack(ms.cue, g.playHalfL*0.44, g.bedY, 0, g.ballR)
	}

	// 2 resting snooker cues + chalk.
	if cfg.cues {
		mpltAddRestingCues(ms.cue, ms.ballWhite, ms.ballBlack, ms.ballBlue, g, segs, rng)
	}
}

// mpltBuildBarbox builds a compact coin-operated pub pool table with solid pedestal base,
// side ball-return viewing window, chrome coin push-chute, and heavy corner bumpers.
func mpltBuildBarbox(cfg mpltNormalizedOpts, rng *mpltRNG, ms *mpltMeshSet) {
	g := mpltComputeGeom(cfg, 0.092, 0.34, 1.0, 1.0)
	segs := cfg.segments

	// Slate bed & frame.
	mpltAddPlayingBed(ms.felt, ms.frame, g)

	// Upper cabinet body.
	bodyW := g.L - g.railW*0.55
	bodyD := g.W - g.railW*0.55
	mpltAddUnderBed(ms.frame, g, bodyW, g.apronH, bodyD)

	// Chrome lower trim strip around cabinet.
	trimH := g.H * 0.028
	mpltAddBox(ms.metal, 0, g.apronBotY+trimH*0.5, 0, bodyW+0.012, trimH, bodyD+0.012)

	// Solid tapered pedestal base supporting internal ball return.
	footH := g.H * 0.055
	pedTopY := g.apronBotY
	pedH := pedTopY - footH
	pedL := bodyW * 0.78
	pedW := bodyD * 0.74
	mpltAddBox(ms.frame, 0, footH+pedH*0.5, 0, pedL, pedH, pedW)
	// Base plinth skirt.
	mpltAddBox(ms.pocket, 0, footH+pedH*0.10, 0, pedL+0.025, pedH*0.20, pedW+0.025)

	// 4 heavy chrome leveling feet grounded at Y = 0.
	footOffX := pedL * 0.42
	footOffZ := pedW * 0.40
	footR := g.railW * 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpltAddCylinderOriented(ms.metal,
				mpltVec3{sx * footOffX, 0, sz * footOffZ},
				mpltVec3{sx * footOffX, footH * 0.35, sz * footOffZ},
				footR, footR*0.92, segs, true, true)
			mpltAddCylinderOriented(ms.metal,
				mpltVec3{sx * footOffX, footH * 0.35, sz * footOffZ},
				mpltVec3{sx * footOffX, footH + 0.02, sz * footOffZ},
				footR*0.52, footR*0.52, segs, false, true)
		}
	}

	// Chrome coin push-chute & coin door on +Z front apron.
	frontZ := bodyD * 0.5
	chuteX := -bodyW * 0.22
	chuteY := g.apronBotY + g.apronH*0.54
	chuteW := g.L * 0.11
	chuteH := g.apronH * 0.44
	// Faceplate.
	mpltAddBox(ms.metal, chuteX, chuteY, frontZ+0.012, chuteW, chuteH, 0.024)
	// Protruding push-chute plunger & handle.
	mpltAddBox(ms.metal, chuteX, chuteY+chuteH*0.08, frontZ+0.042, chuteW*0.52, chuteH*0.28, 0.045)
	mpltAddBox(ms.pocket, chuteX, chuteY-chuteH*0.22, frontZ+0.026, chuteW*0.42, chuteH*0.18, 0.010)
	// Coin service door on pedestal front.
	doorH := pedH * 0.54
	doorW := pedL * 0.20
	mpltAddBox(ms.pocket, chuteX, footH+pedH*0.52, pedW*0.5+0.008, doorW, doorH, 0.016)
	mpltAddBox(ms.metal, chuteX, footH+pedH*0.52, pedW*0.5+0.018, doorW*0.86, doorH*0.86, 0.008)

	// Side ball-return viewing window on +Z front right (+X side) with visible captured balls.
	winX := bodyW * 0.22
	winY := g.apronBotY + g.apronH*0.42
	winW := g.L * 0.24
	winH := g.apronH * 0.44
	// Chrome outer bezel frame (4 bars around recessed cavity).
	bezelT := 0.018
	mpltAddBox(ms.metal, winX, winY+winH*0.5, frontZ+0.014, winW+bezelT*2, bezelT, 0.028)
	mpltAddBox(ms.metal, winX, winY-winH*0.5, frontZ+0.014, winW+bezelT*2, bezelT, 0.028)
	mpltAddBox(ms.metal, winX-winW*0.5-bezelT*0.5, winY, frontZ+0.014, bezelT, winH, 0.028)
	mpltAddBox(ms.metal, winX+winW*0.5+bezelT*0.5, winY, frontZ+0.014, bezelT, winH, 0.028)
	// Dark interior tray backing.
	mpltAddBox(ms.pocket, winX, winY, frontZ+0.003, winW, winH, 0.008)
	// Return balls visible in viewing tray.
	trayBalls := []*mpltSubmesh{ms.ballRed, ms.ballYellow, ms.ballBlue, ms.ballBlack}
	ballSpacing := g.ballR * 2.15
	startBX := winX - ballSpacing*1.5
	for i, bm := range trayBalls {
		bx := startBX + float64(i)*ballSpacing
		mpltAddSphere(bm, bx, winY-winH*0.16+g.ballR*0.65, frontZ+0.012, g.ballR*0.82, max(8, segs/2))
	}

	// Segmented cushion rails with white sights.
	mpltAddPocketedRails(ms.frame, ms.felt, ms.ballWhite, g, true)

	// Heavy brushed chrome corner bumpers & flush pockets (no hanging leather nets).
	mpltAddDropPockets(ms.metal, ms.pocket, g, segs, false, true)

	// Racked balls + cue ball.
	if cfg.balls {
		mpltAddPoolBalls(ms, g, cfg.rack, segs, rng)
	} else if cfg.rack {
		mpltAddTriangleRack(ms.cue, g.playHalfL*0.42, g.bedY, 0, g.ballR)
	}

	// 2 resting pub cues + chalk.
	if cfg.cues {
		mpltAddRestingCues(ms.cue, ms.ballWhite, ms.ballBlack, ms.ballBlue, g, segs, rng)
	}
}

// mpltBuildModern builds an architectural matte-black brushed-steel X-frame luxury billiard table
// with slate-gray cloth, flush thin apron, and brushed chrome pocket trims.
func mpltBuildModern(cfg mpltNormalizedOpts, rng *mpltRNG, ms *mpltMeshSet) {
	g := mpltComputeGeom(cfg, 0.078, 0.11, 0.96, 1.0)
	segs := cfg.segments

	// Slate playing bed & slim steel sub-frame.
	mpltAddPlayingBed(ms.felt, ms.frame, g)

	// Slim minimalist steel apron with brushed chrome lower edge accent.
	bodyW := g.L - g.railW*0.35
	bodyD := g.W - g.railW*0.35
	mpltAddUnderBed(ms.frame, g, bodyW, g.apronH, bodyD)
	mpltAddBox(ms.metal, 0, g.apronBotY+0.006, 0, bodyW+0.008, 0.012, bodyD+0.008)

	// Twin architectural matte-black steel X-frame leg assemblies + central stretcher.
	frameX := g.L * 0.30
	spanZ := g.W * 0.38
	beamHalfW := g.railW * 0.34
	beamHalfH := g.railW * 0.30
	footH := 0.018
	topY := g.apronBotY + 0.01
	diagBotY := footH + beamHalfH*1.1
	diagTopY := topY - beamHalfH*0.9
	for _, sx := range []float64{-1, 1} {
		x := sx * frameX
		// Diagonal steel X beams anchored between top and bottom spreader bars.
		mpltAddOrientedBox(ms.frame,
			mpltVec3{x, diagBotY, -spanZ * 0.96},
			mpltVec3{x, diagTopY, spanZ * 0.96},
			beamHalfW, beamHalfH)
		mpltAddOrientedBox(ms.frame,
			mpltVec3{x, diagBotY, spanZ * 0.96},
			mpltVec3{x, diagTopY, -spanZ * 0.96},
			beamHalfW, beamHalfH)
		// Top & bottom horizontal steel spreader bars.
		mpltAddBox(ms.frame, x, topY-beamHalfH*0.6, 0, beamHalfW*2.2, beamHalfH*1.6, spanZ*2.05)
		mpltAddBox(ms.frame, x, footH+beamHalfH*0.6, 0, beamHalfW*2.2, beamHalfH*1.2, spanZ*2.05)
		// Brushed chrome floor glide pads grounded at Y = 0.
		for _, sz := range []float64{-1, 1} {
			mpltAddBox(ms.metal, x, footH*0.5, sz*spanZ*0.88, beamHalfW*2.4, footH, beamHalfW*2.8)
		}
	}
	// Central longitudinal tension beam joining the two X-frames.
	midY := footH + (topY-footH)*0.50
	mpltAddBox(ms.frame, 0, midY, 0, frameX*2.0, beamHalfH*1.8, beamHalfW*2.0)
	mpltAddBox(ms.metal, 0, midY, 0, frameX*2.02, beamHalfH*0.45, beamHalfW*2.15)

	// Minimalist rails with flush chrome sights.
	mpltAddPocketedRails(ms.frame, ms.felt, ms.metal, g, false)

	// Flush brushed-chrome pocket collars (no hanging nets).
	mpltAddDropPockets(ms.metal, ms.pocket, g, segs, false, false)

	// Racked balls + cue ball.
	if cfg.balls {
		mpltAddPoolBalls(ms, g, cfg.rack, segs, rng)
	} else if cfg.rack {
		mpltAddTriangleRack(ms.cue, g.playHalfL*0.42, g.bedY, 0, g.ballR)
	}

	// 2 resting cues + chalk.
	if cfg.cues {
		mpltAddRestingCues(ms.cue, ms.ballWhite, ms.ballBlack, ms.ballBlue, g, segs, rng)
	}
}

// mpltBuildCarom builds a pocketless European mahogany carom billiard table with
// uninterrupted cushion rails, 4 sculpted tapered legs, and 3 carom balls (red, white, yellow).
func mpltBuildCarom(cfg mpltNormalizedOpts, rng *mpltRNG, ms *mpltMeshSet) {
	g := mpltComputeGeom(cfg, 0.084, 0.19, 1.0, 1.06)
	segs := cfg.segments

	// Slate playing bed & frame.
	mpltAddPlayingBed(ms.felt, ms.frame, g)

	// Sculpted European mahogany cabinet apron.
	mpltAddCabinetApron(ms.frame, g, true)

	// 4 sculpted flared European legs with brass sabots.
	legOffX := g.L*0.5 - g.railW*1.45
	legOffZ := g.W*0.5 - g.railW*1.45
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpltAddCaromLeg(ms.frame, ms.metal, sx*legOffX, sz*legOffZ, g.apronBotY+g.apronH*0.22, g.railW*0.74, segs)
		}
	}

	// Continuous pocketless mahogany top rails & uninterrupted inner cushion bumpers.
	mpltAddCaromRails(ms.frame, ms.felt, ms.metal, g)

	// 3 iconic carom balls: white, yellow, red.
	if cfg.balls {
		mpltAddCaromBalls(ms, g, segs, rng)
	}

	// 2 resting carom cues + chalk.
	if cfg.cues {
		mpltAddRestingCues(ms.cue, ms.ballWhite, ms.ballBlack, ms.ballBlue, g, segs, rng)
	}
}

// mpltAddPlayingBed adds the felt playing surface and solid slate/frame support slab.
func mpltAddPlayingBed(felt, frame *mpltSubmesh, g mpltTableGeom) {
	slabT := g.railH * 0.55
	// Felt cloth top layer.
	mpltAddBox(felt, 0, g.bedY-mpltClothT*0.5, 0, g.L-g.railW*mpltClothInset, mpltClothT, g.W-g.railW*mpltClothInset)
	// Structural slate backing below cloth.
	mpltAddBox(frame, 0, g.bedY-mpltClothT-slabT*0.5, 0, g.L-g.railW*0.7, slabT, g.W-g.railW*0.7)
}

const (
	mpltClothT     = 0.010 // thickness of the cloth in metres
	mpltClothInset = 1.2   // how much smaller than the table the cloth is, in rail widths
)

// mpltAddUnderBed adds a box of the cabinet, l by h by w and level with the playing surface, with a recess for the cloth: its top would lie in the plane of the cloth and show through it.
func mpltAddUnderBed(frame *mpltSubmesh, g mpltTableGeom, l, h, w float64) {
	mpltAddBox(frame, 0, g.bedY-(h+mpltClothT)*0.5, 0, l, h-mpltClothT, w)
	clothL, clothW := g.L-g.railW*mpltClothInset, g.W-g.railW*mpltClothInset
	y := g.bedY - mpltClothT*0.5
	for _, s := range []float64{-1, 1} {
		mpltAddBox(frame, 0, y, s*(w+clothW)*0.25, l, mpltClothT, (w-clothW)*0.5)
		mpltAddBox(frame, s*(l+clothL)*0.25, y, 0, (l-clothL)*0.5, mpltClothT, clothW)
	}
}

// mpltAddCabinetApron builds the mahogany/wood cabinet apron with molded trim and optional side panels.
func mpltAddCabinetApron(frame *mpltSubmesh, g mpltTableGeom, paneled bool) {
	bodyL := g.L - g.railW*0.65
	bodyW := g.W - g.railW*0.65
	mpltAddUnderBed(frame, g, bodyL, g.apronH, bodyW)

	// Lower flared molding skirt.
	mouldH := g.apronH * 0.16
	mpltAddBox(frame, 0, g.apronBotY+mouldH*0.5, 0, bodyL+0.028, mouldH, bodyW+0.028)

	if paneled {
		panelH := g.apronH * 0.48
		panelY := g.apronBotY + g.apronH*0.54
		panelT := 0.012
		// 2 raised decorative panels on each long side.
		longPanelL := bodyL * 0.36
		for _, sz := range []float64{-1, 1} {
			for _, sx := range []float64{-1, 1} {
				mpltAddBox(frame, sx*bodyL*0.24, panelY, sz*(bodyW*0.5+panelT*0.5), longPanelL, panelH, panelT)
			}
		}
		// 1 raised decorative panel on each short end.
		shortPanelW := bodyW * 0.64
		for _, sx := range []float64{-1, 1} {
			mpltAddBox(frame, sx*(bodyL*0.5+panelT*0.5), panelY, 0, panelT, panelH, shortPanelW)
		}
	}
}

// mpltAddTurnedLeg builds a lathed Victorian/tournament wooden leg grounded at Y = 0 with a brass foot ferrule.
func mpltAddTurnedLeg(frame, metal *mpltSubmesh, cx, cz, topY, maxR float64, segs int, heavy bool) {
	footH := topY * 0.08
	if footH < 0.025 {
		footH = 0.025
	}
	// Brass leveling foot pad & ferrule grounded at Y = 0.
	footProfile := []mpltProfilePt{
		{y: 0.0, r: maxR * 0.62},
		{y: footH * 0.32, r: maxR * 0.64},
		{y: footH * 0.50, r: maxR * 0.48},
		{y: footH, r: maxR * 0.52},
	}
	mpltAddLathe(metal, cx, cz, footProfile, segs, true, true)

	// Turned baluster wooden shaft from footH to topY.
	bulb := 0.88
	if heavy {
		bulb = 0.98
	}
	span := topY - footH
	legProfile := []mpltProfilePt{
		{y: footH, r: maxR * 0.48},
		{y: footH + span*0.08, r: maxR * 0.72},
		{y: footH + span*0.16, r: maxR * 0.52},
		{y: footH + span*0.28, r: maxR * 0.60},
		{y: footH + span*0.48, r: maxR * bulb},
		{y: footH + span*0.64, r: maxR * (bulb * 0.92)},
		{y: footH + span*0.74, r: maxR * 0.64},
		{y: footH + span*0.80, r: maxR * 0.84},
		{y: footH + span*0.88, r: maxR * 0.78},
		{y: topY, r: maxR * 0.96},
	}
	mpltAddLathe(frame, cx, cz, legProfile, segs, true, true)

	// Square capital block anchoring leg to cabinet apron.
	capH := span * 0.14
	mpltAddBox(frame, cx, topY-capH*0.5, cz, maxR*1.92, capH, maxR*1.92)
}

// mpltAddCaromLeg builds a sleek tapered European carom leg with brass sabot foot grounded at Y = 0.
func mpltAddCaromLeg(frame, metal *mpltSubmesh, cx, cz, topY, maxR float64, segs int) {
	footH := topY * 0.10
	if footH < 0.03 {
		footH = 0.03
	}
	mpltAddCylinderOriented(metal,
		mpltVec3{cx, 0, cz},
		mpltVec3{cx, footH, cz},
		maxR*0.46, maxR*0.54, segs, true, true)
	mpltAddCylinderOriented(frame,
		mpltVec3{cx, footH, cz},
		mpltVec3{cx, topY * 0.82, cz},
		maxR*0.54, maxR*0.92, segs, true, true)
	// Decorative collar ring + upper capital block.
	mpltAddCylinderOriented(metal,
		mpltVec3{cx, topY * 0.80, cz},
		mpltVec3{cx, topY * 0.84, cz},
		maxR*0.96, maxR*0.96, segs, true, true)
	mpltAddBox(frame, cx, topY*0.92, cz, maxR*1.95, topY*0.16, maxR*1.95)
}

// mpltAddPocketedRails builds 6 segmented rails around corner & side pockets with inner felt cushions and diamond sights.
func mpltAddPocketedRails(frame, felt, sight *mpltSubmesh, g mpltTableGeom, diamondSights bool) {
	railMidY := g.bedY + g.railH*0.5
	cushH := g.railH * 0.78
	cushMidY := g.bedY + cushH*0.5
	cornerGap := g.pocketR * 1.45
	sideGap := g.pocketR * 1.18

	// 4 long rail segments (+Z and -Z, split on either side of X=0 side pocket).
	segStart := sideGap
	segEnd := g.L*0.5 - cornerGap
	segLen := segEnd - segStart
	segMidX := 0.5 * (segStart + segEnd)
	railZ := g.W*0.5 - g.railW*0.5
	cushZ := g.playHalfW + g.cushW*0.5

	cushSegStart := sideGap * 0.96
	cushSegEnd := g.playHalfL - g.pocketR*0.72
	cushSegLen := cushSegEnd - cushSegStart
	cushSegMidX := 0.5 * (cushSegStart + cushSegEnd)

	for _, sz := range []float64{-1, 1} {
		for _, sx := range []float64{-1, 1} {
			// Outer wooden/steel top rail.
			mpltAddBox(frame, sx*segMidX, railMidY, sz*railZ, segLen, g.railH, g.railW)
			// Inner baize-wrapped cushion bumper.
			if cushSegLen > 0.02 {
				mpltAddBox(felt, sx*cushSegMidX, cushMidY, sz*cushZ, cushSegLen, cushH, g.cushW)
			}
			// 3 inlaid rail sights per half-rail.
			for k := 1; k <= 3; k++ {
				t := float64(k) / 4.0
				px := sx * (segStart + segLen*t)
				mpltAddSight(sight, px, g.H+0.001, sz*railZ, g.railW*0.12, diamondSights)
			}
		}
	}

	// 2 short end rails (-X and +X).
	endLen := g.W - cornerGap*2.0
	railX := g.L*0.5 - g.railW*0.5
	cushX := g.playHalfL + g.cushW*0.5
	cushEndLen := (g.playHalfW - g.pocketR*0.72) * 2.0

	for _, sx := range []float64{-1, 1} {
		mpltAddBox(frame, sx*railX, railMidY, 0, g.railW, g.railH, endLen)
		if cushEndLen > 0.02 {
			mpltAddBox(felt, sx*cushX, cushMidY, 0, g.cushW, cushH, cushEndLen)
		}
		for k := -1; k <= 1; k++ {
			pz := float64(k) * endLen * 0.25
			mpltAddSight(sight, sx*railX, g.H+0.001, pz, g.railW*0.12, diamondSights)
		}
	}
}

// mpltAddCaromRails builds continuous pocketless mitered mahogany rails and uninterrupted inner cushions.
func mpltAddCaromRails(frame, felt, sight *mpltSubmesh, g mpltTableGeom) {
	railMidY := g.bedY + g.railH*0.5
	cushH := g.railH * 0.78
	cushMidY := g.bedY + cushH*0.5
	railZ := g.W*0.5 - g.railW*0.5
	railX := g.L*0.5 - g.railW*0.5
	cushZ := g.playHalfW + g.cushW*0.5
	cushX := g.playHalfL + g.cushW*0.5

	// Full-length long rails (+Z and -Z).
	for _, sz := range []float64{-1, 1} {
		mpltAddBox(frame, 0, railMidY, sz*railZ, g.L, g.railH, g.railW)
		mpltAddBox(felt, 0, cushMidY, sz*cushZ, g.playHalfL*2.0+g.cushW*2.0, cushH, g.cushW)
		for k := -3; k <= 3; k++ {
			px := float64(k) * (g.playHalfL / 4.0)
			mpltAddSight(sight, px, g.H+0.001, sz*railZ, g.railW*0.11, true)
		}
	}

	// Short end rails between long rails (-X and +X).
	innerW := g.W - g.railW*2.0
	for _, sx := range []float64{-1, 1} {
		mpltAddBox(frame, sx*railX, railMidY, 0, g.railW, g.railH, innerW)
		mpltAddBox(felt, sx*cushX, cushMidY, 0, g.cushW, cushH, g.playHalfW*2.0)
		for k := -1; k <= 1; k++ {
			pz := float64(k) * (g.playHalfW * 0.5)
			mpltAddSight(sight, sx*railX, g.H+0.001, pz, g.railW*0.11, true)
		}
	}

	// Decorative brass corner inlay plates on top of the 4 mitered corners.
	plateW := g.railW * 0.92
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpltAddBox(sight, sx*railX, g.H+0.0015, sz*railZ, plateW, 0.003, plateW)
		}
	}
}

func mpltAddSight(m *mpltSubmesh, x, y, z, r float64, diamond bool) {
	if diamond {
		// Flat diamond inlay.
		mpltAddBox(m, x, y, z, r*1.4, 0.002, r*0.8)
	} else {
		mpltAddBox(m, x, y, z, r*0.85, 0.002, r*0.85)
	}
}

// mpltAddDropPockets builds the 4 corner and 2 side pockets: brass/chrome castings,
// recessed dark pocket openings, and optional hanging leather-webbed drop baskets.
func mpltAddDropPockets(metal, pocket *mpltSubmesh, g mpltTableGeom, segs int, hangingNets, heavyBumpers bool) {
	pSegs := max(10, segs)
	pocketTopY := g.bedY + 0.002
	pocketDepth := g.apronH * 0.85
	if !hangingNets {
		pocketDepth = g.railH * 1.15
	}

	cornerX := g.L*0.5 - g.railW*0.55
	cornerZ := g.W*0.5 - g.railW*0.55
	bumpH := g.railH * 1.06
	if heavyBumpers {
		bumpH = g.railH * 1.12
	}

	// 4 corner pockets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * cornerX
			pz := sz * cornerZ

			// Dark recessed pocket cup/liner.
			mpltAddCylinderOriented(pocket,
				mpltVec3{px, g.bedY - pocketDepth*0.35, pz},
				mpltVec3{px, pocketTopY, pz},
				g.pocketR*0.88, g.pocketR*0.98, pSegs, true, true)

			// Curved brass/chrome corner casting rim wrapping outer corner.
			baseAngle := math.Atan2(sz, sx)
			mpltAddTorusArc(metal, px, g.H-g.railH*0.18, pz,
				g.pocketR*1.08, g.railH*0.36,
				baseAngle-math.Pi*0.62, baseAngle+math.Pi*0.62, max(8, pSegs/2), 8)
			// Corner casting cap skirt.
			mpltAddCylinderOriented(metal,
				mpltVec3{px + sx*g.pocketR*0.26, g.H - bumpH, pz + sz*g.pocketR*0.26},
				mpltVec3{px + sx*g.pocketR*0.26, g.H + 0.003, pz + sz*g.pocketR*0.26},
				g.pocketR*0.96, g.pocketR*0.92, max(8, pSegs/2), true, true)

			// Hanging leather-webbed drop basket underneath apron.
			if hangingNets {
				mpltAddHangingNet(pocket, px, g.bedY-pocketDepth*0.25, pz, g.pocketR*0.86, pocketDepth*0.82, max(8, pSegs/2))
			}
		}
	}

	// 2 side pockets (at X = 0, Z = ±sideZ).
	sideZ := g.W*0.5 - g.railW*0.50
	for _, sz := range []float64{-1, 1} {
		pz := sz * sideZ
		mpltAddCylinderOriented(pocket,
			mpltVec3{0, g.bedY - pocketDepth*0.35, pz},
			mpltVec3{0, pocketTopY, pz},
			g.pocketR*0.82, g.pocketR*0.92, pSegs, true, true)

		baseAngle := math.Pi * 0.5
		if sz < 0 {
			baseAngle = -math.Pi * 0.5
		}
		mpltAddTorusArc(metal, 0, g.H-g.railH*0.18, pz,
			g.pocketR*1.02, g.railH*0.34,
			baseAngle-math.Pi*0.55, baseAngle+math.Pi*0.55, max(8, pSegs/2), 8)

		if hangingNets {
			mpltAddHangingNet(pocket, 0, g.bedY-pocketDepth*0.25, pz, g.pocketR*0.80, pocketDepth*0.78, max(8, pSegs/2))
		}
	}
}

func mpltAddHangingNet(pocket *mpltSubmesh, cx, topY, cz, topR, depth float64, segs int) {
	pts := []mpltProfilePt{
		{y: topY - depth, r: topR * 0.42},
		{y: topY - depth*0.72, r: topR * 0.72},
		{y: topY - depth*0.35, r: topR * 0.88},
		{y: topY, r: topR},
	}
	mpltAddLathe(pocket, cx, cz, pts, segs, true, false)
}

// mpltAddPoolBalls places a racked 15-ball billiard triangle at the foot spot (+X),
// optional wooden triangle rack around it, and a white cue ball at the head spot (-X).
func mpltAddPoolBalls(ms *mpltMeshSet, g mpltTableGeom, withRack bool, segs int, rng *mpltRNG) {
	ballSegs := max(8, min(segs, 20))
	r := g.ballR
	cy := g.bedY + r
	apexX := g.playHalfL * 0.42

	// 15-ball color pattern: index 4 (row 2, col 1) is the black 8-ball.
	palette := []*mpltSubmesh{
		ms.ballYellow,
		ms.ballBlue, ms.ballRed,
		ms.ballRed, ms.ballBlack, ms.ballYellow,
		ms.ballBlue, ms.ballYellow, ms.ballRed, ms.ballBlue,
		ms.ballRed, ms.ballBlue, ms.ballYellow, ms.ballRed, ms.ballYellow,
	}

	dx := r * math.Sqrt(3.0) * 1.02
	dz := r * 2.02
	idx := 0
	for row := 0; row < 5; row++ {
		bx := apexX + float64(row)*dx
		startZ := -float64(row) * dz * 0.5
		for col := 0; col <= row; col++ {
			bz := startZ + float64(col)*dz
			jx := (rng.Float64() - 0.5) * r * 0.04
			jz := (rng.Float64() - 0.5) * r * 0.04
			mpltAddSphere(palette[idx], bx+jx, cy, bz+jz, r, ballSegs)
			idx++
		}
	}

	if withRack {
		mpltAddTriangleRack(ms.cue, apexX, g.bedY, 0, r)
	}

	// White cue ball at head spot (-X) with subtle deterministic offset.
	cueX := -g.playHalfL*0.48 + (rng.Float64()-0.5)*r*1.8
	cueZ := (rng.Float64() - 0.5) * g.playHalfW * 0.35
	mpltAddSphere(ms.ballWhite, cueX, cy, cueZ, r, ballSegs)
}

// mpltAddSnookerBalls places 15 red balls in a triangle + colored spot balls + white cue ball.
func mpltAddSnookerBalls(ms *mpltMeshSet, g mpltTableGeom, withRack bool, segs int, rng *mpltRNG) {
	ballSegs := max(8, min(segs, 20))
	r := g.ballR
	cy := g.bedY + r
	apexX := g.playHalfL * 0.44

	dx := r * math.Sqrt(3.0) * 1.02
	dz := r * 2.02
	for row := 0; row < 5; row++ {
		bx := apexX + float64(row)*dx
		startZ := -float64(row) * dz * 0.5
		for col := 0; col <= row; col++ {
			bz := startZ + float64(col)*dz
			jx := (rng.Float64() - 0.5) * r * 0.03
			jz := (rng.Float64() - 0.5) * r * 0.03
			mpltAddSphere(ms.ballRed, bx+jx, cy, bz+jz, r, ballSegs)
		}
	}

	if withRack {
		mpltAddTriangleRack(ms.cue, apexX, g.bedY, 0, r)
	}

	// Colored snooker spots: black behind pack, pink in front of apex, blue at center,
	// yellow & brown along baulk line, white cue ball in D-zone.
	mpltAddSphere(ms.ballBlack, apexX+4.0*dx+r*3.8, cy, 0, r, ballSegs)
	mpltAddSphere(ms.ballRed, apexX-r*2.4, cy, 0, r, ballSegs)
	mpltAddSphere(ms.ballBlue, 0, cy, 0, r, ballSegs)

	baulkX := -g.playHalfL * 0.54
	dRad := g.playHalfW * 0.34
	mpltAddSphere(ms.ballYellow, baulkX, cy, dRad, r, ballSegs)
	mpltAddSphere(ms.cue, baulkX, cy, 0, r, ballSegs)
	mpltAddSphere(ms.ballBlue, baulkX, cy, -dRad, r, ballSegs)

	cueX := baulkX - dRad*0.42 + (rng.Float64()-0.5)*r*1.2
	cueZ := (rng.Float64() - 0.5) * dRad * 0.6
	mpltAddSphere(ms.ballWhite, cueX, cy, cueZ, r, ballSegs)
}

// mpltAddCaromBalls places the 3 European carom billiard balls (white, yellow, red).
func mpltAddCaromBalls(ms *mpltMeshSet, g mpltTableGeom, segs int, rng *mpltRNG) {
	ballSegs := max(10, min(segs, 24))
	r := g.ballR
	cy := g.bedY + r
	jx := (rng.Float64() - 0.5) * r * 2.5
	jz := (rng.Float64() - 0.5) * r * 2.5

	mpltAddSphere(ms.ballRed, g.playHalfL*0.48+jx, cy, jz*0.4, r, ballSegs)
	mpltAddSphere(ms.ballWhite, -g.playHalfL*0.46-jx*0.5, cy, g.playHalfW*0.18+jz*0.5, r, ballSegs)
	mpltAddSphere(ms.ballYellow, -g.playHalfL*0.46+jx*0.3, cy, -g.playHalfW*0.18-jz*0.5, r, ballSegs)
}

// mpltAddTriangleRack builds a wooden triangular billiard ball rack around the 15-ball apex.
func mpltAddTriangleRack(wood *mpltSubmesh, apexX, bedY, centerZ, ballR float64) {
	rackH := ballR * 1.25
	barThick := ballR * 0.32
	midY := bedY + rackH*0.5

	dx := ballR * math.Sqrt(3.0) * 1.02
	dz := ballR * 2.02
	// 3 outer triangle vertices enveloping the 5 rows of balls.
	vApex := mpltVec3{apexX - ballR*2.25, midY, centerZ}
	vBackPos := mpltVec3{apexX + 4.0*dx + ballR*1.28, midY, centerZ + 2.0*dz + ballR*2.05}
	vBackNeg := mpltVec3{apexX + 4.0*dx + ballR*1.28, midY, centerZ - 2.0*dz - ballR*2.05}

	mpltAddOrientedBox(wood, vApex, vBackPos, barThick*0.5, rackH*0.5)
	mpltAddOrientedBox(wood, vBackPos, vBackNeg, barThick*0.5, rackH*0.5)
	mpltAddOrientedBox(wood, vBackNeg, vApex, barThick*0.5, rackH*0.5)
}

// mpltAddRestingCues places 2 tapered wooden pool cues resting across the table rails
// plus a blue billiard chalk cube on the rail.
func mpltAddRestingCues(cueWood, ferrule, grip, chalk *mpltSubmesh, g mpltTableGeom, segs int, rng *mpltRNG) {
	cueSegs := max(8, min(segs, 16))
	cueLen := math.Min(1.46, g.L*0.62)
	buttR := g.ballR * 0.56
	tipR := g.ballR * 0.22

	// Cue 1: resting diagonally across the -Z rail and head rail.
	jitter1 := (rng.Float64() - 0.5) * 0.08
	c1Start := mpltVec3{-g.L*0.48 + jitter1, g.H + buttR, -g.W*0.5 + g.railW*0.45}
	c1End := mpltVec3{c1Start.x + cueLen*0.97, g.H + tipR, -g.W*0.5 + g.railW*0.55 + cueLen*0.10}
	mpltAddPoolCue(cueWood, ferrule, grip, c1Start, c1End, buttR, tipR, cueSegs)

	// Cue 2: resting along the +Z rail near the foot end.
	jitter2 := (rng.Float64() - 0.5) * 0.08
	c2Start := mpltVec3{g.L*0.47 + jitter2, g.H + buttR, g.W*0.5 - g.railW*0.42}
	c2End := mpltVec3{c2Start.x - cueLen*0.96, g.H + tipR, g.W*0.5 - g.railW*0.58 - cueLen*0.09}
	mpltAddPoolCue(cueWood, ferrule, grip, c2Start, c2End, buttR, tipR, cueSegs)

	// Blue billiard chalk cube resting on the -X rail corner.
	chalkSize := g.ballR * 0.85
	chalkX := -g.L*0.5 + g.railW*0.5
	chalkZ := g.W*0.24 + (rng.Float64()-0.5)*0.08
	mpltAddBox(chalk, chalkX, g.H+chalkSize*0.5, chalkZ, chalkSize, chalkSize, chalkSize)
}

func mpltAddPoolCue(wood, ferrule, grip *mpltSubmesh, pButt, pTip mpltVec3, buttR, tipR float64, segs int) {
	lerp := func(t float64) mpltVec3 {
		return mpltVec3{
			x: pButt.x + (pTip.x-pButt.x)*t,
			y: pButt.y + (pTip.y-pButt.y)*t,
			z: pButt.z + (pTip.z-pButt.z)*t,
		}
	}
	rad := func(t float64) float64 {
		return buttR + (tipR-buttR)*t
	}
	// Rubber bumper & dark linen grip wrap (0.00 -> 0.32).
	mpltAddCylinderOriented(grip, lerp(0.0), lerp(0.32), rad(0.0), rad(0.32), segs, true, false)
	// Tapered maple wooden shaft (0.32 -> 0.96).
	mpltAddCylinderOriented(wood, lerp(0.32), lerp(0.96), rad(0.32), rad(0.96), segs, false, false)
	// White ivory ferrule (0.96 -> 0.985).
	mpltAddCylinderOriented(ferrule, lerp(0.96), lerp(0.985), rad(0.96), rad(0.985), segs, false, false)
	// Leather tip (0.985 -> 1.00).
	mpltAddCylinderOriented(grip, lerp(0.985), lerp(1.0), rad(0.985), rad(1.0)*0.94, segs, false, true)
}

// --- Geometry Primitives ---

type mpltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpltSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpltNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpltSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mpltVec3 struct {
	x, y, z float64
}

func mpltAdd(a, b mpltVec3) mpltVec3 { return mpltVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpltSub(a, b mpltVec3) mpltVec3 { return mpltVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpltScale(a mpltVec3, s float64) mpltVec3 { return mpltVec3{a.x * s, a.y * s, a.z * s} }

func mpltCross(a, b mpltVec3) mpltVec3 {
	return mpltVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpltUnit(a mpltVec3) mpltVec3 {
	nx, ny, nz := mpltNormalize3(a.x, a.y, a.z)
	return mpltVec3{nx, ny, nz}
}

func mpltOrthoBasis(axis mpltVec3) (mpltVec3, mpltVec3, mpltVec3) {
	w := mpltUnit(axis)
	ref := mpltVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpltVec3{1, 0, 0}
	}
	u := mpltUnit(mpltCross(ref, w))
	v := mpltUnit(mpltCross(w, u))
	return u, v, w
}

// mpltAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mpltAddBox(m *mpltSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mpltVec3, nx, ny, nz float64) {
		a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddTri(a, b, c)
		m.AddTri(a, c, d)
	}

	// +Y top
	addFace(mpltVec3{x0, y1, z1}, mpltVec3{x1, y1, z1}, mpltVec3{x1, y1, z0}, mpltVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addFace(mpltVec3{x0, y0, z0}, mpltVec3{x1, y0, z0}, mpltVec3{x1, y0, z1}, mpltVec3{x0, y0, z1}, 0, -1, 0)
	// +Z front
	addFace(mpltVec3{x0, y0, z1}, mpltVec3{x1, y0, z1}, mpltVec3{x1, y1, z1}, mpltVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addFace(mpltVec3{x1, y0, z0}, mpltVec3{x0, y0, z0}, mpltVec3{x0, y1, z0}, mpltVec3{x1, y1, z0}, 0, 0, -1)
	// +X right
	addFace(mpltVec3{x1, y0, z1}, mpltVec3{x1, y0, z0}, mpltVec3{x1, y1, z0}, mpltVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addFace(mpltVec3{x0, y0, z0}, mpltVec3{x0, y0, z1}, mpltVec3{x0, y1, z1}, mpltVec3{x0, y1, z0}, -1, 0, 0)
}

// mpltAddOrientedBox adds a rectangular beam from p0 to p1 with cross-section half-extents (halfU, halfV).
func mpltAddOrientedBox(m *mpltSubmesh, p0, p1 mpltVec3, halfU, halfV float64) {
	axis := mpltSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || halfU <= 1e-8 || halfV <= 1e-8 {
		return
	}
	u, v, w := mpltOrthoBasis(axis)
	du := mpltScale(u, halfU)
	dv := mpltScale(v, halfV)

	corner := func(base mpltVec3, su, sv float64) mpltVec3 {
		return mpltAdd(base, mpltAdd(mpltScale(du, su), mpltScale(dv, sv)))
	}

	c000 := corner(p0, -1, -1)
	c100 := corner(p0, 1, -1)
	c110 := corner(p0, 1, 1)
	c010 := corner(p0, -1, 1)

	c001 := corner(p1, -1, -1)
	c101 := corner(p1, 1, -1)
	c111 := corner(p1, 1, 1)
	c011 := corner(p1, -1, 1)

	addFace := func(q0, q1, q2, q3, n mpltVec3) {
		a := m.AddVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, 0, 0)
		b := m.AddVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, 1, 0)
		c := m.AddVertex(q2.x, q2.y, q2.z, n.x, n.y, n.z, 1, 1)
		d := m.AddVertex(q3.x, q3.y, q3.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(a, b, c)
		m.AddTri(a, c, d)
	}

	// +u, -u, +v, -v, +w, -w (verified CCW outward for right-handed (u, v, w))
	addFace(c100, c110, c111, c101, u)
	addFace(c010, c000, c001, c011, mpltScale(u, -1))
	addFace(c010, c011, c111, c110, v)
	addFace(c100, c101, c001, c000, mpltScale(v, -1))
	addFace(c001, c101, c111, c011, w)
	addFace(c000, c010, c110, c100, mpltScale(w, -1))
}

type mpltProfilePt struct {
	y float64
	r float64
}

// mpltAddLathe revolves a vertical profile around (cx, y, cz) with outward normals and UVs.
func mpltAddLathe(m *mpltSubmesh, cx, cz float64, pts []mpltProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		r0 := pts[0].r
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r0*c, y0, cz+r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		r1 := last.r
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r1*c, y1, cz+r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mpltAddCylinderOriented adds a tapered cylinder from p0 to p1 with outward normals and UVs.
func mpltAddCylinderOriented(m *mpltSubmesh, p0, p1 mpltVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mpltSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpltOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpltVec3, rad, angle float64) mpltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpltAdd(base, mpltAdd(mpltScale(uAxis, rad*c), mpltScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpltAdd(mpltScale(uAxis, c), mpltScale(vAxis, s))
		return mpltUnit(mpltAdd(mpltScale(radDir, nr), mpltScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		n0 := ringNorm(t0)
		n1 := ringNorm(t1)
		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mpltScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mpltAddSphere adds a UV sphere centered at (cx, cy, cz) with radius r.
func mpltAddSphere(m *mpltSubmesh, cx, cy, cz, r float64, segs int) {
	if r <= 1e-8 || segs < 6 {
		return
	}
	rings := max(6, segs/2+2)
	for i := 0; i < rings; i++ {
		phi0 := math.Pi * float64(i) / float64(rings)
		phi1 := math.Pi * float64(i+1) / float64(rings)
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)

		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)

		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			n00 := mpltVec3{sp0 * ct0, cp0, sp0 * st0}
			n01 := mpltVec3{sp0 * ct1, cp0, sp0 * st1}
			n11 := mpltVec3{sp1 * ct1, cp1, sp1 * st1}
			n10 := mpltVec3{sp1 * ct0, cp1, sp1 * st0}

			va := m.AddVertex(cx+r*n00.x, cy+r*n00.y, cz+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(cx+r*n01.x, cy+r*n01.y, cz+r*n01.z, n01.x, n01.y, n01.z, u1, v0)
			vc := m.AddVertex(cx+r*n11.x, cy+r*n11.y, cz+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(cx+r*n10.x, cy+r*n10.y, cz+r*n10.z, n10.x, n10.y, n10.z, u0, v1)

			if i > 0 {
				m.AddTri(va, vb, vc)
			}
			if i < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mpltAddTorusArc builds a horizontal curved torus arc around (cx, cy, cz) from startAngle to endAngle in XZ.
func mpltAddTorusArc(m *mpltSubmesh, cx, cy, cz, majorR, minorR, startAngle, endAngle float64, arcSegs, minorSegs int) {
	if arcSegs < 3 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	eval := func(a, b float64) (mpltVec3, mpltVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		nx, ny, nz := ca*cb, sb, sa*cb
		px := cx + (majorR+minorR*cb)*ca
		py := cy + minorR*sb
		pz := cz + (majorR+minorR*cb)*sa
		return mpltVec3{px, py, pz}, mpltVec3{nx, ny, nz}
	}
	span := endAngle - startAngle
	for i := 0; i < arcSegs; i++ {
		a0 := startAngle + span*float64(i)/float64(arcSegs)
		a1 := startAngle + span*float64(i+1)/float64(arcSegs)
		u0 := float64(i) / float64(arcSegs)
		u1 := float64(i+1) / float64(arcSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := eval(a0, b0)
			p10, n10 := eval(a1, b0)
			p11, n11 := eval(a1, b1)
			p01, n01 := eval(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vd, vc)
			m.AddTri(va, vc, vb)
		}
	}
}

// --- Math, PRNG, Color & File Utilities ---

func mpltNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mpltRNG struct {
	state uint64
}

func mpltNewRNG(seed int64) *mpltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpltRNG{state: s}
}

func (r *mpltRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpltRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpltCleanZero(v[0]), mpltCleanZero(v[1]), mpltCleanZero(v[2])}
}

func mpltIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpltParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpltSRGBToLinear(float64(r) / 255.0),
		mpltSRGBToLinear(float64(g) / 255.0),
		mpltSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpltSRGBToLinear(c float64) float64 {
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

func mpltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpooltable-*.tmp")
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
