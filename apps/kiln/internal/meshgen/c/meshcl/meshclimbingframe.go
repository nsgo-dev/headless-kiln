package meshcl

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

var MeshclimbingframeCommand = &clikit.Command{
	Name:    "meshclimbingframe",
	Summary: "Generate procedural playground climbing frame GLBs (dome, monkeybars, tower)",
	Define:  mclmfDefine,
}

const (
	mclmfDefaultStyle  = "dome"
	mclmfDefaultWidth  = 3.2
	mclmfDefaultDepth  = 3.2
	mclmfDefaultHeight = 2.2
	mclmfDefaultRungs  = 8
	mclmfDefaultSeed   = int64(1)
	mclmfMinRungs      = 3
	mclmfMaxRungs      = 24
)

type mclmfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Rungs  int
	Seed   int64
}

type mclmfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Rungs     int        `json:"rungs"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclmfResult struct {
	clikit.Result
	mclmfReport
}

func mclmfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		rungs   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mclmfDefaultStyle, "climbing frame `style`: dome, monkeybars, or tower")
	fs.Float64Var(&width, "width", mclmfDefaultWidth, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mclmfDefaultDepth, "overall footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mclmfDefaultHeight, "overall structure `height` in meters (> 0)")
	fs.IntVar(&rungs, "rungs", mclmfDefaultRungs, "number of ladder, monkey-bar, or climbing-net `rungs` (3..24)")
	fs.Int64Var(&seed, "seed", mclmfDefaultSeed, "deterministic PRNG `seed` for color and hold placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh climbingframe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh climbingframe needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "dome", "monkeybars", "tower":
		default:
			return clikit.Usagef("-style must be dome, monkeybars, or tower, got %q", style)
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
		if rungs < mclmfMinRungs || rungs > mclmfMaxRungs {
			return clikit.Usagef("-rungs must be in [%d, %d], got %d", mclmfMinRungs, mclmfMaxRungs, rungs)
		}

		opts := mclmfOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Rungs:  rungs,
			Seed:   seed,
		}

		rep, err := mclmfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclmfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshclimbingframe"},
			mclmfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, rungs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Rungs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclmfNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	rungs  int
	seed   int64
}

func mclmfNormalizeOptions(opts mclmfOptions) (mclmfNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mclmfDefaultStyle
	}
	switch style {
	case "dome", "monkeybars", "tower":
	default:
		return mclmfNormalizedOpts{}, fmt.Errorf("gen mesh climbingframe: unsupported style %q", opts.Style)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return mclmfNormalizedOpts{}, fmt.Errorf("gen mesh climbingframe: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return mclmfNormalizedOpts{}, fmt.Errorf("gen mesh climbingframe: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return mclmfNormalizedOpts{}, fmt.Errorf("gen mesh climbingframe: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Rungs < mclmfMinRungs || opts.Rungs > mclmfMaxRungs {
		return mclmfNormalizedOpts{}, fmt.Errorf("gen mesh climbingframe: rungs must be in [%d, %d], got %d", mclmfMinRungs, mclmfMaxRungs, opts.Rungs)
	}

	return mclmfNormalizedOpts{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		rungs:  opts.Rungs,
		seed:   opts.Seed,
	}, nil
}

type mclmfMaterials struct {
	steelRed    *mclmfSubmesh
	steelBlue   *mclmfSubmesh
	steelYellow *mclmfSubmesh
	galvanized  *mclmfSubmesh
	cedar       *mclmfSubmesh
	rope        *mclmfSubmesh
	hold        *mclmfSubmesh
	mulch       *mclmfSubmesh
}

func mclmfBuild(opts mclmfOptions) (*scenemodel.Built, mclmfReport, error) {
	cfg, err := mclmfNormalizeOptions(opts)
	if err != nil {
		return nil, mclmfReport{}, err
	}

	mats := &mclmfMaterials{
		steelRed:    &mclmfSubmesh{},
		steelBlue:   &mclmfSubmesh{},
		steelYellow: &mclmfSubmesh{},
		galvanized:  &mclmfSubmesh{},
		cedar:       &mclmfSubmesh{},
		rope:        &mclmfSubmesh{},
		hold:        &mclmfSubmesh{},
		mulch:       &mclmfSubmesh{},
	}
	rng := mclmfNewRNG(cfg.seed)

	switch cfg.style {
	case "dome":
		mclmfBuildDome(cfg, rng, mats)
	case "monkeybars":
		mclmfBuildMonkeyBars(cfg, rng, mats)
	case "tower":
		mclmfBuildTower(cfg, rng, mats)
	}

	allSubs := []*mclmfSubmesh{
		mats.steelRed,
		mats.steelBlue,
		mats.steelYellow,
		mats.galvanized,
		mats.cedar,
		mats.rope,
		mats.hold,
		mats.mulch,
	}

	// Ground cleanly onto y = 0.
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

	type mclmfMatSpec struct {
		name  string
		mesh  *mclmfSubmesh
		color [3]float64
		rough float32
		metal float32
	}

	specs := []mclmfMatSpec{
		{name: "climbingframe_steel_red", mesh: mats.steelRed, color: [3]float64{0.72, 0.12, 0.11}, rough: 0.34, metal: 0.25},
		{name: "climbingframe_steel_blue", mesh: mats.steelBlue, color: [3]float64{0.10, 0.30, 0.66}, rough: 0.34, metal: 0.25},
		{name: "climbingframe_steel_yellow", mesh: mats.steelYellow, color: [3]float64{0.86, 0.66, 0.08}, rough: 0.36, metal: 0.22},
		{name: "climbingframe_galvanized", mesh: mats.galvanized, color: [3]float64{0.64, 0.67, 0.70}, rough: 0.28, metal: 0.90},
		{name: "climbingframe_cedar", mesh: mats.cedar, color: [3]float64{0.44, 0.27, 0.15}, rough: 0.78, metal: 0.02},
		{name: "climbingframe_rope", mesh: mats.rope, color: [3]float64{0.74, 0.64, 0.44}, rough: 0.86, metal: 0.02},
		{name: "climbingframe_hold", mesh: mats.hold, color: [3]float64{0.14, 0.60, 0.24}, rough: 0.62, metal: 0.04},
		{name: "climbingframe_mulch", mesh: mats.mulch, color: [3]float64{0.18, 0.16, 0.15}, rough: 0.92, metal: 0.02},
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
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("climbingframe")
	if err := root.AddChild(node); err != nil {
		return nil, mclmfReport{}, fmt.Errorf("gen mesh climbingframe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"climbingframe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "climbingframe",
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

	rep := mclmfReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Rungs:     cfg.rungs,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mclmfCleanVec3(bMin),
		BoundsMax: mclmfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mclmfWriteGLB(outPath string, opts mclmfOptions) (mclmfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclmfReport{}, errors.New("gen mesh climbingframe: output path is required")
	}

	built, rep, err := mclmfBuild(opts)
	if err != nil {
		return mclmfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclmfReport{}, fmt.Errorf("gen mesh climbingframe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclmfReport{}, fmt.Errorf("gen mesh climbingframe: mkdir: %w", err)
	}
	if err := mclmfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclmfReport{}, fmt.Errorf("gen mesh climbingframe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style Builders ---

// mclmfBuildDome builds a classic playground geodesic hemisphere jungle-gym
// climbing dome with triangulated powder-coated steel tubular struts, bolted
// galvanized hub discs, molded climbing-grip holds, and a safety-tile pad.
func mclmfBuildDome(cfg mclmfNormalizedOpts, rng *mclmfRNG, m *mclmfMaterials) {
	padH := 0.045
	rx := cfg.width * 0.46
	rz := cfg.depth * 0.46
	domeH := math.Max(cfg.height-padH, 0.4)

	// Grounded safety-tile footing pad (octadecagonal plinth matching footprint).
	padSegs := 24
	padR := math.Max(cfg.width, cfg.depth) * 0.50
	m.mulch.addEllipticalPrism([3]float64{0, 0, 0}, [3]float64{0, padH, 0}, cfg.width*0.50, cfg.depth*0.50, padSegs)
	// Raised beveled safety curb around the mulch pad.
	curbR := padR * 0.025
	if curbR < 0.025 {
		curbR = 0.025
	}
	for i := 0; i < padSegs; i++ {
		a0 := float64(i) * (2 * math.Pi / float64(padSegs))
		a1 := float64(i+1) * (2 * math.Pi / float64(padSegs))
		p0 := [3]float64{math.Cos(a0) * cfg.width * 0.495, padH, math.Sin(a0) * cfg.depth * 0.495}
		p1 := [3]float64{math.Cos(a1) * cfg.width * 0.495, padH, math.Sin(a1) * cfg.depth * 0.495}
		m.mulch.addBeam(p0, p1, curbR*1.4, curbR)
	}

	// Geodesic dome ring layout scaled by -rungs.
	baseSides := cfg.rungs + 2
	if baseSides < 6 {
		baseSides = 6
	}
	if baseSides > 18 {
		baseSides = 18
	}
	midSides := baseSides
	upperSides := baseSides / 2
	if upperSides < 5 {
		upperSides = 5
	}

	// Four elevation bands: ground ring (0 deg), lower ring (30 deg), upper ring (62 deg), apex (90 deg).
	ring0 := make([][3]float64, baseSides)
	ring1 := make([][3]float64, midSides)
	ring2 := make([][3]float64, upperSides)
	apex := [3]float64{0, padH + domeH, 0}

	lat1 := 30.0 * math.Pi / 180.0
	lat2 := 62.0 * math.Pi / 180.0

	for i := 0; i < baseSides; i++ {
		ang := float64(i) * (2 * math.Pi / float64(baseSides))
		ring0[i] = [3]float64{math.Cos(ang) * rx, padH + 0.02, math.Sin(ang) * rz}
	}
	for i := 0; i < midSides; i++ {
		ang := (float64(i) + 0.5) * (2 * math.Pi / float64(midSides))
		ring1[i] = [3]float64{
			math.Cos(ang) * rx * math.Cos(lat1),
			padH + domeH*math.Sin(lat1),
			math.Sin(ang) * rz * math.Cos(lat1),
		}
	}
	for i := 0; i < upperSides; i++ {
		ang := float64(i) * (2 * math.Pi / float64(upperSides))
		ring2[i] = [3]float64{
			math.Cos(ang) * rx * math.Cos(lat2),
			padH + domeH*math.Sin(lat2),
			math.Sin(ang) * rz * math.Cos(lat2),
		}
	}

	palette := []*mclmfSubmesh{m.steelRed, m.steelBlue, m.steelYellow}
	colorShift := int(rng.nextUint64() % 3)
	pickColor := func(idx int) *mclmfSubmesh {
		return palette[(idx+colorShift)%len(palette)]
	}

	tubeR := math.Min(math.Min(cfg.width, cfg.depth), cfg.height) * 0.014
	if tubeR < 0.018 {
		tubeR = 0.018
	}
	if tubeR > 0.042 {
		tubeR = 0.042
	}
	tubeSegs := 8

	addStrut := func(sub *mclmfSubmesh, a, b [3]float64) {
		sub.addCylinder(a, b, tubeR, tubeR, tubeSegs, false, false)
	}

	addHub := func(pt [3]float64, radialDir [3]float64) {
		n := mclmfNorm3(radialDir)
		hubR := tubeR * 2.15
		hubT := tubeR * 0.95
		p0 := mclmfAdd3(pt, mclmfScale3(n, -hubT*0.5))
		p1 := mclmfAdd3(pt, mclmfScale3(n, hubT*0.5))
		m.galvanized.addCylinder(p0, p1, hubR, hubR, 10, true, true)
		// Central carriage bolt dome on outside of hub disc.
		b0 := p1
		b1 := mclmfAdd3(p1, mclmfScale3(n, tubeR*0.65))
		m.galvanized.addCylinder(b0, b1, tubeR*0.75, tubeR*0.45, 6, true, true)
	}

	center := [3]float64{0, padH, 0}

	// Base ring struts, ground anchor plates, and hubs.
	for i := 0; i < baseSides; i++ {
		next := (i + 1) % baseSides
		addStrut(pickColor(0), ring0[i], ring0[next])
		// Ground anchor flange and bolt.
		footBot := [3]float64{ring0[i][0], padH, ring0[i][2]}
		footTop := [3]float64{ring0[i][0], padH + 0.035, ring0[i][2]}
		m.galvanized.addCylinder(footBot, footTop, tubeR*2.4, tubeR*2.0, 8, true, true)
		addHub(ring0[i], mclmfSub3(ring0[i], center))
	}

	// Lower triangulated band: ring0 <-> ring1, plus ring1 horizontal loop.
	for i := 0; i < baseSides; i++ {
		next := (i + 1) % baseSides
		addStrut(pickColor(1), ring0[i], ring1[i])
		addStrut(pickColor(2), ring0[next], ring1[i])
		addStrut(pickColor(1), ring1[i], ring1[next])
		addHub(ring1[i], mclmfSub3(ring1[i], center))

		// Molded rock-climbing grip sleeve clamped onto alternating lower diagonals.
		if (i+colorShift)%2 == 0 {
			gripCenter := mclmfLerp3(ring0[i], ring1[i], 0.45+0.15*rng.float64())
			dir := mclmfNorm3(mclmfSub3(ring1[i], ring0[i]))
			out := mclmfNorm3(mclmfSub3(gripCenter, center))
			side := mclmfNorm3(mclmfCross3(dir, out))
			out = mclmfNorm3(mclmfCross3(side, dir))
			m.hold.addOrientedBox(
				mclmfAdd3(gripCenter, mclmfScale3(out, tubeR*0.9)),
				side, dir, out,
				[3]float64{tubeR * 2.8, tubeR * 4.2, tubeR * 2.2},
			)
		}
	}

	// Upper triangulated band: ring1 <-> ring2, plus ring2 horizontal loop.
	for i := 0; i < upperSides; i++ {
		next := (i + 1) % upperSides
		addStrut(pickColor(2), ring2[i], ring2[next])
		addHub(ring2[i], mclmfSub3(ring2[i], center))

		// Connect each ring2 vertex to its nearest ring1 neighbors for clean triangulation.
		ang2 := float64(i) * (2 * math.Pi / float64(upperSides))
		// Find closest ring1 index.
		bestIdx := 0
		bestDist := math.Inf(1)
		for j := 0; j < midSides; j++ {
			ang1 := (float64(j) + 0.5) * (2 * math.Pi / float64(midSides))
			d := math.Abs(math.Atan2(math.Sin(ang1-ang2), math.Cos(ang1-ang2)))
			if d < bestDist {
				bestDist = d
				bestIdx = j
			}
		}
		prevIdx := (bestIdx - 1 + midSides) % midSides
		nextIdx := (bestIdx + 1) % midSides
		addStrut(pickColor(0), ring1[prevIdx], ring2[i])
		addStrut(pickColor(1), ring1[bestIdx], ring2[i])
		addStrut(pickColor(2), ring1[nextIdx], ring2[i])
	}

	// Crown struts from ring2 to apex.
	for i := 0; i < upperSides; i++ {
		addStrut(pickColor(i), ring2[i], apex)
	}
	addHub(apex, [3]float64{0, 1, 0})
}

// mclmfBuildMonkeyBars builds a classic schoolyard arched steel horizontal
// monkey-bar ladder frame with twin vertical access ladders, curved overhead
// rung bridge, lateral stabilizer outriggers, and a side fireman's sliding pole.
func mclmfBuildMonkeyBars(cfg mclmfNormalizedOpts, rng *mclmfRNG, m *mclmfMaterials) {
	padH := 0.045
	// Safety mulch mat spanning footprint.
	m.mulch.addBox([3]float64{0, padH * 0.5, 0}, [3]float64{cfg.width, padH, cfg.depth})

	spanX := cfg.width * 0.80
	halfX := spanX * 0.5
	ladderW := math.Min(cfg.depth*0.38, 0.92)
	if ladderW < 0.42 {
		ladderW = 0.42
	}
	halfZ := ladderW * 0.5

	// Overhead arch rises from eaveY at the ladder tops to crownY at x = 0.
	crownY := cfg.height
	archRise := math.Min(cfg.height*0.14, 0.34)
	eaveY := math.Max(crownY-archRise, padH+0.9)

	postR := math.Min(cfg.height, cfg.width) * 0.016
	if postR < 0.022 {
		postR = 0.022
	}
	if postR > 0.046 {
		postR = 0.046
	}
	rungR := postR * 0.68
	segs := 10

	// Twin vertical access ladders at x = -halfX and x = +halfX.
	ladderRungs := cfg.rungs / 2
	if ladderRungs < 3 {
		ladderRungs = 3
	}
	if ladderRungs > 10 {
		ladderRungs = 10
	}

	for _, sx := range []float64{-1, 1} {
		x := sx * halfX
		for _, sz := range []float64{-1, 1} {
			z := sz * halfZ
			bot := [3]float64{x, padH, z}
			top := [3]float64{x, eaveY, z}
			m.steelBlue.addCylinder(bot, top, postR, postR, segs, true, true)
			// Galvanized anchor base flange and top elbow collar.
			m.galvanized.addCylinder([3]float64{x, padH, z}, [3]float64{x, padH + 0.03, z}, postR*2.1, postR*1.9, 8, true, true)
			m.galvanized.addCylinder([3]float64{x, eaveY - 0.04, z}, [3]float64{x, eaveY + 0.04, z}, postR*1.28, postR*1.28, segs, true, true)

			// Lateral A-frame stabilizer outrigger leg on outer Z side.
			outZ := sz * math.Min(cfg.depth*0.44, halfZ+0.55)
			foot := [3]float64{x, padH, outZ}
			attach := [3]float64{x, padH + (eaveY-padH)*0.72, z}
			m.steelYellow.addCylinder(foot, attach, postR*0.82, postR*0.82, 8, true, true)
			m.galvanized.addCylinder(foot, [3]float64{x, padH + 0.025, outZ}, postR*1.7, postR*1.5, 8, true, true)
		}

		// Horizontal galvanized ladder rungs on each end ladder.
		for r := 1; r <= ladderRungs; r++ {
			t := float64(r) / float64(ladderRungs+1)
			ry := padH + t*(eaveY-padH)
			p0 := [3]float64{x, ry, -halfZ}
			p1 := [3]float64{x, ry, halfZ}
			m.galvanized.addCylinder(p0, p1, rungR, rungR, 8, false, false)
			// Grip sleeve in center of every second ladder rung.
			if r%2 == 0 {
				m.hold.addCylinder([3]float64{x, ry, -halfZ * 0.35}, [3]float64{x, ry, halfZ * 0.35}, rungR*1.22, rungR*1.22, 8, true, true)
			}
		}
	}

	// Curved arched overhead side rails spanning from -halfX to +halfX.
	archY := func(x float64) float64 {
		u := x / halfX // -1..1
		return eaveY + archRise*(1.0-u*u)
	}

	archSegs := 14
	for _, sz := range []float64{-1, 1} {
		z := sz * halfZ
		for i := 0; i < archSegs; i++ {
			t0 := float64(i) / float64(archSegs)
			t1 := float64(i+1) / float64(archSegs)
			x0 := -halfX + t0*spanX
			x1 := -halfX + t1*spanX
			p0 := [3]float64{x0, archY(x0), z}
			p1 := [3]float64{x1, archY(x1), z}
			m.steelRed.addCylinder(p0, p1, postR*0.95, postR*0.95, segs, false, false)
		}
	}

	// Overhead monkey-bar rungs (-rungs count).
	for i := 0; i < cfg.rungs; i++ {
		t := float64(i+1) / float64(cfg.rungs+1)
		x := -halfX + t*spanX
		y := archY(x)
		p0 := [3]float64{x, y, -halfZ}
		p1 := [3]float64{x, y, halfZ}
		m.galvanized.addCylinder(p0, p1, rungR, rungR, 8, false, false)
		// End mounting collars.
		m.steelYellow.addCylinder([3]float64{x, y, -halfZ - postR*0.4}, [3]float64{x, y, -halfZ + postR*0.9}, rungR*1.45, rungR*1.45, 8, true, true)
		m.steelYellow.addCylinder([3]float64{x, y, halfZ - postR*0.9}, [3]float64{x, y, halfZ + postR*0.4}, rungR*1.45, rungR*1.45, 8, true, true)
	}

	// Side fireman's sliding pole mounted off the +X/+Z corner.
	poleSide := 1.0
	if rng.nextUint64()%2 == 1 {
		poleSide = -1.0
	}
	poleX := poleSide * (halfX - 0.12)
	poleZ := math.Min(cfg.depth*0.44, halfZ+0.52)
	poleTopY := eaveY + 0.10
	m.galvanized.addCylinder([3]float64{poleX, padH, poleZ}, [3]float64{poleX, poleTopY, poleZ}, postR*1.05, postR*1.05, 12, true, true)
	// Base flange and rubber bumper collar on the fireman's pole.
	m.galvanized.addCylinder([3]float64{poleX, padH, poleZ}, [3]float64{poleX, padH + 0.035, poleZ}, postR*2.2, postR*2.0, 10, true, true)
	m.hold.addCylinder([3]float64{poleX, padH + 0.035, poleZ}, [3]float64{poleX, padH + 0.14, poleZ}, postR*1.55, postR*1.45, 10, true, true)

	// Curved overhead bracket arm joining the fireman's pole top to the main frame.
	armStart := [3]float64{poleX, eaveY, halfZ}
	armMid := [3]float64{poleX, poleTopY + 0.06, (halfZ + poleZ) * 0.5}
	armEnd := [3]float64{poleX, poleTopY, poleZ}
	m.steelYellow.addCylinder(armStart, armMid, postR*0.80, postR*0.80, 8, true, true)
	m.steelYellow.addCylinder(armMid, armEnd, postR*0.80, postR*0.80, 8, true, true)
}

// mclmfBuildTower builds an adventure-park timber climbing fort tower with an
// elevated slatted cedar deck, pitched gable roof, angled braided rope-cargo
// net climbing wall, and colorful molded rock-hold scramble panel.
func mclmfBuildTower(cfg mclmfNormalizedOpts, rng *mclmfRNG, m *mclmfMaterials) {
	padH := 0.045
	// Rubberized safety footing pad covering tower and angled climbing aprons.
	m.mulch.addBox([3]float64{0, padH * 0.5, 0}, [3]float64{cfg.width, padH, cfg.depth})

	towerW := cfg.width * 0.44
	towerD := cfg.depth * 0.50
	halfTW := towerW * 0.5
	halfTD := towerD * 0.5

	deckY := padH + (cfg.height-padH)*0.48
	eaveY := padH + (cfg.height-padH)*0.82
	ridgeY := cfg.height

	postW := math.Min(towerW, towerD) * 0.085
	if postW < 0.08 {
		postW = 0.08
	}
	if postW > 0.16 {
		postW = 0.16
	}

	// Four cedar corner posts with galvanized steel post-shoe anchors.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfTW - postW*0.5)
			pz := sz * (halfTD - postW*0.5)
			m.cedar.addBox([3]float64{px, (padH + eaveY) * 0.5, pz}, [3]float64{postW, eaveY - padH, postW})
			// Galvanized post-shoe bracket at base.
			m.galvanized.addBox([3]float64{px, padH + 0.07, pz}, [3]float64{postW * 1.22, 0.14, postW * 1.22})
			// Galvanized corner L-bracket under deck joist.
			m.galvanized.addBox([3]float64{px, deckY - 0.08, pz}, [3]float64{postW * 1.18, 0.09, postW * 1.18})
		}
	}

	// Rim joists supporting the elevated deck.
	joistH := 0.11
	for _, sz := range []float64{-1, 1} {
		m.cedar.addBox([3]float64{0, deckY - joistH*0.5, sz * (halfTD - postW*0.5)}, [3]float64{towerW, joistH, postW * 0.8})
	}
	for _, sx := range []float64{-1, 1} {
		m.cedar.addBox([3]float64{sx * (halfTW - postW*0.5), deckY - joistH*0.5, 0}, [3]float64{postW * 0.8, joistH, towerD})
	}

	// Slatted cedar plank platform deck.
	plankCount := 7
	plankT := 0.036
	plankGap := 0.012
	plankSpan := (towerD - float64(plankCount-1)*plankGap) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -halfTD + plankSpan*0.5 + float64(i)*(plankSpan+plankGap)
		m.cedar.addBox([3]float64{0, deckY + plankT*0.5, pz}, [3]float64{towerW + 0.04, plankT, plankSpan})
	}

	// Safety balustrade railings on back (-Z) and front (+Z) sides (leaving -X and +X open for climbing walls).
	railH := math.Min((eaveY-deckY)*0.58, 0.72)
	railTopY := deckY + plankT + railH
	railMidY := deckY + plankT + railH*0.48
	for _, sz := range []float64{-1, 1} {
		rz := sz * (halfTD - postW*0.5)
		m.cedar.addBox([3]float64{0, railTopY, rz}, [3]float64{towerW, 0.055, 0.065})
		m.cedar.addBox([3]float64{0, railMidY, rz}, [3]float64{towerW - postW*1.6, 0.042, 0.045})
		balusters := 5
		for b := 1; b <= balusters; b++ {
			t := float64(b) / float64(balusters+1)
			bx := -halfTW + postW + t*(towerW-2*postW)
			m.cedar.addBox([3]float64{bx, deckY + plankT + railH*0.5, rz}, [3]float64{0.042, railH, 0.038})
		}
	}

	// Pitched gable roof with ridge beam and sloped cedar roof panels.
	overhangX := 0.16
	overhangZ := 0.14
	roofHalfW := halfTW + overhangX
	roofLen := towerD + overhangZ*2
	m.cedar.addBox([3]float64{0, ridgeY - 0.04, 0}, [3]float64{0.08, 0.08, roofLen})

	// Left and right sloped roof faces.
	for _, sx := range []float64{-1, 1} {
		ridgePt := [3]float64{0, ridgeY, 0}
		eavePt := [3]float64{sx * roofHalfW, eaveY, 0}
		slopeVec := mclmfSub3(eavePt, ridgePt)
		slopeLen := mclmfLen3(slopeVec)
		slopeDir := mclmfNorm3(slopeVec)
		roofNormal := mclmfNorm3(mclmfCross3([3]float64{0, 0, sx}, slopeDir))
		if roofNormal[1] < 0 {
			roofNormal = mclmfScale3(roofNormal, -1)
		}
		fwd := [3]float64{0, 0, 1}
		right := mclmfNorm3(mclmfCross3(roofNormal, fwd))
		mid := mclmfLerp3(ridgePt, eavePt, 0.5)
		m.cedar.addOrientedBox(mid, right, roofNormal, fwd, [3]float64{slopeLen, 0.055, roofLen})
	}
	// Gable end triangular fascia boards at -Z and +Z.
	for _, sz := range []float64{-1, 1} {
		gz := sz * (halfTD - postW*0.4)
		m.cedar.addBeam([3]float64{-halfTW, eaveY, gz}, [3]float64{0, ridgeY - 0.03, gz}, 0.05, 0.07)
		m.cedar.addBeam([3]float64{halfTW, eaveY, gz}, [3]float64{0, ridgeY - 0.03, gz}, 0.05, 0.07)
		m.cedar.addBeam([3]float64{-halfTW, eaveY, gz}, [3]float64{halfTW, eaveY, gz}, 0.05, 0.07)
	}
	// Roof ridge accent cap / flag pennant in red steel.
	m.steelRed.addBox([3]float64{0, ridgeY + 0.02, 0}, [3]float64{0.10, 0.04, roofLen + 0.02})

	// Angled braided rope-cargo net wall on the -X side.
	netBotX := -cfg.width * 0.46
	netTopX := -halfTW
	netHalfZ := halfTD * 0.82
	netBotY := padH + 0.04
	netTopY := deckY + 0.02

	// Timber side stringers and ground anchor beam for rope net.
	for _, sz := range []float64{-1, 1} {
		pBot := [3]float64{netBotX, netBotY, sz * netHalfZ}
		pTop := [3]float64{netTopX, netTopY, sz * netHalfZ}
		m.cedar.addBeam(pBot, pTop, 0.075, 0.09)
		m.galvanized.addBox(pBot, [3]float64{0.11, 0.09, 0.11})
	}
	m.cedar.addBeam([3]float64{netBotX, netBotY, -netHalfZ}, [3]float64{netBotX, netBotY, netHalfZ}, 0.08, 0.08)

	ropeR := 0.014
	warpCount := 4
	if cfg.rungs >= 10 {
		warpCount = 5
	}
	// Vertical/sloped warp ropes.
	for w := 1; w <= warpCount; w++ {
		tz := float64(w) / float64(warpCount+1)
		z := -netHalfZ + tz*(2*netHalfZ)
		pBot := [3]float64{netBotX, netBotY, z}
		pTop := [3]float64{netTopX, netTopY, z}
		m.rope.addCylinder(pBot, pTop, ropeR, ropeR, 6, false, false)
	}
	// Horizontal weft ropes (-rungs count) and molded connector knots at intersections.
	for r := 1; r <= cfg.rungs; r++ {
		tr := float64(r) / float64(cfg.rungs+1)
		rx := netBotX + tr*(netTopX-netBotX)
		ry := netBotY + tr*(netTopY-netBotY)
		m.rope.addCylinder([3]float64{rx, ry, -netHalfZ}, [3]float64{rx, ry, netHalfZ}, ropeR, ropeR, 6, false, false)
		for w := 1; w <= warpCount; w++ {
			tz := float64(w) / float64(warpCount+1)
			z := -netHalfZ + tz*(2*netHalfZ)
			m.steelYellow.addBox([3]float64{rx, ry, z}, [3]float64{ropeR * 2.8, ropeR * 2.8, ropeR * 2.8})
		}
	}

	// Angled rock-climbing scramble panel on the +X side.
	wallBotX := cfg.width * 0.46
	wallTopX := halfTW
	wallHalfZ := halfTD * 0.82
	wallBotY := padH + 0.02
	wallTopY := deckY + 0.02

	wallBot := [3]float64{wallBotX, wallBotY, 0}
	wallTop := [3]float64{wallTopX, wallTopY, 0}
	wallVec := mclmfSub3(wallTop, wallBot)
	wallLen := mclmfLen3(wallVec)
	wallUp := mclmfNorm3(wallVec)
	wallFwd := [3]float64{0, 0, 1}
	wallOut := mclmfNorm3(mclmfCross3(wallUp, wallFwd))
	if wallOut[0] < 0 {
		wallOut = mclmfScale3(wallOut, -1)
	}
	wallMid := mclmfLerp3(wallBot, wallTop, 0.5)
	wallThick := 0.055
	// Ensure right-handed basis (right, up, fwd) where right x up = fwd.
	wallRight := mclmfNorm3(mclmfCross3(wallUp, wallFwd))
	m.cedar.addOrientedBox(wallMid, wallRight, wallUp, wallFwd, [3]float64{wallThick, wallLen, wallHalfZ * 2})

	// Blue powder-coated side steel trim rails along the scramble panel edges.
	for _, sz := range []float64{-1, 1} {
		p0 := [3]float64{wallBotX, wallBotY, sz * wallHalfZ}
		p1 := [3]float64{wallTopX, wallTopY, sz * wallHalfZ}
		m.steelBlue.addBeam(p0, p1, 0.055, 0.065)
	}

	// Molded colorful rock-climbing grip holds scattered deterministically across the scramble panel.
	holdPalette := []*mclmfSubmesh{m.hold, m.steelRed, m.steelBlue, m.steelYellow}
	holdCount := cfg.rungs * 2
	if holdCount < 8 {
		holdCount = 8
	}
	for i := 0; i < holdCount; i++ {
		// Stratified placement along panel height with seeded lateral jitter.
		tUp := (float64(i) + 0.35 + 0.3*rng.float64()) / float64(holdCount)
		if tUp < 0.08 {
			tUp = 0.08
		}
		if tUp > 0.92 {
			tUp = 0.92
		}
		lane := -0.78 + 1.56*rng.float64()
		basePt := mclmfLerp3(wallBot, wallTop, tUp)
		basePt[2] = lane * wallHalfZ
		holdPt := mclmfAdd3(basePt, mclmfScale3(wallOut, wallThick*0.5+0.025))

		hsx := 0.05 + 0.02*rng.float64()
		hsy := 0.07 + 0.04*rng.float64()
		hsz := 0.08 + 0.05*rng.float64()
		holdSub := holdPalette[int(rng.nextUint64()%uint64(len(holdPalette)))]
		holdSub.addOrientedBox(holdPt, wallRight, wallUp, wallFwd, [3]float64{hsx, hsy, hsz})
		// Galvanized recessed mounting bolt on each climbing hold.
		boltStart := mclmfAdd3(holdPt, mclmfScale3(wallOut, hsx*0.35))
		boltEnd := mclmfAdd3(holdPt, mclmfScale3(wallOut, hsx*0.55))
		m.galvanized.addCylinder(boltStart, boltEnd, 0.011, 0.011, 6, true, true)
	}
}

// --- Submesh Geometry Helpers ---

type mclmfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mclmfSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mclmfSub3(b, a)
	ac := mclmfSub3(c, a)
	n := mclmfCross3(ab, ac)
	l := mclmfLen3(n)
	if l < 1e-12 {
		return
	}
	n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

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

func (s *mclmfSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mclmfSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mclmfSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mclmfNorm3(right)
	u := mclmfNorm3(up)
	f := mclmfNorm3(fwd)
	// Ensure a right-handed basis (r x u == f) so all 6 box faces have outward normals.
	if mclmfDot3(mclmfCross3(r, u), f) < 0 {
		f = mclmfScale3(f, -1)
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
	// +Z face
	s.addQuad(c001, c101, c111, c011, uv00, uv10, uv11, uv01)
	// -Z face
	s.addQuad(c100, c000, c010, c110, uv00, uv10, uv11, uv01)
	// +X face
	s.addQuad(c101, c100, c110, c111, uv00, uv10, uv11, uv01)
	// -X face
	s.addQuad(c000, c001, c011, c010, uv00, uv10, uv11, uv01)
	// +Y face
	s.addQuad(c011, c111, c110, c010, uv00, uv10, uv11, uv01)
	// -Y face
	s.addQuad(c000, c100, c101, c001, uv00, uv10, uv11, uv01)
}

func (s *mclmfSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mclmfSub3(p1, p0)
	length := mclmfLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mclmfOrthoBasis(dir)
	mid := mclmfLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mclmfSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mclmfSub3(p1, p0)
	length := mclmfLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mclmfOrthoBasis(ax)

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

func (s *mclmfSubmesh) addEllipticalPrism(p0, p1 [3]float64, rx, rz float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	ringPt := func(base [3]float64, idx int) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		return [3]float64{
			base[0] + math.Cos(ang)*rx,
			base[1],
			base[2] + math.Sin(ang)*rz,
		}
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Reverse angular step so outward side normals face away from center (since +Y is up and cos/sin goes CW in XZ).
		a := ringPt(p0, i+1)
		b := ringPt(p0, i)
		c := ringPt(p1, i)
		d := ringPt(p1, i+1)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Bottom cap (-Y normal).
		s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		// Top cap (+Y normal).
		s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

// --- Math, PRNG, and IO Utilities ---

func mclmfAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mclmfSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mclmfScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mclmfLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mclmfDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mclmfCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mclmfLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mclmfNorm3(a [3]float64) [3]float64 {
	l := mclmfLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mclmfOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mclmfNorm3(mclmfCross3(ref, axis))
	v := mclmfNorm3(mclmfCross3(axis, u))
	return u, v
}

type mclmfRNG struct {
	state uint64
}

func mclmfNewRNG(seed int64) *mclmfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclmfRNG{state: s}
}

func (r *mclmfRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclmfRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mclmfCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclmfCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclmfCleanZero(v[0]), mclmfCleanZero(v[1]), mclmfCleanZero(v[2])}
}

func mclmfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshclimbingframe-*.tmp")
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
