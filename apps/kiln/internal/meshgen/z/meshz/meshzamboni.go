package meshz

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mzmbiDefaultStyle = "arena"
	mzmbiDefaultDump  = 0.0
	mzmbiDefaultLit   = true
	mzmbiDefaultSeed  = int64(1)

	mzmbiMaxDumpAngleRad = 52.0 * math.Pi / 180.0
)

var MeshzamboniCommand = &clikit.Command{
	Name:    "meshzamboni",
	Summary: "Generate procedural ice resurfacer Zamboni GLBs (arena, compact, vintage)",
	Define:  mzmbiDefine,
}

type mzmbiOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	dump   float64
	lit    bool
	seed   int64
}

type mzmbiReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Dump      float64    `json:"dump"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mzmbiResult struct {
	clikit.Result
	mzmbiReport
}

func mzmbiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dump    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mzmbiDefaultStyle, "resurfacer `style`: arena, compact, or vintage")
	fs.Float64Var(&width, "width", 0, "overall resurfacer `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall resurfacer `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall resurfacer `height` in meters (0 uses style default)")
	fs.Float64Var(&dump, "dump", mzmbiDefaultDump, "front snow-hopper dump tilt `fraction` in [0, 1]")
	fs.BoolVar(&lit, "lit", mzmbiDefaultLit, "illuminate headlights, work lamps, and amber rotating warning beacon")
	fs.Int64Var(&seed, "seed", mzmbiDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh zamboni takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh zamboni needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mzmbiValidStyle(styleNorm) {
			return clikit.Usagef("-style must be arena, compact, or vintage, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(dump) || math.IsInf(dump, 0) || dump < 0 || dump > 1 {
			return clikit.Usagef("-dump must be finite and in [0, 1], got %v", dump)
		}

		opts := mzmbiOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			dump:   dump,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mzmbiWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mzmbiResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshzamboni"},
			mzmbiReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, dump=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Dump, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mzmbiValidStyle(s string) bool {
	switch s {
	case "arena", "compact", "vintage":
		return true
	default:
		return false
	}
}

func mzmbiStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "compact":
		return 1.68, 3.15, 1.92
	case "vintage":
		return 2.04, 3.92, 2.22
	default: // arena
		return 2.14, 4.10, 2.20
	}
}

func mzmbiResolveOptions(opts mzmbiOptions) mzmbiOptions {
	if opts.style == "" {
		opts.style = mzmbiDefaultStyle
	}
	dw, dd, dh := mzmbiStyleDefaults(opts.style)
	if opts.width <= 0 {
		opts.width = dw
	}
	if opts.depth <= 0 {
		opts.depth = dd
	}
	if opts.height <= 0 {
		opts.height = dh
	}
	if opts.dump < 0 {
		opts.dump = 0
	}
	if opts.dump > 1 {
		opts.dump = 1
	}
	return opts
}

type mzmbiPalette struct {
	bodyPaint     scenemodel.Material
	bodyAccent    scenemodel.Material
	stainless     scenemodel.Material
	chassisSteel  scenemodel.Material
	rubberTire    scenemodel.Material
	seatVinyl     scenemodel.Material
	headlightGlow scenemodel.Material
	beaconGlow    scenemodel.Material
}

func mzmbiMaterialsForStyle(style string, lit bool) mzmbiPalette {
	var headEmissive, beaconEmissive math3d.Vec3
	headBase := math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.76, W: 1.0}
	beaconBase := math3d.Vec4{X: 0.62, Y: 0.36, Z: 0.08, W: 1.0}
	headRough := float32(0.22)
	beaconRough := float32(0.24)
	if lit {
		if style == "vintage" {
			headBase = math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.80, W: 1.0}
			headEmissive = math3d.Vec3{X: 2.15, Y: 1.85, Z: 1.25}
		} else {
			headBase = math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0}
			headEmissive = math3d.Vec3{X: 2.20, Y: 2.38, Z: 2.60}
		}
		beaconBase = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.08, W: 1.0}
		beaconEmissive = math3d.Vec3{X: 2.65, Y: 1.38, Z: 0.14}
		headRough = 0.12
		beaconRough = 0.14
	}

	switch style {
	case "compact":
		return mzmbiPalette{
			bodyPaint: scenemodel.Material{
				Name:      "zamboni_rink_blue_fiberglass",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.41, Z: 0.78, W: 1.0},
				Roughness: 0.25,
				Metallic:  0.10,
			},
			bodyAccent: scenemodel.Material{
				Name:      "zamboni_ice_white_trim",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.96, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.08,
			},
			stainless: scenemodel.Material{
				Name:      "zamboni_brushed_stainless",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
			chassisSteel: scenemodel.Material{
				Name:      "zamboni_chassis_steel",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
				Roughness: 0.54,
				Metallic:  0.76,
			},
			rubberTire: scenemodel.Material{
				Name:      "zamboni_studded_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
			seatVinyl: scenemodel.Material{
				Name:      "zamboni_seat_vinyl",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.04,
			},
			headlightGlow: scenemodel.Material{
				Name:      "zamboni_led_headlamp",
				BaseColor: headBase,
				Roughness: headRough,
				Metallic:  0.06,
				Emissive:  headEmissive,
			},
			beaconGlow: scenemodel.Material{
				Name:      "zamboni_amber_beacon",
				BaseColor: beaconBase,
				Roughness: beaconRough,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			},
		}
	case "vintage":
		return mzmbiPalette{
			bodyPaint: scenemodel.Material{
				Name:      "zamboni_vintage_red_enamel",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.13, Z: 0.13, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.16,
			},
			bodyAccent: scenemodel.Material{
				Name:      "zamboni_vintage_cream_panel",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.87, Z: 0.76, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.08,
			},
			stainless: scenemodel.Material{
				Name:      "zamboni_chrome_steel",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.95,
			},
			chassisSteel: scenemodel.Material{
				Name:      "zamboni_iron_frame",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.60,
				Metallic:  0.72,
			},
			rubberTire: scenemodel.Material{
				Name:      "zamboni_studded_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.91,
				Metallic:  0.02,
			},
			seatVinyl: scenemodel.Material{
				Name:      "zamboni_vintage_saddle_vinyl",
				BaseColor: math3d.Vec4{X: 0.33, Y: 0.19, Z: 0.11, W: 1.0},
				Roughness: 0.64,
				Metallic:  0.03,
			},
			headlightGlow: scenemodel.Material{
				Name:      "zamboni_vintage_headlamp",
				BaseColor: headBase,
				Roughness: headRough,
				Metallic:  0.06,
				Emissive:  headEmissive,
			},
			beaconGlow: scenemodel.Material{
				Name:      "zamboni_amber_beacon",
				BaseColor: beaconBase,
				Roughness: beaconRough,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			},
		}
	default: // arena
		return mzmbiPalette{
			bodyPaint: scenemodel.Material{
				Name:      "zamboni_arena_white_fiberglass",
				BaseColor: math3d.Vec4{X: 0.93, Y: 0.95, Z: 0.97, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.08,
			},
			bodyAccent: scenemodel.Material{
				Name:      "zamboni_hockey_blue_fairing",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.24, Z: 0.56, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.14,
			},
			stainless: scenemodel.Material{
				Name:      "zamboni_brushed_stainless",
				BaseColor: math3d.Vec4{X: 0.79, Y: 0.82, Z: 0.86, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.91,
			},
			chassisSteel: scenemodel.Material{
				Name:      "zamboni_chassis_steel",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.78,
			},
			rubberTire: scenemodel.Material{
				Name:      "zamboni_studded_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
			seatVinyl: scenemodel.Material{
				Name:      "zamboni_seat_vinyl",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.04,
			},
			headlightGlow: scenemodel.Material{
				Name:      "zamboni_led_headlamp",
				BaseColor: headBase,
				Roughness: headRough,
				Metallic:  0.06,
				Emissive:  headEmissive,
			},
			beaconGlow: scenemodel.Material{
				Name:      "zamboni_amber_beacon",
				BaseColor: beaconBase,
				Roughness: beaconRough,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			},
		}
	}
}

type mzmbiSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mzmbiBuilder struct {
	bodyPaint     *mzmbiSubmesh
	bodyAccent    *mzmbiSubmesh
	stainless     *mzmbiSubmesh
	chassisSteel  *mzmbiSubmesh
	rubberTire    *mzmbiSubmesh
	seatVinyl     *mzmbiSubmesh
	headlightGlow *mzmbiSubmesh
	beaconGlow    *mzmbiSubmesh
	rng           *rand.Rand
}

func mzmbiNewBuilder(seed int64) *mzmbiBuilder {
	return &mzmbiBuilder{
		bodyPaint:     &mzmbiSubmesh{},
		bodyAccent:    &mzmbiSubmesh{},
		stainless:     &mzmbiSubmesh{},
		chassisSteel:  &mzmbiSubmesh{},
		rubberTire:    &mzmbiSubmesh{},
		seatVinyl:     &mzmbiSubmesh{},
		headlightGlow: &mzmbiSubmesh{},
		beaconGlow:    &mzmbiSubmesh{},
		rng:           rand.New(rand.NewSource(seed)),
	}
}

func mzmbiBuildScene(opts mzmbiOptions) (*scenemodel.Built, mzmbiReport, error) {
	cfg := mzmbiResolveOptions(opts)
	b := mzmbiNewBuilder(cfg.seed)

	switch cfg.style {
	case "arena":
		b.mzmbiBuildArena(cfg)
	case "compact":
		b.mzmbiBuildCompact(cfg)
	case "vintage":
		b.mzmbiBuildVintage(cfg)
	default:
		return nil, mzmbiReport{}, fmt.Errorf("gen mesh zamboni: unsupported style %q", cfg.style)
	}

	pal := mzmbiMaterialsForStyle(cfg.style, cfg.lit)
	type mzmbiGroup struct {
		mesh *mzmbiSubmesh
		mat  scenemodel.Material
	}
	groups := []mzmbiGroup{
		{b.bodyPaint, pal.bodyPaint},
		{b.bodyAccent, pal.bodyAccent},
		{b.stainless, pal.stainless},
		{b.chassisSteel, pal.chassisSteel},
		{b.rubberTire, pal.rubberTire},
		{b.seatVinyl, pal.seatVinyl},
		{b.headlightGlow, pal.headlightGlow},
		{b.beaconGlow, pal.beaconGlow},
	}

	// Scale smoothly if custom dimensions differ from style defaults.
	baseW, baseD, baseH := mzmbiStyleDefaults(cfg.style)
	sx := cfg.width / baseW
	sy := cfg.height / baseH
	sz := cfg.depth / baseD
	if math.Abs(sx-1.0) > 1e-6 || math.Abs(sy-1.0) > 1e-6 || math.Abs(sz-1.0) > 1e-6 {
		for _, g := range groups {
			mzmbiScaleSubmesh(g.mesh, sx, sy, sz)
		}
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, g := range groups {
		for _, p := range g.mesh.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		for _, g := range groups {
			for i := range g.mesh.positions {
				g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) - minY)
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("zamboni")
	if err := root.AddChild(node); err != nil {
		return nil, mzmbiReport{}, fmt.Errorf("gen mesh zamboni: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"zamboni": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "zamboni",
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

	rep := mzmbiReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Dump:      cfg.dump,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mzmbiCleanVec3(bMin),
		BoundsMax: mzmbiCleanVec3(bMax),
	}
	return built, rep, nil
}

func mzmbiWriteGLB(outPath string, opts mzmbiOptions) (mzmbiReport, error) {
	built, rep, err := mzmbiBuildScene(opts)
	if err != nil {
		return mzmbiReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mzmbiReport{}, fmt.Errorf("gen mesh zamboni: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mzmbiReport{}, fmt.Errorf("gen mesh zamboni: mkdir: %w", err)
	}
	if err := mzmbiWriteFileAtomic(outPath, glbBytes); err != nil {
		return mzmbiReport{}, fmt.Errorf("gen mesh zamboni: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mzmbiWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshzamboni-*.tmp")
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

func mzmbiCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*10000) / 10000
		}
	}
	return v
}

// --- Vector & Transform Helpers ---

type mzmbiV3 struct {
	x, y, z float64
}

func mzmbiAdd(a, b mzmbiV3) mzmbiV3 { return mzmbiV3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mzmbiSub(a, b mzmbiV3) mzmbiV3 { return mzmbiV3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mzmbiMul(a mzmbiV3, s float64) mzmbiV3 {
	return mzmbiV3{a.x * s, a.y * s, a.z * s}
}
func mzmbiDot(a, b mzmbiV3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mzmbiCross(a, b mzmbiV3) mzmbiV3 {
	return mzmbiV3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mzmbiLen(a mzmbiV3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mzmbiNorm(a mzmbiV3) mzmbiV3 {
	l := mzmbiLen(a)
	if l < 1e-12 {
		return mzmbiV3{0, 1, 0}
	}
	return mzmbiV3{a.x / l, a.y / l, a.z / l}
}

type mzmbiPivot struct {
	origin mzmbiV3
	angle  float64 // rotation around +X axis in radians
}

func (pv mzmbiPivot) applyPoint(p mzmbiV3) mzmbiV3 {
	if math.Abs(pv.angle) < 1e-9 {
		return p
	}
	dy := p.y - pv.origin.y
	dz := p.z - pv.origin.z
	c := math.Cos(pv.angle)
	s := math.Sin(pv.angle)
	return mzmbiV3{
		x: p.x,
		y: pv.origin.y + dy*c - dz*s,
		z: pv.origin.z + dy*s + dz*c,
	}
}

func (pv mzmbiPivot) applyDir(d mzmbiV3) mzmbiV3 {
	if math.Abs(pv.angle) < 1e-9 {
		return d
	}
	c := math.Cos(pv.angle)
	s := math.Sin(pv.angle)
	return mzmbiV3{
		x: d.x,
		y: d.y*c - d.z*s,
		z: d.y*s + d.z*c,
	}
}

func mzmbiScaleSubmesh(m *mzmbiSubmesh, sx, sy, sz float64) {
	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * sx)
		m.positions[i].Y = float32(float64(m.positions[i].Y) * sy)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * sz)
	}
	for i := range m.normals {
		nx := float64(m.normals[i].X) * invX
		ny := float64(m.normals[i].Y) * invY
		nz := float64(m.normals[i].Z) * invZ
		n := mzmbiNorm(mzmbiV3{nx, ny, nz})
		m.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

// --- Geometry Primitives ---

func (m *mzmbiSubmesh) addVert(p, n mzmbiV3, u, v float64) uint32 {
	un := mzmbiNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(un.x), Y: float32(un.y), Z: float32(un.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mzmbiSubmesh) addTri(a, b, c mzmbiV3, ua, va, ub, vb, uc, vc float64) {
	n := mzmbiCross(mzmbiSub(b, a), mzmbiSub(c, a))
	if mzmbiLen(n) < 1e-12 {
		return
	}
	un := mzmbiNorm(n)
	i0 := m.addVert(a, un, ua, va)
	i1 := m.addVert(b, un, ub, vb)
	i2 := m.addVert(c, un, uc, vc)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mzmbiSubmesh) addQuad(p0, p1, p2, p3 mzmbiV3, u0, v0, u1, v1 float64) {
	n := mzmbiCross(mzmbiSub(p1, p0), mzmbiSub(p2, p0))
	if mzmbiLen(n) < 1e-12 {
		n = mzmbiCross(mzmbiSub(p2, p0), mzmbiSub(p3, p0))
		if mzmbiLen(n) < 1e-12 {
			return
		}
	}
	un := mzmbiNorm(n)
	i0 := m.addVert(p0, un, u0, v0)
	i1 := m.addVert(p1, un, u1, v0)
	i2 := m.addVert(p2, un, u1, v1)
	i3 := m.addVert(p3, un, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box with optional X-pivot transform.
func (m *mzmbiSubmesh) addBox(cx, cy, cz, sx, sy, sz float64, pv mzmbiPivot) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8]mzmbiV3{
		pv.applyPoint(mzmbiV3{cx - hx, cy - hy, cz - hz}), // 0: L B Back
		pv.applyPoint(mzmbiV3{cx + hx, cy - hy, cz - hz}), // 1: R B Back
		pv.applyPoint(mzmbiV3{cx + hx, cy + hy, cz - hz}), // 2: R T Back
		pv.applyPoint(mzmbiV3{cx - hx, cy + hy, cz - hz}), // 3: L T Back
		pv.applyPoint(mzmbiV3{cx - hx, cy - hy, cz + hz}), // 4: L B Front
		pv.applyPoint(mzmbiV3{cx + hx, cy - hy, cz + hz}), // 5: R B Front
		pv.applyPoint(mzmbiV3{cx + hx, cy + hy, cz + hz}), // 6: R T Front
		pv.applyPoint(mzmbiV3{cx - hx, cy + hy, cz + hz}), // 7: L T Front
	}
	// Front (+Z)
	m.addQuad(c[4], c[5], c[6], c[7], 0, 0, sx, sy)
	// Back (-Z)
	m.addQuad(c[1], c[0], c[3], c[2], 0, 0, sx, sy)
	// Right (+X)
	m.addQuad(c[5], c[1], c[2], c[6], 0, 0, sz, sy)
	// Left (-X)
	m.addQuad(c[0], c[4], c[7], c[3], 0, 0, sz, sy)
	// Top (+Y)
	m.addQuad(c[7], c[6], c[2], c[3], 0, 0, sx, sz)
	// Bottom (-Y)
	m.addQuad(c[0], c[1], c[5], c[4], 0, 0, sx, sz)
}

// addBoxYawPitch adds a box rotated by yaw (Y) and pitch (X) around its center.
func (m *mzmbiSubmesh) addBoxYawPitch(cx, cy, cz, sx, sy, sz, yaw, pitch float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	xf := func(lx, ly, lz float64) mzmbiV3 {
		// Pitch around X
		py := ly*cp - lz*sp
		pz := ly*sp + lz*cp
		// Yaw around Y
		wx := lx*cyaw + pz*syaw
		wz := -lx*syaw + pz*cyaw
		return mzmbiV3{cx + wx, cy + py, cz + wz}
	}
	c := [8]mzmbiV3{
		xf(-hx, -hy, -hz),
		xf(+hx, -hy, -hz),
		xf(+hx, +hy, -hz),
		xf(-hx, +hy, -hz),
		xf(-hx, -hy, +hz),
		xf(+hx, -hy, +hz),
		xf(+hx, +hy, +hz),
		xf(-hx, +hy, +hz),
	}
	m.addQuad(c[4], c[5], c[6], c[7], 0, 0, sx, sy)
	m.addQuad(c[1], c[0], c[3], c[2], 0, 0, sx, sy)
	m.addQuad(c[5], c[1], c[2], c[6], 0, 0, sz, sy)
	m.addQuad(c[0], c[4], c[7], c[3], 0, 0, sz, sy)
	m.addQuad(c[7], c[6], c[2], c[3], 0, 0, sx, sz)
	m.addQuad(c[0], c[1], c[5], c[4], 0, 0, sx, sz)
}

// addExtrudedProfileX extrudes a convex CCW profile in the (z, y) plane across [xMin, xMax].
func (m *mzmbiSubmesh) addExtrudedProfileX(profile [][2]float64, xMin, xMax float64, pv mzmbiPivot) {
	n := len(profile)
	if n < 3 {
		return
	}
	// Compute signed area in (z, y) to guarantee outward normals.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += profile[i][0]*profile[j][1] - profile[j][0]*profile[i][1]
	}
	pts := make([][2]float64, n)
	if area < 0 {
		for i := 0; i < n; i++ {
			pts[i] = profile[n-1-i]
		}
	} else {
		copy(pts, profile)
	}

	// Side perimeter quads.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		segLen := math.Hypot(z1-z0, y1-y0)
		p0 := pv.applyPoint(mzmbiV3{xMin, y0, z0})
		p1 := pv.applyPoint(mzmbiV3{xMax, y0, z0})
		p2 := pv.applyPoint(mzmbiV3{xMax, y1, z1})
		p3 := pv.applyPoint(mzmbiV3{xMin, y1, z1})
		// Check orientation: in (z, y) CCW, edge (dz, dy) has outward normal (0, -dz, dy) or opposite.
		// Verify cross((p1-p0), (p2-p0)) = (xMax-xMin, 0, 0) x (0, dy, dz) = (0, -dx*dz, dx*dy).
		// Wait: for CCW in (z,y), outward normal in (z,y) is (dy, -dz) -> (0, -dz, dy).
		// Cross((1,0,0), (0,dy,dz)) = (0, -dz, dy), which matches outward!
		m.addQuad(p0, p1, p2, p3, 0, 0, xMax-xMin, segLen)
	}

	// End caps at xMin (-X) and xMax (+X) using fan from centroid.
	cz, cy := 0.0, 0.0
	for _, pt := range pts {
		cz += pt[0]
		cy += pt[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	cMin := pv.applyPoint(mzmbiV3{xMin, cy, cz})
	cMax := pv.applyPoint(mzmbiV3{xMax, cy, cz})
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		// +X cap: normal (+1, 0, 0). (0, y0-cy, z0-cz) x (0, y1-cy, z1-cz) has X = (y0-cy)(z1-cz)-(z0-cz)(y1-cy) = -area < 0.
		// So reverse order (cMax, p1, p0) gives +X normal.
		p0Max := pv.applyPoint(mzmbiV3{xMax, y0, z0})
		p1Max := pv.applyPoint(mzmbiV3{xMax, y1, z1})
		m.addTri(cMax, p1Max, p0Max, cz, cy, z1, y1, z0, y0)

		// -X cap: normal (-1, 0, 0). (cMin, p0, p1) gives -X normal.
		p0Min := pv.applyPoint(mzmbiV3{xMin, y0, z0})
		p1Min := pv.applyPoint(mzmbiV3{xMin, y1, z1})
		m.addTri(cMin, p0Min, p1Min, cz, cy, z0, y0, z1, y1)
	}
}

// addCylinder builds a cylinder/frustum between p0 and p1 with radii r0 and r1.
func (m *mzmbiSubmesh) addCylinder(p0, p1 mzmbiV3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mzmbiSub(p1, p0)
	length := mzmbiLen(axis)
	if length < 1e-8 || segs < 3 {
		return
	}
	dir := mzmbiMul(axis, 1.0/length)
	ref := mzmbiV3{0, 1, 0}
	if math.Abs(mzmbiDot(dir, ref)) > 0.95 {
		ref = mzmbiV3{1, 0, 0}
	}
	uAxis := mzmbiNorm(mzmbiCross(ref, dir))
	vAxis := mzmbiCross(dir, uAxis)

	ring0 := make([]mzmbiV3, segs)
	ring1 := make([]mzmbiV3, segs)
	radDir := make([]mzmbiV3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mzmbiAdd(mzmbiMul(uAxis, ca), mzmbiMul(vAxis, sa))
		radDir[i] = rd
		ring0[i] = mzmbiAdd(p0, mzmbiMul(rd, r0))
		ring1[i] = mzmbiAdd(p1, mzmbiMul(rd, r1))
	}

	dr := r0 - r1
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := mzmbiNorm(mzmbiAdd(mzmbiMul(radDir[i], length), mzmbiMul(dir, dr)))
		n1 := mzmbiNorm(mzmbiAdd(mzmbiMul(radDir[j], length), mzmbiMul(dir, dr)))

		v0 := m.addVert(ring0[i], n0, u0, 0)
		v1 := m.addVert(ring0[j], n1, u1, 0)
		v2 := m.addVert(ring1[j], n1, u1, length)
		v3 := m.addVert(ring1[i], n0, u0, length)
		m.indices = append(m.indices, v0, v1, v2, v0, v2, v3)
	}

	if cap0 && r0 > 1e-8 {
		nCap := mzmbiMul(dir, -1)
		cIdx := m.addVert(p0, nCap, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVert(ring0[i], nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capVerts[j], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-8 {
		nCap := dir
		cIdx := m.addVert(p1, nCap, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVert(ring1[i], nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capVerts[i], capVerts[j])
		}
	}
}

// addTorus adds a torus centered at center with normal axis dir, major radius R, minor radius r.
func (m *mzmbiSubmesh) addTorus(center, dir mzmbiV3, majorR, minorR float64, majSegs, minSegs int) {
	axis := mzmbiNorm(dir)
	ref := mzmbiV3{0, 1, 0}
	if math.Abs(mzmbiDot(axis, ref)) > 0.95 {
		ref = mzmbiV3{1, 0, 0}
	}
	uAxis := mzmbiNorm(mzmbiCross(ref, axis))
	vAxis := mzmbiCross(axis, uAxis)

	grid := make([]uint32, (majSegs+1)*(minSegs+1))
	for i := 0; i <= majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mzmbiAdd(mzmbiMul(uAxis, ct), mzmbiMul(vAxis, st))
		ringCenter := mzmbiAdd(center, mzmbiMul(radDir, majorR))
		for j := 0; j <= minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mzmbiAdd(mzmbiMul(radDir, cp), mzmbiMul(axis, sp))
			p := mzmbiAdd(ringCenter, mzmbiMul(n, minorR))
			grid[i*(minSegs+1)+j] = m.addVert(p, n, float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i*(minSegs+1)+j]
			b := grid[(i+1)*(minSegs+1)+j]
			c := grid[(i+1)*(minSegs+1)+j+1]
			d := grid[i*(minSegs+1)+j+1]
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

// addDome adds a hemisphere dome centered at base center with upward axis +Y (or dir).
func (m *mzmbiSubmesh) addDome(center mzmbiV3, radius, height float64, rings, segs int) {
	if rings < 2 || segs < 4 {
		return
	}
	ringIdx := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ringIdx[r] = make([]uint32, segs)
		for s := 0; s < segs; s++ {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			p := mzmbiV3{
				x: center.x + radius*cp*ct,
				y: center.y + height*sp,
				z: center.z + radius*cp*st,
			}
			n := mzmbiNorm(mzmbiV3{cp * ct / radius, sp / height, cp * st / radius})
			ringIdx[r][s] = m.addVert(p, n, float64(s)/float64(segs), float64(r)/float64(rings))
		}
	}
	apex := m.addVert(mzmbiV3{center.x, center.y + height, center.z}, mzmbiV3{0, 1, 0}, 0.5, 1.0)
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			a := ringIdx[r][s]
			b := ringIdx[r][sn]
			c := ringIdx[r+1][sn]
			d := ringIdx[r+1][s]
			m.indices = append(m.indices, a, c, b, a, d, c)
		}
	}
	topRing := ringIdx[rings-1]
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		m.indices = append(m.indices, topRing[s], apex, topRing[sn])
	}
}

// --- Shared Ice Resurfacer Sub-Assemblies ---

func (b *mzmbiBuilder) mzmbiAddWheel(cx, cy, cz, radius, tireWidth float64, studPhase float64) {
	halfW := tireWidth * 0.5
	innerR := radius * 0.54
	pL := mzmbiV3{cx - halfW, cy, cz}
	pR := mzmbiV3{cx + halfW, cy, cz}
	pLBevel := mzmbiV3{cx - halfW*0.86, cy, cz}
	pRBevel := mzmbiV3{cx + halfW*0.86, cy, cz}

	// Main tire tread cylinder + beveled shoulders.
	b.rubberTire.addCylinder(pLBevel, pRBevel, radius, radius, 22, false, false)
	b.rubberTire.addCylinder(pL, pLBevel, radius*0.92, radius, 22, true, false)
	b.rubberTire.addCylinder(pRBevel, pR, radius, radius*0.92, 22, false, true)

	// Recessed steel wheel rim and hubcap.
	rimHalf := halfW * 0.92
	b.chassisSteel.addCylinder(mzmbiV3{cx - rimHalf, cy, cz}, mzmbiV3{cx + rimHalf, cy, cz}, innerR, innerR, 18, true, true)
	b.stainless.addCylinder(mzmbiV3{cx - rimHalf*1.04, cy, cz}, mzmbiV3{cx + rimHalf*1.04, cy, cz}, innerR*0.42, innerR*0.42, 14, true, true)

	// Lug nuts on outer face.
	outerSign := 1.0
	if cx < 0 {
		outerSign = -1.0
	}
	lugX := cx + outerSign*(rimHalf+0.014)
	for i := 0; i < 5; i++ {
		ang := studPhase + 2.0*math.Pi*float64(i)/5.0
		ly := cy + math.Sin(ang)*innerR*0.66
		lz := cz + math.Cos(ang)*innerR*0.66
		b.stainless.addCylinder(
			mzmbiV3{cx + outerSign*(rimHalf-0.01), ly, lz},
			mzmbiV3{lugX, ly, lz},
			0.016, 0.014, 6, false, true,
		)
	}

	// Tungsten-carbide ice studs around two tread tracks.
	studCount := 16
	for _, xOff := range []float64{-halfW * 0.48, halfW * 0.48} {
		for i := 0; i < studCount; i++ {
			ang := studPhase + 2.0*math.Pi*float64(i)/float64(studCount)
			sy := cy + math.Sin(ang)*(radius-0.004)
			sz := cz + math.Cos(ang)*(radius-0.004)
			ey := cy + math.Sin(ang)*(radius+0.008)
			ez := cz + math.Cos(ang)*(radius+0.008)
			b.stainless.addCylinder(
				mzmbiV3{cx + xOff, sy, sz},
				mzmbiV3{cx + xOff, ey, ez},
				0.009, 0.006, 5, false, true,
			)
		}
	}
}

func (b *mzmbiBuilder) mzmbiAddChassis(trackW, frontZ, rearZ, wheelR, tireW, frameY float64) {
	railX := trackW*0.5 - tireW*0.75
	frameLen := (frontZ - rearZ) + 0.92
	frameMidZ := (frontZ + rearZ) * 0.5
	idPv := mzmbiPivot{}

	// Twin longitudinal steel frame rails.
	for _, s := range []float64{-1, 1} {
		b.chassisSteel.addBox(s*railX, frameY, frameMidZ, 0.11, 0.13, frameLen, idPv)
	}
	// Crossmembers & central drivetrain belly pan.
	for _, z := range []float64{rearZ - 0.32, rearZ + 0.25, frameMidZ, frontZ - 0.15, frontZ + 0.36} {
		b.chassisSteel.addBox(0, frameY, z, railX*2.0, 0.10, 0.10, idPv)
	}
	b.chassisSteel.addBox(0, frameY-0.02, frameMidZ-0.08, railX*1.65, 0.08, frameLen*0.52, idPv)

	// Front and rear solid axles + differentials.
	for _, az := range []float64{frontZ, rearZ} {
		b.chassisSteel.addCylinder(
			mzmbiV3{-trackW * 0.5, wheelR, az},
			mzmbiV3{trackW * 0.5, wheelR, az},
			0.055, 0.055, 12, false, false,
		)
		b.chassisSteel.addCylinder(
			mzmbiV3{0, wheelR, az - 0.11},
			mzmbiV3{0, wheelR, az + 0.11},
			0.115, 0.115, 12, true, true,
		)
	}

	// Four studded wheels grounded at y = 0.
	studPhase := b.rng.Float64() * 2.0 * math.Pi
	for _, az := range []float64{frontZ, rearZ} {
		for _, s := range []float64{-1, 1} {
			b.mzmbiAddWheel(s*trackW*0.5, wheelR, az, wheelR, tireW, studPhase+s*0.3)
		}
	}
}

// mzmbiAddConditioner builds the rear stainless ice-conditioner sled, lift arms, and dragging squeegee towel skirt.
func (b *mzmbiBuilder) mzmbiAddConditioner(condW, condZ, frameY, rearAxleZ float64, ripplePhase float64) {
	idPv := mzmbiPivot{}
	condH := 0.34
	condD := 0.58

	// Side runner skids resting directly on the ice at y = 0.
	for _, s := range []float64{-1, 1} {
		b.stainless.addBox(s*(condW*0.5-0.03), 0.035, condZ, 0.06, 0.07, condD+0.06, idPv)
	}

	// Main brushed stainless conditioner box housing.
	b.stainless.addBox(0, 0.05+condH*0.5, condZ, condW-0.04, condH, condD, idPv)
	// Top recessed reinforcement ribs & horizontal auger tube bulge.
	b.stainless.addCylinder(
		mzmbiV3{-condW*0.5 + 0.05, 0.05 + condH + 0.04, condZ + 0.08},
		mzmbiV3{condW*0.5 - 0.05, 0.05 + condH + 0.04, condZ + 0.08},
		0.095, 0.095, 14, true, true,
	)
	// Blade depth adjustment actuator & handwheel on top.
	b.chassisSteel.addCylinder(
		mzmbiV3{0, 0.05 + condH, condZ - 0.10},
		mzmbiV3{0, 0.05 + condH + 0.24, condZ - 0.10},
		0.036, 0.032, 10, false, true,
	)
	b.rubberTire.addTorus(mzmbiV3{0, 0.05 + condH + 0.24, condZ - 0.10}, mzmbiV3{0, 1, 0}, 0.085, 0.016, 14, 8)

	// Twin parallel hydraulic lift arms & down-pressure cylinders connecting conditioner to rear frame.
	for _, s := range []float64{-1, 1} {
		armX := s * (condW * 0.32)
		b.chassisSteel.addCylinder(
			mzmbiV3{armX, frameY, rearAxleZ - 0.16},
			mzmbiV3{armX, 0.24, condZ + condD*0.42},
			0.032, 0.032, 10, true, true,
		)
		// Down-pressure hydraulic ram.
		b.chassisSteel.addCylinder(
			mzmbiV3{armX * 0.78, frameY + 0.34, rearAxleZ - 0.22},
			mzmbiV3{armX * 0.78, 0.36, condZ + 0.06},
			0.034, 0.034, 10, true, true,
		)
		b.stainless.addCylinder(
			mzmbiV3{armX * 0.78, 0.36, condZ + 0.06},
			mzmbiV3{armX * 0.78, 0.22, condZ + 0.06},
			0.020, 0.020, 10, false, true,
		)
	}

	// Rear water spray header bar + squeegee rubber blade + trailing towel skirt.
	sprayZ := condZ - condD*0.5 - 0.04
	b.stainless.addCylinder(
		mzmbiV3{-condW * 0.46, 0.14, sprayZ},
		mzmbiV3{condW * 0.46, 0.14, sprayZ},
		0.022, 0.022, 10, true, true,
	)
	// Rubber squeegee strip.
	b.rubberTire.addBox(0, 0.055, sprayZ-0.02, condW*0.94, 0.11, 0.025, idPv)

	// Segmented trailing ice-finishing towel skirt dragging behind the conditioner.
	towelSegs := 7
	segW := (condW * 0.92) / float64(towelSegs)
	for i := 0; i < towelSegs; i++ {
		tx := -condW*0.46 + (float64(i)+0.5)*segW
		ripple := math.Sin(ripplePhase+float64(i)*1.1) * 0.012
		b.rubberTire.addBoxYawPitch(tx, 0.038+math.Abs(ripple)*0.25, sprayZ-0.14, segW*0.97, 0.022, 0.26, 0, 0.22+ripple)
	}
}

// mzmbiAddAugerChute builds the vertical stainless snow auger conveyor tube and forward discharge elbow.
func (b *mzmbiBuilder) mzmbiAddAugerChute(x, baseY, topY, chuteZ, hopperRearZ float64, exposedRibs bool) {
	// Vertical auger barrel.
	b.stainless.addCylinder(
		mzmbiV3{x, baseY, chuteZ},
		mzmbiV3{x, topY, chuteZ},
		0.145, 0.145, 16, true, true,
	)
	// Flanged collars along the vertical chute.
	for _, frac := range []float64{0.25, 0.60, 0.92} {
		fy := baseY + (topY-baseY)*frac
		b.chassisSteel.addCylinder(
			mzmbiV3{x, fy - 0.02, chuteZ},
			mzmbiV3{x, fy + 0.02, chuteZ},
			0.168, 0.168, 16, true, true,
		)
	}
	if exposedRibs {
		// Vintage external spiral reinforcement rings & belt drive pulley.
		for i := 0; i < 6; i++ {
			ry := baseY + 0.16 + float64(i)*(topY-baseY-0.28)/5.0
			b.stainless.addTorus(mzmbiV3{x, ry, chuteZ}, mzmbiV3{0, 1, 0}, 0.155, 0.014, 16, 6)
		}
	}
	// Top hydraulic auger drive motor.
	b.chassisSteel.addCylinder(
		mzmbiV3{x, topY, chuteZ},
		mzmbiV3{x, topY + 0.18, chuteZ},
		0.095, 0.088, 12, false, true,
	)
	// Angled forward snow-discharge elbow into the dump tank.
	elbowEndZ := hopperRearZ + 0.10
	b.stainless.addCylinder(
		mzmbiV3{x, topY - 0.12, chuteZ + 0.04},
		mzmbiV3{x, topY - 0.22, elbowEndZ},
		0.135, 0.125, 14, true, true,
	)
}

// mzmbiAddDriverStation builds the elevated rear driver platform, padded seat, steering wheel, levers, and handrails.
func (b *mzmbiBuilder) mzmbiAddDriverStation(seatX, deckY, seatZ, deckW, deckD float64, vintageWheel bool, steerTurn float64) {
	idPv := mzmbiPivot{}

	// Textured operator deck + side boarding step.
	b.chassisSteel.addBox(0, deckY-0.035, seatZ+0.04, deckW, 0.07, deckD, idPv)
	b.rubberTire.addBox(seatX, deckY+0.006, seatZ+0.06, deckW*0.48, 0.012, deckD*0.82, idPv)
	// Boarding step on left side.
	stepX := -deckW*0.5 - 0.07
	b.chassisSteel.addBox(stepX, deckY*0.48, seatZ+0.04, 0.16, 0.035, 0.34, idPv)
	b.chassisSteel.addBox(stepX+0.06, deckY*0.72, seatZ+0.04, 0.035, deckY*0.52, 0.04, idPv)

	// Seat pedestal + contoured padded vinyl seat cushion, backrest, and armrests.
	pedTop := deckY + 0.28
	b.chassisSteel.addCylinder(
		mzmbiV3{seatX, deckY, seatZ - 0.04},
		mzmbiV3{seatX, pedTop, seatZ - 0.04},
		0.065, 0.055, 10, false, true,
	)
	b.seatVinyl.addBox(seatX, pedTop+0.055, seatZ, 0.44, 0.11, 0.42, idPv)
	b.seatVinyl.addBoxYawPitch(seatX, pedTop+0.30, seatZ-0.18, 0.42, 0.42, 0.10, 0, -0.14)
	// Side armrests.
	for _, s := range []float64{-1, 1} {
		b.seatVinyl.addBox(seatX+s*0.23, pedTop+0.20, seatZ-0.02, 0.055, 0.055, 0.30, idPv)
		b.chassisSteel.addBox(seatX+s*0.23, pedTop+0.12, seatZ-0.06, 0.03, 0.14, 0.04, idPv)
	}

	// Steering column, console cowl & steering wheel.
	colBase := mzmbiV3{seatX, deckY + 0.04, seatZ + 0.44}
	colTop := mzmbiV3{seatX, deckY + 0.64, seatZ + 0.30}
	b.chassisSteel.addBox(seatX, deckY+0.28, seatZ+0.46, 0.46, 0.48, 0.22, idPv)
	b.seatVinyl.addBox(seatX, deckY+0.53, seatZ+0.46, 0.48, 0.05, 0.24, idPv)
	b.chassisSteel.addCylinder(colBase, colTop, 0.038, 0.032, 10, false, true)

	wheelDir := mzmbiNorm(mzmbiSub(colTop, colBase))
	wheelR := 0.175
	if vintageWheel {
		wheelR = 0.215
	}
	b.rubberTire.addTorus(colTop, wheelDir, wheelR, 0.022, 20, 8)
	b.chassisSteel.addCylinder(
		mzmbiSub(colTop, mzmbiMul(wheelDir, 0.02)),
		mzmbiAdd(colTop, mzmbiMul(wheelDir, 0.03)),
		0.052, 0.042, 12, true, true,
	)
	// Steering wheel spokes.
	ref := mzmbiV3{1, 0, 0}
	uAxis := mzmbiNorm(mzmbiCross(wheelDir, mzmbiCross(ref, wheelDir)))
	vAxis := mzmbiNorm(mzmbiCross(wheelDir, uAxis))
	spokeCount := 3
	for i := 0; i < spokeCount; i++ {
		ang := steerTurn + 2.0*math.Pi*float64(i)/float64(spokeCount)
		sDir := mzmbiAdd(mzmbiMul(uAxis, math.Cos(ang)), mzmbiMul(vAxis, math.Sin(ang)))
		b.stainless.addCylinder(
			colTop,
			mzmbiAdd(colTop, mzmbiMul(sDir, wheelR-0.01)),
			0.013, 0.011, 8, false, false,
		)
	}

	// Hydraulic control levers next to the operator.
	leverBaseX := seatX + 0.30
	if seatX > 0 {
		leverBaseX = seatX - 0.30
	}
	b.chassisSteel.addBox(leverBaseX, deckY+0.34, seatZ+0.26, 0.16, 0.16, 0.28, idPv)
	for i := 0; i < 3; i++ {
		lz := seatZ + 0.18 + float64(i)*0.08
		tilt := -0.18 + float64(i)*0.16
		topY := deckY + 0.58 + float64(i%2)*0.03
		topZ := lz + math.Sin(tilt)*0.16
		b.stainless.addCylinder(
			mzmbiV3{leverBaseX, deckY + 0.40, lz},
			mzmbiV3{leverBaseX, topY, topZ},
			0.010, 0.009, 8, false, false,
		)
		// Knob on top of lever.
		b.bodyAccent.addDome(mzmbiV3{leverBaseX, topY, topZ}, 0.024, 0.026, 4, 8)
		b.rubberTire.addCylinder(
			mzmbiV3{leverBaseX, topY - 0.022, topZ},
			mzmbiV3{leverBaseX, topY, topZ},
			0.020, 0.024, 8, true, false,
		)
	}
}

// mzmbiAddWarningBeacon builds the elevated rotating amber warning beacon on a stainless mast.
func (b *mzmbiBuilder) mzmbiAddWarningBeacon(x, baseY, topY, z float64) {
	// Stainless mast pole.
	b.stainless.addCylinder(
		mzmbiV3{x, baseY, z},
		mzmbiV3{x, topY - 0.15, z},
		0.024, 0.022, 10, true, true,
	)
	// Base mounting collar.
	b.chassisSteel.addCylinder(
		mzmbiV3{x, topY - 0.16, z},
		mzmbiV3{x, topY - 0.10, z},
		0.068, 0.062, 14, true, true,
	)
	// Amber cylindrical lens + rounded dome cap.
	b.beaconGlow.addCylinder(
		mzmbiV3{x, topY - 0.10, z},
		mzmbiV3{x, topY - 0.03, z},
		0.056, 0.054, 16, false, false,
	)
	b.beaconGlow.addDome(mzmbiV3{x, topY - 0.03, z}, 0.054, 0.045, 5, 16)
}

// mzmbiAddHopperHydraulics builds twin telescoping hydraulic lift cylinders connecting chassis to the tilting hopper.
func (b *mzmbiBuilder) mzmbiAddHopperHydraulics(xOffset, baseY, baseZ, attachY, attachZ float64, pv mzmbiPivot) {
	for _, s := range []float64{-1, 1} {
		p0 := mzmbiV3{s * xOffset, baseY, baseZ}
		p1 := pv.applyPoint(mzmbiV3{s * xOffset, attachY, attachZ})
		mid := mzmbiAdd(p0, mzmbiMul(mzmbiSub(p1, p0), 0.56))
		// Lower dark steel cylinder barrel.
		b.chassisSteel.addCylinder(p0, mid, 0.044, 0.044, 12, true, true)
		// Upper chrome piston rod.
		b.stainless.addCylinder(mid, p1, 0.026, 0.026, 12, false, true)
	}
}

// --- Style 1: Arena (Modern Pro Hockey Arena Electric Ice Resurfacer) ---

func (b *mzmbiBuilder) mzmbiBuildArena(cfg mzmbiOptions) {
	w := 2.14
	wheelR := 0.37
	tireW := 0.25
	trackW := w - tireW - 0.06
	frontZ := 0.96
	rearZ := -0.96
	frameY := 0.48
	idPv := mzmbiPivot{}
	steerTurn := (b.rng.Float64()*2.0 - 1.0) * 0.20
	ripplePhase := b.rng.Float64() * 2.0 * math.Pi

	// Undercarriage & 4 studded tires.
	b.mzmbiAddChassis(trackW, frontZ, rearZ, wheelR, tireW, frameY)

	// Sculpted lower side fairings & front/rear rubber bumpers.
	b.rubberTire.addBox(0, 0.44, 1.98, w*0.92, 0.16, 0.12, idPv)
	b.chassisSteel.addBox(0, 0.44, 1.90, w*0.88, 0.12, 0.10, idPv)
	for _, s := range []float64{-1, 1} {
		// Lower mid-body side skirt between wheels.
		b.bodyAccent.addBox(s*(w*0.5-0.06), 0.62, 0.0, 0.12, 0.42, 1.08, idPv)
		// Rear side fairing & twin water tank enclosure.
		b.bodyPaint.addBox(s*(w*0.5-0.22), 0.88, -0.78, 0.42, 0.72, 1.18, idPv)
		b.bodyAccent.addBox(s*(w*0.5-0.015), 0.88, -0.78, 0.04, 0.46, 0.94, idPv)
	}

	// Twin brushed stainless water tanks with filler necks on rear deck sides.
	for _, s := range []float64{-1, 1} {
		tx := s * (w*0.5 - 0.26)
		b.stainless.addCylinder(
			mzmbiV3{tx, 1.08, -1.28},
			mzmbiV3{tx, 1.08, -0.26},
			0.20, 0.20, 16, true, true,
		)
		// Water filler cap.
		b.chassisSteel.addCylinder(
			mzmbiV3{tx, 1.26, -0.52},
			mzmbiV3{tx, 1.33, -0.52},
			0.055, 0.055, 10, false, true,
		)
	}

	// Tilting front snow dump tank (hinged at front axle nose).
	dumpAngle := cfg.dump * mzmbiMaxDumpAngleRad
	hopPv := mzmbiPivot{
		origin: mzmbiV3{0, 0.68, 1.72},
		angle:  dumpAngle,
	}

	// Sculpted aerodynamic arena hopper profile extruded along X.
	hopperW := w - 0.12
	hopperProfile := [][2]float64{
		{-0.18, 0.66},
		{1.72, 0.66},
		{1.94, 0.92},
		{1.88, 1.48},
		{1.56, 1.74},
		{0.10, 1.78},
		{-0.22, 1.56},
	}
	b.bodyPaint.addExtrudedProfileX(hopperProfile, -hopperW*0.5, hopperW*0.5, hopPv)

	// Recessed sponsor panels on both sides of the dump hopper (hockey-blue inset frames).
	for _, s := range []float64{-1, 1} {
		sx := s * (hopperW*0.5 + 0.012)
		b.bodyAccent.addBox(sx, 1.20, 0.82, 0.035, 0.64, 1.48, hopPv)
		b.bodyPaint.addBox(sx+s*0.012, 1.20, 0.82, 0.020, 0.50, 1.32, hopPv)
		// Stainless side grab handle.
		b.stainless.addCylinder(
			hopPv.applyPoint(mzmbiV3{sx + s*0.035, 0.96, 0.14}),
			hopPv.applyPoint(mzmbiV3{sx + s*0.035, 1.34, 0.14}),
			0.016, 0.016, 8, true, true,
		)
	}

	// Front accent nose fascia, intake louver grille & twin LED headlamp bars.
	b.bodyAccent.addBox(0, 1.18, 1.91, hopperW*0.86, 0.36, 0.08, hopPv)
	for i := 0; i < 4; i++ {
		ly := 0.86 + float64(i)*0.055
		b.chassisSteel.addBox(0, ly, 1.92, hopperW*0.64, 0.025, 0.05, hopPv)
	}
	for _, s := range []float64{-1, 1} {
		b.chassisSteel.addBox(s*0.62, 1.22, 1.94, 0.36, 0.12, 0.05, hopPv)
		b.headlightGlow.addBox(s*0.62, 1.22, 1.965, 0.31, 0.08, 0.025, hopPv)
	}

	// Top snow-tank lid lip & rear snow-chute receiver collar.
	b.bodyAccent.addBox(0, 1.79, 0.84, hopperW*0.78, 0.05, 1.32, hopPv)
	b.stainless.addBox(0, 1.66, -0.22, 0.42, 0.30, 0.10, hopPv)

	// Hydraulic lift rams beneath the tilting hopper.
	b.mzmbiAddHopperHydraulics(0.46, frameY+0.06, 0.42, 0.72, 0.32, hopPv)

	// Vertical stainless snow auger conveyor rising behind the hopper.
	b.mzmbiAddAugerChute(0.28, 0.42, 1.76, -0.44, -0.20, false)

	// Elevated rear driver station (classic left-offset seat).
	deckY := 1.18
	b.mzmbiAddDriverStation(-0.34, deckY, -0.94, w*0.84, 0.88, false, steerTurn)

	// Wrap-around stainless operator handrails & rear work-lamp arch.
	railTopY := 1.88
	for _, s := range []float64{-1, 1} {
		rx := s * (w * 0.42)
		b.stainless.addCylinder(mzmbiV3{rx, deckY, -1.34}, mzmbiV3{rx, railTopY, -1.34}, 0.020, 0.020, 10, true, true)
		b.stainless.addCylinder(mzmbiV3{rx, deckY, -0.56}, mzmbiV3{rx, railTopY - 0.18, -0.56}, 0.020, 0.020, 10, true, true)
		b.stainless.addCylinder(mzmbiV3{rx, railTopY, -1.34}, mzmbiV3{rx, railTopY - 0.18, -0.56}, 0.020, 0.020, 10, true, true)
	}
	b.stainless.addCylinder(mzmbiV3{-w * 0.42, railTopY, -1.34}, mzmbiV3{w * 0.42, railTopY, -1.34}, 0.022, 0.022, 10, true, true)

	// Rear LED work lamps aimed down at the ice conditioner + tail marker lamps.
	for _, s := range []float64{-1, 1} {
		b.chassisSteel.addBox(s*0.52, railTopY+0.04, -1.36, 0.14, 0.09, 0.08, idPv)
		b.headlightGlow.addBox(s*0.52, railTopY+0.03, -1.405, 0.11, 0.06, 0.02, idPv)
		b.beaconGlow.addBox(s*0.84, 0.94, -1.38, 0.14, 0.07, 0.03, idPv)
	}

	// Amber rotating warning beacon on elevated right-rear mast.
	b.mzmbiAddWarningBeacon(0.76, railTopY, 2.20, -1.34)

	// Rear ice conditioner sled + squeegee towel skirt.
	b.mzmbiAddConditioner(w+0.02, -1.72, frameY, rearZ, ripplePhase)
}

// --- Style 2: Compact (Nimble Community / Outdoor Rink Resurfacer) ---

func (b *mzmbiBuilder) mzmbiBuildCompact(cfg mzmbiOptions) {
	w := 1.68
	wheelR := 0.31
	tireW := 0.21
	trackW := w - tireW - 0.06
	frontZ := 0.72
	rearZ := -0.72
	frameY := 0.40
	idPv := mzmbiPivot{}
	steerTurn := (b.rng.Float64()*2.0 - 1.0) * 0.22
	ripplePhase := b.rng.Float64() * 2.0 * math.Pi

	// Undercarriage & 4 studded tires.
	b.mzmbiAddChassis(trackW, frontZ, rearZ, wheelR, tireW, frameY)

	// Open tubular side frame & front bumper bar.
	b.chassisSteel.addCylinder(mzmbiV3{-w * 0.46, 0.36, 1.50}, mzmbiV3{w * 0.46, 0.36, 1.50}, 0.038, 0.038, 10, true, true)
	for _, s := range []float64{-1, 1} {
		b.chassisSteel.addCylinder(mzmbiV3{s * (w * 0.46), 0.36, 1.50}, mzmbiV3{s * (w * 0.46), 0.36, -0.95}, 0.030, 0.030, 10, true, true)
		b.chassisSteel.addCylinder(mzmbiV3{s * (w * 0.46), 0.68, 0.15}, mzmbiV3{s * (w * 0.46), 0.68, -0.95}, 0.024, 0.024, 10, true, true)
	}

	// Compact side water tank (right) + battery pack box (left).
	b.stainless.addCylinder(
		mzmbiV3{w*0.5 - 0.24, 0.82, -0.96},
		mzmbiV3{w*0.5 - 0.24, 0.82, -0.18},
		0.19, 0.19, 14, true, true,
	)
	b.bodyAccent.addBox(-(w*0.5 - 0.24), 0.74, -0.56, 0.36, 0.46, 0.72, idPv)

	// Stubby tilting front snow dump hopper.
	dumpAngle := cfg.dump * mzmbiMaxDumpAngleRad
	hopPv := mzmbiPivot{
		origin: mzmbiV3{0, 0.58, 1.32},
		angle:  dumpAngle,
	}
	hopperW := w - 0.14
	hopperProfile := [][2]float64{
		{-0.10, 0.56},
		{1.34, 0.56},
		{1.48, 0.86},
		{1.40, 1.34},
		{1.14, 1.48},
		{0.02, 1.50},
		{-0.14, 1.30},
	}
	b.bodyPaint.addExtrudedProfileX(hopperProfile, -hopperW*0.5, hopperW*0.5, hopPv)

	// Crisp white accent stripes & compact snow hatch on top.
	for _, s := range []float64{-1, 1} {
		b.bodyAccent.addBox(s*(hopperW*0.5+0.01), 1.04, 0.64, 0.03, 0.22, 1.12, hopPv)
	}
	b.bodyAccent.addBox(0, 1.51, 0.62, hopperW*0.72, 0.04, 0.88, hopPv)

	// Front LED work headlamps on brackets.
	for _, s := range []float64{-1, 1} {
		b.chassisSteel.addBox(s*0.48, 1.04, 1.47, 0.18, 0.13, 0.08, hopPv)
		b.headlightGlow.addBox(s*0.48, 1.04, 1.515, 0.14, 0.09, 0.02, hopPv)
	}

	// Hydraulic lift cylinders.
	b.mzmbiAddHopperHydraulics(0.36, frameY+0.04, 0.32, 0.60, 0.26, hopPv)

	// Rotary board/edge-brush arm on left mid-front side (signature compact rink feature).
	armPivot := mzmbiV3{-(w*0.5 - 0.08), 0.44, 0.32}
	armTip := mzmbiV3{-(w*0.5 + 0.22), 0.18, 0.64}
	b.chassisSteel.addCylinder(armPivot, armTip, 0.026, 0.022, 10, true, true)
	b.chassisSteel.addCylinder(
		mzmbiV3{armTip.x, armTip.y + 0.14, armTip.z},
		mzmbiV3{armTip.x, 0.10, armTip.z},
		0.055, 0.055, 10, true, true,
	)
	// Spinning bristle disc hovering just above ice.
	b.rubberTire.addCylinder(
		mzmbiV3{armTip.x, 0.02, armTip.z},
		mzmbiV3{armTip.x, 0.11, armTip.z},
		0.19, 0.17, 16, true, true,
	)
	b.bodyAccent.addCylinder(
		mzmbiV3{armTip.x, 0.11, armTip.z},
		mzmbiV3{armTip.x, 0.14, armTip.z},
		0.18, 0.16, 16, false, true,
	)

	// Compact offset vertical snow auger chute.
	b.mzmbiAddAugerChute(0.24, 0.36, 1.48, -0.34, -0.10, false)

	// Rear operator station (centered-left).
	deckY := 0.96
	b.mzmbiAddDriverStation(-0.20, deckY, -0.72, w*0.84, 0.72, false, steerTurn)

	// Compact safety roll-bar arch & roof strobe bar.
	archTop := 1.76
	for _, s := range []float64{-1, 1} {
		rx := s * (w * 0.40)
		b.stainless.addCylinder(mzmbiV3{rx, deckY, -1.04}, mzmbiV3{rx, archTop, -1.04}, 0.022, 0.022, 10, true, true)
	}
	b.stainless.addCylinder(mzmbiV3{-w * 0.40, archTop, -1.04}, mzmbiV3{w * 0.40, archTop, -1.04}, 0.024, 0.024, 10, true, true)
	// Amber roof strobe beacon centered on the roll-bar.
	b.mzmbiAddWarningBeacon(0, archTop, 1.92, -1.04)

	// Rear work lamp.
	b.chassisSteel.addBox(-0.42, archTop+0.04, -1.06, 0.13, 0.08, 0.07, idPv)
	b.headlightGlow.addBox(-0.42, archTop+0.04, -1.10, 0.10, 0.055, 0.02, idPv)

	// Rear ice conditioner sled + squeegee towel skirt.
	b.mzmbiAddConditioner(w+0.02, -1.36, frameY, rearZ, ripplePhase)
}

// --- Style 3: Vintage (Classic 1960s Boxy Steel-Hooded Jeep-Chassis Ice Resurfacer) ---

func (b *mzmbiBuilder) mzmbiBuildVintage(cfg mzmbiOptions) {
	w := 2.04
	wheelR := 0.39
	tireW := 0.22
	trackW := w - tireW - 0.08
	frontZ := 0.94
	rearZ := -0.92
	frameY := 0.50
	idPv := mzmbiPivot{}
	steerTurn := (b.rng.Float64()*2.0 - 1.0) * 0.25
	ripplePhase := b.rng.Float64() * 2.0 * math.Pi

	// Heavy iron Jeep-chassis undercarriage & 4 studded tires.
	b.mzmbiAddChassis(trackW, frontZ, rearZ, wheelR, tireW, frameY)

	// Classic heavy channel-iron front bumper with twin chrome overriders.
	b.stainless.addBox(0, 0.46, 1.88, w*0.90, 0.14, 0.09, idPv)
	for _, s := range []float64{-1, 1} {
		b.stainless.addBox(s*0.44, 0.50, 1.93, 0.06, 0.24, 0.06, idPv)
	}

	// Stamped flat-top Jeep-style mudguard fenders over all four wheels.
	for _, s := range []float64{-1, 1} {
		fx := s * (trackW * 0.5)
		// Front flat fender + side apron.
		b.bodyPaint.addBox(fx, 0.86, frontZ+0.04, tireW+0.10, 0.045, 0.86, idPv)
		b.bodyPaint.addBoxYawPitch(fx, 0.72, frontZ+0.52, tireW+0.10, 0.30, 0.045, 0, -0.35)
		// Rear boxy fender + side water-tank shroud.
		b.bodyPaint.addBox(fx, 0.86, rearZ, tireW+0.10, 0.045, 0.84, idPv)
		b.bodyPaint.addBox(s*(w*0.5-0.22), 0.90, -0.78, 0.38, 0.64, 1.12, idPv)
		b.bodyAccent.addBox(s*(w*0.5-0.02), 0.90, -0.78, 0.04, 0.34, 0.92, idPv)
	}

	// Twin cylindrical water tanks with brass/chrome filler caps.
	for _, s := range []float64{-1, 1} {
		tx := s * (w*0.5 - 0.26)
		b.stainless.addCylinder(
			mzmbiV3{tx, 1.12, -1.24},
			mzmbiV3{tx, 1.12, -0.26},
			0.18, 0.18, 14, true, true,
		)
		b.stainless.addCylinder(
			mzmbiV3{tx, 1.29, -0.46},
			mzmbiV3{tx, 1.36, -0.46},
			0.05, 0.05, 10, false, true,
		)
	}

	// Boxy tilting steel-hooded snow dump bin (classic 1960s Model HD look).
	dumpAngle := cfg.dump * mzmbiMaxDumpAngleRad
	hopPv := mzmbiPivot{
		origin: mzmbiV3{0, 0.70, 1.66},
		angle:  dumpAngle,
	}
	hopperW := w - 0.36
	hopperProfile := [][2]float64{
		{-0.16, 0.68},
		{1.74, 0.68},
		{1.78, 1.56},
		{1.56, 1.72},
		{-0.16, 1.74},
	}
	b.bodyPaint.addExtrudedProfileX(hopperProfile, -hopperW*0.5, hopperW*0.5, hopPv)

	// Vintage cream side panels & louvered engine hood vents.
	for _, s := range []float64{-1, 1} {
		sx := s * (hopperW*0.5 + 0.015)
		b.bodyAccent.addBox(sx, 1.22, 0.78, 0.03, 0.54, 1.44, hopPv)
		for i := 0; i < 5; i++ {
			vz := 0.24 + float64(i)*0.11
			b.chassisSteel.addBox(sx+s*0.012, 1.20, vz, 0.025, 0.34, 0.035, hopPv)
		}
	}

	// Prominent vertical chrome Jeep-style 7-slot radiator grille.
	b.stainless.addBox(0, 1.14, 1.78, hopperW*0.64, 0.62, 0.05, hopPv)
	for i := -3; i <= 3; i++ {
		gx := float64(i) * 0.125
		b.chassisSteel.addBox(gx, 1.14, 1.805, 0.055, 0.48, 0.03, hopPv)
	}

	// Twin classic round chrome-bezel headlamps on front nose/fenders.
	for _, s := range []float64{-1, 1} {
		hx := s * 0.62
		hy := 1.16
		hz := 1.76
		b.stainless.addCylinder(
			hopPv.applyPoint(mzmbiV3{hx, hy, hz - 0.06}),
			hopPv.applyPoint(mzmbiV3{hx, hy, hz + 0.06}),
			0.115, 0.115, 16, true, true,
		)
		b.headlightGlow.addCylinder(
			hopPv.applyPoint(mzmbiV3{hx, hy, hz + 0.055}),
			hopPv.applyPoint(mzmbiV3{hx, hy, hz + 0.075}),
			0.095, 0.090, 16, false, true,
		)
	}

	// Hydraulic lift cylinders under the steel snow tank.
	b.mzmbiAddHopperHydraulics(0.42, frameY+0.06, 0.40, 0.74, 0.30, hopPv)

	// Prominently exposed vertical auger pipe with external reinforcement rings.
	b.mzmbiAddAugerChute(0.32, 0.44, 1.82, -0.40, -0.14, true)

	// Elevated vintage operator platform with large 3-spoke steering wheel & saddle-brown seat.
	deckY := 1.16
	b.mzmbiAddDriverStation(-0.30, deckY, -0.92, w*0.80, 0.84, true, steerTurn)

	// Classic vertical chrome rear pipe rail & tall beacon mast.
	railTop := 1.86
	for _, s := range []float64{-1, 1} {
		rx := s * (w * 0.39)
		b.stainless.addCylinder(mzmbiV3{rx, deckY, -1.30}, mzmbiV3{rx, railTop, -1.30}, 0.022, 0.022, 10, true, true)
	}
	b.stainless.addCylinder(mzmbiV3{-w * 0.39, railTop, -1.30}, mzmbiV3{w * 0.39, railTop, -1.30}, 0.022, 0.022, 10, true, true)

	// Vintage round rear work lamp & amber rotating warning beacon.
	b.stainless.addCylinder(mzmbiV3{-0.48, railTop + 0.06, -1.26}, mzmbiV3{-0.48, railTop + 0.06, -1.36}, 0.075, 0.075, 14, true, true)
	b.headlightGlow.addCylinder(mzmbiV3{-0.48, railTop + 0.06, -1.355}, mzmbiV3{-0.48, railTop + 0.06, -1.375}, 0.062, 0.058, 14, false, true)
	b.mzmbiAddWarningBeacon(0.68, railTop, 2.22, -1.30)

	// Rear ice conditioner sled + squeegee towel skirt.
	b.mzmbiAddConditioner(w+0.02, -1.66, frameY, rearZ, ripplePhase)
}
