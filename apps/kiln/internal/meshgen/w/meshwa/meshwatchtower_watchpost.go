package meshwa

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

const (
	mwtchDefaultStyle = "lookout"
	mwtchDefaultSeed  = int64(1)
	mwtchMinWidth     = 2.0
	mwtchMaxWidth     = 24.0
	mwtchMinDepth     = 2.0
	mwtchMaxDepth     = 24.0
	mwtchMinHeight    = 3.0
	mwtchMaxHeight    = 28.0
)

// WatchpostCommand builds the lookout and scrap styles of kiln gen mesh watchtower and the tollgate style of kiln gen mesh tollbooth, the models kiln gen mesh watchpost made before it was merged into them.
var WatchpostCommand = &clikit.Command{
	Name:   "meshwatchtower",
	Define: mwtchDefine,
}

type mwtchOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mwtchReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwtchResult struct {
	clikit.Result
	mwtchReport
}

func mwtchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mwtchDefaultStyle, "watchpost `style`: lookout, tollgate, or scrap")
	fs.Float64Var(&width, "width", 0, "overall footprint width along X in `metres` in [2.0, 24.0] (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint depth along Z in `metres` in [2.0, 24.0] (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall structure height above Y=0 in `metres` in [3.0, 28.0] (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "illuminate cab lamp, tollgate lantern, or scrap spotlight glow")
	fs.Int64Var(&seed, "seed", mwtchDefaultSeed, "deterministic PRNG `seed` for weathering and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	kind := strings.TrimPrefix(fs.Name(), "kiln ") // the generator that has these styles
	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("%s takes no positional arguments, got %d", kind, len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("%s needs -o <output.glb>", kind)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwtchValidStyle(style) {
			return clikit.Usagef("-style must be lookout, tollgate, or scrap, got %q", style)
		}

		if !mwtchIsFinite(width) || (width != 0 && (width < mwtchMinWidth || width > mwtchMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mwtchMinWidth, mwtchMaxWidth, width)
		}
		if !mwtchIsFinite(depth) || (depth != 0 && (depth < mwtchMinDepth || depth > mwtchMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mwtchMinDepth, mwtchMaxDepth, depth)
		}
		if !mwtchIsFinite(height) || (height != 0 && (height < mwtchMinHeight || height > mwtchMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mwtchMinHeight, mwtchMaxHeight, height)
		}

		opts := mwtchOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mwtchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwtchResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwatchtower"},
			mwtchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwtchValidStyle(style string) bool {
	switch style {
	case "lookout", "tollgate", "scrap":
		return true
	default:
		return false
	}
}

func mwtchDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "tollgate":
		return 9.0, 4.6, 4.8
	case "scrap":
		return 5.6, 5.0, 7.2
	default: // lookout
		return 5.2, 5.2, 13.5
	}
}

func mwtchNormalizeOptions(opts mwtchOptions) (mwtchOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mwtchDefaultStyle
	}
	if !mwtchValidStyle(opts.Style) {
		return mwtchOptions{}, fmt.Errorf("unsupported style %q", opts.Style)
	}

	defW, defD, defH := mwtchDefaultDims(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}
	if !mwtchIsFinite(opts.Width) || opts.Width < mwtchMinWidth || opts.Width > mwtchMaxWidth {
		return mwtchOptions{}, fmt.Errorf("width must be in [%v, %v], got %v", mwtchMinWidth, mwtchMaxWidth, opts.Width)
	}
	if !mwtchIsFinite(opts.Depth) || opts.Depth < mwtchMinDepth || opts.Depth > mwtchMaxDepth {
		return mwtchOptions{}, fmt.Errorf("depth must be in [%v, %v], got %v", mwtchMinDepth, mwtchMaxDepth, opts.Depth)
	}
	if !mwtchIsFinite(opts.Height) || opts.Height < mwtchMinHeight || opts.Height > mwtchMaxHeight {
		return mwtchOptions{}, fmt.Errorf("height must be in [%v, %v], got %v", mwtchMinHeight, mwtchMaxHeight, opts.Height)
	}
	return opts, nil
}

// ---------------------------------------------------------------------------
// Geometry buffers & PBR materials
// ---------------------------------------------------------------------------

type mwtchVec3 struct {
	x, y, z float64
}

type mwtchSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mwtchNewSubmesh(mat scenemodel.Material) *mwtchSubmesh {
	return &mwtchSubmesh{material: mat}
}

type mwtchMaterials struct {
	timber   *mwtchSubmesh
	planks   *mwtchSubmesh
	shingles *mwtchSubmesh
	stone    *mwtchSubmesh
	iron     *mwtchSubmesh
	scrap    *mwtchSubmesh
	accent   *mwtchSubmesh
	rubber   *mwtchSubmesh
	glass    *mwtchSubmesh
	emissive *mwtchSubmesh
}

func (m mwtchMaterials) list() []*mwtchSubmesh {
	return []*mwtchSubmesh{
		m.timber,
		m.planks,
		m.shingles,
		m.stone,
		m.iron,
		m.scrap,
		m.accent,
		m.rubber,
		m.glass,
		m.emissive,
	}
}

func mwtchNewMaterials(cfg mwtchOptions) mwtchMaterials {
	// Style-tuned palettes keep each watchpost archetype visually authentic.
	timberRGB := mwtchHexLinear(0x6E, 0x4A, 0x2E)
	planksRGB := mwtchHexLinear(0x96, 0x6B, 0x43)
	shinglesRGB := mwtchHexLinear(0x3D, 0x35, 0x30)
	stoneRGB := mwtchHexLinear(0x74, 0x72, 0x6C)
	ironRGB := mwtchHexLinear(0x2F, 0x33, 0x38)
	scrapRGB := mwtchHexLinear(0x88, 0x47, 0x2A)
	accentRGB := mwtchHexLinear(0xA6, 0x2C, 0x24)
	rubberRGB := mwtchHexLinear(0x1E, 0x20, 0x22)
	glassRGB := mwtchHexLinear(0x4E, 0x74, 0x82)

	emissiveBase := mwtchHexLinear(0xFF, 0xCC, 0x6E)
	emissiveStrength := float32(2.6)

	switch cfg.Style {
	case "lookout":
		// Aged western red cedar and forest-service roof shingles.
		timberRGB = mwtchHexLinear(0x6C, 0x46, 0x2B)
		planksRGB = mwtchHexLinear(0x9C, 0x72, 0x4A)
		shinglesRGB = mwtchHexLinear(0x36, 0x3A, 0x35)
		accentRGB = mwtchHexLinear(0x2E, 0x52, 0x38) // forest service green shutters/trim
		glassRGB = mwtchHexLinear(0x52, 0x7A, 0x88)
	case "tollgate":
		// Medieval oak beams, weathered limestone, and crimson/ivory heraldic barrier stripes.
		timberRGB = mwtchHexLinear(0x58, 0x3B, 0x25)
		planksRGB = mwtchHexLinear(0xC9, 0xBA, 0x9C) // pale plaster/whitewashed band & oak plank tone
		shinglesRGB = mwtchHexLinear(0x47, 0x36, 0x2C)
		stoneRGB = mwtchHexLinear(0x7B, 0x76, 0x6A)
		accentRGB = mwtchHexLinear(0x9E, 0x24, 0x20)
	case "scrap":
		// Wasteland sun-bleached scrap wood, oxidized corrugated iron, and halogen floodlight.
		timberRGB = mwtchHexLinear(0x64, 0x53, 0x40)
		planksRGB = mwtchHexLinear(0x82, 0x6E, 0x54)
		ironRGB = mwtchHexLinear(0x3B, 0x40, 0x44)
		scrapRGB = mwtchHexLinear(0x8D, 0x46, 0x27)
		accentRGB = mwtchHexLinear(0xC4, 0x8A, 0x22) // hazard ochre paint
		emissiveBase = mwtchHexLinear(0xF5, 0xF8, 0xFF)
		emissiveStrength = 3.2
	}

	var emissiveVec math3d.Vec3
	emissiveColor := emissiveBase
	if cfg.Lit {
		emissiveVec = math3d.Vec3{
			X: float32(emissiveBase[0]) * emissiveStrength,
			Y: float32(emissiveBase[1]) * emissiveStrength,
			Z: float32(emissiveBase[2]) * emissiveStrength,
		}
	} else {
		emissiveColor = mwtchHexLinear(0x7A, 0x80, 0x84)
	}

	return mwtchMaterials{
		timber: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_timber",
			BaseColor: mwtchVec4Color(timberRGB),
			Roughness: 0.78,
			Metallic:  0.0,
		}),
		planks: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_planks",
			BaseColor: mwtchVec4Color(planksRGB),
			Roughness: 0.74,
			Metallic:  0.0,
		}),
		shingles: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_shingles",
			BaseColor: mwtchVec4Color(shinglesRGB),
			Roughness: 0.84,
			Metallic:  0.0,
		}),
		stone: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_stone",
			BaseColor: mwtchVec4Color(stoneRGB),
			Roughness: 0.88,
			Metallic:  0.0,
		}),
		iron: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_iron",
			BaseColor: mwtchVec4Color(ironRGB),
			Roughness: 0.44,
			Metallic:  0.86,
		}),
		scrap: mwtchNewSubmesh(scenemodel.Material{
			Name:        "watchpost_scrap",
			DoubleSided: true,
			BaseColor:   mwtchVec4Color(scrapRGB),
			Roughness:   0.72,
			Metallic:    0.55,
		}),
		accent: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_accent",
			BaseColor: mwtchVec4Color(accentRGB),
			Roughness: 0.60,
			Metallic:  0.06,
		}),
		rubber: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_rubber",
			BaseColor: mwtchVec4Color(rubberRGB),
			Roughness: 0.90,
			Metallic:  0.0,
		}),
		glass: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_glass",
			BaseColor: mwtchVec4Color(glassRGB),
			Roughness: 0.12,
			Metallic:  0.15,
		}),
		emissive: mwtchNewSubmesh(scenemodel.Material{
			Name:      "watchpost_emissive",
			BaseColor: mwtchVec4Color(emissiveColor),
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive:  emissiveVec,
		}),
	}
}

// ---------------------------------------------------------------------------
// Top-level build & GLB export
// ---------------------------------------------------------------------------

func mwtchBuild(opts mwtchOptions) (*scenemodel.Built, mwtchReport, error) {
	cfg, err := mwtchNormalizeOptions(opts)
	if err != nil {
		return nil, mwtchReport{}, err
	}

	rng := mwtchNewRNG(cfg.Seed)
	mats := mwtchNewMaterials(cfg)

	switch cfg.Style {
	case "lookout":
		mwtchBuildLookout(rng, mats)
	case "tollgate":
		mwtchBuildTollgate(rng, mats)
	case "scrap":
		mwtchBuildScrap(rng, mats)
	}

	submeshes := mats.list()

	// Measure raw canonical bounds before fitting to requested width/depth/height.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[0], 1) {
		return nil, mwtchReport{}, fmt.Errorf("style %q produced no geometry", cfg.Style)
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-4)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-4)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-4)
	midX := 0.5 * (rawMin[0] + rawMax[0])
	midZ := 0.5 * (rawMin[2] + rawMax[2])
	sx := cfg.Width / rawW
	sy := cfg.Height / rawH
	sz := cfg.Depth / rawD
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	// Fit to exact requested footprint/height, center on X/Z, and ground cleanly on Y=0.
	for _, sm := range submeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32((float64(sm.positions[i].X) - midX) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - rawMin[1]) * sy)
			sm.positions[i].Z = float32((float64(sm.positions[i].Z) - midZ) * sz)

			nx, ny, nz := mwtchNormalize3(
				float64(sm.normals[i].X)*invSX,
				float64(sm.normals[i].Y)*invSY,
				float64(sm.normals[i].Z)*invSZ,
			)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mwtchReport{}, fmt.Errorf("style %q produced no renderable submeshes", cfg.Style)
	}

	nodeName := "watchpost_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mwtchReport{}, fmt.Errorf("build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mwtchReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Lit:       cfg.Lit,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwtchCleanVec3(bMin),
		BoundsMax: mwtchCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwtchWriteGLB(outPath string, opts mwtchOptions) (mwtchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwtchReport{}, errors.New("output path is required")
	}

	built, rep, err := mwtchBuild(opts)
	if err != nil {
		return mwtchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwtchReport{}, fmt.Errorf("export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwtchReport{}, fmt.Errorf("mkdir: %w", err)
	}
	if err := mwtchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwtchReport{}, fmt.Errorf("write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Ranger Forest Fire-Lookout Cabin Post ("lookout")
// ---------------------------------------------------------------------------

// mwtchBuildLookout builds a Firewatch-inspired wilderness timber fire-lookout
// tower cabin on tall X-braced stilts with a switchback staircase, wraparound
// catwalk balcony, panoramic windowed cab, hipped shingled roof, lightning rod,
// and rooftop radio antenna.
func mwtchBuildLookout(rng *mwtchRNG, m mwtchMaterials) {
	baseHalf := 1.85 // stilt spread at ground
	topHalf := 1.48  // stilt spread at deck underside (slight batter)
	deckY := 7.60    // catwalk floor height
	deckHalf := 2.45 // overhanging wraparound balcony half-extent
	cabHalf := 1.68  // cabin footprint half-extent
	cabH := 2.65     // cabin wall height
	roofBaseY := deckY + cabH
	roofH := 1.72

	// 1. Stone/concrete foundation footings under the 4 stilts and stair entry.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		fx := c[0] * baseHalf
		fz := c[1] * baseHalf
		mwtchAddBox(m.stone, fx, 0.22, fz, 0.72, 0.44, 0.72)
		mwtchAddBox(m.stone, fx, 0.48, fz, 0.52, 0.14, 0.52)
		// Iron anchor shoe at stilt base.
		mwtchAddBox(m.iron, fx, 0.60, fz, 0.30, 0.14, 0.30)
	}
	// Ground stair-base stone pad on front-right (+Z, +X).
	mwtchAddBox(m.stone, 0.55, 0.08, baseHalf+0.42, 1.35, 0.16, 0.85)

	// 2. Four battered corner timber stilt columns.
	stiltAt := func(cornerIdx int, t float64) mwtchVec3 {
		c := corners[cornerIdx]
		x := c[0] * (baseHalf + (topHalf-baseHalf)*t)
		z := c[1] * (baseHalf + (topHalf-baseHalf)*t)
		y := 0.55 + (deckY-0.55)*t
		return mwtchVec3{x, y, z}
	}
	for i := 0; i < 4; i++ {
		p0 := stiltAt(i, 0.0)
		p1 := stiltAt(i, 1.0)
		mwtchAddOrientedBox(m.timber, p0, p1, 0.24, 0.24)
	}

	// 3. Multi-tier horizontal ledger girts and diagonal X-bracing on all 4 faces.
	const tiers = 3
	for tier := 0; tier < tiers; tier++ {
		t0 := float64(tier) / float64(tiers)
		t1 := float64(tier+1) / float64(tiers)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			a0 := stiltAt(side, t0)
			b0 := stiltAt(next, t0)
			a1 := stiltAt(side, t1)
			b1 := stiltAt(next, t1)

			// Horizontal ledger at top of tier.
			mwtchAddOrientedBox(m.timber, a1, b1, 0.15, 0.18)

			// Leave a clean opening on the front (+Z) bottom tier for stair access.
			if !(tier == 0 && side == 2) {
				mwtchAddOrientedBox(m.timber, a0, b1, 0.11, 0.13)
				mwtchAddOrientedBox(m.timber, b0, a1, 0.11, 0.13)
				// Central iron gusset bolt plate where X-braces cross.
				mid := mwtchScale(mwtchAdd(mwtchAdd(a0, b1), mwtchAdd(b0, a1)), 0.25)
				mwtchAddBox(m.iron, mid.x, mid.y, mid.z, 0.18, 0.18, 0.18)
			}
		}
	}

	// 4. Switchback wooden staircase climbing from ground to mid-landing to deck.
	midY := deckY * 0.50
	// Mid-landing platform on the -X / +Z side.
	mwtchAddBox(m.planks, -0.25, midY-0.06, 1.25, 2.55, 0.12, 1.05)
	mwtchAddBox(m.timber, -0.25, midY-0.18, 1.25, 2.60, 0.14, 0.16)
	mwtchAddBox(m.timber, -0.25, midY-0.18, 1.72, 2.60, 0.14, 0.14)
	// Landing guardrail on outer edge (+Z).
	mwtchAddBox(m.timber, -0.25, midY+0.92, 1.72, 2.55, 0.08, 0.08)
	mwtchAddBox(m.timber, -0.25, midY+0.48, 1.72, 2.55, 0.06, 0.06)
	for _, lx := range []float64{-1.45, -0.25, 0.95} {
		mwtchAddBox(m.timber, lx, midY+0.46, 1.72, 0.09, 0.96, 0.09)
	}

	// Flight 1: ground (+X=0.85, +Z=1.65) up to mid-landing (-X=-0.95, +Z=1.35).
	mwtchAddStairFlight(m.timber, m.planks,
		mwtchVec3{0.85, 0.16, 1.70},
		mwtchVec3{-0.95, midY, 1.35},
		0.78, 14, true)
	// Flight 2: mid-landing (-X=-0.95, +Z=0.85) switching back up to deck (+X=0.95, +Z=0.85).
	mwtchAddStairFlight(m.timber, m.planks,
		mwtchVec3{-0.95, midY, 0.85},
		mwtchVec3{0.95, deckY, 0.85},
		0.78, 14, false)

	// 5. Under-deck floor joists, knee braces, and wraparound catwalk balcony.
	for i := -3; i <= 3; i++ {
		off := float64(i) * (deckHalf * 2.0 / 6.5)
		mwtchAddBox(m.timber, off, deckY-0.16, 0, 0.12, 0.20, deckHalf*2.0-0.12)
	}
	mwtchAddBox(m.timber, 0, deckY-0.18, deckHalf-0.08, deckHalf*2.0, 0.22, 0.14)
	mwtchAddBox(m.timber, 0, deckY-0.18, -deckHalf+0.08, deckHalf*2.0, 0.22, 0.14)
	// Diagonal knee braces from stilt tops out to catwalk rim.
	for i, c := range corners {
		topP := stiltAt(i, 0.84)
		rimX := mwtchVec3{c[0] * (deckHalf - 0.14), deckY - 0.16, c[1] * topHalf}
		rimZ := mwtchVec3{c[0] * topHalf, deckY - 0.16, c[1] * (deckHalf - 0.14)}
		mwtchAddOrientedBox(m.timber, topP, rimX, 0.12, 0.14)
		mwtchAddOrientedBox(m.timber, topP, rimZ, 0.12, 0.14)
	}

	// Catwalk plank decking (segmented boards with subtle seed variation).
	plankCount := 18
	plankStep := (deckHalf * 2.0) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -deckHalf + (float64(i)+0.5)*plankStep
		jitter := (rng.Float64() - 0.5) * 0.012
		mwtchAddBox(m.planks, 0, deckY+jitter, pz, deckHalf*2.0, 0.08, plankStep-0.025)
	}

	// Wraparound balcony railing (posts, top handrail, mid-rail, toe-kick).
	railH := 1.05
	railOff := deckHalf - 0.08
	mwtchAddBox(m.timber, 0, deckY+railH, -railOff, deckHalf*2.0, 0.09, 0.10)
	mwtchAddBox(m.timber, 0, deckY+railH, railOff, deckHalf*2.0, 0.09, 0.10)
	mwtchAddBox(m.timber, -railOff, deckY+railH, 0, 0.10, 0.09, deckHalf*2.0)
	mwtchAddBox(m.timber, railOff, deckY+railH, 0, 0.10, 0.09, deckHalf*2.0)

	mwtchAddBox(m.timber, 0, deckY+railH*0.52, -railOff, deckHalf*2.0, 0.06, 0.07)
	mwtchAddBox(m.timber, 0, deckY+railH*0.52, railOff, deckHalf*2.0, 0.06, 0.07)
	mwtchAddBox(m.timber, -railOff, deckY+railH*0.52, 0, 0.07, 0.06, deckHalf*2.0)
	mwtchAddBox(m.timber, railOff, deckY+railH*0.52, 0, 0.07, 0.06, deckHalf*2.0)

	for i := -3; i <= 3; i++ {
		p := float64(i) * (railOff / 3.0)
		mwtchAddBox(m.timber, p, deckY+railH*0.5, -railOff, 0.09, railH, 0.09)
		mwtchAddBox(m.timber, p, deckY+railH*0.5, railOff, 0.09, railH, 0.09)
		if i != -3 && i != 3 {
			mwtchAddBox(m.timber, -railOff, deckY+railH*0.5, p, 0.09, railH, 0.09)
			mwtchAddBox(m.timber, railOff, deckY+railH*0.5, p, 0.09, railH, 0.09)
		}
	}

	// 6. Panoramic windowed wooden lookout cab.
	wallT := 0.14
	wainscotH := 1.02
	winH := 1.24
	headerH := cabH - wainscotH - winH

	// Corner cab structural posts.
	for _, c := range corners {
		mwtchAddBox(m.timber, c[0]*(cabHalf-0.06), deckY+cabH*0.5, c[1]*(cabHalf-0.06), 0.16, cabH, 0.16)
	}
	// Lower wainscot walls (front +Z has door opening on right side).
	mwtchAddBox(m.planks, 0, deckY+wainscotH*0.5, -cabHalf+wallT*0.5, cabHalf*2.0, wainscotH, wallT)
	mwtchAddBox(m.planks, -cabHalf+wallT*0.5, deckY+wainscotH*0.5, 0, wallT, wainscotH, cabHalf*2.0)
	mwtchAddBox(m.planks, cabHalf-wallT*0.5, deckY+wainscotH*0.5, 0, wallT, wainscotH, cabHalf*2.0)
	// Front wainscot left of door.
	mwtchAddBox(m.planks, -0.52, deckY+wainscotH*0.5, cabHalf-wallT*0.5, cabHalf*2.0-1.08, wainscotH, wallT)

	// Wooden entry door on +Z face (right side) with upper glass lite and iron handle.
	doorX := 0.96
	mwtchAddBox(m.timber, doorX, deckY+1.06, cabHalf-0.05, 0.88, 2.12, 0.08)
	mwtchAddBox(m.glass, doorX, deckY+1.52, cabHalf-0.01, 0.62, 0.82, 0.03)
	mwtchAddBox(m.iron, doorX-0.30, deckY+1.02, cabHalf+0.02, 0.05, 0.16, 0.06)

	// Window sill & header trim wrapping all 4 faces.
	sillY := deckY + wainscotH + 0.04
	headY := deckY + wainscotH + winH + headerH*0.5
	for _, s := range []float64{-1, 1} {
		mwtchAddBox(m.timber, 0, sillY, s*cabHalf, cabHalf*2.0+0.12, 0.08, 0.18)
		mwtchAddBox(m.timber, s*cabHalf, sillY, 0, 0.18, 0.08, cabHalf*2.0+0.12)
		mwtchAddBox(m.timber, 0, headY, s*(cabHalf-wallT*0.5), cabHalf*2.0, headerH, wallT)
		mwtchAddBox(m.timber, s*(cabHalf-wallT*0.5), headY, 0, wallT, headerH, cabHalf*2.0)
	}

	// Panoramic recessed tinted glass panes + vertical window mullions.
	winMidY := deckY + wainscotH + winH*0.5
	mwtchAddBox(m.glass, 0, winMidY, -cabHalf+0.06, cabHalf*2.0-0.24, winH-0.06, 0.04)
	mwtchAddBox(m.glass, -cabHalf+0.06, winMidY, 0, 0.04, winH-0.06, cabHalf*2.0-0.24)
	mwtchAddBox(m.glass, cabHalf-0.06, winMidY, 0, 0.04, winH-0.06, cabHalf*2.0-0.24)
	mwtchAddBox(m.glass, -0.52, winMidY, cabHalf-0.06, cabHalf*2.0-1.20, winH-0.06, 0.04)

	for _, mPos := range []float64{-0.56, 0.56} {
		mwtchAddBox(m.timber, mPos, winMidY, -cabHalf+0.06, 0.07, winH, 0.09)
		mwtchAddBox(m.timber, -cabHalf+0.06, winMidY, mPos, 0.09, winH, 0.07)
		mwtchAddBox(m.timber, cabHalf-0.06, winMidY, mPos, 0.09, winH, 0.07)
	}
	mwtchAddBox(m.timber, -0.52, winMidY, cabHalf-0.06, 0.07, winH, 0.09)

	// Propped-open wooden storm shutters / sun-shades angled outward over windows.
	shutterY := deckY + wainscotH + winH - 0.06
	shutterAngle := 0.52 + (rng.Float64()-0.5)*0.08
	mwtchAddRotatedBox(m.accent, 0, shutterY+0.12, -cabHalf-0.46, cabHalf*1.75, 0.05, 0.96, 0, -shutterAngle, 0)
	mwtchAddRotatedBox(m.accent, -cabHalf-0.46, shutterY+0.12, 0, 0.96, 0.05, cabHalf*1.75, 0, 0, shutterAngle)
	mwtchAddRotatedBox(m.accent, cabHalf+0.46, shutterY+0.12, 0, 0.96, 0.05, cabHalf*1.75, 0, 0, -shutterAngle)
	// Shutter support struts.
	for _, s := range []float64{-0.95, 0.95} {
		mwtchAddOrientedBox(m.iron, mwtchVec3{s, deckY + wainscotH + 0.15, -cabHalf}, mwtchVec3{s, shutterY - 0.10, -cabHalf - 0.78}, 0.03, 0.03)
		mwtchAddOrientedBox(m.iron, mwtchVec3{-cabHalf, deckY + wainscotH + 0.15, s}, mwtchVec3{-cabHalf - 0.78, shutterY - 0.10, s}, 0.03, 0.03)
		mwtchAddOrientedBox(m.iron, mwtchVec3{cabHalf, deckY + wainscotH + 0.15, s}, mwtchVec3{cabHalf + 0.78, shutterY - 0.10, s}, 0.03, 0.03)
	}

	// Interior Osborne firefinder map stand & glowing overhead cab lamp.
	mwtchAddCylinder(m.timber, mwtchVec3{0, deckY + 0.04, 0}, mwtchVec3{0, deckY + 0.95, 0}, 0.16, 0.12, 10, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{0, deckY + 0.95, 0}, mwtchVec3{0, deckY + 1.04, 0}, 0.42, 0.42, 12, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{0, roofBaseY - 0.05, 0}, mwtchVec3{0, roofBaseY - 0.46, 0}, 0.025, 0.025, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{0, roofBaseY - 0.44, 0}, mwtchVec3{0, roofBaseY - 0.56, 0}, 0.10, 0.24, 10, true, true)
	mwtchAddCylinder(m.emissive, mwtchVec3{0, roofBaseY - 0.54, 0}, mwtchVec3{0, roofBaseY - 0.72, 0}, 0.14, 0.11, 10, true, true)

	// 7. Hipped shingled roof with overhanging eaves, fascia & exposed rafter tails.
	eaveHalf := cabHalf + 0.86
	mwtchAddBox(m.timber, 0, roofBaseY+0.02, 0, eaveHalf*2.0, 0.12, eaveHalf*2.0)
	// Multi-tiered hipped shingle courses for crisp silhouette.
	mwtchAddHippedRoof(m.shingles, 0, roofBaseY+0.08, 0, eaveHalf*2.06, eaveHalf*2.06, 0.28, 0.28, roofH)
	mwtchAddBox(m.iron, 0, roofBaseY+0.08+roofH+0.04, 0, 0.34, 0.10, 0.34)

	// 8. Rooftop lightning rod & radio antenna mast with dipole cross-arms.
	peakY := roofBaseY + 0.08 + roofH + 0.09
	mwtchAddCylinder(m.iron, mwtchVec3{0, peakY, 0}, mwtchVec3{0, peakY + 1.45, 0}, 0.032, 0.010, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{0, peakY + 0.65, 0}, mwtchVec3{0, peakY + 0.72, 0}, 0.09, 0.09, 8, true, true)

	// Side-mounted radio antenna mast on -X, -Z roof eave.
	antX := -cabHalf - 0.18
	antZ := -cabHalf - 0.18
	antBaseY := roofBaseY - 0.35
	antTopY := peakY + 1.15
	mwtchAddCylinder(m.iron, mwtchVec3{antX, antBaseY, antZ}, mwtchVec3{antX, antTopY, antZ}, 0.035, 0.018, 8, true, true)
	// Dipole cross-arms & weather anemometer cross.
	mwtchAddOrientedBox(m.iron, mwtchVec3{antX - 0.58, antTopY - 0.32, antZ}, mwtchVec3{antX + 0.58, antTopY - 0.32, antZ}, 0.025, 0.025)
	mwtchAddOrientedBox(m.iron, mwtchVec3{antX, antTopY - 0.68, antZ - 0.44}, mwtchVec3{antX, antTopY - 0.68, antZ + 0.44}, 0.025, 0.025)
	mwtchAddOrientedBox(m.iron, mwtchVec3{antX, antBaseY + 0.45, antZ}, mwtchVec3{-cabHalf, roofBaseY - 0.05, -cabHalf}, 0.04, 0.04)
}

// ---------------------------------------------------------------------------
// Style 2: Medieval King's-Road Wooden & Stone Tollgate Watchpost ("tollgate")
// ---------------------------------------------------------------------------

// mwtchBuildTollgate builds a medieval wooden & stone tollgate watchpost with a
// counterweighted striped timber barrier arm, shingled guard shack, stone gate
// pier, weapon rack, hanging lantern, and roadside bollards.
func mwtchBuildTollgate(rng *mwtchRNG, m mwtchMaterials) {
	// Layout along X:
	// Guard shack on left (-4.2 .. -1.4), pivot yoke at -1.15, roadway (-1.15 .. +3.45),
	// far stone gate pier at +3.85.
	shackCX := -2.85
	shackW := 2.65
	shackD := 2.90
	plinthH := 0.42
	wallH := 2.45
	eaveY := plinthH + wallH

	// 1. Stone foundation plinth & cobbled threshold for guard shack.
	mwtchAddBox(m.stone, shackCX, plinthH*0.5, 0, shackW+0.28, plinthH, shackD+0.28)
	mwtchAddBox(m.stone, shackCX+shackW*0.5+0.34, 0.14, 0.55, 0.68, 0.28, 1.05) // entry step

	// 2. Timber-framed guard shack walls & corner posts.
	mwtchAddBox(m.planks, shackCX, plinthH+wallH*0.5, 0, shackW-0.14, wallH, shackD-0.14)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := shackCX + sx*(shackW*0.5-0.06)
			pz := sz * (shackD*0.5 - 0.06)
			mwtchAddBox(m.timber, px, plinthH+wallH*0.5, pz, 0.22, wallH+0.06, 0.22)
		}
	}
	// Horizontal timber sill, mid-rail, top plate, and Tudor-style diagonal braces.
	for _, yOff := range []float64{0.08, wallH * 0.46, wallH - 0.08} {
		mwtchAddBox(m.timber, shackCX, plinthH+yOff, shackD*0.5-0.04, shackW, 0.14, 0.14)
		mwtchAddBox(m.timber, shackCX, plinthH+yOff, -shackD*0.5+0.04, shackW, 0.14, 0.14)
		mwtchAddBox(m.timber, shackCX-shackW*0.5+0.04, plinthH+yOff, 0, 0.14, 0.14, shackD)
		mwtchAddBox(m.timber, shackCX+shackW*0.5-0.04, plinthH+yOff, 0, 0.14, 0.14, shackD)
	}
	mwtchAddOrientedBox(m.timber,
		mwtchVec3{shackCX - shackW*0.45, plinthH + 0.10, shackD*0.5 - 0.03},
		mwtchVec3{shackCX - 0.15, plinthH + wallH - 0.10, shackD*0.5 - 0.03}, 0.11, 0.11)
	mwtchAddOrientedBox(m.timber,
		mwtchVec3{shackCX + shackW*0.45, plinthH + 0.10, -shackD*0.5 + 0.03},
		mwtchVec3{shackCX + 0.15, plinthH + wallH - 0.10, -shackD*0.5 + 0.03}, 0.11, 0.11)

	// Checkpoint window facing roadway (+X side of shack) with timber counter shelf & warm interior glass.
	winX := shackCX + shackW*0.5
	mwtchAddBox(m.timber, winX+0.06, plinthH+1.04, -0.35, 0.28, 0.10, 1.08) // toll counter ledge
	mwtchAddBox(m.timber, winX+0.02, plinthH+1.84, -0.35, 0.16, 0.10, 1.04) // header
	mwtchAddBox(m.glass, winX-0.03, plinthH+1.44, -0.35, 0.06, 0.72, 0.86)
	mwtchAddBox(m.timber, winX+0.02, plinthH+1.44, -0.35, 0.07, 0.72, 0.06) // mullion
	// Open hinged wooden shutters flanking the toll window.
	mwtchAddRotatedBox(m.accent, winX+0.08, plinthH+1.44, -0.94, 0.06, 0.72, 0.36, 0.22, 0, 0)
	mwtchAddRotatedBox(m.accent, winX+0.08, plinthH+1.44, 0.24, 0.06, 0.72, 0.36, -0.22, 0, 0)

	// Heavy oak plank door on +X face toward +Z.
	mwtchAddBox(m.timber, winX-0.01, plinthH+0.98, 0.72, 0.12, 1.88, 0.86)
	mwtchAddBox(m.iron, winX+0.06, plinthH+1.42, 0.72, 0.04, 0.07, 0.78) // strap hinge
	mwtchAddBox(m.iron, winX+0.06, plinthH+0.52, 0.72, 0.04, 0.07, 0.78) // strap hinge
	mwtchAddBox(m.iron, winX+0.08, plinthH+0.98, 0.42, 0.06, 0.14, 0.06) // iron ring latch

	// 3. Overhanging pitched shingled guardhouse roof & stone chimney stub.
	mwtchAddHippedRoof(m.shingles, shackCX, eaveY+0.04, 0, shackW+0.95, shackD+0.95, 0.25, shackD*0.58, 1.55)
	mwtchAddBox(m.timber, shackCX, eaveY+1.60, 0, 0.18, 0.14, shackD*0.64) // ridge beam
	// Small stone chimney stack on rear-left corner.
	mwtchAddBox(m.stone, shackCX-shackW*0.30, eaveY+0.92, -shackD*0.26, 0.62, 1.85, 0.62)
	mwtchAddBox(m.stone, shackCX-shackW*0.30, eaveY+1.88, -shackD*0.26, 0.74, 0.14, 0.74)

	// 4. Hanging wrought-iron lantern extending over the toll checkpoint window.
	lanX := winX + 0.62
	lanY := plinthH + 2.18
	lanZ := -0.35
	mwtchAddOrientedBox(m.iron, mwtchVec3{winX, lanY + 0.18, lanZ}, mwtchVec3{lanX + 0.06, lanY + 0.18, lanZ}, 0.05, 0.05)
	mwtchAddOrientedBox(m.iron, mwtchVec3{winX, lanY - 0.22, lanZ}, mwtchVec3{lanX - 0.14, lanY + 0.18, lanZ}, 0.04, 0.04)
	mwtchAddCylinder(m.iron, mwtchVec3{lanX, lanY + 0.18, lanZ}, mwtchVec3{lanX, lanY - 0.05, lanZ}, 0.018, 0.018, 8, true, true)
	// Lantern cap, cage, base & glowing core.
	mwtchAddCylinder(m.iron, mwtchVec3{lanX, lanY - 0.05, lanZ}, mwtchVec3{lanX, lanY - 0.16, lanZ}, 0.04, 0.18, 8, true, true)
	mwtchAddCylinder(m.emissive, mwtchVec3{lanX, lanY - 0.16, lanZ}, mwtchVec3{lanX, lanY - 0.44, lanZ}, 0.12, 0.10, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{lanX, lanY - 0.44, lanZ}, mwtchVec3{lanX, lanY - 0.50, lanZ}, 0.14, 0.10, 8, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		cx := lanX + math.Cos(ang)*0.135
		cz := lanZ + math.Sin(ang)*0.135
		mwtchAddCylinder(m.iron, mwtchVec3{cx, lanY - 0.15, cz}, mwtchVec3{cx, lanY - 0.46, cz}, 0.012, 0.012, 6, true, true)
	}

	// 5. Weapon rack on front (+Z) exterior wall of guard shack holding 3 halberds/spears.
	rackZ := shackD*0.5 + 0.24
	mwtchAddBox(m.timber, shackCX-0.55, 0.65, rackZ, 0.10, 1.30, 0.36)
	mwtchAddBox(m.timber, shackCX+0.55, 0.65, rackZ, 0.10, 1.30, 0.36)
	mwtchAddBox(m.timber, shackCX, 0.22, rackZ, 1.24, 0.10, 0.34)
	mwtchAddBox(m.timber, shackCX, 1.06, rackZ, 1.24, 0.08, 0.14)
	for i := 0; i < 3; i++ {
		wx := shackCX - 0.36 + float64(i)*0.36 + (rng.Float64()-0.5)*0.03
		mwtchAddCylinder(m.timber, mwtchVec3{wx, 0.26, rackZ + 0.04}, mwtchVec3{wx, 2.32, rackZ - 0.04}, 0.024, 0.022, 8, true, true)
		// Forged spearhead / halberd blade.
		mwtchAddCylinder(m.iron, mwtchVec3{wx, 2.30, rackZ - 0.04}, mwtchVec3{wx, 2.66, rackZ - 0.05}, 0.042, 0.004, 6, true, true)
		if i == 1 {
			// Central halberd axe blade.
			mwtchAddBox(m.iron, wx+0.09, 2.34, rackZ-0.04, 0.16, 0.22, 0.024)
		}
	}

	// 6. Counterweighted striped timber barrier arm across the king's road.
	pivotX := -0.95
	pivotY := 1.18
	pivotZ := 0.0
	// Stone base & twin timber fulcrum posts.
	mwtchAddBox(m.stone, pivotX, 0.22, pivotZ, 0.76, 0.44, 0.86)
	mwtchAddBox(m.timber, pivotX, 0.90, pivotZ-0.22, 0.22, 1.38, 0.18)
	mwtchAddBox(m.timber, pivotX, 0.90, pivotZ+0.22, 0.22, 1.38, 0.18)
	// Iron pivot axle through fulcrum.
	mwtchAddCylinder(m.iron, mwtchVec3{pivotX, pivotY, pivotZ - 0.38}, mwtchVec3{pivotX, pivotY, pivotZ + 0.38}, 0.045, 0.045, 10, true, true)

	// Slight deterministic elevation tilt (almost closed checkpoint barrier).
	armTilt := 0.035 + (rng.Float64()-0.5)*0.025
	armPoint := func(s float64) mwtchVec3 {
		return mwtchVec3{
			x: pivotX + math.Cos(armTilt)*s,
			y: pivotY + math.Sin(armTilt)*s,
			z: pivotZ,
		}
	}
	// Segmented red-and-ivory striped boom stretching from counterweight (-1.35) to far pier (+4.75).
	const segCount = 10
	segStart := -1.30
	segEnd := 4.78
	segLen := (segEnd - segStart) / float64(segCount)
	for i := 0; i < segCount; i++ {
		s0 := segStart + float64(i)*segLen
		s1 := s0 + segLen
		tMid := float64(i) / float64(segCount)
		thick := 0.17 - 0.05*tMid
		sm := m.accent
		if i%2 == 1 {
			sm = m.planks
		}
		mwtchAddOrientedBox(sm, armPoint(s0), armPoint(s1), thick, thick)
	}
	// Iron pivot collar plates on the boom.
	mwtchAddBox(m.iron, pivotX, pivotY, pivotZ, 0.36, 0.24, 0.24)

	// Heavy stone-and-iron counterweight box strapped to tail end of boom.
	cwPos := armPoint(-1.18)
	mwtchAddBox(m.stone, cwPos.x, cwPos.y-0.22, cwPos.z, 0.56, 0.56, 0.52)
	mwtchAddBox(m.iron, cwPos.x, cwPos.y-0.22, cwPos.z, 0.60, 0.08, 0.56)
	mwtchAddBox(m.iron, cwPos.x, cwPos.y+0.02, cwPos.z, 0.60, 0.08, 0.56)

	// 7. Far-side weathered stone gate pier with iron catch-cradle & wooden toll barrel.
	pierX := 3.85
	mwtchAddBox(m.stone, pierX, 0.20, 0, 1.18, 0.40, 1.18)
	mwtchAddBox(m.stone, pierX, 0.88, 0, 0.92, 0.98, 0.92)
	mwtchAddBox(m.stone, pierX, 1.44, 0, 1.06, 0.16, 1.06)
	mwtchAddHippedRoof(m.stone, pierX, 1.52, 0, 0.96, 0.96, 0.24, 0.24, 0.34)
	// Iron Y-cradle catching the barrier tip.
	cradleY := armPoint(pierX - pivotX).y
	mwtchAddBox(m.iron, pierX-0.36, cradleY-0.12, 0, 0.14, 0.12, 0.26)
	mwtchAddBox(m.iron, pierX-0.36, cradleY+0.04, -0.14, 0.12, 0.26, 0.05)
	mwtchAddBox(m.iron, pierX-0.36, cradleY+0.04, 0.14, 0.12, 0.26, 0.05)

	// Roadside wheel-guard timber bollards flanking the checkpoint lane.
	for _, bx := range []float64{-0.95, 3.25} {
		for _, bz := range []float64{-1.45, 1.45} {
			mwtchAddCylinder(m.timber, mwtchVec3{bx, 0, bz}, mwtchVec3{bx, 0.88, bz}, 0.15, 0.13, 10, true, true)
			mwtchAddCylinder(m.iron, mwtchVec3{bx, 0.70, bz}, mwtchVec3{bx, 0.78, bz}, 0.145, 0.145, 10, false, false)
		}
	}

	// Stacked toll barrel & wooden supply crate next to shack.
	mwtchAddCylinder(m.timber, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0, 0.65}, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0.86, 0.65}, 0.30, 0.28, 12, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0.20, 0.65}, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0.25, 0.65}, 0.308, 0.308, 12, false, false)
	mwtchAddCylinder(m.iron, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0.66, 0.65}, mwtchVec3{shackCX - shackW*0.5 - 0.42, 0.71, 0.65}, 0.296, 0.296, 12, false, false)
}

// ---------------------------------------------------------------------------
// Style 3: Post-Apocalyptic Scrap Watch Platform ("scrap")
// ---------------------------------------------------------------------------

// mwtchBuildScrap builds a post-apocalyptic scavenged steel-and-scaffold watch
// platform with welded corrugated iron shields, tire barricades, a swivel
// halogen spotlight, lean-to scrap canopy, and hanging rope ladder.
func mwtchBuildScrap(rng *mwtchRNG, m mwtchMaterials) {
	spanX := 1.65
	spanZ := 1.45
	deckY := 4.35
	roofY := 6.65

	// 1. Ground-level defensive tire barricades & concrete rubble blocks.
	tireSpots := [][3]float64{
		{-2.10, 0, 1.55},
		{-1.22, 0, 1.88},
		{1.30, 0, 1.82},
		{2.12, 0, 1.38},
		{-2.15, 0, -1.35},
		{2.15, 0, -1.40},
		{0.05, 0, -1.92},
	}
	for idx, ts := range tireSpots {
		jx := (rng.Float64() - 0.5) * 0.14
		jz := (rng.Float64() - 0.5) * 0.14
		cx, cz := ts[0]+jx, ts[2]+jz
		// Bottom flat tire on ground.
		mwtchAddTorus(m.rubber, cx, 0.16, cz, 0.36, 0.16, 14, 8, 1)
		// Second stacked tire on alternating positions.
		if idx%2 == 0 {
			ox := (rng.Float64() - 0.5) * 0.08
			oz := (rng.Float64() - 0.5) * 0.08
			mwtchAddTorus(m.rubber, cx+ox, 0.47, cz+oz, 0.35, 0.155, 14, 8, 1)
		}
	}
	// Leaning salvaged tire against front-left barricade & concrete jersey blocks.
	mwtchAddBox(m.stone, -0.82, 0.36, -1.78, 1.15, 0.72, 0.46)
	mwtchAddBox(m.stone, 0.92, 0.34, -1.74, 1.10, 0.68, 0.44)
	// Angled rebar anti-vehicle spikes at base corners.
	for _, s := range []float64{-1, 1} {
		mwtchAddCylinder(m.iron, mwtchVec3{s * 2.05, 0.0, 1.10}, mwtchVec3{s * 2.55, 1.05, 1.75}, 0.035, 0.015, 6, true, true)
		mwtchAddCylinder(m.iron, mwtchVec3{s * 2.05, 0.0, -1.10}, mwtchVec3{s * 2.55, 1.02, -1.72}, 0.035, 0.015, 6, true, true)
	}

	// 2. Tubular steel scaffolding tower (4 corner standards + 2 tiers of ledgers & X-braces).
	corners := [4][2]float64{{-spanX, -spanZ}, {spanX, -spanZ}, {spanX, spanZ}, {-spanX, spanZ}}
	for _, c := range corners {
		// Heavy steel baseplate.
		mwtchAddBox(m.iron, c[0], 0.04, c[1], 0.38, 0.08, 0.38)
		// Main vertical scaffold pipe rising past deck to support parapet & canopy.
		topY := deckY + 1.18
		if c[1] < 0 {
			topY = roofY + 0.18 // taller rear standards for lean-to canopy
		} else {
			topY = roofY - 0.32
		}
		mwtchAddCylinder(m.iron, mwtchVec3{c[0], 0.08, c[1]}, mwtchVec3{c[0], topY, c[1]}, 0.065, 0.065, 10, true, true)
	}

	// Horizontal scaffold ledgers & diagonal X-braces on 2 lower tiers.
	tierYs := []float64{0.30, 2.25, deckY - 0.12}
	for t := 0; t < len(tierYs)-1; t++ {
		y0, y1 := tierYs[t], tierYs[t+1]
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			a0 := mwtchVec3{corners[side][0], y0, corners[side][1]}
			b0 := mwtchVec3{corners[next][0], y0, corners[next][1]}
			a1 := mwtchVec3{corners[side][0], y1, corners[side][1]}
			b1 := mwtchVec3{corners[next][0], y1, corners[next][1]}

			mwtchAddCylinder(m.iron, a1, b1, 0.042, 0.042, 8, true, true)
			// Leave front (+Z) open for rope ladder climb.
			if side != 2 {
				mwtchAddCylinder(m.iron, a0, b1, 0.030, 0.030, 8, true, true)
				mwtchAddCylinder(m.iron, b0, a1, 0.030, 0.030, 8, true, true)
			}
		}
	}

	// 3. Salvaged steel-and-plank watch platform deck.
	mwtchAddBox(m.iron, 0, deckY-0.10, 0, spanX*2.0+0.36, 0.12, spanZ*2.0+0.36)
	const boardCount = 12
	boardStep := (spanZ*2.0 + 0.24) / float64(boardCount)
	for i := 0; i < boardCount; i++ {
		bz := -(spanZ + 0.12) + (float64(i)+0.5)*boardStep
		jy := (rng.Float64() - 0.5) * 0.015
		mwtchAddBox(m.planks, 0, deckY+jy, bz, spanX*2.0+0.26, 0.07, boardStep-0.025)
	}

	// 4. Welded corrugated iron armor shields wrapping the upper watch parapet.
	shieldY := deckY + 0.62
	// Front (+Z) split corrugated shields leaving a center ladder/observation gap.
	mwtchAddCorrugatedPanel(m.scrap, -0.92, shieldY, spanZ+0.12, 1.55, 1.12, 0.04, 0.038, 9, 0.03, -0.05)
	mwtchAddCorrugatedPanel(m.scrap, 0.96, shieldY+0.04, spanZ+0.12, 1.48, 1.18, 0.04, 0.038, 9, -0.04, -0.04)
	// Painted hazard/faction stripe plate welded to front-left shield.
	mwtchAddRotatedBox(m.accent, -0.92, shieldY+0.18, spanZ+0.18, 1.05, 0.24, 0.03, 0.03, -0.05, 0)

	// Left (-X), right (+X), and rear (-Z) corrugated parapet shields.
	mwtchAddCorrugatedPanel(m.scrap, -spanX-0.12, shieldY+0.03, 0, spanZ*2.0+0.15, 1.16, 0.04, 0.038, 12, math.Pi*0.5+0.02, -0.04)
	mwtchAddCorrugatedPanel(m.scrap, spanX+0.12, shieldY-0.02, 0, spanZ*2.0+0.15, 1.10, 0.04, 0.038, 12, -math.Pi*0.5-0.03, -0.05)
	mwtchAddCorrugatedPanel(m.scrap, 0, shieldY+0.05, -spanZ-0.12, spanX*2.0+0.20, 1.24, 0.04, 0.038, 14, math.Pi, -0.03)

	// Welded steel angle-iron top rail & firing-slit visor bars.
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX, deckY + 1.22, -spanZ}, mwtchVec3{spanX, deckY + 1.22, -spanZ}, 0.035, 0.035, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX, deckY + 1.22, -spanZ}, mwtchVec3{-spanX, deckY + 1.22, spanZ}, 0.035, 0.035, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{spanX, deckY + 1.22, -spanZ}, mwtchVec3{spanX, deckY + 1.22, spanZ}, 0.035, 0.035, 8, true, true)

	// 5. Sloped lean-to corrugated iron canopy roof over the platform.
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX, roofY, -spanZ}, mwtchVec3{spanX, roofY, -spanZ}, 0.045, 0.045, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX, roofY - 0.48, spanZ}, mwtchVec3{spanX, roofY - 0.48, spanZ}, 0.045, 0.045, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX, roofY, -spanZ}, mwtchVec3{-spanX, roofY - 0.48, spanZ}, 0.040, 0.040, 8, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{spanX, roofY, -spanZ}, mwtchVec3{spanX, roofY - 0.48, spanZ}, 0.040, 0.040, 8, true, true)

	roofSlope := math.Atan2(0.48, spanZ*2.0)
	mwtchAddCorrugatedPanel(m.scrap, 0, roofY-0.20, 0, spanX*2.0+0.88, spanZ*2.0+0.78, 0.04, 0.042, 16, 0, math.Pi*0.5-roofSlope)

	// 6. Swivel-mounted halogen spotlight at front-right corner of deck.
	spotX := spanX - 0.22
	spotY := deckY + 1.48
	spotZ := spanZ + 0.14
	mwtchAddCylinder(m.iron, mwtchVec3{spotX, deckY + 1.14, spotZ - 0.10}, mwtchVec3{spotX, spotY - 0.12, spotZ - 0.04}, 0.036, 0.032, 8, true, true)
	// Spotlight yoke & cylindrical lamp drum aimed slightly downward and forward (+Z).
	mwtchAddBox(m.iron, spotX, spotY-0.12, spotZ-0.04, 0.36, 0.05, 0.06)
	mwtchAddCylinder(m.iron, mwtchVec3{spotX, spotY + 0.04, spotZ - 0.22}, mwtchVec3{spotX, spotY - 0.04, spotZ + 0.18}, 0.18, 0.24, 14, true, true)
	mwtchAddCylinder(m.emissive, mwtchVec3{spotX, spotY - 0.04, spotZ + 0.16}, mwtchVec3{spotX, spotY - 0.05, spotZ + 0.21}, 0.20, 0.20, 14, true, true)

	// Salvaged rooftop radio whip antenna & scrap fuel drum on deck.
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX + 0.10, roofY, -spanZ + 0.10}, mwtchVec3{-spanX + 0.10, roofY + 1.15, -spanZ + 0.10}, 0.025, 0.010, 8, true, true)
	mwtchAddOrientedBox(m.iron, mwtchVec3{-spanX - 0.24, roofY + 0.72, -spanZ + 0.10}, mwtchVec3{-spanX + 0.44, roofY + 0.72, -spanZ + 0.10}, 0.018, 0.018)
	// Salvaged steel fuel drum on platform deck.
	mwtchAddCylinder(m.accent, mwtchVec3{-spanX + 0.52, deckY + 0.04, -spanZ + 0.55}, mwtchVec3{-spanX + 0.52, deckY + 0.94, -spanZ + 0.55}, 0.29, 0.29, 12, true, true)
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX + 0.52, deckY + 0.34, -spanZ + 0.55}, mwtchVec3{-spanX + 0.52, deckY + 0.38, -spanZ + 0.55}, 0.30, 0.30, 12, false, false)
	mwtchAddCylinder(m.iron, mwtchVec3{-spanX + 0.52, deckY + 0.64, -spanZ + 0.55}, mwtchVec3{-spanX + 0.52, deckY + 0.68, -spanZ + 0.55}, 0.30, 0.30, 12, false, false)

	// 7. Hanging rope ladder descending from front deck cutout to ground.
	ladZ := spanZ + 0.16
	ladHalfW := 0.26
	const rungs = 12
	for _, sx := range []float64{-ladHalfW, ladHalfW} {
		prev := mwtchVec3{sx, deckY + 0.04, ladZ}
		for r := 1; r <= rungs; r++ {
			t := float64(r) / float64(rungs)
			y := deckY*(1.0-t) + 0.12*t
			bow := math.Sin(t*math.Pi) * 0.10
			cur := mwtchVec3{sx, y, ladZ + bow}
			mwtchAddCylinder(m.rubber, prev, cur, 0.018, 0.018, 6, true, true)
			prev = cur
		}
	}
	for r := 1; r < rungs; r++ {
		t := float64(r) / float64(rungs)
		y := deckY*(1.0-t) + 0.12*t
		bow := math.Sin(t*math.Pi) * 0.10
		tilt := (rng.Float64() - 0.5) * 0.03
		a := mwtchVec3{-ladHalfW - 0.04, y - tilt, ladZ + bow}
		b := mwtchVec3{ladHalfW + 0.04, y + tilt, ladZ + bow}
		mwtchAddOrientedBox(m.planks, a, b, 0.065, 0.042)
	}
}

// ---------------------------------------------------------------------------
// Reusable architectural helpers
// ---------------------------------------------------------------------------

// mwtchAddStairFlight builds a wooden stair flight with twin stringers, treads,
// and an outer handrail between start and end.
func mwtchAddStairFlight(timber, planks *mwtchSubmesh, start, end mwtchVec3, width float64, steps int, railPositiveZ bool) {
	if steps < 2 {
		steps = 2
	}
	dx := end.x - start.x
	dz := end.z - start.z
	horizLen := math.Hypot(dx, dz)
	if horizLen < 1e-4 {
		return
	}
	// Right-hand perpendicular vector in XZ plane.
	px := -dz / horizLen
	pz := dx / horizLen
	if (railPositiveZ && pz < 0) || (!railPositiveZ && pz > 0) {
		px, pz = -px, -pz
	}

	halfW := width * 0.5
	// Twin angled stringer beams.
	for _, s := range []float64{-1, 1} {
		a := mwtchVec3{start.x + px*halfW*s, start.y - 0.06, start.z + pz*halfW*s}
		b := mwtchVec3{end.x + px*halfW*s, end.y - 0.06, end.z + pz*halfW*s}
		mwtchAddOrientedBox(timber, a, b, 0.08, 0.16)
	}

	// Individual horizontal wooden treads.
	treadDepth := (horizLen / float64(steps)) * 1.15
	for i := 0; i < steps; i++ {
		t := (float64(i) + 0.5) / float64(steps)
		cx := start.x + dx*t
		cy := start.y + (end.y-start.y)*t
		cz := start.z + dz*t
		a := mwtchVec3{cx - px*halfW, cy, cz - pz*halfW}
		b := mwtchVec3{cx + px*halfW, cy, cz + pz*halfW}
		mwtchAddOrientedBox(planks, a, b, treadDepth, 0.045)
	}

	// Outer handrail & balusters.
	railH := 0.92
	r0 := mwtchVec3{start.x + px*halfW, start.y + railH, start.z + pz*halfW}
	r1 := mwtchVec3{end.x + px*halfW, end.y + railH, end.z + pz*halfW}
	mwtchAddOrientedBox(timber, r0, r1, 0.06, 0.06)
	for i := 0; i <= 4; i++ {
		t := float64(i) / 4.0
		bx := start.x + dx*t + px*halfW
		by := start.y + (end.y-start.y)*t
		bz := start.z + dz*t + pz*halfW
		mwtchAddBox(timber, bx, by+railH*0.5, bz, 0.055, railH, 0.055)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (valid unit normals, box/cylindrical UVs, outward winding)
// ---------------------------------------------------------------------------

func mwtchAppendQuad(sm *mwtchSubmesh, p0, p1, p2, p3 mwtchVec3, n mwtchVec3, u0, v0, u1, v1 float32) {
	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	sm.normals = append(sm.normals, nv, nv, nv, nv)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mwtchAddBox(sm *mwtchSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mwtchAddRotatedBox(sm, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mwtchAddRotatedBox(sm *mwtchSubmesh, cx, cy, cz, sx, sy, sz, yaw, pitch, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ux, uy, uz := mwtchBasisFromEuler(yaw, pitch, roll)
	c := mwtchVec3{cx, cy, cz}
	pt := func(lx, ly, lz float64) mwtchVec3 {
		return mwtchAdd(c, mwtchAdd(mwtchAdd(mwtchScale(ux, lx), mwtchScale(uy, ly)), mwtchScale(uz, lz)))
	}

	uX := float32(sx)
	uY := float32(sy)
	uZ := float32(sz)

	// +Z face
	mwtchAppendQuad(sm, pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), uz, 0, 0, uX, uY)
	// -Z face
	mwtchAppendQuad(sm, pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mwtchScale(uz, -1), 0, 0, uX, uY)
	// +X face
	mwtchAppendQuad(sm, pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ux, 0, 0, uZ, uY)
	// -X face
	mwtchAppendQuad(sm, pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mwtchScale(ux, -1), 0, 0, uZ, uY)
	// +Y face
	mwtchAppendQuad(sm, pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), uy, 0, 0, uX, uZ)
	// -Y face
	mwtchAppendQuad(sm, pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mwtchScale(uy, -1), 0, 0, uX, uZ)
}

func mwtchAddOrientedBox(sm *mwtchSubmesh, a, b mwtchVec3, width, thick float64) {
	d := mwtchSub(b, a)
	length := mwtchLen(d)
	if length < 1e-6 {
		return
	}
	dir := mwtchScale(d, 1.0/length)
	up := mwtchVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.96 {
		up = mwtchVec3{1, 0, 0}
	}
	right := mwtchNormalizeVec(mwtchCross(up, dir))
	orthoUp := mwtchNormalizeVec(mwtchCross(dir, right))

	mid := mwtchScale(mwtchAdd(a, b), 0.5)
	hl, hw, ht := length*0.5, width*0.5, thick*0.5
	pt := func(ll, lw, lt float64) mwtchVec3 {
		return mwtchAdd(mid, mwtchAdd(mwtchAdd(mwtchScale(dir, ll), mwtchScale(right, lw)), mwtchScale(orthoUp, lt)))
	}

	uL, uW, uT := float32(length), float32(width), float32(thick)
	mwtchAppendQuad(sm, pt(-hl, -hw, ht), pt(hl, -hw, ht), pt(hl, hw, ht), pt(-hl, hw, ht), orthoUp, 0, 0, uL, uW)
	mwtchAppendQuad(sm, pt(hl, -hw, -ht), pt(-hl, -hw, -ht), pt(-hl, hw, -ht), pt(hl, hw, -ht), mwtchScale(orthoUp, -1), 0, 0, uL, uW)
	mwtchAppendQuad(sm, pt(-hl, hw, -ht), pt(-hl, hw, ht), pt(hl, hw, ht), pt(hl, hw, -ht), right, 0, 0, uT, uL)
	mwtchAppendQuad(sm, pt(hl, -hw, -ht), pt(hl, -hw, ht), pt(-hl, -hw, ht), pt(-hl, -hw, -ht), mwtchScale(right, -1), 0, 0, uT, uL)
	mwtchAppendQuad(sm, pt(hl, -hw, -ht), pt(hl, hw, -ht), pt(hl, hw, ht), pt(hl, -hw, ht), dir, 0, 0, uW, uT)
	mwtchAppendQuad(sm, pt(-hl, hw, -ht), pt(-hl, -hw, -ht), pt(-hl, -hw, ht), pt(-hl, hw, ht), mwtchScale(dir, -1), 0, 0, uW, uT)
}

func mwtchAddCylinder(sm *mwtchSubmesh, a, b mwtchVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 6
	}
	d := mwtchSub(b, a)
	length := mwtchLen(d)
	if length < 1e-6 {
		return
	}
	dir := mwtchScale(d, 1.0/length)
	ref := mwtchVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.96 {
		ref = mwtchVec3{1, 0, 0}
	}
	u := mwtchNormalizeVec(mwtchCross(ref, dir))
	v := mwtchNormalizeVec(mwtchCross(dir, u))

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ang0 := t0 * 2.0 * math.Pi
		ang1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		rad0 := mwtchAdd(mwtchScale(u, c0), mwtchScale(v, s0))
		rad1 := mwtchAdd(mwtchScale(u, c1), mwtchScale(v, s1))
		p00 := mwtchAdd(a, mwtchScale(rad0, r0))
		p10 := mwtchAdd(a, mwtchScale(rad1, r0))
		p11 := mwtchAdd(b, mwtchScale(rad1, r1))
		p01 := mwtchAdd(b, mwtchScale(rad0, r1))

		n0 := mwtchNormalizeVec(mwtchAdd(rad0, mwtchScale(dir, slope)))
		n1 := mwtchNormalizeVec(mwtchAdd(rad1, mwtchScale(dir, slope)))

		base := uint32(len(sm.positions))
		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(p00.x), Y: float32(p00.y), Z: float32(p00.z)},
			math3d.Vec3{X: float32(p10.x), Y: float32(p10.y), Z: float32(p10.z)},
			math3d.Vec3{X: float32(p11.x), Y: float32(p11.y), Z: float32(p11.z)},
			math3d.Vec3{X: float32(p01.x), Y: float32(p01.y), Z: float32(p01.z)},
		)
		sm.normals = append(sm.normals,
			math3d.Vec3{X: float32(n0.x), Y: float32(n0.y), Z: float32(n0.z)},
			math3d.Vec3{X: float32(n1.x), Y: float32(n1.y), Z: float32(n1.z)},
			math3d.Vec3{X: float32(n1.x), Y: float32(n1.y), Z: float32(n1.z)},
			math3d.Vec3{X: float32(n0.x), Y: float32(n0.y), Z: float32(n0.z)},
		)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(t0), Y: 0},
			math3d.Vec2{X: float32(t1), Y: 0},
			math3d.Vec2{X: float32(t1), Y: float32(length)},
			math3d.Vec2{X: float32(t0), Y: float32(length)},
		)
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}

	if cap0 && r0 > 1e-5 {
		n := mwtchScale(dir, -1)
		centerIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)})
		sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			p := mwtchAdd(a, mwtchScale(mwtchAdd(mwtchScale(u, c), mwtchScale(v, s)), r0))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			i0 := centerIdx + 1 + uint32(i)
			i1 := centerIdx + 1 + uint32((i+1)%segs)
			sm.indices = append(sm.indices, centerIdx, i1, i0)
		}
	}

	if cap1 && r1 > 1e-5 {
		n := dir
		centerIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)})
		sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			p := mwtchAdd(b, mwtchScale(mwtchAdd(mwtchScale(u, c), mwtchScale(v, s)), r1))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			i0 := centerIdx + 1 + uint32(i)
			i1 := centerIdx + 1 + uint32((i+1)%segs)
			sm.indices = append(sm.indices, centerIdx, i0, i1)
		}
	}
}

// mwtchAddTorus appends a procedural torus (axis: 0=X, 1=Y, 2=Z).
func mwtchAddTorus(sm *mwtchSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs, axis int) {
	if majorSegs < 6 {
		majorSegs = 12
	}
	if minorSegs < 5 {
		minorSegs = 8
	}
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		phi := u * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			theta := v * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			r := majorR + minorR*ct
			lx := r * cp
			ly := minorR * st
			lz := r * sp
			nx, ny, nz := ct*cp, st, ct*sp

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // torus axis along X
				px, py, pz = ly, lx, lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // torus axis along Z
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			default: // torus axis along Y (flat tire)
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			rnx, rny, rnz = mwtchNormalize3(rnx, rny, rnz)
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(cx + px), Y: float32(cy + py), Z: float32(cz + pz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(rnx), Y: float32(rny), Z: float32(rnz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, c, b, a, d, c)
		}
	}
}

// mwtchAddCorrugatedPanel builds a ribbed sinusoidal corrugated metal sheet.
func mwtchAddCorrugatedPanel(sm *mwtchSubmesh, cx, cy, cz, w, h, thick, waveAmp float64, waves int, yaw, pitch float64) {
	if waves < 2 {
		waves = 4
	}
	steps := waves * 4
	ux, uy, uz := mwtchBasisFromEuler(yaw, pitch, 0)
	c := mwtchVec3{cx, cy, cz}
	pt := func(lx, ly, lz float64) mwtchVec3 {
		return mwtchAdd(c, mwtchAdd(mwtchAdd(mwtchScale(ux, lx), mwtchScale(uy, ly)), mwtchScale(uz, lz)))
	}

	halfW := w * 0.5
	halfH := h * 0.5
	halfT := thick * 0.5

	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		x0 := -halfW + t0*w
		x1 := -halfW + t1*w
		z0 := math.Sin(t0*float64(waves)*2.0*math.Pi) * waveAmp
		z1 := math.Sin(t1*float64(waves)*2.0*math.Pi) * waveAmp

		// Front corrugated face.
		f0 := pt(x0, -halfH, z0+halfT)
		f1 := pt(x1, -halfH, z1+halfT)
		f2 := pt(x1, halfH, z1+halfT)
		f3 := pt(x0, halfH, z0+halfT)
		fnx, fny, fnz := mwtchTriNormal(f0, f1, f2)
		mwtchAppendQuad(sm, f0, f1, f2, f3, mwtchVec3{fnx, fny, fnz}, float32(t0*w), 0, float32(t1*w), float32(h))

		// Back corrugated face.
		b0 := pt(x1, -halfH, z1-halfT)
		b1 := pt(x0, -halfH, z0-halfT)
		b2 := pt(x0, halfH, z0-halfT)
		b3 := pt(x1, halfH, z1-halfT)
		bnx, bny, bnz := mwtchTriNormal(b0, b1, b2)
		mwtchAppendQuad(sm, b0, b1, b2, b3, mwtchVec3{bnx, bny, bnz}, float32(t1*w), 0, float32(t0*w), float32(h))
	}
}

// mwtchAddHippedRoof builds a 4-sided hipped roof frustum with exact outward face normals.
func mwtchAddHippedRoof(sm *mwtchSubmesh, cx, baseY, cz, baseW, baseD, ridgeW, ridgeD, height float64) {
	bw, bd := baseW*0.5, baseD*0.5
	rw, rd := ridgeW*0.5, ridgeD*0.5
	topY := baseY + height

	b0 := mwtchVec3{cx - bw, baseY, cz + bd}
	b1 := mwtchVec3{cx + bw, baseY, cz + bd}
	b2 := mwtchVec3{cx + bw, baseY, cz - bd}
	b3 := mwtchVec3{cx - bw, baseY, cz - bd}

	t0 := mwtchVec3{cx - rw, topY, cz + rd}
	t1 := mwtchVec3{cx + rw, topY, cz + rd}
	t2 := mwtchVec3{cx + rw, topY, cz - rd}
	t3 := mwtchVec3{cx - rw, topY, cz - rd}

	addSlope := func(p0, p1, p2, p3 mwtchVec3, uSpan float64) {
		nx, ny, nz := mwtchTriNormal(p0, p1, p2)
		mwtchAppendQuad(sm, p0, p1, p2, p3, mwtchVec3{nx, ny, nz}, 0, 0, float32(uSpan), float32(height))
	}

	addSlope(b0, b1, t1, t0, baseW)
	addSlope(b1, b2, t2, t1, baseD)
	addSlope(b2, b3, t3, t2, baseW)
	addSlope(b3, b0, t0, t3, baseD)
	// Ridge cap & underside soffit.
	mwtchAppendQuad(sm, t0, t1, t2, t3, mwtchVec3{0, 1, 0}, 0, 0, float32(ridgeW), float32(ridgeD))
	mwtchAppendQuad(sm, b3, b2, b1, b0, mwtchVec3{0, -1, 0}, 0, 0, float32(baseW), float32(baseD))
}

// ---------------------------------------------------------------------------
// Math, color, deterministic PRNG & atomic IO helpers
// ---------------------------------------------------------------------------

func mwtchBasisFromEuler(yaw, pitch, roll float64) (mwtchVec3, mwtchVec3, mwtchVec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	// R = Ry(yaw) * Rx(pitch) * Rz(roll)
	ux := mwtchVec3{
		x: cy*cr + sy*sp*sr,
		y: cp * sr,
		z: -sy*cr + cy*sp*sr,
	}
	uy := mwtchVec3{
		x: -cy*sr + sy*sp*cr,
		y: cp * cr,
		z: sy*sr + cy*sp*cr,
	}
	uz := mwtchVec3{
		x: sy * cp,
		y: -sp,
		z: cy * cp,
	}
	return mwtchNormalizeVec(ux), mwtchNormalizeVec(uy), mwtchNormalizeVec(uz)
}

func mwtchAdd(a, b mwtchVec3) mwtchVec3           { return mwtchVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mwtchSub(a, b mwtchVec3) mwtchVec3           { return mwtchVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mwtchScale(a mwtchVec3, s float64) mwtchVec3 { return mwtchVec3{a.x * s, a.y * s, a.z * s} }
func mwtchLen(a mwtchVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mwtchCross(a, b mwtchVec3) mwtchVec3 {
	return mwtchVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwtchNormalizeVec(v mwtchVec3) mwtchVec3 {
	nx, ny, nz := mwtchNormalize3(v.x, v.y, v.z)
	return mwtchVec3{nx, ny, nz}
}

func mwtchNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwtchTriNormal(a, b, c mwtchVec3) (float64, float64, float64) {
	u := mwtchSub(b, a)
	v := mwtchSub(c, a)
	return mwtchNormalize3(
		u.y*v.z-u.z*v.y,
		u.z*v.x-u.x*v.z,
		u.x*v.y-u.y*v.x,
	)
}

func mwtchHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mwtchSRGBToLinear(float64(r) / 255.0),
		mwtchSRGBToLinear(float64(g) / 255.0),
		mwtchSRGBToLinear(float64(b) / 255.0),
	}
}

func mwtchSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mwtchVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mwtchIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwtchCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

type mwtchRNG struct {
	state uint64
}

func mwtchNewRNG(seed int64) *mwtchRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mwtchRNG{state: s}
}

func (r *mwtchRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mwtchRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mwtchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwatchtower-*.tmp")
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
