package meshbac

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbkhoDefaultStyle  = "standard"
	mbkhoDefaultWidth  = 2.4
	mbkhoDefaultDepth  = 6.2
	mbkhoDefaultHeight = 3.2
	mbkhoDefaultDig    = 0.35
	mbkhoDefaultLit    = true
	mbkhoDefaultSeed   = int64(1)
)

var MeshbackhoeCommand = &clikit.Command{
	Name:    "meshbackhoe",
	Summary: "Generate procedural construction backhoe loader, compact mini trencher tractor, and heavy quarry wheel-loader backhoe GLBs (standard, compact, heavy)",
	Define:  mbkhoDefine,
}

type mbkhoOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	dig    float64
	lit    bool
	seed   int64
}

type mbkhoResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Dig         float64    `json:"dig"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	Submeshes   int        `json:"submeshes"`
	Bytes       int        `json:"bytes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

func mbkhoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dig     float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", mbkhoDefaultStyle, "backhoe `style`: standard, compact, or heavy")
	fs.Float64Var(&width, "width", mbkhoDefaultWidth, "overall machine width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mbkhoDefaultDepth, "overall machine length in `metres` (> 0)")
	fs.Float64Var(&height, "height", mbkhoDefaultHeight, "overall machine height in `metres` (> 0)")
	fs.Float64Var(&dig, "dig", mbkhoDefaultDig, "rear backhoe arm extension and front loader bucket lift `factor` in [0, 1]")
	fs.BoolVar(&lit, "lit", mbkhoDefaultLit, "enable emissive glow on cab roof work floodlights, headlights, and amber warning beacon")
	fs.Int64Var(&seed, "seed", mbkhoDefaultSeed, "deterministic PRNG `seed` for backhoe swing, hydraulic hose, and wheel hub variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh backhoe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh backhoe needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "standard", "compact", "heavy":
		default:
			return clikit.Usagef("-style must be standard, compact, or heavy, got %q", style)
		}

		if !mbkhoIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mbkhoIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mbkhoIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mbkhoIsFinite(dig) || dig < 0 || dig > 1 {
			return clikit.Usagef("-dig must be finite and in [0, 1], got %v", dig)
		}

		opts := mbkhoOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			dig:    dig,
			lit:    lit,
			seed:   seed,
		}

		built, stats, err := mbkhoBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh backhoe: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh backhoe: mkdir: %w", err)
		}
		if err := mbkhoWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh backhoe: write glb: %w", err)
		}

		doc := mbkhoResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbackhoe"},
			Output:      outPath,
			Style:       opts.style,
			Width:       opts.width,
			Depth:       opts.depth,
			Height:      opts.height,
			Dig:         opts.dig,
			Lit:         opts.lit,
			HasEmissive: opts.lit,
			Seed:        opts.seed,
			Vertices:    stats.vertices,
			Triangles:   stats.triangles,
			Materials:   stats.materials,
			Submeshes:   stats.submeshes,
			Bytes:       len(glbBytes),
			BoundsMin:   stats.boundsMin,
			BoundsMax:   stats.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, dig=%.2f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Dig, doc.Lit, doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Materials & Style Palettes
// ---------------------------------------------------------------------------

type mbkhoMatSpec struct {
	color     [3]float64 // linear RGB
	emissive  [3]float64 // linear RGB emissive
	roughness float32
	metallic  float32
}

type mbkhoPalette struct {
	paint  mbkhoMatSpec
	steel  mbkhoMatSpec
	chrome mbkhoMatSpec
	rubber mbkhoMatSpec
	glass  mbkhoMatSpec
	lights mbkhoMatSpec
	beacon mbkhoMatSpec
}

func mbkhoStylePalette(style string, lit bool) mbkhoPalette {
	var pal mbkhoPalette
	switch style {
	case "compact":
		// Bright JCB-amber urban/landscaping yellow with dark charcoal steel.
		pal = mbkhoPalette{
			paint:  mbkhoMatSpec{color: mbkhoHexLinear(0xf0a818), roughness: 0.36, metallic: 0.18},
			steel:  mbkhoMatSpec{color: mbkhoHexLinear(0x282b30), roughness: 0.46, metallic: 0.82},
			chrome: mbkhoMatSpec{color: mbkhoHexLinear(0xd8dee6), roughness: 0.14, metallic: 0.96},
			rubber: mbkhoMatSpec{color: mbkhoHexLinear(0x1b1c1e), roughness: 0.88, metallic: 0.02},
			glass:  mbkhoMatSpec{color: mbkhoHexLinear(0x1d2d38), roughness: 0.10, metallic: 0.25},
		}
	case "heavy":
		// Industrial quarry ochre-orange with weathered heavy gunmetal.
		pal = mbkhoPalette{
			paint:  mbkhoMatSpec{color: mbkhoHexLinear(0xd98412), roughness: 0.42, metallic: 0.22},
			steel:  mbkhoMatSpec{color: mbkhoHexLinear(0x23262b), roughness: 0.48, metallic: 0.86},
			chrome: mbkhoMatSpec{color: mbkhoHexLinear(0xd2d8e0), roughness: 0.16, metallic: 0.95},
			rubber: mbkhoMatSpec{color: mbkhoHexLinear(0x18191b), roughness: 0.90, metallic: 0.02},
			glass:  mbkhoMatSpec{color: mbkhoHexLinear(0x16242e), roughness: 0.10, metallic: 0.28},
		}
	default: // standard
		// Classic Caterpillar construction yellow with dark gunmetal steel.
		pal = mbkhoPalette{
			paint:  mbkhoMatSpec{color: mbkhoHexLinear(0xe8a317), roughness: 0.38, metallic: 0.20},
			steel:  mbkhoMatSpec{color: mbkhoHexLinear(0x26292e), roughness: 0.46, metallic: 0.84},
			chrome: mbkhoMatSpec{color: mbkhoHexLinear(0xdce2ea), roughness: 0.12, metallic: 0.96},
			rubber: mbkhoMatSpec{color: mbkhoHexLinear(0x191a1c), roughness: 0.88, metallic: 0.02},
			glass:  mbkhoMatSpec{color: mbkhoHexLinear(0x1a2a36), roughness: 0.09, metallic: 0.26},
		}
	}

	if lit {
		pal.lights = mbkhoMatSpec{
			color:     mbkhoHexLinear(0xfff6dc),
			emissive:  [3]float64{2.8, 2.55, 2.05},
			roughness: 0.18,
			metallic:  0.05,
		}
		pal.beacon = mbkhoMatSpec{
			color:     mbkhoHexLinear(0xff9414),
			emissive:  [3]float64{3.0, 1.35, 0.12},
			roughness: 0.22,
			metallic:  0.05,
		}
	} else {
		pal.lights = mbkhoMatSpec{
			color:     mbkhoHexLinear(0x9ca4ac),
			emissive:  [3]float64{0, 0, 0},
			roughness: 0.24,
			metallic:  0.15,
		}
		pal.beacon = mbkhoMatSpec{
			color:     mbkhoHexLinear(0x994a08),
			emissive:  [3]float64{0, 0, 0},
			roughness: 0.30,
			metallic:  0.08,
		}
	}

	return pal
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type mbkhoStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type mbkhoVec3 struct {
	x, y, z float64
}

type mbkhoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbkhoSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbkhoSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mbkhoMats struct {
	paint  *mbkhoSubmesh
	steel  *mbkhoSubmesh
	chrome *mbkhoSubmesh
	rubber *mbkhoSubmesh
	glass  *mbkhoSubmesh
	lights *mbkhoSubmesh
	beacon *mbkhoSubmesh
}

// mbkhoSpec holds style-specific mechanical proportions in canonical metres.
// Coordinate frame: +Z front (loader), -Z rear (backhoe), +Y up, ground at Y = 0.
type mbkhoSpec struct {
	// Wheelbase and tires
	rearWheelR  float64
	rearWheelW  float64
	rearAxleZ   float64
	rearTrackX  float64
	frontWheelR float64
	frontWheelW float64
	frontAxleZ  float64
	frontTrackX float64

	// Chassis and engine hood
	chassisHalfW float64
	chassisY0    float64
	chassisY1    float64
	chassisZBack float64
	chassisZFrt  float64
	hoodTopRear  float64
	hoodTopFront float64
	hoodHalfW    float64

	// Cab / ROPS
	cabHalfW  float64
	cabZBack  float64
	cabZFront float64
	cabFloorY float64
	cabRoofY  float64
	openROPS  bool
	heavyFOPS bool

	// Front loader
	loaderHalfW   float64
	loaderArmLen  float64
	frontBucketW  float64
	frontBucketD  float64
	frontBucketH  float64
	frontTeeth    int
	heavyRockLips bool

	// Rear stabilizers and backhoe arm
	stabSpreadX  float64
	stabZ        float64
	boomLen      float64
	dipperLen    float64
	rearBucketW  float64
	rearBucketD  float64
	rearTeeth    int
	exhaustTall  bool
	counterWt    bool
	dualLiftCyls bool
}

func mbkhoStyleSpec(style string) mbkhoSpec {
	switch style {
	case "compact":
		return mbkhoSpec{
			rearWheelR:   0.48,
			rearWheelW:   0.30,
			rearAxleZ:    -0.52,
			rearTrackX:   0.64,
			frontWheelR:  0.34,
			frontWheelW:  0.22,
			frontAxleZ:   0.98,
			frontTrackX:  0.62,
			chassisHalfW: 0.42,
			chassisY0:    0.34,
			chassisY1:    0.72,
			chassisZBack: -1.08,
			chassisZFrt:  1.32,
			hoodTopRear:  1.24,
			hoodTopFront: 1.04,
			hoodHalfW:    0.34,
			cabHalfW:     0.46,
			cabZBack:     -0.90,
			cabZFront:    0.16,
			cabFloorY:    0.76,
			cabRoofY:     2.22,
			openROPS:     true,
			heavyFOPS:    false,
			loaderHalfW:  0.54,
			loaderArmLen: 1.48,
			frontBucketW: 1.42,
			frontBucketD: 0.56,
			frontBucketH: 0.52,
			frontTeeth:   5,
			stabSpreadX:  1.05,
			stabZ:        -1.08,
			boomLen:      1.55,
			dipperLen:    1.28,
			rearBucketW:  0.34,
			rearBucketD:  0.50,
			rearTeeth:    3,
			exhaustTall:  false,
			counterWt:    false,
			dualLiftCyls: false,
		}
	case "heavy":
		return mbkhoSpec{
			rearWheelR:    0.76,
			rearWheelW:    0.48,
			rearAxleZ:     -0.78,
			rearTrackX:    0.96,
			frontWheelR:   0.60,
			frontWheelW:   0.40,
			frontAxleZ:    1.42,
			frontTrackX:   0.94,
			chassisHalfW:  0.60,
			chassisY0:     0.54,
			chassisY1:     1.12,
			chassisZBack:  -1.64,
			chassisZFrt:   1.92,
			hoodTopRear:   1.92,
			hoodTopFront:  1.66,
			hoodHalfW:     0.52,
			cabHalfW:      0.66,
			cabZBack:      -1.26,
			cabZFront:     0.26,
			cabFloorY:     1.16,
			cabRoofY:      3.08,
			openROPS:      false,
			heavyFOPS:     true,
			loaderHalfW:   0.78,
			loaderArmLen:  2.10,
			frontBucketW:  2.36,
			frontBucketD:  0.92,
			frontBucketH:  0.88,
			frontTeeth:    7,
			heavyRockLips: true,
			stabSpreadX:   1.48,
			stabZ:         -1.60,
			boomLen:       2.45,
			dipperLen:     1.95,
			rearBucketW:   0.66,
			rearBucketD:   0.74,
			rearTeeth:     5,
			exhaustTall:   true,
			counterWt:     true,
			dualLiftCyls:  true,
		}
	default: // standard
		return mbkhoSpec{
			rearWheelR:   0.66,
			rearWheelW:   0.40,
			rearAxleZ:    -0.68,
			rearTrackX:   0.84,
			frontWheelR:  0.46,
			frontWheelW:  0.30,
			frontAxleZ:   1.28,
			frontTrackX:  0.82,
			chassisHalfW: 0.52,
			chassisY0:    0.44,
			chassisY1:    0.96,
			chassisZBack: -1.44,
			chassisZFrt:  1.68,
			hoodTopRear:  1.66,
			hoodTopFront: 1.38,
			hoodHalfW:    0.42,
			cabHalfW:     0.58,
			cabZBack:     -1.12,
			cabZFront:    0.20,
			cabFloorY:    1.00,
			cabRoofY:     2.78,
			openROPS:     false,
			heavyFOPS:    false,
			loaderHalfW:  0.68,
			loaderArmLen: 1.85,
			frontBucketW: 2.08,
			frontBucketD: 0.74,
			frontBucketH: 0.72,
			frontTeeth:   6,
			stabSpreadX:  1.32,
			stabZ:        -1.42,
			boomLen:      2.15,
			dipperLen:    1.72,
			rearBucketW:  0.52,
			rearBucketD:  0.64,
			rearTeeth:    4,
			exhaustTall:  false,
			counterWt:    false,
			dualLiftCyls: false,
		}
	}
}

func mbkhoBuild(opts mbkhoOptions) (*scenemodel.Built, mbkhoStats, error) {
	mats := &mbkhoMats{
		paint:  &mbkhoSubmesh{},
		steel:  &mbkhoSubmesh{},
		chrome: &mbkhoSubmesh{},
		rubber: &mbkhoSubmesh{},
		glass:  &mbkhoSubmesh{},
		lights: &mbkhoSubmesh{},
		beacon: &mbkhoSubmesh{},
	}
	rng := mbkhoNewRNG(opts.seed)
	spec := mbkhoStyleSpec(opts.style)

	mbkhoBuildMachine(rng, mats, spec, opts.dig)

	// Ground cleanly at y=0, center X/Z, and scale to requested width/height/depth
	// while transforming normals by inverse-transpose so all normals remain unit length.
	allSubs := []*mbkhoSubmesh{
		mats.paint, mats.steel, mats.chrome, mats.rubber, mats.glass, mats.lights, mats.beacon,
	}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range allSubs {
		for _, p := range s.positions {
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
		minX, minY, minZ = 0, 0, 0
		maxX, maxY, maxZ = 1, 1, 1
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	sx := opts.width / curW
	sy := opts.height / curH
	sz := opts.depth / curD

	for _, s := range allSubs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-12 {
				nx /= l
				ny /= l
				nz /= l
			} else {
				nx, ny, nz = 0, 1, 0
			}
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := mbkhoStylePalette(opts.style, opts.lit)
	defs := []struct {
		name string
		sub  *mbkhoSubmesh
		spec mbkhoMatSpec
	}{
		{"backhoe_paint", mats.paint, pal.paint},
		{"backhoe_steel", mats.steel, pal.steel},
		{"backhoe_chrome", mats.chrome, pal.chrome},
		{"backhoe_rubber", mats.rubber, pal.rubber},
		{"backhoe_glass", mats.glass, pal.glass},
		{"backhoe_lights", mats.lights, pal.lights},
		{"backhoe_beacon", mats.beacon, pal.beacon},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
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
			Material: scenemodel.Material{
				Name:      d.name,
				BaseColor: math3d.Vec4{X: float32(d.spec.color[0]), Y: float32(d.spec.color[1]), Z: float32(d.spec.color[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(d.spec.emissive[0]), Y: float32(d.spec.emissive[1]), Z: float32(d.spec.emissive[2])},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "backhoe_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbkhoStats{}, fmt.Errorf("gen mesh backhoe: scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var stats mbkhoStats
	stats.materials = len(parts)
	stats.submeshes = len(parts)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		stats.vertices += len(p.Mesh.Positions)
		stats.triangles += len(p.Mesh.Indices) / 3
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
	stats.boundsMin = mbkhoCleanVec3(bMin)
	stats.boundsMax = mbkhoCleanVec3(bMax)

	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Backhoe Loader Mechanical Assembly
// ---------------------------------------------------------------------------

func mbkhoBuildMachine(rng *mbkhoRNG, mats *mbkhoMats, sp mbkhoSpec, dig float64) {
	mbkhoAddWheels(rng, mats, sp)
	mbkhoAddChassis(mats, sp)
	mbkhoAddHoodAndExhaust(rng, mats, sp)
	mbkhoAddCab(mats, sp)
	mbkhoAddFrontLoader(rng, mats, sp, dig)
	mbkhoAddStabilizers(mats, sp)
	mbkhoAddBackhoeArm(rng, mats, sp, dig)
}

func mbkhoAddWheels(rng *mbkhoRNG, mats *mbkhoMats, sp mbkhoSpec) {
	// Rear heavy axle & differential housing.
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{-sp.rearTrackX, sp.rearWheelR, sp.rearAxleZ},
		mbkhoVec3{sp.rearTrackX, sp.rearWheelR, sp.rearAxleZ},
		0.095, 0.095, 12, true)
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{-0.16, sp.rearWheelR, sp.rearAxleZ},
		mbkhoVec3{0.16, sp.rearWheelR, sp.rearAxleZ},
		0.19, 0.19, 12, true)

	// Front steering axle & steering tie-rod.
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{-sp.frontTrackX, sp.frontWheelR, sp.frontAxleZ},
		mbkhoVec3{sp.frontTrackX, sp.frontWheelR, sp.frontAxleZ},
		0.075, 0.075, 10, true)
	mbkhoAddCylinder(mats.chrome,
		mbkhoVec3{-sp.frontTrackX + 0.12, sp.frontWheelR - 0.06, sp.frontAxleZ - 0.10},
		mbkhoVec3{sp.frontTrackX - 0.12, sp.frontWheelR - 0.06, sp.frontAxleZ - 0.10},
		0.024, 0.024, 8, true)

	// Oversized rear tractor drive tires resting at y = 0.
	mbkhoAddTire(mats, -sp.rearTrackX, sp.rearWheelR, sp.rearAxleZ, sp.rearWheelR, sp.rearWheelW, 18, rng.rangeF(0, 2*math.Pi))
	mbkhoAddTire(mats, sp.rearTrackX, sp.rearWheelR, sp.rearAxleZ, sp.rearWheelR, sp.rearWheelW, 18, rng.rangeF(0, 2*math.Pi))

	// Smaller front steering tractor tires resting at y = 0.
	mbkhoAddTire(mats, -sp.frontTrackX, sp.frontWheelR, sp.frontAxleZ, sp.frontWheelR, sp.frontWheelW, 14, rng.rangeF(0, 2*math.Pi))
	mbkhoAddTire(mats, sp.frontTrackX, sp.frontWheelR, sp.frontAxleZ, sp.frontWheelR, sp.frontWheelW, 14, rng.rangeF(0, 2*math.Pi))
}

func mbkhoAddTire(mats *mbkhoMats, cx, cy, cz, radius, width float64, numLugs int, boltPhase float64) {
	halfW := 0.5 * width
	lugH := math.Min(0.036, radius*0.065)
	carcassR := radius - lugH
	bevelW := width * 0.14
	rimR := radius * 0.54
	hubR := radius * 0.22

	// Main rubber tire carcass (central drum + beveled shoulders).
	// Using 24 segments ensures exact bottom contact vertex at y = cy - carcassR.
	mbkhoAddCylinder(mats.rubber,
		mbkhoVec3{cx - halfW + bevelW, cy, cz},
		mbkhoVec3{cx + halfW - bevelW, cy, cz},
		carcassR, carcassR, 24, false)
	mbkhoAddCylinder(mats.rubber,
		mbkhoVec3{cx - halfW, cy, cz},
		mbkhoVec3{cx - halfW + bevelW, cy, cz},
		carcassR*0.86, carcassR, 24, true)
	mbkhoAddCylinder(mats.rubber,
		mbkhoVec3{cx + halfW - bevelW, cy, cz},
		mbkhoVec3{cx + halfW, cy, cz},
		carcassR, carcassR*0.86, 24, true)

	// Angled tractor chevron tread lugs seated from carcassR to exact outer radius.
	// Phase is fixed so the bottommost lug touches y = 0 cleanly.
	lugBase := carcassR - 0.008
	lugOuter := radius
	lugThick := (2.0 * math.Pi * radius / float64(numLugs)) * 0.22
	for i := 0; i < numLugs; i++ {
		ang := -0.5*math.Pi + 2.0*math.Pi*float64(i)/float64(numLugs)
		// Staggered chevron left/right half-lugs.
		for _, side := range []float64{-1.0, 1.0} {
			a0 := ang
			a1 := ang + side*0.11
			rMid := 0.5 * (lugBase + lugOuter)
			p0 := mbkhoVec3{cx + side*0.02, cy + rMid*math.Sin(a0), cz + rMid*math.Cos(a0)}
			p1 := mbkhoVec3{cx + side*(halfW-bevelW*0.4), cy + rMid*math.Sin(a1), cz + rMid*math.Cos(a1)}
			// Clamp lug center so outer face stays >= 0.
			hRad := 0.5 * (lugOuter - lugBase)
			mbkhoAddOrientedBox(mats.rubber, p0, p1, hRad, lugThick*0.5)
		}
	}

	// Painted steel wheel rim dish on both faces.
	mbkhoAddCylinder(mats.paint,
		mbkhoVec3{cx - halfW*0.72, cy, cz},
		mbkhoVec3{cx + halfW*0.72, cy, cz},
		rimR, rimR, 18, true)

	// Outer planetary steel hub & lug bolt ring.
	outSign := 1.0
	if cx < 0 {
		outSign = -1.0
	}
	hubInnerX := cx + outSign*(halfW*0.55)
	hubOuterX := cx + outSign*(halfW*0.86)
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{hubInnerX, cy, cz},
		mbkhoVec3{hubOuterX, cy, cz},
		hubR, hubR*0.82, 12, true)

	boltRingR := rimR * 0.62
	for b := 0; b < 8; b++ {
		ba := boltPhase + 2.0*math.Pi*float64(b)/8.0
		by := cy + boltRingR*math.Sin(ba)
		bz := cz + boltRingR*math.Cos(ba)
		mbkhoAddCylinder(mats.steel,
			mbkhoVec3{cx + outSign*(halfW*0.66), by, bz},
			mbkhoVec3{cx + outSign*(halfW*0.78), by, bz},
			0.024, 0.022, 6, true)
	}
}

func mbkhoAddChassis(mats *mbkhoMats, sp mbkhoSpec) {
	// Heavy dark steel main box-section frame rails.
	railW := 0.12
	for _, s := range []float64{-1.0, 1.0} {
		rx := s * (sp.chassisHalfW - railW*0.6)
		mbkhoAddBox(mats.steel,
			rx-railW*0.5, sp.chassisY0, sp.chassisZBack,
			rx+railW*0.5, sp.chassisY1, sp.chassisZFrt)
	}
	// Central belly pan and cross-members.
	mbkhoAddBox(mats.steel,
		-sp.chassisHalfW+0.06, sp.chassisY0+0.04, sp.chassisZBack+0.08,
		sp.chassisHalfW-0.06, sp.chassisY1-0.06, sp.chassisZFrt-0.06)

	// Painted side body skirts and loader tower pedestals.
	mbkhoAddBox(mats.paint,
		-sp.chassisHalfW-0.04, sp.chassisY0+0.12, sp.cabZBack,
		sp.chassisHalfW+0.04, sp.chassisY1+0.06, sp.cabZFront+0.32)

	// Heavy front steel bumper / counterweight block.
	bDepth := 0.24
	if sp.counterWt {
		bDepth = 0.36
	}
	mbkhoAddBox(mats.steel,
		-sp.chassisHalfW-0.06, sp.chassisY0+0.06, sp.chassisZFrt-0.06,
		sp.chassisHalfW+0.06, sp.chassisY1+0.04, sp.chassisZFrt+bDepth)
	// Tow hook clevis on front bumper.
	mbkhoAddCylinder(mats.chrome,
		mbkhoVec3{0, sp.chassisY0 + 0.22, sp.chassisZFrt + bDepth},
		mbkhoVec3{0, sp.chassisY0 + 0.22, sp.chassisZFrt + bDepth + 0.08},
		0.04, 0.04, 8, true)

	// Side saddle tanks (fuel left, hydraulic reservoir right) + boarding steps.
	tankZ0 := sp.rearAxleZ + sp.rearWheelR + 0.08
	tankZ1 := sp.frontAxleZ - sp.frontWheelR - 0.08
	if tankZ1 > tankZ0+0.18 {
		for _, s := range []float64{-1.0, 1.0} {
			tx0 := s * (sp.chassisHalfW + 0.02)
			tx1 := s * (sp.chassisHalfW + 0.26)
			mbkhoAddBox(mats.steel, tx0, sp.chassisY0+0.12, tankZ0, tx1, sp.chassisY1-0.04, tankZ1)
			// Filler cap on top of tank.
			mbkhoAddCylinder(mats.chrome,
				mbkhoVec3{0.5 * (tx0 + tx1), sp.chassisY1 - 0.04, tankZ0 + 0.12},
				mbkhoVec3{0.5 * (tx0 + tx1), sp.chassisY1 + 0.04, tankZ0 + 0.12},
				0.04, 0.04, 8, true)
			// Lower boarding step bar.
			mbkhoAddBox(mats.steel,
				s*(sp.chassisHalfW+0.16), sp.chassisY0-0.08, tankZ0+0.06,
				s*(sp.chassisHalfW+0.28), sp.chassisY0-0.03, tankZ1-0.06)
			// Step hanger straps.
			for _, sz := range []float64{tankZ0 + 0.09, tankZ1 - 0.09} {
				mbkhoAddBox(mats.steel,
					s*(sp.chassisHalfW+0.18), sp.chassisY0-0.08, sz-0.02,
					s*(sp.chassisHalfW+0.22), sp.chassisY0+0.14, sz+0.02)
			}
		}
	}

	// Curved rear mudguard fenders above the oversized rear tires.
	for _, s := range []float64{-1.0, 1.0} {
		fx0 := s * (sp.rearTrackX - sp.rearWheelW*0.56)
		fx1 := s * (sp.rearTrackX + sp.rearWheelW*0.56)
		fy := sp.rearWheelR*2.0 + 0.07
		mbkhoAddBox(mats.steel, fx0, fy, sp.rearAxleZ-sp.rearWheelR*0.62, fx1, fy+0.05, sp.rearAxleZ+sp.rearWheelR*0.62)
		// Front & rear angled mudflap drops.
		mbkhoAddOrientedBox(mats.steel,
			mbkhoVec3{0.5 * (fx0 + fx1), fy + 0.02, sp.rearAxleZ + sp.rearWheelR*0.60},
			mbkhoVec3{0.5 * (fx0 + fx1), fy - 0.24, sp.rearAxleZ + sp.rearWheelR*0.86},
			sp.rearWheelW*0.54, 0.025)
		mbkhoAddOrientedBox(mats.steel,
			mbkhoVec3{0.5 * (fx0 + fx1), fy + 0.02, sp.rearAxleZ - sp.rearWheelR*0.60},
			mbkhoVec3{0.5 * (fx0 + fx1), fy - 0.24, sp.rearAxleZ - sp.rearWheelR*0.86},
			sp.rearWheelW*0.54, 0.025)
	}

	// Optional heavy rear counterweight skirt above stabilizer mount.
	if sp.counterWt {
		mbkhoAddBox(mats.steel,
			-sp.chassisHalfW-0.12, sp.chassisY0+0.14, sp.chassisZBack-0.16,
			sp.chassisHalfW+0.12, sp.chassisY1+0.12, sp.chassisZBack+0.08)
	}
}

func mbkhoAddHoodAndExhaust(rng *mbkhoRNG, mats *mbkhoMats, sp mbkhoSpec) {
	hoodZ0 := sp.cabZFront - 0.04
	hoodZ1 := sp.chassisZFrt - 0.04
	hoodBaseY := sp.chassisY1 - 0.02

	// Sloped painted engine hood (tapered frustum tilted forward for operator sightlines).
	mbkhoAddFrustum(mats.paint,
		0, hoodBaseY, 0.5*(hoodZ0+hoodZ1), sp.hoodHalfW, 0.5*(hoodZ1-hoodZ0),
		0, sp.hoodTopFront, 0.5*(hoodZ0+hoodZ1)-0.08, sp.hoodHalfW*0.82, 0.5*(hoodZ1-hoodZ0)-0.08)

	// Upper sloped cowling wedge rising smoothly toward the windshield.
	mbkhoAddOrientedBox(mats.paint,
		mbkhoVec3{0, sp.hoodTopFront - 0.05, hoodZ1 - 0.06},
		mbkhoVec3{0, sp.hoodTopRear - 0.04, hoodZ0 + 0.04},
		sp.hoodHalfW*0.80, 0.07)

	// Dark steel engine side louver vents.
	for _, s := range []float64{-1.0, 1.0} {
		for k := 0; k < 4; k++ {
			vz := hoodZ0 + 0.20 + float64(k)*(hoodZ1-hoodZ0-0.42)/3.0
			mbkhoAddBox(mats.steel,
				s*(sp.hoodHalfW-0.02), hoodBaseY+0.14, vz-0.04,
				s*(sp.hoodHalfW+0.02), sp.hoodTopFront-0.10, vz+0.04)
		}
	}

	// Front radiator grille frame & horizontal slats.
	grilleW := sp.hoodHalfW * 0.72
	grilleY0 := hoodBaseY + 0.08
	grilleY1 := sp.hoodTopFront - 0.06
	mbkhoAddBox(mats.steel, -grilleW, grilleY0, hoodZ1-0.03, grilleW, grilleY1, hoodZ1+0.04)
	for g := 0; g < 4; g++ {
		gy := grilleY0 + 0.05 + float64(g)*(grilleY1-grilleY0-0.10)/3.0
		mbkhoAddBox(mats.chrome, -grilleW+0.04, gy-0.012, hoodZ1+0.03, grilleW-0.04, gy+0.012, hoodZ1+0.055)
	}

	// Front headlights on both sides of radiator grille.
	for _, s := range []float64{-1.0, 1.0} {
		lx := s * (sp.hoodHalfW + 0.04)
		ly := hoodBaseY + (sp.hoodTopFront-hoodBaseY)*0.58
		lz := hoodZ1 - 0.04
		mbkhoAddBox(mats.steel, lx-0.07, ly-0.05, lz-0.06, lx+0.07, ly+0.05, lz+0.04)
		mbkhoAddBox(mats.lights, lx-0.055, ly-0.038, lz+0.03, lx+0.055, ly+0.038, lz+0.055)
	}

	// Vertical exhaust stack with heat shield & curved rain-flap tip.
	exX := sp.hoodHalfW + 0.05
	exZ := hoodZ0 + 0.28
	exTopY := sp.hoodTopRear + 0.62
	if sp.exhaustTall {
		exTopY = sp.cabRoofY + 0.16
	} else if sp.openROPS {
		exTopY = sp.hoodTopRear + 0.36
	}
	// Muffler body.
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{exX, hoodBaseY + 0.10, exZ},
		mbkhoVec3{exX, hoodBaseY + 0.56, exZ},
		0.075, 0.075, 10, true)
	// Upper stack pipe.
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{exX, hoodBaseY + 0.56, exZ},
		mbkhoVec3{exX, exTopY, exZ},
		0.042, 0.040, 10, true)
	// Curved angled tip + seeded rain-flap cap.
	flapTilt := rng.rangeF(0.08, 0.36)
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{exX, exTopY, exZ},
		mbkhoVec3{exX + 0.06, exTopY + 0.08, exZ - 0.04},
		0.040, 0.038, 8, true)
	mbkhoAddOrientedBox(mats.chrome,
		mbkhoVec3{exX + 0.04, exTopY + 0.09, exZ - 0.04},
		mbkhoVec3{exX + 0.11, exTopY + 0.09 + 0.06*math.Sin(flapTilt), exZ - 0.06},
		0.045, 0.008)

	// Air intake pre-cleaner snorkel on opposite side of hood.
	snX := -sp.hoodHalfW + 0.10
	snZ := hoodZ0 + 0.36
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{snX, sp.hoodTopFront, snZ},
		mbkhoVec3{snX, sp.hoodTopRear + 0.22, snZ},
		0.036, 0.036, 8, true)
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{snX, sp.hoodTopRear + 0.22, snZ},
		mbkhoVec3{snX, sp.hoodTopRear + 0.32, snZ},
		0.075, 0.072, 10, true)
}

func mbkhoAddCab(mats *mbkhoMats, sp mbkhoSpec) {
	// Cab floor platform & lower rear console wall.
	mbkhoAddBox(mats.steel,
		-sp.cabHalfW, sp.cabFloorY-0.06, sp.cabZBack,
		sp.cabHalfW, sp.cabFloorY, sp.cabZFront)
	// Rubber floor mat.
	mbkhoAddBox(mats.rubber,
		-sp.cabHalfW+0.04, sp.cabFloorY, sp.cabZBack+0.04,
		sp.cabHalfW-0.04, sp.cabFloorY+0.025, sp.cabZFront-0.04)

	// Operator suspension seat (swivel backrest facing forward/rear).
	seatZ := 0.5*(sp.cabZBack+sp.cabZFront) - 0.06
	mbkhoAddBox(mats.steel, -0.14, sp.cabFloorY+0.02, seatZ-0.14, 0.14, sp.cabFloorY+0.28, seatZ+0.14)
	mbkhoAddBox(mats.rubber, -0.22, sp.cabFloorY+0.28, seatZ-0.22, 0.22, sp.cabFloorY+0.38, seatZ+0.20)
	mbkhoAddBox(mats.rubber, -0.21, sp.cabFloorY+0.38, seatZ-0.24, 0.21, sp.cabFloorY+0.84, seatZ-0.14)

	// Front steering console & wheel.
	mbkhoAddBox(mats.steel, -0.24, sp.cabFloorY+0.02, sp.cabZFront-0.28, 0.24, sp.cabFloorY+0.58, sp.cabZFront-0.04)
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{0, sp.cabFloorY + 0.54, sp.cabZFront - 0.18},
		mbkhoVec3{0, sp.cabFloorY + 0.78, sp.cabZFront - 0.32},
		0.028, 0.025, 8, true)
	mbkhoAddCylinder(mats.rubber,
		mbkhoVec3{0, sp.cabFloorY + 0.76, sp.cabZFront - 0.30},
		mbkhoVec3{0, sp.cabFloorY + 0.80, sp.cabZFront - 0.34},
		0.17, 0.17, 14, true)

	// Rear backhoe dual joystick control levers inside cab.
	for _, lx := range []float64{-0.14, 0.14} {
		mbkhoAddCylinder(mats.steel,
			mbkhoVec3{lx, sp.cabFloorY + 0.32, sp.cabZBack + 0.14},
			mbkhoVec3{lx, sp.cabFloorY + 0.70, sp.cabZBack + 0.24},
			0.014, 0.012, 6, true)
		mbkhoAddCylinder(mats.rubber,
			mbkhoVec3{lx, sp.cabFloorY + 0.70, sp.cabZBack + 0.24},
			mbkhoVec3{lx, sp.cabFloorY + 0.77, sp.cabZBack + 0.26},
			0.024, 0.020, 8, true)
	}

	// Four corner ROPS structural pillars (slightly tapered inward at the roof).
	topHalfW := sp.cabHalfW * 0.90
	topZBack := sp.cabZBack + 0.08
	topZFront := sp.cabZFront - 0.10
	pillarR := 0.045
	if sp.heavyFOPS {
		pillarR = 0.056
	}
	corners := [4][2]mbkhoVec3{
		{{x: -sp.cabHalfW + 0.04, y: sp.cabFloorY, z: sp.cabZBack + 0.04}, {x: -topHalfW + 0.04, y: sp.cabRoofY - 0.08, z: topZBack}},
		{{x: sp.cabHalfW - 0.04, y: sp.cabFloorY, z: sp.cabZBack + 0.04}, {x: topHalfW - 0.04, y: sp.cabRoofY - 0.08, z: topZBack}},
		{{x: -sp.cabHalfW + 0.04, y: sp.cabFloorY, z: sp.cabZFront - 0.04}, {x: -topHalfW + 0.04, y: sp.cabRoofY - 0.08, z: topZFront}},
		{{x: sp.cabHalfW - 0.04, y: sp.cabFloorY, z: sp.cabZFront - 0.04}, {x: topHalfW - 0.04, y: sp.cabRoofY - 0.08, z: topZFront}},
	}
	for _, c := range corners {
		mbkhoAddCylinder(mats.steel, c[0], c[1], pillarR, pillarR, 8, true)
	}

	// Painted ROPS roof canopy cap with front & rear sun visor overhang.
	mbkhoAddFrustum(mats.paint,
		0, sp.cabRoofY-0.10, 0.5*(topZBack+topZFront), topHalfW+0.07, 0.5*(topZFront-topZBack)+0.14,
		0, sp.cabRoofY+0.04, 0.5*(topZBack+topZFront), topHalfW+0.02, 0.5*(topZFront-topZBack)+0.08)

	// Glass enclosure vs open ROPS canopy.
	if sp.openROPS {
		// Compact open ROPS: front instrument glass screen + lower safety splash visor.
		mbkhoAddOrientedBox(mats.glass,
			mbkhoVec3{0, sp.cabFloorY + 0.56, sp.cabZFront - 0.08},
			mbkhoVec3{0, sp.cabFloorY + 0.96, sp.cabZFront - 0.14},
			sp.cabHalfW*0.72, 0.015)
		// Side hip safety bars.
		for _, s := range []float64{-1.0, 1.0} {
			mbkhoAddCylinder(mats.steel,
				mbkhoVec3{s * (sp.cabHalfW - 0.04), sp.cabFloorY + 0.48, sp.cabZBack + 0.06},
				mbkhoVec3{s * (sp.cabHalfW - 0.04), sp.cabFloorY + 0.48, sp.cabZFront - 0.06},
				0.024, 0.024, 6, true)
		}
	} else {
		// Panoramic wrap-around tinted cab glazing (front, rear, left & right windows).
		winY0 := sp.cabFloorY + 0.24
		winY1 := sp.cabRoofY - 0.12
		// Lower painted door/kick panels.
		for _, s := range []float64{-1.0, 1.0} {
			mbkhoAddBox(mats.steel,
				s*(sp.cabHalfW-0.05), sp.cabFloorY, sp.cabZBack+0.06,
				s*(sp.cabHalfW-0.01), winY0, sp.cabZFront-0.06)
		}
		// Front windshield.
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{-sp.cabHalfW + 0.06, winY0, sp.cabZFront - 0.05},
			mbkhoVec3{sp.cabHalfW - 0.06, winY0, sp.cabZFront - 0.05},
			mbkhoVec3{topHalfW - 0.06, winY1, topZFront + 0.01},
			mbkhoVec3{-topHalfW + 0.06, winY1, topZFront + 0.01})
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{sp.cabHalfW - 0.06, winY0, sp.cabZFront - 0.06},
			mbkhoVec3{-sp.cabHalfW + 0.06, winY0, sp.cabZFront - 0.06},
			mbkhoVec3{-topHalfW + 0.06, winY1, topZFront},
			mbkhoVec3{topHalfW - 0.06, winY1, topZFront})
		// Rear panoramic backhoe-view window.
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{sp.cabHalfW - 0.06, winY0, sp.cabZBack + 0.05},
			mbkhoVec3{-sp.cabHalfW + 0.06, winY0, sp.cabZBack + 0.05},
			mbkhoVec3{-topHalfW + 0.06, winY1, topZBack - 0.01},
			mbkhoVec3{topHalfW - 0.06, winY1, topZBack - 0.01})
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{-sp.cabHalfW + 0.06, winY0, sp.cabZBack + 0.06},
			mbkhoVec3{sp.cabHalfW - 0.06, winY0, sp.cabZBack + 0.06},
			mbkhoVec3{topHalfW - 0.06, winY1, topZBack},
			mbkhoVec3{-topHalfW + 0.06, winY1, topZBack})
		// Left and right side windows.
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{sp.cabHalfW - 0.05, winY0, sp.cabZFront - 0.08},
			mbkhoVec3{sp.cabHalfW - 0.05, winY0, sp.cabZBack + 0.08},
			mbkhoVec3{topHalfW - 0.05, winY1, topZBack + 0.02},
			mbkhoVec3{topHalfW - 0.05, winY1, topZFront - 0.02})
		mbkhoAddQuad(mats.glass,
			mbkhoVec3{-sp.cabHalfW + 0.05, winY0, sp.cabZBack + 0.08},
			mbkhoVec3{-sp.cabHalfW + 0.05, winY0, sp.cabZFront - 0.08},
			mbkhoVec3{-topHalfW + 0.05, winY1, topZFront - 0.02},
			mbkhoVec3{-topHalfW + 0.05, winY1, topZBack + 0.02})

		// External side mirrors on chrome stalks.
		for _, s := range []float64{-1.0, 1.0} {
			mx := s * (sp.cabHalfW + 0.14)
			my := sp.cabRoofY - 0.42
			mz := sp.cabZFront - 0.12
			mbkhoAddCylinder(mats.chrome,
				mbkhoVec3{s * (sp.cabHalfW - 0.02), my, mz},
				mbkhoVec3{mx, my, mz + 0.04},
				0.014, 0.014, 6, true)
			mbkhoAddBox(mats.steel, mx-0.025, my-0.11, mz+0.01, mx+0.025, my+0.11, mz+0.07)
		}
	}

	// Heavy FOPS roof falling-object guard cage for quarry style.
	if sp.heavyFOPS {
		guardY := sp.cabRoofY + 0.12
		mbkhoAddBox(mats.steel, -topHalfW-0.08, guardY-0.025, topZFront+0.10, topHalfW+0.08, guardY+0.025, topZFront+0.16)
		mbkhoAddBox(mats.steel, -topHalfW-0.08, guardY-0.025, topZBack-0.12, topHalfW+0.08, guardY+0.025, topZBack-0.06)
		for k := -2; k <= 2; k++ {
			gx := float64(k) * (topHalfW * 0.44)
			mbkhoAddBox(mats.steel, gx-0.02, guardY-0.02, topZBack-0.10, gx+0.02, guardY+0.02, topZFront+0.14)
		}
	}

	// Roof-mounted front and rear work floodlights.
	lightY := sp.cabRoofY - 0.03
	for _, s := range []float64{-1.0, 1.0} {
		lx := s * (topHalfW - 0.12)
		// Front floodlight pod.
		mbkhoAddBox(mats.steel, lx-0.08, lightY-0.05, topZFront+0.08, lx+0.08, lightY+0.05, topZFront+0.16)
		mbkhoAddBox(mats.lights, lx-0.065, lightY-0.035, topZFront+0.155, lx+0.065, lightY+0.035, topZFront+0.18)
		// Rear floodlight pod illuminating the backhoe trench.
		mbkhoAddBox(mats.steel, lx-0.08, lightY-0.05, topZBack-0.16, lx+0.08, lightY+0.05, topZBack-0.08)
		mbkhoAddBox(mats.lights, lx-0.065, lightY-0.035, topZBack-0.18, lx+0.065, lightY+0.035, topZBack-0.155)
	}

	// Amber warning beacon on cab roof.
	beaconY := sp.cabRoofY + 0.04
	if sp.heavyFOPS {
		beaconY = sp.cabRoofY + 0.14
	}
	beaconZ := 0.5*(topZBack+topZFront) + 0.10
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{0, beaconY, beaconZ},
		mbkhoVec3{0, beaconY + 0.06, beaconZ},
		0.072, 0.068, 12, true)
	mbkhoAddCylinder(mats.beacon,
		mbkhoVec3{0, beaconY + 0.06, beaconZ},
		mbkhoVec3{0, beaconY + 0.21, beaconZ},
		0.066, 0.054, 12, true)
}

func mbkhoAddFrontLoader(rng *mbkhoRNG, mats *mbkhoMats, sp mbkhoSpec, dig float64) {
	// Loader pivot towers mounted on left and right chassis sides ahead of the cab.
	pivZ := sp.cabZFront + 0.18
	pivY := sp.chassisY1 + 0.44

	// As dig increases in [0, 1], front loader boom lifts cleanly from carry height to raised dump height.
	armPitch := -0.34 + dig*0.58 // radians above horizontal (+Z forward)
	elbowFrac := 0.54
	elbowZ := pivZ + sp.loaderArmLen*elbowFrac*math.Cos(armPitch+0.26)
	elbowY := pivY + sp.loaderArmLen*elbowFrac*math.Sin(armPitch+0.26)

	tipZ := pivZ + sp.loaderArmLen*math.Cos(armPitch)
	tipY := pivY + sp.loaderArmLen*math.Sin(armPitch)
	// Guarantee bucket bottom stays safely above ground y = 0.
	minTipY := 0.28 + 0.18*sp.frontBucketH
	if tipY < minTipY {
		tipY = minTipY
	}

	armW := 0.055
	armH := 0.085
	if sp.heavyRockLips {
		armW = 0.072
		armH = 0.105
	}

	for _, s := range []float64{-1.0, 1.0} {
		ax := s * sp.loaderHalfW

		// Side loader tower bracket.
		mbkhoAddBox(mats.paint,
			ax-0.07, sp.chassisY0+0.18, pivZ-0.14,
			ax+0.07, pivY+0.12, pivZ+0.14)
		// Pivot pin.
		mbkhoAddCylinder(mats.chrome,
			mbkhoVec3{ax - 0.09, pivY, pivZ},
			mbkhoVec3{ax + 0.09, pivY, pivZ},
			0.036, 0.036, 8, true)

		// Two-segment bent loader lift boom (rear segment + forward dog-leg).
		mbkhoAddOrientedBox(mats.paint,
			mbkhoVec3{ax, pivY, pivZ},
			mbkhoVec3{ax, elbowY, elbowZ},
			armW, armH)
		mbkhoAddOrientedBox(mats.paint,
			mbkhoVec3{ax, elbowY, elbowZ},
			mbkhoVec3{ax, tipY, tipZ},
			armW*0.92, armH*0.90)

		// Main hydraulic lift cylinder from lower chassis bracket to boom elbow.
		cylBase := mbkhoVec3{ax - s*0.02, sp.chassisY0 + 0.24, pivZ + 0.24}
		cylTop := mbkhoVec3{ax - s*0.02, elbowY - 0.06, elbowZ + 0.04}
		mbkhoAddHydraulicCyl(mats, cylBase, cylTop, 0.058, 0.034, 0.56)

		// Bucket tilt/curl hydraulic cylinder along upper boom spine.
		tiltBase := mbkhoVec3{ax, elbowY + 0.12, elbowZ - 0.16}
		tiltTip := mbkhoVec3{ax, tipY + sp.frontBucketH*0.48, tipZ - 0.02}
		mbkhoAddHydraulicCyl(mats, tiltBase, tiltTip, 0.048, 0.028, 0.54)

		// Optional twin secondary lift cylinder on heavy quarry loader.
		if sp.dualLiftCyls {
			mbkhoAddHydraulicCyl(mats,
				mbkhoVec3{ax + s*0.09, sp.chassisY0 + 0.28, pivZ + 0.16},
				mbkhoVec3{ax + s*0.09, elbowY - 0.02, elbowZ - 0.02},
				0.046, 0.026, 0.58)
		}

		// Flexible hydraulic hose loop (seeded slight sag variation).
		hoseSag := rng.rangeF(0.03, 0.08)
		mbkhoAddCylinder(mats.rubber,
			mbkhoVec3{ax - s*0.06, pivY + 0.06, pivZ + 0.06},
			mbkhoVec3{ax - s*0.06, elbowY + 0.04 - hoseSag, elbowZ - 0.08},
			0.016, 0.016, 6, true)
	}

	// Horizontal cross-torque tube bracing left and right loader arms.
	mbkhoAddCylinder(mats.steel,
		mbkhoVec3{-sp.loaderHalfW, elbowY - 0.02, elbowZ},
		mbkhoVec3{sp.loaderHalfW, elbowY - 0.02, elbowZ},
		0.075, 0.075, 10, true)

	// Wide front hydraulic loader bucket.
	// Bucket curls slightly back as dig lifts it.
	curl := 0.10 + dig*0.24
	mbkhoAddFrontBucket(mats, tipY, tipZ, curl, sp)
}

func mbkhoAddFrontBucket(mats *mbkhoMats, hingeY, hingeZ, curl float64, sp mbkhoSpec) {
	halfW := 0.5 * sp.frontBucketW
	bD := sp.frontBucketD
	bH := sp.frontBucketH
	thick := 0.045

	// Local 2D transform in YZ plane around (hingeY, hingeZ): +Z forward, +Y up.
	rotYZ := func(dy, dz float64) mbkhoVec3 {
		c, s := math.Cos(curl), math.Sin(curl)
		ry := dy*c + dz*s
		rz := -dy*s + dz*c
		y := hingeY + ry
		if y < 0.02 {
			y = 0.02
		}
		return mbkhoVec3{0, y, hingeZ + rz}
	}

	pBackBot := rotYZ(-0.18*bH, 0.0)
	pBackTop := rotYZ(0.78*bH, -0.06*bD)
	pSpillTop := rotYZ(0.96*bH, 0.14*bD)
	pFrontLip := rotYZ(-0.20*bH, bD)

	// Bucket floor plate.
	mbkhoAddOrientedBox(mats.paint, pBackBot, pFrontLip, halfW, thick*0.6)
	// Bucket rear wall.
	mbkhoAddOrientedBox(mats.paint, pBackBot, pBackTop, halfW, thick*0.65)
	// Angled top spill guard.
	mbkhoAddOrientedBox(mats.paint, pBackTop, pSpillTop, halfW, thick*0.5)

	// Heavy dark steel bolt-on cutting edge lip.
	lipEdge := rotYZ(-0.20*bH, bD+0.11)
	mbkhoAddOrientedBox(mats.steel, pFrontLip, lipEdge, halfW+0.02, thick*0.55)

	// Forged dark steel bucket digging teeth along the cutting lip.
	if sp.frontTeeth > 0 {
		for i := 0; i < sp.frontTeeth; i++ {
			t := 0.5
			if sp.frontTeeth > 1 {
				t = float64(i) / float64(sp.frontTeeth-1)
			}
			tx := -halfW + 0.12 + t*(sp.frontBucketW-0.24)
			pT0 := mbkhoVec3{tx, lipEdge.y, lipEdge.z - 0.02}
			pT1 := mbkhoVec3{tx, lipEdge.y - 0.02, lipEdge.z + 0.16}
			mbkhoAddOrientedBox(mats.steel, pT0, pT1, 0.032, 0.028)
		}
	}

	// Left and right tapered bucket side cheek walls.
	for _, s := range []float64{-1.0, 1.0} {
		sx := s * (halfW - thick*0.5)
		c0 := mbkhoVec3{sx, pBackBot.y, pBackBot.z}
		c1 := mbkhoVec3{sx, pFrontLip.y, pFrontLip.z}
		c2 := mbkhoVec3{sx, pBackTop.y, pBackTop.z}
		mbkhoAddOrientedBox(mats.paint, c0, c1, thick*0.6, 0.06)
		mbkhoAddOrientedBox(mats.paint, c0, c2, thick*0.6, 0.06)
		mbkhoAddOrientedBox(mats.paint, c1, c2, thick*0.6, 0.05)

		// Solid side cheek plate quads (both sides for thickness).
		xOut := s * halfW
		xIn := s * (halfW - thick)
		p0o := mbkhoVec3{xOut, pBackBot.y, pBackBot.z}
		p1o := mbkhoVec3{xOut, pFrontLip.y, pFrontLip.z}
		p2o := mbkhoVec3{xOut, pSpillTop.y, pSpillTop.z}
		p3o := mbkhoVec3{xOut, pBackTop.y, pBackTop.z}
		if s > 0 {
			mbkhoAddQuad(mats.paint, p0o, p3o, p2o, p1o)
		} else {
			mbkhoAddQuad(mats.paint, p0o, p1o, p2o, p3o)
		}
		p0i := mbkhoVec3{xIn, pBackBot.y, pBackBot.z}
		p1i := mbkhoVec3{xIn, pFrontLip.y, pFrontLip.z}
		p2i := mbkhoVec3{xIn, pSpillTop.y, pSpillTop.z}
		p3i := mbkhoVec3{xIn, pBackTop.y, pBackTop.z}
		if s > 0 {
			mbkhoAddQuad(mats.paint, p0i, p1i, p2i, p3i)
		} else {
			mbkhoAddQuad(mats.paint, p0i, p3i, p2i, p1i)
		}
	}

	// Heavy rock-guard bars on quarry loader bucket.
	if sp.heavyRockLips {
		guardTop := rotYZ(1.12*bH, 0.10*bD)
		mbkhoAddOrientedBox(mats.steel, pSpillTop, guardTop, halfW, 0.025)
		for k := -2; k <= 2; k++ {
			gx := float64(k) * (halfW * 0.42)
			mbkhoAddCylinder(mats.steel,
				mbkhoVec3{gx, pBackTop.y, pBackTop.z},
				mbkhoVec3{gx, guardTop.y, guardTop.z},
				0.022, 0.022, 6, true)
		}
	}
}

func mbkhoAddStabilizers(mats *mbkhoMats, sp mbkhoSpec) {
	// Rear stabilizer crossbar housing attached to tail of chassis.
	frameY0 := sp.chassisY0 + 0.08
	frameY1 := sp.chassisY1 + 0.04
	mbkhoAddBox(mats.steel,
		-sp.chassisHalfW-0.14, frameY0, sp.stabZ-0.18,
		sp.chassisHalfW+0.14, frameY1, sp.stabZ+0.14)

	// Left and right deployed hydraulic stabilizer outriggers resting flat at y = 0.0.
	padH := 0.06
	padW := 0.28
	padD := 0.34
	for _, s := range []float64{-1.0, 1.0} {
		hip := mbkhoVec3{s * (sp.chassisHalfW + 0.08), frameY0 + 0.14, sp.stabZ - 0.02}
		foot := mbkhoVec3{s * sp.stabSpreadX, padH + 0.04, sp.stabZ - 0.06}

		// Heavy angled outrigger leg box beam.
		mbkhoAddOrientedBox(mats.paint, hip, foot, 0.075, 0.075)
		// Pivot pin at chassis hip.
		mbkhoAddCylinder(mats.chrome,
			mbkhoVec3{hip.x, hip.y, hip.z - 0.10},
			mbkhoVec3{hip.x, hip.y, hip.z + 0.10},
			0.032, 0.032, 8, true)

		// Outrigger deployment hydraulic cylinder.
		cylTop := mbkhoVec3{s * (sp.chassisHalfW + 0.04), frameY1 + 0.02, sp.stabZ - 0.02}
		cylBot := mbkhoVec3{s * (sp.chassisHalfW + 0.56*(sp.stabSpreadX-sp.chassisHalfW)), 0.5*(hip.y+foot.y) + 0.08, sp.stabZ - 0.04}
		mbkhoAddHydraulicCyl(mats, cylTop, cylBot, 0.046, 0.026, 0.55)

		// Grounded articulated stabilizer foot pad (rubber sole at exact y = 0.0 + steel top plate).
		mbkhoAddBox(mats.rubber,
			foot.x-padW*0.5, 0.0, foot.z-padD*0.5,
			foot.x+padW*0.5, padH*0.55, foot.z+padD*0.5)
		mbkhoAddBox(mats.steel,
			foot.x-padW*0.48, padH*0.55, foot.z-padD*0.48,
			foot.x+padW*0.48, padH+0.02, foot.z+padD*0.48)
		// Foot ankle clevis pin.
		mbkhoAddCylinder(mats.chrome,
			mbkhoVec3{foot.x, padH + 0.04, foot.z - 0.10},
			mbkhoVec3{foot.x, padH + 0.04, foot.z + 0.10},
			0.026, 0.026, 8, true)
	}
}

func mbkhoAddBackhoeArm(rng *mbkhoRNG, mats *mbkhoMats, sp mbkhoSpec, dig float64) {
	// Rear kingpost swing tower mounted on tail of stabilizer frame.
	kpZ := sp.stabZ - 0.24
	kpY0 := sp.chassisY0 + 0.10
	kpY1 := sp.chassisY1 + 0.18
	mbkhoAddBox(mats.steel, -0.22, kpY0, kpZ-0.16, 0.22, kpY1, kpZ+0.12)
	// Vertical kingpost pivot shaft.
	mbkhoAddCylinder(mats.chrome,
		mbkhoVec3{0, kpY0 - 0.04, kpZ - 0.06},
		mbkhoVec3{0, kpY1 + 0.06, kpZ - 0.06},
		0.055, 0.055, 10, true)

	// Twin rear swing hydraulic cylinders on either side of the kingpost.
	for _, s := range []float64{-1.0, 1.0} {
		mbkhoAddHydraulicCyl(mats,
			mbkhoVec3{s * (sp.chassisHalfW + 0.02), kpY0 + 0.16, sp.stabZ - 0.04},
			mbkhoVec3{s * 0.18, kpY0 + 0.16, kpZ - 0.14},
			0.042, 0.024, 0.56)
	}

	// Deterministic slight swing angle from seed for natural parked/working posture.
	swingYaw := rng.rangeF(-0.14, 0.14)
	bucketJitter := rng.rangeF(-0.07, 0.07)

	kpPivot := mbkhoVec3{0, kpY0 + 0.22, kpZ - 0.12}
	toWorld := func(localY, localBack float64) mbkhoVec3 {
		// localBack >= 0 extends toward -Z; rotate around Y at kpPivot.
		v := mbkhoRotY(mbkhoVec3{0, localY - kpPivot.y, -localBack}, swingYaw)
		return mbkhoVec3{kpPivot.x + v.x, kpPivot.y + v.y, kpPivot.z + v.z}
	}

	// 2-stage backhoe kinematics driven by dig in [0, 1]:
	// dig = 0.0: folded transport stance (boom raised high, dipper tucked back in).
	// dig = 1.0: extended digging stance (boom pitched outward, dipper extended, bucket poised low).
	boomAng := 1.24 - dig*0.58 // radians above horizontal (-Z backward)
	dipperAng := -1.42 + dig*0.62

	// Boom has a curved banana-style mid-knee for trench-edge clearance.
	kneeBack := sp.boomLen * 0.52 * math.Cos(boomAng+0.18)
	kneeY := kpPivot.y + sp.boomLen*0.52*math.Sin(boomAng+0.18)

	apexBack := sp.boomLen * math.Cos(boomAng)
	apexY := kpPivot.y + sp.boomLen*math.Sin(boomAng)

	wristBack := apexBack + sp.dipperLen*math.Cos(dipperAng)
	wristY := apexY + sp.dipperLen*math.Sin(dipperAng)
	if wristY < 0.44 {
		wristY = 0.44
	}

	pBase := kpPivot
	pKnee := toWorld(kneeY, kneeBack)
	pApex := toWorld(apexY, apexBack)
	pWrist := toWorld(wristY, wristBack)

	// Stage 1: Heavy painted main backhoe boom (2-segment banana curve).
	boomW := 0.095
	boomH := 0.125
	if sp.heavyRockLips {
		boomW = 0.115
		boomH = 0.155
	}
	mbkhoAddOrientedBox(mats.paint, pBase, pKnee, boomW, boomH)
	mbkhoAddOrientedBox(mats.paint, pKnee, pApex, boomW*0.86, boomH*0.88)

	// Boom lift hydraulic cylinder (from kingpost top to boom knee underside).
	pLiftBase := toWorld(kpY1+0.04, 0.06)
	pLiftTip := toWorld(kneeY-0.14, kneeBack+0.04)
	mbkhoAddHydraulicCyl(mats, pLiftBase, pLiftTip, 0.068, 0.040, 0.56)

	// Boom apex pivot pin.
	pinOff := mbkhoRotY(mbkhoVec3{boomW + 0.05, 0, 0}, swingYaw)
	mbkhoAddCylinder(mats.chrome,
		mbkhoSub3(pApex, pinOff),
		mbkhoAdd3(pApex, pinOff),
		0.040, 0.040, 8, true)

	// Stage 2: Dark steel dipper stick (crowd arm) hinged at boom apex.
	dipW := boomW * 0.72
	dipH := boomH * 0.72
	// Upper tail extension of dipper stick above pivot for crowd cylinder leverage.
	tailBack := apexBack - 0.34*math.Cos(dipperAng)
	tailY := apexY - 0.34*math.Sin(dipperAng)
	pDipTail := toWorld(tailY, tailBack)
	mbkhoAddOrientedBox(mats.steel, pDipTail, pApex, dipW, dipH*0.85)
	mbkhoAddOrientedBox(mats.steel, pApex, pWrist, dipW, dipH)

	// Crowd hydraulic cylinder mounted along top of main boom to dipper tail.
	pCrowdBase := toWorld(kneeY+0.14, kneeBack-0.12)
	mbkhoAddHydraulicCyl(mats, pCrowdBase, pDipTail, 0.056, 0.032, 0.54)

	// Stage 3: Bucket curl hydraulic cylinder along dipper stick + linkage dog-bone.
	pCurlBase := toWorld(apexY+0.06, apexBack+0.18)
	pLinkJoint := toWorld(wristY+0.24, wristBack-0.12)
	mbkhoAddHydraulicCyl(mats, pCurlBase, pLinkJoint, 0.048, 0.028, 0.56)
	mbkhoAddOrientedBox(mats.steel, pLinkJoint, pWrist, 0.035, 0.035)

	// Wrist pivot pin.
	wPin := mbkhoRotY(mbkhoVec3{dipW + 0.05, 0, 0}, swingYaw)
	mbkhoAddCylinder(mats.chrome,
		mbkhoSub3(pWrist, wPin),
		mbkhoAdd3(pWrist, wPin),
		0.034, 0.034, 8, true)

	// Toothed dark steel excavator digging bucket.
	mbkhoAddRearBucket(mats, pWrist, swingYaw, dig, bucketJitter, sp)
}

func mbkhoAddRearBucket(mats *mbkhoMats, wrist mbkhoVec3, swingYaw, dig, jitter float64, sp mbkhoSpec) {
	halfW := 0.5 * sp.rearBucketW
	bD := sp.rearBucketD
	curl := 0.35 + dig*0.65 + jitter

	// Transform local bucket coordinates (lx, ly, lz) into world coordinates around wrist.
	pt := func(lx, ly, lz float64) mbkhoVec3 {
		c, s := math.Cos(curl), math.Sin(curl)
		ry := ly*c - lz*s
		rz := ly*s + lz*c
		w := mbkhoRotY(mbkhoVec3{lx, ry, rz}, swingYaw)
		y := wrist.y + w.y
		if y < 0.06 {
			y = 0.06
		}
		return mbkhoVec3{wrist.x + w.x, y, wrist.z + w.z}
	}

	// Curved bucket shell made from 3 segmented dark steel plates (back, heel, floor).
	pTop := pt(0, 0.02, 0.04)
	pHeel := pt(0, -bD*0.58, -bD*0.26)
	pMid := pt(0, -bD*0.84, bD*0.18)
	pLip := pt(0, -bD*0.56, bD*0.64)

	mbkhoAddOrientedBox(mats.steel, pTop, pHeel, halfW, 0.032)
	mbkhoAddOrientedBox(mats.steel, pHeel, pMid, halfW, 0.034)
	mbkhoAddOrientedBox(mats.steel, pMid, pLip, halfW, 0.034)

	// Left and right bucket side cheeks.
	for _, s := range []float64{-1.0, 1.0} {
		sx := s * (halfW - 0.018)
		s0 := pt(sx, 0.02, 0.04)
		s1 := pt(sx, -bD*0.58, -bD*0.26)
		s2 := pt(sx, -bD*0.84, bD*0.18)
		s3 := pt(sx, -bD*0.56, bD*0.64)
		if s > 0 {
			mbkhoAddQuad(mats.steel, s0, s1, s2, s3)
			mbkhoAddQuad(mats.steel, s0, s3, s2, s1)
		} else {
			mbkhoAddQuad(mats.steel, s0, s3, s2, s1)
			mbkhoAddQuad(mats.steel, s0, s1, s2, s3)
		}
	}

	// Forged excavator digging teeth along the bucket cutting edge.
	nTeeth := sp.rearTeeth
	if nTeeth < 2 {
		nTeeth = 2
	}
	for i := 0; i < nTeeth; i++ {
		t := float64(i) / float64(nTeeth-1)
		tx := -halfW + 0.05 + t*(sp.rearBucketW-0.10)
		t0 := pt(tx, -bD*0.56, bD*0.60)
		t1 := pt(tx, -bD*0.44, bD*0.86)
		mbkhoAddOrientedBox(mats.steel, t0, t1, 0.024, 0.024)
	}
}

func mbkhoAddHydraulicCyl(mats *mbkhoMats, p0, p1 mbkhoVec3, barrelR, rodR, barrelFrac float64) {
	axis := mbkhoSub3(p1, p0)
	if mbkhoLen3(axis) <= 1e-5 {
		return
	}
	mid := mbkhoAdd3(p0, mbkhoScale3(axis, barrelFrac))
	// Dark steel outer barrel.
	mbkhoAddCylinder(mats.steel, p0, mid, barrelR, barrelR, 10, true)
	// Gland seal collar ring.
	glandEnd := mbkhoAdd3(p0, mbkhoScale3(axis, math.Min(barrelFrac+0.06, 0.95)))
	mbkhoAddCylinder(mats.steel, mid, glandEnd, barrelR*1.12, barrelR*1.12, 10, true)
	// Shiny chrome hydraulic piston rod.
	mbkhoAddCylinder(mats.chrome, mid, p1, rodR, rodR, 10, true)
}

// ---------------------------------------------------------------------------
// Geometry Primitives (Right-Handed Outward Normals & Clean UVs)
// ---------------------------------------------------------------------------

func mbkhoAddBox(m *mbkhoSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}

	addQuad := func(p0, p1, p2, p3 mbkhoVec3, nx, ny, nz float64) {
		i0 := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		i1 := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		i2 := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		i3 := m.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	// +Z front
	addQuad(mbkhoVec3{x0, y0, z1}, mbkhoVec3{x1, y0, z1}, mbkhoVec3{x1, y1, z1}, mbkhoVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addQuad(mbkhoVec3{x1, y0, z0}, mbkhoVec3{x0, y0, z0}, mbkhoVec3{x0, y1, z0}, mbkhoVec3{x1, y1, z0}, 0, 0, -1)
	// +Y top
	addQuad(mbkhoVec3{x0, y1, z1}, mbkhoVec3{x1, y1, z1}, mbkhoVec3{x1, y1, z0}, mbkhoVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addQuad(mbkhoVec3{x0, y0, z0}, mbkhoVec3{x1, y0, z0}, mbkhoVec3{x1, y0, z1}, mbkhoVec3{x0, y0, z1}, 0, -1, 0)
	// +X right
	addQuad(mbkhoVec3{x1, y0, z1}, mbkhoVec3{x1, y0, z0}, mbkhoVec3{x1, y1, z0}, mbkhoVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addQuad(mbkhoVec3{x0, y0, z0}, mbkhoVec3{x0, y0, z1}, mbkhoVec3{x0, y1, z1}, mbkhoVec3{x0, y1, z0}, -1, 0, 0)
}

func mbkhoAddOrientedBox(m *mbkhoSubmesh, p0, p1 mbkhoVec3, halfW, halfH float64) {
	axis := mbkhoSub3(p1, p0)
	length := mbkhoLen3(axis)
	if length <= 1e-7 || halfW <= 1e-7 || halfH <= 1e-7 {
		return
	}
	dir := mbkhoScale3(axis, 1.0/length)
	sideRef := mbkhoVec3{1, 0, 0}
	if math.Abs(mbkhoDot3(dir, sideRef)) > 0.92 {
		sideRef = mbkhoVec3{0, 0, 1}
	}
	vAxis := mbkhoNorm3(mbkhoCross3(dir, sideRef))
	uAxis := mbkhoNorm3(mbkhoCross3(vAxis, dir))

	u := mbkhoScale3(uAxis, halfW)
	v := mbkhoScale3(vAxis, halfH)

	b := [4]mbkhoVec3{
		mbkhoSub3(mbkhoSub3(p0, u), v),
		mbkhoSub3(mbkhoAdd3(p0, u), v),
		mbkhoAdd3(mbkhoAdd3(p0, u), v),
		mbkhoAdd3(mbkhoSub3(p0, u), v),
	}
	t := [4]mbkhoVec3{
		mbkhoSub3(mbkhoSub3(p1, u), v),
		mbkhoSub3(mbkhoAdd3(p1, u), v),
		mbkhoAdd3(mbkhoAdd3(p1, u), v),
		mbkhoAdd3(mbkhoSub3(p1, u), v),
	}

	// Four side faces around the beam axis.
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mbkhoAddQuad(m, b[i], b[ni], t[ni], t[i])
	}
	// End caps at p1 (+dir) and p0 (-dir).
	mbkhoAddQuad(m, t[0], t[1], t[2], t[3])
	mbkhoAddQuad(m, b[3], b[2], b[1], b[0])
}

func mbkhoAddFrustum(m *mbkhoSubmesh, x0, y0, z0, hx0, hz0, x1, y1, z1, hx1, hz1 float64) {
	if y1 <= y0+1e-7 {
		return
	}
	b := [4]mbkhoVec3{
		{x0 - hx0, y0, z0 + hz0},
		{x0 + hx0, y0, z0 + hz0},
		{x0 + hx0, y0, z0 - hz0},
		{x0 - hx0, y0, z0 - hz0},
	}
	t := [4]mbkhoVec3{
		{x1 - hx1, y1, z1 + hz1},
		{x1 + hx1, y1, z1 + hz1},
		{x1 + hx1, y1, z1 - hz1},
		{x1 - hx1, y1, z1 - hz1},
	}

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		mbkhoAddQuad(m, b[i], b[ni], t[ni], t[i])
	}
	mbkhoAddQuad(m, t[0], t[1], t[2], t[3])
	mbkhoAddQuad(m, b[3], b[2], b[1], b[0])
}

func mbkhoAddQuad(m *mbkhoSubmesh, p0, p1, p2, p3 mbkhoVec3) {
	e1 := mbkhoSub3(p1, p0)
	e2 := mbkhoSub3(p3, p0)
	n := mbkhoNorm3(mbkhoCross3(e1, e2))
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mbkhoAddCylinder(m *mbkhoSubmesh, p0, p1 mbkhoVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mbkhoSub3(p1, p0)
	length := mbkhoLen3(axis)
	if length <= 1e-7 {
		return
	}
	dir := mbkhoScale3(axis, 1.0/length)
	up := mbkhoVec3{0, 1, 0}
	if math.Abs(mbkhoDot3(dir, up)) > 0.92 {
		up = mbkhoVec3{1, 0, 0}
	}
	uAxis := mbkhoNorm3(mbkhoCross3(up, dir))
	vAxis := mbkhoCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbkhoAdd3(mbkhoScale3(uAxis, ca), mbkhoScale3(vAxis, sa))
		n := mbkhoNorm3(mbkhoAdd3(rad, mbkhoScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := mbkhoAdd3(p0, mbkhoScale3(rad, r0))
		q1 := mbkhoAdd3(p1, mbkhoScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capEnds {
		addCap := func(center, normal mbkhoVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := mbkhoAdd3(mbkhoScale3(uAxis, ca), mbkhoScale3(vAxis, sa))
				q := mbkhoAdd3(center, mbkhoScale3(rad, r))
				pts[j] = m.addVertex(q.x, q.y, q.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				if flip {
					m.addTri(ci, pts[jn], pts[j])
				} else {
					m.addTri(ci, pts[j], pts[jn])
				}
			}
		}
		addCap(p0, mbkhoScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

// ---------------------------------------------------------------------------
// Vector Math, Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

func mbkhoAdd3(a, b mbkhoVec3) mbkhoVec3 { return mbkhoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbkhoSub3(a, b mbkhoVec3) mbkhoVec3 { return mbkhoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbkhoScale3(a mbkhoVec3, s float64) mbkhoVec3 {
	return mbkhoVec3{a.x * s, a.y * s, a.z * s}
}
func mbkhoDot3(a, b mbkhoVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mbkhoCross3(a, b mbkhoVec3) mbkhoVec3 {
	return mbkhoVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mbkhoLen3(a mbkhoVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mbkhoNorm3(a mbkhoVec3) mbkhoVec3 {
	l := mbkhoLen3(a)
	if l <= 1e-12 {
		return mbkhoVec3{0, 1, 0}
	}
	return mbkhoScale3(a, 1.0/l)
}
func mbkhoRotY(v mbkhoVec3, ang float64) mbkhoVec3 {
	c, s := math.Cos(ang), math.Sin(ang)
	return mbkhoVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

type mbkhoRNG struct{ state uint64 }

func mbkhoNewRNG(seed int64) *mbkhoRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbkhoRNG{state: s}
}

func (r *mbkhoRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mbkhoRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbkhoRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mbkhoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbkhoSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbkhoHexLinear(hex uint32) [3]float64 {
	r := mbkhoSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := mbkhoSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := mbkhoSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func mbkhoCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mbkhoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbackhoe-*.tmp")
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
