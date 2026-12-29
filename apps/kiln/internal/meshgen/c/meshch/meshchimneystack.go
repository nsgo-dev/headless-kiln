package meshch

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
	mchmsDefaultStyle = "victorian"
	mchmsDefaultPots  = 3
	mchmsDefaultLit   = true
	mchmsDefaultSeed  = int64(1)

	mchmsMinPots = 1
	mchmsMaxPots = 4
)

var MeshchimneystackCommand = &clikit.Command{
	Name:    "meshchimneystack",
	Summary: "Generate procedural architectural chimney stack and industrial factory smokestack GLBs (victorian, factory, stone)",
	Define:  mchmsDefine,
}

type mchmsOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	pots   int
	lit    bool
	seed   int64
}

type mchmsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pots      int        `json:"pots"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchmsResult struct {
	clikit.Result
	mchmsReport
}

func mchmsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pots    int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mchmsDefaultStyle, "chimney `style`: victorian, factory, or stone")
	fs.Float64Var(&width, "width", 0, "target overall width in `meters` (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall depth in `meters` (0 = style default)")
	fs.Float64Var(&height, "height", 0, "target overall height in `meters` (0 = style default)")
	fs.IntVar(&pots, "pots", mchmsDefaultPots, "number of terracotta chimney pots on victorian style (1..4)")
	fs.BoolVar(&lit, "lit", mchmsDefaultLit, "enable glowing red aviation warning beacons on factory or hearth ember glow on stone")
	fs.Int64Var(&seed, "seed", mchmsDefaultSeed, "deterministic PRNG `seed` for masonry relief, cobbles, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chimneystack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chimneystack needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "victorian", "factory", "stone":
		default:
			return clikit.Usagef("-style must be victorian, factory, or stone, got %q", style)
		}

		if !mchmsIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mchmsIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mchmsIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if pots < mchmsMinPots || pots > mchmsMaxPots {
			return clikit.Usagef("-pots must be in [%d, %d], got %d", mchmsMinPots, mchmsMaxPots, pots)
		}

		opts := mchmsOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			pots:   pots,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mchmsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchmsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshchimneystack"},
			mchmsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, pots=%d, lit=%t, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Pots, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mchmsParts struct {
	brick      *mchmsSubmesh
	stone      *mchmsSubmesh
	mortar     *mchmsSubmesh
	terracotta *mchmsSubmesh
	metal      *mchmsSubmesh
	soot       *mchmsSubmesh
	timber     *mchmsSubmesh
	slate      *mchmsSubmesh
	glow       *mchmsSubmesh
}

func mchmsBuild(opts mchmsOptions) (*scenemodel.Built, mchmsReport, error) {
	switch opts.style {
	case "victorian", "factory", "stone":
	default:
		return nil, mchmsReport{}, fmt.Errorf("gen mesh chimneystack: unsupported style %q", opts.style)
	}
	if opts.pots < mchmsMinPots || opts.pots > mchmsMaxPots {
		return nil, mchmsReport{}, fmt.Errorf("gen mesh chimneystack: pots must be in [%d, %d], got %d", mchmsMinPots, mchmsMaxPots, opts.pots)
	}

	rng := mchmsNewRNG(opts.seed)
	mp := &mchmsParts{
		brick:      &mchmsSubmesh{},
		stone:      &mchmsSubmesh{},
		mortar:     &mchmsSubmesh{},
		terracotta: &mchmsSubmesh{},
		metal:      &mchmsSubmesh{},
		soot:       &mchmsSubmesh{},
		timber:     &mchmsSubmesh{},
		slate:      &mchmsSubmesh{},
		glow:       &mchmsSubmesh{},
	}

	switch opts.style {
	case "victorian":
		mchmsBuildVictorian(mp, opts, rng)
	case "factory":
		mchmsBuildFactory(mp, opts, rng)
	case "stone":
		mchmsBuildStone(mp, opts, rng)
	}

	allSubmeshes := []*mchmsSubmesh{
		mp.brick, mp.stone, mp.mortar, mp.terracotta,
		mp.metal, mp.soot, mp.timber, mp.slate, mp.glow,
	}

	// Ground strictly at Y = 0, center on X/Z, and apply optional target extents.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range allSubmeshes {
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
	}

	if !math.IsInf(bMin[1], 1) {
		natW := math.Max(1e-6, bMax[0]-bMin[0])
		natH := math.Max(1e-6, bMax[1]-bMin[1])
		natD := math.Max(1e-6, bMax[2]-bMin[2])
		cx := (bMin[0] + bMax[0]) * 0.5
		cz := (bMin[2] + bMax[2]) * 0.5

		sx, sy, sz := 1.0, 1.0, 1.0
		if opts.width > 0 {
			sx = opts.width / natW
		}
		if opts.height > 0 {
			sy = opts.height / natH
		}
		if opts.depth > 0 {
			sz = opts.depth / natD
		}

		nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				p := sm.positions[i]
				sm.positions[i] = math3d.Vec3{
					X: float32((float64(p.X) - cx) * sx),
					Y: float32((float64(p.Y) - bMin[1]) * sy),
					Z: float32((float64(p.Z) - cz) * sz),
				}
				if nonUniform {
					n := sm.normals[i]
					nx, ny, nz := mchmsNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
					sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
				}
			}
		}
	}

	// Configure PBR materials tailored to chimney masonry, clay, ironwork, and emissive accents.
	brickMat := scenemodel.Material{
		Name:      "chimneystack_brick",
		BaseColor: mchmsVec4(mchmsHexLinear(0x8c, 0x3b, 0x2b), 1.0),
		Roughness: 0.87,
		Metallic:  0.0,
	}
	stoneMat := scenemodel.Material{
		Name:      "chimneystack_stone",
		BaseColor: mchmsVec4(mchmsHexLinear(0x7c, 0x79, 0x71), 1.0),
		Roughness: 0.89,
		Metallic:  0.0,
	}
	mortarMat := scenemodel.Material{
		Name:      "chimneystack_mortar",
		BaseColor: mchmsVec4(mchmsHexLinear(0xb4, 0xad, 0x9f), 1.0),
		Roughness: 0.92,
		Metallic:  0.0,
	}
	terracottaMat := scenemodel.Material{
		Name:      "chimneystack_terracotta",
		BaseColor: mchmsVec4(mchmsHexLinear(0xb8, 0x56, 0x32), 1.0),
		Roughness: 0.72,
		Metallic:  0.0,
	}
	metalMat := scenemodel.Material{
		Name:      "chimneystack_metal",
		BaseColor: mchmsVec4(mchmsHexLinear(0x2c, 0x30, 0x36), 1.0),
		Roughness: 0.46,
		Metallic:  0.86,
	}
	sootMat := scenemodel.Material{
		Name:      "chimneystack_soot",
		BaseColor: mchmsVec4(mchmsHexLinear(0x16, 0x15, 0x16), 1.0),
		Roughness: 0.95,
		Metallic:  0.04,
	}
	timberMat := scenemodel.Material{
		Name:      "chimneystack_timber",
		BaseColor: mchmsVec4(mchmsHexLinear(0x5a, 0x3b, 0x24), 1.0),
		Roughness: 0.80,
		Metallic:  0.0,
	}
	slateMat := scenemodel.Material{
		Name:      "chimneystack_slate",
		BaseColor: mchmsVec4(mchmsHexLinear(0x3a, 0x41, 0x4a), 1.0),
		Roughness: 0.68,
		Metallic:  0.06,
	}

	glowMat := mchmsGlowMaterial(opts.style, opts.lit)

	entries := []struct {
		sm  *mchmsSubmesh
		mat scenemodel.Material
	}{
		{mp.brick, brickMat},
		{mp.stone, stoneMat},
		{mp.mortar, mortarMat},
		{mp.terracotta, terracottaMat},
		{mp.metal, metalMat},
		{mp.soot, sootMat},
		{mp.timber, timberMat},
		{mp.slate, slateMat},
		{mp.glow, glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	nodeName := "chimneystack_" + opts.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mchmsReport{}, fmt.Errorf("gen mesh chimneystack: build scene graph: %w", err)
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

	totalVerts := 0
	totalTris := 0
	fMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	fMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < fMin[0] {
				fMin[0] = x
			}
			if y < fMin[1] {
				fMin[1] = y
			}
			if z < fMin[2] {
				fMin[2] = z
			}
			if x > fMax[0] {
				fMax[0] = x
			}
			if y > fMax[1] {
				fMax[1] = y
			}
			if z > fMax[2] {
				fMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		fMin = [3]float64{}
		fMax = [3]float64{}
	}

	cMin := mchmsCleanVec3(fMin)
	cMax := mchmsCleanVec3(fMax)
	rep := mchmsReport{
		Style:     opts.style,
		Width:     cMax[0] - cMin[0],
		Depth:     cMax[2] - cMin[2],
		Height:    cMax[1] - cMin[1],
		Pots:      opts.pots,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cMin,
		BoundsMax: cMax,
	}
	return built, rep, nil
}

func mchmsGlowMaterial(style string, lit bool) scenemodel.Material {
	if style == "factory" {
		base := mchmsHexLinear(0x52, 0x10, 0x10)
		emissive := math3d.Vec3{}
		rough := float32(0.24)
		if lit {
			base = mchmsHexLinear(0xff, 0x20, 0x18)
			emissive = math3d.Vec3{X: 4.2, Y: 0.28, Z: 0.14}
			rough = 0.14
		}
		return scenemodel.Material{
			Name:               "chimneystack_beacon",
			BaseColor:          mchmsVec4(base, 1.0),
			Roughness:          rough,
			Metallic:           0.0,
			Clearcoat:          0.72,
			ClearcoatRoughness: 0.10,
			Emissive:           emissive,
		}
	}

	// Hearth ember glow on stone style.
	base := mchmsHexLinear(0x21, 0x1b, 0x18)
	emissive := math3d.Vec3{}
	rough := float32(0.88)
	if lit {
		base = mchmsHexLinear(0xff, 0x62, 0x18)
		emissive = math3d.Vec3{X: 3.6, Y: 0.95, Z: 0.16}
		rough = 0.56
	}
	return scenemodel.Material{
		Name:      "chimneystack_ember",
		BaseColor: mchmsVec4(base, 1.0),
		Roughness: rough,
		Metallic:  0.0,
		Emissive:  emissive,
	}
}

func mchmsWriteGLB(outPath string, opts mchmsOptions) (mchmsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mchmsReport{}, errors.New("gen mesh chimneystack: output path is required")
	}

	built, rep, err := mchmsBuild(opts)
	if err != nil {
		return mchmsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mchmsReport{}, fmt.Errorf("gen mesh chimneystack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mchmsReport{}, fmt.Errorf("gen mesh chimneystack: create parent dir: %w", err)
	}
	if err := mchmsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mchmsReport{}, fmt.Errorf("gen mesh chimneystack: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Victorian Red-Brick Multi-Pot Cottage Chimney Stack
// -----------------------------------------------------------------------------

func mchmsBuildVictorian(mp *mchmsParts, opts mchmsOptions, rng *mchmsRNG) {
	potCount := opts.pots
	// Stack width expands naturally with the number of clay flue pots.
	shaftW := 0.72 + float64(potCount)*0.30
	shaftD := 0.74
	baseW := shaftW + 0.26
	baseD := shaftD + 0.24

	// Stepped masonry plinth resting at y = 0.
	mchmsAddBox(mp.stone, 0, 0.08, 0, baseW+0.12, 0.16, baseD+0.12)
	mchmsAddBox(mp.brick, 0, 0.26, 0, baseW, 0.20, baseD)

	// Lead roof-ridge saddle flashing aprons sloping on +Z and -Z with stepped side tabs.
	mchmsAddBox(mp.metal, 0, 0.37, 0, baseW+0.08, 0.04, baseD+0.08)
	mchmsAddBoxRot(mp.metal, 0, 0.22, baseD*0.5+0.12, baseW+0.10, 0.035, 0.34, 0.56, 0, 0)
	mchmsAddBoxRot(mp.metal, 0, 0.22, -(baseD*0.5 + 0.12), baseW+0.10, 0.035, 0.34, -0.56, 0, 0)
	// Counter-flashing collar strips wrapped tightly around the brick breast.
	mchmsAddBox(mp.metal, 0, 0.44, 0, shaftW+0.14, 0.12, shaftD+0.14)
	for step := 0; step < 3; step++ {
		sy := 0.34 + float64(step)*0.08
		sz := baseD*0.42 - float64(step)*0.12
		mchmsAddBox(mp.metal, -(shaftW*0.5 + 0.06), sy, sz, 0.05, 0.07, 0.16)
		mchmsAddBox(mp.metal, shaftW*0.5+0.06, sy, sz, 0.05, 0.07, 0.16)
		mchmsAddBox(mp.metal, -(shaftW*0.5 + 0.06), sy, -sz, 0.05, 0.07, 0.16)
		mchmsAddBox(mp.metal, shaftW*0.5+0.06, sy, -sz, 0.05, 0.07, 0.16)
	}

	// Lower brick chimney breast (y = 0.36 to 1.48) with subtle taper.
	mchmsAddTaperedBox(mp.brick, 0, 0.36, 0, shaftW+0.08, shaftD+0.08, shaftW+0.02, shaftD+0.02, 1.12)
	// Horizontal stone string course & drip ledge.
	mchmsAddBox(mp.stone, 0, 1.50, 0, shaftW+0.12, 0.08, shaftD+0.12)

	// Upper tapered brick shaft (y = 1.54 to 2.62).
	topW := shaftW - 0.06
	topD := shaftD - 0.06
	mchmsAddTaperedBox(mp.brick, 0, 1.54, 0, shaftW, shaftD, topW, topD, 1.08)

	// Recessed vertical brick pilasters on front/back faces.
	pilasterW := 0.13
	mchmsAddBox(mp.brick, -(topW*0.5 - pilasterW*0.4), 2.08, topD*0.5+0.015, pilasterW, 1.04, 0.04)
	mchmsAddBox(mp.brick, topW*0.5-pilasterW*0.4, 2.08, topD*0.5+0.015, pilasterW, 1.04, 0.04)
	mchmsAddBox(mp.brick, -(topW*0.5 - pilasterW*0.4), 2.08, -(topD*0.5 + 0.015), pilasterW, 1.04, 0.04)
	mchmsAddBox(mp.brick, topW*0.5-pilasterW*0.4, 2.08, -(topD*0.5 + 0.015), pilasterW, 1.04, 0.04)

	// Subtle weathered brick course projections and mortar joints driven by seed.
	for row := 0; row < 10; row++ {
		ry := 0.56 + float64(row)*0.20
		t := (ry - 0.36) / 2.26
		rowW := (shaftW+0.06)*(1.0-t) + topW*t
		rowD := (shaftD+0.06)*(1.0-t) + topD*t
		if row%3 == 1 {
			mchmsAddBox(mp.mortar, 0, ry-0.01, 0, rowW+0.012, 0.018, rowD+0.012)
		}
		for side := -1.0; side <= 1.0; side += 2.0 {
			for k := 0; k < 2; k++ {
				bx := rng.rangeFloat(-rowW*0.36, rowW*0.36)
				bw := rng.rangeFloat(0.14, 0.22)
				depthOut := rng.rangeFloat(0.012, 0.026)
				mchmsAddBox(mp.brick, bx, ry, side*(rowD*0.5+depthOut*0.5), bw, 0.075, depthOut)
			}
		}
	}

	// 3-tier stepped corbeled brick cornice crown.
	mchmsAddBox(mp.brick, 0, 2.66, 0, topW+0.08, 0.08, topD+0.08)
	mchmsAddBox(mp.brick, 0, 2.75, 0, topW+0.18, 0.10, topD+0.18)
	mchmsAddBox(mp.brick, 0, 2.86, 0, topW+0.26, 0.12, topD+0.26)
	// Weathered limestone coping cap and sloped mortar flaunching bed.
	mchmsAddBox(mp.stone, 0, 2.96, 0, topW+0.30, 0.08, topD+0.30)
	mchmsAddTaperedBox(mp.mortar, 0, 3.00, 0, topW+0.14, topD+0.14, topW-0.04, topD-0.08, 0.12)

	// Crowned terracotta clay flue pots with louvered rain cowls.
	spacing := 0.32
	startX := -0.5 * float64(potCount-1) * spacing
	for i := 0; i < potCount; i++ {
		px := startX + float64(i)*spacing
		potH := 0.56 + rng.rangeFloat(-0.03, 0.04)
		mchmsAddVictorianPot(mp, px, 3.08, 0, potH, rng)
	}
}

func mchmsAddVictorianPot(mp *mchmsParts, cx, baseY, cz, potH float64, rng *mchmsRNG) {
	// Fluted octagonal terracotta pot body using a multi-ring lathe profile.
	profile := [][2]float64{
		{0.118, 0.00},
		{0.122, 0.05},
		{0.106, 0.08},
		{0.098, potH * 0.45},
		{0.106, potH * 0.50},
		{0.094, potH * 0.55},
		{0.086, potH * 0.86},
		{0.108, potH * 0.94},
		{0.112, potH},
		{0.088, potH},
	}
	mchmsAddLathe(mp.terracotta, cx, baseY, cz, profile, 8)

	// Decorative Victorian scalloped crown teeth around the top lip.
	crownY := baseY + potH + 0.025
	for t := 0; t < 8; t++ {
		ang := float64(t) / 8.0 * 2.0 * math.Pi
		tx := cx + math.Cos(ang)*0.098
		tz := cz + math.Sin(ang)*0.098
		mchmsAddBoxRot(mp.terracotta, tx, crownY, tz, 0.042, 0.055, 0.024, 0, -ang, 0)
	}

	// Soot-darkened recessed inner flue throat.
	mchmsAddCylinder(mp.soot, cx, baseY+potH-0.08, cz, 0.072, 0.076, 0.22, 12)

	// Louvered rain cowl supported on 4 slim wrought-iron legs.
	cowlBaseY := baseY + potH + 0.01
	cowlTopY := cowlBaseY + 0.14
	for leg := 0; leg < 4; leg++ {
		ang := (float64(leg) + 0.5) / 4.0 * 2.0 * math.Pi
		lx := cx + math.Cos(ang)*0.082
		lz := cz + math.Sin(ang)*0.082
		mchmsAddCylinderBetween(mp.metal, lx, cowlBaseY, lz, lx, cowlTopY, lz, 0.008, 0.008, 6)
	}
	// Slatted louver ring and conical rain hood.
	mchmsAddCylinder(mp.terracotta, cx, cowlBaseY+0.075, cz, 0.118, 0.108, 0.036, 12)
	mchmsAddCylinder(mp.terracotta, cx, cowlTopY+0.015, cz, 0.135, 0.025, 0.072, 12)
	// Tiny weather cap finial with slight deterministic variation.
	mchmsAddSphere(mp.metal, cx, cowlTopY+0.055, cz, 0.016+rng.rangeFloat(0, 0.005), 0.016, 0.016, 6, 8)
}

// -----------------------------------------------------------------------------
// Style 2: Towering Industrial Brick Factory Smokestack
// -----------------------------------------------------------------------------

func mchmsBuildFactory(mp *mchmsParts, opts mchmsOptions, rng *mchmsRNG) {
	// Stepped square dressed-stone foundation pad & pedestal base (y = 0 to 2.25).
	mchmsAddBox(mp.stone, 0, 0.16, 0, 2.48, 0.32, 2.48)
	mchmsAddBox(mp.stone, 0, 0.44, 0, 2.24, 0.24, 2.24)
	mchmsAddBox(mp.brick, 0, 1.32, 0, 1.96, 1.52, 1.96)

	// Dressed-stone corner quoins on the square pedestal.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for q := 0; q < 5; q++ {
				qy := 0.70 + float64(q)*0.30
				qw := 0.28
				qd := 0.22
				if q%2 == 1 {
					qw, qd = qd, qw
				}
				mchmsAddBox(mp.stone, sx*(0.98-qw*0.42), qy, sz*(0.98-qd*0.42), qw, 0.22, qd)
			}
		}
	}

	// Cast-iron arched cleanout/flue inspection hatch on the +Z face of the pedestal.
	mchmsAddBox(mp.stone, 0, 1.18, 1.00, 0.78, 0.96, 0.12)
	mchmsAddBox(mp.soot, 0, 1.16, 1.01, 0.56, 0.76, 0.08)
	mchmsAddBox(mp.metal, 0, 1.16, 1.04, 0.62, 0.80, 0.05)
	// Iron hinge straps and locking bar.
	mchmsAddBox(mp.metal, -0.10, 1.38, 1.08, 0.44, 0.055, 0.03)
	mchmsAddBox(mp.metal, -0.10, 0.94, 1.08, 0.44, 0.055, 0.03)
	mchmsAddCylinderBetween(mp.metal, 0.18, 1.06, 1.09, 0.18, 1.26, 1.09, 0.022, 0.022, 8)

	// Beveled stone water-table cornice transitioning from square pedestal to shaft.
	mchmsAddTaperedBox(mp.stone, 0, 2.08, 0, 2.18, 2.18, 1.88, 1.88, 0.26)
	mchmsAddCylinder(mp.stone, 0, 2.46, 0, 1.02, 0.94, 0.24, 16)

	// Towering tapered industrial red-brick smokestack shaft (y = 2.58 to 11.20).
	const (
		shaftBotY = 2.58
		shaftTopY = 11.20
		rBot      = 0.92
		rTop      = 0.56
	)
	shaftH := shaftTopY - shaftBotY
	mchmsAddCylinder(mp.brick, 0, (shaftBotY+shaftTopY)*0.5, 0, rBot, rTop, shaftH, 16)

	// Helper for shaft radius at any height y.
	radiusAt := func(y float64) float64 {
		t := (y - shaftBotY) / shaftH
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return rBot*(1.0-t) + rTop*t
	}

	// Decorative mortar string rings and subtle weathered brick patches along the shaft.
	for i := 0; i < 4; i++ {
		my := 3.60 + float64(i)*2.10
		mr := radiusAt(my)
		mchmsAddCylinder(mp.mortar, 0, my, 0, mr+0.012, mr+0.012, 0.05, 16)
	}

	// Riveted black-iron tension hoops with turnbuckle clamping lugs.
	hoopYs := []float64{3.10, 4.45, 5.80, 7.15, 8.50, 9.85, 10.95}
	for _, hy := range hoopYs {
		hr := radiusAt(hy)
		mchmsAddCylinder(mp.metal, 0, hy, 0, hr+0.032, hr+0.032, 0.11, 20)
		mchmsAddRivetRingY(mp.metal, 0, hy, 0, hr+0.036, 16, 0.018, rng)
		// Bolted tension turnbuckle lugs on -Z side.
		mchmsAddBox(mp.metal, -0.05, hy, -(hr + 0.075), 0.04, 0.14, 0.10)
		mchmsAddBox(mp.metal, 0.05, hy, -(hr + 0.075), 0.04, 0.14, 0.10)
		mchmsAddCylinderBetween(mp.metal, -0.10, hy, -(hr + 0.085), 0.10, hy, -(hr + 0.085), 0.018, 0.018, 8)
	}

	// Corbeled brick crown head & iron coping ring (y = 11.20 to 11.96).
	mchmsAddCylinder(mp.brick, 0, 11.34, 0, rTop+0.04, rTop+0.12, 0.28, 16)
	mchmsAddCylinder(mp.brick, 0, 11.62, 0, rTop+0.18, rTop+0.20, 0.28, 16)
	mchmsAddCylinder(mp.stone, 0, 11.84, 0, rTop+0.24, rTop+0.22, 0.16, 16)
	mchmsAddTorusY(mp.metal, 0, 11.94, 0, rTop+0.12, 0.055, 20, 10)

	// Soot-darkened recessed flue throat at the summit.
	mchmsAddCylinder(mp.soot, 0, 11.72, 0, rTop*0.76, rTop*0.80, 0.56, 16)
	// Soot stain collar hugging the upper rim.
	mchmsAddCylinder(mp.soot, 0, 11.88, 0, rTop+0.15, rTop+0.15, 0.14, 16)

	// Exterior caged steel climbing ladder running up the +X face following the taper.
	ladBotY := 0.55
	ladTopY := 11.60
	ladOffset := 0.22
	ladHalfW := 0.19
	xAt := func(y float64) float64 {
		if y < shaftBotY {
			return 1.00 + ladOffset
		}
		return radiusAt(y) + ladOffset
	}
	// Twin steel side rails (lower vertical section on pedestal + tapered shaft section).
	for _, zSide := range []float64{-ladHalfW, ladHalfW} {
		mchmsAddCylinderBetween(mp.metal, xAt(ladBotY), ladBotY, zSide, xAt(shaftBotY), shaftBotY, zSide, 0.022, 0.022, 8)
		mchmsAddCylinderBetween(mp.metal, xAt(shaftBotY), shaftBotY, zSide, xAt(ladTopY), ladTopY, zSide, 0.022, 0.022, 8)
	}
	// Horizontal ladder rungs every 0.34 m.
	for ry := ladBotY + 0.20; ry <= ladTopY-0.12; ry += 0.34 {
		rx := xAt(ry)
		mchmsAddCylinderBetween(mp.metal, rx, ry, -ladHalfW, rx, ry, ladHalfW, 0.014, 0.014, 6)
	}
	// Wall stand-off brackets anchoring rails into the masonry.
	for by := 1.20; by <= 11.40; by += 1.45 {
		rx := xAt(by)
		wallX := rx - ladOffset - 0.04
		mchmsAddCylinderBetween(mp.metal, wallX, by, -ladHalfW, rx, by, -ladHalfW, 0.016, 0.016, 6)
		mchmsAddCylinderBetween(mp.metal, wallX, by, ladHalfW, rx, by, ladHalfW, 0.016, 0.016, 6)
	}
	// Safety cage hoops & vertical cage straps from y = 2.95 to 11.55.
	cageR := 0.32
	for cy := 2.95; cy <= 11.55; cy += 1.05 {
		cx := xAt(cy) + 0.14
		mchmsAddArcY(mp.metal, cx, cy, 0, cageR, 0.016, -math.Pi*0.62, math.Pi*0.62, 12, 6)
	}
	for _, ang := range []float64{-0.45 * math.Pi, -0.15 * math.Pi, 0.15 * math.Pi, 0.45 * math.Pi} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		x0 := xAt(2.95) + 0.14 + ca*cageR
		x1 := xAt(11.55) + 0.14 + ca*cageR
		z0 := sa * cageR
		mchmsAddCylinderBetween(mp.metal, x0, 2.95, z0, x1, 11.55, z0, 0.012, 0.012, 6)
	}

	// Lightning arrestor spire & grounding conductor along -X side.
	rodX := -(rTop + 0.16)
	mchmsAddCylinder(mp.metal, rodX, 12.42, 0, 0.026, 0.008, 1.05, 8)
	mchmsAddSphere(mp.metal, rodX, 12.96, 0, 0.026, 0.026, 0.026, 6, 8)
	mchmsAddCylinderBetween(mp.metal, -(rBot + 0.06), shaftBotY, 0, -(rTop + 0.16), 11.88, 0, 0.012, 0.012, 6)
	mchmsAddCylinderBetween(mp.metal, -1.04, 0.12, 0, -(rBot + 0.06), shaftBotY, 0, 0.012, 0.012, 6)

	// 4 Aviation obstruction warning beacons cantilevered around the upper crown.
	beaconY := 11.42
	beaconR := rTop + 0.34
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		inX, inZ := ca*(rTop+0.08), sa*(rTop+0.08)
		bx, bz := ca*beaconR, sa*beaconR
		// Cantilever arm & junction housing.
		mchmsAddCylinderBetween(mp.metal, inX, beaconY, inZ, bx, beaconY, bz, 0.022, 0.020, 8)
		mchmsAddCylinder(mp.metal, bx, beaconY+0.04, bz, 0.068, 0.062, 0.08, 10)
		// Glowing red Fresnel beacon dome (controlled by -lit).
		mchmsAddSphere(mp.glow, bx, beaconY+0.13, bz, 0.065, 0.090, 0.065, 8, 12)
		// Protective wire guard ring.
		mchmsAddTorusY(mp.metal, bx, beaconY+0.12, bz, 0.082, 0.010, 12, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Rugged Cobblestone Cabin Hearth Chimney
// -----------------------------------------------------------------------------

func mchmsBuildStone(mp *mchmsParts, opts mchmsOptions, rng *mchmsRNG) {
	// Broad hearth foundation slab & raised front hearth apron resting at y = 0.
	mchmsAddBox(mp.stone, 0, 0.09, 0, 2.24, 0.18, 1.38)
	mchmsAddBox(mp.slate, 0, 0.19, 0.56, 1.92, 0.06, 0.56)

	// Lower hearth body (y = 0.18 to 1.88) constructed around a recessed firebox cavity on +Z.
	// Back wall of firebox.
	mchmsAddBox(mp.stone, 0, 1.03, -0.22, 2.08, 1.70, 0.72)
	// Left & right thick stone firebox cheeks framing the hearth opening.
	mchmsAddBox(mp.stone, -0.74, 0.86, 0.34, 0.60, 1.36, 0.44)
	mchmsAddBox(mp.stone, 0.74, 0.86, 0.34, 0.60, 1.36, 0.44)
	// Stone lintel breast above the firebox opening.
	mchmsAddBox(mp.stone, 0, 1.66, 0.34, 2.08, 0.44, 0.44)
	// Mortar joints along the firebox face.
	mchmsAddBox(mp.mortar, 0, 1.44, 0.34, 2.06, 0.03, 0.45)

	// Recessed soot-darkened firebox interior, wrought-iron grate, logs & glowing embers.
	mchmsAddBox(mp.soot, 0, 0.82, 0.16, 0.88, 1.12, 0.10)
	mchmsAddBox(mp.soot, -0.43, 0.82, 0.34, 0.06, 1.12, 0.36)
	mchmsAddBox(mp.soot, 0.43, 0.82, 0.34, 0.06, 1.12, 0.36)
	mchmsAddBox(mp.soot, 0, 1.36, 0.34, 0.90, 0.08, 0.38)
	// Wrought-iron fireplace grate & andirons.
	mchmsAddBox(mp.metal, 0, 0.28, 0.34, 0.72, 0.04, 0.30)
	for i := -3; i <= 3; i++ {
		gx := float64(i) * 0.10
		mchmsAddCylinderBetween(mp.metal, gx, 0.28, 0.22, gx, 0.28, 0.48, 0.012, 0.012, 6)
	}
	for _, ax := range []float64{-0.32, 0.32} {
		mchmsAddCylinder(mp.metal, ax, 0.36, 0.46, 0.022, 0.018, 0.26, 8)
		mchmsAddSphere(mp.metal, ax, 0.51, 0.46, 0.032, 0.032, 0.032, 6, 8)
	}
	// Charred firewood logs resting on the grate.
	mchmsAddCylinderBetween(mp.timber, -0.28, 0.35, 0.30, 0.26, 0.42, 0.38, 0.048, 0.044, 8)
	mchmsAddCylinderBetween(mp.timber, -0.22, 0.43, 0.38, 0.28, 0.34, 0.28, 0.042, 0.046, 8)
	mchmsAddCylinderBetween(mp.timber, -0.16, 0.48, 0.32, 0.18, 0.46, 0.35, 0.038, 0.036, 8)
	// Glowing hearth ember coal bed under and between the logs (controlled by -lit).
	for i := 0; i < 16; i++ {
		ex := rng.rangeFloat(-0.28, 0.28)
		ey := rng.rangeFloat(0.29, 0.38)
		ez := rng.rangeFloat(0.24, 0.42)
		rx := rng.rangeFloat(0.035, 0.062)
		ry := rng.rangeFloat(0.022, 0.040)
		rz := rng.rangeFloat(0.035, 0.060)
		mchmsAddSphere(mp.glow, ex, ey, ez, rx, ry, rz, 5, 7)
	}

	// Heavy rough-hewn timber mantle shelf with 3 carved corbel brackets & iron straps.
	mchmsAddBox(mp.timber, 0, 1.66, 0.68, 2.22, 0.16, 0.34)
	for _, bx := range []float64{-0.82, 0.0, 0.82} {
		mchmsAddBox(mp.timber, bx, 1.48, 0.62, 0.14, 0.22, 0.22)
		mchmsAddBoxRot(mp.timber, bx, 1.44, 0.64, 0.13, 0.20, 0.16, -0.45, 0, 0)
	}
	for _, sx := range []float64{-0.96, 0.96} {
		mchmsAddBox(mp.metal, sx, 1.66, 0.69, 0.05, 0.17, 0.35)
	}

	// Wide shoulder step-back transition (y = 1.88 to 2.74) with sloped slate weather-wash caps.
	mchmsAddTaperedBox(mp.stone, 0, 1.88, -0.04, 2.04, 1.06, 1.24, 0.96, 0.86)
	mchmsAddBoxRot(mp.slate, -0.82, 2.34, -0.04, 0.64, 0.06, 1.12, 0, 0, 0.78)
	mchmsAddBoxRot(mp.slate, 0.82, 2.34, -0.04, 0.64, 0.06, 1.12, 0, 0, -0.78)

	// Upper tapered stone flue shaft (y = 2.74 to 4.52).
	mchmsAddTaperedBox(mp.stone, 0, 2.74, -0.04, 1.22, 0.94, 0.98, 0.82, 1.78)
	// Recessed mortar courses along the upper stack.
	for _, my := range []float64{3.12, 3.62, 4.12} {
		t := (my - 2.74) / 1.78
		mw := 1.22*(1.0-t) + 0.98*t
		md := 0.94*(1.0-t) + 0.82*t
		mchmsAddBox(mp.mortar, 0, my, -0.04, mw+0.02, 0.03, md+0.02)
	}

	// Seed-varied river-cobble stone cladding across the lower body, shoulders, and upper stack.
	mchmsAddCobbleCladding(mp.stone, rng)

	// Corbeled stone crown collar & soot-darkened recessed flue throat (y = 4.52 to 4.76).
	mchmsAddBox(mp.stone, 0, 4.58, -0.04, 1.14, 0.12, 0.96)
	mchmsAddBox(mp.stone, 0, 4.70, -0.04, 1.24, 0.12, 1.06)
	mchmsAddBox(mp.mortar, 0, 4.78, -0.04, 1.08, 0.06, 0.90)
	mchmsAddBox(mp.soot, 0, 4.72, -0.04, 0.66, 0.24, 0.50)

	// 4 corner stone/iron piers supporting a pitched double-sloped slate rain cap.
	pierH := 0.34
	pierBaseY := 4.76
	for _, px := range []float64{-0.42, 0.42} {
		for _, pz := range []float64{-0.36, 0.28} {
			mchmsAddBox(mp.stone, px, pierBaseY+pierH*0.5, pz, 0.14, pierH, 0.14)
		}
	}
	// Spark-arrestor horizontal iron mesh bars between piers.
	for _, barY := range []float64{4.86, 4.96, 5.05} {
		mchmsAddCylinderBetween(mp.metal, -0.42, barY, 0.28, 0.42, barY, 0.28, 0.009, 0.009, 6)
		mchmsAddCylinderBetween(mp.metal, -0.42, barY, -0.36, 0.42, barY, -0.36, 0.009, 0.009, 6)
		mchmsAddCylinderBetween(mp.metal, -0.42, barY, -0.36, -0.42, barY, 0.28, 0.009, 0.009, 6)
		mchmsAddCylinderBetween(mp.metal, 0.42, barY, -0.36, 0.42, barY, 0.28, 0.009, 0.009, 6)
	}
	// Sloped slate gable rain cap & ridge cap.
	capY := pierBaseY + pierH + 0.12
	mchmsAddBoxRot(mp.slate, 0, capY, 0.18, 1.32, 0.06, 0.64, 0.36, 0, 0)
	mchmsAddBoxRot(mp.slate, 0, capY, -0.26, 1.32, 0.06, 0.64, -0.36, 0, 0)
	mchmsAddBox(mp.slate, 0, capY+0.13, -0.04, 1.34, 0.07, 0.12)
}

func mchmsAddCobbleCladding(sm *mchmsSubmesh, rng *mchmsRNG) {
	// Lower firebox cheeks (+Z, -Z, +/-X).
	for row := 0; row < 5; row++ {
		cy := 0.34 + float64(row)*0.29
		// Front left and right cheeks.
		for _, side := range []float64{-1, 1} {
			cx := side * rng.rangeFloat(0.62, 0.92)
			mchmsAddSphere(sm, cx, cy, 0.56, rng.rangeFloat(0.11, 0.16), rng.rangeFloat(0.09, 0.13), rng.rangeFloat(0.06, 0.10), 5, 7)
		}
		// Side faces (+/-X) on lower mass.
		for _, side := range []float64{-1, 1} {
			for k := 0; k < 3; k++ {
				cz := -0.44 + float64(k)*0.36 + rng.rangeFloat(-0.06, 0.06)
				mchmsAddSphere(sm, side*1.04, cy, cz, rng.rangeFloat(0.06, 0.10), rng.rangeFloat(0.09, 0.13), rng.rangeFloat(0.12, 0.17), 5, 7)
			}
		}
		// Rear face (-Z).
		for k := 0; k < 4; k++ {
			cx := -0.78 + float64(k)*0.52 + rng.rangeFloat(-0.08, 0.08)
			mchmsAddSphere(sm, cx, cy, -0.58, rng.rangeFloat(0.13, 0.19), rng.rangeFloat(0.09, 0.13), rng.rangeFloat(0.06, 0.10), 5, 7)
		}
	}

	// Upper tapered stone shaft cobbles (y = 2.86 to 4.44).
	for row := 0; row < 6; row++ {
		cy := 2.88 + float64(row)*0.28
		t := (cy - 2.74) / 1.78
		hw := (1.22*(1.0-t) + 0.98*t) * 0.5
		hd := (0.94*(1.0-t) + 0.82*t) * 0.5
		for _, sz := range []float64{-1, 1} {
			for k := 0; k < 3; k++ {
				cx := -hw*0.65 + float64(k)*hw*0.65 + rng.rangeFloat(-0.05, 0.05)
				mchmsAddSphere(sm, cx, cy, -0.04+sz*hd, rng.rangeFloat(0.10, 0.15), rng.rangeFloat(0.08, 0.11), rng.rangeFloat(0.05, 0.08), 5, 7)
			}
		}
		for _, sx := range []float64{-1, 1} {
			for k := 0; k < 2; k++ {
				cz := -0.04 - hd*0.42 + float64(k)*hd*0.84 + rng.rangeFloat(-0.05, 0.05)
				mchmsAddSphere(sm, sx*hw, cy, cz, rng.rangeFloat(0.05, 0.08), rng.rangeFloat(0.08, 0.11), rng.rangeFloat(0.10, 0.15), 5, 7)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mchmsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mchmsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mchmsNormalize3(nx, ny, nz)
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mchmsSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mchmsSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func mchmsAddBox(sm *mchmsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	a := sm.addVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := sm.addVertex(x1, y0, z1, 0, 0, 1, 1, 0)
	c := sm.addVertex(x1, y1, z1, 0, 0, 1, 1, 1)
	d := sm.addVertex(x0, y1, z1, 0, 0, 1, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Z back
	a = sm.addVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = sm.addVertex(x0, y0, z0, 0, 0, -1, 1, 0)
	c = sm.addVertex(x0, y1, z0, 0, 0, -1, 1, 1)
	d = sm.addVertex(x1, y1, z0, 0, 0, -1, 0, 1)
	sm.addQuad(a, b, c, d)

	// +X right
	a = sm.addVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = sm.addVertex(x1, y0, z0, 1, 0, 0, 1, 0)
	c = sm.addVertex(x1, y1, z0, 1, 0, 0, 1, 1)
	d = sm.addVertex(x1, y1, z1, 1, 0, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// -X left
	a = sm.addVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = sm.addVertex(x0, y0, z1, -1, 0, 0, 1, 0)
	c = sm.addVertex(x0, y1, z1, -1, 0, 0, 1, 1)
	d = sm.addVertex(x0, y1, z0, -1, 0, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// +Y top
	a = sm.addVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = sm.addVertex(x1, y1, z1, 0, 1, 0, 1, 0)
	c = sm.addVertex(x1, y1, z0, 0, 1, 0, 1, 1)
	d = sm.addVertex(x0, y1, z0, 0, 1, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Y bottom
	a = sm.addVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = sm.addVertex(x1, y0, z0, 0, -1, 0, 1, 0)
	c = sm.addVertex(x1, y0, z1, 0, -1, 0, 1, 1)
	d = sm.addVertex(x0, y0, z1, 0, -1, 0, 0, 1)
	sm.addQuad(a, b, c, d)
}

func mchmsAddBoxRot(sm *mchmsSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	start := len(sm.positions)
	mchmsAddBox(sm, 0, 0, 0, sx, sy, sz)
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px, py, pz := mchmsRotateXYZ(float64(p.X), float64(p.Y), float64(p.Z), rx, ry, rz)
		nx, ny, nz := mchmsRotateXYZ(float64(n.X), float64(n.Y), float64(n.Z), rx, ry, rz)
		nx, ny, nz = mchmsNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(cx + px), Y: float32(cy + py), Z: float32(cz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

// mchmsAddTaperedBox creates a closed rectangular frustum starting at baseY and rising by height.
func mchmsAddTaperedBox(sm *mchmsSubmesh, cx, baseY, cz, botW, botD, topW, topD, height float64) {
	y0, y1 := baseY, baseY+height
	bx0, bx1 := cx-botW*0.5, cx+botW*0.5
	bz0, bz1 := cz-botD*0.5, cz+botD*0.5
	tx0, tx1 := cx-topW*0.5, cx+topW*0.5
	tz0, tz1 := cz-topD*0.5, cz+topD*0.5

	slopeZ := (botD - topD) * 0.5 / math.Max(1e-6, height)
	slopeX := (botW - topW) * 0.5 / math.Max(1e-6, height)

	// +Z front
	nx, ny, nz := mchmsNormalize3(0, slopeZ, 1)
	a := sm.addVertex(bx0, y0, bz1, nx, ny, nz, 0, 0)
	b := sm.addVertex(bx1, y0, bz1, nx, ny, nz, 1, 0)
	c := sm.addVertex(tx1, y1, tz1, nx, ny, nz, 1, 1)
	d := sm.addVertex(tx0, y1, tz1, nx, ny, nz, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Z back
	nx, ny, nz = mchmsNormalize3(0, slopeZ, -1)
	a = sm.addVertex(bx1, y0, bz0, nx, ny, nz, 0, 0)
	b = sm.addVertex(bx0, y0, bz0, nx, ny, nz, 1, 0)
	c = sm.addVertex(tx0, y1, tz0, nx, ny, nz, 1, 1)
	d = sm.addVertex(tx1, y1, tz0, nx, ny, nz, 0, 1)
	sm.addQuad(a, b, c, d)

	// +X right
	nx, ny, nz = mchmsNormalize3(1, slopeX, 0)
	a = sm.addVertex(bx1, y0, bz1, nx, ny, nz, 0, 0)
	b = sm.addVertex(bx1, y0, bz0, nx, ny, nz, 1, 0)
	c = sm.addVertex(tx1, y1, tz0, nx, ny, nz, 1, 1)
	d = sm.addVertex(tx1, y1, tz1, nx, ny, nz, 0, 1)
	sm.addQuad(a, b, c, d)

	// -X left
	nx, ny, nz = mchmsNormalize3(-1, slopeX, 0)
	a = sm.addVertex(bx0, y0, bz0, nx, ny, nz, 0, 0)
	b = sm.addVertex(bx0, y0, bz1, nx, ny, nz, 1, 0)
	c = sm.addVertex(tx0, y1, tz1, nx, ny, nz, 1, 1)
	d = sm.addVertex(tx0, y1, tz0, nx, ny, nz, 0, 1)
	sm.addQuad(a, b, c, d)

	// +Y top
	a = sm.addVertex(tx0, y1, tz1, 0, 1, 0, 0, 0)
	b = sm.addVertex(tx1, y1, tz1, 0, 1, 0, 1, 0)
	c = sm.addVertex(tx1, y1, tz0, 0, 1, 0, 1, 1)
	d = sm.addVertex(tx0, y1, tz0, 0, 1, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Y bottom
	a = sm.addVertex(bx0, y0, bz0, 0, -1, 0, 0, 0)
	b = sm.addVertex(bx1, y0, bz0, 0, -1, 0, 1, 0)
	c = sm.addVertex(bx1, y0, bz1, 0, -1, 0, 1, 1)
	d = sm.addVertex(bx0, y0, bz1, 0, -1, 0, 0, 1)
	sm.addQuad(a, b, c, d)
}

func mchmsAddCylinder(sm *mchmsSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / math.Max(1e-6, height)

	botRing := make([]uint32, segs+1)
	topRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mchmsNormalize3(ca, slope, sa)
		botRing[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, nx, ny, nz, u, 0)
		topRing[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(botRing[i], topRing[i], topRing[i+1], botRing[i+1])
	}

	// Top cap (+Y).
	topCenter := sm.addVertex(cx, cy+hy, cz, 0, 1, 0, 0.5, 0.5)
	topCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topCap[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(topCenter, topCap[next], topCap[i])
	}

	// Bottom cap (-Y).
	botCenter := sm.addVertex(cx, cy-hy, cz, 0, -1, 0, 0.5, 0.5)
	botCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botCap[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(botCenter, botCap[i], botCap[next])
	}
}

func mchmsAddCylinderBetween(sm *mchmsSubmesh, ax, ay, az, bx, by, bz, rBot, rTop float64, segs int) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	var rx, ry, rz float64
	if math.Abs(uy) < 0.95 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	tx, ty, tz := mchmsCross(rx, ry, rz, ux, uy, uz)
	tx, ty, tz = mchmsNormalize3(tx, ty, tz)
	vx, vy, vz := mchmsCross(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = mchmsNormalize3(vx, vy, vz)

	start := len(sm.positions)
	mchmsAddCylinder(sm, 0, 0, 0, rBot, rTop, length, segs)
	mx, my, mz := (ax+bx)*0.5, (ay+by)*0.5, (az+bz)*0.5
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px := float64(p.X)*tx + float64(p.Y)*ux + float64(p.Z)*vx
		py := float64(p.X)*ty + float64(p.Y)*uy + float64(p.Z)*vy
		pz := float64(p.X)*tz + float64(p.Y)*uz + float64(p.Z)*vz
		nx := float64(n.X)*tx + float64(n.Y)*ux + float64(n.Z)*vx
		ny := float64(n.X)*ty + float64(n.Y)*uy + float64(n.Z)*vy
		nz := float64(n.X)*tz + float64(n.Y)*uz + float64(n.Z)*vz
		nx, ny, nz = mchmsNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(mx + px), Y: float32(my + py), Z: float32(mz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mchmsAddLathe(sm *mchmsSubmesh, cx, baseY, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nRings := len(profile)
	rings := make([][]uint32, nRings)
	for r := 0; r < nRings; r++ {
		rad, py := profile[r][0], profile[r][1]
		var dr, dy float64
		if r == 0 {
			dr = profile[1][0] - rad
			dy = profile[1][1] - py
		} else if r == nRings-1 {
			dr = rad - profile[r-1][0]
			dy = py - profile[r-1][1]
		} else {
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		v := float64(r) / float64(nRings-1)
		rings[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Outward normal perpendicular to tangent (dr, dy) in radial-Y plane.
			nx, ny, nz := mchmsNormalize3(ca*dy, -dr, sa*dy)
			rings[r][s] = sm.addVertex(cx+ca*rad, baseY+py, cz+sa*rad, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < nRings-1; r++ {
		for s := 0; s < segs; s++ {
			sm.addQuad(rings[r][s], rings[r+1][s], rings[r+1][s+1], rings[r][s+1])
		}
	}
}

func mchmsAddSphere(sm *mchmsSubmesh, cx, cy, cz, rx, ry, rz float64, rings, slices int) {
	if rings < 3 {
		rings = 3
	}
	if slices < 4 {
		slices = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(slices + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= slices; s++ {
			u := float64(s) / float64(slices)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			sm.addVertex(px, py, pz, nx/math.Max(1e-6, rx), ny/math.Max(1e-6, ry), nz/math.Max(1e-6, rz), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < slices; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				sm.addTri(a, b, c)
			}
			if r < rings-1 {
				sm.addTri(b, d, c)
			}
		}
	}
}

func mchmsAddTorusY(sm *mchmsSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	mchmsAddArcY(sm, cx, cy, cz, majorR, minorR, 0, 2.0*math.Pi, majorSegs, minorSegs)
}

func mchmsAddArcY(sm *mchmsSubmesh, cx, cy, cz, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 4 {
		majorSegs = 4
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := startAng + u*(endAng-startAng)
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + minorR*sp
			pz := cz + rr*st
			nx, ny, nz := cp*ct, sp, cp*st
			sm.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.addQuad(a, b, d, c)
		}
	}
}

func mchmsAddRivetRingY(sm *mchmsSubmesh, cx, cy, cz, radius float64, count int, rivetR float64, rng *mchmsRNG) {
	offset := rng.rangeFloat(0, 2.0*math.Pi/float64(count))
	for i := 0; i < count; i++ {
		ang := offset + float64(i)/float64(count)*2.0*math.Pi
		rx := cx + math.Cos(ang)*radius
		rz := cz + math.Sin(ang)*radius
		mchmsAddSphere(sm, rx, cy, rz, rivetR, rivetR, rivetR, 4, 6)
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers
// -----------------------------------------------------------------------------

type mchmsRNG struct {
	state uint64
}

func mchmsNewRNG(seed int64) *mchmsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mchmsRNG{state: s}
}

func (r *mchmsRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mchmsRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mchmsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mchmsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchmsCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mchmsRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mchmsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchmsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mchmsSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mchmsHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mchmsSRGBToLinear(float64(r) / 255.0),
		mchmsSRGBToLinear(float64(g) / 255.0),
		mchmsSRGBToLinear(float64(b) / 255.0),
	}
}

func mchmsVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: a,
	}
}

func mchmsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshchimneystack-*.tmp")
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
