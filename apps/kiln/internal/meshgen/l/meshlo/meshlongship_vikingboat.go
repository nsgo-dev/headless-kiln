package meshlo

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
	mvkbtDefaultStyle = "drakkar"
	mvkbtDefaultSails = true
	mvkbtDefaultOars  = true
	mvkbtDefaultSeed  = int64(1)

	mvkbtMinWidth   = 1.60
	mvkbtMaxWidth   = 8.00
	mvkbtMinDepth   = 6.00
	mvkbtMaxDepth   = 32.00
	mvkbtMinHeight  = 0.70
	mvkbtMaxHeight  = 4.00
	mvkbtMinShields = 0
	mvkbtMaxShields = 14
)

// mvkbtCommand builds the rowed-drakkar, rowed-knarr and karve styles of kiln gen mesh longship, the models kiln gen mesh vikingboat made before it was merged into longship.
var mvkbtCommand = &clikit.Command{
	Name:   "meshlongship",
	Define: mvkbtDefine,
}

type mvkbtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Shields int
	Sails   bool
	Oars    bool
	Seed    int64
}

type mvkbtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Shields   int        `json:"shields"`
	Sails     bool       `json:"sails"`
	Oars      bool       `json:"oars"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mvkbtResult struct {
	clikit.Result
	mvkbtReport
}

func mvkbtStyleDefaults(style string) (width, depth, height float64, shields int) {
	switch style {
	case "knarr":
		return 4.60, 13.50, 2.05, 4
	case "karve":
		return 3.10, 11.50, 1.25, 6
	default: // drakkar
		return 3.60, 16.00, 1.45, 10
	}
}

func mvkbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		shields int
		sails   bool
		oars    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mvkbtDefaultStyle, "Viking vessel `style`: drakkar, knarr, or karve")
	fs.Float64Var(&width, "width", 0, "overall hull beam `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall hull length (`depth`) in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "midships hull freeboard `height` in meters (0 = style default)")
	fs.IntVar(&shields, "shields", -1, "round Viking `shields` per side (0..14; -1 = style default)")
	fs.BoolVar(&sails, "sails", mvkbtDefaultSails, "hoist billowing striped square sail (false furls sail on yard)")
	fs.BoolVar(&oars, "oars", mvkbtDefaultOars, "deploy rowing oars through side oarports")
	fs.Int64Var(&seed, "seed", mvkbtDefaultSeed, "deterministic PRNG `seed` for shield patterns, sail ripple, and cargo jitter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh longship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh longship needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "drakkar", "knarr", "karve":
		default:
			return clikit.Usagef("-style must be drakkar, knarr, or karve, got %q", style)
		}

		defW, defD, defH, defShields := mvkbtStyleDefaults(style)

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mvkbtMinWidth || width > mvkbtMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mvkbtMinWidth, mvkbtMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mvkbtMinDepth || depth > mvkbtMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mvkbtMinDepth, mvkbtMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mvkbtMinHeight || height > mvkbtMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mvkbtMinHeight, mvkbtMaxHeight, height)
		}

		if shields == -1 {
			shields = defShields
		} else if shields < mvkbtMinShields || shields > mvkbtMaxShields {
			return clikit.Usagef("-shields must be in [%d, %d], got %d", mvkbtMinShields, mvkbtMaxShields, shields)
		}

		opts := mvkbtOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Shields: shields,
			Sails:   sails,
			Oars:    oars,
			Seed:    seed,
		}

		rep, err := mvkbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvkbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshlongship"},
			mvkbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, shields=%d, sails=%t, oars=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Shields, rep.Sails, rep.Oars, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mvkbtSlots groups the 9 PBR material buckets for a Nordic Viking vessel.
type mvkbtSlots struct {
	hullOak    mvkbtBuilder // pine-tarred clinker oak strakes, keel, stempost, dragon head/tail
	deckPine   mvkbtBuilder // weathered pine deck planks, thwarts, mast, yard, oars, barrels/crates
	carvedTrim mvkbtBuilder // ochre-bronze carved crests, rub-rail trim, dragon horns, weather-vane
	sailRed    mvkbtBuilder // crimson wool sail stripes & painted shield quadrants
	sailCream  mvkbtBuilder // unbleached cream wool sail stripes & painted shield quadrants
	shieldBlue mvkbtBuilder // woad-blue painted Viking shield quadrants
	shieldGold mvkbtBuilder // ochre-yellow painted Viking shield quadrants
	iron       mvkbtBuilder // wrought-iron shield bosses/rims, mast rings, anchor, barrel hoops
	rope       mvkbtBuilder // tarred hemp stays, shrouds, halyards, lashings, coiled anchor line
}

// mvkbtHullProfile captures style-specific hull proportions and curvature.
type mvkbtHullProfile struct {
	width      float64 // midships beam (X)
	depth      float64 // overall length (Z)
	height     float64 // midships freeboard (Y)
	beamExp    float64 // planform fullness exponent (smaller = fuller knarr)
	sheerRise  float64 // gunwale rise ratio toward bow/stern
	rockerFrac float64 // keel rocker rise ratio toward bow/stern
	flareExp   float64 // cross-section bilge flare exponent
	strakes    int     // number of clinker strakes per side
	mastHeight float64 // mast height above deck
	yardWidth  float64 // square sail yardarm width
	oarPairs   int     // rowing oar pairs when -oars=true
}

func mvkbtProfileFor(opts mvkbtOptions) mvkbtHullProfile {
	w, l, h := opts.Width, opts.Depth, opts.Height
	switch opts.Style {
	case "knarr":
		return mvkbtHullProfile{
			width:      w,
			depth:      l,
			height:     h,
			beamExp:    0.46,
			sheerRise:  0.40,
			rockerFrac: 0.24,
			flareExp:   0.62,
			strakes:    8,
			mastHeight: math.Max(l*0.56, h*3.4),
			yardWidth:  math.Max(w*1.35, l*0.44),
			oarPairs:   4,
		}
	case "karve":
		return mvkbtHullProfile{
			width:      w,
			depth:      l,
			height:     h,
			beamExp:    0.56,
			sheerRise:  0.48,
			rockerFrac: 0.28,
			flareExp:   0.74,
			strakes:    6,
			mastHeight: math.Max(l*0.54, h*4.2),
			yardWidth:  math.Max(w*1.45, l*0.42),
			oarPairs:   6,
		}
	default: // drakkar
		return mvkbtHullProfile{
			width:      w,
			depth:      l,
			height:     h,
			beamExp:    0.66,
			sheerRise:  0.56,
			rockerFrac: 0.30,
			flareExp:   0.78,
			strakes:    7,
			mastHeight: math.Max(l*0.54, h*5.2),
			yardWidth:  math.Max(w*1.65, l*0.44),
			oarPairs:   10,
		}
	}
}

// halfBeam returns the hull half-width at longitudinal parameter u in [-1, 1].
func (hp mvkbtHullProfile) halfBeam(u float64) float64 {
	au := math.Min(math.Abs(u), 1.0)
	v := 1.0 - au*au
	if v <= 0 {
		return 0.035
	}
	return 0.035 + (hp.width*0.5-0.035)*math.Pow(v, hp.beamExp)
}

// keelY returns the keel bottom elevation at longitudinal parameter u in [-1, 1].
func (hp mvkbtHullProfile) keelY(u float64) float64 {
	au := math.Min(math.Abs(u), 1.0)
	return hp.height * hp.rockerFrac * au * au * au
}

// sheerY returns the gunwale top elevation at longitudinal parameter u in [-1, 1].
func (hp mvkbtHullProfile) sheerY(u float64) float64 {
	au := math.Min(math.Abs(u), 1.0)
	return hp.height * (1.0 + hp.sheerRise*au*au)
}

// sectionPoint returns (x, y) on the starboard side for longitudinal u in [-1, 1]
// and vertical strake fraction t in [0, 1] (0 = keel garboard, 1 = gunwale).
func (hp mvkbtHullProfile) sectionPoint(u, t float64) (float64, float64) {
	ky := hp.keelY(u)
	sy := hp.sheerY(u)
	hb := hp.halfBeam(u)
	// Smooth Viking wineglass/clinker cross-section: flat bottom rising to flared sides.
	x := hb * math.Pow(t, hp.flareExp)
	// Slight concave rise near keel and steeper wall near gunwale.
	yFrac := 0.20*t + 0.80*math.Pow(t, 1.35)
	y := ky + (sy-ky)*yFrac
	return x, y
}

func mvkbtBuild(opts mvkbtOptions) (*scenemodel.Built, mvkbtReport, error) {
	if opts.Width < mvkbtMinWidth || opts.Width > mvkbtMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: width must be in [%.2f, %.2f]", mvkbtMinWidth, mvkbtMaxWidth)
	}
	if opts.Depth < mvkbtMinDepth || opts.Depth > mvkbtMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: depth must be in [%.2f, %.2f]", mvkbtMinDepth, mvkbtMaxDepth)
	}
	if opts.Height < mvkbtMinHeight || opts.Height > mvkbtMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: height must be in [%.2f, %.2f]", mvkbtMinHeight, mvkbtMaxHeight)
	}
	if opts.Shields < mvkbtMinShields || opts.Shields > mvkbtMaxShields {
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: shields must be in [%d, %d]", mvkbtMinShields, mvkbtMaxShields)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	hp := mvkbtProfileFor(opts)
	var s mvkbtSlots

	// 1. Clinker-built overlapping hull strakes, keel, interior ribs, and gunwales.
	mvkbtBuildHull(&s, hp)

	// 2. Deck planking, thwarts, mast-fish, and style-specific deck furnishings.
	switch opts.Style {
	case "drakkar":
		mvkbtBuildDeckAndThwarts(&s, hp, false)
		mvkbtBuildDragonProwAndTail(&s, hp)
	case "knarr":
		mvkbtBuildDeckAndThwarts(&s, hp, true)
		mvkbtBuildKnarrCargoHold(&s, hp, rng)
		mvkbtBuildKnarrPosts(&s, hp)
	case "karve":
		mvkbtBuildDeckAndThwarts(&s, hp, false)
		mvkbtBuildKarveSerpentPosts(&s, hp)
	default:
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: unknown style %q", opts.Style)
	}

	// 3. Mast, yardarm, billowing/furled striped square sail, and hemp rigging.
	mvkbtBuildMastAndSail(&s, hp, opts.Style, opts.Sails, rng)

	// 4. Overlapping painted round shields along both gunwales.
	if opts.Shields > 0 {
		mvkbtBuildShields(&s, hp, opts.Shields, rng)
	}

	// 5. Deployed rowing oars through oarports.
	if opts.Oars {
		mvkbtBuildOars(&s, hp, opts.Style, rng)
	}

	// 6. Starboard side steering oar (styri) and fore-deck wrought-iron anchor.
	mvkbtBuildSteeringOar(&s, hp)
	mvkbtBuildAnchor(&s, hp)

	builders := []*mvkbtBuilder{
		&s.hullOak,
		&s.deckPine,
		&s.carvedTrim,
		&s.sailRed,
		&s.sailCream,
		&s.shieldBlue,
		&s.shieldGold,
		&s.iron,
		&s.rope,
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
		return nil, mvkbtReport{}, errors.New("gen mesh longship: generated empty geometry")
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

	mats := mvkbtMaterials(opts.Style)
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

	nodeName := "vikingboat_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mvkbtReport{}, fmt.Errorf("gen mesh longship: attach node: %w", err)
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

	rep := mvkbtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Shields:   opts.Shields,
		Sails:     opts.Sails,
		Oars:      opts.Oars,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mvkbtCleanVec3(bMin),
		BoundsMax: mvkbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mvkbtWriteGLB(outPath string, opts mvkbtOptions) (mvkbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mvkbtReport{}, errors.New("gen mesh longship: output path is required")
	}

	built, rep, err := mvkbtBuild(opts)
	if err != nil {
		return mvkbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mvkbtReport{}, fmt.Errorf("gen mesh longship: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mvkbtReport{}, fmt.Errorf("gen mesh longship: mkdir: %w", err)
	}
	if err := mvkbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mvkbtReport{}, fmt.Errorf("gen mesh longship: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mvkbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlongship-*.tmp")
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

// mvkbtMaterials returns the 9 PBR materials ordered as:
// [0] hullOak, [1] deckPine, [2] carvedTrim, [3] sailRed, [4] sailCream,
// [5] shieldBlue, [6] shieldGold, [7] iron, [8] rope.
func mvkbtMaterials(style string) [9]scenemodel.Material {
	hullCol := math3d.Vec4{X: 0.20, Y: 0.12, Z: 0.07, W: 1}      // pine-tarred dark oak
	deckCol := math3d.Vec4{X: 0.46, Y: 0.33, Z: 0.19, W: 1}      // weathered pine planks
	trimCol := math3d.Vec4{X: 0.74, Y: 0.56, Z: 0.24, W: 1}      // gilded Norse bronze-ochre
	sailRedCol := math3d.Vec4{X: 0.62, Y: 0.14, Z: 0.12, W: 1}   // madder crimson wool
	sailCreamCol := math3d.Vec4{X: 0.88, Y: 0.83, Z: 0.72, W: 1} // unbleached cream wool
	blueCol := math3d.Vec4{X: 0.14, Y: 0.27, Z: 0.48, W: 1}      // woad blue shield paint
	goldCol := math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.16, W: 1}      // weld yellow shield paint
	ironCol := math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1}      // wrought iron
	ropeCol := math3d.Vec4{X: 0.54, Y: 0.44, Z: 0.29, W: 1}      // tarred hemp rope

	switch style {
	case "knarr":
		hullCol = math3d.Vec4{X: 0.25, Y: 0.16, Z: 0.09, W: 1}    // warmer tarred merchant oak
		sailRedCol = math3d.Vec4{X: 0.54, Y: 0.19, Z: 0.14, W: 1} // rust-red wool stripes
		trimCol = math3d.Vec4{X: 0.62, Y: 0.44, Z: 0.20, W: 1}    // oiled oak-bronze trim
	case "karve":
		hullCol = math3d.Vec4{X: 0.22, Y: 0.14, Z: 0.08, W: 1}    // smoked Nordic oak
		sailRedCol = math3d.Vec4{X: 0.16, Y: 0.32, Z: 0.46, W: 1} // fjord-blue & cream striped sail
		trimCol = math3d.Vec4{X: 0.80, Y: 0.63, Z: 0.27, W: 1}    // bright gilded bronze vane & trim
	}

	return [9]scenemodel.Material{
		{Name: "vikingboat_hull_oak", BaseColor: hullCol, Metallic: 0.03, Roughness: 0.62},
		{Name: "vikingboat_deck_pine", BaseColor: deckCol, Metallic: 0.02, Roughness: 0.68},
		{Name: "vikingboat_carved_trim", BaseColor: trimCol, Metallic: 0.62, Roughness: 0.36},
		{Name: "vikingboat_sail_crimson", BaseColor: sailRedCol, Metallic: 0.0, Roughness: 0.86},
		{Name: "vikingboat_sail_cream", BaseColor: sailCreamCol, Metallic: 0.0, Roughness: 0.88},
		{Name: "vikingboat_shield_cobalt", BaseColor: blueCol, Metallic: 0.02, Roughness: 0.72},
		{Name: "vikingboat_shield_ochre", BaseColor: goldCol, Metallic: 0.02, Roughness: 0.70},
		{Name: "vikingboat_wrought_iron", BaseColor: ironCol, Metallic: 0.86, Roughness: 0.40},
		{Name: "vikingboat_hemp_rope", BaseColor: ropeCol, Metallic: 0.0, Roughness: 0.90},
	}
}

// ---------------------------------------------------------------------------
// Clinker-Built Overlapping Hull, Keel, Ribs & Gunwales
// ---------------------------------------------------------------------------

func mvkbtBuildHull(s *mvkbtSlots, hp mvkbtHullProfile) {
	uSegs := 28
	halfL := hp.depth * 0.5
	plankThick := math.Max(0.045, hp.width*0.015)
	lapStep := math.Max(0.026, hp.width*0.009)

	// Overlapping clinker strakes on port (-1) and starboard (+1).
	for side := -1.0; side <= 1.0; side += 2.0 {
		for k := 0; k < hp.strakes; k++ {
			t0 := float64(k) / float64(hp.strakes)
			t1 := float64(k+1) / float64(hp.strakes)
			// Slight vertical overlap between adjacent strakes.
			if k > 0 {
				t0 -= 0.018
			}
			// Outer clinker lap step: lower edge of upper strake steps outward over upper edge of lower strake.
			lapOut := lapStep * (0.35 + 0.65*float64(k)/float64(hp.strakes))

			outerBot := make([][3]float64, uSegs+1)
			outerTop := make([][3]float64, uSegs+1)
			innerBot := make([][3]float64, uSegs+1)
			innerTop := make([][3]float64, uSegs+1)

			for i := 0; i <= uSegs; i++ {
				u := -1.0 + 2.0*float64(i)/float64(uSegs)
				z := u * halfL
				endTaper := math.Max(0.15, 1.0-u*u)

				x0, y0 := hp.sectionPoint(u, t0)
				x1, y1 := hp.sectionPoint(u, t1)

				// Outward normal approximation in XY cross-section for plank thickness.
				dx := x1 - x0
				dy := y1 - y0
				segLen := math.Hypot(dx, dy)
				nx, ny := 1.0, 0.0
				if segLen > 1e-6 {
					nx = dy / segLen
					ny = -dx / segLen
				}

				lap := lapOut * endTaper
				// Bottom edge steps outward (clinker lap), top edge tucks in slightly.
				ox0 := side * (x0 + lap)
				oy0 := y0
				ox1 := side * (x1 + lap*0.25)
				oy1 := y1

				ix0 := ox0 - side*nx*plankThick
				iy0 := oy0 - ny*plankThick
				ix1 := ox1 - side*nx*plankThick
				iy1 := oy1 - ny*plankThick

				outerBot[i] = [3]float64{ox0, oy0, z}
				outerTop[i] = [3]float64{ox1, oy1, z}
				innerBot[i] = [3]float64{ix0, iy0, z}
				innerTop[i] = [3]float64{ix1, iy1, z}
			}

			// Emit closed-section strake ribbon with outward normals.
			for i := 0; i < uSegs; i++ {
				u0 := float64(i) / float64(uSegs)
				u1 := float64(i+1) / float64(uSegs)
				if side > 0 {
					// Starboard (+X) outer face.
					s.hullOak.addQuadFlat(outerBot[i], outerTop[i], outerTop[i+1], outerBot[i+1], u1, u0)
					// Inner face.
					s.hullOak.addQuadFlat(innerBot[i+1], innerTop[i+1], innerTop[i], innerBot[i], u1, u0)
					// Bottom lap ledge (facing outward-down).
					s.hullOak.addQuadFlat(innerBot[i], innerBot[i+1], outerBot[i+1], outerBot[i], u0, u1)
					// Top edge.
					s.hullOak.addQuadFlat(outerTop[i], outerTop[i+1], innerTop[i+1], innerTop[i], u0, u1)
				} else {
					// Port (-X) outer face (reversed winding for -X outward normal).
					s.hullOak.addQuadFlat(outerBot[i+1], outerTop[i+1], outerTop[i], outerBot[i], u1, u0)
					// Inner face.
					s.hullOak.addQuadFlat(innerBot[i], innerTop[i], innerTop[i+1], innerBot[i+1], u1, u0)
					// Bottom lap ledge.
					s.hullOak.addQuadFlat(outerBot[i], outerBot[i+1], innerBot[i+1], innerBot[i], u0, u1)
					// Top edge.
					s.hullOak.addQuadFlat(innerTop[i], outerTop[i], outerTop[i+1], innerTop[i+1], u1, u0)
				}
			}
		}

		// Moulded gunwale rub-rail cap along the top sheer line.
		gunwalePts := make([][3]float64, uSegs+1)
		trimPts := make([][3]float64, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			u := -1.0 + 2.0*float64(i)/float64(uSegs)
			x, y := hp.sectionPoint(u, 1.0)
			gunwalePts[i] = [3]float64{side * (x + lapStep*0.3), y + 0.03, u * halfL}
			trimPts[i] = [3]float64{side * (x + lapStep*0.9), y - 0.02, u * halfL}
		}
		s.hullOak.addTubePath(gunwalePts, math.Max(0.055, hp.width*0.017), 8, true)
		s.carvedTrim.addTubePath(trimPts, math.Max(0.024, hp.width*0.008), 6, true)
	}

	// Heavy oak keel beam along bottom centerline.
	keelPts := make([][3]float64, uSegs+1)
	for i := 0; i <= uSegs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(uSegs)
		keelPts[i] = [3]float64{0, hp.keelY(u) + 0.04, u * halfL}
	}
	s.hullOak.addTubePath(keelPts, math.Max(0.085, hp.width*0.028), 8, true)

	// Interior structural hull ribs (curved oak frames).
	numRibs := int(math.Round(hp.depth / 1.25))
	if numRibs < 7 {
		numRibs = 7
	}
	if numRibs > 17 {
		numRibs = 17
	}
	ribSegs := 10
	ribR := math.Max(0.038, hp.width*0.012)
	for r := 0; r < numRibs; r++ {
		u := -0.78 + 1.56*float64(r)/float64(numRibs-1)
		z := u * halfL
		pts := make([][3]float64, 0, ribSegs*2+1)
		for j := ribSegs; j >= 1; j-- {
			t := float64(j) / float64(ribSegs)
			x, y := hp.sectionPoint(u, t)
			pts = append(pts, [3]float64{-(x - plankThick*1.1), y + 0.02, z})
		}
		pts = append(pts, [3]float64{0, hp.keelY(u) + 0.07, z})
		for j := 1; j <= ribSegs; j++ {
			t := float64(j) / float64(ribSegs)
			x, y := hp.sectionPoint(u, t)
			pts = append(pts, [3]float64{x - plankThick*1.1, y + 0.02, z})
		}
		s.hullOak.addTubePath(pts, ribR, 6, true)
	}

	// Wrought-iron clinker strake rivet bands near bow and stern.
	for _, u := range []float64{-0.82, -0.62, 0.62, 0.82} {
		x, y := hp.sectionPoint(u, 0.88)
		for _, side := range []float64{-1, 1} {
			s.iron.addBox([3]float64{side * (x + lapStep*0.5), y, u * halfL}, [3]float64{0.025, 0.14, 0.045}, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// Deck Planks, Thwarts, Mast-Fish & Knarr Cargo Hold
// ---------------------------------------------------------------------------

func mvkbtBuildDeckAndThwarts(s *mvkbtSlots, hp mvkbtHullProfile, openHold bool) {
	halfL := hp.depth * 0.5
	deckT := 0.44 // vertical fraction for main deck floorboards
	if openHold {
		deckT = 0.28 // deeper recessed cargo hold floor in knarr
	}

	// Longitudinal weathered pine deck planks.
	uSteps := 22
	plankCount := 7
	for i := 0; i < uSteps; i++ {
		u0 := -0.84 + 1.68*float64(i)/float64(uSteps)
		u1 := -0.84 + 1.68*float64(i+1)/float64(uSteps)
		uMid := 0.5 * (u0 + u1)
		zMid := uMid * halfL
		segL := (u1 - u0) * halfL * 0.98

		// For knarr, raised fore/aft decks outside |u| > 0.40, recessed hold floor inside.
		tLevel := deckT
		if openHold && math.Abs(uMid) > 0.40 {
			tLevel = 0.62
		}
		xEdge, yDeck := hp.sectionPoint(uMid, tLevel)
		usableW := math.Max(0.20, (xEdge-0.08)*2.0)
		pW := usableW / float64(plankCount)
		for p := 0; p < plankCount; p++ {
			px := -usableW*0.5 + (float64(p)+0.5)*pW
			s.deckPine.addBox([3]float64{px, yDeck, zMid}, [3]float64{pW * 0.93, 0.045, segL}, 0)
		}
	}

	// Heavy oak mast-fish (kjerringa) stepped at midships to hold the mast.
	_, yMastDeck := hp.sectionPoint(0.04, deckT)
	if openHold {
		_, yMastDeck = hp.sectionPoint(0.04, 0.28)
	}
	fishL := math.Min(hp.depth*0.18, 2.4)
	fishW := math.Min(hp.width*0.24, 0.72)
	s.hullOak.addBox([3]float64{0, yMastDeck + 0.14, hp.depth * 0.02}, [3]float64{fishW, 0.24, fishL}, 0)
	s.hullOak.addBox([3]float64{0, yMastDeck + 0.28, hp.depth * 0.02}, [3]float64{fishW * 0.72, 0.12, fishL * 0.62}, 0)

	// Rowing thwarts (cross-benches) & cargo hold bulkheads.
	if openHold {
		// Fore & aft bulkheads framing the open amidships cargo hold.
		for _, u := range []float64{-0.40, 0.40} {
			xB, yTop := hp.sectionPoint(u, 0.64)
			_, yBot := hp.sectionPoint(u, 0.28)
			bh := math.Max(0.25, yTop-yBot)
			s.hullOak.addBox([3]float64{0, yBot + bh*0.5, u * halfL}, [3]float64{xB * 1.85, bh, 0.11}, 0)
			s.carvedTrim.addBox([3]float64{0, yTop + 0.03, u * halfL}, [3]float64{xB * 1.88, 0.05, 0.14}, 0)
		}
		// Rowing thwarts on fore and aft decks only.
		for _, u := range []float64{-0.68, -0.54, 0.54, 0.68} {
			xT, yT := hp.sectionPoint(u, 0.78)
			s.deckPine.addBox([3]float64{0, yT, u * halfL}, [3]float64{xT * 1.84, 0.06, 0.28}, 0)
		}
	} else {
		// Full row of rowing benches (thwarts) along the longship.
		thwartCount := hp.oarPairs
		if thwartCount < 5 {
			thwartCount = 5
		}
		for i := 0; i < thwartCount; i++ {
			u := -0.66 + 1.32*float64(i)/float64(thwartCount-1)
			if math.Abs(u-0.02) < 0.08 {
				continue // leave space around mast partner
			}
			xT, yT := hp.sectionPoint(u, 0.72)
			s.deckPine.addBox([3]float64{0, yT, u * halfL}, [3]float64{xT * 1.86, 0.055, 0.26}, 0)
		}
	}
}

func mvkbtBuildKnarrCargoHold(s *mvkbtSlots, hp mvkbtHullProfile, rng *rand.Rand) {
	halfL := hp.depth * 0.5
	_, floorY := hp.sectionPoint(0, 0.30)

	// Wooden cargo barrels with wrought-iron hoops stacked in the aft half of the hold.
	barrelSpecs := [][3]float64{
		{-hp.width * 0.18, floorY + 0.02, -halfL * 0.24},
		{hp.width * 0.18, floorY + 0.02, -halfL * 0.24},
		{0, floorY + 0.02, -halfL * 0.22},
		{-hp.width * 0.14, floorY + 0.02, -halfL * 0.09},
		{hp.width * 0.17, floorY + 0.02, -halfL * 0.10},
	}
	for _, bp := range barrelSpecs {
		r := 0.26 + rng.Float64()*0.04
		h := 0.72 + rng.Float64()*0.10
		jx := (rng.Float64() - 0.5) * 0.06
		jz := (rng.Float64() - 0.5) * 0.06
		c := [3]float64{bp[0] + jx, bp[1], bp[2] + jz}
		mvkbtAddBarrel(s, c, r, h)
	}

	// Lashed timber cargo crates in the forward half of the hold.
	crateSpecs := []struct {
		pos  [3]float64
		size [3]float64
		rot  float64
	}{
		{[3]float64{-hp.width * 0.17, floorY + 0.34, halfL * 0.20}, [3]float64{0.82, 0.64, 0.92}, 0.06},
		{[3]float64{hp.width * 0.16, floorY + 0.30, halfL * 0.22}, [3]float64{0.76, 0.56, 0.84}, -0.08},
		{[3]float64{-0.04, floorY + 0.86, halfL * 0.21}, [3]float64{0.68, 0.44, 0.66}, 0.14},
	}
	for _, cr := range crateSpecs {
		rot := cr.rot + (rng.Float64()-0.5)*0.08
		s.deckPine.addBox(cr.pos, cr.size, rot)
		// Corner wooden battens.
		s.hullOak.addBox([3]float64{cr.pos[0], cr.pos[1] + cr.size[1]*0.5 + 0.015, cr.pos[2]}, [3]float64{cr.size[0] * 1.02, 0.03, 0.10}, rot)
		// Crossed hemp cargo lashing ropes.
		s.rope.addBox(cr.pos, [3]float64{cr.size[0] + 0.04, cr.size[1] + 0.04, 0.045}, rot)
		s.rope.addBox(cr.pos, [3]float64{0.045, cr.size[1] + 0.04, cr.size[2] + 0.04}, rot)
	}
}

func mvkbtAddBarrel(s *mvkbtSlots, base [3]float64, radius, height float64) {
	prof := [][2]float64{
		{0.001, 0.00},
		{radius * 0.84, 0.01},
		{radius * 0.96, height * 0.25},
		{radius * 1.00, height * 0.50},
		{radius * 0.96, height * 0.75},
		{radius * 0.84, height - 0.01},
		{0.001, height},
	}
	s.deckPine.addLathe(prof, 12, base)
	// Four wrought-iron barrel hoops.
	for _, f := range []float64{0.14, 0.34, 0.66, 0.86} {
		bulge := 0.84 + 0.16*math.Sin(f*math.Pi)
		s.iron.addTorus([3]float64{base[0], base[1] + height*f, base[2]}, radius*bulge+0.006, 0.013, 0, 0, 0, 14, 6)
	}
}

// ---------------------------------------------------------------------------
// Carved Dragon Figurehead Prow & Curled Tail (Drakkar), Knarr Posts, Karve Scrolls
// ---------------------------------------------------------------------------

func mvkbtBuildDragonProwAndTail(s *mvkbtSlots, hp mvkbtHullProfile) {
	halfL := hp.depth * 0.5
	bowY := hp.sheerY(1.0)
	keelBowY := hp.keelY(1.0)
	scale := math.Max(0.75, hp.height/1.45)

	// Sweeping S-curved stempost rising into the arched dragon neck (+Z).
	neckPts := [][3]float64{
		{0, keelBowY + 0.05, halfL - 0.18},
		{0, (keelBowY + bowY) * 0.55, halfL + 0.22*scale},
		{0, bowY + 0.35*scale, halfL + 0.58*scale},
		{0, bowY + 1.05*scale, halfL + 0.82*scale},
		{0, bowY + 1.78*scale, halfL + 0.76*scale},
		{0, bowY + 2.28*scale, halfL + 0.56*scale},
		{0, bowY + 2.52*scale, halfL + 0.88*scale},
	}
	neckRadii := []float64{
		0.14 * scale,
		0.15 * scale,
		0.14 * scale,
		0.13 * scale,
		0.12 * scale,
		0.11 * scale,
		0.10 * scale,
	}
	s.hullOak.addTaperedTubePath(neckPts, neckRadii, 10, true)

	// Carved dorsal crest/fin plates along the back of the dragon neck.
	for i := 2; i <= 5; i++ {
		p := neckPts[i]
		s.carvedTrim.addTiltedBox(
			[3]float64{0, p[1] + 0.06*scale, p[2] - 0.14*scale},
			[3]float64{0.05 * scale, 0.24 * scale, 0.18 * scale},
			0.35, 0, 0,
		)
	}

	// Sculpted dragon head at top of neck facing forward (+Z).
	headC := [3]float64{0, bowY + 2.55*scale, halfL + 1.06*scale}
	// Cranium & upper snout.
	s.hullOak.addTiltedBox(headC, [3]float64{0.28 * scale, 0.26 * scale, 0.42 * scale}, -0.10, 0, 0)
	s.hullOak.addTiltedBox(
		[3]float64{0, headC[1] + 0.03*scale, headC[2] + 0.34*scale},
		[3]float64{0.20 * scale, 0.14 * scale, 0.42 * scale},
		-0.06, 0, 0,
	)
	// Flared dragon nostrils & curled nose tip.
	s.carvedTrim.addBox(
		[3]float64{0, headC[1] + 0.10*scale, headC[2] + 0.54*scale},
		[3]float64{0.18 * scale, 0.12 * scale, 0.10 * scale},
		0,
	)
	// Open roaring lower jaw.
	s.hullOak.addTiltedBox(
		[3]float64{0, headC[1] - 0.16*scale, headC[2] + 0.26*scale},
		[3]float64{0.16 * scale, 0.09 * scale, 0.38 * scale},
		0.32, 0, 0,
	)
	// Carved fangs & projecting dragon tongue.
	for _, side := range []float64{-1, 1} {
		s.carvedTrim.addCylinder(
			[3]float64{side * 0.07 * scale, headC[1] - 0.02*scale, headC[2] + 0.44*scale},
			[3]float64{side * 0.06 * scale, headC[1] - 0.13*scale, headC[2] + 0.46*scale},
			0.022*scale, 0.004*scale, 6, true, true,
		)
		// Swept-back gilded dragon horns & brow ridges.
		hornBase := [3]float64{side * 0.12 * scale, headC[1] + 0.10*scale, headC[2] - 0.05*scale}
		hornMid := [3]float64{side * 0.22 * scale, headC[1] + 0.30*scale, headC[2] - 0.26*scale}
		hornTip := [3]float64{side * 0.26 * scale, headC[1] + 0.48*scale, headC[2] - 0.44*scale}
		s.carvedTrim.addTaperedTubePath([][3]float64{hornBase, hornMid, hornTip}, []float64{0.042 * scale, 0.028 * scale, 0.008 * scale}, 6, true)
		// Glowing/gilded sculpted eyes.
		s.carvedTrim.addSphere([3]float64{side * 0.145 * scale, headC[1] + 0.06*scale, headC[2] + 0.10*scale}, 0.042*scale, 8, 6)
	}
	// Curled crimson dragon tongue.
	s.sailRed.addTiltedBox(
		[3]float64{0, headC[1] - 0.08*scale, headC[2] + 0.36*scale},
		[3]float64{0.05 * scale, 0.03 * scale, 0.28 * scale},
		0.14, 0, 0,
	)

	// Soaring curled dragon tail sternpost (-Z).
	tailPts := [][3]float64{
		{0, keelBowY + 0.05, -halfL + 0.18},
		{0, (keelBowY + bowY) * 0.55, -halfL - 0.20*scale},
		{0, bowY + 0.42*scale, -halfL - 0.55*scale},
		{0, bowY + 1.15*scale, -halfL - 0.72*scale},
		{0, bowY + 1.85*scale, -halfL - 0.54*scale},
		{0, bowY + 2.22*scale, -halfL - 0.18*scale},
		{0, bowY + 2.12*scale, -halfL + 0.14*scale},
		{0, bowY + 1.82*scale, -halfL + 0.12*scale},
		{0, bowY + 1.72*scale, -halfL - 0.12*scale},
	}
	tailRadii := []float64{
		0.13 * scale,
		0.13 * scale,
		0.12 * scale,
		0.105 * scale,
		0.090 * scale,
		0.075 * scale,
		0.062 * scale,
		0.048 * scale,
		0.036 * scale,
	}
	s.hullOak.addTaperedTubePath(tailPts, tailRadii, 9, true)
	// Gilded finial spiral boss at tail center.
	s.carvedTrim.addSphere(tailPts[len(tailPts)-1], 0.065*scale, 8, 6)
}

func mvkbtBuildKnarrPosts(s *mvkbtSlots, hp mvkbtHullProfile) {
	halfL := hp.depth * 0.5
	sheerEndY := hp.sheerY(1.0)
	keelEndY := hp.keelY(1.0)
	scale := math.Max(0.80, hp.height/2.05)

	// Heavy curving cargo-vessel stempost (+Z) and sternpost (-Z) with carved Norse finials.
	for _, dir := range []float64{-1.0, 1.0} {
		pts := [][3]float64{
			{0, keelEndY + 0.05, dir * (halfL - 0.18)},
			{0, (keelEndY + sheerEndY) * 0.55, dir * (halfL + 0.22*scale)},
			{0, sheerEndY + 0.35*scale, dir * (halfL + 0.52*scale)},
			{0, sheerEndY + 1.05*scale, dir * (halfL + 0.68*scale)},
			{0, sheerEndY + 1.55*scale, dir * (halfL + 0.52*scale)},
		}
		radii := []float64{0.16 * scale, 0.16 * scale, 0.14 * scale, 0.12 * scale, 0.10 * scale}
		s.hullOak.addTaperedTubePath(pts, radii, 9, true)

		// Stepped carved finial cap and bronze collar.
		tip := pts[len(pts)-1]
		s.carvedTrim.addTorus([3]float64{0, tip[1] - 0.14*scale, tip[2]}, 0.11*scale, 0.025*scale, 0.2*dir, 0, 0, 12, 6)
		s.carvedTrim.addSphere([3]float64{0, tip[1] + 0.08*scale, tip[2]}, 0.11*scale, 10, 8)
		// Heavy timber mooring bitt inside bow/stern.
		s.hullOak.addBox([3]float64{0, sheerEndY - 0.15, dir * (halfL - 0.65)}, [3]float64{0.42, 0.28, 0.14}, 0)
	}
}

func mvkbtBuildKarveSerpentPosts(s *mvkbtSlots, hp mvkbtHullProfile) {
	halfL := hp.depth * 0.5
	sheerEndY := hp.sheerY(1.0)
	keelEndY := hp.keelY(1.0)
	scale := math.Max(0.75, hp.height/1.25)

	// Graceful twin scrolled serpent spirals at bow (+Z) and stern (-Z).
	for _, dir := range []float64{-1.0, 1.0} {
		pts := [][3]float64{
			{0, keelEndY + 0.04, dir * (halfL - 0.16)},
			{0, (keelEndY + sheerEndY) * 0.54, dir * (halfL + 0.18*scale)},
			{0, sheerEndY + 0.35*scale, dir * (halfL + 0.46*scale)},
			{0, sheerEndY + 1.02*scale, dir * (halfL + 0.60*scale)},
			{0, sheerEndY + 1.56*scale, dir * (halfL + 0.42*scale)},
			{0, sheerEndY + 1.76*scale, dir * (halfL + 0.12*scale)},
			{0, sheerEndY + 1.60*scale, dir * (halfL - 0.10*scale)},
			{0, sheerEndY + 1.38*scale, dir * (halfL - 0.04*scale)},
			{0, sheerEndY + 1.36*scale, dir * (halfL + 0.14*scale)},
		}
		radii := []float64{
			0.115 * scale, 0.115 * scale, 0.105 * scale, 0.095 * scale,
			0.082 * scale, 0.068 * scale, 0.056 * scale, 0.044 * scale, 0.032 * scale,
		}
		s.hullOak.addTaperedTubePath(pts, radii, 9, true)
		s.carvedTrim.addSphere(pts[len(pts)-1], 0.058*scale, 8, 6)
	}

	// Ornate Viking bronze weather-vane (vedrviti) mounted on the bow stempost.
	vaneBase := [3]float64{0, sheerEndY + 1.58*scale, halfL + 0.58*scale}
	s.carvedTrim.addCylinder(vaneBase, [3]float64{0, vaneBase[1] + 0.52*scale, vaneBase[2]}, 0.018*scale, 0.014*scale, 8, true, true)
	// Triangular curved bronze vane plate with decorative tail finial.
	s.carvedTrim.addBox([3]float64{0, vaneBase[1] + 0.32*scale, vaneBase[2] + 0.22*scale}, [3]float64{0.022 * scale, 0.30 * scale, 0.44 * scale}, 0)
	s.carvedTrim.addSphere([3]float64{0, vaneBase[1] + 0.54*scale, vaneBase[2]}, 0.042*scale, 8, 6)
}

// ---------------------------------------------------------------------------
// Mast, Yardarm, Striped Square Sail & Hemp Rigging
// ---------------------------------------------------------------------------

func mvkbtBuildMastAndSail(s *mvkbtSlots, hp mvkbtHullProfile, style string, hoistSail bool, rng *rand.Rand) {
	halfL := hp.depth * 0.5
	mastZ := hp.depth * 0.02
	mastBaseY := hp.keelY(0.04) + 0.18
	mastTopY := hp.sheerY(0) + hp.mastHeight
	mastR0 := math.Max(0.11, hp.width*0.036)
	mastR1 := mastR0 * 0.56

	// Main pine mast.
	s.deckPine.addCylinder([3]float64{0, mastBaseY, mastZ}, [3]float64{0, mastTopY, mastZ}, mastR0, mastR1, 12, true, true)

	// Wrought-iron mast reinforcement bands & gilded masthead finial.
	for _, f := range []float64{0.18, 0.45, 0.72, 0.90} {
		my := mastBaseY + (mastTopY-mastBaseY)*f
		mr := mastR0 + (mastR1-mastR0)*f
		s.iron.addTorus([3]float64{0, my, mastZ}, mr+0.008, 0.016, 0, 0, 0, 14, 6)
	}
	s.carvedTrim.addCylinder([3]float64{0, mastTopY, mastZ}, [3]float64{0, mastTopY + 0.28, mastZ}, mastR1*0.75, 0.012, 8, true, true)
	s.carvedTrim.addSphere([3]float64{0, mastTopY + 0.08, mastZ}, mastR1*1.15, 10, 8)
	if style == "karve" {
		// Additional masthead bronze vane pennant.
		s.carvedTrim.addBox([3]float64{0, mastTopY + 0.16, mastZ - 0.22}, [3]float64{0.02, 0.18, 0.40}, 0)
	}

	yardW := hp.yardWidth
	yardR0 := mastR0 * 0.62
	yardR1 := mastR0 * 0.36

	var yardY float64
	if hoistSail {
		yardY = mastTopY - hp.mastHeight*0.14
	} else {
		// Lowered yardarm when sail is furled.
		yardY = hp.sheerY(0) + hp.mastHeight*0.32
	}
	yardZ := mastZ + mastR0 + yardR0 + 0.04

	// Horizontal tapered yardarm (left and right halves from center).
	s.deckPine.addCylinder([3]float64{0, yardY, yardZ}, [3]float64{-yardW * 0.5, yardY, yardZ}, yardR0, yardR1, 10, true, true)
	s.deckPine.addCylinder([3]float64{0, yardY, yardZ}, [3]float64{yardW * 0.5, yardY, yardZ}, yardR0, yardR1, 10, true, true)
	// Iron parrel collar binding yardarm to mast.
	s.iron.addTorus([3]float64{0, yardY, mastZ + mastR0*0.5}, mastR0+0.055, 0.022, 0, 0, 0, 14, 6)

	sailH := (yardY - hp.sheerY(0)) * 0.80
	sailBottomY := yardY - sailH

	if hoistSail {
		// Billowing alternating red-and-cream vertical wool stripes.
		numStripes := 9
		stripeW := (yardW * 0.90) / float64(numStripes)
		uCols := 4 // subdivisions per stripe width
		vRows := 14
		billowDepth := math.Min(hp.depth*0.13, yardW*0.26)
		clothThick := 0.022
		ripplePhase := rng.Float64() * 2.0 * math.Pi

		for st := 0; st < numStripes; st++ {
			target := &s.sailRed
			if st%2 == 1 {
				target = &s.sailCream
			}
			xStart := -yardW*0.45 + float64(st)*stripeW

			grid := make([][][3]float64, vRows+1)
			for j := 0; j <= vRows; j++ {
				vf := float64(j) / float64(vRows) // 0 = top (yard), 1 = bottom (foot)
				grid[j] = make([][3]float64, uCols+1)
				for i := 0; i <= uCols; i++ {
					uf := float64(i) / float64(uCols)
					x := xStart + uf*stripeW
					// Global horizontal fraction in [-1, 1] across entire sail.
					gx := x / (yardW * 0.45)
					// Slight upward arch along bottom foot of sail.
					footArch := 0.14 * sailH * (1.0 - gx*gx) * vf * vf
					y := yardY - vf*sailH + footArch
					// Billowing forward (+Z) in the wind with subtle deterministic ripple.
					belly := math.Sin(vf*math.Pi) * math.Max(0, 1.0-0.78*gx*gx)
					ripple := 0.035 * math.Sin(gx*5.0+vf*4.0+ripplePhase) * math.Sin(vf*math.Pi)
					z := yardZ + belly*billowDepth + ripple
					grid[j][i] = [3]float64{x, y, z}
				}
			}
			target.addThickSurface(grid, clothThick)
		}

		// Lower sail sheets (ropes from bottom corners of sail back to aft gunwales).
		for _, side := range []float64{-1.0, 1.0} {
			clew := [3]float64{side * yardW * 0.45, sailBottomY, yardZ + billowDepth*0.12}
			gx, gy := hp.sectionPoint(-0.42, 1.0)
			aftTie := [3]float64{side * gx, gy + 0.05, -halfL * 0.42}
			s.rope.addCylinder(clew, aftTie, 0.016, 0.016, 6, true, true)
		}
	} else {
		// Furled striped wool sail bundled along the yardarm with hemp lashings.
		numStripes := 9
		stripeW := (yardW * 0.88) / float64(numStripes)
		for st := 0; st < numStripes; st++ {
			target := &s.sailRed
			if st%2 == 1 {
				target = &s.sailCream
			}
			x0 := -yardW*0.44 + float64(st)*stripeW
			x1 := x0 + stripeW
			// Slightly thicker in the middle of the bundle.
			tMid := 1.0 - math.Pow((float64(st)+0.5)/float64(numStripes)*2.0-1.0, 2.0)
			r := 0.11 + 0.045*tMid
			target.addCylinder([3]float64{x0, yardY - yardR0 - r*0.55, yardZ}, [3]float64{x1, yardY - yardR0 - r*0.55, yardZ}, r, r, 10, true, true)
			// Hemp lashing strap between bundles.
			s.rope.addTorus([3]float64{x0, yardY - yardR0*0.5, yardZ}, r+0.025, 0.014, 0, 0, math.Pi*0.5, 10, 6)
		}
	}

	// Standing & running hemp rigging: forestay, backstay, shrouds, yard lifts & braces.
	mastRigY := mastTopY - 0.18
	ropeR := 0.016

	// Forestay to bow stempost, backstay to sternpost.
	s.rope.addCylinder([3]float64{0, mastRigY, mastZ}, [3]float64{0, hp.sheerY(0.95) + 0.18, halfL * 0.95}, ropeR, ropeR, 6, true, true)
	s.rope.addCylinder([3]float64{0, mastRigY, mastZ}, [3]float64{0, hp.sheerY(-0.95) + 0.18, -halfL * 0.95}, ropeR, ropeR, 6, true, true)

	// Port & starboard shrouds (3 per side) anchored to gunwale chains.
	shroudUs := []float64{-0.14, 0.02, 0.18}
	for _, side := range []float64{-1.0, 1.0} {
		for _, su := range shroudUs {
			gx, gy := hp.sectionPoint(su, 1.0)
			s.rope.addCylinder(
				[3]float64{side * mastR1 * 0.8, mastRigY, mastZ},
				[3]float64{side * gx, gy + 0.03, su * halfL},
				ropeR, ropeR, 6, true, true,
			)
		}
		// Yardarm lifts (mast top to yardarm tips) and aft braces.
		yardTip := [3]float64{side * yardW * 0.48, yardY, yardZ}
		s.rope.addCylinder([3]float64{0, mastRigY, mastZ}, yardTip, ropeR*0.85, ropeR*0.85, 6, true, true)
		bx, by := hp.sectionPoint(-0.58, 1.0)
		s.rope.addCylinder(yardTip, [3]float64{side * bx, by + 0.04, -halfL * 0.58}, ropeR*0.85, ropeR*0.85, 6, true, true)
	}
}

// ---------------------------------------------------------------------------
// Overlapping Gunwale Round Viking Shields
// ---------------------------------------------------------------------------

func mvkbtBuildShields(s *mvkbtSlots, hp mvkbtHullProfile, perSide int, rng *rand.Rand) {
	halfL := hp.depth * 0.5
	// Span the middle 66% of the hull length along both gunwales.
	uSpan := 0.66
	availLen := hp.depth * uSpan
	// Overlap slightly when many shields are mounted, cap radius to look realistic.
	shieldR := math.Min(0.44, math.Max(0.28, (availLen/float64(perSide))*0.56))
	thick := 0.032

	palette := []*mvkbtBuilder{&s.sailRed, &s.sailCream, &s.shieldBlue, &s.shieldGold}

	for side := -1.0; side <= 1.0; side += 2.0 {
		for i := 0; i < perSide; i++ {
			var u float64
			if perSide == 1 {
				u = 0
			} else {
				u = -uSpan*0.5 + uSpan*float64(i)/float64(perSide-1)
			}
			gx, gy := hp.sectionPoint(u, 1.0)
			// Tangent yaw along gunwale curve so each shield hugs the hull smoothly.
			du := 0.02
			gx0, _ := hp.sectionPoint(u-du, 1.0)
			gx1, _ := hp.sectionPoint(u+du, 1.0)
			dz := 2.0 * du * halfL
			dx := side * (gx1 - gx0)
			hullYaw := math.Atan2(dx, dz)

			// Stagger alternating shields slightly outward so overlapping rims do not z-fight.
			stagger := 0.024 * float64(i%2)
			center := [3]float64{
				side * (gx + 0.095 + stagger),
				gy + 0.02,
				u * halfL,
			}

			// Pick two contrasting historic Norse colors for the shield quadrants.
			cA := palette[(i+rng.Intn(len(palette)))%len(palette)]
			cB := palette[(i+1+rng.Intn(len(palette)-1))%len(palette)]
			if cB == cA {
				cB = palette[(i+2)%len(palette)]
			}

			mvkbtAddVikingShield(s, cA, cB, center, shieldR, thick, side, hullYaw)
		}
	}
}

func mvkbtAddVikingShield(s *mvkbtSlots, colA, colB *mvkbtBuilder, center [3]float64, radius, thick, side, hullYaw float64) {
	// Shield local frame: normal points outward along +X (starboard) or -X (port),
	// slightly canted upward to match hull flare.
	nOut := mvkbtRotXYZ([3]float64{side, 0.14, 0}, 0, hullYaw, 0)
	nOut = mvkbtNorm3(nOut)
	up := [3]float64{0, 1, 0}
	tFwd := mvkbtNorm3(mvkbtCross3(up, nOut))
	tUp := mvkbtCross3(nOut, tFwd)

	wedges := 16
	halfT := thick * 0.5
	frontC := mvkbtAdd3(center, mvkbtScale3(nOut, halfT))
	backC := mvkbtAdd3(center, mvkbtScale3(nOut, -halfT))

	// 4 alternating heraldic quadrants (4 wedges per quadrant) on front & back faces.
	for i := 0; i < wedges; i++ {
		target := colA
		if (i/4)%2 == 1 {
			target = colB
		}
		a0 := float64(i) * 2.0 * math.Pi / float64(wedges)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(wedges)

		dir0 := mvkbtAdd3(mvkbtScale3(tFwd, math.Cos(a0)), mvkbtScale3(tUp, math.Sin(a0)))
		dir1 := mvkbtAdd3(mvkbtScale3(tFwd, math.Cos(a1)), mvkbtScale3(tUp, math.Sin(a1)))

		f0 := mvkbtAdd3(frontC, mvkbtScale3(dir0, radius))
		f1 := mvkbtAdd3(frontC, mvkbtScale3(dir1, radius))
		b0 := mvkbtAdd3(backC, mvkbtScale3(dir0, radius))
		b1 := mvkbtAdd3(backC, mvkbtScale3(dir1, radius))

		// Front wedge triangle (outward normal nOut).
		vfC := target.addVert(frontC, nOut, 0.5, 0.5)
		vf0 := target.addVert(f0, nOut, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		vf1 := target.addVert(f1, nOut, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		target.addTri(vfC, vf0, vf1)

		// Back wedge triangle (inward normal -nOut).
		nIn := mvkbtScale3(nOut, -1)
		vbC := s.deckPine.addVert(backC, nIn, 0.5, 0.5)
		vb0 := s.deckPine.addVert(b0, nIn, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		vb1 := s.deckPine.addVert(b1, nIn, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		s.deckPine.addTri(vbC, vb1, vb0)

		// Outer wrought-iron rim band around circumference.
		s.iron.addQuadFlat(b0, b1, f1, f0, float64(i)/float64(wedges), float64(i+1)/float64(wedges))
	}

	// Domed wrought-iron center boss (skjoldbule) projecting outward.
	bossBase := mvkbtAdd3(frontC, mvkbtScale3(nOut, 0.005))
	bossTip := mvkbtAdd3(frontC, mvkbtScale3(nOut, radius*0.24))
	s.iron.addCylinder(bossBase, bossTip, radius*0.24, radius*0.10, 10, false, true)
	s.iron.addSphere(bossTip, radius*0.10, 8, 6)
}

// ---------------------------------------------------------------------------
// Rowing Oars, Starboard Steering Oar (Styri) & Wrought-Iron Anchor
// ---------------------------------------------------------------------------

func mvkbtBuildOars(s *mvkbtSlots, hp mvkbtHullProfile, style string, rng *rand.Rand) {
	halfL := hp.depth * 0.5
	oarLen := math.Max(3.4, hp.width*1.15)
	inboard := oarLen * 0.28
	outboard := oarLen * 0.72

	// Determine longitudinal oarport positions.
	var oarUs []float64
	if style == "knarr" {
		// Merchant knarr has oars fore and aft of the central cargo hold.
		oarUs = []float64{-0.68, -0.54, 0.54, 0.68}
	} else {
		n := hp.oarPairs
		oarUs = make([]float64, n)
		for i := 0; i < n; i++ {
			oarUs[i] = -0.62 + 1.24*float64(i)/float64(n-1)
		}
	}

	for _, u := range oarUs {
		gx, gy := hp.sectionPoint(u, 0.88)
		zPort := u * halfL
		for _, side := range []float64{-1.0, 1.0} {
			// Slight deterministic stroke variation per oar.
			sweep := -0.22 + (rng.Float64()-0.5)*0.05
			dip := -0.30 + (rng.Float64()-0.5)*0.04

			dir := mvkbtNorm3([3]float64{side, dip, sweep})
			port := [3]float64{side * gx, gy, zPort}
			grip := mvkbtAdd3(port, mvkbtScale3(dir, -inboard))
			bladeStart := mvkbtAdd3(port, mvkbtScale3(dir, outboard*0.76))
			bladeTip := mvkbtAdd3(port, mvkbtScale3(dir, outboard))

			// Tapered pine oar shaft.
			s.deckPine.addCylinder(grip, bladeStart, 0.036, 0.028, 8, true, true)
			// Iron oarport collar ring.
			s.iron.addCylinder(
				mvkbtAdd3(port, mvkbtScale3(dir, -0.06)),
				mvkbtAdd3(port, mvkbtScale3(dir, 0.06)),
				0.045, 0.045, 8, true, true,
			)
			// Flattened wooden oar blade.
			bladeMid := mvkbtScale3(mvkbtAdd3(bladeStart, bladeTip), 0.5)
			bladeLen := mvkbtLen3(mvkbtSub3(bladeTip, bladeStart))
			rotY := math.Atan2(-dir[2], side*dir[0])
			if side < 0 {
				rotY = -rotY
			}
			rotZ := side * math.Asin(math.Max(-0.95, math.Min(0.95, dir[1])))
			s.deckPine.addTiltedBox(bladeMid, [3]float64{bladeLen, 0.028, 0.16}, 0, rotY, rotZ)
		}
	}
}

func mvkbtBuildSteeringOar(s *mvkbtSlots, hp mvkbtHullProfile) {
	halfL := hp.depth * 0.5
	u := -0.68
	gx, gy := hp.sectionPoint(u, 0.85)
	mountZ := u * halfL

	// Wooden mounting boss (varta) on starboard aft quarter (+X).
	mount := [3]float64{gx + 0.10, gy - 0.06, mountZ}
	s.hullOak.addCylinder([3]float64{gx - 0.04, gy - 0.06, mountZ}, [3]float64{gx + 0.16, gy - 0.06, mountZ}, 0.10, 0.08, 10, true, true)
	s.rope.addTorus([3]float64{gx + 0.12, gy - 0.06, mountZ}, 0.105, 0.020, 0, 0, math.Pi*0.5, 10, 6)

	// Long steering oar loom angled downward and slightly aft, resting above keel y=0.
	topP := [3]float64{mount[0] + 0.08, gy + 0.42, mountZ + 0.22}
	botP := [3]float64{mount[0] + 0.14, hp.keelY(u) + 0.18, mountZ - 0.42}
	s.hullOak.addCylinder(topP, botP, 0.055, 0.045, 10, true, true)

	// Broad asymmetric rudder blade on lower half of steering oar.
	bladeMid := [3]float64{
		0.5*(mount[0]+botP[0]) + 0.02,
		0.45*mount[1] + 0.55*botP[1],
		0.45*mount[2] + 0.55*botP[2] - 0.14,
	}
	bladeH := math.Max(0.70, mount[1]-botP[1])
	s.hullOak.addTiltedBox(bladeMid, [3]float64{0.055, bladeH, 0.34}, -0.35, 0, 0)
	// Iron reinforcement strap on rudder blade.
	s.iron.addTiltedBox(bladeMid, [3]float64{0.065, 0.07, 0.35}, -0.35, 0, 0)

	// Inboard tiller handle perpendicular to steering oar loom.
	s.deckPine.addCylinder(topP, [3]float64{topP[0] - 0.85, topP[1] + 0.04, topP[2]}, 0.036, 0.028, 8, true, true)
}

func mvkbtBuildAnchor(s *mvkbtSlots, hp mvkbtHullProfile) {
	halfL := hp.depth * 0.5
	u := 0.72
	_, deckY := hp.sectionPoint(u, 0.56)
	ax := hp.halfBeam(u) * 0.28
	az := u * halfL
	ay := deckY + 0.09

	// Wrought-iron Viking anchor resting on the fore-deck.
	shankStart := [3]float64{ax, ay, az - 0.42}
	shankEnd := [3]float64{ax, ay, az + 0.42}
	s.iron.addCylinder(shankStart, shankEnd, 0.032, 0.026, 8, true, true)
	// Anchor ring at top of shank.
	s.iron.addTorus([3]float64{ax, ay, az + 0.50}, 0.09, 0.018, 0, 0, 0, 12, 6)
	// Wooden cross-stock near ring.
	s.hullOak.addBox([3]float64{ax, ay + 0.01, az + 0.32}, [3]float64{0.58, 0.07, 0.08}, 0)
	// Curved twin iron flukes at base of shank.
	flukePts := [][3]float64{
		{ax - 0.34, ay, az - 0.20},
		{ax - 0.22, ay, az - 0.38},
		{ax, ay, az - 0.44},
		{ax + 0.22, ay, az - 0.38},
		{ax + 0.34, ay, az - 0.20},
	}
	s.iron.addTaperedTubePath(flukePts, []float64{0.014, 0.030, 0.036, 0.030, 0.014}, 8, true)

	// Coiled hemp anchor rope beside the anchor.
	coilC := [3]float64{-ax, deckY + 0.05, az - 0.08}
	for k := 0; k < 3; k++ {
		s.rope.addTorus([3]float64{coilC[0], coilC[1] + float64(k)*0.042, coilC[2]}, 0.22-float64(k)*0.025, 0.024, 0, 0, 0, 16, 6)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mvkbtBuilder)
// ---------------------------------------------------------------------------

type mvkbtBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mvkbtBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mvkbtNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mvkbtBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mvkbtBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mvkbtBuilder) addQuadFlat(p0, p1, p2, p3 [3]float64, u0, u1 float64) {
	n := mvkbtFaceNormal(p0, p1, p2)
	v0 := b.addVert(p0, n, u0, 0)
	v1 := b.addVert(p1, n, u1, 0)
	v2 := b.addVert(p2, n, u1, 1)
	v3 := b.addVert(p3, n, u0, 1)
	b.addQuad(v0, v1, v2, v3)
}

func (b *mvkbtBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mvkbtBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func (b *mvkbtBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

func (b *mvkbtBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]faceSpec{
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mvkbtRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mvkbtRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mvkbtBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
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

func (b *mvkbtBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mvkbtSub3(p1, p0)
	length := mvkbtLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mvkbtScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mvkbtDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mvkbtNorm3(mvkbtCross3(ref, up))
	vAxis := mvkbtCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mvkbtAdd3(mvkbtScale3(uAxis, ca), mvkbtScale3(vAxis, sa))
		n := mvkbtNorm3(mvkbtAdd3(radDir, mvkbtScale3(up, slope)))
		q0 := mvkbtAdd3(p0, mvkbtScale3(radDir, r0))
		q1 := mvkbtAdd3(p1, mvkbtScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mvkbtScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mvkbtAdd3(mvkbtScale3(uAxis, ca), mvkbtScale3(vAxis, sa))
			b.addVert(mvkbtAdd3(p0, mvkbtScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mvkbtAdd3(mvkbtScale3(uAxis, ca), mvkbtScale3(vAxis, sa))
			b.addVert(mvkbtAdd3(p1, mvkbtScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mvkbtBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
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
			if mvkbtLen3(n) < 1e-7 {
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
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mvkbtBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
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
			rp := mvkbtRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mvkbtRotXYZ(ln, tiltX, tiltY, tiltZ)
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
			b.addQuad(a, c, d, e)
		}
	}
}

func (b *mvkbtBuilder) addTubePath(pts [][3]float64, radius float64, sides int, caps bool) {
	radii := make([]float64, len(pts))
	for i := range radii {
		radii[i] = radius
	}
	b.addTaperedTubePath(pts, radii, sides, caps)
}

func (b *mvkbtBuilder) addTaperedTubePath(pts [][3]float64, radii []float64, sides int, caps bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	if sides < 4 {
		sides = 4
	}

	// Compute tangents and parallel-transported frames along the polyline.
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		switch {
		case i == 0:
			d = mvkbtSub3(pts[1], pts[0])
		case i == n-1:
			d = mvkbtSub3(pts[n-1], pts[n-2])
		default:
			d = mvkbtSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = mvkbtNorm3(d)
	}

	uAxes := make([][3]float64, n)
	vAxes := make([][3]float64, n)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mvkbtDot3(tangents[0], ref)) > 0.90 {
		ref = [3]float64{0, 1, 0}
	}
	uAxes[0] = mvkbtNorm3(mvkbtCross3(ref, tangents[0]))
	vAxes[0] = mvkbtCross3(tangents[0], uAxes[0])
	for i := 1; i < n; i++ {
		// Project previous uAxis orthogonal to new tangent.
		proj := mvkbtSub3(uAxes[i-1], mvkbtScale3(tangents[i], mvkbtDot3(uAxes[i-1], tangents[i])))
		if mvkbtLen3(proj) < 1e-6 {
			alt := [3]float64{1, 0, 0}
			if math.Abs(mvkbtDot3(tangents[i], alt)) > 0.90 {
				alt = [3]float64{0, 1, 0}
			}
			proj = mvkbtCross3(alt, tangents[i])
		}
		uAxes[i] = mvkbtNorm3(proj)
		vAxes[i] = mvkbtCross3(tangents[i], uAxes[i])
	}

	base := uint32(len(b.pos))
	for j := 0; j < n; j++ {
		v := float64(j) / float64(n-1)
		r := radii[j]
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mvkbtAdd3(mvkbtScale3(uAxes[j], ca), mvkbtScale3(vAxes[j], sa))
			p := mvkbtAdd3(pts[j], mvkbtScale3(radDir, r))
			b.addVert(p, radDir, u, v)
		}
	}
	stride := uint32(sides + 1)
	for j := 0; j < n-1; j++ {
		for i := 0; i < sides; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			b.addQuad(a, c, d, e)
		}
	}

	if caps {
		// Start cap.
		if radii[0] > 1e-6 {
			n0 := mvkbtScale3(tangents[0], -1)
			cID := b.addVert(pts[0], n0, 0.5, 0.5)
			ringStart := uint32(len(b.pos))
			for i := 0; i <= sides; i++ {
				ang := float64(i) * 2.0 * math.Pi / float64(sides)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mvkbtAdd3(mvkbtScale3(uAxes[0], ca), mvkbtScale3(vAxes[0], sa))
				b.addVert(mvkbtAdd3(pts[0], mvkbtScale3(radDir, radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < sides; i++ {
				b.addTri(cID, ringStart+uint32(i+1), ringStart+uint32(i))
			}
		}
		// End cap.
		last := n - 1
		if radii[last] > 1e-6 {
			n1 := tangents[last]
			cID := b.addVert(pts[last], n1, 0.5, 0.5)
			ringStart := uint32(len(b.pos))
			for i := 0; i <= sides; i++ {
				ang := float64(i) * 2.0 * math.Pi / float64(sides)
				ca, sa := math.Cos(ang), math.Sin(ang)
				radDir := mvkbtAdd3(mvkbtScale3(uAxes[last], ca), mvkbtScale3(vAxes[last], sa))
				b.addVert(mvkbtAdd3(pts[last], mvkbtScale3(radDir, radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < sides; i++ {
				b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
			}
		}
	}
}

// addThickSurface extrudes a curved 2D vertex grid into a closed two-sided shell
// of thickness `thick`, suitable for billowing wool sail panels.
func (b *mvkbtBuilder) addThickSurface(grid [][][3]float64, thick float64) {
	rows := len(grid)
	if rows < 2 || len(grid[0]) < 2 {
		return
	}
	cols := len(grid[0])
	halfT := thick * 0.5

	front := make([][][3]float64, rows)
	back := make([][][3]float64, rows)
	nrms := make([][][3]float64, rows)

	for j := 0; j < rows; j++ {
		front[j] = make([][3]float64, cols)
		back[j] = make([][3]float64, cols)
		nrms[j] = make([][3]float64, cols)
		for i := 0; i < cols; i++ {
			j0, j1 := j-1, j+1
			if j0 < 0 {
				j0 = 0
			}
			if j1 >= rows {
				j1 = rows - 1
			}
			i0, i1 := i-1, i+1
			if i0 < 0 {
				i0 = 0
			}
			if i1 >= cols {
				i1 = cols - 1
			}
			du := mvkbtSub3(grid[j][i1], grid[j][i0])
			dv := mvkbtSub3(grid[j1][i], grid[j0][i])
			n := mvkbtNorm3(mvkbtCross3(dv, du))
			nrms[j][i] = n
			front[j][i] = mvkbtAdd3(grid[j][i], mvkbtScale3(n, halfT))
			back[j][i] = mvkbtAdd3(grid[j][i], mvkbtScale3(n, -halfT))
		}
	}

	// Front & back faces.
	fBase := uint32(len(b.pos))
	for j := 0; j < rows; j++ {
		vf := float64(j) / float64(rows-1)
		for i := 0; i < cols; i++ {
			uf := float64(i) / float64(cols-1)
			b.addVert(front[j][i], nrms[j][i], uf, vf)
		}
	}
	bBase := uint32(len(b.pos))
	for j := 0; j < rows; j++ {
		vf := float64(j) / float64(rows-1)
		for i := 0; i < cols; i++ {
			uf := float64(i) / float64(cols-1)
			b.addVert(back[j][i], mvkbtScale3(nrms[j][i], -1), uf, vf)
		}
	}

	stride := uint32(cols)
	for j := 0; j < rows-1; j++ {
		for i := 0; i < cols-1; i++ {
			fa := fBase + uint32(j)*stride + uint32(i)
			fc := fa + stride
			fd := fc + 1
			fe := fa + 1
			b.addQuad(fa, fc, fd, fe)

			ba := bBase + uint32(j)*stride + uint32(i)
			bc := ba + 1
			bd := ba + stride + 1
			be := ba + stride
			b.addQuad(ba, bc, bd, be)
		}
	}

	// Perimeter edges so the sail cloth has solid thickness from every angle.
	for i := 0; i < cols-1; i++ {
		u0 := float64(i) / float64(cols-1)
		u1 := float64(i+1) / float64(cols-1)
		b.addQuadFlat(front[0][i], front[0][i+1], back[0][i+1], back[0][i], u0, u1)
		b.addQuadFlat(back[rows-1][i], back[rows-1][i+1], front[rows-1][i+1], front[rows-1][i], u0, u1)
	}
	for j := 0; j < rows-1; j++ {
		v0 := float64(j) / float64(rows-1)
		v1 := float64(j+1) / float64(rows-1)
		b.addQuadFlat(back[j][0], back[j+1][0], front[j+1][0], front[j][0], v0, v1)
		b.addQuadFlat(front[j][cols-1], front[j+1][cols-1], back[j+1][cols-1], back[j][cols-1], v0, v1)
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mvkbtRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mvkbtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mvkbtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mvkbtScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mvkbtDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mvkbtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mvkbtLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mvkbtNorm3(a [3]float64) [3]float64 {
	l := mvkbtLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mvkbtFaceNormal(a, b, c [3]float64) [3]float64 {
	return mvkbtNorm3(mvkbtCross3(mvkbtSub3(b, a), mvkbtSub3(c, a)))
}

func mvkbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
