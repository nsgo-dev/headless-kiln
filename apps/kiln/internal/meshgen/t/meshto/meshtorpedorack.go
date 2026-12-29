package meshto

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

var MeshtorpedorackCommand = &clikit.Command{
	Name:    "meshtorpedorack",
	Summary: "Generate procedural submarine torpedo storage rack, loading cradle, and photon torpedo magazine bay GLBs (wwii, modern, scifi)",
	Define:  mtrprDefine,
}

const (
	mtrprDefaultStyle    = "wwii"
	mtrprDefaultTiers    = 2
	mtrprDefaultSlots    = 2
	mtrprDefaultLoading  = "stowed"
	mtrprDefaultMaterial = "auto"
	mtrprDefaultSeed     = int64(1)

	mtrprMinTiers  = 1
	mtrprMaxTiers  = 4
	mtrprMinSlots  = 1
	mtrprMaxSlots  = 4
	mtrprMaxWidth  = 12.0
	mtrprMaxLength = 12.0
	mtrprMaxHeight = 8.0
)

type mtrprOptions struct {
	Style     string
	Tiers     int
	Slots     int
	Torpedoes int // -1 means fill all slots
	Loading   string
	Hoist     bool
	Clamps    bool
	Material  string
	Width     float64
	Length    float64
	Height    float64
	Seed      int64
}

type mtrprReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Tiers     int        `json:"tiers"`
	Slots     int        `json:"slots"`
	Capacity  int        `json:"capacity"`
	Torpedoes int        `json:"torpedoes"`
	Loading   string     `json:"loading"`
	Hoist     bool       `json:"hoist"`
	Clamps    bool       `json:"clamps"`
	Width     float64    `json:"width"`
	Length    float64    `json:"length"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrprResult struct {
	clikit.Result
	mtrprReport
}

func mtrprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		tiers     int
		slots     int
		torpedoes int
		loading   string
		hoist     bool
		clamps    bool
		material  string
		width     float64
		length    float64
		height    float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtrprDefaultStyle, "torpedo rack `style`: wwii, modern, or scifi")
	fs.IntVar(&tiers, "tiers", mtrprDefaultTiers, "number of vertical storage `tiers` (1..4)")
	fs.IntVar(&slots, "slots", mtrprDefaultSlots, "number of horizontal torpedo `slots` per tier (1..4)")
	fs.IntVar(&torpedoes, "torpedoes", -1, "number of loaded `torpedoes` (-1 fills all slots, 0..tiers*slots)")
	fs.StringVar(&loading, "loading", mtrprDefaultLoading, "loading `state`: stowed, loading, or ready")
	fs.BoolVar(&hoist, "hoist", true, "include overhead hoist rail, trolley, winch drum, and lifting slings")
	fs.BoolVar(&clamps, "clamps", true, "include hinged cradle retaining clamps, bolts, and saddle liners")
	fs.StringVar(&material, "material", mtrprDefaultMaterial, "material `preset`: auto, naval-steel, olive-drab, weathered-iron, stealth-grey, or titanium-holo")
	fs.Float64Var(&width, "width", 0, "overall rack bay `width` in meters (0 uses style/slot default)")
	fs.Float64Var(&length, "length", 0, "overall rack `length` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall rack `height` in meters (0 uses style/tier default)")
	fs.Int64Var(&seed, "seed", mtrprDefaultSeed, "deterministic PRNG `seed` for mechanical variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh torpedorack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh torpedorack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtrprValidStyle(style) {
			return clikit.Usagef("-style must be wwii, modern, or scifi, got %q", style)
		}
		if tiers < mtrprMinTiers || tiers > mtrprMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mtrprMinTiers, mtrprMaxTiers, tiers)
		}
		if slots < mtrprMinSlots || slots > mtrprMaxSlots {
			return clikit.Usagef("-slots must be in [%d, %d], got %d", mtrprMinSlots, mtrprMaxSlots, slots)
		}
		capacity := tiers * slots
		if torpedoes < -1 || torpedoes > capacity {
			return clikit.Usagef("-torpedoes must be -1 (full) or in [0, %d], got %d", capacity, torpedoes)
		}

		loading = strings.ToLower(strings.TrimSpace(loading))
		if !mtrprValidLoading(loading) {
			return clikit.Usagef("-loading must be stowed, loading, or ready, got %q", loading)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mtrprValidMaterial(material) {
			return clikit.Usagef("-material must be auto, naval-steel, olive-drab, weathered-iron, stealth-grey, or titanium-holo, got %q", material)
		}

		if err := mtrprValidateDim("-width", width, mtrprMaxWidth); err != nil {
			return err
		}
		if err := mtrprValidateDim("-length", length, mtrprMaxLength); err != nil {
			return err
		}
		if err := mtrprValidateDim("-height", height, mtrprMaxHeight); err != nil {
			return err
		}

		opts := mtrprOptions{
			Style:     style,
			Tiers:     tiers,
			Slots:     slots,
			Torpedoes: torpedoes,
			Loading:   loading,
			Hoist:     hoist,
			Clamps:    clamps,
			Material:  material,
			Width:     width,
			Length:    length,
			Height:    height,
			Seed:      seed,
		}

		rep, err := mtrprWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrprResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtorpedorack"},
			mtrprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, tiers=%d, slots=%d, torpedoes=%d/%d, loading=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Tiers, rep.Slots, rep.Torpedoes, rep.Capacity, rep.Loading,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrprValidStyle(s string) bool {
	switch s {
	case "wwii", "modern", "scifi":
		return true
	default:
		return false
	}
}

func mtrprValidLoading(s string) bool {
	switch s {
	case "stowed", "loading", "ready":
		return true
	default:
		return false
	}
}

func mtrprValidMaterial(s string) bool {
	switch s {
	case "auto", "naval-steel", "olive-drab", "weathered-iron", "stealth-grey", "titanium-holo":
		return true
	default:
		return false
	}
}

func mtrprValidateDim(name string, v, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxV {
		return clikit.Usagef("%s must be 0 (default) or in (0, %v], got %v", name, maxV, v)
	}
	return nil
}

type mtrprNormalizedOpts struct {
	style     string
	material  string
	tiers     int
	slots     int
	capacity  int
	torpedoes int
	loading   string
	hoist     bool
	clamps    bool
	width     float64
	length    float64
	height    float64
	seed      int64
}

func mtrprStyleDefaults(style string, tiers, slots int, hoist bool) (w, l, h float64) {
	var slotPitch, tierPitch, basePad, hoistAdd, defLen float64
	switch style {
	case "modern":
		slotPitch = 0.88
		tierPitch = 0.84
		basePad = 0.42
		defLen = 5.40
		hoistAdd = 0.68
	case "scifi":
		slotPitch = 0.96
		tierPitch = 0.90
		basePad = 0.48
		defLen = 4.80
		hoistAdd = 0.72
	default: // wwii
		slotPitch = 0.84
		tierPitch = 0.80
		basePad = 0.36
		defLen = 5.80
		hoistAdd = 0.66
	}
	w = float64(slots)*slotPitch + 0.56
	l = defLen
	h = basePad + float64(tiers)*tierPitch
	if hoist {
		h += hoistAdd
	}
	return w, l, h
}

func mtrprResolveMaterial(style, mat string) string {
	if mat != "" && mat != "auto" {
		return mat
	}
	switch style {
	case "modern":
		return "stealth-grey"
	case "scifi":
		return "titanium-holo"
	default:
		return "naval-steel"
	}
}

func mtrprNormalizeOptions(opts mtrprOptions) (mtrprNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrprDefaultStyle
	}
	if !mtrprValidStyle(style) {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: unsupported style %q", opts.Style)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = mtrprDefaultTiers
	}
	if tiers < mtrprMinTiers || tiers > mtrprMaxTiers {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: tiers must be in [%d, %d], got %d", mtrprMinTiers, mtrprMaxTiers, tiers)
	}

	slots := opts.Slots
	if slots == 0 {
		slots = mtrprDefaultSlots
	}
	if slots < mtrprMinSlots || slots > mtrprMaxSlots {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: slots must be in [%d, %d], got %d", mtrprMinSlots, mtrprMaxSlots, slots)
	}

	capacity := tiers * slots
	torpedoes := opts.Torpedoes
	if torpedoes < 0 {
		if torpedoes == -1 {
			torpedoes = capacity
		} else {
			return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: torpedoes must be -1 or in [0, %d], got %d", capacity, opts.Torpedoes)
		}
	}
	if torpedoes > capacity {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: torpedoes %d exceeds rack capacity %d", torpedoes, capacity)
	}

	loading := strings.ToLower(strings.TrimSpace(opts.Loading))
	if loading == "" {
		loading = mtrprDefaultLoading
	}
	if !mtrprValidLoading(loading) {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: unsupported loading state %q", opts.Loading)
	}

	matIn := strings.ToLower(strings.TrimSpace(opts.Material))
	if matIn == "" {
		matIn = mtrprDefaultMaterial
	}
	if !mtrprValidMaterial(matIn) {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: unsupported material %q", opts.Material)
	}
	matResolved := mtrprResolveMaterial(style, matIn)

	defW, defL, defH := mtrprStyleDefaults(style, tiers, slots, opts.Hoist)
	w, l, h := opts.Width, opts.Length, opts.Height
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > mtrprMaxWidth {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: invalid width %v", opts.Width)
	}
	if math.IsNaN(l) || math.IsInf(l, 0) || l < 0 || l > mtrprMaxLength {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: invalid length %v", opts.Length)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > mtrprMaxHeight {
		return mtrprNormalizedOpts{}, fmt.Errorf("gen mesh torpedorack: invalid height %v", opts.Height)
	}
	if w == 0 {
		w = defW
	}
	if l == 0 {
		l = defL
	}
	if h == 0 {
		h = defH
	}

	return mtrprNormalizedOpts{
		style:     style,
		material:  matResolved,
		tiers:     tiers,
		slots:     slots,
		capacity:  capacity,
		torpedoes: torpedoes,
		loading:   loading,
		hoist:     opts.Hoist,
		clamps:    opts.Clamps,
		width:     w,
		length:    l,
		height:    h,
		seed:      opts.Seed,
	}, nil
}

type mtrprMaterials struct {
	frame     *mtrprSubmesh
	secondary *mtrprSubmesh
	torpBody  *mtrprSubmesh
	warhead   *mtrprSubmesh
	brass     *mtrprSubmesh
	rubber    *mtrprSubmesh
	hazard    *mtrprSubmesh
	emissive  *mtrprSubmesh
}

type mtrprPaletteEntry struct {
	color    [3]float32
	rough    float32
	metal    float32
	emissive [3]float32
}

type mtrprPalette struct {
	frame     mtrprPaletteEntry
	secondary mtrprPaletteEntry
	torpBody  mtrprPaletteEntry
	warhead   mtrprPaletteEntry
	brass     mtrprPaletteEntry
	rubber    mtrprPaletteEntry
	hazard    mtrprPaletteEntry
	emissive  mtrprPaletteEntry
}

func mtrprGetPalette(preset, loading string) mtrprPalette {
	armedGlow := [3]float32{0.15, 0.72, 1.0}
	if loading == "ready" {
		armedGlow = [3]float32{1.0, 0.28, 0.08}
	} else if loading == "loading" {
		armedGlow = [3]float32{1.0, 0.74, 0.12}
	}

	switch preset {
	case "olive-drab":
		return mtrprPalette{
			frame:     mtrprPaletteEntry{color: [3]float32{0.22, 0.25, 0.18}, rough: 0.62, metal: 0.65},
			secondary: mtrprPaletteEntry{color: [3]float32{0.16, 0.18, 0.14}, rough: 0.68, metal: 0.72},
			torpBody:  mtrprPaletteEntry{color: [3]float32{0.19, 0.23, 0.17}, rough: 0.44, metal: 0.78},
			warhead:   mtrprPaletteEntry{color: [3]float32{0.64, 0.14, 0.10}, rough: 0.42, metal: 0.35},
			brass:     mtrprPaletteEntry{color: [3]float32{0.76, 0.58, 0.22}, rough: 0.28, metal: 0.92},
			rubber:    mtrprPaletteEntry{color: [3]float32{0.07, 0.07, 0.075}, rough: 0.86, metal: 0.04},
			hazard:    mtrprPaletteEntry{color: [3]float32{0.78, 0.58, 0.08}, rough: 0.48, metal: 0.22},
			emissive:  mtrprPaletteEntry{color: [3]float32{0.85, 0.72, 0.36}, rough: 0.30, metal: 0.10, emissive: [3]float32{0.45, 0.35, 0.14}},
		}
	case "weathered-iron":
		return mtrprPalette{
			frame:     mtrprPaletteEntry{color: [3]float32{0.23, 0.21, 0.19}, rough: 0.76, metal: 0.74},
			secondary: mtrprPaletteEntry{color: [3]float32{0.28, 0.22, 0.17}, rough: 0.82, metal: 0.68},
			torpBody:  mtrprPaletteEntry{color: [3]float32{0.26, 0.27, 0.28}, rough: 0.56, metal: 0.82},
			warhead:   mtrprPaletteEntry{color: [3]float32{0.54, 0.16, 0.11}, rough: 0.58, metal: 0.38},
			brass:     mtrprPaletteEntry{color: [3]float32{0.68, 0.49, 0.20}, rough: 0.40, metal: 0.88},
			rubber:    mtrprPaletteEntry{color: [3]float32{0.08, 0.075, 0.07}, rough: 0.90, metal: 0.03},
			hazard:    mtrprPaletteEntry{color: [3]float32{0.66, 0.44, 0.10}, rough: 0.62, metal: 0.24},
			emissive:  mtrprPaletteEntry{color: [3]float32{0.82, 0.62, 0.30}, rough: 0.35, metal: 0.10, emissive: [3]float32{0.35, 0.24, 0.10}},
		}
	case "stealth-grey":
		return mtrprPalette{
			frame:     mtrprPaletteEntry{color: [3]float32{0.24, 0.27, 0.30}, rough: 0.50, metal: 0.72},
			secondary: mtrprPaletteEntry{color: [3]float32{0.15, 0.17, 0.20}, rough: 0.56, metal: 0.78},
			torpBody:  mtrprPaletteEntry{color: [3]float32{0.13, 0.18, 0.17}, rough: 0.40, metal: 0.64},
			warhead:   mtrprPaletteEntry{color: [3]float32{0.12, 0.13, 0.15}, rough: 0.36, metal: 0.52},
			brass:     mtrprPaletteEntry{color: [3]float32{0.72, 0.74, 0.77}, rough: 0.24, metal: 0.94},
			rubber:    mtrprPaletteEntry{color: [3]float32{0.06, 0.065, 0.07}, rough: 0.84, metal: 0.04},
			hazard:    mtrprPaletteEntry{color: [3]float32{0.84, 0.62, 0.06}, rough: 0.44, metal: 0.20},
			emissive:  mtrprPaletteEntry{color: armedGlow, rough: 0.22, metal: 0.10, emissive: [3]float32{armedGlow[0] * 1.2, armedGlow[1] * 1.2, armedGlow[2] * 1.2}},
		}
	case "titanium-holo":
		return mtrprPalette{
			frame:     mtrprPaletteEntry{color: [3]float32{0.28, 0.31, 0.36}, rough: 0.34, metal: 0.86},
			secondary: mtrprPaletteEntry{color: [3]float32{0.14, 0.16, 0.20}, rough: 0.42, metal: 0.82},
			torpBody:  mtrprPaletteEntry{color: [3]float32{0.18, 0.20, 0.25}, rough: 0.28, metal: 0.88},
			warhead:   mtrprPaletteEntry{color: [3]float32{0.10, 0.12, 0.16}, rough: 0.24, metal: 0.90},
			brass:     mtrprPaletteEntry{color: [3]float32{0.76, 0.78, 0.84}, rough: 0.20, metal: 0.96},
			rubber:    mtrprPaletteEntry{color: [3]float32{0.07, 0.08, 0.10}, rough: 0.72, metal: 0.14},
			hazard:    mtrprPaletteEntry{color: [3]float32{0.86, 0.38, 0.08}, rough: 0.36, metal: 0.45},
			emissive:  mtrprPaletteEntry{color: armedGlow, rough: 0.16, metal: 0.08, emissive: [3]float32{armedGlow[0] * 2.2, armedGlow[1] * 2.2, armedGlow[2] * 2.2}},
		}
	default: // naval-steel
		return mtrprPalette{
			frame:     mtrprPaletteEntry{color: [3]float32{0.28, 0.31, 0.33}, rough: 0.56, metal: 0.76},
			secondary: mtrprPaletteEntry{color: [3]float32{0.18, 0.20, 0.22}, rough: 0.62, metal: 0.80},
			torpBody:  mtrprPaletteEntry{color: [3]float32{0.34, 0.37, 0.39}, rough: 0.42, metal: 0.84},
			warhead:   mtrprPaletteEntry{color: [3]float32{0.68, 0.14, 0.10}, rough: 0.40, metal: 0.34},
			brass:     mtrprPaletteEntry{color: [3]float32{0.80, 0.62, 0.24}, rough: 0.26, metal: 0.94},
			rubber:    mtrprPaletteEntry{color: [3]float32{0.07, 0.07, 0.075}, rough: 0.86, metal: 0.03},
			hazard:    mtrprPaletteEntry{color: [3]float32{0.78, 0.56, 0.08}, rough: 0.48, metal: 0.22},
			emissive:  mtrprPaletteEntry{color: [3]float32{0.92, 0.80, 0.44}, rough: 0.30, metal: 0.10, emissive: [3]float32{0.42, 0.34, 0.16}},
		}
	}
}

func mtrprBuild(opts mtrprOptions) (*scenemodel.Built, mtrprReport, error) {
	cfg, err := mtrprNormalizeOptions(opts)
	if err != nil {
		return nil, mtrprReport{}, err
	}

	mats := &mtrprMaterials{
		frame:     &mtrprSubmesh{},
		secondary: &mtrprSubmesh{},
		torpBody:  &mtrprSubmesh{},
		warhead:   &mtrprSubmesh{},
		brass:     &mtrprSubmesh{},
		rubber:    &mtrprSubmesh{},
		hazard:    &mtrprSubmesh{},
		emissive:  &mtrprSubmesh{},
	}
	rng := mtrprNewRNG(cfg.seed)

	switch cfg.style {
	case "wwii":
		mtrprBuildWWII(cfg, rng, mats)
	case "modern":
		mtrprBuildModern(cfg, rng, mats)
	case "scifi":
		mtrprBuildSciFi(cfg, rng, mats)
	}

	allSubs := []*mtrprSubmesh{
		mats.frame, mats.secondary, mats.torpBody, mats.warhead,
		mats.brass, mats.rubber, mats.hazard, mats.emissive,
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

	pal := mtrprGetPalette(cfg.material, cfg.loading)
	type mtrprMatSpec struct {
		name  string
		mesh  *mtrprSubmesh
		entry mtrprPaletteEntry
	}

	specs := []mtrprMatSpec{
		{name: "torpedorack_frame", mesh: mats.frame, entry: pal.frame},
		{name: "torpedorack_secondary", mesh: mats.secondary, entry: pal.secondary},
		{name: "torpedorack_torpedo_body", mesh: mats.torpBody, entry: pal.torpBody},
		{name: "torpedorack_warhead", mesh: mats.warhead, entry: pal.warhead},
		{name: "torpedorack_brass", mesh: mats.brass, entry: pal.brass},
		{name: "torpedorack_rubber", mesh: mats.rubber, entry: pal.rubber},
		{name: "torpedorack_hazard", mesh: mats.hazard, entry: pal.hazard},
		{name: "torpedorack_emissive", mesh: mats.emissive, entry: pal.emissive},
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
				X: s.entry.color[0],
				Y: s.entry.color[1],
				Z: s.entry.color[2],
				W: 1.0,
			},
			Roughness: s.entry.rough,
			Metallic:  s.entry.metal,
			Emissive: math3d.Vec3{
				X: s.entry.emissive[0],
				Y: s.entry.emissive[1],
				Z: s.entry.emissive[2],
			},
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
	node := scene3d.NewNode("torpedorack")
	if err := root.AddChild(node); err != nil {
		return nil, mtrprReport{}, fmt.Errorf("gen mesh torpedorack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"torpedorack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "torpedorack",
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

	rep := mtrprReport{
		Style:     cfg.style,
		Material:  cfg.material,
		Tiers:     cfg.tiers,
		Slots:     cfg.slots,
		Capacity:  cfg.capacity,
		Torpedoes: cfg.torpedoes,
		Loading:   cfg.loading,
		Hoist:     cfg.hoist,
		Clamps:    cfg.clamps,
		Width:     mtrprCleanZero(cfg.width),
		Length:    mtrprCleanZero(cfg.length),
		Height:    mtrprCleanZero(cfg.height),
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrprCleanVec3(bMin),
		BoundsMax: mtrprCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrprWriteGLB(outPath string, opts mtrprOptions) (mtrprReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrprReport{}, errors.New("gen mesh torpedorack: output path is required")
	}

	built, rep, err := mtrprBuild(opts)
	if err != nil {
		return mtrprReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrprReport{}, fmt.Errorf("gen mesh torpedorack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrprReport{}, fmt.Errorf("gen mesh torpedorack: mkdir: %w", err)
	}
	if err := mtrprWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrprReport{}, fmt.Errorf("gen mesh torpedorack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Layout & Slot Occupancy Helpers
// -----------------------------------------------------------------------------

type mtrprLayout struct {
	halfW      float64
	halfL      float64
	deckH      float64
	gantryH    float64
	slotXs     []float64
	tierYs     []float64
	torpRadius float64
	torpLength float64
	cradleZs   []float64
}

func mtrprComputeLayout(cfg mtrprNormalizedOpts) mtrprLayout {
	halfW := cfg.width * 0.5
	halfL := cfg.length * 0.5
	deckH := 0.08
	if cfg.style == "scifi" {
		deckH = 0.11
	} else if cfg.style == "modern" {
		deckH = 0.10
	}

	usableW := cfg.width - 0.44
	if usableW < 0.6 {
		usableW = cfg.width * 0.8
	}
	slotXs := make([]float64, cfg.slots)
	if cfg.slots == 1 {
		slotXs[0] = 0
	} else {
		pitch := usableW / float64(cfg.slots)
		startX := -0.5 * pitch * float64(cfg.slots-1)
		for i := 0; i < cfg.slots; i++ {
			slotXs[i] = startX + float64(i)*pitch
		}
	}

	hoistMargin := 0.0
	if cfg.hoist {
		hoistMargin = 0.58
		if cfg.style == "scifi" {
			hoistMargin = 0.64
		}
	}
	rackTopY := cfg.height - hoistMargin
	if rackTopY < deckH+0.7 {
		rackTopY = deckH + 0.7
	}
	tierYs := make([]float64, cfg.tiers)
	bottomCenterY := deckH + 0.40
	if cfg.tiers == 1 {
		tierYs[0] = bottomCenterY
	} else {
		topCenterY := rackTopY - 0.34
		if topCenterY <= bottomCenterY+0.45 {
			topCenterY = bottomCenterY + 0.55*float64(cfg.tiers-1)
		}
		step := (topCenterY - bottomCenterY) / float64(cfg.tiers-1)
		for t := 0; t < cfg.tiers; t++ {
			tierYs[t] = bottomCenterY + float64(t)*step
		}
	}

	// Derive torpedo radius so adjacent tiers and slots keep clearance.
	maxR := 0.265 // 533mm heavyweight torpedo radius
	if cfg.style == "scifi" {
		maxR = 0.28
	}
	if cfg.slots > 1 {
		gapX := (slotXs[1] - slotXs[0]) * 0.38
		if gapX < maxR {
			maxR = gapX
		}
	}
	if cfg.tiers > 1 {
		gapY := (tierYs[1] - tierYs[0]) * 0.36
		if gapY < maxR {
			maxR = gapY
		}
	}
	if maxR < 0.14 {
		maxR = 0.14
	}

	torpLen := cfg.length * 0.90
	if torpLen < 1.8 {
		torpLen = 1.8
	}

	cradleZs := []float64{-cfg.length * 0.28, 0, cfg.length * 0.28}
	if cfg.length < 3.4 {
		cradleZs = []float64{-cfg.length * 0.26, cfg.length * 0.26}
	}

	return mtrprLayout{
		halfW:      halfW,
		halfL:      halfL,
		deckH:      deckH,
		gantryH:    cfg.height,
		slotXs:     slotXs,
		tierYs:     tierYs,
		torpRadius: maxR,
		torpLength: torpLen,
		cradleZs:   cradleZs,
	}
}

// mtrprAssignSlots deterministically picks which (tier, slot) cells hold a torpedo.
// Lower tiers fill first for realistic submarine center-of-gravity stowage.
func mtrprAssignSlots(cfg mtrprNormalizedOpts, rng *mtrprRNG) (occupied [][]bool, activeTier, activeSlot int) {
	occupied = make([][]bool, cfg.tiers)
	for t := 0; t < cfg.tiers; t++ {
		occupied[t] = make([]bool, cfg.slots)
	}
	activeTier, activeSlot = -1, -1
	if cfg.torpedoes <= 0 {
		return occupied, activeTier, activeSlot
	}

	remaining := cfg.torpedoes
	for t := 0; t < cfg.tiers && remaining > 0; t++ {
		order := make([]int, cfg.slots)
		for s := 0; s < cfg.slots; s++ {
			order[s] = s
		}
		// Subtle deterministic shuffle within a partially filled tier.
		if remaining < cfg.slots && cfg.slots > 1 {
			for i := cfg.slots - 1; i > 0; i-- {
				j := int(rng.nextU64() % uint64(i+1))
				order[i], order[j] = order[j], order[i]
			}
		}
		for _, s := range order {
			if remaining == 0 {
				break
			}
			occupied[t][s] = true
			if activeTier == -1 {
				activeTier, activeSlot = t, s
			}
			remaining--
		}
	}
	// For loading state, prefer the topmost occupied slot so the hoist has clear access.
	if cfg.loading == "loading" {
		for t := cfg.tiers - 1; t >= 0; t-- {
			for s := 0; s < cfg.slots; s++ {
				if occupied[t][s] {
					activeTier, activeSlot = t, s
					return occupied, activeTier, activeSlot
				}
			}
		}
	}
	return occupied, activeTier, activeSlot
}

// -----------------------------------------------------------------------------
// Style 1: WWII Submarine Stacked Torpedo Rack
// -----------------------------------------------------------------------------

func mtrprBuildWWII(cfg mtrprNormalizedOpts, rng *mtrprRNG, m *mtrprMaterials) {
	lay := mtrprComputeLayout(cfg)
	occupied, activeT, activeS := mtrprAssignSlots(cfg, rng)

	// 1. Heavy deck skid baseplate with riveted perimeter angle-iron and tread ribs.
	m.secondary.addBox([3]float64{0, lay.deckH * 0.5, 0}, [3]float64{cfg.width + 0.12, lay.deckH, cfg.length + 0.16})
	for _, sx := range []float64{-1, 1} {
		m.frame.addBox(
			[3]float64{sx * (lay.halfW + 0.04), lay.deckH + 0.025, 0},
			[3]float64{0.08, 0.05, cfg.length + 0.16},
		)
	}
	// Cross deck floor ribs and lashing padeyes.
	ribCount := 7
	for i := 0; i < ribCount; i++ {
		z := -lay.halfL + float64(i)*(cfg.length/float64(ribCount-1))
		m.frame.addBox([3]float64{0, lay.deckH + 0.012, z}, [3]float64{cfg.width, 0.024, 0.055})
		for _, sx := range []float64{-1, 1} {
			m.brass.addTorus(
				[3]float64{sx * (lay.halfW + 0.05), lay.deckH + 0.06, z},
				[3]float64{0, 0, 1}, 0.032, 0.009, 10, 6,
			)
		}
	}

	// 2. Vertical riveted I-beam stanchions at each cradle Z station.
	stanchionTop := lay.tierYs[cfg.tiers-1] + lay.torpRadius + 0.18
	if cfg.hoist {
		stanchionTop = lay.gantryH - 0.14
	}
	stanchionH := stanchionTop - lay.deckH
	for _, cz := range lay.cradleZs {
		for _, sx := range []float64{-1, 1} {
			px := sx * (lay.halfW - 0.06)
			// I-beam web + flanges.
			m.frame.addBox([3]float64{px, lay.deckH + stanchionH*0.5, cz}, [3]float64{0.026, stanchionH, 0.11})
			m.frame.addBox([3]float64{px - 0.035, lay.deckH + stanchionH*0.5, cz}, [3]float64{0.018, stanchionH, 0.12})
			m.frame.addBox([3]float64{px + 0.035, lay.deckH + stanchionH*0.5, cz}, [3]float64{0.018, stanchionH, 0.12})
			// Base gusset plate and bolts.
			m.secondary.addBox([3]float64{px, lay.deckH + 0.04, cz}, [3]float64{0.16, 0.08, 0.22})
			for _, bz := range []float64{-0.07, 0.07} {
				m.brass.addCylinder(
					[3]float64{px + sx*0.05, lay.deckH + 0.08, cz + bz},
					[3]float64{px + sx*0.05, lay.deckH + 0.11, cz + bz},
					0.014, 0.014, 6, true, true,
				)
			}
		}
		// Horizontal tier crossbeams spanning between stanchions.
		for t := 0; t < cfg.tiers; t++ {
			beamY := lay.tierYs[t] - lay.torpRadius - 0.08
			m.frame.addBox([3]float64{0, beamY, cz}, [3]float64{cfg.width - 0.10, 0.08, 0.09})
		}
	}

	// Longitudinal side rails and X-bracing between outer stanchions.
	for _, sx := range []float64{-1, 1} {
		px := sx * (lay.halfW - 0.06)
		for t := 0; t < cfg.tiers; t++ {
			railY := lay.tierYs[t] - lay.torpRadius - 0.08
			m.secondary.addBox([3]float64{px, railY, 0}, [3]float64{0.06, 0.06, cfg.length * 0.64})
		}
		if len(lay.cradleZs) >= 2 {
			zA, zB := lay.cradleZs[0], lay.cradleZs[len(lay.cradleZs)-1]
			yBot := lay.deckH + 0.14
			yTop := lay.tierYs[cfg.tiers-1] + 0.08
			m.secondary.addBeam([3]float64{px, yBot, zA}, [3]float64{px, yTop, zB}, 0.035, 0.025)
			m.secondary.addBeam([3]float64{px, yTop, zA}, [3]float64{px, yBot, zB}, 0.035, 0.025)
		}
	}

	// 3. Side compressed-air charging manifold with copper pipes, valves, and pressure gauges.
	manX := lay.halfW + 0.03
	manZ0, manZ1 := -lay.halfL*0.45, lay.halfL*0.45
	manY := lay.deckH + 0.52
	m.brass.addCylinder([3]float64{manX, manY, manZ0}, [3]float64{manX, manY, manZ1}, 0.022, 0.022, 10, true, true)
	for i := 0; i < 3; i++ {
		gz := manZ0 + float64(i)*(manZ1-manZ0)*0.5
		// Vertical tap & brass handwheel valve.
		m.brass.addCylinder([3]float64{manX, manY, gz}, [3]float64{manX + 0.07, manY, gz}, 0.014, 0.014, 8, true, true)
		m.hazard.addTorus([3]float64{manX + 0.08, manY, gz}, [3]float64{1, 0, 0}, 0.055, 0.011, 12, 6)
		// Pressure gauge dial.
		m.brass.addCylinder([3]float64{manX, manY + 0.02, gz + 0.09}, [3]float64{manX, manY + 0.10, gz + 0.09}, 0.010, 0.010, 8, true, true)
		m.secondary.addCylinder([3]float64{manX - 0.015, manY + 0.14, gz + 0.09}, [3]float64{manX + 0.025, manY + 0.14, gz + 0.09}, 0.048, 0.048, 14, true, true)
		m.emissive.addCylinder([3]float64{manX + 0.024, manY + 0.14, gz + 0.09}, [3]float64{manX + 0.030, manY + 0.14, gz + 0.09}, 0.038, 0.038, 12, true, true)
	}

	// 4. Cradles, hinged strap clamps, and WWII torpedoes.
	var hoistTarget [3]float64
	hasHoistTarget := false
	for t := 0; t < cfg.tiers; t++ {
		for s := 0; s < cfg.slots; s++ {
			cx, cy := lay.slotXs[s], lay.tierYs[t]
			isActive := occupied[t][s] && t == activeT && s == activeS
			clampOpen := isActive && (cfg.loading == "loading" || cfg.loading == "ready")

			for _, cz := range lay.cradleZs {
				mtrprAddWWIICradle(m, cx, cy, cz, lay.torpRadius, cfg.clamps, clampOpen)
			}

			if !occupied[t][s] {
				continue
			}

			torpX, torpY, torpZ := cx, cy, 0.0
			rollDeg := (rng.float01() - 0.5) * 14.0
			if isActive && cfg.loading == "loading" && cfg.hoist {
				// Suspended on the overhead hoist slings above the rack or swung slightly forward.
				torpY = cy + lay.torpRadius*0.95
				if torpY+lay.torpRadius+0.25 > lay.gantryH-0.25 {
					torpY = lay.gantryH - lay.torpRadius - 0.52
				}
				torpZ = 0.35
				hoistTarget = [3]float64{torpX, torpY, torpZ}
				hasHoistTarget = true
			} else if isActive && cfg.loading == "ready" {
				// Extended forward onto the loading skid tray toward the torpedo tube breech.
				torpZ = lay.halfL * 0.42
				mtrprAddLoadingTray(m, cx, cy-lay.torpRadius-0.06, lay.halfL*0.48, lay.torpRadius, cfg.length*0.48, "wwii")
			}

			mtrprAddWWIITorpedo(m, [3]float64{torpX, torpY, torpZ}, lay.torpLength, lay.torpRadius, rollDeg)
		}
	}

	// 5. Overhead I-beam monorail hoist & manual chain-fall trolley.
	if cfg.hoist {
		mtrprAddWWIIHoist(cfg, lay, rng, m, hasHoistTarget, hoistTarget)
	}
}

func mtrprAddWWIICradle(m *mtrprMaterials, cx, cy, cz, r float64, withClamps, open bool) {
	// Steel U-saddle pedestal resting on crossbeam.
	saddleBot := cy - r - 0.04
	m.secondary.addBox([3]float64{cx, saddleBot, cz}, [3]float64{r * 1.45, 0.06, 0.13})

	// Curved U-saddle segments (bottom 140 degrees) + rubber chock pads.
	segs := 10
	startAng := -math.Pi*0.5 - math.Pi*0.38
	endAng := -math.Pi*0.5 + math.Pi*0.38
	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		mid := 0.5 * (a0 + a1)
		arcLen := (r + 0.035) * (a1 - a0)
		// Outer steel cradle arc.
		px := cx + math.Cos(mid)*(r+0.032)
		py := cy + math.Sin(mid)*(r+0.032)
		rad := [3]float64{math.Cos(mid), math.Sin(mid), 0}
		tan := [3]float64{-math.Sin(mid), math.Cos(mid), 0}
		m.frame.addOrientedBox([3]float64{px, py, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{arcLen * 1.06, 0.036, 0.11})
		// Inner dark rubber liner pad.
		lx := cx + math.Cos(mid)*(r+0.008)
		ly := cy + math.Sin(mid)*(r+0.008)
		m.rubber.addOrientedBox([3]float64{lx, ly, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{arcLen * 1.02, 0.018, 0.09})
	}

	if !withClamps {
		return
	}

	// Hinged top retaining strap clamp with brass turnbuckle bolt.
	if !open {
		clampSegs := 10
		cStart := math.Pi * 0.10
		cEnd := math.Pi * 0.90
		for i := 0; i < clampSegs; i++ {
			a0 := cStart + (cEnd-cStart)*float64(i)/float64(clampSegs)
			a1 := cStart + (cEnd-cStart)*float64(i+1)/float64(clampSegs)
			mid := 0.5 * (a0 + a1)
			arcLen := (r + 0.025) * (a1 - a0)
			px := cx + math.Cos(mid)*(r+0.024)
			py := cy + math.Sin(mid)*(r+0.024)
			rad := [3]float64{math.Cos(mid), math.Sin(mid), 0}
			tan := [3]float64{-math.Sin(mid), math.Cos(mid), 0}
			m.hazard.addOrientedBox([3]float64{px, py, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{arcLen * 1.06, 0.022, 0.055})
		}
		// Top turnbuckle screw & brass T-handle.
		m.brass.addCylinder([3]float64{cx, cy + r + 0.02, cz}, [3]float64{cx, cy + r + 0.10, cz}, 0.014, 0.014, 8, true, true)
		m.brass.addCylinder([3]float64{cx - 0.055, cy + r + 0.095, cz}, [3]float64{cx + 0.055, cy + r + 0.095, cz}, 0.010, 0.010, 8, true, true)
	} else {
		// Clamp swung open to the left side hinge.
		hingeX := cx - r - 0.04
		hingeY := cy - 0.02
		m.hazard.addBeam([3]float64{hingeX, hingeY, cz}, [3]float64{hingeX - 0.14, hingeY + r*1.15, cz}, 0.022, 0.052)
		m.brass.addCylinder([3]float64{hingeX, hingeY, cz - 0.05}, [3]float64{hingeX, hingeY, cz + 0.05}, 0.016, 0.016, 8, true, true)
	}
}

func mtrprAddWWIITorpedo(m *mtrprMaterials, center [3]float64, length, r, rollDeg float64) {
	cx, cy, cz := center[0], center[1], center[2]
	halfL := length * 0.5
	segs := 18

	// Z coordinates from tail (-halfL) to nose (+halfL).
	zTailTip := cz - halfL
	zTailConeEnd := cz - halfL*0.64
	zMidStart := zTailConeEnd
	zWarheadStart := cz + halfL*0.56
	zNoseBase := cz + halfL*0.78
	zNoseTip := cz + halfL

	// Main cylindrical air-flask & engine body.
	m.torpBody.addCylinder([3]float64{cx, cy, zMidStart}, [3]float64{cx, cy, zWarheadStart}, r, r, segs, false, false)

	// Brass balancing/reinforcement bands along the body.
	for _, frac := range []float64{-0.35, 0.12, 0.54} {
		bz := cz + halfL*frac
		m.brass.addCylinder([3]float64{cx, cy, bz - 0.03}, [3]float64{cx, cy, bz + 0.03}, r*1.022, r*1.022, segs, true, true)
	}

	// Painted warhead section + multi-ring ogive hemispherical nose.
	m.warhead.addCylinder([3]float64{cx, cy, zWarheadStart}, [3]float64{cx, cy, zNoseBase}, r, r*0.97, segs, false, false)
	noseSteps := 6
	for i := 0; i < noseSteps; i++ {
		t0 := float64(i) / float64(noseSteps)
		t1 := float64(i+1) / float64(noseSteps)
		z0 := zNoseBase + (zNoseTip-zNoseBase)*math.Sin(t0*math.Pi*0.5)
		z1 := zNoseBase + (zNoseTip-zNoseBase)*math.Sin(t1*math.Pi*0.5)
		r0 := r * 0.97 * math.Cos(t0*math.Pi*0.5)
		r1 := r * 0.97 * math.Cos(t1*math.Pi*0.5)
		if r1 < 0.008 {
			r1 = 0.008
		}
		m.warhead.addCylinder([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, r0, r1, segs, false, i == noseSteps-1)
	}
	// Contact pistol / brass nose exploder impeller + whiskers.
	m.brass.addCylinder([3]float64{cx, cy, zNoseTip - 0.01}, [3]float64{cx, cy, zNoseTip + 0.07}, 0.032, 0.018, 10, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dx, dy := math.Cos(ang)*0.075, math.Sin(ang)*0.075
		m.brass.addBeam([3]float64{cx, cy, zNoseTip + 0.055}, [3]float64{cx + dx, cy + dy, zNoseTip + 0.04}, 0.012, 0.006)
	}

	// Tapered afterbody tail cone.
	coneSteps := 4
	for i := 0; i < coneSteps; i++ {
		t0 := float64(i) / float64(coneSteps)
		t1 := float64(i+1) / float64(coneSteps)
		z0 := zMidStart + (zTailTip+0.18-zMidStart)*t0
		z1 := zMidStart + (zTailTip+0.18-zMidStart)*t1
		r0 := r * (1.0 - 0.68*t0*t0)
		r1 := r * (1.0 - 0.68*t1*t1)
		m.torpBody.addCylinder([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, r0, r1, segs, false, i == coneSteps-1)
	}

	// Cruciform tail stabilizer fins + protective tail shroud ring.
	finZ := zTailTip + 0.34
	finLen := 0.42
	finSpan := r * 0.96
	rollRad := rollDeg * math.Pi / 180.0
	for i := 0; i < 4; i++ {
		ang := rollRad + float64(i)*math.Pi*0.5
		ux, uy := math.Cos(ang), math.Sin(ang)
		vx, vy := -uy, ux
		fx := cx + ux*finSpan*0.55
		fy := cy + uy*finSpan*0.55
		m.secondary.addOrientedBox(
			[3]float64{fx, fy, finZ},
			[3]float64{ux, uy, 0},
			[3]float64{vx, vy, 0},
			[3]float64{0, 0, 1},
			[3]float64{finSpan, 0.018, finLen},
		)
	}
	// Outer protective tail ring connecting fin tips.
	m.secondary.addTorus([3]float64{cx, cy, finZ - 0.08}, [3]float64{0, 0, 1}, finSpan*0.98, 0.014, 18, 6)

	// Contra-rotating dual 4-blade brass propellers.
	propZ1 := zTailTip + 0.14
	propZ2 := zTailTip + 0.06
	m.brass.addCylinder([3]float64{cx, cy, propZ2 - 0.03}, [3]float64{cx, cy, zTailTip + 0.22}, 0.042, 0.052, 10, true, true)
	for pIdx, pz := range []float64{propZ1, propZ2} {
		pitchSign := 1.0
		if pIdx == 1 {
			pitchSign = -1.0
		}
		for b := 0; b < 4; b++ {
			ang := rollRad + float64(b)*math.Pi*0.5 + float64(pIdx)*0.35
			ux, uy := math.Cos(ang), math.Sin(ang)
			vx, vy := -uy, ux
			bladeR := r * 0.72
			bx := cx + ux*bladeR*0.55
			by := cy + uy*bladeR*0.55
			// Tilted blade chord for propeller pitch.
			chordDir := mtrprNorm3([3]float64{vx * 0.72, vy * 0.72, pitchSign * 0.69})
			thickDir := mtrprNorm3(mtrprCross3([3]float64{ux, uy, 0}, chordDir))
			m.brass.addOrientedBox(
				[3]float64{bx, by, pz},
				[3]float64{ux, uy, 0},
				chordDir,
				thickDir,
				[3]float64{bladeR * 0.85, 0.055, 0.011},
			)
		}
	}
}

func mtrprAddWWIIHoist(cfg mtrprNormalizedOpts, lay mtrprLayout, rng *mtrprRNG, m *mtrprMaterials, active bool, target [3]float64) {
	railY := lay.gantryH - 0.12
	// Overhead cross-gantry beams at front & rear stanchions.
	for _, cz := range lay.cradleZs {
		m.frame.addBox([3]float64{0, railY + 0.07, cz}, [3]float64{cfg.width + 0.04, 0.09, 0.11})
	}
	// Longitudinal overhead I-beam monorail (centered over target slot if active, else X=0).
	railX := 0.0
	if active {
		railX = target[0]
	}
	m.secondary.addBox([3]float64{railX, railY - 0.02, 0}, [3]float64{0.028, 0.10, cfg.length + 0.55})
	m.frame.addBox([3]float64{railX, railY + 0.03, 0}, [3]float64{0.12, 0.022, cfg.length + 0.55})
	m.frame.addBox([3]float64{railX, railY - 0.07, 0}, [3]float64{0.12, 0.022, cfg.length + 0.55})

	// Twin chain-fall trolleys along the monorail.
	trolleyZs := []float64{-cfg.length * 0.22, cfg.length * 0.22}
	if active {
		trolleyZs = []float64{target[2] - lay.torpLength*0.24, target[2] + lay.torpLength*0.24}
	}
	for _, tz := range trolleyZs {
		// Trolley cheek plates and rollers.
		for _, sx := range []float64{-1, 1} {
			m.hazard.addBox([3]float64{railX + sx*0.075, railY - 0.04, tz}, [3]float64{0.022, 0.18, 0.22})
			m.brass.addCylinder([3]float64{railX + sx*0.05, railY - 0.03, tz - 0.06}, [3]float64{railX + sx*0.085, railY - 0.03, tz - 0.06}, 0.032, 0.032, 10, true, true)
			m.brass.addCylinder([3]float64{railX + sx*0.05, railY - 0.03, tz + 0.06}, [3]float64{railX + sx*0.085, railY - 0.03, tz + 0.06}, 0.032, 0.032, 10, true, true)
		}
		// Winch drum & hand-chain wheel.
		m.secondary.addCylinder([3]float64{railX - 0.08, railY - 0.16, tz}, [3]float64{railX + 0.08, railY - 0.16, tz}, 0.068, 0.068, 14, true, true)
		m.brass.addTorus([3]float64{railX + 0.11, railY - 0.16, tz}, [3]float64{1, 0, 0}, 0.095, 0.014, 14, 6)

		// Vertical hoist chain & lifting sling.
		dropBottomY := railY - 0.44 - rng.float01()*0.06
		if active {
			dropBottomY = target[1] + lay.torpRadius + 0.05
		}
		m.secondary.addCylinder([3]float64{railX, railY - 0.22, tz}, [3]float64{railX, dropBottomY, tz}, 0.012, 0.012, 8, true, true)
		// Forged hook / shackle.
		m.brass.addTorus([3]float64{railX, dropBottomY - 0.02, tz}, [3]float64{0, 0, 1}, 0.035, 0.010, 10, 6)

		if active {
			// Lifting band wrapped around the suspended torpedo.
			m.hazard.addTorus([3]float64{target[0], target[1], tz}, [3]float64{0, 0, 1}, lay.torpRadius+0.018, 0.016, 18, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Modern Vertical/Horizontal Naval Torpedo Cradle
// -----------------------------------------------------------------------------

func mtrprBuildModern(cfg mtrprNormalizedOpts, rng *mtrprRNG, m *mtrprMaterials) {
	lay := mtrprComputeLayout(cfg)
	occupied, activeT, activeS := mtrprAssignSlots(cfg, rng)

	// 1. Shock-isolated naval deck frame with rubber vibration mounts and hazard bumper rails.
	m.secondary.addBox([3]float64{0, lay.deckH * 0.65, 0}, [3]float64{cfg.width, lay.deckH * 0.70, cfg.length})
	for _, cz := range lay.cradleZs {
		for _, sx := range []float64{-1, 1} {
			mx := sx * (lay.halfW - 0.12)
			// Elastomer shock mount pad + steel foot.
			m.rubber.addCylinder([3]float64{mx, 0, cz}, [3]float64{mx, lay.deckH * 0.35, cz}, 0.085, 0.095, 12, true, true)
			m.brass.addCylinder([3]float64{mx, lay.deckH * 0.35, cz}, [3]float64{mx, lay.deckH + 0.02, cz}, 0.045, 0.045, 10, true, true)
		}
	}
	// Yellow/amber safety bumper bars along left & right base edges.
	for _, sx := range []float64{-1, 1} {
		m.hazard.addBox([3]float64{sx * (lay.halfW + 0.03), lay.deckH * 0.85, 0}, [3]float64{0.055, 0.075, cfg.length + 0.04})
	}

	// 2. Modular box-section vertical columns with gussets and hydraulic dampers.
	colTop := lay.tierYs[cfg.tiers-1] + lay.torpRadius + 0.20
	if cfg.hoist {
		colTop = lay.gantryH - 0.12
	}
	colH := colTop - lay.deckH
	for _, cz := range lay.cradleZs {
		for _, sx := range []float64{-1, 1} {
			px := sx * (lay.halfW - 0.08)
			m.frame.addBox([3]float64{px, lay.deckH + colH*0.5, cz}, [3]float64{0.10, colH, 0.11})
			// Diagonal hydraulic damper strut at base.
			m.secondary.addBeam(
				[3]float64{px - sx*0.04, lay.deckH + 0.32, cz},
				[3]float64{px - sx*0.24, lay.deckH + 0.02, cz},
				0.045, 0.045,
			)
			m.brass.addCylinder(
				[3]float64{px - sx*0.14, lay.deckH + 0.17, cz},
				[3]float64{px - sx*0.24, lay.deckH + 0.02, cz},
				0.018, 0.018, 8, true, true,
			)
		}
		// Horizontal modular cross-girders per tier.
		for t := 0; t < cfg.tiers; t++ {
			girderY := lay.tierYs[t] - lay.torpRadius - 0.09
			m.frame.addBox([3]float64{0, girderY, cz}, [3]float64{cfg.width - 0.14, 0.085, 0.10})
		}
	}

	// Side longitudinal tie beams and hydraulic control console box on the forward-right post.
	for _, sx := range []float64{-1, 1} {
		px := sx * (lay.halfW - 0.08)
		m.secondary.addBox([3]float64{px, lay.deckH + colH*0.48, 0}, [3]float64{0.07, 0.075, cfg.length * 0.62})
	}
	conX := lay.halfW + 0.04
	conY := lay.deckH + 1.05
	if conY > colTop-0.25 {
		conY = colTop - 0.25
	}
	conZ := lay.cradleZs[len(lay.cradleZs)-1]
	m.secondary.addBox([3]float64{conX, conY, conZ}, [3]float64{0.14, 0.34, 0.26})
	m.emissive.addBox([3]float64{conX + 0.072, conY + 0.06, conZ}, [3]float64{0.01, 0.12, 0.18})
	m.hazard.addBox([3]float64{conX + 0.072, conY - 0.08, conZ - 0.06}, [3]float64{0.018, 0.045, 0.045})
	m.brass.addCylinder([3]float64{conX + 0.07, conY - 0.08, conZ + 0.05}, [3]float64{conX + 0.12, conY - 0.08, conZ + 0.05}, 0.018, 0.018, 10, true, true)

	// 3. Articulated hydraulic cradles, quick-release jaws, and modern Mk 48 style torpedoes.
	var hoistTarget [3]float64
	hasHoistTarget := false
	for t := 0; t < cfg.tiers; t++ {
		for s := 0; s < cfg.slots; s++ {
			cx, cy := lay.slotXs[s], lay.tierYs[t]
			isActive := occupied[t][s] && t == activeT && s == activeS
			clampOpen := isActive && (cfg.loading == "loading" || cfg.loading == "ready")

			// Longitudinal roller-guide rails under each slot.
			for _, rx := range []float64{-lay.torpRadius * 0.52, lay.torpRadius * 0.52} {
				m.secondary.addBox([3]float64{cx + rx, cy - lay.torpRadius - 0.055, 0}, [3]float64{0.04, 0.04, cfg.length * 0.62})
			}
			for _, cz := range lay.cradleZs {
				mtrprAddModernCradle(m, cx, cy, cz, lay.torpRadius, cfg.clamps, clampOpen)
			}

			if !occupied[t][s] {
				continue
			}

			torpX, torpY, torpZ := cx, cy, 0.0
			rollDeg := (rng.float01() - 0.5) * 6.0
			if isActive && cfg.loading == "loading" && cfg.hoist {
				torpY = cy + lay.torpRadius*0.92
				if torpY+lay.torpRadius+0.28 > lay.gantryH-0.24 {
					torpY = lay.gantryH - lay.torpRadius - 0.54
				}
				torpZ = 0.30
				hoistTarget = [3]float64{torpX, torpY, torpZ}
				hasHoistTarget = true
			} else if isActive && cfg.loading == "ready" {
				torpZ = lay.halfL * 0.44
				mtrprAddLoadingTray(m, cx, cy-lay.torpRadius-0.06, lay.halfL*0.48, lay.torpRadius, cfg.length*0.50, "modern")
			}

			mtrprAddModernTorpedo(m, [3]float64{torpX, torpY, torpZ}, lay.torpLength, lay.torpRadius, rollDeg)
		}
	}

	// 4. Overhead dual-rail bridge crane gantry with electric motorized hoist & spreader bar.
	if cfg.hoist {
		mtrprAddModernHoist(cfg, lay, rng, m, hasHoistTarget, hoistTarget)
	}
}

func mtrprAddModernCradle(m *mtrprMaterials, cx, cy, cz, r float64, withClamps, open bool) {
	// Dual angled V-block support arms with neoprene roller pads.
	for _, sx := range []float64{-1, 1} {
		ang := -math.Pi*0.5 + sx*0.58
		px := cx + math.Cos(ang)*(r+0.032)
		py := cy + math.Sin(ang)*(r+0.032)
		rad := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		tan := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		m.frame.addOrientedBox([3]float64{px, py, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{r * 0.72, 0.042, 0.12})
		lx := cx + math.Cos(ang)*(r+0.008)
		ly := cy + math.Sin(ang)*(r+0.008)
		m.rubber.addOrientedBox([3]float64{lx, ly, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{r * 0.66, 0.020, 0.10})
		// Vertical hydraulic actuator piston under V-block.
		m.brass.addCylinder([3]float64{cx + sx*r*0.55, cy - r - 0.09, cz}, [3]float64{px, py - 0.02, cz}, 0.018, 0.018, 8, true, true)
	}

	if !withClamps {
		return
	}

	// Twin hydraulic articulated clamp jaws on left and right sides.
	for _, sx := range []float64{-1, 1} {
		if !open {
			// Closed around upper shoulders of the torpedo.
			ang0 := math.Pi*0.5 - sx*0.42
			ang1 := math.Pi*0.5 - sx*0.95
			p0 := [3]float64{cx + math.Cos(ang1)*(r+0.045), cy + math.Sin(ang1)*(r+0.045), cz}
			p1 := [3]float64{cx + math.Cos(ang0)*(r+0.035), cy + math.Sin(ang0)*(r+0.035), cz}
			m.hazard.addBeam(p0, p1, 0.036, 0.056)
			m.rubber.addBox([3]float64{cx + math.Cos(ang0)*(r+0.01), cy + math.Sin(ang0)*(r+0.01), cz}, [3]float64{0.05, 0.024, 0.07})
		} else {
			// Retracted outward for loading clearance.
			p0 := [3]float64{cx + sx*(r+0.05), cy - 0.04, cz}
			p1 := [3]float64{cx + sx*(r+0.16), cy + r*0.65, cz}
			m.hazard.addBeam(p0, p1, 0.034, 0.052)
		}
	}
}

func mtrprAddModernTorpedo(m *mtrprMaterials, center [3]float64, length, r, rollDeg float64) {
	cx, cy, cz := center[0], center[1], center[2]
	halfL := length * 0.5
	segs := 20

	zTail := cz - halfL
	zShroudStart := cz - halfL + 0.38
	zConeStart := cz - halfL*0.58
	zNoseCurve := cz + halfL*0.80
	zNoseFace := cz + halfL

	// Main acoustic-damped cylindrical body.
	m.torpBody.addCylinder([3]float64{cx, cy, zConeStart}, [3]float64{cx, cy, zNoseCurve}, r, r, segs, false, false)

	// Warshot yellow & red identification bands.
	m.hazard.addCylinder([3]float64{cx, cy, cz + halfL*0.52}, [3]float64{cx, cy, cz + halfL*0.60}, r*1.008, r*1.008, segs, false, false)
	m.brass.addCylinder([3]float64{cx, cy, cz - halfL*0.18}, [3]float64{cx, cy, cz - halfL*0.14}, r*1.012, r*1.012, segs, false, false)

	// Blunt sonar transducer nose dome with metallic acoustic array ring.
	m.warhead.addCylinder([3]float64{cx, cy, zNoseCurve}, [3]float64{cx, cy, zNoseFace - 0.08}, r, r*0.84, segs, false, false)
	m.warhead.addCylinder([3]float64{cx, cy, zNoseFace - 0.08}, [3]float64{cx, cy, zNoseFace}, r*0.84, r*0.62, segs, false, true)
	m.brass.addTorus([3]float64{cx, cy, zNoseFace - 0.01}, [3]float64{0, 0, 1}, r*0.58, 0.014, 18, 6)

	// Tapered aft section leading to pump-jet propulsor.
	m.torpBody.addCylinder([3]float64{cx, cy, zShroudStart}, [3]float64{cx, cy, zConeStart}, r*0.52, r, segs, false, false)
	m.secondary.addCylinder([3]float64{cx, cy, zTail + 0.05}, [3]float64{cx, cy, zShroudStart}, r*0.36, r*0.52, segs, true, false)

	// Pump-jet propulsor ring shroud (thick hollow duct built from segmented ring).
	shroudZ := zTail + 0.22
	shroudLen := 0.34
	shroudR := r * 0.88
	shroudSegs := 18
	for i := 0; i < shroudSegs; i++ {
		a0 := float64(i) * (2 * math.Pi / float64(shroudSegs))
		a1 := float64(i+1) * (2 * math.Pi / float64(shroudSegs))
		mid := 0.5 * (a0 + a1)
		arcW := shroudR * (a1 - a0) * 1.06
		rad := [3]float64{math.Cos(mid), math.Sin(mid), 0}
		tan := [3]float64{-math.Sin(mid), math.Cos(mid), 0}
		px := cx + rad[0]*shroudR
		py := cy + rad[1]*shroudR
		m.secondary.addOrientedBox([3]float64{px, py, shroudZ}, tan, rad, [3]float64{0, 0, 1}, [3]float64{arcW, 0.026, shroudLen})
	}

	// Internal pump-jet stator/rotor vanes + 4 cruciform control fins.
	rollRad := rollDeg * math.Pi / 180.0
	for i := 0; i < 6; i++ {
		ang := rollRad + float64(i)*(2*math.Pi/6.0)
		ux, uy := math.Cos(ang), math.Sin(ang)
		vx, vy := -uy, ux
		vSpan := shroudR - r*0.38
		vr := r*0.38 + vSpan*0.5
		m.brass.addOrientedBox(
			[3]float64{cx + ux*vr, cy + uy*vr, shroudZ - 0.04},
			[3]float64{ux, uy, 0},
			[3]float64{vx, vy, 0},
			[3]float64{0, 0, 1},
			[3]float64{vSpan, 0.012, 0.14},
		)
	}
	for i := 0; i < 4; i++ {
		ang := rollRad + float64(i)*math.Pi*0.5 + math.Pi*0.25
		ux, uy := math.Cos(ang), math.Sin(ang)
		vx, vy := -uy, ux
		finSpan := r * 0.42
		fr := shroudR + finSpan*0.25
		m.frame.addOrientedBox(
			[3]float64{cx + ux*fr, cy + uy*fr, shroudZ + 0.06},
			[3]float64{ux, uy, 0},
			[3]float64{vx, vy, 0},
			[3]float64{0, 0, 1},
			[3]float64{finSpan, 0.018, 0.24},
		)
	}
}

func mtrprAddModernHoist(cfg mtrprNormalizedOpts, lay mtrprLayout, rng *mtrprRNG, m *mtrprMaterials, active bool, target [3]float64) {
	railY := lay.gantryH - 0.10
	// Twin overhead bridge rails running along Z at left & right edges.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (lay.halfW - 0.08)
		m.frame.addBox([3]float64{rx, railY, 0}, [3]float64{0.10, 0.12, cfg.length + 0.45})
	}
	// Transverse crane bridge girder spanning X, positioned over active torpedo or center.
	bridgeZ := 0.0
	if active {
		bridgeZ = target[2]
	}
	m.hazard.addBox([3]float64{0, railY - 0.02, bridgeZ}, [3]float64{cfg.width - 0.04, 0.11, 0.16})

	// Electric motorized winch carriage on bridge girder.
	trolleyX := 0.0
	if active {
		trolleyX = target[0]
	}
	m.secondary.addBox([3]float64{trolleyX, railY - 0.14, bridgeZ}, [3]float64{0.34, 0.18, 0.30})
	m.brass.addCylinder([3]float64{trolleyX - 0.18, railY - 0.14, bridgeZ}, [3]float64{trolleyX + 0.18, railY - 0.14, bridgeZ}, 0.065, 0.065, 12, true, true)
	m.emissive.addBox([3]float64{trolleyX, railY - 0.14, bridgeZ + 0.155}, [3]float64{0.16, 0.03, 0.012})

	// Spreader bar suspended below the winch with twin lifting cables and straps.
	spreaderY := railY - 0.36 - rng.float01()*0.04
	if active {
		spreaderY = target[1] + lay.torpRadius + 0.14
	}
	spreaderLen := lay.torpLength * 0.46
	m.hazard.addBox([3]float64{trolleyX, spreaderY, bridgeZ}, [3]float64{0.08, 0.07, spreaderLen})
	for _, dz := range []float64{-spreaderLen * 0.38, spreaderLen * 0.38} {
		m.brass.addCylinder([3]float64{trolleyX, railY - 0.22, bridgeZ + dz*0.25}, [3]float64{trolleyX, spreaderY + 0.03, bridgeZ + dz}, 0.010, 0.010, 8, true, true)
		if active {
			// Twin nylon/steel lifting bands cradling the suspended torpedo.
			m.rubber.addTorus([3]float64{target[0], target[1], bridgeZ + dz}, [3]float64{0, 0, 1}, lay.torpRadius+0.016, 0.018, 18, 6)
			m.brass.addCylinder([3]float64{trolleyX, spreaderY - 0.03, bridgeZ + dz}, [3]float64{target[0], target[1] + lay.torpRadius + 0.02, bridgeZ + dz}, 0.012, 0.012, 8, true, true)
		} else {
			m.brass.addTorus([3]float64{trolleyX, spreaderY - 0.06, bridgeZ + dz}, [3]float64{0, 0, 1}, 0.032, 0.009, 10, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Photon Torpedo Magazine Bay
// -----------------------------------------------------------------------------

func mtrprBuildSciFi(cfg mtrprNormalizedOpts, rng *mtrprRNG, m *mtrprMaterials) {
	lay := mtrprComputeLayout(cfg)
	occupied, activeT, activeS := mtrprAssignSlots(cfg, rng)

	// 1. Chamfered armored deck plinth with illuminated autoloader guide tracks.
	m.secondary.addBox([3]float64{0, lay.deckH * 0.45, 0}, [3]float64{cfg.width + 0.18, lay.deckH * 0.9, cfg.length + 0.22})
	m.frame.addBox([3]float64{0, lay.deckH * 0.95, 0}, [3]float64{cfg.width, lay.deckH * 0.25, cfg.length})
	for _, sx := range []float64{-1, 1} {
		m.emissive.addBox([3]float64{sx * (lay.halfW + 0.03), lay.deckH + 0.01, 0}, [3]float64{0.024, 0.016, cfg.length * 0.94})
	}

	// 2. Angled trapezoidal armored bulkhead ribs and energy-conduit spine channels.
	ribTop := lay.tierYs[cfg.tiers-1] + lay.torpRadius + 0.24
	if cfg.hoist {
		ribTop = lay.gantryH - 0.10
	}
	for _, cz := range lay.cradleZs {
		for _, sx := range []float64{-1, 1} {
			bx := sx * (lay.halfW - 0.04)
			// Lower canted armor leg + upper vertical rib.
			midY := lay.deckH + (ribTop-lay.deckH)*0.55
			m.frame.addBeam([3]float64{bx + sx*0.08, lay.deckH, cz}, [3]float64{bx, midY, cz}, 0.12, 0.16)
			m.frame.addBeam([3]float64{bx, midY, cz}, [3]float64{bx - sx*0.04, ribTop, cz}, 0.11, 0.15)
			// Glowing power conduit strip recessed along outer rib.
			m.emissive.addBeam([3]float64{bx + sx*0.09, lay.deckH + 0.08, cz}, [3]float64{bx + sx*0.02, midY, cz}, 0.022, 0.035)
		}
		// Tier armored cross-spines.
		for t := 0; t < cfg.tiers; t++ {
			spineY := lay.tierYs[t] - lay.torpRadius - 0.10
			m.secondary.addBox([3]float64{0, spineY, cz}, [3]float64{cfg.width - 0.12, 0.09, 0.14})
			m.emissive.addBox([3]float64{0, spineY, cz + 0.072}, [3]float64{cfg.width - 0.26, 0.018, 0.010})
		}
	}

	// Magazine telemetry pylon on the forward-right flank.
	pylonX := lay.halfW + 0.16
	pylonZ := lay.halfL * 0.34
	pylonH := 1.28
	m.secondary.addBox([3]float64{pylonX, lay.deckH + pylonH*0.5, pylonZ}, [3]float64{0.16, pylonH, 0.28})
	m.frame.addOrientedBox(
		[3]float64{pylonX, lay.deckH + pylonH + 0.04, pylonZ},
		[3]float64{0.82, 0.57, 0}, [3]float64{-0.57, 0.82, 0}, [3]float64{0, 0, 1},
		[3]float64{0.24, 0.06, 0.34},
	)
	m.emissive.addOrientedBox(
		[3]float64{pylonX + 0.02, lay.deckH + pylonH + 0.075, pylonZ},
		[3]float64{0.82, 0.57, 0}, [3]float64{-0.57, 0.82, 0}, [3]float64{0, 0, 1},
		[3]float64{0.18, 0.012, 0.28},
	)

	// 3. Magnetic containment cradles & photon torpedoes.
	var hoistTarget [3]float64
	hasHoistTarget := false
	for t := 0; t < cfg.tiers; t++ {
		for s := 0; s < cfg.slots; s++ {
			cx, cy := lay.slotXs[s], lay.tierYs[t]
			isActive := occupied[t][s] && t == activeT && s == activeS
			clampOpen := isActive && (cfg.loading == "loading" || cfg.loading == "ready")

			for _, cz := range lay.cradleZs {
				mtrprAddSciFiCradle(m, cx, cy, cz, lay.torpRadius, cfg.clamps, clampOpen)
			}

			if !occupied[t][s] {
				continue
			}

			torpX, torpY, torpZ := cx, cy, 0.0
			if isActive && cfg.loading == "loading" && cfg.hoist {
				torpY = cy + lay.torpRadius*0.95
				if torpY+lay.torpRadius+0.28 > lay.gantryH-0.22 {
					torpY = lay.gantryH - lay.torpRadius - 0.52
				}
				torpZ = 0.28
				hoistTarget = [3]float64{torpX, torpY, torpZ}
				hasHoistTarget = true
			} else if isActive && cfg.loading == "ready" {
				torpZ = lay.halfL * 0.45
				mtrprAddLoadingTray(m, cx, cy-lay.torpRadius-0.06, lay.halfL*0.48, lay.torpRadius, cfg.length*0.50, "scifi")
			}

			mtrprAddSciFiTorpedo(m, [3]float64{torpX, torpY, torpZ}, lay.torpLength, lay.torpRadius, rng)
		}
	}

	// 4. Overhead magnetic-rail gantry with robotic grav-hoist manipulator claws.
	if cfg.hoist {
		mtrprAddSciFiHoist(cfg, lay, m, hasHoistTarget, hoistTarget)
	}
}

func mtrprAddSciFiCradle(m *mtrprMaterials, cx, cy, cz, r float64, withClamps, open bool) {
	// Hexagonal lower magnetic containment cradle bed.
	for _, sx := range []float64{-1, 1} {
		ang := -math.Pi*0.5 + sx*0.62
		px := cx + math.Cos(ang)*(r+0.04)
		py := cy + math.Sin(ang)*(r+0.04)
		rad := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		tan := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		m.frame.addOrientedBox([3]float64{px, py, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{r * 0.78, 0.046, 0.14})
		// Glowing containment emitter pad on inner face.
		ex := cx + math.Cos(ang)*(r+0.012)
		ey := cy + math.Sin(ang)*(r+0.012)
		m.emissive.addOrientedBox([3]float64{ex, ey, cz}, tan, rad, [3]float64{0, 0, 1}, [3]float64{r * 0.56, 0.016, 0.08})
	}

	if !withClamps {
		return
	}

	// Retractable titanium containment jaws with glowing field tips.
	for _, sx := range []float64{-1, 1} {
		if !open {
			p0 := [3]float64{cx + sx*(r+0.06), cy, cz}
			p1 := [3]float64{cx + sx*(r*0.58), cy + r*0.98, cz}
			m.brass.addBeam(p0, p1, 0.038, 0.065)
			m.emissive.addBox([3]float64{p1[0], p1[1] - 0.015, cz}, [3]float64{0.045, 0.02, 0.075})
		} else {
			p0 := [3]float64{cx + sx*(r+0.06), cy - 0.02, cz}
			p1 := [3]float64{cx + sx*(r+0.19), cy + r*0.72, cz}
			m.brass.addBeam(p0, p1, 0.036, 0.060)
		}
	}
}

func mtrprAddSciFiTorpedo(m *mtrprMaterials, center [3]float64, length, r float64, rng *mtrprRNG) {
	cx, cy, cz := center[0], center[1], center[2]
	halfL := length * 0.5
	// Faceted octagonal armored photon torpedo casing.
	segs := 8

	zTail := cz - halfL
	zMidStart := cz - halfL*0.64
	zMidEnd := cz + halfL*0.60
	zNoseTip := cz + halfL

	// Armored faceted hull.
	m.torpBody.addCylinder([3]float64{cx, cy, zMidStart}, [3]float64{cx, cy, zMidEnd}, r, r, segs, false, false)

	// Glowing recessed plasma core segments along flanks.
	for _, sx := range []float64{-1, 1} {
		m.emissive.addBox([3]float64{cx + sx*(r*0.92), cy, cz + halfL*0.04}, [3]float64{0.03, r * 0.42, length * 0.44})
		// Protective containment grille ribs over the plasma core.
		for i := -2; i <= 2; i++ {
			rz := cz + halfL*0.04 + float64(i)*length*0.09
			m.brass.addBox([3]float64{cx + sx*(r*0.95), cy, rz}, [3]float64{0.036, r * 0.50, 0.045})
		}
	}

	// Forward tapered armored warhead shroud + glowing deflector/sensor emitter nose.
	m.warhead.addCylinder([3]float64{cx, cy, zMidEnd}, [3]float64{cx, cy, zNoseTip - 0.18}, r, r*0.62, segs, false, false)
	m.brass.addCylinder([3]float64{cx, cy, zNoseTip - 0.18}, [3]float64{cx, cy, zNoseTip - 0.06}, r*0.62, r*0.44, segs, false, false)
	m.emissive.addCylinder([3]float64{cx, cy, zNoseTip - 0.06}, [3]float64{cx, cy, zNoseTip}, r*0.38, r*0.18, 12, false, true)
	// Hazard chevron collar near warhead.
	m.hazard.addCylinder([3]float64{cx, cy, zMidEnd - 0.09}, [3]float64{cx, cy, zMidEnd + 0.03}, r*1.03, r*1.03, segs, true, true)

	// Aft thruster vectoring cowling + glowing plasma micro-thruster nozzles.
	m.warhead.addCylinder([3]float64{cx, cy, zTail + 0.14}, [3]float64{cx, cy, zMidStart}, r*0.66, r, segs, true, false)
	m.emissive.addCylinder([3]float64{cx, cy, zTail + 0.02}, [3]float64{cx, cy, zTail + 0.15}, r*0.44, r*0.52, 12, true, false)

	// Swept angular sci-fi stabilizer fins (4x at 45-degree diagonals).
	finZ := zTail + 0.42
	jitter := (rng.float01() - 0.5) * 0.04
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + jitter
		ux, uy := math.Cos(ang), math.Sin(ang)
		vx, vy := -uy, ux
		finSpan := r * 0.62
		fr := r*0.76 + finSpan*0.35
		m.brass.addOrientedBox(
			[3]float64{cx + ux*fr, cy + uy*fr, finZ},
			[3]float64{ux, uy, 0},
			[3]float64{vx, vy, 0},
			[3]float64{0, 0, 1},
			[3]float64{finSpan, 0.022, 0.54},
		)
		m.emissive.addOrientedBox(
			[3]float64{cx + ux*(fr+finSpan*0.46), cy + uy*(fr+finSpan*0.46), finZ - 0.04},
			[3]float64{ux, uy, 0},
			[3]float64{vx, vy, 0},
			[3]float64{0, 0, 1},
			[3]float64{0.022, 0.026, 0.42},
		)
	}
}

func mtrprAddSciFiHoist(cfg mtrprNormalizedOpts, lay mtrprLayout, m *mtrprMaterials, active bool, target [3]float64) {
	railY := lay.gantryH - 0.10
	// Overhead magnetic-rail arch headers & glowing twin guide rails.
	for _, cz := range lay.cradleZs {
		m.frame.addBox([3]float64{0, railY + 0.04, cz}, [3]float64{cfg.width - 0.04, 0.11, 0.16})
	}
	for _, sx := range []float64{-1, 1} {
		rx := sx * (lay.halfW - 0.16)
		m.secondary.addBox([3]float64{rx, railY - 0.04, 0}, [3]float64{0.09, 0.09, cfg.length + 0.36})
		m.emissive.addBox([3]float64{rx, railY - 0.09, 0}, [3]float64{0.026, 0.016, cfg.length + 0.32})
	}

	// Robotic grav-hoist transfer carriage.
	carrX, carrZ := 0.0, 0.0
	if active {
		carrX, carrZ = target[0], target[2]
	}
	m.frame.addBox([3]float64{0, railY - 0.06, carrZ}, [3]float64{cfg.width - 0.24, 0.08, 0.22})
	m.secondary.addBox([3]float64{carrX, railY - 0.16, carrZ}, [3]float64{0.42, 0.14, lay.torpLength * 0.44})
	m.emissive.addBox([3]float64{carrX, railY - 0.235, carrZ}, [3]float64{0.26, 0.018, lay.torpLength * 0.38})

	// Twin robotic manipulator claw arms gripping suspended torpedo (or retracted when stowed).
	for _, dz := range []float64{-lay.torpLength * 0.18, lay.torpLength * 0.18} {
		if active {
			for _, sx := range []float64{-1, 1} {
				topPt := [3]float64{carrX + sx*0.16, railY - 0.22, carrZ + dz}
				gripPt := [3]float64{target[0] + sx*(lay.torpRadius+0.03), target[1] + lay.torpRadius*0.32, carrZ + dz}
				m.brass.addBeam(topPt, gripPt, 0.036, 0.052)
				m.emissive.addBox([3]float64{gripPt[0] - sx*0.015, gripPt[1], carrZ + dz}, [3]float64{0.022, 0.055, 0.075})
			}
		} else {
			for _, sx := range []float64{-1, 1} {
				topPt := [3]float64{carrX + sx*0.16, railY - 0.22, carrZ + dz}
				parkPt := [3]float64{carrX + sx*0.24, railY - 0.40, carrZ + dz}
				m.brass.addBeam(topPt, parkPt, 0.034, 0.048)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Loading Tray Helper (for -loading ready)
// -----------------------------------------------------------------------------

func mtrprAddLoadingTray(m *mtrprMaterials, cx, trayY, zCenter, r, trayLen float64, style string) {
	// Extended forward loading rails & breach alignment roller tray.
	for _, sx := range []float64{-1, 1} {
		rx := cx + sx*(r*0.72)
		m.frame.addBox([3]float64{rx, trayY, zCenter}, [3]float64{0.055, 0.06, trayLen})
	}
	// Transverse rollers along the loading tray.
	rollerCount := 6
	for i := 0; i < rollerCount; i++ {
		rz := zCenter - trayLen*0.44 + float64(i)*(trayLen*0.88/float64(rollerCount-1))
		m.brass.addCylinder(
			[3]float64{cx - r*0.66, trayY + 0.015, rz},
			[3]float64{cx + r*0.66, trayY + 0.015, rz},
			0.022, 0.022, 10, true, true,
		)
	}
	if style == "scifi" {
		m.emissive.addBox([3]float64{cx, trayY - 0.025, zCenter}, [3]float64{r * 0.40, 0.016, trayLen * 0.92})
	} else {
		// Support struts dropping down to deck at the forward end of the tray.
		frontZ := zCenter + trayLen*0.44
		for _, sx := range []float64{-1, 1} {
			rx := cx + sx*(r*0.72)
			m.secondary.addBeam([3]float64{rx, trayY, frontZ}, [3]float64{rx, 0.04, frontZ}, 0.048, 0.048)
		}
	}
}

// -----------------------------------------------------------------------------
// Submesh Geometry Helpers
// -----------------------------------------------------------------------------

type mtrprSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtrprSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mtrprSub3(b, a)
	ac := mtrprSub3(c, a)
	n := mtrprCross3(ab, ac)
	l := mtrprLen3(n)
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

func (s *mtrprSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mtrprSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mtrprSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mtrprNorm3(right)
	u := mtrprNorm3(up)
	f := mtrprNorm3(fwd)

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

func (s *mtrprSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mtrprSub3(p1, p0)
	length := mtrprLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mtrprOrthoBasis(dir)
	mid := mtrprLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mtrprSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mtrprSub3(p1, p0)
	length := mtrprLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mtrprOrthoBasis(ax)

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

func (s *mtrprSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mtrprNorm3(axis)
	u, v := mtrprOrthoBasis(ax)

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

func mtrprSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtrprLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mtrprCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtrprLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtrprNorm3(a [3]float64) [3]float64 {
	l := mtrprLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mtrprOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mtrprNorm3(mtrprCross3(ref, axis))
	v := mtrprNorm3(mtrprCross3(axis, u))
	return u, v
}

type mtrprRNG struct {
	state uint64
}

func mtrprNewRNG(seed int64) *mtrprRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrprRNG{state: s}
}

func (r *mtrprRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrprRNG) float01() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func mtrprCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrprCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrprCleanZero(v[0]), mtrprCleanZero(v[1]), mtrprCleanZero(v[2])}
}

func mtrprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtorpedorack-*.tmp")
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
