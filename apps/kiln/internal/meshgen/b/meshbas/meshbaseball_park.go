package meshbas

import (
	"errors"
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

// mbsbParkPreset is the -style value of gen mesh baseball that builds the galvanized chain-link community park softball dugout gen mesh dugout built as its park style before the style moved here.
const mbsbParkPreset = "park-dugout"

const (
	mdgotStylePark = "park"

	mdgotDefaultWidth  = 6.0
	mdgotMinWidth      = 2.4
	mdgotMaxWidth      = 18.0
	mdgotDefaultDepth  = 2.2
	mdgotMinDepth      = 1.2
	mdgotMaxDepth      = 5.0
	mdgotDefaultHeight = 2.5
	mdgotMinHeight     = 1.8
	mdgotMaxHeight     = 4.5
	mdgotDefaultGear   = true
	mdgotDefaultSeed   = int64(1)
)

type mdgotOptions struct {
	Width  float64
	Depth  float64
	Height float64
	Gear   bool
	Seed   int64
}

// mdgotReport keeps the report fields gen mesh dugout wrote for its park style.
type mdgotReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Gear      bool       `json:"gear"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbsbParkResult struct {
	clikit.Result
	mdgotReport
}

// mbsbParkArgs are the baseball flags the park-dugout preset reads.
type mbsbParkArgs struct {
	width, depth, fenceHeight float64
	gear                      bool
	seed                      int64
	out                       string
	asJSON                    bool
}

// mbsbRunPark builds the park-dugout preset with the builder gen mesh dugout ran for its park style: -fence-height is dugout's -height, and -width, -depth, -gear and -seed keep their names, each taking dugout's default when unset and its range when set.
func mbsbRunPark(a *clikit.IO, set map[string]bool, v mbsbParkArgs) error {
	for _, name := range []string{"bats", "balls", "bench"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, mbsbParkPreset)
		}
	}
	width, depth, height, gear, seed := mdgotDefaultWidth, mdgotDefaultDepth, mdgotDefaultHeight, mdgotDefaultGear, mdgotDefaultSeed
	if set["width"] {
		width = v.width
	}
	if set["depth"] {
		depth = v.depth
	}
	if set["fence-height"] {
		height = v.fenceHeight
	}
	if set["gear"] {
		gear = v.gear
	}
	if set["seed"] {
		seed = v.seed
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdgotMinWidth || width > mdgotMaxWidth {
		return clikit.Usagef("-width must be finite in [%.1f, %.1f] with -style %s, got %v", mdgotMinWidth, mdgotMaxWidth, mbsbParkPreset, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdgotMinDepth || depth > mdgotMaxDepth {
		return clikit.Usagef("-depth must be finite in [%.1f, %.1f] with -style %s, got %v", mdgotMinDepth, mdgotMaxDepth, mbsbParkPreset, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdgotMinHeight || height > mdgotMaxHeight {
		return clikit.Usagef("-fence-height must be finite in [%.1f, %.1f] with -style %s, got %v", mdgotMinHeight, mdgotMaxHeight, mbsbParkPreset, height)
	}

	rep, err := mdgotWriteGLB(v.out, mdgotOptions{Width: width, Depth: depth, Height: height, Gear: gear, Seed: seed})
	if err != nil {
		return err
	}

	doc := mbsbParkResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbaseball"},
		mdgotReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, depth=%.2f, fenceHeight=%.2f, gear=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, mbsbParkPreset, rep.Width, rep.Depth, rep.Height, rep.Gear, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mdgotRNG is a deterministic xorshift64* PRNG for repeatable detail offsets.
type mdgotRNG struct {
	state uint64
}

func mdgotNewRNG(seed int64) *mdgotRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdgotRNG{state: s}
}

func (r *mdgotRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mdgotRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdgotRNG) rangeF64(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

type mdgotSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdgotBuckets struct {
	structure *mdgotSubmesh // Concrete masonry, foundation slab, floor deck
	metal     *mdgotSubmesh // Structural steel columns, rails, aluminum frame, galvanized posts
	roof      *mdgotSubmesh // Roof deck, corrugated metal, or curved acrylic canopy
	seat      *mdgotSubmesh // Wooden bench planks, racing leather seats, or aluminum bench
	accent    *mdgotSubmesh // Team-color stripes, helmets, cooler body, seat bolsters, gear bag
	wood      *mdgotSubmesh // Ash baseball bats, bat rack timber, clipboard backing
	gear      *mdgotSubmesh // Cooler lid/cups, sports bottles, tactical board face, grips
	screen    *mdgotSubmesh // Chain-link wire mesh or translucent acrylic side windscreens
}

func mdgotNewBuckets() *mdgotBuckets {
	return &mdgotBuckets{
		structure: &mdgotSubmesh{},
		metal:     &mdgotSubmesh{},
		roof:      &mdgotSubmesh{},
		seat:      &mdgotSubmesh{},
		accent:    &mdgotSubmesh{},
		wood:      &mdgotSubmesh{},
		gear:      &mdgotSubmesh{},
		screen:    &mdgotSubmesh{},
	}
}

func (b *mdgotBuckets) all() []*mdgotSubmesh {
	return []*mdgotSubmesh{
		b.structure, b.metal, b.roof, b.seat,
		b.accent, b.wood, b.gear, b.screen,
	}
}

type mdgotMatSpec struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type mdgotPalette struct {
	structure mdgotMatSpec
	metal     mdgotMatSpec
	roof      mdgotMatSpec
	seat      mdgotMatSpec
	accent    mdgotMatSpec
	wood      mdgotMatSpec
	gear      mdgotMatSpec
	screen    mdgotMatSpec
}

func mdgotParkPalette() mdgotPalette {
	return mdgotPalette{
		structure: mdgotMatSpec{
			name:      "dugout_park_concrete",
			color:     [4]float32{0.54, 0.53, 0.50, 1.0}, // Weathered community park concrete pad
			roughness: 0.90,
			metallic:  0.00,
		},
		metal: mdgotMatSpec{
			name:      "dugout_galvanized_pipe",
			color:     [4]float32{0.64, 0.66, 0.67, 1.0}, // Galvanized tubular steel posts & rails
			roughness: 0.42,
			metallic:  0.82,
		},
		roof: mdgotMatSpec{
			name:      "dugout_corrugated_roof",
			color:     [4]float32{0.56, 0.59, 0.61, 1.0}, // Corrugated galvanized metal roof sheets
			roughness: 0.46,
			metallic:  0.76,
		},
		seat: mdgotMatSpec{
			name:      "dugout_aluminum_bench",
			color:     [4]float32{0.72, 0.74, 0.75, 1.0}, // Weathered anodized aluminum bench planks
			roughness: 0.38,
			metallic:  0.80,
		},
		accent: mdgotMatSpec{
			name:      "dugout_team_bag",
			color:     [4]float32{0.14, 0.28, 0.54, 1.0}, // Navy canvas gear bag & cooler jug
			roughness: 0.78,
			metallic:  0.02,
		},
		wood: mdgotMatSpec{
			name:      "dugout_softball_bats",
			color:     [4]float32{0.74, 0.58, 0.38, 1.0}, // Turned ash & alloy-wrapped softball bats
			roughness: 0.52,
			metallic:  0.08,
		},
		gear: mdgotMatSpec{
			name:      "dugout_park_gear",
			color:     [4]float32{0.88, 0.86, 0.22, 1.0}, // Optic-yellow softballs, white jug lid & grips
			roughness: 0.48,
			metallic:  0.02,
		},
		screen: mdgotMatSpec{
			name:      "dugout_chainlink_wire",
			color:     [4]float32{0.52, 0.54, 0.56, 1.0}, // Galvanized chain-link wire diamond mesh
			roughness: 0.44,
			metallic:  0.84,
		},
	}
}

func mdgotBuild(opts mdgotOptions) (*scenemodel.Built, mdgotReport, error) {
	width := opts.Width
	if width == 0 {
		width = mdgotDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdgotMinWidth || width > mdgotMaxWidth {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh baseball: invalid width %v", opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = mdgotDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdgotMinDepth || depth > mdgotMaxDepth {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh baseball: invalid depth %v", opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = mdgotDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdgotMinHeight || height > mdgotMaxHeight {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh baseball: invalid fence height %v", opts.Height)
	}

	normOpts := mdgotOptions{
		Width:  width,
		Depth:  depth,
		Height: height,
		Gear:   opts.Gear,
		Seed:   opts.Seed,
	}

	rng := mdgotNewRNG(normOpts.Seed)
	b := mdgotNewBuckets()

	mdgotBuildPark(b, normOpts, rng)

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mdgotParkPalette()
	type mdgotSlot struct {
		sub  *mdgotSubmesh
		spec mdgotMatSpec
	}
	slots := []mdgotSlot{
		{sub: b.structure, spec: pal.structure},
		{sub: b.metal, spec: pal.metal},
		{sub: b.roof, spec: pal.roof},
		{sub: b.seat, spec: pal.seat},
		{sub: b.accent, spec: pal.accent},
		{sub: b.wood, spec: pal.wood},
		{sub: b.gear, spec: pal.gear},
		{sub: b.screen, spec: pal.screen},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.spec.name,
				BaseColor: math3d.Vec4{
					X: sl.spec.color[0],
					Y: sl.spec.color[1],
					Z: sl.spec.color[2],
					W: sl.spec.color[3],
				},
				Roughness:   sl.spec.roughness,
				Metallic:    sl.spec.metallic,
				AlphaMode:   sl.spec.alphaMode,
				DoubleSided: sl.spec.doubleSided,
			},
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dugout")
	if err := root.AddChild(node); err != nil {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh baseball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dugout": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dugout",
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

	rep := mdgotReport{
		Style:     mdgotStylePark,
		Width:     normOpts.Width,
		Depth:     normOpts.Depth,
		Height:    normOpts.Height,
		Gear:      normOpts.Gear,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdgotCleanVec3(bMin),
		BoundsMax: mdgotCleanVec3(bMax),
	}
	return built, rep, nil
}

// -----------------------------------------------------------------------------
// Community park galvanized chain-link softball dugout
// -----------------------------------------------------------------------------

func mdgotBuildPark(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hw, hd := w*0.5, d*0.5
	padH := 0.08
	frontH := h - 0.08
	rearH := h - 0.36
	if rearH < 1.55 {
		rearH = 1.55
	}

	// 1. Weathered community concrete pad.
	mdgotAddBox(b.structure, 0, padH*0.5, 0, w+0.16, padH, d+0.16)

	// 2. Galvanized steel tubular fence posts, top rails, mid rails, and corner braces.
	postR := 0.030
	railR := 0.022
	rearZ := -hd + 0.06
	frontZ := hd - 0.06
	postCount := int(math.Max(3, math.Round(w/1.9)+1))
	for i := 0; i < postCount; i++ {
		px := -hw + 0.06 + (w-0.12)*float64(i)/float64(postCount-1)
		// Rear galvanized posts.
		mdgotAddCylinderY(b.metal, px, padH, rearZ, postR, postR, rearH-padH, 8)
		// Front roof support posts (outer posts + spaced interior posts, leaving clear sightlines).
		if i == 0 || i == postCount-1 || i == postCount/2 {
			mdgotAddCylinderY(b.metal, px, padH, frontZ, postR, postR, frontH-padH, 8)
		}
		// Sloped roof rafter pipe connecting front to rear.
		mdgotAddCylinderAxis(b.metal,
			[3]float64{px, rearH, rearZ},
			[3]float64{px, frontH, frontZ},
			railR, railR, 8)
	}
	// Rear horizontal rails (top, mid, bottom).
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, rearH, rearZ}, [3]float64{hw - 0.06, rearH, rearZ}, railR, railR, 8)
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, padH + (rearH-padH)*0.5, rearZ}, [3]float64{hw - 0.06, padH + (rearH-padH)*0.5, rearZ}, railR*0.85, railR*0.85, 8)
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, padH + 0.06, rearZ}, [3]float64{hw - 0.06, padH + 0.06, rearZ}, railR*0.85, railR*0.85, 8)
	// Front header rail.
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, frontH, frontZ}, [3]float64{hw - 0.06, frontH, frontZ}, railR, railR, 8)

	// Side horizontal rails & mid posts.
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - 0.06)
		mdgotAddCylinderAxis(b.metal, [3]float64{sx, rearH, rearZ}, [3]float64{sx, frontH, frontZ}, railR, railR, 8)
		mdgotAddCylinderAxis(b.metal, [3]float64{sx, padH + (rearH-padH)*0.5, rearZ}, [3]float64{sx, padH + (rearH-padH)*0.5, frontZ}, railR*0.85, railR*0.85, 8)
		mdgotAddCylinderAxis(b.metal, [3]float64{sx, padH + 0.06, rearZ}, [3]float64{sx, padH + 0.06, frontZ}, railR*0.85, railR*0.85, 8)
		// Diagonal corner wind-brace strut.
		mdgotAddCylinderAxis(b.metal, [3]float64{sx, padH + 0.08, rearZ}, [3]float64{sx, rearH - 0.10, rearZ + (frontZ-rearZ)*0.48}, railR*0.75, railR*0.75, 6)
	}

	// 3. Chain-link wire mesh panels on rear wall, both side walls, and partial front foul-ball wing.
	mdgotAddChainLinkPanel(b.screen,
		[3]float64{-hw + 0.06, padH + 0.06, rearZ},
		[3]float64{hw - 0.06, padH + 0.06, rearZ},
		rearH-padH-0.08, 0.28, 0.008)
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - 0.06)
		mdgotAddChainLinkPanel(b.screen,
			[3]float64{sx, padH + 0.06, rearZ},
			[3]float64{sx, padH + 0.06, frontZ},
			rearH-padH-0.08, 0.28, 0.008)
	}
	// Front protective chain-link wing covering the left 58% of the front opening (right 42% open entry).
	frontWingEndX := -hw + 0.06 + (w-0.12)*0.58
	mdgotAddCylinderY(b.metal, frontWingEndX, padH, frontZ, postR*0.9, postR*0.9, frontH-padH, 8)
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, padH + (frontH-padH)*0.5, frontZ}, [3]float64{frontWingEndX, padH + (frontH-padH)*0.5, frontZ}, railR*0.85, railR*0.85, 8)
	mdgotAddCylinderAxis(b.metal, [3]float64{-hw + 0.06, padH + 0.06, frontZ}, [3]float64{frontWingEndX, padH + 0.06, frontZ}, railR*0.85, railR*0.85, 8)
	mdgotAddChainLinkPanel(b.screen,
		[3]float64{-hw + 0.06, padH + 0.06, frontZ},
		[3]float64{frontWingEndX, padH + 0.06, frontZ},
		frontH-padH-0.08, 0.28, 0.008)

	// 4. Corrugated galvanized metal shed roof with front/rear overhang.
	overX := 0.20
	overZ := 0.24
	mdgotAddCorrugatedRoof(b.roof, -hw-overX, hw+overX, rearZ-overZ, frontZ+overZ, rearH+0.03, frontH+0.03, 0.022, 0.010)
	// Transverse roof purlins beneath corrugated sheets.
	for _, frac := range []float64{0.20, 0.50, 0.80} {
		pz := rearZ + (frontZ-rearZ)*frac
		py := rearH + (frontH-rearH)*frac - 0.015
		mdgotAddBox(b.metal, 0, py, pz, w+0.12, 0.045, 0.045)
	}

	// 5. Weathered anodized aluminum players' bench.
	benchSpan := w - 0.65
	benchSeatY := padH + 0.43
	benchZ := rearZ + 0.42
	if benchSpan > 0.8 {
		// Ribbed aluminum seat plank & backrest plank.
		mdgotAddBox(b.seat, 0, benchSeatY, benchZ-0.08, benchSpan, 0.038, 0.14)
		mdgotAddBox(b.seat, 0, benchSeatY, benchZ+0.08, benchSpan, 0.038, 0.14)
		mdgotAddRotBox(b.seat, 0, benchSeatY+0.34, benchZ-0.21, benchSpan, 0.20, 0.035, -0.14, 0, 0)
		// Galvanized U-frame tubular legs.
		legCount := int(math.Max(2, math.Round(benchSpan/1.5)+1))
		for i := 0; i < legCount; i++ {
			lx := -benchSpan*0.44 + benchSpan*0.88*float64(i)/float64(legCount-1)
			mdgotAddCylinderY(b.metal, lx, padH, benchZ-0.14, 0.020, 0.020, benchSeatY-padH, 8)
			mdgotAddCylinderY(b.metal, lx, padH, benchZ+0.14, 0.020, 0.020, benchSeatY-padH, 8)
			mdgotAddCylinderAxis(b.metal, [3]float64{lx, benchSeatY - 0.02, benchZ - 0.18}, [3]float64{lx, benchSeatY - 0.02, benchZ + 0.16}, 0.020, 0.020, 8)
			// Backrest upright support.
			mdgotAddCylinderAxis(b.metal, [3]float64{lx, benchSeatY - 0.02, benchZ - 0.16}, [3]float64{lx, benchSeatY + 0.36, benchZ - 0.22}, 0.018, 0.018, 6)
		}
	}

	// 6. Optional park softball gear: equipment duffel bag, fence bat rack with stacked bats, water jug & softballs.
	if opts.Gear {
		mdgotBuildParkGear(b, opts, rng, padH, rearZ, frontZ, benchSeatY, benchZ)
	}
}

func mdgotAddCorrugatedRoof(sm *mdgotSubmesh, x0, x1, zRear, zFront, yRear, yFront, amp, thick float64) {
	spanX := x1 - x0
	waves := int(math.Max(10, math.Round(spanX/0.22)))
	steps := waves * 2
	for i := 0; i < steps; i++ {
		xa := x0 + spanX*float64(i)/float64(steps)
		xb := x0 + spanX*float64(i+1)/float64(steps)
		oa := amp
		if i%2 == 1 {
			oa = -amp
		}
		ob := -oa

		fl := [2]float64{xa, zFront}
		fr := [2]float64{xb, zFront}
		br := [2]float64{xb, zRear}
		bl := [2]float64{xa, zRear}

		yFA := yFront + oa
		yFB := yFront + ob
		yRA := yRear + oa
		yRB := yRear + ob

		// Top sheet quad.
		p0 := math3d.Vec3{X: float32(fl[0]), Y: float32(yFA + thick), Z: float32(fl[1])}
		p1 := math3d.Vec3{X: float32(fr[0]), Y: float32(yFB + thick), Z: float32(fr[1])}
		p2 := math3d.Vec3{X: float32(br[0]), Y: float32(yRB + thick), Z: float32(br[1])}
		p3 := math3d.Vec3{X: float32(bl[0]), Y: float32(yRA + thick), Z: float32(bl[1])}
		u0 := float32(i) / float32(steps)
		u1 := float32(i+1) / float32(steps)
		mdgotAddQuad(sm, p0, p1, p2, p3,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})

		// Underside quad.
		q0 := math3d.Vec3{X: float32(fl[0]), Y: float32(yFA), Z: float32(fl[1])}
		q1 := math3d.Vec3{X: float32(fr[0]), Y: float32(yFB), Z: float32(fr[1])}
		q2 := math3d.Vec3{X: float32(br[0]), Y: float32(yRB), Z: float32(br[1])}
		q3 := math3d.Vec3{X: float32(bl[0]), Y: float32(yRA), Z: float32(bl[1])}
		mdgotAddQuad(sm, q3, q2, q1, q0,
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1},
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})

		// Front and rear thickness edge caps.
		mdgotAddQuad(sm, q0, q1, p1, p0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 0.1}, math3d.Vec2{X: u0, Y: 0.1})
		mdgotAddQuad(sm, q2, q3, p3, p2,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 0.1}, math3d.Vec2{X: u1, Y: 0.1})
	}
}

func mdgotBuildParkGear(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG, padH, rearZ, frontZ, benchSeatY, benchZ float64) {
	hw := opts.Width * 0.5

	// A. Team Canvas Equipment Duffel Bag resting on the concrete pad near the left-front corner.
	bagX := -hw + 0.55
	bagZ := frontZ - 0.36
	if bagZ < benchZ+0.36 {
		bagZ = benchZ + 0.36
	}
	bagYaw := 0.18 + rng.rangeF64(-0.12, 0.12)
	// Main cylindrical-boxy duffel body + end pockets.
	mdgotAddRotBox(b.accent, bagX, padH+0.16, bagZ, 0.72, 0.30, 0.34, 0, bagYaw, 0)
	mdgotAddRotBox(b.accent, bagX-math.Cos(bagYaw)*0.38, padH+0.15, bagZ+math.Sin(bagYaw)*0.38, 0.08, 0.26, 0.30, 0, bagYaw, 0)
	mdgotAddRotBox(b.accent, bagX+math.Cos(bagYaw)*0.38, padH+0.15, bagZ-math.Sin(bagYaw)*0.38, 0.08, 0.26, 0.30, 0, bagYaw, 0)
	// Zipper strip & carry straps.
	mdgotAddRotBox(b.gear, bagX, padH+0.315, bagZ, 0.64, 0.016, 0.04, 0, bagYaw, 0)
	mdgotAddRotBox(b.seat, bagX, padH+0.33, bagZ+0.09, 0.24, 0.02, 0.025, 0, bagYaw, 0)
	mdgotAddRotBox(b.seat, bagX, padH+0.33, bagZ-0.09, 0.24, 0.02, 0.025, 0, bagYaw, 0)

	// B. Fence-hooked steel bat rack & stacked softball bats leaning on the front chain-link wing.
	rackStartX := -hw + 0.35
	rackSpan := math.Min(0.85, opts.Width*0.24)
	rackY := padH + 0.92
	mdgotAddBox(b.metal, rackStartX+rackSpan*0.5, rackY, frontZ-0.06, rackSpan, 0.04, 0.09)
	batCount := 5
	for i := 0; i < batCount; i++ {
		bx := rackStartX + 0.07 + (rackSpan-0.14)*float64(i)/float64(batCount-1)
		lean := rng.rangeF64(-0.03, 0.03)
		// Hanging bat from knob at rackY down toward pad.
		mdgotAddBaseballBat(b, [3]float64{bx, rackY, frontZ - 0.08}, [3]float64{bx + lean, rackY - 0.82, frontZ - 0.11})
	}
	// Two extra bats leaning against the right side fence.
	for i := 0; i < 2; i++ {
		bz := rearZ + 0.55 + float64(i)*0.22
		mdgotAddBaseballBat(b,
			[3]float64{hw - 0.24, padH + 0.02, bz},
			[3]float64{hw - 0.09, padH + 0.85, bz + rng.rangeF64(-0.05, 0.05)})
	}

	// C. Community Water Jug resting on the right end of the aluminum bench.
	jugX := hw - 0.55
	jugBaseY := benchSeatY + 0.02
	mdgotAddCylinderY(b.accent, jugX, jugBaseY, benchZ, 0.14, 0.145, 0.34, 14)
	mdgotAddCylinderY(b.gear, jugX, jugBaseY+0.34, benchZ, 0.148, 0.142, 0.05, 14)
	mdgotAddBox(b.gear, jugX, jugBaseY+0.07, benchZ+0.15, 0.035, 0.04, 0.05)

	// D. Three optic-yellow softballs resting near the equipment bag.
	for i := 0; i < 3; i++ {
		sx := bagX + 0.48 + float64(i)*0.11 + rng.rangeF64(-0.02, 0.02)
		sz := bagZ - 0.08 + float64(i%2)*0.12 + rng.rangeF64(-0.02, 0.02)
		mdgotAddHemisphere(b.gear, sx, padH+0.048, sz, 0.048, 0.048, 0.048, 4, 8, true)
	}
}

func mdgotAddBaseballBat(b *mdgotBuckets, pKnob, pTip [3]float64) {
	// Lerp along bat axis: knob -> handle -> taper -> barrel -> rounded tip.
	lerp := func(t float64) [3]float64 {
		return [3]float64{
			pKnob[0] + (pTip[0]-pKnob[0])*t,
			pKnob[1] + (pTip[1]-pKnob[1])*t,
			pKnob[2] + (pTip[2]-pKnob[2])*t,
		}
	}
	// Knob & wrapped grip tape.
	mdgotAddCylinderAxis(b.gear, lerp(0.00), lerp(0.03), 0.024, 0.022, 8)
	mdgotAddCylinderAxis(b.gear, lerp(0.03), lerp(0.26), 0.013, 0.014, 8)
	// Turned ash shaft taper & barrel.
	mdgotAddCylinderAxis(b.wood, lerp(0.26), lerp(0.62), 0.014, 0.032, 10)
	mdgotAddCylinderAxis(b.wood, lerp(0.62), lerp(0.96), 0.032, 0.034, 10)
	mdgotAddCylinderAxis(b.wood, lerp(0.96), lerp(1.00), 0.034, 0.014, 10)
}

// -----------------------------------------------------------------------------
// Shared chain-link panel builder
// -----------------------------------------------------------------------------

// mdgotAddChainLinkPanel fills a vertical rectangular fence panel from pStart to pEnd
// with height h using crisscrossing diagonal wire strips at spacing step.
func mdgotAddChainLinkPanel(sm *mdgotSubmesh, pStart, pEnd [3]float64, h, step, wireW float64) {
	dx := pEnd[0] - pStart[0]
	dz := pEnd[2] - pStart[2]
	span := math.Sqrt(dx*dx + dz*dz)
	if span < 0.08 || h < 0.08 || step < 0.05 {
		return
	}
	ux, uz := dx/span, dz/span
	ptAt := func(s, y float64) [3]float64 {
		return [3]float64{pStart[0] + ux*s, pStart[1] + y, pStart[2] + uz*s}
	}

	// Diagonal family 1: y = s - c (slope +1, 45 deg)
	for c := -h + step*0.5; c < span; c += step {
		s0 := math.Max(0, c)
		s1 := math.Min(span, c+h)
		if s1-s0 > 0.04 {
			mdgotAddBeam(sm, ptAt(s0, s0-c), ptAt(s1, s1-c), wireW, wireW)
		}
	}
	// Diagonal family 2: y = c - s (slope -1, -45 deg)
	for c := step * 0.5; c < span+h; c += step {
		s0 := math.Max(0, c-h)
		s1 := math.Min(span, c)
		if s1-s0 > 0.04 {
			mdgotAddBeam(sm, ptAt(s0, c-s0), ptAt(s1, c-s1), wireW, wireW)
		}
	}
}

// -----------------------------------------------------------------------------
// GLB export & atomic file writer
// -----------------------------------------------------------------------------

func mdgotWriteGLB(outPath string, opts mdgotOptions) (mdgotReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdgotReport{}, errors.New("gen mesh baseball: output path is required")
	}
	built, rep, err := mdgotBuild(opts)
	if err != nil {
		return mdgotReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh baseball: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh baseball: mkdir: %w", err)
	}
	if err := mdgotWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh baseball: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdgotWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-dugout-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

func mdgotCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// -----------------------------------------------------------------------------
// Geometry primitives (all unit-normal, CCW outward winding)
// -----------------------------------------------------------------------------

func mdgotAddTri(sm *mdgotSubmesh, a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx := e1y*e2z - e1z*e2y
	ny := e1z*e2x - e1x*e2z
	nz := e1x*e2y - e1y*e2x
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-8 || math.IsNaN(nl) {
		return
	}
	n := math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, a, b, c)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, uvA, uvB, uvC)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mdgotAddQuad(sm *mdgotSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, u1, u2, u3 math3d.Vec2) {
	mdgotAddTri(sm, p0, p1, p2, u0, u1, u2)
	mdgotAddTri(sm, p0, p2, p3, u0, u2, u3)
}

func mdgotAddBox(sm *mdgotSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mdgotAddRotBox(sm, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mdgotAddRotBox(sm *mdgotSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	sxr, cxr := math.Sin(rx), math.Cos(rx)
	syr, cyr := math.Sin(ry), math.Cos(ry)
	szr, czr := math.Sin(rz), math.Cos(rz)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		x1 := lx*czr - ly*szr
		y1 := lx*szr + ly*czr
		z1 := lz
		x2 := x1
		y2 := y1*cxr - z1*sxr
		z2 := y1*sxr + z1*cxr
		x3 := x2*cyr + z2*syr
		y3 := y2
		z3 := -x2*syr + z2*cyr
		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	p000 := xform(-hx, -hy, -hz)
	p100 := xform(+hx, -hy, -hz)
	p110 := xform(+hx, +hy, -hz)
	p010 := xform(-hx, +hy, -hz)
	p001 := xform(-hx, -hy, +hz)
	p101 := xform(+hx, -hy, +hz)
	p111 := xform(+hx, +hy, +hz)
	p011 := xform(-hx, +hy, +hz)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mdgotAddQuad(sm, p001, p101, p111, p011, u00, u10, u11, u01) // +Z
	mdgotAddQuad(sm, p100, p000, p010, p110, u00, u10, u11, u01) // -Z
	mdgotAddQuad(sm, p101, p100, p110, p111, u00, u10, u11, u01) // +X
	mdgotAddQuad(sm, p000, p001, p011, p010, u00, u10, u11, u01) // -X
	mdgotAddQuad(sm, p011, p111, p110, p010, u00, u10, u11, u01) // +Y
	mdgotAddQuad(sm, p000, p100, p101, p001, u00, u10, u11, u01) // -Y
}

func mdgotOrthoBasis(dx, dy, dz float64) ([3]float64, [3]float64, [3]float64) {
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	fwd := [3]float64{dx / l, dy / l, dz / l}
	up := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.92 {
		up = [3]float64{0, 0, 1}
	}
	// right = up x fwd
	rx := up[1]*fwd[2] - up[2]*fwd[1]
	ry := up[2]*fwd[0] - up[0]*fwd[2]
	rz := up[0]*fwd[1] - up[1]*fwd[0]
	rl := math.Sqrt(rx*rx + ry*ry + rz*rz)
	right := [3]float64{rx / rl, ry / rl, rz / rl}
	// orthoUp = fwd x right
	ux := fwd[1]*right[2] - fwd[2]*right[1]
	uy := fwd[2]*right[0] - fwd[0]*right[2]
	uz := fwd[0]*right[1] - fwd[1]*right[0]
	orthoUp := [3]float64{ux, uy, uz}
	return right, orthoUp, fwd
}

func mdgotAddBeam(sm *mdgotSubmesh, p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	right, up, _ := mdgotOrthoBasis(dx, dy, dz)
	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sr, su float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(base[0] + right[0]*sr + up[0]*su),
			Y: float32(base[1] + right[1]*sr + up[1]*su),
			Z: float32(base[2] + right[2]*sr + up[2]*su),
		}
	}
	a0, a1, a2, a3 := pt(p0, -hw, -hh), pt(p0, +hw, -hh), pt(p0, +hw, +hh), pt(p0, -hw, +hh)
	b0, b1, b2, b3 := pt(p1, -hw, -hh), pt(p1, +hw, -hh), pt(p1, +hw, +hh), pt(p1, -hw, +hh)
	u00, u10, u11, u01 := math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1}

	mdgotAddQuad(sm, a0, a1, b1, b0, u00, u10, u11, u01)
	mdgotAddQuad(sm, a1, a2, b2, b1, u00, u10, u11, u01)
	mdgotAddQuad(sm, a2, a3, b3, b2, u00, u10, u11, u01)
	mdgotAddQuad(sm, a3, a0, b0, b3, u00, u10, u11, u01)
	mdgotAddQuad(sm, a3, a2, a1, a0, u00, u10, u11, u01)
	mdgotAddQuad(sm, b0, b1, b2, b3, u00, u10, u11, u01)
}

func mdgotAddCylinderY(sm *mdgotSubmesh, cx, yBot, cz, rBot, rTop, height float64, segs int) {
	mdgotAddCylinderAxis(sm, [3]float64{cx, yBot, cz}, [3]float64{cx, yBot + height, cz}, rBot, rTop, segs)
}

func mdgotAddCylinderAxis(sm *mdgotSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	if math.Sqrt(dx*dx+dy*dy+dz*dz) < 1e-6 {
		return
	}
	right, up, _ := mdgotOrthoBasis(dx, dy, dz)
	c0 := math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])}
	c1 := math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])}

	ringPt := func(base [3]float64, r, ang float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return math3d.Vec3{
			X: float32(base[0] + r*(right[0]*ca+up[0]*sa)),
			Y: float32(base[1] + r*(right[1]*ca+up[1]*sa)),
			Z: float32(base[2] + r*(right[2]*ca+up[2]*sa)),
		}
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		mdgotAddQuad(sm, b0, b1, t1, t0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		if r0 > 1e-5 {
			mdgotAddTri(sm, c0, b1, b0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})
		}
		if r1 > 1e-5 {
			mdgotAddTri(sm, c1, t0, t1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		}
	}
}

func mdgotAddHemisphere(sm *mdgotSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int, fullSphere bool) {
	if latSegs < 2 {
		latSegs = 2
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	phiStart := 0.0
	phiEnd := math.Pi * 0.5
	if fullSphere {
		phiStart = -math.Pi * 0.5
	}
	pt := func(phi, theta float64) math3d.Vec3 {
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		return math3d.Vec3{
			X: float32(cx + rx*cp*ct),
			Y: float32(cy + ry*sp),
			Z: float32(cz + rz*cp*st),
		}
	}
	for i := 0; i < latSegs; i++ {
		p0 := phiStart + (phiEnd-phiStart)*float64(i)/float64(latSegs)
		p1 := phiStart + (phiEnd-phiStart)*float64(i+1)/float64(latSegs)
		v0 := float32(i) / float32(latSegs)
		v1 := float32(i+1) / float32(latSegs)
		for j := 0; j < lonSegs; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float32(j) / float32(lonSegs)
			u1 := float32(j+1) / float32(lonSegs)
			a := pt(p0, t0)
			b := pt(p0, t1)
			c := pt(p1, t1)
			d := pt(p1, t0)
			mdgotAddQuad(sm, b, a, d, c,
				math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v1})
		}
	}
}
