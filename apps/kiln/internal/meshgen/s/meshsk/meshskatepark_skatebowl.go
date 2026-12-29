package meshsk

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msktbStyleHalfpipe = "halfpipe"
	msktbStyleConcrete = "concrete"
	msktbStyleFunbox   = "funbox"

	msktbDefaultStyle  = msktbStyleHalfpipe
	msktbDefaultWidth  = 6.0
	msktbMinWidth      = 2.0
	msktbMaxWidth      = 24.0
	msktbDefaultDepth  = 10.0
	msktbMinDepth      = 3.0
	msktbMaxDepth      = 30.0
	msktbDefaultHeight = 2.4
	msktbMinHeight     = 0.6
	msktbMaxHeight     = 6.0
	msktbDefaultBoard  = true
	msktbDefaultSeed   = int64(1)
)

// msktbCommand builds the halfpipe, bowl and street-funbox styles of kiln gen mesh skatepark, the models kiln gen mesh skatebowl made before it was merged into skatepark.
var msktbCommand = &clikit.Command{
	Name:   "meshskatepark",
	Define: msktbDefine,
}

type msktbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Board  bool
	Seed   int64
}

type msktbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Board     bool       `json:"board"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msktbResult struct {
	clikit.Result
	msktbReport
}

func msktbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		board   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msktbDefaultStyle, "skatepark obstacle `style`: halfpipe, concrete, or funbox")
	fs.Float64Var(&width, "width", msktbDefaultWidth, "obstacle lateral `width` in meters (2 to 24)")
	fs.Float64Var(&depth, "depth", msktbDefaultDepth, "obstacle longitudinal `depth` in meters (3 to 30)")
	fs.Float64Var(&height, "height", msktbDefaultHeight, "ramp lip or structure `height` in meters (0.6 to 6)")
	fs.BoolVar(&board, "board", msktbDefaultBoard, "include a detailed skateboard resting on the deck or flat bottom")
	fs.Int64Var(&seed, "seed", msktbDefaultSeed, "deterministic PRNG `seed` for board placement and accent variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skatepark takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skatepark needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msktbValidStyle(style) {
			return clikit.Usagef("-style must be halfpipe, concrete, or funbox, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < msktbMinWidth || width > msktbMaxWidth {
			return clikit.Usagef("-width must be finite in [%.1f, %.1f], got %v", msktbMinWidth, msktbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msktbMinDepth || depth > msktbMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.1f, %.1f], got %v", msktbMinDepth, msktbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msktbMinHeight || height > msktbMaxHeight {
			return clikit.Usagef("-height must be finite in [%.1f, %.1f], got %v", msktbMinHeight, msktbMaxHeight, height)
		}

		opts := msktbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Board:  board,
			Seed:   seed,
		}

		rep, err := msktbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msktbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshskatepark"},
			msktbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, board=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Board, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msktbValidStyle(s string) bool {
	switch s {
	case msktbStyleHalfpipe, msktbStyleConcrete, msktbStyleFunbox:
		return true
	default:
		return false
	}
}

// msktbRNG is a deterministic xorshift64* PRNG for repeatable detail offsets.
type msktbRNG struct {
	state uint64
}

func msktbNewRNG(seed int64) *msktbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msktbRNG{state: s}
}

func (r *msktbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msktbRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msktbRNG) rangeF64(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

type msktbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msktbBuckets struct {
	surface   *msktbSubmesh
	structure *msktbSubmesh
	coping    *msktbSubmesh
	railing   *msktbSubmesh
	accent    *msktbSubmesh
	hardware  *msktbSubmesh
	deck      *msktbSubmesh
	griptape  *msktbSubmesh
	wheels    *msktbSubmesh
}

func msktbNewBuckets() *msktbBuckets {
	return &msktbBuckets{
		surface:   &msktbSubmesh{},
		structure: &msktbSubmesh{},
		coping:    &msktbSubmesh{},
		railing:   &msktbSubmesh{},
		accent:    &msktbSubmesh{},
		hardware:  &msktbSubmesh{},
		deck:      &msktbSubmesh{},
		griptape:  &msktbSubmesh{},
		wheels:    &msktbSubmesh{},
	}
}

func (b *msktbBuckets) all() []*msktbSubmesh {
	return []*msktbSubmesh{
		b.surface, b.structure, b.coping, b.railing, b.accent,
		b.hardware, b.deck, b.griptape, b.wheels,
	}
}

type msktbPalette struct {
	surfaceColor     [3]float64
	surfaceRoughness float32
	structColor      [3]float64
	structRoughness  float32
	copingColor      [3]float64
	copingRoughness  float32
	copingMetallic   float32
	railingColor     [3]float64
	railingRoughness float32
	railingMetallic  float32
	accentColor      [3]float64
	accentRoughness  float32
	accentMetallic   float32
	hardwareColor    [3]float64
	deckColor        [3]float64
	griptapeColor    [3]float64
	wheelsColor      [3]float64
}

func msktbPaletteFor(style string, rng *msktbRNG) msktbPalette {
	pal := msktbPalette{
		// Classic backyard / X-Games birch plywood & exposed pine framing.
		surfaceColor:     [3]float64{0.73, 0.59, 0.41},
		surfaceRoughness: 0.62,
		structColor:      [3]float64{0.52, 0.37, 0.22},
		structRoughness:  0.82,
		copingColor:      [3]float64{0.76, 0.78, 0.80},
		copingRoughness:  0.26,
		copingMetallic:   0.88,
		railingColor:     [3]float64{0.20, 0.23, 0.27},
		railingRoughness: 0.40,
		railingMetallic:  0.76,
		accentColor:      [3]float64{0.78, 0.20, 0.16},
		accentRoughness:  0.54,
		accentMetallic:   0.04,
		hardwareColor:    [3]float64{0.64, 0.66, 0.69},
		deckColor:        [3]float64{0.79, 0.62, 0.38},
		griptapeColor:    [3]float64{0.10, 0.10, 0.11},
		wheelsColor:      [3]float64{0.92, 0.84, 0.32},
	}

	switch style {
	case msktbStyleConcrete:
		// Smooth troweled grey skatepark concrete & glazed cobalt-blue ceramic pool tile.
		pal.surfaceColor = [3]float64{0.64, 0.65, 0.63}
		pal.surfaceRoughness = 0.56
		pal.structColor = [3]float64{0.46, 0.47, 0.45}
		pal.structRoughness = 0.84
		pal.railingColor = [3]float64{0.68, 0.71, 0.74}
		pal.railingRoughness = 0.32
		pal.railingMetallic = 0.84
		pal.accentColor = [3]float64{0.13, 0.36, 0.66}
		pal.accentRoughness = 0.18
		pal.accentMetallic = 0.05
		pal.wheelsColor = [3]float64{0.92, 0.34, 0.22}
	case msktbStyleFunbox:
		// Urban street-plaza concrete, dark waxed hubba ledge, painted steel square rail.
		pal.surfaceColor = [3]float64{0.58, 0.58, 0.56}
		pal.surfaceRoughness = 0.68
		pal.structColor = [3]float64{0.40, 0.41, 0.40}
		pal.structRoughness = 0.84
		pal.copingColor = [3]float64{0.70, 0.73, 0.76}
		pal.copingRoughness = 0.24
		pal.copingMetallic = 0.90
		pal.railingColor = [3]float64{0.82, 0.52, 0.14}
		pal.railingRoughness = 0.38
		pal.railingMetallic = 0.72
		pal.accentColor = [3]float64{0.22, 0.22, 0.23}
		pal.accentRoughness = 0.30
		pal.accentMetallic = 0.06
		pal.wheelsColor = [3]float64{0.24, 0.74, 0.68}
	}

	// Deterministic subtle urethane wheel tint from seed.
	t := rng.rangeF64(-0.04, 0.04)
	pal.wheelsColor[0] = msktbClamp(pal.wheelsColor[0]+t, 0.08, 0.96)
	pal.wheelsColor[1] = msktbClamp(pal.wheelsColor[1]-t*0.5, 0.08, 0.96)
	return pal
}

func msktbBuild(opts msktbOptions) (*scenemodel.Built, msktbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msktbDefaultStyle
	}
	if !msktbValidStyle(style) {
		return nil, msktbReport{}, fmt.Errorf("gen mesh skatepark: unsupported style %q", opts.Style)
	}
	width := opts.Width
	if width == 0 {
		width = msktbDefaultWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < msktbMinWidth || width > msktbMaxWidth {
		return nil, msktbReport{}, fmt.Errorf("gen mesh skatepark: invalid width %v", opts.Width)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = msktbDefaultDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msktbMinDepth || depth > msktbMaxDepth {
		return nil, msktbReport{}, fmt.Errorf("gen mesh skatepark: invalid depth %v", opts.Depth)
	}
	height := opts.Height
	if height == 0 {
		height = msktbDefaultHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < msktbMinHeight || height > msktbMaxHeight {
		return nil, msktbReport{}, fmt.Errorf("gen mesh skatepark: invalid height %v", opts.Height)
	}

	normOpts := msktbOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Board:  opts.Board,
		Seed:   opts.Seed,
	}

	rng := msktbNewRNG(normOpts.Seed)
	b := msktbNewBuckets()
	pal := msktbPaletteFor(normOpts.Style, rng)

	switch normOpts.Style {
	case msktbStyleHalfpipe:
		msktbBuildHalfpipe(b, normOpts, rng)
	case msktbStyleConcrete:
		msktbBuildConcreteBowl(b, normOpts, rng)
	case msktbStyleFunbox:
		msktbBuildFunbox(b, normOpts, rng)
	}

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	type msktbSlot struct {
		name      string
		sub       *msktbSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []msktbSlot{
		{name: "skatebowl_surface", sub: b.surface, color: pal.surfaceColor, roughness: pal.surfaceRoughness, metallic: 0.0},
		{name: "skatebowl_structure", sub: b.structure, color: pal.structColor, roughness: pal.structRoughness, metallic: 0.0},
		{name: "skatebowl_coping", sub: b.coping, color: pal.copingColor, roughness: pal.copingRoughness, metallic: pal.copingMetallic},
		{name: "skatebowl_railing", sub: b.railing, color: pal.railingColor, roughness: pal.railingRoughness, metallic: pal.railingMetallic},
		{name: "skatebowl_accent", sub: b.accent, color: pal.accentColor, roughness: pal.accentRoughness, metallic: pal.accentMetallic},
		{name: "skatebowl_hardware", sub: b.hardware, color: pal.hardwareColor, roughness: 0.30, metallic: 0.86},
		{name: "skatebowl_deck", sub: b.deck, color: pal.deckColor, roughness: 0.56, metallic: 0.0},
		{name: "skatebowl_griptape", sub: b.griptape, color: pal.griptapeColor, roughness: 0.94, metallic: 0.0},
		{name: "skatebowl_wheels", sub: b.wheels, color: pal.wheelsColor, roughness: 0.34, metallic: 0.0},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "skatebowl_surface", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("skatebowl")
	if err := root.AddChild(node); err != nil {
		return nil, msktbReport{}, fmt.Errorf("gen mesh skatepark: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"skatebowl": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "skatebowl",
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

	rep := msktbReport{
		Style:     normOpts.Style,
		Width:     normOpts.Width,
		Depth:     normOpts.Depth,
		Height:    normOpts.Height,
		Board:     normOpts.Board,
		Seed:      normOpts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func msktbWriteGLB(outPath string, opts msktbOptions) (msktbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msktbReport{}, errors.New("gen mesh skatepark: output path is required")
	}

	built, rep, err := msktbBuild(opts)
	if err != nil {
		return msktbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msktbReport{}, fmt.Errorf("gen mesh skatepark: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msktbReport{}, fmt.Errorf("gen mesh skatepark: mkdir: %w", err)
	}
	if err := msktbWriteFileAtomic(outPath, glbBytes); err != nil {
		return msktbReport{}, fmt.Errorf("gen mesh skatepark: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msktbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskatepark-*.tmp")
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

// ============================================================================
// Style 1: Halfpipe (Birch-Plywood Vert Half-Pipe with Exposed Timber Trusses)
// ============================================================================

func msktbBuildHalfpipe(b *msktbBuckets, opts msktbOptions, rng *msktbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	baseH := 0.14
	if baseH > H*0.20 {
		baseH = H * 0.20
	}
	deckD := msktbClamp(D*0.14, 0.65, 1.8)
	availHalf := halfD - deckD
	if availHalf < 0.7 {
		deckD = msktbClamp(halfD*0.24, 0.35, 1.0)
		availHalf = halfD - deckD
	}

	rise := H - baseH
	transR := math.Min(rise, availHalf*0.62)
	if transR < 0.35 {
		transR = math.Min(rise, availHalf*0.80)
	}
	vertH := math.Max(0, rise-transR)
	flatHalf := math.Max(0.25, availHalf-transR)
	lipZ := flatHalf + transR

	// 1. Flat bottom riding deck & under-framing sill sleepers.
	msktbAddBox(b.surface, 0, baseH*0.5+0.02, 0, W, baseH-0.04, flatHalf*2.0+0.04)
	msktbAddBox(b.structure, 0, 0.04, 0, W+0.04, 0.08, D)

	// Under-flat sleepers along Z for grounded structural realism.
	sleeperCount := msktbMaxInt(3, int(math.Round(W/1.2))+1)
	for i := 0; i < sleeperCount; i++ {
		t := float64(i) / float64(sleeperCount-1)
		sx := -halfW + 0.06 + t*(W-0.12)
		msktbAddBox(b.structure, sx, baseH*0.5, 0, 0.08, baseH, D-0.08)
	}

	// 2. Twin opposing quarter-pipe transitions, raised roll-in decks, timber trusses & railings.
	const arcSegs = 20
	const xSegs = 8
	copingR := msktbClamp(H*0.015, 0.028, 0.048)

	for _, side := range []float64{-1, 1} {
		// Build smooth curved transition surface from z = side*flatHalf to z = side*lipZ.
		// Profile points along the ramp from flat bottom up to the coping lip.
		type msktbProfPt struct {
			z, y, v float64
		}
		pts := make([]msktbProfPt, 0, arcSegs+3)
		for i := 0; i <= arcSegs; i++ {
			u := float64(i) / float64(arcSegs)
			theta := u * (math.Pi * 0.5)
			z := side * (flatHalf + transR*math.Sin(theta))
			y := baseH + transR*(1.0-math.Cos(theta))
			pts = append(pts, msktbProfPt{z: z, y: y, v: u * transR * math.Pi * 0.5})
		}
		if vertH > 0.01 {
			pts = append(pts, msktbProfPt{
				z: side * lipZ,
				y: H,
				v: transR*math.Pi*0.5 + vertH,
			})
		}

		// Grid of vertices for smooth curved riding surface.
		// Ensure outward normal faces inward/upward toward the rider (center of halfpipe).
		grid := make([][]math3d.Vec3, len(pts))
		uGrid := make([][]float64, len(pts))
		vGrid := make([][]float64, len(pts))
		for r, pt := range pts {
			grid[r] = make([]math3d.Vec3, xSegs+1)
			uGrid[r] = make([]float64, xSegs+1)
			vGrid[r] = make([]float64, xSegs+1)
			for c := 0; c <= xSegs; c++ {
				frac := float64(c) / float64(xSegs)
				var x float64
				if side > 0 {
					x = -halfW + frac*W
				} else {
					x = halfW - frac*W
				}
				grid[r][c] = math3d.Vec3{X: float32(x), Y: float32(pt.y), Z: float32(pt.z)}
				uGrid[r][c] = frac * W
				vGrid[r][c] = pt.v
			}
		}
		msktbAddSmoothGrid(b.surface, grid, uGrid, vGrid, false)

		// Solid timber plywood backing ribs along the transition (left/right exposed sides + interior ribs).
		ribCount := msktbMaxInt(3, int(math.Round(W/1.35))+1)
		for ri := 0; ri < ribCount; ri++ {
			t := float64(ri) / float64(ribCount-1)
			rx := -halfW + 0.04 + t*(W-0.08)
			ribThick := 0.06
			if ri == 0 || ri == ribCount-1 {
				ribThick = 0.08
			}
			// Build curved backing profile polygon under transition + deck.
			poly := make([][2]float64, 0, len(pts)+3)
			poly = append(poly, [2]float64{side * flatHalf, 0})
			poly = append(poly, [2]float64{side * halfD, 0})
			poly = append(poly, [2]float64{side * halfD, H - 0.05})
			for k := len(pts) - 1; k >= 0; k-- {
				// Inset slightly below riding surface so framing doesn't z-fight.
				zOff := pts[k].z
				yOff := math.Max(0.02, pts[k].y-0.025)
				poly = append(poly, [2]float64{zOff, yOff})
			}
			if side < 0 {
				msktbReverse2D(poly)
			}
			msktbAddExtrudedProfileX(b.structure, poly, rx-ribThick*0.5, rx+ribThick*0.5)
		}

		// Exposed side timber framing trusses (vertical studs, diagonal X-braces, horizontal ledgers).
		for _, sxSide := range []float64{-1, 1} {
			fx := sxSide * (halfW - 0.02)
			// Vertical studs at transition midpoint, lip, and rear deck edge.
			zCols := []float64{
				side * (flatHalf + transR*0.55),
				side * lipZ,
				side * (lipZ + deckD*0.5),
				side * (halfD - 0.05),
			}
			colHeights := []float64{
				baseH + transR*(1.0-math.Cos(math.Asin(0.55))) - 0.03,
				H - 0.04,
				H - 0.04,
				H - 0.04,
			}
			for ci, cz := range zCols {
				ch := math.Max(0.18, colHeights[ci])
				msktbAddBox(b.structure, fx, ch*0.5, cz, 0.11, ch, 0.11)
			}
			// Horizontal mid-rail and top ledger on exposed side.
			zMid0 := zCols[1]
			zMid1 := zCols[3]
			msktbAddBox(b.structure, fx, H*0.52, (zMid0+zMid1)*0.5, 0.09, 0.09, math.Abs(zMid1-zMid0))
			msktbAddBox(b.structure, fx, H-0.08, (zMid0+zMid1)*0.5, 0.10, 0.12, math.Abs(zMid1-zMid0))

			// Diagonal truss braces between lip post and rear post.
			pA := math3d.Vec3{X: float32(fx), Y: float32(0.12), Z: float32(zCols[1])}
			pB := math3d.Vec3{X: float32(fx), Y: float32(H - 0.14), Z: float32(zCols[3])}
			pC := math3d.Vec3{X: float32(fx), Y: float32(H - 0.14), Z: float32(zCols[1])}
			pD := math3d.Vec3{X: float32(fx), Y: float32(0.12), Z: float32(zCols[3])}
			msktbAddCylinder(b.structure, pA, pB, 0.042, 0.042, 6, true, true)
			msktbAddCylinder(b.structure, pC, pD, 0.042, 0.042, 6, true, true)

			// Painted side accent fascia strip near top deck edge.
			msktbAddBox(b.accent, sxSide*(halfW+0.025), H-0.12, (lipZ+halfD)*0.5*side, 0.03, 0.14, deckD)
		}

		// Rear wall cross-bracing posts & horizontal girts under the high deck.
		rearZ := side * (halfD - 0.05)
		msktbAddBox(b.structure, 0, H-0.08, rearZ, W, 0.12, 0.10)
		msktbAddBox(b.structure, 0, H*0.5, rearZ, W, 0.09, 0.09)
		postN := msktbMaxInt(3, int(math.Round(W/1.8))+1)
		for pi := 0; pi < postN; pi++ {
			t := float64(pi) / float64(postN-1)
			px := -halfW + 0.08 + t*(W-0.16)
			msktbAddBox(b.structure, px, H*0.5, rearZ, 0.10, H, 0.10)
		}

		// Top roll-in platform deck.
		deckCenterZ := side * (lipZ + deckD*0.5)
		msktbAddBox(b.surface, 0, H-0.035, deckCenterZ, W+0.02, 0.07, deckD)

		// Painted deck accent trim strip behind coping.
		msktbAddBox(b.accent, 0, H+0.002, side*(lipZ+0.12), W, 0.008, 0.09)

		// Galvanized steel coping pipe running the full width along the transition lip.
		copingZ := side * (lipZ - copingR*0.25)
		copingY := H + copingR*0.22
		msktbAddCylinder(
			b.coping,
			math3d.Vec3{X: float32(-halfW - 0.02), Y: float32(copingY), Z: float32(copingZ)},
			math3d.Vec3{X: float32(halfW + 0.02), Y: float32(copingY), Z: float32(copingZ)},
			copingR, copingR, 14, true, true,
		)
		// Coping end anchor collars.
		for _, sxSide := range []float64{-1, 1} {
			msktbAddBox(b.hardware, sxSide*(halfW-0.03), H-0.02, copingZ, 0.05, 0.07, 0.09)
		}

		// Top tubular steel safety guardrails on the rear and both sides of the elevated deck.
		railH := msktbClamp(H*0.44, 0.85, 1.15)
		railR := 0.022
		railPostN := msktbMaxInt(3, int(math.Round(W/1.6))+1)
		backRailZ := side * (halfD - 0.07)
		frontRailZ := side * (lipZ + 0.18)

		// Rear railing posts & horizontal bars (top, mid, toe kickboard).
		for pi := 0; pi < railPostN; pi++ {
			t := float64(pi) / float64(railPostN-1)
			px := -halfW + 0.07 + t*(W-0.14)
			msktbAddCylinder(
				b.railing,
				math3d.Vec3{X: float32(px), Y: float32(H), Z: float32(backRailZ)},
				math3d.Vec3{X: float32(px), Y: float32(H + railH), Z: float32(backRailZ)},
				railR, railR, 10, false, true,
			)
			msktbAddBox(b.hardware, px, H+0.01, backRailZ, 0.10, 0.02, 0.10)
		}
		for _, frac := range []float64{0.34, 0.67, 1.0} {
			ry := H + railH*frac
			msktbAddCylinder(
				b.railing,
				math3d.Vec3{X: float32(-halfW + 0.07), Y: float32(ry), Z: float32(backRailZ)},
				math3d.Vec3{X: float32(halfW - 0.07), Y: float32(ry), Z: float32(backRailZ)},
				railR, railR, 10, true, true,
			)
		}
		// Toe kickplate along rear deck edge.
		msktbAddBox(b.structure, 0, H+0.06, backRailZ, W-0.12, 0.12, 0.03)

		// Side deck railings returning toward the coping.
		for _, sxSide := range []float64{-1, 1} {
			rx := sxSide * (halfW - 0.07)
			msktbAddCylinder(
				b.railing,
				math3d.Vec3{X: float32(rx), Y: float32(H), Z: float32(frontRailZ)},
				math3d.Vec3{X: float32(rx), Y: float32(H + railH), Z: float32(frontRailZ)},
				railR, railR, 10, false, true,
			)
			msktbAddBox(b.hardware, rx, H+0.01, frontRailZ, 0.10, 0.02, 0.10)
			for _, frac := range []float64{0.34, 0.67, 1.0} {
				ry := H + railH*frac
				msktbAddCylinder(
					b.railing,
					math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(frontRailZ)},
					math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(backRailZ)},
					railR, railR, 10, true, true,
				)
			}
		}
	}

	// Optional detailed skateboard resting cleanly on the flat bottom.
	if opts.Board {
		yaw := rng.rangeF64(-0.35, 0.35)
		bx := rng.rangeF64(-halfW*0.22, halfW*0.22)
		bz := rng.rangeF64(-flatHalf*0.30, flatHalf*0.30)
		msktbBuildSkateboard(b, bx, baseH, bz, yaw)
	}
}

// ============================================================================
// Style 2: Concrete (Poured Smooth Grey-Concrete Skatepark Bowl with Tile Band)
// ============================================================================

func msktbBuildConcreteBowl(b *msktbBuckets, opts msktbOptions, rng *msktbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	baseH := 0.16
	if baseH > H*0.22 {
		baseH = H * 0.22
	}
	deckRim := msktbClamp(math.Min(W, D)*0.16, 0.55, 1.45)
	rise := H - baseH
	transR := math.Min(rise, math.Min(W-deckRim, D-deckRim)*0.42)
	if transR < 0.35 {
		transR = math.Min(rise, math.Min(W-deckRim, D-deckRim)*0.55)
	}
	vertH := math.Max(0, rise-transR)

	// Corner bowl geometry:
	// - Back quarter-pipe wall runs along -Z (from corner center xC to +halfW).
	// - Left quarter-pipe wall runs along -X (from corner center zC to +halfD).
	// - Rounded 90-degree bowl hip corner joins the two walls seamlessly around (xC, zC).
	wallBackLipZ := -halfD + deckRim
	wallLeftLipX := -halfW + deckRim
	cornerFlatR := math.Min(W-deckRim-transR, D-deckRim-transR) * 0.28
	if cornerFlatR < 0.25 {
		cornerFlatR = 0.25
	}
	xC := wallLeftLipX + transR + cornerFlatR
	zC := wallBackLipZ + transR + cornerFlatR

	// 1. Poured concrete flat bottom slab & perimeter apron foundation grounded at Y=0.
	// Everywhere below, the rough concrete stops a finger short of the troweled surface over it, so the two do not z-fight.
	const under = 0.01
	msktbAddBox(b.structure, 0, (baseH-under)*0.5, 0, W, baseH-under, D)
	// Troweled smooth concrete riding floor inside the bowl footprint.
	msktbAddBox(b.surface, 0.08, baseH-0.015, 0.08, W-0.16, 0.03, D-0.16)

	// Concrete bowl floor drain grate in the flat pocket.
	drainX := msktbClamp(xC+0.35, -halfW+0.5, halfW-0.5)
	drainZ := msktbClamp(zC+0.35, -halfD+0.5, halfD-0.5)
	msktbAddBox(b.hardware, drainX, baseH+0.004, drainZ, 0.24, 0.012, 0.24)

	// Build transition profile samples (distance from lip inward, height y, arc v).
	const arcSegs = 18
	type msktbBowlProf struct {
		dIn, y, v float64
	}
	prof := make([]msktbBowlProf, 0, arcSegs+3)
	for i := 0; i <= arcSegs; i++ {
		u := float64(i) / float64(arcSegs)
		theta := u * (math.Pi * 0.5)
		dIn := transR * (1.0 - math.Sin(theta))
		y := baseH + transR*(1.0-math.Cos(theta))
		prof = append(prof, msktbBowlProf{dIn: dIn, y: y, v: u * transR * math.Pi * 0.5})
	}
	if vertH > 0.01 {
		prof = append(prof, msktbBowlProf{dIn: 0, y: H, v: transR*math.Pi*0.5 + vertH})
	}

	// 2. Smooth 90-degree rounded bowl corner (revolved around (xC, zC) from angle pi to 1.5*pi).
	const angSegs = 16
	cornerGrid := make([][]math3d.Vec3, len(prof))
	cornerU := make([][]float64, len(prof))
	cornerV := make([][]float64, len(prof))
	for r, pt := range prof {
		rad := cornerFlatR + (transR - pt.dIn)
		cornerGrid[r] = make([]math3d.Vec3, angSegs+1)
		cornerU[r] = make([]float64, angSegs+1)
		cornerV[r] = make([]float64, angSegs+1)
		for c := 0; c <= angSegs; c++ {
			frac := float64(c) / float64(angSegs)
			// Angle goes from pi (-X direction) to 1.5*pi (-Z direction).
			ang := math.Pi + frac*(math.Pi*0.5)
			px := xC + rad*math.Cos(ang)
			pz := zC + rad*math.Sin(ang)
			cornerGrid[r][c] = math3d.Vec3{X: float32(px), Y: float32(pt.y), Z: float32(pz)}
			cornerU[r][c] = frac * (math.Pi * 0.5 * rad)
			cornerV[r][c] = pt.v
		}
	}
	msktbAddSmoothGrid(b.surface, cornerGrid, cornerU, cornerV, true)

	// 3. Straight back quarter-pipe wall along -Z (x from xC to halfW).
	if halfW-xC > 0.05 {
		const segsX = 10
		g := make([][]math3d.Vec3, len(prof))
		uG := make([][]float64, len(prof))
		vG := make([][]float64, len(prof))
		for r, pt := range prof {
			g[r] = make([]math3d.Vec3, segsX+1)
			uG[r] = make([]float64, segsX+1)
			vG[r] = make([]float64, segsX+1)
			pz := wallBackLipZ + pt.dIn
			for c := 0; c <= segsX; c++ {
				frac := float64(c) / float64(segsX)
				px := xC + frac*(halfW-xC)
				g[r][c] = math3d.Vec3{X: float32(px), Y: float32(pt.y), Z: float32(pz)}
				uG[r][c] = frac * (halfW - xC)
				vG[r][c] = pt.v
			}
		}
		msktbAddSmoothGrid(b.surface, g, uG, vG, true)
	}

	// 4. Straight left quarter-pipe wall along -X (z from halfD down to zC).
	if halfD-zC > 0.05 {
		const segsZ = 10
		g := make([][]math3d.Vec3, len(prof))
		uG := make([][]float64, len(prof))
		vG := make([][]float64, len(prof))
		for r, pt := range prof {
			g[r] = make([]math3d.Vec3, segsZ+1)
			uG[r] = make([]float64, segsZ+1)
			vG[r] = make([]float64, segsZ+1)
			px := wallLeftLipX + pt.dIn
			for c := 0; c <= segsZ; c++ {
				frac := float64(c) / float64(segsZ)
				pz := halfD - frac*(halfD-zC)
				g[r][c] = math3d.Vec3{X: float32(px), Y: float32(pt.y), Z: float32(pz)}
				uG[r][c] = frac * (halfD - zC)
				vG[r][c] = pt.v
			}
		}
		msktbAddSmoothGrid(b.surface, g, uG, vG, true)
	}

	// 5. Ceramic pool-tile band right beneath the steel coping (follows straight walls + 90-deg corner).
	tileH := msktbClamp(H*0.09, 0.11, 0.22)
	tileTopY := H - 0.03
	tileBotY := math.Max(baseH+0.12, tileTopY-tileH)
	msktbAddConcreteTileBand(b.accent, xC, zC, wallBackLipZ, wallLeftLipX, halfW, halfD, cornerFlatR, transR, baseH, tileBotY, tileTopY, angSegs)

	// 6. Poured concrete deck & solid outer retaining walls behind the bowl.
	// Back deck block (-halfD .. wallBackLipZ, x from -halfW .. halfW).
	msktbAddBox(b.structure, 0, (H-under)*0.5, (-halfD+wallBackLipZ)*0.5, W-2*under, H-under, deckRim-2*under)
	msktbAddBox(b.surface, 0, H-0.025, (-halfD+wallBackLipZ)*0.5, W, 0.05, deckRim)

	// Left deck block (-halfW .. wallLeftLipX, z from wallBackLipZ .. halfD).
	leftDeckZLen := halfD - wallBackLipZ
	msktbAddBox(b.structure, (-halfW+wallLeftLipX)*0.5, (H-under)*0.5, (wallBackLipZ+halfD)*0.5, deckRim-2*under, H-under, leftDeckZLen-2*under)
	msktbAddBox(b.surface, (-halfW+wallLeftLipX)*0.5, H-0.025, (wallBackLipZ+halfD)*0.5, deckRim, 0.05, leftDeckZLen)

	// Solid corner spandrel fill connecting the curved corner lip to the square outer corner (-halfW, -halfD).
	lipR := cornerFlatR + transR
	for c := 0; c < angSegs; c++ {
		a0 := math.Pi + (float64(c)/float64(angSegs))*(math.Pi*0.5)
		a1 := math.Pi + (float64(c+1)/float64(angSegs))*(math.Pi*0.5)
		p0x, p0z := xC+lipR*math.Cos(a0), zC+lipR*math.Sin(a0)
		p1x, p1z := xC+lipR*math.Cos(a1), zC+lipR*math.Sin(a1)
		// Top triangular deck fill from (wallLeftLipX, wallBackLipZ) to arc segment.
		msktbAddTri(
			b.surface,
			math3d.Vec3{X: float32(wallLeftLipX), Y: float32(H), Z: float32(wallBackLipZ)},
			math3d.Vec3{X: float32(p0x), Y: float32(H), Z: float32(p0z)},
			math3d.Vec3{X: float32(p1x), Y: float32(H), Z: float32(p1z)},
			0, 0, 1, 0, 1, 1,
		)
	}

	// Solid end closure walls at x = +halfW (back ramp) and z = +halfD (left ramp).
	{
		polyBack := make([][2]float64, 0, len(prof)+3)
		polyBack = append(polyBack, [2]float64{wallBackLipZ, H})
		polyBack = append(polyBack, [2]float64{wallBackLipZ, 0})
		polyBack = append(polyBack, [2]float64{wallBackLipZ + transR, 0})
		for _, pt := range prof {
			polyBack = append(polyBack, [2]float64{wallBackLipZ + pt.dIn, pt.y})
		}
		msktbAddExtrudedProfileX(b.structure, polyBack, halfW-0.14, halfW)

		polyLeft := make([][2]float64, 0, len(prof)+3)
		polyLeft = append(polyLeft, [2]float64{wallLeftLipX, H})
		polyLeft = append(polyLeft, [2]float64{wallLeftLipX, 0})
		polyLeft = append(polyLeft, [2]float64{wallLeftLipX + transR, 0})
		for _, pt := range prof {
			polyLeft = append(polyLeft, [2]float64{wallLeftLipX + pt.dIn, pt.y})
		}
		msktbAddExtrudedProfileZ(b.structure, polyLeft, halfD-0.14, halfD)
	}

	// 7. Continuous galvanized steel coping pipe along back lip, rounded corner arc, and left lip.
	copingR := msktbClamp(H*0.016, 0.030, 0.050)
	copingY := H + copingR*0.24
	if halfW-xC > 0.02 {
		msktbAddCylinder(
			b.coping,
			math3d.Vec3{X: float32(xC), Y: float32(copingY), Z: float32(wallBackLipZ + copingR*0.2)},
			math3d.Vec3{X: float32(halfW), Y: float32(copingY), Z: float32(wallBackLipZ + copingR*0.2)},
			copingR, copingR, 14, false, true,
		)
	}
	if halfD-zC > 0.02 {
		msktbAddCylinder(
			b.coping,
			math3d.Vec3{X: float32(wallLeftLipX + copingR*0.2), Y: float32(copingY), Z: float32(zC)},
			math3d.Vec3{X: float32(wallLeftLipX + copingR*0.2), Y: float32(copingY), Z: float32(halfD)},
			copingR, copingR, 14, false, true,
		)
	}
	msktbAddTorusArcXZ(
		b.coping,
		math3d.Vec3{X: float32(xC), Y: float32(copingY), Z: float32(zC)},
		lipR-copingR*0.2, copingR,
		math.Pi, math.Pi*1.5,
		angSegs, 14,
	)

	// 8. Painted accent stripe along the outer concrete deck perimeter.
	msktbAddBox(b.accent, 0, H+0.004, -halfD+0.14, W-0.16, 0.008, 0.10)
	msktbAddBox(b.accent, -halfW+0.14, H+0.004, 0, 0.10, 0.008, D-0.16)

	// 9. Tubular steel safety guardrail along the outer back (-Z) and left (-X) deck edges.
	railH := msktbClamp(H*0.42, 0.85, 1.12)
	railR := 0.022
	backRZ := -halfD + 0.08
	leftRX := -halfW + 0.08

	// Back edge railing.
	backPosts := msktbMaxInt(3, int(math.Round(W/1.8))+1)
	for i := 0; i < backPosts; i++ {
		t := float64(i) / float64(backPosts-1)
		px := leftRX + t*(halfW-0.08-leftRX)
		msktbAddCylinder(
			b.railing,
			math3d.Vec3{X: float32(px), Y: float32(H), Z: float32(backRZ)},
			math3d.Vec3{X: float32(px), Y: float32(H + railH), Z: float32(backRZ)},
			railR, railR, 10, false, true,
		)
		msktbAddBox(b.hardware, px, H+0.012, backRZ, 0.11, 0.024, 0.11)
	}
	for _, frac := range []float64{0.50, 1.0} {
		ry := H + railH*frac
		msktbAddCylinder(
			b.railing,
			math3d.Vec3{X: float32(leftRX), Y: float32(ry), Z: float32(backRZ)},
			math3d.Vec3{X: float32(halfW - 0.08), Y: float32(ry), Z: float32(backRZ)},
			railR, railR, 10, true, true,
		)
	}

	// Left edge railing.
	leftPosts := msktbMaxInt(3, int(math.Round(D/1.8))+1)
	for i := 1; i < leftPosts; i++ {
		t := float64(i) / float64(leftPosts-1)
		pz := backRZ + t*(halfD-0.08-backRZ)
		msktbAddCylinder(
			b.railing,
			math3d.Vec3{X: float32(leftRX), Y: float32(H), Z: float32(pz)},
			math3d.Vec3{X: float32(leftRX), Y: float32(H + railH), Z: float32(pz)},
			railR, railR, 10, false, true,
		)
		msktbAddBox(b.hardware, leftRX, H+0.012, pz, 0.11, 0.024, 0.11)
	}
	for _, frac := range []float64{0.50, 1.0} {
		ry := H + railH*frac
		msktbAddCylinder(
			b.railing,
			math3d.Vec3{X: float32(leftRX), Y: float32(ry), Z: float32(backRZ)},
			math3d.Vec3{X: float32(leftRX), Y: float32(ry), Z: float32(halfD - 0.08)},
			railR, railR, 10, true, true,
		)
	}

	// Optional detailed skateboard resting cleanly on the flat concrete bowl bottom.
	if opts.Board {
		yaw := rng.rangeF64(0.30, 0.95)
		bx := msktbClamp(xC+0.55+rng.rangeF64(-0.20, 0.20), -halfW+0.6, halfW-0.6)
		bz := msktbClamp(zC+0.55+rng.rangeF64(-0.20, 0.20), -halfD+0.6, halfD-0.6)
		msktbBuildSkateboard(b, bx, baseH, bz, yaw)
	}
}

func msktbAddConcreteTileBand(
	sm *msktbSubmesh,
	xC, zC, wallBackLipZ, wallLeftLipX, halfW, halfD, cornerFlatR, transR, baseH, yBot, yTop float64,
	angSegs int,
) {
	// Helper to compute inward distance dIn at a given height y on the transition.
	dInAtY := func(y float64) float64 {
		dy := y - baseH
		if dy >= transR {
			return 0
		}
		cosT := msktbClamp(1.0-dy/transR, 0, 1)
		sinT := math.Sqrt(math.Max(0, 1.0-cosT*cosT))
		return transR * (1.0 - sinT)
	}

	const rows = 3
	ys := make([]float64, rows+1)
	ds := make([]float64, rows+1)
	for r := 0; r <= rows; r++ {
		ys[r] = yBot + (float64(r)/float64(rows))*(yTop-yBot)
		// Slightly proud (+0.005) toward the interior of the bowl to avoid z-fighting with concrete.
		ds[r] = dInAtY(ys[r]) + 0.005
	}

	// Corner tile band.
	g := make([][]math3d.Vec3, rows+1)
	uG := make([][]float64, rows+1)
	vG := make([][]float64, rows+1)
	for r := 0; r <= rows; r++ {
		rad := cornerFlatR + (transR - ds[r])
		g[r] = make([]math3d.Vec3, angSegs+1)
		uG[r] = make([]float64, angSegs+1)
		vG[r] = make([]float64, angSegs+1)
		for c := 0; c <= angSegs; c++ {
			frac := float64(c) / float64(angSegs)
			ang := math.Pi + frac*(math.Pi*0.5)
			g[r][c] = math3d.Vec3{
				X: float32(xC + rad*math.Cos(ang)),
				Y: float32(ys[r]),
				Z: float32(zC + rad*math.Sin(ang)),
			}
			uG[r][c] = frac * 4.0
			vG[r][c] = float64(r) / float64(rows)
		}
	}
	msktbAddSmoothGrid(sm, g, uG, vG, true)

	// Back straight wall tile band.
	if halfW-xC > 0.05 {
		gB := make([][]math3d.Vec3, rows+1)
		uB := make([][]float64, rows+1)
		vB := make([][]float64, rows+1)
		for r := 0; r <= rows; r++ {
			gB[r] = []math3d.Vec3{
				{X: float32(xC), Y: float32(ys[r]), Z: float32(wallBackLipZ + ds[r])},
				{X: float32(halfW), Y: float32(ys[r]), Z: float32(wallBackLipZ + ds[r])},
			}
			uB[r] = []float64{0, (halfW - xC) * 4.0}
			vB[r] = []float64{float64(r) / float64(rows), float64(r) / float64(rows)}
		}
		msktbAddSmoothGrid(sm, gB, uB, vB, true)
	}

	// Left straight wall tile band.
	if halfD-zC > 0.05 {
		gL := make([][]math3d.Vec3, rows+1)
		uL := make([][]float64, rows+1)
		vL := make([][]float64, rows+1)
		for r := 0; r <= rows; r++ {
			gL[r] = []math3d.Vec3{
				{X: float32(wallLeftLipX + ds[r]), Y: float32(ys[r]), Z: float32(halfD)},
				{X: float32(wallLeftLipX + ds[r]), Y: float32(ys[r]), Z: float32(zC)},
			}
			uL[r] = []float64{0, (halfD - zC) * 4.0}
			vL[r] = []float64{float64(r) / float64(rows), float64(r) / float64(rows)}
		}
		msktbAddSmoothGrid(sm, gL, uL, vL, true)
	}
}

// ============================================================================
// Style 3: Funbox (Urban Street-Plaza Pyramid Funbox with Rail & Hubba Ledge)
// ============================================================================

func msktbBuildFunbox(b *msktbBuckets, opts msktbOptions, rng *msktbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// Urban street-plaza concrete base slab grounded at Y=0.
	slabH := 0.08
	msktbAddBox(b.structure, 0, slabH*0.5, 0, W, slabH, D)

	// Funbox pyramid deck height scales cleanly with -height while keeping street-plaza proportions.
	deckH := msktbClamp(H*0.52, 0.36, H-0.20)
	if deckH < slabH+0.25 {
		deckH = slabH + 0.25
	}

	// Footprint of pyramid funbox inside the plaza slab.
	boxHalfW := halfW * 0.88
	boxHalfD := halfD * 0.88
	deckHalfW := boxHalfW * 0.54
	deckHalfD := boxHalfD * 0.36

	// 1. Pyramid frustum (central flat deck + dual launch banks along ±Z + sloped hip banks along ±X).
	b0 := math3d.Vec3{X: float32(-boxHalfW), Y: float32(slabH), Z: float32(-boxHalfD)}
	b1 := math3d.Vec3{X: float32(boxHalfW), Y: float32(slabH), Z: float32(-boxHalfD)}
	b2 := math3d.Vec3{X: float32(boxHalfW), Y: float32(slabH), Z: float32(boxHalfD)}
	b3 := math3d.Vec3{X: float32(-boxHalfW), Y: float32(slabH), Z: float32(boxHalfD)}

	t0 := math3d.Vec3{X: float32(-deckHalfW), Y: float32(deckH), Z: float32(-deckHalfD)}
	t1 := math3d.Vec3{X: float32(deckHalfW), Y: float32(deckH), Z: float32(-deckHalfD)}
	t2 := math3d.Vec3{X: float32(deckHalfW), Y: float32(deckH), Z: float32(deckHalfD)}
	t3 := math3d.Vec3{X: float32(-deckHalfW), Y: float32(deckH), Z: float32(deckHalfD)}

	// Top central flat deck (+Y normal).
	msktbAddQuad(b.surface, t0, t3, t2, t1, 0, 0, deckHalfW*2, deckHalfD*2)
	// -Z launch bank.
	msktbAddQuad(b.surface, b0, t0, t1, b1, 0, 0, boxHalfW*2, boxHalfD-deckHalfD)
	// +Z launch bank.
	msktbAddQuad(b.surface, b2, t2, t3, b3, 0, 0, boxHalfW*2, boxHalfD-deckHalfD)
	// -X side hip bank.
	msktbAddQuad(b.surface, b3, t3, t0, b0, 0, 0, boxHalfD*2, boxHalfW-deckHalfW)
	// +X side hip bank.
	msktbAddQuad(b.surface, b1, t1, t2, b2, 0, 0, boxHalfD*2, boxHalfW-deckHalfW)

	// Bolted steel launch threshold transition plates at the toes of both ±Z banks.
	for _, side := range []float64{-1, 1} {
		plateZ := side * (boxHalfD + 0.09)
		msktbAddBox(b.coping, 0, slabH+0.008, plateZ, boxHalfW*1.92, 0.016, 0.20)
		bolts := msktbMaxInt(4, int(math.Round(boxHalfW*2/0.8))+1)
		for i := 0; i < bolts; i++ {
			frac := float64(i) / float64(bolts-1)
			bx := -boxHalfW*0.90 + frac*(boxHalfW*1.80)
			msktbAddBox(b.hardware, bx, slabH+0.019, plateZ+side*0.05, 0.032, 0.012, 0.032)
		}
	}

	// Concrete plaza curb trim around the base perimeter.
	msktbAddBox(b.structure, 0, slabH+0.02, -halfD+0.06, W, 0.04, 0.12)
	msktbAddBox(b.structure, 0, slabH+0.02, halfD-0.06, W, 0.04, 0.12)

	// 2. Inclined steel square grind rail along the -X side (up -Z bank, flat across deck, down +Z bank).
	railX := -deckHalfW * 0.72
	railRise := msktbClamp(H*0.20, 0.34, 0.62)
	railSize := 0.056
	// Evaluate bank surface height along Z at x = railX.
	bankY := func(z float64) float64 {
		az := math.Abs(z)
		if az <= deckHalfD {
			return deckH
		}
		if az >= boxHalfD {
			return slabH
		}
		frac := (az - deckHalfD) / (boxHalfD - deckHalfD)
		return deckH - frac*(deckH-slabH)
	}

	zRailEnd := boxHalfD - 0.28
	zRailFlat := deckHalfD
	yEnd := bankY(zRailEnd) + railRise
	yFlat := deckH + railRise

	pR0 := math3d.Vec3{X: float32(railX), Y: float32(yEnd), Z: float32(-zRailEnd)}
	pR1 := math3d.Vec3{X: float32(railX), Y: float32(yFlat), Z: float32(-zRailFlat)}
	pR2 := math3d.Vec3{X: float32(railX), Y: float32(yFlat), Z: float32(zRailFlat)}
	pR3 := math3d.Vec3{X: float32(railX), Y: float32(yEnd), Z: float32(zRailEnd)}

	// Square-section steel grind rail segments (4-sided square tube).
	msktbAddSquareBeam(b.coping, pR0, pR1, railSize, railSize)
	msktbAddSquareBeam(b.coping, pR1, pR2, railSize, railSize)
	msktbAddSquareBeam(b.coping, pR2, pR3, railSize, railSize)

	// Rail stanchion posts & bolted steel base plates.
	railPostZs := []float64{-zRailEnd + 0.08, -zRailFlat, 0, zRailFlat, zRailEnd - 0.08}
	for _, pz := range railPostZs {
		baseY := bankY(pz)
		topY := baseY + railRise
		if math.Abs(pz) > zRailFlat {
			frac := (math.Abs(pz) - zRailFlat) / (zRailEnd - zRailFlat)
			topY = yFlat + frac*(yEnd-yFlat)
		}
		msktbAddBox(b.railing, railX, (baseY+topY)*0.5, pz, 0.048, topY-baseY, 0.048)
		msktbAddBox(b.hardware, railX, baseY+0.012, pz, 0.14, 0.024, 0.14)
	}

	// 3. Waxed concrete hubba ledge along the +X side (climbs -Z bank, flat across deck, down +Z bank).
	hubbaW := msktbClamp(deckHalfW*0.42, 0.34, 0.68)
	hubbaX := deckHalfW - hubbaW*0.42
	hubbaRise := msktbClamp(H*0.24, 0.36, 0.68)
	zHubbaEnd := boxHalfD - 0.18
	yH0 := bankY(zHubbaEnd)
	yHTopEnd := yH0 + hubbaRise
	yHTopFlat := deckH + hubbaRise

	// Extruded 2D (z, y) hubba ledge concrete body along X.
	hubbaPoly := [][2]float64{
		{-zHubbaEnd, yH0 - 0.02},
		{-deckHalfD, deckH - 0.02},
		{deckHalfD, deckH - 0.02},
		{zHubbaEnd, yH0 - 0.02},
		{zHubbaEnd, yHTopEnd},
		{deckHalfD, yHTopFlat},
		{-deckHalfD, yHTopFlat},
		{-zHubbaEnd, yHTopEnd},
	}
	msktbAddExtrudedProfileX(b.structure, hubbaPoly, hubbaX-hubbaW*0.5, hubbaX+hubbaW*0.5)

	// Dark waxed top cap on the hubba ledge for authentic skate-wax sheen.
	capThick := 0.035
	waxPoly := [][2]float64{
		{-zHubbaEnd, yHTopEnd - capThick},
		{-deckHalfD, yHTopFlat - capThick},
		{deckHalfD, yHTopFlat - capThick},
		{zHubbaEnd, yHTopEnd - capThick},
		{zHubbaEnd, yHTopEnd + 0.005},
		{deckHalfD, yHTopFlat + 0.005},
		{-deckHalfD, yHTopFlat + 0.005},
		{-zHubbaEnd, yHTopEnd + 0.005},
	}
	msktbAddExtrudedProfileX(b.accent, waxPoly, hubbaX-hubbaW*0.505, hubbaX+hubbaW*0.505)

	// Galvanized steel angle-iron coping along both top grind edges of the hubba ledge.
	for _, edgeSide := range []float64{-1, 1} {
		ex := hubbaX + edgeSide*(hubbaW*0.5)
		e0 := math3d.Vec3{X: float32(ex), Y: float32(yHTopEnd + 0.004), Z: float32(-zHubbaEnd)}
		e1 := math3d.Vec3{X: float32(ex), Y: float32(yHTopFlat + 0.004), Z: float32(-deckHalfD)}
		e2 := math3d.Vec3{X: float32(ex), Y: float32(yHTopFlat + 0.004), Z: float32(deckHalfD)}
		e3 := math3d.Vec3{X: float32(ex), Y: float32(yHTopEnd + 0.004), Z: float32(zHubbaEnd)}
		msktbAddSquareBeam(b.coping, e0, e1, 0.036, 0.036)
		msktbAddSquareBeam(b.coping, e1, e2, 0.036, 0.036)
		msktbAddSquareBeam(b.coping, e2, e3, 0.036, 0.036)
	}

	// Optional detailed skateboard resting cleanly on the central flat deck between the rail and hubba.
	if opts.Board {
		yaw := rng.rangeF64(-0.40, 0.40)
		bx := (railX + (hubbaX - hubbaW*0.5)) * 0.5
		bz := rng.rangeF64(-deckHalfD*0.25, deckHalfD*0.25)
		msktbBuildSkateboard(b, bx, deckH, bz, yaw)
	}
}

// ============================================================================
// Detailed Skateboard Prop (Deck, Grip Tape, Trucks, Axles, Urethane Wheels)
// ============================================================================

func msktbBuildSkateboard(b *msktbBuckets, cx, surfaceY, cz, yaw float64) {
	// Standard popsicle-deck skateboard dimensions (~0.80m x 0.21m).
	wheelR := 0.028
	wheelW := 0.034
	truckH := 0.052
	deckThick := 0.014
	deckW := 0.21
	flatLen := 0.48
	kickLen := 0.16
	kickPitch := 18.0 * math.Pi / 180.0

	axleY := surfaceY + wheelR
	deckBotY := axleY + truckH
	deckMidY := deckBotY + deckThick*0.5

	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) math3d.Vec3 {
		wx := cx + lx*cosY + lz*sinY
		wz := cz - lx*sinY + lz*cosY
		return math3d.Vec3{X: float32(wx), Y: float32(ly), Z: float32(wz)}
	}

	// Center flat maple deck & black grip tape.
	msktbAddRotBox(b.deck, cx, deckMidY, cz, deckW, deckThick, flatLen, 0, yaw, 0)
	msktbAddRotBox(b.griptape, cx, deckBotY+deckThick+0.002, cz, deckW*0.97, 0.004, flatLen*0.99, 0, yaw, 0)

	// Nose and tail kicks (+Z and -Z).
	for _, end := range []float64{-1, 1} {
		// Pitch tilts the kick upward away from the center.
		pitch := -end * kickPitch
		midLocalZ := end * (flatLen*0.5 + kickLen*0.5*math.Cos(kickPitch))
		midY := deckMidY + kickLen*0.5*math.Sin(kickPitch)
		pDeck := toWorld(0, midY, midLocalZ)
		msktbAddRotBox(b.deck, float64(pDeck.X), float64(pDeck.Y), float64(pDeck.Z), deckW*0.92, deckThick, kickLen, pitch, yaw, 0)

		pGrip := toWorld(0, midY+deckThick*0.5+0.002, midLocalZ)
		msktbAddRotBox(b.griptape, float64(pGrip.X), float64(pGrip.Y), float64(pGrip.Z), deckW*0.88, 0.004, kickLen*0.96, pitch, yaw, 0)

		// Rounded tip cap at nose/tail end.
		tipZ := end * (flatLen*0.5 + kickLen*math.Cos(kickPitch))
		tipY := deckMidY + kickLen*math.Sin(kickPitch)
		pTip := toWorld(0, tipY, tipZ)
		msktbAddRotBox(b.deck, float64(pTip.X), float64(pTip.Y), float64(pTip.Z), deckW*0.66, deckThick*0.95, 0.036, pitch, yaw, 0)
	}

	// Twin aluminum trucks, kingpin bushings, axles & 4 urethane wheels.
	wheelbaseHalf := 0.19
	axleHalf := deckW*0.5 - 0.015
	for _, end := range []float64{-1, 1} {
		tz := end * wheelbaseHalf
		// Baseplate bolted under deck.
		bp := toWorld(0, deckBotY-0.006, tz)
		msktbAddRotBox(b.hardware, float64(bp.X), float64(bp.Y), float64(bp.Z), 0.052, 0.012, 0.068, 0, yaw, 0)
		// Kingpin & urethane bushing.
		kp := toWorld(0, (deckBotY+axleY)*0.5, tz)
		msktbAddRotBox(b.wheels, float64(kp.X), float64(kp.Y), float64(kp.Z), 0.024, truckH*0.55, 0.024, 0, yaw, 0)
		// Truck hanger & axle rod.
		aL := toWorld(-axleHalf, axleY, tz)
		aR := toWorld(axleHalf, axleY, tz)
		msktbAddCylinder(b.hardware, aL, aR, 0.010, 0.010, 8, true, true)

		// Left and right urethane wheels (exact contact with surfaceY at bottom).
		for _, wxSide := range []float64{-1, 1} {
			wIn := toWorld(wxSide*(axleHalf-wheelW*0.5), axleY, tz)
			wOut := toWorld(wxSide*(axleHalf+wheelW*0.5), axleY, tz)
			msktbAddCylinder(b.wheels, wIn, wOut, wheelR, wheelR, 12, true, true)
			// Outer bearing nut.
			hubIn := toWorld(wxSide*(axleHalf+wheelW*0.48), axleY, tz)
			hubOut := toWorld(wxSide*(axleHalf+wheelW*0.56), axleY, tz)
			msktbAddCylinder(b.hardware, hubIn, hubOut, wheelR*0.36, wheelR*0.36, 8, true, true)
		}
	}
}

// ============================================================================
// Geometry Primitives (All msktb-prefixed, unit normals, finite UVs & vertices)
// ============================================================================

func msktbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msktbMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func msktbReverse2D(pts [][2]float64) {
	for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
		pts[i], pts[j] = pts[j], pts[i]
	}
}

func msktbVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msktbVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msktbVecNormalize(v math3d.Vec3) (math3d.Vec3, bool) {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-8 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}, false
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}, true
}

func msktbAddTri(sm *msktbSubmesh, p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float64) {
	n, ok := msktbVecNormalize(msktbVecCross(msktbVecSub(p1, p0), msktbVecSub(p2, p0)))
	if !ok {
		return
	}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u2), Y: float32(v2)},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func msktbAddQuad(sm *msktbSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float64) {
	n, ok := msktbVecNormalize(msktbVecCross(msktbVecSub(p1, p0), msktbVecSub(p2, p0)))
	if !ok {
		n, ok = msktbVecNormalize(msktbVecCross(msktbVecSub(p2, p0), msktbVecSub(p3, p0)))
		if !ok {
			return
		}
	}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2, p3)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

// msktbAddSmoothGrid appends a rows x cols vertex grid with smooth averaged unit vertex normals.
func msktbAddSmoothGrid(sm *msktbSubmesh, grid [][]math3d.Vec3, uGrid, vGrid [][]float64, flip bool) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	acc := make([][]math3d.Vec3, rows)
	for r := 0; r < rows; r++ {
		acc[r] = make([]math3d.Vec3, cols)
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			p00 := grid[r][c]
			p10 := grid[r+1][c]
			p11 := grid[r+1][c+1]
			p01 := grid[r][c+1]
			n1 := msktbVecCross(msktbVecSub(p10, p00), msktbVecSub(p11, p00))
			n2 := msktbVecCross(msktbVecSub(p11, p00), msktbVecSub(p01, p00))
			acc[r][c] = math3d.Vec3{X: acc[r][c].X + n1.X + n2.X, Y: acc[r][c].Y + n1.Y + n2.Y, Z: acc[r][c].Z + n1.Z + n2.Z}
			acc[r+1][c] = math3d.Vec3{X: acc[r+1][c].X + n1.X, Y: acc[r+1][c].Y + n1.Y, Z: acc[r+1][c].Z + n1.Z}
			acc[r+1][c+1] = math3d.Vec3{X: acc[r+1][c+1].X + n1.X + n2.X, Y: acc[r+1][c+1].Y + n1.Y + n2.Y, Z: acc[r+1][c+1].Z + n1.Z + n2.Z}
			acc[r][c+1] = math3d.Vec3{X: acc[r][c+1].X + n2.X, Y: acc[r][c+1].Y + n2.Y, Z: acc[r][c+1].Z + n2.Z}
		}
	}

	base := uint32(len(sm.positions))
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			n, _ := msktbVecNormalize(acc[r][c])
			if flip {
				n = n.Scale(-1)
			}
			sm.positions = append(sm.positions, grid[r][c])
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(uGrid[r][c]), Y: float32(vGrid[r][c])})
		}
	}
	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			i00 := base + uint32(r*cols+c)
			i10 := base + uint32((r+1)*cols+c)
			i11 := base + uint32((r+1)*cols+c+1)
			i01 := base + uint32(r*cols+c+1)
			if flip {
				i10, i01 = i01, i10
			}
			sm.indices = append(sm.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

func msktbAddBox(sm *msktbSubmesh, cx, cy, cz, sx, sy, sz float64) {
	msktbAddRotBox(sm, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func msktbAddRotBox(sm *msktbSubmesh, cx, cy, cz, sx, sy, sz, pitch, yaw, roll float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	xform := func(x, y, z float64) math3d.Vec3 {
		// Roll (Z), then Pitch (X), then Yaw (Y).
		x1 := x*cr - y*sr
		y1 := x*sr + y*cr
		z1 := z

		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1

		x3 := x2*cyw + z2*syw
		z3 := -x2*syw + z2*cyw
		y3 := y2

		return math3d.Vec3{X: float32(cx + x3), Y: float32(cy + y3), Z: float32(cz + z3)}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	// +Z, -Z, +X, -X, +Y, -Y faces (outward CCW).
	msktbAddQuad(sm, c001, c101, c111, c011, 0, 0, sx, sy)
	msktbAddQuad(sm, c100, c000, c010, c110, 0, 0, sx, sy)
	msktbAddQuad(sm, c101, c100, c110, c111, 0, 0, sz, sy)
	msktbAddQuad(sm, c000, c001, c011, c010, 0, 0, sz, sy)
	msktbAddQuad(sm, c011, c111, c110, c010, 0, 0, sx, sz)
	msktbAddQuad(sm, c000, c100, c101, c001, 0, 0, sx, sz)
}

func msktbAddCylinder(sm *msktbSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := msktbVecSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-6 {
		return
	}
	dir, ok := msktbVecNormalize(axis)
	if !ok {
		return
	}

	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	uAxis, _ := msktbVecNormalize(msktbVecCross(ref, dir))
	vAxis, _ := msktbVecNormalize(msktbVecCross(dir, uAxis))

	ringPt := func(center math3d.Vec3, r, ang float64) (math3d.Vec3, math3d.Vec3) {
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		n := math3d.Vec3{
			X: uAxis.X*ca + vAxis.X*sa,
			Y: uAxis.Y*ca + vAxis.Y*sa,
			Z: uAxis.Z*ca + vAxis.Z*sa,
		}
		rf := float32(r)
		return math3d.Vec3{
			X: center.X + n.X*rf,
			Y: center.Y + n.Y*rf,
			Z: center.Z + n.Z*rf,
		}, n
	}

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * math.Pi * 2.0
		v0, n0 := ringPt(p0, r0, ang)
		v1, n1 := ringPt(p1, r1, ang)
		sm.positions = append(sm.positions, v0, v1)
		sm.normals = append(sm.normals, n0, n1)
		sm.uvs = append(sm.uvs,
			math3d.Vec2{X: float32(frac), Y: 0},
			math3d.Vec2{X: float32(frac), Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sm.indices = append(sm.indices, a, d, c, a, c, b)
	}

	if cap0 && r0 > 1e-6 {
		negDir := math3d.Vec3{X: -dir.X, Y: -dir.Y, Z: -dir.Z}
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p0)
		sm.normals = append(sm.normals, negDir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * math.Pi * 2.0
			pt, _ := ringPt(p0, r0, ang)
			sm.positions = append(sm.positions, pt)
			sm.normals = append(sm.normals, negDir)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+2+uint32(i), cIdx+1+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := uint32(len(sm.positions))
		sm.positions = append(sm.positions, p1)
		sm.normals = append(sm.normals, dir)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := (float64(i) / float64(segs)) * math.Pi * 2.0
			pt, _ := ringPt(p1, r1, ang)
			sm.positions = append(sm.positions, pt)
			sm.normals = append(sm.normals, dir)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, cIdx, cIdx+1+uint32(i), cIdx+2+uint32(i))
		}
	}
}

// msktbAddSquareBeam adds a solid square-profile steel rail beam between p0 and p1.
func msktbAddSquareBeam(sm *msktbSubmesh, p0, p1 math3d.Vec3, w, h float64) {
	axis := msktbVecSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-6 {
		return
	}
	dir, ok := msktbVecNormalize(axis)
	if !ok {
		return
	}
	upRef := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.95 {
		upRef = math3d.Vec3{X: 1}
	}
	right, _ := msktbVecNormalize(msktbVecCross(dir, upRef))
	up, _ := msktbVecNormalize(msktbVecCross(right, dir))

	hw, hh := float32(w*0.5), float32(h*0.5)
	pt := func(base math3d.Vec3, rx, uy float32) math3d.Vec3 {
		return math3d.Vec3{
			X: base.X + right.X*rx + up.X*uy,
			Y: base.Y + right.Y*rx + up.Y*uy,
			Z: base.Z + right.Z*rx + up.Z*uy,
		}
	}

	a0 := pt(p0, -hw, -hh)
	a1 := pt(p0, hw, -hh)
	a2 := pt(p0, hw, hh)
	a3 := pt(p0, -hw, hh)

	b0 := pt(p1, -hw, -hh)
	b1 := pt(p1, hw, -hh)
	b2 := pt(p1, hw, hh)
	b3 := pt(p1, -hw, hh)

	msktbAddQuad(sm, a3, a2, b2, b3, 0, 0, w, length)
	msktbAddQuad(sm, a0, b0, b1, a1, 0, 0, w, length)
	msktbAddQuad(sm, a1, b1, b2, a2, 0, 0, h, length)
	msktbAddQuad(sm, a0, a3, b3, b0, 0, 0, h, length)
	msktbAddQuad(sm, a0, a1, a2, a3, 0, 0, w, h)
	msktbAddQuad(sm, b1, b0, b3, b2, 0, 0, w, h)
}

// msktbAddTorusArcXZ adds a horizontal curved pipe arc in the XZ plane around center.
func msktbAddTorusArcXZ(sm *msktbSubmesh, center math3d.Vec3, rMajor, rMinor, startAng, endAng float64, segMajor, segMinor int) {
	if segMajor < 2 || segMinor < 4 || rMajor <= 1e-5 || rMinor <= 1e-5 {
		return
	}
	base := uint32(len(sm.positions))
	for i := 0; i <= segMajor; i++ {
		u := float64(i) / float64(segMajor)
		ang := startAng + u*(endAng-startAng)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringCX := float64(center.X) + rMajor*ca
		ringCY := float64(center.Y)
		ringCZ := float64(center.Z) + rMajor*sa
		for j := 0; j <= segMinor; j++ {
			v := float64(j) / float64(segMinor)
			phi := v * math.Pi * 2.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := cp * ca
			ny := sp
			nz := cp * sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(ringCX + rMinor*nx),
				Y: float32(ringCY + rMinor*ny),
				Z: float32(ringCZ + rMinor*nz),
			})
			sm.normals = append(sm.normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(segMinor + 1)
	for i := 0; i < segMajor; i++ {
		for j := 0; j < segMinor; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sm.indices = append(sm.indices, a, c, b, a, d, c)
		}
	}
}

// msktbAddExtrudedProfileX extrudes a simple 2D (z, y) polygon along X from x0 to x1 with end caps.
func msktbAddExtrudedProfileX(sm *msktbSubmesh, poly [][2]float64, x0, x1 float64) {
	n := len(poly)
	if n < 3 || math.Abs(x1-x0) < 1e-6 {
		return
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	// Compute signed area in (z, y) to determine orientation.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, poly)
	if area < 0 {
		msktbReverse2D(pts)
	}

	// Side quads around perimeter.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := math3d.Vec3{X: float32(x0), Y: float32(pts[i][1]), Z: float32(pts[i][0])}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(pts[i][1]), Z: float32(pts[i][0])}
		p2 := math3d.Vec3{X: float32(x1), Y: float32(pts[j][1]), Z: float32(pts[j][0])}
		p3 := math3d.Vec3{X: float32(x0), Y: float32(pts[j][1]), Z: float32(pts[j][0])}
		msktbAddQuad(sm, p0, p1, p2, p3, 0, 0, x1-x0, math.Hypot(pts[j][0]-pts[i][0], pts[j][1]-pts[i][1]))
	}

	// Fan triangulation caps (convex/star-shaped profiles from centroid or vertex 0).
	for i := 1; i < n-1; i++ {
		a0 := math3d.Vec3{X: float32(x0), Y: float32(pts[0][1]), Z: float32(pts[0][0])}
		b0 := math3d.Vec3{X: float32(x0), Y: float32(pts[i][1]), Z: float32(pts[i][0])}
		c0 := math3d.Vec3{X: float32(x0), Y: float32(pts[i+1][1]), Z: float32(pts[i+1][0])}
		msktbAddTri(sm, a0, b0, c0, pts[0][0], pts[0][1], pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1])

		a1 := math3d.Vec3{X: float32(x1), Y: float32(pts[0][1]), Z: float32(pts[0][0])}
		b1 := math3d.Vec3{X: float32(x1), Y: float32(pts[i+1][1]), Z: float32(pts[i+1][0])}
		c1 := math3d.Vec3{X: float32(x1), Y: float32(pts[i][1]), Z: float32(pts[i][0])}
		msktbAddTri(sm, a1, b1, c1, pts[0][0], pts[0][1], pts[i+1][0], pts[i+1][1], pts[i][0], pts[i][1])
	}
}

// msktbAddExtrudedProfileZ extrudes a simple 2D (x, y) polygon along Z from z0 to z1 with end caps.
func msktbAddExtrudedProfileZ(sm *msktbSubmesh, poly [][2]float64, z0, z1 float64) {
	n := len(poly)
	if n < 3 || math.Abs(z1-z0) < 1e-6 {
		return
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, poly)
	if area < 0 {
		msktbReverse2D(pts)
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(z0)}
		p1 := math3d.Vec3{X: float32(pts[j][0]), Y: float32(pts[j][1]), Z: float32(z0)}
		p2 := math3d.Vec3{X: float32(pts[j][0]), Y: float32(pts[j][1]), Z: float32(z1)}
		p3 := math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(z1)}
		msktbAddQuad(sm, p0, p1, p2, p3, 0, 0, math.Hypot(pts[j][0]-pts[i][0], pts[j][1]-pts[i][1]), z1-z0)
	}

	for i := 1; i < n-1; i++ {
		a0 := math3d.Vec3{X: float32(pts[0][0]), Y: float32(pts[0][1]), Z: float32(z0)}
		b0 := math3d.Vec3{X: float32(pts[i+1][0]), Y: float32(pts[i+1][1]), Z: float32(z0)}
		c0 := math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(z0)}
		msktbAddTri(sm, a0, b0, c0, pts[0][0], pts[0][1], pts[i+1][0], pts[i+1][1], pts[i][0], pts[i][1])

		a1 := math3d.Vec3{X: float32(pts[0][0]), Y: float32(pts[0][1]), Z: float32(z1)}
		b1 := math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(z1)}
		c1 := math3d.Vec3{X: float32(pts[i+1][0]), Y: float32(pts[i+1][1]), Z: float32(z1)}
		msktbAddTri(sm, a1, b1, c1, pts[0][0], pts[0][1], pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1])
	}
}
