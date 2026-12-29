package meshra

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrggStyleGarden  = "garden"
	mrggStyleTipping = "tipping"
	mrggStyleFarm    = "farm"

	mrggDefaultStyle      = mrggStyleGarden
	mrggDefaultWidth      = 0.36
	mrggDefaultDepth      = 0.36
	mrggDefaultHeight     = 1.25
	mrggDefaultWaterLevel = 0.42
	mrggDefaultSeed       = int64(1)

	mrggMinSpan   = 0.10
	mrggMaxSpan   = 5.00
	mrggMinHeight = 0.25
	mrggMaxHeight = 6.00
)

var MeshraingaugeCommand = &clikit.Command{
	Name:    "meshraingauge",
	Summary: "Generate procedural weather and garden rain-gauge prop GLBs (garden, tipping, farm)",
	Define:  mrggDefine,
}

type mrggOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	WaterLevel float64
	Seed       int64
}

type mrggReport struct {
	Output     string     `json:"output"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Depth      float64    `json:"depth"`
	Height     float64    `json:"height"`
	WaterLevel float64    `json:"waterLevel"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Materials  int        `json:"materials"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mrggResult struct {
	clikit.Result
	mrggReport
}

func mrggDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		waterLevel float64
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrggDefaultStyle, "rain gauge `style`: garden, tipping, or farm")
	fs.Float64Var(&width, "width", mrggDefaultWidth, "overall footprint `width` in meters (0.1..5.0)")
	fs.Float64Var(&depth, "depth", mrggDefaultDepth, "overall footprint `depth` in meters (0.1..5.0)")
	fs.Float64Var(&height, "height", mrggDefaultHeight, "total prop `height` in meters (0.25..6.0)")
	fs.Float64Var(&waterLevel, "water-level", mrggDefaultWaterLevel, "rainfall fill `fraction` inside the measuring cylinder (0..1)")
	fs.Int64Var(&seed, "seed", mrggDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh raingauge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh raingauge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mrggValidStyle(style) {
			return clikit.Usagef("-style must be garden, tipping, or farm, got %q", style)
		}
		if !mrggFiniteInRange(width, mrggMinSpan, mrggMaxSpan) {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %v", mrggMinSpan, mrggMaxSpan, width)
		}
		if !mrggFiniteInRange(depth, mrggMinSpan, mrggMaxSpan) {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %v", mrggMinSpan, mrggMaxSpan, depth)
		}
		if !mrggFiniteInRange(height, mrggMinHeight, mrggMaxHeight) {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", mrggMinHeight, mrggMaxHeight, height)
		}
		if !mrggFiniteInRange(waterLevel, 0, 1) {
			return clikit.Usagef("-water-level must be in [0, 1], got %v", waterLevel)
		}

		opts := mrggOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			WaterLevel: waterLevel,
			Seed:       seed,
		}

		rep, err := mrggWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrggResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshraingauge"},
			mrggReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, water=%.2f, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.WaterLevel, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrggValidStyle(s string) bool {
	switch s {
	case mrggStyleGarden, mrggStyleTipping, mrggStyleFarm:
		return true
	default:
		return false
	}
}

func mrggFiniteInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

// ---------------------------------------------------------------------------
// Deterministic RNG (SplitMix64)
// ---------------------------------------------------------------------------

type mrggRNG struct {
	state uint64
}

func mrggNewRNG(seed int64) *mrggRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mrggRNG{state: s}
}

func (r *mrggRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrggRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mrggRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Submeshes & PBR Materials
// ---------------------------------------------------------------------------

type mrggSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrggBuffers struct {
	copper   mrggSubmesh // patinated copper funnel, leaf collar, cup base
	steel    mrggSubmesh // brushed stainless-steel collector housing, wind shield, spikes
	brass    mrggSubmesh // burnished brass catch rim, graduation ticks, fittings
	iron     mrggSubmesh // forged black wrought-iron stake, scrolls, straps, bolts
	glass    mrggSubmesh // translucent clear glass measuring cylinder / sight window
	water    mrggSubmesh // translucent blue rainwater column & meniscus
	timber   mrggSubmesh // weathered farmyard timber post, braces, weather cap
	painted  mrggSubmesh // painted-white wooden rainfall scale board
	concrete mrggSubmesh // cast concrete foundation pad for tipping-bucket tripod
}

func mrggSRGBToLinear(r, g, b float64) [3]float32 {
	conv := func(c float64) float32 {
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return [3]float32{conv(r), conv(g), conv(b)}
}

func mrggMaterials() [9]scenemodel.Material {
	copperRGB := mrggSRGBToLinear(0.68, 0.41, 0.27)
	steelRGB := mrggSRGBToLinear(0.76, 0.78, 0.80)
	brassRGB := mrggSRGBToLinear(0.82, 0.65, 0.28)
	ironRGB := mrggSRGBToLinear(0.14, 0.15, 0.17)
	glassRGB := mrggSRGBToLinear(0.86, 0.94, 0.96)
	waterRGB := mrggSRGBToLinear(0.22, 0.56, 0.84)
	timberRGB := mrggSRGBToLinear(0.42, 0.31, 0.21)
	paintedRGB := mrggSRGBToLinear(0.90, 0.89, 0.84)
	concreteRGB := mrggSRGBToLinear(0.58, 0.57, 0.54)

	return [9]scenemodel.Material{
		{
			Name:      "patinated_copper",
			BaseColor: math3d.Vec4{X: copperRGB[0], Y: copperRGB[1], Z: copperRGB[2], W: 1.0},
			Metallic:  0.84,
			Roughness: 0.36,
		},
		{
			Name:      "stainless_steel",
			BaseColor: math3d.Vec4{X: steelRGB[0], Y: steelRGB[1], Z: steelRGB[2], W: 1.0},
			Metallic:  0.90,
			Roughness: 0.28,
		},
		{
			Name:      "burnished_brass",
			BaseColor: math3d.Vec4{X: brassRGB[0], Y: brassRGB[1], Z: brassRGB[2], W: 1.0},
			Metallic:  0.92,
			Roughness: 0.24,
		},
		{
			Name:      "forged_iron",
			BaseColor: math3d.Vec4{X: ironRGB[0], Y: ironRGB[1], Z: ironRGB[2], W: 1.0},
			Metallic:  0.78,
			Roughness: 0.56,
		},
		{
			Name:         "clear_glass",
			BaseColor:    math3d.Vec4{X: glassRGB[0], Y: glassRGB[1], Z: glassRGB[2], W: 0.32},
			Metallic:     0.0,
			Roughness:    0.06,
			Transmission: 0.85,
			IOR:          1.50,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		},
		{
			Name:         "rainwater",
			BaseColor:    math3d.Vec4{X: waterRGB[0], Y: waterRGB[1], Z: waterRGB[2], W: 0.62},
			Metallic:     0.0,
			Roughness:    0.05,
			Transmission: 0.65,
			IOR:          1.33,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		},
		{
			Name:      "weathered_timber",
			BaseColor: math3d.Vec4{X: timberRGB[0], Y: timberRGB[1], Z: timberRGB[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.86,
		},
		{
			Name:      "painted_wood",
			BaseColor: math3d.Vec4{X: paintedRGB[0], Y: paintedRGB[1], Z: paintedRGB[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.74,
		},
		{
			Name:      "concrete_pad",
			BaseColor: math3d.Vec4{X: concreteRGB[0], Y: concreteRGB[1], Z: concreteRGB[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.92,
		},
	}
}

// ---------------------------------------------------------------------------
// Build & GLB Export
// ---------------------------------------------------------------------------

func mrggBuild(opts mrggOptions) (*scenemodel.Built, mrggReport, error) {
	style := opts.Style
	if style == "" {
		style = mrggDefaultStyle
	}
	rng := mrggNewRNG(opts.Seed)
	var bufs mrggBuffers

	switch style {
	case mrggStyleGarden:
		mrggBuildGarden(&bufs, opts, rng)
	case mrggStyleTipping:
		mrggBuildTipping(&bufs, opts, rng)
	case mrggStyleFarm:
		mrggBuildFarm(&bufs, opts, rng)
	default:
		return nil, mrggReport{}, fmt.Errorf("gen mesh raingauge: unknown style %q", style)
	}

	allBufs := []*mrggSubmesh{
		&bufs.copper,
		&bufs.steel,
		&bufs.brass,
		&bufs.iron,
		&bufs.glass,
		&bufs.water,
		&bufs.timber,
		&bufs.painted,
		&bufs.concrete,
	}

	// Ground cleanly at y = 0 and normalize vertical height to opts.Height.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range allBufs {
		for _, v := range b.positions {
			y := float64(v.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY, maxY = 0, opts.Height
	}
	rawH := maxY - minY
	scaleY := 1.0
	if rawH > 1e-6 {
		scaleY = opts.Height / rawH
	}
	shiftY := -minY

	for _, b := range allBufs {
		for i := range b.positions {
			b.positions[i].Y = float32((float64(b.positions[i].Y) + shiftY) * scaleY)
		}
	}

	mats := mrggMaterials()
	parts := make([]scenemodel.Part, 0, len(allBufs))
	for i, b := range allBufs {
		if len(b.positions) == 0 || len(b.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("raingauge")
	if err := root.AddChild(node); err != nil {
		return nil, mrggReport{}, fmt.Errorf("gen mesh raingauge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"raingauge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "raingauge",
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

	rep := mrggReport{
		Style:      style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		WaterLevel: opts.WaterLevel,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  len(parts),
		Submeshes:  len(parts),
		BoundsMin:  mrggCleanVec3(bMin),
		BoundsMax:  mrggCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrggWriteGLB(outPath string, opts mrggOptions) (mrggReport, error) {
	built, rep, err := mrggBuild(opts)
	if err != nil {
		return mrggReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrggReport{}, fmt.Errorf("gen mesh raingauge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrggReport{}, fmt.Errorf("gen mesh raingauge: mkdir: %w", err)
	}
	if err := mrggWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrggReport{}, fmt.Errorf("gen mesh raingauge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrggWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mrgg-*.tmp")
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

func mrggCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		if math.Abs(x) < 1e-7 {
			return 0
		}
		return math.Round(x*1e6) / 1e6
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}

// ---------------------------------------------------------------------------
// Style 1: Garden Copper Rain Gauge on Scrolled Wrought-Iron Stake
// ---------------------------------------------------------------------------

func mrggBuildGarden(bufs *mrggBuffers, opts mrggOptions, rng *mrggRNG) {
	h := opts.Height
	span := math.Min(opts.Width, opts.Depth)
	halfW := opts.Width * 0.5
	rodR := math.Max(0.006, span*0.022)

	// Ground anchor twin-prong fork (y = 0 .. 0.22*h) with H-step bar.
	forkTopY := h * 0.22
	prongSpread := math.Min(halfW*0.58, span*0.24)
	mrggAddCylinder(&bufs.iron, -prongSpread, 0, 0, forkTopY, 0.002, rodR*0.95, 10, true, true)
	mrggAddCylinder(&bufs.iron, prongSpread, 0, 0, forkTopY, 0.002, rodR*0.95, 10, true, true)
	// Horizontal step bar for pushing the stake into garden soil.
	stepY := forkTopY * 0.78
	mrggAddOrientedBox(&bufs.iron,
		mrggV(-prongSpread*1.12, stepY, 0),
		mrggV(prongSpread*1.12, stepY, 0),
		rodR*1.9, rodR*1.6)
	// Diagonal Y-shoulders merging prongs into central wrought-iron shaft.
	shaftBaseY := h * 0.27
	mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{
		mrggV(-prongSpread, forkTopY, 0),
		mrggV(-prongSpread*0.55, (forkTopY+shaftBaseY)*0.52, 0),
		mrggV(0, shaftBaseY, 0),
	}, rodR*0.92, 10)
	mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{
		mrggV(prongSpread, forkTopY, 0),
		mrggV(prongSpread*0.55, (forkTopY+shaftBaseY)*0.52, 0),
		mrggV(0, shaftBaseY, 0),
	}, rodR*0.92, 10)

	// Main vertical wrought-iron stem rising to the cradle base and offset slightly behind the cylinder.
	glassCenterZ := span * 0.05
	stakeZ := -span * 0.14
	cradleBotY := h * 0.54
	cradleTopY := h * 0.84
	glassOuterR := span * 0.125
	glassWall := math.Max(0.004, glassOuterR*0.12)
	glassInnerR := glassOuterR - glassWall

	// Smooth S-bend from origin at shaftBaseY back to stakeZ, then up to crest.
	crestY := h * 0.96
	mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{
		mrggV(0, shaftBaseY, 0),
		mrggV(0, shaftBaseY+(cradleBotY-shaftBaseY)*0.25, stakeZ*0.45),
		mrggV(0, shaftBaseY+(cradleBotY-shaftBaseY)*0.55, stakeZ),
		mrggV(0, cradleBotY, stakeZ),
		mrggV(0, cradleTopY, stakeZ),
		mrggV(0, crestY, stakeZ*0.85),
	}, rodR, 12)

	// Decorative wrought-iron collar ring & brass rivet at shaft junction.
	mrggAddTorus(&bufs.iron, mrggV(0, shaftBaseY, 0), rodR*1.55, rodR*0.55, 16, 8)
	mrggAddSphere(&bufs.brass, mrggV(0, shaftBaseY, rodR*1.7), rodR*0.55, 10, 8)

	// Symmetrical ornate C-scroll & S-scroll volutes flanking the glass cylinder.
	scrollAmp := math.Min(halfW*0.86, span*0.40)
	scrollCurl := rng.rangeF(0.94, 1.06)
	for _, side := range []float64{-1, 1} {
		// Lower S-scroll from main stem out and up to lower cradle ring.
		lowScroll := make([]mrggVec3, 0, 15)
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			ang := t * math.Pi * 1.65
			x := side * (scrollAmp*0.35 + scrollAmp*0.52*math.Sin(t*math.Pi) + scrollAmp*0.16*math.Cos(ang)*scrollCurl)
			y := cradleBotY - h*0.18 + t*h*0.24 + h*0.025*math.Sin(ang)
			z := stakeZ*(1-t) + glassCenterZ*t
			lowScroll = append(lowScroll, mrggV(x, y, z))
		}
		mrggAddTubeAlongPath(&bufs.iron, lowScroll, rodR*0.72, 10)
		mrggAddSphere(&bufs.copper, lowScroll[len(lowScroll)-1], rodR*1.15, 10, 8)

		// Upper C-scroll framing the cylinder and curling inward near the funnel.
		hiScroll := make([]mrggVec3, 0, 17)
		for i := 0; i <= 16; i++ {
			t := float64(i) / 16.0
			x := side * (glassOuterR + rodR*1.2 + scrollAmp*0.58*math.Sin(t*math.Pi)*scrollCurl)
			y := cradleBotY + (cradleTopY-cradleBotY)*t + h*0.02*math.Sin(t*math.Pi*2)
			z := glassCenterZ + (stakeZ-glassCenterZ)*0.25*math.Cos(t*math.Pi)
			hiScroll = append(hiScroll, mrggV(x, y, z))
		}
		mrggAddTubeAlongPath(&bufs.iron, hiScroll, rodR*0.68, 10)

		// Decorative volute spiral curl at top of each scroll.
		curlPts := make([]mrggVec3, 0, 13)
		cx := side * (glassOuterR + scrollAmp*0.36)
		cy := cradleTopY + h*0.03
		for i := 0; i <= 12; i++ {
			t := float64(i) / 12.0
			ang := t * math.Pi * 2.1
			rad := scrollAmp * 0.16 * (1.0 - 0.65*t)
			curlPts = append(curlPts, mrggV(cx+side*rad*math.Cos(ang), cy+rad*math.Sin(ang), glassCenterZ))
		}
		mrggAddTubeAlongPath(&bufs.iron, curlPts, rodR*0.52, 8)
		mrggAddSphere(&bufs.brass, curlPts[len(curlPts)-1], rodR*0.85, 8, 6)
	}

	// Forged-iron upper and lower cradle rings + connector arms to stake.
	for _, cy := range []float64{cradleBotY + h*0.02, cradleTopY - h*0.02} {
		mrggAddTorus(&bufs.iron, mrggV(0, cy, glassCenterZ), glassOuterR+rodR*0.95, rodR*0.72, 24, 10)
		mrggAddOrientedBox(&bufs.iron,
			mrggV(0, cy, stakeZ),
			mrggV(0, cy, glassCenterZ-(glassOuterR+rodR*0.5)),
			rodR*1.6, rodR*1.3)
		// Decorative brass rivets on front and sides of ring.
		mrggAddSphere(&bufs.brass, mrggV(0, cy, glassCenterZ+glassOuterR+rodR*1.4), rodR*0.55, 8, 6)
	}

	// Decorative copper teardrop finial on top of the iron crest.
	mrggAddCylinder(&bufs.copper, 0, crestY, stakeZ*0.85, crestY+h*0.04, rodR*1.8, 0.001, 14, true, true)
	mrggAddSphere(&bufs.copper, mrggV(0, crestY, stakeZ*0.85), rodR*1.85, 14, 10)

	// Lower patinated copper cup base cradling the bottom of the glass cylinder.
	cupH := h * 0.055
	mrggAddCylinder(&bufs.copper, 0, cradleBotY-cupH*0.35, glassCenterZ, cradleBotY+cupH*0.65, glassOuterR*0.78, glassOuterR*1.14, 24, true, true)
	mrggAddTorus(&bufs.brass, mrggV(0, cradleBotY+cupH*0.65, glassCenterZ), glassOuterR*1.12, rodR*0.48, 24, 8)
	// Hanging copper acorn finial beneath the cup.
	mrggAddSphere(&bufs.copper, mrggV(0, cradleBotY-cupH*0.65, glassCenterZ), glassOuterR*0.36, 12, 10)
	mrggAddCylinder(&bufs.copper, 0, cradleBotY-cupH*1.15, glassCenterZ, cradleBotY-cupH*0.65, 0.002, glassOuterR*0.26, 12, true, true)

	// Decorative copper leaf-scroll collar around upper cradle ring.
	leafCount := 6
	leafBaseY := cradleTopY - h*0.025
	for i := 0; i < leafCount; i++ {
		ang := float64(i)*(2*math.Pi/float64(leafCount)) + rng.rangeF(-0.08, 0.08)
		leafLen := span * rng.rangeF(0.16, 0.20)
		leafW := span * 0.068
		mrggAddLeaf(&bufs.copper,
			mrggV(math.Cos(ang)*(glassOuterR+rodR*0.8), leafBaseY, glassCenterZ+math.Sin(ang)*(glassOuterR+rodR*0.8)),
			ang, leafLen, leafW, h*0.045)
	}

	// Clear glass graduated measuring cylinder (hollow thick-walled tube + solid glass base).
	glassBotY := cradleBotY + cupH*0.35
	glassTopY := cradleTopY + h*0.03
	mrggAddHollowTube(&bufs.glass, 0, glassBotY, glassCenterZ, glassTopY, glassInnerR, glassOuterR, glassInnerR, glassOuterR, 28)
	mrggAddCylinder(&bufs.glass, 0, glassBotY, glassCenterZ, glassBotY+glassWall*1.4, glassInnerR, glassInnerR, 24, true, true)
	mrggAddTorus(&bufs.glass, mrggV(0, glassTopY, glassCenterZ), (glassInnerR+glassOuterR)*0.5, glassWall*0.62, 24, 8)

	// Burnished brass graduated measurement strip & tick bars along front of glass cylinder.
	scaleZ := glassCenterZ + glassOuterR + 0.002
	scaleBotY := glassBotY + (glassTopY-glassBotY)*0.08
	scaleTopY := glassTopY - (glassTopY-glassBotY)*0.08
	mrggAddOrientedBox(&bufs.brass, mrggV(0, scaleBotY, scaleZ), mrggV(0, scaleTopY, scaleZ), 0.004, 0.002)
	const tickCount = 10
	for i := 0; i <= tickCount; i++ {
		t := float64(i) / float64(tickCount)
		ty := scaleBotY + t*(scaleTopY-scaleBotY)
		tickW := glassOuterR * 0.42
		if i%2 == 0 {
			tickW = glassOuterR * 0.72
		}
		mrggAddOrientedBox(&bufs.brass,
			mrggV(-tickW*0.5, ty, scaleZ+0.001),
			mrggV(tickW*0.5, ty, scaleZ+0.001),
			0.0025, 0.0025)
	}

	// Translucent blue rainwater column inside glass cylinder.
	if opts.WaterLevel > 0.005 {
		waterBotY := glassBotY + glassWall*1.5
		maxWaterH := (glassTopY - waterBotY) * 0.90
		waterH := maxWaterH * opts.WaterLevel
		waterR := glassInnerR * 0.94
		mrggAddCylinder(&bufs.water, 0, waterBotY, glassCenterZ, waterBotY+waterH, waterR, waterR, 24, true, true)
		// Concave meniscus ring at top of rainwater column.
		mrggAddTorus(&bufs.water, mrggV(0, waterBotY+waterH, glassCenterZ), waterR*0.92, waterR*0.09, 24, 8)
	}

	// Flared patinated copper collection funnel mounted on top of glass cylinder.
	funnelNeckBot := glassTopY - h*0.015
	funnelNeckTop := glassTopY + h*0.03
	funnelRimY := h * 1.00
	funnelRimR := math.Min(halfW*0.62, span*0.30)
	funnelWall := math.Max(0.004, span*0.012)
	// Neck sleeve fitting over glass lip.
	mrggAddHollowTube(&bufs.copper, 0, funnelNeckBot, glassCenterZ, funnelNeckTop,
		glassOuterR*0.96, glassOuterR*1.12, glassOuterR*0.96, glassOuterR*1.12, 28)
	// Flared conical catchment bell.
	mrggAddHollowTube(&bufs.copper, 0, funnelNeckTop, glassCenterZ, funnelRimY-funnelWall,
		glassInnerR*0.88, glassOuterR*1.12, funnelRimR-funnelWall, funnelRimR, 32)
	// Rolled copper outer lip & beveled burnished brass inner catch rim.
	mrggAddTorus(&bufs.copper, mrggV(0, funnelRimY-funnelWall*0.5, glassCenterZ), funnelRimR, funnelWall*0.85, 32, 10)
	mrggAddTorus(&bufs.brass, mrggV(0, funnelRimY, glassCenterZ), funnelRimR-funnelWall*0.6, funnelWall*0.55, 32, 8)
}

// ---------------------------------------------------------------------------
// Style 2: Meteorological Tipping-Bucket Weather Gauge on Leveling Tripod
// ---------------------------------------------------------------------------

func mrggBuildTipping(bufs *mrggBuffers, opts mrggOptions, rng *mrggRNG) {
	h := opts.Height
	span := math.Min(opts.Width, opts.Depth)
	padW := opts.Width
	padD := opts.Depth

	// 1. Concrete foundation pad with chamfered upper bevel (y = 0 .. 0.08*h).
	padH := h * 0.08
	mrggAddBox(&bufs.concrete, mrggV(0, padH*0.42, 0), mrggV(padW*0.96, padH*0.84, padD*0.96))
	mrggAddBox(&bufs.concrete, mrggV(0, padH*0.92, 0), mrggV(padW*0.90, padH*0.16, padD*0.90))

	// 2. Three-legged anchored leveling tripod rising from pad to gauge mounting flange.
	flangeY := h * 0.44
	legSpreadR := span * 0.36
	flangeR := span * 0.25
	legR := math.Max(0.008, span*0.028)
	braceY := padH + (flangeY-padH)*0.48
	braceR := legSpreadR*0.52 + flangeR*0.48

	var bracePts [3]mrggVec3
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := mrggV(ca*legSpreadR, padH, sa*legSpreadR)
		top := mrggV(ca*flangeR*0.86, flangeY-h*0.02, sa*flangeR*0.86)
		bracePts[i] = mrggV(ca*braceR*0.92, braceY, sa*braceR*0.92)

		// Steel anchor baseplate & 2 hex anchor bolts per foot.
		mrggAddCylinder(&bufs.iron, foot.X, padH, foot.Z, padH+h*0.014, legR*2.4, legR*2.2, 8, true, true)
		for _, bSide := range []float64{-1, 1} {
			bx := foot.X - sa*bSide*legR*1.45
			bz := foot.Z + ca*bSide*legR*1.45
			mrggAddCylinder(&bufs.brass, bx, padH+h*0.014, bz, padH+h*0.028, legR*0.45, legR*0.45, 6, true, true)
		}

		// Splayed tripod leg tube.
		mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{foot, top}, legR, 12)

		// Threaded leveling screw + knurled brass nut under the flange.
		mrggAddCylinder(&bufs.steel, top.X, top.Y-h*0.02, top.Z, flangeY+h*0.012, legR*0.55, legR*0.55, 10, true, true)
		mrggAddCylinder(&bufs.brass, top.X, flangeY-h*0.022, top.Z, flangeY-h*0.006, legR*1.15, legR*1.15, 12, true, true)
	}
	// Triangular horizontal cross-strut ring stiffening the tripod.
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{bracePts[i], bracePts[j]}, legR*0.62, 10)
	}

	// Central leveling mounting flange plate.
	mrggAddCylinder(&bufs.iron, 0, flangeY-h*0.014, 0, flangeY+h*0.014, flangeR*1.04, flangeR*1.04, 24, true, true)

	// 3. Telemetry cable conduit & weatherproof junction box on concrete pad.
	jboxPos := mrggV(padW*0.30, padH+h*0.045, padD*0.26)
	mrggAddBox(&bufs.iron, jboxPos, mrggV(span*0.16, h*0.09, span*0.14))
	mrggAddBox(&bufs.steel, mrggV(jboxPos.X, jboxPos.Y+h*0.047, jboxPos.Z), mrggV(span*0.17, h*0.012, span*0.15))
	conduitPts := []mrggVec3{
		mrggV(flangeR*0.28, flangeY, flangeR*0.20),
		mrggV(flangeR*0.42, flangeY-h*0.07, flangeR*0.32),
		mrggV(jboxPos.X*0.86, braceY, jboxPos.Z*0.86),
		mrggV(jboxPos.X, padH+h*0.14, jboxPos.Z),
		mrggV(jboxPos.X, padH+h*0.085, jboxPos.Z),
	}
	mrggAddTubeAlongPath(&bufs.steel, conduitPts, legR*0.52, 10)
	// Brass cable glands at flange & junction box.
	mrggAddCylinder(&bufs.brass, flangeR*0.28, flangeY-h*0.03, flangeR*0.20, flangeY, legR*0.78, legR*0.78, 10, true, true)
	mrggAddCylinder(&bufs.brass, jboxPos.X, padH+h*0.09, jboxPos.Z, padH+h*0.115, legR*0.78, legR*0.78, 10, true, true)

	// 4. Brushed stainless-steel tipping-bucket cylinder housing.
	bodyBotY := flangeY + h*0.014
	bodyTopY := h * 0.90
	bodyR := span * 0.22
	bodyWall := math.Max(0.005, bodyR*0.09)
	mrggAddHollowTube(&bufs.steel, 0, bodyBotY, 0, bodyTopY, bodyR-bodyWall, bodyR, bodyR-bodyWall, bodyR, 32)
	// Solid lower floor inside housing.
	mrggAddCylinder(&bufs.steel, 0, bodyBotY, 0, bodyBotY+h*0.025, bodyR-bodyWall*0.5, bodyR-bodyWall*0.5, 28, true, true)
	// Rolled reinforcement seam ribs around outer cylinder.
	for _, frac := range []float64{0.18, 0.56, 0.88} {
		ry := bodyBotY + (bodyTopY-bodyBotY)*frac
		mrggAddTorus(&bufs.steel, mrggV(0, ry, 0), bodyR+bodyWall*0.25, bodyWall*0.45, 32, 8)
	}

	// Side service/inspection hatch with latch + bubble-level sight window.
	hatchY := bodyBotY + (bodyTopY-bodyBotY)*0.36
	mrggAddBox(&bufs.steel, mrggV(0, hatchY, bodyR*0.97), mrggV(bodyR*0.62, (bodyTopY-bodyBotY)*0.30, bodyWall*1.6))
	mrggAddBox(&bufs.brass, mrggV(bodyR*0.24, hatchY, bodyR*1.04), mrggV(bodyR*0.09, bodyR*0.18, bodyWall*1.2))
	// Small sight-glass calibration window on the front-left of housing.
	winY := bodyBotY + (bodyTopY-bodyBotY)*0.72
	mrggAddTorus(&bufs.brass, mrggV(0, winY, bodyR*1.01), bodyR*0.14, bodyWall*0.5, 16, 8)
	mrggAddCylinder(&bufs.glass, 0, winY-bodyR*0.12, bodyR*0.99, winY+bodyR*0.12, bodyR*0.11, bodyR*0.11, 14, true, true)

	// Dual brass drainage spouts near base of cylinder.
	for _, side := range []float64{-1, 1} {
		mrggAddTubeAlongPath(&bufs.brass, []mrggVec3{
			mrggV(side*bodyR*0.92, bodyBotY+h*0.03, 0),
			mrggV(side*(bodyR+span*0.045), bodyBotY+h*0.022, 0),
		}, legR*0.45, 8)
	}

	// Internal funnel throat & optional rainwater meniscus inside the collector.
	funnelBotY := bodyTopY - h*0.16
	mrggAddHollowTube(&bufs.steel, 0, funnelBotY, 0, bodyTopY-h*0.01,
		bodyR*0.16, bodyR*0.20, bodyR-bodyWall*1.1, bodyR-bodyWall*0.6, 28)
	if opts.WaterLevel > 0.005 {
		wY := funnelBotY + (bodyTopY-funnelBotY)*0.20 + (bodyTopY-funnelBotY)*0.55*opts.WaterLevel
		t := (wY - funnelBotY) / (bodyTopY - funnelBotY)
		wR := bodyR*0.18 + t*(bodyR-bodyWall*1.4-bodyR*0.18)
		mrggAddCylinder(&bufs.water, 0, wY-h*0.015, 0, wY, wR*0.86, wR, 24, true, true)
	}

	// 5. Beveled burnished brass catch rim & stainless-steel bird-guard spikes.
	rimTopY := h * 0.945
	mrggAddHollowTube(&bufs.brass, 0, bodyTopY-h*0.012, 0, rimTopY,
		bodyR-bodyWall*1.15, bodyR+bodyWall*0.35, bodyR-bodyWall*0.35, bodyR+bodyWall*0.05, 32)

	spikeCount := 14
	if rng.float64() > 0.5 {
		spikeCount = 16
	}
	spikeBaseY := bodyTopY - h*0.015
	spikeTopY := h * 1.00
	spikeR := math.Max(0.002, span*0.006)
	for i := 0; i < spikeCount; i++ {
		ang := float64(i) * (2 * math.Pi / float64(spikeCount))
		outLean := bodyR*0.22 + rng.rangeF(-0.004, 0.004)
		p0 := mrggV(math.Cos(ang)*(bodyR+bodyWall*0.3), spikeBaseY, math.Sin(ang)*(bodyR+bodyWall*0.3))
		p1 := mrggV(math.Cos(ang)*(bodyR+outLean), spikeTopY, math.Sin(ang)*(bodyR+outLean))
		mrggAddTubeAlongPath(&bufs.steel, []mrggVec3{p0, p1}, spikeR, 6)
	}

	// 6. Wind-shield Alter ring: outer support hoop, 4 radial arms, and 16 louvered baffle slats.
	shieldR := math.Min(span*0.47, bodyR*2.05)
	shieldY := bodyTopY - h*0.04
	mrggAddTorus(&bufs.iron, mrggV(0, shieldY, 0), shieldR, legR*0.48, 36, 8)
	// Four radial support arms from lower housing collar up to the Alter ring.
	armAttachY := bodyBotY + (bodyTopY-bodyBotY)*0.58
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		mrggAddTubeAlongPath(&bufs.iron, []mrggVec3{
			mrggV(ca*bodyR, armAttachY, sa*bodyR),
			mrggV(ca*shieldR*0.92, armAttachY+(shieldY-armAttachY)*0.45, sa*shieldR*0.92),
			mrggV(ca*shieldR, shieldY, sa*shieldR),
		}, legR*0.45, 8)
	}
	// Hinged louvered Alter-shield slats hung around the ring.
	slatCount := 16
	slatLen := h * 0.16
	slatW := (2 * math.Pi * shieldR / float64(slatCount)) * 0.68
	slatThick := math.Max(0.003, span*0.010)
	for i := 0; i < slatCount; i++ {
		ang := float64(i) * (2 * math.Pi / float64(slatCount))
		ca, sa := math.Cos(ang), math.Sin(ang)
		pTop := mrggV(ca*shieldR, shieldY+h*0.01, sa*shieldR)
		pBot := mrggV(ca*(shieldR*0.92), shieldY-slatLen, sa*(shieldR*0.92))
		mrggAddOrientedBox(&bufs.steel, pBot, pTop, slatW, slatThick)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Rustic Homestead Wooden Farmyard Rainfall Measuring Post
// ---------------------------------------------------------------------------

func mrggBuildFarm(bufs *mrggBuffers, opts mrggOptions, rng *mrggRNG) {
	h := opts.Height
	span := math.Min(opts.Width, opts.Depth)
	postW := math.Max(0.06, span*0.26)
	postD := math.Max(0.06, span*0.26)

	// 1. Weathered timber cross-foot base & knee braces grounded at y = 0.
	footH := h * 0.045
	footSpanX := opts.Width * 0.92
	footSpanZ := opts.Depth * 0.92
	mrggAddBox(&bufs.timber, mrggV(0, footH*0.5, 0), mrggV(footSpanX, footH, postD*0.95))
	mrggAddBox(&bufs.timber, mrggV(0, footH*0.5, 0), mrggV(postW*0.95, footH, footSpanZ))

	// Main vertical weathered timber post.
	postTopY := h * 0.93
	mrggAddBox(&bufs.timber, mrggV(0, postTopY*0.5, -postD*0.18), mrggV(postW, postTopY, postD))

	// Four angled wooden knee braces from cross-foot up to post.
	braceTopY := h * 0.24
	braceThick := postW * 0.36
	postCenterZ := -postD * 0.18
	for _, dir := range [][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		bx := dir[0] * footSpanX * 0.36
		bz := postCenterZ + dir[1]*footSpanZ*0.36
		tx := dir[0] * postW * 0.42
		tz := postCenterZ + dir[1]*postD*0.42
		mrggAddOrientedBox(&bufs.timber, mrggV(bx, footH*0.85, bz), mrggV(tx, braceTopY, tz), braceThick, braceThick)
	}

	// Sloped overhanging timber weather cap (miniature pitched rooflet on top of the post).
	capW := postW * 1.65
	capD := postD * 1.70
	capThick := h * 0.024
	roofPeakY := h * 1.00
	roofEaveY := postTopY + h*0.012
	// Left & right pitched roof planks.
	mrggAddOrientedBox(&bufs.timber,
		mrggV(-capW*0.52, roofEaveY, postCenterZ+postD*0.08),
		mrggV(0.002, roofPeakY, postCenterZ+postD*0.08),
		capD, capThick)
	mrggAddOrientedBox(&bufs.timber,
		mrggV(capW*0.52, roofEaveY, postCenterZ+postD*0.08),
		mrggV(-0.002, roofPeakY, postCenterZ+postD*0.08),
		capD, capThick)
	// Ridge cap beam.
	mrggAddBox(&bufs.timber, mrggV(0, roofPeakY-capThick*0.2, postCenterZ+postD*0.08), mrggV(capThick*1.2, capThick*1.1, capD*1.02))

	// 2. Graduated painted-white wooden rainfall scale board mounted on the front face of the post.
	boardBotY := h * 0.38
	boardTopY := h * 0.86
	boardH := boardTopY - boardBotY
	boardW := math.Max(postW*1.45, span*0.42)
	boardThick := math.Max(0.014, postD*0.22)
	boardZ := postCenterZ + postD*0.5 + boardThick*0.5
	mrggAddBox(&bufs.painted, mrggV(0, (boardBotY+boardTopY)*0.5, boardZ), mrggV(boardW, boardH, boardThick))

	// Decorative dark forged-iron corner bolts fixing the scale board to the post.
	boltR := math.Max(0.004, postW*0.065)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{boardBotY + boardH*0.06, boardTopY - boardH*0.06} {
			mrggAddCylinder(&bufs.iron, sx*boardW*0.38, sy, boardZ+boardThick*0.5, sy+0.001, boltR, boltR, 6, true, true)
			mrggAddSphere(&bufs.iron, mrggV(sx*boardW*0.38, sy, boardZ+boardThick*0.52), boltR*1.1, 8, 6)
		}
	}

	// Raised horizontal graduation tick marks along left and right edges of the painted scale board.
	tubeOuterR := math.Max(0.018, span*0.095)
	tubeWall := math.Max(0.0035, tubeOuterR*0.13)
	tubeInnerR := tubeOuterR - tubeWall
	tubeZ := boardZ + boardThick*0.5 + tubeOuterR*1.18

	tickMinY := boardBotY + boardH*0.12
	tickMaxY := boardTopY - boardH*0.18
	const farmTicks = 12
	for i := 0; i <= farmTicks; i++ {
		t := float64(i) / float64(farmTicks)
		ty := tickMinY + t*(tickMaxY-tickMinY)
		major := i%3 == 0
		tickLen := boardW * 0.12
		tickH := 0.0035
		if major {
			tickLen = boardW * 0.22
			tickH = 0.0055
		}
		for _, side := range []float64{-1, 1} {
			xOuter := side * (boardW * 0.46)
			xInner := side * (boardW*0.46 - tickLen)
			mrggAddOrientedBox(&bufs.iron,
				mrggV(xInner, ty, boardZ+boardThick*0.52),
				mrggV(xOuter, ty, boardZ+boardThick*0.52),
				tickH, 0.003)
		}
	}

	// 3. Clear glass measuring tube, forged-iron U-straps, and lower catch-cup rest.
	tubeBotY := boardBotY + boardH*0.10
	tubeTopY := boardTopY - boardH*0.14
	mrggAddHollowTube(&bufs.glass, 0, tubeBotY, tubeZ, tubeTopY, tubeInnerR, tubeOuterR, tubeInnerR, tubeOuterR, 24)
	mrggAddCylinder(&bufs.glass, 0, tubeBotY, tubeZ, tubeBotY+tubeWall*1.5, tubeInnerR, tubeInnerR, 20, true, true)
	mrggAddTorus(&bufs.glass, mrggV(0, tubeTopY, tubeZ), (tubeInnerR+tubeOuterR)*0.5, tubeWall*0.6, 24, 8)

	// Lower forged-iron cup rest & timber shelf cleat supporting the bottom of the glass tube.
	mrggAddBox(&bufs.timber, mrggV(0, tubeBotY-h*0.022, (boardZ+tubeZ)*0.5), mrggV(boardW*0.62, h*0.028, tubeOuterR*2.4))
	mrggAddCylinder(&bufs.iron, 0, tubeBotY-h*0.008, tubeZ, tubeBotY+h*0.022, tubeOuterR*1.12, tubeOuterR*1.16, 20, true, true)

	// Two forged-iron U-strap clamps securing the glass tube to the scale board.
	strapThick := math.Max(0.004, tubeOuterR*0.14)
	for _, frac := range []float64{0.28, 0.72} {
		sy := tubeBotY + (tubeTopY-tubeBotY)*frac + rng.rangeF(-0.004, 0.004)
		mrggAddTorus(&bufs.iron, mrggV(0, sy, tubeZ), tubeOuterR+strapThick*0.55, strapThick*0.6, 24, 8)
		for _, side := range []float64{-1, 1} {
			mrggAddOrientedBox(&bufs.iron,
				mrggV(side*(tubeOuterR+strapThick*0.4), sy, boardZ+boardThick*0.5),
				mrggV(side*(tubeOuterR+strapThick*0.4), sy, tubeZ),
				strapThick*1.6, strapThick*0.9)
			mrggAddSphere(&bufs.brass, mrggV(side*(tubeOuterR+strapThick*1.4), sy, boardZ+boardThick*0.55), boltR*0.9, 8, 6)
		}
	}

	// Translucent blue rainwater inside glass tube.
	if opts.WaterLevel > 0.005 {
		wBot := tubeBotY + tubeWall*1.6
		wMaxH := (tubeTopY - wBot) * 0.90
		wH := wMaxH * opts.WaterLevel
		wR := tubeInnerR * 0.93
		mrggAddCylinder(&bufs.water, 0, wBot, tubeZ, wBot+wH, wR, wR, 20, true, true)
		mrggAddTorus(&bufs.water, mrggV(0, wBot+wH, tubeZ), wR*0.90, wR*0.09, 20, 8)
	}

	// 4. Metal funnel trough mounted above the glass tube.
	funnelBotY := tubeTopY - h*0.008
	funnelNeckY := tubeTopY + h*0.022
	funnelTopY := boardTopY + h*0.025
	funnelRimR := math.Min(boardW*0.46, tubeOuterR*2.05)
	funnelWall := math.Max(0.004, tubeOuterR*0.12)
	// Galvanized steel funnel cone & neck.
	mrggAddHollowTube(&bufs.steel, 0, funnelBotY, tubeZ, funnelNeckY,
		tubeInnerR*0.85, tubeOuterR*1.08, tubeInnerR*0.85, tubeOuterR*1.08, 24)
	mrggAddHollowTube(&bufs.steel, 0, funnelNeckY, tubeZ, funnelTopY,
		tubeInnerR*0.85, tubeOuterR*1.08, funnelRimR-funnelWall, funnelRimR, 28)
	// Rolled copper/brass top rim & rear mounting bracket to scale board.
	mrggAddTorus(&bufs.copper, mrggV(0, funnelTopY, tubeZ), funnelRimR, funnelWall*0.85, 28, 8)
	mrggAddOrientedBox(&bufs.iron,
		mrggV(0, funnelTopY-h*0.02, boardZ+boardThick*0.45),
		mrggV(0, funnelTopY-h*0.02, tubeZ-funnelRimR*0.72),
		postW*0.35, strapThick*1.5)
}

// ---------------------------------------------------------------------------
// 3D Vector Math & Procedural Geometry Primitives
// ---------------------------------------------------------------------------

type mrggVec3 struct {
	X, Y, Z float64
}

func mrggV(x, y, z float64) mrggVec3 { return mrggVec3{X: x, Y: y, Z: z} }

func (a mrggVec3) add(b mrggVec3) mrggVec3 { return mrggVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a mrggVec3) sub(b mrggVec3) mrggVec3 { return mrggVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a mrggVec3) mul(s float64) mrggVec3  { return mrggVec3{a.X * s, a.Y * s, a.Z * s} }
func (a mrggVec3) dot(b mrggVec3) float64  { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a mrggVec3) cross(b mrggVec3) mrggVec3 {
	return mrggVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func (a mrggVec3) length() float64 { return math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z) }
func (a mrggVec3) norm() mrggVec3 {
	l := a.length()
	if l < 1e-12 {
		return mrggVec3{0, 1, 0}
	}
	return a.mul(1.0 / l)
}

func (s *mrggSubmesh) addVert(p, n mrggVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrggSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrggSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mrggAddBox(s *mrggSubmesh, center, size mrggVec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	faces := []struct {
		n mrggVec3
		v [4]mrggVec3
	}{
		{mrggV(0, 0, 1), [4]mrggVec3{mrggV(-hx, -hy, hz), mrggV(hx, -hy, hz), mrggV(hx, hy, hz), mrggV(-hx, hy, hz)}},
		{mrggV(0, 0, -1), [4]mrggVec3{mrggV(hx, -hy, -hz), mrggV(-hx, -hy, -hz), mrggV(-hx, hy, -hz), mrggV(hx, hy, -hz)}},
		{mrggV(1, 0, 0), [4]mrggVec3{mrggV(hx, -hy, hz), mrggV(hx, -hy, -hz), mrggV(hx, hy, -hz), mrggV(hx, hy, hz)}},
		{mrggV(-1, 0, 0), [4]mrggVec3{mrggV(-hx, -hy, -hz), mrggV(-hx, -hy, hz), mrggV(-hx, hy, hz), mrggV(-hx, hy, -hz)}},
		{mrggV(0, 1, 0), [4]mrggVec3{mrggV(-hx, hy, hz), mrggV(hx, hy, hz), mrggV(hx, hy, -hz), mrggV(-hx, hy, -hz)}},
		{mrggV(0, -1, 0), [4]mrggVec3{mrggV(-hx, -hy, -hz), mrggV(hx, -hy, -hz), mrggV(hx, -hy, hz), mrggV(-hx, -hy, hz)}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVert(center.add(f.v[i]), f.n, uvs[i][0], uvs[i][1])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mrggAddOrientedBox(s *mrggSubmesh, p0, p1 mrggVec3, width, thickness float64) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-8 {
		return
	}
	dir := axis.mul(1.0 / length)
	upRef := mrggV(0, 1, 0)
	if math.Abs(dir.dot(upRef)) > 0.96 {
		upRef = mrggV(0, 0, 1)
	}
	uAxis := dir.cross(upRef).norm()
	vAxis := uAxis.cross(dir).norm()

	center := p0.add(p1).mul(0.5)
	hl := length * 0.5
	hw := width * 0.5
	ht := thickness * 0.5

	corner := func(sl, su, sv float64) mrggVec3 {
		return center.add(dir.mul(sl * hl)).add(uAxis.mul(su * hw)).add(vAxis.mul(sv * ht))
	}

	faces := []struct {
		n mrggVec3
		v [4]mrggVec3
	}{
		{dir, [4]mrggVec3{corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), corner(1, -1, 1)}},
		{dir.mul(-1), [4]mrggVec3{corner(-1, 1, -1), corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1)}},
		{uAxis, [4]mrggVec3{corner(-1, 1, -1), corner(1, 1, -1), corner(1, 1, 1), corner(-1, 1, 1)}},
		{uAxis.mul(-1), [4]mrggVec3{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, -1, 1), corner(1, -1, 1)}},
		{vAxis, [4]mrggVec3{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}},
		{vAxis.mul(-1), [4]mrggVec3{corner(-1, 1, -1), corner(1, 1, -1), corner(1, -1, -1), corner(-1, -1, -1)}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVert(f.v[i], f.n, uvs[i][0], uvs[i][1])
		}
		s.addQuad(idx[0], idx[3], idx[2], idx[1])
	}
}

func mrggAddCylinder(s *mrggSubmesh, cx, y0, cz, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || math.Abs(y1-y0) < 1e-8 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mrggV(ca*nr, ny, sa*nr).norm()
		s.addVert(mrggV(cx+ca*r0, y0, cz+sa*r0), n, u, 0)
		s.addVert(mrggV(cx+ca*r1, y1, cz+sa*r1), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.addQuad(a, b, d, c)
	}

	if capBot && r0 > 1e-6 {
		cIdx := s.addVert(mrggV(cx, y0, cz), mrggV(0, -1, 0), 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mrggV(cx+ca*r0, y0, cz+sa*r0), mrggV(0, -1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := s.addVert(mrggV(cx, y1, cz), mrggV(0, 1, 0), 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVert(mrggV(cx+ca*r1, y1, cz+sa*r1), mrggV(0, 1, 0), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

func mrggAddHollowTube(s *mrggSubmesh, cx, y0, cz, y1, rIn0, rOut0, rIn1, rOut1 float64, segs int) {
	if segs < 3 || math.Abs(y1-y0) < 1e-8 {
		return
	}
	dy := y1 - y0

	// Outer wall (outward normals).
	drOut := rOut0 - rOut1
	slOut := math.Sqrt(dy*dy + drOut*drOut)
	nyOut, nrOut := drOut/slOut, dy/slOut
	outBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mrggV(ca*nrOut, nyOut, sa*nrOut).norm()
		s.addVert(mrggV(cx+ca*rOut0, y0, cz+sa*rOut0), n, u, 0)
		s.addVert(mrggV(cx+ca*rOut1, y1, cz+sa*rOut1), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := outBase + uint32(i*2)
		s.addQuad(a, a+2, a+3, a+1)
	}

	// Inner wall (inward normals).
	drIn := rIn0 - rIn1
	slIn := math.Sqrt(dy*dy + drIn*drIn)
	nyIn, nrIn := -drIn/slIn, -dy/slIn
	inBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mrggV(ca*nrIn, nyIn, sa*nrIn).norm()
		s.addVert(mrggV(cx+ca*rIn0, y0, cz+sa*rIn0), n, u, 0)
		s.addVert(mrggV(cx+ca*rIn1, y1, cz+sa*rIn1), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := inBase + uint32(i*2)
		s.addQuad(a, a+2, a+3, a+1)
	}

	// Top annular rim.
	topBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVert(mrggV(cx+ca*rIn1, y1, cz+sa*rIn1), mrggV(0, 1, 0), u, 0)
		s.addVert(mrggV(cx+ca*rOut1, y1, cz+sa*rOut1), mrggV(0, 1, 0), u, 1)
	}
	for i := 0; i < segs; i++ {
		a := topBase + uint32(i*2)
		s.addQuad(a, a+2, a+3, a+1)
	}

	// Bottom annular rim.
	botBase := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		s.addVert(mrggV(cx+ca*rIn0, y0, cz+sa*rIn0), mrggV(0, -1, 0), u, 0)
		s.addVert(mrggV(cx+ca*rOut0, y0, cz+sa*rOut0), mrggV(0, -1, 0), u, 1)
	}
	for i := 0; i < segs; i++ {
		a := botBase + uint32(i*2)
		s.addQuad(a, a+1, a+3, a+2)
	}
}

func mrggAddTorus(s *mrggSubmesh, center mrggVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 {
		return
	}
	base := uint32(len(s.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mrggV(center.X+r*ct, center.Y+minorR*sp, center.Z+r*st)
			n := mrggV(cp*ct, sp, cp*st).norm()
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			s.addQuad(a, a+1, b+1, b)
		}
	}
}

func mrggAddSphere(s *mrggSubmesh, center mrggVec3, r float64, slices, stacks int) {
	if slices < 3 || stacks < 2 || r <= 0 {
		return
	}
	base := uint32(len(s.positions))
	stride := uint32(slices + 1)
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mrggV(sp*ct, cp, sp*st).norm()
			p := center.add(n.mul(r))
			s.addVert(p, n, u, v)
		}
	}
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			s.addQuad(a, a+1, b+1, b)
		}
	}
}

func mrggAddTubeAlongPath(s *mrggSubmesh, pts []mrggVec3, radius float64, segs int) {
	if len(pts) < 2 || segs < 3 || radius <= 0 {
		return
	}
	nPts := len(pts)
	tangents := make([]mrggVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mrggVec3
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

	// Parallel-transport frame along the polyline to avoid twist artifacts.
	normals := make([]mrggVec3, nPts)
	ref := mrggV(0, 1, 0)
	if math.Abs(tangents[0].dot(ref)) > 0.92 {
		ref = mrggV(1, 0, 0)
	}
	normals[0] = tangents[0].cross(ref).norm()
	for i := 1; i < nPts; i++ {
		prev := normals[i-1]
		t := tangents[i]
		proj := prev.sub(t.mul(prev.dot(t)))
		if proj.length() < 1e-6 {
			r2 := mrggV(0, 1, 0)
			if math.Abs(t.dot(r2)) > 0.92 {
				r2 = mrggV(1, 0, 0)
			}
			normals[i] = t.cross(r2).norm()
		} else {
			normals[i] = proj.norm()
		}
	}

	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for i := 0; i < nPts; i++ {
		v := float64(i) / float64(nPts-1)
		nrm := normals[i]
		bin := tangents[i].cross(nrm).norm()
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := nrm.mul(ca).add(bin.mul(sa)).norm()
			p := pts[i].add(radial.mul(radius))
			s.addVert(p, radial, u, v)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			s.addQuad(a, a+1, b+1, b)
		}
	}

	// End caps.
	capEnd := func(idx int, flip bool) {
		nCap := tangents[idx]
		if flip {
			nCap = nCap.mul(-1)
		}
		cIdx := s.addVert(pts[idx], nCap, 0.5, 0.5)
		nrm := normals[idx]
		bin := tangents[idx].cross(nrm).norm()
		ringBase := uint32(len(s.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) * (2 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := nrm.mul(ca).add(bin.mul(sa))
			s.addVert(pts[idx].add(radial.mul(radius)), nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			if flip {
				s.addTri(cIdx, ringBase+uint32(j+1), ringBase+uint32(j))
			} else {
				s.addTri(cIdx, ringBase+uint32(j), ringBase+uint32(j+1))
			}
		}
	}
	capEnd(0, true)
	capEnd(nPts-1, false)
}

func mrggAddLeaf(s *mrggSubmesh, root mrggVec3, yaw, length, width, archH float64) {
	// Thickened curved botanical copper leaf with central midrib ridge.
	dir := mrggV(math.Cos(yaw), 0, math.Sin(yaw))
	side := mrggV(-math.Sin(yaw), 0, math.Cos(yaw))
	up := mrggV(0, 1, 0)
	const steps = 6
	thick := math.Max(0.002, width*0.08)

	var topL, topM, topR, botL, botM, botR []uint32
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		w := width * 0.5 * math.Sin(t*math.Pi)
		if i == steps {
			w = 0.001
		}
		yOff := archH * math.Sin(t*math.Pi*0.85)
		c := root.add(dir.mul(t * length)).add(up.mul(yOff))
		pM := c.add(up.mul(thick * 0.8))
		pL := c.sub(side.mul(w))
		pR := c.add(side.mul(w))
		pBM := c.sub(up.mul(thick * 0.6))
		pBL := pL.sub(up.mul(thick * 0.4))
		pBR := pR.sub(up.mul(thick * 0.4))

		nUp := up.add(dir.mul(0.25 - 0.5*t)).norm()
		nDn := nUp.mul(-1)
		topL = append(topL, s.addVert(pL, nUp, 0, t))
		topM = append(topM, s.addVert(pM, nUp, 0.5, t))
		topR = append(topR, s.addVert(pR, nUp, 1, t))
		botL = append(botL, s.addVert(pBL, nDn, 0, t))
		botM = append(botM, s.addVert(pBM, nDn, 0.5, t))
		botR = append(botR, s.addVert(pBR, nDn, 1, t))
	}
	for i := 0; i < steps; i++ {
		// Upper faces
		s.addQuad(topL[i], topM[i], topM[i+1], topL[i+1])
		s.addQuad(topM[i], topR[i], topR[i+1], topM[i+1])
		// Lower faces
		s.addQuad(botM[i], botL[i], botL[i+1], botM[i+1])
		s.addQuad(botR[i], botM[i], botM[i+1], botR[i+1])
		// Side edges
		s.addQuad(botL[i], topL[i], topL[i+1], botL[i+1])
		s.addQuad(topR[i], botR[i], botR[i+1], topR[i+1])
	}
}
