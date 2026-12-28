package meshbo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbxrgDefaultStyle  = "championship"
	mbxrgDefaultRopes  = 4
	mbxrgDefaultSteps  = true
	mbxrgDefaultStools = true
	mbxrgDefaultSeed   = int64(1)

	mbxrgMinWidth  = 3.0
	mbxrgMaxWidth  = 12.0
	mbxrgMinDepth  = 3.0
	mbxrgMaxDepth  = 12.0
	mbxrgMinHeight = 0.25
	mbxrgMaxHeight = 2.0
	mbxrgMinRopes  = 2
	mbxrgMaxRopes  = 5
)

// mbxrgCommand builds the championship, gym and wooden-vintage styles of kiln gen mesh boxing, the models kiln gen mesh boxingring made before it was merged into boxing.
var mbxrgCommand = &clikit.Command{
	Name:   "meshboxing",
	Define: mbxrgDefine,
}

type mbxrgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Ropes  int
	Steps  bool
	Stools bool
	Seed   int64
}

type mbxrgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ropes     int        `json:"ropes"`
	Steps     bool       `json:"steps"`
	Stools    bool       `json:"stools"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbxrgResult struct {
	clikit.Result
	mbxrgReport
}

func mbxrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ropes   int
		steps   bool
		stools  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbxrgDefaultStyle, "boxing ring `style`: championship, gym, or vintage")
	fs.Float64Var(&width, "width", 0, "outer platform `width` in meters (0 uses style default; 3.0..12.0)")
	fs.Float64Var(&depth, "depth", 0, "outer platform `depth` in meters (0 uses style default; 3.0..12.0)")
	fs.Float64Var(&height, "height", 0, "canvas platform `height` in meters (0 uses style default; 0.25..2.0)")
	fs.IntVar(&ropes, "ropes", mbxrgDefaultRopes, "number of tension rope `strands` per side (2..5)")
	fs.BoolVar(&steps, "steps", mbxrgDefaultSteps, "include corner entry stairs")
	fs.BoolVar(&stools, "stools", mbxrgDefaultStools, "include corner fighter stools, bucket, and brass ringside bell")
	fs.Int64Var(&seed, "seed", mbxrgDefaultSeed, "deterministic PRNG `seed` for canvas ripple, skirt pleats, and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boxing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boxing needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbxrgValidStyle(style) {
			return clikit.Usagef("-style must be championship, gym, or vintage, got %q", style)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < mbxrgMinWidth || width > mbxrgMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mbxrgMinWidth, mbxrgMaxWidth, width)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbxrgMinDepth || depth > mbxrgMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mbxrgMinDepth, mbxrgMaxDepth, depth)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < mbxrgMinHeight || height > mbxrgMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", mbxrgMinHeight, mbxrgMaxHeight, height)
		}
		if ropes < mbxrgMinRopes || ropes > mbxrgMaxRopes {
			return clikit.Usagef("-ropes must be in [%d, %d], got %d", mbxrgMinRopes, mbxrgMaxRopes, ropes)
		}

		opts := mbxrgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Ropes:  ropes,
			Steps:  steps,
			Stools: stools,
			Seed:   seed,
		}

		rep, err := mbxrgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbxrgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboxing"},
			mbxrgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, ropes=%d, steps=%t, stools=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ropes, rep.Steps, rep.Stools,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbxrgValidStyle(style string) bool {
	switch style {
	case "championship", "gym", "vintage":
		return true
	default:
		return false
	}
}

func mbxrgResolveDims(opts mbxrgOptions) (w, d, h float64) {
	switch opts.Style {
	case "gym":
		w, d, h = 5.2, 5.2, 0.48
	case "vintage":
		w, d, h = 6.2, 6.2, 0.92
	default: // championship
		w, d, h = 6.8, 6.8, 1.05
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// ============================================================================
// Deterministic PRNG & color helpers (mbxrg* prefix)
// ============================================================================

type mbxrgRNG struct {
	state uint64
}

func mbxrgNewRNG(seed int64) *mbxrgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbxrgRNG{state: s}
}

func (r *mbxrgRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mbxrgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(1<<53)
}

func (r *mbxrgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mbxrgSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mbxrgRGBA(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mbxrgSRGBToLinear(r),
		Y: mbxrgSRGBToLinear(g),
		Z: mbxrgSRGBToLinear(b),
		W: float32(a),
	}
}

func mbxrgCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mbxrgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbxrgCleanFloat(v[0]), mbxrgCleanFloat(v[1]), mbxrgCleanFloat(v[2])}
}

// ============================================================================
// Procedural mesh builder & material slots
// ============================================================================

type mbxrgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbxrgBuilder struct {
	canvas   mbxrgSubmesh
	skirt    mbxrgSubmesh
	wood     mbxrgSubmesh
	steel    mbxrgSubmesh
	chrome   mbxrgSubmesh
	redPad   mbxrgSubmesh
	bluePad  mbxrgSubmesh
	whitePad mbxrgSubmesh
	hemp     mbxrgSubmesh
	rubber   mbxrgSubmesh
	brass    mbxrgSubmesh
	lamp     mbxrgSubmesh
	rng      *mbxrgRNG
}

type mbxrgMatSlot struct {
	name string
	mesh *mbxrgSubmesh
	mat  scenemodel.Material
}

type mbxrgLayout struct {
	width     float64
	depth     float64
	deckY     float64
	halfW     float64
	halfD     float64
	apron     float64
	ropeHalfW float64
	ropeHalfD float64
	postX     float64
	postZ     float64
	postAbove float64
	ropeMinY  float64
	ropeMaxY  float64
}

func mbxrgComputeLayout(style string, w, d, deckY float64) mbxrgLayout {
	apron := 0.56
	postAbove := 1.44
	ropeMinOff := 0.36
	ropeMaxOff := 1.28
	switch style {
	case "gym":
		apron = 0.42
		postAbove = 1.34
		ropeMinOff = 0.34
		ropeMaxOff = 1.20
	case "vintage":
		apron = 0.48
		postAbove = 1.46
		ropeMinOff = 0.38
		ropeMaxOff = 1.26
	}
	halfW := w * 0.5
	halfD := d * 0.5
	maxApron := math.Min(halfW, halfD) * 0.32
	if apron > maxApron {
		apron = maxApron
	}
	ropeHalfW := halfW - apron
	ropeHalfD := halfD - apron
	postInset := 0.16
	if postInset > apron*0.48 {
		postInset = apron * 0.48
	}
	return mbxrgLayout{
		width:     w,
		depth:     d,
		deckY:     deckY,
		halfW:     halfW,
		halfD:     halfD,
		apron:     apron,
		ropeHalfW: ropeHalfW,
		ropeHalfD: ropeHalfD,
		postX:     ropeHalfW + postInset,
		postZ:     ropeHalfD + postInset,
		postAbove: postAbove,
		ropeMinY:  deckY + ropeMinOff,
		ropeMaxY:  deckY + ropeMaxOff,
	}
}

func mbxrgBuildScene(opts mbxrgOptions) (*scenemodel.Built, mbxrgReport, error) {
	if !mbxrgValidStyle(opts.Style) {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: unsupported style %q", opts.Style)
	}
	if opts.Width != 0 && (math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mbxrgMinWidth || opts.Width > mbxrgMaxWidth) {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: invalid width %v", opts.Width)
	}
	if opts.Depth != 0 && (math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mbxrgMinDepth || opts.Depth > mbxrgMaxDepth) {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: invalid depth %v", opts.Depth)
	}
	if opts.Height != 0 && (math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mbxrgMinHeight || opts.Height > mbxrgMaxHeight) {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: invalid height %v", opts.Height)
	}
	if opts.Ropes < mbxrgMinRopes || opts.Ropes > mbxrgMaxRopes {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: invalid ropes %d", opts.Ropes)
	}

	w, d, h := mbxrgResolveDims(opts)
	lay := mbxrgComputeLayout(opts.Style, w, d, h)

	b := &mbxrgBuilder{
		rng: mbxrgNewRNG(opts.Seed),
	}

	// 1. Platform underframe, skirt/fascia, and taut canvas mat.
	switch opts.Style {
	case "gym":
		mbxrgBuildGymPlatform(b, lay)
	case "vintage":
		mbxrgBuildVintagePlatform(b, lay)
	default:
		mbxrgBuildChampionshipPlatform(b, lay)
	}
	mbxrgBuildCanvasMat(b, lay, opts.Style)

	// 2. Corner steel/iron posts, padded corner cushions, turnbuckles, ropes, and spacers.
	mbxrgBuildCornerPosts(b, lay, opts.Style)
	mbxrgBuildCornerCushions(b, lay, opts.Style)
	mbxrgBuildRopesAndTurnbuckles(b, lay, opts.Style, opts.Ropes)

	// 3. Vintage overhead riveted steel spotlight truss & enamel ring lamps.
	if opts.Style == "vintage" {
		mbxrgBuildVintageSpotlightTruss(b, lay)
	}

	// 4. Optional corner entry stairs.
	if opts.Steps {
		mbxrgBuildEntryStairs(b, lay, opts.Style)
	}

	// 5. Optional corner fighter stools, spit bucket, and brass ringside bell.
	if opts.Stools {
		mbxrgBuildCornerStoolsAndBell(b, lay, opts.Style)
	}

	allMeshes := []*mbxrgSubmesh{
		&b.canvas, &b.skirt, &b.wood, &b.steel, &b.chrome,
		&b.redPad, &b.bluePad, &b.whitePad, &b.hemp, &b.rubber,
		&b.brass, &b.lamp,
	}

	// Ground strictly on y = 0.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mbxrgReport{}, errors.New("gen mesh boxing: builder produced empty geometry")
	}
	shiftY := float32(minY)
	if math.Abs(minY) > 1e-9 {
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shiftY
			}
		}
	}

	slots := mbxrgMaterials(b, opts.Style)
	parts := make([]scenemodel.Part, 0, len(slots))
	usedMats := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		usedMats = append(usedMats, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boxing_ring")
	if err := root.AddChild(node); err != nil {
		return nil, mbxrgReport{}, fmt.Errorf("gen mesh boxing: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boxing_ring": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boxing_ring",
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

	rep := mbxrgReport{
		Style:     opts.Style,
		Width:     mbxrgCleanFloat(w),
		Depth:     mbxrgCleanFloat(d),
		Height:    mbxrgCleanFloat(h),
		Ropes:     opts.Ropes,
		Steps:     opts.Steps,
		Stools:    opts.Stools,
		Seed:      opts.Seed,
		Materials: usedMats,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbxrgCleanVec3(bMin),
		BoundsMax: mbxrgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbxrgWriteGLB(outPath string, opts mbxrgOptions) (mbxrgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbxrgReport{}, errors.New("gen mesh boxing: empty output path")
	}
	built, rep, err := mbxrgBuildScene(opts)
	if err != nil {
		return mbxrgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbxrgReport{}, fmt.Errorf("gen mesh boxing: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbxrgReport{}, fmt.Errorf("gen mesh boxing: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return mbxrgReport{}, fmt.Errorf("gen mesh boxing: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbxrgMaterials(b *mbxrgBuilder, style string) []mbxrgMatSlot {
	canvasMat := scenemodel.Material{
		Name:      "canvas",
		BaseColor: mbxrgRGBA(0.84, 0.87, 0.90, 1.0),
		Metallic:  0.0,
		Roughness: 0.84,
	}
	skirtMat := scenemodel.Material{
		Name:        "skirt",
		DoubleSided: true,
		BaseColor:   mbxrgRGBA(0.08, 0.13, 0.24, 1.0),
		Metallic:    0.0,
		Roughness:   0.86,
	}
	woodMat := scenemodel.Material{
		Name:      "wood",
		BaseColor: mbxrgRGBA(0.42, 0.27, 0.15, 1.0),
		Metallic:  0.0,
		Roughness: 0.72,
	}
	steelMat := scenemodel.Material{
		Name:      "steel",
		BaseColor: mbxrgRGBA(0.20, 0.22, 0.25, 1.0),
		Metallic:  0.84,
		Roughness: 0.36,
	}
	chromeMat := scenemodel.Material{
		Name:      "chrome",
		BaseColor: mbxrgRGBA(0.86, 0.88, 0.91, 1.0),
		Metallic:  0.94,
		Roughness: 0.16,
	}
	redPadMat := scenemodel.Material{
		Name:               "red_pad",
		BaseColor:          mbxrgRGBA(0.76, 0.12, 0.12, 1.0),
		Metallic:           0.04,
		Roughness:          0.42,
		Clearcoat:          0.18,
		ClearcoatRoughness: 0.35,
	}
	bluePadMat := scenemodel.Material{
		Name:               "blue_pad",
		BaseColor:          mbxrgRGBA(0.11, 0.28, 0.72, 1.0),
		Metallic:           0.04,
		Roughness:          0.42,
		Clearcoat:          0.18,
		ClearcoatRoughness: 0.35,
	}
	whitePadMat := scenemodel.Material{
		Name:      "white_pad",
		BaseColor: mbxrgRGBA(0.92, 0.92, 0.91, 1.0),
		Metallic:  0.02,
		Roughness: 0.50,
	}
	hempMat := scenemodel.Material{
		Name:      "hemp_rope",
		BaseColor: mbxrgRGBA(0.66, 0.54, 0.36, 1.0),
		Metallic:  0.0,
		Roughness: 0.92,
	}
	rubberMat := scenemodel.Material{
		Name:      "rubber",
		BaseColor: mbxrgRGBA(0.10, 0.10, 0.11, 1.0),
		Metallic:  0.02,
		Roughness: 0.88,
	}
	brassMat := scenemodel.Material{
		Name:      "brass",
		BaseColor: mbxrgRGBA(0.84, 0.66, 0.24, 1.0),
		Metallic:  0.92,
		Roughness: 0.22,
	}
	lampMat := scenemodel.Material{
		Name:      "lamp_glow",
		BaseColor: mbxrgRGBA(1.0, 0.92, 0.72, 1.0),
		Metallic:  0.0,
		Roughness: 0.15,
		Emissive:  math3d.Vec3{X: 2.6, Y: 2.0, Z: 1.1},
	}

	switch style {
	case "gym":
		canvasMat.BaseColor = mbxrgRGBA(0.86, 0.83, 0.76, 1.0)
		canvasMat.Roughness = 0.88
		skirtMat.BaseColor = mbxrgRGBA(0.24, 0.25, 0.27, 1.0)
		woodMat.BaseColor = mbxrgRGBA(0.55, 0.39, 0.22, 1.0)
		steelMat.BaseColor = mbxrgRGBA(0.26, 0.29, 0.32, 1.0)
		steelMat.Roughness = 0.44
		redPadMat.BaseColor = mbxrgRGBA(0.68, 0.15, 0.14, 1.0)
		bluePadMat.BaseColor = mbxrgRGBA(0.14, 0.26, 0.56, 1.0)
	case "vintage":
		canvasMat.BaseColor = mbxrgRGBA(0.79, 0.73, 0.61, 1.0)
		canvasMat.Roughness = 0.92
		skirtMat.BaseColor = mbxrgRGBA(0.22, 0.14, 0.09, 1.0)
		skirtMat.Roughness = 0.80
		woodMat.BaseColor = mbxrgRGBA(0.32, 0.20, 0.11, 1.0)
		woodMat.Roughness = 0.78
		steelMat.BaseColor = mbxrgRGBA(0.14, 0.14, 0.15, 1.0)
		steelMat.Metallic = 0.80
		steelMat.Roughness = 0.50
		chromeMat.BaseColor = mbxrgRGBA(0.56, 0.55, 0.52, 1.0)
		chromeMat.Roughness = 0.38
		redPadMat.BaseColor = mbxrgRGBA(0.54, 0.14, 0.12, 1.0)
		redPadMat.Roughness = 0.62
		bluePadMat.BaseColor = mbxrgRGBA(0.14, 0.22, 0.42, 1.0)
		bluePadMat.Roughness = 0.62
		whitePadMat.BaseColor = mbxrgRGBA(0.78, 0.74, 0.66, 1.0)
		whitePadMat.Roughness = 0.70
	}

	return []mbxrgMatSlot{
		{name: "canvas", mesh: &b.canvas, mat: canvasMat},
		{name: "skirt", mesh: &b.skirt, mat: skirtMat},
		{name: "wood", mesh: &b.wood, mat: woodMat},
		{name: "steel", mesh: &b.steel, mat: steelMat},
		{name: "chrome", mesh: &b.chrome, mat: chromeMat},
		{name: "red_pad", mesh: &b.redPad, mat: redPadMat},
		{name: "blue_pad", mesh: &b.bluePad, mat: bluePadMat},
		{name: "white_pad", mesh: &b.whitePad, mat: whitePadMat},
		{name: "hemp_rope", mesh: &b.hemp, mat: hempMat},
		{name: "rubber", mesh: &b.rubber, mat: rubberMat},
		{name: "brass", mesh: &b.brass, mat: brassMat},
		{name: "lamp_glow", mesh: &b.lamp, mat: lampMat},
	}
}

// ============================================================================
// Style Platform Builders
// ============================================================================

func mbxrgBuildChampionshipPlatform(b *mbxrgBuilder, lay mbxrgLayout) {
	// Recessed steel support legs and perimeter underframe beams.
	frameInset := 0.24
	fw := lay.halfW - frameInset
	fd := lay.halfD - frameInset
	legPos := [][2]float64{
		{-fw, -fd}, {0, -fd}, {fw, -fd},
		{-fw, 0}, {0, 0}, {fw, 0},
		{-fw, fd}, {0, fd}, {fw, fd},
	}
	for _, lp := range legPos {
		mbxrgAddBox(&b.steel, lp[0], 0, lp[1], 0.11, lay.deckY-0.06, 0.11)
		mbxrgAddBox(&b.rubber, lp[0], 0, lp[1], 0.15, 0.025, 0.15)
	}
	// Perimeter structural steel rim just beneath canvas.
	mbxrgAddBox(&b.steel, 0, lay.deckY-0.14, 0, lay.width-0.10, 0.10, lay.depth-0.10)

	// Draped pleated apron skirt wrapping all 4 sides.
	skirtTop := lay.deckY - 0.04
	skirtBot := 0.02
	pleatAmp := 0.022
	pleatPhase := b.rng.rangeF(0, math.Pi*2)
	mbxrgAddPleatedSkirt(&b.skirt, lay.halfW-0.01, lay.halfD-0.01, skirtBot, skirtTop, 28, pleatAmp, pleatPhase)

	// Contrasting upper & lower apron trim bands.
	bandH := 0.055
	mbxrgAddPerimeterBand(&b.redPad, lay.halfW+0.015, lay.halfD+0.015, skirtTop-bandH, skirtTop, 0.018)
	mbxrgAddPerimeterBand(&b.whitePad, lay.halfW+0.012, lay.halfD+0.012, skirtBot+0.04, skirtBot+0.04+bandH*0.7, 0.016)

	// Padded perimeter deck bumper lip.
	mbxrgAddPerimeterBand(&b.rubber, lay.halfW+0.02, lay.halfD+0.02, lay.deckY-0.05, lay.deckY+0.005, 0.03)
}

func mbxrgBuildGymPlatform(b *mbxrgBuilder, lay mbxrgLayout) {
	// Exposed steel perimeter box-beams resting on short braced legs with rubber feet.
	beamH := 0.12
	beamW := 0.09
	beamY := lay.deckY - 0.04 - beamH
	if beamY < 0.08 {
		beamY = 0.08
		beamH = lay.deckY - 0.04 - beamY
	}

	// Perimeter steel rails.
	mbxrgAddBox(&b.steel, 0, beamY, -lay.halfD+beamW*0.5, lay.width, beamH, beamW)
	mbxrgAddBox(&b.steel, 0, beamY, lay.halfD-beamW*0.5, lay.width, beamH, beamW)
	mbxrgAddBox(&b.steel, -lay.halfW+beamW*0.5, beamY, 0, beamW, beamH, lay.depth-beamW*2)
	mbxrgAddBox(&b.steel, lay.halfW-beamW*0.5, beamY, 0, beamW, beamH, lay.depth-beamW*2)

	// Heavy exposed timber joists spanning beneath the deck.
	joistCount := 5
	for i := 0; i < joistCount; i++ {
		t := -0.78 + 1.56*float64(i)/float64(joistCount-1)
		z := t * (lay.halfD - 0.15)
		mbxrgAddBox(&b.wood, 0, beamY+0.01, z, lay.width-beamW*2, beamH*0.82, 0.08)
	}
	// Timber subfloor deck boards beneath canvas.
	mbxrgAddBox(&b.wood, 0, lay.deckY-0.045, 0, lay.width-0.04, 0.04, lay.depth-0.04)

	// Exposed corner and mid-span steel legs with rubber feet and gussets.
	lx := lay.halfW - 0.08
	lz := lay.halfD - 0.08
	legs := [][2]float64{
		{-lx, -lz}, {0, -lz}, {lx, -lz},
		{-lx, 0}, {0, 0}, {lx, 0},
		{-lx, lz}, {0, lz}, {lx, lz},
	}
	for _, lp := range legs {
		mbxrgAddBox(&b.steel, lp[0], 0.025, lp[1], 0.085, beamY-0.025, 0.085)
		mbxrgAddBox(&b.rubber, lp[0], 0, lp[1], 0.13, 0.025, 0.13)
	}

	// Cross-bracing steel struts along outer sides.
	mbxrgAddTube(&b.steel, math3d.Vec3{X: float32(-lx), Y: 0.05, Z: float32(-lz)}, math3d.Vec3{X: 0, Y: float32(beamY), Z: float32(-lz)}, 0.02, 8)
	mbxrgAddTube(&b.steel, math3d.Vec3{X: float32(lx), Y: 0.05, Z: float32(-lz)}, math3d.Vec3{X: 0, Y: float32(beamY), Z: float32(-lz)}, 0.02, 8)
	mbxrgAddTube(&b.steel, math3d.Vec3{X: float32(-lx), Y: 0.05, Z: float32(lz)}, math3d.Vec3{X: 0, Y: float32(beamY), Z: float32(lz)}, 0.02, 8)
	mbxrgAddTube(&b.steel, math3d.Vec3{X: float32(lx), Y: 0.05, Z: float32(lz)}, math3d.Vec3{X: 0, Y: float32(beamY), Z: float32(lz)}, 0.02, 8)

	// Perimeter angle-iron edge lip.
	mbxrgAddPerimeterBand(&b.skirt, lay.halfW+0.01, lay.halfD+0.01, lay.deckY-0.04, lay.deckY+0.004, 0.022)
}

func mbxrgBuildVintagePlatform(b *mbxrgBuilder, lay mbxrgLayout) {
	// Heavy timber support posts resting on iron floor shoes.
	px := lay.halfW - 0.16
	pz := lay.halfD - 0.16
	posts := [][2]float64{
		{-px, -pz}, {0, -pz}, {px, -pz},
		{-px, 0}, {0, 0}, {px, 0},
		{-px, pz}, {0, pz}, {px, pz},
	}
	for _, pt := range posts {
		mbxrgAddBox(&b.wood, pt[0], 0.03, pt[1], 0.13, lay.deckY-0.08, 0.13)
		mbxrgAddBox(&b.steel, pt[0], 0, pt[1], 0.17, 0.035, 0.17)
	}

	// Horizontal planked wooden apron fascia along all 4 sides.
	plankRows := 4
	fasciaBot := 0.08
	fasciaTop := lay.deckY - 0.04
	rowH := (fasciaTop - fasciaBot) / float64(plankRows)
	plankThick := 0.038
	for r := 0; r < plankRows; r++ {
		y0 := fasciaBot + float64(r)*rowH + 0.008
		ph := rowH - 0.014
		if ph < 0.03 {
			ph = 0.03
		}
		mbxrgAddBox(&b.wood, 0, y0, -lay.halfD+plankThick*0.5, lay.width-0.04, ph, plankThick)
		mbxrgAddBox(&b.wood, 0, y0, lay.halfD-plankThick*0.5, lay.width-0.04, ph, plankThick)
		mbxrgAddBox(&b.wood, -lay.halfW+plankThick*0.5, y0, 0, plankThick, ph, lay.depth-0.04)
		mbxrgAddBox(&b.wood, lay.halfW-plankThick*0.5, y0, 0, plankThick, ph, lay.depth-0.04)
	}

	// Dark timber corner trim pilasters & iron corner straps.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbxrgAddBox(&b.skirt, sx*(lay.halfW-0.03), 0.04, sz*(lay.halfD-0.03), 0.10, lay.deckY-0.06, 0.10)
			mbxrgAddBox(&b.steel, sx*(lay.halfW+0.005), lay.deckY-0.14, sz*(lay.halfD+0.005), 0.12, 0.05, 0.12)
		}
	}

	// Sub-deck wooden platform & perimeter dark-iron canvas lacing rail with grommet cleats.
	mbxrgAddBox(&b.wood, 0, lay.deckY-0.05, 0, lay.width, 0.045, lay.depth)
	mbxrgAddPerimeterBand(&b.steel, lay.halfW+0.015, lay.halfD+0.015, lay.deckY-0.08, lay.deckY-0.045, 0.02)

	cleatCount := 9
	for i := 0; i < cleatCount; i++ {
		t := -0.82 + 1.64*float64(i)/float64(cleatCount-1)
		mbxrgAddCylinderY(&b.brass, t*lay.halfW, lay.deckY-0.075, -lay.halfD-0.016, 0.012, 0.024, 8)
		mbxrgAddCylinderY(&b.brass, t*lay.halfW, lay.deckY-0.075, lay.halfD+0.016, 0.012, 0.024, 8)
		mbxrgAddCylinderY(&b.brass, -lay.halfW-0.016, lay.deckY-0.075, t*lay.halfD, 0.012, 0.024, 8)
		mbxrgAddCylinderY(&b.brass, lay.halfW+0.016, lay.deckY-0.075, t*lay.halfD, 0.012, 0.024, 8)
	}
}

func mbxrgBuildCanvasMat(b *mbxrgBuilder, lay mbxrgLayout, style string) {
	// Subdivided taut canvas mat with subtle deterministic surface micro-ripple.
	nx, nz := 18, 18
	rippleAmp := 0.0035
	if style == "vintage" {
		rippleAmp = 0.0055
	}
	phaseX := b.rng.rangeF(0, math.Pi*2)
	phaseZ := b.rng.rangeF(0, math.Pi*2)

	heightAt := func(u, v float64) float64 {
		// Smoothly zero at perimeter so mat sits flush on frame edge.
		env := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
		rip := math.Sin(u*math.Pi*3+phaseX)*math.Cos(v*math.Pi*3+phaseZ)*0.6 +
			math.Sin((u+v)*math.Pi*5+phaseX)*0.4
		return lay.deckY + env*rippleAmp*rip
	}

	base := uint32(len(b.canvas.positions))
	stride := uint32(nx + 1)
	eps := 0.01
	for j := 0; j <= nz; j++ {
		v := float64(j) / float64(nz)
		z := -lay.halfD + v*lay.depth
		for i := 0; i <= nx; i++ {
			u := float64(i) / float64(nx)
			x := -lay.halfW + u*lay.width
			y := heightAt(u, v)

			u0, u1 := math.Max(0, u-eps), math.Min(1, u+eps)
			v0, v1 := math.Max(0, v-eps), math.Min(1, v+eps)
			dydx := (heightAt(u1, v) - heightAt(u0, v)) / ((u1 - u0) * lay.width)
			dydz := (heightAt(u, v1) - heightAt(u, v0)) / ((v1 - v0) * lay.depth)
			n := mbxrgNormalize(math3d.Vec3{X: float32(-dydx), Y: 1, Z: float32(-dydz)})

			b.canvas.positions = append(b.canvas.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			b.canvas.normals = append(b.canvas.normals, n)
			b.canvas.uvs = append(b.canvas.uvs, math3d.Vec2{X: float32(u * 4), Y: float32(v * 4)})
		}
	}
	for j := 0; j < nz; j++ {
		row0 := base + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < nx; i++ {
			a := row0 + uint32(i)
			bIdx := a + 1
			c := row1 + uint32(i)
			d := c + 1
			// CCW looking from +Y downward: (a, c, d), (a, d, bIdx).
			b.canvas.indices = append(b.canvas.indices, a, c, d, a, d, bIdx)
		}
	}

	// Thin canvas edge wrap lip around the deck top perimeter.
	mbxrgAddPerimeterBand(&b.canvas, lay.halfW+0.004, lay.halfD+0.004, lay.deckY-0.025, lay.deckY+0.002, 0.008)

	// Style-specific center ring markings.
	markY := lay.deckY + 0.004
	switch style {
	case "championship":
		// Crisp championship inner border ring & center medallion ring.
		mbxrgAddPerimeterBand(&b.bluePad, lay.ropeHalfW-0.18, lay.ropeHalfD-0.18, markY, markY+0.003, 0.055)
		mbxrgAddFlatRingY(&b.redPad, 0, markY+0.001, 0, 0.78, 0.88, 32)
		mbxrgAddFlatRingY(&b.bluePad, 0, markY+0.001, 0, 0.52, 0.60, 28)
	case "gym":
		// Center training circle tape & corner L-tape marks.
		mbxrgAddFlatRingY(&b.redPad, 0, markY+0.001, 0, 0.56, 0.62, 24)
		mbxrgAddBox(&b.redPad, -lay.ropeHalfW+0.45, markY, -lay.ropeHalfD+0.45, 0.36, 0.003, 0.045)
		mbxrgAddBox(&b.bluePad, lay.ropeHalfW-0.45, markY, lay.ropeHalfD-0.45, 0.36, 0.003, 0.045)
	case "vintage":
		// Subtle vintage stitched center cross seam.
		mbxrgAddBox(&b.skirt, 0, markY, 0, lay.ropeHalfW*1.6, 0.0025, 0.018)
		mbxrgAddBox(&b.skirt, 0, markY, 0, 0.018, 0.0025, lay.ropeHalfD*1.6)
	}
}

// ============================================================================
// Corner Posts, Padded Cushions, Turnbuckles, Ropes & Spacers
// ============================================================================

func mbxrgBuildCornerPosts(b *mbxrgBuilder, lay mbxrgLayout, style string) {
	topY := lay.deckY + lay.postAbove
	corners := [4][2]float64{
		{-lay.postX, -lay.postZ}, // Red corner
		{lay.postX, -lay.postZ},  // Neutral corner
		{lay.postX, lay.postZ},   // Blue corner
		{-lay.postX, lay.postZ},  // Neutral corner
	}

	for idx, c := range corners {
		cx, cz := c[0], c[1]
		switch style {
		case "gym":
			// Heavy square tubular steel corner post with bolted floor plate.
			mbxrgAddBox(&b.steel, cx, 0, cz, 0.22, 0.03, 0.22)
			mbxrgAddBox(&b.steel, cx, 0.03, cz, 0.11, topY-0.03, 0.11)
			mbxrgAddBox(&b.rubber, cx, topY, cz, 0.12, 0.028, 0.12)
			// Deck-level collar flange.
			mbxrgAddBox(&b.chrome, cx, lay.deckY, cz, 0.15, 0.035, 0.15)
		case "vintage":
			// Dark wrought-iron stanchion with cast base, collar rings, and iron ball finial.
			mbxrgAddCylinderY(&b.steel, cx, 0, cz, 0.13, 0.04, 14)
			mbxrgAddCylinderY(&b.steel, cx, 0.04, cz, 0.056, topY-0.04, 14)
			mbxrgAddCylinderY(&b.steel, cx, lay.deckY-0.02, cz, 0.088, 0.05, 14)
			mbxrgAddCylinderY(&b.brass, cx, topY-0.05, cz, 0.068, 0.035, 14)
			mbxrgAddSphere(&b.steel, cx, topY+0.045, cz, 0.068, 0.068, 0.068, 10, 14)
		default: // championship
			// Heavy cylindrical pro steel post with wide anchor baseplate, painted accent sleeve & chrome finial.
			mbxrgAddCylinderY(&b.steel, cx, 0, cz, 0.15, 0.035, 16)
			mbxrgAddCylinderY(&b.steel, cx, 0.035, cz, 0.068, topY-0.035, 16)
			mbxrgAddCylinderY(&b.chrome, cx, lay.deckY-0.01, cz, 0.095, 0.045, 16)
			// Color-coded upper collar ring matching corner allegiance.
			collarMesh := &b.whitePad
			if idx == 0 {
				collarMesh = &b.redPad
			} else if idx == 2 {
				collarMesh = &b.bluePad
			}
			mbxrgAddCylinderY(collarMesh, cx, topY-0.16, cz, 0.074, 0.12, 16)
			mbxrgAddSphere(&b.chrome, cx, topY+0.02, cz, 0.076, 0.055, 0.076, 10, 16)
		}
	}
}

func mbxrgBuildCornerCushions(b *mbxrgBuilder, lay mbxrgLayout, style string) {
	padBot := lay.ropeMinY - 0.12
	padTop := lay.ropeMaxY + 0.12
	padH := padTop - padBot
	padRad := 0.088
	if style == "gym" {
		padRad = 0.078
	} else if style == "vintage" {
		padRad = 0.072
	}

	corners := [4]struct {
		sx, sz float64
		mesh   *mbxrgSubmesh
	}{
		{-1, -1, &b.redPad},
		{1, -1, &b.whitePad},
		{1, 1, &b.bluePad},
		{-1, 1, &b.whitePad},
	}

	for _, c := range corners {
		// Cushion sits just inside the rope corner intersection, facing ring center.
		cx := c.sx * (lay.ropeHalfW - 0.02)
		cz := c.sz * (lay.ropeHalfD - 0.02)
		px := c.sx * lay.postX
		pz := c.sz * lay.postZ

		// Main cylindrical bolster cushion with rounded end caps.
		mbxrgAddCylinderY(c.mesh, cx, padBot+padRad*0.5, cz, padRad, padH-padRad, 14)
		mbxrgAddSphere(c.mesh, cx, padBot+padRad*0.5, cz, padRad, padRad*0.55, padRad, 8, 14)
		mbxrgAddSphere(c.mesh, cx, padTop-padRad*0.5, cz, padRad, padRad*0.55, padRad, 8, 14)

		// Horizontal retention straps tying cushion back to the corner post.
		strapCount := 3
		for s := 0; s < strapCount; s++ {
			sy := padBot + padH*(0.18+0.64*float64(s)/float64(strapCount-1))
			mbxrgAddCylinderY(&b.rubber, cx, sy-0.016, cz, padRad+0.006, 0.032, 14)
			mbxrgAddTube(&b.rubber,
				math3d.Vec3{X: float32(cx), Y: float32(sy), Z: float32(cz)},
				math3d.Vec3{X: float32(px), Y: float32(sy), Z: float32(pz)},
				0.014, 8)
		}
	}
}

func mbxrgBuildRopesAndTurnbuckles(b *mbxrgBuilder, lay mbxrgLayout, style string, ropeCount int) {
	ropeRad := 0.022
	if style == "vintage" {
		ropeRad = 0.019
	}

	corners := [4][2]float64{
		{-lay.ropeHalfW, -lay.ropeHalfD},
		{lay.ropeHalfW, -lay.ropeHalfD},
		{lay.ropeHalfW, lay.ropeHalfD},
		{-lay.ropeHalfW, lay.ropeHalfD},
	}
	postCorners := [4][2]float64{
		{-lay.postX, -lay.postZ},
		{lay.postX, -lay.postZ},
		{lay.postX, lay.postZ},
		{-lay.postX, lay.postZ},
	}

	ropeYs := make([]float64, ropeCount)
	for r := 0; r < ropeCount; r++ {
		t := 0.5
		if ropeCount > 1 {
			t = float64(r) / float64(ropeCount-1)
		}
		ropeYs[r] = lay.ropeMinY + t*(lay.ropeMaxY-lay.ropeMinY)
	}

	// Build taut ropes along all 4 sides with subtle catenary sag.
	for r, ry := range ropeYs {
		ropeMesh := mbxrgRopeMeshForStrand(b, style, r, ropeCount)
		sag := 0.011 + b.rng.rangeF(-0.002, 0.003)
		if style == "vintage" {
			sag += 0.006
		}

		for side := 0; side < 4; side++ {
			p0 := corners[side]
			p1 := corners[(side+1)%4]
			mbxrgAddRopeSpan(ropeMesh, p0[0], p0[1], p1[0], p1[1], ry, sag, ropeRad, 16, 10)
		}

		// Turnbuckle tensioner assembly at all 4 corners connecting post to rope corner.
		for ci := 0; ci < 4; ci++ {
			pPost := math3d.Vec3{X: float32(postCorners[ci][0]), Y: float32(ry), Z: float32(postCorners[ci][1])}
			pRope := math3d.Vec3{X: float32(corners[ci][0]), Y: float32(ry), Z: float32(corners[ci][1])}
			mbxrgAddTurnbuckle(b, pPost, pRope, style)
		}
	}

	// Vertical rope spacer straps (2 per side at 1/3 and 2/3 span).
	spacerMesh := &b.whitePad
	if style == "vintage" {
		spacerMesh = &b.wood
	} else if style == "gym" {
		spacerMesh = &b.rubber
	}
	rivetMesh := &b.chrome
	if style == "vintage" {
		rivetMesh = &b.brass
	}

	spacerSpan := ropeYs[ropeCount-1] - ropeYs[0] + 0.08
	spacerBot := ropeYs[0] - 0.04
	for side := 0; side < 4; side++ {
		p0 := corners[side]
		p1 := corners[(side+1)%4]
		dx := p1[0] - p0[0]
		dz := p1[1] - p0[1]
		isXSpan := math.Abs(dx) > math.Abs(dz)

		for _, frac := range []float64{1.0 / 3.0, 2.0 / 3.0} {
			sx := p0[0] + dx*frac
			sz := p0[1] + dz*frac
			if isXSpan {
				mbxrgAddBox(spacerMesh, sx, spacerBot, sz, 0.052, spacerSpan, ropeRad*2+0.016)
			} else {
				mbxrgAddBox(spacerMesh, sx, spacerBot, sz, ropeRad*2+0.016, spacerSpan, 0.052)
			}
			// Metallic grommet studs at each rope crossing.
			for _, ry := range ropeYs {
				mbxrgAddSphere(rivetMesh, sx, ry, sz, ropeRad+0.012, 0.014, ropeRad+0.012, 6, 8)
			}
		}
	}
}

func mbxrgRopeMeshForStrand(b *mbxrgBuilder, style string, idx, total int) *mbxrgSubmesh {
	switch style {
	case "vintage":
		return &b.hemp
	case "gym":
		if idx == total-1 {
			return &b.redPad
		}
		if idx == 0 {
			return &b.bluePad
		}
		return &b.whitePad
	default: // championship
		if idx == total-1 {
			return &b.redPad
		}
		if idx == 0 {
			return &b.bluePad
		}
		return &b.whitePad
	}
}

func mbxrgAddTurnbuckle(b *mbxrgBuilder, pPost, pRope math3d.Vec3, style string) {
	// Threaded rod spanning full distance + thicker central turnbuckle barrel + post anchor ring.
	rodMesh := &b.chrome
	barrelMesh := &b.chrome
	if style == "vintage" {
		rodMesh = &b.steel
		barrelMesh = &b.brass
	}

	mbxrgAddTube(rodMesh, pPost, pRope, 0.009, 8)

	// Central hexagonal/cylindrical tensioner barrel occupying middle 45% of span.
	b0 := mbxrgLerpVec3(pPost, pRope, 0.25)
	b1 := mbxrgLerpVec3(pPost, pRope, 0.72)
	mbxrgAddTube(barrelMesh, b0, b1, 0.020, 10)

	// Post collar eye-ring & rope clamp ferrule.
	ringPos := mbxrgLerpVec3(pPost, pRope, 0.14)
	mbxrgAddSphere(rodMesh, float64(ringPos.X), float64(ringPos.Y), float64(ringPos.Z), 0.018, 0.018, 0.018, 6, 8)
	ferrulePos := mbxrgLerpVec3(pPost, pRope, 0.86)
	mbxrgAddSphere(rodMesh, float64(ferrulePos.X), float64(ferrulePos.Y), float64(ferrulePos.Z), 0.021, 0.021, 0.021, 6, 8)
}

func mbxrgAddRopeSpan(m *mbxrgSubmesh, x0, z0, x1, z1, y, sag, radius float64, segs, radial int) {
	if segs < 2 || radial < 4 {
		return
	}
	pts := make([]math3d.Vec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		px := x0 + (x1-x0)*t
		pz := z0 + (z1-z0)*t
		// Parabolic catenary sag peaking at t=0.5.
		py := y - 4.0*sag*t*(1.0-t)
		pts[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
	}

	base := uint32(len(m.positions))
	stride := uint32(radial + 1)
	upRef := math3d.Vec3{X: 0, Y: 1, Z: 0}

	for i := 0; i <= segs; i++ {
		var tangent math3d.Vec3
		if i == 0 {
			tangent = mbxrgSubVec3(pts[1], pts[0])
		} else if i == segs {
			tangent = mbxrgSubVec3(pts[segs], pts[segs-1])
		} else {
			tangent = mbxrgSubVec3(pts[i+1], pts[i-1])
		}
		tangent = mbxrgNormalize(tangent)
		side := mbxrgNormalize(mbxrgCross(tangent, upRef))
		up := mbxrgNormalize(mbxrgCross(side, tangent))
		uCoord := float32(i) / float32(segs) * 6.0

		for j := 0; j <= radial; j++ {
			vFrac := float64(j) / float64(radial)
			ang := vFrac * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			n := mbxrgNormalize(math3d.Vec3{
				X: side.X*ca + up.X*sa,
				Y: side.Y*ca + up.Y*sa,
				Z: side.Z*ca + up.Z*sa,
			})
			pos := math3d.Vec3{
				X: pts[i].X + n.X*float32(radius),
				Y: pts[i].Y + n.Y*float32(radius),
				Z: pts[i].Z + n.Z*float32(radius),
			}
			m.positions = append(m.positions, pos)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: uCoord, Y: float32(vFrac)})
		}
	}

	for i := 0; i < segs; i++ {
		row0 := base + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < radial; j++ {
			a := row0 + uint32(j)
			b := a + 1
			c := row1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}

// ============================================================================
// Vintage Overhead Spotlight Truss & Enamel Lamps
// ============================================================================

func mbxrgBuildVintageSpotlightTruss(b *mbxrgBuilder, lay mbxrgLayout) {
	postTop := lay.deckY + lay.postAbove
	trussBot := lay.deckY + 2.85
	trussTop := trussBot + 0.24
	tx := lay.postX
	tz := lay.postZ

	// 4 vertical iron truss uprights rising from the corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbxrgAddCylinderY(&b.steel, sx*tx, postTop, sz*tz, 0.036, trussTop-postTop, 10)
			mbxrgAddBox(&b.steel, sx*tx, trussBot-0.02, sz*tz, 0.11, 0.28, 0.11)
		}
	}

	// Upper & lower square truss chords + diagonal lattice struts on all 4 sides.
	ringPts := [4][2]float64{{-tx, -tz}, {tx, -tz}, {tx, tz}, {-tx, tz}}
	for side := 0; side < 4; side++ {
		p0 := ringPts[side]
		p1 := ringPts[(side+1)%4]
		mbxrgAddTube(&b.steel,
			math3d.Vec3{X: float32(p0[0]), Y: float32(trussBot), Z: float32(p0[1])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(trussBot), Z: float32(p1[1])}, 0.024, 8)
		mbxrgAddTube(&b.steel,
			math3d.Vec3{X: float32(p0[0]), Y: float32(trussTop), Z: float32(p0[1])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(trussTop), Z: float32(p1[1])}, 0.024, 8)

		bays := 6
		for k := 0; k < bays; k++ {
			t0 := float64(k) / float64(bays)
			t1 := float64(k+1) / float64(bays)
			ax := p0[0] + (p1[0]-p0[0])*t0
			az := p0[1] + (p1[1]-p0[1])*t0
			bx := p0[0] + (p1[0]-p0[0])*t1
			bz := p0[1] + (p1[1]-p0[1])*t1
			yA, yB := trussBot, trussTop
			if k%2 == 1 {
				yA, yB = trussTop, trussBot
			}
			mbxrgAddTube(&b.steel,
				math3d.Vec3{X: float32(ax), Y: float32(yA), Z: float32(az)},
				math3d.Vec3{X: float32(bx), Y: float32(yB), Z: float32(bz)}, 0.014, 6)
		}
	}

	// Cross-beams supporting 4 vintage conical ring lamps over the canvas.
	lampOffX := lay.ropeHalfW * 0.42
	lampOffZ := lay.ropeHalfD * 0.42
	mbxrgAddTube(&b.steel,
		math3d.Vec3{X: float32(-tx), Y: float32(trussBot), Z: float32(-lampOffZ)},
		math3d.Vec3{X: float32(tx), Y: float32(trussBot), Z: float32(-lampOffZ)}, 0.020, 8)
	mbxrgAddTube(&b.steel,
		math3d.Vec3{X: float32(-tx), Y: float32(trussBot), Z: float32(lampOffZ)},
		math3d.Vec3{X: float32(tx), Y: float32(trussBot), Z: float32(lampOffZ)}, 0.020, 8)

	lampCoords := [4][2]float64{
		{-lampOffX, -lampOffZ},
		{lampOffX, -lampOffZ},
		{lampOffX, lampOffZ},
		{-lampOffX, lampOffZ},
	}
	for _, lc := range lampCoords {
		lx, lz := lc[0], lc[1]
		// Hanging iron rod.
		mbxrgAddCylinderY(&b.steel, lx, trussBot-0.22, lz, 0.014, 0.22, 8)
		// Conical enamel lamp shade (lathe profile).
		shadeProfile := [][2]float64{
			{0.045, 0.14},
			{0.065, 0.10},
			{0.18, 0.01},
			{0.21, 0.0},
			{0.19, 0.0},
			{0.055, 0.09},
		}
		mbxrgAddLathe(&b.skirt, lx, trussBot-0.36, lz, shadeProfile, 14)
		// Warm glowing tungsten bulb inside shade.
		mbxrgAddSphere(&b.lamp, lx, trussBot-0.33, lz, 0.055, 0.065, 0.055, 8, 12)
	}
}

// ============================================================================
// Corner Entry Stairs
// ============================================================================

func mbxrgBuildEntryStairs(b *mbxrgBuilder, lay mbxrgLayout, style string) {
	// Place two opposing entry staircases outside the Red (-X, -Z) and Blue (+X, +Z) corners,
	// extending outward along -Z and +Z respectively.
	stairW := 0.86
	if style == "gym" {
		stairW = 0.70
	}
	stepCount := int(math.Round(lay.deckY / 0.24))
	if stepCount < 2 {
		stepCount = 2
	}
	if stepCount > 5 {
		stepCount = 5
	}
	treadDepth := 0.24
	stepRise := lay.deckY / float64(stepCount)

	// Red corner stair at (-X, -Z) descending toward -Z; Blue corner stair at (+X, +Z) descending toward +Z.
	placements := [2]struct {
		cx  float64
		z0  float64 // inner edge touching ring apron
		dir float64 // -1 extends toward -Z, +1 extends toward +Z
	}{
		{cx: -lay.halfW + stairW*0.5 + 0.18, z0: -lay.halfD, dir: -1},
		{cx: lay.halfW - stairW*0.5 - 0.18, z0: lay.halfD, dir: 1},
	}

	for _, pl := range placements {
		totalRun := float64(stepCount) * treadDepth
		frameMesh := &b.steel
		treadMesh := &b.rubber
		railMesh := &b.chrome
		if style == "vintage" {
			frameMesh = &b.wood
			treadMesh = &b.wood
			railMesh = &b.steel
		} else if style == "gym" {
			frameMesh = &b.wood
			treadMesh = &b.wood
			railMesh = &b.steel
		}

		// Steps from bottom (i=0) up to top (i=stepCount-1).
		for i := 0; i < stepCount; i++ {
			topY := float64(i+1) * stepRise
			// Bottom step is furthest from ring (z0 + dir*totalRun).
			distFromRing := totalRun - float64(i)*treadDepth - treadDepth*0.5
			cz := pl.z0 + pl.dir*distFromRing

			// Support riser / tread box.
			mbxrgAddBox(frameMesh, pl.cx, topY-0.045, cz, stairW, 0.04, treadDepth)
			mbxrgAddBox(treadMesh, pl.cx, topY-0.005, cz, stairW-0.04, 0.014, treadDepth-0.02)

			if style == "gym" && i == 0 {
				// Compact gym wooden step-stool side legs to floor.
				mbxrgAddBox(frameMesh, pl.cx-stairW*0.44, 0, cz, 0.05, topY-0.04, treadDepth*0.85)
				mbxrgAddBox(frameMesh, pl.cx+stairW*0.44, 0, cz, 0.05, topY-0.04, treadDepth*0.85)
			}
		}

		// Twin inclined side stringers resting cleanly on y = 0.
		for _, sx := range []float64{-1, 1} {
			xPos := pl.cx + sx*(stairW*0.5+0.025)
			pBot := math3d.Vec3{X: float32(xPos), Y: 0.04, Z: float32(pl.z0 + pl.dir*totalRun)}
			pTop := math3d.Vec3{X: float32(xPos), Y: float32(lay.deckY - 0.03), Z: float32(pl.z0 + pl.dir*0.04)}
			mbxrgAddTube(frameMesh, pBot, pTop, 0.036, 8)
			// Floor foot plate & rear vertical support leg.
			mbxrgAddBox(&b.rubber, xPos, 0, pl.z0+pl.dir*totalRun, 0.09, 0.025, 0.12)
			mbxrgAddBox(frameMesh, xPos, 0.025, pl.z0+pl.dir*0.08, 0.055, lay.deckY-0.06, 0.055)
			mbxrgAddBox(&b.rubber, xPos, 0, pl.z0+pl.dir*0.08, 0.09, 0.025, 0.09)

			// Tubular handrails on championship & vintage styles.
			if style != "gym" {
				railH := 0.82
				rBot := math3d.Vec3{X: float32(xPos), Y: float32(stepRise + railH*0.72), Z: float32(pl.z0 + pl.dir*(totalRun-0.04))}
				rTop := math3d.Vec3{X: float32(xPos), Y: float32(lay.deckY + railH), Z: float32(pl.z0 + pl.dir*0.06)}
				mbxrgAddTube(railMesh, rBot, rTop, 0.018, 8)
				mbxrgAddCylinderY(railMesh, xPos, stepRise, pl.z0+pl.dir*(totalRun-0.04), 0.016, railH*0.72, 8)
				mbxrgAddCylinderY(railMesh, xPos, lay.deckY-0.02, pl.z0+pl.dir*0.06, 0.016, railH+0.02, 8)
			}
		}
	}
}

// ============================================================================
// Corner Fighter Stools, Spit Bucket & Brass Ringside Bell
// ============================================================================

func mbxrgBuildCornerStoolsAndBell(b *mbxrgBuilder, lay mbxrgLayout, style string) {
	// Red corner fighter stool inside (-X, -Z) corner; Blue corner stool inside (+X, +Z) corner.
	redX := -lay.ropeHalfW + 0.56
	redZ := -lay.ropeHalfD + 0.56
	blueX := lay.ropeHalfW - 0.56
	blueZ := lay.ropeHalfD - 0.56

	mbxrgAddFighterStool(b, redX, lay.deckY, redZ, &b.redPad, style, b.rng.rangeF(0, math.Pi*2))
	mbxrgAddFighterStool(b, blueX, lay.deckY, blueZ, &b.bluePad, style, b.rng.rangeF(0, math.Pi*2))

	// Corner spit bucket placed beside the Red corner on the apron/corner canvas.
	bucketX := -lay.ropeHalfW + 0.26
	bucketZ := -lay.ropeHalfD + 0.82
	mbxrgAddSpitBucket(b, bucketX, lay.deckY, bucketZ, style)

	// Brass ringside timekeeper's bell mounted on a bracket on neutral corner (+X, -Z).
	bellPostX := lay.postX
	bellPostZ := -lay.postZ
	bellY := lay.deckY + 0.24
	mbxrgAddRingsideBell(b, bellPostX, bellY, bellPostZ, style)
}

func mbxrgAddFighterStool(b *mbxrgBuilder, cx, y0, cz float64, seatAccent *mbxrgSubmesh, style string, yaw float64) {
	stoolH := 0.52
	seatR := 0.17
	legCount := 4
	legMesh := &b.chrome
	seatMesh := seatAccent
	if style == "gym" || style == "vintage" {
		legCount = 3
		legMesh = &b.wood
		seatMesh = &b.wood
	}

	// Angled stool legs from floor (y0) to underside of seat.
	topR := seatR * 0.62
	botR := seatR * 1.12
	for i := 0; i < legCount; i++ {
		ang := yaw + float64(i)*2.0*math.Pi/float64(legCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := math3d.Vec3{X: float32(cx + botR*ca), Y: float32(y0 + 0.012), Z: float32(cz + botR*sa)}
		pTop := math3d.Vec3{X: float32(cx + topR*ca), Y: float32(y0 + stoolH - 0.04), Z: float32(cz + topR*sa)}
		mbxrgAddTube(legMesh, pBot, pTop, 0.016, 8)
		mbxrgAddCylinderY(&b.rubber, cx+botR*ca, y0, cz+botR*sa, 0.020, 0.018, 8)
	}

	// Circular footrest ring midway up the legs.
	mbxrgAddTorusY(legMesh, cx, y0+stoolH*0.36, cz, seatR*0.92, 0.011, 16, 8)

	// Seat cushion or turned wooden top.
	if style == "championship" {
		mbxrgAddCylinderY(&b.steel, cx, y0+stoolH-0.055, cz, seatR*0.94, 0.02, 16)
		mbxrgAddCylinderY(seatMesh, cx, y0+stoolH-0.035, cz, seatR, 0.055, 18)
		mbxrgAddSphere(seatMesh, cx, y0+stoolH+0.018, cz, seatR, 0.022, seatR, 6, 18)
	} else {
		mbxrgAddCylinderY(seatMesh, cx, y0+stoolH-0.04, cz, seatR, 0.042, 16)
		mbxrgAddCylinderY(seatAccent, cx, y0+stoolH+0.002, cz, seatR*0.86, 0.016, 16)
	}
}

func mbxrgAddSpitBucket(b *mbxrgBuilder, cx, y0, cz float64, style string) {
	bucketMesh := &b.chrome
	if style == "vintage" {
		bucketMesh = &b.wood
	}
	profile := [][2]float64{
		{0.0, 0.0},
		{0.105, 0.0},
		{0.135, 0.25},
		{0.145, 0.265},
		{0.130, 0.265},
		{0.122, 0.245},
		{0.095, 0.018},
		{0.0, 0.018},
	}
	mbxrgAddLathe(bucketMesh, cx, y0, cz, profile, 16)
	if style == "vintage" {
		// Iron barrel bands on wooden bucket.
		mbxrgAddTorusY(&b.steel, cx, y0+0.06, cz, 0.114, 0.008, 16, 6)
		mbxrgAddTorusY(&b.steel, cx, y0+0.20, cz, 0.131, 0.008, 16, 6)
	}
	// Wire bail handle resting along top rim.
	mbxrgAddTorusY(&b.chrome, cx, y0+0.255, cz, 0.146, 0.005, 16, 6)
}

func mbxrgAddRingsideBell(b *mbxrgBuilder, postX, y, postZ float64, style string) {
	// L-bracket extending outward in +X from neutral corner post (+X, -Z).
	bracketMesh := &b.steel
	if style == "championship" {
		bracketMesh = &b.chrome
	}
	bellX := postX + 0.24
	bellZ := postZ - 0.06

	// Clamp collar around corner post + horizontal support arm + mounting plate.
	mbxrgAddCylinderY(bracketMesh, postX, y-0.03, postZ, 0.082, 0.06, 12)
	mbxrgAddTube(bracketMesh,
		math3d.Vec3{X: float32(postX), Y: float32(y), Z: float32(postZ)},
		math3d.Vec3{X: float32(bellX), Y: float32(y), Z: float32(bellZ)}, 0.018, 8)
	mbxrgAddBox(&b.wood, bellX, y-0.018, bellZ, 0.28, 0.028, 0.28)

	// Spun-brass timekeeper's gong dome (lathe profile).
	gongProfile := [][2]float64{
		{0.125, 0.010},
		{0.122, 0.032},
		{0.105, 0.056},
		{0.072, 0.074},
		{0.025, 0.082},
		{0.0, 0.084},
	}
	mbxrgAddLathe(&b.brass, bellX, y+0.010, bellZ, gongProfile, 18)
	mbxrgAddCylinderY(&b.chrome, bellX, y+0.088, bellZ, 0.018, 0.022, 10)

	// Hinged striker hammer lever resting beside the gong rim.
	mbxrgAddCylinderY(bracketMesh, bellX+0.12, y+0.010, bellZ+0.09, 0.010, 0.055, 8)
	mbxrgAddTube(bracketMesh,
		math3d.Vec3{X: float32(bellX + 0.12), Y: float32(y + 0.055), Z: float32(bellZ + 0.09)},
		math3d.Vec3{X: float32(bellX + 0.14), Y: float32(y + 0.055), Z: float32(bellZ - 0.02)}, 0.008, 6)
	mbxrgAddSphere(&b.brass, bellX+0.14, y+0.055, bellZ-0.02, 0.022, 0.022, 0.022, 8, 10)
}

// ============================================================================
// Reusable Geometry Primitives (mbxrg* prefix)
// ============================================================================

func mbxrgNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mbxrgSubVec3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mbxrgCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mbxrgLerpVec3(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func mbxrgAddQuad(m *mbxrgSubmesh, p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3, uScale, vScale float32) {
	base := uint32(len(m.positions))
	n = mbxrgNormalize(n)
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uScale, Y: 0},
		math3d.Vec2{X: uScale, Y: vScale},
		math3d.Vec2{X: 0, Y: vScale},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

// mbxrgAddBox adds an axis-aligned box centered in X/Z at (cx, cz) spanning [y0, y0+h].
func mbxrgAddBox(m *mbxrgSubmesh, cx, y0, cz, w, h, d float64) {
	if w <= 0 || h <= 0 || d <= 0 {
		return
	}
	x0, x1 := float32(cx-w*0.5), float32(cx+w*0.5)
	yMin, yMax := float32(y0), float32(y0+h)
	z0, z1 := float32(cz-d*0.5), float32(cz+d*0.5)

	// +Z face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x0, Y: yMin, Z: z1},
		math3d.Vec3{X: x1, Y: yMin, Z: z1},
		math3d.Vec3{X: x1, Y: yMax, Z: z1},
		math3d.Vec3{X: x0, Y: yMax, Z: z1},
		math3d.Vec3{X: 0, Y: 0, Z: 1}, float32(w), float32(h))
	// -Z face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x1, Y: yMin, Z: z0},
		math3d.Vec3{X: x0, Y: yMin, Z: z0},
		math3d.Vec3{X: x0, Y: yMax, Z: z0},
		math3d.Vec3{X: x1, Y: yMax, Z: z0},
		math3d.Vec3{X: 0, Y: 0, Z: -1}, float32(w), float32(h))
	// +X face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x1, Y: yMin, Z: z1},
		math3d.Vec3{X: x1, Y: yMin, Z: z0},
		math3d.Vec3{X: x1, Y: yMax, Z: z0},
		math3d.Vec3{X: x1, Y: yMax, Z: z1},
		math3d.Vec3{X: 1, Y: 0, Z: 0}, float32(d), float32(h))
	// -X face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x0, Y: yMin, Z: z0},
		math3d.Vec3{X: x0, Y: yMin, Z: z1},
		math3d.Vec3{X: x0, Y: yMax, Z: z1},
		math3d.Vec3{X: x0, Y: yMax, Z: z0},
		math3d.Vec3{X: -1, Y: 0, Z: 0}, float32(d), float32(h))
	// +Y face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x0, Y: yMax, Z: z1},
		math3d.Vec3{X: x1, Y: yMax, Z: z1},
		math3d.Vec3{X: x1, Y: yMax, Z: z0},
		math3d.Vec3{X: x0, Y: yMax, Z: z0},
		math3d.Vec3{X: 0, Y: 1, Z: 0}, float32(w), float32(d))
	// -Y face
	mbxrgAddQuad(m,
		math3d.Vec3{X: x0, Y: yMin, Z: z0},
		math3d.Vec3{X: x1, Y: yMin, Z: z0},
		math3d.Vec3{X: x1, Y: yMin, Z: z1},
		math3d.Vec3{X: x0, Y: yMin, Z: z1},
		math3d.Vec3{X: 0, Y: -1, Z: 0}, float32(w), float32(d))
}

func mbxrgAddPerimeterBand(m *mbxrgSubmesh, halfW, halfD, y0, y1, thick float64) {
	h := y1 - y0
	if h <= 0 || thick <= 0 {
		return
	}
	mbxrgAddBox(m, 0, y0, -halfD+thick*0.5, halfW*2, h, thick)
	mbxrgAddBox(m, 0, y0, halfD-thick*0.5, halfW*2, h, thick)
	mbxrgAddBox(m, -halfW+thick*0.5, y0, 0, thick, h, (halfD-thick)*2)
	mbxrgAddBox(m, halfW-thick*0.5, y0, 0, thick, h, (halfD-thick)*2)
}

func mbxrgAddPleatedSkirt(m *mbxrgSubmesh, halfW, halfD, y0, y1 float64, segsPerSide int, amp, phase float64) {
	// 4 sides of pleated draped fabric hanging from y1 down to y0.
	sides := [4]struct {
		x0, z0, x1, z1 float64
		nx, nz         float64
	}{
		{-halfW, halfD, halfW, halfD, 0, 1},
		{halfW, halfD, halfW, -halfD, 1, 0},
		{halfW, -halfD, -halfW, -halfD, 0, -1},
		{-halfW, -halfD, -halfW, halfD, -1, 0},
	}

	vRows := 4
	for sideIdx, sd := range sides {
		base := uint32(len(m.positions))
		stride := uint32(segsPerSide + 1)
		for r := 0; r <= vRows; r++ {
			v := float64(r) / float64(vRows)
			y := y0 + (y1-y0)*v
			// Pleats flare slightly near the bottom hem and tighten at top.
			flare := (1.0 - v*0.72) * amp
			for i := 0; i <= segsPerSide; i++ {
				u := float64(i) / float64(segsPerSide)
				px := sd.x0 + (sd.x1-sd.x0)*u
				pz := sd.z0 + (sd.z1-sd.z0)*u
				// Keep corners anchored cleanly.
				edgeEnv := math.Sin(u * math.Pi)
				wave := math.Sin(u*math.Pi*12.0+phase+float64(sideIdx)*1.3) * flare * edgeEnv
				dWave := math.Cos(u*math.Pi*12.0+phase+float64(sideIdx)*1.3) * 0.25 * edgeEnv

				px += sd.nx * wave
				pz += sd.nz * wave
				tx := sd.x1 - sd.x0
				tz := sd.z1 - sd.z0
				tLen := math.Hypot(tx, tz)
				if tLen > 1e-9 {
					tx /= tLen
					tz /= tLen
				}
				n := mbxrgNormalize(math3d.Vec3{
					X: float32(sd.nx - tx*dWave),
					Y: 0,
					Z: float32(sd.nz - tz*dWave),
				})
				m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)})
				m.normals = append(m.normals, n)
				m.uvs = append(m.uvs, math3d.Vec2{X: float32(u * 4.0), Y: float32(v)})
			}
		}
		for r := 0; r < vRows; r++ {
			row0 := base + uint32(r)*stride
			row1 := row0 + stride
			for i := 0; i < segsPerSide; i++ {
				a := row0 + uint32(i)
				b := a + 1
				c := row1 + uint32(i)
				d := c + 1
				m.indices = append(m.indices, a, b, d, a, d, c)
			}
		}
	}
}

func mbxrgAddFlatRingY(m *mbxrgSubmesh, cx, y, cz, rIn, rOut float64, segs int) {
	if segs < 6 || rOut <= rIn {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.positions = append(m.positions,
			math3d.Vec3{X: float32(cx + rIn*ca), Y: float32(y), Z: float32(cz + rIn*sa)},
			math3d.Vec3{X: float32(cx + rOut*ca), Y: float32(y), Z: float32(cz + rOut*sa)},
		)
		m.normals = append(m.normals,
			math3d.Vec3{X: 0, Y: 1, Z: 0},
			math3d.Vec3{X: 0, Y: 1, Z: 0},
		)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.indices = append(m.indices, a, d, b, a, c, d)
	}
}

func mbxrgAddCylinderY(m *mbxrgSubmesh, cx, y0, cz, r, h float64, segs int) {
	if r <= 0 || h <= 0 || segs < 4 {
		return
	}
	y1 := y0 + h

	// Side wall.
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca), Y: 0, Z: float32(sa)}
		m.positions = append(m.positions,
			math3d.Vec3{X: float32(cx + r*ca), Y: float32(y0), Z: float32(cz + r*sa)},
			math3d.Vec3{X: float32(cx + r*ca), Y: float32(y1), Z: float32(cz + r*sa)},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.indices = append(m.indices, a, d, c, a, b, d)
	}

	// Top cap (+Y).
	topCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*ca), Y: float32(y1), Z: float32(cz + r*sa)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, topCenter, topCenter+1+uint32(i+1), topCenter+1+uint32(i))
	}

	// Bottom cap (-Y).
	botCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*ca), Y: float32(y0), Z: float32(cz + r*sa)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, botCenter, botCenter+1+uint32(i), botCenter+1+uint32(i+1))
	}
}

func mbxrgAddTube(m *mbxrgSubmesh, p0, p1 math3d.Vec3, radius float64, segs int) {
	if radius <= 0 || segs < 4 {
		return
	}
	dir := mbxrgSubVec3(p1, p0)
	length := math.Sqrt(float64(dir.X*dir.X + dir.Y*dir.Y + dir.Z*dir.Z))
	if length < 1e-6 {
		return
	}
	axis := mbxrgNormalize(dir)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	side := mbxrgNormalize(mbxrgCross(axis, ref))
	up := mbxrgNormalize(mbxrgCross(side, axis))

	base := uint32(len(m.positions))
	r32 := float32(radius)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		n := mbxrgNormalize(math3d.Vec3{
			X: side.X*ca + up.X*sa,
			Y: side.Y*ca + up.Y*sa,
			Z: side.Z*ca + up.Z*sa,
		})
		m.positions = append(m.positions,
			math3d.Vec3{X: p0.X + n.X*r32, Y: p0.Y + n.Y*r32, Z: p0.Z + n.Z*r32},
			math3d.Vec3{X: p1.X + n.X*r32, Y: p1.Y + n.Y*r32, Z: p1.Z + n.Z*r32},
		)
		m.normals = append(m.normals, n, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: float32(length)})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		m.indices = append(m.indices, a, d, c, a, b, d)
	}
}

func mbxrgAddSphere(m *mbxrgSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			})
			m.normals = append(m.normals, mbxrgNormalize(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-6)),
				Y: float32(ny / math.Max(ry, 1e-6)),
				Z: float32(nz / math.Max(rz, 1e-6)),
			}))
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		row0 := base + uint32(r)*stride
		row1 := row0 + stride
		for s := 0; s < segs; s++ {
			a := row0 + uint32(s)
			b := a + 1
			c := row1 + uint32(s)
			d := c + 1
			m.indices = append(m.indices, a, d, c, a, b, d)
		}
	}
}

func mbxrgAddTorusY(m *mbxrgSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + rr*ct),
				Y: float32(cy + minorR*sp),
				Z: float32(cz + rr*st),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(cp * ct),
				Y: float32(sp),
				Z: float32(cp * st),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			a := row0 + uint32(j)
			b := a + 1
			c := row1 + uint32(j)
			d := c + 1
			m.indices = append(m.indices, a, c, d, a, d, b)
		}
	}
}

func mbxrgAddLathe(m *mbxrgSubmesh, cx, yBase, cz float64, profile [][2]float64, segs int) {
	nPts := len(profile)
	if nPts < 2 || segs < 4 {
		return
	}
	nr := make([]float64, nPts)
	ny := make([]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		nx, nz := dy, -dr
		l := math.Hypot(nx, nz)
		if l < 1e-9 {
			nr[i], ny[i] = 1, 0
		} else {
			nr[i], ny[i] = nx/l, nz/l
		}
	}

	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r := profile[j][0]
		y := yBase + profile[j][1]
		vCoord := float32(j) / float32(nPts-1)
		for i := 0; i <= segs; i++ {
			uFrac := float64(i) / float64(segs)
			ang := uFrac * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.positions = append(m.positions, math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(y),
				Z: float32(cz + r*sa),
			})
			m.normals = append(m.normals, math3d.Vec3{
				X: float32(nr[j] * ca),
				Y: float32(ny[j]),
				Z: float32(nr[j] * sa),
			})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(uFrac), Y: vCoord})
		}
	}
	for j := 0; j < nPts-1; j++ {
		row0 := base + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < segs; i++ {
			a := row0 + uint32(i)
			b := a + 1
			c := row1 + uint32(i)
			d := c + 1
			m.indices = append(m.indices, a, b, d, a, d, c)
		}
	}
}
