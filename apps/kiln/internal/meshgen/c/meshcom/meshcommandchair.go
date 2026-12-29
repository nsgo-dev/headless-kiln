package meshcom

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
	mcmdDefaultStyle  = "captain"
	mcmdDefaultSeed   = int64(1)
	mcmdDefaultSwivel = 0.0
)

var MeshcommandchairCommand = &clikit.Command{
	Name:    "meshcommandchair",
	Summary: "Generate procedural sci-fi bridge captain's chair, admiral command dais throne, and armored tactical combat seat GLBs",
	Define:  mcmdDefine,
}

type mcmdOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Swivel  float64
	Console bool
	Glow    bool
	Seed    int64
}

type mcmdReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Swivel      float64    `json:"swivel"`
	Console     bool       `json:"console"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcmdResult struct {
	clikit.Result
	mcmdReport
}

func mcmdDefaultOptions() mcmdOptions {
	return mcmdOptions{
		Style:   mcmdDefaultStyle,
		Width:   0,
		Depth:   0,
		Height:  0,
		Swivel:  mcmdDefaultSwivel,
		Console: true,
		Glow:    true,
		Seed:    mcmdDefaultSeed,
	}
}

func mcmdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mcmdDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		swivel  float64
		console bool
		glow    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "command chair `style`: captain, admiral, or tactical")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default; 0.5..4.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default; 0.5..4.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.6..4.0)")
	fs.Float64Var(&swivel, "swivel", defaults.Swivel, "upper seat yaw `angle` in degrees (-180..180)")
	fs.BoolVar(&console, "console", defaults.Console, "include armrest control consoles, tactical tablet, or joystick pods")
	fs.BoolVar(&glow, "lit", defaults.Glow, "enable emissive console keys, displays, and status trim")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for control layout variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh commandchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh commandchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "captain", "admiral", "tactical":
		default:
			return clikit.Usagef("-style must be captain, admiral, or tactical, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.5 || width > 4.0)) {
			return clikit.Usagef("-width must be 0 or in [0.5, 4.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 0.5 || depth > 4.0)) {
			return clikit.Usagef("-depth must be 0 or in [0.5, 4.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.6 || height > 4.0)) {
			return clikit.Usagef("-height must be 0 or in [0.6, 4.0], got %v", height)
		}
		if math.IsNaN(swivel) || math.IsInf(swivel, 0) || swivel < -180 || swivel > 180 {
			return clikit.Usagef("-swivel must be in [-180, 180], got %v", swivel)
		}

		opts := mcmdOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Swivel:  swivel,
			Console: console,
			Glow:    glow,
			Seed:    seed,
		}

		rep, err := mcmdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcommandchair"},
			mcmdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, swivel=%.0fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Swivel, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mcmdMaterials struct {
	leather       *mcmdSubmesh
	leatherAccent *mcmdSubmesh
	titanium      *mcmdSubmesh
	hull          *mcmdSubmesh
	trim          *mcmdSubmesh
	deck          *mcmdSubmesh
	screen        *mcmdSubmesh
	cyan          *mcmdSubmesh
	amber         *mcmdSubmesh
	red           *mcmdSubmesh
}

func mcmdNewMaterials() *mcmdMaterials {
	return &mcmdMaterials{
		leather:       &mcmdSubmesh{},
		leatherAccent: &mcmdSubmesh{},
		titanium:      &mcmdSubmesh{},
		hull:          &mcmdSubmesh{},
		trim:          &mcmdSubmesh{},
		deck:          &mcmdSubmesh{},
		screen:        &mcmdSubmesh{},
		cyan:          &mcmdSubmesh{},
		amber:         &mcmdSubmesh{},
		red:           &mcmdSubmesh{},
	}
}

func (m *mcmdMaterials) allSubmeshes() []*mcmdSubmesh {
	return []*mcmdSubmesh{
		m.leather,
		m.leatherAccent,
		m.titanium,
		m.hull,
		m.trim,
		m.deck,
		m.screen,
		m.cyan,
		m.amber,
		m.red,
	}
}

func mcmdBuild(opts mcmdOptions) (*scenemodel.Built, mcmdReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "captain", "admiral", "tactical":
	default:
		return nil, mcmdReport{}, fmt.Errorf("gen mesh commandchair: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mcmdReport{}, errors.New("gen mesh commandchair: width must be finite and >= 0")
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mcmdReport{}, errors.New("gen mesh commandchair: depth must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mcmdReport{}, errors.New("gen mesh commandchair: height must be finite and >= 0")
	}

	rng := mcmdNewRNG(opts.Seed)
	baseMats := mcmdNewMaterials()
	upperMats := mcmdNewMaterials()

	switch style {
	case "captain":
		mcmdBuildCaptain(baseMats, upperMats, opts, rng)
	case "admiral":
		mcmdBuildAdmiral(baseMats, upperMats, opts, rng)
	case "tactical":
		mcmdBuildTactical(baseMats, upperMats, opts, rng)
	}

	// Apply swivel yaw to upper assembly and merge into base materials.
	if math.Abs(opts.Swivel) > 1e-6 {
		rad := opts.Swivel * math.Pi / 180.0
		for _, sub := range upperMats.allSubmeshes() {
			sub.rotateY(rad)
		}
	}

	baseList := baseMats.allSubmeshes()
	upperList := upperMats.allSubmeshes()
	for i := range baseList {
		baseList[i].appendSubmesh(upperList[i])
	}

	// Compute raw bounds to support optional target width/depth/height scaling.
	rawMin, rawMax := mcmdComputeBounds(baseList)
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
		for _, sub := range baseList {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y=0.
	curMin, _ := mcmdComputeBounds(baseList)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shift := float32(-curMin[1])
		for _, sub := range baseList {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	cyanEmissive := math3d.Vec3{}
	amberEmissive := math3d.Vec3{}
	redEmissive := math3d.Vec3{}
	cyanBase := math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.30, W: 1.0}
	amberBase := math3d.Vec4{X: 0.32, Y: 0.22, Z: 0.08, W: 1.0}
	redBase := math3d.Vec4{X: 0.32, Y: 0.09, Z: 0.09, W: 1.0}
	if opts.Glow {
		cyanEmissive = math3d.Vec3{X: 0.22, Y: 1.25, Z: 1.75}
		amberEmissive = math3d.Vec3{X: 1.55, Y: 0.88, Z: 0.16}
		redEmissive = math3d.Vec3{X: 1.65, Y: 0.20, Z: 0.16}
		cyanBase = math3d.Vec4{X: 0.18, Y: 0.82, Z: 0.96, W: 1.0}
		amberBase = math3d.Vec4{X: 0.96, Y: 0.66, Z: 0.16, W: 1.0}
		redBase = math3d.Vec4{X: 0.94, Y: 0.18, Z: 0.16, W: 1.0}
	}

	type matEntry struct {
		sub *mcmdSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: baseMats.leather,
			mat: scenemodel.Material{
				Name:      "commandchair_leather",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.04,
			},
		},
		{
			sub: baseMats.leatherAccent,
			mat: scenemodel.Material{
				Name:      "commandchair_leather_accent",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.17, Z: 0.20, W: 1.0},
				Roughness: 0.52,
				Metallic:  0.03,
			},
		},
		{
			sub: baseMats.titanium,
			mat: scenemodel.Material{
				Name:      "commandchair_titanium",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.45, Z: 0.49, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.84,
			},
		},
		{
			sub: baseMats.hull,
			mat: scenemodel.Material{
				Name:      "commandchair_hull",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.72,
			},
		},
		{
			sub: baseMats.trim,
			mat: scenemodel.Material{
				Name:      "commandchair_trim",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.82, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: baseMats.deck,
			mat: scenemodel.Material{
				Name:      "commandchair_deck",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
				Roughness: 0.74,
				Metallic:  0.22,
			},
		},
		{
			sub: baseMats.screen,
			mat: scenemodel.Material{
				Name:      "commandchair_screen",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.09, Z: 0.12, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.15,
			},
		},
		{
			sub: baseMats.cyan,
			mat: scenemodel.Material{
				Name:      "commandchair_emissive_cyan",
				BaseColor: cyanBase,
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  cyanEmissive,
			},
		},
		{
			sub: baseMats.amber,
			mat: scenemodel.Material{
				Name:      "commandchair_emissive_amber",
				BaseColor: amberBase,
				Roughness: 0.28,
				Metallic:  0.05,
				Emissive:  amberEmissive,
			},
		},
		{
			sub: baseMats.red,
			mat: scenemodel.Material{
				Name:      "commandchair_emissive_red",
				BaseColor: redBase,
				Roughness: 0.28,
				Metallic:  0.05,
				Emissive:  redEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "commandchair_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcmdReport{}, fmt.Errorf("gen mesh commandchair: build scene graph: %w", err)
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
	bMin, bMax := mcmdComputeBounds(baseList)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mcmdCleanVec3(bMin)
	bMax = mcmdCleanVec3(bMax)

	rep := mcmdReport{
		Style:       style,
		Width:       mcmdRound4(bMax[0] - bMin[0]),
		Depth:       mcmdRound4(bMax[2] - bMin[2]),
		Height:      mcmdRound4(bMax[1] - bMin[1]),
		Swivel:      opts.Swivel,
		Console:     opts.Console,
		Glow:        opts.Glow,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mcmdWriteGLB(outPath string, opts mcmdOptions) (mcmdReport, error) {
	built, rep, err := mcmdBuild(opts)
	if err != nil {
		return mcmdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcmdReport{}, fmt.Errorf("gen mesh commandchair: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcmdReport{}, fmt.Errorf("gen mesh commandchair: mkdir: %w", err)
	}
	if err := mcmdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcmdReport{}, fmt.Errorf("gen mesh commandchair: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcmdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcommandchair-*.tmp")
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

// --- Style 1: Captain's Bridge Command Chair ---

func mcmdBuildCaptain(base, upper *mcmdMaterials, opts mcmdOptions, rng *mcmdRNG) {
	// Circular stepped swivel pedestal grounded on Y=0.
	mcmdAddSteppedPedestal(base, 0.0, 0.44, 0.39, 32)

	// Upper seat assembly mounted at y=0.39.
	seatBaseY := 0.39

	// Under-seat armored chassis pan with forward bevel.
	mcmdAddChamferBox(upper.hull, mcmdVec3{0, seatBaseY + 0.045, 0.02}, 0.64, 0.09, 0.62, 0.022)
	mcmdAddChamferBox(upper.titanium, mcmdVec3{0, seatBaseY + 0.055, -0.02}, 0.68, 0.06, 0.56, 0.018)

	// Rear spine housing linking under-seat pan to backrest.
	mcmdAddOrientedBox(upper.hull, mcmdVec3{0, seatBaseY + 0.20, -0.31}, 0.28, 0.34, 0.08, -0.22, 0, 0)
	mcmdAddOrientedBox(upper.trim, mcmdVec3{0, seatBaseY + 0.21, -0.355}, 0.12, 0.26, 0.02, -0.22, 0, 0)

	// Contoured leather seat cushion with ribbed center inserts & thigh bolsters.
	mcmdAddContouredSeat(upper, seatBaseY+0.09, 0.58, 0.54, 0.10, 4)

	// Wide contoured backrest shell + padded leather cushions + side wings.
	mcmdAddCaptainBackrest(upper, seatBaseY+0.14, 0.64, 0.66, -0.22)

	// Headrest bolster on twin satin metallic stalks.
	mcmdAddHeadrestBolster(upper, mcmdVec3{0, seatBaseY + 0.87, -0.365}, 0.36, 0.16, 0.11, -0.16)

	// Chunky side armrest assemblies & control consoles.
	for _, side := range []float64{-1, 1} {
		mcmdAddCaptainArmrest(upper, side, seatBaseY, opts.Console, rng)
	}
}

func mcmdAddSteppedPedestal(m *mcmdMaterials, baseY, outerR, topY float64, segs int) {
	// Outer beveled base flange.
	mcmdAddLatheY(m.hull, baseY, []mcmdProfPt{
		{0.0, outerR},
		{0.032, outerR},
		{0.055, outerR * 0.92},
		{0.055, outerR * 0.86},
	}, segs)

	// Glowing perimeter ring recessed into step.
	mcmdAddLatheY(m.cyan, baseY, []mcmdProfPt{
		{0.036, outerR * 0.965},
		{0.050, outerR * 0.945},
	}, segs)

	// Second stepped brushed-titanium tier.
	mcmdAddLatheY(m.titanium, baseY, []mcmdProfPt{
		{0.055, outerR * 0.86},
		{0.105, outerR * 0.82},
		{0.130, outerR * 0.70},
		{0.130, outerR * 0.42},
	}, segs)

	// 8 radial deck anchor bolt lugs around perimeter.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		cx := math.Cos(ang) * (outerR * 0.91)
		cz := math.Sin(ang) * (outerR * 0.91)
		mcmdAddOrientedBox(m.trim, mcmdVec3{cx, baseY + 0.032, cz}, 0.045, 0.042, 0.065, 0, -ang+math.Pi/2, 0)
		mcmdAddCylinder(m.hull, mcmdVec3{cx, baseY + 0.050, cz}, mcmdVec3{cx, baseY + 0.064, cz}, 0.012, 0.012, 8, true, true)
	}

	// Central swivel column.
	colTop := topY - 0.045
	mcmdAddCylinder(m.hull, mcmdVec3{0, baseY + 0.125, 0}, mcmdVec3{0, colTop, 0}, 0.165, 0.135, 24, true, true)

	// 4 structural vertical gusset ribs around the column.
	for i := 0; i < 4; i++ {
		ang := float64(i)*(math.Pi/2.0) + math.Pi/4.0
		rx := math.Cos(ang) * 0.195
		rz := math.Sin(ang) * 0.195
		mcmdAddOrientedBox(m.titanium, mcmdVec3{rx, baseY + 0.21, rz}, 0.042, 0.17, 0.12, 0, -ang+math.Pi/2, 0)
	}

	// Bright satin metallic swivel bearing collar at top of column.
	mcmdAddCylinder(m.trim, mcmdVec3{0, colTop, 0}, mcmdVec3{0, topY, 0}, 0.155, 0.155, 24, true, true)
	mcmdAddCylinder(m.hull, mcmdVec3{0, topY - 0.008, 0}, mcmdVec3{0, topY + 0.005, 0}, 0.175, 0.165, 24, true, true)
}

func mcmdAddContouredSeat(m *mcmdMaterials, y, width, depth, thick float64, ribs int) {
	// Main base cushion body.
	mcmdAddChamferBox(m.leather, mcmdVec3{0, y + thick*0.46, 0.02}, width*0.86, thick*0.82, depth*0.88, 0.026)

	// Waterfall front lip cushion.
	mcmdAddCylinder(m.leather,
		mcmdVec3{-width * 0.36, y + thick*0.42, 0.02 + depth*0.44},
		mcmdVec3{width * 0.36, y + thick*0.42, 0.02 + depth*0.44},
		thick*0.44, thick*0.44, 14, true, true)

	// Raised contoured thigh bolsters on left and right.
	for _, side := range []float64{-1, 1} {
		bx := side * (width * 0.44)
		mcmdAddOrientedBox(m.leather, mcmdVec3{bx, y + thick*0.66, 0.01}, width*0.17, thick*1.02, depth*0.86, 0.04, 0, -side*0.18)
		// Subtle trim piping along outer edge.
		mcmdAddOrientedBox(m.trim, mcmdVec3{side * (width * 0.525), y + thick*0.26, 0.01}, 0.016, 0.024, depth*0.82, 0, 0, 0)
	}

	// Horizontal quilted/ribbed accent seat inserts.
	if ribs < 2 {
		ribs = 2
	}
	zStart := -depth*0.32 + 0.02
	zEnd := depth*0.36 + 0.02
	step := (zEnd - zStart) / float64(ribs)
	for i := 0; i < ribs; i++ {
		zc := zStart + (float64(i)+0.5)*step
		mcmdAddChamferBox(m.leatherAccent, mcmdVec3{0, y + thick*0.86, zc}, width*0.60, thick*0.24, step*0.78, 0.012)
	}
}

func mcmdAddCaptainBackrest(m *mcmdMaterials, baseY, width, height, recline float64) {
	// Center of backrest tilted backward by recline (negative pitch leans top toward -Z).
	cy := baseY + height*0.50
	cz := -0.25 + math.Sin(recline)*height*0.50

	// Outer sculpted brushed titanium shell.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{0, cy, cz - 0.042}, width*0.92, height*0.96, 0.055, recline, 0, 0)
	// Upper tapered shoulder carapace.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{0, cy + height*0.36, cz - 0.085}, width*0.76, height*0.28, 0.065, recline, 0, 0)

	// Rear dorsal armor spine & ventilation louvers.
	mcmdAddOrientedBox(m.hull, mcmdVec3{0, cy, cz - 0.078}, width*0.26, height*0.82, 0.042, recline, 0, 0)
	for i := 0; i < 4; i++ {
		t := -0.24 + float64(i)*0.16
		ly := cy + t*height
		lz := cz - 0.102 + math.Sin(recline)*t*height
		mcmdAddOrientedBox(m.trim, mcmdVec3{0, ly, lz}, width*0.20, 0.016, 0.022, recline+0.35, 0, 0)
	}

	// Inner padded leather backrest slab.
	mcmdAddOrientedBox(m.leather, mcmdVec3{0, cy, cz + 0.012}, width*0.76, height*0.90, 0.068, recline, 0, 0)

	// 4 horizontal ribbed lumbar/thoracic accent cushions.
	for i := 0; i < 4; i++ {
		t := -0.33 + float64(i)*0.22
		ry := cy + t*height
		rz := cz + 0.046 + math.Sin(recline)*t*height
		ribW := width * (0.58 - math.Abs(t)*0.16)
		mcmdAddOrientedBox(m.leatherAccent, mcmdVec3{0, ry, rz}, ribW, height*0.16, 0.032, recline, 0, 0)
	}

	// Angled side bolster wings (titanium outer + leather inner).
	for _, side := range []float64{-1, 1} {
		wx := side * (width * 0.44)
		mcmdAddOrientedBox(m.titanium, mcmdVec3{wx, cy - 0.02, cz + 0.01}, 0.055, height*0.86, 0.14, recline, -side*0.32, 0)
		mcmdAddOrientedBox(m.leather, mcmdVec3{wx - side*0.032, cy - 0.02, cz + 0.035}, 0.072, height*0.82, 0.12, recline, -side*0.32, 0)
		// Vertical glowing cyan status accent along outer wing edge.
		mcmdAddOrientedBox(m.cyan, mcmdVec3{wx + side*0.028, cy + 0.06, cz - 0.015}, 0.012, height*0.36, 0.018, recline, -side*0.32, 0)
	}
}

func mcmdAddHeadrestBolster(m *mcmdMaterials, center mcmdVec3, width, height, depth, pitch float64) {
	// Twin satin metallic stalks connecting backrest top to headrest.
	for _, side := range []float64{-1, 1} {
		sx := center.x + side*(width*0.26)
		p0 := mcmdVec3{sx, center.y - height*0.85, center.z + 0.01}
		p1 := mcmdVec3{sx, center.y - height*0.15, center.z - 0.01}
		mcmdAddCylinder(m.trim, p0, p1, 0.016, 0.014, 10, true, true)
	}
	// Rear titanium cap.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{center.x, center.y, center.z - depth*0.32}, width*0.96, height*0.92, depth*0.42, pitch, 0, 0)
	// Front contoured leather bolster.
	mcmdAddOrientedBox(m.leather, mcmdVec3{center.x, center.y, center.z + depth*0.12}, width, height, depth*0.72, pitch, 0, 0)
	// Center cushion indentation pad.
	mcmdAddOrientedBox(m.leatherAccent, mcmdVec3{center.x, center.y, center.z + depth*0.42}, width*0.62, height*0.68, 0.025, pitch, 0, 0)
	// Rear metallic badge bar.
	mcmdAddOrientedBox(m.trim, mcmdVec3{center.x, center.y + height*0.15, center.z - depth*0.56}, width*0.54, 0.022, 0.016, pitch, 0, 0)
}

func mcmdAddCaptainArmrest(m *mcmdMaterials, side, seatBaseY float64, withConsole bool, rng *mcmdRNG) {
	ax := side * 0.395
	armY := seatBaseY + 0.25

	// Heavy structural side wall sweeping up from seat pan.
	mcmdAddChamferBox(m.titanium, mcmdVec3{ax, seatBaseY + 0.16, 0.04}, 0.145, 0.22, 0.64, 0.020)
	// Lower dark hull skirt connecting to seat pan.
	mcmdAddChamferBox(m.hull, mcmdVec3{ax - side*0.03, seatBaseY + 0.075, 0.03}, 0.12, 0.09, 0.56, 0.014)
	// Forward nose bevel.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{ax, seatBaseY + 0.175, 0.37}, 0.138, 0.16, 0.12, 0.38, 0, 0)

	// Side status trim bar along outer flank.
	mcmdAddOrientedBox(m.hull, mcmdVec3{ax + side*0.074, seatBaseY + 0.175, 0.06}, 0.014, 0.044, 0.48, 0, 0, 0)
	mcmdAddOrientedBox(m.cyan, mcmdVec3{ax + side*0.080, seatBaseY + 0.175, 0.08}, 0.008, 0.016, 0.38, 0, 0, 0)

	// Padded leather elbow pad on rear half.
	mcmdAddChamferBox(m.leather, mcmdVec3{ax, armY + 0.045, -0.10}, 0.132, 0.052, 0.32, 0.016)

	if !withConsole {
		// Smooth continuation pad when console is disabled.
		mcmdAddChamferBox(m.leather, mcmdVec3{ax, armY + 0.042, 0.20}, 0.130, 0.048, 0.26, 0.015)
		return
	}

	// Angled forward armrest control console deck.
	consolePitch := 0.16
	deckCenter := mcmdVec3{ax, armY + 0.040, 0.215}
	mcmdAddOrientedBox(m.hull, deckCenter, 0.136, 0.038, 0.29, consolePitch, 0, 0)
	// Metallic bezel surround.
	mcmdAddOrientedBox(m.trim, mcmdVec3{ax, armY + 0.052, 0.215}, 0.124, 0.016, 0.27, consolePitch, 0, 0)

	// Mini recessed display screen on forward half of console.
	mcmdAddOrientedBox(m.screen, mcmdVec3{ax, armY + 0.048, 0.285}, 0.098, 0.014, 0.105, consolePitch, 0, 0)
	// Glowing cyan UI graph bars inside mini-display.
	for b := 0; b < 3; b++ {
		bx := ax + (float64(b)-1.0)*0.026
		barLen := 0.032 + rng.rangeF(0.01, 0.04)
		mcmdAddOrientedBox(m.cyan, mcmdVec3{bx, armY + 0.056, 0.285}, 0.014, 0.006, barLen, consolePitch, 0, 0)
	}

	// 3x4 grid of glowing tactile keys on rear half of console.
	for row := 0; row < 3; row++ {
		for col := 0; col < 4; col++ {
			kx := ax + (float64(col)-1.5)*0.023
			kz := 0.125 + float64(row)*0.030
			ky := armY + 0.072 - (kz-0.215)*math.Sin(consolePitch)
			keySub := mcmdPickKeyMaterial(m, row, col, side > 0, rng)
			mcmdAddOrientedBox(keySub, mcmdVec3{kx, ky, kz}, 0.016, 0.010, 0.018, consolePitch, 0, 0)
		}
	}

	// Thumb dial / trackball on inner forward corner.
	mcmdAddSphere(m.trim, mcmdVec3{ax - side*0.038, armY + 0.038, 0.355}, 0.016, 10, 8, -math.Inf(1))
}

func mcmdPickKeyMaterial(m *mcmdMaterials, row, col int, rightSide bool, rng *mcmdRNG) *mcmdSubmesh {
	if row == 0 && col == 0 && rightSide {
		return m.red
	}
	v := rng.nextF64()
	switch {
	case v < 0.45:
		return m.cyan
	case v < 0.80:
		return m.amber
	case v < 0.92:
		return m.red
	default:
		return m.trim
	}
}

// --- Style 2: Admiral Flagship Command Dais Throne ---

func mcmdBuildAdmiral(base, upper *mcmdMaterials, opts mcmdOptions, rng *mcmdRNG) {
	// Elevated octagonal two-tier command dais grounded on Y=0.
	daisTopY := 0.24
	mcmdAddAdmiralDais(base, daisTopY)

	// Upper throne assembly mounted on dais turntable at y=0.28.
	seatBaseY := daisTopY + 0.30 // 0.54

	// Armored central throne pedestal with twin hydraulic side struts (rotates with seat).
	mcmdAddCylinder(upper.hull, mcmdVec3{0, daisTopY + 0.04, 0}, mcmdVec3{0, seatBaseY, 0}, 0.19, 0.15, 24, true, true)
	mcmdAddCylinder(upper.trim, mcmdVec3{0, daisTopY + 0.04, 0}, mcmdVec3{0, daisTopY + 0.09, 0}, 0.22, 0.21, 24, true, true)
	for _, side := range []float64{-1, 1} {
		mcmdAddCylinder(upper.trim,
			mcmdVec3{side * 0.24, daisTopY + 0.05, -0.04},
			mcmdVec3{side * 0.17, seatBaseY - 0.01, -0.02},
			0.024, 0.020, 12, true, true)
		mcmdAddCylinder(upper.hull,
			mcmdVec3{side * 0.24, daisTopY + 0.05, -0.04},
			mcmdVec3{side * 0.21, daisTopY + 0.19, -0.03},
			0.036, 0.034, 12, true, true)
	}

	// Heavy armored throne seat cradle.
	mcmdAddChamferBox(upper.hull, mcmdVec3{0, seatBaseY + 0.045, 0.02}, 0.72, 0.10, 0.68, 0.024)
	mcmdAddChamferBox(upper.titanium, mcmdVec3{0, seatBaseY + 0.055, 0.0}, 0.76, 0.065, 0.64, 0.020)

	// Broad contoured executive seat cushion.
	mcmdAddContouredSeat(upper, seatBaseY+0.095, 0.66, 0.58, 0.11, 5)

	// Tall armored winged backrest throne.
	mcmdAddAdmiralWingedBackrest(upper, seatBaseY+0.15)

	// Broad flagship armrests + twin outboard comm-modules.
	for _, side := range []float64{-1, 1} {
		mcmdAddCaptainArmrest(upper, side*1.12, seatBaseY+0.02, opts.Console, rng)
		mcmdAddCommModule(upper, side*0.58, seatBaseY+0.06, -0.08, rng)
	}

	// Swing-arm holographic tactical tablet on right side.
	if opts.Console {
		mcmdAddSwingArmHoloTablet(upper, seatBaseY+0.26, rng)
	}
}

func mcmdAddAdmiralDais(m *mcmdMaterials, topY float64) {
	lowerH := topY * 0.46
	upperH := topY - lowerH

	// Lower octagonal dais tier (radius 0.88m).
	mcmdAddCylinder(m.hull, mcmdVec3{0, 0, 0}, mcmdVec3{0, lowerH, 0}, 0.88, 0.85, 8, true, true)
	mcmdAddCylinder(m.deck, mcmdVec3{0, lowerH - 0.006, 0}, mcmdVec3{0, lowerH + 0.004, 0}, 0.83, 0.83, 8, true, true)

	// Ambient cyan floor light strip tucked under the upper tier overhang.
	mcmdAddCylinder(m.cyan, mcmdVec3{0, lowerH + 0.004, 0}, mcmdVec3{0, lowerH + 0.024, 0}, 0.74, 0.74, 8, false, false)

	// Upper octagonal dais deck (radius 0.76m).
	mcmdAddCylinder(m.titanium, mcmdVec3{0, lowerH + 0.018, 0}, mcmdVec3{0, topY, 0}, 0.77, 0.75, 8, true, true)
	mcmdAddCylinder(m.deck, mcmdVec3{0, topY - 0.006, 0}, mcmdVec3{0, topY + 0.004, 0}, 0.70, 0.70, 8, true, true)

	// Front boarding steps (+Z) with non-slip deck treads and metallic nosing.
	mcmdAddChamferBox(m.hull, mcmdVec3{0, lowerH * 0.5, 0.86}, 0.76, lowerH, 0.24, 0.012)
	mcmdAddChamferBox(m.deck, mcmdVec3{0, lowerH + 0.003, 0.86}, 0.72, 0.012, 0.21, 0.004)
	mcmdAddChamferBox(m.trim, mcmdVec3{0, lowerH + 0.002, 0.972}, 0.74, 0.014, 0.022, 0.004)
	mcmdAddChamferBox(m.cyan, mcmdVec3{0, lowerH - 0.018, 0.982}, 0.66, 0.012, 0.008, 0.002)

	mcmdAddChamferBox(m.titanium, mcmdVec3{0, lowerH + upperH*0.5, 0.72}, 0.70, upperH, 0.22, 0.012)
	mcmdAddChamferBox(m.trim, mcmdVec3{0, topY + 0.002, 0.822}, 0.68, 0.014, 0.022, 0.004)

	// Recessed circular turntable ring on dais deck.
	mcmdAddCylinder(m.trim, mcmdVec3{0, topY, 0}, mcmdVec3{0, topY + 0.032, 0}, 0.36, 0.34, 28, true, true)
	mcmdAddCylinder(m.hull, mcmdVec3{0, topY + 0.028, 0}, mcmdVec3{0, topY + 0.044, 0}, 0.30, 0.28, 28, true, true)

	// Rear power junction box and twin floor cable conduits.
	mcmdAddChamferBox(m.hull, mcmdVec3{0, topY + 0.055, -0.56}, 0.34, 0.11, 0.18, 0.015)
	mcmdAddChamferBox(m.amber, mcmdVec3{0, topY + 0.08, -0.652}, 0.14, 0.018, 0.010, 0.003)
	for _, side := range []float64{-1, 1} {
		mcmdAddCylinder(m.trim,
			mcmdVec3{side * 0.09, topY + 0.022, -0.28},
			mcmdVec3{side * 0.09, topY + 0.022, -0.49},
			0.018, 0.018, 10, true, true)
	}
}

func mcmdAddAdmiralWingedBackrest(m *mcmdMaterials, baseY float64) {
	recline := -0.18
	height := 0.94
	width := 0.72
	cy := baseY + height*0.50
	cz := -0.27 + math.Sin(recline)*height*0.50

	// Towering central titanium carapace.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{0, cy, cz - 0.048}, width*0.86, height*0.96, 0.062, recline, 0, 0)
	// Rear armored dorsal spine with cooling fins.
	mcmdAddOrientedBox(m.hull, mcmdVec3{0, cy + 0.02, cz - 0.092}, 0.24, height*0.88, 0.052, recline, 0, 0)
	for i := 0; i < 6; i++ {
		t := -0.34 + float64(i)*0.135
		fy := cy + t*height
		fz := cz - 0.122 + math.Sin(recline)*t*height
		mcmdAddOrientedBox(m.trim, mcmdVec3{0, fy, fz}, 0.18, 0.016, 0.026, recline+0.3, 0, 0)
	}

	// Inner padded charcoal leather back + 5 quilted thoracic ribs.
	mcmdAddOrientedBox(m.leather, mcmdVec3{0, cy - 0.02, cz + 0.012}, width*0.72, height*0.88, 0.072, recline, 0, 0)
	for i := 0; i < 5; i++ {
		t := -0.36 + float64(i)*0.175
		ry := cy + t*height
		rz := cz + 0.048 + math.Sin(recline)*t*height
		ribW := width * (0.56 - math.Abs(t)*0.12)
		mcmdAddOrientedBox(m.leatherAccent, mcmdVec3{0, ry, rz}, ribW, height*0.125, 0.032, recline, 0, 0)
	}

	// Flared armored shoulder wings angling forward.
	for _, side := range []float64{-1, 1} {
		// Lower flank wing.
		mcmdAddOrientedBox(m.titanium, mcmdVec3{side * (width * 0.44), cy - 0.14, cz + 0.03}, 0.06, height*0.58, 0.18, recline, -side*0.36, 0)
		mcmdAddOrientedBox(m.leather, mcmdVec3{side * (width * 0.39), cy - 0.14, cz + 0.055}, 0.065, height*0.54, 0.14, recline, -side*0.36, 0)
		// Upper flared shoulder wing.
		mcmdAddOrientedBox(m.titanium, mcmdVec3{side * (width * 0.50), cy + 0.24, cz - 0.02}, 0.065, height*0.42, 0.22, recline, -side*0.48, side*0.12)
		mcmdAddOrientedBox(m.trim, mcmdVec3{side * (width * 0.525), cy + 0.24, cz + 0.04}, 0.018, height*0.36, 0.035, recline, -side*0.48, side*0.12)
		// Glowing cyan accent slit on upper wing.
		mcmdAddOrientedBox(m.cyan, mcmdVec3{side * (width * 0.53), cy + 0.24, cz - 0.04}, 0.012, height*0.26, 0.018, recline, -side*0.48, side*0.12)
	}

	// Elevated armored crest crown + integrated headrest bolster.
	crestY := baseY + height + 0.06
	crestZ := cz + math.Sin(recline)*(height*0.52)
	mcmdAddOrientedBox(m.titanium, mcmdVec3{0, crestY + 0.04, crestZ - 0.04}, 0.46, 0.22, 0.075, recline, 0, 0)
	mcmdAddOrientedBox(m.trim, mcmdVec3{0, crestY + 0.14, crestZ - 0.05}, 0.34, 0.035, 0.06, recline, 0, 0)
	mcmdAddOrientedBox(m.leather, mcmdVec3{0, crestY, crestZ + 0.025}, 0.38, 0.16, 0.085, recline, 0, 0)
}

func mcmdAddCommModule(m *mcmdMaterials, x, y, z float64, rng *mcmdRNG) {
	side := 1.0
	if x < 0 {
		side = -1.0
	}
	// Strut linking armrest flank to outboard comm pod.
	mcmdAddChamferBox(m.hull, mcmdVec3{x - side*0.09, y + 0.08, z}, 0.12, 0.055, 0.12, 0.010)
	// Vertical armored comm housing.
	mcmdAddChamferBox(m.titanium, mcmdVec3{x, y + 0.14, z}, 0.11, 0.26, 0.22, 0.016)
	mcmdAddChamferBox(m.hull, mcmdVec3{x + side*0.045, y + 0.14, z}, 0.035, 0.18, 0.16, 0.008)

	// Speaker grille slats on outer face.
	for i := 0; i < 4; i++ {
		gy := y + 0.08 + float64(i)*0.032
		mcmdAddOrientedBox(m.trim, mcmdVec3{x + side*0.064, gy, z}, 0.008, 0.012, 0.12, 0, 0, 0)
	}

	// Status LED pips on top bezel.
	for i := 0; i < 3; i++ {
		lz := z - 0.05 + float64(i)*0.05
		sub := m.cyan
		if i == 1 {
			sub = m.amber
		} else if i == 2 && rng.nextF64() < 0.6 {
			sub = m.red
		}
		mcmdAddChamferBox(sub, mcmdVec3{x, y + 0.275, lz}, 0.022, 0.012, 0.022, 0.003)
	}

	// Vertical comm fin antenna at rear corner.
	mcmdAddCylinder(m.trim,
		mcmdVec3{x + side*0.02, y + 0.26, z - 0.075},
		mcmdVec3{x + side*0.02, y + 0.46, z - 0.095},
		0.010, 0.004, 8, true, true)
}

func mcmdAddSwingArmHoloTablet(m *mcmdMaterials, armY float64, rng *mcmdRNG) {
	// Articulated swing-arm emerging from right armrest front hinge.
	p0 := mcmdVec3{0.44, armY + 0.04, 0.34}
	p1 := mcmdVec3{0.40, armY + 0.12, 0.46}
	p2 := mcmdVec3{0.20, armY + 0.14, 0.48}
	mcmdAddCylinder(m.trim, p0, p1, 0.016, 0.014, 10, true, true)
	mcmdAddSphere(m.hull, p1, 0.024, 10, 8, -math.Inf(1))
	mcmdAddCylinder(m.trim, p1, p2, 0.014, 0.012, 10, true, true)
	mcmdAddSphere(m.hull, p2, 0.020, 10, 8, -math.Inf(1))

	// Tilted holographic tactical tablet facing occupant.
	tabCenter := mcmdVec3{0.11, armY + 0.17, 0.45}
	pitch := 0.58
	yaw := -0.32
	mcmdAddOrientedBox(m.hull, tabCenter, 0.28, 0.018, 0.19, pitch, yaw, 0)
	mcmdAddOrientedBox(m.screen, mcmdVec3{tabCenter.x, tabCenter.y + 0.008, tabCenter.z - 0.004}, 0.25, 0.010, 0.16, pitch, yaw, 0)
	// Glowing cyan holographic border rails and tactical bars.
	mcmdAddOrientedBox(m.cyan, mcmdVec3{tabCenter.x, tabCenter.y + 0.016, tabCenter.z - 0.008}, 0.23, 0.005, 0.012, pitch, yaw, 0)
	for i := 0; i < 4; i++ {
		ox := (float64(i) - 1.5) * 0.048
		bh := 0.018 + rng.rangeF(0.012, 0.042)
		mcmdAddOrientedBox(m.cyan, mcmdVec3{tabCenter.x + ox, tabCenter.y + 0.024 + bh*0.4, tabCenter.z - 0.015}, 0.018, bh, 0.018, pitch, yaw, 0)
	}
}

// --- Style 3: Tactical Armored Warship Combat Seat ---

func mcmdBuildTactical(base, upper *mcmdMaterials, opts mcmdOptions, rng *mcmdRNG) {
	// Heavy deck mounting plate with 4 corner tie-down bolts.
	mcmdAddChamferBox(base.hull, mcmdVec3{0, 0.022, 0.0}, 0.52, 0.044, 0.56, 0.012)
	mcmdAddChamferBox(base.deck, mcmdVec3{0, 0.044, 0.0}, 0.44, 0.010, 0.48, 0.004)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*0.21, sz*0.23
			mcmdAddCylinder(base.trim, mcmdVec3{bx, 0.044, bz}, mcmdVec3{bx, 0.068, bz}, 0.018, 0.016, 6, true, true)
		}
	}

	// Hydraulic shock-absorber base (central damper + twin angled pneumatic struts).
	seatBaseY := 0.42
	mcmdAddCylinder(base.hull, mcmdVec3{0, 0.044, -0.02}, mcmdVec3{0, 0.24, -0.02}, 0.075, 0.070, 16, true, true)
	mcmdAddCylinder(base.trim, mcmdVec3{0, 0.23, -0.02}, mcmdVec3{0, seatBaseY - 0.02, -0.02}, 0.044, 0.044, 16, true, true)
	mcmdAddCylinder(base.hull, mcmdVec3{0, seatBaseY - 0.035, -0.02}, mcmdVec3{0, seatBaseY, -0.02}, 0.11, 0.10, 16, true, true)

	for _, side := range []float64{-1, 1} {
		pBot := mcmdVec3{side * 0.19, 0.05, 0.14}
		pMid := mcmdVec3{side * 0.15, 0.23, 0.05}
		pTop := mcmdVec3{side * 0.11, seatBaseY - 0.02, -0.02}
		mcmdAddCylinder(base.hull, pBot, pMid, 0.032, 0.030, 12, true, true)
		mcmdAddCylinder(base.trim, pMid, pTop, 0.018, 0.018, 12, true, true)
		mcmdAddSphere(base.trim, pBot, 0.026, 8, 6, -math.Inf(1))

		// Rear angled hydraulic stabilizer strut.
		rBot := mcmdVec3{side * 0.18, 0.05, -0.18}
		rTop := mcmdVec3{side * 0.12, seatBaseY - 0.02, -0.08}
		mcmdAddCylinder(base.hull, rBot, rTop, 0.024, 0.020, 10, true, true)
	}

	// Forward foot stirrups attached to upper rotating frame.
	mcmdAddFootStirrups(upper, seatBaseY)

	// Tubular steel exoskeleton frame wrapping seat, sides, and headrest arch.
	mcmdAddTacticalTubularFrame(upper, seatBaseY)

	// Compact armored bucket seat pan + high G-force bolsters.
	mcmdAddChamferBox(upper.hull, mcmdVec3{0, seatBaseY + 0.032, 0.02}, 0.50, 0.068, 0.50, 0.016)
	mcmdAddContouredSeat(upper, seatBaseY+0.064, 0.48, 0.46, 0.085, 3)

	// Armored combat backrest + 4-point harness brackets.
	mcmdAddTacticalBackrest(upper, seatBaseY+0.11)

	// Dual wrist-mounted joystick pods on articulated combat armrests.
	for _, side := range []float64{-1, 1} {
		mcmdAddTacticalJoystickPod(upper, side, seatBaseY, opts.Console, rng)
	}
}

func mcmdAddFootStirrups(m *mcmdMaterials, seatBaseY float64) {
	// Twin tubular downward booms + horizontal cross-bar + angled grated footplates.
	for _, side := range []float64{-1, 1} {
		pts := []mcmdVec3{
			{side * 0.18, seatBaseY + 0.02, 0.20},
			{side * 0.20, seatBaseY - 0.14, 0.34},
			{side * 0.20, seatBaseY - 0.28, 0.38},
		}
		mcmdAddTube(m.hull, pts, 0.016, 10, false)
		// Angled foot stirrup plate & side toe guard.
		mcmdAddOrientedBox(m.deck, mcmdVec3{side * 0.19, seatBaseY - 0.29, 0.42}, 0.13, 0.022, 0.14, 0.32, 0, 0)
		mcmdAddOrientedBox(m.trim, mcmdVec3{side * 0.19, seatBaseY - 0.28, 0.42}, 0.11, 0.026, 0.016, 0.32, 0, 0)
		mcmdAddOrientedBox(m.titanium, mcmdVec3{side * 0.255, seatBaseY - 0.26, 0.42}, 0.014, 0.065, 0.12, 0.32, 0, 0)
	}
	// Crossbar tying the stirrups together.
	mcmdAddCylinder(m.trim,
		mcmdVec3{-0.20, seatBaseY - 0.27, 0.38},
		mcmdVec3{0.20, seatBaseY - 0.27, 0.38},
		0.014, 0.014, 10, true, true)
}

func mcmdAddTacticalTubularFrame(m *mcmdMaterials, seatBaseY float64) {
	// Continuous welded tubular roll-cage arch around the bucket seat.
	pts := []mcmdVec3{
		{-0.27, seatBaseY + 0.04, 0.20},
		{-0.27, seatBaseY + 0.04, -0.22},
		{-0.28, seatBaseY + 0.38, -0.30},
		{-0.24, seatBaseY + 0.72, -0.37},
		{-0.15, seatBaseY + 0.84, -0.39},
		{0.15, seatBaseY + 0.84, -0.39},
		{0.24, seatBaseY + 0.72, -0.37},
		{0.28, seatBaseY + 0.38, -0.30},
		{0.27, seatBaseY + 0.04, -0.22},
		{0.27, seatBaseY + 0.04, 0.20},
	}
	mcmdAddTube(m.hull, pts, 0.019, 10, false)

	// Cross-brace behind upper shoulders.
	mcmdAddCylinder(m.trim,
		mcmdVec3{-0.25, seatBaseY + 0.66, -0.36},
		mcmdVec3{0.25, seatBaseY + 0.66, -0.36},
		0.014, 0.014, 10, true, true)
}

func mcmdAddTacticalBackrest(m *mcmdMaterials, baseY float64) {
	recline := -0.20
	height := 0.72
	width := 0.50
	cy := baseY + height*0.50
	cz := -0.22 + math.Sin(recline)*height*0.50

	// Faceted titanium combat shell.
	mcmdAddOrientedBox(m.titanium, mcmdVec3{0, cy, cz - 0.036}, width*0.88, height*0.94, 0.048, recline, 0, 0)
	// Rear tactical spine rib.
	mcmdAddOrientedBox(m.hull, mcmdVec3{0, cy, cz - 0.068}, 0.14, height*0.84, 0.036, recline, 0, 0)

	// Crash-pad charcoal leather back & segmented impact ribs.
	mcmdAddOrientedBox(m.leather, mcmdVec3{0, cy - 0.02, cz + 0.012}, width*0.74, height*0.86, 0.056, recline, 0, 0)
	for i := 0; i < 4; i++ {
		t := -0.32 + float64(i)*0.20
		ry := cy + t*height
		rz := cz + 0.040 + math.Sin(recline)*t*height
		mcmdAddOrientedBox(m.leatherAccent, mcmdVec3{0, ry, rz}, width*0.54, height*0.14, 0.026, recline, 0, 0)
	}

	// High G-force lateral rib bolsters.
	for _, side := range []float64{-1, 1} {
		mcmdAddOrientedBox(m.titanium, mcmdVec3{side * (width * 0.45), cy - 0.04, cz + 0.03}, 0.044, height*0.72, 0.15, recline, -side*0.42, 0)
		mcmdAddOrientedBox(m.leather, mcmdVec3{side * (width * 0.40), cy - 0.04, cz + 0.055}, 0.055, height*0.66, 0.12, recline, -side*0.42, 0)
	}

	// 4-point harness brackets (2 upper shoulder pass-through slots + 2 lower lap anchor D-rings).
	for _, side := range []float64{-1, 1} {
		// Upper shoulder harness slot bezel & strap anchor.
		hy := cy + height*0.26
		hz := cz + 0.01 + math.Sin(recline)*(height*0.26)
		mcmdAddOrientedBox(m.trim, mcmdVec3{side * 0.11, hy, hz}, 0.075, 0.038, 0.055, recline, 0, 0)
		mcmdAddOrientedBox(m.hull, mcmdVec3{side * 0.11, hy, hz + 0.012}, 0.052, 0.018, 0.042, recline, 0, 0)
		// Harness strap webbing & metallic buckle resting on upper chest pad.
		mcmdAddOrientedBox(m.deck, mcmdVec3{side * 0.11, hy - 0.11, hz + 0.046}, 0.046, 0.18, 0.012, recline, 0, 0)
		mcmdAddOrientedBox(m.trim, mcmdVec3{side * 0.11, hy - 0.17, hz + 0.058}, 0.054, 0.036, 0.016, recline, 0, 0)
		mcmdAddOrientedBox(m.red, mcmdVec3{side * 0.11, hy - 0.17, hz + 0.066}, 0.022, 0.014, 0.008, recline, 0, 0)

		// Lower lap harness anchor bracket on seat flank.
		mcmdAddChamferBox(m.trim, mcmdVec3{side * 0.255, baseY + 0.03, -0.08}, 0.028, 0.046, 0.056, 0.006)
	}

	// Compact armored headrest pad with caution amber beacon pip.
	mcmdAddHeadrestBolster(m, mcmdVec3{0, baseY + height + 0.04, cz + math.Sin(recline)*(height*0.52)}, 0.28, 0.14, 0.095, recline)
	mcmdAddOrientedBox(m.amber, mcmdVec3{0, baseY + height + 0.09, cz + math.Sin(recline)*(height*0.52) - 0.055}, 0.10, 0.016, 0.012, recline, 0, 0)
}

func mcmdAddTacticalJoystickPod(m *mcmdMaterials, side, seatBaseY float64, withPods bool, rng *mcmdRNG) {
	ax := side * 0.32
	armY := seatBaseY + 0.22

	// Compact articulated tubular armrest bracket.
	pts := []mcmdVec3{
		{side * 0.26, seatBaseY + 0.04, -0.06},
		{ax, seatBaseY + 0.16, -0.04},
		{ax, armY, 0.12},
	}
	mcmdAddTube(m.hull, pts, 0.018, 10, false)

	// Narrow padded forearm rest.
	mcmdAddChamferBox(m.titanium, mcmdVec3{ax, armY + 0.015, 0.04}, 0.095, 0.034, 0.30, 0.010)
	mcmdAddChamferBox(m.leather, mcmdVec3{ax, armY + 0.038, -0.01}, 0.086, 0.030, 0.22, 0.010)

	if !withPods {
		return
	}

	// Forward wrist-mounted HOTAS joystick pod housing.
	podZ := 0.23
	mcmdAddChamferBox(m.hull, mcmdVec3{ax, armY + 0.015, podZ}, 0.115, 0.065, 0.14, 0.012)
	mcmdAddChamferBox(m.trim, mcmdVec3{ax, armY + 0.048, podZ - 0.01}, 0.095, 0.012, 0.10, 0.004)

	// Rubber boot / gimbal collar.
	mcmdAddCylinder(m.deck,
		mcmdVec3{ax, armY + 0.048, podZ + 0.01},
		mcmdVec3{ax, armY + 0.075, podZ + 0.01},
		0.032, 0.020, 12, true, true)

	// Sculpted combat flight/turret joystick grip tilted slightly forward and inward.
	gripTop := mcmdVec3{ax - side*0.014, armY + 0.205, podZ + 0.032}
	mcmdAddCylinder(m.hull,
		mcmdVec3{ax, armY + 0.070, podZ + 0.010},
		gripTop,
		0.017, 0.022, 12, true, true)
	// Grip head cap with thumb-hat switch (amber) and fire trigger (red).
	mcmdAddOrientedBox(m.titanium, mcmdVec3{gripTop.x, gripTop.y + 0.012, gripTop.z}, 0.044, 0.036, 0.048, 0.22, -side*0.18, 0)
	mcmdAddSphere(m.amber, mcmdVec3{gripTop.x - side*0.012, gripTop.y + 0.030, gripTop.z - 0.008}, 0.011, 8, 6, -math.Inf(1))
	mcmdAddOrientedBox(m.red, mcmdVec3{gripTop.x, gripTop.y - 0.022, gripTop.z + 0.026}, 0.012, 0.030, 0.016, 0.35, 0, 0)

	// Metallic hand-guard cage around front of pod.
	guardPts := []mcmdVec3{
		{ax + side*0.052, armY + 0.02, podZ + 0.03},
		{ax + side*0.056, armY + 0.08, podZ + 0.08},
		{ax - side*0.045, armY + 0.08, podZ + 0.08},
		{ax - side*0.052, armY + 0.02, podZ + 0.03},
	}
	mcmdAddTube(m.trim, guardPts, 0.007, 8, false)

	// Compact cyan HUD-status keys on inner palm rest.
	for k := 0; k < 3; k++ {
		kz := 0.13 + float64(k)*0.024
		sub := m.cyan
		if k == 2 && rng.nextF64() < 0.5 {
			sub = m.amber
		}
		mcmdAddChamferBox(sub, mcmdVec3{ax - side*0.028, armY + 0.046, kz}, 0.016, 0.010, 0.016, 0.002)
	}
}

// --- Geometry primitives & math helpers ---

type mcmdVec3 struct {
	x, y, z float64
}

func mcmdAdd(a, b mcmdVec3) mcmdVec3 {
	return mcmdVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mcmdSub(a, b mcmdVec3) mcmdVec3 {
	return mcmdVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mcmdScale(a mcmdVec3, s float64) mcmdVec3 {
	return mcmdVec3{a.x * s, a.y * s, a.z * s}
}

func mcmdDot(a, b mcmdVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mcmdCross(a, b mcmdVec3) mcmdVec3 {
	return mcmdVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcmdLen(a mcmdVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mcmdUnit(a mcmdVec3) mcmdVec3 {
	l := mcmdLen(a)
	if l < 1e-12 {
		return mcmdVec3{0, 1, 0}
	}
	return mcmdVec3{a.x / l, a.y / l, a.z / l}
}

func mcmdOrthoBasis(w mcmdVec3) (mcmdVec3, mcmdVec3) {
	up := mcmdVec3{0, 1, 0}
	if math.Abs(mcmdDot(w, up)) > 0.92 {
		up = mcmdVec3{1, 0, 0}
	}
	u := mcmdUnit(mcmdCross(up, w))
	v := mcmdUnit(mcmdCross(w, u))
	return u, v
}

func mcmdRotEuler(v mcmdVec3, rx, ry, rz float64) mcmdVec3 {
	// Z -> X -> Y intrinsic rotation.
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mcmdVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mcmdVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mcmdVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	return v
}

type mcmdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcmdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mcmdUnit(mcmdVec3{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcmdSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcmdSubmesh) addQuad(p0, p1, p2, p3, n mcmdVec3, uScale, vScale float64) {
	n = mcmdUnit(n)
	i0 := s.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := s.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uScale, 0)
	i2 := s.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uScale, vScale)
	i3 := s.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcmdSubmesh) rotateY(rad float64) {
	c, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: p.X*c + p.Z*sn,
			Y: p.Y,
			Z: -p.X*sn + p.Z*c,
		}
		n := s.normals[i]
		s.normals[i] = math3d.Vec3{
			X: n.X*c + n.Z*sn,
			Y: n.Y,
			Z: -n.X*sn + n.Z*c,
		}
	}
}

func (s *mcmdSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y) * sy),
			Z: float32(float64(p.Z) * sz),
		}
		n := s.normals[i]
		nu := mcmdUnit(mcmdVec3{
			x: float64(n.X) * invX,
			y: float64(n.Y) * invY,
			z: float64(n.Z) * invZ,
		})
		s.normals[i] = math3d.Vec3{X: float32(nu.x), Y: float32(nu.y), Z: float32(nu.z)}
	}
}

func (s *mcmdSubmesh) appendSubmesh(other *mcmdSubmesh) {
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

func mcmdAddOrientedBox(sub *mcmdSubmesh, center mcmdVec3, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(x, y, z float64) mcmdVec3 {
		return mcmdAdd(center, mcmdRotEuler(mcmdVec3{x, y, z}, rx, ry, rz))
	}
	nf := func(x, y, z float64) mcmdVec3 {
		return mcmdUnit(mcmdRotEuler(mcmdVec3{x, y, z}, rx, ry, rz))
	}

	// +Z front
	sub.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), sx, sy)
	// -Z back
	sub.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), sx, sy)
	// +X right
	sub.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), sz, sy)
	// -X left
	sub.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), sz, sy)
	// +Y top
	sub.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), sx, sz)
	// -Y bottom
	sub.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), sx, sz)
}

func mcmdAddChamferBox(sub *mcmdSubmesh, center mcmdVec3, sx, sy, sz, bevel float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.24)
	if b < 1e-4 {
		mcmdAddOrientedBox(sub, center, sx, sy, sz, 0, 0, 0)
		return
	}
	// Compose a chamfered box from three intersecting inner slabs + beveled top/bottom caps.
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-b, hy-b, hz-b
	pt := func(x, y, z float64) mcmdVec3 {
		return mcmdVec3{center.x + x, center.y + y, center.z + z}
	}

	// 6 main flat faces.
	sub.addQuad(pt(-ix, -iy, hz), pt(ix, -iy, hz), pt(ix, iy, hz), pt(-ix, iy, hz), mcmdVec3{0, 0, 1}, sx, sy)
	sub.addQuad(pt(ix, -iy, -hz), pt(-ix, -iy, -hz), pt(-ix, iy, -hz), pt(ix, iy, -hz), mcmdVec3{0, 0, -1}, sx, sy)
	sub.addQuad(pt(hx, -iy, iz), pt(hx, -iy, -iz), pt(hx, iy, -iz), pt(hx, iy, iz), mcmdVec3{1, 0, 0}, sz, sy)
	sub.addQuad(pt(-hx, -iy, -iz), pt(-hx, -iy, iz), pt(-hx, iy, iz), pt(-hx, iy, -iz), mcmdVec3{-1, 0, 0}, sz, sy)
	sub.addQuad(pt(-ix, hy, iz), pt(ix, hy, iz), pt(ix, hy, -iz), pt(-ix, hy, -iz), mcmdVec3{0, 1, 0}, sx, sz)
	sub.addQuad(pt(-ix, -hy, -iz), pt(ix, -hy, -iz), pt(ix, -hy, iz), pt(-ix, -hy, iz), mcmdVec3{0, -1, 0}, sx, sz)

	// 4 vertical edge bevels.
	sub.addQuad(pt(ix, -iy, hz), pt(hx, -iy, iz), pt(hx, iy, iz), pt(ix, iy, hz), mcmdVec3{1, 0, 1}, b, sy)
	sub.addQuad(pt(hx, -iy, -iz), pt(ix, -iy, -hz), pt(ix, iy, -hz), pt(hx, iy, -iz), mcmdVec3{1, 0, -1}, b, sy)
	sub.addQuad(pt(-ix, -iy, -hz), pt(-hx, -iy, -iz), pt(-hx, iy, -iz), pt(-ix, iy, -hz), mcmdVec3{-1, 0, -1}, b, sy)
	sub.addQuad(pt(-hx, -iy, iz), pt(-ix, -iy, hz), pt(-ix, iy, hz), pt(-hx, iy, iz), mcmdVec3{-1, 0, 1}, b, sy)

	// 4 top edge bevels.
	sub.addQuad(pt(-ix, iy, hz), pt(ix, iy, hz), pt(ix, hy, iz), pt(-ix, hy, iz), mcmdVec3{0, 1, 1}, sx, b)
	sub.addQuad(pt(ix, iy, -hz), pt(-ix, iy, -hz), pt(-ix, hy, -iz), pt(ix, hy, -iz), mcmdVec3{0, 1, -1}, sx, b)
	sub.addQuad(pt(hx, iy, iz), pt(hx, iy, -iz), pt(ix, hy, -iz), pt(ix, hy, iz), mcmdVec3{1, 1, 0}, sz, b)
	sub.addQuad(pt(-hx, iy, -iz), pt(-hx, iy, iz), pt(-ix, hy, iz), pt(-ix, hy, -iz), mcmdVec3{-1, 1, 0}, sz, b)

	// 4 bottom edge bevels.
	sub.addQuad(pt(-ix, -hy, iz), pt(ix, -hy, iz), pt(ix, -iy, hz), pt(-ix, -iy, hz), mcmdVec3{0, -1, 1}, sx, b)
	sub.addQuad(pt(ix, -hy, -iz), pt(-ix, -hy, -iz), pt(-ix, -iy, -hz), pt(ix, -iy, -hz), mcmdVec3{0, -1, -1}, sx, b)
	sub.addQuad(pt(ix, -hy, iz), pt(ix, -hy, -iz), pt(hx, -iy, -iz), pt(hx, -iy, iz), mcmdVec3{1, -1, 0}, sz, b)
	sub.addQuad(pt(-ix, -hy, -iz), pt(-ix, -hy, iz), pt(-hx, -iy, iz), pt(-hx, -iy, -iz), mcmdVec3{-1, -1, 0}, sz, b)

	// 8 corner bevel triangles.
	addCorner := func(p0, p1, p2, n mcmdVec3) {
		n = mcmdUnit(n)
		i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 0.5, 1)
		sub.addTri(i0, i1, i2)
	}
	// Top corners
	addCorner(pt(ix, iy, hz), pt(hx, iy, iz), pt(ix, hy, iz), mcmdVec3{1, 1, 1})
	addCorner(pt(hx, iy, -iz), pt(ix, iy, -hz), pt(ix, hy, -iz), mcmdVec3{1, 1, -1})
	addCorner(pt(-ix, iy, -hz), pt(-hx, iy, -iz), pt(-ix, hy, -iz), mcmdVec3{-1, 1, -1})
	addCorner(pt(-hx, iy, iz), pt(-ix, iy, hz), pt(-ix, hy, iz), mcmdVec3{-1, 1, 1})
	// Bottom corners
	addCorner(pt(hx, -iy, iz), pt(ix, -iy, hz), pt(ix, -hy, iz), mcmdVec3{1, -1, 1})
	addCorner(pt(ix, -iy, -hz), pt(hx, -iy, -iz), pt(ix, -hy, -iz), mcmdVec3{1, -1, -1})
	addCorner(pt(-hx, -iy, -iz), pt(-ix, -iy, -hz), pt(-ix, -hy, -iz), mcmdVec3{-1, -1, -1})
	addCorner(pt(-ix, -iy, hz), pt(-hx, -iy, iz), pt(-ix, -hy, iz), mcmdVec3{-1, -1, 1})
}

func mcmdAddCylinder(sub *mcmdSubmesh, p0, p1 mcmdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := mcmdSub(p1, p0)
	l := mcmdLen(d)
	if l < 1e-6 || segs < 3 {
		return
	}
	axis := mcmdUnit(d)
	u, v := mcmdOrthoBasis(axis)
	slope := (r0 - r1) / l

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mcmdAdd(mcmdScale(u, ca), mcmdScale(v, sa))
		n := mcmdUnit(mcmdAdd(rad, mcmdScale(axis, slope)))

		q0 := mcmdAdd(p0, mcmdScale(rad, r0))
		q1 := mcmdAdd(p1, mcmdScale(rad, r1))
		ring0[i] = sub.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = sub.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, l)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mcmdScale(axis, -1)
		ci := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcmdAdd(mcmdScale(u, ca), mcmdScale(v, sa))
			q := mcmdAdd(p0, mcmdScale(rad, r0))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i+1], rim[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		ci := sub.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcmdAdd(mcmdScale(u, ca), mcmdScale(v, sa))
			q := mcmdAdd(p1, mcmdScale(rad, r1))
			rim[i] = sub.addVertex(q.x, q.y, q.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(ci, rim[i], rim[i+1])
		}
	}
}

type mcmdProfPt struct {
	y float64
	r float64
}

func mcmdAddLatheY(sub *mcmdSubmesh, baseY float64, profile []mcmdProfPt, segs int) {
	for s := 0; s < len(profile)-1; s++ {
		pA := profile[s]
		pB := profile[s+1]
		dy := pB.y - pA.y
		dr := pB.r - pA.r
		segLen := math.Hypot(dy, dr)
		if segLen < 1e-7 {
			continue
		}
		ny := -dr / segLen
		nr := dy / segLen

		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := 2 * math.Pi * t
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mcmdUnit(mcmdVec3{ca * nr, ny, sa * nr})
			rowA[i] = sub.addVertex(ca*pA.r, baseY+pA.y, sa*pA.r, n.x, n.y, n.z, t, 0)
			rowB[i] = sub.addVertex(ca*pB.r, baseY+pB.y, sa*pB.r, n.x, n.y, n.z, t, 1)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(rowA[i], rowB[i+1], rowA[i+1])
			sub.addTri(rowA[i], rowB[i], rowB[i+1])
		}
	}
}

func mcmdAddSphere(sub *mcmdSubmesh, center mcmdVec3, radius float64, segs, rings int, flatBottomY float64) {
	if segs < 6 || rings < 4 || radius <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			px := center.x + radius*nx
			py := center.y + radius*ny
			pz := center.z + radius*nz
			if py < flatBottomY {
				py = flatBottomY
				nx, ny, nz = 0, -1, 0
			}
			grid[r][s] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r+1][s]
			c := grid[r+1][s+1]
			d := grid[r][s+1]
			if r > 0 {
				sub.addTri(a, c, b)
			}
			if r < rings-1 {
				sub.addTri(a, d, c)
			}
		}
	}
}

func mcmdAddTube(sub *mcmdSubmesh, points []mcmdVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mcmdVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mcmdVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else {
			if idx == 0 {
				prev = points[0]
				next = points[1]
			} else if idx == n-1 {
				prev = points[n-2]
				next = points[n-1]
			} else {
				prev = points[idx-1]
				next = points[idx+1]
			}
		}
		tangents[i] = mcmdUnit(mcmdSub(next, prev))
	}

	us := make([]mcmdVec3, ringCount)
	vs := make([]mcmdVec3, ringCount)
	us[0], vs[0] = mcmdOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uProj := mcmdSub(us[i-1], mcmdScale(tCur, mcmdDot(us[i-1], tCur)))
		if mcmdLen(uProj) < 1e-6 {
			us[i], vs[i] = mcmdOrthoBasis(tCur)
		} else {
			us[i] = mcmdUnit(uProj)
			vs[i] = mcmdUnit(mcmdCross(tCur, us[i]))
			if mcmdDot(mcmdCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mcmdScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcmdAdd(mcmdScale(us[i], ca), mcmdScale(vs[i], sa))
			q := mcmdAdd(p, mcmdScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

func mcmdComputeBounds(subs []*mcmdSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

// --- Deterministic PRNG & rounding helpers ---

type mcmdRNG struct {
	state uint64
}

func mcmdNewRNG(seed int64) *mcmdRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcmdRNG{state: s}
}

func (r *mcmdRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mcmdRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mcmdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

func mcmdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mcmdRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
