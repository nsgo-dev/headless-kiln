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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mstbDefaultStyle = "medieval"
	mstbDefaultSeed  = int64(1)
	mstbMinStalls    = 1
	mstbMaxStalls    = 5
	mstbMinSpan      = 2.0
	mstbMaxSpan      = 40.0
	mstbMinHeight    = 2.5
	mstbMaxHeight    = 20.0
)

var MeshstableCommand = &clikit.Command{
	Name:    "meshstable",
	Summary: "Generate procedural RPG horse stable GLBs (medieval timber stalls, western livery porch, and manor stone stable)",
	Define:  mstbDefine,
}

type mstbOptions struct {
	Style  string
	Stalls int
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Seed   int64
}

type mstbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Stalls      int        `json:"stalls"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Props       bool       `json:"props"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mstbResult struct {
	clikit.Result
	mstbReport
}

func mstbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		stalls  int
		width   float64
		depth   float64
		height  float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstbDefaultStyle, "stable `style`: medieval, western, or manor")
	fs.IntVar(&stalls, "stalls", 0, "number of horse `stalls` (1..5; 0 uses style default)")
	fs.Float64Var(&width, "width", 0, "optional footprint width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional footprint depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall ridge height in `metres` (0 uses style default)")
	fs.BoolVar(&props, "props", true, "include stable props (hay mangers, trough/barrel, saddle, pitchfork, wheel, horseshoe, lanterns)")
	fs.Int64Var(&seed, "seed", mstbDefaultSeed, "deterministic PRNG `seed` for gate angles, straw scatter, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stable needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mstbValidStyle(style) {
			return clikit.Usagef("-style must be medieval, western, or manor, got %q", style)
		}
		if stalls != 0 && (stalls < mstbMinStalls || stalls > mstbMaxStalls) {
			return clikit.Usagef("-stalls must be 0 or in [%d, %d], got %d", mstbMinStalls, mstbMaxStalls, stalls)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < mstbMinSpan || width > mstbMaxSpan)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mstbMinSpan, mstbMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depth > 0 && (depth < mstbMinSpan || depth > mstbMaxSpan)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mstbMinSpan, mstbMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < mstbMinHeight || height > mstbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mstbMinHeight, mstbMaxHeight, height)
		}

		opts := mstbOptions{
			Style:  style,
			Stalls: stalls,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mstbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshstable"},
			mstbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, stalls=%d, %.2fx%.2fx%.2fm, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Stalls, rep.Width, rep.Depth, rep.Height, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstbValidStyle(s string) bool {
	switch s {
	case "medieval", "western", "manor":
		return true
	default:
		return false
	}
}

type mstbNormalized struct {
	style  string
	stalls int
	width  float64
	depth  float64
	height float64
	props  bool
	seed   int64
}

func mstbNormalize(opts mstbOptions) (mstbNormalized, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstbDefaultStyle
	}
	if !mstbValidStyle(style) {
		return mstbNormalized{}, fmt.Errorf("gen mesh stable: unsupported style %q", opts.Style)
	}

	stalls := opts.Stalls
	if stalls == 0 {
		switch style {
		case "western":
			stalls = 2
		default:
			stalls = 3
		}
	}
	if stalls < mstbMinStalls || stalls > mstbMaxStalls {
		return mstbNormalized{}, fmt.Errorf("gen mesh stable: stalls must be in [%d, %d], got %d", mstbMinStalls, mstbMaxStalls, stalls)
	}

	var defW, defD, defH float64
	switch style {
	case "western":
		defW = float64(stalls)*2.8 + 1.4
		defD = 4.6
		defH = 5.4
	case "manor":
		defW = float64(stalls)*2.8 + 1.2
		defD = 5.0
		defH = 5.6
	default: // medieval
		defW = float64(stalls)*2.6 + 0.6
		defD = 4.2
		defH = 4.4
	}

	w := opts.Width
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || (w > 0 && (w < mstbMinSpan || w > mstbMaxSpan)) {
		return mstbNormalized{}, fmt.Errorf("gen mesh stable: width must be 0 or in [%v, %v], got %v", mstbMinSpan, mstbMaxSpan, opts.Width)
	}
	if w == 0 {
		w = defW
	}

	d := opts.Depth
	if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 || (d > 0 && (d < mstbMinSpan || d > mstbMaxSpan)) {
		return mstbNormalized{}, fmt.Errorf("gen mesh stable: depth must be 0 or in [%v, %v], got %v", mstbMinSpan, mstbMaxSpan, opts.Depth)
	}
	if d == 0 {
		d = defD
	}

	h := opts.Height
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || (h > 0 && (h < mstbMinHeight || h > mstbMaxHeight)) {
		return mstbNormalized{}, fmt.Errorf("gen mesh stable: height must be 0 or in [%v, %v], got %v", mstbMinHeight, mstbMaxHeight, opts.Height)
	}
	if h == 0 {
		h = defH
	}

	return mstbNormalized{
		style:  style,
		stalls: stalls,
		width:  w,
		depth:  d,
		height: h,
		props:  opts.Props,
		seed:   opts.Seed,
	}, nil
}

// mstbRNG is a deterministic SplitMix64 PRNG so geometry is identical across platforms.
type mstbRNG struct {
	state uint64
}

func mstbNewRNG(seed int64) *mstbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mstbRNG{state: s}
}

func (r *mstbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstbRNG) float() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mstbRNG) rangef(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float()
}

type mstbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mstbBuckets struct {
	timber  *mstbSubmesh
	plank   *mstbSubmesh
	roof    *mstbSubmesh
	hay     *mstbSubmesh
	iron    *mstbSubmesh
	brass   *mstbSubmesh
	leather *mstbSubmesh
	masonry *mstbSubmesh
	stone   *mstbSubmesh
	water   *mstbSubmesh
	lantern *mstbSubmesh
}

func mstbNewBuckets() mstbBuckets {
	return mstbBuckets{
		timber:  &mstbSubmesh{},
		plank:   &mstbSubmesh{},
		roof:    &mstbSubmesh{},
		hay:     &mstbSubmesh{},
		iron:    &mstbSubmesh{},
		brass:   &mstbSubmesh{},
		leather: &mstbSubmesh{},
		masonry: &mstbSubmesh{},
		stone:   &mstbSubmesh{},
		water:   &mstbSubmesh{},
		lantern: &mstbSubmesh{},
	}
}

func mstbBuild(opts mstbOptions) (*scenemodel.Built, mstbReport, error) {
	cfg, err := mstbNormalize(opts)
	if err != nil {
		return nil, mstbReport{}, err
	}

	b := mstbNewBuckets()
	rng := mstbNewRNG(cfg.seed)

	switch cfg.style {
	case "medieval":
		mstbBuildMedieval(cfg, rng, b)
	case "western":
		mstbBuildWestern(cfg, rng, b)
	case "manor":
		mstbBuildManor(cfg, rng, b)
	}

	all := []*mstbSubmesh{
		b.timber, b.plank, b.roof, b.hay, b.iron,
		b.brass, b.leather, b.masonry, b.stone, b.water, b.lantern,
	}

	// Ground cleanly so boundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range all {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range all {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mstbMaterialsForStyle(cfg.style)

	type mstbSlot struct {
		mesh *mstbSubmesh
		mat  scenemodel.Material
		emis bool
	}
	slots := []mstbSlot{
		{b.timber, mats.timber, false},
		{b.plank, mats.plank, false},
		{b.roof, mats.roof, false},
		{b.hay, mats.hay, false},
		{b.iron, mats.iron, false},
		{b.brass, mats.brass, false},
		{b.leather, mats.leather, false},
		{b.masonry, mats.masonry, false},
		{b.stone, mats.stone, false},
		{b.water, mats.water, false},
		{b.lantern, mats.lantern, true},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		if sl.emis {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("horse_stable")
	if err := root.AddChild(node); err != nil {
		return nil, mstbReport{}, fmt.Errorf("gen mesh stable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"horse_stable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "horse_stable",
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

	rep := mstbReport{
		Style:       cfg.style,
		Stalls:      cfg.stalls,
		Width:       mstbRound4(cfg.width),
		Depth:       mstbRound4(cfg.depth),
		Height:      mstbRound4(cfg.height),
		Props:       cfg.props,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mstbCleanVec3(bMin),
		BoundsMax:   mstbCleanVec3(bMax),
	}
	return built, rep, nil
}

type mstbMaterialSet struct {
	timber  scenemodel.Material
	plank   scenemodel.Material
	roof    scenemodel.Material
	hay     scenemodel.Material
	iron    scenemodel.Material
	brass   scenemodel.Material
	leather scenemodel.Material
	masonry scenemodel.Material
	stone   scenemodel.Material
	water   scenemodel.Material
	lantern scenemodel.Material
}

func mstbMaterialsForStyle(style string) mstbMaterialSet {
	m := mstbMaterialSet{
		timber: scenemodel.Material{
			Name:      "stable_timber",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.15, Z: 0.08, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.02,
		},
		plank: scenemodel.Material{
			Name:      "stable_plank",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.25, Z: 0.14, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.02,
		},
		roof: scenemodel.Material{
			Name:      "stable_roof",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.17, Z: 0.13, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.04,
		},
		hay: scenemodel.Material{
			Name:      "stable_hay",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.22, W: 1.0},
			Roughness: 0.94,
			Metallic:  0.0,
		},
		iron: scenemodel.Material{
			Name:      "stable_iron",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.86,
		},
		brass: scenemodel.Material{
			Name:      "stable_brass",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.24, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
		},
		leather: scenemodel.Material{
			Name:      "stable_leather",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.14, Z: 0.06, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.04,
		},
		masonry: scenemodel.Material{
			Name:      "stable_masonry",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.35, Z: 0.31, W: 1.0},
			Roughness: 0.90,
			Metallic:  0.02,
		},
		stone: scenemodel.Material{
			Name:      "stable_stone",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.51, Z: 0.45, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.02,
		},
		water: scenemodel.Material{
			Name:      "stable_water",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.20, W: 1.0},
			Roughness: 0.08,
			Metallic:  0.10,
		},
		lantern: scenemodel.Material{
			Name:      "stable_lantern_glow",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.42, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive:  math3d.Vec3{X: 2.6, Y: 1.75, Z: 0.55},
		},
	}

	switch style {
	case "western":
		// Sun-bleached weathered pine and dry frontier timber.
		m.timber.BaseColor = math3d.Vec4{X: 0.36, Y: 0.24, Z: 0.14, W: 1.0}
		m.plank.BaseColor = math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.23, W: 1.0}
		m.roof.BaseColor = math3d.Vec4{X: 0.32, Y: 0.25, Z: 0.19, W: 1.0}
		m.masonry.BaseColor = math3d.Vec4{X: 0.46, Y: 0.38, Z: 0.28, W: 1.0}
	case "manor":
		// Dark polished estate oak, red-brown brick masonry, dressed limestone, slate roof.
		m.timber.BaseColor = math3d.Vec4{X: 0.18, Y: 0.11, Z: 0.06, W: 1.0}
		m.timber.Roughness = 0.68
		m.plank.BaseColor = math3d.Vec4{X: 0.28, Y: 0.17, Z: 0.09, W: 1.0}
		m.plank.Roughness = 0.64
		m.roof.BaseColor = math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.23, W: 1.0}
		m.roof.Roughness = 0.72
		m.masonry.BaseColor = math3d.Vec4{X: 0.48, Y: 0.22, Z: 0.16, W: 1.0}
		m.masonry.Roughness = 0.86
		m.stone.BaseColor = math3d.Vec4{X: 0.66, Y: 0.63, Z: 0.57, W: 1.0}
		m.stone.Roughness = 0.78
	}
	return m
}

func mstbWriteGLB(outPath string, opts mstbOptions) (mstbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstbReport{}, errors.New("gen mesh stable: output path is required")
	}
	built, rep, err := mstbBuild(opts)
	if err != nil {
		return mstbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstbReport{}, fmt.Errorf("gen mesh stable: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstbReport{}, fmt.Errorf("gen mesh stable: mkdir: %w", err)
	}
	if err := mstbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstbReport{}, fmt.Errorf("gen mesh stable: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mstbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstable-*.tmp")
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

func mstbRound4(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*10000) / 10000
}

func mstbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstbRound4(v[0]), mstbRound4(v[1]), mstbRound4(v[2])}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

func mstbV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mstbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mstbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mstbScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mstbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mstbLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mstbNorm(v math3d.Vec3) math3d.Vec3 {
	l := mstbLen(v)
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (sm *mstbSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, uScale, vScale float32) {
	e1 := mstbSub(p1, p0)
	e2 := mstbSub(p3, p0)
	n := mstbCross(e1, e2)
	if mstbLen(n) < 1e-8 {
		return
	}
	n = mstbNorm(n)
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2, p3)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: uScale, Y: 0},
		math3d.Vec2{X: uScale, Y: vScale},
		math3d.Vec2{X: 0, Y: vScale},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func (sm *mstbSubmesh) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mstbSub(p1, p0)
	e2 := mstbSub(p2, p0)
	n := mstbCross(e1, e2)
	if mstbLen(n) < 1e-8 {
		return
	}
	n = mstbNorm(n)
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func (sm *mstbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uX := float32(sx)
	uY := float32(sy)
	uZ := float32(sz)

	// +Z front
	sm.addQuad(mstbV3(x0, y0, z1), mstbV3(x1, y0, z1), mstbV3(x1, y1, z1), mstbV3(x0, y1, z1), uX, uY)
	// -Z back
	sm.addQuad(mstbV3(x1, y0, z0), mstbV3(x0, y0, z0), mstbV3(x0, y1, z0), mstbV3(x1, y1, z0), uX, uY)
	// +X right
	sm.addQuad(mstbV3(x1, y0, z1), mstbV3(x1, y0, z0), mstbV3(x1, y1, z0), mstbV3(x1, y1, z1), uZ, uY)
	// -X left
	sm.addQuad(mstbV3(x0, y0, z0), mstbV3(x0, y0, z1), mstbV3(x0, y1, z1), mstbV3(x0, y1, z0), uZ, uY)
	// +Y top
	sm.addQuad(mstbV3(x0, y1, z1), mstbV3(x1, y1, z1), mstbV3(x1, y1, z0), mstbV3(x0, y1, z0), uX, uZ)
	// -Y bottom
	sm.addQuad(mstbV3(x0, y0, z0), mstbV3(x1, y0, z0), mstbV3(x1, y0, z1), mstbV3(x0, y0, z1), uX, uZ)
}

func (sm *mstbSubmesh) addRotBoxY(cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		rx := lx*c + lz*s
		rz := -lx*s + lz*c
		return mstbV3(cx+rx, cy+ly, cz+rz)
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	uX, uY, uZ := float32(sx), float32(sy), float32(sz)
	sm.addQuad(p001, p101, p111, p011, uX, uY)
	sm.addQuad(p100, p000, p010, p110, uX, uY)
	sm.addQuad(p101, p100, p110, p111, uZ, uY)
	sm.addQuad(p000, p001, p011, p010, uZ, uY)
	sm.addQuad(p011, p111, p110, p010, uX, uZ)
	sm.addQuad(p000, p100, p101, p001, uX, uZ)
}

func mstbOrthoBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.94 {
		up = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u = mstbNorm(mstbCross(up, dir))
	v = mstbNorm(mstbCross(dir, u))
	return u, v
}

func (sm *mstbSubmesh) addOrientedBox(a, b math3d.Vec3, width, depth float64) {
	diff := mstbSub(b, a)
	length := mstbLen(diff)
	if length < 1e-6 || width <= 1e-6 || depth <= 1e-6 {
		return
	}
	dir := mstbNorm(diff)
	u, v := mstbOrthoBasis(dir)
	hu := mstbScale(u, float32(width*0.5))
	hv := mstbScale(v, float32(depth*0.5))

	a0 := mstbAdd(mstbSub(a, hu), mstbScale(hv, -1))
	a1 := mstbAdd(mstbAdd(a, hu), mstbScale(hv, -1))
	a2 := mstbAdd(mstbAdd(a, hu), hv)
	a3 := mstbAdd(mstbSub(a, hu), hv)

	b0 := mstbAdd(mstbSub(b, hu), mstbScale(hv, -1))
	b1 := mstbAdd(mstbAdd(b, hu), mstbScale(hv, -1))
	b2 := mstbAdd(mstbAdd(b, hu), hv)
	b3 := mstbAdd(mstbSub(b, hu), hv)

	uL := float32(length)
	uW := float32(width)
	uD := float32(depth)

	// Side faces (outward normals)
	sm.addQuad(a0, a1, b1, b0, uW, uL)
	sm.addQuad(a1, a2, b2, b1, uD, uL)
	sm.addQuad(a2, a3, b3, b2, uW, uL)
	sm.addQuad(a3, a0, b0, b3, uD, uL)
	// End caps
	sm.addQuad(a3, a2, a1, a0, uW, uD)
	sm.addQuad(b0, b1, b2, b3, uW, uD)
}

func (sm *mstbSubmesh) addCylinder(a, b math3d.Vec3, rBot, rTop float64, segs int) {
	diff := mstbSub(b, a)
	length := mstbLen(diff)
	if length < 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	dir := mstbNorm(diff)
	u, v := mstbOrthoBasis(dir)

	// Side surface
	sideBase := uint32(len(sm.positions))
	slope := (rBot - rTop) / length
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mstbAdd(mstbScale(u, ca), mstbScale(v, sa))
		n := mstbNorm(mstbAdd(radDir, mstbScale(dir, float32(slope))))
		pBot := mstbAdd(a, mstbScale(radDir, float32(rBot)))
		pTop := mstbAdd(b, mstbScale(radDir, float32(rTop)))
		uCoord := float32(i) / float32(segs)
		sm.positions = append(sm.positions, pBot, pTop)
		sm.normals = append(sm.normals, n, n)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: uCoord, Y: 0}, math3d.Vec2{X: uCoord, Y: float32(length)})
	}
	for i := 0; i < segs; i++ {
		i0 := sideBase + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i3, i0, i3, i1)
	}

	// Bottom cap (-dir)
	if rBot > 1e-6 {
		nBot := mstbScale(dir, -1)
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, a)
		sm.normals = append(sm.normals, nBot)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mstbAdd(mstbScale(u, ca), mstbScale(v, sa))
			p := mstbAdd(a, mstbScale(radDir, float32(rBot)))
			sm.positions = append(sm.positions, p)
			sm.normals = append(sm.normals, nBot)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	// Top cap (+dir)
	if rTop > 1e-6 {
		nTop := dir
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, b)
		sm.normals = append(sm.normals, nTop)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mstbAdd(mstbScale(u, ca), mstbScale(v, sa))
			p := mstbAdd(b, mstbScale(radDir, float32(rTop)))
			sm.positions = append(sm.positions, p)
			sm.normals = append(sm.normals, nTop)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func (sm *mstbSubmesh) addTorusArc(center, axis, refDir math3d.Vec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	ax := mstbNorm(axis)
	// Orthonormalize refDir against ax
	dot := refDir.X*ax.X + refDir.Y*ax.Y + refDir.Z*ax.Z
	u := mstbSub(refDir, mstbScale(ax, dot))
	if mstbLen(u) < 1e-6 {
		u, _ = mstbOrthoBasis(ax)
	} else {
		u = mstbNorm(u)
	}
	v := mstbNorm(mstbCross(ax, u))

	base := uint32(len(sm.positions))
	for i := 0; i <= majorSegs; i++ {
		t := float64(i) / float64(majorSegs)
		theta := startAng + (endAng-startAng)*t
		ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
		ringDir := mstbAdd(mstbScale(u, ct), mstbScale(v, st))
		ringCenter := mstbAdd(center, mstbScale(ringDir, float32(majorR)))
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			n := mstbNorm(mstbAdd(mstbScale(ringDir, cp), mstbScale(ax, sp)))
			p := mstbAdd(ringCenter, mstbScale(n, float32(minorR)))
			sm.positions = append(sm.positions, p)
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(t * 2.0), Y: float32(j) / float32(minorSegs)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sm.indices = append(sm.indices, i0, i2, i3, i0, i3, i1)
		}
	}
}

// addGableEndX adds a thin triangular gable wall perpendicular to X at xCenter,
// spanning zFront..zBack at yBase up to yRidge at (zFront+zBack)/2.
func (sm *mstbSubmesh) addGableEndX(xCenter, thickness, yBase, yRidge, zBack, zFront float64) {
	if thickness <= 1e-6 || yRidge <= yBase+1e-4 || zFront <= zBack+1e-4 {
		return
	}
	x0 := xCenter - thickness*0.5
	x1 := xCenter + thickness*0.5
	zMid := 0.5 * (zBack + zFront)
	spanZ := float32(zFront - zBack)
	hY := float32(yRidge - yBase)

	// +X face
	sm.addTri(
		mstbV3(x1, yBase, zFront),
		mstbV3(x1, yBase, zBack),
		mstbV3(x1, yRidge, zMid),
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: spanZ, Y: 0},
		math3d.Vec2{X: spanZ * 0.5, Y: hY},
	)
	// -X face
	sm.addTri(
		mstbV3(x0, yBase, zBack),
		mstbV3(x0, yBase, zFront),
		mstbV3(x0, yRidge, zMid),
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: spanZ, Y: 0},
		math3d.Vec2{X: spanZ * 0.5, Y: hY},
	)
	// Sloped edges & bottom cap
	sm.addQuad(mstbV3(x0, yBase, zFront), mstbV3(x1, yBase, zFront), mstbV3(x1, yRidge, zMid), mstbV3(x0, yRidge, zMid), float32(thickness), hY)
	sm.addQuad(mstbV3(x1, yBase, zBack), mstbV3(x0, yBase, zBack), mstbV3(x0, yRidge, zMid), mstbV3(x1, yRidge, zMid), float32(thickness), hY)
	sm.addQuad(mstbV3(x0, yBase, zBack), mstbV3(x1, yBase, zBack), mstbV3(x1, yBase, zFront), mstbV3(x0, yBase, zFront), float32(thickness), spanZ)
}

// addArchXY builds a segmented semicircular arch ring in the XY plane centered at (cx, ySpring, zCenter).
func (sm *mstbSubmesh) addArchXY(cx, ySpring, zCenter, innerR, radialThick, depthZ float64, segs int) {
	if innerR <= 1e-4 || radialThick <= 1e-4 || depthZ <= 1e-4 || segs < 4 {
		return
	}
	outerR := innerR + radialThick
	z0 := zCenter - depthZ*0.5
	z1 := zCenter + depthZ*0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := mstbV3(cx+innerR*c0, ySpring+innerR*s0, z1)
		out0F := mstbV3(cx+outerR*c0, ySpring+outerR*s0, z1)
		out1F := mstbV3(cx+outerR*c1, ySpring+outerR*s1, z1)
		in1F := mstbV3(cx+innerR*c1, ySpring+innerR*s1, z1)

		in0B := mstbV3(cx+innerR*c0, ySpring+innerR*s0, z0)
		out0B := mstbV3(cx+outerR*c0, ySpring+outerR*s0, z0)
		out1B := mstbV3(cx+outerR*c1, ySpring+outerR*s1, z0)
		in1B := mstbV3(cx+innerR*c1, ySpring+innerR*s1, z0)

		uSeg := float32(radialThick)
		vSeg := float32(depthZ)
		// Front face (+Z)
		sm.addQuad(in0F, out0F, out1F, in1F, uSeg, uSeg)
		// Back face (-Z)
		sm.addQuad(out0B, in0B, in1B, out1B, uSeg, uSeg)
		// Outer rim
		sm.addQuad(out0F, out0B, out1B, out1F, vSeg, uSeg)
		// Inner soffit
		sm.addQuad(in0B, in0F, in1F, in1B, vSeg, uSeg)
	}
}

// addHayMound creates an organic heaped hay or straw mound resting at yBase.
func (sm *mstbSubmesh) addHayMound(cx, yBase, cz, rx, ry, rz float64, rng *mstbRNG) {
	if rx <= 1e-4 || ry <= 1e-4 || rz <= 1e-4 {
		return
	}
	rings := 5
	segs := 10
	grid := make([][]math3d.Vec3, rings+1)
	phaseA := rng.rangef(0, math.Pi*2)
	phaseB := rng.rangef(0, math.Pi*2)
	for r := 0; r <= rings; r++ {
		lat := (math.Pi * 0.5) * float64(r) / float64(rings)
		cl := math.Cos(lat)
		sl := math.Sin(lat)
		grid[r] = make([]math3d.Vec3, segs+1)
		for s := 0; s <= segs; s++ {
			lon := 2.0 * math.Pi * float64(s) / float64(segs)
			bump := 1.0 + 0.14*math.Sin(3.0*lon+phaseA)*cl + 0.10*math.Cos(2.0*lon-phaseB)*cl
			if r == rings {
				bump = 1.0
			}
			px := cx + rx*cl*math.Cos(lon)*bump
			pz := cz + rz*cl*math.Sin(lon)*bump
			py := yBase + ry*sl*(0.92+0.12*math.Sin(4.0*lon+phaseA)*cl)
			if r == 0 {
				py = yBase
			}
			grid[r][s] = mstbV3(px, py, pz)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			p00 := grid[r][s]
			p10 := grid[r][s+1]
			p11 := grid[r+1][s+1]
			p01 := grid[r+1][s]
			if r == rings-1 {
				sm.addTri(p00, p01, p10,
					math3d.Vec2{X: float32(s) / float32(segs), Y: float32(r) / float32(rings)},
					math3d.Vec2{X: 0.5, Y: 1.0},
					math3d.Vec2{X: float32(s+1) / float32(segs), Y: float32(r) / float32(rings)},
				)
			} else {
				sm.addQuad(p00, p01, p11, p10, 0.5, 0.5)
			}
		}
	}
}

// ============================================================================
// Shared Stable Props
// ============================================================================

// mstbAddStallGate places a half-height wooden stall gate hinged at (xHinge, yBase, zGate)
// spanning width gateW toward +X, rotated slightly open by yaw.
func mstbAddStallGate(b mstbBuckets, xHinge, yBase, zGate, gateW, gateH, yaw float64, ornate bool) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) math3d.Vec3 {
		return mstbV3(xHinge+lx*c+lz*s, yBase+ly, zGate-lx*s+lz*c)
	}
	addLocalBox := func(sm *mstbSubmesh, lx, ly, lz, sx, sy, sz float64) {
		wc := toWorld(lx, ly, lz)
		sm.addRotBoxY(float64(wc.X), float64(wc.Y), float64(wc.Z), sx, sy, sz, yaw)
	}

	thick := 0.06
	railH := 0.11
	// Top, middle, and bottom rails
	addLocalBox(b.timber, gateW*0.5, gateH-railH*0.5, 0, gateW, railH, thick*1.2)
	addLocalBox(b.timber, gateW*0.5, gateH*0.5, 0, gateW, railH*0.85, thick*1.1)
	addLocalBox(b.timber, gateW*0.5, railH*0.5+0.04, 0, gateW, railH, thick*1.2)

	// Vertical planks
	plankCount := max(5, int(math.Round(gateW/0.16)))
	plankW := (gateW - 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		lx := 0.04 + (float64(i)+0.5)*plankW
		addLocalBox(b.plank, lx, gateH*0.5, 0, plankW*0.92, gateH-0.08, thick*0.72)
	}

	// Diagonal Z-brace on front face (rustic) or recessed trim (manor)
	if !ornate {
		pA := toWorld(0.08, 0.14, thick*0.55)
		pB := toWorld(gateW-0.08, gateH-0.12, thick*0.55)
		b.timber.addOrientedBox(pA, pB, 0.09, 0.04)
	} else {
		// Manor upper brass/iron trim bar & ring pull
		addLocalBox(b.timber, 0.06, gateH*0.5, 0, 0.09, gateH, thick*1.25)
		addLocalBox(b.timber, gateW-0.06, gateH*0.5, 0, 0.09, gateH, thick*1.25)
		ringC := toWorld(gateW-0.16, gateH*0.72, thick*0.75)
		b.brass.addTorusArc(ringC, mstbV3(s, 0, c), mstbV3(c, 0, -s), 0.045, 0.011, 0, math.Pi*2, 12, 6)
	}

	// Forged iron strap hinges (2) and latch bolt
	hingeMat := b.iron
	if ornate {
		hingeMat = b.brass
	}
	for _, hy := range []float64{gateH * 0.24, gateH * 0.78} {
		addLocalBox(hingeMat, 0.18, hy, thick*0.68, 0.36, 0.055, 0.02)
		addLocalBox(hingeMat, 0.02, hy, 0, 0.05, 0.09, thick*1.5)
	}
	// Latch bar on the free end
	addLocalBox(b.iron, gateW-0.06, gateH*0.80, thick*0.72, 0.18, 0.04, 0.025)
}

// mstbAddHayManger builds a corner slatted wooden feed rack piled with golden hay.
func mstbAddHayManger(b mstbBuckets, xCorner, yFloor, zBack float64, sideSign float64, rng *mstbRNG, stoneBase bool) {
	// sideSign = +1 puts manger on left side of stall (+X from corner), -1 puts on right side.
	w := 0.85
	d := 0.56
	cx := xCorner + sideSign*(w*0.5+0.08)
	cz := zBack + d*0.5 + 0.08
	mangerTop := yFloor + 1.08

	if stoneBase {
		b.stone.addBox(cx, yFloor+0.36, cz, w, 0.72, d)
		b.timber.addBox(cx, yFloor+0.76, cz, w+0.06, 0.08, d+0.06)
	} else {
		// Wooden corner legs & trough box
		for _, dx := range []float64{-w * 0.44, w * 0.44} {
			for _, dz := range []float64{-d * 0.42, d * 0.42} {
				b.timber.addBox(cx+dx, yFloor+0.42, cz+dz, 0.08, 0.84, 0.08)
			}
		}
		b.plank.addBox(cx, yFloor+0.78, cz, w, 0.28, d)
	}

	// Slatted hay rack angled slightly forward above the trough
	rackY0 := yFloor + 0.90
	rackY1 := mangerTop + 0.42
	b.timber.addBox(cx, rackY1, cz+d*0.36, w+0.04, 0.07, 0.07)
	b.timber.addBox(cx, rackY0, cz+d*0.18, w+0.04, 0.06, 0.06)
	slats := 6
	for i := 0; i < slats; i++ {
		t := (float64(i) + 0.5) / float64(slats)
		sx := cx - w*0.44 + t*(w*0.88)
		b.plank.addOrientedBox(
			mstbV3(sx, rackY0, cz+d*0.18),
			mstbV3(sx, rackY1, cz+d*0.36),
			0.045, 0.035,
		)
	}

	// Golden hay piled inside the manger and overflowing slightly
	b.hay.addHayMound(cx, yFloor+0.88, cz, w*0.46, 0.44, d*0.42, rng)
	b.hay.addHayMound(cx+sideSign*0.08, yFloor+1.02, cz-0.04, w*0.34, 0.34, d*0.32, rng)
}

// mstbAddStrawBedding scatters golden straw bedding mounds across a stall floor.
func mstbAddStrawBedding(b mstbBuckets, cx, yFloor, cz, stallW, stallD float64, rng *mstbRNG) {
	b.hay.addHayMound(cx+rng.rangef(-0.2, 0.2), yFloor, cz+rng.rangef(-0.25, 0.15), stallW*0.36, 0.14, stallD*0.30, rng)
	for i := 0; i < 3; i++ {
		ox := rng.rangef(-stallW*0.32, stallW*0.32)
		oz := rng.rangef(-stallD*0.28, stallD*0.24)
		b.hay.addHayMound(cx+ox, yFloor, cz+oz, rng.rangef(0.28, 0.48), rng.rangef(0.06, 0.11), rng.rangef(0.24, 0.42), rng)
	}
}

// mstbAddWaterTrough builds either a wooden plank trough with iron bands or a carved stone trough.
func mstbAddWaterTrough(b mstbBuckets, cx, yFloor, cz, length, width, height float64, stone bool) {
	if stone {
		// Carved stone pedestal legs and basin
		b.stone.addBox(cx-length*0.34, yFloor+0.12, cz, 0.24, 0.24, width*0.84)
		b.stone.addBox(cx+length*0.34, yFloor+0.12, cz, 0.24, 0.24, width*0.84)
		wallT := 0.10
		baseY := yFloor + 0.22
		basinH := height - 0.22
		b.stone.addBox(cx, baseY+0.06, cz, length, 0.12, width)
		b.stone.addBox(cx, baseY+basinH*0.5, cz+width*0.5-wallT*0.5, length, basinH, wallT)
		b.stone.addBox(cx, baseY+basinH*0.5, cz-width*0.5+wallT*0.5, length, basinH, wallT)
		b.stone.addBox(cx-length*0.5+wallT*0.5, baseY+basinH*0.5, cz, wallT, basinH, width-wallT*2)
		b.stone.addBox(cx+length*0.5-wallT*0.5, baseY+basinH*0.5, cz, wallT, basinH, width-wallT*2)
		b.water.addBox(cx, yFloor+height-0.09, cz, length-wallT*2.1, 0.04, width-wallT*2.1)
		return
	}

	// Rustic wooden plank trough with corner legs and iron straps
	for _, dx := range []float64{-length * 0.40, length * 0.40} {
		for _, dz := range []float64{-width * 0.36, width * 0.36} {
			b.timber.addBox(cx+dx, yFloor+0.12, cz+dz, 0.09, 0.24, 0.09)
		}
	}
	wallT := 0.06
	baseY := yFloor + 0.18
	basinH := height - 0.18
	b.plank.addBox(cx, baseY+0.04, cz, length, 0.08, width)
	b.plank.addBox(cx, baseY+basinH*0.5, cz+width*0.5-wallT*0.5, length, basinH, wallT)
	b.plank.addBox(cx, baseY+basinH*0.5, cz-width*0.5+wallT*0.5, length, basinH, wallT)
	b.plank.addBox(cx-length*0.5+wallT*0.5, baseY+basinH*0.5, cz, wallT, basinH, width-wallT*2)
	b.plank.addBox(cx+length*0.5-wallT*0.5, baseY+basinH*0.5, cz, wallT, basinH, width-wallT*2)

	// Forged iron reinforcement straps
	for _, dx := range []float64{-length * 0.32, length * 0.32} {
		b.iron.addBox(cx+dx, baseY+basinH*0.5, cz+width*0.5+0.008, 0.05, basinH+0.02, 0.018)
		b.iron.addBox(cx+dx, baseY+basinH*0.5, cz-width*0.5-0.008, 0.05, basinH+0.02, 0.018)
	}
	b.water.addBox(cx, yFloor+height-0.08, cz, length-wallT*2.2, 0.03, width-wallT*2.2)
}

// mstbAddWaterBarrel builds a hooped wooden water barrel filled with water.
func mstbAddWaterBarrel(b mstbBuckets, cx, yFloor, cz, radius, height float64) {
	midY := yFloor + height*0.5
	// Bulged two-segment staved cylinder
	b.plank.addCylinder(mstbV3(cx, yFloor, cz), mstbV3(cx, midY, cz), radius*0.88, radius, 14)
	b.plank.addCylinder(mstbV3(cx, midY, cz), mstbV3(cx, yFloor+height, cz), radius, radius*0.90, 14)
	// Three iron hoops
	for _, frac := range []float64{0.16, 0.50, 0.84} {
		hy := yFloor + height*frac
		hr := radius * (0.91 + 0.09*math.Sin(frac*math.Pi))
		b.iron.addCylinder(mstbV3(cx, hy-0.022, cz), mstbV3(cx, hy+0.022, cz), hr+0.012, hr+0.012, 14)
	}
	// Water surface near top
	b.water.addCylinder(mstbV3(cx, yFloor+height-0.08, cz), mstbV3(cx, yFloor+height-0.05, cz), radius*0.84, radius*0.84, 14)
}

// mstbAddSaddleRack builds a freestanding/post-side wooden saddle stand with a sculpted leather saddle.
func mstbAddSaddleRack(b mstbBuckets, cx, yFloor, cz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mstbV3(cx+lx*c+lz*s, yFloor+ly, cz-lx*s+lz*c)
	}
	// A-frame wooden saddle stand
	rackH := 0.96
	for _, endX := range []float64{-0.28, 0.28} {
		b.timber.addOrientedBox(xf(endX, 0, -0.26), xf(endX, rackH, 0), 0.06, 0.06)
		b.timber.addOrientedBox(xf(endX, 0, 0.26), xf(endX, rackH, 0), 0.06, 0.06)
		b.timber.addOrientedBox(xf(endX, 0.34, -0.18), xf(endX, 0.34, 0.18), 0.05, 0.04)
	}
	// Top saddle bar
	b.timber.addOrientedBox(xf(-0.36, rackH, 0), xf(0.36, rackH, 0), 0.09, 0.09)

	// Sculpted stitched leather saddle
	seatCenter := xf(0, rackH+0.06, 0)
	b.leather.addRotBoxY(float64(seatCenter.X), float64(seatCenter.Y), float64(seatCenter.Z), 0.48, 0.07, 0.24, yaw)
	// Pommel (front horn) & cantle (rear high back)
	pommel := xf(0.22, rackH+0.15, 0)
	b.leather.addRotBoxY(float64(pommel.X), float64(pommel.Y), float64(pommel.Z), 0.11, 0.14, 0.16, yaw)
	cantle := xf(-0.22, rackH+0.14, 0)
	b.leather.addRotBoxY(float64(cantle.X), float64(cantle.Y), float64(cantle.Z), 0.10, 0.15, 0.26, yaw)
	// Draped leather saddle flaps on both sides + stirrup straps & iron stirrups
	for _, side := range []float64{-1, 1} {
		b.leather.addOrientedBox(xf(0.02, rackH+0.04, side*0.11), xf(0.02, rackH-0.28, side*0.24), 0.34, 0.035)
		b.leather.addOrientedBox(xf(0.05, rackH-0.02, side*0.22), xf(0.05, rackH-0.44, side*0.27), 0.03, 0.015)
		stirrupC := xf(0.05, rackH-0.49, side*0.27)
		b.iron.addTorusArc(stirrupC, mstbV3(c, 0, -s), mstbV3(s, 0, c), 0.055, 0.012, 0, math.Pi*2, 10, 6)
	}
}

// mstbAddPitchfork places a leaning wooden-handled 3-tine pitchfork.
func mstbAddPitchfork(b mstbBuckets, xBase, yFloor, zBase, xTop, yTop, zTop float64) {
	base := mstbV3(xBase, yFloor+0.02, zBase)
	top := mstbV3(xTop, yTop, zTop)
	diff := mstbSub(top, base)
	l := mstbLen(diff)
	if l < 0.4 {
		return
	}
	dir := mstbNorm(diff)
	u, _ := mstbOrthoBasis(dir)

	// Turned wooden handle
	headStart := mstbAdd(base, mstbScale(dir, float32(l*0.76)))
	b.plank.addCylinder(base, headStart, 0.020, 0.018, 8)
	// Forged iron ferrule & crossbar
	crossPos := mstbAdd(headStart, mstbScale(dir, 0.08))
	b.iron.addCylinder(headStart, crossPos, 0.025, 0.022, 8)
	barL := mstbSub(crossPos, mstbScale(u, 0.14))
	barR := mstbAdd(crossPos, mstbScale(u, 0.14))
	b.iron.addOrientedBox(barL, barR, 0.026, 0.022)
	// Three iron tines
	for _, off := range []float32{-0.13, 0.0, 0.13} {
		tStart := mstbAdd(crossPos, mstbScale(u, off))
		tEnd := mstbAdd(tStart, mstbScale(dir, 0.34))
		b.iron.addCylinder(tStart, tEnd, 0.011, 0.003, 6)
	}
}

// mstbAddHorseshoe mounts a forged iron horseshoe above the front entrance beam.
func mstbAddHorseshoe(b mstbBuckets, cx, cy, cz, radius float64) {
	// Open-upward lucky horseshoe in XY plane
	b.iron.addTorusArc(
		mstbV3(cx, cy, cz),
		mstbV3(0, 0, 1),
		mstbV3(1, 0, 0),
		radius, radius*0.18,
		-math.Pi*1.12, math.Pi*0.12,
		14, 6,
	)
}

// mstbAddWagonWheel builds a spoked wooden wagon wheel leaning near a post.
func mstbAddWagonWheel(b mstbBuckets, cx, yFloor, cz, radius, yaw, lean float64) {
	// Wheel plane normal starts along +Z, rotated by yaw around Y and tilted by lean around local X.
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cl, sl := math.Cos(lean), math.Sin(lean)
	// Local basis: lx along wheel right, ly along wheel up, lz along wheel axle
	lx := mstbV3(cy, 0, -sy)
	ly := mstbV3(sy*sl, cl, cy*sl)
	lz := mstbV3(sy*cl, -sl, cy*cl)

	center := mstbV3(cx, yFloor+radius*cl+0.02, cz)
	// Wooden felloe rim + outer iron tire
	b.timber.addTorusArc(center, lz, lx, radius-0.035, 0.036, 0, math.Pi*2, 20, 8)
	b.iron.addTorusArc(center, lz, lx, radius, 0.015, 0, math.Pi*2, 20, 6)

	// Hub and iron hub bands
	hubA := mstbSub(center, mstbScale(lz, 0.12))
	hubB := mstbAdd(center, mstbScale(lz, 0.12))
	b.timber.addCylinder(hubA, hubB, 0.095, 0.085, 10)
	b.iron.addCylinder(mstbSub(center, mstbScale(lz, 0.11)), mstbSub(center, mstbScale(lz, 0.07)), 0.10, 0.10, 10)
	b.iron.addCylinder(mstbAdd(center, mstbScale(lz, 0.07)), mstbAdd(center, mstbScale(lz, 0.11)), 0.095, 0.095, 10)

	// 10 radial wooden spokes
	spokes := 10
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		dir := mstbAdd(mstbScale(lx, float32(math.Cos(ang))), mstbScale(ly, float32(math.Sin(ang))))
		p0 := mstbAdd(center, mstbScale(dir, 0.08))
		p1 := mstbAdd(center, mstbScale(dir, float32(radius-0.05)))
		b.plank.addCylinder(p0, p1, 0.022, 0.017, 6)
	}
}

// mstbAddHangingLantern mounts a bracketed lantern with emissive warm amber glass.
func mstbAddHangingLantern(b mstbBuckets, xWall, yMount, zWall, projZ float64, useBrass bool) {
	metal := b.iron
	if useBrass {
		metal = b.brass
	}
	// Wall backplate & bracket arm protruding along +Z
	metal.addBox(xWall, yMount, zWall+0.02, 0.08, 0.26, 0.03)
	armEndZ := zWall + projZ
	metal.addBox(xWall, yMount+0.08, zWall+projZ*0.5, 0.035, 0.035, projZ)
	metal.addOrientedBox(mstbV3(xWall, yMount-0.08, zWall+0.02), mstbV3(xWall, yMount+0.08, zWall+projZ*0.72), 0.025, 0.025)

	// Hanging chain/rod & lantern body
	lanTopY := yMount - 0.04
	lanBotY := lanTopY - 0.30
	metal.addCylinder(mstbV3(xWall, yMount+0.06, armEndZ), mstbV3(xWall, lanTopY+0.05, armEndZ), 0.012, 0.012, 6)
	// Cap & base
	metal.addCylinder(mstbV3(xWall, lanTopY, armEndZ), mstbV3(xWall, lanTopY+0.07, armEndZ), 0.13, 0.04, 8)
	metal.addCylinder(mstbV3(xWall, lanBotY-0.04, armEndZ), mstbV3(xWall, lanBotY, armEndZ), 0.06, 0.11, 8)
	// Corner frame bars
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ox := math.Cos(ang) * 0.095
		oz := math.Sin(ang) * 0.095
		metal.addCylinder(mstbV3(xWall+ox, lanBotY, armEndZ+oz), mstbV3(xWall+ox, lanTopY, armEndZ+oz), 0.010, 0.010, 6)
	}
	// Warm glowing glass core
	b.lantern.addCylinder(mstbV3(xWall, lanBotY+0.01, armEndZ), mstbV3(xWall, lanTopY-0.01, armEndZ), 0.075, 0.082, 8)
}

// mstbAddShingledRoofSlope adds a pitched roof deck plus overlapping shingle courses along X.
func mstbAddShingledRoofSlope(b mstbBuckets, xMin, xMax, yEave, yRidge, zEave, zRidge float64, courses int) {
	dx := xMax - xMin
	dy := yRidge - yEave
	dz := zRidge - zEave
	slopeLen := math.Hypot(dy, dz)
	if dx <= 1e-4 || slopeLen <= 1e-4 {
		return
	}
	// Normal pointing outward from slope
	// Going from eave to ridge in YZ: (0, dy, dz). Cross with +X gives outward normal.
	sign := 1.0
	if zEave < zRidge {
		sign = -1.0
	}
	nY := math.Abs(dz) / slopeLen
	nZ := sign * (dy / slopeLen)
	nVec := mstbNorm(mstbV3(0, nY, nZ))

	// Continuous backing roof deck
	deckThick := float32(0.06)
	p00 := mstbV3(xMin, yEave, zEave)
	p10 := mstbV3(xMax, yEave, zEave)
	p11 := mstbV3(xMax, yRidge, zRidge)
	p01 := mstbV3(xMin, yRidge, zRidge)
	q00 := mstbAdd(p00, mstbScale(nVec, deckThick))
	q10 := mstbAdd(p10, mstbScale(nVec, deckThick))
	q11 := mstbAdd(p11, mstbScale(nVec, deckThick))
	q01 := mstbAdd(p01, mstbScale(nVec, deckThick))

	uX := float32(dx)
	uS := float32(slopeLen)
	if zEave > zRidge {
		b.timber.addQuad(q00, q10, q11, q01, uX, uS)
		b.timber.addQuad(p10, p00, p01, p11, uX, uS)
		b.timber.addQuad(p00, p10, q10, q00, uX, deckThick)
		b.timber.addQuad(p11, p01, q01, q11, uX, deckThick)
		b.timber.addQuad(p10, p11, q11, q10, uS, deckThick)
		b.timber.addQuad(p01, p00, q00, q01, uS, deckThick)
	} else {
		b.timber.addQuad(q10, q00, q01, q11, uX, uS)
		b.timber.addQuad(p00, p10, p11, p01, uX, uS)
		b.timber.addQuad(p10, p00, q00, q10, uX, deckThick)
		b.timber.addQuad(p01, p11, q11, q01, uX, deckThick)
		b.timber.addQuad(p00, p01, q01, q00, uS, deckThick)
		b.timber.addQuad(p11, p10, q10, q11, uS, deckThick)
	}

	// Layered shingle courses on top of the deck
	if courses < 3 {
		courses = 3
	}
	shingleThick := float32(0.032)
	for c := 0; c < courses; c++ {
		t0 := float64(c) / float64(courses)
		t1 := math.Min(1.0, float64(c+1)/float64(courses)+0.025)
		y0 := yEave + dy*t0
		z0 := zEave + dz*t0
		y1 := yEave + dy*t1
		z1 := zEave + dz*t1
		// Slight overlap tilt so each course catches light cleanly
		lift0 := deckThick + shingleThick*1.35
		lift1 := deckThick + shingleThick*0.65

		a0 := mstbAdd(mstbV3(xMin, y0, z0), mstbScale(nVec, lift0))
		a1 := mstbAdd(mstbV3(xMax, y0, z0), mstbScale(nVec, lift0))
		b1 := mstbAdd(mstbV3(xMax, y1, z1), mstbScale(nVec, lift1))
		b0 := mstbAdd(mstbV3(xMin, y1, z1), mstbScale(nVec, lift1))

		lip0 := mstbAdd(mstbV3(xMin, y0, z0), mstbScale(nVec, deckThick))
		lip1 := mstbAdd(mstbV3(xMax, y0, z0), mstbScale(nVec, deckThick))

		vCourse := float32(slopeLen / float64(courses))
		if zEave > zRidge {
			b.roof.addQuad(a0, a1, b1, b0, uX, vCourse)
			b.roof.addQuad(lip0, lip1, a1, a0, uX, shingleThick)
		} else {
			b.roof.addQuad(a1, a0, b0, b1, uX, vCourse)
			b.roof.addQuad(lip1, lip0, a0, a1, uX, shingleThick)
		}
	}
}

// ============================================================================
// Style 1: Medieval RPG Timber Horse Stable
// ============================================================================

func mstbBuildMedieval(cfg mstbNormalized, rng *mstbRNG, b mstbBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	stalls := cfg.stalls
	halfW := w * 0.5
	zBack := -d * 0.5
	zFront := d * 0.5
	floorH := 0.08
	eaveH := h * 0.62
	if eaveH < 2.2 {
		eaveH = 2.2
	}
	if eaveH > h-0.75 {
		eaveH = h - 0.75
	}

	// Ground foundation pad (cobblestone/packed stone apron extending slightly in front)
	b.masonry.addBox(0, floorH*0.5, 0.25, w+0.7, floorH, d+1.1)

	postSize := 0.22
	bayW := (w - postSize) / float64(stalls)

	// Structural front & back oak posts on cut-stone plinths
	for i := 0; i <= stalls; i++ {
		px := -halfW + postSize*0.5 + float64(i)*bayW
		// Front post & stone plinth
		b.stone.addBox(px, floorH+0.12, zFront-0.12, postSize+0.12, 0.24, postSize+0.12)
		b.timber.addBox(px, floorH+0.24+(eaveH-floorH-0.24)*0.5, zFront-0.12, postSize, eaveH-floorH-0.24, postSize)
		// Back post & stone plinth
		b.stone.addBox(px, floorH+0.12, zBack+0.12, postSize+0.12, 0.24, postSize+0.12)
		b.timber.addBox(px, floorH+0.24+(eaveH-floorH-0.24)*0.5, zBack+0.12, postSize, eaveH-floorH-0.24, postSize)

		// Cross tie beam connecting front and back posts
		b.timber.addBox(px, eaveH-0.08, 0, postSize*0.92, 0.20, d-0.10)

		// Knee braces on front beam
		if i < stalls {
			b.timber.addOrientedBox(mstbV3(px+0.08, eaveH-0.78, zFront-0.12), mstbV3(px+0.68, eaveH-0.12, zFront-0.12), 0.12, 0.12)
		}
		if i > 0 {
			b.timber.addOrientedBox(mstbV3(px-0.08, eaveH-0.78, zFront-0.12), mstbV3(px-0.68, eaveH-0.12, zFront-0.12), 0.12, 0.12)
		}
	}

	// Longitudinal front and back header beams
	b.timber.addBox(0, eaveH-0.06, zFront-0.12, w+0.4, 0.24, postSize*1.05)
	b.timber.addBox(0, eaveH-0.06, zBack+0.12, w+0.4, 0.24, postSize*1.05)

	// Horizontal plank back wall & left/right end walls
	wallH := eaveH - floorH - 0.16
	plankRows := max(6, int(math.Round(wallH/0.26)))
	rowH := wallH / float64(plankRows)
	for r := 0; r < plankRows; r++ {
		py := floorH + 0.08 + (float64(r)+0.5)*rowH
		// Back wall planks
		b.plank.addBox(0, py, zBack+0.06, w-0.12, rowH*0.92, 0.08)
		// Left & right end wall planks
		b.plank.addBox(-halfW+0.06, py, 0, 0.08, rowH*0.92, d-0.24)
		b.plank.addBox(halfW-0.06, py, 0, 0.08, rowH*0.92, d-0.24)
	}
	// Mid horizontal timber girts on back & side walls
	b.timber.addBox(0, floorH+wallH*0.52, zBack+0.12, w-0.08, 0.14, 0.14)
	b.timber.addBox(-halfW+0.12, floorH+wallH*0.52, 0, 0.14, 0.14, d-0.20)
	b.timber.addBox(halfW-0.12, floorH+wallH*0.52, 0, 0.14, 0.14, d-0.20)

	// Interior stall partition walls & half-height stall gates
	partLowH := 1.28
	partTopH := math.Min(eaveH-0.24, 2.08)
	for i := 1; i < stalls; i++ {
		px := -halfW + postSize*0.5 + float64(i)*bayW
		partD := d - 0.50
		partCZ := zBack + 0.20 + partD*0.5
		// Lower solid oak planks
		b.plank.addBox(px, floorH+partLowH*0.5, partCZ, 0.09, partLowH, partD)
		b.timber.addBox(px, floorH+partLowH, partCZ, 0.14, 0.10, partD+0.04)
		b.timber.addBox(px, floorH+partTopH, partCZ, 0.14, 0.10, partD+0.04)
		// Upper vertical timber bars
		bars := max(5, int(math.Round(partD/0.24)))
		for k := 0; k < bars; k++ {
			bz := zBack + 0.34 + (float64(k)+0.5)*((partD-0.28)/float64(bars))
			b.timber.addBox(px, floorH+partLowH+(partTopH-partLowH)*0.5, bz, 0.055, partTopH-partLowH-0.06, 0.055)
		}
	}

	// Half-height wooden stall gates (one per stall)
	gateH := 1.24
	for i := 0; i < stalls; i++ {
		xLeft := -halfW + postSize + float64(i)*bayW
		gateW := bayW - postSize - 0.06
		if gateW < 0.8 {
			gateW = 0.8
		}
		// Deterministic subtle ajar swing (center stall slightly more open)
		ajar := rng.rangef(0.05, 0.22)
		if i == stalls/2 {
			ajar = rng.rangef(0.32, 0.58)
		}
		mstbAddStallGate(b, xLeft+0.02, floorH+0.04, zFront-0.12, gateW, gateH, ajar, false)
	}

	// Pitched shingled gable roof
	overhangX := 0.45
	overhangZ := 0.55
	roofYBase := eaveH - 0.08
	roofRidgeY := h - 0.08
	zRoofFront := zFront + overhangZ
	zRoofBack := zBack - overhangZ
	zRidge := 0.0

	// Ridge beam
	b.timber.addBox(0, roofRidgeY-0.08, zRidge, w+overhangX*2, 0.20, 0.18)

	// Exposed rafters along bays
	rafterCount := stalls*2 + 1
	for i := 0; i < rafterCount; i++ {
		rx := -(halfW + overhangX*0.7) + float64(i)*((w+overhangX*1.4)/float64(rafterCount-1))
		b.timber.addOrientedBox(mstbV3(rx, roofYBase-0.06, zRoofFront), mstbV3(rx, roofRidgeY-0.04, zRidge), 0.11, 0.14)
		b.timber.addOrientedBox(mstbV3(rx, roofYBase-0.06, zRoofBack), mstbV3(rx, roofRidgeY-0.04, zRidge), 0.11, 0.14)
	}

	// Gable end plank infills
	b.plank.addGableEndX(-halfW+0.08, 0.10, eaveH-0.04, roofRidgeY-0.06, zBack+0.08, zFront-0.08)
	b.plank.addGableEndX(halfW-0.08, 0.10, eaveH-0.04, roofRidgeY-0.06, zBack+0.08, zFront-0.08)

	// Shingled roof slopes + ridge cap
	mstbAddShingledRoofSlope(b, -halfW-overhangX, halfW+overhangX, roofYBase, roofRidgeY, zRoofFront, zRidge, 8)
	mstbAddShingledRoofSlope(b, -halfW-overhangX, halfW+overhangX, roofYBase, roofRidgeY, zRoofBack, zRidge, 8)
	b.roof.addBox(0, roofRidgeY+0.08, zRidge, w+overhangX*2+0.08, 0.12, 0.26)

	if !cfg.props {
		return
	}

	// Per-stall straw bedding & corner hay mangers
	for i := 0; i < stalls; i++ {
		stallCX := -halfW + postSize*0.5 + (float64(i)+0.5)*bayW
		xLeft := -halfW + postSize*0.5 + float64(i)*bayW + 0.08
		mstbAddStrawBedding(b, stallCX, floorH, 0.0, bayW-0.3, d-0.6, rng)
		mstbAddHayManger(b, xLeft, floorH, zBack+0.12, 1.0, rng, false)
	}

	// Wooden water trough out front-left
	mstbAddWaterTrough(b, -halfW+0.95, floorH, zFront+0.55, 1.45, 0.58, 0.64, false)

	// Hanging saddle rack with stitched leather saddle on the right side
	mstbAddSaddleRack(b, halfW+0.58, 0, zFront-0.85, math.Pi*0.5)

	// Leaning pitchfork against the right-front post
	mstbAddPitchfork(b, halfW-0.28, floorH, zFront+0.36, halfW-0.08, floorH+1.72, zFront-0.02)

	// Lucky forged iron horseshoe centered above the middle entrance beam
	mstbAddHorseshoe(b, 0, eaveH-0.06, zFront+0.03, 0.16)

	// Warm iron hanging lanterns flanking the front facade
	mstbAddHangingLantern(b, -halfW+postSize*0.5, eaveH-0.46, zFront, 0.36, false)
	mstbAddHangingLantern(b, halfW-postSize*0.5, eaveH-0.46, zFront, 0.36, false)
}

// ============================================================================
// Style 2: Western Livery Hitching Stable
// ============================================================================

func mstbBuildWestern(cfg mstbNormalized, rng *mstbRNG, b mstbBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	stalls := cfg.stalls
	halfW := w * 0.5
	zBack := -d * 0.5
	zFront := d * 0.5
	porchD := math.Min(1.35, d*0.30)
	zWallFront := zFront - porchD
	floorH := 0.10

	// Packed-earth stall pad & raised wooden porch boardwalk
	b.masonry.addBox(0, floorH*0.4, (zBack+zWallFront)*0.5, w+0.4, floorH*0.8, d-porchD+0.3)
	b.plank.addBox(0, floorH*0.5, zWallFront+porchD*0.5+0.1, w+0.6, floorH, porchD+0.4)

	eaveH := h * 0.52
	if eaveH < 2.3 {
		eaveH = 2.3
	}
	porchEaveH := eaveH - 0.35
	barnRidgeH := h * 0.86
	falseFrontH := h

	postSize := 0.19
	bayW := (w - postSize) / float64(stalls)

	// Main barn side walls & back wall (board-and-batten pine)
	barnWallH := eaveH + 0.85
	b.plank.addBox(0, floorH+barnWallH*0.5, zBack+0.06, w-0.08, barnWallH, 0.10)
	b.plank.addBox(-halfW+0.06, floorH+barnWallH*0.5, (zBack+zWallFront)*0.5, 0.10, barnWallH, d-porchD)
	b.plank.addBox(halfW-0.06, floorH+barnWallH*0.5, (zBack+zWallFront)*0.5, 0.10, barnWallH, d-porchD)
	// Vertical battens on side walls
	battenCount := max(6, int(math.Round((d-porchD)/0.42)))
	for i := 0; i <= battenCount; i++ {
		bz := zBack + 0.12 + float64(i)*((d-porchD-0.24)/float64(battenCount))
		b.timber.addBox(-halfW, floorH+barnWallH*0.5, bz, 0.04, barnWallH, 0.05)
		b.timber.addBox(halfW, floorH+barnWallH*0.5, bz, 0.04, barnWallH, 0.05)
	}

	// Western stepped false-front parapet wall above the stall openings
	upperWallBase := eaveH
	upperWallH := falseFrontH - upperWallBase
	if upperWallH < 1.2 {
		upperWallH = 1.2
	}
	// Full-width lower parapet band
	b.plank.addBox(0, upperWallBase+upperWallH*0.36, zWallFront, w+0.12, upperWallH*0.72, 0.14)
	// Stepped central false-front crown
	crownW := w * 0.64
	b.plank.addBox(0, upperWallBase+upperWallH*0.84, zWallFront, crownW, upperWallH*0.32, 0.16)
	// Horizontal cornice moldings
	b.timber.addBox(0, upperWallBase+upperWallH*0.72, zWallFront+0.06, w+0.24, 0.11, 0.18)
	b.timber.addBox(0, falseFrontH, zWallFront+0.08, crownW+0.22, 0.14, 0.22)

	// Framed horizontal livery signboard across the false front
	signW := w * 0.72
	signH := math.Min(0.68, upperWallH*0.38)
	signY := upperWallBase + upperWallH*0.44
	b.timber.addBox(0, signY, zWallFront+0.11, signW+0.14, signH+0.12, 0.07)
	b.plank.addBox(0, signY, zWallFront+0.14, signW, signH, 0.05)
	// Decorative iron corner bolts on signboard
	for _, sx := range []float64{-signW * 0.46, signW * 0.46} {
		for _, sy := range []float64{-signH * 0.38, signH * 0.38} {
			b.iron.addBox(sx, signY+sy, zWallFront+0.18, 0.05, 0.05, 0.03)
		}
	}

	// Hayloft hoist beam & iron pulley beneath the signboard
	hoistY := upperWallBase + upperWallH*0.16
	b.timber.addBox(0, hoistY, zWallFront+0.36, 0.16, 0.16, 0.85)
	b.iron.addTorusArc(mstbV3(0, hoistY-0.16, zWallFront+0.68), mstbV3(1, 0, 0), mstbV3(0, 1, 0), 0.10, 0.022, 0, math.Pi*2, 12, 6)

	// Stall front wall posts, porch posts, partitions & gates
	for i := 0; i <= stalls; i++ {
		px := -halfW + postSize*0.5 + float64(i)*bayW
		// Inner stall line post
		b.timber.addBox(px, floorH+(eaveH-floorH)*0.5, zWallFront, postSize, eaveH-floorH, postSize)
		// Outer porch post
		b.timber.addBox(px, floorH+(porchEaveH-floorH)*0.5, zFront-0.10, postSize*0.86, porchEaveH-floorH, postSize*0.86)
		// Diagonal porch braces
		if i < stalls {
			b.timber.addOrientedBox(mstbV3(px+0.06, porchEaveH-0.55, zFront-0.10), mstbV3(px+0.52, porchEaveH-0.08, zFront-0.10), 0.09, 0.09)
		}
		if i > 0 {
			b.timber.addOrientedBox(mstbV3(px-0.06, porchEaveH-0.55, zFront-0.10), mstbV3(px-0.52, porchEaveH-0.08, zFront-0.10), 0.09, 0.09)
		}
	}
	b.timber.addBox(0, porchEaveH-0.05, zFront-0.10, w+0.28, 0.18, postSize*0.95)
	b.timber.addBox(0, eaveH-0.06, zWallFront, w+0.12, 0.20, postSize*1.05)

	// Stall partitions & half-height cross-braced stall gates
	for i := 1; i < stalls; i++ {
		px := -halfW + postSize*0.5 + float64(i)*bayW
		partD := d - porchD - 0.30
		partCZ := zBack + 0.18 + partD*0.5
		b.plank.addBox(px, floorH+0.68, partCZ, 0.08, 1.36, partD)
		b.timber.addBox(px, floorH+1.38, partCZ, 0.12, 0.09, partD+0.04)
		b.timber.addBox(px, floorH+1.96, partCZ, 0.12, 0.09, partD+0.04)
	}
	for i := 0; i < stalls; i++ {
		xLeft := -halfW + postSize + float64(i)*bayW
		gateW := bayW - postSize - 0.06
		if gateW < 0.8 {
			gateW = 0.8
		}
		ajar := rng.rangef(0.06, 0.28)
		mstbAddStallGate(b, xLeft+0.02, floorH+0.04, zWallFront, gateW, 1.22, ajar, false)
	}

	// Main barn pitched roof behind the false front
	zBarnMid := 0.5 * (zBack + zWallFront)
	mstbAddShingledRoofSlope(b, -halfW-0.25, halfW+0.25, barnWallH-0.06, barnRidgeH, zBack-0.30, zBarnMid, 6)
	mstbAddShingledRoofSlope(b, -halfW-0.25, halfW+0.25, barnWallH-0.06, barnRidgeH, zWallFront+0.05, zBarnMid, 6)
	b.plank.addGableEndX(-halfW+0.08, 0.09, barnWallH-0.04, barnRidgeH-0.04, zBack+0.08, zWallFront-0.06)
	b.plank.addGableEndX(halfW-0.08, 0.09, barnWallH-0.04, barnRidgeH-0.04, zBack+0.08, zWallFront-0.06)

	// Sloped porch awning roof
	mstbAddShingledRoofSlope(b, -halfW-0.30, halfW+0.30, porchEaveH-0.04, eaveH+0.12, zFront+0.32, zWallFront+0.04, 5)

	if !cfg.props {
		return
	}

	// Per-stall straw bedding & corner hay mangers
	for i := 0; i < stalls; i++ {
		stallCX := -halfW + postSize*0.5 + (float64(i)+0.5)*bayW
		xLeft := -halfW + postSize*0.5 + float64(i)*bayW + 0.08
		mstbAddStrawBedding(b, stallCX, floorH, zBarnMid, bayW-0.3, d-porchD-0.5, rng)
		mstbAddHayManger(b, xLeft, floorH, zBack+0.12, 1.0, rng, false)
	}

	// Front timber hitching rail in front of the porch
	railZ := zFront + 1.05
	railW := math.Min(w*0.62, 3.6)
	railH := 1.04
	b.timber.addCylinder(mstbV3(-railW*0.5, 0, railZ), mstbV3(-railW*0.5, railH+0.10, railZ), 0.085, 0.075, 10)
	b.timber.addCylinder(mstbV3(railW*0.5, 0, railZ), mstbV3(railW*0.5, railH+0.10, railZ), 0.085, 0.075, 10)
	b.timber.addCylinder(mstbV3(-railW*0.5-0.25, railH, railZ), mstbV3(railW*0.5+0.25, railH, railZ), 0.065, 0.065, 10)

	// Hooped wooden water barrel on left porch corner
	mstbAddWaterBarrel(b, -halfW+0.55, floorH, zFront-0.32, 0.34, 0.88)

	// Spoked wooden wagon wheel leaning against the right porch post
	mstbAddWagonWheel(b, halfW-0.18, floorH, zFront+0.18, 0.56, -0.35, 0.22)

	// Saddle rack on left side beside barn & lucky horseshoe above center bay
	mstbAddSaddleRack(b, -halfW-0.58, 0, zWallFront-0.4, -math.Pi*0.5)
	mstbAddHorseshoe(b, 0, porchEaveH-0.05, zFront+0.02, 0.15)

	// Warm hanging porch lanterns
	mstbAddHangingLantern(b, -halfW+postSize*0.5, porchEaveH-0.38, zFront, 0.30, true)
	mstbAddHangingLantern(b, halfW-postSize*0.5, porchEaveH-0.38, zFront, 0.30, true)
}

// ============================================================================
// Style 3: Manor Stone & Brick Estate Carriage Stable
// ============================================================================

func mstbBuildManor(cfg mstbNormalized, rng *mstbRNG, b mstbBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	stalls := cfg.stalls
	halfW := w * 0.5
	zBack := -d * 0.5
	zFront := d * 0.5
	floorH := 0.10
	eaveH := h * 0.58
	if eaveH < 2.6 {
		eaveH = 2.6
	}
	if eaveH > h-1.2 {
		eaveH = h - 1.2
	}

	// Dressed cobblestone courtyard slab & perimeter cut-stone foundation plinth
	b.stone.addBox(0, floorH*0.5, 0.35, w+0.9, floorH, d+1.3)
	plinthH := 0.42
	b.stone.addBox(0, floorH+plinthH*0.5, zBack+0.16, w+0.08, plinthH, 0.36)
	b.stone.addBox(-halfW+0.16, floorH+plinthH*0.5, 0, 0.36, plinthH, d+0.08)
	b.stone.addBox(halfW-0.16, floorH+plinthH*0.5, 0, 0.36, plinthH, d+0.08)

	// Brick masonry back & side walls
	wallBase := floorH + plinthH
	wallH := eaveH - wallBase
	b.masonry.addBox(0, wallBase+wallH*0.5, zBack+0.15, w-0.16, wallH, 0.28)
	b.masonry.addBox(-halfW+0.15, wallBase+wallH*0.5, 0, 0.28, wallH, d-0.20)
	b.masonry.addBox(halfW-0.15, wallBase+wallH*0.5, 0, 0.28, wallH, d-0.20)

	// Alternating cut-stone corner quoins on all four corners
	quoinRows := max(5, int(math.Round(wallH/0.36)))
	qH := wallH / float64(quoinRows)
	for r := 0; r < quoinRows; r++ {
		qy := wallBase + (float64(r)+0.5)*qH
		longX := 0.46
		longZ := 0.28
		if r%2 == 1 {
			longX, longZ = 0.28, 0.46
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				qx := sx * (halfW - longX*0.5 + 0.03)
				qz := sz * (d*0.5 - longZ*0.5 + 0.03)
				b.stone.addBox(qx, qy, qz, longX, qH*0.86, longZ)
			}
		}
	}

	// Front stone/brick piers with arched openings and keystones
	pierW := 0.44
	bayW := (w - pierW) / float64(stalls)
	archSpringY := eaveH - 0.85
	if archSpringY < floorH+1.65 {
		archSpringY = floorH + 1.65
	}
	for i := 0; i <= stalls; i++ {
		px := -halfW + pierW*0.5 + float64(i)*bayW
		// Stone pier plinth
		b.stone.addBox(px, floorH+plinthH*0.5, zFront-0.18, pierW+0.08, plinthH, 0.42)
		// Brick pier shaft
		b.masonry.addBox(px, wallBase+wallH*0.5, zFront-0.18, pierW, wallH, 0.34)
		// Cut-stone impost capital at arch springline
		b.stone.addBox(px, archSpringY, zFront-0.18, pierW+0.10, 0.14, 0.42)
	}

	// Spandrel wall & arched voussoirs over each stall opening
	for i := 0; i < stalls; i++ {
		cx := -halfW + pierW*0.5 + (float64(i)+0.5)*bayW
		openW := bayW - pierW
		archR := math.Min(openW*0.48, eaveH-archSpringY-0.22)
		if archR < 0.35 {
			archR = 0.35
		}
		// Stone arch ring
		b.stone.addArchXY(cx, archSpringY, zFront-0.18, archR, 0.22, 0.40, 12)
		// Raised keystone at apex
		b.stone.addBox(cx, archSpringY+archR+0.12, zFront-0.16, 0.22, 0.30, 0.46)
		// Brick lintel frieze above arch
		friezeY0 := archSpringY + archR + 0.16
		if friezeY0 < eaveH-0.06 {
			friezeH := eaveH - friezeY0
			b.masonry.addBox(cx, friezeY0+friezeH*0.5, zFront-0.18, openW+0.04, friezeH, 0.32)
		}
		// Heavy arched timber doorway surround inside opening
		b.timber.addBox(cx-openW*0.5+0.05, floorH+(archSpringY-floorH)*0.5, zFront-0.22, 0.10, archSpringY-floorH, 0.14)
		b.timber.addBox(cx+openW*0.5-0.05, floorH+(archSpringY-floorH)*0.5, zFront-0.22, 0.10, archSpringY-floorH, 0.14)
	}

	// Continuous cut-stone cornice molding around roof eave
	b.stone.addBox(0, eaveH+0.06, zFront-0.14, w+0.34, 0.16, 0.46)
	b.stone.addBox(0, eaveH+0.06, zBack+0.14, w+0.34, 0.16, 0.46)
	b.stone.addBox(-halfW+0.14, eaveH+0.06, 0, 0.46, 0.16, d+0.24)
	b.stone.addBox(halfW-0.14, eaveH+0.06, 0, 0.46, 0.16, d+0.24)

	// Interior oak half-walls topped with wrought-iron stall grilles
	oakWallH := 1.32
	grilleTopH := math.Min(eaveH-0.25, 2.28)
	for i := 1; i < stalls; i++ {
		px := -halfW + pierW*0.5 + float64(i)*bayW
		partD := d - 0.68
		partCZ := zBack + 0.32 + partD*0.5
		b.plank.addBox(px, floorH+oakWallH*0.5, partCZ, 0.11, oakWallH, partD)
		b.timber.addBox(px, floorH+oakWallH, partCZ, 0.16, 0.09, partD+0.04)
		// Wrought-iron top rail & vertical grille bars
		b.iron.addBox(px, floorH+grilleTopH, partCZ, 0.06, 0.06, partD)
		bars := max(8, int(math.Round(partD/0.18)))
		for k := 0; k < bars; k++ {
			bz := zBack + 0.44 + (float64(k)+0.5)*((partD-0.24)/float64(bars))
			b.iron.addCylinder(
				mstbV3(px, floorH+oakWallH+0.03, bz),
				mstbV3(px, floorH+grilleTopH-0.02, bz),
				0.015, 0.015, 6,
			)
		}
	}

	// Ornate paneled half-height oak stall doors
	for i := 0; i < stalls; i++ {
		xLeft := -halfW + pierW + float64(i)*bayW
		gateW := bayW - pierW - 0.14
		if gateW < 0.8 {
			gateW = 0.8
		}
		ajar := rng.rangef(0.04, 0.16)
		if i == stalls/2 {
			ajar = rng.rangef(0.24, 0.44)
		}
		mstbAddStallGate(b, xLeft+0.07, floorH+0.04, zFront-0.22, gateW, 1.32, ajar, true)
	}

	// Steep slate-shingled pitched roof + brick gable ends
	overhangX := 0.34
	overhangZ := 0.42
	roofBaseY := eaveH + 0.10
	roofRidgeY := h - 0.16
	mstbAddShingledRoofSlope(b, -halfW-overhangX, halfW+overhangX, roofBaseY, roofRidgeY, zFront+overhangZ, 0, 9)
	mstbAddShingledRoofSlope(b, -halfW-overhangX, halfW+overhangX, roofBaseY, roofRidgeY, zBack-overhangZ, 0, 9)
	b.stone.addBox(0, roofRidgeY+0.08, 0, w+overhangX*2+0.06, 0.14, 0.24)
	b.masonry.addGableEndX(-halfW+0.15, 0.26, roofBaseY-0.04, roofRidgeY-0.04, zBack+0.14, zFront-0.14)
	b.masonry.addGableEndX(halfW-0.15, 0.26, roofBaseY-0.04, roofRidgeY-0.04, zBack+0.14, zFront-0.14)

	// Central hayloft dormer on front roof slope
	dormW := math.Min(1.75, bayW*0.78)
	dormH := math.Min(1.35, (roofRidgeY-roofBaseY)*0.72)
	dormBaseY := roofBaseY + (roofRidgeY-roofBaseY)*0.18
	dormZFront := zFront - 0.14
	dormZBack := 0.18
	dormMidZ := 0.5 * (dormZFront + dormZBack)
	dormD := dormZFront - dormZBack
	// Dormer side cheeks & front surround
	b.masonry.addBox(-dormW*0.5+0.08, dormBaseY+dormH*0.5, dormMidZ, 0.16, dormH, dormD)
	b.masonry.addBox(dormW*0.5-0.08, dormBaseY+dormH*0.5, dormMidZ, 0.16, dormH, dormD)
	b.stone.addBox(0, dormBaseY+dormH+0.05, dormZFront+0.02, dormW+0.16, 0.12, 0.18)
	// Double timber hayloft shutter doors
	shutterW := (dormW - 0.36) * 0.48
	b.plank.addBox(-shutterW*0.5-0.02, dormBaseY+dormH*0.48, dormZFront-0.04, shutterW, dormH*0.86, 0.07)
	b.plank.addBox(shutterW*0.5+0.02, dormBaseY+dormH*0.48, dormZFront-0.04, shutterW, dormH*0.86, 0.07)
	b.brass.addBox(-0.08, dormBaseY+dormH*0.48, dormZFront+0.01, 0.04, 0.12, 0.03)
	b.brass.addBox(0.08, dormBaseY+dormH*0.48, dormZFront+0.01, 0.04, 0.12, 0.03)
	// Pitched slate dormer gable roof + decorative iron finial
	dormApexY := dormBaseY + dormH + 0.56
	b.roof.addOrientedBox(mstbV3(-dormW*0.58, dormBaseY+dormH+0.04, dormMidZ+0.06), mstbV3(0, dormApexY, dormMidZ+0.06), dormD+0.36, 0.09)
	b.roof.addOrientedBox(mstbV3(dormW*0.58, dormBaseY+dormH+0.04, dormMidZ+0.06), mstbV3(0, dormApexY, dormMidZ+0.06), dormD+0.36, 0.09)
	b.iron.addCylinder(mstbV3(0, dormApexY, dormZFront+0.08), mstbV3(0, dormApexY+0.42, dormZFront+0.08), 0.022, 0.006, 8)

	if !cfg.props {
		return
	}

	// Per-stall straw bedding & stone-based hay mangers
	for i := 0; i < stalls; i++ {
		stallCX := -halfW + pierW*0.5 + (float64(i)+0.5)*bayW
		xLeft := -halfW + pierW*0.5 + float64(i)*bayW + 0.16
		mstbAddStrawBedding(b, stallCX, floorH, -0.1, bayW-0.5, d-0.9, rng)
		mstbAddHayManger(b, xLeft, floorH, zBack+0.28, 1.0, rng, true)
	}

	// Carved stone water trough on front-left courtyard apron
	mstbAddWaterTrough(b, -halfW+1.05, floorH, zFront+0.55, 1.55, 0.62, 0.68, true)

	// Saddle rack with leather saddle & leaning pitchfork
	mstbAddSaddleRack(b, halfW+0.64, 0, zFront-1.0, math.Pi*0.5)
	mstbAddPitchfork(b, halfW-0.24, floorH, zFront+0.42, halfW-0.06, floorH+1.78, zFront+0.02)

	// Wall-mounted brass lanterns on front stone piers
	for i := 0; i <= stalls; i++ {
		if stalls >= 3 && i != 0 && i != stalls && i != stalls/2 {
			continue
		}
		px := -halfW + pierW*0.5 + float64(i)*bayW
		mstbAddHangingLantern(b, px, archSpringY-0.18, zFront, 0.34, true)
	}
}
