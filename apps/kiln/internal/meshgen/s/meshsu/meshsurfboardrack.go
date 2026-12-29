package meshsu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshsurfboardrackCommand = &clikit.Command{
	Name:    "meshsurfboardrack",
	Summary: "Generate procedural surfboard display rack GLBs (shack, bamboo, horizontal)",
	Define:  msfrkDefine,
}

const (
	msfrkDefaultStyle  = "shack"
	msfrkDefaultWidth  = 1.85
	msfrkDefaultDepth  = 0.78
	msfrkDefaultHeight = 1.95
	msfrkDefaultBoards = 4
	msfrkDefaultSeed   = int64(1)

	msfrkMinWidth  = 0.60
	msfrkMaxWidth  = 6.00
	msfrkMinDepth  = 0.35
	msfrkMaxDepth  = 3.00
	msfrkMinHeight = 0.90
	msfrkMaxHeight = 4.50
	msfrkMinBoards = 1
	msfrkMaxBoards = 8
)

type msfrkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Boards int
	Seed   int64
}

type msfrkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Boards    int        `json:"boards"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msfrkResult struct {
	clikit.Result
	msfrkReport
}

func msfrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		boards  int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msfrkDefaultStyle, "rack `style`: shack, bamboo, or horizontal")
	fs.Float64Var(&width, "width", msfrkDefaultWidth, "overall rack `width` in meters (0.6..6.0)")
	fs.Float64Var(&depth, "depth", msfrkDefaultDepth, "overall rack `depth` in meters (0.35..3.0)")
	fs.Float64Var(&height, "height", msfrkDefaultHeight, "overall rack `height` in meters (0.9..4.5)")
	fs.IntVar(&boards, "boards", msfrkDefaultBoards, "surfboard `count` held in rack (1..8)")
	fs.Int64Var(&seed, "seed", msfrkDefaultSeed, "deterministic PRNG `seed` for board colors, lengths, and subtle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh surfboardrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh surfboardrack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msfrkValidStyle(style) {
			return clikit.Usagef("-style must be shack, bamboo, or horizontal, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < msfrkMinWidth || width > msfrkMaxWidth {
			return clikit.Usagef("-width must be in [%v, %v], got %v", msfrkMinWidth, msfrkMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msfrkMinDepth || depth > msfrkMaxDepth {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", msfrkMinDepth, msfrkMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msfrkMinHeight || height > msfrkMaxHeight {
			return clikit.Usagef("-height must be in [%v, %v], got %v", msfrkMinHeight, msfrkMaxHeight, height)
		}
		if boards < msfrkMinBoards || boards > msfrkMaxBoards {
			return clikit.Usagef("-boards must be in [%d, %d], got %d", msfrkMinBoards, msfrkMaxBoards, boards)
		}

		opts := msfrkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Boards: boards,
			Seed:   seed,
		}

		rep, err := msfrkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msfrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsurfboardrack"},
			msfrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, boards=%d, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Boards, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msfrkValidStyle(style string) bool {
	switch style {
	case "shack", "bamboo", "horizontal":
		return true
	default:
		return false
	}
}

type msfrkNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	boards int
	seed   int64
}

func msfrkNormalizeOptions(opts msfrkOptions) (msfrkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msfrkDefaultStyle
	}
	if !msfrkValidStyle(style) {
		return msfrkNormalizedOpts{}, fmt.Errorf("gen mesh surfboardrack: unsupported style %q", opts.Style)
	}

	w := opts.Width
	if w == 0 {
		w = msfrkDefaultWidth
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w < msfrkMinWidth || w > msfrkMaxWidth {
		return msfrkNormalizedOpts{}, fmt.Errorf("gen mesh surfboardrack: width must be in [%v, %v], got %v", msfrkMinWidth, msfrkMaxWidth, w)
	}

	d := opts.Depth
	if d == 0 {
		d = msfrkDefaultDepth
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < msfrkMinDepth || d > msfrkMaxDepth {
		return msfrkNormalizedOpts{}, fmt.Errorf("gen mesh surfboardrack: depth must be in [%v, %v], got %v", msfrkMinDepth, msfrkMaxDepth, d)
	}

	h := opts.Height
	if h == 0 {
		h = msfrkDefaultHeight
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < msfrkMinHeight || h > msfrkMaxHeight {
		return msfrkNormalizedOpts{}, fmt.Errorf("gen mesh surfboardrack: height must be in [%v, %v], got %v", msfrkMinHeight, msfrkMaxHeight, h)
	}

	boards := opts.Boards
	if boards < msfrkMinBoards || boards > msfrkMaxBoards {
		return msfrkNormalizedOpts{}, fmt.Errorf("gen mesh surfboardrack: boards must be in [%d, %d], got %d", msfrkMinBoards, msfrkMaxBoards, boards)
	}

	return msfrkNormalizedOpts{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		boards: boards,
		seed:   opts.Seed,
	}, nil
}

type msfrkMaterials struct {
	driftwood *msfrkSubmesh
	bamboo    *msfrkSubmesh
	rope      *msfrkSubmesh
	foam      *msfrkSubmesh
	hardware  *msfrkSubmesh
	sign      *msfrkSubmesh
	stripe    *msfrkSubmesh
	turquoise *msfrkSubmesh
	coral     *msfrkSubmesh
	sunburst  *msfrkSubmesh
	cream     *msfrkSubmesh
	fin       *msfrkSubmesh
}

func msfrkBuild(opts msfrkOptions) (*scenemodel.Built, msfrkReport, error) {
	cfg, err := msfrkNormalizeOptions(opts)
	if err != nil {
		return nil, msfrkReport{}, err
	}

	mats := &msfrkMaterials{
		driftwood: &msfrkSubmesh{},
		bamboo:    &msfrkSubmesh{},
		rope:      &msfrkSubmesh{},
		foam:      &msfrkSubmesh{},
		hardware:  &msfrkSubmesh{},
		sign:      &msfrkSubmesh{},
		stripe:    &msfrkSubmesh{},
		turquoise: &msfrkSubmesh{},
		coral:     &msfrkSubmesh{},
		sunburst:  &msfrkSubmesh{},
		cream:     &msfrkSubmesh{},
		fin:       &msfrkSubmesh{},
	}
	rng := msfrkNewRNG(cfg.seed)

	switch cfg.style {
	case "shack":
		msfrkBuildShack(cfg, rng, mats)
	case "bamboo":
		msfrkBuildBamboo(cfg, rng, mats)
	case "horizontal":
		msfrkBuildHorizontal(cfg, rng, mats)
	}

	allSubs := []*msfrkSubmesh{
		mats.driftwood, mats.bamboo, mats.rope, mats.foam,
		mats.hardware, mats.sign, mats.stripe,
		mats.turquoise, mats.coral, mats.sunburst, mats.cream, mats.fin,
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

	type msfrkMatDef struct {
		name  string
		mesh  *msfrkSubmesh
		color [3]float32
		rough float32
		metal float32
	}

	defs := []msfrkMatDef{
		{name: "surfboardrack_driftwood", mesh: mats.driftwood, color: [3]float32{0.52, 0.42, 0.31}, rough: 0.84, metal: 0.02},
		{name: "surfboardrack_bamboo", mesh: mats.bamboo, color: [3]float32{0.64, 0.52, 0.29}, rough: 0.56, metal: 0.02},
		{name: "surfboardrack_rope", mesh: mats.rope, color: [3]float32{0.58, 0.48, 0.31}, rough: 0.90, metal: 0.00},
		{name: "surfboardrack_foam", mesh: mats.foam, color: [3]float32{0.09, 0.095, 0.105}, rough: 0.82, metal: 0.02},
		{name: "surfboardrack_hardware", mesh: mats.hardware, color: [3]float32{0.64, 0.67, 0.70}, rough: 0.32, metal: 0.88},
		{name: "surfboardrack_sign", mesh: mats.sign, color: [3]float32{0.13, 0.46, 0.51}, rough: 0.62, metal: 0.02},
		{name: "surfboardrack_stripe", mesh: mats.stripe, color: [3]float32{0.93, 0.90, 0.82}, rough: 0.22, metal: 0.02},
		{name: "surfboard_turquoise", mesh: mats.turquoise, color: [3]float32{0.09, 0.66, 0.68}, rough: 0.12, metal: 0.04},
		{name: "surfboard_coral", mesh: mats.coral, color: [3]float32{0.86, 0.27, 0.20}, rough: 0.12, metal: 0.04},
		{name: "surfboard_sunburst", mesh: mats.sunburst, color: [3]float32{0.92, 0.72, 0.14}, rough: 0.12, metal: 0.04},
		{name: "surfboard_cream", mesh: mats.cream, color: [3]float32{0.90, 0.85, 0.72}, rough: 0.14, metal: 0.04},
		{name: "surfboard_fin", mesh: mats.fin, color: [3]float32{0.12, 0.14, 0.17}, rough: 0.26, metal: 0.10},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: d.name,
			BaseColor: math3d.Vec4{
				X: d.color[0],
				Y: d.color[1],
				Z: d.color[2],
				W: 1.0,
			},
			Roughness: d.rough,
			Metallic:  d.metal,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.mesh.positions,
				Normals:   d.mesh.normals,
				UVs:       d.mesh.uvs,
				Indices:   d.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		matNames = append(matNames, d.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("surfboardrack")
	if err := root.AddChild(node); err != nil {
		return nil, msfrkReport{}, fmt.Errorf("gen mesh surfboardrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"surfboardrack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "surfboardrack",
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

	rep := msfrkReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Boards:    cfg.boards,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msfrkCleanVec3(bMin),
		BoundsMax: msfrkCleanVec3(bMax),
	}
	return built, rep, nil
}

func msfrkWriteGLB(outPath string, opts msfrkOptions) (msfrkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msfrkReport{}, errors.New("gen mesh surfboardrack: output path is required")
	}

	built, rep, err := msfrkBuild(opts)
	if err != nil {
		return msfrkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msfrkReport{}, fmt.Errorf("gen mesh surfboardrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msfrkReport{}, fmt.Errorf("gen mesh surfboardrack: mkdir: %w", err)
	}
	if err := msfrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return msfrkReport{}, fmt.Errorf("gen mesh surfboardrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Beach-Shack Weathered Driftwood Vertical Slot Rack
// -----------------------------------------------------------------------------

func msfrkBuildShack(cfg msfrkNormalizedOpts, rng *msfrkRNG, m *msfrkMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	hw := w * 0.5
	hd := d * 0.5

	postW := 0.085
	runnerH := 0.075
	trayY := runnerH + 0.025
	railY := math.Min(h*0.54, 1.08)
	backZ := -hd + 0.08
	frontZ := hd - 0.08
	postX := hw - postW*0.5 - 0.03

	// Left and right ground timber runners spanning front-to-back.
	for _, side := range []float64{-1, 1} {
		x := side * postX
		m.driftwood.addBox([3]float64{x, runnerH * 0.5, 0}, [3]float64{postW * 1.15, runnerH, d})
		// Front and rear chamfered foot blocks.
		m.driftwood.addBox([3]float64{x, runnerH * 0.35, frontZ + 0.055}, [3]float64{postW * 1.15, runnerH * 0.70, 0.05})
		m.driftwood.addBox([3]float64{x, runnerH * 0.35, backZ - 0.055}, [3]float64{postW * 1.15, runnerH * 0.70, 0.05})
	}

	// Base tray planks and front/back toe rails.
	m.driftwood.addBox([3]float64{0, trayY, frontZ - 0.03}, [3]float64{w - 0.04, 0.05, 0.055})
	m.driftwood.addBox([3]float64{0, trayY, backZ + 0.03}, [3]float64{w - 0.04, 0.05, 0.055})
	slatCount := 4
	for i := 0; i < slatCount; i++ {
		t := float64(i) / float64(slatCount-1)
		sz := (backZ + 0.09) + t*((frontZ-0.09)-(backZ+0.09))
		m.driftwood.addBox([3]float64{0, runnerH + 0.015, sz}, [3]float64{w - postW*2.2, 0.028, (d - 0.24) / float64(slatCount) * 0.82})
	}
	// Protective black neoprene/rubber base tray pad where board tails rest.
	m.foam.addBox([3]float64{0, runnerH + 0.034, 0.02}, [3]float64{w - postW*2.4, 0.016, d * 0.58})

	// Vertical rear corner posts rising to the overhead header sign.
	signH := math.Min(0.28, h*0.16)
	signY := h - signH*0.5 - 0.04
	postTopY := h - 0.01
	for _, side := range []float64{-1, 1} {
		x := side * postX
		// Main rear upright.
		m.driftwood.addBox([3]float64{x, runnerH + (postTopY-runnerH)*0.5, backZ}, [3]float64{postW, postTopY - runnerH, postW})
		// Mid-height angled front knee brace to stabilize freestanding rack.
		m.driftwood.addBeam(
			[3]float64{x, runnerH + 0.02, frontZ - 0.06},
			[3]float64{x, railY + 0.02, backZ + 0.02},
			postW*0.72, postW*0.72,
		)
		// Lower side cross-brace.
		m.driftwood.addBeam(
			[3]float64{x, runnerH + 0.36, backZ + 0.02},
			[3]float64{x, runnerH + 0.02, 0.05},
			postW*0.55, postW*0.55,
		)
		// Galvanized carriage bolts at structural joints.
		m.hardware.addCylinder([3]float64{x - side*0.05, railY, backZ}, [3]float64{x + side*0.05, railY, backZ}, 0.011, 0.011, 8, true, true)
		m.hardware.addCylinder([3]float64{x - side*0.05, runnerH + 0.05, backZ}, [3]float64{x + side*0.05, runnerH + 0.05, backZ}, 0.011, 0.011, 8, true, true)
		m.hardware.addCylinder([3]float64{x - side*0.05, signY, backZ}, [3]float64{x + side*0.05, signY, backZ}, 0.011, 0.011, 8, true, true)
	}

	// Horizontal rear leaning rail + protective foam cushion.
	m.driftwood.addBox([3]float64{0, railY, backZ + 0.03}, [3]float64{w - 0.04, 0.085, 0.055})
	m.foam.addBox([3]float64{0, railY, backZ + 0.068}, [3]float64{w - postW*2.2, 0.068, 0.026})
	// Lower rear cross-stretcher for rigidity.
	m.driftwood.addBox([3]float64{0, runnerH + 0.28, backZ}, [3]float64{w - postW*2.0, 0.07, 0.045})

	// Painted overhead surf-shop header sign plank.
	signW := w + 0.08
	signZ := backZ + 0.055
	m.sign.addBox([3]float64{0, signY, signZ}, [3]float64{signW, signH, 0.036})
	// Driftwood top cap & bottom ledge trim on sign.
	m.driftwood.addBox([3]float64{0, signY + signH*0.5 + 0.018, signZ}, [3]float64{signW + 0.04, 0.036, 0.058})
	m.driftwood.addBox([3]float64{0, signY - signH*0.5 - 0.014, signZ}, [3]float64{signW + 0.02, 0.028, 0.050})
	// Cream painted graphic border + stylized mini-board emblem & wave bars on sign face.
	m.stripe.addBox([3]float64{0, signY + signH*0.32, signZ + 0.020}, [3]float64{signW * 0.84, 0.014, 0.008})
	m.stripe.addBox([3]float64{0, signY - signH*0.32, signZ + 0.020}, [3]float64{signW * 0.84, 0.014, 0.008})
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (signW * 0.14)
		bw := signW * 0.095
		if i == 0 {
			bw = signW * 0.13
		}
		m.stripe.addBox([3]float64{bx, signY, signZ + 0.020}, [3]float64{bw, signH * 0.26, 0.009})
	}
	// Rope loops hanging sign corners.
	for _, side := range []float64{-1, 1} {
		rx := side * postX
		m.rope.addTorus([3]float64{rx, signY + signH*0.28, backZ + 0.02}, [3]float64{0, 1, 0}, 0.058, 0.010, 14, 6)
	}

	// Divider pegs with black foam sleeves creating slots for each board.
	innerW := w - postW*2.6
	slotStep := innerW / float64(cfg.boards)
	pegLen := math.Min(d*0.54, 0.42)
	for i := 0; i <= cfg.boards; i++ {
		px := -innerW*0.5 + float64(i)*slotStep
		p0 := [3]float64{px, railY, backZ + 0.05}
		p1 := [3]float64{px, railY + 0.04, backZ + 0.05 + pegLen}
		m.driftwood.addCylinder(p0, p1, 0.018, 0.016, 10, true, true)
		// Foam bumper sleeve covering the middle 75% of each divider peg.
		f0 := msfrkLerp3(p0, p1, 0.12)
		f1 := msfrkLerp3(p0, p1, 0.90)
		m.foam.addCylinder(f0, f1, 0.025, 0.025, 10, true, true)
	}

	// Populate vertical standing surfboards leaning back against the padded rail.
	tailY := runnerH + 0.044
	for i := 0; i < cfg.boards; i++ {
		cx := -innerW*0.5 + (float64(i)+0.5)*slotStep + rng.rangeF(-0.008, 0.008)
		isLong := (i%2 == 0)
		boardLen := h * rng.rangeF(0.78, 0.88)
		if isLong {
			boardLen = h * rng.rangeF(0.88, 0.98)
		}
		boardW := math.Min(d*0.62, rng.rangeF(0.42, 0.50))
		if isLong {
			boardW = math.Min(d*0.68, rng.rangeF(0.48, 0.56))
		}
		boardThick := rng.rangeF(0.055, 0.072)

		// Board stands edge-on (width spans front-to-back along Z, thickness along X)
		// or face-on? In a vertical slot rack with divider pegs, boards stand with their
		// broad faces facing left/right (width along Z, thickness along X) so pegs separate them!
		leanDeg := rng.rangeF(9.0, 13.0)
		leanRad := leanDeg * math.Pi / 180.0
		// Lean slightly backward (-Z).
		up := msfrkNorm3([3]float64{0, math.Cos(leanRad), -math.Sin(leanRad)})
		// Broad face points along +X (deck) / -X (hull with fins), width spans Z.
		right := msfrkNorm3([3]float64{0, math.Sin(leanRad), math.Cos(leanRad)})
		fwd := msfrkNorm3(msfrkCross3(right, up)) // points along +X

		// Place tail cleanly on the foam pad in the tray.
		tailPos := [3]float64{cx, tailY, 0.10 + rng.rangeF(-0.02, 0.02)}
		center := msfrkAdd3(tailPos, msfrkScale3(up, boardLen*0.5))

		bodyMesh := msfrkBoardColorMesh(m, i+int(rng.nextU64()%4))
		msfrkAddSurfboard(bodyMesh, m.stripe, m.fin, m.foam, m.hardware, center, right, up, fwd, boardLen, boardW, boardThick, isLong, i)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Tropical Island Lashed-Bamboo A-Frame Quiver Rack
// -----------------------------------------------------------------------------

func msfrkBuildBamboo(cfg msfrkNormalizedOpts, rng *msfrkRNG, m *msfrkMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	hw := w * 0.5
	hd := d * 0.5

	poleR := 0.032
	frameX := hw - 0.14
	apexY := h * 0.86
	railY := math.Min(h*0.50, 1.00)
	baseY := 0.08
	frontZ := hd - 0.06
	backZ := -hd + 0.06

	// Left and right lashed-bamboo A-frame trusses.
	for _, side := range []float64{-1, 1} {
		x := side * frameX
		frontFoot := [3]float64{x, 0.0, frontZ}
		backFoot := [3]float64{x, 0.0, backZ}
		apexFront := [3]float64{x, apexY, -0.04}
		apexBack := [3]float64{x, apexY + 0.08, 0.02}

		// Two crossed A-frame bamboo legs extending slightly past the lashed apex.
		pFrontTop := msfrkLerp3(frontFoot, apexFront, 1.10)
		pBackTop := msfrkLerp3(backFoot, apexBack, 1.10)
		msfrkAddBambooPole(m.bamboo, frontFoot, pFrontTop, poleR)
		msfrkAddBambooPole(m.bamboo, backFoot, pBackTop, poleR)

		// Lower horizontal side tie-pole.
		msfrkAddBambooPole(m.bamboo, [3]float64{x, baseY, frontZ + 0.04}, [3]float64{x, baseY, backZ - 0.04}, poleR*0.85)
		// Mid horizontal side tie-pole.
		midFrontZ := frontZ + (-0.04-frontZ)*(railY/apexY)
		midBackZ := backZ + (0.02-backZ)*(railY/apexY)
		msfrkAddBambooPole(m.bamboo, [3]float64{x, railY, midFrontZ + 0.06}, [3]float64{x, railY, midBackZ - 0.06}, poleR*0.80)

		// Hemp rope lashings at apex and leg junctions.
		msfrkAddRopeLashing(m.rope, [3]float64{x, apexY - 0.01, -0.01}, [3]float64{1, 0, 0}, poleR*1.45, 0.011)
		msfrkAddRopeLashing(m.rope, [3]float64{x, baseY, frontZ * 0.90}, [3]float64{0, 1, 0}, poleR*1.30, 0.010)
		msfrkAddRopeLashing(m.rope, [3]float64{x, baseY, backZ * 0.90}, [3]float64{0, 1, 0}, poleR*1.30, 0.010)
		msfrkAddRopeLashing(m.rope, [3]float64{x, railY, midBackZ}, [3]float64{0, 1, 0}, poleR*1.30, 0.010)
	}

	// Horizontal bamboo crossbars connecting left and right A-frames.
	rearRailZ := backZ + (0.02-backZ)*(railY/apexY)
	msfrkAddBambooPole(m.bamboo, [3]float64{-hw + 0.03, baseY, frontZ * 0.55}, [3]float64{hw - 0.03, baseY, frontZ * 0.55}, poleR*0.92)
	msfrkAddBambooPole(m.bamboo, [3]float64{-hw + 0.03, baseY, backZ * 0.45}, [3]float64{hw - 0.03, baseY, backZ * 0.45}, poleR*0.92)
	msfrkAddBambooPole(m.bamboo, [3]float64{-hw + 0.03, railY, rearRailZ}, [3]float64{hw - 0.03, railY, rearRailZ}, poleR*0.95)
	// Top bamboo ridge pole at apex.
	msfrkAddBambooPole(m.bamboo, [3]float64{-hw + 0.02, apexY - 0.02, -0.01}, [3]float64{hw - 0.02, apexY - 0.02, -0.01}, poleR*0.88)

	// Rear diagonal bamboo X-bracing.
	msfrkAddBambooPole(m.bamboo, [3]float64{-frameX, baseY, backZ * 0.85}, [3]float64{frameX, railY, rearRailZ}, poleR*0.62)
	msfrkAddBambooPole(m.bamboo, [3]float64{frameX, baseY, backZ * 0.85}, [3]float64{-frameX, railY, rearRailZ}, poleR*0.62)
	msfrkAddRopeLashing(m.rope, [3]float64{0, (baseY + railY) * 0.5, (backZ*0.85 + rearRailZ) * 0.5}, [3]float64{0, 0, 1}, poleR*1.10, 0.009)

	// Protective foam/rope padding along the upper leaning crossbar & base cradle.
	m.foam.addCylinder([3]float64{-frameX + 0.05, railY, rearRailZ + 0.025}, [3]float64{frameX - 0.05, railY, rearRailZ + 0.025}, 0.024, 0.024, 12, true, true)
	m.foam.addBox([3]float64{0, baseY + poleR*0.85, 0.04}, [3]float64{frameX*2 - 0.12, 0.018, d * 0.46})

	// Lashed bamboo divider pegs separating the board slots.
	innerW := frameX*2 - 0.16
	slotStep := innerW / float64(cfg.boards)
	pegLen := math.Min(d*0.48, 0.38)
	for i := 0; i <= cfg.boards; i++ {
		px := -innerW*0.5 + float64(i)*slotStep
		p0 := [3]float64{px, railY, rearRailZ}
		p1 := [3]float64{px, railY + 0.03, rearRailZ + pegLen}
		msfrkAddBambooPole(m.bamboo, p0, p1, 0.017)
		msfrkAddRopeLashing(m.rope, [3]float64{px, railY, rearRailZ + 0.02}, [3]float64{0, 0, 1}, 0.026, 0.008)
	}

	// Standing retro striped longboards & funboards in the bamboo quiver.
	tailY := baseY + poleR*0.95 + 0.008
	for i := 0; i < cfg.boards; i++ {
		cx := -innerW*0.5 + (float64(i)+0.5)*slotStep + rng.rangeF(-0.008, 0.008)
		isLong := (i%3 != 2)
		boardLen := h * rng.rangeF(0.86, 1.02)
		if !isLong {
			boardLen = h * rng.rangeF(0.76, 0.86)
		}
		boardW := math.Min(d*0.64, rng.rangeF(0.46, 0.54))
		boardThick := rng.rangeF(0.058, 0.074)

		leanRad := rng.rangeF(10.0, 14.0) * math.Pi / 180.0
		up := msfrkNorm3([3]float64{0, math.Cos(leanRad), -math.Sin(leanRad)})
		right := msfrkNorm3([3]float64{0, math.Sin(leanRad), math.Cos(leanRad)})
		fwd := msfrkNorm3(msfrkCross3(right, up))

		tailPos := [3]float64{cx, tailY, 0.11 + rng.rangeF(-0.02, 0.02)}
		center := msfrkAdd3(tailPos, msfrkScale3(up, boardLen*0.5))

		bodyMesh := msfrkBoardColorMesh(m, i+1+int(rng.nextU64()%4))
		msfrkAddSurfboard(bodyMesh, m.stripe, m.fin, m.foam, m.hardware, center, right, up, fwd, boardLen, boardW, boardThick, isLong, i)
	}

	// Leaning wooden/bamboo stand-up paddle resting against the right A-frame.
	padBottom := [3]float64{hw + 0.08, 0.02, 0.18}
	padTop := [3]float64{frameX + 0.04, math.Min(h*0.94, 1.85), -0.05}
	padDir := msfrkNorm3(msfrkSub3(padTop, padBottom))
	padRight, padFwd := msfrkOrthoBasis(padDir)
	// Shaft from blade neck to T-grip.
	shaftStart := msfrkLerp3(padBottom, padTop, 0.24)
	msfrkAddBambooPole(m.bamboo, shaftStart, padTop, 0.015)
	// T-grip handle at top.
	gripL := msfrkAdd3(padTop, msfrkScale3(padRight, -0.055))
	gripR := msfrkAdd3(padTop, msfrkScale3(padRight, 0.055))
	m.driftwood.addCylinder(gripL, gripR, 0.014, 0.014, 10, true, true)
	// Sculpted teardrop paddle blade at bottom.
	bladeCenter := msfrkLerp3(padBottom, padTop, 0.12)
	bladeLen := msfrkLen3(msfrkSub3(padTop, padBottom)) * 0.24
	m.fin.addOrientedBox(bladeCenter, padRight, padDir, padFwd, [3]float64{0.17, bladeLen, 0.016})
	m.stripe.addOrientedBox(bladeCenter, padRight, padDir, padFwd, [3]float64{0.175, 0.032, 0.019})
}

// -----------------------------------------------------------------------------
// Style 3: Surf-Shop Multi-Tier Cantilevered Timber Horizontal Display Rack
// -----------------------------------------------------------------------------

func msfrkBuildHorizontal(cfg msfrkNormalizedOpts, rng *msfrkRNG, m *msfrkMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	hd := d * 0.5

	postW := 0.095
	postD := 0.095
	// Uprights sit at ±30% of width so horizontal boards overhang symmetrically on both ends.
	uprightX := w * 0.29
	spineZ := -hd + 0.12
	footH := 0.075

	// Heavy timber floor sleds, vertical uprights, and angled knee braces.
	for _, side := range []float64{-1, 1} {
		x := side * uprightX
		// Wide floor sled resting on y = 0.
		m.driftwood.addBox([3]float64{x, footH * 0.5, 0}, [3]float64{postW * 1.45, footH, d})
		// Upright column slightly raked back (3 degrees) for cantilevered stability.
		colBase := [3]float64{x, footH, spineZ + 0.04}
		colTop := [3]float64{x, h - 0.04, spineZ - 0.03}
		m.driftwood.addBeam(colBase, colTop, postW, postD)

		// Front and rear structural knee braces.
		m.driftwood.addBeam(
			[3]float64{x, footH + 0.01, hd - 0.10},
			[3]float64{x, footH + 0.34, spineZ + 0.05},
			postW*0.70, postW*0.70,
		)
		// Steel base mounting plates & bolts.
		m.hardware.addBox([3]float64{x, footH + 0.008, spineZ + 0.04}, [3]float64{postW * 1.35, 0.014, postD * 1.45})
		m.hardware.addCylinder([3]float64{x - postW*0.65, footH + 0.14, spineZ + 0.03}, [3]float64{x + postW*0.65, footH + 0.14, spineZ + 0.03}, 0.010, 0.010, 8, true, true)
	}

	// Horizontal rear cross-stretchers tying the two uprights together.
	m.driftwood.addBox([3]float64{0, footH + 0.14, spineZ + 0.02}, [3]float64{uprightX*2 + postW, 0.085, 0.045})
	m.driftwood.addBox([3]float64{0, h * 0.52, spineZ}, [3]float64{uprightX*2 + postW, 0.085, 0.045})
	m.driftwood.addBox([3]float64{0, h - 0.14, spineZ - 0.02}, [3]float64{uprightX*2 + postW, 0.085, 0.045})

	// Compact painted surf-shop header sign across top of uprights.
	signH := math.Min(0.16, h*0.10)
	signW := uprightX*2 + postW*2.2
	signY := h - signH*0.45
	m.sign.addBox([3]float64{0, signY, spineZ + 0.025}, [3]float64{signW, signH, 0.032})
	m.stripe.addBox([3]float64{0, signY, spineZ + 0.043}, [3]float64{signW * 0.72, signH * 0.28, 0.008})

	// Multi-tier cantilevered padded arms + horizontally stacked surfboards.
	armLen := math.Min(d*0.76, 0.58)
	armTiltRad := 9.0 * math.Pi / 180.0
	botTierY := math.Max(footH+0.22, h*0.17)
	topTierY := h - signH - 0.12
	if topTierY < botTierY+0.12 {
		topTierY = botTierY + 0.12
	}

	for i := 0; i < cfg.boards; i++ {
		t := 0.5
		if cfg.boards > 1 {
			t = float64(i) / float64(cfg.boards-1)
		}
		tierY := botTierY + t*(topTierY-botTierY)
		// Interpolate spine Z along the slightly raked upright.
		colT := (tierY - footH) / math.Max(0.1, (h-0.04)-footH)
		tierSpineZ := (spineZ + 0.04) + colT*(-0.07)

		armDir := msfrkNorm3([3]float64{0, math.Sin(armTiltRad), math.Cos(armTiltRad)})
		armUp := msfrkNorm3([3]float64{0, math.Cos(armTiltRad), -math.Sin(armTiltRad)})

		for _, side := range []float64{-1, 1} {
			x := side * uprightX
			armStart := [3]float64{x, tierY, tierSpineZ + 0.02}
			armEnd := msfrkAdd3(armStart, msfrkScale3(armDir, armLen))
			// Timber cantilever arm.
			m.driftwood.addBeam(armStart, armEnd, 0.052, 0.052)
			// Black foam protective pad along top face of arm.
			padStart := msfrkAdd3(msfrkLerp3(armStart, armEnd, 0.08), msfrkScale3(armUp, 0.030))
			padEnd := msfrkAdd3(msfrkLerp3(armStart, armEnd, 0.90), msfrkScale3(armUp, 0.030))
			m.foam.addBeam(padStart, padEnd, 0.058, 0.018)
			// Small upturned wooden rail-stop peg at tip of arm.
			stopTop := msfrkAdd3(armEnd, msfrkScale3(armUp, 0.065))
			m.driftwood.addCylinder(armEnd, stopTop, 0.016, 0.014, 8, true, true)
			// Mounting bracket bolt.
			m.hardware.addCylinder([3]float64{x - 0.058, tierY, tierSpineZ}, [3]float64{x + 0.058, tierY, tierSpineZ}, 0.009, 0.009, 8, true, true)
		}

		// Place horizontal surfboard resting on the pair of padded arms.
		isLong := (i == 0 || i%3 == 0)
		boardLen := w * rng.rangeF(0.86, 0.96)
		if isLong {
			boardLen = w * rng.rangeF(0.95, 1.05)
		}
		boardW := math.Min(armLen*0.86, rng.rangeF(0.42, 0.50))
		boardThick := rng.rangeF(0.054, 0.068)

		// Board length runs along +X (nose right, tail left or alternating).
		dirSign := 1.0
		if i%2 == 1 {
			dirSign = -1.0
		}
		up := [3]float64{dirSign, 0, 0}
		// Width runs along armDir (tilted slightly upward toward front).
		right := armDir
		if dirSign < 0 {
			right = msfrkScale3(armDir, -1)
		}
		// Ensure right-handed frame: fwd = cross(right, up).
		// With deck facing UP (+Y) and hull facing DOWN (-Y) or hull facing UP so fins show!
		// Classic surf-shop display shows deck facing outward/upward or hull slightly angled:
		// let's orient hull facing slightly upward/forward so curved fins are clearly visible on top!
		fwd := msfrkNorm3(msfrkCross3(right, up))
		// Flip so deck (+fwd) faces down onto the foam pads and hull (-fwd) with fins faces up,
		// OR deck faces up and fins tuck neatly behind the front rail. Let's put deck (+fwd) facing down
		// on alternate boards or facing up with fins cleanly clearing the lower tier.
		// Facing deck down (hull + fins up) is standard surf-shop rack display AND prevents fin collisions!
		if fwd[1] > 0 {
			right = msfrkScale3(right, -1)
			fwd = msfrkScale3(fwd, -1)
		}

		armMid := msfrkAdd3([3]float64{rng.rangeF(-0.04, 0.04), tierY, tierSpineZ + 0.02}, msfrkScale3(armDir, armLen*0.50))
		boardCenter := msfrkAdd3(armMid, msfrkScale3(armUp, 0.042+boardThick*0.52))

		bodyMesh := msfrkBoardColorMesh(m, i+int(rng.nextU64()%4))
		msfrkAddSurfboard(bodyMesh, m.stripe, m.fin, m.foam, m.hardware, boardCenter, right, up, fwd, boardLen, boardW, boardThick, isLong, i)
	}
}

func msfrkBoardColorMesh(m *msfrkMaterials, idx int) *msfrkSubmesh {
	switch ((idx % 4) + 4) % 4 {
	case 0:
		return m.turquoise
	case 1:
		return m.coral
	case 2:
		return m.sunburst
	default:
		return m.cream
	}
}

// -----------------------------------------------------------------------------
// Sculpted Surfboard Builder (Planform, Rocker, Foil, Stripes, Stringer & Fins)
// -----------------------------------------------------------------------------

func msfrkAddSurfboard(
	body, stripe, fin, foam, hardware *msfrkSubmesh,
	center, right, up, fwd [3]float64,
	length, width, thickness float64,
	isLongboard bool,
	variant int,
) {
	r := msfrkNorm3(right)
	u := msfrkNorm3(up)
	// Enforce right-handed basis: f = cross(r, u).
	f := msfrkNorm3(msfrkCross3(r, u))
	r = msfrkNorm3(msfrkCross3(u, f))

	const lenSegs = 16
	const ringSegs = 12

	// Planform half-width and foil half-thickness as functions of normalized station s in [-1, 1] (-1=tail, +1=nose).
	halfWidthAt := func(s float64) float64 {
		// Clamp endpoints slightly inside [-1, 1] for clean non-degenerate cap rings.
		u2 := s * s
		if u2 >= 1.0 {
			return 0
		}
		if isLongboard {
			// Classic rounded malibu longboard outline.
			w := math.Pow(1.0-u2, 0.48)
			if s < 0 {
				w *= 0.86 + 0.14*(1.0+s)
			}
			return width * 0.5 * w
		}
		// Tapered performance shortboard: fuller slightly forward of center, pointed nose, narrower tail.
		shifted := s - 0.08
		if shifted > 1 {
			shifted = 1
		}
		if shifted < -1 {
			shifted = -1
		}
		base := math.Pow(math.Max(0, 1.0-s*s), 0.62)
		if s > 0.15 {
			taper := 1.0 - 0.28*math.Pow((s-0.15)/0.85, 1.35)
			base *= taper
		} else if s < -0.25 {
			taper := 1.0 - 0.18*math.Pow((-s-0.25)/0.75, 1.2)
			base *= taper
		}
		_ = shifted
		return width * 0.5 * base
	}

	halfThickAt := func(s float64) float64 {
		u2 := s * s
		if u2 >= 1.0 {
			return 0
		}
		return thickness * 0.5 * math.Pow(1.0-u2, 0.42)
	}

	// Subtle nose and tail rocker scoop along +fwd (deck side).
	rockerAt := func(s float64) float64 {
		if s > 0 {
			return length * 0.024 * s * s
		}
		return length * 0.011 * s * s
	}

	ptAt := func(s, phi float64, inflate float64) [3]float64 {
		hw := halfWidthAt(s) + inflate
		ht := halfThickAt(s) + inflate
		rk := rockerAt(s)
		lx := hw * math.Cos(phi)
		ly := s * length * 0.5
		// Slightly flatter hull bottom (-f), gently domed deck (+f).
		sf := math.Sin(phi)
		lz := rk + ht*sf
		if sf < 0 {
			lz = rk + ht*sf*0.78
		}
		return [3]float64{
			center[0] + r[0]*lx + u[0]*ly + f[0]*lz,
			center[1] + r[1]*lx + u[1]*ly + f[1]*lz,
			center[2] + r[2]*lx + u[2]*ly + f[2]*lz,
		}
	}

	// Build lofted body rings from tail (-0.985) to nose (+0.985).
	stations := make([]float64, lenSegs+1)
	for i := 0; i <= lenSegs; i++ {
		t := float64(i) / float64(lenSegs)
		stations[i] = -0.985 + t*1.970
	}

	for i := 0; i < lenSegs; i++ {
		s0, s1 := stations[i], stations[i+1]
		v0 := float64(i) / float64(lenSegs)
		v1 := float64(i+1) / float64(lenSegs)
		for j := 0; j < ringSegs; j++ {
			phi0 := float64(j) * (2 * math.Pi / float64(ringSegs))
			phi1 := float64(j+1) * (2 * math.Pi / float64(ringSegs))
			u0 := float64(j) / float64(ringSegs)
			u1 := float64(j+1) / float64(ringSegs)

			a := ptAt(s0, phi0, 0)
			b := ptAt(s1, phi0, 0)
			c := ptAt(s1, phi1, 0)
			d := ptAt(s0, phi1, 0)
			// Outward winding verified: cross(b-a, d-a) = cross(+u, +f) = +r at phi=0.
			body.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Close tail cap (outward normal ~ -u) and nose cap (outward normal ~ +u).
	tailTip := ptAt(-1.0, 0, 0)
	noseTip := ptAt(1.0, 0, 0)
	for j := 0; j < ringSegs; j++ {
		phi0 := float64(j) * (2 * math.Pi / float64(ringSegs))
		phi1 := float64(j+1) * (2 * math.Pi / float64(ringSegs))
		u0 := float64(j) / float64(ringSegs)
		u1 := float64(j+1) / float64(ringSegs)

		t0 := ptAt(stations[0], phi0, 0)
		t1 := ptAt(stations[0], phi1, 0)
		body.addTri(tailTip, t0, t1, [2]float64{0.5, 0}, [2]float64{u0, 0.02}, [2]float64{u1, 0.02})

		n0 := ptAt(stations[lenSegs], phi0, 0)
		n1 := ptAt(stations[lenSegs], phi1, 0)
		body.addTri(noseTip, n1, n0, [2]float64{0.5, 1}, [2]float64{u1, 0.98}, [2]float64{u0, 0.98})
	}

	// Center wood/cream stringer strip along the deck.
	stringerPts := [][2]float64{{-0.86, 0.86}}
	_ = stringerPts
	const strSegs = 8
	strHalfW := 0.011
	for i := 0; i < strSegs; i++ {
		s0 := -0.84 + float64(i)/float64(strSegs)*1.68
		s1 := -0.84 + float64(i+1)/float64(strSegs)*1.68
		sm := (s0 + s1) * 0.5
		segLen := (s1 - s0) * length * 0.5
		deckZ := rockerAt(sm) + halfThickAt(sm) + 0.0025
		cPos := [3]float64{
			center[0] + u[0]*(sm*length*0.5) + f[0]*deckZ,
			center[1] + u[1]*(sm*length*0.5) + f[1]*deckZ,
			center[2] + u[2]*(sm*length*0.5) + f[2]*deckZ,
		}
		stripe.addOrientedBox(cPos, r, u, f, [3]float64{strHalfW * 2, segLen * 1.04, 0.005})
	}

	// Retro racing stripe bands wrapped around the board at 1–2 stations.
	bandStations := []float64{0.34, 0.44}
	if variant%2 == 1 {
		bandStations = []float64{-0.22, 0.28}
	}
	for _, bs := range bandStations {
		s0 := bs - 0.032
		s1 := bs + 0.032
		for j := 0; j < ringSegs; j++ {
			phi0 := float64(j) * (2 * math.Pi / float64(ringSegs))
			phi1 := float64(j+1) * (2 * math.Pi / float64(ringSegs))
			a := ptAt(s0, phi0, 0.0025)
			b := ptAt(s1, phi0, 0.0025)
			c := ptAt(s1, phi1, 0.0025)
			d := ptAt(s0, phi1, 0.0025)
			stripe.addQuad(a, b, c, d, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
		}
	}

	// Curved skeg fin (longboard) or thruster 3-fin cluster (shortboard) on hull bottom (-f).
	if isLongboard {
		msfrkAddCurvedFin(fin, center, r, u, f, length, rockerAt(-0.76)-halfThickAt(-0.76)*0.72, -0.76, 0.0, 0.0, 0.16, 0.14)
	} else {
		// Center fin + two slightly canted side-bite thruster fins.
		msfrkAddCurvedFin(fin, center, r, u, f, length, rockerAt(-0.80)-halfThickAt(-0.80)*0.72, -0.80, 0.0, 0.0, 0.115, 0.105)
		sideOffset := halfWidthAt(-0.68) * 0.56
		msfrkAddCurvedFin(fin, center, r, u, f, length, rockerAt(-0.68)-halfThickAt(-0.68)*0.68, -0.68, sideOffset, 0.12, 0.105, 0.095)
		msfrkAddCurvedFin(fin, center, r, u, f, length, rockerAt(-0.68)-halfThickAt(-0.68)*0.68, -0.68, -sideOffset, -0.12, 0.105, 0.095)

		// Tail foam traction pad on shortboard deck.
		padS := -0.72
		padZ := rockerAt(padS) + halfThickAt(padS) + 0.004
		padPos := [3]float64{
			center[0] + u[0]*(padS*length*0.5) + f[0]*padZ,
			center[1] + u[1]*(padS*length*0.5) + f[1]*padZ,
			center[2] + u[2]*(padS*length*0.5) + f[2]*padZ,
		}
		foam.addOrientedBox(padPos, r, u, f, [3]float64{halfWidthAt(padS) * 1.18, length * 0.14, 0.008})
	}

	// Metallic leash plug near tail on deck.
	plugS := -0.86
	plugZ := rockerAt(plugS) + halfThickAt(plugS) + 0.003
	plugPos := [3]float64{
		center[0] + u[0]*(plugS*length*0.5) + f[0]*plugZ,
		center[1] + u[1]*(plugS*length*0.5) + f[1]*plugZ,
		center[2] + u[2]*(plugS*length*0.5) + f[2]*plugZ,
	}
	hardware.addCylinder(
		msfrkAdd3(plugPos, msfrkScale3(f, -0.004)),
		msfrkAdd3(plugPos, msfrkScale3(f, 0.004)),
		0.012, 0.012, 8, true, true,
	)
}

func msfrkAddCurvedFin(
	fin *msfrkSubmesh,
	center, r, u, f [3]float64,
	boardLen, hullZ, stationS, lateralX, cantRad, finDepth, baseChord float64,
) {
	// Swept multi-segment curved skeg profile protruding toward -f (hull bottom).
	const segs = 4
	finThick := 0.011
	// Cant fin normal slightly outward along r.
	fDir := msfrkNorm3(msfrkAdd3(msfrkScale3(f, -math.Cos(cantRad)), msfrkScale3(r, math.Sin(cantRad))))
	rDir := msfrkNorm3(msfrkCross3(u, fDir))

	basePos := [3]float64{
		center[0] + r[0]*lateralX + u[0]*(stationS*boardLen*0.5) + f[0]*hullZ,
		center[1] + r[1]*lateralX + u[1]*(stationS*boardLen*0.5) + f[1]*hullZ,
		center[2] + r[2]*lateralX + u[2]*(stationS*boardLen*0.5) + f[2]*hullZ,
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		tm := (t0 + t1) * 0.5
		// Sweep backward (-u) and taper chord toward the tip.
		sweep := -finDepth * 0.55 * tm * tm
		chord := baseChord * (1.0 - 0.62*tm)
		segH := finDepth / float64(segs)
		thick := finThick * (1.0 - 0.55*tm)

		segCenter := msfrkAdd3(
			msfrkAdd3(basePos, msfrkScale3(fDir, tm*finDepth)),
			msfrkScale3(u, sweep),
		)
		fin.addOrientedBox(segCenter, rDir, u, fDir, [3]float64{thick, chord, segH * 1.08})
	}
}

// -----------------------------------------------------------------------------
// Bamboo Pole & Rope Lashing Helpers
// -----------------------------------------------------------------------------

func msfrkAddBambooPole(s *msfrkSubmesh, p0, p1 [3]float64, radius float64) {
	s.addCylinder(p0, p1, radius, radius*0.95, 10, true, true)
	diff := msfrkSub3(p1, p0)
	length := msfrkLen3(diff)
	if length < 0.25 {
		return
	}
	dir := msfrkScale3(diff, 1.0/length)
	nodes := int(length / 0.28)
	for i := 1; i <= nodes; i++ {
		t := float64(i) / float64(nodes+1)
		np := msfrkLerp3(p0, p1, t)
		r := radius * (1.0 - 0.05*t)
		s.addTorus(np, dir, r*0.96, r*0.18, 10, 5)
	}
}

func msfrkAddRopeLashing(s *msfrkSubmesh, center, axis [3]float64, majorR, minorR float64) {
	ax := msfrkNorm3(axis)
	for i := -1; i <= 1; i++ {
		off := msfrkScale3(ax, float64(i)*minorR*1.65)
		s.addTorus(msfrkAdd3(center, off), ax, majorR, minorR, 12, 5)
	}
}

// -----------------------------------------------------------------------------
// Low-Level Submesh & Geometry Primitives
// -----------------------------------------------------------------------------

type msfrkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msfrkSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := msfrkSub3(b, a)
	ac := msfrkSub3(c, a)
	n := msfrkCross3(ab, ac)
	nLen := msfrkLen3(n)
	if nLen < 1e-12 {
		return
	}
	nf := math3d.Vec3{
		X: float32(n[0] / nLen),
		Y: float32(n[1] / nLen),
		Z: float32(n[2] / nLen),
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *msfrkSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *msfrkSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *msfrkSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := msfrkNorm3(right)
	u := msfrkNorm3(up)
	f := msfrkNorm3(fwd)
	// Ensure right-handed orientation so face normals point outward.
	if msfrkDot3(msfrkCross3(r, u), f) < 0 {
		f = msfrkScale3(f, -1)
	}

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + r[0]*hx*sx + u[0]*hy*sy + f[0]*hz*sz,
			center[1] + r[1]*hx*sx + u[1]*hy*sy + f[1]*hz*sz,
			center[2] + r[2]*hx*sx + u[2]*hy*sy + f[2]*hz*sz,
		}
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(c001, c101, c111, c011, uv00, uv10, uv11, uv01) // +Z
	s.addQuad(c100, c000, c010, c110, uv00, uv10, uv11, uv01) // -Z
	s.addQuad(c101, c100, c110, c111, uv00, uv10, uv11, uv01) // +X
	s.addQuad(c000, c001, c011, c010, uv00, uv10, uv11, uv01) // -X
	s.addQuad(c011, c111, c110, c010, uv00, uv10, uv11, uv01) // +Y
	s.addQuad(c000, c100, c101, c001, uv00, uv10, uv11, uv01) // -Y
}

func (s *msfrkSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := msfrkSub3(p1, p0)
	length := msfrkLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := msfrkScale3(diff, 1.0/length)
	u, v := msfrkOrthoBasis(dir)
	mid := msfrkLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *msfrkSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := msfrkSub3(p1, p0)
	length := msfrkLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := msfrkScale3(diff, 1.0/length)
	u, v := msfrkOrthoBasis(ax)

	ringPt := func(base [3]float64, r float64, idx int) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (u[0]*ca+v[0]*sa)*r,
			base[1] + (u[1]*ca+v[1]*sa)*r,
			base[2] + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := ringPt(p0, r0, i)
		b := ringPt(p0, r0, i+1)
		c := ringPt(p1, r1, i+1)
		d := ringPt(p1, r1, i)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if cap0 && r0 > 1e-9 {
			s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if cap1 && r1 > 1e-9 {
			s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

func (s *msfrkSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := msfrkNorm3(axis)
	u, v := msfrkOrthoBasis(ax)

	pt := func(i, j int) [3]float64 {
		theta := float64(i%majorSegs) * (2 * math.Pi / float64(majorSegs))
		phi := float64(j%minorSegs) * (2 * math.Pi / float64(minorSegs))
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		r := majorR + minorR*cp
		return [3]float64{
			center[0] + rad[0]*r + ax[0]*(minorR*sp),
			center[1] + rad[1]*r + ax[1]*(minorR*sp),
			center[2] + rad[2]*r + ax[2]*(minorR*sp),
		}
	}

	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			s.addQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Deterministic PRNG & Atomic IO Utilities
// -----------------------------------------------------------------------------

func msfrkAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func msfrkSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msfrkScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func msfrkLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func msfrkDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func msfrkCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msfrkLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func msfrkNorm3(a [3]float64) [3]float64 {
	l := msfrkLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func msfrkOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := msfrkNorm3(msfrkCross3(ref, axis))
	v := msfrkNorm3(msfrkCross3(axis, u))
	return u, v
}

type msfrkRNG struct {
	state uint64
}

func msfrkNewRNG(seed int64) *msfrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msfrkRNG{state: s}
}

func (r *msfrkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msfrkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msfrkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func msfrkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msfrkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msfrkCleanZero(v[0]), msfrkCleanZero(v[1]), msfrkCleanZero(v[2])}
}

func msfrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsurfboardrack-*.tmp")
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
