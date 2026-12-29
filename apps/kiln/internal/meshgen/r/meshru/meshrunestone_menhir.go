package meshru

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mmnhStyleCeltic = "celtic"
	mmnhStyleRunic  = "runic"
	mmnhStyleForest = "forest"

	mmnhDefaultStyle  = mmnhStyleCeltic
	mmnhDefaultWidth  = 1.2
	mmnhDefaultDepth  = 0.75
	mmnhDefaultHeight = 3.6
	mmnhDefaultGlow   = true
	mmnhDefaultSeed   = int64(1)
)

// mmnhCommand builds the celtic-menhir, runic-menhir and forest styles of kiln gen mesh runestone, the models kiln gen mesh menhir made before it was merged into runestone.
var mmnhCommand = &clikit.Command{
	Name:   "meshrunestone",
	Define: mmnhDefine,
}

type mmnhOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Glow   bool
	Seed   int64
}

type mmnhReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmnhResult struct {
	clikit.Result
	mmnhReport
}

func mmnhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmnhDefaultStyle, "menhir `style`: celtic, runic, or forest")
	fs.Float64Var(&width, "width", mmnhDefaultWidth, "main menhir base `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mmnhDefaultDepth, "main menhir base `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mmnhDefaultHeight, "main menhir `height` in meters (> 0)")
	fs.BoolVar(&glow, "lit", mmnhDefaultGlow, "enable mystical runic and sigil illumination")
	fs.Int64Var(&seed, "seed", mmnhDefaultSeed, "deterministic PRNG `seed` for faceting, boulders, lichen, and roots")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh runestone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh runestone needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmnhValidStyle(styleNorm) {
			return clikit.Usagef("-style must be celtic, runic, or forest, got %q", style)
		}
		if !mmnhIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mmnhIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mmnhIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mmnhOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mmnhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnhResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrunestone"},
			mmnhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, glow=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Glow, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmnhValidStyle(s string) bool {
	switch s {
	case mmnhStyleCeltic, mmnhStyleRunic, mmnhStyleForest:
		return true
	default:
		return false
	}
}

type mmnhNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	glow   bool
	seed   int64
}

func mmnhNormalizeOptions(opts mmnhOptions) (mmnhNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mmnhDefaultStyle
	}
	if !mmnhValidStyle(style) {
		return mmnhNormalizedOpts{}, fmt.Errorf("gen mesh runestone: unsupported style %q", opts.Style)
	}
	if !mmnhIsFinite(opts.Width) || opts.Width <= 0 {
		return mmnhNormalizedOpts{}, fmt.Errorf("gen mesh runestone: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmnhIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mmnhNormalizedOpts{}, fmt.Errorf("gen mesh runestone: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mmnhIsFinite(opts.Height) || opts.Height <= 0 {
		return mmnhNormalizedOpts{}, fmt.Errorf("gen mesh runestone: height must be finite and > 0, got %v", opts.Height)
	}
	return mmnhNormalizedOpts{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		glow:   opts.Glow,
		seed:   opts.Seed,
	}, nil
}

type mmnhMatPalette struct {
	graniteHex string
	graniteRgh float32
	graniteMet float32
	mossHex    string
	mossRgh    float32
	rootsHex   string
	rootsRgh   float32
	cordHex    string
	cordRgh    float32
	carvedHex  string
	carvedRgh  float32
	glowHex    string
	glowGain   float32
}

func mmnhPaletteForStyle(style string) mmnhMatPalette {
	switch style {
	case mmnhStyleRunic:
		return mmnhMatPalette{
			graniteHex: "#74797e",
			graniteRgh: 0.86,
			graniteMet: 0.04,
			mossHex:    "#5c6a53",
			mossRgh:    0.92,
			rootsHex:   "#4a3625",
			rootsRgh:   0.89,
			cordHex:    "#a78d62",
			cordRgh:    0.91,
			carvedHex:  "#3f4448",
			carvedRgh:  0.91,
			glowHex:    "#38dcff",
			glowGain:   2.6,
		}
	case mmnhStyleForest:
		return mmnhMatPalette{
			graniteHex: "#697067",
			graniteRgh: 0.90,
			graniteMet: 0.02,
			mossHex:    "#365231",
			mossRgh:    0.94,
			rootsHex:   "#4c3522",
			rootsRgh:   0.89,
			cordHex:    "#b3986b",
			cordRgh:    0.91,
			carvedHex:  "#364038",
			carvedRgh:  0.92,
			glowHex:    "#1ff0ac",
			glowGain:   3.0,
		}
	default: // celtic
		return mmnhMatPalette{
			graniteHex: "#87847c",
			graniteRgh: 0.88,
			graniteMet: 0.03,
			mossHex:    "#475a3e",
			mossRgh:    0.93,
			rootsHex:   "#4c3624",
			rootsRgh:   0.89,
			cordHex:    "#a88e64",
			cordRgh:    0.91,
			carvedHex:  "#484a46",
			carvedRgh:  0.92,
			glowHex:    "#2be8c8",
			glowGain:   2.4,
		}
	}
}

type mmnhBuckets struct {
	granite *mmnhSubmesh
	moss    *mmnhSubmesh
	roots   *mmnhSubmesh
	cord    *mmnhSubmesh
	carved  *mmnhSubmesh
	glow    *mmnhSubmesh
}

func mmnhBuildMenhir(opts mmnhOptions) (*scenemodel.Built, mmnhReport, error) {
	cfg, err := mmnhNormalizeOptions(opts)
	if err != nil {
		return nil, mmnhReport{}, err
	}

	b := &mmnhBuckets{
		granite: &mmnhSubmesh{},
		moss:    &mmnhSubmesh{},
		roots:   &mmnhSubmesh{},
		cord:    &mmnhSubmesh{},
		carved:  &mmnhSubmesh{},
		glow:    &mmnhSubmesh{},
	}
	rng := mmnhNewRNG(cfg.seed)

	// Route carved runic/spiral/sigil relief to emissive glow or carved stone.
	glyphSub := b.carved
	if cfg.glow {
		glyphSub = b.glow
	}

	switch cfg.style {
	case mmnhStyleCeltic:
		mmnhBuildCeltic(cfg, rng, b, glyphSub)
	case mmnhStyleRunic:
		mmnhBuildRunic(cfg, rng, b, glyphSub)
	case mmnhStyleForest:
		mmnhBuildForest(cfg, rng, b, glyphSub)
	}

	// Ground cleanly on y=0.
	allSubs := []*mmnhSubmesh{b.granite, b.moss, b.roots, b.cord, b.carved, b.glow}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		for _, s := range allSubs {
			for i, v := range s.positions {
				s.positions[i] = math3d.Vec3{
					X: v.X,
					Y: float32(float64(v.Y) - minY),
					Z: v.Z,
				}
			}
		}
	}

	pal := mmnhPaletteForStyle(cfg.style)
	graniteRGB := mmnhMustParseHexLinear(pal.graniteHex)
	mossRGB := mmnhMustParseHexLinear(pal.mossHex)
	rootsRGB := mmnhMustParseHexLinear(pal.rootsHex)
	cordRGB := mmnhMustParseHexLinear(pal.cordHex)
	carvedRGB := mmnhMustParseHexLinear(pal.carvedHex)
	glowRGB := mmnhMustParseHexLinear(pal.glowHex)

	type mmnhSlot struct {
		sub *mmnhSubmesh
		mat scenemodel.Material
	}
	slots := []mmnhSlot{
		{
			sub: b.granite,
			mat: scenemodel.Material{
				Name:      "menhir_granite",
				BaseColor: math3d.Vec4{X: float32(graniteRGB[0]), Y: float32(graniteRGB[1]), Z: float32(graniteRGB[2]), W: 1},
				Roughness: pal.graniteRgh,
				Metallic:  pal.graniteMet,
			},
		},
		{
			sub: b.moss,
			mat: scenemodel.Material{
				Name:      "menhir_moss_slate",
				BaseColor: math3d.Vec4{X: float32(mossRGB[0]), Y: float32(mossRGB[1]), Z: float32(mossRGB[2]), W: 1},
				Roughness: pal.mossRgh,
				Metallic:  0.02,
			},
		},
		{
			sub: b.roots,
			mat: scenemodel.Material{
				Name:      "menhir_roots",
				BaseColor: math3d.Vec4{X: float32(rootsRGB[0]), Y: float32(rootsRGB[1]), Z: float32(rootsRGB[2]), W: 1},
				Roughness: pal.rootsRgh,
				Metallic:  0.02,
			},
		},
		{
			sub: b.cord,
			mat: scenemodel.Material{
				Name:      "menhir_hemp_cord",
				BaseColor: math3d.Vec4{X: float32(cordRGB[0]), Y: float32(cordRGB[1]), Z: float32(cordRGB[2]), W: 1},
				Roughness: pal.cordRgh,
				Metallic:  0.01,
			},
		},
		{
			sub: b.carved,
			mat: scenemodel.Material{
				Name:      "menhir_carved_stone",
				BaseColor: math3d.Vec4{X: float32(carvedRGB[0]), Y: float32(carvedRGB[1]), Z: float32(carvedRGB[2]), W: 1},
				Roughness: pal.carvedRgh,
				Metallic:  0.03,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "menhir_rune_glow",
				BaseColor: math3d.Vec4{X: float32(glowRGB[0]), Y: float32(glowRGB[1]), Z: float32(glowRGB[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(glowRGB[0]) * pal.glowGain,
					Y: float32(glowRGB[1]) * pal.glowGain,
					Z: float32(glowRGB[2]) * pal.glowGain,
				},
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("menhir")
	if err := root.AddChild(node); err != nil {
		return nil, mmnhReport{}, fmt.Errorf("gen mesh runestone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"menhir": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "menhir",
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

	rep := mmnhReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmnhCleanVec3(bMin),
		BoundsMax: mmnhCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmnhWriteGLB(outPath string, opts mmnhOptions) (mmnhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmnhReport{}, errors.New("gen mesh runestone: output path is required")
	}
	built, rep, err := mmnhBuildMenhir(opts)
	if err != nil {
		return mmnhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmnhReport{}, fmt.Errorf("gen mesh runestone: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmnhReport{}, fmt.Errorf("gen mesh runestone: mkdir: %w", err)
	}
	if err := mmnhWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmnhReport{}, fmt.Errorf("gen mesh runestone: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style Builders
// ---------------------------------------------------------------------------

// mmnhBuildCeltic builds a tall rough-hewn tapered Brittany/Highland granite
// standing menhir flanked by 2 smaller angled companion stones, a mossy
// boulder collar, and carved concentric spiral petroglyph relief.
func mmnhBuildCeltic(cfg mmnhNormalizedOpts, rng *mmnhRNG, b *mmnhBuckets, glyph *mmnhSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height

	// 1. Main tapered Brittany/Highland standing menhir shaft.
	leanX := W * rng.rangeF(-0.07, 0.07)
	leanZ := D * rng.rangeF(-0.05, 0.05)
	mmnhAddStandingStone(b.granite, mmnhVec(0, 0, 0), H, W*0.52, D*0.50, W*0.20, D*0.18, 12, 10, leanX, leanZ, 0.11, rng)

	// 2. Two smaller angled flanking companion stones.
	leftH := H * rng.rangeF(0.38, 0.46)
	leftX := -(W*0.72 + H*0.07)
	leftZ := -D * 0.22
	mmnhAddStandingStone(b.granite, mmnhVec(leftX, 0, leftZ), leftH, W*0.24, D*0.23, W*0.10, D*0.09, 10, 7, -W*0.14, -D*0.06, 0.12, rng)

	rightH := H * rng.rangeF(0.32, 0.40)
	rightX := W*0.70 + H*0.06
	rightZ := D * 0.18
	mmnhAddStandingStone(b.granite, mmnhVec(rightX, 0, rightZ), rightH, W*0.22, D*0.20, W*0.09, D*0.08, 10, 7, W*0.13, D*0.05, 0.12, rng)

	// 3. Mossy boulder collar around the base of main and companion stones.
	collarCount := 12
	for i := 0; i < collarCount; i++ {
		ang := (float64(i)/float64(collarCount))*2*math.Pi + rng.rangeF(-0.18, 0.18)
		rxOrbit := W*0.62 + rng.rangeF(0.02, W*0.24)
		rzOrbit := D*0.68 + rng.rangeF(0.02, D*0.28)
		bx := math.Cos(ang) * rxOrbit
		bz := math.Sin(ang) * rzOrbit
		brx := W * rng.rangeF(0.14, 0.24)
		bry := H * rng.rangeF(0.035, 0.075)
		brz := D * rng.rangeF(0.16, 0.28)
		target := b.granite
		if i%2 == 0 {
			target = b.moss
		}
		mmnhAddBoulder(target, mmnhVec(bx, bry*0.58, bz), brx, bry, brz, rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.22, 0.22), rng.rangeF(-0.22, 0.22), rng)
	}

	// Extra mossy turf cushions tucked around companion stones and shoulder ledges.
	mmnhAddBoulder(b.moss, mmnhVec(leftX*0.86, H*0.032, leftZ+D*0.18), W*0.22, H*0.04, D*0.22, 0.4, 0.1, -0.1, rng)
	mmnhAddBoulder(b.moss, mmnhVec(rightX*0.86, H*0.028, rightZ-D*0.16), W*0.20, H*0.036, D*0.20, 1.2, -0.1, 0.1, rng)
	mmnhAddBoulder(b.moss, mmnhVec(leanX*0.65-W*0.12, H*0.76, leanZ*0.65+D*0.16), W*0.15, H*0.045, D*0.14, 0.2, 0.25, -0.15, rng)

	// 4. Carved concentric spiral petroglyph relief on the front face (+Z).
	spiralCenterY := H * 0.50
	spiralRadius := math.Min(W*0.24, H*0.12)
	tubeR := math.Max(0.012, math.Min(W, H)*0.014)
	frontZ := func(y float64) float64 {
		t := mmnhClamp(y/H, 0, 1)
		// Approximate front profile of tapered standing stone + relief offset.
		rz := mmnhLerp(D*0.50, D*0.18, math.Pow(t, 0.88))
		return leanZ*t + rz + tubeR*0.65
	}
	centerX := func(y float64) float64 {
		t := mmnhClamp(y/H, 0, 1)
		return leanX * t
	}

	// Main concentric triple-turn spiral.
	mmnhAddSpiralPetroglyph(glyph, centerX, frontZ, spiralCenterY, 0, spiralRadius, 2.75, 42, tubeR, 1.0)
	// Two smaller flanking Celtic satellite spirals (triskelion motif).
	subR := spiralRadius * 0.46
	mmnhAddSpiralPetroglyph(glyph, centerX, frontZ, spiralCenterY-spiralRadius*1.12, -spiralRadius*0.58, subR, 1.85, 28, tubeR*0.78, -1.0)
	mmnhAddSpiralPetroglyph(glyph, centerX, frontZ, spiralCenterY-spiralRadius*1.12, spiralRadius*0.58, subR, 1.85, 28, tubeR*0.78, 1.0)
}

// mmnhBuildRunic builds a Nordic Viking carved flat-faced boundary menhir with
// an incised ribbon-band border, raised runic strokes, weathered lichen
// patches, and a small stone offering cairn.
func mmnhBuildRunic(cfg mmnhNormalizedOpts, rng *mmnhRNG, b *mmnhBuckets, glyph *mmnhSubmesh) {
	W, D, H := cfg.width*1.08, cfg.depth*0.72, cfg.height

	// 1. Flat-faced Nordic Viking boundary stele with arched crown.
	mmnhAddRunicStele(b.granite, H, W, D, 12, 0.045, rng)

	// 2. Grounding base plinth stones & weathered lichen patches.
	for i := 0; i < 6; i++ {
		ang := (float64(i)/6.0)*2*math.Pi + rng.rangeF(-0.2, 0.2)
		bx := math.Cos(ang) * W * rng.rangeF(0.42, 0.58)
		bz := math.Sin(ang) * D * rng.rangeF(0.62, 0.92)
		brx := W * rng.rangeF(0.11, 0.18)
		bry := H * rng.rangeF(0.025, 0.05)
		brz := D * rng.rangeF(0.16, 0.26)
		mmnhAddBoulder(b.granite, mmnhVec(bx, bry*0.55, bz), brx, bry, brz, rng.rangeF(0, 2*math.Pi), 0.1, -0.1, rng)
	}

	// Weathered lichen crust patches on crown, shoulders, and lower edges.
	lichenSpots := [][4]float64{
		{-W * 0.24, H * 0.86, D * 0.26, 0.14},
		{W * 0.20, H * 0.91, -D * 0.16, 0.13},
		{-W * 0.36, H * 0.42, D * 0.22, 0.12},
		{W * 0.34, H * 0.24, D * 0.28, 0.14},
		{0.0, H * 0.97, 0.0, 0.16},
	}
	for _, sp := range lichenSpots {
		r := W * sp[3] * rng.rangeF(0.85, 1.15)
		mmnhAddBoulder(b.moss, mmnhVec(sp[0], sp[1], sp[2]), r, r*0.42, D*0.18, rng.rangeF(0, math.Pi), rng.rangeF(-0.2, 0.2), rng.rangeF(-0.2, 0.2), rng)
	}

	// 3. Incised serpent ribbon-band border framing the front face (+Z).
	faceZ := func(y float64) float64 {
		t := mmnhClamp(y/H, 0, 1)
		halfD := mmnhRunicHalfDepth(D, t)
		return halfD + 0.012
	}
	ribbonW := math.Max(0.014, W*0.020)
	var outerBand, innerBand []mmnhVec3
	bandSteps := 26
	for i := 0; i <= bandSteps; i++ {
		u := float64(i) / float64(bandSteps) // 0 = bottom-left, 0.5 = top arch, 1 = bottom-right
		px, py := mmnhRunicRibbonPoint(W, H, u, 0.35)
		outerBand = append(outerBand, mmnhVec(px, py, faceZ(py)))
		ix, iy := mmnhRunicRibbonPoint(W, H, u, 0.27)
		innerBand = append(innerBand, mmnhVec(ix, iy, faceZ(iy)))
	}
	// Raised stone ribbon rails + luminous/carved inlay centerline.
	mmnhAddTubePath(b.granite, outerBand, ribbonW*0.85, ribbonW*0.85, 6)
	mmnhAddTubePath(b.granite, innerBand, ribbonW*0.75, ribbonW*0.75, 6)

	var midBand []mmnhVec3
	for i := 0; i <= bandSteps; i++ {
		u := float64(i) / float64(bandSteps)
		mx, my := mmnhRunicRibbonPoint(W, H, u, 0.31)
		midBand = append(midBand, mmnhVec(mx, my, faceZ(my)+ribbonW*0.25))
	}
	mmnhAddTubePath(glyph, midBand, ribbonW*0.58, ribbonW*0.58, 6)

	// 4. Raised Nordic runic strokes inside the central field.
	strokeW := math.Max(0.015, W*0.022)
	strokeT := math.Max(0.016, D*0.032)
	runeCount := 5
	for i := 0; i < runeCount; i++ {
		cy := H * (0.24 + float64(i)*0.125)
		rH := H * 0.082
		rW := W * 0.14
		z := faceZ(cy) + strokeT*0.22
		mmnhAddElderRune(glyph, i, 0, cy, z, rW, rH, strokeW, strokeT)
	}

	// 5. Small stone offering cairn beside the right front base.
	cairnX := W*0.66 + 0.12
	cairnZ := D * 0.42
	cairnY := 0.0
	cairnLayers := 6
	for i := 0; i < cairnLayers; i++ {
		frac := float64(i) / float64(cairnLayers-1)
		sr := mmnhLerp(W*0.21, W*0.075, frac) * rng.rangeF(0.90, 1.10)
		sh := mmnhLerp(H*0.042, H*0.024, frac)
		ox := cairnX + rng.rangeF(-sr*0.14, sr*0.14)
		oz := cairnZ + rng.rangeF(-sr*0.14, sr*0.14)
		target := b.granite
		if i == 1 || i == 4 {
			target = b.moss
		}
		mmnhAddBoulder(target, mmnhVec(ox, cairnY+sh*0.72, oz), sr, sh, sr*0.88, rng.rangeF(0, 2*math.Pi), rng.rangeF(-0.08, 0.08), rng.rangeF(-0.08, 0.08), rng)
		cairnY += sh * 1.18
	}
}

// mmnhBuildForest builds an ancient RPG mystical woodland standing stone
// wrapped in twisting root tendrils, a thick mossy cap, hanging braided-cord
// charms, and a glowing emerald/cyan carved sigil.
func mmnhBuildForest(cfg mmnhNormalizedOpts, rng *mmnhRNG, b *mmnhBuckets, glyph *mmnhSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height

	// 1. Ancient weathered woodland standing stone with organic taper.
	leanX := W * rng.rangeF(-0.04, 0.04)
	leanZ := D * rng.rangeF(-0.03, 0.03)
	mmnhAddStandingStone(b.granite, mmnhVec(0, 0, 0), H, W*0.48, D*0.46, W*0.24, D*0.22, 12, 10, leanX, leanZ, 0.09, rng)

	// 2. Thick mossy cap crowning the top and spilling down the upper shoulders.
	capY := H * 0.94
	mmnhAddBoulder(b.moss, mmnhVec(leanX*0.95, capY, leanZ*0.95), W*0.28, H*0.068, D*0.26, 0.3, 0.08, -0.06, rng)
	for i := 0; i < 6; i++ {
		ang := (float64(i)/6.0)*2*math.Pi + rng.rangeF(-0.2, 0.2)
		py := H * rng.rangeF(0.78, 0.91)
		t := py / H
		rx := mmnhLerp(W*0.48, W*0.24, math.Pow(t, 0.88))
		rz := mmnhLerp(D*0.46, D*0.22, math.Pow(t, 0.88))
		px := leanX*t + math.Cos(ang)*rx*0.86
		pz := leanZ*t + math.Sin(ang)*rz*0.86
		mmnhAddBoulder(b.moss, mmnhVec(px, py, pz), W*rng.rangeF(0.10, 0.16), H*rng.rangeF(0.035, 0.06), D*rng.rangeF(0.10, 0.16), ang, 0.15, -0.15, rng)
	}

	// Ground mossy mounds around the root flare.
	for i := 0; i < 8; i++ {
		ang := (float64(i)/8.0)*2*math.Pi + rng.rangeF(-0.2, 0.2)
		px := math.Cos(ang) * W * rng.rangeF(0.45, 0.72)
		pz := math.Sin(ang) * D * rng.rangeF(0.48, 0.78)
		mmnhAddBoulder(b.moss, mmnhVec(px, H*0.025, pz), W*rng.rangeF(0.13, 0.21), H*rng.rangeF(0.03, 0.055), D*rng.rangeF(0.14, 0.22), ang, 0.1, 0.1, rng)
	}

	// 3. Twisting gnarled wood roots climbing from ground flare around the shaft.
	rootCount := 5
	for i := 0; i < rootCount; i++ {
		startAng := (float64(i)/float64(rootCount))*2*math.Pi + rng.rangeF(-0.22, 0.22)
		maxFrac := rng.rangeF(0.55, 0.84)
		twistDir := 1.0
		if i%2 == 1 {
			twistDir = -1.0
		}
		twistTurns := rng.rangeF(0.55, 0.95) * twistDir
		steps := 18
		pts := make([]mmnhVec3, 0, steps+1)
		for s := 0; s <= steps; s++ {
			u := float64(s) / float64(steps)
			y := u * H * maxFrac
			t := y / H
			rx := mmnhLerp(W*0.48, W*0.24, math.Pow(t, 0.88))
			rz := mmnhLerp(D*0.46, D*0.22, math.Pow(t, 0.88))
			// Flare outward at the base into grounding buttress roots.
			flare := 1.0 + 0.65*math.Pow(1.0-u, 3.0)
			ang := startAng + u*twistTurns*2*math.Pi + 0.18*math.Sin(u*math.Pi*3.0)
			px := leanX*t + math.Cos(ang)*rx*flare*1.04
			pz := leanZ*t + math.Sin(ang)*rz*flare*1.04
			pts = append(pts, mmnhVec(px, y, pz))
		}
		rBase := math.Max(0.035, math.Min(W, D)*0.095)
		rTip := rBase * 0.22
		mmnhAddTubePath(b.roots, pts, rBase, rTip, 7)
	}

	// 4. Hanging braided-cord collar and dangling talisman charms around upper neck.
	collarY := H * 0.72
	collarT := collarY / H
	collarRX := mmnhLerp(W*0.48, W*0.24, math.Pow(collarT, 0.88)) * 1.12
	collarRZ := mmnhLerp(D*0.46, D*0.22, math.Pow(collarT, 0.88)) * 1.12
	cordR := math.Max(0.012, math.Min(W, D)*0.022)

	// Two braided wraps around the neck.
	for wrap := 0; wrap < 2; wrap++ {
		ringPts := make([]mmnhVec3, 0, 25)
		yOff := float64(wrap) * cordR * 2.1
		for i := 0; i <= 24; i++ {
			ang := (float64(i) / 24.0) * 2 * math.Pi
			sag := -math.Cos(ang) * H * 0.018
			px := leanX*collarT + math.Cos(ang)*collarRX
			pz := leanZ*collarT + math.Sin(ang)*collarRZ
			ringPts = append(ringPts, mmnhVec(px, collarY+yOff+sag, pz))
		}
		mmnhAddTubePath(b.cord, ringPts, cordR, cordR, 6)
	}

	// 4 hanging braided cord charms with carved wooden/stone beads.
	charmAngles := []float64{-0.42 * math.Pi, -0.18 * math.Pi, 0.18 * math.Pi, 0.42 * math.Pi}
	for i, ang := range charmAngles {
		hangLen := H * rng.rangeF(0.15, 0.22)
		startX := leanX*collarT + math.Cos(ang)*collarRX*1.02
		startZ := leanZ*collarT + math.Sin(ang)*collarRZ*1.02
		startY := collarY - math.Cos(ang)*H*0.018
		endX := startX + math.Cos(ang)*W*0.08
		endZ := startZ + math.Sin(ang)*D*0.08
		endY := startY - hangLen

		cordPts := []mmnhVec3{
			mmnhVec(startX, startY, startZ),
			mmnhVec((startX+endX)*0.5, (startY+endY)*0.5+H*0.01, (startZ+endZ)*0.5+math.Sin(float64(i))*0.02),
			mmnhVec(endX, endY, endZ),
		}
		mmnhAddTubePath(b.cord, cordPts, cordR*0.72, cordR*0.62, 5)
		// Hanging charm talisman bead at the tip.
		mmnhAddBox(b.roots, mmnhVec(endX, endY-cordR*1.6, endZ), mmnhVec(cordR*2.4, cordR*3.6, cordR*1.6), 0.12, ang, 0.08)
	}

	// 5. Glowing emerald/cyan carved spirit sigil on the front face (+Z).
	sigilY := H * 0.46
	sigilH := H * 0.26
	sigilW := W * 0.34
	strokeW := math.Max(0.014, W*0.018)
	strokeT := math.Max(0.015, D*0.028)
	frontZ := func(y float64) float64 {
		t := mmnhClamp(y/H, 0, 1)
		rz := mmnhLerp(D*0.46, D*0.22, math.Pow(t, 0.88))
		return leanZ*t + rz + strokeT*0.42
	}
	cx := leanX * (sigilY / H)
	mmnhAddForestSigil(glyph, cx, sigilY, sigilW, sigilH, strokeW, strokeT, frontZ)
}

// ---------------------------------------------------------------------------
// Carved Relief & Glyph Helpers
// ---------------------------------------------------------------------------

func mmnhAddSpiralPetroglyph(sub *mmnhSubmesh, centerX, frontZ func(float64) float64, cy, xOff, maxR, turns float64, steps int, tubeR, dir float64) {
	pts := make([]mmnhVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		u := float64(i) / float64(steps)
		r := maxR * (0.12 + 0.88*u)
		ang := dir * u * turns * 2 * math.Pi
		px := xOff + math.Cos(ang)*r
		py := cy + math.Sin(ang)*r
		pts = append(pts, mmnhVec(centerX(py)+px, py, frontZ(py)))
	}
	mmnhAddTubePath(sub, pts, tubeR*0.65, tubeR, 6)
}

func mmnhRunicRibbonPoint(W, H, u, halfSpanFrac float64) (float64, float64) {
	// Trace up left edge (0..0.34), around top arch (0.34..0.66), down right edge (0.66..1.0).
	baseY := H * 0.11
	archBaseY := H * 0.72
	archH := H * 0.16
	halfW := W * halfSpanFrac
	if u < 0.34 {
		s := u / 0.34
		y := mmnhLerp(baseY, archBaseY, s)
		taper := mmnhLerp(1.0, 0.86, s)
		return -halfW * taper, y
	}
	if u <= 0.66 {
		s := (u - 0.34) / 0.32
		ang := math.Pi * (1.0 - s) // pi -> 0
		return math.Cos(ang) * halfW * 0.86, archBaseY + math.Sin(ang)*archH
	}
	s := (u - 0.66) / 0.34
	y := mmnhLerp(archBaseY, baseY, s)
	taper := mmnhLerp(0.86, 1.0, s)
	return halfW * taper, y
}

// mmnhAddElderRune builds one of 5 stylized Elder Futhark runes on the +Z face.
func mmnhAddElderRune(sub *mmnhSubmesh, kind int, cx, cy, z, w, h, strokeW, strokeT float64) {
	seg := func(x0, y0, x1, y1 float64) {
		p0 := mmnhVec(cx+x0*w, cy+y0*h, z)
		p1 := mmnhVec(cx+x1*w, cy+y1*h, z)
		mmnhAddCarvedStroke(sub, p0, p1, strokeW, strokeT)
	}
	switch kind % 5 {
	case 0: // Algiz (protection)
		seg(0, -0.5, 0, 0.5)
		seg(0, 0.08, -0.45, 0.48)
		seg(0, 0.08, 0.45, 0.48)
	case 1: // Ansuz (wisdom)
		seg(-0.22, -0.5, -0.22, 0.5)
		seg(-0.22, 0.46, 0.36, 0.14)
		seg(-0.22, 0.08, 0.36, -0.22)
	case 2: // Tiwaz (warrior/spear)
		seg(0, -0.5, 0, 0.5)
		seg(0, 0.5, -0.42, 0.14)
		seg(0, 0.5, 0.42, 0.14)
	case 3: // Othala (heritage)
		seg(0, 0.48, -0.38, 0.08)
		seg(0, 0.48, 0.38, 0.08)
		seg(-0.38, 0.08, 0.36, -0.48)
		seg(0.38, 0.08, -0.36, -0.48)
	default: // Raidho (journey)
		seg(-0.24, -0.5, -0.24, 0.5)
		seg(-0.24, 0.48, 0.32, 0.18)
		seg(0.32, 0.18, -0.24, -0.05)
		seg(-0.24, -0.05, 0.34, -0.48)
	}
}

// mmnhAddForestSigil builds a mystical woodland spirit sigil with a central
// diamond eye, branching antler arcs, and flanking ward strokes.
func mmnhAddForestSigil(sub *mmnhSubmesh, cx, cy, w, h, strokeW, strokeT float64, frontZ func(float64) float64) {
	seg := func(x0, y0, x1, y1 float64) {
		py0 := cy + y0*h
		py1 := cy + y1*h
		p0 := mmnhVec(cx+x0*w, py0, frontZ(py0))
		p1 := mmnhVec(cx+x1*w, py1, frontZ(py1))
		mmnhAddCarvedStroke(sub, p0, p1, strokeW, strokeT)
	}
	// Central vertical spirit axis.
	seg(0, -0.52, 0, 0.52)
	// Central diamond eye.
	seg(0, 0.22, -0.30, 0.0)
	seg(-0.30, 0.0, 0, -0.22)
	seg(0, -0.22, 0.30, 0.0)
	seg(0.30, 0.0, 0, 0.22)
	// Upper antler/branching boughs.
	seg(0, 0.26, -0.42, 0.46)
	seg(0, 0.26, 0.42, 0.46)
	seg(-0.22, 0.36, -0.26, 0.54)
	seg(0.22, 0.36, 0.26, 0.54)
	// Lower root-ward chevrons.
	seg(0, -0.28, -0.36, -0.46)
	seg(0, -0.28, 0.36, -0.46)
	// Flanking crescent ward marks.
	seg(-0.46, 0.12, -0.46, -0.12)
	seg(0.46, 0.12, 0.46, -0.12)
}

// ---------------------------------------------------------------------------
// Procedural Geometry Primitives
// ---------------------------------------------------------------------------

type mmnhVec3 struct {
	x, y, z float64
}

func mmnhVec(x, y, z float64) mmnhVec3 { return mmnhVec3{x: x, y: y, z: z} }

func (v mmnhVec3) add(o mmnhVec3) mmnhVec3 { return mmnhVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmnhVec3) sub(o mmnhVec3) mmnhVec3 { return mmnhVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmnhVec3) mul(s float64) mmnhVec3  { return mmnhVec3{v.x * s, v.y * s, v.z * s} }
func (v mmnhVec3) dot(o mmnhVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmnhVec3) cross(o mmnhVec3) mmnhVec3 {
	return mmnhVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mmnhVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmnhVec3) norm() mmnhVec3 {
	l := v.len()
	if l < 1e-12 {
		return mmnhVec3{0, 1, 0}
	}
	return mmnhVec3{v.x / l, v.y / l, v.z / l}
}

func mmnhRotateEuler(v mmnhVec3, rx, ry, rz float64) mmnhVec3 {
	// Pitch (X)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mmnhVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	// Yaw (Y)
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mmnhVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	// Roll (Z)
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mmnhVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mmnhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmnhSubmesh) addTri(v0, v1, v2 mmnhVec3, uv0, uv1, uv2 [2]float64) {
	e1 := v1.sub(v0)
	e2 := v2.sub(v0)
	n := e1.cross(e2)
	if n.len() < 1e-10 {
		return
	}
	n = n.norm()
	base := uint32(len(s.positions))
	nf := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(v0.x), Y: float32(v0.y), Z: float32(v0.z)},
		math3d.Vec3{X: float32(v1.x), Y: float32(v1.y), Z: float32(v1.z)},
		math3d.Vec3{X: float32(v2.x), Y: float32(v2.y), Z: float32(v2.z)},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mmnhSubmesh) addQuad(v0, v1, v2, v3 mmnhVec3, uv0, uv1, uv2, uv3 [2]float64) {
	s.addTri(v0, v1, v2, uv0, uv1, uv2)
	s.addTri(v0, v2, v3, uv0, uv2, uv3)
}

// mmnhAddStandingStone builds a rough-hewn tapered standing menhir shaft with
// organic craggy granite faceting, subtle lean, and a peaked crown.
func mmnhAddStandingStone(sub *mmnhSubmesh, basePos mmnhVec3, h, rxBot, rzBot, rxTop, rzTop float64, radialSegs, heightSegs int, leanX, leanZ, cragAmp float64, rng *mmnhRNG) {
	rings := make([][]mmnhVec3, heightSegs+1)
	// Per-angle ridge bias for natural vertical cleavage planes.
	ridgeBias := make([]float64, radialSegs)
	for j := 0; j < radialSegs; j++ {
		ridgeBias[j] = rng.rangeF(-cragAmp*0.65, cragAmp*0.65)
	}

	for i := 0; i <= heightSegs; i++ {
		t := float64(i) / float64(heightSegs)
		y := basePos.y + t*h
		// Slight belly bulge near lower third, tapering cleanly toward the peak.
		belly := 1.0 + 0.08*math.Sin(t*math.Pi)
		rx := mmnhLerp(rxBot, rxTop, math.Pow(t, 0.88)) * belly
		rz := mmnhLerp(rzBot, rzTop, math.Pow(t, 0.88)) * belly
		cx := basePos.x + leanX*t
		cz := basePos.z + leanZ*t

		ring := make([]mmnhVec3, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := (float64(j) / float64(radialSegs)) * 2 * math.Pi
			noise := 1.0 + ridgeBias[j] + rng.rangeF(-cragAmp*0.55, cragAmp*0.55)
			if i == 0 {
				noise = 1.0 + ridgeBias[j]*0.5
			}
			px := cx + math.Cos(ang)*rx*noise
			pz := cz + math.Sin(ang)*rz*noise
			ring[j] = mmnhVec(px, y, pz)
		}
		rings[i] = ring
	}

	// Side quads.
	for i := 0; i < heightSegs; i++ {
		v0t := float64(i) / float64(heightSegs)
		v1t := float64(i+1) / float64(heightSegs)
		for j := 0; j < radialSegs; j++ {
			jn := (j + 1) % radialSegs
			u0 := float64(j) / float64(radialSegs)
			u1 := float64(j+1) / float64(radialSegs)
			sub.addQuad(
				rings[i][j], rings[i+1][j], rings[i+1][jn], rings[i][jn],
				[2]float64{u0, v0t}, [2]float64{u0, v1t}, [2]float64{u1, v1t}, [2]float64{u1, v0t},
			)
		}
	}

	// Peaked weathered crown cap.
	apex := mmnhVec(
		basePos.x+leanX+rng.rangeF(-rxTop*0.25, rxTop*0.25),
		basePos.y+h+h*0.045,
		basePos.z+leanZ+rng.rangeF(-rzTop*0.25, rzTop*0.25),
	)
	topRing := rings[heightSegs]
	for j := 0; j < radialSegs; j++ {
		jn := (j + 1) % radialSegs
		u0 := float64(j) / float64(radialSegs)
		u1 := float64(j+1) / float64(radialSegs)
		sub.addTri(topRing[j], apex, topRing[jn], [2]float64{u0, 0.9}, [2]float64{0.5, 1.0}, [2]float64{u1, 0.9})
	}

	// Bottom cap.
	botCenter := mmnhVec(basePos.x, basePos.y, basePos.z)
	botRing := rings[0]
	for j := 0; j < radialSegs; j++ {
		jn := (j + 1) % radialSegs
		sub.addTri(botRing[j], botRing[jn], botCenter, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0.5, 0.5})
	}
}

func mmnhRunicHalfDepth(D, t float64) float64 {
	return D * 0.5 * mmnhLerp(1.0, 0.56, math.Pow(t, 1.1))
}

// mmnhAddRunicStele builds a broad, flat-faced Nordic boundary stone with
// chamfered rough-hewn edges and an arched shoulder crown.
func mmnhAddRunicStele(sub *mmnhSubmesh, H, W, D float64, heightSegs int, cragAmp float64, rng *mmnhRNG) {
	// 8-point chamfered rectangle cross-section per height ring.
	const radialSegs = 8
	rings := make([][]mmnhVec3, heightSegs+1)

	for i := 0; i <= heightSegs; i++ {
		t := float64(i) / float64(heightSegs)
		y := t * H
		// Arch taper above t = 0.72.
		wScale := mmnhLerp(1.0, 0.86, t)
		if t > 0.72 {
			u := (t - 0.72) / 0.28
			wScale *= math.Cos(u * math.Pi * 0.44)
		}
		hw := W * 0.5 * wScale
		hd := mmnhRunicHalfDepth(D, t)
		ch := math.Min(hw, hd) * 0.28

		// Keep front/back (+Z/-Z) faces flat for crisp carved relief, roughen sides slightly.
		jitterSide := func() float64 {
			if i == 0 || i == heightSegs {
				return 0
			}
			return rng.rangeF(-cragAmp, cragAmp)
		}
		jwL := hw * jitterSide()
		jwR := hw * jitterSide()

		pts := []mmnhVec3{
			mmnhVec(-hw+ch+jwL*0.3, y, hd),
			mmnhVec(hw-ch+jwR*0.3, y, hd),
			mmnhVec(hw+jwR, y, hd-ch),
			mmnhVec(hw+jwR, y, -hd+ch),
			mmnhVec(hw-ch+jwR*0.3, y, -hd),
			mmnhVec(-hw+ch+jwL*0.3, y, -hd),
			mmnhVec(-hw+jwL, y, -hd+ch),
			mmnhVec(-hw+jwL, y, hd-ch),
		}
		rings[i] = pts
	}

	for i := 0; i < heightSegs; i++ {
		v0t := float64(i) / float64(heightSegs)
		v1t := float64(i+1) / float64(heightSegs)
		for j := 0; j < radialSegs; j++ {
			jn := (j + 1) % radialSegs
			u0 := float64(j) / float64(radialSegs)
			u1 := float64(j+1) / float64(radialSegs)
			sub.addQuad(
				rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
				[2]float64{u0, v0t}, [2]float64{u1, v0t}, [2]float64{u1, v1t}, [2]float64{u0, v1t},
			)
		}
	}

	// Crown ridge cap.
	topCenter := mmnhVec(0, H+H*0.025, 0)
	topRing := rings[heightSegs]
	for j := 0; j < radialSegs; j++ {
		jn := (j + 1) % radialSegs
		sub.addTri(topRing[j], topRing[jn], topCenter, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 1})
	}
	// Bottom cap.
	botCenter := mmnhVec(0, 0, 0)
	botRing := rings[0]
	for j := 0; j < radialSegs; j++ {
		jn := (j + 1) % radialSegs
		sub.addTri(botRing[jn], botRing[j], botCenter, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 0.5})
	}
}

// mmnhAddBoulder builds a faceted displaced rock/moss boulder.
func mmnhAddBoulder(sub *mmnhSubmesh, center mmnhVec3, rx, ry, rz, yaw, pitch, roll float64, rng *mmnhRNG) {
	const latSegs = 5
	const lonSegs = 8
	rings := make([][]mmnhVec3, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := (float64(i) / float64(latSegs)) * math.Pi // 0 (top) to pi (bottom)
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]mmnhVec3, lonSegs)
		for j := 0; j < lonSegs; j++ {
			theta := (float64(j) / float64(lonSegs)) * 2 * math.Pi
			amp := 1.0
			if i > 0 && i < latSegs {
				amp = rng.rangeF(0.82, 1.18)
			}
			local := mmnhVec(
				math.Cos(theta)*sp*rx*amp,
				cp*ry*amp,
				math.Sin(theta)*sp*rz*amp,
			)
			ring[j] = mmnhRotateEuler(local, pitch, yaw, roll).add(center)
		}
		rings[i] = ring
	}
	for i := 0; i < latSegs; i++ {
		v0t := float64(i) / float64(latSegs)
		v1t := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			jn := (j + 1) % lonSegs
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)
			if i == 0 {
				sub.addTri(rings[0][0], rings[1][jn], rings[1][j], [2]float64{0.5, 0}, [2]float64{u1, v1t}, [2]float64{u0, v1t})
			} else if i == latSegs-1 {
				sub.addTri(rings[i][j], rings[i][jn], rings[latSegs][0], [2]float64{u0, v0t}, [2]float64{u1, v0t}, [2]float64{0.5, 1})
			} else {
				sub.addQuad(
					rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
					[2]float64{u0, v0t}, [2]float64{u1, v0t}, [2]float64{u1, v1t}, [2]float64{u0, v1t},
				)
			}
		}
	}
}

// mmnhAddTubePath sweeps a closed N-sided tube along a 3D polyline using a
// parallel-transport frame so roots, spirals, ribbon bands, and hemp cords
// never pinch or twist unexpectedly.
func mmnhAddTubePath(sub *mmnhSubmesh, pts []mmnhVec3, rStart, rEnd float64, sides int) {
	if len(pts) < 2 || sides < 3 {
		return
	}
	n := len(pts)
	rings := make([][]mmnhVec3, n)

	var prevT, prevN mmnhVec3
	for i := 0; i < n; i++ {
		var tangent mmnhVec3
		switch i {
		case 0:
			tangent = pts[1].sub(pts[0]).norm()
		case n - 1:
			tangent = pts[n-1].sub(pts[n-2]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}

		var normal mmnhVec3
		if i == 0 {
			up := mmnhVec(0, 1, 0)
			if math.Abs(tangent.dot(up)) > 0.92 {
				up = mmnhVec(1, 0, 0)
			}
			normal = up.cross(tangent).norm()
		} else {
			// Parallel transport previous normal onto plane perpendicular to new tangent.
			proj := prevN.sub(tangent.mul(prevN.dot(tangent)))
			if proj.len() < 1e-6 {
				up := mmnhVec(0, 1, 0)
				if math.Abs(tangent.dot(up)) > 0.92 {
					up = mmnhVec(1, 0, 0)
				}
				normal = up.cross(tangent).norm()
			} else {
				normal = proj.norm()
			}
		}
		binormal := tangent.cross(normal).norm()
		prevT = tangent
		prevN = normal
		_ = prevT

		u := float64(i) / float64(n-1)
		r := mmnhLerp(rStart, rEnd, u)
		ring := make([]mmnhVec3, sides)
		for j := 0; j < sides; j++ {
			ang := (float64(j) / float64(sides)) * 2 * math.Pi
			offset := normal.mul(math.Cos(ang) * r).add(binormal.mul(math.Sin(ang) * r))
			ring[j] = pts[i].add(offset)
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0t := float64(i) / float64(n-1)
		v1t := float64(i+1) / float64(n-1)
		for j := 0; j < sides; j++ {
			jn := (j + 1) % sides
			u0 := float64(j) / float64(sides)
			u1 := float64(j+1) / float64(sides)
			sub.addQuad(
				rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
				[2]float64{u0, v0t}, [2]float64{u1, v0t}, [2]float64{u1, v1t}, [2]float64{u0, v1t},
			)
		}
	}

	// Start and end caps.
	for j := 0; j < sides; j++ {
		jn := (j + 1) % sides
		sub.addTri(rings[0][jn], rings[0][j], pts[0], [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 0.5})
		sub.addTri(rings[n-1][j], rings[n-1][jn], pts[n-1], [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0.5})
	}
}

// mmnhAddCarvedStroke places a crisp 3D raised rune/sigil stroke between p0 and p1.
func mmnhAddCarvedStroke(sub *mmnhSubmesh, p0, p1 mmnhVec3, width, thickness float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	center := p0.add(p1).mul(0.5)
	// Stroke lies mostly in the XY plane facing +Z; compute roll angle around Z.
	roll := math.Atan2(dir.y, dir.x)
	mmnhAddBox(sub, center, mmnhVec(length+width*0.45, width, thickness), 0, 0, roll)
}

func mmnhAddBox(sub *mmnhSubmesh, center, size mmnhVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mmnhVec3{
		mmnhVec(-hx, -hy, -hz),
		mmnhVec(hx, -hy, -hz),
		mmnhVec(hx, hy, -hz),
		mmnhVec(-hx, hy, -hz),
		mmnhVec(-hx, -hy, hz),
		mmnhVec(hx, -hy, hz),
		mmnhVec(hx, hy, hz),
		mmnhVec(-hx, hy, hz),
	}
	for i := range corners {
		corners[i] = mmnhRotateEuler(corners[i], rx, ry, rz).add(center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	uv0 := [2]float64{0, 0}
	uv1 := [2]float64{1, 0}
	uv2 := [2]float64{1, 1}
	uv3 := [2]float64{0, 1}
	for _, f := range faces {
		sub.addQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], uv0, uv1, uv2, uv3)
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, Color & IO Utilities
// ---------------------------------------------------------------------------

type mmnhRNG struct {
	state uint64
}

func mmnhNewRNG(seed int64) *mmnhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmnhRNG{state: s}
}

func (r *mmnhRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmnhRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mmnhRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mmnhLerp(a, b, t float64) float64 { return a + (b-a)*t }

func mmnhClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mmnhIsFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func mmnhCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mmnhSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmnhMustParseHexLinear(hexStr string) [3]float64 {
	h := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(h) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	r, errR := strconv.ParseUint(h[0:2], 16, 8)
	g, errG := strconv.ParseUint(h[2:4], 16, 8)
	b, errB := strconv.ParseUint(h[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return [3]float64{
		mmnhSRGBToLinear(float64(r) / 255.0),
		mmnhSRGBToLinear(float64(g) / 255.0),
		mmnhSRGBToLinear(float64(b) / 255.0),
	}
}

func mmnhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrunestone-*.tmp")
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
