package meshbo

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
	mblrmDefaultStyle  = "horizontal"
	mblrmDefaultLit    = true
	mblrmDefaultValves = 3
	mblrmDefaultSeed   = int64(1)

	mblrmMinValves = 0
	mblrmMaxValves = 8
)

// mblrmCommand builds the horizontal, vertical and steampunk-engine styles of kiln gen mesh boiler, the models kiln gen mesh boilermachine made before it was merged into boiler.
var mblrmCommand = &clikit.Command{
	Name:   "meshboiler",
	Define: mblrmDefine,
}

type mblrmOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	lit    bool
	valves int
	seed   int64
}

type mblrmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Valves    int        `json:"valves"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblrmResult struct {
	clikit.Result
	mblrmReport
}

func mblrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		valves  int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblrmDefaultStyle, "boiler `style`: horizontal, vertical, or steampunk")
	fs.Float64Var(&width, "width", 0, "target overall width in `meters` (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall depth in `meters` (0 = style default)")
	fs.Float64Var(&height, "height", 0, "target overall height in `meters` (0 = style default)")
	fs.BoolVar(&lit, "lit", mblrmDefaultLit, "enable glowing firebox coal grate and backlit pressure gauges")
	fs.IntVar(&valves, "valves", mblrmDefaultValves, "number of handwheel valve assemblies (0..8)")
	fs.Int64Var(&seed, "seed", mblrmDefaultSeed, "deterministic PRNG `seed` for coal bed, gauge needles, and valve angles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boiler takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boiler needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "horizontal", "vertical", "steampunk":
		default:
			return clikit.Usagef("-style must be horizontal, vertical, or steampunk, got %q", style)
		}

		if !mblrmIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mblrmIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mblrmIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if valves < mblrmMinValves || valves > mblrmMaxValves {
			return clikit.Usagef("-valves must be in [%d, %d], got %d", mblrmMinValves, mblrmMaxValves, valves)
		}

		opts := mblrmOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			lit:    lit,
			valves: valves,
			seed:   seed,
		}

		rep, err := mblrmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblrmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboiler"},
			mblrmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, valves=%d, lit=%t, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Valves, rep.Lit, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mblrmParts struct {
	iron     *mblrmSubmesh
	copper   *mblrmSubmesh
	brass    *mblrmSubmesh
	valveRed *mblrmSubmesh
	brick    *mblrmSubmesh
	coal     *mblrmSubmesh
	gauge    *mblrmSubmesh
	flue     *mblrmSubmesh
}

func mblrmBuild(opts mblrmOptions) (*scenemodel.Built, mblrmReport, error) {
	switch opts.style {
	case "horizontal", "vertical", "steampunk":
	default:
		return nil, mblrmReport{}, fmt.Errorf("gen mesh boiler: unsupported style %q", opts.style)
	}

	rng := mblrmNewRNG(opts.seed)
	mp := &mblrmParts{
		iron:     &mblrmSubmesh{},
		copper:   &mblrmSubmesh{},
		brass:    &mblrmSubmesh{},
		valveRed: &mblrmSubmesh{},
		brick:    &mblrmSubmesh{},
		coal:     &mblrmSubmesh{},
		gauge:    &mblrmSubmesh{},
		flue:     &mblrmSubmesh{},
	}

	switch opts.style {
	case "horizontal":
		mblrmBuildHorizontal(mp, opts, rng)
	case "vertical":
		mblrmBuildVertical(mp, opts, rng)
	case "steampunk":
		mblrmBuildSteampunk(mp, opts, rng)
	}

	allSubmeshes := []*mblrmSubmesh{
		mp.iron, mp.copper, mp.brass, mp.valveRed,
		mp.brick, mp.coal, mp.gauge, mp.flue,
	}

	// Ground strictly at Y = 0 and compute natural extents.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range allSubmeshes {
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
	}

	if !math.IsInf(bMin[1], 1) {
		natW := math.Max(1e-6, bMax[0]-bMin[0])
		natH := math.Max(1e-6, bMax[1]-bMin[1])
		natD := math.Max(1e-6, bMax[2]-bMin[2])
		cx := (bMin[0] + bMax[0]) * 0.5
		cz := (bMin[2] + bMax[2]) * 0.5

		sx, sy, sz := 1.0, 1.0, 1.0
		if opts.width > 0 {
			sx = opts.width / natW
		}
		if opts.height > 0 {
			sy = opts.height / natH
		}
		if opts.depth > 0 {
			sz = opts.depth / natD
		}

		nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				p := sm.positions[i]
				sm.positions[i] = math3d.Vec3{
					X: float32((float64(p.X) - cx) * sx),
					Y: float32((float64(p.Y) - bMin[1]) * sy),
					Z: float32((float64(p.Z) - cz) * sz),
				}
				if nonUniform {
					n := sm.normals[i]
					nx, ny, nz := mblrmNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
					sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
				}
			}
		}
	}

	// Configure PBR materials.
	ironMat := scenemodel.Material{
		Name:      "boiler_iron",
		BaseColor: mblrmVec4(mblrmHexLinear(0x30, 0x34, 0x39), 1.0),
		Roughness: 0.48,
		Metallic:  0.84,
	}
	copperMat := scenemodel.Material{
		Name:      "boiler_copper",
		BaseColor: mblrmVec4(mblrmHexLinear(0xc4, 0x6a, 0x3b), 1.0),
		Roughness: 0.25,
		Metallic:  0.92,
	}
	brassMat := scenemodel.Material{
		Name:      "boiler_brass",
		BaseColor: mblrmVec4(mblrmHexLinear(0xd4, 0xa7, 0x42), 1.0),
		Roughness: 0.22,
		Metallic:  0.90,
	}
	valveRedMat := scenemodel.Material{
		Name:               "boiler_valve_red",
		BaseColor:          mblrmVec4(mblrmHexLinear(0xb8, 0x22, 0x1e), 1.0),
		Roughness:          0.34,
		Metallic:           0.18,
		Clearcoat:          0.42,
		ClearcoatRoughness: 0.14,
	}
	brickMat := scenemodel.Material{
		Name:      "boiler_brick",
		BaseColor: mblrmVec4(mblrmHexLinear(0x7c, 0x36, 0x26), 1.0),
		Roughness: 0.88,
		Metallic:  0.0,
	}

	coalBase := mblrmHexLinear(0x1f, 0x18, 0x15)
	coalEmissive := math3d.Vec3{}
	coalRough := float32(0.86)
	if opts.lit {
		coalBase = mblrmHexLinear(0xff, 0x5c, 0x14)
		coalEmissive = math3d.Vec3{X: 3.4, Y: 0.85, Z: 0.12}
		coalRough = 0.55
	}
	coalMat := scenemodel.Material{
		Name:      "boiler_coal",
		BaseColor: mblrmVec4(coalBase, 1.0),
		Roughness: coalRough,
		Metallic:  0.0,
		Emissive:  coalEmissive,
	}

	gaugeBase := mblrmHexLinear(0xe8, 0xe0, 0xc8)
	gaugeEmissive := math3d.Vec3{}
	gaugeRough := float32(0.28)
	if opts.lit {
		gaugeBase = mblrmHexLinear(0xff, 0xf2, 0xcc)
		gaugeEmissive = math3d.Vec3{X: 1.45, Y: 1.15, Z: 0.65}
		gaugeRough = 0.16
	}
	gaugeMat := scenemodel.Material{
		Name:               "boiler_gauge",
		BaseColor:          mblrmVec4(gaugeBase, 1.0),
		Roughness:          gaugeRough,
		Metallic:           0.0,
		Clearcoat:          0.65,
		ClearcoatRoughness: 0.08,
		Emissive:           gaugeEmissive,
	}

	flueMat := scenemodel.Material{
		Name:      "boiler_flue",
		BaseColor: mblrmVec4(mblrmHexLinear(0x1b, 0x1c, 0x1f), 1.0),
		Roughness: 0.78,
		Metallic:  0.46,
	}

	entries := []struct {
		sm  *mblrmSubmesh
		mat scenemodel.Material
	}{
		{mp.iron, ironMat},
		{mp.copper, copperMat},
		{mp.brass, brassMat},
		{mp.valveRed, valveRedMat},
		{mp.brick, brickMat},
		{mp.coal, coalMat},
		{mp.gauge, gaugeMat},
		{mp.flue, flueMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	nodeName := "boilermachine_" + opts.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mblrmReport{}, fmt.Errorf("gen mesh boiler: build scene graph: %w", err)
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
	fMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	fMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < fMin[0] {
				fMin[0] = x
			}
			if y < fMin[1] {
				fMin[1] = y
			}
			if z < fMin[2] {
				fMin[2] = z
			}
			if x > fMax[0] {
				fMax[0] = x
			}
			if y > fMax[1] {
				fMax[1] = y
			}
			if z > fMax[2] {
				fMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		fMin = [3]float64{}
		fMax = [3]float64{}
	}

	cMin := mblrmCleanVec3(fMin)
	cMax := mblrmCleanVec3(fMax)
	rep := mblrmReport{
		Style:     opts.style,
		Width:     cMax[0] - cMin[0],
		Depth:     cMax[2] - cMin[2],
		Height:    cMax[1] - cMin[1],
		Lit:       opts.lit,
		Valves:    opts.valves,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cMin,
		BoundsMax: cMax,
	}
	return built, rep, nil
}

func mblrmWriteGLB(outPath string, opts mblrmOptions) (mblrmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblrmReport{}, errors.New("gen mesh boiler: output path is required")
	}

	built, rep, err := mblrmBuild(opts)
	if err != nil {
		return mblrmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblrmReport{}, fmt.Errorf("gen mesh boiler: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblrmReport{}, fmt.Errorf("gen mesh boiler: create parent dir: %w", err)
	}
	if err := mblrmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblrmReport{}, fmt.Errorf("gen mesh boiler: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Horizontal Locomotive / Factory Riveted Fire-Tube Boiler
// -----------------------------------------------------------------------------

func mblrmBuildHorizontal(mp *mblrmParts, opts mblrmOptions, rng *mblrmRNG) {
	const (
		drumLen = 2.10
		drumR   = 0.52
		drumCY  = 1.12
	)

	// Stepped brick masonry furnace cradle resting at y = 0.
	mblrmAddBox(mp.brick, 0, 0.08, 0, 2.30, 0.16, 1.24)
	mblrmAddBox(mp.brick, -0.42, 0.42, 0, 1.30, 0.52, 1.06) // firebox masonry chamber
	mblrmAddBox(mp.brick, 0.66, 0.42, 0, 0.44, 0.52, 1.02)  // front cradle pier
	// Decorative brick cornice bands.
	mblrmAddBox(mp.brick, -0.42, 0.69, 0, 1.36, 0.06, 1.12)
	mblrmAddBox(mp.brick, 0.66, 0.69, 0, 0.50, 0.06, 1.08)

	// Cast-iron curved saddle brackets cradling the horizontal barrel.
	for _, sx := range []float64{-0.72, -0.12, 0.66} {
		mblrmAddBox(mp.iron, sx, 0.74, 0, 0.18, 0.06, 1.04)
		mblrmAddBox(mp.iron, sx, 0.86, -0.44, 0.16, 0.24, 0.12)
		mblrmAddBox(mp.iron, sx, 0.86, 0.44, 0.16, 0.24, 0.12)
		mblrmAddCylinderBetween(mp.brass, sx, 0.72, -0.48, sx, 0.80, -0.48, 0.022, 0.022, 8)
		mblrmAddCylinderBetween(mp.brass, sx, 0.72, 0.48, sx, 0.80, 0.48, 0.022, 0.022, 8)
	}

	// Main horizontal riveted cast-iron pressure drum along X.
	halfLen := drumLen * 0.5
	mblrmAddCylinderBetween(mp.iron, -halfLen, drumCY, 0, halfLen, drumCY, 0, drumR, drumR, 28)
	// Rear dished firebox head (-X) and front smokebox rim (+X).
	mblrmAddSphere(mp.iron, -halfLen, drumCY, 0, 0.22, drumR*0.98, drumR*0.98, 10, 20)
	mblrmAddCylinderBetween(mp.flue, halfLen-0.02, drumCY, 0, halfLen+0.14, drumCY, 0, drumR*1.02, drumR*1.02, 28)

	// Circumferential riveted boiler bands & brass rivet rings.
	bandXs := []float64{-0.86, -0.34, 0.18, 0.70, 0.98}
	for _, bx := range bandXs {
		mblrmAddCylinderBetween(mp.iron, bx-0.035, drumCY, 0, bx+0.035, drumCY, 0, drumR+0.022, drumR+0.022, 28)
		mblrmAddRivetRingX(mp.brass, bx, drumCY, 0, drumR+0.024, 16, 0.016, rng)
	}

	// Front hinged smokebox door (+X end).
	doorX := halfLen + 0.14
	mblrmAddSphere(mp.iron, doorX, drumCY, 0, 0.10, drumR*0.86, drumR*0.86, 8, 20)
	mblrmAddTorusX(mp.iron, doorX+0.01, drumCY, 0, drumR*0.84, 0.032, 24, 10)
	// Hinge straps on -Z side of smokebox door.
	mblrmAddBox(mp.iron, doorX+0.04, drumCY+0.18, -0.18, 0.05, 0.06, 0.42)
	mblrmAddBox(mp.iron, doorX+0.04, drumCY-0.18, -0.18, 0.05, 0.06, 0.42)
	// Central smokebox dart locking handles.
	mblrmAddCylinderBetween(mp.brass, doorX+0.06, drumCY, 0, doorX+0.18, drumCY, 0, 0.035, 0.035, 12)
	mblrmAddCylinderBetween(mp.brass, doorX+0.15, drumCY-0.16, 0, doorX+0.15, drumCY+0.16, 0, 0.018, 0.018, 10)
	mblrmAddCylinderBetween(mp.brass, doorX+0.17, drumCY, -0.14, doorX+0.17, drumCY, 0.14, 0.016, 0.016, 10)

	// Side firebox grate doors & glowing coal bed (+Z front side of brick furnace).
	fbX, fbY, fbZ := -0.42, 0.44, 0.53
	mblrmAddBox(mp.iron, fbX, fbY, fbZ, 0.74, 0.42, 0.06)      // outer cast-iron doorframe
	mblrmAddBox(mp.flue, fbX, fbY, fbZ-0.02, 0.58, 0.30, 0.08) // recessed hearth cavity
	// Glowing coal bed behind grate bars.
	mblrmAddCoalBed(mp.coal, fbX, fbY-0.06, fbZ-0.01, 0.50, 0.14, 0.08, 16, rng)
	// Vertical cast-iron firebox grate bars.
	for i := -3; i <= 3; i++ {
		gx := fbX + float64(i)*0.075
		mblrmAddCylinderBetween(mp.iron, gx, fbY-0.15, fbZ+0.035, gx, fbY+0.15, fbZ+0.035, 0.013, 0.013, 8)
	}
	// Door latch bar & ash pan below.
	mblrmAddBox(mp.brass, fbX+0.32, fbY, fbZ+0.045, 0.04, 0.14, 0.03)
	mblrmAddBox(mp.flue, fbX, 0.18, fbZ+0.04, 0.52, 0.08, 0.12)
	mblrmAddBox(mp.brass, fbX, 0.18, fbZ+0.11, 0.14, 0.025, 0.025)

	// Top steam dome & brass whistle.
	domeX := -0.22
	domeBaseY := drumCY + drumR - 0.04
	mblrmAddCylinder(mp.iron, domeX, domeBaseY+0.16, 0, 0.24, 0.23, 0.34, 20)
	mblrmAddTorusY(mp.brass, domeX, domeBaseY+0.04, 0, 0.25, 0.024, 20, 8)
	mblrmAddSphere(mp.copper, domeX, domeBaseY+0.32, 0, 0.23, 0.18, 0.23, 10, 20)
	mblrmAddRivetRingY(mp.brass, domeX, domeBaseY+0.31, 0, 0.235, 14, 0.013, rng)
	// Brass steam whistle beside dome.
	whX, whZ := domeX-0.36, 0.0
	mblrmAddCylinder(mp.brass, whX, domeBaseY+0.10, whZ, 0.045, 0.045, 0.20, 12)
	mblrmAddCylinder(mp.brass, whX, domeBaseY+0.26, whZ, 0.055, 0.055, 0.18, 14)
	mblrmAddSphere(mp.brass, whX, domeBaseY+0.36, whZ, 0.055, 0.045, 0.055, 8, 12)

	// Soot-darkened exhaust flue stack rising from +X smokebox.
	flueX := halfLen - 0.12
	flueBaseY := drumCY + drumR - 0.05
	mblrmAddCylinder(mp.flue, flueX, flueBaseY+0.44, 0, 0.16, 0.14, 0.88, 20)
	mblrmAddTorusY(mp.iron, flueX, flueBaseY+0.06, 0, 0.175, 0.026, 20, 8)
	mblrmAddTorusY(mp.flue, flueX, flueBaseY+0.86, 0, 0.165, 0.032, 20, 8)
	// Damper rod & lever on stack.
	mblrmAddCylinderBetween(mp.iron, flueX, flueBaseY+0.55, 0.14, flueX, flueBaseY+0.55, 0.28, 0.014, 0.014, 8)
	mblrmAddSphere(mp.brass, flueX, flueBaseY+0.55, 0.28, 0.026, 0.026, 0.026, 6, 10)

	// Copper steam header & feedwater piping along +Z side.
	mblrmAddPipePath(mp.copper, [][3]float64{
		{domeX, domeBaseY + 0.24, 0.20},
		{domeX, domeBaseY + 0.24, 0.56},
		{0.58, domeBaseY + 0.24, 0.56},
		{0.58, 0.94, 0.56},
		{0.58, 0.94, 0.40},
	}, 0.044, 12)
	mblrmAddPipePath(mp.copper, [][3]float64{
		{-0.88, drumCY + 0.05, 0.48},
		{-0.88, drumCY + 0.05, 0.62},
		{0.42, drumCY + 0.05, 0.62},
		{0.42, 0.34, 0.62},
	}, 0.034, 10)
	// Rear copper return pipe (-Z side).
	mblrmAddPipePath(mp.copper, [][3]float64{
		{domeX, domeBaseY + 0.22, -0.20},
		{domeX, domeBaseY + 0.22, -0.56},
		{-0.84, domeBaseY + 0.22, -0.56},
		{-0.84, 0.45, -0.56},
	}, 0.040, 10)
	// Brass pipe flanges along the main +Z header.
	for _, fx := range []float64{-0.22, 0.18, 0.58} {
		mblrmAddTorusX(mp.brass, fx, domeBaseY+0.24, 0.56, 0.056, 0.018, 14, 8)
	}

	// Pressure dial gauges facing +Z.
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, 0.14, domeBaseY+0.38, 0.56, 0.11, 0, rng)
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, 0.44, domeBaseY+0.36, 0.56, 0.085, 0, rng)

	// Handwheel valve assemblies distributed along the pipes.
	valveSlots := []struct {
		x, y, z float64
		axis    int // 0:+Z, 1:+X, 2:+Y, 3:-Z
	}{
		{-0.52, drumCY + 0.05, 0.62, 0},
		{0.02, drumCY + 0.05, 0.62, 0},
		{0.58, 1.30, 0.56, 0},
		{-0.04, domeBaseY + 0.24, 0.56, 2},
		{0.34, domeBaseY + 0.24, 0.56, 2},
		{0.42, 0.64, 0.62, 0},
		{-0.84, 1.10, -0.56, 3},
		{-0.46, domeBaseY + 0.22, -0.56, 3},
	}
	for i := 0; i < opts.valves && i < len(valveSlots); i++ {
		s := valveSlots[i]
		mblrmAddHandwheel(mp.brass, mp.valveRed, s.x, s.y, s.z, 0.11, s.axis, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Vertical Victorian Basement / Shipboard Upright Steam Boiler
// -----------------------------------------------------------------------------

func mblrmBuildVertical(mp *mblrmParts, opts mblrmOptions, rng *mblrmRNG) {
	const (
		drumR    = 0.48
		baseH    = 0.20
		drumH    = 1.56
		drumBotY = baseH
		drumCY   = drumBotY + drumH*0.5
		drumTopY = drumBotY + drumH
	)

	// Brick masonry circular hearth base resting at y = 0.
	mblrmAddCylinder(mp.brick, 0, baseH*0.5, 0, drumR+0.14, drumR+0.10, baseH, 24)
	mblrmAddTorusY(mp.iron, 0, baseH+0.02, 0, drumR+0.05, 0.035, 24, 10)
	// Four cast-iron anchor lugs bolted around base.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx, lz := math.Cos(ang)*(drumR+0.08), math.Sin(ang)*(drumR+0.08)
		mblrmAddBoxRot(mp.iron, lx, 0.11, lz, 0.12, 0.22, 0.12, 0, -ang, 0)
	}

	// Upright riveted cast-iron boiler cylinder + domed top head.
	mblrmAddCylinder(mp.iron, 0, drumCY, 0, drumR, drumR, drumH, 28)
	mblrmAddSphere(mp.iron, 0, drumTopY, 0, drumR*0.99, 0.22, drumR*0.99, 10, 24)

	// Horizontal riveted lap bands & brass rivet rings.
	for _, ry := range []float64{drumBotY + 0.36, drumBotY + 0.82, drumBotY + 1.28, drumTopY - 0.04} {
		mblrmAddCylinder(mp.iron, 0, ry, 0, drumR+0.020, drumR+0.020, 0.06, 28)
		mblrmAddRivetRingY(mp.brass, 0, ry, 0, drumR+0.022, 18, 0.015, rng)
	}

	// Cast-iron firebox grate door & glowing coal bed on +Z front.
	fbY, fbZ := drumBotY+0.34, drumR+0.02
	mblrmAddBox(mp.iron, 0, fbY, fbZ, 0.48, 0.40, 0.10)
	mblrmAddBox(mp.flue, 0, fbY, fbZ+0.01, 0.36, 0.28, 0.09)
	mblrmAddCoalBed(mp.coal, 0, fbY-0.06, fbZ+0.02, 0.30, 0.12, 0.07, 14, rng)
	for i := -2; i <= 2; i++ {
		gx := float64(i) * 0.065
		mblrmAddCylinderBetween(mp.iron, gx, fbY-0.14, fbZ+0.06, gx, fbY+0.14, fbZ+0.06, 0.012, 0.012, 8)
	}
	mblrmAddBox(mp.brass, 0.20, fbY, fbZ+0.07, 0.035, 0.12, 0.03)
	// Lower ash draft vent below firebox.
	mblrmAddBox(mp.flue, 0, 0.12, drumR+0.09, 0.30, 0.10, 0.08)

	// Sight-glass water-level column on front-right (+X, +Z).
	sgX, sgZ := 0.34, 0.44
	mblrmAddCylinderBetween(mp.brass, 0.24, 1.38, 0.36, sgX, 1.38, sgZ, 0.024, 0.024, 10)
	mblrmAddCylinderBetween(mp.brass, 0.24, 0.96, 0.36, sgX, 0.96, sgZ, 0.024, 0.024, 10)
	mblrmAddCylinder(mp.gauge, sgX, 1.17, sgZ, 0.026, 0.026, 0.38, 12)
	// Guard rods around sight glass.
	mblrmAddCylinderBetween(mp.brass, sgX-0.038, 0.96, sgZ+0.015, sgX-0.038, 1.38, sgZ+0.015, 0.008, 0.008, 6)
	mblrmAddCylinderBetween(mp.brass, sgX+0.038, 0.96, sgZ+0.015, sgX+0.038, 1.38, sgZ+0.015, 0.008, 0.008, 6)

	// Copper steam takeoff & feedwater manifold pipes.
	mblrmAddPipePath(mp.copper, [][3]float64{
		{-0.22, drumTopY + 0.14, 0.12},
		{-0.22, drumTopY + 0.34, 0.12},
		{-0.58, drumTopY + 0.34, 0.12},
		{-0.58, 0.36, 0.12},
		{-0.46, 0.36, 0.12},
	}, 0.042, 12)
	mblrmAddPipePath(mp.copper, [][3]float64{
		{0.26, drumTopY + 0.12, -0.10},
		{0.26, drumTopY + 0.28, -0.10},
		{0.58, drumTopY + 0.28, -0.10},
		{0.58, 0.52, -0.10},
		{0.46, 0.52, -0.10},
	}, 0.038, 12)
	// Brass union flanges on vertical risers.
	mblrmAddTorusY(mp.brass, -0.58, 1.42, 0.12, 0.054, 0.018, 14, 8)
	mblrmAddTorusY(mp.brass, -0.58, 0.88, 0.12, 0.054, 0.018, 14, 8)
	mblrmAddTorusY(mp.brass, 0.58, 1.24, -0.10, 0.050, 0.018, 14, 8)

	// Pressure dial gauges on front gooseneck stems.
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, -0.16, 1.54, drumR+0.10, 0.105, 0, rng)
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, 0.14, 1.62, drumR+0.09, 0.080, 0, rng)

	// Top tapered flue hood & tall soot-darkened chimney stack.
	mblrmAddCylinder(mp.flue, 0, drumTopY+0.26, 0, 0.24, 0.14, 0.22, 20)
	mblrmAddCylinder(mp.flue, 0, drumTopY+0.64, 0, 0.14, 0.135, 0.64, 20)
	mblrmAddTorusY(mp.iron, 0, drumTopY+0.42, 0, 0.155, 0.022, 20, 8)
	// Spark-arrestor rain cap supported by 3 struts.
	capY := drumTopY + 1.04
	mblrmAddCylinder(mp.flue, 0, capY, 0, 0.22, 0.03, 0.09, 18)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		sx, sz := math.Cos(ang)*0.12, math.Sin(ang)*0.12
		mblrmAddCylinderBetween(mp.iron, sx, drumTopY+0.94, sz, sx*1.2, capY-0.02, sz*1.2, 0.010, 0.010, 6)
	}

	// Handwheel valves distributed along the vertical copper manifolds.
	valveSlots := []struct {
		x, y, z float64
		axis    int
	}{
		{-0.58, 1.22, 0.12, 0},
		{-0.58, 0.70, 0.12, 0},
		{0.58, 1.06, -0.10, 0},
		{0.58, 1.50, -0.10, 1},
		{-0.58, 1.66, 0.12, 0},
		{0.34, 1.38, 0.44, 0},
		{0.34, 0.96, 0.44, 0},
		{-0.36, drumTopY + 0.34, 0.12, 2},
	}
	for i := 0; i < opts.valves && i < len(valveSlots); i++ {
		s := valveSlots[i]
		mblrmAddHandwheel(mp.brass, mp.valveRed, s.x, s.y, s.z, 0.10, s.axis, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Steampunk Ornate Twin-Drum Brass & Copper Generator Boiler
// -----------------------------------------------------------------------------

func mblrmBuildSteampunk(mp *mblrmParts, opts mblrmOptions, rng *mblrmRNG) {
	const (
		lowerY = 1.04
		lowerR = 0.42
		upperY = 1.82
		upperR = 0.28
		drumW  = 1.66
	)

	// Stepped brick & riveted iron furnace hearth platform at y = 0.
	mblrmAddBox(mp.brick, 0, 0.09, 0, 2.16, 0.18, 1.34)
	mblrmAddBox(mp.brick, 0, 0.40, 0, 1.86, 0.46, 1.12)
	// Iron corner buttresses around the hearth.
	for _, bx := range []float64{-0.92, 0.92} {
		for _, bz := range []float64{-0.54, 0.54} {
			mblrmAddBox(mp.iron, bx, 0.42, bz, 0.12, 0.52, 0.12)
			mblrmAddSphere(mp.brass, bx, 0.70, bz, 0.055, 0.045, 0.055, 6, 10)
		}
	}

	// Central arched glowing furnace hearth on +Z face.
	mblrmAddBox(mp.iron, 0, 0.40, 0.57, 0.78, 0.42, 0.07)
	mblrmAddBox(mp.flue, 0, 0.40, 0.55, 0.62, 0.30, 0.08)
	mblrmAddCoalBed(mp.coal, 0, 0.34, 0.56, 0.54, 0.14, 0.09, 18, rng)
	for i := -3; i <= 3; i++ {
		gx := float64(i) * 0.08
		mblrmAddCylinderBetween(mp.iron, gx, 0.25, 0.61, gx, 0.55, 0.61, 0.013, 0.013, 8)
	}
	mblrmAddBox(mp.brass, 0, 0.62, 0.59, 0.82, 0.045, 0.06)

	// Primary lower riveted iron drum.
	halfW := drumW * 0.5
	mblrmAddCylinderBetween(mp.iron, -halfW, lowerY, 0, halfW, lowerY, 0, lowerR, lowerR, 28)
	mblrmAddSphere(mp.copper, -halfW, lowerY, 0, 0.20, lowerR*0.98, lowerR*0.98, 10, 20)
	mblrmAddSphere(mp.copper, halfW, lowerY, 0, 0.20, lowerR*0.98, lowerR*0.98, 10, 20)
	for _, bx := range []float64{-0.64, -0.22, 0.22, 0.64} {
		mblrmAddCylinderBetween(mp.brass, bx-0.03, lowerY, 0, bx+0.03, lowerY, 0, lowerR+0.022, lowerR+0.022, 24)
		mblrmAddRivetRingX(mp.brass, bx, lowerY, 0, lowerR+0.024, 16, 0.015, rng)
	}

	// Secondary elevated burnished copper accumulator drum.
	upHalfW := drumW * 0.42
	mblrmAddCylinderBetween(mp.copper, -upHalfW, upperY, 0, upHalfW, upperY, 0, upperR, upperR, 24)
	mblrmAddSphere(mp.brass, -upHalfW, upperY, 0, 0.16, upperR*0.98, upperR*0.98, 8, 18)
	mblrmAddSphere(mp.brass, upHalfW, upperY, 0, 0.16, upperR*0.98, upperR*0.98, 8, 18)
	for _, bx := range []float64{-0.42, 0.0, 0.42} {
		mblrmAddCylinderBetween(mp.brass, bx-0.025, upperY, 0, bx+0.025, upperY, 0, upperR+0.018, upperR+0.018, 22)
	}

	// Twin flanged riser columns linking lower and upper drums.
	for _, rx := range []float64{-0.42, 0.42} {
		mblrmAddCylinder(mp.copper, rx, (lowerY+upperY)*0.5, 0, 0.095, 0.095, upperY-lowerY, 16)
		mblrmAddTorusY(mp.brass, rx, lowerY+lowerR+0.02, 0, 0.115, 0.022, 16, 8)
		mblrmAddTorusY(mp.brass, rx, upperY-upperR-0.02, 0, 0.115, 0.022, 16, 8)
	}

	// Coiled copper condenser tubes on the -X side.
	coilX := -halfW - 0.24
	mblrmAddCylinder(mp.brass, coilX, 1.15, 0, 0.045, 0.045, 1.05, 12)
	mblrmAddTorusY(mp.brass, coilX, 0.64, 0, 0.16, 0.024, 18, 8)
	mblrmAddTorusY(mp.brass, coilX, 1.66, 0, 0.16, 0.024, 18, 8)
	mblrmAddHelixCoil(mp.copper, coilX, 0.68, 0, 0.145, 0.94, 4.5, 0.024, 72)
	// Connect condenser top & bottom into drums.
	mblrmAddPipePath(mp.copper, [][3]float64{
		{coilX, 1.66, 0},
		{coilX, upperY, 0},
		{-upHalfW, upperY, 0},
	}, 0.032, 10)
	mblrmAddPipePath(mp.copper, [][3]float64{
		{coilX, 0.64, 0},
		{coilX, 0.64, 0.26},
		{-0.68, 0.64, 0.26},
	}, 0.032, 10)

	// Spoked brass flywheel assembly on the +X side.
	fwX := halfW + 0.24
	mblrmAddCylinderBetween(mp.iron, halfW, lowerY, 0, fwX+0.08, lowerY, 0, 0.055, 0.055, 14)
	mblrmAddFlywheelX(mp.brass, mp.iron, fwX, lowerY, 0, 0.44, 0.052, 6)
	// Secondary smaller pulley wheel slightly offset.
	mblrmAddFlywheelX(mp.brass, mp.iron, fwX-0.08, lowerY+0.48, -0.18, 0.22, 0.032, 5)
	mblrmAddCylinderBetween(mp.iron, halfW-0.06, lowerY+0.48, -0.18, fwX-0.04, lowerY+0.48, -0.18, 0.032, 0.032, 12)

	// Multi-dial brass pressure manifold bar across the +Z front.
	manY, manZ := 1.44, 0.48
	mblrmAddCylinderBetween(mp.brass, -0.58, manY, manZ, 0.58, manY, manZ, 0.032, 0.032, 14)
	mblrmAddCylinderBetween(mp.copper, -0.42, manY, 0.10, -0.42, manY, manZ, 0.028, 0.028, 10)
	mblrmAddCylinderBetween(mp.copper, 0.42, manY, 0.10, 0.42, manY, manZ, 0.028, 0.028, 10)
	// Central master gauge + two flanking auxiliary gauges.
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, 0.0, manY+0.15, manZ, 0.125, 0, rng)
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, -0.32, manY+0.11, manZ, 0.085, 0, rng)
	mblrmAddGauge(mp.brass, mp.gauge, mp.iron, 0.32, manY+0.11, manZ, 0.085, 0, rng)

	// Twin exhaust flue vents rising from the upper drum rear.
	for _, ex := range []float64{-0.34, 0.34} {
		mblrmAddCylinder(mp.flue, ex, upperY+0.46, -0.14, 0.10, 0.085, 0.62, 16)
		mblrmAddTorusY(mp.brass, ex, upperY+0.20, -0.14, 0.115, 0.022, 16, 8)
		mblrmAddTorusY(mp.brass, ex, upperY+0.76, -0.14, 0.102, 0.022, 16, 8)
	}
	// Central brass steam dome whistle between the twin vents.
	mblrmAddCylinder(mp.brass, 0, upperY+0.36, 0, 0.07, 0.055, 0.24, 14)
	mblrmAddSphere(mp.brass, 0, upperY+0.50, 0, 0.06, 0.05, 0.06, 8, 12)

	// Handwheel valves distributed across the front manifold and risers.
	valveSlots := []struct {
		x, y, z float64
		axis    int
	}{
		{-0.54, manY, manZ, 0},
		{0.54, manY, manZ, 0},
		{0.0, manY - 0.12, manZ, 0},
		{-0.42, lowerY + 0.10, 0.44, 0},
		{0.42, lowerY + 0.10, 0.44, 0},
		{coilX, 1.15, 0.16, 0},
		{-0.42, upperY, 0.30, 0},
		{0.42, upperY, 0.30, 0},
	}
	for i := 0; i < opts.valves && i < len(valveSlots); i++ {
		s := valveSlots[i]
		mblrmAddHandwheel(mp.brass, mp.valveRed, s.x, s.y, s.z, 0.105, s.axis, rng)
	}
}

// -----------------------------------------------------------------------------
// Reusable Mechanical Assemblies
// -----------------------------------------------------------------------------

func mblrmAddHandwheel(brass, red *mblrmSubmesh, x, y, z, radius float64, axis int, rng *mblrmRNG) {
	// axis: 0 = +Z, 1 = +X, 2 = +Y, 3 = -Z
	rotOff := rng.rangeFloat(0, math.Pi*0.5)
	stemLen := radius * 1.15
	switch axis {
	case 0: // +Z
		mblrmAddCylinderBetween(brass, x, y, z-0.02, x, y, z+stemLen, 0.024, 0.018, 10)
		mblrmAddTorusZ(red, x, y, z+stemLen, radius, radius*0.18, 18, 8)
		mblrmAddSphere(brass, x, y, z+stemLen, radius*0.24, radius*0.24, radius*0.24, 6, 10)
		for k := 0; k < 4; k++ {
			a := rotOff + float64(k)*math.Pi*0.5
			mblrmAddCylinderBetween(red, x, y, z+stemLen, x+math.Cos(a)*radius, y+math.Sin(a)*radius, z+stemLen, radius*0.10, radius*0.10, 6)
		}
	case 1: // +X
		mblrmAddCylinderBetween(brass, x-0.02, y, z, x+stemLen, y, z, 0.024, 0.018, 10)
		mblrmAddTorusX(red, x+stemLen, y, z, radius, radius*0.18, 18, 8)
		mblrmAddSphere(brass, x+stemLen, y, z, radius*0.24, radius*0.24, radius*0.24, 6, 10)
		for k := 0; k < 4; k++ {
			a := rotOff + float64(k)*math.Pi*0.5
			mblrmAddCylinderBetween(red, x+stemLen, y, z, x+stemLen, y+math.Cos(a)*radius, z+math.Sin(a)*radius, radius*0.10, radius*0.10, 6)
		}
	case 2: // +Y
		mblrmAddCylinderBetween(brass, x, y-0.02, z, x, y+stemLen, z, 0.024, 0.018, 10)
		mblrmAddTorusY(red, x, y+stemLen, z, radius, radius*0.18, 18, 8)
		mblrmAddSphere(brass, x, y+stemLen, z, radius*0.24, radius*0.24, radius*0.24, 6, 10)
		for k := 0; k < 4; k++ {
			a := rotOff + float64(k)*math.Pi*0.5
			mblrmAddCylinderBetween(red, x, y+stemLen, z, x+math.Cos(a)*radius, y+stemLen, z+math.Sin(a)*radius, radius*0.10, radius*0.10, 6)
		}
	default: // -Z
		mblrmAddCylinderBetween(brass, x, y, z+0.02, x, y, z-stemLen, 0.024, 0.018, 10)
		mblrmAddTorusZ(red, x, y, z-stemLen, radius, radius*0.18, 18, 8)
		mblrmAddSphere(brass, x, y, z-stemLen, radius*0.24, radius*0.24, radius*0.24, 6, 10)
		for k := 0; k < 4; k++ {
			a := rotOff + float64(k)*math.Pi*0.5
			mblrmAddCylinderBetween(red, x, y, z-stemLen, x+math.Cos(a)*radius, y+math.Sin(a)*radius, z-stemLen, radius*0.10, radius*0.10, 6)
		}
	}
}

func mblrmAddGauge(brass, dial, iron *mblrmSubmesh, x, y, z, radius float64, _ int, rng *mblrmRNG) {
	// Stem connecting bottom of dial to pipe below.
	mblrmAddCylinderBetween(brass, x, y-radius-0.10, z, x, y-radius*0.85, z, 0.018, 0.018, 10)
	// Brass cylindrical casing & bezel ring facing +Z.
	mblrmAddCylinderBetween(brass, x, y, z-0.032, x, y, z+0.028, radius, radius, 18)
	mblrmAddTorusZ(brass, x, y, z+0.026, radius*0.96, radius*0.13, 18, 8)
	// Dial face disc.
	mblrmAddCylinderBetween(dial, x, y, z+0.022, x, y, z+0.032, radius*0.86, radius*0.86, 18)
	// Pressure needle rotated deterministically by seed.
	needleAng := rng.rangeFloat(-math.Pi*0.75, math.Pi*0.75)
	nx := x + math.Sin(needleAng)*radius*0.72
	ny := y + math.Cos(needleAng)*radius*0.72
	mblrmAddCylinderBetween(iron, x, y, z+0.036, nx, ny, z+0.036, radius*0.055, radius*0.03, 6)
	mblrmAddSphere(brass, x, y, z+0.037, radius*0.11, radius*0.11, radius*0.07, 6, 8)
}

func mblrmAddFlywheelX(brass, iron *mblrmSubmesh, cx, cy, cz, radius, rimThick float64, spokes int) {
	mblrmAddTorusX(brass, cx, cy, cz, radius, rimThick, 24, 10)
	mblrmAddCylinderBetween(iron, cx-rimThick*1.1, cy, cz, cx+rimThick*1.1, cy, cz, radius*0.22, radius*0.22, 14)
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		sy := cy + math.Cos(ang)*(radius-rimThick*0.4)
		sz := cz + math.Sin(ang)*(radius-rimThick*0.4)
		mblrmAddCylinderBetween(iron, cx, cy, cz, cx, sy, sz, rimThick*0.42, rimThick*0.36, 8)
	}
}

func mblrmAddCoalBed(coal *mblrmSubmesh, cx, cy, cz, sx, sy, sz float64, count int, rng *mblrmRNG) {
	// Base glowing ember slab.
	mblrmAddBox(coal, cx, cy, cz, sx, sy*0.65, sz)
	// Procedural coal chunks piled on top.
	for i := 0; i < count; i++ {
		px := cx + rng.rangeFloat(-sx*0.42, sx*0.42)
		py := cy + rng.rangeFloat(0, sy*0.75)
		pz := cz + rng.rangeFloat(-sz*0.30, sz*0.35)
		rx := rng.rangeFloat(0.032, 0.058)
		ry := rng.rangeFloat(0.026, 0.048)
		rz := rng.rangeFloat(0.028, 0.050)
		mblrmAddSphere(coal, px, py, pz, rx, ry, rz, 5, 7)
	}
}

func mblrmAddRivetRingX(sm *mblrmSubmesh, x, cy, cz, r float64, count int, rivetR float64, rng *mblrmRNG) {
	for i := 0; i < count; i++ {
		ang := float64(i)/float64(count)*2.0*math.Pi + rng.rangeFloat(-0.015, 0.015)
		ry := cy + math.Cos(ang)*r
		rz := cz + math.Sin(ang)*r
		mblrmAddSphere(sm, x, ry, rz, rivetR*0.9, rivetR, rivetR, 4, 6)
	}
}

func mblrmAddRivetRingY(sm *mblrmSubmesh, cx, y, cz, r float64, count int, rivetR float64, rng *mblrmRNG) {
	for i := 0; i < count; i++ {
		ang := float64(i)/float64(count)*2.0*math.Pi + rng.rangeFloat(-0.015, 0.015)
		rx := cx + math.Cos(ang)*r
		rz := cz + math.Sin(ang)*r
		mblrmAddSphere(sm, rx, y, rz, rivetR, rivetR*0.9, rivetR, 4, 6)
	}
}

func mblrmAddPipePath(sm *mblrmSubmesh, pts [][3]float64, radius float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		mblrmAddCylinderBetween(sm, a[0], a[1], a[2], b[0], b[1], b[2], radius, radius, segs)
		if i > 0 {
			mblrmAddSphere(sm, a[0], a[1], a[2], radius*1.04, radius*1.04, radius*1.04, 6, 10)
		}
	}
}

func mblrmAddHelixCoil(sm *mblrmSubmesh, cx, botY, cz, coilR, height, turns, tubeR float64, steps int) {
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2.0 * math.Pi
		pts[i] = [3]float64{
			cx + math.Cos(ang)*coilR,
			botY + t*height,
			cz + math.Sin(ang)*coilR,
		}
	}
	for i := 0; i < steps; i++ {
		a, b := pts[i], pts[i+1]
		mblrmAddCylinderBetween(sm, a[0], a[1], a[2], b[0], b[1], b[2], tubeR, tubeR, 8)
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

type mblrmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mblrmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mblrmNormalize3(nx, ny, nz)
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mblrmSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mblrmSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func mblrmAddBox(sm *mblrmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	a := sm.addVertex(x0, y0, z1, 0, 0, 1, 0, 0)
	b := sm.addVertex(x1, y0, z1, 0, 0, 1, 1, 0)
	c := sm.addVertex(x1, y1, z1, 0, 0, 1, 1, 1)
	d := sm.addVertex(x0, y1, z1, 0, 0, 1, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Z back
	a = sm.addVertex(x1, y0, z0, 0, 0, -1, 0, 0)
	b = sm.addVertex(x0, y0, z0, 0, 0, -1, 1, 0)
	c = sm.addVertex(x0, y1, z0, 0, 0, -1, 1, 1)
	d = sm.addVertex(x1, y1, z0, 0, 0, -1, 0, 1)
	sm.addQuad(a, b, c, d)

	// +X right
	a = sm.addVertex(x1, y0, z1, 1, 0, 0, 0, 0)
	b = sm.addVertex(x1, y0, z0, 1, 0, 0, 1, 0)
	c = sm.addVertex(x1, y1, z0, 1, 0, 0, 1, 1)
	d = sm.addVertex(x1, y1, z1, 1, 0, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// -X left
	a = sm.addVertex(x0, y0, z0, -1, 0, 0, 0, 0)
	b = sm.addVertex(x0, y0, z1, -1, 0, 0, 1, 0)
	c = sm.addVertex(x0, y1, z1, -1, 0, 0, 1, 1)
	d = sm.addVertex(x0, y1, z0, -1, 0, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// +Y top
	a = sm.addVertex(x0, y1, z1, 0, 1, 0, 0, 0)
	b = sm.addVertex(x1, y1, z1, 0, 1, 0, 1, 0)
	c = sm.addVertex(x1, y1, z0, 0, 1, 0, 1, 1)
	d = sm.addVertex(x0, y1, z0, 0, 1, 0, 0, 1)
	sm.addQuad(a, b, c, d)

	// -Y bottom
	a = sm.addVertex(x0, y0, z0, 0, -1, 0, 0, 0)
	b = sm.addVertex(x1, y0, z0, 0, -1, 0, 1, 0)
	c = sm.addVertex(x1, y0, z1, 0, -1, 0, 1, 1)
	d = sm.addVertex(x0, y0, z1, 0, -1, 0, 0, 1)
	sm.addQuad(a, b, c, d)
}

func mblrmAddBoxRot(sm *mblrmSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	start := len(sm.positions)
	mblrmAddBox(sm, 0, 0, 0, sx, sy, sz)
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px, py, pz := mblrmRotateXYZ(float64(p.X), float64(p.Y), float64(p.Z), rx, ry, rz)
		nx, ny, nz := mblrmRotateXYZ(float64(n.X), float64(n.Y), float64(n.Z), rx, ry, rz)
		nx, ny, nz = mblrmNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(cx + px), Y: float32(cy + py), Z: float32(cz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mblrmAddCylinder(sm *mblrmSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / math.Max(1e-6, height)

	botRing := make([]uint32, segs+1)
	topRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mblrmNormalize3(ca, slope, sa)
		botRing[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, nx, ny, nz, u, 0)
		topRing[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(botRing[i], topRing[i], topRing[i+1], botRing[i+1])
	}

	// Top cap (+Y).
	topCenter := sm.addVertex(cx, cy+hy, cz, 0, 1, 0, 0.5, 0.5)
	topCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topCap[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(topCenter, topCap[next], topCap[i])
	}

	// Bottom cap (-Y).
	botCenter := sm.addVertex(cx, cy-hy, cz, 0, -1, 0, 0.5, 0.5)
	botCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botCap[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(botCenter, botCap[i], botCap[next])
	}
}

func mblrmAddCylinderBetween(sm *mblrmSubmesh, ax, ay, az, bx, by, bz, rBot, rTop float64, segs int) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	var rx, ry, rz float64
	if math.Abs(uy) < 0.95 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	tx, ty, tz := mblrmCross(rx, ry, rz, ux, uy, uz)
	tx, ty, tz = mblrmNormalize3(tx, ty, tz)
	vx, vy, vz := mblrmCross(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = mblrmNormalize3(vx, vy, vz)

	start := len(sm.positions)
	mblrmAddCylinder(sm, 0, 0, 0, rBot, rTop, length, segs)
	mx, my, mz := (ax+bx)*0.5, (ay+by)*0.5, (az+bz)*0.5
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px := float64(p.X)*tx + float64(p.Y)*ux + float64(p.Z)*vx
		py := float64(p.X)*ty + float64(p.Y)*uy + float64(p.Z)*vy
		pz := float64(p.X)*tz + float64(p.Y)*uz + float64(p.Z)*vz
		nx := float64(n.X)*tx + float64(n.Y)*ux + float64(n.Z)*vx
		ny := float64(n.X)*ty + float64(n.Y)*uy + float64(n.Z)*vy
		nz := float64(n.X)*tz + float64(n.Y)*uz + float64(n.Z)*vz
		nx, ny, nz = mblrmNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(mx + px), Y: float32(my + py), Z: float32(mz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mblrmAddSphere(sm *mblrmSubmesh, cx, cy, cz, rx, ry, rz float64, rings, slices int) {
	if rings < 3 {
		rings = 3
	}
	if slices < 4 {
		slices = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(slices + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= slices; s++ {
			u := float64(s) / float64(slices)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			sm.addVertex(px, py, pz, nx/math.Max(1e-6, rx), ny/math.Max(1e-6, ry), nz/math.Max(1e-6, rz), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < slices; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				sm.addTri(a, b, c)
			}
			if r < rings-1 {
				sm.addTri(b, d, c)
			}
		}
	}
}

func mblrmAddTorusY(sm *mblrmSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + minorR*sp
			pz := cz + rr*st
			nx, ny, nz := cp*ct, sp, cp*st
			sm.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride
			d := c + 1
			sm.addQuad(a, b, d, c)
		}
	}
}

func mblrmAddTorusX(sm *mblrmSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	start := len(sm.positions)
	mblrmAddTorusY(sm, 0, 0, 0, majorR, minorR, majorSegs, minorSegs)
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		// Rotate +Y axis onto +X axis: (x, y, z) -> (y, -x, z).
		sm.positions[i] = math3d.Vec3{X: float32(cx) + p.Y, Y: float32(cy) - p.X, Z: float32(cz) + p.Z}
		sm.normals[i] = math3d.Vec3{X: n.Y, Y: -n.X, Z: n.Z}
	}
}

func mblrmAddTorusZ(sm *mblrmSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	start := len(sm.positions)
	mblrmAddTorusY(sm, 0, 0, 0, majorR, minorR, majorSegs, minorSegs)
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		// Rotate +Y axis onto +Z axis: (x, y, z) -> (x, -z, y).
		sm.positions[i] = math3d.Vec3{X: float32(cx) + p.X, Y: float32(cy) - p.Z, Z: float32(cz) + p.Y}
		sm.normals[i] = math3d.Vec3{X: n.X, Y: -n.Z, Z: n.Y}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers
// -----------------------------------------------------------------------------

type mblrmRNG struct {
	state uint64
}

func mblrmNewRNG(seed int64) *mblrmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mblrmRNG{state: s}
}

func (r *mblrmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mblrmRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mblrmRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mblrmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mblrmCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mblrmRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mblrmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblrmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mblrmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mblrmHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mblrmSRGBToLinear(float64(r) / 255.0),
		mblrmSRGBToLinear(float64(g) / 255.0),
		mblrmSRGBToLinear(float64(b) / 255.0),
	}
}

func mblrmVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: a,
	}
}

func mblrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshboiler-*.tmp")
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
