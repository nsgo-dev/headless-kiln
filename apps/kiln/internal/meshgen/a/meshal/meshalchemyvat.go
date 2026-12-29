package meshal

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

const (
	malcvDefaultStyle = "alchemist"
	malcvDefaultFill  = 0.8
	malcvDefaultLit   = true
	malcvDefaultSeed  = int64(1)

	malcvMinWidth  = 0.50
	malcvMaxWidth  = 3.50
	malcvMinDepth  = 0.50
	malcvMaxDepth  = 3.50
	malcvMinHeight = 1.00
	malcvMaxHeight = 5.00
)

var MeshalchemyvatCommand = &clikit.Command{
	Name:    "meshalchemyvat",
	Summary: "Generate procedural steampunk alchemist distillation vat, sci-fi bio-specimen stasis tank, and arcane mana-crystal containment cylinder GLBs",
	Define:  malcvDefine,
}

type malcvOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Fill   float64
	Lit    bool
	Seed   int64
}

type malcvReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Fill      float64    `json:"fill"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type malcvResult struct {
	clikit.Result
	malcvReport
}

func malcvStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "biotank":
		return 1.25, 1.25, 2.60
	case "arcane":
		return 1.20, 1.20, 2.55
	default: // alchemist
		return 1.15, 1.15, 2.35
	}
}

func malcvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		fill    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", malcvDefaultStyle, "vat `style`: alchemist, biotank, or arcane; kiln gen mesh stasis is the full version of biotank")
	fs.Float64Var(&width, "width", 0, "overall vat `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall vat `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall vat `height` in meters (0 = style default)")
	fs.Float64Var(&fill, "fill", malcvDefaultFill, "internal liquid `level` fraction in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", malcvDefaultLit, "enable glowing luminescent liquid, bubbles, core, and status gauges")
	fs.Int64Var(&seed, "seed", malcvDefaultSeed, "deterministic PRNG `seed` for bubble positions and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh alchemyvat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh alchemyvat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "alchemist", "biotank", "arcane":
		default:
			return clikit.Usagef("-style must be alchemist, biotank, or arcane, got %q", style)
		}

		defW, defD, defH := malcvStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < malcvMinWidth || width > malcvMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", malcvMinWidth, malcvMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < malcvMinDepth || depth > malcvMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", malcvMinDepth, malcvMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < malcvMinHeight || height > malcvMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", malcvMinHeight, malcvMaxHeight, height)
		}

		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < 0.0 || fill > 1.0 {
			return clikit.Usagef("-fill must be in [0.0, 1.0], got %v", fill)
		}

		opts := malcvOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Fill:   fill,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := malcvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := malcvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshalchemyvat"},
			malcvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, fill=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Fill, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// malcvSlots groups the 8 PBR material buckets for an alchemy/bio containment vat.
type malcvSlots struct {
	base   malcvBuilder // primary copper-bronze, industrial gunmetal steel, or carved obsidian plinth & dome
	metal  malcvBuilder // burnished brass, stainless lab steel, or ornate gold struts, flanges, and coils
	accent malcvBuilder // dark iron hardware, rubber gaskets/braided hoses, or dark bronze trim
	glass  malcvBuilder // translucent cylindrical containment glass wall
	liquid malcvBuilder // translucent glowing internal liquid column
	glow   malcvBuilder // rising suspended bubbles, status beacons, rune inlays
	core   malcvBuilder // central spiral coil, suspended bio-specimen core, or floating faceted mana crystal
	dial   malcvBuilder // pressure gauge & thermometer faces, or laboratory console screen
}

func malcvBuild(opts malcvOptions) (*scenemodel.Built, malcvReport, error) {
	if opts.Width < malcvMinWidth || opts.Width > malcvMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: width must be in [%.2f, %.2f]", malcvMinWidth, malcvMaxWidth)
	}
	if opts.Depth < malcvMinDepth || opts.Depth > malcvMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: depth must be in [%.2f, %.2f]", malcvMinDepth, malcvMaxDepth)
	}
	if opts.Height < malcvMinHeight || opts.Height > malcvMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: height must be in [%.2f, %.2f]", malcvMinHeight, malcvMaxHeight)
	}
	if opts.Fill < 0.0 || opts.Fill > 1.0 || math.IsNaN(opts.Fill) || math.IsInf(opts.Fill, 0) {
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: fill must be in [0.0, 1.0]")
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s malcvSlots

	switch opts.Style {
	case "alchemist":
		malcvBuildAlchemist(&s, opts, rng)
	case "biotank":
		malcvBuildBiotank(&s, opts, rng)
	case "arcane":
		malcvBuildArcane(&s, opts, rng)
	default:
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: unknown style %q", opts.Style)
	}

	builders := []*malcvBuilder{&s.base, &s.metal, &s.accent, &s.glass, &s.liquid, &s.glow, &s.core, &s.dial}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, malcvReport{}, errors.New("gen mesh alchemyvat: generated empty geometry")
	}

	for _, b := range builders {
		b.translateY(-minY)
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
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

	mats := malcvMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "alchemyvat_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, malcvReport{}, fmt.Errorf("gen mesh alchemyvat: attach node: %w", err)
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

	rep := malcvReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Fill:      opts.Fill,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: malcvCleanVec3(bMin),
		BoundsMax: malcvCleanVec3(bMax),
	}
	return built, rep, nil
}

func malcvWriteGLB(outPath string, opts malcvOptions) (malcvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return malcvReport{}, errors.New("gen mesh alchemyvat: output path is required")
	}

	built, rep, err := malcvBuild(opts)
	if err != nil {
		return malcvReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return malcvReport{}, fmt.Errorf("gen mesh alchemyvat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return malcvReport{}, fmt.Errorf("gen mesh alchemyvat: mkdir: %w", err)
	}
	if err := malcvWriteFileAtomic(outPath, glbBytes); err != nil {
		return malcvReport{}, fmt.Errorf("gen mesh alchemyvat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func malcvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshalchemyvat-*.tmp")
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

// malcvMaterials returns the 8 PBR materials ordered as:
// [0] base, [1] metal, [2] accent, [3] glass, [4] liquid, [5] glow, [6] core, [7] dial.
func malcvMaterials(style string, lit bool) [8]scenemodel.Material {
	// Default: alchemist (riveted copper-bronze, burnished brass, dark cast iron, amber elixir).
	baseCol := math3d.Vec4{X: 0.44, Y: 0.22, Z: 0.14, W: 1}
	baseMet, baseRough := float32(0.82), float32(0.38)

	metalCol := math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.24, W: 1}
	metalMet, metalRough := float32(0.90), float32(0.26)

	accentCol := math3d.Vec4{X: 0.17, Y: 0.15, Z: 0.14, W: 1}
	accentMet, accentRough := float32(0.76), float32(0.46)

	glassCol := math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.86, W: 0.30}

	liquidCol := math3d.Vec4{X: 0.95, Y: 0.62, Z: 0.12, W: 0.68}
	liquidEm := math3d.Vec3{X: 1.30, Y: 0.72, Z: 0.10}

	glowCol := math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.32, W: 1}
	glowEm := math3d.Vec3{X: 2.10, Y: 1.45, Z: 0.32}

	coreCol := math3d.Vec4{X: 0.84, Y: 0.44, Z: 0.22, W: 1}
	coreMet, coreRough := float32(0.88), float32(0.24)
	coreEm := math3d.Vec3{X: 0.42, Y: 0.18, Z: 0.04}

	dialCol := math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.78, W: 1}
	dialEm := math3d.Vec3{X: 0.24, Y: 0.20, Z: 0.12}

	switch style {
	case "biotank":
		baseCol = math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1} // industrial gunmetal steel
		baseMet, baseRough = 0.84, 0.36
		metalCol = math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.80, W: 1} // brushed stainless steel
		metalMet, metalRough = 0.90, 0.24
		accentCol = math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.15, W: 1} // rubber gaskets & braided hoses
		accentMet, accentRough = 0.16, 0.60
		glassCol = math3d.Vec4{X: 0.76, Y: 0.92, Z: 0.96, W: 0.28}
		liquidCol = math3d.Vec4{X: 0.14, Y: 0.90, Z: 0.46, W: 0.68} // emerald mutagen
		liquidEm = math3d.Vec3{X: 0.15, Y: 1.40, Z: 0.55}
		glowCol = math3d.Vec4{X: 0.38, Y: 1.00, Z: 0.68, W: 1}
		glowEm = math3d.Vec3{X: 0.42, Y: 2.10, Z: 1.10}
		coreCol = math3d.Vec4{X: 0.46, Y: 0.86, Z: 0.56, W: 1} // organic suspended bio-core
		coreMet, coreRough = 0.06, 0.34
		coreEm = math3d.Vec3{X: 0.28, Y: 0.95, Z: 0.45}
		dialCol = math3d.Vec4{X: 0.10, Y: 0.26, Z: 0.28, W: 1} // backlit lab console display
		dialEm = math3d.Vec3{X: 0.12, Y: 0.75, Z: 0.62}
	case "arcane":
		baseCol = math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.13, W: 1} // carved dark obsidian
		baseMet, baseRough = 0.10, 0.30
		metalCol = math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.26, W: 1} // ornate burnished gold
		metalMet, metalRough = 0.94, 0.22
		accentCol = math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.15, W: 1} // dark aged bronze mounts
		accentMet, accentRough = 0.80, 0.38
		glassCol = math3d.Vec4{X: 0.82, Y: 0.88, Z: 0.98, W: 0.26}
		liquidCol = math3d.Vec4{X: 0.16, Y: 0.56, Z: 0.98, W: 0.65} // glowing sapphire ether
		liquidEm = math3d.Vec3{X: 0.22, Y: 0.82, Z: 1.75}
		glowCol = math3d.Vec4{X: 0.44, Y: 0.82, Z: 1.00, W: 1}
		glowEm = math3d.Vec3{X: 0.65, Y: 1.65, Z: 2.45}
		coreCol = math3d.Vec4{X: 0.36, Y: 0.74, Z: 1.00, W: 1} // faceted mana crystal
		coreMet, coreRough = 0.14, 0.14
		coreEm = math3d.Vec3{X: 0.55, Y: 1.35, Z: 2.40}
		dialCol = math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.92, W: 1} // astral dial enamel
		dialEm = math3d.Vec3{X: 0.20, Y: 0.38, Z: 0.65}
	}

	if !lit {
		liquidEm = math3d.Vec3{}
		glowEm = math3d.Vec3{}
		coreEm = math3d.Vec3{}
		dialEm = math3d.Vec3{}
	}

	return [8]scenemodel.Material{
		{Name: "vat_base", BaseColor: baseCol, Metallic: baseMet, Roughness: baseRough},
		{Name: "vat_metal", BaseColor: metalCol, Metallic: metalMet, Roughness: metalRough},
		{Name: "vat_accent", BaseColor: accentCol, Metallic: accentMet, Roughness: accentRough},
		{Name: "vat_glass", BaseColor: glassCol, Metallic: 0.05, Roughness: 0.12, AlphaMode: render3d.AlphaBlend, DoubleSided: true},
		{Name: "vat_liquid", BaseColor: liquidCol, Metallic: 0.02, Roughness: 0.18, Emissive: liquidEm, AlphaMode: render3d.AlphaBlend, DoubleSided: true},
		{Name: "vat_glow", BaseColor: glowCol, Metallic: 0.04, Roughness: 0.20, Emissive: glowEm},
		{Name: "vat_core", DoubleSided: true, BaseColor: coreCol, Metallic: coreMet, Roughness: coreRough, Emissive: coreEm},
		{Name: "vat_dial", BaseColor: dialCol, Metallic: 0.06, Roughness: 0.32, Emissive: dialEm},
	}
}

// ---------------------------------------------------------------------------
// Shared Structural Layout & Common Containment Sub-Assemblies
// ---------------------------------------------------------------------------

type malcvLayout struct {
	rx, rz      float64 // half width and half depth
	r           float64 // min(rx, rz)
	h           float64 // total height
	baseTop     float64 // top of pedestal base / bottom of glass chamber
	chamberTop  float64 // top of glass chamber / bottom of dome cap
	chamberR    float64 // outer radius of glass cylinder
	liquidR     float64 // radius of internal liquid column
	flangeR     float64 // outer radius of bolted containment flanges
	strutRadius float64 // radial distance of vertical struts from center
}

func malcvComputeLayout(opts malcvOptions) malcvLayout {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	r := math.Min(rx, rz)
	h := opts.Height
	return malcvLayout{
		rx:          rx,
		rz:          rz,
		r:           r,
		h:           h,
		baseTop:     h * 0.22,
		chamberTop:  h * 0.78,
		chamberR:    r * 0.60,
		liquidR:     r * 0.54,
		flangeR:     r * 0.74,
		strutRadius: r * 0.68,
	}
}

// malcvAddFootprintAnchors places 4 bolted mounting feet extending to rx/rz so the
// asset footprint faithfully matches requested -width and -depth.
func malcvAddFootprintAnchors(s *malcvSlots, l malcvLayout, footH float64) {
	padW := math.Max(0.08, l.r*0.24)
	padH := footH * 0.55
	anchors := [4][2]float64{
		{l.rx - padW*0.5, 0},
		{-(l.rx - padW*0.5), 0},
		{0, l.rz - padW*0.5},
		{0, -(l.rz - padW*0.5)},
	}
	for _, a := range anchors {
		s.base.addBox([3]float64{a[0], padH * 0.5, a[1]}, [3]float64{padW, padH, padW}, 0, 0, 0)
		// Mounting bolt on each anchor foot.
		s.accent.addCylinder([3]float64{a[0], padH, a[1]}, [3]float64{a[0], padH + 0.025, a[1]}, 0.022, 0.022, 6, false, true)
	}
}

// malcvAddBoltedFlange builds a heavy compression flange ring with hex bolts and inner gasket.
func malcvAddBoltedFlange(s *malcvSlots, y, outerR, innerR, thick float64, bolts int, primary *malcvBuilder) {
	// Outer flange collar.
	primary.addCylinder([3]float64{0, y, 0}, [3]float64{0, y + thick, 0}, outerR, outerR, 28, true, true)
	// Inner rubber/iron seal gasket ring.
	s.accent.addTorus([3]float64{0, y + thick*0.5, 0}, innerR*1.02, thick*0.26, 0, 0, 0, 24, 8)
	// Perimeter hex bolts.
	boltR := (outerR + innerR) * 0.52
	boltRad := math.Max(0.012, (outerR-innerR)*0.16)
	for i := 0; i < bolts; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(bolts)
		bx := math.Cos(ang) * boltR
		bz := math.Sin(ang) * boltR
		s.accent.addCylinder(
			[3]float64{bx, y - 0.008, bz},
			[3]float64{bx, y + thick + 0.016, bz},
			boltRad, boltRad, 6, true, true,
		)
	}
}

// malcvAddValveWheel adds a pressure valve stem and spoked handwheel oriented along dirAngle.
func malcvAddValveWheel(s *malcvSlots, origin [3]float64, dirAngle, scale float64) {
	ca, sa := math.Cos(dirAngle), math.Sin(dirAngle)
	stemLen := 0.14 * scale
	end := [3]float64{origin[0] + ca*stemLen, origin[1], origin[2] + sa*stemLen}
	// Valve body collar & stem.
	s.accent.addCylinder(origin, [3]float64{origin[0] + ca*stemLen*0.45, origin[1], origin[2] + sa*stemLen*0.45}, 0.036*scale, 0.030*scale, 10, true, true)
	s.metal.addCylinder(origin, end, 0.014*scale, 0.014*scale, 10, false, true)
	// Handwheel rim (torus rotated to face outward along dirAngle).
	wheelR := 0.075 * scale
	s.accent.addTorus(end, wheelR, 0.012*scale, math.Pi*0.5, -dirAngle+math.Pi*0.5, 0, 18, 8)
	// 4 spokes.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		// Local spoke in wheel plane (perpendicular to radial dirAngle).
		tx, tz := -sa, ca
		p1 := [3]float64{
			end[0] + tx*math.Cos(ang)*wheelR,
			end[1] + math.Sin(ang)*wheelR,
			end[2] + tz*math.Cos(ang)*wheelR,
		}
		s.metal.addCylinder(end, p1, 0.008*scale, 0.008*scale, 6, false, false)
	}
}

// malcvAddDrainSpigot adds a lower drain spigot with shutoff T-handle.
func malcvAddDrainSpigot(s *malcvSlots, origin [3]float64, dirAngle, scale float64) {
	ca, sa := math.Cos(dirAngle), math.Sin(dirAngle)
	pipeLen := 0.15 * scale
	mid := [3]float64{origin[0] + ca*pipeLen*0.55, origin[1], origin[2] + sa*pipeLen*0.55}
	elbow := [3]float64{origin[0] + ca*pipeLen, origin[1], origin[2] + sa*pipeLen}
	nozzle := [3]float64{elbow[0], elbow[1] - 0.08*scale, elbow[2]}

	s.metal.addCylinder(origin, elbow, 0.022*scale, 0.020*scale, 10, true, true)
	s.metal.addSphere(elbow, 0.024*scale, 10, 8)
	s.metal.addCylinder(elbow, nozzle, 0.018*scale, 0.014*scale, 10, false, true)
	// T-handle shutoff valve.
	handleTop := [3]float64{mid[0], mid[1] + 0.048*scale, mid[2]}
	s.accent.addCylinder(mid, handleTop, 0.010*scale, 0.010*scale, 8, false, true)
	tx, tz := -sa, ca
	s.accent.addCylinder(
		[3]float64{handleTop[0] - tx*0.045*scale, handleTop[1], handleTop[2] - tz*0.045*scale},
		[3]float64{handleTop[0] + tx*0.045*scale, handleTop[1], handleTop[2] + tz*0.045*scale},
		0.009*scale, 0.009*scale, 8, true, true,
	)
}

// malcvAddPressureGauge adds a circular pressure gauge dial with bezel, face, needle, and mounting stem.
func malcvAddPressureGauge(s *malcvSlots, center [3]float64, faceAngle, radius float64, stemBase [3]float64) {
	ca, sa := math.Cos(faceAngle), math.Sin(faceAngle)
	// Mounting stem from base to gauge center.
	s.metal.addCylinder(stemBase, center, radius*0.18, radius*0.16, 8, true, true)
	// Gauge casing cylinder along face normal (ca, 0, sa).
	thick := radius * 0.42
	back := [3]float64{center[0] - ca*thick*0.5, center[1], center[2] - sa*thick*0.5}
	front := [3]float64{center[0] + ca*thick*0.5, center[1], center[2] + sa*thick*0.5}
	s.metal.addCylinder(back, front, radius, radius, 20, true, true)
	// Bezel ring.
	s.accent.addTorus(front, radius*0.92, radius*0.12, math.Pi*0.5, -faceAngle+math.Pi*0.5, 0, 20, 8)
	// Dial face slightly proud of front.
	dialFront := [3]float64{front[0] + ca*0.004, front[1], front[2] + sa*0.004}
	s.dial.addCylinder(front, dialFront, radius*0.84, radius*0.84, 20, false, true)
	// Indicator needle angled up-right on the dial face.
	tx, tz := -sa, ca
	needleBase := [3]float64{dialFront[0] + ca*0.005, dialFront[1], dialFront[2] + sa*0.005}
	needleTip := [3]float64{
		needleBase[0] + tx*radius*0.55,
		needleBase[1] + radius*0.42,
		needleBase[2] + tz*radius*0.55,
	}
	s.accent.addCylinder(needleBase, needleTip, radius*0.055, radius*0.025, 6, true, true)
	s.accent.addSphere(needleBase, radius*0.10, 8, 6)
}

// malcvAddGlassAndLiquid adds the cylindrical glass chamber, optional liquid column,
// meniscus ring, and deterministically placed rising suspended bubbles.
func malcvAddGlassAndLiquid(s *malcvSlots, l malcvLayout, fill float64, rng *rand.Rand) {
	// Outer glass containment cylinder (open-ended thin-walled feel, slight inset from flanges).
	s.glass.addCylinder(
		[3]float64{0, l.baseTop, 0},
		[3]float64{0, l.chamberTop, 0},
		l.chamberR, l.chamberR, 32, false, false,
	)

	if fill <= 0.005 {
		return
	}

	liqBot := l.baseTop + 0.02
	liqMaxH := (l.chamberTop - l.baseTop) - 0.05
	liqTop := liqBot + liqMaxH*fill
	if liqTop <= liqBot+0.01 {
		return
	}

	// Internal luminescent liquid column.
	s.liquid.addCylinder(
		[3]float64{0, liqBot, 0},
		[3]float64{0, liqTop, 0},
		l.liquidR, l.liquidR, 28, true, true,
	)
	// Subtle glowing surface meniscus ring.
	s.glow.addTorus([3]float64{0, liqTop, 0}, l.liquidR*0.92, math.Max(0.006, l.r*0.012), 0, 0, 0, 24, 6)

	// Rising suspended bubbles distributed deterministically inside the liquid volume.
	bubbleCount := 14 + int(fill*10)
	liqH := liqTop - liqBot
	for i := 0; i < bubbleCount; i++ {
		t := 0.08 + rng.Float64()*0.84
		by := liqBot + t*liqH
		ang := rng.Float64() * 2.0 * math.Pi
		// Keep bubbles between core and outer liquid edge.
		radFrac := 0.36 + rng.Float64()*0.50
		br := l.liquidR * radFrac
		bx := math.Cos(ang) * br
		bz := math.Sin(ang) * br
		// Slightly larger bubbles near the top as pressure decreases.
		size := l.r * (0.018 + t*0.022 + rng.Float64()*0.012)
		s.glow.addSphere([3]float64{bx, by, bz}, size, 8, 6)
	}
}

// malcvAddVerticalStruts builds evenly spaced structural tie-rods with collars around the chamber.
func malcvAddVerticalStruts(s *malcvSlots, l malcvLayout, count int, strutR float64, withMidRing bool) {
	midY := (l.baseTop + l.chamberTop) * 0.5
	for i := 0; i < count; i++ {
		ang := float64(i)*2.0*math.Pi/float64(count) + math.Pi/float64(count)
		sx := math.Cos(ang) * l.strutRadius
		sz := math.Sin(ang) * l.strutRadius
		s.metal.addCylinder(
			[3]float64{sx, l.baseTop - 0.03, sz},
			[3]float64{sx, l.chamberTop + 0.03, sz},
			strutR, strutR, 10, true, true,
		)
		// Turnbuckle collar at mid-height.
		s.accent.addCylinder(
			[3]float64{sx, midY - 0.055, sz},
			[3]float64{sx, midY + 0.055, sz},
			strutR*1.45, strutR*1.45, 8, true, true,
		)
		// Upper & lower strut brackets connecting to chamber rim.
		for _, by := range []float64{l.baseTop + 0.04, l.chamberTop - 0.04} {
			s.accent.addCylinder(
				[3]float64{math.Cos(ang) * l.chamberR, by, math.Sin(ang) * l.chamberR},
				[3]float64{sx, by, sz},
				strutR*0.85, strutR*0.85, 6, false, false,
			)
		}
	}
	if withMidRing {
		s.metal.addTorus([3]float64{0, midY, 0}, l.strutRadius, strutR*0.72, 0, 0, 0, 32, 8)
	}
}

// malcvAddHelicalCoil builds a 3D helical pipe around vertical axis (cx, _, cz) from y0 to y1.
func malcvAddHelicalCoil(b *malcvBuilder, cx, cz, y0, y1, helixR, tubeR, turns, startAng float64, steps int) {
	if steps < 16 {
		steps = 16
	}
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := startAng + t*turns*2.0*math.Pi
		pts[i] = [3]float64{
			cx + math.Cos(ang)*helixR,
			y0 + t*(y1-y0),
			cz + math.Sin(ang)*helixR,
		}
	}
	b.addPipePolyline(pts, tubeR, 8, true)
}

// ---------------------------------------------------------------------------
// Style 1: Alchemist — Steampunk Copper & Brass Distillation Vat
// ---------------------------------------------------------------------------

func malcvBuildAlchemist(s *malcvSlots, opts malcvOptions, rng *rand.Rand) {
	l := malcvComputeLayout(opts)
	scale := l.r / 0.575

	// 1. Heavy bolted copper boiler pedestal base.
	malcvAddFootprintAnchors(s, l, l.baseTop*0.30)
	s.base.addCylinder([3]float64{0, 0, 0}, [3]float64{0, l.baseTop * 0.25, 0}, l.r*0.92, l.r*0.86, 24, true, true)
	s.base.addCylinder([3]float64{0, l.baseTop * 0.25, 0}, [3]float64{0, l.baseTop * 0.84, 0}, l.r*0.80, l.r*0.76, 24, true, true)
	// Decorative brass boiler bands with rivets.
	for _, bandFrac := range []float64{0.34, 0.72} {
		by := l.baseTop * bandFrac
		s.metal.addTorus([3]float64{0, by, 0}, l.r*0.79, 0.016*scale, 0, 0, 0, 24, 8)
		for i := 0; i < 16; i++ {
			ang := float64(i) * 2.0 * math.Pi / 16.0
			s.metal.addSphere([3]float64{math.Cos(ang) * l.r * 0.805, by, math.Sin(ang) * l.r * 0.805}, 0.011*scale, 6, 5)
		}
	}
	// Front firebox inspection hatch on the boiler pedestal.
	hatchY := l.baseTop * 0.50
	hatchZ := l.r * 0.78
	s.accent.addBox([3]float64{0, hatchY, hatchZ}, [3]float64{l.r * 0.42, l.baseTop * 0.34, 0.05 * scale}, 0, 0, 0)
	s.glow.addBox([3]float64{0, hatchY, hatchZ + 0.022*scale}, [3]float64{l.r * 0.28, l.baseTop * 0.18, 0.018 * scale}, 0, 0, 0)
	// Firebox grate bars.
	for i := -1; i <= 1; i++ {
		s.accent.addCylinder(
			[3]float64{float64(i) * l.r * 0.08, hatchY - l.baseTop*0.11, hatchZ + 0.036*scale},
			[3]float64{float64(i) * l.r * 0.08, hatchY + l.baseTop*0.11, hatchZ + 0.036*scale},
			0.008*scale, 0.008*scale, 6, true, true,
		)
	}

	// Pressure handwheel on right, drain spigot on front-left.
	malcvAddValveWheel(s, [3]float64{l.r * 0.76, l.baseTop * 0.52, 0}, 0, scale)
	malcvAddDrainSpigot(s, [3]float64{-l.r * 0.54, l.baseTop * 0.40, l.r * 0.54}, math.Pi*0.75, scale)

	// 2. Lower & upper bolted brass containment flanges + 6 structural brass struts.
	flangeThick := math.Max(0.045, l.h*0.026)
	malcvAddBoltedFlange(s, l.baseTop-flangeThick, l.flangeR, l.chamberR, flangeThick, 14, &s.metal)
	malcvAddBoltedFlange(s, l.chamberTop, l.flangeR, l.chamberR, flangeThick, 14, &s.metal)
	malcvAddVerticalStruts(s, l, 6, math.Max(0.016, l.r*0.030), true)

	// 3. Glass chamber, amber elixir liquid column, bubbles & internal spiral copper distillation coil.
	malcvAddGlassAndLiquid(s, l, opts.Fill, rng)
	// Central brass standpipe & alembic bulb.
	midY := (l.baseTop + l.chamberTop) * 0.5
	s.metal.addCylinder([3]float64{0, l.baseTop, 0}, [3]float64{0, l.chamberTop, 0}, l.r*0.055, l.r*0.045, 12, false, false)
	s.core.addSphere([3]float64{0, midY, 0}, l.r*0.14, 14, 10)
	// Internal copper spiral distillation coil.
	coilTurns := 5.0 + rng.Float64()*1.5
	malcvAddHelicalCoil(
		&s.core, 0, 0,
		l.baseTop+0.08, l.chamberTop-0.08,
		l.liquidR*0.56, math.Max(0.014, l.r*0.028),
		coilTurns, rng.Float64()*math.Pi, 72,
	)

	// 4. Domed copper alembic cap, pressure gauge, thermometer dial & external coiled condenser pipe.
	domeBaseY := l.chamberTop + flangeThick
	domeH := l.h - domeBaseY
	s.base.addDome([3]float64{0, domeBaseY, 0}, l.chamberR*1.04, domeH*0.62, 24, 10)
	// Top alembic neck and finial cap.
	neckY0 := domeBaseY + domeH*0.54
	neckY1 := domeBaseY + domeH*0.86
	s.metal.addCylinder([3]float64{0, neckY0, 0}, [3]float64{0, neckY1, 0}, l.r*0.20, l.r*0.14, 18, true, true)
	s.metal.addSphere([3]float64{0, neckY1 + l.r*0.09, 0}, l.r*0.16, 16, 10)
	s.accent.addTorus([3]float64{0, neckY0 + 0.02, 0}, l.r*0.21, 0.018*scale, 0, 0, 0, 18, 8)

	// Front pressure gauge mounted on upper flange.
	gaugeR := math.Max(0.065, l.r*0.14)
	malcvAddPressureGauge(
		s,
		[3]float64{0, domeBaseY + domeH*0.26, l.flangeR + gaugeR*0.65},
		math.Pi*0.5,
		gaugeR,
		[3]float64{0, domeBaseY + 0.02, l.chamberR * 0.90},
	)

	// Side brass thermometer dial mounted on mid-chamber ring.
	malcvAddPressureGauge(
		s,
		[3]float64{-l.flangeR - gaugeR*0.45, midY, 0},
		math.Pi,
		gaugeR*0.80,
		[3]float64{-l.strutRadius, midY, 0},
	)

	// External gooseneck condenser pipe & side helical cooling coil on +X/-Z side.
	condAng := -math.Pi * 0.22
	ca, sa := math.Cos(condAng), math.Sin(condAng)
	coilCX := ca * (l.flangeR + l.r*0.24)
	coilCZ := sa * (l.flangeR + l.r*0.24)
	goosePts := [][3]float64{
		{ca * l.r * 0.14, neckY1, sa * l.r * 0.14},
		{ca * l.r * 0.42, l.h * 0.99, sa * l.r * 0.42},
		{ca * l.flangeR * 1.02, domeBaseY + domeH*0.55, sa * l.flangeR * 1.02},
		{coilCX, l.chamberTop - 0.04, coilCZ},
	}
	s.metal.addPipePolyline(goosePts, math.Max(0.018, l.r*0.036), 10, true)
	// External helical condenser coil.
	malcvAddHelicalCoil(
		&s.metal, coilCX, coilCZ,
		l.baseTop+0.12, l.chamberTop-0.06,
		l.r*0.13, math.Max(0.012, l.r*0.024),
		6.0, 0, 64,
	)
	// Return pipe from bottom of condenser coil into pedestal base.
	retPts := [][3]float64{
		{coilCX + l.r*0.13, l.baseTop + 0.12, coilCZ},
		{coilCX, l.baseTop * 0.65, coilCZ},
		{ca * l.r * 0.72, l.baseTop * 0.60, sa * l.r * 0.72},
	}
	s.metal.addPipePolyline(retPts, math.Max(0.016, l.r*0.030), 8, true)
}

// ---------------------------------------------------------------------------
// Style 2: Biotank — Industrial Steel Sci-Fi Bio-Specimen Stasis Tank
// ---------------------------------------------------------------------------

func malcvBuildBiotank(s *malcvSlots, opts malcvOptions, rng *rand.Rand) {
	l := malcvComputeLayout(opts)
	scale := l.r / 0.625

	// 1. Heavy octagonal industrial steel pedestal base.
	malcvAddFootprintAnchors(s, l, l.baseTop*0.28)
	s.base.addCylinder([3]float64{0, 0, 0}, [3]float64{0, l.baseTop * 0.30, 0}, l.r*0.95, l.r*0.90, 8, true, true)
	s.base.addCylinder([3]float64{0, l.baseTop * 0.30, 0}, [3]float64{0, l.baseTop * 0.86, 0}, l.r*0.84, l.r*0.80, 16, true, true)
	// Rubber shock-bumper collar around base waist.
	s.accent.addTorus([3]float64{0, l.baseTop * 0.32, 0}, l.r*0.90, 0.024*scale, 0, 0, 0, 16, 8)

	// Forward-jutting laboratory control console with keypad and backlit screen.
	conZ := l.r * 0.78
	conH := l.baseTop * 0.92
	conW := l.r * 0.62
	conD := l.r * 0.34
	s.base.addBox([3]float64{0, conH * 0.44, conZ}, [3]float64{conW, conH * 0.88, conD}, 0, 0, 0)
	// Sloped console head & backlit telemetry display.
	headCenter := [3]float64{0, conH * 0.94, conZ + conD*0.10}
	s.accent.addBox(headCenter, [3]float64{conW * 1.04, 0.08 * scale, conD * 1.05}, 0.48, 0, 0)
	s.dial.addBox([3]float64{0, headCenter[1] + 0.036*scale, headCenter[2] + 0.035*scale}, [3]float64{conW * 0.76, 0.02 * scale, conD * 0.48}, 0.48, 0, 0)
	// Keypad buttons row below display.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * conW * 0.14
		s.glow.addBox([3]float64{bx, headCenter[1] - 0.008*scale, headCenter[2] + conD*0.36}, [3]float64{0.026 * scale, 0.016 * scale, 0.026 * scale}, 0.48, 0, 0)
	}

	// Side pressure valve & drain spigot.
	malcvAddValveWheel(s, [3]float64{l.r * 0.80, l.baseTop * 0.56, 0}, 0, scale*0.92)
	malcvAddDrainSpigot(s, [3]float64{-l.r * 0.80, l.baseTop * 0.44, 0}, math.Pi, scale*0.95)

	// 2. Heavy stainless steel bolted containment flanges + 4 heavy industrial I-beam struts.
	flangeThick := math.Max(0.055, l.h*0.028)
	malcvAddBoltedFlange(s, l.baseTop-flangeThick, l.flangeR*1.04, l.chamberR, flangeThick, 16, &s.metal)
	malcvAddBoltedFlange(s, l.chamberTop, l.flangeR*1.04, l.chamberR, flangeThick, 16, &s.metal)
	malcvAddVerticalStruts(s, l, 4, math.Max(0.024, l.r*0.042), true)

	// 3. Glass chamber, emerald mutagen liquid column, bubbles & suspended bio-specimen core.
	malcvAddGlassAndLiquid(s, l, opts.Fill, rng)
	midY := (l.baseTop + l.chamberTop) * 0.5
	// Top & bottom stainless specimen umbilical mounts.
	s.metal.addCylinder([3]float64{0, l.baseTop, 0}, [3]float64{0, midY - l.r*0.24, 0}, l.r*0.045, l.r*0.032, 10, false, true)
	s.metal.addCylinder([3]float64{0, midY + l.r*0.26, 0}, [3]float64{0, l.chamberTop, 0}, l.r*0.032, l.r*0.050, 10, true, false)
	// Organic suspended bio-core (multi-lobed specimen body + tendrils + bioluminescent nodes).
	s.core.addEllipsoid([3]float64{0, midY, 0}, l.r*0.22, l.r*0.32, l.r*0.20, 16, 12)
	s.core.addEllipsoid([3]float64{0, midY + l.r*0.20, l.r * 0.05}, l.r*0.14, l.r*0.16, l.r*0.14, 14, 10)
	s.core.addEllipsoid([3]float64{0, midY - l.r*0.22, -l.r * 0.04}, l.r*0.13, l.r*0.15, l.r*0.13, 14, 10)
	// 4 curved bio-tendrils radiating from the specimen core.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.Float64()*0.35
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{ca * l.r * 0.14, midY - l.r*0.12, sa * l.r * 0.14},
			{ca * l.r * 0.30, midY - l.r*0.24, sa * l.r * 0.30},
			{ca * l.r * 0.36, midY - l.r*0.42, sa * l.r * 0.36},
			{ca * l.r * 0.24, midY - l.r*0.58, sa * l.r * 0.24},
		}
		s.core.addPipePolyline(pts, math.Max(0.012, l.r*0.022), 7, true)
		// Glowing bioluminescent node near core shoulder.
		s.glow.addSphere([3]float64{ca * l.r * 0.21, midY + l.r*0.05, sa * l.r * 0.21}, l.r*0.032, 8, 6)
	}

	// 4. Industrial domed bulkhead cap, pressure gauge, dual status beacons & braided side hoses.
	domeBaseY := l.chamberTop + flangeThick
	domeH := l.h - domeBaseY
	s.base.addCylinder([3]float64{0, domeBaseY, 0}, [3]float64{0, domeBaseY + domeH*0.42, 0}, l.chamberR*1.08, l.chamberR*0.92, 16, true, true)
	s.base.addDome([3]float64{0, domeBaseY + domeH*0.40, 0}, l.chamberR*0.92, domeH*0.48, 20, 8)
	// Top stainless exhaust/pressure manifold cap.
	capTopY := domeBaseY + domeH*0.96
	s.metal.addCylinder([3]float64{0, domeBaseY + domeH*0.76, 0}, [3]float64{0, capTopY, 0}, l.r*0.26, l.r*0.22, 16, true, true)
	s.accent.addTorus([3]float64{0, capTopY - 0.02, 0}, l.r*0.24, 0.016*scale, 0, 0, 0, 16, 8)

	// Dual glowing status beacon domes on top bulkhead shoulder.
	for _, side := range []float64{-1, 1} {
		bx := side * l.r * 0.42
		by := domeBaseY + domeH*0.44
		s.accent.addCylinder([3]float64{bx, by - 0.03, 0}, [3]float64{bx, by + 0.02, 0}, 0.045*scale, 0.040*scale, 10, true, true)
		s.glow.addDome([3]float64{bx, by + 0.02, 0}, 0.038*scale, 0.055*scale, 12, 6)
	}

	// Front pressure gauge above console.
	gaugeR := math.Max(0.068, l.r*0.13)
	malcvAddPressureGauge(
		s,
		[3]float64{0, domeBaseY + domeH*0.24, l.flangeR + gaugeR*0.60},
		math.Pi*0.5,
		gaugeR,
		[3]float64{0, domeBaseY + domeH*0.18, l.chamberR * 0.94},
	)

	// Twin braided flexible hoses curving down left & right flanks from top manifold to base intake ports.
	for _, side := range []float64{-1, 1} {
		hosePts := [][3]float64{
			{side * l.r * 0.24, domeBaseY + domeH*0.84, -l.r * 0.08},
			{side * l.flangeR * 1.12, domeBaseY + domeH*0.58, -l.r * 0.14},
			{side * l.flangeR * 1.18, (l.baseTop + l.chamberTop) * 0.54, -l.r * 0.18},
			{side * l.flangeR * 1.08, l.baseTop + 0.14, -l.r * 0.16},
			{side * l.r * 0.78, l.baseTop * 0.62, -l.r * 0.12},
		}
		s.accent.addPipePolyline(hosePts, math.Max(0.022, l.r*0.042), 10, true)
		// Metallic ribbed clamp rings along each hose.
		for k := 1; k < len(hosePts)-1; k++ {
			s.metal.addSphere(hosePts[k], math.Max(0.028, l.r*0.052), 10, 8)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Arcane — Carved Obsidian & Gold Runic Mana-Crystal Containment
// ---------------------------------------------------------------------------

func malcvBuildArcane(s *malcvSlots, opts malcvOptions, rng *rand.Rand) {
	l := malcvComputeLayout(opts)
	scale := l.r / 0.60

	// 1. Carved stepped obsidian octagonal plinth with gold corner trim & glowing rune strips.
	malcvAddFootprintAnchors(s, l, l.baseTop*0.26)
	s.base.addCylinder([3]float64{0, 0, 0}, [3]float64{0, l.baseTop * 0.30, 0}, l.r*0.96, l.r*0.90, 8, true, true)
	s.base.addCylinder([3]float64{0, l.baseTop * 0.30, 0}, [3]float64{0, l.baseTop * 0.72, 0}, l.r*0.84, l.r*0.78, 8, true, true)
	s.base.addCylinder([3]float64{0, l.baseTop * 0.72, 0}, [3]float64{0, l.baseTop * 0.90, 0}, l.r*0.88, l.r*0.76, 8, true, true)

	// Ornate gold step mouldings & 4 corner claw-buttresses.
	s.metal.addTorus([3]float64{0, l.baseTop * 0.30, 0}, l.r*0.90, 0.018*scale, 0, 0, 0, 8, 8)
	s.metal.addTorus([3]float64{0, l.baseTop * 0.74, 0}, l.r*0.85, 0.016*scale, 0, 0, 0, 8, 8)
	// Glowing arcane rune ring inlaid around the plinth waist.
	s.glow.addTorus([3]float64{0, l.baseTop * 0.52, 0}, l.r*0.825, 0.014*scale, 0, 0, 0, 8, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{ca * l.r * 0.94, l.baseTop * 0.14, sa * l.r * 0.94},
			{ca * l.r * 0.86, l.baseTop * 0.52, sa * l.r * 0.86},
			{ca * l.r * 0.72, l.baseTop * 0.92, sa * l.r * 0.72},
		}
		s.metal.addPipePolyline(pts, math.Max(0.022, l.r*0.040), 8, true)
	}

	// Arcane etheric pressure valve & drain spigot.
	malcvAddValveWheel(s, [3]float64{l.r * 0.78, l.baseTop * 0.52, 0}, 0, scale*0.88)
	malcvAddDrainSpigot(s, [3]float64{-l.r * 0.78, l.baseTop * 0.44, 0}, math.Pi, scale*0.88)

	// 2. Lower & upper gold-and-bronze bolted containment collars + 4 gold fluted struts.
	flangeThick := math.Max(0.048, l.h*0.026)
	malcvAddBoltedFlange(s, l.baseTop-flangeThick, l.flangeR, l.chamberR, flangeThick, 12, &s.metal)
	malcvAddBoltedFlange(s, l.chamberTop, l.flangeR, l.chamberR, flangeThick, 12, &s.metal)
	malcvAddVerticalStruts(s, l, 4, math.Max(0.018, l.r*0.032), false)

	// 3. Glass chamber, glowing sapphire ether, bubbles & floating faceted mana crystal + brass arc rings.
	malcvAddGlassAndLiquid(s, l, opts.Fill, rng)
	midY := (l.baseTop + l.chamberTop) * 0.5
	// Floating double-terminated faceted mana crystal (bipyramid with hexagonal center prism).
	crysR := l.liquidR * 0.34
	crysH := (l.chamberTop - l.baseTop) * 0.44
	s.core.addCrystal([3]float64{0, midY, 0}, crysR, crysH, 6, rng.Float64()*math.Pi)
	// 3 smaller orbiting crystal shards.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + rng.Float64()*0.4
		sy := midY + (float64(i)-1.0)*crysH*0.26
		sr := l.liquidR * 0.62
		s.core.addCrystal([3]float64{math.Cos(ang) * sr, sy, math.Sin(ang) * sr}, crysR*0.28, crysH*0.28, 5, ang)
	}
	// Two tilted intersecting brass/gold arc rings orbiting the floating mana crystal.
	ringR := l.liquidR * 0.76
	s.metal.addTorus([3]float64{0, midY, 0}, ringR, math.Max(0.010, l.r*0.018), 0.58, 0.35, 0.20, 28, 8)
	s.metal.addTorus([3]float64{0, midY, 0}, ringR*0.86, math.Max(0.009, l.r*0.016), -0.62, 1.10, -0.25, 28, 8)
	// Horizontal glowing etheric containment ring.
	s.glow.addTorus([3]float64{0, midY, 0}, l.strutRadius*1.02, math.Max(0.010, l.r*0.018), 0, 0, 0, 32, 6)

	// 4. Carved obsidian dome cap, gold finial spire, etheric collector arcs & astral gauge dial.
	domeBaseY := l.chamberTop + flangeThick
	domeH := l.h - domeBaseY
	s.base.addDome([3]float64{0, domeBaseY, 0}, l.chamberR*1.04, domeH*0.54, 16, 8)
	// Ornate gold spire finial reaching full height.
	spireY0 := domeBaseY + domeH*0.48
	spireY1 := domeBaseY + domeH*0.96
	s.metal.addCylinder([3]float64{0, spireY0, 0}, [3]float64{0, spireY1, 0}, l.r*0.16, l.r*0.02, 8, true, true)
	s.glow.addSphere([3]float64{0, spireY1, 0}, l.r*0.065, 12, 8)
	// Hovering glowing halo ring around spire.
	s.glow.addTorus([3]float64{0, domeBaseY + domeH*0.74, 0}, l.r*0.24, 0.012*scale, 0, 0, 0, 24, 6)

	// 3 curving gold etheric collector arcs framing the dome.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi*0.16
		ca, sa := math.Cos(ang), math.Sin(ang)
		arcPts := [][3]float64{
			{ca * l.flangeR * 0.96, domeBaseY + 0.02, sa * l.flangeR * 0.96},
			{ca * l.flangeR * 1.12, domeBaseY + domeH*0.42, sa * l.flangeR * 1.12},
			{ca * l.r * 0.46, domeBaseY + domeH*0.76, sa * l.r * 0.46},
			{ca * l.r * 0.14, domeBaseY + domeH*0.66, sa * l.r * 0.14},
		}
		s.metal.addPipePolyline(arcPts, math.Max(0.016, l.r*0.028), 8, true)
	}

	// Front astral pressure gauge dial.
	gaugeR := math.Max(0.064, l.r*0.13)
	malcvAddPressureGauge(
		s,
		[3]float64{0, domeBaseY + domeH*0.24, l.flangeR + gaugeR*0.60},
		math.Pi*0.5,
		gaugeR,
		[3]float64{0, domeBaseY + 0.03, l.chamberR * 0.90},
	)
}

// ---------------------------------------------------------------------------
// Geometry Builder Primitives (malcv-prefixed)
// ---------------------------------------------------------------------------

type malcvBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *malcvBuilder) translateY(dy float64) {
	if dy == 0 {
		return
	}
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *malcvBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *malcvBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := malcvNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *malcvBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *malcvBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *malcvBuilder) addBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	faces := [6]struct {
		n     [3]float64
		verts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := malcvRotXYZ(f.n, rx, ry, rz)
		var ids [4]uint32
		for i, lv := range f.verts {
			rv := malcvRotXYZ(lv, rx, ry, rz)
			p := [3]float64{center[0] + rv[0], center[1] + rv[1], center[2] + rv[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *malcvBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := malcvSub3(p1, p0)
	length := malcvLen3(axis)
	if length < 1e-7 {
		return
	}
	up := malcvScale3(axis, 1.0/length)
	ref := [3]float64{1, 0, 0}
	if math.Abs(malcvDot3(up, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := malcvNorm3(malcvCross3(up, ref))
	vAxis := malcvCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := malcvAdd3(malcvScale3(uAxis, ca), malcvScale3(vAxis, sa))
		n := malcvNorm3(malcvAdd3(radial, malcvScale3(up, slope)))
		v0 := malcvAdd3(p0, malcvScale3(radial, r0))
		v1 := malcvAdd3(p1, malcvScale3(radial, r1))
		b.addVert(v0, n, u, 0)
		b.addVert(v1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		c := a + 1
		d := a + 2
		e := a + 3
		b.addQuad(a, d, e, c)
	}

	if cap0 && r0 > 1e-6 {
		n0 := malcvScale3(up, -1)
		ctr := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := malcvAdd3(malcvScale3(uAxis, ca), malcvScale3(vAxis, sa))
			v := malcvAdd3(p0, malcvScale3(radial, r0))
			b.addVert(v, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(ctr, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		ctr := b.addVert(p1, up, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := malcvAdd3(malcvScale3(uAxis, ca), malcvScale3(vAxis, sa))
			v := malcvAdd3(p1, malcvScale3(radial, r1))
			b.addVert(v, up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(ctr, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *malcvBuilder) addSphere(center [3]float64, radius float64, segs, rings int) {
	b.addEllipsoid(center, radius, radius, radius, segs, rings)
}

func (b *malcvBuilder) addEllipsoid(center [3]float64, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + lx*rx, center[1] + ly*ry, center[2] + lz*rz}
			n := [3]float64{lx / math.Max(1e-6, rx), ly / math.Max(1e-6, ry), lz / math.Max(1e-6, rz)}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *malcvBuilder) addDome(baseCenter [3]float64, radius, height float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi * 0.5 // 0 = apex, pi/2 = equator
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lx, ly, lz := sp*ct, cp, sp*st
			p := [3]float64{baseCenter[0] + lx*radius, baseCenter[1] + ly*height, baseCenter[2] + lz*radius}
			n := [3]float64{lx / math.Max(1e-6, radius), ly / math.Max(1e-6, height), lz / math.Max(1e-6, radius)}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *malcvBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			rp := malcvRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := malcvRotXYZ(ln, tiltX, tiltY, tiltZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			b.addVert(p, rn, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *malcvBuilder) addPipePolyline(pts [][3]float64, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.addCylinder(pts[i], pts[i+1], radius, radius, segs, capEnds && i == 0, capEnds && i == len(pts)-2)
		if i > 0 {
			b.addSphere(pts[i], radius*1.04, segs, 6)
		}
	}
}

// addCrystal builds a sharp-faceted double-terminated mana crystal centered at center.
func (b *malcvBuilder) addCrystal(center [3]float64, radius, height float64, sides int, yaw float64) {
	if sides < 4 {
		sides = 4
	}
	halfH := height * 0.5
	waistH := height * 0.22
	topApex := [3]float64{center[0], center[1] + halfH, center[2]}
	botApex := [3]float64{center[0], center[1] - halfH, center[2]}

	topRing := make([][3]float64, sides)
	botRing := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := yaw + float64(i)*2.0*math.Pi/float64(sides)
		x := center[0] + math.Cos(ang)*radius
		z := center[2] + math.Sin(ang)*radius
		topRing[i] = [3]float64{x, center[1] + waistH, z}
		botRing[i] = [3]float64{x, center[1] - waistH, z}
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		// Center prism facet.
		nMid := malcvFaceNormal(botRing[i], botRing[next], topRing[next])
		v0 := b.addVert(botRing[i], nMid, u0, 0.3)
		v1 := b.addVert(botRing[next], nMid, u1, 0.3)
		v2 := b.addVert(topRing[next], nMid, u1, 0.7)
		v3 := b.addVert(topRing[i], nMid, u0, 0.7)
		b.addQuad(v0, v1, v2, v3)

		// Upper pyramid facet.
		nTop := malcvFaceNormal(topRing[i], topRing[next], topApex)
		t0 := b.addVert(topRing[i], nTop, u0, 0.7)
		t1 := b.addVert(topRing[next], nTop, u1, 0.7)
		t2 := b.addVert(topApex, nTop, (u0+u1)*0.5, 1.0)
		b.addTri(t0, t1, t2)

		// Lower pyramid facet.
		nBot := malcvFaceNormal(botRing[next], botRing[i], botApex)
		b0 := b.addVert(botRing[next], nBot, u1, 0.3)
		b1 := b.addVert(botRing[i], nBot, u0, 0.3)
		b2 := b.addVert(botApex, nBot, (u0+u1)*0.5, 0.0)
		b.addTri(b0, b1, b2)
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers (malcv-prefixed)
// ---------------------------------------------------------------------------

func malcvRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = c*x-s*y, s*x+c*y
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = c*y-s*z, s*y+c*z
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func malcvAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func malcvSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func malcvScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func malcvDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func malcvCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func malcvLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func malcvNorm3(a [3]float64) [3]float64 {
	l := malcvLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func malcvFaceNormal(a, b, c [3]float64) [3]float64 {
	return malcvNorm3(malcvCross3(malcvSub3(b, a), malcvSub3(c, a)))
}

func malcvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
