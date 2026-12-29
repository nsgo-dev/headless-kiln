package meshst

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mstmDefaultStyle         = "mill"
	mstmDefaultFlywheelAngle = 0.0
	mstmDefaultGlow          = true
	mstmDefaultSeed          = int64(1)

	mstmFireEmissiveScale = float32(3.6)
	mstmArcEmissiveScale  = float32(4.0)
)

var MeshsteamengineCommand = &clikit.Command{
	Name:    "meshsteamengine",
	Summary: "Generate procedural Victorian stationary mill steam engine, wheeled traction engine, and steampunk dynamo turbine GLBs",
	Define:  mstmDefine,
}

type mstmOptions struct {
	Style         string
	Width         float64
	Depth         float64
	Height        float64
	FlywheelAngle float64
	Glow          bool
	Seed          int64
}

type mstmReport struct {
	Output        string     `json:"output,omitempty"`
	Style         string     `json:"style"`
	Width         float64    `json:"width"`
	Depth         float64    `json:"depth"`
	Height        float64    `json:"height"`
	FlywheelAngle float64    `json:"flywheelAngle"`
	Glow          bool       `json:"glow"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Materials     int        `json:"materials"`
	Submeshes     int        `json:"submeshes"`
	HasEmissive   bool       `json:"hasEmissive"`
	Bytes         int        `json:"bytes,omitempty"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mstmResult struct {
	clikit.Result
	mstmReport
}

func mstmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath       string
		style         string
		width         float64
		depth         float64
		height        float64
		flywheelAngle float64
		glow          bool
		seed          int64
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstmDefaultStyle, "steam engine `style`: mill, traction, or dynamo")
	fs.Float64Var(&width, "width", 0, "optional overall `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional overall `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall `height` along Y in meters (0 uses style default)")
	fs.Float64Var(&flywheelAngle, "flywheel-angle", mstmDefaultFlywheelAngle, "flywheel and crank rotation `angle` in degrees")
	fs.BoolVar(&glow, "lit", mstmDefaultGlow, "include emissive firebox embers or dynamo arc-lamp glow")
	fs.Int64Var(&seed, "seed", mstmDefaultSeed, "deterministic PRNG `seed` for rivet, coal, and pipe variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh steamengine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh steamengine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mstmValidStyle(style) {
			return clikit.Usagef("-style must be mill, traction, or dynamo, got %q", style)
		}
		if !mstmIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mstmIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mstmIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mstmIsFinite(flywheelAngle) {
			return clikit.Usagef("-flywheel-angle must be finite, got %v", flywheelAngle)
		}

		opts := mstmOptions{
			Style:         style,
			Width:         width,
			Depth:         depth,
			Height:        height,
			FlywheelAngle: flywheelAngle,
			Glow:          glow,
			Seed:          seed,
		}
		rep, err := mstmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsteamengine"},
			mstmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, angle=%.1fdeg, glow=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height,
				rep.FlywheelAngle, rep.Glow, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mstmValidStyle(s string) bool {
	switch s {
	case "mill", "traction", "dynamo":
		return true
	default:
		return false
	}
}

type mstmMats struct {
	enamelIron    *mstmSubmesh
	darkIron      *mstmSubmesh
	polishedSteel *mstmSubmesh
	brass         *mstmSubmesh
	copper        *mstmSubmesh
	brick         *mstmSubmesh
	stone         *mstmSubmesh
	glow          *mstmSubmesh
}

func mstmBuild(opts mstmOptions) (*scenemodel.Built, mstmReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstmDefaultStyle
	}
	if !mstmValidStyle(style) {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: unknown style %q", opts.Style)
	}
	if !mstmIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mstmIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mstmIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mstmIsFinite(opts.FlywheelAngle) {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: flywheel-angle must be finite, got %v", opts.FlywheelAngle)
	}

	cfg := mstmOptions{
		Style:         style,
		Width:         opts.Width,
		Depth:         opts.Depth,
		Height:        opts.Height,
		FlywheelAngle: opts.FlywheelAngle,
		Glow:          opts.Glow,
		Seed:          opts.Seed,
	}

	mats := &mstmMats{
		enamelIron:    &mstmSubmesh{},
		darkIron:      &mstmSubmesh{},
		polishedSteel: &mstmSubmesh{},
		brass:         &mstmSubmesh{},
		copper:        &mstmSubmesh{},
		brick:         &mstmSubmesh{},
		stone:         &mstmSubmesh{},
		glow:          &mstmSubmesh{},
	}
	rng := mstmNewRNG(cfg.Seed)

	switch cfg.Style {
	case "mill":
		mstmBuildMill(cfg, rng, mats)
	case "traction":
		mstmBuildTraction(cfg, rng, mats)
	case "dynamo":
		mstmBuildDynamo(cfg, rng, mats)
	}

	allSubs := []*mstmSubmesh{
		mats.enamelIron,
		mats.darkIron,
		mats.polishedSteel,
		mats.brass,
		mats.copper,
		mats.brick,
		mats.stone,
		mats.glow,
	}

	// Compute natural bounds and apply optional per-axis dimension overrides.
	bMin, bMax := mstmComputeBounds(allSubs)
	natW := bMax[0] - bMin[0]
	natH := bMax[1] - bMin[1]
	natD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if cfg.Width > 0 && natW > 1e-6 {
		sx = cfg.Width / natW
	}
	if cfg.Height > 0 && natH > 1e-6 {
		sy = cfg.Height / natH
	}
	if cfg.Depth > 0 && natD > 1e-6 {
		sz = cfg.Depth / natD
	}
	if math.Abs(sx-1.0) > 1e-9 || math.Abs(sy-1.0) > 1e-9 || math.Abs(sz-1.0) > 1e-9 {
		cx := 0.5 * (bMin[0] + bMax[0])
		cz := 0.5 * (bMin[2] + bMax[2])
		invSx, invSy, invSz := 1.0/sx, 1.0/sy, 1.0/sz
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X = float32((float64(sm.positions[i].X)-cx)*sx + cx)
				sm.positions[i].Y = float32((float64(sm.positions[i].Y) - bMin[1]) * sy)
				sm.positions[i].Z = float32((float64(sm.positions[i].Z)-cz)*sz + cz)
				nx := float64(sm.normals[i].X) * invSx
				ny := float64(sm.normals[i].Y) * invSy
				nz := float64(sm.normals[i].Z) * invSz
				nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nl > 1e-12 {
					sm.normals[i] = math3d.Vec3{
						X: float32(nx / nl),
						Y: float32(ny / nl),
						Z: float32(nz / nl),
					}
				}
			}
		}
	}

	// Ground cleanly on Y = 0 and center X/Z around origin.
	bMin, bMax = mstmComputeBounds(allSubs)
	shiftX := -0.5 * (bMin[0] + bMax[0])
	shiftY := -bMin[1]
	shiftZ := -0.5 * (bMin[2] + bMax[2])
	if math.Abs(shiftX) > 1e-6 || math.Abs(shiftY) > 1e-6 || math.Abs(shiftZ) > 1e-6 {
		fx, fy, fz := float32(shiftX), float32(shiftY), float32(shiftZ)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X += fx
				sm.positions[i].Y += fy
				sm.positions[i].Z += fz
			}
		}
	}

	mustHex := func(h string) [3]float64 {
		c, err := mstmParseHexLinear(h)
		if err != nil {
			panic(err)
		}
		return c
	}

	glowColor := mustHex("#ff5a18")
	glowScale := mstmFireEmissiveScale
	if cfg.Style == "dynamo" {
		glowColor = mustHex("#38d4ff")
		glowScale = mstmArcEmissiveScale
	}

	enamelColor := mustHex("#1f4a36")
	if cfg.Style == "traction" {
		enamelColor = mustHex("#1c4430")
	} else if cfg.Style == "dynamo" {
		enamelColor = mustHex("#213d3b")
	}

	type mstmSlot struct {
		name      string
		sub       *mstmSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mstmSlot{
		{
			name:      "steam_enamel_iron",
			sub:       mats.enamelIron,
			color:     enamelColor,
			roughness: 0.36,
			metallic:  0.52,
		},
		{
			name:      "steam_dark_iron",
			sub:       mats.darkIron,
			color:     mustHex("#25282c"),
			roughness: 0.62,
			metallic:  0.78,
		},
		{
			name:      "steam_polished_steel",
			sub:       mats.polishedSteel,
			color:     mustHex("#c8cfd6"),
			roughness: 0.20,
			metallic:  0.94,
		},
		{
			name:      "steam_burnished_brass",
			sub:       mats.brass,
			color:     mustHex("#cfa042"),
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "steam_copper_pipe",
			sub:       mats.copper,
			color:     mustHex("#b8633a"),
			roughness: 0.32,
			metallic:  0.90,
		},
		{
			name:      "steam_brick_plinth",
			sub:       mats.brick,
			color:     mustHex("#8c4230"),
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "steam_stone_ceramic",
			sub:       mats.stone,
			color:     mustHex("#a8a296"),
			roughness: 0.78,
			metallic:  0.04,
		},
		{
			name:      "steam_emissive_glow",
			sub:       mats.glow,
			color:     glowColor,
			roughness: 0.18,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(glowColor[0]) * glowScale,
				Y: float32(glowColor[1]) * glowScale,
				Z: float32(glowColor[2]) * glowScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("steam_engine")
	if err := root.AddChild(node); err != nil {
		return nil, mstmReport{}, fmt.Errorf("gen mesh steamengine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"steam_engine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "steam_engine",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin, bMax = mstmComputeBounds(allSubs)
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	bMin = mstmCleanVec3(bMin)
	bMax = mstmCleanVec3(bMax)
	rep := mstmReport{
		Style:         cfg.Style,
		Width:         mstmCleanZero(bMax[0] - bMin[0]),
		Depth:         mstmCleanZero(bMax[2] - bMin[2]),
		Height:        mstmCleanZero(bMax[1] - bMin[1]),
		FlywheelAngle: cfg.FlywheelAngle,
		Glow:          cfg.Glow,
		Seed:          cfg.Seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     len(parts),
		Submeshes:     len(parts),
		HasEmissive:   hasEmissive,
		BoundsMin:     bMin,
		BoundsMax:     bMax,
	}
	return built, rep, nil
}

func mstmWriteGLB(outPath string, opts mstmOptions) (mstmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstmReport{}, errors.New("gen mesh steamengine: output path is required")
	}
	built, rep, err := mstmBuild(opts)
	if err != nil {
		return mstmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstmReport{}, fmt.Errorf("gen mesh steamengine: export glb: %w", err)
	}
	if err := mstmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstmReport{}, fmt.Errorf("gen mesh steamengine: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Style 1: Victorian Stationary Mill Steam Engine & Flywheel ---

func mstmBuildMill(cfg mstmOptions, rng *mstmRNG, mats *mstmMats) {
	theta := mstmDegToRad(cfg.FlywheelAngle)
	// Subtle deterministic seed variation for boiler/pipe details.
	pipeOffset := (rng.float64() - 0.5) * 0.04

	// 1. Stepped brick-and-stone foundation plinth (Y: 0.0 .. 0.62).
	mstmAddBox(mats.brick, mstmVec3{-1.65, 0.0, -0.92}, mstmVec3{1.55, 0.44, 0.92})
	// Corner brick pilasters for masonry relief.
	for _, sx := range []float64{-1.68, 1.48} {
		for _, sz := range []float64{-0.95, 0.77} {
			mstmAddBox(mats.brick, mstmVec3{sx, 0.0, sz}, mstmVec3{sx + 0.14, 0.46, sz + 0.18})
		}
	}
	// Recessed brick panels along front and back plinth faces.
	for _, zFace := range []float64{-0.935, 0.91} {
		mstmAddBox(mats.brick, mstmVec3{-1.35, 0.08, zFace}, mstmVec3{-0.25, 0.36, zFace + 0.025})
		mstmAddBox(mats.brick, mstmVec3{0.05, 0.08, zFace}, mstmVec3{1.15, 0.36, zFace + 0.025})
	}
	// Dressed stone plinth capstone with slight overhang (Y: 0.44 .. 0.60).
	mstmAddBox(mats.stone, mstmVec3{-1.72, 0.44, -0.98}, mstmVec3{1.62, 0.60, 0.98})
	// Flywheel pit curb rails on the +Z side of the plinth.
	mstmAddBox(mats.darkIron, mstmVec3{0.18, 0.60, 0.34}, mstmVec3{1.52, 0.66, 0.44})
	mstmAddBox(mats.darkIron, mstmVec3{0.18, 0.60, 0.76}, mstmVec3{1.52, 0.66, 0.86})
	// Corner iron anchor plates and bolts.
	for _, bx := range []float64{-1.54, -0.35, 0.45, 1.42} {
		for _, bz := range []float64{-0.82, 0.82} {
			mstmAddBox(mats.darkIron, mstmVec3{bx - 0.06, 0.60, bz - 0.06}, mstmVec3{bx + 0.06, 0.63, bz + 0.06})
			mstmAddCylinder(mats.polishedSteel, mstmVec3{bx, 0.63, bz}, mstmVec3{bx, 0.68, bz}, 0.022, 0.022, 8, false, true)
		}
	}

	// Small hearth / steam-trap firebox inspection grate set into -X plinth end.
	mstmAddBox(mats.darkIron, mstmVec3{-1.70, 0.06, -0.32}, mstmVec3{-1.62, 0.38, 0.32})
	for i := 0; i < 5; i++ {
		zBar := -0.22 + float64(i)*0.11
		mstmAddBox(mats.darkIron, mstmVec3{-1.73, 0.10, zBar - 0.015}, mstmVec3{-1.68, 0.34, zBar + 0.015})
	}
	if cfg.Glow {
		mstmAddBox(mats.glow, mstmVec3{-1.69, 0.11, -0.26}, mstmVec3{-1.65, 0.33, 0.26})
	}

	// 2. Heavy forest-green cast-iron engine bedplate (Y: 0.60 .. 0.88).
	const engineZ = -0.18
	const axisY = 1.24
	mstmAddBox(mats.enamelIron, mstmVec3{-1.48, 0.60, engineZ - 0.36}, mstmVec3{1.28, 0.74, engineZ + 0.36})
	// Raised central girder beam connecting cylinder saddle to main bearing.
	mstmAddBox(mats.enamelIron, mstmVec3{-1.38, 0.74, engineZ - 0.20}, mstmVec3{1.15, 0.88, engineZ + 0.20})
	// Side stiffening ribs along the bedplate.
	for _, rx := range []float64{-1.20, -0.65, -0.10, 0.45, 1.00} {
		mstmAddBox(mats.enamelIron, mstmVec3{rx - 0.03, 0.74, engineZ - 0.33}, mstmVec3{rx + 0.03, 0.85, engineZ + 0.33})
	}

	// 3. Horizontal brass-lagged steam cylinder at -X (X: -1.36 .. -0.52).
	const cylX0 = -1.36
	const cylX1 = -0.52
	const cylR = 0.31
	// Cylinder cradle feet on bedplate.
	mstmAddBox(mats.enamelIron, mstmVec3{cylX0 + 0.06, 0.84, engineZ - 0.28}, mstmVec3{cylX1 - 0.06, 1.06, engineZ + 0.28})
	// Main enameled cylinder jacket.
	mstmAddCylinder(mats.enamelIron, mstmVec3{cylX0, axisY, engineZ}, mstmVec3{cylX1, axisY, engineZ}, cylR, cylR, 28, true, true)
	// Gleaming brass lagging bands wrapping the barrel.
	for _, bx := range []float64{-1.24, -1.04, -0.84, -0.64} {
		mstmAddCylinder(mats.brass, mstmVec3{bx - 0.035, axisY, engineZ}, mstmVec3{bx + 0.035, axisY, engineZ}, cylR+0.012, cylR+0.012, 28, true, true)
	}
	// Cast-iron bolted front and rear cylinder heads with perimeter bolt rings.
	mstmAddCylinder(mats.darkIron, mstmVec3{cylX0 - 0.06, axisY, engineZ}, mstmVec3{cylX0 + 0.02, axisY, engineZ}, cylR+0.045, cylR+0.045, 28, true, true)
	mstmAddCylinder(mats.darkIron, mstmVec3{cylX1 - 0.02, axisY, engineZ}, mstmVec3{cylX1 + 0.06, axisY, engineZ}, cylR+0.045, cylR+0.045, 28, true, true)
	mstmAddRivetRing(mats.polishedSteel, mstmVec3{cylX0 - 0.065, axisY, engineZ}, mstmVec3{1, 0, 0}, cylR+0.018, 0.014, 12)
	mstmAddRivetRing(mats.polishedSteel, mstmVec3{cylX1 + 0.065, axisY, engineZ}, mstmVec3{1, 0, 0}, cylR+0.018, 0.014, 12)
	// Brass stuffing box & gland nut at front cylinder head.
	mstmAddCylinder(mats.brass, mstmVec3{cylX1 + 0.06, axisY, engineZ}, mstmVec3{cylX1 + 0.16, axisY, engineZ}, 0.085, 0.072, 16, false, true)
	mstmAddCylinder(mats.brass, mstmVec3{cylX1 + 0.14, axisY, engineZ}, mstmVec3{cylX1 + 0.19, axisY, engineZ}, 0.095, 0.095, 6, true, true)

	// Side steam chest / slide-valve housing on -Z face of cylinder.
	mstmAddBox(mats.enamelIron, mstmVec3{-1.22, axisY - 0.17, engineZ - 0.44}, mstmVec3{-0.66, axisY + 0.17, engineZ - 0.24})
	mstmAddBox(mats.darkIron, mstmVec3{-1.18, axisY - 0.14, engineZ - 0.47}, mstmVec3{-0.70, axisY + 0.14, engineZ - 0.43})
	// Brass sight-feed oiler cup atop the cylinder.
	mstmAddCylinder(mats.brass, mstmVec3{-0.94, axisY + cylR, engineZ}, mstmVec3{-0.94, axisY + cylR + 0.08, engineZ}, 0.022, 0.022, 12, false, false)
	mstmAddCylinder(mats.brass, mstmVec3{-0.94, axisY + cylR + 0.08, engineZ}, mstmVec3{-0.94, axisY + cylR + 0.18, engineZ}, 0.052, 0.044, 16, true, true)
	mstmAddSphere(mats.brass, mstmVec3{-0.94, axisY + cylR + 0.20, engineZ}, 0.026, 12, 8)

	// 4. Sliding crosshead, twin guide bars, and articulated connecting rod.
	const crankX = 0.88
	const crankR = 0.24
	const rodLen = 0.96
	sinT, cosT := math.Sin(theta), math.Cos(theta)
	crankPinX := crankX + crankR*cosT
	crankPinY := axisY + crankR*sinT
	dy := crankPinY - axisY
	dxRod := math.Sqrt(math.Max(0.01, rodLen*rodLen-dy*dy))
	crossX := crankPinX - dxRod

	// Twin machined steel crosshead slide bars & cast-iron stanchion frames.
	mstmAddBox(mats.enamelIron, mstmVec3{-0.40, 0.86, engineZ - 0.16}, mstmVec3{0.26, 0.96, engineZ + 0.16})
	mstmAddBox(mats.enamelIron, mstmVec3{0.18, 0.86, engineZ - 0.15}, mstmVec3{0.28, axisY + 0.18, engineZ + 0.15})
	mstmAddBox(mats.polishedSteel, mstmVec3{-0.44, axisY + 0.11, engineZ - 0.07}, mstmVec3{0.26, axisY + 0.15, engineZ + 0.07})
	mstmAddBox(mats.polishedSteel, mstmVec3{-0.44, axisY - 0.15, engineZ - 0.07}, mstmVec3{0.26, axisY - 0.11, engineZ + 0.07})

	// Polished steel piston rod from stuffing box to crosshead.
	mstmAddCylinder(mats.polishedSteel, mstmVec3{cylX1 + 0.16, axisY, engineZ}, mstmVec3{crossX, axisY, engineZ}, 0.036, 0.036, 14, false, false)
	// Crosshead slipper block & brass wrist-pin bosses.
	mstmAddBox(mats.darkIron, mstmVec3{crossX - 0.09, axisY - 0.11, engineZ - 0.09}, mstmVec3{crossX + 0.09, axisY + 0.11, engineZ + 0.09})
	mstmAddBox(mats.brass, mstmVec3{crossX - 0.11, axisY + 0.09, engineZ - 0.08}, mstmVec3{crossX + 0.11, axisY + 0.125, engineZ + 0.08})
	mstmAddBox(mats.brass, mstmVec3{crossX - 0.11, axisY - 0.125, engineZ - 0.08}, mstmVec3{crossX + 0.11, axisY - 0.09, engineZ + 0.08})
	mstmAddCylinder(mats.brass, mstmVec3{crossX, axisY, engineZ - 0.11}, mstmVec3{crossX, axisY, engineZ + 0.11}, 0.046, 0.046, 14, true, true)

	// Tapered polished steel connecting rod from crosshead to crank pin.
	pCross := mstmVec3{crossX, axisY, engineZ}
	pCrank := mstmVec3{crankPinX, crankPinY, engineZ}
	mstmAddCylinder(mats.polishedSteel, pCross, pCrank, 0.032, 0.044, 14, true, true)
	// Brass big-end bearing strap at crank pin.
	mstmAddCylinder(mats.brass, mstmVec3{crankPinX, crankPinY, engineZ - 0.08}, mstmVec3{crankPinX, crankPinY, engineZ + 0.08}, 0.068, 0.068, 16, true, true)
	mstmAddCylinder(mats.polishedSteel, mstmVec3{crankPinX, crankPinY, engineZ - 0.10}, mstmVec3{crankPinX, crankPinY, engineZ + 0.14}, 0.038, 0.038, 14, true, true)

	// Counterweighted cast-iron crank disc / web on crankshaft.
	crankCenter := mstmVec3{crankX, axisY, engineZ + 0.12}
	crankDir := mstmNorm(mstmSub(mstmVec3{crankPinX, crankPinY, engineZ + 0.12}, crankCenter))
	crankPerp := mstmVec3{-crankDir.y, crankDir.x, 0}
	mstmAddOrientedBox(mats.darkIron,
		mstmAdd(crankCenter, mstmScale(crankDir, crankR*0.42)),
		crankDir, crankPerp, mstmVec3{0, 0, 1},
		crankR*1.45, 0.15, 0.08)
	// Counterweight lobe opposite the crank pin.
	mstmAddCylinder(mats.enamelIron,
		mstmAdd(crankCenter, mstmScale(crankDir, -0.10)),
		mstmAdd(mstmAdd(crankCenter, mstmScale(crankDir, -0.10)), mstmVec3{0, 0, 0.08}),
		0.19, 0.19, 18, true, true)

	// 5. Main pillow-block bearings and crankshaft.
	for _, bz := range []float64{engineZ + 0.24, engineZ + 0.96} {
		mstmAddBox(mats.enamelIron, mstmVec3{crankX - 0.22, 0.60, bz - 0.10}, mstmVec3{crankX + 0.22, axisY - 0.06, bz + 0.10})
		mstmAddCylinder(mats.enamelIron, mstmVec3{crankX, axisY, bz - 0.09}, mstmVec3{crankX, axisY, bz + 0.09}, 0.13, 0.13, 18, true, true)
		mstmAddBox(mats.brass, mstmVec3{crankX - 0.16, axisY + 0.06, bz - 0.08}, mstmVec3{crankX + 0.16, axisY + 0.14, bz + 0.08})
		// Bearing cap studs.
		for _, sx := range []float64{-0.11, 0.11} {
			mstmAddCylinder(mats.polishedSteel, mstmVec3{crankX + sx, axisY + 0.14, bz}, mstmVec3{crankX + sx, axisY + 0.20, bz}, 0.016, 0.016, 8, false, true)
		}
	}
	// Main horizontal steel crankshaft spanning crank web, bearings, and flywheel.
	mstmAddCylinder(mats.polishedSteel, mstmVec3{crankX, axisY, engineZ + 0.08}, mstmVec3{crankX, axisY, engineZ + 1.08}, 0.072, 0.072, 18, true, true)

	// 6. Giant spoked cast-iron flywheel centered at (crankX, axisY, engineZ + 0.62).
	fwCenter := mstmVec3{crankX, axisY, engineZ + 0.62}
	mstmAddSpokedWheel(mats.enamelIron, mats.polishedSteel, mats.darkIron, fwCenter, mstmVec3{0, 0, 1}, 0.96, 0.80, 0.22, 0.18, 6, theta, true, false)

	// 7. Spinning Watt centrifugal flyball governor mounted on a pedestal column beside the bedplate.
	govBase := mstmVec3{-0.26, 0.74, engineZ + 0.34}
	mstmAddGovernor(mats, govBase, 1.0, theta*2.0)

	// 8. Copper steam feed pipes, exhaust pipe, throttle handwheel & Bourdon pressure gauge.
	intakePts := []mstmVec3{
		{-1.42, 0.60, engineZ - 0.56},
		{-1.42, 1.68 + pipeOffset, engineZ - 0.56},
		{-0.96, 1.82 + pipeOffset, engineZ - 0.40},
		{-0.94, axisY + cylR - 0.02, engineZ - 0.28},
	}
	mstmAddTube(mats.copper, intakePts, 0.044, 14)
	// Brass pipe flanges along intake.
	mstmAddCylinder(mats.brass, mstmVec3{-1.42, 0.60, engineZ - 0.56}, mstmVec3{-1.42, 0.66, engineZ - 0.56}, 0.085, 0.085, 14, true, true)
	mstmAddCylinder(mats.brass, mstmVec3{-1.42, 1.24, engineZ - 0.56}, mstmVec3{-1.42, 1.30, engineZ - 0.56}, 0.072, 0.072, 14, true, true)
	// Spoked brass throttle valve handwheel on intake riser.
	mstmAddValveHandwheel(mats, mstmVec3{-1.42, 1.36, engineZ - 0.56}, mstmVec3{0, 0, -1}, 0.14)

	// Copper exhaust pipe from rear of cylinder down into plinth.
	exhaustPts := []mstmVec3{
		{-1.12, axisY - 0.12, engineZ - 0.42},
		{-1.12, axisY - 0.12, engineZ - 0.68},
		{-1.12, 0.60, engineZ - 0.68},
	}
	mstmAddTube(mats.copper, exhaustPts, 0.038, 12)
	mstmAddCylinder(mats.brass, mstmVec3{-1.12, 0.60, engineZ - 0.68}, mstmVec3{-1.12, 0.65, engineZ - 0.68}, 0.074, 0.074, 14, true, true)

	// Brass Bourdon pressure gauge facing -Z on top of the steam chest.
	mstmAddPressureGauge(mats, mstmVec3{-0.76, axisY + 0.36, engineZ - 0.36}, mstmVec3{0, 0, -1}, 0.11)
}

// --- Style 2: Vintage Wheeled Agricultural Steam Traction Engine ---

func mstmBuildTraction(cfg mstmOptions, rng *mstmRNG, mats *mstmMats) {
	theta := mstmDegToRad(cfg.FlywheelAngle)

	const boilerY = 1.28
	const boilerR = 0.44
	const rearWheelX = -0.96
	const rearWheelY = 0.78
	const rearWheelR = 0.78
	const frontWheelX = 1.24
	const frontWheelY = 0.48
	const frontWheelR = 0.48

	// 1. Horizontal riveted dark-iron boiler barrel (X: -0.78 .. 0.92).
	mstmAddCylinder(mats.darkIron, mstmVec3{-0.78, boilerY, 0}, mstmVec3{0.92, boilerY, 0}, boilerR, boilerR, 28, true, true)
	// Brass boiler strapping bands and circumferential rivet rings.
	for _, bx := range []float64{-0.52, -0.04, 0.44, 0.84} {
		mstmAddCylinder(mats.brass, mstmVec3{bx - 0.025, boilerY, 0}, mstmVec3{bx + 0.025, boilerY, 0}, boilerR+0.012, boilerR+0.012, 28, true, true)
		mstmAddRivetRing(mats.darkIron, mstmVec3{bx + 0.08, boilerY, 0}, mstmVec3{1, 0, 0}, boilerR+0.010, 0.013, 18)
	}

	// Forward smokebox (X: 0.92 .. 1.44) with hinged door and locking dart.
	mstmAddCylinder(mats.darkIron, mstmVec3{0.92, boilerY, 0}, mstmVec3{1.44, boilerY, 0}, boilerR+0.03, boilerR+0.03, 28, true, true)
	mstmAddCylinder(mats.darkIron, mstmVec3{1.44, boilerY, 0}, mstmVec3{1.50, boilerY, 0}, boilerR-0.06, boilerR-0.12, 24, false, true)
	// Smokebox locking dart wheel and brass hinges.
	mstmAddTorus(mats.brass, mstmVec3{1.53, boilerY, 0}, mstmVec3{1, 0, 0}, 0.075, 0.014, 16, 8)
	mstmAddCylinder(mats.polishedSteel, mstmVec3{1.48, boilerY, 0}, mstmVec3{1.56, boilerY, 0}, 0.022, 0.022, 10, false, true)
	for _, hy := range []float64{-0.18, 0.18} {
		mstmAddBox(mats.brass, mstmVec3{1.42, boilerY + hy - 0.025, -0.34}, mstmVec3{1.49, boilerY + hy + 0.025, -0.20})
	}

	// Front brass headlamp on smokebox bracket.
	mstmAddBox(mats.darkIron, mstmVec3{1.42, boilerY + 0.24, -0.04}, mstmVec3{1.60, boilerY + 0.28, 0.04})
	mstmAddCylinder(mats.brass, mstmVec3{1.54, boilerY + 0.36, 0}, mstmVec3{1.68, boilerY + 0.36, 0}, 0.095, 0.11, 16, true, true)
	if cfg.Glow {
		mstmAddCylinder(mats.glow, mstmVec3{1.67, boilerY + 0.36, 0}, mstmVec3{1.69, boilerY + 0.36, 0}, 0.088, 0.088, 16, false, true)
	}

	// 2. Tall flared smokestack / chimney rising from smokebox (X: 1.18).
	const stackX = 1.18
	mstmAddCylinder(mats.darkIron, mstmVec3{stackX, boilerY + boilerR - 0.04, 0}, mstmVec3{stackX, boilerY + boilerR + 0.14, 0}, 0.20, 0.14, 20, false, false)
	mstmAddCylinder(mats.darkIron, mstmVec3{stackX, boilerY + boilerR + 0.14, 0}, mstmVec3{stackX, 2.74, 0}, 0.135, 0.115, 20, false, false)
	// Flared cast-iron crown with burnished brass rim.
	mstmAddCylinder(mats.darkIron, mstmVec3{stackX, 2.74, 0}, mstmVec3{stackX, 2.94, 0}, 0.115, 0.20, 22, false, true)
	mstmAddTorus(mats.brass, mstmVec3{stackX, 2.94, 0}, mstmVec3{0, 1, 0}, 0.195, 0.028, 22, 10)
	mstmAddTorus(mats.brass, mstmVec3{stackX, 2.74, 0}, mstmVec3{0, 1, 0}, 0.125, 0.018, 20, 8)

	// 3. Rear rectangular Belpaire firebox wrapper (X: -1.36 .. -0.74).
	mstmAddBox(mats.enamelIron, mstmVec3{-1.36, 0.68, -0.44}, mstmVec3{-0.74, boilerY + 0.44, 0.44})
	// Ashpan & glowing firebox embers underneath.
	mstmAddBox(mats.darkIron, mstmVec3{-1.32, 0.48, -0.36}, mstmVec3{-0.78, 0.68, 0.36})
	if cfg.Glow {
		mstmAddBox(mats.glow, mstmVec3{-1.38, 0.78, -0.18}, mstmVec3{-1.34, 1.06, 0.18})
		mstmAddBox(mats.glow, mstmVec3{-1.30, 0.50, -0.28}, mstmVec3{-0.80, 0.58, 0.28})
	}
	// Firebox door frame on backhead.
	mstmAddBox(mats.darkIron, mstmVec3{-1.40, 0.74, -0.22}, mstmVec3{-1.35, 1.10, 0.22})

	// 4. Prominent brass steam dome, safety valves, and steam whistle atop boiler.
	const domeX = 0.22
	mstmAddCylinder(mats.brass, mstmVec3{domeX, boilerY + boilerR - 0.04, 0}, mstmVec3{domeX, boilerY + boilerR + 0.30, 0}, 0.19, 0.17, 22, false, false)
	mstmAddSphere(mats.brass, mstmVec3{domeX, boilerY + boilerR + 0.30, 0}, 0.17, 22, 12)
	// Twin spring safety valves and brass whistle.
	for _, sz := range []float64{-0.06, 0.06} {
		mstmAddCylinder(mats.brass, mstmVec3{domeX, boilerY + boilerR + 0.44, sz}, mstmVec3{domeX, boilerY + boilerR + 0.58, sz}, 0.028, 0.022, 12, false, true)
	}
	mstmAddCylinder(mats.brass, mstmVec3{-0.46, boilerY + boilerR, 0.18}, mstmVec3{-0.46, boilerY + boilerR + 0.28, 0.18}, 0.026, 0.026, 12, false, true)

	// 5. Top-mounted single-cylinder engine, overhead crankshaft, and side flywheel.
	const topY = boilerY + boilerR + 0.18
	mstmAddCylinder(mats.enamelIron, mstmVec3{-0.18, topY, 0}, mstmVec3{0.26, topY, 0}, 0.16, 0.16, 20, true, true)
	mstmAddCylinder(mats.brass, mstmVec3{-0.08, topY, 0}, mstmVec3{0.16, topY, 0}, 0.168, 0.168, 20, true, true)
	// Hornplates supporting overhead crankshaft at X = -0.92.
	for _, hz := range []float64{-0.46, 0.46} {
		mstmAddBox(mats.enamelIron, mstmVec3{-1.12, boilerY + 0.30, hz - 0.03}, mstmVec3{-0.72, topY + 0.12, hz + 0.03})
	}
	// Overhead crankshaft & piston/connecting rod.
	mstmAddCylinder(mats.polishedSteel, mstmVec3{-0.92, topY, -0.58}, mstmVec3{-0.92, topY, 0.66}, 0.044, 0.044, 14, true, true)
	mstmAddCylinder(mats.polishedSteel, mstmVec3{-0.92, topY, 0}, mstmVec3{-0.18, topY, 0}, 0.028, 0.028, 12, false, false)
	// Side spoked flywheel on +Z side of overhead crankshaft.
	mstmAddSpokedWheel(mats.enamelIron, mats.polishedSteel, mats.darkIron, mstmVec3{-0.92, topY, 0.58}, mstmVec3{0, 0, 1}, 0.46, 0.38, 0.11, 0.10, 6, theta, true, false)
	// Miniature brass Watt governor on -Z side of top cylinder.
	mstmAddGovernor(mats, mstmVec3{0.02, boilerY + boilerR - 0.02, -0.26}, 0.52, theta*2.0)

	// Copper steam pipe from dome to top cylinder and exhaust to chimney base.
	mstmAddTube(mats.copper, []mstmVec3{
		{domeX, boilerY + boilerR + 0.22, 0.15},
		{0.34, boilerY + boilerR + 0.22, 0.24},
		{0.10, topY, 0.16},
	}, 0.028, 10)
	mstmAddTube(mats.copper, []mstmVec3{
		{0.22, topY, 0.0},
		{0.72, topY + 0.04, 0.0},
		{stackX, boilerY + boilerR + 0.18, 0.0},
	}, 0.034, 12)

	// 6. Four massive spoked iron wheels (2 huge rear traction wheels + 2 smaller front steered wheels).
	// Rear axle and 2 huge rear wheels with diagonal traction strakes.
	mstmAddCylinder(mats.darkIron, mstmVec3{rearWheelX, rearWheelY, -0.96}, mstmVec3{rearWheelX, rearWheelY, 0.96}, 0.068, 0.068, 14, true, true)
	for _, wz := range []float64{-0.76, 0.76} {
		mstmAddSpokedWheel(mats.enamelIron, mats.darkIron, mats.brass, mstmVec3{rearWheelX, rearWheelY, wz}, mstmVec3{0, 0, 1}, rearWheelR, rearWheelR-0.09, 0.30, 0.16, 12, theta*0.5, false, true)
	}

	// Front boiler perch bracket, kingpin, steered axle, and 2 front wheels.
	mstmAddBox(mats.darkIron, mstmVec3{frontWheelX - 0.14, frontWheelY + 0.06, -0.14}, mstmVec3{frontWheelX + 0.14, boilerY - boilerR + 0.06, 0.14})
	mstmAddCylinder(mats.darkIron, mstmVec3{frontWheelX, frontWheelY, -0.78}, mstmVec3{frontWheelX, frontWheelY, 0.78}, 0.052, 0.052, 12, true, true)
	for _, wz := range []float64{-0.62, 0.62} {
		mstmAddSpokedWheel(mats.enamelIron, mats.darkIron, mats.brass, mstmVec3{frontWheelX, frontWheelY, wz}, mstmVec3{0, 0, 1}, frontWheelR, frontWheelR-0.07, 0.22, 0.12, 8, theta*0.8, false, false)
	}

	// 7. Rear coal bunker / tender, footplate, pressure gauge, and steering wheel.
	mstmAddBox(mats.darkIron, mstmVec3{-2.12, 0.56, -0.52}, mstmVec3{-1.34, 0.66, 0.52})
	// Coal bunker walls at the back (X: -2.12 .. -1.68).
	mstmAddBox(mats.enamelIron, mstmVec3{-2.12, 0.66, -0.52}, mstmVec3{-1.68, 1.38, 0.52})
	mstmAddBox(mats.darkIron, mstmVec3{-2.15, 1.36, -0.55}, mstmVec3{-1.65, 1.42, 0.55})
	// Deterministic heaped coal lumps inside bunker top.
	for i := 0; i < 14; i++ {
		cx := -2.04 + rng.float64()*0.30
		cz := -0.40 + rng.float64()*0.80
		cr := 0.06 + rng.float64()*0.05
		mstmAddSphere(mats.darkIron, mstmVec3{cx, 1.39 + cr*0.45, cz}, cr, 8, 6)
	}

	// Angled steering column and spoked brass steering wheel on -Z side of cab.
	steerBase := mstmVec3{-1.42, 1.05, -0.46}
	steerTop := mstmVec3{-1.72, 1.54, -0.46}
	steerAxis := mstmNorm(mstmSub(steerTop, steerBase))
	mstmAddCylinder(mats.polishedSteel, steerBase, steerTop, 0.022, 0.022, 10, true, true)
	mstmAddSpokedWheel(mats.brass, mats.brass, mats.darkIron, steerTop, steerAxis, 0.18, 0.155, 0.026, 0.045, 5, theta, false, false)

	// Pressure gauge & valve handwheel on firebox backhead.
	mstmAddPressureGauge(mats, mstmVec3{-1.42, 1.42, 0.18}, mstmVec3{-1, 0, 0}, 0.09)
	mstmAddValveHandwheel(mats, mstmVec3{-1.40, 1.24, -0.18}, mstmVec3{-1, 0, 0}, 0.10)
}

// --- Style 3: Steampunk Brass-and-Copper Electrical Generator Dynamo Turbine ---

func mstmBuildDynamo(cfg mstmOptions, rng *mstmRNG, mats *mstmMats) {
	theta := mstmDegToRad(cfg.FlywheelAngle)
	jitter := (rng.float64() - 0.5) * 0.03

	// 1. Stepped brick-and-stone generator plinth (Y: 0.0 .. 0.48).
	mstmAddBox(mats.brick, mstmVec3{-1.56, 0.0, -0.94}, mstmVec3{1.56, 0.34, 0.94})
	mstmAddBox(mats.stone, mstmVec3{-1.62, 0.34, -1.00}, mstmVec3{1.62, 0.48, 1.00})
	// Iron anchor plates at corners.
	for _, ax := range []float64{-1.46, 1.46} {
		for _, az := range []float64{-0.86, 0.86} {
			mstmAddBox(mats.darkIron, mstmVec3{ax - 0.07, 0.48, az - 0.07}, mstmVec3{ax + 0.07, 0.52, az + 0.07})
		}
	}

	// 2. Riveted pressure boiler drum at -X (X: -1.32 .. -0.34, Y center: 1.08).
	const drumY = 1.08
	const drumR = 0.42
	// Boiler iron saddle cradles.
	for _, sx := range []float64{-1.12, -0.54} {
		mstmAddBox(mats.darkIron, mstmVec3{sx - 0.08, 0.48, -0.38}, mstmVec3{sx + 0.08, 0.86, 0.38})
	}
	// Main riveted boiler drum with domed hemispherical ends.
	mstmAddCylinder(mats.darkIron, mstmVec3{-1.24, drumY, 0}, mstmVec3{-0.42, drumY, 0}, drumR, drumR, 28, false, false)
	mstmAddSphere(mats.darkIron, mstmVec3{-1.24, drumY, 0}, drumR, 24, 14)
	mstmAddSphere(mats.darkIron, mstmVec3{-0.42, drumY, 0}, drumR, 24, 14)
	// Brass boiler strapping bands & rivet rings.
	for _, bx := range []float64{-1.16, -0.83, -0.50} {
		mstmAddCylinder(mats.brass, mstmVec3{bx - 0.025, drumY, 0}, mstmVec3{bx + 0.025, drumY, 0}, drumR+0.012, drumR+0.012, 28, true, true)
		mstmAddRivetRing(mats.brass, mstmVec3{bx + 0.06, drumY, 0}, mstmVec3{1, 0, 0}, drumR+0.008, 0.012, 18)
	}
	// Valve handwheels and pressure gauge atop the boiler drum.
	mstmAddValveHandwheel(mats, mstmVec3{-1.02, drumY + drumR + 0.02, 0}, mstmVec3{0, 1, 0}, 0.13)
	mstmAddValveHandwheel(mats, mstmVec3{-0.64, drumY + drumR + 0.02, 0}, mstmVec3{0, 1, 0}, 0.11)
	mstmAddPressureGauge(mats, mstmVec3{-0.83, drumY + drumR + 0.20, -0.28}, mstmVec3{0, 0, -1}, 0.10)

	// 3. Central turbine casing, drive shaft, and coupling flywheel (X: -0.10 .. 0.36).
	const shaftY = 1.02
	mstmAddBox(mats.enamelIron, mstmVec3{-0.16, 0.48, -0.44}, mstmVec3{1.34, 0.66, 0.44})
	mstmAddCylinder(mats.enamelIron, mstmVec3{-0.10, shaftY, 0}, mstmVec3{0.22, shaftY, 0}, 0.34, 0.34, 26, true, true)
	// Turbine stiffening flange rings.
	for _, tx := range []float64{-0.08, 0.06, 0.20} {
		mstmAddCylinder(mats.brass, mstmVec3{tx - 0.018, shaftY, 0}, mstmVec3{tx + 0.018, shaftY, 0}, 0.375, 0.375, 26, true, true)
	}
	// Coupling flywheel rotating along X axis.
	mstmAddSpokedWheel(mats.brass, mats.polishedSteel, mats.darkIron, mstmVec3{0.34, shaftY, 0}, mstmVec3{1, 0, 0}, 0.44, 0.36, 0.09, 0.11, 6, theta, true, false)
	// Polished steel main drive shaft running from turbine through twin stator drums.
	mstmAddCylinder(mats.polishedSteel, mstmVec3{-0.18, shaftY, 0}, mstmVec3{1.42, shaftY, 0}, 0.062, 0.062, 16, true, true)

	// Twin arched copper steam feed pipes from boiler drum to turbine casing.
	for _, sz := range []float64{-0.26, 0.26} {
		mstmAddTube(mats.copper, []mstmVec3{
			{-0.83, drumY + drumR - 0.04, sz * 0.6},
			{-0.83, 1.76 + jitter, sz},
			{0.06, 1.76 + jitter, sz},
			{0.06, shaftY + 0.28, sz * 0.55},
		}, 0.036, 12)
	}

	// 4. Twin coiled copper stator drums (front/back twin poles + tandem commutator on +X).
	for _, drumZ := range []float64{-0.42, 0.42} {
		// Cast-iron stator cradle on plinth.
		mstmAddBox(mats.enamelIron, mstmVec3{0.50, 0.48, drumZ - 0.24}, mstmVec3{1.24, 0.72, drumZ + 0.24})
		// Iron core barrel of stator drum.
		mstmAddCylinder(mats.darkIron, mstmVec3{0.52, shaftY, drumZ}, mstmVec3{1.22, shaftY, drumZ}, 0.24, 0.24, 24, true, true)
		// Wound copper stator coils: stacked toroidal copper windings along the drum.
		for k := 0; k < 6; k++ {
			cx := 0.59 + float64(k)*0.112
			mstmAddTorus(mats.copper, mstmVec3{cx, shaftY, drumZ}, mstmVec3{1, 0, 0}, 0.245, 0.044, 24, 10)
		}
		// Burnished brass end-bells and bearing caps.
		mstmAddCylinder(mats.brass, mstmVec3{0.48, shaftY, drumZ}, mstmVec3{0.54, shaftY, drumZ}, 0.29, 0.29, 24, true, true)
		mstmAddCylinder(mats.brass, mstmVec3{1.20, shaftY, drumZ}, mstmVec3{1.26, shaftY, drumZ}, 0.29, 0.29, 24, true, true)
		// Central rotor spindle projecting from each stator drum.
		mstmAddCylinder(mats.polishedSteel, mstmVec3{0.42, shaftY, drumZ}, mstmVec3{1.34, shaftY, drumZ}, 0.045, 0.045, 14, true, true)
	}
	// Central brass commutator & brush-holder yoke between the twin drums.
	mstmAddCylinder(mats.copper, mstmVec3{0.62, shaftY, 0}, mstmVec3{1.12, shaftY, 0}, 0.16, 0.16, 20, true, true)
	mstmAddCylinder(mats.brass, mstmVec3{0.56, shaftY, 0}, mstmVec3{0.62, shaftY, 0}, 0.185, 0.185, 20, true, true)
	mstmAddCylinder(mats.brass, mstmVec3{1.12, shaftY, 0}, mstmVec3{1.18, shaftY, 0}, 0.185, 0.185, 20, true, true)
	// Rear main pillow-block bearing at X = 1.34.
	mstmAddBox(mats.enamelIron, mstmVec3{1.26, 0.48, -0.14}, mstmVec3{1.42, shaftY + 0.10, 0.14})
	mstmAddBox(mats.brass, mstmVec3{1.27, shaftY + 0.10, -0.11}, mstmVec3{1.41, shaftY + 0.16, 0.11})

	// 5. Overhead brass busbar bridge and glowing arc-lamp porcelain insulators.
	// Twin vertical brass masts rising from stator drums.
	for _, dz := range []float64{-0.42, 0.42} {
		mstmAddCylinder(mats.brass, mstmVec3{0.87, shaftY + 0.26, dz}, mstmVec3{0.87, 1.88, dz}, 0.042, 0.036, 14, false, false)
		// Ribbed ceramic porcelain standoff insulator discs.
		for k := 0; k < 4; k++ {
			iy := 1.46 + float64(k)*0.095
			mstmAddCylinder(mats.stone, mstmVec3{0.87, iy, dz}, mstmVec3{0.87, iy + 0.055, dz}, 0.115, 0.095, 18, true, true)
		}
		// Brass arc-lamp crown ring & electrode cage.
		mstmAddTorus(mats.brass, mstmVec3{0.87, 1.94, dz}, mstmVec3{0, 1, 0}, 0.13, 0.018, 18, 8)
		mstmAddTorus(mats.copper, mstmVec3{0.87, 2.22, dz}, mstmVec3{0, 1, 0}, 0.10, 0.016, 18, 8)
		mstmAddSphere(mats.brass, mstmVec3{0.87, 2.34, dz}, 0.052, 14, 10)
		// Glowing arc-lamp plasma globe inside each insulator mast.
		if cfg.Glow {
			mstmAddSphere(mats.glow, mstmVec3{0.87, 2.08, dz}, 0.115, 18, 12)
		}
	}
	// Cross-bridge copper busbar connecting the two arc-lamp insulators.
	mstmAddCylinder(mats.copper, mstmVec3{0.87, 1.94, -0.42}, mstmVec3{0.87, 1.94, 0.42}, 0.026, 0.026, 12, false, false)
	if cfg.Glow {
		// Electric arc filament core between the twin insulator globes.
		mstmAddCylinder(mats.glow, mstmVec3{0.87, 2.08, -0.32}, mstmVec3{0.87, 2.08, 0.32}, 0.022, 0.022, 10, false, false)
	}
}

// --- Shared Mechanical Sub-Assemblies ---

// mstmAddSpokedWheel builds a hollow-rimmed spoked wheel (flywheel, traction wheel, or steering wheel).
func mstmAddSpokedWheel(
	rimMat, accentMat, hubMat *mstmSubmesh,
	center, axis mstmVec3,
	outerR, innerR, width, hubR float64,
	spokes int,
	angleRad float64,
	machinedEdge, tractionCleats bool,
) {
	ax := mstmNorm(axis)
	right, fwd := mstmBasis(ax)

	// Main hollow rim.
	mstmAddHollowRing(rimMat, center, ax, outerR, innerR, width, 32)
	// Optional machined steel outer belt face (for mill/dynamo flywheels).
	if machinedEdge {
		mstmAddHollowRing(accentMat, center, ax, outerR+0.008, outerR-0.012, width*0.72, 32)
	}
	// Optional diagonal traction strakes / cleats on wheel rim (for traction engine rear wheels).
	if tractionCleats {
		nCleats := 20
		for i := 0; i < nCleats; i++ {
			a := angleRad + 2.0*math.Pi*float64(i)/float64(nCleats)
			ca, sa := math.Cos(a), math.Sin(a)
			radDir := mstmAdd(mstmScale(right, ca), mstmScale(fwd, sa))
			tanDir := mstmAdd(mstmScale(right, -sa), mstmScale(fwd, ca))
			// Diagonal cleat direction tilted across rim width.
			cleatAxis := mstmNorm(mstmAdd(mstmScale(ax, 0.85), mstmScale(tanDir, 0.52)))
			cleatCross := mstmNorm(mstmCross(radDir, cleatAxis))
			cleatPos := mstmAdd(center, mstmScale(radDir, outerR+0.018))
			mstmAddOrientedBox(accentMat, cleatPos, radDir, cleatCross, cleatAxis, 0.036, 0.036, width*0.92)
		}
	}

	// Central hub & boss.
	halfHub := width * 0.62
	mstmAddCylinder(hubMat,
		mstmAdd(center, mstmScale(ax, -halfHub)),
		mstmAdd(center, mstmScale(ax, halfHub)),
		hubR, hubR, 18, true, true)

	// Radial tapered spokes.
	if spokes < 3 {
		spokes = 3
	}
	spokeR0 := math.Min(hubR*0.28, width*0.22)
	spokeR1 := spokeR0 * 0.72
	for i := 0; i < spokes; i++ {
		a := angleRad + 2.0*math.Pi*float64(i)/float64(spokes)
		dir := mstmAdd(mstmScale(right, math.Cos(a)), mstmScale(fwd, math.Sin(a)))
		p0 := mstmAdd(center, mstmScale(dir, hubR*0.82))
		p1 := mstmAdd(center, mstmScale(dir, innerR+0.02))
		mstmAddCylinder(rimMat, p0, p1, spokeR0, spokeR1, 10, false, false)
	}
}

// mstmAddGovernor builds a Watt centrifugal flyball governor standing vertically from base.
func mstmAddGovernor(mats *mstmMats, base mstmVec3, scale, spinRad float64) {
	// Cast-iron pedestal column & bevel gear box.
	mstmAddCylinder(mats.enamelIron, base, mstmAdd(base, mstmVec3{0, 0.42 * scale, 0}), 0.075*scale, 0.052*scale, 14, true, true)
	mstmAddCylinder(mats.brass, mstmAdd(base, mstmVec3{0, 0.42 * scale, 0}), mstmAdd(base, mstmVec3{0, 0.50 * scale, 0}), 0.068*scale, 0.058*scale, 14, true, true)
	// Vertical polished steel rotating spindle.
	topY := base.y + 1.02*scale
	mstmAddCylinder(mats.polishedSteel, mstmAdd(base, mstmVec3{0, 0.48 * scale, 0}), mstmVec3{base.x, topY, base.z}, 0.020*scale, 0.020*scale, 12, false, true)
	// Top brass pivot yoke & finial.
	pivot := mstmVec3{base.x, topY - 0.04*scale, base.z}
	mstmAddSphere(mats.brass, mstmVec3{base.x, topY + 0.04*scale, base.z}, 0.036*scale, 12, 8)
	// Sliding brass governor sleeve collar.
	sleeve := mstmVec3{base.x, base.y + 0.64*scale, base.z}
	mstmAddCylinder(mats.brass,
		mstmVec3{sleeve.x, sleeve.y - 0.04*scale, sleeve.z},
		mstmVec3{sleeve.x, sleeve.y + 0.04*scale, sleeve.z},
		0.046*scale, 0.046*scale, 14, true, true)

	// Twin hinged flyarms and polished brass flyball spheres.
	armOut := 0.24 * scale
	ballY := base.y + 0.72*scale
	for i := 0; i < 2; i++ {
		a := spinRad + float64(i)*math.Pi
		dx, dz := math.Cos(a)*armOut, math.Sin(a)*armOut
		ballPos := mstmVec3{base.x + dx, ballY, base.z + dz}
		midPos := mstmVec3{base.x + dx*0.58, 0.5*(pivot.y+ballY) - 0.02*scale, base.z + dz*0.58}
		mstmAddCylinder(mats.polishedSteel, pivot, ballPos, 0.012*scale, 0.012*scale, 8, false, false)
		mstmAddCylinder(mats.brass, sleeve, midPos, 0.010*scale, 0.010*scale, 8, false, false)
		mstmAddSphere(mats.brass, ballPos, 0.068*scale, 16, 10)
	}
}

// mstmAddPressureGauge builds a round brass Bourdon pressure gauge facing faceDir.
func mstmAddPressureGauge(mats *mstmMats, center, faceDir mstmVec3, r float64) {
	fd := mstmNorm(faceDir)
	right, up := mstmBasis(fd)
	// Stem underneath gauge.
	mstmAddCylinder(mats.brass, mstmAdd(center, mstmVec3{0, -r - 0.14, 0}), mstmAdd(center, mstmVec3{0, -r + 0.01, 0}), r*0.18, r*0.18, 10, true, false)
	// Brass drum casing.
	mstmAddCylinder(mats.brass, mstmAdd(center, mstmScale(fd, -r*0.38)), mstmAdd(center, mstmScale(fd, r*0.24)), r, r, 20, true, true)
	mstmAddTorus(mats.brass, mstmAdd(center, mstmScale(fd, r*0.24)), fd, r*0.96, r*0.12, 20, 8)
	// Light stone/porcelain dial face.
	mstmAddCylinder(mats.stone, mstmAdd(center, mstmScale(fd, r*0.22)), mstmAdd(center, mstmScale(fd, r*0.26)), r*0.86, r*0.86, 20, false, true)
	// Steel indicator needle angled across the dial.
	needleDir := mstmNorm(mstmAdd(mstmScale(right, 0.65), mstmScale(up, 0.76)))
	needlePos := mstmAdd(mstmAdd(center, mstmScale(fd, r*0.28)), mstmScale(needleDir, r*0.22))
	needleSide := mstmNorm(mstmCross(fd, needleDir))
	mstmAddOrientedBox(mats.darkIron, needlePos, needleDir, needleSide, fd, r*0.72, r*0.09, r*0.05)
}

// mstmAddValveHandwheel builds a brass valve bonnet, stem, and spoked handwheel oriented along axis.
func mstmAddValveHandwheel(mats *mstmMats, base, axis mstmVec3, r float64) {
	ax := mstmNorm(axis)
	mstmAddCylinder(mats.brass, base, mstmAdd(base, mstmScale(ax, r*0.55)), r*0.36, r*0.28, 12, true, true)
	mstmAddCylinder(mats.polishedSteel, mstmAdd(base, mstmScale(ax, r*0.50)), mstmAdd(base, mstmScale(ax, r*1.15)), r*0.14, r*0.14, 10, false, true)
	wheelCenter := mstmAdd(base, mstmScale(ax, r*1.10))
	mstmAddTorus(mats.brass, wheelCenter, ax, r, r*0.14, 18, 8)
	right, fwd := mstmBasis(ax)
	for i := 0; i < 4; i++ {
		a := 2.0 * math.Pi * float64(i) / 4.0
		d := mstmAdd(mstmScale(right, math.Cos(a)), mstmScale(fwd, math.Sin(a)))
		mstmAddCylinder(mats.brass, wheelCenter, mstmAdd(wheelCenter, mstmScale(d, r)), r*0.10, r*0.09, 8, false, false)
	}
}

// mstmAddRivetRing places a ring of dome rivets around center perpendicular to axis.
func mstmAddRivetRing(m *mstmSubmesh, center, axis mstmVec3, ringR, rivetR float64, count int) {
	ax := mstmNorm(axis)
	right, fwd := mstmBasis(ax)
	for i := 0; i < count; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(count)
		p := mstmAdd(center, mstmAdd(mstmScale(right, ringR*math.Cos(a)), mstmScale(fwd, ringR*math.Sin(a))))
		mstmAddSphere(m, p, rivetR, 8, 5)
	}
}

// --- Mesh Builder & Geometry Primitives ---

type mstmVec3 struct {
	x, y, z float64
}

func mstmAdd(a, b mstmVec3) mstmVec3           { return mstmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mstmSub(a, b mstmVec3) mstmVec3           { return mstmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mstmScale(a mstmVec3, s float64) mstmVec3 { return mstmVec3{a.x * s, a.y * s, a.z * s} }
func mstmDot(a, b mstmVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mstmCross(a, b mstmVec3) mstmVec3 {
	return mstmVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mstmLen(a mstmVec3) float64 { return math.Sqrt(mstmDot(a, a)) }

func mstmNorm(a mstmVec3) mstmVec3 {
	l := mstmLen(a)
	if l < 1e-12 {
		return mstmVec3{0, 1, 0}
	}
	return mstmScale(a, 1.0/l)
}

func mstmBasis(up mstmVec3) (mstmVec3, mstmVec3) {
	u := mstmNorm(up)
	ref := mstmVec3{0, 1, 0}
	if math.Abs(mstmDot(u, ref)) > 0.92 {
		ref = mstmVec3{1, 0, 0}
	}
	right := mstmNorm(mstmCross(ref, u))
	fwd := mstmNorm(mstmCross(u, right))
	return right, fwd
}

type mstmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mstmSubmesh) addVertex(p, n mstmVec3, u, v float64) uint32 {
	nn := mstmNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstmSubmesh) addQuad(p0, p1, p2, p3, n mstmVec3) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, 1, 0)
	i2 := m.addVertex(p2, n, 1, 1)
	i3 := m.addVertex(p3, n, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func mstmAddBox(m *mstmSubmesh, lo, hi mstmVec3) {
	if hi.x-lo.x <= 1e-6 || hi.y-lo.y <= 1e-6 || hi.z-lo.z <= 1e-6 {
		return
	}
	// +X
	m.addQuad(mstmVec3{hi.x, lo.y, hi.z}, mstmVec3{hi.x, lo.y, lo.z}, mstmVec3{hi.x, hi.y, lo.z}, mstmVec3{hi.x, hi.y, hi.z}, mstmVec3{1, 0, 0})
	// -X
	m.addQuad(mstmVec3{lo.x, lo.y, lo.z}, mstmVec3{lo.x, lo.y, hi.z}, mstmVec3{lo.x, hi.y, hi.z}, mstmVec3{lo.x, hi.y, lo.z}, mstmVec3{-1, 0, 0})
	// +Y
	m.addQuad(mstmVec3{lo.x, hi.y, hi.z}, mstmVec3{hi.x, hi.y, hi.z}, mstmVec3{hi.x, hi.y, lo.z}, mstmVec3{lo.x, hi.y, lo.z}, mstmVec3{0, 1, 0})
	// -Y
	m.addQuad(mstmVec3{lo.x, lo.y, lo.z}, mstmVec3{hi.x, lo.y, lo.z}, mstmVec3{hi.x, lo.y, hi.z}, mstmVec3{lo.x, lo.y, hi.z}, mstmVec3{0, -1, 0})
	// +Z
	m.addQuad(mstmVec3{lo.x, lo.y, hi.z}, mstmVec3{hi.x, lo.y, hi.z}, mstmVec3{hi.x, hi.y, hi.z}, mstmVec3{lo.x, hi.y, hi.z}, mstmVec3{0, 0, 1})
	// -Z
	m.addQuad(mstmVec3{hi.x, lo.y, lo.z}, mstmVec3{lo.x, lo.y, lo.z}, mstmVec3{lo.x, hi.y, lo.z}, mstmVec3{hi.x, hi.y, lo.z}, mstmVec3{0, 0, -1})
}

func mstmAddOrientedBox(m *mstmSubmesh, center, xAxis, yAxis, zAxis mstmVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ex := mstmNorm(xAxis)
	ey := mstmNorm(yAxis)
	ez := mstmNorm(mstmCross(ex, ey))
	ey = mstmNorm(mstmCross(ez, ex))

	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	pt := func(u, v, w float64) mstmVec3 {
		return mstmAdd(center, mstmAdd(mstmScale(ex, u*hx), mstmAdd(mstmScale(ey, v*hy), mstmScale(ez, w*hz))))
	}
	// +X
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ex)
	// -X
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mstmScale(ex, -1))
	// +Y
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ey)
	// -Y
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mstmScale(ey, -1))
	// +Z
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), ez)
	// -Z
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mstmScale(ez, -1))
}

func mstmAddCylinder(m *mstmSubmesh, p0, p1 mstmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	diff := mstmSub(p1, p0)
	h := mstmLen(diff)
	if h <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) || segs < 3 {
		return
	}
	up := mstmScale(diff, 1.0/h)
	right, fwd := mstmBasis(up)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := 2.0 * math.Pi * u
		c, s := math.Cos(a), math.Sin(a)
		radial := mstmAdd(mstmScale(right, c), mstmScale(fwd, s))
		n := mstmNorm(mstmAdd(radial, mstmScale(up, slope)))
		ring0[i] = m.addVertex(mstmAdd(p0, mstmScale(radial, r0)), n, u, 0)
		ring1[i] = m.addVertex(mstmAdd(p1, mstmScale(radial, r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring1[i])
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mstmScale(up, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			d := mstmAdd(mstmScale(right, c), mstmScale(fwd, s))
			capRing[i] = m.addVertex(mstmAdd(p0, mstmScale(d, r0)), n0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[(i+1)%segs], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, up, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			d := mstmAdd(mstmScale(right, c), mstmScale(fwd, s))
			capRing[i] = m.addVertex(mstmAdd(p1, mstmScale(d, r1)), up, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[(i+1)%segs])
		}
	}
}

// mstmAddHollowRing builds an annular rectangular-section ring (outer wall, inner wall, and two flat annular faces).
func mstmAddHollowRing(m *mstmSubmesh, center, axis mstmVec3, outerR, innerR, width float64, segs int) {
	if outerR <= innerR+1e-6 || width <= 1e-6 || segs < 6 {
		return
	}
	ax := mstmNorm(axis)
	right, fwd := mstmBasis(ax)
	hw := 0.5 * width
	pBack := mstmAdd(center, mstmScale(ax, -hw))
	pFront := mstmAdd(center, mstmScale(ax, hw))

	// Outer cylindrical wall.
	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	// Inner cylindrical wall.
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	// Front & back annular faces.
	fOut := make([]uint32, segs+1)
	fIn := make([]uint32, segs+1)
	bOut := make([]uint32, segs+1)
	bIn := make([]uint32, segs+1)

	nBack := mstmScale(ax, -1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := 2.0 * math.Pi * u
		c, s := math.Cos(a), math.Sin(a)
		rad := mstmAdd(mstmScale(right, c), mstmScale(fwd, s))
		negRad := mstmScale(rad, -1)

		po0 := mstmAdd(pBack, mstmScale(rad, outerR))
		po1 := mstmAdd(pFront, mstmScale(rad, outerR))
		pi0 := mstmAdd(pBack, mstmScale(rad, innerR))
		pi1 := mstmAdd(pFront, mstmScale(rad, innerR))

		out0[i] = m.addVertex(po0, rad, u, 0)
		out1[i] = m.addVertex(po1, rad, u, 1)
		in0[i] = m.addVertex(pi0, negRad, u, 0)
		in1[i] = m.addVertex(pi1, negRad, u, 1)

		fOut[i] = m.addVertex(po1, ax, u, 1)
		fIn[i] = m.addVertex(pi1, ax, u, 0)
		bOut[i] = m.addVertex(po0, nBack, u, 1)
		bIn[i] = m.addVertex(pi0, nBack, u, 0)
	}
	for i := 0; i < segs; i++ {
		// Outer wall (outward).
		m.addTri(out0[i], out1[i+1], out1[i])
		m.addTri(out0[i], out0[i+1], out1[i+1])
		// Inner wall (inward).
		m.addTri(in0[i], in1[i], in1[i+1])
		m.addTri(in0[i], in1[i+1], in0[i+1])
		// Front face (+ax).
		m.addTri(fIn[i], fOut[i], fOut[i+1])
		m.addTri(fIn[i], fOut[i+1], fIn[i+1])
		// Back face (-ax).
		m.addTri(bIn[i], bOut[i+1], bOut[i])
		m.addTri(bIn[i], bIn[i+1], bOut[i+1])
	}
}

func mstmAddTorus(m *mstmSubmesh, center, axis mstmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	ax := mstmNorm(axis)
	right, fwd := mstmBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		th := 2.0 * math.Pi * u
		ct, st := math.Cos(th), math.Sin(th)
		rad := mstmAdd(mstmScale(right, ct), mstmScale(fwd, st))
		ringCenter := mstmAdd(center, mstmScale(rad, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			ph := 2.0 * math.Pi * v
			cp, sp := math.Cos(ph), math.Sin(ph)
			n := mstmNorm(mstmAdd(mstmScale(rad, cp), mstmScale(ax, sp)))
			p := mstmAdd(ringCenter, mstmScale(n, minorR))
			row[j] = m.addVertex(p, n, u, v)
		}
		grid[i] = row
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

func mstmAddTube(m *mstmSubmesh, pts []mstmVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 4 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mstmAddCylinder(m, pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			mstmAddSphere(m, pts[i], radius*1.04, segs, segs/2)
		}
	}
}

func mstmAddSphere(m *mstmSubmesh, center mstmVec3, r float64, uSegs, vSegs int) {
	if r <= 1e-6 || uSegs < 6 || vSegs < 4 {
		return
	}
	for j := 0; j < vSegs; j++ {
		ph0 := math.Pi * float64(j) / float64(vSegs)
		ph1 := math.Pi * float64(j+1) / float64(vSegs)
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		sp0, cp0 := math.Sin(ph0), math.Cos(ph0)
		sp1, cp1 := math.Sin(ph1), math.Cos(ph1)

		for i := 0; i < uSegs; i++ {
			th0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			th1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(sp, cp, ct, st float64) (mstmVec3, mstmVec3) {
				n := mstmVec3{sp * ct, cp, sp * st}
				p := mstmVec3{center.x + r*n.x, center.y + r*n.y, center.z + r*n.z}
				return p, n
			}

			p00, n00 := pt(sp0, cp0, ct0, st0)
			p10, n10 := pt(sp0, cp0, ct1, st1)
			p11, n11 := pt(sp1, cp1, ct1, st1)
			p01, n01 := pt(sp1, cp1, ct0, st0)

			va := m.addVertex(p00, n00, u0, v0)
			vb := m.addVertex(p10, n10, u1, v0)
			vc := m.addVertex(p11, n11, u1, v1)
			vd := m.addVertex(p01, n01, u0, v1)
			if j > 0 {
				m.addTri(va, vb, vc)
			}
			if j < vSegs-1 {
				m.addTri(va, vc, vd)
			}
		}
	}
}

// --- Utilities ---

func mstmComputeBounds(subs []*mstmSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasAny := false
	for _, sm := range subs {
		for _, p := range sm.positions {
			hasAny = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !hasAny {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

type mstmRNG struct {
	state uint64
}

func mstmNewRNG(seed int64) *mstmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstmRNG{state: s}
}

func (r *mstmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstmRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mstmDegToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

func mstmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstmCleanZero(v[0]), mstmCleanZero(v[1]), mstmCleanZero(v[2])}
}

func mstmParseHexLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", raw)
	}
	return [3]float64{
		mstmSRGBToLinear(float64(r) / 255.0),
		mstmSRGBToLinear(float64(g) / 255.0),
		mstmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mstmSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mstmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsteamengine-*.tmp")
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
