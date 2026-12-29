package authormeshcatapult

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
	mbxgDefaultPreset      = "ring"
	mbxgDefaultSize        = 6.10
	mbxgDefaultDeckHeight  = 1.00
	mbxgDefaultPostHeight  = 1.45
	mbxgDefaultRopes       = 4
	mbxgDefaultStairs      = true
	mbxgDefaultStools      = true
	mbxgDefaultSegments    = 16
	mbxgDefaultSeed        = int64(1)
	mbxgDefaultCanvasColor = "#d8d4c8"
	mbxgDefaultSkirtColor  = "#1b2a4a"
	mbxgDefaultRedColor    = "#c82428"
	mbxgDefaultBlueColor   = "#1f4ea8"
	mbxgDefaultWhiteColor  = "#eceae4"
	mbxgDefaultMetalColor  = "#8c96a2"

	mbxgMinRopes    = 2
	mbxgMaxRopes    = 8
	mbxgMinSegments = 6
	mbxgMaxSegments = 48
)

// MeshBoxingOptions configures BuildMeshBoxing and WriteMeshBoxingGLB.
type MeshBoxingOptions struct {
	Preset      string
	Size        float64
	DeckHeight  float64
	PostHeight  float64
	Ropes       int
	Stairs      bool
	Stools      bool
	Segments    int
	Seed        int64
	CanvasColor string
	SkirtColor  string
	RedColor    string
	BlueColor   string
	WhiteColor  string
	MetalColor  string
}

// DefaultMeshBoxingOptions returns the default championship boxing ring and arena generator options.
func DefaultMeshBoxingOptions() MeshBoxingOptions {
	return MeshBoxingOptions{
		Preset:      mbxgDefaultPreset,
		Size:        mbxgDefaultSize,
		DeckHeight:  mbxgDefaultDeckHeight,
		PostHeight:  mbxgDefaultPostHeight,
		Ropes:       mbxgDefaultRopes,
		Stairs:      mbxgDefaultStairs,
		Stools:      mbxgDefaultStools,
		Segments:    mbxgDefaultSegments,
		Seed:        mbxgDefaultSeed,
		CanvasColor: mbxgDefaultCanvasColor,
		SkirtColor:  mbxgDefaultSkirtColor,
		RedColor:    mbxgDefaultRedColor,
		BlueColor:   mbxgDefaultBlueColor,
		WhiteColor:  mbxgDefaultWhiteColor,
		MetalColor:  mbxgDefaultMetalColor,
	}
}

// MeshBoxingReport summarizes a BuildMeshBoxing or WriteMeshBoxingGLB run.
type MeshBoxingReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Size        float64    `json:"size"`
	DeckHeight  float64    `json:"deckHeight"`
	PostHeight  float64    `json:"postHeight"`
	Ropes       int        `json:"ropes"`
	Stairs      bool       `json:"stairs"`
	Stools      bool       `json:"stools"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbxgNormalizedOpts struct {
	preset      string
	size        float64
	deckHeight  float64
	postHeight  float64
	ropes       int
	stairs      bool
	stools      bool
	segments    int
	seed        int64
	canvasColor [3]float64
	skirtColor  [3]float64
	redColor    [3]float64
	blueColor   [3]float64
	whiteColor  [3]float64
	metalColor  [3]float64
}

func mbxgNormalizeOptions(opts MeshBoxingOptions) (mbxgNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbxgDefaultPreset
	}
	switch preset {
	case "ring", "octagon", "gymbag", "vintage", "cyber":
	default:
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: unsupported preset %q (want ring, octagon, gymbag, vintage, or cyber)", opts.Preset)
	}

	if !mbxgIsFinite(opts.Size) || opts.Size <= 0 {
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: size must be finite and > 0, got %v", opts.Size)
	}
	if !mbxgIsFinite(opts.DeckHeight) || opts.DeckHeight <= 0 {
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: deck-height must be finite and > 0, got %v", opts.DeckHeight)
	}
	if !mbxgIsFinite(opts.PostHeight) || opts.PostHeight <= 0 {
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: post-height must be finite and > 0, got %v", opts.PostHeight)
	}
	if opts.Ropes < mbxgMinRopes || opts.Ropes > mbxgMaxRopes {
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: ropes must be in [%d, %d], got %d", mbxgMinRopes, mbxgMaxRopes, opts.Ropes)
	}
	if opts.Segments < mbxgMinSegments || opts.Segments > mbxgMaxSegments {
		return mbxgNormalizedOpts{}, fmt.Errorf("gen mesh boxing: segments must be in [%d, %d], got %d", mbxgMinSegments, mbxgMaxSegments, opts.Segments)
	}

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mbxgParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	canvasColor, err := parseColor(opts.CanvasColor, mbxgDefaultCanvasColor, "canvas-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}
	skirtColor, err := parseColor(opts.SkirtColor, mbxgDefaultSkirtColor, "skirt-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}
	redColor, err := parseColor(opts.RedColor, mbxgDefaultRedColor, "red-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}
	blueColor, err := parseColor(opts.BlueColor, mbxgDefaultBlueColor, "blue-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}
	whiteColor, err := parseColor(opts.WhiteColor, mbxgDefaultWhiteColor, "white-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}
	metalColor, err := parseColor(opts.MetalColor, mbxgDefaultMetalColor, "metal-color")
	if err != nil {
		return mbxgNormalizedOpts{}, err
	}

	return mbxgNormalizedOpts{
		preset:      preset,
		size:        opts.Size,
		deckHeight:  opts.DeckHeight,
		postHeight:  opts.PostHeight,
		ropes:       opts.Ropes,
		stairs:      opts.Stairs,
		stools:      opts.Stools,
		segments:    opts.Segments,
		seed:        opts.Seed,
		canvasColor: canvasColor,
		skirtColor:  skirtColor,
		redColor:    redColor,
		blueColor:   blueColor,
		whiteColor:  whiteColor,
		metalColor:  metalColor,
	}, nil
}

type mbxgBuckets struct {
	canvas *mbxgSubmesh
	skirt  *mbxgSubmesh
	red    *mbxgSubmesh
	blue   *mbxgSubmesh
	white  *mbxgSubmesh
	metal  *mbxgSubmesh
	accent *mbxgSubmesh
}

// BuildMeshBoxing constructs a deterministic procedural boxing ring, MMA octagon cage,
// gym punching-bag training rig, 1920s vintage boxing ring, or sci-fi cyber combat arena.
func BuildMeshBoxing(opts MeshBoxingOptions) (*scenemodel.Built, MeshBoxingReport, error) {
	cfg, err := mbxgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBoxingReport{}, err
	}

	b := &mbxgBuckets{
		canvas: &mbxgSubmesh{},
		skirt:  &mbxgSubmesh{},
		red:    &mbxgSubmesh{},
		blue:   &mbxgSubmesh{},
		white:  &mbxgSubmesh{},
		metal:  &mbxgSubmesh{},
		accent: &mbxgSubmesh{},
	}
	rng := mbxgNewRNG(cfg.seed)

	switch cfg.preset {
	case "ring":
		mbxgBuildRing(cfg, rng, b)
	case "octagon":
		mbxgBuildOctagon(cfg, rng, b)
	case "gymbag":
		mbxgBuildGymBag(cfg, rng, b)
	case "vintage":
		mbxgBuildVintage(cfg, rng, b)
	case "cyber":
		mbxgBuildCyber(cfg, rng, b)
	}

	type mbxgMatSpec struct {
		name     string
		mesh     *mbxgSubmesh
		color    [3]float64
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	canvasRough, canvasMetal := float32(0.86), float32(0.0)
	skirtRough, skirtMetal := float32(0.76), float32(0.04)
	redRough, redMetal := float32(0.42), float32(0.05)
	blueRough, blueMetal := float32(0.42), float32(0.05)
	whiteRough, whiteMetal := float32(0.62), float32(0.02)
	metalRough, metalMetal := float32(0.28), float32(0.84)

	accentName := "boxing_brass"
	accentColor := [3]float64{0.72, 0.50, 0.14}
	accentRough, accentMetal := float32(0.24), float32(0.88)
	var redEmissive, blueEmissive, accentEmissive math3d.Vec3

	switch cfg.preset {
	case "octagon":
		canvasRough, canvasMetal = 0.80, 0.02
		skirtRough, skirtMetal = 0.56, 0.18
		metalRough, metalMetal = 0.34, 0.82
	case "gymbag":
		canvasRough, canvasMetal = 0.78, 0.02
		skirtRough, skirtMetal = 0.62, 0.04
		redRough, redMetal = 0.38, 0.06
		blueRough, blueMetal = 0.40, 0.06
		accentName = "boxing_wood"
		accentColor = [3]float64{0.34, 0.18, 0.07}
		accentRough, accentMetal = 0.54, 0.02
	case "vintage":
		canvasRough, canvasMetal = 0.90, 0.0
		skirtRough, skirtMetal = 0.72, 0.02
		whiteRough, whiteMetal = 0.88, 0.0
		metalRough, metalMetal = 0.42, 0.76
		accentName = "boxing_lamp_glow"
		accentColor = [3]float64{1.0, 0.82, 0.48}
		accentRough, accentMetal = 0.15, 0.0
		accentEmissive = math3d.Vec3{X: 1.4, Y: 1.05, Z: 0.55}
	case "cyber":
		canvasRough, canvasMetal = 0.34, 0.48
		skirtRough, skirtMetal = 0.28, 0.76
		redRough, redMetal = 0.14, 0.10
		blueRough, blueMetal = 0.14, 0.10
		metalRough, metalMetal = 0.22, 0.90
		redEmissive = math3d.Vec3{
			X: float32(cfg.redColor[0]) * 1.9,
			Y: float32(cfg.redColor[1]) * 1.9,
			Z: float32(cfg.redColor[2]) * 1.9,
		}
		blueEmissive = math3d.Vec3{
			X: float32(cfg.blueColor[0]) * 1.9,
			Y: float32(cfg.blueColor[1]) * 1.9,
			Z: float32(cfg.blueColor[2]) * 1.9,
		}
		accentName = "boxing_holo_core"
		accentColor = [3]float64{0.10, 0.85, 0.96}
		accentRough, accentMetal = 0.12, 0.08
		accentEmissive = math3d.Vec3{X: 0.22, Y: 1.55, Z: 1.85}
	}

	specs := []mbxgMatSpec{
		{name: "boxing_canvas", mesh: b.canvas, color: cfg.canvasColor, rough: canvasRough, metal: canvasMetal},
		{name: "boxing_skirt", mesh: b.skirt, color: cfg.skirtColor, rough: skirtRough, metal: skirtMetal},
		{name: "boxing_red", mesh: b.red, color: cfg.redColor, rough: redRough, metal: redMetal, emissive: redEmissive},
		{name: "boxing_blue", mesh: b.blue, color: cfg.blueColor, rough: blueRough, metal: blueMetal, emissive: blueEmissive},
		{name: "boxing_white", mesh: b.white, color: cfg.whiteColor, rough: whiteRough, metal: whiteMetal},
		{name: "boxing_metal", mesh: b.metal, color: cfg.metalColor, rough: metalRough, metal: metalMetal},
		{name: accentName, mesh: b.accent, color: accentColor, rough: accentRough, metal: accentMetal, emissive: accentEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if s.emissive.X > 0 || s.emissive.Y > 0 || s.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: s.name,
				BaseColor: math3d.Vec4{
					X: float32(s.color[0]),
					Y: float32(s.color[1]),
					Z: float32(s.color[2]),
					W: 1.0,
				},
				Roughness: s.rough,
				Metallic:  s.metal,
				Emissive:  s.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boxing_arena")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBoxingReport{}, fmt.Errorf("gen mesh boxing: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boxing_arena": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boxing_arena",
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

	rep := MeshBoxingReport{
		Preset:      cfg.preset,
		Size:        cfg.size,
		DeckHeight:  cfg.deckHeight,
		PostHeight:  cfg.postHeight,
		Ropes:       cfg.ropes,
		Stairs:      cfg.stairs,
		Stools:      cfg.stools,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mbxgCleanVec3(bMin),
		BoundsMax:   mbxgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBoxingGLB generates a procedural boxing/fighting arena GLB and writes it atomically to outPath.
func WriteMeshBoxingGLB(outPath string, opts MeshBoxingOptions) (MeshBoxingReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBoxingReport{}, errors.New("gen mesh boxing: output path is required")
	}

	built, rep, err := BuildMeshBoxing(opts)
	if err != nil {
		return MeshBoxingReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBoxingReport{}, fmt.Errorf("gen mesh boxing: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBoxingReport{}, fmt.Errorf("gen mesh boxing: mkdir: %w", err)
	}
	if err := mbxgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBoxingReport{}, fmt.Errorf("gen mesh boxing: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mbxgBuildRing builds a championship elevated square canvas boxing ring on a steel
// skirted platform with twin steel corner entry stairs, 4 heavy steel corner posts with
// red/blue/white padded corner cushions, taut horizontal tensioned ropes linked by
// turnbuckles & spacer straps, corner fighter stools, and a ringside brass bell.
func mbxgBuildRing(cfg mbxgNormalizedOpts, rng *mbxgRNG, b *mbxgBuckets) {
	S := cfg.size
	D := cfg.deckHeight
	P := cfg.postHeight
	segs := cfg.segments
	half := S * 0.5
	apronH := D * 0.88
	matT := math.Max(0.06, D*0.12)

	// Structural steel base plinth & corner/mid support piers grounded at Y = 0.
	mbxgAddBox(b.metal, 0, D*0.04, 0, S*0.92, D*0.08, S*0.92)
	pierW := math.Max(0.09, S*0.018)
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			if ix == 0 && iz == 0 {
				continue
			}
			px := float64(ix) * (half * 0.86)
			pz := float64(iz) * (half * 0.86)
			mbxgAddBox(b.metal, px, (D-matT)*0.5, pz, pierW, D-matT, pierW)
		}
	}

	// Skirted platform apron around all 4 sides with subtle pleated panels.
	mbxgAddBox(b.skirt, 0, D-matT-apronH*0.5, 0, S*0.985, apronH, S*0.985)
	pleatCount := 8
	pleatW := (S * 0.90) / float64(pleatCount*2)
	for side := 0; side < 4; side++ {
		for i := 0; i < pleatCount; i++ {
			t := -0.45 + 0.90*(float64(i)+0.5)/float64(pleatCount)
			off := t * S
			if side%2 == 0 {
				sgn := 1.0
				if side == 2 {
					sgn = -1.0
				}
				mbxgAddBox(b.skirt, off, D-matT-apronH*0.48, sgn*(half*0.992), pleatW, apronH*0.92, 0.025)
			} else {
				sgn := 1.0
				if side == 3 {
					sgn = -1.0
				}
				mbxgAddBox(b.skirt, sgn*(half*0.992), D-matT-apronH*0.48, off, 0.025, apronH*0.92, pleatW)
			}
		}
	}

	// Taut padded canvas mat deck with overhanging edge trim.
	mbxgAddBox(b.canvas, 0, D-matT*0.5, 0, S, matT, S)
	// Center championship ring border inlays on top of canvas.
	inlayY := D + 0.0025
	inlayHalf := half * 0.72
	inlayW := math.Max(0.035, S*0.009)
	mbxgAddSquareFrameFlat(b.blue, 0, inlayY, 0, inlayHalf, inlayW, 0.004)
	mbxgAddSquareFrameFlat(b.red, 0, inlayY, 0, inlayHalf*0.92, inlayW*0.7, 0.004)
	mbxgAddTorus(b.white, mbxgVec3{0, D + 0.003, 0}, mbxgVec3{0, 1, 0}, S*0.12, 0.009, segs*2, 6)

	// 4 heavy steel corner posts at inset positions.
	postInset := half * 0.85
	postR := math.Max(0.055, S*0.011)
	corners := [4][2]float64{
		{-postInset, -postInset}, // 0: Red corner
		{postInset, -postInset},  // 1: White neutral
		{postInset, postInset},   // 2: Blue corner
		{-postInset, postInset},  // 3: White neutral
	}
	cornerMats := [4]*mbxgSubmesh{b.red, b.white, b.blue, b.white}

	postTopY := D + P
	for i, c := range corners {
		cx, cz := c[0], c[1]
		// Ground base plate & lower steel column.
		mbxgAddCylinder(b.metal, mbxgVec3{cx, 0, cz}, mbxgVec3{cx, 0.04, cz}, postR*1.9, postR*1.7, segs, 0, false, true, true)
		mbxgAddCylinder(b.metal, mbxgVec3{cx, 0.04, cz}, mbxgVec3{cx, postTopY - postR*0.6, cz}, postR, postR*0.96, segs, 0, false, false, true)
		// Deck mounting collar.
		mbxgAddCylinder(b.metal, mbxgVec3{cx, D, cz}, mbxgVec3{cx, D + 0.06, cz}, postR*1.45, postR*1.32, segs, 0, false, true, true)
		// Domed steel cap.
		mbxgAddSphere(b.metal, cx, postTopY-postR*0.6, cz, postR*1.04, postR*0.6, postR*1.04, segs, 6)

		// Diagonal inward direction toward ring center for corner cushion placement.
		inX, inZ := mbxgNormalize2(-cx, -cz)
		padDist := postR*1.15 + S*0.032
		padCX := cx + inX*padDist
		padCZ := cz + inZ*padDist
		padBot := D + P*0.14
		padTop := D + P*0.88
		padH := padTop - padBot
		padR := math.Max(0.085, S*0.017)

		// Bolster corner cushion with rounded top & bottom caps.
		mbxgAddCylinder(cornerMats[i], mbxgVec3{padCX, padBot + padR*0.5, padCZ}, mbxgVec3{padCX, padTop - padR*0.5, padCZ}, padR, padR*0.98, segs, 0, false, true, true)
		mbxgAddSphere(cornerMats[i], padCX, padTop-padR*0.5, padCZ, padR*0.98, padR*0.52, padR*0.98, segs, 6)
		mbxgAddSphere(cornerMats[i], padCX, padBot+padR*0.5, padCZ, padR, padR*0.52, padR, segs, 6)

		// Top and bottom steel strap ties connecting cushion to post.
		for _, sy := range []float64{padBot + padH*0.12, padTop - padH*0.12} {
			mbxgAddCylinder(b.metal, mbxgVec3{cx, sy, cz}, mbxgVec3{padCX, sy, padCZ}, postR*0.28, postR*0.28, 8, 0, false, true, true)
		}
	}

	// Taut horizontal tensioned ropes with steel turnbuckles & vertical spacer straps.
	ropeR := math.Max(0.017, S*0.0032)
	ropeBot := D + P*0.20
	ropeTop := D + P*0.84
	ropeSegs := mbxgClampInt(segs/2, 6, 12)

	for r := 0; r < cfg.ropes; r++ {
		frac := 0.5
		if cfg.ropes > 1 {
			frac = float64(r) / float64(cfg.ropes-1)
		}
		ry := ropeBot + (ropeTop-ropeBot)*frac
		ropeMat := b.white
		if r == 0 {
			ropeMat = b.blue
		} else if r == cfg.ropes-1 {
			ropeMat = b.red
		}

		for side := 0; side < 4; side++ {
			c0 := corners[side]
			c1 := corners[(side+1)%4]
			p0 := mbxgVec3{c0[0], ry, c0[1]}
			p1 := mbxgVec3{c1[0], ry, c1[1]}
			dir := mbxgUnit(mbxgSub(p1, p0))
			span := mbxgLen(mbxgSub(p1, p0))

			// Steel turnbuckles at both ends.
			tbLen := math.Min(0.28, span*0.075)
			a0 := mbxgAdd(p0, mbxgScale(dir, postR*0.9))
			a1 := mbxgAdd(p0, mbxgScale(dir, postR*0.9+tbLen))
			b1 := mbxgSub(p1, mbxgScale(dir, postR*0.9))
			b0 := mbxgSub(p1, mbxgScale(dir, postR*0.9+tbLen))
			mbxgAddTurnbuckle(b.metal, a0, a1, ropeR*1.15, 8)
			mbxgAddTurnbuckle(b.metal, b1, b0, ropeR*1.15, 8)

			// Taut rope with very slight deterministic sag.
			sag := (0.008 + rng.Float64()*0.006) * (S / 6.0)
			mbxgAddCatenaryTube(ropeMat, a1, b0, sag, ropeR, 10, ropeSegs)
		}
	}

	// Vertical cloth spacer straps binding the ropes at 1/3 and 2/3 along each side.
	strapH := (ropeTop - ropeBot) + ropeR*3.5
	strapMidY := 0.5 * (ropeBot + ropeTop)
	strapW := ropeR * 2.4
	strapT := ropeR * 2.6
	for side := 0; side < 4; side++ {
		c0 := corners[side]
		c1 := corners[(side+1)%4]
		dir := mbxgUnit(mbxgVec3{c1[0] - c0[0], 0, c1[1] - c0[1]})
		perp := mbxgVec3{-dir.z, 0, dir.x}
		for _, t := range []float64{0.33, 0.67} {
			sx := c0[0] + (c1[0]-c0[0])*t
			sz := c0[1] + (c1[1]-c0[1])*t
			mbxgAddBoxOriented(b.white, mbxgVec3{sx, strapMidY, sz}, dir, mbxgVec3{0, 1, 0}, perp, strapW, strapH, strapT)
		}
	}

	// Twin steel corner entry stairs at opposite red (-,-) and blue (+,+) corners.
	if cfg.stairs {
		stairW := math.Max(0.72, S*0.13)
		stairRun := math.Max(0.85, D*1.05)
		// Stairs on -Z side near red corner and +Z side near blue corner.
		mbxgAddRingStairs(b.metal, mbxgVec3{-half * 0.58, 0, -half}, mbxgVec3{0, 0, -1}, stairW, D, stairRun, 4, true)
		mbxgAddRingStairs(b.metal, mbxgVec3{half * 0.58, 0, half}, mbxgVec3{0, 0, 1}, stairW, D, stairRun, 4, true)
	}

	// Corner fighter stools & ringside brass bell.
	if cfg.stools {
		stoolOff := postInset * 0.72
		stoolH := 0.46
		stoolR := 0.17
		mbxgAddFighterStool(b.metal, b.red, -stoolOff, D, -stoolOff, stoolR, stoolH, segs, rng.Float64()*math.Pi)
		mbxgAddFighterStool(b.metal, b.blue, stoolOff, D, stoolOff, stoolR, stoolH, segs, rng.Float64()*math.Pi)

		// Ringside brass bell on a stanchion post beside neutral corner (+X, -Z).
		bellX := half + 0.34
		bellZ := -half * 0.45
		mbxgAddRingsideBell(b.metal, b.accent, bellX, 0, bellZ, D*0.86, segs)
	}
}

// mbxgBuildOctagon builds an elevated octagonal MMA combat cage with padded top rail,
// 8-panel steel chainlink mesh fence, corner sponsor pads, and dual entry doors.
func mbxgBuildOctagon(cfg mbxgNormalizedOpts, rng *mbxgRNG, b *mbxgBuckets) {
	S := cfg.size
	D := cfg.deckHeight
	P := cfg.postHeight
	segs := cfg.segments
	rOuter := S * 0.54
	rFence := S * 0.485
	matT := math.Max(0.06, D*0.12)
	rot := math.Pi / 8.0 // flat sides aligned to X/Z axes

	// Elevated octagonal base plinth, support piers, and angled skirt.
	mbxgAddPolygonPrism(b.metal, 0, 0, 0, D*0.09, rOuter*0.95, 8, rot)
	mbxgAddPolygonPrism(b.skirt, 0, 0, D*0.09, D-matT, rOuter*0.985, 8, rot)
	for i := 0; i < 8; i++ {
		a := rot + float64(i)*math.Pi/4.0
		px := math.Cos(a) * rOuter * 0.90
		pz := math.Sin(a) * rOuter * 0.90
		mbxgAddCylinder(b.metal, mbxgVec3{px, 0, pz}, mbxgVec3{px, D - matT, pz}, 0.065, 0.065, 8, a, true, true, true)
	}

	// Octagonal combat canvas mat on deck + center octagon graphics inlays.
	mbxgAddPolygonPrism(b.canvas, 0, 0, D-matT, D, rOuter, 8, rot)
	inlayY := D + 0.003
	for i := 0; i < 8; i++ {
		a0 := rot + float64(i)*math.Pi/4.0
		a1 := rot + float64(i+1)*math.Pi/4.0
		p0 := mbxgVec3{math.Cos(a0) * rFence * 0.72, inlayY, math.Sin(a0) * rFence * 0.72}
		p1 := mbxgVec3{math.Cos(a1) * rFence * 0.72, inlayY, math.Sin(a1) * rFence * 0.72}
		mat := b.red
		if i%2 == 1 {
			mat = b.blue
		}
		mbxgAddBeamStrip(mat, p0, p1, 0.045, 0.004)
	}
	mbxgAddTorus(b.white, mbxgVec3{0, D + 0.004, 0}, mbxgVec3{0, 1, 0}, S*0.11, 0.010, segs*2, 6)

	// 8 corner fence posts & padded corner sponsor bolsters.
	verts := make([]mbxgVec3, 8)
	postR := math.Max(0.052, S*0.010)
	topY := D + P
	for i := 0; i < 8; i++ {
		a := rot + float64(i)*math.Pi/4.0
		vx, vz := math.Cos(a)*rFence, math.Sin(a)*rFence
		verts[i] = mbxgVec3{vx, D, vz}

		mbxgAddCylinder(b.metal, mbxgVec3{vx, D, vz}, mbxgVec3{vx, topY, vz}, postR, postR, segs, a, false, true, true)
		mbxgAddSphere(b.metal, vx, topY, vz, postR*1.08, postR*0.6, postR*1.08, segs, 6)

		// Corner sponsor pad facing inward.
		inX, inZ := mbxgNormalize2(-vx, -vz)
		padCX := vx + inX*(postR*1.35)
		padCZ := vz + inZ*(postR*1.35)
		padMat := b.white
		if i == 0 || i == 1 {
			padMat = b.red
		} else if i == 4 || i == 5 {
			padMat = b.blue
		}
		mbxgAddCylinder(padMat, mbxgVec3{padCX, D + 0.06, padCZ}, mbxgVec3{padCX, topY - 0.04, padCZ}, postR*1.55, postR*1.55, 10, a, false, true, true)
	}

	// 8 fence panels: padded top rail, bottom rail, chainlink diamond lattice, and dual entry doors on panels 0 & 4.
	railR := math.Max(0.048, S*0.009)
	wireR := math.Max(0.008, S*0.0016)
	railSegs := mbxgClampInt(segs/2, 6, 12)
	for i := 0; i < 8; i++ {
		p0 := verts[i]
		p1 := verts[(i+1)%8]
		edgeDir := mbxgUnit(mbxgSub(p1, p0))
		edgeLen := mbxgLen(mbxgSub(p1, p0))
		outNorm := mbxgUnit(mbxgVec3{edgeDir.z, 0, -edgeDir.x})
		// Ensure outward direction points away from origin.
		mid := mbxgScale(mbxgAdd(p0, p1), 0.5)
		if mbxgDot(outNorm, mid) < 0 {
			outNorm = mbxgScale(outNorm, -1)
		}

		// Padded top rail.
		topPadMat := b.skirt
		if i == 0 || i == 4 {
			topPadMat = b.red
			if i == 4 {
				topPadMat = b.blue
			}
		}
		mbxgAddCylinder(topPadMat, mbxgVec3{p0.x, topY, p0.z}, mbxgVec3{p1.x, topY, p1.z}, railR, railR, railSegs, 0, false, true, true)
		// Bottom steel perimeter rail.
		mbxgAddCylinder(b.metal, mbxgVec3{p0.x, D + 0.05, p0.z}, mbxgVec3{p1.x, D + 0.05, p1.z}, wireR*2.8, wireR*2.8, 8, 0, false, true, true)

		isDoor := (i == 0 || i == 4)
		// Horizontal mid-support bars on cage frame.
		for _, frac := range []float64{0.35, 0.70} {
			hy := D + P*frac
			mbxgAddCylinder(b.metal, mbxgVec3{p0.x, hy, p0.z}, mbxgVec3{p1.x, hy, p1.z}, wireR*1.4, wireR*1.4, 6, 0, false, false, false)
		}

		// Criss-crossing diagonal chainlink mesh lattice across panel.
		diagCount := 6
		yBot := D + 0.06
		yTop := topY - railR*0.9
		for k := 0; k < diagCount; k++ {
			t0 := float64(k) / float64(diagCount)
			t1 := float64(k+1) / float64(diagCount)
			// Forward diagonal.
			a := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*t0))
			a.y = yBot
			c := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*t1))
			c.y = yTop
			mbxgAddCylinder(b.metal, a, c, wireR, wireR, 6, 0, false, false, false)

			// Backward diagonal.
			a2 := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*t1))
			a2.y = yBot
			c2 := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*t0))
			c2.y = yTop
			mbxgAddCylinder(b.metal, a2, c2, wireR, wireR, 6, 0, false, false, false)
		}

		// Distinct dual hinged entry door framing + latch hardware on panels 0 and 4.
		if isDoor {
			doorStart := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*0.18))
			doorEnd := mbxgAdd(p0, mbxgScale(edgeDir, edgeLen*0.82))
			// Vertical door jamb posts.
			mbxgAddCylinder(b.metal, mbxgVec3{doorStart.x, D + 0.04, doorStart.z}, mbxgVec3{doorStart.x, topY - railR*0.6, doorStart.z}, wireR*3.4, wireR*3.4, 8, 0, false, true, true)
			mbxgAddCylinder(b.metal, mbxgVec3{doorEnd.x, D + 0.04, doorEnd.z}, mbxgVec3{doorEnd.x, topY - railR*0.6, doorEnd.z}, wireR*3.4, wireR*3.4, 8, 0, false, true, true)
			// Latch housing & lever on exterior face.
			latchPos := mbxgAdd(mbxgVec3{doorEnd.x, D + P*0.52, doorEnd.z}, mbxgScale(outNorm, 0.055))
			mbxgAddBoxOriented(b.accent, latchPos, edgeDir, mbxgVec3{0, 1, 0}, outNorm, 0.14, 0.12, 0.06)

			// Twin entry stairs outside dual entry doors.
			if cfg.stairs {
				edgeMid := mbxgScale(mbxgAdd(p0, p1), 0.5)
				edgeOuter := mbxgAdd(mbxgVec3{edgeMid.x, 0, edgeMid.z}, mbxgScale(outNorm, rOuter-rFence))
				mbxgAddRingStairs(b.metal, edgeOuter, outNorm, math.Max(0.76, edgeLen*0.52), D, math.Max(0.85, D*1.05), 4, true)
			}
		}
	}

	// Corner fighter stools positioned inside red & blue octagon corners.
	if cfg.stools {
		stoolDist := rFence * 0.66
		aRed := rot + 0.5*math.Pi/4.0
		aBlue := rot + 4.5*math.Pi/4.0
		mbxgAddFighterStool(b.metal, b.red, math.Cos(aRed)*stoolDist, D, math.Sin(aRed)*stoolDist, 0.17, 0.46, segs, rng.Float64()*math.Pi)
		mbxgAddFighterStool(b.metal, b.blue, math.Cos(aBlue)*stoolDist, D, math.Sin(aBlue)*stoolDist, 0.17, 0.46, segs, rng.Float64()*math.Pi)
	}
}

// mbxgBuildGymBag builds a steel A-frame gym training rig suspending a heavy stitched
// leather punching bag on iron chains beside a wooden speed-bag rebound platform and
// resting leather boxing gloves.
func mbxgBuildGymBag(cfg mbxgNormalizedOpts, rng *mbxgRNG, b *mbxgBuckets) {
	S := cfg.size
	rigH := cfg.deckHeight + cfg.postHeight
	segs := cfg.segments

	matW := S * 0.68
	matD := S * 0.44
	matT := 0.045

	// Rubberized gym training floor mat grounded at Y = 0.
	mbxgAddBox(b.skirt, 0, matT*0.45, 0, matW, matT*0.9, matD)
	mbxgAddBox(b.canvas, 0, matT*0.95, 0, matW*0.96, matT*0.18, matD*0.94)

	// Steel A-frame portal rig.
	spanX := matW * 0.76
	halfX := spanX * 0.5
	legSpreadZ := matD * 0.34
	beamR := math.Max(0.036, S*0.0072)

	// Twin A-frame trestles at -halfX and +halfX.
	for _, sx := range []float64{-halfX, halfX} {
		// Floor base rail connecting front & back feet.
		mbxgAddBox(b.metal, sx, matT+0.025, 0, beamR*3.4, 0.05, legSpreadZ*2.25)
		// Splayed A-frame legs meeting at apex.
		apex := mbxgVec3{sx, rigH, 0}
		footF := mbxgVec3{sx, matT + 0.04, legSpreadZ}
		footB := mbxgVec3{sx, matT + 0.04, -legSpreadZ}
		mbxgAddCylinder(b.metal, footF, apex, beamR, beamR*0.92, 8, math.Pi/8, true, true, true)
		mbxgAddCylinder(b.metal, footB, apex, beamR, beamR*0.92, 8, math.Pi/8, true, true, true)
		// Horizontal A-frame crossbar strut at mid-height.
		midY := matT + (rigH-matT)*0.42
		midZ := legSpreadZ * (1.0 - 0.42)
		mbxgAddCylinder(b.metal, mbxgVec3{sx, midY, -midZ}, mbxgVec3{sx, midY, midZ}, beamR*0.72, beamR*0.72, 8, 0, true, true, true)
	}

	// Heavy overhead crossbeam + gusset knee braces.
	mbxgAddBox(b.metal, 0, rigH, 0, spanX+beamR*4.0, beamR*2.6, beamR*2.6)
	braceDrop := math.Min(0.45, rigH*0.22)
	for _, sgn := range []float64{-1, 1} {
		mbxgAddCylinder(b.metal,
			mbxgVec3{sgn * halfX, rigH - braceDrop, 0},
			mbxgVec3{sgn * (halfX - braceDrop), rigH, 0},
			beamR*0.72, beamR*0.72, 8, 0, true, true, true)
	}

	// Heavy stitched leather punching bag suspended on 4 iron chains at X = -spanX*0.18.
	bagX := -spanX * 0.16
	bagR := math.Max(0.18, S*0.036)
	bagH := math.Min(1.22, (rigH-matT)*0.52)
	bagTopY := rigH - 0.46
	bagBotY := bagTopY - bagH
	if bagBotY < matT+0.32 {
		bagBotY = matT + 0.32
		bagTopY = bagBotY + bagH
	}

	// Overhead swivel & iron ring.
	swivelY := rigH - beamR*1.4
	mbxgAddCylinder(b.metal, mbxgVec3{bagX, rigH - beamR*1.2, 0}, mbxgVec3{bagX, swivelY - 0.06, 0}, 0.022, 0.018, 10, 0, false, true, true)
	mbxgAddTorus(b.metal, mbxgVec3{bagX, swivelY - 0.08, 0}, mbxgVec3{0, 0, 1}, 0.042, 0.011, 14, 6)

	// 4 iron chains from swivel ring down to 4 D-rings on bag collar.
	chainAnchor := mbxgVec3{bagX, swivelY - 0.11, 0}
	for i := 0; i < 4; i++ {
		a := math.Pi/4.0 + float64(i)*math.Pi/2.0 + (rng.Float64()-0.5)*0.05
		dx := math.Cos(a) * bagR * 0.86
		dz := math.Sin(a) * bagR * 0.86
		dRingPos := mbxgVec3{bagX + dx, bagTopY - 0.04, dz}
		mbxgAddChainLinks(b.metal, chainAnchor, dRingPos, 0.011, 7)
		mbxgAddTorus(b.metal, dRingPos, mbxgVec3{dx, 0, dz}, 0.026, 0.008, 10, 6)
	}

	// Heavy punching bag body (lathed leather cylinder with domed caps).
	bagProfile := []mbxgProfilePt{
		{y: bagBotY, r: 0.001},
		{y: bagBotY + bagR*0.22, r: bagR * 0.62},
		{y: bagBotY + bagR*0.52, r: bagR * 0.94},
		{y: bagBotY + bagR*0.80, r: bagR * 1.01},
		{y: bagBotY + bagH*0.50, r: bagR * 1.03},
		{y: bagTopY - bagR*0.75, r: bagR * 1.00},
		{y: bagTopY - bagR*0.42, r: bagR * 0.92},
		{y: bagTopY - bagR*0.16, r: bagR * 0.58},
		{y: bagTopY, r: 0.001},
	}
	mbxgAddLathe(b.red, bagX, 0, bagProfile, segs, false, false)

	// Stitched reinforcement leather bands in white around the heavy bag.
	for _, frac := range []float64{0.18, 0.50, 0.82} {
		by := bagBotY + bagH*frac
		mbxgAddTorus(b.white, mbxgVec3{bagX, by, 0}, mbxgVec3{0, 1, 0}, bagR*1.015, 0.014, segs, 6)
	}
	// Bottom tie-down ring & floor tether strap.
	mbxgAddTorus(b.metal, mbxgVec3{bagX, bagBotY - 0.02, 0}, mbxgVec3{1, 0, 0}, 0.028, 0.008, 10, 6)
	mbxgAddCylinder(b.metal, mbxgVec3{bagX, matT, 0}, mbxgVec3{bagX, bagBotY - 0.03, 0}, 0.008, 0.008, 6, 0, false, true, true)

	// Wooden speed-bag rebound platform & hanging leather speed bag at X = +spanX*0.26.
	sbX := spanX * 0.24
	sbPlatY := math.Min(rigH-0.42, math.Max(1.65, rigH*0.76))
	sbPlatR := math.Max(0.28, S*0.052)

	// Vertical mounting struts from overhead crossbeam to wooden speed-bag platform.
	mbxgAddCylinder(b.metal, mbxgVec3{sbX - sbPlatR*0.45, sbPlatY + 0.03, 0}, mbxgVec3{sbX - sbPlatR*0.45, rigH, 0}, beamR*0.6, beamR*0.6, 8, 0, false, true, true)
	mbxgAddCylinder(b.metal, mbxgVec3{sbX + sbPlatR*0.45, sbPlatY + 0.03, 0}, mbxgVec3{sbX + sbPlatR*0.45, rigH, 0}, beamR*0.6, beamR*0.6, 8, 0, false, true, true)
	// Steel mounting collar + circular wooden rebound drum.
	mbxgAddCylinder(b.metal, mbxgVec3{sbX, sbPlatY + 0.03, 0}, mbxgVec3{sbX, sbPlatY + 0.06, 0}, sbPlatR*0.92, sbPlatR*0.92, segs, 0, false, true, true)
	mbxgAddCylinder(b.accent, mbxgVec3{sbX, sbPlatY - 0.035, 0}, mbxgVec3{sbX, sbPlatY + 0.03, 0}, sbPlatR, sbPlatR, segs, 0, false, true, true)
	// Central swivel beneath platform.
	mbxgAddCylinder(b.metal, mbxgVec3{sbX, sbPlatY - 0.085, 0}, mbxgVec3{sbX, sbPlatY - 0.035, 0}, 0.028, 0.036, 10, 0, false, true, true)

	// Pear-shaped leather speed bag.
	sbTop := sbPlatY - 0.085
	sbLen := 0.28
	sbR := 0.095
	speedBagProfile := []mbxgProfilePt{
		{y: sbTop - sbLen, r: 0.001},
		{y: sbTop - sbLen*0.86, r: sbR * 0.72},
		{y: sbTop - sbLen*0.62, r: sbR * 1.00},
		{y: sbTop - sbLen*0.36, r: sbR * 0.84},
		{y: sbTop - sbLen*0.14, r: sbR * 0.40},
		{y: sbTop, r: 0.016},
	}
	mbxgAddLathe(b.blue, sbX, 0, speedBagProfile, segs, false, true)
	mbxgAddTorus(b.white, mbxgVec3{sbX, sbTop - sbLen*0.62, 0}, mbxgVec3{0, 1, 0}, sbR*1.005, 0.007, segs, 6)

	// Resting pairs of leather boxing gloves on the gym mat.
	gloveYaw := (rng.Float64() - 0.5) * 0.4
	mbxgAddBoxingGlove(b.red, b.white, -matW*0.32, matT, matD*0.26, 1.0, gloveYaw, segs)
	mbxgAddBoxingGlove(b.red, b.white, -matW*0.23, matT, matD*0.30, -1.0, gloveYaw+0.35, segs)
	mbxgAddBoxingGlove(b.blue, b.white, matW*0.28, matT, matD*0.24, 1.0, -0.3+gloveYaw, segs)
	mbxgAddBoxingGlove(b.blue, b.white, matW*0.36, matT, matD*0.20, -1.0, -0.65+gloveYaw, segs)

	// Optional gym training stool & plyometric step box.
	if cfg.stools {
		mbxgAddFighterStool(b.metal, b.blue, matW*0.34, matT, -matD*0.24, 0.19, 0.48, segs, rng.Float64()*math.Pi)
	}
	if cfg.stairs {
		// Plyometric conditioning step-up box on left side.
		boxX := -matW * 0.36
		boxZ := -matD * 0.24
		mbxgAddBox(b.accent, boxX, matT+0.20, boxZ, 0.56, 0.40, 0.46)
		mbxgAddBox(b.metal, boxX, matT+0.02, boxZ, 0.60, 0.04, 0.50)
	}
}

// mbxgBuildVintage builds a 1920s sepia-toned low wooden-skirted boxing ring with
// weathered canvas, thick hemp ropes, and overhead green-shade lamps.
func mbxgBuildVintage(cfg mbxgNormalizedOpts, rng *mbxgRNG, b *mbxgBuckets) {
	S := cfg.size
	D := cfg.deckHeight * 0.68
	P := cfg.postHeight
	segs := cfg.segments
	half := S * 0.5
	matT := math.Max(0.055, D*0.14)

	// Low planked wooden platform grounded at Y = 0.
	mbxgAddBox(b.skirt, 0, (D-matT)*0.5, 0, S*0.97, D-matT, S*0.97)
	// Horizontal timber siding planks + corner wooden battens around all 4 sides.
	plankRows := 4
	plankH := (D - matT) / float64(plankRows)
	for row := 0; row < plankRows; row++ {
		py := (float64(row) + 0.5) * plankH
		for _, sgn := range []float64{-1, 1} {
			mbxgAddBox(b.skirt, 0, py, sgn*(half*0.985), S*0.98, plankH*0.82, 0.03)
			mbxgAddBox(b.skirt, sgn*(half*0.985), py, 0, 0.03, plankH*0.82, S*0.98)
		}
	}

	// Weathered canvas mat with tacked apron border.
	mbxgAddBox(b.canvas, 0, D-matT*0.5, 0, S, matT, S)
	// Vintage brass tacks along mat perimeter.
	tackCount := 10
	for i := 0; i < tackCount; i++ {
		t := -0.44 + 0.88*(float64(i)/float64(tackCount-1))
		pos := t * S
		for _, sgn := range []float64{-1, 1} {
			mbxgAddSphere(b.metal, pos, D-matT*0.5, sgn*(half+0.008), 0.012, 0.012, 0.012, 6, 4)
			mbxgAddSphere(b.metal, sgn*(half+0.008), D-matT*0.5, pos, 0.012, 0.012, 0.012, 6, 4)
		}
	}

	// 4 turned wooden corner posts with iron ferrules + overhead lamp rigging stanchions.
	postInset := half * 0.86
	postR := math.Max(0.058, S*0.0115)
	corners := [4][2]float64{
		{-postInset, -postInset},
		{postInset, -postInset},
		{postInset, postInset},
		{-postInset, postInset},
	}
	postTopY := D + P
	rigTopY := postTopY + math.Max(1.35, P*1.05)

	for i, c := range corners {
		cx, cz := c[0], c[1]
		// Turned timber post from ground Y=0 through deck to postTopY.
		postProfile := []mbxgProfilePt{
			{y: 0, r: postR * 1.25},
			{y: D, r: postR * 1.12},
			{y: D + 0.08, r: postR * 1.28},
			{y: D + 0.14, r: postR * 1.00},
			{y: postTopY - 0.14, r: postR * 0.94},
			{y: postTopY - 0.08, r: postR * 1.18},
			{y: postTopY, r: postR * 0.72},
		}
		mbxgAddLathe(b.skirt, cx, cz, postProfile, segs, true, true)

		// Iron collar bands & muted vintage canvas corner wraps (red & blue on fighter corners).
		mbxgAddCylinder(b.metal, mbxgVec3{cx, D + 0.02, cz}, mbxgVec3{cx, D + 0.08, cz}, postR*1.32, postR*1.32, segs, 0, false, true, true)
		if i == 0 || i == 2 {
			wrapMat := b.red
			if i == 2 {
				wrapMat = b.blue
			}
			mbxgAddCylinder(wrapMat, mbxgVec3{cx, D + P*0.18, cz}, mbxgVec3{cx, D + P*0.84, cz}, postR*1.12, postR*1.10, segs, 0, false, true, true)
		}

		// Slender iron stanchion rod rising to overhead lamp frame.
		mbxgAddCylinder(b.metal, mbxgVec3{cx, postTopY, cz}, mbxgVec3{cx, rigTopY, cz}, postR*0.24, postR*0.22, 8, 0, false, true, true)
	}

	// Thick hemp ropes with heavier vintage sag & iron eye-bolts.
	ropeR := math.Max(0.022, S*0.0042)
	ropeBot := D + P*0.24
	ropeTop := D + P*0.82
	ropeSegs := mbxgClampInt(segs/2, 6, 12)
	for r := 0; r < cfg.ropes; r++ {
		frac := 0.5
		if cfg.ropes > 1 {
			frac = float64(r) / float64(cfg.ropes-1)
		}
		ry := ropeBot + (ropeTop-ropeBot)*frac
		for side := 0; side < 4; side++ {
			c0 := corners[side]
			c1 := corners[(side+1)%4]
			p0 := mbxgVec3{c0[0], ry, c0[1]}
			p1 := mbxgVec3{c1[0], ry, c1[1]}
			dir := mbxgUnit(mbxgSub(p1, p0))
			a0 := mbxgAdd(p0, mbxgScale(dir, postR*1.05))
			a1 := mbxgAdd(p0, mbxgScale(dir, postR*1.05+0.16))
			b1 := mbxgSub(p1, mbxgScale(dir, postR*1.05))
			b0 := mbxgSub(p1, mbxgScale(dir, postR*1.05+0.16))
			mbxgAddTurnbuckle(b.metal, a0, a1, ropeR*0.85, 8)
			mbxgAddTurnbuckle(b.metal, b1, b0, ropeR*0.85, 8)
			sag := (0.032 + rng.Float64()*0.014) * (S / 6.0)
			mbxgAddCatenaryTube(b.white, a1, b0, sag, ropeR, 12, ropeSegs)
		}
	}

	// Overhead iron cross-frame suspending twin 1920s conical green-enamel lamp shades + warm bulbs.
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		mbxgAddCylinder(b.metal, mbxgVec3{c0[0], rigTopY, c0[1]}, mbxgVec3{c1[0], rigTopY, c1[1]}, 0.016, 0.016, 8, 0, false, true, true)
	}
	// Diagonal cross-bars meeting overhead.
	mbxgAddCylinder(b.metal, mbxgVec3{corners[0][0], rigTopY, corners[0][1]}, mbxgVec3{corners[2][0], rigTopY, corners[2][1]}, 0.018, 0.018, 8, 0, false, true, true)
	mbxgAddCylinder(b.metal, mbxgVec3{corners[1][0], rigTopY, corners[1][1]}, mbxgVec3{corners[3][0], rigTopY, corners[3][1]}, 0.018, 0.018, 8, 0, false, true, true)

	// Twin hanging overhead green-shade lamps (using blue bucket for enamel shade, accent for warm glowing bulb).
	lampDrop := 0.36
	for _, lx := range []float64{-S * 0.16, S * 0.16} {
		// Cross-span hanger rod.
		mbxgAddCylinder(b.metal, mbxgVec3{lx, rigTopY, -postInset}, mbxgVec3{lx, rigTopY, postInset}, 0.013, 0.013, 6, 0, false, false, false)
		mbxgAddCylinder(b.metal, mbxgVec3{lx, rigTopY, 0}, mbxgVec3{lx, rigTopY - lampDrop, 0}, 0.010, 0.010, 6, 0, false, true, true)

		shadeTop := rigTopY - lampDrop
		shadeR := math.Max(0.24, S*0.045)
		shadeProfile := []mbxgProfilePt{
			{y: shadeTop - 0.18, r: shadeR},
			{y: shadeTop - 0.15, r: shadeR * 0.96},
			{y: shadeTop - 0.05, r: shadeR * 0.34},
			{y: shadeTop + 0.02, r: shadeR * 0.18},
		}
		mbxgAddLathe(b.blue, lx, 0, shadeProfile, segs, false, true)
		// Warm glowing tungsten bulb inside the shade.
		mbxgAddSphere(b.accent, lx, shadeTop-0.16, 0, 0.068, 0.082, 0.068, 10, 6)
	}

	// Rustic wooden corner entry steps.
	if cfg.stairs {
		stairW := math.Max(0.68, S*0.12)
		stairRun := math.Max(0.65, D*1.15)
		mbxgAddRingStairs(b.skirt, mbxgVec3{-half * 0.54, 0, -half}, mbxgVec3{0, 0, -1}, stairW, D, stairRun, 3, false)
		mbxgAddRingStairs(b.skirt, mbxgVec3{half * 0.54, 0, half}, mbxgVec3{0, 0, 1}, stairW, D, stairRun, 3, false)
	}

	// Classic wooden 3-legged corner stools + vintage brass bell.
	if cfg.stools {
		stoolOff := postInset * 0.72
		mbxgAddFighterStool(b.skirt, b.skirt, -stoolOff, D, -stoolOff, 0.16, 0.44, segs, rng.Float64()*math.Pi)
		mbxgAddFighterStool(b.skirt, b.skirt, stoolOff, D, stoolOff, 0.16, 0.44, segs, rng.Float64()*math.Pi)
		mbxgAddRingsideBell(b.metal, b.metal, half+0.30, 0, -half*0.42, D*0.92, segs)
	}
}

// mbxgBuildCyber builds a futuristic elevated holographic combat ring with armored
// corner pylons and glowing cyan/magenta energy-beam perimeter ropes.
func mbxgBuildCyber(cfg mbxgNormalizedOpts, rng *mbxgRNG, b *mbxgBuckets) {
	S := cfg.size
	D := cfg.deckHeight
	P := cfg.postHeight
	segs := cfg.segments
	half := S * 0.5
	matT := math.Max(0.08, D*0.14)

	// Stepped armored foundation plinth grounded at Y = 0.
	mbxgAddBox(b.metal, 0, D*0.07, 0, S*0.86, D*0.14, S*0.86)
	mbxgAddBox(b.skirt, 0, D*0.48, 0, S*0.94, D*0.68, S*0.94)

	// Under-deck glowing cyan perimeter accent strip.
	mbxgAddSquareFrameFlat(b.blue, 0, D-matT-0.06, 0, half*0.975, 0.035, 0.045)

	// Dark armored holographic combat deck.
	mbxgAddBox(b.canvas, 0, D-matT*0.5, 0, S, matT, S)
	// Glowing cyan & magenta geometric holographic floor circuit grid.
	gridY := D + 0.004
	mbxgAddSquareFrameFlat(b.blue, 0, gridY, 0, half*0.82, 0.032, 0.006)
	mbxgAddSquareFrameFlat(b.red, 0, gridY, 0, half*0.52, 0.024, 0.006)
	mbxgAddTorus(b.accent, mbxgVec3{0, D + 0.006, 0}, mbxgVec3{0, 1, 0}, S*0.15, 0.014, segs*2, 6)
	mbxgAddTorus(b.red, mbxgVec3{0, D + 0.006, 0}, mbxgVec3{0, 1, 0}, S*0.09, 0.010, segs*2, 6)

	// 4 angled armored corner pylons leaning slightly outward.
	postInset := half * 0.87
	pylonTopInset := half * 0.93
	cornersBot := [4][2]float64{
		{-postInset, -postInset},
		{postInset, -postInset},
		{postInset, postInset},
		{-postInset, postInset},
	}
	cornersTop := [4][2]float64{
		{-pylonTopInset, -pylonTopInset},
		{pylonTopInset, -pylonTopInset},
		{pylonTopInset, pylonTopInset},
		{-pylonTopInset, pylonTopInset},
	}

	pylonTopY := D + P*1.08
	for i := 0; i < 4; i++ {
		bx, bz := cornersBot[i][0], cornersBot[i][1]
		tx, tz := cornersTop[i][0], cornersTop[i][1]
		// Grounded octagonal footplate + angled armored steel pylon shaft.
		mbxgAddCylinder(b.metal, mbxgVec3{bx, 0, bz}, mbxgVec3{bx, 0.06, bz}, S*0.024, S*0.020, 8, math.Pi/8, true, true, true)
		pBot := mbxgVec3{bx, 0.05, bz}
		pTop := mbxgVec3{tx, pylonTopY, tz}
		mbxgAddCylinder(b.metal, pBot, pTop, S*0.018, S*0.013, 8, math.Pi/8, true, true, true)
		mbxgAddCylinder(b.skirt, mbxgVec3{bx, D, bz}, mbxgVec3{tx, pylonTopY - 0.14, tz}, S*0.024, S*0.019, 4, math.Pi/4, true, true, true)

		// Glowing beacon emitter tip on each pylon (alternating magenta/red and cyan/blue).
		tipMat := b.red
		if i%2 == 1 {
			tipMat = b.blue
		}
		mbxgAddCylinder(tipMat, mbxgVec3{tx, pylonTopY, tz}, mbxgVec3{tx, pylonTopY + 0.14, tz}, S*0.016, S*0.006, 8, 0, true, true, true)
	}

	// Glowing cyan & magenta energy-beam perimeter ropes with crisp emitter nodes.
	beamR := math.Max(0.016, S*0.0030)
	ropeBot := D + P*0.22
	ropeTop := D + P*0.88
	beamSegs := mbxgClampInt(segs/2, 6, 12)

	for r := 0; r < cfg.ropes; r++ {
		frac := 0.5
		if cfg.ropes > 1 {
			frac = float64(r) / float64(cfg.ropes-1)
		}
		ry := ropeBot + (ropeTop-ropeBot)*frac
		tHeight := (ry) / pylonTopY
		beamMat := b.blue
		if r%2 == 1 {
			beamMat = b.red
		}

		for side := 0; side < 4; side++ {
			j := (side + 1) % 4
			p0 := mbxgVec3{
				cornersBot[side][0] + (cornersTop[side][0]-cornersBot[side][0])*tHeight,
				ry,
				cornersBot[side][1] + (cornersTop[side][1]-cornersBot[side][1])*tHeight,
			}
			p1 := mbxgVec3{
				cornersBot[j][0] + (cornersTop[j][0]-cornersBot[j][0])*tHeight,
				ry,
				cornersBot[j][1] + (cornersTop[j][1]-cornersBot[j][1])*tHeight,
			}
			dir := mbxgUnit(mbxgSub(p1, p0))
			e0 := mbxgAdd(p0, mbxgScale(dir, S*0.025))
			e1 := mbxgSub(p1, mbxgScale(dir, S*0.025))

			// Emitter collars at both ends.
			mbxgAddCylinder(b.metal, p0, e0, beamR*2.2, beamR*1.8, 8, 0, true, true, true)
			mbxgAddCylinder(b.metal, p1, e1, beamR*2.2, beamR*1.8, 8, 0, true, true, true)
			// Straight glowing energy beam.
			mbxgAddCylinder(beamMat, e0, e1, beamR, beamR, beamSegs, 0, false, false, false)
		}
	}

	// Mid-span holographic field stabilizer nodes along each side.
	for side := 0; side < 4; side++ {
		j := (side + 1) % 4
		midX := 0.5 * (cornersBot[side][0] + cornersBot[j][0])
		midZ := 0.5 * (cornersBot[side][1] + cornersBot[j][1])
		mbxgAddBox(b.metal, midX, D+P*0.55, midZ, 0.08, P*0.72, 0.08)
		mbxgAddBox(b.accent, midX, D+P*0.55, midZ, 0.095, 0.06, 0.095)
	}

	// Cantilevered armored entry stairs with glowing edge strips.
	if cfg.stairs {
		stairW := math.Max(0.78, S*0.14)
		stairRun := math.Max(0.90, D*1.10)
		mbxgAddRingStairs(b.metal, mbxgVec3{-half * 0.54, 0, -half}, mbxgVec3{0, 0, -1}, stairW, D, stairRun, 4, true)
		mbxgAddRingStairs(b.metal, mbxgVec3{half * 0.54, 0, half}, mbxgVec3{0, 0, 1}, stairW, D, stairRun, 4, true)
		// Glowing cyan guide strips at stair bases.
		mbxgAddBox(b.blue, -half*0.54, 0.025, -half-stairRun-0.06, stairW, 0.03, 0.04)
		mbxgAddBox(b.red, half*0.54, 0.025, half+stairRun+0.06, stairW, 0.03, 0.04)
	}

	// Futuristic corner fighter pedestal pods.
	if cfg.stools {
		podOff := postInset * 0.72
		yaw := rng.Float64() * math.Pi * 0.25
		mbxgAddCylinder(b.metal, mbxgVec3{-podOff, D, -podOff}, mbxgVec3{-podOff, D + 0.42, -podOff}, 0.14, 0.20, 6, yaw, true, true, true)
		mbxgAddCylinder(b.red, mbxgVec3{-podOff, D + 0.42, -podOff}, mbxgVec3{-podOff, D + 0.47, -podOff}, 0.21, 0.19, 6, yaw, true, true, true)

		mbxgAddCylinder(b.metal, mbxgVec3{podOff, D, podOff}, mbxgVec3{podOff, D + 0.42, podOff}, 0.14, 0.20, 6, yaw, true, true, true)
		mbxgAddCylinder(b.blue, mbxgVec3{podOff, D + 0.42, podOff}, mbxgVec3{podOff, D + 0.47, podOff}, 0.21, 0.19, 6, yaw, true, true, true)
	}
}

// ---------------------------------------------------------------------------
// Component Helpers
// ---------------------------------------------------------------------------

// mbxgAddTurnbuckle builds a steel turnbuckle barrel with threaded end rods.
func mbxgAddTurnbuckle(m *mbxgSubmesh, p0, p1 mbxgVec3, r float64, sides int) {
	dir := mbxgSub(p1, p0)
	l := mbxgLen(dir)
	if l < 1e-6 {
		return
	}
	u := mbxgScale(dir, 1.0/l)
	bStart := mbxgAdd(p0, mbxgScale(u, l*0.26))
	bEnd := mbxgAdd(p0, mbxgScale(u, l*0.74))
	mbxgAddCylinder(m, p0, bStart, r*0.45, r*0.45, 6, 0, false, true, true)
	mbxgAddCylinder(m, bStart, bEnd, r, r, sides, 0, true, true, true)
	mbxgAddCylinder(m, bEnd, p1, r*0.45, r*0.45, 6, 0, false, true, true)
}

// mbxgAddRingStairs builds an entry staircase rising from Y=0 up to deckY, extending along outDir.
func mbxgAddRingStairs(m *mbxgSubmesh, deckEdge, outDir mbxgVec3, width, deckY, run float64, steps int, handrails bool) {
	if steps < 2 || deckY <= 0 || run <= 0 {
		return
	}
	fwd := mbxgUnit(mbxgVec3{outDir.x, 0, outDir.z})
	right := mbxgUnit(mbxgVec3{-fwd.z, 0, fwd.x})
	up := mbxgVec3{0, 1, 0}

	stepH := deckY / float64(steps)
	stepD := run / float64(steps)
	treadT := math.Min(0.045, stepH*0.25)

	// Stair treads descending away from deckEdge.
	for i := 0; i < steps; i++ {
		topY := deckY - float64(i)*stepH
		dist := (float64(i) + 0.5) * stepD
		center := mbxgAdd(mbxgVec3{deckEdge.x, topY - treadT*0.5, deckEdge.z}, mbxgScale(fwd, dist))
		mbxgAddBoxOriented(m, center, right, up, fwd, width, treadT, stepD*0.98)
	}

	// Twin angled side stringer beams grounded at Y = 0.
	for _, sgn := range []float64{-0.5, 0.5} {
		lat := mbxgScale(right, sgn*(width+0.04))
		topPt := mbxgAdd(mbxgVec3{deckEdge.x, deckY - treadT, deckEdge.z}, lat)
		botPt := mbxgAdd(mbxgAdd(mbxgVec3{deckEdge.x, 0.036, deckEdge.z}, mbxgScale(fwd, run)), lat)
		mbxgAddCylinder(m, botPt, topPt, 0.032, 0.032, 6, 0, true, true, true)
		// Rear vertical support post grounded at Y=0.
		mbxgAddCylinder(m, mbxgAdd(mbxgVec3{deckEdge.x, 0, deckEdge.z}, lat), topPt, 0.024, 0.024, 6, 0, true, true, true)

		if handrails {
			railH := 0.72
			pTop := mbxgAdd(topPt, mbxgVec3{0, railH, 0})
			pBot := mbxgAdd(botPt, mbxgVec3{0, railH, 0})
			mbxgAddCylinder(m, topPt, pTop, 0.018, 0.018, 8, 0, false, true, true)
			mbxgAddCylinder(m, botPt, pBot, 0.018, 0.018, 8, 0, false, true, true)
			mbxgAddCylinder(m, pBot, pTop, 0.020, 0.020, 8, 0, false, true, true)
		}
	}
}

// mbxgAddFighterStool builds a 3-legged corner fighter stool with foot ring and cushioned seat.
func mbxgAddFighterStool(frameMat, seatMat *mbxgSubmesh, cx, baseY, cz, seatR, height float64, segs int, rot float64) {
	seatT := 0.065
	legTopY := baseY + height - seatT
	// Padded round seat.
	mbxgAddCylinder(seatMat, mbxgVec3{cx, legTopY, cz}, mbxgVec3{cx, baseY + height, cz}, seatR, seatR*0.97, segs, 0, false, true, true)
	// 3 splayed legs.
	for i := 0; i < 3; i++ {
		a := rot + float64(i)*2.0*math.Pi/3.0
		top := mbxgVec3{cx + math.Cos(a)*seatR*0.62, legTopY, cz + math.Sin(a)*seatR*0.62}
		bot := mbxgVec3{cx + math.Cos(a)*seatR*1.12, baseY, cz + math.Sin(a)*seatR*1.12}
		mbxgAddCylinder(frameMat, bot, top, 0.016, 0.015, 8, a, false, true, true)
	}
	// Structural foot ring.
	mbxgAddTorus(frameMat, mbxgVec3{cx, baseY + height*0.30, cz}, mbxgVec3{0, 1, 0}, seatR*0.92, 0.011, segs, 6)
}

// mbxgAddRingsideBell builds a classic ringside brass bell mounted on a stanchion with hammer.
func mbxgAddRingsideBell(standMat, bellMat *mbxgSubmesh, cx, baseY, cz, tableH float64, segs int) {
	// Weighted circular floor stand + stanchion post + small bell plinth.
	mbxgAddCylinder(standMat, mbxgVec3{cx, baseY, cz}, mbxgVec3{cx, baseY + 0.035, cz}, 0.19, 0.16, segs, 0, false, true, true)
	mbxgAddCylinder(standMat, mbxgVec3{cx, baseY + 0.035, cz}, mbxgVec3{cx, baseY + tableH, cz}, 0.026, 0.024, 10, 0, false, false, true)
	mbxgAddBox(standMat, cx, baseY+tableH+0.02, cz, 0.34, 0.04, 0.34)

	// Domed brass bell gong on plinth.
	bellBase := baseY + tableH + 0.04
	bellProfile := []mbxgProfilePt{
		{y: bellBase + 0.01, r: 0.125},
		{y: bellBase + 0.04, r: 0.120},
		{y: bellBase + 0.08, r: 0.095},
		{y: bellBase + 0.11, r: 0.045},
		{y: bellBase + 0.125, r: 0.001},
	}
	mbxgAddLathe(bellMat, cx, cz, bellProfile, segs, true, false)
	// Striker hammer arm beside bell.
	mbxgAddCylinder(standMat, mbxgVec3{cx + 0.13, bellBase, cz}, mbxgVec3{cx + 0.13, bellBase + 0.08, cz}, 0.010, 0.010, 6, 0, false, true, true)
	mbxgAddCylinder(bellMat, mbxgVec3{cx + 0.13, bellBase + 0.08, cz}, mbxgVec3{cx + 0.09, bellBase + 0.06, cz}, 0.014, 0.014, 8, 0, false, true, true)
}

// mbxgAddBoxingGlove builds a sculpted resting leather boxing glove with padded mitt, thumb, and laced cuff.
func mbxgAddBoxingGlove(leatherMat, cuffMat *mbxgSubmesh, cx, baseY, cz, handSign, yaw float64, segs int) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	fwd := mbxgVec3{c, 0, s}
	right := mbxgVec3{-s, 0, c}
	up := mbxgVec3{0, 1, 0}

	// Main padded knuckle mitt.
	mittCenter := mbxgVec3{cx, baseY + 0.072, cz}
	mbxgAddEllipsoidOriented(leatherMat, mittCenter, fwd, up, right, 0.115, 0.072, 0.088, mbxgClampInt(segs, 8, 16), 8)
	// Tucked thumb bolster on side.
	thumbPos := mbxgAdd(mittCenter, mbxgAdd(mbxgScale(fwd, 0.025), mbxgScale(right, handSign*0.075)))
	mbxgAddEllipsoidOriented(leatherMat, thumbPos, fwd, up, right, 0.055, 0.040, 0.036, 8, 6)
	// Wrist cuff extending backward.
	cuffStart := mbxgAdd(mittCenter, mbxgScale(fwd, -0.085))
	cuffEnd := mbxgAdd(mittCenter, mbxgScale(fwd, -0.20))
	mbxgAddCylinder(leatherMat, cuffStart, cuffEnd, 0.062, 0.056, 10, 0, false, true, true)
	// White laced wrist wrap strap.
	wrapStart := mbxgAdd(mittCenter, mbxgScale(fwd, -0.14))
	wrapEnd := mbxgAdd(mittCenter, mbxgScale(fwd, -0.19))
	mbxgAddCylinder(cuffMat, wrapStart, wrapEnd, 0.060, 0.059, 10, 0, false, true, true)
}

// mbxgAddChainLinks builds alternating chain link capsules along a straight segment.
func mbxgAddChainLinks(m *mbxgSubmesh, p0, p1 mbxgVec3, linkR float64, links int) {
	if links < 1 {
		return
	}
	for i := 0; i < links; i++ {
		t0 := float64(i) / float64(links)
		t1 := float64(i+1) / float64(links)
		a := mbxgLerp(p0, p1, t0)
		b := mbxgLerp(p0, p1, t1)
		mbxgAddCylinder(m, a, b, linkR, linkR, 6, float64(i)*math.Pi/2.0, false, true, true)
	}
}

// mbxgAddSquareFrameFlat adds a flat hollow square strip frame centered at (cx, cy, cz).
func mbxgAddSquareFrameFlat(m *mbxgSubmesh, cx, cy, cz, halfSpan, stripW, height float64) {
	mbxgAddBox(m, cx, cy, cz-halfSpan, halfSpan*2+stripW, height, stripW)
	mbxgAddBox(m, cx, cy, cz+halfSpan, halfSpan*2+stripW, height, stripW)
	mbxgAddBox(m, cx-halfSpan, cy, cz, stripW, height, halfSpan*2-stripW)
	mbxgAddBox(m, cx+halfSpan, cy, cz, stripW, height, halfSpan*2-stripW)
}

// mbxgAddBeamStrip adds a flat rectangular strip connecting p0 to p1.
func mbxgAddBeamStrip(m *mbxgSubmesh, p0, p1 mbxgVec3, width, height float64) {
	d := mbxgSub(p1, p0)
	l := mbxgLen(d)
	if l < 1e-6 {
		return
	}
	fwd := mbxgScale(d, 1.0/l)
	up := mbxgVec3{0, 1, 0}
	right := mbxgUnit(mbxgCross(up, fwd))
	mid := mbxgScale(mbxgAdd(p0, p1), 0.5)
	mbxgAddBoxOriented(m, mid, fwd, up, right, l, height, width)
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

type mbxgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbxgSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbxgNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbxgSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mbxgVec3 struct {
	x, y, z float64
}

func mbxgAdd(a, b mbxgVec3) mbxgVec3 { return mbxgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbxgSub(a, b mbxgVec3) mbxgVec3 { return mbxgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbxgScale(a mbxgVec3, s float64) mbxgVec3 { return mbxgVec3{a.x * s, a.y * s, a.z * s} }

func mbxgDot(a, b mbxgVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mbxgLen(a mbxgVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mbxgLerp(a, b mbxgVec3, t float64) mbxgVec3 {
	return mbxgVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mbxgCross(a, b mbxgVec3) mbxgVec3 {
	return mbxgVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbxgUnit(a mbxgVec3) mbxgVec3 {
	nx, ny, nz := mbxgNormalize3(a.x, a.y, a.z)
	return mbxgVec3{nx, ny, nz}
}

func mbxgOrthoBasis(axis mbxgVec3) (mbxgVec3, mbxgVec3, mbxgVec3) {
	w := mbxgUnit(axis)
	ref := mbxgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbxgVec3{1, 0, 0}
	}
	u := mbxgUnit(mbxgCross(ref, w))
	v := mbxgUnit(mbxgCross(w, u))
	return u, v, w
}

func mbxgAddBox(m *mbxgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mbxgAddBoxOriented(m, mbxgVec3{cx, cy, cz}, mbxgVec3{1, 0, 0}, mbxgVec3{0, 1, 0}, mbxgVec3{0, 0, 1}, sx, sy, sz)
}

// mbxgAddBoxOriented adds a box centered at center with orthonormal axes (ux, uy, uz) and dimensions (sx, sy, sz).
func mbxgAddBoxOriented(m *mbxgSubmesh, center, ux, uy, uz mbxgVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	u := mbxgUnit(ux)
	v := mbxgUnit(uy)
	w := mbxgUnit(mbxgCross(u, v))
	v = mbxgUnit(mbxgCross(w, u))

	hu := mbxgScale(u, sx*0.5)
	hv := mbxgScale(v, sy*0.5)
	hw := mbxgScale(w, sz*0.5)

	pt := func(su, sv, sw float64) mbxgVec3 {
		return mbxgAdd(center, mbxgAdd(mbxgScale(hu, su), mbxgAdd(mbxgScale(hv, sv), mbxgScale(hw, sw))))
	}

	addFace := func(a, b, c, d, n mbxgVec3) {
		ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	}

	// +w, -w
	addFace(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	addFace(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mbxgScale(w, -1))
	// +u, -u
	addFace(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u)
	addFace(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mbxgScale(u, -1))
	// +v, -v
	addFace(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v)
	addFace(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mbxgScale(v, -1))
}

// mbxgAddPolygonPrism builds a regular vertical prism between y0 and y1 centered at (cx, cz).
func mbxgAddPolygonPrism(m *mbxgSubmesh, cx, cz, y0, y1, radius float64, sides int, rotOffset float64) {
	if sides < 3 || radius <= 0 || y1 <= y0 {
		return
	}
	mbxgAddCylinder(m, mbxgVec3{cx, y0, cz}, mbxgVec3{cx, y1, cz}, radius, radius, sides, rotOffset, true, true, true)
}

// mbxgAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mbxgAddCylinder(m *mbxgSubmesh, p0, p1 mbxgVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mbxgSub(p1, p0)
	length := mbxgLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mbxgOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mbxgVec3, rad, angle float64) mbxgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mbxgAdd(base, mbxgAdd(mbxgScale(uAxis, rad*c), mbxgScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mbxgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mbxgAdd(mbxgScale(uAxis, c), mbxgScale(vAxis, s))
		return mbxgUnit(mbxgAdd(mbxgScale(radDir, nr), mbxgScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mbxgScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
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
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

type mbxgProfilePt struct {
	y float64
	r float64
}

// mbxgAddLathe revolves a vertical profile around (cx, cz) with outward normals and UVs.
func mbxgAddLathe(m *mbxgSubmesh, cx, cz float64, pts []mbxgProfilePt, segments int, capBottom, capTop bool) {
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
		dy, dr := p1.y-p0.y, p1.r-p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr, ny := dy/lenM, -dr/lenM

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
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+pts[0].r*c, y0, cz+pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+last.r*c, y1, cz+last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mbxgAddTorus builds a closed torus ring centered at center with normal along axis.
func mbxgAddTorus(m *mbxgSubmesh, center, axis mbxgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mbxgOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mbxgVec3, mbxgVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mbxgAdd(mbxgScale(uAxis, ca), mbxgScale(vAxis, sa))
		n := mbxgUnit(mbxgAdd(mbxgScale(radDir, cb), mbxgScale(wAxis, sb)))
		p := mbxgAdd(center, mbxgAdd(mbxgScale(radDir, majorR+minorR*cb), mbxgScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mbxgAddSphere adds an axis-aligned ellipsoid centered at (cx, cy, cz).
func mbxgAddSphere(m *mbxgSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	mbxgAddEllipsoidOriented(m, mbxgVec3{cx, cy, cz}, mbxgVec3{1, 0, 0}, mbxgVec3{0, 1, 0}, mbxgVec3{0, 0, 1}, rx, ry, rz, uSegs, vSegs)
}

// mbxgAddEllipsoidOriented adds an oriented ellipsoid with outward normals and UVs.
func mbxgAddEllipsoidOriented(m *mbxgSubmesh, center, ux, uy, uz mbxgVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 6 || vSegs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	u := mbxgUnit(ux)
	v := mbxgUnit(uy)
	w := mbxgUnit(mbxgCross(u, v))
	v = mbxgUnit(mbxgCross(w, u))

	eval := func(phi, theta float64) (mbxgVec3, mbxgVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		lx, ly, lz := sp*ct, cp, sp*st
		p := mbxgAdd(center, mbxgAdd(mbxgScale(u, lx*rx), mbxgAdd(mbxgScale(v, ly*ry), mbxgScale(w, lz*rz))))
		n := mbxgUnit(mbxgAdd(mbxgScale(u, lx/rx), mbxgAdd(mbxgScale(v, ly/ry), mbxgScale(w, lz/rz))))
		return p, n
	}

	for j := 0; j < vSegs; j++ {
		phi0 := math.Pi * float64(j) / float64(vSegs)
		phi1 := math.Pi * float64(j+1) / float64(vSegs)
		vv0 := float64(j) / float64(vSegs)
		vv1 := float64(j+1) / float64(vSegs)
		for i := 0; i < uSegs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			uu0 := float64(i) / float64(uSegs)
			uu1 := float64(i+1) / float64(uSegs)

			p00, n00 := eval(phi0, t0)
			p10, n10 := eval(phi0, t1)
			p11, n11 := eval(phi1, t1)
			p01, n01 := eval(phi1, t0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, uu0, vv0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, uu1, vv0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, uu1, vv1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, uu0, vv1)

			if j > 0 {
				m.AddTri(va, vb, vc)
			}
			if j < vSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mbxgAddCatenaryTube sweeps a smooth circular tube with parabolic sag between start and end.
func mbxgAddCatenaryTube(m *mbxgSubmesh, start, end mbxgVec3, sag, radius float64, spanSegs, radialSegs int) {
	if spanSegs < 2 || radialSegs < 4 || radius <= 0 {
		return
	}
	pts := make([]mbxgVec3, spanSegs+1)
	for i := 0; i <= spanSegs; i++ {
		t := float64(i) / float64(spanSegs)
		p := mbxgLerp(start, end, t)
		p.y -= sag * 4.0 * t * (1.0 - t)
		pts[i] = p
	}
	for i := 0; i < spanSegs; i++ {
		mbxgAddCylinder(m, pts[i], pts[i+1], radius, radius, radialSegs, 0, false, i == 0, i == spanSegs-1)
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, Color & IO Helpers
// ---------------------------------------------------------------------------

func mbxgNormalize2(x, z float64) (float64, float64) {
	l := math.Hypot(x, z)
	if l <= 1e-12 {
		return 1, 0
	}
	return x / l, z / l
}

func mbxgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbxgClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mbxgRNG struct {
	state uint64
}

func mbxgNewRNG(seed int64) *mbxgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbxgRNG{state: s}
}

func (r *mbxgRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbxgRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbxgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbxgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbxgCleanZero(v[0]), mbxgCleanZero(v[1]), mbxgCleanZero(v[2])}
}

func mbxgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbxgParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbxgSRGBToLinear(float64(r) / 255.0),
		mbxgSRGBToLinear(float64(g) / 255.0),
		mbxgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbxgSRGBToLinear(c float64) float64 {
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

func mbxgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshboxing-*.tmp")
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
