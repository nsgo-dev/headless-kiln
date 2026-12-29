package meshcy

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcyberbikeCommand = &clikit.Command{
	Name:    "meshcyberbike",
	Summary: "Generate procedural cyberpunk neon street superbike, hubless lightcycle, and armored nomad hoverbike GLBs",
	Define:  mcybkDefine,
}

const (
	mcybkDefaultStyle = "street"
	mcybkDefaultSeed  = int64(1)

	mcybkMinWidth  = 0.4
	mcybkMaxWidth  = 3.0
	mcybkMinDepth  = 1.2
	mcybkMaxDepth  = 6.0
	mcybkMinHeight = 0.6
	mcybkMaxHeight = 3.0
)

type mcybkOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Neon      string
	Lit       bool
	Kickstand bool
	Seed      int64
}

type mcybkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Neon      string     `json:"neon"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Kickstand bool       `json:"kickstand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcybkResult struct {
	clikit.Result
	mcybkReport
}

func mcybkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		neon      string
		lit       bool
		kickstand bool
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcybkDefaultStyle, "cyberbike `style`: street, lightcycle, or hover; kiln gen mesh hoverbike is the full version of hover")
	fs.Float64Var(&width, "width", 0, "overall vehicle `width` in meters (0 uses style default; else in [0.4, 3.0])")
	fs.Float64Var(&depth, "depth", 0, "overall vehicle `length` in meters (0 uses style default; else in [1.2, 6.0])")
	fs.Float64Var(&height, "height", 0, "overall vehicle `height` in meters (0 uses style default; else in [0.6, 3.0])")
	fs.StringVar(&neon, "neon", "", "neon accent `theme`: cyan, magenta, red, amber, or lime (empty uses style default)")
	fs.BoolVar(&lit, "lit", true, "illuminate neon rim rings, chassis light strips, headlights, and thrusters")
	fs.BoolVar(&kickstand, "kickstand", true, "include side kickstand (street/lightcycle) or landing skids (hover)")
	fs.Int64Var(&seed, "seed", mcybkDefaultSeed, "deterministic PRNG `seed` for panel bolts, vents, and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cyberbike takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cyberbike needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcybkValidStyle(style) {
			return clikit.Usagef("-style must be street, lightcycle, or hover, got %q", style)
		}

		neon = strings.ToLower(strings.TrimSpace(neon))
		if neon != "" && !mcybkValidNeon(neon) {
			return clikit.Usagef("-neon must be cyan, magenta, red, amber, or lime, got %q", neon)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < mcybkMinWidth || width > mcybkMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mcybkMinWidth, mcybkMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depth > 0 && (depth < mcybkMinDepth || depth > mcybkMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mcybkMinDepth, mcybkMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < mcybkMinHeight || height > mcybkMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mcybkMinHeight, mcybkMaxHeight, height)
		}

		opts := mcybkOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Neon:      neon,
			Lit:       lit,
			Kickstand: kickstand,
			Seed:      seed,
		}

		rep, err := mcybkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcybkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcyberbike"},
			mcybkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, neon=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Neon, rep.Width, rep.Height, rep.Depth, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcybkValidStyle(s string) bool {
	switch s {
	case "street", "lightcycle", "hover":
		return true
	default:
		return false
	}
}

func mcybkValidNeon(n string) bool {
	switch n {
	case "cyan", "magenta", "red", "amber", "lime":
		return true
	default:
		return false
	}
}

func mcybkDefaultNeonForStyle(style string) string {
	switch style {
	case "lightcycle":
		return "cyan"
	case "hover":
		return "amber"
	default:
		return "red"
	}
}

type mcybkPalette struct {
	body        scenemodel.Material
	chassis     scenemodel.Material
	chrome      scenemodel.Material
	rubber      scenemodel.Material
	glass       scenemodel.Material
	neonPrimary scenemodel.Material
	neonAccent  scenemodel.Material
}

func mcybkBuildPalette(style, neon string, lit bool) mcybkPalette {
	var bodyCol math3d.Vec4
	var bodyRough, bodyMetal float32

	switch style {
	case "lightcycle":
		// Sleek obsidian-carbon glossy monocoque shell.
		bodyCol = math3d.Vec4{X: 0.07, Y: 0.09, Z: 0.13, W: 1}
		bodyRough, bodyMetal = 0.15, 0.72
	case "hover":
		// Weathered nomad armored olive-gunmetal plating.
		bodyCol = math3d.Vec4{X: 0.25, Y: 0.29, Z: 0.24, W: 1}
		bodyRough, bodyMetal = 0.52, 0.42
	default: // street
		// Iconic Akira-style glossy crimson-red fairing lacquer.
		bodyCol = math3d.Vec4{X: 0.78, Y: 0.08, Z: 0.11, W: 1}
		bodyRough, bodyMetal = 0.20, 0.48
	}

	var neonBase math3d.Vec4
	var neonEmit math3d.Vec3
	switch neon {
	case "magenta":
		neonBase = math3d.Vec4{X: 0.96, Y: 0.18, Z: 0.82, W: 1}
		neonEmit = math3d.Vec3{X: 2.20, Y: 0.35, Z: 1.85}
	case "red":
		neonBase = math3d.Vec4{X: 1.00, Y: 0.16, Z: 0.14, W: 1}
		neonEmit = math3d.Vec3{X: 2.35, Y: 0.28, Z: 0.22}
	case "amber":
		neonBase = math3d.Vec4{X: 1.00, Y: 0.66, Z: 0.14, W: 1}
		neonEmit = math3d.Vec3{X: 2.30, Y: 1.35, Z: 0.20}
	case "lime":
		neonBase = math3d.Vec4{X: 0.42, Y: 1.00, Z: 0.22, W: 1}
		neonEmit = math3d.Vec3{X: 0.75, Y: 2.20, Z: 0.30}
	default: // cyan
		neonBase = math3d.Vec4{X: 0.14, Y: 0.90, Z: 1.00, W: 1}
		neonEmit = math3d.Vec3{X: 0.25, Y: 1.95, Z: 2.40}
	}

	accentBase := math3d.Vec4{X: 0.92, Y: 0.97, Z: 1.00, W: 1}
	accentEmit := math3d.Vec3{X: 2.10, Y: 2.25, Z: 2.45}
	if style == "hover" {
		// Hot plasma blue-white jet core for rear turbine.
		accentBase = math3d.Vec4{X: 0.35, Y: 0.84, Z: 1.00, W: 1}
		accentEmit = math3d.Vec3{X: 0.65, Y: 1.80, Z: 2.50}
	}

	if !lit {
		neonBase = math3d.Vec4{X: neonBase.X * 0.32, Y: neonBase.Y * 0.32, Z: neonBase.Z * 0.32, W: 1}
		neonEmit = math3d.Vec3{}
		accentBase = math3d.Vec4{X: 0.35, Y: 0.38, Z: 0.42, W: 1}
		accentEmit = math3d.Vec3{}
	}

	return mcybkPalette{
		body: scenemodel.Material{
			Name:      "cyberbike_body",
			BaseColor: bodyCol,
			Roughness: bodyRough,
			Metallic:  bodyMetal,
		},
		chassis: scenemodel.Material{
			Name:      "cyberbike_chassis",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.14, W: 1},
			Roughness: 0.60,
			Metallic:  0.34,
		},
		chrome: scenemodel.Material{
			Name:        "cyberbike_chrome",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.84, W: 1},
			Roughness:   0.20,
			Metallic:    0.94,
		},
		rubber: scenemodel.Material{
			Name:      "cyberbike_rubber",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1},
			Roughness: 0.86,
			Metallic:  0.04,
		},
		glass: scenemodel.Material{
			Name:      "cyberbike_glass",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.14, Z: 0.22, W: 1},
			Roughness: 0.08,
			Metallic:  0.22,
		},
		neonPrimary: scenemodel.Material{
			Name:      "cyberbike_neon_primary",
			BaseColor: neonBase,
			Emissive:  neonEmit,
			Roughness: 0.18,
			Metallic:  0.10,
		},
		neonAccent: scenemodel.Material{
			Name:      "cyberbike_neon_accent",
			BaseColor: accentBase,
			Emissive:  accentEmit,
			Roughness: 0.16,
			Metallic:  0.10,
		},
	}
}

type mcybkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcybkBuilder struct {
	body        *mcybkSubmesh
	chassis     *mcybkSubmesh
	chrome      *mcybkSubmesh
	rubber      *mcybkSubmesh
	glass       *mcybkSubmesh
	neonPrimary *mcybkSubmesh
	neonAccent  *mcybkSubmesh
	rng         *rand.Rand
}

func mcybkNewBuilder(seed int64) *mcybkBuilder {
	return &mcybkBuilder{
		body:        &mcybkSubmesh{},
		chassis:     &mcybkSubmesh{},
		chrome:      &mcybkSubmesh{},
		rubber:      &mcybkSubmesh{},
		glass:       &mcybkSubmesh{},
		neonPrimary: &mcybkSubmesh{},
		neonAccent:  &mcybkSubmesh{},
		rng:         rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func (b *mcybkBuilder) allSubmeshes() []*mcybkSubmesh {
	return []*mcybkSubmesh{
		b.body, b.chassis, b.chrome, b.rubber, b.glass, b.neonPrimary, b.neonAccent,
	}
}

func mcybkBuild(opts mcybkOptions) (*scenemodel.Built, mcybkReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcybkDefaultStyle
	}
	if !mcybkValidStyle(style) {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: unsupported style %q", opts.Style)
	}
	neon := strings.ToLower(strings.TrimSpace(opts.Neon))
	if neon == "" {
		neon = mcybkDefaultNeonForStyle(style)
	}
	if !mcybkValidNeon(neon) {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: unsupported neon theme %q", opts.Neon)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 || (opts.Width > 0 && (opts.Width < mcybkMinWidth || opts.Width > mcybkMaxWidth)) {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: width must be 0 or in [%.1f, %.1f], got %v", mcybkMinWidth, mcybkMaxWidth, opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 || (opts.Depth > 0 && (opts.Depth < mcybkMinDepth || opts.Depth > mcybkMaxDepth)) {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: depth must be 0 or in [%.1f, %.1f], got %v", mcybkMinDepth, mcybkMaxDepth, opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 || (opts.Height > 0 && (opts.Height < mcybkMinHeight || opts.Height > mcybkMaxHeight)) {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: height must be 0 or in [%.1f, %.1f], got %v", mcybkMinHeight, mcybkMaxHeight, opts.Height)
	}

	b := mcybkNewBuilder(opts.Seed)

	switch style {
	case "street":
		mcybkBuildStreet(b, opts.Kickstand)
	case "lightcycle":
		mcybkBuildLightcycle(b, opts.Kickstand)
	case "hover":
		mcybkBuildHover(b, opts.Kickstand)
	}

	b.fitAndGround(opts.Width, opts.Height, opts.Depth)

	pal := mcybkBuildPalette(style, neon, opts.Lit)
	entries := []struct {
		sub *mcybkSubmesh
		mat scenemodel.Material
	}{
		{b.body, pal.body},
		{b.chassis, pal.chassis},
		{b.chrome, pal.chrome},
		{b.rubber, pal.rubber},
		{b.glass, pal.glass},
		{b.neonPrimary, pal.neonPrimary},
		{b.neonAccent, pal.neonAccent},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cyberbike")
	if err := root.AddChild(node); err != nil {
		return nil, mcybkReport{}, fmt.Errorf("gen mesh cyberbike: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cyberbike": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cyberbike",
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

	bMin = mcybkCleanVec3(bMin)
	bMax = mcybkCleanVec3(bMax)

	rep := mcybkReport{
		Style:     style,
		Neon:      neon,
		Width:     mcybkRound4(bMax[0] - bMin[0]),
		Depth:     mcybkRound4(bMax[2] - bMin[2]),
		Height:    mcybkRound4(bMax[1] - bMin[1]),
		Lit:       opts.Lit,
		Kickstand: opts.Kickstand,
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

func mcybkWriteGLB(outPath string, opts mcybkOptions) (mcybkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcybkReport{}, errors.New("gen mesh cyberbike: output path is required")
	}
	built, rep, err := mcybkBuild(opts)
	if err != nil {
		return mcybkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcybkReport{}, fmt.Errorf("gen mesh cyberbike: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcybkReport{}, fmt.Errorf("gen mesh cyberbike: mkdir: %w", err)
	}
	if err := mcybkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcybkReport{}, fmt.Errorf("gen mesh cyberbike: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Street (Akira / Cyberpunk Low-Slung Racing Superbike)
// ---------------------------------------------------------------------------

func mcybkBuildStreet(b *mcybkBuilder, kickstand bool) {
	const (
		rearZ  = -0.78
		rearR  = 0.34
		rearW  = 0.28
		frontZ = 0.84
		frontR = 0.31
		frontW = 0.17
	)

	// --- Rear chunky slick wheel ---
	b.rubber.addHollowRingX(0, rearR, rearZ, 0.20, rearR, rearW, 28, 0.045)
	b.chassis.addHollowRingX(0, rearR, rearZ, 0.14, 0.205, rearW*0.76, 24, 0.01)
	b.chrome.addCylinder(
		math3d.Vec3{X: -rearW * 0.56, Y: rearR, Z: rearZ},
		math3d.Vec3{X: rearW * 0.56, Y: rearR, Z: rearZ},
		0.055, 0.055, 16, true, true,
	)
	// Rear wheel spokes (6 heavy futuristic blades).
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dy := math.Cos(ang) * 0.19
		dz := math.Sin(ang) * 0.19
		b.chassis.addCylinder(
			math3d.Vec3{X: 0, Y: rearR, Z: rearZ},
			math3d.Vec3{X: 0, Y: float32(rearR + dy), Z: float32(rearZ + dz)},
			0.022, 0.016, 6, true, true,
		)
	}
	// Dual glowing neon rim LED rings on rear wheel (left and right sides).
	for _, side := range []float64{-1, 1} {
		b.neonPrimary.addHollowRingX(side*(rearW*0.41), rearR, rearZ, 0.182, 0.212, 0.018, 28, 0.004)
	}
	// Rear brake rotor disc and caliper.
	b.chrome.addHollowRingX(rearW*0.48, rearR, rearZ, 0.09, 0.165, 0.012, 24, 0.002)
	b.body.addBox(rearW*0.49, rearR+0.13, rearZ+0.05, 0.045, 0.07, 0.08)

	// --- Front sport wheel ---
	b.rubber.addHollowRingX(0, frontR, frontZ, 0.185, frontR, frontW, 28, 0.035)
	b.chassis.addHollowRingX(0, frontR, frontZ, 0.13, 0.19, frontW*0.78, 24, 0.008)
	b.chrome.addCylinder(
		math3d.Vec3{X: -frontW * 0.62, Y: frontR, Z: frontZ},
		math3d.Vec3{X: frontW * 0.62, Y: frontR, Z: frontZ},
		0.042, 0.042, 16, true, true,
	)
	for i := 0; i < 5; i++ {
		ang := float64(i) * 2 * math.Pi / 5.0
		dy := math.Cos(ang) * 0.175
		dz := math.Sin(ang) * 0.175
		b.chassis.addCylinder(
			math3d.Vec3{X: 0, Y: frontR, Z: frontZ},
			math3d.Vec3{X: 0, Y: float32(frontR + dy), Z: float32(frontZ + dz)},
			0.018, 0.013, 6, true, true,
		)
	}
	// Dual glowing neon rim LED rings on front wheel.
	for _, side := range []float64{-1, 1} {
		b.neonPrimary.addHollowRingX(side*(frontW*0.44), frontR, frontZ, 0.172, 0.198, 0.016, 28, 0.003)
		// Twin front brake discs.
		b.chrome.addHollowRingX(side*(frontW*0.52), frontR, frontZ, 0.085, 0.155, 0.010, 22, 0.002)
	}
	// Sculpted front fender hugging front wheel.
	b.body.addArcShroudX(0, frontR, frontZ, frontR+0.016, frontR+0.042, frontW+0.03, 0.25, 1.85, 14)

	// --- Raked inverted front forks & steering assembly ---
	for _, side := range []float64{-1, 1} {
		fx := float32(side * 0.125)
		// Lower chrome stanchion.
		b.chrome.addCylinder(
			math3d.Vec3{X: fx, Y: frontR, Z: frontZ},
			math3d.Vec3{X: fx, Y: 0.72, Z: 0.56},
			0.025, 0.024, 12, true, true,
		)
		// Upper anodized fork tube.
		b.chassis.addCylinder(
			math3d.Vec3{X: fx, Y: 0.55, Z: 0.67},
			math3d.Vec3{X: fx, Y: 0.88, Z: 0.44},
			0.031, 0.030, 12, true, true,
		)
	}
	// Upper & lower triple-tree clamps.
	b.chrome.addBox(0, 0.87, 0.44, 0.30, 0.028, 0.09)
	b.chassis.addBox(0, 0.66, 0.58, 0.29, 0.035, 0.09)

	// Clip-on handlebars, grips, and levers.
	for _, side := range []float64{-1, 1} {
		sx := float32(side)
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.12, Y: 0.86, Z: 0.43},
			math3d.Vec3{X: sx * 0.38, Y: 0.82, Z: 0.33},
			0.016, 0.015, 10, true, true,
		)
		b.rubber.addCylinder(
			math3d.Vec3{X: sx * 0.26, Y: 0.838, Z: 0.375},
			math3d.Vec3{X: sx * 0.40, Y: 0.815, Z: 0.32},
			0.022, 0.022, 10, true, true,
		)
		// Brake / clutch lever.
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.27, Y: 0.83, Z: 0.40},
			math3d.Vec3{X: sx * 0.38, Y: 0.81, Z: 0.37},
			0.007, 0.006, 6, true, true,
		)
	}

	// --- Swingarm & rear shock ---
	for _, side := range []float64{-1, 1} {
		sx := float32(side * 0.175)
		b.chassis.addCylinder(
			math3d.Vec3{X: sx, Y: rearR, Z: rearZ},
			math3d.Vec3{X: sx * 0.82, Y: 0.38, Z: -0.22},
			0.036, 0.044, 8, true, true,
		)
	}
	// Central rear monoshock coil.
	b.chrome.addCylinder(
		math3d.Vec3{X: 0, Y: 0.36, Z: -0.44},
		math3d.Vec3{X: 0, Y: 0.62, Z: -0.24},
		0.032, 0.032, 10, true, true,
	)

	// --- Engine block, cooling fins & belly pan ---
	b.chassis.addBox(0, 0.42, 0.05, 0.34, 0.34, 0.56)
	b.chassis.addBox(0, 0.24, 0.08, 0.32, 0.11, 0.72) // lower belly pan
	// Engine cooling fins along both flanks.
	for i := 0; i < 6; i++ {
		fy := 0.31 + float64(i)*0.038
		b.chrome.addBox(0, fy, 0.08, 0.39, 0.012, 0.38)
	}
	// Side engine clutch/alternator covers.
	for _, side := range []float64{-1, 1} {
		b.chrome.addCylinder(
			math3d.Vec3{X: float32(side * 0.16), Y: 0.34, Z: -0.04},
			math3d.Vec3{X: float32(side * 0.215), Y: 0.34, Z: -0.04},
			0.11, 0.095, 16, true, true,
		)
	}

	// --- Angular Akira-style low-slung fairing cowl & fuel tank ---
	// Lofted main nose-to-tank bodywork.
	fairingRings := [][]math3d.Vec3{
		mcybkOctRing(1.16, 0.56, 0.12, 0.06, 0.06),  // sharp aerodynamic nose tip
		mcybkOctRing(0.92, 0.66, 0.24, 0.14, 0.18),  // headlight brow & front intake
		mcybkOctRing(0.58, 0.72, 0.31, 0.18, 0.26),  // wide front side cowl
		mcybkOctRing(0.24, 0.73, 0.26, 0.16, 0.22),  // sculpted fuel tank arch
		mcybkOctRing(-0.08, 0.63, 0.21, 0.10, 0.14), // tank taper into bucket seat
	}
	b.body.addLoft(fairingRings, true, true)

	// Sculpted side fairing winglets & glowing flank neon strips.
	for _, side := range []float64{-1, 1} {
		// Lower side aero fairing panel.
		b.body.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.23), Y: 0.44, Z: 0.44},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 0.94, Z: -0.34},
			math3d.Vec3{X: 0, Y: 0.34, Z: 0.94},
			0.055, 0.26, 0.66,
		)
		// Forward aero winglet blade.
		b.chassis.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.31), Y: 0.54, Z: 0.72},
			math3d.Vec3{X: 1, Y: float32(-side * 0.18), Z: 0},
			math3d.Vec3{X: float32(side * 0.18), Y: 1, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.14, 0.018, 0.22,
		)
		// Neon side fairing accent strip.
		b.neonPrimary.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.265), Y: 0.56, Z: 0.46},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 0.96, Z: -0.28},
			math3d.Vec3{X: 0, Y: 0.28, Z: 0.96},
			0.016, 0.024, 0.56,
		)
		// Underglow chassis neon bar.
		b.neonPrimary.addBox(side*0.16, 0.195, 0.08, 0.020, 0.018, 0.62)
	}

	// --- Tinted aero windscreen ---
	windscreenRings := [][]math3d.Vec3{
		mcybkArcRing(0.96, 0.74, 0.16, 0.06, 0.02),
		mcybkArcRing(0.76, 0.89, 0.19, 0.10, 0.02),
		mcybkArcRing(0.54, 1.00, 0.17, 0.09, 0.02),
		mcybkArcRing(0.36, 1.05, 0.12, 0.05, 0.018),
	}
	b.glass.addLoft(windscreenRings, true, true)

	// --- Twin recessed LED headlights ---
	for _, side := range []float64{-1, 1} {
		b.neonAccent.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.095), Y: 0.61, Z: 1.08},
			math3d.Vec3{X: 1, Y: 0, Z: float32(-side * 0.25)},
			math3d.Vec3{X: 0, Y: 0.96, Z: -0.28},
			math3d.Vec3{X: float32(side * 0.25), Y: 0.28, Z: 0.96},
			0.11, 0.042, 0.04,
		)
	}

	// --- Recessed digital dash ---
	b.chassis.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.89, Z: 0.52},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.78, Z: 0.62},
		math3d.Vec3{X: 0, Y: -0.62, Z: 0.78},
		0.22, 0.10, 0.05,
	)
	b.neonPrimary.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.895, Z: 0.495},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.78, Z: 0.62},
		math3d.Vec3{X: 0, Y: -0.62, Z: 0.78},
		0.18, 0.068, 0.014,
	)

	// --- Low-slung racing bucket seat & upswept tail cowl ---
	b.rubber.addBox(0, 0.59, -0.34, 0.28, 0.09, 0.46)
	b.rubber.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.69, Z: -0.58},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.82, Z: 0.57},
		math3d.Vec3{X: 0, Y: -0.57, Z: 0.82},
		0.25, 0.22, 0.08,
	)
	tailRings := [][]math3d.Vec3{
		mcybkOctRing(-0.46, 0.66, 0.20, 0.10, 0.10),
		mcybkOctRing(-0.76, 0.76, 0.17, 0.09, 0.08),
		mcybkOctRing(-1.08, 0.82, 0.11, 0.05, 0.05),
	}
	b.body.addLoft(tailRings, true, true)
	// Rear crimson LED taillight strip.
	b.neonPrimary.addBox(0, 0.82, -1.09, 0.18, 0.032, 0.032)

	// --- Twin swept chrome exhaust pipes ---
	for _, side := range []float64{-1, 1} {
		sx := float32(side)
		// Header pipe from engine to under-frame.
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.15, Y: 0.34, Z: 0.24},
			math3d.Vec3{X: sx * 0.22, Y: 0.24, Z: -0.18},
			0.026, 0.028, 10, true, true,
		)
		// Upswept megaphone muffler canister.
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.22, Y: 0.25, Z: -0.18},
			math3d.Vec3{X: sx * 0.25, Y: 0.52, Z: -0.92},
			0.032, 0.052, 12, true, true,
		)
		// Dark exhaust bore tip.
		b.chassis.addCylinder(
			math3d.Vec3{X: sx * 0.25, Y: 0.52, Z: -0.91},
			math3d.Vec3{X: sx * 0.255, Y: 0.535, Z: -0.96},
			0.042, 0.040, 12, true, true,
		)
		// Rear-set footpeg.
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.18, Y: 0.32, Z: -0.20},
			math3d.Vec3{X: sx * 0.30, Y: 0.32, Z: -0.20},
			0.015, 0.014, 8, true, true,
		)
	}

	// --- Side kickstand ---
	if kickstand {
		b.chrome.addCylinder(
			math3d.Vec3{X: -0.17, Y: 0.24, Z: -0.14},
			math3d.Vec3{X: -0.34, Y: 0.015, Z: -0.24},
			0.016, 0.014, 8, true, true,
		)
		b.chassis.addBox(-0.35, 0.012, -0.24, 0.07, 0.024, 0.09)
	}

	// --- Seed-driven micro-details (bolts & side vent slats) ---
	boltCount := 3 + b.rng.Intn(3)
	for i := 0; i < boltCount; i++ {
		bz := 0.26 + float64(i)*0.14
		by := 0.62 + b.rng.Float64()*0.06
		for _, side := range []float64{-1, 1} {
			b.chrome.addBox(side*0.26, by, bz, 0.014, 0.014, 0.014)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Lightcycle (Sleek Futuristic Hubless Neon Tron-Style Speeder)
// ---------------------------------------------------------------------------

func mcybkBuildLightcycle(b *mcybkBuilder, kickstand bool) {
	const (
		rearZ  = -0.88
		frontZ = 0.90
		wheelR = 0.36
		wheelW = 0.26
	)

	// --- Front & Rear Hubless Neon Wheels (completely hollow center) ---
	for _, wz := range []float64{rearZ, frontZ} {
		// Thick dark rubber outer tire ring.
		b.rubber.addHollowRingX(0, wheelR, wz, 0.245, wheelR, wheelW, 32, 0.04)
		// Inner machined chrome magnetic track ring.
		b.chrome.addHollowRingX(0, wheelR, wz, 0.215, 0.250, wheelW*0.80, 32, 0.01)
		// Dual glowing neon rim rings on both sides of the hollow wheel.
		for _, side := range []float64{-1, 1} {
			b.neonPrimary.addHollowRingX(side*(wheelW*0.43), wheelR, wz, 0.222, 0.262, 0.022, 32, 0.004)
		}
		// Sleek aerodynamic wheel shroud curving over top half of wheel.
		b.body.addArcShroudX(0, wheelR, wz, wheelR+0.018, wheelR+0.062, wheelW+0.05, -0.15, math.Pi+0.15, 20)
		// Neon trim arc along the wheel cowl edge.
		for _, side := range []float64{-1, 1} {
			b.neonPrimary.addArcShroudX(side*(wheelW*0.52+0.018), wheelR, wz, wheelR+0.024, wheelR+0.046, 0.016, 0.1, math.Pi-0.1, 18)
		}
	}

	// --- Continuous Sleek Monocoque Fuselage ---
	fuselageRings := [][]math3d.Vec3{
		mcybkOctRing(1.30, 0.44, 0.09, 0.04, 0.05),  // razor nose tip
		mcybkOctRing(0.95, 0.66, 0.22, 0.14, 0.16),  // front wheel arch bridge
		mcybkOctRing(0.45, 0.62, 0.30, 0.20, 0.24),  // wide mid-body intake
		mcybkOctRing(-0.05, 0.56, 0.28, 0.18, 0.24), // rider cockpit waist
		mcybkOctRing(-0.55, 0.62, 0.25, 0.16, 0.20), // rear haunch
		mcybkOctRing(-1.05, 0.68, 0.18, 0.11, 0.12), // rear wheel bridge
		mcybkOctRing(-1.32, 0.58, 0.08, 0.04, 0.05), // streamlined tail tip
	}
	b.body.addLoft(fuselageRings, true, true)

	// Underbelly dark structural keel connecting both wheel cradles.
	b.chassis.addBox(0, 0.24, 0.01, 0.30, 0.18, 1.32)
	// Internal magnetic drive rails gripping the hubless wheels from the fuselage.
	for _, side := range []float64{-1, 1} {
		b.chrome.addBox(side*0.165, 0.36, 0.58, 0.036, 0.14, 0.32)
		b.chrome.addBox(side*0.165, 0.36, -0.56, 0.036, 0.14, 0.32)
	}

	// --- Enclosed Tinted Canopy Fairing ---
	canopyRings := [][]math3d.Vec3{
		mcybkArcRing(0.86, 0.78, 0.14, 0.06, 0.025),
		mcybkArcRing(0.42, 0.94, 0.22, 0.14, 0.025),
		mcybkArcRing(-0.06, 0.98, 0.23, 0.15, 0.025),
		mcybkArcRing(-0.52, 0.88, 0.19, 0.11, 0.025),
		mcybkArcRing(-0.88, 0.74, 0.11, 0.05, 0.02),
	}
	b.glass.addLoft(canopyRings, true, true)
	// Sleek dorsal canopy spine rib.
	b.body.addBox(0, 0.99, -0.02, 0.05, 0.035, 1.25)

	// --- Illuminated Chassis Strips (full-length glowing side & dorsal ribbons) ---
	for _, side := range []float64{-1, 1} {
		// Upper flank neon ribbon.
		b.neonPrimary.addOrientedBox(
			math3d.Vec3{X: float32(side * 0.285), Y: 0.62, Z: 0.02},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 1, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.018, 0.026, 1.48,
		)
		// Lower sill neon strip.
		b.neonPrimary.addBox(side*0.21, 0.22, 0.02, 0.018, 0.022, 1.18)
		// Recessed knee-pad grip panels.
		b.rubber.addBox(side*0.24, 0.46, -0.08, 0.04, 0.16, 0.44)
	}
	// Dorsal neon centerline strip.
	b.neonPrimary.addBox(0, 1.012, -0.02, 0.018, 0.016, 1.18)

	// --- Streamlined Tail Fin & Light-Ribbon Rear ---
	b.body.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.84, Z: -1.06},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.82, Z: -0.57},
		math3d.Vec3{X: 0, Y: 0.57, Z: 0.82},
		0.036, 0.34, 0.42,
	)
	// Neon trailing edge on tail fin.
	b.neonPrimary.addOrientedBox(
		math3d.Vec3{X: 0, Y: 0.84, Z: -1.24},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.82, Z: -0.57},
		math3d.Vec3{X: 0, Y: 0.57, Z: 0.82},
		0.022, 0.32, 0.032,
	)

	// --- Flush LED Headlight Bar & Rear Jet-Ribbon Slit ---
	b.neonAccent.addBox(0, 0.50, 1.28, 0.20, 0.032, 0.04)
	b.neonAccent.addBox(0, 0.58, -1.32, 0.16, 0.036, 0.04)

	// --- Retractable Center Stabilizer Kickstand ---
	if kickstand {
		b.chrome.addCylinder(
			math3d.Vec3{X: -0.14, Y: 0.20, Z: -0.10},
			math3d.Vec3{X: -0.28, Y: 0.014, Z: -0.18},
			0.016, 0.014, 8, true, true,
		)
		b.chassis.addBox(-0.29, 0.012, -0.18, 0.08, 0.024, 0.11)
	}

	// --- Seed-driven illuminated energy vents along flanks ---
	ventCount := 3 + b.rng.Intn(3)
	for i := 0; i < ventCount; i++ {
		vz := -0.42 + float64(i)*0.22
		for _, side := range []float64{-1, 1} {
			b.chrome.addBox(side*0.26, 0.42, vz, 0.025, 0.07, 0.035)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Hover (Rugged Nomad Sci-Fi Repulsor Hoverbike)
// ---------------------------------------------------------------------------

func mcybkBuildHover(b *mcybkBuilder, kickstand bool) {
	// Hover deck baseline sits elevated above landing skids.
	const deckY = 0.46

	// --- Forward Twin Split Thruster Vanes ---
	for _, side := range []float64{-1, 1} {
		sx := side * 0.27
		vaneRings := [][]math3d.Vec3{
			mcybkVaneRing(sx*0.86, 1.26, deckY+0.02, 0.055, 0.045), // sharp forward tip
			mcybkVaneRing(sx*0.98, 0.94, deckY+0.04, 0.115, 0.095), // mid armored blade
			mcybkVaneRing(sx*1.02, 0.56, deckY+0.05, 0.135, 0.115), // rear vane root
			mcybkVaneRing(sx*0.85, 0.28, deckY+0.04, 0.125, 0.110), // junction into nose hull
		}
		b.body.addLoft(vaneRings, true, true)

		// Chrome inner stabilizer rail & bumper guard on each vane.
		b.chrome.addCylinder(
			math3d.Vec3{X: float32(sx * 0.72), Y: deckY + 0.02, Z: 1.18},
			math3d.Vec3{X: float32(sx * 0.76), Y: deckY + 0.05, Z: 0.34},
			0.020, 0.024, 10, true, true,
		)
		// Forward glowing neon vane edge strip.
		b.neonPrimary.addOrientedBox(
			math3d.Vec3{X: float32(sx * 1.16), Y: deckY + 0.05, Z: 0.78},
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 1, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.018, 0.024, 0.62,
		)
		// Armored twin forward LED headlights nestled inside the vane canyon.
		b.chassis.addBox(side*0.14, deckY+0.12, 0.42, 0.10, 0.08, 0.12)
		b.neonAccent.addBox(side*0.14, deckY+0.12, 0.485, 0.075, 0.05, 0.02)
	}
	// Cross-brace bridging the split vanes.
	b.chassis.addBox(0, deckY+0.02, 0.48, 0.42, 0.07, 0.18)

	// --- Armored Central Saddle Frame & Nomad Hull ---
	hullRings := [][]math3d.Vec3{
		mcybkOctRing(0.36, deckY+0.08, 0.24, 0.13, 0.14),
		mcybkOctRing(0.02, deckY+0.10, 0.31, 0.15, 0.16),
		mcybkOctRing(-0.38, deckY+0.12, 0.29, 0.14, 0.16),
		mcybkOctRing(-0.78, deckY+0.14, 0.24, 0.12, 0.12),
	}
	b.body.addLoft(hullRings, true, true)
	// Heavy under-chassis armored spine.
	b.chassis.addBox(0, deckY-0.06, -0.18, 0.40, 0.14, 1.12)

	// Exposed tubular nomad roll-bars & side utility saddlebags.
	for _, side := range []float64{-1, 1} {
		sx := float32(side)
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.30, Y: deckY + 0.04, Z: 0.28},
			math3d.Vec3{X: sx * 0.34, Y: deckY + 0.12, Z: -0.52},
			0.022, 0.022, 8, true, true,
		)
		// Rugged side utility cargo pack.
		b.chassis.addBox(side*0.33, deckY+0.10, -0.44, 0.12, 0.19, 0.34)
		// Footrest stirrups.
		b.chrome.addBox(side*0.29, deckY-0.06, -0.06, 0.14, 0.028, 0.12)
	}

	// --- Ergonomic Rider Saddle & Backrest ---
	b.rubber.addBox(0, deckY+0.26, -0.22, 0.30, 0.09, 0.52)
	b.rubber.addOrientedBox(
		math3d.Vec3{X: 0, Y: deckY + 0.39, Z: -0.48},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.84, Z: 0.54},
		math3d.Vec3{X: 0, Y: -0.54, Z: 0.84},
		0.28, 0.22, 0.09,
	)

	// --- Wide Nomad Handlebars, Handguards & Tinted Wind Deflector ---
	b.chassis.addCylinder(
		math3d.Vec3{X: 0, Y: deckY + 0.22, Z: 0.26},
		math3d.Vec3{X: 0, Y: deckY + 0.44, Z: 0.18},
		0.042, 0.036, 10, true, true,
	)
	for _, side := range []float64{-1, 1} {
		sx := float32(side)
		b.chrome.addCylinder(
			math3d.Vec3{X: 0, Y: deckY + 0.43, Z: 0.18},
			math3d.Vec3{X: sx * 0.46, Y: deckY + 0.45, Z: 0.08},
			0.018, 0.016, 10, true, true,
		)
		b.rubber.addCylinder(
			math3d.Vec3{X: sx * 0.32, Y: deckY + 0.442, Z: 0.11},
			math3d.Vec3{X: sx * 0.48, Y: deckY + 0.452, Z: 0.075},
			0.024, 0.024, 10, true, true,
		)
		// Armored handguard shield.
		b.body.addOrientedBox(
			math3d.Vec3{X: sx * 0.41, Y: deckY + 0.46, Z: 0.14},
			math3d.Vec3{X: 1, Y: 0, Z: float32(-side * 0.2)},
			math3d.Vec3{X: 0, Y: 1, Z: 0},
			math3d.Vec3{X: float32(side * 0.2), Y: 0, Z: 1},
			0.15, 0.08, 0.025,
		)
	}
	// Tinted forward wind deflector & glowing nomad nav dash.
	b.glass.addOrientedBox(
		math3d.Vec3{X: 0, Y: deckY + 0.50, Z: 0.27},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.72, Z: -0.69},
		math3d.Vec3{X: 0, Y: 0.69, Z: 0.72},
		0.30, 0.24, 0.022,
	)
	b.neonPrimary.addOrientedBox(
		math3d.Vec3{X: 0, Y: deckY + 0.46, Z: 0.21},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0.76, Z: 0.65},
		math3d.Vec3{X: 0, Y: -0.65, Z: 0.76},
		0.17, 0.075, 0.016,
	)

	// --- Rear Turbine Jet Nozzle & Stabilizer Fins ---
	// Outer armored turbine cowling.
	b.chassis.addCylinder(
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -0.58},
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -1.16},
		0.20, 0.165, 20, true, false,
	)
	// Brushed chrome vectoring exhaust nozzle ring.
	b.chrome.addCylinder(
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -1.04},
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -1.24},
		0.172, 0.145, 20, false, false,
	)
	// Glowing plasma jet afterburner core inside nozzle.
	b.neonAccent.addCylinder(
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -1.10},
		math3d.Vec3{X: 0, Y: deckY + 0.12, Z: -1.22},
		0.125, 0.115, 18, true, true,
	)
	// Twin side intake scoops & angled rear stabilizer fins.
	for _, side := range []float64{-1, 1} {
		sx := float32(side)
		b.chrome.addCylinder(
			math3d.Vec3{X: sx * 0.23, Y: deckY + 0.16, Z: -0.48},
			math3d.Vec3{X: sx * 0.20, Y: deckY + 0.14, Z: -0.92},
			0.075, 0.062, 12, true, true,
		)
		b.body.addOrientedBox(
			math3d.Vec3{X: sx * 0.30, Y: deckY + 0.28, Z: -0.92},
			math3d.Vec3{X: float32(0.76), Y: float32(-side * 0.65), Z: 0},
			math3d.Vec3{X: float32(side * 0.65), Y: 0.76, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			0.26, 0.024, 0.34,
		)
	}

	// --- Glowing Repulsor Underside Pads (2 front under vanes + 1 large rear) ---
	repulsors := []struct {
		x, z, r float64
	}{
		{-0.27, 0.74, 0.12},
		{0.27, 0.74, 0.12},
		{0.0, -0.34, 0.20},
	}
	for _, rp := range repulsors {
		padY := deckY - 0.11
		// Chrome emitter shroud ring.
		b.chrome.addDiscY(rp.x, padY, rp.z, rp.r*0.72, rp.r, 0.055, 18)
		// Dark recessed emitter plate.
		b.chassis.addDiscY(rp.x, padY+0.012, rp.z, 0, rp.r*0.74, 0.032, 18)
		// Glowing neon repulsor core & ring.
		b.neonPrimary.addDiscY(rp.x, padY-0.014, rp.z, 0, rp.r*0.64, 0.022, 18)
	}

	// --- Rugged Landing Skids (when kickstand=true) ---
	if kickstand {
		for _, side := range []float64{-1, 1} {
			sx := float32(side)
			// Horizontal skid runner resting on y = 0.
			b.chassis.addCylinder(
				math3d.Vec3{X: sx * 0.36, Y: 0.024, Z: 0.46},
				math3d.Vec3{X: sx * 0.36, Y: 0.024, Z: -0.64},
				0.024, 0.024, 10, true, true,
			)
			// Front & rear angled support struts.
			b.chrome.addCylinder(
				math3d.Vec3{X: sx * 0.36, Y: 0.024, Z: 0.28},
				math3d.Vec3{X: sx * 0.22, Y: deckY - 0.08, Z: 0.20},
				0.018, 0.018, 8, true, true,
			)
			b.chrome.addCylinder(
				math3d.Vec3{X: sx * 0.36, Y: 0.024, Z: -0.46},
				math3d.Vec3{X: sx * 0.22, Y: deckY - 0.08, Z: -0.40},
				0.018, 0.018, 8, true, true,
			)
		}
	}

	// --- Seed-driven armor rivets & cooling louvers ---
	louverCount := 3 + b.rng.Intn(3)
	for i := 0; i < louverCount; i++ {
		lz := -0.05 - float64(i)*0.12
		for _, side := range []float64{-1, 1} {
			b.chrome.addBox(side*0.285, deckY+0.12, lz, 0.020, 0.045, 0.024)
		}
	}
}

// ---------------------------------------------------------------------------
// Scaling, grounding & low-level mesh primitives
// ---------------------------------------------------------------------------

func (b *mcybkBuilder) fitAndGround(targetW, targetH, targetD float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if targetW > 0 && curW > 1e-6 {
		sx = targetW / curW
	}
	if targetH > 0 && curH > 1e-6 {
		sy = targetH / curH
	}
	if targetD > 0 && curD > 1e-6 {
		sz = targetD / curD
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
		}
		if nonUniform {
			invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
			for i := range sub.normals {
				n := sub.normals[i]
				sub.normals[i] = mcybkNorm3(math3d.Vec3{
					X: float32(float64(n.X) * invX),
					Y: float32(float64(n.Y) * invY),
					Z: float32(float64(n.Z) * invZ),
				})
			}
		}
	}
}

func (s *mcybkSubmesh) addTri(a, b, c math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mcybkCross3(ab, ac)
	l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if l < 1e-10 {
		return
	}
	inv := float32(1.0 / l)
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	base := uint32(len(s.positions))
	s.positions = append(s.positions, a, b, c)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, mcybkProjectUV(a, n), mcybkProjectUV(b, n), mcybkProjectUV(c, n))
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mcybkSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	s.addTri(a, b, c)
	s.addTri(a, c, d)
}

func mcybkProjectUV(p, n math3d.Vec3) math3d.Vec2 {
	ax := math.Abs(float64(n.X))
	ay := math.Abs(float64(n.Y))
	az := math.Abs(float64(n.Z))
	switch {
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: p.Z, Y: p.Y}
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: p.X, Y: p.Z}
	default:
		return math3d.Vec2{X: p.X, Y: p.Y}
	}
}

func (s *mcybkSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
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

	s.addQuad(p001, p101, p111, p011) // +Z
	s.addQuad(p100, p000, p010, p110) // -Z
	s.addQuad(p101, p100, p110, p111) // +X
	s.addQuad(p000, p001, p011, p010) // -X
	s.addQuad(p011, p111, p110, p010) // +Y
	s.addQuad(p000, p100, p101, p001) // -Y
}

func (s *mcybkSubmesh) addOrientedBox(center, right, up, forward math3d.Vec3, sx, sy, sz float64) {
	r := mcybkNorm3(right)
	u := mcybkNorm3(up)
	f := mcybkNorm3(forward)
	// Re-orthogonalize basis to keep right-handed outward winding.
	f = mcybkNorm3(mcybkCross3(r, u))
	u = mcybkNorm3(mcybkCross3(f, r))

	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	pt := func(rx, uy, fz float32) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + r.X*rx + u.X*uy + f.X*fz,
			Y: center.Y + r.Y*rx + u.Y*uy + f.Y*fz,
			Z: center.Z + r.Z*rx + u.Z*uy + f.Z*fz,
		}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

func (s *mcybkSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	axisLen := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if axisLen < 1e-8 {
		return
	}
	w := math3d.Vec3{X: axis.X / float32(axisLen), Y: axis.Y / float32(axisLen), Z: axis.Z / float32(axisLen)}
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(w.Y)) > 0.9 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mcybkNorm3(mcybkCross3(ref, w))
	v := mcybkNorm3(mcybkCross3(w, u))

	ring0 := make([]math3d.Vec3, sides)
	ring1 := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2 * math.Pi / float64(sides)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		ring0[i] = math3d.Vec3{
			X: p0.X + float32(r0)*(u.X*ca+v.X*sa),
			Y: p0.Y + float32(r0)*(u.Y*ca+v.Y*sa),
			Z: p0.Z + float32(r0)*(u.Z*ca+v.Z*sa),
		}
		ring1[i] = math3d.Vec3{
			X: p1.X + float32(r1)*(u.X*ca+v.X*sa),
			Y: p1.Y + float32(r1)*(u.Y*ca+v.Y*sa),
			Z: p1.Z + float32(r1)*(u.Z*ca+v.Z*sa),
		}
	}
	for i := 0; i < sides; i++ {
		in := (i + 1) % sides
		s.addQuad(ring0[i], ring0[in], ring1[in], ring1[i])
		if cap0 {
			s.addTri(p0, ring0[in], ring0[i])
		}
		if cap1 {
			s.addTri(p1, ring1[i], ring1[in])
		}
	}
}

// addHollowRingX creates a beveled hollow wheel/tire/rim ring centered at (cx,cy,cz)
// rotating around the X axis (rolling in the YZ plane).
func (s *mcybkSubmesh) addHollowRingX(cx, cy, cz, innerR, outerR, width float64, segs int, bevel float64) {
	if segs < 8 || outerR <= innerR || width <= 0 {
		return
	}
	hw := width * 0.5
	if bevel > hw*0.6 {
		bevel = hw * 0.6
	}
	if bevel > (outerR-innerR)*0.45 {
		bevel = (outerR - innerR) * 0.45
	}

	// Cross-section profile in (xOffset, radius) ordered CCW around the ring core.
	type profPt struct{ dx, r float64 }
	prof := []profPt{
		{-hw, innerR},
		{hw, innerR},
		{hw, outerR - bevel},
		{hw - bevel, outerR},
		{-(hw - bevel), outerR},
		{-hw, outerR - bevel},
	}
	pn := len(prof)

	pt := func(i, j int) math3d.Vec3 {
		ang := float64(i%segs) * 2 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := prof[j%pn]
		return math3d.Vec3{
			X: float32(cx + p.dx),
			Y: float32(cy + p.r*ca),
			Z: float32(cz + p.r*sa),
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < pn; j++ {
			a := pt(i, j)
			b := pt(i, j+1)
			c := pt(i+1, j+1)
			d := pt(i+1, j)
			s.addQuad(a, b, c, d)
		}
	}
}

// addArcShroudX creates a curved fender/cowl spanning [startAngle, endAngle] around the X axis
// where angle=0 is +Z, angle=pi/2 is +Y, angle=pi is -Z.
func (s *mcybkSubmesh) addArcShroudX(cx, cy, cz, innerR, outerR, width, startAng, endAng float64, segs int) {
	if segs < 2 || outerR <= innerR || width <= 0 {
		return
	}
	hw := width * 0.5
	ring := func(t float64) [4]math3d.Vec3 {
		ang := startAng + (endAng-startAng)*t
		sy, czOff := math.Sin(ang), math.Cos(ang)
		return [4]math3d.Vec3{
			{X: float32(cx - hw), Y: float32(cy + innerR*sy), Z: float32(cz + innerR*czOff)},
			{X: float32(cx + hw), Y: float32(cy + innerR*sy), Z: float32(cz + innerR*czOff)},
			{X: float32(cx + hw), Y: float32(cy + outerR*sy), Z: float32(cz + outerR*czOff)},
			{X: float32(cx - hw), Y: float32(cy + outerR*sy), Z: float32(cz + outerR*czOff)},
		}
	}
	prev := ring(0)
	// Start cap.
	s.addQuad(prev[0], prev[1], prev[2], prev[3])
	for i := 1; i <= segs; i++ {
		curr := ring(float64(i) / float64(segs))
		for j := 0; j < 4; j++ {
			jn := (j + 1) % 4
			s.addQuad(prev[j], curr[j], curr[jn], prev[jn])
		}
		prev = curr
	}
	// End cap.
	s.addQuad(prev[0], prev[3], prev[2], prev[1])
}

// addDiscY creates a horizontal ring or solid cylinder (when innerR <= 0) around the Y axis.
func (s *mcybkSubmesh) addDiscY(cx, cy, cz, innerR, outerR, height float64, segs int) {
	if segs < 6 || outerR <= 0 || height <= 0 {
		return
	}
	hy := height * 0.5
	if innerR <= 1e-6 {
		s.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(cy - hy), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(cy + hy), Z: float32(cz)},
			outerR, outerR, segs, true, true,
		)
		return
	}
	pt := func(i int, r, dy float64) math3d.Vec3 {
		ang := float64(i%segs) * 2 * math.Pi / float64(segs)
		return math3d.Vec3{
			X: float32(cx + r*math.Cos(ang)),
			Y: float32(cy + dy),
			Z: float32(cz + r*math.Sin(ang)),
		}
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		// Outer wall.
		s.addQuad(pt(i, outerR, -hy), pt(i, outerR, hy), pt(in, outerR, hy), pt(in, outerR, -hy))
		// Inner wall.
		s.addQuad(pt(i, innerR, -hy), pt(in, innerR, -hy), pt(in, innerR, hy), pt(i, innerR, hy))
		// Top ring.
		s.addQuad(pt(i, outerR, hy), pt(i, innerR, hy), pt(in, innerR, hy), pt(in, outerR, hy))
		// Bottom ring.
		s.addQuad(pt(i, outerR, -hy), pt(in, outerR, -hy), pt(in, innerR, -hy), pt(i, innerR, -hy))
	}
}

// addLoft connects sequential closed cross-section rings (same vertex count, ordered CCW in XY looking from +Z).
func (s *mcybkSubmesh) addLoft(rings [][]math3d.Vec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}
	for r := 0; r < len(rings)-1; r++ {
		r0, r1 := rings[r], rings[r+1]
		if len(r0) != n || len(r1) != n {
			continue
		}
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addQuad(r0[i], r1[i], r1[in], r0[in])
		}
	}
	if capStart {
		c := mcybkRingCenter(rings[0])
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addTri(c, rings[0][i], rings[0][in])
		}
	}
	if capEnd {
		last := rings[len(rings)-1]
		c := mcybkRingCenter(last)
		for i := 0; i < n; i++ {
			in := (i + 1) % n
			s.addTri(c, last[in], last[i])
		}
	}
}

func mcybkRingCenter(ring []math3d.Vec3) math3d.Vec3 {
	var sx, sy, sz float64
	for _, p := range ring {
		sx += float64(p.X)
		sy += float64(p.Y)
		sz += float64(p.Z)
	}
	inv := 1.0 / float64(len(ring))
	return math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
}

// mcybkOctRing builds an 8-point faceted octagonal cross-section at longitudinal coordinate z.
func mcybkOctRing(z, cy, halfW, upH, downH float64) []math3d.Vec3 {
	return []math3d.Vec3{
		{X: float32(halfW * 0.55), Y: float32(cy + upH), Z: float32(z)},
		{X: float32(-halfW * 0.55), Y: float32(cy + upH), Z: float32(z)},
		{X: float32(-halfW), Y: float32(cy + upH*0.35), Z: float32(z)},
		{X: float32(-halfW * 0.90), Y: float32(cy - downH*0.55), Z: float32(z)},
		{X: float32(-halfW * 0.45), Y: float32(cy - downH), Z: float32(z)},
		{X: float32(halfW * 0.45), Y: float32(cy - downH), Z: float32(z)},
		{X: float32(halfW * 0.90), Y: float32(cy - downH*0.55), Z: float32(z)},
		{X: float32(halfW), Y: float32(cy + upH*0.35), Z: float32(z)},
	}
}

// mcybkArcRing builds an 8-point thin arched canopy/windscreen cross-section at longitudinal coordinate z.
func mcybkArcRing(z, baseY, halfW, archH, thick float64) []math3d.Vec3 {
	return []math3d.Vec3{
		{X: float32(halfW * 0.45), Y: float32(baseY + archH), Z: float32(z)},
		{X: float32(-halfW * 0.45), Y: float32(baseY + archH), Z: float32(z)},
		{X: float32(-halfW), Y: float32(baseY + thick), Z: float32(z)},
		{X: float32(-halfW), Y: float32(baseY), Z: float32(z)},
		{X: float32(-halfW * 0.45), Y: float32(baseY + archH - thick), Z: float32(z)},
		{X: float32(halfW * 0.45), Y: float32(baseY + archH - thick), Z: float32(z)},
		{X: float32(halfW), Y: float32(baseY), Z: float32(z)},
		{X: float32(halfW), Y: float32(baseY + thick), Z: float32(z)},
	}
}

// mcybkVaneRing builds a 6-point faceted armored thruster vane cross-section centered at (cx, cy, z).
func mcybkVaneRing(cx, z, cy, halfW, halfH float64) []math3d.Vec3 {
	return []math3d.Vec3{
		{X: float32(cx + halfW*0.50), Y: float32(cy + halfH), Z: float32(z)},
		{X: float32(cx - halfW*0.50), Y: float32(cy + halfH), Z: float32(z)},
		{X: float32(cx - halfW), Y: float32(cy), Z: float32(z)},
		{X: float32(cx - halfW*0.55), Y: float32(cy - halfH), Z: float32(z)},
		{X: float32(cx + halfW*0.55), Y: float32(cy - halfH), Z: float32(z)},
		{X: float32(cx + halfW), Y: float32(cy), Z: float32(z)},
	}
}

func mcybkCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mcybkNorm3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-10 {
		return math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mcybkRound4(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mcybkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mcybkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcyberbike-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
