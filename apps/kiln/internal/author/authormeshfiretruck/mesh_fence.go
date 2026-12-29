package authormeshfiretruck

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
	mfncDefaultStyle     = "picket"
	mfncDefaultLength    = 3.0
	mfncDefaultHeight    = 1.2
	mfncDefaultSegments  = 1
	mfncDefaultPickets   = 10
	mfncDefaultRails     = 3
	mfncDefaultColor     = "#9e7b56"
	mfncDefaultPostColor = "#5c4632"

	mfncMinSegments = 1
	mfncMaxSegments = 32
	mfncMinPickets  = 2
	mfncMaxPickets  = 64
	mfncMinRails    = 2
	mfncMaxRails    = 6
)

// MeshFenceOptions configures BuildMeshFence and WriteMeshFenceGLB.
type MeshFenceOptions struct {
	Style     string
	Length    float64
	Height    float64
	Segments  int
	Pickets   int
	Rails     int
	Color     string
	PostColor string
}

// DefaultMeshFenceOptions returns the default modular fence generator options.
func DefaultMeshFenceOptions() MeshFenceOptions {
	return MeshFenceOptions{
		Style:     mfncDefaultStyle,
		Length:    mfncDefaultLength,
		Height:    mfncDefaultHeight,
		Segments:  mfncDefaultSegments,
		Pickets:   mfncDefaultPickets,
		Rails:     mfncDefaultRails,
		Color:     mfncDefaultColor,
		PostColor: mfncDefaultPostColor,
	}
}

// MeshFenceReport summarizes a BuildMeshFence or WriteMeshFenceGLB run.
type MeshFenceReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	TotalLength float64    `json:"totalLength"`
	Height      float64    `json:"height"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfncNormalizedOpts struct {
	style     string
	length    float64
	height    float64
	segments  int
	pickets   int
	rails     int
	color     [3]float64
	postColor [3]float64
}

func mfncNormalizeOptions(opts MeshFenceOptions) (mfncNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfncDefaultStyle
	}
	switch style {
	case "picket", "iron", "rail", "stone", "barrier":
	default:
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: unsupported style %q (want picket, iron, rail, stone, or barrier)", opts.Style)
	}

	if !mfncIsFinite(opts.Length) || opts.Length <= 0 {
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: length must be finite and > 0, got %v", opts.Length)
	}
	if !mfncIsFinite(opts.Height) || opts.Height <= 0 {
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Segments < mfncMinSegments || opts.Segments > mfncMaxSegments {
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: segments must be in [%d, %d], got %d", mfncMinSegments, mfncMaxSegments, opts.Segments)
	}
	if opts.Pickets < mfncMinPickets || opts.Pickets > mfncMaxPickets {
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: pickets must be in [%d, %d], got %d", mfncMinPickets, mfncMaxPickets, opts.Pickets)
	}

	rails := opts.Rails
	if rails == 0 {
		rails = mfncDefaultRails
	}
	if rails < mfncMinRails || rails > mfncMaxRails {
		return mfncNormalizedOpts{}, fmt.Errorf("gen mesh fence: rails must be in [%d, %d], got %d", mfncMinRails, mfncMaxRails, rails)
	}

	rawColor := strings.TrimSpace(opts.Color)
	if rawColor == "" {
		rawColor = mfncDefaultColor
	}
	panelColor, err := mfncParseHexRGBLinear(rawColor)
	if err != nil {
		return mfncNormalizedOpts{}, diag.Usagef("-panel-color: %v", err)
	}

	rawPostColor := strings.TrimSpace(opts.PostColor)
	if rawPostColor == "" {
		rawPostColor = mfncDefaultPostColor
	}
	postColor, err := mfncParseHexRGBLinear(rawPostColor)
	if err != nil {
		return mfncNormalizedOpts{}, diag.Usagef("-post-color: %v", err)
	}

	return mfncNormalizedOpts{
		style:     style,
		length:    opts.Length,
		height:    opts.Height,
		segments:  opts.Segments,
		pickets:   opts.Pickets,
		rails:     rails,
		color:     panelColor,
		postColor: postColor,
	}, nil
}

// BuildMeshFence constructs a deterministic modular fence, railing, wall, or barrier scene model.
func BuildMeshFence(opts MeshFenceOptions) (*scenemodel.Built, MeshFenceReport, error) {
	cfg, err := mfncNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFenceReport{}, err
	}

	panelMesh := &mfncBuilder{}
	postMesh := &mfncBuilder{}

	switch cfg.style {
	case "picket":
		mfncBuildPicket(cfg, panelMesh, postMesh)
	case "iron":
		mfncBuildIron(cfg, panelMesh, postMesh)
	case "rail":
		mfncBuildRail(cfg, panelMesh, postMesh)
	case "stone":
		mfncBuildStone(cfg, panelMesh, postMesh)
	case "barrier":
		mfncBuildBarrier(cfg, panelMesh, postMesh)
	}

	panelRough, panelMetal, postRough, postMetal := mfncStyleMaterials(cfg.style)

	parts := make([]scenemodel.Part, 0, 2)
	allBoundsInit := false
	var bMin, bMax [3]float64
	totalVerts := 0
	totalTris := 0

	addPart := func(b *mfncBuilder, name string, col [3]float64, rough, metal float32) {
		if len(b.positions) == 0 || len(b.indices) == 0 {
			return
		}
		pMin, pMax := mfncComputeBounds(b.positions)
		if !allBoundsInit {
			bMin, bMax = pMin, pMax
			allBoundsInit = true
		} else {
			for i := 0; i < 3; i++ {
				if pMin[i] < bMin[i] {
					bMin[i] = pMin[i]
				}
				if pMax[i] > bMax[i] {
					bMax[i] = pMax[i]
				}
			}
		}

		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   b.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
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
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(b.indices) / 3
	}

	addPart(panelMesh, "fence_panel", cfg.color, panelRough, panelMetal)
	addPart(postMesh, "fence_post", cfg.postColor, postRough, postMetal)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fence_" + cfg.style)
	if err := root.AddChild(node); err != nil {
		return nil, MeshFenceReport{}, fmt.Errorf("gen mesh fence: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fence_" + cfg.style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fence_" + cfg.style,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalLen := cfg.length * float64(cfg.segments)
	rep := MeshFenceReport{
		Style:       cfg.style,
		Length:      cfg.length,
		TotalLength: totalLen,
		Height:      cfg.height,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mfncCleanVec3(bMin),
		BoundsMax:   mfncCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFenceGLB generates a modular fence mesh and writes it atomically to outPath.
func WriteMeshFenceGLB(outPath string, opts MeshFenceOptions) (MeshFenceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFenceReport{}, errors.New("gen mesh fence: output path is required")
	}

	built, rep, err := BuildMeshFence(opts)
	if err != nil {
		return MeshFenceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFenceReport{}, fmt.Errorf("gen mesh fence: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFenceReport{}, fmt.Errorf("gen mesh fence: mkdir: %w", err)
	}
	if err := mfncWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFenceReport{}, fmt.Errorf("gen mesh fence: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfncStyleMaterials(style string) (panelRough, panelMetal, postRough, postMetal float32) {
	switch style {
	case "iron":
		return 0.35, 0.85, 0.32, 0.88
	case "stone":
		return 0.88, 0.0, 0.84, 0.0
	case "barrier":
		return 0.85, 0.0, 0.45, 0.05
	default: // picket, rail
		return 0.80, 0.0, 0.78, 0.0
	}
}

// mfncPostRanges returns the [x0, x1] X intervals for each of the Segments+1 posts
// so that outer posts sit flush with [-totalLen/2, +totalLen/2] and interior posts are centered on bay joints.
func mfncPostRanges(totalLen, segLen, postW float64, segments int) [][2]float64 {
	xStart := -totalLen * 0.5
	xEnd := totalLen * 0.5
	out := make([][2]float64, segments+1)
	for i := 0; i <= segments; i++ {
		switch {
		case i == 0:
			out[i] = [2]float64{xStart, xStart + postW}
		case i == segments:
			out[i] = [2]float64{xEnd - postW, xEnd}
		default:
			cx := xStart + float64(i)*segLen
			out[i] = [2]float64{cx - postW*0.5, cx + postW*0.5}
		}
	}
	return out
}

func mfncBuildPicket(cfg mfncNormalizedOpts, panel, post *mfncBuilder) {
	totalLen := cfg.length * float64(cfg.segments)
	h := cfg.height
	postW := mfncClamp(cfg.length*0.045, 0.05, math.Min(0.14, cfg.length*0.2))
	postD := postW
	capH := mfncClamp(h*0.04, 0.02, 0.06)
	shaftH := h - capH

	posts := mfncPostRanges(totalLen, cfg.length, postW, cfg.segments)
	for _, pr := range posts {
		// Main post shaft grounded at Y = 0.
		post.AddBox(pr[0], 0, -postD*0.5, pr[1], shaftH, postD*0.5)
		// Slightly deeper cap along Z, keeping exact X flush with post so outer bounds stay exact.
		capOverZ := postD * 0.12
		post.AddBox(pr[0], shaftH, -postD*0.5-capOverZ, pr[1], h, postD*0.5+capOverZ)
	}

	railH := mfncClamp(h*0.06, 0.03, 0.09)
	railD := postD * 0.42
	railYLow := h * 0.22
	railYHigh := h * 0.72

	picketBaseY := h * 0.04
	picketShoulderY := h * 0.84
	picketD := mfncClamp(postD*0.22, 0.014, 0.032)

	for s := 0; s < cfg.segments; s++ {
		spanX0 := posts[s][1]
		spanX1 := posts[s+1][0]
		spanW := spanX1 - spanX0
		if spanW <= 1e-5 {
			continue
		}

		// Lower and upper horizontal rails.
		panel.AddBox(spanX0, railYLow-railH*0.5, -railD*0.5, spanX1, railYLow+railH*0.5, railD*0.5)
		panel.AddBox(spanX0, railYHigh-railH*0.5, -railD*0.5, spanX1, railYHigh+railH*0.5, railD*0.5)

		// Pointed vertical wooden pickets evenly distributed across the bay.
		pitch := spanW / float64(cfg.pickets)
		picketW := pitch * 0.68
		picketZ0 := railD * 0.5
		picketZ1 := picketZ0 + picketD
		for i := 0; i < cfg.pickets; i++ {
			cx := spanX0 + (float64(i)+0.5)*pitch
			panel.addGablePicket(cx, picketBaseY, picketShoulderY, h, picketW, picketZ0, picketZ1)
		}
	}
}

func mfncBuildIron(cfg mfncNormalizedOpts, panel, post *mfncBuilder) {
	totalLen := cfg.length * float64(cfg.segments)
	h := cfg.height
	postW := mfncClamp(cfg.length*0.05, 0.06, math.Min(0.16, cfg.length*0.2))
	postD := postW

	plinthH := h * 0.08
	collarY0 := h * 0.84
	collarY1 := h * 0.89
	finialBaseY := collarY1

	posts := mfncPostRanges(totalLen, cfg.length, postW, cfg.segments)
	for _, pr := range posts {
		cx := (pr[0] + pr[1]) * 0.5
		halfW := (pr[1] - pr[0]) * 0.5
		// Heavy square base plinth (flush X, slightly wider Z).
		post.AddBox(pr[0], 0, -postD*0.62, pr[1], plinthH, postD*0.62)
		// Main square iron post shaft.
		inset := halfW * 0.14
		post.AddBox(pr[0]+inset, plinthH, -postD*0.46, pr[1]-inset, collarY0, postD*0.46)
		// Upper decorative collar.
		post.AddBox(pr[0], collarY0, -postD*0.58, pr[1], collarY1, postD*0.58)
		// Gothic 4-sided pyramid finial cap reaching Y = Height.
		post.AddPyramid(cx, finialBaseY, h, halfW*0.82, postD*0.44)
	}

	barH := mfncClamp(h*0.032, 0.02, 0.05)
	barD := mfncClamp(postD*0.34, 0.02, 0.05)
	barYLow := h * 0.12
	barYMid := h * 0.72
	barYHigh := h * 0.80

	spearBaseY := h * 0.05
	spearShoulderY := h * 0.84
	spearTipY := h * 0.96

	for s := 0; s < cfg.segments; s++ {
		spanX0 := posts[s][1]
		spanX1 := posts[s+1][0]
		spanW := spanX1 - spanX0
		if spanW <= 1e-5 {
			continue
		}

		// Upper and lower horizontal wrought-iron bars.
		panel.AddBox(spanX0, barYLow-barH*0.5, -barD*0.5, spanX1, barYLow+barH*0.5, barD*0.5)
		panel.AddBox(spanX0, barYMid-barH*0.45, -barD*0.45, spanX1, barYMid+barH*0.45, barD*0.45)
		panel.AddBox(spanX0, barYHigh-barH*0.5, -barD*0.5, spanX1, barYHigh+barH*0.5, barD*0.5)

		// Vertical gothic spear-tip pickets.
		pitch := spanW / float64(cfg.pickets)
		rodW := mfncClamp(pitch*0.18, 0.012, math.Min(0.03, pitch*0.45))
		headHalfW := math.Min(rodW*1.15, pitch*0.32)
		headHalfD := rodW * 0.9
		for i := 0; i < cfg.pickets; i++ {
			cx := spanX0 + (float64(i)+0.5)*pitch
			panel.AddBox(cx-rodW*0.5, spearBaseY, -rodW*0.5, cx+rodW*0.5, spearShoulderY, rodW*0.5)
			panel.AddPyramid(cx, spearShoulderY, spearTipY, headHalfW, headHalfD)
		}
	}
}

func mfncBuildRail(cfg mfncNormalizedOpts, panel, post *mfncBuilder) {
	totalLen := cfg.length * float64(cfg.segments)
	h := cfg.height
	postW := mfncClamp(cfg.length*0.055, 0.08, math.Min(0.18, cfg.length*0.22))
	postD := postW
	capH := mfncClamp(h*0.05, 0.025, 0.07)
	shaftH := h - capH

	posts := mfncPostRanges(totalLen, cfg.length, postW, cfg.segments)
	for _, pr := range posts {
		cx := (pr[0] + pr[1]) * 0.5
		halfW := (pr[1] - pr[0]) * 0.5
		post.AddBox(pr[0], 0, -postD*0.5, pr[1], shaftH, postD*0.5)
		// Beveled frustum top cap reaching Y = Height.
		post.AddFrustumY(cx, shaftH, h, halfW, postD*0.5, halfW*0.72, postD*0.36)
	}

	railH := mfncClamp(h*0.095, 0.055, 0.14)
	railD := postD * 0.52
	yMin := h * 0.26
	yMax := h * 0.82

	for s := 0; s < cfg.segments; s++ {
		spanX0 := posts[s][1]
		spanX1 := posts[s+1][0]
		if spanX1-spanX0 <= 1e-5 {
			continue
		}
		for r := 0; r < cfg.rails; r++ {
			var cy float64
			if cfg.rails == 1 {
				cy = (yMin + yMax) * 0.5
			} else {
				t := float64(r) / float64(cfg.rails-1)
				cy = yMin + t*(yMax-yMin)
			}
			panel.AddBox(spanX0, cy-railH*0.5, -railD*0.5, spanX1, cy+railH*0.5, railD*0.5)
		}
	}
}

func mfncBuildStone(cfg mfncNormalizedOpts, panel, post *mfncBuilder) {
	totalLen := cfg.length * float64(cfg.segments)
	h := cfg.height
	xStart := -totalLen * 0.5

	wallHalfZ := mfncClamp(h*0.18, 0.12, 0.30)
	plinthHalfZ := wallHalfZ * 1.28
	plinthH := h * 0.18
	coreTopY := h * 0.80
	copingTopY := h * 0.89
	capHalfZBot := wallHalfZ * 1.18
	capHalfZTop := wallHalfZ * 1.04

	// Beveled coping profile in (Y, Z).
	copingProfile := [][2]float64{
		{coreTopY, -capHalfZBot},
		{coreTopY, capHalfZBot},
		{copingTopY, capHalfZTop},
		{copingTopY, -capHalfZTop},
	}

	// Merlon crenellation profile in (Y, Z) reaching exact Y = Height.
	merlonHalfZBot := wallHalfZ * 1.02
	merlonHalfZTop := wallHalfZ * 0.88
	merlonProfile := [][2]float64{
		{copingTopY, -merlonHalfZBot},
		{copingTopY, merlonHalfZBot},
		{h, merlonHalfZTop},
		{h, -merlonHalfZTop},
	}

	pilasterW := mfncClamp(cfg.length*0.06, 0.08, math.Min(0.22, cfg.length*0.2))
	pilasterHalfZ := wallHalfZ * 1.12
	posts := mfncPostRanges(totalLen, cfg.length, pilasterW, cfg.segments)

	// Corner and bay-joint pilasters in post material.
	for _, pr := range posts {
		post.AddBox(pr[0], plinthH, -pilasterHalfZ, pr[1], coreTopY, pilasterHalfZ)
	}

	const merlonsPerBay = 3
	for s := 0; s < cfg.segments; s++ {
		bx0 := xStart + float64(s)*cfg.length
		bx1 := bx0 + cfg.length

		// Wide grounded stone plinth.
		post.AddBox(bx0, 0, -plinthHalfZ, bx1, plinthH, plinthHalfZ)

		// Main stone masonry wall core.
		panel.AddBox(bx0, plinthH, -wallHalfZ, bx1, coreTopY, wallHalfZ)

		// Continuous beveled capstone coping.
		post.AddPrismX(bx0, bx1, copingProfile)

		// Crenellated beveled cap merlons along the top of the bay.
		// Layout: M - gap - M - gap - M, flush at bay ends so multi-bay boundaries align cleanly.
		gapW := cfg.length * 0.11
		merlonW := (cfg.length - float64(merlonsPerBay-1)*gapW) / float64(merlonsPerBay)
		for m := 0; m < merlonsPerBay; m++ {
			mx0 := bx0 + float64(m)*(merlonW+gapW)
			mx1 := mx0 + merlonW
			if m == merlonsPerBay-1 {
				mx1 = bx1
			}
			post.AddPrismX(mx0, mx1, merlonProfile)
		}
	}
}

func mfncBuildBarrier(cfg mfncNormalizedOpts, panel, post *mfncBuilder) {
	totalLen := cfg.length * float64(cfg.segments)
	h := cfg.height
	xStart := -totalLen * 0.5

	baseHalfZ := mfncClamp(h*0.36, 0.22, 0.50)
	midHalfZ := baseHalfZ * 0.58
	topHalfZ := baseHalfZ * 0.34
	chamferHalfZ := baseHalfZ * 0.26

	yToe := h * 0.16
	yMid := h * 0.38
	yChamfer := h * 0.94

	// Classic concrete / sci-fi Jersey barrier cross-section in (Y, Z).
	profile := [][2]float64{
		{0, -baseHalfZ},
		{0, baseHalfZ},
		{yToe, baseHalfZ},
		{yMid, midHalfZ},
		{yChamfer, topHalfZ},
		{h, chamferHalfZ},
		{h, -chamferHalfZ},
		{yChamfer, -topHalfZ},
		{yMid, -midHalfZ},
		{yToe, -baseHalfZ},
	}

	// Interpolate Z along the upper sloped face [yMid, yChamfer] for flush hazard stripe plates.
	stripeY0 := h * 0.62
	stripeY1 := h * 0.84
	t0 := (stripeY0 - yMid) / (yChamfer - yMid)
	t1 := (stripeY1 - yMid) / (yChamfer - yMid)
	zSurf0 := midHalfZ + t0*(topHalfZ-midHalfZ)
	zSurf1 := midHalfZ + t1*(topHalfZ-midHalfZ)
	stripeThick := mfncClamp(baseHalfZ*0.05, 0.008, 0.02)

	posStripeProfile := [][2]float64{
		{stripeY0, zSurf0},
		{stripeY0, zSurf0 + stripeThick},
		{stripeY1, zSurf1 + stripeThick},
		{stripeY1, zSurf1},
	}
	negStripeProfile := [][2]float64{
		{stripeY0, -(zSurf0 + stripeThick)},
		{stripeY0, -zSurf0},
		{stripeY1, -zSurf1},
		{stripeY1, -(zSurf1 + stripeThick)},
	}

	const stripesPerBay = 4
	bumperW := mfncClamp(cfg.length*0.04, 0.05, math.Min(0.14, cfg.length*0.12))

	for s := 0; s < cfg.segments; s++ {
		bx0 := xStart + float64(s)*cfg.length
		bx1 := bx0 + cfg.length

		// Slight expansion-joint inset on interior bay seams while keeping outer X flush.
		insetL := 0.0
		insetR := 0.0
		if s > 0 {
			insetL = math.Min(0.015, cfg.length*0.01)
		}
		if s < cfg.segments-1 {
			insetR = math.Min(0.015, cfg.length*0.01)
		}
		panel.AddPrismX(bx0+insetL, bx1-insetR, profile)

		// Lower bumper / interlocking end plates (material: fence_post) flush with bay bounds.
		post.AddBox(bx0, 0, -baseHalfZ*1.02, bx0+bumperW, yToe*1.05, baseHalfZ*1.02)
		post.AddBox(bx1-bumperW, 0, -baseHalfZ*1.02, bx1, yToe*1.05, baseHalfZ*1.02)

		// Segmented hazard stripe trim panels on both sides of the upper face.
		marginX := bumperW * 1.4
		availW := (bx1 - bx0) - 2*marginX
		if availW > 0.05 {
			step := availW / float64(stripesPerBay)
			sw := step * 0.58
			for i := 0; i < stripesPerBay; i++ {
				sx0 := bx0 + marginX + float64(i)*step + (step-sw)*0.5
				sx1 := sx0 + sw
				post.AddPrismX(sx0, sx1, posStripeProfile)
				post.AddPrismX(sx0, sx1, negStripeProfile)
			}
		}
	}
}

type mfncBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mfncBuilder) AddTri(p0, p1, p2 [3]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-12 {
		return
	}
	nx, ny, nz = nx/l, ny/l, nz/l

	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(b.positions))
	pts := [3][3]float64{p0, p1, p2}
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.normals = append(b.normals, n)
		u, v := mfncBoxUV(p, nx, ny, nz)
		b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mfncBuilder) addQuadOutward(p0, p1, p2, p3, refOut [3]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	if nx*refOut[0]+ny*refOut[1]+nz*refOut[2] < 0 {
		p1, p3 = p3, p1
	}
	b.AddTri(p0, p1, p2)
	b.AddTri(p0, p2, p3)
}

func (b *mfncBuilder) addTriOutward(p0, p1, p2, refOut [3]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	if nx*refOut[0]+ny*refOut[1]+nz*refOut[2] < 0 {
		p1, p2 = p2, p1
	}
	b.AddTri(p0, p1, p2)
}

func (b *mfncBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	// +Z face
	b.addQuadOutward([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z face
	b.addQuadOutward([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X face
	b.addQuadOutward([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X face
	b.addQuadOutward([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y face
	b.addQuadOutward([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y face
	b.addQuadOutward([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

// addGablePicket builds a pointed wooden picket with rectangular body [yBase, yShoulder]
// and triangular pointed gable top [yShoulder, yTip].
func (b *mfncBuilder) addGablePicket(cx, yBase, yShoulder, yTip, widthX, z0, z1 float64) {
	x0 := cx - widthX*0.5
	x1 := cx + widthX*0.5
	b.AddBox(x0, yBase, z0, x1, yShoulder, z1)

	// Pointed gable roof on top of the picket.
	fL := [3]float64{x0, yShoulder, z1}
	fR := [3]float64{x1, yShoulder, z1}
	fT := [3]float64{cx, yTip, z1}
	bL := [3]float64{x0, yShoulder, z0}
	bR := [3]float64{x1, yShoulder, z0}
	bT := [3]float64{cx, yTip, z0}

	// Front and back triangular faces.
	b.addTriOutward(fL, fR, fT, [3]float64{0, 0, 1})
	b.addTriOutward(bR, bL, bT, [3]float64{0, 0, -1})
	// Left and right sloped bevels.
	b.addQuadOutward(bL, fL, fT, bT, [3]float64{-1, 1, 0})
	b.addQuadOutward(fR, bR, bT, fT, [3]float64{1, 1, 0})
}

// addPyramid builds a closed 4-sided pyramid centered at (cx, 0) from yBase to yTip.
func (b *mfncBuilder) AddPyramid(cx, yBase, yTip, halfW, halfD float64) {
	p0 := [3]float64{cx - halfW, yBase, -halfD}
	p1 := [3]float64{cx + halfW, yBase, -halfD}
	p2 := [3]float64{cx + halfW, yBase, halfD}
	p3 := [3]float64{cx - halfW, yBase, halfD}
	apex := [3]float64{cx, yTip, 0}

	b.addTriOutward(p3, p2, apex, [3]float64{0, 1, 1})
	b.addTriOutward(p2, p1, apex, [3]float64{1, 1, 0})
	b.addTriOutward(p1, p0, apex, [3]float64{0, 1, -1})
	b.addTriOutward(p0, p3, apex, [3]float64{-1, 1, 0})
	b.addQuadOutward(p0, p1, p2, p3, [3]float64{0, -1, 0})
}

// addFrustumY builds a closed tapered rectangular frustum centered at (cx, 0) from y0 to y1.
func (b *mfncBuilder) AddFrustumY(cx, y0, y1, hw0, hd0, hw1, hd1 float64) {
	b0 := [3]float64{cx - hw0, y0, -hd0}
	b1 := [3]float64{cx + hw0, y0, -hd0}
	b2 := [3]float64{cx + hw0, y0, hd0}
	b3 := [3]float64{cx - hw0, y0, hd0}

	t0 := [3]float64{cx - hw1, y1, -hd1}
	t1 := [3]float64{cx + hw1, y1, -hd1}
	t2 := [3]float64{cx + hw1, y1, hd1}
	t3 := [3]float64{cx - hw1, y1, hd1}

	b.addQuadOutward(b3, b2, t2, t3, [3]float64{0, 0.2, 1})
	b.addQuadOutward(b2, b1, t1, t2, [3]float64{1, 0.2, 0})
	b.addQuadOutward(b1, b0, t0, t1, [3]float64{0, 0.2, -1})
	b.addQuadOutward(b0, b3, t3, t0, [3]float64{-1, 0.2, 0})
	b.addQuadOutward(t3, t2, t1, t0, [3]float64{0, 1, 0})
	b.addQuadOutward(b0, b1, b2, b3, [3]float64{0, -1, 0})
}

// addPrismX extrudes a convex 2D (Y, Z) polygon along X from x0 to x1 with outward normals and box UVs.
func (b *mfncBuilder) AddPrismX(x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || x1 <= x0+1e-9 {
		return
	}
	var cy, cz float64
	for _, pt := range profile {
		cy += pt[0]
		cz += pt[1]
	}
	cy /= float64(n)
	cz /= float64(n)

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		y0, z0 := profile[i][0], profile[i][1]
		y1, z1 := profile[j][0], profile[j][1]
		my := (y0+y1)*0.5 - cy
		mz := (z0+z1)*0.5 - cz
		// Outward perpendicular in (Y, Z) pointing away from centroid.
		dy, dz := y1-y0, z1-z0
		outY, outZ := dz, -dy
		if outY*my+outZ*mz < 0 {
			outY, outZ = -outY, -outZ
		}
		p0 := [3]float64{x0, y0, z0}
		p1 := [3]float64{x1, y0, z0}
		p2 := [3]float64{x1, y1, z1}
		p3 := [3]float64{x0, y1, z1}
		b.addQuadOutward(p0, p1, p2, p3, [3]float64{0, outY, outZ})
	}

	// End caps using centroid fan so any convex profile caps cleanly.
	cL := [3]float64{x0, cy, cz}
	cR := [3]float64{x1, cy, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		aL := [3]float64{x0, profile[i][0], profile[i][1]}
		bL := [3]float64{x0, profile[j][0], profile[j][1]}
		b.addTriOutward(cL, aL, bL, [3]float64{-1, 0, 0})

		aR := [3]float64{x1, profile[i][0], profile[i][1]}
		bR := [3]float64{x1, profile[j][0], profile[j][1]}
		b.addTriOutward(cR, aR, bR, [3]float64{1, 0, 0})
	}
}

// mfncBoxUV computes world-space box-projected UVs based on dominant normal axis.
func mfncBoxUV(p [3]float64, nx, ny, nz float64) (float64, float64) {
	ax, ay, az := math.Abs(nx), math.Abs(ny), math.Abs(nz)
	switch {
	case ax >= ay && ax >= az:
		return p[2], p[1]
	case ay >= ax && ay >= az:
		return p[0], p[2]
	default:
		return p[0], p[1]
	}
}

func mfncComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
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

func mfncClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mfncCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfncCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfncCleanZero(v[0]), mfncCleanZero(v[1]), mfncCleanZero(v[2])}
}

func mfncIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfncParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfncSRGBToLinear(float64(r) / 255.0),
		mfncSRGBToLinear(float64(g) / 255.0),
		mfncSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfncSRGBToLinear(c float64) float64 {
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

func mfncWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfence-*.tmp")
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
