package meshmo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmnrlDefaultStyle  = "straddle"
	mmnrlDefaultWidth  = 3.2
	mmnrlDefaultDepth  = 15.0
	mmnrlDefaultHeight = 5.6
	mmnrlDefaultTrack  = true
	mmnrlDefaultLit    = true
	mmnrlDefaultSeed   = int64(1)
)

var MeshmonorailCommand = &clikit.Command{
	Name:    "meshmonorail",
	Summary: "Generate procedural monorail train car and elevated guideway GLBs (straddle, retro, suspended)",
	Define:  mmnrlDefine,
}

type mmnrlOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	track  bool
	lit    bool
	seed   int64
}

type mmnrlReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Track     bool       `json:"track"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmnrlResult struct {
	clikit.Result
	mmnrlReport
}

func mmnrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		track   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmnrlDefaultStyle, "monorail `style`: straddle, retro, or suspended")
	fs.Float64Var(&width, "width", mmnrlDefaultWidth, "overall monorail `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mmnrlDefaultDepth, "overall monorail car and guideway `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mmnrlDefaultHeight, "overall monorail and guideway `height` in meters (> 0)")
	fs.BoolVar(&track, "track", mmnrlDefaultTrack, "include elevated concrete or steel guideway beam segment and support piers")
	fs.BoolVar(&lit, "lit", mmnrlDefaultLit, "enable glowing LED nose headlights, tail strip, accent strips, and warm cabin interior glow")
	fs.Int64Var(&seed, "seed", mmnrlDefaultSeed, "deterministic PRNG `seed` for subtle roof pod and guideway detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh monorail takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh monorail needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmnrlValidStyle(styleNorm) {
			return clikit.Usagef("-style must be straddle, retro, or suspended, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mmnrlOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			track:  track,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mmnrlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnrlResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmonorail"},
			mmnrlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, track=%t, lit=%t, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Track, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmnrlValidStyle(s string) bool {
	switch s {
	case "straddle", "retro", "suspended":
		return true
	default:
		return false
	}
}

func mmnrlResolveOptions(opts mmnrlOptions) mmnrlOptions {
	if opts.style == "" {
		opts.style = mmnrlDefaultStyle
	}
	if opts.width <= 0 {
		opts.width = mmnrlDefaultWidth
	}
	if opts.depth <= 0 {
		opts.depth = mmnrlDefaultDepth
	}
	if opts.height <= 0 {
		opts.height = mmnrlDefaultHeight
	}
	return opts
}

type mmnrlPalette struct {
	body      scenemodel.Material
	stripe    scenemodel.Material
	glass     scenemodel.Material
	metal     scenemodel.Material
	dark      scenemodel.Material
	concrete  scenemodel.Material
	headlight scenemodel.Material
	taillight scenemodel.Material
	cabin     scenemodel.Material
}

func mmnrlMaterialsForStyle(style string, lit bool) mmnrlPalette {
	var pal mmnrlPalette

	switch style {
	case "retro":
		pal.body = scenemodel.Material{
			Name:      "monorail_retro_pearl_ivory",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.92, Z: 0.87, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.14,
		}
		pal.stripe = scenemodel.Material{
			Name:      "monorail_retro_crimson_stripe",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.17, Z: 0.16, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.20,
		}
		pal.glass = scenemodel.Material{
			Name:      "monorail_retro_tinted_canopy",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.19, W: 1.0},
			Roughness: 0.08,
			Metallic:  0.16,
		}
		pal.metal = scenemodel.Material{
			Name:      "monorail_retro_chrome_trim",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.94,
		}
		pal.dark = scenemodel.Material{
			Name:      "monorail_retro_bogie_rubber",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.34,
		}
		pal.concrete = scenemodel.Material{
			Name:      "monorail_retro_white_beamway",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.77, Z: 0.74, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.04,
		}
		headEm := math3d.Vec3{X: 0.08, Y: 0.07, Z: 0.05}
		tailEm := math3d.Vec3{X: 0.10, Y: 0.02, Z: 0.02}
		cabinEm := math3d.Vec3{X: 0.04, Y: 0.03, Z: 0.02}
		if lit {
			headEm = math3d.Vec3{X: 2.40, Y: 2.15, Z: 1.55}
			tailEm = math3d.Vec3{X: 2.10, Y: 0.20, Z: 0.14}
			cabinEm = math3d.Vec3{X: 1.35, Y: 0.96, Z: 0.45}
		}
		pal.headlight = scenemodel.Material{
			Name:      "monorail_retro_warm_headlight",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.78, W: 1.0},
			Roughness: 0.12,
			Metallic:  0.08,
			Emissive:  headEm,
		}
		pal.taillight = scenemodel.Material{
			Name:      "monorail_retro_ruby_taillight",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.10, Z: 0.10, W: 1.0},
			Roughness: 0.15,
			Metallic:  0.06,
			Emissive:  tailEm,
		}
		pal.cabin = scenemodel.Material{
			Name:      "monorail_retro_cabin_glow",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.82, Z: 0.52, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.04,
			Emissive:  cabinEm,
		}

	case "suspended":
		pal.body = scenemodel.Material{
			Name:      "monorail_suspended_silver_alloy",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.91, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.32,
		}
		pal.stripe = scenemodel.Material{
			Name:      "monorail_suspended_cobalt_gold_band",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.42, Z: 0.84, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.28,
		}
		pal.glass = scenemodel.Material{
			Name:      "monorail_suspended_panoramic_glass",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.10, Z: 0.16, W: 1.0},
			Roughness: 0.08,
			Metallic:  0.18,
		}
		pal.metal = scenemodel.Material{
			Name:      "monorail_suspended_box_girder_steel",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.50, Z: 0.56, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.84,
		}
		pal.dark = scenemodel.Material{
			Name:      "monorail_suspended_bogie_yoke_dark",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.20, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.58,
		}
		pal.concrete = scenemodel.Material{
			Name:      "monorail_suspended_pier_concrete",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.55, Z: 0.56, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.04,
		}
		headEm := math3d.Vec3{X: 0.05, Y: 0.09, Z: 0.12}
		tailEm := math3d.Vec3{X: 0.10, Y: 0.02, Z: 0.02}
		cabinEm := math3d.Vec3{X: 0.04, Y: 0.04, Z: 0.03}
		if lit {
			headEm = math3d.Vec3{X: 1.85, Y: 2.35, Z: 2.60}
			tailEm = math3d.Vec3{X: 2.25, Y: 0.18, Z: 0.18}
			cabinEm = math3d.Vec3{X: 1.25, Y: 1.02, Z: 0.62}
		}
		pal.headlight = scenemodel.Material{
			Name:      "monorail_suspended_led_blade",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.95, Z: 1.00, W: 1.0},
			Roughness: 0.10,
			Metallic:  0.08,
			Emissive:  headEm,
		}
		pal.taillight = scenemodel.Material{
			Name:      "monorail_suspended_tail_bar",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.12, Z: 0.14, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.06,
			Emissive:  tailEm,
		}
		pal.cabin = scenemodel.Material{
			Name:      "monorail_suspended_cabin_glow",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.86, Z: 0.64, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.04,
			Emissive:  cabinEm,
		}

	default: // straddle
		pal.body = scenemodel.Material{
			Name:      "monorail_aero_pearl_white",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.97, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.20,
		}
		pal.stripe = scenemodel.Material{
			Name:      "monorail_aero_cyan_stripe",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.66, Z: 0.86, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.30,
		}
		pal.glass = scenemodel.Material{
			Name:      "monorail_aero_panoramic_canopy",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.08, Z: 0.13, W: 1.0},
			Roughness: 0.07,
			Metallic:  0.20,
		}
		pal.metal = scenemodel.Material{
			Name:      "monorail_aero_brushed_aluminum",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.80, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.86,
		}
		pal.dark = scenemodel.Material{
			Name:      "monorail_aero_gunmetal_skirt",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0},
			Roughness: 0.50,
			Metallic:  0.48,
		}
		pal.concrete = scenemodel.Material{
			Name:      "monorail_poured_concrete_beam",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.59, Z: 0.58, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.04,
		}
		headEm := math3d.Vec3{X: 0.04, Y: 0.10, Z: 0.14}
		tailEm := math3d.Vec3{X: 0.12, Y: 0.02, Z: 0.02}
		cabinEm := math3d.Vec3{X: 0.04, Y: 0.03, Z: 0.02}
		if lit {
			headEm = math3d.Vec3{X: 0.65, Y: 2.25, Z: 2.65}
			tailEm = math3d.Vec3{X: 2.35, Y: 0.18, Z: 0.16}
			cabinEm = math3d.Vec3{X: 1.30, Y: 0.98, Z: 0.54}
		}
		pal.headlight = scenemodel.Material{
			Name:      "monorail_aero_cyan_led_blade",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.94, Z: 1.00, W: 1.0},
			Roughness: 0.10,
			Metallic:  0.10,
			Emissive:  headEm,
		}
		pal.taillight = scenemodel.Material{
			Name:      "monorail_aero_crimson_tail_strip",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.12, Z: 0.12, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.06,
			Emissive:  tailEm,
		}
		pal.cabin = scenemodel.Material{
			Name:      "monorail_aero_cabin_interior_glow",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.58, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.04,
			Emissive:  cabinEm,
		}
	}

	return pal
}

type mmnrlBuilder struct {
	rng       *rand.Rand
	body      *mmnrlSubmesh
	stripe    *mmnrlSubmesh
	glass     *mmnrlSubmesh
	metal     *mmnrlSubmesh
	dark      *mmnrlSubmesh
	concrete  *mmnrlSubmesh
	headlight *mmnrlSubmesh
	taillight *mmnrlSubmesh
	cabin     *mmnrlSubmesh
}

func mmnrlNewBuilder(seed int64) *mmnrlBuilder {
	return &mmnrlBuilder{
		rng:       rand.New(rand.NewSource(seed)),
		body:      &mmnrlSubmesh{},
		stripe:    &mmnrlSubmesh{},
		glass:     &mmnrlSubmesh{},
		metal:     &mmnrlSubmesh{},
		dark:      &mmnrlSubmesh{},
		concrete:  &mmnrlSubmesh{},
		headlight: &mmnrlSubmesh{},
		taillight: &mmnrlSubmesh{},
		cabin:     &mmnrlSubmesh{},
	}
}

func (b *mmnrlBuilder) jitter(amp float64) float64 {
	return (b.rng.Float64()*2 - 1) * amp
}

func mmnrlBuildScene(opts mmnrlOptions) (*scenemodel.Built, mmnrlReport, error) {
	cfg := mmnrlResolveOptions(opts)
	b := mmnrlNewBuilder(cfg.seed)

	switch cfg.style {
	case "straddle":
		b.buildStraddleMonorail(cfg)
	case "retro":
		b.buildRetroMonorail(cfg)
	case "suspended":
		b.buildSuspendedMonorail(cfg)
	default:
		return nil, mmnrlReport{}, fmt.Errorf("gen mesh monorail: unsupported style %q", cfg.style)
	}

	pal := mmnrlMaterialsForStyle(cfg.style, cfg.lit)
	type mmnrlGroup struct {
		mesh *mmnrlSubmesh
		mat  scenemodel.Material
	}
	groups := []mmnrlGroup{
		{b.body, pal.body},
		{b.stripe, pal.stripe},
		{b.glass, pal.glass},
		{b.metal, pal.metal},
		{b.dark, pal.dark},
		{b.concrete, pal.concrete},
		{b.headlight, pal.headlight},
		{b.taillight, pal.taillight},
		{b.cabin, pal.cabin},
	}

	// Scale canonical geometry to requested width, height, and depth while preserving unit normals.
	sx := cfg.width / mmnrlDefaultWidth
	sy := cfg.height / mmnrlDefaultHeight
	sz := cfg.depth / mmnrlDefaultDepth
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			g.mesh.positions[i].X = float32(float64(g.mesh.positions[i].X) * sx)
			g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) * sy)
			g.mesh.positions[i].Z = float32(float64(g.mesh.positions[i].Z) * sz)
			if y := float64(g.mesh.positions[i].Y); y < minY {
				minY = y
			}
			n := g.mesh.normals[i]
			nx := float64(n.X) * invSX
			ny := float64(n.Y) * invSY
			nz := float64(n.Z) * invSZ
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if nLen > 1e-12 {
				g.mesh.normals[i] = math3d.Vec3{
					X: float32(nx / nLen),
					Y: float32(ny / nLen),
					Z: float32(nz / nLen),
				}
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
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("monorail")
	if err := root.AddChild(node); err != nil {
		return nil, mmnrlReport{}, fmt.Errorf("gen mesh monorail: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"monorail": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "monorail",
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

	rep := mmnrlReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Track:     cfg.track,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmnrlCleanVec3(bMin),
		BoundsMax: mmnrlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmnrlWriteGLB(outPath string, opts mmnrlOptions) (mmnrlReport, error) {
	built, rep, err := mmnrlBuildScene(opts)
	if err != nil {
		return mmnrlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmnrlReport{}, fmt.Errorf("gen mesh monorail: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmnrlReport{}, fmt.Errorf("gen mesh monorail: create output directory: %w", err)
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mmnrlReport{}, fmt.Errorf("gen mesh monorail: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmnrlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Style 1: Futuristic Straddle-Beam Monorail Lead Car ("straddle")
// ============================================================================

func (b *mmnrlBuilder) buildStraddleMonorail(cfg mmnrlOptions) {
	// Canonical coordinate system:
	// Ground at Y = 0. Guideway beam top at Y = 2.45.
	// Train car straddles the beam: bogie skirts drop to Y = 1.45,
	// main fuselage spans Y = 2.10 .. 5.20, roof HVAC pods up to Y = 5.60.
	// Length: guideway Z in [-7.5, +7.5]; train car Z in [-6.5, +6.8].
	const (
		beamTopY   = 2.45
		beamBotY   = 1.15
		beamHalfW  = 0.44
		trackHalfL = 7.50
		carRearZ   = -6.40
		noseStartZ = 2.60
		carFrontZ  = 6.75
		carHalfW   = 1.48
		floorY     = 2.12
		roofY      = 5.18
	)

	hvacShift := b.jitter(0.18)
	antennaH := 0.24 + math.Abs(b.jitter(0.08))

	// 1. Elevated Concrete Straddle Guideway Beam & Support Piers.
	if cfg.track {
		b.addStraddleGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL, true)
	}

	// 2. Sculpted Aerodynamic Fuselage (lofted cross-sections from rear to wedge nose).
	b.addStraddleFuselage(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 3. Inverted-U Straddle Bogie Skirts & Rubber Guide Wheels.
	b.addStraddleBogies(carRearZ+0.35, noseStartZ+0.6, carHalfW, beamHalfW, beamBotY+0.22, floorY+0.12)

	// 4. Bold Cyan Aerodynamic Racing Stripe along both flanks and curving down the nose.
	b.addStraddleLiveryStripes(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 5. Recessed Wrap-Around Panoramic Windshield & Continuous Side Window Ribbons.
	b.addStraddleWindowsAndDoors(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 6. Brushed Aluminum Roof HVAC Fairings, Longitudinal Rails & Antenna.
	b.addStraddleRoofEquipment(carRearZ, noseStartZ, roofY, hvacShift, antennaH)

	// 7. Rear Gangway Bellows, Bulkhead, Coupler & Crimson Tail Light Bar.
	b.addStraddleRearEnd(carRearZ, carHalfW, floorY, roofY)

	// 8. Glowing Cyan/White Nose LED Light-Blades & Skirt Accent Strips.
	b.addStraddleNoseLights(noseStartZ, carFrontZ, carHalfW, floorY, roofY)
}

func (b *mmnrlBuilder) addStraddleGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL float64, withLED bool) {
	beamH := beamTopY - beamBotY
	beamMidY := 0.5 * (beamBotY + beamTopY)

	// Main poured concrete beam with chamfered top shoulders.
	b.concrete.addBox(mmnrlVec3{0, beamMidY - 0.06, 0}, mmnrlVec3{beamHalfW, beamH*0.5 - 0.06, trackHalfL})
	// Chamfered top crown slab.
	b.concrete.addTrapezoidPrismZ(-trackHalfL, trackHalfL, beamTopY-0.16, beamTopY, beamHalfW, beamHalfW-0.08)

	// Steel running track plate on top of concrete beam.
	b.metal.addBox(mmnrlVec3{0, beamTopY + 0.02, 0}, mmnrlVec3{beamHalfW - 0.14, 0.02, trackHalfL})

	// Side guide-rail wear plates & power busbars along both sides of beam.
	for _, side := range []float64{-1, 1} {
		// Upper guide wheel contact strip.
		b.metal.addBox(mmnrlVec3{side * (beamHalfW + 0.015), beamTopY - 0.34, 0}, mmnrlVec3{0.015, 0.11, trackHalfL})
		// Lower stabilizer & insulated power collector rail.
		b.dark.addBox(mmnrlVec3{side * (beamHalfW + 0.03), beamBotY + 0.28, 0}, mmnrlVec3{0.03, 0.07, trackHalfL})
		b.metal.addBox(mmnrlVec3{side * (beamHalfW + 0.055), beamBotY + 0.28, 0}, mmnrlVec3{0.012, 0.035, trackHalfL})
		// Guideway edge strip light along upper chamfer.
		if withLED {
			b.headlight.addBox(mmnrlVec3{side * (beamHalfW - 0.02), beamTopY - 0.08, 0}, mmnrlVec3{0.02, 0.025, trackHalfL - 0.12})
		}
	}

	// Expansion joint seam collars along the beam.
	for _, zPos := range []float64{-4.6, 0.0, 4.6} {
		b.dark.addBox(mmnrlVec3{0, beamMidY, zPos}, mmnrlVec3{beamHalfW + 0.025, beamH * 0.48, 0.04})
	}

	// Two chamfered concrete T-piers grounded at Y = 0.
	pierOffsets := []float64{-4.6 + b.jitter(0.12), 4.6 + b.jitter(0.12)}
	for _, pz := range pierOffsets {
		// Grounded foundation plinth resting on Y = 0.
		b.concrete.addBox(mmnrlVec3{0, 0.14, pz}, mmnrlVec3{0.92, 0.14, 0.78})
		b.concrete.addTrapezoidPrismY(mmnrlVec3{0, 0.28, pz}, 0.20, 0.86, 0.72, 0.62, 0.52)
		// Tapered fluted pier column shaft.
		b.concrete.addTrapezoidPrismY(mmnrlVec3{0, 0.48, pz}, beamBotY-0.58, 0.56, 0.46, 0.48, 0.40)
		// Flared hammerhead cap cradling the underside of the beam.
		b.concrete.addTrapezoidPrismY(mmnrlVec3{0, beamBotY - 0.10, pz}, 0.18, 0.50, 0.42, 0.74, 0.56)
		// Elastomeric bearing pad between pier cap and beam.
		b.dark.addBox(mmnrlVec3{0, beamBotY + 0.02, pz}, mmnrlVec3{0.58, 0.04, 0.44})
		// Base anchor bolts & access hatch plate.
		b.metal.addBox(mmnrlVec3{0, 0.56, pz + 0.47}, mmnrlVec3{0.18, 0.22, 0.02})
		b.metal.addBox(mmnrlVec3{0, 0.56, pz - 0.47}, mmnrlVec3{0.18, 0.22, 0.02})
	}
}

func (b *mmnrlBuilder) addStraddleFuselage(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	// Cross-section stations along Z from rear to sculpted wedge nose.
	type station struct {
		z         float64
		wScale    float64
		botY      float64
		beltY     float64
		shoulderY float64
		topY      float64
		roofWFrac float64
	}

	midBeltY := floorY + 0.92
	midShldY := roofY - 0.42
	noseLen := frontZ - noseStartZ

	stations := []station{
		{z: rearZ, wScale: 1.0, botY: floorY, beltY: midBeltY, shoulderY: midShldY, topY: roofY, roofWFrac: 0.76},
		{z: -2.0, wScale: 1.0, botY: floorY, beltY: midBeltY, shoulderY: midShldY, topY: roofY, roofWFrac: 0.76},
		{z: noseStartZ, wScale: 1.0, botY: floorY, beltY: midBeltY, shoulderY: midShldY, topY: roofY, roofWFrac: 0.76},
	}

	// Smooth aerodynamic wedge nose stations.
	const noseSteps = 10
	for i := 1; i <= noseSteps; i++ {
		t := float64(i) / float64(noseSteps)
		z := noseStartZ + t*noseLen
		// Width tapers smoothly with a sleek bullet curve.
		wScale := math.Pow(1.0-t*0.78, 0.58)
		if i == noseSteps {
			wScale = 0.22
		}
		// Roof slopes steeply forward (aerodynamic wedge rake).
		topDrop := math.Pow(t, 1.38) * (roofY - (floorY + 0.62))
		topY := roofY - topDrop
		// Chin rises gently into an aerodynamic splitter lip.
		botLift := math.Pow(t, 1.65) * 0.42
		botY := floorY + botLift
		h := topY - botY
		beltY := botY + h*0.36
		shldY := botY + h*0.78
		roofWF := 0.76 - 0.22*t
		stations = append(stations, station{
			z: z, wScale: wScale, botY: botY, beltY: beltY, shoulderY: shldY, topY: topY, roofWFrac: roofWF,
		})
	}

	rings := make([][]mmnrlVec3, len(stations))
	for i, st := range stations {
		w := halfW * st.wScale
		wBot := w * 0.86
		wShld := w * 0.93
		wRoof := w * st.roofWFrac
		// 12-point CCW ring viewed from +Z: bottom-right -> right-belt -> right-shoulder -> roof -> left-shoulder -> left-belt -> bottom-left.
		rings[i] = []mmnrlVec3{
			{x: wBot * 0.58, y: st.botY, z: st.z},
			{x: wBot, y: st.botY + 0.14*(st.beltY-st.botY), z: st.z},
			{x: w, y: st.beltY, z: st.z},
			{x: wShld, y: st.shoulderY, z: st.z},
			{x: wRoof, y: st.topY - 0.08*(st.topY-st.shoulderY), z: st.z},
			{x: wRoof * 0.42, y: st.topY, z: st.z},
			{x: -wRoof * 0.42, y: st.topY, z: st.z},
			{x: -wRoof, y: st.topY - 0.08*(st.topY-st.shoulderY), z: st.z},
			{x: -wShld, y: st.shoulderY, z: st.z},
			{x: -w, y: st.beltY, z: st.z},
			{x: -wBot, y: st.botY + 0.14*(st.beltY-st.botY), z: st.z},
			{x: -wBot * 0.58, y: st.botY, z: st.z},
		}
	}
	b.body.addLoft(rings, true, true)

	// Sculpted dark aerodynamic chin splitter beneath the nose tip.
	b.dark.addTrapezoidPrismZ(noseStartZ+noseLen*0.35, frontZ+0.08, floorY+0.02, floorY+0.26, halfW*0.62, halfW*0.24)
}

func (b *mmnrlBuilder) addStraddleBogies(zStart, zEnd, carHalfW, beamHalfW, skirtBotY, skirtTopY float64) {
	skirtH := skirtTopY - skirtBotY
	skirtMidY := 0.5 * (skirtBotY + skirtTopY)
	skirtThick := 0.18
	skirtCenterX := beamHalfW + 0.48

	// Left and right dark gunmetal bogie skirts straddling the concrete beam.
	for _, side := range []float64{-1, 1} {
		// Full-length aerodynamic lower skirt fairing.
		b.dark.addBox(mmnrlVec3{side * skirtCenterX, skirtMidY, 0.5 * (zStart + zEnd)}, mmnrlVec3{skirtThick, skirtH * 0.5, 0.5 * (zEnd - zStart)})
		// Outer bevel fairing blending skirt into fuselage bottom.
		b.body.addBox(mmnrlVec3{side * (carHalfW - 0.24), skirtTopY - 0.14, 0.5 * (zStart + zEnd)}, mmnrlVec3{0.20, 0.16, 0.5*(zEnd-zStart) - 0.15})

		// Recessed bogie wheel wells & rubber-tired horizontal guide wheels at front and rear bogies.
		for _, bogieZ := range []float64{-3.8, 1.8} {
			// Bogie frame bolster.
			b.dark.addBox(mmnrlVec3{side * (beamHalfW + 0.24), skirtMidY + 0.08, bogieZ}, mmnrlVec3{0.18, 0.24, 1.15})
			// Two horizontal rubber guide wheels pressing against the beam side.
			for _, dz := range []float64{-0.65, 0.65} {
				wz := bogieZ + dz
				p0 := mmnrlVec3{side * (beamHalfW + 0.14), skirtMidY - 0.12, wz}
				p1 := mmnrlVec3{side * (beamHalfW + 0.14), skirtMidY + 0.08, wz}
				b.dark.addCylinder(p0, p1, 0.24, 0.24, 14, true, true)
				b.metal.addCylinder(p0.add(mmnrlVec3{0, -0.02, 0}), p1.add(mmnrlVec3{0, 0.02, 0}), 0.11, 0.11, 12, true, true)
			}
			// Vertical load-bearing tire visible inside the bogie recess.
			wCenter := mmnrlVec3{0, skirtTopY + 0.18, bogieZ}
			b.dark.addCylinder(wCenter.add(mmnrlVec3{-0.22, 0, 0}), wCenter.add(mmnrlVec3{0.22, 0, 0}), 0.38, 0.38, 16, true, true)
			b.metal.addCylinder(wCenter.add(mmnrlVec3{-0.24, 0, 0}), wCenter.add(mmnrlVec3{0.24, 0, 0}), 0.18, 0.18, 12, true, true)
		}
	}
}

func (b *mmnrlBuilder) addStraddleLiveryStripes(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	stripeY := floorY + 0.78
	stripeH := 0.20
	mainLen := noseStartZ - rearZ
	mainMidZ := 0.5 * (rearZ + noseStartZ)

	for _, side := range []float64{-1, 1} {
		// Main cabin flank cyan racing stripe.
		b.stripe.addBox(mmnrlVec3{side * (halfW + 0.014), stripeY, mainMidZ}, mmnrlVec3{0.018, stripeH * 0.5, mainLen * 0.5})
		// Thin upper accent pinstripe near roofline.
		b.stripe.addBox(mmnrlVec3{side * (halfW*0.92 + 0.012), roofY - 0.28, mainMidZ}, mmnrlVec3{0.014, 0.04, mainLen * 0.49})

		// Swept nose stripe segments hugging the tapering wedge cheeks.
		const segs = 6
		noseLen := frontZ - noseStartZ
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			tm := 0.5 * (t0 + t1)
			z0 := noseStartZ + t0*noseLen
			z1 := noseStartZ + t1*noseLen
			w0 := halfW * math.Pow(1.0-t0*0.78, 0.58)
			w1 := halfW * math.Pow(1.0-t1*0.78, 0.58)
			y0 := stripeY - t0*0.32
			y1 := stripeY - t1*0.32
			p0 := mmnrlVec3{side * (w0 + 0.015), y0, z0}
			p1 := mmnrlVec3{side * (w1 + 0.015), y1, z1}
			fwd := p1.sub(p0).norm()
			up := mmnrlVec3{0, 1, 0}
			right := fwd.cross(up).norm()
			up = right.cross(fwd).norm()
			segL := p1.sub(p0).len() * 0.52
			sh := stripeH * (0.5 - 0.16*tm)
			b.stripe.addOrientedBox(p0.add(p1).scale(0.5), right, up, fwd, mmnrlVec3{0.018, sh, segL})
		}
	}
}

func (b *mmnrlBuilder) addStraddleWindowsAndDoors(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	winBotY := floorY + 1.15
	winTopY := roofY - 0.56
	winMidY := 0.5 * (winBotY + winTopY)
	winH := winTopY - winBotY
	cabLen := noseStartZ - rearZ - 0.55
	cabMidZ := 0.5 * (rearZ + 0.35 + noseStartZ - 0.20)

	// Continuous side window ribbon, warm backlit interior glow strips, mullions & sliding doors.
	for _, side := range []float64{-1, 1} {
		// Dark recessed window surround band.
		b.dark.addBox(mmnrlVec3{side * (halfW - 0.02), winMidY, cabMidZ}, mmnrlVec3{0.04, winH*0.5 + 0.06, cabLen * 0.5})
		// Glossy dark panoramic side glass.
		b.glass.addBox(mmnrlVec3{side * (halfW + 0.008), winMidY, cabMidZ}, mmnrlVec3{0.016, winH * 0.48, cabLen*0.5 - 0.05})
		// Warm backlit interior cabin light strips visible along upper & lower window edges.
		b.cabin.addBox(mmnrlVec3{side * (halfW + 0.018), winTopY - 0.09, cabMidZ}, mmnrlVec3{0.008, 0.045, cabLen*0.5 - 0.18})
		b.cabin.addBox(mmnrlVec3{side * (halfW + 0.018), winBotY + 0.11, cabMidZ}, mmnrlVec3{0.008, 0.035, cabLen*0.5 - 0.18})

		// Vertical dark window mullions dividing passenger bays.
		for _, mz := range []float64{-5.4, -3.6, -0.4, 1.4} {
			b.dark.addBox(mmnrlVec3{side * (halfW + 0.022), winMidY, mz}, mmnrlVec3{0.014, winH * 0.5, 0.055})
		}

		// Two pairs of flush sliding passenger doors with brushed aluminum frames.
		for _, dz := range []float64{-4.5, -1.3} {
			doorH := winTopY - (floorY + 0.26)
			doorMidY := 0.5 * (winTopY + floorY + 0.26)
			// Outer brushed metal door frame.
			b.metal.addBox(mmnrlVec3{side * (halfW + 0.014), doorMidY, dz}, mmnrlVec3{0.016, doorH * 0.5, 0.68})
			// Door body inlay.
			b.body.addBox(mmnrlVec3{side * (halfW + 0.020), floorY + 0.68, dz}, mmnrlVec3{0.012, 0.36, 0.62})
			// Door window pane.
			b.glass.addBox(mmnrlVec3{side * (halfW + 0.022), winMidY, dz}, mmnrlVec3{0.014, winH * 0.44, 0.58})
			// Center rubber door seam gasket.
			b.dark.addBox(mmnrlVec3{side * (halfW + 0.030), doorMidY, dz}, mmnrlVec3{0.010, doorH * 0.49, 0.024})
		}
	}

	// Wrap-around aerodynamic panoramic cockpit windshield following the wedge nose slope.
	noseLen := frontZ - noseStartZ
	wTopZ := noseStartZ + noseLen*0.04
	wBotZ := noseStartZ + noseLen*0.56
	wTopY := roofY - 0.16
	wBotY := floorY + 1.24
	wTopW := halfW * 0.80
	wBotW := halfW * 0.68

	// Build sloped wrap-around windshield visor as an angled panel + curved side cheek windows.
	center := mmnrlVec3{0, 0.5 * (wTopY + wBotY), 0.5 * (wTopZ + wBotZ)}
	slopeDir := mmnrlVec3{0, wTopY - wBotY, wTopZ - wBotZ}.norm()
	right := mmnrlVec3{1, 0, 0}
	outNorm := slopeDir.cross(right).norm()
	if outNorm.z < 0 {
		outNorm = outNorm.scale(-1)
	}
	paneLen := math.Hypot(wTopY-wBotY, wTopZ-wBotZ)
	// Dark frame recess behind glass.
	b.dark.addOrientedBox(center.add(outNorm.scale(0.02)), right, slopeDir, outNorm, mmnrlVec3{wTopW + 0.06, paneLen*0.5 + 0.06, 0.04})
	// Glossy tinted panoramic windshield glass.
	b.glass.addOrientedBox(center.add(outNorm.scale(0.06)), right, slopeDir, outNorm, mmnrlVec3{wBotW + 0.08, paneLen * 0.47, 0.03})
	// Subtle warm cockpit dashboard glow strip behind the lower windshield edge.
	b.cabin.addOrientedBox(center.add(slopeDir.scale(-paneLen*0.30)).add(outNorm.scale(0.082)), right, slopeDir, outNorm, mmnrlVec3{wBotW * 0.72, 0.06, 0.015})

	// Twin dark windshield wiper arms.
	for _, wx := range []float64{-0.28, 0.28} {
		b.dark.addOrientedBox(
			center.add(mmnrlVec3{wx, 0, 0}).add(slopeDir.scale(-paneLen*0.26)).add(outNorm.scale(0.10)),
			right, slopeDir, outNorm, mmnrlVec3{0.022, 0.34, 0.018},
		)
	}
}

func (b *mmnrlBuilder) addStraddleRoofEquipment(rearZ, noseStartZ, roofY, hvacShift, antennaH float64) {
	// Brushed aluminum aerodynamic HVAC fairing pods along the roof centerline.
	podCenters := []float64{-4.2 + hvacShift*0.5, -0.6 + hvacShift}
	for _, pz := range podCenters {
		b.metal.addTrapezoidPrismY(mmnrlVec3{0, roofY - 0.04, pz}, 0.34, 0.92, 1.42, 0.72, 1.14)
		// Dark louvered condenser grilles on top of each HVAC pod.
		for _, gx := range []float64{-0.32, 0.32} {
			b.dark.addBox(mmnrlVec3{gx, roofY + 0.31, pz}, mmnrlVec3{0.22, 0.02, 0.84})
		}
	}

	// Longitudinal brushed aluminum roof fairing rails.
	railLen := (noseStartZ - 0.3) - (rearZ + 0.3)
	railMidZ := 0.5 * ((noseStartZ - 0.3) + (rearZ + 0.3))
	for _, side := range []float64{-1, 1} {
		b.metal.addBox(mmnrlVec3{side * 0.88, roofY + 0.06, railMidZ}, mmnrlVec3{0.05, 0.08, railLen * 0.5})
	}

	// Low-profile aerodynamic shark-fin comms antenna near cab roof.
	b.dark.addTrapezoidPrismY(mmnrlVec3{0, roofY - 0.02, noseStartZ - 0.65}, antennaH, 0.05, 0.30, 0.02, 0.14)
}

func (b *mmnrlBuilder) addStraddleRearEnd(rearZ, halfW, floorY, roofY float64) {
	midY := 0.5 * (floorY + roofY)
	// Rear inter-car gangway vestibule bellows (corrugated dark accordion ribs).
	for i := 0; i < 4; i++ {
		rz := rearZ - 0.06 - float64(i)*0.085
		b.dark.addBox(mmnrlVec3{0, midY - 0.10, rz}, mmnrlVec3{0.72, 1.10, 0.032})
	}
	// Rear gangway doorway recessed frame.
	b.metal.addBox(mmnrlVec3{0, midY - 0.10, rearZ - 0.39}, mmnrlVec3{0.64, 1.02, 0.025})
	// Automatic Scharfenberg-style rear coupler housing.
	b.dark.addBox(mmnrlVec3{0, floorY + 0.22, rearZ - 0.26}, mmnrlVec3{0.24, 0.16, 0.28})
	b.metal.addCylinder(mmnrlVec3{0, floorY + 0.22, rearZ - 0.52}, mmnrlVec3{0, floorY + 0.22, rearZ - 0.66}, 0.10, 0.13, 12, true, true)

	// Full-width crimson LED tail strip & upper brake beacons.
	b.taillight.addBox(mmnrlVec3{0, roofY - 0.38, rearZ - 0.03}, mmnrlVec3{halfW * 0.78, 0.065, 0.03})
	for _, side := range []float64{-1, 1} {
		b.taillight.addBox(mmnrlVec3{side * (halfW * 0.72), floorY + 0.92, rearZ - 0.03}, mmnrlVec3{0.18, 0.075, 0.03})
	}
}

func (b *mmnrlBuilder) addStraddleNoseLights(noseStartZ, frontZ, halfW, floorY, roofY float64) {
	noseLen := frontZ - noseStartZ
	// Twin angular cyan-white LED light-blades swept along the lower nose cheeks.
	for _, side := range []float64{-1, 1} {
		p0 := mmnrlVec3{side * (halfW * 0.64), floorY + 0.94, noseStartZ + noseLen*0.56}
		p1 := mmnrlVec3{side * (halfW * 0.26), floorY + 0.62, frontZ - 0.08}
		fwd := p1.sub(p0).norm()
		up := mmnrlVec3{0, 1, 0}
		right := fwd.cross(up).norm()
		up = right.cross(fwd).norm()
		segL := p1.sub(p0).len() * 0.50
		b.headlight.addOrientedBox(p0.add(p1).scale(0.5), right, up, fwd, mmnrlVec3{0.045, 0.055, segL})
	}
	// Center horizontal nose LED accent bar.
	b.headlight.addBox(mmnrlVec3{0, floorY + 0.56, frontZ + 0.01}, mmnrlVec3{halfW * 0.22, 0.04, 0.03})
	// Upper brow destination marker strip.
	b.headlight.addBox(mmnrlVec3{0, roofY - 0.24, noseStartZ + noseLen*0.02}, mmnrlVec3{0.46, 0.045, 0.03})
}

// ============================================================================
// Style 2: Retro 1960s Space-Age Streamliner Monorail ("retro")
// ============================================================================

func (b *mmnrlBuilder) buildRetroMonorail(cfg mmnrlOptions) {
	const (
		beamTopY   = 2.38
		beamBotY   = 1.18
		beamHalfW  = 0.40
		trackHalfL = 7.50
		carRearZ   = -6.30
		noseStartZ = 2.80
		carFrontZ  = 6.75
		carHalfW   = 1.44
		floorY     = 2.04
		roofY      = 4.72
	)

	podShift := b.jitter(0.16)

	// 1. Mid-Century White Concrete Beamway & Sculptural Tapered Pylons.
	if cfg.track {
		b.addRetroGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL)
	}

	// 2. Smooth Rounded Streamliner Bullet Fuselage.
	b.addRetroBulletFuselage(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 3. Rounded Bogie Skirts & Vintage Guide Rollers with Chrome Hubcaps.
	b.addRetroBogieSkirts(carRearZ+0.4, noseStartZ+0.4, carHalfW, beamHalfW, beamBotY+0.26, floorY+0.14)

	// 4. Gleaming Chrome Beltline Rub-Rails, Crimson Racing Stripe & Dorsal Tailfin.
	b.addRetroChromeAndStripe(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 5. Iconic Raised Dorsal Bubble Cockpit Dome & Swept Side Windows.
	b.addRetroBubbleCockpitAndWindows(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY)

	// 6. Aerodynamic Teardrop Roof Blisters & Vintage Headlights/Taillights.
	b.addRetroRoofAndLights(carRearZ, noseStartZ, carFrontZ, carHalfW, floorY, roofY, podShift)
}

func (b *mmnrlBuilder) addRetroGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL float64) {
	beamH := beamTopY - beamBotY
	beamMidY := 0.5 * (beamBotY + beamTopY)

	// Classic mid-century white concrete beam with coved underside.
	b.concrete.addBox(mmnrlVec3{0, beamMidY + 0.08, 0}, mmnrlVec3{beamHalfW, beamH*0.5 - 0.08, trackHalfL})
	b.concrete.addTrapezoidPrismZ(-trackHalfL, trackHalfL, beamBotY, beamBotY+0.24, beamHalfW-0.10, beamHalfW)
	// Polished aluminum running plate along beam crown.
	b.metal.addBox(mmnrlVec3{0, beamTopY + 0.02, 0}, mmnrlVec3{beamHalfW - 0.12, 0.02, trackHalfL})
	// Side aluminum guide busbars.
	for _, side := range []float64{-1, 1} {
		b.metal.addBox(mmnrlVec3{side * (beamHalfW + 0.015), beamMidY + 0.14, 0}, mmnrlVec3{0.015, 0.07, trackHalfL})
		b.dark.addBox(mmnrlVec3{side * (beamHalfW + 0.025), beamBotY + 0.24, 0}, mmnrlVec3{0.025, 0.05, trackHalfL})
	}

	// Sculptural mid-century tapered concrete pylons grounded at Y = 0.
	for _, pz := range []float64{-4.5 + b.jitter(0.10), 4.5 + b.jitter(0.10)} {
		// Circular-chamfered pedestal footing at Y = 0.
		b.concrete.addCylinder(mmnrlVec3{0, 0, pz}, mmnrlVec3{0, 0.22, pz}, 0.86, 0.78, 16, true, true)
		// Sculpted tapered pylon column.
		b.concrete.addTrapezoidPrismY(mmnrlVec3{0, 0.22, pz}, beamBotY-0.36, 0.44, 0.62, 0.34, 0.44)
		// Y-flared mid-century saddle cradling the beamway.
		b.concrete.addTrapezoidPrismY(mmnrlVec3{0, beamBotY - 0.14, pz}, 0.22, 0.36, 0.46, 0.68, 0.56)
		// Chrome decorative base ring collar.
		b.metal.addRing(mmnrlVec3{0, 0.25, pz}, mmnrlVec3{0, 1, 0}, 0.66, 0.80, 0.06, 16)
	}
}

func (b *mmnrlBuilder) addRetroBulletFuselage(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	midY := 0.5 * (floorY + roofY)
	halfH := 0.5 * (roofY - floorY)
	noseLen := frontZ - noseStartZ

	// Smooth 16-segment rounded oval cross-section lofted into a parabolic bullet nose.
	const ringPts = 16
	zSamples := []float64{rearZ, -2.0, noseStartZ}
	const noseSteps = 10
	for i := 1; i <= noseSteps; i++ {
		t := float64(i) / float64(noseSteps)
		zSamples = append(zSamples, noseStartZ+t*noseLen)
	}

	rings := make([][]mmnrlVec3, len(zSamples))
	for i, z := range zSamples {
		wScale := 1.0
		hScale := 1.0
		yCenter := midY
		if z > noseStartZ {
			t := (z - noseStartZ) / noseLen
			// Parabolic bullet nose profile.
			profile := math.Sqrt(math.Max(0.03, 1.0-t*t*0.95))
			wScale = profile
			hScale = 0.22 + 0.78*profile
			yCenter = midY - 0.36*math.Pow(t, 1.45)
		}
		ring := make([]mmnrlVec3, ringPts)
		for j := 0; j < ringPts; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(ringPts)
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Superellipse exponent for classic rounded streamliner shoulders & flatter bottom.
			sx := mmnrlSignedPow(ca, 0.78) * halfW * wScale
			sy := mmnrlSignedPow(sa, 0.82) * halfH * hScale
			ring[j] = mmnrlVec3{x: sx, y: yCenter + sy, z: z}
		}
		rings[i] = ring
	}
	b.body.addLoft(rings, true, true)
}

func (b *mmnrlBuilder) addRetroBogieSkirts(zStart, zEnd, carHalfW, beamHalfW, skirtBotY, skirtTopY float64) {
	skirtH := skirtTopY - skirtBotY
	skirtMidY := 0.5 * (skirtBotY + skirtTopY)
	for _, side := range []float64{-1, 1} {
		// Smooth ivory lower wheel fairing straddling the white beam.
		b.body.addBox(mmnrlVec3{side * (beamHalfW + 0.52), skirtMidY + 0.04, 0.5 * (zStart + zEnd)}, mmnrlVec3{0.18, skirtH * 0.46, 0.5 * (zEnd - zStart)})
		b.dark.addBox(mmnrlVec3{side * (beamHalfW + 0.36), skirtMidY - 0.04, 0.5 * (zStart + zEnd)}, mmnrlVec3{0.12, skirtH * 0.42, 0.5*(zEnd-zStart) - 0.2})

		for _, bz := range []float64{-3.6, 1.7} {
			for _, dz := range []float64{-0.55, 0.55} {
				p0 := mmnrlVec3{side * (beamHalfW + 0.14), skirtMidY - 0.10, bz + dz}
				p1 := mmnrlVec3{side * (beamHalfW + 0.14), skirtMidY + 0.08, bz + dz}
				b.dark.addCylinder(p0, p1, 0.22, 0.22, 14, true, true)
				b.metal.addCylinder(p0.add(mmnrlVec3{0, -0.02, 0}), p1.add(mmnrlVec3{0, 0.02, 0}), 0.11, 0.11, 12, true, true)
			}
		}
	}
	// Vintage front under-nose cowcatcher bumper in chrome.
	b.metal.addBox(mmnrlVec3{0, skirtTopY + 0.04, zEnd + 1.8}, mmnrlVec3{carHalfW * 0.42, 0.08, 0.22})
}

func (b *mmnrlBuilder) addRetroChromeAndStripe(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	midY := 0.5 * (floorY + roofY)
	beltY := midY - 0.18
	mainLen := noseStartZ - rearZ
	mainMidZ := 0.5 * (rearZ + noseStartZ)

	for _, side := range []float64{-1, 1} {
		// Crimson mid-century racing band.
		b.stripe.addBox(mmnrlVec3{side * (halfW + 0.012), beltY - 0.16, mainMidZ}, mmnrlVec3{0.016, 0.14, mainLen * 0.5})
		// Gleaming upper & lower chrome beltline rub-rails.
		b.metal.addBox(mmnrlVec3{side * (halfW + 0.024), beltY + 0.02, mainMidZ}, mmnrlVec3{0.020, 0.04, mainLen * 0.5})
		b.metal.addBox(mmnrlVec3{side * (halfW + 0.022), beltY - 0.34, mainMidZ}, mmnrlVec3{0.018, 0.032, mainLen * 0.5})

		// Swept chrome nose whisker trim & crimson stripe converging on the bullet tip.
		const segs = 6
		noseLen := frontZ - noseStartZ
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			z0 := noseStartZ + t0*noseLen
			z1 := noseStartZ + t1*noseLen
			w0 := halfW * math.Sqrt(math.Max(0.05, 1.0-t0*t0*0.92))
			w1 := halfW * math.Sqrt(math.Max(0.05, 1.0-t1*t1*0.92))
			y0 := beltY - 0.28*math.Pow(t0, 1.3)
			y1 := beltY - 0.28*math.Pow(t1, 1.3)
			p0 := mmnrlVec3{side * (w0 + 0.02), y0, z0}
			p1 := mmnrlVec3{side * (w1 + 0.02), y1, z1}
			fwd := p1.sub(p0).norm()
			up := mmnrlVec3{0, 1, 0}
			right := fwd.cross(up).norm()
			up = right.cross(fwd).norm()
			segL := p1.sub(p0).len() * 0.52
			b.metal.addOrientedBox(p0.add(p1).scale(0.5), right, up, fwd, mmnrlVec3{0.022, 0.038, segL})
			b.stripe.addOrientedBox(p0.add(p1).scale(0.5).add(mmnrlVec3{0, -0.14, 0}), right, up, fwd, mmnrlVec3{0.018, 0.11, segL})
		}
	}

	// Space-age dorsal chrome tailfin crest running along the spine.
	b.stripe.addTrapezoidPrismY(mmnrlVec3{0, roofY - 0.06, -1.6}, 0.42, 0.08, 4.20, 0.03, 3.30)
	b.metal.addBox(mmnrlVec3{0, roofY + 0.36, -1.6}, mmnrlVec3{0.035, 0.035, 3.25})
}

func (b *mmnrlBuilder) addRetroBubbleCockpitAndWindows(rearZ, noseStartZ, frontZ, halfW, floorY, roofY float64) {
	midY := 0.5 * (floorY + roofY)
	winMidY := midY + 0.36
	winH := 0.84

	// Iconic raised dorsal bubble cockpit dome perched atop the forward roof!
	domeCenter := mmnrlVec3{0, roofY - 0.04, noseStartZ + 0.55}
	// Painted dome base collar.
	b.body.addCylinder(domeCenter.add(mmnrlVec3{0, -0.10, 0}), domeCenter.add(mmnrlVec3{0, 0.18, 0}), 0.88, 0.82, 18, true, true)
	// Chrome bezel ring around bubble base.
	b.metal.addRing(domeCenter.add(mmnrlVec3{0, 0.18, 0}), mmnrlVec3{0, 1, 0}, 0.78, 0.86, 0.06, 18)
	// Tinted panoramic bubble glass canopy (elongated dome).
	b.glass.addSphere(domeCenter.add(mmnrlVec3{0, 0.18, 0}), 0.78, 0.74, 1.24, 10, 18)
	// Warm pilot console glow visible inside the dome collar.
	b.cabin.addSphere(domeCenter.add(mmnrlVec3{0, 0.22, 0.15}), 0.42, 0.26, 0.55, 6, 12)
	// Chrome dorsal arch rib framing the bubble cockpit.
	b.metal.addBox(domeCenter.add(mmnrlVec3{0, 0.90, -0.05}), mmnrlVec3{0.04, 0.04, 0.92})

	// Rounded mid-century side passenger windows with slanted chrome pillars.
	for _, side := range []float64{-1, 1} {
		for _, wz := range []float64{-5.1, -3.5, -1.9, -0.3, 1.3} {
			// Chrome window bezel frame.
			b.metal.addBox(mmnrlVec3{side * (halfW - 0.02), winMidY, wz}, mmnrlVec3{0.03, winH*0.5 + 0.04, 0.64})
			// Tinted window glass.
			b.glass.addBox(mmnrlVec3{side * (halfW + 0.006), winMidY, wz}, mmnrlVec3{0.016, winH * 0.46, 0.58})
			// Warm cabin interior glow strip behind window.
			b.cabin.addBox(mmnrlVec3{side * (halfW + 0.016), winMidY + 0.22, wz}, mmnrlVec3{0.008, 0.05, 0.48})
		}
		// Forward wraparound observation window pane at the nose shoulder.
		b.glass.addBox(mmnrlVec3{side * (halfW * 0.84), winMidY - 0.04, noseStartZ + 0.72}, mmnrlVec3{0.04, 0.34, 0.68})
	}
	// Front panoramic nose brow glass below the bubble dome.
	b.glass.addSphere(mmnrlVec3{0, midY + 0.26, frontZ - 1.65}, halfW*0.72, 0.46, 0.96, 8, 16)
}

func (b *mmnrlBuilder) addRetroRoofAndLights(rearZ, noseStartZ, frontZ, halfW, floorY, roofY, podShift float64) {
	midY := 0.5 * (floorY + roofY)

	// Twin streamlined teardrop HVAC roof blisters flanking the dorsal tailfin.
	for _, side := range []float64{-1, 1} {
		b.metal.addSphere(mmnrlVec3{side * 0.54, roofY - 0.04, -2.4 + podShift}, 0.28, 0.22, 1.35, 8, 14)
	}

	// Vintage twin chrome-bezel circular headlights inset into the bullet nose.
	for _, side := range []float64{-1, 1} {
		hc := mmnrlVec3{side * 0.42, midY - 0.24, frontZ - 0.42}
		b.metal.addCylinder(hc.add(mmnrlVec3{0, 0, -0.14}), hc.add(mmnrlVec3{0, 0, 0.10}), 0.16, 0.15, 14, true, true)
		b.headlight.addCylinder(hc.add(mmnrlVec3{0, 0, 0.08}), hc.add(mmnrlVec3{0, 0, 0.14}), 0.12, 0.11, 14, true, true)
	}
	// Center chrome nose bullet cone & illuminated crest lamp.
	b.metal.addCylinder(mmnrlVec3{0, midY - 0.36, frontZ - 0.14}, mmnrlVec3{0, midY - 0.36, frontZ + 0.18}, 0.18, 0.04, 14, true, true)
	b.headlight.addBox(mmnrlVec3{0, midY + 0.12, frontZ - 0.65}, mmnrlVec3{0.34, 0.055, 0.04})

	// Rear gangway seal, coupler & vintage circular ruby tail lamps in chrome bezels.
	b.dark.addBox(mmnrlVec3{0, midY - 0.05, rearZ - 0.12}, mmnrlVec3{0.68, 0.96, 0.12})
	b.metal.addCylinder(mmnrlVec3{0, floorY + 0.22, rearZ - 0.18}, mmnrlVec3{0, floorY + 0.22, rearZ - 0.48}, 0.10, 0.12, 12, true, true)
	for _, side := range []float64{-1, 1} {
		tc := mmnrlVec3{side * 0.88, midY + 0.10, rearZ - 0.02}
		b.metal.addCylinder(tc.add(mmnrlVec3{0, 0, 0.04}), tc.add(mmnrlVec3{0, 0, -0.08}), 0.14, 0.13, 12, true, true)
		b.taillight.addCylinder(tc.add(mmnrlVec3{0, 0, -0.07}), tc.add(mmnrlVec3{0, 0, -0.11}), 0.10, 0.09, 12, true, true)
	}
}

// ============================================================================
// Style 3: Wuppertal / Chiba-Style Suspended Inverted Monorail ("suspended")
// ============================================================================

func (b *mmnrlBuilder) buildSuspendedMonorail(cfg mmnrlOptions) {
	// Canonical coordinate system:
	// Overhead steel box-girder track beam at Y = 4.55 .. 5.55.
	// Twin articulated bogie yokes hang from Y = 4.65 down to car roof at Y = 3.65.
	// Suspended car body hangs cleanly from Y = 1.05 .. 3.65 (air clearance below when track=true;
	// automatically grounded to Y = 0 when track=false).
	const (
		beamBotY   = 4.55
		beamTopY   = 5.55
		beamHalfW  = 0.56
		trackHalfL = 7.50
		carRearZ   = -6.20
		carFrontZ  = 6.45
		carHalfW   = 1.36
		carBotY    = 1.05
		carRoofY   = 3.62
	)

	hvacShift := b.jitter(0.16)

	// 1. Overhead Steel Box-Girder Track Beam & Cantilever Support Pylons.
	if cfg.track {
		b.addSuspendedGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL, carHalfW)
	}

	// 2. Twin Articulated Bogie Yokes & Suspension Hangers.
	b.addSuspendedBogieYokes(carRoofY, beamBotY, beamHalfW)

	// 3. Suspended Inverted Monorail Car Fuselage (chamfered lightweight alloy body).
	b.addSuspendedCarBody(carRearZ, carFrontZ, carHalfW, carBotY, carRoofY)

	// 4. Deep Panoramic Observation Windows, Cobalt Livery Band & Sliding Doors.
	b.addSuspendedWindowsAndLivery(carRearZ, carFrontZ, carHalfW, carBotY, carRoofY)

	// 5. Roof Suspension Cradles, Underbody Fairing & LED Headlights/Taillights.
	b.addSuspendedDetailsAndLights(carRearZ, carFrontZ, carHalfW, carBotY, carRoofY, hvacShift)
}

func (b *mmnrlBuilder) addSuspendedGuideway(beamBotY, beamTopY, beamHalfW, trackHalfL, carHalfW float64) {
	beamH := beamTopY - beamBotY
	beamMidY := 0.5 * (beamBotY + beamTopY)

	// Overhead steel inverted-U / box-girder track beam with continuous bottom slot.
	// Top flange plate.
	b.metal.addBox(mmnrlVec3{0, beamTopY - 0.12, 0}, mmnrlVec3{beamHalfW, 0.12, trackHalfL})
	// Left and right web walls forming the hollow box-girder.
	for _, side := range []float64{-1, 1} {
		b.metal.addBox(mmnrlVec3{side * (beamHalfW - 0.10), beamMidY, 0}, mmnrlVec3{0.10, beamH * 0.5, trackHalfL})
		// Lower inward-facing running rail shelves (leaving a central 0.36m hanger slot).
		b.dark.addBox(mmnrlVec3{side * (beamHalfW - 0.22), beamBotY + 0.08, 0}, mmnrlVec3{0.16, 0.08, trackHalfL})
	}
	// External lateral stiffening ribs along the box-girder length.
	for z := -6.8; z <= 6.81; z += 1.7 {
		b.metal.addBox(mmnrlVec3{0, beamMidY + 0.06, z}, mmnrlVec3{beamHalfW + 0.05, beamH * 0.44, 0.055})
	}

	// Two heavy cantilever steel support gantries anchored on concrete piers at Y = 0
	// offset along -X so the path beneath the hanging car remains unobstructed.
	pylonX := -(carHalfW + 0.72)
	for _, pz := range []float64{-4.6 + b.jitter(0.10), 4.6 + b.jitter(0.10)} {
		// Grounded concrete foundation pier at Y = 0.
		b.concrete.addBox(mmnrlVec3{pylonX, 0.20, pz}, mmnrlVec3{0.58, 0.20, 0.64})
		b.concrete.addTrapezoidPrismY(mmnrlVec3{pylonX, 0.40, pz}, 0.45, 0.50, 0.54, 0.38, 0.42)
		// Base steel anchor flange & bolts.
		b.dark.addBox(mmnrlVec3{pylonX, 0.89, pz}, mmnrlVec3{0.42, 0.04, 0.46})
		// Vertical steel box-column rising alongside the suspended car.
		colTopY := beamTopY + 0.28
		colBotY := 0.93
		b.metal.addBox(mmnrlVec3{pylonX, 0.5 * (colBotY + colTopY), pz}, mmnrlVec3{0.26, 0.5 * (colTopY - colBotY), 0.30})
		// Cantilevered horizontal overhead cross-arm spanning across to +beamHalfW.
		armLeftX := pylonX - 0.24
		armRightX := beamHalfW + 0.14
		b.metal.addBox(mmnrlVec3{0.5 * (armLeftX + armRightX), beamTopY + 0.16, pz}, mmnrlVec3{0.5 * (armRightX - armLeftX), 0.18, 0.28})
		// Diagonal knee brace reinforcing the cantilever elbow.
		p0 := mmnrlVec3{pylonX + 0.22, beamBotY - 0.45, pz}
		p1 := mmnrlVec3{pylonX + 1.05, beamTopY + 0.04, pz}
		fwd := p1.sub(p0).norm()
		zAxis := mmnrlVec3{0, 0, 1}
		perp := zAxis.cross(fwd).norm()
		b.metal.addOrientedBox(p0.add(p1).scale(0.5), perp, fwd, zAxis, mmnrlVec3{0.12, p1.sub(p0).len() * 0.52, 0.18})
		// Saddle clamp plates bolting the box-girder to the cantilever arm.
		b.dark.addBox(mmnrlVec3{0, beamTopY + 0.02, pz}, mmnrlVec3{beamHalfW + 0.08, 0.06, 0.36})
	}
}

func (b *mmnrlBuilder) addSuspendedBogieYokes(carRoofY, beamBotY, beamHalfW float64) {
	// Twin articulated suspension bogie yokes at Z = -3.1 and Z = +3.1.
	for _, bz := range []float64{-3.1, 3.1} {
		// Upper wheeled bogie carriage inside the overhead box-girder.
		b.dark.addBox(mmnrlVec3{0, beamBotY + 0.34, bz}, mmnrlVec3{beamHalfW - 0.22, 0.22, 0.96})
		for _, dz := range []float64{-0.52, 0.52} {
			wc := mmnrlVec3{0, beamBotY + 0.36, bz + dz}
			b.dark.addCylinder(wc.add(mmnrlVec3{-0.32, 0, 0}), wc.add(mmnrlVec3{0.32, 0, 0}), 0.24, 0.24, 14, true, true)
			b.metal.addCylinder(wc.add(mmnrlVec3{-0.34, 0, 0}), wc.add(mmnrlVec3{0.34, 0, 0}), 0.11, 0.11, 12, true, true)
		}

		// Central articulated neck column descending through the beam slot.
		neckMidY := 0.5 * (carRoofY + beamBotY + 0.18)
		neckH := (beamBotY + 0.18) - carRoofY
		b.metal.addBox(mmnrlVec3{0, neckMidY, bz}, mmnrlVec3{0.15, neckH * 0.5, 0.34})

		// Articulated bolster cradle & hydraulic sway dampers bolted onto car roof.
		b.dark.addBox(mmnrlVec3{0, carRoofY + 0.16, bz}, mmnrlVec3{0.76, 0.16, 0.52})
		for _, side := range []float64{-1, 1} {
			// Angled lateral sway-bar hydraulic struts.
			p0 := mmnrlVec3{side * 0.62, carRoofY + 0.24, bz}
			p1 := mmnrlVec3{side * 0.16, beamBotY - 0.10, bz}
			b.dark.addCylinder(p0, p1, 0.055, 0.055, 10, true, true)
			b.metal.addCylinder(p0.add(p1).scale(0.5), p1, 0.036, 0.036, 10, true, true)
			// Pneumatic air-spring bellows on roof cradle.
			b.dark.addCylinder(mmnrlVec3{side * 0.52, carRoofY - 0.02, bz}, mmnrlVec3{side * 0.52, carRoofY + 0.18, bz}, 0.16, 0.16, 12, true, true)
		}
	}
}

func (b *mmnrlBuilder) addSuspendedCarBody(rearZ, frontZ, halfW, botY, roofY float64) {
	noseStartZ := frontZ - 1.55
	beltY := botY + 0.88
	shldY := roofY - 0.32

	type station struct {
		z      float64
		wScale float64
		bY     float64
		tY     float64
	}
	stations := []station{
		{z: rearZ, wScale: 1.0, bY: botY, tY: roofY},
		{z: 0.0, wScale: 1.0, bY: botY, tY: roofY},
		{z: noseStartZ, wScale: 1.0, bY: botY, tY: roofY},
		{z: noseStartZ + 0.65, wScale: 0.94, bY: botY + 0.06, tY: roofY - 0.12},
		{z: noseStartZ + 1.20, wScale: 0.82, bY: botY + 0.18, tY: roofY - 0.34},
		{z: frontZ, wScale: 0.66, bY: botY + 0.30, tY: roofY - 0.58},
	}

	rings := make([][]mmnrlVec3, len(stations))
	for i, st := range stations {
		w := halfW * st.wScale
		wBot := w * 0.84
		wRoof := w * 0.80
		by := st.bY
		ty := st.tY
		mBelt := by + (beltY-botY)/(roofY-botY)*(ty-by)
		mShld := by + (shldY-botY)/(roofY-botY)*(ty-by)
		rings[i] = []mmnrlVec3{
			{x: wBot * 0.65, y: by, z: st.z},
			{x: wBot, y: by + 0.16, z: st.z},
			{x: w, y: mBelt, z: st.z},
			{x: w * 0.96, y: mShld, z: st.z},
			{x: wRoof, y: ty, z: st.z},
			{x: -wRoof, y: ty, z: st.z},
			{x: -w * 0.96, y: mShld, z: st.z},
			{x: -w, y: mBelt, z: st.z},
			{x: -wBot, y: by + 0.16, z: st.z},
			{x: -wBot * 0.65, y: by, z: st.z},
		}
	}
	b.body.addLoft(rings, true, true)
}

func (b *mmnrlBuilder) addSuspendedWindowsAndLivery(rearZ, frontZ, halfW, botY, roofY float64) {
	noseStartZ := frontZ - 1.55
	winBotY := botY + 0.96
	winTopY := roofY - 0.40
	winMidY := 0.5 * (winBotY + winTopY)
	winH := winTopY - winBotY
	cabLen := noseStartZ - rearZ - 0.50
	cabMidZ := 0.5 * (rearZ + 0.30 + noseStartZ - 0.20)

	for _, side := range []float64{-1, 1} {
		// Cobalt livery band wrapping lower flank.
		b.stripe.addBox(mmnrlVec3{side * (halfW + 0.014), botY + 0.64, cabMidZ}, mmnrlVec3{0.016, 0.16, cabLen*0.5 + 0.18})
		// Tall panoramic side observation window ribbon.
		b.dark.addBox(mmnrlVec3{side * (halfW - 0.02), winMidY, cabMidZ}, mmnrlVec3{0.04, winH*0.5 + 0.05, cabLen * 0.5})
		b.glass.addBox(mmnrlVec3{side * (halfW + 0.008), winMidY, cabMidZ}, mmnrlVec3{0.016, winH * 0.47, cabLen*0.5 - 0.04})
		// Warm backlit cabin interior light strips.
		b.cabin.addBox(mmnrlVec3{side * (halfW + 0.018), winTopY - 0.08, cabMidZ}, mmnrlVec3{0.008, 0.045, cabLen*0.5 - 0.14})
		b.cabin.addBox(mmnrlVec3{side * (halfW + 0.018), winBotY + 0.10, cabMidZ}, mmnrlVec3{0.008, 0.035, cabLen*0.5 - 0.14})

		// Vertical dark window pillars.
		for _, mz := range []float64{-5.2, -3.2, 0.4, 2.4, 4.0} {
			b.dark.addBox(mmnrlVec3{side * (halfW + 0.022), winMidY, mz}, mmnrlVec3{0.014, winH * 0.49, 0.05})
		}

		// Two flush sliding passenger doors on each side.
		for _, dz := range []float64{-4.2, -1.4} {
			doorH := winTopY - (botY + 0.22)
			doorMidY := 0.5 * (winTopY + botY + 0.22)
			b.metal.addBox(mmnrlVec3{side * (halfW + 0.015), doorMidY, dz}, mmnrlVec3{0.016, doorH * 0.5, 0.66})
			b.body.addBox(mmnrlVec3{side * (halfW + 0.021), botY + 0.56, dz}, mmnrlVec3{0.012, 0.30, 0.60})
			b.glass.addBox(mmnrlVec3{side * (halfW + 0.023), winMidY, dz}, mmnrlVec3{0.014, winH * 0.44, 0.56})
			b.dark.addBox(mmnrlVec3{side * (halfW + 0.030), doorMidY, dz}, mmnrlVec3{0.010, doorH * 0.48, 0.022})
		}
	}

	// Deep sloped panoramic aerial-view front windshield on the cab nose.
	wTopY := roofY - 0.52
	wBotY := botY + 0.92
	wTopZ := frontZ - 0.42
	wBotZ := frontZ - 0.02
	center := mmnrlVec3{0, 0.5 * (wTopY + wBotY), 0.5 * (wTopZ + wBotZ)}
	slopeDir := mmnrlVec3{0, wTopY - wBotY, wTopZ - wBotZ}.norm()
	right := mmnrlVec3{1, 0, 0}
	outNorm := slopeDir.cross(right).norm()
	if outNorm.z < 0 {
		outNorm = outNorm.scale(-1)
	}
	paneLen := math.Hypot(wTopY-wBotY, wTopZ-wBotZ)
	b.dark.addOrientedBox(center.add(outNorm.scale(0.02)), right, slopeDir, outNorm, mmnrlVec3{halfW * 0.64, paneLen*0.5 + 0.05, 0.035})
	b.glass.addOrientedBox(center.add(outNorm.scale(0.055)), right, slopeDir, outNorm, mmnrlVec3{halfW * 0.58, paneLen * 0.46, 0.028})
	b.cabin.addOrientedBox(center.add(slopeDir.scale(-paneLen*0.28)).add(outNorm.scale(0.075)), right, slopeDir, outNorm, mmnrlVec3{halfW * 0.44, 0.055, 0.014})
}

func (b *mmnrlBuilder) addSuspendedDetailsAndLights(rearZ, frontZ, halfW, botY, roofY, hvacShift float64) {
	// Smooth aerodynamic dark underbody equipment fairing beneath the hanging car.
	b.dark.addTrapezoidPrismY(mmnrlVec3{0, botY - 0.14, -0.4}, 0.16, halfW*0.52, 4.40, halfW*0.66, 4.80)
	// Emergency downward ground-clearance marker strip under the belly.
	b.headlight.addBox(mmnrlVec3{0, botY - 0.15, 2.2}, mmnrlVec3{0.28, 0.02, 0.42})

	// Low-profile roof HVAC unit centered between the twin bogie yokes.
	b.metal.addTrapezoidPrismY(mmnrlVec3{0, roofY - 0.02, hvacShift}, 0.24, 0.78, 1.38, 0.62, 1.12)
	b.dark.addBox(mmnrlVec3{0, roofY + 0.22, hvacShift}, mmnrlVec3{0.46, 0.02, 0.86})

	// Front horizontal LED headlight bar & corner light-blades.
	b.headlight.addBox(mmnrlVec3{0, botY + 0.62, frontZ + 0.02}, mmnrlVec3{halfW * 0.54, 0.055, 0.03})
	for _, side := range []float64{-1, 1} {
		b.headlight.addBox(mmnrlVec3{side * (halfW * 0.56), botY + 0.72, frontZ - 0.06}, mmnrlVec3{0.04, 0.14, 0.10})
	}

	// Rear gangway bulkhead, coupler & crimson tail light bar.
	midY := 0.5 * (botY + roofY)
	b.dark.addBox(mmnrlVec3{0, midY, rearZ - 0.08}, mmnrlVec3{0.66, 0.94, 0.08})
	b.metal.addCylinder(mmnrlVec3{0, botY + 0.24, rearZ - 0.12}, mmnrlVec3{0, botY + 0.24, rearZ - 0.42}, 0.09, 0.11, 12, true, true)
	b.taillight.addBox(mmnrlVec3{0, roofY - 0.26, rearZ - 0.03}, mmnrlVec3{halfW * 0.68, 0.06, 0.03})
	for _, side := range []float64{-1, 1} {
		b.taillight.addBox(mmnrlVec3{side * (halfW * 0.68), botY + 0.70, rearZ - 0.03}, mmnrlVec3{0.16, 0.065, 0.03})
	}
}

// ============================================================================
// Geometry Primitives & Math Helpers (mmnrl* prefix)
// ============================================================================

type mmnrlVec3 struct {
	x, y, z float64
}

func (v mmnrlVec3) add(o mmnrlVec3) mmnrlVec3 { return mmnrlVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmnrlVec3) sub(o mmnrlVec3) mmnrlVec3 { return mmnrlVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmnrlVec3) scale(s float64) mmnrlVec3 { return mmnrlVec3{v.x * s, v.y * s, v.z * s} }
func (v mmnrlVec3) dot(o mmnrlVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmnrlVec3) cross(o mmnrlVec3) mmnrlVec3 {
	return mmnrlVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mmnrlVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmnrlVec3) norm() mmnrlVec3 {
	l := v.len()
	if l < 1e-12 {
		return mmnrlVec3{0, 1, 0}
	}
	return mmnrlVec3{v.x / l, v.y / l, v.z / l}
}

func mmnrlSignedPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mmnrlOrthoBasis(axis mmnrlVec3) (mmnrlVec3, mmnrlVec3) {
	a := axis.norm()
	ref := mmnrlVec3{0, 1, 0}
	if math.Abs(a.y) > 0.9 {
		ref = mmnrlVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mmnrlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmnrlSubmesh) addVertex(p, n mmnrlVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmnrlSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmnrlSubmesh) addQuad(a, b, c, d, n mmnrlVec3) {
	nn := n.norm()
	ia := m.addVertex(a, nn, 0, 0)
	ib := m.addVertex(b, nn, 1, 0)
	ic := m.addVertex(c, nn, 1, 1)
	id := m.addVertex(d, nn, 0, 1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mmnrlSubmesh) addBox(center, half mmnrlVec3) {
	m.addOrientedBox(center, mmnrlVec3{1, 0, 0}, mmnrlVec3{0, 1, 0}, mmnrlVec3{0, 0, 1}, half)
}

func (m *mmnrlSubmesh) addOrientedBox(center, ux, uy, uz, half mmnrlVec3) {
	if half.x <= 1e-8 || half.y <= 1e-8 || half.z <= 1e-8 {
		return
	}
	rx := ux.norm().scale(half.x)
	ry := uy.norm().scale(half.y)
	rz := uz.norm().scale(half.z)
	nx, ny, nz := ux.norm(), uy.norm(), uz.norm()

	c := func(sx, sy, sz float64) mmnrlVec3 {
		return center.add(rx.scale(sx)).add(ry.scale(sy)).add(rz.scale(sz))
	}

	// +X, -X
	m.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), nx)
	m.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), nx.scale(-1))
	// +Y, -Y
	m.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), ny)
	m.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), ny.scale(-1))
	// +Z, -Z
	m.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), nz)
	m.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), nz.scale(-1))
}

// addTrapezoidPrismY builds a vertical frustum with rectangular bottom at baseCenter.y
// (half-widths bx, bz) and rectangular top at baseCenter.y + height (half-widths tx, tz).
func (m *mmnrlSubmesh) addTrapezoidPrismY(baseCenter mmnrlVec3, height, bx, bz, tx, tz float64) {
	if height <= 1e-8 {
		return
	}
	y0 := baseCenter.y
	y1 := baseCenter.y + height
	cx, cz := baseCenter.x, baseCenter.z

	b0 := mmnrlVec3{cx - bx, y0, cz - bz}
	b1 := mmnrlVec3{cx + bx, y0, cz - bz}
	b2 := mmnrlVec3{cx + bx, y0, cz + bz}
	b3 := mmnrlVec3{cx - bx, y0, cz + bz}

	t0 := mmnrlVec3{cx - tx, y1, cz - tz}
	t1 := mmnrlVec3{cx + tx, y1, cz - tz}
	t2 := mmnrlVec3{cx + tx, y1, cz + tz}
	t3 := mmnrlVec3{cx - tx, y1, cz + tz}

	// Bottom (-Y) and Top (+Y).
	m.addQuad(b0, b1, b2, b3, mmnrlVec3{0, -1, 0})
	m.addQuad(t3, t2, t1, t0, mmnrlVec3{0, 1, 0})

	// Four sloped side walls.
	sideQuad := func(a, b, c, d mmnrlVec3) {
		n := b.sub(a).cross(c.sub(a)).norm()
		m.addQuad(a, b, c, d, n)
	}
	sideQuad(b3, b2, t2, t3) // +Z
	sideQuad(b1, b0, t0, t1) // -Z
	sideQuad(b2, b1, t1, t2) // +X
	sideQuad(b0, b3, t3, t0) // -X
}

// addTrapezoidPrismZ builds a longitudinal beam along Z in [z0, z1] with a trapezoidal
// cross-section (bottom half-width botW at botY, top half-width topW at topY).
func (m *mmnrlSubmesh) addTrapezoidPrismZ(z0, z1, botY, topY, botW, topW float64) {
	if z1 <= z0+1e-8 || topY <= botY+1e-8 {
		return
	}
	rings := [][]mmnrlVec3{
		{
			{x: botW, y: botY, z: z0},
			{x: topW, y: topY, z: z0},
			{x: -topW, y: topY, z: z0},
			{x: -botW, y: botY, z: z0},
		},
		{
			{x: botW, y: botY, z: z1},
			{x: topW, y: topY, z: z1},
			{x: -topW, y: topY, z: z1},
			{x: -botW, y: botY, z: z1},
		},
	}
	m.addLoft(rings, true, true)
}

// addLoft skins a sequence of CCW cross-section rings along +Z with smooth normals
// and optional flat end caps.
func (m *mmnrlSubmesh) addLoft(rings [][]mmnrlVec3, capStart, capEnd bool) {
	nRings := len(rings)
	if nRings < 2 {
		return
	}
	nPts := len(rings[0])
	if nPts < 3 {
		return
	}

	// Accumulate smooth outward normals per (ring, point).
	normAcc := make([][]mmnrlVec3, nRings)
	for i := 0; i < nRings; i++ {
		normAcc[i] = make([]mmnrlVec3, nPts)
	}
	for i := 0; i < nRings-1; i++ {
		for j := 0; j < nPts; j++ {
			jn := (j + 1) % nPts
			p00 := rings[i][j]
			p01 := rings[i][jn]
			p11 := rings[i+1][jn]
			p10 := rings[i+1][j]
			fn1 := p01.sub(p00).cross(p11.sub(p00))
			if fn1.len() > 1e-10 {
				fn1 = fn1.norm()
				normAcc[i][j] = normAcc[i][j].add(fn1)
				normAcc[i][jn] = normAcc[i][jn].add(fn1)
				normAcc[i+1][jn] = normAcc[i+1][jn].add(fn1)
			}
			fn2 := p11.sub(p00).cross(p10.sub(p00))
			if fn2.len() > 1e-10 {
				fn2 = fn2.norm()
				normAcc[i][j] = normAcc[i][j].add(fn2)
				normAcc[i+1][jn] = normAcc[i+1][jn].add(fn2)
				normAcc[i+1][j] = normAcc[i+1][j].add(fn2)
			}
		}
	}

	idxGrid := make([][]uint32, nRings)
	for i := 0; i < nRings; i++ {
		vCoord := float64(i) / float64(nRings-1)
		idxGrid[i] = make([]uint32, nPts+1)
		for j := 0; j <= nPts; j++ {
			jj := j % nPts
			uCoord := float64(j) / float64(nPts)
			n := normAcc[i][jj]
			if n.len() < 1e-10 {
				n = mmnrlVec3{0, 1, 0}
			} else {
				n = n.norm()
			}
			idxGrid[i][j] = m.addVertex(rings[i][jj], n, uCoord, vCoord)
		}
	}
	for i := 0; i < nRings-1; i++ {
		for j := 0; j < nPts; j++ {
			m.addTri(idxGrid[i][j], idxGrid[i][j+1], idxGrid[i+1][j+1])
			m.addTri(idxGrid[i][j], idxGrid[i+1][j+1], idxGrid[i+1][j])
		}
	}

	if capStart {
		var ctr mmnrlVec3
		for j := 0; j < nPts; j++ {
			ctr = ctr.add(rings[0][j])
		}
		ctr = ctr.scale(1.0 / float64(nPts))
		n0 := mmnrlVec3{0, 0, -1}
		cIdx := m.addVertex(ctr, n0, 0.5, 0.5)
		capRing := make([]uint32, nPts)
		for j := 0; j < nPts; j++ {
			ang := 2 * math.Pi * float64(j) / float64(nPts)
			capRing[j] = m.addVertex(rings[0][j], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < nPts; j++ {
			m.addTri(cIdx, capRing[(j+1)%nPts], capRing[j])
		}
	}
	if capEnd {
		last := nRings - 1
		var ctr mmnrlVec3
		for j := 0; j < nPts; j++ {
			ctr = ctr.add(rings[last][j])
		}
		ctr = ctr.scale(1.0 / float64(nPts))
		n1 := mmnrlVec3{0, 0, 1}
		cIdx := m.addVertex(ctr, n1, 0.5, 0.5)
		capRing := make([]uint32, nPts)
		for j := 0; j < nPts; j++ {
			ang := 2 * math.Pi * float64(j) / float64(nPts)
			capRing[j] = m.addVertex(rings[last][j], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < nPts; j++ {
			m.addTri(cIdx, capRing[j], capRing[(j+1)%nPts])
		}
	}
}

func (m *mmnrlSubmesh) addCylinder(p0, p1 mmnrlVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	h := axis.len()
	if h <= 1e-8 || segs < 3 {
		return
	}
	a := axis.scale(1.0 / h)
	u, v := mmnrlOrthoBasis(a)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uf := float64(j) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
		n := radial.add(a.scale(slope)).norm()
		ring0[j] = m.addVertex(p0.add(radial.scale(r0)), n, uf, 0)
		ring1[j] = m.addVertex(p1.add(radial.scale(r1)), n, uf, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}
	if cap0 && r0 > 1e-7 {
		n0 := a.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := a
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mmnrlSubmesh) addRing(center, axis mmnrlVec3, innerR, outerR, height float64, segs int) {
	if segs < 3 || outerR <= innerR || height <= 1e-8 {
		return
	}
	a := axis.norm()
	u, v := mmnrlOrthoBasis(a)
	pBot := center.sub(a.scale(height * 0.5))
	pTop := center.add(a.scale(height * 0.5))

	outB := make([]uint32, segs+1)
	outT := make([]uint32, segs+1)
	inB := make([]uint32, segs+1)
	inT := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uf := float64(j) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		outB[j] = m.addVertex(pBot.add(radial.scale(outerR)), radial, uf, 0)
		outT[j] = m.addVertex(pTop.add(radial.scale(outerR)), radial, uf, 1)
		inB[j] = m.addVertex(pBot.add(radial.scale(innerR)), radial.scale(-1), uf, 0)
		inT[j] = m.addVertex(pTop.add(radial.scale(innerR)), radial.scale(-1), uf, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(outB[j], outB[j+1], outT[j+1])
		m.addTri(outB[j], outT[j+1], outT[j])
		m.addTri(inB[j], inT[j+1], inB[j+1])
		m.addTri(inB[j], inT[j], inT[j+1])
	}

	topIn := make([]uint32, segs+1)
	topOut := make([]uint32, segs+1)
	botIn := make([]uint32, segs+1)
	botOut := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uf := float64(j) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		topIn[j] = m.addVertex(pTop.add(radial.scale(innerR)), a, uf, 0)
		topOut[j] = m.addVertex(pTop.add(radial.scale(outerR)), a, uf, 1)
		botIn[j] = m.addVertex(pBot.add(radial.scale(innerR)), a.scale(-1), uf, 0)
		botOut[j] = m.addVertex(pBot.add(radial.scale(outerR)), a.scale(-1), uf, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(topIn[j], topOut[j], topOut[j+1])
		m.addTri(topIn[j], topOut[j+1], topIn[j+1])
		m.addTri(botIn[j], botOut[j+1], botOut[j])
		m.addTri(botIn[j], botIn[j+1], botOut[j+1])
	}
}

func (m *mmnrlSubmesh) addSphere(center mmnrlVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		vFrac := float64(i) / float64(stacks)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			uFrac := float64(j) / float64(slices)
			theta := 2 * math.Pi * uFrac
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mmnrlVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mmnrlVec3{nx / rx, ny / ry, nz / rz}.norm()
			grid[i][j] = m.addVertex(p, n, uFrac, vFrac)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, c, b)
			}
			if i < stacks-1 {
				m.addTri(a, d, c)
			}
		}
	}
}
