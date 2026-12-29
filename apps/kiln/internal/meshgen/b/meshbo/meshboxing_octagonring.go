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

// moctgCommand builds the mma, underground and cyber-octagon styles of kiln gen mesh boxing, the models kiln gen mesh octagonring made before it was merged into boxing.
var moctgCommand = &clikit.Command{
	Name:   "meshboxing",
	Define: moctgDefine,
}

const (
	moctgStyleMMA         = "mma"
	moctgStyleUnderground = "underground"
	moctgStyleCyber       = "cyber"

	moctgDefaultStyle = moctgStyleMMA
	moctgDefaultOpen  = 0.0
	moctgDefaultLit   = true
	moctgDefaultSeed  = int64(1)

	moctgMaxDim = 100.0
)

type moctgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type moctgReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type moctgResult struct {
	clikit.Result
	moctgReport
}

func moctgDefaultOptions() moctgOptions {
	return moctgOptions{
		Style: moctgDefaultStyle,
		Open:  moctgDefaultOpen,
		Lit:   moctgDefaultLit,
		Seed:  moctgDefaultSeed,
	}
}

func moctgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := moctgDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "combat octagon `style`: mma, underground, or cyber")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", defaults.Open, "fighter entry gate door swing `fraction` in [0.0, 1.0] (0.0 closed, 1.0 open)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable emissive broadcast LEDs, underground floodlights, or cyber neon barriers")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for ringside prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boxing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boxing needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case moctgStyleMMA, moctgStyleUnderground, moctgStyleCyber:
		default:
			return clikit.Usagef("-style must be mma, underground, or cyber, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > moctgMaxDim) {
			return clikit.Usagef("-width must be finite and in (0, %g], got %v", moctgMaxDim, width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > moctgMaxDim) {
			return clikit.Usagef("-depth must be finite and in (0, %g], got %v", moctgMaxDim, depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > moctgMaxDim) {
			return clikit.Usagef("-height must be finite and in (0, %g], got %v", moctgMaxDim, height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0.0 || openAmt > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", openAmt)
		}

		opts := moctgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := moctgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := moctgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboxing"},
			moctgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func moctgWriteGLB(outPath string, opts moctgOptions) (moctgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return moctgReport{}, errors.New("gen mesh boxing: output path is required")
	}
	built, rep, err := moctgBuildScene(opts)
	if err != nil {
		return moctgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return moctgReport{}, fmt.Errorf("gen mesh boxing: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return moctgReport{}, fmt.Errorf("gen mesh boxing: mkdir: %w", err)
	}
	if err := moctgWriteFileAtomic(outPath, glbBytes); err != nil {
		return moctgReport{}, fmt.Errorf("gen mesh boxing: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func moctgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-moctg-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

// --- Geometry container and material slots ---

type moctgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type moctgSlot struct {
	name        string
	color       [4]float64
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
	sub         *moctgSubmesh
}

type moctgBuilder struct {
	matCanvas    *moctgSubmesh
	apronSkirt   *moctgSubmesh
	steelFrame   *moctgSubmesh
	fenceMesh    *moctgSubmesh
	padBlack     *moctgSubmesh
	padRed       *moctgSubmesh
	padBlue      *moctgSubmesh
	stepTread    *moctgSubmesh
	accentTrim   *moctgSubmesh
	ledPrimary   *moctgSubmesh
	ledSecondary *moctgSubmesh
	rng          *rand.Rand
}

func moctgNewBuilder(seed int64) *moctgBuilder {
	return &moctgBuilder{
		matCanvas:    &moctgSubmesh{},
		apronSkirt:   &moctgSubmesh{},
		steelFrame:   &moctgSubmesh{},
		fenceMesh:    &moctgSubmesh{},
		padBlack:     &moctgSubmesh{},
		padRed:       &moctgSubmesh{},
		padBlue:      &moctgSubmesh{},
		stepTread:    &moctgSubmesh{},
		accentTrim:   &moctgSubmesh{},
		ledPrimary:   &moctgSubmesh{},
		ledSecondary: &moctgSubmesh{},
		rng:          rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

type moctgSpec struct {
	rCage     float64 // inner cage vertex circumradius
	rApron    float64 // outer catwalk apron vertex circumradius
	deckY     float64 // combat mat top elevation
	cageH     float64 // fence height above combat mat
	postR     float64 // vertical corner post radius
	padR      float64 // corner bumper pad thickness
	railR     float64 // top padded rail radius
	stairLen  float64 // staircase horizontal run
	stairW    float64 // staircase width
	numSteps  int     // staircase step count
	wirePairs int     // diagonal chain-link pairs per fence panel
}

func moctgStyleSpec(style string) moctgSpec {
	switch style {
	case moctgStyleUnderground:
		return moctgSpec{
			rCage:     4.00,
			rApron:    4.68,
			deckY:     0.78,
			cageH:     2.05,
			postR:     0.075,
			padR:      0.13,
			railR:     0.055,
			stairLen:  1.15,
			stairW:    1.05,
			numSteps:  4,
			wirePairs: 8,
		}
	case moctgStyleCyber:
		return moctgSpec{
			rCage:     4.50,
			rApron:    5.35,
			deckY:     0.95,
			cageH:     1.95,
			postR:     0.085,
			padR:      0.14,
			railR:     0.060,
			stairLen:  1.35,
			stairW:    1.20,
			numSteps:  5,
			wirePairs: 0,
		}
	default: // moctgStyleMMA
		return moctgSpec{
			rCage:     4.60,
			rApron:    5.45,
			deckY:     1.05,
			cageH:     1.85,
			postR:     0.080,
			padR:      0.15,
			railR:     0.068,
			stairLen:  1.40,
			stairW:    1.22,
			numSteps:  5,
			wirePairs: 9,
		}
	}
}

func moctgBuildScene(opts moctgOptions) (*scenemodel.Built, moctgReport, error) {
	b := moctgNewBuilder(opts.Seed)
	spec := moctgStyleSpec(opts.Style)

	switch opts.Style {
	case moctgStyleMMA, moctgStyleUnderground, moctgStyleCyber:
		moctgBuildArena(b, opts, spec)
	default:
		return nil, moctgReport{}, fmt.Errorf("gen mesh boxing: unsupported style %q", opts.Style)
	}

	slots := moctgStyleSlots(b, opts)

	// Compute raw bounds to apply optional width/depth/height overrides and ground on Y=0.
	rawMin, rawMax := moctgComputeBounds(slots)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := math.Inf(1)

	for _, sl := range slots {
		for i := range sl.sub.positions {
			p := sl.sub.positions[i]
			x := (float64(p.X) - cx) * sx
			y := float64(p.Y) * sy
			z := (float64(p.Z) - cz) * sz
			sl.sub.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			if y < minY {
				minY = y
			}
			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := sl.sub.normals[i]
				sl.sub.normals[i] = moctgNorm3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			}
		}
	}

	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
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
				W: float32(sl.color[3]),
			},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	nodeName := "octagon_ring_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, moctgReport{}, fmt.Errorf("gen mesh boxing: build scene graph: %w", err)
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
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := moctgComputeBounds(slots)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := moctgReport{
		Style:     opts.Style,
		Width:     bMax[0] - bMin[0],
		Depth:     bMax[2] - bMin[2],
		Height:    bMax[1] - bMin[1],
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func moctgStyleSlots(b *moctgBuilder, opts moctgOptions) []moctgSlot {
	switch opts.Style {
	case moctgStyleUnderground:
		ledPrimColor := [4]float64{0.62, 0.58, 0.50, 1.0}
		ledPrimEmissive := math3d.Vec3{}
		ledSecColor := [4]float64{0.58, 0.36, 0.14, 1.0}
		ledSecEmissive := math3d.Vec3{}
		if opts.Lit {
			ledPrimColor = [4]float64{1.0, 0.92, 0.72, 1.0}
			ledPrimEmissive = math3d.Vec3{X: 1.55, Y: 1.25, Z: 0.72}
			ledSecColor = [4]float64{1.0, 0.56, 0.12, 1.0}
			ledSecEmissive = math3d.Vec3{X: 1.20, Y: 0.55, Z: 0.08}
		}
		return []moctgSlot{
			{name: "mat_canvas", color: [4]float64{0.24, 0.23, 0.22, 1.0}, roughness: 0.92, metallic: 0.0, alphaMode: render3d.AlphaOpaque, sub: b.matCanvas},
			{name: "apron_skirt", color: [4]float64{0.26, 0.25, 0.23, 1.0}, roughness: 0.90, metallic: 0.12, alphaMode: render3d.AlphaOpaque, sub: b.apronSkirt},
			{name: "steel_frame", color: [4]float64{0.34, 0.20, 0.14, 1.0}, roughness: 0.72, metallic: 0.68, alphaMode: render3d.AlphaOpaque, sub: b.steelFrame},
			{name: "fence_mesh", color: [4]float64{0.42, 0.36, 0.31, 1.0}, roughness: 0.65, metallic: 0.78, alphaMode: render3d.AlphaOpaque, sub: b.fenceMesh},
			{name: "pad_black", color: [4]float64{0.14, 0.12, 0.11, 1.0}, roughness: 0.78, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padBlack},
			{name: "pad_red", color: [4]float64{0.58, 0.16, 0.13, 1.0}, roughness: 0.74, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padRed},
			{name: "pad_blue", color: [4]float64{0.16, 0.28, 0.48, 1.0}, roughness: 0.74, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padBlue},
			{name: "step_tread", color: [4]float64{0.38, 0.36, 0.33, 1.0}, roughness: 0.68, metallic: 0.76, alphaMode: render3d.AlphaOpaque, sub: b.stepTread},
			{name: "accent_trim", color: [4]float64{0.66, 0.50, 0.18, 1.0}, roughness: 0.62, metallic: 0.52, alphaMode: render3d.AlphaOpaque, sub: b.accentTrim},
			{name: "led_primary", color: ledPrimColor, roughness: 0.18, metallic: 0.05, emissive: ledPrimEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledPrimary},
			{name: "led_secondary", color: ledSecColor, roughness: 0.22, metallic: 0.05, emissive: ledSecEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledSecondary},
		}

	case moctgStyleCyber:
		barrierColor := [4]float64{0.14, 0.44, 0.52, 0.20}
		barrierEmissive := math3d.Vec3{}
		ledPrimColor := [4]float64{0.18, 0.42, 0.50, 1.0}
		ledPrimEmissive := math3d.Vec3{}
		ledSecColor := [4]float64{0.46, 0.18, 0.38, 1.0}
		ledSecEmissive := math3d.Vec3{}
		if opts.Lit {
			barrierColor = [4]float64{0.12, 0.88, 1.0, 0.26}
			barrierEmissive = math3d.Vec3{X: 0.18, Y: 0.95, Z: 1.25}
			ledPrimColor = [4]float64{0.18, 0.95, 1.0, 1.0}
			ledPrimEmissive = math3d.Vec3{X: 0.20, Y: 1.45, Z: 1.80}
			ledSecColor = [4]float64{1.0, 0.22, 0.78, 1.0}
			ledSecEmissive = math3d.Vec3{X: 1.65, Y: 0.24, Z: 1.20}
		}
		return []moctgSlot{
			{name: "mat_canvas", color: [4]float64{0.12, 0.14, 0.18, 1.0}, roughness: 0.44, metallic: 0.28, alphaMode: render3d.AlphaOpaque, sub: b.matCanvas},
			{name: "apron_skirt", color: [4]float64{0.15, 0.17, 0.22, 1.0}, roughness: 0.36, metallic: 0.78, alphaMode: render3d.AlphaOpaque, sub: b.apronSkirt},
			{name: "steel_frame", color: [4]float64{0.20, 0.22, 0.27, 1.0}, roughness: 0.28, metallic: 0.88, alphaMode: render3d.AlphaOpaque, sub: b.steelFrame},
			{name: "fence_mesh", color: barrierColor, roughness: 0.10, metallic: 0.05, emissive: barrierEmissive, alphaMode: render3d.AlphaBlend, doubleSided: true, sub: b.fenceMesh},
			{name: "pad_black", color: [4]float64{0.10, 0.11, 0.14, 1.0}, roughness: 0.38, metallic: 0.32, alphaMode: render3d.AlphaOpaque, sub: b.padBlack},
			{name: "pad_red", color: [4]float64{0.84, 0.14, 0.54, 1.0}, roughness: 0.30, metallic: 0.36, alphaMode: render3d.AlphaOpaque, sub: b.padRed},
			{name: "pad_blue", color: [4]float64{0.10, 0.72, 0.92, 1.0}, roughness: 0.30, metallic: 0.36, alphaMode: render3d.AlphaOpaque, sub: b.padBlue},
			{name: "step_tread", color: [4]float64{0.52, 0.58, 0.66, 1.0}, roughness: 0.22, metallic: 0.92, alphaMode: render3d.AlphaOpaque, sub: b.stepTread},
			{name: "accent_trim", color: [4]float64{0.76, 0.82, 0.90, 1.0}, roughness: 0.26, metallic: 0.82, alphaMode: render3d.AlphaOpaque, sub: b.accentTrim},
			{name: "led_primary", color: ledPrimColor, roughness: 0.12, metallic: 0.05, emissive: ledPrimEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledPrimary},
			{name: "led_secondary", color: ledSecColor, roughness: 0.14, metallic: 0.05, emissive: ledSecEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledSecondary},
		}

	default: // moctgStyleMMA
		ledPrimColor := [4]float64{0.78, 0.80, 0.84, 1.0}
		ledPrimEmissive := math3d.Vec3{}
		ledSecColor := [4]float64{0.70, 0.24, 0.20, 1.0}
		ledSecEmissive := math3d.Vec3{}
		if opts.Lit {
			ledPrimColor = [4]float64{0.98, 0.98, 1.0, 1.0}
			ledPrimEmissive = math3d.Vec3{X: 1.25, Y: 1.28, Z: 1.40}
			ledSecColor = [4]float64{1.0, 0.28, 0.22, 1.0}
			ledSecEmissive = math3d.Vec3{X: 1.35, Y: 0.26, Z: 0.18}
		}
		return []moctgSlot{
			{name: "mat_canvas", color: [4]float64{0.78, 0.79, 0.81, 1.0}, roughness: 0.86, metallic: 0.0, alphaMode: render3d.AlphaOpaque, sub: b.matCanvas},
			{name: "apron_skirt", color: [4]float64{0.11, 0.12, 0.15, 1.0}, roughness: 0.72, metallic: 0.04, alphaMode: render3d.AlphaOpaque, sub: b.apronSkirt},
			{name: "steel_frame", color: [4]float64{0.14, 0.15, 0.17, 1.0}, roughness: 0.35, metallic: 0.84, alphaMode: render3d.AlphaOpaque, sub: b.steelFrame},
			{name: "fence_mesh", color: [4]float64{0.10, 0.10, 0.11, 1.0}, roughness: 0.42, metallic: 0.70, alphaMode: render3d.AlphaOpaque, sub: b.fenceMesh},
			{name: "pad_black", color: [4]float64{0.09, 0.09, 0.10, 1.0}, roughness: 0.56, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padBlack},
			{name: "pad_red", color: [4]float64{0.82, 0.12, 0.14, 1.0}, roughness: 0.48, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padRed},
			{name: "pad_blue", color: [4]float64{0.12, 0.32, 0.78, 1.0}, roughness: 0.48, metallic: 0.02, alphaMode: render3d.AlphaOpaque, sub: b.padBlue},
			{name: "step_tread", color: [4]float64{0.66, 0.69, 0.73, 1.0}, roughness: 0.30, metallic: 0.86, alphaMode: render3d.AlphaOpaque, sub: b.stepTread},
			{name: "accent_trim", color: [4]float64{0.91, 0.89, 0.85, 1.0}, roughness: 0.62, metallic: 0.04, alphaMode: render3d.AlphaOpaque, sub: b.accentTrim},
			{name: "led_primary", color: ledPrimColor, roughness: 0.16, metallic: 0.05, emissive: ledPrimEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledPrimary},
			{name: "led_secondary", color: ledSecColor, roughness: 0.20, metallic: 0.05, emissive: ledSecEmissive, alphaMode: render3d.AlphaOpaque, sub: b.ledSecondary},
		}
	}
}

// --- Arena assembly ---

func moctgOctVert(r float64, idx int) (float64, float64) {
	angle := (float64(idx) + 0.5) * (math.Pi / 4.0)
	return r * math.Cos(angle), r * math.Sin(angle)
}

func moctgBuildArena(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	moctgBuildPlatform(b, opts, spec)
	moctgBuildCornerPosts(b, opts, spec)
	moctgBuildFencePanels(b, opts, spec)
	moctgBuildStaircases(b, opts, spec)
	moctgBuildRingsideProps(b, opts, spec)

	switch opts.Style {
	case moctgStyleUnderground:
		moctgBuildUndergroundRigging(b, spec)
	case moctgStyleCyber:
		moctgBuildCyberDetails(b, spec)
	default:
		moctgBuildMMADetails(b, spec)
	}
}

// moctgBuildPlatform builds the elevated octagonal combat mat, under-deck structural support,
// outer catwalk apron, and lower skirt grounded at Y=0.
func moctgBuildPlatform(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	deckY := spec.deckY
	matThickness := 0.14
	apronY := deckY - 0.04

	// Central combat mat platform.
	moctgAddOctagonPrism(b.matCanvas, 0, 0, deckY-matThickness, deckY, spec.rCage+0.05, spec.rCage+0.05)

	// Mat perimeter foam edge collar.
	moctgAddOctagonRing(b.padBlack, 0, 0, deckY-0.06, deckY+0.015, spec.rCage-0.06, spec.rCage+0.08)

	// Outer catwalk deck ring.
	moctgAddOctagonRing(b.apronSkirt, 0, 0, apronY-0.16, apronY, spec.rCage+0.04, spec.rApron)

	// Outer steel catwalk trim rail lip.
	moctgAddOctagonRing(b.steelFrame, 0, 0, apronY-0.18, apronY+0.012, spec.rApron-0.06, spec.rApron+0.025)

	// Lower skirt fascia wrapping the platform from Y=0.05 to apron underside.
	moctgAddOctagonRing(b.apronSkirt, 0, 0, 0.05, apronY-0.15, spec.rApron-0.28, spec.rApron-0.08)

	// Grounded perimeter steel kick-plate at Y=0.
	moctgAddOctagonRing(b.steelFrame, 0, 0, 0.0, 0.06, spec.rApron-0.30, spec.rApron-0.06)

	// Central structural support plinth grounded at Y=0.
	moctgAddOctagonPrism(b.steelFrame, 0, 0, 0.0, deckY-matThickness+0.02, spec.rCage*0.42, spec.rCage*0.46)

	// 8 radial support legs & gusset beams from center plinth to corner bases.
	for i := 0; i < 8; i++ {
		vx, vz := moctgOctVert(spec.rCage, i)
		ax, az := moctgOctVert(spec.rApron-0.10, i)
		dir := moctgVec3{X: vx, Y: 0, Z: vz}.norm()
		tan := moctgVec3{X: -dir.Z, Y: 0, Z: dir.X}

		// Vertical steel support column under each corner post, grounded at Y=0.
		moctgAddCylinder(b.steelFrame,
			moctgVec3{X: vx, Y: 0.0, Z: vz},
			moctgVec3{X: vx, Y: deckY - 0.04, Z: vz},
			spec.postR*1.25, spec.postR*1.15, 8, true, true)

		// Steel floor baseplate under each corner column.
		moctgAddOrientedBox(b.stepTread,
			moctgVec3{X: vx, Y: 0.015, Z: vz},
			dir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.16, 0.015, 0.16)

		// Radial under-deck steel beam from plinth to outer apron.
		midR := 0.5 * (spec.rCage*0.40 + spec.rApron - 0.12)
		beamLen := (spec.rApron - 0.12) - spec.rCage*0.40
		moctgAddOrientedBox(b.steelFrame,
			moctgVec3{X: dir.X * midR, Y: apronY - 0.24, Z: dir.Z * midR},
			dir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.5*beamLen, 0.07, 0.05)

		// Outer apron vertical rib at each corner.
		moctgAddOrientedBox(b.steelFrame,
			moctgVec3{X: ax, Y: 0.5 * (apronY - 0.08), Z: az},
			dir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.045, 0.5*(apronY-0.08), 0.065)
	}

	// Style-specific deck floor markings.
	switch opts.Style {
	case moctgStyleMMA:
		// Center championship octagonal logo ring and outer warning track.
		moctgAddOctagonRing(b.accentTrim, 0, 0, deckY, deckY+0.004, 1.05, 1.24)
		moctgAddOctagonRing(b.padRed, 0, 0, deckY, deckY+0.003, 0.85, 0.96)
		moctgAddOctagonRing(b.accentTrim, 0, 0, deckY, deckY+0.003, spec.rCage-0.68, spec.rCage-0.58)
		// Broadcast corner apron stripes (Red East, Blue West).
		moctgAddCornerMatStripe(b.padRed, spec.rCage-0.55, deckY, 0)
		moctgAddCornerMatStripe(b.padBlue, spec.rCage-0.55, deckY, 4)

	case moctgStyleUnderground:
		// Worn painted octagon center ring and gritty catwalk steel grates.
		moctgAddOctagonRing(b.accentTrim, 0, 0, deckY, deckY+0.004, 1.10, 1.25)
		moctgAddOctagonRing(b.stepTread, 0, 0, apronY, apronY+0.008, spec.rCage+0.14, spec.rApron-0.10)
		// Industrial concrete-style corner bumper blocks grounded at Y=0.
		for i := 0; i < 8; i++ {
			bx, bz := moctgOctVert(spec.rApron-0.04, i)
			dir := moctgVec3{X: bx, Y: 0, Z: bz}.norm()
			tan := moctgVec3{X: -dir.Z, Y: 0, Z: dir.X}
			moctgAddOrientedBox(b.apronSkirt,
				moctgVec3{X: bx, Y: 0.14, Z: bz},
				dir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
				0.18, 0.14, 0.20)
		}

	case moctgStyleCyber:
		// Illuminated hexagonal floor grid inlaid into the combat deck.
		moctgBuildCyberHexFloor(b, spec)
		// Glowing neon catwalk rim strips.
		moctgAddOctagonRing(b.ledPrimary, 0, 0, apronY+0.004, apronY+0.018, spec.rApron-0.14, spec.rApron-0.07)
		moctgAddOctagonRing(b.ledSecondary, 0, 0, 0.14, 0.21, spec.rApron-0.08, spec.rApron-0.04)
	}
}

func moctgAddCornerMatStripe(sub *moctgSubmesh, r float64, deckY float64, side int) {
	v0x, v0z := moctgOctVert(r, (side+7)%8)
	v1x, v1z := moctgOctVert(r, side)
	mid := moctgVec3{X: 0.5 * (v0x + v1x), Y: deckY + 0.004, Z: 0.5 * (v0z + v1z)}
	edge := moctgVec3{X: v1x - v0x, Y: 0, Z: v1z - v0z}
	edgeLen := edge.len()
	tan := edge.norm()
	rad := moctgVec3{X: mid.X, Y: 0, Z: mid.Z}.norm()
	moctgAddOrientedBox(sub, mid, rad, moctgVec3{X: 0, Y: 1, Z: 0}, tan, 0.10, 0.004, 0.34*edgeLen)
}

func moctgBuildCyberHexFloor(b *moctgBuilder, spec moctgSpec) {
	deckY := spec.deckY
	hexR := 0.62
	maxR := spec.rCage - 0.55
	dx := 1.5 * hexR
	dz := math.Sqrt(3.0) * hexR

	for q := -5; q <= 5; q++ {
		for r := -5; r <= 5; r++ {
			cx := float64(q) * dx
			cz := float64(r)*dz + float64(q&1)*0.5*dz
			if math.Hypot(cx, cz)+hexR*0.6 > maxR {
				continue
			}
			// Emit 6 thin glowing hex perimeter segments.
			for k := 0; k < 6; k++ {
				a0 := float64(k) * math.Pi / 3.0
				a1 := float64(k+1) * math.Pi / 3.0
				p0 := moctgVec3{X: cx + hexR*0.92*math.Cos(a0), Y: deckY + 0.005, Z: cz + hexR*0.92*math.Sin(a0)}
				p1 := moctgVec3{X: cx + hexR*0.92*math.Cos(a1), Y: deckY + 0.005, Z: cz + hexR*0.92*math.Sin(a1)}
				mid := p0.add(p1).scale(0.5)
				seg := p1.sub(p0)
				segLen := seg.len()
				if segLen < 1e-4 {
					continue
				}
				dir := seg.norm()
				side := moctgVec3{X: -dir.Z, Y: 0, Z: dir.X}
				moctgAddOrientedBox(b.ledPrimary, mid, dir, moctgVec3{X: 0, Y: 1, Z: 0}, side, 0.5*segLen, 0.005, 0.014)
			}
		}
	}
	// Outer luminous octagon border on mat.
	moctgAddOctagonRing(b.ledPrimary, 0, 0, deckY, deckY+0.008, spec.rCage-0.36, spec.rCage-0.28)
}

// moctgBuildCornerPosts builds the 8 vertical structural posts, padded corner bumpers
// (red corners 0 & 7, blue corners 3 & 4, black neutral corners), and corner brackets.
func moctgBuildCornerPosts(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	deckY := spec.deckY
	topY := deckY + spec.cageH

	for i := 0; i < 8; i++ {
		vx, vz := moctgOctVert(spec.rCage, i)
		outDir := moctgVec3{X: vx, Y: 0, Z: vz}.norm()
		inDir := outDir.scale(-1)
		tan := moctgVec3{X: -outDir.Z, Y: 0, Z: outDir.X}

		// Main vertical structural steel post (slightly outside the cage vertex line).
		postPos := moctgVec3{X: vx + outDir.X*0.04, Y: 0, Z: vz + outDir.Z*0.04}
		postTopY := topY + 0.08
		if opts.Style == moctgStyleUnderground {
			postTopY = topY + 0.96
		} else if opts.Style == moctgStyleCyber {
			postTopY = topY + 0.76
		}
		moctgAddCylinder(b.steelFrame,
			moctgVec3{X: postPos.X, Y: deckY - 0.06, Z: postPos.Z},
			moctgVec3{X: postPos.X, Y: postTopY, Z: postPos.Z},
			spec.postR, spec.postR*0.95, 10, true, true)

		// Outer diagonal gusset brace anchoring post to catwalk deck.
		moctgAddCylinder(b.steelFrame,
			moctgVec3{X: vx + outDir.X*0.44, Y: deckY - 0.04, Z: vz + outDir.Z*0.44},
			moctgVec3{X: postPos.X, Y: deckY + 0.52, Z: postPos.Z},
			0.036, 0.036, 8, true, true)

		// Corner bumper pad color assignment: Red corners (7, 0), Blue corners (3, 4), Black neutral (1, 2, 5, 6).
		padSub := b.padBlack
		if i == 0 || i == 7 {
			padSub = b.padRed
		} else if i == 3 || i == 4 {
			padSub = b.padBlue
		}

		// Thick contoured corner bumper pad facing inward into the combat arena.
		padCenter := moctgVec3{
			X: vx + inDir.X*(spec.padR*0.55),
			Y: deckY + 0.5*spec.cageH,
			Z: vz + inDir.Z*(spec.padR*0.55),
		}
		moctgAddOrientedBox(padSub, padCenter,
			outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			spec.padR*0.62, 0.5*spec.cageH-0.04, spec.padR*0.96)

		// Rounded inner bumper cushion cylinder for beveled combat-safe corner profile.
		moctgAddCylinder(padSub,
			moctgVec3{X: vx + inDir.X*(spec.padR*0.92), Y: deckY + 0.04, Z: vz + inDir.Z*(spec.padR*0.92)},
			moctgVec3{X: vx + inDir.X*(spec.padR*0.92), Y: topY - 0.04, Z: vz + inDir.Z*(spec.padR*0.92)},
			spec.padR*0.52, spec.padR*0.52, 10, true, true)

		// Sponsor / structural accent bands wrapped at lower and upper thirds of each bumper pad.
		for _, frac := range []float64{0.26, 0.74} {
			bandY := deckY + frac*spec.cageH
			moctgAddOrientedBox(b.accentTrim,
				moctgVec3{X: padCenter.X + inDir.X*0.02, Y: bandY, Z: padCenter.Z + inDir.Z*0.02},
				outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
				spec.padR*0.66, 0.045, spec.padR*1.02)
		}

		// Top cap on the corner bumper.
		moctgAddSphere(padSub,
			moctgVec3{X: vx + inDir.X*(spec.padR*0.65), Y: topY - 0.01, Z: vz + inDir.Z*(spec.padR*0.65)},
			spec.padR*0.85, 0.075, spec.padR*0.85, 6, 10)
	}
}

// moctgBuildFencePanels builds all 8 perimeter panels; side 0 is the hinged entry gate swung by opts.Open.
func moctgBuildFencePanels(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	for s := 0; s < 8; s++ {
		i0 := (s + 7) % 8
		i1 := s
		x0, z0 := moctgOctVert(spec.rCage, i0)
		x1, z1 := moctgOctVert(spec.rCage, i1)

		p0 := moctgVec3{X: x0, Y: spec.deckY, Z: z0}
		p1 := moctgVec3{X: x1, Y: spec.deckY, Z: z1}

		if s == 0 {
			moctgBuildHingedGate(b, opts, spec, p0, p1)
		} else {
			moctgBuildFixedPanel(b, opts, spec, s, p0, p1)
		}
	}
}

func moctgBuildFixedPanel(b *moctgBuilder, opts moctgOptions, spec moctgSpec, side int, p0, p1 moctgVec3) {
	edge := p1.sub(p0)
	fullLen := edge.len()
	dir := edge.norm()
	// Outward normal for CCW vertices around Y-up (actually moctgOctVert increases angle from +X toward +Z,
	// so edge from v7 to v0 is +Z, and outward normal is +X = (dir.Z, 0, -dir.X)? Wait:
	// dir = (0, 0, +1) -> (dir.Z, 0, -dir.X) = (+1, 0, 0) -> yes, outward!).
	out := moctgVec3{X: dir.Z, Y: 0, Z: -dir.X}.norm()

	inset := spec.padR * 0.92
	start := p0.add(dir.scale(inset))
	end := p1.sub(dir.scale(inset))
	span := fullLen - 2*inset
	if span <= 0.1 {
		return
	}

	topPadSub := b.padBlack
	if opts.Style == moctgStyleMMA && side == 4 {
		topPadSub = b.padBlue
	}
	moctgBuildPanelGeometry(b, opts, spec, start, end, dir, out, topPadSub, false)
}

// moctgBuildHingedGate builds the hinged fighter entry gate on side 0, pivoting outward around post 7.
func moctgBuildHingedGate(b *moctgBuilder, opts moctgOptions, spec moctgSpec, p0, p1 moctgVec3) {
	edge := p1.sub(p0)
	fullLen := edge.len()
	baseDir := edge.norm()
	baseOut := moctgVec3{X: baseDir.Z, Y: 0, Z: -baseDir.X}.norm()

	inset := spec.padR * 0.95
	hingePivot := p0.add(baseDir.scale(inset)).add(baseOut.scale(0.03))
	gateSpan := fullLen - 2*inset

	// 3 cylindrical steel hinge knuckles mounted at the hinge pivot.
	for _, frac := range []float64{0.16, 0.50, 0.84} {
		hy := spec.deckY + frac*spec.cageH
		moctgAddCylinder(b.stepTread,
			moctgVec3{X: hingePivot.X, Y: hy - 0.06, Z: hingePivot.Z},
			moctgVec3{X: hingePivot.X, Y: hy + 0.06, Z: hingePivot.Z},
			0.038, 0.038, 8, true, true)
	}

	// Rotate gate outward by open * 105 degrees.
	swingRad := opts.Open * (105.0 * math.Pi / 180.0)
	cosA := math.Cos(swingRad)
	sinA := math.Sin(swingRad)
	// Swinging outward rotates baseDir toward baseOut.
	gateDir := baseDir.scale(cosA).add(baseOut.scale(sinA)).norm()
	gateOut := moctgVec3{X: gateDir.Z, Y: 0, Z: -gateDir.X}.norm()

	start := hingePivot
	end := hingePivot.add(gateDir.scale(gateSpan))

	topPadSub := b.padBlack
	if opts.Style == moctgStyleMMA {
		topPadSub = b.padRed
	}
	moctgBuildPanelGeometry(b, opts, spec, start, end, gateDir, gateOut, topPadSub, true)

	// Heavy steel slide-bolt latch and outer handle at the free edge of the gate.
	latchPos := end.sub(gateDir.scale(0.10)).add(gateOut.scale(0.055))
	latchPos.Y = spec.deckY + 0.54*spec.cageH
	moctgAddOrientedBox(b.stepTread, latchPos,
		gateDir, moctgVec3{X: 0, Y: 1, Z: 0}, gateOut,
		0.11, 0.045, 0.035)
	handlePos := latchPos.add(gateOut.scale(0.05))
	moctgAddCylinder(b.stepTread,
		moctgVec3{X: handlePos.X, Y: handlePos.Y - 0.09, Z: handlePos.Z},
		moctgVec3{X: handlePos.X, Y: handlePos.Y + 0.09, Z: handlePos.Z},
		0.018, 0.018, 8, true, true)
}

func moctgBuildPanelGeometry(b *moctgBuilder, opts moctgOptions, spec moctgSpec, start, end, dir, out moctgVec3, topPadSub *moctgSubmesh, isGate bool) {
	deckY := spec.deckY
	topY := deckY + spec.cageH
	span := end.sub(start).len()
	midXZ := start.add(end).scale(0.5)

	// Bottom and top horizontal steel frame rails.
	moctgAddCylinder(b.steelFrame,
		moctgVec3{X: start.X, Y: deckY + 0.05, Z: start.Z},
		moctgVec3{X: end.X, Y: deckY + 0.05, Z: end.Z},
		0.032, 0.032, 8, true, true)
	moctgAddCylinder(b.steelFrame,
		moctgVec3{X: start.X, Y: topY - 0.05, Z: start.Z},
		moctgVec3{X: end.X, Y: topY - 0.05, Z: end.Z},
		0.032, 0.032, 8, true, true)

	// Side vertical stiles of the panel frame (especially prominent on the hinged gate).
	stileR := 0.028
	if isGate {
		stileR = 0.036
	}
	moctgAddCylinder(b.steelFrame,
		moctgVec3{X: start.X, Y: deckY + 0.04, Z: start.Z},
		moctgVec3{X: start.X, Y: topY - 0.04, Z: start.Z},
		stileR, stileR, 8, true, true)
	moctgAddCylinder(b.steelFrame,
		moctgVec3{X: end.X, Y: deckY + 0.04, Z: end.Z},
		moctgVec3{X: end.X, Y: topY - 0.04, Z: end.Z},
		stileR, stileR, 8, true, true)

	// Top padded rail cushion running along the upper edge of the panel.
	moctgAddCylinder(topPadSub,
		moctgVec3{X: start.X, Y: topY + 0.015, Z: start.Z},
		moctgVec3{X: end.X, Y: topY + 0.015, Z: end.Z},
		spec.railR, spec.railR, 10, true, true)

	if opts.Style == moctgStyleCyber {
		// Translucent glowing energy-barrier sheet.
		moctgAddOrientedBox(b.fenceMesh,
			moctgVec3{X: midXZ.X, Y: deckY + 0.5*spec.cageH, Z: midXZ.Z},
			dir, moctgVec3{X: 0, Y: 1, Z: 0}, out,
			0.5*span-0.04, 0.5*spec.cageH-0.09, 0.008)

		// 4 horizontal high-intensity glowing plasma beam rails.
		for _, frac := range []float64{0.20, 0.42, 0.64, 0.84} {
			by := deckY + frac*spec.cageH
			moctgAddCylinder(b.ledPrimary,
				moctgVec3{X: start.X, Y: by, Z: start.Z},
				moctgVec3{X: end.X, Y: by, Z: end.Z},
				0.022, 0.022, 8, true, true)
			// Emitter nodes at both ends of each beam.
			moctgAddSphere(b.ledSecondary, moctgVec3{X: start.X, Y: by, Z: start.Z}, 0.036, 0.036, 0.036, 6, 8)
			moctgAddSphere(b.ledSecondary, moctgVec3{X: end.X, Y: by, Z: end.Z}, 0.036, 0.036, 0.036, 6, 8)
		}
		return
	}

	// MMA & Underground: mid-height tension bar + crisscross diagonal chain-link wire lattice.
	moctgAddCylinder(b.steelFrame,
		moctgVec3{X: start.X, Y: deckY + 0.5*spec.cageH, Z: start.Z},
		moctgVec3{X: end.X, Y: deckY + 0.5*spec.cageH, Z: end.Z},
		0.018, 0.018, 6, true, true)

	// Diagonal chain-link rods in both directions forming crisp diamond mesh.
	yBot := deckY + 0.06
	yTop := topY - 0.06
	hSpan := yTop - yBot
	pairs := spec.wirePairs
	wireR := 0.0085
	if opts.Style == moctgStyleUnderground {
		wireR = 0.0105
	}

	// Diagonal lines parameterized along u in [0, span] and v in [0, hSpan].
	// Pitch chosen so diagonals cross at ~45 degrees.
	pitch := span / float64(pairs)
	diagCount := pairs + int(math.Ceil(hSpan/pitch))
	for k := -int(math.Ceil(hSpan / pitch)); k <= diagCount; k++ {
		uStart := float64(k) * pitch

		// +45 deg wire: (u, 0) -> (u + hSpan, hSpan), clipped to u in [0.04, span-0.04].
		if t0, t1, ok := moctgClipSegment1D(uStart, hSpan, 0.04, span-0.04); ok {
			a := start.add(dir.scale(uStart + t0*hSpan))
			a.Y = yBot + t0*hSpan
			c := start.add(dir.scale(uStart + t1*hSpan))
			c.Y = yBot + t1*hSpan
			moctgAddCylinder(b.fenceMesh, a, c, wireR, wireR, 4, false, false)
		}

		// -45 deg wire: (u, 0) -> (u - hSpan, hSpan), clipped to u in [0.04, span-0.04].
		if t0, t1, ok := moctgClipSegment1D(uStart, -hSpan, 0.04, span-0.04); ok {
			a := start.add(dir.scale(uStart - t0*hSpan))
			a.Y = yBot + t0*hSpan
			c := start.add(dir.scale(uStart - t1*hSpan))
			c.Y = yBot + t1*hSpan
			moctgAddCylinder(b.fenceMesh, a, c, wireR, wireR, 4, false, false)
		}
	}

	// Underground extra: coiled barbed-wire rings along the top rail of fixed panels.
	if opts.Style == moctgStyleUnderground && !isGate {
		coils := 12
		coilR := 0.095
		for c := 0; c < coils; c++ {
			t := (float64(c) + 0.5) / float64(coils)
			center := start.add(dir.scale(t * span))
			center.Y = topY + 0.08
			segs := 8
			for s := 0; s < segs; s++ {
				a0 := float64(s) * 2.0 * math.Pi / float64(segs)
				a1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
				q0 := center.add(out.scale(coilR * math.Cos(a0))).add(moctgVec3{Y: coilR * math.Sin(a0)}).add(dir.scale(-0.04 + 0.08*float64(s)/float64(segs)))
				q1 := center.add(out.scale(coilR * math.Cos(a1))).add(moctgVec3{Y: coilR * math.Sin(a1)}).add(dir.scale(-0.04 + 0.08*float64(s+1)/float64(segs)))
				moctgAddCylinder(b.accentTrim, q0, q1, 0.008, 0.008, 4, false, false)
			}
		}
	}
}

func moctgClipSegment1D(u0, du, lo, hi float64) (float64, float64, bool) {
	t0, t1 := 0.0, 1.0
	if math.Abs(du) < 1e-9 {
		if u0 < lo || u0 > hi {
			return 0, 0, false
		}
		return t0, t1, true
	}
	a := (lo - u0) / du
	b := (hi - u0) / du
	if a > b {
		a, b = b, a
	}
	if a > t0 {
		t0 = a
	}
	if b < t1 {
		t1 = b
	}
	if t1-t0 < 1e-3 {
		return 0, 0, false
	}
	return t0, t1, true
}

// moctgBuildStaircases builds twin opposite entry staircases on the East (+X) and West (-X) catwalk edges.
func moctgBuildStaircases(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	// Side 0 faces +X, Side 4 faces -X. Flat-side apothem of apron is rApron * cos(22.5 deg).
	apothem := spec.rApron * math.Cos(math.Pi/8.0)
	topY := spec.deckY - 0.04

	for _, signX := range []float64{1.0, -1.0} {
		outDir := moctgVec3{X: signX, Y: 0, Z: 0}
		sideDir := moctgVec3{X: 0, Y: 0, Z: signX}
		halfW := 0.5 * spec.stairW
		n := spec.numSteps
		stepRun := spec.stairLen / float64(n)
		stepRise := topY / float64(n)

		// Steps from bottom (outermost) to top (innermost against apron).
		for k := 0; k < n; k++ {
			yTop := float64(k+1) * stepRise
			// Outer edge of step k is at apothem + (n - k) * stepRun.
			xInner := signX * (apothem + float64(n-1-k)*stepRun)
			xOuter := signX * (apothem + float64(n-k)*stepRun)
			cx := 0.5 * (xInner + xOuter)

			// Diamond-plate tread slab.
			moctgAddOrientedBox(b.stepTread,
				moctgVec3{X: cx, Y: yTop - 0.022, Z: 0},
				outDir, moctgVec3{X: 0, Y: 1, Z: 0}, sideDir,
				0.5*stepRun+0.015, 0.022, halfW)

			// Closed riser support box under bottom step or vertical support legs to Y=0.
			if k == 0 {
				moctgAddOrientedBox(b.steelFrame,
					moctgVec3{X: cx, Y: 0.5 * (yTop - 0.04), Z: 0},
					outDir, moctgVec3{X: 0, Y: 1, Z: 0}, sideDir,
					0.5*stepRun-0.01, 0.5*(yTop-0.04), halfW-0.04)
			}

			// Cyber style glowing riser strip on each step front edge.
			if opts.Style == moctgStyleCyber {
				moctgAddOrientedBox(b.ledPrimary,
					moctgVec3{X: xOuter - signX*0.01, Y: yTop - 0.032, Z: 0},
					outDir, moctgVec3{X: 0, Y: 1, Z: 0}, sideDir,
					0.012, 0.012, halfW-0.04)
			}
		}

		// Twin inclined side stringers and grounded vertical stanchions + handrails.
		xTop := signX * (apothem - 0.04)
		xBot := signX * (apothem + spec.stairLen)
		for _, sz := range []float64{-halfW - 0.025, halfW + 0.025} {
			// Inclined stringer beam.
			moctgAddCylinder(b.steelFrame,
				moctgVec3{X: xBot, Y: 0.04, Z: sz},
				moctgVec3{X: xTop, Y: topY - 0.04, Z: sz},
				0.042, 0.042, 8, true, true)

			// Grounded support feet at bottom and mid-run.
			moctgAddCylinder(b.steelFrame,
				moctgVec3{X: xBot, Y: 0.0, Z: sz},
				moctgVec3{X: xBot, Y: 0.92, Z: sz},
				0.028, 0.028, 8, true, true)
			xMid := 0.5 * (xBot + xTop)
			moctgAddCylinder(b.steelFrame,
				moctgVec3{X: xMid, Y: 0.0, Z: sz},
				moctgVec3{X: xMid, Y: 0.5*topY + 0.88, Z: sz},
				0.026, 0.026, 8, true, true)
			moctgAddCylinder(b.steelFrame,
				moctgVec3{X: xTop, Y: 0.0, Z: sz},
				moctgVec3{X: xTop, Y: topY + 0.88, Z: sz},
				0.028, 0.028, 8, true, true)

			// Angled top handrail.
			moctgAddCylinder(b.stepTread,
				moctgVec3{X: xBot, Y: 0.92, Z: sz},
				moctgVec3{X: xTop, Y: topY + 0.88, Z: sz},
				0.024, 0.024, 8, true, true)
		}
	}
}

// moctgBuildRingsideProps adds cornerman stools, corner buckets, and style-specific ringside equipment grounded at Y=0.
func moctgBuildRingsideProps(b *moctgBuilder, opts moctgOptions, spec moctgSpec) {
	apothem := spec.rApron * math.Cos(math.Pi/8.0)

	// Red corner stool (+X, +Z side of East staircase) and Blue corner stool (-X, -Z side of West staircase).
	stoolJitterX := (b.rng.Float64() - 0.5) * 0.14
	stoolJitterZ := (b.rng.Float64() - 0.5) * 0.14

	moctgAddCornerStool(b, b.padRed, apothem+0.68+stoolJitterX, 1.15+stoolJitterZ, b.rng.Float64()*math.Pi)
	moctgAddCornerStool(b, b.padBlue, -(apothem + 0.68 - stoolJitterX), -(1.15 - stoolJitterZ), b.rng.Float64()*math.Pi)

	// Cornerman buckets beside each stool, grounded at Y=0.
	moctgAddBucket(b, apothem+0.55, -1.12+stoolJitterZ*0.5)
	moctgAddBucket(b, -(apothem + 0.55), 1.12-stoolJitterZ*0.5)

	// Front (+Z) ringside step/console prop grounded at Y=0.
	frontZ := apothem + 0.72
	switch opts.Style {
	case moctgStyleCyber:
		// Cantilevered cyber referee / scoring holo-console.
		moctgAddBox(b.steelFrame, moctgVec3{X: 0, Y: 0.03, Z: frontZ}, moctgVec3{X: 0.42, Y: 0.03, Z: 0.26})
		moctgAddCylinder(b.steelFrame, moctgVec3{X: 0, Y: 0.04, Z: frontZ}, moctgVec3{X: 0, Y: 1.02, Z: frontZ - 0.06}, 0.08, 0.06, 8, true, true)
		moctgAddOrientedBox(b.apronSkirt,
			moctgVec3{X: 0, Y: 1.08, Z: frontZ - 0.04},
			moctgVec3{X: 1, Y: 0, Z: 0},
			moctgVec3{X: 0, Y: 0.866, Z: 0.5},
			moctgVec3{X: 0, Y: -0.5, Z: 0.866},
			0.48, 0.035, 0.28)
		moctgAddOrientedBox(b.ledPrimary,
			moctgVec3{X: 0, Y: 1.115, Z: frontZ - 0.02},
			moctgVec3{X: 1, Y: 0, Z: 0},
			moctgVec3{X: 0, Y: 0.866, Z: 0.5},
			moctgVec3{X: 0, Y: -0.5, Z: 0.866},
			0.42, 0.012, 0.22)

	case moctgStyleUnderground:
		// Industrial steel oil drum & battered crate at front ringside.
		moctgAddCylinder(b.steelFrame, moctgVec3{X: -0.55, Y: 0.0, Z: frontZ}, moctgVec3{X: -0.55, Y: 0.88, Z: frontZ}, 0.28, 0.28, 12, true, true)
		moctgAddCylinder(b.accentTrim, moctgVec3{X: -0.55, Y: 0.28, Z: frontZ}, moctgVec3{X: -0.55, Y: 0.32, Z: frontZ}, 0.295, 0.295, 12, true, true)
		moctgAddCylinder(b.accentTrim, moctgVec3{X: -0.55, Y: 0.58, Z: frontZ}, moctgVec3{X: -0.55, Y: 0.62, Z: frontZ}, 0.295, 0.295, 12, true, true)
		moctgAddBox(b.apronSkirt, moctgVec3{X: 0.45, Y: 0.26, Z: frontZ}, moctgVec3{X: 0.34, Y: 0.26, Z: 0.28})

	default: // moctgStyleMMA
		// Ringside timekeeper / broadcast stool and step riser block.
		moctgAddBox(b.apronSkirt, moctgVec3{X: 0, Y: 0.22, Z: frontZ}, moctgVec3{X: 0.55, Y: 0.22, Z: 0.30})
		moctgAddBox(b.stepTread, moctgVec3{X: 0, Y: 0.45, Z: frontZ}, moctgVec3{X: 0.53, Y: 0.015, Z: 0.28})
		// Ringside brass/chrome round bell mounted on the stand.
		moctgAddCylinder(b.stepTread, moctgVec3{X: 0, Y: 0.46, Z: frontZ}, moctgVec3{X: 0, Y: 0.56, Z: frontZ}, 0.14, 0.11, 12, true, true)
	}
}

func moctgAddCornerStool(b *moctgBuilder, seatSub *moctgSubmesh, cx, cz, rot float64) {
	stoolH := 0.52
	seatR := 0.19
	legSpread := 0.20

	// Padded circular stool seat.
	moctgAddCylinder(seatSub,
		moctgVec3{X: cx, Y: stoolH - 0.06, Z: cz},
		moctgVec3{X: cx, Y: stoolH, Z: cz},
		seatR, seatR*0.96, 12, true, true)

	// 4 splayed steel legs grounded at Y=0.
	for k := 0; k < 4; k++ {
		a := rot + float64(k)*math.Pi*0.5
		bot := moctgVec3{X: cx + legSpread*math.Cos(a), Y: 0.0, Z: cz + legSpread*math.Sin(a)}
		top := moctgVec3{X: cx + seatR*0.65*math.Cos(a), Y: stoolH - 0.05, Z: cz + seatR*0.65*math.Sin(a)}
		moctgAddCylinder(b.stepTread, bot, top, 0.016, 0.016, 6, true, true)
	}

	// Horizontal footrest ring at Y=0.18.
	ringR := 0.175
	for k := 0; k < 8; k++ {
		a0 := float64(k) * math.Pi * 0.25
		a1 := float64(k+1) * math.Pi * 0.25
		p0 := moctgVec3{X: cx + ringR*math.Cos(a0), Y: 0.18, Z: cz + ringR*math.Sin(a0)}
		p1 := moctgVec3{X: cx + ringR*math.Cos(a1), Y: 0.18, Z: cz + ringR*math.Sin(a1)}
		moctgAddCylinder(b.stepTread, p0, p1, 0.011, 0.011, 5, false, false)
	}
}

func moctgAddBucket(b *moctgBuilder, cx, cz float64) {
	moctgAddCylinder(b.stepTread,
		moctgVec3{X: cx, Y: 0.0, Z: cz},
		moctgVec3{X: cx, Y: 0.32, Z: cz},
		0.13, 0.16, 10, true, true)
	moctgAddCylinder(b.padBlack,
		moctgVec3{X: cx, Y: 0.30, Z: cz},
		moctgVec3{X: cx, Y: 0.33, Z: cz},
		0.165, 0.165, 10, true, true)
}

// moctgBuildMMADetails adds broadcast corner post LED light strips, corner beacon caps,
// and apron broadcast uplight bars for the pro championship MMA style.
func moctgBuildMMADetails(b *moctgBuilder, spec moctgSpec) {
	deckY := spec.deckY
	topY := deckY + spec.cageH

	for i := 0; i < 8; i++ {
		vx, vz := moctgOctVert(spec.rCage, i)
		outDir := moctgVec3{X: vx, Y: 0, Z: vz}.norm()
		tan := moctgVec3{X: -outDir.Z, Y: 0, Z: outDir.X}

		// Vertical broadcast LED strip on outer face of each corner post.
		moctgAddOrientedBox(b.ledPrimary,
			moctgVec3{X: vx + outDir.X*(spec.postR+0.055), Y: deckY + 0.5*spec.cageH, Z: vz + outDir.Z*(spec.postR+0.055)},
			outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.016, 0.42*spec.cageH, 0.032)

		// Top corner status beacon cap.
		moctgAddCylinder(b.ledSecondary,
			moctgVec3{X: vx + outDir.X*0.04, Y: topY + 0.08, Z: vz + outDir.Z*0.04},
			moctgVec3{X: vx + outDir.X*0.04, Y: topY + 0.15, Z: vz + outDir.Z*0.04},
			0.055, 0.045, 10, true, true)
	}

	// Lower apron broadcast LED strip accents on each octagon side.
	for s := 0; s < 8; s++ {
		x0, z0 := moctgOctVert(spec.rApron-0.06, (s+7)%8)
		x1, z1 := moctgOctVert(spec.rApron-0.06, s)
		p0 := moctgVec3{X: x0, Y: deckY - 0.28, Z: z0}
		p1 := moctgVec3{X: x1, Y: deckY - 0.28, Z: z1}
		mid := p0.add(p1).scale(0.5)
		edge := p1.sub(p0)
		dir := edge.norm()
		out := moctgVec3{X: dir.Z, Y: 0, Z: -dir.X}.norm()
		moctgAddOrientedBox(b.ledPrimary, mid.add(out.scale(0.015)),
			dir, moctgVec3{X: 0, Y: 1, Z: 0}, out,
			0.34*edge.len(), 0.024, 0.012)
	}
}

// moctgBuildUndergroundRigging adds tall overhead cage floodlight bars, angled halogen lamp housings,
// and corner hazard cages for the underground street fight pit style.
func moctgBuildUndergroundRigging(b *moctgBuilder, spec moctgSpec) {
	topY := spec.deckY + spec.cageH
	rigY := topY + 0.88

	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		x0, z0 := moctgOctVert(spec.rCage+0.04, i)
		x1, z1 := moctgOctVert(spec.rCage+0.04, j)

		// Overhead steel floodlight bar linking every other side (sides 1, 3, 5, 7) to form 4 rugged lighting rigs.
		if i%2 == 1 {
			p0 := moctgVec3{X: x0, Y: rigY, Z: z0}
			p1 := moctgVec3{X: x1, Y: rigY, Z: z1}
			moctgAddCylinder(b.steelFrame, p0, p1, 0.036, 0.036, 8, true, true)

			// 3 hanging halogen floodlight housings per bar aimed inward at the combat mat.
			dir := p1.sub(p0).norm()
			inDir := moctgVec3{X: -dir.Z, Y: 0, Z: dir.X}.norm()
			aimDown := inDir.scale(0.65).add(moctgVec3{Y: -0.76}).norm()
			aimUp := moctgCross(aimDown, dir).norm()

			for _, frac := range []float64{0.25, 0.50, 0.75} {
				pos := p0.add(p1.sub(p0).scale(frac)).add(moctgVec3{Y: -0.09})
				// Floodlight steel hood.
				moctgAddOrientedBox(b.steelFrame, pos,
					dir, aimUp, aimDown,
					0.16, 0.075, 0.065)
				// Glowing halogen lamp lens face.
				moctgAddOrientedBox(b.ledPrimary, pos.add(aimDown.scale(0.062)),
					dir, aimUp, aimDown,
					0.135, 0.055, 0.015)
			}
		}

		// Corner amber hazard beacon on top of each mast.
		moctgAddSphere(b.ledSecondary, moctgVec3{X: x0, Y: rigY + 0.14, Z: z0}, 0.065, 0.085, 0.065, 6, 8)
	}
}

// moctgBuildCyberDetails adds corner holographic projector pylons, glowing magenta cores,
// and upper energy-emitter crowns for the cyberpunk arena style.
func moctgBuildCyberDetails(b *moctgBuilder, spec moctgSpec) {
	topY := spec.deckY + spec.cageH
	pylonTop := topY + 0.78

	for i := 0; i < 8; i++ {
		vx, vz := moctgOctVert(spec.rCage+0.04, i)
		outDir := moctgVec3{X: vx, Y: 0, Z: vz}.norm()
		inDir := outDir.scale(-1)
		tan := moctgVec3{X: -outDir.Z, Y: 0, Z: outDir.X}

		// Faceted gunmetal pylon shroud around the upper corner post.
		moctgAddOrientedBox(b.apronSkirt,
			moctgVec3{X: vx + outDir.X*0.06, Y: topY + 0.32, Z: vz + outDir.Z*0.06},
			outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.11, 0.36, 0.12)

		// Inward-cantilevered energy projector emitter arm at pylon crown.
		armBase := moctgVec3{X: vx + outDir.X*0.04, Y: pylonTop - 0.08, Z: vz + outDir.Z*0.04}
		armTip := armBase.add(inDir.scale(0.36)).add(moctgVec3{Y: 0.08})
		moctgAddCylinder(b.steelFrame, armBase, armTip, 0.055, 0.038, 8, true, true)

		// Glowing magenta projector core orb at tip + vertical magenta pylon core bar.
		moctgAddSphere(b.ledSecondary, armTip, 0.075, 0.075, 0.075, 8, 10)
		moctgAddOrientedBox(b.ledSecondary,
			moctgVec3{X: vx + outDir.X*0.18, Y: topY + 0.32, Z: vz + outDir.Z*0.18},
			outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.022, 0.28, 0.042)

		// Vertical cyan neon energy spine running up the outer post.
		moctgAddOrientedBox(b.ledPrimary,
			moctgVec3{X: vx + outDir.X*(spec.postR+0.07), Y: spec.deckY + 0.48*spec.cageH, Z: vz + outDir.Z*(spec.postR+0.07)},
			outDir, moctgVec3{X: 0, Y: 1, Z: 0}, tan,
			0.018, 0.44*spec.cageH, 0.028)
	}
}

// --- Vector & mesh primitive helpers ---

type moctgVec3 struct {
	X, Y, Z float64
}

func (v moctgVec3) add(o moctgVec3) moctgVec3 { return moctgVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v moctgVec3) sub(o moctgVec3) moctgVec3 { return moctgVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v moctgVec3) scale(s float64) moctgVec3 { return moctgVec3{v.X * s, v.Y * s, v.Z * s} }
func (v moctgVec3) len() float64              { return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z) }
func (v moctgVec3) dot(o moctgVec3) float64   { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }

func (v moctgVec3) norm() moctgVec3 {
	l := v.len()
	if l < 1e-12 {
		return moctgVec3{0, 1, 0}
	}
	return moctgVec3{v.X / l, v.Y / l, v.Z / l}
}

func moctgCross(a, b moctgVec3) moctgVec3 {
	return moctgVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func moctgNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func moctgAddVert(sub *moctgSubmesh, p, n moctgVec3, u, v float64) uint32 {
	idx := uint32(len(sub.positions))
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	sub.normals = append(sub.normals, moctgNorm3(n.X, n.Y, n.Z))
	sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func moctgAddQuad(sub *moctgSubmesh, p0, p1, p2, p3, n moctgVec3) {
	gn := moctgCross(p1.sub(p0), p2.sub(p0))
	if gn.dot(n) < 0 {
		p1, p3 = p3, p1
	}
	i0 := moctgAddVert(sub, p0, n, 0, 0)
	i1 := moctgAddVert(sub, p1, n, 1, 0)
	i2 := moctgAddVert(sub, p2, n, 1, 1)
	i3 := moctgAddVert(sub, p3, n, 0, 1)
	sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
}

func moctgAddBox(sub *moctgSubmesh, center, half moctgVec3) {
	moctgAddOrientedBox(sub, center,
		moctgVec3{1, 0, 0}, moctgVec3{0, 1, 0}, moctgVec3{0, 0, 1},
		half.X, half.Y, half.Z)
}

func moctgAddOrientedBox(sub *moctgSubmesh, center, ax, ay, az moctgVec3, hx, hy, hz float64) {
	ux := ax.norm()
	uy := ay.norm()
	uz := az.norm()
	if moctgCross(ux, uy).dot(uz) < 0 {
		uz = uz.scale(-1)
	}
	ex := ux.scale(hx)
	ey := uy.scale(hy)
	ez := uz.scale(hz)

	c := func(sx, sy, sz float64) moctgVec3 {
		return center.add(ex.scale(sx)).add(ey.scale(sy)).add(ez.scale(sz))
	}

	// +X, -X
	moctgAddQuad(sub, c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), c(1, -1, 1), ux)
	moctgAddQuad(sub, c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), c(-1, -1, -1), ux.scale(-1))
	// +Y, -Y
	moctgAddQuad(sub, c(-1, 1, -1), c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), uy)
	moctgAddQuad(sub, c(-1, -1, 1), c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), uy.scale(-1))
	// +Z, -Z
	moctgAddQuad(sub, c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), uz)
	moctgAddQuad(sub, c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), uz.scale(-1))
}

func moctgAddCylinder(sub *moctgSubmesh, p0, p1 moctgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-7 || segs < 3 {
		return
	}
	up := axis.norm()
	ref := moctgVec3{0, 1, 0}
	if math.Abs(up.dot(ref)) > 0.95 {
		ref = moctgVec3{1, 0, 0}
	}
	uAxis := moctgCross(up, ref).norm()
	vAxis := moctgCross(up, uAxis).norm()

	dr := r0 - r1
	slopeLen := math.Sqrt(h*h + dr*dr)
	nRad := h / slopeLen
	nUp := dr / slopeLen

	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.scale(ca).add(vAxis.scale(sa))
		n := radial.scale(nRad).add(up.scale(nUp)).norm()
		moctgAddVert(sub, p0.add(radial.scale(r0)), n, t, 0)
		moctgAddVert(sub, p1.add(radial.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sub.indices = append(sub.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		nDown := up.scale(-1)
		cIdx := moctgAddVert(sub, p0, nDown, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			moctgAddVert(sub, p0.add(radial.scale(r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := moctgAddVert(sub, p1, up, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			moctgAddVert(sub, p1.add(radial.scale(r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.indices = append(sub.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func moctgAddOctagonPrism(sub *moctgSubmesh, cx, cz, y0, y1, rBot, rTop float64) {
	var botPts, topPts [8]moctgVec3
	for i := 0; i < 8; i++ {
		bx, bz := moctgOctVert(rBot, i)
		tx, tz := moctgOctVert(rTop, i)
		botPts[i] = moctgVec3{cx + bx, y0, cz + bz}
		topPts[i] = moctgVec3{cx + tx, y1, cz + tz}
	}

	// 8 flat side faces.
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		midAngle := (float64(i) + 1.0) * (math.Pi / 4.0)
		n := moctgVec3{X: math.Cos(midAngle), Y: 0, Z: math.Sin(midAngle)}
		moctgAddQuad(sub, botPts[i], botPts[j], topPts[j], topPts[i], n)
	}

	// Top cap (+Y).
	nUp := moctgVec3{0, 1, 0}
	cTop := moctgAddVert(sub, moctgVec3{cx, y1, cz}, nUp, 0.5, 0.5)
	var topIdx [8]uint32
	for i := 0; i < 8; i++ {
		u := 0.5 + 0.5*(topPts[i].X-cx)/math.Max(rTop, 1e-6)
		v := 0.5 + 0.5*(topPts[i].Z-cz)/math.Max(rTop, 1e-6)
		topIdx[i] = moctgAddVert(sub, topPts[i], nUp, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		sub.indices = append(sub.indices, cTop, topIdx[j], topIdx[i])
	}

	// Bottom cap (-Y).
	nDown := moctgVec3{0, -1, 0}
	cBot := moctgAddVert(sub, moctgVec3{cx, y0, cz}, nDown, 0.5, 0.5)
	var botIdx [8]uint32
	for i := 0; i < 8; i++ {
		u := 0.5 + 0.5*(botPts[i].X-cx)/math.Max(rBot, 1e-6)
		v := 0.5 + 0.5*(botPts[i].Z-cz)/math.Max(rBot, 1e-6)
		botIdx[i] = moctgAddVert(sub, botPts[i], nDown, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		sub.indices = append(sub.indices, cBot, botIdx[i], botIdx[j])
	}
}

func moctgAddOctagonRing(sub *moctgSubmesh, cx, cz, y0, y1, rIn, rOut float64) {
	if rOut <= rIn+1e-6 || y1 <= y0+1e-6 {
		return
	}
	var inBot, inTop, outBot, outTop [8]moctgVec3
	for i := 0; i < 8; i++ {
		ix, iz := moctgOctVert(rIn, i)
		ox, oz := moctgOctVert(rOut, i)
		inBot[i] = moctgVec3{cx + ix, y0, cz + iz}
		inTop[i] = moctgVec3{cx + ix, y1, cz + iz}
		outBot[i] = moctgVec3{cx + ox, y0, cz + oz}
		outTop[i] = moctgVec3{cx + ox, y1, cz + oz}
	}

	nUp := moctgVec3{0, 1, 0}
	nDown := moctgVec3{0, -1, 0}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		midAngle := (float64(i) + 1.0) * (math.Pi / 4.0)
		nOut := moctgVec3{X: math.Cos(midAngle), Y: 0, Z: math.Sin(midAngle)}
		nIn := nOut.scale(-1)

		// Outer side, inner side, top annular quad, bottom annular quad.
		moctgAddQuad(sub, outBot[i], outBot[j], outTop[j], outTop[i], nOut)
		moctgAddQuad(sub, inBot[j], inBot[i], inTop[i], inTop[j], nIn)
		moctgAddQuad(sub, inTop[i], outTop[i], outTop[j], inTop[j], nUp)
		moctgAddQuad(sub, outBot[i], inBot[i], inBot[j], outBot[j], nDown)
	}
}

func moctgAddSphere(sub *moctgSubmesh, center moctgVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			pos := moctgVec3{
				X: center.X + rx*nx,
				Y: center.Y + ry*ny,
				Z: center.Z + rz*nz,
			}
			n := moctgVec3{X: nx / math.Max(rx, 1e-6), Y: ny / math.Max(ry, 1e-6), Z: nz / math.Max(rz, 1e-6)}.norm()
			moctgAddVert(sub, pos, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.indices = append(sub.indices, a, d, b, d, c, b)
		}
	}
}

func moctgComputeBounds(slots []moctgSlot) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sl := range slots {
		for _, p := range sl.sub.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}
