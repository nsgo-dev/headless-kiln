package meshtu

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
	msbgDefaultStyle = "metro"
	msbgDefaultLanes = 2
	msbgDefaultOpen  = 0.0
	msbgDefaultLit   = true
	msbgDefaultSeed  = int64(1)

	msbgMinLanes = 1
	msbgMaxLanes = 8
)

// msbgCommand builds the metro, nyc and cyber-gantry styles of kiln gen mesh turnstile, the models kiln gen mesh subwaygate made before it was merged into turnstile.
var msbgCommand = &clikit.Command{
	Name:   "meshturnstile",
	Define: msbgDefine,
}

type msbgOptions struct {
	Style  string
	Lanes  int
	Open   float64
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type msbgResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Lanes     int        `json:"lanes"`
	Open      float64    `json:"open"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func msbgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		lanes   int
		open    float64
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msbgDefaultStyle, "fare gate `style`: metro, nyc, or cyber")
	fs.IntVar(&lanes, "lanes", msbgDefaultLanes, "number of passage `lanes` (1..8)")
	fs.Float64Var(&open, "open", msbgDefaultOpen, "barrier wing or turnstile arm open `fraction` (0..1)")
	fs.Float64Var(&width, "width", 0, "overall bank `width` in meters (0 uses style default for lane count)")
	fs.Float64Var(&depth, "depth", 0, "cabinet `depth` along passage direction in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall gate `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", msbgDefaultLit, "illuminate emissive lane indicators, card readers, and holographic barriers")
	fs.Int64Var(&seed, "seed", msbgDefaultSeed, "deterministic PRNG `seed` for lane indicator and rotor variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turnstile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turnstile needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "metro", "nyc", "cyber":
		default:
			return clikit.Usagef("-style must be metro, nyc, or cyber, got %q", style)
		}

		if lanes < msbgMinLanes || lanes > msbgMaxLanes {
			return clikit.Usagef("-lanes must be in [%d, %d], got %d", msbgMinLanes, msbgMaxLanes, lanes)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := msbgOptions{
			Style:  style,
			Lanes:  lanes,
			Open:   open,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		doc, err := msbgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshturnstile"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, lanes=%d, open=%.2f, size=%.2fx%.2fx%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Lanes, doc.Open, doc.Width, doc.Depth, doc.Height, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msbgPalette struct {
	steelColor    [3]float32
	steelMetal    float32
	steelRough    float32
	trimColor     [3]float32
	trimMetal     float32
	trimRough     float32
	chromeColor   [3]float32
	chromeMetal   float32
	chromeRough   float32
	accentColor   [3]float32
	accentMetal   float32
	accentRough   float32
	barrierColor  [4]float32
	barrierEmis   [3]float32
	barrierRough  float32
	ledGreenColor [3]float32
	ledGreenEmis  [3]float32
	ledRedColor   [3]float32
	ledRedEmis    [3]float32
	readerColor   [3]float32
	readerEmis    [3]float32
}

func msbgSelectPalette(style string, lit bool) msbgPalette {
	p := msbgPalette{
		steelColor:    [3]float32{0.76, 0.79, 0.82},
		steelMetal:    0.88,
		steelRough:    0.26,
		trimColor:     [3]float32{0.14, 0.16, 0.19},
		trimMetal:     0.35,
		trimRough:     0.48,
		chromeColor:   [3]float32{0.88, 0.90, 0.93},
		chromeMetal:   0.95,
		chromeRough:   0.12,
		accentColor:   [3]float32{0.08, 0.24, 0.48},
		accentMetal:   0.15,
		accentRough:   0.32,
		barrierColor:  [4]float32{0.84, 0.14, 0.18, 0.56},
		barrierEmis:   [3]float32{0.20, 0.02, 0.03},
		barrierRough:  0.12,
		ledGreenColor: [3]float32{0.10, 0.92, 0.36},
		ledGreenEmis:  [3]float32{0.16, 1.45, 0.42},
		ledRedColor:   [3]float32{0.95, 0.14, 0.14},
		ledRedEmis:    [3]float32{1.45, 0.16, 0.14},
		readerColor:   [3]float32{0.12, 0.62, 1.0},
		readerEmis:    [3]float32{0.18, 0.88, 1.45},
	}

	switch style {
	case "nyc":
		p.steelColor = [3]float32{0.68, 0.71, 0.74}
		p.steelMetal = 0.86
		p.steelRough = 0.34
		p.trimColor = [3]float32{0.12, 0.12, 0.13}
		p.trimMetal = 0.25
		p.trimRough = 0.62
		p.chromeColor = [3]float32{0.84, 0.86, 0.89}
		p.chromeMetal = 0.94
		p.chromeRough = 0.15
		p.accentColor = [3]float32{0.92, 0.72, 0.08}
		p.accentMetal = 0.12
		p.accentRough = 0.36
		p.barrierColor = [4]float32{0.18, 0.22, 0.26, 0.62}
		p.barrierEmis = [3]float32{0.0, 0.0, 0.0}
		p.barrierRough = 0.18
		p.readerColor = [3]float32{0.95, 0.66, 0.12}
		p.readerEmis = [3]float32{1.15, 0.74, 0.12}
	case "cyber":
		p.steelColor = [3]float32{0.11, 0.13, 0.16}
		p.steelMetal = 0.78
		p.steelRough = 0.32
		p.trimColor = [3]float32{0.22, 0.25, 0.30}
		p.trimMetal = 0.85
		p.trimRough = 0.28
		p.chromeColor = [3]float32{0.58, 0.64, 0.72}
		p.chromeMetal = 0.92
		p.chromeRough = 0.18
		p.accentColor = [3]float32{0.94, 0.56, 0.08}
		p.accentMetal = 0.42
		p.accentRough = 0.28
		p.barrierColor = [4]float32{0.12, 0.88, 1.0, 0.44}
		p.barrierEmis = [3]float32{0.18, 1.15, 1.35}
		p.barrierRough = 0.08
		p.readerColor = [3]float32{0.10, 0.96, 0.92}
		p.readerEmis = [3]float32{0.18, 1.35, 1.28}
	}

	if !lit {
		p.barrierEmis = [3]float32{0, 0, 0}
		p.ledGreenColor = [3]float32{0.08, 0.26, 0.12}
		p.ledGreenEmis = [3]float32{0, 0, 0}
		p.ledRedColor = [3]float32{0.28, 0.08, 0.08}
		p.ledRedEmis = [3]float32{0, 0, 0}
		p.readerColor = [3]float32{0.12, 0.18, 0.24}
		p.readerEmis = [3]float32{0, 0, 0}
	}
	return p
}

// msbgMaterialSet holds the eight PBR material submeshes for a subway fare gate bank.
type msbgMaterialSet struct {
	steel    *msbgSubmesh
	trim     *msbgSubmesh
	chrome   *msbgSubmesh
	accent   *msbgSubmesh
	barrier  *msbgSubmesh
	ledGreen *msbgSubmesh
	ledRed   *msbgSubmesh
	reader   *msbgSubmesh
}

func msbgNewMaterialSet() *msbgMaterialSet {
	return &msbgMaterialSet{
		steel:    &msbgSubmesh{},
		trim:     &msbgSubmesh{},
		chrome:   &msbgSubmesh{},
		accent:   &msbgSubmesh{},
		barrier:  &msbgSubmesh{},
		ledGreen: &msbgSubmesh{},
		ledRed:   &msbgSubmesh{},
		reader:   &msbgSubmesh{},
	}
}

func (ms *msbgMaterialSet) all() []*msbgSubmesh {
	return []*msbgSubmesh{ms.steel, ms.trim, ms.chrome, ms.accent, ms.barrier, ms.ledGreen, ms.ledRed, ms.reader}
}

// msbgLaneEntryActive decides whether a lane shows an open green entry arrow vs red X on the -Z side.
func msbgLaneEntryActive(lane, totalLanes int, rng *msbgRNG) bool {
	if totalLanes <= 1 {
		return true
	}
	if lane == 0 {
		return true
	}
	if lane == totalLanes-1 && totalLanes >= 2 {
		return false
	}
	return rng.float64() < 0.6
}

// msbgBuildScene generates the procedural multi-material subway fare gate scene and report metrics.
func msbgBuildScene(opts msbgOptions) (*scenemodel.Built, msbgResult, error) {
	rng := msbgNewRNG(opts.Seed)
	mats := msbgNewMaterialSet()

	switch opts.Style {
	case "metro":
		msbgBuildMetro(mats, opts, rng)
	case "nyc":
		msbgBuildNYC(mats, opts, rng)
	case "cyber":
		msbgBuildCyber(mats, opts, rng)
	default:
		return nil, msbgResult{}, fmt.Errorf("gen mesh turnstile: unsupported style %q", opts.Style)
	}

	// Ground cleanly to y = 0 and center in X/Z.
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sm := range mats.all() {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
		minX, minY, minZ = 0, 0, 0
		maxX, maxY, maxZ = 0, 0, 0
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && curW > 1e-6 {
		sx = opts.Width / curW
	}
	if opts.Height > 0 && curH > 1e-6 {
		sy = opts.Height / curH
	}
	if opts.Depth > 0 && curD > 1e-6 {
		sz = opts.Depth / curD
	}
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sm := range mats.all() {
		for i, v := range sm.positions {
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
		}
		if nonUniform {
			for i, n := range sm.normals {
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				l := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if l > 1e-9 {
					sm.normals[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
				}
			}
		}
	}

	pal := msbgSelectPalette(opts.Style, opts.Lit)
	type matDef struct {
		sub *msbgSubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "subwaygate_steel",
				BaseColor: math3d.Vec4{X: pal.steelColor[0], Y: pal.steelColor[1], Z: pal.steelColor[2], W: 1.0},
				Metallic:  pal.steelMetal,
				Roughness: pal.steelRough,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "subwaygate_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1.0},
				Metallic:  pal.trimMetal,
				Roughness: pal.trimRough,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "subwaygate_chrome",
				BaseColor: math3d.Vec4{X: pal.chromeColor[0], Y: pal.chromeColor[1], Z: pal.chromeColor[2], W: 1.0},
				Metallic:  pal.chromeMetal,
				Roughness: pal.chromeRough,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "subwaygate_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.barrier,
			mat: scenemodel.Material{
				Name:        "subwaygate_barrier",
				BaseColor:   math3d.Vec4{X: pal.barrierColor[0], Y: pal.barrierColor[1], Z: pal.barrierColor[2], W: pal.barrierColor[3]},
				Emissive:    math3d.Vec3{X: pal.barrierEmis[0], Y: pal.barrierEmis[1], Z: pal.barrierEmis[2]},
				Metallic:    0.05,
				Roughness:   pal.barrierRough,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.ledGreen,
			mat: scenemodel.Material{
				Name:      "subwaygate_led_green",
				BaseColor: math3d.Vec4{X: pal.ledGreenColor[0], Y: pal.ledGreenColor[1], Z: pal.ledGreenColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.ledGreenEmis[0], Y: pal.ledGreenEmis[1], Z: pal.ledGreenEmis[2]},
				Metallic:  0.05,
				Roughness: 0.22,
			},
		},
		{
			sub: mats.ledRed,
			mat: scenemodel.Material{
				Name:      "subwaygate_led_red",
				BaseColor: math3d.Vec4{X: pal.ledRedColor[0], Y: pal.ledRedColor[1], Z: pal.ledRedColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.ledRedEmis[0], Y: pal.ledRedEmis[1], Z: pal.ledRedEmis[2]},
				Metallic:  0.05,
				Roughness: 0.22,
			},
		},
		{
			sub: mats.reader,
			mat: scenemodel.Material{
				Name:      "subwaygate_reader",
				BaseColor: math3d.Vec4{X: pal.readerColor[0], Y: pal.readerColor[1], Z: pal.readerColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.readerEmis[0], Y: pal.readerEmis[1], Z: pal.readerEmis[2]},
				Metallic:  0.08,
				Roughness: 0.18,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("subwaygate")
	if err := root.AddChild(node); err != nil {
		return nil, msbgResult{}, fmt.Errorf("gen mesh turnstile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"subwaygate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "subwaygate",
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
	bMin = msbgCleanVec3(bMin)
	bMax = msbgCleanVec3(bMax)

	res := msbgResult{
		Style:     opts.Style,
		Lanes:     opts.Lanes,
		Open:      opts.Open,
		Width:     msbgRound4(bMax[0] - bMin[0]),
		Depth:     msbgRound4(bMax[2] - bMin[2]),
		Height:    msbgRound4(bMax[1] - bMin[1]),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, res, nil
}

func msbgWriteGLB(outPath string, opts msbgOptions) (msbgResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbgResult{}, errors.New("gen mesh turnstile: output path is required")
	}

	built, res, err := msbgBuildScene(opts)
	if err != nil {
		return msbgResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbgResult{}, fmt.Errorf("gen mesh turnstile: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msbgResult{}, fmt.Errorf("gen mesh turnstile: mkdir: %w", err)
	}
	if err := msbgWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbgResult{}, fmt.Errorf("gen mesh turnstile: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Style 1: Modern Tokyo / European Automatic Flapper Fare Gate ("metro")
// ============================================================================

func msbgBuildMetro(mats *msbgMaterialSet, opts msbgOptions, rng *msbgRNG) {
	lanes := opts.Lanes
	cabW := 0.26
	laneW := 0.64
	pitch := cabW + laneW
	cabDepth := 1.56
	cabHeight := 0.98
	numCabs := lanes + 1

	totalSpanX := float64(lanes)*pitch + cabW
	startCabX := -0.5*totalSpanX + 0.5*cabW

	// Continuous low-profile floor wiring threshold plate across all lanes.
	mats.trim.addBox(0, 0.008, 0, totalSpanX+0.04, 0.016, cabDepth*0.86)
	mats.chrome.addBox(0, 0.017, -cabDepth*0.42, totalSpanX+0.04, 0.005, 0.03)
	mats.chrome.addBox(0, 0.017, cabDepth*0.42, totalSpanX+0.04, 0.005, 0.03)

	// Build each fare-gate console cabinet.
	for i := 0; i < numCabs; i++ {
		cx := startCabX + float64(i)*pitch
		msbgBuildMetroCabinet(mats, cx, cabW, cabDepth, cabHeight)
	}

	// Build passage lanes: barrier flapper wings, IC-card pads, lane LED indicators, floor guide bars.
	for l := 0; l < lanes; l++ {
		leftCabX := startCabX + float64(l)*pitch
		rightCabX := startCabX + float64(l+1)*pitch
		laneCenterX := 0.5 * (leftCabX + rightCabX)
		entryGreen := msbgLaneEntryActive(l, lanes, rng)

		// Subtle stainless floor tactile guide strips flanking each lane.
		mats.steel.addBox(laneCenterX, 0.018, 0, laneW*0.72, 0.004, cabDepth*0.78)

		// Dual translucent crimson/clear hinged paddle barrier wings.
		msbgBuildMetroWings(mats, leftCabX+0.5*cabW, rightCabX-0.5*cabW, laneW, opts.Open)

		// Entry (-Z) and Exit (+Z) lane indicator beacons mounted on the right-hand cabinet face of the lane.
		// Entry side (-Z): right-hand cabinet is at rightCabX; also show status on top nose.
		msbgAddLaneStatusSymbol(mats, rightCabX, 0.80, -cabDepth*0.5-0.012, -1, entryGreen, 0.075)
		// Exit side (+Z): mirrored status (if entry is green, exit shows red cross, and vice versa).
		msbgAddLaneStatusSymbol(mats, leftCabX, 0.80, cabDepth*0.5+0.012, 1, !entryGreen, 0.075)

		// Overhead top-deck mini directional indicator strip at entry & exit noses.
		if entryGreen {
			mats.ledGreen.addBox(rightCabX, cabHeight+0.012, -cabDepth*0.38, cabW*0.55, 0.012, 0.08)
			mats.ledRed.addBox(leftCabX, cabHeight+0.012, cabDepth*0.38, cabW*0.55, 0.012, 0.08)
		} else {
			mats.ledRed.addBox(rightCabX, cabHeight+0.012, -cabDepth*0.38, cabW*0.55, 0.012, 0.08)
			mats.ledGreen.addBox(leftCabX, cabHeight+0.012, cabDepth*0.38, cabW*0.55, 0.012, 0.08)
		}
	}

	// Ensure leftmost cabinet front face and rightmost cabinet rear face have clean trim indicator caps.
	msbgAddLaneStatusSymbol(mats, startCabX, 0.80, -cabDepth*0.5-0.012, -1, false, 0.065)
	lastCabX := startCabX + float64(numCabs-1)*pitch
	msbgAddLaneStatusSymbol(mats, lastCabX, 0.80, cabDepth*0.5+0.012, 1, false, 0.065)
}

func msbgBuildMetroCabinet(mats *msbgMaterialSet, cx, w, depth, height float64) {
	// Dark anodized recessed kick-plinth.
	mats.trim.addBox(cx, 0.055, 0, w*0.86, 0.08, depth*0.92)

	// Main chamfered brushed stainless-steel cabinet body.
	bodyY0 := 0.095
	bodyH := height - 0.19
	mats.steel.addChamferedBox(cx, bodyY0+0.5*bodyH, 0, w, bodyH, depth*0.88, 0.022)

	// Sleek tapered nose prows at both -Z (entry) and +Z (exit) ends.
	for _, dir := range []float64{-1, 1} {
		prowZ := dir * (depth * 0.455)
		mats.steel.addChamferedBox(cx, bodyY0+0.48*bodyH, prowZ, w*0.92, bodyH*0.94, depth*0.09, 0.016)
		// Dark vertical fascia panel on the nose end.
		mats.trim.addBox(cx, 0.56, dir*(depth*0.502), w*0.76, 0.62, 0.014)

		// Recessed magnetic ticket slot on front & rear fascia.
		slotY := 0.64
		mats.chrome.addBox(cx, slotY, dir*(depth*0.510), w*0.44, 0.036, 0.012)
		mats.trim.addBox(cx, slotY, dir*(depth*0.514), w*0.34, 0.012, 0.008)

		// Slanted glowing blue IC-card tap pad angled toward approaching passenger.
		padCenter := msbgVec3{cx, height - 0.015, dir * (depth * 0.30)}
		pitchAng := dir * 0.32 // tilts down toward nose
		mats.trim.addOrientedBox(padCenter, w*0.82, 0.026, 0.22, pitchAng, 0, 0)
		// Glowing blue IC pad surface.
		padGlow := msbgVec3{cx, height - 0.001, dir * (depth * 0.304)}
		mats.reader.addOrientedBox(padGlow, w*0.64, 0.010, 0.16, pitchAng, 0, 0)
		// Chrome trim ring around IC pad.
		mats.chrome.addOrientedBox(msbgVec3{cx, height - 0.004, dir * (depth * 0.302)}, w*0.72, 0.012, 0.185, pitchAng, 0, 0)

		// Secondary recessed passenger fare LCD screen just behind the IC pad.
		lcdCenter := msbgVec3{cx, height + 0.002, dir * (depth * 0.14)}
		mats.trim.addOrientedBox(lcdCenter, w*0.74, 0.018, 0.11, dir*0.14, 0, 0)
		mats.reader.addOrientedBox(msbgVec3{cx, height + 0.010, dir * (depth * 0.141)}, w*0.56, 0.006, 0.078, dir*0.14, 0, 0)
	}

	// Top deck cap & transit navy accent spine.
	mats.trim.addChamferedBox(cx, height-0.045, 0, w*0.96, 0.09, depth*0.86, 0.014)
	mats.accent.addBox(cx, height+0.003, 0, w*0.66, 0.014, depth*0.54)

	// Side recessed barrier wing pockets and infrared passenger-detection sensor lenses.
	for _, side := range []float64{-1, 1} {
		sx := cx + side*(0.5*w+0.002)
		// Vertical pocket slot where the flapper barrier retracts.
		mats.trim.addBox(sx, 0.56, 0.02, 0.012, 0.44, 0.10)
		// Stainless side seam accent strip.
		mats.chrome.addBox(sx, 0.88, 0, 0.008, 0.018, depth*0.82)

		// Three infrared optical sensor eyes along the lower and mid flank.
		for _, sz := range []float64{-depth * 0.30, 0.0, depth * 0.30} {
			for _, sy := range []float64{0.34, 0.62} {
				mats.trim.addCylinder(
					msbgVec3{sx - side*0.006, sy, sz},
					msbgVec3{sx + side*0.006, sy, sz},
					0.016, 0.016, 10, true, true,
				)
			}
		}
	}
}

func msbgBuildMetroWings(mats *msbgMaterialSet, leftWallX, rightWallX, laneW, open float64) {
	// Each wing extends almost half the lane width when closed (open=0) and retracts into the cabinet pocket as open -> 1.
	maxReach := 0.5*laneW - 0.018
	retract := open * (maxReach * 0.90)
	wingSpan := maxReach - retract
	if wingSpan < 0.025 {
		wingSpan = 0.025
	}
	wingH := 0.40
	wingY := 0.56
	wingThick := 0.016
	// Slight forward swing as wings open.
	swingYaw := open * 0.42

	// Left wing (hinged at leftWallX).
	leftCenterX := leftWallX + 0.5*wingSpan
	leftCenterZ := 0.02 + math.Sin(swingYaw)*wingSpan*0.35
	mats.barrier.addOrientedBox(msbgVec3{leftCenterX, wingY, leftCenterZ}, wingSpan, wingH, wingThick, 0, -swingYaw, 0)
	// Upper chamfered fin accent on barrier wing.
	mats.barrier.addOrientedBox(msbgVec3{leftCenterX - 0.015, wingY + 0.5*wingH + 0.03, leftCenterZ}, wingSpan*0.76, 0.06, wingThick*0.9, 0, -swingYaw, 0)
	// Soft dark rubber leading edge bumper.
	edgeLX := leftWallX + wingSpan*math.Cos(swingYaw)
	edgeLZ := 0.02 + wingSpan*math.Sin(swingYaw)*0.7
	mats.trim.addOrientedBox(msbgVec3{edgeLX, wingY, edgeLZ}, 0.018, wingH*0.96, wingThick+0.008, 0, -swingYaw, 0)
	// Chrome hinge clamp at cabinet pocket.
	mats.chrome.addBox(leftWallX+0.016, wingY, 0.02, 0.034, wingH*0.62, 0.042)

	// Right wing (hinged at rightWallX).
	rightCenterX := rightWallX - 0.5*wingSpan
	rightCenterZ := 0.02 + math.Sin(swingYaw)*wingSpan*0.35
	mats.barrier.addOrientedBox(msbgVec3{rightCenterX, wingY, rightCenterZ}, wingSpan, wingH, wingThick, 0, swingYaw, 0)
	mats.barrier.addOrientedBox(msbgVec3{rightCenterX + 0.015, wingY + 0.5*wingH + 0.03, rightCenterZ}, wingSpan*0.76, 0.06, wingThick*0.9, 0, swingYaw, 0)
	edgeRX := rightWallX - wingSpan*math.Cos(swingYaw)
	edgeRZ := 0.02 + wingSpan*math.Sin(swingYaw)*0.7
	mats.trim.addOrientedBox(msbgVec3{edgeRX, wingY, edgeRZ}, 0.018, wingH*0.96, wingThick+0.008, 0, swingYaw, 0)
	mats.chrome.addBox(rightWallX-0.016, wingY, 0.02, 0.034, wingH*0.62, 0.042)
}

// ============================================================================
// Style 2: Classic NYC Stainless-Steel Subway Tripod Turnstile Bank ("nyc")
// ============================================================================

func msbgBuildNYC(mats *msbgMaterialSet, opts msbgOptions, rng *msbgRNG) {
	lanes := opts.Lanes
	cabW := 0.28
	laneW := 0.58
	pitch := cabW + laneW
	cabDepth := 1.08
	cabHeight := 0.96
	numCabs := lanes + 1

	totalSpanX := float64(lanes)*pitch + cabW
	startCabX := -0.5*totalSpanX + 0.5*cabW

	// Heavy bolted floor threshold steel rail tying the turnstile bank together.
	mats.trim.addBox(0, 0.010, 0, totalSpanX+0.08, 0.020, cabDepth*0.76)

	for i := 0; i < numCabs; i++ {
		cx := startCabX + float64(i)*pitch
		isLeftOuter := i == 0
		msbgBuildNYCCabinet(mats, cx, cabW, cabDepth, cabHeight, isLeftOuter)
	}

	// Build each tripod turnstile lane.
	for l := 0; l < lanes; l++ {
		leftCabX := startCabX + float64(l)*pitch
		rightCabX := startCabX + float64(l+1)*pitch
		laneCenterX := 0.5 * (leftCabX + rightCabX)
		entryGreen := msbgLaneEntryActive(l, lanes, rng)

		// Floor stainless wear tread plate in the passage lane.
		mats.steel.addBox(laneCenterX, 0.021, 0, laneW*0.78, 0.004, cabDepth*0.70)

		// 3-spoke chrome tripod rotor protruding from the right-hand cabinet into the lane.
		jitterDeg := (rng.float64() - 0.5) * 6.0
		msbgBuildNYCTripodRotor(mats, rightCabX-0.5*cabW, laneW, opts.Open, jitterDeg)

		// Smoked polycarbonate + chrome tubular kick-guard panel on the left cabinet wall.
		guardX := leftCabX + 0.5*cabW + 0.022
		mats.barrier.addBox(guardX, 0.44, 0, 0.012, 0.52, cabDepth*0.58)
		mats.chrome.addCylinder(
			msbgVec3{guardX, 0.72, -cabDepth * 0.34},
			msbgVec3{guardX, 0.72, cabDepth * 0.34},
			0.016, 0.016, 10, true, true,
		)

		// Iconic NYC yellow MetroCard swipe-card reader rail along top-left edge of the right-hand cabinet.
		swipeX := rightCabX - 0.5*cabW + 0.048
		mats.accent.addChamferedBox(swipeX, cabHeight+0.026, -0.06, 0.072, 0.052, cabDepth*0.78, 0.008)
		// Deep dark swipe slot channel along the yellow rail.
		mats.trim.addBox(swipeX, cabHeight+0.046, -0.06, 0.016, 0.024, cabDepth*0.74)
		mats.chrome.addBox(swipeX-0.014, cabHeight+0.053, -0.06, 0.008, 0.008, cabDepth*0.74)
		mats.chrome.addBox(swipeX+0.014, cabHeight+0.053, -0.06, 0.008, 0.008, cabDepth*0.74)

		// Angled amber-green fare LCD display strip at top-front of the right-hand cabinet.
		dispCenter := msbgVec3{rightCabX + 0.03, cabHeight + 0.028, -cabDepth * 0.34}
		mats.trim.addOrientedBox(dispCenter, cabW*0.54, 0.036, 0.14, -0.35, 0, 0)
		mats.reader.addOrientedBox(msbgVec3{rightCabX + 0.03, cabHeight + 0.044, -cabDepth * 0.346}, cabW*0.44, 0.008, 0.095, -0.35, 0, 0)

		// Front (-Z) and rear (+Z) lane status indicator lights inside protective hood.
		msbgAddLaneStatusSymbol(mats, rightCabX, 0.78, -cabDepth*0.5-0.012, -1, entryGreen, 0.068)
		msbgAddLaneStatusSymbol(mats, leftCabX, 0.78, cabDepth*0.5+0.012, 1, !entryGreen, 0.068)
	}
}

func msbgBuildNYCCabinet(mats *msbgMaterialSet, cx, w, depth, height float64, isLeftOuter bool) {
	// Bolted heavy stainless base flange with four chrome anchor bolts.
	mats.steel.addBox(cx, 0.026, 0, w+0.06, 0.022, depth+0.04)
	for _, bx := range []float64{-0.5*w - 0.01, 0.5*w + 0.01} {
		for _, bz := range []float64{-0.5 * depth, 0.5 * depth} {
			mats.chrome.addCylinder(
				msbgVec3{cx + bx, 0.036, bz},
				msbgVec3{cx + bx, 0.052, bz},
				0.012, 0.012, 6, false, true,
			)
		}
	}

	// Main heavy-duty industrial stainless-steel cabinet housing.
	mats.steel.addChamferedBox(cx, 0.037+0.5*(height-0.05), 0, w, height-0.05, depth, 0.018)

	// Top recessed lid seam & dark bumper trim.
	mats.trim.addBox(cx, height-0.008, 0, w*0.92, 0.020, depth*0.94)

	// Side service access door seam plates with lock cylinder.
	for _, side := range []float64{-1, 1} {
		sx := cx + side*(0.5*w+0.003)
		mats.trim.addBox(sx, 0.44, 0, 0.008, 0.56, depth*0.62)
		mats.steel.addBox(sx+side*0.003, 0.44, 0, 0.006, 0.52, depth*0.58)
		// Keyhole lock boss.
		mats.chrome.addCylinder(
			msbgVec3{sx, 0.64, -depth * 0.22},
			msbgVec3{sx + side*0.014, 0.64, -depth * 0.22},
			0.014, 0.014, 10, false, true,
		)
	}

	// Front and rear protective hood bezels for status indicator.
	for _, dir := range []float64{-1, 1} {
		zFace := dir * (depth * 0.5)
		mats.trim.addBox(cx, 0.78, zFace+dir*0.008, w*0.64, 0.14, 0.018)
		// Heavy rubber vertical corner bumpers.
		mats.trim.addBox(cx-0.46*w, 0.48, zFace+dir*0.005, 0.024, height*0.84, 0.022)
		mats.trim.addBox(cx+0.46*w, 0.48, zFace+dir*0.005, 0.024, height*0.84, 0.022)
	}

	// Left outer cabinet gets a classic curved chrome handrail guard loop on its outer flank.
	if isLeftOuter {
		rx := cx - 0.5*w - 0.055
		mats.chrome.addCylinder(msbgVec3{rx, 0.04, -depth * 0.36}, msbgVec3{rx, 0.86, -depth * 0.36}, 0.018, 0.018, 10, true, true)
		mats.chrome.addCylinder(msbgVec3{rx, 0.04, depth * 0.36}, msbgVec3{rx, 0.86, depth * 0.36}, 0.018, 0.018, 10, true, true)
		mats.chrome.addCylinder(msbgVec3{rx, 0.86, -depth * 0.36}, msbgVec3{rx, 0.86, depth * 0.36}, 0.018, 0.018, 10, true, true)
		mats.chrome.addCylinder(msbgVec3{rx, 0.86, -depth * 0.36}, msbgVec3{cx - 0.5*w, 0.86, -depth * 0.36}, 0.016, 0.016, 10, true, true)
		mats.chrome.addCylinder(msbgVec3{rx, 0.86, depth * 0.36}, msbgVec3{cx - 0.5*w, 0.86, depth * 0.36}, 0.016, 0.016, 10, true, true)
	}
}

func msbgBuildNYCTripodRotor(mats *msbgMaterialSet, rightWallX, laneW, open, jitterDeg float64) {
	// Classic 3-spoke tripod rotor mounted on a 35-degree downward-tilted hub protruding from the right cabinet.
	hubBase := msbgVec3{rightWallX, 0.78, 0.02}
	tiltRad := 35.0 * math.Pi / 180.0
	// Axis points into the lane (-X) and downward (-Y).
	axis := msbgUnit(msbgVec3{-math.Cos(tiltRad), -math.Sin(tiltRad), 0})
	hubTip := msbgAdd(hubBase, msbgScale(axis, 0.095))

	// Mounting collar and heavy chrome cylindrical rotor hub.
	mats.trim.addCylinder(msbgAdd(hubBase, msbgScale(axis, -0.02)), msbgAdd(hubBase, msbgScale(axis, 0.03)), 0.088, 0.082, 16, true, true)
	mats.chrome.addCylinder(msbgAdd(hubBase, msbgScale(axis, 0.025)), hubTip, 0.068, 0.056, 16, true, true)

	// Orthonormal basis around the tilted rotor axis:
	// uAxis lies in XY plane perpendicular to axis (points upward-left into the lane so spoke 0 blocks horizontally!).
	uAxis := msbgUnit(msbgVec3{-math.Sin(tiltRad), math.Cos(tiltRad), 0})
	vAxis := msbgVec3{0, 0, 1}

	// Rotor rotation advances by open * 120 degrees (plus tiny deterministic jitter).
	rotRad := open*(2.0*math.Pi/3.0) + jitterDeg*math.Pi/180.0
	armLen := laneW*0.84 - 0.02
	// Each spoke leaves the hub at ~55 degrees from the rotor axis so the top spoke projects horizontally across the lane.
	coneAngle := 55.0 * math.Pi / 180.0
	cosCone := math.Cos(coneAngle)
	sinCone := math.Sin(coneAngle)

	for k := 0; k < 3; k++ {
		phi := rotRad + float64(k)*(2.0*math.Pi/3.0)
		radial := msbgAdd(msbgScale(uAxis, math.Cos(phi)), msbgScale(vAxis, math.Sin(phi)))
		dir := msbgUnit(msbgAdd(msbgScale(axis, cosCone), msbgScale(radial, sinCone)))

		armStart := msbgAdd(hubTip, msbgScale(dir, 0.03))
		armEnd := msbgAdd(armStart, msbgScale(dir, armLen))
		// Chrome tubular turnstile arm.
		mats.chrome.addCylinder(armStart, armEnd, 0.020, 0.019, 12, true, true)
		// Reinforced collar at hub root.
		mats.trim.addCylinder(armStart, msbgAdd(armStart, msbgScale(dir, 0.055)), 0.027, 0.024, 10, true, true)
		// Rounded rubber end cap tip.
		mats.trim.addCylinder(armEnd, msbgAdd(armEnd, msbgScale(dir, 0.024)), 0.020, 0.015, 10, true, true)
	}
}

// ============================================================================
// Style 3: Futuristic Cyberpunk Biometric Transit Gate ("cyber")
// ============================================================================

func msbgBuildCyber(mats *msbgMaterialSet, opts msbgOptions, rng *msbgRNG) {
	lanes := opts.Lanes
	cabW := 0.30
	laneW := 0.72
	pitch := cabW + laneW
	cabDepth := 1.82
	cabHeight := 1.12
	archHeight := 2.38
	numCabs := lanes + 1

	totalSpanX := float64(lanes)*pitch + cabW
	startCabX := -0.5*totalSpanX + 0.5*cabW

	// Heavy angular dark-alloy deck platform across the bank.
	mats.steel.addChamferedBox(0, 0.016, 0, totalSpanX+0.14, 0.032, cabDepth*0.92, 0.008)
	// Leading/trailing amber warning hazard edge bars on floor deck.
	mats.accent.addBox(0, 0.033, -cabDepth*0.44, totalSpanX+0.10, 0.006, 0.045)
	mats.accent.addBox(0, 0.033, cabDepth*0.44, totalSpanX+0.10, 0.006, 0.045)

	// Build obsidian angular cabinets & vertical arch support pylons.
	for i := 0; i < numCabs; i++ {
		cx := startCabX + float64(i)*pitch
		isOuter := i == 0 || i == numCabs-1
		msbgBuildCyberCabinet(mats, cx, cabW, cabDepth, cabHeight, archHeight, isOuter)
	}

	// Continuous overhead biometric scanner arch gantry spanning all lanes.
	gantryY := archHeight - 0.11
	mats.steel.addChamferedBox(0, gantryY, 0, totalSpanX+0.12, 0.22, 0.42, 0.024)
	mats.trim.addBox(0, gantryY+0.115, 0, totalSpanX+0.06, 0.024, 0.32)
	mats.accent.addBox(0, gantryY-0.09, -0.215, totalSpanX+0.04, 0.022, 0.014)
	mats.accent.addBox(0, gantryY-0.09, 0.215, totalSpanX+0.04, 0.022, 0.014)

	// Build each cyberpunk transit lane: glowing floor strips, holographic barrier planes, overhead laser scanner bars.
	for l := 0; l < lanes; l++ {
		leftCabX := startCabX + float64(l)*pitch
		rightCabX := startCabX + float64(l+1)*pitch
		laneCenterX := 0.5 * (leftCabX + rightCabX)
		entryGreen := msbgLaneEntryActive(l, lanes, rng)

		// Recessed glowing cyan floor guide rails along each aisle.
		mats.reader.addBox(laneCenterX-laneW*0.34, 0.034, 0, 0.024, 0.006, cabDepth*0.80)
		mats.reader.addBox(laneCenterX+laneW*0.34, 0.034, 0, 0.024, 0.006, cabDepth*0.80)

		// Dual glowing holographic cyan barrier planes retracting into emitter slits with -open.
		msbgBuildCyberHoloBarriers(mats, leftCabX+0.5*cabW, rightCabX-0.5*cabW, laneW, opts.Open)

		// Overhead biometric scanner laser bar + status sign above each lane.
		mats.chrome.addBox(laneCenterX, gantryY-0.125, 0, laneW*0.76, 0.030, 0.14)
		mats.reader.addBox(laneCenterX, gantryY-0.142, 0, laneW*0.66, 0.010, 0.045)

		// Overhead front (-Z) and rear (+Z) glowing LED status symbols.
		msbgAddLaneStatusSymbol(mats, laneCenterX, gantryY, -0.22, -1, entryGreen, 0.12)
		msbgAddLaneStatusSymbol(mats, laneCenterX, gantryY, 0.22, 1, !entryGreen, 0.12)

		// Side flank status light strip along the right cabinet spine.
		if entryGreen {
			mats.ledGreen.addBox(rightCabX-0.5*cabW-0.005, cabHeight-0.14, -cabDepth*0.26, 0.012, 0.028, 0.44)
			mats.ledRed.addBox(leftCabX+0.5*cabW+0.005, cabHeight-0.14, cabDepth*0.26, 0.012, 0.028, 0.44)
		} else {
			mats.ledRed.addBox(rightCabX-0.5*cabW-0.005, cabHeight-0.14, -cabDepth*0.26, 0.012, 0.028, 0.44)
			mats.ledGreen.addBox(leftCabX+0.5*cabW+0.005, cabHeight-0.14, cabDepth*0.26, 0.012, 0.028, 0.44)
		}
	}
}

func msbgBuildCyberCabinet(mats *msbgMaterialSet, cx, w, depth, height, archHeight float64, isOuter bool) {
	// Heavy dark titanium lower plinth.
	mats.trim.addChamferedBox(cx, 0.085, 0, w*0.92, 0.11, depth*0.92, 0.012)

	// Main angular obsidian chassis with armored side ribs.
	bodyH := height - 0.18
	mats.steel.addChamferedBox(cx, 0.14+0.5*bodyH, 0, w, bodyH, depth*0.86, 0.028)

	// Swept angular nose & tail prow armor wedges.
	for _, dir := range []float64{-1, 1} {
		// Lower forward-angled prow.
		mats.steel.addOrientedBox(msbgVec3{cx, 0.46, dir * (depth * 0.455)}, w*0.86, 0.62, 0.16, dir*0.16, 0, 0)
		// Amber warning stripe inset on prow.
		mats.accent.addOrientedBox(msbgVec3{cx, 0.36, dir * (depth * 0.505)}, w*0.62, 0.06, 0.018, dir*0.16, 0, 0)

		// Biometric palm / iris scanner console on angled upper deck.
		padPos := msbgVec3{cx, height - 0.01, dir * (depth * 0.31)}
		pitch := dir * 0.38
		mats.trim.addOrientedBox(padPos, w*0.84, 0.036, 0.26, pitch, 0, 0)
		mats.chrome.addOrientedBox(msbgVec3{cx, height + 0.008, dir * (depth * 0.314)}, w*0.72, 0.016, 0.21, pitch, 0, 0)
		mats.reader.addOrientedBox(msbgVec3{cx, height + 0.015, dir * (depth * 0.316)}, w*0.58, 0.008, 0.16, pitch, 0, 0)
	}

	// Armored top spine & cooling louver fins.
	mats.trim.addChamferedBox(cx, height-0.02, 0, w*0.82, 0.06, depth*0.54, 0.010)
	for k := -2; k <= 2; k++ {
		mats.chrome.addBox(cx, height+0.014, float64(k)*0.08, w*0.56, 0.012, 0.024)
	}

	// Vertical holographic barrier emitter rails on cabinet flanks.
	for _, side := range []float64{-1, 1} {
		sx := cx + side*(0.5*w+0.006)
		mats.trim.addBox(sx, 0.64, 0, 0.020, 0.72, 0.11)
		mats.chrome.addBox(sx+side*0.008, 0.96, 0, 0.014, 0.06, 0.09)
		mats.chrome.addBox(sx+side*0.008, 0.32, 0, 0.014, 0.06, 0.09)
		mats.reader.addBox(sx+side*0.011, 0.64, 0, 0.006, 0.62, 0.024)
	}

	// Swept overhead scanner arch pylon rising from the cabinet center to the overhead gantry.
	pylonH := archHeight - height - 0.14
	pylonY := height + 0.5*pylonH
	pylonW := w * 0.72
	if isOuter {
		pylonW = w * 0.92
	}
	mats.steel.addChamferedBox(cx, pylonY, 0, pylonW, pylonH+0.08, 0.34, 0.022)
	mats.trim.addBox(cx, pylonY, -0.175, pylonW*0.64, pylonH*0.86, 0.020)
	mats.trim.addBox(cx, pylonY, 0.175, pylonW*0.64, pylonH*0.86, 0.020)
	// Vertical cyan scanner accent strip along pylon inner faces.
	mats.reader.addBox(cx, pylonY, -0.188, pylonW*0.20, pylonH*0.74, 0.008)
	mats.reader.addBox(cx, pylonY, 0.188, pylonW*0.20, pylonH*0.74, 0.008)
}

func msbgBuildCyberHoloBarriers(mats *msbgMaterialSet, leftWallX, rightWallX, laneW, open float64) {
	maxReach := 0.5*laneW - 0.022
	retract := open * (maxReach * 0.92)
	span := maxReach - retract
	if span < 0.020 {
		span = 0.020
	}
	holoY := 0.68
	holoH := 0.62
	holoThick := 0.012

	// Left holographic barrier wing with chamfered upper & lower energy framing bars.
	leftCX := leftWallX + 0.5*span
	mats.barrier.addBox(leftCX, holoY, 0, span, holoH, holoThick)
	mats.barrier.addBox(leftCX-0.01, holoY+0.5*holoH+0.04, 0, span*0.78, 0.08, holoThick*0.85)
	// Glowing energy edge strip along leading edge.
	mats.reader.addBox(leftWallX+span, holoY, 0, 0.012, holoH*0.96, 0.018)
	// Upper/lower projector prong brackets.
	mats.accent.addBox(leftWallX+0.025, holoY+0.5*holoH, 0, 0.05, 0.026, 0.044)
	mats.accent.addBox(leftWallX+0.025, holoY-0.5*holoH, 0, 0.05, 0.026, 0.044)

	// Right holographic barrier wing.
	rightCX := rightWallX - 0.5*span
	mats.barrier.addBox(rightCX, holoY, 0, span, holoH, holoThick)
	mats.barrier.addBox(rightCX+0.01, holoY+0.5*holoH+0.04, 0, span*0.78, 0.08, holoThick*0.85)
	mats.reader.addBox(rightWallX-span, holoY, 0, 0.012, holoH*0.96, 0.018)
	mats.accent.addBox(rightWallX-0.025, holoY+0.5*holoH, 0, 0.05, 0.026, 0.044)
	mats.accent.addBox(rightWallX-0.025, holoY-0.5*holoH, 0, 0.05, 0.026, 0.044)
}

// ============================================================================
// Shared LED Indicator Symbol Helper (Green Arrow / Red Cross)
// ============================================================================

func msbgAddLaneStatusSymbol(mats *msbgMaterialSet, cx, cy, cz, zDir float64, isGreen bool, size float64) {
	// Dark recessed housing bezel behind the LED icon.
	mats.trim.addBox(cx, cy, cz-zDir*0.005, size*1.55, size*1.55, 0.012)
	thick := 0.010
	barW := size * 0.24

	if isGreen {
		// Downward-pointing green entry arrow (stem + chevron arms).
		mats.ledGreen.addBox(cx, cy+size*0.10, cz+zDir*0.003, barW, size*0.72, thick)
		mats.ledGreen.addOrientedBox(msbgVec3{cx - size*0.20, cy - size*0.16, cz + zDir*0.003}, barW, size*0.50, thick, 0, 0, 0.78)
		mats.ledGreen.addOrientedBox(msbgVec3{cx + size*0.20, cy - size*0.16, cz + zDir*0.003}, barW, size*0.50, thick, 0, 0, -0.78)
	} else {
		// Red X stop cross.
		mats.ledRed.addOrientedBox(msbgVec3{cx, cy, cz + zDir*0.003}, barW, size*1.05, thick, 0, 0, 0.785)
		mats.ledRed.addOrientedBox(msbgVec3{cx, cy, cz + zDir*0.003}, barW, size*1.05, thick, 0, 0, -0.785)
	}
}

// ============================================================================
// Geometry Builder & Math Helpers (msbg* prefix)
// ============================================================================

type msbgVec3 struct {
	x, y, z float64
}

func msbgAdd(a, b msbgVec3) msbgVec3 { return msbgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msbgSub(a, b msbgVec3) msbgVec3 { return msbgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msbgScale(a msbgVec3, s float64) msbgVec3 {
	return msbgVec3{a.x * s, a.y * s, a.z * s}
}
func msbgCross(a, b msbgVec3) msbgVec3 {
	return msbgVec3{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x}
}
func msbgUnit(v msbgVec3) msbgVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return msbgVec3{0, 1, 0}
	}
	return msbgVec3{v.x / l, v.y / l, v.z / l}
}

func msbgOrthoBasis(axis msbgVec3) (msbgVec3, msbgVec3, msbgVec3) {
	w := msbgUnit(axis)
	ref := msbgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.9 {
		ref = msbgVec3{1, 0, 0}
	}
	u := msbgUnit(msbgCross(ref, w))
	v := msbgCross(w, u)
	return u, v, w
}

func msbgRotateEuler(v msbgVec3, rx, ry, rz float64) msbgVec3 {
	// Apply X (pitch), then Y (yaw), then Z (roll).
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = msbgVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = msbgVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = msbgVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type msbgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msbgSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msbgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msbgSubmesh) addQuad(p0, p1, p2, p3, n msbgVec3) {
	nu := msbgUnit(n)
	i0 := m.addVertex(p0.x, p0.y, p0.z, nu.x, nu.y, nu.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, nu.x, nu.y, nu.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, nu.x, nu.y, nu.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, nu.x, nu.y, nu.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *msbgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(msbgVec3{cx, cy, cz}, sx, sy, sz, 0, 0, 0)
}

func (m *msbgSubmesh) addOrientedBox(center msbgVec3, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	xform := func(lx, ly, lz float64) msbgVec3 {
		return msbgAdd(center, msbgRotateEuler(msbgVec3{lx, ly, lz}, rx, ry, rz))
	}
	norm := func(nx, ny, nz float64) msbgVec3 {
		return msbgUnit(msbgRotateEuler(msbgVec3{nx, ny, nz}, rx, ry, rz))
	}

	// +Z face
	m.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), norm(0, 0, 1))
	// -Z face
	m.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), norm(0, 0, -1))
	// +X face
	m.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), norm(1, 0, 0))
	// -X face
	m.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), norm(-1, 0, 0))
	// +Y face
	m.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), norm(0, 1, 0))
	// -Y face
	m.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), norm(0, -1, 0))
}

func (m *msbgSubmesh) addChamferedBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.24
	if bevel > maxB {
		bevel = maxB
	}
	if bevel < 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	m.addBox(cx, cy, cz, sx, sy-bevel*2, sz-bevel*2)
	m.addBox(cx, cy, cz, sx-bevel*2, sy, sz-bevel*2)
	m.addBox(cx, cy, cz, sx-bevel*2, sy-bevel*2, sz)
	m.addBox(cx, cy, cz, sx-bevel, sy-bevel, sz-bevel)
}

func (m *msbgSubmesh) addCylinder(p0, p1 msbgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msbgSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := msbgOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msbgAdd(msbgScale(u, ca), msbgScale(v, sa))
		n := msbgUnit(msbgAdd(radial, msbgScale(w, slope)))

		v0 := msbgAdd(p0, msbgScale(radial, r0))
		v1 := msbgAdd(p1, msbgScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := msbgScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := msbgAdd(p0, msbgAdd(msbgScale(u, ca*r0), msbgScale(v, sa*r0)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := msbgAdd(p1, msbgAdd(msbgScale(u, ca*r1), msbgScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// msbgRNG is a deterministic xorshift64* generator for reproducible gate status and rotor variation.
type msbgRNG struct {
	state uint64
}

func msbgNewRNG(seed int64) *msbgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msbgRNG{state: s}
}

func (r *msbgRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msbgRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func msbgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func msbgRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func msbgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshturnstile-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
