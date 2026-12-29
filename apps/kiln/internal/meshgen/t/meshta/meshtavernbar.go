package meshta

import (
	"errors"
	"flag"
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtvbDefaultStyle    = "medieval"
	mtvbDefaultWidth    = 3.2
	mtvbMinWidth        = 1.6
	mtvbMaxWidth        = 8.0
	mtvbDefaultDepth    = 0.75
	mtvbMinDepth        = 0.45
	mtvbMaxDepth        = 1.5
	mtvbDefaultHeight   = 1.08
	mtvbMinHeight       = 0.8
	mtvbMaxHeight       = 1.4
	mtvbDefaultStools   = 3
	mtvbMinStools       = 0
	mtvbMaxStools       = 8
	mtvbDefaultBackbar  = true
	mtvbDefaultLanterns = true
	mtvbDefaultLShape   = false
	mtvbDefaultSeed     = int64(1)
)

var MeshtavernbarCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshtavernbar",
	Summary: "Generate procedural tavern and pub bar counter GLBs with stools: a medieval innkeeper counter, a Western saloon bar and a pirate rum bar with a back bar, and free-standing pub, saloon and neon nightclub counters",
	Define:  mtvbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"pub", "pub"}, {"saloon-counter", "saloon"}, {"neon", "neon"}},
	Command: mbrcnCommand,
})

type mtvbOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Stools   int
	Backbar  bool
	Lanterns bool
	LShape   bool
	Seed     int64
}

type mtvbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stools    int        `json:"stools"`
	Backbar   bool       `json:"backbar"`
	Lanterns  bool       `json:"lanterns"`
	LShape    bool       `json:"lShape"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtvbResult struct {
	clikit.Result
	mtvbReport
}

func mtvbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		stools   int
		backbar  bool
		lanterns bool
		lShape   bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtvbDefaultStyle, "tavern bar `style`: medieval, saloon, or pirate")
	fs.Float64Var(&width, "width", mtvbDefaultWidth, "counter `width` along X in meters (1.6..8.0)")
	fs.Float64Var(&depth, "depth", mtvbDefaultDepth, "counter `depth` along Z in meters (0.45..1.5)")
	fs.Float64Var(&height, "height", mtvbDefaultHeight, "counter `height` along Y in meters (0.8..1.4)")
	fs.IntVar(&stools, "stools", mtvbDefaultStools, "number of front barstools (0..8)")
	fs.BoolVar(&backbar, "backbar", mtvbDefaultBackbar, "include back bottle shelf, mirrored cabinet, or canopy rack")
	fs.BoolVar(&lanterns, "lanterns", mtvbDefaultLanterns, "include hanging or mounted lanterns with warm emissive glow")
	fs.BoolVar(&lShape, "l-shape", mtvbDefaultLShape, "add an L-shaped side return wing to the bar counter")
	fs.Int64Var(&seed, "seed", mtvbDefaultSeed, "deterministic PRNG `seed` for bottle, tankard, and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tavernbar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tavernbar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "medieval", "saloon", "pirate":
		default:
			return clikit.Usagef("-style must be medieval, saloon, or pirate, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mtvbMinWidth || width > mtvbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mtvbMinWidth, mtvbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtvbMinDepth || depth > mtvbMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.1f], got %v", mtvbMinDepth, mtvbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mtvbMinHeight || height > mtvbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mtvbMinHeight, mtvbMaxHeight, height)
		}
		if stools < mtvbMinStools || stools > mtvbMaxStools {
			return clikit.Usagef("-stools must be in [%d, %d], got %d", mtvbMinStools, mtvbMaxStools, stools)
		}

		opts := mtvbOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Stools:   stools,
			Backbar:  backbar,
			Lanterns: lanterns,
			LShape:   lShape,
			Seed:     seed,
		}

		rep, err := mtvbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtvbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtavernbar"},
			mtvbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, stools=%d, backbar=%t, lanterns=%t, lShape=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stools, rep.Backbar, rep.Lanterns, rep.LShape, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mtvbSlots groups the 8 PBR material buckets for a tavern bar counter assembly.
type mtvbSlots struct {
	woodPrimary mtvbBuilder // bartop, main counter planks, driftwood deck
	woodTrim    mtvbBuilder // dark panels, pilasters, keg staves, barstools, backbar frame
	iron        mtvbBuilder // forged iron barrel hoops, lantern cages, hinges, brackets, chains
	brass       mtvbBuilder // burnished brass footrail, tap spigots, fittings, finials
	pewter      mtvbBuilder // pewter tankards, mugs, saloon silvered mirror surface
	glassGreen  mtvbBuilder // tinted bottle-green ale and rum bottles
	glassAmber  mtvbBuilder // tinted amber whiskey/rum bottles, tumblers, lantern glass
	lanternGlow mtvbBuilder // warm emissive lantern flame/core glow
}

func mtvbBuild(opts mtvbOptions) (*scenemodel.Built, mtvbReport, error) {
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mtvbMinWidth || opts.Width > mtvbMaxWidth {
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: width must be in [%.1f, %.1f]", mtvbMinWidth, mtvbMaxWidth)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mtvbMinDepth || opts.Depth > mtvbMaxDepth {
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: depth must be in [%.2f, %.1f]", mtvbMinDepth, mtvbMaxDepth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mtvbMinHeight || opts.Height > mtvbMaxHeight {
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: height must be in [%.1f, %.1f]", mtvbMinHeight, mtvbMaxHeight)
	}
	if opts.Stools < mtvbMinStools || opts.Stools > mtvbMaxStools {
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: stools must be in [%d, %d]", mtvbMinStools, mtvbMaxStools)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mtvbSlots

	switch opts.Style {
	case "medieval":
		mtvbBuildMedieval(&s, opts, rng)
	case "saloon":
		mtvbBuildSaloon(&s, opts, rng)
	case "pirate":
		mtvbBuildPirate(&s, opts, rng)
	default:
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: unknown style %q", opts.Style)
	}

	builders := []*mtvbBuilder{
		&s.woodPrimary,
		&s.woodTrim,
		&s.iron,
		&s.brass,
		&s.pewter,
		&s.glassGreen,
		&s.glassAmber,
		&s.lanternGlow,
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
		return nil, mtvbReport{}, errors.New("gen mesh tavernbar: generated empty geometry")
	}

	// Ground cleanly on y = 0.
	if math.Abs(minY) > 1e-7 {
		for _, b := range builders {
			b.translateY(-minY)
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		totalTris += len(b.idx) / 3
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

	mats := mtvbMaterials(opts.Style, opts.Lanterns)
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
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "tavernbar_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mtvbReport{}, fmt.Errorf("gen mesh tavernbar: attach node: %w", err)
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

	rep := mtvbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stools:    opts.Stools,
		Backbar:   opts.Backbar,
		Lanterns:  opts.Lanterns,
		LShape:    opts.LShape,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtvbCleanVec3(bMin),
		BoundsMax: mtvbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtvbWriteGLB(outPath string, opts mtvbOptions) (mtvbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtvbReport{}, errors.New("gen mesh tavernbar: output path is required")
	}

	built, rep, err := mtvbBuild(opts)
	if err != nil {
		return mtvbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtvbReport{}, fmt.Errorf("gen mesh tavernbar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtvbReport{}, fmt.Errorf("gen mesh tavernbar: mkdir: %w", err)
	}
	if err := mtvbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtvbReport{}, fmt.Errorf("gen mesh tavernbar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtvbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtavernbar-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// mtvbMaterials returns the 8 PBR materials ordered as:
// [0] woodPrimary, [1] woodTrim, [2] iron, [3] brass,
// [4] pewter, [5] glassGreen, [6] glassAmber, [7] lanternGlow.
func mtvbMaterials(style string, lanterns bool) [8]scenemodel.Material {
	woodPrimCol := math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.13, W: 1}
	woodPrimRough := float32(0.72)
	woodTrimCol := math3d.Vec4{X: 0.21, Y: 0.13, Z: 0.08, W: 1}
	woodTrimRough := float32(0.78)
	pewterCol := math3d.Vec4{X: 0.58, Y: 0.60, Z: 0.63, W: 1}
	pewterMet := float32(0.82)
	pewterRough := float32(0.34)
	pewterName := "tavernbar_pewter"

	switch style {
	case "saloon":
		woodPrimCol = math3d.Vec4{X: 0.30, Y: 0.11, Z: 0.07, W: 1} // polished mahogany
		woodPrimRough = 0.36
		woodTrimCol = math3d.Vec4{X: 0.17, Y: 0.07, Z: 0.04, W: 1} // deep walnut trim
		woodTrimRough = 0.42
		pewterCol = math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.86, W: 1} // silvered mirror & pewter
		pewterMet = 0.94
		pewterRough = 0.08
		pewterName = "tavernbar_mirror_pewter"
	case "pirate":
		woodPrimCol = math3d.Vec4{X: 0.40, Y: 0.34, Z: 0.26, W: 1} // weathered driftwood planks
		woodPrimRough = 0.84
		woodTrimCol = math3d.Vec4{X: 0.20, Y: 0.15, Z: 0.10, W: 1} // tarred oak rum casks & rope
		woodTrimRough = 0.80
	}

	var glowEmissive math3d.Vec3
	if lanterns {
		glowEmissive = math3d.Vec3{X: 2.4, Y: 1.5, Z: 0.45}
	}

	return [8]scenemodel.Material{
		{
			Name:      "tavernbar_wood_" + style,
			BaseColor: woodPrimCol,
			Metallic:  0.02,
			Roughness: woodPrimRough,
		},
		{
			Name:      "tavernbar_trim_" + style,
			BaseColor: woodTrimCol,
			Metallic:  0.03,
			Roughness: woodTrimRough,
		},
		{
			Name:      "tavernbar_forged_iron",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.20, W: 1},
			Metallic:  0.88,
			Roughness: 0.46,
		},
		{
			Name:      "tavernbar_burnished_brass",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.24, W: 1},
			Metallic:  0.92,
			Roughness: 0.24,
		},
		{
			Name:      pewterName,
			BaseColor: pewterCol,
			Metallic:  pewterMet,
			Roughness: pewterRough,
		},
		{
			Name:      "tavernbar_glass_green",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.42, Z: 0.22, W: 1},
			Metallic:  0.05,
			Roughness: 0.12,
		},
		{
			Name:      "tavernbar_glass_amber",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.34, Z: 0.10, W: 1},
			Metallic:  0.05,
			Roughness: 0.14,
		},
		{
			Name:      "tavernbar_lantern_glow",
			BaseColor: math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.34, W: 1},
			Metallic:  0.0,
			Roughness: 0.20,
			Emissive:  glowEmissive,
		},
	}
}

// -----------------------------------------------------------------------------
// Style 1: Medieval Fantasy Innkeeper Tavern Counter
// -----------------------------------------------------------------------------

func mtvbBuildMedieval(s *mtvbSlots, opts mtvbOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := 0.085
	bodyH := h - topThick
	bodyD := d * 0.76
	frontZ := bodyD * 0.5
	backZ := -bodyD * 0.5

	// Heavy timber base plinth & footrest rail.
	s.woodTrim.addBox([3]float64{0, 0.055, 0}, [3]float64{w - 0.04, 0.11, bodyD + 0.06}, 0)
	s.woodTrim.addBox([3]float64{0, 0.06, frontZ + 0.11}, [3]float64{w - 0.18, 0.07, 0.09}, 0)

	// Main recessed carcass.
	s.woodTrim.addBox([3]float64{0, 0.11 + (bodyH-0.11)*0.5, 0}, [3]float64{w - 0.12, bodyH - 0.11, bodyD - 0.04}, 0)

	// Under-counter bartender shelves on the -Z side.
	s.woodPrimary.addBox([3]float64{0, bodyH * 0.45, backZ + 0.02}, [3]float64{w - 0.24, 0.035, bodyD * 0.45}, 0)

	// Paneled timber front: corner posts, intermediate stiles, top/bottom rails, and recessed panels.
	panelCount := int(math.Max(2, math.Round(w/0.75)))
	postW := 0.11
	spanW := w - postW
	for i := 0; i <= panelCount; i++ {
		px := -spanW*0.5 + float64(i)*spanW/float64(panelCount)
		s.woodPrimary.addBox([3]float64{px, bodyH * 0.5, frontZ}, [3]float64{postW, bodyH, 0.08}, 0)
		// Forged iron corner/post strap bands.
		s.iron.addBox([3]float64{px, 0.18, frontZ + 0.043}, [3]float64{postW + 0.01, 0.035, 0.012}, 0)
		s.iron.addBox([3]float64{px, bodyH - 0.08, frontZ + 0.043}, [3]float64{postW + 0.01, 0.035, 0.012}, 0)
		// Carved wooden corbel bracket supporting the overhanging bartop.
		s.woodTrim.addBox([3]float64{px, bodyH - 0.09, frontZ + 0.085}, [3]float64{0.07, 0.16, 0.11}, 0)
		s.woodTrim.addBox([3]float64{px, bodyH - 0.19, frontZ + 0.055}, [3]float64{0.06, 0.09, 0.06}, 0)
	}
	// Horizontal front rails and vertical plank panels between stiles.
	s.woodPrimary.addBox([3]float64{0, 0.17, frontZ + 0.005}, [3]float64{w - 0.08, 0.075, 0.065}, 0)
	s.woodPrimary.addBox([3]float64{0, bodyH - 0.05, frontZ + 0.005}, [3]float64{w - 0.08, 0.08, 0.065}, 0)
	cellW := spanW / float64(panelCount)
	for i := 0; i < panelCount; i++ {
		cx := -spanW*0.5 + (float64(i)+0.5)*cellW
		innerW := cellW - postW - 0.04
		if innerW > 0.08 {
			s.woodPrimary.addBox([3]float64{cx, 0.17 + (bodyH-0.25)*0.5, frontZ - 0.01}, [3]float64{innerW, bodyH - 0.30, 0.03}, 0)
			// Diagonal timber cross brace inside each bay for medieval character.
			braceLen := math.Hypot(innerW*0.86, (bodyH-0.34)*0.86)
			ang := math.Atan2(bodyH-0.34, innerW)
			s.woodTrim.addBoxRotZ([3]float64{cx, 0.17 + (bodyH-0.25)*0.5, frontZ + 0.01}, [3]float64{braceLen, 0.045, 0.025}, ang)
		}
	}

	// Side end-posts and paneled ends.
	for _, side := range []float64{-1, 1} {
		ex := side * (w*0.5 - 0.055)
		s.woodPrimary.addBox([3]float64{ex, bodyH * 0.5, backZ}, [3]float64{0.10, bodyH, 0.08}, 0)
		s.woodPrimary.addBox([3]float64{ex, bodyH * 0.5, 0}, [3]float64{0.06, bodyH - 0.12, bodyD - 0.08}, 0)
	}

	// Rough-hewn overhanging oak bartop (3 parallel planks with subtle bevel seams).
	plankCount := 3
	plankD := (d - 0.02) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -d*0.5 + 0.01 + (float64(i)+0.5)*plankD
		s.woodPrimary.addBox([3]float64{0, h - topThick*0.5, pz}, [3]float64{w + 0.14, topThick, plankD - 0.008}, 0)
	}
	// Front molded oak edge trim.
	s.woodTrim.addBox([3]float64{0, h - topThick*0.6, d*0.5 + 0.012}, [3]float64{w + 0.16, topThick * 0.65, 0.028}, 0)

	// Optional L-shaped side return wing on +X extending toward -Z.
	if opts.LShape {
		wingLen := math.Min(w*0.42, 1.45)
		mtvbAddLReturnWing(s, w*0.5-bodyD*0.5, -d*0.5-wingLen*0.5, bodyD, wingLen, h, topThick, "medieval")
	}

	// Side cradle on -X holding twin iron-banded ale kegs with brass tap spigots.
	kegX := -w*0.5 - 0.42
	// Timber cradle trestle.
	s.woodTrim.addBox([3]float64{kegX - 0.18, 0.24, 0}, [3]float64{0.08, 0.48, 0.62}, 0)
	s.woodTrim.addBox([3]float64{kegX + 0.18, 0.24, 0}, [3]float64{0.08, 0.48, 0.62}, 0)
	s.woodTrim.addBox([3]float64{kegX, 0.44, -0.22}, [3]float64{0.46, 0.07, 0.08}, 0)
	s.woodTrim.addBox([3]float64{kegX, 0.44, 0.22}, [3]float64{0.46, 0.07, 0.08}, 0)
	// Lower horizontal keg resting on cradle, facing +Z.
	mtvbAddHorizontalKeg(s, [3]float64{kegX, 0.68, 0}, 0.24, 0.64, true)
	// Upright reserve keg beside it.
	mtvbAddUprightBarrel(s, [3]float64{kegX - 0.02, 0.0, -0.68}, 0.25, 0.72, false)

	// Overhead hanging timber gantry beam with wrought-iron lanterns.
	beamY := h + 1.28
	postX := w*0.5 - 0.12
	for _, side := range []float64{-1, 1} {
		px := side * postX
		s.woodTrim.addBox([3]float64{px, h + (beamY-h)*0.5, 0}, [3]float64{0.11, beamY - h, 0.11}, 0)
		// Iron collar base where post meets bartop.
		s.iron.addBox([3]float64{px, h + 0.04, 0}, [3]float64{0.135, 0.08, 0.135}, 0)
		// Diagonal knee brace into overhead beam.
		s.woodTrim.addBoxRotZ([3]float64{px - side*0.18, beamY - 0.22, 0}, [3]float64{0.42, 0.065, 0.065}, side*0.78)
	}
	// Main overhead crossbeam.
	s.woodPrimary.addBox([3]float64{0, beamY, 0}, [3]float64{w + 0.30, 0.13, 0.13}, 0)
	s.iron.addBox([3]float64{-postX, beamY, 0}, [3]float64{0.14, 0.145, 0.145}, 0)
	s.iron.addBox([3]float64{postX, beamY, 0}, [3]float64{0.14, 0.145, 0.145}, 0)

	if opts.Lanterns {
		lanternCount := 2
		if w >= 4.2 {
			lanternCount = 3
		}
		for i := 0; i < lanternCount; i++ {
			t := (float64(i) + 0.5) / float64(lanternCount)
			lx := -w*0.36 + t*(w*0.72)
			mtvbAddHangingLantern(s, [3]float64{lx, beamY - 0.06, 0.02}, 0.28, true)
		}
	}

	// Row of pewter tankards & ale bottles on the bartop.
	mtvbPopulateCounterProps(s, w, d, h, "medieval", rng)

	// Back bottle shelf unit behind the bartender.
	if opts.Backbar {
		mtvbBuildMedievalBackbar(s, w, d, h, rng)
	}

	// Front tall wooden barstools.
	mtvbAddBarstoolRow(s, opts.Stools, w, d*0.5+0.44, h*0.68, "medieval", rng)
}

func mtvbBuildMedievalBackbar(s *mtvbSlots, w, d, h float64, rng *rand.Rand) {
	rackW := math.Min(w*0.88, 3.8)
	rackD := 0.36
	rackH := h + 1.12
	rackZ := -d*0.5 - 1.08

	// Back plank wall.
	s.woodTrim.addBox([3]float64{0, rackH * 0.5, rackZ - rackD*0.5 + 0.024}, [3]float64{rackW, rackH, 0.04}, 0)
	// Side uprights & middle divider.
	dividers := 3
	if rackW >= 3.0 {
		dividers = 4
	}
	for i := 0; i < dividers; i++ {
		px := -rackW*0.5 + 0.04 + float64(i)*(rackW-0.08)/float64(dividers-1)
		s.woodPrimary.addBox([3]float64{px, rackH * 0.5, rackZ}, [3]float64{0.075, rackH, rackD}, 0)
	}
	// Top cornice beam.
	s.woodPrimary.addBox([3]float64{0, rackH + 0.04, rackZ + 0.02}, [3]float64{rackW + 0.14, 0.09, rackD + 0.08}, 0)

	// 4 shelves stocked with bottles and tankards.
	shelfYs := []float64{0.42, 0.92, 1.40, 1.84}
	for si, sy := range shelfYs {
		if sy > rackH-0.12 {
			continue
		}
		s.woodPrimary.addBox([3]float64{0, sy, rackZ + 0.01}, [3]float64{rackW - 0.06, 0.04, rackD - 0.02}, 0)
		// Stock upper shelves with bottles & tankards.
		if si >= 1 {
			slots := int(math.Max(4, math.Floor((rackW-0.3)/0.24)))
			for j := 0; j < slots; j++ {
				bx := -rackW*0.44 + (float64(j)+0.5)*(rackW*0.88)/float64(slots) + (rng.Float64()-0.5)*0.03
				bz := rackZ + (rng.Float64()-0.5)*0.06
				roll := rng.Float64()
				if roll < 0.22 {
					mtvbAddTankard(s, [3]float64{bx, sy + 0.02, bz}, rng.Float64()*math.Pi*2, false)
				} else if roll < 0.62 {
					mtvbAddBottle(s, [3]float64{bx, sy + 0.02, bz}, 0.26+rng.Float64()*0.05, 0.038, true, "tall")
				} else {
					mtvbAddBottle(s, [3]float64{bx, sy + 0.02, bz}, 0.23+rng.Float64()*0.05, 0.042, false, "squat")
				}
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Old West Mahogany Saloon Bar
// -----------------------------------------------------------------------------

func mtvbBuildSaloon(s *mtvbSlots, opts mtvbOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := 0.075
	bodyH := h - topThick
	bodyD := d * 0.74
	frontZ := bodyD * 0.5
	backZ := -bodyD * 0.5

	// Stepped mahogany base plinth.
	s.woodTrim.addBox([3]float64{0, 0.045, 0}, [3]float64{w + 0.02, 0.09, bodyD + 0.08}, 0)
	s.woodPrimary.addBox([3]float64{0, 0.11, 0}, [3]float64{w - 0.02, 0.04, bodyD + 0.04}, 0)

	// Main mahogany carcass & bartender under-shelf.
	s.woodPrimary.addBox([3]float64{0, 0.13 + (bodyH-0.13)*0.5, 0}, [3]float64{w - 0.08, bodyH - 0.13, bodyD - 0.02}, 0)
	s.woodTrim.addBox([3]float64{0, bodyH * 0.46, backZ + 0.02}, [3]float64{w - 0.20, 0.032, bodyD * 0.42}, 0)

	// Carved front pilasters & raised molded mahogany panels.
	bays := int(math.Max(2, math.Round(w/0.78)))
	pilasterW := 0.095
	spanW := w - pilasterW
	for i := 0; i <= bays; i++ {
		px := -spanW*0.5 + float64(i)*spanW/float64(bays)
		// Pilaster shaft.
		s.woodTrim.addBox([3]float64{px, 0.13 + (bodyH-0.16)*0.5, frontZ + 0.015}, [3]float64{pilasterW, bodyH - 0.16, 0.065}, 0)
		// Pilaster base plinth & carved capital.
		s.woodPrimary.addBox([3]float64{px, 0.17, frontZ + 0.025}, [3]float64{pilasterW + 0.03, 0.07, 0.08}, 0)
		s.woodPrimary.addBox([3]float64{px, bodyH - 0.06, frontZ + 0.03}, [3]float64{pilasterW + 0.04, 0.08, 0.09}, 0)
		// Decorative brass capital stud.
		s.brass.addSphere([3]float64{px, bodyH - 0.06, frontZ + 0.076}, 0.016, 8, 6)
	}
	cellW := spanW / float64(bays)
	for i := 0; i < bays; i++ {
		cx := -spanW*0.5 + (float64(i)+0.5)*cellW
		pw := cellW - pilasterW - 0.08
		if pw > 0.10 {
			// Outer molded panel frame and raised inner bevel panel.
			s.woodTrim.addBox([3]float64{cx, 0.15 + (bodyH-0.20)*0.5, frontZ + 0.006}, [3]float64{pw, bodyH - 0.28, 0.026}, 0)
			s.woodPrimary.addBox([3]float64{cx, 0.15 + (bodyH-0.20)*0.5, frontZ + 0.020}, [3]float64{pw - 0.07, bodyH - 0.36, 0.022}, 0)
		}
	}

	// Thick beveled mahogany bartop with overhanging bullnose drink lip.
	s.woodPrimary.addBox([3]float64{0, h - topThick*0.5, 0.02}, [3]float64{w + 0.18, topThick, d + 0.04}, 0)
	s.woodTrim.addBox([3]float64{0, h - topThick - 0.02, 0.02}, [3]float64{w + 0.12, 0.04, d - 0.04}, 0)
	// Front rounded mahogany armrest rail (cylinder along X).
	s.woodPrimary.addCylinderBetween([3]float64{-w*0.5 - 0.09, h - 0.02, d*0.5 + 0.04}, [3]float64{w*0.5 + 0.09, h - 0.02, d*0.5 + 0.04}, 0.032, 12, true)

	// Burnished brass footrail along front with floor & kickplate brackets.
	railY := 0.16
	railZ := frontZ + 0.20
	s.brass.addCylinderBetween([3]float64{-w*0.5 + 0.06, railY, railZ}, [3]float64{w*0.5 - 0.06, railY, railZ}, 0.022, 14, true)
	bracketCount := int(math.Max(3, math.Round(w/0.95)+1))
	for i := 0; i < bracketCount; i++ {
		bx := -w*0.44 + float64(i)*(w*0.88)/float64(bracketCount-1)
		// Floor flange + vertical post + horizontal strut to plinth.
		s.brass.addCylinderY([3]float64{bx, 0.008, railZ}, 0.042, 0.016, 12)
		s.brass.addCylinderBetween([3]float64{bx, 0.016, railZ}, [3]float64{bx, railY, railZ}, 0.014, 10, false)
		s.brass.addCylinderBetween([3]float64{bx, railY, railZ}, [3]float64{bx, railY, frontZ + 0.02}, 0.013, 10, false)
		s.brass.addSphere([3]float64{bx, railY, railZ}, 0.028, 10, 8)
	}

	// Swinging saloon half-gate on the -X side (pass-through batwing gate).
	gateW := 0.62
	gateH := bodyH * 0.72
	gateX := -w*0.5 - gateW*0.5 - 0.02
	gateY := 0.24 + gateH*0.5
	// Gate outer stiles & rails.
	s.woodPrimary.addBox([3]float64{gateX - gateW*0.5 + 0.025, gateY, 0}, [3]float64{0.045, gateH, 0.04}, 0)
	s.woodPrimary.addBox([3]float64{gateX + gateW*0.5 - 0.025, gateY, 0}, [3]float64{0.045, gateH, 0.04}, 0)
	s.woodPrimary.addBox([3]float64{gateX, gateY + gateH*0.5 - 0.025, 0}, [3]float64{gateW, 0.05, 0.04}, 0)
	s.woodPrimary.addBox([3]float64{gateX, gateY - gateH*0.5 + 0.025, 0}, [3]float64{gateW, 0.05, 0.04}, 0)
	// Slatted louver bars inside gate.
	for k := 0; k < 5; k++ {
		sy := (gateY - gateH*0.36) + float64(k)*(gateH*0.72)/4.0
		s.woodTrim.addBox([3]float64{gateX, sy, 0}, [3]float64{gateW - 0.09, 0.032, 0.022}, 0)
	}
	// Forged iron strap hinges attaching gate to counter end.
	for _, hy := range []float64{gateY - gateH*0.30, gateY + gateH*0.30} {
		s.iron.addBox([3]float64{-w*0.5 - 0.02, hy, 0.022}, [3]float64{0.12, 0.032, 0.012}, 0)
		s.iron.addCylinderY([3]float64{-w*0.5 - 0.02, hy, 0.028}, 0.012, 0.055, 8)
	}

	// Optional L-shaped side return wing on +X.
	if opts.LShape {
		wingLen := math.Min(w*0.42, 1.45)
		mtvbAddLReturnWing(s, w*0.5-bodyD*0.5, -d*0.5-wingLen*0.5, bodyD, wingLen, h, topThick, "saloon")
	}

	// Mirrored back-bar cabinet behind the bartender.
	if opts.Backbar {
		mtvbBuildSaloonBackbar(s, w, d, h, opts.Lanterns, rng)
	} else if opts.Lanterns {
		// Countertop brass oil lamps when backbar is disabled.
		mtvbAddPostLantern(s, [3]float64{-w * 0.38, h, -d * 0.25}, true)
		mtvbAddPostLantern(s, [3]float64{w * 0.38, h, -d * 0.25}, true)
	}

	// Whiskey bottles & glasses on the saloon bartop.
	mtvbPopulateCounterProps(s, w, d, h, "saloon", rng)

	// Front mahogany saloon barstools with brass foot-rings.
	mtvbAddBarstoolRow(s, opts.Stools, w, d*0.5+0.46, h*0.69, "saloon", rng)
}

func mtvbBuildSaloonBackbar(s *mtvbSlots, w, d, h float64, lanterns bool, rng *rand.Rand) {
	cabW := math.Min(w*0.94, 4.2)
	cabD := 0.44
	lowerH := h * 0.86
	upperH := 1.48
	totalH := lowerH + upperH
	cabZ := -d*0.5 - 1.12

	// Lower credenza cabinet with paneled doors.
	s.woodPrimary.addBox([3]float64{0, lowerH * 0.5, cabZ}, [3]float64{cabW, lowerH, cabD}, 0)
	s.woodTrim.addBox([3]float64{0, lowerH + 0.025, cabZ + 0.02}, [3]float64{cabW + 0.08, 0.05, cabD + 0.06}, 0)
	doorCount := int(math.Max(2, math.Round(cabW/0.75)))
	doorSpan := cabW - 0.16
	doorW := doorSpan / float64(doorCount)
	for i := 0; i < doorCount; i++ {
		dx := -doorSpan*0.5 + (float64(i)+0.5)*doorW
		s.woodTrim.addBox([3]float64{dx, lowerH * 0.5, cabZ + cabD*0.5 + 0.008}, [3]float64{doorW - 0.06, lowerH - 0.16, 0.022}, 0)
		s.brass.addSphere([3]float64{dx + doorW*0.32, lowerH * 0.55, cabZ + cabD*0.5 + 0.03}, 0.014, 8, 6)
	}

	// Upper backbar frame: rear panel, side & center fluted columns, ornate pediment crown.
	s.woodTrim.addBox([3]float64{0, lowerH + upperH*0.5, cabZ - cabD*0.5 + 0.03}, [3]float64{cabW, upperH, 0.06}, 0)
	colXs := []float64{-cabW*0.5 + 0.08, -cabW * 0.24, cabW * 0.24, cabW*0.5 - 0.08}
	for _, cx := range colXs {
		s.woodPrimary.addCylinderY([3]float64{cx, lowerH + upperH*0.5, cabZ + 0.04}, 0.046, upperH-0.12, 12)
		s.woodTrim.addBox([3]float64{cx, lowerH + 0.08, cabZ + 0.04}, [3]float64{0.12, 0.12, 0.12}, 0)
		s.woodTrim.addBox([3]float64{cx, totalH - 0.08, cabZ + 0.04}, [3]float64{0.13, 0.12, 0.13}, 0)
	}

	// Crown cornice and central triangular/stepped saloon pediment crest.
	s.woodPrimary.addBox([3]float64{0, totalH + 0.04, cabZ + 0.03}, [3]float64{cabW + 0.16, 0.10, cabD*0.65 + 0.10}, 0)
	s.woodTrim.addBox([3]float64{0, totalH + 0.14, cabZ + 0.02}, [3]float64{cabW * 0.54, 0.14, 0.12}, 0)
	s.woodPrimary.addBox([3]float64{0, totalH + 0.25, cabZ + 0.02}, [3]float64{cabW * 0.30, 0.10, 0.10}, 0)
	s.brass.addSphere([3]float64{0, totalH + 0.34, cabZ + 0.04}, 0.042, 12, 8)

	// Central silvered mirror panel framed in carved trim.
	mirW := cabW*0.44 - 0.10
	mirH := upperH * 0.72
	mirY := lowerH + upperH*0.52
	s.woodPrimary.addBox([3]float64{0, mirY, cabZ - cabD*0.5 + 0.07}, [3]float64{mirW + 0.08, mirH + 0.08, 0.035}, 0)
	s.pewter.addBox([3]float64{0, mirY, cabZ - cabD*0.5 + 0.09}, [3]float64{mirW, mirH, 0.015}, 0)

	// Side display shelves flanking the mirror, plus lower mirror ledge with whiskey bottles & glasses.
	for _, side := range []float64{-1, 1} {
		sx := side * cabW * 0.36
		sw := cabW*0.24 - 0.10
		for _, sy := range []float64{lowerH + 0.44, lowerH + 0.86, lowerH + 1.24} {
			s.woodPrimary.addBox([3]float64{sx, sy, cabZ + 0.01}, [3]float64{sw, 0.032, cabD * 0.52}, 0)
			if sw > 0.20 {
				cnt := int(math.Max(2, math.Floor(sw/0.14)))
				for k := 0; k < cnt; k++ {
					bx := sx - sw*0.36 + (float64(k)+0.5)*(sw*0.72)/float64(cnt)
					mtvbAddBottle(s, [3]float64{bx, sy + 0.016, cabZ + 0.02}, 0.25+rng.Float64()*0.04, 0.035, rng.Float64() < 0.25, "whiskey")
				}
			}
		}
	}

	// Row of whiskey bottles & rocks glasses on the credenza top in front of the mirror.
	credSlots := int(math.Max(5, math.Floor(cabW/0.30)))
	for i := 0; i < credSlots; i++ {
		bx := -cabW*0.42 + (float64(i)+0.5)*(cabW*0.84)/float64(credSlots)
		if rng.Float64() < 0.35 {
			mtvbAddGlass(s, [3]float64{bx, lowerH + 0.05, cabZ + 0.12})
		} else {
			mtvbAddBottle(s, [3]float64{bx, lowerH + 0.05, cabZ + 0.08}, 0.26+rng.Float64()*0.04, 0.036, rng.Float64() < 0.2, "whiskey")
		}
	}

	// Brass wall-sconce lanterns flanking the central mirror.
	if lanterns {
		for _, side := range []float64{-1, 1} {
			lx := side * (cabW * 0.24)
			mtvbAddPostLantern(s, [3]float64{lx, lowerH + upperH*0.64, cabZ + 0.14}, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Pirate Dockside Rum Bar
// -----------------------------------------------------------------------------

func mtvbBuildPirate(s *mtvbSlots, opts mtvbOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topThick := 0.08
	caskH := h - topThick

	// Twin (or triple for wide counters) upright iron-banded rum casks supporting the ship-plank counter.
	caskCount := 2
	if w >= 4.4 {
		caskCount = 3
	}
	caskR := math.Min(d*0.44, 0.32)
	for i := 0; i < caskCount; i++ {
		var cx float64
		if caskCount == 2 {
			cx = -w*0.36 + float64(i)*(w*0.72)
		} else {
			cx = -w*0.40 + float64(i)*(w*0.40)
		}
		mtvbAddUprightBarrel(s, [3]float64{cx, 0, 0}, caskR, caskH, false)
		// Rope lashing collar around upper cask rim.
		mtvbAddRopeCoil(s, [3]float64{cx, caskH - 0.08, 0}, caskR*0.95, 0.022, 2)
	}

	// Weathered driftwood & ship-plank front apron spanning between the rum casks.
	apronW := w - caskR*1.4
	plankRows := 5
	rowH := (caskH - 0.14) / float64(plankRows)
	for r := 0; r < plankRows; r++ {
		py := 0.08 + (float64(r)+0.5)*rowH
		jitterZ := (rng.Float64() - 0.5) * 0.016
		jitterW := (rng.Float64() - 0.5) * 0.06
		s.woodPrimary.addBox([3]float64{0, py, d*0.30 + jitterZ}, [3]float64{apronW + jitterW, rowH - 0.012, 0.042}, 0)
	}
	// Diagonal driftwood cross-bracing across the front apron.
	braceLen := math.Hypot(apronW*0.78, (caskH-0.22)*0.82)
	braceAng := math.Atan2(caskH-0.22, apronW*0.78)
	s.woodTrim.addBoxRotZ([3]float64{0, caskH * 0.5, d*0.30 + 0.03}, [3]float64{braceLen, 0.055, 0.032}, braceAng)
	s.woodTrim.addBoxRotZ([3]float64{0, caskH * 0.5, d*0.30 + 0.03}, [3]float64{braceLen, 0.055, 0.032}, -braceAng)

	// Under-bar driftwood deck shelf.
	s.woodPrimary.addBox([3]float64{0, caskH * 0.42, -d * 0.12}, [3]float64{apronW, 0.038, d * 0.46}, 0)

	// Scarred ship-plank overhanging bartop (4 rough planks with slight overhang jitter).
	topPlanks := 4
	tpD := (d + 0.04) / float64(topPlanks)
	for i := 0; i < topPlanks; i++ {
		pz := -(d+0.04)*0.5 + (float64(i)+0.5)*tpD
		extraW := (rng.Float64() - 0.5) * 0.08
		s.woodPrimary.addBox([3]float64{0, h - topThick*0.5, pz}, [3]float64{w + 0.20 + extraW, topThick, tpD - 0.010}, 0)
	}
	// Forged iron corner cleats holding the ship planks.
	for _, sx := range []float64{-1, 1} {
		s.iron.addBox([3]float64{sx * (w*0.5 + 0.02), h - topThick*0.5, d * 0.44}, [3]float64{0.10, topThick + 0.01, 0.03}, 0)
	}

	// Side horizontal rum cask on driftwood chocks with brass tap spigot.
	sideKegX := -w*0.5 - 0.44
	s.woodTrim.addBox([3]float64{sideKegX, 0.10, -0.18}, [3]float64{0.42, 0.20, 0.09}, 0)
	s.woodTrim.addBox([3]float64{sideKegX, 0.10, 0.18}, [3]float64{0.42, 0.20, 0.09}, 0)
	mtvbAddHorizontalKeg(s, [3]float64{sideKegX, 0.42, 0}, 0.25, 0.64, true)

	// Optional L-shaped side return wing on +X.
	if opts.LShape {
		wingLen := math.Min(w*0.42, 1.45)
		mtvbAddLReturnWing(s, w*0.5-d*0.36, -d*0.5-wingLen*0.5, d*0.72, wingLen, h, topThick, "pirate")
	}

	// Driftwood canopy frame with ship-wheel canopy accent & hanging ship's oil lanterns.
	canopyY := h + 1.32
	postX := w*0.5 - 0.16
	for _, side := range []float64{-1, 1} {
		px := side * postX
		// Rough timber spar post rising from the counter corners.
		s.woodTrim.addCylinderY([3]float64{px, h + (canopyY-h)*0.5, -d * 0.22}, 0.062, canopyY-h+0.12, 10)
		// Rope lashing where spar meets bartop and overhead beam.
		mtvbAddRopeCoil(s, [3]float64{px, h + 0.06, -d * 0.22}, 0.075, 0.018, 3)
		mtvbAddRopeCoil(s, [3]float64{px, canopyY - 0.04, -d * 0.22}, 0.075, 0.018, 3)
	}
	// Overhead spar crossbeam & slatted driftwood canopy awning.
	s.woodPrimary.addCylinderBetween([3]float64{-postX - 0.24, canopyY, -d * 0.22}, [3]float64{postX + 0.24, canopyY, -d * 0.22}, 0.065, 10, true)
	// Angled driftwood shade slats projecting slightly forward over the bar.
	slatCount := int(math.Max(4, math.Round(w/0.45)))
	for i := 0; i < slatCount; i++ {
		sx := -postX + float64(i)*(2*postX)/float64(slatCount-1)
		s.woodPrimary.addBox([3]float64{sx, canopyY + 0.07, 0.04}, [3]float64{0.18, 0.032, d * 0.92}, 0)
	}

	// Ship-wheel canopy accent centered above the crossbeam facing patrons (+Z).
	mtvbAddShipWheel(s, [3]float64{0, canopyY + 0.22, d * 0.36}, 0.42)

	// Hanging ship's oil lanterns suspended from the overhead spar.
	if opts.Lanterns {
		mtvbAddHangingLantern(s, [3]float64{-w * 0.30, canopyY - 0.05, 0.06}, 0.30, true)
		mtvbAddHangingLantern(s, [3]float64{w * 0.30, canopyY - 0.05, 0.06}, 0.30, true)
	}

	// Back driftwood rum bottle rack behind the bartender.
	if opts.Backbar {
		mtvbBuildPirateBackbar(s, w, d, h, rng)
	}

	// Rum bottles, mugs, and a coiled rope on the bartop.
	mtvbPopulateCounterProps(s, w, d, h, "pirate", rng)
	mtvbAddRopeCoil(s, [3]float64{w * 0.36, h + 0.02, -d * 0.10}, 0.09, 0.018, 2)

	// Mini-cask / driftwood barstools along the front.
	mtvbAddBarstoolRow(s, opts.Stools, w, d*0.5+0.45, h*0.66, "pirate", rng)
}

func mtvbBuildPirateBackbar(s *mtvbSlots, w, d, h float64, rng *rand.Rand) {
	rackW := math.Min(w*0.84, 3.4)
	rackH := h + 0.96
	rackZ := -d*0.5 - 1.05

	// Twin driftwood posts & rope-lashed cross planks.
	for _, side := range []float64{-1, 1} {
		px := side * (rackW*0.5 - 0.08)
		s.woodTrim.addCylinderY([3]float64{px, rackH * 0.5, rackZ}, 0.055, rackH, 10)
		mtvbAddRopeCoil(s, [3]float64{px, rackH - 0.10, rackZ}, 0.068, 0.016, 2)
	}
	// Extra upright rum barrel tucked under the rack.
	mtvbAddUprightBarrel(s, [3]float64{-rackW * 0.25, 0, rackZ + 0.04}, 0.23, 0.66, false)

	shelfYs := []float64{0.82, 1.30, 1.74}
	for _, sy := range shelfYs {
		if sy > rackH-0.14 {
			continue
		}
		s.woodPrimary.addBox([3]float64{0, sy, rackZ + 0.02}, [3]float64{rackW, 0.042, 0.32}, 0)
		slots := int(math.Max(4, math.Floor((rackW-0.3)/0.24)))
		for j := 0; j < slots; j++ {
			bx := -rackW*0.42 + (float64(j)+0.5)*(rackW*0.84)/float64(slots) + (rng.Float64()-0.5)*0.03
			bz := rackZ + 0.02 + (rng.Float64()-0.5)*0.05
			mtvbAddBottle(s, [3]float64{bx, sy + 0.021, bz}, 0.22+rng.Float64()*0.06, 0.044, rng.Float64() < 0.5, "squat")
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Counter Wings, Props, Barstools, Barrels, Lanterns, and Ship Wheel
// -----------------------------------------------------------------------------

func mtvbAddLReturnWing(s *mtvbSlots, centerX, centerZ, wingW, wingLen, h, topThick float64, style string) {
	bodyH := h - topThick
	// Plinth & main wing carcass.
	s.woodTrim.addBox([3]float64{centerX, 0.05, centerZ}, [3]float64{wingW + 0.04, 0.10, wingLen + 0.04}, 0)
	s.woodPrimary.addBox([3]float64{centerX, 0.10 + (bodyH-0.10)*0.5, centerZ}, [3]float64{wingW - 0.04, bodyH - 0.10, wingLen - 0.04}, 0)
	// Outer side panel molding facing +X.
	s.woodTrim.addBox([3]float64{centerX + wingW*0.5 - 0.01, 0.14 + (bodyH-0.20)*0.5, centerZ}, [3]float64{0.03, bodyH - 0.28, wingLen - 0.18}, 0)
	// Overhanging bartop for the return wing.
	s.woodPrimary.addBox([3]float64{centerX, h - topThick*0.5, centerZ}, [3]float64{wingW + 0.14, topThick, wingLen + 0.08}, 0)
	if style == "saloon" {
		// Brass footrail along the outer +X side of the wing.
		s.brass.addCylinderBetween([3]float64{centerX + wingW*0.5 + 0.16, 0.16, centerZ - wingLen*0.42}, [3]float64{centerX + wingW*0.5 + 0.16, 0.16, centerZ + wingLen*0.42}, 0.020, 12, true)
	}
}

func mtvbPopulateCounterProps(s *mtvbSlots, w, d, h float64, style string, rng *rand.Rand) {
	propSlots := int(math.Max(4, math.Floor(w/0.55)))
	for i := 0; i < propSlots; i++ {
		t := (float64(i) + 0.5) / float64(propSlots)
		px := -w*0.40 + t*(w*0.80) + (rng.Float64()-0.5)*0.08
		pz := -d*0.18 + (rng.Float64()-0.5)*(d*0.36)
		switch style {
		case "medieval":
			if i%2 == 0 {
				mtvbAddTankard(s, [3]float64{px, h, pz}, rng.Float64()*math.Pi*2, true)
			} else {
				mtvbAddBottle(s, [3]float64{px, h, pz}, 0.26+rng.Float64()*0.04, 0.038, i%3 == 0, "tall")
			}
		case "saloon":
			if i%3 == 0 {
				mtvbAddBottle(s, [3]float64{px, h, pz}, 0.27+rng.Float64()*0.03, 0.036, false, "whiskey")
			} else {
				mtvbAddGlass(s, [3]float64{px, h, pz})
			}
		case "pirate":
			if i%3 == 0 {
				mtvbAddTankard(s, [3]float64{px, h, pz}, rng.Float64()*math.Pi*2, true)
			} else {
				mtvbAddBottle(s, [3]float64{px, h, pz}, 0.23+rng.Float64()*0.05, 0.044, i%2 == 0, "squat")
			}
		}
	}
}

func mtvbAddBarstoolRow(s *mtvbSlots, count int, barW, zPos, seatH float64, style string, rng *rand.Rand) {
	if count <= 0 {
		return
	}
	usableW := math.Max(0.6, barW-0.55)
	for i := 0; i < count; i++ {
		var sx float64
		if count == 1 {
			sx = 0
		} else {
			sx = -usableW*0.5 + float64(i)*usableW/float64(count-1)
		}
		sx += (rng.Float64() - 0.5) * 0.05
		sz := zPos + (rng.Float64()-0.5)*0.05
		rotY := (rng.Float64() - 0.5) * 0.35
		mtvbAddBarstool(s, [3]float64{sx, 0, sz}, seatH, rotY, style)
	}
}

func mtvbAddBarstool(s *mtvbSlots, base [3]float64, seatH, rotY float64, style string) {
	seatR := 0.175
	seatThick := 0.042
	// Round beveled wooden seat.
	s.woodPrimary.addCylinderY([3]float64{base[0], seatH - seatThick*0.5, base[2]}, seatR, seatThick, 16)
	s.woodTrim.addCylinderY([3]float64{base[0], seatH - seatThick - 0.015, base[2]}, seatR*0.82, 0.03, 14)

	// 4 splayed legs from under-seat apron to floor.
	topR := seatR * 0.68
	botR := seatR * 1.08
	for i := 0; i < 4; i++ {
		ang := rotY + float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pTop := [3]float64{base[0] + ca*topR, seatH - seatThick - 0.01, base[2] + sa*topR}
		pBot := [3]float64{base[0] + ca*botR, 0.0, base[2] + sa*botR}
		s.woodTrim.addCylinderBetween(pBot, pTop, 0.022, 8, true)
	}

	// Circular stretcher footrest ring.
	ringH := seatH * 0.34
	ringR := botR*0.66 + topR*0.34
	if style == "saloon" {
		s.brass.addTorus([3]float64{base[0], ringH, base[2]}, ringR, 0.012, 16, 8)
	} else if style == "pirate" {
		s.iron.addTorus([3]float64{base[0], ringH, base[2]}, ringR, 0.014, 14, 8)
	} else {
		s.woodTrim.addTorus([3]float64{base[0], ringH, base[2]}, ringR, 0.015, 14, 8)
	}
}

func mtvbAddUprightBarrel(s *mtvbSlots, base [3]float64, radius, height float64, withSpigot bool) {
	// Staved bulged barrel body via lathed rings.
	rings := 8
	segs := 16
	profile := make([][2]float64, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		bulge := 1.0 + 0.14*math.Sin(t*math.Pi)
		profile[i] = [2]float64{radius * bulge, base[1] + t*height}
	}
	s.woodTrim.addLatheY([3]float64{base[0], 0, base[2]}, profile, segs, true, true)

	// 4 forged-iron barrel hoops.
	for _, ht := range []float64{0.10, 0.32, 0.68, 0.90} {
		bulge := 1.0 + 0.14*math.Sin(ht*math.Pi)
		r := radius*bulge + 0.008
		s.iron.addBandRingY([3]float64{base[0], base[1] + ht*height, base[2]}, r-0.006, r+0.006, height*0.048, segs)
	}

	if withSpigot {
		mtvbAddTapSpigot(s, [3]float64{base[0], base[1] + height*0.25, base[2] + radius*1.08})
	}
}

func mtvbAddHorizontalKeg(s *mtvbSlots, center [3]float64, radius, length float64, withSpigot bool) {
	// Horizontal barrel oriented along Z (front head faces +Z for pouring).
	rings := 8
	segs := 16
	profile := make([][2]float64, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		bulge := 1.0 + 0.14*math.Sin(t*math.Pi)
		profile[i] = [2]float64{radius * bulge, -length*0.5 + t*length}
	}
	s.woodTrim.addLatheZ(center, profile, segs, true, true)

	// 4 forged-iron barrel hoops along Z.
	for _, ht := range []float64{0.12, 0.34, 0.66, 0.88} {
		bulge := 1.0 + 0.14*math.Sin(ht*math.Pi)
		r := radius*bulge + 0.007
		z := center[2] - length*0.5 + ht*length
		s.iron.addBandRingZ([3]float64{center[0], center[1], z}, r-0.005, r+0.006, length*0.048, segs)
	}

	if withSpigot {
		mtvbAddTapSpigot(s, [3]float64{center[0], center[1] - radius*0.22, center[2] + length*0.5})
	}
}

func mtvbAddTapSpigot(s *mtvbSlots, mount [3]float64) {
	// Brass tap body projecting along +Z, spout downward, and top T-handle.
	s.brass.addCylinderBetween(mount, [3]float64{mount[0], mount[1], mount[2] + 0.11}, 0.016, 10, true)
	s.brass.addCylinderBetween([3]float64{mount[0], mount[1], mount[2] + 0.095}, [3]float64{mount[0], mount[1] - 0.06, mount[2] + 0.095}, 0.012, 8, true)
	s.brass.addCylinderY([3]float64{mount[0], mount[1] + 0.032, mount[2] + 0.065}, 0.010, 0.055, 8)
	s.brass.addBox([3]float64{mount[0], mount[1] + 0.058, mount[2] + 0.065}, [3]float64{0.07, 0.016, 0.016}, 0)
}

func mtvbAddTankard(s *mtvbSlots, base [3]float64, rotY float64, pewter bool) {
	h := 0.145
	rBot := 0.046
	rTop := 0.039
	target := &s.pewter
	if !pewter {
		target = &s.woodTrim
	}
	profile := [][2]float64{
		{rBot * 1.08, base[1]},
		{rBot * 1.08, base[1] + 0.016},
		{rBot, base[1] + 0.022},
		{rTop, base[1] + h - 0.012},
		{rTop * 1.06, base[1] + h},
	}
	target.addLatheY([3]float64{base[0], 0, base[2]}, profile, 12, true, true)
	// Decorative band around tankard body.
	if !pewter {
		s.iron.addBandRingY([3]float64{base[0], base[1] + h*0.35, base[2]}, rBot*0.97, rBot*1.02, 0.014, 12)
		s.iron.addBandRingY([3]float64{base[0], base[1] + h*0.72, base[2]}, rTop*1.01, rTop*1.06, 0.014, 12)
	}
	// C-shaped side handle.
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	p1 := [3]float64{base[0] + ca*rTop, base[1] + h*0.78, base[2] + sa*rTop}
	p2 := [3]float64{base[0] + ca*(rTop+0.036), base[1] + h*0.74, base[2] + sa*(rTop+0.036)}
	p3 := [3]float64{base[0] + ca*(rBot+0.034), base[1] + h*0.26, base[2] + sa*(rBot+0.034)}
	p4 := [3]float64{base[0] + ca*rBot, base[1] + h*0.22, base[2] + sa*rBot}
	target.addCylinderBetween(p1, p2, 0.008, 6, true)
	target.addCylinderBetween(p2, p3, 0.008, 6, true)
	target.addCylinderBetween(p3, p4, 0.008, 6, true)
}

func mtvbAddBottle(s *mtvbSlots, base [3]float64, height, radius float64, green bool, shape string) {
	glass := &s.glassAmber
	if green {
		glass = &s.glassGreen
	}
	var profile [][2]float64
	switch shape {
	case "squat":
		profile = [][2]float64{
			{radius * 0.92, base[1]},
			{radius * 1.15, base[1] + height*0.18},
			{radius * 1.12, base[1] + height*0.52},
			{radius * 0.42, base[1] + height*0.72},
			{radius * 0.34, base[1] + height*0.94},
			{radius * 0.44, base[1] + height},
		}
	case "whiskey":
		profile = [][2]float64{
			{radius, base[1]},
			{radius, base[1] + height*0.62},
			{radius * 0.82, base[1] + height*0.72},
			{radius * 0.34, base[1] + height*0.80},
			{radius * 0.34, base[1] + height*0.95},
			{radius * 0.42, base[1] + height},
		}
	default: // tall wine/ale bottle
		profile = [][2]float64{
			{radius, base[1]},
			{radius, base[1] + height*0.54},
			{radius * 0.78, base[1] + height*0.68},
			{radius * 0.34, base[1] + height*0.80},
			{radius * 0.32, base[1] + height*0.95},
			{radius * 0.40, base[1] + height},
		}
	}
	glass.addLatheY([3]float64{base[0], 0, base[2]}, profile, 10, true, true)
	// Cork stopper protruding slightly from the neck.
	s.woodPrimary.addCylinderY([3]float64{base[0], base[1] + height + 0.012, base[2]}, radius*0.28, 0.024, 8)
}

func mtvbAddGlass(s *mtvbSlots, base [3]float64) {
	profile := [][2]float64{
		{0.026, base[1]},
		{0.032, base[1] + 0.088},
		{0.030, base[1] + 0.092},
	}
	s.glassAmber.addLatheY([3]float64{base[0], 0, base[2]}, profile, 10, true, true)
}

func mtvbAddHangingLantern(s *mtvbSlots, topMount [3]float64, chainLen float64, lit bool) {
	// Hanging iron rod/chain.
	s.iron.addCylinderBetween(topMount, [3]float64{topMount[0], topMount[1] - chainLen, topMount[2]}, 0.010, 8, true)
	capY := topMount[1] - chainLen
	// Lantern brass finial & peaked iron hood.
	s.brass.addSphere([3]float64{topMount[0], capY + 0.015, topMount[2]}, 0.024, 8, 6)
	hoodProf := [][2]float64{
		{0.115, capY - 0.07},
		{0.055, capY - 0.02},
		{0.020, capY},
	}
	s.iron.addLatheY([3]float64{topMount[0], 0, topMount[2]}, hoodProf, 8, true, true)

	// Glass body, 4 corner wrought-iron cage bars, and bottom pan.
	bodyTop := capY - 0.07
	bodyBot := bodyTop - 0.19
	s.glassAmber.addCylinderY([3]float64{topMount[0], (bodyTop + bodyBot) * 0.5, topMount[2]}, 0.072, 0.18, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx := topMount[0] + math.Cos(ang)*0.084
		cz := topMount[2] + math.Sin(ang)*0.084
		s.iron.addCylinderBetween([3]float64{cx, bodyBot, cz}, [3]float64{cx, bodyTop, cz}, 0.008, 6, true)
	}
	s.iron.addCylinderY([3]float64{topMount[0], bodyBot - 0.015, topMount[2]}, 0.092, 0.032, 8)

	if lit {
		s.lanternGlow.addSphere([3]float64{topMount[0], (bodyTop + bodyBot) * 0.5, topMount[2]}, 0.044, 10, 8)
	}
}

func mtvbAddPostLantern(s *mtvbSlots, base [3]float64, lit bool) {
	// Brass sconce/table lamp base + glass chimney + emissive core.
	s.brass.addCylinderY([3]float64{base[0], base[1] + 0.02, base[2]}, 0.068, 0.04, 12)
	s.brass.addCylinderY([3]float64{base[0], base[1] + 0.06, base[2]}, 0.044, 0.05, 12)
	s.glassAmber.addCylinderY([3]float64{base[0], base[1] + 0.16, base[2]}, 0.054, 0.16, 10)
	s.brass.addCylinderY([3]float64{base[0], base[1] + 0.255, base[2]}, 0.062, 0.028, 10)
	if lit {
		s.lanternGlow.addSphere([3]float64{base[0], base[1] + 0.15, base[2]}, 0.036, 10, 8)
	}
}

func mtvbAddRopeCoil(s *mtvbSlots, center [3]float64, majorR, tubeR float64, turns int) {
	for i := 0; i < turns; i++ {
		yOff := (float64(i) - float64(turns-1)*0.5) * tubeR * 1.85
		s.woodTrim.addTorus([3]float64{center[0], center[1] + yOff, center[2]}, majorR, tubeR, 16, 8)
	}
}

func mtvbAddShipWheel(s *mtvbSlots, center [3]float64, radius float64) {
	// Outer wooden wheel rim lying in the XY plane (facing +Z).
	s.woodPrimary.addBandRingZ(center, radius*0.76, radius*0.92, 0.055, 20)
	// Central forged-iron hub and brass boss cap.
	s.iron.addCylinderZ(center, radius*0.20, 0.09, 12)
	s.brass.addSphere([3]float64{center[0], center[1], center[2] + 0.045}, radius*0.11, 10, 8)
	// 8 radial turned spokes extending past the rim as helm handles.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{center[0] + ca*radius*0.16, center[1] + sa*radius*0.16, center[2]}
		p1 := [3]float64{center[0] + ca*radius*1.22, center[1] + sa*radius*1.22, center[2]}
		s.woodTrim.addCylinderBetween(p0, p1, 0.019, 8, true)
		s.brass.addSphere(p1, 0.024, 8, 6)
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh builder (unit normals, clean UVs, manifold tris)
// -----------------------------------------------------------------------------

type mtvbBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mtvbBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mtvbVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mtvbBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mtvbBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mtvbBuilder) translateY(dy float64) {
	dy32 := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += dy32
	}
}

func (b *mtvbBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mtvbBuilder) addBox(center, size [3]float64, rotY float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	rot := func(v [3]float64) [3]float64 {
		return [3]float64{
			v[0]*cy - v[2]*sy,
			v[1],
			v[0]*sy + v[2]*cy,
		}
	}
	b.addBoxWithTransform(center, [3]float64{hx, hy, hz}, rot)
}

func (b *mtvbBuilder) addBoxRotZ(center, size [3]float64, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cz, sz := math.Cos(rotZ), math.Sin(rotZ)
	rot := func(v [3]float64) [3]float64 {
		return [3]float64{
			v[0]*cz - v[1]*sz,
			v[0]*sz + v[1]*cz,
			v[2],
		}
	}
	b.addBoxWithTransform(center, [3]float64{hx, hy, hz}, rot)
}

func (b *mtvbBuilder) addBoxWithTransform(center, half [3]float64, rot func([3]float64) [3]float64) {
	hx, hy, hz := half[0], half[1], half[2]
	xf := func(v [3]float64) [3]float64 {
		return mtvbVecAdd(center, rot(v))
	}
	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}, {hx, -hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}, {-hx, -hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		n := rot(f.n)
		var ids [4]uint32
		for k := 0; k < 4; k++ {
			ids[k] = b.addVert(xf(f.v[k]), n, uvs[k][0], uvs[k][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mtvbBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := -u * 2.0 * math.Pi
			n := [3]float64{sp * math.Cos(theta), cp, sp * math.Sin(theta)}
			p := mtvbVecAdd(center, mtvbVecScale(n, radius))
			row[sl] = b.addVert(p, n, u, v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.addTri(v00, v01, v10)
			}
			if st < stacks-1 {
				b.addTri(v10, v01, v11)
			}
		}
	}
}

func (b *mtvbBuilder) addCylinderY(center [3]float64, radius, height float64, segs int) {
	hh := height * 0.5
	b.addCylinderBetween(
		[3]float64{center[0], center[1] - hh, center[2]},
		[3]float64{center[0], center[1] + hh, center[2]},
		radius, segs, true,
	)
}

func (b *mtvbBuilder) addCylinderZ(center [3]float64, radius, length float64, segs int) {
	hl := length * 0.5
	b.addCylinderBetween(
		[3]float64{center[0], center[1], center[2] - hl},
		[3]float64{center[0], center[1], center[2] + hl},
		radius, segs, true,
	)
}

func (b *mtvbBuilder) addCylinderBetween(p0, p1 [3]float64, radius float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mtvbVecSub(p1, p0)
	length := mtvbVecLen(axis)
	if length < 1e-9 || radius <= 0 {
		return
	}
	dir := mtvbVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mtvbVecDot(dir, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mtvbVecNorm(mtvbVecCross(ref, dir))
	vAxis := mtvbVecNorm(mtvbVecCross(dir, uAxis))

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mtvbVecAdd(mtvbVecScale(uAxis, ca), mtvbVecScale(vAxis, sa))
		off := mtvbVecScale(n, radius)
		ring0[i] = b.addVert(mtvbVecAdd(p0, off), n, u, 0)
		ring1[i] = b.addVert(mtvbVecAdd(p1, off), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capEnds {
		negDir := mtvbVecScale(dir, -1)
		c0 := b.addVert(p0, negDir, 0.5, 0.5)
		c1 := b.addVert(p1, dir, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		cap1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mtvbVecScale(mtvbVecAdd(mtvbVecScale(uAxis, ca), mtvbVecScale(vAxis, sa)), radius)
			cap0[i] = b.addVert(mtvbVecAdd(p0, off), negDir, 0.5+0.5*ca, 0.5+0.5*sa)
			cap1[i] = b.addVert(mtvbVecAdd(p1, off), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c0, cap0[i+1], cap0[i])
			b.addTri(c1, cap1[i], cap1[i+1])
		}
	}
}

func (b *mtvbBuilder) addLatheY(origin [3]float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	nPts := len(profile)
	grid := make([][]uint32, nPts)
	for j := 0; j < nPts; j++ {
		r, y := profile[j][0], profile[j][1]
		// Estimate radial-vertical tangent for smooth outward normal.
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == nPts-1 {
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal in (r, y) plane is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		v := float64(j) / float64(nPts-1)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := -u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{origin[0] + ca*r, origin[1] + y, origin[2] + sa*r}
			n := [3]float64{ca * nr, ny, sa * nr}
			row[i] = b.addVert(p, n, u, v)
		}
		grid[j] = row
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			b.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r, y := profile[0][0], profile[0][1]
		c := b.addVert([3]float64{origin[0], origin[1] + y, origin[2]}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := -float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVert([3]float64{origin[0] + ca*r, origin[1] + y, origin[2] + sa*r}, [3]float64{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, ring[i+1], ring[i])
		}
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		r, y := profile[nPts-1][0], profile[nPts-1][1]
		c := b.addVert([3]float64{origin[0], origin[1] + y, origin[2]}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := -float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVert([3]float64{origin[0] + ca*r, origin[1] + y, origin[2] + sa*r}, [3]float64{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, ring[i], ring[i+1])
		}
	}
}

func (b *mtvbBuilder) addLatheZ(origin [3]float64, profile [][2]float64, segs int, capBack, capFront bool) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	nPts := len(profile)
	grid := make([][]uint32, nPts)
	for j := 0; j < nPts; j++ {
		r, z := profile[j][0], profile[j][1]
		var dr, dz float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dz = profile[1][1] - profile[0][1]
		} else if j == nPts-1 {
			dr = profile[j][0] - profile[j-1][0]
			dz = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dz = profile[j+1][1] - profile[j-1][1]
		}
		nr, nz := dz, -dr
		nl := math.Hypot(nr, nz)
		if nl < 1e-9 {
			nr, nz = 1, 0
		} else {
			nr /= nl
			nz /= nl
		}
		v := float64(j) / float64(nPts-1)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{origin[0] + ca*r, origin[1] + sa*r, origin[2] + z}
			n := [3]float64{ca * nr, sa * nr, nz}
			row[i] = b.addVert(p, n, u, v)
		}
		grid[j] = row
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			b.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
		}
	}
	if capBack && profile[0][0] > 1e-6 {
		r, z := profile[0][0], profile[0][1]
		c := b.addVert([3]float64{origin[0], origin[1], origin[2] + z}, [3]float64{0, 0, -1}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVert([3]float64{origin[0] + ca*r, origin[1] + sa*r, origin[2] + z}, [3]float64{0, 0, -1}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, ring[i+1], ring[i])
		}
	}
	if capFront && profile[nPts-1][0] > 1e-6 {
		r, z := profile[nPts-1][0], profile[nPts-1][1]
		c := b.addVert([3]float64{origin[0], origin[1], origin[2] + z}, [3]float64{0, 0, 1}, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = b.addVert([3]float64{origin[0] + ca*r, origin[1] + sa*r, origin[2] + z}, [3]float64{0, 0, 1}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, ring[i], ring[i+1])
		}
	}
}

func (b *mtvbBuilder) addTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := [3]float64{center[0] + ct*r, center[1] + minorR*sp, center[2] + st*r}
			n := [3]float64{ct * cp, sp, st * cp}
			row[j] = b.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			b.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (b *mtvbBuilder) addBandRingY(center [3]float64, innerR, outerR, height float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hh := height * 0.5
	addStrip := func(r0, y0, r1, y1 float64, fixedN [3]float64, radialSign float64) {
		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := -u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := fixedN
			if radialSign != 0 {
				n = [3]float64{ca * radialSign, 0, sa * radialSign}
			}
			rowA[i] = b.addVert([3]float64{center[0] + ca*r0, center[1] + y0, center[2] + sa*r0}, n, u, 0)
			rowB[i] = b.addVert([3]float64{center[0] + ca*r1, center[1] + y1, center[2] + sa*r1}, n, u, 1)
		}
		for i := 0; i < segs; i++ {
			b.addQuad(rowA[i], rowA[i+1], rowB[i+1], rowB[i])
		}
	}
	addStrip(outerR, -hh, outerR, hh, [3]float64{}, 1)
	addStrip(innerR, hh, innerR, -hh, [3]float64{}, -1)
	addStrip(outerR, hh, innerR, hh, [3]float64{0, 1, 0}, 0)
	addStrip(innerR, -hh, outerR, -hh, [3]float64{0, -1, 0}, 0)
}

func (b *mtvbBuilder) addBandRingZ(center [3]float64, innerR, outerR, depth float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hd := depth * 0.5
	addStrip := func(r0, z0, r1, z1 float64, fixedN [3]float64, radialSign float64) {
		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := fixedN
			if radialSign != 0 {
				n = [3]float64{ca * radialSign, sa * radialSign, 0}
			}
			rowA[i] = b.addVert([3]float64{center[0] + ca*r0, center[1] + sa*r0, center[2] + z0}, n, u, 0)
			rowB[i] = b.addVert([3]float64{center[0] + ca*r1, center[1] + sa*r1, center[2] + z1}, n, u, 1)
		}
		for i := 0; i < segs; i++ {
			b.addQuad(rowA[i], rowA[i+1], rowB[i+1], rowB[i])
		}
	}
	addStrip(outerR, -hd, outerR, hd, [3]float64{}, 1)
	addStrip(innerR, hd, innerR, -hd, [3]float64{}, -1)
	addStrip(outerR, hd, innerR, hd, [3]float64{0, 0, 1}, 0)
	addStrip(innerR, -hd, outerR, -hd, [3]float64{0, 0, -1}, 0)
}

// -----------------------------------------------------------------------------
// Vector math helpers
// -----------------------------------------------------------------------------

func mtvbVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mtvbVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtvbVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtvbVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mtvbVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtvbVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtvbVecNorm(a [3]float64) [3]float64 {
	l := mtvbVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mtvbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}
