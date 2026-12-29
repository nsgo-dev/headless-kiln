package meshle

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

var MeshlevelcrossingCommand = &clikit.Command{
	Name:    "meshlevelcrossing",
	Summary: "Generate procedural railway level-crossing gate and crossbuck flasher GLBs (american, japanese, rural)",
	Define:  mlvxDefine,
}

const (
	mlvxDefaultStyle  = "american"
	mlvxDefaultWidth  = 4.5
	mlvxDefaultDepth  = 1.2
	mlvxDefaultHeight = 4.0
	mlvxDefaultOpen   = 0.0
	mlvxDefaultLit    = true
	mlvxDefaultSeed   = int64(1)

	mlvxMinWidth  = 1.8
	mlvxMaxWidth  = 12.0
	mlvxMinDepth  = 0.4
	mlvxMaxDepth  = 4.0
	mlvxMinHeight = 2.0
	mlvxMaxHeight = 7.0
)

type mlvxOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mlvxReport struct {
	Output    string     `json:"output,omitempty"`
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

type mlvxResult struct {
	clikit.Result
	mlvxReport
}

func mlvxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlvxDefaultStyle, "level crossing `style`: american, japanese, or rural")
	fs.Float64Var(&width, "width", mlvxDefaultWidth, "barrier arm span `width` in meters (1.8..12.0)")
	fs.Float64Var(&depth, "depth", mlvxDefaultDepth, "foundation or sleeper apron `depth` in meters (0.4..4.0)")
	fs.Float64Var(&height, "height", mlvxDefaultHeight, "signal mast `height` in meters (2.0..7.0)")
	fs.Float64Var(&open, "open", mlvxDefaultOpen, "barrier arm lift `factor` in [0, 1] (0=lowered, 1=raised)")
	fs.BoolVar(&lit, "lit", mlvxDefaultLit, "illuminate emissive red signal lamps and amber indicator lights")
	fs.Int64Var(&seed, "seed", mlvxDefaultSeed, "deterministic PRNG `seed` for hardware and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh levelcrossing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh levelcrossing needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "american", "japanese", "rural":
		default:
			return clikit.Usagef("-style must be american, japanese, or rural, got %q", style)
		}

		if !mlvxIsFinite(width) || width < mlvxMinWidth || width > mlvxMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mlvxMinWidth, mlvxMaxWidth, width)
		}
		if !mlvxIsFinite(depth) || depth < mlvxMinDepth || depth > mlvxMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mlvxMinDepth, mlvxMaxDepth, depth)
		}
		if !mlvxIsFinite(height) || height < mlvxMinHeight || height > mlvxMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mlvxMinHeight, mlvxMaxHeight, height)
		}
		if !mlvxIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mlvxOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mlvxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlvxResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlevelcrossing"},
			mlvxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mlvxRNG struct {
	state uint64
}

func mlvxNewRNG(seed int64) *mlvxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlvxRNG{state: s}
}

func (r *mlvxRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlvxRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mlvxRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & buckets
// -----------------------------------------------------------------------------

type mlvxMaterials struct {
	galvanized  scenemodel.Material
	enamelRed   scenemodel.Material
	enamelWhite scenemodel.Material
	enamelYel   scenemodel.Material
	matteBlack  scenemodel.Material
	concrete    scenemodel.Material
	timber      scenemodel.Material
	cabinetGray scenemodel.Material
	signalRed   scenemodel.Material
	signalAmber scenemodel.Material
}

func mlvxMakeMaterials(lit bool, rng *mlvxRNG) mlvxMaterials {
	steelTint := float32(rng.rangeF(-0.02, 0.02))
	concTint := float32(rng.rangeF(-0.025, 0.025))
	woodTint := float32(rng.rangeF(-0.02, 0.02))

	redBase := math3d.Vec4{X: 0.24, Y: 0.025, Z: 0.025, W: 1}
	redEmissive := math3d.Vec3{}
	amberBase := math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.02, W: 1}
	amberEmissive := math3d.Vec3{}
	if lit {
		redBase = math3d.Vec4{X: 0.96, Y: 0.08, Z: 0.05, W: 1}
		redEmissive = math3d.Vec3{X: 2.5, Y: 0.14, Z: 0.08}
		amberBase = math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.06, W: 1}
		amberEmissive = math3d.Vec3{X: 2.2, Y: 1.35, Z: 0.10}
	}

	return mlvxMaterials{
		galvanized: scenemodel.Material{
			Name:      "levelcrossing_galvanized_steel",
			BaseColor: math3d.Vec4{X: mlvxClampF32(0.68+steelTint, 0.55, 0.80), Y: mlvxClampF32(0.70+steelTint, 0.57, 0.82), Z: mlvxClampF32(0.73+steelTint, 0.60, 0.85), W: 1},
			Metallic:  0.84,
			Roughness: 0.36,
		},
		enamelRed: scenemodel.Material{
			Name:      "levelcrossing_enamel_red",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.07, Z: 0.06, W: 1},
			Metallic:  0.08,
			Roughness: 0.28,
		},
		enamelWhite: scenemodel.Material{
			Name:      "levelcrossing_enamel_white",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.90, Z: 0.88, W: 1},
			Metallic:  0.05,
			Roughness: 0.30,
		},
		enamelYel: scenemodel.Material{
			Name:      "levelcrossing_enamel_yellow",
			BaseColor: math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.04, W: 1},
			Metallic:  0.06,
			Roughness: 0.28,
		},
		matteBlack: scenemodel.Material{
			Name:      "levelcrossing_matte_black",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.065, Z: 0.07, W: 1},
			Metallic:  0.18,
			Roughness: 0.62,
		},
		concrete: scenemodel.Material{
			Name:      "levelcrossing_concrete_base",
			BaseColor: math3d.Vec4{X: mlvxClampF32(0.52+concTint, 0.42, 0.62), Y: mlvxClampF32(0.51+concTint, 0.41, 0.61), Z: mlvxClampF32(0.49+concTint, 0.39, 0.59), W: 1},
			Metallic:  0.0,
			Roughness: 0.88,
		},
		timber: scenemodel.Material{
			Name:      "levelcrossing_weathered_timber",
			BaseColor: math3d.Vec4{X: mlvxClampF32(0.24+woodTint, 0.16, 0.32), Y: mlvxClampF32(0.16+woodTint*0.7, 0.10, 0.24), Z: mlvxClampF32(0.10+woodTint*0.4, 0.06, 0.16), W: 1},
			Metallic:  0.0,
			Roughness: 0.84,
		},
		cabinetGray: scenemodel.Material{
			Name:      "levelcrossing_cabinet_steel",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.47, Z: 0.50, W: 1},
			Metallic:  0.38,
			Roughness: 0.48,
		},
		signalRed: scenemodel.Material{
			Name:      "levelcrossing_emissive_red",
			BaseColor: redBase,
			Metallic:  0.05,
			Roughness: 0.12,
			Emissive:  redEmissive,
		},
		signalAmber: scenemodel.Material{
			Name:      "levelcrossing_emissive_amber",
			BaseColor: amberBase,
			Metallic:  0.05,
			Roughness: 0.14,
			Emissive:  amberEmissive,
		},
	}
}

type mlvxBuckets struct {
	galvanized  *mlvxBuilder
	enamelRed   *mlvxBuilder
	enamelWhite *mlvxBuilder
	enamelYel   *mlvxBuilder
	matteBlack  *mlvxBuilder
	concrete    *mlvxBuilder
	timber      *mlvxBuilder
	cabinetGray *mlvxBuilder
	signalRed   *mlvxBuilder
	signalAmber *mlvxBuilder
}

func mlvxNewBuckets() *mlvxBuckets {
	return &mlvxBuckets{
		galvanized:  &mlvxBuilder{},
		enamelRed:   &mlvxBuilder{},
		enamelWhite: &mlvxBuilder{},
		enamelYel:   &mlvxBuilder{},
		matteBlack:  &mlvxBuilder{},
		concrete:    &mlvxBuilder{},
		timber:      &mlvxBuilder{},
		cabinetGray: &mlvxBuilder{},
		signalRed:   &mlvxBuilder{},
		signalAmber: &mlvxBuilder{},
	}
}

func (b *mlvxBuckets) all() []*mlvxBuilder {
	return []*mlvxBuilder{
		b.galvanized, b.enamelRed, b.enamelWhite, b.enamelYel, b.matteBlack,
		b.concrete, b.timber, b.cabinetGray, b.signalRed, b.signalAmber,
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

func mlvxBuildScene(opts mlvxOptions) (*scenemodel.Built, mlvxReport, error) {
	rng := mlvxNewRNG(opts.Seed)
	bk := mlvxNewBuckets()

	switch opts.Style {
	case "american":
		mlvxBuildAmerican(bk, opts, rng)
	case "japanese":
		mlvxBuildJapanese(bk, opts, rng)
	case "rural":
		mlvxBuildRural(bk, opts, rng)
	default:
		return nil, mlvxReport{}, fmt.Errorf("gen mesh levelcrossing: unsupported style %q", opts.Style)
	}

	allBuilders := bk.all()
	bMin, _ := mlvxCombinedBounds(allBuilders...)
	if math.IsInf(bMin[1], 0) {
		return nil, mlvxReport{}, errors.New("gen mesh levelcrossing: generated empty mesh")
	}

	// Ground cleanly on Y = 0.
	shiftY := -bMin[1]
	if math.Abs(shiftY) > 1e-9 {
		for _, m := range allBuilders {
			m.translateY(shiftY)
		}
	}
	bMin, bMax := mlvxCombinedBounds(allBuilders...)

	mats := mlvxMakeMaterials(opts.Lit, rng)
	type slot struct {
		b   *mlvxBuilder
		mat scenemodel.Material
	}
	slots := []slot{
		{bk.galvanized, mats.galvanized},
		{bk.enamelRed, mats.enamelRed},
		{bk.enamelWhite, mats.enamelWhite},
		{bk.enamelYel, mats.enamelYel},
		{bk.matteBlack, mats.matteBlack},
		{bk.concrete, mats.concrete},
		{bk.timber, mats.timber},
		{bk.cabinetGray, mats.cabinetGray},
		{bk.signalRed, mats.signalRed},
		{bk.signalAmber, mats.signalAmber},
	}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, s := range slots {
		if len(s.b.pos) == 0 || len(s.b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       s.b.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   s.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		matNames = append(matNames, s.mat.Name)
		totalTris += len(s.b.idx) / 3
		nextID++
	}

	nodeName := "levelcrossing_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mlvxReport{}, fmt.Errorf("gen mesh levelcrossing: attach node: %w", err)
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

	rep := mlvxReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlvxCleanVec3(bMin),
		BoundsMax: mlvxCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlvxWriteGLB(outPath string, opts mlvxOptions) (mlvxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlvxReport{}, errors.New("gen mesh levelcrossing: output path is required")
	}

	built, rep, err := mlvxBuildScene(opts)
	if err != nil {
		return mlvxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlvxReport{}, fmt.Errorf("gen mesh levelcrossing: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlvxReport{}, fmt.Errorf("gen mesh levelcrossing: mkdir: %w", err)
	}
	if err := mlvxWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlvxReport{}, fmt.Errorf("gen mesh levelcrossing: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Pivot transform helper (rotates barrier arm + counterweight around Z axis)
// -----------------------------------------------------------------------------

type mlvxPivot struct {
	origin [3]float64
	cosA   float64
	sinA   float64
}

func mlvxNewPivot(origin [3]float64, angleRad float64) mlvxPivot {
	return mlvxPivot{
		origin: origin,
		cosA:   math.Cos(angleRad),
		sinA:   math.Sin(angleRad),
	}
}

func (p mlvxPivot) point(lx, ly, lz float64) [3]float64 {
	return [3]float64{
		p.origin[0] + lx*p.cosA - ly*p.sinA,
		p.origin[1] + lx*p.sinA + ly*p.cosA,
		p.origin[2] + lz,
	}
}

func (p mlvxPivot) dir(dx, dy, dz float64) [3]float64 {
	return [3]float64{
		dx*p.cosA - dy*p.sinA,
		dx*p.sinA + dy*p.cosA,
		dz,
	}
}

func (p mlvxPivot) addBox(b *mlvxBuilder, lx, ly, lz, sx, sy, sz float64) {
	c := p.point(lx, ly, lz)
	rx := p.dir(1, 0, 0)
	ry := p.dir(0, 1, 0)
	rz := [3]float64{0, 0, 1}
	b.addOrientedBox(c, rx, ry, rz, sx, sy, sz)
}

func (p mlvxPivot) addCylinder(b *mlvxBuilder, a, c [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	p0 := p.point(a[0], a[1], a[2])
	p1 := p.point(c[0], c[1], c[2])
	b.addCylinder(p0, p1, r0, r1, segs, cap0, cap1)
}

// -----------------------------------------------------------------------------
// Shared signal hardware builders
// -----------------------------------------------------------------------------

// mlvxAddSignalLamp builds a circular hooded flashing red railway signal lamp
// facing +Z (and optional rear lens facing -Z) centered at pos.
func mlvxAddSignalLamp(bk *mlvxBuckets, pos [3]float64, lensR, backplateR float64, rearLens bool) {
	// Circular matte-black contrast backplate target shield.
	bk.matteBlack.addCylinder(
		[3]float64{pos[0], pos[1], pos[2] - 0.015},
		[3]float64{pos[0], pos[1], pos[2] + 0.010},
		backplateR, backplateR, 24, true, true,
	)

	// Main cylindrical lamp body behind backplate.
	bk.matteBlack.addCylinder(
		[3]float64{pos[0], pos[1], pos[2] - 0.15},
		[3]float64{pos[0], pos[1], pos[2] + 0.04},
		lensR*1.12, lensR*1.16, 20, true, true,
	)

	// Bezel ring around front lens.
	bk.matteBlack.addCylinder(
		[3]float64{pos[0], pos[1], pos[2] + 0.03},
		[3]float64{pos[0], pos[1], pos[2] + 0.065},
		lensR*1.14, lensR*1.08, 20, false, true,
	)

	// Convex red Fresnel signal lens facing +Z.
	bk.signalRed.addDome(
		[3]float64{pos[0], pos[1], pos[2] + 0.045},
		[3]float64{0, 0, 1},
		lensR*0.95, lensR*0.36, 18, 6,
	)

	// Deep overhanging sun visor hood (upper half cylinder arched over the lens).
	mlvxAddLampHood(bk.matteBlack, [3]float64{pos[0], pos[1], pos[2] + 0.035}, lensR*1.14, 0.24, 0.016, 14)

	if rearLens {
		bk.signalRed.addDome(
			[3]float64{pos[0], pos[1], pos[2] - 0.145},
			[3]float64{0, 0, -1},
			lensR*0.72, lensR*0.26, 14, 5,
		)
	}
}

// mlvxAddLampHood creates a semi-cylindrical sun visor projecting along +Z.
func mlvxAddLampHood(b *mlvxBuilder, center [3]float64, radius, length, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rIn := radius - thickness
	rOut := radius
	// Arch from -15 deg to 195 deg around +Z (top 210 degrees).
	aStart := -math.Pi / 12.0
	aEnd := math.Pi + math.Pi/12.0

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := aStart + (aEnd-aStart)*t0
		a1 := aStart + (aEnd-aStart)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Taper hood slightly longer at the top crown than at the sides.
		len0 := length * (0.62 + 0.38*math.Max(0, s0))
		len1 := length * (0.62 + 0.38*math.Max(0, s1))

		pOut0B := [3]float64{center[0] + rOut*c0, center[1] + rOut*s0, center[2]}
		pOut1B := [3]float64{center[0] + rOut*c1, center[1] + rOut*s1, center[2]}
		pOut0F := [3]float64{center[0] + rOut*c0, center[1] + rOut*s0, center[2] + len0}
		pOut1F := [3]float64{center[0] + rOut*c1, center[1] + rOut*s1, center[2] + len1}

		pIn0B := [3]float64{center[0] + rIn*c0, center[1] + rIn*s0, center[2]}
		pIn1B := [3]float64{center[0] + rIn*c1, center[1] + rIn*s1, center[2]}
		pIn0F := [3]float64{center[0] + rIn*c0, center[1] + rIn*s0, center[2] + len0}
		pIn1F := [3]float64{center[0] + rIn*c1, center[1] + rIn*s1, center[2] + len1}

		nOut0 := [3]float64{c0, s0, 0}
		nOut1 := [3]float64{c1, s1, 0}
		nIn0 := [3]float64{-c0, -s0, 0}
		nIn1 := [3]float64{-c1, -s1, 0}

		// Outer shell quad.
		v0 := b.addVert(pOut0B, nOut0, t0, 0)
		v1 := b.addVert(pOut1B, nOut1, t1, 0)
		v2 := b.addVert(pOut1F, nOut1, t1, 1)
		v3 := b.addVert(pOut0F, nOut0, t0, 1)
		b.addTri(v0, v1, v2)
		b.addTri(v0, v2, v3)

		// Inner shell quad.
		i0 := b.addVert(pIn0B, nIn0, t0, 0)
		i1 := b.addVert(pIn1B, nIn1, t1, 0)
		i2 := b.addVert(pIn1F, nIn1, t1, 1)
		i3 := b.addVert(pIn0F, nIn0, t0, 1)
		b.addTri(i0, i2, i1)
		b.addTri(i0, i3, i2)

		// Front rim quad.
		nf := [3]float64{0, 0, 1}
		f0 := b.addVert(pIn0F, nf, t0, 0)
		f1 := b.addVert(pIn1F, nf, t1, 0)
		f2 := b.addVert(pOut1F, nf, t1, 1)
		f3 := b.addVert(pOut0F, nf, t0, 1)
		b.addTri(f0, f2, f1)
		b.addTri(f0, f3, f2)
	}
}

// mlvxAddWarningBell builds a cast-iron railway warning bell dome at top of a mast.
func mlvxAddWarningBell(bk *mlvxBuckets, base [3]float64, bellR float64) {
	// Mounting neck & base flange.
	bk.galvanized.addCylinder(base, [3]float64{base[0], base[1] + 0.08, base[2]}, bellR*0.42, bellR*0.48, 16, true, true)
	// Acoustic gap collar (matte black).
	bk.matteBlack.addCylinder([3]float64{base[0], base[1] + 0.08, base[2]}, [3]float64{base[0], base[1] + 0.13, base[2]}, bellR*0.32, bellR*0.32, 16, false, false)
	// Lower bell skirt flare.
	bk.galvanized.addCylinder([3]float64{base[0], base[1] + 0.11, base[2]}, [3]float64{base[0], base[1] + 0.17, base[2]}, bellR*1.04, bellR*0.95, 22, true, false)
	// Bell dome crown.
	bk.galvanized.addDome([3]float64{base[0], base[1] + 0.17, base[2]}, [3]float64{0, 1, 0}, bellR*0.95, bellR*0.62, 22, 8)
	// Center striker cap bolt.
	bk.matteBlack.addCylinder([3]float64{base[0], base[1] + 0.17 + bellR*0.58, base[2]}, [3]float64{base[0], base[1] + 0.17 + bellR*0.72, base[2]}, bellR*0.14, bellR*0.12, 12, false, true)
}

// mlvxAddRelayCabinet builds a roadside steel equipment/relay cabinet with vents & door seam.
func mlvxAddRelayCabinet(bk *mlvxBuckets, center [3]float64, sx, sy, sz float64, hazardBase bool) {
	// Concrete sub-pad.
	padH := 0.12
	bk.concrete.addBox([3]float64{center[0], padH * 0.5, center[2]}, [3]float64{sx + 0.10, padH, sz + 0.10})
	// Main steel cabinet body.
	bodyY := padH + sy*0.5
	bk.cabinetGray.addBox([3]float64{center[0], bodyY, center[2]}, [3]float64{sx, sy, sz})
	// Overhanging rain-shedding roof cap.
	bk.cabinetGray.addBox([3]float64{center[0], padH + sy + 0.025, center[2]}, [3]float64{sx + 0.06, 0.05, sz + 0.06})
	// Recessed front door panel frame + handle.
	bk.matteBlack.addBox([3]float64{center[0], bodyY, center[2] + sz*0.5 + 0.008}, [3]float64{sx * 0.84, sy * 0.84, 0.012})
	bk.cabinetGray.addBox([3]float64{center[0], bodyY, center[2] + sz*0.5 + 0.015}, [3]float64{sx * 0.78, sy * 0.78, 0.012})
	// Door handle latch.
	bk.matteBlack.addBox([3]float64{center[0] + sx*0.30, bodyY, center[2] + sz*0.5 + 0.032}, [3]float64{0.028, 0.11, 0.025})
	// Side louver vents.
	for i := 0; i < 4; i++ {
		ly := padH + sy*0.62 + float64(i)*0.055
		bk.matteBlack.addBox([3]float64{center[0] - sx*0.5 - 0.006, ly, center[2]}, [3]float64{0.014, 0.018, sz * 0.55})
		bk.matteBlack.addBox([3]float64{center[0] + sx*0.5 + 0.006, ly, center[2]}, [3]float64{0.014, 0.018, sz * 0.55})
	}
	if hazardBase {
		// Yellow-and-black hazard toe-kick strip for Japanese fumikiri cabinet.
		nStripes := 6
		sw := sx / float64(nStripes)
		for i := 0; i < nStripes; i++ {
			bx := center[0] - sx*0.5 + (float64(i)+0.5)*sw
			target := bk.enamelYel
			if i%2 == 1 {
				target = bk.matteBlack
			}
			target.addBox([3]float64{bx, padH + 0.055, center[2] + sz*0.5 + 0.010}, [3]float64{sw, 0.09, 0.012})
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: American Railroad Crossing Gate & Crossbuck Flasher
// -----------------------------------------------------------------------------

func mlvxBuildAmerican(bk *mlvxBuckets, opts mlvxOptions, rng *mlvxRNG) {
	h := opts.Height
	w := opts.Width
	d := opts.Depth
	mastR := 0.075

	// 1. Concrete foundation pedestal & anchor bolts.
	baseH := 0.28
	baseW := math.Max(0.72, d*0.68)
	baseD := d
	bk.concrete.addBox([3]float64{0, baseH * 0.45, 0}, [3]float64{baseW, baseH * 0.90, baseD})
	bk.concrete.addBox([3]float64{0, baseH * 0.95, 0}, [3]float64{baseW - 0.08, baseH * 0.10, baseD - 0.08})

	// Steel base flange + 4 corner anchor bolts.
	bk.galvanized.addBox([3]float64{0, baseH + 0.025, 0}, [3]float64{0.44, 0.05, 0.44})
	bk.galvanized.addCylinder([3]float64{0, baseH + 0.05, 0}, [3]float64{0, baseH + 0.24, 0}, 0.15, 0.11, 16, false, true)
	for _, sx := range []float64{-0.16, 0.16} {
		for _, sz := range []float64{-0.16, 0.16} {
			bk.matteBlack.addCylinder([3]float64{sx, baseH + 0.05, sz}, [3]float64{sx, baseH + 0.11, sz}, 0.022, 0.022, 8, false, true)
		}
	}

	// Adjacent roadside steel relay cabinet on the -X/-Z corner.
	cabX := -baseW*0.5 - 0.42
	cabZ := -d * 0.18
	mlvxAddRelayCabinet(bk, [3]float64{cabX, 0, cabZ}, 0.56, 1.15, 0.46, false)
	// Armored conduit pipe connecting cabinet to mast base.
	bk.galvanized.addCylinder([3]float64{cabX + 0.28, 0.42, cabZ}, [3]float64{-mastR, 0.42, 0}, 0.025, 0.025, 10, true, true)

	// 2. Main galvanized steel mast & top warning bell.
	mastTopY := h - 0.24
	bk.galvanized.addCylinder([3]float64{0, baseH + 0.05, 0}, [3]float64{0, mastTopY, 0}, mastR, mastR*0.92, 20, false, true)
	mlvxAddWarningBell(bk, [3]float64{0, mastTopY, 0}, 0.17)

	// 3. White X-shaped Crossbuck sign ("RAILROAD CROSSING") + "2 TRACKS" plate.
	cbY := h * 0.76
	cbZ := mastR + 0.045
	bladeLen := math.Min(1.28, h*0.33)
	bladeW := 0.21
	bladeT := 0.024

	// Rear steel U-bolt mounting bracket.
	bk.galvanized.addBox([3]float64{0, cbY, cbZ - 0.035}, [3]float64{0.18, 0.20, 0.05})
	for _, ang := range []float64{math.Pi / 4.0, -math.Pi / 4.0} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := [3]float64{ca, sa, 0}
		ry := [3]float64{-sa, ca, 0}
		rz := [3]float64{0, 0, 1}
		zOff := 0.0
		if ang < 0 {
			zOff = 0.026
		}
		// White enamel crossbuck blade.
		bk.enamelWhite.addOrientedBox([3]float64{0, cbY, cbZ + zOff}, rx, ry, rz, bladeLen, bladeW, bladeT)
		// Crisp black border trim along top/bottom edges of blade.
		for _, side := range []float64{-1, 1} {
			edgeC := mlvxVecAdd([3]float64{0, cbY, cbZ + zOff + 0.004}, mlvxVecScale(ry, side*(bladeW*0.44)))
			bk.matteBlack.addOrientedBox(edgeC, rx, ry, rz, bladeLen-0.04, 0.016, bladeT+0.004)
		}
		// Stylized raised dark lettering ticks along the center of the blade.
		for k := -4; k <= 4; k++ {
			if k == 0 {
				continue
			}
			tickC := mlvxVecAdd([3]float64{0, cbY, cbZ + zOff + bladeT*0.52}, mlvxVecScale(rx, float64(k)*(bladeLen*0.095)))
			bk.matteBlack.addOrientedBox(tickC, rx, ry, rz, 0.042, bladeW*0.42, 0.008)
		}
	}
	// Center steel bolt cap on crossbuck intersection.
	bk.galvanized.addCylinder([3]float64{0, cbY, cbZ - 0.01}, [3]float64{0, cbY, cbZ + 0.055}, 0.028, 0.028, 12, false, true)

	// Auxiliary "2 TRACKS" rectangular sign plate below crossbuck.
	auxY := cbY - bladeLen*0.46
	bk.enamelWhite.addBox([3]float64{0, auxY, cbZ}, [3]float64{0.46, 0.24, 0.022})
	bk.matteBlack.addBox([3]float64{0, auxY + 0.095, cbZ + 0.004}, [3]float64{0.42, 0.014, 0.022})
	bk.matteBlack.addBox([3]float64{0, auxY - 0.095, cbZ + 0.004}, [3]float64{0.42, 0.014, 0.022})
	bk.matteBlack.addBox([3]float64{0, auxY + 0.02, cbZ + 0.014}, [3]float64{0.10, 0.08, 0.008})
	bk.matteBlack.addBox([3]float64{0, auxY - 0.05, cbZ + 0.014}, [3]float64{0.30, 0.032, 0.008})

	// 4. Twin hooded flashing red signal lamps on horizontal crossbar.
	lampY := h * 0.56
	lampSpan := 0.50
	// Central mast clamp junction box.
	bk.galvanized.addBox([3]float64{0, lampY, 0}, [3]float64{0.24, 0.20, 0.22})
	// Horizontal galvanized pipe crossbar.
	bk.galvanized.addCylinder([3]float64{-lampSpan, lampY, 0}, [3]float64{lampSpan, lampY, 0}, 0.038, 0.038, 14, true, true)
	// Elbow risers into lamp housings.
	for _, side := range []float64{-1, 1} {
		lx := side * lampSpan
		bk.galvanized.addCylinder([3]float64{lx, lampY, 0}, [3]float64{lx, lampY + 0.08, 0.06}, 0.034, 0.034, 12, true, true)
		mlvxAddSignalLamp(bk, [3]float64{lx, lampY + 0.08, 0.14}, 0.125, 0.24, true)
	}

	// 5. Gate motor housing, pivot mechanism, counterweight yoke & striped barrier arm.
	pivotY := math.Min(1.12, h*0.30)
	pivotZ := mastR + 0.18
	// Cast-steel gate mechanism motor housing bolted to mast.
	bk.cabinetGray.addBox([3]float64{0, pivotY, pivotZ - 0.09}, [3]float64{0.38, 0.44, 0.30})
	bk.galvanized.addBox([3]float64{0, pivotY, mastR + 0.01}, [3]float64{0.26, 0.36, 0.08})
	// Pivot shaft boss projecting forward.
	bk.matteBlack.addCylinder([3]float64{0, pivotY, pivotZ + 0.04}, [3]float64{0, pivotY, pivotZ + 0.16}, 0.065, 0.055, 16, true, true)

	// Rotate entire arm + counterweight assembly around Z axis by open angle (0..82 deg).
	armAngle := opts.Open * (82.0 * math.Pi / 180.0)
	piv := mlvxNewPivot([3]float64{0, pivotY, pivotZ + 0.12}, armAngle)

	// Dual steel counterweight arms extending in -X.
	cwLen := 0.72
	for _, zOff := range []float64{-0.045, 0.045} {
		piv.addBox(bk.galvanized, -cwLen*0.48, 0, zOff, cwLen, 0.065, 0.022)
	}
	// Heavy stacked cast-iron counterweight discs on -X end.
	for i := 0; i < 3; i++ {
		dx := -cwLen + 0.08 + float64(i)*0.11
		piv.addCylinder(bk.matteBlack, [3]float64{dx, 0, -0.095}, [3]float64{dx, 0, 0.095}, 0.155, 0.155, 18, true, true)
	}

	// Steel root harness fork clamping the barrier arm.
	piv.addBox(bk.galvanized, 0.24, 0.055, 0, 0.54, 0.032, 0.085)
	piv.addBox(bk.galvanized, 0.24, -0.055, 0, 0.54, 0.032, 0.085)

	// Tapered red-and-white striped barrier boom extending along +X to opts.Width.
	armStart := 0.12
	armEnd := w
	armLen := armEnd - armStart
	nStripes := int(math.Max(6, math.Round(armLen/0.38)))
	segLen := armLen / float64(nStripes)

	for i := 0; i < nStripes; i++ {
		tMid := (float64(i) + 0.5) / float64(nStripes)
		xMid := armStart + (float64(i)+0.5)*segLen
		// Slight taper from root (0.115m tall) to tip (0.068m tall).
		segH := 0.115*(1.0-tMid) + 0.068*tMid
		segT := 0.042*(1.0-tMid) + 0.028*tMid
		target := bk.enamelRed
		if i%2 == 1 {
			target = bk.enamelWhite
		}
		piv.addBox(target, xMid, 0, 0, segLen+0.002, segH, segT)
	}
	// Black rubber bumper end cap at tip.
	piv.addBox(bk.matteBlack, armEnd+0.018, 0, 0, 0.036, 0.072, 0.034)

	// 3 hanging red marker LEDs mounted along the top/bottom of the barrier arm.
	markerFracs := []float64{0.34, 0.64, 0.90}
	for _, frac := range markerFracs {
		mx := armStart + armLen*frac
		// Small top mount bracket + glowing red marker lens dome.
		piv.addBox(bk.matteBlack, mx, 0.065, 0, 0.055, 0.036, 0.048)
		piv.addCylinder(bk.signalRed, [3]float64{mx, 0.082, 0}, [3]float64{mx, 0.132, 0}, 0.026, 0.020, 12, true, true)
		// Subtle lower wire conduit clip.
		piv.addBox(bk.matteBlack, mx, -0.055, 0, 0.032, 0.020, 0.038)
	}

	// Deterministic subtle seed jitter on bolt ring rotation (already consumed in materials, add one extra micro detail).
	_ = rng.float01()
}

// -----------------------------------------------------------------------------
// Style 2: Japanese Fumikiri Yellow-Black Striped Crossing
// -----------------------------------------------------------------------------

func mlvxBuildJapanese(bk *mlvxBuckets, opts mlvxOptions, rng *mlvxRNG) {
	h := opts.Height
	w := opts.Width
	d := opts.Depth
	mastR := 0.072

	// 1. Precast concrete foundation plinth & rail-side control cabinet.
	baseH := 0.26
	baseW := math.Max(0.86, d*0.76)
	bk.concrete.addBox([3]float64{0.18, baseH * 0.45, 0}, [3]float64{baseW, baseH * 0.90, d})
	bk.concrete.addBox([3]float64{0.18, baseH * 0.95, 0}, [3]float64{baseW - 0.08, baseH * 0.10, d - 0.08})

	// Bolted black steel base flange under main mast.
	bk.matteBlack.addCylinder([3]float64{0, baseH, 0}, [3]float64{0, baseH + 0.06, 0}, 0.17, 0.15, 16, true, true)

	// Classic Japanese steel control cabinet with yellow-black hazard toe-kick.
	cabX := -baseW*0.5 - 0.24
	mlvxAddRelayCabinet(bk, [3]float64{cabX, 0, -d * 0.10}, 0.54, 1.28, 0.44, true)

	// 2. Iconic yellow-and-black striped Fumikiri mast.
	mastStart := baseH + 0.06
	mastTopY := h - 0.22
	mastLen := mastTopY - mastStart
	nBands := int(math.Max(8, math.Round(mastLen/0.30)))
	bandH := mastLen / float64(nBands)
	for i := 0; i < nBands; i++ {
		y0 := mastStart + float64(i)*bandH
		y1 := y0 + bandH
		target := bk.enamelYel
		if i%2 == 1 {
			target = bk.matteBlack
		}
		target.addCylinder([3]float64{0, y0, 0}, [3]float64{0, y1, 0}, mastR, mastR, 18, i == 0, i == nBands-1)
	}

	// Top twin electronic alarm speaker horns (characteristic fumikiri bell cowl).
	bk.matteBlack.addCylinder([3]float64{0, mastTopY, 0}, [3]float64{0, mastTopY + 0.14, 0}, 0.055, 0.055, 14, true, true)
	for _, side := range []float64{-1, 1} {
		bk.cabinetGray.addCylinder(
			[3]float64{0, mastTopY + 0.11, 0},
			[3]float64{side * 0.17, mastTopY + 0.16, 0.05},
			0.032, 0.085, 16, true, true,
		)
	}

	// 3. Diagonal X-shaped yellow-and-black striped warning crossbuck.
	cbY := h * 0.80
	cbZ := mastR + 0.045
	bladeLen := math.Min(1.12, h*0.29)
	bladeW := 0.17
	bladeT := 0.022
	nBladeSegs := 7
	segL := bladeLen / float64(nBladeSegs)

	bk.matteBlack.addBox([3]float64{0, cbY, cbZ - 0.032}, [3]float64{0.16, 0.18, 0.045})
	for bi, ang := range []float64{math.Pi / 4.0, -math.Pi / 4.0} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := [3]float64{ca, sa, 0}
		ry := [3]float64{-sa, ca, 0}
		rz := [3]float64{0, 0, 1}
		zOff := float64(bi) * 0.024
		for i := 0; i < nBladeSegs; i++ {
			offset := -bladeLen*0.5 + (float64(i)+0.5)*segL
			c := mlvxVecAdd([3]float64{0, cbY, cbZ + zOff}, mlvxVecScale(rx, offset))
			target := bk.enamelYel
			if i%2 == 1 {
				target = bk.matteBlack
			}
			target.addOrientedBox(c, rx, ry, rz, segL+0.002, bladeW, bladeT)
		}
	}

	// 4. Illuminated directional arrow indicator box (Shinkou Houkou Shijiki).
	arrowY := h * 0.66
	arrowZ := mastR + 0.08
	boxW, boxH, boxD := 0.54, 0.24, 0.14
	// Matte-black steel box with overhanging rain visor.
	bk.matteBlack.addBox([3]float64{0, arrowY, arrowZ}, [3]float64{boxW, boxH, boxD})
	bk.matteBlack.addBox([3]float64{0, arrowY + boxH*0.5 + 0.012, arrowZ + 0.05}, [3]float64{boxW + 0.04, 0.024, boxD + 0.10})
	// Glowing amber directional arrow pointing right (>).
	az := arrowZ + boxD*0.5 + 0.008
	bk.signalAmber.addBox([3]float64{-0.03, arrowY, az}, [3]float64{0.24, 0.042, 0.014})
	for _, s := range []float64{-1, 1} {
		ang := s * (-math.Pi / 4.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bk.signalAmber.addOrientedBox(
			[3]float64{0.11, arrowY + s*0.042, az},
			[3]float64{ca, sa, 0}, [3]float64{-sa, ca, 0}, [3]float64{0, 0, 1},
			0.14, 0.038, 0.014,
		)
	}

	// 5. Dual hooded flashing red signal lamps below arrow box.
	lampY := h * 0.52
	lampSpan := 0.42
	bk.matteBlack.addBox([3]float64{0, lampY, 0}, [3]float64{0.20, 0.16, 0.18})
	bk.matteBlack.addCylinder([3]float64{-lampSpan, lampY, 0}, [3]float64{lampSpan, lampY, 0}, 0.032, 0.032, 14, true, true)
	for _, side := range []float64{-1, 1} {
		mlvxAddSignalLamp(bk, [3]float64{side * lampSpan, lampY, 0.12}, 0.115, 0.22, true)
	}

	// 6. Motorized Shadanki barrier actuator pedestal & yellow-black striped barrier pole.
	actX := 0.46
	actH := math.Min(1.06, h*0.28)
	// Pedestal housing sitting on concrete plinth.
	bk.cabinetGray.addBox([3]float64{actX, baseH + (actH-baseH)*0.5, 0.08}, [3]float64{0.34, actH - baseH, 0.34})
	bk.matteBlack.addDome([3]float64{actX, actH, 0.08}, [3]float64{0, 1, 0}, 0.17, 0.11, 18, 6)

	// Pivot rotation (0 = lowered horizontal, 1 = raised 84 deg).
	armAngle := opts.Open * (84.0 * math.Pi / 180.0)
	piv := mlvxNewPivot([3]float64{actX, actH - 0.10, 0.28}, armAngle)

	// Compact cast-iron counterweight arm on -X side.
	piv.addBox(bk.matteBlack, -0.34, 0, 0, 0.62, 0.055, 0.045)
	piv.addCylinder(bk.matteBlack, [3]float64{-0.58, 0, -0.075}, [3]float64{-0.58, 0, 0.075}, 0.135, 0.135, 16, true, true)

	// Metal root clamping collar.
	piv.addCylinder(bk.galvanized, [3]float64{-0.06, 0, 0}, [3]float64{0.28, 0, 0}, 0.050, 0.044, 14, true, true)

	// Long slender round yellow-and-black striped barrier pole extending to opts.Width.
	poleStart := 0.26
	poleEnd := w
	poleLen := math.Max(1.0, poleEnd-poleStart)
	nStripes := int(math.Max(8, math.Round(poleLen/0.32)))
	for i := 0; i < nStripes; i++ {
		t0 := float64(i) / float64(nStripes)
		t1 := float64(i+1) / float64(nStripes)
		x0 := poleStart + t0*poleLen
		x1 := poleStart + t1*poleLen
		r0 := 0.042*(1.0-t0) + 0.022*t0
		r1 := 0.042*(1.0-t1) + 0.022*t1
		target := bk.enamelYel
		if i%2 == 1 {
			target = bk.matteBlack
		}
		piv.addCylinder(target, [3]float64{x0, 0, 0}, [3]float64{x1, 0, 0}, r0, r1, 14, i == 0, i == nStripes-1)
	}
	// Reflective red tip cap.
	piv.addCylinder(bk.enamelRed, [3]float64{poleEnd, 0, 0}, [3]float64{poleEnd + 0.08, 0, 0}, 0.023, 0.018, 12, false, true)
	// Mid-span glowing amber warning marker reflector pod on the pole.
	midX := poleStart + poleLen*0.55
	piv.addBox(bk.matteBlack, midX, 0.042, 0, 0.06, 0.032, 0.042)
	piv.addCylinder(bk.signalAmber, [3]float64{midX, 0.056, 0}, [3]float64{midX, 0.095, 0}, 0.020, 0.016, 10, true, true)

	// Hanging yellow-and-black flexible warning fringe curtain along inner half of pole.
	nFringe := 5
	for i := 0; i < nFringe; i++ {
		fx := poleStart + poleLen*(0.20+0.12*float64(i))
		target := bk.enamelYel
		if i%2 == 1 {
			target = bk.matteBlack
		}
		piv.addBox(target, fx, -0.22, 0, 0.042, 0.36, 0.012)
	}

	_ = rng.float01()
}

// -----------------------------------------------------------------------------
// Style 3: European Rural Timber-and-Steel Swinging Crossing Gate
// -----------------------------------------------------------------------------

func mlvxBuildRural(bk *mlvxBuckets, opts mlvxOptions, rng *mlvxRNG) {
	h := opts.Height
	w := opts.Width
	d := opts.Depth

	// 1. Wooden railway sleeper apron on Y = 0 + stone/concrete abutment plinth.
	sleeperH := 0.14
	sleeperW := 0.22
	nSleepers := int(math.Max(3, math.Round(d/0.38)))
	apronLen := w + 0.65
	for i := 0; i < nSleepers; i++ {
		frac := 0.0
		if nSleepers > 1 {
			frac = float64(i)/float64(nSleepers-1) - 0.5
		}
		sz := frac * (d - sleeperW)
		bk.timber.addBox([3]float64{w * 0.45, sleeperH * 0.5, sz}, [3]float64{apronLen, sleeperH, sleeperW})
	}

	// Heavy stone/concrete pivot abutment plinth at X = 0.
	plinthH := 0.32
	bk.concrete.addBox([3]float64{0, plinthH * 0.5, 0}, [3]float64{0.82, plinthH, math.Max(0.70, d*0.68)})

	// 2. Stout timber pivot post with forged iron side braces & pivot saddle.
	pivotY := math.Min(1.18, h*0.32)
	postH := pivotY + 0.28
	bk.timber.addBox([3]float64{0, plinthH + (postH-plinthH)*0.5, -0.14}, [3]float64{0.20, postH - plinthH, 0.20})
	bk.timber.addBox([3]float64{0, plinthH + (postH-plinthH)*0.5, 0.14}, [3]float64{0.20, postH - plinthH, 0.20})
	// Forged iron yoke cap across twin timber posts.
	bk.matteBlack.addBox([3]float64{0, postH + 0.03, 0}, [3]float64{0.26, 0.07, 0.52})
	// Diagonal iron braces bolted to plinth.
	for _, side := range []float64{-1, 1} {
		bk.matteBlack.addCylinder(
			[3]float64{side * 0.32, plinthH, 0.14},
			[3]float64{0, pivotY - 0.10, 0.14},
			0.024, 0.024, 10, true, true,
		)
	}
	// Hand-crank gear wheel on front side of pivot.
	bk.matteBlack.addCylinder([3]float64{0, pivotY, 0.24}, [3]float64{0, pivotY, 0.30}, 0.19, 0.19, 20, true, true)
	bk.galvanized.addCylinder([3]float64{0, pivotY, 0.22}, [3]float64{0, pivotY, 0.34}, 0.045, 0.045, 12, true, true)

	// 3. Far-side timber catch rest-post (cradle fork) at X ≈ w * 0.90.
	restX := w * 0.90
	restH := pivotY - 0.06
	bk.concrete.addBox([3]float64{restX, 0.18, 0}, [3]float64{0.34, 0.20, 0.34})
	bk.timber.addBox([3]float64{restX, 0.28 + (restH-0.28)*0.5, 0}, [3]float64{0.14, restH - 0.28, 0.14})
	// Iron U-cradle fork at top of rest post.
	bk.matteBlack.addBox([3]float64{restX, restH + 0.02, 0}, [3]float64{0.16, 0.04, 0.16})
	bk.matteBlack.addBox([3]float64{restX, restH + 0.10, -0.065}, [3]float64{0.14, 0.14, 0.025})
	bk.matteBlack.addBox([3]float64{restX, restH + 0.10, 0.065}, [3]float64{0.14, 0.14, 0.025})

	// 4. Vintage timber-and-steel signal mast with European St. Andrew's Cross (Andreaskreuz),
	//    warning bell & railway lantern beside the pivot (-X side).
	mastX := -0.58
	mastZ := -0.18
	bk.concrete.addBox([3]float64{mastX, 0.16, mastZ}, [3]float64{0.42, 0.32, 0.42})
	mastTopY := h - 0.24
	bk.timber.addBox([3]float64{mastX, 0.32 + (mastTopY-0.32)*0.5, mastZ}, [3]float64{0.15, mastTopY - 0.32, 0.15})
	// Iron top cap + mechanical warning bell.
	mlvxAddWarningBell(bk, [3]float64{mastX, mastTopY, mastZ}, 0.16)

	// European Andreaskreuz (white X blades with red-painted tips).
	cbY := h * 0.72
	cbZ := mastZ + 0.105
	bladeLen := math.Min(1.16, h*0.30)
	bladeW := 0.17
	bladeT := 0.024
	for bi, ang := range []float64{math.Pi / 4.0, -math.Pi / 4.0} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := [3]float64{ca, sa, 0}
		ry := [3]float64{-sa, ca, 0}
		rz := [3]float64{0, 0, 1}
		zOff := float64(bi) * 0.026
		// White center section.
		bk.enamelWhite.addOrientedBox([3]float64{mastX, cbY, cbZ + zOff}, rx, ry, rz, bladeLen*0.58, bladeW, bladeT)
		// Red-painted chevron tips at both ends.
		for _, side := range []float64{-1, 1} {
			tipC := mlvxVecAdd([3]float64{mastX, cbY, cbZ + zOff}, mlvxVecScale(rx, side*bladeLen*0.395))
			bk.enamelRed.addOrientedBox(tipC, rx, ry, rz, bladeLen*0.21, bladeW, bladeT)
		}
	}

	// Vintage hooded railway signal lantern on iron bracket.
	lantY := h * 0.50
	bk.matteBlack.addBox([3]float64{mastX + 0.18, lantY, mastZ + 0.06}, [3]float64{0.34, 0.045, 0.045})
	mlvxAddSignalLamp(bk, [3]float64{mastX + 0.34, lantY, mastZ + 0.14}, 0.11, 0.19, false)
	// Amber side warning beacon above lantern.
	bk.matteBlack.addBox([3]float64{mastX + 0.34, lantY + 0.24, mastZ + 0.10}, [3]float64{0.11, 0.11, 0.11})
	bk.signalAmber.addDome([3]float64{mastX + 0.34, lantY + 0.24, mastZ + 0.155}, [3]float64{0, 0, 1}, 0.042, 0.022, 12, 5)

	// 5. Counterweighted red-and-white striped boom with hanging slatted lattice skirt.
	armAngle := opts.Open * (78.0 * math.Pi / 180.0)
	piv := mlvxNewPivot([3]float64{0, pivotY, 0}, armAngle)

	// Rear riveted iron counterweight ballast drum on -X end.
	piv.addBox(bk.matteBlack, -0.36, 0, 0, 0.72, 0.095, 0.095)
	piv.addBox(bk.matteBlack, -0.66, 0, 0, 0.30, 0.26, 0.24)
	piv.addCylinder(bk.galvanized, [3]float64{-0.66, 0, -0.14}, [3]float64{-0.66, 0, 0.14}, 0.035, 0.035, 12, true, true)

	// Tapered red-and-white striped wooden/steel boom extending to opts.Width.
	armStart := 0.04
	armEnd := w
	armLen := armEnd - armStart
	nStripes := int(math.Max(6, math.Round(armLen/0.42)))
	segLen := armLen / float64(nStripes)
	for i := 0; i < nStripes; i++ {
		tMid := (float64(i) + 0.5) / float64(nStripes)
		xMid := armStart + (float64(i)+0.5)*segLen
		segH := 0.12*(1.0-tMid) + 0.072*tMid
		segT := 0.075*(1.0-tMid) + 0.048*tMid
		target := bk.enamelRed
		if i%2 == 1 {
			target = bk.enamelWhite
		}
		piv.addBox(target, xMid, 0, 0, segLen+0.002, segH, segT)
	}

	// Folding hanging slatted lattice skirt beneath the boom (retracts cleanly as open -> 1).
	skirtScale := 1.0 - 0.72*opts.Open
	skirtH := 0.62 * skirtScale
	skirtStart := 0.42
	skirtEnd := math.Max(skirtStart+0.6, w*0.82)
	skirtSpan := skirtEnd - skirtStart
	nSlats := int(math.Max(5, math.Round(skirtSpan/0.34)))
	for i := 0; i <= nSlats; i++ {
		sx := skirtStart + float64(i)/float64(nSlats)*skirtSpan
		target := bk.enamelWhite
		if i%2 == 1 {
			target = bk.enamelRed
		}
		piv.addBox(target, sx, -0.05-skirtH*0.5, 0, 0.032, skirtH, 0.016)
	}
	// Bottom horizontal lattice tie bar.
	piv.addBox(bk.galvanized, (skirtStart+skirtEnd)*0.5, -0.05-skirtH, 0, skirtSpan+0.04, 0.026, 0.022)

	_ = rng.float01()
}

// -----------------------------------------------------------------------------
// Procedural mesh builder primitives
// -----------------------------------------------------------------------------

type mlvxBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mlvxBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mlvxVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mlvxBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mlvxBuilder) translateY(dy float64) {
	f := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += f
	}
}

func (b *mlvxBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mlvxBuilder) addBox(center, size [3]float64) {
	b.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size[0], size[1], size[2])
}

func (b *mlvxBuilder) addOrientedBox(center, right, up, fwd [3]float64, sx, sy, sz float64) {
	rx := mlvxVecScale(right, sx*0.5)
	uy := mlvxVecScale(up, sy*0.5)
	fz := mlvxVecScale(fwd, sz*0.5)

	addFace := func(n, a, bVec, c, d [3]float64) {
		v0 := b.addVert(a, n, 0, 0)
		v1 := b.addVert(bVec, n, 1, 0)
		v2 := b.addVert(c, n, 1, 1)
		v3 := b.addVert(d, n, 0, 1)
		b.addTri(v0, v1, v2)
		b.addTri(v0, v2, v3)
	}

	p := func(sr, su, sf float64) [3]float64 {
		q := mlvxVecAdd(center, mlvxVecScale(rx, sr))
		q = mlvxVecAdd(q, mlvxVecScale(uy, su))
		return mlvxVecAdd(q, mlvxVecScale(fz, sf))
	}

	addFace(fwd, p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	addFace(mlvxVecScale(fwd, -1), p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
	addFace(right, p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	addFace(mlvxVecScale(right, -1), p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	addFace(up, p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	addFace(mlvxVecScale(up, -1), p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
}

func (b *mlvxBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mlvxVecSub(p1, p0)
	length := mlvxVecLen(axis)
	if length < 1e-7 {
		return
	}
	dir := mlvxVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlvxVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlvxVecNorm(mlvxVecCross(ref, dir))
	vAxis := mlvxVecNorm(mlvxVecCross(dir, uAxis))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mlvxVecAdd(mlvxVecScale(uAxis, ct), mlvxVecScale(vAxis, st))
		n := mlvxVecNorm(mlvxVecAdd(rad, mlvxVecScale(dir, slope)))
		ring0[i] = b.addVert(mlvxVecAdd(p0, mlvxVecScale(rad, r0)), n, u, 0)
		ring1[i] = b.addVert(mlvxVecAdd(p1, mlvxVecScale(rad, r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(ring0[i], ring1[i+1], ring1[i])
		b.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-6 {
		nCap := mlvxVecScale(dir, -1)
		c := b.addVert(p0, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mlvxVecAdd(mlvxVecScale(uAxis, ct), mlvxVecScale(vAxis, st))
			capRing[i] = b.addVert(mlvxVecAdd(p0, mlvxVecScale(rad, r0)), nCap, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		nCap := dir
		c := b.addVert(p1, nCap, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := float64(i) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mlvxVecAdd(mlvxVecScale(uAxis, ct), mlvxVecScale(vAxis, st))
			capRing[i] = b.addVert(mlvxVecAdd(p1, mlvxVecScale(rad, r1)), nCap, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			b.addTri(c, capRing[i], capRing[i+1])
		}
	}
}

// addDome builds a smooth half-ellipsoid dome oriented along axis.
func (b *mlvxBuilder) addDome(center, axis [3]float64, radius, height float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	dir := mlvxVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlvxVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlvxVecNorm(mlvxVecCross(ref, dir))
	vAxis := mlvxVecNorm(mlvxVecCross(dir, uAxis))

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mlvxVecAdd(mlvxVecScale(uAxis, ct), mlvxVecScale(vAxis, st))
			p := mlvxVecAdd(center, mlvxVecScale(rad, radius*cp))
			p = mlvxVecAdd(p, mlvxVecScale(dir, height*sp))
			n := mlvxVecAdd(mlvxVecScale(rad, cp/math.Max(radius, 1e-6)), mlvxVecScale(dir, sp/math.Max(height, 1e-6)))
			row[s] = b.addVert(p, n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			v00 := grid[r][s]
			v10 := grid[r][s+1]
			v01 := grid[r+1][s]
			v11 := grid[r+1][s+1]
			b.addTri(v00, v10, v01)
			if r < rings-1 {
				b.addTri(v10, v11, v01)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Math & file helpers
// -----------------------------------------------------------------------------

func mlvxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlvxVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlvxVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlvxVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlvxVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlvxVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlvxVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlvxVecNorm(a [3]float64) [3]float64 {
	l := mlvxVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mlvxClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mlvxCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mlvxCombinedBounds(builders ...*mlvxBuilder) ([3]float64, [3]float64) {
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

func mlvxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlevelcrossing-*.tmp")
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
