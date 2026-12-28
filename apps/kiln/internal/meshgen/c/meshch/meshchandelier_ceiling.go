package meshch

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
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
	mchndDefaultStyle   = "iron"
	mchndDefaultCandles = 8
	mchndDefaultLit     = true
	mchndDefaultSeed    = int64(1)

	mchndMinCandles = 4
	mchndMaxCandles = 16

	mchndMinWidth  = 0.50
	mchndMaxWidth  = 5.00
	mchndMinDepth  = 0.50
	mchndMaxDepth  = 5.00
	mchndMinHeight = 0.50
	mchndMaxHeight = 5.00
)

type mchndOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Candles int
	Lit     bool
	Seed    int64
}

type mchndReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Candles   int        `json:"candles"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchndResult struct {
	clikit.Result
	mchndReport
}

func mchndStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "crystal":
		return 1.36, 1.36, 2.05
	case "antler":
		return 1.46, 1.46, 1.65
	default: // iron
		return 1.60, 1.60, 1.85
	}
}

// mchndStyleValues are the -style values of gen mesh chandelier that build the chandeliers kiln gen mesh chandeliers built before it was merged into chandelier, each naming the chandeliers style it builds.
var mchndStyleValues = map[string]string{
	"iron":            "iron",
	"baroque-crystal": "crystal",
	"antler":          "antler",
}

// mchndStyleNames lists mchndStyleValues in help order.
var mchndStyleNames = []string{"iron", "baroque-crystal", "antler"}

// mchndArgs are the chandelier flags the chandeliers styles read.
type mchndArgs struct {
	style                string
	width, depth, height float64
	lights               int
	lit                  bool
	seed                 int64
	out                  string
	asJSON               bool
}

// mchndRun builds a chandeliers style with its own builder: -lights is its -candles, and -width, -depth, -height, -lit and -seed keep their names, each taking the style's default when unset and chandeliers' range when set.
func mchndRun(a *clikit.IO, set map[string]bool, v mchndArgs) error {
	for _, name := range []string{"radius", "drop", "tiers", "frame-color", "candle-color", "glow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	outPath := v.out
	if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
		return clikit.Usagef("-o must end in .glb, got %q", outPath)
	}
	style := mchndStyleValues[v.style]
	var width, depth, height float64
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["height"] {
		height = v.height
	}
	candles := mchndDefaultCandles
	if set["lights"] {
		candles = v.lights
	}
	lit := mchndDefaultLit
	if set["lit"] {
		lit = v.lit
	}
	seed := mchndDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	defW, defD, defH := mchndStyleDefaults(style)
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0, got %v", width)
	}
	if width == 0 {
		width = defW
	} else if width < mchndMinWidth || width > mchndMaxWidth {
		return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mchndMinWidth, mchndMaxWidth, width)
	}

	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
	}
	if depth == 0 {
		depth = defD
	} else if depth < mchndMinDepth || depth > mchndMaxDepth {
		return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mchndMinDepth, mchndMaxDepth, depth)
	}

	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if height == 0 {
		height = defH
	} else if height < mchndMinHeight || height > mchndMaxHeight {
		return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mchndMinHeight, mchndMaxHeight, height)
	}

	if candles < mchndMinCandles || candles > mchndMaxCandles {
		return clikit.Usagef("-lights must be in [%d, %d], got %d", mchndMinCandles, mchndMaxCandles, candles)
	}

	opts := mchndOptions{
		Style:   style,
		Width:   width,
		Depth:   depth,
		Height:  height,
		Candles: candles,
		Lit:     lit,
		Seed:    seed,
	}

	built, rep, err := mchndBuildScene(opts)
	if err != nil {
		return err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return fmt.Errorf("gen mesh chandeliers: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("gen mesh chandeliers: mkdir: %w", err)
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return fmt.Errorf("gen mesh chandeliers: write %s: %w", outPath, err)
	}
	rep.Output = outPath

	doc := mchndResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshchandelier"},
		mchndReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lights=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Candles, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mchndSlots groups the 7 PBR material buckets for a procedural chandelier.
type mchndSlots struct {
	frame      mchndBuilder // primary structural frame (wrought iron, gilded brass, patinated bronze)
	accent     mchndBuilder // chains, rivets, collars, scroll trim, hardware
	detail     mchndBuilder // bronze bosses (iron), faceted crystal teardrops (crystal), bone antlers (antler)
	detailDark mchndBuilder // blackened drip-pans (iron), prism festoon beads (crystal), antler burrs & parchment shades (antler)
	wax        mchndBuilder // tallow pillars, ivory tapers, or beeswax candles
	wick       mchndBuilder // charred dark candle wicks
	flame      mchndBuilder // optional glowing teardrop candle flames (-lit)
}

func mchndBuildScene(opts mchndOptions) (*scenemodel.Built, mchndReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mchndDefaultStyle
	}
	defW, defD, defH := mchndStyleDefaults(style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if opts.Candles == 0 {
		opts.Candles = mchndDefaultCandles
	}
	opts.Style = style

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mchndMinWidth || opts.Width > mchndMaxWidth {
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: width must be in [%.2f, %.2f]", mchndMinWidth, mchndMaxWidth)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mchndMinDepth || opts.Depth > mchndMaxDepth {
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: depth must be in [%.2f, %.2f]", mchndMinDepth, mchndMaxDepth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mchndMinHeight || opts.Height > mchndMaxHeight {
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: height must be in [%.2f, %.2f]", mchndMinHeight, mchndMaxHeight)
	}
	if opts.Candles < mchndMinCandles || opts.Candles > mchndMaxCandles {
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: candles must be in [%d, %d]", mchndMinCandles, mchndMaxCandles)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mchndSlots

	switch opts.Style {
	case "iron":
		mchndBuildIron(&s, opts, rng)
	case "crystal":
		mchndBuildCrystal(&s, opts, rng)
	case "antler":
		mchndBuildAntler(&s, opts, rng)
	default:
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: unknown style %q", opts.Style)
	}

	builders := []*mchndBuilder{
		&s.frame,
		&s.accent,
		&s.detail,
		&s.detailDark,
		&s.wax,
		&s.wick,
		&s.flame,
	}

	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mchndReport{}, errors.New("gen mesh chandeliers: generated empty geometry")
	}

	for _, b := range builders {
		b.translateY(-minY)
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		for _, p := range b.pos {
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
	}

	mats := mchndMaterials(opts.Style)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "chandelier_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mchndReport{}, fmt.Errorf("gen mesh chandeliers: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mchndReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Candles:   opts.Candles,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchndCleanVec3(bMin),
		BoundsMax: mchndCleanVec3(bMax),
	}
	return built, rep, nil
}

// mchndMaterials returns the 7 PBR materials ordered as:
// [0] frame, [1] accent, [2] detail, [3] detailDark, [4] wax, [5] wick, [6] flame.
func mchndMaterials(style string) [7]scenemodel.Material {
	wickMat := scenemodel.Material{
		Name:      "chandelier_wick",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.07, Z: 0.06, W: 1},
		Metallic:  0.0,
		Roughness: 0.90,
	}
	flameMat := scenemodel.Material{
		Name:      "chandelier_flame",
		BaseColor: math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.34, W: 1},
		Metallic:  0.0,
		Roughness: 0.16,
		Emissive:  math3d.Vec3{X: 2.60, Y: 1.55, Z: 0.36},
	}

	switch style {
	case "crystal":
		return [7]scenemodel.Material{
			{Name: "chandelier_gilded_brass", BaseColor: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.24, W: 1}, Metallic: 0.92, Roughness: 0.22},
			{Name: "chandelier_champagne_gold", BaseColor: math3d.Vec4{X: 0.93, Y: 0.79, Z: 0.38, W: 1}, Metallic: 0.94, Roughness: 0.18},
			{Name: "chandelier_crystal_drop", BaseColor: math3d.Vec4{X: 0.85, Y: 0.93, Z: 0.99, W: 1}, Metallic: 0.08, Roughness: 0.06},
			{Name: "chandelier_crystal_prism", BaseColor: math3d.Vec4{X: 0.94, Y: 0.97, Z: 1.00, W: 1}, Metallic: 0.12, Roughness: 0.08},
			{Name: "chandelier_ivory_wax", BaseColor: math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.88, W: 1}, Metallic: 0.0, Roughness: 0.46},
			wickMat,
			flameMat,
		}
	case "antler":
		return [7]scenemodel.Material{
			{Name: "chandelier_patina_bronze", BaseColor: math3d.Vec4{X: 0.34, Y: 0.25, Z: 0.16, W: 1}, Metallic: 0.80, Roughness: 0.38},
			{Name: "chandelier_forged_iron", DoubleSided: true, BaseColor: math3d.Vec4{X: 0.19, Y: 0.18, Z: 0.17, W: 1}, Metallic: 0.82, Roughness: 0.46},
			{Name: "chandelier_bone_antler", BaseColor: math3d.Vec4{X: 0.74, Y: 0.66, Z: 0.54, W: 1}, Metallic: 0.02, Roughness: 0.62},
			{Name: "chandelier_parchment_shade", BaseColor: math3d.Vec4{X: 0.86, Y: 0.76, Z: 0.56, W: 1}, Metallic: 0.0, Roughness: 0.72},
			{Name: "chandelier_beeswax", BaseColor: math3d.Vec4{X: 0.88, Y: 0.78, Z: 0.55, W: 1}, Metallic: 0.0, Roughness: 0.56},
			wickMat,
			flameMat,
		}
	default: // iron
		return [7]scenemodel.Material{
			{Name: "chandelier_wrought_iron", BaseColor: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.16, W: 1}, Metallic: 0.86, Roughness: 0.44},
			{Name: "chandelier_gunmetal_chain", DoubleSided: true, BaseColor: math3d.Vec4{X: 0.24, Y: 0.23, Z: 0.25, W: 1}, Metallic: 0.88, Roughness: 0.34},
			{Name: "chandelier_aged_bronze", BaseColor: math3d.Vec4{X: 0.46, Y: 0.33, Z: 0.19, W: 1}, Metallic: 0.74, Roughness: 0.42},
			{Name: "chandelier_soot_iron", BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1}, Metallic: 0.82, Roughness: 0.58},
			{Name: "chandelier_tallow_wax", BaseColor: math3d.Vec4{X: 0.90, Y: 0.85, Z: 0.73, W: 1}, Metallic: 0.0, Roughness: 0.64},
			wickMat,
			flameMat,
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Chandelier Sub-Assemblies
// ---------------------------------------------------------------------------

// mchndAddCanopyRose builds a stepped ceiling canopy rose at yTop with a
// lower hanging ring and returns the Y coordinate where the suspension chain starts.
func mchndAddCanopyRose(frame, accent *mchndBuilder, yTop, scale float64) float64 {
	rOuter := 0.115 * scale
	canopyH := 0.068 * scale
	profile := [][2]float64{
		{0.002, -canopyH},
		{rOuter * 0.20, -canopyH},
		{rOuter * 0.28, -canopyH * 0.94},
		{rOuter * 0.50, -canopyH * 0.78},
		{rOuter * 0.74, -canopyH * 0.52},
		{rOuter * 0.88, -canopyH * 0.26},
		{rOuter, -canopyH * 0.18},
		{rOuter, 0.0},
		{0.002, 0.0},
	}
	frame.addLathe(profile, 16, [3]float64{0, yTop, 0})

	// Moulded trim collar and ceiling rosette rivets.
	accent.addTorus([3]float64{0, yTop - canopyH*0.22, 0}, rOuter*0.92, 0.008*scale, 0, 0, 0, 16, 6)
	accent.addTorus([3]float64{0, yTop - canopyH*0.86, 0}, rOuter*0.32, 0.007*scale, 0, 0, 0, 12, 6)

	// Hanging eye-loop ring beneath the canopy.
	ringR := 0.022 * scale
	ringY := yTop - canopyH - ringR*0.75
	accent.addTorus([3]float64{0, ringY, 0}, ringR, 0.006*scale, math.Pi*0.5, 0, 0, 12, 6)
	return ringY - ringR*0.65
}

// mchndAddChain builds a linked suspension chain between p0 and p1 using
// alternating perpendicular oval links.
func mchndAddChain(b *mchndBuilder, p0, p1 [3]float64, linkLen, linkWidth, wireR float64) {
	diff := mchndSub3(p1, p0)
	dist := mchndLen3(diff)
	if dist < 1e-4 {
		return
	}
	dir := mchndScale3(diff, 1.0/dist)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mchndDot3(dir, ref)) > 0.92 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := mchndNorm3(mchndCross3(dir, ref))
	vAxis := mchndCross3(dir, uAxis)

	step := linkLen * 0.70
	if step < 0.012 {
		step = 0.012
	}
	count := int(math.Round(dist / step))
	if count < 1 {
		count = 1
	}
	actualStep := dist / float64(count)

	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) * actualStep
		center := mchndAdd3(p0, mchndScale3(dir, t))
		lat := uAxis
		if i%2 == 1 {
			lat = vAxis
		}
		mchndAddOvalLink(b, center, dir, lat, linkLen*0.52, linkWidth*0.50, wireR)
	}
}

func mchndAddOvalLink(b *mchndBuilder, center, axisA, axisB [3]float64, halfA, halfB, wireR float64) {
	const segs = 10
	pts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts[i] = mchndAdd3(center, mchndAdd3(mchndScale3(axisA, ca*halfA), mchndScale3(axisB, sa*halfB)))
	}
	for i := 0; i < segs; i++ {
		b.addCylinder(pts[i], pts[i+1], wireR, wireR, 6, false, false)
	}
}

// mchndAddCandleUnit places a bobeche drip-pan, candle cup, wax pillar/taper,
// optional wax drips, wick, and optional glowing teardrop flame.
func mchndAddCandleUnit(
	panB, cupB, waxB, wickB, flameB *mchndBuilder,
	base [3]float64,
	panR, candleR, candleH float64,
	lit, withDrips bool,
	rng *rand.Rand,
) {
	// Flared bobeche / drip-pan dish.
	panH := panR * 0.34
	panProf := [][2]float64{
		{0.002, 0.0},
		{panR * 0.42, 0.0},
		{panR * 0.74, panH * 0.35},
		{panR, panH * 0.92},
		{panR * 0.94, panH},
		{panR * 0.62, panH * 0.48},
		{candleR * 1.18, panH * 0.28},
		{0.002, panH * 0.25},
	}
	panB.addLathe(panProf, 12, base)

	// Candle socket cup.
	cupY := base[1] + panH*0.24
	cupH := candleH * 0.16
	if cupH < 0.018 {
		cupH = 0.018
	}
	cupB.addCylinder(
		[3]float64{base[0], cupY, base[2]},
		[3]float64{base[0], cupY + cupH, base[2]},
		candleR*1.12, candleR*1.26, 10, true, true,
	)

	// Wax candle body.
	waxBaseY := cupY + cupH*0.75
	waxTopY := waxBaseY + candleH
	waxB.addCylinder(
		[3]float64{base[0], waxBaseY, base[2]},
		[3]float64{base[0], waxTopY, base[2]},
		candleR, candleR*0.92, 10, false, true,
	)

	// Optional organic melted wax drips running down the side of the pillar.
	if withDrips {
		dripCount := 2 + rng.Intn(3)
		for d := 0; d < dripCount; d++ {
			ang := rng.Float64() * 2.0 * math.Pi
			dripLen := candleH * (0.20 + rng.Float64()*0.42)
			dripR := candleR * (0.14 + rng.Float64()*0.10)
			dx := math.Cos(ang) * (candleR * 0.92)
			dz := math.Sin(ang) * (candleR * 0.92)
			waxB.addCylinder(
				[3]float64{base[0] + dx, waxTopY - dripLen, base[2] + dz},
				[3]float64{base[0] + dx, waxTopY - 0.003, base[2] + dz},
				dripR*0.85, dripR*0.75, 6, true, true,
			)
			waxB.addSphere([3]float64{base[0] + dx, waxTopY - dripLen, base[2] + dz}, dripR*1.05, 6, 4)
		}
	}

	// Charred dark wick.
	wickH := 0.014 + candleR*0.25
	wickB.addCylinder(
		[3]float64{base[0], waxTopY, base[2]},
		[3]float64{base[0], waxTopY + wickH, base[2]},
		0.0025, 0.0018, 6, false, true,
	)

	// Optional glowing teardrop flame.
	if lit {
		flameH := 0.048 + candleR*0.95
		flameR := 0.011 + candleR*0.26
		flameBase := [3]float64{base[0], waxTopY + wickH*0.55, base[2]}
		flameProf := [][2]float64{
			{0.001, 0.0},
			{flameR * 0.72, flameH * 0.14},
			{flameR, flameH * 0.34},
			{flameR * 0.82, flameH * 0.58},
			{flameR * 0.44, flameH * 0.80},
			{flameR * 0.14, flameH * 0.94},
			{0.001, flameH},
		}
		flameB.addLathe(flameProf, 8, flameBase)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Medieval Wrought-Iron Wheel Chandelier
// ---------------------------------------------------------------------------

func mchndBuildIron(s *mchndSlots, opts mchndOptions, rng *rand.Rand) {
	rx := opts.Width * 0.50
	rz := opts.Depth * 0.50
	rAvg := (rx + rz) * 0.5
	H := opts.Height
	scale := math.Max(0.70, math.Min(1.65, rAvg/0.80))

	// Vertical layout:
	// Finial bottom at y = 0, wheel centered around y = 0.24*H, collector crown at y = 0.66*H, canopy at y = H.
	finialBotY := 0.0
	wheelY := math.Max(0.24*H, 0.24*scale)
	crownY := math.Max(wheelY+0.36*rAvg, 0.64*H)
	if crownY > H-0.26*scale {
		crownY = H - 0.26*scale
	}
	if crownY < wheelY+0.18 {
		crownY = wheelY + 0.18
	}

	// Ceiling canopy rose & main central suspension chain down to collector crown.
	chainTopY := mchndAddCanopyRose(&s.frame, &s.accent, H, scale)
	mchndAddChain(&s.accent,
		[3]float64{0, chainTopY, 0},
		[3]float64{0, crownY + 0.06*scale, 0},
		0.052*scale, 0.030*scale, 0.0075*scale,
	)

	// Upper forged collector crown ring & vertical central rod down to hub and finial.
	crownProf := [][2]float64{
		{0.002, -0.05 * scale},
		{0.038 * scale, -0.04 * scale},
		{0.068 * scale, -0.015 * scale},
		{0.072 * scale, 0.018 * scale},
		{0.044 * scale, 0.046 * scale},
		{0.022 * scale, 0.062 * scale},
		{0.002, 0.065 * scale},
	}
	s.frame.addLathe(crownProf, 14, [3]float64{0, crownY, 0})
	s.accent.addTorus([3]float64{0, crownY + 0.068*scale, 0}, 0.024*scale, 0.006*scale, math.Pi*0.5, 0, 0, 10, 6)

	// Central forged shaft from crown through hub down to spiked medieval finial.
	s.frame.addCylinder([3]float64{0, wheelY, 0}, [3]float64{0, crownY - 0.04*scale, 0}, 0.018*scale, 0.014*scale, 10, false, false)

	// Central wheel hub & lower medieval finial drop.
	hubH := 0.11 * scale
	hubR := math.Min(0.11*scale, rAvg*0.22)
	hubProf := [][2]float64{
		{0.002, finialBotY},
		{0.012 * scale, finialBotY + (wheelY-finialBotY)*0.22},
		{0.042 * scale, finialBotY + (wheelY-finialBotY)*0.48},
		{0.024 * scale, finialBotY + (wheelY-finialBotY)*0.68},
		{hubR * 0.85, wheelY - hubH*0.55},
		{hubR, wheelY - hubH*0.35},
		{hubR, wheelY + hubH*0.35},
		{hubR * 0.82, wheelY + hubH*0.55},
		{0.032 * scale, wheelY + hubH*0.90},
		{0.002, wheelY + hubH},
	}
	s.frame.addLathe(hubProf, 14, [3]float64{0, 0, 0})
	s.detail.addTorus([3]float64{0, wheelY, 0}, hubR*1.04, 0.011*scale, 0, 0, 0, 14, 6)
	s.accent.addSphere([3]float64{0, finialBotY + (wheelY-finialBotY)*0.48, 0}, 0.046*scale, 10, 8)

	// Main heavy wrought-iron wheel hoop (elliptical band along rx, rz).
	bandH := 0.095 * scale
	bandT := 0.024 * scale
	wheelSegs := 32
	mchndAddEllipticalBand(&s.frame, wheelY, rx, rz, bandT, bandH, wheelSegs)
	// Raised upper & lower bevelled trim rims on the wheel.
	mchndAddEllipticalBand(&s.accent, wheelY+bandH*0.44, rx+bandT*0.22, rz+bandT*0.22, bandT*0.45, bandH*0.18, wheelSegs)
	mchndAddEllipticalBand(&s.accent, wheelY-bandH*0.44, rx+bandT*0.22, rz+bandT*0.22, bandT*0.45, bandH*0.18, wheelSegs)

	// Inner concentric brace hoop (half radius) connected by 4 radial crossbars.
	innerRx := rx * 0.46
	innerRz := rz * 0.46
	mchndAddEllipticalBand(&s.frame, wheelY, innerRx, innerRz, bandT*0.65, bandH*0.55, 24)

	const spokes = 4
	for i := 0; i < spokes; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := [3]float64{ca * hubR * 0.85, wheelY, sa * hubR * 0.85}
		pOut := [3]float64{ca * (rx - bandT*0.5), wheelY, sa * (rz - bandT*0.5)}
		s.frame.addCylinder(pIn, pOut, 0.016*scale, 0.016*scale, 8, false, false)

		// Forged iron scroll arch brace underneath each spoke.
		midP := [3]float64{ca * (rx * 0.50), wheelY - 0.08*scale, sa * (rz * 0.50)}
		s.accent.addArchRib(
			[3]float64{ca * hubR * 0.9, wheelY - 0.04*scale, sa * hubR * 0.9},
			midP, 0.04*scale, 0.009*scale, 6,
		)
		s.accent.addArchRib(
			midP,
			[3]float64{ca * (rx - bandT*0.5), wheelY - 0.03*scale, sa * (rz - bandT*0.5)},
			-0.03*scale, 0.009*scale, 6,
		)

		// Diagonal support chains from wheel shackle rings up to collector crown.
		shacklePos := [3]float64{ca * rx, wheelY + bandH*0.58, sa * rz}
		s.accent.addTorus(shacklePos, 0.022*scale, 0.006*scale, 0, -ang, math.Pi*0.5, 10, 6)
		crownAttach := [3]float64{ca * 0.058 * scale, crownY - 0.01*scale, sa * 0.058 * scale}
		mchndAddChain(&s.accent, shacklePos, crownAttach, 0.044*scale, 0.025*scale, 0.006*scale)
	}

	// Decorative riveted iron bosses and gothic spearhead finials around outer hoop.
	rivetCount := opts.Candles * 2
	for i := 0; i < rivetCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(rivetCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		outX := ca * (rx + bandT*0.55)
		outZ := sa * (rz + bandT*0.55)
		if i%2 == 0 {
			// Aged bronze heraldic medallion boss.
			s.detail.addCylinder(
				[3]float64{ca * (rx + bandT*0.42), wheelY, sa * (rz + bandT*0.42)},
				[3]float64{ca * (rx + bandT*0.78), wheelY, sa * (rz + bandT*0.78)},
				0.024*scale, 0.018*scale, 8, false, true,
			)
		} else {
			// Forged iron rivet stud + small gothic diamond finial below the hoop.
			s.accent.addSphere([3]float64{outX, wheelY, outZ}, 0.013*scale, 8, 6)
			s.detailDark.addCrystal([3]float64{ca * rx, wheelY - bandH*0.72, sa * rz}, 0.014*scale, 0.030*scale, 4, ang)
		}
	}

	// Candle holders & dripping tallow candles around the wheel rim.
	candlePanR := math.Min(0.068*scale, (2.0*math.Pi*rAvg)/float64(opts.Candles)*0.28)
	candleR := candlePanR * 0.36
	for i := 0; i < opts.Candles; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(opts.Candles)
		ca, sa := math.Cos(ang), math.Sin(ang)
		armOut := 0.055 * scale
		cx := ca * (rx + armOut)
		cz := sa * (rz + armOut)
		panY := wheelY + bandH*0.56

		// Forged iron bracket arm from wheel rim to drip-pan.
		s.frame.addCylinder(
			[3]float64{ca * rx, wheelY + bandH*0.20, sa * rz},
			[3]float64{cx, panY, cz},
			0.011*scale, 0.009*scale, 8, true, true,
		)
		s.accent.addCylinder(
			[3]float64{ca * rx, wheelY - bandH*0.18, sa * rz},
			[3]float64{cx, panY - 0.008*scale, cz},
			0.007*scale, 0.007*scale, 6, false, false,
		)

		cH := (0.14 + rng.Float64()*0.07) * scale
		mchndAddCandleUnit(
			&s.detailDark, &s.frame, &s.wax, &s.wick, &s.flame,
			[3]float64{cx, panY, cz},
			candlePanR, candleR, cH,
			opts.Lit, true, rng,
		)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Baroque Crystal Palace Chandelier
// ---------------------------------------------------------------------------

func mchndBuildCrystal(s *mchndSlots, opts mchndOptions, rng *rand.Rand) {
	rx := opts.Width * 0.50
	rz := opts.Depth * 0.50
	rAvg := (rx + rz) * 0.5
	H := opts.Height
	scale := math.Max(0.70, math.Min(1.65, rAvg/0.68))

	// Vertical layout:
	// Bottom crystal ball finial at y = 0, lower tier bowl at 0.24*H,
	// upper tier bowl at 0.52*H, crystal crown at 0.72*H, ceiling canopy at H.
	finialY := 0.045 * scale
	lowerBowlY := math.Max(0.24*H, 0.28*scale)
	upperBowlY := math.Max(lowerBowlY+0.26*H, lowerBowlY+0.24*scale)
	crownY := math.Max(upperBowlY+0.18*H, upperBowlY+0.18*scale)
	if crownY > H-0.22*scale {
		crownY = H - 0.22*scale
	}
	if upperBowlY > crownY-0.14*scale {
		upperBowlY = crownY - 0.14*scale
	}

	// Ornate gilded brass canopy rose & delicate brass chain down to crown.
	chainTopY := mchndAddCanopyRose(&s.frame, &s.accent, H, scale*0.95)
	mchndAddChain(&s.accent,
		[3]float64{0, chainTopY, 0},
		[3]float64{0, crownY + 0.06*scale, 0},
		0.036*scale, 0.022*scale, 0.005*scale,
	)

	// Central turned gilded brass spine & faceted crystal baluster urns.
	s.frame.addCylinder([3]float64{0, finialY + 0.04*scale, 0}, [3]float64{0, crownY + 0.05*scale, 0}, 0.015*scale, 0.012*scale, 12, false, false)

	// Large faceted crystal ball pendant finial at bottom.
	s.detail.addCrystal([3]float64{0, finialY, 0}, 0.048*scale, 0.056*scale, 8, 0)
	s.accent.addTorus([3]float64{0, finialY + 0.056*scale, 0}, 0.018*scale, 0.005*scale, 0, 0, 0, 10, 6)

	// Lower Baroque brass collector bowl & crystal baluster urn above it.
	lowerBowlProf := [][2]float64{
		{0.002, -0.09 * scale},
		{0.036 * scale, -0.07 * scale},
		{0.088 * scale, -0.03 * scale},
		{0.115 * scale, 0.02 * scale},
		{0.096 * scale, 0.055 * scale},
		{0.045 * scale, 0.075 * scale},
		{0.002, 0.08 * scale},
	}
	s.frame.addLathe(lowerBowlProf, 16, [3]float64{0, lowerBowlY, 0})
	s.accent.addTorus([3]float64{0, lowerBowlY + 0.02*scale, 0}, 0.118*scale, 0.010*scale, 0, 0, 0, 18, 6)

	// Faceted crystal baluster vase between lower and upper bowls.
	midColumnY := (lowerBowlY + upperBowlY) * 0.5
	vaseH := (upperBowlY - lowerBowlY) * 0.42
	vaseProf := [][2]float64{
		{0.024 * scale, -vaseH},
		{0.062 * scale, -vaseH * 0.55},
		{0.076 * scale, 0.0},
		{0.054 * scale, vaseH * 0.55},
		{0.026 * scale, vaseH},
	}
	s.detail.addLathe(vaseProf, 10, [3]float64{0, midColumnY, 0})
	s.accent.addTorus([3]float64{0, midColumnY - vaseH, 0}, 0.034*scale, 0.007*scale, 0, 0, 0, 12, 6)
	s.accent.addTorus([3]float64{0, midColumnY + vaseH, 0}, 0.034*scale, 0.007*scale, 0, 0, 0, 12, 6)

	// Upper brass collector bowl.
	upperBowlProf := [][2]float64{
		{0.002, -0.055 * scale},
		{0.058 * scale, -0.025 * scale},
		{0.084 * scale, 0.015 * scale},
		{0.062 * scale, 0.045 * scale},
		{0.028 * scale, 0.060 * scale},
		{0.002, 0.065 * scale},
	}
	s.frame.addLathe(upperBowlProf, 14, [3]float64{0, upperBowlY, 0})
	s.accent.addTorus([3]float64{0, upperBowlY + 0.015*scale, 0}, 0.086*scale, 0.008*scale, 0, 0, 0, 16, 6)

	// Upper crystal coronet crown ring.
	crownRx := rx * 0.28
	crownRz := rz * 0.28
	mchndAddEllipticalBand(&s.accent, crownY, crownRx, crownRz, 0.012*scale, 0.036*scale, 20)
	for i := 0; i < 8; i++ {
		ang := float64(i) * 2.0 * math.Pi / 8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.frame.addCylinder(
			[3]float64{0, crownY + 0.04*scale, 0},
			[3]float64{ca * crownRx, crownY, sa * crownRz},
			0.006*scale, 0.006*scale, 6, false, false,
		)
		s.detail.addCrystal(
			[3]float64{ca * crownRx, crownY + 0.042*scale, sa * crownRz},
			0.013*scale, 0.034*scale, 6, ang,
		)
	}

	// Lower tier sweeping S-scroll arms & candles.
	candlePanR := math.Min(0.056*scale, (2.0*math.Pi*rAvg)/float64(opts.Candles)*0.26)
	candleR := candlePanR * 0.26
	lowerTips := make([][3]float64, opts.Candles)
	for i := 0; i < opts.Candles; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(opts.Candles)
		ca, sa := math.Cos(ang), math.Sin(ang)
		armPts := mchndBaroqueScrollPath(ca, sa, 0.10*scale, rx, rz, lowerBowlY, lowerBowlY+0.12*scale, 0.14*scale)
		s.frame.addTubePath(armPts, 0.011*scale, 0.008*scale, 8)

		// Small scroll volute accent under the belly of the arm.
		belly := armPts[len(armPts)/2]
		s.accent.addTorus(
			[3]float64{belly[0], belly[1] - 0.022*scale, belly[2]},
			0.022*scale, 0.005*scale, 0, -ang, math.Pi*0.5, 10, 6,
		)
		// Hanging faceted crystal teardrop beneath arm elbow.
		s.detail.addCrystal(
			[3]float64{belly[0], belly[1] - 0.068*scale, belly[2]},
			0.016*scale, 0.040*scale, 6, ang,
		)

		tip := armPts[len(armPts)-1]
		lowerTips[i] = tip

		cH := (0.16 + rng.Float64()*0.03) * scale
		mchndAddCandleUnit(
			&s.detail, &s.accent, &s.wax, &s.wick, &s.flame,
			tip, candlePanR, candleR, cH,
			opts.Lit, false, rng,
		)

		// 3 hanging crystal teardrops around each bobeche rim.
		for k := 0; k < 3; k++ {
			da := ang + float64(k-1)*0.85
			dx := tip[0] + math.Cos(da)*candlePanR*0.85
			dz := tip[2] + math.Sin(da)*candlePanR*0.85
			s.detail.addCrystal([3]float64{dx, tip[1] - 0.032*scale, dz}, 0.010*scale, 0.026*scale, 6, da)
		}
	}

	// Draped prism crystal bead festoons swooping between adjacent lower-tier arms.
	for i := 0; i < opts.Candles; i++ {
		p0 := lowerTips[i]
		p1 := lowerTips[(i+1)%opts.Candles]
		p0[1] -= 0.015 * scale
		p1[1] -= 0.015 * scale
		mchndAddCrystalFestoon(&s.detailDark, p0, p1, 0.13*scale, 0.011*scale, 7)
	}

	// Upper tier sweeping S-scroll arms (half count, min 4, staggered by half step).
	upperCount := opts.Candles / 2
	if upperCount < 4 {
		upperCount = 4
	}
	upperRx := rx * 0.62
	upperRz := rz * 0.62
	upperTips := make([][3]float64, upperCount)
	for i := 0; i < upperCount; i++ {
		ang := (float64(i) + 0.5) * 2.0 * math.Pi / float64(upperCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		armPts := mchndBaroqueScrollPath(ca, sa, 0.075*scale, upperRx, upperRz, upperBowlY, upperBowlY+0.09*scale, 0.09*scale)
		s.frame.addTubePath(armPts, 0.009*scale, 0.007*scale, 8)

		tip := armPts[len(armPts)-1]
		upperTips[i] = tip

		cH := (0.13 + rng.Float64()*0.025) * scale
		mchndAddCandleUnit(
			&s.detail, &s.accent, &s.wax, &s.wick, &s.flame,
			tip, candlePanR*0.86, candleR*0.92, cH,
			opts.Lit, false, rng,
		)
		s.detail.addCrystal([3]float64{tip[0], tip[1] - 0.036*scale, tip[2]}, 0.011*scale, 0.028*scale, 6, ang)

		// Sweeping prism festoon from upper crown down to each upper arm tip.
		crownPt := [3]float64{ca * crownRx, crownY - 0.012*scale, sa * crownRz}
		mchndAddCrystalFestoon(&s.detailDark, crownPt, [3]float64{tip[0], tip[1] - 0.01*scale, tip[2]}, 0.09*scale, 0.009*scale, 7)
	}

	// Sweeping festoons linking upper tier tips down to lower tier.
	for i := 0; i < upperCount; i++ {
		p0 := upperTips[i]
		p1 := upperTips[(i+1)%upperCount]
		p0[1] -= 0.012 * scale
		p1[1] -= 0.012 * scale
		mchndAddCrystalFestoon(&s.detailDark, p0, p1, 0.09*scale, 0.009*scale, 6)
	}
}

func mchndBaroqueScrollPath(ca, sa, rStart, rxEnd, rzEnd, yStart, yEnd, dip float64) [][3]float64 {
	const steps = 10
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Smooth S-curve radial expansion and graceful dip-then-rise profile.
		ease := t * t * (3.0 - 2.0*t)
		x := ca * (rStart + (rxEnd-rStart)*ease)
		z := sa * (rStart + (rzEnd-rStart)*ease)
		y := yStart + (yEnd-yStart)*t - math.Sin(t*math.Pi)*dip*(1.0-0.35*t)
		pts[i] = [3]float64{x, y, z}
	}
	return pts
}

func mchndAddCrystalFestoon(b *mchndBuilder, p0, p1 [3]float64, sag, beadR float64, beads int) {
	if beads < 3 {
		beads = 3
	}
	for i := 1; i <= beads; i++ {
		t := float64(i) / float64(beads+1)
		drop := 4.0 * t * (1.0 - t) * sag
		p := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t - drop,
			p0[2] + (p1[2]-p0[2])*t,
		}
		b.addCrystal(p, beadR, beadR*1.35, 6, t*math.Pi)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Rustic Alpine Tavern / Lodge Antler Chandelier
// ---------------------------------------------------------------------------

func mchndBuildAntler(s *mchndSlots, opts mchndOptions, rng *rand.Rand) {
	rx := opts.Width * 0.50
	rz := opts.Depth * 0.50
	rAvg := (rx + rz) * 0.5
	H := opts.Height
	scale := math.Max(0.70, math.Min(1.65, rAvg/0.73))

	// Vertical layout:
	// Bottom bronze acorn finial at y = 0, central bronze hub at 0.26*H,
	// upper collector ring at 0.62*H, ceiling canopy at H.
	hubY := math.Max(0.26*H, 0.24*scale)
	crownY := math.Max(hubY+0.30*H, hubY+0.28*scale)
	if crownY > H-0.22*scale {
		crownY = H - 0.22*scale
	}

	// Rustic bronze canopy medallion & forged iron chain.
	chainTopY := mchndAddCanopyRose(&s.frame, &s.accent, H, scale)
	mchndAddChain(&s.accent,
		[3]float64{0, chainTopY, 0},
		[3]float64{0, crownY + 0.05*scale, 0},
		0.048*scale, 0.028*scale, 0.007*scale,
	)

	// Upper bronze collector collar & central iron rod down to hub.
	s.frame.addLathe([][2]float64{
		{0.002, -0.04 * scale},
		{0.048 * scale, -0.02 * scale},
		{0.052 * scale, 0.02 * scale},
		{0.028 * scale, 0.048 * scale},
		{0.002, 0.052 * scale},
	}, 12, [3]float64{0, crownY, 0})
	s.accent.addCylinder([3]float64{0, hubY + 0.06*scale, 0}, [3]float64{0, crownY - 0.03*scale, 0}, 0.014*scale, 0.012*scale, 8, false, false)

	// Hammered patinated bronze central hub & lower acorn finial.
	hubR := math.Min(0.14*scale, rAvg*0.26)
	hubProf := [][2]float64{
		{0.002, 0.0},
		{0.028 * scale, hubY * 0.28},
		{0.044 * scale, hubY * 0.50},
		{0.024 * scale, hubY * 0.70},
		{hubR * 0.84, hubY - 0.055*scale},
		{hubR, hubY - 0.025*scale},
		{hubR, hubY + 0.035*scale},
		{hubR * 0.78, hubY + 0.065*scale},
		{0.036 * scale, hubY + 0.095*scale},
		{0.002, hubY + 0.105*scale},
	}
	s.frame.addLathe(hubProf, 14, [3]float64{0, 0, 0})
	s.accent.addTorus([3]float64{0, hubY + 0.005*scale, 0}, hubR*1.03, 0.010*scale, 0, 0, 0, 14, 6)

	// 3 forged iron support chains from bronze hub outer ring up to collector crown.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := [3]float64{ca * rx * 0.62, hubY + 0.12*scale, sa * rz * 0.62}
		pTop := [3]float64{ca * 0.044 * scale, crownY - 0.01*scale, sa * 0.044 * scale}
		s.frame.addTorus(pBot, 0.018*scale, 0.005*scale, 0, -ang, math.Pi*0.5, 8, 6)
		mchndAddChain(&s.accent, pBot, pTop, 0.042*scale, 0.024*scale, 0.0055*scale)
	}

	// Woven branching bone antlers: primary sweeping outer beams + inner woven crown beams.
	beamCount := opts.Candles
	if beamCount > 10 {
		beamCount = 10
	}
	for i := 0; i < beamCount; i++ {
		baseAng := float64(i) * 2.0 * math.Pi / float64(beamCount)
		sweepDir := 1.0
		if i%2 == 1 {
			sweepDir = -1.0
		}
		jitter := (rng.Float64() - 0.5) * 0.10
		mchndAddAntlerBeam(&s.detail, &s.frame, baseAng+jitter, sweepDir, hubR*0.92, rx, rz, hubY, scale, rng)
	}

	// Inner bronze structural ring hidden inside the woven antlers to anchor the candle cups.
	mchndAddEllipticalBand(&s.frame, hubY+0.06*scale, rx*0.76, rz*0.76, 0.016*scale, 0.028*scale, 24)

	// Candles mounted around the antler crown with rustic bronze drip-pans,
	// beeswax pillars, and open-top flared parchment candle shades.
	candlePanR := math.Min(0.064*scale, (2.0*math.Pi*rAvg)/float64(opts.Candles)*0.27)
	candleR := candlePanR * 0.34
	for i := 0; i < opts.Candles; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(opts.Candles)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * (rx * 0.90)
		cz := sa * (rz * 0.90)
		panY := hubY + 0.11*scale + (rng.Float64()-0.5)*0.016*scale

		// Bronze mounting bracket from inner ring to candle cup.
		s.frame.addCylinder(
			[3]float64{ca * (rx * 0.76), hubY + 0.06*scale, sa * (rz * 0.76)},
			[3]float64{cx, panY, cz},
			0.010*scale, 0.008*scale, 6, true, true,
		)

		cH := (0.13 + rng.Float64()*0.04) * scale
		mchndAddCandleUnit(
			&s.frame, &s.accent, &s.wax, &s.wick, &s.flame,
			[3]float64{cx, panY, cz},
			candlePanR, candleR, cH,
			opts.Lit, false, rng,
		)

		// Rustic open-top flared parchment shade collar around the upper candle.
		shadeBotY := panY + cH*0.52
		shadeTopY := panY + cH*1.12
		shadeRBot := candlePanR * 1.18
		shadeRTop := candlePanR * 0.78
		mchndAddOpenConeShade(&s.detailDark, [3]float64{cx, shadeBotY, cz}, shadeTopY-shadeBotY, shadeRBot, shadeRTop, 0.003*scale, 12)
		s.frame.addTorus([3]float64{cx, shadeBotY, cz}, shadeRBot, 0.0035*scale, 0, 0, 0, 12, 5)
		s.frame.addTorus([3]float64{cx, shadeTopY, cz}, shadeRTop, 0.0035*scale, 0, 0, 0, 12, 5)
	}
}

func mchndAddAntlerBeam(
	antlerB, burrB *mchndBuilder,
	baseAng, sweepDir, rHub, rx, rz, hubY, scale float64,
	rng *rand.Rand,
) {
	// Dark bronze/bone burr collar where the antler exits the central hub.
	start := [3]float64{math.Cos(baseAng) * rHub, hubY + 0.01*scale, math.Sin(baseAng) * rHub}
	burrB.addSphere(start, 0.026*scale, 8, 6)

	// Main sweeping curved antler beam (8 segments).
	const segs = 8
	pts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := baseAng + sweepDir*t*(0.78+0.18*t)
		radFrac := 0.16 + 0.84*math.Sin(t*math.Pi*0.62)
		x := math.Cos(ang) * (rHub + (rx-rHub)*radFrac)
		z := math.Sin(ang) * (rHub + (rz-rHub)*radFrac)
		// Sweeps outward, dips slightly, then curves upward like real red-deer/elk beams.
		y := hubY + (-0.04*math.Sin(t*math.Pi)+0.26*t*t)*scale
		pts[i] = [3]float64{x, y, z}
	}
	antlerB.addTubePath(pts, 0.024*scale, 0.006*scale, 8)
	antlerB.addSphere(pts[segs], 0.006*scale, 6, 4)

	// Sprout 3 upward-and-outward curved antler tines along the main beam.
	tineIndices := [3]int{2, 4, 6}
	tineLengths := [3]float64{0.18 * scale, 0.24 * scale, 0.16 * scale}
	for k, idx := range tineIndices {
		origin := pts[idx]
		tang := mchndNorm3(mchndSub3(pts[idx+1], pts[idx-1]))
		outDir := mchndNorm3([3]float64{origin[0], 0.0, origin[2]})
		side := 1.0
		if k%2 == 1 {
			side = -0.35
		}
		dir := mchndNorm3([3]float64{
			outDir[0]*0.55 + tang[0]*0.35*side + (rng.Float64()-0.5)*0.15,
			0.82 + rng.Float64()*0.18,
			outDir[2]*0.55 + tang[2]*0.35*side + (rng.Float64()-0.5)*0.15,
		})
		tLen := tineLengths[k] * (0.85 + rng.Float64()*0.30)
		tPts := make([][3]float64, 5)
		for j := 0; j < 5; j++ {
			u := float64(j) / 4.0
			curl := [3]float64{
				dir[0]*u - outDir[0]*0.18*u*u,
				dir[1]*u + 0.22*u*u,
				dir[2]*u - outDir[2]*0.18*u*u,
			}
			tPts[j] = mchndAdd3(origin, mchndScale3(curl, tLen))
		}
		rBase := (0.015 - float64(k)*0.0025) * scale
		antlerB.addTubePath(tPts, rBase, 0.0035*scale, 6)
		antlerB.addSphere(tPts[4], 0.0038*scale, 6, 4)
	}
}

func mchndAddOpenConeShade(b *mchndBuilder, base [3]float64, height, rBot, rTop, thick float64, sides int) {
	if sides < 6 {
		sides = 6
	}
	prof := [][2]float64{
		{rBot - thick, 0},
		{rBot, 0},
		{rTop, height},
		{rTop - thick, height},
		{rBot - thick, 0},
	}
	b.addLathe(prof, sides, base)
}

// mchndAddEllipticalBand builds a closed elliptical hoop band centered at y
// with semi-axes rx, rz, radial thickness thick, and vertical height height.
func mchndAddEllipticalBand(b *mchndBuilder, y, rx, rz, thick, height float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	halfH := height * 0.5
	halfT := thick * 0.5
	rxIn, rzIn := math.Max(0.01, rx-halfT), math.Max(0.01, rz-halfT)
	rxOut, rzOut := rx+halfT, rz+halfT

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		oB0 := [3]float64{c0 * rxOut, y - halfH, s0 * rzOut}
		oB1 := [3]float64{c1 * rxOut, y - halfH, s1 * rzOut}
		oT0 := [3]float64{c0 * rxOut, y + halfH, s0 * rzOut}
		oT1 := [3]float64{c1 * rxOut, y + halfH, s1 * rzOut}

		iB0 := [3]float64{c0 * rxIn, y - halfH, s0 * rzIn}
		iB1 := [3]float64{c1 * rxIn, y - halfH, s1 * rzIn}
		iT0 := [3]float64{c0 * rxIn, y + halfH, s0 * rzIn}
		iT1 := [3]float64{c1 * rxIn, y + halfH, s1 * rzIn}

		// Outer face.
		nOut0 := mchndNorm3([3]float64{c0 / rxOut, 0, s0 / rzOut})
		nOut1 := mchndNorm3([3]float64{c1 / rxOut, 0, s1 / rzOut})
		b.addQuad(
			b.addVert(oB0, nOut0, u0, 0),
			b.addVert(oT0, nOut0, u0, 1),
			b.addVert(oT1, nOut1, u1, 1),
			b.addVert(oB1, nOut1, u1, 0),
		)

		// Inner face.
		nIn0 := mchndScale3(nOut0, -1)
		nIn1 := mchndScale3(nOut1, -1)
		b.addQuad(
			b.addVert(iB1, nIn1, u1, 0),
			b.addVert(iT1, nIn1, u1, 1),
			b.addVert(iT0, nIn0, u0, 1),
			b.addVert(iB0, nIn0, u0, 0),
		)

		// Top face.
		nUp := [3]float64{0, 1, 0}
		b.addQuad(
			b.addVert(oT0, nUp, u0, 0),
			b.addVert(iT0, nUp, u0, 1),
			b.addVert(iT1, nUp, u1, 1),
			b.addVert(oT1, nUp, u1, 0),
		)

		// Bottom face.
		nDn := [3]float64{0, -1, 0}
		b.addQuad(
			b.addVert(iB0, nDn, u0, 0),
			b.addVert(iB1, nDn, u1, 0),
			b.addVert(oB1, nDn, u1, 1),
			b.addVert(oB0, nDn, u0, 1),
		)
	}
}

// ---------------------------------------------------------------------------
// Procedural Mesh Builder & Math Helpers (all prefixed with mchnd)
// ---------------------------------------------------------------------------

type mchndBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mchndBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mchndNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mchndBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mchndBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mchndBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mchndBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func (b *mchndBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := [3]float64{center[0] + nx*radius, center[1] + ny*radius, center[2] + nz*radius}
			b.addVert(p, [3]float64{nx, ny, nz}, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mchndBuilder) addCrystal(center [3]float64, radius, halfHeight float64, sides int, rotY float64) {
	if sides < 4 {
		sides = 4
	}
	top := [3]float64{center[0], center[1] + halfHeight, center[2]}
	bot := [3]float64{center[0], center[1] - halfHeight, center[2]}
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + float64(i)*2.0*math.Pi/float64(sides)
		ring[i] = [3]float64{
			center[0] + math.Cos(ang)*radius,
			center[1],
			center[2] + math.Sin(ang)*radius,
		}
	}
	for i := 0; i < sides; i++ {
		p0 := ring[i]
		p1 := ring[(i+1)%sides]
		nTop := mchndFaceNormal(top, p1, p0)
		vt := b.addVert(top, nTop, 0.5, 1)
		v1 := b.addVert(p1, nTop, 1, 0.5)
		v0 := b.addVert(p0, nTop, 0, 0.5)
		b.addTri(vt, v1, v0)

		nBot := mchndFaceNormal(bot, p0, p1)
		vb := b.addVert(bot, nBot, 0.5, 0)
		b0 := b.addVert(p0, nBot, 0, 0.5)
		b1 := b.addVert(p1, nBot, 1, 0.5)
		b.addTri(vb, b0, b1)
	}
}

func (b *mchndBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mchndSub3(p1, p0)
	length := mchndLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mchndScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mchndDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mchndNorm3(mchndCross3(ref, up))
	vAxis := mchndCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mchndAdd3(mchndScale3(uAxis, ca), mchndScale3(vAxis, sa))
		n := mchndNorm3(mchndAdd3(radDir, mchndScale3(up, slope)))
		q0 := mchndAdd3(p0, mchndScale3(radDir, r0))
		q1 := mchndAdd3(p1, mchndScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mchndScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mchndAdd3(mchndScale3(uAxis, ca), mchndScale3(vAxis, sa))
			b.addVert(mchndAdd3(p0, mchndScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := up
		cID := b.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mchndAdd3(mchndScale3(uAxis, ca), mchndScale3(vAxis, sa))
			b.addVert(mchndAdd3(p1, mchndScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mchndBuilder) addTubePath(pts [][3]float64, rStart, rEnd float64, sides int) {
	if len(pts) < 2 {
		return
	}
	n := len(pts) - 1
	for i := 0; i < n; i++ {
		t0 := float64(i) / float64(n)
		t1 := float64(i+1) / float64(n)
		r0 := rStart + (rEnd-rStart)*t0
		r1 := rStart + (rEnd-rStart)*t1
		b.addCylinder(pts[i], pts[i+1], r0, r1, sides, i == 0, i == n-1)
	}
}

func (b *mchndBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
	if len(profile) < 2 || sides < 6 {
		return
	}
	base := uint32(len(b.pos))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == len(profile)-1:
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(len(profile)-1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{center[0] + ca*r, center[1] + y, center[2] + sa*r}
			n := [3]float64{ca * dy, -dr, sa * dy}
			if mchndLen3(n) < 1e-7 {
				n = [3]float64{ca, 0, sa}
			}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(sides + 1)
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < sides; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			b.addQuad(a, c, d, e)
		}
	}
}

func (b *mchndBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 5 {
		tubeSegs = 5
	}
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			rp := mchndRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mchndRotXYZ(ln, tiltX, tiltY, tiltZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			b.addVert(p, rn, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mchndBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		arc := 4.0 * t * (1.0 - t) * bulgeY
		cur := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t + arc,
			p0[2] + (p1[2]-p0[2])*t,
		}
		b.addCylinder(prev, cur, thickness, thickness, 6, i == 1, i == segs)
		prev = cur
	}
}

func mchndRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = c*x-s*y, s*x+c*y
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = c*y-s*z, s*y+c*z
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func mchndAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mchndSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mchndScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mchndDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mchndCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mchndLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mchndNorm3(a [3]float64) [3]float64 {
	l := mchndLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mchndFaceNormal(a, b, c [3]float64) [3]float64 {
	return mchndNorm3(mchndCross3(mchndSub3(b, a), mchndSub3(c, a)))
}

func mchndCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
