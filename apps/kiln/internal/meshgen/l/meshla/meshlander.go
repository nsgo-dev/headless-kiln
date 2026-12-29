package meshla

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
	mlndDefaultStyle    = "lunar"
	mlndDefaultWidth    = 4.8
	mlndDefaultDepth    = 4.8
	mlndDefaultHeight   = 5.6
	mlndDefaultLegs     = 0
	mlndDefaultSegments = 20
	mlndDefaultSeed     = int64(1)

	mlndMinDim      = 1.5
	mlndMaxDim      = 24.0
	mlndMinLegs     = 3
	mlndMaxLegs     = 8
	mlndMinSegments = 8
	mlndMaxSegments = 64
)

var MeshlanderCommand = &clikit.Command{
	Name:    "meshlander",
	Summary: "Generate procedural planetary orbital descent lander GLBs (lunar, cargo, colony)",
	Define:  mlndDefine,
}

type mlndOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Legs     int
	Segments int
	Seed     int64
}

type mlndReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Legs      int        `json:"legs"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mlndResult struct {
	clikit.Result
	mlndReport
}

func mlndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		legs     int
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mlndDefaultStyle, "lander `style`: lunar, cargo, or colony")
	fs.Float64Var(&width, "width", mlndDefaultWidth, "overall lander footprint `width` in meters (1.5..24.0)")
	fs.Float64Var(&depth, "depth", mlndDefaultDepth, "overall lander footprint `depth` in meters (1.5..24.0)")
	fs.Float64Var(&height, "height", mlndDefaultHeight, "overall lander `height` in meters (1.5..24.0)")
	fs.IntVar(&legs, "legs", mlndDefaultLegs, "number of landing `legs` (0 for style default: lunar 4, cargo 4, colony 6; or 3..8)")
	fs.IntVar(&segments, "segments", mlndDefaultSegments, "radial geometry `segments` (8..64)")
	fs.Int64Var(&seed, "seed", mlndDefaultSeed, "deterministic PRNG `seed` for hull greebles, cargo layout, and antenna orientation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lander takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lander needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "lunar", "cargo", "colony":
		default:
			return clikit.Usagef("-style must be lunar, cargo, or colony, got %q", style)
		}

		if !mlndIsFinite(width) || width < mlndMinDim || width > mlndMaxDim {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mlndMinDim, mlndMaxDim, width)
		}
		if !mlndIsFinite(depth) || depth < mlndMinDim || depth > mlndMaxDim {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mlndMinDim, mlndMaxDim, depth)
		}
		if !mlndIsFinite(height) || height < mlndMinDim || height > mlndMaxDim {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mlndMinDim, mlndMaxDim, height)
		}
		if legs != 0 && (legs < mlndMinLegs || legs > mlndMaxLegs) {
			return clikit.Usagef("-legs must be 0 or in [%d, %d], got %d", mlndMinLegs, mlndMaxLegs, legs)
		}
		if segments < mlndMinSegments || segments > mlndMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mlndMinSegments, mlndMaxSegments, segments)
		}

		opts := mlndOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Legs:     legs,
			Segments: segments,
			Seed:     seed,
		}

		rep, err := mlndWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlndResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlander"},
			mlndReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, legs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Legs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mlndMaterials struct {
	foil   *mlndSubmesh // Gold Kapton MLI thermal foil
	hull   *mlndSubmesh // Matte white/light-gray thermal-tile spacecraft hull
	frame  *mlndSubmesh // Dark titanium struts, trusses, ladders, collars
	nozzle *mlndSubmesh // Scorched carbon-titanium engine bells & heat shield
	glass  *mlndSubmesh // Tinted reflective viewports & optical sensors
	cargo  *mlndSubmesh // Industrial orange/ochre cargo containers & accent bands
	solar  *mlndSubmesh // Deep photovoltaic blue-indigo solar panels & arrays
}

func mlndAllSubmeshes(mats *mlndMaterials) []*mlndSubmesh {
	return []*mlndSubmesh{
		mats.foil,
		mats.hull,
		mats.frame,
		mats.nozzle,
		mats.glass,
		mats.cargo,
		mats.solar,
	}
}

func mlndDefaultLegCount(style string) int {
	switch style {
	case "colony":
		return 6
	default:
		return 4
	}
}

func mlndBuild(opts mlndOptions) (*scenemodel.Built, mlndReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mlndDefaultStyle
	}
	switch style {
	case "lunar", "cargo", "colony":
	default:
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: unsupported style %q", opts.Style)
	}

	if !mlndIsFinite(opts.Width) || opts.Width < mlndMinDim || opts.Width > mlndMaxDim {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: width out of range: %v", opts.Width)
	}
	if !mlndIsFinite(opts.Depth) || opts.Depth < mlndMinDim || opts.Depth > mlndMaxDim {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: depth out of range: %v", opts.Depth)
	}
	if !mlndIsFinite(opts.Height) || opts.Height < mlndMinDim || opts.Height > mlndMaxDim {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: height out of range: %v", opts.Height)
	}

	legs := opts.Legs
	if legs == 0 {
		legs = mlndDefaultLegCount(style)
	}
	if legs < mlndMinLegs || legs > mlndMaxLegs {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: legs out of range: %d", legs)
	}

	segs := opts.Segments
	if segs == 0 {
		segs = mlndDefaultSegments
	}
	if segs < mlndMinSegments || segs > mlndMaxSegments {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: segments out of range: %d", segs)
	}

	mats := &mlndMaterials{
		foil:   &mlndSubmesh{},
		hull:   &mlndSubmesh{},
		frame:  &mlndSubmesh{},
		nozzle: &mlndSubmesh{},
		glass:  &mlndSubmesh{},
		cargo:  &mlndSubmesh{},
		solar:  &mlndSubmesh{},
	}
	rng := mlndNewRNG(opts.Seed)

	switch style {
	case "lunar":
		mlndBuildLunar(mats, legs, segs, rng)
	case "cargo":
		mlndBuildCargo(mats, legs, segs, rng)
	case "colony":
		mlndBuildColony(mats, legs, segs, rng)
	}

	// Fit the generated assembly to the requested width, depth, and height,
	// centered on XZ and grounded cleanly at minY == 0.
	mlndFitAndGround(mats, opts.Width, opts.Height, opts.Depth)

	matDefs := []struct {
		sub *mlndSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.foil,
			mat: scenemodel.Material{
				Name:      "lander_foil",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.22, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "lander_hull",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.89, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.14,
			},
		},
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "lander_frame",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.nozzle,
			mat: scenemodel.Material{
				Name:      "lander_nozzle",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.14, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.68,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "lander_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.26, W: 1.0},
				Roughness: 0.08,
				Metallic:  0.22,
			},
		},
		{
			sub: mats.cargo,
			mat: scenemodel.Material{
				Name:      "lander_cargo",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.36, Z: 0.14, W: 1.0},
				Roughness: 0.54,
				Metallic:  0.18,
			},
		},
		{
			sub: mats.solar,
			mat: scenemodel.Material{
				Name:      "lander_solar",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.15, Z: 0.34, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.55,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lander")
	if err := root.AddChild(node); err != nil {
		return nil, mlndReport{}, fmt.Errorf("gen mesh lander: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lander": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lander",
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

	rep := mlndReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Legs:      legs,
		Segments:  segs,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlndCleanVec3(bMin),
		BoundsMax: mlndCleanVec3(bMax),
	}
	return built, rep, nil
}

func mlndWriteGLB(outPath string, opts mlndOptions) (mlndReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlndReport{}, errors.New("gen mesh lander: output path is required")
	}
	built, rep, err := mlndBuild(opts)
	if err != nil {
		return mlndReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlndReport{}, fmt.Errorf("gen mesh lander: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlndReport{}, fmt.Errorf("gen mesh lander: mkdir: %w", err)
	}
	if err := mlndWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlndReport{}, fmt.Errorf("gen mesh lander: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mlndBuildLunar builds an Apollo-inspired Lunar Module with an octagonal gold-foil
// descent stage, splayed landing legs with circular footpads, central descent bell
// engine, angular faceted ascent cabin with twin triangular viewports, RCS thruster
// quads, top docking hatch, steerable dish antenna, and front boarding ladder.
func mlndBuildLunar(mats *mlndMaterials, legs, segs int, rng *mlndRNG) {
	const (
		descentBaseY = 1.35
		descentTopY  = 2.65
		descentR     = 1.52
	)

	// 1. Octagonal gold-foil descent stage body with beveled top/bottom skirts.
	descentProfile := [][2]float64{
		{descentR * 0.84, descentBaseY - 0.10},
		{descentR * 1.00, descentBaseY + 0.08},
		{descentR * 1.02, descentBaseY + 0.55},
		{descentR * 1.00, descentTopY - 0.12},
		{descentR * 0.90, descentTopY},
	}
	mats.foil.addFacetedProfile(0, 0, 0, descentProfile, 8, math.Pi/8, true, true)

	// Top & bottom octagonal structural rim bands and 8 corner structural ribs.
	mats.frame.addFacetedProfile(0, 0, 0, [][2]float64{
		{descentR * 1.035, descentTopY - 0.14},
		{descentR * 1.035, descentTopY - 0.04},
	}, 8, math.Pi/8, false, false)
	mats.frame.addFacetedProfile(0, 0, 0, [][2]float64{
		{descentR * 1.03, descentBaseY + 0.06},
		{descentR * 1.03, descentBaseY + 0.16},
	}, 8, math.Pi/8, false, false)

	for i := 0; i < 8; i++ {
		ang := math.Pi/8 + float64(i)*math.Pi/4
		cx := math.Cos(ang) * descentR * 0.98
		cz := math.Sin(ang) * descentR * 0.98
		mats.frame.addCylinder(
			mlndV3(cx, descentBaseY+0.02, cz),
			mlndV3(cx, descentTopY-0.02, cz),
			0.055, 0.055, 6, true, true,
		)
	}

	// Equipment bay quadrant greebles (propellant bottles & science packages).
	for i := 0; i < 4; i++ {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		rx := math.Cos(ang)
		rz := math.Sin(ang)
		if rng.float64() < 0.65 {
			mats.hull.addSphere(rx*descentR*0.92, descentBaseY+0.62, rz*descentR*0.92, 0.24, 0.24, 0.24, mlndMaxInt(segs/2, 8), 6)
		} else {
			bayCenter := mlndV3(rx*descentR*0.97, descentBaseY+0.65, rz*descentR*0.97)
			xAxis := mlndV3(-rz, 0, rx)
			zAxis := mlndV3(rx, 0, rz)
			mats.frame.addOrientedBox(bayCenter, xAxis, mlndV3(0, 1, 0), zAxis, 0.56, 0.52, 0.14)
			mats.cargo.addOrientedBox(mlndAdd(bayCenter, mlndScale(zAxis, 0.06)), xAxis, mlndV3(0, 1, 0), zAxis, 0.40, 0.32, 0.06)
		}
	}

	// 2. Central descent engine bell nozzle projecting beneath descent stage.
	bellProfile := [][2]float64{
		{0.58, 0.42},
		{0.53, 0.62},
		{0.44, 0.88},
		{0.31, 1.12},
		{0.22, 1.28},
		{0.28, 1.38},
	}
	mats.nozzle.addRevolvedProfile(0, 0, 0, bellProfile, segs, 0, false, true)
	// Inner dark throat cavity cap so viewing from underneath looks deep and solid.
	mats.nozzle.addCylinder(mlndV3(0, 0.92, 0), mlndV3(0, 1.28, 0), 0.24, 0.18, segs, true, true)
	mats.frame.addTorusRing(0, 0.50, 0, 0.57, 0.024, segs, 6)
	mats.frame.addTorusRing(0, 0.88, 0, 0.45, 0.022, segs, 6)

	// 3. Splayed landing legs with outrigger trusses, A-frame braces, and circular footpads.
	// Place leg 0 directly on +Z so the boarding ladder aligns cleanly under the forward hatch.
	footRadius := 2.28
	padR := 0.34
	padH := 0.08
	for i := 0; i < legs; i++ {
		ang := math.Pi/2 + float64(i)*(2*math.Pi/float64(legs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca

		outTop := mlndV3(ca*1.68, descentTopY-0.18, sa*1.68)
		hullUpperL := mlndV3(ca*1.28+tx*0.36, descentTopY-0.16, sa*1.28+tz*0.36)
		hullUpperR := mlndV3(ca*1.28-tx*0.36, descentTopY-0.16, sa*1.28-tz*0.36)
		hullLowerL := mlndV3(ca*1.24+tx*0.44, descentBaseY+0.12, sa*1.24+tz*0.44)
		hullLowerR := mlndV3(ca*1.24-tx*0.44, descentBaseY+0.12, sa*1.24-tz*0.44)

		padCenter := mlndV3(ca*footRadius, padH, sa*footRadius)
		midJoint := mlndLerp(outTop, padCenter, 0.54)

		// Outrigger bracket struts.
		mats.frame.addCylinder(hullUpperL, outTop, 0.042, 0.038, 8, true, true)
		mats.frame.addCylinder(hullUpperR, outTop, 0.042, 0.038, 8, true, true)
		mats.frame.addCylinder(hullLowerL, outTop, 0.032, 0.030, 8, true, true)
		mats.frame.addCylinder(hullLowerR, outTop, 0.032, 0.030, 8, true, true)

		// Primary telescoping shock strut (gold-foil upper sleeve + dark lower piston).
		mats.foil.addCylinder(outTop, midJoint, 0.068, 0.060, 10, true, true)
		mats.frame.addCylinder(midJoint, padCenter, 0.046, 0.042, 10, true, true)
		mats.frame.addSphere(float64(midJoint.X), float64(midJoint.Y), float64(midJoint.Z), 0.078, 0.078, 0.078, 8, 6)

		// Secondary A-frame drag struts to mid-joint.
		mats.frame.addCylinder(hullLowerL, midJoint, 0.034, 0.032, 8, true, true)
		mats.frame.addCylinder(hullLowerR, midJoint, 0.034, 0.032, 8, true, true)

		// Circular dished landing footpad resting on Y = 0.
		padProfile := [][2]float64{
			{padR * 0.72, 0.0},
			{padR, padH * 0.65},
			{padR * 0.94, padH},
			{padR * 0.35, padH + 0.04},
		}
		mats.foil.addRevolvedProfile(float64(padCenter.X), 0, float64(padCenter.Z), padProfile, mlndMaxInt(segs/2, 10), 0, true, true)
		mats.frame.addCylinder(
			mlndV3(float64(padCenter.X), padH, float64(padCenter.Z)),
			mlndV3(float64(padCenter.X), padH+0.12, float64(padCenter.Z)),
			0.09, 0.07, 8, true, true,
		)

		// Lunar surface contact probe rod on outer rim (except front ladder leg).
		if i != 0 {
			probeBase := mlndV3(ca*(footRadius+padR*0.75), padH*0.8, sa*(footRadius+padR*0.75))
			probeTip := mlndV3(ca*(footRadius+padR*0.95), 0.02, sa*(footRadius+padR*0.95))
			mats.frame.addCylinder(probeBase, probeTip, 0.012, 0.008, 6, true, true)
		}
	}

	// 4. Front EVA boarding ladder along the +Z landing leg + porch deck below hatch.
	ladderTop := mlndV3(0, descentTopY-0.08, 1.72)
	ladderBot := mlndV3(0, 0.42, 2.18)
	for _, side := range []float64{-0.18, 0.18} {
		p0 := mlndV3(side, float64(ladderTop.Y), float64(ladderTop.Z))
		p1 := mlndV3(side, float64(ladderBot.Y), float64(ladderBot.Z))
		mats.frame.addCylinder(p0, p1, 0.020, 0.020, 6, true, true)
	}
	const rungCount = 8
	for r := 0; r < rungCount; r++ {
		t := float64(r+1) / float64(rungCount+1)
		p := mlndLerp(ladderBot, ladderTop, t)
		mats.frame.addCylinder(
			mlndV3(-0.18, float64(p.Y), float64(p.Z)),
			mlndV3(0.18, float64(p.Y), float64(p.Z)),
			0.014, 0.014, 6, true, true,
		)
	}
	// Front EVA porch platform and side handrails.
	mats.frame.addBox(0, descentTopY+0.02, 1.56, 0.86, 0.06, 0.42)
	for _, side := range []float64{-0.40, 0.40} {
		mats.frame.addCylinder(mlndV3(side, descentTopY+0.04, 1.74), mlndV3(side, descentTopY+0.44, 1.74), 0.016, 0.016, 6, true, true)
		mats.frame.addCylinder(mlndV3(side, descentTopY+0.44, 1.74), mlndV3(side, descentTopY+0.44, 1.36), 0.016, 0.016, 6, true, true)
	}

	// 5. Angular faceted ascent cabin sitting atop the descent stage.
	// Interstage neck collar.
	mats.frame.addFacetedProfile(0, 0, 0, [][2]float64{
		{0.92, descentTopY - 0.02},
		{0.88, descentTopY + 0.18},
	}, 8, math.Pi/8, true, true)

	ascentBaseY := descentTopY + 0.14
	ascentTopY := 4.78
	// Core faceted crew cabin.
	cabinProfile := [][2]float64{
		{1.05, ascentBaseY},
		{1.34, ascentBaseY + 0.34},
		{1.38, ascentBaseY + 1.25},
		{1.22, ascentTopY - 0.22},
		{0.92, ascentTopY},
	}
	mats.hull.addFacetedProfile(0, 0, 0.08, cabinProfile, 8, math.Pi/8, true, true)

	// Forward angled cockpit brow / nose block (+Z).
	mats.hull.addBox(0, ascentBaseY+0.94, 0.92, 1.52, 1.18, 0.92)
	mats.frame.addBox(0, ascentBaseY+1.55, 0.88, 1.56, 0.07, 0.96)
	mats.frame.addBox(0, ascentBaseY+0.33, 0.94, 1.56, 0.07, 0.94)

	// Left and right side cylindrical/faceted ascent propellant tank blisters.
	for _, side := range []float64{-1.0, 1.0} {
		mats.hull.addSphere(side*1.28, ascentBaseY+0.88, -0.08, 0.44, 0.56, 0.54, mlndMaxInt(segs/2, 10), 8)
		mats.foil.addBox(side*1.12, ascentBaseY+0.42, -0.10, 0.42, 0.26, 0.72)
	}

	// Rear equipment bay bustle (-Z) wrapped in gold thermal foil.
	mats.foil.addBox(0, ascentBaseY+0.86, -1.16, 1.32, 1.14, 0.76)
	mats.frame.addBox(0, ascentBaseY+1.44, -1.16, 1.36, 0.06, 0.80)
	mats.frame.addBox(0, ascentBaseY+0.28, -1.16, 1.36, 0.06, 0.80)

	// 6. Twin canted triangular cockpit viewports on forward face (+Z).
	for _, side := range []float64{-1.0, 1.0} {
		// Triangular viewport frame & tinted glass inset.
		cx := side * 0.42
		cy := ascentBaseY + 1.18
		cz := 1.40
		// Outer triangle vertices (canted slightly inward toward nose center).
		pTop := mlndV3(cx-side*0.14, cy+0.24, cz-0.02)
		pOut := mlndV3(cx+side*0.24, cy-0.14, cz-0.06)
		pIn := mlndV3(cx-side*0.18, cy-0.16, cz+0.02)

		// Bezel struts around the triangular viewport.
		mats.frame.addCylinder(pTop, pOut, 0.036, 0.036, 6, true, true)
		mats.frame.addCylinder(pOut, pIn, 0.036, 0.036, 6, true, true)
		mats.frame.addCylinder(pIn, pTop, 0.036, 0.036, 6, true, true)

		// Glass pane triangle (front-facing outward along +Z).
		if side > 0 {
			mats.glass.addTri(pTop, pIn, pOut, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		} else {
			mats.glass.addTri(pTop, pOut, pIn, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		}
	}

	// Forward rectangular EVA hatch below viewports.
	mats.frame.addBox(0, ascentBaseY+0.52, 1.39, 0.64, 0.68, 0.08)
	mats.hull.addBox(0, ascentBaseY+0.52, 1.41, 0.52, 0.56, 0.06)
	mats.cargo.addBox(0.18, ascentBaseY+0.52, 1.45, 0.06, 0.16, 0.04)

	// 7. Four corner RCS thruster quads (each with 4 orthogonal micro-nozzles).
	rcsAngles := []float64{math.Pi / 4, 3 * math.Pi / 4, 5 * math.Pi / 4, 7 * math.Pi / 4}
	for _, ang := range rcsAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		armBase := mlndV3(ca*1.20, ascentBaseY+1.14, sa*1.20)
		podPos := mlndV3(ca*1.56, ascentBaseY+1.14, sa*1.56)
		mats.frame.addCylinder(armBase, podPos, 0.045, 0.040, 8, true, true)
		mats.frame.addSphere(float64(podPos.X), float64(podPos.Y), float64(podPos.Z), 0.085, 0.085, 0.085, 8, 6)

		// Up, down, outward, and tangential micro-thruster bells.
		dirs := []math3d.Vec3{
			mlndV3(0, 1, 0),
			mlndV3(0, -1, 0),
			mlndV3(ca, 0, sa),
			mlndV3(-sa, 0, ca),
		}
		for _, d := range dirs {
			p0 := mlndAdd(podPos, mlndScale(d, 0.06))
			p1 := mlndAdd(podPos, mlndScale(d, 0.22))
			mats.nozzle.addCylinder(p0, p1, 0.022, 0.052, 8, true, true)
		}
	}

	// 8. Top circular docking hatch, steerable S-band dish antenna, and radar/whip antennas.
	mats.frame.addCylinder(mlndV3(0, ascentTopY-0.02, 0.08), mlndV3(0, ascentTopY+0.26, 0.08), 0.52, 0.48, segs, true, true)
	mats.cargo.addTorusRing(0, ascentTopY+0.24, 0.08, 0.49, 0.028, segs, 6)
	mats.hull.addCylinder(mlndV3(0, ascentTopY+0.26, 0.08), mlndV3(0, ascentTopY+0.32, 0.08), 0.44, 0.40, segs, true, true)

	// Steerable S-band parabolic dish on starboard-forward roof.
	dishAz := 0.35 + (rng.float64()-0.5)*0.45
	dishMount := mlndV3(0.68, ascentTopY+0.02, 0.42)
	dishHub := mlndV3(0.82, ascentTopY+0.48, 0.52)
	mats.frame.addCylinder(dishMount, dishHub, 0.032, 0.026, 8, true, true)
	mlndAddParabolicDish(mats.hull, mats.frame, dishHub, mlndNormalizeVec3(mlndV3(math.Sin(dishAz), 0.55, math.Cos(dishAz))), 0.46, 0.14, mlndMaxInt(segs/2, 12))

	// Rendezvous radar dish on port-forward roof.
	radarMount := mlndV3(-0.62, ascentTopY+0.02, 0.50)
	radarHub := mlndV3(-0.68, ascentTopY+0.42, 0.58)
	mats.frame.addCylinder(radarMount, radarHub, 0.028, 0.024, 8, true, true)
	mlndAddParabolicDish(mats.hull, mats.frame, radarHub, mlndNormalizeVec3(mlndV3(-0.18, 0.85, 0.48)), 0.32, 0.09, mlndMaxInt(segs/2, 10))

	// VHF communications whip antennas on rear roof.
	for _, side := range []float64{-0.52, 0.52} {
		mats.frame.addCylinder(
			mlndV3(side, ascentTopY-0.08, -0.78),
			mlndV3(side*1.12, ascentTopY+0.74, -0.88),
			0.016, 0.008, 6, true, true,
		)
	}
}

// mlndBuildCargo builds an industrial unmanned planetary supply lander with an open
// space-frame truss chassis, strapped cargo containers, heavy hydraulic shock-absorber
// legs, quadruple thruster bells, deployable solar wing panels, and avionics mast.
func mlndBuildCargo(mats *mlndMaterials, legs, segs int, rng *mlndRNG) {
	const (
		deckBotY = 1.25
		deckMidY = 2.55
		deckTopY = 3.25
		frameW   = 1.90
		frameD   = 1.90
	)

	// 1. Open space-frame truss chassis (lower thruster deck + upper avionics deck + X-braced columns).
	mats.frame.addBox(0, deckBotY, 0, frameW, 0.16, frameD)
	mats.frame.addBox(0, deckMidY, 0, frameW*0.96, 0.12, frameD*0.96)

	hw := frameW*0.5 - 0.10
	hd := frameD*0.5 - 0.10
	corners := [][2]float64{{-hw, -hd}, {hw, -hd}, {hw, hd}, {-hw, hd}}
	for _, c := range corners {
		mats.frame.addCylinder(mlndV3(c[0], deckBotY, c[1]), mlndV3(c[0], deckMidY, c[1]), 0.065, 0.065, 8, true, true)
	}
	// Perimeter diagonal X-bracing along the open cargo bay sides.
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		// Leave +Z side open for cargo unloading access; X-brace the other three sides.
		if i == 2 {
			continue
		}
		mats.frame.addCylinder(mlndV3(c0[0], deckBotY+0.08, c0[1]), mlndV3(c1[0], deckMidY-0.06, c1[1]), 0.032, 0.032, 6, true, true)
		mats.frame.addCylinder(mlndV3(c1[0], deckBotY+0.08, c1[1]), mlndV3(c0[0], deckMidY-0.06, c0[1]), 0.032, 0.032, 6, true, true)
	}

	// Central gold-foil cryo propellant tanks tucked in the rear core of the truss.
	for _, side := range []float64{-0.42, 0.42} {
		mats.foil.addCylinder(mlndV3(side, deckBotY+0.12, -0.44), mlndV3(side, deckMidY-0.12, -0.44), 0.34, 0.34, segs, true, true)
		mats.foil.addSphere(side, deckMidY-0.12, -0.44, 0.34, 0.16, 0.34, segs, 6)
		mats.frame.addTorusRing(side, deckBotY+0.48, -0.44, 0.355, 0.022, segs, 6)
		mats.frame.addTorusRing(side, deckMidY-0.44, -0.44, 0.355, 0.022, segs, 6)
	}

	// 2. Strapped industrial cargo containers inside the bay and atop the mid deck.
	// Lower bay twin heavy supply pods.
	for _, side := range []float64{-0.44, 0.44} {
		cx := side
		cy := deckBotY + 0.56
		cz := 0.36
		mats.cargo.addBox(cx, cy, cz, 0.72, 0.86, 0.88)
		// Corner bumper ribs & tie-down straps.
		mats.frame.addBox(cx, cy+0.44, cz, 0.76, 0.05, 0.92)
		mats.frame.addBox(cx, cy-0.44, cz, 0.76, 0.05, 0.92)
		mats.frame.addBox(cx, cy, cz, 0.76, 0.90, 0.07)
		mats.hull.addBox(cx, cy+0.08, cz+0.45, 0.42, 0.22, 0.02)
	}

	// Upper deck modular cargo crate stack (seeded layout variation).
	upperContainers := 2
	if rng.float64() > 0.45 {
		upperContainers = 3
	}
	for i := 0; i < upperContainers; i++ {
		frac := 0.0
		if upperContainers == 2 {
			frac = float64(i)*1.0 - 0.5
		} else {
			frac = float64(i-1) * 0.56
		}
		cx := frac * 0.95
		cy := deckMidY + 0.36
		cz := 0.18 + (rng.float64()-0.5)*0.12
		cw := 0.52
		if upperContainers == 2 {
			cw = 0.76
		}
		mats.cargo.addBox(cx, cy, cz, cw, 0.58, 0.96)
		mats.frame.addBox(cx, cy, cz-0.28, cw+0.04, 0.62, 0.05)
		mats.frame.addBox(cx, cy, cz+0.28, cw+0.04, 0.62, 0.05)
		mats.hull.addBox(cx, cy+0.30, cz, cw*0.65, 0.03, 0.50)
	}

	// 3. Quadruple main descent thruster bells underneath the lower thrust deck.
	bellProfile := [][2]float64{
		{0.34, 0.56},
		{0.30, 0.74},
		{0.23, 0.94},
		{0.16, 1.12},
		{0.20, 1.22},
	}
	nozzleOffsets := [][2]float64{{-0.48, -0.48}, {0.48, -0.48}, {0.48, 0.48}, {-0.48, 0.48}}
	for _, off := range nozzleOffsets {
		mats.nozzle.addRevolvedProfile(off[0], 0, off[1], bellProfile, mlndMaxInt(segs/2, 12), 0, false, true)
		mats.nozzle.addCylinder(mlndV3(off[0], 0.92, off[1]), mlndV3(off[0], 1.18, off[1]), 0.14, 0.11, 10, true, true)
		mats.frame.addTorusRing(off[0], 0.64, off[1], 0.33, 0.018, 12, 6)
		// Feed manifold pipe from central core to each engine.
		mats.frame.addCylinder(mlndV3(off[0]*0.35, deckBotY-0.04, off[1]*0.35), mlndV3(off[0], deckBotY-0.08, off[1]), 0.04, 0.04, 8, true, true)
	}

	// 4. Heavy hydraulic shock-absorber landing legs with armored footpads.
	footR := 2.22
	padR := 0.38
	padH := 0.10
	for i := 0; i < legs; i++ {
		ang := math.Pi/4 + float64(i)*(2*math.Pi/float64(legs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca

		hipTop := mlndV3(ca*1.12, deckMidY-0.12, sa*1.12)
		hipBotL := mlndV3(ca*1.04+tx*0.36, deckBotY, sa*1.04+tz*0.36)
		hipBotR := mlndV3(ca*1.04-tx*0.36, deckBotY, sa*1.04-tz*0.36)
		knee := mlndV3(ca*1.76, deckBotY+0.26, sa*1.76)
		foot := mlndV3(ca*footR, padH, sa*footR)

		// Heavy upper hydraulic cylinder + bright lower piston rod.
		mats.frame.addCylinder(hipTop, knee, 0.092, 0.084, 10, true, true)
		mats.hull.addCylinder(knee, foot, 0.062, 0.056, 10, true, true)
		mats.cargo.addTorusRing(float64(knee.X), float64(knee.Y), float64(knee.Z), 0.095, 0.025, 10, 6)

		// Dual lower A-frame stabilizer braces.
		mats.frame.addCylinder(hipBotL, knee, 0.048, 0.044, 8, true, true)
		mats.frame.addCylinder(hipBotR, knee, 0.048, 0.044, 8, true, true)
		mats.frame.addCylinder(hipBotL, mlndLerp(knee, foot, 0.45), 0.036, 0.034, 8, true, true)
		mats.frame.addCylinder(hipBotR, mlndLerp(knee, foot, 0.45), 0.036, 0.034, 8, true, true)

		// Armored hexagonal footpad grounded at Y = 0.
		mats.nozzle.addFacetedProfile(float64(foot.X), 0, float64(foot.Z), [][2]float64{
			{padR * 0.88, 0.0},
			{padR, padH * 0.55},
			{padR * 0.82, padH},
		}, 6, ang, true, true)
		mats.frame.addCylinder(mlndV3(float64(foot.X), padH, float64(foot.Z)), mlndV3(float64(foot.X), padH+0.14, float64(foot.Z)), 0.11, 0.08, 8, true, true)
	}

	// 5. Deployable twin solar wing panels extending left (-X) and right (+X).
	wingY := deckMidY + 0.10
	for _, side := range []float64{-1.0, 1.0} {
		// Boom arm.
		mats.frame.addCylinder(mlndV3(side*0.92, wingY, -0.20), mlndV3(side*2.32, wingY+0.26, -0.20), 0.038, 0.032, 8, true, true)

		// Three articulated photovoltaic panel segments per wing.
		wingDir := mlndNormalizeVec3(mlndV3(side, 0.18, 0))
		wingNormal := mlndNormalizeVec3(mlndV3(-side*0.18, 1.0, 0))
		wingDepth := mlndV3(0, 0, 1)
		for seg := 0; seg < 3; seg++ {
			dist := 1.24 + float64(seg)*0.48
			center := mlndV3(side*dist, wingY+0.04+float64(seg)*0.086, -0.20)
			mats.frame.addOrientedBox(center, wingDir, wingNormal, wingDepth, 0.44, 0.035, 1.06)
			mats.solar.addOrientedBox(mlndAdd(center, mlndScale(wingNormal, 0.014)), wingDir, wingNormal, wingDepth, 0.38, 0.022, 0.96)
		}
	}

	// 6. Top autonomous avionics bay, optical terrain sensor, and high-gain dish mast.
	mats.hull.addFacetedProfile(0, 0, -0.45, [][2]float64{
		{0.58, deckMidY + 0.06},
		{0.58, deckTopY + 0.25},
		{0.46, deckTopY + 0.42},
	}, 6, 0, true, true)
	mats.foil.addFacetedProfile(0, 0, -0.45, [][2]float64{
		{0.48, deckTopY + 0.42},
		{0.34, deckTopY + 0.56},
	}, 6, 0, true, true)

	// Optical navigation camera pod on +Z face of avionics bay.
	mats.frame.addBox(0, deckTopY+0.12, 0.08, 0.30, 0.24, 0.22)
	mats.glass.addCylinder(mlndV3(0, deckTopY+0.12, 0.18), mlndV3(0, deckTopY+0.12, 0.23), 0.08, 0.08, 10, true, true)

	// High-gain parabolic comms dish & beacon mast.
	dishHub := mlndV3(0.46, deckTopY+0.88, -0.52)
	mats.frame.addCylinder(mlndV3(0.28, deckTopY+0.42, -0.48), dishHub, 0.028, 0.024, 8, true, true)
	az := (rng.float64() - 0.5) * 0.7
	mlndAddParabolicDish(mats.hull, mats.frame, dishHub, mlndNormalizeVec3(mlndV3(math.Sin(az), 0.62, math.Cos(az))), 0.42, 0.12, mlndMaxInt(segs/2, 12))

	mats.frame.addCylinder(mlndV3(-0.32, deckTopY+0.42, -0.56), mlndV3(-0.32, deckTopY+1.38, -0.56), 0.022, 0.014, 8, true, true)
	mats.cargo.addSphere(-0.32, deckTopY+1.42, -0.56, 0.055, 0.055, 0.055, 8, 6)
}

// mlndBuildColony builds a sleek sci-fi pressurized cylindrical/conical Mars habitat
// lander with a flared heat-shield belly skirt, 6 radial landing struts, recessed
// airlock porch with boarding stairs, observation windows, and a rooftop comms mast.
func mlndBuildColony(mats *mlndMaterials, legs, segs int, rng *mlndRNG) {
	const (
		bellyBotY = 0.85
		skirtTopY = 1.48
		cylTopY   = 3.72
		noseTopY  = 4.86
		hullR     = 1.66
	)

	// 1. Ablative heat-shield belly skirt + recessed base retro-thrusters.
	skirtProfile := [][2]float64{
		{hullR * 0.58, bellyBotY},
		{hullR * 0.96, bellyBotY + 0.18},
		{hullR * 1.12, skirtTopY - 0.10},
		{hullR * 1.04, skirtTopY},
	}
	mats.nozzle.addRevolvedProfile(0, 0, 0, skirtProfile, segs, 0, true, true)
	mats.frame.addTorusRing(0, skirtTopY-0.02, 0, hullR*1.05, 0.042, segs, 8)

	// Central cluster of 3 retro-descent engine bells tucked inside the heat shield.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3)
		nx := math.Cos(ang) * 0.44
		nz := math.Sin(ang) * 0.44
		mats.nozzle.addRevolvedProfile(nx, 0, nz, [][2]float64{
			{0.26, 0.52},
			{0.22, 0.72},
			{0.15, 0.92},
		}, mlndMaxInt(segs/2, 10), 0, false, true)
	}

	// 2. Sleek pressurized cylindrical/conical Mars habitat hull.
	hullProfile := [][2]float64{
		{hullR * 1.02, skirtTopY},
		{hullR * 0.98, skirtTopY + 0.40},
		{hullR * 0.93, cylTopY},
		{hullR * 0.72, noseTopY - 0.36},
		{hullR * 0.46, noseTopY},
	}
	mats.hull.addRevolvedProfile(0, 0, 0, hullProfile, segs, 0, true, true)

	// Thermal foil lower service collar & orange mission stripe band.
	mats.foil.addRevolvedProfile(0, 0, 0, [][2]float64{
		{hullR * 1.035, skirtTopY + 0.02},
		{hullR * 1.015, skirtTopY + 0.26},
	}, segs, 0, false, false)
	mats.cargo.addRevolvedProfile(0, 0, 0, [][2]float64{
		{hullR * 0.965, 2.52},
		{hullR * 0.958, 2.74},
	}, segs, 0, false, false)

	// Horizontal structural seam rings.
	mats.frame.addTorusRing(0, 2.50, 0, hullR*0.965, 0.024, segs, 6)
	mats.frame.addTorusRing(0, cylTopY, 0, hullR*0.935, 0.032, segs, 6)

	// 3. Recessed forward airlock porch (+Z) with pressure hatch, handrails, and boarding stairs.
	airlockY := skirtTopY + 0.78
	// Outer aerodynamic airlock housing blister.
	mats.hull.addBox(0, airlockY, hullR*0.86, 1.18, 1.38, 0.62)
	mats.frame.addBox(0, airlockY+0.68, hullR*0.88, 1.24, 0.08, 0.66)
	// Recessed dark airlock alcove frame.
	mats.frame.addBox(0, airlockY-0.02, hullR*1.12, 0.88, 1.14, 0.16)
	// Pressure hatch door + circular viewport + wheel latch.
	mats.hull.addBox(0, airlockY-0.02, hullR*1.16, 0.72, 0.98, 0.06)
	mats.glass.addCylinder(mlndV3(0, airlockY+0.20, hullR*1.17), mlndV3(0, airlockY+0.20, hullR*1.21), 0.16, 0.16, 12, true, true)
	mats.frame.addTorusRing(0, airlockY+0.20, hullR*1.20, 0.165, 0.022, 12, 6)
	mats.cargo.addCylinder(mlndV3(0.20, airlockY-0.14, hullR*1.19), mlndV3(0.20, airlockY-0.14, hullR*1.25), 0.07, 0.07, 10, true, true)

	// Fold-down exterior airlock porch platform & side railings.
	porchY := skirtTopY + 0.06
	porchZ := hullR*1.18 + 0.28
	mats.frame.addBox(0, porchY, porchZ, 1.12, 0.07, 0.62)
	for _, side := range []float64{-0.52, 0.52} {
		mats.frame.addCylinder(mlndV3(side, porchY, porchZ+0.26), mlndV3(side, porchY+0.62, porchZ+0.26), 0.020, 0.020, 6, true, true)
		mats.frame.addCylinder(mlndV3(side, porchY+0.62, porchZ+0.26), mlndV3(side, porchY+0.62, porchZ-0.28), 0.020, 0.020, 6, true, true)
	}
	// Angled boarding staircase from airlock porch down to ground level.
	stairTop := mlndV3(0, porchY, porchZ+0.28)
	stairBot := mlndV3(0, 0.06, porchZ+1.06)
	for _, side := range []float64{-0.32, 0.32} {
		mats.frame.addCylinder(
			mlndV3(side, float64(stairTop.Y), float64(stairTop.Z)),
			mlndV3(side, float64(stairBot.Y), float64(stairBot.Z)),
			0.026, 0.026, 6, true, true,
		)
	}
	const stepCount = 6
	for s := 0; s < stepCount; s++ {
		t := float64(s+1) / float64(stepCount+1)
		p := mlndLerp(stairBot, stairTop, t)
		mats.frame.addBox(0, float64(p.Y), float64(p.Z), 0.64, 0.032, 0.14)
	}

	// 4. Upper deck panoramic observation windows around the habitat ring.
	winY := 3.22
	winR := hullR * 0.945
	for i := 0; i < 6; i++ {
		ang := math.Pi/6 + float64(i)*(2*math.Pi/6)
		ca, sa := math.Cos(ang), math.Sin(ang)
		xAxis := mlndV3(-sa, 0, ca)
		zAxis := mlndV3(ca, 0, sa)
		center := mlndV3(ca*winR, winY, sa*winR)
		mats.frame.addOrientedBox(center, xAxis, mlndV3(0, 1, 0), zAxis, 0.56, 0.34, 0.10)
		mats.glass.addOrientedBox(mlndAdd(center, mlndScale(zAxis, 0.03)), xAxis, mlndV3(0, 1, 0), zAxis, 0.46, 0.24, 0.06)
	}

	// 5. Radial landing struts (default 6) with aerodynamic fairings and circular pads.
	footR := 2.48
	padR := 0.30
	padH := 0.08
	for i := 0; i < legs; i++ {
		// Offset by half-step from +Z so the forward airlock stairs sit cleanly between two front legs.
		ang := math.Pi/2 + (float64(i)+0.5)*(2*math.Pi/float64(legs))
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Swept aerodynamic upper leg fairing emerging from the heat shield skirt.
		fairingTop := mlndV3(ca*hullR*0.95, skirtTopY+0.68, sa*hullR*0.95)
		fairingMid := mlndV3(ca*(hullR+0.26), skirtTopY-0.02, sa*(hullR+0.26))
		mats.hull.addCylinder(fairingTop, fairingMid, 0.16, 0.12, 8, true, true)

		// Main telescoping landing strut & diagonal inner brace.
		foot := mlndV3(ca*footR, padH, sa*footR)
		knee := mlndLerp(fairingMid, foot, 0.42)
		mats.frame.addCylinder(fairingMid, knee, 0.072, 0.062, 10, true, true)
		mats.hull.addCylinder(knee, foot, 0.048, 0.044, 10, true, true)

		innerAnchor := mlndV3(ca*hullR*0.84, bellyBotY+0.20, sa*hullR*0.84)
		mats.frame.addCylinder(innerAnchor, knee, 0.042, 0.038, 8, true, true)

		// Wide circular landing pad grounded at Y = 0.
		mats.nozzle.addRevolvedProfile(float64(foot.X), 0, float64(foot.Z), [][2]float64{
			{padR * 0.85, 0.0},
			{padR, padH * 0.6},
			{padR * 0.78, padH},
		}, mlndMaxInt(segs/2, 10), 0, true, true)
		mats.frame.addCylinder(mlndV3(float64(foot.X), padH, float64(foot.Z)), mlndV3(float64(foot.X), padH+0.10, float64(foot.Z)), 0.09, 0.07, 8, true, true)
	}

	// External O2/CH4 life-support tank pods along the rear-side flanks.
	for _, ang := range []float64{-math.Pi * 0.72, -math.Pi * 0.28} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := ca*(hullR+0.08), sa*(hullR+0.08)
		mats.hull.addCylinder(mlndV3(tx, skirtTopY+0.34, tz), mlndV3(tx, skirtTopY+1.36, tz), 0.24, 0.24, 10, true, true)
		mats.foil.addSphere(tx, skirtTopY+1.36, tz, 0.24, 0.14, 0.24, 10, 6)
		mats.foil.addSphere(tx, skirtTopY+0.34, tz, 0.24, 0.14, 0.24, 10, 6)
		mats.frame.addTorusRing(tx, skirtTopY+0.85, tz, 0.255, 0.020, 10, 6)
	}

	// 6. Top docking collar, rooftop comms mast, deep-space dish, and solar radiator fins.
	mats.frame.addCylinder(mlndV3(0, noseTopY-0.02, 0), mlndV3(0, noseTopY+0.24, 0), 0.68, 0.62, segs, true, true)
	mats.cargo.addTorusRing(0, noseTopY+0.22, 0, 0.63, 0.032, segs, 6)
	mats.hull.addCylinder(mlndV3(0, noseTopY+0.24, 0), mlndV3(0, noseTopY+0.30, 0), 0.56, 0.50, segs, true, true)

	// Rooftop communications mast on the rear rim.
	mastX := (rng.float64() - 0.5) * 0.35
	mastZ := -0.82
	mastBase := mlndV3(mastX, noseTopY-0.22, mastZ)
	mastTop := mlndV3(mastX, noseTopY+1.26, mastZ)
	mats.frame.addCylinder(mastBase, mastTop, 0.065, 0.026, 10, true, true)
	// Crossbar sensor booms.
	mats.frame.addCylinder(mlndV3(mastX-0.36, noseTopY+0.96, mastZ), mlndV3(mastX+0.36, noseTopY+0.96, mastZ), 0.018, 0.018, 6, true, true)
	mats.cargo.addSphere(mastX, noseTopY+1.30, mastZ, 0.055, 0.055, 0.055, 8, 6)

	// Parabolic deep-space dish mounted on the mast.
	dishHub := mlndV3(mastX+0.24, noseTopY+0.68, mastZ-0.12)
	mats.frame.addCylinder(mlndV3(mastX, noseTopY+0.64, mastZ), dishHub, 0.028, 0.024, 8, true, true)
	dishAz := 0.25 + (rng.float64()-0.5)*0.5
	mlndAddParabolicDish(mats.hull, mats.frame, dishHub, mlndNormalizeVec3(mlndV3(math.Sin(dishAz), 0.52, -math.Cos(dishAz))), 0.44, 0.13, mlndMaxInt(segs/2, 12))

	// Twin rooftop solar/thermal radiator fins flanking the upper cone.
	for _, side := range []float64{-1.0, 1.0} {
		dir := mlndNormalizeVec3(mlndV3(side, 0.28, 0))
		norm := mlndNormalizeVec3(mlndV3(-side*0.28, 1.0, 0))
		center := mlndV3(side*1.12, noseTopY-0.46, -0.18)
		mats.frame.addOrientedBox(center, dir, norm, mlndV3(0, 0, 1), 0.66, 0.04, 0.72)
		mats.solar.addOrientedBox(mlndAdd(center, mlndScale(norm, 0.015)), dir, norm, mlndV3(0, 0, 1), 0.58, 0.025, 0.64)
	}
}

// mlndAddParabolicDish builds an oriented parabolic dish reflector with a central
// feed-horn stalk and tripod braces.
func mlndAddParabolicDish(dishSub, frameSub *mlndSubmesh, hub, aimDir math3d.Vec3, radius, depth float64, segs int) {
	aim := mlndNormalizeVec3(aimDir)
	u, v := mlndOrthoBasis(aim)

	const rings = 4
	ringRadii := make([]float64, rings+1)
	ringDepth := make([]float64, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		ringRadii[r] = radius * t
		ringDepth[r] = depth * t * t
	}

	pointAt := func(rIdx, sIdx int, backOffset float64) math3d.Vec3 {
		ang := float64(sIdx) * 2 * math.Pi / float64(segs)
		rad := ringRadii[rIdx]
		d := ringDepth[rIdx] - backOffset
		offset := mlndAdd(
			mlndAdd(mlndScale(u, math.Cos(ang)*rad), mlndScale(v, math.Sin(ang)*rad)),
			mlndScale(aim, d),
		)
		return mlndAdd(hub, offset)
	}

	const thick = 0.024
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			// Concave front face.
			f00 := pointAt(r, s, 0)
			f10 := pointAt(r+1, s, 0)
			f11 := pointAt(r+1, sn, 0)
			f01 := pointAt(r, sn, 0)
			if r == 0 {
				dishSub.addTri(f00, f11, f10, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
			} else {
				dishSub.addQuad(f01, f00, f10, f11, 1, 0, 0, 1)
			}

			// Convex back shell.
			b00 := pointAt(r, s, thick)
			b10 := pointAt(r+1, s, thick)
			b11 := pointAt(r+1, sn, thick)
			b01 := pointAt(r, sn, thick)
			if r == 0 {
				dishSub.addTri(b00, b10, b11, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
			} else {
				dishSub.addQuad(b10, b00, b01, b11, 1, 0, 0, 1)
			}
		}
	}
	// Outer rim cap.
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		f0 := pointAt(rings, s, 0)
		f1 := pointAt(rings, sn, 0)
		b1 := pointAt(rings, sn, thick)
		b0 := pointAt(rings, s, thick)
		dishSub.addQuad(f1, f0, b0, b1, 1, 0, 0, 1)
	}

	// Feed horn stalk & tripod struts.
	feedTip := mlndAdd(hub, mlndScale(aim, depth+radius*0.48))
	frameSub.addCylinder(hub, feedTip, 0.018, 0.026, 8, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3)
		rimPt := mlndAdd(hub, mlndAdd(
			mlndAdd(mlndScale(u, math.Cos(ang)*radius*0.86), mlndScale(v, math.Sin(ang)*radius*0.86)),
			mlndScale(aim, depth*0.74),
		))
		frameSub.addCylinder(rimPt, feedTip, 0.010, 0.010, 6, true, true)
	}
}

// mlndFitAndGround scales the assembly to the requested width, height, and depth,
// centers it on X and Z, and shifts Y so the lowest vertex sits on Y = 0.
func mlndFitAndGround(mats *mlndMaterials, targetW, targetH, targetD float64) {
	subs := mlndAllSubmeshes(mats)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)

	found := false
	for _, s := range subs {
		for _, p := range s.positions {
			found = true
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
	if !found {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx, ny, nz := mlndNormalize3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ)
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

type mlndSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlndSubmesh) addVertex(p math3d.Vec3, n math3d.Vec3, u, v float32) uint32 {
	nx, ny, nz := mlndNormalize3(float64(n.X), float64(n.Y), float64(n.Z))
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mlndSubmesh) addTri(a, b, c math3d.Vec3, uvA, uvB, uvC math3d.Vec2) {
	ab := mlndSub(b, a)
	ac := mlndSub(c, a)
	cr := mlndCross(ab, ac)
	if mlndLenVec3(cr) < 1e-10 {
		return
	}
	n := mlndNormalizeVec3(cr)
	ia := m.addVertex(a, n, uvA.X, uvA.Y)
	ib := m.addVertex(b, n, uvB.X, uvB.Y)
	ic := m.addVertex(c, n, uvC.X, uvC.Y)
	m.indices = append(m.indices, ia, ib, ic)
}

func (m *mlndSubmesh) addQuad(a, b, c, d math3d.Vec3, u0, v0, u1, v1 float32) {
	ab := mlndSub(b, a)
	ac := mlndSub(c, a)
	cr := mlndCross(ab, ac)
	if mlndLenVec3(cr) < 1e-10 {
		cr = mlndCross(mlndSub(c, a), mlndSub(d, a))
		if mlndLenVec3(cr) < 1e-10 {
			return
		}
	}
	n := mlndNormalizeVec3(cr)
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.indices = append(m.indices, ia, ib, ic, ia, ic, id)
}

func (m *mlndSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mlndV3(cx, cy, cz), mlndV3(1, 0, 0), mlndV3(0, 1, 0), mlndV3(0, 0, 1), sx, sy, sz)
}

func (m *mlndSubmesh) addOrientedBox(center, xAxis, yAxis, zAxis math3d.Vec3, sx, sy, sz float64) {
	hx := mlndScale(mlndNormalizeVec3(xAxis), sx*0.5)
	hy := mlndScale(mlndNormalizeVec3(yAxis), sy*0.5)
	hz := mlndScale(mlndNormalizeVec3(zAxis), sz*0.5)

	corner := func(dx, dy, dz float64) math3d.Vec3 {
		return mlndAdd(center, mlndAdd(mlndAdd(mlndScale(hx, dx), mlndScale(hy, dy)), mlndScale(hz, dz)))
	}

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p110 := corner(1, 1, -1)
	p010 := corner(-1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p111 := corner(1, 1, 1)
	p011 := corner(-1, 1, 1)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func (m *mlndSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mlndSub(p1, p0)
	length := mlndLenVec3(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := mlndScale(axis, 1.0/length)
	u, v := mlndOrthoBasis(dir)

	slope := (r0 - r1) / length
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mlndAdd(mlndScale(u, ca), mlndScale(v, sa))
		n := mlndNormalizeVec3(mlndAdd(radDir, mlndScale(dir, slope)))

		v0 := mlndAdd(p0, mlndScale(radDir, r0))
		v1 := mlndAdd(p1, mlndScale(radDir, r1))
		m.addVertex(v0, n, float32(t), 0)
		m.addVertex(v1, n, float32(t), 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mlndScale(dir, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mlndAdd(mlndScale(u, ca), mlndScale(v, sa))
			m.addVertex(mlndAdd(p0, mlndScale(radDir, r0)), n0, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(ni), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mlndAdd(mlndScale(u, ca), mlndScale(v, sa))
			m.addVertex(mlndAdd(p1, mlndScale(radDir, r1)), dir, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(ni))
		}
	}
}

// addRevolvedProfile revolves a (radius, y) profile around the vertical Y axis
// with smooth radial normals.
func (m *mlndSubmesh) addRevolvedProfile(cx, cy, cz float64, profile [][2]float64, segs int, phase float64, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for p := 0; p < len(profile)-1; p++ {
		r0, y0 := profile[p][0], cy+profile[p][1]
		r1, y1 := profile[p+1][0], cy+profile[p+1][1]
		dy := y1 - y0
		dr := r1 - r0
		// Outward normal in (r, y) plane is (dy, -dr) when y increases upward.
		nr, ny := dy, -dr
		if math.Hypot(nr, ny) < 1e-9 {
			continue
		}
		base := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := phase + t*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mlndNormalizeVec3(mlndV3(ca*nr, ny, sa*nr))
			m.addVertex(mlndV3(cx+ca*r0, y0, cz+sa*r0), n, float32(t), float32(p)/float32(len(profile)-1))
			m.addVertex(mlndV3(cx+ca*r1, y1, cz+sa*r1), n, float32(t), float32(p+1)/float32(len(profile)-1))
		}
		for i := 0; i < segs; i++ {
			i0 := base + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], cy+profile[0][1]
		nDown := mlndV3(0, -1, 0)
		cIdx := m.addVertex(mlndV3(cx, y0, cz), nDown, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := phase + float64(i)*2*math.Pi/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mlndV3(cx+ca*r0, y0, cz+sa*r0), nDown, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(ni))
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r1, y1 := profile[len(profile)-1][0], cy+profile[len(profile)-1][1]
		nUp := mlndV3(0, 1, 0)
		cIdx := m.addVertex(mlndV3(cx, y1, cz), nUp, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := phase + float64(i)*2*math.Pi/float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mlndV3(cx+ca*r1, y1, cz+sa*r1), nUp, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ringStart+uint32(ni), ringStart+uint32(i))
		}
	}
}

// addFacetedProfile revolves a (radius, y) profile around Y with crisp flat-shaded facets.
func (m *mlndSubmesh) addFacetedProfile(cx, cy, cz float64, profile [][2]float64, sides int, phase float64, capBottom, capTop bool) {
	if len(profile) < 2 || sides < 3 {
		return
	}
	for p := 0; p < len(profile)-1; p++ {
		r0, y0 := profile[p][0], cy+profile[p][1]
		r1, y1 := profile[p+1][0], cy+profile[p+1][1]
		for i := 0; i < sides; i++ {
			a0 := phase + float64(i)*2*math.Pi/float64(sides)
			a1 := phase + float64(i+1)*2*math.Pi/float64(sides)
			p00 := mlndV3(cx+math.Cos(a0)*r0, y0, cz+math.Sin(a0)*r0)
			p10 := mlndV3(cx+math.Cos(a1)*r0, y0, cz+math.Sin(a1)*r0)
			p11 := mlndV3(cx+math.Cos(a1)*r1, y1, cz+math.Sin(a1)*r1)
			p01 := mlndV3(cx+math.Cos(a0)*r1, y1, cz+math.Sin(a0)*r1)
			// Outward-facing CCW quad when y1 > y0.
			m.addQuad(p00, p01, p11, p10, 0, 0, 1, 1)
		}
	}
	if capBottom && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], cy+profile[0][1]
		c := mlndV3(cx, y0, cz)
		for i := 0; i < sides; i++ {
			a0 := phase + float64(i)*2*math.Pi/float64(sides)
			a1 := phase + float64(i+1)*2*math.Pi/float64(sides)
			p0 := mlndV3(cx+math.Cos(a0)*r0, y0, cz+math.Sin(a0)*r0)
			p1 := mlndV3(cx+math.Cos(a1)*r0, y0, cz+math.Sin(a1)*r0)
			m.addTri(c, p0, p1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r1, y1 := profile[len(profile)-1][0], cy+profile[len(profile)-1][1]
		c := mlndV3(cx, y1, cz)
		for i := 0; i < sides; i++ {
			a0 := phase + float64(i)*2*math.Pi/float64(sides)
			a1 := phase + float64(i+1)*2*math.Pi/float64(sides)
			p0 := mlndV3(cx+math.Cos(a0)*r1, y1, cz+math.Sin(a0)*r1)
			p1 := mlndV3(cx+math.Cos(a1)*r1, y1, cz+math.Sin(a1)*r1)
			m.addTri(c, p1, p0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		}
	}
}

func (m *mlndSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 3 {
		return
	}
	base := uint32(len(m.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*sp*ct
			py := cy + ry*cp
			pz := cz + rz*sp*st
			nx := sp * ct / math.Max(rx, 1e-6)
			ny := cp / math.Max(ry, 1e-6)
			nz := sp * st / math.Max(rz, 1e-6)
			m.addVertex(mlndV3(px, py, pz), mlndV3(nx, ny, nz), float32(u), float32(v))
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				m.indices = append(m.indices, i0, i1, i2)
			}
			if r < rings-1 {
				m.indices = append(m.indices, i1, i3, i2)
			}
		}
	}
}

func (m *mlndSubmesh) addTorusRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx, ny, nz := cp*ct, sp, cp*st
			m.addVertex(mlndV3(px, py, pz), mlndV3(nx, ny, nz), float32(u), float32(v))
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

// Deterministic SplitMix64 PRNG.
type mlndRNG struct {
	state uint64
}

func mlndNewRNG(seed int64) *mlndRNG {
	return &mlndRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mlndRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlndRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mlndV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mlndAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mlndSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mlndScale(v math3d.Vec3, s float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(float64(v.X) * s), Y: float32(float64(v.Y) * s), Z: float32(float64(v.Z) * s)}
}

func mlndLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return mlndAdd(mlndScale(a, 1-t), mlndScale(b, t))
}

func mlndCross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mlndV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mlndLenVec3(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mlndNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mlndNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	nx, ny, nz := mlndNormalize3(float64(v.X), float64(v.Y), float64(v.Z))
	return mlndV3(nx, ny, nz)
}

func mlndOrthoBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	up := mlndV3(0, 1, 0)
	if math.Abs(float64(n.Y)) > 0.92 {
		up = mlndV3(1, 0, 0)
	}
	u := mlndNormalizeVec3(mlndCross(up, n))
	v := mlndNormalizeVec3(mlndCross(n, u))
	return u, v
}

func mlndIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlndMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mlndCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mlndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlander-*.tmp")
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
