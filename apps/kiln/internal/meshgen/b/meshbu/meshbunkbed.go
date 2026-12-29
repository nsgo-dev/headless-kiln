package meshbu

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

const (
	mbnkbStyleBarracks = "barracks"
	mbnkbStyleCabin    = "cabin"
	mbnkbStyleScifi    = "scifi"

	mbnkbDefaultStyle   = mbnkbStyleBarracks
	mbnkbDefaultWidth   = 2.05
	mbnkbDefaultDepth   = 1.05
	mbnkbDefaultHeight  = 1.90
	mbnkbDefaultBedding = true
	mbnkbDefaultLit     = true
	mbnkbDefaultSeed    = int64(1)

	mbnkbMinWidth  = 1.40
	mbnkbMaxWidth  = 3.20
	mbnkbMinDepth  = 0.75
	mbnkbMaxDepth  = 1.80
	mbnkbMinHeight = 1.40
	mbnkbMaxHeight = 3.20
)

var MeshbunkbedCommand = &clikit.Command{
	Name:    "meshbunkbed",
	Summary: "Generate procedural barracks, cabin, and sci-fi crew bunk bed prop GLBs (barracks, cabin, scifi)",
	Define:  mbnkbDefine,
}

type mbnkbOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Bedding bool
	Lit     bool
	Seed    int64
}

type mbnkbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bedding   bool       `json:"bedding"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbnkbResult struct {
	clikit.Result
	mbnkbReport
}

func mbnkbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		bedding bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbnkbDefaultStyle, "bunk bed `style`: barracks, cabin, or scifi")
	fs.Float64Var(&width, "width", mbnkbDefaultWidth, "overall bunk bed length along X in `meters` (1.4..3.2)")
	fs.Float64Var(&depth, "depth", mbnkbDefaultDepth, "overall bunk bed depth along Z in `meters` (0.75..1.8)")
	fs.Float64Var(&height, "height", mbnkbDefaultHeight, "overall bunk bed height along Y in `meters` (1.4..3.2)")
	fs.BoolVar(&bedding, "bedding", mbnkbDefaultBedding, "include mattresses, folded blankets, and pillows on both tiers")
	fs.BoolVar(&lit, "lit", mbnkbDefaultLit, "enable glowing reading sconces or sci-fi cabin LED strips")
	fs.Int64Var(&seed, "seed", mbnkbDefaultSeed, "deterministic PRNG `seed` for subtle bedding and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bunkbed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bunkbed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbnkbValidStyle(style) {
			return clikit.Usagef("-style must be barracks, cabin, or scifi, got %q", style)
		}
		if !mbnkbIsFinite(width) || width < mbnkbMinWidth || width > mbnkbMaxWidth {
			return clikit.Usagef("-width must be finite in [%.2f, %.2f], got %v", mbnkbMinWidth, mbnkbMaxWidth, width)
		}
		if !mbnkbIsFinite(depth) || depth < mbnkbMinDepth || depth > mbnkbMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.2f, %.2f], got %v", mbnkbMinDepth, mbnkbMaxDepth, depth)
		}
		if !mbnkbIsFinite(height) || height < mbnkbMinHeight || height > mbnkbMaxHeight {
			return clikit.Usagef("-height must be finite in [%.2f, %.2f], got %v", mbnkbMinHeight, mbnkbMaxHeight, height)
		}

		opts := mbnkbOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Bedding: bedding,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mbnkbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbnkbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbunkbed"},
			mbnkbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, bedding=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Bedding, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbnkbValidStyle(style string) bool {
	switch style {
	case mbnkbStyleBarracks, mbnkbStyleCabin, mbnkbStyleScifi:
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Submesh & Material Buckets
// -----------------------------------------------------------------------------

type mbnkbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbnkbBuckets struct {
	frame     *mbnkbSubmesh
	frameDark *mbnkbSubmesh
	deck      *mbnkbSubmesh
	mattress  *mbnkbSubmesh
	pillow    *mbnkbSubmesh
	blanket   *mbnkbSubmesh
	accent    *mbnkbSubmesh
	light     *mbnkbSubmesh
}

func mbnkbNewBuckets() *mbnkbBuckets {
	return &mbnkbBuckets{
		frame:     &mbnkbSubmesh{},
		frameDark: &mbnkbSubmesh{},
		deck:      &mbnkbSubmesh{},
		mattress:  &mbnkbSubmesh{},
		pillow:    &mbnkbSubmesh{},
		blanket:   &mbnkbSubmesh{},
		accent:    &mbnkbSubmesh{},
		light:     &mbnkbSubmesh{},
	}
}

func (b *mbnkbBuckets) all() []*mbnkbSubmesh {
	return []*mbnkbSubmesh{
		b.frame, b.frameDark, b.deck, b.mattress,
		b.pillow, b.blanket, b.accent, b.light,
	}
}

type mbnkbMatSlot struct {
	name      string
	sub       *mbnkbSubmesh
	color     [3]float64
	emissive  math3d.Vec3
	roughness float32
	metallic  float32
}

func mbnkbMaterialSlots(b *mbnkbBuckets, style string, lit bool) []mbnkbMatSlot {
	switch style {
	case mbnkbStyleCabin:
		lightColor := mbnkbHexLinear(0x6e, 0x66, 0x58)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.42)
		if lit {
			lightColor = mbnkbHexLinear(0xff, 0xdc, 0x9c)
			lightEmissive = math3d.Vec3{X: 2.10, Y: 1.45, Z: 0.65}
			lightRough = 0.16
		}
		return []mbnkbMatSlot{
			{
				name:      "bunk_pine_log",
				sub:       b.frame,
				color:     mbnkbHexLinear(0x9a, 0x6b, 0x3e),
				roughness: 0.72,
				metallic:  0.0,
			},
			{
				name:      "bunk_dark_timber",
				sub:       b.frameDark,
				color:     mbnkbHexLinear(0x4b, 0x31, 0x1c),
				roughness: 0.78,
				metallic:  0.0,
			},
			{
				name:      "bunk_cedar_slats",
				sub:       b.deck,
				color:     mbnkbHexLinear(0x7c, 0x52, 0x2c),
				roughness: 0.68,
				metallic:  0.0,
			},
			{
				name:      "bunk_quilted_mattress",
				sub:       b.mattress,
				color:     mbnkbHexLinear(0xe0, 0xd6, 0xc2),
				roughness: 0.86,
				metallic:  0.0,
			},
			{
				name:      "bunk_linen_pillow",
				sub:       b.pillow,
				color:     mbnkbHexLinear(0xe8, 0xde, 0xcc),
				roughness: 0.84,
				metallic:  0.0,
			},
			{
				name:      "bunk_plaid_quilt",
				sub:       b.blanket,
				color:     mbnkbHexLinear(0x8c, 0x2b, 0x22),
				roughness: 0.90,
				metallic:  0.0,
			},
			{
				name:      "bunk_forged_iron",
				sub:       b.accent,
				color:     mbnkbHexLinear(0x26, 0x24, 0x22),
				roughness: 0.46,
				metallic:  0.86,
			},
			{
				name:      "bunk_cabin_sconce",
				sub:       b.light,
				color:     lightColor,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}

	case mbnkbStyleScifi:
		lightColor := mbnkbHexLinear(0x24, 0x36, 0x40)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.38)
		if lit {
			lightColor = mbnkbHexLinear(0x8a, 0xf4, 0xff)
			lightEmissive = math3d.Vec3{X: 0.35, Y: 2.25, Z: 2.65}
			lightRough = 0.14
		}
		return []mbnkbMatSlot{
			{
				name:      "bunk_hull_white",
				sub:       b.frame,
				color:     mbnkbHexLinear(0xdc, 0xe2, 0xe8),
				roughness: 0.30,
				metallic:  0.14,
			},
			{
				name:      "bunk_gunmetal_bulkhead",
				sub:       b.frameDark,
				color:     mbnkbHexLinear(0x2c, 0x32, 0x3b),
				roughness: 0.34,
				metallic:  0.84,
			},
			{
				name:      "bunk_carbon_deck",
				sub:       b.deck,
				color:     mbnkbHexLinear(0x20, 0x25, 0x2d),
				roughness: 0.46,
				metallic:  0.52,
			},
			{
				name:      "bunk_foam_pad",
				sub:       b.mattress,
				color:     mbnkbHexLinear(0x52, 0x5c, 0x68),
				roughness: 0.76,
				metallic:  0.0,
			},
			{
				name:      "bunk_headrest_bolster",
				sub:       b.pillow,
				color:     mbnkbHexLinear(0x9a, 0xa4, 0xb0),
				roughness: 0.72,
				metallic:  0.0,
			},
			{
				name:      "bunk_thermal_blanket",
				sub:       b.blanket,
				color:     mbnkbHexLinear(0x1f, 0x44, 0x5c),
				roughness: 0.74,
				metallic:  0.04,
			},
			{
				name:      "bunk_amber_trim",
				sub:       b.accent,
				color:     mbnkbHexLinear(0xc8, 0x7e, 0x2c),
				roughness: 0.32,
				metallic:  0.74,
			},
			{
				name:      "bunk_cyan_led",
				sub:       b.light,
				color:     lightColor,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}

	default: // barracks
		lightColor := mbnkbHexLinear(0x66, 0x68, 0x62)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.44)
		if lit {
			lightColor = mbnkbHexLinear(0xff, 0xe8, 0xb2)
			lightEmissive = math3d.Vec3{X: 1.90, Y: 1.42, Z: 0.72}
			lightRough = 0.16
		}
		return []mbnkbMatSlot{
			{
				name:      "bunk_olive_steel",
				sub:       b.frame,
				color:     mbnkbHexLinear(0x4b, 0x55, 0x38),
				roughness: 0.48,
				metallic:  0.64,
			},
			{
				name:      "bunk_dark_steel",
				sub:       b.frameDark,
				color:     mbnkbHexLinear(0x28, 0x2c, 0x2a),
				roughness: 0.42,
				metallic:  0.86,
			},
			{
				name:      "bunk_footlocker_olive",
				sub:       b.deck,
				color:     mbnkbHexLinear(0x3e, 0x47, 0x30),
				roughness: 0.52,
				metallic:  0.56,
			},
			{
				name:      "bunk_canvas_mattress",
				sub:       b.mattress,
				color:     mbnkbHexLinear(0xc8, 0xbf, 0xa6),
				roughness: 0.88,
				metallic:  0.0,
			},
			{
				name:      "bunk_issue_pillow",
				sub:       b.pillow,
				color:     mbnkbHexLinear(0xd8, 0xd4, 0xc8),
				roughness: 0.86,
				metallic:  0.0,
			},
			{
				name:      "bunk_wool_blanket",
				sub:       b.blanket,
				color:     mbnkbHexLinear(0x3f, 0x4b, 0x32),
				roughness: 0.92,
				metallic:  0.0,
			},
			{
				name:      "bunk_brass_hardware",
				sub:       b.accent,
				color:     mbnkbHexLinear(0xa2, 0x8b, 0x48),
				roughness: 0.36,
				metallic:  0.84,
			},
			{
				name:      "bunk_reading_sconce",
				sub:       b.light,
				color:     lightColor,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}
	}
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

func mbnkbBuild(opts mbnkbOptions) (*scenemodel.Built, mbnkbReport, error) {
	if !mbnkbValidStyle(opts.Style) {
		return nil, mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: unknown style %q", opts.Style)
	}
	if !mbnkbIsFinite(opts.Width) || opts.Width < mbnkbMinWidth || opts.Width > mbnkbMaxWidth {
		return nil, mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: width must be in [%.2f, %.2f], got %v", mbnkbMinWidth, mbnkbMaxWidth, opts.Width)
	}
	if !mbnkbIsFinite(opts.Depth) || opts.Depth < mbnkbMinDepth || opts.Depth > mbnkbMaxDepth {
		return nil, mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: depth must be in [%.2f, %.2f], got %v", mbnkbMinDepth, mbnkbMaxDepth, opts.Depth)
	}
	if !mbnkbIsFinite(opts.Height) || opts.Height < mbnkbMinHeight || opts.Height > mbnkbMaxHeight {
		return nil, mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: height must be in [%.2f, %.2f], got %v", mbnkbMinHeight, mbnkbMaxHeight, opts.Height)
	}

	b := mbnkbNewBuckets()
	rng := mbnkbNewRNG(opts.Seed)

	switch opts.Style {
	case mbnkbStyleBarracks:
		mbnkbBuildBarracks(b, rng, opts.Width, opts.Depth, opts.Height, opts.Bedding)
	case mbnkbStyleCabin:
		mbnkbBuildCabin(b, rng, opts.Width, opts.Depth, opts.Height, opts.Bedding)
	case mbnkbStyleScifi:
		mbnkbBuildScifi(b, rng, opts.Width, opts.Depth, opts.Height, opts.Bedding)
	}

	// Ground cleanly so the lowest vertex rests at y = 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	slots := mbnkbMaterialSlots(b, opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Emissive:  sl.emissive,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bunkbed")
	if err := root.AddChild(node); err != nil {
		return nil, mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bunkbed": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bunkbed",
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

	rep := mbnkbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Bedding:   opts.Bedding,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbnkbCleanVec3(bMin),
		BoundsMax: mbnkbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbnkbWriteGLB(outPath string, opts mbnkbOptions) (mbnkbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbnkbReport{}, errors.New("gen mesh bunkbed: output path is required")
	}
	built, rep, err := mbnkbBuild(opts)
	if err != nil {
		return mbnkbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: mkdir: %w", err)
	}
	if err := mbnkbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbnkbReport{}, fmt.Errorf("gen mesh bunkbed: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Military Steel Barracks Bunk Bed
// -----------------------------------------------------------------------------

func mbnkbBuildBarracks(b *mbnkbBuckets, rng *mbnkbRNG, width, depth, height float64, bedding bool) {
	postR := 0.024
	halfW := width*0.5 - postR
	halfD := depth*0.5 - postR

	lowerY := math.Max(0.36, math.Min(0.46, height*0.22))
	upperY := height * 0.64
	if upperY-lowerY < 0.72 {
		upperY = lowerY + 0.72
	}
	if height-upperY < 0.34 {
		upperY = height - 0.34
	}

	// 4 sturdy tubular steel corner posts with floor pads and domed caps.
	corners := [4][2]float64{
		{-halfW, -halfD},
		{halfW, -halfD},
		{-halfW, halfD},
		{halfW, halfD},
	}
	for _, c := range corners {
		// Rubber/steel foot pad resting at y = 0.
		mbnkbAddCylinder(b.frameDark, [3]float64{c[0], 0, c[1]}, [3]float64{c[0], 0.025, c[1]}, postR*1.32, postR*1.20, 12, true, true)
		// Main vertical tubular steel post.
		mbnkbAddCylinder(b.frame, [3]float64{c[0], 0.025, c[1]}, [3]float64{c[0], height - postR, c[1]}, postR, postR, 12, true, true)
		// Mid-joint stacking sleeve collar.
		midY := (lowerY + upperY) * 0.5
		mbnkbAddCylinder(b.frameDark, [3]float64{c[0], midY - 0.035, c[1]}, [3]float64{c[0], midY + 0.035, c[1]}, postR*1.16, postR*1.16, 12, true, true)
		// Domed post finial cap.
		mbnkbAddSphere(b.frameDark, c[0], height-postR, c[1], postR*1.08, postR*0.95, postR*1.08, 6, 10)
	}

	// Headboards & footboards on both tiers with vertical steel picket bars.
	for _, xEnd := range []float64{-halfW, halfW} {
		for _, tierY := range []float64{lowerY, upperY} {
			railBot := tierY
			railTop := tierY + 0.28
			if tierY == upperY {
				railTop = math.Min(height-0.06, tierY+0.32)
			}
			mbnkbAddCylinder(b.frame, [3]float64{xEnd, railBot, -halfD}, [3]float64{xEnd, railBot, halfD}, 0.018, 0.018, 10, true, true)
			mbnkbAddCylinder(b.frame, [3]float64{xEnd, railTop, -halfD}, [3]float64{xEnd, railTop, halfD}, 0.018, 0.018, 10, true, true)

			nPickets := 5
			if depth > 1.25 {
				nPickets = 7
			}
			for i := 1; i <= nPickets; i++ {
				t := float64(i) / float64(nPickets+1)
				pz := -halfD + t*(2.0*halfD)
				mbnkbAddCylinder(b.frame, [3]float64{xEnd, railBot, pz}, [3]float64{xEnd, railTop, pz}, 0.009, 0.009, 8, false, false)
			}
		}
	}

	// Side rails and wire-spring slatted bed decks on both tiers.
	railH := 0.055
	railT := 0.022
	for _, tierY := range []float64{lowerY, upperY} {
		// Front & back angle-iron side rails.
		mbnkbAddBox(b.frame, -halfW, tierY-railH*0.5, -halfD-railT*0.5, halfW, tierY+railH*0.5, -halfD+railT*0.5)
		mbnkbAddBox(b.frame, -halfW, tierY-railH*0.5, halfD-railT*0.5, halfW, tierY+railH*0.5, halfD+railT*0.5)
		// Corner gusset brackets.
		for _, c := range corners {
			mbnkbAddBox(b.frameDark, c[0]-0.036, tierY-0.04, c[1]-0.036, c[0]+0.036, tierY+0.04, c[1]+0.036)
		}
		// Wire-mesh / steel cross slats & longitudinal tension bands.
		nSlats := int(math.Max(9, math.Round(width/0.18)))
		for i := 0; i < nSlats; i++ {
			sx := -halfW + 0.06 + (float64(i)/float64(nSlats-1))*(2.0*halfW-0.12)
			mbnkbAddBox(b.frameDark, sx-0.012, tierY-0.012, -halfD+0.015, sx+0.012, tierY+0.006, halfD-0.015)
		}
		for _, frac := range []float64{-0.30, 0.0, 0.30} {
			sz := frac * depth
			mbnkbAddBox(b.frameDark, -halfW+0.02, tierY+0.004, sz-0.010, halfW-0.02, tierY+0.014, sz+0.010)
		}
	}

	// Upper safety guardrails (full back + partial front leaving ladder opening at foot end).
	guardTop := math.Min(height-0.05, upperY+0.34)
	guardMid := upperY + (guardTop-upperY)*0.52
	// Back guardrail.
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardTop, -halfD}, [3]float64{halfW, guardTop, -halfD}, 0.014, 0.014, 10, true, true)
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardMid, -halfD}, [3]float64{halfW, guardMid, -halfD}, 0.011, 0.011, 10, true, true)
	for _, frac := range []float64{-0.30, 0.0, 0.30} {
		gx := frac * width
		mbnkbAddCylinder(b.frame, [3]float64{gx, upperY, -halfD}, [3]float64{gx, guardTop, -halfD}, 0.011, 0.011, 8, false, false)
	}
	// Front guardrail (from head end to ladder opening).
	ladX0 := halfW - 0.50
	ladX1 := halfW - 0.14
	guardEnd := ladX0 - 0.06
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardTop, halfD}, [3]float64{guardEnd, guardTop, halfD}, 0.014, 0.014, 10, true, true)
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardMid, halfD}, [3]float64{guardEnd, guardMid, halfD}, 0.011, 0.011, 10, true, true)
	for i := 0; i < 3; i++ {
		gx := -halfW + 0.14 + float64(i)*(guardEnd-(-halfW+0.14))/2.0
		mbnkbAddCylinder(b.frame, [3]float64{gx, upperY, halfD}, [3]float64{gx, guardTop, halfD}, 0.011, 0.011, 8, false, false)
	}

	// Climbing access ladder mounted on front (+Z) near the foot end.
	ladZ := halfD + 0.055
	ladTopY := upperY + 0.24
	for _, lx := range []float64{ladX0, ladX1} {
		// Floor pad.
		mbnkbAddCylinder(b.frameDark, [3]float64{lx, 0, ladZ}, [3]float64{lx, 0.02, ladZ}, 0.020, 0.018, 10, true, true)
		// Vertical ladder rail.
		mbnkbAddCylinder(b.frame, [3]float64{lx, 0.02, ladZ}, [3]float64{lx, ladTopY, ladZ}, 0.015, 0.015, 10, true, true)
		// Top hook bracket clasping upper side rail.
		mbnkbAddCylinder(b.frameDark, [3]float64{lx, upperY + 0.04, ladZ}, [3]float64{lx, upperY + 0.04, halfD - 0.01}, 0.013, 0.013, 8, true, true)
		mbnkbAddCylinder(b.frameDark, [3]float64{lx, lowerY, ladZ}, [3]float64{lx, lowerY, halfD}, 0.011, 0.011, 8, true, true)
	}
	nRungs := 5
	for i := 0; i < nRungs; i++ {
		ry := 0.24 + float64(i)*(upperY-0.14)/float64(nRungs-1)
		mbnkbAddCylinder(b.frameDark, [3]float64{ladX0, ry, ladZ}, [3]float64{ladX1, ry, ladZ}, 0.012, 0.012, 10, true, true)
	}

	// Military steel footlocker trunk tucked beneath the lower bunk.
	trunkW := math.Min(0.86, width*0.44)
	trunkD := math.Min(0.48, depth*0.54)
	trunkH := math.Min(0.32, lowerY-0.06)
	if trunkH >= 0.14 {
		trunkCX := -width*0.14 + (rng.float64()-0.5)*0.08
		trunkCZ := 0.04 + (rng.float64()-0.5)*0.04
		tx0, tx1 := trunkCX-trunkW*0.5, trunkCX+trunkW*0.5
		tz0, tz1 := trunkCZ-trunkD*0.5, trunkCZ+trunkD*0.5
		// Runner skids resting at y = 0.
		mbnkbAddBox(b.frameDark, tx0+0.04, 0, tz0+0.03, tx0+0.08, 0.018, tz1-0.03)
		mbnkbAddBox(b.frameDark, tx1-0.08, 0, tz0+0.03, tx1-0.04, 0.018, tz1-0.03)
		// Main trunk body & overhanging hinged lid.
		lidY := trunkH * 0.74
		mbnkbAddBox(b.deck, tx0, 0.018, tz0, tx1, lidY, tz1)
		mbnkbAddBox(b.deck, tx0-0.008, lidY+0.004, tz0-0.008, tx1+0.008, trunkH, tz1+0.008)
		// Dark steel lid rim strip.
		mbnkbAddBox(b.frameDark, tx0-0.010, lidY-0.004, tz0-0.010, tx1+0.010, lidY+0.012, tz1+0.010)
		// Brass corner protectors, central lock hasp & two flank latches on front (+Z).
		for _, cx := range []float64{tx0, tx1} {
			for _, cz := range []float64{tz0, tz1} {
				mbnkbAddBox(b.accent, cx-0.022, trunkH-0.030, cz-0.022, cx+0.022, trunkH+0.006, cz+0.022)
				mbnkbAddBox(b.accent, cx-0.020, 0.016, cz-0.020, cx+0.020, 0.046, cz+0.020)
			}
		}
		mbnkbAddBox(b.accent, trunkCX-0.028, lidY-0.042, tz1+0.004, trunkCX+0.028, lidY+0.024, tz1+0.018)
		for _, off := range []float64{-trunkW * 0.28, trunkW * 0.28} {
			mbnkbAddBox(b.accent, trunkCX+off-0.018, lidY-0.034, tz1+0.004, trunkCX+off+0.018, lidY+0.020, tz1+0.016)
		}
		// Side carry handles.
		for _, sx := range []float64{tx0 - 0.016, tx1 + 0.016} {
			mbnkbAddCylinder(b.frameDark, [3]float64{sx, trunkH * 0.48, trunkCZ - 0.07}, [3]float64{sx, trunkH * 0.48, trunkCZ + 0.07}, 0.009, 0.009, 8, true, true)
		}
	}

	// Clip-on military reading sconces mounted on the head-back corner post for both tiers.
	for _, tierY := range []float64{lowerY, upperY} {
		sy := tierY + 0.34
		if sy > height-0.10 {
			sy = height - 0.10
		}
		// Clamp collar & short goose-neck arm.
		mbnkbAddCylinder(b.frameDark, [3]float64{-halfW, sy - 0.02, -halfD}, [3]float64{-halfW, sy + 0.02, -halfD}, postR*1.3, postR*1.3, 10, true, true)
		mbnkbAddCylinder(b.frameDark, [3]float64{-halfW, sy, -halfD}, [3]float64{-halfW + 0.10, sy + 0.03, -halfD + 0.08}, 0.008, 0.008, 8, true, true)
		// Conical metal shade & glowing bulb.
		mbnkbAddCylinder(b.frameDark, [3]float64{-halfW + 0.10, sy + 0.04, -halfD + 0.08}, [3]float64{-halfW + 0.13, sy - 0.03, -halfD + 0.11}, 0.020, 0.046, 12, true, false)
		mbnkbAddSphere(b.light, -halfW+0.12, sy-0.015, -halfD+0.10, 0.024, 0.024, 0.024, 6, 10)
	}

	// Bedding on both tiers: canvas mattresses, issue pillows, and folded wool army blankets.
	if bedding {
		matW := width - 2.0*postR - 0.06
		matD := depth - 2.0*postR - 0.06
		matH := 0.14
		for _, tierY := range []float64{lowerY, upperY} {
			mbnkbAddBeddingTier(b, rng, 0, tierY+0.014, 0, matW, matD, matH, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Rustic Peeled-Timber Log Cabin Bunk Bed
// -----------------------------------------------------------------------------

func mbnkbBuildCabin(b *mbnkbBuckets, rng *mbnkbRNG, width, depth, height float64, bedding bool) {
	postR := 0.052
	halfW := width*0.5 - postR
	halfD := depth*0.5 - postR

	lowerY := math.Max(0.38, math.Min(0.48, height*0.23))
	upperY := height * 0.65
	if upperY-lowerY < 0.72 {
		upperY = lowerY + 0.72
	}
	if height-upperY < 0.36 {
		upperY = height - 0.36
	}

	// 4 chunky peeled-timber log corner posts with base collars and turned finials.
	corners := [4][2]float64{
		{-halfW, -halfD},
		{halfW, -halfD},
		{-halfW, halfD},
		{halfW, halfD},
	}
	for _, c := range corners {
		// Base timber collar resting at y = 0.
		mbnkbAddCylinder(b.frameDark, [3]float64{c[0], 0, c[1]}, [3]float64{c[0], 0.045, c[1]}, postR*1.18, postR*1.08, 12, true, true)
		// Main peeled log post.
		mbnkbAddCylinder(b.frame, [3]float64{c[0], 0.045, c[1]}, [3]float64{c[0], height - 0.09, c[1]}, postR, postR*0.95, 12, true, true)
		// Decorative neck ring & turned log finial.
		mbnkbAddCylinder(b.frameDark, [3]float64{c[0], height - 0.09, c[1]}, [3]float64{c[0], height - 0.065, c[1]}, postR*0.72, postR*0.80, 12, true, true)
		mbnkbAddSphere(b.frame, c[0], height-0.042, c[1], postR*0.92, 0.044, postR*0.92, 7, 12)
	}

	// Heavy log headboards & footboards on both tiers with peeled sapling spindles.
	for _, xEnd := range []float64{-halfW, halfW} {
		for _, tierY := range []float64{lowerY, upperY} {
			railBot := tierY
			railTop := tierY + 0.32
			if tierY == upperY {
				railTop = math.Min(height-0.12, tierY+0.36)
			}
			// Lower & upper mortised log cross-rails.
			mbnkbAddCylinder(b.frame, [3]float64{xEnd, railBot, -halfD}, [3]float64{xEnd, railBot, halfD}, 0.036, 0.036, 10, true, true)
			mbnkbAddCylinder(b.frame, [3]float64{xEnd, railTop, -halfD}, [3]float64{xEnd, railTop, halfD}, 0.032, 0.032, 10, true, true)
			// End-grain tenon pegs protruding slightly past the posts.
			mbnkbAddCylinder(b.frameDark, [3]float64{xEnd, railTop, -halfD - postR*1.12}, [3]float64{xEnd, railTop, -halfD - postR*0.90}, 0.018, 0.018, 8, true, true)
			mbnkbAddCylinder(b.frameDark, [3]float64{xEnd, railTop, halfD + postR*0.90}, [3]float64{xEnd, railTop, halfD + postR*1.12}, 0.018, 0.018, 8, true, true)

			nSpindles := 4
			if depth > 1.25 {
				nSpindles = 6
			}
			for i := 1; i <= nSpindles; i++ {
				t := float64(i) / float64(nSpindles+1)
				pz := -halfD + t*(2.0*halfD)
				mbnkbAddCylinder(b.frame, [3]float64{xEnd, railBot + 0.01, pz}, [3]float64{xEnd, railTop - 0.01, pz}, 0.018, 0.016, 8, false, false)
			}
		}
	}

	// Timber side beams, iron corner straps, and seasoned cedar bed slats.
	for _, tierY := range []float64{lowerY, upperY} {
		// Thick log/timber side rails.
		mbnkbAddCylinder(b.frame, [3]float64{-halfW, tierY, -halfD}, [3]float64{halfW, tierY, -halfD}, 0.038, 0.038, 10, true, true)
		mbnkbAddCylinder(b.frame, [3]float64{-halfW, tierY, halfD}, [3]float64{halfW, tierY, halfD}, 0.038, 0.038, 10, true, true)
		// Forged-iron L-strap brackets at each corner joint.
		for _, c := range corners {
			sx := 1.0
			if c[0] > 0 {
				sx = -1.0
			}
			mbnkbAddBox(b.accent, c[0]+sx*0.02, tierY-0.028, c[1]-0.044, c[0]+sx*0.13, tierY+0.028, c[1]+0.044)
		}
		// Inner cedar ledger cleats + transverse wooden slats.
		mbnkbAddBox(b.frameDark, -halfW+0.04, tierY-0.022, -halfD+0.035, halfW-0.04, tierY+0.002, -halfD+0.068)
		mbnkbAddBox(b.frameDark, -halfW+0.04, tierY-0.022, halfD-0.068, halfW-0.04, tierY+0.002, halfD-0.035)

		nSlats := int(math.Max(8, math.Round(width/0.19)))
		for i := 0; i < nSlats; i++ {
			sx := -halfW + 0.08 + (float64(i)/float64(nSlats-1))*(2.0*halfW-0.16)
			mbnkbAddBox(b.deck, sx-0.036, tierY+0.002, -halfD+0.040, sx+0.036, tierY+0.022, halfD-0.040)
		}
	}

	// Upper rustic log guardrails (full back + front leaving ladder gap).
	guardTop := math.Min(height-0.10, upperY+0.38)
	guardMid := upperY + (guardTop-upperY)*0.52
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardTop, -halfD}, [3]float64{halfW, guardTop, -halfD}, 0.024, 0.024, 10, true, true)
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardMid, -halfD}, [3]float64{halfW, guardMid, -halfD}, 0.020, 0.020, 10, true, true)
	for _, frac := range []float64{-0.28, 0.0, 0.28} {
		gx := frac * width
		mbnkbAddCylinder(b.frame, [3]float64{gx, upperY + 0.01, -halfD}, [3]float64{gx, guardTop, -halfD}, 0.017, 0.017, 8, false, false)
	}

	ladX0 := halfW - 0.54
	ladX1 := halfW - 0.14
	guardEnd := ladX0 - 0.06
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardTop, halfD}, [3]float64{guardEnd, guardTop, halfD}, 0.024, 0.024, 10, true, true)
	mbnkbAddCylinder(b.frame, [3]float64{-halfW, guardMid, halfD}, [3]float64{guardEnd, guardMid, halfD}, 0.020, 0.020, 10, true, true)
	for i := 0; i < 3; i++ {
		gx := -halfW + 0.16 + float64(i)*(guardEnd-(-halfW+0.16))/2.0
		mbnkbAddCylinder(b.frame, [3]float64{gx, upperY + 0.01, halfD}, [3]float64{gx, guardTop, halfD}, 0.017, 0.017, 8, false, false)
	}

	// Rustic peeled-log climbing ladder leaning slightly at the front foot end.
	ladBotZ := halfD + 0.16
	ladTopZ := halfD + 0.04
	ladTopY := upperY + 0.28
	for _, lx := range []float64{ladX0, ladX1} {
		mbnkbAddCylinder(b.frame, [3]float64{lx, 0, ladBotZ}, [3]float64{lx, ladTopY, ladTopZ}, 0.024, 0.022, 10, true, true)
	}
	nRungs := 5
	for i := 0; i < nRungs; i++ {
		frac := (0.24 + float64(i)*(upperY-0.14)/float64(nRungs-1)) / ladTopY
		ry := frac * ladTopY
		rz := ladBotZ + frac*(ladTopZ-ladBotZ)
		mbnkbAddCylinder(b.frameDark, [3]float64{ladX0, ry, rz}, [3]float64{ladX1, ry, rz}, 0.017, 0.017, 10, true, true)
	}

	// Under-bed wooden storage drawers (two side-by-side drawers tucked under the lower bunk).
	drawerH := lowerY - 0.055
	if drawerH >= 0.16 {
		bankX0 := -halfW + 0.08
		bankX1 := halfW - 0.08
		bankZ0 := -halfD + 0.06
		bankZ1 := halfD - 0.04
		// Recessed plinth frame resting on y = 0.
		mbnkbAddBox(b.frameDark, bankX0+0.02, 0, bankZ0+0.02, bankX1-0.02, 0.032, bankZ1-0.02)
		// Two side-by-side drawers with beveled faces and forged-iron handles.
		gap := 0.024
		midX := (bankX0 + bankX1) * 0.5
		drawerSpans := [2][2]float64{
			{bankX0, midX - gap*0.5},
			{midX + gap*0.5, bankX1},
		}
		for _, sp := range drawerSpans {
			// Subtle deterministic pull-out offset for lived-in feel.
			pullOut := rng.float64() * 0.025
			dx0, dx1 := sp[0], sp[1]
			dz0, dz1 := bankZ0+pullOut, bankZ1+pullOut
			// Drawer box body.
			mbnkbAddBox(b.deck, dx0+0.012, 0.032, dz0, dx1-0.012, drawerH-0.012, dz1-0.020)
			// Overhanging front panel with recessed trim.
			mbnkbAddBox(b.frame, dx0, 0.026, dz1-0.022, dx1, drawerH, dz1)
			mbnkbAddBox(b.frameDark, dx0+0.032, 0.056, dz1-0.002, dx1-0.032, drawerH-0.030, dz1+0.008)
			// Forged-iron curved bail handle.
			hcx := (dx0 + dx1) * 0.5
			hcy := 0.026 + (drawerH-0.026)*0.54
			mbnkbAddBox(b.accent, hcx-0.075, hcy-0.014, dz1+0.006, hcx+0.075, hcy+0.014, dz1+0.016)
			mbnkbAddCylinder(b.accent, [3]float64{hcx - 0.055, hcy, dz1 + 0.028}, [3]float64{hcx + 0.055, hcy, dz1 + 0.028}, 0.009, 0.009, 8, true, true)
			mbnkbAddCylinder(b.accent, [3]float64{hcx - 0.055, hcy, dz1 + 0.012}, [3]float64{hcx - 0.055, hcy, dz1 + 0.028}, 0.008, 0.008, 8, true, true)
			mbnkbAddCylinder(b.accent, [3]float64{hcx + 0.055, hcy, dz1 + 0.012}, [3]float64{hcx + 0.055, hcy, dz1 + 0.028}, 0.008, 0.008, 8, true, true)
		}
	}

	// Cabin lantern sconces mounted to the head-back post on both tiers.
	for _, tierY := range []float64{lowerY, upperY} {
		sy := tierY + 0.36
		if sy > height-0.14 {
			sy = height - 0.14
		}
		mbnkbAddBox(b.accent, -halfW+postR*0.6, sy-0.04, -halfD+postR*0.4, -halfW+postR*1.6, sy+0.04, -halfD+postR*1.2)
		mbnkbAddCylinder(b.accent, [3]float64{-halfW + postR*1.4, sy + 0.02, -halfD + postR*1.1}, [3]float64{-halfW + 0.15, sy + 0.02, -halfD + 0.13}, 0.010, 0.010, 8, true, true)
		// Lantern cap, base & warm glowing globe.
		lx, ly, lz := -halfW+0.15, sy-0.03, -halfD+0.13
		mbnkbAddCylinder(b.accent, [3]float64{lx, ly + 0.045, lz}, [3]float64{lx, ly + 0.068, lz}, 0.044, 0.018, 10, true, true)
		mbnkbAddCylinder(b.accent, [3]float64{lx, ly - 0.052, lz}, [3]float64{lx, ly - 0.036, lz}, 0.036, 0.036, 10, true, true)
		mbnkbAddSphere(b.light, lx, ly, lz, 0.034, 0.042, 0.034, 7, 10)
	}

	// Bedding on both tiers: thick quilted mattresses, linen pillows, and plaid wool quilts.
	if bedding {
		matW := width - 2.0*postR - 0.08
		matD := depth - 2.0*postR - 0.08
		matH := 0.16
		for _, tierY := range []float64{lowerY, upperY} {
			mbnkbAddBeddingTier(b, rng, 0, tierY+0.022, 0, matW, matD, matH, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Starship Crew Dual-Berth Capsule Pod
// -----------------------------------------------------------------------------

func mbnkbBuildScifi(b *mbnkbBuckets, rng *mbnkbRNG, width, depth, height float64, bedding bool) {
	halfW := width * 0.5
	halfD := depth * 0.5
	wallT := 0.075
	plinthH := 0.09
	roofT := 0.085

	lowerDeckY := plinthH + 0.14
	midDivY := plinthH + (height-plinthH-roofT)*0.50
	upperDeckY := midDivY + 0.065

	// Heavy gunmetal deck plinth resting at y = 0 with stabilizer feet.
	mbnkbAddBox(b.frameDark, -halfW+0.02, 0, -halfD+0.02, halfW-0.02, plinthH, halfD-0.02)
	for _, fx := range []float64{-halfW + 0.08, halfW - 0.08} {
		for _, fz := range []float64{-halfD + 0.08, halfD - 0.08} {
			mbnkbAddBox(b.accent, fx-0.07, 0, fz-0.07, fx+0.07, 0.024, fz+0.07)
		}
	}

	// Exterior ceramic-white capsule shell: back bulkhead, head/foot walls, and chamfered roof canopy.
	// Back bulkhead wall (-Z).
	mbnkbAddBox(b.frame, -halfW, plinthH, -halfD, halfW, height-roofT, -halfD+wallT)
	// Head (-X) and foot (+X) privacy end walls.
	mbnkbAddBox(b.frame, -halfW, plinthH, -halfD, -halfW+wallT, height-roofT, halfD)
	mbnkbAddBox(b.frame, halfW-wallT, plinthH, -halfD, halfW, height-roofT, halfD)
	// Chamfered top roof deck.
	mbnkbAddBox(b.frame, -halfW, height-roofT, -halfD, halfW, height-0.024, halfD)
	mbnkbAddBox(b.frameDark, -halfW+0.05, height-0.024, -halfD+0.05, halfW-0.05, height, halfD-0.05)

	// Structural gunmetal exterior vertical ribs & recessed seam channels on back and sides.
	for _, rx := range []float64{-halfW + 0.008, -width * 0.22, width * 0.22, halfW - 0.008} {
		mbnkbAddBox(b.frameDark, rx-0.022, plinthH, -halfD-0.012, rx+0.022, height-roofT+0.01, -halfD+0.015)
	}
	// Exterior side vent louvers on head & foot walls.
	for _, sx := range []float64{-halfW - 0.008, halfW + 0.008} {
		for _, vy := range []float64{lowerDeckY + 0.30, upperDeckY + 0.30} {
			for i := 0; i < 4; i++ {
				ly := vy + float64(i)*0.045
				mbnkbAddBox(b.frameDark, sx-0.010, ly, -halfD*0.45, sx+0.010, ly+0.020, halfD*0.45)
			}
		}
	}

	// Front chamfered privacy portal walls (+Z), leaving clean capsule berth openings.
	headPylonW := math.Max(0.24, width*0.14)
	footPylonW := math.Max(0.38, width*0.21)
	mbnkbAddBox(b.frame, -halfW, plinthH, halfD-wallT, -halfW+headPylonW, height-roofT, halfD)
	mbnkbAddBox(b.frame, halfW-footPylonW, plinthH, halfD-wallT, halfW, height-roofT, halfD)
	// Horizontal front bulkhead fascia bands (lower plinth trim, middle deck divider, upper safety coaming).
	mbnkbAddBox(b.frame, -halfW, plinthH, halfD-wallT, halfW, lowerDeckY+0.05, halfD)
	mbnkbAddBox(b.frame, -halfW, midDivY-0.025, halfD-wallT, halfW, upperDeckY+0.09, halfD)
	mbnkbAddBox(b.frameDark, -halfW+headPylonW-0.02, upperDeckY+0.09, halfD-wallT*0.7, halfW-footPylonW+0.02, upperDeckY+0.15, halfD+0.008)
	// Angled chamfer corner bolsters on both berth portals for sleek spaceship silhouette.
	portalX0 := -halfW + headPylonW
	portalX1 := halfW - footPylonW
	for _, span := range [2][2]float64{
		{lowerDeckY + 0.05, midDivY - 0.025},
		{upperDeckY + 0.15, height - roofT},
	} {
		yBot, yTop := span[0], span[1]
		chamf := 0.075
		mbnkbAddOrientedBox(b.frameDark,
			[3]float64{portalX0 + chamf*0.45, yTop - chamf*0.45, halfD - wallT*0.5},
			[3]float64{0.7071, 0.7071, 0}, [3]float64{-0.7071, 0.7071, 0}, [3]float64{0, 0, 1},
			chamf*0.72, 0.022, wallT*0.52)
		mbnkbAddOrientedBox(b.frameDark,
			[3]float64{portalX1 - chamf*0.45, yTop - chamf*0.45, halfD - wallT*0.5},
			[3]float64{0.7071, -0.7071, 0}, [3]float64{0.7071, 0.7071, 0}, [3]float64{0, 0, 1},
			chamf*0.72, 0.022, wallT*0.52)
		// Subtle lower portal sill trim.
		mbnkbAddBox(b.frameDark, portalX0, yBot-0.015, halfD-wallT-0.005, portalX1, yBot+0.012, halfD+0.008)
	}

	// Internal ribbed carbon berth decks & middle ceiling bulkhead divider.
	innerX0 := -halfW + wallT
	innerX1 := halfW - wallT
	innerZ0 := -halfD + wallT
	innerZ1 := halfD - wallT
	// Lower deck + under-berth storage drawer fascia.
	mbnkbAddBox(b.deck, innerX0, plinthH, innerZ0, innerX1, lowerDeckY, innerZ1+wallT*0.4)
	mbnkbAddBox(b.frameDark, portalX0+0.04, plinthH+0.02, halfD-0.01, portalX1-0.04, lowerDeckY+0.02, halfD+0.012)
	mbnkbAddBox(b.accent, (portalX0+portalX1)*0.5-0.12, plinthH+(lowerDeckY-plinthH)*0.5-0.012, halfD+0.010, (portalX0+portalX1)*0.5+0.12, plinthH+(lowerDeckY-plinthH)*0.5+0.012, halfD+0.022)
	// Middle divider slab & upper deck.
	mbnkbAddBox(b.frameDark, innerX0, midDivY-0.025, innerZ0, innerX1, midDivY+0.025, innerZ1+wallT*0.4)
	mbnkbAddBox(b.deck, innerX0, midDivY+0.025, innerZ0, innerX1, upperDeckY, innerZ1+wallT*0.4)
	// Deck rib strips inside both berths.
	for _, dy := range []float64{lowerDeckY, upperDeckY} {
		nRibs := 8
		for i := 0; i < nRibs; i++ {
			rx := innerX0 + 0.08 + float64(i)*(innerX1-innerX0-0.16)/float64(nRibs-1)
			mbnkbAddBox(b.frameDark, rx-0.014, dy, innerZ0+0.03, rx+0.014, dy+0.010, innerZ1-0.03)
		}
	}

	// Built-in bulkhead climbing ladder mounted on the front foot pylon (+Z, +X).
	ladCX := halfW - footPylonW*0.5
	ladSpan := math.Min(0.28, footPylonW*0.64)
	ladX0 := ladCX - ladSpan*0.5
	ladX1 := ladCX + ladSpan*0.5
	ladZ := halfD + 0.048
	ladTopY := upperDeckY + 0.34
	if ladTopY > height-roofT-0.04 {
		ladTopY = height - roofT - 0.04
	}
	for _, lx := range []float64{ladX0, ladX1} {
		mbnkbAddCylinder(b.frameDark, [3]float64{lx, 0, ladZ}, [3]float64{lx, ladTopY, ladZ}, 0.014, 0.014, 10, true, true)
		// Stand-off mounting brackets into the front pylon.
		for _, by := range []float64{0.18, midDivY, ladTopY - 0.04} {
			mbnkbAddCylinder(b.frameDark, [3]float64{lx, by, halfD - 0.01}, [3]float64{lx, by, ladZ}, 0.012, 0.012, 8, true, true)
		}
	}
	// Amber safety grab rail at top of upper berth entry.
	mbnkbAddCylinder(b.accent, [3]float64{ladX0, upperDeckY + 0.24, halfD + 0.025}, [3]float64{ladX1, upperDeckY + 0.24, halfD + 0.025}, 0.011, 0.011, 8, true, true)
	nRungs := 5
	for i := 0; i < nRungs; i++ {
		ry := 0.22 + float64(i)*(upperDeckY-0.06)/float64(nRungs-1)
		mbnkbAddBox(b.frameDark, ladX0, ry-0.010, ladZ-0.016, ladX1, ry+0.010, ladZ+0.016)
		mbnkbAddBox(b.accent, ladX0+0.03, ry+0.008, ladZ-0.008, ladX1-0.03, ry+0.014, ladZ+0.008)
	}

	// Head-end personal crew console + glowing cyan LED reading strips inside both berths.
	berthTops := [2]float64{midDivY - 0.025, height - roofT}
	berthDecks := [2]float64{lowerDeckY, upperDeckY}
	for i := 0; i < 2; i++ {
		dy := berthDecks[i]
		ceilY := berthTops[i]
		// Personal head bulkhead console bezel & glowing status display.
		conY := dy + 0.24
		mbnkbAddBox(b.frameDark, innerX0, conY, -halfD*0.42, innerX0+0.036, conY+0.15, halfD*0.36)
		mbnkbAddBox(b.light, innerX0+0.032, conY+0.026, -halfD*0.32, innerX0+0.044, conY+0.124, halfD*0.14)
		// Small amber tactile switches beside the screen.
		for k := 0; k < 3; k++ {
			kz := halfD*0.20 + float64(k)*0.042
			mbnkbAddBox(b.accent, innerX0+0.032, conY+0.045, kz-0.012, innerX0+0.045, conY+0.075, kz+0.012)
		}
		// Horizontal recessed cyan ceiling LED reading light bar running along the back soffit.
		mbnkbAddBox(b.frameDark, innerX0+0.08, ceilY-0.028, innerZ0, innerX1-0.08, ceilY, innerZ0+0.065)
		mbnkbAddBox(b.light, innerX0+0.12, ceilY-0.034, innerZ0+0.012, innerX1-0.12, ceilY-0.012, innerZ0+0.052)
		// Vertical exterior berth status LED indicator strip on the head pylon.
		mbnkbAddBox(b.light, -halfW+0.07, dy+0.14, halfD-0.004, -halfW+0.10, ceilY-0.08, halfD+0.010)
	}

	// Bedding on both berths: ergonomic foam mattress pad, molded bolster, thermal crew blanket.
	if bedding {
		matW := (innerX1 - innerX0) - 0.08
		matD := (innerZ1 - innerZ0) - 0.04
		matH := 0.11
		for _, dy := range berthDecks {
			mbnkbAddBeddingTier(b, rng, 0.02, dy+0.010, 0, matW, matD, matH, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Bedding Builder (Mattress, Plump Pillow, Folded Blanket)
// -----------------------------------------------------------------------------

func mbnkbAddBeddingTier(b *mbnkbBuckets, rng *mbnkbRNG, cx, baseY, cz, matW, matD, matH float64, quiltTrim bool) {
	// Beveled-edge mattress built from core slab + softer top crown + perimeter bolsters.
	bevel := math.Min(0.028, matH*0.24)
	x0, x1 := cx-matW*0.5, cx+matW*0.5
	z0, z1 := cz-matD*0.5, cz+matD*0.5

	mbnkbAddBox(b.mattress, x0+bevel, baseY, z0+bevel, x1-bevel, baseY+matH, z1-bevel)
	mbnkbAddBox(b.mattress, x0, baseY+bevel, z0+bevel, x1, baseY+matH-bevel, z1-bevel)
	mbnkbAddBox(b.mattress, x0+bevel, baseY+bevel, z0, x1-bevel, baseY+matH-bevel, z1)

	topY := baseY + matH

	// Plump pillow at the head end (-X) with subtle deterministic placement variation.
	pYaw := (rng.float64() - 0.5) * 0.14
	pOffZ := (rng.float64() - 0.5) * 0.06
	pRX := math.Min(0.20, matW*0.11)
	pRY := math.Min(0.068, matH*0.48)
	pRZ := math.Min(0.32, matD*0.36)
	pCX := x0 + pRX + 0.07
	pCY := topY + pRY*0.74
	pCZ := cz + pOffZ
	mbnkbAddRotatedEllipsoid(b.pillow, pCX, pCY, pCZ, pRX, pRY, pRZ, pYaw, 8, 14)

	// Folded blanket draped over the foot two-thirds of the mattress.
	blanketFrac := 0.58 + (rng.float64()-0.5)*0.06
	bx0 := x1 - matW*blanketFrac
	bx1 := x1 + 0.012
	bz0 := z0 - 0.010
	bz1 := z1 + 0.010
	bThick := 0.026

	// Top blanket cover layer.
	mbnkbAddBox(b.blanket, bx0, topY-0.004, bz0+0.012, bx1-0.012, topY+bThick, bz1-0.012)
	// Folded-over top cuff lip near the middle of the bed.
	mbnkbAddBox(b.blanket, bx0-0.010, topY+bThick-0.004, bz0+0.014, bx0+0.11, topY+bThick+0.020, bz1-0.014)
	// Side & foot drape flaps hugging the mattress sides.
	drapeY := baseY + matH*0.32
	mbnkbAddBox(b.blanket, bx0, drapeY, bz1-0.016, bx1, topY+bThick*0.8, bz1)
	mbnkbAddBox(b.blanket, bx0, drapeY, bz0, bx1, topY+bThick*0.8, bz0+0.016)
	mbnkbAddBox(b.blanket, bx1-0.018, drapeY, bz0, bx1, topY+bThick*0.8, bz1)

	// Optional contrasting quilt trim band for cabin plaid style.
	if quiltTrim {
		mbnkbAddBox(b.frameDark, bx0+0.12, topY+bThick-0.002, bz0+0.012, bx0+0.19, topY+bThick+0.006, bz1-0.012)
		mbnkbAddBox(b.frameDark, bx1-0.22, topY+bThick-0.002, bz0+0.012, bx1-0.15, topY+bThick+0.006, bz1-0.012)
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

func mbnkbAddBox(sm *mbnkbSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}

	type face struct {
		n [3]float32
		p [4][3]float64
	}
	faces := [6]face{
		// +X
		{n: [3]float32{1, 0, 0}, p: [4][3]float64{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}},
		// -X
		{n: [3]float32{-1, 0, 0}, p: [4][3]float64{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}},
		// +Y
		{n: [3]float32{0, 1, 0}, p: [4][3]float64{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}},
		// -Y
		{n: [3]float32{0, -1, 0}, p: [4][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}},
		// +Z
		{n: [3]float32{0, 0, 1}, p: [4][3]float64{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}},
		// -Z
		{n: [3]float32{0, 0, -1}, p: [4][3]float64{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(sm.positions))
		nv := math3d.Vec3{X: f.n[0], Y: f.n[1], Z: f.n[2]}
		for i := 0; i < 4; i++ {
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(f.p[i][0]),
				Y: float32(f.p[i][1]),
				Z: float32(f.p[i][2]),
			})
			sm.normals = append(sm.normals, nv)
			sm.uvs = append(sm.uvs, uvs[i])
		}
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mbnkbAddOrientedBox(sm *mbnkbSubmesh, center, xAxis, yAxis, zAxis [3]float64, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xx, xy, xz := mbnkbNormalize3(xAxis[0], xAxis[1], xAxis[2])
	yx, yy, yz := mbnkbNormalize3(yAxis[0], yAxis[1], yAxis[2])
	zx, zy, zz := mbnkbCross3(xx, xy, xz, yx, yy, yz)
	zx, zy, zz = mbnkbNormalize3(zx, zy, zz)
	yx, yy, yz = mbnkbCross3(zx, zy, zz, xx, xy, xz)
	yx, yy, yz = mbnkbNormalize3(yx, yy, yz)

	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + xx*sx*hx + yx*sy*hy + zx*sz*hz,
			center[1] + xy*sx*hx + yy*sy*hy + zy*sz*hz,
			center[2] + xz*sx*hx + yz*sy*hy + zz*sz*hz,
		}
	}

	type face struct {
		n [3]float64
		p [4][3]float64
	}
	faces := [6]face{
		{n: [3]float64{xx, xy, xz}, p: [4][3]float64{pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1)}},
		{n: [3]float64{-xx, -xy, -xz}, p: [4][3]float64{pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1)}},
		{n: [3]float64{yx, yy, yz}, p: [4][3]float64{pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1)}},
		{n: [3]float64{-yx, -yy, -yz}, p: [4][3]float64{pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1)}},
		{n: [3]float64{zx, zy, zz}, p: [4][3]float64{pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1)}},
		{n: [3]float64{-zx, -zy, -zz}, p: [4][3]float64{pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1)}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		base := uint32(len(sm.positions))
		nv := math3d.Vec3{X: float32(f.n[0]), Y: float32(f.n[1]), Z: float32(f.n[2])}
		for i := 0; i < 4; i++ {
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(f.p[i][0]),
				Y: float32(f.p[i][1]),
				Z: float32(f.p[i][2]),
			})
			sm.normals = append(sm.normals, nv)
			sm.uvs = append(sm.uvs, uvs[i])
		}
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mbnkbAddCylinder(sm *mbnkbSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, a).
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mbnkbCross3(rx, ry, rz, ax, ay, az)
	ux, uy, uz = mbnkbNormalize3(ux, uy, uz)
	vx, vy, vz := mbnkbCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mbnkbNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length
	base := uint32(len(sm.positions))

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radX := ux*ca + vx*sa
		radY := uy*ca + vy*sa
		radZ := uz*ca + vz*sa
		nx, ny, nz := mbnkbNormalize3(radX+ax*slope, radY+ay*slope, radZ+az*slope)
		nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p0[0] + radX*r0),
			Y: float32(p0[1] + radY*r0),
			Z: float32(p0[2] + radZ*r0),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0})

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p1[0] + radX*r1),
			Y: float32(p1[1] + radY*r1),
			Z: float32(p1[2] + radZ*r1),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		v00 := base + uint32(i*2)
		v10 := v00 + 1
		v01 := v00 + 2
		v11 := v00 + 3
		sm.indices = append(sm.indices, v00, v01, v11, v00, v11, v10)
	}

	if cap0 && r0 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		n0 := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])})
		sm.normals = append(sm.normals, n0)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX := ux*ca + vx*sa
			radY := uy*ca + vy*sa
			radZ := uz*ca + vz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p0[0] + radX*r0),
				Y: float32(p0[1] + radY*r0),
				Z: float32(p0[2] + radZ*r0),
			})
			sm.normals = append(sm.normals, n0)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		n1 := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])})
		sm.normals = append(sm.normals, n1)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radX := ux*ca + vx*sa
			radY := uy*ca + vy*sa
			radZ := uz*ca + vz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p1[0] + radX*r1),
				Y: float32(p1[1] + radY*r1),
				Z: float32(p1[2] + radZ*r1),
			})
			sm.normals = append(sm.normals, n1)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mbnkbAddSphere(sm *mbnkbSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	mbnkbAddRotatedEllipsoid(sm, cx, cy, cz, rx, ry, rz, 0, latSegs, lonSegs)
}

func mbnkbAddRotatedEllipsoid(sm *mbnkbSubmesh, cx, cy, cz, rx, ry, rz, yaw float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	base := uint32(len(sm.positions))
	stride := uint32(lonSegs + 1)

	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx := sp * ct * rx
			ly := cp * ry
			lz := sp * st * rz

			// Rotate around Y by yaw.
			px := lx*cyaw - lz*syaw
			pz := lx*syaw + lz*cyaw

			nlx, nly, nlz := sp*ct/rx, cp/ry, sp*st/rz
			nx := nlx*cyaw - nlz*syaw
			nz := nlx*syaw + nlz*cyaw
			nx, ny, nz := mbnkbNormalize3(nx, nly, nz)

			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + px),
				Y: float32(cy + ly),
				Z: float32(cz + pz),
			})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			v00 := base + uint32(i)*stride + uint32(j)
			v10 := v00 + stride
			v01 := v00 + 1
			v11 := v10 + 1
			if i > 0 {
				sm.indices = append(sm.indices, v00, v01, v10)
			}
			if i < latSegs-1 {
				sm.indices = append(sm.indices, v01, v11, v10)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, Math, Color, and Atomic IO Helpers
// -----------------------------------------------------------------------------

type mbnkbRNG struct {
	state uint64
}

func mbnkbNewRNG(seed int64) *mbnkbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbnkbRNG{state: s}
}

func (r *mbnkbRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbnkbRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mbnkbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbnkbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mbnkbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbnkbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbnkbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbnkbHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbnkbSRGBToLinear(float64(r) / 255.0),
		mbnkbSRGBToLinear(float64(g) / 255.0),
		mbnkbSRGBToLinear(float64(b) / 255.0),
	}
}

func mbnkbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-bunkbed-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
