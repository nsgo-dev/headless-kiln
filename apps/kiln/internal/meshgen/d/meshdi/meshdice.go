package meshdi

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
	mdicDefaultStyle    = "rpg"
	mdicDefaultScale    = 1.0
	mdicDefaultTray     = true
	mdicDefaultSegments = 24
	mdicDefaultSeed     = int64(1)

	mdicMinSegments = 8
	mdicMaxSegments = 48
)

var MeshdiceCommand = &clikit.Command{
	Name:    "meshdice",
	Summary: "Generate procedural tabletop RPG polyhedral dice sets, casino craps dice with shaker cup, and tavern bone dice GLBs",
	Define:  mdicDefine,
}

type mdicOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	scale    float64
	tray     bool
	segments int
	seed     int64
}

type mdicReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Scale     float64    `json:"scale"`
	Tray      bool       `json:"tray"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	DiceCount int        `json:"diceCount"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdicResult struct {
	clikit.Result
	mdicReport
}

func mdicDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		scale    float64
		tray     bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdicDefaultStyle, "dice set `style`: rpg, casino, or tavern")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 = style default)")
	fs.Float64Var(&scale, "scale", mdicDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&tray, "tray", mdicDefaultTray, "include tray, shaker cup, chips, or tavern cup and coins")
	fs.IntVar(&segments, "segments", mdicDefaultSegments, "radial `segments` for cups, chips, coins, and pips (8..48)")
	fs.Int64Var(&seed, "seed", mdicDefaultSeed, "deterministic PRNG `seed` for dice orientation and scatter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dice takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dice needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "rpg", "casino", "tavern":
		default:
			return clikit.Usagef("-style must be rpg, casino, or tavern, got %q", style)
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
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if segments < mdicMinSegments || segments > mdicMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mdicMinSegments, mdicMaxSegments, segments)
		}

		opts := mdicOptions{
			style:    style,
			width:    width,
			depth:    depth,
			height:   height,
			scale:    scale,
			tray:     tray,
			segments: segments,
			seed:     seed,
		}

		rep, err := mdicWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdicResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdice"},
			mdicReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, dice=%d, tray=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.DiceCount, rep.Tray, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Submesh & Material Slots
// ---------------------------------------------------------------------------

type mdicSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdicSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mdicNormalize3(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mdicSubmesh) addTri(a, b, c math3d.Vec3, uva, uvb, uvc math3d.Vec2) {
	n := mdicNormalize3(mdicCross3(mdicSub3(b, a), mdicSub3(c, a)))
	i0 := s.addVertex(a, n, uva)
	i1 := s.addVertex(b, n, uvb)
	i2 := s.addVertex(c, n, uvc)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mdicSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mdicNormalize3(mdicCross3(mdicSub3(b, a), mdicSub3(c, a)))
	i0 := s.addVertex(a, n, math3d.Vec2{X: 0, Y: 0})
	i1 := s.addVertex(b, n, math3d.Vec2{X: 1, Y: 0})
	i2 := s.addVertex(c, n, math3d.Vec2{X: 1, Y: 1})
	i3 := s.addVertex(d, n, math3d.Vec2{X: 0, Y: 1})
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mdicSubmesh) addPolygon(verts []math3d.Vec3) {
	if len(verts) < 3 {
		return
	}
	// Compute planar normal via Newell's method for numerical robustness.
	var nx, ny, nz float64
	for i := range verts {
		curr := verts[i]
		next := verts[(i+1)%len(verts)]
		nx += float64(curr.Y-next.Y) * float64(curr.Z+next.Z)
		ny += float64(curr.Z-next.Z) * float64(curr.X+next.X)
		nz += float64(curr.X-next.X) * float64(curr.Y+next.Y)
	}
	n := mdicNormalize3(mdicV3(nx, ny, nz))
	uAxis, vAxis := mdicBasisFromNormal(n)

	// Compute centroid and max radius for clean planar UVs.
	var cx, cy, cz float64
	for _, v := range verts {
		cx += float64(v.X)
		cy += float64(v.Y)
		cz += float64(v.Z)
	}
	inv := 1.0 / float64(len(verts))
	center := mdicV3(cx*inv, cy*inv, cz*inv)

	maxR := 1e-4
	for _, v := range verts {
		d := mdicLen3(mdicSub3(v, center))
		if d > maxR {
			maxR = d
		}
	}

	cIdx := s.addVertex(center, n, math3d.Vec2{X: 0.5, Y: 0.5})
	ring := make([]uint32, len(verts))
	for i, v := range verts {
		rel := mdicSub3(v, center)
		u := 0.5 + 0.5*mdicDot3(rel, uAxis)/maxR
		vv := 0.5 + 0.5*mdicDot3(rel, vAxis)/maxR
		ring[i] = s.addVertex(v, n, math3d.Vec2{X: float32(u), Y: float32(vv)})
	}
	for i := range verts {
		s.indices = append(s.indices, cIdx, ring[i], ring[(i+1)%len(verts)])
	}
}

type mdicMatSlot struct {
	sub *mdicSubmesh
	mat scenemodel.Material
}

type mdicSceneBuilder struct {
	slots []*mdicMatSlot
}

func (b *mdicSceneBuilder) addSlot(mat scenemodel.Material) *mdicSubmesh {
	sub := &mdicSubmesh{}
	b.slots = append(b.slots, &mdicMatSlot{sub: sub, mat: mat})
	return sub
}

func (b *mdicSceneBuilder) allSubmeshes() []*mdicSubmesh {
	out := make([]*mdicSubmesh, len(b.slots))
	for i, sl := range b.slots {
		out[i] = sl.sub
	}
	return out
}

// ---------------------------------------------------------------------------
// Top-Level Model Builder & GLB Writer
// ---------------------------------------------------------------------------

func mdicBuildModel(opts mdicOptions) (*scenemodel.Built, mdicReport, error) {
	if opts.scale <= 0 || math.IsNaN(opts.scale) || math.IsInf(opts.scale, 0) {
		return nil, mdicReport{}, fmt.Errorf("gen mesh dice: invalid scale %v", opts.scale)
	}
	if opts.segments < mdicMinSegments || opts.segments > mdicMaxSegments {
		return nil, mdicReport{}, fmt.Errorf("gen mesh dice: invalid segments %d", opts.segments)
	}

	b := &mdicSceneBuilder{}
	rng := mdicNewRNG(opts.seed)
	diceCount := 0

	switch opts.style {
	case "rpg":
		diceCount = mdicBuildRPG(opts, rng, b)
	case "casino":
		diceCount = mdicBuildCasino(opts, rng, b)
	case "tavern":
		diceCount = mdicBuildTavern(opts, rng, b)
	default:
		return nil, mdicReport{}, fmt.Errorf("gen mesh dice: unsupported style %q", opts.style)
	}

	mdicFitScaleAndGround(b.allSubmeshes(), opts.width, opts.depth, opts.height, opts.scale)

	parts := make([]scenemodel.Part, 0, len(b.slots))
	matNames := make([]string, 0, len(b.slots))
	for _, sl := range b.slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "dice_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdicReport{}, fmt.Errorf("gen mesh dice: build scene graph: %w", err)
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
	bMin = mdicCleanVec3(bMin)
	bMax = mdicCleanVec3(bMax)

	rep := mdicReport{
		Style:     opts.style,
		Width:     bMax[0] - bMin[0],
		Depth:     bMax[2] - bMin[2],
		Height:    bMax[1] - bMin[1],
		Scale:     opts.scale,
		Tray:      opts.tray,
		Segments:  opts.segments,
		Seed:      opts.seed,
		DiceCount: diceCount,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mdicWriteGLB(outPath string, opts mdicOptions) (mdicReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdicReport{}, errors.New("gen mesh dice: output path is required")
	}
	built, rep, err := mdicBuildModel(opts)
	if err != nil {
		return mdicReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdicReport{}, fmt.Errorf("gen mesh dice: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdicReport{}, fmt.Errorf("gen mesh dice: mkdir: %w", err)
	}
	if err := mdicWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdicReport{}, fmt.Errorf("gen mesh dice: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: RPG (7-Piece Polyhedral Set + Hexagonal Walnut Dice Tray)
// ---------------------------------------------------------------------------

func mdicBuildRPG(opts mdicOptions, rng *mdicRNG, b *mdicSceneBuilder) int {
	walnut := b.addSlot(scenemodel.Material{
		Name:      "walnut_wood",
		BaseColor: mdicSRGBVec4(0.32, 0.19, 0.11),
		Roughness: 0.44,
		Metallic:  0.04,
	})
	felt := b.addSlot(scenemodel.Material{
		Name:      "velvet_felt",
		BaseColor: mdicSRGBVec4(0.08, 0.28, 0.16),
		Roughness: 0.92,
		Metallic:  0.0,
	})
	sapphire := b.addSlot(scenemodel.Material{
		Name:      "sapphire_resin",
		BaseColor: mdicSRGBVec4(0.11, 0.26, 0.64),
		Roughness: 0.14,
		Metallic:  0.08,
	})
	amber := b.addSlot(scenemodel.Material{
		Name:      "amber_resin",
		BaseColor: mdicSRGBVec4(0.76, 0.34, 0.08),
		Roughness: 0.16,
		Metallic:  0.08,
	})
	gold := b.addSlot(scenemodel.Material{
		Name:      "burnished_gold",
		BaseColor: mdicSRGBVec4(0.86, 0.68, 0.24),
		Roughness: 0.24,
		Metallic:  0.94,
	})

	floorY := 0.0
	if opts.tray {
		floorY = mdicAddHexWalnutTray(walnut, felt, gold, 0.135, 0.036, opts.segments)
	}

	pipSegs := mdicClampInt(opts.segments/2, 8, 16)
	jitter := func(amp float64) float64 { return rng.rangeF(-amp, amp) }

	// 1. d20 (Hero Icosahedron) near center.
	mdicAddD20(sapphire, gold, mdicV3(0.0+jitter(0.004), floorY, -0.004+jitter(0.004)), 0.0155, rng.rangeF(0, 2*math.Pi), pipSegs)

	// 2. d12 (Dodecahedron) front-left.
	mdicAddD12(amber, gold, mdicV3(-0.048+jitter(0.004), floorY, 0.026+jitter(0.004)), 0.0145, rng.rangeF(0, 2*math.Pi), pipSegs)

	// 3. d10 (Pentagonal Trapezohedron) front-right.
	mdicAddD10(sapphire, gold, mdicV3(0.050+jitter(0.004), floorY, 0.024+jitter(0.004)), 0.014, rng.rangeF(0, 2*math.Pi), pipSegs)

	// 4. d% (Percentile Pentagonal Trapezohedron) back-right.
	mdicAddD10(amber, gold, mdicV3(0.044+jitter(0.004), floorY, -0.038+jitter(0.004)), 0.014, rng.rangeF(0, 2*math.Pi), pipSegs)

	// 5. d8 (Octahedron) back-left.
	mdicAddD8(sapphire, gold, mdicV3(-0.046+jitter(0.004), floorY, -0.036+jitter(0.004)), 0.0145, rng.rangeF(0, 2*math.Pi), pipSegs)

	// 6. d6 (Beveled Cube with Gold Pips) right-front.
	mdicAddD6(amber, gold, mdicV3(0.004+jitter(0.004), floorY, 0.052+jitter(0.004)), 0.017, 0.0014, rng.rangeF(0, 2*math.Pi), pipSegs, false)

	// 7. d4 (Tetrahedron) back-center.
	mdicAddD4(sapphire, gold, mdicV3(-0.002+jitter(0.004), floorY, -0.056+jitter(0.004)), 0.021, rng.rangeF(0, 2*math.Pi))

	return 7
}

// mdicAddHexWalnutTray builds a hexagonal walnut dice tray with beveled rim,
// brass corner inlay brackets, bottom feet, and velvet felt floor/inner walls.
// Returns the Y coordinate of the interior felt floor surface.
func mdicAddHexWalnutTray(wood, felt, brass *mdicSubmesh, outerR, totalH float64, segs int) float64 {
	const sides = 6
	footH := 0.003
	baseThick := 0.008
	feltThick := 0.002
	wallThick := 0.018
	bevel := 0.0035
	innerR := outerR - wallThick
	floorY := footH + baseThick + feltThick

	// Six low feet underneath tray corners.
	footSegs := mdicClampInt(segs/2, 8, 16)
	for i := 0; i < sides; i++ {
		ang := float64(i) * math.Pi / 3.0
		fx := (outerR - 0.016) * math.Cos(ang)
		fz := (outerR - 0.016) * math.Sin(ang)
		mdicAddCylinder(wood, mdicV3(fx, 0, fz), mdicV3(fx, footH, fz), 0.008, 0.009, footSegs, true, true)
	}

	// Solid walnut hexagonal base slab.
	mdicAddHexPrism(wood, footH, footH+baseThick, outerR, outerR)

	// Six walnut wall segments with beveled top rim.
	yBot := footH + baseThick
	yTop := totalH
	yBev := yTop - bevel
	for i := 0; i < sides; i++ {
		a0 := float64(i) * math.Pi / 3.0
		a1 := float64((i+1)%sides) * math.Pi / 3.0
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0Bot := mdicV3(outerR*c0, yBot, outerR*s0)
		o1Bot := mdicV3(outerR*c1, yBot, outerR*s1)
		o0Bev := mdicV3(outerR*c0, yBev, outerR*s0)
		o1Bev := mdicV3(outerR*c1, yBev, outerR*s1)

		o0Top := mdicV3((outerR-bevel)*c0, yTop, (outerR-bevel)*s0)
		o1Top := mdicV3((outerR-bevel)*c1, yTop, (outerR-bevel)*s1)
		i0Top := mdicV3((innerR+bevel)*c0, yTop, (innerR+bevel)*s0)
		i1Top := mdicV3((innerR+bevel)*c1, yTop, (innerR+bevel)*s1)

		i0Bev := mdicV3(innerR*c0, yBev, innerR*s0)
		i1Bev := mdicV3(innerR*c1, yBev, innerR*s1)
		i0Bot := mdicV3(innerR*c0, floorY, innerR*s0)
		i1Bot := mdicV3(innerR*c1, floorY, innerR*s1)

		// Outer vertical face (outward normal).
		wood.addQuad(o0Bot, o0Bev, o1Bev, o1Bot)
		// Outer top bevel.
		wood.addQuad(o0Bev, o0Top, o1Top, o1Bev)
		// Flat top rail.
		wood.addQuad(o0Top, i0Top, i1Top, o1Top)
		// Inner top bevel.
		wood.addQuad(i0Top, i0Bev, i1Bev, i1Top)
		// Inner felt-lined wall.
		felt.addQuad(i0Bev, i0Bot, i1Bot, i1Bev)
	}

	// Recessed hexagonal velvet felt floor pad.
	mdicAddHexPrism(felt, footH+baseThick, floorY, innerR+0.0005, innerR+0.0005)

	// Burnished brass miter corner studs on the top rim.
	studR := 0.0032
	midR := 0.5 * (outerR + innerR)
	for i := 0; i < sides; i++ {
		ang := float64(i) * math.Pi / 3.0
		sx := midR * math.Cos(ang)
		sz := midR * math.Sin(ang)
		mdicAddCylinder(brass, mdicV3(sx, yTop-0.0005, sz), mdicV3(sx, yTop+0.0012, sz), studR, studR*0.85, footSegs, false, true)
	}

	return floorY
}

// ---------------------------------------------------------------------------
// Style 2: Casino (Ruby Craps Dice + Leather Shaker Cup + Casino Chips)
// ---------------------------------------------------------------------------

func mdicBuildCasino(opts mdicOptions, rng *mdicRNG, b *mdicSceneBuilder) int {
	ruby := b.addSlot(scenemodel.Material{
		Name:      "ruby_dice_acrylic",
		BaseColor: mdicSRGBVec4Alpha(0.76, 0.05, 0.09, 0.88),
		Roughness: 0.08,
		Metallic:  0.04,
	})
	whitePip := b.addSlot(scenemodel.Material{
		Name:      "pip_inlay_white",
		BaseColor: mdicSRGBVec4(0.95, 0.94, 0.91),
		Roughness: 0.25,
		Metallic:  0.02,
	})
	leather := b.addSlot(scenemodel.Material{
		Name:      "stitched_leather",
		BaseColor: mdicSRGBVec4(0.20, 0.10, 0.07),
		Roughness: 0.64,
		Metallic:  0.03,
	})
	stitch := b.addSlot(scenemodel.Material{
		Name:      "leather_stitch_tan",
		BaseColor: mdicSRGBVec4(0.76, 0.60, 0.36),
		Roughness: 0.72,
		Metallic:  0.02,
	})
	brass := b.addSlot(scenemodel.Material{
		Name:      "casino_brass",
		BaseColor: mdicSRGBVec4(0.84, 0.66, 0.25),
		Roughness: 0.22,
		Metallic:  0.94,
	})
	baize := b.addSlot(scenemodel.Material{
		Name:      "baize_felt",
		BaseColor: mdicSRGBVec4(0.06, 0.34, 0.18),
		Roughness: 0.90,
		Metallic:  0.0,
	})

	floorY := 0.0
	if opts.tray {
		// Casino craps baize felt mat with stitched leather border trim.
		matThick := 0.005
		mdicAddBeveledRectPad(baize, leather, 0.24, 0.17, matThick, 0.004)
		floorY = matThick

		// Stitched leather dice shaker cup on the left side.
		cupCenter := mdicV3(-0.058, floorY, -0.012)
		mdicAddLeatherShakerCup(leather, stitch, baize, brass, cupCenter, 0.031, 0.039, 0.092, opts.segments)

		// Two neat casino chip stacks on the back-right.
		chipR := 0.0195
		chipH := 0.0033
		stack1 := mdicV3(0.058, floorY, -0.034)
		for i := 0; i < 6; i++ {
			y0 := floorY + float64(i)*chipH
			ox := rng.rangeF(-0.0006, 0.0006)
			oz := rng.rangeF(-0.0006, 0.0006)
			bodyMat := ruby
			if i%2 == 1 {
				bodyMat = leather
			}
			mdicAddCasinoChip(bodyMat, whitePip, brass, mdicV3(float64(stack1.X)+ox, y0, float64(stack1.Z)+oz), chipR, chipH, opts.segments)
		}
		stack2 := mdicV3(0.082, floorY, 0.008)
		for i := 0; i < 4; i++ {
			y0 := floorY + float64(i)*chipH
			ox := rng.rangeF(-0.0006, 0.0006)
			oz := rng.rangeF(-0.0006, 0.0006)
			mdicAddCasinoChip(brass, whitePip, ruby, mdicV3(float64(stack2.X)+ox, y0, float64(stack2.Z)+oz), chipR, chipH, opts.segments)
		}
	}

	pipSegs := mdicClampInt(opts.segments/2, 8, 16)
	dieSize := 0.019 // Regulation 19mm casino craps die.
	yaw1 := 0.32 + rng.rangeF(-0.28, 0.28)
	yaw2 := -0.45 + rng.rangeF(-0.28, 0.28)
	mdicAddD6(ruby, whitePip, mdicV3(0.016+rng.rangeF(-0.003, 0.003), floorY, 0.024+rng.rangeF(-0.003, 0.003)), dieSize, 0.0004, yaw1, pipSegs, true)
	mdicAddD6(ruby, whitePip, mdicV3(0.044+rng.rangeF(-0.003, 0.003), floorY, 0.038+rng.rangeF(-0.003, 0.003)), dieSize, 0.0004, yaw2, pipSegs, true)

	return 2
}

func mdicAddLeatherShakerCup(leather, stitch, felt, brass *mdicSubmesh, baseCenter math3d.Vec3, rBot, rTop, height float64, segs int) {
	wall := 0.0045
	baseThick := 0.007
	// Outer tapered profile with rolled lip rim at top.
	profile := [][2]float64{
		{0.0, 0.0},
		{rBot - 0.002, 0.0},
		{rBot, 0.003},
		{rBot + (rTop-rBot)*0.35, height * 0.35},
		{rBot + (rTop-rBot)*0.72, height * 0.72},
		{rTop, height - 0.007},
		{rTop + 0.0028, height - 0.0035},
		{rTop + 0.0018, height},
		{rTop - wall*0.5, height},
		{rTop - wall, height - 0.004},
		{rBot - wall, baseThick + 0.002},
		{0.0, baseThick + 0.002},
	}
	mdicAddLathe(leather, baseCenter, profile, segs)

	// Interior felt floor pad.
	mdicAddCylinder(felt, mdicV3(float64(baseCenter.X), float64(baseCenter.Y)+baseThick, float64(baseCenter.Z)),
		mdicV3(float64(baseCenter.X), float64(baseCenter.Y)+baseThick+0.0025, float64(baseCenter.Z)),
		rBot-wall-0.0005, rBot-wall-0.0005, segs, false, true)

	// Internal trip ridges (authentic casino shaker cup baffles).
	for _, frac := range []float64{0.34, 0.62} {
		ry := float64(baseCenter.Y) + height*frac
		rIn := (rBot + (rTop-rBot)*frac) - wall
		mdicAddTorusRing(leather, mdicV3(float64(baseCenter.X), ry, float64(baseCenter.Z)), rIn-0.0012, 0.0014, segs, 8)
	}

	// Stitched collar rings near top lip and base + vertical seam line.
	for _, frac := range []float64{0.10, 0.87} {
		ry := float64(baseCenter.Y) + height*frac
		rOut := rBot + (rTop-rBot)*frac
		mdicAddTorusRing(stitch, mdicV3(float64(baseCenter.X), ry, float64(baseCenter.Z)), rOut+0.0004, 0.0009, segs, 6)
	}

	// Decorative brass band around waist.
	waistY := float64(baseCenter.Y) + height*0.50
	waistR := 0.5 * (rBot + rTop)
	mdicAddCylinder(brass, mdicV3(float64(baseCenter.X), waistY-0.0022, float64(baseCenter.Z)),
		mdicV3(float64(baseCenter.X), waistY+0.0022, float64(baseCenter.Z)),
		waistR+0.0006, waistR+0.0008, segs, false, false)
}

func mdicAddCasinoChip(body, stripe, center *mdicSubmesh, baseCenter math3d.Vec3, r, h float64, segs int) {
	y0 := float64(baseCenter.Y)
	y1 := y0 + h
	cx, cz := float64(baseCenter.X), float64(baseCenter.Z)
	mdicAddCylinder(body, mdicV3(cx, y0, cz), mdicV3(cx, y1, cz), r, r, segs, true, true)
	// Center inlay medallion on top face.
	mdicAddCylinder(center, mdicV3(cx, y1-0.0002, cz), mdicV3(cx, y1+0.0003, cz), r*0.56, r*0.56, segs, false, true)
	// Six edge-stripe tabs around rim.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		sx := cx + (r-0.0008)*math.Cos(ang)
		sz := cz + (r-0.0008)*math.Sin(ang)
		mdicAddOrientedBox(stripe, mdicV3(sx, y0+h*0.5, sz), 0.0022, h+0.0003, 0.0038, ang)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Tavern (Carved Bone/Ivory Dice + Wooden Cup + Gold Coins)
// ---------------------------------------------------------------------------

func mdicBuildTavern(opts mdicOptions, rng *mdicRNG, b *mdicSceneBuilder) int {
	bone := b.addSlot(scenemodel.Material{
		Name:      "carved_bone",
		BaseColor: mdicSRGBVec4(0.87, 0.81, 0.68),
		Roughness: 0.48,
		Metallic:  0.02,
	})
	ebony := b.addSlot(scenemodel.Material{
		Name:      "pip_inlay_ebony",
		BaseColor: mdicSRGBVec4(0.10, 0.08, 0.07),
		Roughness: 0.62,
		Metallic:  0.04,
	})
	oak := b.addSlot(scenemodel.Material{
		Name:      "oak_wood",
		BaseColor: mdicSRGBVec4(0.36, 0.23, 0.13),
		Roughness: 0.68,
		Metallic:  0.02,
	})
	gold := b.addSlot(scenemodel.Material{
		Name:      "aged_brass_gold",
		BaseColor: mdicSRGBVec4(0.82, 0.63, 0.20),
		Roughness: 0.30,
		Metallic:  0.92,
	})
	iron := b.addSlot(scenemodel.Material{
		Name:      "forged_iron",
		BaseColor: mdicSRGBVec4(0.24, 0.24, 0.26),
		Roughness: 0.56,
		Metallic:  0.86,
	})

	floorY := 0.0
	if opts.tray {
		// Planked weathered oak tavern board.
		boardH := 0.009
		for i := -1; i <= 1; i++ {
			pz := float64(i) * 0.056
			mdicAddBeveledBox(oak, mdicV3(0, boardH*0.5, pz), 0.24, boardH, 0.053, 0.0018)
		}
		// Iron end cleats binding the tavern planks.
		mdicAddBeveledBox(iron, mdicV3(-0.108, boardH*0.5+0.0005, 0), 0.012, boardH+0.001, 0.162, 0.001)
		mdicAddBeveledBox(iron, mdicV3(0.108, boardH*0.5+0.0005, 0), 0.012, boardH+0.001, 0.162, 0.001)
		floorY = boardH

		// Turned wooden tavern dice cup with forged iron hoops.
		mdicAddWoodenTavernCup(oak, iron, mdicV3(-0.052, floorY, -0.014), 0.030, 0.038, 0.088, opts.segments)

		// Scattered & stacked medieval hammered gold coins.
		coinR := 0.0125
		coinH := 0.0024
		// Small stack of 4 coins.
		for i := 0; i < 4; i++ {
			cx := 0.068 + rng.rangeF(-0.0008, 0.0008)
			cz := -0.036 + rng.rangeF(-0.0008, 0.0008)
			mdicAddGoldCoin(gold, mdicV3(cx, floorY+float64(i)*coinH, cz), coinR, coinH, opts.segments)
		}
		// Scattered single coins.
		coinCoords := [][2]float64{
			{0.044, -0.044},
			{0.074, -0.004},
			{0.052, 0.046},
			{-0.008, -0.048},
			{-0.022, 0.052},
		}
		for _, cc := range coinCoords {
			mdicAddGoldCoin(gold, mdicV3(cc[0]+rng.rangeF(-0.003, 0.003), floorY, cc[1]+rng.rangeF(-0.003, 0.003)), coinR, coinH, opts.segments)
		}
	}

	pipSegs := mdicClampInt(opts.segments/2, 8, 16)
	// Three rustic carved bone/ivory dice with generous chamfered edges and dark pips.
	diePositions := [][3]float64{
		{0.012, 0.018, 0.018},
		{0.042, 0.022, 0.018},
		{0.022, -0.012, 0.0175},
	}
	for _, dp := range diePositions {
		x := dp[0] + rng.rangeF(-0.003, 0.003)
		z := dp[1] + rng.rangeF(-0.003, 0.003)
		yaw := rng.rangeF(0, 2*math.Pi)
		mdicAddD6(bone, ebony, mdicV3(x, floorY, z), dp[2], 0.0022, yaw, pipSegs, false)
	}

	return 3
}

func mdicAddWoodenTavernCup(wood, iron *mdicSubmesh, baseCenter math3d.Vec3, rBot, rTop, height float64, segs int) {
	wall := 0.0055
	baseThick := 0.009
	profile := [][2]float64{
		{0.0, 0.0},
		{rBot + 0.002, 0.0},
		{rBot + 0.003, 0.005},
		{rBot, 0.011},
		{rBot + (rTop-rBot)*0.45, height * 0.45},
		{rBot + (rTop-rBot)*0.78, height * 0.78},
		{rTop + 0.001, height - 0.006},
		{rTop + 0.0025, height - 0.002},
		{rTop, height},
		{rTop - wall*0.5, height},
		{rTop - wall, height - 0.004},
		{rBot - wall, baseThick},
		{0.0, baseThick},
	}
	mdicAddLathe(wood, baseCenter, profile, segs)

	// Two forged iron barrel hoops with rivets.
	rivetSegs := mdicClampInt(segs/3, 6, 12)
	for _, frac := range []float64{0.24, 0.74} {
		ry := float64(baseCenter.Y) + height*frac
		rHoop := rBot + (rTop-rBot)*frac + 0.0008
		mdicAddCylinder(iron, mdicV3(float64(baseCenter.X), ry-0.0035, float64(baseCenter.Z)),
			mdicV3(float64(baseCenter.X), ry+0.0035, float64(baseCenter.Z)),
			rHoop, rHoop+0.0004, segs, false, false)
		for i := 0; i < 6; i++ {
			ang := float64(i) * math.Pi / 3.0
			rx := float64(baseCenter.X) + (rHoop+0.001)*math.Cos(ang)
			rz := float64(baseCenter.Z) + (rHoop+0.001)*math.Sin(ang)
			mdicAddSphere(iron, mdicV3(rx, ry, rz), 0.0014, rivetSegs, 5)
		}
	}
}

func mdicAddGoldCoin(gold *mdicSubmesh, baseCenter math3d.Vec3, r, h float64, segs int) {
	cx, y0, cz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	mdicAddCylinder(gold, mdicV3(cx, y0, cz), mdicV3(cx, y0+h, cz), r, r, segs, true, true)
	// Raised hammered rim and center emblem boss.
	mdicAddTorusRing(gold, mdicV3(cx, y0+h, cz), r*0.86, h*0.24, segs, 6)
	mdicAddCylinder(gold, mdicV3(cx, y0+h, cz), mdicV3(cx, y0+h*1.28, cz), r*0.42, r*0.34, segs, false, true)
}

// ---------------------------------------------------------------------------
// Exact Polyhedral Dice Builders (d4, d6, d8, d10/d%, d12, d20)
// ---------------------------------------------------------------------------

// mdicAddD4 builds a regular tetrahedron resting on one equilateral face at basePos.Y,
// with metallic gold corner/apex inlay caps.
func mdicAddD4(body, trim *mdicSubmesh, basePos math3d.Vec3, edgeLen, yaw float64) {
	rBase := edgeLen / math.Sqrt(3.0)
	h := edgeLen * math.Sqrt(2.0/3.0)

	v := [4]math3d.Vec3{
		mdicV3(rBase*math.Cos(0), 0, rBase*math.Sin(0)),
		mdicV3(rBase*math.Cos(2*math.Pi/3), 0, rBase*math.Sin(2*math.Pi/3)),
		mdicV3(rBase*math.Cos(4*math.Pi/3), 0, rBase*math.Sin(4*math.Pi/3)),
		mdicV3(0, h, 0),
	}

	// Apply yaw and translate to basePos.
	for i := range v {
		v[i] = mdicAdd3(mdicRotY(v[i], yaw), basePos)
	}

	// Counter-clockwise outward faces.
	faces := [4][3]int{
		{0, 1, 2}, // bottom (downward normal -Y)
		{0, 3, 1},
		{1, 3, 2},
		{2, 3, 0},
	}
	// Ensure outward winding relative to centroid.
	centroid := mdicScale3(mdicAdd3(mdicAdd3(v[0], v[1]), mdicAdd3(v[2], v[3])), 0.25)
	for _, f := range faces {
		a, b, c := v[f[0]], v[f[1]], v[f[2]]
		n := mdicCross3(mdicSub3(b, a), mdicSub3(c, a))
		fc := mdicScale3(mdicAdd3(mdicAdd3(a, b), c), 1.0/3.0)
		if mdicDot3(n, mdicSub3(fc, centroid)) < 0 {
			b, c = c, b
		}
		body.addTri(a, b, c, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})

		// Metallic triangular inlay pip near each face center.
		fn := mdicNormalize3(mdicCross3(mdicSub3(b, a), mdicSub3(c, a)))
		lift := mdicScale3(fn, edgeLen*0.012)
		ia := mdicAdd3(mdicLerpV3(fc, a, 0.24), lift)
		ib := mdicAdd3(mdicLerpV3(fc, b, 0.24), lift)
		ic := mdicAdd3(mdicLerpV3(fc, c, 0.24), lift)
		trim.addTri(ia, ib, ic, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	}
}

// mdicAddD6 builds a six-sided cube die (either sharp-edged casino style or beveled RPG/tavern style)
// with authentic opposing-face 1-6 pip dot inlays on all six faces.
func mdicAddD6(body, pip *mdicSubmesh, basePos math3d.Vec3, size, bevel, yaw float64, pipSegs int, flushPips bool) {
	half := size * 0.5
	center := mdicV3(float64(basePos.X), float64(basePos.Y)+half, float64(basePos.Z))

	if bevel > 0.0005 {
		mdicAddBeveledBoxYaw(body, center, size, size, size, bevel, yaw)
	} else {
		mdicAddOrientedBox(body, center, size, size, size, yaw)
	}

	// Standard die face layout (opposite faces sum to 7):
	// +Y = 6, -Y = 1, +X = 3, -X = 4, +Z = 2, -Z = 5
	type faceDef struct {
		normal math3d.Vec3
		uAxis  math3d.Vec3
		vAxis  math3d.Vec3
		value  int
	}
	faces := []faceDef{
		{normal: mdicV3(0, 1, 0), uAxis: mdicV3(1, 0, 0), vAxis: mdicV3(0, 0, 1), value: 6},
		{normal: mdicV3(0, -1, 0), uAxis: mdicV3(1, 0, 0), vAxis: mdicV3(0, 0, -1), value: 1},
		{normal: mdicV3(1, 0, 0), uAxis: mdicV3(0, 0, -1), vAxis: mdicV3(0, 1, 0), value: 3},
		{normal: mdicV3(-1, 0, 0), uAxis: mdicV3(0, 0, 1), vAxis: mdicV3(0, 1, 0), value: 4},
		{normal: mdicV3(0, 0, 1), uAxis: mdicV3(1, 0, 0), vAxis: mdicV3(0, 1, 0), value: 2},
		{normal: mdicV3(0, 0, -1), uAxis: mdicV3(-1, 0, 0), vAxis: mdicV3(0, 1, 0), value: 5},
	}

	pipR := size * 0.095
	pipOff := size * 0.24
	pipThick := size * 0.015
	if flushPips {
		pipThick = size * 0.008
	}

	for _, f := range faces {
		n := mdicRotY(f.normal, yaw)
		u := mdicRotY(f.uAxis, yaw)
		v := mdicRotY(f.vAxis, yaw)
		coords := mdicPipLayout(f.value)
		for _, c := range coords {
			p0 := mdicAdd3(center, mdicScale3(n, half-0.0001))
			p0 = mdicAdd3(p0, mdicScale3(u, c[0]*pipOff))
			p0 = mdicAdd3(p0, mdicScale3(v, c[1]*pipOff))
			p1 := mdicAdd3(p0, mdicScale3(n, pipThick))
			mdicAddCylinder(pip, p0, p1, pipR, pipR*0.92, pipSegs, false, true)
		}
	}
}

func mdicPipLayout(val int) [][2]float64 {
	switch val {
	case 1:
		return [][2]float64{{0, 0}}
	case 2:
		return [][2]float64{{-1, -1}, {1, 1}}
	case 3:
		return [][2]float64{{-1, -1}, {0, 0}, {1, 1}}
	case 4:
		return [][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	case 5:
		return [][2]float64{{-1, -1}, {1, -1}, {0, 0}, {-1, 1}, {1, 1}}
	default: // 6
		return [][2]float64{{-1, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {1, 1}}
	}
}

// mdicAddD8 builds a regular octahedron resting flat on one triangular face.
func mdicAddD8(body, trim *mdicSubmesh, basePos math3d.Vec3, radius, yaw float64, pipSegs int) {
	verts := []math3d.Vec3{
		mdicV3(radius, 0, 0),
		mdicV3(-radius, 0, 0),
		mdicV3(0, radius, 0),
		mdicV3(0, -radius, 0),
		mdicV3(0, 0, radius),
		mdicV3(0, 0, -radius),
	}
	faces := [][]int{
		{0, 2, 4}, {4, 2, 1}, {1, 2, 5}, {5, 2, 0},
		{4, 3, 0}, {1, 3, 4}, {5, 3, 1}, {0, 3, 5},
	}
	// Align face 4 (bottom-front) normal to -Y so the d8 rests flat on a face.
	mdicEmitPolyhedronOnFace(body, trim, verts, faces, 4, basePos, yaw, radius*0.16, pipSegs)
}

// mdicAddD10 builds a geometrically exact pentagonal trapezohedron (10 planar kite faces)
// resting flat on one kite face.
func mdicAddD10(body, trim *mdicSubmesh, basePos math3d.Vec3, radius, yaw float64, pipSegs int) {
	h := radius * 1.05
	rEq := radius * 0.96
	c := math.Cos(math.Pi / 5.0)
	// Exact coplanarity condition for kite faces: d = h * (1 - cos(pi/5)) / (1 + cos(pi/5)).
	d := h * (1.0 - c) / (1.0 + c)

	verts := make([]math3d.Vec3, 12)
	verts[0] = mdicV3(0, h, 0)  // north pole
	verts[1] = mdicV3(0, -h, 0) // south pole
	for k := 0; k < 5; k++ {
		angU := float64(k) * 2.0 * math.Pi / 5.0
		angL := (float64(k) + 0.5) * 2.0 * math.Pi / 5.0
		verts[2+k] = mdicV3(rEq*math.Cos(angU), d, rEq*math.Sin(angU))
		verts[7+k] = mdicV3(rEq*math.Cos(angL), -d, rEq*math.Sin(angL))
	}

	faces := make([][]int, 0, 10)
	for k := 0; k < 5; k++ {
		u0 := 2 + k
		u1 := 2 + (k+1)%5
		l0 := 7 + k
		lPrev := 7 + (k+4)%5
		// Upper kite: N, u1, l0, u0
		faces = append(faces, []int{0, u1, l0, u0})
		// Lower kite: S, lPrev, u0, l0
		faces = append(faces, []int{1, lPrev, u0, l0})
	}
	mdicEmitPolyhedronOnFace(body, trim, verts, faces, 1, basePos, yaw, radius*0.14, pipSegs)
}

// mdicAddD12 builds a regular dodecahedron (12 regular pentagonal faces) as the dual
// of a regular icosahedron, resting flat on one pentagonal face.
func mdicAddD12(body, trim *mdicSubmesh, basePos math3d.Vec3, radius, yaw float64, pipSegs int) {
	icoV, icoF := mdicIcosahedronUnit()

	// Dual vertices are normalized centroids of the 20 icosahedron faces.
	dualV := make([]math3d.Vec3, len(icoF))
	for i, f := range icoF {
		c := mdicScale3(mdicAdd3(mdicAdd3(icoV[f[0]], icoV[f[1]]), icoV[f[2]]), 1.0/3.0)
		dualV[i] = mdicScale3(mdicNormalize3(c), radius)
	}

	// Each of the 12 icosahedron vertices yields one pentagonal face of adjacent dual vertices.
	faces := make([][]int, 0, len(icoV))
	for vi, v := range icoV {
		adj := make([]int, 0, 5)
		for fi, f := range icoF {
			if f[0] == vi || f[1] == vi || f[2] == vi {
				adj = append(adj, fi)
			}
		}
		// Order the 5 adjacent face indices counter-clockwise around outward axis v.
		n := mdicNormalize3(v)
		uAxis, vAxis := mdicBasisFromNormal(n)
		angles := make([]float64, len(adj))
		for i, fi := range adj {
			p := dualV[fi]
			angles[i] = math.Atan2(mdicDot3(p, vAxis), mdicDot3(p, uAxis))
		}
		// Simple insertion sort by angle (len == 5).
		for i := 1; i < len(adj); i++ {
			for j := i; j > 0 && angles[j] < angles[j-1]; j-- {
				angles[j], angles[j-1] = angles[j-1], angles[j]
				adj[j], adj[j-1] = adj[j-1], adj[j]
			}
		}
		faces = append(faces, adj)
	}
	mdicEmitPolyhedronOnFace(body, trim, dualV, faces, 0, basePos, yaw, radius*0.17, pipSegs)
}

// mdicAddD20 builds a regular icosahedron (20 equilateral triangle faces)
// resting flat on one triangular face.
func mdicAddD20(body, trim *mdicSubmesh, basePos math3d.Vec3, radius, yaw float64, pipSegs int) {
	icoV, icoF := mdicIcosahedronUnit()
	verts := make([]math3d.Vec3, len(icoV))
	for i, v := range icoV {
		verts[i] = mdicScale3(v, radius)
	}
	mdicEmitPolyhedronOnFace(body, trim, verts, icoF, 0, basePos, yaw, radius*0.12, pipSegs)
}

func mdicIcosahedronUnit() ([]math3d.Vec3, [][]int) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	raw := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([]math3d.Vec3, len(raw))
	for i, p := range raw {
		verts[i] = mdicNormalize3(mdicV3(p[0], p[1], p[2]))
	}
	faces := [][]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	return verts, faces
}

// mdicEmitPolyhedronOnFace rotates a centered convex polyhedron so that faces[restFaceIdx]
// lies flat at y = basePos.Y, applies yaw around Y, emits all faces with outward winding,
// and adds a metallic center inlay disc on every face.
func mdicEmitPolyhedronOnFace(body, trim *mdicSubmesh, verts []math3d.Vec3, faces [][]int, restFaceIdx int, basePos math3d.Vec3, yaw, inlayR float64, pipSegs int) {
	// Compute outward normal of the resting face.
	rf := faces[restFaceIdx]
	fn := mdicFaceOutwardNormal(verts, rf)
	rot := mdicRotBetween(fn, mdicV3(0, -1, 0))

	// Transform vertices and find lowest Y so the die sits flush on basePos.Y.
	tx := make([]math3d.Vec3, len(verts))
	minY := math.Inf(1)
	for i, v := range verts {
		p := mdicRotY(mdicMat3MulVec(rot, v), yaw)
		tx[i] = p
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
	}
	offset := mdicV3(float64(basePos.X), float64(basePos.Y)-minY, float64(basePos.Z))
	for i := range tx {
		tx[i] = mdicAdd3(tx[i], offset)
	}

	// Compute transformed centroid for outward winding verification.
	var cx, cy, cz float64
	for _, p := range tx {
		cx += float64(p.X)
		cy += float64(p.Y)
		cz += float64(p.Z)
	}
	inv := 1.0 / float64(len(tx))
	centroid := mdicV3(cx*inv, cy*inv, cz*inv)

	for _, f := range faces {
		poly := make([]math3d.Vec3, len(f))
		var fcx, fcy, fcz float64
		for i, idx := range f {
			poly[i] = tx[idx]
			fcx += float64(poly[i].X)
			fcy += float64(poly[i].Y)
			fcz += float64(poly[i].Z)
		}
		fInv := 1.0 / float64(len(f))
		fCenter := mdicV3(fcx*fInv, fcy*fInv, fcz*fInv)

		// Verify outward winding.
		n := mdicCross3(mdicSub3(poly[1], poly[0]), mdicSub3(poly[2], poly[0]))
		if mdicDot3(n, mdicSub3(fCenter, centroid)) < 0 {
			for l, r := 0, len(poly)-1; l < r; l, r = l+1, r-1 {
				poly[l], poly[r] = poly[r], poly[l]
			}
			n = mdicScale3(n, -1)
		}
		n = mdicNormalize3(n)
		body.addPolygon(poly)

		// Add flush metallic inlay pip medallion at face center.
		if trim != nil && inlayR > 0 {
			p0 := mdicAdd3(fCenter, mdicScale3(n, -0.0001))
			p1 := mdicAdd3(fCenter, mdicScale3(n, 0.00035))
			mdicAddCylinder(trim, p0, p1, inlayR, inlayR*0.85, pipSegs, false, true)
		}
	}
}

func mdicFaceOutwardNormal(verts []math3d.Vec3, face []int) math3d.Vec3 {
	var fcx, fcy, fcz float64
	for _, idx := range face {
		fcx += float64(verts[idx].X)
		fcy += float64(verts[idx].Y)
		fcz += float64(verts[idx].Z)
	}
	fCenter := mdicV3(fcx/float64(len(face)), fcy/float64(len(face)), fcz/float64(len(face)))
	n := mdicCross3(mdicSub3(verts[face[1]], verts[face[0]]), mdicSub3(verts[face[2]], verts[face[0]]))
	if mdicDot3(n, fCenter) < 0 {
		n = mdicScale3(n, -1)
	}
	return mdicNormalize3(n)
}

// ---------------------------------------------------------------------------
// Primitive Geometry Helpers
// ---------------------------------------------------------------------------

func mdicAddHexPrism(s *mdicSubmesh, y0, y1, rBot, rTop float64) {
	const sides = 6
	bot := make([]math3d.Vec3, sides)
	top := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * math.Pi / 3.0
		c, sn := math.Cos(ang), math.Sin(ang)
		bot[i] = mdicV3(rBot*c, y0, rBot*sn)
		top[i] = mdicV3(rTop*c, y1, rTop*sn)
	}
	// Side walls.
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addQuad(bot[i], top[i], top[j], bot[j])
	}
	// Top cap (+Y normal).
	topRev := make([]math3d.Vec3, sides)
	for i := 0; i < sides; i++ {
		topRev[i] = top[sides-1-i]
	}
	s.addPolygon(topRev)
	// Bottom cap (-Y normal).
	s.addPolygon(bot)
}

func mdicAddBeveledRectPad(topMat, trimMat *mdicSubmesh, w, d, h, border float64) {
	mdicAddBeveledBox(trimMat, mdicV3(0, h*0.5, 0), w, h, d, 0.0012)
	mdicAddBeveledBox(topMat, mdicV3(0, h*0.5+0.0004, 0), w-2*border, h, d-2*border, 0.0008)
}

func mdicAddOrientedBox(s *mdicSubmesh, center math3d.Vec3, w, h, d, yaw float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	corners := [8]math3d.Vec3{
		mdicV3(-hw, -hh, -hd),
		mdicV3(hw, -hh, -hd),
		mdicV3(hw, hh, -hd),
		mdicV3(-hw, hh, -hd),
		mdicV3(-hw, -hh, hd),
		mdicV3(hw, -hh, hd),
		mdicV3(hw, hh, hd),
		mdicV3(-hw, hh, hd),
	}
	for i := range corners {
		corners[i] = mdicAdd3(mdicRotY(corners[i], yaw), center)
	}
	// 6 outward quads.
	s.addQuad(corners[4], corners[5], corners[6], corners[7]) // +Z
	s.addQuad(corners[1], corners[0], corners[3], corners[2]) // -Z
	s.addQuad(corners[5], corners[1], corners[2], corners[6]) // +X
	s.addQuad(corners[0], corners[4], corners[7], corners[3]) // -X
	s.addQuad(corners[7], corners[6], corners[2], corners[3]) // +Y
	s.addQuad(corners[0], corners[1], corners[5], corners[4]) // -Y
}

func mdicAddBeveledBox(s *mdicSubmesh, center math3d.Vec3, w, h, d, bevel float64) {
	mdicAddBeveledBoxYaw(s, center, w, h, d, bevel, 0)
}

// mdicAddBeveledBoxYaw constructs a closed chamfered box (6 main faces, 12 edge bevels, 8 corner triangles).
func mdicAddBeveledBoxYaw(s *mdicSubmesh, center math3d.Vec3, w, h, d, bevel, yaw float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	b := math.Min(bevel, math.Min(hw, math.Min(hh, hd))*0.4)
	if b <= 1e-6 {
		mdicAddOrientedBox(s, center, w, h, d, yaw)
		return
	}
	iw, ih, id := hw-b, hh-b, hd-b

	tx := func(x, y, z float64) math3d.Vec3 {
		return mdicAdd3(mdicRotY(mdicV3(x, y, z), yaw), center)
	}

	// 6 inset main faces.
	s.addQuad(tx(-iw, -ih, hd), tx(iw, -ih, hd), tx(iw, ih, hd), tx(-iw, ih, hd))     // +Z
	s.addQuad(tx(iw, -ih, -hd), tx(-iw, -ih, -hd), tx(-iw, ih, -hd), tx(iw, ih, -hd)) // -Z
	s.addQuad(tx(hw, -ih, id), tx(hw, -ih, -id), tx(hw, ih, -id), tx(hw, ih, id))     // +X
	s.addQuad(tx(-hw, -ih, -id), tx(-hw, -ih, id), tx(-hw, ih, id), tx(-hw, ih, -id)) // -X
	s.addQuad(tx(-iw, hh, id), tx(iw, hh, id), tx(iw, hh, -id), tx(-iw, hh, -id))     // +Y
	s.addQuad(tx(-iw, -hh, -id), tx(iw, -hh, -id), tx(iw, -hh, id), tx(-iw, -hh, id)) // -Y

	// 4 vertical edge bevels.
	s.addQuad(tx(iw, -ih, hd), tx(hw, -ih, id), tx(hw, ih, id), tx(iw, ih, hd))         // +X+Z
	s.addQuad(tx(hw, -ih, -id), tx(iw, -ih, -hd), tx(iw, ih, -hd), tx(hw, ih, -id))     // +X-Z
	s.addQuad(tx(-iw, -ih, -hd), tx(-hw, -ih, -id), tx(-hw, ih, -id), tx(-iw, ih, -hd)) // -X-Z
	s.addQuad(tx(-hw, -ih, id), tx(-iw, -ih, hd), tx(-iw, ih, hd), tx(-hw, ih, id))     // -X+Z

	// 4 top edge bevels (+Y).
	s.addQuad(tx(-iw, ih, hd), tx(iw, ih, hd), tx(iw, hh, id), tx(-iw, hh, id))     // +Y+Z
	s.addQuad(tx(iw, ih, -hd), tx(-iw, ih, -hd), tx(-iw, hh, -id), tx(iw, hh, -id)) // +Y-Z
	s.addQuad(tx(hw, ih, id), tx(hw, ih, -id), tx(iw, hh, -id), tx(iw, hh, id))     // +Y+X
	s.addQuad(tx(-hw, ih, -id), tx(-hw, ih, id), tx(-iw, hh, id), tx(-iw, hh, -id)) // +Y-X

	// 4 bottom edge bevels (-Y).
	s.addQuad(tx(-iw, -hh, id), tx(iw, -hh, id), tx(iw, -ih, hd), tx(-iw, -ih, hd))     // -Y+Z
	s.addQuad(tx(iw, -hh, -id), tx(-iw, -hh, -id), tx(-iw, -ih, -hd), tx(iw, -ih, -hd)) // -Y-Z
	s.addQuad(tx(iw, -hh, id), tx(iw, -hh, -id), tx(hw, -ih, -id), tx(hw, -ih, id))     // -Y+X
	s.addQuad(tx(-iw, -hh, -id), tx(-iw, -hh, id), tx(-hw, -ih, id), tx(-hw, -ih, -id)) // -Y-X

	// 8 corner triangles.
	emitCorner := func(sx, sy, sz float64) {
		p1 := tx(sx*hw, sy*ih, sz*id)
		p2 := tx(sx*iw, sy*hh, sz*id)
		p3 := tx(sx*iw, sy*ih, sz*hd)
		n := mdicCross3(mdicSub3(p2, p1), mdicSub3(p3, p1))
		out := mdicRotY(mdicV3(sx, sy, sz), yaw)
		if mdicDot3(n, out) < 0 {
			p2, p3 = p3, p2
		}
		s.addTri(p1, p2, p3, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	}
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				emitCorner(sx, sy, sz)
			}
		}
	}
}

func mdicAddCylinder(s *mdicSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := mdicSub3(p1, p0)
	length := mdicLen3(diff)
	if length < 1e-8 || segs < 3 {
		return
	}
	axis := mdicNormalize3(diff)
	uAxis, vAxis := mdicBasisFromNormal(axis)

	slope := (r0 - r1) / length
	ring0 := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mdicAdd3(mdicScale3(uAxis, ca), mdicScale3(vAxis, sa))
		n := mdicNormalize3(mdicAdd3(radDir, mdicScale3(axis, slope)))
		u := float32(i) / float32(segs)
		v0 := mdicAdd3(p0, mdicScale3(radDir, r0))
		v1 := mdicAdd3(p1, mdicScale3(radDir, r1))
		s.addVertex(v0, n, math3d.Vec2{X: u, Y: 0})
		s.addVertex(v1, n, math3d.Vec2{X: u, Y: 1})
	}
	for i := 0; i < segs; i++ {
		a := ring0 + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		negAxis := mdicScale3(axis, -1)
		cIdx := s.addVertex(p0, negAxis, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			v := mdicAdd3(p0, mdicAdd3(mdicScale3(uAxis, ca*r0), mdicScale3(vAxis, sa*r0)))
			s.addVertex(v, negAxis, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ring+uint32(i+1), ring+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVertex(p1, axis, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			v := mdicAdd3(p1, mdicAdd3(mdicScale3(uAxis, ca*r1), mdicScale3(vAxis, sa*r1)))
			s.addVertex(v, axis, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

func mdicAddLathe(s *mdicSubmesh, baseCenter math3d.Vec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	cx, cy, cz := float64(baseCenter.X), float64(baseCenter.Y), float64(baseCenter.Z)
	for j := 0; j < len(profile)-1; j++ {
		r0, y0 := profile[j][0], profile[j][1]
		r1, y1 := profile[j+1][0], profile[j+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-8 {
			continue
		}
		// Outward normal in (r, y) plane for upward profile is (dy, -dr).
		nr := dy / segLen
		ny := -dr / segLen

		baseIdx := uint32(len(s.positions))
		v0Coord := float32(j) / float32(len(profile)-1)
		v1Coord := float32(j+1) / float32(len(profile)-1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mdicNormalize3(mdicV3(nr*ca, ny, nr*sa))
			u := float32(i) / float32(segs)
			p0 := mdicV3(cx+r0*ca, cy+y0, cz+r0*sa)
			p1 := mdicV3(cx+r1*ca, cy+y1, cz+r1*sa)
			s.addVertex(p0, n, math3d.Vec2{X: u, Y: v0Coord})
			s.addVertex(p1, n, math3d.Vec2{X: u, Y: v1Coord})
		}
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(2*i)
			b := a + 1
			c := a + 2
			d := a + 3
			s.indices = append(s.indices, a, b, d, a, d, c)
		}
	}
}

func mdicAddTorusRing(s *mdicSubmesh, center math3d.Vec3, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 3 || tubeSegs < 3 {
		return
	}
	cx, cy, cz := float64(center.X), float64(center.Y), float64(center.Z)
	base := uint32(len(s.positions))
	stride := uint32(tubeSegs + 1)
	for i := 0; i <= segs; i++ {
		u := float64(i) * 2.0 * math.Pi / float64(segs)
		cu, su := math.Cos(u), math.Sin(u)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) * 2.0 * math.Pi / float64(tubeSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			p := mdicV3(cx+r*cu, cy+minorR*sv, cz+r*su)
			n := mdicNormalize3(mdicV3(cv*cu, sv, cv*su))
			s.addVertex(p, n, math3d.Vec2{X: float32(i) / float32(segs), Y: float32(j) / float32(tubeSegs)})
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			s.indices = append(s.indices, a, b+1, b, a, a+1, b+1)
		}
	}
}

func mdicAddSphere(s *mdicSubmesh, center math3d.Vec3, radius float64, segs, rings int) {
	if segs < 3 || rings < 2 {
		return
	}
	cx, cy, cz := float64(center.X), float64(center.Y), float64(center.Z)
	base := uint32(len(s.positions))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mdicV3(cx+radius*nx, cy+radius*ny, cz+radius*nz)
			s.addVertex(p, mdicV3(nx, ny, nz), math3d.Vec2{X: float32(i) / float32(segs), Y: float32(r) / float32(rings)})
		}
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(r)*stride + uint32(i)
			b := a + stride
			s.indices = append(s.indices, a, a+1, b+1, a, b+1, b)
		}
	}
}

// ---------------------------------------------------------------------------
// Dimension Fitting, Scaling, Grounding, Math & Atomic File Helpers
// ---------------------------------------------------------------------------

func mdicFitScaleAndGround(subs []*mdicSubmesh, targetW, targetD, targetH, uniformScale float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range subs {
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

	sx, sy, sz := uniformScale, uniformScale, uniformScale
	if targetW > 0 && curW > 1e-8 {
		sx *= targetW / curW
	}
	if targetH > 0 && curH > 1e-8 {
		sy *= targetH / curH
	}
	if targetD > 0 && curD > 1e-8 {
		sz *= targetD / curD
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if nonUniform {
				n := sub.normals[i]
				sub.normals[i] = mdicNormalize3(mdicV3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz))
			}
		}
	}
}

type mdicRNG struct {
	state uint64
}

func mdicNewRNG(seed int64) *mdicRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mdicRNG{state: s}
}

func (r *mdicRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mdicRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdicRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func mdicClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mdicV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdicAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mdicSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mdicScale3(a math3d.Vec3, s float64) math3d.Vec3 {
	sf := float32(s)
	return math3d.Vec3{X: a.X * sf, Y: a.Y * sf, Z: a.Z * sf}
}

func mdicLerpV3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	tf := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*tf,
		Y: a.Y + (b.Y-a.Y)*tf,
		Z: a.Z + (b.Z-a.Z)*tf,
	}
}

func mdicDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mdicCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdicLen3(v math3d.Vec3) float64 {
	return math.Sqrt(mdicDot3(v, v))
}

func mdicNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := mdicLen3(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mdicRotY(v math3d.Vec3, yaw float64) math3d.Vec3 {
	c, s := math.Cos(yaw), math.Sin(yaw)
	x, z := float64(v.X), float64(v.Z)
	return math3d.Vec3{
		X: float32(x*c + z*s),
		Y: v.Y,
		Z: float32(-x*s + z*c),
	}
}

func mdicBasisFromNormal(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mdicV3(0, 1, 0)
	if math.Abs(mdicDot3(n, up)) > 0.92 {
		up = mdicV3(1, 0, 0)
	}
	u := mdicNormalize3(mdicCross3(up, n))
	v := mdicNormalize3(mdicCross3(n, u))
	return u, v
}

type mdicMat3 [9]float64

func mdicRotBetween(from, to math3d.Vec3) mdicMat3 {
	f := mdicNormalize3(from)
	t := mdicNormalize3(to)
	c := mdicDot3(f, t)
	if c > 0.999999 {
		return mdicMat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	if c < -0.999999 {
		axis, _ := mdicBasisFromNormal(f)
		return mdicRotAxisAngle(axis, math.Pi)
	}
	axis := mdicNormalize3(mdicCross3(f, t))
	ang := math.Acos(math.Max(-1, math.Min(1, c)))
	return mdicRotAxisAngle(axis, ang)
}

func mdicRotAxisAngle(axis math3d.Vec3, ang float64) mdicMat3 {
	x, y, z := float64(axis.X), float64(axis.Y), float64(axis.Z)
	c, s := math.Cos(ang), math.Sin(ang)
	t := 1.0 - c
	return mdicMat3{
		t*x*x + c, t*x*y - s*z, t*x*z + s*y,
		t*x*y + s*z, t*y*y + c, t*y*z - s*x,
		t*x*z - s*y, t*y*z + s*x, t*z*z + c,
	}
}

func mdicMat3MulVec(m mdicMat3, v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return mdicV3(
		m[0]*x+m[1]*y+m[2]*z,
		m[3]*x+m[4]*y+m[5]*z,
		m[6]*x+m[7]*y+m[8]*z,
	)
}

func mdicSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mdicSRGBVec4(r, g, b float64) math3d.Vec4 {
	return mdicSRGBVec4Alpha(r, g, b, 1.0)
}

func mdicSRGBVec4Alpha(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mdicSRGBToLinear(r),
		Y: mdicSRGBToLinear(g),
		Z: mdicSRGBToLinear(b),
		W: float32(a),
	}
}

func mdicCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mdicWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdice-*.tmp")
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
