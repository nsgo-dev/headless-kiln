package meshst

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mstgcStyleOpera      = "opera"
	mstgcStyleCinema     = "cinema"
	mstgcStyleVaudeville = "vaudeville"

	mstgcDefaultStyle  = mstgcStyleOpera
	mstgcDefaultWidth  = 8.0
	mstgcDefaultDepth  = 2.6
	mstgcDefaultHeight = 5.4
	mstgcDefaultOpen   = 0.45
	mstgcDefaultPleats = 18
	mstgcDefaultSeed   = int64(1)

	mstgcMinWidth  = 2.0
	mstgcMaxWidth  = 40.0
	mstgcMinDepth  = 0.8
	mstgcMaxDepth  = 20.0
	mstgcMinHeight = 2.0
	mstgcMaxHeight = 30.0
	mstgcMinPleats = 4
	mstgcMaxPleats = 48
)

var MeshstagecurtainCommand = &clikit.Command{
	Name:    "meshstagecurtain",
	Summary: "Generate procedural theater proscenium velvet stage curtain arch and footlights GLB",
	Define:  mstgcDefine,
}

type mstgcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Pleats int
	Lit    bool
	Seed   int64
}

type mstgcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Pleats      int        `json:"pleats"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mstgcResult struct {
	clikit.Result
	mstgcReport
}

func mstgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		pleats  int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstgcDefaultStyle, "proscenium `style`: opera, cinema, or vaudeville")
	fs.Float64Var(&width, "width", mstgcDefaultWidth, "overall proscenium `width` in meters (2..40)")
	fs.Float64Var(&depth, "depth", mstgcDefaultDepth, "stage deck and apron `depth` in meters (0.8..20)")
	fs.Float64Var(&height, "height", mstgcDefaultHeight, "overall proscenium arch `height` in meters (2..30)")
	fs.Float64Var(&openAmt, "open", mstgcDefaultOpen, "curtain parting `open` fraction in [0, 1]")
	fs.IntVar(&pleats, "pleats", mstgcDefaultPleats, "vertical drapery `pleats` per curtain panel (4..48)")
	fs.BoolVar(&lit, "lit", true, "illuminate footlights and proscenium bulbs with warm emissive glow")
	fs.Int64Var(&seed, "seed", mstgcDefaultSeed, "deterministic PRNG `seed` for drapery fold variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stagecurtain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stagecurtain needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mstgcValidStyle(style) {
			return clikit.Usagef("-style must be opera, cinema, or vaudeville, got %q", style)
		}
		if !mstgcFiniteInRange(width, mstgcMinWidth, mstgcMaxWidth) {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", mstgcMinWidth, mstgcMaxWidth, width)
		}
		if !mstgcFiniteInRange(depth, mstgcMinDepth, mstgcMaxDepth) {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", mstgcMinDepth, mstgcMaxDepth, depth)
		}
		if !mstgcFiniteInRange(height, mstgcMinHeight, mstgcMaxHeight) {
			return clikit.Usagef("-height must be finite in [%.1f, %.1f], got %v", mstgcMinHeight, mstgcMaxHeight, height)
		}
		if !mstgcFiniteInRange(openAmt, 0.0, 1.0) {
			return clikit.Usagef("-open must be finite in [0, 1], got %v", openAmt)
		}
		if pleats < mstgcMinPleats || pleats > mstgcMaxPleats {
			return clikit.Usagef("-pleats must be in [%d, %d], got %d", mstgcMinPleats, mstgcMaxPleats, pleats)
		}

		opts := mstgcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Pleats: pleats,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mstgcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstgcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstagecurtain"},
			mstgcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, pleats=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Pleats, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstgcValidStyle(s string) bool {
	switch s {
	case mstgcStyleOpera, mstgcStyleCinema, mstgcStyleVaudeville:
		return true
	default:
		return false
	}
}

func mstgcFiniteInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func mstgcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mstgcRNG is a deterministic xorshift64* PRNG for repeatable drapery fold variation.
type mstgcRNG struct {
	state uint64
}

func mstgcNewRNG(seed int64) *mstgcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstgcRNG{state: s}
}

func (r *mstgcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstgcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mstgcRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mstgcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mstgcBuckets struct {
	velvet  *mstgcSubmesh
	gold    *mstgcSubmesh
	arch    *mstgcSubmesh
	floor   *mstgcSubmesh
	apron   *mstgcSubmesh
	hood    *mstgcSubmesh
	bulb    *mstgcSubmesh
	rigging *mstgcSubmesh
}

func mstgcNewBuckets() *mstgcBuckets {
	return &mstgcBuckets{
		velvet:  &mstgcSubmesh{},
		gold:    &mstgcSubmesh{},
		arch:    &mstgcSubmesh{},
		floor:   &mstgcSubmesh{},
		apron:   &mstgcSubmesh{},
		hood:    &mstgcSubmesh{},
		bulb:    &mstgcSubmesh{},
		rigging: &mstgcSubmesh{},
	}
}

func (b *mstgcBuckets) all() []*mstgcSubmesh {
	return []*mstgcSubmesh{b.velvet, b.gold, b.arch, b.floor, b.apron, b.hood, b.bulb, b.rigging}
}

type mstgcPalette struct {
	velvetColor     [3]float64
	velvetRoughness float32
	goldColor       [3]float64
	goldRoughness   float32
	goldMetallic    float32
	archColor       [3]float64
	archRoughness   float32
	archMetallic    float32
	floorColor      [3]float64
	floorRoughness  float32
	apronColor      [3]float64
	apronRoughness  float32
	hoodColor       [3]float64
	hoodRoughness   float32
	hoodMetallic    float32
	bulbColor       [3]float64
	bulbEmissive    [3]float64
	bulbRoughness   float32
	riggingColor    [3]float64
}

func mstgcPaletteFor(style string, lit bool) mstgcPalette {
	pal := mstgcPalette{
		velvetColor:     [3]float64{0.52, 0.04, 0.07},
		velvetRoughness: 0.86,
		goldColor:       [3]float64{0.84, 0.66, 0.24},
		goldRoughness:   0.26,
		goldMetallic:    0.86,
		archColor:       [3]float64{0.84, 0.79, 0.71},
		archRoughness:   0.62,
		archMetallic:    0.02,
		floorColor:      [3]float64{0.21, 0.13, 0.08},
		floorRoughness:  0.34,
		apronColor:      [3]float64{0.25, 0.11, 0.10},
		apronRoughness:  0.52,
		hoodColor:       [3]float64{0.74, 0.58, 0.24},
		hoodRoughness:   0.30,
		hoodMetallic:    0.85,
		riggingColor:    [3]float64{0.20, 0.22, 0.25},
	}

	switch style {
	case mstgcStyleCinema:
		pal.velvetColor = [3]float64{0.42, 0.05, 0.14}
		pal.velvetRoughness = 0.84
		pal.goldColor = [3]float64{0.80, 0.69, 0.42}
		pal.goldRoughness = 0.28
		pal.goldMetallic = 0.84
		pal.archColor = [3]float64{0.16, 0.17, 0.22}
		pal.archRoughness = 0.38
		pal.archMetallic = 0.16
		pal.floorColor = [3]float64{0.17, 0.12, 0.09}
		pal.floorRoughness = 0.30
		pal.apronColor = [3]float64{0.13, 0.14, 0.19}
		pal.apronRoughness = 0.40
		pal.hoodColor = [3]float64{0.12, 0.13, 0.15}
		pal.hoodRoughness = 0.36
		pal.hoodMetallic = 0.78
	case mstgcStyleVaudeville:
		pal.velvetColor = [3]float64{0.58, 0.08, 0.06}
		pal.velvetRoughness = 0.88
		pal.goldColor = [3]float64{0.77, 0.59, 0.22}
		pal.goldRoughness = 0.34
		pal.goldMetallic = 0.78
		pal.archColor = [3]float64{0.34, 0.19, 0.12}
		pal.archRoughness = 0.58
		pal.archMetallic = 0.04
		pal.floorColor = [3]float64{0.26, 0.16, 0.10}
		pal.floorRoughness = 0.38
		pal.apronColor = [3]float64{0.65, 0.54, 0.38}
		pal.apronRoughness = 0.60
		pal.hoodColor = [3]float64{0.21, 0.17, 0.14}
		pal.hoodRoughness = 0.38
		pal.hoodMetallic = 0.82
	}

	if lit {
		pal.bulbColor = [3]float64{1.0, 0.92, 0.72}
		pal.bulbEmissive = [3]float64{1.85, 1.38, 0.62}
		pal.bulbRoughness = 0.14
	} else {
		pal.bulbColor = [3]float64{0.76, 0.74, 0.68}
		pal.bulbEmissive = [3]float64{0.0, 0.0, 0.0}
		pal.bulbRoughness = 0.28
	}
	return pal
}

type mstgcDims struct {
	W        float64 // total proscenium width
	D        float64 // total stage depth
	H        float64 // total proscenium height
	deckH    float64 // raised stage deck height above y=0
	pilW     float64 // side pilaster width
	openW    float64 // clear stage opening width between pilasters
	headerH  float64 // top arch/header height
	openTopY float64 // top of clear opening under header
	openH    float64 // clear opening height
	archZ    float64 // front plane Z of the proscenium arch
	archT    float64 // thickness of the proscenium arch along Z
	curtainZ float64 // Z plane of the main velvet curtains (behind arch)
	apronZ   float64 // front-most Z of the stage apron
	backZ    float64 // back-most Z of the stage deck
}

func mstgcComputeDims(opts mstgcOptions) mstgcDims {
	w, d, h := opts.Width, opts.Depth, opts.Height
	deckH := mstgcClamp(h*0.14, 0.42, 0.95)
	pilW := mstgcClamp(w*0.125, 0.38, 1.45)
	if pilW*2.4 > w {
		pilW = w * 0.18
	}
	openW := w - 2.0*pilW
	headerH := mstgcClamp((h-deckH)*0.22, 0.55, 1.75)
	openTopY := h - headerH
	openH := openTopY - deckH
	archT := mstgcClamp(d*0.16, 0.26, 0.62)
	apronZ := d * 0.5
	backZ := -d * 0.5
	archZ := apronZ - mstgcClamp(d*0.24, 0.34, 0.85)
	curtainZ := archZ - archT*0.5 - mstgcClamp(d*0.09, 0.14, 0.30)

	return mstgcDims{
		W:        w,
		D:        d,
		H:        h,
		deckH:    deckH,
		pilW:     pilW,
		openW:    openW,
		headerH:  headerH,
		openTopY: openTopY,
		openH:    openH,
		archZ:    archZ,
		archT:    archT,
		curtainZ: curtainZ,
		apronZ:   apronZ,
		backZ:    backZ,
	}
}

func mstgcBuild(opts mstgcOptions) (*scenemodel.Built, mstgcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstgcDefaultStyle
	}
	if !mstgcValidStyle(style) {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: unsupported style %q", opts.Style)
	}
	width := opts.Width
	if width == 0 {
		width = mstgcDefaultWidth
	}
	if !mstgcFiniteInRange(width, mstgcMinWidth, mstgcMaxWidth) {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: invalid width %v", opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = mstgcDefaultDepth
	}
	if !mstgcFiniteInRange(depth, mstgcMinDepth, mstgcMaxDepth) {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: invalid depth %v", opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = mstgcDefaultHeight
	}
	if !mstgcFiniteInRange(height, mstgcMinHeight, mstgcMaxHeight) {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: invalid height %v", opts.Height)
	}
	if !mstgcFiniteInRange(opts.Open, 0.0, 1.0) {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: invalid open %v", opts.Open)
	}
	pleats := opts.Pleats
	if pleats == 0 {
		pleats = mstgcDefaultPleats
	}
	if pleats < mstgcMinPleats || pleats > mstgcMaxPleats {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: invalid pleats %d", opts.Pleats)
	}

	normOpts := mstgcOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Open:   opts.Open,
		Pleats: pleats,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	}

	rng := mstgcNewRNG(normOpts.Seed)
	dims := mstgcComputeDims(normOpts)
	b := mstgcNewBuckets()

	// 1. Raised timber stage deck, floorboards, and decorative apron.
	mstgcBuildStageDeck(b, dims, style)

	// 2. Backstage overhead rigging batten, curtain rail, and side masking wings.
	mstgcBuildRiggingAndWings(b, dims)

	// 3. Style-specific proscenium arch, pilasters, pediment/frieze, valance, and footlights.
	switch style {
	case mstgcStyleOpera:
		mstgcBuildOperaArch(b, dims)
		mstgcBuildOperaValance(b, dims)
		mstgcBuildOperaFootlights(b, dims)
	case mstgcStyleCinema:
		mstgcBuildCinemaArch(b, dims)
		mstgcBuildCinemaValance(b, dims)
		mstgcBuildCinemaFootlights(b, dims)
	case mstgcStyleVaudeville:
		mstgcBuildVaudevilleArch(b, dims)
		mstgcBuildVaudevilleValance(b, dims)
		mstgcBuildVaudevilleFootlights(b, dims)
	}

	// 4. Pleated velvet stage curtains with tiebacks (opera/vaudeville) or traveler bunching (cinema).
	mstgcBuildCurtains(b, dims, normOpts, rng)

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mstgcPaletteFor(style, normOpts.Lit)
	type mstgcSlot struct {
		name      string
		sub       *mstgcSubmesh
		color     [3]float64
		emissive  [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mstgcSlot{
		{name: "curtain_velvet", sub: b.velvet, color: pal.velvetColor, roughness: pal.velvetRoughness, metallic: 0.02},
		{name: "gilded_trim", sub: b.gold, color: pal.goldColor, roughness: pal.goldRoughness, metallic: pal.goldMetallic},
		{name: "proscenium_arch", sub: b.arch, color: pal.archColor, roughness: pal.archRoughness, metallic: pal.archMetallic},
		{name: "stage_floor", sub: b.floor, color: pal.floorColor, roughness: pal.floorRoughness, metallic: 0.04},
		{name: "stage_apron", sub: b.apron, color: pal.apronColor, roughness: pal.apronRoughness, metallic: 0.04},
		{name: "footlight_hood", sub: b.hood, color: pal.hoodColor, roughness: pal.hoodRoughness, metallic: pal.hoodMetallic},
		{name: "stage_bulb", sub: b.bulb, color: pal.bulbColor, emissive: pal.bulbEmissive, roughness: pal.bulbRoughness, metallic: 0.05},
		{name: "rigging_steel", sub: b.rigging, color: pal.riggingColor, roughness: 0.40, metallic: 0.85},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		if sl.emissive[0] > 0 || sl.emissive[1] > 0 || sl.emissive[2] > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sl.emissive[0]),
				Y: float32(sl.emissive[1]),
				Z: float32(sl.emissive[2]),
			}
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stagecurtain")
	if err := root.AddChild(node); err != nil {
		return nil, mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stagecurtain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stagecurtain",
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

	rep := mstgcReport{
		Style:       style,
		Width:       width,
		Depth:       depth,
		Height:      height,
		Open:        normOpts.Open,
		Pleats:      pleats,
		Lit:         normOpts.Lit,
		Seed:        normOpts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mstgcCleanVec3(bMin),
		BoundsMax:   mstgcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstgcWriteGLB(outPath string, opts mstgcOptions) (mstgcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstgcReport{}, errors.New("gen mesh stagecurtain: output path is required")
	}
	built, rep, err := mstgcBuild(opts)
	if err != nil {
		return mstgcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: create directory: %w", err)
		}
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mstgcReport{}, fmt.Errorf("gen mesh stagecurtain: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mstgcCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

// --- Stage Deck, Apron & Floorboards ---

func mstgcBuildStageDeck(b *mstgcBuckets, d mstgcDims, style string) {
	deckW := d.W + 0.24
	baseH := d.deckH - 0.06
	if baseH < 0.25 {
		baseH = d.deckH * 0.82
	}
	deckSlabH := d.deckH - baseH

	// Main solid stage apron base resting at y=0.
	mstgcAddBox(b.apron, 0, baseH*0.5, 0, deckW, baseH, d.D)

	// Base skirting plinth along front and sides at y=0.
	plinthH := mstgcClamp(baseH*0.18, 0.06, 0.14)
	mstgcAddBox(b.apron, 0, plinthH*0.5, d.apronZ+0.025, deckW+0.08, plinthH, 0.05)
	mstgcAddBox(b.gold, 0, plinthH+0.012, d.apronZ+0.032, deckW+0.08, 0.024, 0.03)

	// Top apron nosing lip under the floorboards.
	nosingH := deckSlabH
	mstgcAddBox(b.apron, 0, baseH+nosingH*0.5, d.apronZ+0.035, deckW+0.10, nosingH, 0.07)
	mstgcAddBox(b.gold, 0, baseH-0.015, d.apronZ+0.03, deckW+0.08, 0.028, 0.035)

	// Decorative recessed wainscoting panels along the front apron face.
	panelCount := int(math.Round(d.W / 1.25))
	if panelCount < 3 {
		panelCount = 3
	}
	if panelCount > 12 {
		panelCount = 12
	}
	panelSpan := (deckW - 0.30) / float64(panelCount)
	panelH := baseH - plinthH - 0.12
	panelY := plinthH + 0.06 + panelH*0.5
	if panelH > 0.10 {
		for i := 0; i < panelCount; i++ {
			px := -0.5*(deckW-0.30) + (float64(i)+0.5)*panelSpan
			pw := panelSpan * 0.78
			// Outer gilded/trim frame around each apron panel.
			frameT := 0.024
			fz := d.apronZ + 0.012
			mstgcAddBox(b.gold, px, panelY+panelH*0.5-frameT*0.5, fz, pw, frameT, 0.024)
			mstgcAddBox(b.gold, px, panelY-panelH*0.5+frameT*0.5, fz, pw, frameT, 0.024)
			mstgcAddBox(b.gold, px-pw*0.5+frameT*0.5, panelY, fz, frameT, panelH, 0.024)
			mstgcAddBox(b.gold, px+pw*0.5-frameT*0.5, panelY, fz, frameT, panelH, 0.024)
			if style == mstgcStyleCinema {
				// Art-Deco horizontal speed bars inside apron panels.
				mstgcAddBox(b.gold, px, panelY, fz+0.004, pw*0.65, 0.016, 0.018)
			}
		}
	}

	// Individual polished stage floorboards laid side-to-side along X, stepped along Z.
	boardCount := int(math.Round(d.D / 0.14))
	if boardCount < 6 {
		boardCount = 6
	}
	if boardCount > 28 {
		boardCount = 28
	}
	boardStep := d.D / float64(boardCount)
	boardD := boardStep * 0.94
	for i := 0; i < boardCount; i++ {
		bz := d.backZ + (float64(i)+0.5)*boardStep
		mstgcAddBox(b.floor, 0, baseH+deckSlabH*0.5, bz, deckW+0.02, deckSlabH, boardD)
	}
}

// --- Backstage Rigging Batten & Side Wings ---

func mstgcBuildRiggingAndWings(b *mstgcBuckets, d mstgcDims) {
	battenY := d.openTopY + 0.16
	battenW := d.openW + d.pilW*0.9
	battenR := mstgcClamp(d.W*0.0055, 0.025, 0.055)

	// Main overhead steel batten pipe carrying the curtain track.
	mstgcAddCylinder(b.rigging, 0, battenY, d.curtainZ, battenR, battenR, battenW, 12, 0)

	// Secondary upstage lighting/backdrop batten bar.
	upstageZ := d.backZ + d.D*0.18
	if upstageZ < d.curtainZ-0.25 {
		mstgcAddCylinder(b.rigging, 0, battenY+0.12, upstageZ, battenR*0.85, battenR*0.85, battenW*0.94, 10, 0)
		// Vertical suspension fly-lines rising from upstage batten.
		for _, fx := range []float64{-battenW * 0.38, 0, battenW * 0.38} {
			mstgcAddCylinder(b.rigging, fx, battenY+0.12, upstageZ, battenR*0.22, battenR*0.22, d.H-battenY-0.16, 6, 1)
		}
	}

	// Mounting brackets connecting the curtain batten to the back of the proscenium arch.
	bracketSpan := math.Max(0.08, (d.archZ-d.archT*0.5)-d.curtainZ)
	bracketMidZ := d.curtainZ + bracketSpan*0.5
	for _, frac := range []float64{-0.42, -0.18, 0.18, 0.42} {
		bx := d.openW * frac
		mstgcAddBox(b.rigging, bx, battenY, bracketMidZ, 0.05, 0.07, bracketSpan+0.06)
	}

	// Curtain track carrier rings along the batten pipe.
	ringCount := int(math.Round(d.openW * 3.0))
	if ringCount < 10 {
		ringCount = 10
	}
	if ringCount > 36 {
		ringCount = 36
	}
	for i := 0; i < ringCount; i++ {
		t := (float64(i) + 0.5) / float64(ringCount)
		rx := -d.openW*0.5 + t*d.openW
		mstgcAddCylinder(b.rigging, rx, battenY-battenR*1.4, d.curtainZ, battenR*0.45, battenR*0.45, battenR*1.2, 8, 1)
	}

	// Subtle dark backstage side masking wings behind the proscenium pilasters.
	wingW := d.pilW * 0.65
	wingH := d.openH + 0.12
	wingZ := d.backZ + d.D*0.28
	if wingZ < d.curtainZ-0.18 {
		for _, side := range []float64{-1, 1} {
			wx := side * (d.openW*0.5 + wingW*0.35)
			mstgcAddBox(b.velvet, wx, d.deckH+wingH*0.5, wingZ, wingW, wingH, 0.05)
		}
	}
}

// --- Style 1: Opera (Ornate Gilded Baroque Proscenium) ---

func mstgcBuildOperaArch(b *mstgcBuckets, d mstgcDims) {
	pilH := d.openTopY - d.deckH
	for _, side := range []float64{-1, 1} {
		px := side * (d.openW*0.5 + d.pilW*0.5)

		// Stepped pedestal base.
		pedH := mstgcClamp(pilH*0.16, 0.35, 0.85)
		mstgcAddBox(b.arch, px, d.deckH+pedH*0.5, d.archZ, d.pilW*1.08, pedH, d.archT*1.12)
		mstgcAddBox(b.gold, px, d.deckH+0.04, d.archZ+d.archT*0.54, d.pilW*1.12, 0.08, 0.06)
		mstgcAddBox(b.gold, px, d.deckH+pedH-0.04, d.archZ+d.archT*0.55, d.pilW*1.14, 0.07, 0.07)

		// Main pilaster shaft backing.
		shaftH := pilH - pedH
		shaftY := d.deckH + pedH + shaftH*0.5
		mstgcAddBox(b.arch, px, shaftY, d.archZ, d.pilW, shaftH, d.archT)

		// Paired classical engaged fluted columns on the front of each pilaster.
		colR := mstgcClamp(d.pilW*0.17, 0.07, 0.22)
		colZ := d.archZ + d.archT*0.5 + colR*0.55
		for _, offset := range []float64{-0.26, 0.26} {
			cx := px + offset*d.pilW
			// Column base torus & shaft.
			mstgcAddCylinder(b.gold, cx, d.deckH+pedH, colZ, colR*1.22, colR*1.05, 0.09, 12, 1)
			mstgcAddCylinder(b.arch, cx, d.deckH+pedH+0.09, colZ, colR, colR*0.92, shaftH-0.28, 14, 1)
			// Gilded Corinthian-style capital flare.
			mstgcAddCylinder(b.gold, cx, d.openTopY-0.19, colZ, colR*0.95, colR*1.38, 0.14, 12, 1)
			mstgcAddBox(b.gold, cx, d.openTopY-0.025, colZ, colR*2.8, 0.05, colR*2.6)
		}

		// Inner proscenium reveal gilded trim strip.
		innerX := side * (d.openW*0.5 + 0.03)
		mstgcAddBox(b.gold, innerX, d.deckH+pilH*0.5, d.archZ+d.archT*0.48, 0.06, pilH, 0.06)

		// Ornate gilded sconce bulb on each pilaster capital.
		sconceY := d.openTopY - 0.36
		sconceZ := d.archZ + d.archT*0.5 + colR*1.55
		mstgcAddCylinder(b.gold, px, sconceY-0.07, sconceZ, 0.035, 0.065, 0.08, 10, 1)
		mstgcAddSphere(b.bulb, px, sconceY+0.04, sconceZ, 0.055, 8, 10)
	}

	// Top Baroque entablature and curved arch spandrel header.
	headerCenterY := d.openTopY + d.headerH*0.5
	mstgcAddBox(b.arch, 0, headerCenterY-0.01, d.archZ, d.W+0.12, d.headerH-0.02, d.archT*1.04)

	// Stepped gilded crown cornice at the very top.
	corniceH := mstgcClamp(d.headerH*0.18, 0.10, 0.26)
	mstgcAddBox(b.gold, 0, d.H-corniceH*0.45, d.archZ+0.045, d.W+0.34, corniceH*0.9, d.archT*1.28)
	mstgcAddBox(b.arch, 0, d.H-corniceH*1.15, d.archZ+0.03, d.W+0.22, corniceH*0.5, d.archT*1.16)

	// Curved gilded Baroque arch molding spanning across the opening.
	archSegs := 20
	archRise := mstgcClamp(d.headerH*0.46, 0.22, 0.75)
	archSpan := d.openW + 0.16
	archFrontZ := d.archZ + d.archT*0.53
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		x0 := -archSpan*0.5 + t0*archSpan
		x1 := -archSpan*0.5 + t1*archSpan
		y0 := d.openTopY - 0.02 + math.Sin(t0*math.Pi)*archRise
		y1 := d.openTopY - 0.02 + math.Sin(t1*math.Pi)*archRise
		mstgcAddBeam(b.gold, x0, y0, archFrontZ, x1, y1, archFrontZ, 0.11, 0.09)
		mstgcAddBeam(b.gold, x0, y0+0.12, archFrontZ-0.01, x1, y1+0.12, archFrontZ-0.01, 0.05, 0.07)
	}

	// Central gilded Baroque cartouche medallion & sunburst crest.
	cartY := d.openTopY + archRise + 0.16
	if cartY > d.H-corniceH-0.16 {
		cartY = d.H - corniceH - 0.16
	}
	cartZ := d.archZ + d.archT*0.58
	cartR := mstgcClamp(d.headerH*0.26, 0.18, 0.42)
	mstgcAddCylinder(b.gold, 0, cartY, cartZ, cartR*1.15, cartR*1.05, 0.08, 16, 2)
	mstgcAddCylinder(b.velvet, 0, cartY, cartZ+0.035, cartR*0.76, cartR*0.72, 0.05, 16, 2)
	// Sunburst rays radiating above the cartouche.
	for i := -3; i <= 3; i++ {
		ang := float64(i) * 0.24
		rx := math.Sin(ang) * cartR * 1.65
		ry := math.Cos(ang) * cartR * 1.45
		mstgcAddBeam(b.gold, 0, cartY, cartZ+0.01, rx, cartY+ry, cartZ+0.01, 0.035, 0.04)
	}
}

func mstgcBuildOperaValance(b *mstgcBuckets, d mstgcDims) {
	// Scalloped crimson velvet valance pelmet with gilded fringe hanging across the upper opening.
	scallops := 5
	if d.openW > 8.5 {
		scallops = 7
	}
	valTopY := d.openTopY + 0.06
	valDrop := mstgcClamp(d.openH*0.16, 0.36, 0.88)
	valZ := d.curtainZ + 0.09
	cols := scallops * 10
	rows := 6
	span := d.openW + 0.12

	mstgcBuildDrapeSurface(b.velvet, cols, rows, func(u, v float64) (float64, float64, float64) {
		x := -span*0.5 + u*span
		scallopPhase := u * float64(scallops) * math.Pi
		scallopDip := 0.58 + 0.42*math.Abs(math.Sin(scallopPhase))
		localDrop := valDrop * scallopDip
		y := valTopY - v*localDrop
		pleat := math.Sin(u*float64(scallops*6)*math.Pi) * 0.032 * (0.35 + 0.65*v)
		z := valZ + pleat + 0.025*math.Sin(v*math.Pi)
		return x, y, z
	}, 0.018)

	// Gilded fringe trim along the bottom scalloped contour.
	for i := 0; i < cols; i++ {
		u0 := float64(i) / float64(cols)
		u1 := float64(i+1) / float64(cols)
		x0 := -span*0.5 + u0*span
		x1 := -span*0.5 + u1*span
		y0 := valTopY - valDrop*(0.58+0.42*math.Abs(math.Sin(u0*float64(scallops)*math.Pi)))
		y1 := valTopY - valDrop*(0.58+0.42*math.Abs(math.Sin(u1*float64(scallops)*math.Pi)))
		mstgcAddBeam(b.gold, x0, y0, valZ+0.02, x1, y1, valZ+0.02, 0.045, 0.035)
	}
}

func mstgcBuildOperaFootlights(b *mstgcBuckets, d mstgcDims) {
	// Classic curved brass shell footlights lining the front stage apron.
	count := int(math.Round(d.openW / 0.68))
	if count < 5 {
		count = 5
	}
	if count > 18 {
		count = 18
	}
	span := d.openW * 0.92
	fz := d.apronZ - 0.11
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		fx := -span*0.5 + t*span
		mstgcAddFootlightShell(b, fx, d.deckH, fz, 0.15, 0.11, 0.12)
	}
}

// --- Style 2: Cinema (Art-Deco Movie Palace Proscenium) ---

func mstgcBuildCinemaArch(b *mstgcBuckets, d mstgcDims) {
	pilH := d.openTopY - d.deckH
	tiers := 3
	for _, side := range []float64{-1, 1} {
		// Stepped geometric Art-Deco pilasters receding toward the stage opening.
		for tier := 0; tier < tiers; tier++ {
			frac := float64(tier) / float64(tiers)
			tierW := d.pilW * (1.0 - frac*0.58)
			tierT := d.archT * (1.08 - frac*0.26)
			// Outer edge aligns near W/2, stepping inward toward openW/2.
			outerEdge := d.W * 0.5
			px := side * (outerEdge - tierW*0.5)
			pz := d.archZ + (0.04 - frac*0.05)
			mstgcAddBox(b.arch, px, d.deckH+pilH*0.5, pz, tierW, pilH, tierT)

			// Vertical gilded Deco pinstripe along each step edge.
			edgeX := side * (outerEdge - tierW + 0.025)
			mstgcAddBox(b.gold, edgeX, d.deckH+pilH*0.5, pz+tierT*0.5+0.012, 0.032, pilH-0.08, 0.024)
		}

		// Recessed vertical cove light strip tucked into the inner pilaster reveal.
		coveX := side * (d.openW*0.5 + 0.055)
		coveZ := d.archZ + d.archT*0.22
		mstgcAddBox(b.hood, coveX, d.deckH+pilH*0.5, coveZ-0.02, 0.05, pilH-0.16, 0.04)
		mstgcAddBox(b.bulb, coveX, d.deckH+pilH*0.5, coveZ+0.01, 0.032, pilH-0.22, 0.024)
	}

	// Stepped Art-Deco header entablature with marquee speed-lines.
	for tier := 0; tier < 3; tier++ {
		tf := float64(tier)
		th := d.headerH * (0.42 - tf*0.08)
		ty := d.openTopY + tf*(d.headerH*0.30) + th*0.5
		tw := d.W + 0.16 - tf*0.24
		tt := d.archT * (1.04 + tf*0.08)
		mstgcAddBox(b.arch, 0, ty, d.archZ+tf*0.02, tw, th, tt)
		mstgcAddBox(b.gold, 0, ty-th*0.42, d.archZ+tt*0.5+tf*0.02+0.015, tw+0.04, 0.036, 0.03)
	}

	// Central geometric Art-Deco sunburst chevron emblem on header.
	embY := d.openTopY + d.headerH*0.52
	embZ := d.archZ + d.archT*0.60
	for i := 0; i < 4; i++ {
		w := 0.36 + float64(i)*0.22
		h := 0.16 + float64(i)*0.07
		mstgcAddBox(b.gold, 0, embY, embZ-float64(i)*0.012, w, 0.03, 0.03)
		mstgcAddBox(b.gold, -w*0.5, embY, embZ-float64(i)*0.012, 0.03, h, 0.03)
		mstgcAddBox(b.gold, w*0.5, embY, embZ-float64(i)*0.012, 0.03, h, 0.03)
	}

	// Horizontal recessed marquee cove light under the header soffit.
	mstgcAddBox(b.hood, 0, d.openTopY-0.02, d.archZ+d.archT*0.34, d.openW-0.06, 0.045, 0.05)
	mstgcAddBox(b.bulb, 0, d.openTopY-0.045, d.archZ+d.archT*0.34, d.openW-0.14, 0.028, 0.03)
}

func mstgcBuildCinemaValance(b *mstgcBuckets, d mstgcDims) {
	// Sleek vertical waterfall pleated valance with stepped Deco gold border.
	valTopY := d.openTopY + 0.04
	valDrop := mstgcClamp(d.openH*0.13, 0.30, 0.72)
	valZ := d.curtainZ + 0.08
	cols := 36
	rows := 4
	span := d.openW + 0.08

	mstgcBuildDrapeSurface(b.velvet, cols, rows, func(u, v float64) (float64, float64, float64) {
		x := -span*0.5 + u*span
		// Gentle stepped waterfall drop deeper at the sides.
		edgeDist := math.Abs(u - 0.5)
		stepDrop := valDrop * (0.82 + 0.36*edgeDist)
		y := valTopY - v*stepDrop
		pleat := math.Sin(u*float64(cols)*math.Pi) * 0.026
		z := valZ + pleat
		return x, y, z
	}, 0.016)

	// Stepped gold Deco trim bar along the bottom hem of the valance.
	mstgcAddBox(b.gold, 0, valTopY-valDrop*0.84, valZ+0.03, span*0.56, 0.035, 0.03)
	for _, side := range []float64{-1, 1} {
		mstgcAddBox(b.gold, side*span*0.38, valTopY-valDrop*0.98, valZ+0.03, span*0.24, 0.035, 0.03)
	}
}

func mstgcBuildCinemaFootlights(b *mstgcBuckets, d mstgcDims) {
	// Recessed continuous Art-Deco footlight trough with segmented bulbs.
	troughW := d.openW * 0.94
	fz := d.apronZ - 0.10
	mstgcAddBox(b.hood, 0, d.deckH+0.045, fz+0.035, troughW, 0.09, 0.035)
	mstgcAddBox(b.hood, 0, d.deckH+0.09, fz+0.005, troughW, 0.022, 0.095)
	mstgcAddBox(b.gold, 0, d.deckH+0.045, fz+0.056, troughW+0.04, 0.024, 0.016)

	count := int(math.Round(troughW / 0.52))
	if count < 6 {
		count = 6
	}
	if count > 22 {
		count = 22
	}
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		bx := -troughW*0.48 + t*troughW*0.96
		mstgcAddCylinder(b.bulb, bx, d.deckH+0.045, fz-0.015, 0.026, 0.026, 0.22, 8, 0)
	}
}

// --- Style 3: Vaudeville (Vintage Music Hall Wooden Stage Arch) ---

func mstgcBuildVaudevilleArch(b *mstgcBuckets, d mstgcDims) {
	pilH := d.openTopY - d.deckH
	for _, side := range []float64{-1, 1} {
		px := side * (d.openW*0.5 + d.pilW*0.5)
		// Timber side post with wainscot base & decorative panel molding.
		mstgcAddBox(b.arch, px, d.deckH+pilH*0.5, d.archZ, d.pilW, pilH, d.archT)
		mstgcAddBox(b.arch, px, d.deckH+0.28, d.archZ+0.02, d.pilW*1.12, 0.56, d.archT*1.12)
		mstgcAddBox(b.gold, px, d.deckH+0.57, d.archZ+d.archT*0.56, d.pilW*1.14, 0.04, 0.04)

		// Recessed timber pilaster panel outline.
		panelH := pilH - 0.85
		if panelH > 0.4 {
			py := d.deckH + 0.65 + panelH*0.5
			pw := d.pilW * 0.64
			fz := d.archZ + d.archT*0.51
			mstgcAddBox(b.gold, px, py+panelH*0.5, fz, pw, 0.03, 0.03)
			mstgcAddBox(b.gold, px, py-panelH*0.5, fz, pw, 0.03, 0.03)
			mstgcAddBox(b.gold, px-pw*0.5, py, fz, 0.03, panelH, 0.03)
			mstgcAddBox(b.gold, px+pw*0.5, py, fz, 0.03, panelH, 0.03)
		}

		// Decorative wooden corbel bracket supporting the upper arch corner.
		corbelX := side * (d.openW*0.5 - 0.14)
		corbelY := d.openTopY - 0.18
		mstgcAddBeam(b.arch, side*(d.openW*0.5+0.02), d.openTopY-0.42, d.archZ, corbelX, d.openTopY+0.02, d.archZ, 0.12, d.archT*0.65)
		mstgcAddSphere(b.gold, corbelX, corbelY, d.archZ+d.archT*0.36, 0.06, 8, 10)
	}

	// Vintage wooden stage header beam and peaked pediment crown.
	headerCenterY := d.openTopY + d.headerH*0.42
	mstgcAddBox(b.arch, 0, headerCenterY, d.archZ, d.W+0.16, d.headerH*0.84, d.archT)
	mstgcAddBox(b.gold, 0, d.openTopY+0.03, d.archZ+d.archT*0.52, d.W+0.18, 0.05, 0.05)

	// Gabled music-hall crown molding on top.
	peakY := d.H + mstgcClamp(d.headerH*0.24, 0.14, 0.36)
	eaveY := d.openTopY + d.headerH*0.82
	mstgcAddBeam(b.arch, -d.W*0.52, eaveY, d.archZ, 0, peakY, d.archZ, 0.16, d.archT*1.12)
	mstgcAddBeam(b.arch, 0, peakY, d.archZ, d.W*0.52, eaveY, d.archZ, 0.16, d.archT*1.12)
	mstgcAddBeam(b.gold, -d.W*0.54, eaveY+0.07, d.archZ+d.archT*0.52, 0, peakY+0.07, d.archZ+d.archT*0.52, 0.055, 0.06)
	mstgcAddBeam(b.gold, 0, peakY+0.07, d.archZ+d.archT*0.52, d.W*0.54, eaveY+0.07, d.archZ+d.archT*0.52, 0.055, 0.06)

	// Painted crest medallion centered on the wooden pediment.
	medY := d.openTopY + d.headerH*0.50
	medZ := d.archZ + d.archT*0.54
	medR := mstgcClamp(d.headerH*0.28, 0.20, 0.44)
	mstgcAddCylinder(b.gold, 0, medY, medZ, medR*1.14, medR*1.06, 0.07, 18, 2)
	mstgcAddCylinder(b.apron, 0, medY, medZ+0.03, medR*0.86, medR*0.82, 0.05, 18, 2)
	// Central gold star/diamond emblem inside the crest.
	mstgcAddBox(b.gold, 0, medY, medZ+0.06, medR*0.72, medR*0.16, 0.03)
	mstgcAddBox(b.gold, 0, medY, medZ+0.06, medR*0.16, medR*0.72, 0.03)

	// Vintage marquee arch bulbs lining the inner face of the vaudeville proscenium.
	archBulbs := int(math.Round(d.openW / 0.55))
	if archBulbs < 6 {
		archBulbs = 6
	}
	if archBulbs > 20 {
		archBulbs = 20
	}
	bulbZ := d.archZ + d.archT*0.54
	for i := 0; i < archBulbs; i++ {
		t := (float64(i) + 0.5) / float64(archBulbs)
		bx := -d.openW*0.48 + t*d.openW*0.96
		mstgcAddCylinder(b.hood, bx, d.openTopY+0.11, bulbZ-0.01, 0.035, 0.035, 0.03, 8, 2)
		mstgcAddSphere(b.bulb, bx, d.openTopY+0.11, bulbZ+0.03, 0.038, 6, 8)
	}
}

func mstgcBuildVaudevilleValance(b *mstgcBuckets, d mstgcDims) {
	// Three draped swag festoons across the top with hanging side jabots.
	swags := 3
	valTopY := d.openTopY + 0.04
	valDrop := mstgcClamp(d.openH*0.18, 0.40, 0.94)
	valZ := d.curtainZ + 0.09
	cols := swags * 12
	rows := 6
	span := d.openW + 0.10

	mstgcBuildDrapeSurface(b.velvet, cols, rows, func(u, v float64) (float64, float64, float64) {
		x := -span*0.5 + u*span
		s := math.Mod(u*float64(swags), 1.0)
		if u >= 1.0 {
			s = 1.0
		}
		catenary := 0.34 + 0.66*math.Sin(s*math.Pi)
		y := valTopY - v*valDrop*catenary
		fold := math.Sin(v*4.0*math.Pi) * 0.028 * math.Sin(s*math.Pi)
		z := valZ + fold + 0.03*math.Sin(v*math.Pi)
		return x, y, z
	}, 0.018)

	// Gilded festoon cord & tassels at each swag gather point.
	for i := 0; i <= swags; i++ {
		gx := -span*0.5 + (float64(i)/float64(swags))*span
		mstgcAddTassel(b.gold, gx, valTopY-valDrop*0.38, valZ+0.04, 0.048, 0.22)
	}
}

func mstgcBuildVaudevilleFootlights(b *mstgcBuckets, d mstgcDims) {
	// Row of individually hooded vintage sheet-metal footlight lamps.
	count := int(math.Round(d.openW / 0.62))
	if count < 5 {
		count = 5
	}
	if count > 18 {
		count = 18
	}
	span := d.openW * 0.90
	fz := d.apronZ - 0.12
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		fx := -span*0.5 + t*span
		mstgcAddFootlightShell(b, fx, d.deckH, fz, 0.14, 0.12, 0.13)
	}
}

func mstgcAddFootlightShell(b *mstgcBuckets, cx, baseY, cz, w, h, depth float64) {
	// Curved reflector hood open toward backstage (-Z), shielding the audience (+Z).
	segs := 8
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		x0 := cx - math.Cos(a0)*w*0.5
		y0 := baseY + math.Sin(a0)*h
		x1 := cx - math.Cos(a1)*w*0.5
		y1 := baseY + math.Sin(a1)*h

		// Curved hood shell strip from front (+depth/2) to back (-depth/2) with slight taper.
		p0 := math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(cz + depth*0.5)}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(cz + depth*0.5)}
		p2 := math3d.Vec3{X: float32(cx + (x1-cx)*1.08), Y: float32(baseY + (y1-baseY)*1.08), Z: float32(cz - depth*0.5)}
		p3 := math3d.Vec3{X: float32(cx + (x0-cx)*1.08), Y: float32(baseY + (y0-baseY)*1.08), Z: float32(cz - depth*0.5)}
		u0 := math3d.Vec2{X: float32(i) / float32(segs), Y: 0}
		u1 := math3d.Vec2{X: float32(i+1) / float32(segs), Y: 0}
		u2 := math3d.Vec2{X: float32(i+1) / float32(segs), Y: 1}
		u3 := math3d.Vec2{X: float32(i) / float32(segs), Y: 1}
		mstgcAddQuad(b.hood, p0, p1, p2, p3, u0, u1, u2, u3)
		// Inner shell face so hood is solid from backstage too.
		mstgcAddQuad(b.hood, p3, p2, p1, p0, u3, u2, u1, u0)

		// Front cap closing the audience-facing side of the hood.
		cFront := math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz + depth*0.5)}
		mstgcAddTri(b.hood, cFront, p1, p0, math3d.Vec2{X: 0.5, Y: 0}, u1, u0)
	}
	// Mounting base plate & socket.
	mstgcAddBox(b.hood, cx, baseY+0.012, cz, w*1.12, 0.024, depth*1.08)
	// Warm glowing footlight bulb tucked inside the hood.
	mstgcAddSphere(b.bulb, cx, baseY+h*0.44, cz-depth*0.08, math.Min(w, h)*0.34, 6, 8)
}

// --- Pleated Velvet Curtains & Tiebacks ---

func mstgcBuildCurtains(b *mstgcBuckets, d mstgcDims, opts mstgcOptions, rng *mstgcRNG) {
	topY := d.openTopY + 0.08
	botY := d.deckH + 0.02
	curtH := topY - botY
	halfOpen := d.openW * 0.5

	// Horizontal sampling resolution scales with pleat count for smooth folds.
	cols := opts.Pleats * 3
	if cols < 16 {
		cols = 16
	}
	if cols > 120 {
		cols = 120
	}
	rows := 20

	// Per-panel deterministic fold variation from seed.
	phaseL := rng.rangeF(-0.35, 0.35)
	phaseR := rng.rangeF(-0.35, 0.35)
	ampJitterL := rng.rangeF(0.92, 1.08)
	ampJitterR := rng.rangeF(0.92, 1.08)

	useTieback := opts.Style != mstgcStyleCinema && opts.Open > 0.08

	for _, side := range []float64{-1, 1} {
		phase := phaseL
		ampJ := ampJitterL
		if side > 0 {
			phase = phaseR
			ampJ = ampJitterR
		}

		// Outer edge stays anchored slightly behind the pilaster edge.
		outerX := side * (halfOpen + 0.08)
		// At open=0, inner edge meets at x=0 (with tiny 0.02 overlap).
		// At open=1, inner edge pulls back near the pilaster.
		innerClosedX := -side * 0.02
		innerMaxOpenX := side * (halfOpen * 0.78)
		tieYFrac := 0.62 // distance down from top (0=top, 1=bottom)

		evalCurtain := func(u, v float64) (float64, float64, float64) {
			// u=0 is outer anchored edge (near pilaster), u=1 is inner parting edge.
			var innerX float64
			if opts.Style == mstgcStyleCinema {
				// Traveler-track parting: straight vertical parting edge sliding outward.
				innerX = innerClosedX + (innerMaxOpenX-innerClosedX)*opts.Open
			} else {
				// Opera/Vaudeville draped parting: curves outward smoothly toward the tieback pinch.
				// At top (v=0), inner edge opens moderately; at tieback (v=tieYFrac), it pulls furthest out;
				// below the tieback, fabric flares slightly back inward.
				topPull := opts.Open * 0.28
				waistPull := opts.Open * 0.96
				hemPull := opts.Open * 0.66
				var pull float64
				if v <= tieYFrac {
					t := v / tieYFrac
					// Smooth S-curve from top pelmet to tieback waist.
					s := t * t * (3.0 - 2.0*t)
					pull = topPull + (waistPull-topPull)*s
				} else {
					t := (v - tieYFrac) / (1.0 - tieYFrac)
					s := math.Sin(t * math.Pi * 0.5)
					pull = waistPull + (hemPull-waistPull)*s
				}
				innerX = innerClosedX + (innerMaxOpenX-innerClosedX)*pull
			}

			x := outerX + (innerX-outerX)*u
			y := topY - v*curtH

			// Deep sinusoidal vertical pleats. Pleats deepen as curtain bunches horizontally.
			bunchFactor := 1.0 + opts.Open*0.55
			pleatDepth := mstgcClamp(d.W*0.0085, 0.035, 0.095) * bunchFactor * ampJ
			// Pinch pleats tighter right at the tieback waist.
			waistPinch := 1.0
			if useTieback {
				dist := math.Abs(v - tieYFrac)
				waistPinch = 0.52 + 0.48*mstgcClamp(dist/0.22, 0.0, 1.0)
			}
			wave := math.Sin(u*float64(opts.Pleats)*2.0*math.Pi + phase)
			secondary := 0.18 * math.Sin(u*float64(opts.Pleats)*4.0*math.Pi+v*2.0)
			z := d.curtainZ + (wave+secondary)*pleatDepth*waistPinch
			// Slight forward billow near the bottom hem.
			z += 0.035 * v * v
			return x, y, z
		}

		mstgcBuildDrapeSurface(b.velvet, cols, rows, evalCurtain, 0.020)

		// Gilded bottom hem trim band following the exact bottom contour (v=1).
		for i := 0; i < cols; i++ {
			u0 := float64(i) / float64(cols)
			u1 := float64(i+1) / float64(cols)
			x0, y0, z0 := evalCurtain(u0, 1.0)
			x1, y1, z1 := evalCurtain(u1, 1.0)
			mstgcAddBeam(b.gold, x0, y0+0.025, z0+0.012, x1, y1+0.025, z1+0.012, 0.042, 0.024)
		}

		// Gold rope tieback band and bullion tassel when parted in opera/vaudeville styles.
		if useTieback {
			tieY := topY - tieYFrac*curtH
			_, _, zOut := evalCurtain(0.0, tieYFrac)
			xIn, _, zIn := evalCurtain(1.0, tieYFrac)
			cx := (outerX + xIn) * 0.5
			halfSpan := math.Abs(outerX-xIn)*0.5 + 0.04
			cz := (zOut + zIn) * 0.5
			ropeSegs := 14
			for i := 0; i < ropeSegs; i++ {
				a0 := 2.0 * math.Pi * float64(i) / float64(ropeSegs)
				a1 := 2.0 * math.Pi * float64(i+1) / float64(ropeSegs)
				p0x := cx + math.Cos(a0)*halfSpan
				p0z := cz + math.Sin(a0)*0.11
				p1x := cx + math.Cos(a1)*halfSpan
				p1z := cz + math.Sin(a1)*0.11
				mstgcAddBeam(b.gold, p0x, tieY, p0z, p1x, tieY, p1z, 0.034, 0.034)
			}
			// Hanging gold bullion tassel on the inner side of the tieback.
			mstgcAddTassel(b.gold, xIn, tieY-0.02, cz+0.09, 0.052, 0.28)
		}
	}
}

func mstgcAddTassel(sm *mstgcSubmesh, cx, topY, cz, radius, length float64) {
	// Cord neck, turned wooden/gold bell bead, and flared fringe skirt.
	mstgcAddCylinder(sm, cx, topY-length*0.18, cz, radius*0.24, radius*0.24, length*0.18, 8, 1)
	mstgcAddSphere(sm, cx, topY-length*0.24, cz, radius*0.72, 6, 8)
	mstgcAddCylinder(sm, cx, topY-length, cz, radius*1.12, radius*0.62, length*0.70, 10, 1)
}

// mstgcBuildDrapeSurface builds a closed thin double-sided cloth surface from a parametric evaluator.
func mstgcBuildDrapeSurface(sm *mstgcSubmesh, cols, rows int, eval func(u, v float64) (float64, float64, float64), thick float64) {
	grid := make([][]math3d.Vec3, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		grid[r] = make([]math3d.Vec3, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols)
			x, y, z := eval(u, v)
			grid[r][c] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		}
	}
	halfT := float32(thick * 0.5)
	for r := 0; r < rows; r++ {
		v0 := float32(r) / float32(rows)
		v1 := float32(r+1) / float32(rows)
		for c := 0; c < cols; c++ {
			u0 := float32(c) / float32(cols)
			u1 := float32(c+1) / float32(cols)

			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]

			// Front face (+halfT along Z) and back face (-halfT along Z).
			f00 := math3d.Vec3{X: p00.X, Y: p00.Y, Z: p00.Z + halfT}
			f10 := math3d.Vec3{X: p10.X, Y: p10.Y, Z: p10.Z + halfT}
			f11 := math3d.Vec3{X: p11.X, Y: p11.Y, Z: p11.Z + halfT}
			f01 := math3d.Vec3{X: p01.X, Y: p01.Y, Z: p01.Z + halfT}

			b00 := math3d.Vec3{X: p00.X, Y: p00.Y, Z: p00.Z - halfT}
			b10 := math3d.Vec3{X: p10.X, Y: p10.Y, Z: p10.Z - halfT}
			b11 := math3d.Vec3{X: p11.X, Y: p11.Y, Z: p11.Z - halfT}
			b01 := math3d.Vec3{X: p01.X, Y: p01.Y, Z: p01.Z - halfT}

			uv00 := math3d.Vec2{X: u0, Y: v0}
			uv10 := math3d.Vec2{X: u1, Y: v0}
			uv11 := math3d.Vec2{X: u1, Y: v1}
			uv01 := math3d.Vec2{X: u0, Y: v1}

			// Ensure front face normal points generally toward +Z regardless of left/right u direction.
			e1 := mstgcSub(f10, f00)
			e2 := mstgcSub(f01, f00)
			n := mstgcCross(e1, e2)
			if n.Z >= 0 {
				mstgcAddQuad(sm, f00, f10, f11, f01, uv00, uv10, uv11, uv01)
				mstgcAddQuad(sm, b01, b11, b10, b00, uv01, uv11, uv10, uv00)
			} else {
				mstgcAddQuad(sm, f01, f11, f10, f00, uv01, uv11, uv10, uv00)
				mstgcAddQuad(sm, b00, b10, b11, b01, uv00, uv10, uv11, uv01)
			}
		}
	}
}

// --- Low-level Geometry Primitives ---

func mstgcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mstgcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mstgcNormalize(v math3d.Vec3) (math3d.Vec3, bool) {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-8 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}, false
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}, true
}

func mstgcAddTri(sm *mstgcSubmesh, a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	n, ok := mstgcNormalize(mstgcCross(mstgcSub(b, a), mstgcSub(c, a)))
	if !ok {
		return
	}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, ua, ub, uc)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mstgcAddQuad(sm *mstgcSubmesh, a, b, c, d math3d.Vec3, ua, ub, uc, ud math3d.Vec2) {
	mstgcAddTri(sm, a, b, c, ua, ub, uc)
	mstgcAddTri(sm, a, c, d, ua, uc, ud)
}

func mstgcAddBox(sm *mstgcSubmesh, cx, cy, cz, w, h, d float64) {
	if w <= 1e-6 || h <= 1e-6 || d <= 1e-6 {
		return
	}
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	x0, x1 := float32(cx-hw), float32(cx+hw)
	y0, y1 := float32(cy-hh), float32(cy+hh)
	z0, z1 := float32(cz-hd), float32(cz+hd)

	v000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	v100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	v110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	v010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	v001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	v101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	v111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	v011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom.
	mstgcAddQuad(sm, v001, v101, v111, v011, u00, u10, u11, u01)
	mstgcAddQuad(sm, v100, v000, v010, v110, u00, u10, u11, u01)
	mstgcAddQuad(sm, v101, v100, v110, v111, u00, u10, u11, u01)
	mstgcAddQuad(sm, v000, v001, v011, v010, u00, u10, u11, u01)
	mstgcAddQuad(sm, v011, v111, v110, v010, u00, u10, u11, u01)
	mstgcAddQuad(sm, v000, v100, v101, v001, u00, u10, u11, u01)
}

// mstgcAddBeam adds a rectangular beam connecting (x0,y0,z0) to (x1,y1,z1) with cross-section (thickU x thickV).
func mstgcAddBeam(sm *mstgcSubmesh, x0, y0, z0, x1, y1, z1, thickU, thickV float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	dir := math3d.Vec3{X: float32(dx / length), Y: float32(dy / length), Z: float32(dz / length)}
	up := math3d.Vec3{Z: 1}
	if math.Abs(float64(dir.Z)) > 0.92 {
		up = math3d.Vec3{Y: 1}
	}
	uAxis, ok := mstgcNormalize(mstgcCross(dir, up))
	if !ok {
		return
	}
	vAxis, ok := mstgcNormalize(mstgcCross(uAxis, dir))
	if !ok {
		return
	}

	hu := float32(thickU * 0.5)
	hv := float32(thickV * 0.5)
	pt := func(bx, by, bz float64, su, sv float32) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(bx) + uAxis.X*su*hu + vAxis.X*sv*hv,
			Y: float32(by) + uAxis.Y*su*hu + vAxis.Y*sv*hv,
			Z: float32(bz) + uAxis.Z*su*hu + vAxis.Z*sv*hv,
		}
	}

	a0 := pt(x0, y0, z0, -1, -1)
	a1 := pt(x0, y0, z0, 1, -1)
	a2 := pt(x0, y0, z0, 1, 1)
	a3 := pt(x0, y0, z0, -1, 1)

	b0 := pt(x1, y1, z1, -1, -1)
	b1 := pt(x1, y1, z1, 1, -1)
	b2 := pt(x1, y1, z1, 1, 1)
	b3 := pt(x1, y1, z1, -1, 1)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mstgcAddQuad(sm, a0, a1, b1, b0, u00, u10, u11, u01)
	mstgcAddQuad(sm, a1, a2, b2, b1, u00, u10, u11, u01)
	mstgcAddQuad(sm, a2, a3, b3, b2, u00, u10, u11, u01)
	mstgcAddQuad(sm, a3, a0, b0, b3, u00, u10, u11, u01)
	mstgcAddQuad(sm, a3, a2, a1, a0, u00, u10, u11, u01)
	mstgcAddQuad(sm, b0, b1, b2, b3, u00, u10, u11, u01)
}

// mstgcAddCylinder adds a closed cylinder/frustum along axis (0=X, 1=Y, 2=Z).
// For axis=1 (Y), cy is the bottom Y; for axis=0/2, (cx,cy,cz) is the center.
func mstgcAddCylinder(sm *mstgcSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int, axis int) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	pt := func(r, ang, along float64) math3d.Vec3 {
		ca, sa := math.Cos(ang)*r, math.Sin(ang)*r
		switch axis {
		case 0:
			return math3d.Vec3{X: float32(cx + along - height*0.5), Y: float32(cy + ca), Z: float32(cz + sa)}
		case 2:
			return math3d.Vec3{X: float32(cx + ca), Y: float32(cy + sa), Z: float32(cz + along - height*0.5)}
		default:
			return math3d.Vec3{X: float32(cx + ca), Y: float32(cy + along), Z: float32(cz + sa)}
		}
	}

	cBot := pt(0, 0, 0)
	cTop := pt(0, 0, height)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := pt(rBot, a0, 0)
		b1 := pt(rBot, a1, 0)
		t0 := pt(rTop, a0, height)
		t1 := pt(rTop, a1, height)

		mstgcAddQuad(sm, b1, b0, t0, t1,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		if rBot > 1e-5 {
			mstgcAddTri(sm, cBot, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0})
		}
		if rTop > 1e-5 {
			mstgcAddTri(sm, cTop, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
	}
}

func mstgcAddSphere(sm *mstgcSubmesh, cx, cy, cz, r float64, latSegs, lonSegs int) {
	if r <= 1e-6 {
		return
	}
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	pt := func(lat, lon int) math3d.Vec3 {
		phi := math.Pi * float64(lat) / float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		return math3d.Vec3{
			X: float32(cx + r*sp*math.Cos(theta)),
			Y: float32(cy + r*cp),
			Z: float32(cz + r*sp*math.Sin(theta)),
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			p00 := pt(i, j)
			p01 := pt(i, j+1)
			p10 := pt(i+1, j)
			p11 := pt(i+1, j+1)
			u0 := math3d.Vec2{X: float32(j) / float32(lonSegs), Y: float32(i) / float32(latSegs)}
			u1 := math3d.Vec2{X: float32(j+1) / float32(lonSegs), Y: float32(i) / float32(latSegs)}
			u2 := math3d.Vec2{X: float32(j+1) / float32(lonSegs), Y: float32(i+1) / float32(latSegs)}
			u3 := math3d.Vec2{X: float32(j) / float32(lonSegs), Y: float32(i+1) / float32(latSegs)}
			if i == 0 {
				mstgcAddTri(sm, p00, p11, p10, u0, u2, u3)
			} else if i == latSegs-1 {
				mstgcAddTri(sm, p00, p01, p10, u0, u1, u3)
			} else {
				mstgcAddQuad(sm, p00, p01, p11, p10, u0, u1, u2, u3)
			}
		}
	}
}
