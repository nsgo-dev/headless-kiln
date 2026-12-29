package meshpl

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mplntStyleZeiss   = "zeiss"
	mplntStyleCompact = "compact"
	mplntStyleScifi   = "scifi"

	mplntDefaultStyle  = mplntStyleZeiss
	mplntDefaultWidth  = 2.40
	mplntDefaultDepth  = 2.40
	mplntDefaultHeight = 3.20
	mplntDefaultTilt   = 35.0
	mplntDefaultLit    = true
	mplntDefaultSeed   = int64(1)

	mplntMinDim  = 0.40
	mplntMaxDim  = 20.0
	mplntMinTilt = 0.0
	mplntMaxTilt = 90.0
)

var MeshplanetariumCommand = &clikit.Command{
	Name:    "meshplanetarium",
	Summary: "Generate procedural Zeiss twin-sphere planetarium projector, single-ball optical starball, and sci-fi holodome star-projector GLBs",
	Define:  mplntDefine,
}

type mplntOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	tilt   float64
	lit    bool
	seed   int64
}

type mplntResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mplntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tilt    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplntDefaultStyle, "planetarium projector `style`: zeiss, compact, or scifi; kiln gen kit planetarium makes the dome's seating and exhibits")
	fs.Float64Var(&width, "width", mplntDefaultWidth, "overall footprint `width` in meters (0.40..20)")
	fs.Float64Var(&depth, "depth", mplntDefaultDepth, "overall footprint `depth` in meters (0.40..20)")
	fs.Float64Var(&height, "height", mplntDefaultHeight, "overall projector `height` in meters (0.40..20)")
	fs.Float64Var(&tilt, "tilt", mplntDefaultTilt, "latitude gimbal `tilt` angle in degrees (0..90)")
	fs.BoolVar(&lit, "lit", mplntDefaultLit, "enable glowing optical star-projector apertures and console displays")
	fs.Int64Var(&seed, "seed", mplntDefaultSeed, "deterministic PRNG `seed` for mechanical variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh planetarium takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh planetarium needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mplntStyleZeiss, mplntStyleCompact, mplntStyleScifi:
		default:
			return clikit.Usagef("-style must be zeiss, compact, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mplntMinDim || width > mplntMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mplntMinDim, mplntMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mplntMinDim || depth > mplntMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mplntMinDim, mplntMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mplntMinDim || height > mplntMaxDim {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mplntMinDim, mplntMaxDim, height)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mplntMinTilt || tilt > mplntMaxTilt {
			return clikit.Usagef("-tilt must be finite and in [%.0f, %.0f], got %v", mplntMinTilt, mplntMaxTilt, tilt)
		}

		opts := mplntOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			tilt:   tilt,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mplntWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplntResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshplanetarium"},
			Output:    rep.Output,
			Style:     rep.Style,
			Width:     rep.Width,
			Depth:     rep.Depth,
			Height:    rep.Height,
			Tilt:      rep.Tilt,
			Lit:       rep.Lit,
			Seed:      rep.Seed,
			Materials: rep.Materials,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, tilt=%.1f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Tilt, doc.Lit,
				doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplntWriteGLB(outPath string, opts mplntOptions) (mplntResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplntResult{}, errors.New("gen mesh planetarium: output path is required")
	}

	built, rep, err := mplntBuildScene(opts)
	if err != nil {
		return mplntResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplntResult{}, fmt.Errorf("gen mesh planetarium: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplntResult{}, fmt.Errorf("gen mesh planetarium: mkdir: %w", err)
	}
	if err := mplntWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplntResult{}, fmt.Errorf("gen mesh planetarium: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mplntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshplanetarium-*.tmp")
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

// ---------------------------------------------------------------------------
// Material set and style palettes
// ---------------------------------------------------------------------------

type mplntMaterialSet struct {
	housing *mplntSubmesh // cast-aluminum projector spheres, gantry castings, central drum
	chrome  *mplntSubmesh // machined chrome/steel gimbal fork, truss struts, meridian rings
	brass   *mplntSubmesh // anodized brass graduated latitude/azimuth dials, vernier arcs, handwheels
	barrel  *mplntSubmesh // dark anodized condenser lens barrels, baffles, foot pads
	optics  *mplntSubmesh // glowing optical star-projector apertures, crystal core, console displays
	podium  *mplntSubmesh // brushed steel / painted metal baseplate and operator lectern
}

func mplntNewMaterialSet() *mplntMaterialSet {
	return &mplntMaterialSet{
		housing: &mplntSubmesh{},
		chrome:  &mplntSubmesh{},
		brass:   &mplntSubmesh{},
		barrel:  &mplntSubmesh{},
		optics:  &mplntSubmesh{},
		podium:  &mplntSubmesh{},
	}
}

func (ms *mplntMaterialSet) all() []*mplntSubmesh {
	return []*mplntSubmesh{ms.housing, ms.chrome, ms.brass, ms.barrel, ms.optics, ms.podium}
}

type mplntPalette struct {
	housingColor [3]float32
	housingRough float32
	housingMetal float32
	chromeColor  [3]float32
	brassColor   [3]float32
	barrelColor  [3]float32
	opticsLit    [3]float32
	opticsGlow   [3]float32
	opticsDark   [3]float32
	podiumColor  [3]float32
	podiumRough  float32
	podiumMetal  float32
}

func mplntStylePalette(style string) mplntPalette {
	switch style {
	case mplntStyleCompact:
		return mplntPalette{
			housingColor: [3]float32{0.18, 0.21, 0.25}, // matte graphite cast-aluminum starball
			housingRough: 0.46,
			housingMetal: 0.58,
			chromeColor:  [3]float32{0.80, 0.83, 0.87},
			brassColor:   [3]float32{0.78, 0.62, 0.28},
			barrelColor:  [3]float32{0.09, 0.10, 0.12},
			opticsLit:    [3]float32{0.82, 0.94, 1.00},
			opticsGlow:   [3]float32{1.15, 1.40, 1.75},
			opticsDark:   [3]float32{0.08, 0.11, 0.16},
			podiumColor:  [3]float32{0.34, 0.37, 0.41},
			podiumRough:  0.40,
			podiumMetal:  0.65,
		}
	case mplntStyleScifi:
		return mplntPalette{
			housingColor: [3]float32{0.24, 0.28, 0.34}, // astrometrics titanium-slate chassis
			housingRough: 0.36,
			housingMetal: 0.72,
			chromeColor:  [3]float32{0.76, 0.82, 0.88},
			brassColor:   [3]float32{0.84, 0.58, 0.26}, // copper-brass field coils
			barrelColor:  [3]float32{0.08, 0.10, 0.14},
			opticsLit:    [3]float32{0.16, 0.92, 1.00},
			opticsGlow:   [3]float32{0.22, 1.55, 1.95},
			opticsDark:   [3]float32{0.05, 0.14, 0.19},
			podiumColor:  [3]float32{0.20, 0.23, 0.28},
			podiumRough:  0.34,
			podiumMetal:  0.70,
		}
	default: // zeiss
		return mplntPalette{
			housingColor: [3]float32{0.15, 0.17, 0.19}, // classic Zeiss charcoal/gunmetal cast aluminum
			housingRough: 0.54,
			housingMetal: 0.52,
			chromeColor:  [3]float32{0.82, 0.84, 0.86},
			brassColor:   [3]float32{0.80, 0.63, 0.25}, // anodized brass vernier dials
			barrelColor:  [3]float32{0.08, 0.085, 0.095},
			opticsLit:    [3]float32{1.00, 0.96, 0.86}, // warm star-white condenser glow
			opticsGlow:   [3]float32{1.55, 1.42, 1.12},
			opticsDark:   [3]float32{0.09, 0.10, 0.12},
			podiumColor:  [3]float32{0.30, 0.33, 0.36}, // brushed steel museum podium
			podiumRough:  0.42,
			podiumMetal:  0.68,
		}
	}
}

func mplntBuildScene(opts mplntOptions) (*scenemodel.Built, mplntResult, error) {
	ms := mplntNewMaterialSet()
	rng := rand.New(rand.NewSource(opts.seed*7919 + 211))

	switch opts.style {
	case mplntStyleZeiss:
		mplntBuildZeiss(ms, opts, rng)
	case mplntStyleCompact:
		mplntBuildCompact(ms, opts, rng)
	case mplntStyleScifi:
		mplntBuildScifi(ms, opts, rng)
	default:
		return nil, mplntResult{}, fmt.Errorf("gen mesh planetarium: unsupported style %q", opts.style)
	}

	// Ground the entire projector assembly cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mplntStylePalette(opts.style)
	opticsColor := pal.opticsDark
	opticsEmissive := math3d.Vec3{}
	if opts.lit {
		opticsColor = pal.opticsLit
		opticsEmissive = math3d.Vec3{X: pal.opticsGlow[0], Y: pal.opticsGlow[1], Z: pal.opticsGlow[2]}
	}

	type mplntMatEntry struct {
		sub *mplntSubmesh
		mat scenemodel.Material
	}
	entries := []mplntMatEntry{
		{
			sub: ms.housing,
			mat: scenemodel.Material{
				Name:      "planetarium_housing",
				BaseColor: math3d.Vec4{X: pal.housingColor[0], Y: pal.housingColor[1], Z: pal.housingColor[2], W: 1},
				Roughness: pal.housingRough,
				Metallic:  pal.housingMetal,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "planetarium_chrome",
				BaseColor: math3d.Vec4{X: pal.chromeColor[0], Y: pal.chromeColor[1], Z: pal.chromeColor[2], W: 1},
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "planetarium_brass",
				BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.barrel,
			mat: scenemodel.Material{
				Name:      "planetarium_lens_barrel",
				BaseColor: math3d.Vec4{X: pal.barrelColor[0], Y: pal.barrelColor[1], Z: pal.barrelColor[2], W: 1},
				Roughness: 0.38,
				Metallic:  0.64,
			},
		},
		{
			sub: ms.optics,
			mat: scenemodel.Material{
				Name:      "planetarium_optics",
				BaseColor: math3d.Vec4{X: opticsColor[0], Y: opticsColor[1], Z: opticsColor[2], W: 1},
				Roughness: 0.14,
				Metallic:  0.10,
				Emissive:  opticsEmissive,
			},
		},
		{
			sub: ms.podium,
			mat: scenemodel.Material{
				Name:      "planetarium_podium",
				BaseColor: math3d.Vec4{X: pal.podiumColor[0], Y: pal.podiumColor[1], Z: pal.podiumColor[2], W: 1},
				Roughness: pal.podiumRough,
				Metallic:  pal.podiumMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("planetarium")
	if err := root.AddChild(node); err != nil {
		return nil, mplntResult{}, fmt.Errorf("gen mesh planetarium: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"planetarium": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "planetarium",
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

	rep := mplntResult{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Tilt:      opts.tilt,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Shared transform helpers
// ---------------------------------------------------------------------------

func mplntScaleFn(sx, sy, sz float64) func(mplntVec3) mplntVec3 {
	return func(p mplntVec3) mplntVec3 {
		return mplntVec3{p.x * sx, p.y * sy, p.z * sz}
	}
}

func mplntTiltScaleFn(pivot mplntVec3, tiltRad, sx, sy, sz float64) func(mplntVec3) mplntVec3 {
	ct, st := math.Cos(tiltRad), math.Sin(tiltRad)
	return func(local mplntVec3) mplntVec3 {
		// Tilt around X-axis in local space around pivot, then apply non-uniform axis scaling.
		ry := local.y*ct - local.z*st
		rz := local.y*st + local.z*ct
		return mplntVec3{
			(pivot.x + local.x) * sx,
			(pivot.y + ry) * sy,
			(pivot.z + rz) * sz,
		}
	}
}

// mplntAddLensBarrel adds a protruding multi-step optical condenser lens barrel
// directed along unit dir starting from origin.
func mplntAddLensBarrel(ms *mplntMaterialSet, origin, dir mplntVec3, rBase, length float64, xform func(mplntVec3) mplntVec3) {
	d := dir.norm()
	p0 := origin
	p1 := origin.add(d.mul(length * 0.45))
	p2 := origin.add(d.mul(length * 0.85))
	p3 := origin.add(d.mul(length))
	p4 := origin.add(d.mul(length * 1.04))

	// Stepped anodized condenser barrel.
	mplntAddCylinderX(ms.barrel, p0, p1, rBase, rBase*0.92, 12, xform)
	mplntAddCylinderX(ms.barrel, p1, p2, rBase*0.86, rBase*0.82, 12, xform)
	// Brass retainer bezel ring.
	mplntAddCylinderX(ms.brass, p2, p3, rBase*0.85, rBase*0.78, 12, xform)
	// Recessed optical star-projector aperture lens.
	mplntAddCylinderX(ms.optics, p2.add(d.mul(length*0.04)), p4, rBase*0.64, rBase*0.58, 12, xform)
}

// ---------------------------------------------------------------------------
// Style 1: Zeiss Twin-Sphere "Dumbbell" Planetarium Projector
// ---------------------------------------------------------------------------

func mplntBuildZeiss(ms *mplntMaterialSet, opts mplntOptions, rng *rand.Rand) {
	sx := opts.width / mplntDefaultWidth
	sy := opts.height / mplntDefaultHeight
	sz := opts.depth / mplntDefaultDepth
	baseXf := mplntScaleFn(sx, sy, sz)

	tiltRad := opts.tilt * math.Pi / 180.0
	lensPhase := rng.Float64() * math.Pi * 0.5
	dialPhase := rng.Float64() * math.Pi * 2.0

	// 1. Heavy museum floor plinth and 4 splayed cast-metal leveling legs.
	mplntAddCylinderX(ms.podium, mplntVec3{0, 0.0, 0}, mplntVec3{0, 0.07, 0}, 1.05, 1.02, 32, baseXf)
	mplntAddCylinderX(ms.housing, mplntVec3{0, 0.07, 0}, mplntVec3{0, 0.13, 0}, 0.94, 0.90, 32, baseXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0.075, 0}, 0.99, 0.018, 32, 10, baseXf)

	// 4 splayed leveling feet + gantry corner anchor posts.
	footAngles := [4]float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	var baseCorners [4]mplntVec3
	var midCorners [4]mplntVec3
	var topCorners [4]mplntVec3
	for i, ang := range footAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		footPos := mplntVec3{ca * 0.98, 0.0, sa * 0.98}
		mplntAddCylinderX(ms.barrel, footPos, footPos.add(mplntVec3{0, 0.04, 0}), 0.10, 0.09, 14, baseXf)
		mplntAddCylinderX(ms.brass, footPos.add(mplntVec3{0, 0.04, 0}), footPos.add(mplntVec3{0, 0.11, 0}), 0.035, 0.035, 12, baseXf)
		mplntAddCylinderX(ms.chrome, footPos.add(mplntVec3{0, 0.11, 0}), footPos.add(mplntVec3{0, 0.16, 0}), 0.06, 0.05, 12, baseXf)

		baseCorners[i] = mplntVec3{ca * 0.80, 0.13, sa * 0.80}
		midCorners[i] = mplntVec3{ca * 0.66, 0.85, sa * 0.56}
		topCorners[i] = mplntVec3{ca * 0.56, 1.56, sa * 0.28}
	}

	// 2. Openwork angled lattice truss gantry frame.
	for i := 0; i < 4; i++ {
		next := (i + 1) % 4
		// Main inclined truss chords.
		mplntAddCylinderX(ms.housing, baseCorners[i], midCorners[i], 0.048, 0.042, 12, baseXf)
		mplntAddCylinderX(ms.housing, midCorners[i], topCorners[i], 0.042, 0.038, 12, baseXf)
		// Joint collars.
		mplntAddSphereX(ms.chrome, midCorners[i], 0.056, 10, 8, baseXf)
		mplntAddSphereX(ms.chrome, topCorners[i], 0.058, 10, 8, baseXf)
		// Horizontal ring ties.
		mplntAddCylinderX(ms.chrome, baseCorners[i], baseCorners[next], 0.026, 0.026, 10, baseXf)
		mplntAddCylinderX(ms.chrome, midCorners[i], midCorners[next], 0.024, 0.024, 10, baseXf)
		// Cross-bracing struts on front/back and sides.
		mplntAddCylinderX(ms.chrome, baseCorners[i], midCorners[next], 0.018, 0.018, 8, baseXf)
		mplntAddCylinderX(ms.chrome, midCorners[i], topCorners[next], 0.016, 0.016, 8, baseXf)
	}

	// Heavy horizontal trunnion yoke bridge spanning the top of the gantry.
	pivotY := 1.72
	leftBridge := mplntVec3{-0.58, 1.56, 0}
	rightBridge := mplntVec3{0.58, 1.56, 0}
	mplntAddBoxAlongX(ms.housing, topCorners[0], topCorners[3], 0.12, 0.10, baseXf)
	mplntAddBoxAlongX(ms.housing, topCorners[1], topCorners[2], 0.12, 0.10, baseXf)
	mplntAddBoxX(ms.housing, mplntVec3{0, 1.48, 0}, 1.24, 0.12, 0.24, baseXf)

	// Central azimuth pedestal column with graduated brass azimuth dial.
	mplntAddCylinderX(ms.housing, mplntVec3{0, 0.13, 0}, mplntVec3{0, 1.44, 0}, 0.22, 0.17, 24, baseXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 0.42, 0}, 0.25, 0.028, 28, 10, baseXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0.92, 0}, 0.20, 0.022, 24, 10, baseXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 1.38, 0}, 0.21, 0.024, 28, 10, baseXf)

	// Worm-gear azimuth drive box & brass handwheel.
	driveAng := dialPhase
	dx, dz := math.Cos(driveAng)*0.24, math.Sin(driveAng)*0.24
	mplntAddBoxX(ms.housing, mplntVec3{dx, 0.42, dz}, 0.16, 0.14, 0.16, baseXf)
	mplntAddCylinderX(ms.chrome, mplntVec3{dx, 0.42, dz}, mplntVec3{dx * 1.55, 0.42, dz * 1.55}, 0.022, 0.022, 10, baseXf)
	mplntAddCylinderX(ms.brass, mplntVec3{dx * 1.50, 0.42, dz * 1.50}, mplntVec3{dx * 1.62, 0.42, dz * 1.62}, 0.075, 0.075, 16, baseXf)

	// Trunnion fork uprights and main horizontal latitude pivot axle.
	for _, side := range []float64{-1.0, 1.0} {
		xPos := side * 0.56
		mplntAddBoxX(ms.chrome, mplntVec3{xPos, 1.64, 0}, 0.11, 0.26, 0.22, baseXf)
		mplntAddCylinderX(ms.housing, mplntVec3{xPos - side*0.08, pivotY, 0}, mplntVec3{xPos + side*0.09, pivotY, 0}, 0.11, 0.11, 20, baseXf)
		// Graduated brass latitude vernier arc on outside of each trunnion.
		arcXf := func(p mplntVec3) mplntVec3 {
			// Map XY circle into YZ plane at x = xPos + side*0.10.
			return baseXf(mplntVec3{xPos + side*0.10, pivotY + p.y, p.x})
		}
		mplntAddRingArcX(ms.brass, 0.34, 0.022, -math.Pi*0.75, math.Pi*0.25, 22, 10, arcXf)
		mplntAddCylinderX(ms.brass, mplntVec3{xPos + side*0.08, pivotY, 0}, mplntVec3{xPos + side*0.13, pivotY, 0}, 0.06, 0.06, 16, baseXf)
	}
	mplntAddCylinderX(ms.chrome, leftBridge.add(mplntVec3{0, 0.16, 0}), rightBridge.add(mplntVec3{0, 0.16, 0}), 0.055, 0.055, 18, baseXf)

	// 3. Tilted Twin-Sphere Dumbbell Star-Projector Assembly.
	pivot := mplntVec3{0, pivotY, 0}
	tiltXf := mplntTiltScaleFn(pivot, tiltRad, sx, sy, sz)

	// Central equatorial gear/motor drum.
	mplntAddCylinderX(ms.housing, mplntVec3{0, -0.22, 0}, mplntVec3{0, 0.22, 0}, 0.24, 0.24, 24, tiltXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, -0.20, 0}, 0.25, 0.022, 24, 10, tiltXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 0.20, 0}, 0.25, 0.022, 24, 10, tiltXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0.0, 0}, 0.26, 0.024, 24, 10, tiltXf)

	// Northern (+Y) and Southern (-Y) planet projector cages and starball spheres.
	for _, hemi := range []float64{-1.0, 1.0} {
		cageStart := hemi * 0.22
		cageEnd := hemi * 0.78
		sphereCenter := mplntVec3{0, hemi * 1.12, 0}
		sphereRadius := 0.36

		// Planet projector cage end rings + 6 chrome cage rods.
		mplntAddCylinderX(ms.housing, mplntVec3{0, cageStart, 0}, mplntVec3{0, cageStart + hemi*0.05, 0}, 0.22, 0.21, 20, tiltXf)
		mplntAddCylinderX(ms.housing, mplntVec3{0, cageEnd - hemi*0.05, 0}, mplntVec3{0, cageEnd, 0}, 0.21, 0.22, 20, tiltXf)
		for k := 0; k < 6; k++ {
			a := float64(k)*math.Pi/3.0 + lensPhase*0.25
			rx, rz := math.Cos(a)*0.185, math.Sin(a)*0.185
			mplntAddCylinderX(ms.chrome, mplntVec3{rx, cageStart, rz}, mplntVec3{rx, cageEnd, rz}, 0.014, 0.014, 8, tiltXf)
		}
		// Internal stacked planetary projector optics (Sun, Moon, Mercury, Venus, Mars, Jupiter, Saturn).
		for pIdx := 0; pIdx < 3; pIdx++ {
			t := 0.25 + float64(pIdx)*0.25
			py := cageStart + (cageEnd-cageStart)*t
			mplntAddCylinderX(ms.barrel, mplntVec3{0, py - 0.045, 0}, mplntVec3{0, py + 0.045, 0}, 0.11, 0.11, 16, tiltXf)
			pa := float64(pIdx)*2.1 + lensPhase
			pDir := mplntVec3{math.Cos(pa), 0, math.Sin(pa)}
			mplntAddLensBarrel(ms, mplntVec3{0, py, 0}.add(pDir.mul(0.09)), pDir, 0.036, 0.11, tiltXf)
		}

		// Neck collar joining cage to starball sphere.
		mplntAddCylinderX(ms.chrome, mplntVec3{0, cageEnd, 0}, mplntVec3{0, hemi * 0.86, 0}, 0.15, 0.18, 18, tiltXf)
		mplntAddTorusX(ms.brass, mplntVec3{0, hemi * 0.83, 0}, 0.175, 0.018, 20, 8, tiltXf)

		// Main star-field sphere.
		mplntAddSphereX(ms.housing, sphereCenter, sphereRadius, 22, 16, tiltXf)
		// Equatorial brass seam band on each starball.
		mplntAddTorusX(ms.brass, sphereCenter, sphereRadius*1.01, 0.014, 24, 8, tiltXf)

		// 16 protruding multi-lens starfield condenser barrels in 2 latitude rings + polar lens.
		latBands := []struct {
			elev  float64
			count int
			rad   float64
			len   float64
		}{
			{elev: 0.22 * hemi, count: 8, rad: 0.056, len: 0.11},
			{elev: 0.82 * hemi, count: 6, rad: 0.052, len: 0.105},
		}
		for bIdx, band := range latBands {
			ce, se := math.Cos(band.elev), math.Sin(band.elev)
			for j := 0; j < band.count; j++ {
				az := float64(j)*(2.0*math.Pi/float64(band.count)) + lensPhase + float64(bIdx)*0.35
				dir := mplntVec3{ce * math.Cos(az), se, ce * math.Sin(az)}
				origin := sphereCenter.add(dir.mul(sphereRadius * 0.90))
				mplntAddLensBarrel(ms, origin, dir, band.rad, band.len, tiltXf)
			}
		}
		// Polar star-field projector barrel at the outer tip of each sphere.
		polarDir := mplntVec3{0, hemi, 0}
		mplntAddLensBarrel(ms, sphereCenter.add(polarDir.mul(sphereRadius*0.92)), polarDir, 0.068, 0.13, tiltXf)
	}

	// 4. Brushed steel museum operator podium beside the gantry.
	podPos := mplntVec3{0.0, 0.0, 1.02}
	mplntAddBoxX(ms.podium, podPos.add(mplntVec3{0, 0.04, 0}), 0.64, 0.08, 0.44, baseXf)
	mplntAddBoxX(ms.podium, podPos.add(mplntVec3{0, 0.48, 0}), 0.54, 0.82, 0.34, baseXf)
	// Angled operator desk console top.
	deskXf := func(local mplntVec3) mplntVec3 {
		// Tilt desk face 22 degrees toward +Z operator.
		ca, sa := math.Cos(0.38), math.Sin(0.38)
		ry := local.y*ca - local.z*sa
		rz := local.y*sa + local.z*ca
		return baseXf(mplntVec3{podPos.x + local.x, 0.94 + ry, podPos.z + rz})
	}
	mplntAddBoxX(ms.housing, mplntVec3{0, 0, 0}, 0.62, 0.08, 0.42, deskXf)
	// Glowing star-chart screen + indicator lamps.
	mplntAddBoxX(ms.optics, mplntVec3{-0.10, 0.045, -0.02}, 0.28, 0.014, 0.22, deskXf)
	for k := 0; k < 4; k++ {
		kx := 0.12 + float64(k%2)*0.11
		kz := -0.07 + float64(k/2)*0.11
		mplntAddCylinderX(ms.brass, mplntVec3{kx, 0.04, kz}, mplntVec3{kx, 0.075, kz}, 0.022, 0.018, 12, deskXf)
	}
	for k := 0; k < 3; k++ {
		mplntAddSphereX(ms.optics, mplntVec3{-0.20 + float64(k)*0.08, 0.05, 0.14}, 0.014, 8, 6, deskXf)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Modern Single-Sphere Optical Dome Starball Projector
// ---------------------------------------------------------------------------

func mplntBuildCompact(ms *mplntMaterialSet, opts mplntOptions, rng *rand.Rand) {
	sx := opts.width / mplntDefaultWidth
	sy := opts.height / mplntDefaultHeight
	sz := opts.depth / mplntDefaultDepth
	baseXf := mplntScaleFn(sx, sy, sz)

	tiltRad := opts.tilt * math.Pi / 180.0
	lensPhase := rng.Float64() * math.Pi * 0.5

	// 1. Stepped circular base and 3 heavy leveling feet.
	mplntAddCylinderX(ms.podium, mplntVec3{0, 0.0, 0}, mplntVec3{0, 0.09, 0}, 0.88, 0.82, 32, baseXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0.09, 0}, 0.82, 0.022, 32, 10, baseXf)
	mplntAddCylinderX(ms.housing, mplntVec3{0, 0.09, 0}, mplntVec3{0, 0.22, 0}, 0.66, 0.54, 28, baseXf)
	for k := 0; k < 3; k++ {
		ang := float64(k)*(2.0*math.Pi/3.0) + math.Pi/6.0
		fx, fz := math.Cos(ang)*0.84, math.Sin(ang)*0.84
		mplntAddCylinderX(ms.barrel, mplntVec3{fx, 0, fz}, mplntVec3{fx, 0.05, fz}, 0.09, 0.08, 12, baseXf)
		mplntAddCylinderX(ms.brass, mplntVec3{fx, 0.05, fz}, mplntVec3{fx, 0.11, fz}, 0.04, 0.04, 12, baseXf)
	}

	// 2. Sleek tapered cylindrical pedestal with radial cooling fins & azimuth dial.
	mplntAddCylinderX(ms.housing, mplntVec3{0, 0.22, 0}, mplntVec3{0, 1.38, 0}, 0.36, 0.28, 28, baseXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 0.82, 0}, 0.34, 0.026, 28, 10, baseXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 1.36, 0}, 0.30, 0.022, 28, 10, baseXf)

	// 12 vertical radial cooling fins around the pedestal column.
	for k := 0; k < 12; k++ {
		ang := float64(k) * (2.0 * math.Pi / 12.0)
		finXf := func(local mplntVec3) mplntVec3 {
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := local.x*ca - local.z*sa
			rz := local.x*sa + local.z*ca
			return baseXf(mplntVec3{rx, local.y, rz})
		}
		mplntAddBoxX(ms.chrome, mplntVec3{0.34, 0.78, 0}, 0.08, 0.96, 0.018, finXf)
	}

	// 3. Curved dual-arm gimbal cradle yoke.
	pivotY := 2.08
	mplntAddCylinderX(ms.chrome, mplntVec3{0, 1.38, 0}, mplntVec3{0, 1.50, 0}, 0.32, 0.32, 24, baseXf)
	yokeXf := func(p mplntVec3) mplntVec3 {
		return baseXf(mplntVec3{p.x, pivotY + p.y, p.z})
	}
	mplntAddRingArcX(ms.chrome, 0.66, 0.048, math.Pi, 2.0*math.Pi, 28, 12, yokeXf)
	// Gimbal trunnion hubs and brass latitude dials on +/-X ends of the cradle.
	for _, side := range []float64{-1.0, 1.0} {
		xHub := side * 0.66
		mplntAddCylinderX(ms.housing, mplntVec3{xHub - side*0.07, pivotY, 0}, mplntVec3{xHub + side*0.08, pivotY, 0}, 0.10, 0.10, 18, baseXf)
		mplntAddCylinderX(ms.brass, mplntVec3{xHub + side*0.08, pivotY, 0}, mplntVec3{xHub + side*0.13, pivotY, 0}, 0.085, 0.075, 18, baseXf)
	}

	// 4. Tilted Single-Sphere Optical Starball Assembly.
	pivot := mplntVec3{0, pivotY, 0}
	tiltXf := mplntTiltScaleFn(pivot, tiltRad, sx, sy, sz)

	ballRadius := 0.56
	mplntAddSphereX(ms.housing, mplntVec3{0, 0, 0}, ballRadius, 26, 18, tiltXf)
	// Equatorial chrome seam & meridian brass calibration band.
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0, 0}, ballRadius*1.01, 0.020, 32, 10, tiltXf)
	meridXf := func(p mplntVec3) mplntVec3 {
		return tiltXf(mplntVec3{p.z, p.x, p.y})
	}
	mplntAddTorusX(ms.brass, mplntVec3{0, 0, 0}, ballRadius*1.015, 0.015, 32, 8, meridXf)

	// 25 faceted multi-lens starfield condenser barrels across upper & equatorial hemisphere.
	rings := []struct {
		elev  float64
		count int
		rad   float64
		len   float64
	}{
		{elev: -0.25, count: 8, rad: 0.060, len: 0.11},
		{elev: 0.30, count: 10, rad: 0.066, len: 0.13},
		{elev: 0.85, count: 6, rad: 0.062, len: 0.12},
	}
	for rIdx, rg := range rings {
		ce, se := math.Cos(rg.elev), math.Sin(rg.elev)
		for j := 0; j < rg.count; j++ {
			az := float64(j)*(2.0*math.Pi/float64(rg.count)) + lensPhase + float64(rIdx)*0.31
			dir := mplntVec3{ce * math.Cos(az), se, ce * math.Sin(az)}
			origin := dir.mul(ballRadius * 0.90)
			mplntAddLensBarrel(ms, origin, dir, rg.rad, rg.len, tiltXf)
		}
	}
	// Crown zenith wide-field condenser lens cluster.
	mplntAddLensBarrel(ms, mplntVec3{0, ballRadius * 0.90, 0}, mplntVec3{0, 1, 0}, 0.095, 0.16, tiltXf)

	// Twin side auxiliary planet/milky-way mini-projector pods on articulated brackets.
	for _, side := range []float64{-1.0, 1.0} {
		podCenter := mplntVec3{side * 0.62, 0.14, 0.18}
		mplntAddCylinderX(ms.chrome, mplntVec3{side * 0.52, 0.0, 0.0}, podCenter, 0.024, 0.022, 10, tiltXf)
		mplntAddCylinderX(ms.housing, podCenter.add(mplntVec3{0, -0.09, -0.06}), podCenter.add(mplntVec3{0, 0.09, 0.06}), 0.095, 0.085, 16, tiltXf)
		mplntAddLensBarrel(ms, podCenter.add(mplntVec3{0, 0.07, 0.05}), mplntVec3{0, 0.82, 0.57}, 0.052, 0.095, tiltXf)
	}

	// Lower counterweight and cooling vent shroud on bottom of starball.
	mplntAddCylinderX(ms.housing, mplntVec3{0, -ballRadius * 0.88, 0}, mplntVec3{0, -ballRadius * 1.16, 0}, 0.24, 0.18, 20, tiltXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, -ballRadius * 1.05, 0}, 0.21, 0.018, 20, 8, tiltXf)

	// 5. Sleek side operator touchscreen lectern.
	lecPos := mplntVec3{0.0, 0.0, 0.98}
	mplntAddCylinderX(ms.podium, lecPos, lecPos.add(mplntVec3{0, 0.05, 0}), 0.28, 0.25, 20, baseXf)
	mplntAddCylinderX(ms.chrome, lecPos.add(mplntVec3{0, 0.05, 0}), lecPos.add(mplntVec3{0, 0.94, -0.04}), 0.055, 0.045, 16, baseXf)
	screenXf := func(local mplntVec3) mplntVec3 {
		ca, sa := math.Cos(0.55), math.Sin(0.55)
		ry := local.y*ca - local.z*sa
		rz := local.y*sa + local.z*ca
		return baseXf(mplntVec3{lecPos.x + local.x, 0.98 + ry, lecPos.z - 0.04 + rz})
	}
	mplntAddBoxX(ms.podium, mplntVec3{0, 0, 0}, 0.54, 0.045, 0.36, screenXf)
	mplntAddBoxX(ms.optics, mplntVec3{-0.05, 0.028, 0}, 0.36, 0.010, 0.26, screenXf)
	mplntAddCylinderX(ms.brass, mplntVec3{0.19, 0.022, 0.04}, mplntVec3{0.19, 0.052, 0.04}, 0.036, 0.034, 16, screenXf)
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Holodome Star-Projector Pedestal
// ---------------------------------------------------------------------------

func mplntBuildScifi(ms *mplntMaterialSet, opts mplntOptions, rng *rand.Rand) {
	sx := opts.width / mplntDefaultWidth
	sy := opts.height / mplntDefaultHeight
	sz := opts.depth / mplntDefaultDepth
	baseXf := mplntScaleFn(sx, sy, sz)

	tiltRad := opts.tilt * math.Pi / 180.0
	ringPhase := rng.Float64() * math.Pi * 0.5

	// 1. Tiered octagonal astrometrics deck dais with recessed glow ring.
	mplntAddCylinderX(ms.podium, mplntVec3{0, 0.0, 0}, mplntVec3{0, 0.10, 0}, 1.12, 1.06, 8, baseXf)
	mplntAddCylinderX(ms.housing, mplntVec3{0, 0.10, 0}, mplntVec3{0, 0.20, 0}, 0.92, 0.84, 8, baseXf)
	mplntAddTorusX(ms.optics, mplntVec3{0, 0.105, 0}, 0.96, 0.018, 32, 8, baseXf)
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0.205, 0}, 0.84, 0.020, 32, 8, baseXf)

	// 2. Sculpted quad-pylon emitter pedestal with central glowing energy conduit & brass induction coils.
	mplntAddCylinderX(ms.optics, mplntVec3{0, 0.20, 0}, mplntVec3{0, 1.48, 0}, 0.14, 0.11, 20, baseXf)
	for k := 0; k < 5; k++ {
		cy := 0.36 + float64(k)*0.24
		mplntAddTorusX(ms.brass, mplntVec3{0, cy, 0}, 0.21-float64(k)*0.01, 0.024, 24, 10, baseXf)
	}
	for k := 0; k < 4; k++ {
		ang := float64(k)*(math.Pi*0.5) + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mplntVec3{ca * 0.72, 0.20, sa * 0.72}
		pMid := mplntVec3{ca * 0.44, 0.86, sa * 0.44}
		pTop := mplntVec3{ca * 0.36, 1.46, sa * 0.36}
		mplntAddBoxAlongX(ms.housing, pBot, pMid, 0.14, 0.12, baseXf)
		mplntAddBoxAlongX(ms.chrome, pMid, pTop, 0.10, 0.10, baseXf)
		// Floor clamp bolt at each pylon base.
		mplntAddCylinderX(ms.barrel, mplntVec3{ca * 0.84, 0.10, sa * 0.84}, mplntVec3{ca * 0.84, 0.24, sa * 0.84}, 0.075, 0.06, 8, baseXf)
	}

	// Pedestal emitter collar & gimbal mount fork.
	pivotY := 2.12
	mplntAddCylinderX(ms.housing, mplntVec3{0, 1.44, 0}, mplntVec3{0, 1.58, 0}, 0.44, 0.36, 16, baseXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 1.56, 0}, 0.38, 0.022, 24, 10, baseXf)

	// Dual curved gimbal pylons holding the outer containment ring.
	forkXf := func(p mplntVec3) mplntVec3 {
		return baseXf(mplntVec3{p.x, pivotY + p.y, p.z})
	}
	mplntAddRingArcX(ms.housing, 0.78, 0.052, math.Pi*1.05, math.Pi*1.95, 24, 10, forkXf)
	for _, side := range []float64{-1.0, 1.0} {
		mplntAddCylinderX(ms.chrome, mplntVec3{side * 0.72, pivotY, 0}, mplntVec3{side * 0.86, pivotY, 0}, 0.085, 0.075, 16, baseXf)
		mplntAddCylinderX(ms.brass, mplntVec3{side * 0.86, pivotY, 0}, mplntVec3{side * 0.90, pivotY, 0}, 0.065, 0.065, 16, baseXf)
	}

	// 3. Tilted Holographic Star-Projector Gimbal, Containment Rings & Floating Crystal Core.
	pivot := mplntVec3{0, pivotY, 0}
	tiltXf := mplntTiltScaleFn(pivot, tiltRad, sx, sy, sz)

	// Outer containment ring (horizontal in tilted frame) with 8 glowing projection emitter nodes.
	outerR := 0.72
	mplntAddTorusX(ms.chrome, mplntVec3{0, 0, 0}, outerR, 0.040, 36, 12, tiltXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 0.045, 0}, outerR*0.97, 0.014, 36, 8, tiltXf)
	for k := 0; k < 8; k++ {
		ang := float64(k)*(2.0*math.Pi/8.0) + ringPhase
		ca, sa := math.Cos(ang), math.Sin(ang)
		nodePos := mplntVec3{ca * outerR, 0, sa * outerR}
		mplntAddBoxX(ms.housing, nodePos, 0.11, 0.11, 0.11, tiltXf)
		// Outward/upward starfield projection lens on each ring node.
		aimDir := mplntVec3{ca * 0.55, 0.83, sa * 0.55}.norm()
		mplntAddLensBarrel(ms, nodePos.add(aimDir.mul(0.05)), aimDir, 0.042, 0.12, tiltXf)
	}

	// Inner counter-angled gyroscopic focus ring (rotated 55 deg around Z inside tilted frame).
	innerR := 0.52
	innerXf := func(local mplntVec3) mplntVec3 {
		ca, sa := math.Cos(0.95), math.Sin(0.95)
		rx := local.x*ca - local.y*sa
		ry := local.x*sa + local.y*ca
		return tiltXf(mplntVec3{rx, ry, local.z})
	}
	mplntAddTorusX(ms.housing, mplntVec3{0, 0, 0}, innerR, 0.032, 32, 10, innerXf)
	mplntAddTorusX(ms.optics, mplntVec3{0, 0, 0}, innerR*0.93, 0.012, 32, 8, innerXf)
	for k := 0; k < 6; k++ {
		ang := float64(k)*(2.0*math.Pi/6.0) + ringPhase*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := mplntVec3{ca * innerR, 0, sa * innerR}
		inDir := mplntVec3{-ca, 0, -sa}
		mplntAddLensBarrel(ms, p, inDir, 0.032, 0.09, innerXf)
	}

	// Central floating/gimbaled faceted crystal emitter core.
	mplntAddCrystalX(ms.optics, mplntVec3{0, 0, 0}, 0.24, 0.42, 8, tiltXf)
	mplntAddTorusX(ms.brass, mplntVec3{0, 0, 0}, 0.27, 0.018, 24, 8, tiltXf)
	// Delicate chrome field-emitter spikes at north & south poles of the crystal.
	mplntAddCylinderX(ms.chrome, mplntVec3{0, 0.36, 0}, mplntVec3{0, 0.58, 0}, 0.048, 0.014, 12, tiltXf)
	mplntAddCylinderX(ms.chrome, mplntVec3{0, -0.36, 0}, mplntVec3{0, -0.58, 0}, 0.048, 0.014, 12, tiltXf)
	mplntAddSphereX(ms.optics, mplntVec3{0, 0.60, 0}, 0.045, 12, 8, tiltXf)

	// 3 upper holographic crown projector arms arcing above the crystal.
	for k := 0; k < 3; k++ {
		ang := float64(k)*(2.0*math.Pi/3.0) + ringPhase
		ca, sa := math.Cos(ang), math.Sin(ang)
		a0 := mplntVec3{ca * outerR, 0.04, sa * outerR}
		a1 := mplntVec3{ca * 0.56, 0.58, sa * 0.56}
		a2 := mplntVec3{ca * 0.24, 0.86, sa * 0.24}
		mplntAddCylinderX(ms.chrome, a0, a1, 0.026, 0.022, 10, tiltXf)
		mplntAddCylinderX(ms.housing, a1, a2, 0.024, 0.020, 10, tiltXf)
		mplntAddLensBarrel(ms, a2, mplntVec3{ca * 0.35, 0.94, sa * 0.35}, 0.040, 0.11, tiltXf)
	}

	// 4. Astrometrics holo-console podium at the front edge of the dais.
	podPos := mplntVec3{0.0, 0.10, 0.96}
	mplntAddBoxX(ms.housing, podPos.add(mplntVec3{0, 0.42, 0}), 0.62, 0.84, 0.28, baseXf)
	consoleXf := func(local mplntVec3) mplntVec3 {
		ca, sa := math.Cos(0.45), math.Sin(0.45)
		ry := local.y*ca - local.z*sa
		rz := local.y*sa + local.z*ca
		return baseXf(mplntVec3{podPos.x + local.x, 0.96 + ry, podPos.z + rz})
	}
	mplntAddBoxX(ms.podium, mplntVec3{0, 0, 0}, 0.74, 0.055, 0.38, consoleXf)
	mplntAddBoxX(ms.optics, mplntVec3{-0.16, 0.034, 0}, 0.30, 0.010, 0.24, consoleXf)
	mplntAddBoxX(ms.optics, mplntVec3{0.18, 0.034, -0.02}, 0.24, 0.010, 0.20, consoleXf)
	mplntAddSphereX(ms.brass, mplntVec3{0.18, 0.042, 0.12}, 0.032, 12, 8, consoleXf)
}

// ---------------------------------------------------------------------------
// Math & geometry primitives (self-contained with mplnt prefix)
// ---------------------------------------------------------------------------

type mplntVec3 struct {
	x, y, z float64
}

func (v mplntVec3) add(o mplntVec3) mplntVec3 { return mplntVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mplntVec3) sub(o mplntVec3) mplntVec3 { return mplntVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mplntVec3) mul(s float64) mplntVec3   { return mplntVec3{v.x * s, v.y * s, v.z * s} }
func (v mplntVec3) dot(o mplntVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mplntVec3) cross(o mplntVec3) mplntVec3 {
	return mplntVec3{v.y*o.z - v.z*o.y, v.z*o.x - v.x*o.z, v.x*o.y - v.y*o.x}
}
func (v mplntVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mplntVec3) norm() mplntVec3 {
	l := v.len()
	if l < 1e-12 {
		return mplntVec3{0, 1, 0}
	}
	return mplntVec3{v.x / l, v.y / l, v.z / l}
}

func mplntLerp3(a, b mplntVec3, t float64) mplntVec3 {
	return mplntVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

type mplntSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mplntSubmesh) addVertex(p, n mplntVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mplntSubmesh) addQuad(p0, p1, p2, p3 mplntVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v0)
	i2 := s.addVertex(p2, n, u1, v1)
	i3 := s.addVertex(p3, n, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mplntSubmesh) addTri(p0, p1, p2 mplntVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v1)
	i2 := s.addVertex(p2, n, u2, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

func mplntAddBoxX(sub *mplntSubmesh, center mplntVec3, sx, sy, sz float64, xform func(mplntVec3) mplntVec3) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8]mplntVec3{
		xform(mplntVec3{center.x - hx, center.y - hy, center.z - hz}), // 0
		xform(mplntVec3{center.x + hx, center.y - hy, center.z - hz}), // 1
		xform(mplntVec3{center.x + hx, center.y + hy, center.z - hz}), // 2
		xform(mplntVec3{center.x - hx, center.y + hy, center.z - hz}), // 3
		xform(mplntVec3{center.x - hx, center.y - hy, center.z + hz}), // 4
		xform(mplntVec3{center.x + hx, center.y - hy, center.z + hz}), // 5
		xform(mplntVec3{center.x + hx, center.y + hy, center.z + hz}), // 6
		xform(mplntVec3{center.x - hx, center.y + hy, center.z + hz}), // 7
	}
	sub.addQuad(c[4], c[5], c[6], c[7], 0, 0, sx, sy) // +Z
	sub.addQuad(c[1], c[0], c[3], c[2], 0, 0, sx, sy) // -Z
	sub.addQuad(c[5], c[1], c[2], c[6], 0, 0, sz, sy) // +X
	sub.addQuad(c[0], c[4], c[7], c[3], 0, 0, sz, sy) // -X
	sub.addQuad(c[7], c[6], c[2], c[3], 0, 0, sx, sz) // +Y
	sub.addQuad(c[0], c[1], c[5], c[4], 0, 0, sx, sz) // -Y
}

func mplntAddBoxAlongX(sub *mplntSubmesh, a, b mplntVec3, width, height float64, xform func(mplntVec3) mplntVec3) {
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	fwd := axis.mul(1.0 / length)
	ref := mplntVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.95 {
		ref = mplntVec3{1, 0, 0}
	}
	right := ref.cross(fwd).norm()
	up := fwd.cross(right).norm()
	mid := mplntLerp3(a, b, 0.5)

	boxXf := func(local mplntVec3) mplntVec3 {
		return xform(mid.add(right.mul(local.x)).add(up.mul(local.y)).add(fwd.mul(local.z)))
	}
	mplntAddBoxX(sub, mplntVec3{}, width, height, length, boxXf)
}

func mplntAddCylinderX(sub *mplntSubmesh, a, b mplntVec3, rA, rB float64, segs int, xform func(mplntVec3) mplntVec3) {
	if segs < 3 {
		segs = 3
	}
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	fwd := axis.mul(1.0 / length)
	ref := mplntVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.95 {
		ref = mplntVec3{1, 0, 0}
	}
	uAxis := ref.cross(fwd).norm()
	vAxis := fwd.cross(uAxis).norm()

	ringA := make([]mplntVec3, segs)
	ringB := make([]mplntVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(segs))
		radDir := uAxis.mul(math.Cos(ang)).add(vAxis.mul(math.Sin(ang)))
		ringA[i] = xform(a.add(radDir.mul(rA)))
		ringB[i] = xform(b.add(radDir.mul(rB)))
	}
	ca := xform(a)
	cb := xform(b)

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		sub.addQuad(ringA[i], ringA[next], ringB[next], ringB[i], u0, 0, u1, length)
		if rA > 1e-6 {
			sub.addTri(ca, ringA[next], ringA[i], 0.5, 0.5, u1, 0, u0, 0)
		}
		if rB > 1e-6 {
			sub.addTri(cb, ringB[i], ringB[next], 0.5, 0.5, u0, 1, u1, 1)
		}
	}
}

func mplntAddSphereX(sub *mplntSubmesh, center mplntVec3, radius float64, segs, rings int, xform func(mplntVec3) mplntVec3) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	baseIdx := uint32(len(sub.positions))
	c := xform(center)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			localDir := mplntVec3{sinP * cosT, cosP, sinP * sinT}
			p := xform(center.add(localDir.mul(radius)))
			n := p.sub(c).norm()
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := baseIdx + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sub.indices = append(sub.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

// mplntAddTorusX adds a horizontal torus lying in the XZ plane centered at center.
func mplntAddTorusX(sub *mplntSubmesh, center mplntVec3, majorR, minorR float64, majorSegs, minorSegs int, xform func(mplntVec3) mplntVec3) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	baseIdx := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringCenter := xform(center.add(mplntVec3{ct * majorR, 0, st * majorR}))
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			localPos := center.add(mplntVec3{
				(majorR + minorR*cp) * ct,
				minorR * sp,
				(majorR + minorR*cp) * st,
			})
			p := xform(localPos)
			n := p.sub(ringCenter).norm()
			sub.addVertex(p, n, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := baseIdx + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			sub.indices = append(sub.indices, i0, i1, i2, i1, i3, i2)
		}
	}
}

// mplntAddRingArcX adds a tubular circular arc in the XY plane from startAng to endAng.
func mplntAddRingArcX(sub *mplntSubmesh, majorR, minorR, startAng, endAng float64, arcSegs, tubeSegs int, xform func(mplntVec3) mplntVec3) {
	if arcSegs < 4 {
		arcSegs = 4
	}
	if tubeSegs < 4 {
		tubeSegs = 4
	}
	rings := make([][]mplntVec3, arcSegs+1)
	centers := make([]mplntVec3, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := startAng + (endAng-startAng)*t
		ca, sa := math.Cos(ang), math.Sin(ang)
		cLocal := mplntVec3{ca * majorR, sa * majorR, 0}
		centers[i] = xform(cLocal)
		radDir := mplntVec3{ca, sa, 0}
		zDir := mplntVec3{0, 0, 1}
		ring := make([]mplntVec3, tubeSegs)
		for j := 0; j < tubeSegs; j++ {
			phi := float64(j) * (2.0 * math.Pi / float64(tubeSegs))
			offset := radDir.mul(math.Cos(phi) * minorR).add(zDir.mul(math.Sin(phi) * minorR))
			ring[j] = xform(cLocal.add(offset))
		}
		rings[i] = ring
	}

	for i := 0; i < arcSegs; i++ {
		u0 := float64(i) / float64(arcSegs)
		u1 := float64(i+1) / float64(arcSegs)
		for j := 0; j < tubeSegs; j++ {
			jn := (j + 1) % tubeSegs
			v0 := float64(j) / float64(tubeSegs)
			v1 := float64(j+1) / float64(tubeSegs)
			sub.addQuad(rings[i][j], rings[i+1][j], rings[i+1][jn], rings[i][jn], u0, v0, u1, v1)
		}
	}
	// End caps for open arc.
	for j := 0; j < tubeSegs; j++ {
		jn := (j + 1) % tubeSegs
		v0 := float64(j) / float64(tubeSegs)
		v1 := float64(j+1) / float64(tubeSegs)
		sub.addTri(centers[0], rings[0][j], rings[0][jn], 0.5, 0.5, v0, 0, v1, 0)
		sub.addTri(centers[arcSegs], rings[arcSegs][jn], rings[arcSegs][j], 0.5, 0.5, v1, 1, v0, 1)
	}
}

// mplntAddCrystalX adds a faceted bipyramidal crystal centered at center.
func mplntAddCrystalX(sub *mplntSubmesh, center mplntVec3, radius, halfHeight float64, sides int, xform func(mplntVec3) mplntVec3) {
	if sides < 4 {
		sides = 4
	}
	top := xform(center.add(mplntVec3{0, halfHeight, 0}))
	bot := xform(center.add(mplntVec3{0, -halfHeight, 0}))
	eq := make([]mplntVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(sides))
		eq[i] = xform(center.add(mplntVec3{math.Cos(ang) * radius, 0, math.Sin(ang) * radius}))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		sub.addTri(eq[i], top, eq[next], u0, 0.5, (u0+u1)*0.5, 1.0, u1, 0.5)
		sub.addTri(eq[next], bot, eq[i], u1, 0.5, (u0+u1)*0.5, 0.0, u0, 0.5)
	}
}
