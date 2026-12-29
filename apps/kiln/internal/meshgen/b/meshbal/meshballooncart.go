package meshbal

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mblctStyleCarnival = "carnival"
	mblctStylePark     = "park"
	mblctStyleFestival = "festival"

	mblctDefaultStyle    = mblctStyleCarnival
	mblctDefaultWidth    = 1.4
	mblctDefaultDepth    = 0.85
	mblctDefaultHeight   = 2.2
	mblctDefaultBalloons = 18
	mblctDefaultSeed     = int64(1)

	mblctMinWidth    = 0.5
	mblctMaxWidth    = 4.0
	mblctMinDepth    = 0.4
	mblctMaxDepth    = 3.0
	mblctMinHeight   = 1.2
	mblctMaxHeight   = 5.0
	mblctMinBalloons = 1
	mblctMaxBalloons = 64
)

var MeshballooncartCommand = &clikit.Command{
	Name:    "meshballooncart",
	Summary: "Generate procedural carnival, park, and festival helium balloon vendor cart GLBs",
	Define:  mblctDefine,
}

type mblctOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Balloons int
	Lit      bool
	Seed     int64
}

type mblctReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Balloons  int        `json:"balloons"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblctResult struct {
	clikit.Result
	mblctReport
}

func mblctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		balloons int
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblctDefaultStyle, "cart `style`: carnival, park, or festival")
	fs.Float64Var(&width, "width", mblctDefaultWidth, "cart `width` in meters (0.5 to 4.0)")
	fs.Float64Var(&depth, "depth", mblctDefaultDepth, "cart `depth` in meters (0.4 to 3.0)")
	fs.Float64Var(&height, "height", mblctDefaultHeight, "canopy `height` in meters (1.2 to 5.0)")
	fs.IntVar(&balloons, "balloons", mblctDefaultBalloons, "floating balloon `count` (1 to 64)")
	fs.BoolVar(&lit, "lit", false, "enable glowing marquee sign lights and illuminated LED balloons")
	fs.Int64Var(&seed, "seed", mblctDefaultSeed, "deterministic PRNG `seed` for balloon placement and tilt")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ballooncart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ballooncart needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mblctValidStyle(style) {
			return clikit.Usagef("-style must be carnival, park, or festival, got %q", style)
		}
		if !mblctValidRange(width, mblctMinWidth, mblctMaxWidth) {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", mblctMinWidth, mblctMaxWidth, width)
		}
		if !mblctValidRange(depth, mblctMinDepth, mblctMaxDepth) {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", mblctMinDepth, mblctMaxDepth, depth)
		}
		if !mblctValidRange(height, mblctMinHeight, mblctMaxHeight) {
			return clikit.Usagef("-height must be finite in [%.1f, %.1f], got %v", mblctMinHeight, mblctMaxHeight, height)
		}
		if balloons < mblctMinBalloons || balloons > mblctMaxBalloons {
			return clikit.Usagef("-balloons must be between %d and %d, got %d", mblctMinBalloons, mblctMaxBalloons, balloons)
		}

		opts := mblctOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Balloons: balloons,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mblctWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblctResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshballooncart"},
			mblctReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, balloons=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Balloons, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mblctValidStyle(s string) bool {
	switch s {
	case mblctStyleCarnival, mblctStylePark, mblctStyleFestival:
		return true
	default:
		return false
	}
}

func mblctValidRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// mblctRNG is a deterministic xorshift64* PRNG for repeatable balloon layout variation.
type mblctRNG struct {
	state uint64
}

func mblctNewRNG(seed int64) *mblctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblctRNG{state: s}
}

func (r *mblctRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mblctRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mblctRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mblctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mblctBuckets struct {
	body        *mblctSubmesh
	trim        *mblctSubmesh
	wheel       *mblctSubmesh
	tank        *mblctSubmesh
	canopyA     *mblctSubmesh
	canopyB     *mblctSubmesh
	tether      *mblctSubmesh
	balloonA    *mblctSubmesh
	balloonB    *mblctSubmesh
	balloonC    *mblctSubmesh
	balloonFoil *mblctSubmesh
	sign        *mblctSubmesh
	glow        *mblctSubmesh
}

func mblctNewBuckets() *mblctBuckets {
	return &mblctBuckets{
		body:        &mblctSubmesh{},
		trim:        &mblctSubmesh{},
		wheel:       &mblctSubmesh{},
		tank:        &mblctSubmesh{},
		canopyA:     &mblctSubmesh{},
		canopyB:     &mblctSubmesh{},
		tether:      &mblctSubmesh{},
		balloonA:    &mblctSubmesh{},
		balloonB:    &mblctSubmesh{},
		balloonC:    &mblctSubmesh{},
		balloonFoil: &mblctSubmesh{},
		sign:        &mblctSubmesh{},
		glow:        &mblctSubmesh{},
	}
}

func (b *mblctBuckets) all() []*mblctSubmesh {
	return []*mblctSubmesh{
		b.body, b.trim, b.wheel, b.tank,
		b.canopyA, b.canopyB, b.tether,
		b.balloonA, b.balloonB, b.balloonC, b.balloonFoil,
		b.sign, b.glow,
	}
}

type mblctPalette struct {
	bodyColor      [3]float64
	bodyRough      float32
	bodyMetal      float32
	trimColor      [3]float64
	trimRough      float32
	trimMetal      float32
	wheelColor     [3]float64
	tankColor      [3]float64
	canopyAColor   [3]float64
	canopyBColor   [3]float64
	tetherColor    [3]float64
	balloonAColor  [3]float64
	balloonBColor  [3]float64
	balloonCColor  [3]float64
	foilColor      [3]float64
	signColor      [3]float64
	glowColor      [3]float64
	glowEmissive   [3]float64
	balloonLitGain float32
}

func mblctPaletteFor(style string) mblctPalette {
	switch style {
	case mblctStylePark:
		return mblctPalette{
			bodyColor:      [3]float64{0.20, 0.34, 0.25},
			bodyRough:      0.56,
			bodyMetal:      0.05,
			trimColor:      [3]float64{0.18, 0.17, 0.16},
			trimRough:      0.34,
			trimMetal:      0.86,
			wheelColor:     [3]float64{0.11, 0.11, 0.12},
			tankColor:      [3]float64{0.68, 0.56, 0.30},
			canopyAColor:   [3]float64{0.93, 0.90, 0.82},
			canopyBColor:   [3]float64{0.44, 0.62, 0.50},
			tetherColor:    [3]float64{0.88, 0.85, 0.78},
			balloonAColor:  [3]float64{0.94, 0.64, 0.72},
			balloonBColor:  [3]float64{0.58, 0.80, 0.93},
			balloonCColor:  [3]float64{0.72, 0.89, 0.74},
			foilColor:      [3]float64{0.92, 0.76, 0.42},
			signColor:      [3]float64{0.85, 0.74, 0.48},
			glowColor:      [3]float64{0.98, 0.91, 0.72},
			glowEmissive:   [3]float64{2.2, 1.8, 1.0},
			balloonLitGain: 0.0,
		}
	case mblctStyleFestival:
		return mblctPalette{
			bodyColor:      [3]float64{0.14, 0.20, 0.28},
			bodyRough:      0.42,
			bodyMetal:      0.24,
			trimColor:      [3]float64{0.78, 0.81, 0.85},
			trimRough:      0.22,
			trimMetal:      0.92,
			wheelColor:     [3]float64{0.10, 0.10, 0.12},
			tankColor:      [3]float64{0.14, 0.52, 0.56},
			canopyAColor:   [3]float64{0.13, 0.16, 0.25},
			canopyBColor:   [3]float64{0.92, 0.32, 0.52},
			tetherColor:    [3]float64{0.82, 0.85, 0.90},
			balloonAColor:  [3]float64{0.94, 0.22, 0.54},
			balloonBColor:  [3]float64{0.16, 0.82, 0.92},
			balloonCColor:  [3]float64{0.98, 0.76, 0.16},
			foilColor:      [3]float64{0.86, 0.88, 0.94},
			signColor:      [3]float64{0.18, 0.22, 0.30},
			glowColor:      [3]float64{0.40, 0.92, 1.00},
			glowEmissive:   [3]float64{1.2, 2.5, 3.0},
			balloonLitGain: 0.75,
		}
	default: // carnival
		return mblctPalette{
			bodyColor:      [3]float64{0.72, 0.14, 0.14},
			bodyRough:      0.54,
			bodyMetal:      0.04,
			trimColor:      [3]float64{0.82, 0.65, 0.26},
			trimRough:      0.26,
			trimMetal:      0.88,
			wheelColor:     [3]float64{0.12, 0.11, 0.11},
			tankColor:      [3]float64{0.16, 0.45, 0.58},
			canopyAColor:   [3]float64{0.84, 0.15, 0.15},
			canopyBColor:   [3]float64{0.96, 0.93, 0.85},
			tetherColor:    [3]float64{0.92, 0.90, 0.84},
			balloonAColor:  [3]float64{0.90, 0.16, 0.18},
			balloonBColor:  [3]float64{0.96, 0.78, 0.14},
			balloonCColor:  [3]float64{0.16, 0.48, 0.88},
			foilColor:      [3]float64{0.94, 0.74, 0.22},
			signColor:      [3]float64{0.95, 0.84, 0.32},
			glowColor:      [3]float64{1.00, 0.94, 0.76},
			glowEmissive:   [3]float64{2.6, 2.2, 1.2},
			balloonLitGain: 0.0,
		}
	}
}

func mblctBuild(opts mblctOptions) (*scenemodel.Built, mblctReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mblctDefaultStyle
	}
	if !mblctValidStyle(style) {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: unsupported style %q", opts.Style)
	}
	w := opts.Width
	if w == 0 {
		w = mblctDefaultWidth
	}
	if !mblctValidRange(w, mblctMinWidth, mblctMaxWidth) {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: invalid width %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = mblctDefaultDepth
	}
	if !mblctValidRange(d, mblctMinDepth, mblctMaxDepth) {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: invalid depth %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = mblctDefaultHeight
	}
	if !mblctValidRange(h, mblctMinHeight, mblctMaxHeight) {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: invalid height %v", opts.Height)
	}
	balloons := opts.Balloons
	if balloons == 0 {
		balloons = mblctDefaultBalloons
	}
	if balloons < mblctMinBalloons || balloons > mblctMaxBalloons {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: invalid balloons %d", opts.Balloons)
	}

	rng := mblctNewRNG(opts.Seed)
	b := mblctNewBuckets()

	switch style {
	case mblctStyleCarnival:
		mblctBuildCarnival(b, rng, w, d, h, balloons, opts.Lit)
	case mblctStylePark:
		mblctBuildPark(b, rng, w, d, h, balloons, opts.Lit)
	case mblctStyleFestival:
		mblctBuildFestival(b, rng, w, d, h, balloons, opts.Lit)
	}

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

	pal := mblctPaletteFor(style)
	type mblctSlot struct {
		name      string
		sub       *mblctSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	var glowEmissive math3d.Vec3
	var balAEm, balBEm, balCEm math3d.Vec3
	if opts.Lit {
		glowEmissive = math3d.Vec3{
			X: float32(pal.glowEmissive[0]),
			Y: float32(pal.glowEmissive[1]),
			Z: float32(pal.glowEmissive[2]),
		}
		if pal.balloonLitGain > 0 {
			balAEm = mblctVec3Scaled(pal.balloonAColor, pal.balloonLitGain)
			balBEm = mblctVec3Scaled(pal.balloonBColor, pal.balloonLitGain)
			balCEm = mblctVec3Scaled(pal.balloonCColor, pal.balloonLitGain)
		}
	}

	balloonRough := float32(0.18)
	balloonMetal := float32(0.04)
	if style == mblctStyleFestival {
		balloonRough = 0.14
		balloonMetal = 0.35
	}

	slots := []mblctSlot{
		{name: "ballooncart_body", sub: b.body, color: pal.bodyColor, roughness: pal.bodyRough, metallic: pal.bodyMetal},
		{name: "ballooncart_trim", sub: b.trim, color: pal.trimColor, roughness: pal.trimRough, metallic: pal.trimMetal},
		{name: "ballooncart_wheel", sub: b.wheel, color: pal.wheelColor, roughness: 0.84, metallic: 0.08},
		{name: "ballooncart_tank", sub: b.tank, color: pal.tankColor, roughness: 0.28, metallic: 0.78},
		{name: "ballooncart_canopy_a", sub: b.canopyA, color: pal.canopyAColor, roughness: 0.78, metallic: 0.0},
		{name: "ballooncart_canopy_b", sub: b.canopyB, color: pal.canopyBColor, roughness: 0.78, metallic: 0.0},
		{name: "ballooncart_string", sub: b.tether, color: pal.tetherColor, roughness: 0.86, metallic: 0.0},
		{name: "ballooncart_balloon_a", sub: b.balloonA, color: pal.balloonAColor, roughness: balloonRough, metallic: balloonMetal, emissive: balAEm},
		{name: "ballooncart_balloon_b", sub: b.balloonB, color: pal.balloonBColor, roughness: balloonRough, metallic: balloonMetal, emissive: balBEm},
		{name: "ballooncart_balloon_c", sub: b.balloonC, color: pal.balloonCColor, roughness: balloonRough, metallic: balloonMetal, emissive: balCEm},
		{name: "ballooncart_balloon_foil", sub: b.balloonFoil, color: pal.foilColor, roughness: 0.16, metallic: 0.90},
		{name: "ballooncart_sign", sub: b.sign, color: pal.signColor, roughness: 0.52, metallic: 0.12},
		{name: "ballooncart_glow", sub: b.glow, color: pal.glowColor, roughness: 0.20, metallic: 0.05, emissive: glowEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ballooncart")
	if err := root.AddChild(node); err != nil {
		return nil, mblctReport{}, fmt.Errorf("gen mesh ballooncart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ballooncart": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ballooncart",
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

	rep := mblctReport{
		Style:     style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Balloons:  balloons,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mblctCleanVec3(bMin),
		BoundsMax: mblctCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblctWriteGLB(outPath string, opts mblctOptions) (mblctReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblctReport{}, errors.New("gen mesh ballooncart: output path is required")
	}
	built, rep, err := mblctBuild(opts)
	if err != nil {
		return mblctReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblctReport{}, fmt.Errorf("gen mesh ballooncart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblctReport{}, fmt.Errorf("gen mesh ballooncart: mkdir: %w", err)
	}
	if err := mblctWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblctReport{}, fmt.Errorf("gen mesh ballooncart: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mblctWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-ballooncart-*.tmp")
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

func mblctVec3Scaled(c [3]float64, gain float32) math3d.Vec3 {
	return math3d.Vec3{
		X: float32(c[0]) * gain,
		Y: float32(c[1]) * gain,
		Z: float32(c[2]) * gain,
	}
}

func mblctCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Style 1: Carnival Pushcart
// ---------------------------------------------------------------------------

func mblctBuildCarnival(b *mblctBuckets, rng *mblctRNG, w, d, h float64, balloons int, lit bool) {
	wheelR := math.Min(0.28, d*0.33)
	chassisY := wheelR + 0.04
	counterY := math.Min(0.94, h*0.44)
	if counterY < chassisY+0.36 {
		counterY = chassisY + 0.36
	}
	bodyH := counterY - chassisY
	bodyW := w * 0.80
	bodyD := d * 0.88
	bodyCX := -w * 0.06

	// Large spoked wheels on the right-side axle (+X) and resting legs on the left (-X).
	axleX := bodyCX + bodyW*0.30
	wheelZ := bodyD*0.5 + 0.055
	mblctAddSpokedWheel(b, axleX, wheelR, wheelZ, wheelR, 0.042, 10)
	mblctAddSpokedWheel(b, axleX, wheelR, -wheelZ, wheelR, 0.042, 10)
	mblctAddCylinder(b.trim, axleX, wheelR, 0, 0.018, 0.018, wheelZ*2+0.09, 10, 2)

	// Resting legs with rubber feet on the -X side.
	legX := bodyCX - bodyW*0.36
	legZ := bodyD * 0.38
	for _, s := range []float64{-1, 1} {
		mblctAddBox(b.trim, legX, chassisY*0.5+0.02, s*legZ, 0.042, chassisY-0.04, 0.042)
		mblctAddCylinder(b.wheel, legX, 0, s*legZ, 0.032, 0.028, 0.04, 10, 1)
	}
	mblctAddBox(b.trim, legX, 0.14, 0, 0.03, 0.03, legZ*2)

	// Chassis base frame & painted wooden cart box.
	mblctAddBox(b.trim, bodyCX, chassisY, 0, bodyW+0.04, 0.045, bodyD+0.04)
	mblctAddBox(b.body, bodyCX, chassisY+bodyH*0.5, 0, bodyW, bodyH, bodyD)

	// Decorative recessed panel frames on front (+Z) and back (-Z).
	panelCols := 3
	if bodyW < 0.85 {
		panelCols = 2
	}
	panelW := (bodyW - 0.14) / float64(panelCols)
	for _, side := range []float64{-1, 1} {
		pz := side * (bodyD*0.5 + 0.008)
		for i := 0; i < panelCols; i++ {
			px := bodyCX - bodyW*0.5 + 0.07 + (float64(i)+0.5)*panelW
			pw := panelW - 0.05
			ph := bodyH - 0.14
			py := chassisY + bodyH*0.5
			mblctAddBox(b.trim, px, py+ph*0.5, pz, pw, 0.022, 0.018)
			mblctAddBox(b.trim, px, py-ph*0.5, pz, pw, 0.022, 0.018)
			mblctAddBox(b.trim, px-pw*0.5, py, pz, 0.022, ph, 0.018)
			mblctAddBox(b.trim, px+pw*0.5, py, pz, 0.022, ph, 0.018)
		}
	}

	// Overhanging counter top with brass trim lip.
	mblctAddBox(b.trim, bodyCX, counterY+0.02, 0, bodyW+0.08, 0.04, bodyD+0.08)
	mblctAddBox(b.body, bodyCX, counterY+0.045, 0, bodyW+0.04, 0.02, bodyD+0.04)

	// Push handle on -X side.
	handleX0 := bodyCX - bodyW*0.5
	handleX1 := handleX0 - 0.24
	for _, s := range []float64{-1, 1} {
		hz := s * bodyD * 0.34
		mblctAddTubeSegment(b.trim,
			math3d.Vec3{X: float32(handleX0), Y: float32(counterY - 0.06), Z: float32(hz)},
			math3d.Vec3{X: float32(handleX1), Y: float32(counterY + 0.08), Z: float32(hz)},
			0.016, 8)
	}
	mblctAddCylinder(b.body, handleX1, counterY+0.08, 0, 0.024, 0.024, bodyD*0.74, 12, 2)
	mblctAddCylinder(b.trim, handleX1, counterY+0.08, bodyD*0.38, 0.028, 0.028, 0.025, 10, 2)
	mblctAddCylinder(b.trim, handleX1, counterY+0.08, -bodyD*0.38, 0.028, 0.028, 0.025, 10, 2)

	// Side helium tank shelf & pressurized cylinder on +X side.
	tankX := bodyCX + bodyW*0.5 + 0.14
	tankBaseY := chassisY + 0.03
	mblctAddBox(b.trim, bodyCX+bodyW*0.5+0.13, chassisY, 0, 0.28, 0.04, 0.30)
	tankR := math.Min(0.11, d*0.14)
	tankH := math.Min(0.95, h*0.44)
	mblctAddHeliumTank(b, tankX, tankBaseY, 0, tankR, tankH)
	// Retaining straps from cart body to tank.
	for _, sy := range []float64{tankBaseY + tankH*0.28, tankBaseY + tankH*0.64} {
		mblctAddBox(b.trim, bodyCX+bodyW*0.5+0.06, sy, 0, 0.14, 0.026, tankR*2+0.03)
		mblctAddRingBand(b.trim, tankX, sy, 0, tankR+0.008, 0.028, 0.012, 16)
	}

	// Canopy corner posts and striped pitched carnival awning.
	canopyEaveY := h - 0.24
	if canopyEaveY < counterY+0.65 {
		canopyEaveY = counterY + 0.65
	}
	canopyPeakY := h
	postHalfX := bodyW*0.5 - 0.04
	postHalfZ := bodyD*0.5 - 0.04
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := bodyCX + sx*postHalfX
			pz := sz * postHalfZ
			mblctAddCylinder(b.trim, px, counterY+0.04, pz, 0.018, 0.018, canopyEaveY-(counterY+0.04), 10, 1)
			mblctAddEllipsoid(b.trim, px, canopyEaveY+0.02, pz, 0.032, 0.032, 0.032, 6, 8)
		}
	}

	// Striped pitched awning canopy.
	canopyW := bodyW + 0.28
	canopyD := bodyD + 0.26
	stripes := 8
	stripeW := canopyW / float64(stripes)
	slopeRun := canopyD * 0.5
	slopeRise := canopyPeakY - canopyEaveY
	slopeLen := math.Hypot(slopeRun, slopeRise)
	slopeAng := math.Atan2(slopeRise, slopeRun)
	for i := 0; i < stripes; i++ {
		sx := bodyCX - canopyW*0.5 + (float64(i)+0.5)*stripeW
		sm := b.canopyA
		if i%2 == 1 {
			sm = b.canopyB
		}
		// Front and back roof slopes.
		mblctAddRotBox(sm, sx, (canopyEaveY+canopyPeakY)*0.5, slopeRun*0.5, stripeW+0.002, 0.028, slopeLen+0.02, slopeAng, 0, 0)
		mblctAddRotBox(sm, sx, (canopyEaveY+canopyPeakY)*0.5, -slopeRun*0.5, stripeW+0.002, 0.028, slopeLen+0.02, -slopeAng, 0, 0)
		// Scalloped valance flaps along front and back eaves.
		mblctAddBox(sm, sx, canopyEaveY-0.065, canopyD*0.5, stripeW*0.92, 0.13, 0.016)
		mblctAddBox(sm, sx, canopyEaveY-0.065, -canopyD*0.5, stripeW*0.92, 0.13, 0.016)
	}
	// Side gable end triangles & valance flaps.
	for _, side := range []float64{-1, 1} {
		gx := bodyCX + side*(canopyW*0.5)
		p0 := math3d.Vec3{X: float32(gx), Y: float32(canopyEaveY), Z: float32(-canopyD * 0.5)}
		p1 := math3d.Vec3{X: float32(gx), Y: float32(canopyEaveY), Z: float32(canopyD * 0.5)}
		p2 := math3d.Vec3{X: float32(gx), Y: float32(canopyPeakY), Z: 0}
		if side > 0 {
			mblctAddTri(b.canopyB, p0, p2, p1, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0})
		} else {
			mblctAddTri(b.canopyB, p1, p2, p0, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0})
		}
		mblctAddBox(b.canopyA, gx, canopyEaveY-0.055, 0, 0.016, 0.11, canopyD)
	}
	// Ridge bar.
	mblctAddCylinder(b.trim, bodyCX, canopyPeakY+0.015, 0, 0.018, 0.018, canopyW+0.04, 10, 0)

	// Front marquee sign header & glowing marquee bulbs.
	signW := bodyW * 0.72
	signH := 0.17
	signY := canopyEaveY + 0.07
	signZ := canopyD*0.5 + 0.025
	mblctAddBox(b.trim, bodyCX, signY, signZ-0.01, signW+0.04, signH+0.04, 0.025)
	mblctAddBox(b.sign, bodyCX, signY, signZ+0.008, signW, signH, 0.016)
	bulbCount := 7
	for i := 0; i < bulbCount; i++ {
		bx := bodyCX - signW*0.44 + signW*0.88*float64(i)/float64(bulbCount-1)
		mblctAddEllipsoid(b.glow, bx, signY+signH*0.52, signZ+0.022, 0.016, 0.016, 0.016, 5, 8)
		mblctAddEllipsoid(b.glow, bx, signY-signH*0.52, signZ+0.022, 0.016, 0.016, 0.016, 5, 8)
	}

	// Festive bunting pennants along the front eave.
	mblctAddBuntingRow(b, bodyCX-bodyW*0.46, bodyCX+bodyW*0.46, canopyEaveY-0.14, bodyD*0.5+0.015, 7)

	// Floating rainbow balloon bouquet tethered to brass tie ring near the helium tank.
	anchor := math3d.Vec3{X: float32(tankX - 0.02), Y: float32(counterY + 0.20), Z: 0}
	mblctAddRingBand(b.trim, float64(anchor.X), float64(anchor.Y), float64(anchor.Z), 0.04, 0.014, 0.01, 12)
	mblctAddBalloonCluster(b, rng, anchor, h+0.38, balloons, mblctStyleCarnival, lit)
}

// ---------------------------------------------------------------------------
// Style 2: Vintage Victorian Park Vendor Trolley
// ---------------------------------------------------------------------------

func mblctBuildPark(b *mblctBuckets, rng *mblctRNG, w, d, h float64, balloons int, lit bool) {
	wheelR := math.Min(0.30, d*0.36)
	chassisY := wheelR + 0.03
	counterY := math.Min(0.92, h*0.42)
	if counterY < chassisY+0.34 {
		counterY = chassisY + 0.34
	}
	bodyH := counterY - chassisY
	bodyW := w * 0.76
	bodyD := d * 0.84
	bodyCX := -w * 0.04

	// Tall slender Victorian spoked wheels on +X axle and scroll feet on -X side.
	axleX := bodyCX + bodyW*0.28
	wheelZ := bodyD*0.5 + 0.055
	mblctAddSpokedWheel(b, axleX, wheelR, wheelZ, wheelR, 0.034, 12)
	mblctAddSpokedWheel(b, axleX, wheelR, -wheelZ, wheelR, 0.034, 12)
	mblctAddCylinder(b.trim, axleX, wheelR, 0, 0.016, 0.016, wheelZ*2+0.08, 10, 2)

	// Ornate curved iron front legs on -X side.
	legX := bodyCX - bodyW*0.34
	legZ := bodyD * 0.36
	for _, s := range []float64{-1, 1} {
		mblctAddTubeSegment(b.trim,
			math3d.Vec3{X: float32(legX), Y: float32(chassisY), Z: float32(s * legZ)},
			math3d.Vec3{X: float32(legX - 0.04), Y: 0.03, Z: float32(s * legZ)},
			0.016, 8)
		mblctAddCylinder(b.wheel, legX-0.04, 0, s*legZ, 0.028, 0.024, 0.032, 10, 1)
		// Undercarriage scrollwork C-arch between leg and axle.
		mblctAddScrollArch(b.trim, (legX+axleX)*0.5, chassisY-0.09, s*legZ, (axleX-legX)*0.34, 0.075, 0.011, 10)
	}

	// Waisted Victorian wooden trolley cabinet & decorative molding.
	mblctAddBox(b.trim, bodyCX, chassisY, 0, bodyW+0.05, 0.036, bodyD+0.05)
	mblctAddBox(b.body, bodyCX, chassisY+bodyH*0.5, 0, bodyW, bodyH, bodyD)
	mblctAddBox(b.trim, bodyCX, counterY+0.02, 0, bodyW+0.09, 0.036, bodyD+0.09)

	// Ornate iron scrollwork rails along front and back of counter.
	for _, side := range []float64{-1, 1} {
		rz := side * (bodyD*0.5 + 0.018)
		mblctAddBox(b.trim, bodyCX, counterY+0.13, rz, bodyW*0.92, 0.016, 0.016)
		for i := 0; i < 4; i++ {
			sx := bodyCX - bodyW*0.36 + bodyW*0.72*float64(i)/3.0
			mblctAddScrollArch(b.trim, sx, counterY+0.08, rz, 0.065, 0.055, 0.009, 8)
		}
	}

	// Curved Victorian push handle on -X side.
	hx0 := bodyCX - bodyW*0.5
	hx1 := hx0 - 0.25
	for _, s := range []float64{-1, 1} {
		hz := s * bodyD * 0.34
		mblctAddTubeSegment(b.trim,
			math3d.Vec3{X: float32(hx0), Y: float32(counterY - 0.02), Z: float32(hz)},
			math3d.Vec3{X: float32(hx1), Y: float32(counterY + 0.11), Z: float32(hz)},
			0.014, 8)
		mblctAddScrollArch(b.trim, (hx0+hx1)*0.5, counterY+0.02, hz, 0.07, 0.05, 0.008, 8)
	}
	mblctAddCylinder(b.body, hx1, counterY+0.11, 0, 0.022, 0.022, bodyD*0.72, 12, 2)

	// Vintage brass-bound coin box on the counter.
	coinX := bodyCX - bodyW*0.24
	coinZ := bodyD * 0.18
	mblctAddBox(b.body, coinX, counterY+0.09, coinZ, 0.20, 0.11, 0.14)
	mblctAddBox(b.trim, coinX, counterY+0.148, coinZ, 0.21, 0.014, 0.15)
	mblctAddBox(b.trim, coinX, counterY+0.158, coinZ, 0.05, 0.008, 0.012) // coin slot plate
	mblctAddBox(b.trim, coinX, counterY+0.095, coinZ+0.075, 0.032, 0.042, 0.012)

	// Compact brass-toned helium tank in rear-right wrought iron ring cradle.
	tankX := bodyCX + bodyW*0.5 + 0.13
	tankR := math.Min(0.10, d*0.13)
	tankH := math.Min(0.88, h*0.40)
	mblctAddBox(b.trim, bodyCX+bodyW*0.5+0.12, chassisY, 0, 0.24, 0.036, 0.24)
	mblctAddHeliumTank(b, tankX, chassisY+0.02, 0, tankR, tankH)
	mblctAddRingBand(b.trim, tankX, chassisY+tankH*0.55, 0, tankR+0.01, 0.022, 0.012, 16)
	mblctAddBox(b.trim, bodyCX+bodyW*0.5+0.04, chassisY+tankH*0.55, 0, 0.08, 0.022, 0.022)

	// Central Victorian umbrella parasol rising from the cart center.
	poleX := bodyCX + 0.04
	poleZ := -0.02
	poleTopY := h
	eaveY := h - 0.30
	if eaveY < counterY+0.70 {
		eaveY = counterY + 0.70
	}
	mblctAddCylinder(b.trim, poleX, counterY+0.03, poleZ, 0.022, 0.019, poleTopY-(counterY+0.03), 12, 1)
	// Decorative finial tip at parasol apex.
	mblctAddCylinder(b.trim, poleX, poleTopY, poleZ, 0.024, 0.005, 0.09, 10, 1)
	mblctAddEllipsoid(b.trim, poleX, poleTopY+0.09, poleZ, 0.022, 0.022, 0.022, 6, 8)

	// 8-gore alternating pastel/cream umbrella parasol canopy.
	parasolR := math.Max(w, d) * 0.62
	gores := 8
	apex := math3d.Vec3{X: float32(poleX), Y: float32(poleTopY), Z: float32(poleZ)}
	for i := 0; i < gores; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(gores)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(gores)
		am := 0.5 * (a0 + a1)
		p0 := math3d.Vec3{X: float32(poleX + parasolR*math.Cos(a0)), Y: float32(eaveY), Z: float32(poleZ + parasolR*math.Sin(a0))}
		p1 := math3d.Vec3{X: float32(poleX + parasolR*math.Cos(a1)), Y: float32(eaveY), Z: float32(poleZ + parasolR*math.Sin(a1))}
		midR := parasolR * 0.56
		midY := eaveY + (poleTopY-eaveY)*0.58
		pm0 := math3d.Vec3{X: float32(poleX + midR*math.Cos(a0)), Y: float32(midY), Z: float32(poleZ + midR*math.Sin(a0))}
		pm1 := math3d.Vec3{X: float32(poleX + midR*math.Cos(a1)), Y: float32(midY), Z: float32(poleZ + midR*math.Sin(a1))}
		sm := b.canopyA
		if i%2 == 1 {
			sm = b.canopyB
		}
		// Upper & lower curved gore panels (double-sided for clean underside viewing).
		mblctAddTri(sm, apex, pm1, pm0, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0, Y: 0.5})
		mblctAddTri(sm, apex, pm0, pm1, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5})
		mblctAddQuad(sm, pm0, pm1, p1, p0,
			math3d.Vec2{X: 0, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		mblctAddQuad(sm, pm1, pm0, p0, p1,
			math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		// Interior rib strut.
		mblctAddTubeSegment(b.trim,
			math3d.Vec3{X: float32(poleX), Y: float32(eaveY - 0.06), Z: float32(poleZ)},
			math3d.Vec3{X: float32(poleX + parasolR*0.72*math.Cos(a0)), Y: float32(midY - 0.02), Z: float32(poleZ + parasolR*0.72*math.Sin(a0))},
			0.008, 6)
		// Fringe tassel drop at gore midpoint.
		fx := poleX + parasolR*0.97*math.Cos(am)
		fz := poleZ + parasolR*0.97*math.Sin(am)
		mblctAddBox(b.sign, fx, eaveY-0.045, fz, 0.025, 0.09, 0.025)
	}

	// Vintage hanging brass lantern & park vendor plaque on the parasol pole.
	lanternX := poleX - 0.24
	lanternY := eaveY - 0.16
	mblctAddTubeSegment(b.trim,
		math3d.Vec3{X: float32(poleX), Y: float32(eaveY - 0.04), Z: float32(poleZ)},
		math3d.Vec3{X: float32(lanternX), Y: float32(eaveY - 0.04), Z: float32(poleZ)},
		0.011, 8)
	mblctAddCylinder(b.trim, lanternX, lanternY+0.06, poleZ, 0.055, 0.018, 0.05, 8, 1)
	mblctAddCylinder(b.glow, lanternX, lanternY-0.04, poleZ, 0.042, 0.046, 0.10, 8, 1)
	mblctAddCylinder(b.trim, lanternX, lanternY-0.06, poleZ, 0.048, 0.048, 0.02, 8, 1)

	// Small brass plaque on front of cabinet.
	mblctAddBox(b.sign, bodyCX, chassisY+bodyH*0.56, bodyD*0.5+0.012, bodyW*0.50, 0.15, 0.016)

	// Pastel latex + metallic star & heart foil balloon cluster.
	anchor := math3d.Vec3{X: float32(tankX - 0.02), Y: float32(counterY + 0.16), Z: float32(poleZ)}
	mblctAddRingBand(b.trim, float64(anchor.X), float64(anchor.Y), float64(anchor.Z), 0.036, 0.014, 0.01, 12)
	mblctAddBalloonCluster(b, rng, anchor, h+0.34, balloons, mblctStylePark, lit)
}

// ---------------------------------------------------------------------------
// Style 3: Modern Street-Festival Kiosk Cart
// ---------------------------------------------------------------------------

func mblctBuildFestival(b *mblctBuckets, rng *mblctRNG, w, d, h float64, balloons int, lit bool) {
	wheelR := math.Min(0.16, d*0.20)
	chassisY := wheelR*2 + 0.02
	counterY := math.Min(0.96, h*0.44)
	if counterY < chassisY+0.42 {
		counterY = chassisY + 0.42
	}
	bodyH := counterY - chassisY
	bodyW := w * 0.90
	bodyD := d * 0.90

	// Four modern caster/kiosk wheels with fork housings.
	wx := bodyW*0.5 - 0.12
	wz := bodyD*0.5 - 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mblctAddSpokedWheel(b, sx*wx, wheelR, sz*wz, wheelR, 0.05, 6)
			mblctAddBox(b.trim, sx*wx, wheelR*1.65, sz*wz, 0.065, wheelR*0.8, 0.085)
		}
	}

	// Sleek kiosk counter body with chrome corner bumpers & under-lip LED strip.
	mblctAddBox(b.trim, 0, chassisY, 0, bodyW+0.04, 0.04, bodyD+0.04)
	mblctAddBox(b.body, 0, chassisY+bodyH*0.5, 0, bodyW, bodyH, bodyD)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mblctAddBox(b.trim, sx*bodyW*0.5, chassisY+bodyH*0.5, sz*bodyD*0.5, 0.036, bodyH+0.02, 0.036)
		}
	}
	// Countertop + glowing LED accent bar tucked along front lip.
	mblctAddBox(b.trim, 0, counterY+0.022, 0, bodyW+0.08, 0.044, bodyD+0.08)
	mblctAddBox(b.glow, 0, counterY-0.015, bodyD*0.5+0.014, bodyW*0.88, 0.022, 0.016)
	mblctAddBox(b.sign, 0, chassisY+bodyH*0.52, bodyD*0.5+0.012, bodyW*0.72, bodyH*0.48, 0.016)

	// Twin pressurized helium tanks in a dedicated rear/right brushed-metal rack.
	tankR := math.Min(0.095, d*0.12)
	tankH := math.Min(0.92, h*0.42)
	rackX := bodyW*0.5 + tankR + 0.04
	mblctAddBox(b.trim, rackX, chassisY, 0, tankR*2.4, 0.04, tankR*4.8)
	for _, sz := range []float64{-1, 1} {
		tz := sz * (tankR + 0.02)
		mblctAddHeliumTank(b, rackX, chassisY+0.02, tz, tankR, tankH)
		mblctAddRingBand(b.trim, rackX, chassisY+tankH*0.58, tz, tankR+0.008, 0.026, 0.012, 16)
	}
	mblctAddBox(b.trim, bodyW*0.5+0.03, chassisY+tankH*0.58, 0, 0.06, 0.026, tankR*4.6)

	// Compact counter POS / payment terminal on the left side.
	mblctAddBox(b.trim, -bodyW*0.30, counterY+0.075, bodyD*0.16, 0.14, 0.06, 0.12)
	mblctAddRotBox(b.glow, -bodyW*0.30, counterY+0.14, bodyD*0.15, 0.16, 0.11, 0.018, -0.35, 0, 0)

	// Modern twin upright posts supporting a cantilevered canopy & LED lightbox sign header.
	canopyY := h - 0.18
	if canopyY < counterY+0.75 {
		canopyY = counterY + 0.75
	}
	postX := bodyW*0.5 - 0.06
	postZ := -bodyD*0.5 + 0.07
	for _, sx := range []float64{-1, 1} {
		mblctAddBox(b.trim, sx*postX, (counterY+canopyY)*0.5, postZ, 0.048, canopyY-counterY, 0.048)
		// Forward cantilever arms.
		mblctAddBox(b.trim, sx*postX, canopyY-0.03, 0, 0.042, 0.042, bodyD+0.18)
	}

	// Dual-tone modern flat festival awning canopy.
	canopyW := bodyW + 0.22
	canopyD := bodyD + 0.24
	mblctAddBox(b.canopyA, 0, canopyY, 0, canopyW, 0.048, canopyD)
	mblctAddBox(b.canopyB, 0, canopyY-0.03, canopyD*0.5-0.03, canopyW+0.02, 0.055, 0.07)
	mblctAddBox(b.canopyB, 0, canopyY+0.03, 0, canopyW*0.86, 0.02, canopyD*0.82)

	// Elevated LED-lit sign header lightbox above the front canopy edge.
	headerW := bodyW * 0.86
	headerH := 0.22
	headerY := canopyY + 0.15
	headerZ := canopyD*0.5 - 0.05
	mblctAddBox(b.trim, 0, headerY, headerZ, headerW+0.05, headerH+0.05, 0.07)
	mblctAddBox(b.sign, 0, headerY, headerZ+0.024, headerW, headerH, 0.028)
	// Illuminated LED lightbox border & header face bars.
	mblctAddBox(b.glow, 0, headerY+headerH*0.34, headerZ+0.042, headerW*0.92, 0.032, 0.014)
	mblctAddBox(b.glow, 0, headerY-headerH*0.34, headerZ+0.042, headerW*0.92, 0.032, 0.014)
	mblctAddBox(b.glow, 0, headerY, headerZ+0.042, headerW*0.64, 0.052, 0.014)

	// Clustered metallic & glowing LED balloon bouquet rising from twin-tank tether rail.
	anchor := math3d.Vec3{X: float32(rackX - 0.04), Y: float32(counterY + 0.24), Z: 0}
	mblctAddCylinder(b.trim, float64(anchor.X), float64(anchor.Y), 0, 0.016, 0.016, tankR*3.2, 10, 2)
	mblctAddBalloonCluster(b, rng, anchor, h+0.44, balloons, mblctStyleFestival, lit)
}

// ---------------------------------------------------------------------------
// Shared Assemblies: Spoked Wheel, Helium Tank, Bunting, Balloon Cluster
// ---------------------------------------------------------------------------

func mblctAddSpokedWheel(b *mblctBuckets, cx, cy, cz, radius, width float64, spokes int) {
	tireTube := math.Max(0.018, radius*0.11)
	rimR := radius - tireTube
	// Rubber tire torus oriented in XY plane (axis along Z).
	mblctAddTorusZ(b.wheel, cx, cy, cz, rimR, tireTube, 20, 8)
	// Inner metallic rim band.
	mblctAddRingBandZ(b.trim, cx, cy, cz, rimR-tireTube*0.75, width*0.72, 0.014, 18)
	// Central hub + brass cap.
	mblctAddCylinder(b.trim, cx, cy, cz, radius*0.16, radius*0.16, width*1.15, 12, 2)
	// Radial spokes.
	if spokes < 4 {
		spokes = 4
	}
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		p0 := math3d.Vec3{X: float32(cx + radius*0.12*math.Cos(ang)), Y: float32(cy + radius*0.12*math.Sin(ang)), Z: float32(cz)}
		p1 := math3d.Vec3{X: float32(cx + (rimR-tireTube*0.7)*math.Cos(ang)), Y: float32(cy + (rimR-tireTube*0.7)*math.Sin(ang)), Z: float32(cz)}
		mblctAddTubeSegment(b.trim, p0, p1, math.Max(0.006, radius*0.025), 6)
	}
}

func mblctAddHeliumTank(b *mblctBuckets, cx, baseY, cz, radius, height float64) {
	bodyH := height * 0.78
	domeH := height * 0.14
	// Pressurized cylinder body & foot ring.
	mblctAddCylinder(b.trim, cx, baseY, cz, radius*1.02, radius*1.02, 0.025, 16, 1)
	mblctAddCylinder(b.tank, cx, baseY+0.02, cz, radius, radius, bodyH, 18, 1)
	// Domed shoulder.
	mblctAddEllipsoid(b.tank, cx, baseY+0.02+bodyH, cz, radius, domeH, radius, 6, 16)
	// Brass neck collar & valve stem.
	neckY := baseY + 0.02 + bodyH + domeH*0.85
	mblctAddCylinder(b.trim, cx, neckY, cz, radius*0.30, radius*0.26, 0.07, 12, 1)
	// Handwheel valve on top.
	wheelY := neckY + 0.095
	mblctAddCylinder(b.trim, cx, neckY+0.06, cz, 0.012, 0.012, 0.04, 8, 1)
	mblctAddRingBand(b.trim, cx, wheelY, cz, radius*0.42, 0.016, 0.012, 14)
	mblctAddBox(b.trim, cx, wheelY, cz, radius*0.82, 0.012, 0.014)
	mblctAddBox(b.trim, cx, wheelY, cz, 0.014, 0.012, radius*0.82)
	// Pressure regulator block, circular gauge dial, and brass filler nozzle.
	regY := neckY + 0.035
	mblctAddBox(b.trim, cx+radius*0.48, regY, cz, 0.055, 0.042, 0.042)
	mblctAddCylinder(b.sign, cx+radius*0.56, regY+0.035, cz+0.02, 0.028, 0.028, 0.018, 12, 2)
	mblctAddTubeSegment(b.trim,
		math3d.Vec3{X: float32(cx + radius*0.65), Y: float32(regY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + radius*1.05), Y: float32(regY + 0.03), Z: float32(cz)},
		0.009, 8)
}

func mblctAddBuntingRow(b *mblctBuckets, x0, x1, y, z float64, count int) {
	if count < 2 {
		count = 2
	}
	mblctAddTubeSegment(b.tether,
		math3d.Vec3{X: float32(x0), Y: float32(y + 0.03), Z: float32(z)},
		math3d.Vec3{X: float32(x1), Y: float32(y + 0.03), Z: float32(z)},
		0.004, 6)
	step := (x1 - x0) / float64(count)
	for i := 0; i < count; i++ {
		px0 := x0 + float64(i)*step + step*0.08
		px1 := x0 + float64(i+1)*step - step*0.08
		pm := 0.5 * (px0 + px1)
		sm := b.sign
		switch i % 3 {
		case 0:
			sm = b.balloonA
		case 1:
			sm = b.balloonB
		default:
			sm = b.balloonC
		}
		pL := math3d.Vec3{X: float32(px0), Y: float32(y + 0.028), Z: float32(z)}
		pR := math3d.Vec3{X: float32(px1), Y: float32(y + 0.028), Z: float32(z)}
		pTip := math3d.Vec3{X: float32(pm), Y: float32(y - 0.085), Z: float32(z + 0.012)}
		mblctAddTri(sm, pL, pTip, pR, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 1, Y: 1})
		mblctAddTri(sm, pR, pTip, pL, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 0, Y: 1})
	}
}

func mblctAddBalloonCluster(b *mblctBuckets, rng *mblctRNG, anchor math3d.Vec3, clusterCenterY float64, count int, style string, lit bool) {
	// Golden-angle dome bouquet packing so balloons spread organically without clumping.
	golden := math.Pi * (3.0 - math.Sqrt(5.0))
	spreadR := 0.24 + 0.018*math.Sqrt(float64(count))
	if spreadR > 0.58 {
		spreadR = 0.58
	}
	verticalSpan := 0.28 + 0.03*math.Sqrt(float64(count))
	if verticalSpan > 0.65 {
		verticalSpan = 0.65
	}

	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		layerR := spreadR * math.Sqrt(t) * rng.rangeF(0.86, 1.14)
		ang := float64(i)*golden + rng.rangeF(-0.18, 0.18)
		// Dome shape: center balloons rise highest, outer balloons fan slightly lower.
		domeY := clusterCenterY + verticalSpan*(1.0-0.65*t) + rng.rangeF(-0.07, 0.09)
		bx := float64(anchor.X) + layerR*math.Cos(ang)
		bz := float64(anchor.Z) + layerR*math.Sin(ang)

		// Natural outward tilt away from the cluster axis.
		tiltX := math.Atan2(bz-float64(anchor.Z), domeY-float64(anchor.Y)) * 0.45
		tiltZ := -math.Atan2(bx-float64(anchor.X), domeY-float64(anchor.Y)) * 0.45

		rad := rng.rangeF(0.105, 0.135)
		// Choose balloon bucket & shape by style.
		var sm *mblctSubmesh
		shape := 0 // 0=latex, 1=star foil, 2=heart foil
		switch style {
		case mblctStylePark:
			switch i % 5 {
			case 0:
				sm = b.balloonA
			case 1:
				sm = b.balloonB
			case 2:
				sm = b.balloonC
			case 3:
				sm = b.balloonFoil
				shape = 1 // star foil
			default:
				sm = b.balloonFoil
				shape = 2 // heart foil
			}
		case mblctStyleFestival:
			if i%5 == 0 {
				sm = b.balloonFoil
				shape = 1
			} else if lit && i%4 == 1 {
				sm = b.glow
				shape = 0
			} else {
				switch i % 3 {
				case 0:
					sm = b.balloonA
				case 1:
					sm = b.balloonB
				default:
					sm = b.balloonC
				}
			}
		default: // carnival
			if i%7 == 6 {
				sm = b.balloonFoil
				shape = 1
			} else {
				switch i % 3 {
				case 0:
					sm = b.balloonA
				case 1:
					sm = b.balloonB
				default:
					sm = b.balloonC
				}
			}
		}

		var knot math3d.Vec3
		switch shape {
		case 1:
			knot = mblctAddStarBalloon(sm, bx, domeY, bz, rad*1.22, ang+math.Pi*0.5)
		case 2:
			knot = mblctAddHeartBalloon(sm, bx, domeY, bz, rad*1.12, ang+math.Pi*0.5)
		default:
			knot = mblctAddLatexBalloon(sm, bx, domeY, bz, rad, rad*1.22, tiltX, tiltZ)
		}

		// Taut braided tether string from balloon knot down to anchor ring with subtle mid-bow.
		mblctAddTetherString(b.tether, anchor, knot, 0.0036)
	}
}

func mblctAddTetherString(sm *mblctSubmesh, p0, p1 math3d.Vec3, radius float64) {
	// Two-segment gently curved tether string.
	mid := math3d.Vec3{
		X: (p0.X+p1.X)*0.5 + (p1.X-p0.X)*0.06,
		Y: (p0.Y + p1.Y) * 0.5,
		Z: (p0.Z+p1.Z)*0.5 + (p1.Z-p0.Z)*0.06,
	}
	mblctAddTubeSegment(sm, p0, mid, radius, 5)
	mblctAddTubeSegment(sm, mid, p1, radius, 5)
}

// mblctAddLatexBalloon builds a plump teardrop latex balloon with a tied bottom knot and returns the knot position.
func mblctAddLatexBalloon(sm *mblctSubmesh, cx, cy, cz, rx, ry, rotX, rotZ float64) math3d.Vec3 {
	latSegs := 8
	lonSegs := 12

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Rotate around Z then X, then translate.
		czR, szR := math.Cos(rotZ), math.Sin(rotZ)
		x1 := lx*czR - ly*szR
		y1 := lx*szR + ly*czR
		z1 := lz
		cxR, sxR := math.Cos(rotX), math.Sin(rotX)
		y2 := y1*cxR - z1*sxR
		z2 := y1*sxR + z1*cxR
		return math3d.Vec3{
			X: float32(cx + x1),
			Y: float32(cy + y2),
			Z: float32(cz + z2),
		}
	}

	pt := func(lat, lon int) math3d.Vec3 {
		phi := math.Pi * float64(lat) / float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		// Plump top, gentle teardrop taper toward bottom pole (cp == -1).
		taper := 1.0 + 0.16*cp
		if cp < -0.5 {
			taper *= 0.86
		}
		lx := rx * taper * sp * math.Cos(theta)
		ly := ry * cp
		lz := rx * taper * sp * math.Sin(theta)
		return xform(lx, ly, lz)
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
				mblctAddTri(sm, p00, p11, p10, u0, u2, u3)
			} else if i == latSegs-1 {
				mblctAddTri(sm, p00, p01, p10, u0, u1, u3)
			} else {
				mblctAddQuad(sm, p00, p01, p11, p10, u0, u1, u2, u3)
			}
		}
	}

	// Small flared rubber knot at bottom pole.
	knotTop := xform(0, -ry*0.98, 0)
	knotBot := xform(0, -ry*1.12, 0)
	mblctAddTubeSegment(sm, knotBot, knotTop, rx*0.14, 6)
	return knotBot
}

// mblctAddStarBalloon builds a puffed 5-pointed metallic star foil balloon.
func mblctAddStarBalloon(sm *mblctSubmesh, cx, cy, cz, radius, yaw float64) math3d.Vec3 {
	pts := 10
	thick := radius * 0.34
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		x := lx*cyaw + lz*syaw
		z := -lx*syaw + lz*cyaw
		return math3d.Vec3{X: float32(cx + x), Y: float32(cy + ly), Z: float32(cz + z)}
	}

	frontCenter := xform(0, 0, thick)
	backCenter := xform(0, 0, -thick)
	rim := make([]math3d.Vec3, pts)
	for i := 0; i < pts; i++ {
		ang := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(pts)
		r := radius
		if i%2 == 1 {
			r = radius * 0.46
		}
		rim[i] = xform(r*math.Cos(ang), r*math.Sin(ang), 0)
	}
	uc := math3d.Vec2{X: 0.5, Y: 0.5}
	for i := 0; i < pts; i++ {
		n := (i + 1) % pts
		u0 := math3d.Vec2{X: float32(i) / float32(pts), Y: 0}
		u1 := math3d.Vec2{X: float32(n) / float32(pts), Y: 0}
		mblctAddTri(sm, frontCenter, rim[i], rim[n], uc, u0, u1)
		mblctAddTri(sm, backCenter, rim[n], rim[i], uc, u1, u0)
	}
	return xform(0, -radius*0.52, 0)
}

// mblctAddHeartBalloon builds a puffed 3D metallic heart foil balloon.
func mblctAddHeartBalloon(sm *mblctSubmesh, cx, cy, cz, radius, yaw float64) math3d.Vec3 {
	segs := 20
	thick := radius * 0.38
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		x := lx*cyaw + lz*syaw
		z := -lx*syaw + lz*cyaw
		return math3d.Vec3{X: float32(cx + x), Y: float32(cy + ly), Z: float32(cz + z)}
	}

	frontCenter := xform(0, 0.08*radius, thick)
	backCenter := xform(0, 0.08*radius, -thick)
	rim := make([]math3d.Vec3, segs)
	scale := radius / 16.0
	for i := 0; i < segs; i++ {
		t := 2.0 * math.Pi * float64(i) / float64(segs)
		st := math.Sin(t)
		hx := 16.0 * st * st * st * scale
		hy := (13.0*math.Cos(t) - 5.0*math.Cos(2*t) - 2.0*math.Cos(3*t) - math.Cos(4*t)) * scale
		rim[i] = xform(hx, hy, 0)
	}
	uc := math3d.Vec2{X: 0.5, Y: 0.5}
	for i := 0; i < segs; i++ {
		n := (i + 1) % segs
		u0 := math3d.Vec2{X: float32(i) / float32(segs), Y: 0}
		u1 := math3d.Vec2{X: float32(n) / float32(segs), Y: 0}
		mblctAddTri(sm, frontCenter, rim[n], rim[i], uc, u1, u0)
		mblctAddTri(sm, backCenter, rim[i], rim[n], uc, u0, u1)
	}
	return xform(0, -17.0*scale, 0)
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

func mblctAddTri(sm *mblctSubmesh, a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	abx, aby, abz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	acx, acy, acz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-10 {
		return
	}
	n := math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, ua, ub, uc)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mblctAddQuad(sm *mblctSubmesh, a, b, c, d math3d.Vec3, ua, ub, uc, ud math3d.Vec2) {
	mblctAddTri(sm, a, b, c, ua, ub, uc)
	mblctAddTri(sm, a, c, d, ua, uc, ud)
}

func mblctAddBox(sm *mblctSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	// +Z, -Z, +X, -X, +Y, -Y
	mblctAddQuad(sm, p001, p101, p111, p011, u00, u10, u11, u01)
	mblctAddQuad(sm, p100, p000, p010, p110, u00, u10, u11, u01)
	mblctAddQuad(sm, p101, p100, p110, p111, u00, u10, u11, u01)
	mblctAddQuad(sm, p000, p001, p011, p010, u00, u10, u11, u01)
	mblctAddQuad(sm, p011, p111, p110, p010, u00, u10, u11, u01)
	mblctAddQuad(sm, p000, p100, p101, p001, u00, u10, u11, u01)
}

func mblctAddRotBox(sm *mblctSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		y1 := ly*crx - lz*srx
		z1 := ly*srx + lz*crx
		x1 := lx
		x2 := x1*cry + z1*sry
		z2 := -x1*sry + z1*cry
		y2 := y1
		x3 := x2*crz - y2*srz
		y3 := x2*srz + y2*crz
		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z2)}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mblctAddQuad(sm, p001, p101, p111, p011, u00, u10, u11, u01)
	mblctAddQuad(sm, p100, p000, p010, p110, u00, u10, u11, u01)
	mblctAddQuad(sm, p101, p100, p110, p111, u00, u10, u11, u01)
	mblctAddQuad(sm, p000, p001, p011, p010, u00, u10, u11, u01)
	mblctAddQuad(sm, p011, p111, p110, p010, u00, u10, u11, u01)
	mblctAddQuad(sm, p000, p100, p101, p001, u00, u10, u11, u01)
}

// mblctAddCylinder adds a closed cylinder/frustum along axis (0=X, 1=Y, 2=Z).
// For axis=1 (Y), cy is the bottom Y; for axis=0/2, (cx,cy,cz) is the center.
func mblctAddCylinder(sm *mblctSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int, axis int) {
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

		mblctAddQuad(sm, b1, b0, t0, t1,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		if rBot > 1e-5 {
			mblctAddTri(sm, cBot, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0})
		}
		if rTop > 1e-5 {
			mblctAddTri(sm, cTop, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
	}
}

func mblctAddEllipsoid(sm *mblctSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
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
		x := cx + rx*sp*math.Cos(theta)
		y := cy + ry*cp
		z := cz + rz*sp*math.Sin(theta)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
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
				mblctAddTri(sm, p00, p11, p10, u0, u2, u3)
			} else if i == latSegs-1 {
				mblctAddTri(sm, p00, p01, p10, u0, u1, u3)
			} else {
				mblctAddQuad(sm, p00, p01, p11, p10, u0, u1, u2, u3)
			}
		}
	}
}

// mblctAddTubeSegment builds a closed cylindrical strut between p0 and p1.
func mblctAddTubeSegment(sm *mblctSubmesh, p0, p1 math3d.Vec3, radius float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Pick an arbitrary vector not parallel to axis.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux := refY*az - refZ*ay
	uy := refZ*ax - refX*az
	uz := refX*ay - refY*ax
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul

	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	ring := func(base math3d.Vec3, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang)*radius, math.Sin(ang)*radius
		return math3d.Vec3{
			X: base.X + float32(c*ux+s*vx),
			Y: base.Y + float32(c*uy+s*vy),
			Z: base.Z + float32(c*uz+s*vz),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := ring(p0, a0)
		b1 := ring(p0, a1)
		t0 := ring(p1, a0)
		t1 := ring(p1, a1)

		mblctAddQuad(sm, b0, b1, t1, t0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		mblctAddTri(sm, p0, b1, b0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})
		mblctAddTri(sm, p1, t0, t1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
	}
}

// mblctAddTorusZ builds a torus lying in the XY plane (axis along Z).
func mblctAddTorusZ(sm *mblctSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	pt := func(i, j int) math3d.Vec3 {
		u := 2.0 * math.Pi * float64(i) / float64(majSegs)
		v := 2.0 * math.Pi * float64(j) / float64(minSegs)
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		return math3d.Vec3{
			X: float32(cx + r*cu),
			Y: float32(cy + r*su),
			Z: float32(cz + minorR*sv),
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			p00 := pt(i, j)
			p10 := pt(i+1, j)
			p11 := pt(i+1, j+1)
			p01 := pt(i, j+1)
			u0 := math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j) / float32(minSegs)}
			u1 := math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j) / float32(minSegs)}
			u2 := math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j+1) / float32(minSegs)}
			u3 := math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j+1) / float32(minSegs)}
			mblctAddQuad(sm, p00, p10, p11, p01, u0, u1, u2, u3)
		}
	}
}

// mblctAddRingBand builds a hollow rectangular-cross-section ring around the Y axis.
func mblctAddRingBand(sm *mblctSubmesh, cx, cy, cz, radius, height, thick float64, segs int) {
	rIn := radius - thick*0.5
	rOut := radius + thick*0.5
	y0, y1 := float32(cy-height*0.5), float32(cy+height*0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := math3d.Vec3{X: float32(cx + rOut*c0), Y: y0, Z: float32(cz + rOut*s0)}
		o10 := math3d.Vec3{X: float32(cx + rOut*c1), Y: y0, Z: float32(cz + rOut*s1)}
		o11 := math3d.Vec3{X: float32(cx + rOut*c1), Y: y1, Z: float32(cz + rOut*s1)}
		o01 := math3d.Vec3{X: float32(cx + rOut*c0), Y: y1, Z: float32(cz + rOut*s0)}

		i00 := math3d.Vec3{X: float32(cx + rIn*c0), Y: y0, Z: float32(cz + rIn*s0)}
		i10 := math3d.Vec3{X: float32(cx + rIn*c1), Y: y0, Z: float32(cz + rIn*s1)}
		i11 := math3d.Vec3{X: float32(cx + rIn*c1), Y: y1, Z: float32(cz + rIn*s1)}
		i01 := math3d.Vec3{X: float32(cx + rIn*c0), Y: y1, Z: float32(cz + rIn*s0)}

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		u00 := math3d.Vec2{X: u0, Y: 0}
		u10 := math3d.Vec2{X: u1, Y: 0}
		u11 := math3d.Vec2{X: u1, Y: 1}
		u01 := math3d.Vec2{X: u0, Y: 1}

		mblctAddQuad(sm, o10, o00, o01, o11, u10, u00, u01, u11)
		mblctAddQuad(sm, i00, i10, i11, i01, u00, u10, u11, u01)
		mblctAddQuad(sm, o01, i01, i11, o11, u00, u01, u11, u10)
		mblctAddQuad(sm, i00, o00, o10, i10, u00, u01, u11, u10)
	}
}

// mblctAddRingBandZ builds a hollow rectangular-cross-section ring around the Z axis.
func mblctAddRingBandZ(sm *mblctSubmesh, cx, cy, cz, radius, width, thick float64, segs int) {
	rIn := radius - thick*0.5
	rOut := radius + thick*0.5
	z0, z1 := float32(cz-width*0.5), float32(cz+width*0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := math3d.Vec3{X: float32(cx + rOut*c0), Y: float32(cy + rOut*s0), Z: z0}
		o10 := math3d.Vec3{X: float32(cx + rOut*c1), Y: float32(cy + rOut*s1), Z: z0}
		o11 := math3d.Vec3{X: float32(cx + rOut*c1), Y: float32(cy + rOut*s1), Z: z1}
		o01 := math3d.Vec3{X: float32(cx + rOut*c0), Y: float32(cy + rOut*s0), Z: z1}

		i00 := math3d.Vec3{X: float32(cx + rIn*c0), Y: float32(cy + rIn*s0), Z: z0}
		i10 := math3d.Vec3{X: float32(cx + rIn*c1), Y: float32(cy + rIn*s1), Z: z0}
		i11 := math3d.Vec3{X: float32(cx + rIn*c1), Y: float32(cy + rIn*s1), Z: z1}
		i01 := math3d.Vec3{X: float32(cx + rIn*c0), Y: float32(cy + rIn*s0), Z: z1}

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		u00 := math3d.Vec2{X: u0, Y: 0}
		u10 := math3d.Vec2{X: u1, Y: 0}
		u11 := math3d.Vec2{X: u1, Y: 1}
		u01 := math3d.Vec2{X: u0, Y: 1}

		mblctAddQuad(sm, o00, o10, o11, o01, u00, u10, u11, u01)
		mblctAddQuad(sm, i10, i00, i01, i11, u10, u00, u01, u11)
		mblctAddQuad(sm, i01, o01, o11, i11, u00, u01, u11, u10)
		mblctAddQuad(sm, o00, i00, i10, o10, u00, u01, u11, u10)
	}
}

// mblctAddScrollArch builds a decorative wrought-iron curved scroll arch in the XY plane.
func mblctAddScrollArch(sm *mblctSubmesh, cx, cy, cz, rx, ry, tubeR float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := math3d.Vec3{X: float32(cx + rx*math.Cos(a0)), Y: float32(cy + ry*math.Sin(a0)), Z: float32(cz)}
		p1 := math3d.Vec3{X: float32(cx + rx*math.Cos(a1)), Y: float32(cy + ry*math.Sin(a1)), Z: float32(cz)}
		mblctAddTubeSegment(sm, p0, p1, tubeR, 6)
	}
}
