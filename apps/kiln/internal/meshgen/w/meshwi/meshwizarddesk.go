package meshwi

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
	mwzdDefaultStyle = "archmage"
	mwzdDefaultProps = true
	mwzdDefaultGlow  = true
	mwzdDefaultSeed  = int64(1)

	mwzdMinWidth  = 0.60
	mwzdMaxWidth  = 4.00
	mwzdMinDepth  = 0.45
	mwzdMaxDepth  = 3.00
	mwzdMinHeight = 0.50
	mwzdMaxHeight = 1.60
)

var MeshwizarddeskCommand = &clikit.Command{
	Name:    "meshwizarddesk",
	Summary: "Generate procedural fantasy archmage study writing desk, astrologer's scroll table, and dark enchanter's lectern desk GLBs",
	Define:  mwzdDefine,
}

type mwzdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Glow   bool
	Seed   int64
}

type mwzdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwzdResult struct {
	clikit.Result
	mwzdReport
}

func mwzdStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "astrologer":
		return 1.80, 0.96, 0.80
	case "enchanter":
		return 1.48, 0.82, 0.84
	default: // archmage
		return 1.62, 0.86, 0.78
	}
}

func mwzdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwzdDefaultStyle, "desk `style`: archmage, astrologer, or enchanter")
	fs.Float64Var(&width, "width", 0, "overall desk `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall desk `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "desktop working `height` in meters (0 = style default)")
	fs.BoolVar(&props, "props", mwzdDefaultProps, "include tabletop arcane props (tomes, scrolls, orb, instruments, candles)")
	fs.BoolVar(&glow, "lit", mwzdDefaultGlow, "enable emissive crystal orb, rune inlay, soul-gem, and candlelight glow")
	fs.Int64Var(&seed, "seed", mwzdDefaultSeed, "deterministic PRNG `seed` for prop jitter, book stacks, and scroll angles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wizarddesk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wizarddesk needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "archmage", "astrologer", "enchanter":
		default:
			return clikit.Usagef("-style must be archmage, astrologer, or enchanter, got %q", style)
		}

		defW, defD, defH := mwzdStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mwzdMinWidth || width > mwzdMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mwzdMinWidth, mwzdMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mwzdMinDepth || depth > mwzdMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mwzdMinDepth, mwzdMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mwzdMinHeight || height > mwzdMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mwzdMinHeight, mwzdMaxHeight, height)
		}

		opts := mwzdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Glow:   glow,
			Seed:   seed,
		}

		rep, err := mwzdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwzdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwizarddesk"},
			mwzdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, props=%t, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Props, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mwzdSlots groups the 8 PBR material buckets for a wizard study desk.
type mwzdSlots struct {
	wood      mwzdBuilder // primary aged dark walnut, cedar-oak, or blackened gothic oak
	trim      mwzdBuilder // carved moulding, drawer fronts, hutch cornice, turned accents
	leather   mwzdBuilder // crimson/emerald/plum leather bookbindings and writing blotter
	parchment mwzdBuilder // cream vellum grimoire pages, scrolls, star charts, wax pillars
	brass     mwzdBuilder // burnished brass pulls, bookstand, armillary, telescope, claw mount
	iron      mwzdBuilder // dark wrought-iron straps, gothic brackets, candelabrum, inkwell
	crystal   mwzdBuilder // glowing sapphire orb, starlight lens/sand, violet soul-gem & rune strip
	flame     mwzdBuilder // warm golden candle flames and luminescent potion cores
}

func mwzdBuild(opts mwzdOptions) (*scenemodel.Built, mwzdReport, error) {
	if opts.Width < mwzdMinWidth || opts.Width > mwzdMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: width must be in [%.2f, %.2f]", mwzdMinWidth, mwzdMaxWidth)
	}
	if opts.Depth < mwzdMinDepth || opts.Depth > mwzdMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: depth must be in [%.2f, %.2f]", mwzdMinDepth, mwzdMaxDepth)
	}
	if opts.Height < mwzdMinHeight || opts.Height > mwzdMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: height must be in [%.2f, %.2f]", mwzdMinHeight, mwzdMaxHeight)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mwzdSlots

	switch opts.Style {
	case "archmage":
		mwzdBuildArchmage(&s, opts, rng)
	case "astrologer":
		mwzdBuildAstrologer(&s, opts, rng)
	case "enchanter":
		mwzdBuildEnchanter(&s, opts, rng)
	default:
		return nil, mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: unknown style %q", opts.Style)
	}

	builders := []*mwzdBuilder{&s.wood, &s.trim, &s.leather, &s.parchment, &s.brass, &s.iron, &s.crystal, &s.flame}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mwzdReport{}, errors.New("gen mesh wizarddesk: generated empty geometry")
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

	mats := mwzdMaterials(opts.Style, opts.Glow)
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

	nodeName := "wizarddesk_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: attach node: %w", err)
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

	rep := mwzdReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Props:     opts.Props,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwzdCleanVec3(bMin),
		BoundsMax: mwzdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwzdWriteGLB(outPath string, opts mwzdOptions) (mwzdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwzdReport{}, errors.New("gen mesh wizarddesk: output path is required")
	}

	built, rep, err := mwzdBuild(opts)
	if err != nil {
		return mwzdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: mkdir: %w", err)
	}
	if err := mwzdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwzdReport{}, fmt.Errorf("gen mesh wizarddesk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwzdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwizarddesk-*.tmp")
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

// mwzdMaterials returns the 8 PBR materials ordered as:
// [0] wood, [1] trim, [2] leather, [3] parchment, [4] brass, [5] iron, [6] crystal, [7] flame.
func mwzdMaterials(style string, glow bool) [8]scenemodel.Material {
	woodCol := math3d.Vec4{X: 0.22, Y: 0.12, Z: 0.07, W: 1} // aged dark walnut
	woodRough := float32(0.48)
	trimCol := math3d.Vec4{X: 0.16, Y: 0.08, Z: 0.05, W: 1}
	trimRough := float32(0.36)

	leatherCol := math3d.Vec4{X: 0.38, Y: 0.08, Z: 0.09, W: 1} // crimson leather
	parchCol := math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.68, W: 1}   // cream parchment
	brassCol := math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.24, W: 1}   // burnished brass
	ironCol := math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1}    // dark wrought iron

	crystalCol := math3d.Vec4{X: 0.22, Y: 0.72, Z: 0.96, W: 1} // sapphire orb
	crystalEm := math3d.Vec3{X: 0.45, Y: 1.55, Z: 2.30}

	flameCol := math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.28, W: 1} // warm candlelight
	flameEm := math3d.Vec3{X: 2.40, Y: 1.45, Z: 0.35}

	switch style {
	case "astrologer":
		woodCol = math3d.Vec4{X: 0.30, Y: 0.18, Z: 0.10, W: 1}    // warm oiled cedar-oak
		trimCol = math3d.Vec4{X: 0.20, Y: 0.11, Z: 0.06, W: 1}    // darker oak moulding
		leatherCol = math3d.Vec4{X: 0.09, Y: 0.28, Z: 0.20, W: 1} // emerald scholar leather
		brassCol = math3d.Vec4{X: 0.85, Y: 0.68, Z: 0.28, W: 1}   // bright celestial brass
		crystalCol = math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.42, W: 1} // starlight gold glass
		crystalEm = math3d.Vec3{X: 1.85, Y: 1.45, Z: 0.45}
	case "enchanter":
		woodCol = math3d.Vec4{X: 0.11, Y: 0.08, Z: 0.09, W: 1} // gothic blackened dark oak
		woodRough = 0.54
		trimCol = math3d.Vec4{X: 0.08, Y: 0.06, Z: 0.07, W: 1}
		leatherCol = math3d.Vec4{X: 0.24, Y: 0.09, Z: 0.22, W: 1} // deep plum grimoire leather
		parchCol = math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.62, W: 1}   // aged vellum
		brassCol = math3d.Vec4{X: 0.66, Y: 0.52, Z: 0.24, W: 1}   // antique tarnished brass
		ironCol = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1}    // forged black iron
		crystalCol = math3d.Vec4{X: 0.68, Y: 0.24, Z: 0.96, W: 1} // arcane violet soul-gem / runes
		crystalEm = math3d.Vec3{X: 1.45, Y: 0.40, Z: 2.40}
		flameCol = math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.25, W: 1}
		flameEm = math3d.Vec3{X: 2.20, Y: 1.30, Z: 0.30}
	}

	if !glow {
		crystalEm = math3d.Vec3{}
		flameEm = math3d.Vec3{}
	}

	return [8]scenemodel.Material{
		{Name: "desk_wood", BaseColor: woodCol, Metallic: 0.04, Roughness: woodRough},
		{Name: "desk_wood_trim", BaseColor: trimCol, Metallic: 0.05, Roughness: trimRough},
		{Name: "desk_leather", BaseColor: leatherCol, Metallic: 0.04, Roughness: 0.58},
		{Name: "desk_parchment", BaseColor: parchCol, Metallic: 0.0, Roughness: 0.80},
		{Name: "desk_brass", BaseColor: brassCol, Metallic: 0.88, Roughness: 0.26},
		{Name: "desk_iron", BaseColor: ironCol, Metallic: 0.84, Roughness: 0.42},
		{Name: "desk_crystal", BaseColor: crystalCol, Metallic: 0.12, Roughness: 0.14, Emissive: crystalEm},
		{Name: "desk_candlelight", BaseColor: flameCol, Metallic: 0.02, Roughness: 0.22, Emissive: flameEm},
	}
}

// ---------------------------------------------------------------------------
// Style 1: Archmage Study Writing Desk
// ---------------------------------------------------------------------------

func mwzdBuildArchmage(s *mwzdSlots, opts mwzdOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	topThick := 0.055
	deskTopY := H
	underTopY := H - topThick

	// Desktop main slab with stepped bevelled cornice rim.
	s.wood.addBox([3]float64{0, deskTopY - topThick*0.5, 0}, [3]float64{W, topThick, D}, 0)
	s.trim.addBox([3]float64{0, deskTopY - topThick - 0.012, 0}, [3]float64{W - 0.03, 0.024, D - 0.03}, 0)
	// Moulded edge strips along front, back, left, right.
	rimH := 0.022
	s.trim.addBox([3]float64{0, deskTopY - rimH*0.5, D*0.5 + 0.008}, [3]float64{W + 0.022, rimH, 0.016}, 0)
	s.trim.addBox([3]float64{0, deskTopY - rimH*0.5, -D*0.5 - 0.008}, [3]float64{W + 0.022, rimH, 0.016}, 0)
	s.trim.addBox([3]float64{-W*0.5 - 0.008, deskTopY - rimH*0.5, 0}, [3]float64{0.016, rimH, D + 0.022}, 0)
	s.trim.addBox([3]float64{W*0.5 + 0.008, deskTopY - rimH*0.5, 0}, [3]float64{0.016, rimH, D + 0.022}, 0)

	// Inset crimson leather writing blotter with brass corner guards.
	blotterW := W * 0.48
	blotterD := D * 0.56
	blotterZ := D * 0.14
	s.leather.addBox([3]float64{0, deskTopY + 0.004, blotterZ}, [3]float64{blotterW, 0.008, blotterD}, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (blotterW*0.5 - 0.018)
			cz := blotterZ + sz*(blotterD*0.5-0.018)
			s.brass.addBox([3]float64{cx, deskTopY + 0.009, cz}, [3]float64{0.040, 0.004, 0.040}, 0)
		}
	}

	// Left and right 3-drawer walnut pedestals resting on carved bun feet.
	pedW := W * 0.24
	if pedW > 0.42 {
		pedW = 0.42
	}
	pedD := D - 0.10
	footH := 0.085
	pedBodyH := underTopY - footH - 0.012
	pedCenterY := footH + pedBodyH*0.5

	footProfile := [][2]float64{
		{0.001, 0.00},
		{0.032, 0.005},
		{0.042, 0.030},
		{0.036, 0.058},
		{0.024, 0.074},
		{0.034, 0.085},
	}

	for _, side := range []float64{-1, 1} {
		px := side * (W*0.5 - pedW*0.5 - 0.045)
		// Main cabinet carcass + plinth base.
		s.wood.addBox([3]float64{px, pedCenterY, 0}, [3]float64{pedW, pedBodyH, pedD}, 0)
		s.trim.addBox([3]float64{px, footH + 0.016, 0}, [3]float64{pedW + 0.024, 0.032, pedD + 0.024}, 0)

		// Carved bun feet with brass claw caps.
		for _, fx := range []float64{-1, 1} {
			for _, fz := range []float64{-1, 1} {
				fc := [3]float64{px + fx*(pedW*0.5-0.04), 0, fz * (pedD*0.5 - 0.045)}
				s.trim.addLathe(footProfile, 12, fc)
				s.brass.addCylinder(
					[3]float64{fc[0], 0.0, fc[2]},
					[3]float64{fc[0], 0.018, fc[2]},
					0.035, 0.038, 12, true, true,
				)
			}
		}

		// Three stacked drawer fronts with bevelled trim and brass ring pulls.
		usableH := pedBodyH - 0.06
		drawerH := usableH/3.0 - 0.014
		for dIdx := 0; dIdx < 3; dIdx++ {
			dy := footH + 0.045 + (float64(dIdx)+0.5)*(usableH/3.0)
			dz := pedD*0.5 + 0.010
			s.trim.addBox([3]float64{px, dy, dz}, [3]float64{pedW - 0.04, drawerH, 0.018}, 0)
			// Brass backplate & drop ring pull.
			s.brass.addBox([3]float64{px, dy, dz + 0.011}, [3]float64{0.065, 0.024, 0.006}, 0)
			s.brass.addTorus([3]float64{px, dy - 0.010, dz + 0.019}, 0.016, 0.0038, math.Pi*0.5, 0, 0, 14, 8)
		}

		// Wrought-iron corner straps on cabinet sides.
		s.iron.addBox([3]float64{px + side*(pedW*0.5+0.004), underTopY - 0.055, pedD*0.5 - 0.06}, [3]float64{0.008, 0.028, 0.11}, 0)
		s.iron.addBox([3]float64{px + side*(pedW*0.5+0.004), footH + 0.065, pedD*0.5 - 0.06}, [3]float64{0.008, 0.028, 0.11}, 0)
	}

	// Center knee-well shallow drawer and carved modesty back panel.
	kneeW := W - 2*pedW - 0.09
	if kneeW > 0.20 {
		centerDrawerH := 0.095
		s.wood.addBox([3]float64{0, underTopY - centerDrawerH*0.5 - 0.012, 0}, [3]float64{kneeW, centerDrawerH, pedD - 0.04}, 0)
		s.trim.addBox([3]float64{0, underTopY - centerDrawerH*0.5 - 0.012, (pedD-0.04)*0.5 + 0.010}, [3]float64{kneeW - 0.05, centerDrawerH - 0.022, 0.018}, 0)
		s.brass.addSphere([3]float64{-kneeW * 0.22, underTopY - centerDrawerH*0.5 - 0.012, (pedD-0.04)*0.5 + 0.026}, 0.012, 10, 8)
		s.brass.addSphere([3]float64{kneeW * 0.22, underTopY - centerDrawerH*0.5 - 0.012, (pedD-0.04)*0.5 + 0.026}, 0.012, 10, 8)
		// Back modesty panel spanning knee-well.
		s.wood.addBox([3]float64{0, footH + pedBodyH*0.55, -pedD*0.5 + 0.02}, [3]float64{kneeW + 0.04, pedBodyH * 0.82, 0.026}, 0)
	}

	// Upper Hutch: Pigeonhole scroll cubbies along back edge (-Z).
	hutchW := W - 0.08
	hutchD := math.Min(0.24, D*0.30)
	hutchH := 0.34
	hutchZ := -D*0.5 + hutchD*0.5 + 0.015

	// Backboard, bottom sill, top shelf, and crown cornice.
	s.wood.addBox([3]float64{0, deskTopY + hutchH*0.5, hutchZ - hutchD*0.5 + 0.012}, [3]float64{hutchW, hutchH, 0.022}, 0)
	s.wood.addBox([3]float64{0, deskTopY + hutchH - 0.014, hutchZ}, [3]float64{hutchW + 0.02, 0.024, hutchD + 0.02}, 0)
	s.trim.addBox([3]float64{0, deskTopY + hutchH + 0.012, hutchZ}, [3]float64{hutchW + 0.055, 0.028, hutchD + 0.045}, 0)
	// Side cheeks of hutch.
	for _, side := range []float64{-1, 1} {
		s.wood.addBox([3]float64{side * (hutchW*0.5 - 0.014), deskTopY + hutchH*0.5, hutchZ}, [3]float64{0.026, hutchH, hutchD}, 0)
		// Decorative brass finial atop each corner of the hutch.
		s.brass.addCylinder(
			[3]float64{side * (hutchW*0.5 - 0.01), deskTopY + hutchH + 0.026, hutchZ + hutchD*0.35},
			[3]float64{side * (hutchW*0.5 - 0.01), deskTopY + hutchH + 0.075, hutchZ + hutchD*0.35},
			0.014, 0.005, 10, true, true,
		)
		s.brass.addSphere([3]float64{side * (hutchW*0.5 - 0.01), deskTopY + hutchH + 0.082, hutchZ + hutchD*0.35}, 0.013, 10, 8)
	}

	// Horizontal mid-shelf & vertical pigeonhole dividers (5 cubbies).
	midShelfY := deskTopY + hutchH*0.46
	s.wood.addBox([3]float64{0, midShelfY, hutchZ + 0.005}, [3]float64{hutchW - 0.04, 0.016, hutchD - 0.02}, 0)
	numCubbies := 5
	cubbySpan := (hutchW - 0.06) / float64(numCubbies)
	for i := 1; i < numCubbies; i++ {
		dx := -hutchW*0.5 + 0.03 + float64(i)*cubbySpan
		s.wood.addBox([3]float64{dx, deskTopY + hutchH*0.5, hutchZ + 0.005}, [3]float64{0.016, hutchH - 0.03, hutchD - 0.025}, 0)
	}
	// Small apothecary drawers in the bottom-left and bottom-right cubbies.
	for _, side := range []float64{-1, 1} {
		cx := side * (hutchW*0.5 - 0.03 - cubbySpan*0.5)
		dh := hutchH*0.46 - 0.024
		s.trim.addBox([3]float64{cx, deskTopY + dh*0.5 + 0.004, hutchZ + 0.01}, [3]float64{cubbySpan - 0.022, dh, hutchD - 0.035}, 0)
		s.brass.addSphere([3]float64{cx, deskTopY + dh*0.5 + 0.004, hutchZ + hutchD*0.5 + 0.006}, 0.009, 10, 8)
	}

	if !opts.Props {
		return
	}

	// Rolled parchment scrolls tucked into upper pigeonhole cubbies.
	for c := 0; c < numCubbies; c++ {
		cx := -hutchW*0.5 + 0.03 + (float64(c)+0.5)*cubbySpan
		count := 2 + (c % 2)
		for k := 0; k < count; k++ {
			sx := cx + (float64(k)-float64(count-1)*0.5)*0.042 + (rng.Float64()-0.5)*0.012
			sy := midShelfY + 0.024 + float64(k%2)*0.018
			mwzdAddScroll(s, [3]float64{sx, sy, hutchZ + 0.03}, hutchD*0.92, 0.016+rng.Float64()*0.004, 0, (rng.Float64()-0.5)*0.12)
		}
	}

	// 1. Open Illuminated Grimoire on Brass Bookstand (center-left of blotter).
	mwzdAddOpenGrimoireOnStand(s, [3]float64{-W * 0.08, deskTopY + 0.008, blotterZ - 0.02}, 0.14+(rng.Float64()-0.5)*0.08, 0.36, 0.26)

	// 2. Glowing Crystal Orb on Claw Mount (front-right).
	orbPos := [3]float64{W * 0.32, deskTopY, D * 0.14}
	mwzdAddCrystalOrbClawMount(s, orbPos, 0.078)

	// 3. Stacked Leather-Bound Tomes (left wing & atop hutch).
	mwzdAddBookStack(s, [3]float64{-W * 0.36, deskTopY, D * 0.18}, 3, 0.24, 0.18, rng)
	mwzdAddBookStack(s, [3]float64{W * 0.26, deskTopY + hutchH + 0.026, hutchZ}, 2, 0.22, 0.16, rng)

	// 4. Brass Candleholder with Melted Wax & Glowing Flame (left-back & hutch-left).
	mwzdAddCandleHolder(s, [3]float64{-W * 0.38, deskTopY, -D*0.08 + (rng.Float64()-0.5)*0.03}, 0.15)
	mwzdAddCandleHolder(s, [3]float64{-W * 0.30, deskTopY + hutchH + 0.026, hutchZ + 0.01}, 0.12)

	// 5. Quill & Inkwell (right side of blotter).
	mwzdAddInkwellAndQuill(s, [3]float64{W * 0.17, deskTopY + 0.008, blotterZ + 0.06}, rng.Float64()*0.4)
}

// ---------------------------------------------------------------------------
// Style 2: Astrologer's Celestial Drafting & Scroll Table
// ---------------------------------------------------------------------------

func mwzdBuildAstrologer(s *mwzdSlots, opts mwzdOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	topThick := 0.048
	deskTopY := H
	underTopY := H - topThick

	// Main flat cedar-oak tabletop with brass edge inlay.
	s.wood.addBox([3]float64{0, deskTopY - topThick*0.5, 0}, [3]float64{W, topThick, D}, 0)
	s.trim.addBox([3]float64{0, deskTopY - topThick - 0.014, 0}, [3]float64{W - 0.04, 0.028, D - 0.04}, 0)

	// Under-desk apron and two wide shallow star-chart drawers.
	apronH := 0.115
	s.wood.addBox([3]float64{0, underTopY - apronH*0.5 - 0.014, 0}, [3]float64{W - 0.14, apronH, D - 0.14}, 0)
	drawerW := (W - 0.24) * 0.48
	for _, side := range []float64{-1, 1} {
		dx := side * (drawerW*0.5 + 0.02)
		dz := (D-0.14)*0.5 + 0.010
		dy := underTopY - apronH*0.5 - 0.014
		s.trim.addBox([3]float64{dx, dy, dz}, [3]float64{drawerW, apronH - 0.024, 0.016}, 0)
		// Brass cup pulls.
		s.brass.addBox([3]float64{dx, dy, dz + 0.012}, [3]float64{0.085, 0.024, 0.016}, 0)
	}

	// Four turned scholar trestle legs with H-stretcher and wrought-iron diagonal braces.
	legX := W*0.5 - 0.11
	legZ := D*0.5 - 0.10
	legH := underTopY - 0.014
	legProfile := [][2]float64{
		{0.001, 0.00},
		{0.028, 0.01},
		{0.036, 0.06},
		{0.025, 0.14},
		{0.038, 0.22},
		{0.030, 0.34},
		{0.034, legH * 0.65},
		{0.042, legH * 0.84},
		{0.038, legH},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lc := [3]float64{sx * legX, 0, sz * legZ}
			s.wood.addLathe(legProfile, 12, lc)
			// Brass foot ferrule.
			s.brass.addCylinder([3]float64{lc[0], 0, lc[2]}, [3]float64{lc[0], 0.045, lc[2]}, 0.030, 0.035, 12, true, true)
		}
		// Side lower stretcher connecting front & back leg.
		s.trim.addBox([3]float64{sx * legX, 0.18, 0}, [3]float64{0.048, 0.048, legZ * 2.0}, 0)
		// Wrought-iron diagonal tension brace from lower stretcher up to apron.
		s.iron.addCylinder(
			[3]float64{sx * legX, 0.19, 0},
			[3]float64{sx * (legX - 0.24), legH - 0.08, 0},
			0.010, 0.010, 8, true, true,
		)
	}
	// Long central stretcher beam linking left & right trestles.
	s.trim.addBox([3]float64{0, 0.18, -legZ * 0.18}, [3]float64{legX * 2.0, 0.052, 0.056}, 0)

	// Central Tilted Celestial Drafting Board (angled ~14 deg toward scholar).
	boardW := W * 0.46
	boardD := D * 0.66
	tilt := 0.24 // radians (~13.7 deg)
	boardCenter := [3]float64{-W * 0.03, deskTopY + 0.075, D * 0.04}
	// Hinged rear prop struts supporting the tilted drafting board.
	for _, sx := range []float64{-1, 1} {
		s.brass.addCylinder(
			[3]float64{boardCenter[0] + sx*(boardW*0.36), deskTopY, boardCenter[2] - boardD*0.36},
			[3]float64{boardCenter[0] + sx*(boardW*0.36), deskTopY + 0.145, boardCenter[2] - boardD*0.36},
			0.008, 0.008, 8, true, true,
		)
	}
	// Tilted oak drafting board + emerald leather backing + cream celestial parchment chart.
	s.trim.addTiltedBox(boardCenter, [3]float64{boardW, 0.024, boardD}, tilt, 0, 0)
	s.leather.addTiltedBox(
		[3]float64{boardCenter[0], boardCenter[1] + 0.015*math.Cos(tilt), boardCenter[2] + 0.015*math.Sin(tilt)},
		[3]float64{boardW - 0.04, 0.006, boardD - 0.04},
		tilt, 0, 0,
	)
	chartC := [3]float64{boardCenter[0], boardCenter[1] + 0.021*math.Cos(tilt), boardCenter[2] + 0.021*math.Sin(tilt)}
	s.parchment.addTiltedBox(chartC, [3]float64{boardW - 0.09, 0.004, boardD - 0.10}, tilt, 0, 0)
	// Lower pencil/chart retainer ledge.
	lipOffsetZ := boardD*0.5*math.Cos(tilt) - 0.01
	lipOffsetY := -boardD*0.5*math.Sin(tilt) + 0.022
	s.trim.addTiltedBox([3]float64{boardCenter[0], boardCenter[1] + lipOffsetY, boardCenter[2] + lipOffsetZ}, [3]float64{boardW, 0.026, 0.022}, tilt, 0, 0)
	// Brass astrolabe calibration ring inlaid on the star chart & corner paperweights.
	s.brass.addTorus([3]float64{chartC[0], chartC[1] + 0.004, chartC[2]}, math.Min(boardW, boardD)*0.22, 0.0035, tilt, 0, 0, 24, 6)
	for _, sx := range []float64{-1, 1} {
		wx := chartC[0] + sx*(boardW*0.36)
		wy := chartC[1] + (boardD*0.32)*math.Sin(tilt) + 0.012
		wz := chartC[2] - (boardD*0.32)*math.Cos(tilt)
		s.brass.addCylinder([3]float64{wx, wy - 0.01, wz}, [3]float64{wx, wy + 0.012, wz}, 0.018, 0.016, 12, true, true)
	}

	// Side Scroll Rack mounted on the left side of the desk.
	rackW := 0.24
	rackD := D * 0.62
	rackH := 0.22
	rackX := -W*0.5 + rackW*0.5 + 0.03
	rackZ := -D * 0.08
	s.wood.addBox([3]float64{rackX, deskTopY + 0.012, rackZ}, [3]float64{rackW, 0.024, rackD}, 0)
	for _, sz := range []float64{-1, 1} {
		s.wood.addBox([3]float64{rackX, deskTopY + rackH*0.5, rackZ + sz*(rackD*0.5-0.012)}, [3]float64{rackW, rackH, 0.020}, 0)
	}
	// Wrought-iron horizontal retainer bars on scroll rack.
	for _, barY := range []float64{0.09, 0.17} {
		s.iron.addCylinder(
			[3]float64{rackX + rackW*0.42, deskTopY + barY, rackZ - rackD*0.48},
			[3]float64{rackX + rackW*0.42, deskTopY + barY, rackZ + rackD*0.48},
			0.006, 0.006, 8, true, true,
		)
	}

	if !opts.Props {
		return
	}

	// 1. Rolled Parchment Scrolls stacked in side rack (5 scrolls).
	for i := 0; i < 5; i++ {
		row := i / 3
		col := i % 3
		sy := deskTopY + 0.044 + float64(row)*0.048
		sz := rackZ - rackD*0.26 + float64(col)*0.075 + float64(row)*0.03 + (rng.Float64()-0.5)*0.01
		mwzdAddScroll(s, [3]float64{rackX + (rng.Float64()-0.5)*0.02, sy, sz}, 0.32, 0.019+rng.Float64()*0.004, math.Pi*0.5, (rng.Float64()-0.5)*0.10)
	}

	// 2. Brass Armillary Sphere (back-right corner).
	mwzdAddArmillarySphere(s, [3]float64{W * 0.34, deskTopY, -D * 0.24}, 0.145, rng)

	// 3. Brass Refractor Telescope on Y-cradle (right wing).
	mwzdAddBrassTelescope(s, [3]float64{W * 0.33, deskTopY, D * 0.20}, -0.35+(rng.Float64()-0.5)*0.16)

	// 4. Hourglass with glowing starlight sand (back-center-left).
	mwzdAddHourglass(s, [3]float64{-W * 0.16, deskTopY, -D * 0.36}, 0.18)

	// 5. Star-Atlas Book Stack & Brass Candleholder (front-left corner).
	mwzdAddBookStack(s, [3]float64{-W * 0.36, deskTopY, D * 0.30}, 2, 0.22, 0.16, rng)
	mwzdAddCandleHolder(s, [3]float64{W * 0.12, deskTopY, -D * 0.36}, 0.14)
}

// ---------------------------------------------------------------------------
// Style 3: Dark Enchanter's Gothic Lectern Desk
// ---------------------------------------------------------------------------

func mwzdBuildEnchanter(s *mwzdSlots, opts mwzdOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	topThick := 0.062
	deskTopY := H
	underTopY := H - topThick

	// Heavy chamfered gothic dark-oak desktop with stepped apron.
	s.wood.addBox([3]float64{0, deskTopY - topThick*0.5, 0}, [3]float64{W, topThick, D}, 0)
	s.trim.addBox([3]float64{0, deskTopY - topThick - 0.018, 0}, [3]float64{W - 0.06, 0.036, D - 0.06}, 0)

	// Glowing Arcane Rune Inlay Strip recessed along desktop front, sides, and lectern lip.
	runeY := deskTopY + 0.0025
	s.crystal.addBox([3]float64{0, runeY, D*0.5 - 0.038}, [3]float64{W - 0.14, 0.005, 0.014}, 0)
	s.crystal.addBox([3]float64{-W*0.5 + 0.042, runeY, 0}, [3]float64{0.014, 0.005, D - 0.14}, 0)
	s.crystal.addBox([3]float64{W*0.5 - 0.042, runeY, 0}, [3]float64{0.014, 0.005, D - 0.14}, 0)
	// Small glowing rune sigil nodes along the front strip.
	for i := -3; i <= 3; i++ {
		rx := float64(i) * (W * 0.12)
		s.crystal.addBox([3]float64{rx, runeY + 0.001, D*0.5 - 0.038}, [3]float64{0.022, 0.005, 0.022}, math.Pi*0.25)
	}

	// Heavy Gothic Buttress Legs (left & right end-frames) with wrought-iron straps & pointed arch braces.
	legW := 0.085
	legX := W*0.5 - 0.12
	legZ := D*0.5 - 0.10
	legH := underTopY - 0.018
	for _, sx := range []float64{-1, 1} {
		// Lower sleigh foot bar.
		s.trim.addBox([3]float64{sx * legX, 0.035, 0}, [3]float64{legW + 0.03, 0.070, D - 0.06}, 0)
		// Front & rear gothic pier columns.
		for _, sz := range []float64{-1, 1} {
			s.wood.addBox([3]float64{sx * legX, 0.07 + (legH-0.07)*0.5, sz * legZ}, [3]float64{legW, legH - 0.07, legW}, 0)
			// Wrought-iron collar bands & corner straps.
			s.iron.addBox([3]float64{sx * legX, 0.12, sz * legZ}, [3]float64{legW + 0.012, 0.026, legW + 0.012}, 0)
			s.iron.addBox([3]float64{sx * legX, legH - 0.05, sz * legZ}, [3]float64{legW + 0.012, 0.026, legW + 0.012}, 0)
		}
		// Gothic pointed iron arch rib between front & back piers.
		s.iron.addArchRib(
			[3]float64{sx * legX, legH * 0.48, -legZ + 0.04},
			[3]float64{sx * legX, legH * 0.48, legZ - 0.04},
			0.18, 0.014, 10,
		)
	}

	// Heavy lower grimoire stretcher shelf spanning between legs.
	shelfY := 0.20
	s.wood.addBox([3]float64{0, shelfY, -D * 0.04}, [3]float64{legX*2.0 - legW, 0.036, D * 0.56}, 0)
	// Rear gothic iron lattice panel.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (legX * 0.36)
		s.iron.addCylinder([3]float64{bx, shelfY + 0.02, -legZ}, [3]float64{bx, legH, -legZ}, 0.009, 0.009, 8, true, true)
	}

	// Raised Gothic Back Iron Crest & Side Battlement Rails.
	crestH := 0.24
	s.iron.addBox([3]float64{0, deskTopY + crestH*0.5, -D*0.5 + 0.024}, [3]float64{W - 0.08, 0.016, 0.016}, 0)
	s.iron.addBox([3]float64{0, deskTopY + crestH, -D*0.5 + 0.024}, [3]float64{W - 0.08, 0.018, 0.018}, 0)
	numPickets := 9
	for i := 0; i < numPickets; i++ {
		t := float64(i)/float64(numPickets-1) - 0.5
		px := t * (W - 0.14)
		pH := crestH + 0.045
		if i == 0 || i == numPickets-1 || i == numPickets/2 {
			pH += 0.04
		}
		s.iron.addCylinder([3]float64{px, deskTopY, -D*0.5 + 0.024}, [3]float64{px, deskTopY + pH, -D*0.5 + 0.024}, 0.008, 0.004, 8, true, true)
		s.iron.addCrystal([3]float64{px, deskTopY + pH + 0.016, -D*0.5 + 0.024}, 0.012, 0.022, 4, 0)
	}
	// Side dark-oak gallery rims with iron studs.
	for _, side := range []float64{-1, 1} {
		s.trim.addBox([3]float64{side * (W*0.5 - 0.018), deskTopY + 0.032, -D * 0.05}, [3]float64{0.028, 0.064, D * 0.84}, 0)
		s.iron.addBox([3]float64{side * (W*0.5 - 0.004), deskTopY - 0.022, D*0.5 - 0.06}, [3]float64{0.012, 0.042, 0.11}, 0)
	}

	// Central Angled Rune-Inscriber's Lectern Slope.
	lectW := W * 0.42
	lectD := D * 0.52
	lectTilt := 0.28 // steeper lectern angle (~16 deg)
	lectC := [3]float64{0, deskTopY + 0.09, D * 0.10}
	// Wedge side supports under the lectern.
	for _, sx := range []float64{-1, 1} {
		s.wood.addBox([3]float64{sx * (lectW*0.5 - 0.02), deskTopY + 0.065, lectC[2] - lectD*0.22}, [3]float64{0.026, 0.13, lectD * 0.50}, 0)
	}
	s.trim.addTiltedBox(lectC, [3]float64{lectW, 0.028, lectD}, lectTilt, 0, 0)
	// Iron book-stop lip along lower edge of lectern.
	lipZ := lectC[2] + lectD*0.5*math.Cos(lectTilt) - 0.008
	lipY := lectC[1] - lectD*0.5*math.Sin(lectTilt) + 0.024
	s.iron.addTiltedBox([3]float64{0, lipY, lipZ}, [3]float64{lectW + 0.01, 0.028, 0.018}, lectTilt, 0, 0)
	// Glowing rune inlay bar across top edge of lectern.
	topZ := lectC[2] - lectD*0.42*math.Cos(lectTilt)
	topY := lectC[1] + lectD*0.42*math.Sin(lectTilt) + 0.017
	s.crystal.addTiltedBox([3]float64{0, topY, topZ}, [3]float64{lectW - 0.06, 0.005, 0.012}, lectTilt, 0, 0)

	if !opts.Props {
		return
	}

	// 1. Soul-Gem Focus Stand (elevated center-back behind lectern).
	mwzdAddSoulGemFocusStand(s, [3]float64{0, deskTopY, -D * 0.28}, 0.28)

	// 2. Wrought-Iron 3-Branch Gothic Candelabrum (left wing).
	mwzdAddIronCandelabrum(s, [3]float64{-W * 0.35, deskTopY, -D*0.10 + (rng.Float64()-0.5)*0.03}, 0.30)

	// 3. Potion Vials & Reagent Rack (right wing).
	mwzdAddPotionRack(s, [3]float64{W * 0.34, deskTopY, -D * 0.06}, rng)

	// 4. Open Chained Grimoire on the Lectern & Runic Stylus.
	pageC := [3]float64{lectC[0], lectC[1] + 0.022*math.Cos(lectTilt), lectC[2] + 0.022*math.Sin(lectTilt)}
	s.leather.addTiltedBox(pageC, [3]float64{lectW * 0.80, 0.014, lectD * 0.72}, lectTilt, 0, 0)
	// Left & right open pages resting on the lectern.
	for _, sx := range []float64{-1, 1} {
		s.parchment.addTiltedBox(
			[3]float64{pageC[0] + sx*lectW*0.18, pageC[1] + 0.014, pageC[2] + 0.004},
			[3]float64{lectW * 0.34, 0.016, lectD * 0.64},
			lectTilt, 0, -sx*0.07,
		)
	}
	// Brass corner clasps on the grimoire.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			s.brass.addTiltedBox(
				[3]float64{pageC[0] + sx*lectW*0.38, pageC[1] + sz*lectD*0.33*(-math.Sin(lectTilt)) + 0.008, pageC[2] + sz*lectD*0.33*math.Cos(lectTilt)},
				[3]float64{0.026, 0.018, 0.026},
				lectTilt, 0, 0,
			)
		}
	}
	// Inkwell & iron runic stylus on front-right flat ledge.
	mwzdAddInkwellAndQuill(s, [3]float64{W * 0.32, deskTopY, D * 0.24}, -0.3+(rng.Float64()-0.5)*0.2)

	// 5. Heavy Reference Tomes on Lower Stretcher Shelf.
	mwzdAddBookStack(s, [3]float64{-W * 0.22, shelfY + 0.018, -D * 0.04}, 3, 0.28, 0.21, rng)
	mwzdAddBookStack(s, [3]float64{W * 0.20, shelfY + 0.018, -D * 0.04}, 2, 0.26, 0.19, rng)
}

// ---------------------------------------------------------------------------
// Reusable Arcane Tabletop Prop Helpers
// ---------------------------------------------------------------------------

func mwzdAddScroll(s *mwzdSlots, center [3]float64, length, radius, rotY, jitterZ float64) {
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	// Align along Z when rotY=0, along X when rotY=pi/2.
	dx := sa * (length * 0.5)
	dz := ca * (length * 0.5)
	p0 := [3]float64{center[0] - dx, center[1] - jitterZ*0.04, center[2] - dz}
	p1 := [3]float64{center[0] + dx, center[1] + jitterZ*0.04, center[2] + dz}
	s.parchment.addCylinder(p0, p1, radius, radius*0.98, 12, true, true)
	// Rolled wooden/brass end spindles protruding slightly.
	s.brass.addCylinder(
		[3]float64{center[0] - dx*1.12, center[1] - jitterZ*0.04, center[2] - dz*1.12},
		[3]float64{center[0] - dx*0.98, center[1] - jitterZ*0.04, center[2] - dz*0.98},
		radius*0.42, radius*0.42, 8, true, true,
	)
	s.brass.addCylinder(
		[3]float64{center[0] + dx*0.98, center[1] + jitterZ*0.04, center[2] + dz*0.98},
		[3]float64{center[0] + dx*1.12, center[1] + jitterZ*0.04, center[2] + dz*1.12},
		radius*0.42, radius*0.42, 8, true, true,
	)
	// Crimson/leather tie ribbon around center.
	s.leather.addCylinder(
		[3]float64{center[0] - dx*0.08, center[1], center[2] - dz*0.08},
		[3]float64{center[0] + dx*0.08, center[1], center[2] + dz*0.08},
		radius*1.08, radius*1.08, 12, false, false,
	)
}

func mwzdAddBookStack(s *mwzdSlots, base [3]float64, count int, baseW, baseD float64, rng *rand.Rand) {
	y := base[1]
	for i := 0; i < count; i++ {
		scale := 1.0 - float64(i)*0.08
		bw := baseW * scale
		bd := baseD * scale
		bh := 0.036 + rng.Float64()*0.014
		yaw := (rng.Float64() - 0.5) * 0.32
		cx := base[0] + (rng.Float64()-0.5)*0.016
		cz := base[2] + (rng.Float64()-0.5)*0.016

		// Top & bottom leather covers + spine.
		s.leather.addBox([3]float64{cx, y + 0.004, cz}, [3]float64{bw, 0.008, bd}, yaw)
		s.leather.addBox([3]float64{cx, y + bh - 0.004, cz}, [3]float64{bw, 0.008, bd}, yaw)
		// Spine along -X edge in local book coordinates.
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		spX := cx - ca*(bw*0.5-0.006)
		spZ := cz + sa*(bw*0.5-0.006)
		s.leather.addBox([3]float64{spX, y + bh*0.5, spZ}, [3]float64{0.012, bh, bd}, yaw)
		// Cream parchment page block recessed inside covers.
		s.parchment.addBox([3]float64{cx + ca*0.005, y + bh*0.5, cz - sa*0.005}, [3]float64{bw - 0.016, bh - 0.012, bd - 0.014}, yaw)
		// Brass spine ribs.
		for _, rz := range []float64{-0.28, 0.0, 0.28} {
			rx := spX - sa*(bd*rz)
			rzz := spZ - ca*(bd*rz)
			s.brass.addBox([3]float64{rx, y + bh*0.5, rzz}, [3]float64{0.016, bh * 0.85, 0.008}, yaw)
		}
		y += bh
	}
}

func mwzdAddOpenGrimoireOnStand(s *mwzdSlots, base [3]float64, rotY, width, depth float64) {
	tilt := 0.34
	// Brass angled bookstand frame.
	s.brass.addBox([3]float64{base[0], base[1] + 0.006, base[2]}, [3]float64{width * 0.72, 0.012, depth * 0.76}, rotY)
	standC := [3]float64{base[0], base[1] + 0.075, base[2]}
	s.brass.addTiltedBox(standC, [3]float64{width * 0.84, 0.010, depth * 0.80}, tilt, rotY, 0)
	// Rear support strut.
	s.brass.addCylinder(
		[3]float64{base[0], base[1] + 0.010, base[2] - depth*0.30},
		[3]float64{base[0], base[1] + 0.115, base[2] - depth*0.24},
		0.007, 0.007, 8, true, true,
	)

	// Open leather covers & fanned parchment page blocks.
	bookC := [3]float64{standC[0], standC[1] + 0.014, standC[2] + 0.005}
	s.leather.addTiltedBox(bookC, [3]float64{width, 0.010, depth}, tilt, rotY, 0)
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	for _, side := range []float64{-1, 1} {
		offX := side * width * 0.23
		px := bookC[0] + ca*offX
		pz := bookC[2] - sa*offX
		s.parchment.addTiltedBox(
			[3]float64{px, bookC[1] + 0.016, pz},
			[3]float64{width * 0.43, 0.022, depth * 0.90},
			tilt, rotY, -side*0.11,
		)
	}
}

func mwzdAddCrystalOrbClawMount(s *mwzdSlots, base [3]float64, orbR float64) {
	// Lathe-turned brass pedestal.
	pedProfile := [][2]float64{
		{0.001, 0.000},
		{0.072, 0.006},
		{0.068, 0.022},
		{0.044, 0.036},
		{0.022, 0.062},
		{0.034, 0.088},
		{0.056, 0.104},
		{0.048, 0.112},
	}
	s.brass.addLathe(pedProfile, 16, base)
	// Equatorial brass collar ring.
	orbCenter := [3]float64{base[0], base[1] + 0.112 + orbR*0.86, base[2]}
	s.brass.addTorus([3]float64{base[0], base[1] + 0.108, base[2]}, orbR*0.72, 0.006, 0, 0, 0, 18, 8)
	// 4 curved wrought-iron/brass claw prongs cradling the orb.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{base[0] + ca*orbR*0.66, base[1] + 0.106, base[2] + sa*orbR*0.66}
		p1 := [3]float64{orbCenter[0] + ca*orbR*1.04, orbCenter[1] + orbR*0.14, orbCenter[2] + sa*orbR*1.04}
		s.iron.addCylinder(p0, p1, 0.007, 0.0035, 8, true, true)
	}
	// Glowing crystal orb.
	s.crystal.addSphere(orbCenter, orbR, 18, 12)
}

func mwzdAddCandleHolder(s *mwzdSlots, base [3]float64, candleH float64) {
	// Brass saucer & short candlestick stem.
	holderProfile := [][2]float64{
		{0.001, 0.000},
		{0.054, 0.004},
		{0.058, 0.014},
		{0.024, 0.020},
		{0.015, 0.042},
		{0.028, 0.056},
		{0.024, 0.062},
	}
	s.brass.addLathe(holderProfile, 14, base)
	// Finger loop handle on the saucer.
	s.brass.addTorus([3]float64{base[0] + 0.060, base[1] + 0.020, base[2]}, 0.016, 0.0035, 0, 0, 0, 12, 6)

	// Melted parchment-colored wax pillar.
	waxBaseY := base[1] + 0.058
	waxTopY := waxBaseY + candleH
	s.parchment.addCylinder([3]float64{base[0], waxBaseY, base[2]}, [3]float64{base[0], waxTopY, base[2]}, 0.019, 0.017, 12, true, true)
	// Wax drip beads along the rim.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.1
		dx := math.Cos(ang) * 0.018
		dz := math.Sin(ang) * 0.018
		s.parchment.addCylinder(
			[3]float64{base[0] + dx, waxTopY - 0.032 - float64(i)*0.012, base[2] + dz},
			[3]float64{base[0] + dx, waxTopY - 0.002, base[2] + dz},
			0.004, 0.003, 6, true, true,
		)
	}
	// Wick and glowing teardrop flame.
	s.iron.addCylinder([3]float64{base[0], waxTopY, base[2]}, [3]float64{base[0], waxTopY + 0.010, base[2]}, 0.0018, 0.0012, 6, true, true)
	s.flame.addCrystal([3]float64{base[0], waxTopY + 0.024, base[2]}, 0.011, 0.020, 8, 0)
}

func mwzdAddInkwellAndQuill(s *mwzdSlots, base [3]float64, rotY float64) {
	// Dark wrought-iron faceted inkwell with brass collar.
	s.iron.addCylinder(base, [3]float64{base[0], base[1] + 0.044, base[2]}, 0.028, 0.024, 8, true, true)
	s.brass.addCylinder([3]float64{base[0], base[1] + 0.044, base[2]}, [3]float64{base[0], base[1] + 0.058, base[2]}, 0.017, 0.019, 10, true, true)

	// Angled quill shaft & feather vane emerging from inkwell.
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	p0 := [3]float64{base[0], base[1] + 0.048, base[2]}
	p1 := [3]float64{base[0] + ca*0.09, base[1] + 0.22, base[2] + sa*0.09}
	s.parchment.addCylinder(p0, p1, 0.0028, 0.0015, 6, true, true)
	// Feather vane fin along upper half of quill.
	mid := [3]float64{
		base[0] + ca*0.068,
		base[1] + 0.175,
		base[2] + sa*0.068,
	}
	s.parchment.addTiltedBox(mid, [3]float64{0.032, 0.12, 0.004}, 0, rotY, -0.38)
}

func mwzdAddArmillarySphere(s *mwzdSlots, base [3]float64, radius float64, rng *rand.Rand) {
	// Turned wood & brass plinth.
	plinth := [][2]float64{
		{0.001, 0.000},
		{0.088, 0.008},
		{0.082, 0.026},
		{0.046, 0.044},
		{0.024, 0.072},
		{0.032, 0.105},
	}
	s.trim.addLathe(plinth, 16, base)
	center := [3]float64{base[0], base[1] + 0.105 + radius + 0.015, base[2]}
	// Brass cradle fork from plinth to outer meridian ring.
	s.brass.addCylinder([3]float64{base[0], base[1] + 0.10, base[2]}, [3]float64{center[0], center[1] - radius, center[2]}, 0.011, 0.009, 10, true, true)

	// Concentric brass celestial rings: meridian, horizon, ecliptic, equatorial.
	s.brass.addTorus(center, radius, 0.007, math.Pi*0.5, 0, 0, 28, 8)
	s.brass.addTorus(center, radius*0.92, 0.006, 0, 0, 0, 28, 8)
	s.brass.addTorus(center, radius*0.80, 0.006, 0.41, rng.Float64()*0.5, 0.22, 24, 8)
	s.brass.addTorus(center, radius*0.66, 0.005, -0.52, rng.Float64()*0.5, -0.30, 22, 8)

	// Tilted brass celestial axis pointer rod.
	axTilt := 0.41
	axLen := radius * 1.18
	s.brass.addCylinder(
		[3]float64{center[0] - math.Sin(axTilt)*axLen, center[1] - math.Cos(axTilt)*axLen, center[2]},
		[3]float64{center[0] + math.Sin(axTilt)*axLen, center[1] + math.Cos(axTilt)*axLen, center[2]},
		0.004, 0.004, 8, true, true,
	)
	// Glowing central starlight orb.
	s.crystal.addSphere(center, radius*0.22, 14, 10)
}

func mwzdAddBrassTelescope(s *mwzdSlots, base [3]float64, yaw float64) {
	// Wooden & brass forked cradle stand.
	s.trim.addCylinder(base, [3]float64{base[0], base[1] + 0.018, base[2]}, 0.055, 0.050, 14, true, true)
	s.brass.addCylinder([3]float64{base[0], base[1] + 0.018, base[2]}, [3]float64{base[0], base[1] + 0.135, base[2]}, 0.010, 0.009, 10, true, true)

	// Stepped brass optical tube angled gently upward (~18 deg).
	pivot := [3]float64{base[0], base[1] + 0.145, base[2]}
	pitch := 0.30
	dir := [3]float64{math.Cos(pitch) * math.Sin(yaw), math.Sin(pitch), -math.Cos(pitch) * math.Cos(yaw)}
	seg := func(t0, t1, r0, r1 float64) {
		p0 := [3]float64{pivot[0] + dir[0]*t0, pivot[1] + dir[1]*t0, pivot[2] + dir[2]*t0}
		p1 := [3]float64{pivot[0] + dir[0]*t1, pivot[1] + dir[1]*t1, pivot[2] + dir[2]*t1}
		s.brass.addCylinder(p0, p1, r0, r1, 14, true, true)
	}
	seg(-0.18, -0.09, 0.013, 0.016) // eyepiece drawtube
	seg(-0.09, 0.06, 0.022, 0.026)  // mid barrel
	seg(0.06, 0.22, 0.029, 0.034)   // main objective barrel
	// Glowing starlight objective lens cap.
	lensP0 := [3]float64{pivot[0] + dir[0]*0.215, pivot[1] + dir[1]*0.215, pivot[2] + dir[2]*0.215}
	lensP1 := [3]float64{pivot[0] + dir[0]*0.224, pivot[1] + dir[1]*0.224, pivot[2] + dir[2]*0.224}
	s.crystal.addCylinder(lensP0, lensP1, 0.030, 0.030, 14, true, true)
}

func mwzdAddHourglass(s *mwzdSlots, base [3]float64, height float64) {
	// Bottom & top turned wood/brass end caps.
	s.trim.addCylinder(base, [3]float64{base[0], base[1] + 0.016, base[2]}, 0.048, 0.045, 14, true, true)
	s.trim.addCylinder([3]float64{base[0], base[1] + height - 0.016, base[2]}, [3]float64{base[0], base[1] + height, base[2]}, 0.045, 0.048, 14, true, true)
	// Four vertical brass pillars around the bulbs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := base[0] + math.Cos(ang)*0.038
		pz := base[2] + math.Sin(ang)*0.038
		s.brass.addCylinder([3]float64{px, base[1] + 0.014, pz}, [3]float64{px, base[1] + height - 0.014, pz}, 0.004, 0.004, 8, true, true)
	}
	// Double-bulb crystal glass profile with pinched waist.
	h := height - 0.032
	bulbProfile := [][2]float64{
		{0.001, 0.016},
		{0.032, 0.022},
		{0.034, 0.016 + h*0.22},
		{0.007, 0.016 + h*0.50},
		{0.034, 0.016 + h*0.78},
		{0.032, 0.016 + h - 0.006},
		{0.001, 0.016 + h},
	}
	s.crystal.addLathe(bulbProfile, 14, base)
}

func mwzdAddSoulGemFocusStand(s *mwzdSlots, base [3]float64, height float64) {
	// Heavy wrought-iron tripod pedestal.
	s.iron.addCylinder(base, [3]float64{base[0], base[1] + 0.022, base[2]}, 0.082, 0.068, 8, true, true)
	s.iron.addCylinder([3]float64{base[0], base[1] + 0.022, base[2]}, [3]float64{base[0], base[1] + height*0.52, base[2]}, 0.018, 0.012, 8, true, true)
	// Three splayed gothic claw prongs.
	gemC := [3]float64{base[0], base[1] + height*0.76, base[2]}
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.iron.addCylinder(
			[3]float64{base[0] + ca*0.022, base[1] + height*0.48, base[2] + sa*0.022},
			[3]float64{gemC[0] + ca*0.068, gemC[1] - 0.02, gemC[2] + sa*0.068},
			0.007, 0.004, 6, true, true,
		)
	}
	// Tilted brass arcane focus ring orbiting the soul-gem.
	s.brass.addTorus(gemC, 0.082, 0.0055, 0.45, 0.30, 0.15, 24, 8)
	// Faceted double-terminated glowing violet soul-gem crystal.
	s.crystal.addCrystal(gemC, 0.042, 0.088, 6, 0.25)
}

func mwzdAddIronCandelabrum(s *mwzdSlots, base [3]float64, height float64) {
	// Heavy gothic wrought-iron base and central stem.
	baseProf := [][2]float64{
		{0.001, 0.000},
		{0.068, 0.008},
		{0.056, 0.026},
		{0.024, 0.052},
		{0.014, 0.085},
	}
	s.iron.addLathe(baseProf, 10, base)
	s.iron.addCylinder([3]float64{base[0], base[1] + 0.08, base[2]}, [3]float64{base[0], base[1] + height, base[2]}, 0.012, 0.009, 10, true, true)

	// Center taper + two arched side branches.
	addTaper := func(cupPos [3]float64, taperH float64) {
		s.iron.addCylinder(
			[3]float64{cupPos[0], cupPos[1] - 0.010, cupPos[2]},
			[3]float64{cupPos[0], cupPos[1] + 0.004, cupPos[2]},
			0.014, 0.026, 10, true, true,
		)
		s.parchment.addCylinder(
			[3]float64{cupPos[0], cupPos[1] + 0.004, cupPos[2]},
			[3]float64{cupPos[0], cupPos[1] + 0.004 + taperH, cupPos[2]},
			0.011, 0.009, 10, true, true,
		)
		s.flame.addCrystal([3]float64{cupPos[0], cupPos[1] + 0.022 + taperH, cupPos[2]}, 0.009, 0.018, 8, 0)
	}

	addTaper([3]float64{base[0], base[1] + height, base[2]}, 0.12)
	branchY := base[1] + height*0.72
	for _, side := range []float64{-1, 1} {
		tip := [3]float64{base[0] + side*0.105, base[1] + height*0.86, base[2]}
		s.iron.addArchRib([3]float64{base[0], branchY, base[2]}, tip, -0.035, 0.007, 8)
		addTaper(tip, 0.095)
	}
}

func mwzdAddPotionRack(s *mwzdSlots, base [3]float64, rng *rand.Rand) {
	rackW := 0.24
	rackD := 0.085
	rackH := 0.12
	// Dark-oak wooden frame with upper perforated bar.
	s.wood.addBox([3]float64{base[0], base[1] + 0.010, base[2]}, [3]float64{rackW, 0.020, rackD}, 0)
	s.wood.addBox([3]float64{base[0], base[1] + rackH*0.62, base[2]}, [3]float64{rackW, 0.016, rackD * 0.72}, 0)
	for _, sx := range []float64{-1, 1} {
		s.wood.addBox([3]float64{base[0] + sx*(rackW*0.5-0.010), base[1] + rackH*0.5, base[2]}, [3]float64{0.018, rackH, rackD}, 0)
	}
	// Four glowing potion vials seated in the rack.
	for i := 0; i < 4; i++ {
		vx := base[0] - rackW*0.33 + float64(i)*(rackW*0.22)
		vy := base[1] + 0.020
		vh := 0.105 + rng.Float64()*0.025
		// Alternate crystal violet & warm amber potion contents.
		if i%2 == 0 {
			s.crystal.addCylinder([3]float64{vx, vy, base[2]}, [3]float64{vx, vy + vh*0.75, base[2]}, 0.017, 0.014, 10, true, true)
		} else {
			s.flame.addCylinder([3]float64{vx, vy, base[2]}, [3]float64{vx, vy + vh*0.75, base[2]}, 0.017, 0.014, 10, true, true)
		}
		// Narrow neck & brass/cork stopper.
		s.brass.addCylinder([3]float64{vx, vy + vh*0.75, base[2]}, [3]float64{vx, vy + vh, base[2]}, 0.008, 0.010, 8, true, true)
		s.trim.addCylinder([3]float64{vx, vy + vh, base[2]}, [3]float64{vx, vy + vh + 0.014, base[2]}, 0.009, 0.011, 8, true, true)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (mwzdBuilder)
// ---------------------------------------------------------------------------

type mwzdBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mwzdBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mwzdNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mwzdBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mwzdBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mwzdBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mwzdBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *mwzdBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

// addTiltedBox adds a box rotated by R_y(rotY) * R_x(rotX) * R_z(rotZ).
func (b *mwzdBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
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
		rn := mwzdRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mwzdRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mwzdBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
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

func (b *mwzdBuilder) addCrystal(center [3]float64, radius, halfHeight float64, sides int, rotY float64) {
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
		nTop := mwzdFaceNormal(top, p1, p0)
		vt := b.addVert(top, nTop, 0.5, 1)
		v1 := b.addVert(p1, nTop, 1, 0.5)
		v0 := b.addVert(p0, nTop, 0, 0.5)
		b.addTri(vt, v1, v0)

		nBot := mwzdFaceNormal(bot, p0, p1)
		vb := b.addVert(bot, nBot, 0.5, 0)
		b0 := b.addVert(p0, nBot, 0, 0.5)
		b1 := b.addVert(p1, nBot, 1, 0.5)
		b.addTri(vb, b0, b1)
	}
}

func (b *mwzdBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mwzdSub3(p1, p0)
	length := mwzdLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mwzdScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mwzdDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mwzdNorm3(mwzdCross3(ref, up))
	vAxis := mwzdCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mwzdAdd3(mwzdScale3(uAxis, ca), mwzdScale3(vAxis, sa))
		n := mwzdNorm3(mwzdAdd3(radDir, mwzdScale3(up, slope)))
		q0 := mwzdAdd3(p0, mwzdScale3(radDir, r0))
		q1 := mwzdAdd3(p1, mwzdScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mwzdScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mwzdAdd3(mwzdScale3(uAxis, ca), mwzdScale3(vAxis, sa))
			b.addVert(mwzdAdd3(p0, mwzdScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mwzdAdd3(mwzdScale3(uAxis, ca), mwzdScale3(vAxis, sa))
			b.addVert(mwzdAdd3(p1, mwzdScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mwzdBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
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
			if mwzdLen3(n) < 1e-7 {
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

func (b *mwzdBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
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
			rp := mwzdRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mwzdRotXYZ(ln, tiltX, tiltY, tiltZ)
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

func (b *mwzdBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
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

func mwzdRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mwzdAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwzdSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwzdScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwzdDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwzdCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwzdLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mwzdNorm3(a [3]float64) [3]float64 {
	l := mwzdLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwzdFaceNormal(a, b, c [3]float64) [3]float64 {
	return mwzdNorm3(mwzdCross3(mwzdSub3(b, a), mwzdSub3(c, a)))
}

func mwzdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
