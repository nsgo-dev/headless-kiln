package meshha

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mhybDefaultPreset = "round"
	mhybDefaultScale  = 1.0
	mhybDefaultCount  = 1
	mhybDefaultSeed   = int64(1)
	mhybGlowStrength  = 2.6
)

var MeshhaybaleCommand = &clikit.Command{
	Name:    "meshhaybale",
	Summary: "Generate procedural hay bale, barn stack, haystack, silage, and harvest cluster GLBs (round, rectangular, stack, haystack, silage, wagon)",
	Define:  mhybDefine,
}

type mhybOptions struct {
	Preset string
	Scale  float64
	Count  int
	Twine  bool
	Fork   bool
	Finish string
	Seed   int64
}

type mhybReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Count     int        `json:"count"`
	Twine     bool       `json:"twine"`
	Fork      bool       `json:"fork"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhybResult struct {
	clikit.Result
	mhybReport
}

func mhybDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		count   int
		twine   bool
		fork    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhybDefaultPreset, "hay bale `style`: round, rectangular, stack, haystack, silage, or wagon")
	fs.Float64Var(&scale, "scale", mhybDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&count, "count", mhybDefaultCount, "number of bales in stack/cluster `count` (1..9; defaults per style when omitted)")
	fs.BoolVar(&twine, "twine", true, "include sisal baling twine wraps or wrap bands")
	fs.BoolVar(&fork, "fork", false, "include leaning wooden pitchfork with forged iron tines (default true for stack)")
	fs.StringVar(&finish, "finish", "", "straw/wrap `finish`: golden, dry, weathered, silage, or autumn (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhybDefaultSeed, "deterministic PRNG `seed` for organic straw, lump, and placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh haybale takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh haybale needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "round", "rectangular", "stack", "haystack", "silage", "wagon":
		default:
			return clikit.Usagef("-style must be round, rectangular, stack, haystack, silage, or wagon, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite in (0, 100], got %v", scale)
		}

		var countSet, forkSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "count":
				countSet = true
			case "fork":
				forkSet = true
			}
		})

		if countSet {
			if count < 1 || count > 9 {
				return clikit.Usagef("-count must be in [1, 9], got %d", count)
			}
		} else {
			count = mhybDefaultCountForPreset(preset)
		}

		if !forkSet {
			fork = preset == "stack"
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mhybDefaultFinishForPreset(preset)
		}
		switch finish {
		case "golden", "dry", "weathered", "silage", "autumn":
		default:
			return clikit.Usagef("-finish must be golden, dry, weathered, silage, or autumn, got %q", finish)
		}

		opts := mhybOptions{
			Preset: preset,
			Scale:  scale,
			Count:  count,
			Twine:  twine,
			Fork:   fork,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mhybWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhybResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhaybale"},
			mhybReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, count=%d, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Count, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhybDefaultCountForPreset(preset string) int {
	switch preset {
	case "stack":
		return 6
	case "silage":
		return 3
	case "wagon":
		return 4
	default:
		return 1
	}
}

func mhybDefaultFinishForPreset(preset string) string {
	switch preset {
	case "silage":
		return "silage"
	case "wagon":
		return "autumn"
	case "haystack":
		return "dry"
	default:
		return "golden"
	}
}

type mhybPalette struct {
	strawHex   string
	twineHex   string
	woodHex    string
	ironHex    string
	wrapHex    string
	pumpkinHex string
	glowHex    string
	strawRough float32
	wrapRough  float32
}

func mhybPaletteForFinish(finish string) mhybPalette {
	p := mhybPalette{
		strawHex:   "#cfa248",
		twineHex:   "#6b4f2e",
		woodHex:    "#6e4d30",
		ironHex:    "#4b5159",
		wrapHex:    "#e4e8e1",
		pumpkinHex: "#d9651c",
		glowHex:    "#ffb84d",
		strawRough: 0.92,
		wrapRough:  0.24,
	}
	switch finish {
	case "dry":
		p.strawHex = "#c7b57a"
		p.twineHex = "#786240"
		p.woodHex = "#7a5e42"
		p.strawRough = 0.94
	case "weathered":
		p.strawHex = "#8c7d5e"
		p.twineHex = "#574837"
		p.woodHex = "#5c4d3e"
		p.ironHex = "#5c4a40"
		p.strawRough = 0.96
	case "silage":
		p.strawHex = "#9e965e"
		p.twineHex = "#4f5e48"
		p.woodHex = "#6b543a"
		p.wrapHex = "#dfe8dc"
		p.wrapRough = 0.22
	case "autumn":
		p.strawHex = "#c98d34"
		p.twineHex = "#634625"
		p.woodHex = "#613f26"
		p.pumpkinHex = "#de6418"
		p.strawRough = 0.90
	}
	return p
}

func mhybBuild(opts mhybOptions) (*scenemodel.Built, mhybReport, error) {
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: invalid scale %v", opts.Scale)
	}
	if opts.Count < 1 || opts.Count > 9 {
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: count must be in [1, 9], got %d", opts.Count)
	}

	rng := mhybNewRNG(opts.Seed)
	straw := &mhybBuilder{}
	twine := &mhybBuilder{}
	wood := &mhybBuilder{}
	iron := &mhybBuilder{}
	wrap := &mhybBuilder{}
	pumpkin := &mhybBuilder{}
	glow := &mhybBuilder{}

	switch opts.Preset {
	case "round":
		mhybBuildRoundPreset(straw, twine, wood, iron, opts, rng)
	case "rectangular":
		mhybBuildRectangularPreset(straw, twine, wood, iron, opts, rng)
	case "stack":
		mhybBuildStackPreset(straw, twine, wood, iron, opts, rng)
	case "haystack":
		mhybBuildHaystackPreset(straw, twine, wood, iron, opts, rng)
	case "silage":
		mhybBuildSilagePreset(wrap, twine, wood, iron, opts, rng)
	case "wagon":
		mhybBuildWagonPreset(straw, twine, wood, iron, pumpkin, glow, opts, rng)
	default:
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: unknown style %q", opts.Preset)
	}

	pal := mhybPaletteForFinish(opts.Finish)

	type mhybSlot struct {
		name      string
		builder   *mhybBuilder
		hex       string
		metallic  float32
		roughness float32
		emissive  bool
	}
	slots := []mhybSlot{
		{"haybale_straw", straw, pal.strawHex, 0.0, pal.strawRough, false},
		{"haybale_twine", twine, pal.twineHex, 0.0, 0.88, false},
		{"haybale_wood", wood, pal.woodHex, 0.0, 0.82, false},
		{"haybale_iron", iron, pal.ironHex, 0.85, 0.36, false},
		{"haybale_wrap", wrap, pal.wrapHex, 0.0, pal.wrapRough, false},
		{"haybale_pumpkin", pumpkin, pal.pumpkinHex, 0.0, 0.55, false},
		{"haybale_lantern", glow, pal.glowHex, 0.0, 0.18, true},
	}

	var activeBuilders []*mhybBuilder
	for _, s := range slots {
		if len(s.builder.pos) > 0 {
			activeBuilders = append(activeBuilders, s.builder)
		}
	}
	if len(activeBuilders) == 0 {
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: style %q produced no geometry", opts.Preset)
	}

	// Ground cleanly at Y = 0 and apply uniform scale.
	bMin, bMax := mhybCombinedBounds(activeBuilders...)
	if bMax[1]-bMin[1] <= 1e-9 {
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: degenerate geometry for style %q", opts.Preset)
	}
	shiftY := -bMin[1]
	for _, b := range activeBuilders {
		b.groundAndScale(shiftY, opts.Scale)
	}

	bMin, bMax = mhybCombinedBounds(activeBuilders...)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, s := range slots {
		if len(s.builder.pos) == 0 {
			continue
		}
		rgb, err := mhybParseHexColor(s.hex)
		if err != nil {
			return nil, mhybReport{}, err
		}
		mat := scenemodel.Material{
			Name:        s.name,
			DoubleSided: s.name == "haybale_straw", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(rgb[0]),
				Y: float32(rgb[1]),
				Z: float32(rgb[2]),
				W: 1,
			},
			Metallic:  s.metallic,
			Roughness: s.roughness,
		}
		if s.emissive {
			mat.Emissive = math3d.Vec3{
				X: float32(rgb[0] * mhybGlowStrength),
				Y: float32(rgb[1] * mhybGlowStrength),
				Z: float32(rgb[2] * mhybGlowStrength),
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       s.builder.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "haybale_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mhybReport{}, fmt.Errorf("gen mesh haybale: attach node: %w", err)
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

	rep := mhybReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Count:     opts.Count,
		Twine:     opts.Twine,
		Fork:      opts.Fork,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhybCleanVec3(bMin),
		BoundsMax: mhybCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhybWriteGLB(outPath string, opts mhybOptions) (mhybReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhybReport{}, errors.New("gen mesh haybale: output path is required")
	}
	built, rep, err := mhybBuild(opts)
	if err != nil {
		return mhybReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhybReport{}, fmt.Errorf("gen mesh haybale: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhybReport{}, fmt.Errorf("gen mesh haybale: mkdir: %w", err)
	}
	if err := mhybWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhybReport{}, fmt.Errorf("gen mesh haybale: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func mhybBuildRoundPreset(straw, twine, wood, iron *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	const (
		radius = 0.72
		length = 1.24
	)

	// Arrange 1..9 rolled bales as a single hero bale or a grounded pyramid/field cluster.
	type balePose struct {
		x, y, z float64
		yaw     float64
	}
	var poses []balePose
	switch opts.Count {
	case 1:
		poses = []balePose{{0, radius, 0, rng.rangeF(-0.08, 0.08)}}
	case 2:
		poses = []balePose{
			{-radius * 1.06, radius, rng.rangeF(-0.06, 0.06), rng.rangeF(-0.10, 0.10)},
			{radius * 1.06, radius, rng.rangeF(-0.06, 0.06), rng.rangeF(-0.10, 0.10)},
		}
	case 3:
		poses = []balePose{
			{-radius * 1.03, radius, 0, rng.rangeF(-0.06, 0.06)},
			{radius * 1.03, radius, 0, rng.rangeF(-0.06, 0.06)},
			{0, radius * (1.0 + math.Sqrt(3)*0.97), 0, rng.rangeF(-0.05, 0.05)},
		}
	default:
		// Build a 2-row pyramid or staggered cluster up to 9 bales.
		baseCols := 3
		if opts.Count <= 5 {
			baseCols = 3
		}
		placed := 0
		// Row 1 (ground tier)
		for i := 0; i < baseCols && placed < opts.Count; i++ {
			x := (float64(i) - float64(baseCols-1)*0.5) * radius * 2.06
			poses = append(poses, balePose{x, radius, -length * 0.54, rng.rangeF(-0.06, 0.06)})
			placed++
		}
		// Row 2 (ground tier behind/front)
		for i := 0; i < baseCols && placed < opts.Count; i++ {
			x := (float64(i) - float64(baseCols-1)*0.5) * radius * 2.06
			poses = append(poses, balePose{x, radius, length * 0.54, rng.rangeF(-0.06, 0.06)})
			placed++
		}
		// Upper tier nested in the valleys
		topY := radius * (1.0 + math.Sqrt(3)*0.96)
		topOffsets := [][2]float64{
			{-radius * 1.03, -length * 0.52},
			{radius * 1.03, -length * 0.52},
			{0, length * 0.52},
		}
		for _, off := range topOffsets {
			if placed >= opts.Count {
				break
			}
			poses = append(poses, balePose{off[0], topY, off[1], rng.rangeF(-0.05, 0.05)})
			placed++
		}
	}

	for _, p := range poses {
		mhybAddRoundBale(straw, twine, [3]float64{p.x, p.y, p.z}, radius, length, p.yaw, opts.Twine, rng)
	}

	if opts.Fork {
		first := poses[0]
		mhybAddPitchfork(wood, iron, [3]float64{first.x + radius*0.92, 0, first.z + length*0.42}, -0.32, 0.28)
	}
}

func mhybBuildRectangularPreset(straw, twine, wood, iron *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	const (
		baleL = 1.04
		baleH = 0.44
		baleW = 0.52
	)

	if opts.Count == 1 {
		mhybAddRectBale(straw, twine, [3]float64{0, baleH * 0.5, 0}, [3]float64{baleL, baleH, baleW}, rng.rangeF(-0.05, 0.05), opts.Twine, rng)
		if opts.Fork {
			mhybAddPitchfork(wood, iron, [3]float64{baleL * 0.58, 0, baleW * 0.35}, -0.35, 0.25)
		}
		return
	}

	// Arrange multiple rectangular bales in a neat barn cluster (up to 2 tiers).
	cols := 3
	if opts.Count <= 4 {
		cols = 2
	}
	placed := 0
	for tier := 0; tier < 3 && placed < opts.Count; tier++ {
		tierCols := cols - tier
		if tierCols < 1 {
			tierCols = 1
		}
		rows := 2
		if tier > 0 {
			rows = 1
		}
		for r := 0; r < rows && placed < opts.Count; r++ {
			for c := 0; c < tierCols && placed < opts.Count; c++ {
				x := (float64(c) - float64(tierCols-1)*0.5) * (baleL + 0.05)
				z := (float64(r) - float64(rows-1)*0.5) * (baleW + 0.06)
				y := baleH*0.5 + float64(tier)*baleH*0.985
				yaw := rng.rangeF(-0.05, 0.05)
				mhybAddRectBale(straw, twine, [3]float64{x, y, z}, [3]float64{baleL, baleH, baleW}, yaw, opts.Twine, rng)
				placed++
			}
		}
	}

	if opts.Fork {
		mhybAddPitchfork(wood, iron, [3]float64{baleL*0.85 + 0.25, 0, baleW * 0.55}, -0.30, 0.24)
	}
}

func mhybBuildStackPreset(straw, twine, wood, iron *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	const (
		baleL = 1.02
		baleH = 0.44
		baleW = 0.52
	)

	// Staggered barn/field pyramid slots supporting 1..9 bales across 3 tiers.
	type stackSlot struct {
		x, y, z float64
		yaw     float64
	}
	slots := []stackSlot{
		// Tier 0 (base: 4 bales in a wide staggered footing)
		{-baleL * 1.03, baleH * 0.5, -baleW * 0.52, 0.02},
		{0, baleH * 0.5, -baleW * 0.52, -0.02},
		{baleL * 1.03, baleH * 0.5, -baleW * 0.52, 0.03},
		{-baleL * 0.52, baleH * 0.5, baleW * 0.56, -0.03},
		{baleL * 0.52, baleH * 0.5, baleW * 0.56, 0.02},
		// Tier 1 (middle: 3 bales bridging seams)
		{-baleL * 0.52, baleH * 1.485, -baleW * 0.48, -0.02},
		{baleL * 0.52, baleH * 1.485, -baleW * 0.48, 0.03},
		{0, baleH * 1.485, baleW * 0.46, -0.01},
		// Tier 2 (crown: 1 hero bale on top)
		{0, baleH * 2.47, -baleW * 0.06, 0.04},
	}

	// For the default 6-bale classic 3-2-1 pyramid, pick a clean triangular front pyramid.
	if opts.Count == 6 {
		slots = []stackSlot{
			{-baleL * 1.04, baleH * 0.5, 0, 0.02},
			{0, baleH * 0.5, 0.02, -0.02},
			{baleL * 1.04, baleH * 0.5, -0.01, 0.03},
			{-baleL * 0.52, baleH * 1.485, 0.01, -0.02},
			{baleL * 0.52, baleH * 1.485, -0.02, 0.02},
			{0, baleH * 2.47, 0.0, 0.03},
		}
	}

	limit := opts.Count
	if limit > len(slots) {
		limit = len(slots)
	}
	for i := 0; i < limit; i++ {
		s := slots[i]
		jx := rng.rangeF(-0.025, 0.025)
		jz := rng.rangeF(-0.02, 0.02)
		jyaw := s.yaw + rng.rangeF(-0.03, 0.03)
		mhybAddRectBale(straw, twine, [3]float64{s.x + jx, s.y, s.z + jz}, [3]float64{baleL, baleH, baleW}, jyaw, opts.Twine, rng)
	}

	if opts.Fork {
		// Lean the wooden pitchfork naturally against the right front shoulder of the stack.
		mhybAddPitchfork(wood, iron, [3]float64{baleL * 0.72, 0, baleW * 0.58}, -0.34, 0.28)
	}
}

func mhybBuildHaystackPreset(straw, twine, wood, iron *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	const (
		baseR  = 1.28
		height = 2.45
		radial = 28
		rings  = 16
	)

	// Organic conical domed medieval haystack profile: flared skirt -> full belly -> tapered dome.
	profileR := func(t float64) float64 {
		switch {
		case t < 0.14:
			// Flared loose straw skirt resting on ground.
			u := t / 0.14
			return baseR * (1.06 - 0.10*u)
		case t < 0.42:
			// Slight outward bulge of settled loose hay.
			u := (t - 0.14) / 0.28
			return baseR * (0.96 + 0.07*math.Sin(u*math.Pi))
		default:
			// Smooth domed conical taper to the wooden center pole.
			u := (t - 0.42) / 0.58
			return baseR * 0.96 * math.Pow(math.Max(0, 1.0-u), 0.78)
		}
	}

	phaseA := rng.rangeF(0, 2*math.Pi)
	phaseB := rng.rangeF(0, 2*math.Pi)

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		y := v * height
		rad := profileR(v)
		if r == rings {
			rad = 0.055
		}
		row := make([]uint32, radial+1)
		for s := 0; s <= radial; s++ {
			u := float64(s) / float64(radial)
			theta := u * 2 * math.Pi
			lump := 1.0 + 0.045*math.Sin(3*theta+v*5.0+phaseA) + 0.025*math.Cos(7*theta-v*8.0+phaseB)
			if r == 0 {
				lump = 1.0 + 0.06*math.Sin(5*theta+phaseA)
			} else if r == rings {
				lump = 1.0
			}
			rr := rad * lump
			x := rr * math.Cos(theta)
			z := rr * math.Sin(theta)
			// Approximate outward normal.
			dr := (profileR(math.Min(1, v+0.02)) - profileR(math.Max(0, v-0.02))) / (0.04 * height)
			n := mhybVecNorm([3]float64{math.Cos(theta), -dr, math.Sin(theta)})
			row[s] = straw.addVert([3]float64{x, y, z}, n, u*3.0, v*2.0)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < radial; s++ {
			v00 := grid[r][s]
			v10 := grid[r][s+1]
			v01 := grid[r+1][s]
			v11 := grid[r+1][s+1]
			straw.addTri(v00, v01, v10)
			straw.addTri(v10, v01, v11)
		}
	}

	// Ground base cap so the haystack is closed underneath.
	baseCenter := straw.addVert([3]float64{0, 0, 0}, [3]float64{0, -1, 0}, 0.5, 0.5)
	for s := 0; s < radial; s++ {
		straw.addTri(baseCenter, grid[0][s], grid[0][s+1])
	}

	// Layered loose straw tufts around the skirt and mid-belly.
	for i := 0; i < 18; i++ {
		ang := float64(i)/18.0*2*math.Pi + rng.rangeF(-0.12, 0.12)
		rSkirt := baseR * rng.rangeF(0.96, 1.06)
		origin := [3]float64{rSkirt * math.Cos(ang), rng.rangeF(0.06, 0.24), rSkirt * math.Sin(ang)}
		dir := [3]float64{math.Cos(ang), -0.35, math.Sin(ang)}
		straw.addStrawTuft(origin, dir, rng.rangeF(0.18, 0.28), 0.016, 4, rng)
	}
	for i := 0; i < 12; i++ {
		ang := float64(i)/12.0*2*math.Pi + rng.rangeF(-0.15, 0.15)
		v := rng.rangeF(0.32, 0.65)
		rMid := profileR(v) * 0.98
		origin := [3]float64{rMid * math.Cos(ang), v * height, rMid * math.Sin(ang)}
		dir := [3]float64{math.Cos(ang), -0.45, math.Sin(ang)}
		straw.addStrawTuft(origin, dir, rng.rangeF(0.14, 0.22), 0.013, 3, rng)
	}

	// Weathered wooden center pole protruding from the top of the haystack.
	wood.addFrustum([3]float64{0, 0.0, 0}, [3]float64{0, height + 0.42, 0}, 0.055, 0.038, 10, true, true)
	// Small wooden cross-peg near the top of the pole.
	wood.addFrustum([3]float64{-0.18, height + 0.22, 0}, [3]float64{0.18, height + 0.22, 0}, 0.018, 0.016, 8, true, true)

	if opts.Twine {
		// Binding rope collar around the upper cone to keep thatch/straw from blowing away.
		ropeY := height * 0.72
		ropeR := profileR(0.72) * 1.02
		twine.addTorusRing([3]float64{0, ropeY, 0}, [3]float64{0, 1, 0}, ropeR, 0.022, 28, 8)
		ropeY2 := height * 0.50
		ropeR2 := profileR(0.50) * 1.02
		twine.addTorusRing([3]float64{0, ropeY2, 0}, [3]float64{0, 1, 0}, ropeR2, 0.020, 28, 8)
	}

	if opts.Fork {
		mhybAddPitchfork(wood, iron, [3]float64{baseR * 0.92, 0, baseR * 0.38}, -0.28, 0.30)
	}
}

func mhybBuildSilagePreset(wrap, twine, wood, iron *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	// Weathered timber farm pallet underneath the wrapped silage bales.
	const (
		palletL = 2.65
		palletW = 1.55
		palletH = 0.14
	)
	mhybAddTimberPallet(wood, [3]float64{0, 0, 0}, palletL, palletW, palletH)

	const (
		baleR = 0.62
		baleL = 1.18
	)

	// Stack 1..9 white/green stretch-wrapped "marshmallow" silage bales on the pallet.
	type silagePose struct {
		x, y, z float64
		yaw     float64
	}
	var poses []silagePose
	switch opts.Count {
	case 1:
		poses = []silagePose{{0, palletH + baleR, 0, rng.rangeF(-0.04, 0.04)}}
	case 2:
		poses = []silagePose{
			{-baleR * 1.04, palletH + baleR, 0, rng.rangeF(-0.04, 0.04)},
			{baleR * 1.04, palletH + baleR, 0, rng.rangeF(-0.04, 0.04)},
		}
	case 3:
		poses = []silagePose{
			{-baleR * 1.03, palletH + baleR, 0, rng.rangeF(-0.04, 0.04)},
			{baleR * 1.03, palletH + baleR, 0, rng.rangeF(-0.04, 0.04)},
			{0, palletH + baleR*(1.0+math.Sqrt(3)*0.96), 0, rng.rangeF(-0.04, 0.04)},
		}
	default:
		// Up to 9 bales in a neat 2-row pyramid on an expanded pallet footprint.
		placed := 0
		baseCols := 3
		for i := 0; i < baseCols && placed < opts.Count; i++ {
			x := (float64(i) - float64(baseCols-1)*0.5) * baleR * 2.04
			poses = append(poses, silagePose{x, palletH + baleR, -baleL * 0.52, rng.rangeF(-0.04, 0.04)})
			placed++
		}
		for i := 0; i < baseCols && placed < opts.Count; i++ {
			x := (float64(i) - float64(baseCols-1)*0.5) * baleR * 2.04
			poses = append(poses, silagePose{x, palletH + baleR, baleL * 0.52, rng.rangeF(-0.04, 0.04)})
			placed++
		}
		topY := palletH + baleR*(1.0+math.Sqrt(3)*0.96)
		topCoords := [][2]float64{
			{-baleR * 1.02, -baleL * 0.50},
			{baleR * 1.02, -baleL * 0.50},
			{0, baleL * 0.50},
		}
		for _, tc := range topCoords {
			if placed >= opts.Count {
				break
			}
			poses = append(poses, silagePose{tc[0], topY, tc[1], rng.rangeF(-0.03, 0.03)})
			placed++
		}
	}

	for _, p := range poses {
		mhybAddSilageBale(wrap, twine, [3]float64{p.x, p.y, p.z}, baleR, baleL, p.yaw, opts.Twine, rng)
	}

	if opts.Fork {
		mhybAddPitchfork(wood, iron, [3]float64{palletL*0.48 + 0.12, 0, palletW * 0.42}, -0.32, 0.25)
	}
}

func mhybBuildWagonPreset(straw, twine, wood, iron, pumpkin, glow *mhybBuilder, opts mhybOptions, rng *mhybRNG) {
	// Autumn harvest hayride/barn cluster: hero round bale + rectangular bales + ribbed pumpkins + wooden lantern.
	const (
		roundR = 0.68
		roundL = 1.18
		rectL  = 0.98
		rectH  = 0.42
		rectW  = 0.50
	)

	// Hero round bale at the back-left of the harvest display.
	mhybAddRoundBale(straw, twine, [3]float64{-0.42, roundR, -0.34}, roundR, roundL, 0.14, opts.Twine, rng)

	// Additional rectangular bales (up to opts.Count-1).
	rectSlots := []struct {
		x, y, z, yaw float64
	}{
		{0.78, rectH * 0.5, 0.05, -0.18},
		{0.58, rectH * 0.5, 0.64, 0.24},
		{0.68, rectH * 1.48, 0.28, -0.06},
		{-0.68, rectH * 0.5, 0.62, 0.12},
		{-0.15, rectH * 0.5, 0.78, -0.14},
		{1.22, rectH * 0.5, -0.45, 0.32},
		{0.25, rectH * 1.48, -0.42, 0.10},
		{0.72, rectH * 2.46, 0.26, 0.05},
	}

	extra := opts.Count - 1
	if extra > len(rectSlots) {
		extra = len(rectSlots)
	}
	for i := 0; i < extra; i++ {
		s := rectSlots[i]
		mhybAddRectBale(straw, twine, [3]float64{s.x, s.y, s.z}, [3]float64{rectL, rectH, rectW}, s.yaw, opts.Twine, rng)
	}

	// Ribbed autumn pumpkins perched on the bales and resting at the base.
	mhybAddPumpkin(pumpkin, wood, [3]float64{-0.40, roundR*2.0 + 0.15, -0.28}, [3]float64{0.22, 0.17, 0.22}, 10)
	if extra >= 1 {
		topY := rectH
		if extra >= 3 {
			topY = rectH * 1.98
		}
		mhybAddPumpkin(pumpkin, wood, [3]float64{0.52, topY + 0.13, 0.26}, [3]float64{0.18, 0.14, 0.18}, 9)
	}
	mhybAddPumpkin(pumpkin, wood, [3]float64{-0.08, 0.14, 0.46}, [3]float64{0.19, 0.15, 0.19}, 10)

	// Rustic wooden barn lantern seated on the bale cluster.
	lanternBase := [3]float64{0.92, rectH, 0.06}
	if extra == 0 {
		lanternBase = [3]float64{-0.18, roundR * 1.96, -0.10}
	}
	mhybAddBarnLantern(wood, iron, glow, lanternBase)

	if opts.Fork {
		mhybAddPitchfork(wood, iron, [3]float64{-1.12, 0, 0.12}, 0.30, 0.26)
	}
}

// -----------------------------------------------------------------------------
// Detailed prop sub-builders
// -----------------------------------------------------------------------------

func mhybAddRoundBale(straw, twine *mhybBuilder, center [3]float64, radius, length, yaw float64, withTwine bool, rng *mhybRNG) {
	const (
		radialSegs = 28
		axialSegs  = 12
		capRings   = 5
	)

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xAxis := [3]float64{cy, 0, -sy}
	yAxis := [3]float64{0, 1, 0}
	zAxis := [3]float64{sy, 0, cy}

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecAdd(center, mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}
	dirToWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecNorm(mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}

	phaseA := rng.rangeF(0, 2*math.Pi)
	phaseB := rng.rangeF(0, 2*math.Pi)
	halfL := length * 0.5

	surfaceRadius := func(theta, zNorm float64) float64 {
		// Subtle organic lumpy silhouette + shoulder bevel at both ends.
		edgeT := math.Abs(zNorm)
		shoulder := 1.0
		if edgeT > 0.84 {
			u := (edgeT - 0.84) / 0.16
			shoulder = 1.0 - 0.065*u*u
		}
		lump := 1.0 + 0.028*math.Sin(3*theta+zNorm*2.5+phaseA) + 0.018*math.Cos(5*theta-zNorm*4.0+phaseB)
		return radius * shoulder * lump
	}

	// Cylindrical body with slight gravity flattening at the bottom.
	grid := make([][]uint32, axialSegs+1)
	for az := 0; az <= axialSegs; az++ {
		v := float64(az) / float64(axialSegs)
		zNorm := v*2.0 - 1.0
		lz := zNorm * halfL
		row := make([]uint32, radialSegs+1)
		for rs := 0; rs <= radialSegs; rs++ {
			u := float64(rs) / float64(radialSegs)
			theta := u * 2 * math.Pi
			r := surfaceRadius(theta, zNorm)
			lx := r * math.Cos(theta)
			ly := r * math.Sin(theta)
			if ly < -radius*0.92 {
				ly = -radius*0.92 + (ly+radius*0.92)*0.35
			}
			n := dirToWorld(math.Cos(theta), math.Sin(theta), 0)
			row[rs] = straw.addVert(toWorld(lx, ly, lz), n, u*2.0, v)
		}
		grid[az] = row
	}
	for az := 0; az < axialSegs; az++ {
		for rs := 0; rs < radialSegs; rs++ {
			v00 := grid[az][rs]
			v10 := grid[az][rs+1]
			v01 := grid[az+1][rs]
			v11 := grid[az+1][rs+1]
			straw.addTri(v00, v10, v01)
			straw.addTri(v10, v11, v01)
		}
	}

	// Spiral-layered end caps at z = +halfL and z = -halfL.
	for _, sign := range []float64{1.0, -1.0} {
		endZ := sign * halfL
		capGrid := make([][]uint32, capRings+1)
		for cr := 0; cr <= capRings; cr++ {
			rf := float64(cr) / float64(capRings)
			row := make([]uint32, radialSegs+1)
			for rs := 0; rs <= radialSegs; rs++ {
				u := float64(rs) / float64(radialSegs)
				theta := u * 2 * math.Pi
				outerR := surfaceRadius(theta, sign)
				rr := outerR * rf
				lx := rr * math.Cos(theta)
				ly := rr * math.Sin(theta)
				if ly < -radius*0.92 {
					ly = -radius*0.92 + (ly+radius*0.92)*0.35
				}
				// Spiral relief along the flat end faces.
				spiralRidge := 0.016 * math.Sin(theta*1.0+rf*18.0) * (1.0 - 0.35*rf) * math.Min(1, rf*capRings) // level in the middle, where all angles meet at one point
				lz := endZ + sign*spiralRidge
				n := dirToWorld(0, 0, sign)
				row[rs] = straw.addVert(toWorld(lx, ly, lz), n, 0.5+0.5*rf*math.Cos(theta), 0.5+0.5*rf*math.Sin(theta))
			}
			capGrid[cr] = row
		}
		for cr := 0; cr < capRings; cr++ {
			for rs := 0; rs < radialSegs; rs++ {
				v00 := capGrid[cr][rs]
				v10 := capGrid[cr][rs+1]
				v01 := capGrid[cr+1][rs]
				v11 := capGrid[cr+1][rs+1]
				if sign > 0 {
					straw.addTri(v00, v01, v10)
					straw.addTri(v10, v01, v11)
				} else {
					straw.addTri(v00, v10, v01)
					straw.addTri(v10, v11, v01)
				}
			}
		}
	}

	// Circumferential taut sisal twine bands.
	if withTwine {
		bandZ := []float64{-0.36, -0.12, 0.12, 0.36}
		for _, bz := range bandZ {
			bandCenter := toWorld(0, 0, bz*length)
			twine.addTorusRing(bandCenter, zAxis, radius*1.015, 0.013, 28, 7)
		}
	}

	// Subtle protruding straw tufts around the rolled edges.
	for i := 0; i < 10; i++ {
		ang := float64(i)/10.0*2*math.Pi + rng.rangeF(-0.2, 0.2)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		r := radius * rng.rangeF(0.65, 0.96)
		origin := toWorld(r*math.Cos(ang), r*math.Sin(ang), side*halfL*0.95)
		dir := dirToWorld(0.45*math.Cos(ang), 0.45*math.Sin(ang), side*0.85)
		straw.addStrawTuft(origin, dir, rng.rangeF(0.10, 0.17), 0.011, 3, rng)
	}
}

func mhybAddRectBale(straw, twine *mhybBuilder, center, size [3]float64, yaw float64, withTwine bool, rng *mhybRNG) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xAxis := [3]float64{cy, 0, -sy}
	yAxis := [3]float64{0, 1, 0}
	zAxis := [3]float64{sy, 0, cy}

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecAdd(center, mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}
	dirToWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecNorm(mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}

	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	phase := rng.rangeF(0, 2*math.Pi)
	twineX := [2]float64{-0.27 * size[0], 0.27 * size[0]}

	// Organic displacement + slight twine pinch grooves at x = ±0.27*L.
	deform := func(lx, ly, lz float64) [3]float64 {
		pinch := 1.0
		if withTwine {
			for _, tx := range twineX {
				d := (lx - tx) / (size[0] * 0.055)
				pinch -= 0.055 * math.Exp(-d*d)
			}
		}
		// Subtle organic pillowing & flake irregularity.
		ux := lx / hx
		uy := ly / hy
		uz := lz / hz
		edgeSoft := 1.0 - 0.04*(ux*ux*uy*uy+uy*uy*uz*uz+ux*ux*uz*uz)
		wobble := 1.0 + 0.018*math.Sin(ux*5.0+uy*3.0+phase) + 0.014*math.Cos(uz*4.0-ux*3.0+phase)
		return [3]float64{
			lx * edgeSoft * wobble,
			ly * pinch * edgeSoft * wobble,
			lz * pinch * edgeSoft * wobble,
		}
	}

	// Build subdivided 6-face organic rectangular bale.
	addFace := func(segU, segV int, eval func(u, v float64) [3]float64, nLocal [3]float64) {
		grid := make([][]uint32, segV+1)
		nWorld := dirToWorld(nLocal[0], nLocal[1], nLocal[2])
		for iv := 0; iv <= segV; iv++ {
			v := float64(iv) / float64(segV)
			row := make([]uint32, segU+1)
			for iu := 0; iu <= segU; iu++ {
				u := float64(iu) / float64(segU)
				lp := eval(u, v)
				dp := deform(lp[0], lp[1], lp[2])
				row[iu] = straw.addVert(toWorld(dp[0], dp[1], dp[2]), nWorld, u, v)
			}
			grid[iv] = row
		}
		for iv := 0; iv < segV; iv++ {
			for iu := 0; iu < segU; iu++ {
				v00 := grid[iv][iu]
				v10 := grid[iv][iu+1]
				v01 := grid[iv+1][iu]
				v11 := grid[iv+1][iu+1]
				straw.addTri(v00, v10, v11)
				straw.addTri(v00, v11, v01)
			}
		}
	}

	const (
		segX = 10
		segY = 4
		segZ = 5
	)
	// +Y (top)
	addFace(segX, segZ, func(u, v float64) [3]float64 { return [3]float64{(u*2 - 1) * hx, hy, (1 - v*2) * hz} }, [3]float64{0, 1, 0})
	// -Y (bottom)
	addFace(segX, segZ, func(u, v float64) [3]float64 { return [3]float64{(u*2 - 1) * hx, -hy, (v*2 - 1) * hz} }, [3]float64{0, -1, 0})
	// +Z (front)
	addFace(segX, segY, func(u, v float64) [3]float64 { return [3]float64{(u*2 - 1) * hx, (v*2 - 1) * hy, hz} }, [3]float64{0, 0, 1})
	// -Z (back)
	addFace(segX, segY, func(u, v float64) [3]float64 { return [3]float64{(1 - u*2) * hx, (v*2 - 1) * hy, -hz} }, [3]float64{0, 0, -1})
	// +X (right)
	addFace(segZ, segY, func(u, v float64) [3]float64 { return [3]float64{hx, (v*2 - 1) * hy, (1 - u*2) * hz} }, [3]float64{1, 0, 0})
	// -X (left)
	addFace(segZ, segY, func(u, v float64) [3]float64 { return [3]float64{-hx, (v*2 - 1) * hy, (u*2 - 1) * hz} }, [3]float64{-1, 0, 0})

	// Dual taut sisal baling twine loops around the compressed grooves.
	if withTwine {
		loopR := 0.011
		padY := hy * 0.96
		padZ := hz * 0.96
		for _, tx := range twineX {
			c0 := toWorld(tx, padY, padZ)
			c1 := toWorld(tx, padY, -padZ)
			c2 := toWorld(tx, -padY, -padZ)
			c3 := toWorld(tx, -padY, padZ)
			twine.addFrustum(c0, c1, loopR, loopR, 6, true, true)
			twine.addFrustum(c1, c2, loopR, loopR, 6, true, true)
			twine.addFrustum(c2, c3, loopR, loopR, 6, true, true)
			twine.addFrustum(c3, c0, loopR, loopR, 6, true, true)
		}
	}

	// Protruding straw tufts at bale corners and flake seams.
	tuftLocs := [][2][3]float64{
		{{hx * 0.96, hy * 0.45, hz * 0.72}, {0.8, 0.25, 0.5}},
		{{-hx * 0.96, hy * 0.35, -hz * 0.65}, {-0.8, 0.2, -0.5}},
		{{hx * 0.12, hy * 0.85, hz * 0.95}, {0.1, 0.35, 0.9}},
		{{-hx * 0.35, -hy * 0.25, -hz * 0.95}, {-0.2, -0.1, -0.95}},
	}
	for _, tl := range tuftLocs {
		origin := toWorld(tl[0][0], tl[0][1], tl[0][2])
		dir := dirToWorld(tl[1][0], tl[1][1], tl[1][2])
		straw.addStrawTuft(origin, dir, rng.rangeF(0.09, 0.15), 0.010, 3, rng)
	}
}

func mhybAddSilageBale(wrap, twine *mhybBuilder, center [3]float64, radius, length, yaw float64, withBands bool, rng *mhybRNG) {
	const (
		radialSegs = 28
		axialSegs  = 16
	)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xAxis := [3]float64{cy, 0, -sy}
	yAxis := [3]float64{0, 1, 0}
	zAxis := [3]float64{sy, 0, cy}

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecAdd(center, mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}
	dirToWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecNorm(mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}

	phase := rng.rangeF(0, 2*math.Pi)
	halfL := length * 0.5

	// Pillowed superellipsoid-like "marshmallow" wrapped bale profile.
	grid := make([][]uint32, axialSegs+1)
	for az := 0; az <= axialSegs; az++ {
		v := float64(az) / float64(axialSegs)
		phi := v * math.Pi // 0 at -Z pole, Pi at +Z pole
		// Map phi to smooth rounded-shoulder cylinder profile.
		s := math.Sin(phi)
		c := -math.Cos(phi)
		rProfile := math.Pow(math.Max(0, s), 0.36)
		zProfile := math.Copysign(math.Pow(math.Abs(c), 0.42), c)
		lz := zProfile * halfL
		row := make([]uint32, radialSegs+1)
		for rs := 0; rs <= radialSegs; rs++ {
			u := float64(rs) / float64(radialSegs)
			theta := u * 2 * math.Pi
			ripple := 1.0 + 0.012*math.Sin(4*theta+zProfile*3.0+phase)
			rr := radius * rProfile * ripple
			lx := rr * math.Cos(theta)
			ly := rr * math.Sin(theta)
			n := dirToWorld(s*math.Cos(theta), s*math.Sin(theta), c*0.65)
			row[rs] = wrap.addVert(toWorld(lx, ly, lz), n, u*2.0, v)
		}
		grid[az] = row
	}
	for az := 0; az < axialSegs; az++ {
		for rs := 0; rs < radialSegs; rs++ {
			v00 := grid[az][rs]
			v10 := grid[az][rs+1]
			v01 := grid[az+1][rs]
			v11 := grid[az+1][rs+1]
			if az > 0 {
				wrap.addTri(v00, v10, v01)
			}
			if az < axialSegs-1 {
				wrap.addTri(v10, v11, v01)
			}
		}
	}

	if withBands {
		// Subtle stretch-wrap seam/strap bands around the silage drum.
		for _, bz := range []float64{-0.28, 0.0, 0.28} {
			bandCenter := toWorld(0, 0, bz*length)
			twine.addTorusRing(bandCenter, zAxis, radius*1.005, 0.009, 28, 6)
		}
	}
}

func mhybAddTimberPallet(wood *mhybBuilder, origin [3]float64, length, width, height float64) {
	boardT := height * 0.22
	runnerH := height - 2*boardT
	runnerW := 0.09

	// Three longitudinal stringer runners.
	for _, rz := range []float64{-width*0.5 + runnerW*0.5, 0, width*0.5 - runnerW*0.5} {
		wood.addBox(
			[3]float64{origin[0], origin[1] + boardT + runnerH*0.5, origin[2] + rz},
			[3]float64{length, runnerH, runnerW},
		)
	}
	// Bottom deck boards (3 cross-boards).
	for _, bx := range []float64{-length * 0.42, 0, length * 0.42} {
		wood.addBox(
			[3]float64{origin[0] + bx, origin[1] + boardT*0.5, origin[2]},
			[3]float64{0.18, boardT, width},
		)
	}
	// Top slatted deck boards (7 cross-boards).
	const slats = 7
	slatW := (length / float64(slats)) * 0.78
	for i := 0; i < slats; i++ {
		t := (float64(i) + 0.5) / float64(slats)
		bx := (t - 0.5) * (length - slatW)
		wood.addBox(
			[3]float64{origin[0] + bx, origin[1] + height - boardT*0.5, origin[2]},
			[3]float64{slatW, boardT, width},
		)
	}
}

func mhybAddPitchfork(wood, iron *mhybBuilder, basePos [3]float64, yaw, leanRad float64) {
	// Build a leaning wooden pitchfork with iron ferrule collar, shoulder bar, and 4 curved tines.
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cl, sl := math.Cos(leanRad), math.Sin(leanRad)

	// Local frame: +Y runs up the handle, +Z is tine curve forward, +X is tine spread width.
	// Lean backward along local -Z so the handle rests against the bale.
	xAxis := [3]float64{cy, 0, -sy}
	yAxis := mhybVecNorm([3]float64{-sy * sl, cl, -cy * sl})
	zAxis := mhybVecNorm(mhybVecCross(xAxis, yAxis))

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return mhybVecAdd(basePos, mhybVecAdd(
			mhybVecScale(xAxis, lx),
			mhybVecAdd(mhybVecScale(yAxis, ly), mhybVecScale(zAxis, lz)),
		))
	}

	// Forged iron tines (4 curved tapered prongs resting near y = 0).
	const (
		tineLen = 0.34
		barY    = 0.34
		barW    = 0.24
	)
	for i := 0; i < 4; i++ {
		tx := (float64(i)/3.0 - 0.5) * barW
		p0 := toWorld(tx, barY, 0)
		p1 := toWorld(tx, barY-tineLen*0.45, 0.028)
		p2 := toWorld(tx, barY-tineLen, 0.072)
		iron.addFrustum(p0, p1, 0.008, 0.006, 6, true, false)
		iron.addFrustum(p1, p2, 0.006, 0.002, 6, false, true)
	}

	// Curved forged iron crossbar shoulder & socket ferrule.
	iron.addFrustum(toWorld(-barW*0.52, barY, 0), toWorld(barW*0.52, barY, 0), 0.011, 0.011, 8, true, true)
	iron.addFrustum(toWorld(0, barY, 0), toWorld(0, barY+0.14, 0), 0.018, 0.022, 10, true, true)

	// Long weathered oak handle.
	wood.addFrustum(toWorld(0, barY+0.12, 0), toWorld(0, barY+1.48, 0), 0.019, 0.017, 10, true, true)
	// Slight rounded pommel cap at handle end.
	wood.addFrustum(toWorld(0, barY+1.48, 0), toWorld(0, barY+1.52, 0), 0.017, 0.009, 10, false, true)
}

func mhybAddPumpkin(pumpkin, wood *mhybBuilder, center, radii [3]float64, ribs int) {
	const (
		slices = 24
		stacks = 12
	)
	sample := func(theta, phi float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		rib := 1.0 + 0.085*math.Cos(float64(ribs)*theta)*sp
		dimple := 1.0 - 0.16*math.Pow(math.Abs(cp), 4.0)
		return [3]float64{
			center[0] + radii[0]*rib*sp*math.Cos(theta),
			center[1] + radii[1]*dimple*cp,
			center[2] + radii[2]*rib*sp*math.Sin(theta),
		}
	}

	grid := make([][]uint32, stacks+1)
	const eps = 1e-3
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			p := sample(theta, phi)
			var n [3]float64
			if st == 0 {
				n = [3]float64{0, 1, 0}
			} else if st == stacks {
				n = [3]float64{0, -1, 0}
			} else {
				dTheta := mhybVecSub(sample(theta+eps, phi), sample(theta-eps, phi))
				dPhi := mhybVecSub(sample(theta, phi+eps), sample(theta, phi-eps))
				n = mhybVecCross(dTheta, dPhi)
				if mhybVecDot(n, mhybVecSub(p, center)) < 0 {
					n = mhybVecScale(n, -1)
				}
			}
			row[sl] = pumpkin.addVert(p, n, u, 1.0-v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				pumpkin.addTri(v00, v10, v01)
			}
			if st < stacks-1 {
				pumpkin.addTri(v10, v11, v01)
			}
		}
	}

	// Curved woody pumpkin stem.
	stemBase := [3]float64{center[0], center[1] + radii[1]*0.80, center[2]}
	stemMid := [3]float64{center[0] + radii[0]*0.06, center[1] + radii[1]*1.10, center[2] + radii[2]*0.04}
	stemTip := [3]float64{center[0] + radii[0]*0.16, center[1] + radii[1]*1.22, center[2] + radii[2]*0.08}
	wood.addFrustum(stemBase, stemMid, radii[0]*0.11, radii[0]*0.075, 7, true, false)
	wood.addFrustum(stemMid, stemTip, radii[0]*0.075, radii[0]*0.045, 7, false, true)
}

func mhybAddBarnLantern(wood, iron, glow *mhybBuilder, base [3]float64) {
	// Wooden lantern base and top frame.
	wood.addBox([3]float64{base[0], base[1] + 0.02, base[2]}, [3]float64{0.18, 0.04, 0.18})
	wood.addBox([3]float64{base[0], base[1] + 0.25, base[2]}, [3]float64{0.19, 0.03, 0.19})

	// Four corner wooden posts.
	for _, sx := range []float64{-0.075, 0.075} {
		for _, sz := range []float64{-0.075, 0.075} {
			wood.addBox([3]float64{base[0] + sx, base[1] + 0.14, base[2] + sz}, [3]float64{0.022, 0.20, 0.022})
		}
	}

	// Warm glowing glass core inside the lantern.
	glow.addFrustum(
		[3]float64{base[0], base[1] + 0.045, base[2]},
		[3]float64{base[0], base[1] + 0.23, base[2]},
		0.055, 0.055, 10, true, true,
	)

	// Forged iron vent cap and hanging ring.
	iron.addFrustum(
		[3]float64{base[0], base[1] + 0.265, base[2]},
		[3]float64{base[0], base[1] + 0.34, base[2]},
		0.085, 0.025, 8, true, true,
	)
	iron.addTorusRing([3]float64{base[0], base[1] + 0.365, base[2]}, [3]float64{0, 0, 1}, 0.032, 0.007, 14, 6)
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh builder (mhybBuilder)
// -----------------------------------------------------------------------------

type mhybBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mhybBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mhybVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mhybBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mhybBuilder) groundAndScale(shiftY, scale float64) {
	s := float32(scale)
	sy := float32(shiftY)
	for i := range b.pos {
		b.pos[i].X *= s
		b.pos[i].Y = (b.pos[i].Y + sy) * s
		b.pos[i].Z *= s
	}
}

func (b *mhybBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func (b *mhybBuilder) addBox(center, size [3]float64) {
	b.addOrientedBox(
		center,
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		[3]float64{size[0] * 0.5, size[1] * 0.5, size[2] * 0.5},
	)
}

func (b *mhybBuilder) addOrientedBox(center, xAxis, yAxis, zAxis, half [3]float64) {
	ux := mhybVecNorm(xAxis)
	uy := mhybVecNorm(yAxis)
	uz := mhybVecNorm(zAxis)

	corner := func(sx, sy, sz float64) [3]float64 {
		return mhybVecAdd(
			center,
			mhybVecAdd(
				mhybVecScale(ux, sx*half[0]),
				mhybVecAdd(mhybVecScale(uy, sy*half[1]), mhybVecScale(uz, sz*half[2])),
			),
		)
	}

	faces := []struct {
		n [3]float64
		c [4][3]float64
	}{
		{ux, [4][3]float64{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)}},
		{mhybVecScale(ux, -1), [4][3]float64{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)}},
		{uy, [4][3]float64{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)}},
		{mhybVecScale(uy, -1), [4][3]float64{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)}},
		{uz, [4][3]float64{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}},
		{mhybVecScale(uz, -1), [4][3]float64{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)}},
	}

	for _, f := range faces {
		v0 := b.addVert(f.c[0], f.n, 0, 0)
		v1 := b.addVert(f.c[1], f.n, 1, 0)
		v2 := b.addVert(f.c[2], f.n, 1, 1)
		v3 := b.addVert(f.c[3], f.n, 0, 1)
		b.addTri(v0, v1, v2)
		b.addTri(v0, v2, v3)
	}
}

func (b *mhybBuilder) addFrustum(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mhybVecSub(p1, p0)
	length := mhybVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mhybVecScale(delta, 1.0/length)
	uAxis, vAxis := mhybOrthoBasis(axis)
	slope := (r0 - r1) / length

	bot := make([]uint32, sides+1)
	top := make([]uint32, sides+1)
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mhybVecAdd(mhybVecScale(uAxis, ca), mhybVecScale(vAxis, sa))
		n := mhybVecNorm(mhybVecAdd(radial, mhybVecScale(axis, slope)))
		bot[i] = b.addVert(mhybVecAdd(p0, mhybVecScale(radial, r0)), n, u, 0)
		top[i] = b.addVert(mhybVecAdd(p1, mhybVecScale(radial, r1)), n, u, 1)
	}
	for i := 0; i < sides; i++ {
		b.addTri(bot[i], bot[i+1], top[i+1])
		b.addTri(bot[i], top[i+1], top[i])
	}

	if capStart && r0 > 1e-6 {
		n := mhybVecScale(axis, -1)
		c := b.addVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mhybVecAdd(mhybVecScale(uAxis, ca), mhybVecScale(vAxis, sa))
			ring[i] = b.addVert(mhybVecAdd(p0, mhybVecScale(radial, r0)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(c, ring[i+1], ring[i])
		}
	}
	if capEnd && r1 > 1e-6 {
		n := axis
		c := b.addVert(p1, n, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) / float64(sides) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mhybVecAdd(mhybVecScale(uAxis, ca), mhybVecScale(vAxis, sa))
			ring[i] = b.addVert(mhybVecAdd(p1, mhybVecScale(radial, r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(c, ring[i], ring[i+1])
		}
	}
}

func (b *mhybBuilder) addTorusRing(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mhybVecNorm(axis)
	uAxis, vAxis := mhybOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		radial := mhybVecAdd(mhybVecScale(uAxis, math.Cos(theta)), mhybVecScale(vAxis, math.Sin(theta)))
		ringCenter := mhybVecAdd(center, mhybVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			n := mhybVecAdd(mhybVecScale(radial, math.Cos(phi)), mhybVecScale(ax, math.Sin(phi)))
			p := mhybVecAdd(ringCenter, mhybVecScale(n, minorR))
			row[j] = b.addVert(p, n, u*4.0, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i][j]
			v10 := grid[i+1][j]
			v01 := grid[i][j+1]
			v11 := grid[i+1][j+1]
			b.addTri(v00, v10, v11)
			b.addTri(v00, v11, v01)
		}
	}
}

func (b *mhybBuilder) addStrawTuft(origin, dir [3]float64, length, radius float64, blades int, rng *mhybRNG) {
	axis := mhybVecNorm(dir)
	uAxis, vAxis := mhybOrthoBasis(axis)
	for i := 0; i < blades; i++ {
		ang := float64(i)/float64(blades)*2*math.Pi + rng.rangeF(-0.25, 0.25)
		splay := rng.rangeF(0.22, 0.52)
		bladeLen := length * rng.rangeF(0.75, 1.15)
		radial := mhybVecAdd(mhybVecScale(uAxis, math.Cos(ang)), mhybVecScale(vAxis, math.Sin(ang)))
		stalkDir := mhybVecNorm(mhybVecAdd(axis, mhybVecScale(radial, splay)))
		start := mhybVecAdd(origin, mhybVecScale(radial, radius*1.8))
		end := mhybVecAdd(start, mhybVecScale(stalkDir, bladeLen))
		b.addFrustum(start, end, radius, radius*0.25, 4, true, true)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, math, color, and atomic file helpers
// -----------------------------------------------------------------------------

type mhybRNG struct {
	state uint64
}

func mhybNewRNG(seed int64) *mhybRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mhybRNG{state: s}
}

func (r *mhybRNG) nextFloat64() float64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(1<<53)
}

func (r *mhybRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat64()
}

func mhybOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mhybVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mhybVecNorm(mhybVecCross(ref, axis))
	vAxis := mhybVecNorm(mhybVecCross(axis, uAxis))
	return uAxis, vAxis
}

func mhybCombinedBounds(builders ...*mhybBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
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
	return bMin, bMax
}

func mhybParseHexColor(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, errors.New("expected #RRGGBB hex color")
	}
	r := mhybSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mhybSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mhybSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mhybSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhybCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mhybVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mhybVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mhybVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mhybVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mhybVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mhybVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mhybVecNorm(a [3]float64) [3]float64 {
	l := mhybVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mhybWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhaybale-*.tmp")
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
