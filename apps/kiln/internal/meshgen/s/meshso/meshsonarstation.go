package meshso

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msnrxStyleSubmarine  = "submarine"
	msnrxStyleBathymetry = "bathymetry"
	msnrxStyleAbyssal    = "abyssal"

	msnrxMatNaval     = "naval"
	msnrxMatVintage   = "vintage"
	msnrxMatTitanium  = "titanium"
	msnrxMatWeathered = "weathered"

	msnrxRecorderAuto       = "auto"
	msnrxRecorderStripChart = "stripchart"
	msnrxRecorderMonitors   = "monitors"

	msnrxDefaultStyle      = msnrxStyleSubmarine
	msnrxDefaultMaterial   = msnrxMatNaval
	msnrxDefaultRecorder   = msnrxRecorderAuto
	msnrxDefaultHeadphones = true
	msnrxDefaultLit        = true
	msnrxDefaultSeed       = int64(1)
	msnrxMaxDim            = 5.0
)

var MeshsonarstationCommand = &clikit.Command{
	Name:    "meshsonarstation",
	Summary: "Generate procedural submarine hydrophone sonar console, bathymetry cartography desk, and abyssal sensor station GLBs",
	Define:  msnrxDefine,
}

type msnrxOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Material   string
	Recorder   string
	Headphones bool
	Lit        bool
	Seed       int64
}

type msnrxReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Material    string     `json:"material"`
	Recorder    string     `json:"recorder"`
	Headphones  bool       `json:"headphones"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"has_emissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type msnrxResult struct {
	clikit.Result
	msnrxReport
}

func msnrxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		material   string
		recorder   string
		headphones bool
		lit        bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msnrxDefaultStyle, "station `style`: submarine, bathymetry, or abyssal")
	fs.Float64Var(&width, "width", 0, "overall station `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall station `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall station `height` in meters (0 uses style default)")
	fs.StringVar(&material, "material", msnrxDefaultMaterial, "material `preset`: naval, vintage, titanium, or weathered")
	fs.StringVar(&recorder, "recorder", msnrxDefaultRecorder, "secondary display `mode`: auto, stripchart, or monitors")
	fs.BoolVar(&headphones, "headphones", msnrxDefaultHeadphones, "include acoustic headphones hung on a side hook with coiled cord")
	fs.BoolVar(&lit, "lit", msnrxDefaultLit, "include emissive waterfall spectrogram, bearing dial, and frequency indicators")
	fs.Int64Var(&seed, "seed", msnrxDefaultSeed, "deterministic PRNG `seed` for spectrogram traces, bearing angle, and switch positions")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sonarstation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sonarstation needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msnrxValidStyle(style) {
			return clikit.Usagef("-style must be submarine, bathymetry, or abyssal, got %q", style)
		}
		material = strings.ToLower(strings.TrimSpace(material))
		if !msnrxValidMaterial(material) {
			return clikit.Usagef("-material must be naval, vintage, titanium, or weathered, got %q", material)
		}
		recorder = strings.ToLower(strings.TrimSpace(recorder))
		if !msnrxValidRecorder(recorder) {
			return clikit.Usagef("-recorder must be auto, stripchart, or monitors, got %q", recorder)
		}
		if err := msnrxValidateDim("-width", width); err != nil {
			return err
		}
		if err := msnrxValidateDim("-depth", depth); err != nil {
			return err
		}
		if err := msnrxValidateDim("-height", height); err != nil {
			return err
		}

		opts := msnrxOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Material:   material,
			Recorder:   recorder,
			Headphones: headphones,
			Lit:        lit,
			Seed:       seed,
		}

		rep, err := msnrxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msnrxResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsonarstation"},
			msnrxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, recorder=%s, headphones=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Recorder, rep.Headphones, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msnrxValidStyle(s string) bool {
	switch s {
	case msnrxStyleSubmarine, msnrxStyleBathymetry, msnrxStyleAbyssal:
		return true
	default:
		return false
	}
}

func msnrxValidMaterial(m string) bool {
	switch m {
	case msnrxMatNaval, msnrxMatVintage, msnrxMatTitanium, msnrxMatWeathered:
		return true
	default:
		return false
	}
}

func msnrxValidRecorder(r string) bool {
	switch r {
	case msnrxRecorderAuto, msnrxRecorderStripChart, msnrxRecorderMonitors:
		return true
	default:
		return false
	}
}

func msnrxValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > msnrxMaxDim {
		return clikit.Usagef("%s must be 0 (default) or in (0, %v], got %v", name, msnrxMaxDim, v)
	}
	return nil
}

func msnrxStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case msnrxStyleBathymetry:
		return 1.85, 1.05, 1.52
	case msnrxStyleAbyssal:
		return 1.62, 0.96, 1.88
	default: // submarine
		return 1.46, 0.92, 1.78
	}
}

func msnrxResolveRecorder(style, rec string) string {
	if rec != "" && rec != msnrxRecorderAuto {
		return rec
	}
	switch style {
	case msnrxStyleAbyssal:
		return msnrxRecorderMonitors
	default:
		return msnrxRecorderStripChart
	}
}

type msnrxNormalizedOpts struct {
	style      string
	width      float64
	depth      float64
	height     float64
	material   string
	recorder   string
	headphones bool
	lit        bool
	seed       int64
}

func msnrxNormalizeOptions(opts msnrxOptions) (msnrxNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msnrxDefaultStyle
	}
	if !msnrxValidStyle(style) {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: unsupported style %q", opts.Style)
	}

	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = msnrxDefaultMaterial
	}
	if !msnrxValidMaterial(material) {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: unsupported material %q", opts.Material)
	}

	rec := strings.ToLower(strings.TrimSpace(opts.Recorder))
	if rec == "" {
		rec = msnrxDefaultRecorder
	}
	if !msnrxValidRecorder(rec) {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: unsupported recorder %q", opts.Recorder)
	}
	resolvedRec := msnrxResolveRecorder(style, rec)

	defW, defD, defH := msnrxStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > msnrxMaxDim {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: invalid width %v", opts.Width)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 || d > msnrxMaxDim {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > msnrxMaxDim {
		return msnrxNormalizedOpts{}, fmt.Errorf("gen mesh sonarstation: invalid height %v", opts.Height)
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

	return msnrxNormalizedOpts{
		style:      style,
		width:      w,
		depth:      d,
		height:     h,
		material:   material,
		recorder:   resolvedRec,
		headphones: opts.Headphones,
		lit:        opts.Lit,
		seed:       opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type msnrxRNG struct {
	state uint64
}

func msnrxNewRNG(seed int64) *msnrxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &msnrxRNG{state: s}
}

func (r *msnrxRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msnrxRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *msnrxRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Material Palette & Submesh Buckets
// -----------------------------------------------------------------------------

type msnrxMaterials struct {
	chassis     *msnrxSubmesh
	panel       *msnrxSubmesh
	trim        *msnrxSubmesh
	rubber      *msnrxSubmesh
	desk        *msnrxSubmesh
	paper       *msnrxSubmesh
	glass       *msnrxSubmesh
	spectrogram *msnrxSubmesh
	freqHigh    *msnrxSubmesh
	freqWarn    *msnrxSubmesh
	dialGlow    *msnrxSubmesh
}

type msnrxPalette struct {
	chassisColor [3]float32
	chassisRough float32
	chassisMetal float32

	panelColor [3]float32
	panelRough float32
	panelMetal float32

	trimColor [3]float32
	trimRough float32
	trimMetal float32

	deskColor [3]float32
	deskRough float32
	deskMetal float32

	paperColor [3]float32

	spectroBase  [3]float32
	spectroEmiss [3]float32

	freqHighBase  [3]float32
	freqHighEmiss [3]float32

	freqWarnBase  [3]float32
	freqWarnEmiss [3]float32

	dialBase  [3]float32
	dialEmiss [3]float32
}

func msnrxPaletteFor(preset string, lit bool) msnrxPalette {
	var p msnrxPalette
	switch preset {
	case msnrxMatVintage:
		p = msnrxPalette{
			chassisColor:  [3]float32{0.20, 0.23, 0.18},
			chassisRough:  0.58,
			chassisMetal:  0.62,
			panelColor:    [3]float32{0.09, 0.10, 0.09},
			panelRough:    0.50,
			panelMetal:    0.45,
			trimColor:     [3]float32{0.72, 0.56, 0.24},
			trimRough:     0.32,
			trimMetal:     0.88,
			deskColor:     [3]float32{0.18, 0.16, 0.13},
			deskRough:     0.66,
			deskMetal:     0.08,
			paperColor:    [3]float32{0.88, 0.83, 0.72},
			spectroBase:   [3]float32{0.10, 0.26, 0.12},
			spectroEmiss:  [3]float32{0.18, 0.85, 0.30},
			freqHighBase:  [3]float32{0.82, 0.52, 0.12},
			freqHighEmiss: [3]float32{1.20, 0.72, 0.14},
			freqWarnBase:  [3]float32{0.82, 0.18, 0.10},
			freqWarnEmiss: [3]float32{1.30, 0.22, 0.10},
			dialBase:      [3]float32{0.80, 0.68, 0.42},
			dialEmiss:     [3]float32{0.85, 0.58, 0.22},
		}
	case msnrxMatTitanium:
		p = msnrxPalette{
			chassisColor:  [3]float32{0.28, 0.31, 0.35},
			chassisRough:  0.34,
			chassisMetal:  0.86,
			panelColor:    [3]float32{0.07, 0.08, 0.10},
			panelRough:    0.38,
			panelMetal:    0.55,
			trimColor:     [3]float32{0.70, 0.74, 0.79},
			trimRough:     0.22,
			trimMetal:     0.94,
			deskColor:     [3]float32{0.11, 0.13, 0.16},
			deskRough:     0.48,
			deskMetal:     0.35,
			paperColor:    [3]float32{0.86, 0.90, 0.92},
			spectroBase:   [3]float32{0.08, 0.28, 0.34},
			spectroEmiss:  [3]float32{0.14, 0.92, 1.15},
			freqHighBase:  [3]float32{0.12, 0.78, 0.92},
			freqHighEmiss: [3]float32{0.20, 1.10, 1.35},
			freqWarnBase:  [3]float32{0.92, 0.36, 0.10},
			freqWarnEmiss: [3]float32{1.35, 0.45, 0.12},
			dialBase:      [3]float32{0.48, 0.82, 0.92},
			dialEmiss:     [3]float32{0.25, 0.78, 0.96},
		}
	case msnrxMatWeathered:
		p = msnrxPalette{
			chassisColor:  [3]float32{0.17, 0.20, 0.22},
			chassisRough:  0.74,
			chassisMetal:  0.54,
			panelColor:    [3]float32{0.08, 0.09, 0.10},
			panelRough:    0.64,
			panelMetal:    0.40,
			trimColor:     [3]float32{0.52, 0.42, 0.26},
			trimRough:     0.52,
			trimMetal:     0.76,
			deskColor:     [3]float32{0.15, 0.16, 0.16},
			deskRough:     0.72,
			deskMetal:     0.12,
			paperColor:    [3]float32{0.82, 0.79, 0.70},
			spectroBase:   [3]float32{0.08, 0.24, 0.16},
			spectroEmiss:  [3]float32{0.14, 0.82, 0.42},
			freqHighBase:  [3]float32{0.16, 0.68, 0.34},
			freqHighEmiss: [3]float32{0.24, 1.05, 0.46},
			freqWarnBase:  [3]float32{0.78, 0.24, 0.10},
			freqWarnEmiss: [3]float32{1.15, 0.30, 0.10},
			dialBase:      [3]float32{0.66, 0.72, 0.56},
			dialEmiss:     [3]float32{0.48, 0.76, 0.44},
		}
	default: // naval
		p = msnrxPalette{
			chassisColor:  [3]float32{0.23, 0.27, 0.30},
			chassisRough:  0.48,
			chassisMetal:  0.72,
			panelColor:    [3]float32{0.08, 0.09, 0.10},
			panelRough:    0.44,
			panelMetal:    0.50,
			trimColor:     [3]float32{0.76, 0.62, 0.28},
			trimRough:     0.28,
			trimMetal:     0.90,
			deskColor:     [3]float32{0.14, 0.16, 0.17},
			deskRough:     0.60,
			deskMetal:     0.10,
			paperColor:    [3]float32{0.91, 0.89, 0.82},
			spectroBase:   [3]float32{0.06, 0.24, 0.14},
			spectroEmiss:  [3]float32{0.12, 0.96, 0.44},
			freqHighBase:  [3]float32{0.14, 0.76, 0.36},
			freqHighEmiss: [3]float32{0.20, 1.15, 0.50},
			freqWarnBase:  [3]float32{0.88, 0.24, 0.10},
			freqWarnEmiss: [3]float32{1.30, 0.30, 0.12},
			dialBase:      [3]float32{0.74, 0.84, 0.68},
			dialEmiss:     [3]float32{0.36, 0.88, 0.48},
		}
	}

	if !lit {
		p.spectroEmiss = [3]float32{0, 0, 0}
		p.freqHighEmiss = [3]float32{0, 0, 0}
		p.freqWarnEmiss = [3]float32{0, 0, 0}
		p.dialEmiss = [3]float32{0, 0, 0}
	}
	return p
}

// -----------------------------------------------------------------------------
// Build & GLB Export
// -----------------------------------------------------------------------------

func msnrxBuild(opts msnrxOptions) (*scenemodel.Built, msnrxReport, error) {
	cfg, err := msnrxNormalizeOptions(opts)
	if err != nil {
		return nil, msnrxReport{}, err
	}

	mats := &msnrxMaterials{
		chassis:     &msnrxSubmesh{},
		panel:       &msnrxSubmesh{},
		trim:        &msnrxSubmesh{},
		rubber:      &msnrxSubmesh{},
		desk:        &msnrxSubmesh{},
		paper:       &msnrxSubmesh{},
		glass:       &msnrxSubmesh{},
		spectrogram: &msnrxSubmesh{},
		freqHigh:    &msnrxSubmesh{},
		freqWarn:    &msnrxSubmesh{},
		dialGlow:    &msnrxSubmesh{},
	}
	rng := msnrxNewRNG(cfg.seed)

	switch cfg.style {
	case msnrxStyleBathymetry:
		msnrxBuildBathymetry(cfg, rng, mats)
	case msnrxStyleAbyssal:
		msnrxBuildAbyssal(cfg, rng, mats)
	default:
		msnrxBuildSubmarine(cfg, rng, mats)
	}

	allSubs := []*msnrxSubmesh{
		mats.chassis, mats.panel, mats.trim, mats.rubber, mats.desk,
		mats.paper, mats.glass, mats.spectrogram, mats.freqHigh,
		mats.freqWarn, mats.dialGlow,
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

	pal := msnrxPaletteFor(cfg.material, cfg.lit)
	type msnrxMatSpec struct {
		name     string
		mesh     *msnrxSubmesh
		color    [3]float32
		rough    float32
		metal    float32
		emissive [3]float32
	}

	specs := []msnrxMatSpec{
		{name: "sonar_chassis", mesh: mats.chassis, color: pal.chassisColor, rough: pal.chassisRough, metal: pal.chassisMetal},
		{name: "sonar_panel", mesh: mats.panel, color: pal.panelColor, rough: pal.panelRough, metal: pal.panelMetal},
		{name: "sonar_trim", mesh: mats.trim, color: pal.trimColor, rough: pal.trimRough, metal: pal.trimMetal},
		{name: "sonar_rubber", mesh: mats.rubber, color: [3]float32{0.06, 0.065, 0.07}, rough: 0.84, metal: 0.04},
		{name: "sonar_desk", mesh: mats.desk, color: pal.deskColor, rough: pal.deskRough, metal: pal.deskMetal},
		{name: "sonar_paper", mesh: mats.paper, color: pal.paperColor, rough: 0.88, metal: 0.0},
		{name: "sonar_glass", mesh: mats.glass, color: [3]float32{0.05, 0.09, 0.08}, rough: 0.08, metal: 0.14},
		{name: "sonar_spectrogram", mesh: mats.spectrogram, color: pal.spectroBase, rough: 0.22, metal: 0.05, emissive: pal.spectroEmiss},
		{name: "sonar_freq_high", mesh: mats.freqHigh, color: pal.freqHighBase, rough: 0.24, metal: 0.05, emissive: pal.freqHighEmiss},
		{name: "sonar_freq_warn", mesh: mats.freqWarn, color: pal.freqWarnBase, rough: 0.24, metal: 0.05, emissive: pal.freqWarnEmiss},
		{name: "sonar_dial_glow", mesh: mats.dialGlow, color: pal.dialBase, rough: 0.30, metal: 0.04, emissive: pal.dialEmiss},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if s.emissive[0] > 0 || s.emissive[1] > 0 || s.emissive[2] > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: s.name,
				BaseColor: math3d.Vec4{
					X: s.color[0],
					Y: s.color[1],
					Z: s.color[2],
					W: 1.0,
				},
				Roughness: s.rough,
				Metallic:  s.metal,
				Emissive: math3d.Vec3{
					X: s.emissive[0],
					Y: s.emissive[1],
					Z: s.emissive[2],
				},
			},
		})
		matNames = append(matNames, s.name)
	}

	nodeName := "sonarstation_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, msnrxReport{}, fmt.Errorf("gen mesh sonarstation: build scene graph: %w", err)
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

	rep := msnrxReport{
		Style:       cfg.style,
		Width:       msnrxCleanZero(cfg.width),
		Depth:       msnrxCleanZero(cfg.depth),
		Height:      msnrxCleanZero(cfg.height),
		Material:    cfg.material,
		Recorder:    cfg.recorder,
		Headphones:  cfg.headphones,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   msnrxCleanVec3(bMin),
		BoundsMax:   msnrxCleanVec3(bMax),
	}
	return built, rep, nil
}

func msnrxWriteGLB(outPath string, opts msnrxOptions) (msnrxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msnrxReport{}, errors.New("gen mesh sonarstation: output path is required")
	}

	built, rep, err := msnrxBuild(opts)
	if err != nil {
		return msnrxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msnrxReport{}, fmt.Errorf("gen mesh sonarstation: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msnrxReport{}, fmt.Errorf("gen mesh sonarstation: mkdir: %w", err)
	}
	if err := msnrxWriteFileAtomic(outPath, glbBytes); err != nil {
		return msnrxReport{}, fmt.Errorf("gen mesh sonarstation: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Submarine Hydrophone Acoustic Console
// -----------------------------------------------------------------------------

func msnrxBuildSubmarine(cfg msnrxNormalizedOpts, rng *msnrxRNG, m *msnrxMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deskY := h * 0.44
	baseD := d * 0.58
	rearZ := -d * 0.48
	cabFrontZ := rearZ + baseD
	deskFrontZ := d * 0.48

	// Heavy shock-isolated plinth & 4 rubber vibration mounts.
	footH := 0.055
	plinthH := 0.08
	m.chassis.addBox([3]float64{0, footH + plinthH*0.5, rearZ + baseD*0.5}, [3]float64{w * 0.96, plinthH, baseD * 0.96})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w * 0.42)
			fz := rearZ + baseD*0.5 + sz*(baseD*0.40)
			m.rubber.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, 0.048, 0.042, 12, true)
			m.trim.addCylinder([3]float64{fx, footH - 0.008, fz}, [3]float64{fx, footH + 0.012, fz}, 0.052, 0.052, 12, true)
		}
	}

	// Lower equipment rack pedestals (left and right) with kneehole cavity and footrest bar.
	pedW := w * 0.25
	pedH := deskY - (footH + plinthH)
	pedY := footH + plinthH + pedH*0.5
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5)
		m.chassis.addBox([3]float64{px, pedY, rearZ + baseD*0.5}, [3]float64{pedW, pedH, baseD})
		// Vent louvers on front of lower amplifier drawers.
		for row := 0; row < 4; row++ {
			ly := footH + plinthH + pedH*(0.20+float64(row)*0.18)
			m.panel.addBox([3]float64{px, ly, cabFrontZ + 0.006}, [3]float64{pedW * 0.78, 0.022, 0.014})
		}
		// Brass drawer pull handles.
		m.trim.addBox([3]float64{px, footH + plinthH + pedH*0.86, cabFrontZ + 0.022}, [3]float64{pedW * 0.36, 0.014, 0.020})
	}
	// Rear knee bulkhead & rubberized operator footrest bar.
	m.chassis.addBox([3]float64{0, pedY, rearZ + 0.045}, [3]float64{w - pedW*2 + 0.02, pedH, 0.09})
	m.rubber.addCylinder(
		[3]float64{-w*0.5 + pedW, footH + plinthH + 0.09, cabFrontZ - 0.04},
		[3]float64{w*0.5 - pedW, footH + plinthH + 0.09, cabFrontZ - 0.04},
		0.018, 0.018, 10, true,
	)

	// Operator desk slab with lip rail and angled front control bezel.
	deskThick := 0.055
	deskD := deskFrontZ - rearZ
	deskCenterZ := (rearZ + deskFrontZ) * 0.5
	m.chassis.addBox([3]float64{0, deskY, deskCenterZ}, [3]float64{w, deskThick, deskD})
	m.desk.addBox([3]float64{0, deskY + deskThick*0.5 + 0.006, deskCenterZ + 0.03}, [3]float64{w * 0.94, 0.012, deskD * 0.88})
	// Sea-rail lip along front edge so charts/pencils do not slide off during dives.
	m.trim.addBox([3]float64{0, deskY + deskThick*0.5 + 0.018, deskFrontZ - 0.012}, [3]float64{w * 0.98, 0.024, 0.016})

	// Upper bulkhead console tower rising from rear of desk.
	upperBaseY := deskY + deskThick*0.5
	upperH := h - upperBaseY
	upperD := baseD * 0.86
	upperCenterZ := rearZ + upperD*0.5
	upperFrontZ := rearZ + upperD
	m.chassis.addBox([3]float64{0, upperBaseY + upperH*0.5, upperCenterZ}, [3]float64{w * 0.98, upperH, upperD})

	// Side cheek plates and top glare hood overhang.
	hoodOverhang := 0.16
	m.chassis.addBox([3]float64{0, h - 0.025, upperCenterZ + hoodOverhang*0.5}, [3]float64{w * 0.98, 0.05, upperD + hoodOverhang})
	for _, sx := range []float64{-1, 1} {
		m.chassis.addBox([3]float64{sx * (w*0.49 - 0.018), upperBaseY + upperH*0.5, upperFrontZ + hoodOverhang*0.35}, [3]float64{0.036, upperH, hoodOverhang * 0.72})
		// Brass bulkhead mounting rivets along side cheeks.
		for k := 0; k < 5; k++ {
			ry := upperBaseY + upperH*(0.12+float64(k)*0.19)
			m.trim.addCylinder(
				[3]float64{sx * (w * 0.49), ry, upperFrontZ + 0.03},
				[3]float64{sx * (w*0.49 + 0.012), ry, upperFrontZ + 0.03},
				0.010, 0.010, 8, true,
			)
		}
	}

	// Main recessed instrument faceplate.
	m.panel.addBox([3]float64{0, upperBaseY + upperH*0.48, upperFrontZ + 0.008}, [3]float64{w * 0.90, upperH * 0.86, 0.020})

	// Left-center: Primary Waterfall Spectrogram Display with CRT hood.
	specW := w * 0.42
	specH := upperH * 0.44
	specX := -w * 0.19
	specY := upperBaseY + upperH*0.58
	msnrxAddWaterfallDisplay(m, rng, [3]float64{specX, specY, upperFrontZ + 0.02}, specW, specH, 0.10, 0)

	// Top header: Glowing Frequency Band Indicators & Signal Strength Bar.
	msnrxAddFrequencyIndicatorRow(m, rng, [3]float64{0, upperBaseY + upperH*0.88, upperFrontZ + 0.022}, w*0.82, 0.075, 14)

	// Right bay: Either Paper Strip-Chart Recorder or Twin Sonar Monitors.
	rightX := w * 0.24
	if cfg.recorder == msnrxRecorderMonitors {
		monW := w * 0.34
		monH := upperH * 0.24
		msnrxAddSonarMonitor(m, rng, [3]float64{rightX, upperBaseY + upperH*0.66, upperFrontZ + 0.022}, monW, monH, true)
		msnrxAddSonarMonitor(m, rng, [3]float64{rightX, upperBaseY + upperH*0.34, upperFrontZ + 0.022}, monW, monH, false)
	} else {
		msnrxAddStripChartRecorder(m, rng, [3]float64{rightX, upperBaseY + upperH*0.50, upperFrontZ + 0.022}, w*0.34, upperH*0.46)
	}

	// Lower-left instrument strip: Toggle switches & hydrophone gain rotary knobs.
	msnrxAddControlCluster(m, rng, [3]float64{-w * 0.22, upperBaseY + upperH*0.20, upperFrontZ + 0.022}, w*0.38, upperH*0.20)

	// Center-front desk: Analog Bearing Dial & Brass Handwheel.
	dialZ := upperFrontZ + (deskFrontZ-upperFrontZ)*0.48
	msnrxAddBearingDialAndWheel(m, rng, [3]float64{-w * 0.04, deskY + deskThick*0.5 + 0.012, dialZ}, 0.13, 0.28)

	// Right desk corner: Acoustic log clipboard / chart sheet.
	m.paper.addBox([3]float64{w * 0.28, deskY + deskThick*0.5 + 0.016, dialZ + 0.02}, [3]float64{0.22, 0.008, 0.28})
	m.trim.addBox([3]float64{w * 0.28, deskY + deskThick*0.5 + 0.024, dialZ - 0.10}, [3]float64{0.09, 0.012, 0.028})

	// Overhead battle-station shaded lamp on curved gooseneck.
	lampX := -w * 0.32
	lampBase := [3]float64{lampX, h, upperFrontZ + 0.02}
	lampTip := [3]float64{lampX + 0.06, h - 0.05, upperFrontZ + 0.22}
	m.trim.addCylinder(lampBase, [3]float64{lampX, h + 0.08, upperFrontZ + 0.02}, 0.012, 0.012, 10, true)
	m.trim.addCylinder([3]float64{lampX, h + 0.08, upperFrontZ + 0.02}, lampTip, 0.010, 0.010, 10, true)
	m.chassis.addCylinder(lampTip, [3]float64{lampTip[0], lampTip[1] - 0.055, lampTip[2] + 0.02}, 0.022, 0.052, 14, true)
	m.dialGlow.addCylinder([3]float64{lampTip[0], lampTip[1] - 0.050, lampTip[2] + 0.018}, [3]float64{lampTip[0], lampTip[1] - 0.058, lampTip[2] + 0.022}, 0.042, 0.042, 14, true)

	// Side-mounted acoustic headphones on hook with coiled hydrophone cord.
	if cfg.headphones {
		msnrxAddHeadphonesOnHook(m, [3]float64{-w*0.5 - 0.012, deskY + 0.18, upperFrontZ + 0.02}, -1, [3]float64{-w * 0.44, deskY + 0.02, upperFrontZ + 0.06})
	}
}

// -----------------------------------------------------------------------------
// Style 2: Bathymetry Cartography Desk
// -----------------------------------------------------------------------------

func msnrxBuildBathymetry(cfg msnrxNormalizedOpts, rng *msnrxRNG, m *msnrxMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deskY := h * 0.52
	rearZ := -d * 0.48
	frontZ := d * 0.48

	// Four sturdy A-frame tubular steel legs with cross-braces and rubber leveling feet.
	legX := w * 0.45
	legRearZ := rearZ + 0.08
	legFrontZ := frontZ - 0.10
	footH := 0.036
	for _, sx := range []float64{-1, 1} {
		x := sx * legX
		m.chassis.addBox([3]float64{x, footH + (deskY-footH)*0.5, legRearZ}, [3]float64{0.055, deskY - footH, 0.055})
		m.chassis.addBox([3]float64{x, footH + (deskY-footH)*0.5, legFrontZ}, [3]float64{0.055, deskY - footH, 0.055})
		// Side stretcher rails.
		m.chassis.addBox([3]float64{x, footH + 0.16, (legRearZ + legFrontZ) * 0.5}, [3]float64{0.040, 0.045, legFrontZ - legRearZ})
		// Leveling feet.
		m.rubber.addCylinder([3]float64{x, 0, legRearZ}, [3]float64{x, footH, legRearZ}, 0.042, 0.036, 10, true)
		m.rubber.addCylinder([3]float64{x, 0, legFrontZ}, [3]float64{x, footH, legFrontZ}, 0.042, 0.036, 10, true)
	}
	// Rear structural cross-tie & flat-file map drawer cabinet under left side.
	m.chassis.addBox([3]float64{0, footH + 0.22, legRearZ}, [3]float64{legX * 2, 0.05, 0.045})
	drawerW := w * 0.36
	drawerH := deskY - footH - 0.14
	drawerX := -w*0.5 + drawerW*0.5 + 0.06
	m.chassis.addBox([3]float64{drawerX, footH + 0.12 + drawerH*0.5, (legRearZ + legFrontZ) * 0.5}, [3]float64{drawerW, drawerH, d * 0.72})
	for i := 0; i < 4; i++ {
		dy := footH + 0.16 + drawerH*(0.12+float64(i)*0.22)
		m.panel.addBox([3]float64{drawerX, dy, (legRearZ+legFrontZ)*0.5 + d*0.36 + 0.008}, [3]float64{drawerW * 0.90, drawerH * 0.17, 0.016})
		m.trim.addBox([3]float64{drawerX, dy, (legRearZ+legFrontZ)*0.5 + d*0.36 + 0.024}, [3]float64{drawerW * 0.28, 0.014, 0.018})
	}

	// Wide oceanographic cartography desk slab.
	deskThick := 0.052
	m.chassis.addBox([3]float64{0, deskY, 0}, [3]float64{w, deskThick, d})
	m.desk.addBox([3]float64{0, deskY + deskThick*0.5 + 0.006, 0.02}, [3]float64{w * 0.96, 0.012, d * 0.92})

	// Left-front: Slightly tilted illuminated bathymetric chart drafting board with map & parallel ruler.
	boardW := w * 0.44
	boardD := d * 0.52
	boardX := -w * 0.22
	boardZ := frontZ - boardD*0.5 - 0.06
	boardY := deskY + deskThick*0.5 + 0.042
	m.chassis.addRotatedBox([3]float64{boardX, boardY, boardZ}, [3]float64{boardW, 0.026, boardD}, 0.12, 0, 0)
	m.paper.addRotatedBox([3]float64{boardX, boardY + 0.017, boardZ + 0.004}, [3]float64{boardW * 0.88, 0.008, boardD * 0.86}, 0.12, 0, 0)
	// Bathymetric contour ridges & glowing trench trace on chart.
	for c := 0; c < 4; c++ {
		cz := boardZ - boardD*0.26 + float64(c)*boardD*0.16
		cw := boardW * (0.58 - float64(c)*0.07)
		m.spectrogram.addRotatedBox([3]float64{boardX + rng.rangeF(-0.04, 0.04), boardY + 0.023, cz}, [3]float64{cw, 0.005, 0.010}, 0.12, 0, 0)
	}
	// Brass parallel drafting ruler across chart.
	m.trim.addRotatedBox([3]float64{boardX + 0.02, boardY + 0.028, boardZ + 0.06}, [3]float64{boardW * 0.72, 0.008, 0.028}, 0.12, 0.06, 0)

	// Rolled hydrographic paper charts stored in a side rack on the left edge.
	for r := 0; r < 3; r++ {
		rz := rearZ + 0.18 + float64(r)*0.065
		m.paper.addCylinder(
			[3]float64{-w * 0.44, deskY + deskThick*0.5 + 0.036, rz},
			[3]float64{-w * 0.44, deskY + deskThick*0.5 + 0.34, rz},
			0.024, 0.024, 12, true,
		)
	}
	m.trim.addBox([3]float64{-w * 0.44, deskY + deskThick*0.5 + 0.10, rearZ + 0.245}, [3]float64{0.08, 0.16, 0.24})

	// Rear raised instrument bridge housing the waterfall spectrogram, frequency indicators, and recorder/monitors.
	bridgeBaseY := deskY + deskThick*0.5
	bridgeH := h - bridgeBaseY
	bridgeD := d * 0.34
	bridgeCenterZ := rearZ + bridgeD*0.5
	bridgeFrontZ := rearZ + bridgeD
	m.chassis.addBox([3]float64{0, bridgeBaseY + bridgeH*0.5, bridgeCenterZ}, [3]float64{w * 0.96, bridgeH, bridgeD})
	m.panel.addBox([3]float64{0, bridgeBaseY + bridgeH*0.48, bridgeFrontZ + 0.008}, [3]float64{w * 0.92, bridgeH * 0.86, 0.018})

	// Left-center bridge: Wide multibeam waterfall spectrogram display.
	msnrxAddWaterfallDisplay(m, rng, [3]float64{-w * 0.18, bridgeBaseY + bridgeH*0.46, bridgeFrontZ + 0.02}, w*0.44, bridgeH*0.62, 0.08, 0)

	// Top frequency & depth telemetry bar across the bridge.
	msnrxAddFrequencyIndicatorRow(m, rng, [3]float64{0, bridgeBaseY + bridgeH*0.86, bridgeFrontZ + 0.022}, w*0.86, 0.068, 16)

	// Right bridge: Paper strip-chart bathymetry recorder (or twin monitors if requested).
	rightX := w * 0.26
	if cfg.recorder == msnrxRecorderMonitors {
		monW := w * 0.18
		monH := bridgeH * 0.56
		msnrxAddSonarMonitor(m, rng, [3]float64{rightX - monW*0.54, bridgeBaseY + bridgeH*0.46, bridgeFrontZ + 0.022}, monW, monH, true)
		msnrxAddSonarMonitor(m, rng, [3]float64{rightX + monW*0.54, bridgeBaseY + bridgeH*0.46, bridgeFrontZ + 0.022}, monW, monH, false)
	} else {
		msnrxAddStripChartRecorder(m, rng, [3]float64{rightX, bridgeBaseY + bridgeH*0.46, bridgeFrontZ + 0.022}, w*0.34, bridgeH*0.60)
	}

	// Right-front desk: Analog bearing/azimuth dial & handwheel plus control bank.
	dialZ := bridgeFrontZ + (frontZ-bridgeFrontZ)*0.50
	msnrxAddBearingDialAndWheel(m, rng, [3]float64{w * 0.24, deskY + deskThick*0.5 + 0.012, dialZ}, 0.125, 0.24)
	msnrxAddControlCluster(m, rng, [3]float64{w * 0.04, deskY + deskThick*0.5 + 0.045, bridgeFrontZ + 0.12}, 0.24, 0.09)

	// Side-mounted headphones on right side hook.
	if cfg.headphones {
		msnrxAddHeadphonesOnHook(m, [3]float64{w*0.5 + 0.012, deskY - 0.06, 0.05}, 1, [3]float64{w * 0.46, deskY + 0.02, bridgeFrontZ + 0.08})
	}
}

// -----------------------------------------------------------------------------
// Style 3: Deep-Sea Abyssal Sensor Console
// -----------------------------------------------------------------------------

func msnrxBuildAbyssal(cfg msnrxNormalizedOpts, rng *msnrxRNG, m *msnrxMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	deskY := h * 0.42
	rearZ := -d * 0.48
	frontZ := d * 0.48

	// Heavy armored pedestal base with pressure-hull rib gussets and 4 elastomer deck isolators.
	footH := 0.06
	baseD := d * 0.64
	baseZ := rearZ + baseD*0.5
	m.chassis.addBox([3]float64{0, footH + (deskY-footH)*0.5, baseZ}, [3]float64{w * 0.84, deskY - footH, baseD})
	for _, sx := range []float64{-1, 1} {
		// Pressure-rib side fins.
		m.chassis.addBox([3]float64{sx * (w * 0.45), footH + (deskY-footH)*0.5, baseZ}, [3]float64{0.065, deskY - footH, baseD * 0.90})
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w * 0.41)
			fz := baseZ + sz*(baseD*0.42)
			m.rubber.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, footH, fz}, 0.055, 0.048, 12, true)
			m.trim.addCylinder([3]float64{fx, footH - 0.01, fz}, [3]float64{fx, footH + 0.012, fz}, 0.058, 0.058, 12, true)
		}
	}
	// Pressurized cable conduits exiting rear base.
	for i := -1; i <= 1; i++ {
		cx := float64(i) * (w * 0.22)
		m.trim.addCylinder([3]float64{cx, footH + 0.14, rearZ}, [3]float64{cx, footH + 0.14, rearZ - 0.07}, 0.028, 0.028, 10, true)
		m.rubber.addCylinder([3]float64{cx, footH + 0.14, rearZ - 0.07}, [3]float64{cx, 0.02, rearZ - 0.09}, 0.022, 0.022, 10, true)
	}

	// Cantilevered ergonomic abyssal control deck with angled wrist rest.
	deskThick := 0.062
	m.chassis.addBox([3]float64{0, deskY, 0}, [3]float64{w * 0.96, deskThick, d * 0.94})
	m.desk.addBox([3]float64{0, deskY + deskThick*0.5 + 0.008, 0.04}, [3]float64{w * 0.90, 0.014, d * 0.84})
	m.rubber.addBox([3]float64{0, deskY + deskThick*0.5 + 0.018, frontZ - 0.06}, [3]float64{w * 0.84, 0.024, 0.065})

	// Upper monolithic telemetry spine with angled wing pods.
	upperBaseY := deskY + deskThick*0.5
	upperH := h - upperBaseY
	spineW := w * 0.40
	spineD := d * 0.44
	spineCenterZ := rearZ + spineD*0.5
	spineFrontZ := rearZ + spineD

	// Central vertical telemetry spine.
	m.chassis.addBox([3]float64{0, upperBaseY + upperH*0.5, spineCenterZ}, [3]float64{spineW, upperH, spineD})
	m.panel.addBox([3]float64{0, upperBaseY + upperH*0.50, spineFrontZ + 0.008}, [3]float64{spineW * 0.90, upperH * 0.88, 0.020})

	// Angled left and right sensor wing housings wrapping toward the operator.
	wingW := w * 0.30
	wingH := upperH * 0.84
	wingY := upperBaseY + wingH*0.5 + 0.04
	wingYaw := 0.24
	for _, sx := range []float64{-1, 1} {
		wx := sx * (spineW*0.5 + wingW*0.44)
		wz := spineCenterZ + 0.06
		m.chassis.addRotatedBox([3]float64{wx, wingY, wz}, [3]float64{wingW, wingH, spineD * 0.82}, 0, -sx*wingYaw, 0)
		// Armored vertical roll-bar guards flanking the wings.
		gx := sx * (w*0.5 - 0.025)
		m.trim.addCylinder(
			[3]float64{gx, upperBaseY, spineFrontZ + 0.10},
			[3]float64{gx, upperBaseY + wingH + 0.02, spineFrontZ + 0.10},
			0.018, 0.018, 10, true,
		)
	}

	// Center column: Tall vertical Waterfall Spectrogram Display.
	msnrxAddWaterfallDisplay(m, rng, [3]float64{0, upperBaseY + upperH*0.48, spineFrontZ + 0.022}, spineW*0.80, upperH*0.56, 0.09, 0)

	// Top crown: Glowing multi-band abyssal frequency spectrum indicator array & status beacon.
	msnrxAddFrequencyIndicatorRow(m, rng, [3]float64{0, upperBaseY + upperH*0.86, spineFrontZ + 0.024}, spineW*0.84, 0.085, 10)
	m.chassis.addBox([3]float64{0, h - 0.02, spineCenterZ + 0.04}, [3]float64{spineW * 1.06, 0.045, spineD + 0.10})
	m.freqWarn.addCylinder([3]float64{0, h, spineCenterZ + 0.04}, [3]float64{0, h + 0.045, spineCenterZ + 0.04}, 0.026, 0.022, 12, true)

	// Wings: Twin flanking sonar monitors (default for abyssal) or strip-chart recorder + auxiliary scope.
	leftWingX := -(spineW*0.5 + wingW*0.42)
	rightWingX := spineW*0.5 + wingW*0.42
	wingFrontZ := spineFrontZ + 0.085
	if cfg.recorder == msnrxRecorderStripChart {
		msnrxAddSonarMonitor(m, rng, [3]float64{leftWingX, wingY + 0.08, wingFrontZ}, wingW*0.82, wingH*0.44, true)
		msnrxAddStripChartRecorder(m, rng, [3]float64{rightWingX, wingY + 0.04, wingFrontZ}, wingW*0.82, wingH*0.56)
	} else {
		msnrxAddSonarMonitor(m, rng, [3]float64{leftWingX, wingY + 0.08, wingFrontZ}, wingW*0.82, wingH*0.46, true)
		msnrxAddSonarMonitor(m, rng, [3]float64{rightWingX, wingY + 0.08, wingFrontZ}, wingW*0.82, wingH*0.46, false)
	}

	// Lower wing frequency/telemetry clusters.
	msnrxAddControlCluster(m, rng, [3]float64{leftWingX, upperBaseY + 0.18, wingFrontZ}, wingW*0.76, 0.16)
	msnrxAddControlCluster(m, rng, [3]float64{rightWingX, upperBaseY + 0.18, wingFrontZ}, wingW*0.76, 0.16)

	// Center-front desk: Heavy knurled Bearing Dial & Handwheel.
	dialZ := spineFrontZ + (frontZ-spineFrontZ)*0.44
	msnrxAddBearingDialAndWheel(m, rng, [3]float64{0, deskY + deskThick*0.5 + 0.014, dialZ}, 0.145, 0.32)

	// Side-mounted acoustic headphones on left wing hook with coiled cord.
	if cfg.headphones {
		msnrxAddHeadphonesOnHook(m, [3]float64{-w*0.5 - 0.012, deskY + 0.24, spineFrontZ + 0.06}, -1, [3]float64{-w * 0.42, deskY + 0.02, spineFrontZ + 0.10})
	}
}

// -----------------------------------------------------------------------------
// Reusable Sonar Station Sub-Assemblies
// -----------------------------------------------------------------------------

// msnrxAddWaterfallDisplay builds a recessed waterfall spectrogram CRT/LCD monitor
// with glare hood, glass lens, glowing acoustic time-frequency bands, and contact traces.
func msnrxAddWaterfallDisplay(m *msnrxMaterials, rng *msnrxRNG, center [3]float64, w, h, hoodD, yaw float64) {
	cx, cy, cz := center[0], center[1], center[2]
	bezel := 0.028

	// Outer bezel frame.
	m.chassis.addRotatedBox([3]float64{cx, cy, cz}, [3]float64{w, h, 0.036}, 0, yaw, 0)
	// Glare hood walls (top, left, right).
	m.panel.addRotatedBox([3]float64{cx, cy + h*0.5 - 0.012, cz + hoodD*0.5}, [3]float64{w, 0.022, hoodD}, 0, yaw, 0)
	m.panel.addRotatedBox([3]float64{cx - w*0.5 + 0.012, cy, cz + hoodD*0.45}, [3]float64{0.022, h, hoodD * 0.90}, 0, yaw, 0)
	m.panel.addRotatedBox([3]float64{cx + w*0.5 - 0.012, cy, cz + hoodD*0.45}, [3]float64{0.022, h, hoodD * 0.90}, 0, yaw, 0)

	// Recessed dark glass screen surface.
	scrW := w - bezel*2
	scrH := h - bezel*2
	m.glass.addRotatedBox([3]float64{cx, cy, cz + 0.012}, [3]float64{scrW, scrH, 0.010}, 0, yaw, 0)

	// Glowing waterfall spectrogram horizontal sweep bands & vertical harmonic contact streaks.
	rows := 9
	for r := 0; r < rows; r++ {
		t := (float64(r) + 0.5) / float64(rows)
		ry := cy - scrH*0.46 + t*scrH*0.92
		bandW := scrW * (0.45 + 0.45*rng.float64())
		bx := cx + rng.rangeF(-scrW*0.18, scrW*0.18)
		m.spectrogram.addRotatedBox([3]float64{bx, ry, cz + 0.019}, [3]float64{bandW, scrH * 0.045, 0.006}, 0, yaw, 0)
	}
	// Vertical bearing/frequency contact tracks descending through the waterfall.
	tracks := 3
	for k := 0; k < tracks; k++ {
		tx := cx + rng.rangeF(-scrW*0.36, scrW*0.36)
		th := scrH * rng.rangeF(0.45, 0.85)
		ty := cy + rng.rangeF(-scrH*0.10, scrH*0.10)
		if k == 0 {
			m.freqWarn.addRotatedBox([3]float64{tx, ty, cz + 0.021}, [3]float64{0.014, th, 0.006}, 0, yaw, 0)
		} else {
			m.freqHigh.addRotatedBox([3]float64{tx, ty, cz + 0.021}, [3]float64{0.012, th, 0.006}, 0, yaw, 0)
		}
	}
	// Calibration reticle ticks along bottom edge of screen.
	for i := -3; i <= 3; i++ {
		rx := cx + float64(i)*(scrW*0.12)
		m.trim.addRotatedBox([3]float64{rx, cy - scrH*0.47, cz + 0.020}, [3]float64{0.006, 0.018, 0.008}, 0, yaw, 0)
	}
}

// msnrxAddSonarMonitor builds a secondary active/passive PPI or A-scan sonar CRT monitor.
func msnrxAddSonarMonitor(m *msnrxMaterials, rng *msnrxRNG, center [3]float64, w, h float64, circularScope bool) {
	cx, cy, cz := center[0], center[1], center[2]
	m.chassis.addBox([3]float64{cx, cy, cz}, [3]float64{w, h, 0.036})
	m.panel.addBox([3]float64{cx, cy, cz + 0.018}, [3]float64{w * 0.92, h * 0.88, 0.016})

	if circularScope {
		r := math.Min(w, h) * 0.36
		// Brass scope bezel ring & dark glass CRT face.
		m.trim.addTorus([3]float64{cx, cy, cz + 0.030}, [3]float64{0, 0, 1}, r, 0.012, 20, 8)
		m.glass.addCylinder([3]float64{cx, cy, cz + 0.022}, [3]float64{cx, cy, cz + 0.030}, r*0.95, r*0.95, 18, true)
		// Concentric glowing range rings & sweep cursor.
		m.spectrogram.addTorus([3]float64{cx, cy, cz + 0.032}, [3]float64{0, 0, 1}, r*0.65, 0.004, 18, 6)
		m.spectrogram.addTorus([3]float64{cx, cy, cz + 0.032}, [3]float64{0, 0, 1}, r*0.32, 0.004, 16, 6)
		sweepAng := rng.rangeF(0, math.Pi*2)
		sx := cx + math.Cos(sweepAng)*r*0.45
		sy := cy + math.Sin(sweepAng)*r*0.45
		m.freqHigh.addRotatedBox([3]float64{sx, sy, cz + 0.033}, [3]float64{r * 0.88, 0.008, 0.005}, 0, 0, sweepAng)
		// Contact echo blip.
		bx := cx + math.Cos(sweepAng+0.55)*r*0.52
		by := cy + math.Sin(sweepAng+0.55)*r*0.52
		m.freqWarn.addCylinder([3]float64{bx, by, cz + 0.030}, [3]float64{bx, by, cz + 0.036}, 0.011, 0.011, 10, true)
	} else {
		// Rectangular A-scan / frequency-spectrum monitor.
		scrW := w * 0.80
		scrH := h * 0.72
		m.glass.addBox([3]float64{cx, cy, cz + 0.026}, [3]float64{scrW, scrH, 0.010})
		bars := 8
		for i := 0; i < bars; i++ {
			bx := cx - scrW*0.42 + (float64(i)+0.5)*(scrW*0.84/float64(bars))
			bh := scrH * (0.18 + 0.68*rng.float64())
			by := cy - scrH*0.42 + bh*0.5
			if bh > scrH*0.66 {
				m.freqWarn.addBox([3]float64{bx, by, cz + 0.033}, [3]float64{scrW * 0.065, bh, 0.006})
			} else {
				m.spectrogram.addBox([3]float64{bx, by, cz + 0.033}, [3]float64{scrW * 0.065, bh, 0.006})
			}
		}
	}

	// Twin rotary calibration knobs along bottom right of bezel.
	for i := 0; i < 2; i++ {
		kx := cx + w*0.26 + float64(i)*0.048
		ky := cy - h*0.38
		m.rubber.addCylinder([3]float64{kx, ky, cz + 0.022}, [3]float64{kx, ky, cz + 0.046}, 0.014, 0.012, 10, true)
		m.trim.addCylinder([3]float64{kx, ky, cz + 0.044}, [3]float64{kx, ky, cz + 0.049}, 0.007, 0.007, 8, true)
	}
}

// msnrxAddStripChartRecorder builds an electromechanical paper strip-chart acoustic recorder
// with upper supply spool, lower take-up roller, printed trace sheet, and brass stylus carriage.
func msnrxAddStripChartRecorder(m *msnrxMaterials, rng *msnrxRNG, center [3]float64, w, h float64) {
	cx, cy, cz := center[0], center[1], center[2]

	// Recessed recorder housing with hinged viewing frame.
	m.chassis.addBox([3]float64{cx, cy, cz + 0.012}, [3]float64{w, h, 0.052})
	m.panel.addBox([3]float64{cx, cy, cz + 0.032}, [3]float64{w * 0.88, h * 0.86, 0.018})

	// Upper and lower paper feed rollers.
	rollW := w * 0.78
	for _, sy := range []float64{-1, 1} {
		ry := cy + sy*(h*0.34)
		m.paper.addCylinder([3]float64{cx - rollW*0.5, ry, cz + 0.048}, [3]float64{cx + rollW*0.5, ry, cz + 0.048}, 0.024, 0.024, 12, true)
		m.trim.addCylinder([3]float64{cx - rollW*0.56, ry, cz + 0.048}, [3]float64{cx + rollW*0.56, ry, cz + 0.048}, 0.008, 0.008, 8, true)
	}

	// Continuous chart paper sheet stretched across the platen.
	sheetW := rollW * 0.96
	sheetH := h * 0.68
	m.paper.addBox([3]float64{cx, cy, cz + 0.046}, [3]float64{sheetW, sheetH, 0.008})

	// Dark ink acoustic trace line segments plotted across the paper.
	segs := 7
	prevX := cx + rng.rangeF(-sheetW*0.28, sheetW*0.28)
	prevY := cy - sheetH*0.42
	for i := 1; i <= segs; i++ {
		ny := cy - sheetH*0.42 + float64(i)*(sheetH*0.84/float64(segs))
		nx := cx + rng.rangeF(-sheetW*0.34, sheetW*0.34)
		m.panel.addCylinder([3]float64{prevX, prevY, cz + 0.052}, [3]float64{nx, ny, cz + 0.052}, 0.004, 0.004, 6, true)
		prevX, prevY = nx, ny
	}

	// Horizontal brass stylus rail and sliding pen carriage.
	railY := cy + rng.rangeF(-h*0.14, h*0.14)
	m.trim.addCylinder([3]float64{cx - w*0.42, railY, cz + 0.068}, [3]float64{cx + w*0.42, railY, cz + 0.068}, 0.006, 0.006, 8, true)
	penX := cx + rng.rangeF(-sheetW*0.30, sheetW*0.30)
	m.trim.addBox([3]float64{penX, railY, cz + 0.066}, [3]float64{0.028, 0.032, 0.024})
	m.freqWarn.addCylinder([3]float64{penX, railY, cz + 0.064}, [3]float64{penX, railY, cz + 0.050}, 0.004, 0.002, 6, true)

	// Side paper-feed thumbwheel & power indicator LED.
	m.rubber.addCylinder([3]float64{cx + w*0.44, cy - h*0.34, cz + 0.048}, [3]float64{cx + w*0.48, cy - h*0.34, cz + 0.048}, 0.020, 0.020, 10, true)
	m.freqHigh.addCylinder([3]float64{cx - w*0.38, cy + h*0.40, cz + 0.036}, [3]float64{cx - w*0.38, cy + h*0.40, cz + 0.046}, 0.008, 0.008, 8, true)
}

// msnrxAddBearingDialAndWheel builds an angled analog bearing compass dial
// paired with a heavy spoked handwheel for hydrophone array training.
func msnrxAddBearingDialAndWheel(m *msnrxMaterials, rng *msnrxRNG, base [3]float64, dialR, tiltRad float64) {
	bx, by, bz := base[0], base[1], base[2]

	// Angled cast-metal bearing turret housing.
	houseH := 0.095
	houseW := dialR * 2.45
	houseD := dialR * 2.30
	m.chassis.addRotatedBox([3]float64{bx, by + houseH*0.5, bz}, [3]float64{houseW, houseH, houseD}, tiltRad, 0, 0)

	// Glowing compass rose face & brass bezel ring on top of turret.
	faceY := by + houseH + 0.004
	faceZ := bz + math.Sin(tiltRad)*0.02
	m.dialGlow.addCylinder([3]float64{bx, faceY - 0.006, faceZ}, [3]float64{bx, faceY + 0.006, faceZ}, dialR*0.92, dialR*0.92, 22, true)
	m.trim.addTorus([3]float64{bx, faceY + 0.006, faceZ}, [3]float64{0, 1, 0}, dialR*0.96, 0.011, 22, 8)
	m.glass.addCylinder([3]float64{bx, faceY + 0.006, faceZ}, [3]float64{bx, faceY + 0.010, faceZ}, dialR*0.90, dialR*0.90, 20, true)

	// Cardinal tick marks around dial perimeter.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (math.Pi * 2 / 12.0)
		tx := bx + math.Cos(ang)*dialR*0.78
		tz := faceZ + math.Sin(ang)*dialR*0.78
		tickLen := 0.018
		if i%3 == 0 {
			tickLen = 0.028
		}
		m.panel.addRotatedBox([3]float64{tx, faceY + 0.009, tz}, [3]float64{tickLen, 0.004, 0.006}, 0, -ang, 0)
	}

	// Bearing indicator needle oriented by deterministic seed.
	bearingAng := rng.rangeF(0, math.Pi*2)
	nx := bx + math.Cos(bearingAng)*dialR*0.32
	nz := faceZ + math.Sin(bearingAng)*dialR*0.32
	m.freqWarn.addRotatedBox([3]float64{nx, faceY + 0.013, nz}, [3]float64{dialR * 0.72, 0.005, 0.010}, 0, -bearingAng, 0)
	m.trim.addCylinder([3]float64{bx, faceY + 0.006, faceZ}, [3]float64{bx, faceY + 0.020, faceZ}, 0.016, 0.012, 10, true)

	// Front-mounted spoked bearing handwheel on horizontal shaft.
	wheelR := dialR * 0.72
	shaftZ0 := bz + houseD*0.44
	shaftZ1 := shaftZ0 + 0.075
	wheelY := by + houseH*0.46
	m.trim.addCylinder([3]float64{bx, wheelY, shaftZ0}, [3]float64{bx, wheelY, shaftZ1}, 0.018, 0.016, 12, true)
	// Outer rubberized rim & brass hub.
	m.rubber.addTorus([3]float64{bx, wheelY, shaftZ1}, [3]float64{0, 0, 1}, wheelR, 0.014, 20, 8)
	m.trim.addCylinder([3]float64{bx, wheelY, shaftZ1 - 0.012}, [3]float64{bx, wheelY, shaftZ1 + 0.018}, 0.026, 0.022, 12, true)
	// 3 brass spokes + crank spinner knob.
	for s := 0; s < 3; s++ {
		ang := bearingAng + float64(s)*(math.Pi*2/3.0)
		ex := bx + math.Cos(ang)*wheelR
		ey := wheelY + math.Sin(ang)*wheelR
		m.trim.addCylinder([3]float64{bx, wheelY, shaftZ1}, [3]float64{ex, ey, shaftZ1}, 0.008, 0.007, 8, true)
		if s == 0 {
			// Rotating crank handle on rim.
			m.rubber.addCylinder([3]float64{ex, ey, shaftZ1}, [3]float64{ex, ey, shaftZ1 + 0.048}, 0.010, 0.012, 10, true)
		}
	}
}

// msnrxAddFrequencyIndicatorRow builds a horizontal array of glowing frequency band
// indicator lamps and vertical LED bar-graph columns.
func msnrxAddFrequencyIndicatorRow(m *msnrxMaterials, rng *msnrxRNG, center [3]float64, w, h float64, count int) {
	cx, cy, cz := center[0], center[1], center[2]
	if count < 4 {
		count = 4
	}
	m.panel.addBox([3]float64{cx, cy, cz}, [3]float64{w, h, 0.022})
	m.trim.addBox([3]float64{cx, cy + h*0.5, cz + 0.006}, [3]float64{w, 0.008, 0.026})
	m.trim.addBox([3]float64{cx, cy - h*0.5, cz + 0.006}, [3]float64{w, 0.008, 0.026})

	step := (w * 0.90) / float64(count)
	for i := 0; i < count; i++ {
		ix := cx - w*0.45 + (float64(i)+0.5)*step
		level := 0.25 + 0.72*rng.float64()
		barH := h * 0.74 * level
		by := cy - h*0.37 + barH*0.5
		if level > 0.74 {
			m.freqWarn.addBox([3]float64{ix, by, cz + 0.014}, [3]float64{step * 0.56, barH, 0.010})
		} else {
			m.freqHigh.addBox([3]float64{ix, by, cz + 0.014}, [3]float64{step * 0.56, barH, 0.010})
		}
	}
}

// msnrxAddControlCluster builds a compact bank of rotary hydrophone gain dials,
// toggle switches, and illuminated status pushbuttons.
func msnrxAddControlCluster(m *msnrxMaterials, rng *msnrxRNG, center [3]float64, w, h float64) {
	cx, cy, cz := center[0], center[1], center[2]
	m.panel.addBox([3]float64{cx, cy, cz}, [3]float64{w, h, 0.018})

	// Upper row: rotary gain & filter knobs.
	knobs := 4
	for i := 0; i < knobs; i++ {
		kx := cx - w*0.38 + float64(i)*(w*0.76/float64(knobs-1))
		ky := cy + h*0.22
		m.rubber.addCylinder([3]float64{kx, ky, cz + 0.008}, [3]float64{kx, ky, cz + 0.034}, 0.018, 0.015, 10, true)
		m.trim.addCylinder([3]float64{kx, ky, cz + 0.032}, [3]float64{kx, ky, cz + 0.038}, 0.008, 0.008, 8, true)
	}

	// Lower row: metallic toggle switches & status indicator lights.
	switches := 5
	for i := 0; i < switches; i++ {
		sx := cx - w*0.40 + float64(i)*(w*0.80/float64(switches-1))
		sy := cy - h*0.22
		m.trim.addCylinder([3]float64{sx, sy, cz + 0.008}, [3]float64{sx, sy, cz + 0.018}, 0.008, 0.008, 8, true)
		tilt := 0.35
		if rng.float64() < 0.5 {
			tilt = -0.35
		}
		m.trim.addRotatedBox([3]float64{sx, sy + tilt*0.012, cz + 0.028}, [3]float64{0.005, 0.005, 0.024}, tilt, 0, 0)
		if i%2 == 0 {
			m.freqHigh.addCylinder([3]float64{sx, sy + 0.024, cz + 0.008}, [3]float64{sx, sy + 0.024, cz + 0.016}, 0.005, 0.005, 8, true)
		}
	}
}

// msnrxAddHeadphonesOnHook builds studio/naval acoustic headphones hanging from a side brass hook
// with earcup cushions, curved headband, and a coiled hydrophone cable plugged into the console.
func msnrxAddHeadphonesOnHook(m *msnrxMaterials, hookPos [3]float64, sideSign float64, jackPos [3]float64) {
	hx, hy, hz := hookPos[0], hookPos[1], hookPos[2]

	// Wall/side-plate flange and curved brass hook peg.
	m.trim.addBox([3]float64{hx, hy, hz}, [3]float64{0.016, 0.065, 0.045})
	hookTipX := hx + sideSign*0.085
	m.trim.addCylinder([3]float64{hx, hy, hz}, [3]float64{hookTipX, hy, hz}, 0.009, 0.009, 10, true)
	m.trim.addCylinder([3]float64{hookTipX, hy, hz}, [3]float64{hookTipX, hy + 0.024, hz}, 0.009, 0.007, 10, true)

	// Hanging headphones centered under hook peg.
	hpX := hx + sideSign*0.052
	bandCenterY := hy - 0.085
	bandR := 0.085
	// Curved padded headband arch resting over the hook.
	m.rubber.addArcTube(
		[3]float64{hpX, bandCenterY, hz},
		[3]float64{1, 0, 0},
		[3]float64{0, 0, 1},
		bandR, 0.012,
		0.15, math.Pi-0.15,
		14, 8,
	)
	// Twin acoustic earcups with metallic cans and rubber cushions.
	for _, sz := range []float64{-1, 1} {
		ez := hz + sz*(bandR*0.86)
		ey := bandCenterY - 0.015
		// Earcup yoke.
		m.trim.addCylinder([3]float64{hpX, bandCenterY + 0.02, hz + sz*bandR*0.95}, [3]float64{hpX, ey, ez}, 0.005, 0.005, 8, true)
		// Outer acoustic shell.
		m.chassis.addCylinder([3]float64{hpX, ey, ez + sz*0.024}, [3]float64{hpX, ey, ez}, 0.036, 0.042, 14, true)
		// Brass accent cap.
		m.trim.addCylinder([3]float64{hpX, ey, ez + sz*0.024}, [3]float64{hpX, ey, ez + sz*0.030}, 0.022, 0.018, 12, true)
		// Padded circumaural rubber cushion.
		m.rubber.addTorus([3]float64{hpX, ey, ez - sz*0.004}, [3]float64{0, 0, 1}, 0.036, 0.013, 16, 8)
	}

	// Coiled hydrophone cord from front earcup to console jack.
	cordStart := [3]float64{hpX, bandCenterY - 0.055, hz + bandR*0.86}
	m.trim.addCylinder(jackPos, [3]float64{jackPos[0] + sideSign*0.024, jackPos[1], jackPos[2]}, 0.010, 0.008, 8, true)
	msnrxAddCoiledCable(m.rubber, cordStart, [3]float64{jackPos[0] + sideSign*0.024, jackPos[1], jackPos[2]}, 8, 0.012, 0.0038, 8, 6)
}

func msnrxAddCoiledCable(sub *msnrxSubmesh, p0, p1 [3]float64, coils int, coilR, wireR float64, segsPerCoil, tubeSegs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-5 || coils < 1 {
		return
	}
	ax, ay, az := dx/dist, dy/dist, dz/dist
	u, v := msnrxOrthoBasis(ax, ay, az)

	totalSegs := coils * segsPerCoil
	pts := make([][3]float64, totalSegs+1)
	for i := 0; i <= totalSegs; i++ {
		t := float64(i) / float64(totalSegs)
		// Droop downward in the middle of the cord.
		sag := -0.07 * math.Sin(t*math.Pi)
		ang := t * float64(coils) * math.Pi * 2.0
		// Taper coil radius smoothly at endpoints.
		env := math.Sin(t * math.Pi)
		r := coilR * (0.25 + 0.75*env)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts[i] = [3]float64{
			p0[0] + dx*t + (u[0]*ca+v[0]*sa)*r,
			p0[1] + dy*t + sag + (u[1]*ca+v[1]*sa)*r,
			p0[2] + dz*t + (u[2]*ca+v[2]*sa)*r,
		}
	}
	for i := 0; i < totalSegs; i++ {
		sub.addCylinder(pts[i], pts[i+1], wireR, wireR, tubeSegs, false)
	}
}

// -----------------------------------------------------------------------------
// Low-Level Procedural Mesh Builder (msnrxSubmesh)
// -----------------------------------------------------------------------------

type msnrxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msnrxSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	nx, ny, nz := msnrxNormalize3(n[0], n[1], n[2])
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msnrxSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msnrxSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *msnrxSubmesh) addBox(center, size [3]float64) {
	s.addRotatedBox(center, size, 0, 0, 0)
}

func (s *msnrxSubmesh) addRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := msnrxRotateEuler(f.n, rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rp := msnrxRotateEuler(f.v[i], rx, ry, rz)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			idx[i] = s.addVertex(p, rn, uvs[i][0], uvs[i][1])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (s *msnrxSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, capped bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	h := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if h < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	ax, ay, az := dx/h, dy/h, dz/h
	u, v := msnrxOrthoBasis(ax, ay, az)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * math.Pi * 2.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		n := [3]float64{rx + ax*slope, ry + ay*slope, rz + az*slope}
		q0 := [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		q1 := [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
		ring0[i] = s.addVertex(q0, n, tu, 0)
		ring1[i] = s.addVertex(q1, n, tu, 1)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capped {
		if r0 > 1e-7 {
			n0 := [3]float64{-ax, -ay, -az}
			c0 := s.addVertex(p0, n0, 0.5, 0.5)
			capIdx := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * math.Pi * 2.0
				ca, sa := math.Cos(ang), math.Sin(ang)
				q := [3]float64{p0[0] + (u[0]*ca+v[0]*sa)*r0, p0[1] + (u[1]*ca+v[1]*sa)*r0, p0[2] + (u[2]*ca+v[2]*sa)*r0}
				capIdx[i] = s.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.addTri(c0, capIdx[(i+1)%segs], capIdx[i])
			}
		}
		if r1 > 1e-7 {
			n1 := [3]float64{ax, ay, az}
			c1 := s.addVertex(p1, n1, 0.5, 0.5)
			capIdx := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * math.Pi * 2.0
				ca, sa := math.Cos(ang), math.Sin(ang)
				q := [3]float64{p1[0] + (u[0]*ca+v[0]*sa)*r1, p1[1] + (u[1]*ca+v[1]*sa)*r1, p1[2] + (u[2]*ca+v[2]*sa)*r1}
				capIdx[i] = s.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				s.addTri(c1, capIdx[i], capIdx[(i+1)%segs])
			}
		}
	}
}

func (s *msnrxSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	ax, ay, az := msnrxNormalize3(axis[0], axis[1], axis[2])
	u, v := msnrxOrthoBasis(ax, ay, az)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * math.Pi * 2.0
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		ringC := [3]float64{center[0] + rad[0]*majorR, center[1] + rad[1]*majorR, center[2] + rad[2]*majorR}
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * math.Pi * 2.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := [3]float64{
				rad[0]*cp + ax*sp,
				rad[1]*cp + ay*sp,
				rad[2]*cp + az*sp,
			}
			p := [3]float64{
				ringC[0] + n[0]*minorR,
				ringC[1] + n[1]*minorR,
				ringC[2] + n[2]*minorR,
			}
			grid[i][j] = s.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (s *msnrxSubmesh) addArcTube(center, normal, startDir [3]float64, radius, tubeR, startAng, endAng float64, arcSegs, tubeSegs int) {
	if arcSegs < 2 {
		arcSegs = 2
	}
	if tubeSegs < 5 {
		tubeSegs = 5
	}
	nx, ny, nz := msnrxNormalize3(normal[0], normal[1], normal[2])
	// Project startDir onto plane perpendicular to normal.
	dot := startDir[0]*nx + startDir[1]*ny + startDir[2]*nz
	ux, uy, uz := msnrxNormalize3(startDir[0]-dot*nx, startDir[1]-dot*ny, startDir[2]-dot*nz)
	vx, vy, vz := msnrxCross3(nx, ny, nz, ux, uy, uz)

	grid := make([][]uint32, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		tu := float64(i) / float64(arcSegs)
		ang := startAng + (endAng-startAng)*tu
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{ux*ca + vx*sa, uy*ca + vy*sa, uz*ca + vz*sa}
		ringC := [3]float64{center[0] + rad[0]*radius, center[1] + rad[1]*radius, center[2] + rad[2]*radius}
		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			tv := float64(j) / float64(tubeSegs)
			phi := tv * math.Pi * 2.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := [3]float64{
				rad[0]*cp + nx*sp,
				rad[1]*cp + ny*sp,
				rad[2]*cp + nz*sp,
			}
			p := [3]float64{
				ringC[0] + n[0]*tubeR,
				ringC[1] + n[1]*tubeR,
				ringC[2] + n[2]*tubeR,
			}
			grid[i][j] = s.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Math & IO Utilities
// -----------------------------------------------------------------------------

func msnrxNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msnrxCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func msnrxOrthoBasis(ax, ay, az float64) ([3]float64, [3]float64) {
	var ref [3]float64
	if math.Abs(ay) < 0.9 {
		ref = [3]float64{0, 1, 0}
	} else {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := msnrxCross3(ref[0], ref[1], ref[2], ax, ay, az)
	ux, uy, uz = msnrxNormalize3(ux, uy, uz)
	vx, vy, vz := msnrxCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = msnrxNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func msnrxRotateEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		y, z = y*cx-z*sx, y*sx+z*cx
	}
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		x, y = x*cz-y*sz, x*sz+y*cz
	}
	return [3]float64{x, y, z}
}

func msnrxCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func msnrxCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msnrxCleanZero(v[0]), msnrxCleanZero(v[1]), msnrxCleanZero(v[2])}
}

func msnrxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-sonarstation-*.tmp")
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
