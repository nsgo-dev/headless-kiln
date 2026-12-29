package meshsi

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
	msgbDefaultStyle  = "victorian"
	msgbDefaultWidth  = 5.6
	msgbDefaultDepth  = 3.8
	msgbDefaultHeight = 6.2
	msgbDefaultLit    = false
	msgbDefaultSeed   = int64(1)
)

var MeshsignalsboxCommand = &clikit.Command{
	Name:    "meshsignalbox",
	Summary: "Generate procedural railway signal box and interlocking tower GLBs (victorian, industrial, alpine)",
	Define:  msgbDefine,
}

type msgbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type msgbResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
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

func msgbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msgbDefaultStyle, "signal box `style`: victorian, industrial, or alpine")
	fs.Float64Var(&width, "width", msgbDefaultWidth, "main cabin footprint width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", msgbDefaultDepth, "main cabin footprint depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", msgbDefaultHeight, "operating floor eave height in `metres` (> 0)")
	fs.BoolVar(&lit, "lit", msgbDefaultLit, "enable glowing warm interior cabin windows")
	fs.Int64Var(&seed, "seed", msgbDefaultSeed, "deterministic PRNG `seed` for lever positions and trim variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh signalbox takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh signalbox needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "victorian", "industrial", "alpine":
		default:
			return clikit.Usagef("-style must be victorian, industrial, or alpine, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := msgbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		doc, err := msgbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshsignalbox"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2gm x %.2gm x %.2gm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msgbPalette struct {
	masonryName  string
	masonryColor [3]float32
	masonryMetal float32
	masonryRough float32

	timberName  string
	timberColor [3]float32
	timberMetal float32
	timberRough float32

	trimName  string
	trimColor [3]float32
	trimMetal float32
	trimRough float32

	roofName  string
	roofColor [3]float32
	roofMetal float32
	roofRough float32

	metalName  string
	metalColor [3]float32
	metalMetal float32
	metalRough float32

	glassName     string
	glassColor    [4]float32
	glassEmissive [3]float32
	glassRough    float32
	glassBlend    bool

	accentName     string
	accentColor    [3]float32
	accentEmissive [3]float32
	accentMetal    float32
	accentRough    float32

	interiorName  string
	interiorColor [3]float32
	interiorMetal float32
	interiorRough float32
}

func msgbSelectPalette(style string, lit bool) msgbPalette {
	var p msgbPalette
	switch style {
	case "industrial":
		p = msgbPalette{
			masonryName:   "weathered_concrete",
			masonryColor:  [3]float32{0.52, 0.53, 0.51},
			masonryMetal:  0.02,
			masonryRough:  0.88,
			timberName:    "corrugated_steel",
			timberColor:   [3]float32{0.34, 0.38, 0.42},
			timberMetal:   0.62,
			timberRough:   0.52,
			trimName:      "structural_steel",
			trimColor:     [3]float32{0.18, 0.20, 0.23},
			trimMetal:     0.78,
			trimRough:     0.40,
			roofName:      "industrial_deck_roof",
			roofColor:     [3]float32{0.22, 0.23, 0.24},
			roofMetal:     0.25,
			roofRough:     0.76,
			metalName:     "galvanized_railing",
			metalColor:    [3]float32{0.62, 0.65, 0.68},
			metalMetal:    0.85,
			metalRough:    0.34,
			glassName:     "antiglare_window_glass",
			glassColor:    [4]float32{0.16, 0.26, 0.30, 0.56},
			glassEmissive: [3]float32{0.0, 0.0, 0.0},
			glassRough:    0.10,
			glassBlend:    true,
			accentName:    "safety_yellow_accent",
			accentColor:   [3]float32{0.92, 0.72, 0.10},
			accentMetal:   0.12,
			accentRough:   0.38,
			interiorName:  "control_room_interior",
			interiorColor: [3]float32{0.20, 0.22, 0.24},
			interiorMetal: 0.22,
			interiorRough: 0.66,
		}
		if lit {
			p.glassName = "lit_control_glass"
			p.glassColor = [4]float32{0.98, 0.84, 0.54, 0.94}
			p.glassEmissive = [3]float32{1.25, 0.92, 0.42}
			p.glassRough = 0.14
			p.glassBlend = false
			p.accentEmissive = [3]float32{0.45, 0.34, 0.08}
		}
	case "alpine":
		p = msgbPalette{
			masonryName:   "alpine_stone_plinth",
			masonryColor:  [3]float32{0.48, 0.47, 0.44},
			masonryMetal:  0.0,
			masonryRough:  0.90,
			timberName:    "alpine_chalet_timber",
			timberColor:   [3]float32{0.58, 0.38, 0.21},
			timberMetal:   0.0,
			timberRough:   0.72,
			trimName:      "dark_spruce_trim",
			trimColor:     [3]float32{0.26, 0.16, 0.10},
			trimMetal:     0.02,
			trimRough:     0.68,
			roofName:      "alpine_shingle_roof",
			roofColor:     [3]float32{0.24, 0.21, 0.19},
			roofMetal:     0.04,
			roofRough:     0.82,
			metalName:     "wrought_iron_hardware",
			metalColor:    [3]float32{0.18, 0.19, 0.21},
			metalMetal:    0.84,
			metalRough:    0.42,
			glassName:     "cabin_window_glass",
			glassColor:    [4]float32{0.42, 0.54, 0.60, 0.48},
			glassEmissive: [3]float32{0.0, 0.0, 0.0},
			glassRough:    0.12,
			glassBlend:    true,
			accentName:    "station_clock_enamel",
			accentColor:   [3]float32{0.94, 0.92, 0.86},
			accentMetal:   0.06,
			accentRough:   0.26,
			interiorName:  "timber_cabin_interior",
			interiorColor: [3]float32{0.34, 0.24, 0.16},
			interiorMetal: 0.04,
			interiorRough: 0.74,
		}
		if lit {
			p.glassName = "lit_alpine_glass"
			p.glassColor = [4]float32{1.0, 0.82, 0.46, 0.95}
			p.glassEmissive = [3]float32{1.40, 0.92, 0.34}
			p.glassRough = 0.14
			p.glassBlend = false
			p.accentEmissive = [3]float32{0.22, 0.20, 0.16}
		}
	default: // victorian
		p = msgbPalette{
			masonryName:   "victorian_red_brick",
			masonryColor:  [3]float32{0.58, 0.23, 0.17},
			masonryMetal:  0.0,
			masonryRough:  0.88,
			timberName:    "cream_painted_timber",
			timberColor:   [3]float32{0.89, 0.84, 0.72},
			timberMetal:   0.0,
			timberRough:   0.64,
			trimName:      "railway_brown_trim",
			trimColor:     [3]float32{0.34, 0.15, 0.12},
			trimMetal:     0.04,
			trimRough:     0.58,
			roofName:      "welsh_slate_roof",
			roofColor:     [3]float32{0.21, 0.23, 0.27},
			roofMetal:     0.06,
			roofRough:     0.74,
			metalName:     "cast_iron_fittings",
			metalColor:    [3]float32{0.20, 0.21, 0.22},
			metalMetal:    0.82,
			metalRough:    0.44,
			glassName:     "signalbox_window_glass",
			glassColor:    [4]float32{0.46, 0.58, 0.62, 0.44},
			glassEmissive: [3]float32{0.0, 0.0, 0.0},
			glassRough:    0.10,
			glassBlend:    true,
			accentName:    "signal_lever_red",
			accentColor:   [3]float32{0.78, 0.14, 0.12},
			accentMetal:   0.24,
			accentRough:   0.36,
			interiorName:  "operating_floor_oak",
			interiorColor: [3]float32{0.32, 0.22, 0.14},
			interiorMetal: 0.05,
			interiorRough: 0.72,
		}
		if lit {
			p.glassName = "lit_signalbox_glass"
			p.glassColor = [4]float32{1.0, 0.84, 0.48, 0.95}
			p.glassEmissive = [3]float32{1.35, 0.90, 0.36}
			p.glassRough = 0.14
			p.glassBlend = false
		}
	}
	return p
}

type msgbMaterialSet struct {
	masonry  *msgbSubmesh
	timber   *msgbSubmesh
	trim     *msgbSubmesh
	roof     *msgbSubmesh
	metal    *msgbSubmesh
	glass    *msgbSubmesh
	accent   *msgbSubmesh
	interior *msgbSubmesh
}

func msgbNewMaterialSet() *msgbMaterialSet {
	return &msgbMaterialSet{
		masonry:  &msgbSubmesh{},
		timber:   &msgbSubmesh{},
		trim:     &msgbSubmesh{},
		roof:     &msgbSubmesh{},
		metal:    &msgbSubmesh{},
		glass:    &msgbSubmesh{},
		accent:   &msgbSubmesh{},
		interior: &msgbSubmesh{},
	}
}

func (ms *msgbMaterialSet) all() []*msgbSubmesh {
	return []*msgbSubmesh{
		ms.masonry, ms.timber, ms.trim, ms.roof,
		ms.metal, ms.glass, ms.accent, ms.interior,
	}
}

// msgbBuildScene constructs the procedural railway signal box scene and metrics.
func msgbBuildScene(opts msgbOptions) (*scenemodel.Built, msgbResult, error) {
	rng := msgbNewRNG(opts.Seed)
	mats := msgbNewMaterialSet()

	switch opts.Style {
	case "victorian":
		msgbBuildVictorian(mats, opts, rng)
	case "industrial":
		msgbBuildIndustrial(mats, opts, rng)
	case "alpine":
		msgbBuildAlpine(mats, opts, rng)
	default:
		return nil, msgbResult{}, fmt.Errorf("gen mesh signalbox: unsupported style %q", opts.Style)
	}

	// Ground cleanly so the lowest vertex sits at y = 0.
	minY := math.Inf(1)
	for _, sm := range mats.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	if minY != 0 {
		for _, sm := range mats.all() {
			for i, v := range sm.positions {
				sm.positions[i] = math3d.Vec3{
					X: v.X,
					Y: float32(float64(v.Y) - minY),
					Z: v.Z,
				}
			}
		}
	}

	pal := msgbSelectPalette(opts.Style, opts.Lit)
	glassAlpha := render3d.AlphaOpaque
	if pal.glassBlend {
		glassAlpha = render3d.AlphaBlend
	}

	type matDef struct {
		sub *msgbSubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: mats.masonry,
			mat: scenemodel.Material{
				Name:      pal.masonryName,
				BaseColor: math3d.Vec4{X: pal.masonryColor[0], Y: pal.masonryColor[1], Z: pal.masonryColor[2], W: 1.0},
				Metallic:  pal.masonryMetal,
				Roughness: pal.masonryRough,
			},
		},
		{
			sub: mats.timber,
			mat: scenemodel.Material{
				Name:      pal.timberName,
				BaseColor: math3d.Vec4{X: pal.timberColor[0], Y: pal.timberColor[1], Z: pal.timberColor[2], W: 1.0},
				Metallic:  pal.timberMetal,
				Roughness: pal.timberRough,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      pal.trimName,
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1.0},
				Metallic:  pal.trimMetal,
				Roughness: pal.trimRough,
			},
		},
		{
			sub: mats.roof,
			mat: scenemodel.Material{
				Name:      pal.roofName,
				BaseColor: math3d.Vec4{X: pal.roofColor[0], Y: pal.roofColor[1], Z: pal.roofColor[2], W: 1.0},
				Metallic:  pal.roofMetal,
				Roughness: pal.roofRough,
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
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        pal.glassName,
				BaseColor:   math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: pal.glassColor[3]},
				Emissive:    math3d.Vec3{X: pal.glassEmissive[0], Y: pal.glassEmissive[1], Z: pal.glassEmissive[2]},
				Metallic:    0.05,
				Roughness:   pal.glassRough,
				AlphaMode:   glassAlpha,
				DoubleSided: true,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.accentEmissive[0], Y: pal.accentEmissive[1], Z: pal.accentEmissive[2]},
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.interior,
			mat: scenemodel.Material{
				Name:      pal.interiorName,
				BaseColor: math3d.Vec4{X: pal.interiorColor[0], Y: pal.interiorColor[1], Z: pal.interiorColor[2], W: 1.0},
				Metallic:  pal.interiorMetal,
				Roughness: pal.interiorRough,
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
				Indices:   authorwinding.FaceOutward(d.sub.positions, d.sub.normals, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("signalsbox")
	if err := root.AddChild(node); err != nil {
		return nil, msgbResult{}, fmt.Errorf("gen mesh signalbox: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"signalsbox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "signalsbox",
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

	res := msgbResult{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msgbCleanVec3(bMin),
		BoundsMax: msgbCleanVec3(bMax),
	}
	return built, res, nil
}

func msgbWriteGLB(outPath string, opts msgbOptions) (msgbResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return msgbResult{}, errors.New("gen mesh signalbox: output path is required")
	}

	built, res, err := msgbBuildScene(opts)
	if err != nil {
		return msgbResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msgbResult{}, fmt.Errorf("gen mesh signalbox: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msgbResult{}, fmt.Errorf("gen mesh signalbox: mkdir: %w", err)
	}
	if err := msgbWriteFileAtomic(outPath, glbBytes); err != nil {
		return msgbResult{}, fmt.Errorf("gen mesh signalbox: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Style 1: Victorian British Red-Brick & Cream-Timber Signal Box
// ============================================================================

func msgbBuildVictorian(m *msgbMaterialSet, opts msgbOptions, rng *msgbRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	floorY := h * 0.50
	upperH := h - floorY
	sillY := floorY + upperH*0.34
	eaveY := h
	winH := eaveY - sillY - upperH*0.08
	if winH < upperH*0.25 {
		winH = upperH * 0.25
	}
	winTopY := sillY + winH

	plinthH := math.Min(0.36, floorY*0.14)
	wallT := math.Min(0.24, math.Min(w, d)*0.07)
	postT := math.Min(0.18, math.Min(w, d)*0.05)

	// 1. Red-brick locking room base with stepped plinth, corner pilasters & belt course.
	m.masonry.addBox(0, plinthH*0.5, 0, w+0.18, plinthH, d+0.18)
	m.masonry.addBox(0, plinthH+(floorY-plinthH)*0.5, 0, w, floorY-plinthH, d)

	pilW := math.Min(0.32, w*0.08)
	pilD := math.Min(0.32, d*0.10)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (w*0.5 - pilW*0.35)
			pz := sz * (d*0.5 - pilD*0.35)
			m.masonry.addBox(px, plinthH+(floorY-plinthH)*0.5, pz, pilW, floorY-plinthH, pilD)
		}
	}
	// Decorative brick/stone stringcourse separating locking room and operating floor.
	courseH := math.Min(0.16, floorY*0.06)
	m.trim.addBox(0, floorY-courseH*0.5, 0, w+0.20, courseH, d+0.20)

	// Ground-floor locking-room recessed windows on track-facing (+Z) front.
	groundWinCount := msgbClampInt(int(math.Round(w/2.2)), 1, 3)
	gwW := math.Min(0.82, w/float64(groundWinCount+2))
	gwH := math.Min(0.95, (floorY-plinthH)*0.44)
	gwY := plinthH + (floorY-plinthH)*0.54
	for i := 0; i < groundWinCount; i++ {
		frac := (float64(i) + 0.5) / float64(groundWinCount)
		wx := (frac - 0.5) * (w - pilW*2.2)
		wz := d*0.5 + 0.02
		m.trim.addBox(wx, gwY, wz, gwW+0.12, gwH+0.12, 0.08)
		m.trim.addBox(wx, gwY-gwH*0.5-0.06, wz+0.03, gwW+0.20, 0.08, 0.14)
		m.glass.addBox(wx, gwY, wz+0.025, gwW-0.06, gwH-0.06, 0.03)
		// Cross muntins.
		m.trim.addBox(wx, gwY, wz+0.04, 0.04, gwH-0.04, 0.04)
		m.trim.addBox(wx, gwY, wz+0.04, gwW-0.04, 0.04, 0.04)
	}

	// Ground-floor locking room service door on +X end.
	gDoorW := math.Min(0.92, d*0.34)
	gDoorH := math.Min(2.05, floorY-plinthH-0.24)
	if gDoorH > 0.6 {
		dx := w*0.5 + 0.02
		dy := plinthH + gDoorH*0.5
		m.trim.addBox(dx, dy, 0, 0.08, gDoorH+0.10, gDoorW+0.12)
		m.timber.addBox(dx+0.02, dy, 0, 0.05, gDoorH, gDoorW)
		m.metal.addBox(dx+0.06, dy-0.05, gDoorW*0.32, 0.05, 0.14, 0.04)
	}

	// 2. Upper operating floor: cream-painted shiplap wainscoting apron.
	apronH := sillY - floorY
	m.timber.addBox(0, floorY+apronH*0.5, 0, w+0.04, apronH, d+0.04)
	// Horizontal weatherboard relief strips along apron.
	boards := 4
	for i := 0; i < boards; i++ {
		by := floorY + (float64(i)+0.5)*apronH/float64(boards)
		m.timber.addBox(0, by, 0, w+0.09, apronH/float64(boards)*0.32, d+0.09)
	}
	// Sill ledge & fascia transom.
	m.trim.addBox(0, sillY, 0, w+0.22, 0.10, d+0.22)
	m.trim.addBox(0, eaveY-upperH*0.04, 0, w+0.18, upperH*0.10, d+0.18)

	// Corner timber posts & solid back wall flanking.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.trim.addBox(sx*(w*0.5-postT*0.4), (sillY+eaveY)*0.5, sz*(d*0.5-postT*0.4), postT, eaveY-sillY, postT)
		}
	}
	// Solid rear upper wall (-Z) so the interior reads cleanly from the track side.
	m.timber.addBox(0, (sillY+eaveY)*0.5, -d*0.5+wallT*0.5, w-postT, eaveY-sillY, wallT)

	// 3. Panoramic wraparound multi-pane windows on +Z front and +X/-X ends.
	frontBays := msgbClampInt(int(math.Round(w/1.05)), 3, 7)
	msgbAddWindowBandZ(m, 0, sillY, winTopY, d*0.5-0.04, w-postT*1.6, frontBays, 3)

	sideBays := msgbClampInt(int(math.Round(d/1.15)), 2, 5)
	msgbAddWindowBandX(m, w*0.5-0.04, sillY, winTopY, 0, d-postT*1.6, sideBays, 3)

	// Left (-X) end has upper entrance door toward rear (-Z) and window toward front (+Z).
	uDoorW := math.Min(0.95, d*0.32)
	uDoorH := math.Min(2.05, eaveY-floorY-0.25)
	doorZ := -d*0.5 + postT + uDoorW*0.55
	doorX := -w*0.5 - 0.01
	m.trim.addBox(doorX, floorY+uDoorH*0.5, doorZ, 0.10, uDoorH+0.08, uDoorW+0.12)
	m.timber.addBox(doorX-0.02, floorY+uDoorH*0.5, doorZ, 0.06, uDoorH, uDoorW)
	m.glass.addBox(doorX-0.04, floorY+uDoorH*0.66, doorZ, 0.04, uDoorH*0.36, uDoorW*0.62)
	m.metal.addBox(doorX-0.06, floorY+uDoorH*0.48, doorZ+uDoorW*0.32, 0.05, 0.14, 0.04)

	remSpan := (d*0.5 - postT*0.8) - (doorZ + uDoorW*0.65)
	if remSpan > 0.45 {
		winCZ := (doorZ + uDoorW*0.65 + d*0.5 - postT*0.8) * 0.5
		msgbAddWindowBandX(m, -w*0.5+0.04, sillY, winTopY, winCZ, remSpan, msgbClampInt(int(math.Round(remSpan/1.0)), 1, 3), 3)
	}

	// Signal box nameboard mounted on the track-facing (+Z) front fascia.
	boardW := math.Min(w*0.62, 3.2)
	boardH := math.Min(0.36, upperH*0.14)
	m.trim.addBox(0, eaveY-boardH*0.35, d*0.5+0.12, boardW+0.12, boardH+0.08, 0.06)
	m.accent.addBox(0, eaveY-boardH*0.35, d*0.5+0.15, boardW, boardH, 0.04)

	// 4. Interior operating floor, signal lever frame & row of painted levers.
	m.interior.addBox(0, floorY+0.06, 0, w-wallT*1.6, 0.12, d-wallT*1.6)
	m.interior.addBox(0, (sillY+eaveY)*0.5, -d*0.5+wallT+0.04, w-wallT*2, eaveY-sillY-0.1, 0.08)

	frameW := w * 0.68
	frameZ := d * 0.12
	quadY := floorY + 0.48
	// Cast-iron quadrant bed & rear timber block-instrument shelf.
	m.interior.addBox(0, floorY+0.26, frameZ, frameW, 0.44, 0.42)
	m.metal.addBox(0, quadY, frameZ, frameW+0.08, 0.08, 0.46)
	m.interior.addBox(0, floorY+0.88, -d*0.5+wallT+0.32, frameW*0.85, 0.10, 0.44)

	leverCount := msgbClampInt(int(math.Round(frameW/0.30)), 6, 16)
	for i := 0; i < leverCount; i++ {
		t := (float64(i) + 0.5) / float64(leverCount)
		lx := (t - 0.5) * (frameW - 0.24)
		// Deterministic pulled-forward or normal lever angle.
		tilt := -0.26
		if rng.float64() > 0.55 {
			tilt = 0.28 + (rng.float64()-0.5)*0.08
		}
		leverLen := math.Min(1.05, upperH*0.38)
		p0 := msgbVec3{lx, quadY, frameZ}
		p1 := msgbVec3{lx, quadY + math.Cos(tilt)*leverLen, frameZ + math.Sin(tilt)*leverLen}
		pMid := msgbLerp(p0, p1, 0.72)
		m.metal.addCylinder(p0, pMid, 0.022, 0.020, 6, true, true)
		m.accent.addCylinder(pMid, p1, 0.028, 0.024, 6, true, true)
	}

	// 5. Exterior wooden staircase & landing porch on the -X end.
	porchW := math.Min(1.25, w*0.28)
	porchD := math.Min(1.35, d*0.46)
	porchX := -w*0.5 - porchW*0.5
	porchZ := doorZ
	m.timber.addBox(porchX, floorY-0.08, porchZ, porchW, 0.16, porchD)

	// Porch support posts & knee braces down to ground.
	for _, sz := range []float64{-1, 1} {
		px := -w*0.5 - porchW + 0.09
		pz := porchZ + sz*(porchD*0.5-0.09)
		m.trim.addBox(px, floorY*0.5, pz, 0.14, floorY, 0.14)
		// Diagonal knee brace from wall to porch underside.
		m.trim.addCylinder(
			msgbVec3{-w * 0.5, floorY - 0.65, pz},
			msgbVec3{px, floorY - 0.12, pz},
			0.05, 0.05, 6, true, true,
		)
	}
	// Porch railing (back edge and outer -X edge; +Z edge opens onto stairs).
	railH := math.Min(1.0, upperH*0.36)
	m.trim.addBox(porchX, floorY+railH, porchZ-porchD*0.5+0.05, porchW, 0.07, 0.07)
	m.trim.addBox(-w*0.5-porchW+0.05, floorY+railH, porchZ, 0.07, 0.07, porchD)
	for i := 0; i <= 4; i++ {
		f := float64(i) / 4.0
		bx := -w*0.5 - f*porchW
		m.trim.addBox(bx, floorY+railH*0.5, porchZ-porchD*0.5+0.05, 0.05, railH, 0.05)
		bz := porchZ - porchD*0.5 + f*porchD
		m.trim.addBox(-w*0.5-porchW+0.05, floorY+railH*0.5, bz, 0.05, railH, 0.05)
	}

	// Descending stair flight running toward +Z alongside the -X wall.
	stairStartZ := porchZ + porchD*0.5
	stairRun := math.Max(1.6, floorY*0.92)
	stairEndZ := stairStartZ + stairRun
	stairW := porchW * 0.86
	stairX := porchX
	steps := msgbClampInt(int(math.Round(floorY/0.22)), 6, 18)
	stepRise := floorY / float64(steps)
	stepRun := stairRun / float64(steps)

	// Dual diagonal stair stringers.
	for _, sx := range []float64{-1, 1} {
		strX := stairX + sx*(stairW*0.5-0.04)
		m.trim.addBeam(
			msgbVec3{strX, floorY - 0.08, stairStartZ},
			msgbVec3{strX, 0.06, stairEndZ},
			0.07, 0.22,
		)
	}
	// Individual wooden treads.
	for i := 0; i < steps; i++ {
		ty := floorY - (float64(i)+0.5)*stepRise
		tz := stairStartZ + (float64(i)+0.5)*stepRun
		m.timber.addBox(stairX, ty, tz, stairW, 0.05, stepRun*1.08)
	}
	// Outer stair handrail & balusters.
	outerX := stairX - stairW*0.5 + 0.04
	m.trim.addBeam(
		msgbVec3{outerX, floorY + railH, stairStartZ},
		msgbVec3{outerX, railH, stairEndZ},
		0.07, 0.07,
	)
	for i := 0; i <= 5; i++ {
		f := float64(i) / 5.0
		bz := stairStartZ + f*stairRun
		by := floorY*(1-f) + railH*0.5
		m.trim.addBox(outerX, by, bz, 0.05, railH, 0.05)
	}

	// 6. Steep Welsh slate hip roof, ridge cap, ornate finials & red-brick stove chimney.
	overhang := math.Min(0.45, math.Min(w, d)*0.14)
	roofW := w + overhang*2
	roofD := d + overhang*2
	roofH := math.Min(2.4, math.Max(1.2, d*0.54))
	ridgeHalfX := math.Max(0.25, (roofW-roofD)*0.5)

	// Eaves soffit box.
	m.trim.addBox(0, eaveY+0.04, 0, roofW, 0.10, roofD)
	// Four-slope hip roof.
	msgbAddHipRoof(m.roof, 0, eaveY+0.09, 0, roofW, roofD, roofH, ridgeHalfX)
	// Ridge cap beam.
	m.trim.addBox(0, eaveY+0.09+roofH+0.03, 0, ridgeHalfX*2+0.14, 0.10, 0.14)

	// Ornate Victorian finials at both ridge ends.
	finialBaseY := eaveY + 0.09 + roofH + 0.06
	for _, sx := range []float64{-1, 1} {
		fx := sx * ridgeHalfX
		m.metal.addCylinder(msgbVec3{fx, finialBaseY, 0}, msgbVec3{fx, finialBaseY + 0.56, 0}, 0.045, 0.015, 8, true, true)
		m.metal.addCylinder(msgbVec3{fx, finialBaseY + 0.14, 0}, msgbVec3{fx, finialBaseY + 0.26, 0}, 0.085, 0.085, 8, true, true)
		m.trim.addBox(fx, finialBaseY+0.34, 0, 0.16, 0.04, 0.04)
	}

	// Brick stove chimney rising up the rear (+X, -Z) corner above the roof.
	chimW := math.Min(0.62, w*0.14)
	chimD := math.Min(0.56, d*0.16)
	chimX := w*0.5 - chimW*0.55
	chimZ := -d*0.5 - chimD*0.28
	chimTopY := eaveY + roofH + 0.72
	m.masonry.addBox(chimX, chimTopY*0.5, chimZ, chimW, chimTopY, chimD)
	// Corbelled brick crown & clay chimney pot.
	m.masonry.addBox(chimX, chimTopY+0.08, chimZ, chimW+0.14, 0.16, chimD+0.14)
	m.trim.addCylinder(
		msgbVec3{chimX, chimTopY + 0.16, chimZ},
		msgbVec3{chimX, chimTopY + 0.54, chimZ},
		chimW*0.26, chimW*0.22, 10, true, true,
	)
}

// ============================================================================
// Style 2: Modern Industrial Concrete-and-Steel Interlocking Tower
// ============================================================================

func msgbBuildIndustrial(m *msgbMaterialSet, opts msgbOptions, rng *msgbRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	floorY := h * 0.56
	cabinH := h - floorY
	sillY := floorY + cabinH*0.32
	eaveY := h

	// 1. Concrete foundation pad & tapered central support pedestal with corner piers.
	shaftW := w * 0.68
	shaftD := d * 0.66
	padH := math.Min(0.36, floorY*0.12)
	m.masonry.addBox(0, padH*0.5, 0, shaftW+0.42, padH, shaftD+0.42)
	m.masonry.addBox(0, padH+(floorY-padH)*0.5, 0, shaftW, floorY-padH, shaftD)

	// Four concrete corner buttress piers & mid-height tie beam.
	pierT := math.Min(0.34, shaftW*0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.masonry.addBox(sx*(shaftW*0.5), padH+(floorY-padH)*0.5, sz*(shaftD*0.5), pierT, floorY-padH, pierT)
		}
	}
	m.masonry.addBox(0, floorY*0.52, 0, shaftW+0.26, 0.18, shaftD+0.26)

	// Recessed heavy steel utility door & conduit pipes on concrete pedestal.
	doorW := math.Min(0.92, shaftW*0.30)
	doorH := math.Min(2.05, floorY-padH-0.25)
	if doorH > 0.6 {
		m.trim.addBox(0, padH+doorH*0.5, shaftD*0.5+0.03, doorW+0.12, doorH+0.10, 0.08)
		m.metal.addBox(0, padH+doorH*0.5, shaftD*0.5+0.05, doorW, doorH, 0.05)
	}
	for i := 0; i < 2; i++ {
		px := shaftW*0.5 + 0.16
		pz := -shaftD*0.22 + float64(i)*0.18
		m.metal.addCylinder(msgbVec3{px, padH, pz}, msgbVec3{px, floorY, pz}, 0.04, 0.04, 8, true, true)
	}

	// 2. Cantilevered concrete slab & steel catwalk wrapping around operating floor.
	catW := w + 1.35
	catD := d + 1.35
	slabH := math.Min(0.28, floorY*0.10)
	m.masonry.addBox(0, floorY-slabH*0.5, 0, w+0.20, slabH, d+0.20)
	m.trim.addBox(0, floorY-0.06, 0, catW, 0.12, catD)
	// Safety-yellow edge stripe around the cantilevered catwalk.
	m.accent.addBox(0, floorY-0.06, 0, catW+0.03, 0.05, catD+0.03)

	// Angled structural steel I-beam brackets supporting the cantilever from the shaft.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-0.7, 0.0, 0.7} {
			m.trim.addBeam(
				msgbVec3{sx * (shaftW * 0.5), floorY - 0.95, sz * (shaftD * 0.45)},
				msgbVec3{sx * (catW * 0.48), floorY - 0.12, sz * (catD * 0.45)},
				0.10, 0.14,
			)
		}
	}
	for _, sz := range []float64{-1, 1} {
		for _, sx := range []float64{-0.6, 0.6} {
			m.trim.addBeam(
				msgbVec3{sx * (shaftW * 0.45), floorY - 0.95, sz * (shaftD * 0.5)},
				msgbVec3{sx * (catW * 0.45), floorY - 0.12, sz * (catD * 0.48)},
				0.10, 0.14,
			)
		}
	}

	// Galvanized steel perimeter safety railings around catwalk.
	railH := math.Min(1.08, cabinH*0.42)
	msgbAddCatwalkRailings(m.metal, catW-0.08, catD-0.08, floorY, railH)

	// Exterior caged steel access ladder climbing the -X face of the pedestal.
	ladX := -shaftW*0.5 - 0.18
	ladZ := 0.0
	ladW := 0.46
	for _, sz := range []float64{-1, 1} {
		m.metal.addCylinder(
			msgbVec3{ladX, 0.0, ladZ + sz*ladW*0.5},
			msgbVec3{ladX, floorY + railH*0.85, ladZ + sz*ladW*0.5},
			0.026, 0.026, 6, true, true,
		)
	}
	rungs := msgbClampInt(int(math.Round(floorY/0.32)), 6, 20)
	for i := 1; i <= rungs; i++ {
		ry := float64(i) * (floorY / float64(rungs))
		m.metal.addCylinder(
			msgbVec3{ladX, ry, ladZ - ladW*0.5},
			msgbVec3{ladX, ry, ladZ + ladW*0.5},
			0.016, 0.016, 6, true, true,
		)
	}
	// Safety hoops on the upper half of the ladder.
	for ry := floorY * 0.45; ry < floorY-0.1; ry += 0.72 {
		m.metal.addBox(ladX-0.28, ry, ladZ, 0.54, 0.04, 0.04)
		m.metal.addBox(ladX-0.52, ry, ladZ, 0.04, 0.04, ladW+0.26)
	}

	// 3. Operating cabin with corrugated steel lower apron & outward-canting anti-glare windows.
	apronH := sillY - floorY
	m.timber.addBox(0, floorY+apronH*0.5, 0, w, apronH, d)
	// Vertical corrugated steel rib accents.
	ribs := msgbClampInt(int(math.Round(w/0.45)), 6, 16)
	for i := 0; i < ribs; i++ {
		rx := ((float64(i)+0.5)/float64(ribs) - 0.5) * (w - 0.25)
		m.trim.addBox(rx, floorY+apronH*0.5, d*0.5+0.02, 0.04, apronH-0.06, 0.04)
		m.trim.addBox(rx, floorY+apronH*0.5, -d*0.5-0.02, 0.04, apronH-0.06, 0.04)
	}

	// Outward-canting anti-glare panoramic windows (top flares outward by cantOut).
	winH := eaveY - sillY
	cantOut := math.Min(0.32, winH*0.20)
	topW := w + cantOut*2
	topD := d + cantOut*2

	// Angled window panes on all 4 sides (tapered frustum shell).
	b0 := msgbVec3{-w * 0.5, sillY, d * 0.5}
	b1 := msgbVec3{w * 0.5, sillY, d * 0.5}
	b2 := msgbVec3{w * 0.5, sillY, -d * 0.5}
	b3 := msgbVec3{-w * 0.5, sillY, -d * 0.5}
	t0 := msgbVec3{-topW * 0.5, eaveY, topD * 0.5}
	t1 := msgbVec3{topW * 0.5, eaveY, topD * 0.5}
	t2 := msgbVec3{topW * 0.5, eaveY, -topD * 0.5}
	t3 := msgbVec3{-topW * 0.5, eaveY, -topD * 0.5}

	// Glass shell slightly inset from mullions.
	m.glass.addQuad(b0, b1, t1, t0, 1.0)
	m.glass.addQuad(b1, b2, t2, t1, 1.0)
	m.glass.addQuad(b2, b3, t3, t2, 1.0)
	m.glass.addQuad(b3, b0, t0, t3, 1.0)

	// Sloped corner structural mullions & intermediate window mullions.
	m.trim.addBeam(b0, t0, 0.14, 0.14)
	m.trim.addBeam(b1, t1, 0.14, 0.14)
	m.trim.addBeam(b2, t2, 0.14, 0.14)
	m.trim.addBeam(b3, t3, 0.14, 0.14)

	frontCols := msgbClampInt(int(math.Round(w/1.25)), 2, 6)
	for i := 1; i < frontCols; i++ {
		f := float64(i) / float64(frontCols)
		m.trim.addBeam(msgbLerp(b0, b1, f), msgbLerp(t0, t1, f), 0.08, 0.08)
		m.trim.addBeam(msgbLerp(b3, b2, f), msgbLerp(t3, t2, f), 0.08, 0.08)
	}
	sideCols := msgbClampInt(int(math.Round(d/1.30)), 2, 4)
	for i := 1; i < sideCols; i++ {
		f := float64(i) / float64(sideCols)
		m.trim.addBeam(msgbLerp(b1, b2, f), msgbLerp(t1, t2, f), 0.08, 0.08)
		m.trim.addBeam(msgbLerp(b0, b3, f), msgbLerp(t0, t3, f), 0.08, 0.08)
	}

	// Interior control console desk & illuminated switch panel visible inside.
	m.interior.addBox(0, floorY+0.06, 0, w-0.30, 0.12, d-0.30)
	consoleW := w * 0.66
	m.interior.addBox(0, floorY+0.55, d*0.14, consoleW, 0.82, 0.56)
	m.accent.addRotBox(0, floorY+1.02, d*0.18, consoleW*0.86, 0.10, 0.34, 0.35, 0, 0)

	// 4. Flat overhanging sun-visor roof, HVAC housing, rooftop radio mast & floodlights.
	roofW := topW + 0.64
	roofD := topD + 0.64
	roofT := 0.24
	m.roof.addBox(0, eaveY+roofT*0.5, 0, roofW, roofT, roofD)
	// Roof parapet coping rim.
	parapetY := eaveY + roofT + 0.09
	m.trim.addBox(0, parapetY, roofD*0.5-0.06, roofW, 0.18, 0.12)
	m.trim.addBox(0, parapetY, -roofD*0.5+0.06, roofW, 0.18, 0.12)
	m.trim.addBox(roofW*0.5-0.06, parapetY, 0, 0.12, 0.18, roofD)
	m.trim.addBox(-roofW*0.5+0.06, parapetY, 0, 0.12, 0.18, roofD)

	roofTopY := eaveY + roofT
	// Rooftop HVAC equipment box.
	hvacW := math.Min(1.25, w*0.26)
	hvacD := math.Min(0.95, d*0.28)
	m.metal.addBox(-w*0.24, roofTopY+0.34, -d*0.16, hvacW, 0.68, hvacD)
	m.trim.addBox(-w*0.24, roofTopY+0.36, -d*0.16+hvacD*0.5+0.02, hvacW*0.72, 0.42, 0.04)

	// Tall rooftop radio & microwave communications mast with crossbars & warning beacon.
	mastX := w * 0.24
	mastZ := -d * 0.14
	mastH := math.Min(3.4, math.Max(1.8, h*0.42))
	m.metal.addBox(mastX, roofTopY+0.08, mastZ, 0.56, 0.16, 0.56)
	m.metal.addCylinder(
		msgbVec3{mastX, roofTopY + 0.14, mastZ},
		msgbVec3{mastX, roofTopY + mastH, mastZ},
		0.07, 0.028, 10, true, true,
	)
	// Antenna crossbars & microwave drum.
	for i := 0; i < 3; i++ {
		cy := roofTopY + mastH*(0.48+float64(i)*0.18)
		ang := (float64(i) + rng.float64()*0.3) * 1.1
		span := 0.58 - float64(i)*0.12
		dx := math.Cos(ang) * span
		dz := math.Sin(ang) * span
		m.metal.addCylinder(msgbVec3{mastX - dx, cy, mastZ - dz}, msgbVec3{mastX + dx, cy, mastZ + dz}, 0.02, 0.02, 6, true, true)
	}
	m.metal.addCylinder(
		msgbVec3{mastX, roofTopY + mastH*0.64, mastZ + 0.06},
		msgbVec3{mastX, roofTopY + mastH*0.64, mastZ + 0.30},
		0.22, 0.20, 12, true, true,
	)
	// Top warning beacon.
	m.accent.addCylinder(
		msgbVec3{mastX, roofTopY + mastH, mastZ},
		msgbVec3{mastX, roofTopY + mastH + 0.18, mastZ},
		0.06, 0.04, 8, true, true,
	)

	// Corner railyard floodlight stanchions on the track-facing (+Z) roof corners.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (roofW*0.5 - 0.36)
		fz := roofD*0.5 - 0.34
		m.metal.addCylinder(msgbVec3{fx, roofTopY, fz}, msgbVec3{fx, roofTopY + 0.82, fz}, 0.04, 0.035, 8, true, true)
		m.metal.addBox(fx, roofTopY+0.82, fz, 0.62, 0.06, 0.06)
		for _, lx := range []float64{-0.20, 0.20} {
			m.trim.addRotBox(fx+lx, roofTopY+0.92, fz+0.04, 0.24, 0.18, 0.16, 0.28, 0, 0)
			m.accent.addRotBox(fx+lx, roofTopY+0.90, fz+0.12, 0.20, 0.14, 0.04, 0.28, 0, 0)
		}
	}
}

// ============================================================================
// Style 3: Alpine Timber Mountain Station Switch Cabin
// ============================================================================

func msgbBuildAlpine(m *msgbMaterialSet, opts msgbOptions, rng *msgbRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	floorY := h * 0.44
	upperH := h - floorY
	sillY := floorY + upperH*0.32
	eaveY := h
	winTopY := eaveY - upperH*0.10
	postT := math.Min(0.18, math.Min(w, d)*0.05)

	// 1. Dressed alpine stone plinth with stepped footing & stone corner quoins.
	footH := math.Min(0.32, floorY*0.15)
	m.masonry.addBox(0, footH*0.5, 0, w+0.24, footH, d+0.24)
	m.masonry.addBox(0, footH+(floorY-footH)*0.5, 0, w+0.06, floorY-footH, d+0.06)

	// Stone corner quoins & stone cap ledge.
	quoinW := math.Min(0.34, w*0.09)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.masonry.addBox(sx*(w*0.5-quoinW*0.25), footH+(floorY-footH)*0.5, sz*(d*0.5-quoinW*0.25), quoinW, floorY-footH, quoinW)
		}
	}
	m.masonry.addBox(0, floorY-0.07, 0, w+0.22, 0.14, d+0.22)

	// Recessed stone cellar door on front (+Z) plinth.
	cDoorW := math.Min(0.95, w*0.24)
	cDoorH := math.Min(1.75, floorY-footH-0.25)
	if cDoorH > 0.6 {
		m.trim.addBox(-w*0.18, footH+cDoorH*0.5, d*0.5+0.05, cDoorW+0.14, cDoorH+0.10, 0.08)
		m.timber.addBox(-w*0.18, footH+cDoorH*0.5, d*0.5+0.07, cDoorW, cDoorH, 0.05)
		m.metal.addBox(-w*0.18+cDoorW*0.32, footH+cDoorH*0.48, d*0.5+0.11, 0.05, 0.14, 0.04)
	}

	// 2. Timber chalet upper operating floor with notched log corners & chalet windows.
	apronH := sillY - floorY
	m.timber.addBox(0, floorY+apronH*0.5, 0, w, apronH, d)
	// Projecting corner log tails at horizontal log courses.
	courses := 5
	for i := 0; i < courses; i++ {
		ly := floorY + (float64(i)+0.5)*apronH/float64(courses)
		m.timber.addBox(0, ly, d*0.5-0.08, w+0.28, apronH/float64(courses)*0.55, 0.14)
		m.timber.addBox(0, ly, -d*0.5+0.08, w+0.28, apronH/float64(courses)*0.55, 0.14)
		m.timber.addBox(w*0.5-0.08, ly, 0, 0.14, apronH/float64(courses)*0.55, d+0.28)
		m.timber.addBox(-w*0.5+0.08, ly, 0, 0.14, apronH/float64(courses)*0.55, d+0.28)
	}

	// Dark spruce corner posts & solid rear wall.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.trim.addBox(sx*(w*0.5-postT*0.4), (sillY+eaveY)*0.5, sz*(d*0.5-postT*0.4), postT, eaveY-sillY, postT)
		}
	}
	m.timber.addBox(0, (sillY+eaveY)*0.5, -d*0.5+0.10, w-postT, eaveY-sillY, 0.20)
	m.trim.addBox(0, sillY, 0, w+0.18, 0.10, d+0.18)
	m.trim.addBox(0, eaveY-0.06, 0, w+0.18, 0.12, d+0.18)

	// Multi-pane chalet windows on +Z front and +X/-X sides + decorative wooden shutters.
	frontBays := msgbClampInt(int(math.Round(w/1.15)), 3, 6)
	msgbAddWindowBandZ(m, 0, sillY, winTopY, d*0.5-0.04, w-postT*1.6, frontBays, 2)
	sideBays := msgbClampInt(int(math.Round(d/1.25)), 2, 4)
	msgbAddWindowBandX(m, w*0.5-0.04, sillY, winTopY, 0, d-postT*1.6, sideBays, 2)
	msgbAddWindowBandX(m, -w*0.5+0.04, sillY, winTopY, 0, d-postT*1.6, sideBays, 2)

	// Flanking alpine shutters at the front corners.
	shutterH := winTopY - sillY
	for _, sx := range []float64{-1, 1} {
		m.trim.addBox(sx*(w*0.5-0.28), (sillY+winTopY)*0.5, d*0.5+0.04, 0.30, shutterH, 0.05)
		m.accent.addBox(sx*(w*0.5-0.28), (sillY+winTopY)*0.5, d*0.5+0.06, 0.16, shutterH*0.55, 0.03)
	}

	// Interior floor & alpine mechanical switch levers visible inside.
	m.interior.addBox(0, floorY+0.06, 0, w-0.30, 0.12, d-0.30)
	frameW := w * 0.60
	quadY := floorY + 0.46
	m.interior.addBox(0, floorY+0.24, d*0.10, frameW, 0.42, 0.36)
	leverCount := msgbClampInt(int(math.Round(frameW/0.34)), 5, 12)
	for i := 0; i < leverCount; i++ {
		t := (float64(i) + 0.5) / float64(leverCount)
		lx := (t - 0.5) * (frameW - 0.22)
		tilt := -0.22
		if rng.float64() > 0.5 {
			tilt = 0.24
		}
		lLen := math.Min(0.95, upperH*0.36)
		p0 := msgbVec3{lx, quadY, d * 0.10}
		p1 := msgbVec3{lx, quadY + math.Cos(tilt)*lLen, d*0.10 + math.Sin(tilt)*lLen}
		m.metal.addCylinder(p0, p1, 0.022, 0.018, 6, true, true)
	}

	// 3. Cantilevered alpine timber balcony, carved corbels, railing & side stairs.
	balcD := math.Min(1.05, d*0.34)
	balcW := w + 0.40
	balcZ := d*0.5 + balcD*0.5
	m.timber.addBox(0, floorY-0.06, balcZ, balcW, 0.14, balcD)

	// Carved diagonal timber corbel brackets under balcony.
	corbels := msgbClampInt(int(math.Round(balcW/1.35)), 3, 6)
	for i := 0; i < corbels; i++ {
		cx := ((float64(i)+0.5)/float64(corbels) - 0.5) * (w - 0.4)
		m.trim.addBeam(
			msgbVec3{cx, floorY - 0.68, d * 0.5},
			msgbVec3{cx, floorY - 0.10, d*0.5 + balcD - 0.10},
			0.11, 0.13,
		)
	}

	// Balcony railing along front (+Z) and right (+X) ends; left (-X) connects to side stairs.
	railH := math.Min(0.98, upperH*0.36)
	frontRailZ := d*0.5 + balcD - 0.06
	m.trim.addBox(0, floorY+railH, frontRailZ, balcW, 0.08, 0.08)
	m.trim.addBox(0, floorY+0.12, frontRailZ, balcW, 0.06, 0.06)
	m.trim.addBox(balcW*0.5-0.06, floorY+railH, balcZ, 0.08, 0.08, balcD)
	balusters := msgbClampInt(int(math.Round(balcW/0.28)), 8, 24)
	for i := 0; i <= balusters; i++ {
		bx := (float64(i)/float64(balusters) - 0.5) * (balcW - 0.12)
		m.trim.addBox(bx, floorY+railH*0.5, frontRailZ, 0.06, railH, 0.04)
	}
	for i := 0; i <= 4; i++ {
		bz := d*0.5 + float64(i)/4.0*balcD
		m.trim.addBox(balcW*0.5-0.06, floorY+railH*0.5, bz, 0.04, railH, 0.06)
	}

	// Compact timber staircase descending from the -X end of the balcony to ground.
	stX0 := -balcW * 0.5
	stRun := math.Max(1.4, floorY*0.88)
	stX1 := stX0 - stRun
	stW := balcD * 0.86
	steps := msgbClampInt(int(math.Round(floorY/0.22)), 5, 15)
	for _, sz := range []float64{-1, 1} {
		m.trim.addBeam(
			msgbVec3{stX0, floorY - 0.06, balcZ + sz*(stW*0.46)},
			msgbVec3{stX1, 0.06, balcZ + sz*(stW*0.46)},
			0.07, 0.20,
		)
	}
	for i := 0; i < steps; i++ {
		f := (float64(i) + 0.5) / float64(steps)
		m.timber.addBox(stX0-f*stRun, floorY*(1-f), balcZ, stRun/float64(steps)*1.1, 0.05, stW)
	}
	m.trim.addBeam(
		msgbVec3{stX0, floorY + railH, balcZ + stW*0.46},
		msgbVec3{stX1, railH, balcZ + stW*0.46},
		0.07, 0.07,
	)

	// 4. Overhanging chalet gable roof, exposed purlins, snow guards & chimney.
	ovX := math.Min(0.95, w*0.20)
	ovZ := math.Min(0.90, d*0.26)
	roofW := w + ovX*2
	roofD := d + ovZ*2
	roofH := math.Min(2.3, math.Max(1.1, d*0.50))

	// Gable timber end triangles filling under the pitched roof.
	msgbAddGableWall(m.timber, -w*0.5, eaveY, d, roofH, 0.18)
	msgbAddGableWall(m.timber, w*0.5, eaveY, d, roofH, 0.18)

	// Two deep-overhang pitched chalet roof planes.
	msgbAddGableRoof(m.roof, 0, eaveY-0.06, 0, roofW, roofD, roofH, 0.16)
	// Ridge beam & exposed purlin beam tails projecting beyond gables.
	m.trim.addBox(0, eaveY+roofH+0.02, 0, roofW+0.24, 0.14, 0.16)
	for _, f := range []float64{0.35, 0.70} {
		py := eaveY - 0.06 + roofH*(1-f)
		pz := (roofD * 0.5) * f
		m.trim.addBox(0, py-0.08, pz, roofW+0.14, 0.12, 0.12)
		m.trim.addBox(0, py-0.08, -pz, roofW+0.14, 0.12, 0.12)
	}
	// Metal snow-guard rails along both lower eaves.
	for _, sz := range []float64{-1, 1} {
		m.metal.addCylinder(
			msgbVec3{-roofW * 0.46, eaveY + 0.18, sz * (roofD*0.5 - 0.32)},
			msgbVec3{roofW * 0.46, eaveY + 0.18, sz * (roofD*0.5 - 0.32)},
			0.025, 0.025, 8, true, true,
		)
	}

	// Stone/metal alpine stove chimney emerging through the rear roof slope.
	chimX := -w * 0.24
	chimZ := -d * 0.22
	chimTop := eaveY + roofH + 0.55
	m.masonry.addBox(chimX, (eaveY+chimTop)*0.5, chimZ, 0.48, chimTop-eaveY+0.4, 0.48)
	m.metal.addBox(chimX, chimTop+0.12, chimZ, 0.60, 0.06, 0.60)

	// 5. Hanging Swiss/German station clock on wrought-iron bracket at front-right corner.
	clkX := w*0.5 + 0.52
	clkY := eaveY - 0.38
	clkZ := d*0.5 + 0.10
	// Wrought-iron bracket arm & diagonal scroll stay.
	m.metal.addBox(w*0.5+0.32, clkY+0.34, clkZ, 0.68, 0.06, 0.06)
	m.metal.addBeam(
		msgbVec3{w * 0.5, clkY - 0.10, clkZ},
		msgbVec3{w*0.5 + 0.46, clkY + 0.34, clkZ},
		0.04, 0.04,
	)
	m.metal.addCylinder(msgbVec3{clkX, clkY + 0.34, clkZ}, msgbVec3{clkX, clkY + 0.18, clkZ}, 0.025, 0.025, 6, true, true)
	// Double-sided circular station clock drum (facing +Z and -Z along the platform).
	clkR := math.Min(0.32, upperH*0.14)
	m.metal.addCylinder(msgbVec3{clkX, clkY, clkZ - 0.08}, msgbVec3{clkX, clkY, clkZ + 0.08}, clkR, clkR, 16, true, true)
	m.accent.addCylinder(msgbVec3{clkX, clkY, clkZ - 0.095}, msgbVec3{clkX, clkY, clkZ + 0.095}, clkR*0.86, clkR*0.86, 16, true, true)
	// Clock hands on both faces.
	for _, sz := range []float64{-1, 1} {
		hz := clkZ + sz*0.102
		m.trim.addRotBox(clkX+clkR*0.18, clkY+clkR*0.10, hz, clkR*0.52, 0.03, 0.015, 0, 0, 0.45)
		m.trim.addRotBox(clkX-clkR*0.04, clkY+clkR*0.26, hz, 0.028, clkR*0.64, 0.015, 0, 0, 0.15)
	}
}

// ============================================================================
// Architectural Sub-Assemblies
// ============================================================================

// msgbAddWindowBandZ adds a multi-bay, multi-pane window band along a Z-facing wall.
func msgbAddWindowBandZ(m *msgbMaterialSet, cx, y0, y1, z, span float64, bays, rows int) {
	if span <= 0.1 || y1 <= y0+0.1 {
		return
	}
	winH := y1 - y0
	cy := (y0 + y1) * 0.5
	m.glass.addBox(cx, cy, z, span-0.04, winH-0.04, 0.03)

	// Vertical bay mullions.
	for i := 0; i <= bays; i++ {
		x := cx - span*0.5 + float64(i)*span/float64(bays)
		m.trim.addBox(x, cy, z, 0.07, winH, 0.10)
	}
	// Horizontal glazing bars.
	for r := 1; r < rows; r++ {
		ry := y0 + float64(r)*winH/float64(rows)
		m.trim.addBox(cx, ry, z, span, 0.045, 0.07)
	}
}

// msgbAddWindowBandX adds a multi-bay, multi-pane window band along an X-facing wall.
func msgbAddWindowBandX(m *msgbMaterialSet, x, y0, y1, cz, span float64, bays, rows int) {
	if span <= 0.1 || y1 <= y0+0.1 {
		return
	}
	winH := y1 - y0
	cy := (y0 + y1) * 0.5
	m.glass.addBox(x, cy, cz, 0.03, winH-0.04, span-0.04)

	for i := 0; i <= bays; i++ {
		z := cz - span*0.5 + float64(i)*span/float64(bays)
		m.trim.addBox(x, cy, z, 0.10, winH, 0.07)
	}
	for r := 1; r < rows; r++ {
		ry := y0 + float64(r)*winH/float64(rows)
		m.trim.addBox(x, ry, cz, 0.07, 0.045, span)
	}
}

// msgbAddCatwalkRailings builds industrial tubular railings and kickplates around a rectangular catwalk.
func msgbAddCatwalkRailings(m *msgbSubmesh, w, d, y, railH float64) {
	hw, hd := w*0.5, d*0.5
	// Top rail, mid rail, and toe kickplate along all 4 sides.
	for _, rh := range []float64{railH, railH * 0.52} {
		m.addBox(0, y+rh, hd, w+0.05, 0.045, 0.045)
		m.addBox(0, y+rh, -hd, w+0.05, 0.045, 0.045)
		m.addBox(hw, y+rh, 0, 0.045, 0.045, d+0.05)
		m.addBox(-hw, y+rh, 0, 0.045, 0.045, d+0.05)
	}
	m.addBox(0, y+0.06, hd, w, 0.12, 0.03)
	m.addBox(0, y+0.06, -hd, w, 0.12, 0.03)
	m.addBox(hw, y+0.06, 0, 0.03, 0.12, d)
	m.addBox(-hw, y+0.06, 0, 0.03, 0.12, d)

	postsX := msgbClampInt(int(math.Round(w/1.1)), 3, 10)
	for i := 0; i <= postsX; i++ {
		px := -hw + float64(i)*w/float64(postsX)
		m.addBox(px, y+railH*0.5, hd, 0.045, railH, 0.045)
		m.addBox(px, y+railH*0.5, -hd, 0.045, railH, 0.045)
	}
	postsZ := msgbClampInt(int(math.Round(d/1.1)), 3, 8)
	for i := 1; i < postsZ; i++ {
		pz := -hd + float64(i)*d/float64(postsZ)
		m.addBox(hw, y+railH*0.5, pz, 0.045, railH, 0.045)
		m.addBox(-hw, y+railH*0.5, pz, 0.045, railH, 0.045)
	}
}

// msgbAddHipRoof builds a closed 4-slope hip roof with ridge along X.
func msgbAddHipRoof(m *msgbSubmesh, cx, y0, cz, w, d, h, ridgeHalfX float64) {
	hw, hd := w*0.5, d*0.5
	if ridgeHalfX > hw-0.05 {
		ridgeHalfX = math.Max(0, hw-0.05)
	}
	bFL := msgbVec3{cx - hw, y0, cz + hd}
	bFR := msgbVec3{cx + hw, y0, cz + hd}
	bBR := msgbVec3{cx + hw, y0, cz - hd}
	bBL := msgbVec3{cx - hw, y0, cz - hd}
	rL := msgbVec3{cx - ridgeHalfX, y0 + h, cz}
	rR := msgbVec3{cx + ridgeHalfX, y0 + h, cz}

	// Front (+Z) and back (-Z) trapezoidal slopes.
	m.addQuad(bFL, bFR, rR, rL, 0.5)
	m.addQuad(bBR, bBL, rL, rR, 0.5)
	// Right (+X) and left (-X) triangular hip slopes.
	m.addTriangle(bFR, bBR, rR, 0.5)
	m.addTriangle(bBL, bFL, rL, 0.5)
	// Bottom underside cap.
	m.addQuad(bBL, bBR, bFR, bFL, 0.5)
}

// msgbAddGableWall fills the triangular gable end under a pitched roof at x.
func msgbAddGableWall(m *msgbSubmesh, x, y0, d, h, thickness float64) {
	hd := d * 0.5
	ht := thickness * 0.5
	// Front-facing (+X) and back-facing (-X) gable triangles.
	m.addTriangle(
		msgbVec3{x + ht, y0, hd},
		msgbVec3{x + ht, y0, -hd},
		msgbVec3{x + ht, y0 + h, 0},
		0.5,
	)
	m.addTriangle(
		msgbVec3{x - ht, y0, -hd},
		msgbVec3{x - ht, y0, hd},
		msgbVec3{x - ht, y0 + h, 0},
		0.5,
	)
	// Underside strip.
	m.addQuad(
		msgbVec3{x - ht, y0, -hd},
		msgbVec3{x + ht, y0, -hd},
		msgbVec3{x + ht, y0, hd},
		msgbVec3{x - ht, y0, hd},
		0.5,
	)
}

// msgbAddGableRoof builds two thick pitched roof slabs meeting at a central X ridge.
func msgbAddGableRoof(m *msgbSubmesh, cx, y0, cz, w, d, h, thickness float64) {
	hd := d * 0.5
	slopeLen := math.Hypot(hd, h)
	if slopeLen < 1e-6 {
		return
	}
	angle := math.Atan2(h, hd)
	// Front (+Z) slope.
	m.addRotBox(cx, y0+h*0.5+thickness*0.5, cz+hd*0.5, w, thickness, slopeLen+0.08, angle, 0, 0)
	// Back (-Z) slope.
	m.addRotBox(cx, y0+h*0.5+thickness*0.5, cz-hd*0.5, w, thickness, slopeLen+0.08, -angle, 0, 0)
}

// ============================================================================
// Low-Level Geometry & Deterministic RNG Helpers
// ============================================================================

type msgbVec3 struct {
	x, y, z float64
}

func msgbAdd(a, b msgbVec3) msgbVec3 {
	return msgbVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func msgbSub(a, b msgbVec3) msgbVec3 {
	return msgbVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func msgbScale(a msgbVec3, s float64) msgbVec3 {
	return msgbVec3{a.x * s, a.y * s, a.z * s}
}

func msgbLerp(a, b msgbVec3, t float64) msgbVec3 {
	return msgbVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func msgbCross(a, b msgbVec3) msgbVec3 {
	return msgbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msgbLen(a msgbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msgbUnit(a msgbVec3) msgbVec3 {
	l := msgbLen(a)
	if l < 1e-12 {
		return msgbVec3{0, 1, 0}
	}
	return msgbVec3{a.x / l, a.y / l, a.z / l}
}

func msgbOrthoBasis(axis msgbVec3) (u, v, w msgbVec3) {
	w = msgbUnit(axis)
	ref := msgbVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msgbVec3{1, 0, 0}
	}
	u = msgbUnit(msgbCross(ref, w))
	v = msgbUnit(msgbCross(w, u))
	return u, v, w
}

type msgbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msgbSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msgbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msgbSubmesh) addTriangle(p0, p1, p2 msgbVec3, uvScale float64) {
	e1 := msgbSub(p1, p0)
	e2 := msgbSub(p2, p0)
	c := msgbCross(e1, e2)
	if msgbLen(c) < 1e-10 {
		return
	}
	n := msgbUnit(c)
	uLen := msgbLen(e1) * uvScale
	vLen := msgbLen(e2) * uvScale
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uLen, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uLen*0.5, vLen)
	m.addTri(i0, i1, i2)
}

func (m *msgbSubmesh) addQuad(p0, p1, p2, p3 msgbVec3, uvScale float64) {
	e1 := msgbSub(p1, p0)
	e2 := msgbSub(p2, p0)
	c := msgbCross(e1, e2)
	if msgbLen(c) < 1e-10 {
		return
	}
	n := msgbUnit(c)
	uLen := msgbLen(e1) * uvScale
	vLen := msgbLen(msgbSub(p3, p0)) * uvScale
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uLen, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uLen, vLen)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *msgbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(msgbVec3{x0, y0, z1}, msgbVec3{x1, y0, z1}, msgbVec3{x1, y1, z1}, msgbVec3{x0, y1, z1}, 1.0)
	// -Z back
	m.addQuad(msgbVec3{x1, y0, z0}, msgbVec3{x0, y0, z0}, msgbVec3{x0, y1, z0}, msgbVec3{x1, y1, z0}, 1.0)
	// +X right
	m.addQuad(msgbVec3{x1, y0, z1}, msgbVec3{x1, y0, z0}, msgbVec3{x1, y1, z0}, msgbVec3{x1, y1, z1}, 1.0)
	// -X left
	m.addQuad(msgbVec3{x0, y0, z0}, msgbVec3{x0, y0, z1}, msgbVec3{x0, y1, z1}, msgbVec3{x0, y1, z0}, 1.0)
	// +Y top
	m.addQuad(msgbVec3{x0, y1, z1}, msgbVec3{x1, y1, z1}, msgbVec3{x1, y1, z0}, msgbVec3{x0, y1, z0}, 1.0)
	// -Y bottom
	m.addQuad(msgbVec3{x0, y0, z0}, msgbVec3{x1, y0, z0}, msgbVec3{x1, y0, z1}, msgbVec3{x0, y0, z1}, 1.0)
}

func (m *msgbSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8]msgbVec3{
		{-hx, -hy, hz},  // 0: FLB
		{hx, -hy, hz},   // 1: FRB
		{hx, hy, hz},    // 2: FRT
		{-hx, hy, hz},   // 3: FLT
		{-hx, -hy, -hz}, // 4: BLB
		{hx, -hy, -hz},  // 5: BRB
		{hx, hy, -hz},   // 6: BRT
		{-hx, hy, -hz},  // 7: BLT
	}
	cxR, sxR := math.Cos(rotX), math.Sin(rotX)
	cyR, syR := math.Cos(rotY), math.Sin(rotY)
	czR, szR := math.Cos(rotZ), math.Sin(rotZ)

	var pts [8]msgbVec3
	for i, p := range local {
		// Rotate X, then Y, then Z.
		y1 := p.y*cxR - p.z*sxR
		z1 := p.y*sxR + p.z*cxR
		x2 := p.x*cyR + z1*syR
		z2 := -p.x*syR + z1*cyR
		x3 := x2*czR - y1*szR
		y3 := x2*szR + y1*czR
		pts[i] = msgbVec3{cx + x3, cy + y3, cz + z2}
	}

	m.addQuad(pts[0], pts[1], pts[2], pts[3], 1.0) // +Z
	m.addQuad(pts[5], pts[4], pts[7], pts[6], 1.0) // -Z
	m.addQuad(pts[1], pts[5], pts[6], pts[2], 1.0) // +X
	m.addQuad(pts[4], pts[0], pts[3], pts[7], 1.0) // -X
	m.addQuad(pts[3], pts[2], pts[6], pts[7], 1.0) // +Y
	m.addQuad(pts[4], pts[5], pts[1], pts[0], 1.0) // -Y
}

// addBeam creates a rectangular-section beam connecting p0 to p1.
func (m *msgbSubmesh) addBeam(p0, p1 msgbVec3, width, height float64) {
	axis := msgbSub(p1, p0)
	if msgbLen(axis) < 1e-7 || width <= 1e-7 || height <= 1e-7 {
		return
	}
	u, v, _ := msgbOrthoBasis(axis)
	hw := msgbScale(u, width*0.5)
	hh := msgbScale(v, height*0.5)

	a0 := msgbSub(msgbSub(p0, hw), hh)
	a1 := msgbSub(msgbAdd(p0, hw), hh)
	a2 := msgbAdd(msgbAdd(p0, hw), hh)
	a3 := msgbAdd(msgbSub(p0, hw), hh)

	b0 := msgbSub(msgbSub(p1, hw), hh)
	b1 := msgbSub(msgbAdd(p1, hw), hh)
	b2 := msgbAdd(msgbAdd(p1, hw), hh)
	b3 := msgbAdd(msgbSub(p1, hw), hh)

	// Side faces (outward normals).
	m.addQuad(a0, b0, b1, a1, 1.0)
	m.addQuad(a1, b1, b2, a2, 1.0)
	m.addQuad(a2, b2, b3, a3, 1.0)
	m.addQuad(a3, b3, b0, a0, 1.0)
	// End caps.
	m.addQuad(a3, a2, a1, a0, 1.0)
	m.addQuad(b0, b1, b2, b3, 1.0)
}

func (m *msgbSubmesh) addCylinder(p0, p1 msgbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msgbSub(p1, p0)
	length := msgbLen(axis)
	if length < 1e-8 {
		return
	}
	u, v, w := msgbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msgbAdd(msgbScale(u, ca), msgbScale(v, sa))
		n := msgbUnit(msgbAdd(radial, msgbScale(w, slope)))

		v0 := msgbAdd(p0, msgbScale(radial, r0))
		v1 := msgbAdd(p1, msgbScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := msgbScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := msgbAdd(p0, msgbAdd(msgbScale(u, ca*r0), msgbScale(v, sa*r0)))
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
			pt := msgbAdd(p1, msgbAdd(msgbScale(u, ca*r1), msgbScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

type msgbRNG struct {
	state uint64
}

func msgbNewRNG(seed int64) *msgbRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msgbRNG{state: s}
}

func (r *msgbRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msgbRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func msgbClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msgbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func msgbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsignalsbox-*.tmp")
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
