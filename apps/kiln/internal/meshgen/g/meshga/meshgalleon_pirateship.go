package meshga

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mprshDefaultStyle = "galleon"
	mprshDefaultSail  = 1.0
	mprshDefaultLit   = true
	mprshDefaultSeed  = int64(1)

	mprshMinWidth  = 2.50
	mprshMaxWidth  = 18.00
	mprshMinDepth  = 8.00
	mprshMaxDepth  = 60.00
	mprshMinHeight = 6.00
	mprshMaxHeight = 45.00
)

// mprshCommand builds the pirate-galleon, brigantine and ghost styles of kiln gen mesh galleon, the models kiln gen mesh pirateship made before it was merged into galleon.
var mprshCommand = &clikit.Command{
	Name:   "meshgalleon",
	Define: mprshDefine,
}

type mprshOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sails  bool
	Lit    bool
	Seed   int64
}

type mprshReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sails     bool       `json:"sails"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprshResult struct {
	clikit.Result
	mprshReport
}

func mprshStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "brigantine":
		return 5.60, 18.00, 16.50
	case "ghost":
		return 6.60, 22.00, 19.50
	default: // galleon
		return 7.20, 24.00, 21.00
	}
}

func mprshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sail    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprshDefaultStyle, "ship `style`: galleon, brigantine, or ghost")
	fs.Float64Var(&width, "width", 0, "hull beam `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall hull `depth` (stern-to-bow length) in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall mast `height` in meters (0 = style default)")
	fs.Float64Var(&sail, "sail", mprshDefaultSail, "sail `factor`, 0 or 1: 1 hoists billowing square and jib sails, 0 leaves the masts and yards bare")
	fs.BoolVar(&lit, "lit", mprshDefaultLit, "enable glowing stern lanterns and captain's cabin windows")
	fs.Int64Var(&seed, "seed", mprshDefaultSeed, "deterministic PRNG `seed` for sail billow, tears, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh galleon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh galleon needs -o <output.glb>")
		}
		if sail != 0 && sail != 1 {
			return clikit.Usagef("-sail must be 0 (furled) or 1 (hoisted) with this style, got %v", sail)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "galleon", "brigantine", "ghost":
		default:
			return clikit.Usagef("-style must be galleon, brigantine, or ghost, got %q", style)
		}

		defW, defD, defH := mprshStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mprshMinWidth || width > mprshMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mprshMinWidth, mprshMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mprshMinDepth || depth > mprshMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mprshMinDepth, mprshMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mprshMinHeight || height > mprshMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mprshMinHeight, mprshMaxHeight, height)
		}

		opts := mprshOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sails:  sail == 1,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mprshWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprshResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgalleon"},
			mprshReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, sails=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sails, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mprshSlots groups the 8 PBR material buckets for a pirate ship.
type mprshSlots struct {
	hull    mprshBuilder // dark tarred oak / mahogany / blackened driftwood planked hull & gunwales
	deck    mprshBuilder // weathered lighter deck planking, masts, yards, bowsprit, crow's nests, stairs
	trim    mprshBuilder // gilded brass stern gallery scrollwork, figurehead, helm wheel, lantern frames
	iron    mprshBuilder // cast-iron broadside cannons, gun carriages, anchor, mast bands, capstan iron
	sail    mprshBuilder // billowing cream, charcoal, or tattered sea-green canvas square & jib sails
	flag    mprshBuilder // masthead pirate pennant flags and stern ensign
	rigging mprshBuilder // hemp shroud cables, ratline ladders, forestays, backstays, bobstay
	lantern mprshBuilder // glowing warm amber or spectral sea-green stern lanterns & captain's windows
}

func mprshBuild(opts mprshOptions) (*scenemodel.Built, mprshReport, error) {
	if opts.Width < mprshMinWidth || opts.Width > mprshMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mprshReport{}, fmt.Errorf("gen mesh galleon: width must be in [%.2f, %.2f]", mprshMinWidth, mprshMaxWidth)
	}
	if opts.Depth < mprshMinDepth || opts.Depth > mprshMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mprshReport{}, fmt.Errorf("gen mesh galleon: depth must be in [%.2f, %.2f]", mprshMinDepth, mprshMaxDepth)
	}
	if opts.Height < mprshMinHeight || opts.Height > mprshMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mprshReport{}, fmt.Errorf("gen mesh galleon: height must be in [%.2f, %.2f]", mprshMinHeight, mprshMaxHeight)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mprshSlots

	switch opts.Style {
	case "galleon":
		mprshBuildGalleon(&s, opts, rng)
	case "brigantine":
		mprshBuildBrigantine(&s, opts, rng)
	case "ghost":
		mprshBuildGhost(&s, opts, rng)
	default:
		return nil, mprshReport{}, fmt.Errorf("gen mesh galleon: unknown style %q", opts.Style)
	}

	builders := []*mprshBuilder{&s.hull, &s.deck, &s.trim, &s.iron, &s.sail, &s.flag, &s.rigging, &s.lantern}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mprshReport{}, errors.New("gen mesh galleon: generated empty geometry")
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

	mats := mprshMaterials(opts.Style, opts.Lit)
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

	nodeName := "pirateship_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mprshReport{}, fmt.Errorf("gen mesh galleon: attach node: %w", err)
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

	rep := mprshReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Sails:     opts.Sails,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprshCleanVec3(bMin),
		BoundsMax: mprshCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprshWriteGLB(outPath string, opts mprshOptions) (mprshReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprshReport{}, errors.New("gen mesh galleon: output path is required")
	}

	built, rep, err := mprshBuild(opts)
	if err != nil {
		return mprshReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprshReport{}, fmt.Errorf("gen mesh galleon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprshReport{}, fmt.Errorf("gen mesh galleon: mkdir: %w", err)
	}
	if err := mprshWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprshReport{}, fmt.Errorf("gen mesh galleon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mprshWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgalleon-*.tmp")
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

// mprshMaterials returns the 8 PBR materials ordered as:
// [0] hull, [1] deck, [2] trim, [3] iron, [4] sail, [5] flag, [6] rigging, [7] lantern.
func mprshMaterials(style string, lit bool) [8]scenemodel.Material {
	hullCol := math3d.Vec4{X: 0.16, Y: 0.09, Z: 0.05, W: 1} // dark tarred oak
	hullRough := float32(0.62)
	deckCol := math3d.Vec4{X: 0.44, Y: 0.30, Z: 0.18, W: 1} // weathered lighter deck oak
	deckRough := float32(0.68)
	trimCol := math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.22, W: 1} // gilded brass scrollwork
	trimMetal := float32(0.82)
	trimRough := float32(0.28)
	ironCol := math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1} // dark cast iron
	sailCol := math3d.Vec4{X: 0.89, Y: 0.84, Z: 0.72, W: 1} // weathered cream canvas
	flagCol := math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1} // pirate black flag
	rigCol := math3d.Vec4{X: 0.36, Y: 0.28, Z: 0.18, W: 1}  // tarred hemp rope
	lanternCol := math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.30, W: 1}
	lanternEm := math3d.Vec3{X: 2.30, Y: 1.40, Z: 0.35}

	switch style {
	case "brigantine":
		hullCol = math3d.Vec4{X: 0.22, Y: 0.12, Z: 0.07, W: 1} // Caribbean weathered mahogany-oak
		deckCol = math3d.Vec4{X: 0.50, Y: 0.36, Z: 0.22, W: 1} // sun-bleached teak planking
		trimCol = math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.22, W: 1} // burnished brass
		sailCol = math3d.Vec4{X: 0.24, Y: 0.23, Z: 0.24, W: 1} // charcoal raider canvas
		flagCol = math3d.Vec4{X: 0.52, Y: 0.08, Z: 0.09, W: 1} // crimson pirate pennant
		lanternCol = math3d.Vec4{X: 1.00, Y: 0.74, Z: 0.26, W: 1}
		lanternEm = math3d.Vec3{X: 2.10, Y: 1.25, Z: 0.30}
	case "ghost":
		hullCol = math3d.Vec4{X: 0.09, Y: 0.11, Z: 0.11, W: 1} // blackened sea-soaked driftwood
		hullRough = 0.76
		deckCol = math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.20, W: 1} // bleached mossy grey-green timber
		deckRough = 0.78
		trimCol = math3d.Vec4{X: 0.30, Y: 0.48, Z: 0.40, W: 1} // corroded verdigris bronze
		trimMetal = 0.62
		trimRough = 0.46
		ironCol = math3d.Vec4{X: 0.11, Y: 0.14, Z: 0.15, W: 1} // rusted sea-iron
		sailCol = math3d.Vec4{X: 0.34, Y: 0.54, Z: 0.46, W: 1} // tattered spectral sea-green canvas
		flagCol = math3d.Vec4{X: 0.12, Y: 0.28, Z: 0.24, W: 1} // spectral dark teal pennant
		rigCol = math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.20, W: 1}  // kelp-stained rigging
		lanternCol = math3d.Vec4{X: 0.26, Y: 0.96, Z: 0.72, W: 1}
		lanternEm = math3d.Vec3{X: 0.35, Y: 2.25, Z: 1.55}
	}

	if !lit {
		lanternEm = math3d.Vec3{}
	}

	return [8]scenemodel.Material{
		{Name: "pirateship_hull", BaseColor: hullCol, Metallic: 0.03, Roughness: hullRough},
		{Name: "pirateship_deck", BaseColor: deckCol, Metallic: 0.02, Roughness: deckRough},
		{Name: "pirateship_trim", BaseColor: trimCol, Metallic: trimMetal, Roughness: trimRough},
		{Name: "pirateship_iron", BaseColor: ironCol, Metallic: 0.85, Roughness: 0.42},
		{Name: "pirateship_sail", DoubleSided: true, BaseColor: sailCol, Metallic: 0.0, Roughness: 0.84},
		{Name: "pirateship_flag", BaseColor: flagCol, Metallic: 0.0, Roughness: 0.78},
		{Name: "pirateship_rigging", BaseColor: rigCol, Metallic: 0.0, Roughness: 0.88},
		{Name: "pirateship_lantern", BaseColor: lanternCol, Metallic: 0.06, Roughness: 0.20, Emissive: lanternEm},
	}
}

// ---------------------------------------------------------------------------
// Hull Profile & Shared Ship Parameters
// ---------------------------------------------------------------------------

type mprshHullSpec struct {
	width         float64 // beam (X)
	depth         float64 // hull length (Z)
	height        float64 // overall mast height (Y)
	hullDepth     float64 // keel to main weather deck midship
	bulwarkH      float64 // bulwark rail height above main deck
	sternRise     float64 // sheer rise at stern
	bowRise       float64 // sheer rise at bow
	sternFrac     float64 // half-beam fraction at stern transom
	poopStartT    float64 // Z-param [0..1] where raised poop deck starts (0 = stern)
	poopHeight    float64 // height of poop deck above main deck
	poopTiers     int     // 1 or 2 tiers on stern castle
	foreStartT    float64 // Z-param where forecastle begins
	foreHeight    float64 // height of forecastle above main deck
	cannonDecks   int     // 1 or 2 broadside tiers
	cannonsPerRow int     // cannons per side per row
	isGhost       bool
}

func mprshHullZ(spec mprshHullSpec, t float64) float64 {
	return (t - 0.5) * spec.depth
}

// mprshHalfBeam returns the hull half-beam at longitudinal parameter t in [0,1] (0=stern, 1=bow).
func mprshHalfBeam(spec mprshHullSpec, t float64) float64 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	var frac float64
	if t < 0.48 {
		u := t / 0.48
		// Smooth ease from stern transom width to full midship beam.
		frac = spec.sternFrac + (1.0-spec.sternFrac)*math.Sin(u*math.Pi*0.5)
	} else {
		u := (t - 0.48) / 0.52
		// Graceful convex taper to sharp bow prow.
		frac = math.Pow(math.Cos(u*math.Pi*0.5), 0.72)
		if frac < 0.03 {
			frac = 0.03
		}
	}
	return 0.5 * spec.width * frac
}

// mprshKeelY returns the bottom-of-hull elevation at t in [0,1].
func mprshKeelY(spec mprshHullSpec, t float64) float64 {
	keelBase := 0.22
	if t < 0.15 {
		u := (0.15 - t) / 0.15
		return keelBase + u*u*spec.hullDepth*0.28
	}
	if t > 0.80 {
		u := (t - 0.80) / 0.20
		return keelBase + u*u*spec.hullDepth*0.42
	}
	return keelBase
}

// mprshDeckY returns the main weather deck height at t in [0,1].
func mprshDeckY(spec mprshHullSpec, t float64) float64 {
	// Classic sheer curve: lowest just aft of midship, sweeping up to stern and bow.
	var rise float64
	if t < 0.52 {
		u := (0.52 - t) / 0.52
		rise = spec.sternRise * u * u
	} else {
		u := (t - 0.52) / 0.48
		rise = spec.bowRise * u * u
	}
	return spec.hullDepth + rise
}

// ---------------------------------------------------------------------------
// Style Builders
// ---------------------------------------------------------------------------

func mprshBuildGalleon(s *mprshSlots, opts mprshOptions, rng *rand.Rand) {
	spec := mprshHullSpec{
		width:         opts.Width,
		depth:         opts.Depth,
		height:        opts.Height,
		hullDepth:     math.Min(opts.Height*0.21, opts.Width*0.62),
		bulwarkH:      0.85,
		sternRise:     1.10,
		bowRise:       0.75,
		sternFrac:     0.64,
		poopStartT:    0.34,
		poopHeight:    1.45,
		poopTiers:     2,
		foreStartT:    0.78,
		foreHeight:    0.85,
		cannonDecks:   2,
		cannonsPerRow: 5,
		isGhost:       false,
	}

	mprshBuildHullAndDecks(s, spec, rng)
	mprshBuildSternCastle(s, spec, 3, rng)
	mprshBuildForecastleAndBowsprit(s, spec, rng)
	mprshBuildBroadsideCannons(s, spec, rng)
	mprshBuildDeckProps(s, spec, rng)

	// 3-masted Golden-Age galleon rig: Fore, tall Main, and Mizzen.
	masts := []mprshMastSpec{
		{
			t:          0.72,
			topY:       opts.Height * 0.86,
			baseR:      spec.width * 0.040,
			rakeRad:    -0.02,
			yards:      3,
			yardSpan:   spec.width * 1.18,
			crowsNest:  true,
			hasSpanker: false,
			flagScale:  1.0,
		},
		{
			t:          0.48,
			topY:       opts.Height,
			baseR:      spec.width * 0.048,
			rakeRad:    -0.03,
			yards:      3,
			yardSpan:   spec.width * 1.38,
			crowsNest:  true,
			hasSpanker: false,
			flagScale:  1.35,
		},
		{
			t:          0.20,
			topY:       opts.Height * 0.74,
			baseR:      spec.width * 0.034,
			rakeRad:    -0.05,
			yards:      2,
			yardSpan:   spec.width * 0.88,
			crowsNest:  true,
			hasSpanker: true,
			flagScale:  0.90,
		},
	}
	mprshBuildMastsAndRigging(s, spec, masts, opts.Sails, rng)
}

func mprshBuildBrigantine(s *mprshSlots, opts mprshOptions, rng *rand.Rand) {
	spec := mprshHullSpec{
		width:         opts.Width,
		depth:         opts.Depth,
		height:        opts.Height,
		hullDepth:     math.Min(opts.Height*0.19, opts.Width*0.54),
		bulwarkH:      0.72,
		sternRise:     0.65,
		bowRise:       0.60,
		sternFrac:     0.54,
		poopStartT:    0.26,
		poopHeight:    0.95,
		poopTiers:     1,
		foreStartT:    0.79,
		foreHeight:    0.62,
		cannonDecks:   1,
		cannonsPerRow: 5,
		isGhost:       false,
	}

	mprshBuildHullAndDecks(s, spec, rng)
	mprshBuildSternCastle(s, spec, 1, rng)
	mprshBuildForecastleAndBowsprit(s, spec, rng)
	mprshBuildBroadsideCannons(s, spec, rng)
	mprshBuildDeckProps(s, spec, rng)

	// Nimble 2-masted Caribbean raider brigantine with raked masts.
	masts := []mprshMastSpec{
		{
			t:          0.66,
			topY:       opts.Height * 0.92,
			baseR:      spec.width * 0.042,
			rakeRad:    -0.08,
			yards:      2,
			yardSpan:   spec.width * 1.24,
			crowsNest:  true,
			hasSpanker: false,
			flagScale:  1.0,
		},
		{
			t:          0.34,
			topY:       opts.Height,
			baseR:      spec.width * 0.046,
			rakeRad:    -0.10,
			yards:      1,
			yardSpan:   spec.width * 1.02,
			crowsNest:  true,
			hasSpanker: true,
			flagScale:  1.25,
		},
	}
	mprshBuildMastsAndRigging(s, spec, masts, opts.Sails, rng)
}

func mprshBuildGhost(s *mprshSlots, opts mprshOptions, rng *rand.Rand) {
	spec := mprshHullSpec{
		width:         opts.Width,
		depth:         opts.Depth,
		height:        opts.Height,
		hullDepth:     math.Min(opts.Height*0.21, opts.Width*0.60),
		bulwarkH:      0.82,
		sternRise:     1.20,
		bowRise:       0.92,
		sternFrac:     0.60,
		poopStartT:    0.32,
		poopHeight:    1.40,
		poopTiers:     2,
		foreStartT:    0.77,
		foreHeight:    0.85,
		cannonDecks:   2,
		cannonsPerRow: 4,
		isGhost:       true,
	}

	mprshBuildHullAndDecks(s, spec, rng)
	mprshBuildSternCastle(s, spec, 3, rng)
	mprshBuildForecastleAndBowsprit(s, spec, rng)
	mprshBuildBroadsideCannons(s, spec, rng)
	mprshBuildDeckProps(s, spec, rng)

	// Haunted 3-masted ghost-ship frigate with eerie canted spars and jagged sails.
	masts := []mprshMastSpec{
		{
			t:          0.71,
			topY:       opts.Height * 0.85,
			baseR:      spec.width * 0.040,
			rakeRad:    -0.04,
			yards:      3,
			yardSpan:   spec.width * 1.16,
			crowsNest:  true,
			hasSpanker: false,
			flagScale:  1.05,
			tattered:   true,
		},
		{
			t:          0.47,
			topY:       opts.Height,
			baseR:      spec.width * 0.046,
			rakeRad:    -0.05,
			yards:      3,
			yardSpan:   spec.width * 1.34,
			crowsNest:  true,
			hasSpanker: false,
			flagScale:  1.35,
			tattered:   true,
		},
		{
			t:          0.20,
			topY:       opts.Height * 0.72,
			baseR:      spec.width * 0.034,
			rakeRad:    -0.07,
			yards:      2,
			yardSpan:   spec.width * 0.86,
			crowsNest:  true,
			hasSpanker: true,
			flagScale:  0.95,
			tattered:   true,
		},
	}
	mprshBuildMastsAndRigging(s, spec, masts, opts.Sails, rng)
}

// ---------------------------------------------------------------------------
// Hull, Keel, Rudder, Wales & Main Deck
// ---------------------------------------------------------------------------

func mprshBuildHullAndDecks(s *mprshSlots, spec mprshHullSpec, rng *rand.Rand) {
	const (
		zSegs = 20
		pSegs = 8 // cross-section profile points from keel to gunwale top
	)

	// Cross-section shape fractions (half-width factor, height factor from keel to gunwale top).
	// Includes classic rounded bilge and slight upper tumblehome.
	profileW := [pSegs + 1]float64{0.06, 0.36, 0.68, 0.90, 1.00, 0.98, 0.93, 0.88, 0.86}
	profileH := [pSegs + 1]float64{0.00, 0.08, 0.22, 0.42, 0.62, 0.78, 0.90, 0.97, 1.00}

	// Build port (-1) and starboard (+1) outer hull shells.
	for _, side := range []float64{-1, 1} {
		grid := make([][][3]float64, zSegs+1)
		for iz := 0; iz <= zSegs; iz++ {
			t := float64(iz) / float64(zSegs)
			z := mprshHullZ(spec, t)
			hb := mprshHalfBeam(spec, t)
			ky := mprshKeelY(spec, t)
			dy := mprshDeckY(spec, t) + spec.bulwarkH
			// Raise bulwark along stern castle & forecastle zones.
			if t <= spec.poopStartT {
				dy += spec.poopHeight * 0.55
			} else if t >= spec.foreStartT {
				dy += spec.foreHeight * 0.65
			}
			col := make([][3]float64, pSegs+1)
			for ip := 0; ip <= pSegs; ip++ {
				x := side * hb * profileW[ip]
				y := ky + (dy-ky)*profileH[ip]
				col[ip] = [3]float64{x, y, z}
			}
			grid[iz] = col
		}

		// Emit quads with outward normals.
		for iz := 0; iz < zSegs; iz++ {
			u0 := float64(iz) / float64(zSegs) * 4.0
			u1 := float64(iz+1) / float64(zSegs) * 4.0
			for ip := 0; ip < pSegs; ip++ {
				v0 := float64(ip) / float64(pSegs)
				v1 := float64(ip+1) / float64(pSegs)
				p00 := grid[iz][ip]
				p10 := grid[iz+1][ip]
				p11 := grid[iz+1][ip+1]
				p01 := grid[iz][ip+1]
				if side > 0 {
					// Starboard (+X): outward is +X.
					s.hull.addFlatQuad(p00, p01, p11, p10, u0, v0, u1, v1)
				} else {
					// Port (-X): outward is -X.
					s.hull.addFlatQuad(p00, p10, p11, p01, u0, v0, u1, v1)
				}
			}
		}

		// Inner bulwark walls and gunwale cap rail along the top of the hull.
		wallThick := math.Max(0.18, spec.width*0.032)
		for iz := 0; iz < zSegs; iz++ {
			t0 := float64(iz) / float64(zSegs)
			t1 := float64(iz+1) / float64(zSegs)
			top0 := grid[iz][pSegs]
			top1 := grid[iz+1][pSegs]
			in0 := [3]float64{top0[0] - side*wallThick, top0[1], top0[2]}
			in1 := [3]float64{top1[0] - side*wallThick, top1[1], top1[2]}
			// Clamp inner rail so it doesn't cross centerline near bow.
			if side*in0[0] < 0.04 {
				in0[0] = side * 0.04
			}
			if side*in1[0] < 0.04 {
				in1[0] = side * 0.04
			}
			deck0 := [3]float64{in0[0], mprshDeckY(spec, t0), top0[2]}
			deck1 := [3]float64{in1[0], mprshDeckY(spec, t1), top1[2]}

			// Top cap of gunwale.
			if side > 0 {
				s.hull.addFlatQuad(top0, in0, in1, top1, 0, 0, 1, 1)
				// Inner bulwark facing -X.
				s.hull.addFlatQuad(in0, deck0, deck1, in1, 0, 0, 1, 1)
			} else {
				s.hull.addFlatQuad(top0, top1, in1, in0, 0, 0, 1, 1)
				// Inner bulwark facing +X.
				s.hull.addFlatQuad(in0, in1, deck1, deck0, 0, 0, 1, 1)
			}

			// Horizontal rubbing strake / wale rails along the exterior hull.
			for _, wIdx := range []int{4, 6} {
				a := grid[iz][wIdx]
				b := grid[iz+1][wIdx]
				mid := [3]float64{
					0.5*(a[0]+b[0]) + side*0.06,
					0.5 * (a[1] + b[1]),
					0.5 * (a[2] + b[2]),
				}
				segLen := mprshLen3(mprshSub3(b, a))
				yaw := math.Atan2(b[0]-a[0], b[2]-a[2])
				if wIdx == 6 {
					s.trim.addOrientedBox(mid, 0.09, 0.11, segLen+0.04, 0, yaw, 0)
				} else {
					s.hull.addOrientedBox(mid, 0.12, 0.18, segLen+0.04, 0, yaw, 0)
				}
			}
		}
	}

	// Close bottom keel strip and add heavy timber keel beam resting at y = 0.
	keelW := math.Max(0.28, spec.width*0.055)
	keelZ0 := mprshHullZ(spec, 0.02)
	keelZ1 := mprshHullZ(spec, 0.88)
	s.hull.addBox([3]float64{0, 0.24, 0.5 * (keelZ0 + keelZ1)}, keelW, 0.48, keelZ1-keelZ0)

	// Curved stempost rising at the bow prow.
	bowZ0 := mprshHullZ(spec, 0.86)
	bowZ1 := mprshHullZ(spec, 1.02)
	bowY0 := mprshKeelY(spec, 0.86)
	bowY1 := mprshDeckY(spec, 1.0) + spec.bulwarkH + spec.foreHeight*0.65
	s.hull.addCylinder([3]float64{0, bowY0, bowZ0}, [3]float64{0, bowY1, bowZ1}, keelW*0.55, keelW*0.42, 8, true, true)

	// Sternpost and hanging rudder blade at stern.
	sternZ := mprshHullZ(spec, 0.0)
	sternKeelY := mprshKeelY(spec, 0.0)
	sternDeckY := mprshDeckY(spec, 0.0) + spec.bulwarkH
	s.hull.addBox([3]float64{0, 0.5 * (sternKeelY + sternDeckY), sternZ}, keelW*0.9, sternDeckY-sternKeelY, 0.34)
	rudderH := spec.hullDepth * 0.72
	s.hull.addBox([3]float64{0, 0.22 + rudderH*0.5, sternZ - 0.42}, 0.16, rudderH, 0.78)
	// Iron rudder pintle straps.
	for i := 0; i < 3; i++ {
		ry := 0.40 + float64(i)*rudderH*0.32
		s.iron.addBox([3]float64{0, ry, sternZ - 0.24}, 0.22, 0.08, 0.56)
	}

	// Flat stern transom closing the aft cross-section.
	tStern := 0.0
	hb0 := mprshHalfBeam(spec, tStern)
	ky0 := mprshKeelY(spec, tStern)
	dy0 := mprshDeckY(spec, tStern) + spec.bulwarkH + spec.poopHeight*0.55
	for ip := 0; ip < pSegs; ip++ {
		yA := ky0 + (dy0-ky0)*profileH[ip]
		yB := ky0 + (dy0-ky0)*profileH[ip+1]
		xA := hb0 * profileW[ip]
		xB := hb0 * profileW[ip+1]
		// Stern faces -Z.
		s.hull.addFlatQuad(
			[3]float64{-xA, yA, sternZ},
			[3]float64{-xB, yB, sternZ},
			[3]float64{xB, yB, sternZ},
			[3]float64{xA, yA, sternZ},
			0, float64(ip)/float64(pSegs), 1, float64(ip+1)/float64(pSegs),
		)
	}

	// Main weather deck planking spanning port to starboard inside the hull.
	for iz := 0; iz < zSegs; iz++ {
		t0 := float64(iz) / float64(zSegs)
		t1 := float64(iz+1) / float64(zSegs)
		z0, z1 := mprshHullZ(spec, t0), mprshHullZ(spec, t1)
		y0, y1 := mprshDeckY(spec, t0), mprshDeckY(spec, t1)
		w0 := mprshHalfBeam(spec, t0) * 0.87
		w1 := mprshHalfBeam(spec, t1) * 0.87
		s.deck.addFlatQuad(
			[3]float64{w0, y0, z0},
			[3]float64{-w0, y0, z0},
			[3]float64{-w1, y1, z1},
			[3]float64{w1, y1, z1},
			2.0, t0*8.0, 0, t1*8.0,
		)
	}

	// Ghost hull battle damage: subtle jutting broken timber ribs along midship rail.
	if spec.isGhost {
		for i := 0; i < 6; i++ {
			t := 0.36 + float64(i)*0.07 + (rng.Float64()-0.5)*0.02
			side := 1.0
			if i%2 == 0 {
				side = -1.0
			}
			z := mprshHullZ(spec, t)
			x := side * mprshHalfBeam(spec, t) * 0.87
			y := mprshDeckY(spec, t) + spec.bulwarkH + 0.18
			tilt := side * (0.15 + rng.Float64()*0.25)
			s.hull.addOrientedBox([3]float64{x, y, z}, 0.12, 0.55+rng.Float64()*0.35, 0.14, (rng.Float64()-0.5)*0.2, 0, tilt)
		}
	}
}

// ---------------------------------------------------------------------------
// Raised Poop Deck, Stern Castle, Gallery Windows & Stern Lanterns
// ---------------------------------------------------------------------------

func mprshBuildSternCastle(s *mprshSlots, spec mprshHullSpec, lanternCount int, rng *rand.Rand) {
	poopZ0 := mprshHullZ(spec, 0.0)
	poopZ1 := mprshHullZ(spec, spec.poopStartT)
	poopLen := poopZ1 - poopZ0
	poopMidZ := 0.5 * (poopZ0 + poopZ1)

	baseDeckY := mprshDeckY(spec, spec.poopStartT*0.5)
	tier1TopY := baseDeckY + spec.poopHeight
	tier1W := mprshHalfBeam(spec, spec.poopStartT*0.55) * 1.72

	// Tier 1 quarterdeck / captain's cabin structure.
	s.hull.addBox([3]float64{0, baseDeckY + spec.poopHeight*0.5, poopMidZ}, tier1W, spec.poopHeight, poopLen)
	// Planking on top of tier 1.
	s.deck.addBox([3]float64{0, tier1TopY + 0.05, poopMidZ}, tier1W*0.96, 0.10, poopLen*0.96)

	// Forward cabin bulkhead facing main deck (+Z): central door + flanking windows + twin stairs.
	doorH := math.Min(1.25, spec.poopHeight*0.80)
	doorW := math.Min(0.95, tier1W*0.20)
	s.trim.addBox([3]float64{0, baseDeckY + doorH*0.5, poopZ1 + 0.04}, doorW+0.16, doorH+0.10, 0.08)
	s.deck.addBox([3]float64{0, baseDeckY + doorH*0.5, poopZ1 + 0.06}, doorW, doorH, 0.06)
	for _, side := range []float64{-1, 1} {
		wx := side * tier1W * 0.28
		wy := baseDeckY + spec.poopHeight*0.58
		s.trim.addBox([3]float64{wx, wy, poopZ1 + 0.04}, 0.56, 0.50, 0.08)
		s.lantern.addBox([3]float64{wx, wy, poopZ1 + 0.07}, 0.44, 0.38, 0.05)

		// Companionway stairs descending from poop deck to main deck.
		stairX := side * (tier1W*0.44 - 0.32)
		steps := 5
		for st := 0; st < steps; st++ {
			frac := float64(st) / float64(steps)
			sy := baseDeckY + (1.0-frac)*spec.poopHeight*0.85
			sz := poopZ1 + 0.18 + frac*1.10
			s.deck.addBox([3]float64{stairX, sy, sz}, 0.62, 0.10, 0.26)
		}
		// Stair handrails.
		s.trim.addCylinder(
			[3]float64{stairX, tier1TopY + 0.55, poopZ1 + 0.05},
			[3]float64{stairX, baseDeckY + 0.55, poopZ1 + 1.28},
			0.04, 0.04, 6, true, true,
		)
	}

	topRailY := tier1TopY
	topZ0 := poopZ0
	topW := tier1W

	// Optional Tier 2 upper poop deck (galleon & ghost frigate).
	if spec.poopTiers >= 2 {
		t2Len := poopLen * 0.52
		t2MidZ := poopZ0 + t2Len*0.5
		t2H := spec.poopHeight * 0.72
		t2W := tier1W * 0.88
		s.hull.addBox([3]float64{0, tier1TopY + t2H*0.5, t2MidZ}, t2W, t2H, t2Len)
		s.deck.addBox([3]float64{0, tier1TopY + t2H + 0.05, t2MidZ}, t2W*0.95, 0.10, t2Len*0.95)
		// Gilded cornice trim around upper poop deck.
		s.trim.addBox([3]float64{0, tier1TopY + t2H + 0.02, t2MidZ}, t2W+0.18, 0.14, t2Len+0.14)
		topRailY = tier1TopY + t2H
		topW = t2W
	}

	// Poop deck balustrades (port, starboard, and aft taffrail).
	railH := 0.72
	for _, side := range []float64{-1, 1} {
		rx := side * (topW*0.5 - 0.10)
		s.hull.addBox([3]float64{rx, topRailY + railH*0.5, poopMidZ}, 0.14, railH, poopLen*0.48)
		s.trim.addBox([3]float64{rx, topRailY + railH, poopMidZ}, 0.18, 0.10, poopLen*0.50)
	}
	// Curved gilded taffrail arch across the stern.
	s.hull.addBox([3]float64{0, topRailY + railH*0.55, topZ0 + 0.08}, topW, railH*1.1, 0.18)
	s.trim.addBox([3]float64{0, topRailY + railH*1.12, topZ0 + 0.06}, topW+0.24, 0.18, 0.24)
	s.trim.addArchRib(
		[3]float64{-topW * 0.48, topRailY + railH*1.12, topZ0},
		[3]float64{topW * 0.48, topRailY + railH*1.12, topZ0},
		0.55, 0.10, 10,
	)

	// Ornate Stern Gallery: glowing captain's cabin windows + gilded pilasters + balcony rails.
	winRows := spec.poopTiers
	for row := 0; row < winRows; row++ {
		wy := baseDeckY + spec.poopHeight*0.54
		rowW := tier1W * 0.82
		if row == 1 {
			wy = tier1TopY + spec.poopHeight*0.38
			rowW = topW * 0.80
		}
		numWins := 5
		if row == 1 {
			numWins = 4
		}
		winSpan := rowW / float64(numWins)
		// Gilded sill and lintel balconies.
		s.trim.addBox([3]float64{0, wy - 0.34, topZ0 - 0.14}, rowW+0.36, 0.14, 0.32)
		s.trim.addBox([3]float64{0, wy + 0.34, topZ0 - 0.10}, rowW+0.28, 0.12, 0.24)

		for wi := 0; wi < numWins; wi++ {
			wx := -rowW*0.5 + (float64(wi)+0.5)*winSpan
			s.lantern.addBox([3]float64{wx, wy, topZ0 - 0.08}, winSpan*0.68, 0.54, 0.12)
			// Vertical mullion & gilded pilaster between windows.
			s.trim.addBox([3]float64{wx - winSpan*0.5, wy, topZ0 - 0.12}, 0.11, 0.66, 0.20)
			if wi == numWins-1 {
				s.trim.addBox([3]float64{wx + winSpan*0.5, wy, topZ0 - 0.12}, 0.11, 0.66, 0.20)
			}
		}

		// Wrap-around quarter galleries on port and starboard stern corners.
		for _, side := range []float64{-1, 1} {
			qx := side * (rowW*0.54 + 0.12)
			s.trim.addBox([3]float64{qx, wy, topZ0 + 0.55}, 0.22, 0.68, 1.05)
			s.lantern.addBox([3]float64{qx + side*0.08, wy, topZ0 + 0.55}, 0.10, 0.46, 0.72)
		}
	}

	// Poop-deck stern lanterns mounted on gilded brackets along the taffrail.
	mprshAddSternLantern(s, [3]float64{0, topRailY + railH*1.15 + 0.55, topZ0 - 0.34}, 0.28, 0.66, spec.isGhost, rng)
	if lanternCount >= 3 {
		for _, side := range []float64{-1, 1} {
			lx := side * topW * 0.36
			mprshAddSternLantern(s, [3]float64{lx, topRailY + railH*1.15 + 0.38, topZ0 - 0.26}, 0.22, 0.54, spec.isGhost, rng)
		}
	}

	// Stern ensign flagstaff & pirate flag.
	staffBase := [3]float64{0, topRailY + railH*0.8, topZ0 + 0.05}
	staffTop := [3]float64{0, topRailY + railH*0.8 + 2.8, topZ0 - 1.55}
	s.deck.addCylinder(staffBase, staffTop, 0.055, 0.035, 8, true, true)
	s.trim.addSphere(staffTop, 0.08, 8, 6)
	mprshAddWavingFlag(s, staffTop, 2.2, 1.15, -1.0, spec.isGhost, rng)

	// Ship's Helm Wheel on the quarterdeck / poop deck.
	wheelZ := poopZ1 - 0.95
	if spec.poopTiers >= 2 {
		wheelZ = poopZ0 + poopLen*0.52 + 0.75
	}
	mprshAddShipWheel(s, [3]float64{0, tier1TopY + 0.08, wheelZ}, 0.52)
}

func mprshAddSternLantern(s *mprshSlots, center [3]float64, rad, h float64, isGhost bool, rng *rand.Rand) {
	cant := 0.0
	if isGhost {
		cant = (rng.Float64() - 0.5) * 0.18
	}
	// Mounting bracket arm.
	s.iron.addCylinder(
		[3]float64{center[0], center[1] - h*0.55, center[2] + 0.36},
		[3]float64{center[0], center[1] - h*0.42, center[2]},
		0.04, 0.035, 6, true, true,
	)
	// Lantern base & spire cap.
	s.trim.addCylinder(
		[3]float64{center[0], center[1] - h*0.48, center[2]},
		[3]float64{center[0], center[1] - h*0.30, center[2]},
		rad*0.45, rad*0.95, 6, true, true,
	)
	s.trim.addCylinder(
		[3]float64{center[0], center[1] + h*0.28, center[2]},
		[3]float64{center[0] + cant*0.2, center[1] + h*0.62, center[2]},
		rad*1.05, rad*0.12, 6, true, true,
	)
	// Glowing lantern glass core.
	s.lantern.addCylinder(
		[3]float64{center[0], center[1] - h*0.30, center[2]},
		[3]float64{center[0], center[1] + h*0.28, center[2]},
		rad*0.76, rad*0.86, 6, true, true,
	)
	// Corner brass cage struts.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		sx := center[0] + math.Cos(ang)*rad*0.90
		sz := center[2] + math.Sin(ang)*rad*0.90
		s.trim.addCylinder(
			[3]float64{sx, center[1] - h*0.32, sz},
			[3]float64{sx, center[1] + h*0.30, sz},
			0.022, 0.022, 5, true, true,
		)
	}
}

func mprshAddShipWheel(s *mprshSlots, base [3]float64, wheelR float64) {
	hubY := base[1] + wheelR + 0.38
	// Pedestal & binnacle compass stand.
	s.deck.addBox([3]float64{base[0], base[1] + 0.42, base[2] + 0.14}, 0.36, 0.84, 0.24)
	s.deck.addBox([3]float64{base[0], base[1] + 0.48, base[2] + 0.42}, 0.28, 0.96, 0.26)
	s.trim.addSphere([3]float64{base[0], base[1] + 1.02, base[2] + 0.42}, 0.12, 8, 6)
	// Axle.
	s.iron.addCylinder([3]float64{base[0], hubY, base[2] - 0.12}, [3]float64{base[0], hubY, base[2] + 0.24}, 0.05, 0.05, 8, true, true)
	// Wheel rim (oriented in XY plane facing Z).
	s.trim.addTorus([3]float64{base[0], hubY, base[2] - 0.02}, wheelR, 0.045, math.Pi*0.5, 0, 0, 16, 6)
	s.trim.addCylinder([3]float64{base[0], hubY, base[2] - 0.08}, [3]float64{base[0], hubY, base[2] + 0.04}, 0.11, 0.11, 10, true, true)
	// 8 radial turned spokes protruding past the rim as handles.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		dx := math.Cos(ang) * (wheelR + 0.16)
		dy := math.Sin(ang) * (wheelR + 0.16)
		s.deck.addCylinder(
			[3]float64{base[0], hubY, base[2] - 0.02},
			[3]float64{base[0] + dx, hubY + dy, base[2] - 0.02},
			0.024, 0.020, 6, true, true,
		)
	}
}

// ---------------------------------------------------------------------------
// Forecastle, Bowsprit, Figurehead & Anchor
// ---------------------------------------------------------------------------

func mprshBuildForecastleAndBowsprit(s *mprshSlots, spec mprshHullSpec, rng *rand.Rand) {
	foreZ0 := mprshHullZ(spec, spec.foreStartT)
	foreZ1 := mprshHullZ(spec, 0.97)
	foreMidZ := 0.5 * (foreZ0 + foreZ1)
	foreLen := foreZ1 - foreZ0
	baseY := mprshDeckY(spec, spec.foreStartT)
	foreTopY := baseY + spec.foreHeight
	foreW := mprshHalfBeam(spec, spec.foreStartT+0.04) * 1.62

	// Raised forecastle deck structure.
	s.hull.addBox([3]float64{0, baseY + spec.foreHeight*0.5, foreMidZ}, foreW*0.86, spec.foreHeight, foreLen*0.82)
	s.deck.addBox([3]float64{0, foreTopY + 0.05, foreMidZ}, foreW*0.82, 0.10, foreLen*0.78)
	// Forecastle aft railing.
	s.trim.addBox([3]float64{0, foreTopY + 0.52, foreZ0 + 0.14}, foreW*0.82, 0.10, 0.12)
	for i := -2; i <= 2; i++ {
		px := float64(i) * foreW * 0.18
		s.hull.addBox([3]float64{px, foreTopY + 0.28, foreZ0 + 0.14}, 0.08, 0.52, 0.08)
	}

	// Angled Bowsprit extending forward and upward from the bow stem.
	bowBase := [3]float64{0, foreTopY + 0.15, foreZ0 + foreLen*0.35}
	bowLen := spec.depth * 0.34
	bowTip := [3]float64{0, foreTopY + 0.15 + bowLen*0.36, foreZ1 + bowLen*0.92}
	s.deck.addCylinder(bowBase, bowTip, spec.width*0.036, spec.width*0.016, 10, true, true)

	// Iron gammoning bands around bowsprit.
	for _, f := range []float64{0.35, 0.60, 0.82} {
		p := mprshLerp3(bowBase, bowTip, f)
		p2 := mprshLerp3(bowBase, bowTip, f+0.025)
		r := spec.width * (0.036*(1-f) + 0.016*f) * 1.15
		s.iron.addCylinder(p, p2, r, r, 10, true, true)
	}

	// Spritsail cross-yard slung beneath the bowsprit.
	spMid := mprshLerp3(bowBase, bowTip, 0.62)
	spHalf := spec.width * 0.44
	s.deck.addCylinder(
		[3]float64{-spHalf, spMid[1] - 0.12, spMid[2]},
		[3]float64{spHalf, spMid[1] - 0.12, spMid[2]},
		0.05, 0.05, 8, true, true,
	)

	// Martingale dolphin striker and bobstay rigging connecting bowsprit to bow stem.
	strikerTop := mprshLerp3(bowBase, bowTip, 0.66)
	strikerBot := [3]float64{0, strikerTop[1] - spec.hullDepth*0.42, strikerTop[2] - 0.18}
	s.deck.addCylinder(strikerTop, strikerBot, 0.045, 0.03, 6, true, true)
	stemAnchor := [3]float64{0, mprshKeelY(spec, 0.94) + spec.hullDepth*0.45, mprshHullZ(spec, 0.99)}
	s.rigging.addCylinder(bowTip, strikerBot, 0.024, 0.024, 5, true, true)
	s.rigging.addCylinder(strikerBot, stemAnchor, 0.026, 0.026, 5, true, true)
	s.rigging.addCylinder(strikerTop, stemAnchor, 0.028, 0.028, 5, true, true)

	// Ornate Figurehead beneath the bowsprit.
	figBase := [3]float64{0, foreTopY - 0.20, foreZ1 + 0.30}
	figTip := [3]float64{0, foreTopY + 0.42, foreZ1 + 1.45}
	s.trim.addCylinder(figBase, figTip, 0.24, 0.12, 8, true, true)
	s.trim.addSphere(figTip, 0.22, 10, 8)
	// Swept wing / crest plates on figurehead.
	for _, side := range []float64{-1, 1} {
		s.trim.addOrientedBox(
			[3]float64{side * 0.22, foreTopY + 0.10, foreZ1 + 0.72},
			0.10, 0.36, 0.95, 0.25, side*0.22, side*0.18,
		)
	}

	// Catheads and hanging cast-iron Anchor on starboard bow.
	for _, side := range []float64{-1, 1} {
		catBase := [3]float64{side * foreW * 0.34, foreTopY + 0.16, foreZ1 - 0.65}
		catTip := [3]float64{side * (foreW*0.46 + 0.65), foreTopY + 0.34, foreZ1 - 0.15}
		s.deck.addCylinder(catBase, catTip, 0.11, 0.09, 6, true, true)
		if side > 0 {
			mprshAddAnchor(s, [3]float64{catTip[0] + 0.08, catTip[1] - 0.15, catTip[2]}, math.Min(1.6, spec.hullDepth*0.42))
		}
	}
	_ = rng
}

func mprshAddAnchor(s *mprshSlots, top [3]float64, size float64) {
	// Ring and timber stock.
	s.iron.addTorus([3]float64{top[0], top[1] - 0.08, top[2]}, size*0.11, 0.032, 0, 0, math.Pi*0.5, 10, 5)
	s.deck.addBox([3]float64{top[0], top[1] - size*0.22, top[2]}, 0.14, 0.14, size*0.66)
	// Vertical shank.
	bot := [3]float64{top[0], top[1] - size, top[2]}
	s.iron.addCylinder([3]float64{top[0], top[1] - 0.14, top[2]}, bot, 0.055, 0.070, 6, true, true)
	// Curved fluke arms & barbed palms.
	for _, side := range []float64{-1, 1} {
		armMid := [3]float64{top[0], bot[1] + size*0.14, top[2] + side*size*0.32}
		armTip := [3]float64{top[0], bot[1] + size*0.36, top[2] + side*size*0.44}
		s.iron.addCylinder(bot, armMid, 0.055, 0.048, 6, true, true)
		s.iron.addCylinder(armMid, armTip, 0.048, 0.020, 6, true, true)
	}
}

// ---------------------------------------------------------------------------
// Broadside Cannons & Deck Props
// ---------------------------------------------------------------------------

func mprshBuildBroadsideCannons(s *mprshSlots, spec mprshHullSpec, rng *rand.Rand) {
	startT := spec.poopStartT + 0.05
	endT := spec.foreStartT - 0.05
	if endT <= startT {
		return
	}
	for row := 0; row < spec.cannonDecks; row++ {
		count := spec.cannonsPerRow
		if row == 1 && count > 3 {
			count--
		}
		for i := 0; i < count; i++ {
			frac := 0.5
			if count > 1 {
				frac = float64(i) / float64(count-1)
			}
			t := startT + frac*(endT-startT)
			z := mprshHullZ(spec, t)
			hb := mprshHalfBeam(spec, t)
			var y float64
			var xBase float64
			if row == 0 {
				// Upper main-deck broadside cannons.
				y = mprshDeckY(spec, t) + spec.bulwarkH*0.48
				xBase = hb * 0.82
			} else {
				// Lower gun-deck cannons protruding through hull gunports.
				y = mprshDeckY(spec, t) - spec.hullDepth*0.26
				xBase = hb * 0.94
			}

			for _, side := range []float64{-1, 1} {
				jitterYaw := 0.0
				if spec.isGhost {
					jitterYaw = (rng.Float64() - 0.5) * 0.14
				}
				// Gunport timber frame & open lid.
				portX := side * (xBase + 0.08)
				s.trim.addBox([3]float64{portX, y, z}, 0.14, 0.46, 0.48)
				s.hull.addOrientedBox([3]float64{portX + side*0.10, y + 0.28, z}, 0.08, 0.34, 0.44, 0, 0, -side*0.65)

				// Tapered cast-iron cannon barrel with breech cascabel & muzzle swell.
				p0 := [3]float64{side * (xBase - 0.38), y, z}
				p1 := [3]float64{side * (xBase + 0.72), y + 0.03, z + jitterYaw*0.6}
				s.iron.addCylinder(p0, p1, 0.13, 0.088, 10, true, true)
				s.iron.addSphere(p0, 0.11, 8, 6)
				// Muzzle ring.
				muzzle := mprshLerp3(p0, p1, 0.94)
				s.iron.addCylinder(muzzle, p1, 0.11, 0.10, 10, true, true)

				// Timber gun carriage on upper deck.
				if row == 0 {
					s.deck.addBox([3]float64{side * (xBase - 0.20), y - 0.18, z}, 0.56, 0.24, 0.34)
				}
			}
		}
	}
}

func mprshBuildDeckProps(s *mprshSlots, spec mprshHullSpec, rng *rand.Rand) {
	// Main cargo hatch grating midship.
	hatchT := 0.59
	hatchZ := mprshHullZ(spec, hatchT)
	hatchY := mprshDeckY(spec, hatchT)
	hatchW := math.Min(2.1, spec.width*0.30)
	hatchL := math.Min(2.4, spec.depth*0.11)
	s.hull.addBox([3]float64{0, hatchY + 0.14, hatchZ}, hatchW, 0.28, hatchL)
	s.deck.addBox([3]float64{0, hatchY + 0.28, hatchZ}, hatchW-0.22, 0.06, hatchL-0.22)
	// Grating slats.
	for i := -2; i <= 2; i++ {
		gx := float64(i) * (hatchW - 0.30) * 0.22
		s.hull.addBox([3]float64{gx, hatchY + 0.32, hatchZ}, 0.06, 0.05, hatchL-0.24)
	}

	// Anchor capstan on fore main deck.
	capT := 0.68
	capZ := mprshHullZ(spec, capT)
	capY := mprshDeckY(spec, capT)
	s.deck.addCylinder([3]float64{0, capY, capZ}, [3]float64{0, capY + 0.92, capZ}, 0.34, 0.28, 10, true, true)
	s.iron.addCylinder([3]float64{0, capY + 0.72, capZ}, [3]float64{0, capY + 0.96, capZ}, 0.34, 0.36, 10, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		s.deck.addCylinder(
			[3]float64{math.Cos(ang) * 0.26, capY + 0.84, capZ + math.Sin(ang)*0.26},
			[3]float64{math.Cos(ang) * 0.95, capY + 0.84, capZ + math.Sin(ang)*0.95},
			0.036, 0.028, 6, true, true,
		)
	}

	// Deck wooden barrels and rope coils near bulwarks.
	for i := 0; i < 4; i++ {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		bt := 0.40 + float64(i)*0.07
		bz := mprshHullZ(spec, bt) + (rng.Float64()-0.5)*0.4
		bx := side * (mprshHalfBeam(spec, bt)*0.68 - 0.32)
		by := mprshDeckY(spec, bt)
		s.deck.addCylinder([3]float64{bx, by, bz}, [3]float64{bx, by + 0.74, bz}, 0.24, 0.22, 10, true, true)
		s.iron.addTorus([3]float64{bx, by + 0.20, bz}, 0.245, 0.020, 0, 0, 0, 10, 4)
		s.iron.addTorus([3]float64{bx, by + 0.56, bz}, 0.235, 0.020, 0, 0, 0, 10, 4)
	}
}

// ---------------------------------------------------------------------------
// Masts, Crow's Nests, Yardarms, Rigging & Billowing Sails
// ---------------------------------------------------------------------------

type mprshMastSpec struct {
	t          float64 // longitudinal position [0..1]
	topY       float64 // masthead height
	baseR      float64 // lower mast radius
	rakeRad    float64 // aft rake angle (negative Z tilt)
	yards      int     // number of square-rigged yards (1..3)
	yardSpan   float64 // full width of lowest yard
	crowsNest  bool
	hasSpanker bool
	flagScale  float64
	tattered   bool
}

func mprshBuildMastsAndRigging(s *mprshSlots, spec mprshHullSpec, masts []mprshMastSpec, withSails bool, rng *rand.Rand) {
	mastTops := make([][3]float64, len(masts))
	mastNests := make([][3]float64, len(masts))

	for mi, m := range masts {
		baseZ := mprshHullZ(spec, m.t)
		baseY := mprshDeckY(spec, m.t)
		if m.t <= spec.poopStartT {
			baseY += spec.poopHeight
			if spec.poopTiers >= 2 && m.t <= spec.poopStartT*0.52 {
				baseY += spec.poopHeight * 0.72
			}
		}
		mastH := m.topY - baseY
		if mastH < 3.0 {
			mastH = 3.0
		}
		topZ := baseZ + math.Sin(m.rakeRad)*mastH
		basePos := [3]float64{0, baseY, baseZ}
		topPos := [3]float64{0, m.topY, topZ}
		mastTops[mi] = topPos

		// Stepped mast sections (lower mast, topmast, topgallant).
		mid1 := mprshLerp3(basePos, topPos, 0.50)
		mid2 := mprshLerp3(basePos, topPos, 0.78)
		s.deck.addCylinder(basePos, mid1, m.baseR, m.baseR*0.78, 12, true, true)
		s.deck.addCylinder(mid1, mid2, m.baseR*0.74, m.baseR*0.52, 10, true, true)
		s.deck.addCylinder(mid2, topPos, m.baseR*0.48, m.baseR*0.26, 8, true, true)
		// Masthead gilded truck cap.
		s.trim.addSphere(topPos, m.baseR*0.55, 8, 6)

		// Iron mast reinforcement hoops along lower mast.
		for k := 1; k <= 4; k++ {
			f := float64(k) * 0.11
			p0 := mprshLerp3(basePos, topPos, f)
			p1 := mprshLerp3(basePos, topPos, f+0.014)
			r := m.baseR * (1.0 - f*0.4) * 1.12
			s.iron.addCylinder(p0, p1, r, r, 10, true, true)
		}

		// Wooden Crow's Nest (fighting top) with slatted railing.
		nestPos := mprshLerp3(basePos, topPos, 0.48)
		mastNests[mi] = nestPos
		if m.crowsNest {
			nestR := math.Max(0.65, m.baseR*3.4)
			s.deck.addCylinder(
				[3]float64{nestPos[0], nestPos[1] - 0.10, nestPos[2]},
				[3]float64{nestPos[0], nestPos[1] + 0.08, nestPos[2]},
				nestR*0.86, nestR, 12, true, true,
			)
			// Slatted crow's nest railing & top ring.
			s.hull.addTorus([3]float64{nestPos[0], nestPos[1] + 0.56, nestPos[2]}, nestR, 0.055, 0, 0, 0, 12, 5)
			for p := 0; p < 8; p++ {
				ang := float64(p) * math.Pi * 0.25
				px := nestPos[0] + math.Cos(ang)*nestR*0.95
				pz := nestPos[2] + math.Sin(ang)*nestR*0.95
				s.hull.addCylinder(
					[3]float64{px, nestPos[1] + 0.06, pz},
					[3]float64{px, nestPos[1] + 0.56, pz},
					0.038, 0.038, 5, true, true,
				)
			}
		}

		// Port and starboard shroud cables + horizontal ratline ladder rungs.
		hb := mprshHalfBeam(spec, m.t) * 0.88
		shroudDeckY := mprshDeckY(spec, m.t) + spec.bulwarkH*0.85
		const shroudCount = 4
		for _, side := range []float64{-1, 1} {
			shroudBases := make([][3]float64, shroudCount)
			for si := 0; si < shroudCount; si++ {
				dz := (float64(si) - float64(shroudCount-1)*0.5) * 0.55
				sb := [3]float64{side * hb, shroudDeckY, baseZ + dz}
				st := [3]float64{side * (m.baseR * 1.8), nestPos[1] - 0.06, nestPos[2] + dz*0.20}
				shroudBases[si] = sb
				s.rigging.addCylinder(sb, st, 0.028, 0.024, 5, true, true)
				// Iron chainplate deadeye at hull rail.
				s.iron.addSphere(sb, 0.07, 6, 5)
			}
			// Horizontal ratline rungs climbing the shroud fan.
			ratlines := 9
			for rl := 1; rl < ratlines; rl++ {
				rf := float64(rl) / float64(ratlines)
				leftEnd := mprshLerp3(shroudBases[0], [3]float64{side * m.baseR * 1.8, nestPos[1] - 0.06, nestPos[2] - 0.33}, rf)
				rightEnd := mprshLerp3(shroudBases[shroudCount-1], [3]float64{side * m.baseR * 1.8, nestPos[1] - 0.06, nestPos[2] + 0.33}, rf)
				s.rigging.addCylinder(leftEnd, rightEnd, 0.015, 0.015, 4, true, true)
			}
			// Upper topmast shrouds from crow's nest rim to topmast hound.
			upperTarget := mprshLerp3(basePos, topPos, 0.82)
			nestEdge := [3]float64{side * math.Max(0.60, m.baseR*3.0), nestPos[1] + 0.04, nestPos[2]}
			s.rigging.addCylinder(nestEdge, upperTarget, 0.022, 0.018, 5, true, true)
		}

		// Horizontal Yardarms and Billowing Square Sails.
		yardFracs := []float64{0.34, 0.64, 0.86}
		yardScales := []float64{1.00, 0.78, 0.56}
		sailDrops := []float64{mastH * 0.25, mastH * 0.22, mastH * 0.16}
		for yi := 0; yi < m.yards && yi < len(yardFracs); yi++ {
			yp := mprshLerp3(basePos, topPos, yardFracs[yi])
			halfSpan := m.yardSpan * yardScales[yi] * 0.5
			cantY := 0.0
			if m.tattered {
				cantY = (rng.Float64() - 0.5) * 0.55
			}
			yL := [3]float64{-halfSpan, yp[1] - cantY, yp[2] + m.baseR*1.1}
			yR := [3]float64{halfSpan, yp[1] + cantY, yp[2] + m.baseR*1.1}
			s.deck.addCylinder(yL, yR, m.baseR*0.42, m.baseR*0.42, 8, true, true)
			// Yard lifts connecting yard tips to mast above.
			liftAnchor := mprshLerp3(basePos, topPos, math.Min(0.98, yardFracs[yi]+0.16))
			s.rigging.addCylinder(yL, liftAnchor, 0.018, 0.018, 4, true, true)
			s.rigging.addCylinder(yR, liftAnchor, 0.018, 0.018, 4, true, true)

			if withSails {
				drop := sailDrops[yi]
				billow := drop * (0.28 + rng.Float64()*0.06)
				mprshAddBillowingSquareSail(s, yL, yR, drop, billow, m.tattered, rng)
			}
		}

		// Optional aft Spanker / Gaff Boom & Fore-and-Aft Sail on rear mast.
		if m.hasSpanker {
			gaffBase := mprshLerp3(basePos, topPos, 0.52)
			gaffTip := [3]float64{0, gaffBase[1] + mastH*0.18, gaffBase[2] - spec.depth*0.18}
			boomBase := mprshLerp3(basePos, topPos, 0.16)
			boomTip := [3]float64{0, boomBase[1] + 0.18, boomBase[2] - spec.depth*0.21}
			s.deck.addCylinder(gaffBase, gaffTip, m.baseR*0.45, m.baseR*0.26, 8, true, true)
			s.deck.addCylinder(boomBase, boomTip, m.baseR*0.50, m.baseR*0.30, 8, true, true)
			s.rigging.addCylinder(gaffTip, topPos, 0.018, 0.018, 4, true, true)

			if withSails {
				mprshAddSpankerSail(s, gaffBase, gaffTip, boomTip, boomBase, 0.55, m.tattered, rng)
			}
		}

		// Masthead streaming pirate pennant flag.
		mprshAddWavingFlag(s, topPos, 2.2*m.flagScale, 0.72*m.flagScale, -1.0, m.tattered, rng)
	}

	// Longitudinal stays connecting masts together and forward to the bowsprit.
	bowTip := [3]float64{0, mprshDeckY(spec, spec.foreStartT) + spec.foreHeight + 0.15 + spec.depth*0.34*0.36, mprshHullZ(spec, 0.97) + spec.depth*0.34*0.92}
	bowMid := [3]float64{0, mprshDeckY(spec, spec.foreStartT) + spec.foreHeight + 0.15 + spec.depth*0.18*0.36, mprshHullZ(spec, 0.97) + spec.depth*0.18*0.92}

	if len(mastTops) > 0 {
		// Foremast forestays to bowsprit.
		s.rigging.addCylinder(mastTops[0], bowTip, 0.024, 0.024, 5, true, true)
		s.rigging.addCylinder(mastNests[0], bowMid, 0.028, 0.028, 5, true, true)

		// Jib triangular sails flying on the bowsprit stays.
		if withSails {
			foreClew := [3]float64{0, bowMid[1] + 0.65, mprshHullZ(spec, 0.88)}
			mprshAddTriangularJibSail(s, mastTops[0], bowTip, foreClew, 0.45, spec.isGhost, rng)
			innerClew := [3]float64{0, bowMid[1] + 0.20, mprshHullZ(spec, 0.80)}
			mprshAddTriangularJibSail(s, mastNests[0], bowMid, innerClew, 0.38, spec.isGhost, rng)
		}
	}

	// Inter-mast stays.
	for i := 0; i < len(mastTops)-1; i++ {
		s.rigging.addCylinder(mastTops[i], mastTops[i+1], 0.022, 0.022, 5, true, true)
		s.rigging.addCylinder(mastNests[i], mastTops[i+1], 0.022, 0.022, 5, true, true)
	}
	// Aft backstay from rearmost mast to stern taffrail.
	if len(mastTops) > 0 {
		last := len(mastTops) - 1
		sternZ := mprshHullZ(spec, 0.02)
		sternY := mprshDeckY(spec, 0.02) + spec.poopHeight + 0.5
		s.rigging.addCylinder(mastTops[last], [3]float64{0, sternY, sternZ}, 0.022, 0.022, 5, true, true)
	}
}

// mprshAddBillowingSquareSail generates a double-sided wind-filled billowing square sail.
func mprshAddBillowingSquareSail(s *mprshSlots, yL, yR [3]float64, drop, billow float64, tattered bool, rng *rand.Rand) {
	const (
		uSegs = 12
		vSegs = 8
	)
	// Optional jagged tear profile along the bottom edge for ghost ships.
	tearDrop := make([]float64, uSegs+1)
	if tattered {
		for iu := 0; iu <= uSegs; iu++ {
			tearDrop[iu] = 0.62 + rng.Float64()*0.42
		}
	} else {
		for iu := 0; iu <= uSegs; iu++ {
			tearDrop[iu] = 1.0
		}
	}

	grid := make([][][3]float64, uSegs+1)
	for iu := 0; iu <= uSegs; iu++ {
		u := float64(iu) / float64(uSegs)
		topPt := mprshLerp3(yL, yR, u)
		col := make([][3]float64, vSegs+1)
		// Slight arch cut at bottom center (classic roach curve) plus ghost tears.
		roach := 1.0 - 0.10*math.Sin(u*math.Pi)
		localDrop := drop * roach * tearDrop[iu]
		for iv := 0; iv <= vSegs; iv++ {
			v := float64(iv) / float64(vSegs)
			// Wind billows forward (+Z) in a smooth double-sine belly.
			belly := math.Sin(u*math.Pi) * math.Sin(v*math.Pi*0.85) * billow
			// Subtle cloth vertical ripple.
			ripple := math.Sin(u*math.Pi*6.0) * 0.025 * billow * v
			// Slight flare outward at bottom clews.
			flare := (u - 0.5) * 0.10 * v * mprshLen3(mprshSub3(yR, yL))
			col[iv] = [3]float64{
				topPt[0] + flare,
				topPt[1] - v*localDrop,
				topPt[2] + belly + ripple,
			}
		}
		grid[iu] = col
	}

	mprshEmitDoubleSidedGrid(&s.sail, grid, uSegs, vSegs, 0.015)
}

func mprshAddTriangularJibSail(s *mprshSlots, head, tack, clew [3]float64, billow float64, tattered bool, rng *rand.Rand) {
	const (
		uSegs = 6
		vSegs = 6
	)
	grid := make([][][3]float64, uSegs+1)
	for iu := 0; iu <= uSegs; iu++ {
		u := float64(iu) / float64(uSegs)
		col := make([][3]float64, vSegs+1)
		tear := 1.0
		if tattered {
			tear = 0.78 + rng.Float64()*0.22
		}
		for iv := 0; iv <= vSegs; iv++ {
			v := float64(iv) / float64(vSegs) * tear
			// Map (u,v) onto triangle with a small non-degenerate apex width at v=0.
			a := mprshLerp3(head, tack, v)
			b := mprshLerp3(head, clew, v)
			p := mprshLerp3(a, b, u)
			belly := math.Sin(u*math.Pi) * math.Sin(v*math.Pi) * billow
			p[0] += belly
			col[iv] = p
		}
		grid[iu] = col
	}
	mprshEmitDoubleSidedGrid(&s.sail, grid, uSegs, vSegs, 0.012)
}

func mprshAddSpankerSail(s *mprshSlots, gaffBase, gaffTip, boomTip, boomBase [3]float64, billow float64, tattered bool, rng *rand.Rand) {
	const (
		uSegs = 8
		vSegs = 6
	)
	grid := make([][][3]float64, uSegs+1)
	for iu := 0; iu <= uSegs; iu++ {
		u := float64(iu) / float64(uSegs)
		topPt := mprshLerp3(gaffBase, gaffTip, u)
		botPt := mprshLerp3(boomBase, boomTip, u)
		if tattered && iu > 2 {
			botPt[1] += rng.Float64() * 0.45
		}
		col := make([][3]float64, vSegs+1)
		for iv := 0; iv <= vSegs; iv++ {
			v := float64(iv) / float64(vSegs)
			p := mprshLerp3(topPt, botPt, v)
			p[0] += math.Sin(u*math.Pi) * math.Sin(v*math.Pi) * billow
			col[iv] = p
		}
		grid[iu] = col
	}
	mprshEmitDoubleSidedGrid(&s.sail, grid, uSegs, vSegs, 0.014)
}

func mprshAddWavingFlag(s *mprshSlots, attach [3]float64, length, height, dirZ float64, tattered bool, rng *rand.Rand) {
	const (
		uSegs = 8
		vSegs = 3
	)
	phase := rng.Float64() * math.Pi * 2.0
	grid := make([][][3]float64, uSegs+1)
	for iu := 0; iu <= uSegs; iu++ {
		u := float64(iu) / float64(uSegs)
		// Pennant tapers toward the trailing tip.
		taper := 1.0 - 0.55*u
		if tattered && iu == uSegs {
			taper *= 0.65
		}
		waveX := math.Sin(u*math.Pi*2.2+phase) * 0.22 * u * length
		col := make([][3]float64, vSegs+1)
		for iv := 0; iv <= vSegs; iv++ {
			v := float64(iv) / float64(vSegs)
			col[iv] = [3]float64{
				attach[0] + waveX,
				attach[1] - (v-0.25)*height*taper,
				attach[2] + dirZ*u*length,
			}
		}
		grid[iu] = col
	}
	mprshEmitDoubleSidedGrid(&s.flag, grid, uSegs, vSegs, 0.008)
}

// mprshEmitDoubleSidedGrid emits front and back offset faces of a cloth/sail grid with clean outward normals.
func mprshEmitDoubleSidedGrid(b *mprshBuilder, grid [][][3]float64, uSegs, vSegs int, halfThick float64) {
	for iu := 0; iu < uSegs; iu++ {
		u0 := float64(iu) / float64(uSegs)
		u1 := float64(iu+1) / float64(uSegs)
		for iv := 0; iv < vSegs; iv++ {
			v0 := float64(iv) / float64(vSegs)
			v1 := float64(iv+1) / float64(vSegs)
			p00 := grid[iu][iv]
			p10 := grid[iu+1][iv]
			p11 := grid[iu+1][iv+1]
			p01 := grid[iu][iv+1]
			// Skip degenerate triangles if edges collapsed.
			n := mprshCross3(mprshSub3(p10, p00), mprshSub3(p11, p00))
			if mprshLen3(n) < 1e-8 {
				n = mprshCross3(mprshSub3(p11, p00), mprshSub3(p01, p00))
				if mprshLen3(n) < 1e-8 {
					continue
				}
			}
			nn := mprshNorm3(n)
			off := mprshScale3(nn, halfThick)
			// Front face (+normal).
			b.addFlatQuad(
				mprshAdd3(p00, off),
				mprshAdd3(p10, off),
				mprshAdd3(p11, off),
				mprshAdd3(p01, off),
				u0, v0, u1, v1,
			)
			// Back face (-normal, reversed winding).
			b.addFlatQuad(
				mprshSub3(p00, off),
				mprshSub3(p01, off),
				mprshSub3(p11, off),
				mprshSub3(p10, off),
				u0, v0, u1, v1,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mprshBuilder)
// ---------------------------------------------------------------------------

type mprshBuilder struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (b *mprshBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mprshNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.norm = append(b.norm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mprshBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mprshBuilder) addQuad(i0, i1, i2, i3 uint32) {
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mprshBuilder) addFlatQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	n := mprshFaceNormal(p0, p1, p2)
	i0 := b.addVert(p0, n, u0, v0)
	i1 := b.addVert(p1, n, u1, v0)
	i2 := b.addVert(p2, n, u1, v1)
	i3 := b.addVert(p3, n, u0, v1)
	b.addQuad(i0, i1, i2, i3)
}

func (b *mprshBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mprshBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.norm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.norm, b.idx),
	})
}

func (b *mprshBuilder) addBox(center [3]float64, sx, sy, sz float64) {
	b.addOrientedBox(center, sx, sy, sz, 0, 0, 0)
}

func (b *mprshBuilder) addOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		r := mprshRotXYZ(corners[i], rx, ry, rz)
		corners[i] = [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		b.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func (b *mprshBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mprshSub3(p1, p0)
	length := mprshLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mprshScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mprshDot3(up, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mprshNorm3(mprshCross3(ref, up))
	vAxis := mprshCross3(up, uAxis)

	base := uint32(len(b.pos))
	slope := (r0 - r1) / length
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mprshAdd3(mprshScale3(uAxis, ca), mprshScale3(vAxis, sa))
		n := mprshNorm3(mprshAdd3(radDir, mprshScale3(up, slope)))
		b.addVert(mprshAdd3(p0, mprshScale3(radDir, r0)), n, u, 0)
		b.addVert(mprshAdd3(p1, mprshScale3(radDir, r1)), n, u, 1)
	}
	for i := 0; i < sides; i++ {
		a := base + uint32(i*2)
		c := a + 1
		d := a + 3
		e := a + 2
		b.addQuad(a, e, d, c)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mprshScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mprshAdd3(mprshScale3(uAxis, ca), mprshScale3(vAxis, sa))
			b.addVert(mprshAdd3(p0, mprshScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mprshAdd3(mprshScale3(uAxis, ca), mprshScale3(vAxis, sa))
			b.addVert(mprshAdd3(p1, mprshScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mprshBuilder) addSphere(center [3]float64, radius float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(b.pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := [3]float64{sp * ct, cp, sp * st}
			p := [3]float64{center[0] + n[0]*radius, center[1] + n[1]*radius, center[2] + n[2]*radius}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mprshBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 4 {
		tubeSegs = 4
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
			rp := mprshRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mprshRotXYZ(ln, tiltX, tiltY, tiltZ)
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

func (b *mprshBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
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
		b.addCylinder(prev, cur, thickness, thickness, 8, i == 1, i == segs)
		prev = cur
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mprshRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mprshAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mprshSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mprshScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mprshLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mprshDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mprshCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mprshLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mprshNorm3(a [3]float64) [3]float64 {
	l := mprshLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mprshFaceNormal(a, b, c [3]float64) [3]float64 {
	return mprshNorm3(mprshCross3(mprshSub3(b, a), mprshSub3(c, a)))
}

func mprshCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
