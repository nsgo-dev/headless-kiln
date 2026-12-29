package meshgr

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
	mgfckStyleColonial = "colonial"
	mgfckStyleGothic   = "gothic"
	mgfckStyleModern   = "modern"

	mgfckDefaultWidth  = 0.56
	mgfckDefaultDepth  = 0.34
	mgfckDefaultHeight = 2.15
	mgfckDefaultHour   = 10.0
	mgfckDefaultMinute = 10.0
	mgfckDefaultSwing  = 0.25

	mgfckMinWidth  = 0.25
	mgfckMaxWidth  = 2.0
	mgfckMinDepth  = 0.15
	mgfckMaxDepth  = 1.5
	mgfckMinHeight = 0.8
	mgfckMaxHeight = 5.0
)

var MeshgrandfatherclockCommand = &clikit.Command{
	Name:    "meshgrandfatherclock",
	Summary: "Generate procedural longcase pendulum grandfather clock GLBs with chime weights and moonphase dial (colonial, gothic, modern, georgian, gothic-mansion, steampunk)",
	Define:  mgfckDefine,
}

type mgfckOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	hour   float64
	minute float64
	swing  float64
	lit    bool
	seed   int64
}

type mgfckReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hour      float64    `json:"hour"`
	Minute    float64    `json:"minute"`
	Swing     float64    `json:"swing"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgfckResult struct {
	clikit.Result
	mgfckReport
}

func mgfckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		hour    float64
		minute  float64
		swing   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgfckStyleColonial, "grandfather clock `style`: colonial, gothic, modern, or one of "+strings.Join(mgrdfStyleNames, ", ")+", the Georgian mahogany, Gothic mansion and steampunk observatory tall-case clocks")
	fs.Float64Var(&width, "width", mgfckDefaultWidth, "cabinet `width` in meters (0.25..2.0; 0 for the style default or 0.35..1.40 with "+strings.Join(mgrdfStyleNames, ", ")+")")
	fs.Float64Var(&depth, "depth", mgfckDefaultDepth, "cabinet `depth` in meters (0.15..1.5; 0 for the style default or 0.22..0.90 with "+strings.Join(mgrdfStyleNames, ", ")+")")
	fs.Float64Var(&height, "height", mgfckDefaultHeight, "overall `height` in meters (0.8..5.0; 0 for the style default or 1.40..4.20 with "+strings.Join(mgrdfStyleNames, ", ")+")")
	fs.Float64Var(&hour, "hour", mgfckDefaultHour, "clock `hour` hand position (0..12; default 10.15 with "+strings.Join(mgrdfStyleNames, ", ")+")")
	fs.Float64Var(&minute, "minute", mgfckDefaultMinute, "clock `minute` hand position (0..60)")
	fs.Float64Var(&swing, "swing", mgfckDefaultSwing, "pendulum `swing` deflection (-1..1), or angle in degrees (-15..15, default 8) with "+strings.Join(mgrdfStyleNames, ", "))
	fs.BoolVar(&lit, "lit", true, "enable warm backlit dial and interior cabinet glow")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for weight heights and moonphase angle")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grandfatherclock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grandfatherclock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mgrdfStyleValues[style]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return mgrdfRun(a, set, mgrdfArgs{style: style, width: width, depth: depth, height: height, hour: hour, swing: swing, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if !mgfckValidStyle(style) {
			return clikit.Usagef("-style must be colonial, gothic, modern, or %s, got %q", strings.Join(mgrdfStyleNames, ", "), style)
		}
		if err := mgfckValidateFloat("width", width, mgfckMinWidth, mgfckMaxWidth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mgfckValidateFloat("depth", depth, mgfckMinDepth, mgfckMaxDepth); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mgfckValidateFloat("height", height, mgfckMinHeight, mgfckMaxHeight); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mgfckValidateFloat("hour", hour, 0, 12); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mgfckValidateFloat("minute", minute, 0, 60); err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := mgfckValidateFloat("swing", swing, -1, 1); err != nil {
			return clikit.Usagef("%v", err)
		}

		opts := mgfckOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			hour:   hour,
			minute: minute,
			swing:  swing,
			lit:    lit,
			seed:   seed,
		}

		rep, err := mgfckWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgfckResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgrandfatherclock"},
			mgfckReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, time=%02d:%02d, swing=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height,
				int(rep.Hour), int(rep.Minute), rep.Swing, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgfckValidStyle(s string) bool {
	switch s {
	case mgfckStyleColonial, mgfckStyleGothic, mgfckStyleModern:
		return true
	default:
		return false
	}
}

func mgfckValidateFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("-%s must be finite in [%.2f, %.2f], got %v", name, lo, hi, v)
	}
	return nil
}

type mgfckPalette struct {
	woodColor     [3]float64
	woodRoughness float32
	woodMetallic  float32

	trimColor     [3]float64
	trimRoughness float32
	trimMetallic  float32

	metalColor     [3]float64
	metalRoughness float32
	metalMetallic  float32

	dialColor       [3]float64
	dialRoughness   float32
	dialEmissiveMul float32

	moonSkyColor     [3]float64
	moonSkyRoughness float32
	moonSkyMetallic  float32

	ironColor     [3]float64
	ironRoughness float32
	ironMetallic  float32

	glassColor     [3]float64
	glassAlpha     float32
	glassRoughness float32

	glowColor       [3]float64
	glowEmissiveMul float32
}

func mgfckPaletteForStyle(style string) mgfckPalette {
	switch style {
	case mgfckStyleGothic:
		return mgfckPalette{
			woodColor:        mgfckHexToLinear(0x36, 0x24, 0x18), // dark aged oak
			woodRoughness:    0.66,
			woodMetallic:     0.02,
			trimColor:        mgfckHexToLinear(0x21, 0x15, 0x0e), // deep espresso oak trim
			trimRoughness:    0.58,
			trimMetallic:     0.03,
			metalColor:       mgfckHexToLinear(0xb8, 0x92, 0x42), // aged antique brass
			metalRoughness:   0.32,
			metalMetallic:    0.88,
			dialColor:        mgfckHexToLinear(0xdf, 0xd1, 0xb2), // aged parchment ivory
			dialRoughness:    0.46,
			dialEmissiveMul:  0.34,
			moonSkyColor:     mgfckHexToLinear(0x12, 0x18, 0x38), // midnight indigo enamel
			moonSkyRoughness: 0.24,
			moonSkyMetallic:  0.12,
			ironColor:        mgfckHexToLinear(0x1b, 0x1c, 0x20), // wrought iron
			ironRoughness:    0.48,
			ironMetallic:     0.82,
			glassColor:       mgfckHexToLinear(0x88, 0x9c, 0xa2), // lightly smoked antique glass
			glassAlpha:       0.34,
			glassRoughness:   0.08,
			glowColor:        mgfckHexToLinear(0xff, 0xb8, 0x5c), // warm candlelight amber
			glowEmissiveMul:  2.2,
		}
	case mgfckStyleModern:
		return mgfckPalette{
			woodColor:        mgfckHexToLinear(0x26, 0x20, 0x1d), // sleek dark smoked walnut / ebony
			woodRoughness:    0.34,
			woodMetallic:     0.04,
			trimColor:        mgfckHexToLinear(0x18, 0x17, 0x18), // matte charcoal inlay
			trimRoughness:    0.40,
			trimMetallic:     0.12,
			metalColor:       mgfckHexToLinear(0xd4, 0xd8, 0xde), // brushed chrome / satin steel
			metalRoughness:   0.22,
			metalMetallic:    0.94,
			dialColor:        mgfckHexToLinear(0xec, 0xee, 0xf0), // satin silvered white
			dialRoughness:    0.28,
			dialEmissiveMul:  0.42,
			moonSkyColor:     mgfckHexToLinear(0x20, 0x2a, 0x3a), // slate blue-grey
			moonSkyRoughness: 0.30,
			moonSkyMetallic:  0.24,
			ironColor:        mgfckHexToLinear(0x14, 0x16, 0x1a), // satin black steel
			ironRoughness:    0.26,
			ironMetallic:     0.86,
			glassColor:       mgfckHexToLinear(0xb4, 0xd2, 0xe0), // clear architectural glass
			glassAlpha:       0.28,
			glassRoughness:   0.04,
			glowColor:        mgfckHexToLinear(0xff, 0xec, 0xc8), // warm studio white LED
			glowEmissiveMul:  2.4,
		}
	default: // colonial
		return mgfckPalette{
			woodColor:        mgfckHexToLinear(0x5c, 0x26, 0x16), // rich polished mahogany
			woodRoughness:    0.38,
			woodMetallic:     0.02,
			trimColor:        mgfckHexToLinear(0x3a, 0x17, 0x0d), // darker walnut/mahogany recess
			trimRoughness:    0.46,
			trimMetallic:     0.02,
			metalColor:       mgfckHexToLinear(0xdc, 0xb2, 0x48), // polished brass
			metalRoughness:   0.20,
			metalMetallic:    0.92,
			dialColor:        mgfckHexToLinear(0xf2, 0xea, 0xd6), // warm cream enamel dial
			dialRoughness:    0.32,
			dialEmissiveMul:  0.38,
			moonSkyColor:     mgfckHexToLinear(0x16, 0x26, 0x54), // royal cobalt moonphase sky
			moonSkyRoughness: 0.22,
			moonSkyMetallic:  0.14,
			ironColor:        mgfckHexToLinear(0x18, 0x2a, 0x4a), // blued clockmaker steel
			ironRoughness:    0.24,
			ironMetallic:     0.90,
			glassColor:       mgfckHexToLinear(0xa2, 0xc4, 0xd0), // beveled clear glass
			glassAlpha:       0.32,
			glassRoughness:   0.06,
			glowColor:        mgfckHexToLinear(0xff, 0xd2, 0x82), // warm golden interior lamp
			glowEmissiveMul:  2.2,
		}
	}
}

type mgfckBuckets struct {
	wood    *mgfckSubmesh
	trim    *mgfckSubmesh
	metal   *mgfckSubmesh
	dial    *mgfckSubmesh
	moonSky *mgfckSubmesh
	iron    *mgfckSubmesh
	glass   *mgfckSubmesh
	glow    *mgfckSubmesh
}

type mgfckLayout struct {
	w, d, h float64

	plinthW, plinthD float64
	plinthTop        float64

	waistW, waistD float64
	waistBottom    float64
	waistTop       float64

	hoodW, hoodD float64
	hoodBottom   float64
	hoodTop      float64

	crownBottom float64
	crownTop    float64

	dialCenterY float64
	dialZ       float64
	dialR       float64
}

func mgfckComputeLayout(opts mgfckOptions) mgfckLayout {
	w, d, h := opts.width, opts.depth, opts.height
	plinthTop := h * 0.21
	waistBottom := h * 0.23
	waistTop := h * 0.635
	hoodBottom := h * 0.665
	hoodTop := h * 0.875
	crownBottom := hoodTop
	crownTop := h

	hoodW := w * 0.90
	hoodD := d * 0.90
	hoodInnerH := hoodTop - hoodBottom
	hoodInnerW := hoodW * 0.72
	dialR := math.Min(hoodInnerW*0.44, hoodInnerH*0.36)
	dialCenterY := hoodBottom + hoodInnerH*0.45

	return mgfckLayout{
		w:           w,
		d:           d,
		h:           h,
		plinthW:     w * 0.96,
		plinthD:     d * 0.96,
		plinthTop:   plinthTop,
		waistW:      w * 0.74,
		waistD:      d * 0.78,
		waistBottom: waistBottom,
		waistTop:    waistTop,
		hoodW:       hoodW,
		hoodD:       hoodD,
		hoodBottom:  hoodBottom,
		hoodTop:     hoodTop,
		crownBottom: crownBottom,
		crownTop:    crownTop,
		dialCenterY: dialCenterY,
		dialZ:       hoodD*0.5 - d*0.09,
		dialR:       dialR,
	}
}

func mgfckBuild(opts mgfckOptions) (*scenemodel.Built, mgfckReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.style))
	if style == "" {
		style = mgfckStyleColonial
	}
	if !mgfckValidStyle(style) {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: unsupported style %q", opts.style)
	}
	if opts.width == 0 {
		opts.width = mgfckDefaultWidth
	}
	if opts.depth == 0 {
		opts.depth = mgfckDefaultDepth
	}
	if opts.height == 0 {
		opts.height = mgfckDefaultHeight
	}
	if err := mgfckValidateFloat("width", opts.width, mgfckMinWidth, mgfckMaxWidth); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}
	if err := mgfckValidateFloat("depth", opts.depth, mgfckMinDepth, mgfckMaxDepth); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}
	if err := mgfckValidateFloat("height", opts.height, mgfckMinHeight, mgfckMaxHeight); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}
	if err := mgfckValidateFloat("hour", opts.hour, 0, 12); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}
	if err := mgfckValidateFloat("minute", opts.minute, 0, 60); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}
	if err := mgfckValidateFloat("swing", opts.swing, -1, 1); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: %w", err)
	}

	opts.style = style
	b := &mgfckBuckets{
		wood:    &mgfckSubmesh{},
		trim:    &mgfckSubmesh{},
		metal:   &mgfckSubmesh{},
		dial:    &mgfckSubmesh{},
		moonSky: &mgfckSubmesh{},
		iron:    &mgfckSubmesh{},
		glass:   &mgfckSubmesh{},
		glow:    &mgfckSubmesh{},
	}
	rng := mgfckNewRNG(opts.seed)
	lay := mgfckComputeLayout(opts)

	switch style {
	case mgfckStyleGothic:
		mgfckBuildGothic(b, lay, opts, rng)
	case mgfckStyleModern:
		mgfckBuildModern(b, lay, opts, rng)
	default:
		mgfckBuildColonial(b, lay, opts, rng)
	}

	allSubs := []*mgfckSubmesh{b.wood, b.trim, b.metal, b.dial, b.moonSky, b.iron, b.glass, b.glow}

	// Ground cleanly at Y = 0 without distorting proportions.
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mgfckReport{}, errors.New("gen mesh grandfatherclock: generated empty mesh")
	}
	shiftF := float32(-minY)
	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].Y += shiftF
		}
	}

	pal := mgfckPaletteForStyle(style)
	var dialEmissive, glowEmissive math3d.Vec3
	if opts.lit {
		dialEmissive = math3d.Vec3{
			X: float32(pal.dialColor[0]) * pal.dialEmissiveMul,
			Y: float32(pal.dialColor[1]) * pal.dialEmissiveMul,
			Z: float32(pal.dialColor[2]) * pal.dialEmissiveMul,
		}
		glowEmissive = math3d.Vec3{
			X: float32(pal.glowColor[0]) * pal.glowEmissiveMul,
			Y: float32(pal.glowColor[1]) * pal.glowEmissiveMul,
			Z: float32(pal.glowColor[2]) * pal.glowEmissiveMul,
		}
	}

	type mgfckSlot struct {
		name      string
		sub       *mgfckSubmesh
		color     [3]float64
		alpha     float32
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mgfckSlot{
		{
			name:      "grandfatherclock_cabinet_wood",
			sub:       b.wood,
			color:     pal.woodColor,
			alpha:     1.0,
			roughness: pal.woodRoughness,
			metallic:  pal.woodMetallic,
		},
		{
			name:      "grandfatherclock_cabinet_trim",
			sub:       b.trim,
			color:     pal.trimColor,
			alpha:     1.0,
			roughness: pal.trimRoughness,
			metallic:  pal.trimMetallic,
		},
		{
			name:      "grandfatherclock_metal_hardware",
			sub:       b.metal,
			color:     pal.metalColor,
			alpha:     1.0,
			roughness: pal.metalRoughness,
			metallic:  pal.metalMetallic,
		},
		{
			name:      "grandfatherclock_dial_face",
			sub:       b.dial,
			color:     pal.dialColor,
			alpha:     1.0,
			roughness: pal.dialRoughness,
			metallic:  0.04,
			emissive:  dialEmissive,
		},
		{
			name:      "grandfatherclock_moonphase_sky",
			sub:       b.moonSky,
			color:     pal.moonSkyColor,
			alpha:     1.0,
			roughness: pal.moonSkyRoughness,
			metallic:  pal.moonSkyMetallic,
		},
		{
			name:      "grandfatherclock_hands_and_chains",
			sub:       b.iron,
			color:     pal.ironColor,
			alpha:     1.0,
			roughness: pal.ironRoughness,
			metallic:  pal.ironMetallic,
		},
		{
			name:      "grandfatherclock_door_glass",
			sub:       b.glass,
			color:     pal.glassColor,
			alpha:     pal.glassAlpha,
			roughness: pal.glassRoughness,
			metallic:  0.04,
		},
		{
			name:      "grandfatherclock_interior_glow",
			sub:       b.glow,
			color:     pal.glowColor,
			alpha:     1.0,
			roughness: 0.20,
			metallic:  0.02,
			emissive:  glowEmissive,
		},
	}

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
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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

	nodeName := "grandfatherclock_" + style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: build scene graph: %w", err)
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

	rep := mgfckReport{
		Style:     style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Hour:      opts.hour,
		Minute:    opts.minute,
		Swing:     opts.swing,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgfckCleanVec3(bMin),
		BoundsMax: mgfckCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgfckWriteGLB(outPath string, opts mgfckOptions) (mgfckReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgfckReport{}, errors.New("gen mesh grandfatherclock: output path is required")
	}

	built, rep, err := mgfckBuild(opts)
	if err != nil {
		return mgfckReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: mkdir: %w", err)
	}
	if err := mgfckWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgfckReport{}, fmt.Errorf("gen mesh grandfatherclock: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

// mgfckBuildColonial builds a Georgian/Colonial mahogany longcase clock with
// stepped plinth, fluted hood columns, arched moonphase dial, glass waist door,
// broken-arch swan-neck pediment, and three turned brass urn finials.
func mgfckBuildColonial(b *mgfckBuckets, lay mgfckLayout, opts mgfckOptions, rng *mgfckRNG) {
	w, d, h := lay.w, lay.d, lay.h

	// 1. Stepped plinth base with carved ogee bracket feet.
	footH := h * 0.032
	footW := lay.plinthW * 0.22
	footD := lay.plinthD * 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (lay.plinthW*0.5 - footW*0.42)
			fz := sz * (lay.plinthD*0.5 - footD*0.42)
			mgfckAddBox(b.wood, mgfckVec3{fx, footH * 0.5, fz}, footW, footH, footD)
			mgfckAddBox(b.trim, mgfckVec3{fx, footH * 0.18, fz}, footW*1.06, footH*0.36, footD*1.06)
		}
	}
	// Decorative front scalloped apron between front feet.
	mgfckAddBox(b.wood, mgfckVec3{0, footH * 0.72, lay.plinthD*0.5 - d*0.03}, lay.plinthW*0.62, footH*0.56, d*0.06)

	// Main plinth body and molded base/top ledges.
	baseMoldingH := h * 0.018
	plinthBodyY0 := footH + baseMoldingH
	plinthBodyH := lay.plinthTop - plinthBodyY0 - h*0.018
	mgfckAddBox(b.wood, mgfckVec3{0, footH + baseMoldingH*0.5, 0}, lay.plinthW*1.04, baseMoldingH, lay.plinthD*1.04)
	mgfckAddBox(b.wood, mgfckVec3{0, plinthBodyY0 + plinthBodyH*0.5, 0}, lay.plinthW, plinthBodyH, lay.plinthD)

	// Front raised beveled plinth panel with darker mitered surround.
	panelW := lay.plinthW * 0.76
	panelH := plinthBodyH * 0.72
	panelY := plinthBodyY0 + plinthBodyH*0.5
	panelZ := lay.plinthD * 0.5
	mgfckAddBox(b.trim, mgfckVec3{0, panelY, panelZ + 0.004}, panelW+0.022, panelH+0.022, 0.010)
	mgfckAddBox(b.wood, mgfckVec3{0, panelY, panelZ + 0.010}, panelW, panelH, 0.014)

	// Stepped plinth-to-waist transition moldings.
	mgfckAddSteppedMolding(b.wood, b.trim, lay.plinthTop-h*0.018, lay.waistBottom, lay.plinthW*1.02, lay.plinthD*1.02, lay.waistW*1.04, lay.waistD*1.04, 3)

	// 2. Waist trunk (hollow enclosure with front beveled glass door).
	waistH := lay.waistTop - lay.waistBottom
	waistCenterY := lay.waistBottom + waistH*0.5
	wallT := math.Max(0.022, w*0.045)

	// Back wall, left/right side walls, bottom floor, top ceiling plate.
	mgfckAddBox(b.wood, mgfckVec3{0, waistCenterY, -lay.waistD*0.5 + wallT*0.5}, lay.waistW, waistH, wallT)
	mgfckAddBox(b.trim, mgfckVec3{0, waistCenterY, -lay.waistD*0.5 + wallT + 0.004}, lay.waistW-wallT*2, waistH-0.02, 0.008)
	for _, sx := range []float64{-1, 1} {
		mgfckAddBox(b.wood, mgfckVec3{sx * (lay.waistW*0.5 - wallT*0.5), waistCenterY, 0}, wallT, waistH, lay.waistD)
		// Decorative fluted quarter-columns along front waist corners.
		colX := sx * (lay.waistW*0.5 + wallT*0.18)
		colZ := lay.waistD*0.5 - wallT*0.35
		colR := wallT * 0.55
		mgfckAddCylinder(b.wood, mgfckVec3{colX, lay.waistBottom + 0.02, colZ}, mgfckVec3{colX, lay.waistTop - 0.02, colZ}, colR, colR, 10, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{colX, lay.waistBottom, colZ}, mgfckVec3{colX, lay.waistBottom + 0.022, colZ}, colR*1.18, colR*1.05, 10, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{colX, lay.waistTop - 0.022, colZ}, mgfckVec3{colX, lay.waistTop, colZ}, colR*1.05, colR*1.18, 10, true, true)
	}
	mgfckAddBox(b.trim, mgfckVec3{0, lay.waistBottom + 0.012, 0}, lay.waistW-wallT, 0.024, lay.waistD-wallT)
	mgfckAddBox(b.trim, mgfckVec3{0, lay.waistTop - 0.012, 0}, lay.waistW-wallT, 0.024, lay.waistD-wallT)

	// Waist front door frame (left/right stiles, top/bottom rails, glass pane, hinges, escutcheon).
	doorZ := lay.waistD*0.5 - wallT*0.35
	stileW := lay.waistW * 0.13
	railH := waistH * 0.075
	doorInnerW := lay.waistW - stileW*2
	doorInnerH := waistH - railH*2
	for _, sx := range []float64{-1, 1} {
		mgfckAddBox(b.wood, mgfckVec3{sx * (lay.waistW*0.5 - stileW*0.5), waistCenterY, doorZ}, stileW, waistH, wallT*0.7)
	}
	mgfckAddBox(b.wood, mgfckVec3{0, lay.waistBottom + railH*0.5, doorZ}, doorInnerW, railH, wallT*0.7)
	mgfckAddBox(b.wood, mgfckVec3{0, lay.waistTop - railH*0.5, doorZ}, doorInnerW, railH, wallT*0.7)
	// Inner mitered glass bead trim.
	mgfckAddFrameRect(b.trim, mgfckVec3{0, waistCenterY, doorZ + 0.002}, doorInnerW, doorInnerH, 0.010, wallT*0.55)
	// Beveled waist glass pane.
	mgfckAddBox(b.glass, mgfckVec3{0, waistCenterY, doorZ - 0.002}, doorInnerW-0.012, doorInnerH-0.012, 0.005)
	// Brass hinges (left) & keyhole escutcheon (right).
	for _, hy := range []float64{lay.waistBottom + waistH*0.20, lay.waistBottom + waistH*0.80} {
		mgfckAddCylinder(b.metal, mgfckVec3{-lay.waistW*0.5 - 0.002, hy - 0.018, doorZ + wallT*0.32}, mgfckVec3{-lay.waistW*0.5 - 0.002, hy + 0.018, doorZ + wallT*0.32}, 0.0045, 0.0045, 8, true, true)
	}
	mgfckAddBox(b.metal, mgfckVec3{lay.waistW*0.5 - stileW*0.5, waistCenterY, doorZ + wallT*0.38}, 0.014, 0.036, 0.004)
	mgfckAddBox(b.iron, mgfckVec3{lay.waistW*0.5 - stileW*0.5, waistCenterY, doorZ + wallT*0.41}, 0.004, 0.014, 0.003)

	// Warm interior glow diffuser tucked at the top of the waist cavity.
	mgfckAddBox(b.glow, mgfckVec3{0, lay.waistTop - 0.028, 0.01}, doorInnerW*0.70, 0.012, lay.waistD*0.36)

	// 3. Interior mechanism: 3 tubular brass chime weights + swinging brass pendulum.
	mgfckAddChimeWeights(b, lay, opts.style, rng)
	mgfckAddPendulum(b, lay, opts.style, opts.swing)

	// 4. Flared waist-to-hood corbel/cove molding.
	mgfckAddSteppedMolding(b.wood, b.trim, lay.waistTop, lay.hoodBottom, lay.waistW*1.04, lay.waistD*1.04, lay.hoodW*1.04, lay.hoodD*1.04, 3)

	// 5. Hood enclosure, fluted front columns, dial, moonphase lunette, and arched glass door.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodCenterY := lay.hoodBottom + hoodH*0.5
	hoodWallT := math.Max(0.022, w*0.044)
	mgfckAddBox(b.wood, mgfckVec3{0, hoodCenterY, -lay.hoodD*0.5 + hoodWallT*0.5}, lay.hoodW, hoodH, hoodWallT)
	for _, sx := range []float64{-1, 1} {
		// Side walls with recessed sound-fret panel.
		sideX := sx * (lay.hoodW*0.5 - hoodWallT*0.5)
		mgfckAddBox(b.wood, mgfckVec3{sideX, hoodCenterY, -hoodWallT * 0.25}, hoodWallT, hoodH, lay.hoodD-hoodWallT*0.5)
		mgfckAddBox(b.trim, mgfckVec3{sx * (lay.hoodW*0.5 + 0.002), hoodCenterY, -0.01}, 0.006, hoodH*0.62, lay.hoodD*0.52)

		// Freestanding fluted Corinthian hood columns at front corners.
		colX := sx * (lay.hoodW*0.5 - hoodWallT*0.45)
		colZ := lay.hoodD*0.5 - hoodWallT*0.45
		colR := math.Max(0.016, w*0.032)
		mgfckAddBox(b.wood, mgfckVec3{colX, lay.hoodBottom + 0.016, colZ}, colR*2.5, 0.032, colR*2.5)
		mgfckAddCylinder(b.metal, mgfckVec3{colX, lay.hoodBottom + 0.032, colZ}, mgfckVec3{colX, lay.hoodBottom + 0.052, colZ}, colR*1.25, colR*1.02, 12, true, true)
		mgfckAddCylinder(b.wood, mgfckVec3{colX, lay.hoodBottom + 0.052, colZ}, mgfckVec3{colX, lay.hoodTop - 0.052, colZ}, colR, colR*0.92, 12, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{colX, lay.hoodTop - 0.052, colZ}, mgfckVec3{colX, lay.hoodTop - 0.026, colZ}, colR*0.95, colR*1.30, 12, true, true)
		mgfckAddBox(b.wood, mgfckVec3{colX, lay.hoodTop - 0.013, colZ}, colR*2.5, 0.026, colR*2.5)
	}
	// Front hood door frame & glazed pane.
	hoodDoorZ := lay.hoodD*0.5 - hoodWallT*0.30
	hoodDoorW := lay.hoodW - hoodWallT*2.6
	hoodDoorH := hoodH - 0.024
	mgfckAddFrameRect(b.wood, mgfckVec3{0, hoodCenterY, hoodDoorZ}, hoodDoorW, hoodDoorH, 0.022, hoodWallT*0.65)
	mgfckAddBox(b.glass, mgfckVec3{0, hoodCenterY, hoodDoorZ - 0.002}, hoodDoorW-0.040, hoodDoorH-0.040, 0.005)

	// Dial plate, chapter ring, Roman-style markers, hands, and semicircular moonphase lunette.
	mgfckAddClockDial(b, lay, opts, rng)

	// 6. Broken-arch swan-neck pediment crown + 3 turned brass urn-and-spire finials.
	crownH := lay.crownTop - lay.crownBottom
	corniceH := crownH * 0.18
	mgfckAddBox(b.wood, mgfckVec3{0, lay.crownBottom + corniceH*0.5, 0}, lay.hoodW*1.08, corniceH, lay.hoodD*1.08)
	mgfckAddBox(b.trim, mgfckVec3{0, lay.crownBottom + corniceH*1.12, 0}, lay.hoodW*1.12, corniceH*0.36, lay.hoodD*1.12)

	pedBaseY := lay.crownBottom + corniceH*1.30
	pedArchH := crownH * 0.56
	// Recessed crown backing arch behind swan necks.
	mgfckAddBox(b.wood, mgfckVec3{0, pedBaseY + pedArchH*0.32, -lay.hoodD * 0.08}, lay.hoodW*0.86, pedArchH*0.64, lay.hoodD*0.74)

	// Two sweeping S-curved swan-neck scroll arms (left & right).
	scrollSegs := 10
	for _, sx := range []float64{-1, 1} {
		xOuter := sx * lay.hoodW * 0.52
		xInner := sx * lay.hoodW * 0.13
		for i := 0; i < scrollSegs; i++ {
			t0 := float64(i) / float64(scrollSegs)
			t1 := float64(i+1) / float64(scrollSegs)
			tm := 0.5 * (t0 + t1)
			x0 := xOuter + (xInner-xOuter)*t0
			x1 := xOuter + (xInner-xOuter)*t1
			// S-curve rising into a graceful crest near the center.
			y0 := pedBaseY + pedArchH*(0.5-0.5*math.Cos(t0*math.Pi)) + pedArchH*0.18*math.Sin(t0*math.Pi)
			y1 := pedBaseY + pedArchH*(0.5-0.5*math.Cos(t1*math.Pi)) + pedArchH*0.18*math.Sin(t1*math.Pi)
			xm := 0.5 * (x0 + x1)
			ym := 0.5 * (y0 + y1)
			segLen := math.Hypot(x1-x0, y1-y0)
			ang := math.Atan2(y1-y0, x1-x0)
			thick := (0.036 - 0.008*tm) * (w / mgfckDefaultWidth)
			mgfckAddBoxRotZ(b.wood, mgfckVec3{xm, ym, 0}, mgfckVec3{0, 0, 0}, segLen*1.12, thick, lay.hoodD*0.92, ang)
			// Top molding lip on each scroll segment.
			mgfckAddBoxRotZ(b.trim, mgfckVec3{xm, ym + thick*0.48, lay.hoodD * 0.02}, mgfckVec3{0, 0, 0}, segLen*1.10, thick*0.32, lay.hoodD*0.96, ang)
		}
		// Carved brass rosette boss at the inner scroll terminus.
		rosetteY := pedBaseY + pedArchH*0.98
		mgfckAddCylinder(b.metal, mgfckVec3{xInner, rosetteY, lay.hoodD*0.46 - 0.01}, mgfckVec3{xInner, rosetteY, lay.hoodD*0.46 + 0.016}, 0.022*(w/mgfckDefaultWidth), 0.018*(w/mgfckDefaultWidth), 12, true, true)
	}

	// Central finial pedestal + 3 turned brass urn-and-spire finials.
	centerPedH := pedArchH * 0.52
	mgfckAddBox(b.wood, mgfckVec3{0, pedBaseY + centerPedH*0.5, 0}, lay.hoodW*0.16, centerPedH, lay.hoodD*0.26)
	mgfckAddBrassFinial(b.metal, mgfckVec3{0, pedBaseY + centerPedH, 0}, lay.crownTop-(pedBaseY+centerPedH), 0.026*(w/mgfckDefaultWidth))
	sideFinialH := (lay.crownTop - pedBaseY) * 0.62
	for _, sx := range []float64{-1, 1} {
		mgfckAddBrassFinial(b.metal, mgfckVec3{sx * lay.hoodW * 0.48, pedBaseY, lay.hoodD * 0.28}, sideFinialH, 0.020*(w/mgfckDefaultWidth))
	}
}

// mgfckBuildGothic builds a dark-oak Gothic Revival cathedral tall clock with
// buttressed plinth, pointed lancet waist and hood arches, aged-brass lyre
// pendulum, wrought-iron hands, and steep gabled spire pinnacles.
func mgfckBuildGothic(b *mgfckBuckets, lay mgfckLayout, opts mgfckOptions, rng *mgfckRNG) {
	w, h := lay.w, lay.h

	// 1. Heavy stepped gothic plinth with chamfered corner buttresses.
	step1H := h * 0.036
	step2H := h * 0.022
	plinthBodyY0 := step1H + step2H
	plinthBodyH := lay.plinthTop - plinthBodyY0 - h*0.020
	mgfckAddBox(b.trim, mgfckVec3{0, step1H * 0.5, 0}, lay.plinthW*1.08, step1H, lay.plinthD*1.08)
	mgfckAddBox(b.wood, mgfckVec3{0, step1H + step2H*0.5, 0}, lay.plinthW*1.03, step2H, lay.plinthD*1.03)
	mgfckAddBox(b.wood, mgfckVec3{0, plinthBodyY0 + plinthBodyH*0.5, 0}, lay.plinthW, plinthBodyH, lay.plinthD)

	// Corner plinth buttress piers.
	butW := lay.plinthW * 0.11
	for _, sx := range []float64{-1, 1} {
		bx := sx * (lay.plinthW*0.5 + butW*0.18)
		bz := lay.plinthD*0.5 - butW*0.35
		mgfckAddBox(b.trim, mgfckVec3{bx, plinthBodyY0 + plinthBodyH*0.45, bz}, butW, plinthBodyH*0.90, butW*1.2)
		mgfckAddPyramid(b.trim, mgfckVec3{bx, plinthBodyY0 + plinthBodyH*0.90, bz}, butW, butW*1.2, butW*0.9)
	}

	// Pointed blind-arch carving on front plinth panel.
	panelW := lay.plinthW * 0.68
	panelH := plinthBodyH * 0.72
	panelY := plinthBodyY0 + plinthBodyH*0.5
	panelZ := lay.plinthD * 0.5
	mgfckAddBox(b.trim, mgfckVec3{0, panelY, panelZ + 0.005}, panelW, panelH, 0.012)
	mgfckAddPointedArch(b.wood, mgfckVec3{0, panelY + panelH*0.08, panelZ + 0.011}, panelW*0.38, panelH*0.42, 0.014, 0.018, 8)

	mgfckAddSteppedMolding(b.wood, b.trim, lay.plinthTop-h*0.020, lay.waistBottom, lay.plinthW*1.04, lay.plinthD*1.04, lay.waistW*1.06, lay.waistD*1.06, 3)

	// 2. Gothic waist trunk with stepped side buttresses and pointed lancet glass door.
	waistH := lay.waistTop - lay.waistBottom
	waistCenterY := lay.waistBottom + waistH*0.5
	wallT := math.Max(0.024, w*0.048)

	mgfckAddBox(b.wood, mgfckVec3{0, waistCenterY, -lay.waistD*0.5 + wallT*0.5}, lay.waistW, waistH, wallT)
	mgfckAddBox(b.trim, mgfckVec3{0, waistCenterY, -lay.waistD*0.5 + wallT + 0.004}, lay.waistW-wallT*2, waistH-0.02, 0.008)
	for _, sx := range []float64{-1, 1} {
		mgfckAddBox(b.wood, mgfckVec3{sx * (lay.waistW*0.5 - wallT*0.5), waistCenterY, 0}, wallT, waistH, lay.waistD)
		// Stepped gothic corner buttress pilaster.
		bx := sx * (lay.waistW*0.5 + wallT*0.28)
		bz := lay.waistD*0.5 - wallT*0.35
		mgfckAddBox(b.trim, mgfckVec3{bx, waistCenterY, bz}, wallT*0.65, waistH*0.96, wallT*0.95)
		mgfckAddBox(b.wood, mgfckVec3{bx, lay.waistBottom + waistH*0.34, bz + 0.004}, wallT*0.80, 0.022, wallT*1.10)
		mgfckAddBox(b.wood, mgfckVec3{bx, lay.waistBottom + waistH*0.68, bz + 0.004}, wallT*0.80, 0.022, wallT*1.10)
	}
	mgfckAddBox(b.trim, mgfckVec3{0, lay.waistBottom + 0.012, 0}, lay.waistW-wallT, 0.024, lay.waistD-wallT)
	mgfckAddBox(b.trim, mgfckVec3{0, lay.waistTop - 0.012, 0}, lay.waistW-wallT, 0.024, lay.waistD-wallT)

	// Front lancet-arch glazed door with gothic mullion tracery.
	doorZ := lay.waistD*0.5 - wallT*0.32
	stileW := lay.waistW * 0.14
	railH := waistH * 0.08
	doorInnerW := lay.waistW - stileW*2
	doorInnerH := waistH - railH*2
	for _, sx := range []float64{-1, 1} {
		mgfckAddBox(b.wood, mgfckVec3{sx * (lay.waistW*0.5 - stileW*0.5), waistCenterY, doorZ}, stileW, waistH, wallT*0.72)
	}
	mgfckAddBox(b.wood, mgfckVec3{0, lay.waistBottom + railH*0.5, doorZ}, doorInnerW, railH, wallT*0.72)
	mgfckAddBox(b.wood, mgfckVec3{0, lay.waistTop - railH*0.5, doorZ}, doorInnerW, railH, wallT*0.72)
	mgfckAddBox(b.glass, mgfckVec3{0, waistCenterY, doorZ - 0.002}, doorInnerW-0.010, doorInnerH-0.010, 0.005)
	// Pointed lancet arch overlay at top of waist door glass + delicate gothic tracery bar.
	archSpringY := lay.waistTop - railH - doorInnerH*0.20
	mgfckAddPointedArch(b.trim, mgfckVec3{0, archSpringY, doorZ + 0.004}, doorInnerW*0.48, doorInnerH*0.21, wallT*0.52, 0.016, 8)
	mgfckAddBox(b.trim, mgfckVec3{0, lay.waistTop - railH - doorInnerH*0.24, doorZ + 0.004}, doorInnerW*0.92, 0.010, 0.010)
	// Wrought-iron strap hinges & escutcheon.
	for _, hy := range []float64{lay.waistBottom + waistH*0.22, lay.waistBottom + waistH*0.78} {
		mgfckAddBox(b.iron, mgfckVec3{-lay.waistW*0.5 + stileW*0.35, hy, doorZ + wallT*0.40}, stileW*0.85, 0.016, 0.005)
	}
	mgfckAddBox(b.iron, mgfckVec3{lay.waistW*0.5 - stileW*0.5, waistCenterY, doorZ + wallT*0.40}, 0.016, 0.044, 0.005)

	mgfckAddBox(b.glow, mgfckVec3{0, lay.waistTop - 0.028, 0.01}, doorInnerW*0.65, 0.012, lay.waistD*0.34)

	// 3. Aged-brass weights + gothic lyre pendulum.
	mgfckAddChimeWeights(b, lay, opts.style, rng)
	mgfckAddPendulum(b, lay, opts.style, opts.swing)

	// 4. Heavy stepped transition to cathedral hood.
	mgfckAddSteppedMolding(b.wood, b.trim, lay.waistTop, lay.hoodBottom, lay.waistW*1.06, lay.waistD*1.06, lay.hoodW*1.06, lay.hoodD*1.06, 3)

	// 5. Cathedral hood with clustered corner colonnettes & lancet-arch glazed door.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodCenterY := lay.hoodBottom + hoodH*0.5
	hoodWallT := math.Max(0.024, w*0.046)
	mgfckAddBox(b.wood, mgfckVec3{0, hoodCenterY, -lay.hoodD*0.5 + hoodWallT*0.5}, lay.hoodW, hoodH, hoodWallT)
	for _, sx := range []float64{-1, 1} {
		sideX := sx * (lay.hoodW*0.5 - hoodWallT*0.5)
		mgfckAddBox(b.wood, mgfckVec3{sideX, hoodCenterY, -hoodWallT * 0.2}, hoodWallT, hoodH, lay.hoodD-hoodWallT*0.4)
		// Twin clustered gothic colonnettes at front corners.
		colR := math.Max(0.011, w*0.020)
		for _, off := range []float64{-colR * 1.15, colR * 1.15} {
			cx := sx*(lay.hoodW*0.5-hoodWallT*0.42) + off*0.6
			cz := lay.hoodD*0.5 - hoodWallT*0.38 - math.Abs(off)*0.4
			mgfckAddCylinder(b.trim, mgfckVec3{cx, lay.hoodBottom + 0.015, cz}, mgfckVec3{cx, lay.hoodTop - 0.015, cz}, colR, colR, 8, true, true)
		}
	}
	hoodDoorZ := lay.hoodD*0.5 - hoodWallT*0.28
	hoodDoorW := lay.hoodW - hoodWallT*2.4
	hoodDoorH := hoodH - 0.020
	mgfckAddFrameRect(b.wood, mgfckVec3{0, hoodCenterY, hoodDoorZ}, hoodDoorW, hoodDoorH, 0.022, hoodWallT*0.65)
	mgfckAddBox(b.glass, mgfckVec3{0, hoodCenterY, hoodDoorZ - 0.002}, hoodDoorW-0.040, hoodDoorH-0.040, 0.005)
	mgfckAddPointedArch(b.trim, mgfckVec3{0, lay.hoodTop - hoodH*0.28, hoodDoorZ + 0.006}, hoodDoorW*0.44, hoodH*0.25, hoodWallT*0.55, 0.018, 10)

	mgfckAddClockDial(b, lay, opts, rng)

	// 6. Steep gothic cathedral gable crown with crockets and 3 needle spire pinnacles.
	crownH := lay.crownTop - lay.crownBottom
	corniceH := crownH * 0.14
	mgfckAddBox(b.trim, mgfckVec3{0, lay.crownBottom + corniceH*0.5, 0}, lay.hoodW*1.08, corniceH, lay.hoodD*1.08)

	gableY0 := lay.crownBottom + corniceH
	gableH := crownH * 0.56
	// Triangular gabled pediment prism built from stacked bevel tiers + raking cornice rafters.
	tiers := 7
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		tm := 0.5 * (t0 + t1)
		tw := lay.hoodW * (1.0 - tm*0.86)
		th := gableH / float64(tiers)
		ty := gableY0 + tm*gableH
		mgfckAddBox(b.wood, mgfckVec3{0, ty, -lay.hoodD * 0.04}, tw, th*1.04, lay.hoodD*0.86)
	}
	// Raking cornice beams + carved crocket bosses along both gable slopes.
	slopeLen := math.Hypot(lay.hoodW*0.52, gableH)
	slopeAng := math.Atan2(gableH, lay.hoodW*0.52)
	for _, sx := range []float64{-1, 1} {
		mx := sx * lay.hoodW * 0.26
		my := gableY0 + gableH*0.5
		ang := -sx * slopeAng
		mgfckAddBoxRotZ(b.trim, mgfckVec3{mx, my, 0}, mgfckVec3{0, 0, 0}, slopeLen*1.04, 0.026, lay.hoodD*1.02, ang)
		// 3 gothic crockets perched along each slope.
		for c := 1; c <= 3; c++ {
			ft := float64(c) / 4.0
			cx := sx * lay.hoodW * 0.50 * (1.0 - ft)
			cy := gableY0 + gableH*ft + 0.018
			mgfckAddPyramid(b.metal, mgfckVec3{cx, cy, lay.hoodD * 0.36}, 0.022, 0.022, 0.028)
		}
	}
	// Central gothic rose medallion in the gable tympanum.
	mgfckAddCylinder(b.metal, mgfckVec3{0, gableY0 + gableH*0.34, lay.hoodD * 0.40}, mgfckVec3{0, gableY0 + gableH*0.34, lay.hoodD * 0.43}, lay.hoodW*0.09, lay.hoodW*0.08, 12, true, true)

	// 3 tall gothic spire pinnacles (center tallest, flanking pair at corners).
	centerSpireBaseY := gableY0 + gableH*0.95
	mgfckAddGothicSpire(b.trim, b.metal, mgfckVec3{0, centerSpireBaseY, 0}, lay.crownTop-centerSpireBaseY, 0.042*(w/mgfckDefaultWidth))
	sideSpireH := (lay.crownTop - gableY0) * 0.72
	for _, sx := range []float64{-1, 1} {
		mgfckAddGothicSpire(b.trim, b.metal, mgfckVec3{sx * lay.hoodW * 0.48, gableY0, lay.hoodD * 0.32}, sideSpireH, 0.032*(w/mgfckDefaultWidth))
	}
}

// mgfckBuildModern builds a sleek Art-Deco / contemporary minimalist tall
// pendulum floor clock with brushed-chrome trim, open 3-sided glass showcase
// trunk, cylindrical steel weights, and stepped ziggurat crown.
func mgfckBuildModern(b *mgfckBuckets, lay mgfckLayout, opts mgfckOptions, rng *mgfckRNG) {
	w, h := lay.w, lay.h

	// 1. Minimalist shadow-gap plinth on brushed-chrome riser pads.
	padH := h * 0.018
	padW := lay.plinthW * 0.14
	padD := lay.plinthD * 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgfckAddBox(b.metal, mgfckVec3{sx * (lay.plinthW*0.5 - padW*0.65), padH * 0.5, sz * (lay.plinthD*0.5 - padD*0.65)}, padW, padH, padD)
		}
	}
	plinthH := lay.plinthTop - padH
	mgfckAddBox(b.wood, mgfckVec3{0, padH + plinthH*0.5, 0}, lay.plinthW, plinthH, lay.plinthD)
	// Crisp brushed-chrome horizontal reveal bands on plinth.
	mgfckAddBox(b.metal, mgfckVec3{0, padH + plinthH*0.18, 0}, lay.plinthW*1.01, 0.010, lay.plinthD*1.01)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.plinthTop - 0.007, 0}, lay.plinthW*1.02, 0.016, lay.plinthD*1.02)

	// Clean single-step plinth deck to showcase trunk.
	mgfckAddBox(b.trim, mgfckVec3{0, (lay.plinthTop + lay.waistBottom) * 0.5, 0}, lay.waistW*1.04, lay.waistBottom-lay.plinthTop, lay.waistD*1.04)

	// 2. Open 3-sided glass showcase waist trunk with slim corner stiles & chrome channels.
	waistH := lay.waistTop - lay.waistBottom
	waistCenterY := lay.waistBottom + waistH*0.5
	postW := math.Max(0.024, w*0.046)

	// Solid dark back panel with recessed vertical chrome inlay strips.
	mgfckAddBox(b.wood, mgfckVec3{0, waistCenterY, -lay.waistD*0.5 + postW*0.45}, lay.waistW, waistH, postW*0.9)
	for _, sx := range []float64{-0.26, 0.26} {
		mgfckAddBox(b.metal, mgfckVec3{sx * lay.waistW, waistCenterY, -lay.waistD*0.5 + postW*0.95}, 0.008, waistH*0.94, 0.004)
	}
	// Four slim corner stiles with brushed-chrome exterior accents.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (lay.waistW*0.5 - postW*0.5)
			pz := sz * (lay.waistD*0.5 - postW*0.5)
			mgfckAddBox(b.wood, mgfckVec3{px, waistCenterY, pz}, postW, waistH, postW)
			mgfckAddBox(b.metal, mgfckVec3{px + sx*postW*0.42, waistCenterY, pz + sz*postW*0.42}, postW*0.24, waistH, postW*0.24)
		}
	}
	// Front & side full-height showcase glass panes.
	mgfckAddBox(b.glass, mgfckVec3{0, waistCenterY, lay.waistD*0.5 - postW*0.35}, lay.waistW-postW*1.8, waistH-0.02, 0.005)
	for _, sx := range []float64{-1, 1} {
		mgfckAddBox(b.glass, mgfckVec3{sx * (lay.waistW*0.5 - postW*0.35), waistCenterY, 0}, 0.005, waistH-0.02, lay.waistD-postW*1.8)
	}
	// Top & bottom brushed-chrome interior showcase plates + linear LED strip.
	mgfckAddBox(b.metal, mgfckVec3{0, lay.waistBottom + 0.008, 0}, lay.waistW-postW, 0.016, lay.waistD-postW)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.waistTop - 0.008, 0}, lay.waistW-postW, 0.016, lay.waistD-postW)
	mgfckAddBox(b.glow, mgfckVec3{0, lay.waistTop - 0.020, 0.01}, lay.waistW*0.66, 0.009, 0.018)

	// 3. Sleek cylindrical steel weights + minimalist flat-bar pendulum.
	mgfckAddChimeWeights(b, lay, opts.style, rng)
	mgfckAddPendulum(b, lay, opts.style, opts.swing)

	// 4. Clean geometric transition collar to hood.
	mgfckAddBox(b.trim, mgfckVec3{0, (lay.waistTop + lay.hoodBottom) * 0.5, 0}, lay.hoodW*0.96, lay.hoodBottom-lay.waistTop, lay.hoodD*0.96)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.hoodBottom - 0.005, 0}, lay.hoodW*1.01, 0.012, lay.hoodD*1.01)

	// 5. Minimalist Art-Deco rectangular hood with glass sides and brushed-chrome bezel.
	hoodH := lay.hoodTop - lay.hoodBottom
	hoodCenterY := lay.hoodBottom + hoodH*0.5
	hoodWallT := math.Max(0.022, w*0.042)
	mgfckAddBox(b.wood, mgfckVec3{0, hoodCenterY, -lay.hoodD*0.5 + hoodWallT*0.5}, lay.hoodW, hoodH, hoodWallT)
	for _, sx := range []float64{-1, 1} {
		// Side frames with vertical glass slits.
		sxPos := sx * (lay.hoodW*0.5 - hoodWallT*0.5)
		mgfckAddBox(b.wood, mgfckVec3{sxPos, hoodCenterY, -lay.hoodD*0.5 + hoodWallT*1.6}, hoodWallT, hoodH, hoodWallT*1.2)
		mgfckAddBox(b.wood, mgfckVec3{sxPos, hoodCenterY, lay.hoodD*0.5 - hoodWallT*0.8}, hoodWallT, hoodH, hoodWallT*1.4)
		mgfckAddBox(b.glass, mgfckVec3{sxPos, hoodCenterY, 0}, 0.005, hoodH-0.02, lay.hoodD*0.56)
		// Brushed-chrome vertical Art-Deco corner trim.
		mgfckAddBox(b.metal, mgfckVec3{sx * (lay.hoodW*0.5 + 0.002), hoodCenterY, lay.hoodD*0.5 - 0.012}, 0.012, hoodH, 0.016)
	}
	hoodDoorZ := lay.hoodD*0.5 - hoodWallT*0.25
	hoodDoorW := lay.hoodW - hoodWallT*1.8
	hoodDoorH := hoodH - 0.016
	mgfckAddFrameRect(b.metal, mgfckVec3{0, hoodCenterY, hoodDoorZ}, hoodDoorW, hoodDoorH, 0.014, 0.014)
	mgfckAddBox(b.glass, mgfckVec3{0, hoodCenterY, hoodDoorZ - 0.002}, hoodDoorW-0.024, hoodDoorH-0.024, 0.005)

	mgfckAddClockDial(b, lay, opts, rng)

	// 6. Stepped Art-Deco ziggurat crown with brushed-chrome horizontal accents.
	crownH := lay.crownTop - lay.crownBottom
	tier1H := crownH * 0.42
	tier2H := crownH * 0.34
	tier3H := crownH * 0.24
	y1 := lay.crownBottom + tier1H*0.5
	y2 := lay.crownBottom + tier1H + tier2H*0.5
	y3 := lay.crownBottom + tier1H + tier2H + tier3H*0.5
	mgfckAddBox(b.wood, mgfckVec3{0, y1, 0}, lay.hoodW*1.04, tier1H, lay.hoodD*1.04)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.crownBottom + tier1H - 0.004, 0}, lay.hoodW*1.05, 0.010, lay.hoodD*1.05)
	mgfckAddBox(b.wood, mgfckVec3{0, y2, 0}, lay.hoodW*0.78, tier2H, lay.hoodD*0.82)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.crownBottom + tier1H + tier2H - 0.004, 0}, lay.hoodW*0.79, 0.010, lay.hoodD*0.83)
	mgfckAddBox(b.trim, mgfckVec3{0, y3 - 0.0005, 0}, lay.hoodW*0.48, tier3H-0.001, lay.hoodD*0.54)
	mgfckAddBox(b.metal, mgfckVec3{0, lay.crownTop - 0.005, 0}, lay.hoodW*0.50, 0.010, lay.hoodD*0.56)
}

// --- Shared clockwork assemblies ---

// mgfckAddChimeWeights adds three tubular chime weights suspended on vertical chains/cables.
func mgfckAddChimeWeights(b *mgfckBuckets, lay mgfckLayout, style string, rng *mgfckRNG) {
	waistH := lay.waistTop - lay.waistBottom
	weightLen := math.Min(waistH*0.24, lay.h*0.115)
	weightR := math.Min(lay.waistW*0.072, lay.waistD*0.11)
	spread := lay.waistW * 0.22
	weightZ := lay.waistD * 0.14
	chainR := math.Max(0.0022, weightR*0.11)

	baseFracs := [3]float64{0.62, 0.48, 0.72}
	for i := 0; i < 3; i++ {
		jitter := (rng.float64()*2.0 - 1.0) * 0.07
		topFrac := math.Max(0.32, math.Min(0.84, baseFracs[i]+jitter))
		wTop := lay.waistBottom + waistH*topFrac
		wBot := wTop - weightLen
		wx := float64(i-1) * spread

		// Suspension chain or cable from top of waist trunk to weight hook.
		chainSub := b.iron
		if style == mgfckStyleModern {
			chainSub = b.metal
		}
		mgfckAddCylinder(chainSub, mgfckVec3{wx, wTop + 0.010, weightZ}, mgfckVec3{wx, lay.waistTop - 0.015, weightZ}, chainR, chainR, 6, true, true)
		// Top suspension hook collar & bottom end cap.
		mgfckAddCylinder(b.metal, mgfckVec3{wx, wTop, weightZ}, mgfckVec3{wx, wTop + 0.012, weightZ}, weightR*0.55, weightR*0.25, 10, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{wx, wBot, weightZ}, mgfckVec3{wx, wTop, weightZ}, weightR, weightR, 14, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{wx, wBot - 0.008, weightZ}, mgfckVec3{wx, wBot, weightZ}, weightR*0.45, weightR*0.95, 10, true, true)

		// Gothic weights get decorative horizontal ribs; colonial gets subtle center collar.
		if style == mgfckStyleGothic {
			for _, f := range []float64{0.25, 0.50, 0.75} {
				ry := wBot + weightLen*f
				mgfckAddCylinder(b.trim, mgfckVec3{wx, ry - 0.005, weightZ}, mgfckVec3{wx, ry + 0.005, weightZ}, weightR*1.08, weightR*1.08, 12, true, true)
			}
		} else if style == mgfckStyleColonial {
			ry := wBot + weightLen*0.5
			mgfckAddCylinder(b.metal, mgfckVec3{wx, ry - 0.004, weightZ}, mgfckVec3{wx, ry + 0.004, weightZ}, weightR*1.06, weightR*1.06, 12, true, true)
		}
	}
}

// mgfckAddPendulum adds the swinging pendulum rod(s) and bob pivoted near the top of the waist.
func mgfckAddPendulum(b *mgfckBuckets, lay mgfckLayout, style string, swing float64) {
	waistH := lay.waistTop - lay.waistBottom
	pivot := mgfckVec3{0, lay.waistTop - 0.020, -lay.waistD * 0.08}
	rodLen := waistH * 0.76
	maxSwingRad := 11.0 * math.Pi / 180.0
	angle := swing * maxSwingRad // positive swing deflects bob toward +X
	sa, ca := math.Sin(angle), math.Cos(angle)

	bobPos := mgfckVec3{
		x: pivot.x + rodLen*sa,
		y: pivot.y - rodLen*ca,
		z: pivot.z,
	}
	bobR := math.Min(lay.waistW*0.21, waistH*0.105)
	bobThick := math.Max(0.014, bobR*0.28)

	// Suspension leader bracket at pivot.
	mgfckAddBox(b.metal, pivot, 0.022, 0.016, 0.016)

	switch style {
	case mgfckStyleGothic:
		// Lyre pendulum: 5 parallel brass harp rods + upper/lower crossbars.
		lyreSpan := bobR * 0.72
		for i := -2; i <= 2; i++ {
			off := float64(i) * (lyreSpan * 0.25)
			startFrac := 0.14 + math.Abs(float64(i))*0.06
			if i == 0 {
				startFrac = 0.0
			}
			p0 := mgfckVec3{
				x: pivot.x + rodLen*startFrac*sa + off*ca,
				y: pivot.y - rodLen*startFrac*ca + off*sa,
				z: pivot.z,
			}
			p1 := mgfckVec3{
				x: pivot.x + rodLen*0.92*sa + off*ca,
				y: pivot.y - rodLen*0.92*ca + off*sa,
				z: pivot.z,
			}
			mgfckAddCylinder(b.metal, p0, p1, 0.0032, 0.0032, 6, true, true)
		}
		// Lyre crossbars.
		for _, f := range []float64{0.26, 0.56, 0.84} {
			cx := pivot.x + rodLen*f*sa
			cy := pivot.y - rodLen*f*ca
			mgfckAddBoxRotZ(b.metal, mgfckVec3{cx, cy, pivot.z}, mgfckVec3{0, 0, 0}, lyreSpan*1.12, 0.010, 0.009, angle)
		}
		// Embossed antique brass sun-disc bob + regulation finial.
		mgfckAddCylinder(b.metal, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.5}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.5}, bobR, bobR, 20, true, true)
		mgfckAddCylinder(b.trim, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.48}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.64}, bobR*0.62, bobR*0.56, 16, true, true)
	case mgfckStyleModern:
		// Sleek brushed-chrome flat bar + geometric ring-and-disc bob.
		midX := pivot.x + rodLen*0.5*sa
		midY := pivot.y - rodLen*0.5*ca
		mgfckAddBoxRotZ(b.metal, mgfckVec3{midX, midY, pivot.z}, mgfckVec3{0, 0, 0}, 0.012, rodLen, 0.005, angle)
		mgfckAddCylinder(b.metal, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.45}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.45}, bobR, bobR, 24, true, true)
		mgfckAddCylinder(b.trim, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.52}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.52}, bobR*0.48, bobR*0.48, 18, true, true)
	default:
		// Colonial: single slender brass rod + lenticular beveled brass bob + regulation nut.
		mgfckAddCylinder(b.metal, pivot, bobPos, 0.0045, 0.0045, 8, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.48}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.48}, bobR, bobR, 24, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.48}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z + bobThick*0.72}, bobR*0.86, bobR*0.52, 20, true, true)
		mgfckAddCylinder(b.metal, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.72}, mgfckVec3{bobPos.x, bobPos.y, bobPos.z - bobThick*0.48}, bobR*0.52, bobR*0.86, 20, true, true)
	}

	// Bottom rating/regulation nut beneath the bob.
	nutStart := mgfckVec3{
		x: pivot.x + (rodLen+bobR*0.92)*sa,
		y: pivot.y - (rodLen+bobR*0.92)*ca,
		z: pivot.z,
	}
	nutEnd := mgfckVec3{
		x: pivot.x + (rodLen+bobR*1.22)*sa,
		y: pivot.y - (rodLen+bobR*1.22)*ca,
		z: pivot.z,
	}
	mgfckAddCylinder(b.metal, nutStart, nutEnd, 0.007, 0.004, 8, true, true)
}

// mgfckAddClockDial builds the dial plate, metallic bezel, hour markers,
// winding arbors, ornate hour & minute hands, and moonphase lunette.
func mgfckAddClockDial(b *mgfckBuckets, lay mgfckLayout, opts mgfckOptions, rng *mgfckRNG) {
	cx := 0.0
	cy := lay.dialCenterY
	cz := lay.dialZ
	r := lay.dialR

	// Backplate behind dial (subtle halo glow if lit).
	plateW := r * 2.24
	plateH := r * 2.24
	mgfckAddBox(b.trim, mgfckVec3{cx, cy + r*0.14, cz - 0.012}, plateW, plateH*1.12, 0.012)
	mgfckAddBox(b.glow, mgfckVec3{cx, cy + r*0.04, cz - 0.005}, plateW*0.92, plateH*0.92, 0.004)

	// Main circular dial disc facing +Z.
	mgfckAddCylinder(b.dial, mgfckVec3{cx, cy, cz - 0.003}, mgfckVec3{cx, cy, cz + 0.004}, r, r, 32, true, true)

	// Outer metallic bezel ring around dial perimeter.
	bezelThick := math.Max(0.008, r*0.085)
	mgfckAddRingZ(b.metal, mgfckVec3{cx, cy, cz + 0.005}, r*0.96, r*0.96+bezelThick, 0.010, 32)
	// Inner chapter ring accent.
	mgfckAddRingZ(b.metal, mgfckVec3{cx, cy, cz + 0.0045}, r*0.64, r*0.67, 0.003, 28)

	// Decorative corner spandrels on colonial and gothic dial plates.
	if opts.style != mgfckStyleModern {
		spOff := r * 0.86
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				mgfckAddCylinder(b.metal, mgfckVec3{cx + sx*spOff, cy + sy*spOff, cz - 0.004}, mgfckVec3{cx + sx*spOff, cy + sy*spOff, cz + 0.004}, r*0.13, r*0.10, 8, true, true)
			}
		}
	}

	// 12 radial hour markers around the chapter ring.
	markerZ := cz + 0.0065
	for i := 0; i < 12; i++ {
		theta := float64(i) * (2.0 * math.Pi / 12.0) // 0 at 12 o'clock, clockwise
		dirX := math.Sin(theta)
		dirY := math.Cos(theta)
		isQuarter := i%3 == 0
		mLen := r * 0.16
		mWid := r * 0.032
		if isQuarter {
			mLen = r * 0.21
			mWid = r * 0.046
		}
		if opts.style == mgfckStyleModern {
			mWid *= 0.65
		}
		radMid := r * 0.80
		mx := cx + dirX*radMid
		my := cy + dirY*radMid
		rotZ := -theta
		mgfckAddBoxRotZ(b.iron, mgfckVec3{mx, my, markerZ}, mgfckVec3{0, 0, 0}, mWid, mLen, 0.003, rotZ)
	}

	// Twin brass winding arbors (keyholes) on traditional clocks.
	if opts.style != mgfckStyleModern {
		for _, sx := range []float64{-1, 1} {
			ax := cx + sx*r*0.30
			ay := cy - r*0.16
			mgfckAddCylinder(b.metal, mgfckVec3{ax, ay, cz + 0.003}, mgfckVec3{ax, ay, cz + 0.007}, r*0.055, r*0.055, 10, true, true)
			mgfckAddCylinder(b.iron, mgfckVec3{ax, ay, cz + 0.006}, mgfckVec3{ax, ay, cz + 0.008}, r*0.025, r*0.025, 8, true, true)
		}
	}

	// Moonphase lunette above the dial.
	moonPhase := rng.float64() // deterministic lunar position in [0, 1)
	switch opts.style {
	case mgfckStyleModern:
		// Minimalist circular lunar phase window inside upper dial at 12 o'clock.
		winY := cy + r*0.36
		winR := r * 0.18
		mgfckAddCylinder(b.moonSky, mgfckVec3{cx, winY, cz + 0.003}, mgfckVec3{cx, winY, cz + 0.006}, winR, winR, 18, true, true)
		mgfckAddRingZ(b.metal, mgfckVec3{cx, winY, cz + 0.007}, winR*0.92, winR*1.08, 0.004, 18)
		moonAng := (moonPhase - 0.5) * 1.4
		mgfckAddCylinder(b.metal, mgfckVec3{cx + math.Sin(moonAng)*winR*0.34, winY + math.Cos(moonAng)*winR*0.16, cz + 0.0055}, mgfckVec3{cx + math.Sin(moonAng)*winR*0.34, winY + math.Cos(moonAng)*winR*0.16, cz + 0.0085}, winR*0.34, winR*0.32, 14, true, true)
	default:
		// Semicircular (colonial) or pointed (gothic) moonphase lunette perched atop the dial.
		lunY := cy + r*0.98
		lunR := r * 0.54
		mgfckAddSemiDiscZ(b.moonSky, mgfckVec3{cx, lunY, cz + 0.004}, lunR, 0.006, 18)
		if opts.style == mgfckStyleGothic {
			mgfckAddPointedArch(b.metal, mgfckVec3{cx, lunY, cz + 0.006}, lunR, lunR*1.12, 0.010, bezelThick*0.85, 8)
		} else {
			mgfckAddArch(b.metal, mgfckVec3{cx, lunY, cz + 0.006}, lunR, 0.010, bezelThick*0.85, 16)
		}
		// Rising/setting gilded moon orb & flanking stars.
		moonAng := (moonPhase - 0.5) * 1.5
		mx := cx + math.Sin(moonAng)*lunR*0.48
		my := lunY + math.Cos(moonAng)*lunR*0.48
		mgfckAddCylinder(b.metal, mgfckVec3{mx, my, cz + 0.006}, mgfckVec3{mx, my, cz + 0.011}, lunR*0.24, lunR*0.21, 14, true, true)
		for _, sx := range []float64{-0.62, 0.62} {
			mgfckAddCylinder(b.metal, mgfckVec3{cx + sx*lunR, lunY + lunR*0.30, cz + 0.006}, mgfckVec3{cx + sx*lunR, lunY + lunR*0.30, cz + 0.010}, lunR*0.06, lunR*0.04, 6, true, true)
		}
	}

	// Clock hands: hour hand behind minute hand, both rotating clockwise around +Z.
	hourTotal := math.Mod(opts.hour+opts.minute/60.0, 12.0)
	hourRotZ := -(hourTotal / 12.0) * 2.0 * math.Pi
	minRotZ := -(math.Mod(opts.minute, 60.0) / 60.0) * 2.0 * math.Pi

	hourZ := cz + 0.011
	minZ := cz + 0.016

	// Hour hand.
	hourLen := r * 0.56
	hourW := r * 0.052
	if opts.style == mgfckStyleModern {
		hourW = r * 0.036
	}
	mgfckAddBoxRotZ(b.iron, mgfckVec3{cx, cy, hourZ}, mgfckVec3{0, hourLen * 0.38, 0}, hourW, hourLen, 0.0035, hourRotZ)
	if opts.style != mgfckStyleModern {
		// Ornate spade tip on hour hand.
		mgfckAddBoxRotZ(b.iron, mgfckVec3{cx, cy, hourZ}, mgfckVec3{0, hourLen * 0.72, 0}, hourW*1.9, hourW*1.9, 0.0038, hourRotZ+math.Pi*0.25)
	}

	// Minute hand.
	minLen := r * 0.80
	minW := r * 0.036
	if opts.style == mgfckStyleModern {
		minW = r * 0.024
	}
	mgfckAddBoxRotZ(b.iron, mgfckVec3{cx, cy, minZ}, mgfckVec3{0, minLen * 0.40, 0}, minW, minLen, 0.0035, minRotZ)
	if opts.style != mgfckStyleModern {
		mgfckAddBoxRotZ(b.iron, mgfckVec3{cx, cy, minZ}, mgfckVec3{0, minLen * 0.80, 0}, minW*1.8, minW*1.8, 0.0038, minRotZ+math.Pi*0.25)
	}

	// Center hand arbor boss cap.
	mgfckAddCylinder(b.metal, mgfckVec3{cx, cy, cz + 0.004}, mgfckVec3{cx, cy, minZ + 0.006}, r*0.068, r*0.052, 12, true, true)
}

// --- Architectural sub-assembly helpers ---

func mgfckAddSteppedMolding(wood, trim *mgfckSubmesh, y0, y1, w0, d0, w1, d1 float64, steps int) {
	if steps < 1 {
		steps = 1
	}
	stepH := (y1 - y0) / float64(steps)
	for i := 0; i < steps; i++ {
		t := (float64(i) + 0.5) / float64(steps)
		w := w0 + (w1-w0)*t
		d := d0 + (d1-d0)*t
		y := y0 + (float64(i)+0.5)*stepH
		target := wood
		if i%2 == 1 {
			target = trim
		}
		mgfckAddBox(target, mgfckVec3{0, y, 0}, w, stepH*1.02, d)
	}
}

func mgfckAddFrameRect(s *mgfckSubmesh, c mgfckVec3, w, h, barW, depth float64) {
	innerW := math.Max(0.01, w-barW*2)
	mgfckAddBox(s, mgfckVec3{c.x - w*0.5 + barW*0.5, c.y, c.z}, barW, h, depth)
	mgfckAddBox(s, mgfckVec3{c.x + w*0.5 - barW*0.5, c.y, c.z}, barW, h, depth)
	mgfckAddBox(s, mgfckVec3{c.x, c.y + h*0.5 - barW*0.5, c.z}, innerW, barW, depth)
	mgfckAddBox(s, mgfckVec3{c.x, c.y - h*0.5 + barW*0.5, c.z}, innerW, barW, depth)
}

func mgfckAddBrassFinial(s *mgfckSubmesh, base mgfckVec3, totalH, maxR float64) {
	if totalH <= 0.005 || maxR <= 0.002 {
		return
	}
	// Turned urn-and-spire profile: base plinth -> neck -> urn belly -> spire needle -> tip ball.
	profile := [][2]float64{
		{0.00, maxR * 0.95},
		{0.10, maxR * 0.85},
		{0.18, maxR * 0.42},
		{0.34, maxR * 0.98},
		{0.50, maxR * 0.88},
		{0.62, maxR * 0.36},
		{0.84, maxR * 0.14},
		{0.93, maxR * 0.24},
		{1.00, maxR * 0.04},
	}
	for i := 0; i < len(profile)-1; i++ {
		y0 := base.y + totalH*profile[i][0]
		y1 := base.y + totalH*profile[i+1][0]
		mgfckAddCylinder(s, mgfckVec3{base.x, y0, base.z}, mgfckVec3{base.x, y1, base.z}, profile[i][1], profile[i+1][1], 12, i == 0, i == len(profile)-2)
	}
}

func mgfckAddGothicSpire(wood, metal *mgfckSubmesh, base mgfckVec3, totalH, baseW float64) {
	if totalH <= 0.01 || baseW <= 0.004 {
		return
	}
	pedH := totalH * 0.28
	spireH := totalH * 0.62
	capH := totalH * 0.10
	mgfckAddBox(wood, mgfckVec3{base.x, base.y + pedH*0.5, base.z}, baseW, pedH, baseW)
	mgfckAddPyramid(wood, mgfckVec3{base.x, base.y + pedH, base.z}, baseW*0.92, baseW*0.92, spireH)
	mgfckAddCylinder(metal, mgfckVec3{base.x, base.y + pedH + spireH - 0.005, base.z}, mgfckVec3{base.x, base.y + pedH + spireH + capH, base.z}, baseW*0.18, baseW*0.04, 8, true, true)
}

func mgfckAddPointedArch(s *mgfckSubmesh, springCenter mgfckVec3, halfW, archH, depth, thickness float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			// Parabolic gothic lancet curve from (sx*halfW, 0) to (0, archH).
			x0 := sx * halfW * math.Cos(t0*math.Pi*0.5)
			y0 := archH * math.Sin(t0*math.Pi*0.5)
			x1 := sx * halfW * math.Cos(t1*math.Pi*0.5)
			y1 := archH * math.Sin(t1*math.Pi*0.5)
			mx := springCenter.x + 0.5*(x0+x1)
			my := springCenter.y + 0.5*(y0+y1)
			segLen := math.Hypot(x1-x0, y1-y0)
			ang := math.Atan2(y1-y0, x1-x0)
			mgfckAddBoxRotZ(s, mgfckVec3{mx, my, springCenter.z}, mgfckVec3{0, 0, 0}, segLen*1.12, thickness, depth, ang)
		}
	}
}

// --- Geometry primitives & submesh builder ---

type mgfckVec3 struct {
	x, y, z float64
}

type mgfckSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgfckSubmesh) addVertex(p, n mgfckVec3, u, v float64) uint32 {
	nx, ny, nz := mgfckNormalize3(n.x, n.y, n.z)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgfckSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mgfckSubmesh) addQuad(p0, p1, p2, p3, n mgfckVec3, uScale, vScale float64) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mgfckAddBox(s *mgfckSubmesh, c mgfckVec3, sx, sy, sz float64) {
	mgfckAddTransformedBox(s, sx, sy, sz, func(v mgfckVec3) mgfckVec3 {
		return mgfckVec3{c.x + v.x, c.y + v.y, c.z + v.z}
	}, func(n mgfckVec3) mgfckVec3 {
		return n
	})
}

func mgfckAddBoxRotZ(s *mgfckSubmesh, pivot, offset mgfckVec3, sx, sy, sz, angle float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	mgfckAddTransformedBox(s, sx, sy, sz, func(v mgfckVec3) mgfckVec3 {
		lx := offset.x + v.x
		ly := offset.y + v.y
		lz := offset.z + v.z
		return mgfckVec3{
			x: pivot.x + lx*ca - ly*sa,
			y: pivot.y + lx*sa + ly*ca,
			z: pivot.z + lz,
		}
	}, func(n mgfckVec3) mgfckVec3 {
		return mgfckVec3{x: n.x*ca - n.y*sa, y: n.x*sa + n.y*ca, z: n.z}
	})
}

func mgfckAddTransformedBox(s *mgfckSubmesh, sx, sy, sz float64, xformPos, xformNorm func(mgfckVec3) mgfckVec3) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		p [4]mgfckVec3
		n mgfckVec3
		u float64
		v float64
	}{
		// +Z
		{
			p: [4]mgfckVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n: mgfckVec3{0, 0, 1}, u: sx, v: sy,
		},
		// -Z
		{
			p: [4]mgfckVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n: mgfckVec3{0, 0, -1}, u: sx, v: sy,
		},
		// +X
		{
			p: [4]mgfckVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n: mgfckVec3{1, 0, 0}, u: sz, v: sy,
		},
		// -X
		{
			p: [4]mgfckVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n: mgfckVec3{-1, 0, 0}, u: sz, v: sy,
		},
		// +Y
		{
			p: [4]mgfckVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n: mgfckVec3{0, 1, 0}, u: sx, v: sz,
		},
		// -Y
		{
			p: [4]mgfckVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n: mgfckVec3{0, -1, 0}, u: sx, v: sz,
		},
	}
	for _, f := range faces {
		s.addQuad(
			xformPos(f.p[0]),
			xformPos(f.p[1]),
			xformPos(f.p[2]),
			xformPos(f.p[3]),
			xformNorm(f.n),
			f.u, f.v,
		)
	}
}

func mgfckAddCylinder(s *mgfckSubmesh, p0, p1 mgfckVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-9 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	ref := mgfckVec3{0, 1, 0}
	if math.Abs(ay) > 0.9 {
		ref = mgfckVec3{1, 0, 0}
	}
	ux, uy, uz := mgfckNormalize3(
		ref.y*az-ref.z*ay,
		ref.z*ax-ref.x*az,
		ref.x*ay-ref.y*ax,
	)
	vx, vy, vz := mgfckNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := mgfckVec3{c0*ux + s0*vx, c0*uy + s0*vy, c0*uz + s0*vz}
		d1 := mgfckVec3{c1*ux + s1*vx, c1*uy + s1*vy, c1*uz + s1*vz}

		b0 := mgfckVec3{p0.x + d0.x*r0, p0.y + d0.y*r0, p0.z + d0.z*r0}
		b1 := mgfckVec3{p0.x + d1.x*r0, p0.y + d1.y*r0, p0.z + d1.z*r0}
		top0 := mgfckVec3{p1.x + d0.x*r1, p1.y + d0.y*r1, p1.z + d0.z*r1}
		top1 := mgfckVec3{p1.x + d1.x*r1, p1.y + d1.y*r1, p1.z + d1.z*r1}

		n0 := mgfckVec3{d0.x + ax*slope, d0.y + ay*slope, d0.z + az*slope}
		n1 := mgfckVec3{d1.x + ax*slope, d1.y + ay*slope, d1.z + az*slope}

		i0 := s.addVertex(b0, n0, t0, 0)
		i1 := s.addVertex(b1, n1, t1, 0)
		i2 := s.addVertex(top1, n1, t1, length)
		i3 := s.addVertex(top0, n0, t0, length)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)

		if cap0 && r0 > 1e-6 {
			cn := mgfckVec3{-ax, -ay, -az}
			ic := s.addVertex(p0, cn, 0.5, 0.5)
			ia := s.addVertex(b1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			ib := s.addVertex(b0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			s.addTri(ic, ia, ib)
		}
		if cap1 && r1 > 1e-6 {
			cn := mgfckVec3{ax, ay, az}
			ic := s.addVertex(p1, cn, 0.5, 0.5)
			ia := s.addVertex(top0, cn, 0.5+0.5*c0, 0.5+0.5*s0)
			ib := s.addVertex(top1, cn, 0.5+0.5*c1, 0.5+0.5*s1)
			s.addTri(ic, ia, ib)
		}
	}
}

func mgfckAddRingZ(s *mgfckSubmesh, center mgfckVec3, rIn, rOut, depth float64, segs int) {
	if segs < 8 || rOut <= rIn {
		return
	}
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := mgfckVec3{center.x + c0*rIn, center.y + s0*rIn, center.z + hz}
		in1F := mgfckVec3{center.x + c1*rIn, center.y + s1*rIn, center.z + hz}
		out0F := mgfckVec3{center.x + c0*rOut, center.y + s0*rOut, center.z + hz}
		out1F := mgfckVec3{center.x + c1*rOut, center.y + s1*rOut, center.z + hz}

		in0B := mgfckVec3{center.x + c0*rIn, center.y + s0*rIn, center.z - hz}
		in1B := mgfckVec3{center.x + c1*rIn, center.y + s1*rIn, center.z - hz}
		out0B := mgfckVec3{center.x + c0*rOut, center.y + s0*rOut, center.z - hz}
		out1B := mgfckVec3{center.x + c1*rOut, center.y + s1*rOut, center.z - hz}

		// Front (+Z) and back (-Z) faces.
		s.addQuad(in0F, out0F, out1F, in1F, mgfckVec3{0, 0, 1}, rOut-rIn, 0.1)
		s.addQuad(out0B, in0B, in1B, out1B, mgfckVec3{0, 0, -1}, rOut-rIn, 0.1)

		// Outer and inner rims.
		am := 0.5 * (a0 + a1)
		nOut := mgfckVec3{math.Cos(am), math.Sin(am), 0}
		nIn := mgfckVec3{-math.Cos(am), -math.Sin(am), 0}
		s.addQuad(out0B, out1B, out1F, out0F, nOut, 0.1, depth)
		s.addQuad(in0F, in1F, in1B, in0B, nIn, 0.1, depth)
	}
}

func mgfckAddSemiDiscZ(s *mgfckSubmesh, center mgfckVec3, radius, depth float64, segs int) {
	if segs < 6 || radius <= 1e-6 {
		return
	}
	hz := depth * 0.5
	cF := mgfckVec3{center.x, center.y, center.z + hz}
	cB := mgfckVec3{center.x, center.y, center.z - hz}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0F := mgfckVec3{center.x + c0*radius, center.y + s0*radius, center.z + hz}
		p1F := mgfckVec3{center.x + c1*radius, center.y + s1*radius, center.z + hz}
		p0B := mgfckVec3{center.x + c0*radius, center.y + s0*radius, center.z - hz}
		p1B := mgfckVec3{center.x + c1*radius, center.y + s1*radius, center.z - hz}

		// Front (+Z) triangle.
		icF := s.addVertex(cF, mgfckVec3{0, 0, 1}, 0.5, 0.0)
		i0F := s.addVertex(p0F, mgfckVec3{0, 0, 1}, 0.5+0.5*c0, s0)
		i1F := s.addVertex(p1F, mgfckVec3{0, 0, 1}, 0.5+0.5*c1, s1)
		s.addTri(icF, i0F, i1F)

		// Back (-Z) triangle.
		icB := s.addVertex(cB, mgfckVec3{0, 0, -1}, 0.5, 0.0)
		i0B := s.addVertex(p1B, mgfckVec3{0, 0, -1}, 0.5+0.5*c1, s1)
		i1B := s.addVertex(p0B, mgfckVec3{0, 0, -1}, 0.5+0.5*c0, s0)
		s.addTri(icB, i0B, i1B)

		// Outer curved rim.
		am := 0.5 * (a0 + a1)
		s.addQuad(p0B, p1B, p1F, p0F, mgfckVec3{math.Cos(am), math.Sin(am), 0}, 0.1, depth)
	}
}

func mgfckAddArch(s *mgfckSubmesh, center mgfckVec3, radius, depth, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rIn := radius
	rOut := radius + thickness
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0F := mgfckVec3{center.x + c0*rIn, center.y + s0*rIn, center.z + hz}
		in1F := mgfckVec3{center.x + c1*rIn, center.y + s1*rIn, center.z + hz}
		out0F := mgfckVec3{center.x + c0*rOut, center.y + s0*rOut, center.z + hz}
		out1F := mgfckVec3{center.x + c1*rOut, center.y + s1*rOut, center.z + hz}

		in0B := mgfckVec3{center.x + c0*rIn, center.y + s0*rIn, center.z - hz}
		in1B := mgfckVec3{center.x + c1*rIn, center.y + s1*rIn, center.z - hz}
		out0B := mgfckVec3{center.x + c0*rOut, center.y + s0*rOut, center.z - hz}
		out1B := mgfckVec3{center.x + c1*rOut, center.y + s1*rOut, center.z - hz}

		s.addQuad(in0F, out0F, out1F, in1F, mgfckVec3{0, 0, 1}, thickness, 0.2)
		s.addQuad(out0B, in0B, in1B, out1B, mgfckVec3{0, 0, -1}, thickness, 0.2)

		am := 0.5 * (a0 + a1)
		nOut := mgfckVec3{math.Cos(am), math.Sin(am), 0}
		nIn := mgfckVec3{-math.Cos(am), -math.Sin(am), 0}
		s.addQuad(out0B, out1B, out1F, out0F, nOut, 0.2, depth)
		s.addQuad(in0F, in1F, in1B, in0B, nIn, 0.2, depth)
	}
}

func mgfckAddPyramid(s *mgfckSubmesh, baseCenter mgfckVec3, bw, bd, height float64) {
	hw, hd := bw*0.5, bd*0.5
	apex := mgfckVec3{baseCenter.x, baseCenter.y + height, baseCenter.z}
	fl := mgfckVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z + hd}
	fr := mgfckVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z + hd}
	br := mgfckVec3{baseCenter.x + hw, baseCenter.y, baseCenter.z - hd}
	bl := mgfckVec3{baseCenter.x - hw, baseCenter.y, baseCenter.z - hd}

	addSlope := func(a, b, c mgfckVec3) {
		n := mgfckTriNormal(a, b, c)
		i0 := s.addVertex(a, n, 0, 0)
		i1 := s.addVertex(b, n, 1, 0)
		i2 := s.addVertex(c, n, 0.5, 1)
		s.addTri(i0, i1, i2)
	}
	addSlope(fl, fr, apex)
	addSlope(fr, br, apex)
	addSlope(br, bl, apex)
	addSlope(bl, fl, apex)
	s.addQuad(bl, br, fr, fl, mgfckVec3{0, -1, 0}, bw, bd)
}

// --- Math, color, RNG, and file helpers ---

type mgfckRNG struct {
	state uint64
}

func mgfckNewRNG(seed int64) *mgfckRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgfckRNG{state: s}
}

func (r *mgfckRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgfckRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mgfckNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgfckTriNormal(a, b, c mgfckVec3) mgfckVec3 {
	ux, uy, uz := b.x-a.x, b.y-a.y, b.z-a.z
	vx, vy, vz := c.x-a.x, c.y-a.y, c.z-a.z
	nx, ny, nz := mgfckNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
	return mgfckVec3{nx, ny, nz}
}

func mgfckCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mgfckSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgfckHexToLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mgfckSRGBToLinear(float64(r) / 255.0),
		mgfckSRGBToLinear(float64(g) / 255.0),
		mgfckSRGBToLinear(float64(b) / 255.0),
	}
}

func mgfckWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-grandfatherclock-*.tmp")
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
