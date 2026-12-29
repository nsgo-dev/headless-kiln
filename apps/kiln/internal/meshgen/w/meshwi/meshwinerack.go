package meshwi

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
	mwnrDefaultPreset  = "cellar"
	mwnrDefaultScale   = 1.0
	mwnrDefaultRows    = 4
	mwnrDefaultCols    = 5
	mwnrDefaultFill    = 0.85
	mwnrDefaultGlasses = true
	mwnrDefaultSeed    = int64(1)

	mwnrMinRows = 2
	mwnrMaxRows = 6
	mwnrMinCols = 3
	mwnrMaxCols = 8
	mwnrMinFill = 0.2
	mwnrMaxFill = 1.0
)

var MeshwinerackCommand = &clikit.Command{
	Name:    "meshwinerack",
	Summary: "Generate procedural wine-rack, cellar unit, iron cage, barrel bar, wine cooler, and countertop rack GLBs",
	Define:  mwnrDefine,
}

type mwnrOptions struct {
	Preset  string
	Scale   float64
	Rows    int
	Cols    int
	Fill    float64
	Glasses bool
	Finish  string
	Seed    int64
}

type mwnrReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	Rows       int        `json:"rows"`
	Cols       int        `json:"cols"`
	Fill       float64    `json:"fill"`
	Glasses    bool       `json:"glasses"`
	Seed       int64      `json:"seed"`
	Bottles    int        `json:"bottles"`
	GlassCount int        `json:"glassCount"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mwnrResult struct {
	clikit.Result
	mwnrReport
}

func mwnrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		rows    int
		cols    int
		fill    float64
		glasses bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwnrDefaultPreset, "wine rack `style`: cellar, diamond, iron, barrel, cooler, or counter")
	fs.Float64Var(&scale, "scale", mwnrDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&rows, "rows", mwnrDefaultRows, "number of bottle `tiers` (2..6)")
	fs.IntVar(&cols, "cols", mwnrDefaultCols, "number of bottle `columns` (3..8)")
	fs.Float64Var(&fill, "fill", mwnrDefaultFill, "fraction of slots stocked with wine `bottles` (0.2..1.0)")
	fs.BoolVar(&glasses, "glasses", mwnrDefaultGlasses, "include stemmed wine glasses where supported")
	fs.StringVar(&finish, "finish", "", "frame `finish`: oak, walnut, iron, steel, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwnrDefaultSeed, "deterministic PRNG `seed` for bottle placement and bottle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh winerack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh winerack needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwnrValidPreset(preset) {
			return clikit.Usagef("-style must be cellar, diamond, iron, barrel, cooler, or counter, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if rows < mwnrMinRows || rows > mwnrMaxRows {
			return clikit.Usagef("-rows must be in [%d, %d], got %d", mwnrMinRows, mwnrMaxRows, rows)
		}
		if cols < mwnrMinCols || cols > mwnrMaxCols {
			return clikit.Usagef("-cols must be in [%d, %d], got %d", mwnrMinCols, mwnrMaxCols, cols)
		}
		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < mwnrMinFill || fill > mwnrMaxFill {
			return clikit.Usagef("-fill must be finite and in [%.1f, %.1f], got %v", mwnrMinFill, mwnrMaxFill, fill)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwnrValidFinish(finish) {
			return clikit.Usagef("-finish must be oak, walnut, iron, steel, or weathered, got %q", finish)
		}

		opts := mwnrOptions{
			Preset:  preset,
			Scale:   scale,
			Rows:    rows,
			Cols:    cols,
			Fill:    fill,
			Glasses: glasses,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mwnrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwnrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwinerack"},
			mwnrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, rows=%d, cols=%d, bottles=%d, glasses=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Rows, rep.Cols, rep.Bottles, rep.GlassCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwnrValidPreset(p string) bool {
	switch p {
	case "cellar", "diamond", "iron", "barrel", "cooler", "counter":
		return true
	default:
		return false
	}
}

func mwnrValidFinish(f string) bool {
	switch f {
	case "oak", "walnut", "iron", "steel", "weathered":
		return true
	default:
		return false
	}
}

func mwnrDefaultFinishForPreset(preset string) string {
	switch preset {
	case "cellar":
		return "walnut"
	case "diamond":
		return "oak"
	case "iron":
		return "iron"
	case "barrel":
		return "weathered"
	case "cooler":
		return "steel"
	case "counter":
		return "oak"
	default:
		return "oak"
	}
}

type mwnrMatDef struct {
	name        string
	color       [4]float32
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

func mwnrFrameMaterial(finish string) (mwnrMatDef, mwnrMatDef) {
	switch finish {
	case "walnut":
		return mwnrMatDef{
			name:      "rack_walnut",
			color:     [4]float32{0.22, 0.13, 0.08, 1},
			roughness: 0.62,
			metallic:  0.0,
		}, mwnrMatDef{
			name:      "hardware_bronze",
			color:     [4]float32{0.34, 0.27, 0.16, 1},
			roughness: 0.42,
			metallic:  0.78,
		}
	case "iron":
		return mwnrMatDef{
			name:      "rack_wrought_iron",
			color:     [4]float32{0.14, 0.14, 0.15, 1},
			roughness: 0.50,
			metallic:  0.84,
		}, mwnrMatDef{
			name:      "hardware_brass",
			color:     [4]float32{0.66, 0.50, 0.22, 1},
			roughness: 0.34,
			metallic:  0.88,
		}
	case "steel":
		return mwnrMatDef{
			name:      "rack_brushed_steel",
			color:     [4]float32{0.68, 0.71, 0.74, 1},
			roughness: 0.28,
			metallic:  0.90,
		}, mwnrMatDef{
			name:      "shelf_beech_wood",
			color:     [4]float32{0.58, 0.41, 0.24, 1},
			roughness: 0.58,
			metallic:  0.0,
		}
	case "weathered":
		return mwnrMatDef{
			name:      "rack_weathered_oak",
			color:     [4]float32{0.30, 0.21, 0.14, 1},
			roughness: 0.78,
			metallic:  0.0,
		}, mwnrMatDef{
			name:      "hardware_forged_iron",
			color:     [4]float32{0.16, 0.15, 0.15, 1},
			roughness: 0.55,
			metallic:  0.82,
		}
	default: // oak
		return mwnrMatDef{
			name:      "rack_stained_oak",
			color:     [4]float32{0.44, 0.28, 0.15, 1},
			roughness: 0.60,
			metallic:  0.0,
		}, mwnrMatDef{
			name:      "hardware_iron",
			color:     [4]float32{0.20, 0.19, 0.19, 1},
			roughness: 0.48,
			metallic:  0.80,
		}
	}
}

// mwnrRNG is a deterministic splitmix64 PRNG.
type mwnrRNG struct {
	state uint64
}

func mwnrNewRNG(seed int64) *mwnrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mwnrRNG{state: s}
}

func (r *mwnrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwnrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

type mwnrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwnrSubmesh) addVertex(pos, nrm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, nrm)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mwnrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwnrSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

type mwnrBuilder struct {
	frame       *mwnrSubmesh
	accent      *mwnrSubmesh
	bottleGreen *mwnrSubmesh
	bottleAmber *mwnrSubmesh
	foilRed     *mwnrSubmesh
	foilGold    *mwnrSubmesh
	labelPaper  *mwnrSubmesh
	cork        *mwnrSubmesh
	glassware   *mwnrSubmesh
	ledLight    *mwnrSubmesh

	bottles    int
	glassCount int
	rng        *mwnrRNG
}

func mwnrNewBuilder(seed int64) *mwnrBuilder {
	return &mwnrBuilder{
		frame:       &mwnrSubmesh{},
		accent:      &mwnrSubmesh{},
		bottleGreen: &mwnrSubmesh{},
		bottleAmber: &mwnrSubmesh{},
		foilRed:     &mwnrSubmesh{},
		foilGold:    &mwnrSubmesh{},
		labelPaper:  &mwnrSubmesh{},
		cork:        &mwnrSubmesh{},
		glassware:   &mwnrSubmesh{},
		ledLight:    &mwnrSubmesh{},
		rng:         mwnrNewRNG(seed),
	}
}

func (b *mwnrBuilder) allSubmeshes() []*mwnrSubmesh {
	return []*mwnrSubmesh{
		b.frame, b.accent, b.bottleGreen, b.bottleAmber,
		b.foilRed, b.foilGold, b.labelPaper, b.cork,
		b.glassware, b.ledLight,
	}
}

// mwnrBuild constructs the procedural wine rack scene and summary report.
func mwnrBuild(opts mwnrOptions) (*scenemodel.Built, mwnrReport, error) {
	if !mwnrValidPreset(opts.Preset) {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: invalid style %q", opts.Preset)
	}
	finish := opts.Finish
	if finish == "" {
		finish = mwnrDefaultFinishForPreset(opts.Preset)
	}
	if !mwnrValidFinish(finish) {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: invalid finish %q", finish)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: invalid scale %v", opts.Scale)
	}
	if opts.Rows < mwnrMinRows || opts.Rows > mwnrMaxRows {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: rows %d out of range", opts.Rows)
	}
	if opts.Cols < mwnrMinCols || opts.Cols > mwnrMaxCols {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: cols %d out of range", opts.Cols)
	}
	if math.IsNaN(opts.Fill) || math.IsInf(opts.Fill, 0) || opts.Fill < mwnrMinFill || opts.Fill > mwnrMaxFill {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: fill %v out of range", opts.Fill)
	}

	b := mwnrNewBuilder(opts.Seed)
	switch opts.Preset {
	case "cellar":
		mwnrBuildCellar(b, opts)
	case "diamond":
		mwnrBuildDiamond(b, opts)
	case "iron":
		mwnrBuildIron(b, opts)
	case "barrel":
		mwnrBuildBarrel(b, opts)
	case "cooler":
		mwnrBuildCooler(b, opts)
	case "counter":
		mwnrBuildCounter(b, opts)
	}

	// Ground strictly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mwnrReport{}, errors.New("gen mesh winerack: generated empty geometry")
	}

	s32 := float32(opts.Scale)
	yShift := float32(minY)
	for _, sm := range b.allSubmeshes() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: p.X * s32,
				Y: (p.Y - yShift) * s32,
				Z: p.Z * s32,
			}
		}
	}

	frameMat, accentMat := mwnrFrameMaterial(finish)
	glassColor := [4]float32{0.86, 0.93, 0.95, 0.34}
	if opts.Preset == "cooler" {
		glassColor = [4]float32{0.18, 0.24, 0.28, 0.42}
	}

	specs := []struct {
		sub *mwnrSubmesh
		mat mwnrMatDef
	}{
		{b.frame, frameMat},
		{b.accent, accentMat},
		{b.bottleGreen, mwnrMatDef{
			name:      "bottle_emerald_glass",
			color:     [4]float32{0.06, 0.24, 0.12, 1},
			roughness: 0.12,
			metallic:  0.05,
		}},
		{b.bottleAmber, mwnrMatDef{
			name:      "bottle_amber_glass",
			color:     [4]float32{0.34, 0.16, 0.05, 1},
			roughness: 0.14,
			metallic:  0.04,
		}},
		{b.foilRed, mwnrMatDef{
			name:      "capsule_crimson_foil",
			color:     [4]float32{0.58, 0.09, 0.11, 1},
			roughness: 0.26,
			metallic:  0.76,
		}},
		{b.foilGold, mwnrMatDef{
			name:      "capsule_gold_foil",
			color:     [4]float32{0.82, 0.65, 0.24, 1},
			roughness: 0.24,
			metallic:  0.84,
		}},
		{b.labelPaper, mwnrMatDef{
			name:      "bottle_parchment_label",
			color:     [4]float32{0.91, 0.87, 0.76, 1},
			roughness: 0.82,
			metallic:  0.0,
		}},
		{b.cork, mwnrMatDef{
			name:      "natural_cork",
			color:     [4]float32{0.66, 0.50, 0.33, 1},
			roughness: 0.90,
			metallic:  0.0,
		}},
		{b.glassware, mwnrMatDef{
			name:        "stemmed_glass",
			color:       glassColor,
			roughness:   0.06,
			metallic:    0.0,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		}},
		{b.ledLight, mwnrMatDef{
			name:      "cooler_warm_led",
			color:     [4]float32{1.0, 0.86, 0.62, 1},
			roughness: 0.20,
			metallic:  0.0,
			emissive:  math3d.Vec3{X: 2.4, Y: 1.75, Z: 0.95},
		}},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		matNames = append(matNames, sp.mat.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: sp.mat.name,
				BaseColor: math3d.Vec4{
					X: sp.mat.color[0],
					Y: sp.mat.color[1],
					Z: sp.mat.color[2],
					W: sp.mat.color[3],
				},
				Roughness:   sp.mat.roughness,
				Metallic:    sp.mat.metallic,
				Emissive:    sp.mat.emissive,
				AlphaMode:   sp.mat.alphaMode,
				DoubleSided: sp.mat.doubleSided || sp.mat.name == "hardware_forged_iron" || sp.mat.name == "rack_weathered_oak",
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("winerack")
	if err := root.AddChild(node); err != nil {
		return nil, mwnrReport{}, fmt.Errorf("gen mesh winerack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"winerack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "winerack",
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

	rep := mwnrReport{
		Preset:     opts.Preset,
		Finish:     finish,
		Scale:      opts.Scale,
		Rows:       opts.Rows,
		Cols:       opts.Cols,
		Fill:       opts.Fill,
		Glasses:    opts.Glasses,
		Seed:       opts.Seed,
		Bottles:    b.bottles,
		GlassCount: b.glassCount,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mwnrCleanVec3(bMin),
		BoundsMax:  mwnrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwnrWriteGLB(outPath string, opts mwnrOptions) (mwnrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwnrReport{}, errors.New("gen mesh winerack: output path is required")
	}
	built, rep, err := mwnrBuild(opts)
	if err != nil {
		return mwnrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwnrReport{}, fmt.Errorf("gen mesh winerack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwnrReport{}, fmt.Errorf("gen mesh winerack: mkdir: %w", err)
	}
	if err := mwnrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwnrReport{}, fmt.Errorf("gen mesh winerack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwnrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwinerack-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mwnrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Preset Builders
// ============================================================================

// mwnrBuildCellar builds a tall rustic dark-oak grid cellar wine rack with
// individual bottle bays, upper angled tasting shelf, and lower diamond bin.
func mwnrBuildCellar(b *mwnrBuilder, opts mwnrOptions) {
	cellW := 0.115
	cellH := 0.115
	depth := 0.34
	wallT := 0.032
	divT := 0.014

	innerW := float64(opts.Cols) * cellW
	totalW := innerW + 2*wallT

	plinthH := 0.09
	diamondH := 0.42
	midRailH := 0.032
	gridH := float64(opts.Rows) * cellH
	displayGapH := 0.36
	crownH := 0.055

	yDiamond0 := plinthH
	yGrid0 := yDiamond0 + diamondH + midRailH
	yDisplay0 := yGrid0 + gridH + midRailH
	yTop := yDisplay0 + displayGapH

	// Base plinth with stepped molding.
	mwnrAddBox(b.frame, 0, plinthH*0.5, 0, totalW+0.025, plinthH, depth+0.02)
	mwnrAddBox(b.frame, 0, plinthH+0.01, 0.005, totalW+0.01, 0.02, depth+0.01)

	// Left, right, and back cabinet panels.
	sideH := yTop - plinthH
	mwnrAddBox(b.frame, -innerW*0.5-wallT*0.5, plinthH+sideH*0.5, 0, wallT, sideH, depth)
	mwnrAddBox(b.frame, innerW*0.5+wallT*0.5, plinthH+sideH*0.5, 0, wallT, sideH, depth)
	mwnrAddBox(b.frame, 0, plinthH+sideH*0.5, -depth*0.5+0.01, innerW+wallT, sideH, 0.02)

	// Horizontal divider shelves.
	mwnrAddBox(b.frame, 0, yGrid0-midRailH*0.5, 0, innerW, midRailH, depth-0.01)
	mwnrAddBox(b.frame, 0, yDisplay0-midRailH*0.5, 0, innerW, midRailH, depth-0.01)

	// Molded crown cornice at top.
	mwnrAddBox(b.frame, 0, yTop+crownH*0.3, 0.006, totalW+0.02, crownH*0.6, depth+0.02)
	mwnrAddBox(b.frame, 0, yTop+crownH*0.8, 0.014, totalW+0.05, crownH*0.45, depth+0.04)

	// Decorative metal corner brackets on cabinet face.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (totalW*0.5 - 0.018)
		mwnrAddBox(b.accent, bx, yGrid0-midRailH*0.5, depth*0.5+0.003, 0.036, 0.026, 0.008)
		mwnrAddBox(b.accent, bx, yDisplay0-midRailH*0.5, depth*0.5+0.003, 0.036, 0.026, 0.008)
	}

	// Lower diamond bin X-dividers + stacked horizontal bottles.
	diagLen := math.Hypot(innerW-0.02, diamondH-0.02)
	diagAngle := math.Atan2(diamondH-0.02, innerW-0.02)
	yDiaMid := yDiamond0 + diamondH*0.5
	mwnrAddRotBox(b.frame, 0, yDiaMid, 0.005, diagLen, 0.018, depth-0.04, 0, 0, diagAngle)
	mwnrAddRotBox(b.frame, 0, yDiaMid, 0.005, diagLen, 0.018, depth-0.04, 0, 0, -diagAngle)

	// Populate lower diamond bin quadrants (bottom, left, right) with pyramid-stacked bottles.
	diaSlots := [][2]float64{
		{-0.085, yDiamond0 + 0.055},
		{0.0, yDiamond0 + 0.055},
		{0.085, yDiamond0 + 0.055},
		{-0.042, yDiamond0 + 0.130},
		{0.042, yDiamond0 + 0.130},
		{-innerW * 0.32, yDiaMid - 0.04},
		{-innerW * 0.32, yDiaMid + 0.045},
		{innerW * 0.32, yDiaMid - 0.04},
		{innerW * 0.32, yDiaMid + 0.045},
	}
	for _, ds := range diaSlots {
		if math.Abs(ds[0]) < innerW*0.44 && b.rng.float64() <= opts.Fill {
			mwnrAddHorizontalBottle(b, ds[0], ds[1], 0.02, 1.0)
		}
	}

	// Main cubby grid: vertical dividers, horizontal rails, and scalloped cradles.
	for c := 1; c < opts.Cols; c++ {
		x := -innerW*0.5 + float64(c)*cellW
		mwnrAddBox(b.frame, x, yGrid0+gridH*0.5, 0.005, divT, gridH, depth-0.03)
	}
	for r := 1; r < opts.Rows; r++ {
		y := yGrid0 + float64(r)*cellH
		// Front and rear cradle rails per tier.
		mwnrAddBox(b.frame, 0, y, depth*0.30, innerW, divT, 0.026)
		mwnrAddBox(b.frame, 0, y, -depth*0.28, innerW, divT, 0.026)
	}

	// Populate individual cubbies deterministically.
	for r := 0; r < opts.Rows; r++ {
		for c := 0; c < opts.Cols; c++ {
			if b.rng.float64() > opts.Fill {
				continue
			}
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := yGrid0 + float64(r)*cellH + 0.046
			zOff := 0.015 + (b.rng.float64()-0.5)*0.016
			mwnrAddHorizontalBottle(b, cx, cy, zOff, 1.0)
		}
	}

	// Upper angled tasting/display shelf with raised bottle stop lip.
	shelfTilt := 0.34 // ~19.5 degrees tilted toward front
	mwnrAddRotBox(b.frame, 0, yDisplay0+0.055, 0.0, innerW-0.01, 0.022, depth*0.72, shelfTilt, 0, 0)
	mwnrAddBox(b.frame, 0, yDisplay0+0.024, depth*0.34, innerW-0.01, 0.036, 0.018)

	// Place showcase tilted bottles on the display shelf.
	showCount := opts.Cols - 1
	if showCount < 2 {
		showCount = 2
	}
	for i := 0; i < showCount; i++ {
		if b.rng.float64() > math.Min(1.0, opts.Fill+0.15) {
			continue
		}
		t := (float64(i) + 0.5) / float64(showCount)
		sx := -innerW*0.42 + t*innerW*0.84
		// Bottle lies along tilted shelf sloping upward toward the back.
		dir := math3d.Vec3{X: 0, Y: float32(math.Sin(shelfTilt)), Z: float32(-math.Cos(shelfTilt))}
		mwnrAddBottleOriented(b, math3d.Vec3{X: float32(sx), Y: float32(yDisplay0 + 0.058), Z: float32(depth * 0.25)}, dir, 0.96)
	}

	// Optional stemmed wine glasses on the top cornice / tasting ledge.
	if opts.Glasses {
		gCount := 2
		if opts.Cols >= 6 {
			gCount = 3
		}
		for i := 0; i < gCount; i++ {
			t := (float64(i) + 0.5) / float64(gCount)
			gx := -innerW*0.35 + t*innerW*0.70
			mwnrAddWineGlass(b, gx, yTop+crownH*1.02, 0.02, true, 1.0)
		}
	}
}

// mwnrBuildDiamond builds a classic winery X-lattice diamond-bin timber wall rack.
func mwnrBuildDiamond(b *mwnrBuilder, opts mwnrOptions) {
	binSize := 0.28
	depth := 0.31
	frameT := 0.036
	slatT := 0.016

	innerW := float64(opts.Cols) * binSize * 0.72
	innerH := float64(opts.Rows) * binSize * 0.80
	totalW := innerW + 2*frameT
	baseH := 0.07

	// Base skirt & top display ledge.
	mwnrAddBox(b.frame, 0, baseH*0.5, 0, totalW+0.02, baseH, depth+0.02)
	mwnrAddBox(b.frame, 0, baseH+innerH+frameT*0.5, 0.008, totalW+0.04, frameT, depth+0.03)

	// Side timber stiles & slatted back panel.
	mwnrAddBox(b.frame, -innerW*0.5-frameT*0.5, baseH+innerH*0.5, 0, frameT, innerH, depth)
	mwnrAddBox(b.frame, innerW*0.5+frameT*0.5, baseH+innerH*0.5, 0, frameT, innerH, depth)
	mwnrAddBox(b.frame, 0, baseH+innerH*0.5, -depth*0.5+0.009, innerW+frameT, innerH, 0.018)

	// Iron corner straps on timber perimeter.
	for _, sx := range []float64{-1, 1} {
		for _, y := range []float64{baseH + 0.04, baseH + innerH - 0.04} {
			mwnrAddBox(b.accent, sx*(totalW*0.5-0.018), y, depth*0.5+0.003, 0.036, 0.045, 0.008)
		}
	}

	// Build diamond X-lattice slats clipped to the interior rectangle.
	cellW := innerW / float64(opts.Cols)
	cellH := innerH / float64(opts.Rows)
	diagLen := math.Hypot(cellW, cellH)
	angle := math.Atan2(cellH, cellW)

	for r := 0; r < opts.Rows; r++ {
		for c := 0; c < opts.Cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := baseH + (float64(r)+0.5)*cellH
			mwnrAddRotBox(b.frame, cx, cy, 0.006, diagLen, slatT, depth-0.03, 0, 0, angle)
			mwnrAddRotBox(b.frame, cx, cy, 0.006, diagLen, slatT, depth-0.03, 0, 0, -angle)

			// Stock up to 2 bottles per diamond bay (top/bottom triangles or center-left/right).
			offsets := [][2]float64{
				{0, -cellH * 0.27},
				{0, cellH * 0.27},
			}
			for _, off := range offsets {
				if b.rng.float64() <= opts.Fill {
					mwnrAddHorizontalBottle(b, cx+off[0], cy+off[1], 0.015, 0.94)
				}
			}
		}
	}

	// Optional stemmed wine glasses on top tasting ledge.
	if opts.Glasses {
		yLedge := baseH + innerH + frameT
		for i := 0; i < 3; i++ {
			gx := -innerW*0.30 + float64(i)*innerW*0.30
			mwnrAddWineGlass(b, gx, yLedge, 0.01, true, 1.0)
		}
	}
}

// mwnrBuildIron builds a scrolled wrought-iron French bistro standing wine cage
// with an arched crest, latched lattice gate, and curved bottle cradles.
func mwnrBuildIron(b *mwnrBuilder, opts mwnrOptions) {
	slotW := 0.11
	tierH := 0.135
	depth := 0.34
	postT := 0.022

	innerW := float64(opts.Cols) * slotW
	totalW := innerW + 2*postT
	footH := 0.075
	bodyH := float64(opts.Rows)*tierH + 0.14
	yBase := footH
	yTop := yBase + bodyH

	// Four corner square-tube wrought-iron posts + scrolled feet + finial balls.
	corners := [][2]float64{
		{-totalW * 0.5, -depth * 0.5},
		{totalW * 0.5, -depth * 0.5},
		{-totalW * 0.5, depth * 0.5},
		{totalW * 0.5, depth * 0.5},
	}
	for _, pt := range corners {
		mwnrAddBox(b.frame, pt[0], yBase+bodyH*0.5, pt[1], postT, bodyH, postT)
		// Flared foot pad.
		mwnrAddBox(b.frame, pt[0], footH*0.5, pt[1], postT*1.4, footH, postT*1.4)
		mwnrAddBox(b.frame, pt[0], 0.012, pt[1], postT*2.2, 0.024, postT*2.2)
		// Finial spire cap.
		mwnrAddCylinder(b.accent, pt[0], yTop, pt[1], pt[0], yTop+0.045, pt[1], 0.018, 0.004, 10, true, true)
	}

	// Bottom and top perimeter iron rails.
	for _, y := range []float64{yBase + 0.015, yTop - 0.012} {
		mwnrAddBox(b.frame, 0, y, -depth*0.5, totalW, 0.018, 0.018)
		mwnrAddBox(b.frame, 0, y, depth*0.5, totalW, 0.018, 0.018)
		mwnrAddBox(b.frame, -totalW*0.5, y, 0, 0.018, 0.018, depth)
		mwnrAddBox(b.frame, totalW*0.5, y, 0, 0.018, 0.018, depth)
	}

	// Side and back lattice bars.
	for _, sx := range []float64{-totalW * 0.5, totalW * 0.5} {
		mwnrAddCylinder(b.frame, sx, yBase, -depth*0.18, sx, yTop, -depth*0.18, 0.006, 0.006, 8, true, true)
		mwnrAddCylinder(b.frame, sx, yBase, depth*0.18, sx, yTop, depth*0.18, 0.006, 0.006, 8, true, true)
	}
	for c := 1; c < opts.Cols; c++ {
		bx := -innerW*0.5 + float64(c)*slotW
		mwnrAddCylinder(b.frame, bx, yBase, -depth*0.5, bx, yTop, -depth*0.5, 0.006, 0.006, 8, true, true)
	}

	// Arched wrought-iron crown crest with S-scroll flourishes.
	archSegs := 14
	archH := math.Min(0.24, totalW*0.30)
	for _, z := range []float64{-depth * 0.5, depth * 0.5} {
		for i := 0; i < archSegs; i++ {
			t0 := float64(i) / float64(archSegs)
			t1 := float64(i+1) / float64(archSegs)
			a0 := math.Pi * (1.0 - t0)
			a1 := math.Pi * (1.0 - t1)
			x0 := math.Cos(a0) * (totalW * 0.5)
			y0 := yTop + math.Sin(a0)*archH
			x1 := math.Cos(a1) * (totalW * 0.5)
			y1 := yTop + math.Sin(a1)*archH
			mwnrAddCylinder(b.frame, x0, y0, z, x1, y1, z, 0.010, 0.010, 8, true, true)
		}
	}
	// Crown ridge bar + central decorative medallion.
	mwnrAddCylinder(b.frame, 0, yTop+archH, -depth*0.5, 0, yTop+archH, depth*0.5, 0.009, 0.009, 8, true, true)
	mwnrAddCylinder(b.accent, 0, yTop+archH*0.52, depth*0.5-0.01, 0, yTop+archH*0.52, depth*0.5+0.012, 0.042, 0.042, 14, true, true)
	// Decorative scroll ribs inside front arch.
	for _, sx := range []float64{-1, 1} {
		mwnrAddRotBox(b.frame, sx*totalW*0.22, yTop+archH*0.38, depth*0.5, totalW*0.26, 0.010, 0.010, 0, 0, sx*0.42)
	}

	// Bottle cradle rails + curved cradle loops per tier & column.
	for r := 0; r < opts.Rows; r++ {
		ty := yBase + 0.08 + float64(r)*tierH
		// Front neck rail & rear body rail.
		mwnrAddCylinder(b.frame, -totalW*0.5, ty, depth*0.22, totalW*0.5, ty, depth*0.22, 0.007, 0.007, 8, true, true)
		mwnrAddCylinder(b.frame, -totalW*0.5, ty-0.012, -depth*0.22, totalW*0.5, ty-0.012, -depth*0.22, 0.007, 0.007, 8, true, true)

		for c := 0; c < opts.Cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*slotW
			// Small U-cradle brackets.
			mwnrAddBox(b.frame, cx-0.034, ty+0.012, depth*0.22, 0.008, 0.026, 0.012)
			mwnrAddBox(b.frame, cx+0.034, ty+0.012, depth*0.22, 0.008, 0.026, 0.012)
			if b.rng.float64() <= opts.Fill {
				mwnrAddHorizontalBottle(b, cx, ty+0.036, 0.0, 0.96)
			}
		}
	}

	// Hinged front wrought-iron lattice gate (latched slightly proud of front rails).
	gateZ := depth*0.5 + 0.016
	gateH := bodyH - 0.06
	gateY := yBase + 0.03 + gateH*0.5
	// Gate outer frame.
	mwnrAddBox(b.frame, -innerW*0.5, gateY, gateZ, 0.014, gateH, 0.014)
	mwnrAddBox(b.frame, innerW*0.5, gateY, gateZ, 0.014, gateH, 0.014)
	mwnrAddBox(b.frame, 0, yBase+0.03, gateZ, innerW, 0.014, 0.014)
	mwnrAddBox(b.frame, 0, yTop-0.03, gateZ, innerW, 0.014, 0.014)
	// Vertical gate pickets.
	for c := 1; c < opts.Cols; c++ {
		gx := -innerW*0.5 + float64(c)*slotW
		mwnrAddCylinder(b.frame, gx, yBase+0.03, gateZ, gx, yTop-0.03, gateZ, 0.005, 0.005, 8, true, true)
	}
	// Brass hinges on left & latch plate + lock handle on right.
	for _, hy := range []float64{yBase + 0.16, yTop - 0.16} {
		mwnrAddCylinder(b.accent, -innerW*0.5-0.008, hy-0.02, gateZ-0.008, -innerW*0.5-0.008, hy+0.02, gateZ-0.008, 0.010, 0.010, 8, true, true)
	}
	mwnrAddBox(b.accent, innerW*0.5-0.012, gateY, gateZ+0.010, 0.048, 0.075, 0.014)
	mwnrAddCylinder(b.accent, innerW*0.5-0.024, gateY-0.02, gateZ+0.022, innerW*0.5-0.024, gateY+0.02, gateZ+0.022, 0.008, 0.008, 8, true, true)

	// Optional hanging stemware rack under top arch.
	if opts.Glasses {
		railY := yTop - 0.024
		gCount := 3
		if opts.Cols < 4 {
			gCount = 2
		}
		for i := 0; i < gCount; i++ {
			t := (float64(i) + 0.5) / float64(gCount)
			gx := -innerW*0.36 + t*innerW*0.72
			mwnrAddBox(b.frame, gx-0.018, railY, 0, 0.008, 0.008, depth*0.76)
			mwnrAddBox(b.frame, gx+0.018, railY, 0, 0.008, 0.008, depth*0.76)
			mwnrAddWineGlass(b, gx, railY-0.006, 0.0, false, 0.92)
		}
	}
}

// mwnrBuildBarrel builds a repurposed oak wine barrel with an arched front cutaway,
// interior bottle shelving, forged iron hoops, and hanging stemmed wine glasses.
func mwnrBuildBarrel(b *mwnrBuilder, opts mwnrOptions) {
	height := 0.94
	endR := 0.29
	bellyR := 0.355
	wallT := 0.028
	segs := 28

	// Coopered oak barrel shell with front arched cutaway (angles around +Z open).
	mwnrAddCutawayBarrel(b.frame, height, endR, bellyR, wallT, segs)

	// Bottom solid floor disc + top oak serving tabletop lid with beveled lip.
	mwnrAddCylinder(b.frame, 0, 0.0, 0, 0, 0.032, 0, endR-0.004, endR-0.004, segs, true, true)
	mwnrAddCylinder(b.frame, 0, height-0.034, 0, 0, height, 0, endR+0.012, endR+0.018, segs, true, true)

	// Forged iron barrel hoops (full rings at top/bottom, open-front C-bands around cutaway).
	hoopFracs := []float64{0.06, 0.22, 0.78, 0.94}
	for idx, f := range hoopFracs {
		y := f * height
		r := mwnrBarrelRadiusAt(f, endR, bellyR) + 0.004
		isFull := idx == 0 || idx == len(hoopFracs)-1
		mwnrAddBarrelHoop(b.accent, y, r, 0.032, 0.007, segs, isFull)
	}

	// Interior oak shelves (adapt rows into 2..4 comfortable tiers inside the barrel).
	tiers := opts.Rows
	if tiers > 4 {
		tiers = 4
	}
	yShelfMin := 0.14
	yShelfMax := height - 0.24
	if !opts.Glasses {
		yShelfMax = height - 0.14
	}
	stepY := (yShelfMax - yShelfMin) / float64(tiers)
	bottlesPerRow := opts.Cols
	if bottlesPerRow > 5 {
		bottlesPerRow = 5
	}

	for r := 0; r < tiers; r++ {
		sy := yShelfMin + float64(r)*stepY
		f := sy / height
		innerR := mwnrBarrelRadiusAt(f, endR, bellyR) - wallT - 0.008
		shelfW := innerR * 1.72
		shelfD := innerR * 1.45
		mwnrAddBox(b.frame, 0, sy, -0.02, shelfW, 0.020, shelfD)

		// Place horizontal wine bottles resting on this barrel shelf.
		for c := 0; c < bottlesPerRow; c++ {
			if b.rng.float64() > opts.Fill {
				continue
			}
			t := (float64(c) + 0.5) / float64(bottlesPerRow)
			bx := -shelfW*0.42 + t*shelfW*0.84
			mwnrAddHorizontalBottle(b, bx, sy+0.048, 0.01, 0.88)
		}
	}

	// Overhead hanging stemware rack inside the top of the barrel + standing glasses on top lid.
	if opts.Glasses {
		railY := height - 0.048
		for _, gx := range []float64{-0.11, 0.0, 0.11} {
			mwnrAddBox(b.accent, gx-0.016, railY, -0.02, 0.008, 0.008, 0.28)
			mwnrAddBox(b.accent, gx+0.016, railY, -0.02, 0.008, 0.008, 0.28)
			mwnrAddWineGlass(b, gx, railY-0.005, 0.02, false, 0.85)
		}
		// Two tasting glasses standing on the barrel tabletop.
		mwnrAddWineGlass(b, -0.10, height, 0.04, true, 0.96)
		mwnrAddWineGlass(b, 0.10, height, -0.03, true, 0.96)
	}
}

// mwnrBuildCooler builds a modern stainless-steel and tinted-glass dual-zone
// wine refrigerator with warm interior LED strips and wooden pull-out bottle slides.
func mwnrBuildCooler(b *mwnrBuilder, opts mwnrOptions) {
	slotW := 0.105
	shelfH := 0.13
	depth := 0.54
	wallT := 0.042

	innerW := float64(opts.Cols)*slotW + 0.05
	totalW := innerW + 2*wallT
	toeKickH := 0.095
	innerH := float64(opts.Rows)*shelfH + 0.18
	totalH := toeKickH + innerH + wallT*2

	// Leveling feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwnrAddCylinder(b.frame,
				sx*(totalW*0.5-0.05), 0, sz*(depth*0.5-0.05),
				sx*(totalW*0.5-0.05), 0.022, sz*(depth*0.5-0.05),
				0.022, 0.020, 10, true, true)
		}
	}

	// Lower vented toe-kick grille.
	mwnrAddBox(b.frame, 0, 0.022+(toeKickH-0.022)*0.5, -0.015, totalW-0.02, toeKickH-0.022, depth-0.03)
	for i := 0; i < 4; i++ {
		gy := 0.036 + float64(i)*0.014
		mwnrAddBox(b.accent, 0, gy, depth*0.5-0.024, totalW-0.08, 0.005, 0.010)
	}

	// Outer stainless-steel cabinet shell (left, right, top, bottom, back).
	yCab0 := toeKickH
	mwnrAddBox(b.frame, 0, yCab0+wallT*0.5, 0, totalW, wallT, depth)
	mwnrAddBox(b.frame, 0, totalH-wallT*0.5, 0, totalW, wallT, depth)
	mwnrAddBox(b.frame, -innerW*0.5-wallT*0.5, yCab0+wallT+innerH*0.5, 0, wallT, innerH, depth)
	mwnrAddBox(b.frame, innerW*0.5+wallT*0.5, yCab0+wallT+innerH*0.5, 0, wallT, innerH, depth)
	mwnrAddBox(b.frame, 0, yCab0+wallT+innerH*0.5, -depth*0.5+wallT*0.5, innerW, innerH, wallT)

	// Warm interior vertical LED light strips along front-left and front-right inner walls + top strip.
	mwnrAddBox(b.ledLight, -innerW*0.5+0.008, yCab0+wallT+innerH*0.5, depth*0.30, 0.012, innerH-0.06, 0.016)
	mwnrAddBox(b.ledLight, innerW*0.5-0.008, yCab0+wallT+innerH*0.5, depth*0.30, 0.012, innerH-0.06, 0.016)
	mwnrAddBox(b.ledLight, 0, totalH-wallT-0.008, depth*0.24, innerW-0.06, 0.012, 0.018)

	// Dual-zone thermal divider bar + illuminated digital temperature control strip.
	splitRow := opts.Rows / 2
	yZone := yCab0 + wallT + 0.04 + float64(splitRow)*shelfH + 0.015
	mwnrAddBox(b.frame, 0, yZone, 0.04, innerW, 0.028, depth*0.78)
	mwnrAddBox(b.ledLight, 0, yZone, depth*0.43, 0.085, 0.014, 0.006)

	// Wooden slatted pull-out bottle slides + stocked wine bottles.
	for r := 0; r < opts.Rows; r++ {
		sy := yCab0 + wallT + 0.03 + float64(r)*shelfH
		if r >= splitRow {
			sy += 0.055
		}
		// Front beechwood trim + side glide rails + slats.
		mwnrAddBox(b.accent, 0, sy, depth*0.34, innerW-0.02, 0.018, 0.024)
		mwnrAddBox(b.accent, -innerW*0.5+0.018, sy, 0.0, 0.016, 0.016, depth*0.72)
		mwnrAddBox(b.accent, innerW*0.5-0.018, sy, 0.0, 0.016, 0.016, depth*0.72)
		for s := 0; s < 3; s++ {
			sz := -depth*0.24 + float64(s)*depth*0.24
			mwnrAddBox(b.accent, 0, sy-0.002, sz, innerW-0.04, 0.010, 0.024)
		}

		for c := 0; c < opts.Cols; c++ {
			if b.rng.float64() > opts.Fill {
				continue
			}
			bx := -innerW*0.5 + 0.025 + (float64(c)+0.5)*slotW
			mwnrAddHorizontalBottle(b, bx, sy+0.046, 0.02, 0.95)
		}
	}

	// Stainless-steel framed tinted-glass door + tubular handle.
	doorZ := depth*0.5 + 0.016
	doorH := totalH - toeKickH
	doorY := toeKickH + doorH*0.5
	stileW := 0.046
	mwnrAddBox(b.frame, -totalW*0.5+stileW*0.5, doorY, doorZ, stileW, doorH, 0.026)
	mwnrAddBox(b.frame, totalW*0.5-stileW*0.5, doorY, doorZ, stileW, doorH, 0.026)
	mwnrAddBox(b.frame, 0, totalH-stileW*0.5, doorZ, totalW-2*stileW, stileW, 0.026)
	mwnrAddBox(b.frame, 0, toeKickH+stileW*0.5, doorZ, totalW-2*stileW, stileW, 0.026)

	// Tinted glass door pane.
	mwnrAddBox(b.glassware, 0, doorY, doorZ, totalW-2*stileW+0.004, doorH-2*stileW+0.004, 0.008)

	// Vertical tubular stainless-steel door handle on right stile.
	hx := totalW*0.5 - stileW*0.5
	hLen := math.Min(0.46, doorH*0.52)
	mwnrAddCylinder(b.frame, hx, doorY-hLen*0.5, doorZ+0.045, hx, doorY+hLen*0.5, doorZ+0.045, 0.011, 0.011, 12, true, true)
	mwnrAddCylinder(b.frame, hx, doorY-hLen*0.42, doorZ+0.012, hx, doorY-hLen*0.42, doorZ+0.045, 0.008, 0.008, 10, true, true)
	mwnrAddCylinder(b.frame, hx, doorY+hLen*0.42, doorZ+0.012, hx, doorY+hLen*0.42, doorZ+0.045, 0.008, 0.008, 10, true, true)

	// Optional stemmed wine glasses standing on top of the wine cooler.
	if opts.Glasses {
		mwnrAddWineGlass(b, -totalW*0.24, totalH, 0.04, true, 1.0)
		mwnrAddWineGlass(b, -totalW*0.08, totalH, 0.04, true, 1.0)
	}
}

// mwnrBuildCounter builds a compact tabletop zigzag oak wine rack with bottles,
// a corkscrew prop, and optional stemmed wine glasses.
func mwnrBuildCounter(b *mwnrBuilder, opts mwnrOptions) {
	tiers := opts.Rows
	if tiers > 3 {
		tiers = 3
	}
	cols := opts.Cols
	if cols > 5 {
		cols = 5
	}

	pitchX := 0.115
	pitchY := 0.105
	depth := 0.22
	slatT := 0.015

	rackW := float64(cols) * pitchX
	rackCenterX := -0.09 // leave room on the right for wine glasses and corkscrew

	// Sculpted zigzag / accordion-slat oak rack frame (front & rear slatted lattices joined by dowels).
	diagLen := math.Hypot(pitchX*0.52, pitchY)
	angle := math.Atan2(pitchY, pitchX*0.52)

	for r := 0; r < tiers; r++ {
		cy := 0.016 + (float64(r)+0.5)*pitchY
		for c := 0; c < cols; c++ {
			cx := rackCenterX - rackW*0.5 + (float64(c)+0.5)*pitchX
			// Front and rear X-slats forming zigzag bottle cradles.
			for _, z := range []float64{-depth * 0.42, depth * 0.42} {
				mwnrAddRotBox(b.frame, cx-pitchX*0.25, cy, z, diagLen, slatT, 0.022, 0, 0, angle)
				mwnrAddRotBox(b.frame, cx+pitchX*0.25, cy, z, diagLen, slatT, 0.022, 0, 0, -angle)
			}
			// Connecting brass/iron dowel pins at lower vertices.
			mwnrAddCylinder(b.accent,
				cx, cy-pitchY*0.46, -depth*0.46,
				cx, cy-pitchY*0.46, depth*0.46,
				0.006, 0.006, 10, true, true)

			// Place wine bottle nestled in the V-cradle.
			if b.rng.float64() <= opts.Fill {
				mwnrAddHorizontalBottle(b, cx, cy+0.006, 0.01, 0.94)
			}
		}
	}

	// Base oak runner rails for clean countertop footing.
	mwnrAddBox(b.frame, rackCenterX, 0.010, -depth*0.42, rackW+0.04, 0.020, 0.026)
	mwnrAddBox(b.frame, rackCenterX, 0.010, depth*0.42, rackW+0.04, 0.020, 0.026)

	// Small wooden serving coaster/tray + T-handle corkscrew on the right side.
	trayX := rackCenterX + rackW*0.5 + 0.14
	mwnrAddBox(b.frame, trayX, 0.008, 0.0, 0.22, 0.016, 0.24)
	mwnrAddCorkscrew(b, trayX-0.02, 0.022, 0.065, 0.35, 1.0)

	// Two stemmed wine glasses standing on the serving tray when -glasses is true.
	if opts.Glasses {
		mwnrAddWineGlass(b, trayX-0.055, 0.016, -0.04, true, 0.95)
		mwnrAddWineGlass(b, trayX+0.055, 0.016, -0.02, true, 0.95)
	}
}

// ============================================================================
// Prop Builders (Wine Bottles, Stemmed Glasses, Corkscrew, Coopered Barrel)
// ============================================================================

// mwnrAddHorizontalBottle adds a horizontal wine bottle resting along +Z (neck facing front +Z).
func mwnrAddHorizontalBottle(b *mwnrBuilder, cx, cy, cz, scale float64) {
	// Slight natural rotation/tilt variance for organic look.
	yaw := (b.rng.float64() - 0.5) * 0.04
	dir := math3d.Vec3{X: float32(math.Sin(yaw)), Y: 0, Z: float32(math.Cos(yaw))}
	// Center bottle along Z around cz (bottle length is ~0.30*scale).
	basePos := math3d.Vec3{
		X: float32(cx - float64(dir.X)*0.15*scale),
		Y: float32(cy),
		Z: float32(cz - float64(dir.Z)*0.15*scale),
	}
	mwnrAddBottleOriented(b, basePos, dir, scale)
}

// mwnrAddBottleOriented builds a multi-material Bordeaux wine bottle starting at
// basePos and extending along unit vector dir (length ~0.30 * scale).
func mwnrAddBottleOriented(b *mwnrBuilder, basePos, dir math3d.Vec3, scale float64) {
	dir = mwnrNormalize3(dir)
	segs := 14

	// Deterministic glass tint (70% dark emerald green, 30% amber) and capsule color (60% crimson, 40% gold).
	bodySub := b.bottleGreen
	if b.rng.float64() < 0.30 {
		bodySub = b.bottleAmber
	}
	foilSub := b.foilRed
	if b.rng.float64() < 0.40 {
		foilSub = b.foilGold
	}

	// Bordeaux bottle profile: (axial distance along dir, radius).
	bodyProfile := [][2]float64{
		{0.000 * scale, 0.000 * scale},
		{0.002 * scale, 0.036 * scale},
		{0.010 * scale, 0.038 * scale},
		{0.185 * scale, 0.038 * scale},
		{0.205 * scale, 0.034 * scale},
		{0.222 * scale, 0.023 * scale},
		{0.236 * scale, 0.0155 * scale},
		{0.250 * scale, 0.0145 * scale},
	}
	mwnrAddLatheAlongAxis(bodySub, basePos, dir, bodyProfile, segs)

	// Parchment label wrap slightly proud of the cylindrical body.
	labelProfile := [][2]float64{
		{0.055 * scale, 0.0388 * scale},
		{0.145 * scale, 0.0388 * scale},
	}
	mwnrAddLatheAlongAxis(b.labelPaper, basePos, dir, labelProfile, segs)

	// Metallic foil capsule over upper neck and lip collar.
	foilProfile := [][2]float64{
		{0.246 * scale, 0.0152 * scale},
		{0.282 * scale, 0.0152 * scale},
		{0.285 * scale, 0.0168 * scale},
		{0.296 * scale, 0.0168 * scale},
		{0.298 * scale, 0.0130 * scale},
	}
	mwnrAddLatheAlongAxis(foilSub, basePos, dir, foilProfile, segs)

	// Natural cork stopper seated inside neck mouth.
	corkProfile := [][2]float64{
		{0.288 * scale, 0.0112 * scale},
		{0.303 * scale, 0.0110 * scale},
		{0.303 * scale, 0.0000 * scale},
	}
	mwnrAddLatheAlongAxis(b.cork, basePos, dir, corkProfile, 10)

	b.bottles++
}

// mwnrAddWineGlass builds a lathe-turned stemmed wine glass standing upright
// (base at y) or inverted hanging from a stemware rail (foot at y, bowl below).
func mwnrAddWineGlass(b *mwnrBuilder, x, y, z float64, upright bool, scale float64) {
	profile := [][2]float64{
		{0.000 * scale, 0.000 * scale},
		{0.002 * scale, 0.034 * scale},
		{0.007 * scale, 0.032 * scale},
		{0.012 * scale, 0.006 * scale},
		{0.095 * scale, 0.005 * scale},
		{0.105 * scale, 0.014 * scale},
		{0.125 * scale, 0.036 * scale},
		{0.155 * scale, 0.041 * scale},
		{0.195 * scale, 0.034 * scale},
		{0.212 * scale, 0.031 * scale},
		{0.212 * scale, 0.029 * scale},
		{0.155 * scale, 0.038 * scale},
		{0.115 * scale, 0.016 * scale},
		{0.108 * scale, 0.000 * scale},
	}
	dir := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if !upright {
		dir = math3d.Vec3{X: 0, Y: -1, Z: 0}
	}
	mwnrAddLatheAlongAxis(b.glassware, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}, dir, profile, 14)
	b.glassCount++
}

// mwnrAddCorkscrew builds a T-handle wooden/steel wine corkscrew resting flat.
func mwnrAddCorkscrew(b *mwnrBuilder, x, y, z, yaw, scale float64) {
	c := math.Cos(yaw)
	s := math.Sin(yaw)
	pt := func(lx, ly, lz float64) (float64, float64, float64) {
		return x + (lx*c-lz*s)*scale, y + ly*scale, z + (lx*s+lz*c)*scale
	}
	// Wooden T-handle bar.
	hx0, hy0, hz0 := pt(-0.045, 0, -0.045)
	hx1, hy1, hz1 := pt(0.045, 0, -0.045)
	mwnrAddCylinder(b.frame, hx0, hy0, hz0, hx1, hy1, hz1, 0.009*scale, 0.009*scale, 10, true, true)
	// Steel collar & shaft.
	sx0, sy0, sz0 := pt(0, 0, -0.045)
	sx1, sy1, sz1 := pt(0, 0, 0.015)
	mwnrAddCylinder(b.accent, sx0, sy0, sz0, sx1, sy1, sz1, 0.0045*scale, 0.0035*scale, 8, true, true)
	// Helical worm coil.
	turns := 4
	steps := turns * 6
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		a0 := t0 * float64(turns) * 2 * math.Pi
		a1 := t1 * float64(turns) * 2 * math.Pi
		r0 := 0.0055 * (1.0 - 0.55*t0)
		r1 := 0.0055 * (1.0 - 0.55*t1)
		p0x, p0y, p0z := pt(math.Cos(a0)*r0, math.Sin(a0)*r0, 0.015+0.048*t0)
		p1x, p1y, p1z := pt(math.Cos(a1)*r1, math.Sin(a1)*r1, 0.015+0.048*t1)
		mwnrAddCylinder(b.accent, p0x, p0y, p0z, p1x, p1y, p1z, 0.0018*scale, 0.0016*scale, 6, true, true)
	}
}

func mwnrBarrelRadiusAt(f, endR, bellyR float64) float64 {
	u := 2.0*f - 1.0
	return bellyR - (bellyR-endR)*u*u
}

// mwnrAddCutawayBarrel builds a thick-walled coopered barrel shell with an arched
// front opening (around +Z, angle pi/2) exposing interior shelves.
func mwnrAddCutawayBarrel(s *mwnrSubmesh, height, endR, bellyR, wallT float64, segs int) {
	rings := 12
	for r := 0; r < rings; r++ {
		f0 := float64(r) / float64(rings)
		f1 := float64(r+1) / float64(rings)
		y0 := f0 * height
		y1 := f1 * height
		ro0 := mwnrBarrelRadiusAt(f0, endR, bellyR)
		ro1 := mwnrBarrelRadiusAt(f1, endR, bellyR)
		ri0 := ro0 - wallT
		ri1 := ro1 - wallT

		// Cutaway spans roughly f in [0.12, 0.86] on the front (+Z) arc.
		inCutaway := f0 >= 0.10 && f1 <= 0.88
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			amid := 0.5 * (a0 + a1)
			// Front is +Z => sin(amid) > 0, angle near pi/2.
			angDiff := math.Abs(math.Atan2(math.Sin(amid-math.Pi*0.5), math.Cos(amid-math.Pi*0.5)))
			cutHalf := 0.88 // ~50 deg each side of +Z
			if inCutaway && angDiff < cutHalf {
				continue
			}

			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Outer stave quad.
			no0 := math3d.Vec3{X: float32(c0), Y: 0, Z: float32(s0)}
			no1 := math3d.Vec3{X: float32(c1), Y: 0, Z: float32(s1)}
			v0 := s.addVertex(math3d.Vec3{X: float32(c0 * ro0), Y: float32(y0), Z: float32(s0 * ro0)}, no0, math3d.Vec2{X: float32(i) / float32(segs), Y: float32(f0)})
			v1 := s.addVertex(math3d.Vec3{X: float32(c1 * ro0), Y: float32(y0), Z: float32(s1 * ro0)}, no1, math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(f0)})
			v2 := s.addVertex(math3d.Vec3{X: float32(c1 * ro1), Y: float32(y1), Z: float32(s1 * ro1)}, no1, math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(f1)})
			v3 := s.addVertex(math3d.Vec3{X: float32(c0 * ro1), Y: float32(y1), Z: float32(s0 * ro1)}, no0, math3d.Vec2{X: float32(i) / float32(segs), Y: float32(f1)})
			s.addQuad(v0, v3, v2, v1)

			// Inner stave quad (reversed winding & inward normal).
			ni0 := math3d.Vec3{X: float32(-c0), Y: 0, Z: float32(-s0)}
			ni1 := math3d.Vec3{X: float32(-c1), Y: 0, Z: float32(-s1)}
			iv0 := s.addVertex(math3d.Vec3{X: float32(c0 * ri0), Y: float32(y0), Z: float32(s0 * ri0)}, ni0, math3d.Vec2{X: float32(i) / float32(segs), Y: float32(f0)})
			iv1 := s.addVertex(math3d.Vec3{X: float32(c1 * ri0), Y: float32(y0), Z: float32(s1 * ri0)}, ni1, math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(f0)})
			iv2 := s.addVertex(math3d.Vec3{X: float32(c1 * ri1), Y: float32(y1), Z: float32(s1 * ri1)}, ni1, math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(f1)})
			iv3 := s.addVertex(math3d.Vec3{X: float32(c0 * ri1), Y: float32(y1), Z: float32(s0 * ri1)}, ni0, math3d.Vec2{X: float32(i) / float32(segs), Y: float32(f1)})
			s.addQuad(iv0, iv1, iv2, iv3)
		}
	}
}

func mwnrAddBarrelHoop(s *mwnrSubmesh, y, r, h, thick float64, segs int, full bool) {
	y0 := y - h*0.5
	y1 := y + h*0.5
	ro := r + thick
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		amid := 0.5 * (a0 + a1)
		if !full {
			angDiff := math.Abs(math.Atan2(math.Sin(amid-math.Pi*0.5), math.Cos(amid-math.Pi*0.5)))
			if angDiff < 0.88 {
				continue
			}
		}
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		no0 := math3d.Vec3{X: float32(c0), Y: 0, Z: float32(s0)}
		no1 := math3d.Vec3{X: float32(c1), Y: 0, Z: float32(s1)}
		v0 := s.addVertex(math3d.Vec3{X: float32(c0 * ro), Y: float32(y0), Z: float32(s0 * ro)}, no0, math3d.Vec2{X: 0, Y: 0})
		v1 := s.addVertex(math3d.Vec3{X: float32(c1 * ro), Y: float32(y0), Z: float32(s1 * ro)}, no1, math3d.Vec2{X: 1, Y: 0})
		v2 := s.addVertex(math3d.Vec3{X: float32(c1 * ro), Y: float32(y1), Z: float32(s1 * ro)}, no1, math3d.Vec2{X: 1, Y: 1})
		v3 := s.addVertex(math3d.Vec3{X: float32(c0 * ro), Y: float32(y1), Z: float32(s0 * ro)}, no0, math3d.Vec2{X: 0, Y: 1})
		s.addQuad(v0, v3, v2, v1)
	}
}

// ============================================================================
// Low-level Geometry Primitives
// ============================================================================

func mwnrAddBox(s *mwnrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mwnrAddRotBox(s, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mwnrAddRotBox(s *mwnrSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	rot := func(x, y, z float64) math3d.Vec3 {
		// Z then Y then X rotation.
		x1 := x*crz - y*srz
		y1 := x*srz + y*crz
		z1 := z
		x2 := x1*cry + z1*sry
		y2 := y1
		z2 := -x1*sry + z1*cry
		x3 := x2
		y3 := y2*crx - z2*srx
		z3 := y2*srx + z2*crx
		return math3d.Vec3{X: float32(x3), Y: float32(y3), Z: float32(z3)}
	}
	xf := func(x, y, z float64) math3d.Vec3 {
		v := rot(x, y, z)
		return math3d.Vec3{X: v.X + float32(cx), Y: v.Y + float32(cy), Z: v.Z + float32(cz)}
	}

	faces := []struct {
		n   [3]float64
		pts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		n := mwnrNormalize3(rot(f.n[0], f.n[1], f.n[2]))
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVertex(xf(f.pts[i][0], f.pts[i][1], f.pts[i][2]), n, uvs[i])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mwnrAddCylinder(s *mwnrSubmesh, x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || segs < 3 {
		return
	}
	axis := math3d.Vec3{X: float32(dx / length), Y: float32(dy / length), Z: float32(dz / length)}
	profile := make([][2]float64, 0, 4)
	if cap0 && r0 > 0 {
		profile = append(profile, [2]float64{0, 0})
	}
	profile = append(profile, [2]float64{0, r0}, [2]float64{length, r1})
	if cap1 && r1 > 0 {
		profile = append(profile, [2]float64{length, 0})
	}
	mwnrAddLatheAlongAxis(s, math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}, axis, profile, segs)
}

func mwnrAddLatheAlongAxis(s *mwnrSubmesh, origin, axis math3d.Vec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	axis = mwnrNormalize3(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(axis.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis := mwnrNormalize3(mwnrCross3(ref, axis))
	vAxis := mwnrNormalize3(mwnrCross3(axis, uAxis))

	for p := 0; p < len(profile)-1; p++ {
		z0, r0 := profile[p][0], profile[p][1]
		z1, r1 := profile[p+1][0], profile[p+1][1]
		dz := z1 - z0
		dr := r1 - r0
		segLen := math.Hypot(dz, dr)
		if segLen < 1e-8 {
			continue
		}
		// Outward normal in (radial, axial) plane is (dz, -dr) normalized.
		nr := dz / segLen
		na := -dr / segLen

		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			rad0 := mwnrAdd3(mwnrScale3(uAxis, float32(c0)), mwnrScale3(vAxis, float32(s0)))
			rad1 := mwnrAdd3(mwnrScale3(uAxis, float32(c1)), mwnrScale3(vAxis, float32(s1)))

			p00 := mwnrAdd3(origin, mwnrAdd3(mwnrScale3(axis, float32(z0)), mwnrScale3(rad0, float32(r0))))
			p10 := mwnrAdd3(origin, mwnrAdd3(mwnrScale3(axis, float32(z0)), mwnrScale3(rad1, float32(r0))))
			p11 := mwnrAdd3(origin, mwnrAdd3(mwnrScale3(axis, float32(z1)), mwnrScale3(rad1, float32(r1))))
			p01 := mwnrAdd3(origin, mwnrAdd3(mwnrScale3(axis, float32(z1)), mwnrScale3(rad0, float32(r1))))

			n0 := mwnrNormalize3(mwnrAdd3(mwnrScale3(rad0, float32(nr)), mwnrScale3(axis, float32(na))))
			n1 := mwnrNormalize3(mwnrAdd3(mwnrScale3(rad1, float32(nr)), mwnrScale3(axis, float32(na))))

			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)
			v0 := float32(p) / float32(len(profile)-1)
			v1 := float32(p+1) / float32(len(profile)-1)

			i00 := s.addVertex(p00, n0, math3d.Vec2{X: u0, Y: v0})
			i10 := s.addVertex(p10, n1, math3d.Vec2{X: u1, Y: v0})
			i11 := s.addVertex(p11, n1, math3d.Vec2{X: u1, Y: v1})
			i01 := s.addVertex(p01, n0, math3d.Vec2{X: u0, Y: v1})
			s.addQuad(i00, i01, i11, i10)
		}
	}
}

func mwnrAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mwnrScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mwnrCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwnrNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l < 1e-7 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}
}
