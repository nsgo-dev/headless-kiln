package meshk

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshkayakrackCommand = &clikit.Command{
	Name:    "meshkayakrack",
	Summary: "Generate procedural lakeside kayak and canoe storage rack GLBs with hulls, paddles, and life-vest hooks (lakeside, marina, canoe)",
	Define:  mkyrkDefine,
}

const (
	mkyrkDefaultStyle   = "lakeside"
	mkyrkDefaultWidth   = 2.4
	mkyrkDefaultDepth   = 1.1
	mkyrkDefaultHeight  = 2.1
	mkyrkDefaultTiers   = 3
	mkyrkDefaultPaddles = true
	mkyrkDefaultSeed    = int64(1)
)

type mkyrkOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Tiers   int
	Paddles bool
	Seed    int64
}

type mkyrkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Paddles   bool       `json:"paddles"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mkyrkResult struct {
	clikit.Result
	mkyrkReport
}

func mkyrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		paddles bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mkyrkDefaultStyle, "kayak rack `style`: lakeside, marina, or canoe")
	fs.Float64Var(&width, "width", mkyrkDefaultWidth, "overall rack `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mkyrkDefaultDepth, "overall rack `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mkyrkDefaultHeight, "overall rack `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", mkyrkDefaultTiers, "number of vertical storage `tiers` (1..4)")
	fs.BoolVar(&paddles, "paddles", mkyrkDefaultPaddles, "include leaning kayak or canoe paddles")
	fs.Int64Var(&seed, "seed", mkyrkDefaultSeed, "deterministic PRNG `seed` for hull palette and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kayakrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kayakrack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "lakeside", "marina", "canoe":
		default:
			return clikit.Usagef("-style must be lakeside, marina, or canoe, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if tiers < 1 || tiers > 4 {
			return clikit.Usagef("-tiers must be in [1, 4], got %d", tiers)
		}

		opts := mkyrkOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Tiers:   tiers,
			Paddles: paddles,
			Seed:    seed,
		}

		rep, err := mkyrkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mkyrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshkayakrack"},
			mkyrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, tiers=%d, paddles=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Paddles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mkyrkNormalizedOpts struct {
	style   string
	width   float64
	depth   float64
	height  float64
	tiers   int
	paddles bool
	seed    int64
}

func mkyrkNormalizeOptions(opts mkyrkOptions) (mkyrkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mkyrkDefaultStyle
	}
	switch style {
	case "lakeside", "marina", "canoe":
	default:
		return mkyrkNormalizedOpts{}, fmt.Errorf("gen mesh kayakrack: unsupported style %q", opts.Style)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return mkyrkNormalizedOpts{}, fmt.Errorf("gen mesh kayakrack: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return mkyrkNormalizedOpts{}, fmt.Errorf("gen mesh kayakrack: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return mkyrkNormalizedOpts{}, fmt.Errorf("gen mesh kayakrack: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Tiers < 1 || opts.Tiers > 4 {
		return mkyrkNormalizedOpts{}, fmt.Errorf("gen mesh kayakrack: tiers must be in [1, 4], got %d", opts.Tiers)
	}

	return mkyrkNormalizedOpts{
		style:   style,
		width:   opts.Width,
		depth:   opts.Depth,
		height:  opts.Height,
		tiers:   opts.Tiers,
		paddles: opts.Paddles,
		seed:    opts.Seed,
	}, nil
}

type mkyrkMaterials struct {
	timber  *mkyrkSubmesh
	metal   *mkyrkSubmesh
	hullA   *mkyrkSubmesh
	hullB   *mkyrkSubmesh
	hullC   *mkyrkSubmesh
	padding *mkyrkSubmesh
	paddle  *mkyrkSubmesh
	vest    *mkyrkSubmesh
	roof    *mkyrkSubmesh
}

func mkyrkBuild(opts mkyrkOptions) (*scenemodel.Built, mkyrkReport, error) {
	cfg, err := mkyrkNormalizeOptions(opts)
	if err != nil {
		return nil, mkyrkReport{}, err
	}

	mats := &mkyrkMaterials{
		timber:  &mkyrkSubmesh{},
		metal:   &mkyrkSubmesh{},
		hullA:   &mkyrkSubmesh{},
		hullB:   &mkyrkSubmesh{},
		hullC:   &mkyrkSubmesh{},
		padding: &mkyrkSubmesh{},
		paddle:  &mkyrkSubmesh{},
		vest:    &mkyrkSubmesh{},
		roof:    &mkyrkSubmesh{},
	}
	rng := mkyrkNewRNG(cfg.seed)

	switch cfg.style {
	case "lakeside":
		mkyrkBuildLakeside(cfg, rng, mats)
	case "marina":
		mkyrkBuildMarina(cfg, rng, mats)
	case "canoe":
		mkyrkBuildCanoe(cfg, rng, mats)
	}

	allSubs := []*mkyrkSubmesh{
		mats.timber,
		mats.metal,
		mats.hullA,
		mats.hullB,
		mats.hullC,
		mats.padding,
		mats.paddle,
		mats.vest,
		mats.roof,
	}

	// Ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	// Select PBR material palette per style.
	timberColor := [3]float64{0.34, 0.22, 0.13} // weathered cedar timber
	timberRough, timberMetal := float32(0.82), float32(0.02)
	metalColor := [3]float64{0.58, 0.61, 0.64} // galvanized steel
	metalRough, metalMetal := float32(0.36), float32(0.88)
	hullAColor := [3]float64{0.88, 0.66, 0.08} // sunlit touring yellow
	hullARough, hullAMetal := float32(0.24), float32(0.04)
	hullBColor := [3]float64{0.07, 0.44, 0.48} // lake teal
	hullBRough, hullBMetal := float32(0.26), float32(0.04)
	hullCColor := [3]float64{0.76, 0.22, 0.12} // sunset terracotta red
	hullCRough, hullCMetal := float32(0.25), float32(0.04)
	paddingColor := [3]float64{0.07, 0.075, 0.085} // black closed-cell foam & straps
	paddingRough, paddingMetal := float32(0.84), float32(0.02)
	paddleColor := [3]float64{0.92, 0.44, 0.08} // high-vis tangerine paddle blades
	paddleRough, paddleMetal := float32(0.30), float32(0.04)
	vestColor := [3]float64{0.86, 0.24, 0.08} // safety orange PFD life vests
	vestRough, vestMetal := float32(0.74), float32(0.02)
	roofColor := [3]float64{0.18, 0.14, 0.11} // weathered cedar-shake shingle roof
	roofRough, roofMetal := float32(0.88), float32(0.02)

	switch cfg.style {
	case "marina":
		timberColor = [3]float64{0.26, 0.21, 0.16} // pressure-treated dock plinth
		timberRough = 0.80
		metalColor = [3]float64{0.66, 0.69, 0.72} // bright galvanized dock tubing
		metalRough, metalMetal = 0.30, 0.92
		hullAColor = [3]float64{0.84, 0.16, 0.14}  // bright rental crimson
		hullBColor = [3]float64{0.09, 0.48, 0.78}  // marina cobalt blue
		hullCColor = [3]float64{0.82, 0.74, 0.09}  // high-vis citron yellow
		paddleColor = [3]float64{0.12, 0.68, 0.72} // cyan molded blades
		vestColor = [3]float64{0.94, 0.34, 0.06}   // vivid rescue orange
	case "canoe":
		timberColor = [3]float64{0.28, 0.17, 0.09} // rustic log-cabin pine/cedar
		timberRough = 0.78
		metalColor = [3]float64{0.18, 0.19, 0.21} // dark forged bracket steel
		metalRough, metalMetal = 0.48, 0.84
		hullAColor = [3]float64{0.48, 0.24, 0.09} // varnished cedar-strip canoe
		hullARough = 0.20
		hullBColor = [3]float64{0.11, 0.26, 0.16} // heritage forest-green canvas
		hullBRough = 0.34
		hullCColor = [3]float64{0.62, 0.54, 0.36} // birchbark cream canvas
		hullCRough = 0.40
		paddleColor = [3]float64{0.54, 0.36, 0.18} // varnished ash wood paddle
		paddleRough = 0.32
		vestColor = [3]float64{0.78, 0.20, 0.10} // camp red-orange PFD
		roofColor = [3]float64{0.20, 0.15, 0.12} // rustic weathered timber shingles
	}

	type matSpec struct {
		name  string
		mesh  *mkyrkSubmesh
		color [3]float64
		rough float32
		metal float32
	}

	specs := []matSpec{
		{name: "kayakrack_timber", mesh: mats.timber, color: timberColor, rough: timberRough, metal: timberMetal},
		{name: "kayakrack_metal", mesh: mats.metal, color: metalColor, rough: metalRough, metal: metalMetal},
		{name: "kayakrack_hull_primary", mesh: mats.hullA, color: hullAColor, rough: hullARough, metal: hullAMetal},
		{name: "kayakrack_hull_secondary", mesh: mats.hullB, color: hullBColor, rough: hullBRough, metal: hullBMetal},
		{name: "kayakrack_hull_tertiary", mesh: mats.hullC, color: hullCColor, rough: hullCRough, metal: hullCMetal},
		{name: "kayakrack_padding", mesh: mats.padding, color: paddingColor, rough: paddingRough, metal: paddingMetal},
		{name: "kayakrack_paddle", mesh: mats.paddle, color: paddleColor, rough: paddleRough, metal: paddleMetal},
		{name: "kayakrack_vest", mesh: mats.vest, color: vestColor, rough: vestRough, metal: vestMetal},
		{name: "kayakrack_roof", mesh: mats.roof, color: roofColor, rough: roofRough, metal: roofMetal},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.name,
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kayakrack")
	if err := root.AddChild(node); err != nil {
		return nil, mkyrkReport{}, fmt.Errorf("gen mesh kayakrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"kayakrack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kayakrack",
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

	rep := mkyrkReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Tiers:     cfg.tiers,
		Paddles:   cfg.paddles,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mkyrkCleanVec3(bMin),
		BoundsMax: mkyrkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mkyrkWriteGLB(outPath string, opts mkyrkOptions) (mkyrkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mkyrkReport{}, errors.New("gen mesh kayakrack: output path is required")
	}

	built, rep, err := mkyrkBuild(opts)
	if err != nil {
		return mkyrkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mkyrkReport{}, fmt.Errorf("gen mesh kayakrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mkyrkReport{}, fmt.Errorf("gen mesh kayakrack: mkdir: %w", err)
	}
	if err := mkyrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mkyrkReport{}, fmt.Errorf("gen mesh kayakrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Lakeside — Classic summer-camp weathered cedar A-frame kayak rack
// -----------------------------------------------------------------------------

func mkyrkBuildLakeside(cfg mkyrkNormalizedOpts, rng *mkyrkRNG, mats *mkyrkMaterials) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	postT := math.Max(0.065, math.Min(0.10, W*0.035))
	spanX := W * 0.58
	halfSpan := spanX * 0.5
	halfD := D * 0.5
	sillH := postT * 0.9

	// Two A-frame timber end stands at x = -halfSpan and x = +halfSpan.
	for _, side := range []float64{-1.0, 1.0} {
		x := side * halfSpan

		// Ground sill beam resting on galvanized dock anchor plates.
		mkyrkAddBox(mats.timber, mkyrkV(x, sillH*0.5+0.012, 0), mkyrkV(postT*1.15, sillH, D))
		for _, zEnd := range []float64{-halfD + 0.08, halfD - 0.08} {
			mkyrkAddBox(mats.metal, mkyrkV(x, 0.006, zEnd), mkyrkV(postT*1.8, 0.012, 0.14))
			// Anchor bolts on baseplate.
			for _, bx := range []float64{-postT * 0.65, postT * 0.65} {
				mkyrkAddCylinder(mats.metal, mkyrkV(x+bx, 0.012, zEnd), mkyrkV(x+bx, 0.028, zEnd), 0.010, 0.010, 6, true)
			}
		}

		// Front and rear angled A-frame legs converging to apex at y = H - postT*0.4.
		apexY := H - postT*0.45
		footFront := mkyrkV(x, sillH+0.012, halfD-postT*0.7)
		footBack := mkyrkV(x, sillH+0.012, -halfD+postT*0.7)
		apexFront := mkyrkV(x, apexY, postT*0.42)
		apexBack := mkyrkV(x, apexY, -postT*0.42)

		mkyrkAddBeam(mats.timber, footFront, apexFront, postT, postT*1.05)
		mkyrkAddBeam(mats.timber, footBack, apexBack, postT, postT*1.05)

		// Ridge cap block & steel apex gusset plate.
		mkyrkAddBox(mats.timber, mkyrkV(x, apexY+postT*0.25, 0), mkyrkV(postT*1.2, postT*0.75, postT*2.1))
		mkyrkAddBox(mats.metal, mkyrkV(x+side*postT*0.56, apexY-postT*0.15, 0), mkyrkV(0.012, postT*1.4, postT*1.8))

		// Horizontal collar tie at mid-height.
		midY := H * 0.52
		zHalfMid := mkyrkLerp(halfD-postT*0.7, postT*0.42, (midY-sillH)/(apexY-sillH))
		mkyrkAddBox(mats.timber, mkyrkV(x, midY, 0), mkyrkV(postT*0.85, postT*0.85, zHalfMid*2.0))

		// Metal L-brackets at sill joints.
		mkyrkAddBox(mats.metal, mkyrkV(x, sillH+0.055, halfD-postT*1.3), mkyrkV(postT*1.25, 0.08, 0.016))
		mkyrkAddBox(mats.metal, mkyrkV(x, sillH+0.055, -halfD+postT*1.3), mkyrkV(postT*1.25, 0.08, 0.016))
	}

	// Longitudinal cedar stringers connecting the two A-frames.
	mkyrkAddBox(mats.timber, mkyrkV(0, sillH*0.5+0.012, -halfD+postT*0.9), mkyrkV(spanX-postT, sillH*0.9, postT))
	mkyrkAddBox(mats.timber, mkyrkV(0, sillH*0.5+0.012, halfD-postT*0.9), mkyrkV(spanX-postT, sillH*0.9, postT))
	mkyrkAddBox(mats.timber, mkyrkV(0, H-postT*0.65, 0), mkyrkV(spanX+postT*1.4, postT*0.9, postT*0.9))

	// Diagonal X-brace on the rear face for lateral dock stability.
	mkyrkAddBeam(mats.timber,
		mkyrkV(-halfSpan, sillH+0.08, -halfD+postT*0.75),
		mkyrkV(halfSpan, H*0.62, -halfD*0.42),
		postT*0.55, postT*0.55)
	mkyrkAddBeam(mats.timber,
		mkyrkV(halfSpan, sillH+0.08, -halfD+postT*0.75),
		mkyrkV(-halfSpan, H*0.62, -halfD*0.42),
		postT*0.55, postT*0.55)

	// Storage tiers: angled cantilevered cradle arms + foam padding + touring kayaks.
	hullPool := []*mkyrkSubmesh{mats.hullA, mats.hullB, mats.hullC}
	colorOffset := rng.Intn(3)

	tierBaseY := sillH + 0.24
	tierTopY := H - 0.34
	armLen := D * 0.56
	boatLen := W * 1.18
	boatBeam := math.Min(D*0.54, 0.62)
	boatDepth := math.Min(0.28, (H-0.45)/float64(cfg.tiers)*0.56)

	for t := 0; t < cfg.tiers; t++ {
		frac := 0.5
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		ty := mkyrkLerp(tierBaseY, tierTopY, frac)
		// Compute Z position on the front A-frame leg at height ty.
		legFrac := mkyrkClamp((ty-sillH)/(H-postT*0.45-sillH), 0, 1)
		legZ := mkyrkLerp(halfD-postT*0.7, postT*0.42, legFrac)

		armRootZ := legZ - postT*0.2
		armTipZ := armRootZ + armLen
		armTipY := ty + armLen*0.14

		for _, side := range []float64{-1.0, 1.0} {
			x := side * halfSpan
			// Timber cradle arm projecting forward with gentle upward cradle pitch.
			p0 := mkyrkV(x, ty, armRootZ)
			p1 := mkyrkV(x, armTipY, armTipZ)
			mkyrkAddBeam(mats.timber, p0, p1, postT*0.75, postT*0.85)

			// Diagonal under-brace from A-frame leg to cradle arm.
			braceStart := mkyrkV(x, ty-0.16, legZ+0.04)
			braceEnd := mkyrkV(x, mkyrkLerp(ty, armTipY, 0.55), mkyrkLerp(armRootZ, armTipZ, 0.55))
			mkyrkAddBeam(mats.timber, braceStart, braceEnd, postT*0.55, postT*0.55)

			// Upturned timber end-stop peg at tip of cradle arm.
			mkyrkAddBeam(mats.timber, p1, mkyrkV(x, armTipY+0.09, armTipZ+0.02), postT*0.55, postT*0.55)

			// Black closed-cell foam pad sleeve wrapped over the cradle arm.
			padStart := mkyrkLerpV(p0, p1, 0.14)
			padEnd := mkyrkLerpV(p0, p1, 0.90)
			padStart.Y += postT * 0.42
			padEnd.Y += postT * 0.42
			mkyrkAddCylinder(mats.padding, padStart, padEnd, postT*0.46, postT*0.46, 10, true)
		}

		// Place touring kayak resting in the padded cradle.
		hullSub := hullPool[(t+colorOffset)%len(hullPool)]
		kayakCenterZ := mkyrkLerp(armRootZ, armTipZ, 0.52)
		kayakBaseY := mkyrkLerp(ty, armTipY, 0.52) + postT*0.82
		jitterX := (rng.Float64() - 0.5) * 0.06
		rollRad := -0.32 + (rng.Float64()-0.5)*0.06 // tilted slightly toward dock viewer

		mkyrkAddTouringKayak(
			hullSub, mats.padding, mats.metal,
			mkyrkV(jitterX, kayakBaseY+boatDepth*0.44, kayakCenterZ),
			boatLen, boatBeam, boatDepth, rollRad,
		)

		// Nylon tie-down straps looping over the kayak at both cradle stations.
		for _, side := range []float64{-1.0, 1.0} {
			sx := side * (halfSpan + postT*0.42)
			mkyrkAddTieDownStrap(
				mats.padding, mats.metal,
				mkyrkV(sx, kayakBaseY+boatDepth*0.44, kayakCenterZ),
				boatBeam*0.52, boatDepth*0.52, rollRad,
			)
		}
	}

	// Side life-vest hook rail on +X A-frame.
	hookX := halfSpan + postT*0.65
	hookBarY := H * 0.68
	mkyrkAddBox(mats.timber, mkyrkV(hookX+0.02, hookBarY, 0), mkyrkV(0.032, 0.075, D*0.54))
	for idx, hz := range []float64{-D * 0.16, D * 0.14} {
		mkyrkAddHook(mats.metal, mkyrkV(hookX+0.04, hookBarY-0.01, hz), mkyrkV(1, 0, 0))
		mkyrkAddLifeVest(mats.vest, mats.padding, mkyrkV(hookX+0.085, hookBarY-0.28, hz), 0.36, 0.44, 0.11, rng.Float64()*0.08-0.04+float64(idx)*0.02)
	}

	// Optional leaning double-bladed paddles on -X side.
	if cfg.paddles {
		paddleLen := math.Max(1.85, math.Min(2.35, H*1.04))
		mkyrkAddDoublePaddle(
			mats.metal, mats.paddle, mats.padding,
			mkyrkV(-halfSpan-0.34, 0.02, halfD*0.36),
			mkyrkV(-halfSpan-0.06, paddleLen*0.92, halfD*0.12),
			0.016, 0.14, 0.44, 0.25,
		)
		mkyrkAddDoublePaddle(
			mats.metal, mats.paddle, mats.padding,
			mkyrkV(-halfSpan-0.42, 0.02, -halfD*0.18),
			mkyrkV(-halfSpan-0.08, paddleLen*0.88, -halfD*0.02),
			0.016, 0.135, 0.42, -0.35,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Marina — Modern galvanized steel cantilevered dockside rental rack
// -----------------------------------------------------------------------------

func mkyrkBuildMarina(cfg mkyrkNormalizedOpts, rng *mkyrkRNG, mats *mkyrkMaterials) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	tubeR := math.Max(0.028, math.Min(0.045, W*0.016))
	spanX := W * 0.60
	halfSpan := spanX * 0.5
	halfD := D * 0.5

	// Pressure-treated timber dock plinth rails under the steel baseplates.
	mkyrkAddBox(mats.timber, mkyrkV(0, 0.022, -halfD*0.58), mkyrkV(W*0.78, 0.044, 0.14))
	mkyrkAddBox(mats.timber, mkyrkV(0, 0.022, halfD*0.58), mkyrkV(W*0.78, 0.044, 0.14))

	// Two heavy galvanized steel vertical columns with front/rear stabilizer feet.
	colZ := -halfD * 0.34
	for _, side := range []float64{-1.0, 1.0} {
		x := side * halfSpan

		// Ground steel stabilizer sled beam along Z.
		mkyrkAddBox(mats.metal, mkyrkV(x, 0.062, 0), mkyrkV(tubeR*2.2, 0.042, D*0.92))
		// Anchor plates & bolts at front and back of sled.
		for _, az := range []float64{-halfD * 0.42, halfD * 0.42} {
			mkyrkAddBox(mats.metal, mkyrkV(x, 0.048, az), mkyrkV(tubeR*4.4, 0.014, 0.16))
			for _, bx := range []float64{-tubeR * 1.5, tubeR * 1.5} {
				mkyrkAddCylinder(mats.metal, mkyrkV(x+bx, 0.055, az), mkyrkV(x+bx, 0.072, az), 0.009, 0.009, 6, true)
			}
		}

		// Main vertical square/tubular steel column.
		mkyrkAddCylinder(mats.metal, mkyrkV(x, 0.07, colZ), mkyrkV(x, H-0.02, colZ), tubeR*1.15, tubeR*1.15, 12, true)
		// Black rubber top end-cap on column.
		mkyrkAddCylinder(mats.padding, mkyrkV(x, H-0.02, colZ), mkyrkV(x, H+0.015, colZ), tubeR*1.22, tubeR*1.18, 12, true)

		// Rear angled stabilizer strut from column mid-height to rear foot.
		mkyrkAddCylinder(mats.metal, mkyrkV(x, 0.08, -halfD*0.44), mkyrkV(x, H*0.48, colZ), tubeR*0.65, tubeR*0.65, 10, true)
		// Front gusset strut from column base to front foot.
		mkyrkAddCylinder(mats.metal, mkyrkV(x, 0.08, halfD*0.36), mkyrkV(x, H*0.26, colZ), tubeR*0.68, tubeR*0.68, 10, true)
	}

	// Horizontal galvanized cross-tubes and diagonal rear tension rod.
	mkyrkAddCylinder(mats.metal, mkyrkV(-halfSpan, H*0.20, colZ), mkyrkV(halfSpan, H*0.20, colZ), tubeR*0.75, tubeR*0.75, 10, true)
	mkyrkAddCylinder(mats.metal, mkyrkV(-halfSpan, H*0.86, colZ), mkyrkV(halfSpan, H*0.86, colZ), tubeR*0.75, tubeR*0.75, 10, true)
	mkyrkAddCylinder(mats.metal, mkyrkV(-halfSpan, H*0.20, colZ-0.02), mkyrkV(halfSpan, H*0.86, colZ-0.02), tubeR*0.38, tubeR*0.38, 8, true)
	mkyrkAddCylinder(mats.metal, mkyrkV(halfSpan, H*0.20, colZ-0.02), mkyrkV(-halfSpan, H*0.86, colZ-0.02), tubeR*0.38, tubeR*0.38, 8, true)

	// Cantilevered foam-padded steel arms + vibrant rental kayaks.
	hullPool := []*mkyrkSubmesh{mats.hullA, mats.hullB, mats.hullC}
	colorOffset := rng.Intn(3)

	tierBaseY := 0.34
	tierTopY := H - 0.32
	armLen := D * 0.68
	boatLen := W * 1.16
	boatBeam := math.Min(D*0.54, 0.60)
	boatDepth := math.Min(0.26, (H-0.42)/float64(cfg.tiers)*0.54)

	for t := 0; t < cfg.tiers; t++ {
		frac := 0.5
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		ty := mkyrkLerp(tierBaseY, tierTopY, frac)
		armTipZ := colZ + armLen
		armTipY := ty + armLen*0.09

		for _, side := range []float64{-1.0, 1.0} {
			x := side * halfSpan
			p0 := mkyrkV(x, ty, colZ)
			p1 := mkyrkV(x, armTipY, armTipZ)

			// Mounting collar around column.
			mkyrkAddCylinder(mats.metal, mkyrkV(x, ty-0.045, colZ), mkyrkV(x, ty+0.045, colZ), tubeR*1.45, tubeR*1.45, 12, true)
			// Cantilevered steel arm tube.
			mkyrkAddCylinder(mats.metal, p0, p1, tubeR*0.72, tubeR*0.68, 10, true)
			// Under-arm welded gusset strut.
			mkyrkAddCylinder(mats.metal, mkyrkV(x, ty-0.15, colZ), mkyrkLerpV(p0, p1, 0.42), tubeR*0.42, tubeR*0.42, 8, true)
			// Thick black foam sleeve padding along arm.
			mkyrkAddCylinder(mats.padding, mkyrkLerpV(p0, p1, 0.14), mkyrkLerpV(p0, p1, 0.90), tubeR*1.28, tubeR*1.28, 12, true)
			// Upturned rubberized stopper tip.
			mkyrkAddCylinder(mats.padding, p1, mkyrkV(x, armTipY+0.075, armTipZ+0.015), tubeR*0.78, tubeR*0.72, 10, true)
		}

		hullSub := hullPool[(t+colorOffset)%len(hullPool)]
		kayakCenterZ := colZ + armLen*0.54
		kayakBaseY := mkyrkLerp(ty, armTipY, 0.54) + tubeR*1.28
		jitterX := (rng.Float64() - 0.5) * 0.05
		rollRad := -0.24 + (rng.Float64()-0.5)*0.05

		mkyrkAddTouringKayak(
			hullSub, mats.padding, mats.metal,
			mkyrkV(jitterX, kayakBaseY+boatDepth*0.44, kayakCenterZ),
			boatLen, boatBeam, boatDepth, rollRad,
		)

		for _, side := range []float64{-1.0, 1.0} {
			sx := side * (halfSpan + tubeR*1.3)
			mkyrkAddTieDownStrap(
				mats.padding, mats.metal,
				mkyrkV(sx, kayakBaseY+boatDepth*0.44, kayakCenterZ),
				boatBeam*0.52, boatDepth*0.52, rollRad,
			)
		}
	}

	// Side galvanized peg bar on +X column for life vests.
	pegBarX := halfSpan + tubeR*1.6
	pegBarY := H * 0.66
	mkyrkAddCylinder(mats.metal, mkyrkV(pegBarX, pegBarY, colZ-0.22), mkyrkV(pegBarX, pegBarY, colZ+0.44), tubeR*0.55, tubeR*0.55, 10, true)
	mkyrkAddCylinder(mats.metal, mkyrkV(halfSpan, pegBarY, colZ), mkyrkV(pegBarX, pegBarY, colZ), tubeR*0.55, tubeR*0.55, 8, true)

	for _, pz := range []float64{colZ - 0.12, colZ + 0.14, colZ + 0.36} {
		mkyrkAddCylinder(mats.metal, mkyrkV(pegBarX, pegBarY, pz), mkyrkV(pegBarX+0.11, pegBarY+0.03, pz), 0.011, 0.011, 8, true)
		mkyrkAddCylinder(mats.padding, mkyrkV(pegBarX+0.09, pegBarY+0.025, pz), mkyrkV(pegBarX+0.125, pegBarY+0.036, pz), 0.015, 0.015, 8, true)
	}
	// Hang two life vests on the peg bar.
	mkyrkAddLifeVest(mats.vest, mats.padding, mkyrkV(pegBarX+0.06, pegBarY-0.26, colZ-0.12), 0.36, 0.44, 0.11, 0.03)
	mkyrkAddLifeVest(mats.vest, mats.padding, mkyrkV(pegBarX+0.06, pegBarY-0.26, colZ+0.14), 0.36, 0.44, 0.11, -0.04)

	// Optional leaning double-bladed paddles in a side steel holster on -X.
	if cfg.paddles {
		holsterX := -halfSpan - 0.18
		mkyrkAddCylinder(mats.metal, mkyrkV(-halfSpan, H*0.36, colZ), mkyrkV(holsterX-0.06, H*0.36, colZ+0.16), tubeR*0.48, tubeR*0.48, 8, true)
		mkyrkAddBox(mats.metal, mkyrkV(holsterX, 0.08, colZ+0.14), mkyrkV(0.16, 0.03, 0.36))

		paddleLen := math.Max(1.85, math.Min(2.30, H*1.02))
		mkyrkAddDoublePaddle(
			mats.metal, mats.paddle, mats.padding,
			mkyrkV(holsterX-0.03, 0.09, colZ+0.24),
			mkyrkV(-halfSpan-0.05, paddleLen*0.92, colZ+0.06),
			0.015, 0.14, 0.44, 0.30,
		)
		mkyrkAddDoublePaddle(
			mats.metal, mats.paddle, mats.padding,
			mkyrkV(holsterX+0.03, 0.09, colZ+0.04),
			mkyrkV(-halfSpan-0.04, paddleLen*0.88, colZ-0.04),
			0.015, 0.135, 0.42, -0.25,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Canoe — Rustic log-cabin timber rack with pitched shingle canopy
// -----------------------------------------------------------------------------

func mkyrkBuildCanoe(cfg mkyrkNormalizedOpts, rng *mkyrkRNG, mats *mkyrkMaterials) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	postR := math.Max(0.045, math.Min(0.072, W*0.026))
	spanX := W * 0.62
	halfSpan := spanX * 0.5
	halfD := D * 0.42

	eaveY := H * 0.78
	ridgeY := H

	// Four rustic log-cabin corner posts set in dark steel post-base shoes.
	for _, sx := range []float64{-1.0, 1.0} {
		x := sx * halfSpan
		for _, sz := range []float64{-1.0, 1.0} {
			z := sz * halfD
			// Steel post-base shoe resting on y = 0.
			mkyrkAddBox(mats.metal, mkyrkV(x, 0.010, z), mkyrkV(postR*2.9, 0.020, postR*2.9))
			mkyrkAddBox(mats.metal, mkyrkV(x, 0.065, z), mkyrkV(postR*2.1, 0.11, postR*2.1))
			// Chamfered rustic log post.
			mkyrkAddCylinder(mats.timber, mkyrkV(x, 0.02, z), mkyrkV(x, eaveY, z), postR, postR*0.96, 10, true)
		}
		// Ground sill tie-beam & top plate beam connecting front and back posts.
		mkyrkAddBox(mats.timber, mkyrkV(x, 0.11, 0), mkyrkV(postR*1.4, postR*1.4, halfD*2.0+postR*1.6))
		mkyrkAddBox(mats.timber, mkyrkV(x, eaveY-postR*0.6, 0), mkyrkV(postR*1.5, postR*1.5, halfD*2.0+postR*2.4))
	}

	// Longitudinal top eave beams & bottom rear brace.
	for _, sz := range []float64{-1.0, 1.0} {
		z := sz * halfD
		mkyrkAddBox(mats.timber, mkyrkV(0, eaveY+postR*0.35, z), mkyrkV(spanX+postR*5.5, postR*1.5, postR*1.5))
		// Corner knee braces under eave beams.
		for _, sx := range []float64{-1.0, 1.0} {
			x := sx * halfSpan
			mkyrkAddBeam(mats.timber,
				mkyrkV(x, eaveY-0.30, z),
				mkyrkV(x-sx*0.28, eaveY-0.02, z),
				postR*1.0, postR*1.0)
		}
	}
	mkyrkAddBox(mats.timber, mkyrkV(0, 0.11, -halfD), mkyrkV(spanX, postR*1.3, postR*1.3))

	// Pitched shingle rain-roof canopy.
	roofOverhangX := spanX*0.5 + W*0.18
	roofOverhangZ := halfD + D*0.22
	roofBaseY := eaveY + postR*0.85

	// Timber ridge beam and gable rafters.
	mkyrkAddBox(mats.timber, mkyrkV(0, ridgeY-0.04, 0), mkyrkV(roofOverhangX*2.0, postR*1.3, postR*1.3))
	rafterCount := 5
	for i := 0; i < rafterCount; i++ {
		rx := mkyrkLerp(-roofOverhangX+0.08, roofOverhangX-0.08, float64(i)/float64(rafterCount-1))
		mkyrkAddBeam(mats.timber, mkyrkV(rx, ridgeY-0.04, 0), mkyrkV(rx, roofBaseY-0.02, roofOverhangZ), postR*0.85, postR*0.95)
		mkyrkAddBeam(mats.timber, mkyrkV(rx, ridgeY-0.04, 0), mkyrkV(rx, roofBaseY-0.02, -roofOverhangZ), postR*0.85, postR*0.95)
	}

	// Overlapping pitched roof shingle courses on front and back slopes.
	slopeCourses := 4
	roofLenX := roofOverhangX * 2.04
	for _, sz := range []float64{-1.0, 1.0} {
		for c := 0; c < slopeCourses; c++ {
			f0 := float64(c) / float64(slopeCourses)
			f1 := float64(c+1) / float64(slopeCourses)
			z0 := sz * mkyrkLerp(0.01, roofOverhangZ+0.04, f0)
			z1 := sz * mkyrkLerp(0.01, roofOverhangZ+0.04, f1)
			y0 := mkyrkLerp(ridgeY+0.01, roofBaseY+0.01, f0) + 0.014
			y1 := mkyrkLerp(ridgeY+0.01, roofBaseY+0.01, f1)
			mkyrkAddBeam(mats.roof, mkyrkV(0, y0, z0), mkyrkV(0, y1, z1), roofLenX, 0.032)
		}
	}
	// Timber ridge cap board.
	mkyrkAddBox(mats.roof, mkyrkV(0, ridgeY+0.028, 0), mkyrkV(roofLenX+0.02, 0.042, 0.11))

	// Horizontal timber crossbar cradles + overturned classic pointed canoes.
	hullPool := []*mkyrkSubmesh{mats.hullA, mats.hullB, mats.hullC}
	colorOffset := rng.Intn(3)

	tierBaseY := 0.28
	tierTopY := eaveY - 0.36
	canoeLen := W * 1.24
	canoeBeam := math.Min(D*0.66, 0.74)
	canoeDepth := math.Min(0.32, (eaveY-0.36)/float64(cfg.tiers)*0.62)

	for t := 0; t < cfg.tiers; t++ {
		frac := 0.5
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		ty := mkyrkLerp(tierBaseY, tierTopY, frac)

		for _, sx := range []float64{-1.0, 1.0} {
			x := sx * halfSpan
			// Crossbar cradle timber.
			mkyrkAddBox(mats.timber, mkyrkV(x, ty, 0), mkyrkV(postR*1.45, postR*1.35, halfD*2.0+0.12))
			// Black foam/rubber rub strip on top of crossbar.
			mkyrkAddBox(mats.padding, mkyrkV(x, ty+postR*0.76, 0), mkyrkV(postR*1.52, 0.022, halfD*1.75))
			// End stopper pegs on crossbar.
			for _, sz := range []float64{-1.0, 1.0} {
				mkyrkAddCylinder(mats.timber, mkyrkV(x, ty+postR*0.6, sz*(halfD-0.02)), mkyrkV(x, ty+postR*0.6+0.08, sz*(halfD-0.02)), 0.016, 0.014, 8, true)
			}
		}

		// Overturned classic pointed canoe (gunwales down on the rub strips, keel pointing up).
		hullSub := hullPool[(t+colorOffset)%len(hullPool)]
		jitterX := (rng.Float64() - 0.5) * 0.06
		mkyrkAddOverturnedCanoe(
			hullSub, mats.timber, mats.metal,
			mkyrkV(jitterX, ty+postR*0.86, 0),
			canoeLen, canoeBeam, canoeDepth,
		)
	}

	// Side life-vest hooks & hanging camp PFDs on +X timber posts.
	hookX := halfSpan + postR*1.05
	hookY := eaveY * 0.68
	mkyrkAddBox(mats.timber, mkyrkV(hookX+0.02, hookY, 0), mkyrkV(0.036, 0.085, halfD*1.85))
	for _, hz := range []float64{-halfD * 0.45, halfD * 0.42} {
		mkyrkAddHook(mats.metal, mkyrkV(hookX+0.045, hookY-0.01, hz), mkyrkV(1, 0, 0))
		mkyrkAddLifeVest(mats.vest, mats.padding, mkyrkV(hookX+0.09, hookY-0.27, hz), 0.36, 0.44, 0.11, (rng.Float64()-0.5)*0.06)
	}

	// Optional leaning classic wooden canoe paddles on -X front corner post.
	if cfg.paddles {
		paddleLen := math.Max(1.42, math.Min(1.75, eaveY*0.92))
		mkyrkAddCanoePaddle(
			mats.paddle, mats.metal,
			mkyrkV(-halfSpan-0.28, 0.01, halfD*0.68),
			mkyrkV(-halfSpan-0.06, paddleLen, halfD*0.18),
			0.016, 0.15, 0.52,
		)
		mkyrkAddCanoePaddle(
			mats.paddle, mats.metal,
			mkyrkV(-halfSpan-0.36, 0.01, -halfD*0.12),
			mkyrkV(-halfSpan-0.08, paddleLen*0.96, -halfD*0.28),
			0.016, 0.145, 0.50,
		)
	}
}

// -----------------------------------------------------------------------------
// Watercraft & Accessory Generators
// -----------------------------------------------------------------------------

// mkyrkAddTouringKayak builds a tapered touring kayak hull with cockpit coaming,
// seat recess, and bow/stern toggle handles, centered at center and rolled around X.
func mkyrkAddTouringKayak(
	hullSub, trimSub, metalSub *mkyrkSubmesh,
	center mkyrkVec3,
	length, beam, depth, rollRad float64,
) {
	stations := 18
	ringSegs := 14
	rings := make([][]mkyrkVec3, stations+1)

	cosR, sinR := math.Cos(rollRad), math.Sin(rollRad)
	toWorld := func(lx, ly, lz float64) mkyrkVec3 {
		ry := ly*cosR - lz*sinR
		rz := ly*sinR + lz*cosR
		return mkyrkV(center.X+lx, center.Y+ry, center.Z+rz)
	}

	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations) // 0 at stern (-X) .. 1 at bow (+X)
		lx := (u - 0.5) * length

		// Smooth tapered beam & depth envelope, pinched to sharp points at ends.
		env := math.Sin(u * math.Pi)
		widthEnv := math.Pow(env, 0.68)
		heightEnv := math.Pow(env, 0.52)
		// Subtle rocker lift toward bow & stern.
		rockerY := math.Pow(math.Abs(u-0.5)*2.0, 2.4) * depth * 0.22

		rx := math.Max(0.004, beam*0.5*widthEnv)
		ryTop := math.Max(0.004, depth*0.52*heightEnv)
		ryBot := math.Max(0.004, depth*0.48*heightEnv)

		ring := make([]mkyrkVec3, ringSegs)
		for j := 0; j < ringSegs; j++ {
			theta := float64(j) / float64(ringSegs) * 2.0 * math.Pi
			cz := math.Cos(theta)
			sy := math.Sin(theta)
			lz := cz * rx
			var ly float64
			if sy >= 0 {
				// Gently peaked fore/aft deck.
				ly = sy*ryTop + rockerY
			} else {
				// Shallow-V chine hull bottom.
				ly = sy*ryBot*0.92 + rockerY
			}
			ring[j] = toWorld(lx, ly, lz)
		}
		rings[i] = ring
	}

	mkyrkAddLoft(hullSub, rings, true)

	// Oval cockpit coaming rim on the top deck (slightly aft of midpoint).
	coamLen := length * 0.24
	coamWid := beam * 0.56
	coamSegs := 18
	coamY := depth * 0.50
	for i := 0; i < coamSegs; i++ {
		a0 := float64(i) / float64(coamSegs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(coamSegs) * 2.0 * math.Pi
		p0 := toWorld(-length*0.03+math.Cos(a0)*coamLen*0.5, coamY+0.022, math.Sin(a0)*coamWid*0.5)
		p1 := toWorld(-length*0.03+math.Cos(a1)*coamLen*0.5, coamY+0.022, math.Sin(a1)*coamWid*0.5)
		mkyrkAddCylinder(trimSub, p0, p1, 0.018, 0.018, 6, false)
	}
	// Dark recessed cockpit seat pan inside the coaming.
	mkyrkAddBoxOriented(
		trimSub,
		toWorld(-length*0.03, coamY-0.015, 0),
		mkyrkV(1, 0, 0),
		mkyrkV(0, cosR, sinR),
		mkyrkV(0, -sinR, cosR),
		coamLen*0.72, 0.025, coamWid*0.66,
	)

	// Bow & stern toggle grab handles and metal deck tie loops.
	for _, endSign := range []float64{-1.0, 1.0} {
		hx := endSign * (length * 0.475)
		pDeck := toWorld(hx, depth*0.18, 0)
		pTip := toWorld(endSign*(length*0.505), depth*0.16, 0)
		mkyrkAddCylinder(trimSub, pDeck, pTip, 0.009, 0.009, 6, true)
		mkyrkAddCylinder(metalSub, toWorld(endSign*length*0.36, depth*0.32, -beam*0.12), toWorld(endSign*length*0.36, depth*0.32, beam*0.12), 0.006, 0.006, 6, true)
	}
}

// mkyrkAddOverturnedCanoe builds a classic double-ended pointed canoe resting upside down
// (gunwales at base.Y, keel ridge upward at base.Y + depth).
func mkyrkAddOverturnedCanoe(
	hullSub, woodSub, metalSub *mkyrkSubmesh,
	base mkyrkVec3,
	length, beam, depth float64,
) {
	stations := 18
	ringSegs := 14
	rings := make([][]mkyrkVec3, stations+1)

	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations)
		lx := (u - 0.5) * length
		env := math.Sin(u * math.Pi)
		widthEnv := math.Pow(env, 0.62)
		heightEnv := math.Pow(env, 0.45)

		// Classic canoe sheer rise toward bow & stern (since overturned, dips slightly at tips).
		sheerDrop := math.Pow(math.Abs(u-0.5)*2.0, 2.6) * depth * 0.16
		rx := math.Max(0.006, beam*0.5*widthEnv)
		ry := math.Max(0.012, depth*heightEnv)

		ring := make([]mkyrkVec3, ringSegs)
		for j := 0; j < ringSegs; j++ {
			// Trace outer overturned canoe arch + flat underside lip so mesh is cleanly closed.
			theta := float64(j) / float64(ringSegs) * 2.0 * math.Pi
			cz := math.Cos(theta)
			sy := math.Sin(theta)
			lz := cz * rx
			var ly float64
			if sy >= 0 {
				// Graceful rounded hull sides curving up to a subtle keel ridge.
				ly = math.Pow(sy, 0.78)*ry + 0.015
			} else {
				// Recessed open underside (gunwale rim sits at y = base.Y).
				ly = 0.015 + sy*ry*0.08
			}
			ly = math.Max(0.0, ly-sheerDrop*0.35)
			ring[j] = mkyrkV(base.X+lx, base.Y+ly, base.Z+lz)
		}
		rings[i] = ring
	}

	mkyrkAddLoft(hullSub, rings, true)

	// Wooden gunwale rails along both bottom edges and keel strip along the top ridge.
	for i := 0; i < stations; i++ {
		u0 := float64(i) / float64(stations)
		u1 := float64(i+1) / float64(stations)
		x0 := base.X + (u0-0.5)*length
		x1 := base.X + (u1-0.5)*length
		w0 := beam * 0.5 * math.Pow(math.Sin(u0*math.Pi), 0.62)
		w1 := beam * 0.5 * math.Pow(math.Sin(u1*math.Pi), 0.62)
		h0 := depth*math.Pow(math.Sin(u0*math.Pi), 0.45) + 0.015
		h1 := depth*math.Pow(math.Sin(u1*math.Pi), 0.45) + 0.015

		for _, sz := range []float64{-1.0, 1.0} {
			mkyrkAddCylinder(woodSub, mkyrkV(x0, base.Y+0.014, base.Z+sz*w0), mkyrkV(x1, base.Y+0.014, base.Z+sz*w1), 0.012, 0.012, 6, false)
		}
		mkyrkAddCylinder(woodSub, mkyrkV(x0, base.Y+h0, base.Z), mkyrkV(x1, base.Y+h1, base.Z), 0.011, 0.011, 6, false)
	}

	// Internal wooden carrying yoke & thwarts visible across the bottom gunwales.
	for _, tx := range []float64{-length * 0.24, 0.0, length * 0.24} {
		u := tx/length + 0.5
		tw := beam * math.Pow(math.Sin(u*math.Pi), 0.62) * 0.94
		mkyrkAddBox(woodSub, mkyrkV(base.X+tx, base.Y+0.025, base.Z), mkyrkV(0.045, 0.022, tw))
	}
	// Brass/steel bow and stern stem bang-plates.
	for _, endSign := range []float64{-1.0, 1.0} {
		mkyrkAddCylinder(metalSub,
			mkyrkV(base.X+endSign*length*0.495, base.Y+0.01, base.Z),
			mkyrkV(base.X+endSign*length*0.465, base.Y+depth*0.35, base.Z),
			0.012, 0.010, 6, true)
	}
}

func mkyrkAddTieDownStrap(strapSub, metalSub *mkyrkSubmesh, center mkyrkVec3, radZ, radY, rollRad float64) {
	segs := 14
	cosR, sinR := math.Cos(rollRad), math.Sin(rollRad)
	toWorld := func(ly, lz float64) mkyrkVec3 {
		ry := ly*cosR - lz*sinR
		rz := ly*sinR + lz*cosR
		return mkyrkV(center.X, center.Y+ry, center.Z+rz)
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		p0 := toWorld(math.Sin(a0)*radY, math.Cos(a0)*radZ)
		p1 := toWorld(math.Sin(a1)*radY, math.Cos(a1)*radZ)
		mkyrkAddBeam(strapSub, p0, p1, 0.026, 0.008)
	}
	// Cam buckle on the front side of the strap.
	bucklePos := toWorld(0, radZ+0.006)
	mkyrkAddBox(metalSub, bucklePos, mkyrkV(0.036, 0.042, 0.018))
}

func mkyrkAddHook(metalSub *mkyrkSubmesh, origin, dir mkyrkVec3) {
	d := mkyrkNorm(dir)
	p1 := mkyrkAdd(origin, mkyrkScale(d, 0.075))
	p2 := mkyrkV(p1.X, p1.Y+0.045, p1.Z)
	mkyrkAddBox(metalSub, origin, mkyrkV(0.014, 0.042, 0.032))
	mkyrkAddCylinder(metalSub, origin, p1, 0.008, 0.008, 6, true)
	mkyrkAddCylinder(metalSub, p1, p2, 0.008, 0.007, 6, true)
}

func mkyrkAddLifeVest(vestSub, strapSub *mkyrkSubmesh, center mkyrkVec3, widthZ, heightY, thickX, yawRad float64) {
	// Contoured buoyant chest panels (left & right front lobes + back panel + shoulder straps).
	cY, sY := math.Cos(yawRad), math.Sin(yawRad)
	axX := mkyrkV(cY, 0, sY)
	axY := mkyrkV(0, 1, 0)
	axZ := mkyrkV(-sY, 0, cY)
	pt := func(lx, ly, lz float64) mkyrkVec3 {
		return mkyrkAdd(center, mkyrkAdd(mkyrkScale(axX, lx), mkyrkAdd(mkyrkScale(axY, ly), mkyrkScale(axZ, lz))))
	}

	// Back buoyancy slab.
	mkyrkAddBoxOriented(vestSub, pt(-thickX*0.26, 0, 0), axX, axY, axZ, thickX*0.42, heightY*0.78, widthZ*0.86)
	// Front split buoyancy lobes.
	mkyrkAddBoxOriented(vestSub, pt(thickX*0.28, -heightY*0.04, -widthZ*0.23), axX, axY, axZ, thickX*0.44, heightY*0.72, widthZ*0.40)
	mkyrkAddBoxOriented(vestSub, pt(thickX*0.28, -heightY*0.04, widthZ*0.23), axX, axY, axZ, thickX*0.44, heightY*0.72, widthZ*0.40)
	// Shoulder straps arcing over the hook.
	mkyrkAddBoxOriented(vestSub, pt(0, heightY*0.42, -widthZ*0.24), axX, axY, axZ, thickX*0.88, 0.035, 0.065)
	mkyrkAddBoxOriented(vestSub, pt(0, heightY*0.42, widthZ*0.24), axX, axY, axZ, thickX*0.88, 0.035, 0.065)

	// Horizontal black webbing buckle straps across the front.
	for _, sy := range []float64{-heightY * 0.22, heightY * 0.04} {
		mkyrkAddBoxOriented(strapSub, pt(thickX*0.52, sy, 0), axX, axY, axZ, 0.016, 0.028, widthZ*0.86)
	}
}

func mkyrkAddDoublePaddle(
	shaftSub, bladeSub, trimSub *mkyrkSubmesh,
	bot, top mkyrkVec3,
	shaftR, bladeW, bladeL, featherRad float64,
) {
	axis := mkyrkNorm(mkyrkSub(top, bot))
	length := mkyrkLen(mkyrkSub(top, bot))
	if length < 0.4 {
		return
	}

	// Build orthonormal basis around shaft axis.
	ref := mkyrkV(0, 0, 1)
	if math.Abs(mkyrkDot(axis, ref)) > 0.9 {
		ref = mkyrkV(1, 0, 0)
	}
	u := mkyrkNorm(mkyrkCross(axis, ref))
	v := mkyrkNorm(mkyrkCross(axis, u))

	// Main shaft between inner blade collars.
	pBotShaft := mkyrkAdd(bot, mkyrkScale(axis, bladeL*0.82))
	pTopShaft := mkyrkAdd(bot, mkyrkScale(axis, length-bladeL*0.82))
	mkyrkAddCylinder(shaftSub, pBotShaft, pTopShaft, shaftR, shaftR, 10, true)

	// Rubber drip rings near both blades.
	for _, dist := range []float64{bladeL + 0.08, length - bladeL - 0.08} {
		p0 := mkyrkAdd(bot, mkyrkScale(axis, dist-0.012))
		p1 := mkyrkAdd(bot, mkyrkScale(axis, dist+0.012))
		mkyrkAddCylinder(trimSub, p0, p1, shaftR*1.65, shaftR*1.65, 10, true)
	}

	// Bottom and top spooned blades (with feather angle offset on top blade).
	addBlade := func(startDist, dirSign, rot float64) {
		cu, su := math.Cos(rot), math.Sin(rot)
		bu := mkyrkAdd(mkyrkScale(u, cu), mkyrkScale(v, su))
		bv := mkyrkAdd(mkyrkScale(u, -su), mkyrkScale(v, cu))
		center := mkyrkAdd(bot, mkyrkScale(axis, startDist+dirSign*bladeL*0.46))
		// Main tapered paddle blade body.
		mkyrkAddBoxOriented(bladeSub, center, bu, axis, bv, bladeW, bladeL*0.86, 0.014)
		// Rounded tip extension.
		tip := mkyrkAdd(bot, mkyrkScale(axis, startDist+dirSign*bladeL*0.92))
		mkyrkAddBoxOriented(bladeSub, tip, bu, axis, bv, bladeW*0.76, bladeL*0.16, 0.012)
		// Center spine rib along blade.
		mkyrkAddCylinder(bladeSub,
			mkyrkAdd(bot, mkyrkScale(axis, startDist)),
			mkyrkAdd(bot, mkyrkScale(axis, startDist+dirSign*bladeL*0.75)),
			shaftR*0.95, shaftR*0.45, 6, true)
	}

	addBlade(bladeL*0.95, -1.0, 0.0)
	addBlade(length-bladeL*0.95, 1.0, featherRad)
}

func mkyrkAddCanoePaddle(
	woodSub, metalSub *mkyrkSubmesh,
	bot, top mkyrkVec3,
	shaftR, bladeW, bladeL float64,
) {
	axis := mkyrkNorm(mkyrkSub(top, bot))
	length := mkyrkLen(mkyrkSub(top, bot))
	if length < 0.4 {
		return
	}
	ref := mkyrkV(0, 0, 1)
	if math.Abs(mkyrkDot(axis, ref)) > 0.9 {
		ref = mkyrkV(1, 0, 0)
	}
	u := mkyrkNorm(mkyrkCross(axis, ref))
	v := mkyrkNorm(mkyrkCross(axis, u))

	// Wooden shaft from blade throat to top T-grip.
	throat := mkyrkAdd(bot, mkyrkScale(axis, bladeL*0.86))
	gripBase := mkyrkAdd(bot, mkyrkScale(axis, length-0.035))
	mkyrkAddCylinder(woodSub, throat, gripBase, shaftR, shaftR*0.92, 10, true)

	// Classic T-grip handle at the top.
	mkyrkAddCylinder(woodSub,
		mkyrkAdd(gripBase, mkyrkScale(u, -0.055)),
		mkyrkAdd(gripBase, mkyrkScale(u, 0.055)),
		shaftR*1.1, shaftR*1.1, 8, true)

	// Broad beavertail wooden blade at bottom.
	bladeCenter := mkyrkAdd(bot, mkyrkScale(axis, bladeL*0.46))
	mkyrkAddBoxOriented(woodSub, bladeCenter, u, axis, v, bladeW, bladeL*0.82, 0.016)
	mkyrkAddBoxOriented(woodSub, mkyrkAdd(bot, mkyrkScale(axis, bladeL*0.06)), u, axis, v, bladeW*0.78, bladeL*0.12, 0.014)
	// Brass/metal tip guard on bottom edge of blade.
	mkyrkAddBoxOriented(metalSub, mkyrkAdd(bot, mkyrkScale(axis, 0.008)), u, axis, v, bladeW*0.76, 0.016, 0.018)
}

// -----------------------------------------------------------------------------
// Geometry Primitives & Math Helpers
// -----------------------------------------------------------------------------

type mkyrkVec3 struct {
	X, Y, Z float64
}

func mkyrkV(x, y, z float64) mkyrkVec3 { return mkyrkVec3{X: x, Y: y, Z: z} }

func mkyrkAdd(a, b mkyrkVec3) mkyrkVec3 { return mkyrkVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func mkyrkSub(a, b mkyrkVec3) mkyrkVec3 { return mkyrkVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func mkyrkScale(a mkyrkVec3, s float64) mkyrkVec3 {
	return mkyrkVec3{a.X * s, a.Y * s, a.Z * s}
}
func mkyrkDot(a, b mkyrkVec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func mkyrkCross(a, b mkyrkVec3) mkyrkVec3 {
	return mkyrkVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func mkyrkLen(a mkyrkVec3) float64 { return math.Sqrt(mkyrkDot(a, a)) }
func mkyrkNorm(a mkyrkVec3) mkyrkVec3 {
	l := mkyrkLen(a)
	if l < 1e-12 {
		return mkyrkV(0, 1, 0)
	}
	return mkyrkScale(a, 1.0/l)
}
func mkyrkLerp(a, b, t float64) float64 { return a + (b-a)*t }
func mkyrkLerpV(a, b mkyrkVec3, t float64) mkyrkVec3 {
	return mkyrkV(mkyrkLerp(a.X, b.X, t), mkyrkLerp(a.Y, b.Y, t), mkyrkLerp(a.Z, b.Z, t))
}
func mkyrkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mkyrkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mkyrkSubmesh) addVertex(p, n mkyrkVec3, u, v float64) uint32 {
	nn := mkyrkNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mkyrkSubmesh) addQuad(p0, p1, p2, p3, n mkyrkVec3, uScale, vScale float64) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uScale, 0)
	i2 := m.addVertex(p2, n, uScale, vScale)
	i3 := m.addVertex(p3, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func mkyrkAddBox(sub *mkyrkSubmesh, center, size mkyrkVec3) {
	mkyrkAddBoxOriented(sub, center, mkyrkV(1, 0, 0), mkyrkV(0, 1, 0), mkyrkV(0, 0, 1), size.X, size.Y, size.Z)
}

func mkyrkAddBoxOriented(sub *mkyrkSubmesh, center, axX, axY, axZ mkyrkVec3, sx, sy, sz float64) {
	hx := mkyrkScale(axX, sx*0.5)
	hy := mkyrkScale(axY, sy*0.5)
	hz := mkyrkScale(axZ, sz*0.5)

	corner := func(dx, dy, dz float64) mkyrkVec3 {
		return mkyrkAdd(center, mkyrkAdd(mkyrkScale(hx, dx), mkyrkAdd(mkyrkScale(hy, dy), mkyrkScale(hz, dz))))
	}

	// +X
	sub.addQuad(corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), axX, sz, sy)
	// -X
	sub.addQuad(corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), mkyrkScale(axX, -1), sz, sy)
	// +Y
	sub.addQuad(corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1), axY, sx, sz)
	// -Y
	sub.addQuad(corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1), mkyrkScale(axY, -1), sx, sz)
	// +Z
	sub.addQuad(corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), axZ, sx, sy)
	// -Z
	sub.addQuad(corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), mkyrkScale(axZ, -1), sx, sy)
}

func mkyrkAddBeam(sub *mkyrkSubmesh, a, b mkyrkVec3, width, height float64) {
	d := mkyrkSub(b, a)
	length := mkyrkLen(d)
	if length < 1e-6 {
		return
	}
	axZ := mkyrkScale(d, 1.0/length)
	ref := mkyrkV(0, 1, 0)
	if math.Abs(mkyrkDot(axZ, ref)) > 0.92 {
		ref = mkyrkV(1, 0, 0)
	}
	axX := mkyrkNorm(mkyrkCross(ref, axZ))
	axY := mkyrkNorm(mkyrkCross(axZ, axX))
	center := mkyrkLerpV(a, b, 0.5)
	mkyrkAddBoxOriented(sub, center, axX, axY, axZ, width, height, length)
}

func mkyrkAddCylinder(sub *mkyrkSubmesh, a, b mkyrkVec3, r0, r1 float64, segs int, capped bool) {
	if segs < 3 {
		segs = 6
	}
	d := mkyrkSub(b, a)
	length := mkyrkLen(d)
	if length < 1e-6 {
		return
	}
	ax := mkyrkScale(d, 1.0/length)
	ref := mkyrkV(0, 1, 0)
	if math.Abs(mkyrkDot(ax, ref)) > 0.92 {
		ref = mkyrkV(1, 0, 0)
	}
	u := mkyrkNorm(mkyrkCross(ref, ax))
	v := mkyrkNorm(mkyrkCross(ax, u))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mkyrkAdd(mkyrkScale(u, ca), mkyrkScale(v, sa))
		n := mkyrkNorm(mkyrkAdd(radDir, mkyrkScale(ax, slope)))
		p0 := mkyrkAdd(a, mkyrkScale(radDir, r0))
		p1 := mkyrkAdd(b, mkyrkScale(radDir, r1))
		ring0[i] = sub.addVertex(p0, n, frac, 0)
		ring1[i] = sub.addVertex(p1, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		sub.indices = append(sub.indices,
			ring0[i], ring0[i+1], ring1[i+1],
			ring0[i], ring1[i+1], ring1[i],
		)
	}

	if capped {
		// Bottom cap (normal = -ax).
		if r0 > 1e-6 {
			nBot := mkyrkScale(ax, -1)
			cIdx := sub.addVertex(a, nBot, 0.5, 0.5)
			capVerts := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := mkyrkAdd(a, mkyrkAdd(mkyrkScale(u, ca*r0), mkyrkScale(v, sa*r0)))
				capVerts[i] = sub.addVertex(p, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				next := (i + 1) % segs
				sub.indices = append(sub.indices, cIdx, capVerts[next], capVerts[i])
			}
		}
		// Top cap (normal = +ax).
		if r1 > 1e-6 {
			cIdx := sub.addVertex(b, ax, 0.5, 0.5)
			capVerts := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := mkyrkAdd(b, mkyrkAdd(mkyrkScale(u, ca*r1), mkyrkScale(v, sa*r1)))
				capVerts[i] = sub.addVertex(p, ax, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				next := (i + 1) % segs
				sub.indices = append(sub.indices, cIdx, capVerts[i], capVerts[next])
			}
		}
	}
}

// mkyrkAddLoft builds a smooth lofted hull across rings of equal length with outward normals.
func mkyrkAddLoft(sub *mkyrkSubmesh, rings [][]mkyrkVec3, capEnds bool) {
	if len(rings) < 2 {
		return
	}
	nRings := len(rings)
	nSegs := len(rings[0])
	if nSegs < 3 {
		return
	}

	// Accumulate smooth outward normals per grid vertex from adjacent face cross products.
	norms := make([][]mkyrkVec3, nRings)
	for i := 0; i < nRings; i++ {
		norms[i] = make([]mkyrkVec3, nSegs)
	}
	for i := 0; i < nRings-1; i++ {
		for j := 0; j < nSegs; j++ {
			jn := (j + 1) % nSegs
			p00 := rings[i][j]
			p10 := rings[i+1][j]
			p11 := rings[i+1][jn]
			p01 := rings[i][jn]

			fn1 := mkyrkCross(mkyrkSub(p10, p00), mkyrkSub(p11, p00))
			fn2 := mkyrkCross(mkyrkSub(p11, p00), mkyrkSub(p01, p00))
			fn := mkyrkAdd(fn1, fn2)
			norms[i][j] = mkyrkAdd(norms[i][j], fn)
			norms[i+1][j] = mkyrkAdd(norms[i+1][j], fn)
			norms[i+1][jn] = mkyrkAdd(norms[i+1][jn], fn)
			norms[i][jn] = mkyrkAdd(norms[i][jn], fn)
		}
	}

	idxGrid := make([][]uint32, nRings)
	for i := 0; i < nRings; i++ {
		u := float64(i) / float64(nRings-1)
		idxGrid[i] = make([]uint32, nSegs+1)
		for j := 0; j <= nSegs; j++ {
			jj := j % nSegs
			v := float64(j) / float64(nSegs)
			n := norms[i][jj]
			if mkyrkLen(n) < 1e-9 {
				n = mkyrkV(0, 1, 0)
			}
			idxGrid[i][j] = sub.addVertex(rings[i][jj], n, u, v)
		}
	}

	for i := 0; i < nRings-1; i++ {
		for j := 0; j < nSegs; j++ {
			i00 := idxGrid[i][j]
			i10 := idxGrid[i+1][j]
			i11 := idxGrid[i+1][j+1]
			i01 := idxGrid[i][j+1]
			sub.indices = append(sub.indices, i00, i10, i11, i00, i11, i01)
		}
	}

	if capEnds {
		capRing := func(ring []mkyrkVec3, flip bool) {
			var center mkyrkVec3
			for _, p := range ring {
				center = mkyrkAdd(center, p)
			}
			center = mkyrkScale(center, 1.0/float64(len(ring)))
			n := mkyrkV(-1, 0, 0)
			if flip {
				n = mkyrkV(1, 0, 0)
			}
			cIdx := sub.addVertex(center, n, 0.5, 0.5)
			vIdx := make([]uint32, len(ring))
			for j, p := range ring {
				vIdx[j] = sub.addVertex(p, n, float64(j)/float64(len(ring)), 0.5)
			}
			for j := 0; j < len(ring); j++ {
				jn := (j + 1) % len(ring)
				if flip {
					sub.indices = append(sub.indices, cIdx, vIdx[jn], vIdx[j])
				} else {
					sub.indices = append(sub.indices, cIdx, vIdx[j], vIdx[jn])
				}
			}
		}
		capRing(rings[0], false)
		capRing(rings[nRings-1], true)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & File Utilities
// -----------------------------------------------------------------------------

type mkyrkRNG struct {
	state uint64
}

func mkyrkNewRNG(seed int64) *mkyrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mkyrkRNG{state: s}
}

func (r *mkyrkRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mkyrkRNG) Float64() float64 {
	return float64(r.Uint64()>>11) / (1 << 53)
}

func (r *mkyrkRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

func mkyrkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mkyrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkayakrack-*.tmp")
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
