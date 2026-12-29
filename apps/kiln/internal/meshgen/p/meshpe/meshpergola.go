package meshpe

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
	mprglDefaultStyle  = "garden"
	mprglDefaultWidth  = 3.8
	mprglDefaultDepth  = 3.2
	mprglDefaultHeight = 2.8
	mprglDefaultVines  = true
	mprglDefaultLights = true
	mprglDefaultSeed   = int64(1)
)

var MeshpergolaCommand = &clikit.Command{
	Name:    "meshpergola",
	Summary: "Generate procedural garden pergola and trellis arbor GLBs (garden, wisteria, modern)",
	Define:  mprglDefine,
}

type mprglOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Vines  bool
	Lights bool
	Seed   int64
}

type mprglReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Vines     bool       `json:"vines"`
	Lights    bool       `json:"lights"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprglResult struct {
	clikit.Result
	mprglReport
}

func mprglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		vines   bool
		lights  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprglDefaultStyle, "pergola `style`: garden, wisteria, or modern")
	fs.Float64Var(&width, "width", mprglDefaultWidth, "pergola span `width` along X in meters (1.5..12.0)")
	fs.Float64Var(&depth, "depth", mprglDefaultDepth, "pergola span `depth` along Z in meters (1.5..12.0)")
	fs.Float64Var(&height, "height", mprglDefaultHeight, "pergola beam `height` in meters (2.0..6.0)")
	fs.BoolVar(&vines, "vines", mprglDefaultVines, "include draped vines, wisteria blossoms, or planter foliage")
	fs.BoolVar(&lights, "lit", mprglDefaultLights, "include hanging bistro string bulbs, lanterns, or recessed LED strip")
	fs.Int64Var(&seed, "seed", mprglDefaultSeed, "deterministic PRNG `seed` for foliage, blossom clusters, and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pergola takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pergola needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "garden", "wisteria", "modern":
		default:
			return clikit.Usagef("-style must be garden, wisteria, or modern, got %q", style)
		}

		if !mprglIsFinite(width) || width < 1.5 || width > 12.0 {
			return clikit.Usagef("-width must be finite and in [1.5, 12.0], got %v", width)
		}
		if !mprglIsFinite(depth) || depth < 1.5 || depth > 12.0 {
			return clikit.Usagef("-depth must be finite and in [1.5, 12.0], got %v", depth)
		}
		if !mprglIsFinite(height) || height < 2.0 || height > 6.0 {
			return clikit.Usagef("-height must be finite and in [2.0, 6.0], got %v", height)
		}

		opts := mprglOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Vines:  vines,
			Lights: lights,
			Seed:   seed,
		}

		rep, err := mprglWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprglResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpergola"},
			mprglReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, vines=%t, lights=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vines, rep.Lights, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mprglNormalizeOptions(opts mprglOptions) (mprglOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mprglDefaultStyle
	}
	switch opts.Style {
	case "garden", "wisteria", "modern":
	default:
		return mprglOptions{}, fmt.Errorf("gen mesh pergola: unsupported style %q", opts.Style)
	}
	if opts.Width == 0 {
		opts.Width = mprglDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = mprglDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = mprglDefaultHeight
	}
	if !mprglIsFinite(opts.Width) || opts.Width < 1.5 || opts.Width > 12.0 {
		return mprglOptions{}, fmt.Errorf("gen mesh pergola: width must be in [1.5, 12.0], got %v", opts.Width)
	}
	if !mprglIsFinite(opts.Depth) || opts.Depth < 1.5 || opts.Depth > 12.0 {
		return mprglOptions{}, fmt.Errorf("gen mesh pergola: depth must be in [1.5, 12.0], got %v", opts.Depth)
	}
	if !mprglIsFinite(opts.Height) || opts.Height < 2.0 || opts.Height > 6.0 {
		return mprglOptions{}, fmt.Errorf("gen mesh pergola: height must be in [2.0, 6.0], got %v", opts.Height)
	}
	return opts, nil
}

type mprglVec3 struct {
	x, y, z float64
}

type mprglSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mprglNewSubmesh(mat scenemodel.Material) *mprglSubmesh {
	return &mprglSubmesh{material: mat}
}

type mprglMaterials struct {
	timber      *mprglSubmesh
	stone       *mprglSubmesh
	metal       *mprglSubmesh
	accent      *mprglSubmesh
	vineWood    *mprglSubmesh
	foliage     *mprglSubmesh
	blossom     *mprglSubmesh
	blossomDeep *mprglSubmesh
	emissive    *mprglSubmesh
}

func (m mprglMaterials) list() []*mprglSubmesh {
	return []*mprglSubmesh{
		m.timber,
		m.stone,
		m.metal,
		m.accent,
		m.vineWood,
		m.foliage,
		m.blossom,
		m.blossomDeep,
		m.emissive,
	}
}

func mprglNewMaterials(style string) mprglMaterials {
	var (
		timberRGB   [3]float64
		timberRough float32
		stoneRGB    [3]float64
		stoneRough  float32
		metalRGB    [3]float64
		metalRough  float32
		metalVal    float32
		accentRGB   [3]float64
		accentRough float32
		accentMetal float32
		foliageRGB  [3]float64
		blossomRGB  [3]float64
		deepRGB     [3]float64
		emissiveRGB [3]float64
		emissivePow float32
	)

	switch style {
	case "wisteria":
		// Traditional Japanese dark lacquered cedar, granite, bronze, violet-lavender wisteria.
		timberRGB, timberRough = mprglHexLinear(0x3B, 0x26, 0x1C), 0.56
		stoneRGB, stoneRough = mprglHexLinear(0x8C, 0x8B, 0x86), 0.86
		metalRGB, metalRough, metalVal = mprglHexLinear(0x36, 0x2F, 0x26), 0.42, 0.78
		accentRGB, accentRough, accentMetal = mprglHexLinear(0x63, 0x61, 0x5B), 0.90, 0.0
		foliageRGB = mprglHexLinear(0x39, 0x6A, 0x31)
		blossomRGB = mprglHexLinear(0xB8, 0x94, 0xE8)
		deepRGB = mprglHexLinear(0x78, 0x4E, 0xB8)
		emissiveRGB, emissivePow = mprglHexLinear(0xFF, 0xD2, 0x88), 2.8
	case "modern":
		// Architectural matte-black aluminum, warm teak privacy slats, concrete slab, recessed warm LEDs.
		timberRGB, timberRough = mprglHexLinear(0x8C, 0x5B, 0x36), 0.62
		stoneRGB, stoneRough = mprglHexLinear(0xA8, 0xA6, 0xA1), 0.82
		metalRGB, metalRough, metalVal = mprglHexLinear(0x1E, 0x20, 0x24), 0.38, 0.82
		accentRGB, accentRough, accentMetal = mprglHexLinear(0x2E, 0x32, 0x38), 0.44, 0.74
		foliageRGB = mprglHexLinear(0x3C, 0x6E, 0x3A)
		blossomRGB = mprglHexLinear(0x6A, 0x94, 0x55)
		deepRGB = mprglHexLinear(0x2F, 0x52, 0x2D)
		emissiveRGB, emissivePow = mprglHexLinear(0xFF, 0xE6, 0xB5), 3.0
	default: // garden (Mediterranean cedar & carved limestone)
		timberRGB, timberRough = mprglHexLinear(0x96, 0x5B, 0x33), 0.70
		stoneRGB, stoneRough = mprglHexLinear(0xD4, 0xC6, 0xAE), 0.84
		metalRGB, metalRough, metalVal = mprglHexLinear(0x25, 0x26, 0x28), 0.48, 0.84
		accentRGB, accentRough, accentMetal = mprglHexLinear(0xB7, 0x8D, 0x6B), 0.86, 0.0
		foliageRGB = mprglHexLinear(0x32, 0x68, 0x2D)
		blossomRGB = mprglHexLinear(0xD6, 0x49, 0x6C)
		deepRGB = mprglHexLinear(0x24, 0x4C, 0x22)
		emissiveRGB, emissivePow = mprglHexLinear(0xFF, 0xDC, 0x96), 3.2
	}

	vineWoodRGB := mprglHexLinear(0x4E, 0x38, 0x26)

	return mprglMaterials{
		timber: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_timber",
			BaseColor: mprglVec4Color(timberRGB),
			Roughness: timberRough,
			Metallic:  0.0,
		}),
		stone: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_stone",
			BaseColor: mprglVec4Color(stoneRGB),
			Roughness: stoneRough,
			Metallic:  0.0,
		}),
		metal: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_metal",
			BaseColor: mprglVec4Color(metalRGB),
			Roughness: metalRough,
			Metallic:  metalVal,
		}),
		accent: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_accent",
			BaseColor: mprglVec4Color(accentRGB),
			Roughness: accentRough,
			Metallic:  accentMetal,
		}),
		vineWood: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_vine_wood",
			BaseColor: mprglVec4Color(vineWoodRGB),
			Roughness: 0.88,
			Metallic:  0.0,
		}),
		foliage: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_foliage",
			BaseColor: mprglVec4Color(foliageRGB),
			Roughness: 0.72,
			Metallic:  0.0,
		}),
		blossom: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_blossom",
			BaseColor: mprglVec4Color(blossomRGB),
			Roughness: 0.64,
			Metallic:  0.0,
		}),
		blossomDeep: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_blossom_deep",
			BaseColor: mprglVec4Color(deepRGB),
			Roughness: 0.68,
			Metallic:  0.0,
		}),
		emissive: mprglNewSubmesh(scenemodel.Material{
			Name:      "pergola_emissive",
			BaseColor: mprglVec4Color(emissiveRGB),
			Roughness: 0.16,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(emissiveRGB[0]) * emissivePow,
				Y: float32(emissiveRGB[1]) * emissivePow,
				Z: float32(emissiveRGB[2]) * emissivePow,
			},
		}),
	}
}

func mprglBuild(opts mprglOptions) (*scenemodel.Built, mprglReport, error) {
	cfg, err := mprglNormalizeOptions(opts)
	if err != nil {
		return nil, mprglReport{}, err
	}

	rng := mprglNewRNG(cfg.Seed)
	mats := mprglNewMaterials(cfg.Style)

	switch cfg.Style {
	case "garden":
		mprglBuildGarden(cfg, rng, mats)
	case "wisteria":
		mprglBuildWisteria(cfg, rng, mats)
	case "modern":
		mprglBuildModern(cfg, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for i := range sm.positions {
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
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
		return nil, mprglReport{}, fmt.Errorf("gen mesh pergola: style %q produced no geometry", cfg.Style)
	}

	nodeName := "pergola_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mprglReport{}, fmt.Errorf("gen mesh pergola: build scene graph: %w", err)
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

	rep := mprglReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Vines:     cfg.Vines,
		Lights:    cfg.Lights,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprglCleanVec3(bMin),
		BoundsMax: mprglCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprglWriteGLB(outPath string, opts mprglOptions) (mprglReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprglReport{}, errors.New("gen mesh pergola: output path is required")
	}

	built, rep, err := mprglBuild(opts)
	if err != nil {
		return mprglReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprglReport{}, fmt.Errorf("gen mesh pergola: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprglReport{}, fmt.Errorf("gen mesh pergola: mkdir: %w", err)
	}
	if err := mprglWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprglReport{}, fmt.Errorf("gen mesh pergola: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Mediterranean Vine-Draped Garden Pergola
// ---------------------------------------------------------------------------

func mprglBuildGarden(cfg mprglOptions, rng *mprglRNG, m mprglMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Stone patio base with stepped curb and flagstone paver grid.
	patioH := 0.11
	patioW := w + 0.72
	patioD := d + 0.72
	mprglAddBox(m.stone, 0, patioH*0.5, 0, patioW, patioH, patioD)
	// Chamfered perimeter stone coping blocks.
	copingH := 0.035
	copingW := 0.16
	mprglAddBox(m.stone, 0, patioH+copingH*0.5, -patioD*0.5+copingW*0.5, patioW+0.04, copingH, copingW)
	mprglAddBox(m.stone, 0, patioH+copingH*0.5, patioD*0.5-copingW*0.5, patioW+0.04, copingH, copingW)
	mprglAddBox(m.stone, -patioW*0.5+copingW*0.5, patioH+copingH*0.5, 0, copingW, copingH, patioD-copingW*2+0.02)
	mprglAddBox(m.stone, patioW*0.5-copingW*0.5, patioH+copingH*0.5, 0, copingW, copingH, patioD-copingW*2+0.02)

	// Terracotta-toned flagstone pavers inset on top of the patio slab.
	innerW := patioW - copingW*2 - 0.08
	innerD := patioD - copingW*2 - 0.08
	cols := mprglMaxInt(3, int(math.Round(innerW/0.62)))
	rows := mprglMaxInt(3, int(math.Round(innerD/0.62)))
	tileW := innerW / float64(cols)
	tileD := innerD / float64(rows)
	gap := 0.025
	for ix := 0; ix < cols; ix++ {
		for iz := 0; iz < rows; iz++ {
			cx := -innerW*0.5 + (float64(ix)+0.5)*tileW
			cz := -innerD*0.5 + (float64(iz)+0.5)*tileD
			jitterH := 0.022 + (rng.Float64()-0.5)*0.005
			mprglAddBox(m.accent, cx, patioH+jitterH*0.5, cz, tileW-gap, jitterH, tileD-gap)
		}
	}

	// 2. Four chamfered stone column plinths & heavy cedar corner posts.
	plinthBaseY := patioH + 0.02
	plinthH := math.Min(0.68, h*0.24)
	postSize := 0.18
	beamY := h - 0.14
	corners := [4][2]float64{
		{-halfW, -halfD},
		{halfW, -halfD},
		{halfW, halfD},
		{-halfW, halfD},
	}

	for _, c := range corners {
		px, pz := c[0], c[1]
		// Stepped square plinth base.
		mprglAddBox(m.stone, px, plinthBaseY+0.06, pz, 0.48, 0.12, 0.48)
		// Chamfered limestone pedestal shaft (octagonal-chamfered square).
		mprglAddChamferedPillar(m.stone, px, plinthBaseY+0.12, pz, 0.38, plinthH-0.20, 0.055)
		// Overhanging limestone plinth cap molding.
		mprglAddBox(m.stone, px, plinthBaseY+plinthH-0.04, pz, 0.46, 0.08, 0.46)
		mprglAddBox(m.accent, px, plinthBaseY+plinthH+0.015, pz, 0.34, 0.03, 0.34)

		// Wrought-iron post anchor shoe.
		postStartY := plinthBaseY + plinthH + 0.03
		mprglAddBox(m.metal, px, postStartY+0.045, pz, postSize+0.035, 0.09, postSize+0.035)

		// Heavy cedar timber post.
		postTopY := beamY + 0.12
		postLen := postTopY - postStartY
		mprglAddBox(m.timber, px, postStartY+postLen*0.5, pz, postSize, postLen, postSize)

		// Decorative wrought-iron top collar strap & bolt heads.
		mprglAddBox(m.metal, px, beamY-0.02, pz, postSize+0.03, 0.07, postSize+0.03)
	}

	// 3. Curved timber knee braces at every corner post (8 braces total).
	braceSpan := math.Min(0.56, math.Min(w, d)*0.18)
	braceDrop := math.Min(0.58, (beamY-(plinthBaseY+plinthH))*0.32)
	for _, c := range corners {
		px, pz := c[0], c[1]
		sx := 1.0
		if px > 0 {
			sx = -1.0
		}
		sz := 1.0
		if pz > 0 {
			sz = -1.0
		}
		mprglAddCurvedKneeBrace(m.timber, m.metal, px, beamY-0.06, pz, sx, 0, braceSpan, braceDrop, 0.085)
		mprglAddCurvedKneeBrace(m.timber, m.metal, px, beamY-0.06, pz, 0, sz, braceSpan, braceDrop, 0.085)
	}

	// 4. Double carrier girder beams along Z with decorative overhanging scrolled tails.
	overhangZ := 0.44
	girderH := 0.20
	girderT := 0.065
	girderOffset := postSize*0.5 + girderT*0.5 - 0.008
	for _, sx := range []float64{-halfW, halfW} {
		for _, side := range []float64{-1, 1} {
			gx := sx + side*girderOffset
			mprglAddNotchedBeamZ(m.timber, gx, beamY, d+overhangZ*2, girderT, girderH, 0.18)
		}
	}

	// 5. Cross-rafters running along X with notched overhanging ends.
	overhangX := 0.46
	rafterY := beamY + girderH*0.5 + 0.075
	rafterH := 0.15
	rafterT := 0.055
	rafterCount := mprglMaxInt(5, int(math.Round(d/0.48))+1)
	rafterSpanZ := d + overhangZ*0.65
	for i := 0; i < rafterCount; i++ {
		t := float64(i) / float64(rafterCount-1)
		rz := -rafterSpanZ*0.5 + t*rafterSpanZ
		mprglAddNotchedBeamX(m.timber, rz, rafterY, w+overhangX*2, rafterH, rafterT, 0.16)
	}

	// 6. Slatted purlin battens running along Z atop the rafters.
	purlinY := rafterY + rafterH*0.5 + 0.025
	purlinCount := mprglMaxInt(7, int(math.Round(w/0.34))+1)
	purlinSpanX := w + overhangX*0.7
	for i := 0; i < purlinCount; i++ {
		t := float64(i) / float64(purlinCount-1)
		px := -purlinSpanX*0.5 + t*purlinSpanX
		mprglAddBox(m.timber, px, purlinY, 0, 0.042, 0.048, d+overhangZ*1.4)
	}

	// 7. Draped leafy vine tendrils & bougainvillea accents (if enabled).
	if cfg.Vines {
		// Helical woody vines climbing two diagonal corner posts.
		for idx, c := range [][2]float64{{-halfW, -halfD}, {halfW, halfD}} {
			px, pz := c[0], c[1]
			startY := plinthBaseY + plinthH + 0.05
			endY := rafterY + 0.08
			pts := make([]mprglVec3, 18)
			phase := float64(idx)*math.Pi + rng.Float64()*0.8
			for k := range pts {
				u := float64(k) / float64(len(pts)-1)
				ang := phase + u*math.Pi*4.2
				rad := postSize*0.62 + 0.015*math.Sin(u*math.Pi*3)
				pts[k] = mprglVec3{
					x: px + math.Cos(ang)*rad,
					y: startY + u*(endY-startY),
					z: pz + math.Sin(ang)*rad,
				}
				if k > 2 && k%2 == 0 {
					mprglAddLeafCluster(m.foliage, m.blossom, rng, pts[k], 0.13+rng.Float64()*0.06, 0.28)
				}
			}
			mprglAddTubePath(m.vineWood, pts, 0.024, 0.014, 6)
		}

		// Overhead sprawling vine runners weaving across the purlins and eaves.
		runnerCount := mprglMaxInt(4, int(math.Round(w*1.15)))
		for i := 0; i < runnerCount; i++ {
			t := (float64(i) + 0.5) / float64(runnerCount)
			rx := -halfW*0.92 + t*w*0.92
			pts := make([]mprglVec3, 12)
			for k := range pts {
				u := float64(k) / float64(len(pts)-1)
				rz := -(halfD + 0.25) + u*(d+0.50)
				waveX := rx + math.Sin(u*math.Pi*2.4+float64(i)*1.3)*0.16
				waveY := purlinY + 0.04 + math.Cos(u*math.Pi*3.0+float64(i))*0.03
				pts[k] = mprglVec3{x: waveX, y: waveY, z: rz}
				if rng.Float64() < 0.78 {
					mprglAddLeafCluster(m.foliage, m.blossom, rng, pts[k], 0.15+rng.Float64()*0.09, 0.22)
				}
			}
			mprglAddTubePath(m.vineWood, pts, 0.018, 0.012, 5)
		}

		// Hanging vine tendrils draping below the front & back eaves.
		tendrilCount := mprglMaxInt(6, int(math.Round(w*2.2)))
		for _, ez := range []float64{-(halfD + 0.18), halfD + 0.18} {
			for i := 0; i < tendrilCount; i++ {
				tx := -halfW + (float64(i)+0.3+rng.Float64()*0.4)/float64(tendrilCount)*w
				dropLen := 0.32 + rng.Float64()*0.44
				pts := make([]mprglVec3, 6)
				sway := (rng.Float64() - 0.5) * 0.10
				for k := range pts {
					u := float64(k) / float64(len(pts)-1)
					pts[k] = mprglVec3{
						x: tx + math.Sin(u*math.Pi)*sway,
						y: rafterY - 0.04 - u*dropLen,
						z: ez + math.Cos(u*math.Pi*1.5)*0.03,
					}
					if k > 0 {
						scale := (0.11 - 0.03*u) + rng.Float64()*0.03
						mprglAddLeafCluster(m.foliage, m.blossom, rng, pts[k], scale, 0.18)
					}
				}
				mprglAddTubePath(m.vineWood, pts, 0.010, 0.005, 4)
			}
		}
	}

	// 8. Hanging warm-white bistro string lights (if enabled).
	if cfg.Lights {
		strandCount := mprglMaxInt(3, int(math.Round(d/1.05)))
		for s := 0; s < strandCount; s++ {
			t := (float64(s) + 0.5) / float64(strandCount)
			sz := -halfD*0.82 + t*d*0.82
			sag := 0.24 + 0.04*math.Sin(float64(s)*1.7)
			mprglAddBistroString(m.metal, m.emissive,
				mprglVec3{-halfW + 0.08, beamY - 0.02, sz},
				mprglVec3{halfW - 0.08, beamY - 0.02, sz},
				sag, mprglMaxInt(5, int(math.Round(w*1.6))))
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Japanese Wisteria Timber Trellis Arbor (Fujidana)
// ---------------------------------------------------------------------------

func mprglBuildWisteria(cfg mprglOptions, rng *mprglRNG, m mprglMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Stone curb enclosure, raked pebble bed, and flat stepping stones.
	bedH := 0.08
	padW := w + 0.85
	padD := d + 0.85
	mprglAddBox(m.accent, 0, bedH*0.5, 0, padW, bedH, padD)

	// Granite perimeter curb stones.
	curbW := 0.14
	curbH := 0.12
	mprglAddBox(m.stone, 0, curbH*0.5, -padD*0.5+curbW*0.5, padW+0.06, curbH, curbW)
	mprglAddBox(m.stone, 0, curbH*0.5, padD*0.5-curbW*0.5, padW+0.06, curbH, curbW)
	mprglAddBox(m.stone, -padW*0.5+curbW*0.5, curbH*0.5, 0, curbW, curbH, padD-curbW*2)
	mprglAddBox(m.stone, padW*0.5-curbW*0.5, curbH*0.5, 0, curbW, curbH, padD-curbW*2)

	// Flat stepping stones along the central Z path.
	stepCount := mprglMaxInt(4, int(math.Round(d/0.68)))
	for i := 0; i < stepCount; i++ {
		t := (float64(i) + 0.5) / float64(stepCount)
		sz := -halfD*0.88 + t*d*0.88
		sx := ((float64(i%2)*2 - 1) * 0.11) + (rng.Float64()-0.5)*0.05
		mprglAddCylinder(m.stone, sx, bedH, sz, 0.24+rng.Float64()*0.05, 0.22+rng.Float64()*0.05, 0.045, 8)
	}

	// 2. Dark lacquered cedar posts resting on granite soseki foundation stones.
	postXCoords := []float64{-halfW, halfW}
	if w >= 4.8 {
		postXCoords = []float64{-halfW, 0, halfW}
	}
	postRadius := 0.088
	beamY := h - 0.16
	for _, px := range postXCoords {
		for _, pz := range []float64{-halfD, halfD} {
			// Tapered granite foundation stone (soseki).
			mprglAddCylinder(m.stone, px, bedH, pz, 0.22, 0.17, 0.24, 8)
			// Dark bronze base collar.
			mprglAddCylinder(m.metal, px, bedH+0.24, pz, postRadius+0.014, postRadius+0.012, 0.07, 10)
			// Round dark-lacquered cedar column.
			postStartY := bedH + 0.28
			postH := (beamY + 0.08) - postStartY
			mprglAddCylinder(m.timber, px, postStartY, pz, postRadius, postRadius*0.95, postH, 12)
			// Upper bronze joinery collar.
			mprglAddCylinder(m.metal, px, beamY-0.06, pz, postRadius+0.012, postRadius+0.012, 0.05, 10)

			// Angled traditional knee struts (hozue).
			sx := 0.0
			if px < -0.1 {
				sx = 1.0
			} else if px > 0.1 {
				sx = -1.0
			}
			sz := 1.0
			if pz > 0 {
				sz = -1.0
			}
			if sx != 0 {
				mprglAddStrut(m.timber, mprglVec3{px, beamY - 0.52, pz}, mprglVec3{px + sx*0.50, beamY - 0.04, pz}, 0.065)
			}
			mprglAddStrut(m.timber, mprglVec3{px, beamY - 0.52, pz}, mprglVec3{px, beamY - 0.04, pz + sz*0.50}, 0.065)
		}
	}

	// 3. Traditional overhanging tie beams (hari) and crossbeams (keta).
	overhangX := 0.56
	overhangZ := 0.52
	beamH := 0.16
	beamT := 0.11
	// Main longitudinal beams along X at front and back.
	for _, pz := range []float64{-halfD, halfD} {
		mprglAddNotchedBeamX(m.timber, pz, beamY, w+overhangX*2, beamH, beamT, 0.20)
	}
	// Crossbeams along Z over each column line.
	ketaY := beamY + beamH*0.5 + 0.06
	for _, px := range postXCoords {
		mprglAddNotchedBeamZ(m.timber, px, ketaY, d+overhangZ*2, 0.095, 0.13, 0.18)
	}

	// 4. Overhead lattice roof grid (take-koushi).
	gridY := ketaY + 0.09
	gridSpanX := w + overhangX*1.65
	gridSpanZ := d + overhangZ*1.65
	poleCountX := mprglMaxInt(6, int(math.Round(gridSpanZ/0.38))+1)
	for i := 0; i < poleCountX; i++ {
		t := float64(i) / float64(poleCountX-1)
		gz := -gridSpanZ*0.5 + t*gridSpanZ
		mprglAddBox(m.timber, 0, gridY, gz, gridSpanX, 0.045, 0.048)
	}
	poleCountZ := mprglMaxInt(7, int(math.Round(gridSpanX/0.38))+1)
	for i := 0; i < poleCountZ; i++ {
		t := float64(i) / float64(poleCountZ-1)
		gx := -gridSpanX*0.5 + t*gridSpanX
		mprglAddBox(m.timber, gx, gridY+0.042, 0, 0.042, 0.040, gridSpanZ)
	}

	// 5. Gnarled wisteria trunks, overhead foliage canopy & cascading violet-lavender blossom clusters.
	if cfg.Vines {
		// Thick gnarled wisteria vine trunks wrapping two diagonal posts.
		for idx, c := range [][2]float64{{-halfW, -halfD}, {halfW, halfD}} {
			px, pz := c[0], c[1]
			pts := make([]mprglVec3, 20)
			phase := float64(idx) * 2.1
			for k := range pts {
				u := float64(k) / float64(len(pts)-1)
				ang := phase + u*math.Pi*3.6
				rad := postRadius + 0.036 + 0.015*math.Sin(u*math.Pi*4)
				pts[k] = mprglVec3{
					x: px + math.Cos(ang)*rad,
					y: bedH + 0.12 + u*(gridY-bedH),
					z: pz + math.Sin(ang)*rad,
				}
			}
			mprglAddTubePath(m.vineWood, pts, 0.042, 0.022, 6)
		}

		// Sprawling overhead wisteria branches & lush green leaf canopy.
		canopyClusters := mprglMaxInt(24, int(math.Round(w*d*2.4)))
		for i := 0; i < canopyClusters; i++ {
			cx := (rng.Float64() - 0.5) * (w + overhangX*1.1)
			cz := (rng.Float64() - 0.5) * (d + overhangZ*1.1)
			cy := gridY + 0.08 + rng.Float64()*0.10
			mprglAddLeafCluster(m.foliage, m.blossomDeep, rng, mprglVec3{cx, cy, cz}, 0.20+rng.Float64()*0.10, 0.12)
		}

		// Cascading pendulous violet-lavender wisteria blossom racemes hanging beneath the trellis.
		racemeCols := mprglMaxInt(5, int(math.Round(w*1.8)))
		racemeRows := mprglMaxInt(4, int(math.Round(d*1.6)))
		for ix := 0; ix < racemeCols; ix++ {
			for iz := 0; iz < racemeRows; iz++ {
				// Leave a slightly higher central arch opening while keeping lush cascading curtains.
				u := (float64(ix) + 0.25 + rng.Float64()*0.5) / float64(racemeCols)
				v := (float64(iz) + 0.25 + rng.Float64()*0.5) / float64(racemeRows)
				rx := -(halfW + overhangX*0.42) + u*(w+overhangX*0.84)
				rz := -(halfD + overhangZ*0.42) + v*(d+overhangZ*0.84)
				if rng.Float64() < 0.18 {
					continue
				}
				// Longer cascades near perimeter, slightly shorter in center walkway.
				edgeFactor := math.Max(math.Abs(rx)/(halfW+0.4), math.Abs(rz)/(halfD+0.4))
				length := 0.38 + edgeFactor*0.42 + rng.Float64()*0.26
				mprglAddWisteriaRaceme(m.vineWood, m.blossom, m.blossomDeep, rng, mprglVec3{rx, gridY - 0.02, rz}, length)
			}
		}
	}

	// 6. Hanging traditional Japanese park lanterns at the 4 corners (if enabled).
	if cfg.Lights {
		for _, sx := range []float64{-halfW - 0.22, halfW + 0.22} {
			for _, sz := range []float64{-halfD - 0.18, halfD + 0.18} {
				mprglAddJapaneseLantern(m.timber, m.metal, m.emissive, sx, beamY-0.06, sz)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Modern Matte-Black Aluminum Louvered Patio Pergola
// ---------------------------------------------------------------------------

func mprglBuildModern(cfg mprglOptions, rng *mprglRNG, m mprglMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Minimalist architectural concrete patio deck with shadow-gap perimeter reveal.
	deckH := 0.12
	deckW := w + 0.64
	deckD := d + 0.64
	mprglAddBox(m.accent, 0, deckH*0.25, 0, deckW-0.12, deckH*0.5, deckD-0.12)
	mprglAddBox(m.stone, 0, deckH*0.75, 0, deckW, deckH*0.5, deckD)

	// 2. Four matte-black extruded aluminum corner posts with concealed base plates.
	postSize := 0.15
	fasciaH := 0.24
	fasciaT := 0.14
	fasciaCenterY := h - fasciaH*0.5
	postH := fasciaCenterY - fasciaH*0.5 - deckH
	corners := [4][2]float64{
		{-halfW, -halfD},
		{halfW, -halfD},
		{halfW, halfD},
		{-halfW, halfD},
	}
	for _, c := range corners {
		px, pz := c[0], c[1]
		// Flush base anchor plate.
		mprglAddBox(m.accent, px, deckH+0.012, pz, postSize+0.08, 0.024, postSize+0.08)
		// Extruded aluminum column.
		mprglAddBox(m.metal, px, deckH+postH*0.5, pz, postSize, postH, postSize)
	}

	// 3. Deep rectangular extruded aluminum perimeter fascia & integrated gutter frame.
	mprglAddBox(m.metal, 0, fasciaCenterY, -halfD, w+postSize, fasciaH, fasciaT)
	mprglAddBox(m.metal, 0, fasciaCenterY, halfD, w+postSize, fasciaH, fasciaT)
	mprglAddBox(m.metal, -halfW, fasciaCenterY, 0, fasciaT, fasciaH, d-postSize+0.02)
	mprglAddBox(m.metal, halfW, fasciaCenterY, 0, fasciaT, fasciaH, d-postSize+0.02)
	// Crisp top drip-cap trim lip around perimeter.
	capY := h + 0.014
	mprglAddBox(m.accent, 0, capY, -halfD, w+postSize+0.04, 0.028, fasciaT+0.03)
	mprglAddBox(m.accent, 0, capY, halfD, w+postSize+0.04, 0.028, fasciaT+0.03)
	mprglAddBox(m.accent, -halfW, capY, 0, fasciaT+0.03, 0.028, d-postSize+0.04)
	mprglAddBox(m.accent, halfW, capY, 0, fasciaT+0.03, 0.028, d-postSize+0.04)

	// 4. Motorized tilted aluminum louver roof blades spanning across X.
	innerW := w - fasciaT - 0.04
	innerD := d - fasciaT - 0.04
	louverCount := mprglMaxInt(8, int(math.Round(innerD/0.19)))
	louverPitch := innerD / float64(louverCount)
	louverChord := louverPitch * 0.88
	louverThick := 0.026
	louverTilt := 0.48 // ~27.5 degrees open
	for i := 0; i < louverCount; i++ {
		lz := -innerD*0.5 + (float64(i)+0.5)*louverPitch
		mprglAddTiltedBoxX(m.accent, 0, fasciaCenterY+0.02, lz, innerW, louverThick, louverChord, louverTilt)
	}
	// Central motorized actuator linkage bar along Z.
	mprglAddBox(m.metal, 0, fasciaCenterY+0.065, 0, 0.035, 0.03, innerD-0.08)

	// 5. Architectural slatted teak-and-aluminum privacy screen wall along the back (-Z) bay.
	screenZ := -halfD
	screenBaseY := deckH + 0.04
	screenTopY := fasciaCenterY - fasciaH*0.5 - 0.02
	screenH := screenTopY - screenBaseY
	// Horizontal top/bottom aluminum rails for privacy screen.
	mprglAddBox(m.metal, 0, screenBaseY+0.02, screenZ, w-postSize, 0.04, 0.06)
	mprglAddBox(m.metal, 0, screenTopY-0.02, screenZ, w-postSize, 0.04, 0.06)
	// Horizontal warm cedar/teak privacy slats.
	slatCount := mprglMaxInt(14, int(math.Round(screenH/0.095)))
	slatPitch := (screenH - 0.08) / float64(slatCount)
	for i := 0; i < slatCount; i++ {
		sy := screenBaseY + 0.04 + (float64(i)+0.5)*slatPitch
		mprglAddBox(m.timber, 0, sy, screenZ, w-postSize-0.02, slatPitch*0.62, 0.036)
	}
	// Vertical aluminum stiffener mullion at center of privacy screen.
	mprglAddBox(m.metal, 0, screenBaseY+screenH*0.5, screenZ, 0.045, screenH, 0.065)

	// 6. Recessed warm-white LED perimeter light cove strip (if enabled).
	if cfg.Lights {
		ledY := fasciaCenterY - fasciaH*0.5 + 0.025
		ledH := 0.022
		ledT := 0.024
		mprglAddBox(m.emissive, 0, ledY, -halfD+fasciaT*0.5+ledT*0.5, innerW, ledH, ledT)
		mprglAddBox(m.emissive, 0, ledY, halfD-fasciaT*0.5-ledT*0.5, innerW, ledH, ledT)
		mprglAddBox(m.emissive, -halfW+fasciaT*0.5+ledT*0.5, ledY, 0, ledT, ledH, innerD)
		mprglAddBox(m.emissive, halfW-fasciaT*0.5-ledT*0.5, ledY, 0, ledT, ledH, innerD)
	}

	// 7. Minimalist architectural planter boxes & sculptural greenery (if enabled).
	if cfg.Vines {
		planterLen := math.Min(1.25, d*0.42)
		planterW := 0.36
		planterH := 0.44
		for _, side := range []float64{-1, 1} {
			px := side * (halfW - planterW*0.5 - postSize*0.5 - 0.06)
			pz := -halfD + postSize*0.5 + planterLen*0.5 + 0.14
			// Matte-black trough planter box with top rim lip.
			mprglAddBox(m.accent, px, deckH+planterH*0.5, pz, planterW, planterH, planterLen)
			mprglAddBox(m.metal, px, deckH+planterH-0.015, pz, planterW+0.03, 0.03, planterLen+0.03)
			// Soil bed inside planter.
			mprglAddBox(m.vineWood, px, deckH+planterH-0.035, pz, planterW-0.06, 0.04, planterLen-0.06)

			// Sculptural ornamental shrubs and architectural foliage tufts.
			tufts := mprglMaxInt(3, int(math.Round(planterLen/0.34)))
			for k := 0; k < tufts; k++ {
				tz := pz - planterLen*0.36 + float64(k)/float64(mprglMaxInt(1, tufts-1))*planterLen*0.72
				mprglAddLeafCluster(m.foliage, m.blossom, rng,
					mprglVec3{px + (rng.Float64()-0.5)*0.05, deckH + planterH + 0.14 + rng.Float64()*0.08, tz},
					0.19+rng.Float64()*0.05, 0.35)
				// Vertical ornamental grass blades.
				for b := 0; b < 5; b++ {
					ang := rng.Float64() * math.Pi * 2
					bx := px + math.Cos(ang)*0.08
					bz := tz + math.Sin(ang)*0.08
					tipX := bx + math.Cos(ang)*0.12
					tipZ := bz + math.Sin(ang)*0.12
					mprglAddStrut(m.blossomDeep,
						mprglVec3{bx, deckH + planterH - 0.02, bz},
						mprglVec3{tipX, deckH + planterH + 0.32 + rng.Float64()*0.20, tipZ},
						0.016)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Architectural & Organic Geometry Builders
// ---------------------------------------------------------------------------

// mprglAddNotchedBeamX builds a horizontal timber beam spanning along X with decorative beveled/notched ends.
func mprglAddNotchedBeamX(sm *mprglSubmesh, z, y, length, height, thickness, notchLen float64) {
	mainLen := math.Max(0.2, length-notchLen*2)
	mprglAddBox(sm, 0, y, z, mainLen, height, thickness)
	// Angled tapered rafter tails on -X and +X.
	for _, dir := range []float64{-1, 1} {
		x0 := dir * mainLen * 0.5
		x1 := dir * (mainLen*0.5 + notchLen)
		mprglAddTaperedTailX(sm, x0, x1, y, z, height, height*0.48, thickness)
	}
}

// mprglAddNotchedBeamZ builds a horizontal timber beam spanning along Z with decorative beveled/notched ends.
func mprglAddNotchedBeamZ(sm *mprglSubmesh, x, y, length, thickness, height, notchLen float64) {
	mainLen := math.Max(0.2, length-notchLen*2)
	mprglAddBox(sm, x, y, 0, thickness, height, mainLen)
	for _, dir := range []float64{-1, 1} {
		z0 := dir * mainLen * 0.5
		z1 := dir * (mainLen*0.5 + notchLen)
		mprglAddTaperedTailZ(sm, x, y, z0, z1, thickness, height, height*0.48)
	}
}

func mprglAddTaperedTailX(sm *mprglSubmesh, x0, x1, y, z, h0, h1, thickness float64) {
	hz := thickness * 0.5
	topY := y + h0*0.5
	bot0 := y - h0*0.5
	bot1 := topY - h1
	if x0 > x1 {
		x0, x1 = x1, x0
		bot0, bot1 = bot1, bot0
	}
	// 8 corners of the trapezoidal prism.
	p000 := mprglVec3{x0, bot0, z - hz}
	p100 := mprglVec3{x1, bot1, z - hz}
	p110 := mprglVec3{x1, topY, z - hz}
	p010 := mprglVec3{x0, topY, z - hz}
	p001 := mprglVec3{x0, bot0, z + hz}
	p101 := mprglVec3{x1, bot1, z + hz}
	p111 := mprglVec3{x1, topY, z + hz}
	p011 := mprglVec3{x0, topY, z + hz}

	mprglAddQuad(sm, p001, p101, p111, p011) // +Z
	mprglAddQuad(sm, p100, p000, p010, p110) // -Z
	mprglAddQuad(sm, p011, p111, p110, p010) // +Y
	mprglAddQuad(sm, p000, p100, p101, p001) // -Y
	mprglAddQuad(sm, p101, p100, p110, p111) // +X
	mprglAddQuad(sm, p000, p001, p011, p010) // -X
}

func mprglAddTaperedTailZ(sm *mprglSubmesh, x, y, z0, z1, thickness, h0, h1 float64) {
	hx := thickness * 0.5
	topY := y + h0*0.5
	bot0 := y - h0*0.5
	bot1 := topY - h1
	if z0 > z1 {
		z0, z1 = z1, z0
		bot0, bot1 = bot1, bot0
	}
	p000 := mprglVec3{x - hx, bot0, z0}
	p100 := mprglVec3{x + hx, bot0, z0}
	p110 := mprglVec3{x + hx, topY, z0}
	p010 := mprglVec3{x - hx, topY, z0}
	p001 := mprglVec3{x - hx, bot1, z1}
	p101 := mprglVec3{x + hx, bot1, z1}
	p111 := mprglVec3{x + hx, topY, z1}
	p011 := mprglVec3{x - hx, topY, z1}

	mprglAddQuad(sm, p001, p101, p111, p011) // +Z
	mprglAddQuad(sm, p100, p000, p010, p110) // -Z
	mprglAddQuad(sm, p011, p111, p110, p010) // +Y
	mprglAddQuad(sm, p000, p100, p101, p001) // -Y
	mprglAddQuad(sm, p101, p100, p110, p111) // +X
	mprglAddQuad(sm, p000, p001, p011, p010) // -X
}

// mprglAddCurvedKneeBrace adds an arched timber knee brace sweeping from the post up to the carrier beam.
func mprglAddCurvedKneeBrace(timber, metal *mprglSubmesh, px, topY, pz, dx, dz, span, drop, thick float64) {
	segs := 6
	pts := make([]mprglVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Concave upward arch curve from (0, -drop) to (span, 0).
		ang := t * math.Pi * 0.5
		dist := span * (1.0 - math.Cos(ang))
		yOff := -drop * (1.0 - math.Sin(ang))
		pts[i] = mprglVec3{
			x: px + dx*dist,
			y: topY + yOff,
			z: pz + dz*dist,
		}
	}
	for i := 0; i < segs; i++ {
		mprglAddStrut(timber, pts[i], pts[i+1], thick)
	}
	// Small wrought-iron bolt pin at each brace end.
	mprglAddBox(metal, pts[0].x+dx*0.04, pts[0].y+0.04, pts[0].z+dz*0.04, 0.032, 0.032, 0.032)
	mprglAddBox(metal, pts[segs].x-dx*0.04, pts[segs].y-0.02, pts[segs].z-dz*0.04, 0.032, 0.032, 0.032)
}

// mprglAddChamferedPillar adds a vertical square pillar with 45-degree chamfered corners.
func mprglAddChamferedPillar(sm *mprglSubmesh, cx, baseY, cz, width, height, chamfer float64) {
	hw := width * 0.5
	c := math.Min(chamfer, hw*0.6)
	ring := [8][2]float64{
		{hw - c, -hw},
		{hw, -hw + c},
		{hw, hw - c},
		{hw - c, hw},
		{-hw + c, hw},
		{-hw, hw - c},
		{-hw, -hw + c},
		{-hw + c, -hw},
	}
	y0 := baseY
	y1 := baseY + height
	n := len(ring)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mprglVec3{cx + ring[i][0], y0, cz + ring[i][1]}
		p1 := mprglVec3{cx + ring[j][0], y0, cz + ring[j][1]}
		p2 := mprglVec3{cx + ring[j][0], y1, cz + ring[j][1]}
		p3 := mprglVec3{cx + ring[i][0], y1, cz + ring[i][1]}
		mprglAddQuad(sm, p0, p3, p2, p1)
	}
	// Top and bottom caps.
	topCenter := mprglVec3{cx, y1, cz}
	botCenter := mprglVec3{cx, y0, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		mprglAddTri(sm, topCenter,
			mprglVec3{cx + ring[j][0], y1, cz + ring[j][1]},
			mprglVec3{cx + ring[i][0], y1, cz + ring[i][1]})
		mprglAddTri(sm, botCenter,
			mprglVec3{cx + ring[i][0], y0, cz + ring[i][1]},
			mprglVec3{cx + ring[j][0], y0, cz + ring[j][1]})
	}
}

// mprglAddBistroString adds a catenary black wire with hanging sockets and glowing warm-white bistro bulbs.
func mprglAddBistroString(metal, emissive *mprglSubmesh, a, b mprglVec3, sag float64, bulbCount int) {
	segs := 14
	pts := make([]mprglVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		parabola := 4.0 * t * (1.0 - t)
		pts[i] = mprglVec3{
			x: a.x + (b.x-a.x)*t,
			y: a.y + (b.y-a.y)*t - sag*parabola,
			z: a.z + (b.z-a.z)*t,
		}
	}
	mprglAddTubePath(metal, pts, 0.006, 0.006, 5)

	for i := 0; i < bulbCount; i++ {
		t := (float64(i) + 0.5) / float64(bulbCount)
		parabola := 4.0 * t * (1.0 - t)
		bx := a.x + (b.x-a.x)*t
		by := a.y + (b.y-a.y)*t - sag*parabola
		bz := a.z + (b.z-a.z)*t
		// Socket drop.
		mprglAddCylinder(metal, bx, by-0.055, bz, 0.012, 0.010, 0.055, 6)
		// Warm emissive bistro globe bulb.
		mprglAddOctaSphere(emissive, mprglVec3{bx, by - 0.088, bz}, 0.032)
	}
}

// mprglAddJapaneseLantern adds a hanging wooden-frame park lantern with warm emissive core.
func mprglAddJapaneseLantern(timber, metal, emissive *mprglSubmesh, x, topY, z float64) {
	// Hanging chain/rod.
	mprglAddCylinder(metal, x, topY-0.14, z, 0.008, 0.008, 0.14, 6)
	// Flared wooden lantern roof cap.
	capY := topY - 0.14
	mprglAddPyramidFrustum(timber, x, capY-0.07, z, 0.28, 0.07, 0.07)
	// Warm glowing shoji core.
	coreH := 0.22
	coreY := capY - 0.07 - coreH*0.5
	mprglAddBox(emissive, x, coreY, z, 0.15, coreH, 0.15)
	// 4 corner wooden frame muntins around shoji core.
	for _, sx := range []float64{-0.08, 0.08} {
		for _, sz := range []float64{-0.08, 0.08} {
			mprglAddBox(timber, x+sx, coreY, z+sz, 0.018, coreH+0.02, 0.018)
		}
	}
	// Bottom base frame & bronze tassel finial.
	baseY := capY - 0.07 - coreH - 0.015
	mprglAddBox(timber, x, baseY, z, 0.20, 0.03, 0.20)
	mprglAddCylinder(metal, x, baseY-0.06, z, 0.014, 0.006, 0.05, 6)
}

// mprglAddLeafCluster adds an organic faceted foliage cluster with optional blossom accents.
func mprglAddLeafCluster(foliage, blossom *mprglSubmesh, rng *mprglRNG, center mprglVec3, radius, blossomProb float64) {
	// Main irregular foliage puff (3 overlapping angled diamond/octahedral leaf lobes).
	for i := 0; i < 3; i++ {
		off := mprglVec3{
			x: (rng.Float64() - 0.5) * radius * 0.9,
			y: (rng.Float64() - 0.5) * radius * 0.6,
			z: (rng.Float64() - 0.5) * radius * 0.9,
		}
		r := radius * (0.58 + rng.Float64()*0.38)
		mprglAddOctaSphere(foliage, mprglAdd(center, off), r)
	}
	if blossom != nil && rng.Float64() < blossomProb {
		off := mprglVec3{
			x: (rng.Float64() - 0.5) * radius * 0.85,
			y: -radius*0.2 + (rng.Float64()-0.5)*radius*0.4,
			z: (rng.Float64() - 0.5) * radius * 0.85,
		}
		mprglAddOctaSphere(blossom, mprglAdd(center, off), radius*0.42)
	}
}

// mprglAddWisteriaRaceme adds a cascading, tapering Japanese wisteria blossom cluster.
func mprglAddWisteriaRaceme(stem, blossom, blossomDeep *mprglSubmesh, rng *mprglRNG, top mprglVec3, length float64) {
	// Slender central stem.
	mprglAddCylinder(stem, top.x, top.y-length*0.92, top.z, 0.005, 0.008, length*0.92, 4)

	// Tiered tapering violet-lavender blossom beads along the raceme.
	tiers := mprglMaxInt(5, int(math.Round(length/0.11)))
	driftX := (rng.Float64() - 0.5) * 0.04
	driftZ := (rng.Float64() - 0.5) * 0.04
	for i := 0; i < tiers; i++ {
		t := float64(i) / float64(tiers-1)
		y := top.y - 0.04 - t*(length-0.06)
		// Taper from fuller top to delicate pointed tip.
		rad := (0.068 * (1.0 - 0.72*t)) + rng.Float64()*0.012
		cx := top.x + driftX*t + (rng.Float64()-0.5)*0.018
		cz := top.z + driftZ*t + (rng.Float64()-0.5)*0.018

		// Upper third uses deeper violet; lower two-thirds uses luminous lavender.
		target := blossom
		if t < 0.34 {
			target = blossomDeep
		}
		mprglAddEllipsoid(target, mprglVec3{cx, y, cz}, rad, rad*1.25, rad)
	}
}

// ---------------------------------------------------------------------------
// Primitive Mesh Helpers
// ---------------------------------------------------------------------------

func mprglAddBox(sm *mprglSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p000 := mprglVec3{cx - hx, cy - hy, cz - hz}
	p100 := mprglVec3{cx + hx, cy - hy, cz - hz}
	p110 := mprglVec3{cx + hx, cy + hy, cz - hz}
	p010 := mprglVec3{cx - hx, cy + hy, cz - hz}
	p001 := mprglVec3{cx - hx, cy - hy, cz + hz}
	p101 := mprglVec3{cx + hx, cy - hy, cz + hz}
	p111 := mprglVec3{cx + hx, cy + hy, cz + hz}
	p011 := mprglVec3{cx - hx, cy + hy, cz + hz}

	mprglAddQuad(sm, p001, p101, p111, p011) // +Z
	mprglAddQuad(sm, p100, p000, p010, p110) // -Z
	mprglAddQuad(sm, p101, p100, p110, p111) // +X
	mprglAddQuad(sm, p000, p001, p011, p010) // -X
	mprglAddQuad(sm, p011, p111, p110, p010) // +Y
	mprglAddQuad(sm, p000, p100, p101, p001) // -Y
}

// mprglAddTiltedBoxX adds a box spanning X, rotated around the X axis by angleRad (for roof louvers).
func mprglAddTiltedBoxX(sm *mprglSubmesh, cx, cy, cz, sx, sy, sz, angleRad float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca := math.Cos(angleRad)
	sa := math.Sin(angleRad)
	xform := func(lx, ly, lz float64) mprglVec3 {
		ry := ly*ca - lz*sa
		rz := ly*sa + lz*ca
		return mprglVec3{cx + lx, cy + ry, cz + rz}
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	mprglAddQuad(sm, p001, p101, p111, p011)
	mprglAddQuad(sm, p100, p000, p010, p110)
	mprglAddQuad(sm, p101, p100, p110, p111)
	mprglAddQuad(sm, p000, p001, p011, p010)
	mprglAddQuad(sm, p011, p111, p110, p010)
	mprglAddQuad(sm, p000, p100, p101, p001)
}

// mprglAddStrut builds a square-section oriented beam from a to b.
func mprglAddStrut(sm *mprglSubmesh, a, b mprglVec3, thickness float64) {
	dir := mprglSub(b, a)
	if mprglLen(dir) < 1e-6 {
		return
	}
	fwd := mprglNormalizeVec(dir)
	up := mprglVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.95 {
		up = mprglVec3{1, 0, 0}
	}
	right := mprglNormalizeVec(mprglCross(fwd, up))
	orthoUp := mprglNormalizeVec(mprglCross(right, fwd))
	ht := thickness * 0.5

	corner := func(origin mprglVec3, sx, sy float64) mprglVec3 {
		return mprglAdd(origin, mprglAdd(mprglScale(right, sx*ht), mprglScale(orthoUp, sy*ht)))
	}
	a00 := corner(a, -1, -1)
	a10 := corner(a, 1, -1)
	a11 := corner(a, 1, 1)
	a01 := corner(a, -1, 1)
	b00 := corner(b, -1, -1)
	b10 := corner(b, 1, -1)
	b11 := corner(b, 1, 1)
	b01 := corner(b, -1, 1)

	mprglAddQuad(sm, a00, a10, b10, b00)
	mprglAddQuad(sm, a10, a11, b11, b10)
	mprglAddQuad(sm, a11, a01, b01, b11)
	mprglAddQuad(sm, a01, a00, b00, b01)
	mprglAddQuad(sm, a01, a11, a10, a00)
	mprglAddQuad(sm, b00, b10, b11, b01)
}

func mprglAddCylinder(sm *mprglSubmesh, cx, baseY, cz, rBot, rTop, height float64, segs int) {
	if segs < 4 || height <= 0 {
		return
	}
	y0 := baseY
	y1 := baseY + height
	topCenter := mprglVec3{cx, y1, cz}
	botCenter := mprglVec3{cx, y0, cz}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := mprglVec3{cx + c0*rBot, y0, cz + s0*rBot}
		p1 := mprglVec3{cx + c1*rBot, y0, cz + s1*rBot}
		p2 := mprglVec3{cx + c1*rTop, y1, cz + s1*rTop}
		p3 := mprglVec3{cx + c0*rTop, y1, cz + s0*rTop}

		mprglAddQuad(sm, p1, p0, p3, p2)
		mprglAddTri(sm, topCenter, p3, p2)
		mprglAddTri(sm, botCenter, p1, p0)
	}
}

func mprglAddPyramidFrustum(sm *mprglSubmesh, cx, baseY, cz, baseW, topW, height float64) {
	hb := baseW * 0.5
	ht := topW * 0.5
	y0 := baseY
	y1 := baseY + height

	b0 := mprglVec3{cx - hb, y0, cz - hb}
	b1 := mprglVec3{cx + hb, y0, cz - hb}
	b2 := mprglVec3{cx + hb, y0, cz + hb}
	b3 := mprglVec3{cx - hb, y0, cz + hb}

	t0 := mprglVec3{cx - ht, y1, cz - ht}
	t1 := mprglVec3{cx + ht, y1, cz - ht}
	t2 := mprglVec3{cx + ht, y1, cz + ht}
	t3 := mprglVec3{cx - ht, y1, cz + ht}

	mprglAddQuad(sm, b3, b2, t2, t3)
	mprglAddQuad(sm, b1, b0, t0, t1)
	mprglAddQuad(sm, b2, b1, t1, t2)
	mprglAddQuad(sm, b0, b3, t3, t0)
	mprglAddQuad(sm, t3, t2, t1, t0)
	mprglAddQuad(sm, b0, b1, b2, b3)
}

func mprglAddOctaSphere(sm *mprglSubmesh, c mprglVec3, r float64) {
	mprglAddEllipsoid(sm, c, r, r, r)
}

func mprglAddEllipsoid(sm *mprglSubmesh, c mprglVec3, rx, ry, rz float64) {
	top := mprglVec3{c.x, c.y + ry, c.z}
	bot := mprglVec3{c.x, c.y - ry, c.z}
	segs := 6
	ring := make([]mprglVec3, segs)
	for i := 0; i < segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = mprglVec3{c.x + math.Cos(a)*rx, c.y, c.z + math.Sin(a)*rz}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mprglAddTri(sm, top, ring[j], ring[i])
		mprglAddTri(sm, bot, ring[i], ring[j])
	}
}

// mprglAddTubePath extrudes a tubular cross-section along a polyline with tapering radius.
func mprglAddTubePath(sm *mprglSubmesh, pts []mprglVec3, rStart, rEnd float64, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	rings := make([][]mprglVec3, len(pts))
	for i, p := range pts {
		var tangent mprglVec3
		if i == 0 {
			tangent = mprglSub(pts[1], pts[0])
		} else if i == len(pts)-1 {
			tangent = mprglSub(pts[i], pts[i-1])
		} else {
			tangent = mprglSub(pts[i+1], pts[i-1])
		}
		fwd := mprglNormalizeVec(tangent)
		ref := mprglVec3{0, 1, 0}
		if math.Abs(fwd.y) > 0.92 {
			ref = mprglVec3{1, 0, 0}
		}
		right := mprglNormalizeVec(mprglCross(fwd, ref))
		up := mprglNormalizeVec(mprglCross(right, fwd))

		t := float64(i) / float64(len(pts)-1)
		r := rStart + (rEnd-rStart)*t
		ring := make([]mprglVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			off := mprglAdd(mprglScale(right, math.Cos(a)*r), mprglScale(up, math.Sin(a)*r))
			ring[s] = mprglAdd(p, off)
		}
		rings[i] = ring
	}

	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			mprglAddQuad(sm, r0[s], r1[s], r1[sn], r0[sn])
		}
	}
}

func mprglAddQuad(sm *mprglSubmesh, a, b, c, d mprglVec3) {
	nx, ny, nz := mprglTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	uLen := float32(mprglLen(mprglSub(b, a)))
	vLen := float32(mprglLen(mprglSub(d, a)))
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uLen, Y: 0},
		math3d.Vec2{X: uLen, Y: vLen},
		math3d.Vec2{X: 0, Y: vLen},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mprglAddTri(sm *mprglSubmesh, a, b, c mprglVec3) {
	nx, ny, nz := mprglTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and IO Helpers
// ---------------------------------------------------------------------------

func mprglAdd(a, b mprglVec3) mprglVec3           { return mprglVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mprglSub(a, b mprglVec3) mprglVec3           { return mprglVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mprglScale(a mprglVec3, s float64) mprglVec3 { return mprglVec3{a.x * s, a.y * s, a.z * s} }
func mprglLen(a mprglVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mprglCross(a, b mprglVec3) mprglVec3 {
	return mprglVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mprglNormalizeVec(v mprglVec3) mprglVec3 {
	nx, ny, nz := mprglNormalize3(v.x, v.y, v.z)
	return mprglVec3{nx, ny, nz}
}

func mprglNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mprglTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mprglNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mprglHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mprglSRGBToLinear(float64(r) / 255.0),
		mprglSRGBToLinear(float64(g) / 255.0),
		mprglSRGBToLinear(float64(b) / 255.0),
	}
}

func mprglSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mprglVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mprglIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mprglCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mprglMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// mprglRNG is a deterministic xorshift64* PRNG.
type mprglRNG struct {
	state uint64
}

func mprglNewRNG(seed int64) *mprglRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mprglRNG{state: s}
}

func (r *mprglRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mprglRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mprglWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpergola-*.tmp")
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
