package meshpl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mplbnStyleVictorian = "victorian"
	mplbnStyleCanopy    = "canopy"
	mplbnStyleModern    = "modern"

	mplbnDefaultStyle  = mplbnStyleVictorian
	mplbnDefaultWidth  = 2.4
	mplbnDefaultDepth  = 1.15
	mplbnDefaultHeight = 0.0 // 0 selects style-appropriate default height
	mplbnDefaultSlats  = 5
	mplbnDefaultSeed   = int64(1)

	mplbnMinWidth  = 1.2
	mplbnMaxWidth  = 6.0
	mplbnMinDepth  = 0.7
	mplbnMaxDepth  = 2.2
	mplbnMinHeight = 0.9
	mplbnMaxHeight = 4.5
	mplbnMinSlats  = 3
	mplbnMaxSlats  = 10
)

var MeshplatformbenchCommand = &clikit.Command{
	Name:    "meshplatformbench",
	Summary: "Generate procedural train station double-sided cast-iron & oak platform bench and canopy GLBs (victorian, canopy, modern)",
	Define:  mplbnDefine,
}

type mplbnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Slats  int
	Lit    bool
	Seed   int64
}

type mplbnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Slats     int        `json:"slats"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mplbnResult struct {
	clikit.Result
	mplbnReport
}

func mplbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		slats   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplbnDefaultStyle, "platform bench `style`: victorian, canopy, or modern")
	fs.Float64Var(&width, "width", mplbnDefaultWidth, "bench length along X in `meters` (1.2..6.0)")
	fs.Float64Var(&depth, "depth", mplbnDefaultDepth, "double-sided footprint depth along Z in `meters` (0.7..2.2)")
	fs.Float64Var(&height, "height", mplbnDefaultHeight, "overall structure height along Y in `meters` (0 uses style default; otherwise 0.9..4.5)")
	fs.IntVar(&slats, "slats", mplbnDefaultSlats, "number of `slats` per seat and per backrest (3..10)")
	fs.BoolVar(&lit, "lit", true, "enable glowing overhead lamp, canopy lantern, or backlit timetable light")
	fs.Int64Var(&seed, "seed", mplbnDefaultSeed, "deterministic PRNG `seed` for subtle slat and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh platformbench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh platformbench needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mplbnValidStyle(style) {
			return clikit.Usagef("-style must be victorian, canopy, or modern, got %q", style)
		}

		if !mplbnIsFinite(width) || width < mplbnMinWidth || width > mplbnMaxWidth {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", mplbnMinWidth, mplbnMaxWidth, width)
		}
		if !mplbnIsFinite(depth) || depth < mplbnMinDepth || depth > mplbnMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", mplbnMinDepth, mplbnMaxDepth, depth)
		}
		if !mplbnIsFinite(height) || (height != 0 && (height < mplbnMinHeight || height > mplbnMaxHeight)) {
			return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mplbnMinHeight, mplbnMaxHeight, height)
		}
		if slats < mplbnMinSlats || slats > mplbnMaxSlats {
			return clikit.Usagef("-slats must be in [%d, %d], got %d", mplbnMinSlats, mplbnMaxSlats, slats)
		}

		opts := mplbnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Slats:  slats,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mplbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplbnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshplatformbench"},
			mplbnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, slats=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Slats, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplbnValidStyle(style string) bool {
	switch style {
	case mplbnStyleVictorian, mplbnStyleCanopy, mplbnStyleModern:
		return true
	default:
		return false
	}
}

func mplbnResolveHeight(style string, height float64) float64 {
	if height > 0 {
		return height
	}
	switch style {
	case mplbnStyleCanopy:
		return 2.85
	case mplbnStyleModern:
		return 2.35
	default:
		return 1.65
	}
}

// -----------------------------------------------------------------------------
// Submesh & Material Buckets
// -----------------------------------------------------------------------------

type mplbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mplbnBuckets struct {
	wood   *mplbnSubmesh
	iron   *mplbnSubmesh
	brass  *mplbnSubmesh
	sign   *mplbnSubmesh
	canopy *mplbnSubmesh
	glass  *mplbnSubmesh
	light  *mplbnSubmesh
}

func mplbnNewBuckets() *mplbnBuckets {
	return &mplbnBuckets{
		wood:   &mplbnSubmesh{},
		iron:   &mplbnSubmesh{},
		brass:  &mplbnSubmesh{},
		sign:   &mplbnSubmesh{},
		canopy: &mplbnSubmesh{},
		glass:  &mplbnSubmesh{},
		light:  &mplbnSubmesh{},
	}
}

func (b *mplbnBuckets) all() []*mplbnSubmesh {
	return []*mplbnSubmesh{b.wood, b.iron, b.brass, b.sign, b.canopy, b.glass, b.light}
}

type mplbnMatSlot struct {
	name      string
	sub       *mplbnSubmesh
	color     [3]float64
	alpha     float32
	alphaMode render3d.AlphaMode
	emissive  math3d.Vec3
	roughness float32
	metallic  float32
}

func mplbnMaterialSlots(b *mplbnBuckets, style string, lit bool) []mplbnMatSlot {
	switch style {
	case mplbnStyleModern:
		lightColor := mplbnHexLinear(0xc8, 0xd4, 0xde)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.45)
		if lit {
			lightColor = mplbnHexLinear(0xec, 0xf6, 0xff)
			lightEmissive = math3d.Vec3{X: 1.55, Y: 1.85, Z: 2.15}
			lightRough = 0.14
		}
		return []mplbnMatSlot{
			{
				name:      "bench_wood_trim",
				sub:       b.wood,
				color:     mplbnHexLinear(0x7c, 0x56, 0x36),
				alpha:     1.0,
				roughness: 0.48,
				metallic:  0.0,
			},
			{
				name:      "bench_stainless_steel",
				sub:       b.iron,
				color:     mplbnHexLinear(0xb8, 0xc0, 0xc8),
				alpha:     1.0,
				roughness: 0.24,
				metallic:  0.92,
			},
			{
				name:      "bench_anodized_trim",
				sub:       b.brass,
				color:     mplbnHexLinear(0x2a, 0x30, 0x38),
				alpha:     1.0,
				roughness: 0.36,
				metallic:  0.78,
			},
			{
				name:      "bench_timetable_frame",
				sub:       b.sign,
				color:     mplbnHexLinear(0x18, 0x20, 0x2b),
				alpha:     1.0,
				roughness: 0.28,
				metallic:  0.42,
			},
			{
				name:      "bench_perforated_steel",
				sub:       b.canopy,
				color:     mplbnHexLinear(0x88, 0x92, 0x9c),
				alpha:     1.0,
				roughness: 0.34,
				metallic:  0.86,
			},
			{
				name:      "bench_polycarbonate_hood",
				sub:       b.glass,
				color:     mplbnHexLinear(0x9a, 0xba, 0xc8),
				alpha:     0.42,
				alphaMode: render3d.AlphaBlend,
				roughness: 0.10,
				metallic:  0.04,
			},
			{
				name:      "bench_timetable_light",
				sub:       b.light,
				color:     lightColor,
				alpha:     1.0,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}

	case mplbnStyleCanopy:
		lightColor := mplbnHexLinear(0xc8, 0xc2, 0xb2)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.42)
		if lit {
			lightColor = mplbnHexLinear(0xff, 0xe8, 0xb8)
			lightEmissive = math3d.Vec3{X: 2.25, Y: 1.68, Z: 0.86}
			lightRough = 0.16
		}
		return []mplbnMatSlot{
			{
				name:      "bench_varnished_oak",
				sub:       b.wood,
				color:     mplbnHexLinear(0x8f, 0x56, 0x28),
				alpha:     1.0,
				roughness: 0.40,
				metallic:  0.0,
			},
			{
				name:      "bench_cast_iron",
				sub:       b.iron,
				color:     mplbnHexLinear(0x1c, 0x25, 0x23),
				alpha:     1.0,
				roughness: 0.46,
				metallic:  0.82,
			},
			{
				name:      "bench_aged_brass",
				sub:       b.brass,
				color:     mplbnHexLinear(0xc9, 0xa2, 0x4b),
				alpha:     1.0,
				roughness: 0.28,
				metallic:  0.90,
			},
			{
				name:      "bench_enamel_sign",
				sub:       b.sign,
				color:     mplbnHexLinear(0x16, 0x33, 0x4f),
				alpha:     1.0,
				roughness: 0.22,
				metallic:  0.14,
			},
			{
				name:      "bench_canopy_steel",
				sub:       b.canopy,
				color:     mplbnHexLinear(0x28, 0x45, 0x3d),
				alpha:     1.0,
				roughness: 0.42,
				metallic:  0.65,
			},
			{
				name:      "bench_canopy_glass",
				sub:       b.glass,
				color:     mplbnHexLinear(0x9e, 0xc4, 0xc0),
				alpha:     0.38,
				alphaMode: render3d.AlphaBlend,
				roughness: 0.08,
				metallic:  0.05,
			},
			{
				name:      "bench_lantern_lamp",
				sub:       b.light,
				color:     lightColor,
				alpha:     1.0,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}

	default: // victorian
		lightColor := mplbnHexLinear(0xd0, 0xc8, 0xb8)
		lightEmissive := math3d.Vec3{}
		lightRough := float32(0.42)
		if lit {
			lightColor = mplbnHexLinear(0xff, 0xea, 0xbc)
			lightEmissive = math3d.Vec3{X: 2.15, Y: 1.60, Z: 0.82}
			lightRough = 0.16
		}
		return []mplbnMatSlot{
			{
				name:      "bench_varnished_oak",
				sub:       b.wood,
				color:     mplbnHexLinear(0x94, 0x59, 0x2a),
				alpha:     1.0,
				roughness: 0.38,
				metallic:  0.0,
			},
			{
				name:      "bench_cast_iron",
				sub:       b.iron,
				color:     mplbnHexLinear(0x1b, 0x23, 0x21),
				alpha:     1.0,
				roughness: 0.46,
				metallic:  0.84,
			},
			{
				name:      "bench_aged_brass",
				sub:       b.brass,
				color:     mplbnHexLinear(0xcc, 0xa5, 0x4e),
				alpha:     1.0,
				roughness: 0.26,
				metallic:  0.92,
			},
			{
				name:      "bench_enamel_sign",
				sub:       b.sign,
				color:     mplbnHexLinear(0x4c, 0x18, 0x20),
				alpha:     1.0,
				roughness: 0.20,
				metallic:  0.12,
			},
			{
				name:      "bench_enamel_cream",
				sub:       b.canopy,
				color:     mplbnHexLinear(0xe8, 0xe0, 0xcf),
				alpha:     1.0,
				roughness: 0.32,
				metallic:  0.04,
			},
			{
				name:      "bench_lamp_glass",
				sub:       b.glass,
				color:     mplbnHexLinear(0xd6, 0xe2, 0xe0),
				alpha:     0.40,
				alphaMode: render3d.AlphaBlend,
				roughness: 0.10,
				metallic:  0.04,
			},
			{
				name:      "bench_plaque_lamp",
				sub:       b.light,
				color:     lightColor,
				alpha:     1.0,
				emissive:  lightEmissive,
				roughness: lightRough,
				metallic:  0.0,
			},
		}
	}
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

func mplbnBuild(opts mplbnOptions) (*scenemodel.Built, mplbnReport, error) {
	if !mplbnValidStyle(opts.Style) {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: unknown style %q", opts.Style)
	}
	if !mplbnIsFinite(opts.Width) || opts.Width < mplbnMinWidth || opts.Width > mplbnMaxWidth {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: width must be in [%.1f, %.1f], got %v", mplbnMinWidth, mplbnMaxWidth, opts.Width)
	}
	if !mplbnIsFinite(opts.Depth) || opts.Depth < mplbnMinDepth || opts.Depth > mplbnMaxDepth {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: depth must be in [%.1f, %.1f], got %v", mplbnMinDepth, mplbnMaxDepth, opts.Depth)
	}
	if !mplbnIsFinite(opts.Height) || (opts.Height != 0 && (opts.Height < mplbnMinHeight || opts.Height > mplbnMaxHeight)) {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: height must be 0 or in [%.1f, %.1f], got %v", mplbnMinHeight, mplbnMaxHeight, opts.Height)
	}
	if opts.Slats < mplbnMinSlats || opts.Slats > mplbnMaxSlats {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: slats must be in [%d, %d], got %d", mplbnMinSlats, mplbnMaxSlats, opts.Slats)
	}

	resolvedH := mplbnResolveHeight(opts.Style, opts.Height)
	b := mplbnNewBuckets()
	rng := mplbnNewRNG(opts.Seed)

	switch opts.Style {
	case mplbnStyleVictorian:
		mplbnBuildVictorian(b, rng, opts.Width, opts.Depth, resolvedH, opts.Slats)
	case mplbnStyleCanopy:
		mplbnBuildCanopy(b, rng, opts.Width, opts.Depth, resolvedH, opts.Slats)
	case mplbnStyleModern:
		mplbnBuildModern(b, rng, opts.Width, opts.Depth, resolvedH, opts.Slats)
	}

	// Ground cleanly so the lowest vertex rests at y = 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	slots := mplbnMaterialSlots(b, opts.Style, opts.Lit)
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
				W: sl.alpha,
			},
			Emissive:  sl.emissive,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			AlphaMode: sl.alphaMode,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("platformbench")
	if err := root.AddChild(node); err != nil {
		return nil, mplbnReport{}, fmt.Errorf("gen mesh platformbench: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"platformbench": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "platformbench",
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

	rep := mplbnReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    resolvedH,
		Slats:     opts.Slats,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mplbnCleanVec3(bMin),
		BoundsMax: mplbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mplbnWriteGLB(outPath string, opts mplbnOptions) (mplbnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplbnReport{}, errors.New("gen mesh platformbench: output path is required")
	}
	built, rep, err := mplbnBuild(opts)
	if err != nil {
		return mplbnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplbnReport{}, fmt.Errorf("gen mesh platformbench: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplbnReport{}, fmt.Errorf("gen mesh platformbench: mkdir: %w", err)
	}
	if err := mplbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplbnReport{}, fmt.Errorf("gen mesh platformbench: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Heritage Cast-Iron & Oak Double-Sided Bench Core (shared by victorian & canopy)
// -----------------------------------------------------------------------------

func mplbnFrameXPositions(width float64) []float64 {
	inset := math.Min(0.14, width*0.08)
	halfSpan := width*0.5 - inset
	nFrames := 2
	if width >= 1.9 {
		nFrames = 3
	}
	if width >= 3.6 {
		nFrames = 4
	}
	if width >= 5.0 {
		nFrames = 5
	}
	xs := make([]float64, nFrames)
	for i := 0; i < nFrames; i++ {
		t := float64(i) / float64(nFrames-1)
		xs[i] = -halfSpan + t*(2.0*halfSpan)
	}
	return xs
}

// mplbnSeatPoint evaluates the contoured seat profile for side s in {-1, +1} and t in [0, 1]
// where t=0 is near the central spine and t=1 is the rolled front edge.
func mplbnSeatPoint(depth, seatY, side, t float64) (y, z, slopeDeg float64) {
	halfD := depth * 0.5
	zInner := 0.085
	zOuter := halfD - 0.03
	z = side * (zInner + t*(zOuter-zInner))
	// Gentle ergonomic scoop: dips ~1.8 cm in the middle, lifts slightly at the front knee roll.
	dip := -0.022 * math.Sin(t*math.Pi)
	lift := 0.016 * t * t
	y = seatY + dip + lift
	// Approximate derivative dy/dz for slat tilt.
	dz := zOuter - zInner
	dydt := -0.022*math.Pi*math.Cos(t*math.Pi) + 0.032*t
	slopeDeg = math.Atan2(dydt, dz) * (180.0 / math.Pi) * side
	return y, z, slopeDeg
}

// mplbnBackPoint evaluates the reclined backrest profile for side s in {-1, +1} and t in [0, 1]
// where t=0 is the lumbar base and t=1 is the top rail.
func mplbnBackPoint(seatY, backTopY, side, t float64) (y, z, tiltDeg float64) {
	y0 := seatY + 0.06
	y = y0 + t*(backTopY-y0)
	// Backrests lean inward toward z=0 as they rise, forming a sturdy back-to-back A-profile.
	zBase := 0.095
	zTop := 0.028
	curve := 0.016 * math.Sin(t*math.Pi)
	z = side * (zBase + t*(zTop-zBase) + curve)
	dy := backTopY - y0
	dzdt := (zTop - zBase) + 0.016*math.Pi*math.Cos(t*math.Pi)
	tiltDeg = math.Atan2(dzdt, dy) * (180.0 / math.Pi) * side
	return y, z, tiltDeg
}

func mplbnBuildHeritageBenchCore(b *mplbnBuckets, rng *mplbnRNG, width, depth, seatY, backTopY float64, slats int) []float64 {
	frameXs := mplbnFrameXPositions(width)
	halfD := depth * 0.5

	// 1. Cast-iron end and intermediate frames with scrolled legs, medallions, and armrests.
	for idx, fx := range frameXs {
		isOuter := idx == 0 || idx == len(frameXs)-1
		mplbnAddCastIronFrame(b, fx, depth, seatY, backTopY, isOuter)
	}

	// 2. Longitudinal cast-iron under-seat tie stretchers and center spine bar.
	x0, x1 := frameXs[0], frameXs[len(frameXs)-1]
	mplbnAddCylinder(b.iron, [3]float64{x0, 0.20, 0}, [3]float64{x1, 0.20, 0}, 0.018, 0.018, 10, true, true)
	for _, side := range []float64{-1, 1} {
		zBrace := side * (halfD * 0.54)
		mplbnAddCylinder(b.iron, [3]float64{x0, 0.28, zBrace}, [3]float64{x1, 0.28, zBrace}, 0.013, 0.013, 10, true, true)
		// Diagonal stability struts at outer bays.
		for _, endX := range []float64{x0, x1} {
			dir := 1.0
			if endX > 0 {
				dir = -1.0
			}
			mplbnAddCylinder(b.iron,
				[3]float64{endX, 0.16, zBrace},
				[3]float64{endX + dir*0.26, seatY - 0.04, zBrace},
				0.010, 0.010, 8, true, true)
		}
	}
	// Central spine beam connecting the top of the backrest frames.
	mplbnAddBox(b.iron, 0, backTopY-0.015, 0, (x1-x0)+0.06, 0.036, 0.056)

	// 3. Contoured varnished oak slats on both +Z and -Z faces, plus domed brass carriage bolts.
	slatThick := 0.024
	seatSpan := halfD - 0.12
	seatSlatW := math.Min(0.088, (seatSpan/float64(slats))*0.82)
	backSpan := (backTopY - seatY) - 0.09
	backSlatW := math.Min(0.085, (backSpan/float64(slats))*0.80)

	for _, side := range []float64{-1, 1} {
		// Seat slats.
		for i := 0; i < slats; i++ {
			t := 0.0
			if slats > 1 {
				t = float64(i) / float64(slats-1)
			} else {
				t = 0.5
			}
			sy, sz, slopeDeg := mplbnSeatPoint(depth, seatY, side, t)
			jitterY := (rng.float64() - 0.5) * 0.002
			ang := slopeDeg * math.Pi / 180.0
			axisX := [3]float64{1, 0, 0}
			axisZ := [3]float64{0, math.Sin(ang), math.Cos(ang)}
			axisY := [3]float64{0, math.Cos(ang), -math.Sin(ang)}
			// Slight front bullnose lip on the outermost slat.
			thick := slatThick
			if i == slats-1 {
				thick = slatThick * 1.18
			}
			mplbnAddOrientedBox(b.wood, [3]float64{0, sy + jitterY, sz}, axisX, axisY, axisZ, width, thick, seatSlatW)

			// Brass carriage bolts where each slat meets each iron frame.
			boltY := sy + jitterY + axisY[1]*(thick*0.5+0.003)
			boltZ := sz + axisY[2]*(thick*0.5+0.003)
			for _, fx := range frameXs {
				mplbnAddSphere(b.brass, fx, boltY, boltZ, 0.0075, 0.0045, 0.0075, 6, 8)
			}
		}

		// Backrest slats.
		for i := 0; i < slats; i++ {
			t := 0.0
			if slats > 1 {
				t = float64(i) / float64(slats-1)
			} else {
				t = 0.5
			}
			by, bz, tiltDeg := mplbnBackPoint(seatY, backTopY, side, t)
			jitterZ := (rng.float64() - 0.5) * 0.002
			ang := tiltDeg * math.Pi / 180.0
			axisX := [3]float64{1, 0, 0}
			axisY := [3]float64{0, math.Cos(ang), math.Sin(ang)}
			axisZ := [3]float64{0, -math.Sin(ang), math.Cos(ang)}
			mplbnAddOrientedBox(b.wood, [3]float64{0, by, bz + jitterZ}, axisX, axisY, axisZ, width, backSlatW, slatThick)

			// Brass carriage bolts on the outward-facing backrest surface.
			outDir := side
			boltY := by + axisZ[1]*outDir*(slatThick*0.5+0.003)
			boltZ := bz + jitterZ + axisZ[2]*outDir*(slatThick*0.5+0.003)
			for _, fx := range frameXs {
				mplbnAddSphere(b.brass, fx, boltY, boltZ, 0.0075, 0.0075, 0.0045, 6, 8)
			}
		}
	}

	return frameXs
}

func mplbnAddCastIronFrame(b *mplbnBuckets, fx, depth, seatY, backTopY float64, isOuter bool) {
	halfD := depth * 0.5
	frameW := 0.036
	if isOuter {
		frameW = 0.044
	}

	// Central vertical spine web from floor stretcher to backrest crest.
	mplbnAddBox(b.iron, fx, (0.14+backTopY)*0.5, 0, frameW, backTopY-0.14, 0.055)
	// Central base foot pedestal under spine.
	mplbnAddBox(b.iron, fx, 0.07, 0, frameW*1.3, 0.14, 0.12)
	mplbnAddPrism(b.iron, fx, 0.0, 0.025, 0, 0.075, 8)

	for _, side := range []float64{-1, 1} {
		footZ := side * (halfD - 0.05)
		kneeZ := side * (halfD - 0.08)

		// Flared cast-iron anchor footpad resting flush at y = 0 + brass anchor bolt.
		mplbnAddPrism(b.iron, fx, 0.0, 0.026, footZ, 0.056, 8)
		mplbnAddSphere(b.brass, fx, 0.028, footZ, 0.010, 0.006, 0.010, 6, 8)

		// Splayed curved lower leg from footpad up to front seat corner.
		mplbnAddCylinder(b.iron,
			[3]float64{fx, 0.024, footZ},
			[3]float64{fx, seatY * 0.55, side * (halfD - 0.11)},
			0.024, 0.020, 10, true, true)
		mplbnAddCylinder(b.iron,
			[3]float64{fx, seatY * 0.55, side * (halfD - 0.11)},
			[3]float64{fx, seatY - 0.02, kneeZ},
			0.020, 0.022, 10, true, true)

		// Contoured seat support cradle bar following the slat profile.
		const cradleSegs = 6
		for s := 0; s < cradleSegs; s++ {
			t0 := float64(s) / float64(cradleSegs)
			t1 := float64(s+1) / float64(cradleSegs)
			y0, z0, _ := mplbnSeatPoint(depth, seatY-0.022, side, t0)
			y1, z1, _ := mplbnSeatPoint(depth, seatY-0.022, side, t1)
			mplbnAddCylinder(b.iron, [3]float64{fx, y0, z0}, [3]float64{fx, y1, z1}, 0.017, 0.017, 8, true, true)
		}

		// Reclined backrest support rib.
		yB0, zB0, _ := mplbnBackPoint(seatY, backTopY, side, 0.0)
		yB1, zB1, _ := mplbnBackPoint(seatY, backTopY, side, 1.0)
		mplbnAddCylinder(b.iron,
			[3]float64{fx, yB0, zB0 - side*0.022},
			[3]float64{fx, yB1, zB1 - side*0.022},
			0.018, 0.015, 8, true, true)

		// Arched under-seat filigree brace & cast-iron scrollwork medallion ring.
		archZ := side * (halfD * 0.48)
		archY := seatY * 0.48
		ringR := math.Min(0.105, halfD*0.21)
		mplbnAddTorusArc(b.iron,
			[3]float64{fx, archY, archZ},
			[3]float64{0, 0, 1},
			[3]float64{0, 1, 0},
			ringR, 0.012, 0, 2.0*math.Pi, 16, 8, false)
		// Inner decorative brass boss at medallion center.
		mplbnAddSphere(b.brass, fx, archY, archZ, 0.018, 0.018, 0.018, 6, 8)
		// Lower curved tie connecting spine pedestal to front leg.
		mplbnAddCylinder(b.iron,
			[3]float64{fx, 0.14, side * 0.05},
			[3]float64{fx, 0.22, side * (halfD - 0.10)},
			0.013, 0.013, 8, true, true)

		// Swept scrolled cast-iron armrest (full width on outer ends, divider armrest on center frames).
		armY := seatY + 0.185
		armFrontZ := side * (halfD - 0.08)
		armBackZ := side * 0.09
		armR := 0.014
		if isOuter {
			armR = 0.017
		}
		// Horizontal armrest rail with slight arch.
		mplbnAddCylinder(b.iron,
			[3]float64{fx, armY - 0.01, armBackZ},
			[3]float64{fx, armY, armFrontZ},
			armR, armR, 10, true, true)
		// Front vertical scroll support down to seat edge.
		mplbnAddCylinder(b.iron,
			[3]float64{fx, seatY - 0.01, armFrontZ},
			[3]float64{fx, armY - 0.02, armFrontZ},
			armR*0.9, armR*0.9, 8, true, true)
		// Volute scroll curl at front of armrest.
		mplbnAddTorusArc(b.iron,
			[3]float64{fx, armY - 0.028, armFrontZ + side*0.022},
			[3]float64{0, 0, side},
			[3]float64{0, 1, 0},
			0.028, armR*0.75, -0.35*math.Pi, 1.35*math.Pi, 12, 7, true)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Victorian Heritage Station Bench + Elevated Plaque & Finial
// -----------------------------------------------------------------------------

func mplbnBuildVictorian(b *mplbnBuckets, rng *mplbnRNG, width, depth, height float64, slats int) {
	seatY := 0.45
	backTopY := math.Min(0.96, height-0.38)
	if backTopY < seatY+0.30 {
		backTopY = seatY + 0.30
	}

	mplbnBuildHeritageBenchCore(b, rng, width, depth, seatY, backTopY, slats)

	// Elevated central station-name plaque & decorative cresting.
	plaqueW := math.Min(width*0.64, 1.65)
	plaqueH := math.Min(0.32, math.Max(0.18, (height-backTopY)*0.48))
	plaqueTopY := height - 0.14
	plaqueBotY := plaqueTopY - plaqueH
	if plaqueBotY < backTopY+0.08 {
		plaqueBotY = backTopY + 0.08
		plaqueTopY = plaqueBotY + plaqueH
	}
	plaqueMidY := (plaqueBotY + plaqueTopY) * 0.5
	postX := plaqueW * 0.44

	// Twin fluted cast-iron stanchions rising from the backrest spine.
	for _, sx := range []float64{-postX, postX} {
		mplbnAddCylinder(b.iron, [3]float64{sx, backTopY - 0.02, 0}, [3]float64{sx, plaqueTopY + 0.05, 0}, 0.022, 0.018, 12, true, true)
		// Decorative brass collar rings.
		mplbnAddCylinder(b.brass, [3]float64{sx, backTopY + 0.01, 0}, [3]float64{sx, backTopY + 0.04, 0}, 0.030, 0.028, 12, true, true)
		mplbnAddCylinder(b.brass, [3]float64{sx, plaqueBotY - 0.02, 0}, [3]float64{sx, plaqueBotY + 0.005, 0}, 0.027, 0.027, 12, true, true)
		// Small brass finial orbs atop each stanchion.
		mplbnAddSphere(b.brass, sx, plaqueTopY+0.072, 0, 0.026, 0.030, 0.026, 8, 10)
	}

	// Cast-iron perimeter molding frame around the station sign plaque.
	mplbnAddBox(b.iron, 0, plaqueTopY, 0, plaqueW+0.05, 0.032, 0.062)
	mplbnAddBox(b.iron, 0, plaqueBotY, 0, plaqueW+0.05, 0.032, 0.062)
	mplbnAddBox(b.iron, -plaqueW*0.5-0.012, plaqueMidY, 0, 0.030, plaqueH, 0.058)
	mplbnAddBox(b.iron, plaqueW*0.5+0.012, plaqueMidY, 0, 0.030, plaqueH, 0.058)

	// Double-sided enameled station sign board (burgundy enamel + cream border & lettering bars).
	mplbnAddBox(b.sign, 0, plaqueMidY, 0, plaqueW-0.01, plaqueH-0.02, 0.036)
	for _, side := range []float64{-1, 1} {
		faceZ := side * 0.021
		// Cream enamel pin-stripe border.
		mplbnAddBox(b.canopy, 0, plaqueMidY+plaqueH*0.34, faceZ, plaqueW-0.09, 0.012, 0.005)
		mplbnAddBox(b.canopy, 0, plaqueMidY-plaqueH*0.34, faceZ, plaqueW-0.09, 0.012, 0.005)
		// Stylized station-name enamel lettering bars.
		nGlyphs := 7
		glyphSpan := plaqueW - 0.24
		for g := 0; g < nGlyphs; g++ {
			t := float64(g)/float64(nGlyphs-1) - 0.5
			gx := t * glyphSpan
			gw := (glyphSpan / float64(nGlyphs)) * 0.56
			gh := plaqueH * (0.28 + 0.06*float64(g%2))
			mplbnAddBox(b.canopy, gx, plaqueMidY, faceZ+side*0.002, gw, gh, 0.006)
		}
		// Brass corner rivets.
		for _, rx := range []float64{-plaqueW*0.5 + 0.04, plaqueW*0.5 - 0.04} {
			for _, ry := range []float64{plaqueBotY + 0.035, plaqueTopY - 0.035} {
				mplbnAddSphere(b.brass, rx, ry, faceZ+side*0.004, 0.008, 0.008, 0.005, 6, 8)
			}
		}
	}

	// Ornate cresting arch & central turned brass acorn finial reaching y = height.
	crestArchR := math.Min(0.18, plaqueW*0.18)
	mplbnAddTorusArc(b.iron,
		[3]float64{0, plaqueTopY + 0.01, 0},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		crestArchR, 0.012, 0.12*math.Pi, 0.88*math.Pi, 14, 8, true)
	finialBaseY := plaqueTopY + 0.015
	finialTopY := math.Max(height, finialBaseY+0.11)
	mplbnAddCylinder(b.brass, [3]float64{0, finialBaseY, 0}, [3]float64{0, finialTopY - 0.05, 0}, 0.022, 0.012, 10, true, true)
	mplbnAddSphere(b.brass, 0, finialTopY-0.035, 0, 0.028, 0.036, 0.028, 8, 10)
	mplbnAddCylinder(b.brass, [3]float64{0, finialTopY - 0.005, 0}, [3]float64{0, finialTopY, 0}, 0.009, 0.002, 8, true, true)

	// Twin hooded brass plaque lamps projecting over both +Z and -Z sign faces.
	for _, side := range []float64{-1, 1} {
		lampY := plaqueTopY + 0.015
		lampZ := side * 0.135
		// Gooseneck brass bracket arm.
		mplbnAddCylinder(b.brass,
			[3]float64{0, plaqueTopY + 0.005, side * 0.02},
			[3]float64{0, lampY + 0.04, side * 0.095},
			0.009, 0.008, 8, true, true)
		mplbnAddCylinder(b.brass,
			[3]float64{0, lampY + 0.04, side * 0.095},
			[3]float64{0, lampY + 0.01, lampZ},
			0.008, 0.008, 8, true, true)
		// Flared brass shade hood.
		mplbnAddCylinder(b.brass,
			[3]float64{0, lampY + 0.015, lampZ},
			[3]float64{0, lampY - 0.022, lampZ},
			0.024, 0.056, 12, true, true)
		// Glowing bulb globe (controlled by -lit) & thin outer glass lens.
		mplbnAddSphere(b.light, 0, lampY-0.032, lampZ, 0.028, 0.026, 0.028, 8, 10)
		mplbnAddSphere(b.glass, 0, lampY-0.034, lampZ, 0.034, 0.032, 0.034, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Covered Transit Platform Bench with Pitched Iron & Glass Canopy
// -----------------------------------------------------------------------------

func mplbnBuildCanopy(b *mplbnBuckets, rng *mplbnRNG, width, depth, height float64, slats int) {
	seatY := 0.45
	backTopY := 0.96

	mplbnBuildHeritageBenchCore(b, rng, width, depth, seatY, backTopY, slats)

	canopyW := width + 0.56
	canopyD := depth + 1.04
	halfCW := canopyW * 0.5
	halfCD := canopyD * 0.5

	ridgeY := height - 0.12
	pitchDrop := math.Min(0.46, math.Max(0.24, (height-backTopY)*0.22))
	eaveY := ridgeY - pitchDrop
	if eaveY < backTopY+0.85 {
		eaveY = backTopY + 0.85
		ridgeY = eaveY + pitchDrop
	}

	// Fluted cast-iron columns rising along z = 0 from octagonal plinths at y = 0.
	colInset := math.Min(0.32, width*0.18)
	colXs := []float64{-(width*0.5 - colInset), width*0.5 - colInset}
	if width >= 3.8 {
		colXs = []float64{-(width*0.5 - colInset), 0, width*0.5 - colInset}
	}

	for _, cx := range colXs {
		// Octagonal stepped plinth base grounded at y = 0.
		mplbnAddPrism(b.iron, cx, 0.0, 0.09, 0, 0.11, 8)
		mplbnAddPrism(b.iron, cx, 0.09, 0.22, 0, 0.082, 8)
		mplbnAddCylinder(b.brass, [3]float64{cx, 0.21, 0}, [3]float64{cx, 0.24, 0}, 0.072, 0.068, 12, true, true)
		// Main tapered fluted column shaft up to ridge beam.
		mplbnAddCylinder(b.iron, [3]float64{cx, 0.22, 0}, [3]float64{cx, ridgeY - 0.04, 0}, 0.056, 0.044, 14, true, true)
		// Molded capital collar at eave height.
		mplbnAddCylinder(b.iron, [3]float64{cx, eaveY - 0.12, 0}, [3]float64{cx, eaveY - 0.04, 0}, 0.052, 0.078, 12, true, true)
		mplbnAddCylinder(b.brass, [3]float64{cx, eaveY - 0.14, 0}, [3]float64{cx, eaveY - 0.11, 0}, 0.064, 0.064, 12, true, true)

		// Curved cast-iron spandrel brackets flaring out to +Z and -Z eaves.
		for _, side := range []float64{-1, 1} {
			braceStart := [3]float64{cx, eaveY - 0.42, side * 0.04}
			braceEnd := [3]float64{cx, eaveY - 0.02, side * (halfCD - 0.12)}
			mplbnAddCylinder(b.iron, braceStart, braceEnd, 0.018, 0.016, 8, true, true)
			// Decorative spandrel scrollwork ring tucked under the bracket.
			ringZ := side * (halfCD * 0.40)
			ringY := eaveY - 0.18
			mplbnAddTorusArc(b.iron,
				[3]float64{cx, ringY, ringZ},
				[3]float64{0, 0, 1},
				[3]float64{0, 1, 0},
				0.105, 0.011, 0, 2.0*math.Pi, 16, 8, false)
			mplbnAddSphere(b.brass, cx, ringY, ringZ, 0.018, 0.018, 0.018, 6, 8)
		}
	}

	// Central longitudinal ridge beam + heritage ridge cresting & finials.
	mplbnAddBox(b.iron, 0, ridgeY, 0, canopyW+0.04, 0.068, 0.082)
	mplbnAddBox(b.canopy, 0, ridgeY+0.045, 0, canopyW, 0.022, 0.036)
	// End ridge finials reaching y = height.
	for _, ex := range []float64{-halfCW, halfCW} {
		mplbnAddCylinder(b.brass, [3]float64{ex, ridgeY + 0.03, 0}, [3]float64{ex, height - 0.02, 0}, 0.016, 0.008, 8, true, true)
		mplbnAddSphere(b.brass, ex, height-0.02, 0, 0.022, 0.026, 0.022, 8, 10)
	}

	// Pitched rafters, translucent glass skylight panes, eave beams, and scalloped valance fascia.
	nBays := int(math.Max(3, math.Round(canopyW/0.75)))
	slopeLen := math.Hypot(halfCD, pitchDrop)
	slopeAng := math.Atan2(pitchDrop, halfCD)

	for _, side := range []float64{-1, 1} {
		// Eave beam and rain gutter.
		eaveZ := side * halfCD
		mplbnAddBox(b.canopy, 0, eaveY, eaveZ, canopyW+0.04, 0.056, 0.056)
		// Heritage scalloped daggerboard valance hanging beneath the eave.
		nTeeth := int(math.Max(10, math.Round(canopyW/0.14)))
		toothStep := canopyW / float64(nTeeth)
		for t := 0; t < nTeeth; t++ {
			tx := -halfCW + (float64(t)+0.5)*toothStep
			mplbnAddBox(b.canopy, tx, eaveY-0.068, eaveZ, toothStep*0.64, 0.088, 0.016)
			mplbnAddSphere(b.canopy, tx, eaveY-0.115, eaveZ, toothStep*0.26, 0.018, 0.010, 6, 6)
		}

		// Pitched rafters from ridge to eave.
		for i := 0; i <= nBays; i++ {
			rx := -halfCW + (float64(i)/float64(nBays))*canopyW
			pRidge := [3]float64{rx, ridgeY + 0.01, 0}
			pEave := [3]float64{rx, eaveY + 0.01, eaveZ}
			mplbnAddCylinder(b.iron, pRidge, pEave, 0.018, 0.018, 8, true, true)
		}

		// Translucent glass skylight panels between rafters.
		paneMidY := (ridgeY+eaveY)*0.5 + 0.022
		paneMidZ := side * (halfCD * 0.5)
		axisX := [3]float64{1, 0, 0}
		// Along slope from ridge to eave:
		axisZ := [3]float64{0, -math.Sin(slopeAng), side * math.Cos(slopeAng)}
		// Normal pointing upward and outward from the pitched roof:
		axisY := [3]float64{0, math.Cos(slopeAng), side * math.Sin(slopeAng)}
		bayW := canopyW / float64(nBays)
		for i := 0; i < nBays; i++ {
			px := -halfCW + (float64(i)+0.5)*bayW
			mplbnAddOrientedBox(b.glass, [3]float64{px, paneMidY, paneMidZ}, axisX, axisY, axisZ, bayW-0.04, 0.014, slopeLen-0.04)
		}
		// Mid-slope steel purlin bar.
		mplbnAddOrientedBox(b.canopy, [3]float64{0, paneMidY - 0.014, paneMidZ}, axisX, axisY, axisZ, canopyW, 0.020, 0.032)
	}

	// Double-sided enameled platform sign hung neatly between the columns above the backrest.
	signW := math.Min(width*0.58, 1.45)
	signH := 0.24
	signY := backTopY + 0.42
	if signY+signH*0.5 < eaveY-0.38 {
		mplbnAddBox(b.iron, 0, signY, 0, signW+0.04, signH+0.03, 0.048)
		mplbnAddBox(b.sign, 0, signY, 0, signW, signH, 0.056)
		// Mounting brackets to columns.
		mplbnAddCylinder(b.brass, [3]float64{colXs[0], signY, 0}, [3]float64{colXs[len(colXs)-1], signY, 0}, 0.011, 0.011, 8, true, true)
	}

	// Hanging Victorian iron-and-glass station lanterns suspended from the ridge beam.
	lanternXs := []float64{0}
	if width >= 2.2 {
		lanternXs = []float64{-width * 0.26, width * 0.26}
	}
	lanternY := eaveY - 0.20
	for _, lx := range lanternXs {
		// Brass suspension rod from ridge.
		mplbnAddCylinder(b.brass, [3]float64{lx, ridgeY - 0.02, 0}, [3]float64{lx, lanternY + 0.14, 0}, 0.010, 0.010, 8, true, true)
		// Tiered hexagonal cast-iron lantern roof cap.
		mplbnAddPrism(b.iron, lx, lanternY+0.08, lanternY+0.14, 0, 0.115, 6)
		mplbnAddPrism(b.brass, lx, lanternY+0.14, lanternY+0.175, 0, 0.045, 6)
		// Bottom base ring & brass finial drop.
		mplbnAddPrism(b.iron, lx, lanternY-0.11, lanternY-0.08, 0, 0.085, 6)
		mplbnAddSphere(b.brass, lx, lanternY-0.125, 0, 0.018, 0.022, 0.018, 6, 8)
		// 6 vertical iron corner ribs around lantern cage.
		for k := 0; k < 6; k++ {
			ang := float64(k) / 6.0 * 2.0 * math.Pi
			rx, rz := math.Cos(ang)*0.092, math.Sin(ang)*0.092
			mplbnAddCylinder(b.iron,
				[3]float64{lx + rx*0.82, lanternY - 0.08, rz * 0.82},
				[3]float64{lx + rx, lanternY + 0.08, rz},
				0.007, 0.007, 6, true, true)
		}
		// Outer glazed lantern glass prism & inner glowing mantle core (controlled by -lit).
		mplbnAddPrism(b.glass, lx, lanternY-0.08, lanternY+0.08, 0, 0.084, 6)
		mplbnAddSphere(b.light, lx, lanternY, 0, 0.046, 0.062, 0.046, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Modern Commuter Rail Stainless-Steel Bench, Backlit Timetable & Hood
// -----------------------------------------------------------------------------

func mplbnBuildModern(b *mplbnBuckets, rng *mplbnRNG, width, depth, height float64, slats int) {
	seatY := 0.45
	backTopY := 0.90
	halfD := depth * 0.5

	// 1. Sleek stainless-steel boomerang support legs & central torsion spine.
	frameXs := mplbnFrameXPositions(width)
	x0, x1 := frameXs[0], frameXs[len(frameXs)-1]

	// Central rectangular stainless steel torsion beam under the seats.
	mplbnAddBox(b.iron, 0, seatY-0.08, 0, (x1-x0)+0.16, 0.075, 0.14)
	// Floor-bolted dark anodized base plates and splayed stainless legs.
	for _, fx := range frameXs {
		// Flush floor anchor plate resting at y = 0.
		mplbnAddBox(b.brass, fx, 0.010, 0, 0.12, 0.020, depth*0.64)
		// Twin angled leg struts rising to the central torsion beam.
		for _, side := range []float64{-1, 1} {
			mplbnAddCylinder(b.iron,
				[3]float64{fx, 0.018, side * (depth * 0.25)},
				[3]float64{fx, seatY - 0.08, side * 0.05},
				0.026, 0.024, 12, true, true)
			// Cantilevered seat cradle arm extending outward.
			mplbnAddCylinder(b.iron,
				[3]float64{fx, seatY - 0.06, side * 0.05},
				[3]float64{fx, seatY - 0.02, side * (halfD - 0.06)},
				0.022, 0.016, 10, true, true)
			// Angled backrest stanchion.
			mplbnAddCylinder(b.iron,
				[3]float64{fx, seatY - 0.04, side * 0.06},
				[3]float64{fx, backTopY - 0.03, side * 0.03},
				0.018, 0.016, 10, true, true)
		}
	}

	// 2. Contoured perforated-metal commuter slats (`bench_canopy`) with warm wood end-cap accents (`bench_wood`).
	seatSpan := halfD - 0.11
	seatSlatW := math.Min(0.086, (seatSpan/float64(slats))*0.86)
	backSpan := (backTopY - seatY) - 0.08
	backSlatW := math.Min(0.080, (backSpan/float64(slats))*0.84)

	for _, side := range []float64{-1, 1} {
		for i := 0; i < slats; i++ {
			t := 0.5
			if slats > 1 {
				t = float64(i) / float64(slats-1)
			}
			sy, sz, slopeDeg := mplbnSeatPoint(depth, seatY, side, t)
			jitter := (rng.float64() - 0.5) * 0.001
			ang := slopeDeg * math.Pi / 180.0
			axisX := [3]float64{1, 0, 0}
			axisZ := [3]float64{0, math.Sin(ang), math.Cos(ang)}
			axisY := [3]float64{0, math.Cos(ang), -math.Sin(ang)}
			mplbnAddOrientedBox(b.canopy, [3]float64{0, sy + jitter, sz}, axisX, axisY, axisZ, width-0.06, 0.018, seatSlatW)
		}
		for i := 0; i < slats; i++ {
			t := 0.5
			if slats > 1 {
				t = float64(i) / float64(slats-1)
			}
			by, bz, tiltDeg := mplbnBackPoint(seatY, backTopY, side, t)
			ang := tiltDeg * math.Pi / 180.0
			axisX := [3]float64{1, 0, 0}
			axisY := [3]float64{0, math.Cos(ang), math.Sin(ang)}
			axisZ := [3]float64{0, -math.Sin(ang), math.Cos(ang)}
			mplbnAddOrientedBox(b.canopy, [3]float64{0, by, bz}, axisX, axisY, axisZ, width-0.06, backSlatW, 0.016)
		}

		// Architectural timber edge-trim strips along outer bench ends for modern transit warmth.
		for _, ex := range []float64{-width*0.5 + 0.018, width*0.5 - 0.018} {
			mplbnAddBox(b.wood, ex, seatY-0.005, side*(halfD*0.52), 0.032, 0.032, halfD-0.12)
		}
	}

	// 3. Sleek stainless-steel divider armrests spaced evenly along both sides.
	nDividers := int(math.Max(3, math.Round(width/0.65)+1))
	for i := 0; i < nDividers; i++ {
		t := float64(i) / float64(nDividers-1)
		ax := -(width*0.5 - 0.06) + t*(width-0.12)
		for _, side := range []float64{-1, 1} {
			// Continuous bent stainless-steel loop divider.
			armY := seatY + 0.17
			frontZ := side * (halfD - 0.10)
			backZ := side * 0.10
			mplbnAddCylinder(b.iron, [3]float64{ax, seatY - 0.01, frontZ}, [3]float64{ax, armY - 0.04, frontZ}, 0.013, 0.013, 8, true, true)
			mplbnAddTorusArc(b.iron,
				[3]float64{ax, armY - 0.04, frontZ - side*0.04},
				[3]float64{0, 0, side},
				[3]float64{0, 1, 0},
				0.04, 0.013, 0, 0.5*math.Pi, 8, 8, false)
			mplbnAddCylinder(b.iron, [3]float64{ax, armY, frontZ - side*0.04}, [3]float64{ax, armY, backZ}, 0.013, 0.013, 8, true, true)
			mplbnAddCylinder(b.iron, [3]float64{ax, armY, backZ}, [3]float64{ax, seatY + 0.04, backZ}, 0.013, 0.013, 8, true, true)
		}
	}

	// 4. Central vertical pylons, backlit timetable lightbox, and angled polycarbonate rain hood.
	pylonSpan := math.Min(width*0.56, 1.55)
	pylonXs := []float64{-pylonSpan * 0.5, pylonSpan * 0.5}
	hoodY := height - 0.12
	if hoodY < backTopY+0.85 {
		hoodY = backTopY + 0.85
	}

	for _, px := range pylonXs {
		// Rectangular dark anodized pylon column grounded at y = 0.
		mplbnAddBox(b.brass, px, hoodY*0.5, 0, 0.085, hoodY, 0.095)
		// Brushed stainless inlay strip on outer face.
		mplbnAddBox(b.iron, px, hoodY*0.5, 0, 0.092, hoodY-0.06, 0.036)
	}

	// Double-sided backlit timetable & route map display between the pylons.
	signW := pylonSpan - 0.12
	signH := math.Min(0.68, math.Max(0.36, (hoodY-backTopY)*0.52))
	signMidY := backTopY + 0.16 + signH*0.5
	if signMidY+signH*0.5 > hoodY-0.16 {
		signMidY = hoodY - 0.16 - signH*0.5
	}
	// Slim dark aluminum display housing.
	mplbnAddBox(b.sign, 0, signMidY, 0, signW+0.06, signH+0.06, 0.072)
	// Illuminated backlit timetable faces on both +Z and -Z sides (controlled by -lit).
	for _, side := range []float64{-1, 1} {
		faceZ := side * 0.039
		mplbnAddBox(b.light, 0, signMidY, faceZ, signW, signH, 0.008)
		// Timetable header bar & schedule divider strips overlaid on the illuminated panel.
		mplbnAddBox(b.brass, 0, signMidY+signH*0.36, faceZ+side*0.006, signW-0.04, 0.036, 0.006)
		for row := 0; row < 3; row++ {
			ry := signMidY + signH*0.14 - float64(row)*signH*0.22
			mplbnAddBox(b.brass, 0, ry, faceZ+side*0.005, signW-0.08, 0.010, 0.004)
		}
	}

	// Angled twin-wing (butterfly) polycarbonate rain hood.
	hoodW := width + 0.36
	hoodD := depth + 0.86
	halfHD := hoodD * 0.5
	wingRise := 0.14
	wingLen := math.Hypot(halfHD, wingRise)
	wingAng := math.Atan2(wingRise, halfHD)

	// Central spine header box and underside linear LED strip (controlled by -lit).
	mplbnAddBox(b.brass, 0, hoodY, 0, hoodW, 0.075, 0.12)
	mplbnAddBox(b.light, 0, hoodY-0.042, 0, hoodW-0.16, 0.014, 0.044)

	nArms := int(math.Max(3, math.Round(hoodW/0.85)+1))
	for _, side := range []float64{-1, 1} {
		axisX := [3]float64{1, 0, 0}
		// Wing rises gently outward from the central spine (butterfly commuter shelter silhouette).
		axisZ := [3]float64{0, math.Sin(wingAng), side * math.Cos(wingAng)}
		axisY := [3]float64{0, math.Cos(wingAng), -side * math.Sin(wingAng)}
		midY := hoodY + 0.03 + wingRise*0.5
		midZ := side * (halfHD * 0.5)

		// Translucent polycarbonate sheet.
		mplbnAddOrientedBox(b.glass, [3]float64{0, midY, midZ}, axisX, axisY, axisZ, hoodW-0.04, 0.014, wingLen-0.04)
		// Outer anodized edge trim rail.
		mplbnAddBox(b.brass, 0, hoodY+0.03+wingRise, side*halfHD, hoodW, 0.028, 0.030)

		// Tapered stainless cantilever arms & tension tie-rods.
		for i := 0; i < nArms; i++ {
			ax := -(hoodW*0.5 - 0.08) + (float64(i)/float64(nArms-1))*(hoodW-0.16)
			pIn := [3]float64{ax, hoodY, side * 0.05}
			pOut := [3]float64{ax, hoodY + 0.02 + wingRise, side * (halfHD - 0.02)}
			mplbnAddCylinder(b.iron, pIn, pOut, 0.022, 0.012, 8, true, true)
			// Tension rod anchoring underside of arm back to pylon/spine.
			mplbnAddCylinder(b.brass,
				[3]float64{ax, hoodY - 0.22, side * 0.04},
				[3]float64{ax, hoodY + 0.01 + wingRise*0.65, side * (halfHD * 0.65)},
				0.007, 0.007, 6, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

func mplbnAddQuad(sm *mplbnSubmesh, v0, v1, v2, v3 [3]float64, n [3]float64, uv0, uv1, uv2, uv3 [2]float32) {
	nx, ny, nz := mplbnNormalize3(n[0], n[1], n[2])
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	for _, v := range [4][3]float64{v0, v1, v2, v3} {
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
		sm.normals = append(sm.normals, nv)
	}
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: uv0[0], Y: uv0[1]},
		math3d.Vec2{X: uv1[0], Y: uv1[1]},
		math3d.Vec2{X: uv2[0], Y: uv2[1]},
		math3d.Vec2{X: uv3[0], Y: uv3[1]},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mplbnAddBox(sm *mplbnSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mplbnAddOrientedBox(sm, [3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, sx, sy, sz)
}

func mplbnAddOrientedBox(sm *mplbnSubmesh, center, axisX, axisY, axisZ [3]float64, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ax0, ax1, ax2 := mplbnNormalize3(axisX[0], axisX[1], axisX[2])
	ay0, ay1, ay2 := mplbnNormalize3(axisY[0], axisY[1], axisY[2])
	// Ensure right-handed orthonormal frame: axisZ = axisX x axisY.
	az0, az1, az2 := mplbnCross3(ax0, ax1, ax2, ay0, ay1, ay2)
	az0, az1, az2 = mplbnNormalize3(az0, az1, az2)
	// Preserve caller's intended Z orientation if flipped, by keeping right-handedness via Y.
	if az0*axisZ[0]+az1*axisZ[1]+az2*axisZ[2] < 0 {
		az0, az1, az2 = -az0, -az1, -az2
		ay0, ay1, ay2 = -ay0, -ay1, -ay2
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + ax0*lx + ay0*ly + az0*lz,
			center[1] + ax1*lx + ay1*ly + az1*lz,
			center[2] + ax2*lx + ay2*ly + az2*lz,
		}
	}

	// 8 corners.
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	u00 := [2]float32{0, 0}
	u10 := [2]float32{1, 0}
	u11 := [2]float32{1, 1}
	u01 := [2]float32{0, 1}

	// +Z face
	mplbnAddQuad(sm, p001, p101, p111, p011, [3]float64{az0, az1, az2}, u00, u10, u11, u01)
	// -Z face
	mplbnAddQuad(sm, p100, p000, p010, p110, [3]float64{-az0, -az1, -az2}, u00, u10, u11, u01)
	// +X face
	mplbnAddQuad(sm, p101, p100, p110, p111, [3]float64{ax0, ax1, ax2}, u00, u10, u11, u01)
	// -X face
	mplbnAddQuad(sm, p000, p001, p011, p010, [3]float64{-ax0, -ax1, -ax2}, u00, u10, u11, u01)
	// +Y face
	mplbnAddQuad(sm, p011, p111, p110, p010, [3]float64{ay0, ay1, ay2}, u00, u10, u11, u01)
	// -Y face
	mplbnAddQuad(sm, p000, p100, p101, p001, [3]float64{-ay0, -ay1, -ay2}, u00, u10, u11, u01)
}

func mplbnAddCylinder(sm *mplbnSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (ux,uy,uz), (vx,vy,vz) with u x v = a.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mplbnCross3(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mplbnNormalize3(ux, uy, uz)
	vx, vy, vz := mplbnCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mplbnNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mplbnNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p0[0] + rx*r0),
			Y: float32(p0[1] + ry*r0),
			Z: float32(p0[2] + rz*r0),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0})

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p1[0] + rx*r1),
			Y: float32(p1[1] + ry*r1),
			Z: float32(p1[2] + rz*r1),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		v00 := base + uint32(i*2)
		v10 := v00 + 1
		v01 := v00 + 2
		v11 := v00 + 3
		sm.indices = append(sm.indices, v00, v01, v11, v00, v11, v10)
	}

	if cap0 && r0 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		n0 := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])})
		sm.normals = append(sm.normals, n0)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p0[0] + rx*r0),
				Y: float32(p0[1] + ry*r0),
				Z: float32(p0[2] + rz*r0),
			})
			sm.normals = append(sm.normals, n0)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		n1 := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])})
		sm.normals = append(sm.normals, n1)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p1[0] + rx*r1),
				Y: float32(p1[1] + ry*r1),
				Z: float32(p1[2] + rz*r1),
			})
			sm.normals = append(sm.normals, n1)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func mplbnAddPrism(sm *mplbnSubmesh, cx, y0, y1, cz, radius float64, sides int) {
	mplbnAddCylinder(sm, [3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, radius, radius, sides, true, true)
}

func mplbnAddTorusArc(sm *mplbnSubmesh, center, uAxis, vAxis [3]float64, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int, capEnds bool) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	if endAng < startAng {
		startAng, endAng = endAng, startAng
	}
	ux, uy, uz := mplbnNormalize3(uAxis[0], uAxis[1], uAxis[2])
	vx, vy, vz := mplbnNormalize3(vAxis[0], vAxis[1], vAxis[2])
	wx, wy, wz := mplbnCross3(ux, uy, uz, vx, vy, vz)
	wx, wy, wz = mplbnNormalize3(wx, wy, wz)
	// Re-orthogonalize v = w x u.
	vx, vy, vz = mplbnCross3(wx, wy, wz, ux, uy, uz)
	vx, vy, vz = mplbnNormalize3(vx, vy, vz)

	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		a := startAng + u*(endAng-startAng)
		ca, sa := math.Cos(a), math.Sin(a)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		cx := center[0] + rx*majorR
		cy := center[1] + ry*majorR
		cz := center[2] + rz*majorR

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			b := v * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			nx, ny, nz := mplbnNormalize3(rx*cb+wx*sb, ry*cb+wy*sb, rz*cb+wz*sb)
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + nx*minorR),
				Y: float32(cy + ny*minorR),
				Z: float32(cz + nz*minorR),
			})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := base + uint32(i)*stride + uint32(j)
			v10 := v00 + stride
			v01 := v00 + 1
			v11 := v10 + 1
			sm.indices = append(sm.indices, v00, v10, v11, v00, v11, v01)
		}
	}

	if capEnds && (endAng-startAng) < 2.0*math.Pi-1e-3 {
		// Cap both ends with small spheres for seamless scroll tips.
		for _, a := range []float64{startAng, endAng} {
			ca, sa := math.Cos(a), math.Sin(a)
			ex := center[0] + (ux*ca+vx*sa)*majorR
			ey := center[1] + (uy*ca+vy*sa)*majorR
			ez := center[2] + (uz*ca+vz*sa)*majorR
			mplbnAddSphere(sm, ex, ey, ez, minorR, minorR, minorR, 5, 6)
		}
	}
}

func mplbnAddSphere(sm *mplbnSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	base := uint32(len(sm.positions))
	stride := uint32(lonSegs + 1)

	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := sp * ct
			py := cp
			pz := sp * st
			nx, ny, nz := mplbnNormalize3(px/rx, py/ry, pz/rz)
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + rx*px),
				Y: float32(cy + ry*py),
				Z: float32(cz + rz*pz),
			})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			v00 := base + uint32(i)*stride + uint32(j)
			v10 := v00 + stride
			v01 := v00 + 1
			v11 := v10 + 1
			if i > 0 {
				sm.indices = append(sm.indices, v00, v01, v10)
			}
			if i < latSegs-1 {
				sm.indices = append(sm.indices, v01, v11, v10)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, Math, Color, and Atomic IO Helpers
// -----------------------------------------------------------------------------

type mplbnRNG struct {
	state uint64
}

func mplbnNewRNG(seed int64) *mplbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mplbnRNG{state: s}
}

func (r *mplbnRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mplbnRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mplbnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mplbnCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mplbnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mplbnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mplbnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mplbnHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mplbnSRGBToLinear(float64(r) / 255.0),
		mplbnSRGBToLinear(float64(g) / 255.0),
		mplbnSRGBToLinear(float64(b) / 255.0),
	}
}

func mplbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-platformbench-*.tmp")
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
