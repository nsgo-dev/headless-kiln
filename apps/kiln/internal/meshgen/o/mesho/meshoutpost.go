package mesho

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
	moutpDefaultStyle  = "scifi"
	moutpDefaultWidth  = 6.0
	moutpDefaultDepth  = 4.5
	moutpDefaultHeight = 3.2
	moutpDefaultSeed   = int64(1)
)

var MeshoutpostCommand = &clikit.Command{
	Name:    "meshoutpost",
	Summary: "Generate procedural sci-fi habitat, military checkpoint bunker, and arctic research outpost GLBs",
	Define:  moutpDefine,
}

type moutpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type moutpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type moutpResult struct {
	clikit.Result
	moutpReport
}

func moutpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", moutpDefaultStyle, "outpost `style`: scifi, military, or arctic")
	fs.Float64Var(&width, "width", moutpDefaultWidth, "outpost footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", moutpDefaultDepth, "outpost footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", moutpDefaultHeight, "outpost hull `height` in meters (> 0)")
	fs.Int64Var(&seed, "seed", moutpDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh outpost takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh outpost needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "scifi", "military", "arctic":
		default:
			return clikit.Usagef("-style must be scifi, military, or arctic, got %q", style)
		}

		if !moutpIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !moutpIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !moutpIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := moutpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := moutpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := moutpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshoutpost"},
			moutpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func moutpNormalizeOptions(opts moutpOptions) (moutpOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = moutpDefaultStyle
	}
	switch opts.Style {
	case "scifi", "military", "arctic":
	default:
		return moutpOptions{}, fmt.Errorf("gen mesh outpost: unsupported style %q", opts.Style)
	}
	if opts.Width == 0 {
		opts.Width = moutpDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = moutpDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = moutpDefaultHeight
	}
	if !moutpIsFinite(opts.Width) || opts.Width <= 0 {
		return moutpOptions{}, fmt.Errorf("gen mesh outpost: width must be finite and > 0, got %v", opts.Width)
	}
	if !moutpIsFinite(opts.Depth) || opts.Depth <= 0 {
		return moutpOptions{}, fmt.Errorf("gen mesh outpost: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !moutpIsFinite(opts.Height) || opts.Height <= 0 {
		return moutpOptions{}, fmt.Errorf("gen mesh outpost: height must be finite and > 0, got %v", opts.Height)
	}
	return opts, nil
}

type moutpVec3 struct {
	x, y, z float64
}

type moutpSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func moutpNewSubmesh(mat scenemodel.Material) *moutpSubmesh {
	return &moutpSubmesh{material: mat}
}

type moutpMaterials struct {
	hull      *moutpSubmesh
	accent    *moutpSubmesh
	metal     *moutpSubmesh
	secondary *moutpSubmesh
	glass     *moutpSubmesh
	emissive  *moutpSubmesh
}

func (m moutpMaterials) list() []*moutpSubmesh {
	return []*moutpSubmesh{m.hull, m.accent, m.metal, m.secondary, m.glass, m.emissive}
}

func moutpNewMaterials(style string) moutpMaterials {
	switch style {
	case "military":
		hullRGB := moutpHexLinear(0x78, 0x7C, 0x76)
		accentRGB := moutpHexLinear(0x4A, 0x56, 0x3B)
		metalRGB := moutpHexLinear(0x34, 0x39, 0x3E)
		bagRGB := moutpHexLinear(0xA4, 0x90, 0x6E)
		slitRGB := moutpHexLinear(0x16, 0x18, 0x1A)
		glowRGB := moutpHexLinear(0xFF, 0x6A, 0x1A)
		return moutpMaterials{
			hull: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_concrete",
				BaseColor: moutpVec4Color(hullRGB),
				Roughness: 0.88,
				Metallic:  0.02,
			}),
			accent: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_olive_armor",
				BaseColor: moutpVec4Color(accentRGB),
				Roughness: 0.72,
				Metallic:  0.18,
			}),
			metal: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_steel",
				BaseColor: moutpVec4Color(metalRGB),
				Roughness: 0.42,
				Metallic:  0.86,
			}),
			secondary: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_sandbag",
				BaseColor: moutpVec4Color(bagRGB),
				Roughness: 0.94,
				Metallic:  0.0,
			}),
			glass: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_slit_interior",
				BaseColor: moutpVec4Color(slitRGB),
				Roughness: 0.90,
				Metallic:  0.05,
			}),
			emissive: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_beacon_glow",
				BaseColor: moutpVec4Color(glowRGB),
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(glowRGB[0]) * 2.4,
					Y: float32(glowRGB[1]) * 2.4,
					Z: float32(glowRGB[2]) * 2.4,
				},
			}),
		}

	case "arctic":
		hullRGB := moutpHexLinear(0x9D, 0xA6, 0xAE)
		accentRGB := moutpHexLinear(0xE0, 0x52, 0x1E)
		metalRGB := moutpHexLinear(0x3B, 0x42, 0x49)
		woodRGB := moutpHexLinear(0x88, 0x60, 0x3E)
		glassRGB := moutpHexLinear(0x1D, 0x33, 0x47)
		glowRGB := moutpHexLinear(0xFF, 0xB3, 0x47)
		return moutpMaterials{
			hull: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_corrugated_steel",
				BaseColor: moutpVec4Color(hullRGB),
				Roughness: 0.36,
				Metallic:  0.80,
			}),
			accent: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_thermal_orange",
				BaseColor: moutpVec4Color(accentRGB),
				Roughness: 0.46,
				Metallic:  0.08,
			}),
			metal: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_stilt_steel",
				BaseColor: moutpVec4Color(metalRGB),
				Roughness: 0.44,
				Metallic:  0.82,
			}),
			secondary: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_deck_timber",
				BaseColor: moutpVec4Color(woodRGB),
				Roughness: 0.84,
				Metallic:  0.0,
			}),
			glass: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_tinted_glass",
				BaseColor: moutpVec4Color(glassRGB),
				Roughness: 0.10,
				Metallic:  0.15,
			}),
			emissive: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_window_glow",
				BaseColor: moutpVec4Color(glowRGB),
				Roughness: 0.18,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(glowRGB[0]) * 2.4,
					Y: float32(glowRGB[1]) * 2.4,
					Z: float32(glowRGB[2]) * 2.4,
				},
			}),
		}

	default: // scifi
		hullRGB := moutpHexLinear(0xE4, 0xE7, 0xEC)
		accentRGB := moutpHexLinear(0xDF, 0x5A, 0x22)
		metalRGB := moutpHexLinear(0x3A, 0x40, 0x48)
		alloyRGB := moutpHexLinear(0xB8, 0xC0, 0xC8)
		solarRGB := moutpHexLinear(0x1B, 0x35, 0x52)
		glowRGB := moutpHexLinear(0x52, 0xDC, 0xFF)
		return moutpMaterials{
			hull: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_composite_hull",
				BaseColor: moutpVec4Color(hullRGB),
				Roughness: 0.42,
				Metallic:  0.08,
			}),
			accent: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_habitat_orange",
				BaseColor: moutpVec4Color(accentRGB),
				Roughness: 0.38,
				Metallic:  0.15,
			}),
			metal: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_titanium_frame",
				BaseColor: moutpVec4Color(metalRGB),
				Roughness: 0.34,
				Metallic:  0.84,
			}),
			secondary: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_alloy_tanks",
				BaseColor: moutpVec4Color(alloyRGB),
				Roughness: 0.28,
				Metallic:  0.76,
			}),
			glass: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_solar_glass",
				BaseColor: moutpVec4Color(solarRGB),
				Roughness: 0.12,
				Metallic:  0.25,
			}),
			emissive: moutpNewSubmesh(scenemodel.Material{
				Name:      "outpost_porthole_glow",
				BaseColor: moutpVec4Color(glowRGB),
				Roughness: 0.16,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(glowRGB[0]) * 2.5,
					Y: float32(glowRGB[1]) * 2.5,
					Z: float32(glowRGB[2]) * 2.5,
				},
			}),
		}
	}
}

func moutpBuild(opts moutpOptions) (*scenemodel.Built, moutpReport, error) {
	cfg, err := moutpNormalizeOptions(opts)
	if err != nil {
		return nil, moutpReport{}, err
	}

	rng := moutpNewRNG(cfg.Seed)
	mats := moutpNewMaterials(cfg.Style)

	switch cfg.Style {
	case "scifi":
		moutpBuildSciFi(cfg, rng, mats)
	case "military":
		moutpBuildMilitary(cfg, rng, mats)
	case "arctic":
		moutpBuildArctic(cfg, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, moutpReport{}, fmt.Errorf("gen mesh outpost: style %q produced no geometry", cfg.Style)
	}

	nodeName := "outpost_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, moutpReport{}, fmt.Errorf("gen mesh outpost: build scene graph: %w", err)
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

	rep := moutpReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: moutpCleanVec3(bMin),
		BoundsMax: moutpCleanVec3(bMax),
	}
	return built, rep, nil
}

func moutpWriteGLB(outPath string, opts moutpOptions) (moutpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return moutpReport{}, errors.New("gen mesh outpost: output path is required")
	}

	built, rep, err := moutpBuild(opts)
	if err != nil {
		return moutpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return moutpReport{}, fmt.Errorf("gen mesh outpost: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return moutpReport{}, fmt.Errorf("gen mesh outpost: create output directory: %w", err)
	}
	if err := moutpWriteFileAtomic(outPath, glbBytes); err != nil {
		return moutpReport{}, fmt.Errorf("gen mesh outpost: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Sci-Fi Planetary Prefab Habitat Pod
// ---------------------------------------------------------------------------

func moutpBuildSciFi(cfg moutpOptions, rng *moutpRNG, m moutpMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	legClearance := math.Max(0.45, h*0.24)
	bodyH := h
	bodyBaseY := legClearance
	bodyMidY := bodyBaseY + bodyH*0.5
	bodyTopY := bodyBaseY + bodyH

	// 1. Chamfered octagonal composite habitat hull running along X.
	chamferY := bodyH * 0.22
	chamferZ := d * 0.16
	halfD := d * 0.5
	halfW := w * 0.5
	hullProfile := [][2]float64{
		{-halfD + chamferZ, bodyBaseY},
		{halfD - chamferZ, bodyBaseY},
		{halfD, bodyBaseY + chamferY},
		{halfD, bodyTopY - chamferY},
		{halfD - chamferZ, bodyTopY},
		{-halfD + chamferZ, bodyTopY},
		{-halfD, bodyTopY - chamferY},
		{-halfD, bodyBaseY + chamferY},
	}
	moutpAddExtrudedX(m.hull, hullProfile, -halfW, halfW)

	// Underbelly structural chassis beam frame.
	moutpAddBox(m.metal, 0, bodyBaseY-0.08, 0, w*0.86, 0.16, d*0.64)
	moutpAddBox(m.metal, 0, bodyBaseY-0.05, 0, w*0.92, 0.10, d*0.30)

	// Exterior circumferential structural ribs along X.
	ribCount := 5
	if w > 7.5 {
		ribCount = 7
	}
	ribExpand := math.Max(0.05, math.Min(w, d)*0.015)
	ribThick := math.Max(0.08, w*0.022)
	ribProfile := moutpExpandProfile(hullProfile, 0, bodyMidY, ribExpand)
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rx := -halfW*0.84 + t*(w*0.84)
		moutpAddExtrudedX(m.metal, ribProfile, rx-ribThick*0.5, rx+ribThick*0.5)
	}

	// Orange composite accent bands on front, back, and end caps.
	bandH := bodyH * 0.14
	bandY := bodyMidY - bodyH*0.18
	moutpAddBox(m.accent, 0, bandY, halfD+0.02, w*0.88, bandH, 0.04)
	moutpAddBox(m.accent, 0, bandY, -halfD-0.02, w*0.88, bandH, 0.04)
	moutpAddBox(m.accent, -halfW-0.02, bandY, 0, 0.04, bandH, d*0.66)
	moutpAddBox(m.accent, halfW+0.02, bandY, 0, 0.04, bandH, d*0.66)

	// 2. Four leveling steel stabilizer jacks at the corners.
	padR := math.Max(0.24, math.Min(w, d)*0.065)
	padH := 0.08
	splayX := math.Max(0.28, w*0.07)
	splayZ := math.Max(0.25, d*0.08)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			topPt := moutpVec3{sx * (halfW * 0.72), bodyBaseY + 0.04, sz * (halfD * 0.62)}
			footX := sx * (halfW*0.72 + splayX)
			footZ := sz * (halfD*0.62 + splayZ)
			footPt := moutpVec3{footX, padH, footZ}
			midPt := moutpLerp(topPt, footPt, 0.56)

			// Upper mounting collar + outer hydraulic sleeve + inner piston rod.
			moutpAddBox(m.metal, topPt.x, topPt.y, topPt.z, 0.34, 0.24, 0.34)
			moutpAddCylinder(m.metal, topPt, midPt, 0.11, 0.10, 10, true, true)
			moutpAddCylinder(m.secondary, midPt, footPt, 0.07, 0.07, 10, true, true)
			// Diagonal stabilizer brace back to underbelly chassis.
			braceStart := moutpVec3{sx * (halfW * 0.44), bodyBaseY - 0.10, sz * (halfD * 0.32)}
			moutpAddOrientedBox(m.metal, braceStart, midPt, 0.07, 0.07)
			// Grounded leveling footpad.
			moutpAddCylinder(m.metal, moutpVec3{footX, 0, footZ}, moutpVec3{footX, padH, footZ}, padR, padR*0.78, 8, true, true)
			moutpAddCylinder(m.accent, moutpVec3{footX, padH, footZ}, moutpVec3{footX, padH + 0.05, footZ}, padR*0.52, padR*0.42, 8, true, true)
		}
	}

	// 3. Pressurized front airlock vestibule & boarding steps (+Z face).
	airW := math.Min(w*0.30, 1.85)
	airH := math.Min(bodyH*0.76, 2.35)
	airD := math.Max(0.70, d*0.18)
	airCenterZ := halfD + airD*0.42
	airBaseY := bodyBaseY + 0.06
	moutpAddBox(m.hull, 0, airBaseY+airH*0.5, airCenterZ, airW, airH, airD)
	moutpAddBox(m.metal, 0, airBaseY+airH+0.05, airCenterZ, airW*1.04, 0.10, airD*1.04)
	moutpAddBox(m.accent, 0, airBaseY+airH-0.14, airCenterZ+airD*0.5+0.02, airW*0.92, 0.14, 0.04)

	// Pressurized hatch door with recessed frame, viewport, and locking wheel.
	hatchZ := airCenterZ + airD*0.5
	hatchW := airW * 0.64
	hatchH := airH * 0.74
	hatchY := airBaseY + hatchH*0.5 + 0.08
	moutpAddBox(m.metal, 0, hatchY, hatchZ+0.03, hatchW+0.14, hatchH+0.14, 0.08)
	moutpAddBox(m.secondary, 0, hatchY, hatchZ+0.07, hatchW, hatchH, 0.06)
	// Small glowing status strip above hatch and circular hatch viewport.
	moutpAddBox(m.emissive, 0, hatchY+hatchH*0.5+0.13, hatchZ+0.05, hatchW*0.55, 0.06, 0.04)
	moutpAddCylinder(m.metal, moutpVec3{0, hatchY + hatchH*0.18, hatchZ + 0.09}, moutpVec3{0, hatchY + hatchH*0.18, hatchZ + 0.14}, hatchW*0.24, hatchW*0.24, 14, true, true)
	moutpAddCylinder(m.emissive, moutpVec3{0, hatchY + hatchH*0.18, hatchZ + 0.12}, moutpVec3{0, hatchY + hatchH*0.18, hatchZ + 0.15}, hatchW*0.17, hatchW*0.17, 14, true, true)
	// Locking wheel torus & spokes.
	wheelCenter := moutpVec3{hatchW * 0.24, hatchY - hatchH*0.08, hatchZ + 0.15}
	moutpAddTorusRing(m.accent, wheelCenter, moutpVec3{0, 0, 1}, 0.11, 0.022, 14, 8)
	moutpAddBox(m.metal, wheelCenter.x, wheelCenter.y, wheelCenter.z, 0.20, 0.025, 0.025)
	moutpAddBox(m.metal, wheelCenter.x, wheelCenter.y, wheelCenter.z, 0.025, 0.20, 0.025)

	// Boarding platform & grated steps descending to Y=0.
	platD := 0.65
	platZ := hatchZ + platD*0.5
	moutpAddBox(m.metal, 0, airBaseY-0.04, platZ, airW*0.92, 0.08, platD)
	stepCount := 4
	stairRun := math.Max(0.95, airBaseY*1.25)
	stepW := airW * 0.78
	for i := 0; i < stepCount; i++ {
		frac := float64(i+1) / float64(stepCount+1)
		sy := airBaseY * (1.0 - frac)
		sz := hatchZ + platD + stairRun*frac
		moutpAddBox(m.metal, 0, sy, sz, stepW, 0.055, stairRun/float64(stepCount)*0.85)
	}
	// Two stair stringers + handrails grounded at Y=0.
	for _, side := range []float64{-1, 1} {
		sx := side * (stepW*0.5 + 0.04)
		pTop := moutpVec3{sx, airBaseY - 0.02, hatchZ + platD}
		pBot := moutpVec3{sx, 0.03, hatchZ + platD + stairRun}
		moutpAddOrientedBox(m.metal, pTop, pBot, 0.06, 0.10)
		// Handrail posts and rail.
		railH := 0.85
		moutpAddCylinder(m.accent, pTop, moutpVec3{sx, pTop.y + railH, pTop.z}, 0.025, 0.025, 8, true, true)
		moutpAddCylinder(m.accent, pBot, moutpVec3{sx, pBot.y + railH, pBot.z}, 0.025, 0.025, 8, true, true)
		moutpAddOrientedBox(m.accent, moutpVec3{sx, pTop.y + railH, pTop.z}, moutpVec3{sx, pBot.y + railH, pBot.z}, 0.04, 0.04)
	}

	// 4. Side glowing porthole windows on +Z and -Z faces.
	portR := math.Min(bodyH*0.16, 0.38)
	portY := bodyMidY + bodyH*0.10
	portXs := []float64{-halfW * 0.56, halfW * 0.56}
	for _, px := range portXs {
		for _, sz := range []float64{-1, 1} {
			pz := sz * (halfD + 0.02)
			moutpAddTorusRing(m.metal, moutpVec3{px, portY, pz + sz*0.03}, moutpVec3{0, 0, sz}, portR, 0.055, 16, 8)
			moutpAddCylinder(m.emissive,
				moutpVec3{px, portY, pz - sz*0.02},
				moutpVec3{px, portY, pz + sz*0.02},
				portR*0.84, portR*0.84, 16, true, true)
		}
	}

	// 5. Side oxygen & water storage tanks on -X end wall.
	tankBaseY := bodyBaseY + bodyH*0.18
	tankTopY := bodyTopY - bodyH*0.16
	tankR := math.Min(d*0.09, 0.34)
	tankX := -halfW - tankR - 0.12
	moutpAddBox(m.metal, -halfW-0.08, (tankBaseY+tankTopY)*0.5, 0, 0.18, (tankTopY-tankBaseY)*0.82, d*0.58)
	for i := -1; i <= 1; i++ {
		tz := float64(i) * (tankR * 2.35)
		moutpAddCylinder(m.secondary, moutpVec3{tankX, tankBaseY, tz}, moutpVec3{tankX, tankTopY, tz}, tankR, tankR, 14, true, true)
		moutpAddSphere(m.secondary, tankX, tankTopY, tz, tankR, 14, 7)
		moutpAddSphere(m.secondary, tankX, tankBaseY, tz, tankR, 14, 7)
		// Orange strap bands and top valve stem.
		moutpAddCylinder(m.accent, moutpVec3{tankX, tankBaseY + (tankTopY-tankBaseY)*0.25, tz}, moutpVec3{tankX, tankBaseY + (tankTopY-tankBaseY)*0.33, tz}, tankR*1.05, tankR*1.05, 14, true, true)
		moutpAddCylinder(m.accent, moutpVec3{tankX, tankBaseY + (tankTopY-tankBaseY)*0.67, tz}, moutpVec3{tankX, tankBaseY + (tankTopY-tankBaseY)*0.75, tz}, tankR*1.05, tankR*1.05, 14, true, true)
		moutpAddCylinder(m.metal, moutpVec3{tankX, tankTopY + tankR*0.85, tz}, moutpVec3{tankX, tankTopY + tankR*1.35, tz}, tankR*0.24, tankR*0.24, 8, true, true)
		// Manifold feed pipe into hull.
		moutpAddCylinder(m.metal, moutpVec3{tankX, tankTopY + tankR*1.2, tz}, moutpVec3{-halfW + 0.05, tankTopY + tankR*1.2, tz}, 0.045, 0.045, 8, true, true)
	}

	// Environmental life-support HVAC unit on +X end wall.
	hvacW := 0.55
	hvacH := bodyH * 0.44
	hvacD := d * 0.48
	moutpAddBox(m.metal, halfW+hvacW*0.45, bodyMidY-0.08, 0, hvacW, hvacH, hvacD)
	moutpAddBox(m.secondary, halfW+hvacW*0.92, bodyMidY-0.08, 0, 0.06, hvacH*0.82, hvacD*0.82)
	for i := -2; i <= 2; i++ {
		ly := bodyMidY - 0.08 + float64(i)*(hvacH*0.14)
		moutpAddBox(m.metal, halfW+hvacW*0.96, ly, 0, 0.04, 0.035, hvacD*0.76)
	}

	// 6. Rooftop equipment deck, comms dish, dual solar panels & beacon.
	roofY := bodyTopY
	moutpAddBox(m.metal, 0, roofY+0.07, 0, w*0.76, 0.14, d*0.56)

	// Parabolic comms dish on +X side of roof.
	dishPedX := halfW * 0.46
	dishPedZ := -halfD * 0.18
	pedTop := moutpVec3{dishPedX, roofY + 0.72, dishPedZ}
	moutpAddCylinder(m.metal, moutpVec3{dishPedX, roofY + 0.12, dishPedZ}, pedTop, 0.14, 0.09, 12, true, true)
	dishYaw := -0.35 + (rng.Float64()-0.5)*0.45
	dishPitch := 0.48 + (rng.Float64()-0.5)*0.15
	dishDir := moutpNormalizeVec(moutpVec3{
		x: math.Sin(dishYaw) * math.Cos(dishPitch),
		y: math.Sin(dishPitch),
		z: math.Cos(dishYaw) * math.Cos(dishPitch),
	})
	dishR := math.Min(w, d) * 0.18
	moutpAddDish(m.secondary, pedTop, dishDir, dishR, dishR*0.26, 18, 5)
	// Feed horn arm and glowing receiver tip.
	hornTip := moutpAdd(pedTop, moutpScale(dishDir, dishR*0.85))
	moutpAddCylinder(m.metal, pedTop, hornTip, 0.03, 0.02, 8, true, true)
	moutpAddSphere(m.accent, hornTip.x, hornTip.y, hornTip.z, 0.065, 10, 6)

	// Dual tilted solar panel arrays on -X / center roof.
	panelW := w * 0.34
	panelD := d * 0.32
	for idx, pz := range []float64{-halfD * 0.24, halfD * 0.20} {
		px := -halfW * 0.26
		py := roofY + 0.42
		tilt := 0.32
		if idx == 1 {
			tilt = 0.28
		}
		moutpAddCylinder(m.metal, moutpVec3{px - panelW*0.3, roofY + 0.12, pz}, moutpVec3{px - panelW*0.3, py, pz}, 0.045, 0.045, 8, true, true)
		moutpAddCylinder(m.metal, moutpVec3{px + panelW*0.3, roofY + 0.12, pz}, moutpVec3{px + panelW*0.3, py, pz}, 0.045, 0.045, 8, true, true)
		moutpAddBoxRotX(m.metal, px, py, pz, panelW+0.10, 0.06, panelD+0.10, tilt)
		moutpAddBoxRotX(m.glass, px, py+0.025, pz, panelW, 0.04, panelD, tilt)
	}

	// Aviation beacon mast.
	mastX := -halfW * 0.62
	mastZ := -halfD * 0.22
	mastTopY := roofY + 1.15
	moutpAddCylinder(m.metal, moutpVec3{mastX, roofY + 0.12, mastZ}, moutpVec3{mastX, mastTopY, mastZ}, 0.04, 0.025, 8, true, true)
	moutpAddSphere(m.emissive, mastX, mastTopY+0.06, mastZ, 0.09, 10, 6)
}

// ---------------------------------------------------------------------------
// Style 2: Military Forward-Operating Checkpoint Bunker
// ---------------------------------------------------------------------------

func moutpBuildMilitary(cfg moutpOptions, rng *moutpRNG, m moutpMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	// 1. Grounded reinforced concrete foundation slab.
	slabH := 0.22
	moutpAddBox(m.hull, 0, slabH*0.5, 0, w*1.08, slabH, d*1.08)

	// Battered concrete bunker main hull (slightly wider at base than roof).
	bodyBaseY := slabH
	bodyTopY := slabH + h
	moutpAddFrustumBox(m.hull, 0, bodyBaseY, 0, w, d, w*0.92, d*0.92, h)

	// Corner concrete blast buttresses.
	pilW := math.Max(0.32, w*0.075)
	pilD := math.Max(0.32, d*0.085)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			moutpAddFrustumBox(m.hull,
				sx*(w*0.48), bodyBaseY, sz*(d*0.48),
				pilW*1.15, pilD*1.15, pilW*0.90, pilD*0.90, h*1.02)
		}
	}

	// Overhanging armored concrete roof slab with olive tactical trim band.
	roofSlabH := math.Max(0.24, h*0.09)
	roofY := bodyTopY + roofSlabH
	moutpAddBox(m.hull, 0, bodyTopY+roofSlabH*0.5, 0, w*1.02, roofSlabH, d*1.02)
	moutpAddBox(m.accent, 0, bodyTopY+roofSlabH*0.5, 0, w*1.03, roofSlabH*0.36, d*1.03)

	// 2. Armored steel blast door on +Z face with concrete blast hood.
	doorW := math.Min(w*0.24, 1.35)
	doorH := math.Min(h*0.74, 2.25)
	doorX := -w * 0.24
	frontZ := d * 0.485
	moutpAddBox(m.metal, doorX, bodyBaseY+doorH*0.5, frontZ+0.04, doorW+0.18, doorH+0.12, 0.14)
	moutpAddBox(m.accent, doorX, bodyBaseY+doorH*0.5, frontZ+0.09, doorW, doorH, 0.08)
	// Horizontal blast reinforcement ribs & heavy handle.
	for i := 0; i < 3; i++ {
		ry := bodyBaseY + doorH*(0.22+float64(i)*0.28)
		moutpAddBox(m.metal, doorX, ry, frontZ+0.14, doorW*0.92, 0.07, 0.05)
	}
	moutpAddBox(m.metal, doorX+doorW*0.34, bodyBaseY+doorH*0.48, frontZ+0.17, 0.06, 0.22, 0.08)
	// Concrete blast canopy hood & warning lamp above door.
	moutpAddBox(m.hull, doorX, bodyBaseY+doorH+0.16, frontZ+0.28, doorW+0.42, 0.18, 0.62)
	moutpAddBox(m.metal, doorX, bodyBaseY+doorH+0.05, frontZ+0.46, 0.14, 0.08, 0.12)
	moutpAddSphere(m.emissive, doorX, bodyBaseY+doorH+0.02, frontZ+0.48, 0.065, 10, 6)

	// 3. Observation & firing slits with propped armored steel storm shutters.
	slitY := bodyBaseY + h*0.64
	slitH := math.Max(0.24, h*0.11)
	// Front slit (right of blast door).
	frontSlitX := w * 0.18
	frontSlitW := w * 0.34
	moutpAddSlitAndShutter(m, frontSlitX, slitY, frontZ+0.02, frontSlitW, slitH, 0, true)
	// Rear slit (-Z).
	moutpAddSlitAndShutter(m, 0, slitY, -frontZ-0.02, w*0.44, slitH, math.Pi, true)
	// Side slits (-X and +X).
	sideX := w * 0.485
	moutpAddSlitAndShutter(m, sideX+0.02, slitY, 0, d*0.38, slitH, math.Pi*0.5, true)
	moutpAddSlitAndShutter(m, -sideX-0.02, slitY, 0, d*0.38, slitH, -math.Pi*0.5, true)

	// 4. Sandbagged rooftop firing parapet (3 courses around perimeter with firing gaps).
	bagL := 0.56
	bagW := 0.32
	bagH := 0.17
	courses := 3
	parapetX := w*0.46 - bagW*0.5
	parapetZ := d*0.46 - bagW*0.5

	for c := 0; c < courses; c++ {
		by := roofY + bagH*0.5 + float64(c)*bagH*0.86
		stagger := float64(c%2) * (bagL * 0.45)

		// Front (+Z) and back (-Z) runs along X.
		for _, sz := range []float64{-1, 1} {
			countX := int(math.Floor((parapetX * 2.0) / (bagL * 0.94)))
			if countX < 3 {
				countX = 3
			}
			for i := 0; i < countX; i++ {
				// Leave a firing notch in the top course near center.
				if c == courses-1 && i == countX/2 {
					continue
				}
				t := (float64(i) + 0.5) / float64(countX)
				bx := -parapetX + t*(parapetX*2.0) + (stagger - bagL*0.22)
				if math.Abs(bx) > parapetX {
					continue
				}
				jitterY := (rng.Float64() - 0.5) * 0.015
				jitterYaw := (rng.Float64() - 0.5) * 0.14
				moutpAddSandbag(m.secondary, bx, by+jitterY, sz*parapetZ, bagL, bagH, bagW, jitterYaw)
			}
		}

		// Left (-X) and right (+X) runs along Z.
		for _, sx := range []float64{-1, 1} {
			countZ := int(math.Floor((parapetZ*2.0 - bagW) / (bagL * 0.94)))
			if countZ < 2 {
				countZ = 2
			}
			for i := 0; i < countZ; i++ {
				if c == courses-1 && i == countZ/2 {
					continue
				}
				t := (float64(i) + 0.5) / float64(countZ)
				bz := -(parapetZ - bagW*0.6) + t*(parapetZ*2.0-bagW*1.2)
				jitterY := (rng.Float64() - 0.5) * 0.015
				jitterYaw := math.Pi*0.5 + (rng.Float64()-0.5)*0.14
				moutpAddSandbag(m.secondary, sx*parapetX, by+jitterY, bz, bagL, bagH, bagW, jitterYaw)
			}
		}
	}

	// Ground sandbag barricade stack next to entrance.
	for c := 0; c < 3; c++ {
		for i := 0; i < 3; i++ {
			bx := w*0.16 + float64(i)*bagL*0.92 + float64(c%2)*0.18
			by := slabH + bagH*0.5 + float64(c)*bagH*0.85
			bz := d*0.5 + 0.42
			moutpAddSandbag(m.secondary, bx, by, bz, bagL, bagH, bagW, (rng.Float64()-0.5)*0.12)
		}
	}

	// 5. Barbed-wire corner posts and coiled concertina wire along rooftop edge.
	postH := 0.78
	wireY := roofY + postH*0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			base := moutpVec3{sx * (w * 0.49), roofY, sz * (d * 0.49)}
			tip := moutpVec3{sx * (w*0.49 + 0.16), roofY + postH, sz * (d*0.49 + 0.16)}
			moutpAddCylinder(m.metal, base, tip, 0.032, 0.025, 6, true, true)
		}
	}
	// Concertina coils along +Z and -Z rooftop edges.
	coilCount := int(math.Max(4, math.Floor(w/0.65)))
	for _, sz := range []float64{-1, 1} {
		for i := 0; i < coilCount; i++ {
			t := (float64(i) + 0.5) / float64(coilCount)
			cx := -w*0.44 + t*(w*0.88)
			cz := sz * (d*0.49 + 0.12)
			moutpAddTorusRing(m.metal, moutpVec3{cx, wireY, cz}, moutpVec3{1, 0, 0.18 * sz}, 0.20, 0.016, 12, 6)
		}
	}

	// 6. Rooftop tactical comms box & segmented radio whip antenna.
	commsX := -w * 0.28
	commsZ := -d * 0.22
	moutpAddBox(m.accent, commsX, roofY+0.24, commsZ, 0.55, 0.48, 0.42)
	moutpAddBox(m.metal, commsX, roofY+0.50, commsZ, 0.46, 0.06, 0.34)
	moutpAddBox(m.emissive, commsX+0.22, roofY+0.34, commsZ+0.22, 0.08, 0.06, 0.03)
	// Whip antenna mast.
	antBase := moutpVec3{commsX - 0.14, roofY + 0.52, commsZ - 0.08}
	antMid := moutpVec3{commsX - 0.14, roofY + 1.55, commsZ - 0.08}
	antTip := moutpVec3{commsX - 0.14, roofY + 2.65, commsZ - 0.08}
	moutpAddCylinder(m.metal, antBase, antMid, 0.032, 0.018, 8, true, true)
	moutpAddCylinder(m.metal, antMid, antTip, 0.018, 0.008, 6, true, true)
	moutpAddSphere(m.emissive, antTip.x, antTip.y, antTip.z, 0.045, 8, 5)
}

func moutpAddSlitAndShutter(m moutpMaterials, cx, cy, cz, slitW, slitH, yaw float64, propped bool) {
	cosY := math.Cos(yaw)
	sinY := math.Sin(yaw)
	xf := func(lx, ly, lz float64) moutpVec3 {
		return moutpVec3{
			x: cx + lx*cosY + lz*sinY,
			y: cy + ly,
			z: cz - lx*sinY + lz*cosY,
		}
	}
	// Recessed dark slit interior & heavy steel frame surround.
	moutpAddOrientedBox(m.glass, xf(-slitW*0.5, 0, 0.01), xf(slitW*0.5, 0, 0.01), 0.06, slitH)
	// Top and bottom frame lintels.
	moutpAddOrientedBox(m.metal, xf(-slitW*0.54, slitH*0.5+0.05, 0.04), xf(slitW*0.54, slitH*0.5+0.05, 0.04), 0.12, 0.09)
	moutpAddOrientedBox(m.metal, xf(-slitW*0.54, -slitH*0.5-0.05, 0.04), xf(slitW*0.54, -slitH*0.5-0.05, 0.04), 0.12, 0.09)
	// Side jambs.
	moutpAddOrientedBox(m.metal, xf(-slitW*0.52, -slitH*0.55, 0.04), xf(-slitW*0.52, slitH*0.55, 0.04), 0.10, 0.10)
	moutpAddOrientedBox(m.metal, xf(slitW*0.52, -slitH*0.55, 0.04), xf(slitW*0.52, slitH*0.55, 0.04), 0.10, 0.10)
	if propped {
		// Propped storm shutter hinged at top lintel, angled outward.
		shutterOut := slitH * 0.92
		pL := xf(-slitW*0.48, slitH*0.5+0.02, 0.08)
		pR := xf(slitW*0.48, slitH*0.5+0.02, 0.08)
		pLOut := xf(-slitW*0.48, slitH*0.5+0.22, 0.08+shutterOut)
		pROut := xf(slitW*0.48, slitH*0.5+0.22, 0.08+shutterOut)
		moutpAddQuadThick(m.accent, pL, pR, pROut, pLOut, 0.055)
		// Twin steel prop struts.
		moutpAddOrientedBox(m.metal, xf(-slitW*0.36, -slitH*0.5, 0.08), xf(-slitW*0.36, slitH*0.5+0.18, 0.08+shutterOut*0.8), 0.03, 0.03)
		moutpAddOrientedBox(m.metal, xf(slitW*0.36, -slitH*0.5, 0.08), xf(slitW*0.36, slitH*0.5+0.18, 0.08+shutterOut*0.8), 0.03, 0.03)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Arctic Research Quonset Outpost
// ---------------------------------------------------------------------------

func moutpBuildArctic(cfg moutpOptions, rng *moutpRNG, m moutpMaterials) {
	w := cfg.Width
	d := cfg.Depth
	h := cfg.Height

	stiltH := math.Max(0.65, h*0.28)
	deckY := stiltH
	archBaseY := deckY + 0.18
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Elevated steel snow-stilts with snow-shoe footplates & cross-bracing.
	stiltCols := 3
	if w > 7.0 {
		stiltCols = 4
	}
	stiltRows := 2
	footSize := math.Max(0.32, math.Min(w, d)*0.08)
	for ix := 0; ix < stiltCols; ix++ {
		tx := float64(ix) / float64(stiltCols-1)
		sx := -halfW*0.86 + tx*(w*0.86)
		for iz := 0; iz < stiltRows; iz++ {
			tz := float64(iz) / float64(stiltRows-1)
			sz := -halfD*0.80 + tz*(d*0.80)
			moutpAddBox(m.metal, sx, 0.04, sz, footSize, 0.08, footSize)
			moutpAddCylinder(m.metal, moutpVec3{sx, 0.08, sz}, moutpVec3{sx, deckY, sz}, 0.09, 0.09, 10, true, true)
		}
		// Transverse X-bracing between front and rear stilts.
		pFL := moutpVec3{sx, 0.14, halfD * 0.80}
		pRL := moutpVec3{sx, 0.14, -halfD * 0.80}
		pFH := moutpVec3{sx, deckY - 0.08, halfD * 0.80}
		pRH := moutpVec3{sx, deckY - 0.08, -halfD * 0.80}
		moutpAddOrientedBox(m.metal, pFL, pRH, 0.045, 0.045)
		moutpAddOrientedBox(m.metal, pRL, pFH, 0.045, 0.045)
	}

	// Insulated steel floor chassis beams.
	moutpAddBox(m.metal, 0, deckY+0.09, 0, w*1.02, 0.18, d*1.02)

	// 2. Corrugated steel arched Quonset barrel roof running along Z.
	// Semicircular/elliptical arch spanning X in [-halfW, +halfW] and height h above archBaseY.
	archSegs := 24
	corrugations := int(math.Max(14, math.Round(d*4.5)))
	corrAmp := 0.038
	shellThick := 0.09
	moutpAddCorrugatedQuonset(m.hull, archBaseY, halfW, h, -halfD, halfD, archSegs, corrugations, corrAmp, shellThick)

	// External steel arch ribs for structural reinforcement.
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		tz := float64(i) / float64(ribCount-1)
		rz := -halfD*0.92 + tz*(d*0.92)
		moutpAddQuonsetArchRib(m.metal, archBaseY, halfW+0.05, h+0.05, rz, 0.09, 0.08, archSegs)
	}

	// 3. High-visibility orange thermal end-walls at +Z and -Z.
	moutpAddQuonsetEndWall(m.accent, archBaseY, halfW-0.04, h-0.04, halfD-0.05, 0.10, archSegs)
	moutpAddQuonsetEndWall(m.accent, archBaseY, halfW-0.04, h-0.04, -halfD+0.05, 0.10, archSegs)

	// Cold-weather insulated entry door on +Z end-wall.
	doorW := math.Min(w*0.22, 1.15)
	doorH := math.Min(h*0.70, 2.05)
	doorZ := halfD + 0.02
	moutpAddBox(m.metal, 0, archBaseY+doorH*0.5, doorZ, doorW+0.14, doorH+0.10, 0.10)
	moutpAddBox(m.hull, 0, archBaseY+doorH*0.5, doorZ+0.04, doorW, doorH, 0.06)
	moutpAddBox(m.metal, doorW*0.34, archBaseY+doorH*0.48, doorZ+0.09, 0.05, 0.20, 0.06)
	// Door glass window + warm interior glow.
	moutpAddBox(m.glass, 0, archBaseY+doorH*0.72, doorZ+0.075, doorW*0.46, doorH*0.22, 0.03)
	moutpAddBox(m.emissive, 0, archBaseY+doorH*0.72, doorZ+0.085, doorW*0.38, doorH*0.16, 0.02)

	// Triple-pane glowing arctic observation windows flanking the door (+Z) and on rear (-Z).
	winW := math.Min(w*0.16, 0.85)
	winH := math.Min(h*0.26, 0.72)
	winY := archBaseY + h*0.44
	for _, sx := range []float64{-1, 1} {
		wx := sx * (halfW * 0.48)
		// Front window.
		moutpAddBox(m.metal, wx, winY, doorZ, winW+0.10, winH+0.10, 0.10)
		moutpAddBox(m.glass, wx, winY, doorZ+0.04, winW, winH, 0.05)
		moutpAddBox(m.emissive, wx, winY, doorZ+0.06, winW*0.86, winH*0.84, 0.02)
		// Rear window.
		moutpAddBox(m.metal, wx, winY, -doorZ, winW+0.10, winH+0.10, 0.10)
		moutpAddBox(m.glass, wx, winY, -doorZ-0.04, winW, winH, 0.05)
		moutpAddBox(m.emissive, wx, winY, -doorZ-0.06, winW*0.86, winH*0.84, 0.02)
	}
	// Rear thermal exhaust louver box.
	moutpAddBox(m.metal, 0, archBaseY+h*0.66, -doorZ-0.08, w*0.20, h*0.16, 0.18)

	// 4. Wooden entry deck & stairs on +Z face grounded at Y=0.
	porchW := math.Min(w*0.58, 3.2)
	porchD := 1.15
	porchZ := halfD + porchD*0.5
	// Deck joists and support posts grounded at Y=0.
	moutpAddBox(m.secondary, 0, archBaseY-0.06, porchZ, porchW, 0.10, porchD)
	for _, sx := range []float64{-1, 1} {
		px := sx * (porchW*0.5 - 0.10)
		pz := halfD + porchD - 0.10
		moutpAddBox(m.secondary, px, (archBaseY-0.06)*0.5, pz, 0.12, archBaseY-0.06, 0.12)
		// Corner guardrail posts + side rails.
		railH := 0.92
		moutpAddBox(m.secondary, px, archBaseY+railH*0.5, pz, 0.09, railH, 0.09)
		moutpAddBox(m.secondary, px, archBaseY+railH*0.5, halfD+0.08, 0.09, railH, 0.09)
		moutpAddBox(m.secondary, px, archBaseY+railH-0.04, porchZ, 0.08, 0.06, porchD)
		moutpAddBox(m.secondary, px, archBaseY+railH*0.5, porchZ, 0.06, 0.05, porchD)
	}
	// Wooden stair treads descending from porch to Y=0.
	stairW := math.Min(porchW*0.52, 1.35)
	stairRun := math.Max(1.0, archBaseY*1.22)
	stairSteps := 5
	for i := 0; i < stairSteps; i++ {
		frac := float64(i+1) / float64(stairSteps+1)
		sy := archBaseY * (1.0 - frac)
		sz := halfD + porchD + stairRun*frac
		moutpAddBox(m.secondary, 0, sy, sz, stairW, 0.06, stairRun/float64(stairSteps)*0.90)
	}
	for _, sx := range []float64{-1, 1} {
		stX := sx * (stairW*0.5 + 0.05)
		pTop := moutpVec3{stX, archBaseY - 0.04, halfD + porchD}
		pBot := moutpVec3{stX, 0.04, halfD + porchD + stairRun}
		moutpAddOrientedBox(m.secondary, pTop, pBot, 0.08, 0.14)
	}

	// 5. Arctic fuel drums on a timber/steel side cradle (+X side).
	cradleX := halfW + 0.56
	cradleY := 0.42
	moutpAddBox(m.secondary, cradleX, cradleY, 0, 0.78, 0.10, 1.55)
	for _, sz := range []float64{-0.62, 0.62} {
		moutpAddBox(m.metal, cradleX-0.30, cradleY*0.5, sz, 0.08, cradleY, 0.08)
		moutpAddBox(m.metal, cradleX+0.30, cradleY*0.5, sz, 0.08, cradleY, 0.08)
	}
	drumR := 0.28
	drumH := 0.86
	for i, dz := range []float64{-0.38, 0.38} {
		jitter := (rng.Float64() - 0.5) * 0.04
		dx := cradleX + jitter
		dy0 := cradleY + 0.05
		dy1 := dy0 + drumH
		drumMat := m.accent
		if i == 1 {
			drumMat = m.metal
		}
		moutpAddCylinder(drumMat, moutpVec3{dx, dy0, dz}, moutpVec3{dx, dy1, dz}, drumR, drumR, 14, true, true)
		// Rolling hoops.
		moutpAddTorusRing(m.hull, moutpVec3{dx, dy0 + drumH*0.33, dz}, moutpVec3{0, 1, 0}, drumR, 0.018, 14, 6)
		moutpAddTorusRing(m.hull, moutpVec3{dx, dy0 + drumH*0.67, dz}, moutpVec3{0, 1, 0}, drumR, 0.018, 14, 6)
	}
	// Fuel feed pipe from drum cradle into station hull.
	moutpAddCylinder(m.metal, moutpVec3{cradleX, cradleY + drumH + 0.04, 0}, moutpVec3{halfW - 0.05, cradleY + drumH + 0.04, 0}, 0.035, 0.035, 8, true, true)

	// 6. Rooftop meteorological anemometer mast & polar warning beacon.
	mastX := 0.0
	mastZ := -halfD * 0.28
	roofCrownY := archBaseY + h
	mastTopY := roofCrownY + 1.55
	moutpAddBox(m.metal, mastX, roofCrownY+0.04, mastZ, 0.36, 0.14, 0.36)
	moutpAddCylinder(m.metal, moutpVec3{mastX, roofCrownY + 0.10, mastZ}, moutpVec3{mastX, mastTopY, mastZ}, 0.042, 0.028, 8, true, true)
	// Cross-arm with 3-cup anemometer on one side and wind vane on the other.
	armY := mastTopY - 0.22
	moutpAddCylinder(m.metal, moutpVec3{mastX - 0.42, armY, mastZ}, moutpVec3{mastX + 0.42, armY, mastZ}, 0.02, 0.02, 8, true, true)
	anemCenter := moutpVec3{mastX - 0.40, armY + 0.12, mastZ}
	moutpAddCylinder(m.metal, moutpVec3{mastX - 0.40, armY, mastZ}, anemCenter, 0.018, 0.018, 6, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + rng.Float64()*0.4
		tip := moutpVec3{anemCenter.x + math.Cos(ang)*0.16, anemCenter.y, anemCenter.z + math.Sin(ang)*0.16}
		moutpAddCylinder(m.metal, anemCenter, tip, 0.01, 0.01, 6, true, true)
		moutpAddSphere(m.accent, tip.x, tip.y, tip.z, 0.042, 8, 5)
	}
	// Wind vane fin.
	moutpAddBox(m.accent, mastX+0.40, armY+0.12, mastZ, 0.18, 0.12, 0.025)
	// Polar glowing beacon at top of mast.
	moutpAddSphere(m.emissive, mastX, mastTopY+0.07, mastZ, 0.085, 10, 6)
}

// ---------------------------------------------------------------------------
// Procedural Geometry Primitives
// ---------------------------------------------------------------------------

func moutpAddBox(sm *moutpSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	moutpAddQuad(sm,
		moutpVec3{x0, y0, z1}, moutpVec3{x1, y0, z1}, moutpVec3{x1, y1, z1}, moutpVec3{x0, y1, z1},
		sx, sy)
	// -Z face
	moutpAddQuad(sm,
		moutpVec3{x1, y0, z0}, moutpVec3{x0, y0, z0}, moutpVec3{x0, y1, z0}, moutpVec3{x1, y1, z0},
		sx, sy)
	// +X face
	moutpAddQuad(sm,
		moutpVec3{x1, y0, z1}, moutpVec3{x1, y0, z0}, moutpVec3{x1, y1, z0}, moutpVec3{x1, y1, z1},
		sz, sy)
	// -X face
	moutpAddQuad(sm,
		moutpVec3{x0, y0, z0}, moutpVec3{x0, y0, z1}, moutpVec3{x0, y1, z1}, moutpVec3{x0, y1, z0},
		sz, sy)
	// +Y face
	moutpAddQuad(sm,
		moutpVec3{x0, y1, z1}, moutpVec3{x1, y1, z1}, moutpVec3{x1, y1, z0}, moutpVec3{x0, y1, z0},
		sx, sz)
	// -Y face
	moutpAddQuad(sm,
		moutpVec3{x0, y0, z0}, moutpVec3{x1, y0, z0}, moutpVec3{x1, y0, z1}, moutpVec3{x0, y0, z1},
		sx, sz)
}

func moutpAddBoxRotX(sm *moutpSubmesh, cx, cy, cz, sx, sy, sz, angleX float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosA, sinA := math.Cos(angleX), math.Sin(angleX)
	pt := func(lx, ly, lz float64) moutpVec3 {
		return moutpVec3{
			x: cx + lx,
			y: cy + ly*cosA - lz*sinA,
			z: cz + ly*sinA + lz*cosA,
		}
	}
	v000 := pt(-hx, -hy, -hz)
	v100 := pt(hx, -hy, -hz)
	v110 := pt(hx, hy, -hz)
	v010 := pt(-hx, hy, -hz)
	v001 := pt(-hx, -hy, hz)
	v101 := pt(hx, -hy, hz)
	v111 := pt(hx, hy, hz)
	v011 := pt(-hx, hy, hz)

	moutpAddQuad(sm, v001, v101, v111, v011, sx, sy)
	moutpAddQuad(sm, v100, v000, v010, v110, sx, sy)
	moutpAddQuad(sm, v101, v100, v110, v111, sz, sy)
	moutpAddQuad(sm, v000, v001, v011, v010, sz, sy)
	moutpAddQuad(sm, v011, v111, v110, v010, sx, sz)
	moutpAddQuad(sm, v000, v100, v101, v001, sx, sz)
}

func moutpAddFrustumBox(sm *moutpSubmesh, cx, baseY, cz, bw, bd, tw, td, h float64) {
	bhw, bhd := bw*0.5, bd*0.5
	thw, thd := tw*0.5, td*0.5
	y0, y1 := baseY, baseY+h

	b0 := moutpVec3{cx - bhw, y0, cz + bhd}
	b1 := moutpVec3{cx + bhw, y0, cz + bhd}
	b2 := moutpVec3{cx + bhw, y0, cz - bhd}
	b3 := moutpVec3{cx - bhw, y0, cz - bhd}

	t0 := moutpVec3{cx - thw, y1, cz + thd}
	t1 := moutpVec3{cx + thw, y1, cz + thd}
	t2 := moutpVec3{cx + thw, y1, cz - thd}
	t3 := moutpVec3{cx - thw, y1, cz - thd}

	moutpAddQuad(sm, b0, b1, t1, t0, bw, h)
	moutpAddQuad(sm, b1, b2, t2, t1, bd, h)
	moutpAddQuad(sm, b2, b3, t3, t2, bw, h)
	moutpAddQuad(sm, b3, b0, t0, t3, bd, h)
	moutpAddQuad(sm, t0, t1, t2, t3, tw, td)
	moutpAddQuad(sm, b3, b2, b1, b0, bw, bd)
}

func moutpAddOrientedBox(sm *moutpSubmesh, p0, p1 moutpVec3, w, h float64) {
	axis := moutpSub(p1, p0)
	length := moutpLen(axis)
	if length < 1e-6 {
		return
	}
	dir := moutpScale(axis, 1.0/length)
	u, v := moutpOrthonormalBasis(dir)
	hw, hh := w*0.5, h*0.5

	corner := func(base moutpVec3, su, sv float64) moutpVec3 {
		return moutpAdd(base, moutpAdd(moutpScale(u, su*hw), moutpScale(v, sv*hh)))
	}

	a0 := corner(p0, -1, -1)
	a1 := corner(p0, 1, -1)
	a2 := corner(p0, 1, 1)
	a3 := corner(p0, -1, 1)

	b0 := corner(p1, -1, -1)
	b1 := corner(p1, 1, -1)
	b2 := corner(p1, 1, 1)
	b3 := corner(p1, -1, 1)

	moutpAddQuad(sm, a0, a1, b1, b0, w, length)
	moutpAddQuad(sm, a1, a2, b2, b1, h, length)
	moutpAddQuad(sm, a2, a3, b3, b2, w, length)
	moutpAddQuad(sm, a3, a0, b0, b3, h, length)
	moutpAddQuad(sm, a3, a2, a1, a0, w, h)
	moutpAddQuad(sm, b0, b1, b2, b3, w, h)
}

func moutpAddQuadThick(sm *moutpSubmesh, a, b, c, d moutpVec3, thick float64) {
	nx, ny, nz := moutpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	off := moutpVec3{nx * thick * 0.5, ny * thick * 0.5, nz * thick * 0.5}

	a1, b1, c1, d1 := moutpAdd(a, off), moutpAdd(b, off), moutpAdd(c, off), moutpAdd(d, off)
	a0, b0, c0, d0 := moutpSub(a, off), moutpSub(b, off), moutpSub(c, off), moutpSub(d, off)

	w := moutpLen(moutpSub(b, a))
	h := moutpLen(moutpSub(d, a))

	moutpAddQuad(sm, a1, b1, c1, d1, w, h)
	moutpAddQuad(sm, d0, c0, b0, a0, w, h)
	moutpAddQuad(sm, a0, b0, b1, a1, w, thick)
	moutpAddQuad(sm, b0, c0, c1, b1, h, thick)
	moutpAddQuad(sm, c0, d0, d1, c1, w, thick)
	moutpAddQuad(sm, d0, a0, a1, d1, h, thick)
}

func moutpAddCylinder(sm *moutpSubmesh, p0, p1 moutpVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := moutpSub(p1, p0)
	length := moutpLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := moutpScale(axis, 1.0/length)
	u, v := moutpOrthonormalBasis(dir)

	base := uint32(len(sm.positions))
	slope := (r0 - r1) / length

	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := moutpAdd(moutpScale(u, ca), moutpScale(v, sa))
		nrm := moutpNormalizeVec(moutpAdd(rad, moutpScale(dir, slope)))
		n32 := math3d.Vec3{X: float32(nrm.x), Y: float32(nrm.y), Z: float32(nrm.z)}

		bot := moutpAdd(p0, moutpScale(rad, r0))
		top := moutpAdd(p1, moutpScale(rad, r1))

		sm.positions = append(sm.positions,
			math3d.Vec3{X: float32(bot.x), Y: float32(bot.y), Z: float32(bot.z)},
			math3d.Vec3{X: float32(top.x), Y: float32(top.y), Z: float32(top.z)},
		)
		sm.normals = append(sm.normals, n32, n32)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(frac), Y: 0},
			math3d.Vec2{X: float32(frac), Y: float32(length)},
		)
	}

	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i2, i3, i0, i3, i1)
	}

	if capBottom && r0 > 1e-6 {
		nBot := math3d.Vec3{X: float32(-dir.x), Y: float32(-dir.y), Z: float32(-dir.z)}
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)})
		sm.normals = append(sm.normals, nBot)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := moutpAdd(p0, moutpScale(moutpAdd(moutpScale(u, ca), moutpScale(v, sa)), r0))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
			sm.normals = append(sm.normals, nBot)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}

	if capTop && r1 > 1e-6 {
		nTop := math3d.Vec3{X: float32(dir.x), Y: float32(dir.y), Z: float32(dir.z)}
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)})
		sm.normals = append(sm.normals, nTop)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := moutpAdd(p1, moutpScale(moutpAdd(moutpScale(u, ca), moutpScale(v, sa)), r1))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
			sm.normals = append(sm.normals, nTop)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func moutpAddSphere(sm *moutpSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if r <= 1e-6 || segs < 3 || rings < 2 {
		return
	}
	base := uint32(len(sm.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(cy + r*ny),
				Z: float32(cz + r*nz),
			})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.indices = append(sm.indices, a, b, d, a, d, c)
		}
	}
}

func moutpAddTorusRing(sm *moutpSubmesh, center, axis moutpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	dir := moutpNormalizeVec(axis)
	u, v := moutpOrthonormalBasis(dir)
	base := uint32(len(sm.positions))

	for i := 0; i <= majorSegs; i++ {
		fu := float64(i) / float64(majorSegs)
		theta := fu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := moutpAdd(moutpScale(u, ct), moutpScale(v, st))
		ringCenter := moutpAdd(center, moutpScale(ringDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			fv := float64(j) / float64(minorSegs)
			phi := fv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := moutpNormalizeVec(moutpAdd(moutpScale(ringDir, cp), moutpScale(dir, sp)))
			pt := moutpAdd(ringCenter, moutpScale(nrm, minorR))
			sm.positions = append(sm.positions, math3d.Vec3{X: float32(pt.x), Y: float32(pt.y), Z: float32(pt.z)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nrm.x), Y: float32(nrm.y), Z: float32(nrm.z)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(fu), Y: float32(fv)})
		}
	}

	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
}

func moutpAddDish(sm *moutpSubmesh, center, dir moutpVec3, radius, depth float64, segs, rings int) {
	dir = moutpNormalizeVec(dir)
	u, v := moutpOrthonormalBasis(dir)
	thick := 0.045

	ringPt := func(rFrac, ang, zOff float64) moutpVec3 {
		rr := rFrac * radius
		zz := depth*rFrac*rFrac + zOff
		rad := moutpAdd(moutpScale(u, math.Cos(ang)), moutpScale(v, math.Sin(ang)))
		return moutpAdd(center, moutpAdd(moutpScale(rad, rr), moutpScale(dir, zz)))
	}

	for j := 0; j < rings; j++ {
		r0 := float64(j) / float64(rings)
		r1 := float64(j+1) / float64(rings)
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2.0 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
			// Front concave face.
			p00 := ringPt(r0, a0, 0)
			p10 := ringPt(r1, a0, 0)
			p11 := ringPt(r1, a1, 0)
			p01 := ringPt(r0, a1, 0)
			if j == 0 {
				moutpAddTri(sm, p00, p10, p11)
			} else {
				moutpAddQuad(sm, p00, p10, p11, p01, 0.25, 0.25)
			}
			// Back convex face.
			b00 := ringPt(r0, a0, -thick)
			b10 := ringPt(r1, a0, -thick)
			b11 := ringPt(r1, a1, -thick)
			b01 := ringPt(r0, a1, -thick)
			if j == 0 {
				moutpAddTri(sm, b00, b11, b10)
			} else {
				moutpAddQuad(sm, b00, b01, b11, b10, 0.25, 0.25)
			}
			// Rim band.
			if j == rings-1 {
				moutpAddQuad(sm, p10, b10, b11, p11, 0.2, thick)
			}
		}
	}
}

func moutpAddSandbag(sm *moutpSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	// Pillowed ellipsoid-like sandbag rotated by yaw around Y.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	segs, rings := 10, 5
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	base := uint32(len(sm.positions))

	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			// Slightly boxy superellipsoid shaping for stacked sandbag realism.
			lx := moutpSignedPow(sp*ct, 0.72) * hx
			ly := moutpSignedPow(cp, 0.78) * hy
			lz := moutpSignedPow(sp*st, 0.72) * hz

			wx := cx + lx*cosY + lz*sinY
			wy := cy + ly
			wz := cz - lx*sinY + lz*cosY

			nx0, ny0, nz0 := sp*ct/hx, cp/hy, sp*st/hz
			nx := nx0*cosY + nz0*sinY
			ny := ny0
			nz := -nx0*sinY + nz0*cosY
			nx, ny, nz = moutpNormalize3(nx, ny, nz)

			sm.positions = append(sm.positions, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.indices = append(sm.indices, a, b, d, a, d, c)
		}
	}
}

func moutpAddExtrudedX(sm *moutpSubmesh, profile [][2]float64, x0, x1 float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}
	length := x1 - x0
	// Side quads around perimeter (profile is CCW in (Z, Y) plane).
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := profile[i][0], profile[i][1]
		z1, y1 := profile[j][0], profile[j][1]
		segLen := math.Hypot(z1-z0, y1-y0)
		moutpAddQuad(sm,
			moutpVec3{x0, y0, z0},
			moutpVec3{x1, y0, z0},
			moutpVec3{x1, y1, z1},
			moutpVec3{x0, y1, z1},
			length, segLen)
	}
	// End caps using centroid fan (valid for convex profiles).
	cz, cy := 0.0, 0.0
	for _, p := range profile {
		cz += p[0]
		cy += p[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	// +X cap
	cPlus := moutpVec3{x1, cy, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		moutpAddTri(sm,
			cPlus,
			moutpVec3{x1, profile[j][1], profile[j][0]},
			moutpVec3{x1, profile[i][1], profile[i][0]})
	}
	// -X cap
	cMinus := moutpVec3{x0, cy, cz}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		moutpAddTri(sm,
			cMinus,
			moutpVec3{x0, profile[i][1], profile[i][0]},
			moutpVec3{x0, profile[j][1], profile[j][0]})
	}
}

func moutpExpandProfile(profile [][2]float64, cz, cy, delta float64) [][2]float64 {
	out := make([][2]float64, len(profile))
	for i, p := range profile {
		dz, dy := p[0]-cz, p[1]-cy
		l := math.Hypot(dz, dy)
		if l < 1e-6 {
			out[i] = p
			continue
		}
		out[i] = [2]float64{p[0] + dz/l*delta, p[1] + dy/l*delta}
	}
	return out
}

func moutpAddCorrugatedQuonset(sm *moutpSubmesh, baseY, halfW, archH, z0, z1 float64, archSegs, corrSteps int, corrAmp, thick float64) {
	outerPt := func(s, t float64) moutpVec3 {
		ang := s * math.Pi // 0 (+X) -> pi (-X)
		z := z0 + t*(z1-z0)
		wave := math.Sin(t*float64(corrSteps)*2.0*math.Pi) * corrAmp
		rx := halfW + wave
		ry := archH + wave
		return moutpVec3{math.Cos(ang) * rx, baseY + math.Sin(ang)*ry, z}
	}
	innerPt := func(s, t float64) moutpVec3 {
		ang := s * math.Pi
		z := z0 + t*(z1-z0)
		rx := math.Max(0.1, halfW-thick)
		ry := math.Max(0.1, archH-thick)
		return moutpVec3{math.Cos(ang) * rx, baseY + math.Sin(ang)*ry, z}
	}

	zSteps := corrSteps * 2
	for iz := 0; iz < zSteps; iz++ {
		t0 := float64(iz) / float64(zSteps)
		t1 := float64(iz+1) / float64(zSteps)
		for ia := 0; ia < archSegs; ia++ {
			s0 := float64(ia) / float64(archSegs)
			s1 := float64(ia+1) / float64(archSegs)

			o00 := outerPt(s0, t0)
			o10 := outerPt(s1, t0)
			o11 := outerPt(s1, t1)
			o01 := outerPt(s0, t1)
			moutpAddQuad(sm, o00, o10, o11, o01, 0.25, 0.25)

			in00 := innerPt(s0, t0)
			in10 := innerPt(s1, t0)
			in11 := innerPt(s1, t1)
			in01 := innerPt(s0, t1)
			moutpAddQuad(sm, in10, in00, in01, in11, 0.25, 0.25)
		}
	}

	// Front and rear arch rim caps.
	for ia := 0; ia < archSegs; ia++ {
		s0 := float64(ia) / float64(archSegs)
		s1 := float64(ia+1) / float64(archSegs)
		moutpAddQuad(sm, outerPt(s0, 1), outerPt(s1, 1), innerPt(s1, 1), innerPt(s0, 1), thick, 0.2)
		moutpAddQuad(sm, innerPt(s0, 0), innerPt(s1, 0), outerPt(s1, 0), outerPt(s0, 0), thick, 0.2)
	}
}

func moutpAddQuonsetArchRib(sm *moutpSubmesh, baseY, halfW, archH, zCenter, ribDepth, ribThick float64, segs int) {
	z0 := zCenter - ribDepth*0.5
	z1 := zCenter + ribDepth*0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		o0 := moutpVec3{math.Cos(a0) * (halfW + ribThick), baseY + math.Sin(a0)*(archH+ribThick), z0}
		o1 := moutpVec3{math.Cos(a1) * (halfW + ribThick), baseY + math.Sin(a1)*(archH+ribThick), z0}
		o0b := moutpVec3{o0.x, o0.y, z1}
		o1b := moutpVec3{o1.x, o1.y, z1}

		in0 := moutpVec3{math.Cos(a0) * halfW, baseY + math.Sin(a0)*archH, z0}
		in1 := moutpVec3{math.Cos(a1) * halfW, baseY + math.Sin(a1)*archH, z0}
		in0b := moutpVec3{in0.x, in0.y, z1}
		in1b := moutpVec3{in1.x, in1.y, z1}

		moutpAddQuad(sm, o0, o1, o1b, o0b, 0.2, ribDepth)
		moutpAddQuad(sm, in0, in1, o1, o0, ribThick, 0.2)
		moutpAddQuad(sm, o0b, o1b, in1b, in0b, ribThick, 0.2)
	}
}

func moutpAddQuonsetEndWall(sm *moutpSubmesh, baseY, halfW, archH, zCenter, thick float64, segs int) {
	zF := zCenter + thick*0.5
	zB := zCenter - thick*0.5
	cF := moutpVec3{0, baseY, zF}
	cB := moutpVec3{0, baseY, zB}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * math.Pi
		a1 := float64(i+1) / float64(segs) * math.Pi
		x0, y0 := math.Cos(a0)*halfW, baseY+math.Sin(a0)*archH
		x1, y1 := math.Cos(a1)*halfW, baseY+math.Sin(a1)*archH
		moutpAddTri(sm, cF, moutpVec3{x0, y0, zF}, moutpVec3{x1, y1, zF})
		moutpAddTri(sm, cB, moutpVec3{x1, y1, zB}, moutpVec3{x0, y0, zB})
	}
}

func moutpAddQuad(sm *moutpSubmesh, a, b, c, d moutpVec3, uScale, vScale float64) {
	nx, ny, nz := moutpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func moutpAddTri(sm *moutpSubmesh, a, b, c moutpVec3) {
	nx, ny, nz := moutpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, color, PRNG, and IO helpers
// ---------------------------------------------------------------------------

func moutpAdd(a, b moutpVec3) moutpVec3           { return moutpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func moutpSub(a, b moutpVec3) moutpVec3           { return moutpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func moutpScale(a moutpVec3, s float64) moutpVec3 { return moutpVec3{a.x * s, a.y * s, a.z * s} }
func moutpLen(a moutpVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func moutpLerp(a, b moutpVec3, t float64) moutpVec3 {
	return moutpVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func moutpCross(a, b moutpVec3) moutpVec3 {
	return moutpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func moutpOrthonormalBasis(dir moutpVec3) (moutpVec3, moutpVec3) {
	ref := moutpVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = moutpVec3{1, 0, 0}
	}
	u := moutpNormalizeVec(moutpCross(ref, dir))
	v := moutpNormalizeVec(moutpCross(dir, u))
	return u, v
}

func moutpNormalizeVec(v moutpVec3) moutpVec3 {
	nx, ny, nz := moutpNormalize3(v.x, v.y, v.z)
	return moutpVec3{nx, ny, nz}
}

func moutpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func moutpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return moutpNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func moutpSignedPow(v, p float64) float64 {
	if v < 0 {
		return -math.Pow(-v, p)
	}
	return math.Pow(v, p)
}

func moutpHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		moutpSRGBToLinear(float64(r) / 255.0),
		moutpSRGBToLinear(float64(g) / 255.0),
		moutpSRGBToLinear(float64(b) / 255.0),
	}
}

func moutpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func moutpVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func moutpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func moutpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// moutpRNG is a deterministic xorshift64* PRNG.
type moutpRNG struct {
	state uint64
}

func moutpNewRNG(seed int64) *moutpRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &moutpRNG{state: s}
}

func (r *moutpRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *moutpRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func moutpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshoutpost-*.tmp")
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
