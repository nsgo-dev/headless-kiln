package meshbo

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
	mbkcsDefaultStyle   = "wizard"
	mbkcsDefaultFill    = 0.8
	mbkcsDefaultShelves = 5
	mbkcsDefaultSeed    = int64(1)

	mbkcsMinWidth   = 0.70
	mbkcsMaxWidth   = 3.60
	mbkcsMinDepth   = 0.28
	mbkcsMaxDepth   = 1.20
	mbkcsMinHeight  = 1.20
	mbkcsMaxHeight  = 4.20
	mbkcsMinShelves = 3
	mbkcsMaxShelves = 7
)

// mbkcsCommand builds the wizard-ladder, victorian and rustic styles of kiln gen mesh bookshelf, the models kiln gen mesh bookcase made before it was merged into bookshelf.
var mbkcsCommand = &clikit.Command{
	Name:   "meshbookshelf",
	Define: mbkcsDefine,
}

type mbkcsOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Fill    float64
	Shelves int
	Seed    int64
}

type mbkcsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Fill      float64    `json:"fill"`
	Shelves   int        `json:"shelves"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbkcsResult struct {
	clikit.Result
	mbkcsReport
}

func mbkcsStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "victorian":
		return 1.46, 0.44, 2.38
	case "rustic":
		return 1.32, 0.40, 2.04
	default: // wizard
		return 1.64, 0.46, 2.86
	}
}

func mbkcsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		fill    float64
		shelves int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbkcsDefaultStyle, "bookcase `style`: wizard, victorian, or rustic")
	fs.Float64Var(&width, "width", 0, "overall bookcase `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall bookcase `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall bookcase `height` in meters (0 = style default)")
	fs.Float64Var(&fill, "fill", mbkcsDefaultFill, "shelf book and curio `density` in [0.0, 1.0]")
	fs.IntVar(&shelves, "shelves", mbkcsDefaultShelves, "number of horizontal shelf `tiers` in [3, 7]")
	fs.Int64Var(&seed, "seed", mbkcsDefaultSeed, "deterministic PRNG `seed` for books, leans, scrolls, and curios")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bookshelf takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bookshelf needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wizard", "victorian", "rustic":
		default:
			return clikit.Usagef("-style must be wizard, victorian, or rustic, got %q", style)
		}

		defW, defD, defH := mbkcsStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mbkcsMinWidth || width > mbkcsMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mbkcsMinWidth, mbkcsMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mbkcsMinDepth || depth > mbkcsMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mbkcsMinDepth, mbkcsMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mbkcsMinHeight || height > mbkcsMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mbkcsMinHeight, mbkcsMaxHeight, height)
		}

		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < 0 || fill > 1 {
			return clikit.Usagef("-fill must be in [0.0, 1.0], got %v", fill)
		}
		if shelves < mbkcsMinShelves || shelves > mbkcsMaxShelves {
			return clikit.Usagef("-shelves must be in [%d, %d], got %d", mbkcsMinShelves, mbkcsMaxShelves, shelves)
		}

		opts := mbkcsOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Fill:    fill,
			Shelves: shelves,
			Seed:    seed,
		}

		rep, err := mbkcsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbkcsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbookshelf"},
			mbkcsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, shelves=%d, fill=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Shelves, rep.Fill, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mbkcsSlots groups the 9 PBR material buckets for a procedural bookcase.
type mbkcsSlots struct {
	wood      mbkcsBuilder // primary cabinet carcass, shelves, backboards, ladder rails
	trim      mbkcsBuilder // crown cornice, fluted pilasters, plinth molding, mullions, drawer fronts
	leatherA  mbkcsBuilder // primary crimson/burgundy leather bookbindings
	leatherB  mbkcsBuilder // secondary emerald/indigo/umber leather bookbindings
	parchment mbkcsBuilder // book page blocks, rolled scrolls, wax candle pillars
	brass     mbkcsBuilder // gold spine bands, rolling ladder rail, cabinet handles, hourglass, globe
	iron      mbkcsBuilder // wrought-iron corner straps, rivets, ladder brackets, candle saucers
	glass     mbkcsBuilder // mullioned cabinet panes, potion bottles, hourglass bulbs, orb shell
	accent    mbkcsBuilder // glowing arcane orb/potions, warm candlelight flames, brass crest jewel
}

func mbkcsBuild(opts mbkcsOptions) (*scenemodel.Built, mbkcsReport, error) {
	if opts.Width < mbkcsMinWidth || opts.Width > mbkcsMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: width must be in [%.2f, %.2f]", mbkcsMinWidth, mbkcsMaxWidth)
	}
	if opts.Depth < mbkcsMinDepth || opts.Depth > mbkcsMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: depth must be in [%.2f, %.2f]", mbkcsMinDepth, mbkcsMaxDepth)
	}
	if opts.Height < mbkcsMinHeight || opts.Height > mbkcsMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: height must be in [%.2f, %.2f]", mbkcsMinHeight, mbkcsMaxHeight)
	}
	if opts.Fill < 0 || opts.Fill > 1 || math.IsNaN(opts.Fill) || math.IsInf(opts.Fill, 0) {
		return nil, mbkcsReport{}, errors.New("gen mesh bookshelf: fill must be in [0.0, 1.0]")
	}
	if opts.Shelves < mbkcsMinShelves || opts.Shelves > mbkcsMaxShelves {
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: shelves must be in [%d, %d]", mbkcsMinShelves, mbkcsMaxShelves)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mbkcsSlots

	switch opts.Style {
	case "wizard":
		mbkcsBuildWizard(&s, opts, rng)
	case "victorian":
		mbkcsBuildVictorian(&s, opts, rng)
	case "rustic":
		mbkcsBuildRustic(&s, opts, rng)
	default:
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: unknown style %q", opts.Style)
	}

	builders := []*mbkcsBuilder{
		&s.wood, &s.trim, &s.leatherA, &s.leatherB, &s.parchment,
		&s.brass, &s.iron, &s.glass, &s.accent,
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
		return nil, mbkcsReport{}, errors.New("gen mesh bookshelf: generated empty geometry")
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

	mats := mbkcsMaterials(opts.Style)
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

	nodeName := "bookcase_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: attach node: %w", err)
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

	rep := mbkcsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Fill:      opts.Fill,
		Shelves:   opts.Shelves,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbkcsCleanVec3(bMin),
		BoundsMax: mbkcsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbkcsWriteGLB(outPath string, opts mbkcsOptions) (mbkcsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbkcsReport{}, errors.New("gen mesh bookshelf: output path is required")
	}

	built, rep, err := mbkcsBuild(opts)
	if err != nil {
		return mbkcsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: mkdir: %w", err)
	}
	if err := mbkcsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbkcsReport{}, fmt.Errorf("gen mesh bookshelf: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbkcsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbookshelf-*.tmp")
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

// mbkcsMaterials returns the 9 PBR materials ordered as:
// [0] wood, [1] trim, [2] leatherA, [3] leatherB, [4] parchment,
// [5] brass, [6] iron, [7] glass, [8] accent.
func mbkcsMaterials(style string) [9]scenemodel.Material {
	woodCol := math3d.Vec4{X: 0.20, Y: 0.11, Z: 0.06, W: 1} // dark walnut
	woodRough := float32(0.46)
	trimCol := math3d.Vec4{X: 0.14, Y: 0.07, Z: 0.04, W: 1} // carved walnut trim
	trimRough := float32(0.36)
	leatherACol := math3d.Vec4{X: 0.42, Y: 0.08, Z: 0.10, W: 1} // crimson tome leather
	leatherBCol := math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.34, W: 1} // arcane navy-teal leather
	parchCol := math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.68, W: 1}    // cream vellum & wax
	brassCol := math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.24, W: 1}    // burnished brass
	ironCol := math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1}     // dark wrought iron
	glassCol := math3d.Vec4{X: 0.24, Y: 0.68, Z: 0.90, W: 1}    // arcane crystal & vial glass
	glassRough := float32(0.12)
	glassEm := math3d.Vec3{X: 0.18, Y: 0.62, Z: 1.05}
	accentCol := math3d.Vec4{X: 0.35, Y: 0.86, Z: 1.00, W: 1} // luminous arcane core
	accentEm := math3d.Vec3{X: 0.65, Y: 1.70, Z: 2.35}

	switch style {
	case "victorian":
		woodCol = math3d.Vec4{X: 0.32, Y: 0.10, Z: 0.06, W: 1} // polished mahogany
		woodRough = 0.30
		trimCol = math3d.Vec4{X: 0.24, Y: 0.07, Z: 0.04, W: 1} // satin mahogany molding
		trimRough = 0.24
		leatherACol = math3d.Vec4{X: 0.46, Y: 0.09, Z: 0.09, W: 1} // oxblood calfskin
		leatherBCol = math3d.Vec4{X: 0.09, Y: 0.28, Z: 0.16, W: 1} // British racing green leather
		parchCol = math3d.Vec4{X: 0.92, Y: 0.88, Z: 0.76, W: 1}    // fine ivory paper
		brassCol = math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.28, W: 1}    // polished study brass
		ironCol = math3d.Vec4{X: 0.20, Y: 0.19, Z: 0.18, W: 1}     // blackened bronze hinges
		glassCol = math3d.Vec4{X: 0.76, Y: 0.86, Z: 0.88, W: 0.32} // tinted cabinet glazing
		glassRough = 0.08
		glassEm = math3d.Vec3{}
		accentCol = math3d.Vec4{X: 0.96, Y: 0.74, Z: 0.26, W: 1} // gilded finial & candle flame
		accentEm = math3d.Vec3{X: 1.45, Y: 0.92, Z: 0.22}
	case "rustic":
		woodCol = math3d.Vec4{X: 0.34, Y: 0.23, Z: 0.14, W: 1} // weathered tavern oak
		woodRough = 0.76
		trimCol = math3d.Vec4{X: 0.25, Y: 0.16, Z: 0.10, W: 1} // aged timber trim
		trimRough = 0.80
		leatherACol = math3d.Vec4{X: 0.36, Y: 0.14, Z: 0.09, W: 1} // scuffed russet leather
		leatherBCol = math3d.Vec4{X: 0.26, Y: 0.22, Z: 0.13, W: 1} // dusty ochre hide
		parchCol = math3d.Vec4{X: 0.82, Y: 0.75, Z: 0.60, W: 1}    // yellowed parchment & tallow
		brassCol = math3d.Vec4{X: 0.66, Y: 0.52, Z: 0.24, W: 1}    // tarnished brass clasps
		ironCol = math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1}     // forged dungeon iron
		glassCol = math3d.Vec4{X: 0.20, Y: 0.34, Z: 0.22, W: 1}    // thick tavern bottle glass
		glassRough = 0.22
		glassEm = math3d.Vec3{}
		accentCol = math3d.Vec4{X: 1.00, Y: 0.74, Z: 0.24, W: 1} // warm candle flame
		accentEm = math3d.Vec3{X: 2.30, Y: 1.35, Z: 0.30}
	}

	return [9]scenemodel.Material{
		{Name: "bookcase_wood", BaseColor: woodCol, Metallic: 0.04, Roughness: woodRough},
		{Name: "bookcase_trim", BaseColor: trimCol, Metallic: 0.05, Roughness: trimRough},
		{Name: "bookcase_leather_crimson", BaseColor: leatherACol, Metallic: 0.04, Roughness: 0.56},
		{Name: "bookcase_leather_deep", BaseColor: leatherBCol, Metallic: 0.04, Roughness: 0.58},
		{Name: "bookcase_parchment", BaseColor: parchCol, Metallic: 0.0, Roughness: 0.82},
		{Name: "bookcase_brass", BaseColor: brassCol, Metallic: 0.88, Roughness: 0.25},
		{Name: "bookcase_iron", BaseColor: ironCol, Metallic: 0.82, Roughness: 0.46},
		{Name: "bookcase_glass", BaseColor: glassCol, Metallic: 0.10, Roughness: glassRough, Emissive: glassEm},
		{Name: "bookcase_accent", BaseColor: accentCol, Metallic: 0.05, Roughness: 0.20, Emissive: accentEm},
	}
}

// ---------------------------------------------------------------------------
// Shared Carcass Layout Descriptor
// ---------------------------------------------------------------------------

type mbkcsCarcass struct {
	W, D, H       float64
	sideT         float64
	backT         float64
	shelfT        float64
	plinthH       float64
	crownH        float64
	shelfStartY   float64
	shelfEndY     float64
	innerLeft     float64
	innerRight    float64
	innerBackZ    float64
	innerFrontZ   float64
	shelfTops     []float64
	tierClearance float64
}

func mbkcsBuildCarcass(s *mbkcsSlots, opts mbkcsOptions, plinthH, crownH, sideT, shelfT float64, ornate bool) mbkcsCarcass {
	W, D, H := opts.Width, opts.Depth, opts.Height
	backT := 0.022
	halfW := W * 0.5
	halfD := D * 0.5

	carcassTopY := H - crownH
	innerLeft := -halfW + sideT
	innerRight := halfW - sideT
	innerW := innerRight - innerLeft
	innerBackZ := -halfD + backT
	innerFrontZ := halfD - 0.018

	// 1. Plinth base box & stepped molding.
	s.wood.addBox([3]float64{0, plinthH * 0.5, 0}, [3]float64{W - 0.012, plinthH, D - 0.012}, 0)
	// Lower plinth skirting band.
	skirtH := math.Min(0.036, plinthH*0.35)
	s.trim.addBox([3]float64{0, skirtH * 0.5, halfD + 0.008}, [3]float64{W + 0.024, skirtH, 0.018}, 0)
	s.trim.addBox([3]float64{-halfW - 0.008, skirtH * 0.5, 0}, [3]float64{0.018, skirtH, D + 0.024}, 0)
	s.trim.addBox([3]float64{halfW + 0.008, skirtH * 0.5, 0}, [3]float64{0.018, skirtH, D + 0.024}, 0)
	// Upper plinth cap molding ledge.
	capH := 0.024
	s.trim.addBox([3]float64{0, plinthH - capH*0.5, 0.006}, [3]float64{W + 0.028, capH, D + 0.024}, 0)

	// 2. Left & right structural side walls with exterior recessed frame panels.
	wallH := carcassTopY - plinthH
	wallMidY := plinthH + wallH*0.5
	for _, sx := range []float64{-1, 1} {
		wx := sx * (halfW - sideT*0.5)
		s.wood.addBox([3]float64{wx, wallMidY, 0}, [3]float64{sideT, wallH, D}, 0)
		// Exterior decorative vertical & horizontal stiles.
		extX := sx * (halfW + 0.006)
		stileD := 0.036
		s.trim.addBox([3]float64{extX, wallMidY, halfD - stileD*0.5}, [3]float64{0.012, wallH - 0.04, stileD}, 0)
		s.trim.addBox([3]float64{extX, wallMidY, -halfD + stileD*0.5}, [3]float64{0.012, wallH - 0.04, stileD}, 0)
		s.trim.addBox([3]float64{extX, plinthH + 0.035, 0}, [3]float64{0.012, 0.04, D - 0.02}, 0)
		s.trim.addBox([3]float64{extX, carcassTopY - 0.035, 0}, [3]float64{0.012, 0.04, D - 0.02}, 0)
	}

	// 3. Fluted front side pilasters (with base plinth block, fluted shaft, and capital).
	pilW := math.Min(0.068, sideT*1.65)
	pilD := 0.024
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - pilW*0.42)
		pz := halfD + pilD*0.42
		// Pilaster base block.
		s.trim.addBox([3]float64{px, plinthH + 0.035, pz + 0.004}, [3]float64{pilW + 0.012, 0.070, pilD + 0.008}, 0)
		// Pilaster shaft backing.
		shaftH := wallH - 0.14
		s.wood.addBox([3]float64{px, wallMidY, pz - 0.004}, [3]float64{pilW, shaftH, pilD * 0.72}, 0)
		// 3 raised vertical flute ribs along the front of the pilaster.
		fluteCount := 3
		if !ornate {
			fluteCount = 2
		}
		for f := 0; f < fluteCount; f++ {
			t := 0.0
			if fluteCount > 1 {
				t = float64(f)/float64(fluteCount-1) - 0.5
			}
			fx := px + t*(pilW*0.64)
			s.trim.addBox([3]float64{fx, wallMidY, pz + pilD*0.30}, [3]float64{pilW * 0.14, shaftH - 0.03, 0.009}, 0)
		}
		// Pilaster capital block.
		s.trim.addBox([3]float64{px, carcassTopY - 0.035, pz + 0.005}, [3]float64{pilW + 0.016, 0.070, pilD + 0.012}, 0)
	}

	// 4. Recessed paneled back wall.
	s.wood.addBox([3]float64{0, wallMidY, -halfD + backT*0.5}, [3]float64{innerW + 0.01, wallH, backT}, 0)
	// Interior recessed vertical wainscot battens on back wall.
	panelCols := 3
	if W < 1.05 {
		panelCols = 2
	} else if W > 2.20 {
		panelCols = 4
	}
	for c := 0; c <= panelCols; c++ {
		bx := innerLeft + float64(c)*innerW/float64(panelCols)
		s.trim.addBox([3]float64{bx, wallMidY, innerBackZ + 0.006}, [3]float64{0.024, wallH - 0.02, 0.012}, 0)
	}

	// 5. Stepped architectural crown cornice.
	friezeH := crownH * 0.42
	friezeY := carcassTopY + friezeH*0.5
	s.wood.addBox([3]float64{0, friezeY, 0.004}, [3]float64{W + 0.016, friezeH, D + 0.016}, 0)
	// Lower cornice bed molding.
	bedY := carcassTopY + friezeH + crownH*0.14
	s.trim.addBox([3]float64{0, bedY, 0.016}, [3]float64{W + 0.064, crownH * 0.22, D + 0.048}, 0)
	// Upper projecting crown cap.
	capTopY := carcassTopY + friezeH + crownH*0.40
	s.trim.addBox([3]float64{0, capTopY, 0.028}, [3]float64{W + 0.110, crownH * 0.26, D + 0.076}, 0)
	// Crown top dust lid.
	s.wood.addBox([3]float64{0, H - 0.010, 0.014}, [3]float64{W + 0.090, 0.020, D + 0.056}, 0)

	if ornate {
		// Dentil molding blocks along the front under-cornice.
		dentilCount := int(math.Max(7, math.Round(W/0.09)))
		dentilY := carcassTopY + friezeH*0.72
		for i := 0; i < dentilCount; i++ {
			t := float64(i) / float64(dentilCount-1)
			dx := (-halfW + 0.04) + t*(W-0.08)
			s.trim.addBox([3]float64{dx, dentilY, halfD + 0.018}, [3]float64{0.022, 0.026, 0.020}, 0)
		}
	}

	// 6. Horizontal shelves (opts.Shelves tiers).
	// Shelf 0 sits right at plinthH; remaining shelves divide [plinthH, carcassTopY] evenly.
	shelfStartY := plinthH
	shelfEndY := carcassTopY - 0.018
	tierSpan := (shelfEndY - shelfStartY) / float64(opts.Shelves)
	shelfTops := make([]float64, opts.Shelves)
	shelfDepth := innerFrontZ - innerBackZ
	shelfMidZ := (innerFrontZ + innerBackZ) * 0.5

	for i := 0; i < opts.Shelves; i++ {
		sy := shelfStartY + float64(i)*tierSpan
		if i == 0 {
			// Bottom floor shelf sits flush on top of plinth.
			s.wood.addBox([3]float64{0, sy + shelfT*0.5, shelfMidZ}, [3]float64{innerW, shelfT, shelfDepth}, 0)
			shelfTops[i] = sy + shelfT
		} else {
			s.wood.addBox([3]float64{0, sy, shelfMidZ}, [3]float64{innerW, shelfT, shelfDepth}, 0)
			// Molded front edge nosing strip.
			s.trim.addBox([3]float64{0, sy, innerFrontZ + 0.006}, [3]float64{innerW, shelfT + 0.008, 0.014}, 0)
			// Side shelf cleats under the plank.
			for _, sx := range []float64{-1, 1} {
				cx := sx * (innerRight - 0.012)
				s.trim.addBox([3]float64{cx, sy - shelfT*0.5 - 0.010, shelfMidZ}, [3]float64{0.022, 0.018, shelfDepth * 0.86}, 0)
			}
			shelfTops[i] = sy + shelfT*0.5
		}
	}

	return mbkcsCarcass{
		W:             W,
		D:             D,
		H:             H,
		sideT:         sideT,
		backT:         backT,
		shelfT:        shelfT,
		plinthH:       plinthH,
		crownH:        crownH,
		shelfStartY:   shelfStartY,
		shelfEndY:     shelfEndY,
		innerLeft:     innerLeft,
		innerRight:    innerRight,
		innerBackZ:    innerBackZ,
		innerFrontZ:   innerFrontZ,
		shelfTops:     shelfTops,
		tierClearance: tierSpan - shelfT,
	}
}

// ---------------------------------------------------------------------------
// Style 1: Towering Wizard Library Bookcase
// ---------------------------------------------------------------------------

func mbkcsBuildWizard(s *mbkcsSlots, opts mbkcsOptions, rng *rand.Rand) {
	plinthH := math.Min(0.18, opts.Height*0.07)
	crownH := math.Min(0.22, opts.Height*0.09)
	c := mbkcsBuildCarcass(s, opts, plinthH, crownH, 0.044, 0.030, true)

	halfW := c.W * 0.5
	halfD := c.D * 0.5

	// Brass corner kick-plates on the plinth base.
	for _, sx := range []float64{-1, 1} {
		s.brass.addBox([3]float64{sx * (halfW - 0.028), plinthH * 0.35, halfD + 0.016}, [3]float64{0.068, plinthH * 0.55, 0.006}, 0)
	}

	// Arcane arched pediment crest atop the crown cornice with brass astrolabe ring & crystal finial.
	pedW := math.Min(c.W*0.44, 0.68)
	pedH := 0.14
	s.trim.addArchRib(
		[3]float64{-pedW * 0.5, c.H - 0.005, halfD * 0.52},
		[3]float64{pedW * 0.5, c.H - 0.005, halfD * 0.52},
		pedH, 0.024, 12,
	)
	s.wood.addBox([3]float64{0, c.H + pedH*0.24, halfD * 0.45}, [3]float64{pedW * 0.62, pedH * 0.52, 0.036}, 0)
	s.brass.addTorus([3]float64{0, c.H + pedH*0.58, halfD * 0.52}, 0.062, 0.009, math.Pi*0.5, 0, 0, 18, 8)
	s.accent.addCrystal([3]float64{0, c.H + pedH*0.58, halfD * 0.52}, 0.024, 0.044, 6, 0)
	// Twin outer crown spire finials.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (halfW - 0.02)
		s.brass.addLathe([][2]float64{
			{0.024, 0.00},
			{0.016, 0.025},
			{0.022, 0.055},
			{0.010, 0.090},
			{0.002, 0.115},
		}, 10, [3]float64{fx, c.H, halfD * 0.55})
	}

	// Rolling brass ladder rail mounted along the upper frieze.
	railY := c.H - crownH*0.72
	railZ := halfD + 0.052
	railSpan := c.W + 0.08
	s.brass.addCylinder(
		[3]float64{-railSpan * 0.5, railY, railZ},
		[3]float64{railSpan * 0.5, railY, railZ},
		0.013, 0.013, 12, true, true,
	)
	// End-stop brass balls and mounting brackets.
	for _, sx := range []float64{-1, 1} {
		s.brass.addSphere([3]float64{sx * railSpan * 0.5, railY, railZ}, 0.021, 10, 8)
	}
	bracketCount := 3
	if c.W > 2.2 {
		bracketCount = 4
	}
	for i := 0; i < bracketCount; i++ {
		t := float64(i) / float64(bracketCount-1)
		bx := (-halfW + 0.09) + t*(c.W-0.18)
		s.iron.addBox([3]float64{bx, railY, halfD + 0.028}, [3]float64{0.022, 0.038, 0.048}, 0)
		s.brass.addTorus([3]float64{bx, railY, railZ}, 0.018, 0.005, 0, math.Pi*0.5, 0, 12, 6)
	}

	// Rolling library ladder leaning against the brass rail, offset to the right third.
	ladderCenterX := c.W * 0.24
	if c.W < 1.0 {
		ladderCenterX = c.W * 0.14
	}
	ladderW := math.Min(0.38, c.W*0.28)
	ladderBotZ := railZ + math.Min(0.46, c.H*0.16)
	ladderTopZ := railZ + 0.008
	ladderTopY := railY + 0.025
	ladderBotY := 0.016

	for _, sx := range []float64{-1, 1} {
		lx := ladderCenterX + sx*ladderW*0.5
		pBot := [3]float64{lx, ladderBotY, ladderBotZ}
		pTop := [3]float64{lx, ladderTopY, ladderTopZ}
		s.wood.addBeamBetween(pBot, pTop, 0.028, 0.044)
		// Curved brass hook roller at top of each ladder rail.
		s.brass.addCylinder([3]float64{lx, railY + 0.026, railZ + 0.010}, [3]float64{lx, railY + 0.026, railZ - 0.018}, 0.009, 0.009, 8, true, true)
		s.brass.addTorus([3]float64{lx, railY + 0.008, railZ}, 0.022, 0.007, 0, math.Pi*0.5, 0, 12, 6)
		// Wrought-iron floor skid foot grounded at y=0.
		s.iron.addBox([3]float64{lx, 0.012, ladderBotZ + 0.006}, [3]float64{0.036, 0.024, 0.068}, 0)
	}
	// Ladder rungs with brass tie rods underneath.
	rungCount := int(math.Max(5, math.Round(c.H/0.36)))
	for r := 1; r <= rungCount; r++ {
		t := float64(r) / float64(rungCount+1)
		ry := ladderBotY + t*(ladderTopY-ladderBotY)
		rz := ladderBotZ + t*(ladderTopZ-ladderBotZ)
		s.wood.addBox([3]float64{ladderCenterX, ry, rz}, [3]float64{ladderW - 0.016, 0.020, 0.052}, 0)
		s.brass.addCylinder(
			[3]float64{ladderCenterX - ladderW*0.48, ry - 0.016, rz},
			[3]float64{ladderCenterX + ladderW*0.48, ry - 0.016, rz},
			0.005, 0.005, 8, true, true,
		)
	}

	// Scroll cubby pigeonhole dividers on tier 1 (second from bottom) when shelf space permits.
	cubbyTier := 1
	if opts.Shelves <= 3 {
		cubbyTier = 0
	}
	cubbyLeft := c.innerLeft
	cubbyRight := c.innerLeft + (c.innerRight-c.innerLeft)*0.34
	if cubbyRight-cubbyLeft >= 0.24 {
		cubbyY := c.shelfTops[cubbyTier]
		cubbyH := c.tierClearance * 0.96
		cubbyD := (c.innerFrontZ - c.innerBackZ) * 0.92
		cubbyMidZ := (c.innerFrontZ + c.innerBackZ) * 0.5
		// Vertical outer divider wall for cubby section.
		s.wood.addBox([3]float64{cubbyRight, cubbyY + cubbyH*0.5, cubbyMidZ}, [3]float64{0.018, cubbyH, cubbyD}, 0)
		// Mid horizontal & vertical cross-dividers creating 4 scroll cubbies.
		cubbyMidX := (cubbyLeft + cubbyRight) * 0.5
		s.wood.addBox([3]float64{cubbyMidX, cubbyY + cubbyH*0.5, cubbyMidZ}, [3]float64{0.014, cubbyH, cubbyD * 0.94}, 0)
		s.wood.addBox([3]float64{cubbyMidX, cubbyY + cubbyH*0.5, cubbyMidZ}, [3]float64{cubbyRight - cubbyLeft - 0.01, 0.014, cubbyD * 0.94}, 0)
		if opts.Fill > 0 {
			// Populate cubbies with rolled parchment scrolls.
			for row := 0; row < 2; row++ {
				for col := 0; col < 2; col++ {
					if rng.Float64() > math.Min(1.0, opts.Fill*1.15) {
						continue
					}
					sx := cubbyLeft + (float64(col)+0.5)*(cubbyRight-cubbyLeft)*0.5
					sy := cubbyY + float64(row)*(cubbyH*0.5+0.007) + 0.004
					mbkcsAddScrollBundle(s, [3]float64{sx, sy, cubbyMidZ + 0.02}, cubbyD*0.76, 3, rng)
				}
			}
		}
	}

	// Populate shelves with books, scrolls, crystal orb, potions, hourglass & brass globe.
	if opts.Fill > 0 {
		orbTier := opts.Shelves / 2
		for tier := 0; tier < opts.Shelves; tier++ {
			leftX := c.innerLeft + 0.012
			rightX := c.innerRight - 0.012
			if tier == cubbyTier && cubbyRight-cubbyLeft >= 0.24 {
				leftX = cubbyRight + 0.016
			}
			y := c.shelfTops[tier]
			curioKind := ""
			switch {
			case tier == orbTier:
				curioKind = "orb"
			case tier == orbTier+1 && tier < opts.Shelves:
				curioKind = "potions"
			case tier == 0:
				curioKind = "globe"
			case tier == opts.Shelves-1:
				curioKind = "hourglass"
			}
			mbkcsPopulateShelf(s, c, y, leftX, rightX, opts.Fill, curioKind, false, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Victorian Mahogany Glass-Front Study Bookcase
// ---------------------------------------------------------------------------

func mbkcsBuildVictorian(s *mbkcsSlots, opts mbkcsOptions, rng *rand.Rand) {
	// Lower enclosed credenza with paneled drawers.
	plinthH := math.Min(0.46, math.Max(0.30, opts.Height*0.19))
	crownH := math.Min(0.19, opts.Height*0.085)
	c := mbkcsBuildCarcass(s, opts, plinthH, crownH, 0.042, 0.026, true)

	halfD := c.D * 0.5

	// Lower drawers built into the plinth credenza zone.
	drawerCount := 2
	if c.W >= 1.85 {
		drawerCount = 3
	}
	drawerZoneW := c.W - 0.12
	drawerGap := 0.024
	drawerW := (drawerZoneW - float64(drawerCount-1)*drawerGap) / float64(drawerCount)
	drawerH := plinthH - 0.10
	drawerY := 0.048 + drawerH*0.5
	drawerZ := halfD + 0.008

	for i := 0; i < drawerCount; i++ {
		dx := -drawerZoneW*0.5 + drawerW*0.5 + float64(i)*(drawerW+drawerGap)
		// Drawer front slab & raised beaded trim border.
		s.trim.addBox([3]float64{dx, drawerY, drawerZ}, [3]float64{drawerW, drawerH, 0.022}, 0)
		s.wood.addBox([3]float64{dx, drawerY, drawerZ + 0.008}, [3]float64{drawerW - 0.036, drawerH - 0.036, 0.012}, 0)
		// Brass bail pull handle & backplate.
		s.brass.addBox([3]float64{dx, drawerY + 0.008, drawerZ + 0.017}, [3]float64{0.072, 0.024, 0.006}, 0)
		s.brass.addTorus([3]float64{dx, drawerY - 0.004, drawerZ + 0.024}, 0.018, 0.0045, math.Pi*0.42, 0, 0, 12, 6)
		// Keyhole escutcheon plate above handle.
		s.brass.addBox([3]float64{dx, drawerY + drawerH*0.28, drawerZ + 0.016}, [3]float64{0.014, 0.024, 0.004}, 0)
	}

	// Stepped Victorian pediment crown crest with central turned mahogany finial.
	crestW := c.W * 0.62
	s.trim.addBox([3]float64{0, c.H + 0.024, halfD * 0.36}, [3]float64{crestW, 0.048, 0.048}, 0)
	s.trim.addBox([3]float64{0, c.H + 0.056, halfD * 0.36}, [3]float64{crestW * 0.48, 0.032, 0.042}, 0)
	s.brass.addLathe([][2]float64{
		{0.028, 0.00},
		{0.018, 0.022},
		{0.026, 0.054},
		{0.014, 0.082},
		{0.003, 0.112},
	}, 12, [3]float64{0, c.H + 0.070, halfD * 0.36})
	s.accent.addSphere([3]float64{0, c.H + 0.184, halfD * 0.36}, 0.016, 10, 8)

	// Mullioned glass cabinet doors (hinged left & right, slightly ajar to reveal interior books).
	doorH := (c.H - crownH) - plinthH - 0.018
	doorMidY := plinthH + 0.009 + doorH*0.5
	doorSpanW := (c.innerRight-c.innerLeft)*0.5 - 0.006
	doorFrameT := 0.036
	doorThick := 0.024
	hingeZ := halfD + 0.010

	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (c.innerRight + 0.004)
		// Slightly ajar: left door opens -10 deg, right door opens +14 deg.
		openAngle := sx * 0.18
		if sx < 0 {
			openAngle = -0.14
		}
		// Helper to place a box in door-local coords (u along door width inward from hinge, v vertical, w normal).
		addDoorBox := func(b *mbkcsBuilder, u, v, w, su, sv, sw float64) {
			localX := -sx * u
			localZ := w
			ca, sa := math.Cos(openAngle), math.Sin(openAngle)
			rx := ca*localX + sa*localZ
			rz := -sa*localX + ca*localZ
			b.addBox([3]float64{hingeX + rx, doorMidY + v, hingeZ + rz}, [3]float64{su, sv, sw}, openAngle)
		}

		// Outer door frame stiles & rails.
		addDoorBox(&s.trim, doorFrameT*0.5, 0, 0, doorFrameT, doorH, doorThick)
		addDoorBox(&s.trim, doorSpanW-doorFrameT*0.5, 0, 0, doorFrameT, doorH, doorThick)
		addDoorBox(&s.trim, doorSpanW*0.5, doorH*0.5-doorFrameT*0.5, 0, doorSpanW, doorFrameT, doorThick)
		addDoorBox(&s.trim, doorSpanW*0.5, -doorH*0.5+doorFrameT*0.5, 0, doorSpanW, doorFrameT, doorThick)

		// Recessed glass pane.
		paneW := doorSpanW - doorFrameT*1.8
		paneH := doorH - doorFrameT*1.8
		addDoorBox(&s.glass, doorSpanW*0.5, 0, 0, paneW, paneH, 0.005)

		// Georgian mullion grid bars (1 vertical + horizontal bars matching shelf tiers).
		addDoorBox(&s.trim, doorSpanW*0.5, 0, 0.003, 0.014, paneH, 0.014)
		mullionRows := opts.Shelves - 1
		if mullionRows < 2 {
			mullionRows = 2
		}
		for r := 1; r <= mullionRows; r++ {
			v := -paneH*0.5 + float64(r)*paneH/float64(mullionRows+1)
			addDoorBox(&s.trim, doorSpanW*0.5, v, 0.003, paneW, 0.014, 0.014)
		}

		// Brass door handle & backplate near inner meeting stile.
		addDoorBox(&s.brass, doorSpanW-doorFrameT*0.55, -doorH*0.06, doorThick*0.5+0.004, 0.016, 0.062, 0.006)
		addDoorBox(&s.brass, doorSpanW-doorFrameT*0.55, -doorH*0.06, doorThick*0.5+0.020, 0.014, 0.014, 0.026)

		// Top & bottom iron/bronze knuckle hinges.
		for _, hy := range []float64{-doorH * 0.36, doorH * 0.36} {
			s.iron.addCylinder(
				[3]float64{hingeX, doorMidY + hy - 0.022, hingeZ + 0.008},
				[3]float64{hingeX, doorMidY + hy + 0.022, hingeZ + 0.008},
				0.007, 0.007, 8, true, true,
			)
		}
	}

	// Populate shelves with orderly leather volumes, brass globe, hourglass & candle curios.
	if opts.Fill > 0 {
		for tier := 0; tier < opts.Shelves; tier++ {
			y := c.shelfTops[tier]
			curioKind := ""
			switch tier {
			case opts.Shelves - 1:
				curioKind = "globe"
			case opts.Shelves / 2:
				curioKind = "hourglass"
			case 0:
				curioKind = "scrolls"
			}
			mbkcsPopulateShelf(s, c, y, c.innerLeft+0.012, c.innerRight-0.012, opts.Fill, curioKind, false, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Rustic Tavern / Dungeon Bookshelf
// ---------------------------------------------------------------------------

func mbkcsBuildRustic(s *mbkcsSlots, opts mbkcsOptions, rng *rand.Rand) {
	plinthH := math.Min(0.14, opts.Height*0.07)
	crownH := math.Min(0.14, opts.Height*0.075)
	c := mbkcsBuildCarcass(s, opts, plinthH, crownH, 0.050, 0.036, false)

	halfW := c.W * 0.5
	halfD := c.D * 0.5

	// Heavy timber foot skids & wrought-iron corner L-straps with dome rivets.
	for _, sx := range []float64{-1, 1} {
		// Thick oak corner foot blocks.
		s.trim.addBox([3]float64{sx * (halfW - 0.04), 0.030, halfD - 0.04}, [3]float64{0.09, 0.06, 0.09}, 0)
		s.trim.addBox([3]float64{sx * (halfW - 0.04), 0.030, -halfD + 0.04}, [3]float64{0.09, 0.06, 0.09}, 0)

		// Forged wrought-iron corner straps at top, middle, and bottom of front corners.
		for _, sy := range []float64{plinthH + 0.03, (c.H - crownH + plinthH) * 0.5, c.H - crownH - 0.03} {
			// Front face horizontal strap arm.
			s.iron.addBox([3]float64{sx * (halfW - 0.055), sy, halfD + 0.022}, [3]float64{0.125, 0.034, 0.008}, 0)
			// Side face wrap-around strap arm.
			s.iron.addBox([3]float64{sx * (halfW + 0.012), sy, halfD - 0.045}, [3]float64{0.008, 0.034, 0.120}, 0)
			// Vertical strap gusset.
			s.iron.addBox([3]float64{sx * (halfW - 0.012), sy, halfD + 0.023}, [3]float64{0.032, 0.096, 0.009}, 0)
			// Dome rivets.
			for _, rx := range []float64{0.022, 0.088} {
				s.iron.addSphere([3]float64{sx * (halfW - rx), sy, halfD + 0.028}, 0.007, 6, 4)
			}
		}

		// Rustic under-cornice diagonal timber corbel brackets.
		s.trim.addBeamBetween(
			[3]float64{sx * (halfW - 0.025), c.H - crownH - 0.14, halfD - 0.02},
			[3]float64{sx * (halfW - 0.025), c.H - crownH + 0.02, halfD + 0.05},
			0.036, 0.036,
		)
	}

	// Rustic iron cross-brace straps on the back panel.
	s.iron.addBeamBetween(
		[3]float64{-halfW + 0.06, plinthH + 0.08, -halfD - 0.006},
		[3]float64{halfW - 0.06, c.H - crownH - 0.08, -halfD - 0.006},
		0.024, 0.007,
	)
	s.iron.addBeamBetween(
		[3]float64{halfW - 0.06, plinthH + 0.08, -halfD - 0.006},
		[3]float64{-halfW + 0.06, c.H - crownH - 0.08, -halfD - 0.006},
		0.024, 0.007,
	)

	// Melted wax candle stub cluster perched atop the rustic cornice overhang.
	mbkcsAddCandleCluster(s, [3]float64{-halfW * 0.42, c.H, halfD * 0.25}, true, rng)

	// Populate shelves with crooked dusty tomes, bundled scrolls, tavern bottles & melted candle stubs.
	if opts.Fill > 0 {
		for tier := 0; tier < opts.Shelves; tier++ {
			y := c.shelfTops[tier]
			curioKind := ""
			switch {
			case tier == opts.Shelves-1:
				curioKind = "candles"
			case tier == opts.Shelves/2:
				curioKind = "scrolls"
			case tier == 0:
				curioKind = "bottles"
			}
			mbkcsPopulateShelf(s, c, y, c.innerLeft+0.014, c.innerRight-0.014, opts.Fill, curioKind, true, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural Shelf Population (Books, Leaning Tomes, Stacks, Scrolls, Curios)
// ---------------------------------------------------------------------------

func mbkcsPopulateShelf(s *mbkcsSlots, c mbkcsCarcass, shelfY, leftX, rightX, fill float64, curioKind string, rustic bool, rng *rand.Rand) {
	usableW := rightX - leftX
	if usableW < 0.16 {
		return
	}
	availH := c.tierClearance
	if availH < 0.12 {
		return
	}
	shelfD := c.innerFrontZ - c.innerBackZ
	midZ := (c.innerFrontZ + c.innerBackZ) * 0.5

	// Reserve a curio slot if requested and space permits.
	curioReserved := false
	curioLeft := 0.0
	curioRight := 0.0
	if curioKind != "" && usableW >= 0.34 {
		curioW := math.Min(0.24, usableW*0.30)
		// Place curio on the left, middle, or right deterministically via rng.
		slot := rng.Intn(3)
		switch slot {
		case 0:
			curioLeft = leftX + 0.02
		case 1:
			curioLeft = leftX + (usableW-curioW)*0.5
		default:
			curioLeft = rightX - curioW - 0.02
		}
		curioRight = curioLeft + curioW
		curioReserved = true
		cx := (curioLeft + curioRight) * 0.5
		switch curioKind {
		case "orb":
			mbkcsAddCrystalOrb(s, [3]float64{cx, shelfY, midZ + 0.02}, math.Min(0.18, availH*0.72))
		case "potions":
			mbkcsAddPotionGroup(s, [3]float64{cx, shelfY, midZ + 0.01}, curioW*0.82, math.Min(0.16, availH*0.68), true, rng)
		case "bottles":
			mbkcsAddPotionGroup(s, [3]float64{cx, shelfY, midZ + 0.01}, curioW*0.80, math.Min(0.18, availH*0.72), false, rng)
		case "globe":
			mbkcsAddBrassGlobe(s, [3]float64{cx, shelfY, midZ + 0.02}, math.Min(0.19, availH*0.78))
		case "hourglass":
			mbkcsAddHourglass(s, [3]float64{cx, shelfY, midZ + 0.02}, math.Min(0.17, availH*0.72))
		case "candles":
			mbkcsAddCandleCluster(s, [3]float64{cx, shelfY, midZ + 0.02}, true, rng)
		case "scrolls":
			mbkcsAddScrollBundle(s, [3]float64{cx, shelfY, midZ + 0.01}, shelfD*0.74, 4, rng)
		}
	}

	// Fill spans around any reserved curio slot.
	type span struct{ a, b float64 }
	var spans []span
	if curioReserved {
		if curioLeft-leftX >= 0.08 {
			spans = append(spans, span{leftX, curioLeft - 0.012})
		}
		if rightX-curioRight >= 0.08 {
			spans = append(spans, span{curioRight + 0.012, rightX})
		}
	} else {
		spans = append(spans, span{leftX, rightX})
	}

	for _, sp := range spans {
		mbkcsFillBookSpan(s, c, shelfY, sp.a, sp.b, fill, rustic, rng)
	}
}

func mbkcsFillBookSpan(s *mbkcsSlots, c mbkcsCarcass, shelfY, leftX, rightX, fill float64, rustic bool, rng *rand.Rand) {
	availH := c.tierClearance
	shelfD := c.innerFrontZ - c.innerBackZ
	frontZ := c.innerFrontZ - 0.018

	x := leftX
	for x < rightX-0.036 {
		rem := rightX - x

		// Decide whether to insert a gap based on (1 - fill).
		if rng.Float64() > fill*0.92+0.08 {
			gap := 0.04 + rng.Float64()*0.11*(1.15-fill)
			x += gap
			continue
		}

		// Occasionally place a horizontal stack of 2-4 tomes if enough width remains.
		if rem >= 0.21 && rng.Float64() < 0.22 {
			stackW := math.Min(rem-0.01, 0.17+rng.Float64()*0.05)
			stackD := math.Min(shelfD*0.76, 0.14+rng.Float64()*0.04)
			count := 2 + rng.Intn(3)
			curY := shelfY
			for i := 0; i < count; i++ {
				bt := 0.026 + rng.Float64()*0.016
				if curY+bt > shelfY+availH*0.84 {
					break
				}
				scale := 1.0 - float64(i)*0.05
				bw := stackW * scale
				bd := stackD * scale
				yaw := (rng.Float64() - 0.5) * 0.18
				if rustic {
					yaw *= 1.6
				}
				mbkcsAddHorizontalBook(s, [3]float64{x + stackW*0.5, curY + bt*0.5, frontZ - bd*0.5 - 0.01}, bw, bt, bd, yaw, rng)
				curY += bt
			}
			x += stackW + 0.018
			continue
		}

		// Place a cluster of 2..6 upright books, optionally ended by a leaning book.
		clusterMax := 2 + rng.Intn(5)
		clusterPlaced := 0
		for i := 0; i < clusterMax && x < rightX-0.034; i++ {
			bt := 0.024 + rng.Float64()*0.028
			if x+bt > rightX {
				break
			}
			bh := availH * (0.56 + rng.Float64()*0.28)
			bd := math.Min(shelfD*0.82, 0.16+rng.Float64()*0.08)
			zPull := (rng.Float64() - 0.5) * 0.022
			if rustic {
				zPull *= 1.8
			}
			bz := frontZ - bd*0.5 - 0.012 + zPull
			mbkcsAddUprightBook(s, [3]float64{x + bt*0.5, shelfY + bh*0.5, bz}, bt, bh, bd, 0, rng)
			x += bt + 0.0025
			clusterPlaced++
		}

		// Add a leaning book at the end of the cluster if space allows.
		leanChance := 0.34
		if rustic {
			leanChance = 0.55
		}
		if clusterPlaced > 0 && rightX-x >= 0.11 && rng.Float64() < leanChance {
			bt := 0.026 + rng.Float64()*0.018
			bh := availH * (0.54 + rng.Float64()*0.24)
			bd := math.Min(shelfD*0.78, 0.16+rng.Float64()*0.06)
			tilt := 0.22 + rng.Float64()*0.18 // leans left onto the cluster (positive rotZ tilts top toward -X)
			sinT, cosT := math.Sin(tilt), math.Cos(tilt)
			// Bottom-most corner height offset so the tilted book rests cleanly on shelfY.
			halfFootY := bh*0.5*cosT + bt*0.5*sinT
			halfFootX := bh*0.5*sinT + bt*0.5*cosT
			cx := x + halfFootX - 0.004
			if cx+halfFootX <= rightX {
				mbkcsAddUprightBook(s, [3]float64{cx, shelfY + halfFootY, frontZ - bd*0.5 - 0.014}, bt, bh, bd, tilt, rng)
				x = cx + halfFootX + 0.015
			}
		}
	}
}

func mbkcsAddUprightBook(s *mbkcsSlots, center [3]float64, thick, height, depth, tiltZ float64, rng *rand.Rand) {
	cover := &s.leatherA
	if rng.Float64() < 0.48 {
		cover = &s.leatherB
	}
	// Recessed cream parchment page block.
	s.parchment.addTiltedBox(
		[3]float64{center[0], center[1], center[2] - 0.003},
		[3]float64{thick * 0.78, height * 0.94, depth * 0.94},
		0, 0, tiltZ,
	)
	// Left & right cover boards + spine wrapper.
	boardT := math.Max(0.0035, thick*0.14)
	offL := mbkcsRotXYZ([3]float64{-thick*0.5 + boardT*0.5, 0, 0}, 0, 0, tiltZ)
	offR := mbkcsRotXYZ([3]float64{thick*0.5 - boardT*0.5, 0, 0}, 0, 0, tiltZ)
	offSpine := mbkcsRotXYZ([3]float64{0, 0, depth*0.5 - 0.004}, 0, 0, tiltZ)
	cover.addTiltedBox(mbkcsAdd3(center, offL), [3]float64{boardT, height, depth}, 0, 0, tiltZ)
	cover.addTiltedBox(mbkcsAdd3(center, offR), [3]float64{boardT, height, depth}, 0, 0, tiltZ)
	cover.addTiltedBox(mbkcsAdd3(center, offSpine), [3]float64{thick, height, 0.009}, 0, 0, tiltZ)

	// Gold spine bands facing +Z.
	bandCount := 2 + rng.Intn(3)
	for i := 0; i < bandCount; i++ {
		t := -0.34 + float64(i)*0.68/float64(bandCount-1)
		offBand := mbkcsRotXYZ([3]float64{0, height * t, depth*0.5 + 0.0015}, 0, 0, tiltZ)
		s.brass.addTiltedBox(mbkcsAdd3(center, offBand), [3]float64{thick + 0.002, 0.0055, 0.004}, 0, 0, tiltZ)
	}
}

func mbkcsAddHorizontalBook(s *mbkcsSlots, center [3]float64, width, thick, depth, rotY float64, rng *rand.Rand) {
	cover := &s.leatherA
	if rng.Float64() < 0.50 {
		cover = &s.leatherB
	}
	s.parchment.addBox(center, [3]float64{width * 0.94, thick * 0.76, depth * 0.92}, rotY)
	boardT := math.Max(0.0035, thick*0.14)
	cover.addBox([3]float64{center[0], center[1] + thick*0.5 - boardT*0.5, center[2]}, [3]float64{width, boardT, depth}, rotY)
	cover.addBox([3]float64{center[0], center[1] - thick*0.5 + boardT*0.5, center[2]}, [3]float64{width, boardT, depth}, rotY)
	spineOff := mbkcsRotXYZ([3]float64{0, 0, depth*0.5 - 0.004}, 0, rotY, 0)
	cover.addBox(mbkcsAdd3(center, spineOff), [3]float64{width, thick, 0.009}, rotY)
	// Gold spine ribs along the front spine face.
	for _, bx := range []float64{-0.28, 0.0, 0.28} {
		ribOff := mbkcsRotXYZ([3]float64{width * bx, 0, depth*0.5 + 0.0015}, 0, rotY, 0)
		s.brass.addBox(mbkcsAdd3(center, ribOff), [3]float64{0.006, thick + 0.002, 0.004}, rotY)
	}
}

// ---------------------------------------------------------------------------
// Curios & Shelf Props (Scrolls, Hourglass, Brass Globe, Candles, Orb, Potions)
// ---------------------------------------------------------------------------

func mbkcsAddScrollBundle(s *mbkcsSlots, base [3]float64, length float64, count int, rng *rand.Rand) {
	r := 0.017
	if count < 2 {
		count = 2
	}
	// Stack scrolls in a neat horizontal pyramid facing +Z.
	placed := 0
	for row := 0; placed < count && row < 2; row++ {
		inRow := count - row*2
		if row == 0 && count >= 3 {
			inRow = (count + 1) / 2
		}
		for col := 0; col < inRow && placed < count; col++ {
			sx := base[0] + (float64(col)-float64(inRow-1)*0.5)*(r*2.15)
			sy := base[1] + r + float64(row)*(r*1.80)
			l := length * (0.88 + rng.Float64()*0.16)
			p0 := [3]float64{sx, sy, base[2] - l*0.5}
			p1 := [3]float64{sx, sy, base[2] + l*0.5}
			s.parchment.addCylinder(p0, p1, r, r, 10, true, true)
			// Wooden scroll dowel ends.
			s.trim.addCylinder([3]float64{sx, sy, base[2] - l*0.5 - 0.012}, [3]float64{sx, sy, base[2] + l*0.5 + 0.012}, r*0.32, r*0.32, 8, true, true)
			// Brass or crimson tie ribbon around center.
			s.brass.addCylinder([3]float64{sx, sy, base[2] - 0.008}, [3]float64{sx, sy, base[2] + 0.008}, r+0.0025, r+0.0025, 10, false, false)
			placed++
		}
	}
}

func mbkcsAddHourglass(s *mbkcsSlots, base [3]float64, height float64) {
	rPlate := height * 0.28
	plateT := 0.010
	// Bottom & top brass end-plates.
	s.brass.addCylinder(base, [3]float64{base[0], base[1] + plateT, base[2]}, rPlate, rPlate*0.95, 12, true, true)
	s.brass.addCylinder([3]float64{base[0], base[1] + height - plateT, base[2]}, [3]float64{base[0], base[1] + height, base[2]}, rPlate*0.95, rPlate, 12, true, true)
	// Three slender brass frame pillars.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		px := base[0] + math.Cos(ang)*rPlate*0.78
		pz := base[2] + math.Sin(ang)*rPlate*0.78
		s.brass.addCylinder([3]float64{px, base[1] + plateT, pz}, [3]float64{px, base[1] + height - plateT, pz}, 0.004, 0.004, 6, true, true)
	}
	// Twin hourglass glass bulbs meeting at narrow waist.
	midY := base[1] + height*0.5
	bulbR := rPlate * 0.60
	s.glass.addLathe([][2]float64{
		{bulbR * 0.72, plateT},
		{bulbR, height * 0.24},
		{bulbR * 0.16, height * 0.50},
		{bulbR, height * 0.76},
		{bulbR * 0.72, height - plateT},
	}, 12, base)
	// Golden sand cone inside bottom bulb.
	s.parchment.addCylinder(
		[3]float64{base[0], base[1] + plateT + 0.002, base[2]},
		[3]float64{base[0], midY - height*0.08, base[2]},
		bulbR*0.64, 0.004, 10, true, true,
	)
}

func mbkcsAddBrassGlobe(s *mbkcsSlots, base [3]float64, height float64) {
	// Turned brass pedestal stand.
	pedH := height * 0.30
	s.brass.addLathe([][2]float64{
		{height * 0.24, 0},
		{height * 0.20, pedH * 0.25},
		{height * 0.06, pedH * 0.55},
		{height * 0.09, pedH * 0.85},
		{height * 0.05, pedH},
	}, 12, base)
	// Meridian cradle ring & sphere globe.
	globeR := height * 0.32
	center := [3]float64{base[0], base[1] + pedH + globeR + 0.008, base[2]}
	s.brass.addTorus(center, globeR+0.010, 0.005, 0.24, 0.30, 0, 18, 6)
	s.brass.addTorus(center, globeR+0.003, 0.004, math.Pi*0.5-0.28, 0, 0, 18, 6)
	s.parchment.addSphere(center, globeR, 14, 10)
}

func mbkcsAddCrystalOrb(s *mbkcsSlots, base [3]float64, height float64) {
	pedH := height * 0.34
	s.brass.addLathe([][2]float64{
		{height * 0.26, 0},
		{height * 0.22, pedH * 0.28},
		{height * 0.08, pedH * 0.65},
		{height * 0.16, pedH},
	}, 12, base)
	orbR := height * 0.31
	center := [3]float64{base[0], base[1] + pedH + orbR*0.92, base[2]}
	// Three brass claw prongs cradling the orb.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		p0 := [3]float64{base[0] + math.Cos(ang)*height*0.14, base[1] + pedH*0.85, base[2] + math.Sin(ang)*height*0.14}
		p1 := [3]float64{center[0] + math.Cos(ang)*orbR*1.02, center[1] - orbR*0.15, center[2] + math.Sin(ang)*orbR*1.02}
		s.brass.addCylinder(p0, p1, 0.006, 0.004, 6, true, true)
	}
	s.glass.addSphere(center, orbR, 14, 10)
	s.accent.addCrystal(center, orbR*0.42, orbR*0.58, 6, 0.4)
}

func mbkcsAddPotionGroup(s *mbkcsSlots, base [3]float64, spanW, maxH float64, glowing bool, rng *rand.Rand) {
	count := 3
	for i := 0; i < count; i++ {
		px := base[0] + (float64(i)-1.0)*(spanW*0.34)
		pz := base[2] + (rng.Float64()-0.5)*0.03
		h := maxH * (0.68 + rng.Float64()*0.30)
		r := math.Min(0.028, spanW*0.14)
		// Bottle body (bulbous lower, tapered neck).
		s.glass.addLathe([][2]float64{
			{r * 0.85, 0},
			{r * 1.05, h * 0.28},
			{r * 0.92, h * 0.56},
			{r * 0.34, h * 0.72},
			{r * 0.36, h * 0.92},
			{r * 0.44, h * 0.98},
		}, 10, [3]float64{px, base[1], pz})
		// Cork stopper.
		s.trim.addCylinder([3]float64{px, base[1] + h*0.95, pz}, [3]float64{px, base[1] + h*1.08, pz}, r*0.28, r*0.34, 8, true, true)
		if glowing {
			s.accent.addSphere([3]float64{px, base[1] + h*0.34, pz}, r*0.72, 10, 8)
		}
	}
}

func mbkcsAddCandleCluster(s *mbkcsSlots, base [3]float64, lit bool, rng *rand.Rand) {
	// Wrought-iron dish saucer.
	s.iron.addCylinder(base, [3]float64{base[0], base[1] + 0.010, base[2]}, 0.056, 0.064, 12, true, true)
	offsets := [3][3]float64{
		{0.0, 0.075 + rng.Float64()*0.025, 0.0},
		{-0.026, 0.048 + rng.Float64()*0.018, 0.014},
		{0.024, 0.036 + rng.Float64()*0.016, -0.012},
	}
	for _, o := range offsets {
		cx := base[0] + o[0]
		cz := base[2] + o[2]
		ch := o[1]
		s.parchment.addCylinder([3]float64{cx, base[1] + 0.010, cz}, [3]float64{cx, base[1] + 0.010 + ch, cz}, 0.013, 0.011, 10, true, true)
		// Melted wax drip bead on the side.
		s.parchment.addSphere([3]float64{cx + 0.011, base[1] + 0.010 + ch*0.65, cz + 0.004}, 0.006, 6, 4)
		if lit {
			s.accent.addCrystal([3]float64{cx, base[1] + 0.010 + ch + 0.016, cz}, 0.007, 0.016, 6, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mbkcsBuilder)
// ---------------------------------------------------------------------------

type mbkcsBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbkcsBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mbkcsNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mbkcsBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mbkcsBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mbkcsBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mbkcsBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func (b *mbkcsBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

func (b *mbkcsBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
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
		rn := mbkcsRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mbkcsRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

// addBeamBetween builds an oriented rectangular timber/iron beam connecting p0 to p1.
func (b *mbkcsBuilder) addBeamBetween(p0, p1 [3]float64, width, depth float64) {
	axis := mbkcsSub3(p1, p0)
	length := mbkcsLen3(axis)
	if length < 1e-6 {
		return
	}
	yDir := mbkcsScale3(axis, 1.0/length)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mbkcsDot3(yDir, ref)) > 0.92 {
		ref = [3]float64{0, 0, 1}
	}
	zDir := mbkcsNorm3(mbkcsCross3(ref, yDir))
	xDir := mbkcsCross3(yDir, zDir)

	hw, hd := width*0.5, depth*0.5
	c0 := [4][3]float64{
		mbkcsAdd3(p0, mbkcsAdd3(mbkcsScale3(xDir, -hw), mbkcsScale3(zDir, -hd))),
		mbkcsAdd3(p0, mbkcsAdd3(mbkcsScale3(xDir, hw), mbkcsScale3(zDir, -hd))),
		mbkcsAdd3(p0, mbkcsAdd3(mbkcsScale3(xDir, hw), mbkcsScale3(zDir, hd))),
		mbkcsAdd3(p0, mbkcsAdd3(mbkcsScale3(xDir, -hw), mbkcsScale3(zDir, hd))),
	}
	c1 := [4][3]float64{
		mbkcsAdd3(p1, mbkcsAdd3(mbkcsScale3(xDir, -hw), mbkcsScale3(zDir, -hd))),
		mbkcsAdd3(p1, mbkcsAdd3(mbkcsScale3(xDir, hw), mbkcsScale3(zDir, -hd))),
		mbkcsAdd3(p1, mbkcsAdd3(mbkcsScale3(xDir, hw), mbkcsScale3(zDir, hd))),
		mbkcsAdd3(p1, mbkcsAdd3(mbkcsScale3(xDir, -hw), mbkcsScale3(zDir, hd))),
	}
	addFace := func(a, c, d, e [3]float64) {
		n := mbkcsFaceNormal(a, c, d)
		ia := b.addVert(a, n, 0, 0)
		ic := b.addVert(c, n, 1, 0)
		id := b.addVert(d, n, 1, 1)
		ie := b.addVert(e, n, 0, 1)
		b.addQuad(ia, ic, id, ie)
	}
	addFace(c0[0], c0[1], c1[1], c1[0])
	addFace(c0[1], c0[2], c1[2], c1[1])
	addFace(c0[2], c0[3], c1[3], c1[2])
	addFace(c0[3], c0[0], c1[0], c1[3])
	addFace(c0[3], c0[2], c0[1], c0[0])
	addFace(c1[0], c1[1], c1[2], c1[3])
}

func (b *mbkcsBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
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

func (b *mbkcsBuilder) addCrystal(center [3]float64, radius, halfHeight float64, sides int, rotY float64) {
	if sides < 4 {
		sides = 4
	}
	top := [3]float64{center[0], center[1] + halfHeight, center[2]}
	bot := [3]float64{center[0], center[1] - halfHeight, center[2]}
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + float64(i)*2.0*math.Pi/float64(sides)
		ring[i] = [3]float64{
			center[0] + math.Cos(ang)*radius,
			center[1],
			center[2] + math.Sin(ang)*radius,
		}
	}
	for i := 0; i < sides; i++ {
		p0 := ring[i]
		p1 := ring[(i+1)%sides]
		nTop := mbkcsFaceNormal(top, p1, p0)
		vt := b.addVert(top, nTop, 0.5, 1)
		v1 := b.addVert(p1, nTop, 1, 0.5)
		v0 := b.addVert(p0, nTop, 0, 0.5)
		b.addTri(vt, v1, v0)

		nBot := mbkcsFaceNormal(bot, p0, p1)
		vb := b.addVert(bot, nBot, 0.5, 0)
		b0 := b.addVert(p0, nBot, 0, 0.5)
		b1 := b.addVert(p1, nBot, 1, 0.5)
		b.addTri(vb, b0, b1)
	}
}

func (b *mbkcsBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mbkcsSub3(p1, p0)
	length := mbkcsLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mbkcsScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mbkcsDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mbkcsNorm3(mbkcsCross3(ref, up))
	vAxis := mbkcsCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mbkcsAdd3(mbkcsScale3(uAxis, ca), mbkcsScale3(vAxis, sa))
		n := mbkcsNorm3(mbkcsAdd3(radDir, mbkcsScale3(up, slope)))
		q0 := mbkcsAdd3(p0, mbkcsScale3(radDir, r0))
		q1 := mbkcsAdd3(p1, mbkcsScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mbkcsScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mbkcsAdd3(mbkcsScale3(uAxis, ca), mbkcsScale3(vAxis, sa))
			b.addVert(mbkcsAdd3(p0, mbkcsScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mbkcsAdd3(mbkcsScale3(uAxis, ca), mbkcsScale3(vAxis, sa))
			b.addVert(mbkcsAdd3(p1, mbkcsScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mbkcsBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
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
			if mbkcsLen3(n) < 1e-7 {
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

func (b *mbkcsBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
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
			rp := mbkcsRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mbkcsRotXYZ(ln, tiltX, tiltY, tiltZ)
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

func (b *mbkcsBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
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

func mbkcsRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mbkcsAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbkcsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbkcsScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbkcsDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbkcsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbkcsLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbkcsNorm3(a [3]float64) [3]float64 {
	l := mbkcsLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbkcsFaceNormal(a, b, c [3]float64) [3]float64 {
	return mbkcsNorm3(mbkcsCross3(mbkcsSub3(b, a), mbkcsSub3(c, a)))
}

func mbkcsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
