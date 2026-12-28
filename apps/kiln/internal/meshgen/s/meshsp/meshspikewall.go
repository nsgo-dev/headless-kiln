package meshsp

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mskwDefaultStyle  = "floor"
	mskwDefaultExtend = 1.0
	mskwDefaultSeed   = int64(1)
)

// meshspikewallCommand generates procedural dungeon retractable spike floor trap,
// crushing spiked corridor wall, and medieval palisade cheval-de-frise GLBs.
var MeshspikewallCommand = &clikit.Command{
	Name:    "meshspikewall",
	Summary: "Generate procedural dungeon spike floor trap, crushing spiked corridor wall, and medieval cheval-de-frise barricade GLBs",
	Define:  mskwDefine,
}

type mskwOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Extend float64
	Rows   int
	Cols   int
	Seed   int64
}

type mskwReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Extend    float64    `json:"extend"`
	Rows      int        `json:"rows"`
	Cols      int        `json:"cols"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mskwResult struct {
	clikit.Result
	mskwReport
}

func mskwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		extend  float64
		rows    int
		cols    int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mskwDefaultStyle, "spike trap or barrier `style`: floor, crusher, or barricade; kiln gen mesh barricade makes other cover to fight behind")
	fs.Float64Var(&width, "width", 0, "overall `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 uses style default)")
	fs.Float64Var(&extend, "extend", mskwDefaultExtend, "spike extension or deployment `factor` in [0, 1]")
	fs.IntVar(&rows, "rows", 0, "spike grid `rows` or stake tiers (0 uses style default)")
	fs.IntVar(&cols, "cols", 0, "spike grid `columns` or stakes per tier (0 uses style default)")
	fs.Int64Var(&seed, "seed", mskwDefaultSeed, "deterministic PRNG `seed` for masonry, spike, and ballast variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spikewall takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spikewall needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mskwValidStyle(style) {
			return clikit.Usagef("-style must be floor, crusher, or barricade, got %q", style)
		}

		var widthSet, depthSet, heightSet, rowsSet, colsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			case "rows":
				rowsSet = true
			case "cols":
				colsSet = true
			}
		})

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (widthSet && width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (depthSet && depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (heightSet && height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(extend) || math.IsInf(extend, 0) || extend < 0 || extend > 1 {
			return clikit.Usagef("-extend must be in [0, 1], got %v", extend)
		}
		if rows < 0 || (rowsSet && rows <= 0) || rows > 16 {
			return clikit.Usagef("-rows must be in [1, 16], got %d", rows)
		}
		if cols < 0 || (colsSet && cols <= 0) || cols > 24 {
			return clikit.Usagef("-cols must be in [1, 24], got %d", cols)
		}

		opts := mskwOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Extend: extend,
			Rows:   rows,
			Cols:   cols,
			Seed:   seed,
		}

		rep, err := mskwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspikewall"},
			mskwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, extend=%.2f, grid=%dx%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Extend, rep.Rows, rep.Cols, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mskwValidStyle(s string) bool {
	switch s {
	case "floor", "crusher", "barricade":
		return true
	default:
		return false
	}
}

func mskwDefaultsForStyle(style string) (width, depth, height float64, rows, cols int) {
	switch style {
	case "crusher":
		return 2.60, 1.80, 2.60, 4, 4
	case "barricade":
		return 3.00, 1.40, 1.60, 2, 7
	default: // "floor"
		return 2.40, 2.40, 0.36, 4, 4
	}
}

// ============================================================================
// Materials and submesh container
// ============================================================================

type mskwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mskwMatSet struct {
	stone   *mskwSubmesh
	iron    *mskwSubmesh
	steel   *mskwSubmesh
	oak     *mskwSubmesh
	bands   *mskwSubmesh
	ballast *mskwSubmesh
}

func mskwNewMatSet() *mskwMatSet {
	return &mskwMatSet{
		stone:   &mskwSubmesh{},
		iron:    &mskwSubmesh{},
		steel:   &mskwSubmesh{},
		oak:     &mskwSubmesh{},
		bands:   &mskwSubmesh{},
		ballast: &mskwSubmesh{},
	}
}

func (ms *mskwMatSet) all() []*mskwSubmesh {
	return []*mskwSubmesh{ms.stone, ms.iron, ms.steel, ms.oak, ms.bands, ms.ballast}
}

type mskwRNG struct {
	state uint64
}

func mskwNewRNG(seed int64, style string) *mskwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	for i := 0; i < len(style); i++ {
		s ^= uint64(style[i]) << uint((i%8)*8)
		s *= 0xbf58476d1ce4e5b9
	}
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mskwRNG{state: s}
}

func (r *mskwRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mskwRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mskwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ============================================================================
// Build & export pipeline
// ============================================================================

func mskwBuild(opts mskwOptions) (*scenemodel.Built, mskwReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mskwDefaultStyle
	}
	if !mskwValidStyle(style) {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: invalid style %q", style)
	}

	defW, defD, defH, defRows, defCols := mskwDefaultsForStyle(style)

	width := opts.Width
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: width must be >= 0, got %v", width)
	}
	if width == 0 {
		width = defW
	}

	depth := opts.Depth
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: depth must be >= 0, got %v", depth)
	}
	if depth == 0 {
		depth = defD
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: height must be >= 0, got %v", height)
	}
	if height == 0 {
		height = defH
	}

	extend := opts.Extend
	if math.IsNaN(extend) || math.IsInf(extend, 0) || extend < 0 || extend > 1 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: extend must be in [0, 1], got %v", extend)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = defRows
	}
	if rows < 1 || rows > 16 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: rows must be in [1, 16], got %d", rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = defCols
	}
	if cols < 1 || cols > 24 {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: cols must be in [1, 24], got %d", cols)
	}

	mats := mskwNewMatSet()
	rng := mskwNewRNG(opts.Seed, style)

	switch style {
	case "floor":
		mskwBuildFloor(mats, width, depth, height, extend, rows, cols, rng)
	case "crusher":
		mskwBuildCrusher(mats, width, depth, height, extend, rows, cols, rng)
	case "barricade":
		mskwBuildBarricade(mats, width, depth, height, extend, rows, cols, rng)
	}

	// Ground cleanly at y=0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	offY := float32(minY)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].Y -= offY
		}
	}

	type mskwMatDef struct {
		sub *mskwSubmesh
		mat scenemodel.Material
	}
	matDefs := []mskwMatDef{
		{
			sub: mats.stone,
			mat: scenemodel.Material{
				Name:      "dungeon_stone",
				BaseColor: math3d.Vec4{X: 0.34, Y: 0.33, Z: 0.31, W: 1.0},
				Metallic:  0.04,
				Roughness: 0.86,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "forged_iron",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Metallic:  0.85,
				Roughness: 0.48,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "honed_steel",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.75, W: 1.0},
				Metallic:  0.93,
				Roughness: 0.22,
			},
		},
		{
			sub: mats.oak,
			mat: scenemodel.Material{
				Name:      "aged_oak",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.25, Z: 0.15, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.82,
			},
		},
		{
			sub: mats.bands,
			mat: scenemodel.Material{
				Name:      "iron_bands",
				BaseColor: math3d.Vec4{X: 0.23, Y: 0.21, Z: 0.20, W: 1.0},
				Metallic:  0.78,
				Roughness: 0.56,
			},
		},
		{
			sub: mats.ballast,
			mat: scenemodel.Material{
				Name:      "ballast_canvas",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.46, Z: 0.36, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.90,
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
	node := scene3d.NewNode("spikewall_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, mskwReport{}, fmt.Errorf("gen mesh spikewall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spikewall_" + style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spikewall_" + style,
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

	rep := mskwReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Extend:    extend,
		Rows:      rows,
		Cols:      cols,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mskwCleanVec3(bMin),
		BoundsMax: mskwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mskwWriteGLB(outPath string, opts mskwOptions) (mskwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mskwReport{}, errors.New("gen mesh spikewall: output path is required")
	}

	built, rep, err := mskwBuild(opts)
	if err != nil {
		return mskwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskwReport{}, fmt.Errorf("gen mesh spikewall: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskwReport{}, fmt.Errorf("gen mesh spikewall: mkdir: %w", err)
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mskwReport{}, fmt.Errorf("gen mesh spikewall: write glb: %w", err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// ============================================================================
// Style 1: floor — Dungeon Retractable Spike Floor Trap
// ============================================================================

func mskwBuildFloor(mats *mskwMatSet, w, d, h, extend float64, rows, cols int, rng *mskwRNG) {
	curbW := math.Min(w, d) * 0.11
	curbW = mskwClamp(curbW, 0.10, 0.30)
	innerW := math.Max(0.4, w-2*curbW)
	innerD := math.Max(0.4, d-2*curbW)
	bevel := math.Min(0.025, h*0.12)

	// Sub-floor mechanical iron pit bed.
	pitBedH := h * 0.24
	mats.iron.addBox(0, pitBedH*0.5, 0, w-curbW*0.4, pitBedH, d-curbW*0.4)

	// Outer carved stone curb frame divided into dressed ashlar blocks.
	mskwAddStoneBeamRow(mats.stone, -w*0.5+curbW*0.5, w*0.5-curbW*0.5, h*0.5, d*0.5-curbW*0.5, curbW, h, bevel, true, rng)
	mskwAddStoneBeamRow(mats.stone, -w*0.5+curbW*0.5, w*0.5-curbW*0.5, h*0.5, -d*0.5+curbW*0.5, curbW, h, bevel, true, rng)
	mskwAddStoneBeamRow(mats.stone, -d*0.5+curbW, d*0.5-curbW, h*0.5, -w*0.5+curbW*0.5, curbW, h, bevel, false, rng)
	mskwAddStoneBeamRow(mats.stone, -d*0.5+curbW, d*0.5-curbW, h*0.5, w*0.5-curbW*0.5, curbW, h, bevel, false, rng)

	// Four corner carved stone plinth blocks.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 - curbW*0.5)
			cz := sz * (d*0.5 - curbW*0.5)
			jh := rng.rangeF(-0.004, 0.004)
			mats.stone.addBeveledBox(cx, (h+jh)*0.5, cz, curbW*1.01, h+jh, curbW*1.01, bevel)
		}
	}

	// Inner pressure-plate stone slab (slightly recessed below curb top).
	plateTop := h - math.Min(0.018, h*0.06)
	plateThick := h * 0.56
	plateBot := plateTop - plateThick
	cellW := innerW / float64(cols)
	cellD := innerD / float64(rows)
	tileGap := 0.008
	tileBevel := math.Min(0.014, math.Min(cellW, cellD)*0.06)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cz := -innerD*0.5 + (float64(r)+0.5)*cellD
			jh := rng.rangeF(-0.003, 0.003)
			mats.stone.addBeveledBox(cx, plateBot+(plateThick+jh)*0.5, cz,
				math.Max(0.05, cellW-tileGap), plateThick+jh, math.Max(0.05, cellD-tileGap), tileBevel)
		}
	}

	// Pressure-plate recessed iron border trim rails.
	trimW := math.Min(0.045, curbW*0.26)
	trimH := math.Min(0.035, h*0.14)
	trimY := plateTop - trimH*0.25
	mats.bands.addBox(0, trimY, innerD*0.5+trimW*0.35, innerW+trimW*1.4, trimH, trimW)
	mats.bands.addBox(0, trimY, -innerD*0.5-trimW*0.35, innerW+trimW*1.4, trimH, trimW)
	mats.bands.addBox(innerW*0.5+trimW*0.35, trimY, 0, trimW, trimH, innerD)
	mats.bands.addBox(-innerW*0.5-trimW*0.35, trimY, 0, trimW, trimH, innerD)

	// Corner L-bracket pressure-plate gussets, mechanical latch bolts, and trip pins.
	gussetLen := math.Min(curbW*0.95, 0.24)
	gussetThick := 0.022
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			gx := sx * (innerW*0.5 + curbW*0.28)
			gz := sz * (innerD*0.5 + curbW*0.28)
			mats.iron.addBeveledBox(gx, h+gussetThick*0.35, gz, gussetLen, gussetThick, gussetLen, 0.004)

			// Raised hexagonal mechanical latch bolt + honed steel trip pin.
			bx := sx * (innerW*0.5 + curbW*0.18)
			bz := sz * (innerD*0.5 + curbW*0.18)
			mats.steel.addCylinder(bx, h+gussetThick*0.7, bz, 0.026, 0.024, 0.022, 6, true, true)
			mats.iron.addTorus(bx, h+gussetThick*0.72, bz, 0.032, 0.007, 12, 6, "y")

			// Corner spring-loaded trip latch arm pointing inward over the pressure plate seam.
			lx := sx * (innerW*0.5 - 0.02)
			lz := sz * (innerD*0.5 - 0.02)
			mats.bands.addBox(lx, plateTop+0.012, lz, 0.065, 0.018, 0.065)
			mats.steel.addCylinder(lx, plateTop+0.02, lz, 0.012, 0.010, 0.018, 8, true, true)
		}
	}

	// Side hinge knuckles along X edges.
	for _, sz := range []float64{-1, 1} {
		for _, frac := range []float64{-0.28, 0.28} {
			hx := frac * innerW
			hz := sz * (innerD*0.5 + trimW*0.55)
			mats.iron.addOrientedFrustum(hx-0.055, plateTop+0.008, hz, hx+0.055, plateTop+0.008, hz, 0.016, 0.016, 10, true, true)
		}
	}

	// Sub-frame actuator crossbars linking spike bases inside the pit.
	spikeBaseR := math.Min(cellW, cellD) * 0.145
	spikeBaseR = mskwClamp(spikeBaseR, 0.022, 0.068)
	collarR := spikeBaseR * 1.48
	collarTube := spikeBaseR * 0.26

	maxSpikeH := math.Max(0.45, math.Min(w, d)*0.31)
	minClearance := 0.02
	// At extend=0, tips sit flush with the recessed collar; at extend=1, full spike length thrusts out.
	spikeTravel := maxSpikeH - minClearance
	actuatorY := pitBedH + 0.03 + extend*math.Min(plateBot-pitBedH-0.04, 0.06)

	for r := 0; r < rows; r++ {
		cz := -innerD*0.5 + (float64(r)+0.5)*cellD
		mats.iron.addBox(0, actuatorY, cz, innerW*0.92, 0.028, 0.036)
	}
	for c := 0; c < cols; c++ {
		cx := -innerW*0.5 + (float64(c)+0.5)*cellW
		mats.iron.addBox(cx, actuatorY+0.024, 0, 0.036, 0.028, innerD*0.92)
	}

	// Recessed circular iron-rimmed spike holes and forged spikes.
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cz := -innerD*0.5 + (float64(r)+0.5)*cellD

			// Recessed circular iron collar rim + dark sleeve.
			mats.iron.addTorus(cx, plateTop+collarTube*0.55, cz, collarR, collarTube, 16, 8, "y")
			mats.bands.addCylinder(cx, plateTop-0.04, cz, collarR*0.92, collarR*0.92, 0.045, 16, false, false)

			// 4 perimeter rivets around each iron collar.
			rivetR := collarR + collarTube*0.85
			for k := 0; k < 4; k++ {
				ang := (float64(k)+0.5)*math.Pi*0.5 + 0.25
				rx := cx + math.Cos(ang)*rivetR
				rz := cz + math.Sin(ang)*rivetR
				mats.bands.addCylinder(rx, plateTop, rz, 0.008, 0.006, 0.012, 6, true, true)
			}

			// Forged iron lower shaft + honed steel tapered tip.
			tiltX := rng.rangeF(-0.022, 0.022)
			tiltZ := rng.rangeF(-0.022, 0.022)
			lenScale := rng.rangeF(0.94, 1.06)

			tipTopY := plateTop + minClearance + extend*spikeTravel*lenScale
			spikeLen := math.Max(0.14, tipTopY-plateBot)
			baseY := tipTopY - spikeLen
			if baseY < pitBedH {
				baseY = pitBedH
			}

			midY := baseY + (tipTopY-baseY)*0.56
			midX := cx + tiltX*(midY-plateTop)
			midZ := cz + tiltZ*(midY-plateTop)
			tipX := cx + tiltX*(tipTopY-plateTop)
			tipZ := cz + tiltZ*(tipTopY-plateTop)

			// Forged-iron octagonal lower shaft.
			mats.iron.addOrientedFrustum(cx, baseY, cz, midX, midY, midZ, spikeBaseR, spikeBaseR*0.64, 8, true, true)
			// Forged iron mid-collar ring.
			if midY > plateTop+0.02 {
				mats.bands.addTorus(midX, midY, midZ, spikeBaseR*0.66, spikeBaseR*0.14, 10, 6, "y")
			}
			// Honed steel 4-sided pyramidal/diamond tapered blade tip.
			mats.steel.addOrientedFrustum(midX, midY, midZ, tipX, tipTopY, tipZ, spikeBaseR*0.62, 0.003, 4, true, true)
		}
	}
}

// ============================================================================
// Style 2: crusher — Crushing Spiked Corridor Wall with Twin Pistons & Tracks
// ============================================================================

func mskwBuildCrusher(mats *mskwMatSet, w, d, h, extend float64, rows, cols int, rng *mskwRNG) {
	// Track & piston assembly runs along Z; crushing face points toward +Z.
	slabThick := math.Min(d*0.28, 0.46)
	slabThick = math.Max(0.24, slabThick)
	anchorThick := math.Min(d*0.12, 0.22)
	trackLen := math.Max(d, slabThick+anchorThick+0.60)
	trackH := math.Min(0.14, h*0.06)

	// Rear anchor bulkhead at z = -trackLen*0.5.
	anchorZ := -trackLen*0.5 + anchorThick*0.5
	// Slab travels forward along the track as extend moves from 0 to 1.
	travelMinZ := anchorZ + anchorThick*0.5 + slabThick*0.5 + trackLen*0.24
	travelMaxZ := trackLen*0.5 - slabThick*0.5 - 0.14
	if travelMaxZ < travelMinZ+0.05 {
		travelMaxZ = travelMinZ + 0.05
	}
	slabCenterZ := travelMinZ + extend*(travelMaxZ-travelMinZ)
	slabFrontZ := slabCenterZ + slabThick*0.5
	slabBackZ := slabCenterZ - slabThick*0.5

	// 1. Twin heavy floor-mounted steel guide tracks + top overhead guide beams.
	trackOffsetX := w * 0.34
	for _, sx := range []float64{-1, 1} {
		tx := sx * trackOffsetX
		// Floor I-beam rail: base flange, web, top running rail.
		mats.iron.addBox(tx, trackH*0.18, 0, 0.24, trackH*0.36, trackLen)
		mats.iron.addBox(tx, trackH*0.56, 0, 0.09, trackH*0.44, trackLen)
		mats.steel.addBox(tx, trackH*0.88, 0, 0.14, trackH*0.24, trackLen)

		// Front and rear track end-stop bumpers.
		mats.bands.addBeveledBox(tx, trackH+0.05, trackLen*0.5-0.06, 0.22, 0.12, 0.12, 0.012)
		mats.bands.addBeveledBox(tx, trackH+0.05, -trackLen*0.5+0.06, 0.22, 0.12, 0.12, 0.012)

		// Bolted floor tie-plates along each track.
		tieCount := 5
		for i := 0; i < tieCount; i++ {
			tz := -trackLen*0.42 + float64(i)*(trackLen*0.84/float64(tieCount-1))
			mats.bands.addBox(tx, trackH*0.22, tz, 0.32, 0.026, 0.09)
			for _, bx := range []float64{-0.12, 0.12} {
				mats.steel.addCylinder(tx+bx, trackH*0.35, tz, 0.014, 0.014, 0.022, 6, true, true)
			}
		}

		// Upper guide rail beam bracing the top of the crushing wall.
		topRailY := h - 0.08
		mats.iron.addBox(tx, topRailY, -trackLen*0.12, 0.13, 0.12, trackLen*0.76)
		mats.steel.addBox(tx, topRailY-0.065, -trackLen*0.12, 0.08, 0.03, trackLen*0.76)
	}

	// Floor cross-ties linking the twin tracks.
	for _, zf := range []float64{-0.42, 0.0, 0.42} {
		mats.iron.addBox(0, trackH*0.22, zf*trackLen, trackOffsetX*2.0, trackH*0.34, 0.10)
	}

	// 2. Rear cast-iron anchor bulkhead with vertical stanchions.
	mats.iron.addBeveledBox(0, trackH+(h-trackH)*0.5, anchorZ, w*0.92, h-trackH, anchorThick, 0.025)
	for _, sx := range []float64{-1, 1} {
		mats.bands.addBox(sx*trackOffsetX, trackH+(h-trackH)*0.5, anchorZ+anchorThick*0.45, 0.18, h-trackH, 0.08)
	}

	// 3. Massive vertical carved stone crushing slab with iron armor frame.
	slabBotY := trackH + 0.02
	slabH := h - slabBotY - 0.04
	frameW := math.Min(w, slabH) * 0.08
	frameW = mskwClamp(frameW, 0.08, 0.22)
	innerW := math.Max(0.4, w-2*frameW)
	innerH := math.Max(0.4, slabH-2*frameW)

	// Core stone monolith backing.
	mats.stone.addBeveledBox(0, slabBotY+slabH*0.5, slabCenterZ, w-frameW*0.4, slabH-frameW*0.4, slabThick*0.86, 0.02)

	// Carved ashlar stone block grid on the +Z crushing face.
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)
	blockDepth := slabThick * 0.24
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			bx := -innerW*0.5 + (float64(c)+0.5)*cellW
			by := slabBotY + frameW + (float64(r)+0.5)*cellH
			jz := rng.rangeF(-0.008, 0.008)
			mats.stone.addBeveledBox(bx, by, slabFrontZ-blockDepth*0.45+jz,
				math.Max(0.05, cellW-0.012), math.Max(0.05, cellH-0.012), blockDepth, 0.016)
		}
	}

	// Heavy forged-iron perimeter armor frame & corner gussets around the slab.
	mats.iron.addBeveledBox(0, slabBotY+frameW*0.5, slabCenterZ, w, frameW, slabThick*1.04, 0.014)
	mats.iron.addBeveledBox(0, slabBotY+slabH-frameW*0.5, slabCenterZ, w, frameW, slabThick*1.04, 0.014)
	mats.iron.addBeveledBox(-w*0.5+frameW*0.5, slabBotY+slabH*0.5, slabCenterZ, frameW, slabH, slabThick*1.04, 0.014)
	mats.iron.addBeveledBox(w*0.5-frameW*0.5, slabBotY+slabH*0.5, slabCenterZ, frameW, slabH, slabThick*1.04, 0.014)

	// Iron skid shoes engaging bottom and top steel guide rails.
	for _, sx := range []float64{-1, 1} {
		tx := sx * trackOffsetX
		mats.bands.addBeveledBox(tx, trackH+0.04, slabCenterZ, 0.24, 0.09, slabThick*1.28, 0.01)
		mats.bands.addBeveledBox(tx, slabBotY+slabH-0.02, slabCenterZ, 0.20, 0.10, slabThick*1.24, 0.01)
	}

	// Corner armor rivets on the crushing face.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			rx := sx * (w*0.5 - frameW*0.5)
			ry := slabBotY + slabH*0.5 + sy*(slabH*0.5-frameW*0.5)
			mats.bands.addBox(rx, ry, slabFrontZ+0.014, frameW*1.15, frameW*1.15, 0.032)
			mats.steel.addOrientedFrustum(rx, ry, slabFrontZ+0.025, rx, ry, slabFrontZ+0.055, 0.028, 0.022, 6, true, true)
		}
	}

	// 4. Forward-facing (+Z) recessed iron-rimmed spike sockets & forged spikes.
	spikeBaseR := math.Min(cellW, cellH) * 0.15
	spikeBaseR = mskwClamp(spikeBaseR, 0.024, 0.072)
	collarR := spikeBaseR * 1.48
	collarTube := spikeBaseR * 0.25
	maxSpikeLen := math.Max(0.38, math.Min(w, slabH)*0.22)

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := slabBotY + frameW + (float64(r)+0.5)*cellH

			// Iron collar ring around each spike socket on the +Z face.
			mats.iron.addTorus(cx, cy, slabFrontZ+collarTube*0.4, collarR, collarTube, 14, 7, "z")

			// Forged iron base shaft + honed steel tapered spike tip along +Z.
			tiltX := rng.rangeF(-0.018, 0.018)
			tiltY := rng.rangeF(-0.018, 0.018)
			lenScale := rng.rangeF(0.93, 1.07)

			projLen := 0.06 + extend*maxSpikeLen*lenScale
			baseZ := slabFrontZ - 0.04
			midZ := slabFrontZ + projLen*0.48
			tipZ := slabFrontZ + projLen

			midX := cx + tiltX*(midZ-slabFrontZ)
			midY := cy + tiltY*(midZ-slabFrontZ)
			tipX := cx + tiltX*(tipZ-slabFrontZ)
			tipY := cy + tiltY*(tipZ-slabFrontZ)

			mats.iron.addOrientedFrustum(cx, cy, baseZ, midX, midY, midZ, spikeBaseR, spikeBaseR*0.62, 8, true, true)
			mats.steel.addOrientedFrustum(midX, midY, midZ, tipX, tipY, tipZ, spikeBaseR*0.60, 0.003, 4, true, true)
		}
	}

	// 5. Twin massive horizontal hydraulic / gear-screw pistons behind the slab.
	pistonX := w * 0.27
	pistonY := slabBotY + slabH*0.50
	barrelR := math.Min(w, slabH) * 0.072
	barrelR = mskwClamp(barrelR, 0.09, 0.22)
	rodR := barrelR * 0.56
	barrelStartZ := anchorZ + anchorThick*0.45
	barrelEndZ := barrelStartZ + math.Max(0.32, (slabBackZ-barrelStartZ)*0.62)

	for _, sx := range []float64{-1, 1} {
		px := sx * pistonX
		// Heavy rear mounting flange on anchor bulkhead.
		mats.bands.addOrientedFrustum(px, pistonY, barrelStartZ-0.02, px, pistonY, barrelStartZ+0.08, barrelR*1.45, barrelR*1.40, 14, true, true)
		// Main ribbed outer hydraulic cylinder barrel.
		mats.iron.addOrientedFrustum(px, pistonY, barrelStartZ+0.06, px, pistonY, barrelEndZ, barrelR, barrelR, 16, true, true)

		// Reinforcement iron rib bands along the barrel.
		for k := 0; k < 4; k++ {
			t := 0.18 + float64(k)*0.22
			rz := barrelStartZ + 0.06 + t*(barrelEndZ-barrelStartZ-0.06)
			mats.bands.addTorus(px, pistonY, rz, barrelR*1.04, barrelR*0.14, 16, 8, "z")
		}

		// Honed steel piston rod extending into slab rear clevis mount.
		mats.steel.addOrientedFrustum(px, pistonY, barrelEndZ-0.04, px, pistonY, slabBackZ+0.02, rodR, rodR, 14, true, true)

		// Helical/ringed screw threads on the exposed piston rod.
		exposedLen := slabBackZ - barrelEndZ
		threadCount := int(math.Max(3, exposedLen/0.065))
		for ti := 1; ti < threadCount; ti++ {
			tz := barrelEndZ + float64(ti)*(exposedLen/float64(threadCount))
			mats.iron.addTorus(px, pistonY, tz, rodR*1.06, rodR*0.11, 12, 6, "z")
		}

		// Rear clevis/flange mount bolted to the back of the crushing stone slab.
		mats.iron.addBeveledBox(px, pistonY, slabBackZ-0.04, barrelR*2.3, barrelR*2.3, 0.10, 0.015)

		// Toothed spur gear drive collar mounted on each piston barrel.
		gearZ := barrelStartZ + (barrelEndZ-barrelStartZ)*0.38
		mats.steel.addGearWheel(px, pistonY, gearZ, barrelR*1.58, barrelR*1.26, 0.09, 14, "z")
	}

	// Central horizontal drive shaft & meshing pinion gear connecting the twin pistons.
	gearZ := barrelStartZ + (barrelEndZ-barrelStartZ)*0.38
	mats.iron.addOrientedFrustum(-pistonX, pistonY, gearZ, pistonX, pistonY, gearZ, barrelR*0.26, barrelR*0.26, 12, true, true)
	mats.steel.addGearWheel(0, pistonY, gearZ, barrelR*0.95, barrelR*0.72, 0.11, 10, "z")

	// Diagonal iron cross-bracing between the twin piston barrels.
	midBarrelZ := (barrelStartZ + barrelEndZ) * 0.55
	mats.bands.addBox(0, pistonY, midBarrelZ, pistonX*2.0, barrelR*0.42, 0.08)
}

// ============================================================================
// Style 3: barricade — Medieval Palisade Cheval-de-Frise
// ============================================================================

func mskwBuildBarricade(mats *mskwMatSet, w, d, h, extend float64, rows, cols int, rng *mskwRNG) {
	// Main horizontal hewn oak spine beam running along X.
	beamY := h * 0.44
	beamR := math.Min(d, h) * 0.105
	beamR = mskwClamp(beamR, 0.08, 0.18)

	// Octagonal hewn oak central beam.
	mats.oak.addOrientedFrustum(-w*0.5, beamY, 0, w*0.5, beamY, 0, beamR, beamR, 8, true, true)

	// End iron cap bands around the spine beam ends.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (w*0.5 - 0.06)
		mats.bands.addOrientedFrustum(ex-0.05, beamY, 0, ex+0.05, beamY, 0, beamR*1.08, beamR*1.08, 8, true, true)
		mats.iron.addTorus(ex, beamY, 0, beamR*1.10, 0.016, 12, 6, "x")
	}

	// Sturdy A-frame oak trestle supports at ends (and center if wide).
	trestleXs := []float64{-w * 0.42, w * 0.42}
	if w >= 2.6 {
		trestleXs = []float64{-w * 0.43, 0, w * 0.43}
	}
	legR := beamR * 0.56
	legSpreadZ := d * 0.42
	for _, tx := range trestleXs {
		// Front and rear A-frame legs.
		mats.oak.addOrientedFrustum(tx, 0, legSpreadZ, tx, beamY+beamR*0.4, -legSpreadZ*0.18, legR, legR*0.86, 6, true, true)
		mats.oak.addOrientedFrustum(tx, 0, -legSpreadZ, tx, beamY+beamR*0.4, legSpreadZ*0.18, legR, legR*0.86, 6, true, true)
		// Horizontal bottom tie-bar between legs.
		mats.oak.addOrientedFrustum(tx, h*0.14, -legSpreadZ*0.72, tx, h*0.14, legSpreadZ*0.72, legR*0.65, legR*0.65, 6, true, true)
		// Iron lashing collar at the A-frame apex.
		mats.bands.addTorus(tx, beamY, 0, beamR*1.28, 0.022, 12, 6, "x")
	}

	// Crossed sharpened oak stakes lashed along the spine beam.
	// Extend controls projection length of the sharpened stakes and iron spear tips.
	usableW := math.Max(0.4, w*0.86)
	stakeR := beamR * 0.42
	stakeR = mskwClamp(stakeR, 0.032, 0.068)
	tipDeploy := 0.58 + 0.42*extend

	for c := 0; c < cols; c++ {
		var sx float64
		if cols == 1 {
			sx = 0
		} else {
			sx = -usableW*0.5 + float64(c)*(usableW/float64(cols-1))
		}
		sx += rng.rangeF(-0.025, 0.025)

		// Iron lashing strap binding the stake cluster to the spine beam.
		mats.bands.addTorus(sx, beamY, 0, beamR*1.12, 0.018, 12, 6, "x")

		for r := 0; r < rows; r++ {
			// Alternate crossed angles across rows to form the classic X cheval-de-frise silhouette.
			var zDir float64
			var elevDeg float64
			if rows == 1 {
				zDir = 1.0
				elevDeg = 38.0
			} else {
				frac := float64(r) / float64(rows-1)
				if r%2 == 0 {
					zDir = 1.0 // Forward-upward anti-cavalry thrust (+Z)
					elevDeg = 32.0 + frac*22.0
				} else {
					zDir = -1.0 // Counter-braced rear-upward stake (-Z)
					elevDeg = 36.0 + frac*18.0
				}
			}

			elevRad := (elevDeg + rng.rangeF(-4.0, 4.0)) * math.Pi / 180.0
			yawOffset := rng.rangeF(-0.07, 0.07)

			dirZ := zDir * math.Cos(elevRad)
			dirY := math.Sin(elevRad)
			dirX := math.Sin(yawOffset) * 0.25
			dirX, dirY, dirZ = mskwNormalize3(dirX, dirY, dirZ)

			// Grounded butt extends down-backward from the spine beam; sharpened tip thrusts up-forward.
			backLen := math.Min(beamY/math.Max(0.35, dirY), d*0.58)
			frontLen := (h * 0.78 * tipDeploy) * rng.rangeF(0.92, 1.08)

			x0 := sx - dirX*backLen
			y0 := math.Max(0, beamY-dirY*backLen)
			z0 := -dirZ * backLen

			// Split stake into hewn oak shaft, forged iron ferrule collar, and honed steel sharpened point.
			shaftEnd := frontLen * 0.72
			ferruleEnd := frontLen * 0.80

			xMid := sx + dirX*shaftEnd
			yMid := beamY + dirY*shaftEnd
			zMid := dirZ * shaftEnd

			xFer := sx + dirX*ferruleEnd
			yFer := beamY + dirY*ferruleEnd
			zFer := dirZ * ferruleEnd

			xTip := sx + dirX*frontLen
			yTip := beamY + dirY*frontLen
			zTip := dirZ * frontLen

			// Hewn oak stake shaft.
			mats.oak.addOrientedFrustum(x0, y0, z0, xMid, yMid, zMid, stakeR, stakeR*0.72, 6, true, true)
			// Forged iron socket ferrule collar.
			mats.iron.addOrientedFrustum(xMid, yMid, zMid, xFer, yFer, zFer, stakeR*0.78, stakeR*0.64, 6, true, true)
			// Honed steel sharpened spear-point tip.
			mats.steel.addOrientedFrustum(xFer, yFer, zFer, xTip, yTip, zTip, stakeR*0.62, 0.004, 4, true, true)

			// Riveted iron cross-band clamping stake to spine beam.
			bandX := sx + dirX*0.08
			bandY := beamY + dirY*0.08
			bandZ := dirZ * 0.08
			mats.bands.addOrientedFrustum(sx-dirX*0.06, beamY-dirY*0.06, -dirZ*0.06, bandX, bandY, bandZ, stakeR*1.18, stakeR*1.18, 6, true, true)
		}
	}

	// Sandbag & stone base ballast anchoring the cheval-de-frise along the ground.
	bagW := math.Min(0.46, usableW/math.Max(3, float64(cols))*1.15)
	bagH := math.Min(0.18, beamY*0.32)
	bagD := math.Min(0.28, d*0.24)
	bagCount := int(math.Max(4, math.Round(usableW/(bagW*0.92))))

	// Bottom row of sandbags along base center/rear.
	for i := 0; i < bagCount; i++ {
		bx := -usableW*0.46 + float64(i)*(usableW*0.92/math.Max(1, float64(bagCount-1)))
		bz := rng.rangeF(-0.08, 0.08)
		rot := rng.rangeF(-0.14, 0.14)
		mats.ballast.addSandbag(bx, bagH*0.46, bz, bagW, bagH, bagD, rot)
	}
	// Second staggered tier of sandbags stacked slightly behind.
	for i := 0; i < bagCount-1; i++ {
		bx := -usableW*0.40 + float64(i)*(usableW*0.80/math.Max(1, float64(bagCount-2)))
		bz := -bagD*0.35 + rng.rangeF(-0.04, 0.04)
		rot := rng.rangeF(-0.18, 0.18)
		mats.ballast.addSandbag(bx, bagH*1.25, bz, bagW*0.94, bagH*0.92, bagD*0.92, rot)
	}

	// Faceted dungeon ballast boulders wedged around the trestle feet.
	rockCount := int(math.Max(6, float64(cols)+2))
	for i := 0; i < rockCount; i++ {
		rx := rng.rangeF(-w*0.46, w*0.46)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		rz := side * rng.rangeF(bagD*0.55, d*0.38)
		radX := rng.rangeF(0.09, 0.18)
		radY := rng.rangeF(0.07, 0.14)
		radZ := rng.rangeF(0.09, 0.17)
		mats.stone.addBoulder(rx, radY*0.65, rz, radX, radY, radZ, rng)
	}
}

// ============================================================================
// Helper for dressed stone curb block rows
// ============================================================================

func mskwAddStoneBeamRow(m *mskwSubmesh, start, end, cy, fixedCoord, thick, height, bevel float64, alongX bool, rng *mskwRNG) {
	span := end - start
	if span <= 0.05 {
		return
	}
	segCount := int(math.Max(2, math.Round(span/0.48)))
	segLen := span / float64(segCount)
	gap := 0.008
	for i := 0; i < segCount; i++ {
		c := start + (float64(i)+0.5)*segLen
		jh := rng.rangeF(-0.004, 0.004)
		if alongX {
			m.addBeveledBox(c, cy+jh*0.5, fixedCoord, math.Max(0.04, segLen-gap), height+jh, thick, bevel)
		} else {
			m.addBeveledBox(fixedCoord, cy+jh*0.5, c, thick, height+jh, math.Max(0.04, segLen-gap), bevel)
		}
	}
}

// ============================================================================
// Procedural geometry primitives
// ============================================================================

func (m *mskwSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mskwNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mskwSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mskwSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mskwSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n     [3]float64
		verts [4][3]float64
		uvs   [4][2]float64
	}{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}}},
	}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			v := f.verts[i]
			idx[i] = m.addVertex(cx+v[0], cy+v[1], cz+v[2], f.n[0], f.n[1], f.n[2], f.uvs[i][0], f.uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mskwSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.25
	if bevel <= 1e-5 || maxB <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}
	// Core slab + top/bottom inset chamfered caps for crisp dungeon stone & iron edges.
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-bevel, hy-bevel, hz-bevel

	// 4 vertical wall bands between y=-iy and y=+iy.
	m.addBox(cx, cy, cz, sx, sy-2*bevel, sz)

	// Top beveled frustum (y = +iy to +hy).
	m.addFlatFrustum4(cx, cy+iy, cy+hy, cz, hx, hz, ix, iz, true)
	// Bottom beveled frustum (y = -hy to -iy).
	m.addFlatFrustum4(cx, cy-hy, cy-iy, cz, ix, iz, hx, hz, false)
}

func (m *mskwSubmesh) addFlatFrustum4(cx, y0, y1, cz, rx0, rz0, rx1, rz1 float64, capTop bool) {
	b := [4][2]float64{{-rx0, rz0}, {rx0, rz0}, {rx0, -rz0}, {-rx0, -rz0}}
	t := [4][2]float64{{-rx1, rz1}, {rx1, rz1}, {rx1, -rz1}, {-rx1, -rz1}}
	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		p0 := [3]float64{cx + b[i][0], y0, cz + b[i][1]}
		p1 := [3]float64{cx + b[ni][0], y0, cz + b[ni][1]}
		p2 := [3]float64{cx + t[ni][0], y1, cz + t[ni][1]}
		p3 := [3]float64{cx + t[i][0], y1, cz + t[i][1]}

		ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		vx, vy, vz := p3[0]-p0[0], p3[1]-p0[1], p3[2]-p0[2]
		nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx

		v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
		v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, 1, 0)
		v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, 1, 1)
		v3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}

	if capTop {
		v0 := m.addVertex(cx-rx1, y1, cz+rz1, 0, 1, 0, 0, 0)
		v1 := m.addVertex(cx+rx1, y1, cz+rz1, 0, 1, 0, 1, 0)
		v2 := m.addVertex(cx+rx1, y1, cz-rz1, 0, 1, 0, 1, 1)
		v3 := m.addVertex(cx-rx1, y1, cz-rz1, 0, 1, 0, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	} else {
		v0 := m.addVertex(cx-rx0, y0, cz-rz0, 0, -1, 0, 0, 0)
		v1 := m.addVertex(cx+rx0, y0, cz-rz0, 0, -1, 0, 1, 0)
		v2 := m.addVertex(cx+rx0, y0, cz+rz0, 0, -1, 0, 1, 1)
		v3 := m.addVertex(cx-rx0, y0, cz+rz0, 0, -1, 0, 0, 1)
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *mskwSubmesh) addCylinder(cx, cy0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	m.addOrientedFrustum(cx, cy0, cz, cx, cy0+height, cz, rBot, rTop, segs, capBot, capTop)
}

func (m *mskwSubmesh) addOrientedFrustum(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, a) around axis a.
	var refX, refY, refZ float64
	if math.Abs(ay) < 0.9 {
		refY = 1
	} else {
		refX = 1
	}
	ux, uy, uz := mskwCross(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mskwNormalize3(ux, uy, uz)
	vx, vy, vz := mskwCross(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mskwNormalize3(vx, vy, vz)

	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := uf * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa

		nx := rx + ax*slope
		ny := ry + ay*slope
		nz := rz + az*slope

		ring0[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, uf, 0)
		ring1[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, uf, length)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			capRing[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[next], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			capRing[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

func (m *mskwSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st
			switch axis {
			case "x":
				lx, ly, lz = ly, lz, lx
				nx, ny, nz = ny, nz, nx
			case "z":
				ly, lz = lz, ly
				ny, nz = nz, ny
			}
			grid[i][j] = m.addVertex(cx+lx, cy+ly, cz+lz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mskwSubmesh) addGearWheel(cx, cy, cz, outerR, rootR, thickness float64, teeth int, axis string) {
	if teeth < 6 {
		teeth = 6
	}
	halfT := thickness * 0.5
	// Central hub cylinder.
	switch axis {
	case "z":
		m.addOrientedFrustum(cx, cy, cz-halfT, cx, cy, cz+halfT, rootR, rootR, teeth*2, true, true)
	default:
		m.addOrientedFrustum(cx, cy-halfT, cz, cx, cy+halfT, cz, rootR, rootR, teeth*2, true, true)
	}

	// Radial gear teeth.
	toothH := math.Max(0.01, outerR-rootR)
	toothW := (2.0 * math.Pi * rootR / float64(teeth)) * 0.44
	for i := 0; i < teeth; i++ {
		ang := (float64(i) / float64(teeth)) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMid := rootR + toothH*0.42
		if axis == "z" {
			tx := cx + ca*rMid
			ty := cy + sa*rMid
			m.addOrientedBox(tx, ty, cz, toothH*1.12, toothW, thickness*0.86, 0, 0, ang)
		} else {
			tx := cx + ca*rMid
			tz := cz + sa*rMid
			m.addOrientedBox(tx, cy, tz, toothH*1.12, thickness*0.86, toothW, 0, -ang, 0)
		}
	}
}

func (m *mskwSubmesh) addOrientedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n     [3]float64
		verts [4][3]float64
		uvs   [4][2]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}},
	}
	for _, f := range faces {
		nx, ny, nz := mskwRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			vx, vy, vz := mskwRotateEuler(f.verts[i][0], f.verts[i][1], f.verts[i][2], rx, ry, rz)
			idx[i] = m.addVertex(cx+vx, cy+vy, cz+vz, nx, ny, nz, f.uvs[i][0], f.uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mskwSubmesh) addSandbag(cx, cy, cz, sx, sy, sz, rotY float64) {
	// Rounded pillow-shaped ellipsoid deformed slightly flatter on the bottom.
	latSegs := 6
	lonSegs := 10
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			// Slight pinched seam at ends along X.
			pinch := 1.0 - 0.16*ct*ct
			lx := ct * cp * hx
			ly := sp * hy * pinch
			if ly < 0 {
				ly *= 0.80 // Flatten bottom slightly where bag rests
			}
			lz := st * cp * hz * pinch

			nx := ct * cp / math.Max(0.05, hx)
			ny := sp / math.Max(0.05, hy)
			nz := st * cp / math.Max(0.05, hz)

			lx, ly, lz = mskwRotateEuler(lx, ly, lz, 0, rotY, 0)
			nx, ny, nz = mskwRotateEuler(nx, ny, nz, 0, rotY, 0)
			grid[i][j] = m.addVertex(cx+lx, cy+ly, cz+lz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mskwSubmesh) addBoulder(cx, cy, cz, rx, ry, rz float64, rng *mskwRNG) {
	latSegs := 4
	lonSegs := 7
	// Deterministic radial perturbation per vertex on the low-poly faceted rock.
	radii := make([][]float64, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		radii[i] = make([]float64, lonSegs)
		for j := 0; j < lonSegs; j++ {
			if i == 0 || i == latSegs {
				radii[i][j] = 0.90
			} else {
				radii[i][j] = rng.rangeF(0.76, 1.16)
			}
		}
	}

	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			scale := radii[i][j%lonSegs]

			lx := ct * cp * rx * scale
			ly := sp * ry * scale
			lz := st * cp * rz * scale
			grid[i][j] = m.addVertex(cx+lx, cy+ly, cz+lz, ct*cp, sp, st*cp, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// ============================================================================
// Math helpers
// ============================================================================

func mskwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mskwCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mskwRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mskwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mskwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}
