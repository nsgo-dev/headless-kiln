package meshwr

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

// mwstrCommand builds the broadcast-pro, boxing and lucha styles of kiln gen mesh wrestling, the models kiln gen mesh wrestlingring made before it was merged into wrestling.
var mwstrCommand = &clikit.Command{
	Name:   "meshwrestling",
	Define: mwstrDefine,
}

const (
	mwstrStylePro    = "pro"
	mwstrStyleBoxing = "boxing"
	mwstrStyleLucha  = "lucha"

	mwstrDefaultStyle = mwstrStylePro
	mwstrDefaultSeed  = int64(1)
	mwstrCylSegs      = 12
)

type mwstrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mwstrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ropes     int        `json:"ropes"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwstrResult struct {
	clikit.Result
	mwstrReport
}

func mwstrDefaultOptions() mwstrOptions {
	return mwstrOptions{
		Style:  mwstrDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Lit:    true,
		Seed:   mwstrDefaultSeed,
	}
}

func mwstrStyleDefaults(style string) (w, d, h float64, ropes int) {
	switch style {
	case mwstrStyleBoxing:
		return 6.0, 6.0, 2.45, 4
	case mwstrStyleLucha:
		return 5.8, 5.8, 2.40, 3
	default: // pro
		return 6.2, 6.2, 2.55, 3
	}
}

func mwstrValidStyle(style string) bool {
	switch style {
	case mwstrStylePro, mwstrStyleBoxing, mwstrStyleLucha:
		return true
	default:
		return false
	}
}

func mwstrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mwstrDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "ring `style`: pro, boxing, or lucha")
	fs.Float64Var(&width, "width", defaults.Width, "ring platform `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "ring platform `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall corner post `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate LED corner ring posts and apron broadcast strips")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for skirt pleat and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wrestling takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wrestling needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwstrValidStyle(style) {
			return clikit.Usagef("-style must be pro, boxing, or lucha, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := mwstrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mwstrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwstrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwrestling"},
			mwstrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, ropes=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ropes, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Materials & Rig
// -----------------------------------------------------------------------------

type mwstrMaterialSpec struct {
	name      string
	baseColor [3]float64
	metallic  float32
	roughness float32
	emissive  [3]float64
}

type mwstrRig struct {
	canvas      *mwstrMesh
	canvasTrim  *mwstrMesh
	apron       *mwstrMesh
	apronAccent *mwstrMesh
	steel       *mwstrMesh
	chrome      *mwstrMesh
	padRed      *mwstrMesh
	padBlue     *mwstrMesh
	padWhite    *mwstrMesh
	ropeMain    *mwstrMesh
	floorMat    *mwstrMesh
	wood        *mwstrMesh
	brass       *mwstrMesh
	ledLit      *mwstrMesh
	ledOff      *mwstrMesh
}

func mwstrNewRig() *mwstrRig {
	return &mwstrRig{
		canvas:      &mwstrMesh{},
		canvasTrim:  &mwstrMesh{},
		apron:       &mwstrMesh{},
		apronAccent: &mwstrMesh{},
		steel:       &mwstrMesh{},
		chrome:      &mwstrMesh{},
		padRed:      &mwstrMesh{},
		padBlue:     &mwstrMesh{},
		padWhite:    &mwstrMesh{},
		ropeMain:    &mwstrMesh{},
		floorMat:    &mwstrMesh{},
		wood:        &mwstrMesh{},
		brass:       &mwstrMesh{},
		ledLit:      &mwstrMesh{},
		ledOff:      &mwstrMesh{},
	}
}

func mwstrMaterialSlots(rig *mwstrRig, style string) []struct {
	mesh *mwstrMesh
	spec mwstrMaterialSpec
} {
	canvasSpec := mwstrMaterialSpec{
		name:      "championship_ring_canvas",
		baseColor: mwstrRGB(0xeb, 0xe8, 0xe0),
		metallic:  0.0,
		roughness: 0.88,
	}
	canvasTrimSpec := mwstrMaterialSpec{
		name:      "canvas_border_trim",
		baseColor: mwstrRGB(0x1f, 0x22, 0x2a),
		metallic:  0.0,
		roughness: 0.82,
	}
	apronSpec := mwstrMaterialSpec{
		name:      "pleated_black_apron",
		baseColor: mwstrRGB(0x14, 0x15, 0x19),
		metallic:  0.0,
		roughness: 0.78,
	}
	apronAccentSpec := mwstrMaterialSpec{
		name:      "apron_broadcast_trim",
		baseColor: mwstrRGB(0xc8, 0x22, 0x28),
		metallic:  0.05,
		roughness: 0.52,
	}
	padRedSpec := mwstrMaterialSpec{
		name:      "turnbuckle_pad_red",
		baseColor: mwstrRGB(0xc8, 0x1e, 0x24),
		metallic:  0.02,
		roughness: 0.44,
	}
	padBlueSpec := mwstrMaterialSpec{
		name:      "turnbuckle_pad_blue",
		baseColor: mwstrRGB(0x1a, 0x4c, 0x9c),
		metallic:  0.02,
		roughness: 0.44,
	}
	padWhiteSpec := mwstrMaterialSpec{
		name:      "turnbuckle_pad_white",
		baseColor: mwstrRGB(0xf0, 0xee, 0xe8),
		metallic:  0.0,
		roughness: 0.48,
	}
	ropeMainSpec := mwstrMaterialSpec{
		name:      "wrapped_ring_rope_dark",
		baseColor: mwstrRGB(0x20, 0x22, 0x28),
		metallic:  0.0,
		roughness: 0.62,
	}
	ledLitSpec := mwstrMaterialSpec{
		name:      "emissive_ring_led",
		baseColor: mwstrRGB(0x66, 0xd8, 0xff),
		metallic:  0.0,
		roughness: 0.20,
		emissive:  [3]float64{1.15, 2.45, 3.20},
	}

	switch style {
	case mwstrStyleBoxing:
		canvasSpec = mwstrMaterialSpec{
			name:      "boxing_ring_canvas",
			baseColor: mwstrRGB(0xdc, 0xe3, 0xec),
			metallic:  0.0,
			roughness: 0.88,
		}
		canvasTrimSpec = mwstrMaterialSpec{
			name:      "boxing_canvas_border",
			baseColor: mwstrRGB(0x1c, 0x35, 0x64),
			metallic:  0.0,
			roughness: 0.82,
		}
		apronSpec = mwstrMaterialSpec{
			name:      "pleated_navy_apron",
			baseColor: mwstrRGB(0x16, 0x27, 0x4c),
			metallic:  0.0,
			roughness: 0.82,
		}
		apronAccentSpec = mwstrMaterialSpec{
			name:      "championship_gold_trim",
			baseColor: mwstrRGB(0xd8, 0xa8, 0x32),
			metallic:  0.35,
			roughness: 0.42,
		}
		ropeMainSpec = mwstrMaterialSpec{
			name:      "boxing_rope_white",
			baseColor: mwstrRGB(0xf2, 0xf0, 0xea),
			metallic:  0.0,
			roughness: 0.58,
		}
		ledLitSpec = mwstrMaterialSpec{
			name:      "emissive_ring_led",
			baseColor: mwstrRGB(0xff, 0xdc, 0x86),
			metallic:  0.0,
			roughness: 0.22,
			emissive:  [3]float64{2.80, 2.05, 0.85},
		}
	case mwstrStyleLucha:
		canvasSpec = mwstrMaterialSpec{
			name:      "lucha_arena_canvas",
			baseColor: mwstrRGB(0xf2, 0xe6, 0xce),
			metallic:  0.0,
			roughness: 0.88,
		}
		canvasTrimSpec = mwstrMaterialSpec{
			name:      "lucha_turquoise_trim",
			baseColor: mwstrRGB(0x12, 0x9b, 0x9e),
			metallic:  0.0,
			roughness: 0.72,
		}
		apronSpec = mwstrMaterialSpec{
			name:      "lucha_crimson_apron",
			baseColor: mwstrRGB(0xa6, 0x16, 0x24),
			metallic:  0.0,
			roughness: 0.80,
		}
		apronAccentSpec = mwstrMaterialSpec{
			name:      "lucha_gold_trim",
			baseColor: mwstrRGB(0xe8, 0xb2, 0x24),
			metallic:  0.22,
			roughness: 0.42,
		}
		padRedSpec = mwstrMaterialSpec{
			name:      "lucha_crimson_pad",
			baseColor: mwstrRGB(0xd4, 0x1a, 0x2a),
			metallic:  0.02,
			roughness: 0.44,
		}
		padBlueSpec = mwstrMaterialSpec{
			name:      "lucha_turquoise_pad",
			baseColor: mwstrRGB(0x10, 0xa8, 0xaa),
			metallic:  0.02,
			roughness: 0.44,
		}
		padWhiteSpec = mwstrMaterialSpec{
			name:      "lucha_gold_pad",
			baseColor: mwstrRGB(0xec, 0xb8, 0x2a),
			metallic:  0.10,
			roughness: 0.42,
		}
		ropeMainSpec = mwstrMaterialSpec{
			name:      "lucha_rope_white",
			baseColor: mwstrRGB(0xf6, 0xf0, 0xe2),
			metallic:  0.0,
			roughness: 0.56,
		}
		ledLitSpec = mwstrMaterialSpec{
			name:      "emissive_ring_led",
			baseColor: mwstrRGB(0xff, 0xc8, 0x42),
			metallic:  0.0,
			roughness: 0.22,
			emissive:  [3]float64{3.00, 1.85, 0.35},
		}
	}

	return []struct {
		mesh *mwstrMesh
		spec mwstrMaterialSpec
	}{
		{rig.canvas, canvasSpec},
		{rig.canvasTrim, canvasTrimSpec},
		{rig.apron, apronSpec},
		{rig.apronAccent, apronAccentSpec},
		{rig.steel, mwstrMaterialSpec{
			name:      "heavy_ring_steel",
			baseColor: mwstrRGB(0x3a, 0x3f, 0x47),
			metallic:  0.84,
			roughness: 0.38,
		}},
		{rig.chrome, mwstrMaterialSpec{
			name:      "chrome_tension_hardware",
			baseColor: mwstrRGB(0xc8, 0xce, 0xd6),
			metallic:  0.94,
			roughness: 0.20,
		}},
		{rig.padRed, padRedSpec},
		{rig.padBlue, padBlueSpec},
		{rig.padWhite, padWhiteSpec},
		{rig.ropeMain, ropeMainSpec},
		{rig.floorMat, mwstrMaterialSpec{
			name:      "ringside_floor_mat",
			baseColor: mwstrRGB(0x1c, 0x1e, 0x22),
			metallic:  0.0,
			roughness: 0.90,
		}},
		{rig.wood, mwstrMaterialSpec{
			name:      "ringside_hardwood",
			baseColor: mwstrRGB(0x6e, 0x44, 0x24),
			metallic:  0.0,
			roughness: 0.64,
		}},
		{rig.brass, mwstrMaterialSpec{
			name:      "polished_ring_brass",
			baseColor: mwstrRGB(0xd4, 0xa2, 0x34),
			metallic:  0.90,
			roughness: 0.24,
		}},
		{rig.ledLit, ledLitSpec},
		{rig.ledOff, mwstrMaterialSpec{
			name:      "unlit_ring_led",
			baseColor: mwstrRGB(0x28, 0x2e, 0x36),
			metallic:  0.12,
			roughness: 0.26,
		}},
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mwstrBuild(opts mwstrOptions) (*scenemodel.Built, mwstrReport, error) {
	if !mwstrValidStyle(opts.Style) {
		return nil, mwstrReport{}, fmt.Errorf("gen mesh wrestling: unknown style %q", opts.Style)
	}
	defW, defD, defH, ropeCount := mwstrStyleDefaults(opts.Style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w <= 0 {
		w = defW
	}
	if d <= 0 {
		d = defD
	}
	if h <= 0 {
		h = defH
	}

	resolved := opts
	resolved.Width = w
	resolved.Depth = d
	resolved.Height = h

	rig := mwstrNewRig()
	rng := mwstrNewRNG(opts.Seed)

	mwstrBuildRingCore(rig, rng, resolved, ropeCount)

	switch opts.Style {
	case mwstrStylePro:
		mwstrBuildProDetails(rig, rng, resolved)
	case mwstrStyleBoxing:
		mwstrBuildBoxingDetails(rig, rng, resolved)
	case mwstrStyleLucha:
		mwstrBuildLuchaDetails(rig, rng, resolved)
	}

	slots := mwstrMaterialSlots(rig, opts.Style)

	hasVerts := false
	minY := math.Inf(1)
	for _, s := range slots {
		for _, p := range s.mesh.pos {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, mwstrReport{}, errors.New("gen mesh wrestling: generated empty mesh")
	}

	shiftY := -minY
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)

	for _, s := range slots {
		if len(s.mesh.pos) == 0 || len(s.mesh.idx) == 0 {
			continue
		}
		s.mesh.ground(shiftY)
		for _, p := range s.mesh.pos {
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

		mat := scenemodel.Material{
			Name: s.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(s.spec.baseColor[0]),
				Y: float32(s.spec.baseColor[1]),
				Z: float32(s.spec.baseColor[2]),
				W: 1,
			},
			Metallic:  s.spec.metallic,
			Roughness: s.spec.roughness,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       s.mesh.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		matNames = append(matNames, s.spec.name)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "wrestlingring_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mwstrReport{}, fmt.Errorf("gen mesh wrestling: attach node: %w", err)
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

	rep := mwstrReport{
		Style:     opts.Style,
		Width:     resolved.Width,
		Depth:     resolved.Depth,
		Height:    resolved.Height,
		Ropes:     ropeCount,
		Lit:       resolved.Lit,
		Seed:      resolved.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwstrCleanVec3(bMin),
		BoundsMax: mwstrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwstrWriteGLB(outPath string, opts mwstrOptions) (mwstrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwstrReport{}, errors.New("gen mesh wrestling: output path is required")
	}
	built, rep, err := mwstrBuild(opts)
	if err != nil {
		return mwstrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwstrReport{}, fmt.Errorf("gen mesh wrestling: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwstrReport{}, fmt.Errorf("gen mesh wrestling: mkdir: %w", err)
	}
	if err := mwstrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwstrReport{}, fmt.Errorf("gen mesh wrestling: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Layout metrics & Core squared-circle builder
// -----------------------------------------------------------------------------

type mwstrLayout struct {
	halfW      float64 // half platform width
	halfD      float64 // half platform depth
	matT       float64 // protective floor mat thickness
	matMargin  float64 // ringside mat margin beyond apron
	deckY      float64 // top surface of ring canvas
	deckThick  float64 // thickness of padded canvas deck
	postInset  float64 // inset from apron edge to corner post center
	postHalfW  float64 // corner post X coordinate magnitude
	postHalfD  float64 // corner post Z coordinate magnitude
	postRadius float64 // corner steel post radius
	postTopY   float64 // top of corner posts
	ropeYs     []float64
}

func mwstrComputeLayout(opts mwstrOptions, ropeCount int) mwstrLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	matT := 0.045
	matMargin := math.Max(0.85, math.Min(w, d)*0.18)
	deckY := math.Max(matT+0.35, h*0.41)
	deckThick := math.Min(0.18, (deckY-matT)*0.22)
	postInset := math.Max(0.32, math.Min(w, d)*0.078)
	postHalfW := math.Max(0.25, halfW-postInset)
	postHalfD := math.Max(0.25, halfD-postInset)
	postRadius := math.Max(0.055, math.Min(w, d)*0.014)
	postTopY := h

	usableH := math.Max(0.45, postTopY-deckY)
	ropeBottom := deckY + usableH*0.26
	ropeTop := deckY + usableH*0.86
	ropeYs := make([]float64, ropeCount)
	if ropeCount == 1 {
		ropeYs[0] = (ropeBottom + ropeTop) * 0.5
	} else {
		for i := 0; i < ropeCount; i++ {
			t := float64(i) / float64(ropeCount-1)
			ropeYs[i] = ropeBottom + t*(ropeTop-ropeBottom)
		}
	}

	return mwstrLayout{
		halfW:      halfW,
		halfD:      halfD,
		matT:       matT,
		matMargin:  matMargin,
		deckY:      deckY,
		deckThick:  deckThick,
		postInset:  postInset,
		postHalfW:  postHalfW,
		postHalfD:  postHalfD,
		postRadius: postRadius,
		postTopY:   postTopY,
		ropeYs:     ropeYs,
	}
}

func mwstrBuildRingCore(rig *mwstrRig, rng *mwstrRNG, opts mwstrOptions, ropeCount int) {
	lay := mwstrComputeLayout(opts, ropeCount)

	// 1. Ringside protective rubberized floor mats grounded at y = 0.
	mwstrAddRingsideMats(rig, lay)

	// 2. Heavy steel under-platform frame & corner support piers.
	mwstrAddSubframe(rig, lay)

	// 3. Elevated square canvas-covered ring platform & apron border trim.
	mwstrAddCanvasDeck(rig, lay, opts.Style)

	// 4. Draped pleated ring skirt apron around all four sides.
	mwstrAddPleatedApron(rig, rng, lay, opts.Style)

	// 5. Four heavy steel corner ring posts with floor flange plates & finial caps.
	mwstrAddCornerPosts(rig, lay, opts)

	// 6. Padded turnbuckle cushions & steel tension hooks at each corner/rope level.
	mwstrAddTurnbuckles(rig, lay, opts.Style)

	// 7. Taut horizontal ring ropes connecting turnbuckle hooks on all 4 sides.
	mwstrAddRopes(rig, rng, lay, opts.Style)
}

func mwstrAddRingsideMats(rig *mwstrRig, lay mwstrLayout) {
	outerW := (lay.halfW + lay.matMargin) * 2
	outerD := (lay.halfD + lay.matMargin) * 2
	// Base continuous protective mat layer.
	rig.floorMat.addBox(0, lay.matT*0.42, 0, outerW, lay.matT*0.84, outerD)

	// Interlocking raised top tiles around the perimeter so seams catch arena light.
	tileGap := 0.018
	stripD := lay.matMargin + 0.12
	frontZ := lay.halfD + lay.matMargin*0.5 - 0.04
	sideX := lay.halfW + lay.matMargin*0.5 - 0.04

	tilesX := 6
	tileW := outerW / float64(tilesX)
	for i := 0; i < tilesX; i++ {
		cx := -outerW*0.5 + (float64(i)+0.5)*tileW
		rig.floorMat.addBox(cx, lay.matT*0.92, frontZ, tileW-tileGap, lay.matT*0.18, stripD-tileGap)
		rig.floorMat.addBox(cx, lay.matT*0.92, -frontZ, tileW-tileGap, lay.matT*0.18, stripD-tileGap)
	}
	innerSpanD := lay.halfD * 2
	tilesZ := 4
	tileD := innerSpanD / float64(tilesZ)
	for i := 0; i < tilesZ; i++ {
		cz := -innerSpanD*0.5 + (float64(i)+0.5)*tileD
		rig.floorMat.addBox(-sideX, lay.matT*0.92, cz, stripD-tileGap, lay.matT*0.18, tileD-tileGap)
		rig.floorMat.addBox(sideX, lay.matT*0.92, cz, stripD-tileGap, lay.matT*0.18, tileD-tileGap)
	}
}

func mwstrAddSubframe(rig *mwstrRig, lay mwstrLayout) {
	beamY := lay.deckY - lay.deckThick - 0.06
	frameH := lay.deckY - lay.deckThick - lay.matT
	if frameH < 0.15 {
		frameH = 0.15
	}
	subW := lay.halfW*2 - 0.16
	subD := lay.halfD*2 - 0.16

	// Perimeter steel I-beam box apron frame.
	rig.steel.addBox(0, beamY, subD*0.5-0.06, subW, 0.12, 0.10)
	rig.steel.addBox(0, beamY, -subD*0.5+0.06, subW, 0.12, 0.10)
	rig.steel.addBox(-subW*0.5+0.06, beamY, 0, 0.10, 0.12, subD)
	rig.steel.addBox(subW*0.5-0.06, beamY, 0, 0.10, 0.12, subD)

	// Center steel support columns and cross-braces.
	rig.steel.addBox(0, lay.matT+frameH*0.5, 0, 0.16, frameH, 0.16)
	rig.steel.addBox(0, beamY, 0, subW-0.14, 0.10, 0.08)
	rig.steel.addBox(0, beamY, 0, 0.08, 0.10, subD-0.14)

	// Mid-span support legs under the recessed frame.
	for _, sx := range []float64{-subW * 0.42, subW * 0.42} {
		for _, sz := range []float64{-subD * 0.42, subD * 0.42} {
			rig.steel.addBox(sx, lay.matT+frameH*0.5, sz, 0.11, frameH, 0.11)
		}
	}
}

func mwstrAddCanvasDeck(rig *mwstrRig, lay mwstrLayout, style string) {
	fullW := lay.halfW * 2
	fullD := lay.halfD * 2

	// Main padded canvas platform body.
	rig.canvas.addBox(0, lay.deckY-lay.deckThick*0.5, 0, fullW, lay.deckThick, fullD)

	// Subtle raised canvas top cushion inside the rope perimeter.
	innerW := lay.postHalfW*2 - 0.06
	innerD := lay.postHalfD*2 - 0.06
	rig.canvas.addBox(0, lay.deckY+0.006, 0, innerW, 0.014, innerD)

	// Contrasting apron edge binding strips framing the outer platform edge.
	bandW := 0.075
	bandH := 0.018
	bandY := lay.deckY + 0.005
	rig.canvasTrim.addBox(0, bandY, lay.halfD-bandW*0.5, fullW+0.01, bandH, bandW)
	rig.canvasTrim.addBox(0, bandY, -lay.halfD+bandW*0.5, fullW+0.01, bandH, bandW)
	rig.canvasTrim.addBox(-lay.halfW+bandW*0.5, bandY, 0, bandW, bandH, fullD-bandW*2+0.01)
	rig.canvasTrim.addBox(lay.halfW-bandW*0.5, bandY, 0, bandW, bandH, fullD-bandW*2+0.01)

	// Center canvas medallion / fighting-ring graphic inlay.
	centerR := math.Min(innerW, innerD) * 0.19
	switch style {
	case mwstrStyleBoxing:
		// Classic concentric boxing center ring circle.
		rig.canvasTrim.addFlatRing(0, lay.deckY+0.014, 0, centerR*0.84, centerR, 28)
		rig.padRed.addFlatRing(0, lay.deckY+0.015, 0, centerR*0.42, centerR*0.52, 24)
	case mwstrStyleLucha:
		// Vibrant Mexican arena sun-ring emblem (crimson + gold + turquoise).
		rig.padRed.addFlatRing(0, lay.deckY+0.014, 0, centerR*0.72, centerR*1.08, 28)
		rig.apronAccent.addFlatRing(0, lay.deckY+0.015, 0, centerR*0.42, centerR*0.72, 24)
		rig.canvasTrim.addFlatRing(0, lay.deckY+0.016, 0, 0, centerR*0.42, 24)
	default: // pro
		// Championship octagon/diamond center ring emblem.
		rig.canvasTrim.addFlatRing(0, lay.deckY+0.014, 0, centerR*0.76, centerR, 8)
		rig.apronAccent.addFlatRing(0, lay.deckY+0.015, 0, centerR*0.44, centerR*0.56, 8)
	}
}

func mwstrAddPleatedApron(rig *mwstrRig, rng *mwstrRNG, lay mwstrLayout, style string) {
	y0 := lay.matT + 0.025
	y1 := lay.deckY - 0.015
	if y1 <= y0+0.08 {
		return
	}
	pleatDepth := 0.022
	pleatsX := int(math.Max(10, math.Round(lay.halfW*4.2)))
	pleatsZ := int(math.Max(10, math.Round(lay.halfD*4.2)))

	// Front (+Z) and Back (-Z) pleated skirts.
	rig.apron.addPleatedSkirtZ(-lay.halfW, lay.halfW, y0, y1, lay.halfD+0.012, pleatDepth, pleatsX, 1, rng.float64()*math.Pi*2)
	rig.apron.addPleatedSkirtZ(-lay.halfW, lay.halfW, y0, y1, -lay.halfD-0.012, pleatDepth, pleatsX, -1, rng.float64()*math.Pi*2)

	// Right (+X) and Left (-X) pleated skirts.
	rig.apron.addPleatedSkirtX(-lay.halfD, lay.halfD, y0, y1, lay.halfW+0.012, pleatDepth, pleatsZ, 1, rng.float64()*math.Pi*2)
	rig.apron.addPleatedSkirtX(-lay.halfD, lay.halfD, y0, y1, -lay.halfW-0.012, pleatDepth, pleatsZ, -1, rng.float64()*math.Pi*2)

	// Upper & lower horizontal accent trim hems around all 4 apron sides.
	trimH := 0.045
	if style == mwstrStyleLucha {
		trimH = 0.068
	}
	fullW := lay.halfW*2 + 0.056
	fullD := lay.halfD*2 + 0.056
	for _, ty := range []float64{y1 - trimH*0.5, y0 + trimH*0.5} {
		rig.apronAccent.addBox(0, ty, lay.halfD+0.028, fullW, trimH, 0.018)
		rig.apronAccent.addBox(0, ty, -lay.halfD-0.028, fullW, trimH, 0.018)
		rig.apronAccent.addBox(lay.halfW+0.028, ty, 0, 0.018, trimH, fullD)
		rig.apronAccent.addBox(-lay.halfW-0.028, ty, 0, 0.018, trimH, fullD)
	}
}

func mwstrAddCornerPosts(rig *mwstrRig, lay mwstrLayout, opts mwstrOptions) {
	corners := [4][2]float64{
		{-lay.postHalfW, lay.postHalfD},  // Front-Left
		{lay.postHalfW, lay.postHalfD},   // Front-Right
		{lay.postHalfW, -lay.postHalfD},  // Back-Right
		{-lay.postHalfW, -lay.postHalfD}, // Back-Left
	}

	ledMesh := rig.ledLit
	if !opts.Lit {
		ledMesh = rig.ledOff
	}

	for idx, c := range corners {
		px, pz := c[0], c[1]
		sx := 1.0
		if px < 0 {
			sx = -1.0
		}
		sz := 1.0
		if pz < 0 {
			sz = -1.0
		}

		// Heavy bolted floor flange plate on the floor mat.
		rig.steel.addBox(px, lay.matT+0.018, pz, lay.postRadius*3.4, 0.036, lay.postRadius*3.4)
		for _, bx := range []float64{-1, 1} {
			for _, bz := range []float64{-1, 1} {
				rig.chrome.addCylinder(
					[3]float64{px + bx*lay.postRadius*1.2, lay.matT + 0.036, pz + bz*lay.postRadius*1.2},
					[3]float64{px + bx*lay.postRadius*1.2, lay.matT + 0.052, pz + bz*lay.postRadius*1.2},
					0.012, 0.012, 6, false, true,
				)
			}
		}

		// Main heavy steel corner post shaft from floor mat to postTopY.
		rig.steel.addCylinder(
			[3]float64{px, lay.matT + 0.03, pz},
			[3]float64{px, lay.postTopY - 0.05, pz},
			lay.postRadius, lay.postRadius, mwstrCylSegs, true, true,
		)

		// Deck-level reinforced collar ring.
		rig.steel.addCylinder(
			[3]float64{px, lay.deckY - 0.02, pz},
			[3]float64{px, lay.deckY + 0.07, pz},
			lay.postRadius*1.32, lay.postRadius*1.28, mwstrCylSegs, true, true,
		)

		// Top domed finial cap.
		capMesh := rig.chrome
		if opts.Style == mwstrStyleBoxing || opts.Style == mwstrStyleLucha {
			capMesh = rig.brass
		}
		capMesh.addCylinder(
			[3]float64{px, lay.postTopY - 0.05, pz},
			[3]float64{px, lay.postTopY - 0.01, pz},
			lay.postRadius*1.18, lay.postRadius*1.12, mwstrCylSegs, true, true,
		)
		capMesh.addSphere(px, lay.postTopY-0.01, pz, lay.postRadius*1.08, 0.055, lay.postRadius*1.08, 12, 8)

		// Outward-facing vertical LED post housing & diffuser strip.
		// Pro style gets full-height broadcast LED corner shrouds; boxing & lucha get sleek upper accent strips.
		outAngle := math.Atan2(sx, sz)
		ledH := (lay.postTopY - lay.deckY) * 0.78
		ledCenterY := lay.deckY + (lay.postTopY-lay.deckY)*0.48
		ledW := lay.postRadius * 1.15
		if opts.Style == mwstrStylePro {
			ledH = lay.postTopY - lay.matT - 0.16
			ledCenterY = (lay.matT + 0.08 + lay.postTopY - 0.08) * 0.5
			ledW = lay.postRadius * 1.65
		}
		outDist := lay.postRadius * 0.92
		hx := px + math.Sin(outAngle)*outDist
		hz := pz + math.Cos(outAngle)*outDist
		rig.steel.addOrientedBox(
			[3]float64{hx, ledCenterY, hz},
			[3]float64{ledW + 0.03, ledH + 0.04, 0.036},
			[3]float64{0, outAngle, 0},
		)
		lx := px + math.Sin(outAngle)*(outDist+0.02)
		lz := pz + math.Cos(outAngle)*(outDist+0.02)
		ledMesh.addOrientedBox(
			[3]float64{lx, ledCenterY, lz},
			[3]float64{ledW * 0.72, ledH * 0.94, 0.016},
			[3]float64{0, outAngle, 0},
		)

		// Corner color identity ring collar below the cap for boxing & lucha.
		if opts.Style == mwstrStyleBoxing || opts.Style == mwstrStyleLucha {
			collar := mwstrCornerPadMesh(rig, opts.Style, idx)
			collar.addCylinder(
				[3]float64{px, lay.postTopY - 0.16, pz},
				[3]float64{px, lay.postTopY - 0.06, pz},
				lay.postRadius*1.20, lay.postRadius*1.20, mwstrCylSegs, true, true,
			)
		}
	}
}

func mwstrCornerPadMesh(rig *mwstrRig, style string, cornerIdx int) *mwstrMesh {
	switch style {
	case mwstrStyleBoxing:
		// Corner 0 (Front-Left): Red; Corner 2 (Back-Right): Blue; Corners 1 & 3: Neutral White.
		switch cornerIdx {
		case 0:
			return rig.padRed
		case 2:
			return rig.padBlue
		default:
			return rig.padWhite
		}
	case mwstrStyleLucha:
		// Vibrant Mexican arena tricolor rotation: crimson, turquoise, gold, crimson.
		switch cornerIdx {
		case 0:
			return rig.padRed
		case 1:
			return rig.padBlue
		case 2:
			return rig.padWhite
		default:
			return rig.padBlue
		}
	default: // pro
		// Championship pro corners: bold crimson & white alternating.
		if cornerIdx%2 == 0 {
			return rig.padRed
		}
		return rig.padWhite
	}
}

func mwstrAddTurnbuckles(rig *mwstrRig, lay mwstrLayout, style string) {
	corners := [4][2]float64{
		{-lay.postHalfW, lay.postHalfD},
		{lay.postHalfW, lay.postHalfD},
		{lay.postHalfW, -lay.postHalfD},
		{-lay.postHalfW, -lay.postHalfD},
	}

	hookReach := math.Max(0.24, math.Min(lay.halfW, lay.halfD)*0.085)
	padRadius := 0.054
	padHeight := 0.24
	if style == mwstrStyleBoxing {
		// Boxing uses a full-height vertical corner bolster pad spanning all 4 ropes.
		padRadius = 0.064
	}

	for idx, c := range corners {
		px, pz := c[0], c[1]
		// Unit vector pointing inward diagonally from corner post toward ring center (0,0).
		inDir := mwstrNorm([3]float64{-px, 0, -pz})
		padMesh := mwstrCornerPadMesh(rig, style, idx)

		for _, ry := range lay.ropeYs {
			// Steel anchor collar on post.
			pAnchor := [3]float64{px + inDir[0]*lay.postRadius*0.85, ry, pz + inDir[2]*lay.postRadius*0.85}
			pHook := [3]float64{px + inDir[0]*(lay.postRadius+hookReach), ry, pz + inDir[2]*(lay.postRadius+hookReach)}

			// Threaded steel tension rod + barrel turnbuckle body.
			rig.chrome.addCylinder(pAnchor, pHook, 0.011, 0.011, 8, true, true)
			pMid0 := mwstrLerp3(pAnchor, pHook, 0.28)
			pMid1 := mwstrLerp3(pAnchor, pHook, 0.72)
			rig.chrome.addCylinder(pMid0, pMid1, 0.020, 0.020, 8, true, true)
			// Terminal tension hook ring where ropes attach.
			rig.chrome.addSphere(pHook[0], pHook[1], pHook[2], 0.020, 0.020, 0.020, 8, 6)

			if style != mwstrStyleBoxing {
				// Individual padded turnbuckle pillow cushions (pro & lucha style).
				pCenter := mwstrLerp3(pAnchor, pHook, 0.56)
				padMesh.addCylinder(
					[3]float64{pCenter[0], ry - padHeight*0.5, pCenter[2]},
					[3]float64{pCenter[0], ry + padHeight*0.5, pCenter[2]},
					padRadius, padRadius, 10, true, true,
				)
				// Rounded top/bottom cushion caps.
				padMesh.addSphere(pCenter[0], ry+padHeight*0.5, pCenter[2], padRadius, padRadius*0.45, padRadius, 10, 6)
				padMesh.addSphere(pCenter[0], ry-padHeight*0.5, pCenter[2], padRadius, padRadius*0.45, padRadius, 10, 6)
			}
		}

		if style == mwstrStyleBoxing && len(lay.ropeYs) >= 2 {
			// Full-length padded boxing corner bolster cushion covering the corner column.
			yBot := lay.ropeYs[0] - 0.14
			yTop := lay.ropeYs[len(lay.ropeYs)-1] + 0.14
			bolsterDist := lay.postRadius + hookReach*0.78
			bx := px + inDir[0]*bolsterDist
			bz := pz + inDir[2]*bolsterDist
			padMesh.addCylinder(
				[3]float64{bx, yBot, bz},
				[3]float64{bx, yTop, bz},
				padRadius, padRadius, 12, true, true,
			)
			padMesh.addSphere(bx, yTop, bz, padRadius, padRadius*0.5, padRadius, 12, 6)
			padMesh.addSphere(bx, yBot, bz, padRadius, padRadius*0.5, padRadius, 12, 6)
		}
	}
}

func mwstrAddRopes(rig *mwstrRig, rng *mwstrRNG, lay mwstrLayout, style string) {
	corners := [4][2]float64{
		{-lay.postHalfW, lay.postHalfD},  // FL
		{lay.postHalfW, lay.postHalfD},   // FR
		{lay.postHalfW, -lay.postHalfD},  // BR
		{-lay.postHalfW, -lay.postHalfD}, // BL
	}
	hookReach := math.Max(0.24, math.Min(lay.halfW, lay.halfD)*0.085)

	// Compute inner rope anchor points at each of the 4 corners.
	var anchors [4][2]float64
	for i, c := range corners {
		inDir := mwstrNorm([3]float64{-c[0], 0, -c[1]})
		anchors[i] = [2]float64{
			c[0] + inDir[0]*(lay.postRadius+hookReach),
			c[1] + inDir[2]*(lay.postRadius+hookReach),
		}
	}

	ropeRadius := 0.022
	if style == mwstrStyleBoxing {
		ropeRadius = 0.019
	}

	spans := 12
	for rIdx, ry := range lay.ropeYs {
		sag := 0.008 + rng.float64()*0.005
		for side := 0; side < 4; side++ {
			a := anchors[side]
			b := anchors[(side+1)%4]

			for s := 0; s < spans; s++ {
				t0 := float64(s) / float64(spans)
				t1 := float64(s+1) / float64(spans)
				sag0 := math.Sin(t0*math.Pi) * sag
				sag1 := math.Sin(t1*math.Pi) * sag

				p0 := [3]float64{
					a[0] + (b[0]-a[0])*t0,
					ry - sag0,
					a[1] + (b[1]-a[1])*t0,
				}
				p1 := [3]float64{
					a[0] + (b[0]-a[0])*t1,
					ry - sag1,
					a[1] + (b[1]-a[1])*t1,
				}

				mesh := mwstrRopeSegmentMesh(rig, style, rIdx, s)
				mesh.addCylinder(p0, p1, ropeRadius, ropeRadius, 10, s == 0, s == spans-1)
			}

			// Wrapped tape bands near each rope end.
			for _, tapeT := range []float64{0.06, 0.94} {
				p0 := [3]float64{
					a[0] + (b[0]-a[0])*(tapeT-0.012),
					ry - math.Sin(tapeT*math.Pi)*sag,
					a[1] + (b[1]-a[1])*(tapeT-0.012),
				}
				p1 := [3]float64{
					a[0] + (b[0]-a[0])*(tapeT+0.012),
					ry - math.Sin(tapeT*math.Pi)*sag,
					a[1] + (b[1]-a[1])*(tapeT+0.012),
				}
				rig.chrome.addCylinder(p0, p1, ropeRadius*1.16, ropeRadius*1.16, 10, true, true)
			}
		}
	}

	// Vertical rope spacer straps on boxing rings (2 per side) to keep 4 ropes taut and aligned.
	if style == mwstrStyleBoxing && len(lay.ropeYs) >= 2 {
		yBot := lay.ropeYs[0] - 0.02
		yTop := lay.ropeYs[len(lay.ropeYs)-1] + 0.02
		for side := 0; side < 4; side++ {
			a := anchors[side]
			b := anchors[(side+1)%4]
			for _, u := range []float64{0.33, 0.67} {
				sx := a[0] + (b[0]-a[0])*u
				sz := a[1] + (b[1]-a[1])*u
				rig.padWhite.addBox(sx, (yBot+yTop)*0.5, sz, 0.036, yTop-yBot, 0.036)
			}
		}
	}
}

func mwstrRopeSegmentMesh(rig *mwstrRig, style string, ropeIdx, segIdx int) *mwstrMesh {
	switch style {
	case mwstrStyleBoxing:
		// Classic 4-rope championship boxing: blue bottom, white mid-low, white mid-high, red top.
		switch ropeIdx {
		case 0:
			return rig.padBlue
		case 3:
			return rig.padRed
		default:
			return rig.ropeMain
		}
	case mwstrStyleLucha:
		// Vibrant striped Mexican arena ropes cycling crimson, gold, turquoise.
		switch (segIdx + ropeIdx) % 3 {
		case 0:
			return rig.padRed
		case 1:
			return rig.apronAccent
		default:
			return rig.padBlue
		}
	default: // pro
		// Championship pro wrestling: black bottom & top ropes, crimson middle rope.
		if ropeIdx == 1 {
			return rig.padRed
		}
		return rig.ropeMain
	}
}

// -----------------------------------------------------------------------------
// Steel Corner Entry Stairs Helper
// -----------------------------------------------------------------------------

func mwstrAddSteelStairs(rig *mwstrRig, lay mwstrLayout, cornerX, cornerZ float64, facingAngle float64) {
	stairW := math.Max(0.76, math.Min(lay.halfW, lay.halfD)*0.30)
	stairH := lay.deckY - lay.matT - 0.04
	if stairH < 0.30 {
		stairH = 0.30
	}
	steps := 4
	stepRise := stairH / float64(steps)
	stepRun := 0.24
	totalRun := stepRun * float64(steps)

	// Place steps adjacent to the apron outside the corner.
	dirX := math.Sin(facingAngle)
	dirZ := math.Cos(facingAngle)
	baseCenter := [3]float64{
		cornerX + dirX*(totalRun*0.5+0.08),
		lay.matT,
		cornerZ + dirZ*(totalRun*0.5+0.08),
	}

	// Build each solid steel step tier from the mat up to its tread height.
	for i := 0; i < steps; i++ {
		// Step 0 is highest (closest to apron); step steps-1 is lowest (outermost).
		tierH := float64(steps-i) * stepRise
		localZ := -totalRun*0.5 + (float64(i)+0.5)*stepRun
		worldOff := mwstrRotY([3]float64{0, tierH * 0.5, localZ}, facingAngle)
		center := mwstrAdd(baseCenter, worldOff)
		rig.steel.addOrientedBox(center, [3]float64{stairW, tierH, stepRun * 0.98}, [3]float64{0, facingAngle, 0})

		// Anti-slip chrome tread nose strip along front edge of each step.
		noseOff := mwstrRotY([3]float64{0, tierH + 0.008, localZ + stepRun*0.38}, facingAngle)
		rig.chrome.addOrientedBox(mwstrAdd(baseCenter, noseOff), [3]float64{stairW * 0.94, 0.014, 0.036}, [3]float64{0, facingAngle, 0})
	}

	// Side recessed grip handles & steel skirt sideplates.
	for _, side := range []float64{-1, 1} {
		gripOff := mwstrRotY([3]float64{side * (stairW*0.5 + 0.015), stairH * 0.52, -totalRun * 0.16}, facingAngle)
		rig.chrome.addOrientedBox(mwstrAdd(baseCenter, gripOff), [3]float64{0.022, 0.022, 0.24}, [3]float64{0, facingAngle, 0})
	}
}

// -----------------------------------------------------------------------------
// Style-specific details: Pro, Boxing, Lucha
// -----------------------------------------------------------------------------

func mwstrBuildProDetails(rig *mwstrRig, _ *mwstrRNG, opts mwstrOptions) {
	lay := mwstrComputeLayout(opts, 3)

	// 1. Dual heavy steel corner entry stairs at diagonally opposite corners.
	mwstrAddSteelStairs(rig, lay, -lay.halfW+0.55, lay.halfD, 0)
	mwstrAddSteelStairs(rig, lay, lay.halfW-0.55, -lay.halfD, math.Pi)

	// 2. Dramatic broadcast LED apron panels along all 4 sides of the ring skirt.
	ledMesh := rig.ledLit
	if !opts.Lit {
		ledMesh = rig.ledOff
	}
	panelY := (lay.matT + lay.deckY) * 0.52
	panelH := (lay.deckY - lay.matT) * 0.34
	panelW := lay.halfW * 1.48
	panelD := lay.halfD * 1.48

	// Front & back broadcast LED ribbons in steel bezels.
	for _, zSign := range []float64{1, -1} {
		zPos := zSign * (lay.halfD + 0.036)
		rig.steel.addBox(0, panelY, zPos, panelW+0.08, panelH+0.05, 0.024)
		ledMesh.addBox(0, panelY, zPos+zSign*0.014, panelW, panelH, 0.012)
	}
	// Left & right broadcast LED ribbons.
	for _, xSign := range []float64{1, -1} {
		xPos := xSign * (lay.halfW + 0.036)
		rig.steel.addBox(xPos, panelY, 0, 0.024, panelH+0.05, panelD+0.08)
		ledMesh.addBox(xPos+xSign*0.014, panelY, 0, 0.012, panelH, panelD)
	}
}

func mwstrBuildBoxingDetails(rig *mwstrRig, _ *mwstrRNG, opts mwstrOptions) {
	lay := mwstrComputeLayout(opts, 4)

	// 1. Single compact steel entry staircase at the back-left neutral corner.
	mwstrAddSteelStairs(rig, lay, -lay.halfW+0.55, -lay.halfD, math.Pi)

	// 2. Classic broadcast apron strips along front and sides (subtle warm arena lights).
	ledMesh := rig.ledLit
	if !opts.Lit {
		ledMesh = rig.ledOff
	}
	stripY := lay.deckY - 0.14
	for _, zSign := range []float64{1, -1} {
		rig.steel.addBox(0, stripY, zSign*(lay.halfD+0.034), lay.halfW*1.35, 0.055, 0.020)
		ledMesh.addBox(0, stripY, zSign*(lay.halfD+0.044), lay.halfW*1.28, 0.030, 0.010)
	}

	// 3. Corner stools & water buckets outside the Red (front-left) and Blue (back-right) corners.
	stoolOffset := lay.matMargin * 0.48
	mwstrAddCornerStool(rig, -lay.halfW-stoolOffset, lay.halfD+stoolOffset*0.55, lay.matT, rig.padRed)
	mwstrAddCornerStool(rig, lay.halfW+stoolOffset, -lay.halfD-stoolOffset*0.55, lay.matT, rig.padBlue)

	// 4. Brass ring-bell timekeeper's table beside the front apron.
	mwstrAddRingBellTable(rig, 0.15, lay.halfD+lay.matMargin*0.54, lay.matT)
}

func mwstrAddCornerStool(rig *mwstrRig, cx, cz, floorY float64, seatPad *mwstrMesh) {
	seatH := 0.50
	seatR := 0.17

	// Round padded vinyl seat cushion + hardwood seat base.
	rig.wood.addCylinder(
		[3]float64{cx, floorY + seatH - 0.035, cz},
		[3]float64{cx, floorY + seatH, cz},
		seatR*0.98, seatR*0.98, 14, true, true,
	)
	seatPad.addCylinder(
		[3]float64{cx, floorY + seatH, cz},
		[3]float64{cx, floorY + seatH + 0.045, cz},
		seatR, seatR*0.95, 14, true, true,
	)

	// Four splayed steel/chrome tubular stool legs.
	legTopR := seatR * 0.72
	legBotR := seatR * 1.18
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pTop := [3]float64{cx + ca*legTopR, floorY + seatH - 0.02, cz + sa*legTopR}
		pBot := [3]float64{cx + ca*legBotR, floorY, cz + sa*legBotR}
		rig.chrome.addCylinder(pBot, pTop, 0.014, 0.014, 8, true, true)
	}

	// Circular chrome footrest ring connecting legs.
	ringY := floorY + seatH*0.36
	ringR := (legTopR + legBotR) * 0.52
	ringSegs := 16
	for i := 0; i < ringSegs; i++ {
		a0 := float64(i) / float64(ringSegs) * 2 * math.Pi
		a1 := float64(i+1) / float64(ringSegs) * 2 * math.Pi
		p0 := [3]float64{cx + math.Cos(a0)*ringR, ringY, cz + math.Sin(a0)*ringR}
		p1 := [3]float64{cx + math.Cos(a1)*ringR, ringY, cz + math.Sin(a1)*ringR}
		rig.chrome.addCylinder(p0, p1, 0.010, 0.010, 6, false, false)
	}

	// Corner metal water bucket resting beside the stool.
	bx := cx + 0.32
	bz := cz + 0.08
	rig.steel.addCylinder(
		[3]float64{bx, floorY, bz},
		[3]float64{bx, floorY + 0.24, bz},
		0.095, 0.125, 12, true, true,
	)
	rig.chrome.addCylinder(
		[3]float64{bx, floorY + 0.22, bz},
		[3]float64{bx, floorY + 0.245, bz},
		0.128, 0.128, 12, true, true,
	)
}

func mwstrAddRingBellTable(rig *mwstrRig, cx, cz, floorY float64) {
	tableW := 1.12
	tableD := 0.56
	tableH := 0.74
	topThick := 0.042

	// Tabletop & draped apron cloth.
	rig.wood.addBox(cx, floorY+tableH-topThick*0.5, cz, tableW, topThick, tableD)
	rig.apron.addBox(cx, floorY+tableH*0.52, cz+tableD*0.48, tableW-0.04, tableH*0.84, 0.020)
	rig.apronAccent.addBox(cx, floorY+tableH*0.92, cz+tableD*0.50, tableW-0.02, 0.036, 0.014)

	// Four folding steel table legs grounded on floorY.
	for _, lx := range []float64{-tableW*0.45 + 0.04, tableW*0.45 - 0.04} {
		for _, lz := range []float64{-tableD*0.42 + 0.04, tableD*0.42 - 0.04} {
			rig.steel.addCylinder(
				[3]float64{cx + lx, floorY, cz + lz},
				[3]float64{cx + lx, floorY + tableH - topThick, cz + lz},
				0.018, 0.018, 8, true, true,
			)
		}
	}

	// Classic mounted brass ring bell on wooden plinth + striking hammer.
	bellX := cx - 0.22
	bellY := floorY + tableH
	rig.wood.addBox(bellX, bellY+0.022, cz, 0.28, 0.044, 0.28)
	// Brass bell dome & top finial nut.
	rig.brass.addCylinder(
		[3]float64{bellX, bellY + 0.044, cz},
		[3]float64{bellX, bellY + 0.068, cz},
		0.115, 0.112, 16, true, true,
	)
	rig.brass.addSphere(bellX, bellY+0.068, cz, 0.112, 0.068, 0.112, 16, 8)
	rig.chrome.addCylinder(
		[3]float64{bellX, bellY + 0.130, cz},
		[3]float64{bellX, bellY + 0.155, cz},
		0.016, 0.014, 8, true, true,
	)
	// Pivoting brass striker arm & wooden hammer handle.
	rig.brass.addCylinder(
		[3]float64{bellX + 0.125, bellY + 0.044, cz},
		[3]float64{bellX + 0.125, bellY + 0.105, cz},
		0.010, 0.010, 8, true, true,
	)
	rig.wood.addCylinder(
		[3]float64{bellX + 0.125, bellY + 0.105, cz},
		[3]float64{bellX + 0.26, bellY + 0.085, cz + 0.06},
		0.013, 0.016, 8, true, true,
	)
	rig.brass.addSphere(bellX+0.115, bellY+0.110, cz, 0.020, 0.020, 0.020, 8, 6)

	// Timekeeper's wooden mallet / scorecard clipboard on right half of table.
	rig.wood.addBox(cx+0.24, bellY+0.010, cz-0.02, 0.24, 0.018, 0.30)
	rig.padWhite.addBox(cx+0.24, bellY+0.022, cz-0.02, 0.20, 0.008, 0.26)
}

func mwstrBuildLuchaDetails(rig *mwstrRig, _ *mwstrRNG, opts mwstrOptions) {
	lay := mwstrComputeLayout(opts, 3)

	// 1. Entry staircase at the front-right corner.
	mwstrAddSteelStairs(rig, lay, lay.halfW-0.55, lay.halfD, 0)

	// 2. Festive scalloped gold & turquoise apron valance medallions along all 4 sides.
	ledMesh := rig.ledLit
	if !opts.Lit {
		ledMesh = rig.ledOff
	}
	festY := (lay.matT + lay.deckY) * 0.52
	medallions := 5
	for i := 0; i < medallions; i++ {
		t := (float64(i) + 0.5) / float64(medallions)
		px := -lay.halfW*0.82 + t*(lay.halfW*1.64)
		pz := -lay.halfD*0.82 + t*(lay.halfD*1.64)

		// Front & Back festive diamond plaques with glowing center bulbs.
		for _, zSign := range []float64{1, -1} {
			zPos := zSign * (lay.halfD + 0.036)
			rig.apronAccent.addOrientedBox([3]float64{px, festY, zPos}, [3]float64{0.24, 0.24, 0.020}, [3]float64{0, 0, math.Pi * 0.25})
			rig.canvasTrim.addOrientedBox([3]float64{px, festY, zPos + zSign*0.012}, [3]float64{0.15, 0.15, 0.014}, [3]float64{0, 0, math.Pi * 0.25})
			ledMesh.addSphere(px, festY, zPos+zSign*0.022, 0.038, 0.038, 0.018, 10, 6)
		}
		// Left & Right festive diamond plaques.
		for _, xSign := range []float64{1, -1} {
			xPos := xSign * (lay.halfW + 0.036)
			rig.apronAccent.addOrientedBox([3]float64{xPos, festY, pz}, [3]float64{0.020, 0.24, 0.24}, [3]float64{math.Pi * 0.25, 0, 0})
			rig.canvasTrim.addOrientedBox([3]float64{xPos + xSign*0.012, festY, pz}, [3]float64{0.014, 0.15, 0.15}, [3]float64{math.Pi * 0.25, 0, 0})
			ledMesh.addSphere(xPos+xSign*0.022, festY, pz, 0.018, 0.038, 0.038, 10, 6)
		}
	}

	// 3. Corner vertical banner trim & gilded pennant crossbars on all 4 corner posts.
	corners := [4][2]float64{
		{-lay.postHalfW, lay.postHalfD},
		{lay.postHalfW, lay.postHalfD},
		{lay.postHalfW, -lay.postHalfD},
		{-lay.postHalfW, -lay.postHalfD},
	}
	bannerTopY := lay.postTopY - 0.14
	bannerH := (lay.postTopY - lay.deckY) * 0.44
	for idx, c := range corners {
		px, pz := c[0], c[1]
		outDir := mwstrNorm([3]float64{px, 0, pz})
		outAngle := math.Atan2(outDir[0], outDir[2])

		// Outward brass banner arm extending from the top of the corner post.
		armStart := [3]float64{px + outDir[0]*lay.postRadius, bannerTopY, pz + outDir[2]*lay.postRadius}
		armEnd := [3]float64{px + outDir[0]*(lay.postRadius+0.34), bannerTopY, pz + outDir[2]*(lay.postRadius+0.34)}
		rig.brass.addCylinder(armStart, armEnd, 0.014, 0.012, 8, true, true)
		rig.brass.addSphere(armEnd[0], armEnd[1], armEnd[2], 0.024, 0.024, 0.024, 8, 6)

		// Hanging colorful corner pennant banner + gold bottom fringe bar.
		bMid := mwstrLerp3(armStart, armEnd, 0.56)
		bannerMesh := mwstrCornerPadMesh(rig, mwstrStyleLucha, idx)
		bannerMesh.addOrientedBox(
			[3]float64{bMid[0], bannerTopY - bannerH*0.5 - 0.01, bMid[2]},
			[3]float64{0.018, bannerH, 0.26},
			[3]float64{0, outAngle, 0},
		)
		rig.apronAccent.addOrientedBox(
			[3]float64{bMid[0], bannerTopY - bannerH - 0.025, bMid[2]},
			[3]float64{0.026, 0.045, 0.27},
			[3]float64{0, outAngle, 0},
		)
	}
}

// -----------------------------------------------------------------------------
// Procedural mesh primitives
// -----------------------------------------------------------------------------

type mwstrMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mwstrMesh) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mwstrNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mwstrMesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mwstrMesh) addQuad(a, b, c, d uint32) {
	m.idx = append(m.idx, a, b, c, a, c, d)
}

func (m *mwstrMesh) ground(shiftY float64) {
	dy := float32(shiftY)
	for i := range m.pos {
		m.pos[i].Y += dy
	}
}

func (m *mwstrMesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.WithArea(m.pos, m.idx),
	})
}

func (m *mwstrMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, [3]float64{0, 0, 0})
}

func (m *mwstrMesh) addOrientedBox(center, size, rotXYZ [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	faces := []struct {
		n     [3]float64
		verts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mwstrRotEuler(f.n, rotXYZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mwstrAdd(center, mwstrRotEuler(f.verts[i], rotXYZ))
			ids[i] = m.addVert(rp, rn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (m *mwstrMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mwstrSub(p1, p0)
	length := mwstrLen(axis)
	if length < 1e-8 {
		return
	}
	up := mwstrScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mwstrDot(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	right := mwstrNorm(mwstrCross(ref, up))
	fwd := mwstrNorm(mwstrCross(up, right))

	slope := (r0 - r1) / length
	row0 := make([]uint32, segs+1)
	row1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwstrAdd(mwstrScale(right, ca), mwstrScale(fwd, sa))
		nrm := mwstrNorm(mwstrAdd(radial, mwstrScale(up, slope)))
		v0 := mwstrAdd(p0, mwstrScale(radial, r0))
		v1 := mwstrAdd(p1, mwstrScale(radial, r1))
		row0[i] = m.addVert(v0, nrm, u, 0)
		row1[i] = m.addVert(v1, nrm, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
	}

	if cap0 && r0 > 1e-6 {
		nDown := mwstrScale(up, -1)
		cID := m.addVert(p0, nDown, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwstrAdd(mwstrScale(right, ca), mwstrScale(fwd, sa))
			ring[i] = m.addVert(mwstrAdd(p0, mwstrScale(radial, r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i+1], ring[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cID := m.addVert(p1, up, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwstrAdd(mwstrScale(right, ca), mwstrScale(fwd, sa))
			ring[i] = m.addVert(mwstrAdd(p1, mwstrScale(radial, r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i], ring[i+1])
		}
	}
}

func (m *mwstrMesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	rows := make([][]uint32, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{cx + nx*rx, cy + ny*ry, cz + nz*rz}
			n := [3]float64{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}
			row[i] = m.addVert(p, n, u, v)
		}
		rows[j] = row
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
		}
	}
}

// addFlatRing creates a thin horizontal ring or disc inlay on the XZ plane at y = cy.
func (m *mwstrMesh) addFlatRing(cx, cy, cz, rInner, rOuter float64, segs int) {
	if segs < 3 || rOuter <= rInner {
		return
	}
	nUp := [3]float64{0, 1, 0}
	if rInner <= 1e-6 {
		cID := m.addVert([3]float64{cx, cy, cz}, nUp, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = m.addVert([3]float64{cx + ca*rOuter, cy, cz + sa*rOuter}, nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i+1], ring[i])
		}
		return
	}

	inRing := make([]uint32, segs+1)
	outRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		inRing[i] = m.addVert([3]float64{cx + ca*rInner, cy, cz + sa*rInner}, nUp, u, 0)
		outRing[i] = m.addVert([3]float64{cx + ca*rOuter, cy, cz + sa*rOuter}, nUp, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(inRing[i], inRing[i+1], outRing[i+1], outRing[i])
	}
}

// addPleatedSkirtZ builds a thickened pleated ring apron panel parallel to the XY plane at zCenter.
func (m *mwstrMesh) addPleatedSkirtZ(x0, x1, y0, y1, zCenter, depthAmp float64, pleats int, normalSign, phase float64) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	uSegs := pleats * 3
	if uSegs < 12 {
		uSegs = 12
	}
	vSegs := 4
	clothT := 0.012

	evalPos := func(u, v, zOff float64) [3]float64 {
		x := x0 + (x1-x0)*u
		y := y0 + (y1-y0)*v
		// Deeper folds toward the bottom hem, tighter near the top apron rail.
		amp := depthAmp * (0.35 + 0.65*(1.0-v))
		pleat := math.Sin(u*float64(pleats)*2*math.Pi + phase)
		z := zCenter + normalSign*(pleat*amp+zOff)
		return [3]float64{x, y, z}
	}

	buildFace := func(zOff float64, flip bool) {
		rows := make([][]uint32, vSegs+1)
		for j := 0; j <= vSegs; j++ {
			v := float64(j) / float64(vSegs)
			row := make([]uint32, uSegs+1)
			for i := 0; i <= uSegs; i++ {
				u := float64(i) / float64(uSegs)
				p := evalPos(u, v, zOff)
				du := 0.5 / float64(uSegs)
				dv := 0.5 / float64(vSegs)
				pU0 := evalPos(math.Max(0, u-du), v, zOff)
				pU1 := evalPos(math.Min(1, u+du), v, zOff)
				pV0 := evalPos(u, math.Max(0, v-dv), zOff)
				pV1 := evalPos(u, math.Min(1, v+dv), zOff)
				n := mwstrNorm(mwstrCross(mwstrSub(pU1, pU0), mwstrSub(pV1, pV0)))
				if (normalSign < 0) != flip {
					n = mwstrScale(n, -1)
				}
				row[i] = m.addVert(p, n, u, v)
			}
			rows[j] = row
		}
		for j := 0; j < vSegs; j++ {
			for i := 0; i < uSegs; i++ {
				if (normalSign < 0) != flip {
					m.addQuad(rows[j][i], rows[j+1][i], rows[j+1][i+1], rows[j][i+1])
				} else {
					m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
				}
			}
		}
	}

	buildFace(clothT*0.5, false)
	buildFace(-clothT*0.5, true)
}

// addPleatedSkirtX builds a thickened pleated ring apron panel parallel to the ZY plane at xCenter.
func (m *mwstrMesh) addPleatedSkirtX(z0, z1, y0, y1, xCenter, depthAmp float64, pleats int, normalSign, phase float64) {
	if z1 <= z0 || y1 <= y0 {
		return
	}
	uSegs := pleats * 3
	if uSegs < 12 {
		uSegs = 12
	}
	vSegs := 4
	clothT := 0.012

	evalPos := func(u, v, xOff float64) [3]float64 {
		z := z0 + (z1-z0)*u
		y := y0 + (y1-y0)*v
		amp := depthAmp * (0.35 + 0.65*(1.0-v))
		pleat := math.Sin(u*float64(pleats)*2*math.Pi + phase)
		x := xCenter + normalSign*(pleat*amp+xOff)
		return [3]float64{x, y, z}
	}

	buildFace := func(xOff float64, flip bool) {
		rows := make([][]uint32, vSegs+1)
		for j := 0; j <= vSegs; j++ {
			v := float64(j) / float64(vSegs)
			row := make([]uint32, uSegs+1)
			for i := 0; i <= uSegs; i++ {
				u := float64(i) / float64(uSegs)
				p := evalPos(u, v, xOff)
				du := 0.5 / float64(uSegs)
				dv := 0.5 / float64(vSegs)
				pU0 := evalPos(math.Max(0, u-du), v, xOff)
				pU1 := evalPos(math.Min(1, u+du), v, xOff)
				pV0 := evalPos(u, math.Max(0, v-dv), xOff)
				pV1 := evalPos(u, math.Min(1, v+dv), xOff)
				// Cross(dV, dU) points along +X when z increases with u and y increases with v.
				n := mwstrNorm(mwstrCross(mwstrSub(pV1, pV0), mwstrSub(pU1, pU0)))
				if (normalSign < 0) != flip {
					n = mwstrScale(n, -1)
				}
				row[i] = m.addVert(p, n, u, v)
			}
			rows[j] = row
		}
		for j := 0; j < vSegs; j++ {
			for i := 0; i < uSegs; i++ {
				if (normalSign < 0) != flip {
					m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
				} else {
					m.addQuad(rows[j][i], rows[j+1][i], rows[j+1][i+1], rows[j][i+1])
				}
			}
		}
	}

	buildFace(clothT*0.5, false)
	buildFace(-clothT*0.5, true)
}

// -----------------------------------------------------------------------------
// Math, PRNG, Color & Atomic File Helpers
// -----------------------------------------------------------------------------

type mwstrRNG struct {
	state uint64
}

func mwstrNewRNG(seed int64) *mwstrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mwstrRNG{state: s}
}

func (r *mwstrRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwstrRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mwstrRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mwstrSRGBToLinear(float64(r) / 255.0),
		mwstrSRGBToLinear(float64(g) / 255.0),
		mwstrSRGBToLinear(float64(b) / 255.0),
	}
}

func mwstrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mwstrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mwstrAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwstrSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwstrScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwstrLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mwstrDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwstrCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwstrLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mwstrNorm(a [3]float64) [3]float64 {
	l := mwstrLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwstrRotX(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
}

func mwstrRotY(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
}

func mwstrRotZ(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
}

func mwstrRotEuler(v, rotXYZ [3]float64) [3]float64 {
	out := v
	if rotXYZ[0] != 0 {
		out = mwstrRotX(out, rotXYZ[0])
	}
	if rotXYZ[1] != 0 {
		out = mwstrRotY(out, rotXYZ[1])
	}
	if rotXYZ[2] != 0 {
		out = mwstrRotZ(out, rotXYZ[2])
	}
	return out
}

func mwstrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwrestling-*.tmp")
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
