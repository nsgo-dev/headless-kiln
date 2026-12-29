package meshfi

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
	mfshbDefaultStyle = "trawler"
	mfshbDefaultSeed  = int64(1)

	mfshbMinWidth  = 1.0
	mfshbMaxWidth  = 20.0
	mfshbMinDepth  = 1.5
	mfshbMaxDepth  = 40.0
	mfshbMinHeight = 0.5
	mfshbMaxHeight = 24.0
)

var MeshfishingboatCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshfishingboat",
	Summary: "Generate procedural commercial fishing trawler, lobster boat, and wooden rowing dory GLBs, and a stern trawler, a shrimp trawler with outriggers and a wooden trawler with their booms out",
	Define:  mfshbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"stern-trawler", "stern"}, {"shrimp-trawler", "shrimp"}, {"wooden-trawler", "wooden"}},
	Command: mtrwlCommand,
})

type mfshbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Gear   bool
	Lit    bool
	Seed   int64
}

type mfshbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Gear      bool       `json:"gear"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfshbResult struct {
	clikit.Result
	mfshbReport
}

func mfshbStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "lobster":
		return 3.4, 9.6, 4.2
	case "dory":
		return 1.65, 4.8, 1.15
	default: // trawler
		return 4.6, 12.8, 7.2
	}
}

func mfshbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		gear    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfshbDefaultStyle, "fishing boat `style`: trawler, lobster, or dory")
	fs.Float64Var(&width, "width", 0, "overall beam `width` in meters (0 uses style default; 1.0..20.0)")
	fs.Float64Var(&depth, "depth", 0, "overall hull length `depth` in meters (0 uses style default; 1.5..40.0)")
	fs.Float64Var(&height, "height", 0, "overall mast/cabin `height` in meters (0 uses style default; 0.5..24.0)")
	fs.BoolVar(&gear, "gear", true, "include deck fishing gear (crates, net reel/traps, buoys, and ropes)")
	fs.BoolVar(&lit, "lit", true, "enable glowing wheelhouse windows, deck lamps, and navigation mast lights")
	fs.Int64Var(&seed, "seed", mfshbDefaultSeed, "deterministic PRNG `seed` for deck gear layout and minor variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fishingboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fishingboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "trawler", "lobster", "dory":
		default:
			return clikit.Usagef("-style must be trawler, lobster, or dory, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		defW, defD, defH := mfshbStyleDefaults(style)
		if !visited["width"] {
			width = defW
		} else if !mfshbIsFinite(width) || width < mfshbMinWidth || width > mfshbMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mfshbMinWidth, mfshbMaxWidth, width)
		}
		if !visited["depth"] {
			depth = defD
		} else if !mfshbIsFinite(depth) || depth < mfshbMinDepth || depth > mfshbMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mfshbMinDepth, mfshbMaxDepth, depth)
		}
		if !visited["height"] {
			height = defH
		} else if !mfshbIsFinite(height) || height < mfshbMinHeight || height > mfshbMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mfshbMinHeight, mfshbMaxHeight, height)
		}

		opts := mfshbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Gear:   gear,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mfshbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfshbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfishingboat"},
			mfshbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, gear=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Gear, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfshbMaterials struct {
	hull      *mfshbSubmesh // Weathered painted steel/fiberglass/timber upper hull
	antifoul  *mfshbSubmesh // Red-oxide anti-fouling lower hull & waterline boot
	cabin     *mfshbSubmesh // White/cream wheelhouse superstructure & trim
	deck      *mfshbSubmesh // Salt-bleached wood deck planks & thwarts
	steel     *mfshbSubmesh // Galvanized steel A-frame, outriggers, winch, railings, oarlocks
	darkMetal *mfshbSubmesh // Cast-iron bollards, propeller, rudder hardware, rubber fender tires
	glass     *mfshbSubmesh // Wheelhouse windows & portholes (glows warm when lit)
	netRope   *mfshbSubmesh // Wound fishing net, coiled deck rope, wire lobster traps
	buoy      *mfshbSubmesh // High-visibility orange mooring buoys, fish crates, life rings
	navPort   *mfshbSubmesh // Port navigation light (red)
	navStbd   *mfshbSubmesh // Starboard navigation light (green)
	navMast   *mfshbSubmesh // Masthead / bow lantern white light
}

func mfshbAllSubmeshes(mats *mfshbMaterials) []*mfshbSubmesh {
	return []*mfshbSubmesh{
		mats.hull,
		mats.antifoul,
		mats.cabin,
		mats.deck,
		mats.steel,
		mats.darkMetal,
		mats.glass,
		mats.netRope,
		mats.buoy,
		mats.navPort,
		mats.navStbd,
		mats.navMast,
	}
}

func mfshbBuild(opts mfshbOptions) (*scenemodel.Built, mfshbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfshbDefaultStyle
	}
	switch style {
	case "trawler", "lobster", "dory":
	default:
		return nil, mfshbReport{}, fmt.Errorf("gen mesh fishingboat: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mfshbStyleDefaults(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mfshbIsFinite(w) || w < mfshbMinWidth || w > mfshbMaxWidth {
		return nil, mfshbReport{}, fmt.Errorf("gen mesh fishingboat: width out of range: %v", w)
	}
	if !mfshbIsFinite(d) || d < mfshbMinDepth || d > mfshbMaxDepth {
		return nil, mfshbReport{}, fmt.Errorf("gen mesh fishingboat: depth out of range: %v", d)
	}
	if !mfshbIsFinite(h) || h < mfshbMinHeight || h > mfshbMaxHeight {
		return nil, mfshbReport{}, fmt.Errorf("gen mesh fishingboat: height out of range: %v", h)
	}

	mats := &mfshbMaterials{
		hull:      &mfshbSubmesh{},
		antifoul:  &mfshbSubmesh{},
		cabin:     &mfshbSubmesh{},
		deck:      &mfshbSubmesh{},
		steel:     &mfshbSubmesh{},
		darkMetal: &mfshbSubmesh{},
		glass:     &mfshbSubmesh{},
		netRope:   &mfshbSubmesh{},
		buoy:      &mfshbSubmesh{},
		navPort:   &mfshbSubmesh{},
		navStbd:   &mfshbSubmesh{},
		navMast:   &mfshbSubmesh{},
	}
	rng := mfshbNewRNG(opts.Seed)

	switch style {
	case "trawler":
		mfshbBuildTrawler(mats, opts.Gear, rng)
	case "lobster":
		mfshbBuildLobster(mats, opts.Gear, rng)
	case "dory":
		mfshbBuildDory(mats, opts.Gear, rng)
	}

	// Fit the generated boat to the requested width, height, and depth,
	// centered on XZ and grounded cleanly at minY == 0.
	mfshbFitAndGround(mats, w, h, d)

	hullColor := math3d.Vec4{X: 0.16, Y: 0.25, Z: 0.34, W: 1.0} // weathered maritime navy steel
	hullRough := float32(0.56)
	hullMetal := float32(0.28)
	switch style {
	case "lobster":
		hullColor = math3d.Vec4{X: 0.82, Y: 0.86, Z: 0.84, W: 1.0} // seafoam-white downeast hull
		hullRough = 0.34
		hullMetal = 0.08
	case "dory":
		hullColor = math3d.Vec4{X: 0.36, Y: 0.45, Z: 0.50, W: 1.0} // weathered coastal plank slate
		hullRough = 0.72
		hullMetal = 0.04
	}

	var glassEmissive, portEmissive, stbdEmissive, mastEmissive math3d.Vec3
	glassColor := math3d.Vec4{X: 0.09, Y: 0.16, Z: 0.22, W: 1.0}
	glassRough := float32(0.10)
	if opts.Lit {
		glassColor = math3d.Vec4{X: 0.94, Y: 0.78, Z: 0.44, W: 1.0}
		glassRough = 0.18
		glassEmissive = math3d.Vec3{X: 1.35, Y: 0.92, Z: 0.36}
		portEmissive = math3d.Vec3{X: 2.8, Y: 0.18, Z: 0.12}
		stbdEmissive = math3d.Vec3{X: 0.16, Y: 2.6, Z: 0.32}
		mastEmissive = math3d.Vec3{X: 2.4, Y: 2.25, Z: 1.75}
	}

	matDefs := []struct {
		sub *mfshbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "boat_hull",
				BaseColor: hullColor,
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			sub: mats.antifoul,
			mat: scenemodel.Material{
				Name:      "boat_antifouling",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.15, Z: 0.12, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.cabin,
			mat: scenemodel.Material{
				Name:      "boat_wheelhouse",
				BaseColor: math3d.Vec4{X: 0.89, Y: 0.90, Z: 0.87, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.10,
			},
		},
		{
			sub: mats.deck,
			mat: scenemodel.Material{
				Name:      "boat_wood_deck",
				BaseColor: math3d.Vec4{X: 0.61, Y: 0.50, Z: 0.36, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "boat_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.56, Z: 0.60, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.darkMetal,
			mat: scenemodel.Material{
				Name:      "boat_dark_hardware",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.34,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "boat_cabin_glass",
				BaseColor: glassColor,
				Roughness: glassRough,
				Metallic:  0.18,
				Emissive:  glassEmissive,
			},
		},
		{
			sub: mats.netRope,
			mat: scenemodel.Material{
				Name:      "boat_net_rope",
				BaseColor: math3d.Vec4{X: 0.43, Y: 0.40, Z: 0.30, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.buoy,
			mat: scenemodel.Material{
				Name:      "boat_buoy_crate",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.12, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.navPort,
			mat: scenemodel.Material{
				Name:      "boat_nav_port",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.12, Z: 0.10, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.08,
				Emissive:  portEmissive,
			},
		},
		{
			sub: mats.navStbd,
			mat: scenemodel.Material{
				Name:      "boat_nav_starboard",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.78, Z: 0.22, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.08,
				Emissive:  stbdEmissive,
			},
		},
		{
			sub: mats.navMast,
			mat: scenemodel.Material{
				Name:      "boat_nav_masthead",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.92, Z: 0.78, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.06,
				Emissive:  mastEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fishingboat")
	if err := root.AddChild(node); err != nil {
		return nil, mfshbReport{}, fmt.Errorf("gen mesh fishingboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fishingboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fishingboat",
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

	rep := mfshbReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Gear:      opts.Gear,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfshbCleanVec3(bMin),
		BoundsMax: mfshbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfshbWriteGLB(outPath string, opts mfshbOptions) (mfshbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfshbReport{}, errors.New("gen mesh fishingboat: output path is required")
	}
	built, rep, err := mfshbBuild(opts)
	if err != nil {
		return mfshbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfshbReport{}, fmt.Errorf("gen mesh fishingboat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfshbReport{}, fmt.Errorf("gen mesh fishingboat: mkdir: %w", err)
	}
	if err := mfshbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfshbReport{}, fmt.Errorf("gen mesh fishingboat: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mfshbHullSpec defines a parametric multi-station boat hull along Z (-halfLen stern to +halfLen bow).
type mfshbHullSpec struct {
	length         float64
	maxHalfBeam    float64
	sternBeamRatio float64 // half-beam ratio at t=0 (stern)
	keelBaseY      float64
	waterlineY     float64
	deckY          float64
	sheerSternY    float64
	sheerMidY      float64
	sheerBowY      float64
	bowFlare       float64 // extra outward flare at bow gunwale
	bulwarkThick   float64
	clinkerSteps   bool // stepped lapstrake outer planks for wooden dory
}

func (s mfshbHullSpec) zAt(t float64) float64 {
	return -0.5*s.length + t*s.length
}

func (s mfshbHullSpec) halfBeamAt(t float64) float64 {
	// Smooth boat planform: full transom aft, max beam around t=0.45, sharp pointed bow at t=1.
	if t <= 0 {
		return s.maxHalfBeam * s.sternBeamRatio
	}
	if t >= 1 {
		return 0.015
	}
	if t < 0.45 {
		u := t / 0.45
		ease := math.Sin(u * math.Pi * 0.5)
		return s.maxHalfBeam * (s.sternBeamRatio + (1.0-s.sternBeamRatio)*ease)
	}
	u := (t - 0.45) / 0.55
	// Convex hull bow taper reaching a crisp stem.
	taper := math.Pow(1.0-math.Pow(u, 1.65), 0.78)
	return math.Max(0.015, s.maxHalfBeam*taper)
}

func (s mfshbHullSpec) keelYAt(t float64) float64 {
	// Gentle rocker aft, flat midbody, curving up sharply into bow stem.
	y := s.keelBaseY
	if t < 0.18 {
		u := (0.18 - t) / 0.18
		y += 0.14 * u * u
	} else if t > 0.72 {
		u := (t - 0.72) / 0.28
		y += (s.waterlineY - s.keelBaseY + 0.35) * math.Pow(u, 2.2)
	}
	return y
}

func (s mfshbHullSpec) sheerYAt(t float64) float64 {
	// Quadratic Bezier sheer curve from stern -> mid -> high flared bow.
	om := 1.0 - t
	return om*om*s.sheerSternY + 2*om*t*s.sheerMidY + t*t*s.sheerBowY
}

// mfshbAddHull generates a watertight, outward-normal lofted boat hull split into
// red anti-fouling bottom, painted upper hull, inner bulwark walls, gunwale cap,
// stern transom, and wooden deck floor.
func mfshbAddHull(mats *mfshbMaterials, spec mfshbHullSpec, nLong int) {
	if nLong < 12 {
		nLong = 12
	}
	// Cross-section parameters s in [0..1] from keel centerline to gunwale sheer.
	// Lower hull: s = 0, 0.15, 0.32, 0.48 (antifouling up to waterline boot).
	// Upper hull: s = 0.48, 0.65, 0.82, 1.0 (upper freeboard + flared bow).
	lowerS := []float64{0.0, 0.16, 0.33, 0.48}
	upperS := []float64{0.48, 0.66, 0.84, 1.0}

	sectionPt := func(t, s, side float64) math3d.Vec3 {
		z := spec.zAt(t)
		hb := spec.halfBeamAt(t)
		ky := spec.keelYAt(t)
		sy := spec.sheerYAt(t)
		// Bilge fullness: wider near midships, sharper V-entry at bow.
		bowSharp := 1.0 - 0.55*math.Pow(t, 2.0)
		// Width profile across section s.
		var wFrac float64
		if s < 0.48 {
			u := s / 0.48
			wFrac = math.Pow(u, 0.68-0.20*bowSharp) * 0.88
		} else {
			u := (s - 0.48) / 0.52
			flare := spec.bowFlare * math.Pow(t, 1.8) * u
			wFrac = 0.88 + 0.12*u + flare
		}
		if spec.clinkerSteps && s > 0.15 && s < 0.99 {
			// Subtle stepped lapstrake bevel on wooden dory planks.
			wFrac += 0.025 * math.Mod(s*6.0, 1.0)
		}
		x := side * hb * wFrac
		var y float64
		if s < 0.48 {
			u := s / 0.48
			wl := math.Max(ky+0.04, spec.waterlineY)
			y = ky + (wl-ky)*math.Pow(u, 1.15)
		} else {
			u := (s - 0.48) / 0.52
			wl := math.Max(ky+0.04, spec.waterlineY)
			y = wl + (sy-wl)*u
		}
		return mfshbV3(x, y, z)
	}

	buildHalfLoft := func(sub *mfshbSubmesh, sVals []float64, side float64) {
		grid := make([][]math3d.Vec3, nLong+1)
		for i := 0; i <= nLong; i++ {
			t := float64(i) / float64(nLong)
			row := make([]math3d.Vec3, len(sVals))
			for j, s := range sVals {
				row[j] = sectionPt(t, s, side)
			}
			grid[i] = row
		}
		// For side = +1 (starboard), increasing i (+Z) and increasing j (+Y) gives normal pointing +X when flip=true.
		// For side = -1 (port), flip=false points -X.
		sub.addLoftedGrid(grid, side > 0)
	}

	buildHalfLoft(mats.antifoul, lowerS, 1.0)
	buildHalfLoft(mats.antifoul, lowerS, -1.0)
	buildHalfLoft(mats.hull, upperS, 1.0)
	buildHalfLoft(mats.hull, upperS, -1.0)

	// Closed stern transom at t = 0 (outward normal -Z).
	allS := []float64{0.0, 0.16, 0.33, 0.48, 0.66, 0.84, 1.0}
	for j := 0; j < len(allS)-1; j++ {
		p0L := sectionPt(0, allS[j], -1)
		p0R := sectionPt(0, allS[j], 1)
		p1R := sectionPt(0, allS[j+1], 1)
		p1L := sectionPt(0, allS[j+1], -1)
		target := mats.antifoul
		if allS[j] >= 0.48 {
			target = mats.hull
		}
		// Outward normal is -Z: (p0R - p0L) = +X, (p1R - p0L) = +X+Y -> cross is +Z; reverse order for -Z.
		target.addQuad(p0R, p0L, p1L, p1R, 0, 0, 1, 1)
	}

	// floorY keeps the deck above the keel, which rises towards the bow.
	floorY := func(t float64) float64 {
		return math.Min(math.Max(spec.deckY, spec.keelYAt(t)+0.05), spec.sheerYAt(t)-0.08)
	}
	// innerHalfBeam is half the room between the bulwarks at height y, where a V-shaped hull is narrower than at its sheer.
	innerHalfBeam := func(t, y float64) float64 {
		lo, hi := 0.0, 1.0
		for range 24 {
			if mid := (lo + hi) / 2; float64(sectionPt(t, mid, 1).Y) < y {
				lo = mid
			} else {
				hi = mid
			}
		}
		beam := math.Min(float64(sectionPt(t, hi, 1).X), float64(sectionPt(t, 1, 1).X))
		return math.Max(0.01, beam-spec.bulwarkThick)
	}

	// Deck floor (top surface +Y) and inner bulwark walls + gunwale cap rail.
	deckGrid := make([][]math3d.Vec3, nLong+1)
	for i := 0; i <= nLong; i++ {
		t := float64(i) / float64(nLong)
		z := spec.zAt(t)
		dy := floorY(t)
		hb := innerHalfBeam(t, dy)
		deckGrid[i] = []math3d.Vec3{
			mfshbV3(-hb, dy, z),
			mfshbV3(0, dy+0.025, z), // subtle deck camber
			mfshbV3(hb, dy, z),
		}
	}
	// Increasing i is +Z, increasing j is +X -> (dZ x dX) = +Y.
	mats.deck.addLoftedGrid(deckGrid, false)

	// Gunwale cap rail & inner bulwark lining on both port and starboard sides.
	for _, side := range []float64{-1.0, 1.0} {
		innerGrid := make([][]math3d.Vec3, nLong+1)
		capGrid := make([][]math3d.Vec3, nLong+1)
		for i := 0; i <= nLong; i++ {
			t := float64(i) / float64(nLong)
			outerTop := sectionPt(t, 1.0, side)
			hbIn := math.Max(0.01, math.Abs(float64(outerTop.X))-spec.bulwarkThick)
			innerTop := mfshbV3(side*hbIn, float64(outerTop.Y), float64(outerTop.Z))
			dy := floorY(t)
			innerBot := mfshbV3(side*innerHalfBeam(t, dy), dy, float64(outerTop.Z))
			innerGrid[i] = []math3d.Vec3{innerBot, innerTop}
			capGrid[i] = []math3d.Vec3{innerTop, outerTop}
		}
		// Inner bulwark faces inward (opposite of outer hull).
		mats.cabin.addLoftedGrid(innerGrid, side < 0)
		// Gunwale cap faces +Y.
		mats.cabin.addLoftedGrid(capGrid, side < 0)
	}

	// Stern inner transom wall + top transom cap.
	t0OuterL := sectionPt(0, 1.0, -1)
	t0OuterR := sectionPt(0, 1.0, 1)
	hbIn0 := math.Max(0.05, math.Abs(float64(t0OuterR.X))-spec.bulwarkThick)
	zIn0 := float64(t0OuterR.Z) + spec.bulwarkThick
	dy0 := floorY(0)
	hbBot0 := math.Max(0.05, innerHalfBeam(0, dy0))
	pBotL := mfshbV3(-hbBot0, dy0, zIn0)
	pBotR := mfshbV3(hbBot0, dy0, zIn0)
	pTopL := mfshbV3(-hbIn0, float64(t0OuterL.Y), zIn0)
	pTopR := mfshbV3(hbIn0, float64(t0OuterR.Y), zIn0)
	// Inner stern wall faces +Z.
	mats.cabin.addQuad(pBotL, pBotR, pTopR, pTopL, 0, 0, 1, 1)
	// Top stern cap faces +Y.
	mats.cabin.addQuad(t0OuterR, t0OuterL, pTopL, pTopR, 1, 0, 0, 1)
}

// mfshbAddKeelAndProp adds a continuous keel skeg, stern rudder blade, and 3-blade propeller.
func mfshbAddKeelAndProp(mats *mfshbMaterials, spec mfshbHullSpec) {
	keelZ0 := -0.44 * spec.length
	keelZ1 := 0.24 * spec.length
	keelMidZ := 0.5 * (keelZ0 + keelZ1)
	keelLen := keelZ1 - keelZ0
	// Full-length skeg keel bar resting at y = keelBaseY - 0.16.
	mats.antifoul.addBox(0, spec.keelBaseY-0.06, keelMidZ, 0.16, 0.22, keelLen)

	// Stern rudder blade behind skeg.
	rudderZ := -0.465 * spec.length
	rudderY := spec.keelBaseY + 0.28
	mats.darkMetal.addBox(0, rudderY, rudderZ, 0.08, 0.56, 0.42)
	mats.steel.addCylinder(mfshbV3(0, rudderY+0.25, rudderZ+0.08), mfshbV3(0, spec.waterlineY+0.12, rudderZ+0.08), 0.04, 0.04, 8, true, true)

	// Propeller shaft, hub, and 3 angled blades ahead of the rudder.
	propZ := -0.40 * spec.length
	propY := spec.keelBaseY + 0.24
	mats.steel.addCylinder(mfshbV3(0, propY+0.12, propZ+0.65), mfshbV3(0, propY, propZ), 0.045, 0.045, 10, true, true)
	mats.darkMetal.addSphere(0, propY, propZ, 0.09, 0.09, 0.13, 10, 8)
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := mfshbV3(ca, sa, 0)
		ty := mfshbV3(-sa*0.85, ca*0.85, 0.52)
		tz := mfshbNormalizeVec3(mfshbCross(rx, ty))
		ty = mfshbNormalizeVec3(mfshbCross(tz, rx))
		bc := mfshbV3(ca*0.18, propY+sa*0.18, propZ)
		mats.darkMetal.addOrientedBox(bc, rx, ty, tz, 0.24, 0.11, 0.025)
	}
}

// mfshbBuildTrawler builds a coastal commercial shrimp/groundfish trawler with flared bow,
// forward wheelhouse, exhaust stack, twin outrigger booms, stern A-frame gantry,
// net drum winch, stacked fish crates, buoys, and navigation lights.
func mfshbBuildTrawler(mats *mfshbMaterials, gear bool, rng *mfshbRNG) {
	spec := mfshbHullSpec{
		length:         12.8,
		maxHalfBeam:    2.25,
		sternBeamRatio: 0.78,
		keelBaseY:      0.16,
		waterlineY:     0.98,
		deckY:          1.42,
		sheerSternY:    1.95,
		sheerMidY:      1.88,
		sheerBowY:      2.75,
		bowFlare:       0.18,
		bulwarkThick:   0.16,
	}
	mfshbAddHull(mats, spec, 22)
	mfshbAddKeelAndProp(mats, spec)

	// Rub rail molding around outer upper hull.
	for _, side := range []float64{-1.0, 1.0} {
		for i := 0; i < 16; i++ {
			t0 := float64(i) / 16.0
			t1 := float64(i+1) / 16.0
			z0, z1 := spec.zAt(t0), spec.zAt(t1)
			x0 := side * (spec.halfBeamAt(t0) + 0.05)
			x1 := side * (spec.halfBeamAt(t1) + 0.05)
			y0 := spec.sheerYAt(t0) - 0.18
			y1 := spec.sheerYAt(t1) - 0.18
			mats.darkMetal.addCylinder(mfshbV3(x0, y0, z0), mfshbV3(x1, y1, z1), 0.055, 0.055, 6, true, true)
		}
	}

	// Raised foredeck (whaleback) stepping up at the bow.
	mats.deck.addBox(0, 1.98, 4.45, 2.35, 0.10, 2.30)
	mats.cabin.addBox(0, 1.72, 3.32, 2.70, 0.56, 0.14)
	// Bow anchor roller, windlass drum, and twin bow bollards.
	mats.steel.addBox(0, 2.66, 6.08, 0.24, 0.16, 0.58)
	mats.darkMetal.addCylinder(mfshbV3(-0.32, 2.20, 4.95), mfshbV3(0.32, 2.20, 4.95), 0.18, 0.18, 12, true, true)
	mats.steel.addBox(0, 2.10, 4.95, 0.72, 0.24, 0.36)
	for _, side := range []float64{-1.0, 1.0} {
		// Twin bow and stern mooring bollards.
		mats.darkMetal.addCylinder(mfshbV3(side*1.25, 1.98, 4.15), mfshbV3(side*1.25, 2.32, 4.15), 0.07, 0.07, 10, true, true)
		mats.darkMetal.addCylinder(mfshbV3(side*1.45, 1.42, -5.65), mfshbV3(side*1.45, 1.82, -5.65), 0.075, 0.075, 10, true, true)
	}

	// Forward wheelhouse superstructure (z = 0.20 .. 3.15).
	cabZ := 1.65
	cabW := 2.68
	cabD := 2.95
	cabBaseY := spec.deckY
	cabH := 2.18
	cabRoofY := cabBaseY + cabH

	// Main wheelhouse box.
	mats.cabin.addBox(0, cabBaseY+cabH*0.5, cabZ, cabW, cabH, cabD)
	// Lower hull-color skirt trim around wheelhouse base.
	mats.hull.addBox(0, cabBaseY+0.26, cabZ, cabW+0.06, 0.52, cabD+0.06)
	// Overhanging roof visor & rain lip.
	mats.cabin.addBox(0, cabRoofY+0.07, cabZ+0.12, cabW+0.28, 0.14, cabD+0.42)

	// Recessed bridge windows (front 3-pane raked look, side windows, rear deck watch window).
	winY := cabBaseY + 1.46
	for _, ox := range []float64{-0.76, 0.0, 0.76} {
		// Window frame + glowing/tinted glass pane on front bulkhead.
		mats.darkMetal.addBox(ox, winY, cabZ+cabD*0.5+0.02, 0.66, 0.68, 0.06)
		mats.glass.addBox(ox, winY, cabZ+cabD*0.5+0.04, 0.56, 0.56, 0.04)
	}
	for _, side := range []float64{-1.0, 1.0} {
		// Two side wheelhouse windows + lower round porthole.
		for _, oz := range []float64{0.65, -0.35} {
			mats.darkMetal.addBox(side*(cabW*0.5+0.02), winY, cabZ+oz, 0.06, 0.64, 0.78)
			mats.glass.addBox(side*(cabW*0.5+0.04), winY, cabZ+oz, 0.04, 0.52, 0.66)
		}
		// Side door frame aft of windows.
		mats.darkMetal.addBox(side*(cabW*0.5+0.02), cabBaseY+0.96, cabZ-1.05, 0.05, 1.72, 0.68)
		// Orange life ring mounted on wheelhouse side.
		mats.buoy.addTorus(side*(cabW*0.5+0.09), cabBaseY+0.96, cabZ+0.25, mfshbV3(1, 0, 0), 0.28, 0.07, 16, 10)
	}
	// Rear deck-watch window facing aft working deck.
	mats.darkMetal.addBox(0, winY, cabZ-cabD*0.5-0.02, 1.38, 0.62, 0.06)
	mats.glass.addBox(0, winY, cabZ-cabD*0.5-0.04, 1.24, 0.50, 0.04)

	// Wheelhouse roof handrails, radar dome, rotating bar scanner, and VHF antennas.
	for _, side := range []float64{-1.0, 1.0} {
		rx := side * (cabW*0.5 - 0.06)
		mats.steel.addCylinder(mfshbV3(rx, cabRoofY+0.14, cabZ-1.25), mfshbV3(rx, cabRoofY+0.62, cabZ-1.25), 0.025, 0.025, 8, true, true)
		mats.steel.addCylinder(mfshbV3(rx, cabRoofY+0.14, cabZ+1.25), mfshbV3(rx, cabRoofY+0.62, cabZ+1.25), 0.025, 0.025, 8, true, true)
		mats.steel.addCylinder(mfshbV3(rx, cabRoofY+0.60, cabZ-1.25), mfshbV3(rx, cabRoofY+0.60, cabZ+1.25), 0.025, 0.025, 8, true, true)
	}
	// Radar arch & radome on roof.
	mats.steel.addCylinder(mfshbV3(-0.78, cabRoofY+0.14, cabZ+0.15), mfshbV3(-0.58, cabRoofY+1.05, cabZ+0.05), 0.05, 0.045, 10, true, true)
	mats.steel.addCylinder(mfshbV3(0.78, cabRoofY+0.14, cabZ+0.15), mfshbV3(0.58, cabRoofY+1.05, cabZ+0.05), 0.05, 0.045, 10, true, true)
	mats.steel.addBox(0, cabRoofY+1.08, cabZ+0.05, 1.32, 0.09, 0.24)
	mats.cabin.addCylinder(mfshbV3(0, cabRoofY+1.12, cabZ+0.05), mfshbV3(0, cabRoofY+1.34, cabZ+0.05), 0.34, 0.30, 14, true, true)
	mats.cabin.addSphere(0, cabRoofY+1.34, cabZ+0.05, 0.30, 0.14, 0.30, 14, 8)

	// Tall central mast + yardarm + masthead lights + whip antenna.
	mastZ := cabZ - 0.55
	mastTopY := cabRoofY + 3.45
	mats.steel.addCylinder(mfshbV3(0, cabRoofY+0.14, mastZ), mfshbV3(0, mastTopY, mastZ), 0.09, 0.05, 12, true, true)
	mats.steel.addCylinder(mfshbV3(-1.05, mastTopY-0.85, mastZ), mfshbV3(1.05, mastTopY-0.85, mastZ), 0.035, 0.035, 8, true, true)
	// Aft-angled stay from mast to wheelhouse roof.
	mats.steel.addCylinder(mfshbV3(0, mastTopY-0.55, mastZ), mfshbV3(0, cabRoofY+0.14, cabZ+1.15), 0.025, 0.025, 8, true, true)
	// Whip VHF antenna on starboard roof.
	mats.steel.addCylinder(mfshbV3(1.05, cabRoofY+0.14, cabZ+0.85), mfshbV3(1.12, cabRoofY+2.55, cabZ+0.78), 0.018, 0.008, 6, true, true)

	// Diesel exhaust stack behind wheelhouse.
	stackZ := cabZ - cabD*0.5 - 0.32
	mats.hull.addCylinder(mfshbV3(0.58, cabBaseY, stackZ), mfshbV3(0.58, cabRoofY+1.45, stackZ), 0.22, 0.20, 12, true, true)
	mats.darkMetal.addCylinder(mfshbV3(0.58, cabRoofY+1.45, stackZ), mfshbV3(0.58, cabRoofY+1.78, stackZ), 0.14, 0.13, 10, true, true)
	mats.darkMetal.addBox(0.58, cabRoofY+1.82, stackZ-0.06, 0.26, 0.04, 0.26)

	// Navigation lights: red port, green starboard on wheelhouse wings; white masthead & aft deck work lamp.
	mats.darkMetal.addBox(-cabW*0.5-0.14, cabRoofY+0.12, cabZ+0.85, 0.22, 0.20, 0.22)
	mats.navPort.addSphere(-cabW*0.5-0.16, cabRoofY+0.14, cabZ+0.94, 0.08, 0.08, 0.08, 10, 8)
	mats.darkMetal.addBox(cabW*0.5+0.14, cabRoofY+0.12, cabZ+0.85, 0.22, 0.20, 0.22)
	mats.navStbd.addSphere(cabW*0.5+0.16, cabRoofY+0.14, cabZ+0.94, 0.08, 0.08, 0.08, 10, 8)
	mats.navMast.addSphere(0, mastTopY+0.06, mastZ, 0.09, 0.11, 0.09, 10, 8)
	// Aft working deck floodlight mounted on rear wheelhouse overhang.
	mats.darkMetal.addBox(0, cabRoofY+0.04, cabZ-cabD*0.5-0.22, 0.44, 0.12, 0.14)
	mats.navMast.addBox(0, cabRoofY+0.02, cabZ-cabD*0.5-0.29, 0.36, 0.08, 0.04)

	// Heavy galvanized steel stern A-frame gantry (z = -5.55).
	ganZ := -5.45
	ganTopY := 4.85
	for _, side := range []float64{-1.0, 1.0} {
		// Main angled gantry legs.
		mats.steel.addCylinder(mfshbV3(side*1.62, spec.deckY, ganZ), mfshbV3(side*1.12, ganTopY, ganZ-0.35), 0.11, 0.09, 12, true, true)
		// Forward diagonal brace leg.
		mats.steel.addCylinder(mfshbV3(side*1.66, spec.deckY, ganZ+1.35), mfshbV3(side*1.12, ganTopY-0.15, ganZ-0.32), 0.075, 0.065, 10, true, true)
	}
	// Top cross-beam & central towing sheave block.
	mats.steel.addCylinder(mfshbV3(-1.28, ganTopY, ganZ-0.35), mfshbV3(1.28, ganTopY, ganZ-0.35), 0.095, 0.095, 12, true, true)
	mats.darkMetal.addBox(0, ganTopY-0.22, ganZ-0.35, 0.22, 0.36, 0.26)

	// Twin deployable steel trawling outrigger booms angled outward & upward from midships.
	boomBaseZ := -0.35
	for _, side := range []float64{-1.0, 1.0} {
		pBase := mfshbV3(side*1.85, spec.deckY+0.48, boomBaseZ)
		pTip := mfshbV3(side*3.35, 5.15, boomBaseZ-0.55)
		mats.steel.addCylinder(pBase, pTip, 0.075, 0.045, 10, true, true)
		// Topping lift cable from masthead to outrigger tip.
		mats.netRope.addCylinder(mfshbV3(0, mastTopY-0.45, mastZ), pTip, 0.018, 0.018, 6, true, true)
		// Forward guy stay cable from bow bulwark to outrigger mid-span.
		pMid := mfshbLerp(pBase, pTip, 0.65)
		mats.netRope.addCylinder(mfshbV3(side*1.55, 2.25, 3.35), pMid, 0.016, 0.016, 6, true, true)
		// Hanging steel trawl block at boom tip.
		mats.darkMetal.addBox(float64(pTip.X), float64(pTip.Y)-0.20, float64(pTip.Z), 0.14, 0.26, 0.14)
	}

	// Central fish-hold deck hatch cover with coaming.
	mats.cabin.addBox(0, spec.deckY+0.14, -1.65, 1.48, 0.28, 1.42)
	mats.deck.addBox(0, spec.deckY+0.30, -1.65, 1.38, 0.06, 1.32)

	if gear {
		// Hydraulic stern net drum winch with wound fishing net.
		reelZ := -4.25
		reelY := spec.deckY + 0.68
		mats.steel.addBox(-1.18, spec.deckY+0.42, reelZ, 0.18, 0.84, 0.62)
		mats.steel.addBox(1.18, spec.deckY+0.42, reelZ, 0.18, 0.84, 0.62)
		mats.steel.addCylinder(mfshbV3(-1.05, reelY, reelZ), mfshbV3(-0.98, reelY, reelZ), 0.58, 0.58, 18, true, true)
		mats.steel.addCylinder(mfshbV3(0.98, reelY, reelZ), mfshbV3(1.05, reelY, reelZ), 0.58, 0.58, 18, true, true)
		mats.netRope.addCylinder(mfshbV3(-0.98, reelY, reelZ), mfshbV3(0.98, reelY, reelZ), 0.46, 0.46, 18, true, true)
		// Axle shaft through drum.
		mats.darkMetal.addCylinder(mfshbV3(-1.35, reelY, reelZ), mfshbV3(1.35, reelY, reelZ), 0.08, 0.08, 10, true, true)

		// Stacked orange fish crates on port & starboard aft deck.
		cratePositions := [][3]float64{
			{-1.22, spec.deckY, -2.55},
			{-1.20, spec.deckY + 0.34, -2.52},
			{-1.24, spec.deckY, -1.78},
			{1.22, spec.deckY, -2.65},
			{1.18, spec.deckY + 0.34, -2.62},
		}
		for _, cp := range cratePositions {
			yaw := (rng.float64() - 0.5) * 0.24
			mfshbAddFishCrate(mats, cp[0], cp[1], cp[2], 0.68, 0.34, 0.46, yaw)
		}

		// Hanging orange mooring buoys along both gunwales.
		for _, side := range []float64{-1.0, 1.0} {
			for _, bz := range []float64{-3.1, -0.8, 1.9} {
				t := (bz + 0.5*spec.length) / spec.length
				bx := side * (spec.halfBeamAt(t) + 0.18)
				by := spec.sheerYAt(t) - 0.42 + (rng.float64()-0.5)*0.08
				mats.buoy.addSphere(bx, by, bz, 0.19, 0.24, 0.19, 12, 10)
				mats.netRope.addCylinder(mfshbV3(bx, by+0.22, bz), mfshbV3(side*spec.halfBeamAt(t), spec.sheerYAt(t), bz), 0.018, 0.018, 6, true, true)
			}
		}

		// Coiled deck ropes near bow & stern cleats.
		mfshbAddCoiledRope(mats.netRope, -1.05, spec.deckY+0.02, -5.15, 0.24, 0.045, 3)
		mfshbAddCoiledRope(mats.netRope, 0.92, 2.04, 4.35, 0.22, 0.04, 3)
	}
}

// mfshbBuildLobster builds a New England downeast lobster boat with low open working
// cockpit, forward cuddy & open-back wheelhouse, hydraulic pot hauler davit,
// stacked wire lobster traps, hanging side fender tires, and navigation lights.
func mfshbBuildLobster(mats *mfshbMaterials, gear bool, rng *mfshbRNG) {
	spec := mfshbHullSpec{
		length:         9.6,
		maxHalfBeam:    1.68,
		sternBeamRatio: 0.74,
		keelBaseY:      0.14,
		waterlineY:     0.72,
		deckY:          0.98,
		sheerSternY:    1.36,
		sheerMidY:      1.52,
		sheerBowY:      2.02,
		bowFlare:       0.14,
		bulwarkThick:   0.13,
	}
	mfshbAddHull(mats, spec, 20)
	mfshbAddKeelAndProp(mats, spec)

	// Dark rubber rub-rail along sheer.
	for _, side := range []float64{-1.0, 1.0} {
		for i := 0; i < 14; i++ {
			t0 := float64(i) / 14.0
			t1 := float64(i+1) / 14.0
			z0, z1 := spec.zAt(t0), spec.zAt(t1)
			x0 := side * (spec.halfBeamAt(t0) + 0.04)
			x1 := side * (spec.halfBeamAt(t1) + 0.04)
			y0 := spec.sheerYAt(t0) - 0.08
			y1 := spec.sheerYAt(t1) - 0.08
			mats.darkMetal.addCylinder(mfshbV3(x0, y0, z0), mfshbV3(x1, y1, z1), 0.045, 0.045, 6, true, true)
		}
	}

	// Forward cuddy trunk cabin (z = 1.65 .. 3.95).
	mats.cabin.addBox(0, 1.66, 2.75, 1.88, 0.72, 2.15)
	// Foredeck hatch on cuddy roof.
	mats.darkMetal.addBox(0, 2.05, 3.15, 0.56, 0.08, 0.52)
	mats.glass.addBox(0, 2.08, 3.15, 0.44, 0.04, 0.40)
	// Small oval side portholes on cuddy trunk.
	for _, side := range []float64{-1.0, 1.0} {
		mats.darkMetal.addBox(side*0.95, 1.72, 2.85, 0.05, 0.24, 0.44)
		mats.glass.addBox(side*0.97, 1.72, 2.85, 0.03, 0.16, 0.34)
	}
	// Bow cleat & short pulpit rail.
	mats.steel.addBox(0, 2.06, 4.48, 0.18, 0.09, 0.44)
	mats.darkMetal.addCylinder(mfshbV3(0, 1.96, 4.18), mfshbV3(0, 2.18, 4.18), 0.05, 0.05, 8, true, true)

	// Open-back downeast wheelhouse (z = -0.25 .. 1.85).
	whZ := 0.80
	whW := 2.12
	whD := 2.10
	whBaseY := spec.deckY
	whH := 1.98
	whRoofY := whBaseY + whH

	// Front bulkhead, port & starboard side walls (open aft into working cockpit).
	mats.cabin.addBox(0, whBaseY+whH*0.5, whZ+whD*0.5-0.08, whW, whH, 0.16)
	mats.cabin.addBox(-whW*0.5+0.08, whBaseY+whH*0.5, whZ, 0.16, whH, whD)
	mats.cabin.addBox(whW*0.5-0.08, whBaseY+whH*0.5, whZ, 0.16, whH, whD)
	// Roof with slight aft overhang sheltering the helm.
	mats.cabin.addBox(0, whRoofY+0.06, whZ-0.14, whW+0.20, 0.12, whD+0.48)

	// 3-pane front windshield & side windows.
	winY := whBaseY + 1.38
	for _, ox := range []float64{-0.62, 0.0, 0.62} {
		mats.darkMetal.addBox(ox, winY, whZ+whD*0.5+0.01, 0.56, 0.64, 0.05)
		mats.glass.addBox(ox, winY, whZ+whD*0.5+0.03, 0.46, 0.54, 0.03)
	}
	for _, side := range []float64{-1.0, 1.0} {
		mats.darkMetal.addBox(side*(whW*0.5+0.01), winY, whZ+0.15, 0.05, 0.62, 1.28)
		mats.glass.addBox(side*(whW*0.5+0.03), winY, whZ+0.15, 0.03, 0.50, 1.14)
	}

	// Interior helm console & ship's steering wheel (visible from open aft cockpit).
	mats.deck.addBox(0.45, whBaseY+0.48, whZ+0.55, 0.78, 0.96, 0.48)
	mats.darkMetal.addTorus(0.45, whBaseY+0.98, whZ+0.26, mfshbV3(0, 0, 1), 0.22, 0.028, 14, 8)
	mats.steel.addCylinder(mfshbV3(0.45, whBaseY+0.92, whZ+0.48), mfshbV3(0.45, whBaseY+0.98, whZ+0.24), 0.03, 0.03, 8, true, true)

	// Roof radar arch, radome, VHF whip, and navigation lights.
	archZ := whZ - 0.55
	mats.steel.addCylinder(mfshbV3(-0.92, whRoofY+0.12, archZ), mfshbV3(-0.76, whRoofY+0.95, archZ-0.18), 0.045, 0.04, 10, true, true)
	mats.steel.addCylinder(mfshbV3(0.92, whRoofY+0.12, archZ), mfshbV3(0.76, whRoofY+0.95, archZ-0.18), 0.045, 0.04, 10, true, true)
	mats.steel.addCylinder(mfshbV3(-0.78, whRoofY+0.95, archZ-0.18), mfshbV3(0.78, whRoofY+0.95, archZ-0.18), 0.042, 0.042, 10, true, true)
	mats.cabin.addCylinder(mfshbV3(0, whRoofY+0.98, archZ-0.18), mfshbV3(0, whRoofY+1.16, archZ-0.18), 0.26, 0.24, 14, true, true)
	mats.steel.addCylinder(mfshbV3(0.84, whRoofY+0.12, whZ+0.45), mfshbV3(0.90, whRoofY+1.85, whZ+0.35), 0.014, 0.007, 6, true, true)
	// Short vertical diesel exhaust stack on port wheelhouse edge.
	mats.steel.addCylinder(mfshbV3(-whW*0.5-0.10, whBaseY+0.45, whZ-0.85), mfshbV3(-whW*0.5-0.10, whRoofY+0.68, whZ-0.85), 0.08, 0.075, 10, true, true)

	// Navigation lights: port red, starboard green, white all-round masthead light on arch.
	mats.darkMetal.addBox(-whW*0.5-0.08, whRoofY+0.12, whZ+0.55, 0.16, 0.14, 0.18)
	mats.navPort.addSphere(-whW*0.5-0.10, whRoofY+0.13, whZ+0.62, 0.06, 0.06, 0.06, 10, 8)
	mats.darkMetal.addBox(whW*0.5+0.08, whRoofY+0.12, whZ+0.55, 0.16, 0.14, 0.18)
	mats.navStbd.addSphere(whW*0.5+0.10, whRoofY+0.13, whZ+0.62, 0.06, 0.06, 0.06, 10, 8)
	mats.steel.addCylinder(mfshbV3(0, whRoofY+1.16, archZ-0.18), mfshbV3(0, whRoofY+1.52, archZ-0.18), 0.022, 0.02, 8, true, true)
	mats.navMast.addSphere(0, whRoofY+1.58, archZ-0.18, 0.075, 0.09, 0.075, 10, 8)

	// Starboard hydraulic pot hauler davit & pulley block.
	davitX := 1.48
	davitZ := -0.65
	mats.steel.addCylinder(mfshbV3(davitX, spec.deckY, davitZ), mfshbV3(davitX, spec.deckY+1.65, davitZ), 0.06, 0.055, 10, true, true)
	mats.steel.addCylinder(mfshbV3(davitX, spec.deckY+1.62, davitZ), mfshbV3(davitX+0.52, spec.deckY+1.92, davitZ), 0.05, 0.045, 10, true, true)
	mats.darkMetal.addCylinder(mfshbV3(davitX+0.52, spec.deckY+1.82, davitZ-0.06), mfshbV3(davitX+0.52, spec.deckY+1.82, davitZ+0.06), 0.14, 0.14, 12, true, true)
	// Gunwale hauling roller on starboard washboard.
	mats.steel.addCylinder(mfshbV3(1.56, 1.48, -1.05), mfshbV3(1.56, 1.48, -0.35), 0.055, 0.055, 10, true, true)

	if gear {
		// Stacked rectangular wire lobster traps on aft working cockpit deck.
		trapStack := [][3]float64{
			{-0.72, spec.deckY, -2.55},
			{-0.70, spec.deckY + 0.36, -2.52},
			{-0.68, spec.deckY + 0.72, -2.56},
			{-0.74, spec.deckY, -3.55},
			{-0.72, spec.deckY + 0.36, -3.52},
			{0.62, spec.deckY, -3.35},
		}
		for _, tp := range trapStack {
			yaw := (rng.float64() - 0.5) * 0.18
			mfshbAddLobsterTrap(mats, tp[0], tp[1], tp[2], 0.92, 0.36, 0.58, yaw)
		}

		// Hanging dark rubber side-fender tires along port & starboard hull.
		for _, side := range []float64{-1.0, 1.0} {
			for _, tz := range []float64{-2.6, -0.7, 1.2} {
				t := (tz + 0.5*spec.length) / spec.length
				tx := side * (spec.halfBeamAt(t) + 0.12)
				ty := spec.sheerYAt(t) - 0.34
				mats.darkMetal.addTorus(tx, ty, tz, mfshbV3(1, 0, 0), 0.22, 0.08, 14, 8)
				mats.netRope.addCylinder(mfshbV3(tx, ty+0.20, tz), mfshbV3(side*spec.halfBeamAt(t), spec.sheerYAt(t), tz), 0.015, 0.015, 6, true, true)
			}
		}

		// Cluster of spindle lobster-pot marker buoys & coiled warp line.
		for i := 0; i < 4; i++ {
			bx := 0.72 + (rng.float64()-0.5)*0.42
			bz := -1.85 + float64(i)*0.24
			mats.buoy.addCylinder(mfshbV3(bx, spec.deckY+0.02, bz), mfshbV3(bx, spec.deckY+0.30, bz), 0.11, 0.08, 10, true, true)
			mats.cabin.addCylinder(mfshbV3(bx, spec.deckY+0.30, bz), mfshbV3(bx, spec.deckY+0.52, bz), 0.02, 0.02, 6, true, true)
		}
		mfshbAddCoiledRope(mats.netRope, 0.78, spec.deckY+0.02, -2.45, 0.22, 0.04, 3)
	}
}

// mfshbBuildDory builds a traditional clinker-planked wooden coastal rowing dory/skiff
// with narrow tombstone stern, thwarts, oarlocks & stowed oars, coiled net pile,
// wooden fish box, buoys, and bow fishing lantern.
func mfshbBuildDory(mats *mfshbMaterials, gear bool, rng *mfshbRNG) {
	spec := mfshbHullSpec{
		length:         4.8,
		maxHalfBeam:    0.82,
		sternBeamRatio: 0.36,
		keelBaseY:      0.04,
		waterlineY:     0.28,
		deckY:          0.16,
		sheerSternY:    0.72,
		sheerMidY:      0.58,
		sheerBowY:      0.86,
		bowFlare:       0.12,
		bulwarkThick:   0.055,
		clinkerSteps:   true,
	}
	mfshbAddHull(mats, spec, 18)

	// External wooden keel skeg runner along flat bottom.
	mats.antifoul.addBox(0, 0.03, -0.15, 0.08, 0.06, 3.65)

	// Longitudinal wooden duckboard floor slats inside the dory.
	for _, ox := range []float64{-0.26, -0.13, 0.0, 0.13, 0.26} {
		mats.deck.addBox(ox, spec.deckY+0.025, -0.10, 0.095, 0.03, 3.05)
	}

	// Three transverse wooden thwarts (fore, mid rowing, stern seat) with side knee braces.
	thwarts := []struct {
		z float64
		d float64
	}{
		{1.35, 0.28},
		{0.05, 0.32},
		{-1.45, 0.36},
	}
	for _, th := range thwarts {
		t := (th.z + 0.5*spec.length) / spec.length
		w := (spec.halfBeamAt(t) - 0.06) * 1.88
		y := spec.sheerYAt(t) - 0.16
		mats.deck.addBox(0, y, th.z, w, 0.045, th.d)
		for _, side := range []float64{-1.0, 1.0} {
			mats.deck.addBox(side*(w*0.5-0.06), y-0.08, th.z, 0.07, 0.14, 0.07)
		}
	}

	// Twin galvanized steel oarlocks mounted on midship gunwales.
	for _, side := range []float64{-1.0, 1.0} {
		t := (0.05 + 0.5*spec.length) / spec.length
		gx := side * (spec.halfBeamAt(t) - 0.02)
		gy := spec.sheerYAt(t)
		mats.steel.addCylinder(mfshbV3(gx, gy, -0.25), mfshbV3(gx, gy+0.09, -0.25), 0.018, 0.018, 8, true, true)
		mats.steel.addTorus(gx, gy+0.13, -0.25, mfshbV3(0, 0, 1), 0.045, 0.012, 10, 6)
	}

	// Pair of wooden rowing oars stowed longitudinally across the thwarts.
	for _, side := range []float64{-1.0, 1.0} {
		ox := side * (0.28 + (rng.float64()-0.5)*0.04)
		oy := 0.52
		mats.deck.addCylinder(mfshbV3(ox, oy, -1.65), mfshbV3(ox*0.85, oy+0.06, 1.15), 0.026, 0.022, 10, true, true)
		// Tapered flat oar blade aft.
		mats.deck.addBox(ox, oy, -1.62, 0.14, 0.022, 0.62)
	}

	// Bow samson mooring post, hooded bow fishing lantern, and small port/starboard bow lights.
	mats.deck.addCylinder(mfshbV3(0, spec.deckY, 1.85), mfshbV3(0, 0.92, 1.85), 0.042, 0.038, 10, true, true)
	// Short lantern staff at bow stem.
	mats.steel.addCylinder(mfshbV3(0, 0.78, 2.08), mfshbV3(0, 1.18, 2.08), 0.016, 0.014, 8, true, true)
	mats.darkMetal.addCylinder(mfshbV3(0, 1.04, 2.08), mfshbV3(0, 1.08, 2.08), 0.065, 0.065, 10, true, true)
	mats.navMast.addCylinder(mfshbV3(0, 1.08, 2.08), mfshbV3(0, 1.20, 2.08), 0.052, 0.052, 10, true, true)
	mats.darkMetal.addCylinder(mfshbV3(0, 1.20, 2.08), mfshbV3(0, 1.26, 2.08), 0.072, 0.02, 10, true, true)
	// Small port/starboard gunwale navigation lenses near bow.
	mats.navPort.addSphere(-0.42, 0.78, 1.52, 0.036, 0.036, 0.036, 8, 6)
	mats.navStbd.addSphere(0.42, 0.78, 1.52, 0.036, 0.036, 0.036, 8, 6)

	if gear {
		// Wooden fish box / catch crate resting amidships on floorboards.
		yaw := (rng.float64() - 0.5) * 0.20
		mfshbAddFishCrate(mats, 0.02, spec.deckY+0.04, -0.68, 0.58, 0.28, 0.42, yaw)

		// Coiled fishing net pile draped over aft floorboards & stern seat.
		mats.netRope.addSphere(0.0, spec.deckY+0.18, -1.25, 0.34, 0.16, 0.28, 12, 8)
		mfshbAddCoiledRope(mats.netRope, 0.04, spec.deckY+0.05, 0.72, 0.18, 0.032, 3)

		// Two orange net float buoys tethered near stern gunwale.
		mats.buoy.addSphere(-0.34, spec.deckY+0.26, -1.05, 0.11, 0.11, 0.11, 10, 8)
		mats.buoy.addSphere(0.32, spec.deckY+0.24, -1.18, 0.10, 0.10, 0.10, 10, 8)
	}
}

// mfshbAddFishCrate builds a ribbed open-top commercial fish crate resting at bottomY.
func mfshbAddFishCrate(mats *mfshbMaterials, cx, bottomY, cz, w, h, d, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	ax := mfshbV3(ca, 0, -sa)
	ay := mfshbV3(0, 1, 0)
	az := mfshbV3(sa, 0, ca)
	wall := 0.04
	// Bottom slab.
	mats.buoy.addOrientedBox(mfshbV3(cx, bottomY+wall*0.5, cz), ax, ay, az, w, wall, d)
	// Four perimeter walls.
	mats.buoy.addOrientedBox(mfshbAdd(mfshbV3(cx, bottomY+h*0.5, cz), mfshbScale(az, d*0.5-wall*0.5)), ax, ay, az, w, h, wall)
	mats.buoy.addOrientedBox(mfshbAdd(mfshbV3(cx, bottomY+h*0.5, cz), mfshbScale(az, -d*0.5+wall*0.5)), ax, ay, az, w, h, wall)
	mats.buoy.addOrientedBox(mfshbAdd(mfshbV3(cx, bottomY+h*0.5, cz), mfshbScale(ax, w*0.5-wall*0.5)), ax, ay, az, wall, h, d-2*wall)
	mats.buoy.addOrientedBox(mfshbAdd(mfshbV3(cx, bottomY+h*0.5, cz), mfshbScale(ax, -w*0.5+wall*0.5)), ax, ay, az, wall, h, d-2*wall)
	// Top rim flange.
	mats.cabin.addOrientedBox(mfshbV3(cx, bottomY+h-0.02, cz), ax, ay, az, w+0.03, 0.04, d+0.03)
}

// mfshbAddLobsterTrap builds a slatted rectangular wire lobster trap resting at bottomY.
func mfshbAddLobsterTrap(mats *mfshbMaterials, cx, bottomY, cz, w, h, d, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	ax := mfshbV3(ca, 0, -sa)
	ay := mfshbV3(0, 1, 0)
	az := mfshbV3(sa, 0, ca)
	// Inner dark wire mesh core.
	mats.netRope.addOrientedBox(mfshbV3(cx, bottomY+h*0.5, cz), ax, ay, az, w*0.92, h*0.88, d*0.92)
	// Wooden/galvanized corner skids & perimeter frame rails.
	rail := 0.035
	for _, sy := range []float64{rail * 0.5, h - rail*0.5} {
		for _, sz := range []float64{-d*0.5 + rail*0.5, d*0.5 - rail*0.5} {
			c := mfshbAdd(mfshbV3(cx, bottomY+sy, cz), mfshbScale(az, sz))
			mats.steel.addOrientedBox(c, ax, ay, az, w, rail, rail)
		}
		for _, sx := range []float64{-w*0.5 + rail*0.5, w*0.5 - rail*0.5} {
			c := mfshbAdd(mfshbV3(cx, bottomY+sy, cz), mfshbScale(ax, sx))
			mats.steel.addOrientedBox(c, ax, ay, az, rail, rail, d)
		}
	}
	for _, sx := range []float64{-w*0.5 + rail*0.5, w*0.5 - rail*0.5} {
		for _, sz := range []float64{-d*0.5 + rail*0.5, d*0.5 - rail*0.5} {
			c := mfshbAdd(mfshbAdd(mfshbV3(cx, bottomY+h*0.5, cz), mfshbScale(ax, sx)), mfshbScale(az, sz))
			mats.steel.addOrientedBox(c, ax, ay, az, rail, h, rail)
		}
	}
}

// mfshbAddCoiledRope builds stacked torus coils representing coiled mooring line on deck.
func mfshbAddCoiledRope(sub *mfshbSubmesh, cx, bottomY, cz, outerR, tubeR float64, turns int) {
	for i := 0; i < turns; i++ {
		r := math.Max(tubeR*1.4, outerR-float64(i)*tubeR*1.5)
		y := bottomY + tubeR + float64(i%2)*tubeR*0.75
		sub.addTorus(cx, y, cz, mfshbV3(0, 1, 0), r, tubeR, 16, 8)
	}
}

// mfshbFitAndGround scales the generated boat assembly to the exact target width (X),
// height (Y), and depth (Z), centers it on XZ, grounds minY == 0, and re-normalizes
// all vertex normals cleanly.
func mfshbFitAndGround(mats *mfshbMaterials, targetW, targetH, targetD float64) {
	subs := mfshbAllSubmeshes(mats)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	count := 0
	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
			count++
		}
	}
	if count == 0 {
		return
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, s := range subs {
		for i, p := range s.positions {
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mfshbNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			s.normals[i] = mfshbV3(nx, ny, nz)
		}
	}
}

type mfshbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfshbSubmesh) addVertex(pos, norm math3d.Vec3, u, v float32) uint32 {
	nx, ny, nz := mfshbNormalize3(float64(norm.X), float64(norm.Y), float64(norm.Z))
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, mfshbV3(nx, ny, nz))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mfshbSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := mfshbSub(p1, p0)
	e2 := mfshbSub(p2, p0)
	n := mfshbCross(e1, e2)
	if mfshbLenVec3(n) < 1e-10 {
		n = mfshbCross(mfshbSub(p2, p0), mfshbSub(p3, p0))
	}
	if mfshbLenVec3(n) < 1e-10 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfshbSubmesh) addLoftedGrid(grid [][]math3d.Vec3, flip bool) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	for i := 0; i < rows-1; i++ {
		u0 := float32(i) / float32(rows-1)
		u1 := float32(i+1) / float32(rows-1)
		for j := 0; j < cols-1; j++ {
			v0 := float32(j) / float32(cols-1)
			v1 := float32(j+1) / float32(cols-1)
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p11 := grid[i+1][j+1]
			p01 := grid[i][j+1]
			if flip {
				m.addQuad(p00, p01, p11, p10, u0, v0, u1, v1)
			} else {
				m.addQuad(p00, p10, p11, p01, u0, v0, u1, v1)
			}
		}
	}
}

func (m *mfshbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mfshbV3(cx, cy, cz),
		mfshbV3(1, 0, 0),
		mfshbV3(0, 1, 0),
		mfshbV3(0, 0, 1),
		sx, sy, sz,
	)
}

func (m *mfshbSubmesh) addOrientedBox(center, ax, ay, az math3d.Vec3, sx, sy, sz float64) {
	hx := mfshbScale(mfshbNormalizeVec3(ax), sx*0.5)
	hy := mfshbScale(mfshbNormalizeVec3(ay), sy*0.5)
	hz := mfshbScale(mfshbNormalizeVec3(az), sz*0.5)

	pt := func(ix, iy, iz float64) math3d.Vec3 {
		return mfshbAdd(center, mfshbAdd(mfshbScale(hx, ix), mfshbAdd(mfshbScale(hy, iy), mfshbScale(hz, iz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// Outward CCW faces.
	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func (m *mfshbSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mfshbSub(p1, p0)
	length := mfshbLenVec3(axis)
	if length < 1e-8 {
		return
	}
	dir := mfshbScale(axis, 1.0/length)
	u, v := mfshbOrthoBasis(dir)

	base := uint32(len(m.positions))
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mfshbAdd(mfshbScale(u, ca), mfshbScale(v, sa))
		norm := mfshbNormalizeVec3(mfshbAdd(radial, mfshbScale(dir, slope)))
		q0 := mfshbAdd(p0, mfshbScale(radial, r0))
		q1 := mfshbAdd(p1, mfshbScale(radial, r1))
		m.addVertex(q0, norm, float32(frac), 0)
		m.addVertex(q1, norm, float32(frac), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Check winding: (q0_next - q0) is +tangent, (q1 - q0) is +dir; since u x v = dir,
		// tangent x dir = +radial, so (i0, i2, i3) and (i0, i3, i1) wind outward.
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mfshbScale(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfshbAdd(mfshbScale(u, ca), mfshbScale(v, sa))
			q := mfshbAdd(p0, mfshbScale(radial, r0))
			m.addVertex(q, n0, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mfshbAdd(mfshbScale(u, ca), mfshbScale(v, sa))
			q := mfshbAdd(p1, mfshbScale(radial, r1))
			m.addVertex(q, dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (m *mfshbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(mfshbV3(px, py, pz), mfshbV3(nx, ny, nz), float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if r < rings-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mfshbSubmesh) addTorus(cx, cy, cz float64, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	nAxis := mfshbNormalizeVec3(axis)
	u, v := mfshbOrthoBasis(nAxis)
	center := mfshbV3(cx, cy, cz)
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := mfshbAdd(mfshbScale(u, ct), mfshbScale(v, st))
		ringCenter := mfshbAdd(center, mfshbScale(ringDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			tubeDir := mfshbAdd(mfshbScale(ringDir, cp), mfshbScale(nAxis, sp))
			pos := mfshbAdd(ringCenter, mfshbScale(tubeDir, minorR))
			m.addVertex(pos, tubeDir, float32(uf), float32(vf))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
		}
	}
}

// Deterministic SplitMix64 PRNG.
type mfshbRNG struct {
	state uint64
}

func mfshbNewRNG(seed int64) *mfshbRNG {
	return &mfshbRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mfshbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfshbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mfshbV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mfshbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mfshbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mfshbScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(float64(v.X) * s),
		Y: float32(float64(v.Y) * s),
		Z: float32(float64(v.Z) * s),
	}
}

func mfshbLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mfshbAdd(mfshbScale(a, 1-t), mfshbScale(b, t))
}

func mfshbCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mfshbV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mfshbLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mfshbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfshbNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mfshbNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mfshbV3(nx, ny, nz)
}

func mfshbOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mfshbV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mfshbV3(1, 0, 0)
	}
	u := mfshbNormalizeVec3(mfshbCross(up, n))
	v := mfshbNormalizeVec3(mfshbCross(n, u))
	return u, v
}

func mfshbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfshbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mfshbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfishingboat-*.tmp")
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
