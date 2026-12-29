package authormeshglobe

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
	mfbrDefaultStyle      = "wood"
	mfbrDefaultLength     = 6.0
	mfbrDefaultWidth      = 2.0
	mfbrDefaultArchHeight = 0.6
	mfbrMinArchHeight     = 0.0
	mfbrMaxArchHeight     = 3.0
)

// MeshFootbridgeOptions configures BuildMeshFootbridge and WriteMeshFootbridgeGLB.
type MeshFootbridgeOptions struct {
	Style      string
	Length     float64
	Width      float64
	ArchHeight float64
	Railings   bool
	DeckColor  string
	RailColor  string
}

// DefaultMeshFootbridgeOptions returns the default modular footbridge options.
func DefaultMeshFootbridgeOptions() MeshFootbridgeOptions {
	return MeshFootbridgeOptions{
		Style:      mfbrDefaultStyle,
		Length:     mfbrDefaultLength,
		Width:      mfbrDefaultWidth,
		ArchHeight: mfbrDefaultArchHeight,
		Railings:   true,
	}
}

// MeshFootbridgeReport summarizes a BuildMeshFootbridge or WriteMeshFootbridgeGLB run.
type MeshFootbridgeReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	ArchHeight float64    `json:"archHeight"`
	Railings   bool       `json:"railings"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mfbrStylePreset struct {
	deckHex       string
	railHex       string
	deckRoughness float32
	deckMetallic  float32
	railRoughness float32
	railMetallic  float32
}

type mfbrNormalizedOpts struct {
	style         string
	length        float64
	width         float64
	archHeight    float64
	railings      bool
	deckColor     [3]float64
	railColor     [3]float64
	deckRoughness float32
	deckMetallic  float32
	railRoughness float32
	railMetallic  float32
}

func mfbrStyleDefaults(style string) (mfbrStylePreset, bool) {
	switch style {
	case "wood":
		return mfbrStylePreset{
			deckHex:       "#8b6239",
			railHex:       "#614226",
			deckRoughness: 0.85,
			deckMetallic:  0.0,
			railRoughness: 0.88,
			railMetallic:  0.0,
		}, true
	case "stone":
		return mfbrStylePreset{
			deckHex:       "#8d887e",
			railHex:       "#6f6b63",
			deckRoughness: 0.90,
			deckMetallic:  0.0,
			railRoughness: 0.88,
			railMetallic:  0.0,
		}, true
	case "rope":
		return mfbrStylePreset{
			deckHex:       "#92673d",
			railHex:       "#a98d63",
			deckRoughness: 0.88,
			deckMetallic:  0.0,
			railRoughness: 0.92,
			railMetallic:  0.0,
		}, true
	case "catwalk":
		return mfbrStylePreset{
			deckHex:       "#5a636c",
			railHex:       "#d49b27",
			deckRoughness: 0.45,
			deckMetallic:  0.78,
			railRoughness: 0.38,
			railMetallic:  0.65,
		}, true
	case "japanese":
		return mfbrStylePreset{
			deckHex:       "#5c4331",
			railHex:       "#b8291e",
			deckRoughness: 0.80,
			deckMetallic:  0.0,
			railRoughness: 0.35,
			railMetallic:  0.05,
		}, true
	default:
		return mfbrStylePreset{}, false
	}
}

func mfbrNormalizeOptions(opts MeshFootbridgeOptions) (mfbrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfbrDefaultStyle
	}
	preset, ok := mfbrStyleDefaults(style)
	if !ok {
		return mfbrNormalizedOpts{}, fmt.Errorf("gen mesh footbridge: unsupported style %q (want wood, stone, rope, catwalk, or japanese)", opts.Style)
	}

	if !mfbrIsFinite(opts.Length) || opts.Length <= 0 {
		return mfbrNormalizedOpts{}, fmt.Errorf("gen mesh footbridge: length must be finite and > 0, got %v", opts.Length)
	}
	if !mfbrIsFinite(opts.Width) || opts.Width <= 0 {
		return mfbrNormalizedOpts{}, fmt.Errorf("gen mesh footbridge: width must be finite and > 0, got %v", opts.Width)
	}
	if !mfbrIsFinite(opts.ArchHeight) || opts.ArchHeight < mfbrMinArchHeight || opts.ArchHeight > mfbrMaxArchHeight {
		return mfbrNormalizedOpts{}, fmt.Errorf("gen mesh footbridge: arch-height must be in [%.0f, %.0f], got %v", mfbrMinArchHeight, mfbrMaxArchHeight, opts.ArchHeight)
	}

	deckHex := strings.TrimSpace(opts.DeckColor)
	if deckHex == "" {
		deckHex = preset.deckHex
	}
	deckColor, err := mfbrParseHexRGBLinear(deckHex)
	if err != nil {
		return mfbrNormalizedOpts{}, diag.Usagef("-deck-color: %v", err)
	}

	railHex := strings.TrimSpace(opts.RailColor)
	if railHex == "" {
		railHex = preset.railHex
	}
	railColor, err := mfbrParseHexRGBLinear(railHex)
	if err != nil {
		return mfbrNormalizedOpts{}, diag.Usagef("-railing-color: %v", err)
	}

	return mfbrNormalizedOpts{
		style:         style,
		length:        opts.Length,
		width:         opts.Width,
		archHeight:    opts.ArchHeight,
		railings:      opts.Railings,
		deckColor:     deckColor,
		railColor:     railColor,
		deckRoughness: preset.deckRoughness,
		deckMetallic:  preset.deckMetallic,
		railRoughness: preset.railRoughness,
		railMetallic:  preset.railMetallic,
	}, nil
}

// BuildMeshFootbridge constructs a deterministic modular footbridge scene model
// spanning [-Length/2, +Length/2] along X and grounded at Y = 0 at both ends.
func BuildMeshFootbridge(opts MeshFootbridgeOptions) (*scenemodel.Built, MeshFootbridgeReport, error) {
	cfg, err := mfbrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFootbridgeReport{}, err
	}

	var deck, rail mfbrBuilder
	switch cfg.style {
	case "wood":
		mfbrBuildWood(&deck, &rail, cfg)
	case "stone":
		mfbrBuildStone(&deck, &rail, cfg)
	case "rope":
		mfbrBuildRope(&deck, &rail, cfg)
	case "catwalk":
		mfbrBuildCatwalk(&deck, &rail, cfg)
	case "japanese":
		mfbrBuildJapanese(&deck, &rail, cfg)
	}

	deckMat := scenemodel.Material{
		Name: "bridge_deck",
		BaseColor: math3d.Vec4{
			X: float32(cfg.deckColor[0]),
			Y: float32(cfg.deckColor[1]),
			Z: float32(cfg.deckColor[2]),
			W: 1.0,
		},
		Roughness: cfg.deckRoughness,
		Metallic:  cfg.deckMetallic,
		AlphaMode: render3d.AlphaOpaque,
	}

	parts := []scenemodel.Part{{
		Mesh:       deck.ToMesh(),
		MeshID:     0,
		MaterialID: 0,
		Material:   deckMat,
	}}

	if cfg.railings && len(rail.positions) > 0 {
		railMat := scenemodel.Material{
			Name: "bridge_rail",
			BaseColor: math3d.Vec4{
				X: float32(cfg.railColor[0]),
				Y: float32(cfg.railColor[1]),
				Z: float32(cfg.railColor[2]),
				W: 1.0,
			},
			Roughness: cfg.railRoughness,
			Metallic:  cfg.railMetallic,
			AlphaMode: render3d.AlphaOpaque,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       rail.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   railMat,
		})
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, pos := range p.Mesh.Positions {
			x, y, z := float64(pos.X), float64(pos.Y), float64(pos.Z)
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("footbridge")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFootbridgeReport{}, fmt.Errorf("gen mesh footbridge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"footbridge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "footbridge",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshFootbridgeReport{
		Style:      cfg.style,
		Length:     cfg.length,
		Width:      cfg.width,
		ArchHeight: cfg.archHeight,
		Railings:   cfg.railings,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mfbrCleanVec3(bMin),
		BoundsMax:  mfbrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFootbridgeGLB generates a modular footbridge mesh and writes it atomically to outPath.
func WriteMeshFootbridgeGLB(outPath string, opts MeshFootbridgeOptions) (MeshFootbridgeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFootbridgeReport{}, errors.New("gen mesh footbridge: output path is required")
	}

	built, rep, err := BuildMeshFootbridge(opts)
	if err != nil {
		return MeshFootbridgeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFootbridgeReport{}, fmt.Errorf("gen mesh footbridge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFootbridgeReport{}, fmt.Errorf("gen mesh footbridge: mkdir: %w", err)
	}
	if err := mfbrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFootbridgeReport{}, fmt.Errorf("gen mesh footbridge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mfbrBuildWood builds a rustic arched timber plank bridge with twin stringers
// and optional wooden post railings.
func mfbrBuildWood(deck, rail *mfbrBuilder, cfg mfbrNormalizedOpts) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5
	arch := cfg.archHeight

	stringerH := 0.14
	stringerW := math.Min(0.12, W*0.18)
	plankThick := 0.05

	archY := func(u float64) float64 {
		t := 2.0*u - 1.0
		return arch * (1.0 - t*t)
	}
	archSlope := func(u float64) float64 {
		t := 2.0*u - 1.0
		return -4.0 * arch * t / L
	}

	// Twin longitudinal stringers grounded at Y=0 at both ends.
	segs := mfbrClampInt(int(math.Round(L*3.0)), 8, 64)
	stringerZ := math.Max(0, halfW-math.Min(0.18, W*0.22))
	for _, sign := range []float64{-1, 1} {
		z := sign * stringerZ
		pts := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			x := -halfL + u*L
			y := archY(u) + stringerH*0.5
			pts[i] = [3]float64{x, y, z}
		}
		deck.addSweepRect(pts, stringerW*0.5, stringerH*0.5, -halfL, halfL)
	}

	// Transverse wooden planks spanning full width along Z.
	nPlanks := mfbrClampInt(int(math.Round(L/0.28)), 4, 120)
	pitch := L / float64(nPlanks)
	plankLen := pitch * 0.88
	halfPlank := plankLen * 0.5
	for i := 0; i < nPlanks; i++ {
		var x float64
		if nPlanks == 1 {
			x = 0
		} else {
			t := float64(i) / float64(nPlanks-1)
			x = (-halfL + halfPlank) + t*(L-plankLen)
		}
		u := (x + halfL) / L
		y := archY(u) + stringerH + plankThick*0.5
		slope := archSlope(u)
		// Keep plank outer edges strictly within [-halfL, +halfL].
		ax, ay := mfbrNormalize2(1.0, slope)
		// Shrink half-length slightly on steep slopes so rotated corners never exceed [-halfL, halfL].
		maxHX := halfPlank
		if ax > 1e-6 {
			rem := math.Min(halfL-x, x+halfL)
			extraY := math.Abs(ay) * (plankThick * 0.5)
			if avail := (rem - extraY) / ax; avail > 0 && avail < maxHX {
				maxHX = avail
			}
		}
		deck.AddOrientedBox(
			[3]float64{x, y, 0},
			[3]float64{ax, ay, 0},
			[3]float64{-ay, ax, 0},
			[3]float64{0, 0, 1},
			maxHX, plankThick*0.5, halfW,
		)
	}

	if !cfg.railings {
		return
	}

	postHalf := math.Min(0.045, L*0.04)
	postH := 0.95
	railZ := math.Max(0, halfW-math.Min(0.07, W*0.12))
	nPosts := mfbrClampInt(int(math.Round(L/1.4))+1, 3, 25)

	for _, sign := range []float64{-1, 1} {
		z := sign * railZ
		topPts := make([][3]float64, nPosts)
		midPts := make([][3]float64, nPosts)
		for i := 0; i < nPosts; i++ {
			t := float64(i) / float64(nPosts-1)
			x := (-halfL + postHalf) + t*(L-2.0*postHalf)
			u := (x + halfL) / L
			baseY := archY(u) + stringerH
			rail.AddBox(x-postHalf, baseY, z-postHalf, x+postHalf, baseY+postH, z+postHalf)
			topPts[i] = [3]float64{x, baseY + postH - 0.03, z}
			midPts[i] = [3]float64{x, baseY + postH*0.5, z}
		}
		rail.addSweepRect(topPts, postHalf*1.1, 0.035, -halfL, halfL)
		rail.addSweepRect(midPts, postHalf*0.75, 0.025, -halfL, halfL)
	}
}

// mfbrBuildStone builds a solid curved medieval stone arch footbridge with thick
// stone parapet walls and coping caps.
func mfbrBuildStone(deck, rail *mfbrBuilder, cfg mfbrNormalizedOpts) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5
	arch := cfg.archHeight

	minThick := 0.22
	segs := mfbrClampInt(int(math.Round(L*3.5)), 12, 72)

	topY := func(u float64) float64 {
		return minThick + arch*math.Sin(math.Pi*u)
	}
	botY := func(u float64) float64 {
		return arch * 0.72 * math.Sin(math.Pi*u)
	}

	// Solid curved masonry arch body from x=-halfL to +halfL.
	deck.addLoftedSpan(segs, halfL, -halfW, halfW, botY, topY)

	if !cfg.railings {
		return
	}

	parapetW := math.Min(0.20, W*0.20)
	parapetH := 0.78
	copingExtra := math.Min(0.03, parapetW*0.25)
	copingH := 0.08

	parapetBot := func(u float64) float64 {
		return topY(u) - 0.02
	}
	parapetTop := func(u float64) float64 {
		return topY(u) + parapetH
	}
	copingBot := func(u float64) float64 {
		return topY(u) + parapetH
	}
	copingTop := func(u float64) float64 {
		return topY(u) + parapetH + copingH
	}

	for _, sign := range []float64{-1, 1} {
		var z0, z1 float64
		if sign < 0 {
			z0 = -halfW
			z1 = -halfW + parapetW
		} else {
			z0 = halfW - parapetW
			z1 = halfW
		}
		rail.addLoftedSpan(segs, halfL, z0, z1, parapetBot, parapetTop)
		rail.addLoftedSpan(segs, halfL, z0-copingExtra, z1+copingExtra, copingBot, copingTop)
	}
}

// mfbrBuildRope builds a sagging catenary suspension rope bridge grounded at Y=0
// at both ends with wooden slats, end anchor posts, and drooping side handrail ropes.
func mfbrBuildRope(deck, rail *mfbrBuilder, cfg mfbrNormalizedOpts) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5
	sag := cfg.archHeight

	slatThick := 0.045
	sagY := func(u float64) float64 {
		return -sag * 4.0 * u * (1.0 - u)
	}
	sagSlope := func(u float64) float64 {
		return -sag * 4.0 * (1.0 - 2.0*u) / L
	}

	// Individual wooden slats along the catenary curve.
	nSlats := mfbrClampInt(int(math.Round(L/0.26)), 4, 120)
	pitch := L / float64(nSlats)
	slatLen := pitch * 0.80
	halfSlat := slatLen * 0.5
	for i := 0; i < nSlats; i++ {
		var x float64
		if nSlats == 1 {
			x = 0
		} else {
			t := float64(i) / float64(nSlats-1)
			x = (-halfL + halfSlat) + t*(L-slatLen)
		}
		u := (x + halfL) / L
		y := sagY(u) + slatThick*0.5
		slope := sagSlope(u)
		ax, ay := mfbrNormalize2(1.0, slope)
		maxHX := halfSlat
		if ax > 1e-6 {
			rem := math.Min(halfL-x, x+halfL)
			extraY := math.Abs(ay) * (slatThick * 0.5)
			if avail := (rem - extraY) / ax; avail > 0 && avail < maxHX {
				maxHX = avail
			}
		}
		deck.AddOrientedBox(
			[3]float64{x, y, 0},
			[3]float64{ax, ay, 0},
			[3]float64{-ay, ax, 0},
			[3]float64{0, 0, 1},
			maxHX, slatThick*0.5, halfW,
		)
	}

	// Twin under-deck support ropes.
	segs := mfbrClampInt(int(math.Round(L*3.0)), 10, 64)
	ropeZ := math.Max(0, halfW-math.Min(0.14, W*0.20))
	for _, sign := range []float64{-1, 1} {
		z := sign * ropeZ
		pts := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			x := -halfL + u*L
			pts[i] = [3]float64{x, sagY(u) - 0.025, z}
		}
		deck.addSweepRect(pts, 0.025, 0.025, -halfL, halfL)
	}

	if !cfg.railings {
		return
	}

	postHalf := math.Min(0.065, L*0.05)
	postH := 1.25
	railZ := math.Max(0, halfW-math.Min(0.07, W*0.12))
	topAttachY := postH - 0.10
	midAttachY := postH * 0.52

	topSag := sag*0.85 + math.Min(0.15, L*0.025)
	midSag := sag*0.92 + math.Min(0.10, L*0.018)

	// Four end anchor posts grounded at Y=0.
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfL - postHalf)
		for _, sz := range []float64{-1, 1} {
			pz := sz * railZ
			rail.AddBox(px-postHalf, 0, pz-postHalf, px+postHalf, postH, pz+postHalf)
		}
	}

	// Drooping side handrail ropes and vertical suspender hangers.
	xStart := -halfL + postHalf
	xEnd := halfL - postHalf
	span := xEnd - xStart
	nHangers := mfbrClampInt(int(math.Round(L/0.9)), 2, 32)
	for _, sz := range []float64{-1, 1} {
		pz := sz * railZ
		topPts := make([][3]float64, segs+1)
		midPts := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			x := xStart + u*span
			topPts[i] = [3]float64{x, topAttachY - topSag*4.0*u*(1.0-u), pz}
			midPts[i] = [3]float64{x, midAttachY - midSag*4.0*u*(1.0-u), pz}
		}
		rail.addSweepRect(topPts, 0.024, 0.024, -halfL, halfL)
		rail.addSweepRect(midPts, 0.016, 0.016, -halfL, halfL)

		for h := 1; h < nHangers; h++ {
			u := float64(h) / float64(nHangers)
			x := xStart + u*span
			uFull := (x + halfL) / L
			yBot := sagY(uFull) + slatThick*0.5
			yTop := topAttachY - topSag*4.0*u*(1.0-u)
			if yTop > yBot+0.05 {
				rail.AddBox(x-0.012, yBot, pz-0.012, x+0.012, yTop, pz+0.012)
			}
		}
	}
}

// mfbrBuildCatwalk builds a flat industrial steel grating walkway with I-beam side
// stringers, safety toe-kickers, and tubular guardrails.
func mfbrBuildCatwalk(deck, rail *mfbrBuilder, cfg mfbrNormalizedOpts) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5

	beamH := 0.14
	flangeW := math.Min(0.08, W*0.14)
	flangeH := 0.025
	webW := flangeW * 0.35

	// Grating deck plate + transverse under-ribs.
	deckInnerZ := math.Max(0.02, halfW-flangeW*0.5)
	deck.AddBox(-halfL, 0.07, -deckInnerZ, halfL, 0.125, deckInnerZ)

	nRibs := mfbrClampInt(int(math.Round(L/0.6))+1, 3, 40)
	ribHalfX := math.Min(0.025, L*0.03)
	for i := 0; i < nRibs; i++ {
		t := float64(i) / float64(nRibs-1)
		x := (-halfL + ribHalfX) + t*(L-2.0*ribHalfX)
		deck.AddBox(x-ribHalfX, 0.01, -deckInnerZ, x+ribHalfX, 0.07, deckInnerZ)
	}

	// Twin steel I-beam side rails grounded at Y=0.
	for _, sign := range []float64{-1, 1} {
		var zOut, zIn float64
		if sign < 0 {
			zOut = -halfW
			zIn = -halfW + flangeW
		} else {
			zOut = halfW - flangeW
			zIn = halfW
		}
		zc := (zOut + zIn) * 0.5
		deck.AddBox(-halfL, 0, zOut, halfL, flangeH, zIn)
		deck.AddBox(-halfL, flangeH, zc-webW*0.5, halfL, beamH-flangeH, zc+webW*0.5)
		deck.AddBox(-halfL, beamH-flangeH, zOut, halfL, beamH, zIn)
	}

	if !cfg.railings {
		return
	}

	// Safety toe-kickers, tubular stanchions, and twin guardrails.
	toeH := 0.12
	toeThick := 0.022
	railH := 1.05
	tubeR := 0.020
	stanchionZ := math.Max(0, halfW-flangeW*0.5)
	nPosts := mfbrClampInt(int(math.Round(L/1.25))+1, 3, 28)
	endInset := math.Min(0.04, L*0.05)

	for _, sign := range []float64{-1, 1} {
		pz := sign * stanchionZ
		var tz0, tz1 float64
		if sign < 0 {
			tz0 = -halfW
			tz1 = -halfW + toeThick
		} else {
			tz0 = halfW - toeThick
			tz1 = halfW
		}
		rail.AddBox(-halfL, beamH, tz0, halfL, beamH+toeH, tz1)

		for i := 0; i < nPosts; i++ {
			t := float64(i) / float64(nPosts-1)
			x := (-halfL + endInset) + t*(L-2.0*endInset)
			rail.AddCylinder([3]float64{x, beamH, pz}, [3]float64{x, beamH + railH, pz}, tubeR, 8)
		}

		rail.AddCylinder([3]float64{-halfL, beamH + railH - 0.02, pz}, [3]float64{halfL, beamH + railH - 0.02, pz}, tubeR, 8)
		rail.AddCylinder([3]float64{-halfL, beamH + railH*0.52, pz}, [3]float64{halfL, beamH + railH*0.52, pz}, tubeR*0.85, 8)
	}
}

// mfbrBuildJapanese builds a high-arched vermilion taikobashi garden bridge with
// curved rails and decorative post caps.
func mfbrBuildJapanese(deck, rail *mfbrBuilder, cfg mfbrNormalizedOpts) {
	L := cfg.length
	W := cfg.width
	halfL := L * 0.5
	halfW := W * 0.5
	arch := cfg.archHeight * 1.35

	beamH := 0.16
	beamW := math.Min(0.14, W*0.18)
	plankThick := 0.055

	archY := func(u float64) float64 {
		return arch * math.Sin(math.Pi*u)
	}
	archSlope := func(u float64) float64 {
		return arch * math.Pi * math.Cos(math.Pi*u) / L
	}

	// Curved dark-wood twin arch ribs grounded at Y=0 at both ends.
	segs := mfbrClampInt(int(math.Round(L*4.0)), 12, 72)
	beamZ := math.Max(0, halfW-math.Min(0.16, W*0.20))
	for _, sign := range []float64{-1, 1} {
		z := sign * beamZ
		pts := make([][3]float64, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			x := -halfL + u*L
			pts[i] = [3]float64{x, archY(u) + beamH*0.5, z}
		}
		deck.addSweepRect(pts, beamW*0.5, beamH*0.5, -halfL, halfL)
	}

	// Closely spaced cypress deck planks.
	nPlanks := mfbrClampInt(int(math.Round(L/0.22)), 6, 120)
	pitch := L / float64(nPlanks)
	plankLen := pitch * 0.92
	halfPlank := plankLen * 0.5
	for i := 0; i < nPlanks; i++ {
		var x float64
		if nPlanks == 1 {
			x = 0
		} else {
			t := float64(i) / float64(nPlanks-1)
			x = (-halfL + halfPlank) + t*(L-plankLen)
		}
		u := (x + halfL) / L
		y := archY(u) + beamH + plankThick*0.5
		slope := archSlope(u)
		ax, ay := mfbrNormalize2(1.0, slope)
		maxHX := halfPlank
		if ax > 1e-6 {
			rem := math.Min(halfL-x, x+halfL)
			extraY := math.Abs(ay) * (plankThick * 0.5)
			if avail := (rem - extraY) / ax; avail > 0 && avail < maxHX {
				maxHX = avail
			}
		}
		deck.AddOrientedBox(
			[3]float64{x, y, 0},
			[3]float64{ax, ay, 0},
			[3]float64{-ay, ax, 0},
			[3]float64{0, 0, 1},
			maxHX, plankThick*0.5, halfW,
		)
	}

	if !cfg.railings {
		return
	}

	// Vermilion posts with stepped giboshi decorative caps and curved top/lower rails.
	postHalf := math.Min(0.055, L*0.04)
	capHalf := math.Min(postHalf*1.25, L*0.05)
	postH := 0.92
	railZ := math.Max(0, halfW-math.Min(0.08, W*0.14))
	nPosts := mfbrClampInt(int(math.Round(L/1.3))+1, 3, 25)

	for _, sign := range []float64{-1, 1} {
		z := sign * railZ
		for i := 0; i < nPosts; i++ {
			t := float64(i) / float64(nPosts-1)
			x := (-halfL + capHalf) + t*(L-2.0*capHalf)
			u := (x + halfL) / L
			baseY := archY(u) + beamH
			rail.AddBox(x-postHalf, baseY, z-postHalf, x+postHalf, baseY+postH, z+postHalf)
			// Stepped giboshi-style post cap.
			rail.AddBox(x-capHalf, baseY+postH, z-capHalf, x+capHalf, baseY+postH+0.05, z+capHalf)
			rail.AddBox(x-postHalf*0.75, baseY+postH+0.05, z-postHalf*0.75, x+postHalf*0.75, baseY+postH+0.13, z+postHalf*0.75)
		}

		// Smooth curved top rail (kasagi) and lower rail (nuki) following the high arch.
		topPts := make([][3]float64, segs+1)
		midPts := make([][3]float64, segs+1)
		x0 := -halfL + capHalf
		x1 := halfL - capHalf
		span := x1 - x0
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			x := x0 + t*span
			u := (x + halfL) / L
			baseY := archY(u) + beamH
			topPts[i] = [3]float64{x, baseY + postH - 0.04, z}
			midPts[i] = [3]float64{x, baseY + postH*0.48, z}
		}
		rail.addSweepRect(topPts, postHalf*1.15, 0.045, -halfL, halfL)
		rail.addSweepRect(midPts, postHalf*0.80, 0.032, -halfL, halfL)
	}
}

type mfbrBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mfbrBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

// addQuad emits a single CCW outward-facing quad with clean world-space UVs.
func (b *mfbrBuilder) AddQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mfbrSub3(p1, p0)
	e2 := mfbrSub3(p2, p0)
	n := mfbrCross3(e1, e2)
	nl := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if nl <= 1e-12 {
		return
	}
	nx, ny, nz := n[0]/nl, n[1]/nl, n[2]/nl
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	base := uint32(len(b.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	ax, ay, az := math.Abs(nx), math.Abs(ny), math.Abs(nz)
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: float32(p[0]),
			Y: float32(p[1]),
			Z: float32(p[2]),
		})
		b.normals = append(b.normals, nv)
		var u, v float64
		switch {
		case ay >= ax && ay >= az:
			u, v = p[0], p[2]
		case ax >= ay && ax >= az:
			u, v = p[2], p[1]
		default:
			u, v = p[0], p[1]
		}
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mfbrBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
}

func (b *mfbrBuilder) AddOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*(sx*hx) + ay[0]*(sy*hy) + az[0]*(sz*hz),
			center[1] + ax[1]*(sx*hx) + ay[1]*(sy*hy) + az[1]*(sz*hz),
			center[2] + ax[2]*(sx*hx) + ay[2]*(sy*hy) + az[2]*(sz*hz),
		}
	}
	c000 := pt(-1, -1, -1)
	c100 := pt(+1, -1, -1)
	c110 := pt(+1, +1, -1)
	c010 := pt(-1, +1, -1)
	c001 := pt(-1, -1, +1)
	c101 := pt(+1, -1, +1)
	c111 := pt(+1, +1, +1)
	c011 := pt(-1, +1, +1)

	b.AddQuad(c011, c111, c110, c010) // +ay
	b.AddQuad(c000, c100, c101, c001) // -ay
	b.AddQuad(c001, c101, c111, c011) // +az
	b.AddQuad(c100, c000, c010, c110) // -az
	b.AddQuad(c101, c100, c110, c111) // +ax
	b.AddQuad(c000, c001, c011, c010) // -ax
}

// addLoftedSpan builds a solid closed prism spanning x in [-halfL, +halfL], z in [z0, z1],
// with bottom profile botY(u) and top profile topY(u).
func (b *mfbrBuilder) addLoftedSpan(segs int, halfL, z0, z1 float64, botY, topY func(u float64) float64) {
	if segs < 1 || z1 <= z0 {
		return
	}
	L := halfL * 2.0
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		x0 := -halfL + u0*L
		x1 := -halfL + u1*L
		yb0, yt0 := botY(u0), topY(u0)
		yb1, yt1 := botY(u1), topY(u1)

		// Top face (+Y)
		b.AddQuad([3]float64{x0, yt0, z1}, [3]float64{x1, yt1, z1}, [3]float64{x1, yt1, z0}, [3]float64{x0, yt0, z0})
		// Bottom face (-Y)
		b.AddQuad([3]float64{x0, yb0, z0}, [3]float64{x1, yb1, z0}, [3]float64{x1, yb1, z1}, [3]float64{x0, yb0, z1})
		// +Z side
		b.AddQuad([3]float64{x0, yb0, z1}, [3]float64{x1, yb1, z1}, [3]float64{x1, yt1, z1}, [3]float64{x0, yt0, z1})
		// -Z side
		b.AddQuad([3]float64{x1, yb1, z0}, [3]float64{x0, yb0, z0}, [3]float64{x0, yt0, z0}, [3]float64{x1, yt1, z0})
	}
	// End caps at x=-halfL and x=+halfL.
	b.AddQuad(
		[3]float64{-halfL, botY(0), z0},
		[3]float64{-halfL, botY(0), z1},
		[3]float64{-halfL, topY(0), z1},
		[3]float64{-halfL, topY(0), z0},
	)
	b.AddQuad(
		[3]float64{halfL, botY(1), z1},
		[3]float64{halfL, botY(1), z0},
		[3]float64{halfL, topY(1), z0},
		[3]float64{halfL, topY(1), z1},
	)
}

// addSweepRect sweeps a rectangular cross-section (width 2*halfZ along Z, height 2*halfY
// perpendicular to the curve in XY) along a polyline pts, clamping X strictly to [minX, maxX].
func (b *mfbrBuilder) addSweepRect(pts [][3]float64, halfZ, halfY, minX, maxX float64) {
	if len(pts) < 2 || halfZ <= 0 || halfY <= 0 {
		return
	}
	// Ring corners per point: 0=(top,+Z), 1=(top,-Z), 2=(bot,-Z), 3=(bot,+Z).
	rings := make([][4][3]float64, len(pts))
	for i, p := range pts {
		var tx, ty float64
		switch i {
		case 0:
			tx, ty = pts[1][0]-p[0], pts[1][1]-p[1]
		case len(pts) - 1:
			tx, ty = p[0]-pts[i-1][0], p[1]-pts[i-1][1]
		default:
			tx, ty = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1]
		}
		tx, ty = mfbrNormalize2(tx, ty)
		nx, ny := -ty, tx
		if ny < 0 {
			nx, ny = -nx, -ny
		}
		// Keep vertical ends flush at X boundaries so swept beams never protrude past [-L/2, L/2].
		if i == 0 || i == len(pts)-1 {
			nx, ny = 0, 1
		}
		clampX := func(x float64) float64 {
			if x < minX {
				return minX
			}
			if x > maxX {
				return maxX
			}
			return x
		}
		rings[i] = [4][3]float64{
			{clampX(p[0] + nx*halfY), p[1] + ny*halfY, p[2] + halfZ},
			{clampX(p[0] + nx*halfY), p[1] + ny*halfY, p[2] - halfZ},
			{clampX(p[0] - nx*halfY), p[1] - ny*halfY, p[2] - halfZ},
			{clampX(p[0] - nx*halfY), p[1] - ny*halfY, p[2] + halfZ},
		}
	}

	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		b.AddQuad(r0[0], r1[0], r1[1], r0[1]) // top
		b.AddQuad(r0[2], r1[2], r1[3], r0[3]) // bottom
		b.AddQuad(r0[3], r1[3], r1[0], r0[0]) // +Z
		b.AddQuad(r0[1], r1[1], r1[2], r0[2]) // -Z
	}
	// Start cap (-X) and end cap (+X).
	rStart := rings[0]
	b.AddQuad(rStart[2], rStart[3], rStart[0], rStart[1])
	rEnd := rings[len(rings)-1]
	b.AddQuad(rEnd[3], rEnd[2], rEnd[1], rEnd[0])
}

// addCylinder builds a closed cylinder between p0 and p1 with outward normals and clean UVs.
func (b *mfbrBuilder) AddCylinder(p0, p1 [3]float64, radius float64, segs int) {
	if radius <= 0 || segs < 3 {
		return
	}
	axis := mfbrSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-12 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mfbrNormalize3v(mfbrCross3(ref, dir))
	vAxis := mfbrNormalize3v(mfbrCross3(dir, uAxis))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := [3]float64{
			(uAxis[0]*ca + vAxis[0]*sa) * radius,
			(uAxis[1]*ca + vAxis[1]*sa) * radius,
			(uAxis[2]*ca + vAxis[2]*sa) * radius,
		}
		ring0[i] = [3]float64{p0[0] + off[0], p0[1] + off[1], p0[2] + off[2]}
		ring1[i] = [3]float64{p1[0] + off[0], p1[1] + off[1], p1[2] + off[2]}
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// Outward side quad: tangent x dir points radially outward.
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i])
	}

	// End caps as triangle fans.
	b.addCapFan(p0, ring0, true)
	b.addCapFan(p1, ring1, false)
}

func (b *mfbrBuilder) addCapFan(center [3]float64, ring [][3]float64, flip bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	e1 := mfbrSub3(ring[0], center)
	e2 := mfbrSub3(ring[1], center)
	norm := mfbrCross3(e1, e2)
	if flip {
		norm = [3]float64{-norm[0], -norm[1], -norm[2]}
	}
	norm = mfbrNormalize3v(norm)
	nv := math3d.Vec3{X: float32(norm[0]), Y: float32(norm[1]), Z: float32(norm[2])}
	ax, ay, az := math.Abs(norm[0]), math.Abs(norm[1]), math.Abs(norm[2])
	uvOf := func(p [3]float64) math3d.Vec2 {
		switch {
		case ay >= ax && ay >= az:
			return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
		case ax >= ay && ax >= az:
			return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
		default:
			return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
		}
	}

	cIdx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	b.normals = append(b.normals, nv)
	b.uvs = append(b.uvs, uvOf(center))

	ringStart := uint32(len(b.positions))
	for _, p := range ring {
		b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.normals = append(b.normals, nv)
		b.uvs = append(b.uvs, uvOf(p))
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		if flip {
			b.indices = append(b.indices, cIdx, ringStart+uint32(j), ringStart+uint32(i))
		} else {
			b.indices = append(b.indices, cIdx, ringStart+uint32(i), ringStart+uint32(j))
		}
	}
}

func mfbrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfbrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfbrNormalize2(x, y float64) (float64, float64) {
	l := math.Hypot(x, y)
	if l <= 1e-12 {
		return 1, 0
	}
	return x / l, y / l
}

func mfbrNormalize3v(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mfbrClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mfbrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfbrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfbrCleanZero(v[0]), mfbrCleanZero(v[1]), mfbrCleanZero(v[2])}
}

func mfbrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfbrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfbrSRGBToLinear(float64(r) / 255.0),
		mfbrSRGBToLinear(float64(g) / 255.0),
		mfbrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfbrSRGBToLinear(c float64) float64 {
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

func mfbrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfootbridge-*.tmp")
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
