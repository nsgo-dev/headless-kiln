package meshgo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgdlfDefaultStyle  = "alpine"
	mgdlfDefaultWidth  = 2.2
	mgdlfDefaultDepth  = 2.0
	mgdlfDefaultHeight = 4.4
	mgdlfDefaultSeed   = int64(1)

	mgdlfMinSpan   = 0.8
	mgdlfMaxSpan   = 8.0
	mgdlfMinHeight = 1.5
	mgdlfMaxHeight = 10.0
)

var MeshgondolaliftCommand = &clikit.Command{
	Name:    "meshgondolalift",
	Summary: "Generate procedural aerial gondola lift cabin GLBs (alpine, egg, urban, red-alpine, tramway, vintage, scifi)",
	Define:  mgdlfDefine,
}

type mgdlfOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	open   bool
	lit    bool
	seed   int64
}

type mgdlfReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgdlfResult struct {
	clikit.Result
	mgdlfReport
}

func mgdlfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
		cable   mgondFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgdlfDefaultStyle, "gondola cabin `style`: alpine, egg, or urban, or red-alpine, tramway, vintage, or scifi for the Alpine cable car, sky tram, vintage ropeway car and sci-fi sky pod hung from a haul rope, which keep their own size unless -width, -depth or -height is set, take -height as the cabin's height without the hanger and take -hanger-height, -cable-length, -seats, -segments and the color flags instead of -open and -lit")
	fs.Float64Var(&width, "width", mgdlfDefaultWidth, "overall cabin `width` along X in meters (0.8..8.0)")
	fs.Float64Var(&depth, "depth", mgdlfDefaultDepth, "overall cabin `depth` along Z in meters (0.8..8.0)")
	fs.Float64Var(&height, "height", mgdlfDefaultHeight, "overall cabin and hanger `height` along Y in meters (1.5..10.0)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: slide bi-parting cabin doors open")
	fs.BoolVar(&lit, "lit", false, "illuminate interior dome light and exterior marker LEDs")
	fs.Int64Var(&seed, "seed", mgdlfDefaultSeed, "deterministic PRNG `seed` for interior strap and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	cable.define(fs, "red-alpine, tramway, vintage or scifi", true)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gondolalift takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gondolalift needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if preset, ok := mgondLiftStyles[styleNorm]; ok {
			for _, name := range []string{"open", "lit"} {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, styleNorm)
				}
			}
			return mgondRun(a, mgondArgs{
				style: styleNorm, preset: preset, command: "meshgondolalift", lengthFlag: "width", widthFlag: "depth",
				length: mgondPick(set, "width", width), width: mgondPick(set, "depth", depth), height: mgondPick(set, "height", height),
				seed: seed, out: outPath, asJSON: asJSON, flags: cable,
			})
		}
		if !mgdlfValidStyle(styleNorm) {
			return clikit.Usagef("-style must be alpine, egg, urban, red-alpine, tramway, vintage, or scifi, got %q", style)
		}
		for _, name := range append(mgondCableOnly, mgondShared...) {
			if set[name] {
				return clikit.Usagef("-%s applies to -style red-alpine, tramway, vintage, or scifi only", name)
			}
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mgdlfMinSpan || width > mgdlfMaxSpan {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mgdlfMinSpan, mgdlfMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mgdlfMinSpan || depth > mgdlfMaxSpan {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mgdlfMinSpan, mgdlfMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mgdlfMinHeight || height > mgdlfMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mgdlfMinHeight, mgdlfMaxHeight, height)
		}

		opts := mgdlfOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			open:   open,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mgdlfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgdlfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgondolalift"},
			mgdlfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgdlfValidStyle(s string) bool {
	switch s {
	case "alpine", "egg", "urban":
		return true
	default:
		return false
	}
}

func mgdlfResolveOptions(opts mgdlfOptions) mgdlfOptions {
	if opts.style == "" {
		opts.style = mgdlfDefaultStyle
	}
	if opts.width <= 0 {
		opts.width = mgdlfDefaultWidth
	}
	if opts.depth <= 0 {
		opts.depth = mgdlfDefaultDepth
	}
	if opts.height <= 0 {
		opts.height = mgdlfDefaultHeight
	}
	return opts
}

type mgdlfPalette struct {
	shell  scenemodel.Material
	trim   scenemodel.Material
	glass  scenemodel.Material
	rubber scenemodel.Material
	steel  scenemodel.Material
	rack   scenemodel.Material
	seat   scenemodel.Material
	light  scenemodel.Material
}

func mgdlfMaterialsForStyle(style string, lit bool) mgdlfPalette {
	var lightMat scenemodel.Material
	switch style {
	case "urban":
		if lit {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_led_route_lit",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.92, Z: 0.72, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.20, Y: 1.85, Z: 0.85},
			}
		} else {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_led_route_off",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.24, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.10,
			}
		}
		return mgdlfPalette{
			shell: scenemodel.Material{
				Name:      "gondolalift_urban_cobalt",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.28, Z: 0.56, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.42,
			},
			trim: scenemodel.Material{
				Name:      "gondolalift_urban_silver",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.82,
			},
			glass: scenemodel.Material{
				Name:      "gondolalift_urban_tinted_glass",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.20, W: 0.62},
				Roughness: 0.08,
				Metallic:  0.16,
			},
			rubber: scenemodel.Material{
				Name:      "gondolalift_rubber_seal",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
			steel: scenemodel.Material{
				Name:      "gondolalift_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.63, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.88,
			},
			rack: scenemodel.Material{
				Name:      "gondolalift_solar_and_stainless",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.30, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.48,
			},
			seat: scenemodel.Material{
				Name:      "gondolalift_commuter_bench",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.31, W: 1.0},
				Roughness: 0.76,
				Metallic:  0.04,
			},
			light: lightMat,
		}

	case "egg":
		if lit {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_vintage_lamp_lit",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.62, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: 2.35, Y: 1.70, Z: 0.68},
			}
		} else {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_vintage_lamp_off",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.62, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.05,
			}
		}
		return mgdlfPalette{
			shell: scenemodel.Material{
				Name:        "gondolalift_swiss_yellow",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.10, W: 1.0},
				Roughness:   0.24,
				Metallic:    0.22,
			},
			trim: scenemodel.Material{
				Name:      "gondolalift_swiss_red_stripe",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.12, Z: 0.12, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.24,
			},
			glass: scenemodel.Material{
				Name:        "gondolalift_plexiglass",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.16, Y: 0.24, Z: 0.29, W: 0.56},
				Roughness:   0.10,
				Metallic:    0.12,
			},
			rubber: scenemodel.Material{
				Name:      "gondolalift_rubber_gasket",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			steel: scenemodel.Material{
				Name:      "gondolalift_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.60, Z: 0.62, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.88,
			},
			rack: scenemodel.Material{
				Name:      "gondolalift_stainless_holster",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
			seat: scenemodel.Material{
				Name:      "gondolalift_timber_slat_bench",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.28, Z: 0.15, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.04,
			},
			light: lightMat,
		}

	default: // alpine
		if lit {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_cabin_light_lit",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.93, Z: 0.76, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: 2.40, Y: 1.92, Z: 1.05},
			}
		} else {
			lightMat = scenemodel.Material{
				Name:      "gondolalift_cabin_light_off",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.68, Z: 0.70, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.06,
			}
		}
		return mgdlfPalette{
			shell: scenemodel.Material{
				Name:      "gondolalift_alpine_red",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.10, Z: 0.12, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.34,
			},
			trim: scenemodel.Material{
				Name:      "gondolalift_brushed_aluminum",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.84,
			},
			glass: scenemodel.Material{
				Name:      "gondolalift_panoramic_polycarbonate",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.18, Z: 0.25, W: 0.58},
				Roughness: 0.08,
				Metallic:  0.14,
			},
			rubber: scenemodel.Material{
				Name:      "gondolalift_rubber_bumper",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			steel: scenemodel.Material{
				Name:      "gondolalift_galvanized_steel",
				BaseColor: math3d.Vec4{X: 0.55, Y: 0.58, Z: 0.62, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.90,
			},
			rack: scenemodel.Material{
				Name:      "gondolalift_stainless_skirack",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.81, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.94,
			},
			seat: scenemodel.Material{
				Name:      "gondolalift_padded_bench",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.04,
			},
			light: lightMat,
		}
	}
}

type mgdlfBuilder struct {
	shell  *mgdlfSubmesh
	trim   *mgdlfSubmesh
	glass  *mgdlfSubmesh
	rubber *mgdlfSubmesh
	steel  *mgdlfSubmesh
	rack   *mgdlfSubmesh
	seat   *mgdlfSubmesh
	light  *mgdlfSubmesh
	rng    *rand.Rand
}

func mgdlfNewBuilder(seed int64) *mgdlfBuilder {
	return &mgdlfBuilder{
		shell:  &mgdlfSubmesh{},
		trim:   &mgdlfSubmesh{},
		glass:  &mgdlfSubmesh{},
		rubber: &mgdlfSubmesh{},
		steel:  &mgdlfSubmesh{},
		rack:   &mgdlfSubmesh{},
		seat:   &mgdlfSubmesh{},
		light:  &mgdlfSubmesh{},
		rng:    rand.New(rand.NewSource(seed)),
	}
}

func mgdlfBuildScene(opts mgdlfOptions) (*scenemodel.Built, mgdlfReport, error) {
	cfg := mgdlfResolveOptions(opts)
	b := mgdlfNewBuilder(cfg.seed)

	// Build each style in a canonical unit frame matching default dimensions,
	// then scale cleanly to target width/depth/height while keeping normals unit-length.
	const (
		canonW = mgdlfDefaultWidth
		canonD = mgdlfDefaultDepth
		canonH = mgdlfDefaultHeight
	)

	switch cfg.style {
	case "alpine":
		b.buildAlpine(canonW, canonD, canonH, cfg.open)
	case "egg":
		b.buildEgg(canonW, canonD, canonH, cfg.open)
	case "urban":
		b.buildUrban(canonW, canonD, canonH, cfg.open)
	default:
		return nil, mgdlfReport{}, fmt.Errorf("gen mesh gondolalift: unsupported style %q", cfg.style)
	}

	pal := mgdlfMaterialsForStyle(cfg.style, cfg.lit)
	type mgdlfGroup struct {
		mesh *mgdlfSubmesh
		mat  scenemodel.Material
	}
	groups := []mgdlfGroup{
		{b.shell, pal.shell},
		{b.trim, pal.trim},
		{b.glass, pal.glass},
		{b.rubber, pal.rubber},
		{b.steel, pal.steel},
		{b.rack, pal.rack},
		{b.seat, pal.seat},
		{b.light, pal.light},
	}

	sx := cfg.width / canonW
	sy := cfg.height / canonH
	sz := cfg.depth / canonD
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			p := g.mesh.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			g.mesh.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := g.mesh.normals[i]
			nv := mgdlfVec3{
				x: float64(n.X) * invSX,
				y: float64(n.Y) * invSY,
				z: float64(n.Z) * invSZ,
			}.norm()
			g.mesh.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
		}
	}

	// Ground cleanly on y = 0.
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
	node := scene3d.NewNode("gondolalift")
	if err := root.AddChild(node); err != nil {
		return nil, mgdlfReport{}, fmt.Errorf("gen mesh gondolalift: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gondolalift": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gondolalift",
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

	rep := mgdlfReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Open:      cfg.open,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgdlfCleanVec3(bMin),
		BoundsMax: mgdlfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgdlfWriteGLB(outPath string, opts mgdlfOptions) (mgdlfReport, error) {
	built, rep, err := mgdlfBuildScene(opts)
	if err != nil {
		return mgdlfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgdlfReport{}, fmt.Errorf("gen mesh gondolalift: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgdlfReport{}, fmt.Errorf("gen mesh gondolalift: mkdir: %w", err)
	}
	if err := mgdlfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgdlfReport{}, fmt.Errorf("gen mesh gondolalift: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgdlfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgondolalift-*.tmp")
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

func mgdlfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

// ============================================================================
// Style 1: Alpine — 8-Passenger Octagonal Panoramic Ski-Resort Gondola Cabin
// ============================================================================

func (b *mgdlfBuilder) buildAlpine(w, d, h float64, open bool) {
	halfW := w * 0.44
	halfD := d * 0.44
	chamfer := math.Min(halfW, halfD) * 0.28

	// 1. Grounded rubber bottom skids and chassis bumper frame (y = 0.00..0.11).
	for _, sx := range []float64{-1, 1} {
		b.rubber.addBox(mgdlfVec3{sx * (halfW * 0.62), 0.035, 0}, mgdlfVec3{0.07, 0.035, halfD * 0.82})
		// Skid end bevel pads.
		for _, sz := range []float64{-1, 1} {
			b.rubber.addBox(mgdlfVec3{sx * (halfW * 0.62), 0.055, sz * (halfD * 0.85)}, mgdlfVec3{0.065, 0.025, 0.04})
		}
	}
	// Heavy under-floor chassis plate and rubber floor mat.
	b.steel.addOctagonSlab(0.07, 0.14, halfW*0.97, halfD*0.97, chamfer*0.95)
	b.rubber.addOctagonSlab(0.14, 0.17, halfW*0.90, halfD*0.90, chamfer*0.90)

	// Wrap-around dark rubber lower corner bumpers.
	b.addOctagonPerimeterBand(b.rubber, 0.11, 0.22, halfW*1.02, halfD*1.02, chamfer*1.02, 0.045, false)

	// 2. Lower powder-coated aluminum octagonal cabin hull (y = 0.17..0.96).
	// Solid side, rear, and chamfered corner lower panels (leaving +Z front doorway open for sliding doors).
	const (
		floorY  = 0.17
		waistY  = 0.96
		headerY = 2.04
		roofY   = 2.34
		wallT   = 0.065
	)

	// Front doorway opening width along X.
	doorHalfW := halfW - chamfer - 0.08
	if doorHalfW < 0.36 {
		doorHalfW = 0.36
	}

	// Build lower hull walls on 7 of 8 octagonal faces (skip +Z door face, add jamb pillars instead).
	b.addOctagonWallSegments(b.shell, floorY, waistY, halfW, halfD, chamfer, wallT, true)
	// Silver brushed-aluminum accent beltline band around the waist.
	b.addOctagonPerimeterBand(b.trim, waistY-0.045, waistY+0.025, halfW*1.012, halfD*1.012, chamfer*1.012, 0.028, true)
	// Lower sill step at +Z doorway.
	b.trim.addBox(mgdlfVec3{0, floorY + 0.012, halfD - 0.02}, mgdlfVec3{doorHalfW + 0.04, 0.018, 0.055})

	// 3. Panoramic tinted polycarbonate glazing (y = 0.96..2.04) and corner mullions.
	b.addOctagonWallSegments(b.glass, waistY+0.025, headerY-0.03, halfW*0.985, halfD*0.985, chamfer*0.985, 0.024, true)
	// Dark rubber window seals at waist and header.
	b.addOctagonPerimeterBand(b.rubber, waistY+0.015, waistY+0.045, halfW*0.995, halfD*0.995, chamfer*0.995, 0.030, true)
	b.addOctagonPerimeterBand(b.rubber, headerY-0.05, headerY-0.015, halfW*0.995, halfD*0.995, chamfer*0.995, 0.030, true)

	// 8 vertical structural corner mullions connecting floor to roof.
	octPts := mgdlfOctagonCorners(halfW, halfD, chamfer)
	for _, pt := range octPts {
		b.trim.addPrism(
			mgdlfVec3{pt.x, floorY, pt.z},
			mgdlfVec3{pt.x, headerY + 0.02, pt.z},
			0.036, 0.032, 6, 0, true, true,
		)
		// Rubber outer bumper guard on each lower corner.
		b.rubber.addPrism(
			mgdlfVec3{pt.x * 1.02, floorY + 0.02, pt.z * 1.02},
			mgdlfVec3{pt.x * 1.02, waistY - 0.02, pt.z * 1.02},
			0.026, 0.024, 6, 0, true, true,
		)
	}

	// Front doorway side jambs and upper sliding track hood on +Z.
	for _, sx := range []float64{-1, 1} {
		b.trim.addBox(mgdlfVec3{sx * (doorHalfW + 0.035), (floorY + headerY) * 0.5, halfD - 0.01}, mgdlfVec3{0.035, (headerY - floorY) * 0.5, 0.042})
	}
	b.trim.addBox(mgdlfVec3{0, headerY + 0.02, halfD + 0.035}, mgdlfVec3{halfW * 0.92, 0.042, 0.048})

	// 4. Bi-parting sliding doors on +Z (slide outward along X when -open is true).
	b.addBiPartingDoors(doorHalfW, floorY+0.03, waistY, headerY-0.03, halfD+0.028, open, 0.034)

	// 5. Aerodynamic beveled roof cowling (y = 2.04..2.34) with vents and marker LEDs.
	b.shell.addOctagonTaper(headerY, headerY+0.18, halfW*1.01, halfD*1.01, chamfer*1.01, halfW*0.88, halfD*0.88, chamfer*0.88)
	b.trim.addOctagonTaper(headerY+0.18, roofY, halfW*0.88, halfD*0.88, chamfer*0.88, halfW*0.64, halfD*0.64, chamfer*0.64)

	// Exterior LED marker lights on front (+Z) and rear (-Z) roof eaves.
	for _, sz := range []float64{-1, 1} {
		b.rubber.addBox(mgdlfVec3{0, headerY + 0.09, sz * (halfD * 0.96)}, mgdlfVec3{0.20, 0.034, 0.024})
		b.light.addBox(mgdlfVec3{0, headerY + 0.09, sz * (halfD * 0.975)}, mgdlfVec3{0.17, 0.022, 0.016})
	}

	// 6. Exterior stainless-steel side ski/snowboard quiver baskets on -X and +X flanks.
	for _, sx := range []float64{-1, 1} {
		for _, zOff := range []float64{-0.26, 0.26} {
			b.addSkiQuiver(sx*(halfW+0.09), 0.34, zOff, sx)
		}
	}

	// 7. Interior twin facing bench seats, overhead grab-rail loop, hanging straps, and ceiling dome light.
	for _, sx := range []float64{-1, 1} {
		benchX := sx * (halfW - 0.24)
		// Seat cushion and backrest.
		b.seat.addBox(mgdlfVec3{benchX, floorY + 0.42, -0.04}, mgdlfVec3{0.18, 0.042, halfD * 0.62})
		b.seat.addBox(mgdlfVec3{sx * (halfW - 0.09), floorY + 0.66, -0.04}, mgdlfVec3{0.038, 0.18, halfD * 0.60})
		// Stainless under-bench support legs.
		for _, sz := range []float64{-0.42, 0.34} {
			b.steel.addPrism(mgdlfVec3{benchX, floorY, sz}, mgdlfVec3{benchX, floorY + 0.38, sz}, 0.018, 0.018, 8, 0, true, true)
		}
	}
	// Rear bench along -Z for 8-passenger wrap-around seating.
	b.seat.addBox(mgdlfVec3{0, floorY + 0.42, -(halfD - 0.22)}, mgdlfVec3{halfW * 0.50, 0.042, 0.16})
	b.seat.addBox(mgdlfVec3{0, floorY + 0.66, -(halfD - 0.09)}, mgdlfVec3{halfW * 0.48, 0.18, 0.035})

	// Overhead interior grab rail ring and deterministic hanging grab straps.
	railY := headerY - 0.12
	b.steel.addTorus(mgdlfVec3{0, railY, 0}, mgdlfVec3{0, 1, 0}, 0.36, 0.016, 20, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		sx := math.Cos(ang) * 0.36
		sz := math.Sin(ang) * 0.36
		b.steel.addPrism(mgdlfVec3{sx, railY, sz}, mgdlfVec3{sx, headerY + 0.02, sz}, 0.012, 0.012, 8, 0, true, true)
		// Hanging strap with slight seed-driven swing.
		swing := (b.rng.Float64()*2.0 - 1.0) * 0.025
		b.rubber.addBox(mgdlfVec3{sx + swing, railY - 0.10, sz}, mgdlfVec3{0.012, 0.085, 0.022})
		b.rack.addTorus(mgdlfVec3{sx + swing*1.4, railY - 0.21, sz}, mgdlfVec3{0, 0, 1}, 0.036, 0.009, 12, 6)
	}

	// Interior warm ceiling dome light.
	b.trim.addPrism(mgdlfVec3{0, headerY - 0.01, 0}, mgdlfVec3{0, headerY + 0.04, 0}, 0.22, 0.20, 16, 0, true, true)
	b.light.addSphere(mgdlfVec3{0, headerY - 0.02, 0}, 0.16, 0.055, 0.16, 8, 16)

	// 8. Curved galvanized-steel overhead suspension hanger arm and detachable cable grip (y = 2.34..4.40).
	b.addCurvedHangerArm(roofY-0.02, h-0.36, halfD*1.12, 0.055)
	b.addDetachableCableGrip(h-0.36, 0.88, false)
}

// ============================================================================
// Style 2: Egg — Retro 1970s Swiss Rounded Egg-Shaped 4-Person Ski Gondola
// ============================================================================

func (b *mgdlfBuilder) buildEgg(w, d, h float64, open bool) {
	rx := w * 0.44
	rz := d * 0.44
	eggCenterY := 1.18
	eggRY := 1.10

	// 1. Grounded rubber skid ring and 4 rubber foot pads at y = 0.00..0.10.
	b.rubber.addTorus(mgdlfVec3{0, 0.045, 0}, mgdlfVec3{0, 1, 0}, rx*0.56, 0.045, 24, 10)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		px := math.Cos(ang) * rx * 0.56
		pz := math.Sin(ang) * rz * 0.56
		b.rubber.addBox(mgdlfVec3{px, 0.05, pz}, mgdlfVec3{0.07, 0.05, 0.07})
	}
	b.steel.addPrism(mgdlfVec3{0, 0.06, 0}, mgdlfVec3{0, 0.14, 0}, rx*0.54, rx*0.58, 20, 0, true, true)

	// 2. Lathed rounded egg-shaped lower shell (y = 0.10..1.04) and upper dome (y = 1.88..2.28).
	// Lower yellow ovoid bowl.
	b.addEggShellBand(b.shell, eggCenterY, rx, eggRY, rz, -0.94, -0.14, 12, 28, true, false)
	// Iconic Swiss red racing stripe band right below the beltline windows.
	b.addEggShellBand(b.trim, eggCenterY, rx*1.012, eggRY, rz*1.012, -0.24, -0.12, 4, 28, false, false)
	// Upper yellow ovoid cap.
	b.addEggShellBand(b.shell, eggCenterY, rx, eggRY, rz, 0.62, 0.99, 10, 28, false, true)

	// Wrap-around dark rubber beltline bumper & window gaskets.
	b.rubber.addTorus(mgdlfVec3{0, eggCenterY - 0.14*eggRY, 0}, mgdlfVec3{0, 1, 0}, rx*0.995, 0.028, 28, 8)
	b.rubber.addTorus(mgdlfVec3{0, eggCenterY + 0.62*eggRY, 0}, mgdlfVec3{0, 1, 0}, rx*0.795, 0.026, 28, 8)

	// 3. Wrap-around beltline panoramic plexiglass windows (leaving front +Z door arc open).
	b.addEggWindowArc(b.glass, eggCenterY, rx*0.985, eggRY, rz*0.985, -0.13, 0.61, 8, 24, 0.34*math.Pi, 1.66*math.Pi)
	// Vertical vintage rubber window mullions around the waist.
	for _, deg := range []float64{-62, 0, 62, 122, 180, 238} {
		ang := deg * math.Pi / 180.0
		// Skip the front +Z center (90 deg).
		if math.Abs(deg-90) < 25 {
			continue
		}
		p0 := mgdlfEggPoint(eggCenterY, rx, eggRY, rz, -0.14, ang)
		p1 := mgdlfEggPoint(eggCenterY, rx, eggRY, rz, 0.62, ang)
		b.rubber.addPrism(p0, p1, 0.022, 0.020, 6, 0, true, true)
	}

	// 4. Curved front bi-parting doors on +Z.
	doorHalfW := rx * 0.44
	doorZ := rz * 0.96
	b.addBiPartingDoors(doorHalfW, 0.24, 1.02, 1.84, doorZ, open, 0.030)
	// Door frame surround on +Z.
	for _, sx := range []float64{-1, 1} {
		b.rubber.addPrism(
			mgdlfVec3{sx * (doorHalfW + 0.03), 0.22, doorZ - 0.03},
			mgdlfVec3{sx * (doorHalfW + 0.03), 1.86, doorZ - 0.14},
			0.026, 0.024, 6, 0, true, true,
		)
	}

	// 5. Exterior side ski holsters on -X and +X (twin tubular vintage stainless quivers).
	for _, sx := range []float64{-1, 1} {
		b.addSkiQuiver(sx*(rx+0.08), 0.42, 0.0, sx)
		// Upper retaining collar strapped to the egg flank.
		b.rubber.addBox(mgdlfVec3{sx * (rx + 0.04), 1.02, 0}, mgdlfVec3{0.06, 0.028, 0.16})
	}

	// 6. Interior wooden-slat curved benches & overhead vintage round dome light.
	for _, sx := range []float64{-1, 1} {
		b.seat.addBox(mgdlfVec3{sx * (rx * 0.54), 0.56, -0.05}, mgdlfVec3{0.16, 0.038, rz * 0.48})
		b.seat.addBox(mgdlfVec3{sx * (rx * 0.72), 0.78, -0.05}, mgdlfVec3{0.034, 0.15, rz * 0.44})
	}
	b.rubber.addPrism(mgdlfVec3{0, 0.14, 0}, mgdlfVec3{0, 0.17, 0}, rx*0.56, rx*0.56, 18, 0, true, true)
	// Vintage central ceiling lamp & top marker beacon.
	b.trim.addPrism(mgdlfVec3{0, 2.12, 0}, mgdlfVec3{0, 2.20, 0}, 0.16, 0.14, 14, 0, true, true)
	b.light.addSphere(mgdlfVec3{0, 2.10, 0}, 0.12, 0.055, 0.12, 8, 14)
	b.light.addSphere(mgdlfVec3{0, 2.28, rz * 0.28}, 0.045, 0.035, 0.045, 6, 10)

	// 7. Top shock-absorber mast, curved suspension arm & retro cable grip.
	apexY := eggCenterY + eggRY*0.98
	// Rubber-damped shock-absorber mast collar at apex.
	b.rubber.addPrism(mgdlfVec3{0, apexY - 0.04, 0}, mgdlfVec3{0, apexY + 0.14, 0}, 0.16, 0.13, 16, 0, true, true)
	b.steel.addPrism(mgdlfVec3{0, apexY + 0.14, 0}, mgdlfVec3{0, apexY + 0.44, 0}, 0.068, 0.060, 14, 0, true, true)
	// Helical damper collar rings on the shock mast.
	for i := 0; i < 4; i++ {
		ry := apexY + 0.18 + float64(i)*0.065
		b.trim.addTorus(mgdlfVec3{0, ry, 0}, mgdlfVec3{0, 1, 0}, 0.088, 0.014, 16, 6)
	}
	// Curved hanger arm rising from the shock mast to the top cable grip.
	b.addCurvedHangerArm(apexY+0.40, h-0.34, rz*0.92, 0.048)
	b.addDetachableCableGrip(h-0.34, 0.76, false)
}

// ============================================================================
// Style 3: Urban — Modern City Aerial Cableway Transit Pod
// ============================================================================

func (b *mgdlfBuilder) buildUrban(w, d, h float64, open bool) {
	halfW := w * 0.47
	halfD := d * 0.46
	chamfer := 0.16

	const (
		floorY  = 0.16
		waistY  = 0.84
		headerY = 2.08
		roofY   = 2.34
		wallT   = 0.060
	)

	// 1. Grounded low-profile rubberized urban chassis skids & wrap-around bumper.
	for _, sx := range []float64{-1, 1} {
		b.rubber.addBox(mgdlfVec3{sx * (halfW * 0.72), 0.032, 0}, mgdlfVec3{0.075, 0.032, halfD * 0.88})
	}
	b.steel.addOctagonSlab(0.064, 0.135, halfW*0.98, halfD*0.98, chamfer)
	b.rubber.addOctagonSlab(0.135, floorY, halfW*0.93, halfD*0.93, chamfer*0.9)
	b.addOctagonPerimeterBand(b.rubber, 0.09, 0.21, halfW*1.015, halfD*1.015, chamfer*1.015, 0.042, false)

	// 2. Sleek cobalt-blue & silver commuter body shell.
	b.addOctagonWallSegments(b.shell, floorY, waistY, halfW, halfD, chamfer, wallT, true)
	b.addOctagonPerimeterBand(b.trim, waistY-0.05, waistY+0.02, halfW*1.01, halfD*1.01, chamfer*1.01, 0.028, true)

	// Tall floor-to-ceiling panoramic dark tinted glass around the sides and rear.
	b.addOctagonWallSegments(b.glass, waistY+0.02, headerY-0.04, halfW*0.985, halfD*0.985, chamfer*0.985, 0.024, true)
	b.addOctagonPerimeterBand(b.rubber, waistY+0.01, waistY+0.04, halfW*0.995, halfD*0.995, chamfer*0.995, 0.028, true)
	b.addOctagonPerimeterBand(b.rubber, headerY-0.055, headerY-0.02, halfW*0.995, halfD*0.995, chamfer*0.995, 0.028, true)

	// Sleek structural corner pillars.
	octPts := mgdlfOctagonCorners(halfW, halfD, chamfer)
	for _, pt := range octPts {
		b.trim.addPrism(
			mgdlfVec3{pt.x, floorY, pt.z},
			mgdlfVec3{pt.x, headerY + 0.04, pt.z},
			0.038, 0.038, 6, 0, true, true,
		)
	}

	// 3. Extra-wide bi-parting transit doors on +Z with overhead door operator housing.
	doorHalfW := halfW - chamfer - 0.04
	if doorHalfW < 0.48 {
		doorHalfW = 0.48
	}
	b.trim.addBox(mgdlfVec3{0, floorY + 0.010, halfD - 0.015}, mgdlfVec3{doorHalfW + 0.05, 0.016, 0.055})
	b.trim.addBox(mgdlfVec3{0, headerY + 0.03, halfD + 0.035}, mgdlfVec3{halfW * 0.96, 0.052, 0.055})
	b.addBiPartingDoors(doorHalfW, floorY+0.028, waistY, headerY-0.02, halfD+0.028, open, 0.036)

	// 4. Flat aerodynamic transit roof with photovoltaic solar panel array and LED route strips.
	b.shell.addOctagonTaper(headerY, headerY+0.14, halfW*1.01, halfD*1.01, chamfer*1.01, halfW*0.95, halfD*0.95, chamfer*0.95)
	b.trim.addOctagonTaper(headerY+0.14, roofY, halfW*0.95, halfD*0.95, chamfer*0.95, halfW*0.82, halfD*0.82, chamfer*0.82)

	// Rooftop solar panel array (two flush PV panels flanking the roof damper mount).
	for _, sx := range []float64{-1, 1} {
		panelX := sx * (halfW * 0.44)
		b.trim.addBox(mgdlfVec3{panelX, roofY + 0.018, 0.10}, mgdlfVec3{halfW * 0.28, 0.018, halfD * 0.56})
		b.rack.addBox(mgdlfVec3{panelX, roofY + 0.032, 0.10}, mgdlfVec3{halfW * 0.25, 0.010, halfD * 0.52})
	}

	// Front (+Z) and rear (-Z) glowing LED route destination strips.
	for _, sz := range []float64{-1, 1} {
		b.rubber.addBox(mgdlfVec3{0, headerY + 0.095, sz * (halfD * 0.995)}, mgdlfVec3{halfW * 0.58, 0.044, 0.022})
		b.light.addBox(mgdlfVec3{0, headerY + 0.095, sz * (halfD * 1.012)}, mgdlfVec3{halfW * 0.53, 0.028, 0.014})
	}
	// Side accent LED status strips on -X and +X roof eaves.
	for _, sx := range []float64{-1, 1} {
		b.light.addBox(mgdlfVec3{sx * (halfW * 0.995), headerY + 0.09, 0}, mgdlfVec3{0.014, 0.020, halfD * 0.52})
	}

	// 5. Interior commuter benches, vertical stainless grab pole, overhead rail & ceiling LED bars.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (halfW - 0.23)
		b.seat.addBox(mgdlfVec3{bx, floorY + 0.43, -0.04}, mgdlfVec3{0.17, 0.040, halfD * 0.68})
		b.seat.addBox(mgdlfVec3{sx * (halfW - 0.085), floorY + 0.68, -0.04}, mgdlfVec3{0.034, 0.19, halfD * 0.66})
	}
	// Rear commuter bench along -Z.
	b.seat.addBox(mgdlfVec3{0, floorY + 0.43, -(halfD - 0.21)}, mgdlfVec3{halfW * 0.56, 0.040, 0.16})

	// Central vertical stainless stanchion pole (offset slightly toward -Z so doorway stays open).
	b.steel.addPrism(mgdlfVec3{0, floorY, -0.18}, mgdlfVec3{0, headerY + 0.02, -0.18}, 0.022, 0.022, 12, 0, true, true)
	// Twin longitudinal overhead grab rails + hanging commuter straps.
	for _, sx := range []float64{-0.38, 0.38} {
		b.steel.addPrism(mgdlfVec3{sx, headerY - 0.13, -halfD * 0.62}, mgdlfVec3{sx, headerY - 0.13, halfD * 0.62}, 0.015, 0.015, 10, 0, true, true)
		for _, sz := range []float64{-0.38, 0.0, 0.38} {
			swing := (b.rng.Float64()*2.0 - 1.0) * 0.020
			b.rubber.addBox(mgdlfVec3{sx + swing, headerY - 0.22, sz}, mgdlfVec3{0.011, 0.08, 0.020})
			b.trim.addTorus(mgdlfVec3{sx + swing*1.3, headerY - 0.32, sz}, mgdlfVec3{1, 0, 0}, 0.034, 0.008, 12, 6)
		}
	}

	// Twin interior recessed ceiling LED light bars.
	for _, sx := range []float64{-0.22, 0.22} {
		b.trim.addBox(mgdlfVec3{sx, headerY - 0.01, 0}, mgdlfVec3{0.055, 0.018, halfD * 0.66})
		b.light.addBox(mgdlfVec3{sx, headerY - 0.026, 0}, mgdlfVec3{0.040, 0.012, halfD * 0.62})
	}

	// 6. Heavy-duty damped urban hanger arm & twin-grip commuter cable carriage.
	b.addCurvedHangerArm(roofY-0.02, h-0.38, halfD*1.16, 0.064)
	b.addDetachableCableGrip(h-0.38, 1.12, true)
}

// ============================================================================
// Shared Gondola Components (Doors, Ski Racks, Curved Hanger Arm, Cable Grip)
// ============================================================================

func (b *mgdlfBuilder) addBiPartingDoors(doorHalfW, y0, waistY, y1, zPlane float64, open bool, thickness float64) {
	leafW := doorHalfW - 0.012
	if leafW < 0.16 {
		leafW = 0.16
	}
	slideOut := 0.0
	if open {
		slideOut = leafW * 0.86
	}
	halfT := thickness * 0.5
	for _, sx := range []float64{-1, 1} {
		cx := sx * (leafW*0.5 + 0.008 + slideOut)
		// Lower aluminum door panel.
		b.shell.addBox(mgdlfVec3{cx, (y0 + waistY) * 0.5, zPlane}, mgdlfVec3{leafW * 0.48, (waistY - y0) * 0.5, halfT})
		// Upper panoramic door glass.
		b.glass.addBox(mgdlfVec3{cx, (waistY + y1) * 0.5, zPlane}, mgdlfVec3{leafW * 0.44, (y1 - waistY) * 0.47, halfT * 0.55})
		// Door perimeter frame (rubber vertical meeting seal + silver stiles).
		b.rubber.addBox(mgdlfVec3{cx - sx*(leafW*0.48), (y0 + y1) * 0.5, zPlane}, mgdlfVec3{0.018, (y1 - y0) * 0.5, halfT * 1.15})
		b.trim.addBox(mgdlfVec3{cx + sx*(leafW*0.47), (y0 + y1) * 0.5, zPlane}, mgdlfVec3{0.020, (y1 - y0) * 0.5, halfT * 1.05})
		b.trim.addBox(mgdlfVec3{cx, waistY, zPlane}, mgdlfVec3{leafW * 0.49, 0.022, halfT * 1.1})
		b.trim.addBox(mgdlfVec3{cx, y1 - 0.018, zPlane}, mgdlfVec3{leafW * 0.49, 0.020, halfT * 1.1})
		// Exterior grab handle near the meeting edge.
		b.rack.addBox(mgdlfVec3{cx - sx*(leafW*0.36), waistY + 0.08, zPlane + halfT + 0.016}, mgdlfVec3{0.012, 0.09, 0.012})
	}
}

func (b *mgdlfBuilder) addSkiQuiver(x, yBase, z, sideSign float64) {
	// Stainless steel exterior ski/snowboard quiver pocket.
	const (
		qH = 0.56
		qW = 0.11
		qD = 0.18
	)
	// Bottom drainage tray.
	b.rack.addBox(mgdlfVec3{x, yBase, z}, mgdlfVec3{qW * 0.52, 0.016, qD * 0.52})
	// Outer face plate & side cheeks forming an open-top pocket.
	b.rack.addBox(mgdlfVec3{x + sideSign*(qW*0.46), yBase + qH*0.5, z}, mgdlfVec3{0.012, qH * 0.5, qD * 0.50})
	for _, sz := range []float64{-1, 1} {
		b.rack.addBox(mgdlfVec3{x, yBase + qH*0.5, z + sz*(qD*0.46)}, mgdlfVec3{qW * 0.50, qH * 0.5, 0.012})
	}
	// Upper rubber bumper lip to protect ski edges.
	b.rubber.addBox(mgdlfVec3{x + sideSign*(qW*0.46), yBase + qH, z}, mgdlfVec3{0.018, 0.018, qD * 0.52})
	// Upper retaining strap bracket higher on the cabin wall.
	b.rack.addBox(mgdlfVec3{x - sideSign*0.02, yBase + qH + 0.36, z}, mgdlfVec3{qW * 0.58, 0.020, qD * 0.52})
	b.rubber.addBox(mgdlfVec3{x + sideSign*(qW*0.44), yBase + qH + 0.36, z}, mgdlfVec3{0.014, 0.024, qD * 0.44})
	// Mounting standoffs into the cabin hull.
	for _, dy := range []float64{0.10, qH - 0.08} {
		b.steel.addBox(mgdlfVec3{x - sideSign*(qW*0.60), yBase + dy, z}, mgdlfVec3{0.045, 0.022, 0.032})
	}
}

func (b *mgdlfBuilder) addCurvedHangerArm(roofY, gripY, sweepZ, tubeR float64) {
	// Heavy-duty damped roof yoke pedestal.
	b.steel.addPrism(mgdlfVec3{0, roofY - 0.04, 0}, mgdlfVec3{0, roofY + 0.14, 0}, 0.18, 0.14, 12, 0, true, true)
	b.rubber.addPrism(mgdlfVec3{0, roofY + 0.04, 0}, mgdlfVec3{0, roofY + 0.10, 0}, 0.175, 0.175, 12, 0, true, true)
	// Pivot clevis bolt housing.
	b.steel.addPrism(mgdlfVec3{-0.16, roofY + 0.18, 0}, mgdlfVec3{0.16, roofY + 0.18, 0}, 0.052, 0.052, 12, 0, true, true)

	// Sweeping C-shaped galvanized-steel tubular hanger arm curving toward -Z and returning to z = 0 at gripY.
	const steps = 20
	pts := make([]mgdlfVec3, steps+1)
	radii := make([]float64, steps+1)
	armY0 := roofY + 0.18
	armH := gripY - armY0
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Smooth C-curve: starts at (0, armY0, 0), sweeps out to -sweepZ near t=0.45, returns to z=0 at t=1.
		y := armY0 + armH*t
		z := -sweepZ * math.Sin(math.Pi*t) * (0.78 + 0.22*math.Sin(math.Pi*t))
		pts[i] = mgdlfVec3{0, y, z}
		// Slightly thicker at the root and mid-bend.
		radii[i] = tubeR * (1.12 - 0.18*t)
	}
	b.steel.addTube(pts, radii, 14, true, true)

	// Gusset brace plate at the roof-arm junction.
	b.steel.addBox(mgdlfVec3{0, armY0 + 0.14, -0.14}, mgdlfVec3{tubeR * 0.55, 0.16, 0.16})
	// Twin lateral vibration-damper struts flanking the roof yoke.
	for _, sx := range []float64{-1, 1} {
		b.trim.addPrism(
			mgdlfVec3{sx * 0.28, roofY + 0.02, -0.04},
			mgdlfVec3{sx * 0.07, armY0 + 0.22, -0.22},
			0.020, 0.018, 8, 0, true, true,
		)
	}
}

func (b *mgdlfBuilder) addDetachableCableGrip(gripY, carriageLen float64, twinCarriage bool) {
	// Main overhead grip carriage beam aligned along X (haul-rope direction).
	halfL := carriageLen * 0.5
	b.steel.addBox(mgdlfVec3{0, gripY + 0.06, 0}, mgdlfVec3{halfL, 0.065, 0.075})

	// Central vertical pivot housing where the hanger arm attaches.
	b.steel.addPrism(mgdlfVec3{0, gripY - 0.06, 0}, mgdlfVec3{0, gripY + 0.16, 0}, 0.088, 0.082, 12, 0, true, true)

	// Spring-loaded rope clamp jaws & helical compression spring barrels along +Z/-Z sides.
	jawOffsets := []float64{0}
	if twinCarriage {
		jawOffsets = []float64{-halfL * 0.45, halfL * 0.45}
	}
	for _, jx := range jawOffsets {
		// Lower fixed jaw + upper movable clamp jaw.
		b.steel.addBox(mgdlfVec3{jx, gripY + 0.18, 0}, mgdlfVec3{0.16, 0.065, 0.070})
		b.trim.addBox(mgdlfVec3{jx, gripY + 0.24, 0.04}, mgdlfVec3{0.14, 0.045, 0.055})
		// Compression spring housing barrel on -Z flank.
		b.steel.addPrism(
			mgdlfVec3{jx, gripY + 0.14, -0.04},
			mgdlfVec3{jx, gripY + 0.14, -0.24},
			0.056, 0.052, 12, 0, true, true,
		)
		// Spring coil ribs.
		for k := 0; k < 3; k++ {
			zc := -0.09 - float64(k)*0.05
			b.trim.addTorus(mgdlfVec3{jx, gripY + 0.14, zc}, mgdlfVec3{0, 0, 1}, 0.060, 0.011, 14, 6)
		}
		// Grip opening lever arm with small actuating roller.
		b.steel.addPrism(
			mgdlfVec3{jx, gripY + 0.18, -0.10},
			mgdlfVec3{jx, gripY + 0.30, -0.24},
			0.020, 0.018, 8, 0, true, true,
		)
		b.rubber.addPrism(
			mgdlfVec3{jx, gripY + 0.30, -0.28},
			mgdlfVec3{jx, gripY + 0.30, -0.21},
			0.042, 0.042, 12, 0, true, true,
		)
	}

	// Guide rollers (station conveyor wheels) mounted on axles at both ends of the carriage.
	wheelXs := []float64{-halfL * 0.82, halfL * 0.82}
	if twinCarriage {
		wheelXs = []float64{-halfL * 0.88, -halfL * 0.28, halfL * 0.28, halfL * 0.88}
	}
	for _, wx := range wheelXs {
		// Axle stub.
		b.steel.addPrism(mgdlfVec3{wx, gripY + 0.08, -0.14}, mgdlfVec3{wx, gripY + 0.08, 0.14}, 0.020, 0.020, 10, 0, true, true)
		// Rubber-tired station guide rollers on both sides.
		for _, sz := range []float64{-0.11, 0.11} {
			b.rubber.addPrism(mgdlfVec3{wx, gripY + 0.08, sz - 0.022}, mgdlfVec3{wx, gripY + 0.08, sz + 0.022}, 0.078, 0.078, 16, 0, true, true)
			b.trim.addPrism(mgdlfVec3{wx, gripY + 0.08, sz - 0.026}, mgdlfVec3{wx, gripY + 0.08, sz + 0.026}, 0.036, 0.036, 12, 0, true, true)
		}
	}

	// Short steel haul-rope stub nested inside the upper clamp jaw (visualizes cable interface).
	b.steel.addPrism(
		mgdlfVec3{-halfL * 1.15, gripY + 0.25, 0.03},
		mgdlfVec3{halfL * 1.15, gripY + 0.25, 0.03},
		0.026, 0.026, 10, 0, true, true,
	)
}

// ============================================================================
// Octagonal & Egg Profile Helpers
// ============================================================================

func mgdlfOctagonCorners(hx, hz, c float64) [8]mgdlfVec3 {
	if c > hx*0.45 {
		c = hx * 0.45
	}
	if c > hz*0.45 {
		c = hz * 0.45
	}
	// Ordered CCW in XZ (viewed from +Y): starting from +Z front-right.
	return [8]mgdlfVec3{
		{x: hx - c, z: hz},   // 0: front-right (+Z edge end)
		{x: hx, z: hz - c},   // 1: right-front
		{x: hx, z: -hz + c},  // 2: right-rear
		{x: hx - c, z: -hz},  // 3: rear-right
		{x: -hx + c, z: -hz}, // 4: rear-left
		{x: -hx, z: -hz + c}, // 5: left-rear
		{x: -hx, z: hz - c},  // 6: left-front
		{x: -hx + c, z: hz},  // 7: front-left (+Z edge start)
	}
}

func (m *mgdlfSubmesh) addOctagonSlab(y0, y1, hx, hz, c float64) {
	m.addOctagonTaper(y0, y1, hx, hz, c, hx, hz, c)
}

func (m *mgdlfSubmesh) addOctagonTaper(y0, y1, hx0, hz0, c0, hx1, hz1, c1 float64) {
	bot := mgdlfOctagonCorners(hx0, hz0, c0)
	top := mgdlfOctagonCorners(hx1, hz1, c1)

	// Side faces (8 quads).
	for i := 0; i < 8; i++ {
		ni := (i + 1) % 8
		p0 := mgdlfVec3{bot[i].x, y0, bot[i].z}
		p1 := mgdlfVec3{bot[ni].x, y0, bot[ni].z}
		p2 := mgdlfVec3{top[ni].x, y1, top[ni].z}
		p3 := mgdlfVec3{top[i].x, y1, top[i].z}
		// Outward normal: corners are CCW when viewed from +Y, so (p1-p0) x (p3-p0) points inward; reverse order.
		n := p3.sub(p0).cross(p1.sub(p0)).norm()
		m.addQuad(p0, p3, p2, p1, n)
	}

	// Bottom cap (normal -Y).
	cb := m.addVertex(mgdlfVec3{0, y0, 0}, mgdlfVec3{0, -1, 0}, 0.5, 0.5)
	botIdx := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + 0.5*(bot[i].x/math.Max(hx0, 1e-4))
		v := 0.5 + 0.5*(bot[i].z/math.Max(hz0, 1e-4))
		botIdx[i] = m.addVertex(mgdlfVec3{bot[i].x, y0, bot[i].z}, mgdlfVec3{0, -1, 0}, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(cb, botIdx[i], botIdx[(i+1)%8])
	}

	// Top cap (normal +Y).
	ct := m.addVertex(mgdlfVec3{0, y1, 0}, mgdlfVec3{0, 1, 0}, 0.5, 0.5)
	topIdx := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + 0.5*(top[i].x/math.Max(hx1, 1e-4))
		v := 0.5 + 0.5*(top[i].z/math.Max(hz1, 1e-4))
		topIdx[i] = m.addVertex(mgdlfVec3{top[i].x, y1, top[i].z}, mgdlfVec3{0, 1, 0}, u, v)
	}
	for i := 0; i < 8; i++ {
		m.addTri(ct, topIdx[i], topIdx[(i+1)%8])
	}
}

func (b *mgdlfBuilder) addOctagonWallSegments(dst *mgdlfSubmesh, y0, y1, hx, hz, c, thickness float64, skipFrontDoor bool) {
	pts := mgdlfOctagonCorners(hx, hz, c)
	up := mgdlfVec3{0, 1, 0}
	midY := (y0 + y1) * 0.5
	halfH := (y1 - y0) * 0.5
	for i := 0; i < 8; i++ {
		// Segment 7 -> 0 is the +Z front door face.
		if skipFrontDoor && i == 7 {
			continue
		}
		ni := (i + 1) % 8
		a := pts[i]
		p := pts[ni]
		edge := p.sub(a)
		segLen := edge.len()
		if segLen < 1e-5 {
			continue
		}
		tang := edge.scale(1.0 / segLen)
		// Outward normal for CCW polygon viewed from +Y is up x tang.
		outN := up.cross(tang).norm()
		center := a.add(p).scale(0.5).sub(outN.scale(thickness * 0.5))
		center.y = midY
		dst.addOrientedBox(center, outN, up, tang, mgdlfVec3{thickness * 0.5, halfH, segLen * 0.5})
	}
}

func (b *mgdlfBuilder) addOctagonPerimeterBand(dst *mgdlfSubmesh, y0, y1, hx, hz, c, thickness float64, skipFrontDoor bool) {
	b.addOctagonWallSegments(dst, y0, y1, hx, hz, c, thickness, skipFrontDoor)
}

func mgdlfEggPoint(cy, rx, ry, rz, vNorm, theta float64) mgdlfVec3 {
	// Smooth egg profile: slightly fuller at the lower waist and gently tapered toward the top apex.
	if vNorm < -0.999 {
		vNorm = -0.999
	} else if vNorm > 0.999 {
		vNorm = 0.999
	}
	rBase := math.Sqrt(math.Max(0, 1.0-vNorm*vNorm))
	taper := 1.0 - 0.14*vNorm
	r := rBase * taper
	return mgdlfVec3{
		x: rx * r * math.Cos(theta),
		y: cy + ry*vNorm,
		z: rz * r * math.Sin(theta),
	}
}

func (b *mgdlfBuilder) addEggShellBand(dst *mgdlfSubmesh, cy, rx, ry, rz, v0, v1 float64, rings, slices int, capBottom, capTop bool) {
	b.addEggWindowArc(dst, cy, rx, ry, rz, v0, v1, rings, slices, 0, 2*math.Pi)
	if capBottom {
		pCenter := mgdlfVec3{0, cy + ry*v0, 0}
		n := mgdlfVec3{0, -1, 0}
		cIdx := dst.addVertex(pCenter, n, 0.5, 0.5)
		ring := make([]uint32, slices)
		for j := 0; j < slices; j++ {
			ang := 2 * math.Pi * float64(j) / float64(slices)
			p := mgdlfEggPoint(cy, rx, ry, rz, v0, ang)
			ring[j] = dst.addVertex(p, n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < slices; j++ {
			dst.addTri(cIdx, ring[j], ring[(j+1)%slices])
		}
	}
	if capTop {
		pCenter := mgdlfVec3{0, cy + ry*v1, 0}
		n := mgdlfVec3{0, 1, 0}
		cIdx := dst.addVertex(pCenter, n, 0.5, 0.5)
		ring := make([]uint32, slices)
		for j := 0; j < slices; j++ {
			ang := 2 * math.Pi * float64(j) / float64(slices)
			p := mgdlfEggPoint(cy, rx, ry, rz, v1, ang)
			ring[j] = dst.addVertex(p, n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < slices; j++ {
			dst.addTri(cIdx, ring[(j+1)%slices], ring[j])
		}
	}
}

func (b *mgdlfBuilder) addEggWindowArc(dst *mgdlfSubmesh, cy, rx, ry, rz, v0, v1 float64, rings, slices int, a0, a1 float64) {
	if rings < 2 {
		rings = 2
	}
	if slices < 4 {
		slices = 4
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		vf := float64(i) / float64(rings)
		v := v0 + (v1-v0)*vf
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			uf := float64(j) / float64(slices)
			ang := a0 + (a1-a0)*uf
			p := mgdlfEggPoint(cy, rx, ry, rz, v, ang)
			// Finite-difference outward normal.
			eps := 1e-3
			pV := mgdlfEggPoint(cy, rx, ry, rz, math.Min(0.999, v+eps), ang)
			pA := mgdlfEggPoint(cy, rx, ry, rz, v, ang+eps)
			dV := pV.sub(p)
			dA := pA.sub(p)
			// Increasing ang goes CCW from +X toward +Z; dV goes +Y. Outward normal is dV x dA.
			n := dV.cross(dA).norm()
			grid[i][j] = dst.addVertex(p, n, uf, vf)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			bIdx := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			dst.addTri(a, d, c)
			dst.addTri(a, c, bIdx)
		}
	}
}

// ============================================================================
// Low-Level Vector & Procedural Mesh Primitives
// ============================================================================

type mgdlfVec3 struct {
	x, y, z float64
}

func (v mgdlfVec3) add(o mgdlfVec3) mgdlfVec3 { return mgdlfVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgdlfVec3) sub(o mgdlfVec3) mgdlfVec3 { return mgdlfVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgdlfVec3) scale(s float64) mgdlfVec3 { return mgdlfVec3{v.x * s, v.y * s, v.z * s} }
func (v mgdlfVec3) dot(o mgdlfVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgdlfVec3) cross(o mgdlfVec3) mgdlfVec3 {
	return mgdlfVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mgdlfVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mgdlfVec3) norm() mgdlfVec3 {
	l := v.len()
	if l < 1e-9 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mgdlfVec3{0, 1, 0}
	}
	return mgdlfVec3{v.x / l, v.y / l, v.z / l}
}

func mgdlfOrthoBasis(axis mgdlfVec3) (mgdlfVec3, mgdlfVec3) {
	a := axis.norm()
	ref := mgdlfVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mgdlfVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mgdlfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgdlfSubmesh) addVertex(p, n mgdlfVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgdlfSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgdlfSubmesh) addQuad(p0, p1, p2, p3, n mgdlfVec3) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, 1, 0)
	i2 := m.addVertex(p2, n, 1, 1)
	i3 := m.addVertex(p3, n, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mgdlfSubmesh) addBox(center, half mgdlfVec3) {
	m.addOrientedBox(center, mgdlfVec3{1, 0, 0}, mgdlfVec3{0, 1, 0}, mgdlfVec3{0, 0, 1}, half)
}

func (m *mgdlfSubmesh) addOrientedBox(center, ax, ay, az, half mgdlfVec3) {
	ux := ax.norm()
	uy := ay.norm()
	uz := az.norm()
	if ux.cross(uy).dot(uz) < 0 {
		uz = uz.scale(-1)
	}
	dx := ux.scale(half.x)
	dy := uy.scale(half.y)
	dz := uz.scale(half.z)

	c := func(sx, sy, sz float64) mgdlfVec3 {
		return center.add(dx.scale(sx)).add(dy.scale(sy)).add(dz.scale(sz))
	}

	// +X
	m.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), ux)
	// -X
	m.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), ux.scale(-1))
	// +Y
	m.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), uy)
	// -Y
	m.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), uy.scale(-1))
	// +Z
	m.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), uz)
	// -Z
	m.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), uz.scale(-1))
}

func (m *mgdlfSubmesh) addPrism(p0, p1 mgdlfVec3, r0, r1 float64, segs int, angOffset float64, capStart, capEnd bool) {
	axisVec := p1.sub(p0)
	h := axisVec.len()
	if h < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	axis := axisVec.scale(1.0 / h)
	u, v := mgdlfOrthoBasis(axis)
	dr := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uCoord := float64(j) / float64(segs)
		ang := angOffset + 2*math.Pi*uCoord
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(axis.scale(dr)).norm()
		ring0[j] = m.addVertex(p0.add(radial.scale(r0)), n, uCoord, 0)
		ring1[j] = m.addVertex(p1.add(radial.scale(r1)), n, uCoord, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capStart && r0 > 1e-7 {
		n0 := axis.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := angOffset + 2*math.Pi*float64(j)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if capEnd && r1 > 1e-7 {
		n1 := axis
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := angOffset + 2*math.Pi*float64(j)/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mgdlfSubmesh) addTorus(center, axis mgdlfVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	a := axis.norm()
	u, v := mgdlfOrthoBasis(a)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uFrac := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * uFrac
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(radial.scale(majorR))

		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vFrac := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * vFrac
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radial.scale(cp).add(a.scale(sp)).norm()
			p := ringCenter.add(n.scale(minorR))
			grid[i][j] = m.addVertex(p, n, uFrac, vFrac)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			aIdx := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			dIdx := grid[i][j+1]
			m.addTri(aIdx, bIdx, cIdx)
			m.addTri(aIdx, cIdx, dIdx)
		}
	}
}

func (m *mgdlfSubmesh) addTube(pts []mgdlfVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mgdlfVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mgdlfVec3
		switch {
		case i == 0:
			t = pts[1].sub(pts[0])
		case i == nPts-1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	normals := make([]mgdlfVec3, nPts)
	binormals := make([]mgdlfVec3, nPts)
	normals[0], binormals[0] = mgdlfOrthoBasis(tangents[0])

	for i := 1; i < nPts; i++ {
		prevT := tangents[i-1]
		currT := tangents[i]
		rotAxis := prevT.cross(currT)
		sinA := rotAxis.len()
		if sinA < 1e-7 {
			normals[i] = normals[i-1]
		} else {
			axis := rotAxis.scale(1.0 / sinA)
			cosA := prevT.dot(currT)
			if cosA > 1 {
				cosA = 1
			} else if cosA < -1 {
				cosA = -1
			}
			angle := math.Acos(cosA)
			v0 := normals[i-1]
			normals[i] = v0.scale(math.Cos(angle)).
				add(axis.cross(v0).scale(math.Sin(angle))).
				add(axis.scale(axis.dot(v0) * (1 - math.Cos(angle)))).norm()
		}
		normals[i] = normals[i].sub(currT.scale(normals[i].dot(currT))).norm()
		binormals[i] = currT.cross(normals[i]).norm()
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := normals[i].scale(ca).add(binormals[i].scale(sa)).norm()
			p := pts[i].add(n.scale(radii[i]))
			rings[i][j] = m.addVertex(p, n, uCoord, vCoord)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > 1e-7 {
		n0 := tangents[0].scale(-1)
		c0 := m.addVertex(pts[0], n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := normals[0].scale(ca).add(binormals[0].scale(sa))
			capRing[j] = m.addVertex(pts[0].add(radial.scale(radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if capEnd && radii[nPts-1] > 1e-7 {
		last := nPts - 1
		n1 := tangents[last]
		c1 := m.addVertex(pts[last], n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := normals[last].scale(ca).add(binormals[last].scale(sa))
			capRing[j] = m.addVertex(pts[last].add(radial.scale(radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mgdlfSubmesh) addSphere(center mgdlfVec3, rx, ry, rz float64, stacks, slices int) {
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
			p := mgdlfVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mgdlfVec3{nx / rx, ny / ry, nz / rz}.norm()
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
