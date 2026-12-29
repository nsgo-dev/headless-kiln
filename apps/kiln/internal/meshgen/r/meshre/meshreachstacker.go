package meshre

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrstkDefaultStyle  = "container"
	mrstkDefaultWidth  = 4.2
	mrstkDefaultDepth  = 11.4
	mrstkDefaultHeight = 4.6
	mrstkDefaultElev   = 24.0
	mrstkDefaultLit    = true
	mrstkDefaultSeed   = int64(1)

	mrstkMinElev = 5.0
	mrstkMaxElev = 60.0
)

var MeshreachstackerCommand = &clikit.Command{
	Name:    "meshreachstacker",
	Summary: "Generate procedural seaport container reach stacker, timber log-handler stacker, and steel-mill coil handler GLBs (container, timber, coil)",
	Define:  mrstkDefine,
}

type mrstkOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	elev   float64
	lit    bool
	seed   int64
}

type mrstkReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrstkResult struct {
	clikit.Result
	mrstkReport
}

func mrstkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		elev    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrstkDefaultStyle, "reach stacker `style`: container, timber, or coil")
	fs.Float64Var(&width, "width", mrstkDefaultWidth, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mrstkDefaultDepth, "overall vehicle `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mrstkDefaultHeight, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&elev, "elev", mrstkDefaultElev, "telescoping boom elevation `angle` in degrees (5..60)")
	fs.BoolVar(&lit, "lit", mrstkDefaultLit, "enable glowing boom work floodlights, headlights, and amber warning beacon")
	fs.Int64Var(&seed, "seed", mrstkDefaultSeed, "deterministic PRNG `seed` for tire tread phase and subtle industrial detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh reachstacker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh reachstacker needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mrstkValidStyle(styleNorm) {
			return clikit.Usagef("-style must be container, timber, or coil, got %q", style)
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
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mrstkMinElev || elev > mrstkMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mrstkMinElev, mrstkMaxElev, elev)
		}

		opts := mrstkOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			elev:   elev,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mrstkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrstkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshreachstacker"},
			mrstkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, elev=%.1f, lit=%t, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Elev, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrstkValidStyle(s string) bool {
	switch s {
	case "container", "timber", "coil":
		return true
	default:
		return false
	}
}

func mrstkResolveOptions(opts mrstkOptions) mrstkOptions {
	if opts.style == "" {
		opts.style = mrstkDefaultStyle
	}
	if opts.width <= 0 {
		opts.width = mrstkDefaultWidth
	}
	if opts.depth <= 0 {
		opts.depth = mrstkDefaultDepth
	}
	if opts.height <= 0 {
		opts.height = mrstkDefaultHeight
	}
	if opts.elev < mrstkMinElev {
		opts.elev = mrstkMinElev
	} else if opts.elev > mrstkMaxElev {
		opts.elev = mrstkMaxElev
	}
	return opts
}

type mrstkPalette struct {
	chassis scenemodel.Material
	boom    scenemodel.Material
	chrome  scenemodel.Material
	tire    scenemodel.Material
	glass   scenemodel.Material
	hazard  scenemodel.Material
	lamp    scenemodel.Material
}

func mrstkMaterialsForStyle(style string, lit bool) mrstkPalette {
	var pal mrstkPalette

	pal.chrome = scenemodel.Material{
		Name:      "reachstacker_hydraulic_chrome",
		BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.96,
	}
	pal.tire = scenemodel.Material{
		Name:      "reachstacker_port_tire_rubber",
		BaseColor: math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.08, W: 1.0},
		Roughness: 0.90,
		Metallic:  0.02,
	}
	pal.glass = scenemodel.Material{
		Name:      "reachstacker_cab_tinted_glass",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.30, W: 0.88},
		Roughness: 0.08,
		Metallic:  0.12,
	}

	lampEmissive := math3d.Vec3{X: 0.06, Y: 0.04, Z: 0.01}
	if lit {
		lampEmissive = math3d.Vec3{X: 2.60, Y: 1.85, Z: 0.55}
	}
	pal.lamp = scenemodel.Material{
		Name:      "reachstacker_work_lamps_beacon",
		BaseColor: math3d.Vec4{X: 0.98, Y: 0.78, Z: 0.28, W: 1.0},
		Roughness: 0.16,
		Metallic:  0.08,
		Emissive:  lampEmissive,
	}

	switch style {
	case "timber":
		pal.chassis = scenemodel.Material{
			Name:      "reachstacker_forestry_yellow",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.62, Z: 0.10, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.22,
		}
		pal.boom = scenemodel.Material{
			Name:      "reachstacker_timber_gunmetal",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.19, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.68,
		}
		pal.hazard = scenemodel.Material{
			Name:      "reachstacker_forestry_hazard",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.42, Z: 0.06, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.12,
		}
	case "coil":
		pal.chassis = scenemodel.Material{
			Name:      "reachstacker_mill_orange",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.34, Z: 0.09, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.26,
		}
		pal.boom = scenemodel.Material{
			Name:      "reachstacker_forged_charcoal",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.17, Z: 0.20, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.76,
		}
		pal.hazard = scenemodel.Material{
			Name:      "reachstacker_mill_hazard_yellow",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.10, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.14,
		}
	default: // container
		pal.chassis = scenemodel.Material{
			Name:      "reachstacker_port_red_steel",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.12, Z: 0.11, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.24,
		}
		pal.boom = scenemodel.Material{
			Name:      "reachstacker_gunmetal_boom",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.20, W: 1.0},
			Roughness: 0.48,
			Metallic:  0.72,
		}
		pal.hazard = scenemodel.Material{
			Name:      "reachstacker_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.76, Z: 0.09, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.14,
		}
	}

	return pal
}

type mrstkBuilder struct {
	rng     *rand.Rand
	chassis *mrstkSubmesh
	boom    *mrstkSubmesh
	chrome  *mrstkSubmesh
	tire    *mrstkSubmesh
	glass   *mrstkSubmesh
	hazard  *mrstkSubmesh
	lamp    *mrstkSubmesh
}

func mrstkNewBuilder(seed int64) *mrstkBuilder {
	return &mrstkBuilder{
		rng:     rand.New(rand.NewSource(seed)),
		chassis: &mrstkSubmesh{},
		boom:    &mrstkSubmesh{},
		chrome:  &mrstkSubmesh{},
		tire:    &mrstkSubmesh{},
		glass:   &mrstkSubmesh{},
		hazard:  &mrstkSubmesh{},
		lamp:    &mrstkSubmesh{},
	}
}

func (b *mrstkBuilder) jitter(amp float64) float64 {
	return (b.rng.Float64()*2 - 1) * amp
}

func mrstkBuildScene(opts mrstkOptions) (*scenemodel.Built, mrstkReport, error) {
	cfg := mrstkResolveOptions(opts)
	b := mrstkNewBuilder(cfg.seed)

	switch cfg.style {
	case "container", "timber", "coil":
		b.buildReachStacker(cfg)
	default:
		return nil, mrstkReport{}, fmt.Errorf("gen mesh reachstacker: unsupported style %q", cfg.style)
	}

	pal := mrstkMaterialsForStyle(cfg.style, cfg.lit)
	type mrstkGroup struct {
		mesh *mrstkSubmesh
		mat  scenemodel.Material
	}
	groups := []mrstkGroup{
		{b.chassis, pal.chassis},
		{b.boom, pal.boom},
		{b.chrome, pal.chrome},
		{b.tire, pal.tire},
		{b.glass, pal.glass},
		{b.hazard, pal.hazard},
		{b.lamp, pal.lamp},
	}

	// Scale canonical geometry to requested width, height, and depth while preserving unit normals.
	sx := cfg.width / mrstkDefaultWidth
	sy := cfg.height / mrstkDefaultHeight
	sz := cfg.depth / mrstkDefaultDepth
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
				Indices:   authorwinding.WithArea(g.mesh.positions, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("reach_stacker")
	if err := root.AddChild(node); err != nil {
		return nil, mrstkReport{}, fmt.Errorf("gen mesh reachstacker: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"reach_stacker": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "reach_stacker",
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

	rep := mrstkReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Elev:      cfg.elev,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrstkCleanVec3(bMin),
		BoundsMax: mrstkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrstkWriteGLB(outPath string, opts mrstkOptions) (mrstkReport, error) {
	built, rep, err := mrstkBuildScene(opts)
	if err != nil {
		return mrstkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrstkReport{}, fmt.Errorf("gen mesh reachstacker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrstkReport{}, fmt.Errorf("gen mesh reachstacker: mkdir: %w", err)
	}
	if err := mrstkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrstkReport{}, fmt.Errorf("gen mesh reachstacker: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrstkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshreachstacker-*.tmp")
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

func mrstkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Reach Stacker Geometry Assembly (Canonical Dimensions: W~4.2, D~11.4, H~4.6)
// +Z is forward (front dual drive axle + spreader), -Z is rear (counterweight).
// ============================================================================

func (b *mrstkBuilder) buildReachStacker(cfg mrstkOptions) {
	// Tire geometry parameters (grounded at y = 0).
	frontTireR := 0.90
	frontTireW := 0.44
	rearTireR := 0.86
	rearTireW := 0.48
	if cfg.style == "timber" {
		frontTireR = 0.96
		frontTireW = 0.48
		rearTireR = 0.92
		rearTireW = 0.52
	}

	frontAxleZ := 2.45
	rearAxleZ := -2.85

	// 1. Undercarriage, axles, dual front drive tires, and rear steering tires.
	b.buildUndercarriageAndWheels(cfg, frontAxleZ, rearAxleZ, frontTireR, frontTireW, rearTireR, rearTireW)

	// 2. Main heavy box-girder chassis, side tanks, steps, engine hood, and counterweight.
	b.buildChassisAndCounterweight(cfg, frontAxleZ, rearAxleZ, frontTireR)

	// 3. Elevated sliding panoramic operator cab (plus style-specific FOPS cage or heat shield).
	b.buildOperatorCab(cfg)

	// 4. Rear boom pivot tower, telescoping hydraulic boom, twin chrome lift cylinders, and hoses.
	boomTip, boomDir, boomUp := b.buildBoomAndHydraulics(cfg)

	// 5. Style-specific boom-tip work attachment.
	switch cfg.style {
	case "timber":
		b.buildTimberLogGrapple(cfg, boomTip, boomDir, boomUp)
	case "coil":
		b.buildSteelCoilRam(cfg, boomTip, boomDir, boomUp)
	default:
		b.buildContainerSpreader(cfg, boomTip)
	}
}

func (b *mrstkBuilder) buildUndercarriageAndWheels(
	cfg mrstkOptions,
	frontAxleZ, rearAxleZ float64,
	frontR, frontW, rearR, rearW float64,
) {
	treadCount := 24
	if cfg.style == "timber" {
		treadCount = 20 // Deeper, chunkier forestry chevron lugs.
	}
	lugDepth := 0.045
	if cfg.style == "timber" {
		lugDepth = 0.068
	}

	// Front planetary drive axle beam and differential housing.
	b.boom.addCylinderX(mrstkVec3{0, frontR, frontAxleZ}, 0.24, 3.05, 16)
	b.boom.addSphere(mrstkVec3{0, frontR, frontAxleZ}, 0.36, 14, 10)

	// Dual front drive wheels (inner + outer on each side, 4 massive tires total).
	innerFrontX := 1.24
	outerFrontX := innerFrontX + frontW + 0.07
	for _, side := range []float64{-1, 1} {
		phase := b.jitter(0.25)
		b.addPortWheel(mrstkVec3{side * innerFrontX, frontR, frontAxleZ}, frontR, frontW, treadCount, lugDepth, phase, false, cfg.style == "coil")
		b.addPortWheel(mrstkVec3{side * outerFrontX, frontR, frontAxleZ}, frontR, frontW, treadCount, lugDepth, phase+0.12, true, cfg.style == "coil")
		// Spacer ring between dual tires.
		b.boom.addCylinderX(mrstkVec3{side * (innerFrontX + frontW*0.5 + 0.035), frontR, frontAxleZ}, frontR*0.48, 0.09, 14)
	}

	// Rear heavy steering axle beam, steering knuckles, and hydraulic steering cylinders.
	rearTrackX := 1.48
	b.boom.addBox(mrstkVec3{0, rearR, rearAxleZ}, mrstkVec3{2.55, 0.34, 0.42})
	b.chrome.addCylinderX(mrstkVec3{0, rearR - 0.16, rearAxleZ + 0.28}, 0.055, 2.25, 10)
	b.boom.addCylinderX(mrstkVec3{0, rearR - 0.16, rearAxleZ + 0.28}, 0.085, 1.05, 10)
	for _, side := range []float64{-1, 1} {
		phase := b.jitter(0.30)
		b.addPortWheel(mrstkVec3{side * rearTrackX, rearR, rearAxleZ}, rearR, rearW, treadCount, lugDepth, phase, true, cfg.style == "coil")
		// Steering kingpin yoke.
		b.boom.addBox(mrstkVec3{side * (rearTrackX - rearW*0.5 - 0.10), rearR, rearAxleZ}, mrstkVec3{0.24, 0.44, 0.36})
	}
}

func (b *mrstkBuilder) addPortWheel(center mrstkVec3, radius, width float64, lugs int, lugDepth, phase float64, outerHub, heatShield bool) {
	// Tire carcass (outer radius slightly smaller than radius so lugs touch y=0 cleanly).
	coreR := radius - lugDepth*0.75
	rimR := radius * 0.50

	// Rubber tire barrel with chamfered shoulders.
	b.tire.addTireTorusX(center, coreR, rimR, width, 28)

	// Deep tread lugs around circumference.
	for i := 0; i < lugs; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(lugs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Twin staggered chevron tread bars across tire width.
		for _, sub := range []float64{-0.26, 0.26} {
			offAng := ang
			if sub > 0 {
				offAng += math.Pi / float64(lugs)
			}
			oca, osa := math.Cos(offAng), math.Sin(offAng)
			radial := mrstkVec3{0, oca, osa}
			tangent := mrstkVec3{0, -osa, oca}
			lugCenter := center.add(mrstkVec3{sub * width, 0, 0}).add(radial.scale(coreR + lugDepth*0.25))
			b.tire.addOrientedBox(
				lugCenter,
				mrstkVec3{1, 0, 0},
				radial,
				tangent,
				width*0.42,
				lugDepth*0.95,
				2*math.Pi*coreR/float64(lugs)*0.48,
			)
		}
		_ = ca
		_ = sa
	}

	// Heavy yellow/hazard painted steel wheel rim.
	b.hazard.addCylinderX(center, rimR, width*0.78, 20)
	// Outer rim flange rings.
	b.boom.addCylinderX(mrstkVec3{center.x + width*0.36, center.y, center.z}, rimR*1.04, 0.06, 20)
	b.boom.addCylinderX(mrstkVec3{center.x - width*0.36, center.y, center.z}, rimR*1.04, 0.06, 20)

	// Planetary hubcap and lug nuts on outer-facing wheel side.
	if outerHub {
		sign := 1.0
		if center.x < 0 {
			sign = -1.0
		}
		hubX := center.x + sign*(width*0.42)
		b.boom.addCylinderX(mrstkVec3{hubX, center.y, center.z}, rimR*0.54, 0.16, 16)
		b.chrome.addCylinderX(mrstkVec3{hubX + sign*0.07, center.y, center.z}, rimR*0.28, 0.08, 12)
		// Ring of chrome lug bolts.
		boltR := rimR * 0.72
		for i := 0; i < 10; i++ {
			a := 2 * math.Pi * float64(i) / 10.0
			b.chrome.addCylinderX(mrstkVec3{hubX - sign*0.02, center.y + math.Cos(a)*boltR, center.z + math.Sin(a)*boltR}, 0.032, 0.06, 8)
		}
		if heatShield {
			// Steel-mill reflective wheel hub heat shield plate.
			b.chrome.addCylinderX(mrstkVec3{hubX + sign*0.10, center.y, center.z}, rimR*0.78, 0.03, 18)
		}
	}
}

func (b *mrstkBuilder) buildChassisAndCounterweight(cfg mrstkOptions, frontAxleZ, rearAxleZ, frontTireR float64) {
	// Main longitudinal box-girder chassis frame.
	b.chassis.addBox(mrstkVec3{0, 1.38, -0.30}, mrstkVec3{2.18, 0.92, 6.80})
	// Lower armored belly pan / drivetrain sump.
	b.boom.addBox(mrstkVec3{0, 0.84, -0.20}, mrstkVec3{1.75, 0.24, 5.90})

	// Flared upper side decks and mudguards over front & rear wheels.
	for _, side := range []float64{-1, 1} {
		// Mid-chassis side service pod (fuel tank on left, hydraulic oil reservoir on right).
		b.chassis.addBox(mrstkVec3{side * 1.28, 1.32, -0.25}, mrstkVec3{0.46, 0.72, 2.55})
		// Non-slip dark walkway grate on top of side pods.
		b.boom.addBox(mrstkVec3{side * 1.28, 1.70, -0.25}, mrstkVec3{0.44, 0.05, 2.50})
		// Tank filler cap & sight gauge.
		b.chrome.addCylinderY(mrstkVec3{side * 1.32, 1.76, 0.55}, 0.07, 0.09, 10)

		// Front dual-wheel heavy steel fenders & rubber mudflaps.
		b.chassis.addBox(mrstkVec3{side * 1.54, frontTireR*2 + 0.14, frontAxleZ}, mrstkVec3{1.04, 0.10, 1.35})
		b.boom.addBox(mrstkVec3{side * 1.54, frontTireR*2 + 0.08, frontAxleZ - 0.72}, mrstkVec3{1.02, 0.10, 0.34})
		b.tire.addBox(mrstkVec3{side * 1.54, 0.88, frontAxleZ - 0.94}, mrstkVec3{0.96, 0.76, 0.05})

		// Rear wheel arch fenders.
		b.chassis.addBox(mrstkVec3{side * 1.48, 1.88, rearAxleZ}, mrstkVec3{0.62, 0.10, 1.20})

		// Boarding access ladder steps between front and rear wheels.
		for s := 0; s < 3; s++ {
			stepY := 0.56 + float64(s)*0.34
			b.boom.addBox(mrstkVec3{side * 1.42, stepY, 0.65}, mrstkVec3{0.26, 0.045, 0.52})
		}
		// Ladder vertical side rails.
		b.hazard.addCylinderY(mrstkVec3{side * 1.52, 1.15, 0.38}, 0.024, 1.24, 8)
		b.hazard.addCylinderY(mrstkVec3{side * 1.52, 1.15, 0.92}, 0.024, 1.24, 8)

		// Safety handrails along mid-chassis walkway.
		b.hazard.addCylinderY(mrstkVec3{side * 1.48, 2.15, -1.35}, 0.022, 0.88, 8)
		b.hazard.addCylinderY(mrstkVec3{side * 1.48, 2.15, -0.30}, 0.022, 0.88, 8)
		b.hazard.addCylinderY(mrstkVec3{side * 1.48, 2.15, 0.75}, 0.022, 0.88, 8)
		b.hazard.addCylinderZ(mrstkVec3{side * 1.48, 2.58, -0.30}, 0.022, 2.14, 8)
		b.hazard.addCylinderZ(mrstkVec3{side * 1.48, 2.18, -0.30}, 0.020, 2.14, 8)
	}

	// Front chassis nose bumper, tow shackles, and twin headlights.
	b.boom.addBox(mrstkVec3{0, 1.32, 3.22}, mrstkVec3{2.30, 0.72, 0.34})
	b.hazard.addBox(mrstkVec3{0, 1.02, 3.38}, mrstkVec3{2.18, 0.14, 0.08})
	for _, side := range []float64{-1, 1} {
		// Front headlight pod + glowing lens.
		b.boom.addBox(mrstkVec3{side * 0.96, 1.54, 3.36}, mrstkVec3{0.34, 0.22, 0.16})
		b.lamp.addBox(mrstkVec3{side * 0.96, 1.54, 3.45}, mrstkVec3{0.26, 0.14, 0.04})
		// Front turn indicator.
		b.hazard.addBox(mrstkVec3{side * 1.18, 1.54, 3.38}, mrstkVec3{0.08, 0.16, 0.10})
	}

	// Style-specific front chassis protection.
	if cfg.style == "timber" {
		// Heavy forestry log push-blade / toothed front guard bumper.
		b.boom.addBox(mrstkVec3{0, 1.18, 3.54}, mrstkVec3{2.75, 0.68, 0.20})
		for _, x := range []float64{-1.15, -0.58, 0, 0.58, 1.15} {
			b.hazard.addBox(mrstkVec3{x, 1.18, 3.66}, mrstkVec3{0.10, 0.62, 0.10})
		}
	} else if cfg.style == "coil" {
		// Steel-mill slanted blast-shield front apron.
		b.boom.addBox(mrstkVec3{0, 1.42, 3.46}, mrstkVec3{2.55, 0.92, 0.14})
		b.chrome.addBox(mrstkVec3{0, 1.44, 3.54}, mrstkVec3{2.25, 0.68, 0.05})
	}

	// Rear engine compartment hood, radiator grille louvers, and vertical exhaust stack.
	b.chassis.addBox(mrstkVec3{0, 2.02, -2.15}, mrstkVec3{2.10, 0.72, 2.45})
	// Side engine cooling intake louvers.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 5; k++ {
			b.boom.addBox(mrstkVec3{side * 1.07, 1.84 + float64(k)*0.11, -2.10}, mrstkVec3{0.05, 0.04, 1.45})
		}
	}
	// Vertical exhaust muffler & curved chrome tailpipe on right rear deck.
	b.boom.addCylinderY(mrstkVec3{0.84, 2.74, -2.30}, 0.13, 0.86, 12)
	b.chrome.addCylinderY(mrstkVec3{0.84, 3.38, -2.30}, 0.065, 0.54, 12)
	b.chrome.addCylinderSegment(mrstkVec3{0.84, 3.64, -2.30}, mrstkVec3{0.96, 3.74, -2.44}, 0.065, 0.060, 10)
	// Air intake pre-cleaner canister on left rear deck.
	b.boom.addCylinderY(mrstkVec3{-0.84, 2.66, -2.20}, 0.16, 0.64, 12)
	b.boom.addCylinderY(mrstkVec3{-0.84, 3.06, -2.20}, 0.19, 0.16, 12)

	// Massive cast-steel rear counterweight with stepped profile and hazard-striped rear bumper.
	b.chassis.addBox(mrstkVec3{0, 1.62, -3.76}, mrstkVec3{2.56, 1.38, 1.12})
	b.chassis.addBox(mrstkVec3{0, 1.44, -4.40}, mrstkVec3{2.36, 1.06, 0.34})
	// Heavy dark rubber rear dock-bumper pads.
	b.tire.addBox(mrstkVec3{-0.92, 1.24, -4.60}, mrstkVec3{0.34, 0.42, 0.12})
	b.tire.addBox(mrstkVec3{0.92, 1.24, -4.60}, mrstkVec3{0.34, 0.42, 0.12})
	// Hazard-striped rear warning bar (alternating yellow & dark steel blocks).
	for i := 0; i < 9; i++ {
		x := -1.04 + float64(i)*0.26
		if i%2 == 0 {
			b.hazard.addBox(mrstkVec3{x, 1.04, -4.59}, mrstkVec3{0.25, 0.22, 0.08})
		} else {
			b.boom.addBox(mrstkVec3{x, 1.04, -4.59}, mrstkVec3{0.25, 0.22, 0.08})
		}
	}
	// Rear radiator exhaust grille & tail/reverse lamps.
	b.boom.addBox(mrstkVec3{0, 1.94, -4.34}, mrstkVec3{1.48, 0.56, 0.08})
	for _, side := range []float64{-1, 1} {
		b.lamp.addBox(mrstkVec3{side * 0.96, 1.92, -4.58}, mrstkVec3{0.22, 0.14, 0.06})
	}
	// Rear tow pin & clevis.
	b.chrome.addCylinderY(mrstkVec3{0, 1.28, -4.58}, 0.05, 0.34, 10)
}

func (b *mrstkBuilder) buildOperatorCab(cfg mrstkOptions) {
	// Sliding cab longitudinal steel tracks atop mid-front chassis.
	cabZ := 0.72
	cabBaseY := 1.92
	for _, side := range []float64{-1, 1} {
		b.boom.addBox(mrstkVec3{side * 0.62, cabBaseY - 0.04, 0.55}, mrstkVec3{0.12, 0.10, 2.55})
		b.chrome.addBox(mrstkVec3{side * 0.62, cabBaseY + 0.02, 0.55}, mrstkVec3{0.06, 0.03, 2.48})
	}

	// Cab lower floor tub & isolation mounts.
	b.boom.addBox(mrstkVec3{0, cabBaseY + 0.12, cabZ}, mrstkVec3{1.48, 0.24, 1.76})
	// Cab rear structural bulkhead & lower side doors.
	b.chassis.addBox(mrstkVec3{0, cabBaseY + 0.88, cabZ - 0.78}, mrstkVec3{1.48, 1.48, 0.18})
	for _, side := range []float64{-1, 1} {
		b.chassis.addBox(mrstkVec3{side * 0.71, cabBaseY + 0.44, cabZ + 0.02}, mrstkVec3{0.08, 0.54, 1.56})
		// Door handle.
		b.chrome.addBox(mrstkVec3{side * 0.77, cabBaseY + 0.54, cabZ - 0.18}, mrstkVec3{0.04, 0.05, 0.18})
	}
	// Lower front dashboard apron.
	b.chassis.addBox(mrstkVec3{0, cabBaseY + 0.44, cabZ + 0.86}, mrstkVec3{1.44, 0.50, 0.14})

	// Four slender cab corner pillars (A-pillars sloped slightly backward, B-pillars vertical).
	roofY := cabBaseY + 1.64
	for _, side := range []float64{-1, 1} {
		b.boom.addCylinderSegment(
			mrstkVec3{side * 0.70, cabBaseY + 0.66, cabZ + 0.88},
			mrstkVec3{side * 0.68, roofY, cabZ + 0.64},
			0.05, 0.045, 8,
		)
		b.boom.addCylinderSegment(
			mrstkVec3{side * 0.70, cabBaseY + 0.66, cabZ - 0.74},
			mrstkVec3{side * 0.68, roofY, cabZ - 0.74},
			0.055, 0.05, 8,
		)
	}

	// Panoramic tinted cab glass: sloped front windshield, side windows, rear window, and roof skylight.
	// Front windshield (tilted back ~13 deg for upward container sightline).
	b.glass.addOrientedBox(
		mrstkVec3{0, cabBaseY + 1.15, cabZ + 0.76},
		mrstkVec3{1, 0, 0},
		mrstkVec3{0, 0.974, -0.225},
		mrstkVec3{0, 0.225, 0.974},
		1.32, 0.98, 0.05,
	)
	// Side panoramic windows.
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(mrstkVec3{side * 0.70, cabBaseY + 1.14, cabZ - 0.02}, mrstkVec3{0.04, 0.92, 1.38})
	}
	// Roof skylight window (for high container stacking visibility).
	b.glass.addBox(mrstkVec3{0, roofY + 0.03, cabZ + 0.18}, mrstkVec3{1.14, 0.05, 0.84})

	// Interior operator seat & control console silhouette visible through tinted glass.
	b.boom.addBox(mrstkVec3{0, cabBaseY + 0.66, cabZ - 0.20}, mrstkVec3{0.56, 0.44, 0.52})
	b.boom.addBox(mrstkVec3{0, cabBaseY + 1.06, cabZ - 0.42}, mrstkVec3{0.52, 0.56, 0.14})
	b.boom.addBox(mrstkVec3{0, cabBaseY + 0.78, cabZ + 0.46}, mrstkVec3{0.92, 0.34, 0.32})
	b.chrome.addCylinderSegment(mrstkVec3{0, cabBaseY + 0.86, cabZ + 0.40}, mrstkVec3{0, cabBaseY + 1.06, cabZ + 0.24}, 0.03, 0.03, 8)

	// Cab roof frame & rear HVAC pod.
	b.chassis.addBox(mrstkVec3{0, roofY + 0.04, cabZ - 0.48}, mrstkVec3{1.48, 0.12, 0.64})
	b.chassis.addBox(mrstkVec3{0, roofY + 0.04, cabZ + 0.62}, mrstkVec3{1.44, 0.10, 0.16})
	for _, side := range []float64{-1, 1} {
		b.chassis.addBox(mrstkVec3{side * 0.66, roofY + 0.04, cabZ + 0.16}, mrstkVec3{0.16, 0.10, 0.92})
		// Wing mirrors on chrome arms.
		b.chrome.addCylinderSegment(mrstkVec3{side * 0.74, cabBaseY + 1.34, cabZ + 0.68}, mrstkVec3{side * 1.04, cabBaseY + 1.42, cabZ + 0.84}, 0.018, 0.018, 8)
		b.boom.addBox(mrstkVec3{side * 1.06, cabBaseY + 1.32, cabZ + 0.86}, mrstkVec3{0.06, 0.34, 0.18})
		b.glass.addBox(mrstkVec3{side * 1.06, cabBaseY + 1.32, cabZ + 0.76}, mrstkVec3{0.05, 0.30, 0.02})
		// Cab roof forward work floodlights.
		b.boom.addBox(mrstkVec3{side * 0.48, roofY + 0.16, cabZ + 0.64}, mrstkVec3{0.20, 0.14, 0.14})
		b.lamp.addBox(mrstkVec3{side * 0.48, roofY + 0.16, cabZ + 0.72}, mrstkVec3{0.16, 0.10, 0.03})
	}
	// Roof HVAC condenser housing.
	b.boom.addBox(mrstkVec3{0, roofY + 0.20, cabZ - 0.52}, mrstkVec3{0.92, 0.22, 0.54})

	// Amber rotating roof warning beacon on short mast.
	beaconZ := cabZ - 0.54
	beaconY := roofY + 0.46
	if cfg.style == "coil" {
		// Tall rear warning beacon mast for steel-mill visibility.
		beaconZ = -3.55
		beaconY = 3.25
		b.chrome.addCylinderY(mrstkVec3{0, 2.75, beaconZ}, 0.032, 0.92, 8)
	} else {
		b.chrome.addCylinderY(mrstkVec3{0, roofY + 0.36, beaconZ}, 0.028, 0.16, 8)
	}
	b.boom.addCylinderY(mrstkVec3{0, beaconY - 0.07, beaconZ}, 0.095, 0.06, 12)
	b.lamp.addCylinderY(mrstkVec3{0, beaconY + 0.04, beaconZ}, 0.082, 0.18, 14)
	b.lamp.addSphere(mrstkVec3{0, beaconY + 0.13, beaconZ}, 0.080, 12, 8)

	// Style-specific cab armor / heat shielding.
	if cfg.style == "timber" {
		// Heavy FOPS/ROPS external steel protective guard cage over windshield and roof.
		for _, side := range []float64{-1, 1} {
			b.boom.addCylinderSegment(mrstkVec3{side * 0.78, cabBaseY + 0.64, cabZ + 0.96}, mrstkVec3{side * 0.78, roofY + 0.16, cabZ + 0.72}, 0.036, 0.036, 8)
			b.boom.addCylinderSegment(mrstkVec3{side * 0.78, roofY + 0.16, cabZ + 0.72}, mrstkVec3{side * 0.78, roofY + 0.16, cabZ - 0.76}, 0.036, 0.036, 8)
		}
		for i := 0; i < 5; i++ {
			t := float64(i) / 4.0
			y := (cabBaseY + 0.74) + t*(roofY+0.12-(cabBaseY+0.74))
			z := (cabZ + 0.94) + t*((cabZ+0.72)-(cabZ+0.94))
			b.boom.addCylinderX(mrstkVec3{0, y, z}, 0.022, 1.56, 8)
		}
		for i := 0; i < 4; i++ {
			z := (cabZ - 0.50) + float64(i)*0.38
			b.boom.addCylinderX(mrstkVec3{0, roofY + 0.16, z}, 0.024, 1.56, 8)
		}
	} else if cfg.style == "coil" {
		// Heat-shielded reflective canopy & slotted thermal visor over windshield.
		b.chrome.addBox(mrstkVec3{0, roofY + 0.24, cabZ + 0.12}, mrstkVec3{1.66, 0.06, 1.62})
		for _, side := range []float64{-1, 1} {
			b.boom.addCylinderY(mrstkVec3{side * 0.76, roofY + 0.14, cabZ + 0.68}, 0.028, 0.22, 8)
			b.boom.addCylinderY(mrstkVec3{side * 0.76, roofY + 0.14, cabZ - 0.56}, 0.028, 0.22, 8)
		}
		// Horizontal steel heat-visor louver bars across upper windshield.
		for i := 0; i < 4; i++ {
			y := cabBaseY + 1.05 + float64(i)*0.16
			z := cabZ + 0.90 - float64(i)*0.036
			b.chrome.addBox(mrstkVec3{0, y, z}, mrstkVec3{1.44, 0.035, 0.09})
		}
	}
}

func (b *mrstkBuilder) buildBoomAndHydraulics(cfg mrstkOptions) (mrstkVec3, mrstkVec3, mrstkVec3) {
	// Rear twin heavy gantry towers supporting the main boom pivot pin.
	pivotY := 2.86
	pivotZ := -2.65
	for _, side := range []float64{-1, 1} {
		// Tapered A-frame gantry cheek plates.
		b.chassis.addBox(mrstkVec3{side * 0.66, 2.38, -2.65}, mrstkVec3{0.22, 1.24, 1.12})
		b.boom.addBox(mrstkVec3{side * 0.66, 2.94, -2.65}, mrstkVec3{0.26, 0.42, 0.58})
	}
	// Main rear boom pivot axle pin.
	b.chrome.addCylinderX(mrstkVec3{0, pivotY, pivotZ}, 0.13, 1.62, 14)

	// Boom direction vectors from elevation angle (-elev degrees).
	rad := cfg.elev * math.Pi / 180.0
	boomDir := mrstkVec3{0, math.Sin(rad), math.Cos(rad)}.norm()
	boomRight := mrstkVec3{1, 0, 0}
	boomUp := boomRight.cross(boomDir).norm()

	// Outer welded box-section boom stage.
	outerLen := 4.85
	outerCenter := mrstkVec3{0, pivotY, pivotZ}.add(boomDir.scale(outerLen * 0.44))
	b.boom.addOrientedBox(outerCenter, boomRight, boomUp, boomDir, 0.92, 0.78, outerLen)
	// Rear boom counterweight overhang cap behind pivot.
	rearCapCenter := mrstkVec3{0, pivotY, pivotZ}.add(boomDir.scale(-0.48))
	b.boom.addOrientedBox(rearCapCenter, boomRight, boomUp, boomDir, 0.96, 0.82, 0.42)
	// Reinforced collar ring at front mouth of outer boom.
	collarCenter := mrstkVec3{0, pivotY, pivotZ}.add(boomDir.scale(outerLen * 0.92))
	b.hazard.addOrientedBox(collarCenter, boomRight, boomUp, boomDir, 1.02, 0.88, 0.24)

	// Inner telescoping boom stage extending forward.
	innerExt := 2.45
	if cfg.style == "timber" {
		innerExt = 2.10
	} else if cfg.style == "coil" {
		innerExt = 1.95
	}
	innerStart := mrstkVec3{0, pivotY, pivotZ}.add(boomDir.scale(outerLen * 0.88))
	innerCenter := innerStart.add(boomDir.scale(innerExt * 0.5))
	b.boom.addOrientedBox(innerCenter, boomRight, boomUp, boomDir, 0.70, 0.58, innerExt)

	// Polished chrome wear guide rails along inner boom sides.
	for _, side := range []float64{-1, 1} {
		railCenter := innerCenter.add(boomRight.scale(side * 0.365))
		b.chrome.addOrientedBox(railCenter, boomRight, boomUp, boomDir, 0.03, 0.10, innerExt*0.92)
	}

	// Boom head clevis & twin boom-tip work floodlights.
	boomTip := innerStart.add(boomDir.scale(innerExt))
	b.boom.addOrientedBox(boomTip, boomRight, boomUp, boomDir, 0.84, 0.66, 0.44)
	for _, side := range []float64{-1, 1} {
		lampPos := boomTip.add(boomRight.scale(side * 0.50)).add(boomUp.scale(-0.12))
		b.boom.addBox(lampPos, mrstkVec3{0.16, 0.16, 0.20})
		b.lamp.addBox(lampPos.add(mrstkVec3{0, -0.04, 0.11}), mrstkVec3{0.12, 0.10, 0.04})
	}

	// Twin massive hydraulic lift cylinders spanning mid-chassis trunnions to outer boom underside lugs.
	boomAttachBase := mrstkVec3{0, pivotY, pivotZ}.add(boomDir.scale(2.95)).add(boomUp.scale(-0.44))
	for _, side := range []float64{-1, 1} {
		baseTrunnion := mrstkVec3{side * 0.74, 1.72, 1.65}
		boomLug := boomAttachBase.add(boomRight.scale(side * 0.56))

		// Trunnion brackets.
		b.boom.addBox(baseTrunnion, mrstkVec3{0.24, 0.26, 0.32})
		b.boom.addBox(boomLug, mrstkVec3{0.22, 0.26, 0.30})
		b.chrome.addCylinderX(baseTrunnion, 0.065, 0.30, 10)
		b.chrome.addCylinderX(boomLug, 0.065, 0.28, 10)

		// Lower hydraulic barrel (60% of span) + upper polished chrome piston rod (45% of span).
		cylVec := boomLug.sub(baseTrunnion)
		barrelEnd := baseTrunnion.add(cylVec.scale(0.58))
		b.chassis.addCylinderSegment(baseTrunnion, barrelEnd, 0.145, 0.145, 14)
		// Gland seal collar at barrel top.
		b.boom.addCylinderSegment(
			baseTrunnion.add(cylVec.scale(0.55)),
			baseTrunnion.add(cylVec.scale(0.61)),
			0.165, 0.165, 14,
		)
		// Polished chrome piston rod.
		b.chrome.addCylinderSegment(barrelEnd, boomLug, 0.095, 0.095, 14)
	}

	// Flexible hydraulic hose bundle festooned along the left side of the boom.
	hosePts := []mrstkVec3{
		mrstkVec3{-0.52, 2.25, -2.40},
		mrstkVec3{-0.54, pivotY + 0.18, pivotZ + 0.45},
		mrstkVec3{-0.54, pivotY, pivotZ}.add(boomDir.scale(2.4)).add(boomUp.scale(0.18)),
		mrstkVec3{-0.50, pivotY, pivotZ}.add(boomDir.scale(4.6)).add(boomUp.scale(0.10)),
		boomTip.add(boomRight.scale(-0.44)).add(boomUp.scale(0.12)),
	}
	hoseRadii := []float64{0.042, 0.042, 0.040, 0.038, 0.036}
	b.tire.addTube(hosePts, hoseRadii, 8, true, true)

	return boomTip, boomDir, boomUp
}

func (b *mrstkBuilder) buildContainerSpreader(cfg mrstkOptions, boomTip mrstkVec3) {
	// Slewing rotator head & damping yoke suspended vertically from boom tip.
	yokeTop := boomTip.add(mrstkVec3{0, -0.34, 0.18})
	b.boom.addBox(yokeTop, mrstkVec3{0.78, 0.44, 0.72})
	b.chrome.addCylinderX(boomTip.add(mrstkVec3{0, -0.06, 0.12}), 0.085, 0.96, 12)

	// Slewing turntable ring.
	rotY := yokeTop.y - 0.32
	b.boom.addCylinderY(mrstkVec3{0, rotY, yokeTop.z}, 0.56, 0.24, 20)
	b.hazard.addCylinderY(mrstkVec3{0, rotY - 0.14, yokeTop.z}, 0.60, 0.08, 20)

	// Main horizontal H-frame ISO container spreader body (spanning laterally along X).
	spreaderY := rotY - 0.36
	spreaderZ := yokeTop.z
	// Center mainframe box beam.
	b.boom.addBox(mrstkVec3{0, spreaderY, spreaderZ}, mrstkVec3{2.40, 0.38, 0.76})
	// Twin telescoping lateral extension beams (left & right).
	b.boom.addBox(mrstkVec3{0, spreaderY, spreaderZ}, mrstkVec3{4.06, 0.28, 0.52})
	// Hydraulic extension rod detail inside spreader frame.
	b.chrome.addCylinderX(mrstkVec3{0, spreaderY + 0.18, spreaderZ + 0.20}, 0.045, 3.45, 10)
	b.chrome.addCylinderX(mrstkVec3{0, spreaderY + 0.18, spreaderZ - 0.20}, 0.045, 3.45, 10)

	// End cross-beams (front-to-back container width ~2.44 m) with 4 corner twist-lock housings.
	for _, sideX := range []float64{-1, 1} {
		endX := sideX * 2.02
		b.boom.addBox(mrstkVec3{endX, spreaderY - 0.02, spreaderZ}, mrstkVec3{0.34, 0.34, 2.48})
		b.hazard.addBox(mrstkVec3{endX, spreaderY + 0.17, spreaderZ}, mrstkVec3{0.36, 0.06, 2.50})

		// Corner twist-lock heads, alignment flippers, and lock-status indicator lamps.
		for _, sideZ := range []float64{-1, 1} {
			cornerZ := spreaderZ + sideZ*1.18
			// Twist-lock housing block.
			b.boom.addBox(mrstkVec3{endX, spreaderY - 0.22, cornerZ}, mrstkVec3{0.30, 0.26, 0.28})
			// Forged chrome twist-lock cone pin protruding downward.
			b.chrome.addFrustumY(mrstkVec3{endX, spreaderY - 0.42, cornerZ}, 0.055, 0.085, 0.18, 8)
			// Angled yellow container alignment flipper arm.
			b.hazard.addOrientedBox(
				mrstkVec3{endX + sideX*0.18, spreaderY - 0.34, cornerZ + sideZ*0.14},
				mrstkVec3{0, 1, 0},
				mrstkVec3{sideX * 0.707, 0, sideZ * 0.707},
				mrstkVec3{-sideZ * 0.707, 0, sideX * 0.707},
				0.34, 0.06, 0.24,
			)
			// Twist-lock status LED beacon on top corner.
			b.lamp.addBox(mrstkVec3{endX, spreaderY + 0.24, cornerZ}, mrstkVec3{0.10, 0.08, 0.10})
		}
	}

	// Twin hydraulic sway-damping cylinders from boom head to spreader yoke.
	for _, side := range []float64{-1, 1} {
		b.chrome.addCylinderSegment(
			boomTip.add(mrstkVec3{side * 0.32, 0.24, -0.18}),
			mrstkVec3{side * 0.32, spreaderY + 0.22, spreaderZ - 0.26},
			0.042, 0.042, 10,
		)
	}
	_ = cfg
}

func (b *mrstkBuilder) buildTimberLogGrapple(cfg mrstkOptions, boomTip, boomDir, boomUp mrstkVec3) {
	// Heavy vertical rotator & grapple head yoke suspended below boom tip.
	headCenter := boomTip.add(mrstkVec3{0, -0.42, 0.22})
	b.boom.addBox(headCenter, mrstkVec3{1.12, 0.46, 0.88})
	b.chrome.addCylinderX(boomTip.add(mrstkVec3{0, -0.04, 0.12}), 0.09, 1.18, 12)
	b.hazard.addBox(headCenter.add(mrstkVec3{0, 0.25, 0}), mrstkVec3{1.16, 0.06, 0.90})

	// Twin opposing curved serrated hydraulic log-grapple pincer jaws (2 pairs spaced along X).
	for _, sideX := range []float64{-0.46, 0.46} {
		// Upper clamping jaw arch.
		for _, jawSign := range []float64{-1, 1} {
			pts := make([]mrstkVec3, 7)
			radii := make([]float64, 7)
			for i := 0; i < 7; i++ {
				t := float64(i) / 6.0
				// Sweep curved pincer arc down and inward to embrace a bundle of logs.
				ang := 0.25 + t*2.15
				localZ := jawSign * (0.28 + 0.86*math.Sin(ang))
				localY := -0.18 - 0.92*(1.0-math.Cos(ang))
				pts[i] = headCenter.add(mrstkVec3{sideX, localY, localZ})
				radii[i] = 0.11 - 0.04*t
			}
			b.boom.addTube(pts, radii, 10, true, true)
			// Hardened steel tip claw tooth.
			tip := pts[len(pts)-1]
			b.hazard.addBox(tip.add(mrstkVec3{0, 0.04, -jawSign * 0.08}), mrstkVec3{0.14, 0.08, 0.16})
		}

		// Hydraulic clamp cylinders actuating each pincer jaw.
		for _, jawSign := range []float64{-1, 1} {
			p0 := headCenter.add(mrstkVec3{sideX, 0.12, jawSign * 0.14})
			p1 := headCenter.add(mrstkVec3{sideX, -0.46, jawSign * 0.88})
			mid := p0.add(p1.sub(p0).scale(0.55))
			b.chassis.addCylinderSegment(p0, mid, 0.075, 0.075, 10)
			b.chrome.addCylinderSegment(mid, p1, 0.048, 0.048, 10)
		}
	}

	// Cross-tie spine bar linking left and right grapple jaws for torsional stiffness.
	b.boom.addCylinderX(headCenter.add(mrstkVec3{0, -0.52, 0.96}), 0.075, 1.06, 10)
	b.boom.addCylinderX(headCenter.add(mrstkVec3{0, -0.52, -0.96}), 0.075, 1.06, 10)

	// Central hydraulic log kick-out pusher plate.
	b.hazard.addBox(headCenter.add(mrstkVec3{0, -0.54, 0}), mrstkVec3{0.84, 0.16, 0.34})
	b.chrome.addCylinderY(headCenter.add(mrstkVec3{0, -0.34, 0}), 0.055, 0.32, 10)
	_ = cfg
	_ = boomDir
	_ = boomUp
}

func (b *mrstkBuilder) buildSteelCoilRam(cfg mrstkOptions, boomTip, boomDir, boomUp mrstkVec3) {
	// Heavy-duty vertical forged steel carriage faceplate pinned to boom tip.
	plateCenter := boomTip.add(mrstkVec3{0, -0.32, 0.42})
	b.boom.addBox(plateCenter, mrstkVec3{1.72, 1.48, 0.34})
	b.hazard.addBox(plateCenter.add(mrstkVec3{0, 0.76, 0}), mrstkVec3{1.76, 0.08, 0.38})
	b.hazard.addBox(plateCenter.add(mrstkVec3{0, -0.76, 0}), mrstkVec3{1.76, 0.08, 0.38})

	// Twin side gusset brackets linking boom head to carriage plate.
	for _, side := range []float64{-1, 1} {
		b.boom.addBox(boomTip.add(mrstkVec3{side * 0.42, -0.18, 0.18}), mrstkVec3{0.16, 0.68, 0.54})
		b.chrome.addCylinderX(boomTip.add(mrstkVec3{0, -0.02, 0.06}), 0.09, 1.12, 12)
		// Twin hydraulic tilt/leveling cylinders.
		b.chassis.addCylinderSegment(
			boomTip.add(mrstkVec3{side * 0.38, 0.28, -0.32}),
			plateCenter.add(mrstkVec3{side * 0.48, 0.44, -0.16}),
			0.085, 0.085, 10,
		)
		b.chrome.addCylinderSegment(
			plateCenter.add(mrstkVec3{side * 0.48, 0.44, -0.16}),
			plateCenter.add(mrstkVec3{side * 0.48, 0.44, 0.02}),
			0.055, 0.055, 10,
		)
		// Vertical coil-face guide rollers on faceplate edges.
		b.chrome.addCylinderY(plateCenter.add(mrstkVec3{side * 0.74, -0.08, 0.22}), 0.09, 0.96, 12)
	}

	// Massive horizontal forged-steel coil-lifting ram spike extending forward (+Z).
	ramBase := plateCenter.add(mrstkVec3{0, -0.22, 0.16})
	ramMid := ramBase.add(mrstkVec3{0, 0, 1.85})
	ramTip := ramBase.add(mrstkVec3{0, 0, 2.35})
	// Reinforced collar flange at faceplate root.
	b.boom.addCylinderZ(ramBase.add(mrstkVec3{0, 0, 0.12}), 0.34, 0.26, 18)
	// Main heavy forged ram shaft.
	b.chrome.addCylinderSegment(ramBase, ramMid, 0.23, 0.18, 18)
	// Tapered nose cone for clean coil eye entry.
	b.chrome.addCylinderSegment(ramMid, ramTip, 0.18, 0.065, 18)
	b.hazard.addCylinderSegment(ramMid.add(mrstkVec3{0, 0, -0.14}), ramMid.add(mrstkVec3{0, 0, 0.04}), 0.19, 0.185, 18)

	// Upper hydraulic coil stabilizer clamp pad above the ram.
	b.boom.addBox(plateCenter.add(mrstkVec3{0, 0.56, 0.58}), mrstkVec3{0.64, 0.16, 0.86})
	b.tire.addBox(plateCenter.add(mrstkVec3{0, 0.46, 0.78}), mrstkVec3{0.58, 0.08, 0.46})
	_ = cfg
	_ = boomDir
	_ = boomUp
}

// ============================================================================
// Low-level Geometry Math & Procedural Submesh Primitives (mrstk prefix)
// ============================================================================

type mrstkVec3 struct {
	x, y, z float64
}

func (v mrstkVec3) add(o mrstkVec3) mrstkVec3 { return mrstkVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrstkVec3) sub(o mrstkVec3) mrstkVec3 { return mrstkVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrstkVec3) scale(s float64) mrstkVec3 { return mrstkVec3{v.x * s, v.y * s, v.z * s} }
func (v mrstkVec3) dot(o mrstkVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrstkVec3) cross(o mrstkVec3) mrstkVec3 {
	return mrstkVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrstkVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrstkVec3) norm() mrstkVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrstkVec3{0, 1, 0}
	}
	return mrstkVec3{v.x / l, v.y / l, v.z / l}
}

func mrstkOrthoBasis(axis mrstkVec3) (mrstkVec3, mrstkVec3) {
	a := axis.norm()
	ref := mrstkVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mrstkVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mrstkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrstkSubmesh) addVertex(p, n mrstkVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrstkSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrstkSubmesh) addQuad(a, b, c, d, n mrstkVec3) {
	ia := m.addVertex(a, n, 0, 0)
	ib := m.addVertex(b, n, 1, 0)
	ic := m.addVertex(c, n, 1, 1)
	id := m.addVertex(d, n, 0, 1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mrstkSubmesh) addBox(center, size mrstkVec3) {
	m.addOrientedBox(center, mrstkVec3{1, 0, 0}, mrstkVec3{0, 1, 0}, mrstkVec3{0, 0, 1}, size.x, size.y, size.z)
}

func (m *mrstkSubmesh) addOrientedBox(center, axX, axY, axZ mrstkVec3, sx, sy, sz float64) {
	ux := axX.norm()
	uy := axY.norm()
	uz := axZ.norm()
	// Ensure right-handed orthonormal frame so quad winding is always outward.
	if ux.cross(uy).dot(uz) < 0 {
		uz = uz.scale(-1)
	}
	hx, hy, hz := ux.scale(sx*0.5), uy.scale(sy*0.5), uz.scale(sz*0.5)

	p := func(dx, dy, dz float64) mrstkVec3 {
		return center.add(hx.scale(dx)).add(hy.scale(dy)).add(hz.scale(dz))
	}

	// +Z front
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), uz)
	// -Z back
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), uz.scale(-1))
	// +X right
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), ux)
	// -X left
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), ux.scale(-1))
	// +Y top
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), uy)
	// -Y bottom
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), uy.scale(-1))
}

func (m *mrstkSubmesh) addCylinderX(center mrstkVec3, radius, length float64, segs int) {
	half := length * 0.5
	m.addCylinderSegment(center.add(mrstkVec3{-half, 0, 0}), center.add(mrstkVec3{half, 0, 0}), radius, radius, segs)
}

func (m *mrstkSubmesh) addCylinderY(center mrstkVec3, radius, height float64, segs int) {
	half := height * 0.5
	m.addCylinderSegment(center.add(mrstkVec3{0, -half, 0}), center.add(mrstkVec3{0, half, 0}), radius, radius, segs)
}

func (m *mrstkSubmesh) addCylinderZ(center mrstkVec3, radius, length float64, segs int) {
	half := length * 0.5
	m.addCylinderSegment(center.add(mrstkVec3{0, 0, -half}), center.add(mrstkVec3{0, 0, half}), radius, radius, segs)
}

func (m *mrstkSubmesh) addFrustumY(center mrstkVec3, botR, topR, height float64, segs int) {
	half := height * 0.5
	m.addCylinderSegment(center.add(mrstkVec3{0, -half, 0}), center.add(mrstkVec3{0, half, 0}), botR, topR, segs)
}

func (m *mrstkSubmesh) addCylinderSegment(p0, p1 mrstkVec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-9 {
		return
	}
	t := axis.scale(1.0 / length)
	u, v := mrstkOrthoBasis(t)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		ang := 2 * math.Pi * uCoord
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		n := rad.add(t.scale(slope)).norm()
		ring0[i] = m.addVertex(p0.add(rad.scale(r0)), n, uCoord, 0)
		ring1[i] = m.addVertex(p1.add(rad.scale(r1)), n, uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Start cap (p0, normal -t).
	if r0 > 1e-7 {
		n0 := t.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capRing[i] = m.addVertex(p0.add(rad.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[(i+1)%segs], capRing[i])
		}
	}

	// End cap (p1, normal +t).
	if r1 > 1e-7 {
		c1 := m.addVertex(p1, t, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capRing[i] = m.addVertex(p1.add(rad.scale(r1)), t, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[i], capRing[(i+1)%segs])
		}
	}
}

// addTireTorusX creates a chunky chamfered industrial tire profile revolving around the X axis.
func (m *mrstkSubmesh) addTireTorusX(center mrstkVec3, outerR, rimR, width float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	hw := width * 0.5
	shoulderR := outerR - (outerR-rimR)*0.12
	midR := (outerR + rimR) * 0.5

	// Cross-section profile points (x offset, radial distance from axle) closed loop.
	type mrstkProf struct {
		x float64
		r float64
	}
	prof := []mrstkProf{
		{-hw * 0.80, rimR},
		{-hw, midR},
		{-hw * 0.92, shoulderR},
		{-hw * 0.72, outerR},
		{hw * 0.72, outerR},
		{hw * 0.92, shoulderR},
		{hw, midR},
		{hw * 0.80, rimR},
	}

	nProf := len(prof)
	grid := make([][]uint32, nProf)
	for i := 0; i < nProf; i++ {
		prev := prof[(i-1+nProf)%nProf]
		next := prof[(i+1)%nProf]
		dx := next.x - prev.x
		dr := next.r - prev.r
		// Outward 2D normal in (x, r) plane.
		nx, nr := -dr, dx
		nLen := math.Hypot(nx, nr)
		if nLen < 1e-9 {
			nx, nr = 0, 1
		} else {
			nx /= nLen
			nr /= nLen
		}
		vCoord := float64(i) / float64(nProf-1)
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mrstkVec3{center.x + prof[i].x, center.y + ca*prof[i].r, center.z + sa*prof[i].r}
			n := mrstkVec3{nx, ca * nr, sa * nr}.norm()
			grid[i][j] = m.addVertex(p, n, uCoord, vCoord)
		}
	}
	for i := 0; i < nProf-1; i++ {
		for j := 0; j < segs; j++ {
			m.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (m *mrstkSubmesh) addSphere(center mrstkVec3, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2 * math.Pi * u
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			n := mrstkVec3{sinP * cosT, cosP, sinP * sinT}.norm()
			p := center.add(n.scale(radius))
			grid[i][j] = m.addVertex(p, n, u, v)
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

func (m *mrstkSubmesh) addTube(pts []mrstkVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 3 {
		segs = 3
	}

	tangents := make([]mrstkVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mrstkVec3
		switch i {
		case 0:
			t = pts[1].sub(pts[0])
		case nPts - 1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	normals := make([]mrstkVec3, nPts)
	binormals := make([]mrstkVec3, nPts)
	normals[0], binormals[0] = mrstkOrthoBasis(tangents[0])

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
