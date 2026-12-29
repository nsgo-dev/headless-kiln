package meshhi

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshhitchingpostCommand = &clikit.Command{
	Name:    "meshhitchingpost",
	Summary: "Generate procedural hitching post prop GLBs (western saloon rail and water trough, victorian cast-iron horse-head post, and medieval tavern tether post)",
	Define:  mhtpDefine,
}

const (
	mhtpDefaultStyle = "western"
	mhtpDefaultSeed  = int64(1)
	mhtpMinWidth     = 0.30
	mhtpMaxWidth     = 6.00
	mhtpMinDepth     = 0.30
	mhtpMaxDepth     = 4.00
	mhtpMinHeight    = 0.50
	mhtpMaxHeight    = 3.50
)

type mhtpOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Trough  bool
	Reins   bool
	Lantern bool
	Seed    int64
}

type mhtpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Trough    bool       `json:"trough"`
	Reins     bool       `json:"reins"`
	Lantern   bool       `json:"lantern"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhtpResult struct {
	clikit.Result
	mhtpReport
}

func mhtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		trough  bool
		reins   bool
		lantern bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhtpDefaultStyle, "hitching post `style`: western, victorian, or tavern")
	fs.Float64Var(&width, "width", 0, "overall prop `width` in meters (0 uses style default; 0.30..6.00)")
	fs.Float64Var(&depth, "depth", 0, "overall footprint `depth` in meters (0 uses style default; 0.30..4.00)")
	fs.Float64Var(&height, "height", 0, "main post/rail `height` in meters (0 uses style default; 0.50..3.50)")
	fs.BoolVar(&trough, "trough", false, "include iron-banded wooden horse watering trough with translucent water (default true for western)")
	fs.BoolVar(&reins, "reins", true, "include draped coiled braided hemp/leather tether reins")
	fs.BoolVar(&lantern, "lantern", false, "include wrought-iron bracket and hanging emissive lantern (default true for tavern)")
	fs.Int64Var(&seed, "seed", mhtpDefaultSeed, "deterministic PRNG `seed` for weathered timber, stone, and rope variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hitchingpost takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hitchingpost needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhtpValidStyle(style) {
			return clikit.Usagef("-style must be western, victorian, or tavern, got %q", style)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < mhtpMinWidth || width > mhtpMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mhtpMinWidth, mhtpMaxWidth, width)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mhtpMinDepth || depth > mhtpMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mhtpMinDepth, mhtpMaxDepth, depth)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < mhtpMinHeight || height > mhtpMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mhtpMinHeight, mhtpMaxHeight, height)
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		resolvedTrough := trough
		if !setFlags["trough"] && style == "western" {
			resolvedTrough = true
		}
		resolvedLantern := lantern
		if !setFlags["lantern"] && style == "tavern" {
			resolvedLantern = true
		}

		opts := mhtpOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Trough:  resolvedTrough,
			Reins:   reins,
			Lantern: resolvedLantern,
			Seed:    seed,
		}

		rep, err := mhtpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhtpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhitchingpost"},
			mhtpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, trough=%t, reins=%t, lantern=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Trough, rep.Reins, rep.Lantern, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhtpValidStyle(style string) bool {
	switch style {
	case "western", "victorian", "tavern":
		return true
	default:
		return false
	}
}

func mhtpStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "victorian":
		return 0.48, 0.48, 1.28
	case "tavern":
		return 1.55, 1.05, 2.20
	default: // western
		return 2.60, 1.15, 1.05
	}
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mhtpPalette struct {
	timberColor [3]float64
	timberRough float32
	ironColor   [3]float64
	ironRough   float32
	ironMetal   float32
	brassColor  [3]float64
	brassRough  float32
	brassMetal  float32
	stoneColor  [3]float64
	stoneRough  float32
	ropeColor   [3]float64
	ropeRough   float32
	waterColor  [4]float64
	waterRough  float32
	glowColor   [3]float64
	glowEmit    [3]float32
}

func mhtpPaletteForStyle(style string) mhtpPalette {
	switch style {
	case "victorian":
		return mhtpPalette{
			timberColor: mhtpHexRGB("#6d5239"),
			timberRough: 0.78,
			ironColor:   mhtpHexRGB("#1c1e22"),
			ironRough:   0.38,
			ironMetal:   0.86,
			brassColor:  mhtpHexRGB("#c89d42"),
			brassRough:  0.26,
			brassMetal:  0.92,
			stoneColor:  mhtpHexRGB("#8b8d8e"),
			stoneRough:  0.84,
			ropeColor:   mhtpHexRGB("#5e3a22"),
			ropeRough:   0.74,
			waterColor:  [4]float64{0.10, 0.28, 0.30, 0.62},
			waterRough:  0.08,
			glowColor:   mhtpHexRGB("#ffd07a"),
			glowEmit:    [3]float32{2.6, 1.75, 0.68},
		}
	case "tavern":
		return mhtpPalette{
			timberColor: mhtpHexRGB("#4f3825"),
			timberRough: 0.84,
			ironColor:   mhtpHexRGB("#2a292b"),
			ironRough:   0.56,
			ironMetal:   0.82,
			brassColor:  mhtpHexRGB("#b58938"),
			brassRough:  0.32,
			brassMetal:  0.88,
			stoneColor:  mhtpHexRGB("#7a756c"),
			stoneRough:  0.88,
			ropeColor:   mhtpHexRGB("#9e8259"),
			ropeRough:   0.88,
			waterColor:  [4]float64{0.11, 0.26, 0.25, 0.64},
			waterRough:  0.10,
			glowColor:   mhtpHexRGB("#ffc862"),
			glowEmit:    [3]float32{2.8, 1.70, 0.55},
		}
	default: // western
		return mhtpPalette{
			timberColor: mhtpHexRGB("#8a6e52"),
			timberRough: 0.86,
			ironColor:   mhtpHexRGB("#2f2c2a"),
			ironRough:   0.60,
			ironMetal:   0.80,
			brassColor:  mhtpHexRGB("#b88d3a"),
			brassRough:  0.30,
			brassMetal:  0.88,
			stoneColor:  mhtpHexRGB("#8c7c68"),
			stoneRough:  0.90,
			ropeColor:   mhtpHexRGB("#a98b60"),
			ropeRough:   0.88,
			waterColor:  [4]float64{0.12, 0.30, 0.29, 0.62},
			waterRough:  0.08,
			glowColor:   mhtpHexRGB("#ffcb6b"),
			glowEmit:    [3]float32{2.6, 1.65, 0.58},
		}
	}
}

// -----------------------------------------------------------------------------
// Model Assembly & GLB Export
// -----------------------------------------------------------------------------

type mhtpBuckets struct {
	timber *mhtpSubmesh
	iron   *mhtpSubmesh
	brass  *mhtpSubmesh
	stone  *mhtpSubmesh
	rope   *mhtpSubmesh
	water  *mhtpSubmesh
	glow   *mhtpSubmesh
}

func mhtpNewBuckets() *mhtpBuckets {
	return &mhtpBuckets{
		timber: &mhtpSubmesh{},
		iron:   &mhtpSubmesh{},
		brass:  &mhtpSubmesh{},
		stone:  &mhtpSubmesh{},
		rope:   &mhtpSubmesh{},
		water:  &mhtpSubmesh{},
		glow:   &mhtpSubmesh{},
	}
}

func (b *mhtpBuckets) all() []*mhtpSubmesh {
	return []*mhtpSubmesh{b.timber, b.iron, b.brass, b.stone, b.rope, b.water, b.glow}
}

func mhtpBuildModel(opts mhtpOptions) (*scenemodel.Built, mhtpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mhtpDefaultStyle
	}
	if !mhtpValidStyle(style) {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mhtpStyleDefaults(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mhtpMinWidth || width > mhtpMaxWidth {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: width out of range [%v, %v]: %v", mhtpMinWidth, mhtpMaxWidth, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mhtpMinDepth || depth > mhtpMaxDepth {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: depth out of range [%v, %v]: %v", mhtpMinDepth, mhtpMaxDepth, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mhtpMinHeight || height > mhtpMaxHeight {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: height out of range [%v, %v]: %v", mhtpMinHeight, mhtpMaxHeight, height)
	}

	b := mhtpNewBuckets()
	rng := mhtpNewRNG(opts.Seed)

	switch style {
	case "western":
		mhtpBuildWestern(b, rng, width, depth, height, opts.Trough, opts.Reins, opts.Lantern)
	case "victorian":
		mhtpBuildVictorian(b, rng, width, depth, height, opts.Trough, opts.Reins, opts.Lantern)
	case "tavern":
		mhtpBuildTavern(b, rng, width, depth, height, opts.Trough, opts.Reins, opts.Lantern)
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, m := range b.all() {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: style %q produced no geometry", style)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range b.all() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mhtpPaletteForStyle(style)

	type mhtpSlot struct {
		name string
		mesh *mhtpSubmesh
		mat  scenemodel.Material
	}

	slots := []mhtpSlot{
		{
			name: "hitching_timber",
			mesh: b.timber,
			mat: scenemodel.Material{
				Name:      "hitching_timber",
				BaseColor: math3d.Vec4{X: float32(pal.timberColor[0]), Y: float32(pal.timberColor[1]), Z: float32(pal.timberColor[2]), W: 1.0},
				Roughness: pal.timberRough,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "hitching_iron",
			mesh: b.iron,
			mat: scenemodel.Material{
				Name:      "hitching_iron",
				BaseColor: math3d.Vec4{X: float32(pal.ironColor[0]), Y: float32(pal.ironColor[1]), Z: float32(pal.ironColor[2]), W: 1.0},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "hitching_brass",
			mesh: b.brass,
			mat: scenemodel.Material{
				Name:      "hitching_brass",
				BaseColor: math3d.Vec4{X: float32(pal.brassColor[0]), Y: float32(pal.brassColor[1]), Z: float32(pal.brassColor[2]), W: 1.0},
				Roughness: pal.brassRough,
				Metallic:  pal.brassMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "hitching_stone",
			mesh: b.stone,
			mat: scenemodel.Material{
				Name:      "hitching_stone",
				BaseColor: math3d.Vec4{X: float32(pal.stoneColor[0]), Y: float32(pal.stoneColor[1]), Z: float32(pal.stoneColor[2]), W: 1.0},
				Roughness: pal.stoneRough,
				Metallic:  0.03,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "hitching_rope",
			mesh: b.rope,
			mat: scenemodel.Material{
				Name:      "hitching_rope",
				BaseColor: math3d.Vec4{X: float32(pal.ropeColor[0]), Y: float32(pal.ropeColor[1]), Z: float32(pal.ropeColor[2]), W: 1.0},
				Roughness: pal.ropeRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "hitching_water",
			mesh: b.water,
			mat: scenemodel.Material{
				Name:        "hitching_water",
				BaseColor:   math3d.Vec4{X: float32(pal.waterColor[0]), Y: float32(pal.waterColor[1]), Z: float32(pal.waterColor[2]), W: float32(pal.waterColor[3])},
				Roughness:   pal.waterRough,
				Metallic:    0.02,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			name: "hitching_lantern_glow",
			mesh: b.glow,
			mat: scenemodel.Material{
				Name:      "hitching_lantern_glow",
				BaseColor: math3d.Vec4{X: float32(pal.glowColor[0]), Y: float32(pal.glowColor[1]), Z: float32(pal.glowColor[2]), W: 1.0},
				Roughness: 0.18,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: pal.glowEmit[0], Y: pal.glowEmit[1], Z: pal.glowEmit[2]},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		for _, v := range sl.mesh.positions {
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
		matNames = append(matNames, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hitchingpost")
	if err := root.AddChild(node); err != nil {
		return nil, mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hitchingpost": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hitchingpost",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mhtpReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Trough:    opts.Trough,
		Reins:     opts.Reins,
		Lantern:   opts.Lantern,
		Seed:      opts.Seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhtpCleanVec3(bMin),
		BoundsMax: mhtpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhtpWriteGLB(outPath string, opts mhtpOptions) (mhtpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhtpReport{}, errors.New("gen mesh hitchingpost: output path is required")
	}

	built, rep, err := mhtpBuildModel(opts)
	if err != nil {
		return mhtpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: mkdir: %w", err)
	}
	if err := mhtpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhtpReport{}, fmt.Errorf("gen mesh hitchingpost: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Western — Old West Saloon Hitching Rail & Water Trough
// -----------------------------------------------------------------------------

func mhtpBuildWestern(b *mhtpBuckets, rng *mhtpRNG, width, depth, height float64, withTrough, withReins, withLantern bool) {
	railZ := 0.0
	if withTrough {
		railZ = depth * 0.22
	}

	postSpan := width * 0.72
	halfSpan := postSpan * 0.5
	postThick := mhtpClamp(height*0.135, 0.10, 0.20)
	railThick := postThick * 0.86
	railY := height - railThick*0.5

	// Twin weathered vertical pine posts with subtle seed tilt & stone collar footings.
	for idx, sign := range []float64{-1.0, 1.0} {
		px := sign * halfSpan
		leanX := (rng.float64() - 0.5) * 0.018
		leanZ := (rng.float64() - 0.5) * 0.014

		// Stone/cobble footing collar around post base.
		b.stone.addTaperedCylinder(px, 0.0, railZ, postThick*0.92, postThick*0.72, 0.09, 8)

		// Main vertical square timber post (slightly weathered lean).
		p0 := math3d.Vec3{X: float32(px), Y: 0.0, Z: float32(railZ)}
		p1 := math3d.Vec3{X: float32(px + leanX), Y: float32(height + 0.03), Z: float32(railZ + leanZ)}
		b.timber.addOrientedBox(p0, p1, postThick, postThick)

		// Chamfered top cap on post.
		b.timber.addTaperedCylinder(px+leanX, height+0.03, railZ+leanZ, postThick*0.68, postThick*0.42, 0.045, 4)

		// Forged wrought-iron strap bracket + bolt heads at post-to-rail joint.
		jointX := px + leanX*0.85
		jointZ := railZ + leanZ*0.85
		b.iron.addBox(jointX, railY, jointZ+postThick*0.52, postThick*1.12, railThick*0.72, 0.016)
		b.iron.addBox(jointX, railY, jointZ-postThick*0.52, postThick*1.12, railThick*0.72, 0.016)
		for _, bx := range []float64{-postThick * 0.34, postThick * 0.34} {
			b.iron.addBox(jointX+bx, railY, jointZ+postThick*0.54, 0.022, 0.022, 0.022)
			b.iron.addBox(jointX+bx, railY, jointZ-postThick*0.54, 0.022, 0.022, 0.022)
		}

		// Diagonal timber knee braces under the horizontal rail.
		braceStartY := height * 0.48
		braceEndX := px - sign*mhtpMin(postSpan*0.26, height*0.38)
		bStart := math3d.Vec3{X: float32(px + leanX*0.5), Y: float32(braceStartY), Z: float32(railZ + leanZ*0.5)}
		bEnd := math3d.Vec3{X: float32(braceEndX), Y: float32(railY - railThick*0.42), Z: float32(railZ)}
		b.timber.addOrientedBox(bStart, bEnd, postThick*0.64, postThick*0.68)

		// Iron tie ring + eye-bolt mounted on the street-facing side of each post.
		ringY := height * 0.72
		ringZ := railZ + postThick*0.5 + 0.025
		b.iron.addCylinderBetween(
			math3d.Vec3{X: float32(px), Y: float32(ringY), Z: float32(railZ + postThick*0.42)},
			math3d.Vec3{X: float32(px), Y: float32(ringY), Z: float32(ringZ)},
			0.014, 8,
		)
		b.iron.addTorus(px, ringY-0.042, ringZ+0.012, 0.048, 0.011, 14, 8, 1, 0, 0)

		// Optional hanging iron lantern on the right post when requested.
		if withLantern && idx == 1 {
			mhtpBuildLanternPostExtension(b, px+leanX, height, railZ+leanZ, 1.0, 0.72)
		}
	}

	// Horizontal top hitching rail extending past both posts.
	rLeft := math3d.Vec3{X: float32(-width * 0.5), Y: float32(railY), Z: float32(railZ)}
	rRight := math3d.Vec3{X: float32(width * 0.5), Y: float32(railY), Z: float32(railZ)}
	b.timber.addCylinderBetween(rLeft, rRight, railThick*0.56, 8)
	// End-cap iron bands to prevent timber splitting.
	for _, sign := range []float64{-1.0, 1.0} {
		ex := sign * (width*0.5 - 0.045)
		b.iron.addCylinderBetween(
			math3d.Vec3{X: float32(ex - 0.022), Y: float32(railY), Z: float32(railZ)},
			math3d.Vec3{X: float32(ex + 0.022), Y: float32(railY), Z: float32(railZ)},
			railThick*0.59, 10,
		)
	}

	// Center brass/iron hitching ring on the rail underside.
	b.iron.addBox(0, railY-railThick*0.54, railZ, 0.06, 0.03, 0.06)
	b.brass.addTorus(0, railY-railThick*0.54-0.045, railZ, 0.042, 0.010, 14, 8, 0, 0, 1)

	// Coiled leather/hemp reins draped over the hitching rail.
	if withReins {
		reinX := -halfSpan*0.28 + (rng.float64()-0.5)*0.16
		mhtpBuildDrapedReins(b.rope, rng, reinX, railY, railZ, railThick*0.58, height*0.58)
	}

	// Companion iron-banded wooden horse watering trough with translucent water.
	if withTrough {
		troughW := mhtpClamp(width*0.64, 0.85, 2.20)
		troughD := mhtpClamp(depth*0.52, 0.42, 0.78)
		troughH := mhtpClamp(height*0.54, 0.45, 0.68)
		troughZ := -depth*0.24 - 0.04
		troughX := (rng.float64() - 0.5) * 0.08
		mhtpBuildWaterTrough(b, rng, troughX, troughZ, troughW, troughD, troughH)
	}
}

func mhtpBuildWaterTrough(b *mhtpBuckets, rng *mhtpRNG, cx, cz, w, d, h float64) {
	skidH := 0.08
	skidW := 0.11
	// Twin transverse timber cradle skids lifting the trough above mud.
	for _, sign := range []float64{-1.0, 1.0} {
		sx := cx + sign*(w*0.32)
		b.timber.addBox(sx, skidH*0.5, cz, skidW, skidH, d*0.92)
	}

	// Sloped plank-sided rectangular wooden basin (wider at top than bottom).
	botY := skidH
	topY := h
	wallT := 0.042
	botW := w * 0.86
	botD := d * 0.82

	// Bottom floor planks.
	b.timber.addBox(cx, botY+wallT*0.5, cz, botW, wallT, botD)

	// Front and back sloped plank walls (split into 3 horizontal planks for visual detail).
	planks := 3
	for i := 0; i < planks; i++ {
		t0 := float64(i) / float64(planks)
		t1 := float64(i+1) / float64(planks)
		y0 := botY + wallT + t0*(topY-botY-wallT)
		y1 := botY + wallT + t1*(topY-botY-wallT)
		ym := (y0 + y1) * 0.5
		ph := (y1 - y0) * 0.94
		curW := botW + (w-botW)*((t0+t1)*0.5)
		curD := botD + (d-botD)*((t0+t1)*0.5)

		// Front and back walls.
		for _, sz := range []float64{-1.0, 1.0} {
			jitter := (rng.float64() - 0.5) * 0.004
			b.timber.addBox(cx, ym, cz+sz*(curD*0.5-wallT*0.5)+jitter, curW, ph, wallT)
		}
		// Left and right end walls.
		for _, sx := range []float64{-1.0, 1.0} {
			jitter := (rng.float64() - 0.5) * 0.004
			b.timber.addBox(cx+sx*(curW*0.5-wallT*0.5)+jitter, ym, cz, wallT, ph, curD-wallT*1.6)
		}
	}

	// Top rim cap boards.
	rimH := 0.032
	for _, sz := range []float64{-1.0, 1.0} {
		b.timber.addBox(cx, topY+rimH*0.5, cz+sz*(d*0.5-wallT*0.45), w+0.02, rimH, wallT*1.35)
	}
	for _, sx := range []float64{-1.0, 1.0} {
		b.timber.addBox(cx+sx*(w*0.5-wallT*0.45), topY+rimH*0.5, cz, wallT*1.35, rimH, d-wallT*1.2)
	}

	// Forged wrought-iron encircling tension bands with corner lugs.
	for _, frac := range []float64{0.28, 0.74} {
		by := botY + wallT + frac*(topY-botY-wallT)
		curW := botW + (w-botW)*frac + 0.016
		curD := botD + (d-botD)*frac + 0.016
		bandH := 0.032
		bandT := 0.010

		b.iron.addBox(cx, by, cz+curD*0.5, curW, bandH, bandT)
		b.iron.addBox(cx, by, cz-curD*0.5, curW, bandH, bandT)
		b.iron.addBox(cx+curW*0.5, by, cz, bandT, bandH, curD)
		b.iron.addBox(cx-curW*0.5, by, cz, bandT, bandH, curD)

		// Cinch bolt lugs on corners.
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sz := range []float64{-1.0, 1.0} {
				b.iron.addBox(cx+sx*(curW*0.5+0.006), by, cz+sz*(curD*0.5+0.006), 0.024, bandH*1.15, 0.024)
			}
		}
	}

	// Translucent subdivided water surface inside trough.
	waterFrac := 0.80
	waterY := botY + wallT + waterFrac*(topY-botY-wallT)
	innerW := botW + (w-botW)*waterFrac - wallT*2.1
	innerD := botD + (d-botD)*waterFrac - wallT*2.1
	mhtpAddRippledWaterQuad(b.water, cx, waterY, cz, innerW, innerD, 8, 4, rng.float64()*math.Pi*2)
}

func mhtpAddRippledWaterQuad(m *mhtpSubmesh, cx, y, cz, w, d float64, nx, nz int, phase float64) {
	if nx < 1 {
		nx = 1
	}
	if nz < 1 {
		nz = 1
	}
	x0 := cx - w*0.5
	z0 := cz - d*0.5
	dx := w / float64(nx)
	dz := d / float64(nz)

	pt := func(ix, iz int) math3d.Vec3 {
		u := float64(ix) / float64(nx)
		v := float64(iz) / float64(nz)
		x := x0 + float64(ix)*dx
		z := z0 + float64(iz)*dz
		// Subtle interior ripple damped to zero at edges so water meets trough walls cleanly.
		edge := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
		ripple := edge * 0.006 * math.Sin(u*math.Pi*4.0+v*math.Pi*2.0+phase)
		return math3d.Vec3{X: float32(x), Y: float32(y + ripple), Z: float32(z)}
	}

	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			p00 := pt(ix, iz)
			p10 := pt(ix+1, iz)
			p11 := pt(ix+1, iz+1)
			p01 := pt(ix, iz+1)
			// Upward-facing winding (+Y).
			m.addQuad(p00, p01, p11, p10)
		}
	}
}

func mhtpBuildDrapedReins(m *mhtpSubmesh, rng *mhtpRNG, cx, railY, railZ, wrapR, dropLen float64) {
	ropeR := 0.013
	// 3 tight helical wraps around the horizontal rail.
	wrapPts := make([]math3d.Vec3, 0, 36)
	turns := 2.6
	steps := 34
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2.0 * math.Pi
		x := cx - 0.055 + t*0.11
		r := wrapR + ropeR*1.05
		y := railY + math.Cos(ang)*r
		z := railZ + math.Sin(ang)*r
		wrapPts = append(wrapPts, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	}
	m.addTube(wrapPts, ropeR, 7, true)

	// Two hanging rein strands forming a natural catenary loop below the rail.
	sway := (rng.float64() - 0.5) * 0.06
	loopPts := make([]math3d.Vec3, 0, 18)
	lSteps := 16
	for i := 0; i <= lSteps; i++ {
		t := float64(i) / float64(lSteps)
		s := (t - 0.5) * 2.0 // -1..1
		x := cx + s*0.095 + sway*(1.0-s*s)
		y := railY - wrapR - (1.0-s*s)*dropLen
		z := railZ + wrapR*0.65 + (1.0-s*s)*0.07
		loopPts = append(loopPts, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	}
	m.addTube(loopPts, ropeR*0.92, 7, true)
}

// -----------------------------------------------------------------------------
// Style 2: Victorian — Cast-Iron Fluted Column & Horse-Head Finial
// -----------------------------------------------------------------------------

func mhtpBuildVictorian(b *mhtpBuckets, rng *mhtpRNG, width, depth, height float64, withTrough, withReins, withLantern bool) {
	plinthW := mhtpClamp(mhtpMin(width, depth)*0.88, 0.34, 0.72)
	plinthH := mhtpClamp(height*0.17, 0.14, 0.28)

	// Carved two-tier granite curb plinth.
	b.stone.addChamferedBox(0, plinthH*0.32, 0, plinthW, plinthH*0.64, plinthW, 0.025)
	b.stone.addChamferedBox(0, plinthH*0.80, 0, plinthW*0.82, plinthH*0.40, plinthW*0.82, 0.022)

	// Corner iron anchor bolts seated in granite plinth.
	boltOff := plinthW * 0.34
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-1.0, 1.0} {
			b.iron.addTaperedCylinder(sx*boltOff, plinthH*0.96, sz*boltOff, 0.014, 0.012, 0.022, 6)
		}
	}

	colBaseY := plinthH
	colTopY := height * 0.74
	colH := colTopY - colBaseY
	baseR := mhtpClamp(plinthW*0.28, 0.08, 0.16)
	shaftBotR := baseR * 0.74
	shaftTopR := baseR * 0.56

	// Molded cast-iron base pedestal & torus rings.
	b.iron.addTaperedCylinder(0, colBaseY, 0, baseR*1.12, baseR*0.98, colH*0.10, 16)
	b.iron.addTorus(0, colBaseY+colH*0.11, 0, baseR*0.92, baseR*0.14, 18, 8, 0, 1, 0)
	b.iron.addTaperedCylinder(0, colBaseY+colH*0.12, 0, baseR*0.88, shaftBotR, colH*0.10, 16)

	// Ornate fluted cast-iron column shaft.
	shaftY0 := colBaseY + colH*0.21
	shaftY1 := colTopY - colH*0.10
	b.iron.addFlutedColumn(0, shaftY0, 0, shaftBotR, shaftTopR, shaftY1-shaftY0, 12, shaftBotR*0.11)

	// Mid-shaft decorative astragal ring + burnished brass collar band.
	midY := shaftY0 + (shaftY1-shaftY0)*0.48
	midR := (shaftBotR + shaftTopR) * 0.5
	b.iron.addTorus(0, midY, 0, midR*1.12, 0.015, 18, 8, 0, 1, 0)
	b.brass.addTorus(0, shaftY1-0.02, 0, shaftTopR*1.12, 0.013, 18, 8, 0, 1, 0)

	// Flared Victorian capital collar supporting the horse-head finial.
	b.iron.addTaperedCylinder(0, shaftY1, 0, shaftTopR*1.04, shaftTopR*1.28, colH*0.09, 16)
	b.iron.addTorus(0, colTopY, 0, shaftTopR*1.22, 0.016, 18, 8, 0, 1, 0)

	// Sculpted cast-iron horse-head finial.
	headScale := mhtpClamp((height-colTopY)/0.34, 0.65, 1.85)
	mouthPos := mhtpBuildHorseHeadFinial(b, 0, colTopY+0.008, 0, headScale)

	// Burnished brass tether ring held in the horse's jaws.
	ringR := 0.064 * headScale
	ringTube := 0.012 * headScale
	b.brass.addCylinderBetween(
		math3d.Vec3{X: mouthPos.X - float32(0.036*headScale), Y: mouthPos.Y, Z: mouthPos.Z},
		math3d.Vec3{X: mouthPos.X + float32(0.036*headScale), Y: mouthPos.Y, Z: mouthPos.Z},
		0.010*headScale, 8,
	)
	b.brass.addTorus(
		float64(mouthPos.X),
		float64(mouthPos.Y)-ringR*0.86,
		float64(mouthPos.Z)+ringR*0.16,
		ringR, ringTube, 18, 10, 0, 0, 1,
	)

	// Optional draped leather reins knotted through the brass ring.
	if withReins {
		reinStartY := float64(mouthPos.Y) - ringR*1.65
		reinStartZ := float64(mouthPos.Z) + ringR*0.18
		sway := (rng.float64() - 0.5) * 0.03
		pts := make([]math3d.Vec3, 0, 16)
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			s := (t - 0.5) * 2.0
			x := s*0.055 + sway*(1.0-s*s)
			y := reinStartY - (1.0-s*s)*(height*0.42)
			z := reinStartZ + (1.0-s*s)*0.06
			pts = append(pts, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
		}
		b.rope.addTube(pts, 0.011, 7, true)
	}

	if withTrough {
		mhtpBuildWaterTrough(b, rng, 0, -plinthW*0.95-0.30, mhtpClamp(width*1.8, 0.85, 1.60), 0.50, 0.54)
	}
	if withLantern {
		mhtpBuildLanternPostExtension(b, 0, colTopY, 0, -1.0, 0.78)
	}
}

func mhtpBuildHorseHeadFinial(b *mhtpBuckets, cx, baseY, cz, s float64) math3d.Vec3 {
	// Multi-section loft for arched equine neck rising from column capital.
	neckRings := []mhtpLoftRing{
		{center: math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)}, rx: 0.056 * s, rz: 0.068 * s, pitch: 0.0},
		{center: math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.065*s), Z: float32(cz - 0.010*s)}, rx: 0.050 * s, rz: 0.064 * s, pitch: -0.10},
		{center: math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.145*s), Z: float32(cz - 0.012*s)}, rx: 0.044 * s, rz: 0.058 * s, pitch: -0.05},
		{center: math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.220*s), Z: float32(cz + 0.008*s)}, rx: 0.040 * s, rz: 0.050 * s, pitch: 0.22},
		{center: math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.268*s), Z: float32(cz + 0.036*s)}, rx: 0.038 * s, rz: 0.042 * s, pitch: 0.55},
	}
	b.iron.addLoft(neckRings, 14, true, true)

	// Sculpted mane crest along the back of the neck.
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		my := baseY + (0.04+t*0.22)*s
		mz := cz - (0.068-t*0.020)*s
		b.iron.addBox(cx, my, mz, 0.018*s, 0.042*s, 0.032*s)
	}

	// Head & tapered muzzle extending forward (+Z) and slightly downward.
	headStart := math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.260*s), Z: float32(cz + 0.032*s)}
	muzzleEnd := math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.165*s), Z: float32(cz + 0.178*s)}
	headRings := []mhtpLoftRing{
		{center: headStart, rx: 0.042 * s, rz: 0.046 * s, pitch: 1.05},
		{center: mhtpLerp3(headStart, muzzleEnd, 0.34), rx: 0.036 * s, rz: 0.042 * s, pitch: 1.08},
		{center: mhtpLerp3(headStart, muzzleEnd, 0.72), rx: 0.028 * s, rz: 0.032 * s, pitch: 1.12},
		{center: muzzleEnd, rx: 0.025 * s, rz: 0.026 * s, pitch: 1.15},
	}
	b.iron.addLoft(headRings, 12, true, true)

	// Cheek jowls and brow sculpting.
	b.iron.addSphere(cx, baseY+0.240*s, cz+0.044*s, 0.044*s, 10, 8)
	// Pointed alert horse ears swept slightly forward.
	for _, sign := range []float64{-1.0, 1.0} {
		earBase := math3d.Vec3{X: float32(cx + sign*0.024*s), Y: float32(baseY + 0.292*s), Z: float32(cz + 0.026*s)}
		earTip := math3d.Vec3{X: float32(cx + sign*0.034*s), Y: float32(baseY + 0.352*s), Z: float32(cz + 0.048*s)}
		b.iron.addTaperedSegment(earBase, earTip, 0.015*s, 0.003*s, 6)
	}

	// Decorative brass bridle noseband & cheek accents.
	noseMid := mhtpLerp3(headStart, muzzleEnd, 0.68)
	b.brass.addTorus(float64(noseMid.X), float64(noseMid.Y), float64(noseMid.Z), 0.033*s, 0.005*s, 14, 6, 0, 0.55, 0.83)

	// Return jaw/bit anchor point slightly below muzzle tip.
	return math3d.Vec3{
		X: float32(cx),
		Y: float32(baseY + 0.148*s),
		Z: float32(cz + 0.168*s),
	}
}

// -----------------------------------------------------------------------------
// Style 3: Tavern — Medieval Stone-and-Oak Tether Post & Mounting Block
// -----------------------------------------------------------------------------

func mhtpBuildTavern(b *mhtpBuckets, rng *mhtpRNG, width, depth, height float64, withTrough, withReins, withLantern bool) {
	postX := -width * 0.20
	postZ := 0.0
	postW := mhtpClamp(width*0.13, 0.14, 0.24)

	// Heavy dressed-stone plinth socket under the oak tether post.
	plinthW := postW * 2.35
	plinthH := 0.26
	b.stone.addChamferedBox(postX, plinthH*0.5, postZ, plinthW, plinthH, plinthW, 0.03)
	b.stone.addChamferedBox(postX, plinthH+0.055, postZ, plinthW*0.78, 0.11, plinthW*0.78, 0.025)

	// Tall chamfered medieval oak tether post rising from stone socket.
	postLeanX := (rng.float64() - 0.5) * 0.015
	postLeanZ := (rng.float64() - 0.5) * 0.015
	b.timber.addOrientedBox(
		math3d.Vec3{X: float32(postX), Y: float32(plinthH * 0.8), Z: float32(postZ)},
		math3d.Vec3{X: float32(postX + postLeanX), Y: float32(height - 0.10), Z: float32(postZ + postLeanZ)},
		postW, postW,
	)
	// Carved pyramidal oak finial cap.
	b.timber.addTaperedCylinder(postX+postLeanX, height-0.10, postZ+postLeanZ, postW*0.76, 0.018, 0.12, 4)

	// Forged wrought-iron reinforcement collars with hammered studs.
	for _, frac := range []float64{0.26, 0.52, 0.82} {
		cy := plinthH + (height-plinthH)*frac
		cx := postX + postLeanX*frac
		cz := postZ + postLeanZ*frac
		b.iron.addBox(cx, cy, cz, postW*1.12, 0.048, postW*1.12)
		for _, sx := range []float64{-1.0, 1.0} {
			for _, sz := range []float64{-1.0, 1.0} {
				b.iron.addBox(cx+sx*(postW*0.58), cy, cz+sz*(postW*0.58), 0.018, 0.022, 0.018)
			}
		}
	}

	// Opposing forged wrought-iron tie rings at horse-head height.
	tieY := mhtpClamp(height*0.50, 0.92, 1.18)
	for _, sz := range []float64{-1.0, 1.0} {
		rz := postZ + sz*(postW*0.52+0.022)
		b.iron.addCylinderBetween(
			math3d.Vec3{X: float32(postX), Y: float32(tieY), Z: float32(postZ + sz*postW*0.44)},
			math3d.Vec3{X: float32(postX), Y: float32(tieY), Z: float32(rz)},
			0.015, 8,
		)
		b.iron.addTorus(postX, tieY-0.052, rz+sz*0.012, 0.056, 0.012, 16, 8, 1, 0, 0)
	}

	// Short side hitching bar extending from oak post toward the mounting block.
	barLen := mhtpClamp(width*0.30, 0.32, 0.62)
	barY := tieY + 0.04
	b.timber.addCylinderBetween(
		math3d.Vec3{X: float32(postX), Y: float32(barY), Z: float32(postZ)},
		math3d.Vec3{X: float32(postX + barLen), Y: float32(barY), Z: float32(postZ)},
		0.042, 8,
	)
	b.iron.addTaperedCylinder(postX+barLen, barY-0.044, postZ, 0.048, 0.048, 0.088, 10)
	// Diagonal iron knee strut under side bar.
	b.iron.addCylinderBetween(
		math3d.Vec3{X: float32(postX + postW*0.45), Y: float32(barY - 0.28), Z: float32(postZ)},
		math3d.Vec3{X: float32(postX + barLen*0.72), Y: float32(barY - 0.03), Z: float32(postZ)},
		0.016, 8,
	)

	// Carved medieval two-step stone mounting block beside the tether post.
	blockW := mhtpClamp(width*0.46, 0.48, 0.95)
	blockD := mhtpClamp(depth*0.56, 0.44, 0.72)
	blockX := postX + plinthW*0.5 + blockW*0.5 + 0.08
	step1H := 0.24
	step2H := 0.48

	// Lower broad stone step.
	b.stone.addChamferedBox(blockX, step1H*0.5, postZ, blockW, step1H, blockD, 0.025)
	// Upper mounting step on the outer half.
	b.stone.addChamferedBox(blockX+blockW*0.24, step1H+(step2H-step1H)*0.5, postZ, blockW*0.52, step2H-step1H, blockD*0.96, 0.024)
	// Side stone ashlar lip / notch trim.
	b.stone.addBox(blockX+blockW*0.24, step2H+0.012, postZ, blockW*0.54, 0.024, blockD*0.98)

	// Hanging wrought-iron tavern lantern on cantilevered scroll bracket.
	if withLantern {
		bracketY := height - 0.26
		mhtpBuildLanternBracketAndLamp(b, postX+postLeanX, bracketY, postZ+postLeanZ, 1.0, 0.44)
	}

	// Draped braided hemp reins over the side hitching bar.
	if withReins {
		mhtpBuildDrapedReins(b.rope, rng, postX+barLen*0.58, barY, postZ, 0.046, 0.44)
	}

	// Optional watering trough placed behind the mounting block if requested.
	if withTrough {
		mhtpBuildWaterTrough(b, rng, 0, -depth*0.62-0.16, mhtpClamp(width*0.82, 0.90, 1.80), 0.50, 0.54)
	}
}

func mhtpBuildLanternPostExtension(b *mhtpBuckets, px, topY, pz, dirX, extH float64) {
	// Vertical iron extension pole mounted atop post.
	b.iron.addTaperedCylinder(px, topY, pz, 0.026, 0.022, extH, 10)
	b.brass.addSphere(px, topY+extH+0.02, pz, 0.032, 10, 8)
	mhtpBuildLanternBracketAndLamp(b, px, topY+extH-0.08, pz, dirX, 0.36)
}

func mhtpBuildLanternBracketAndLamp(b *mhtpBuckets, px, by, pz, dirX, reach float64) {
	tipX := px + dirX*reach
	// Horizontal forged iron bracket arm.
	b.iron.addBox(px+dirX*reach*0.5, by, pz, reach, 0.026, 0.026)
	// Diagonal brace & scroll curl beneath arm.
	b.iron.addCylinderBetween(
		math3d.Vec3{X: float32(px + dirX*0.04), Y: float32(by - 0.26), Z: float32(pz)},
		math3d.Vec3{X: float32(px + dirX*reach*0.72), Y: float32(by - 0.01), Z: float32(pz)},
		0.012, 8,
	)
	b.iron.addTorus(px+dirX*reach*0.36, by-0.095, pz, 0.042, 0.009, 12, 6, 0, 0, 1)
	// Curled hook tip.
	b.iron.addTorus(tipX, by-0.026, pz, 0.022, 0.008, 12, 6, 0, 0, 1)

	// Short suspension chain.
	chainTopY := by - 0.044
	lanternTopY := chainTopY - 0.14
	for i := 0; i < 3; i++ {
		ly := chainTopY - float64(i)*0.044 - 0.022
		if i%2 == 0 {
			b.iron.addTorus(tipX, ly, pz, 0.016, 0.005, 10, 6, 0, 0, 1)
		} else {
			b.iron.addTorus(tipX, ly, pz, 0.016, 0.005, 10, 6, 1, 0, 0)
		}
	}

	// Hexagonal/square tapered medieval iron lantern cage.
	b.brass.addTaperedCylinder(tipX, lanternTopY-0.03, pz, 0.026, 0.012, 0.045, 8)
	// Sloped pyramid lantern roof.
	roofBaseY := lanternTopY - 0.10
	b.iron.addTaperedCylinder(tipX, roofBaseY, pz, 0.115, 0.028, 0.078, 4)

	// Four corner iron mullions.
	bodyH := 0.20
	bodyBotY := roofBaseY - bodyH
	mullionR := 0.072
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		mx := tipX + math.Cos(ang)*mullionR
		mz := pz + math.Sin(ang)*mullionR
		b.iron.addCylinderBetween(
			math3d.Vec3{X: float32(mx), Y: float32(roofBaseY), Z: float32(mz)},
			math3d.Vec3{X: float32(mx*0.9 + tipX*0.1), Y: float32(bodyBotY), Z: float32(mz*0.9 + pz*0.1)},
			0.009, 6,
		)
	}
	// Bottom iron tray + finial nub.
	b.iron.addTaperedCylinder(tipX, bodyBotY-0.028, pz, 0.045, 0.092, 0.032, 4)
	b.brass.addSphere(tipX, bodyBotY-0.038, pz, 0.018, 8, 6)

	// Warm emissive amber lantern glass core.
	b.glow.addTaperedCylinder(tipX, bodyBotY+0.014, pz, 0.052, 0.062, bodyH-0.028, 8)
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder Helpers
// -----------------------------------------------------------------------------

type mhtpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhtpLoftRing struct {
	center math3d.Vec3
	rx     float64
	rz     float64
	pitch  float64 // rotation around X axis in radians
}

func (m *mhtpSubmesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mhtpNormalize(mhtpCross(ab, ac))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, ua, ub, uc)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mhtpSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ad := math3d.Vec3{X: d.X - a.X, Y: d.Y - a.Y, Z: d.Z - a.Z}
	n := mhtpNormalize(mhtpCross(ab, ad))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c, d)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mhtpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x, y, z := float32(cx), float32(cy), float32(cz)
	p000 := math3d.Vec3{X: x - hx, Y: y - hy, Z: z - hz}
	p100 := math3d.Vec3{X: x + hx, Y: y - hy, Z: z - hz}
	p110 := math3d.Vec3{X: x + hx, Y: y + hy, Z: z - hz}
	p010 := math3d.Vec3{X: x - hx, Y: y + hy, Z: z - hz}
	p001 := math3d.Vec3{X: x - hx, Y: y - hy, Z: z + hz}
	p101 := math3d.Vec3{X: x + hx, Y: y - hy, Z: z + hz}
	p111 := math3d.Vec3{X: x + hx, Y: y + hy, Z: z + hz}
	p011 := math3d.Vec3{X: x - hx, Y: y + hy, Z: z + hz}

	m.addQuad(p001, p101, p111, p011) // +Z
	m.addQuad(p100, p000, p010, p110) // -Z
	m.addQuad(p101, p100, p110, p111) // +X
	m.addQuad(p000, p001, p011, p010) // -X
	m.addQuad(p011, p111, p110, p010) // +Y
	m.addQuad(p000, p100, p101, p001) // -Y
}

func (m *mhtpSubmesh) addChamferedBox(cx, cy, cz, sx, sy, sz, ch float64) {
	c := mhtpMin(ch, mhtpMin(sx, mhtpMin(sy, sz))*0.24)
	if c <= 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core body + top bevel tier for clean stone plinth silhouette.
	m.addBox(cx, cy-c*0.25, cz, sx, sy-c*0.5, sz)
	y0 := cy + sy*0.5 - c
	y1 := cy + sy*0.5
	hx0, hz0 := sx*0.5, sz*0.5
	hx1, hz1 := sx*0.5-c, sz*0.5-c

	b0 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz + hz0)}
	b1 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz + hz0)}
	b2 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz - hz0)}
	b3 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz - hz0)}

	t0 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz + hz1)}
	t1 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz + hz1)}
	t2 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz - hz1)}
	t3 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz - hz1)}

	m.addQuad(b0, b1, t1, t0)
	m.addQuad(b1, b2, t2, t1)
	m.addQuad(b2, b3, t3, t2)
	m.addQuad(b3, b0, t0, t3)
	m.addQuad(t0, t1, t2, t3)
}

func (m *mhtpSubmesh) addOrientedBox(a, b math3d.Vec3, w, d float64) {
	axis := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	if mhtpLen(axis) < 1e-6 {
		return
	}
	dir := mhtpNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 0, Z: 1}
	if math.Abs(float64(dir.Z)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mhtpNormalize(mhtpCross(ref, dir))
	v := mhtpNormalize(mhtpCross(dir, u))
	hw, hd := float32(w*0.5), float32(d*0.5)

	corner := func(p math3d.Vec3, su, sv float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + u.X*hw*su + v.X*hd*sv,
			Y: p.Y + u.Y*hw*su + v.Y*hd*sv,
			Z: p.Z + u.Z*hw*su + v.Z*hd*sv,
		}
	}

	a0 := corner(a, -1, -1)
	a1 := corner(a, 1, -1)
	a2 := corner(a, 1, 1)
	a3 := corner(a, -1, 1)
	b0 := corner(b, -1, -1)
	b1 := corner(b, 1, -1)
	b2 := corner(b, 1, 1)
	b3 := corner(b, -1, 1)

	m.addQuad(a0, a1, b1, b0)
	m.addQuad(a1, a2, b2, b1)
	m.addQuad(a2, a3, b3, b2)
	m.addQuad(a3, a0, b0, b3)
	m.addQuad(b0, b1, b2, b3)
	m.addQuad(a3, a2, a1, a0)
}

func (m *mhtpSubmesh) addTaperedCylinder(cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 3 || h <= 1e-6 {
		return
	}
	y1 := y0 + h
	botC := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	topC := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}

	bot := make([]math3d.Vec3, segs)
	top := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = math3d.Vec3{X: float32(cx + ca*rBot), Y: float32(y0), Z: float32(cz + sa*rBot)}
		top[i] = math3d.Vec3{X: float32(cx + ca*rTop), Y: float32(y1), Z: float32(cz + sa*rTop)}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		// Outward winding around +Y axis.
		m.addQuad(bot[ni], bot[i], top[i], top[ni])
		if rTop > 1e-5 {
			m.addTri(topC, top[ni], top[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
		if rBot > 1e-5 {
			m.addTri(botC, bot[i], bot[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

func (m *mhtpSubmesh) addFlutedColumn(cx, y0, cz, rBot, rTop, h float64, flutes int, fluteDepth float64) {
	if flutes < 4 || h <= 1e-6 {
		return
	}
	segs := flutes * 2
	y1 := y0 + h
	bot := make([]math3d.Vec3, segs)
	top := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		offset := 0.0
		if i%2 == 1 {
			offset = -fluteDepth
		}
		rb := mhtpMax(rBot+offset, 0.005)
		rt := mhtpMax(rTop+offset*0.8, 0.005)
		bot[i] = math3d.Vec3{X: float32(cx + ca*rb), Y: float32(y0), Z: float32(cz + sa*rb)}
		top[i] = math3d.Vec3{X: float32(cx + ca*rt), Y: float32(y1), Z: float32(cz + sa*rt)}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addQuad(bot[ni], bot[i], top[i], top[ni])
	}
}

func (m *mhtpSubmesh) addCylinderBetween(a, b math3d.Vec3, r float64, segs int) {
	m.addTaperedSegment(a, b, r, r, segs)
}

func (m *mhtpSubmesh) addTaperedSegment(a, b math3d.Vec3, rA, rB float64, segs int) {
	axis := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	if mhtpLen(axis) < 1e-6 || segs < 3 {
		return
	}
	dir := mhtpNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mhtpNormalize(mhtpCross(ref, dir))
	v := mhtpNormalize(mhtpCross(dir, u))

	ringA := make([]math3d.Vec3, segs)
	ringB := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		nx := u.X*ca + v.X*sa
		ny := u.Y*ca + v.Y*sa
		nz := u.Z*ca + v.Z*sa
		ringA[i] = math3d.Vec3{X: a.X + nx*float32(rA), Y: a.Y + ny*float32(rA), Z: a.Z + nz*float32(rA)}
		ringB[i] = math3d.Vec3{X: b.X + nx*float32(rB), Y: b.Y + ny*float32(rB), Z: b.Z + nz*float32(rB)}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addQuad(ringA[i], ringA[ni], ringB[ni], ringB[i])
		if rB > 1e-5 {
			m.addTri(b, ringB[i], ringB[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
		if rA > 1e-5 {
			m.addTri(a, ringA[ni], ringA[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

func (m *mhtpSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, axX, axY, axZ float64) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	axis := mhtpNormalize(math3d.Vec3{X: float32(axX), Y: float32(axY), Z: float32(axZ)})
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mhtpNormalize(mhtpCross(ref, axis))
	v := mhtpNormalize(mhtpCross(axis, u))

	grid := make([][]math3d.Vec3, majSegs)
	for i := 0; i < majSegs; i++ {
		grid[i] = make([]math3d.Vec3, minSegs)
		theta := float64(i) * 2.0 * math.Pi / float64(majSegs)
		ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
		radX := u.X*ct + v.X*st
		radY := u.Y*ct + v.Y*st
		radZ := u.Z*ct + v.Z*st
		for j := 0; j < minSegs; j++ {
			phi := float64(j) * 2.0 * math.Pi / float64(minSegs)
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			rr := float32(majorR) + float32(minorR)*cp
			px := float32(cx) + radX*rr + axis.X*float32(minorR)*sp
			py := float32(cy) + radY*rr + axis.Y*float32(minorR)*sp
			pz := float32(cz) + radZ*rr + axis.Z*float32(minorR)*sp
			grid[i][j] = math3d.Vec3{X: px, Y: py, Z: pz}
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			m.addQuad(grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj])
		}
	}
}

func (m *mhtpSubmesh) addTube(pts []math3d.Vec3, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 || r <= 0 {
		return
	}
	rings := make([][]math3d.Vec3, len(pts))
	for i, p := range pts {
		var tangent math3d.Vec3
		switch {
		case i == 0:
			tangent = math3d.Vec3{X: pts[1].X - pts[0].X, Y: pts[1].Y - pts[0].Y, Z: pts[1].Z - pts[0].Z}
		case i == len(pts)-1:
			tangent = math3d.Vec3{X: pts[i].X - pts[i-1].X, Y: pts[i].Y - pts[i-1].Y, Z: pts[i].Z - pts[i-1].Z}
		default:
			tangent = math3d.Vec3{X: pts[i+1].X - pts[i-1].X, Y: pts[i+1].Y - pts[i-1].Y, Z: pts[i+1].Z - pts[i-1].Z}
		}
		dir := mhtpNormalize(tangent)
		ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
		if math.Abs(float64(dir.Y)) > 0.92 {
			ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
		}
		u := mhtpNormalize(mhtpCross(ref, dir))
		v := mhtpNormalize(mhtpCross(dir, u))
		ring := make([]math3d.Vec3, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			ring[j] = math3d.Vec3{
				X: p.X + (u.X*ca+v.X*sa)*float32(r),
				Y: p.Y + (u.Y*ca+v.Y*sa)*float32(r),
				Z: p.Z + (u.Z*ca+v.Z*sa)*float32(r),
			}
		}
		rings[i] = ring
	}
	for i := 0; i < len(rings)-1; i++ {
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addQuad(rings[i][j], rings[i][nj], rings[i+1][nj], rings[i+1][j])
		}
	}
	if capEnds {
		first := pts[0]
		last := pts[len(pts)-1]
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(first, rings[0][nj], rings[0][j], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
			m.addTri(last, rings[len(rings)-1][j], rings[len(rings)-1][nj], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

func (m *mhtpSubmesh) addSphere(cx, cy, cz, r float64, slices, stacks int) {
	if slices < 6 || stacks < 4 || r <= 0 {
		return
	}
	grid := make([][]math3d.Vec3, stacks+1)
	for i := 0; i <= stacks; i++ {
		phi := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]math3d.Vec3, slices)
		for j := 0; j < slices; j++ {
			theta := float64(j) * 2.0 * math.Pi / float64(slices)
			ct, st := math.Cos(theta), math.Sin(theta)
			grid[i][j] = math3d.Vec3{
				X: float32(cx + r*cp*ct),
				Y: float32(cy + r*sp),
				Z: float32(cz + r*cp*st),
			}
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			nj := (j + 1) % slices
			if i == 0 {
				m.addTri(grid[0][j], grid[1][nj], grid[1][j], math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
			} else if i == stacks-1 {
				m.addTri(grid[stacks][j], grid[i][j], grid[i][nj], math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
			} else {
				m.addQuad(grid[i][nj], grid[i][j], grid[i+1][j], grid[i+1][nj])
			}
		}
	}
}

func (m *mhtpSubmesh) addLoft(rings []mhtpLoftRing, segs int, capStart, capEnd bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	pts := make([][]math3d.Vec3, len(rings))
	for rIdx, ring := range rings {
		cp, sp := math.Cos(ring.pitch), math.Sin(ring.pitch)
		pts[rIdx] = make([]math3d.Vec3, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(segs)
			lx := math.Cos(ang) * ring.rx
			lz := math.Sin(ang) * ring.rz
			// Rotate local (lx, 0, lz) by pitch around X axis.
			ry := -lz * sp
			rz := lz * cp
			pts[rIdx][j] = math3d.Vec3{
				X: ring.center.X + float32(lx),
				Y: ring.center.Y + float32(ry),
				Z: ring.center.Z + float32(rz),
			}
		}
	}
	for rIdx := 0; rIdx < len(rings)-1; rIdx++ {
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addQuad(pts[rIdx][nj], pts[rIdx][j], pts[rIdx+1][j], pts[rIdx+1][nj])
		}
	}
	if capStart {
		c := rings[0].center
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(c, pts[0][j], pts[0][nj], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
	if capEnd {
		c := rings[len(rings)-1].center
		last := pts[len(pts)-1]
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(c, last[nj], last[j], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & File Helpers
// -----------------------------------------------------------------------------

type mhtpRNG struct {
	state uint64
}

func mhtpNewRNG(seed int64) *mhtpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mhtpRNG{state: s}
}

func (r *mhtpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhtpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func mhtpCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mhtpLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mhtpNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mhtpLen(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mhtpLerp3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mhtpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mhtpMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func mhtpMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func mhtpHexRGB(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	hexByte := func(lo, hi byte) float64 {
		val := func(c byte) int {
			switch {
			case c >= '0' && c <= '9':
				return int(c - '0')
			case c >= 'a' && c <= 'f':
				return int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				return int(c-'A') + 10
			default:
				return 0
			}
		}
		v := float64(val(lo)*16+val(hi)) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return [3]float64{
		hexByte(s[0], s[1]),
		hexByte(s[2], s[3]),
		hexByte(s[4], s[5]),
	}
}

func mhtpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mhtpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhitchingpost-*.tmp")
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
