package meshra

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrswDefaultStyle  = "harp"
	mrswDefaultWidth  = 0.0
	mrswDefaultDepth  = 0.0
	mrswDefaultHeight = 0.0
	mrswDefaultThrown = false
	mrswDefaultSeed   = int64(1)
)

var MeshrailswitchCommand = &clikit.Command{
	Name:    "meshrailswitch",
	Summary: "Generate procedural railroad harp switch stands, mine-cart track lever switches, and motorized track point boxes",
	Define:  mrswDefine,
}

type mrswOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Thrown bool
	Seed   int64
}

type mrswReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Thrown    bool       `json:"thrown"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrswResult struct {
	clikit.Result
	mrswReport
}

func mrswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		thrown  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrswDefaultStyle, "switch stand `style`: harp, minecart, or motor")
	fs.Float64Var(&width, "width", mrswDefaultWidth, "target overall width along X in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", mrswDefaultDepth, "target overall depth along Z in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", mrswDefaultHeight, "target overall height along Y in `metres` (0 uses style default)")
	fs.BoolVar(&thrown, "thrown", mrswDefaultThrown, "pose lever, throw rod, target vane, and signal lamp in the thrown/diverging position")
	fs.Int64Var(&seed, "seed", mrswDefaultSeed, "deterministic PRNG `seed` for hardware and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh railswitch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh railswitch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "harp", "minecart", "motor":
		default:
			return clikit.Usagef("-style must be harp, minecart, or motor, got %q", style)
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

		opts := mrswOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Thrown: thrown,
			Seed:   seed,
		}

		rep, err := mrswWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrswResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrailswitch"},
			mrswReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, thrown=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Thrown, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mrswSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrswParts struct {
	castIron     *mrswSubmesh
	steel        *mrswSubmesh
	timber       *mrswSubmesh
	enamelRed    *mrswSubmesh
	enamelGreen  *mrswSubmesh
	enamelWhite  *mrswSubmesh
	hazardYellow *mrswSubmesh
	lensActive   *mrswSubmesh
	lensInactive *mrswSubmesh
}

func mrswNewParts() *mrswParts {
	return &mrswParts{
		castIron:     &mrswSubmesh{},
		steel:        &mrswSubmesh{},
		timber:       &mrswSubmesh{},
		enamelRed:    &mrswSubmesh{},
		enamelGreen:  &mrswSubmesh{},
		enamelWhite:  &mrswSubmesh{},
		hazardYellow: &mrswSubmesh{},
		lensActive:   &mrswSubmesh{},
		lensInactive: &mrswSubmesh{},
	}
}

func (p *mrswParts) all() []*mrswSubmesh {
	return []*mrswSubmesh{
		p.castIron,
		p.steel,
		p.timber,
		p.enamelRed,
		p.enamelGreen,
		p.enamelWhite,
		p.hazardYellow,
		p.lensActive,
		p.lensInactive,
	}
}

func mrswBuild(opts mrswOptions) (*scenemodel.Built, mrswReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrswDefaultStyle
	}
	switch style {
	case "harp", "minecart", "motor":
	default:
		return nil, mrswReport{}, fmt.Errorf("gen mesh railswitch: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mrswReport{}, fmt.Errorf("gen mesh railswitch: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mrswReport{}, fmt.Errorf("gen mesh railswitch: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mrswReport{}, fmt.Errorf("gen mesh railswitch: invalid height %v", opts.Height)
	}

	rng := mrswNewRNG(opts.Seed)
	mp := mrswNewParts()

	switch style {
	case "harp":
		mrswBuildHarp(mp, opts.Thrown, rng)
	case "minecart":
		mrswBuildMinecart(mp, opts.Thrown, rng)
	case "motor":
		mrswBuildMotor(mp, opts.Thrown, rng)
	}

	// Ground geometry at Y = 0 and apply optional dimension scaling.
	allMeshes := mp.all()
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}
	if math.IsInf(rawMin[1], 1) {
		rawMin = [3]float64{}
		rawMax = [3]float64{}
	}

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

	shiftY := -rawMin[1]
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * sx)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) + shiftY) * sy)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * sz)
			if nonUniform {
				nx := float64(sm.normals[i].X) * invSX
				ny := float64(sm.normals[i].Y) * invSY
				nz := float64(sm.normals[i].Z) * invSZ
				nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if nLen > 1e-12 {
					sm.normals[i] = math3d.Vec3{
						X: float32(nx / nLen),
						Y: float32(ny / nLen),
						Z: float32(nz / nLen),
					}
				}
			}
		}
	}

	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		col := mrswMustHexLinear(hex)
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	castIronHex := "#2c2826"
	castIronRough := float32(0.62)
	timberName := "railswitch_creosote_timber"
	timberHex := "#3a2a1e"
	timberRough := float32(0.86)
	switch style {
	case "minecart":
		castIronHex = "#3b2c23"
		castIronRough = 0.72
		timberHex = "#423122"
		timberRough = 0.88
	case "motor":
		castIronHex = "#24282c"
		castIronRough = 0.46
		timberName = "railswitch_concrete_tie"
		timberHex = "#80837f"
		timberRough = 0.88
	}

	activeLensHex := "#24e864"
	activeLensName := "railswitch_lens_green"
	if opts.Thrown {
		activeLensHex = "#ff2c24"
		activeLensName = "railswitch_lens_red"
	}
	activeCol := mrswMustHexLinear(activeLensHex)
	emissiveStrength := float32(2.6)
	activeLensMat := scenemodel.Material{
		Name: activeLensName,
		BaseColor: math3d.Vec4{
			X: float32(activeCol[0]),
			Y: float32(activeCol[1]),
			Z: float32(activeCol[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(activeCol[0]) * emissiveStrength,
			Y: float32(activeCol[1]) * emissiveStrength,
			Z: float32(activeCol[2]) * emissiveStrength,
		},
		Roughness: 0.14,
		Metallic:  0.04,
	}

	matDefs := []struct {
		sm  *mrswSubmesh
		mat scenemodel.Material
	}{
		{mp.castIron, makeMat("railswitch_cast_iron", castIronHex, castIronRough, 0.78)},
		{mp.steel, makeMat("railswitch_forged_steel", "#707780", 0.38, 0.86)},
		{mp.timber, makeMat(timberName, timberHex, timberRough, 0.0)},
		{mp.enamelRed, makeMat("railswitch_enamel_red", "#c62020", 0.24, 0.06)},
		{mp.enamelGreen, makeMat("railswitch_enamel_green", "#197c3a", 0.24, 0.06)},
		{mp.enamelWhite, makeMat("railswitch_enamel_white", "#eceee9", 0.26, 0.04)},
		{mp.hazardYellow, makeMat("railswitch_hazard_yellow", "#e8ab14", 0.34, 0.12)},
		{mp.lensActive, activeLensMat},
		{mp.lensInactive, makeMat("railswitch_lens_dark", "#1a1f22", 0.16, 0.08)},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 || len(md.sm.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   authorwinding.FaceOutward(md.sm.positions, md.sm.normals, md.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rail_switch_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, mrswReport{}, fmt.Errorf("gen mesh railswitch: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rail_switch_" + style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rail_switch_" + style,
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

	bMin = mrswCleanVec3(bMin)
	bMax = mrswCleanVec3(bMax)
	rep := mrswReport{
		Style:     style,
		Width:     mrswCleanZero(bMax[0] - bMin[0]),
		Depth:     mrswCleanZero(bMax[2] - bMin[2]),
		Height:    mrswCleanZero(bMax[1] - bMin[1]),
		Thrown:    opts.Thrown,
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

func mrswWriteGLB(outPath string, opts mrswOptions) (mrswReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrswReport{}, errors.New("gen mesh railswitch: output path is required")
	}
	built, rep, err := mrswBuild(opts)
	if err != nil {
		return mrswReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrswReport{}, fmt.Errorf("gen mesh railswitch: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrswReport{}, fmt.Errorf("gen mesh railswitch: mkdir: %w", err)
	}
	if err := mrswWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrswReport{}, fmt.Errorf("gen mesh railswitch: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Style 1: Vintage American Railyard Harp Switch Stand ---

func mrswBuildHarp(mp *mrswParts, thrown bool, rng *mrswRNG) {
	tieH := 0.16
	tieW := 0.21
	tieLen := 1.26
	tieZ := 0.22

	// Twin creosoted oak headblock ties with end iron anti-split bands and track tie plates.
	for _, sgn := range []float64{-1, 1} {
		zc := sgn * tieZ
		lenJitter := (rng.float64() - 0.5) * 0.025
		tl := tieLen + lenJitter
		mrswAddBox(mp.timber, 0, tieH*0.5, zc, tl, tieH, tieW)
		// Subtle beveled top cap planks for timber silhouette.
		mrswAddBox(mp.timber, 0, tieH+0.004, zc, tl-0.02, 0.008, tieW-0.02)
		// Forged end anti-split S-iron straps.
		for _, endSgn := range []float64{-1, 1} {
			mrswAddBox(mp.castIron, endSgn*(tl*0.5+0.004), tieH*0.5, zc, 0.008, tieH*0.72, tieW*0.78)
		}
		// Steel rail tie plate + cut spikes near the +X track-side end of each headblock tie.
		plateX := 0.48
		mrswAddBox(mp.castIron, plateX, tieH+0.012, zc, 0.18, 0.016, 0.17)
		for _, sx := range []float64{-0.06, 0.06} {
			for _, sz := range []float64{-0.055, 0.055} {
				mrswAddHexBolt(mp.steel, plateX+sx, tieH+0.020, zc+sz, 0.014, 0.022, rng.float64()*math.Pi)
			}
		}
	}

	// Heavy cast-iron flanged base plate bolted across the twin headblock ties.
	baseY := tieH + 0.008
	mrswAddBox(mp.castIron, 0, baseY+0.018, 0, 0.44, 0.036, 0.66)
	mrswAddBox(mp.castIron, 0, baseY+0.044, 0, 0.34, 0.018, 0.56)
	// Central lower bearing boss.
	mrswAddCylinder(mp.castIron, mrswVec3{0, baseY + 0.036, 0}, mrswVec3{0, baseY + 0.10, 0}, 0.078, 0.064, 16)
	// Four corner lag bolts with washers.
	for _, bx := range []float64{-0.16, 0.16} {
		for _, bz := range []float64{-0.26, 0.26} {
			mrswAddCylinder(mp.steel, mrswVec3{bx, baseY + 0.036, bz}, mrswVec3{bx, baseY + 0.044, bz}, 0.024, 0.024, 12)
			mrswAddHexBolt(mp.steel, bx, baseY+0.044, bz, 0.016, 0.024, rng.float64()*math.Pi)
		}
	}

	// Iconic twin curved cast-iron harp frame arches rising symmetrically in the Y-Z plane.
	harpBaseY := baseY + 0.052
	harpTopY := 0.94
	for _, side := range []float64{-1, 1} {
		archPts := make([]mrswVec3, 0, 15)
		archRadii := make([]float64, 0, 15)
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			y := harpBaseY + t*(harpTopY-harpBaseY)
			// Bulge smoothly outward around t=0.45 then taper into the mast collar.
			z := side * (0.24*(1-t) + 0.058*t + 0.13*math.Sin(t*math.Pi))
			archPts = append(archPts, mrswVec3{0, y, z})
			r := 0.026 - 0.006*t
			archRadii = append(archRadii, r)
		}
		mrswAddCurvedTube(mp.castIron, archPts, archRadii, 10, true)

		// Outer decorative cast-iron flange rib offset in X for depth.
		for _, xOff := range []float64{-0.032, 0.032} {
			mrswAddCylinder(mp.castIron,
				mrswVec3{xOff, harpBaseY, side * 0.24},
				mrswVec3{xOff, harpBaseY + 0.12, side * 0.265},
				0.015, 0.013, 8)
		}
	}

	// Horizontal lower cross-yoke and upper mast bearing collar.
	mrswAddBox(mp.castIron, 0, harpBaseY+0.09, 0, 0.09, 0.036, 0.50)
	mrswAddCylinder(mp.castIron, mrswVec3{0, harpTopY - 0.05, 0}, mrswVec3{0, harpTopY + 0.05, 0}, 0.068, 0.058, 16)
	mrswAddCylinder(mp.castIron, mrswVec3{0, harpTopY + 0.05, 0}, mrswVec3{0, harpTopY + 0.08, 0}, 0.052, 0.044, 16)

	// Curved notched sector quadrant arc across the harp where the throw lever locks.
	quadY := 0.64
	quadR := 0.34
	quadPtsL := make([]mrswVec3, 0, 13)
	quadPtsR := make([]mrswVec3, 0, 13)
	quadRadii := make([]float64, 0, 13)
	for i := 0; i <= 12; i++ {
		t := float64(i) / 12.0
		ang := (-46.0 + 92.0*t) * math.Pi / 180.0
		y := 0.32 + quadR*math.Cos(ang)
		z := quadR * math.Sin(ang)
		quadPtsL = append(quadPtsL, mrswVec3{-0.034, y, z})
		quadPtsR = append(quadPtsR, mrswVec3{0.034, y, z})
		quadRadii = append(quadRadii, 0.013)
	}
	mrswAddCurvedTube(mp.castIron, quadPtsL, quadRadii, 8, true)
	mrswAddCurvedTube(mp.castIron, quadPtsR, quadRadii, 8, true)
	// Lock-notch stops & padlock hasps at ±38 degrees.
	for _, deg := range []float64{-38, 38} {
		ang := deg * math.Pi / 180.0
		ny := 0.32 + (quadR+0.018)*math.Cos(ang)
		nz := (quadR + 0.018) * math.Sin(ang)
		mrswAddBox(mp.castIron, 0, ny, nz, 0.088, 0.028, 0.028)
		mrswAddBox(mp.steel, 0.048, ny, nz, 0.018, 0.036, 0.016)
	}
	_ = quadY

	// Pivoting weighted throw lever posed cleanly at -38 deg (normal) or +38 deg (thrown).
	leverAng := -38.0 * math.Pi / 180.0
	if thrown {
		leverAng = 38.0 * math.Pi / 180.0
	}
	pivot := mrswVec3{0, 0.32, 0}
	mrswAddCylinder(mp.steel, mrswVec3{-0.065, pivot.y, pivot.z}, mrswVec3{0.065, pivot.y, pivot.z}, 0.020, 0.020, 12)
	leverDir := mrswVec3{0, math.Cos(leverAng), math.Sin(leverAng)}
	leverPerp := mrswVec3{0, -math.Sin(leverAng), math.Cos(leverAng)}
	leverTip := pivot.add(leverDir.scale(0.68))
	mrswAddCylinder(mp.steel, pivot, leverTip, 0.017, 0.014, 12)
	// Forged cast-iron weighted paddle handle at the lever end.
	weightCenter := pivot.add(leverDir.scale(0.56))
	mrswAddOrientedBox(mp.castIron, weightCenter, mrswVec3{1, 0, 0}, leverDir, leverPerp, 0.048, 0.17, 0.066)
	// High-visibility yellow grip tip.
	gripCenter := pivot.add(leverDir.scale(0.685))
	mrswAddOrientedBox(mp.hazardYellow, gripCenter, mrswVec3{1, 0, 0}, leverDir, leverPerp, 0.040, 0.095, 0.046)
	mrswAddSphere(mp.castIron, leverTip.x, leverTip.y+leverDir.y*0.055, leverTip.z+leverDir.z*0.055, 0.026, 0.026, 0.026, 10, 14)

	// Base crank arm + linkage throw rod extending toward +X rail points (shifts when thrown).
	throwStroke := 0.0
	if thrown {
		throwStroke = 0.085
	}
	crankY := baseY + 0.068
	mrswAddBox(mp.castIron, 0.06+throwStroke*0.4, crankY, 0, 0.14, 0.032, 0.058)
	rodStart := mrswVec3{0.11 + throwStroke*0.5, crankY, 0}
	rodEnd := mrswVec3{0.72 + throwStroke, crankY, 0}
	mrswAddCylinder(mp.steel, rodStart, rodEnd, 0.016, 0.016, 12)
	// Clevis yoke and adjustment turnbuckle sleeve on throw rod.
	mrswAddBox(mp.castIron, rodStart.x, crankY, 0, 0.052, 0.044, 0.056)
	mrswAddCylinder(mp.castIron, mrswVec3{0.34 + throwStroke*0.8, crankY, 0}, mrswVec3{0.46 + throwStroke*0.8, crankY, 0}, 0.026, 0.026, 8)
	mrswAddBox(mp.steel, rodEnd.x, crankY, 0, 0.046, 0.038, 0.052)

	// Rotating vertical steel mast (rotates 90 deg around Y when thrown).
	mastYaw := 0.0
	if thrown {
		mastYaw = math.Pi * 0.5
	}
	mastTopY := 1.72
	mrswAddCylinder(mp.steel, mrswVec3{0, baseY + 0.08, 0}, mrswVec3{0, mastTopY, 0}, 0.022, 0.019, 14)
	mrswAddCylinder(mp.castIron, mrswVec3{0, 1.18, 0}, mrswVec3{0, 1.24, 0}, 0.034, 0.034, 12)

	// Orthogonal enameled target vanes mounted on the rotating mast at Y = 1.40.
	vaneY := 1.40
	mrswAddTargetVanes(mp, 0, vaneY, 0, mastYaw, 1.0)

	// Vintage railroad oil signal lamp perched on top of the rotating mast.
	mrswAddOilSignalLamp(mp, 0, mastTopY, 0, mastYaw, 1.0)
}

// --- Style 2: Underground Mine-Shaft Counterweighted Ball-Lever Track Switch ---

func mrswBuildMinecart(mp *mrswParts, thrown bool, rng *mrswRNG) {
	tieH := 0.13
	tieW := 0.19
	tieLen := 1.12
	tieZ := 0.19

	// Rugged weathered narrow-gauge oak sleepers with iron end bands and rail spikes.
	for _, sgn := range []float64{-1, 1} {
		zc := sgn * tieZ
		tl := tieLen + (rng.float64()-0.5)*0.035
		mrswAddBox(mp.timber, 0, tieH*0.5, zc, tl, tieH, tieW)
		for _, endSgn := range []float64{-1, 1} {
			mrswAddBox(mp.castIron, endSgn*(tl*0.5+0.005), tieH*0.5, zc, 0.010, tieH*0.68, tieW*0.80)
		}
		// Narrow-gauge track spikes at +X side.
		for _, sx := range []float64{0.38, 0.48} {
			mrswAddHexBolt(mp.steel, sx, tieH, zc, 0.013, 0.024, rng.float64()*math.Pi)
		}
	}

	// Heavy low-profile cast-iron switch stand housing & gusseted pivot cheeks.
	baseY := tieH
	mrswAddBox(mp.castIron, 0, baseY+0.018, 0, 0.42, 0.036, 0.56)
	mrswAddBox(mp.castIron, 0, baseY+0.044, 0, 0.30, 0.020, 0.44)
	for _, bx := range []float64{-0.15, 0.15} {
		for _, bz := range []float64{-0.22, 0.22} {
			mrswAddHexBolt(mp.steel, bx, baseY+0.036, bz, 0.015, 0.022, rng.float64()*math.Pi)
		}
	}

	// Twin side cheek plates rising to the pivot trunnion.
	pivotY := baseY + 0.21
	for _, xOff := range []float64{-0.068, 0.068} {
		mrswAddBox(mp.castIron, xOff, baseY+0.125, 0, 0.026, 0.17, 0.24)
		mrswAddCylinder(mp.castIron,
			mrswVec3{xOff - 0.016, pivotY, 0},
			mrswVec3{xOff + 0.016, pivotY, 0},
			0.056, 0.056, 14)
		// Diagonal side brace struts.
		for _, zSgn := range []float64{-1, 1} {
			mrswAddCylinder(mp.castIron,
				mrswVec3{xOff, baseY + 0.04, zSgn * 0.17},
				mrswVec3{xOff, pivotY - 0.02, zSgn * 0.04},
				0.016, 0.014, 8)
		}
	}
	// Curved limit stop bumpers at ±Z on the base plate.
	for _, zSgn := range []float64{-1, 1} {
		mrswAddBox(mp.castIron, 0, baseY+0.08, zSgn*0.19, 0.16, 0.075, 0.044)
	}

	// Central horizontal pivot axle with cotter caps.
	mrswAddCylinder(mp.steel, mrswVec3{-0.115, pivotY, 0}, mrswVec3{0.115, pivotY, 0}, 0.022, 0.022, 12)
	for _, xSgn := range []float64{-1, 1} {
		mrswAddCylinder(mp.castIron, mrswVec3{xSgn * 0.105, pivotY, 0}, mrswVec3{xSgn * 0.125, pivotY, 0}, 0.030, 0.026, 10)
	}

	// Pivoting rusted forged-iron throw lever and heavy cast-iron counterweight ball.
	leverAng := -44.0 * math.Pi / 180.0
	if thrown {
		leverAng = 44.0 * math.Pi / 180.0
	}
	pivot := mrswVec3{0, pivotY, 0}
	leverDir := mrswVec3{0, math.Cos(leverAng), math.Sin(leverAng)}
	leverPerp := mrswVec3{0, -math.Sin(leverAng), math.Cos(leverAng)}

	// Central hub boss around the pivot.
	mrswAddCylinder(mp.castIron, mrswVec3{-0.048, pivotY, 0}, mrswVec3{0.048, pivotY, 0}, 0.046, 0.046, 14)

	// Main forged-iron throw lever bar extending 0.78m from the pivot.
	leverEnd := pivot.add(leverDir.scale(0.78))
	mrswAddCylinder(mp.steel, pivot, leverEnd, 0.020, 0.016, 12)
	// Ribbed wooden/iron handle grip at top of lever.
	gripBase := pivot.add(leverDir.scale(0.60))
	gripTip := pivot.add(leverDir.scale(0.79))
	mrswAddCylinder(mp.timber, gripBase, gripTip, 0.024, 0.023, 12)
	mrswAddCylinder(mp.hazardYellow, pivot.add(leverDir.scale(0.76)), pivot.add(leverDir.scale(0.81)), 0.025, 0.022, 12)

	// Heavy spherical cast-iron counterweight ball mounted on a stub counter-arm at 24 deg offset.
	ballAng := leverAng * 1.18
	ballDir := mrswVec3{0, math.Cos(ballAng), math.Sin(ballAng)}
	ballCenter := pivot.add(ballDir.scale(0.32))
	mrswAddCylinder(mp.steel, pivot, ballCenter, 0.022, 0.024, 12)
	mrswAddSphere(mp.castIron, ballCenter.x, ballCenter.y, ballCenter.z, 0.118, 0.118, 0.118, 14, 20)
	// Cast equatorial seam collar + high-vis hazard yellow safety band on the ball.
	mrswAddCylinder(mp.castIron,
		ballCenter.sub(ballDir.scale(0.018)),
		ballCenter.add(ballDir.scale(0.018)),
		0.123, 0.123, 20)
	mrswAddCylinder(mp.hazardYellow,
		ballCenter.sub(ballDir.scale(0.010)),
		ballCenter.add(ballDir.scale(0.010)),
		0.125, 0.125, 20)

	// Lower bell-crank & connecting throw rod extending to +X narrow-gauge switch points.
	throwStroke := 0.0
	if thrown {
		throwStroke = 0.075
	}
	rodY := baseY + 0.065
	mrswAddOrientedBox(mp.castIron, mrswVec3{0.08 + throwStroke*0.35, rodY + 0.03, 0}, mrswVec3{1, 0, 0}, mrswVec3{0, 1, 0}, mrswVec3{0, 0, 1}, 0.16, 0.034, 0.052)
	rodStart := mrswVec3{0.12 + throwStroke*0.5, rodY, 0}
	rodEnd := mrswVec3{0.64 + throwStroke, rodY, 0}
	mrswAddCylinder(mp.steel, rodStart, rodEnd, 0.015, 0.015, 10)
	mrswAddCylinder(mp.castIron, mrswVec3{0.31 + throwStroke*0.75, rodY, 0}, mrswVec3{0.42 + throwStroke*0.75, rodY, 0}, 0.024, 0.024, 8)
	mrswAddBox(mp.steel, rodEnd.x, rodY, 0, 0.042, 0.034, 0.048)

	// Compact geared indicator mast & mine warning beacon mounted on the -X flank of the stand.
	mastX := -0.22
	mastYaw := 0.0
	if thrown {
		mastYaw = math.Pi * 0.5
	}
	mrswAddCylinder(mp.castIron, mrswVec3{mastX, baseY + 0.036, 0}, mrswVec3{mastX, baseY + 0.11, 0}, 0.042, 0.032, 12)
	mrswAddCylinder(mp.steel, mrswVec3{mastX, baseY + 0.10, 0}, mrswVec3{mastX, 0.88, 0}, 0.016, 0.014, 12)
	mrswAddTargetVanes(mp, mastX, 0.68, 0, mastYaw, 0.62)
	// Compact caged mine beacon lantern atop the indicator mast.
	mrswAddOilSignalLamp(mp, mastX, 0.88, 0, mastYaw, 0.66)
	_ = leverPerp
}

// --- Style 3: Modern Industrial Electric Track-Point Actuator Machine Box ---

func mrswBuildMotor(mp *mrswParts, thrown bool, rng *mrswRNG) {
	tieH := 0.15
	tieW := 0.22
	tieLen := 1.36
	tieZ := 0.24

	// Twin precast concrete switch-tie bearers with steel channel mounting rails.
	for _, sgn := range []float64{-1, 1} {
		zc := sgn * tieZ
		mrswAddBox(mp.timber, 0, tieH*0.5, zc, tieLen, tieH, tieW)
		// Chamfered concrete top shoulder.
		mrswAddBox(mp.timber, 0, tieH+0.008, zc, tieLen-0.04, 0.016, tieW-0.03)
		// Galvanized steel mounting rail bolted to top of each concrete tie.
		mrswAddBox(mp.steel, -0.02, tieH+0.028, zc, 0.96, 0.024, 0.11)
		for _, bx := range []float64{-0.44, -0.18, 0.18, 0.40} {
			mrswAddHexBolt(mp.steel, bx, tieH+0.040, zc, 0.015, 0.022, rng.float64()*math.Pi)
		}
	}

	// Main cast-steel point-machine actuator box housing.
	boxBaseY := tieH + 0.040
	boxH := 0.34
	boxW := 0.66
	boxD := 0.62
	boxCX := 0.02
	// Dark cast-steel lower chassis tub.
	mrswAddBox(mp.castIron, boxCX, boxBaseY+0.07, 0, boxW, 0.14, boxD)
	// Hazard yellow upper protective shell / inspection hood.
	mrswAddBox(mp.hazardYellow, boxCX, boxBaseY+0.22, 0, boxW-0.02, 0.17, boxD-0.02)
	// Beveled top inspection lid with reinforcement ribs.
	mrswAddBox(mp.hazardYellow, boxCX, boxBaseY+boxH-0.015, 0, boxW-0.08, 0.034, boxD-0.08)
	for _, rx := range []float64{-0.18, 0.0, 0.18} {
		mrswAddBox(mp.castIron, boxCX+rx, boxBaseY+boxH+0.006, 0, 0.032, 0.016, boxD-0.12)
	}

	// Bold yellow-and-black hazard bumper bars along the front (+Z) and back (-Z) faces.
	for _, zSgn := range []float64{-1, 1} {
		zf := zSgn * (boxD*0.5 + 0.006)
		for i := -2; i <= 2; i++ {
			sx := boxCX + float64(i)*0.115
			sm := mp.castIron
			if i%2 == 0 {
				sm = mp.hazardYellow
			}
			mrswAddBox(sm, sx, boxBaseY+0.135, zf, 0.068, 0.072, 0.016)
		}
		// Hinged lid latches on front/rear sides.
		for _, lx := range []float64{-0.20, 0.20} {
			mrswAddBox(mp.steel, boxCX+lx, boxBaseY+0.29, zf+zSgn*0.008, 0.036, 0.052, 0.020)
		}
	}

	// Electric drive motor cylinder protruding from the -Z face with cooling fins.
	motorZ0 := -boxD * 0.5
	motorZ1 := motorZ0 - 0.24
	motorY := boxBaseY + 0.16
	mrswAddCylinder(mp.castIron, mrswVec3{boxCX - 0.10, motorY, motorZ0}, mrswVec3{boxCX - 0.10, motorY, motorZ1}, 0.105, 0.102, 18)
	mrswAddCylinder(mp.castIron, mrswVec3{boxCX - 0.10, motorY, motorZ1}, mrswVec3{boxCX - 0.10, motorY, motorZ1 - 0.035}, 0.095, 0.068, 18)
	for i := 0; i < 6; i++ {
		fz := motorZ0 - 0.04 - float64(i)*0.034
		mrswAddCylinder(mp.steel, mrswVec3{boxCX - 0.10, motorY, fz}, mrswVec3{boxCX - 0.10, motorY, fz - 0.010}, 0.116, 0.116, 18)
	}
	// Armored power/telemetry conduit gland and curved cable stub entering the -Z junction box.
	mrswAddBox(mp.castIron, boxCX+0.16, motorY, motorZ0-0.045, 0.11, 0.11, 0.09)
	cablePts := []mrswVec3{
		{boxCX + 0.16, motorY - 0.05, motorZ0 - 0.06},
		{boxCX + 0.18, motorY - 0.14, motorZ0 - 0.10},
		{boxCX + 0.22, boxBaseY - 0.02, motorZ0 - 0.14},
		{boxCX + 0.28, 0.03, motorZ0 - 0.18},
	}
	mrswAddCurvedTube(mp.steel, cablePts, []float64{0.022, 0.020, 0.020, 0.020}, 10, true)

	// Manual hand-crank socket boss & manual selector toggle lever on the +Z face.
	crankZ := boxD * 0.5
	crankY := boxBaseY + 0.21
	mrswAddCylinder(mp.castIron, mrswVec3{boxCX - 0.11, crankY, crankZ}, mrswVec3{boxCX - 0.11, crankY, crankZ + 0.055}, 0.062, 0.056, 16)
	mrswAddCylinder(mp.steel, mrswVec3{boxCX - 0.11, crankY, crankZ + 0.045}, mrswVec3{boxCX - 0.11, crankY, crankZ + 0.068}, 0.034, 0.034, 12)
	// Square manual crank drive shaft inside the collar.
	mrswAddBox(mp.steel, boxCX-0.11, crankY, crankZ+0.066, 0.026, 0.026, 0.028)

	// Manual/local throw selector lever posed at -32 deg (normal) or +32 deg (thrown).
	selAng := -32.0 * math.Pi / 180.0
	if thrown {
		selAng = 32.0 * math.Pi / 180.0
	}
	selPivot := mrswVec3{boxCX + 0.14, crankY, crankZ + 0.02}
	mrswAddCylinder(mp.castIron, mrswVec3{selPivot.x, selPivot.y, crankZ}, mrswVec3{selPivot.x, selPivot.y, crankZ + 0.038}, 0.038, 0.034, 12)
	selDir := mrswVec3{math.Sin(selAng), math.Cos(selAng), 0.15}.norm()
	selEnd := selPivot.add(selDir.scale(0.16))
	mrswAddCylinder(mp.steel, selPivot, selEnd, 0.011, 0.010, 10)
	mrswAddSphere(mp.hazardYellow, selEnd.x, selEnd.y, selEnd.z, 0.022, 0.022, 0.022, 10, 12)

	// Dual heavy steel drive/lock linkage rods emerging from rubber accordion boots on +X.
	throwStroke := 0.0
	if thrown {
		throwStroke = 0.08
	}
	rodX0 := boxCX + boxW*0.5
	rodY := boxBaseY + 0.12
	for _, zOff := range []float64{-0.12, 0.12} {
		// Accordion dust boot bellows.
		for k := 0; k < 3; k++ {
			bx0 := rodX0 + float64(k)*0.026
			mrswAddCylinder(mp.castIron, mrswVec3{bx0, rodY, zOff}, mrswVec3{bx0 + 0.024, rodY, zOff}, 0.038, 0.028, 12)
		}
		// Steel linkage rod stroking along +X.
		rodEndX := rodX0 + 0.46 + throwStroke
		mrswAddCylinder(mp.steel, mrswVec3{rodX0 + 0.07, rodY, zOff}, mrswVec3{rodEndX, rodY, zOff}, 0.018, 0.018, 12)
		mrswAddBox(mp.castIron, rodEndX, rodY, zOff, 0.052, 0.044, 0.054)
		mrswAddHexBolt(mp.steel, rodEndX, rodY+0.022, zOff, 0.012, 0.018, rng.float64()*math.Pi)
	}

	// Trackside dwarf green/red LED signal lamp pedestal bolted on the -X end of the front tie.
	sigX := -0.50
	sigZ := tieZ
	sigBaseY := tieH + 0.016
	mrswAddBox(mp.castIron, sigX, sigBaseY+0.018, sigZ, 0.20, 0.036, 0.20)
	mrswAddCylinder(mp.steel, mrswVec3{sigX, sigBaseY + 0.036, sigZ}, mrswVec3{sigX, sigBaseY + 0.24, sigZ}, 0.038, 0.034, 14)

	// Twin-aspect hooded dwarf LED signal housing.
	headY := sigBaseY + 0.42
	mrswAddBox(mp.castIron, sigX, headY, sigZ, 0.19, 0.34, 0.17)
	// Signal border stripe on front face (+Z).
	mrswAddBox(mp.enamelWhite, sigX, headY, sigZ+0.087, 0.175, 0.325, 0.008)
	mrswAddBox(mp.castIron, sigX, headY, sigZ+0.091, 0.155, 0.305, 0.008)

	upperY := headY + 0.075
	lowerY := headY - 0.075
	upperLensSM := mp.lensActive
	lowerLensSM := mp.lensInactive
	if thrown {
		upperLensSM = mp.lensInactive
		lowerLensSM = mp.lensActive
	}
	for _, aspect := range []struct {
		y  float64
		sm *mrswSubmesh
	}{
		{upperY, upperLensSM},
		{lowerY, lowerLensSM},
	} {
		// Deep protective sun-visor hood around each LED aspect.
		mrswAddCylinder(mp.castIron,
			mrswVec3{sigX, aspect.y, sigZ + 0.090},
			mrswVec3{sigX, aspect.y, sigZ + 0.145},
			0.056, 0.052, 16)
		// Slightly recessed glowing or dark LED lens dome.
		mrswAddSphere(aspect.sm, sigX, aspect.y, sigZ+0.100, 0.044, 0.044, 0.020, 10, 16)
	}
}

// --- Shared Railroad Target Vanes & Oil Signal Lamp Assemblies ---

// mrswAddTargetVanes adds orthogonal red-and-white diamond and green-and-white banner enameled target vanes.
func mrswAddTargetVanes(mp *mrswParts, cx, cy, cz, yaw, scale float64) {
	axisX := mrswVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	axisY := mrswVec3{0, 1, 0}
	axisZ := mrswVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	center := mrswVec3{cx, cy, cz}

	// Central iron mounting hub collar.
	mrswAddCylinder(mp.castIron,
		mrswVec3{cx, cy - 0.055*scale, cz},
		mrswVec3{cx, cy + 0.055*scale, cz},
		0.032*scale, 0.032*scale, 12)

	// Mainline green-and-white enameled horizontal banner vane (faces +/-axisZ).
	mrswAddOrientedBox(mp.enamelGreen, center, axisX, axisY, axisZ, 0.42*scale, 0.16*scale, 0.012*scale)
	mrswAddOrientedBox(mp.enamelWhite, center, axisX, axisY, axisZ, 0.34*scale, 0.072*scale, 0.016*scale)
	mrswAddOrientedBox(mp.enamelGreen, center, axisX, axisY, axisZ, 0.22*scale, 0.038*scale, 0.020*scale)

	// Diverging red-and-white enameled diamond vane (orthogonal, faces +/-axisX).
	mrswAddDiamondVane(mp.enamelRed, center, axisX, axisY, axisZ, 0.175*scale, 0.175*scale, 0.012*scale)
	mrswAddDiamondVane(mp.enamelWhite, center, axisX, axisY, axisZ, 0.115*scale, 0.115*scale, 0.016*scale)
	mrswAddDiamondVane(mp.enamelRed, center, axisX, axisY, axisZ, 0.062*scale, 0.062*scale, 0.020*scale)
}

// mrswAddOilSignalLamp builds a 4-sided vintage railroad oil signal lamp with active/inactive bullseye lenses.
func mrswAddOilSignalLamp(mp *mrswParts, cx, baseY, cz, yaw, scale float64) {
	axisX := mrswVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	axisY := mrswVec3{0, 1, 0}
	axisZ := mrswVec3{math.Sin(yaw), 0, math.Cos(yaw)}

	// Base mounting socket & flared oil fount.
	mrswAddCylinder(mp.castIron,
		mrswVec3{cx, baseY, cz},
		mrswVec3{cx, baseY + 0.045*scale, cz},
		0.040*scale, 0.052*scale, 12)
	bodyH := 0.145 * scale
	bodyW := 0.125 * scale
	bodyCenter := mrswVec3{cx, baseY + 0.045*scale + bodyH*0.5, cz}
	mrswAddOrientedBox(mp.castIron, bodyCenter, axisX, axisY, axisZ, bodyW, bodyH, bodyW)

	// Ventilated conical chimney cap and top finial.
	capY := baseY + 0.045*scale + bodyH
	mrswAddCylinder(mp.castIron,
		mrswVec3{cx, capY, cz},
		mrswVec3{cx, capY + 0.055*scale, cz},
		0.088*scale, 0.036*scale, 14)
	mrswAddCylinder(mp.castIron,
		mrswVec3{cx, capY + 0.055*scale, cz},
		mrswVec3{cx, capY + 0.082*scale, cz},
		0.044*scale, 0.024*scale, 12)
	mrswAddSphere(mp.steel, cx, capY+0.095*scale, cz, 0.018*scale, 0.018*scale, 0.018*scale, 8, 12)

	// 4 bullseye lens bezels: world +/-Z facing lenses are active (glowing), +/-X are inactive.
	lensR := 0.040 * scale
	bezelR := 0.048 * scale
	halfW := bodyW * 0.5
	for _, sgn := range []float64{-1, 1} {
		// Active lenses facing world +/-Z.
		zDir := mrswVec3{0, 0, sgn}
		p0 := bodyCenter.add(zDir.scale(halfW))
		p1 := bodyCenter.add(zDir.scale(halfW + 0.018*scale))
		mrswAddCylinder(mp.castIron, p0, p1, bezelR, bezelR*0.92, 14)
		lensPos := bodyCenter.add(zDir.scale(halfW + 0.014*scale))
		mrswAddSphere(mp.lensActive, lensPos.x, lensPos.y, lensPos.z, lensR, lensR, lensR*0.48, 8, 14)

		// Orthogonal side lenses facing world +/-X.
		xDir := mrswVec3{sgn, 0, 0}
		q0 := bodyCenter.add(xDir.scale(halfW))
		q1 := bodyCenter.add(xDir.scale(halfW + 0.018*scale))
		mrswAddCylinder(mp.castIron, q0, q1, bezelR, bezelR*0.92, 14)
		sidePos := bodyCenter.add(xDir.scale(halfW + 0.014*scale))
		mrswAddSphere(mp.lensInactive, sidePos.x, sidePos.y, sidePos.z, lensR*0.48, lensR, lensR, 8, 14)
	}
}

// --- Geometry Primitives ---

type mrswVec3 struct {
	x, y, z float64
}

func (v mrswVec3) add(o mrswVec3) mrswVec3 { return mrswVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrswVec3) sub(o mrswVec3) mrswVec3 { return mrswVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrswVec3) scale(s float64) mrswVec3 {
	return mrswVec3{v.x * s, v.y * s, v.z * s}
}
func (v mrswVec3) dot(o mrswVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrswVec3) cross(o mrswVec3) mrswVec3 {
	return mrswVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrswVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrswVec3) norm() mrswVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrswVec3{0, 1, 0}
	}
	return mrswVec3{v.x / l, v.y / l, v.z / l}
}

func (sm *mrswSubmesh) addVert(pos, norm mrswVec3, u, v float64) uint32 {
	n := norm.norm()
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mrswSubmesh) addQuad(p0, p1, p2, p3, norm mrswVec3) {
	i0 := sm.addVert(p0, norm, 0, 0)
	i1 := sm.addVert(p1, norm, 1, 0)
	i2 := sm.addVert(p2, norm, 1, 1)
	i3 := sm.addVert(p3, norm, 0, 1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func mrswAddBox(sm *mrswSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mrswAddOrientedBox(sm, mrswVec3{cx, cy, cz}, mrswVec3{1, 0, 0}, mrswVec3{0, 1, 0}, mrswVec3{0, 0, 1}, sx, sy, sz)
}

func mrswAddOrientedBox(sm *mrswSubmesh, center, ax, ay, az mrswVec3, sx, sy, sz float64) {
	hx := ax.norm().scale(sx * 0.5)
	hy := ay.norm().scale(sy * 0.5)
	hz := az.norm().scale(sz * 0.5)
	nx, ny, nz := ax.norm(), ay.norm(), az.norm()

	c := func(dx, dy, dz float64) mrswVec3 {
		return center.add(hx.scale(dx)).add(hy.scale(dy)).add(hz.scale(dz))
	}

	// +Z face
	sm.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), nz)
	// -Z face
	sm.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), nz.scale(-1))
	// +X face
	sm.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), nx)
	// -X face
	sm.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), nx.scale(-1))
	// +Y face
	sm.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), ny)
	// -Y face
	sm.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), ny.scale(-1))
}

func mrswAddDiamondVane(sm *mrswSubmesh, center, normalDir, upDir, sideDir mrswVec3, halfW, halfH, thickness float64) {
	n := normalDir.norm()
	u := upDir.norm()
	s := sideDir.norm()
	ht := thickness * 0.5

	pts := [4]mrswVec3{
		center.add(u.scale(halfH)),
		center.add(s.scale(halfW)),
		center.sub(u.scale(halfH)),
		center.sub(s.scale(halfW)),
	}
	front := [4]mrswVec3{}
	back := [4]mrswVec3{}
	for i := 0; i < 4; i++ {
		front[i] = pts[i].add(n.scale(ht))
		back[i] = pts[i].sub(n.scale(ht))
	}
	// Front face (+n)
	sm.addQuad(front[0], front[1], front[2], front[3], n)
	// Back face (-n)
	sm.addQuad(back[0], back[3], back[2], back[1], n.scale(-1))
	// 4 perimeter edges
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		edge := pts[j].sub(pts[i])
		en := edge.cross(n).norm()
		sm.addQuad(front[i], back[i], back[j], front[j], en)
	}
}

func mrswAddHexBolt(sm *mrswSubmesh, x, baseY, z, radius, height, yaw float64) {
	p0 := mrswVec3{x, baseY, z}
	p1 := mrswVec3{x, baseY + height, z}
	ax := mrswVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	mrswAddCylinderWithBasis(sm, p0, p1, radius, radius, 6, ax)
}

func mrswAddCylinder(sm *mrswSubmesh, p0, p1 mrswVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	if axis.len() < 1e-9 {
		return
	}
	dir := axis.norm()
	ref := mrswVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mrswVec3{1, 0, 0}
	}
	uAxis := dir.cross(ref).norm()
	mrswAddCylinderWithBasis(sm, p0, p1, r0, r1, segs, uAxis)
}

func mrswAddCylinderWithBasis(sm *mrswSubmesh, p0, p1 mrswVec3, r0, r1 float64, segs int, uAxis mrswVec3) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-9 {
		return
	}
	dir := axis.norm()
	u := uAxis.sub(dir.scale(uAxis.dot(dir))).norm()
	v := dir.cross(u).norm()

	dr := r0 - r1
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		sideNorm := radial.scale(h).add(dir.scale(dr)).norm()
		sm.addVert(p0.add(radial.scale(r0)), sideNorm, frac, 0)
		sm.addVert(p1.add(radial.scale(r1)), sideNorm, frac, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		sm.indices = append(sm.indices, a, c, d, a, d, b)
	}

	// Bottom cap (-dir)
	if r0 > 1e-7 {
		centerIdx := sm.addVert(p0, dir.scale(-1), 0.5, 0.5)
		ringBase := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			sm.addVert(p0.add(radial.scale(r0)), dir.scale(-1), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, centerIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	// Top cap (+dir)
	if r1 > 1e-7 {
		centerIdx := sm.addVert(p1, dir, 0.5, 0.5)
		ringBase := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			sm.addVert(p1.add(radial.scale(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, centerIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func mrswAddSphere(sm *mrswSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 6 {
		latSegs = 6
	}
	if lonSegs < 8 {
		lonSegs = 8
	}
	base := uint32(len(sm.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pos := mrswVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			norm := mrswVec3{nx / rx, ny / ry, nz / rz}.norm()
			sm.addVert(pos, norm, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			if i > 0 {
				sm.indices = append(sm.indices, a, d, b)
			}
			if i < latSegs-1 {
				sm.indices = append(sm.indices, d, c, b)
			}
		}
	}
}

func mrswAddCurvedTube(sm *mrswSubmesh, pts []mrswVec3, radii []float64, segs int, capEnds bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	if segs < 6 {
		segs = 6
	}
	tangents := make([]mrswVec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == n-1:
			tangents[i] = pts[n-1].sub(pts[n-2]).norm()
		default:
			tangents[i] = pts[i+1].sub(pts[i-1]).norm()
		}
	}

	// Parallel-transport frame along the polyline.
	ref := mrswVec3{1, 0, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.9 {
		ref = mrswVec3{0, 1, 0}
	}
	uAxis := tangents[0].cross(ref).norm()
	vAxis := tangents[0].cross(uAxis).norm()

	base := uint32(len(sm.positions))
	stride := uint32(segs + 1)
	for i := 0; i < n; i++ {
		if i > 0 {
			t := tangents[i]
			uAxis = uAxis.sub(t.scale(uAxis.dot(t))).norm()
			vAxis = t.cross(uAxis).norm()
		}
		vCoord := float64(i) / float64(n-1)
		r := radii[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			sm.addVert(pts[i].add(radial.scale(r)), radial, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}
	if capEnds {
		// Start cap
		startN := tangents[0].scale(-1)
		c0 := sm.addVert(pts[0], startN, 0.5, 0.5)
		rb0 := uint32(len(sm.positions))
		ref0 := mrswVec3{1, 0, 0}
		if math.Abs(tangents[0].dot(ref0)) > 0.9 {
			ref0 = mrswVec3{0, 1, 0}
		}
		u0 := tangents[0].cross(ref0).norm()
		v0 := tangents[0].cross(u0).norm()
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u0.scale(ca).add(v0.scale(sa))
			sm.addVert(pts[0].add(radial.scale(radii[0])), startN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sm.indices = append(sm.indices, c0, rb0+uint32(j+1), rb0+uint32(j))
		}

		// End cap
		endN := tangents[n-1]
		c1 := sm.addVert(pts[n-1], endN, 0.5, 0.5)
		rb1 := uint32(len(sm.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := uAxis.scale(ca).add(vAxis.scale(sa))
			sm.addVert(pts[n-1].add(radial.scale(radii[n-1])), endN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sm.indices = append(sm.indices, c1, rb1+uint32(j), rb1+uint32(j+1))
		}
	}
}

// --- Deterministic PRNG & Utility Helpers ---

type mrswRNG struct {
	state uint64
}

func mrswNewRNG(seed int64) *mrswRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrswRNG{state: s}
}

func (r *mrswRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrswRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mrswCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrswCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrswCleanZero(v[0]), mrswCleanZero(v[1]), mrswCleanZero(v[2])}
}

func mrswMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mrswSRGBToLinear(float64(r) / 255.0),
		mrswSRGBToLinear(float64(g) / 255.0),
		mrswSRGBToLinear(float64(b) / 255.0),
	}
}

func mrswSRGBToLinear(c float64) float64 {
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

func mrswWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshrailswitch-*.tmp")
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
