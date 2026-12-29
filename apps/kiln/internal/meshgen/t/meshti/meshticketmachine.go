package meshti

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtkmDefaultStyle    = "metro"
	mtkmDefaultCanopy   = true
	mtkmDefaultSegments = 24
	mtkmDefaultSeed     = int64(1)
)

var MeshticketmachineCommand = &clikit.Command{
	Name:    "meshticketmachine",
	Summary: "Generate procedural transit ticket kiosk, Japanese JR rail fare vending machine, and vintage ticket dispenser GLBs (metro, japanese, vintage)",
	Define:  mtkmDefine,
}

type mtkmOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Canopy   bool
	Segments int
	Seed     int64
}

type mtkmResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Canopy    bool       `json:"canopy"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func mtkmDefaultDimensions(style string) (w, d, h float64) {
	switch style {
	case "japanese":
		return 1.68, 0.68, 2.28
	case "vintage":
		return 0.64, 0.56, 1.62
	default:
		return 0.92, 0.62, 2.05
	}
}

func mtkmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		canopy   bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtkmDefaultStyle, "ticket machine `style`: metro, japanese, or vintage")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default)")
	fs.BoolVar(&canopy, "canopy", mtkmDefaultCanopy, "include overhead glare canopy, backlit route-map lightboard, or domed glass crown")
	fs.IntVar(&segments, "segments", mtkmDefaultSegments, "radial `segments` for curved parts (8..64)")
	fs.Int64Var(&seed, "seed", mtkmDefaultSeed, "deterministic PRNG `seed` for screen UI, ticket roll, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ticketmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ticketmachine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "metro", "japanese", "vintage":
		default:
			return clikit.Usagef("-style must be metro, japanese, or vintage, got %q", style)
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
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := mtkmOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Canopy:   canopy,
			Segments: segments,
			Seed:     seed,
		}

		doc, err := mtkmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshticketmachine"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, canopy=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Canopy, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtkmPalette struct {
	bodyName    string
	bodyColor   [3]float32
	bodyMetal   float32
	bodyRough   float32
	enamelName  string
	enamelColor [3]float32
	enamelMetal float32
	enamelRough float32
	bezelName   string
	bezelColor  [3]float32
	bezelMetal  float32
	bezelRough  float32
	metalName   string
	metalColor  [3]float32
	metalMetal  float32
	metalRough  float32
	screenName  string
	screenColor [3]float32
	screenEmit  [3]float32
	screenRough float32
	signName    string
	signColor   [3]float32
	signEmit    [3]float32
	signRough   float32
	accentName  string
	accentColor [3]float32
	accentEmit  [3]float32
	accentMetal float32
	accentRough float32
	glassName   string
	glassColor  [4]float32
	glassEmit   [3]float32
	glassRough  float32
}

func mtkmSelectPalette(style string) mtkmPalette {
	switch style {
	case "japanese":
		return mtkmPalette{
			bodyName:    "jr_brushed_steel",
			bodyColor:   [3]float32{0.78, 0.81, 0.84},
			bodyMetal:   0.86,
			bodyRough:   0.26,
			enamelName:  "jr_emerald_enamel",
			enamelColor: [3]float32{0.06, 0.46, 0.24},
			enamelMetal: 0.16,
			enamelRough: 0.28,
			bezelName:   "jr_dark_bezel",
			bezelColor:  [3]float32{0.10, 0.11, 0.13},
			bezelMetal:  0.12,
			bezelRough:  0.66,
			metalName:   "jr_chrome_trim",
			metalColor:  [3]float32{0.88, 0.90, 0.93},
			metalMetal:  0.94,
			metalRough:  0.16,
			screenName:  "jr_lcd_touchscreen",
			screenColor: [3]float32{0.16, 0.56, 0.84},
			screenEmit:  [3]float32{0.26, 0.72, 1.05},
			screenRough: 0.10,
			signName:    "jr_route_map_lightboard",
			signColor:   [3]float32{0.94, 0.96, 0.90},
			signEmit:    [3]float32{0.92, 0.95, 0.82},
			signRough:   0.18,
			accentName:  "jr_ic_pad_accent",
			accentColor: [3]float32{0.14, 0.76, 0.48},
			accentEmit:  [3]float32{0.10, 0.62, 0.36},
			accentMetal: 0.08,
			accentRough: 0.34,
			glassName:   "jr_protective_glass",
			glassColor:  [4]float32{0.82, 0.92, 0.96, 0.34},
			glassEmit:   [3]float32{0.03, 0.05, 0.06},
			glassRough:  0.08,
		}
	case "vintage":
		return mtkmPalette{
			bodyName:    "vintage_mahogany_wood",
			bodyColor:   [3]float32{0.28, 0.12, 0.07},
			bodyMetal:   0.02,
			bodyRough:   0.42,
			enamelName:  "vintage_crimson_enamel",
			enamelColor: [3]float32{0.52, 0.08, 0.10},
			enamelMetal: 0.14,
			enamelRough: 0.30,
			bezelName:   "vintage_cast_iron",
			bezelColor:  [3]float32{0.12, 0.11, 0.10},
			bezelMetal:  0.62,
			bezelRough:  0.58,
			metalName:   "vintage_burnished_brass",
			metalColor:  [3]float32{0.82, 0.64, 0.26},
			metalMetal:  0.92,
			metalRough:  0.22,
			screenName:  "vintage_fare_dial",
			screenColor: [3]float32{0.96, 0.88, 0.68},
			screenEmit:  [3]float32{0.72, 0.56, 0.28},
			screenRough: 0.24,
			signName:    "vintage_marquee_plate",
			signColor:   [3]float32{0.92, 0.78, 0.46},
			signEmit:    [3]float32{0.55, 0.38, 0.14},
			signRough:   0.26,
			accentName:  "vintage_ticket_paper",
			accentColor: [3]float32{0.93, 0.86, 0.68},
			accentEmit:  [3]float32{0.0, 0.0, 0.0},
			accentMetal: 0.0,
			accentRough: 0.86,
			glassName:   "vintage_dome_glass",
			glassColor:  [4]float32{0.90, 0.94, 0.88, 0.30},
			glassEmit:   [3]float32{0.02, 0.02, 0.01},
			glassRough:  0.07,
		}
	default: // metro
		return mtkmPalette{
			bodyName:    "metro_brushed_stainless",
			bodyColor:   [3]float32{0.76, 0.79, 0.83},
			bodyMetal:   0.88,
			bodyRough:   0.28,
			enamelName:  "metro_transit_blue",
			enamelColor: [3]float32{0.08, 0.28, 0.58},
			enamelMetal: 0.18,
			enamelRough: 0.30,
			bezelName:   "metro_rubber_bezel",
			bezelColor:  [3]float32{0.09, 0.10, 0.12},
			bezelMetal:  0.08,
			bezelRough:  0.74,
			metalName:   "metro_polished_steel",
			metalColor:  [3]float32{0.88, 0.90, 0.94},
			metalMetal:  0.94,
			metalRough:  0.16,
			screenName:  "metro_lcd_screen",
			screenColor: [3]float32{0.12, 0.52, 0.88},
			screenEmit:  [3]float32{0.20, 0.68, 1.10},
			screenRough: 0.10,
			signName:    "metro_header_sign",
			signColor:   [3]float32{0.95, 0.78, 0.18},
			signEmit:    [3]float32{0.90, 0.70, 0.14},
			signRough:   0.18,
			accentName:  "metro_nfc_accent",
			accentColor: [3]float32{0.12, 0.78, 0.62},
			accentEmit:  [3]float32{0.08, 0.62, 0.46},
			accentMetal: 0.06,
			accentRough: 0.32,
			glassName:   "metro_visor_glass",
			glassColor:  [4]float32{0.78, 0.88, 0.96, 0.34},
			glassEmit:   [3]float32{0.02, 0.04, 0.06},
			glassRough:  0.08,
		}
	}
}

// mtkmMaterialSet holds the eight distinct material submeshes for the ticket machine.
type mtkmMaterialSet struct {
	body   *mtkmSubmesh
	enamel *mtkmSubmesh
	bezel  *mtkmSubmesh
	metal  *mtkmSubmesh
	screen *mtkmSubmesh
	sign   *mtkmSubmesh
	accent *mtkmSubmesh
	glass  *mtkmSubmesh
}

func mtkmNewMaterialSet() *mtkmMaterialSet {
	return &mtkmMaterialSet{
		body:   &mtkmSubmesh{},
		enamel: &mtkmSubmesh{},
		bezel:  &mtkmSubmesh{},
		metal:  &mtkmSubmesh{},
		screen: &mtkmSubmesh{},
		sign:   &mtkmSubmesh{},
		accent: &mtkmSubmesh{},
		glass:  &mtkmSubmesh{},
	}
}

func (ms *mtkmMaterialSet) all() []*mtkmSubmesh {
	return []*mtkmSubmesh{ms.body, ms.enamel, ms.bezel, ms.metal, ms.screen, ms.sign, ms.accent, ms.glass}
}

// mtkmBuildScene builds the multi-material procedural ticket machine scene and summary report.
func mtkmBuildScene(opts mtkmOptions) (*scenemodel.Built, mtkmResult, error) {
	rng := mtkmNewRNG(opts.Seed)
	mats := mtkmNewMaterialSet()

	switch opts.Style {
	case "metro":
		mtkmBuildMetro(mats, opts, rng)
	case "japanese":
		mtkmBuildJapanese(mats, opts, rng)
	case "vintage":
		mtkmBuildVintage(mats, opts, rng)
	default:
		return nil, mtkmResult{}, fmt.Errorf("gen mesh ticketmachine: unsupported style %q", opts.Style)
	}

	// Compute raw bounds to ground cleanly at y = 0 and optionally match requested dimensions.
	rawMin, rawMax := mtkmComputeBounds(mats.all())
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW < 1e-6 {
		rawW = 1
	}
	if rawH < 1e-6 {
		rawH = 1
	}
	if rawD < 1e-6 {
		rawD = 1
	}

	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / rawD
	}

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sm := range mats.all() {
		for i, v := range sm.positions {
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - rawMin[1]) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			n := sm.normals[i]
			nx, ny, nz := mtkmNormalize3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := mtkmSelectPalette(opts.Style)
	type mtkmMatDef struct {
		sub *mtkmSubmesh
		mat scenemodel.Material
	}
	defs := []mtkmMatDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      pal.bodyName,
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1.0},
				Metallic:  pal.bodyMetal,
				Roughness: pal.bodyRough,
			},
		},
		{
			sub: mats.enamel,
			mat: scenemodel.Material{
				Name:      pal.enamelName,
				BaseColor: math3d.Vec4{X: pal.enamelColor[0], Y: pal.enamelColor[1], Z: pal.enamelColor[2], W: 1.0},
				Metallic:  pal.enamelMetal,
				Roughness: pal.enamelRough,
			},
		},
		{
			sub: mats.bezel,
			mat: scenemodel.Material{
				Name:      pal.bezelName,
				BaseColor: math3d.Vec4{X: pal.bezelColor[0], Y: pal.bezelColor[1], Z: pal.bezelColor[2], W: 1.0},
				Metallic:  pal.bezelMetal,
				Roughness: pal.bezelRough,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      pal.metalName,
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1.0},
				Metallic:  pal.metalMetal,
				Roughness: pal.metalRough,
			},
		},
		{
			sub: mats.screen,
			mat: scenemodel.Material{
				Name:      pal.screenName,
				BaseColor: math3d.Vec4{X: pal.screenColor[0], Y: pal.screenColor[1], Z: pal.screenColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.screenEmit[0], Y: pal.screenEmit[1], Z: pal.screenEmit[2]},
				Metallic:  0.04,
				Roughness: pal.screenRough,
			},
		},
		{
			sub: mats.sign,
			mat: scenemodel.Material{
				Name:      pal.signName,
				BaseColor: math3d.Vec4{X: pal.signColor[0], Y: pal.signColor[1], Z: pal.signColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.signEmit[0], Y: pal.signEmit[1], Z: pal.signEmit[2]},
				Metallic:  0.05,
				Roughness: pal.signRough,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.accentEmit[0], Y: pal.accentEmit[1], Z: pal.accentEmit[2]},
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        pal.glassName,
				BaseColor:   math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: pal.glassColor[3]},
				Emissive:    math3d.Vec3{X: pal.glassEmit[0], Y: pal.glassEmit[1], Z: pal.glassEmit[2]},
				Metallic:    0.05,
				Roughness:   pal.glassRough,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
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
				Indices:   authorwinding.WithArea(d.sub.positions, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ticket_machine")
	if err := root.AddChild(node); err != nil {
		return nil, mtkmResult{}, fmt.Errorf("gen mesh ticketmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ticket_machine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ticket_machine",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mtkmComputeBounds(mats.all())
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	res := mtkmResult{
		Style:     opts.Style,
		Width:     mtkmRound4(bMax[0] - bMin[0]),
		Depth:     mtkmRound4(bMax[2] - bMin[2]),
		Height:    mtkmRound4(bMax[1] - bMin[1]),
		Canopy:    opts.Canopy,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtkmCleanVec3(bMin),
		BoundsMax: mtkmCleanVec3(bMax),
	}
	return built, res, nil
}

func mtkmWriteGLB(outPath string, opts mtkmOptions) (mtkmResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtkmResult{}, errors.New("gen mesh ticketmachine: output path is required")
	}

	built, res, err := mtkmBuildScene(opts)
	if err != nil {
		return mtkmResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtkmResult{}, fmt.Errorf("gen mesh ticketmachine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtkmResult{}, fmt.Errorf("gen mesh ticketmachine: mkdir: %w", err)
	}
	if err := mtkmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtkmResult{}, fmt.Errorf("gen mesh ticketmachine: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Style 1: Modern Metro Touchscreen Transit Ticket Kiosk
// ============================================================================

func mtkmBuildMetro(m *mtkmMaterialSet, opts mtkmOptions, rng *mtkmRNG) {
	w, d, h := mtkmDefaultDimensions("metro")
	segs := opts.Segments
	frontZ := d * 0.5

	// Heavy recessed floor plinth & toe-kick with 4 anchor bolt caps.
	plinthH := 0.14
	m.bezel.addBox(0, plinthH*0.5, -0.02, w*0.92, plinthH, d*0.88)
	m.metal.addBox(0, plinthH+0.015, 0, w*0.96, 0.03, d*0.94)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (w * 0.44)
			bz := sz * (d * 0.40)
			m.metal.addCylinder(mtkmVec3{bx, 0, bz}, mtkmVec3{bx, 0.035, bz}, 0.016, 0.014, 8, true, true)
		}
	}

	// Main brushed stainless steel vertical cabinet body (split around recessed pickup tray).
	cabBot := plinthH + 0.03
	cabTop := h - 0.22
	if !opts.Canopy {
		cabTop = h
	}
	cabH := cabTop - cabBot
	m.body.addBeveledBox(0, cabBot+cabH*0.5, -0.02, w*0.90, cabH, d*0.88, 0.018)

	// Painted transit-blue enamel side cheeks & front vertical trim pillars.
	cheekW := 0.055
	for _, side := range []float64{-1, 1} {
		cx := side * (w*0.5 - cheekW*0.5)
		m.enamel.addBeveledBox(cx, cabBot+cabH*0.5, 0.0, cheekW, cabH+0.02, d*0.94, 0.012)
		// Side ventilation louver slats on upper-rear flank.
		for i := 0; i < 6; i++ {
			ly := cabBot + cabH*0.62 + float64(i)*0.038
			m.bezel.addBox(side*(w*0.5+0.002), ly, -d*0.14, 0.012, 0.014, d*0.32)
		}
	}

	// Lower enamel fascia band below the pickup tray & upper fascia above the screen.
	m.enamel.addBox(0, cabBot+0.13, frontZ-0.028, w*0.82, 0.24, 0.03)
	m.enamel.addBox(0, cabTop-0.09, frontZ-0.028, w*0.82, 0.16, 0.032)

	// Angled recessed LCD touchscreen console (left-center of front face).
	scrW := w * 0.48
	scrH := 0.44
	scrCX := -w * 0.12
	scrCY := 1.32
	scrCZ := frontZ - 0.02
	tiltRad := 14.0 * math.Pi / 180.0
	ux := mtkmVec3{1, 0, 0}
	uy := mtkmVec3{0, math.Cos(tiltRad), -math.Sin(tiltRad)}
	uz := mtkmVec3{0, math.Sin(tiltRad), math.Cos(tiltRad)}

	// Outer dark rubber bezel housing for touchscreen.
	m.bezel.addOrientedBox(mtkmVec3{scrCX, scrCY, scrCZ}, ux, uy, uz, scrW+0.06, scrH+0.06, 0.045)
	// Glowing LCD screen surface.
	scrSurface := mtkmAdd(mtkmVec3{scrCX, scrCY, scrCZ}, mtkmScale(uz, 0.024))
	m.screen.addOrientedBox(scrSurface, ux, uy, uz, scrW, scrH, 0.008)
	// Protective clear glass overlay over LCD.
	scrGlass := mtkmAdd(mtkmVec3{scrCX, scrCY, scrCZ}, mtkmScale(uz, 0.030))
	m.glass.addOrientedBox(scrGlass, ux, uy, uz, scrW+0.01, scrH+0.01, 0.004)
	// Subtle procedural UI selection tiles along screen bottom edge (seed-varied active button).
	activeBtn := int(rng.next() % 4)
	for i := 0; i < 4; i++ {
		bx := scrCX - scrW*0.34 + float64(i)*(scrW*0.225)
		btnPos := mtkmAdd(scrSurface, mtkmAdd(mtkmScale(ux, bx-scrCX), mtkmAdd(mtkmScale(uy, -scrH*0.33), mtkmScale(uz, 0.006))))
		if i == activeBtn {
			m.sign.addOrientedBox(btnPos, ux, uy, uz, scrW*0.18, 0.042, 0.006)
		} else {
			m.accent.addOrientedBox(btnPos, ux, uy, uz, scrW*0.18, 0.038, 0.004)
		}
	}

	// Right-hand payment & interaction column.
	payX := w * 0.25
	payZ := frontZ - 0.015

	// 1. Contactless NFC card reader pad (upper right).
	nfcY := 1.44
	m.bezel.addBeveledBox(payX, nfcY, payZ+0.012, 0.16, 0.13, 0.026, 0.006)
	m.accent.addBox(payX, nfcY, payZ+0.026, 0.12, 0.09, 0.006)
	m.accent.addTorusRing(mtkmVec3{payX, nfcY, payZ + 0.030}, mtkmVec3{0, 0, 1}, 0.028, 0.004, segs/2, 6)

	// 2. Bill acceptor bezel with illuminated intake mouth (mid right).
	billY := 1.25
	m.bezel.addBeveledBox(payX, billY, payZ+0.018, 0.15, 0.085, 0.038, 0.005)
	m.metal.addBox(payX, billY, payZ+0.037, 0.11, 0.024, 0.008)
	m.accent.addBox(payX, billY+0.022, payZ+0.038, 0.09, 0.008, 0.005)

	// 3. Coin insertion escutcheon & return button (below bill acceptor).
	coinY := 1.11
	m.bezel.addBox(payX, coinY, payZ+0.012, 0.15, 0.095, 0.024)
	m.metal.addCylinder(mtkmVec3{payX - 0.032, coinY + 0.01, payZ + 0.016}, mtkmVec3{payX - 0.032, coinY + 0.01, payZ + 0.034}, 0.026, 0.024, segs/2, true, true)
	m.bezel.addBox(payX-0.032, coinY+0.01, payZ+0.035, 0.007, 0.034, 0.006)
	// Coin return push button.
	m.metal.addBox(payX+0.036, coinY-0.005, payZ+0.028, 0.032, 0.032, 0.014)

	// 4. Angled numeric PIN keypad with privacy hood wings (center-lower desk shelf).
	shelfY := 0.96
	shelfZ := frontZ + 0.04
	m.body.addBeveledBox(0, shelfY, shelfZ-0.02, w*0.82, 0.075, 0.14, 0.008)
	// Keypad module on right half of shelf.
	kpX := w * 0.18
	kpY := shelfY + 0.042
	kpZ := shelfZ + 0.005
	kpTilt := 30.0 * math.Pi / 180.0
	kuy := mtkmVec3{0, math.Cos(kpTilt), -math.Sin(kpTilt)}
	kuz := mtkmVec3{0, math.Sin(kpTilt), math.Cos(kpTilt)}
	m.bezel.addOrientedBox(mtkmVec3{kpX, kpY, kpZ}, ux, kuy, kuz, 0.16, 0.13, 0.022)
	// 4x3 numeric keys + 3 action keys.
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx := kpX - 0.042 + float64(col)*0.028
			kyOff := 0.036 - float64(row)*0.024
			kPos := mtkmAdd(mtkmVec3{kx, kpY, kpZ}, mtkmAdd(mtkmScale(kuy, kyOff), mtkmScale(kuz, 0.015)))
			m.metal.addOrientedBox(kPos, ux, kuy, kuz, 0.020, 0.018, 0.008)
		}
	}
	for row := 0; row < 3; row++ {
		kyOff := 0.036 - float64(row)*0.028
		kPos := mtkmAdd(mtkmVec3{kpX + 0.048, kpY, kpZ}, mtkmAdd(mtkmScale(kuy, kyOff), mtkmScale(kuz, 0.015)))
		if row == 2 {
			m.accent.addOrientedBox(kPos, ux, kuy, kuz, 0.026, 0.020, 0.009)
		} else {
			m.sign.addOrientedBox(kPos, ux, kuy, kuz, 0.026, 0.020, 0.009)
		}
	}
	// Privacy shield wings flanking keypad.
	for _, side := range []float64{-1, 1} {
		m.bezel.addBox(kpX+side*0.088, kpY+0.03, kpZ+0.005, 0.012, 0.09, 0.11)
	}

	// Credit/transit card dip slot on left side of shelf.
	cardX := -w * 0.22
	m.bezel.addBox(cardX, shelfY+0.045, shelfZ-0.01, 0.13, 0.045, 0.06)
	m.metal.addBox(cardX, shelfY+0.048, shelfZ+0.022, 0.095, 0.012, 0.010)
	m.accent.addBox(cardX, shelfY+0.060, shelfZ+0.020, 0.045, 0.006, 0.006)

	// Lower recessed illuminated ticket & change pickup tray.
	trayY := 0.62
	trayW := w * 0.56
	trayH := 0.20
	trayD := 0.14
	// Recessed dark surround frame (top, bottom, left, right walls).
	m.bezel.addBox(0, trayY+trayH*0.5+0.015, frontZ-0.035, trayW+0.05, 0.03, trayD)
	m.bezel.addBox(0, trayY-trayH*0.5-0.015, frontZ-0.025, trayW+0.05, 0.03, trayD+0.02)
	m.bezel.addBox(-trayW*0.5-0.015, trayY, frontZ-0.035, 0.03, trayH, trayD)
	m.bezel.addBox(trayW*0.5+0.015, trayY, frontZ-0.035, 0.03, trayH, trayD)
	// Interior backplate and brushed metal chute lip.
	m.bezel.addBox(0, trayY, frontZ-0.095, trayW, trayH, 0.02)
	m.metal.addBox(0, trayY-trayH*0.5+0.01, frontZ-0.01, trayW-0.02, 0.018, 0.06)
	// Illuminated downlight strip inside tray ceiling.
	m.screen.addBox(0, trayY+trayH*0.5-0.008, frontZ-0.04, trayW*0.75, 0.012, 0.025)
	// Hinged translucent pickup flap.
	m.glass.addBox(0, trayY+0.01, frontZ-0.002, trayW-0.016, trayH*0.72, 0.008)
	// Optional freshly printed ticket resting in tray (seed-driven slight angle).
	tAngle := (rng.float64() - 0.5) * 0.25
	tux := mtkmVec3{math.Cos(tAngle), 0, math.Sin(tAngle)}
	tuz := mtkmVec3{-math.Sin(tAngle), 0, math.Cos(tAngle)}
	m.sign.addOrientedBox(mtkmVec3{-0.06, trayY - trayH*0.5 + 0.024, frontZ - 0.02}, tux, mtkmVec3{0, 1, 0}, tuz, 0.085, 0.004, 0.054)

	// Upper hooded glare canopy + illuminated transit header sign + status beacon.
	if opts.Canopy {
		canY := h - 0.14
		// Main canopy roof overhang.
		m.enamel.addBeveledBox(0, h-0.05, 0.07, w*1.02, 0.10, d*1.12, 0.014)
		// Angled glare-shield side wings descending along upper front edges.
		for _, side := range []float64{-1, 1} {
			m.enamel.addBox(side*(w*0.5-0.02), canY-0.16, frontZ+0.06, 0.04, 0.34, 0.16)
		}
		// Illuminated overhead transit header marquee.
		m.bezel.addBox(0, canY+0.01, frontZ+0.10, w*0.86, 0.14, 0.04)
		m.sign.addBox(0, canY+0.01, frontZ+0.122, w*0.80, 0.10, 0.008)
		// Translucent glass visor lip under canopy front.
		m.glass.addBox(0, canY-0.07, frontZ+0.11, w*0.86, 0.04, 0.012)
		// Recessed LED downlight bar under canopy overhang.
		m.screen.addBox(0, h-0.105, frontZ+0.04, w*0.64, 0.014, 0.04)
		// Top status beacon dome.
		m.metal.addCylinder(mtkmVec3{0, h, 0}, mtkmVec3{0, h + 0.025, 0}, 0.055, 0.05, segs/2, true, true)
		m.accent.addDome(mtkmVec3{0, h + 0.025, 0}, 0.046, 0.045, segs/2, 6)
	}
}

// ============================================================================
// Style 2: Japanese JR Station Dual-Unit Fare Vending Machine Bank
// ============================================================================

func mtkmBuildJapanese(m *mtkmMaterialSet, opts mtkmOptions, rng *mtkmRNG) {
	w, d, h := mtkmDefaultDimensions("japanese")
	segs := opts.Segments
	frontZ := d * 0.5

	// Continuous dark recessed toe-kick base across both units.
	plinthH := 0.12
	m.bezel.addBox(0, plinthH*0.5, -0.02, w*0.97, plinthH, d*0.90)

	// Main unified brushed-steel bank housing.
	bodyBot := plinthH
	bodyTop := h - 0.50
	if !opts.Canopy {
		bodyTop = h
	}
	bodyH := bodyTop - bodyBot
	m.body.addBeveledBox(0, bodyBot+bodyH*0.5, -0.04, w*0.96, bodyH, d*0.84, 0.016)

	// JR emerald-green enamel outer surround frame & center mullion divider.
	frameT := 0.065
	for _, side := range []float64{-1, 1} {
		m.enamel.addBeveledBox(side*(w*0.5-frameT*0.5), bodyBot+bodyH*0.5, 0.01, frameT, bodyH+0.02, d*0.94, 0.012)
		// Side vent grilles.
		for i := 0; i < 5; i++ {
			m.bezel.addBox(side*(w*0.5+0.002), bodyBot+bodyH*0.58+float64(i)*0.045, -0.10, 0.010, 0.016, d*0.38)
		}
	}
	// Center vertical divider pillar between left and right fare units.
	m.enamel.addBox(0, bodyBot+bodyH*0.5, frontZ-0.05, 0.055, bodyH, 0.16)
	// Horizontal emerald header band directly above the two operation bays.
	m.enamel.addBox(0, bodyTop-0.075, frontZ-0.01, w*0.96, 0.15, 0.06)

	// Build two side-by-side fare vending units (left and right).
	bayW := (w - frameT*2 - 0.055) * 0.5
	for unitIdx, side := range []float64{-1, 1} {
		bx := side * (bayW*0.5 + 0.0275)

		// Unit status indicator bar on upper emerald header.
		if (unitIdx+int(rng.next()))%2 == 0 {
			m.accent.addBox(bx, bodyTop-0.075, frontZ+0.024, bayW*0.42, 0.036, 0.008)
		} else {
			m.sign.addBox(bx, bodyTop-0.075, frontZ+0.024, bayW*0.42, 0.036, 0.008)
		}

		// Recessed brushed-steel operation alcove surround.
		alcY := 1.16
		alcH := 0.86
		m.metal.addBox(bx, alcY+alcH*0.5, frontZ-0.01, bayW-0.02, 0.025, 0.08)
		m.metal.addBox(bx, alcY-alcH*0.5, frontZ+0.01, bayW-0.02, 0.030, 0.12)

		// Ergonomic slanted console shelf at waist height.
		shelfY := 0.88
		m.body.addBeveledBox(bx, shelfY, frontZ+0.035, bayW-0.03, 0.085, 0.15, 0.008)

		// Angled glowing touchscreen LCD (left-center of each bay).
		scrW := bayW * 0.52
		scrH := 0.34
		scrCX := bx - bayW*0.14
		scrCY := 1.26
		scrCZ := frontZ - 0.025
		tiltRad := 16.0 * math.Pi / 180.0
		ux := mtkmVec3{1, 0, 0}
		uy := mtkmVec3{0, math.Cos(tiltRad), -math.Sin(tiltRad)}
		uz := mtkmVec3{0, math.Sin(tiltRad), math.Cos(tiltRad)}
		m.bezel.addOrientedBox(mtkmVec3{scrCX, scrCY, scrCZ}, ux, uy, uz, scrW+0.045, scrH+0.045, 0.035)
		scrSurf := mtkmAdd(mtkmVec3{scrCX, scrCY, scrCZ}, mtkmScale(uz, 0.019))
		m.screen.addOrientedBox(scrSurf, ux, uy, uz, scrW, scrH, 0.007)
		m.glass.addOrientedBox(mtkmAdd(scrSurf, mtkmScale(uz, 0.005)), ux, uy, uz, scrW+0.008, scrH+0.008, 0.003)

		// Tactile Braille & language selector buttons below touchscreen.
		for b := 0; b < 4; b++ {
			btx := scrCX - scrW*0.36 + float64(b)*(scrW*0.24)
			m.metal.addBox(btx, 1.03, frontZ+0.008, 0.036, 0.026, 0.014)
		}

		// Right side of each bay: Coin funnel hopper, bill feeder, IC-card cradle, ticket slot.
		colX := bx + bayW*0.28

		// 1. Iconic Japanese angled coin funnel / hopper cup.
		funnelY := 1.32
		m.bezel.addBox(colX, funnelY, frontZ-0.01, 0.11, 0.10, 0.03)
		m.metal.addCylinder(
			mtkmVec3{colX, funnelY - 0.02, frontZ + 0.005},
			mtkmVec3{colX, funnelY + 0.02, frontZ + 0.045},
			0.022, 0.042, segs/2, true, false,
		)
		m.metal.addTorusRing(mtkmVec3{colX, funnelY + 0.02, frontZ + 0.045}, mtkmVec3{0, 0.65, 0.76}, 0.042, 0.005, segs/2, 6)

		// 2. Bill feeder lip with emerald LED strip.
		billY := 1.15
		m.bezel.addBox(colX, billY, frontZ+0.005, 0.13, 0.07, 0.034)
		m.metal.addBox(colX, billY-0.01, frontZ+0.025, 0.10, 0.016, 0.012)
		m.accent.addBox(colX, billY+0.018, frontZ+0.024, 0.085, 0.008, 0.006)

		// 3. Angled IC-card (Suica/Pasmo) cradle tray on console shelf.
		cradleX := bx + bayW*0.18
		cradleY := shelfY + 0.048
		cradleZ := frontZ + 0.045
		m.bezel.addBeveledBox(cradleX, cradleY, cradleZ, 0.14, 0.022, 0.11, 0.004)
		m.accent.addBox(cradleX, cradleY+0.012, cradleZ, 0.105, 0.006, 0.078)
		// Raised guide rails around IC-card cradle.
		m.metal.addBox(cradleX-0.064, cradleY+0.018, cradleZ, 0.010, 0.016, 0.095)
		m.metal.addBox(cradleX+0.064, cradleY+0.018, cradleZ, 0.010, 0.016, 0.095)

		// 4. Magnetic ticket insertion/dispense slot on left side of shelf.
		slotX := bx - bayW*0.22
		m.bezel.addBox(slotX, shelfY+0.046, frontZ+0.035, 0.13, 0.036, 0.065)
		m.metal.addBox(slotX, shelfY+0.048, frontZ+0.068, 0.088, 0.012, 0.008)
		// Seed-driven magnetic paper ticket sticking slightly out of one unit.
		if unitIdx == int(rng.next()%2) {
			m.sign.addBox(slotX, shelfY+0.048, frontZ+0.085, 0.058, 0.004, 0.042)
		}

		// Lower recessed illuminated change & receipt pickup tray.
		trayY := 0.56
		trayW := bayW * 0.64
		trayH := 0.18
		m.bezel.addBox(bx, trayY+trayH*0.5+0.012, frontZ-0.02, trayW+0.04, 0.024, 0.11)
		m.bezel.addBox(bx, trayY-trayH*0.5-0.012, frontZ-0.01, trayW+0.04, 0.024, 0.13)
		m.bezel.addBox(bx-trayW*0.5-0.012, trayY, frontZ-0.02, 0.024, trayH, 0.11)
		m.bezel.addBox(bx+trayW*0.5+0.012, trayY, frontZ-0.02, 0.024, trayH, 0.11)
		m.bezel.addBox(bx, trayY, frontZ-0.07, trayW, trayH, 0.02)
		m.screen.addBox(bx, trayY+trayH*0.5-0.006, frontZ-0.025, trayW*0.72, 0.010, 0.022)
		m.metal.addBox(bx, trayY-trayH*0.5+0.008, frontZ+0.005, trayW-0.02, 0.014, 0.05)
		m.glass.addBox(bx, trayY+0.008, frontZ+0.012, trayW-0.016, trayH*0.74, 0.007)
	}

	// Overhead backlit fare & route-map lightboard canopy spanning both units.
	if opts.Canopy {
		boardH := 0.44
		boardY := bodyTop + boardH*0.5 + 0.02
		// Outer brushed-steel lightbox cabinet with slight forward overhang.
		m.body.addBeveledBox(0, boardY, 0.02, w*1.00, boardH+0.04, d*0.92, 0.014)
		// Top fluorescent canopy hood lip.
		m.enamel.addBox(0, h-0.025, 0.08, w*1.02, 0.05, d*1.02)
		// Backlit route-map glass panel angled slightly downward for readability.
		mapTilt := -8.0 * math.Pi / 180.0
		mux := mtkmVec3{1, 0, 0}
		muy := mtkmVec3{0, math.Cos(mapTilt), -math.Sin(mapTilt)}
		muz := mtkmVec3{0, math.Sin(mapTilt), math.Cos(mapTilt)}
		mapCenter := mtkmVec3{0, boardY, frontZ + 0.032}
		m.bezel.addOrientedBox(mapCenter, mux, muy, muz, w*0.94, boardH*0.86, 0.025)
		m.sign.addOrientedBox(mtkmAdd(mapCenter, mtkmScale(muz, 0.014)), mux, muy, muz, w*0.89, boardH*0.76, 0.008)
		m.glass.addOrientedBox(mtkmAdd(mapCenter, mtkmScale(muz, 0.021)), mux, muy, muz, w*0.90, boardH*0.78, 0.004)
		// Horizontal railway line schematic bars overlaid on route map.
		for line := 0; line < 3; line++ {
			lyOff := -0.09 + float64(line)*0.09
			barPos := mtkmAdd(mapCenter, mtkmAdd(mtkmScale(muy, lyOff), mtkmScale(muz, 0.019)))
			if line == 1 {
				m.enamel.addOrientedBox(barPos, mux, muy, muz, w*0.78, 0.016, 0.004)
			} else {
				m.screen.addOrientedBox(barPos, mux, muy, muz, w*0.72, 0.012, 0.004)
			}
		}
		// Downward illumination bar under lightbox overhang.
		m.sign.addBox(0, bodyTop+0.01, frontZ+0.03, w*0.84, 0.012, 0.035)
	}
}

// ============================================================================
// Style 3: Vintage Brass & Mahogany Railway/Cinema Mechanical Ticket Dispenser
// ============================================================================

func mtkmBuildVintage(m *mtkmMaterialSet, opts mtkmOptions, rng *mtkmRNG) {
	w, d, h := mtkmDefaultDimensions("vintage")
	segs := opts.Segments

	// Stepped molded mahogany plinth base with 4 cast-brass claw/bun feet.
	footH := 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w * 0.40)
			fz := sz * (d * 0.38)
			m.metal.addCylinder(mtkmVec3{fx, 0, fz}, mtkmVec3{fx, footH, fz}, 0.036, 0.028, segs/2, true, true)
		}
	}
	m.body.addBeveledBox(0, footH+0.045, 0, w*0.94, 0.09, d*0.92, 0.012)
	m.body.addBeveledBox(0, footH+0.115, 0, w*0.84, 0.055, d*0.82, 0.010)
	m.metal.addBox(0, footH+0.148, 0, w*0.80, 0.016, d*0.78)

	// Tapered mahogany pedestal column with inset crimson enamel panels & brass corner beadings.
	pedBot := footH + 0.156
	pedTop := 0.94
	pedH := pedTop - pedBot
	pedW := w * 0.68
	pedD := d * 0.66
	m.body.addBeveledBox(0, pedBot+pedH*0.5, 0, pedW, pedH, pedD, 0.014)

	// Inset crimson enamel decorative panels on all 4 sides of pedestal.
	m.enamel.addBox(0, pedBot+pedH*0.5, pedD*0.5+0.004, pedW*0.66, pedH*0.76, 0.012)
	m.enamel.addBox(0, pedBot+pedH*0.5, -pedD*0.5-0.004, pedW*0.66, pedH*0.76, 0.012)
	m.enamel.addBox(pedW*0.5+0.004, pedBot+pedH*0.5, 0, 0.012, pedH*0.76, pedD*0.64)
	m.enamel.addBox(-pedW*0.5-0.004, pedBot+pedH*0.5, 0, 0.012, pedH*0.76, pedD*0.64)

	// Burnished brass corner pilasters on pedestal.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (pedW*0.5 - 0.012)
			pz := sz * (pedD*0.5 - 0.012)
			m.metal.addCylinder(mtkmVec3{px, pedBot, pz}, mtkmVec3{px, pedTop, pz}, 0.015, 0.015, 10, true, true)
		}
	}

	// Molded cornice table shelf atop pedestal.
	m.body.addBeveledBox(0, pedTop+0.032, 0, w*0.92, 0.064, d*0.90, 0.012)
	m.metal.addBox(0, pedTop+0.068, 0, w*0.88, 0.014, d*0.86)

	// Cast-brass & crimson-enamel mechanical ticket dispenser head.
	headBot := pedTop + 0.075
	headH := 0.34
	headTop := headBot + headH
	headW := w * 0.72
	headD := d * 0.70
	headFrontZ := headD * 0.5

	m.enamel.addBeveledBox(0, headBot+headH*0.5, 0, headW, headH, headD, 0.014)
	// Decorative brass front face plate with corner rivets.
	m.metal.addBeveledBox(0, headBot+headH*0.5, headFrontZ+0.008, headW*0.84, headH*0.86, 0.018, 0.005)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			rx := sx * (headW * 0.36)
			ry := headBot + headH*0.5 + sy*(headH*0.36)
			m.metal.addCylinder(mtkmVec3{rx, ry, headFrontZ + 0.014}, mtkmVec3{rx, ry, headFrontZ + 0.024}, 0.009, 0.007, 8, true, true)
		}
	}

	// Illuminated brass-framed fare indicator dial window (upper front of dispenser head).
	dialY := headBot + headH*0.72
	m.bezel.addBox(0, dialY, headFrontZ+0.018, headW*0.54, 0.075, 0.014)
	m.screen.addBox(0, dialY, headFrontZ+0.024, headW*0.46, 0.055, 0.006)
	m.glass.addBox(0, dialY, headFrontZ+0.029, headW*0.48, 0.060, 0.004)

	// Horizontal brass ticket slot plate with protruding paper ticket strip.
	slotY := headBot + headH*0.42
	m.bezel.addBox(0, slotY, headFrontZ+0.020, headW*0.42, 0.032, 0.018)
	m.metal.addBox(0, slotY-0.012, headFrontZ+0.036, headW*0.38, 0.010, 0.036)
	// Paper ticket emerging from slot (seed-varied protrusion).
	protrude := 0.045 + rng.float64()*0.025
	m.accent.addBox(0, slotY-0.003, headFrontZ+0.026+protrude*0.5, 0.068, 0.004, protrude)

	// Circular coin drop escutcheon and ornate cast-iron/brass coin-return cup below.
	coinY := headBot + headH*0.18
	m.metal.addCylinder(mtkmVec3{-0.065, coinY + 0.015, headFrontZ + 0.014}, mtkmVec3{-0.065, coinY + 0.015, headFrontZ + 0.032}, 0.026, 0.024, segs/2, true, true)
	m.bezel.addBox(-0.065, coinY+0.015, headFrontZ+0.033, 0.007, 0.030, 0.005)
	// Ornate coin cup.
	m.bezel.addBox(0.055, coinY-0.005, headFrontZ+0.026, 0.088, 0.052, 0.044)
	m.metal.addTorusRing(mtkmVec3{0.055, coinY + 0.018, headFrontZ + 0.034}, mtkmVec3{0, 1, 0}, 0.034, 0.006, segs/2, 6)

	// Side-mounted mechanical brass crank lever with turned mahogany grip (seed-varied angle).
	crankX := headW*0.5 + 0.012
	crankY := headBot + headH*0.50
	crankZ := 0.0
	crankAngle := (-25.0 + rng.float64()*55.0) * math.Pi / 180.0
	m.metal.addCylinder(mtkmVec3{headW * 0.5, crankY, crankZ}, mtkmVec3{crankX + 0.042, crankY, crankZ}, 0.036, 0.030, segs/2, true, true)
	armLen := 0.16
	armEndY := crankY + math.Sin(crankAngle)*armLen
	armEndZ := crankZ + math.Cos(crankAngle)*armLen
	m.metal.addCylinder(
		mtkmVec3{crankX + 0.030, crankY, crankZ},
		mtkmVec3{crankX + 0.038, armEndY, armEndZ},
		0.014, 0.011, 10, true, true,
	)
	// Turned mahogany handle grip extending outward from crank arm end.
	m.body.addCylinder(
		mtkmVec3{crankX + 0.036, armEndY, armEndZ},
		mtkmVec3{crankX + 0.122, armEndY, armEndZ},
		0.016, 0.020, segs/2, true, true,
	)
	m.metal.addCylinder(
		mtkmVec3{crankX + 0.122, armEndY, armEndZ},
		mtkmVec3{crankX + 0.134, armEndY, armEndZ},
		0.016, 0.009, segs/2, true, true,
	)

	// Domed glass vitrine crown with visible internal brass ticket-roll spindle.
	if opts.Canopy {
		domeBaseY := headTop + 0.015
		domeR := math.Min(headW, headD) * 0.44
		domeH := h - domeBaseY - 0.06
		if domeH < 0.16 {
			domeH = 0.18
		}
		// Brass collar ring at dome base.
		m.metal.addCylinder(mtkmVec3{0, headTop, 0}, mtkmVec3{0, domeBaseY + 0.012, 0}, domeR+0.018, domeR+0.014, segs, true, true)
		m.metal.addTorusRing(mtkmVec3{0, domeBaseY + 0.012, 0}, mtkmVec3{0, 1, 0}, domeR+0.010, 0.010, segs, 8)

		// Internal brass ticket-roll spindle, wound paper ticket roll & guide roller.
		spindleY := domeBaseY + domeH*0.44
		// Two vertical brass cradle stanchions.
		for _, side := range []float64{-1, 1} {
			sx := side * 0.058
			m.metal.addCylinder(mtkmVec3{sx, domeBaseY, 0}, mtkmVec3{sx, spindleY + 0.01, 0}, 0.010, 0.008, 8, true, true)
		}
		// Horizontal spindle axle.
		m.metal.addCylinder(mtkmVec3{-0.072, spindleY, 0}, mtkmVec3{0.072, spindleY, 0}, 0.010, 0.010, 10, true, true)
		// Wound cream paper ticket roll.
		m.accent.addCylinder(mtkmVec3{-0.044, spindleY, 0}, mtkmVec3{0.044, spindleY, 0}, 0.074, 0.074, segs, true, true)
		// Brass side flanges on ticket roll.
		for _, side := range []float64{-1, 1} {
			m.metal.addCylinder(mtkmVec3{side * 0.044, spindleY, 0}, mtkmVec3{side * 0.050, spindleY, 0}, 0.078, 0.078, segs, true, true)
		}
		// Brass marquee badge plaque mounted inside front of dome base.
		m.sign.addBox(0, domeBaseY+0.032, domeR*0.62, 0.14, 0.036, 0.008)

		// Translucent glass dome bell.
		m.glass.addDome(mtkmVec3{0, domeBaseY + 0.010, 0}, domeR, domeH, segs, 10)
		// Ornate brass finial spire crowning the glass dome.
		finY := domeBaseY + 0.010 + domeH
		m.metal.addCylinder(mtkmVec3{0, finY - 0.008, 0}, mtkmVec3{0, finY + 0.020, 0}, 0.026, 0.012, segs/2, true, true)
		m.metal.addDome(mtkmVec3{0, finY + 0.020, 0}, 0.016, 0.032, segs/2, 6)
	}
}

// ============================================================================
// Geometry & Math Primitives (mtkm-prefixed)
// ============================================================================

type mtkmVec3 struct {
	x, y, z float64
}

func mtkmAdd(a, b mtkmVec3) mtkmVec3 {
	return mtkmVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mtkmSub(a, b mtkmVec3) mtkmVec3 {
	return mtkmVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mtkmScale(a mtkmVec3, s float64) mtkmVec3 {
	return mtkmVec3{a.x * s, a.y * s, a.z * s}
}

func mtkmCross(a, b mtkmVec3) mtkmVec3 {
	return mtkmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mtkmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtkmUnit(a mtkmVec3) mtkmVec3 {
	x, y, z := mtkmNormalize3(a.x, a.y, a.z)
	return mtkmVec3{x, y, z}
}

func mtkmOrthoBasis(axis mtkmVec3) (mtkmVec3, mtkmVec3, mtkmVec3) {
	w := mtkmUnit(axis)
	ref := mtkmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mtkmVec3{1, 0, 0}
	}
	u := mtkmUnit(mtkmCross(ref, w))
	v := mtkmUnit(mtkmCross(w, u))
	return u, v, w
}

type mtkmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtkmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtkmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtkmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtkmSubmesh) addQuad(a, b, c, d, n mtkmVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mtkmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mtkmVec3{cx, cy, cz}, mtkmVec3{1, 0, 0}, mtkmVec3{0, 1, 0}, mtkmVec3{0, 0, 1}, sx, sy, sz)
}

func (m *mtkmSubmesh) addOrientedBox(center, ux, uy, uz mtkmVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	ux = mtkmUnit(ux)
	uy = mtkmUnit(uy)
	uz = mtkmUnit(uz)
	hx := mtkmScale(ux, sx*0.5)
	hy := mtkmScale(uy, sy*0.5)
	hz := mtkmScale(uz, sz*0.5)

	pt := func(ax, ay, az float64) mtkmVec3 {
		return mtkmAdd(center, mtkmAdd(mtkmScale(hx, ax), mtkmAdd(mtkmScale(hy, ay), mtkmScale(hz, az))))
	}

	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, 0, 0, 1, 1)
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mtkmScale(uz, -1), 0, 0, 1, 1)
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mtkmScale(ux, -1), 0, 0, 1, 1)
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mtkmScale(uy, -1), 0, 0, 1, 1)
}

func (m *mtkmSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if bevel <= 0 || bevel*2.4 >= sx || bevel*2.4 >= sy || bevel*2.4 >= sz {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	m.addBox(cx, cy, cz, sx, sy-bevel*2, sz)
	m.addBox(cx, cy, cz, sx-bevel*2, sy, sz-bevel*2)
	m.addBox(cx, cy, cz, sx-bevel, sy-bevel, sz-bevel)
}

func (m *mtkmSubmesh) addCylinder(p0, p1 mtkmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mtkmSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mtkmOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtkmAdd(mtkmScale(u, ca), mtkmScale(v, sa))
		n := mtkmUnit(mtkmAdd(radial, mtkmScale(w, slope)))

		v0 := mtkmAdd(p0, mtkmScale(radial, r0))
		v1 := mtkmAdd(p1, mtkmScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mtkmScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mtkmAdd(p0, mtkmAdd(mtkmScale(u, ca*r0), mtkmScale(v, sa*r0)))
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
			pt := mtkmAdd(p1, mtkmAdd(mtkmScale(u, ca*r1), mtkmScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (m *mtkmSubmesh) addDome(center mtkmVec3, radius, height float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		cp := math.Cos(phi)
		sp := math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := center.x + radius*cp*ct
			py := center.y + height*sp
			pz := center.z + radius*cp*st
			nx := cp * ct / math.Max(radius, 1e-6)
			ny := sp / math.Max(height, 1e-6)
			nz := cp * st / math.Max(radius, 1e-6)
			if r == rings {
				nx, ny, nz = 0, 1, 0
			}
			grid[r][s] = m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func (m *mtkmSubmesh) addTorusRing(center, axis mtkmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	uAxis, vAxis, wAxis := mtkmOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		a := u * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := mtkmAdd(mtkmScale(uAxis, ca), mtkmScale(vAxis, sa))
		ringCenter := mtkmAdd(center, mtkmScale(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			b := v * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mtkmAdd(mtkmScale(radial, cb), mtkmScale(wAxis, sb))
			pt := mtkmAdd(ringCenter, mtkmScale(n, minorR))
			grid[i][j] = m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func mtkmComputeBounds(subs []*mtkmSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sm := range subs {
		for _, v := range sm.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

// mtkmRNG is a deterministic xorshift64* PRNG for reproducible prop variation.
type mtkmRNG struct {
	state uint64
}

func mtkmNewRNG(seed int64) *mtkmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtkmRNG{state: s}
}

func (r *mtkmRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtkmRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mtkmRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func mtkmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mtkmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshticketmachine-*.tmp")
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
