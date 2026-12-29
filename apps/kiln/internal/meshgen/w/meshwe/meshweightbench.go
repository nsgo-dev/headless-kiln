package meshwe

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

var MeshweightbenchCommand = &clikit.Command{
	Name:    "meshweightbench",
	Summary: "Generate procedural gym weight bench, incline FID bench, and power cage GLBs with barbells and weight plates",
	Define:  mwgbnDefine,
}

const (
	mwgbnDefaultStyle   = "olympic"
	mwgbnDefaultPlates  = 3
	mwgbnDefaultIncline = 0.0
	mwgbnDefaultSeed    = int64(1)
	mwgbnMinPlates      = 0
	mwgbnMaxPlates      = 5
	mwgbnMinIncline     = 0.0
	mwgbnMaxIncline     = 75.0
	mwgbnMaxDim         = 5.0
)

type mwgbnOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Plates     int
	Incline    float64
	InclineSet bool
	Seed       int64
}

type mwgbnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Plates    int        `json:"plates"`
	Incline   float64    `json:"incline"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwgbnResult struct {
	clikit.Result
	mwgbnReport
}

func mwgbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		plates  int
		incline float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwgbnDefaultStyle, "bench `style`: olympic, incline, or cage")
	fs.Float64Var(&width, "width", 0, "overall frame `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall bench or cage `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall upright or frame `height` in meters (0 uses style default)")
	fs.IntVar(&plates, "plates", mwgbnDefaultPlates, "weight `plates` per side of the barbell (0..5)")
	fs.Float64Var(&incline, "incline", mwgbnDefaultIncline, "backrest `incline` angle in degrees (0..75; defaults to 35 for incline style)")
	fs.Int64Var(&seed, "seed", mwgbnDefaultSeed, "deterministic PRNG `seed` for subtle prop orientation variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh weightbench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh weightbench needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mwgbnValidStyle(style) {
			return clikit.Usagef("-style must be olympic, incline, or cage, got %q", style)
		}
		if err := mwgbnValidateDim("-width", width); err != nil {
			return err
		}
		if err := mwgbnValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := mwgbnValidateDim("-height", height); err != nil {
			return err
		}
		if plates < mwgbnMinPlates || plates > mwgbnMaxPlates {
			return clikit.Usagef("-plates must be in [%d, %d], got %d", mwgbnMinPlates, mwgbnMaxPlates, plates)
		}
		if math.IsNaN(incline) || math.IsInf(incline, 0) || incline < mwgbnMinIncline || incline > mwgbnMaxIncline {
			return clikit.Usagef("-incline must be in [%v, %v], got %v", mwgbnMinIncline, mwgbnMaxIncline, incline)
		}

		inclineSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "incline" {
				inclineSet = true
			}
		})

		opts := mwgbnOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Plates:     plates,
			Incline:    incline,
			InclineSet: inclineSet,
			Seed:       seed,
		}

		rep, err := mwgbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwgbnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshweightbench"},
			mwgbnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, plates=%d, incline=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Plates, rep.Incline, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwgbnValidStyle(style string) bool {
	switch style {
	case "olympic", "incline", "cage":
		return true
	default:
		return false
	}
}

func mwgbnValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > mwgbnMaxDim {
		return clikit.Usagef("%s must be 0 (default) or in (0, %v], got %v", name, mwgbnMaxDim, v)
	}
	return nil
}

type mwgbnNormalizedOpts struct {
	style   string
	width   float64
	depth   float64
	height  float64
	plates  int
	incline float64
	seed    int64
}

func mwgbnStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "incline":
		return 0.72, 1.50, 0.48
	case "cage":
		return 1.32, 1.60, 2.22
	default: // olympic
		return 1.26, 1.65, 1.30
	}
}

func mwgbnNormalizeOptions(opts mwgbnOptions) (mwgbnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwgbnDefaultStyle
	}
	if !mwgbnValidStyle(style) {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mwgbnStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > mwgbnMaxDim {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: invalid width %v", opts.Width)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 || d > mwgbnMaxDim {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > mwgbnMaxDim {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: invalid height %v", opts.Height)
	}
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}

	if opts.Plates < mwgbnMinPlates || opts.Plates > mwgbnMaxPlates {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: plates must be in [%d, %d], got %d", mwgbnMinPlates, mwgbnMaxPlates, opts.Plates)
	}

	incline := opts.Incline
	if !opts.InclineSet && incline == 0 && style == "incline" {
		incline = 35.0
	}
	if math.IsNaN(incline) || math.IsInf(incline, 0) || incline < mwgbnMinIncline || incline > mwgbnMaxIncline {
		return mwgbnNormalizedOpts{}, fmt.Errorf("gen mesh weightbench: incline must be in [%v, %v], got %v", mwgbnMinIncline, mwgbnMaxIncline, incline)
	}

	return mwgbnNormalizedOpts{
		style:   style,
		width:   w,
		depth:   d,
		height:  h,
		plates:  opts.Plates,
		incline: incline,
		seed:    opts.Seed,
	}, nil
}

type mwgbnMaterials struct {
	frame     *mwgbnSubmesh
	accent    *mwgbnSubmesh
	leather   *mwgbnSubmesh
	chrome    *mwgbnSubmesh
	iron      *mwgbnSubmesh
	rubber    *mwgbnSubmesh
	plateRed  *mwgbnSubmesh
	plateBlue *mwgbnSubmesh
}

func mwgbnBuild(opts mwgbnOptions) (*scenemodel.Built, mwgbnReport, error) {
	cfg, err := mwgbnNormalizeOptions(opts)
	if err != nil {
		return nil, mwgbnReport{}, err
	}

	mats := &mwgbnMaterials{
		frame:     &mwgbnSubmesh{},
		accent:    &mwgbnSubmesh{},
		leather:   &mwgbnSubmesh{},
		chrome:    &mwgbnSubmesh{},
		iron:      &mwgbnSubmesh{},
		rubber:    &mwgbnSubmesh{},
		plateRed:  &mwgbnSubmesh{},
		plateBlue: &mwgbnSubmesh{},
	}
	rng := mwgbnNewRNG(cfg.seed)

	switch cfg.style {
	case "olympic":
		mwgbnBuildOlympic(cfg, rng, mats)
	case "incline":
		mwgbnBuildIncline(cfg, rng, mats)
	case "cage":
		mwgbnBuildCage(cfg, rng, mats)
	}

	allSubs := []*mwgbnSubmesh{
		mats.frame, mats.accent, mats.leather, mats.chrome,
		mats.iron, mats.rubber, mats.plateRed, mats.plateBlue,
	}

	// Ground geometry cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	type mwgbnMatSpec struct {
		name  string
		mesh  *mwgbnSubmesh
		color [3]float32
		rough float32
		metal float32
	}

	specs := []mwgbnMatSpec{
		{name: "weightbench_frame", mesh: mats.frame, color: [3]float32{0.11, 0.115, 0.125}, rough: 0.48, metal: 0.72},
		{name: "weightbench_accent", mesh: mats.accent, color: [3]float32{0.58, 0.08, 0.08}, rough: 0.36, metal: 0.45},
		{name: "weightbench_leather", mesh: mats.leather, color: [3]float32{0.08, 0.08, 0.09}, rough: 0.55, metal: 0.02},
		{name: "weightbench_chrome", mesh: mats.chrome, color: [3]float32{0.78, 0.80, 0.83}, rough: 0.20, metal: 0.95},
		{name: "weightbench_iron", mesh: mats.iron, color: [3]float32{0.16, 0.165, 0.175}, rough: 0.62, metal: 0.80},
		{name: "weightbench_rubber", mesh: mats.rubber, color: [3]float32{0.06, 0.06, 0.065}, rough: 0.85, metal: 0.02},
		{name: "weightbench_plate_red", mesh: mats.plateRed, color: [3]float32{0.65, 0.10, 0.10}, rough: 0.58, metal: 0.05},
		{name: "weightbench_plate_blue", mesh: mats.plateBlue, color: [3]float32{0.10, 0.28, 0.62}, rough: 0.58, metal: 0.05},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.name,
			BaseColor: math3d.Vec4{
				X: s.color[0],
				Y: s.color[1],
				Z: s.color[2],
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("weightbench")
	if err := root.AddChild(node); err != nil {
		return nil, mwgbnReport{}, fmt.Errorf("gen mesh weightbench: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"weightbench": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "weightbench",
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

	rep := mwgbnReport{
		Style:     cfg.style,
		Width:     mwgbnCleanZero(cfg.width),
		Depth:     mwgbnCleanZero(cfg.depth),
		Height:    mwgbnCleanZero(cfg.height),
		Plates:    cfg.plates,
		Incline:   mwgbnCleanZero(cfg.incline),
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwgbnCleanVec3(bMin),
		BoundsMax: mwgbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwgbnWriteGLB(outPath string, opts mwgbnOptions) (mwgbnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwgbnReport{}, errors.New("gen mesh weightbench: output path is required")
	}

	built, rep, err := mwgbnBuild(opts)
	if err != nil {
		return mwgbnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwgbnReport{}, fmt.Errorf("gen mesh weightbench: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwgbnReport{}, fmt.Errorf("gen mesh weightbench: mkdir: %w", err)
	}
	if err := mwgbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwgbnReport{}, fmt.Errorf("gen mesh weightbench: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style Builders
// -----------------------------------------------------------------------------

func mwgbnBuildOlympic(cfg mwgbnNormalizedOpts, rng *mwgbnRNG, m *mwgbnMaterials) {
	// Commercial flat/incline Olympic bench press station:
	// Wide steel base, twin upright stanchions with dual-level J-cups, spotter safety arms,
	// rear spotter platform, side plate storage horns, bench pad, and loaded Olympic barbell.
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	halfW := w * 0.5
	tube := 0.075
	footH := 0.024
	baseY := footH + tube*0.5
	uprightZ := -d * 0.24
	rearZ := -d * 0.48
	frontZ := d * 0.44

	// Twin longitudinal side rails under uprights.
	for _, sx := range []float64{-1, 1} {
		x := sx * halfW
		m.frame.addBox([3]float64{x, baseY, (rearZ + uprightZ + 0.34) * 0.5}, [3]float64{tube, tube, (uprightZ + 0.34) - rearZ})
		// Rubber floor feet at rear and front of each side rail.
		mwgbnAddRubberFoot(m, x, rearZ+0.05, 0.11, 0.13, footH)
		mwgbnAddRubberFoot(m, x, uprightZ+0.30, 0.11, 0.13, footH)

		// Main vertical stanchion post (slightly canted back 3 degrees for bar clearance).
		postBot := [3]float64{x, baseY, uprightZ}
		postTop := [3]float64{x, h, uprightZ - 0.05}
		m.frame.addBeam(postBot, postTop, tube, tube)
		// Rubber top cap on upright.
		m.rubber.addBox([3]float64{x, h + 0.010, uprightZ - 0.05}, [3]float64{tube + 0.008, 0.020, tube + 0.008})

		// Angled rear gusset brace from rear base rail to upper stanchion.
		braceBot := [3]float64{x, baseY + 0.02, rearZ + 0.05}
		braceTop := [3]float64{x, h * 0.72, uprightZ - 0.04}
		m.frame.addBeam(braceBot, braceTop, tube*0.75, tube*0.75)

		// Red steel corner gusset plate at base of upright.
		m.accent.addBox([3]float64{x, baseY + 0.09, uprightZ - 0.08}, [3]float64{tube * 0.35, 0.14, 0.14})

		// Dual-height stepped J-cup bar catches (upper and lower rack positions).
		for _, lvl := range []float64{0.82, 0.94} {
			jy := h * lvl
			jz := uprightZ - 0.05*lvl + tube*0.5 + 0.032
			mwgbnAddJCup(m, x, jy, jz, tube, 1)
		}

		// Chrome hole-index studs along upright face.
		for k := 0; k < 6; k++ {
			t := 0.35 + float64(k)*0.095
			py := h * t
			pz := uprightZ - 0.05*t
			m.chrome.addCylinder([3]float64{x - tube*0.52, py, pz}, [3]float64{x + tube*0.52, py, pz}, 0.008, 0.008, 8, true, true)
		}

		// Forward spotter safety catch arm at mid-bench height.
		spotY := math.Max(0.62, h*0.52)
		spotLen := 0.38
		m.frame.addBox([3]float64{x, spotY, uprightZ + spotLen*0.5}, [3]float64{tube * 0.82, 0.055, spotLen})
		m.rubber.addBox([3]float64{x, spotY + 0.033, uprightZ + spotLen*0.5}, [3]float64{tube * 0.86, 0.014, spotLen - 0.02})
		m.accent.addBox([3]float64{x, spotY + 0.035, uprightZ + spotLen - 0.015}, [3]float64{tube * 0.88, 0.055, 0.024})
		m.chrome.addCylinder([3]float64{x - tube*0.65, spotY, uprightZ - 0.02}, [3]float64{x + tube*0.65, spotY, uprightZ - 0.02}, 0.010, 0.010, 8, true, true)

		// Rear plate storage horns (2 per side on outer face of rear brace).
		for hi, hf := range []float64{0.34, 0.62} {
			anchor := mwgbnLerp3(braceBot, braceTop, hf)
			hornStart := [3]float64{anchor[0] + sx*tube*0.42, anchor[1], anchor[2]}
			hornEnd := [3]float64{anchor[0] + sx*(tube*0.42+0.24), anchor[1] + 0.018, anchor[2]}
			m.chrome.addCylinder(hornStart, hornEnd, 0.024, 0.024, 12, true, true)
			m.rubber.addCylinder(hornStart, mwgbnLerp3(hornStart, hornEnd, 0.14), 0.036, 0.036, 12, true, true)

			// Place 1 spare cast-iron plate on lower horn if plates > 0.
			if cfg.plates > 0 && hi == 0 {
				platePos := mwgbnLerp3(hornStart, hornEnd, 0.36)
				mwgbnAddWeightPlate(m, platePos, [3]float64{sx, 0, 0}, 0.195, 0.034, false, 0, rng.float01()*math.Pi*2)
			}
		}
	}

	// Rear cross-tie beam and elevated spotter stand platform.
	m.frame.addBox([3]float64{0, baseY, rearZ + 0.05}, [3]float64{w, tube, tube})
	m.frame.addBox([3]float64{0, baseY, uprightZ}, [3]float64{w, tube * 0.85, tube * 0.85})
	// Spotter foot platform behind head of bench.
	platZ := rearZ - 0.08
	m.frame.addBox([3]float64{0, baseY - 0.01, platZ}, [3]float64{w * 0.56, 0.035, 0.26})
	m.rubber.addBox([3]float64{0, baseY + 0.012, platZ}, [3]float64{w * 0.52, 0.012, 0.22})
	mwgbnAddRubberFoot(m, -w*0.24, platZ-0.08, 0.09, 0.09, footH)
	mwgbnAddRubberFoot(m, w*0.24, platZ-0.08, 0.09, 0.09, footH)

	// Center bench spine & pads extending forward from upright cross-tie.
	benchY := 0.45
	mwgbnAddBenchChassis(m, 0, benchY, uprightZ+0.06, frontZ, 0.30, cfg.incline, false, cfg.incline > 0.5)

	// Loaded Olympic barbell resting in the upper J-cups.
	barY := h*0.94 + 0.016
	barZ := uprightZ - 0.05*0.94 + tube*0.5 + 0.044
	barLen := math.Max(2.20, w+0.92)
	mwgbnAddOlympicBarbell(m, [3]float64{0, barY, barZ}, barLen, 0.41, cfg.plates, false, rng)
}

func mwgbnBuildIncline(cfg mwgbnNormalizedOpts, rng *mwgbnRNG, m *mwgbnMaterials) {
	// Adjustable multi-angle FID bench with notched steel ladder strut, rear transport wheels,
	// front leg-hold roller, plus a companion 2-tier hex dumbbell rack and optional floor barbell.
	benchX := -0.34
	benchW := math.Min(0.42, math.Max(0.28, cfg.width*0.44))
	benchY := math.Max(0.40, math.Min(0.62, cfg.height))
	d := cfg.depth

	zRear := -d * 0.46
	zFront := d * 0.46

	// Build FID bench with ladder adjustment, rear transport wheels, and front decline leg roller.
	mwgbnAddBenchChassis(m, benchX, benchY, zRear, zFront, benchW, cfg.incline, true, true)

	// Front padded leg-hold / ankle-catch T-bar on FID bench.
	rollerZ := zFront + 0.07
	m.frame.addBeam([3]float64{benchX, benchY - 0.14, zFront - 0.05}, [3]float64{benchX, benchY - 0.06, rollerZ}, 0.048, 0.048)
	m.chrome.addCylinder([3]float64{benchX - 0.22, benchY - 0.06, rollerZ}, [3]float64{benchX + 0.22, benchY - 0.06, rollerZ}, 0.016, 0.016, 10, true, true)
	for _, sx := range []float64{-1, 1} {
		m.rubber.addCylinder(
			[3]float64{benchX + sx*0.045, benchY - 0.06, rollerZ},
			[3]float64{benchX + sx*0.20, benchY - 0.06, rollerZ},
			0.048, 0.048, 12, true, true,
		)
	}

	// Companion 2-tier heavy steel dumbbell rack positioned neatly to the right (+X).
	rackX := benchX + math.Max(0.86, cfg.width+0.18)
	rackW := 0.44
	rackLen := math.Min(1.26, d*0.86)
	rackH := 0.78
	footH := 0.022
	tube := 0.055

	for _, sz := range []float64{-1, 1} {
		z := sz * (rackLen * 0.5)
		// Base skid foot running along X.
		m.frame.addBox([3]float64{rackX, footH + tube*0.5, z}, [3]float64{rackW, tube, tube})
		mwgbnAddRubberFoot(m, rackX-rackW*0.44, z, 0.09, 0.09, footH)
		mwgbnAddRubberFoot(m, rackX+rackW*0.44, z, 0.09, 0.09, footH)

		// Slanted A-frame side upright posts.
		m.frame.addBeam([3]float64{rackX - rackW*0.38, footH + tube, z}, [3]float64{rackX - rackW*0.18, rackH, z}, tube, tube)
		m.frame.addBeam([3]float64{rackX + rackW*0.38, footH + tube, z}, [3]float64{rackX + rackW*0.14, rackH, z}, tube, tube)
		// Top tie and red side gusset.
		m.frame.addBox([3]float64{rackX - 0.02, rackH, z}, [3]float64{rackW * 0.42, tube * 0.85, tube})
		m.accent.addBox([3]float64{rackX, rackH * 0.52, z}, [3]float64{rackW * 0.56, 0.09, tube * 0.45})
	}

	// Two angled dumbbell trays (lower tier heavier, upper tier lighter).
	tiers := []struct {
		y     float64
		xOff  float64
		headR float64
		headW float64
	}{
		{y: 0.34, xOff: -0.02, headR: 0.072, headW: 0.068},
		{y: 0.68, xOff: -0.05, headR: 0.058, headW: 0.054},
	}
	for ti, tier := range tiers {
		trayX := rackX + tier.xOff
		// Front and back angled rail bars with lip.
		m.frame.addBox([3]float64{trayX - 0.09, tier.y, 0}, [3]float64{0.032, 0.045, rackLen})
		m.frame.addBox([3]float64{trayX + 0.09, tier.y + 0.024, 0}, [3]float64{0.032, 0.045, rackLen})
		m.rubber.addBox([3]float64{trayX - 0.09, tier.y + 0.026, 0}, [3]float64{0.034, 0.010, rackLen - 0.04})
		m.rubber.addBox([3]float64{trayX + 0.09, tier.y + 0.050, 0}, [3]float64{0.034, 0.010, rackLen - 0.04})

		// 5 graduated hex dumbbells seated along each tray.
		numDB := 5
		for i := 0; i < numDB; i++ {
			t := float64(i) / float64(numDB-1)
			dz := -rackLen*0.39 + t*(rackLen*0.78)
			scale := 0.88 + 0.24*t
			hr := tier.headR * scale
			hw := tier.headW * scale
			rot := (rng.float01() - 0.5) * 0.35
			mwgbnAddHexDumbbell(m, [3]float64{trayX, tier.y + 0.035 + hr*0.86, dz}, hr, hw, 0.13, rot)
			_ = ti
		}
	}

	// If plates > 0, place a loaded compact Olympic barbell on floor rubber cradles in front of the station.
	if cfg.plates > 0 {
		barZ := zFront + 0.36
		barX := (benchX + rackX) * 0.5
		barY := 0.225 // matches standard 45 lb plate radius resting on floor
		// Two rubber barbell floor saddles.
		for _, sx := range []float64{-0.38, 0.38} {
			m.rubber.addBox([3]float64{barX + sx, 0.022, barZ}, [3]float64{0.10, 0.044, 0.14})
		}
		mwgbnAddOlympicBarbell(m, [3]float64{barX, barY, barZ}, 1.82, 0.34, cfg.plates, false, rng)
	}
}

func mwgbnBuildCage(cfg mwgbnNormalizedOpts, rng *mwgbnRNG, m *mwgbnMaterials) {
	// Full 4-post commercial steel power rack squat/bench cage:
	// 4 vertical posts, top frame + multi-grip pull-up bar, pin-pipe safety spotter bars,
	// J-cups, loaded barbell with competition bumper plates, rear storage horns, and utility bench inside.
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	halfW := w * 0.5
	halfD := d * 0.5
	tube := 0.075
	footH := 0.026
	baseY := footH + tube*0.5

	// Four corner posts with wide bolted rubber feet and red corner gussets.
	for _, sx := range []float64{-1, 1} {
		x := sx * halfW
		// Longitudinal base runner along Z.
		m.frame.addBox([3]float64{x, baseY, 0}, [3]float64{tube, tube, d + 0.16})
		// Top longitudinal rail along Z.
		m.frame.addBox([3]float64{x, h - tube*0.5, 0}, [3]float64{tube, tube, d + 0.04})

		for _, sz := range []float64{-1, 1} {
			z := sz * halfD
			mwgbnAddRubberFoot(m, x, z, 0.15, 0.15, footH)
			// Main vertical steel column.
			m.frame.addBox([3]float64{x, h*0.5 + footH*0.5, z}, [3]float64{tube, h - footH, tube})
			// Top rubber end plug.
			m.rubber.addBox([3]float64{x, h + 0.008, z}, [3]float64{tube + 0.006, 0.016, tube + 0.006})
			// Corner triangular-style red gusset plates at top and bottom.
			m.accent.addBox([3]float64{x, baseY + 0.095, z - sz*0.095}, [3]float64{tube * 0.32, 0.15, 0.15})
			m.accent.addBox([3]float64{x, h - tube - 0.075, z - sz*0.095}, [3]float64{tube * 0.32, 0.14, 0.15})
		}

		// Chrome alignment pin studs along front post.
		for k := 0; k < 10; k++ {
			py := 0.42 + float64(k)*(h-0.75)/9.0
			m.chrome.addCylinder([3]float64{x - tube*0.52, py, halfD}, [3]float64{x + tube*0.52, py, halfD}, 0.008, 0.008, 8, true, true)
		}

		// Full-depth pin-pipe safety spotter bar spanning front and rear posts.
		spotY := math.Min(h*0.36, 0.74)
		m.chrome.addCylinder([3]float64{x, spotY, -halfD - 0.04}, [3]float64{x, spotY, halfD + 0.06}, 0.018, 0.018, 12, true, true)
		m.frame.addCylinder([3]float64{x, spotY, -halfD + tube*0.55}, [3]float64{x, spotY, halfD - tube*0.55}, 0.028, 0.028, 12, true, true)
		m.rubber.addBox([3]float64{x, spotY + 0.028, 0}, [3]float64{0.036, 0.010, d - tube*1.4})

		// Front J-cup mounted inside/front of front post (or rear post for benching).
		barY := math.Min(h*0.48, 1.06)
		mwgbnAddJCup(m, x, barY-0.016, -halfD+tube*0.5+0.032, tube, 1)

		// Rear plate storage horns on outer sides of back posts (2 tiers).
		for hi, hy := range []float64{0.42, 0.88} {
			hornStart := [3]float64{x + sx*tube*0.5, hy, -halfD}
			hornEnd := [3]float64{x + sx*(tube*0.5+0.26), hy + 0.012, -halfD}
			m.chrome.addCylinder(hornStart, hornEnd, 0.024, 0.024, 12, true, true)
			m.rubber.addCylinder(hornStart, mwgbnLerp3(hornStart, hornEnd, 0.14), 0.038, 0.038, 12, true, true)
			if cfg.plates > 0 && hi == 0 {
				platePos := mwgbnLerp3(hornStart, hornEnd, 0.38)
				mwgbnAddWeightPlate(m, platePos, [3]float64{sx, 0, 0}, 0.225, 0.042, true, 1, rng.float01()*math.Pi*2)
			}
		}
	}

	// Rear lower and upper cross-beams.
	m.frame.addBox([3]float64{0, baseY, -halfD}, [3]float64{w, tube, tube})
	m.frame.addBox([3]float64{0, h - tube*0.5, -halfD}, [3]float64{w, tube, tube})
	// Red overhead brand nameplate on rear top crossbeam.
	m.accent.addBox([3]float64{0, h - tube*0.5, -halfD + tube*0.52}, [3]float64{w * 0.42, tube * 0.72, 0.014})

	// Multi-grip pull-up bar across front top beam.
	pullY := h - tube*0.45
	pullZ := halfD + 0.06
	m.frame.addBox([3]float64{0, h - tube*0.5, halfD}, [3]float64{w, tube * 0.85, tube * 0.85})
	m.chrome.addCylinder([3]float64{-halfW + tube*0.5, pullY, pullZ}, [3]float64{halfW - tube*0.5, pullY, pullZ}, 0.017, 0.017, 12, true, true)
	for _, sx := range []float64{-1, 1} {
		// Side mounting brackets for pull-up bar.
		m.frame.addBox([3]float64{sx * (halfW - tube*0.7), pullY, halfD + 0.03}, [3]float64{0.032, 0.055, 0.085})
		// Neutral-grip parallel handles extending forward.
		gx := sx * 0.26
		m.chrome.addCylinder([3]float64{gx, pullY, halfD}, [3]float64{gx, pullY, pullZ + 0.14}, 0.016, 0.016, 10, true, true)
		m.rubber.addCylinder([3]float64{gx, pullY, pullZ + 0.02}, [3]float64{gx, pullY, pullZ + 0.13}, 0.021, 0.021, 10, true, true)
		// Outer rubber grip sleeves on main pull-up bar.
		m.rubber.addCylinder([3]float64{sx * 0.34, pullY, pullZ}, [3]float64{sx * 0.52, pullY, pullZ}, 0.021, 0.021, 10, true, true)
	}

	// Utility bench centered inside the cage.
	benchZRear := -halfD + 0.24
	benchZFront := halfD + 0.16
	mwgbnAddBenchChassis(m, 0, 0.45, benchZRear, benchZFront, 0.30, cfg.incline, true, cfg.incline > 0.5)

	// Loaded Olympic barbell with competition bumper plates resting on the rear-post J-cups.
	barY := math.Min(h*0.48, 1.06)
	barZ := -halfD + tube*0.5 + 0.044
	barLen := math.Max(2.20, w+0.88)
	mwgbnAddOlympicBarbell(m, [3]float64{0, barY, barZ}, barLen, 0.41, cfg.plates, true, rng)
}

// -----------------------------------------------------------------------------
// Reusable Gym Sub-Assemblies
// -----------------------------------------------------------------------------

func mwgbnAddRubberFoot(m *mwgbnMaterials, x, z, w, d, h float64) {
	// Thick beveled rubber floor pad with steel top mounting plate.
	m.rubber.addBox([3]float64{x, h * 0.38, z}, [3]float64{w, h * 0.76, d})
	m.frame.addBox([3]float64{x, h * 0.88, z}, [3]float64{w * 0.88, h * 0.24, d * 0.88})
}

func mwgbnAddJCup(m *mwgbnMaterials, x, y, z, postW, dirZ float64) {
	// Heavy-duty steel J-cup bracket wrapping the upright with UHMW rubber bar cradle.
	m.accent.addBox([3]float64{x, y - 0.035, z - dirZ*0.048}, [3]float64{postW + 0.024, 0.15, 0.022})
	// Lower cradle shelf.
	m.accent.addBox([3]float64{x, y - 0.032, z + dirZ*0.012}, [3]float64{postW * 0.86, 0.024, 0.095})
	// Front retaining lip.
	m.accent.addBox([3]float64{x, y + 0.008, z + dirZ*0.052}, [3]float64{postW * 0.86, 0.068, 0.020})
	// Protective black UHMW rubber wear pad inside the J-cup.
	m.rubber.addBox([3]float64{x, y - 0.015, z + dirZ*0.012}, [3]float64{postW * 0.88, 0.012, 0.072})
	m.rubber.addBox([3]float64{x, y + 0.010, z + dirZ*0.039}, [3]float64{postW * 0.88, 0.052, 0.010})
}

func mwgbnAddBenchChassis(m *mwgbnMaterials, x, benchY, zRear, zFront, padW, inclineDeg float64, hasWheels, hasLadder bool) {
	// Steel spine, front/rear stabilizer feet, hinged backrest & seat pads, and optional ladder + wheels.
	footH := 0.022
	spineH := 0.062
	spineW := 0.056
	spineY := benchY - 0.12
	lenZ := zFront - zRear
	midZ := (zRear + zFront) * 0.5

	// Main horizontal steel spine.
	m.frame.addBox([3]float64{x, spineY, midZ}, [3]float64{spineW, spineH, lenZ * 0.86})

	// Rear stabilizer leg & wide cross-bar.
	rearLegZ := zRear + lenZ*0.14
	m.frame.addBox([3]float64{x, (footH + spineY) * 0.5, rearLegZ}, [3]float64{spineW, spineY - footH, spineW})
	m.frame.addBox([3]float64{x, footH + 0.026, rearLegZ}, [3]float64{padW * 1.55, 0.052, 0.058})
	mwgbnAddRubberFoot(m, x-padW*0.72, rearLegZ, 0.08, 0.09, footH)
	mwgbnAddRubberFoot(m, x+padW*0.72, rearLegZ, 0.08, 0.09, footH)

	// Front stabilizer leg & foot cross-bar.
	frontLegZ := zFront - lenZ*0.12
	m.frame.addBox([3]float64{x, (footH + spineY) * 0.5, frontLegZ}, [3]float64{spineW, spineY - footH, spineW})
	m.frame.addBox([3]float64{x, footH + 0.026, frontLegZ}, [3]float64{padW * 1.25, 0.052, 0.058})
	mwgbnAddRubberFoot(m, x-padW*0.56, frontLegZ, 0.08, 0.09, footH)
	mwgbnAddRubberFoot(m, x+padW*0.56, frontLegZ, 0.08, 0.09, footH)

	if hasWheels {
		// Rear transport wheels on chrome axle.
		wheelZ := rearLegZ - 0.055
		wheelY := 0.044
		m.chrome.addCylinder([3]float64{x - padW*0.68, wheelY, wheelZ}, [3]float64{x + padW*0.68, wheelY, wheelZ}, 0.009, 0.009, 8, true, true)
		for _, sx := range []float64{-1, 1} {
			wx := x + sx*padW*0.58
			m.rubber.addCylinder([3]float64{wx - 0.014, wheelY, wheelZ}, [3]float64{wx + 0.014, wheelY, wheelZ}, 0.044, 0.044, 14, true, true)
			m.accent.addCylinder([3]float64{wx - 0.016, wheelY, wheelZ}, [3]float64{wx + 0.016, wheelY, wheelZ}, 0.018, 0.018, 10, true, true)
		}
		// Front knurled chrome transport handle.
		m.frame.addBox([3]float64{x, footH + 0.04, frontLegZ + 0.055}, [3]float64{0.034, 0.034, 0.09})
		m.chrome.addCylinder([3]float64{x - 0.09, footH + 0.04, frontLegZ + 0.095}, [3]float64{x + 0.09, footH + 0.04, frontLegZ + 0.095}, 0.013, 0.013, 10, true, true)
	}

	// Pad geometry: split into seat cushion (front) and backrest cushion (rear, pivoted at hingeZ).
	seatLen := lenZ * 0.27
	backLen := lenZ * 0.65
	padThick := 0.068
	hingeZ := zFront - seatLen - 0.04
	hingeY := benchY - padThick*0.5 - 0.015

	// Seat pad (slight ergonomic upward tilt when inclined).
	seatTilt := 0.0
	if inclineDeg > 10 {
		seatTilt = math.Min(15.0, inclineDeg*0.25) * math.Pi / 180.0
	}
	seatFwd := [3]float64{0, math.Sin(seatTilt), math.Cos(seatTilt)}
	seatUp := [3]float64{0, math.Cos(seatTilt), -math.Sin(seatTilt)}
	seatCenter := [3]float64{
		x,
		hingeY + 0.015 + seatUp[1]*(padThick*0.5) + seatFwd[1]*(seatLen*0.5+0.02),
		hingeZ + 0.02 + seatFwd[2]*(seatLen*0.5),
	}
	mwgbnAddCushionedPad(m, seatCenter, [3]float64{1, 0, 0}, seatUp, seatFwd, padW*0.96, padThick, seatLen)

	// Hinge clevis & chrome pivot pin connecting spine to backrest.
	m.accent.addBox([3]float64{x, hingeY - 0.01, hingeZ}, [3]float64{spineW + 0.036, 0.075, 0.065})
	m.chrome.addCylinder([3]float64{x - spineW*0.95, hingeY, hingeZ}, [3]float64{x + spineW*0.95, hingeY, hingeZ}, 0.010, 0.010, 10, true, true)

	// Backrest cushion rotated upward around X at (x, hingeY, hingeZ) by inclineDeg.
	rad := inclineDeg * math.Pi / 180.0
	// Direction from hinge toward head (-Z when flat, tilts toward +Y as incline increases).
	backDir := [3]float64{0, math.Sin(rad), -math.Cos(rad)}
	// Outward cushion normal (+Y when flat, tilts toward +Z as incline increases).
	backUp := [3]float64{0, math.Cos(rad), math.Sin(rad)}
	backCenter := [3]float64{
		x,
		hingeY + backDir[1]*(backLen*0.5+0.02) + backUp[1]*(padThick*0.5+0.015),
		hingeZ + backDir[2]*(backLen*0.5+0.02) + backUp[2]*(padThick*0.5+0.015),
	}
	mwgbnAddCushionedPad(m, backCenter, [3]float64{1, 0, 0}, backUp, mwgbnScale3(backDir, -1), padW, padThick, backLen)

	// Backrest steel spine support rail underneath the backrest cushion.
	railStart := [3]float64{x, hingeY, hingeZ}
	railEnd := [3]float64{x, hingeY + backDir[1]*(backLen*0.88), hingeZ + backDir[2]*(backLen*0.88)}
	m.frame.addBeam(railStart, railEnd, 0.044, 0.032)

	if hasLadder {
		// Notched steel ladder track along the main spine + red accent tooth rail.
		ladderZ0 := rearLegZ + 0.02
		ladderZ1 := hingeZ - 0.06
		if ladderZ1 > ladderZ0+0.12 {
			ladderMid := (ladderZ0 + ladderZ1) * 0.5
			ladderLen := ladderZ1 - ladderZ0
			m.accent.addBox([3]float64{x, spineY + spineH*0.5 + 0.016, ladderMid}, [3]float64{spineW + 0.016, 0.032, ladderLen})
			// Individual ladder notches / chrome stop pins.
			for k := 0; k < 6; k++ {
				nz := ladderZ0 + (float64(k)+0.5)*ladderLen/6.0
				m.chrome.addCylinder([3]float64{x - spineW*0.62, spineY + spineH*0.5 + 0.020, nz}, [3]float64{x + spineW*0.62, spineY + spineH*0.5 + 0.020, nz}, 0.007, 0.007, 8, true, true)
			}

			// Angled adjustment strut from ladder notch up to backrest underside.
			tNotch := 0.12 + 0.76*(inclineDeg/mwgbnMaxIncline)
			strutBot := [3]float64{x, spineY + spineH*0.5 + 0.022, ladderZ0 + tNotch*ladderLen}
			strutTop := mwgbnLerp3(railStart, railEnd, 0.58)
			m.frame.addBeam(strutBot, strutTop, 0.036, 0.032)
			// Chrome pull-pin selector handle at strut base.
			m.chrome.addCylinder([3]float64{x - 0.065, strutBot[1], strutBot[2]}, [3]float64{x + 0.065, strutBot[1], strutBot[2]}, 0.009, 0.009, 8, true, true)
			m.accent.addCylinder([3]float64{x + 0.055, strutBot[1], strutBot[2]}, [3]float64{x + 0.085, strutBot[1], strutBot[2]}, 0.018, 0.016, 10, true, true)
		}
	}
}

func mwgbnAddCushionedPad(m *mwgbnMaterials, center, right, up, fwd [3]float64, w, thick, length float64) {
	// Steel backing plate underneath cushion.
	backOff := mwgbnScale3(up, -thick*0.44)
	m.frame.addOrientedBox(mwgbnAdd3(center, backOff), right, up, fwd, [3]float64{w * 0.88, thick * 0.16, length * 0.94})

	// Main leather foam core.
	m.leather.addOrientedBox(center, right, up, fwd, [3]float64{w, thick * 0.72, length})

	// Upper chamfered crown layer for rounded upholstered silhouette.
	crownOff := mwgbnScale3(up, thick*0.38)
	m.leather.addOrientedBox(mwgbnAdd3(center, crownOff), right, up, fwd, [3]float64{w * 0.86, thick * 0.22, length * 0.94})

	// Subtle side bolster accent strips along left and right edges.
	for _, sx := range []float64{-1, 1} {
		sideOff := mwgbnAdd3(mwgbnScale3(right, sx*w*0.49), mwgbnScale3(up, -thick*0.04))
		m.accent.addOrientedBox(mwgbnAdd3(center, sideOff), right, up, fwd, [3]float64{0.010, thick * 0.24, length * 0.88})
	}
}

func mwgbnAddOlympicBarbell(m *mwgbnMaterials, center [3]float64, totalLen, sleeveLen float64, platesPerSide int, bumperStyle bool, rng *mwgbnRNG) {
	// Standard Olympic barbell along X axis: 28mm shaft, knurling rings, 50mm sleeves, plates & collars.
	halfTotal := totalLen * 0.5
	shaftHalf := halfTotal - sleeveLen
	if shaftHalf < 0.45 {
		shaftHalf = 0.45
		sleeveLen = halfTotal - shaftHalf
	}

	// Main 28mm chrome shaft.
	m.chrome.addCylinder(
		[3]float64{center[0] - shaftHalf, center[1], center[2]},
		[3]float64{center[0] + shaftHalf, center[1], center[2]},
		0.014, 0.014, 14, true, true,
	)

	// Knurling grip texture bands (center knurl + twin 810mm powerlifting rings).
	m.iron.addCylinder(
		[3]float64{center[0] - 0.065, center[1], center[2]},
		[3]float64{center[0] + 0.065, center[1], center[2]},
		0.0146, 0.0146, 12, false, false,
	)
	for _, sx := range []float64{-1, 1} {
		kx0 := center[0] + sx*0.24
		kx1 := center[0] + sx*math.Min(shaftHalf-0.06, 0.56)
		if math.Abs(kx1-kx0) > 0.05 {
			a, b := kx0, kx1
			if a > b {
				a, b = b, a
			}
			m.iron.addCylinder([3]float64{a, center[1], center[2]}, [3]float64{b, center[1], center[2]}, 0.0145, 0.0145, 12, false, false)
		}
		// Inner sleeve shoulder collar flange.
		flangeX0 := center[0] + sx*shaftHalf
		flangeX1 := center[0] + sx*(shaftHalf+0.032)
		m.chrome.addCylinder([3]float64{flangeX0, center[1], center[2]}, [3]float64{flangeX1, center[1], center[2]}, 0.038, 0.038, 16, true, true)

		// 50mm Olympic rotating sleeve.
		sleeveEnd := center[0] + sx*halfTotal
		m.chrome.addCylinder([3]float64{flangeX1, center[1], center[2]}, [3]float64{sleeveEnd, center[1], center[2]}, 0.025, 0.025, 14, true, true)
		// End cap bolt.
		m.iron.addCylinder([3]float64{sleeveEnd, center[1], center[2]}, [3]float64{sleeveEnd + sx*0.008, center[1], center[2]}, 0.016, 0.016, 10, true, true)

		// Load tiered weight plates onto this sleeve.
		cursor := flangeX1 + sx*0.006
		for p := 0; p < platesPerSide; p++ {
			var pr, pt float64
			if bumperStyle {
				// Competition bumper plates: 25kg red, 20kg blue, 15kg black, 10kg black, 5kg change plate.
				switch p {
				case 0:
					pr, pt = 0.225, 0.048
				case 1:
					pr, pt = 0.225, 0.042
				case 2:
					pr, pt = 0.225, 0.036
				case 3:
					pr, pt = 0.195, 0.030
				default:
					pr, pt = 0.145, 0.024
				}
			} else {
				// Classic cast-iron tiered plates: 45, 35, 25, 10, 5 lb.
				switch p {
				case 0:
					pr, pt = 0.225, 0.038
				case 1:
					pr, pt = 0.200, 0.034
				case 2:
					pr, pt = 0.172, 0.030
				case 3:
					pr, pt = 0.138, 0.024
				default:
					pr, pt = 0.108, 0.020
				}
			}
			plateCenter := [3]float64{cursor + sx*(pt*0.5), center[1], center[2]}
			rot := rng.float01() * math.Pi * 2
			mwgbnAddWeightPlate(m, plateCenter, [3]float64{sx, 0, 0}, pr, pt, bumperStyle, p, rot)
			cursor += sx * (pt + 0.005)
		}

		// Quick-lock Olympic barbell collar clamping the plates.
		collarStart := cursor + sx*0.004
		collarEnd := collarStart + sx*0.042
		if math.Abs(collarEnd-center[0]) < halfTotal-0.01 {
			m.accent.addCylinder([3]float64{collarStart, center[1], center[2]}, [3]float64{collarEnd, center[1], center[2]}, 0.038, 0.038, 12, true, true)
			// Clamp latch lever.
			leverAng := 0.35 + rng.float01()*0.6
			ly := center[1] + math.Sin(leverAng)*0.044
			lz := center[2] + math.Cos(leverAng)*0.044
			m.chrome.addBox([3]float64{(collarStart + collarEnd) * 0.5, ly, lz}, [3]float64{0.028, 0.016, 0.032})
		}
	}
}

func mwgbnAddWeightPlate(m *mwgbnMaterials, center, axis [3]float64, radius, thick float64, bumper bool, tierIdx int, rotAngle float64) {
	ax := mwgbnNorm3(axis)
	u, v := mwgbnOrthoBasis(ax)
	halfT := thick * 0.5

	p0 := mwgbnAdd3(center, mwgbnScale3(ax, -halfT))
	p1 := mwgbnAdd3(center, mwgbnScale3(ax, halfT))

	if bumper {
		// Select competition rubber bumper plate color by tier.
		body := m.rubber
		switch tierIdx % 3 {
		case 0:
			body = m.plateRed
		case 1:
			body = m.plateBlue
		default:
			body = m.rubber
		}
		// Beveled bumper plate profile: outer bevel -> flat main band -> inner recess -> chrome steel hub.
		bevel := thick * 0.16
		b0 := mwgbnAdd3(center, mwgbnScale3(ax, -halfT+bevel))
		b1 := mwgbnAdd3(center, mwgbnScale3(ax, halfT-bevel))
		body.addCylinder(p0, b0, radius*0.92, radius, 22, true, false)
		body.addCylinder(b0, b1, radius, radius, 22, false, false)
		body.addCylinder(b1, p1, radius, radius*0.92, 22, false, true)
		// Chrome steel center hub insert.
		h0 := mwgbnAdd3(center, mwgbnScale3(ax, -halfT-0.002))
		h1 := mwgbnAdd3(center, mwgbnScale3(ax, halfT+0.002))
		m.chrome.addCylinder(h0, h1, radius*0.30, radius*0.30, 14, true, true)
		return
	}

	// Classic cast-iron plate: recessed web + raised outer rim + central hub + 3 radial ribs.
	webHalf := halfT * 0.62
	w0 := mwgbnAdd3(center, mwgbnScale3(ax, -webHalf))
	w1 := mwgbnAdd3(center, mwgbnScale3(ax, webHalf))
	m.iron.addCylinder(w0, w1, radius*0.96, radius*0.96, 20, true, true)
	// Outer lip rim (torus-like raised ring).
	m.iron.addTorus(center, ax, radius*0.91, halfT*0.92, 20, 6)
	// Central hub boss + chrome bushing.
	m.iron.addCylinder(p0, p1, radius*0.34, radius*0.34, 14, true, true)
	h0 := mwgbnAdd3(center, mwgbnScale3(ax, -halfT-0.002))
	h1 := mwgbnAdd3(center, mwgbnScale3(ax, halfT+0.002))
	m.chrome.addCylinder(h0, h1, 0.032, 0.032, 12, true, true)

	// 3 radial structural spokes/ribs across the recessed dish.
	for k := 0; k < 3; k++ {
		ang := rotAngle + float64(k)*(2*math.Pi/3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		s0 := mwgbnAdd3(center, mwgbnScale3(dir, radius*0.32))
		s1 := mwgbnAdd3(center, mwgbnScale3(dir, radius*0.86))
		m.iron.addBeam(s0, s1, thick*0.86, 0.018)
	}
}

func mwgbnAddHexDumbbell(m *mwgbnMaterials, center [3]float64, headR, headW, handleLen, rotAngle float64) {
	// Hexagonal cast-iron dumbbell oriented along X with contoured chrome handle.
	halfHandle := handleLen * 0.5
	m.chrome.addCylinder(
		[3]float64{center[0] - halfHandle, center[1], center[2]},
		[3]float64{center[0] + halfHandle, center[1], center[2]},
		0.015, 0.015, 10, true, true,
	)
	// Center grip contour swell.
	m.chrome.addCylinder(
		[3]float64{center[0] - halfHandle*0.45, center[1], center[2]},
		[3]float64{center[0] + halfHandle*0.45, center[1], center[2]},
		0.017, 0.017, 10, false, false,
	)
	for _, sx := range []float64{-1, 1} {
		x0 := center[0] + sx*halfHandle
		x1 := center[0] + sx*(halfHandle+headW)
		mwgbnAddHexPrismX(m.iron, [3]float64{x0, center[1], center[2]}, [3]float64{x1, center[1], center[2]}, headR, rotAngle)
	}
}

func mwgbnAddHexPrismX(s *mwgbnSubmesh, p0, p1 [3]float64, radius, rotAngle float64) {
	if p0[0] > p1[0] {
		p0, p1 = p1, p0
	}
	const segs = 6
	ringPt := func(x, cy, cz float64, idx int) [3]float64 {
		ang := rotAngle + float64(idx%segs)*(2*math.Pi/float64(segs))
		return [3]float64{x, cy + math.Cos(ang)*radius, cz + math.Sin(ang)*radius}
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := ringPt(p0[0], p0[1], p0[2], i)
		b := ringPt(p0[0], p0[1], p0[2], i+1)
		c := ringPt(p1[0], p1[1], p1[2], i+1)
		d := ringPt(p1[0], p1[1], p1[2], i)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
	}
}

// -----------------------------------------------------------------------------
// Submesh Geometry Helpers
// -----------------------------------------------------------------------------

type mwgbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwgbnSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mwgbnSub3(b, a)
	ac := mwgbnSub3(c, a)
	n := mwgbnCross3(ab, ac)
	l := mwgbnLen3(n)
	if l < 1e-12 {
		return
	}
	n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mwgbnSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mwgbnSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mwgbnSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mwgbnNorm3(right)
	u := mwgbnNorm3(up)
	f := mwgbnNorm3(fwd)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + r[0]*hx*sx + u[0]*hy*sy + f[0]*hz*sz,
			center[1] + r[1]*hx*sx + u[1]*hy*sy + f[1]*hz*sz,
			center[2] + r[2]*hx*sx + u[2]*hy*sy + f[2]*hz*sz,
		}
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(c001, c101, c111, c011, uv00, uv10, uv11, uv01) // +Z
	s.addQuad(c100, c000, c010, c110, uv00, uv10, uv11, uv01) // -Z
	s.addQuad(c101, c100, c110, c111, uv00, uv10, uv11, uv01) // +X
	s.addQuad(c000, c001, c011, c010, uv00, uv10, uv11, uv01) // -X
	s.addQuad(c011, c111, c110, c010, uv00, uv10, uv11, uv01) // +Y
	s.addQuad(c000, c100, c101, c001, uv00, uv10, uv11, uv01) // -Y
}

func (s *mwgbnSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mwgbnSub3(p1, p0)
	length := mwgbnLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mwgbnOrthoBasis(dir)
	mid := mwgbnLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mwgbnSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mwgbnSub3(p1, p0)
	length := mwgbnLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mwgbnOrthoBasis(ax)

	ringPt := func(base [3]float64, r float64, idx int) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (u[0]*ca+v[0]*sa)*r,
			base[1] + (u[1]*ca+v[1]*sa)*r,
			base[2] + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := ringPt(p0, r0, i)
		b := ringPt(p0, r0, i+1)
		c := ringPt(p1, r1, i+1)
		d := ringPt(p1, r1, i)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if cap0 && r0 > 1e-9 {
			s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if cap1 && r1 > 1e-9 {
			s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

func (s *mwgbnSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mwgbnNorm3(axis)
	u, v := mwgbnOrthoBasis(ax)

	pt := func(i, j int) [3]float64 {
		theta := float64(i%majorSegs) * (2 * math.Pi / float64(majorSegs))
		phi := float64(j%minorSegs) * (2 * math.Pi / float64(minorSegs))
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		r := majorR + minorR*cp
		return [3]float64{
			center[0] + rad[0]*r + ax[0]*(minorR*sp),
			center[1] + rad[1]*r + ax[1]*(minorR*sp),
			center[2] + rad[2]*r + ax[2]*(minorR*sp),
		}
	}

	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			s.addQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, and IO Utilities
// -----------------------------------------------------------------------------

func mwgbnAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwgbnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwgbnScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwgbnLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mwgbnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwgbnLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mwgbnNorm3(a [3]float64) [3]float64 {
	l := mwgbnLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwgbnOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mwgbnNorm3(mwgbnCross3(ref, axis))
	v := mwgbnNorm3(mwgbnCross3(axis, u))
	return u, v
}

type mwgbnRNG struct {
	state uint64
}

func mwgbnNewRNG(seed int64) *mwgbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwgbnRNG{state: s}
}

func (r *mwgbnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwgbnRNG) float01() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func mwgbnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwgbnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwgbnCleanZero(v[0]), mwgbnCleanZero(v[1]), mwgbnCleanZero(v[2])}
}

func mwgbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshweightbench-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
