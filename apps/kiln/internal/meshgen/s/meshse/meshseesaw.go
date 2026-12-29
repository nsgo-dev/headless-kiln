package meshse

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
	mseswDefaultStyle = "classic"
	mseswDefaultTilt  = 10.0
	mseswDefaultSeed  = int64(1)
)

var MeshseesawCommand = &clikit.Command{
	Name:    "meshseesaw",
	Summary: "Generate procedural playground classic plank teeter-totter, spring-mounted rocker seesaw, and 4-seat quad park seesaw GLBs",
	Define:  mseswDefine,
}

type mseswOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tilt   float64
	Seed   int64
}

type mseswReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mseswResult struct {
	clikit.Result
	mseswReport
}

func mseswDefaultOptions() mseswOptions {
	return mseswOptions{
		Style:  mseswDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Tilt:   mseswDefaultTilt,
		Seed:   mseswDefaultSeed,
	}
}

func mseswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mseswDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tilt    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "seesaw `style`: classic, spring, or quad")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` along beam axis in meters (0 uses style default; 1.0..8.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default; 0.3..4.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.4..3.0)")
	fs.Float64Var(&tilt, "tilt", defaults.Tilt, "beam tilt `angle` in degrees (-20..20)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for color and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh seesaw takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh seesaw needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "spring", "quad":
		default:
			return clikit.Usagef("-style must be classic, spring, or quad, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 1.0 || width > 8.0)) {
			return clikit.Usagef("-width must be 0 or in [1.0, 8.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 0.3 || depth > 4.0)) {
			return clikit.Usagef("-depth must be 0 or in [0.3, 4.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.4 || height > 3.0)) {
			return clikit.Usagef("-height must be 0 or in [0.4, 3.0], got %v", height)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < -20 || tilt > 20 {
			return clikit.Usagef("-tilt must be in [-20, 20], got %v", tilt)
		}

		opts := mseswOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tilt:   tilt,
			Seed:   seed,
		}

		rep, err := mseswWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mseswResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshseesaw"},
			mseswReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, tilt=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tilt, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mseswMaterials struct {
	plankPaint  *mseswSubmesh
	beamCoat    *mseswSubmesh
	galvSteel   *mseswSubmesh
	springSteel *mseswSubmesh
	moldedSeat  *mseswSubmesh
	rubberGrip  *mseswSubmesh
	bumperTire  *mseswSubmesh
	concrete    *mseswSubmesh
}

func mseswNewMaterials() *mseswMaterials {
	return &mseswMaterials{
		plankPaint:  &mseswSubmesh{},
		beamCoat:    &mseswSubmesh{},
		galvSteel:   &mseswSubmesh{},
		springSteel: &mseswSubmesh{},
		moldedSeat:  &mseswSubmesh{},
		rubberGrip:  &mseswSubmesh{},
		bumperTire:  &mseswSubmesh{},
		concrete:    &mseswSubmesh{},
	}
}

func (m *mseswMaterials) allSubmeshes() []*mseswSubmesh {
	return []*mseswSubmesh{
		m.plankPaint,
		m.beamCoat,
		m.galvSteel,
		m.springSteel,
		m.moldedSeat,
		m.rubberGrip,
		m.bumperTire,
		m.concrete,
	}
}

func (m *mseswMaterials) appendRotatedZ(other *mseswMaterials, pivotX, pivotY, angleRad float64) {
	dst := m.allSubmeshes()
	src := other.allSubmeshes()
	for i := range dst {
		if len(src[i].positions) == 0 {
			continue
		}
		if math.Abs(angleRad) > 1e-8 {
			src[i].rotateZAround(pivotX, pivotY, angleRad)
		}
		dst[i].appendSubmesh(src[i])
	}
}

func mseswBuild(opts mseswOptions) (*scenemodel.Built, mseswReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "classic", "spring", "quad":
	default:
		return nil, mseswReport{}, fmt.Errorf("gen mesh seesaw: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mseswReport{}, errors.New("gen mesh seesaw: width must be finite and >= 0")
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mseswReport{}, errors.New("gen mesh seesaw: depth must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mseswReport{}, errors.New("gen mesh seesaw: height must be finite and >= 0")
	}
	if math.IsNaN(opts.Tilt) || math.IsInf(opts.Tilt, 0) || opts.Tilt < -20 || opts.Tilt > 20 {
		return nil, mseswReport{}, errors.New("gen mesh seesaw: tilt must be in [-20, 20]")
	}

	rng := mseswNewRNG(opts.Seed)
	mats := mseswNewMaterials()

	switch style {
	case "classic":
		mseswBuildClassic(mats, opts, rng)
	case "spring":
		mseswBuildSpring(mats, opts, rng)
	case "quad":
		mseswBuildQuad(mats, opts, rng)
	}

	allSubs := mats.allSubmeshes()

	// Scale to requested target dimensions if specified.
	rawMin, rawMax := mseswComputeBounds(allSubs)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, sub := range allSubs {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y = 0.
	curMin, _ := mseswComputeBounds(allSubs)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shift := float32(-curMin[1])
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	// Select playground color palette subtly influenced by seed.
	plankColors := []math3d.Vec4{
		{X: 0.78, Y: 0.16, Z: 0.14, W: 1.0}, // classic park red
		{X: 0.15, Y: 0.42, Z: 0.74, W: 1.0}, // playground cobalt blue
		{X: 0.16, Y: 0.56, Z: 0.28, W: 1.0}, // park green
		{X: 0.86, Y: 0.52, Z: 0.10, W: 1.0}, // warm amber orange
	}
	beamColors := []math3d.Vec4{
		{X: 0.12, Y: 0.48, Z: 0.72, W: 1.0}, // powder-coat sky blue
		{X: 0.82, Y: 0.24, Z: 0.15, W: 1.0}, // powder-coat vermilion
		{X: 0.14, Y: 0.58, Z: 0.44, W: 1.0}, // powder-coat teal
	}
	seatColors := []math3d.Vec4{
		{X: 0.94, Y: 0.74, Z: 0.10, W: 1.0}, // sunny yellow HDPE
		{X: 0.92, Y: 0.36, Z: 0.10, W: 1.0}, // tangerine HDPE
		{X: 0.18, Y: 0.62, Z: 0.84, W: 1.0}, // bright cyan HDPE
	}
	plankCol := plankColors[int(rng.nextUint64()%uint64(len(plankColors)))]
	beamCol := beamColors[int(rng.nextUint64()%uint64(len(beamColors)))]
	seatCol := seatColors[int(rng.nextUint64()%uint64(len(seatColors)))]

	type matEntry struct {
		sub *mseswSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: mats.plankPaint,
			mat: scenemodel.Material{
				Name:      "seesaw_plank_paint",
				BaseColor: plankCol,
				Roughness: 0.50,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.beamCoat,
			mat: scenemodel.Material{
				Name:      "seesaw_beam_coat",
				BaseColor: beamCol,
				Roughness: 0.34,
				Metallic:  0.24,
			},
		},
		{
			sub: mats.galvSteel,
			mat: scenemodel.Material{
				Name:      "seesaw_galv_steel",
				BaseColor: math3d.Vec4{X: 0.70, Y: 0.73, Z: 0.76, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.springSteel,
			mat: scenemodel.Material{
				Name:      "seesaw_spring_steel",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.12, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.moldedSeat,
			mat: scenemodel.Material{
				Name:      "seesaw_molded_seat",
				BaseColor: seatCol,
				Roughness: 0.42,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.rubberGrip,
			mat: scenemodel.Material{
				Name:      "seesaw_rubber_grip",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.bumperTire,
			mat: scenemodel.Material{
				Name:      "seesaw_bumper_tire",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.concrete,
			mat: scenemodel.Material{
				Name:      "seesaw_concrete_foot",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.63, Z: 0.60, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "seesaw_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mseswReport{}, fmt.Errorf("gen mesh seesaw: build scene graph: %w", err)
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
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mseswComputeBounds(allSubs)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mseswCleanVec3(bMin)
	bMax = mseswCleanVec3(bMax)

	rep := mseswReport{
		Style:     style,
		Width:     mseswRound4(bMax[0] - bMin[0]),
		Depth:     mseswRound4(bMax[2] - bMin[2]),
		Height:    mseswRound4(bMax[1] - bMin[1]),
		Tilt:      opts.Tilt,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mseswWriteGLB(outPath string, opts mseswOptions) (mseswReport, error) {
	built, rep, err := mseswBuild(opts)
	if err != nil {
		return mseswReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mseswReport{}, fmt.Errorf("gen mesh seesaw: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mseswReport{}, fmt.Errorf("gen mesh seesaw: mkdir: %w", err)
	}
	if err := mseswWriteFileAtomic(outPath, glbBytes); err != nil {
		return mseswReport{}, fmt.Errorf("gen mesh seesaw: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mseswWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshseesaw-*.tmp")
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

// --- Style 1: Classic Playground Plank Teeter-Totter ---

func mseswBuildClassic(mats *mseswMaterials, opts mseswOptions, rng *mseswRNG) {
	pivotY := 0.62
	frameHalfZ := 0.24
	legSpreadX := 0.28
	legR := 0.026

	// Grounded concrete footing collars and A-frame steel legs on both sides of the plank.
	for _, zSide := range []float64{-frameHalfZ, frameHalfZ} {
		mseswAddAFramePortal(mats, zSide, pivotY, legSpreadX, legR)
	}

	// Lower cross-ties joining front and back A-frames for lateral rigidity.
	for _, xSide := range []float64{-legSpreadX * 0.65, legSpreadX * 0.65} {
		mats.galvSteel.addCylinder(
			[3]float64{xSide, 0.22, -frameHalfZ},
			[3]float64{xSide, 0.22, frameHalfZ},
			0.018, 0.018, 12, true, true,
		)
	}

	// Central galvanized steel pivot axle shaft with washers and hex end nuts.
	axleHalfLen := frameHalfZ + 0.065
	mats.galvSteel.addCylinder(
		[3]float64{0, pivotY, -axleHalfLen},
		[3]float64{0, pivotY, axleHalfLen},
		0.020, 0.020, 16, true, true,
	)
	for _, zSide := range []float64{-1.0, 1.0} {
		// Bearing washer + hex nut.
		mats.galvSteel.addCylinder(
			[3]float64{0, pivotY, zSide * (frameHalfZ + 0.028)},
			[3]float64{0, pivotY, zSide * (frameHalfZ + 0.038)},
			0.034, 0.034, 16, true, true,
		)
		mats.galvSteel.addCylinder(
			[3]float64{0, pivotY, zSide * (frameHalfZ + 0.038)},
			[3]float64{0, pivotY, zSide * (frameHalfZ + 0.060)},
			0.028, 0.028, 6, true, true,
		)
	}

	// Buried half-tire shock bumpers grounded at y=0 under each end of the plank.
	treadPhase := rng.rangeFloat(0, 0.25)
	for _, xEnd := range []float64{-1.34, 1.34} {
		mseswAddBuriedHalfTire(mats.bumperTire, xEnd, 0, 0.16, 0.055, treadPhase)
	}

	// Pivoting plank assembly.
	beam := mseswNewMaterials()
	mseswAddClassicPlankAssembly(beam, pivotY, 0, 3.16, 0.24, 0.056)

	tiltRad := opts.Tilt * math.Pi / 180.0
	mats.appendRotatedZ(beam, 0, pivotY, tiltRad)
}

func mseswAddAFramePortal(mats *mseswMaterials, zPos, pivotY, legSpreadX, legR float64) {
	// Concrete ground footing pads.
	for _, xFoot := range []float64{-legSpreadX, legSpreadX} {
		mats.concrete.addCylinder(
			[3]float64{xFoot, 0.0, zPos},
			[3]float64{xFoot, 0.045, zPos},
			0.085, 0.072, 16, true, true,
		)
		// Steel base flange plate & anchor bolts.
		mats.galvSteel.addCylinder(
			[3]float64{xFoot, 0.045, zPos},
			[3]float64{xFoot, 0.058, zPos},
			0.058, 0.058, 12, true, true,
		)
		// Angled A-frame leg rising from footing to apex bearing block.
		mats.galvSteel.addCylinder(
			[3]float64{xFoot, 0.052, zPos},
			[3]float64{0, pivotY - 0.02, zPos},
			legR, legR, 14, true, true,
		)
	}

	// Mid-height horizontal brace on the A-frame.
	braceY := pivotY * 0.42
	braceHalfX := legSpreadX * (1.0 - (braceY-0.052)/(pivotY-0.072))
	mats.galvSteel.addCylinder(
		[3]float64{-braceHalfX, braceY, zPos},
		[3]float64{braceHalfX, braceY, zPos},
		legR*0.72, legR*0.72, 12, true, true,
	)

	// Apex gusset plate and cylindrical pillow-block bearing housing.
	mats.galvSteel.addBox(0, pivotY-0.045, zPos, 0.13, 0.06, 0.032)
	mats.galvSteel.addCylinder(
		[3]float64{0, pivotY, zPos - 0.026},
		[3]float64{0, pivotY, zPos + 0.026},
		0.044, 0.044, 18, true, true,
	)
}

func mseswAddClassicPlankAssembly(beam *mseswMaterials, pivotY, zCenter, plankLen, plankW, plankH float64) {
	plankCenterY := pivotY + 0.062

	// Main painted timber plank with beveled upper/lower trim rails.
	beam.plankPaint.addBox(0, plankCenterY, zCenter, plankLen-0.04, plankH, plankW)
	// Slightly narrower chamfered end blocks for crisp rounded-look plank ends.
	for _, sign := range []float64{-1.0, 1.0} {
		beam.plankPaint.addBox(sign*(plankLen*0.5-0.012), plankCenterY, zCenter, 0.024, plankH*0.86, plankW*0.92)
	}
	// Decorative side stripe molding along the plank edges.
	for _, zSide := range []float64{-1.0, 1.0} {
		beam.beamCoat.addBox(0, plankCenterY, zCenter+zSide*(plankW*0.5+0.004), plankLen*0.84, plankH*0.36, 0.008)
	}

	// Underside galvanized steel reinforcement spine & central axle saddle bracket.
	spineY := plankCenterY - plankH*0.5 - 0.012
	beam.galvSteel.addBox(0, spineY, zCenter, plankLen*0.52, 0.024, plankW*0.42)
	// Central saddle plates hugging the pivot axle.
	for _, zSide := range []float64{-plankW * 0.36, plankW * 0.36} {
		beam.galvSteel.addBox(0, pivotY+0.018, zCenter+zSide, 0.18, 0.095, 0.014)
	}
	// Pivot sleeve collar around the axle.
	beam.galvSteel.addCylinder(
		[3]float64{0, pivotY, zCenter - plankW*0.42},
		[3]float64{0, pivotY, zCenter + plankW*0.42},
		0.032, 0.032, 16, true, true,
	)
	// Saddle carriage bolts on top of plank.
	for _, bx := range []float64{-0.065, 0.065} {
		for _, bz := range []float64{-0.072, 0.072} {
			beam.galvSteel.addCylinder(
				[3]float64{bx, plankCenterY + plankH*0.5, zCenter + bz},
				[3]float64{bx, plankCenterY + plankH*0.5 + 0.012, zCenter + bz},
				0.010, 0.010, 8, true, true,
			)
		}
	}

	// Contoured seats, grab handles, and underside rubber impact pads at both ends.
	seatX := plankLen*0.5 - 0.28
	handleX := plankLen*0.5 - 0.64
	plankTopY := plankCenterY + plankH*0.5
	plankBotY := plankCenterY - plankH*0.5

	for _, sign := range []float64{-1.0, 1.0} {
		// Contoured molded plastic seat facing toward center.
		mseswAddContouredSeat(beam.moldedSeat, beam.galvSteel, sign*seatX, plankTopY, zCenter, -sign, 0.30, plankW+0.04)

		// Curved inverted-U galvanized steel grab handle with rubber grip sleeve.
		mseswAddInvertedUHandle(beam.galvSteel, beam.rubberGrip, sign*handleX, plankTopY, zCenter, 0.21, 0.17)

		// Underside rubber impact bumper pad.
		beam.rubberGrip.addBox(sign*(plankLen*0.5-0.16), plankBotY-0.018, zCenter, 0.16, 0.036, plankW*0.72)
	}
}

// --- Style 2: Modern Spring-Mounted Rocker Seesaw ---

func mseswBuildSpring(mats *mseswMaterials, opts mseswOptions, rng *mseswRNG) {
	pivotY := 0.56

	// Poured concrete ground pad & heavy bolted galvanized base plate.
	mats.concrete.addBox(0, 0.02, 0, 0.96, 0.04, 0.58)
	mats.galvSteel.addBox(0, 0.052, 0, 0.82, 0.024, 0.44)
	// Four corner anchor bolts.
	for _, bx := range []float64{-0.35, 0.35} {
		for _, bz := range []float64{-0.16, 0.16} {
			mats.galvSteel.addCylinder(
				[3]float64{bx, 0.064, bz},
				[3]float64{bx, 0.088, bz},
				0.014, 0.014, 6, true, true,
			)
		}
	}

	// Twin heavy-duty helical coil steel bounce springs flanking the center.
	springBaseY := 0.064
	springH := 0.41
	for _, sx := range []float64{-0.22, 0.22} {
		// Lower spring cup flange.
		mats.galvSteel.addCylinder(
			[3]float64{sx, springBaseY, 0},
			[3]float64{sx, springBaseY + 0.026, 0},
			0.095, 0.095, 18, true, true,
		)
		// Helical steel coil spring.
		mats.springSteel.addHelixCoil(sx, springBaseY+0.022, 0, 0.072, 0.016, springH, 5.0, 18, 10)
		// Upper spring cap seat.
		mats.galvSteel.addCylinder(
			[3]float64{sx, springBaseY + springH + 0.012, 0},
			[3]float64{sx, springBaseY + springH + 0.036, 0},
			0.092, 0.092, 18, true, true,
		)
	}

	// Central safety fulcrum stanchion with twin vertical pivot plates and axle bolt.
	mats.galvSteel.addCylinder(
		[3]float64{0, 0.064, 0},
		[3]float64{0, pivotY - 0.04, 0},
		0.042, 0.038, 16, true, true,
	)
	for _, zSide := range []float64{-0.072, 0.072} {
		mats.galvSteel.addBox(0, pivotY-0.01, zSide, 0.14, 0.13, 0.014)
	}
	mats.galvSteel.addCylinder(
		[3]float64{0, pivotY, -0.095},
		[3]float64{0, pivotY, 0.095},
		0.018, 0.018, 14, true, true,
	)

	// Ground rubber stopper posts under each beam end.
	_ = rng.nextFloat() // keep deterministic RNG stream active
	for _, xEnd := range []float64{-1.16, 1.16} {
		mats.concrete.addCylinder(
			[3]float64{xEnd, 0.0, 0},
			[3]float64{xEnd, 0.035, 0},
			0.11, 0.095, 16, true, true,
		)
		mats.galvSteel.addCylinder(
			[3]float64{xEnd, 0.035, 0},
			[3]float64{xEnd, 0.11, 0},
			0.052, 0.048, 14, true, true,
		)
		// Thick rubber dome stopper pad.
		mats.rubberGrip.addCylinder(
			[3]float64{xEnd, 0.11, 0},
			[3]float64{xEnd, 0.175, 0},
			0.072, 0.064, 16, true, true,
		)
		mats.rubberGrip.addCylinder(
			[3]float64{xEnd, 0.175, 0},
			[3]float64{xEnd, 0.195, 0},
			0.064, 0.036, 16, false, true,
		)
	}

	// Pivoting tubular steel rocker beam assembly.
	beam := mseswNewMaterials()
	beamY := pivotY + 0.045
	beamHalfLen := 1.32

	// Primary powder-coated tubular steel beam with rounded end caps.
	beam.beamCoat.addCylinder(
		[3]float64{-beamHalfLen, beamY, 0},
		[3]float64{beamHalfLen, beamY, 0},
		0.048, 0.048, 20, true, true,
	)
	for _, sign := range []float64{-1.0, 1.0} {
		beam.rubberGrip.addCylinder(
			[3]float64{sign * beamHalfLen, beamY, 0},
			[3]float64{sign * (beamHalfLen + 0.028), beamY, 0},
			0.050, 0.042, 18, true, true,
		)
	}

	// Twin lower tubular stabilizer rails flanking the central cradle.
	for _, zSide := range []float64{-0.085, 0.085} {
		beam.beamCoat.addCylinder(
			[3]float64{-beamHalfLen * 0.72, beamY - 0.052, zSide},
			[3]float64{beamHalfLen * 0.72, beamY - 0.052, zSide},
			0.018, 0.018, 12, true, true,
		)
		// Welded vertical struts joining stabilizer rail to main tube.
		for _, sx := range []float64{-0.75, 0.0, 0.75} {
			beam.galvSteel.addCylinder(
				[3]float64{sx, beamY - 0.052, zSide},
				[3]float64{sx, beamY, 0},
				0.014, 0.014, 10, true, true,
			)
		}
	}

	// Central welded spring-cradle plate underneath the main beam.
	beam.galvSteel.addBox(0, beamY-0.065, 0, 0.64, 0.022, 0.21)

	// Contoured molded seats, pedestal brackets, and dual-loop handles at both ends.
	for _, sign := range []float64{-1.0, 1.0} {
		seatX := sign * 1.10
		// Steel seat pedestal rising from tube.
		beam.galvSteel.addBox(seatX, beamY+0.055, 0, 0.16, 0.055, 0.14)
		mseswAddContouredSeat(beam.moldedSeat, beam.galvSteel, seatX, beamY+0.082, 0, -sign, 0.31, 0.29)

		// Dual-loop powder-coated steel grab handle with rubber grip sleeves.
		handleX := sign * 0.74
		mseswAddSpringLoopHandle(beam.beamCoat, beam.rubberGrip, beam.galvSteel, handleX, beamY+0.042, 0)

		// Footrest pegs protruding from the lower beam.
		footX := sign * 0.86
		beam.galvSteel.addCylinder(
			[3]float64{footX, beamY - 0.035, -0.17},
			[3]float64{footX, beamY - 0.035, 0.17},
			0.015, 0.015, 12, true, true,
		)
		for _, zSide := range []float64{-1.0, 1.0} {
			beam.rubberGrip.addCylinder(
				[3]float64{footX, beamY - 0.035, zSide * 0.08},
				[3]float64{footX, beamY - 0.035, zSide * 0.175},
				0.020, 0.020, 12, true, true,
			)
		}

		// Rubber impact block under each seat end.
		beam.rubberGrip.addBox(sign*1.16, beamY-0.062, 0, 0.12, 0.032, 0.12)
	}

	tiltRad := opts.Tilt * math.Pi / 180.0
	mats.appendRotatedZ(beam, 0, pivotY, tiltRad)
}

// --- Style 3: 4-Seat Quad Double-Beam Park Seesaw ---

func mseswBuildQuad(mats *mseswMaterials, opts mseswOptions, rng *mseswRNG) {
	pivotY := 0.64
	beamOffsetZ := 0.34
	outerFrameZ := 0.64
	legSpreadX := 0.30
	legR := 0.028

	// Twin outer A-frame portals plus a shared center A-frame stanchion.
	for _, zPos := range []float64{-outerFrameZ, 0.0, outerFrameZ} {
		mseswAddAFramePortal(mats, zPos, pivotY, legSpreadX, legR)
	}

	// Continuous lower longitudinal tie-bars connecting all three A-frames.
	for _, xSide := range []float64{-legSpreadX * 0.64, legSpreadX * 0.64} {
		mats.galvSteel.addCylinder(
			[3]float64{xSide, 0.23, -outerFrameZ},
			[3]float64{xSide, 0.23, outerFrameZ},
			0.020, 0.020, 12, true, true,
		)
	}

	// Continuous heavy steel axle bar spanning both beams.
	axleHalfLen := outerFrameZ + 0.068
	mats.galvSteel.addCylinder(
		[3]float64{0, pivotY, -axleHalfLen},
		[3]float64{0, pivotY, axleHalfLen},
		0.022, 0.022, 16, true, true,
	)
	for _, zSide := range []float64{-1.0, 1.0} {
		mats.galvSteel.addCylinder(
			[3]float64{0, pivotY, zSide * (outerFrameZ + 0.030)},
			[3]float64{0, pivotY, zSide * (outerFrameZ + 0.042)},
			0.036, 0.036, 16, true, true,
		)
		mats.galvSteel.addCylinder(
			[3]float64{0, pivotY, zSide * (outerFrameZ + 0.042)},
			[3]float64{0, pivotY, zSide * (outerFrameZ + 0.064)},
			0.030, 0.030, 6, true, true,
		)
	}

	// Four buried half-tire rubber shock bumpers under all 4 seat ends.
	treadPhase := rng.rangeFloat(0, 0.25)
	for _, zBeam := range []float64{-beamOffsetZ, beamOffsetZ} {
		for _, xEnd := range []float64{-1.34, 1.34} {
			mseswAddBuriedHalfTire(mats.bumperTire, xEnd, zBeam, 0.155, 0.052, treadPhase)
		}
	}

	// Two independent seesaw beams at opposing tilt angles (+tilt and -tilt).
	tiltRad := opts.Tilt * math.Pi / 180.0

	beamA := mseswNewMaterials()
	mseswAddClassicPlankAssembly(beamA, pivotY, -beamOffsetZ, 3.16, 0.23, 0.054)
	mats.appendRotatedZ(beamA, 0, pivotY, tiltRad)

	beamB := mseswNewMaterials()
	mseswAddClassicPlankAssembly(beamB, pivotY, beamOffsetZ, 3.16, 0.23, 0.054)
	mats.appendRotatedZ(beamB, 0, pivotY, -tiltRad)
}

// --- Shared Playground Component Builders ---

func mseswAddContouredSeat(seatSub, steelSub *mseswSubmesh, cx, baseY, cz, facingSign, seatLen, seatW float64) {
	// Base flat seat pan slightly contoured with raised rear backrest lip and side bolsters.
	panH := 0.026
	seatSub.addBox(cx, baseY+panH*0.5, cz, seatLen*0.86, panH, seatW*0.92)

	// Rounded front lip dipping gently downward.
	frontX := cx + facingSign*(seatLen*0.43)
	seatSub.addCylinder(
		[3]float64{frontX, baseY + panH*0.5, cz - seatW*0.44},
		[3]float64{frontX, baseY + panH*0.5, cz + seatW*0.44},
		panH*0.55, panH*0.55, 10, true, true,
	)

	// Raised curved rear backrest lip so riders don't slide off.
	backX := cx - facingSign*(seatLen*0.42)
	u := [3]float64{facingSign * 0.34, 0.94, 0}
	v := [3]float64{-facingSign * 0.94, 0.34, 0}
	w := [3]float64{0, 0, 1}
	seatSub.addOrientedBox([3]float64{backX, baseY + 0.068, cz}, u, v, w, 0.115, 0.028, seatW*0.92)
	// Top rounded bead on backrest lip.
	seatSub.addCylinder(
		[3]float64{backX - facingSign*0.022, baseY + 0.122, cz - seatW*0.45},
		[3]float64{backX - facingSign*0.022, baseY + 0.122, cz + seatW*0.45},
		0.015, 0.015, 10, true, true,
	)

	// Low side bolsters for ergonomic molded look.
	for _, zSide := range []float64{-1.0, 1.0} {
		seatSub.addBox(cx-facingSign*0.03, baseY+panH+0.014, cz+zSide*(seatW*0.42), seatLen*0.66, 0.028, 0.028)
	}

	// Two recessed mounting bolt heads.
	for _, bz := range []float64{-seatW * 0.22, seatW * 0.22} {
		steelSub.addCylinder(
			[3]float64{cx, baseY + panH, cz + bz},
			[3]float64{cx, baseY + panH + 0.006, cz + bz},
			0.009, 0.009, 8, true, true,
		)
	}
}

func mseswAddInvertedUHandle(steelSub, gripSub *mseswSubmesh, cx, baseY, cz, height, width float64) {
	halfW := width * 0.5
	tubeR := 0.014
	bendR := 0.038
	straightH := height - bendR

	// Bolted base mounting plate.
	steelSub.addBox(cx, baseY+0.007, cz, 0.064, 0.014, width+0.06)
	for _, bz := range []float64{-halfW - 0.018, halfW + 0.018} {
		steelSub.addCylinder(
			[3]float64{cx, baseY + 0.014, cz + bz},
			[3]float64{cx, baseY + 0.022, cz + bz},
			0.007, 0.007, 6, true, true,
		)
	}

	// Vertical riser posts.
	for _, zSide := range []float64{-1.0, 1.0} {
		zLeg := cz + zSide*halfW
		steelSub.addCylinder(
			[3]float64{cx, baseY + 0.012, zLeg},
			[3]float64{cx, baseY + straightH, zLeg},
			tubeR, tubeR, 12, true, true,
		)
	}

	// Curved corner elbows (quarter torus arcs in the Y-Z plane).
	innerHalfW := halfW - bendR
	if innerHalfW < 0.01 {
		innerHalfW = 0.01
	}
	// Left elbow (z = cz - innerHalfW, center at y = baseY + straightH).
	steelSub.addTorusArc(
		[3]float64{cx, baseY + straightH, cz - innerHalfW},
		[3]float64{1, 0, 0},
		[3]float64{0, 0, -1},
		bendR, tubeR, 0, math.Pi*0.5, 8, 10, false,
	)
	// Right elbow (z = cz + innerHalfW).
	steelSub.addTorusArc(
		[3]float64{cx, baseY + straightH, cz + innerHalfW},
		[3]float64{-1, 0, 0},
		[3]float64{0, 0, 1},
		bendR, tubeR, 0, math.Pi*0.5, 8, 10, false,
	)

	// Top horizontal crossbar & ribbed black rubber grip sleeve.
	topY := baseY + height
	steelSub.addCylinder(
		[3]float64{cx, topY, cz - innerHalfW},
		[3]float64{cx, topY, cz + innerHalfW},
		tubeR, tubeR, 12, true, true,
	)
	gripHalfW := innerHalfW * 0.92
	gripSub.addCylinder(
		[3]float64{cx, topY, cz - gripHalfW},
		[3]float64{cx, topY, cz + gripHalfW},
		tubeR+0.0055, tubeR+0.0055, 14, true, true,
	)
	// Subtle grip collar flanges at ends of rubber sleeve.
	for _, zSide := range []float64{-1.0, 1.0} {
		gripSub.addCylinder(
			[3]float64{cx, topY, cz + zSide*(gripHalfW-0.012)},
			[3]float64{cx, topY, cz + zSide*(gripHalfW+0.004)},
			tubeR+0.009, tubeR+0.009, 14, true, true,
		)
	}
}

func mseswAddSpringLoopHandle(coatSub, gripSub, steelSub *mseswSubmesh, cx, baseY, cz float64) {
	// Mounting clamp collar around beam top.
	steelSub.addBox(cx, baseY+0.012, cz, 0.08, 0.024, 0.09)
	// Central stem rising to twin side grip loops.
	coatSub.addCylinder(
		[3]float64{cx, baseY + 0.02, cz},
		[3]float64{cx, baseY + 0.21, cz},
		0.018, 0.016, 12, true, true,
	)
	// T-bar cross handle with side return loops.
	topY := baseY + 0.205
	coatSub.addCylinder(
		[3]float64{cx, topY, cz - 0.15},
		[3]float64{cx, topY, cz + 0.15},
		0.014, 0.014, 12, true, true,
	)
	for _, zSide := range []float64{-1.0, 1.0} {
		// Rubber grip sleeves on left and right sides of the T-bar.
		gripSub.addCylinder(
			[3]float64{cx, topY, cz + zSide*0.032},
			[3]float64{cx, topY, cz + zSide*0.145},
			0.020, 0.020, 14, true, true,
		)
		// Curved protective side loop returning to lower stem.
		coatSub.addTorusArc(
			[3]float64{cx, baseY + 0.145, cz + zSide*0.09},
			[3]float64{zSide, 0, 0},
			[3]float64{0, 1, 0},
			0.06, 0.011, 0, math.Pi, 10, 8, true,
		)
	}
}

func mseswAddBuriedHalfTire(sub *mseswSubmesh, cx, cz, majorR, minorR, treadPhase float64) {
	// Half-torus arching upward from y = 0 in the X-Y plane (tire axis along Z).
	// Center sits slightly below y = 0 so the arch emerges solidly out of the ground.
	centerY := 0.0
	sub.addTorusArc(
		[3]float64{cx, centerY, cz},
		[3]float64{0, 0, 1},
		[3]float64{1, 0, 0},
		majorR, minorR, 0, math.Pi, 18, 12, true,
	)
	// Circumferential tread blocks along the exposed upper arc.
	outerR := majorR + minorR - 0.004
	treadCount := 9
	for i := 0; i < treadCount; i++ {
		t := (float64(i) + 0.5 + treadPhase*0.25) / float64(treadCount)
		ang := 0.14*math.Pi + t*0.72*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx := cx + outerR*ca
		ty := centerY + outerR*sa
		// Oriented tangent/radial frame for each tread lug.
		u := [3]float64{-sa, ca, 0} // tangent
		v := [3]float64{ca, sa, 0}  // outward radial
		w := [3]float64{0, 0, 1}    // width along Z
		sub.addOrientedBox([3]float64{tx, ty, cz}, u, v, w, 0.028, 0.014, minorR*1.55)
	}
}

// --- Low-level procedural mesh builder ---

type mseswSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mseswSubmesh) addVertex(p, n [3]float64, uv [2]float64) uint32 {
	nl := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if nl > 1e-12 {
		n[0] /= nl
		n[1] /= nl
		n[2] /= nl
	} else {
		n = [3]float64{0, 1, 0}
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mseswSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mseswSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mseswSubmesh) appendSubmesh(other *mseswSubmesh) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func (s *mseswSubmesh) rotateZAround(pivotX, pivotY, angleRad float64) {
	c := math.Cos(angleRad)
	sn := math.Sin(angleRad)
	for i := range s.positions {
		dx := float64(s.positions[i].X) - pivotX
		dy := float64(s.positions[i].Y) - pivotY
		s.positions[i].X = float32(pivotX + dx*c - dy*sn)
		s.positions[i].Y = float32(pivotY + dx*sn + dy*c)

		nx := float64(s.normals[i].X)
		ny := float64(s.normals[i].Y)
		s.normals[i].X = float32(nx*c - ny*sn)
		s.normals[i].Y = float32(nx*sn + ny*c)
	}
}

func (s *mseswSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		nx := float64(s.normals[i].X) * invX
		ny := float64(s.normals[i].Y) * invY
		nz := float64(s.normals[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-12 {
			s.normals[i].X = float32(nx / nl)
			s.normals[i].Y = float32(ny / nl)
			s.normals[i].Z = float32(nz / nl)
		}
	}
}

func (s *mseswSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

func (s *mseswSubmesh) addOrientedBox(center, u, v, w [3]float64, su, sv, sw float64) {
	u = mseswNormalize(u)
	v = mseswNormalize(v)
	w = mseswNormalize(w)
	// Ensure right-handed basis so outward normals match CCW winding.
	if mseswDot(mseswCross(u, v), w) < 0 {
		w = [3]float64{-w[0], -w[1], -w[2]}
	}

	hu, hv, hw := su*0.5, sv*0.5, sw*0.5
	pt := func(du, dv, dw float64) [3]float64 {
		return [3]float64{
			center[0] + u[0]*du + v[0]*dv + w[0]*dw,
			center[1] + u[1]*du + v[1]*dv + w[1]*dw,
			center[2] + u[2]*du + v[2]*dv + w[2]*dw,
		}
	}
	face := func(p0, p1, p2, p3, n [3]float64, uw, vh float64) {
		v0 := s.addVertex(p0, n, [2]float64{0, 0})
		v1 := s.addVertex(p1, n, [2]float64{uw, 0})
		v2 := s.addVertex(p2, n, [2]float64{uw, vh})
		v3 := s.addVertex(p3, n, [2]float64{0, vh})
		s.addQuad(v0, v1, v2, v3)
	}

	negU := [3]float64{-u[0], -u[1], -u[2]}
	negV := [3]float64{-v[0], -v[1], -v[2]}
	negW := [3]float64{-w[0], -w[1], -w[2]}

	// +W face
	face(pt(-hu, -hv, hw), pt(hu, -hv, hw), pt(hu, hv, hw), pt(-hu, hv, hw), w, su, sv)
	// -W face
	face(pt(hu, -hv, -hw), pt(-hu, -hv, -hw), pt(-hu, hv, -hw), pt(hu, hv, -hw), negW, su, sv)
	// +U face
	face(pt(hu, -hv, hw), pt(hu, -hv, -hw), pt(hu, hv, -hw), pt(hu, hv, hw), u, sw, sv)
	// -U face
	face(pt(-hu, -hv, -hw), pt(-hu, -hv, hw), pt(-hu, hv, hw), pt(-hu, hv, -hw), negU, sw, sv)
	// +V face
	face(pt(-hu, hv, hw), pt(hu, hv, hw), pt(hu, hv, -hw), pt(-hu, hv, -hw), v, su, sw)
	// -V face
	face(pt(-hu, -hv, -hw), pt(hu, -hv, -hw), pt(hu, -hv, hw), pt(-hu, -hv, hw), negV, su, sw)
}

func (s *mseswSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := mseswLen(axis)
	if length < 1e-8 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(mseswDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mseswNormalize(mseswCross(ref, dir))
	v := mseswCross(dir, u)

	slope := (r0 - r1) / length

	// Side wall.
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := [3]float64{
			u[0]*ca + v[0]*sa,
			u[1]*ca + v[1]*sa,
			u[2]*ca + v[2]*sa,
		}
		n := mseswNormalize([3]float64{
			radDir[0] + dir[0]*slope,
			radDir[1] + dir[1]*slope,
			radDir[2] + dir[2]*slope,
		})
		q0 := [3]float64{p0[0] + radDir[0]*r0, p0[1] + radDir[1]*r0, p0[2] + radDir[2]*r0}
		q1 := [3]float64{p1[0] + radDir[0]*r1, p1[1] + radDir[1]*r1, p1[2] + radDir[2]*r1}
		ring0[i] = s.addVertex(q0, n, [2]float64{t, 0})
		ring1[i] = s.addVertex(q1, n, [2]float64{t, length})
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	// Bottom cap (normal = -dir).
	if cap0 && r0 > 1e-6 {
		negDir := [3]float64{-dir[0], -dir[1], -dir[2]}
		centerIdx := s.addVertex(p0, negDir, [2]float64{0.5, 0.5})
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := [3]float64{
				p0[0] + (u[0]*ca+v[0]*sa)*r0,
				p0[1] + (u[1]*ca+v[1]*sa)*r0,
				p0[2] + (u[2]*ca+v[2]*sa)*r0,
			}
			capVerts[i] = s.addVertex(q, negDir, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(centerIdx, capVerts[next], capVerts[i])
		}
	}

	// Top cap (normal = +dir).
	if cap1 && r1 > 1e-6 {
		centerIdx := s.addVertex(p1, dir, [2]float64{0.5, 0.5})
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := [3]float64{
				p1[0] + (u[0]*ca+v[0]*sa)*r1,
				p1[1] + (u[1]*ca+v[1]*sa)*r1,
				p1[2] + (u[2]*ca+v[2]*sa)*r1,
			}
			capVerts[i] = s.addVertex(q, dir, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(centerIdx, capVerts[i], capVerts[next])
		}
	}
}

func (s *mseswSubmesh) addTorusArc(center, axis, refDir [3]float64, majorR, minorR, startAngle, endAngle float64, majorSegs, minorSegs int, caps bool) {
	if majorSegs < 2 {
		majorSegs = 2
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mseswNormalize(axis)
	// Orthogonalize refDir against ax.
	d := mseswDot(refDir, ax)
	u := mseswNormalize([3]float64{refDir[0] - ax[0]*d, refDir[1] - ax[1]*d, refDir[2] - ax[2]*d})
	v := mseswCross(ax, u)

	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := startAngle + tu*(endAngle-startAngle)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		ringCenter := [3]float64{
			center[0] + rad[0]*majorR,
			center[1] + rad[1]*majorR,
			center[2] + rad[2]*majorR,
		}
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := [3]float64{
				rad[0]*cp + ax[0]*sp,
				rad[1]*cp + ax[1]*sp,
				rad[2]*cp + ax[2]*sp,
			}
			p := [3]float64{
				ringCenter[0] + n[0]*minorR,
				ringCenter[1] + n[1]*minorR,
				ringCenter[2] + n[2]*minorR,
			}
			ring[j] = s.addVertex(p, n, [2]float64{tu, tv})
		}
		rings[i] = ring
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}

	if caps {
		// Start cap at startAngle.
		mseswAddTorusCap(s, center, ax, u, v, majorR, minorR, startAngle, minorSegs, true)
		// End cap at endAngle.
		mseswAddTorusCap(s, center, ax, u, v, majorR, minorR, endAngle, minorSegs, false)
	}
}

func mseswAddTorusCap(s *mseswSubmesh, center, ax, u, v [3]float64, majorR, minorR, theta float64, minorSegs int, isStart bool) {
	ct, st := math.Cos(theta), math.Sin(theta)
	rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
	tan := [3]float64{-u[0]*st + v[0]*ct, -u[1]*st + v[1]*ct, -u[2]*st + v[2]*ct}
	n := tan
	if isStart {
		n = [3]float64{-tan[0], -tan[1], -tan[2]}
	}
	ringCenter := [3]float64{
		center[0] + rad[0]*majorR,
		center[1] + rad[1]*majorR,
		center[2] + rad[2]*majorR,
	}
	cIdx := s.addVertex(ringCenter, n, [2]float64{0.5, 0.5})
	verts := make([]uint32, minorSegs)
	for j := 0; j < minorSegs; j++ {
		phi := float64(j) * 2.0 * math.Pi / float64(minorSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		p := [3]float64{
			ringCenter[0] + (rad[0]*cp+ax[0]*sp)*minorR,
			ringCenter[1] + (rad[1]*cp+ax[1]*sp)*minorR,
			ringCenter[2] + (rad[2]*cp+ax[2]*sp)*minorR,
		}
		verts[j] = s.addVertex(p, n, [2]float64{0.5 + 0.5*cp, 0.5 + 0.5*sp})
	}
	for j := 0; j < minorSegs; j++ {
		next := (j + 1) % minorSegs
		if isStart {
			s.addTri(cIdx, verts[j], verts[next])
		} else {
			s.addTri(cIdx, verts[next], verts[j])
		}
	}
}

func (s *mseswSubmesh) addHelixCoil(cx, baseY, cz, coilR, wireR, height, turns float64, segsPerTurn, tubeSegs int) {
	totalSteps := int(math.Round(turns * float64(segsPerTurn)))
	if totalSteps < 8 {
		totalSteps = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}

	rings := make([][]uint32, totalSteps+1)
	totalAngle := turns * 2.0 * math.Pi
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := t * totalAngle
		ca, sa := math.Cos(ang), math.Sin(ang)
		pCenter := [3]float64{
			cx + coilR*ca,
			baseY + t*height,
			cz + coilR*sa,
		}
		tan := mseswNormalize([3]float64{
			-coilR * sa * totalAngle,
			height,
			coilR * ca * totalAngle,
		})
		// Radial outward normal from helix axis, orthogonalized against tangent.
		rad := [3]float64{ca, 0, sa}
		proj := mseswDot(rad, tan)
		nrm := mseswNormalize([3]float64{rad[0] - tan[0]*proj, rad[1] - tan[1]*proj, rad[2] - tan[2]*proj})
		bin := mseswCross(tan, nrm)

		ring := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			tv := float64(j) / float64(tubeSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := [3]float64{
				nrm[0]*cp + bin[0]*sp,
				nrm[1]*cp + bin[1]*sp,
				nrm[2]*cp + bin[2]*sp,
			}
			p := [3]float64{
				pCenter[0] + n[0]*wireR,
				pCenter[1] + n[1]*wireR,
				pCenter[2] + n[2]*wireR,
			}
			ring[j] = s.addVertex(p, n, [2]float64{t * turns, tv})
		}
		rings[i] = ring
	}

	for i := 0; i < totalSteps; i++ {
		for j := 0; j < tubeSegs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

// --- Math, bounds & deterministic PRNG helpers ---

type mseswRNG struct {
	state uint64
}

func mseswNewRNG(seed int64) *mseswRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mseswRNG{state: s}
}

func (r *mseswRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mseswRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mseswRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.nextFloat()*(hi-lo)
}

func mseswDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mseswCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mseswLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mseswNormalize(a [3]float64) [3]float64 {
	l := mseswLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mseswComputeBounds(subs []*mseswSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, p := range sub.positions {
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
	return bMin, bMax
}

func mseswRound4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mseswCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mseswRound4(v[0]), mseswRound4(v[1]), mseswRound4(v[2])}
}
