package meshdu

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const (
	mdgotStyleBaseball = "baseball"
	mdgotStyleSoccer   = "soccer"
	mdgotStylePark     = "park"

	mdgotDefaultStyle  = mdgotStyleBaseball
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

var MeshdugoutCommand = &clikit.Command{
	Name:    "meshdugout",
	Summary: "Generate procedural stadium baseball dugouts, curved soccer team shelters, and chain-link park softball dugouts",
	Define:  mdgotDefine,
}

type mdgotOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Gear   bool
	Seed   int64
}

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

type mdgotResult struct {
	clikit.Result
	mdgotReport
}

func mdgotDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		gear    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdgotDefaultStyle, "dugout `style`: baseball, soccer, or park")
	fs.Float64Var(&width, "width", mdgotDefaultWidth, "shelter span `width` along X in meters (2.4 to 18)")
	fs.Float64Var(&depth, "depth", mdgotDefaultDepth, "shelter `depth` along Z in meters (1.2 to 5)")
	fs.Float64Var(&height, "height", mdgotDefaultHeight, "overall roof `height` along +Y in meters (1.8 to 4.5)")
	fs.BoolVar(&gear, "gear", mdgotDefaultGear, "include team gear (bats, helmets, water cooler / bottles, tactical board, equipment bag)")
	fs.Int64Var(&seed, "seed", mdgotDefaultSeed, "deterministic PRNG `seed` for gear placement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dugout takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dugout needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdgotValidStyle(style) {
			return clikit.Usagef("-style must be baseball, soccer, or park, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mdgotMinWidth || width > mdgotMaxWidth {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", mdgotMinWidth, mdgotMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdgotMinDepth || depth > mdgotMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", mdgotMinDepth, mdgotMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mdgotMinHeight || height > mdgotMaxHeight {
			return clikit.Usagef("-height must be finite in [%.1f, %.1f], got %v", mdgotMinHeight, mdgotMaxHeight, height)
		}

		opts := mdgotOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Gear:   gear,
			Seed:   seed,
		}

		rep, err := mdgotWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdgotResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdugout"},
			mdgotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, gear=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Gear, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdgotValidStyle(s string) bool {
	switch s {
	case mdgotStyleBaseball, mdgotStyleSoccer, mdgotStylePark:
		return true
	default:
		return false
	}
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

func mdgotPaletteFor(style string) mdgotPalette {
	switch style {
	case mdgotStyleSoccer:
		return mdgotPalette{
			structure: mdgotMatSpec{
				name:      "dugout_deck_rubber",
				color:     [4]float32{0.16, 0.17, 0.19, 1.0}, // Anti-slip charcoal technical deck
				roughness: 0.86,
				metallic:  0.02,
			},
			metal: mdgotMatSpec{
				name:      "dugout_aluminum_frame",
				color:     [4]float32{0.76, 0.78, 0.81, 1.0}, // Brushed anodized stadium aluminum
				roughness: 0.30,
				metallic:  0.88,
			},
			roof: mdgotMatSpec{
				name:        "dugout_acrylic_canopy",
				color:       [4]float32{0.62, 0.76, 0.88, 0.42}, // Tinted curved polycarbonate/acrylic
				roughness:   0.08,
				metallic:    0.05,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			seat: mdgotMatSpec{
				name:      "dugout_racing_leather",
				color:     [4]float32{0.11, 0.12, 0.14, 1.0}, // Perforated charcoal racing leather
				roughness: 0.44,
				metallic:  0.04,
			},
			accent: mdgotMatSpec{
				name:      "dugout_club_accent",
				color:     [4]float32{0.78, 0.12, 0.15, 1.0}, // Club crimson seat bolsters & trim
				roughness: 0.38,
				metallic:  0.08,
			},
			wood: mdgotMatSpec{
				name:      "dugout_pitch_green",
				color:     [4]float32{0.16, 0.48, 0.22, 1.0}, // Tactical board pitch surface
				roughness: 0.56,
				metallic:  0.02,
			},
			gear: mdgotMatSpec{
				name:      "dugout_sports_gear",
				color:     [4]float32{0.92, 0.94, 0.96, 1.0}, // White bottle caps, match ball, clipboard
				roughness: 0.32,
				metallic:  0.05,
			},
			screen: mdgotMatSpec{
				name:        "dugout_side_acrylic",
				color:       [4]float32{0.70, 0.82, 0.90, 0.36}, // Clear side windscreen panels
				roughness:   0.08,
				metallic:    0.04,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
		}
	case mdgotStylePark:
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
	default: // "baseball"
		return mdgotPalette{
			structure: mdgotMatSpec{
				name:      "dugout_concrete_masonry",
				color:     [4]float32{0.58, 0.57, 0.54, 1.0}, // Poured stadium concrete & CMU block walls
				roughness: 0.86,
				metallic:  0.02,
			},
			metal: mdgotMatSpec{
				name:      "dugout_stadium_steel",
				color:     [4]float32{0.16, 0.21, 0.28, 1.0}, // Painted dark navy structural steel columns & rail
				roughness: 0.38,
				metallic:  0.76,
			},
			roof: mdgotMatSpec{
				name:      "dugout_roof_deck",
				color:     [4]float32{0.18, 0.31, 0.24, 1.0}, // Classic ballpark forest-green steel roof fascia
				roughness: 0.52,
				metallic:  0.34,
			},
			seat: mdgotMatSpec{
				name:      "dugout_cedar_bench",
				color:     [4]float32{0.56, 0.36, 0.20, 1.0}, // Varnished cedar player bench planks
				roughness: 0.56,
				metallic:  0.02,
			},
			accent: mdgotMatSpec{
				name:      "dugout_cooler_and_helmets",
				color:     [4]float32{0.88, 0.34, 0.08, 1.0}, // Stadium orange beverage cooler & team accents
				roughness: 0.34,
				metallic:  0.06,
			},
			wood: mdgotMatSpec{
				name:      "dugout_ash_bats",
				color:     [4]float32{0.78, 0.62, 0.40, 1.0}, // Turned northern white ash bats & rack
				roughness: 0.46,
				metallic:  0.02,
			},
			gear: mdgotMatSpec{
				name:      "dugout_white_fittings",
				color:     [4]float32{0.93, 0.93, 0.91, 1.0}, // Cooler lid, cup dispenser, bat tape & helmet trim
				roughness: 0.36,
				metallic:  0.04,
			},
			screen: mdgotMatSpec{
				name:      "dugout_protective_screen",
				color:     [4]float32{0.24, 0.26, 0.28, 1.0}, // Black-coated steel protective wire screen
				roughness: 0.44,
				metallic:  0.78,
			},
		}
	}
}

func mdgotBuild(opts mdgotOptions) (*scenemodel.Built, mdgotReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdgotDefaultStyle
	}
	if !mdgotValidStyle(style) {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh dugout: unsupported style %q", opts.Style)
	}
	width := opts.Width
	if width == 0 {
		width = mdgotDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mdgotMinWidth || width > mdgotMaxWidth {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh dugout: invalid width %v", opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = mdgotDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mdgotMinDepth || depth > mdgotMaxDepth {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh dugout: invalid depth %v", opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = mdgotDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mdgotMinHeight || height > mdgotMaxHeight {
		return nil, mdgotReport{}, fmt.Errorf("gen mesh dugout: invalid height %v", opts.Height)
	}

	normOpts := mdgotOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Gear:   opts.Gear,
		Seed:   opts.Seed,
	}

	rng := mdgotNewRNG(normOpts.Seed)
	b := mdgotNewBuckets()

	switch normOpts.Style {
	case mdgotStyleSoccer:
		mdgotBuildSoccer(b, normOpts, rng)
	case mdgotStylePark:
		mdgotBuildPark(b, normOpts, rng)
	default:
		mdgotBuildBaseball(b, normOpts, rng)
	}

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

	pal := mdgotPaletteFor(normOpts.Style)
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
			Mesh: render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			},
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
		return nil, mdgotReport{}, fmt.Errorf("gen mesh dugout: build scene graph: %w", err)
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
		Style:     normOpts.Style,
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
// Style 1: Baseball stadium concrete-and-steel dugout
// -----------------------------------------------------------------------------

func mdgotBuildBaseball(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hw, hd := w*0.5, d*0.5
	slabH := 0.12
	wallT := 0.22
	rearH := h - 0.22
	frontH := h - 0.10

	// 1. Concrete foundation slab, front step-up curb, and drainage grate strip.
	mdgotAddBox(b.structure, 0, slabH*0.5, 0, w, slabH, d)
	// Front step-up concrete curb along field edge (+Z).
	mdgotAddBox(b.structure, 0, slabH+0.07, hd-0.11, w, 0.14, 0.22)
	// Drainage grate channel inset just behind the front curb.
	grateW := w - 2*wallT - 0.20
	if grateW > 0.4 {
		mdgotAddBox(b.metal, 0, slabH+0.006, hd-0.28, grateW, 0.014, 0.10)
	}

	// 2. Concrete masonry rear wall with exterior pilasters & concrete coping.
	rearZ := -hd + wallT*0.5
	mdgotAddBox(b.structure, 0, slabH+(rearH-slabH)*0.5, rearZ, w, rearH-slabH, wallT)
	// Horizontal team-color trim stripe along interior rear wall.
	mdgotAddBox(b.roof, 0, slabH+1.25, rearZ+wallT*0.5+0.012, w-2*wallT, 0.14, 0.024)
	// Concrete pilasters along the rear exterior wall.
	pilasterCount := int(math.Max(3, math.Round(w/2.2)+1))
	for i := 0; i < pilasterCount; i++ {
		t := float64(i) / float64(pilasterCount-1)
		px := -hw + wallT*0.5 + t*(w-wallT)
		mdgotAddBox(b.structure, px, slabH+(rearH-slabH)*0.5, -hd-0.04, 0.24, rearH-slabH, 0.09)
	}

	// 3. Left and right stepped masonry side wing walls with concrete coping caps.
	sideDepth := d - 0.20
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - wallT*0.5)
		// Rear full-height section of side wall.
		backSpan := sideDepth * 0.62
		backCenterZ := -hd + wallT + backSpan*0.5
		mdgotAddBox(b.structure, sx, slabH+(rearH-slabH)*0.5, backCenterZ, wallT, rearH-slabH, backSpan)
		// Front low parapet section of side wall (waist-high sightline step-down).
		frontSpan := sideDepth - backSpan
		frontCenterZ := -hd + wallT + backSpan + frontSpan*0.5
		parapetH := math.Min(1.08, rearH*0.52)
		mdgotAddBox(b.structure, sx, slabH+(parapetH-slabH)*0.5, frontCenterZ, wallT, parapetH-slabH, frontSpan)
		// Concrete coping cap over front parapet.
		mdgotAddBox(b.structure, sx, parapetH+0.035, frontCenterZ, wallT+0.05, 0.07, frontSpan+0.04)
	}

	// 4. Structural steel front columns, roof purlins, and cantilevered stadium roof deck.
	colCount := int(math.Max(2, math.Round(w/2.8)+1))
	frontColZ := hd - 0.14
	for i := 0; i < colCount; i++ {
		t := float64(i) / float64(colCount-1)
		cx := -hw + 0.14 + t*(w-0.28)
		// Steel square tube column + bolted base plate.
		colBot := slabH + 0.14
		mdgotAddBox(b.metal, cx, colBot+0.02, frontColZ, 0.18, 0.04, 0.18)
		mdgotAddBox(b.metal, cx, colBot+(frontH-colBot)*0.5, frontColZ, 0.10, frontH-colBot, 0.10)
		// Roof transverse steel girder beam sloping from frontH down to rearH.
		mdgotAddBeam(b.metal,
			[3]float64{cx, frontH - 0.04, frontColZ},
			[3]float64{cx, rearH - 0.04, rearZ},
			0.09, 0.12)
	}
	// Longitudinal steel roof purlins.
	for _, frac := range []float64{0.18, 0.50, 0.82} {
		pz := -hd + d*frac
		py := rearH + (frontH-rearH)*frac - 0.06
		mdgotAddBox(b.metal, 0, py, pz, w-0.16, 0.08, 0.07)
	}
	// Sloped roof slab (higher at front +Z for field view, sloping back toward -Z for rain runoff).
	roofOverhangF := 0.24
	roofOverhangR := 0.16
	roofOverhangX := 0.16
	roofThick := 0.10
	roofFl := [2]float64{-hw - roofOverhangX, hd + roofOverhangF}
	roofFr := [2]float64{hw + roofOverhangX, hd + roofOverhangF}
	roofBr := [2]float64{hw + roofOverhangX, -hd - roofOverhangR}
	roofBl := [2]float64{-hw - roofOverhangX, -hd - roofOverhangR}
	mdgotAddQuadPrism(b.roof, roofFl, roofFr, roofBr, roofBl, frontH, frontH+roofThick, rearH, rearH+roofThick)
	// Front stadium fascia lip & rear rain gutter.
	mdgotAddBox(b.metal, 0, frontH+roofThick*0.5, hd+roofOverhangF+0.02, w+2*roofOverhangX+0.04, roofThick+0.08, 0.05)
	mdgotAddBox(b.metal, 0, rearH-0.02, -hd-roofOverhangR-0.04, w+2*roofOverhangX, 0.08, 0.09)

	// Overhead ceiling fluorescent light fixture.
	lightW := math.Min(w*0.55, 2.8)
	lightY := (frontH+rearH)*0.5 - 0.10
	mdgotAddBox(b.metal, 0, lightY, 0.05, lightW, 0.06, 0.14)
	mdgotAddBox(b.gear, 0, lightY-0.035, 0.05, lightW-0.10, 0.025, 0.10)

	// 5. Front leaning rail & foul-ball protective screen section.
	railY := slabH + 0.92
	railZ := hd - 0.12
	// Leave a 0.90m entry gap on the right side for players to jog onto the field.
	gapW := math.Min(0.92, w*0.20)
	railStartX := -hw + 0.16
	railEndX := hw - 0.16 - gapW
	if railEndX > railStartX+0.5 {
		// Top padded leaning pipe rail & mid rail.
		mdgotAddCylinderAxis(b.metal, [3]float64{railStartX, railY, railZ}, [3]float64{railEndX, railY, railZ}, 0.032, 0.032, 10)
		mdgotAddCylinderAxis(b.metal, [3]float64{railStartX, railY - 0.36, railZ}, [3]float64{railEndX, railY - 0.36, railZ}, 0.020, 0.020, 8)
		// Rail vertical stanchions.
		stanchions := int(math.Max(2, math.Round((railEndX-railStartX)/1.25)+1))
		for i := 0; i < stanchions; i++ {
			sx := railStartX + (railEndX-railStartX)*float64(i)/float64(stanchions-1)
			mdgotAddCylinderY(b.metal, sx, slabH+0.14, railZ, 0.022, 0.022, railY-(slabH+0.14), 8)
		}
		// Upper foul-ball wire protective fence screen along the left 60% of the rail.
		screenEndX := railStartX + (railEndX-railStartX)*0.62
		screenTopY := math.Min(railY+0.68, frontH-0.25)
		mdgotAddCylinderAxis(b.metal, [3]float64{railStartX, screenTopY, railZ}, [3]float64{screenEndX, screenTopY, railZ}, 0.022, 0.022, 8)
		mdgotAddCylinderY(b.metal, screenEndX, railY, railZ, 0.022, 0.022, screenTopY-railY, 8)
		mdgotAddChainLinkPanel(b.screen,
			[3]float64{railStartX, railY + 0.02, railZ},
			[3]float64{screenEndX, railY + 0.02, railZ},
			screenTopY-railY-0.04, 0.24, 0.008)
	}

	// 6. Long wooden players' bench along the rear wall.
	benchSpan := w - 2*wallT - 0.45
	benchX0 := -hw + wallT + 0.22
	benchX1 := benchX0 + benchSpan
	benchCenterX := (benchX0 + benchX1) * 0.5
	benchSeatY := slabH + 0.44
	benchZ := -hd + wallT + 0.32
	if benchSpan > 0.8 {
		// Twin varnished cedar seat planks.
		mdgotAddBox(b.seat, benchCenterX, benchSeatY, benchZ-0.10, benchSpan, 0.045, 0.17)
		mdgotAddBox(b.seat, benchCenterX, benchSeatY, benchZ+0.10, benchSpan, 0.045, 0.17)
		// Angled backrest plank mounted along rear wall.
		mdgotAddRotBox(b.seat, benchCenterX, benchSeatY+0.34, -hd+wallT+0.07, benchSpan, 0.22, 0.04, -0.10, 0, 0)
		// Cast-steel bench support brackets.
		legCount := int(math.Max(2, math.Round(benchSpan/1.45)+1))
		for i := 0; i < legCount; i++ {
			lx := benchX0 + 0.18 + (benchSpan-0.36)*float64(i)/float64(legCount-1)
			mdgotAddBox(b.metal, lx, slabH+(benchSeatY-slabH)*0.5, benchZ-0.14, 0.05, benchSeatY-slabH, 0.06)
			mdgotAddBox(b.metal, lx, slabH+(benchSeatY-slabH)*0.5, benchZ+0.14, 0.05, benchSeatY-slabH, 0.06)
			mdgotAddBox(b.metal, lx, benchSeatY-0.04, benchZ, 0.06, 0.05, 0.38)
			mdgotAddBox(b.metal, lx, slabH+0.015, benchZ, 0.10, 0.03, 0.42)
		}
	}

	// 7. Optional baseball team gear: vertical bat rack with ash bats, batting helmets, orange beverage cooler.
	if opts.Gear {
		mdgotBuildBaseballGear(b, opts, rng, slabH, wallT, benchSeatY)
	}
}

func mdgotBuildBaseballGear(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG, slabH, wallT, benchSeatY float64) {
	hw, hd := opts.Width*0.5, opts.Depth*0.5
	innerLeft := -hw + wallT + 0.06
	innerRight := hw - wallT - 0.06
	rearInnerZ := -hd + wallT + 0.05

	// A. Vertical Wooden Bat Rack against the left side wall holding 6 turned ash bats.
	rackZ0 := rearInnerZ + 0.58
	rackLen := math.Min(0.95, opts.Depth-wallT-0.85)
	if rackLen >= 0.48 {
		rackCenterZ := rackZ0 + rackLen*0.5
		rackX := innerLeft + 0.09
		// Base tray, vertical end posts, and slotted upper rail.
		mdgotAddBox(b.wood, rackX, slabH+0.03, rackCenterZ, 0.18, 0.06, rackLen)
		mdgotAddBox(b.wood, rackX-0.06, slabH+0.42, rackZ0+0.03, 0.05, 0.78, 0.06)
		mdgotAddBox(b.wood, rackX-0.06, slabH+0.42, rackZ0+rackLen-0.03, 0.05, 0.78, 0.06)
		mdgotAddBox(b.wood, rackX, slabH+0.74, rackCenterZ, 0.16, 0.05, rackLen)

		batCount := int(math.Min(7, math.Max(4, math.Floor(rackLen/0.13))))
		for i := 0; i < batCount; i++ {
			bz := rackZ0 + 0.08 + (rackLen-0.16)*float64(i)/float64(batCount-1)
			tilt := rng.rangeF64(-0.04, 0.04)
			batH := rng.rangeF64(0.84, 0.90)
			mdgotAddBaseballBat(b, [3]float64{rackX + 0.02, slabH + 0.06, bz}, [3]float64{rackX - 0.02, slabH + 0.06 + batH, bz + tilt})
		}
	}

	// B. Wall-mounted Helmet Shelf & 3 Batting Helmets on the rear wall above the bench.
	shelfW := math.Min(1.35, opts.Width*0.28)
	shelfX := -hw*0.25 + rng.rangeF64(-0.08, 0.08)
	shelfY := slabH + 1.44
	shelfZ := rearInnerZ + 0.15
	mdgotAddBox(b.wood, shelfX, shelfY, shelfZ, shelfW, 0.035, 0.30)
	// Shelf support brackets.
	mdgotAddBox(b.metal, shelfX-shelfW*0.38, shelfY-0.08, rearInnerZ+0.08, 0.03, 0.14, 0.16)
	mdgotAddBox(b.metal, shelfX+shelfW*0.38, shelfY-0.08, rearInnerZ+0.08, 0.03, 0.14, 0.16)
	helmCount := 3
	if shelfW < 0.95 {
		helmCount = 2
	}
	for i := 0; i < helmCount; i++ {
		hx := shelfX - shelfW*0.34 + shelfW*0.68*float64(i)/float64(math.Max(1, float64(helmCount-1)))
		yaw := rng.rangeF64(-0.22, 0.22)
		mdgotAddBattingHelmet(b, hx, shelfY+0.02, shelfZ+0.01, yaw)
	}

	// C. Classic Orange 5-Gallon Beverage Cooler on a wooden/steel stand near the right side.
	coolerX := innerRight - 0.28
	coolerZ := rearInnerZ + 0.85
	if coolerZ > hd-0.50 {
		coolerZ = hd - 0.50
	}
	standH := 0.42
	// Cooler stand frame.
	mdgotAddBox(b.metal, coolerX, slabH+standH-0.02, coolerZ, 0.44, 0.04, 0.44)
	for _, dx := range []float64{-0.19, 0.19} {
		for _, dz := range []float64{-0.19, 0.19} {
			mdgotAddBox(b.metal, coolerX+dx, slabH+standH*0.5, coolerZ+dz, 0.04, standH, 0.04)
		}
	}
	// Orange cylindrical insulated barrel body.
	coolerBaseY := slabH + standH
	coolerH := 0.50
	coolerR := 0.19
	mdgotAddCylinderY(b.accent, coolerX, coolerBaseY, coolerZ, coolerR*0.95, coolerR, coolerH, 16)
	// White screw-on insulated lid & recessed top handle.
	mdgotAddCylinderY(b.gear, coolerX, coolerBaseY+coolerH, coolerZ, coolerR*1.03, coolerR*1.01, 0.065, 16)
	mdgotAddBox(b.gear, coolerX, coolerBaseY+coolerH+0.075, coolerZ, 0.16, 0.03, 0.04)
	// Front push-button spigot facing +Z.
	mdgotAddBox(b.gear, coolerX, coolerBaseY+0.09, coolerZ+coolerR+0.03, 0.04, 0.05, 0.07)
	// Side paper-cup dispenser tube.
	mdgotAddCylinderY(b.gear, coolerX-coolerR-0.045, coolerBaseY+0.12, coolerZ, 0.042, 0.042, 0.34, 10)
	// Extra batting helmet resting on the bench near the right end.
	mdgotAddBattingHelmet(b, innerRight-0.65, benchSeatY+0.022, rearInnerZ+0.30, rng.rangeF64(-0.35, 0.35))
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

func mdgotAddBattingHelmet(b *mdgotBuckets, cx, yBase, cz, yaw float64) {
	// Hemispherical shell dome.
	mdgotAddHemisphere(b.accent, cx, yBase+0.04, cz, 0.125, 0.125, 0.14, 6, 12, false)
	// Lower rim collar.
	mdgotAddCylinderY(b.accent, cx, yBase, cz, 0.126, 0.125, 0.045, 12)
	// Front visor bill oriented along yaw (+Z default).
	bx := cx + math.Sin(yaw)*0.135
	bz := cz + math.Cos(yaw)*0.135
	mdgotAddRotBox(b.accent, bx, yBase+0.042, bz, 0.16, 0.022, 0.095, 0.14, yaw, 0)
	// Cheek ear-flap on left side.
	ex := cx + math.Cos(yaw)*0.115
	ez := cz - math.Sin(yaw)*0.115
	mdgotAddRotBox(b.accent, ex, yBase+0.025, ez, 0.024, 0.075, 0.085, 0, yaw, 0)
	// White team logo badge on front forehead.
	lx := cx + math.Sin(yaw)*0.128
	lz := cz + math.Cos(yaw)*0.128
	mdgotAddRotBox(b.gear, lx, yBase+0.095, lz, 0.042, 0.036, 0.014, -0.25, yaw, 0)
}

// -----------------------------------------------------------------------------
// Style 2: Pro soccer technical-area curved plexiglass bench shelter
// -----------------------------------------------------------------------------

func mdgotBuildSoccer(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	hw, hd := w*0.5, d*0.5
	deckH := 0.07

	// 1. Low-profile brushed aluminum base sill & anti-slip charcoal deck.
	mdgotAddBox(b.structure, 0, deckH*0.5, 0, w-0.06, deckH, d-0.06)
	// Perimeter extruded aluminum frame rails.
	mdgotAddBox(b.metal, 0, deckH*0.5, hd-0.03, w, deckH+0.01, 0.06)
	mdgotAddBox(b.metal, 0, deckH*0.5, -hd+0.03, w, deckH+0.01, 0.06)
	mdgotAddBox(b.metal, -hw+0.03, deckH*0.5, 0, 0.06, deckH+0.01, d)
	mdgotAddBox(b.metal, hw-0.03, deckH*0.5, 0, 0.06, deckH+0.01, d)
	// Rear lower aluminum kick-panel + club-color sponsor fascia strip.
	kickH := 0.36
	mdgotAddBox(b.metal, 0, deckH+kickH*0.5, -hd+0.05, w-0.08, kickH, 0.045)
	mdgotAddBox(b.accent, 0, deckH+kickH*0.5, -hd+0.08, w-0.16, 0.14, 0.018)

	// 2. Curved C-profile aluminum arch ribs & tinted curved polycarbonate/acrylic canopy.
	// Build a smooth profile in (z, y) from rear bottom (-hd+0.06, deckH) up the rear curve
	// and arching forward over the seats to (+hd, h*0.88).
	arcPts := mdgotSoccerArcProfile(d, h, deckH, 16)
	ribCount := int(math.Max(3, math.Round(w/1.45)+1))
	for i := 0; i < ribCount; i++ {
		rx := -hw + 0.05 + (w-0.10)*float64(i)/float64(ribCount-1)
		for j := 0; j < len(arcPts)-1; j++ {
			p0 := [3]float64{rx, arcPts[j][1], arcPts[j][0]}
			p1 := [3]float64{rx, arcPts[j+1][1], arcPts[j+1][0]}
			mdgotAddBeam(b.metal, p0, p1, 0.055, 0.075)
		}
	}
	// Longitudinal horizontal aluminum purlins tying the arch ribs together.
	for _, idx := range []int{0, 4, 8, 12, len(arcPts) - 1} {
		pt := arcPts[idx]
		mdgotAddBox(b.metal, 0, pt[1], pt[0], w-0.04, 0.05, 0.05)
	}
	// Aerodynamic front nose drip-edge trim.
	frontTip := arcPts[len(arcPts)-1]
	mdgotAddBox(b.accent, 0, frontTip[1]-0.01, frontTip[0]+0.035, w, 0.06, 0.03)

	// Translucent curved acrylic canopy sheets spanning between ribs.
	mdgotAddCurvedSheet(b.roof, arcPts, -hw+0.06, hw-0.06, 0.016)

	// Side acrylic windscreen panels closing left and right flanks inside the arch curve.
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - 0.055)
		mdgotAddSoccerSidePanel(b.screen, sx, arcPts, -hd+0.08, hd-0.25, deckH+0.04)
		// Front low aluminum corner bumper post.
		mdgotAddCylinderY(b.metal, side*(hw-0.06), deckH, hd-0.12, 0.025, 0.025, 0.65, 8)
	}

	// 3. Row of contoured racing-style padded leather team bucket seats.
	usableW := w - 0.52
	seatPitch := 0.64
	seatCount := int(math.Max(2, math.Floor(usableW/seatPitch)))
	if seatCount > 18 {
		seatCount = 18
	}
	// Twin continuous brushed aluminum seat mounting rails + floor pedestals.
	railY := deckH + 0.34
	seatZ := -hd + 0.66
	if seatZ > 0.15 {
		seatZ = 0.15
	}
	railSpan := float64(seatCount-1)*seatPitch + 0.48
	if railSpan > usableW {
		railSpan = usableW
	}
	mdgotAddBox(b.metal, 0, railY, seatZ-0.14, railSpan, 0.05, 0.05)
	mdgotAddBox(b.metal, 0, railY, seatZ+0.14, railSpan, 0.05, 0.05)
	pedCount := int(math.Max(2, math.Round(railSpan/1.5)+1))
	for i := 0; i < pedCount; i++ {
		px := -railSpan*0.44 + railSpan*0.88*float64(i)/float64(pedCount-1)
		mdgotAddBox(b.metal, px, deckH+(railY-deckH)*0.5, seatZ, 0.06, railY-deckH, 0.36)
		mdgotAddBox(b.metal, px, deckH+0.015, seatZ, 0.14, 0.03, 0.44)
	}
	for i := 0; i < seatCount; i++ {
		var sx float64
		if seatCount == 1 {
			sx = 0
		} else {
			span := float64(seatCount-1) * seatPitch
			sx = -span*0.5 + float64(i)*seatPitch
		}
		mdgotAddRacingBucketSeat(b, sx, railY+0.03, seatZ)
	}

	// 4. Optional soccer team gear: water-bottle carrier, coach's clipboard, tactical board & match ball.
	if opts.Gear {
		mdgotBuildSoccerGear(b, opts, rng, deckH, seatZ, railY)
	}
}

func mdgotSoccerArcProfile(depth, height, deckH float64, segs int) [][2]float64 {
	hd := depth * 0.5
	pts := make([][2]float64, 0, segs+1)
	// Lower rear vertical/gently curved riser (first 30% of segments), then smooth arch forward.
	p0 := [2]float64{-hd + 0.06, deckH + 0.02}
	p1 := [2]float64{-hd + 0.04, height * 0.86}
	p2 := [2]float64{-hd * 0.15, height * 1.04}
	p3 := [2]float64{hd, height * 0.90}
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		u := 1.0 - t
		// Cubic Bezier curve in (z, y).
		z := u*u*u*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t*t*t*p3[0]
		y := u*u*u*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t*t*t*p3[1]
		pts = append(pts, [2]float64{z, y})
	}
	return pts
}

func mdgotAddCurvedSheet(sm *mdgotSubmesh, arc [][2]float64, x0, x1, thick float64) {
	halfT := thick * 0.5
	for i := 0; i < len(arc)-1; i++ {
		z0, y0 := arc[i][0], arc[i][1]
		z1, y1 := arc[i+1][0], arc[i+1][1]
		dz, dy := z1-z0, y1-y0
		segL := math.Sqrt(dz*dz + dy*dy)
		if segL < 1e-6 {
			continue
		}
		// Outward normal in (z, y) plane: rotate tangent (dz, dy) CCW -> (-dy, dz) or (+dy, -dz).
		// Along arc, moving from rear-bottom up and forward (+y then +z), outward normal points (-z, +y).
		nz := -dy / segL
		ny := dz / segL

		u0 := float32(i) / float32(len(arc)-1)
		u1 := float32(i+1) / float32(len(arc)-1)

		// Outer face.
		o00 := math3d.Vec3{X: float32(x0), Y: float32(y0 + ny*halfT), Z: float32(z0 + nz*halfT)}
		o10 := math3d.Vec3{X: float32(x1), Y: float32(y0 + ny*halfT), Z: float32(z0 + nz*halfT)}
		o11 := math3d.Vec3{X: float32(x1), Y: float32(y1 + ny*halfT), Z: float32(z1 + nz*halfT)}
		o01 := math3d.Vec3{X: float32(x0), Y: float32(y1 + ny*halfT), Z: float32(z1 + nz*halfT)}
		mdgotAddQuad(sm, o00, o01, o11, o10,
			math3d.Vec2{X: 0, Y: u0}, math3d.Vec2{X: 0, Y: u1},
			math3d.Vec2{X: 1, Y: u1}, math3d.Vec2{X: 1, Y: u0})

		// Inner face.
		i00 := math3d.Vec3{X: float32(x0), Y: float32(y0 - ny*halfT), Z: float32(z0 - nz*halfT)}
		i10 := math3d.Vec3{X: float32(x1), Y: float32(y0 - ny*halfT), Z: float32(z0 - nz*halfT)}
		i11 := math3d.Vec3{X: float32(x1), Y: float32(y1 - ny*halfT), Z: float32(z1 - nz*halfT)}
		i01 := math3d.Vec3{X: float32(x0), Y: float32(y1 - ny*halfT), Z: float32(z1 - nz*halfT)}
		mdgotAddQuad(sm, i00, i10, i11, i01,
			math3d.Vec2{X: 0, Y: u0}, math3d.Vec2{X: 1, Y: u0},
			math3d.Vec2{X: 1, Y: u1}, math3d.Vec2{X: 0, Y: u1})
	}
}

func mdgotAddSoccerSidePanel(sm *mdgotSubmesh, x float64, arc [][2]float64, zBack, zFront, yBase float64) {
	// Triangulate a fan from the rear-bottom corner to the upper arch points up to zFront.
	anchor := math3d.Vec3{X: float32(x), Y: float32(yBase), Z: float32(zBack)}
	frontFoot := math3d.Vec3{X: float32(x), Y: float32(yBase), Z: float32(zFront)}
	var prev math3d.Vec3
	hasPrev := false
	for _, pt := range arc {
		z := pt[0]
		if z > zFront {
			z = zFront
		}
		cur := math3d.Vec3{X: float32(x), Y: float32(pt[1]), Z: float32(z)}
		if hasPrev {
			mdgotAddTri(sm, anchor, prev, cur,
				math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 1})
		}
		prev = cur
		hasPrev = true
		if pt[0] >= zFront {
			break
		}
	}
	if hasPrev {
		mdgotAddTri(sm, anchor, prev, frontFoot,
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 1, Y: 0})
	}
}

func mdgotAddRacingBucketSeat(b *mdgotBuckets, cx, yBase, cz float64) {
	// Seat cushion pan + raised side thigh bolsters.
	mdgotAddBox(b.seat, cx, yBase+0.045, cz+0.03, 0.36, 0.085, 0.44)
	mdgotAddRotBox(b.accent, cx-0.20, yBase+0.085, cz+0.03, 0.08, 0.11, 0.44, 0, 0, 0.24)
	mdgotAddRotBox(b.accent, cx+0.20, yBase+0.085, cz+0.03, 0.08, 0.11, 0.44, 0, 0, -0.24)

	// Reclined racing backrest core (-0.18 rad backward tilt).
	backTilt := -0.18
	mdgotAddRotBox(b.seat, cx, yBase+0.40, cz-0.21, 0.34, 0.62, 0.09, backTilt, 0, 0)
	// Sculpted side torso bolsters (club accent).
	mdgotAddRotBox(b.accent, cx-0.20, yBase+0.40, cz-0.17, 0.085, 0.58, 0.14, backTilt, 0.22, 0)
	mdgotAddRotBox(b.accent, cx+0.20, yBase+0.40, cz-0.17, 0.085, 0.58, 0.14, backTilt, -0.22, 0)

	// Tapered racing headrest + silver harness grommet trim.
	mdgotAddRotBox(b.seat, cx, yBase+0.78, cz-0.28, 0.24, 0.22, 0.09, backTilt*0.6, 0, 0)
	mdgotAddRotBox(b.metal, cx-0.06, yBase+0.68, cz-0.21, 0.055, 0.035, 0.025, backTilt, 0, 0)
	mdgotAddRotBox(b.metal, cx+0.06, yBase+0.68, cz-0.21, 0.055, 0.035, 0.025, backTilt, 0, 0)
	// Rear plastic seat shell backing.
	mdgotAddRotBox(b.structure, cx, yBase+0.44, cz-0.265, 0.40, 0.68, 0.03, backTilt, 0, 0)
}

func mdgotBuildSoccerGear(b *mdgotBuckets, opts mdgotOptions, rng *mdgotRNG, deckH, seatZ, railY float64) {
	hw, hd := opts.Width*0.5, opts.Depth*0.5

	// A. 6-Slot Water-Bottle Carrier with squeeze sports bottles near the front-right end.
	caddyX := hw - 0.42
	caddyZ := hd - 0.36
	if caddyZ < seatZ+0.36 {
		caddyZ = seatZ + 0.36
	}
	// Carrier tray & central fold-up handle.
	mdgotAddBox(b.metal, caddyX, deckH+0.04, caddyZ, 0.30, 0.08, 0.20)
	mdgotAddBox(b.metal, caddyX, deckH+0.18, caddyZ, 0.30, 0.025, 0.025)
	mdgotAddBox(b.metal, caddyX-0.14, deckH+0.16, caddyZ, 0.022, 0.24, 0.025)
	mdgotAddBox(b.metal, caddyX+0.14, deckH+0.16, caddyZ, 0.022, 0.24, 0.025)
	mdgotAddCylinderAxis(b.metal,
		[3]float64{caddyX - 0.14, deckH + 0.28, caddyZ},
		[3]float64{caddyX + 0.14, deckH + 0.28, caddyZ}, 0.014, 0.014, 8)
	// Six squeeze water bottles (2 rows x 3 cols).
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			bx := caddyX - 0.09 + float64(col)*0.09
			bz := caddyZ - 0.048 + float64(row)*0.096
			bh := 0.18 + rng.rangeF64(-0.008, 0.008)
			mdgotAddCylinderY(b.accent, bx, deckH+0.04, bz, 0.034, 0.035, bh, 10)
			mdgotAddCylinderY(b.gear, bx, deckH+0.04+bh, bz, 0.033, 0.024, 0.032, 10)
			mdgotAddCylinderY(b.gear, bx, deckH+0.04+bh+0.032, bz, 0.010, 0.008, 0.020, 8)
		}
	}

	// B. Coach's Tactical Board on tripod stand near left end.
	boardX := -hw + 0.44
	boardZ := hd - 0.42
	if boardZ < seatZ+0.34 {
		boardZ = seatZ + 0.34
	}
	boardYaw := 0.28 + rng.rangeF64(-0.06, 0.06)
	// Tripod legs.
	mdgotAddBeam(b.metal, [3]float64{boardX, deckH + 0.96, boardZ}, [3]float64{boardX - 0.18, deckH, boardZ + 0.16}, 0.02, 0.02)
	mdgotAddBeam(b.metal, [3]float64{boardX, deckH + 0.96, boardZ}, [3]float64{boardX + 0.18, deckH, boardZ + 0.16}, 0.02, 0.02)
	mdgotAddBeam(b.metal, [3]float64{boardX, deckH + 0.96, boardZ}, [3]float64{boardX, deckH, boardZ - 0.20}, 0.02, 0.02)
	// Aluminum framed pitch tactical board.
	mdgotAddRotBox(b.metal, boardX, deckH+1.16, boardZ, 0.62, 0.44, 0.028, -0.14, boardYaw, 0)
	mdgotAddRotBox(b.wood, boardX+math.Sin(boardYaw)*0.016, deckH+1.16, boardZ+math.Cos(boardYaw)*0.016, 0.56, 0.38, 0.012, -0.14, boardYaw, 0)
	// White center pitch line & penalty box markings.
	mdgotAddRotBox(b.gear, boardX+math.Sin(boardYaw)*0.024, deckH+1.16, boardZ+math.Cos(boardYaw)*0.024, 0.012, 0.36, 0.006, -0.14, boardYaw, 0)

	// C. Coach's Clipboard resting on the rightmost seat cushion.
	clipX := math.Min(hw-0.55, 0.64)
	clipY := railY + 0.125
	clipYaw := rng.rangeF64(-0.25, 0.25)
	mdgotAddRotBox(b.structure, clipX, clipY, seatZ+0.04, 0.24, 0.012, 0.33, 0, clipYaw, 0)
	mdgotAddRotBox(b.gear, clipX, clipY+0.008, seatZ+0.04, 0.20, 0.006, 0.28, 0, clipYaw, 0)
	mdgotAddRotBox(b.metal, clipX-math.Sin(clipYaw)*0.13, clipY+0.014, seatZ+0.04-math.Cos(clipYaw)*0.13, 0.09, 0.014, 0.035, 0, clipYaw, 0)

	// D. Match soccer ball resting on deck near the bottle carrier.
	ballX := caddyX - 0.34
	ballZ := caddyZ + 0.04
	mdgotAddHemisphere(b.gear, ballX, deckH+0.11, ballZ, 0.11, 0.11, 0.11, 6, 12, true)
	mdgotAddHemisphere(b.seat, ballX, deckH+0.11, ballZ, 0.112, 0.042, 0.112, 3, 8, true)
}

// -----------------------------------------------------------------------------
// Style 3: Community park galvanized chain-link softball dugout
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
		return mdgotReport{}, errors.New("gen mesh dugout: output path is required")
	}
	built, rep, err := mdgotBuild(opts)
	if err != nil {
		return mdgotReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh dugout: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh dugout: mkdir: %w", err)
	}
	if err := mdgotWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdgotReport{}, fmt.Errorf("gen mesh dugout: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdgotWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-dugout-*.tmp")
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

func mdgotAddQuadPrism(sm *mdgotSubmesh, fl, fr, br, bl [2]float64, y0Bot, y0Top, y1Bot, y1Top float64) {
	v := func(xz [2]float64, y float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(xz[0]), Y: float32(y), Z: float32(xz[1])}
	}
	flB, flT := v(fl, y0Bot), v(fl, y0Top)
	frB, frT := v(fr, y0Bot), v(fr, y0Top)
	brB, brT := v(br, y1Bot), v(br, y1Top)
	blB, blT := v(bl, y1Bot), v(bl, y1Top)

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mdgotAddQuad(sm, flT, frT, brT, blT, u00, u10, u11, u01) // top
	mdgotAddQuad(sm, blB, brB, frB, flB, u00, u10, u11, u01) // bottom
	mdgotAddQuad(sm, flB, frB, frT, flT, u00, u10, u11, u01) // front
	mdgotAddQuad(sm, brB, blB, blT, brT, u00, u10, u11, u01) // back
	mdgotAddQuad(sm, frB, brB, brT, frT, u00, u10, u11, u01) // right
	mdgotAddQuad(sm, blB, flB, flT, blT, u00, u10, u11, u01) // left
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
