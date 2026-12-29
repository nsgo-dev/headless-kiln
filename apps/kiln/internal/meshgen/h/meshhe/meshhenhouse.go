package meshhe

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
	mhnhPresetCoop     = "coop"
	mhnhPresetRun      = "run"
	mhnhPresetRedBarn  = "redbarn"
	mhnhPresetTractor  = "tractor"
	mhnhPresetMedieval = "medieval"
	mhnhPresetModern   = "modern"

	mhnhFinishWood      = "wood"
	mhnhFinishRedBarn   = "redbarn"
	mhnhFinishCedar     = "cedar"
	mhnhFinishWeathered = "weathered"
	mhnhFinishWhite     = "white"

	mhnhDefaultPreset = mhnhPresetCoop
	mhnhDefaultScale  = 1.0
	mhnhDefaultSeed   = int64(1)
	mhnhMaxScale      = 20.0
)

var MeshhenhouseCommand = &clikit.Command{
	Name:    "meshhenhouse",
	Summary: "Generate procedural farm chicken coop, poultry run, red barn coop, tractor, medieval dovecote, and modern garden coop GLBs",
	Define:  mhnhDefine,
}

type mhnhOptions struct {
	Preset string
	Finish string
	Scale  float64
	Run    bool
	Ramp   bool
	Eggs   bool
	Seed   int64
}

type mhnhReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Run       bool       `json:"run"`
	Ramp      bool       `json:"ramp"`
	Eggs      bool       `json:"eggs"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhnhResult struct {
	clikit.Result
	mhnhReport
}

func mhnhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		withRun bool
		ramp    bool
		eggs    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhnhDefaultPreset, "henhouse `style`: coop, run, redbarn, tractor, medieval, or modern")
	fs.Float64Var(&scale, "scale", mhnhDefaultScale, "uniform `scale` multiplier (> 0 and <= 20)")
	fs.BoolVar(&withRun, "run", false, "attach an enclosed wire-mesh poultry run")
	fs.BoolVar(&ramp, "ramp", true, "include a cleated wooden chicken ramp")
	fs.BoolVar(&eggs, "eggs", true, "include straw nesting box with eggs and feed trough")
	fs.StringVar(&finish, "finish", "", "material `finish`: wood, redbarn, cedar, weathered, or white (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhnhDefaultSeed, "deterministic PRNG `seed` for straw, egg, and plank variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh henhouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh henhouse needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mhnhValidPreset(preset) {
			return clikit.Usagef("-style must be coop, run, redbarn, tractor, medieval, or modern, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mhnhValidFinish(finish) {
			return clikit.Usagef("-finish must be wood, redbarn, cedar, weathered, or white, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > mhnhMaxScale {
			return clikit.Usagef("-scale must be finite in (0, %.0f], got %v", mhnhMaxScale, scale)
		}

		opts := mhnhOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Run:    withRun,
			Ramp:   ramp,
			Eggs:   eggs,
			Seed:   seed,
		}

		rep, err := mhnhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhnhResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhenhouse"},
			mhnhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, run=%t, ramp=%t, eggs=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Run, rep.Ramp, rep.Eggs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhnhValidPreset(p string) bool {
	switch p {
	case mhnhPresetCoop, mhnhPresetRun, mhnhPresetRedBarn, mhnhPresetTractor, mhnhPresetMedieval, mhnhPresetModern:
		return true
	default:
		return false
	}
}

func mhnhValidFinish(f string) bool {
	switch f {
	case mhnhFinishWood, mhnhFinishRedBarn, mhnhFinishCedar, mhnhFinishWeathered, mhnhFinishWhite:
		return true
	default:
		return false
	}
}

func mhnhDefaultFinishForPreset(preset string) string {
	switch preset {
	case mhnhPresetRedBarn:
		return mhnhFinishRedBarn
	case mhnhPresetTractor, mhnhPresetMedieval:
		return mhnhFinishWeathered
	case mhnhPresetModern:
		return mhnhFinishCedar
	default:
		return mhnhFinishWood
	}
}

// mhnhRNG is a deterministic xorshift64* PRNG for repeatable geometry variation.
type mhnhRNG struct {
	state uint64
}

func mhnhNewRNG(seed int64) *mhnhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhnhRNG{state: s}
}

func (r *mhnhRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhnhRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mhnhRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mhnhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhnhBuckets struct {
	siding  *mhnhSubmesh
	trim    *mhnhSubmesh
	roof    *mhnhSubmesh
	wire    *mhnhSubmesh
	straw   *mhnhSubmesh
	eggs    *mhnhSubmesh
	metal   *mhnhSubmesh
	foliage *mhnhSubmesh
}

func mhnhNewBuckets() *mhnhBuckets {
	return &mhnhBuckets{
		siding:  &mhnhSubmesh{},
		trim:    &mhnhSubmesh{},
		roof:    &mhnhSubmesh{},
		wire:    &mhnhSubmesh{},
		straw:   &mhnhSubmesh{},
		eggs:    &mhnhSubmesh{},
		metal:   &mhnhSubmesh{},
		foliage: &mhnhSubmesh{},
	}
}

func (b *mhnhBuckets) all() []*mhnhSubmesh {
	return []*mhnhSubmesh{b.siding, b.trim, b.roof, b.wire, b.straw, b.eggs, b.metal, b.foliage}
}

type mhnhPalette struct {
	sidingColor     [3]float64
	sidingRoughness float32
	trimColor       [3]float64
	trimRoughness   float32
	roofColor       [3]float64
	roofRoughness   float32
	roofMetallic    float32
	wireColor       [3]float64
	strawColor      [3]float64
	eggColor        [3]float64
	metalColor      [3]float64
	foliageColor    [3]float64
}

func mhnhPaletteFor(preset, finish string) mhnhPalette {
	pal := mhnhPalette{
		sidingColor:     [3]float64{0.58, 0.41, 0.25},
		sidingRoughness: 0.76,
		trimColor:       [3]float64{0.34, 0.23, 0.14},
		trimRoughness:   0.78,
		roofColor:       [3]float64{0.26, 0.25, 0.24},
		roofRoughness:   0.82,
		roofMetallic:    0.04,
		wireColor:       [3]float64{0.64, 0.67, 0.70},
		strawColor:      [3]float64{0.82, 0.68, 0.28},
		eggColor:        [3]float64{0.91, 0.84, 0.72},
		metalColor:      [3]float64{0.66, 0.69, 0.72},
		foliageColor:    [3]float64{0.24, 0.46, 0.21},
	}

	switch finish {
	case mhnhFinishRedBarn:
		pal.sidingColor = [3]float64{0.56, 0.13, 0.11}
		pal.sidingRoughness = 0.64
		pal.trimColor = [3]float64{0.92, 0.90, 0.86}
		pal.trimRoughness = 0.56
		pal.roofColor = [3]float64{0.24, 0.24, 0.25}
		pal.roofRoughness = 0.78
	case mhnhFinishCedar:
		pal.sidingColor = [3]float64{0.62, 0.34, 0.18}
		pal.sidingRoughness = 0.66
		pal.trimColor = [3]float64{0.18, 0.19, 0.21}
		pal.trimRoughness = 0.50
		pal.roofColor = [3]float64{0.25, 0.27, 0.29}
		pal.roofRoughness = 0.42
		pal.roofMetallic = 0.68
	case mhnhFinishWeathered:
		pal.sidingColor = [3]float64{0.46, 0.42, 0.36}
		pal.sidingRoughness = 0.88
		pal.trimColor = [3]float64{0.31, 0.27, 0.22}
		pal.trimRoughness = 0.88
		pal.roofColor = [3]float64{0.34, 0.31, 0.27}
		pal.roofRoughness = 0.86
	case mhnhFinishWhite:
		pal.sidingColor = [3]float64{0.91, 0.89, 0.85}
		pal.sidingRoughness = 0.58
		pal.trimColor = [3]float64{0.36, 0.42, 0.36}
		pal.trimRoughness = 0.62
		pal.roofColor = [3]float64{0.24, 0.27, 0.26}
		pal.roofRoughness = 0.76
	}

	// Preset-specific roof / detail material tuning.
	switch preset {
	case mhnhPresetMedieval:
		pal.roofColor = [3]float64{0.68, 0.56, 0.30}
		pal.roofRoughness = 0.94
		pal.roofMetallic = 0.0
		if finish == mhnhFinishWeathered {
			// Warm wattle-and-daub plaster with dark oak timber framing.
			pal.sidingColor = [3]float64{0.76, 0.70, 0.58}
			pal.sidingRoughness = 0.90
			pal.trimColor = [3]float64{0.30, 0.21, 0.14}
		}
	case mhnhPresetModern:
		pal.roofColor = [3]float64{0.22, 0.24, 0.27}
		pal.roofRoughness = 0.38
		pal.roofMetallic = 0.74
	}
	return pal
}

func mhnhBuild(opts mhnhOptions) (*scenemodel.Built, mhnhReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhnhDefaultPreset
	}
	if !mhnhValidPreset(preset) {
		return nil, mhnhReport{}, fmt.Errorf("gen mesh henhouse: unsupported style %q", opts.Preset)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mhnhDefaultFinishForPreset(preset)
	}
	if !mhnhValidFinish(finish) {
		return nil, mhnhReport{}, fmt.Errorf("gen mesh henhouse: unsupported finish %q", opts.Finish)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mhnhDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > mhnhMaxScale {
		return nil, mhnhReport{}, fmt.Errorf("gen mesh henhouse: invalid scale %v", opts.Scale)
	}

	withRun := opts.Run || preset == mhnhPresetRun
	rng := mhnhNewRNG(opts.Seed)
	b := mhnhNewBuckets()

	switch preset {
	case mhnhPresetCoop:
		mhnhBuildCoop(b, rng, opts.Ramp, opts.Eggs, withRun)
	case mhnhPresetRun:
		mhnhBuildRunPreset(b, rng, opts.Ramp, opts.Eggs)
	case mhnhPresetRedBarn:
		mhnhBuildRedBarn(b, rng, opts.Ramp, opts.Eggs, withRun)
	case mhnhPresetTractor:
		mhnhBuildTractor(b, rng, opts.Ramp, opts.Eggs, withRun)
	case mhnhPresetMedieval:
		mhnhBuildMedieval(b, rng, opts.Ramp, opts.Eggs, withRun)
	case mhnhPresetModern:
		mhnhBuildModern(b, rng, opts.Ramp, opts.Eggs, withRun)
	}

	// Apply uniform scale.
	if math.Abs(scale-1.0) > 1e-9 {
		sf := float32(scale)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].X *= sf
				sm.positions[i].Y *= sf
				sm.positions[i].Z *= sf
			}
		}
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

	pal := mhnhPaletteFor(preset, finish)
	type mhnhSlot struct {
		name      string
		sub       *mhnhSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mhnhSlot{
		{name: "henhouse_siding", sub: b.siding, color: pal.sidingColor, roughness: pal.sidingRoughness, metallic: 0.0},
		{name: "henhouse_trim", sub: b.trim, color: pal.trimColor, roughness: pal.trimRoughness, metallic: 0.0},
		{name: "henhouse_roof", sub: b.roof, color: pal.roofColor, roughness: pal.roofRoughness, metallic: pal.roofMetallic},
		{name: "henhouse_wire", sub: b.wire, color: pal.wireColor, roughness: 0.36, metallic: 0.80},
		{name: "henhouse_straw", sub: b.straw, color: pal.strawColor, roughness: 0.92, metallic: 0.0},
		{name: "henhouse_eggs", sub: b.eggs, color: pal.eggColor, roughness: 0.30, metallic: 0.0},
		{name: "henhouse_metal", sub: b.metal, color: pal.metalColor, roughness: 0.34, metallic: 0.84},
		{name: "henhouse_foliage", sub: b.foliage, color: pal.foliageColor, roughness: 0.78, metallic: 0.0},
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
				Name: sl.name,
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
	node := scene3d.NewNode("henhouse")
	if err := root.AddChild(node); err != nil {
		return nil, mhnhReport{}, fmt.Errorf("gen mesh henhouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"henhouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "henhouse",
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

	rep := mhnhReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Run:       withRun,
		Ramp:      opts.Ramp,
		Eggs:      opts.Eggs,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhnhCleanVec3(bMin),
		BoundsMax: mhnhCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhnhWriteGLB(outPath string, opts mhnhOptions) (mhnhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhnhReport{}, errors.New("gen mesh henhouse: output path is required")
	}
	built, rep, err := mhnhBuild(opts)
	if err != nil {
		return mhnhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhnhReport{}, fmt.Errorf("gen mesh henhouse: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhnhReport{}, fmt.Errorf("gen mesh henhouse: mkdir: %w", err)
	}
	if err := mhnhWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhnhReport{}, fmt.Errorf("gen mesh henhouse: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhnhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-henhouse-*.tmp")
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

func mhnhCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

// --- Preset builders ---

// mhnhBuildCoop builds a classic raised wooden farmhouse chicken coop on timber stilts.
func mhnhBuildCoop(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs, withRun bool) {
	coopW := 1.40
	coopD := 1.15
	stiltH := 0.55
	wallH := 0.98
	peakH := 0.52
	cx, cz := 0.0, 0.0

	// Timber stilts and lower cross-bracing.
	mhnhAddStiltBase(b, cx, cz, coopW, coopD, stiltH, 0.085)

	// Main clapboard coop body + gable end walls.
	mhnhAddClapboardHouse(b, rng, cx, stiltH, cz, coopW, coopD, wallH, peakH, 8)

	// Pitched shingled gable roof with ridge cap and overhangs.
	mhnhAddPitchedShingleRoof(b, rng, cx, stiltH+wallH, cz, coopW+0.26, coopD+0.28, peakH, 6)

	// Front pop-hole chicken doorway (+Z) and vent window.
	mhnhAddPopHoleDoor(b, cx-0.22, stiltH+0.02, cz+coopD*0.5, 0.34, 0.42)
	mhnhAddVentWindow(b, cx+0.34, stiltH+wallH*0.56, cz+coopD*0.5+0.015, 0.34, 0.28, 3, 4)
	mhnhAddVentWindow(b, cx+coopW*0.5+0.015, stiltH+wallH*0.56, cz, 0.36, 0.26, 3, 4)

	// Side-mounted hinged nesting box on -X wall.
	mhnhAddNestingBox(b, rng, cx-coopW*0.5, stiltH+0.08, cz, 0.42, 0.82, 0.44, withEggs)

	// Cleated chicken ramp descending from front pop-hole.
	if withRamp {
		mhnhAddCleatedRamp(b, cx-0.22, stiltH+0.03, cz+coopD*0.5+0.02, cx-0.22, 0.0, cz+coopD*0.5+0.92, 0.30, 7)
	}

	// Ground feeding trough, waterer, and hay straw scatter.
	if withEggs {
		mhnhAddFeedTrough(b, cx+0.42, 0.0, cz+coopD*0.5+0.48, 0.56, 0.16, 0.12)
		mhnhAddWaterer(b, cx-0.68, 0.0, cz+coopD*0.5+0.55, 0.14, 0.28)
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+coopD*0.5+0.35, 1.15, 0.75, 18)
	} else {
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz, 0.95, 0.70, 10)
	}

	if withRun {
		mhnhAddAttachedRun(b, rng, cx+coopW*0.5, 0.0, cz, 2.05, coopD, 1.48, false)
	}
}

// mhnhBuildRunPreset builds a raised wooden henhouse joined to a long walk-in wire-mesh poultry run.
func mhnhBuildRunPreset(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs bool) {
	coopW := 1.32
	coopD := 1.24
	stiltH := 0.58
	wallH := 0.96
	peakH := 0.48
	coopCX := -1.10
	cz := 0.0

	// Raised henhouse on -X side.
	mhnhAddStiltBase(b, coopCX, cz, coopW, coopD, stiltH, 0.085)
	mhnhAddClapboardHouse(b, rng, coopCX, stiltH, cz, coopW, coopD, wallH, peakH, 8)
	mhnhAddPitchedShingleRoof(b, rng, coopCX, stiltH+wallH, cz, coopW+0.24, coopD+0.26, peakH, 6)
	mhnhAddVentWindow(b, coopCX, stiltH+wallH*0.56, cz+coopD*0.5+0.015, 0.42, 0.30, 3, 5)

	// Interior pop-hole facing +X into the enclosed run.
	mhnhAddPopHoleDoorX(b, coopCX+coopW*0.5, stiltH+0.02, cz, 0.34, 0.42)

	// Cantilevered nesting box on -X outer end.
	mhnhAddNestingBox(b, rng, coopCX-coopW*0.5, stiltH+0.08, cz, 0.42, 0.86, 0.44, withEggs)

	// Long framed walk-in poultry run extending to +X.
	runLen := 2.25
	runStartX := coopCX + coopW*0.5
	mhnhAddAttachedRun(b, rng, runStartX, 0.0, cz, runLen, coopD, 1.56, true)

	// Cleated wooden ramp descending from coop floor into the run.
	if withRamp {
		mhnhAddCleatedRamp(b, runStartX+0.02, stiltH+0.03, cz, runStartX+0.96, 0.0, cz, 0.30, 7)
	}

	// Roosting perch, waterer, and feeder inside the run.
	mhnhAddRoostingPerch(b, runStartX+runLen*0.68, 0.0, cz-coopD*0.18, 0.58, 0.52)
	mhnhAddWaterer(b, runStartX+runLen*0.76, 0.0, cz+coopD*0.24, 0.14, 0.28)
	if withEggs {
		mhnhAddFeedTrough(b, runStartX+runLen*0.42, 0.0, cz+coopD*0.26, 0.58, 0.16, 0.12)
		mhnhAddStrawScatter(b, rng, runStartX+runLen*0.5, 0.0, cz, runLen*0.78, coopD*0.72, 22)
	} else {
		mhnhAddStrawScatter(b, rng, runStartX+runLen*0.5, 0.0, cz, runLen*0.70, coopD*0.65, 10)
	}
}

// mhnhBuildRedBarn builds a barn-red gambrel-roof chicken coop with white trim, cupola vent, and egg basket.
func mhnhBuildRedBarn(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs, withRun bool) {
	w := 1.62
	d := 1.38
	baseH := 0.26
	wallH := 1.02
	midH := 0.48
	peakH := 0.86
	cx, cz := 0.0, 0.0

	// Timber foundation skids & raised floor deck.
	mhnhAddBox(b.trim, cx-w*0.42, baseH*0.5, cz, 0.10, baseH, d+0.12)
	mhnhAddBox(b.trim, cx+w*0.42, baseH*0.5, cz, 0.10, baseH, d+0.12)
	mhnhAddBox(b.trim, cx, baseH-0.04, cz, w+0.06, 0.08, d+0.06)

	// Main barn walls (vertical board-and-batten feel with white corner trim).
	mhnhAddBox(b.siding, cx, baseH+wallH*0.5, cz, w, wallH, d)
	// Vertical batten strips along front/back/sides.
	for i := -3; i <= 3; i++ {
		bx := cx + float64(i)*(w/7.5)
		mhnhAddBox(b.siding, bx, baseH+wallH*0.5, cz+d*0.5+0.012, 0.025, wallH-0.04, 0.024)
		mhnhAddBox(b.siding, bx, baseH+wallH*0.5, cz-d*0.5-0.012, 0.025, wallH-0.04, 0.024)
	}
	for i := -2; i <= 2; i++ {
		bz := cz + float64(i)*(d/5.5)
		mhnhAddBox(b.siding, cx+w*0.5+0.012, baseH+wallH*0.5, bz, 0.024, wallH-0.04, 0.025)
		mhnhAddBox(b.siding, cx-w*0.5-0.012, baseH+wallH*0.5, bz, 0.024, wallH-0.04, 0.025)
	}

	// Crisp white corner trim posts & horizontal fascia bands.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhnhAddBox(b.trim, cx+sx*w*0.5, baseH+wallH*0.5, cz+sz*d*0.5, 0.08, wallH+0.02, 0.08)
		}
	}
	mhnhAddBox(b.trim, cx, baseH+wallH, cz+d*0.5+0.02, w+0.08, 0.06, 0.04)
	mhnhAddBox(b.trim, cx, baseH+wallH, cz-d*0.5-0.02, w+0.08, 0.06, 0.04)

	// Gambrel roof gable end walls (front/back).
	mhnhAddGambrelPrism(b.siding, cx, baseH+wallH, cz, w, d, midH, peakH, 0.56)

	// Gambrel roof slopes (lower steep + upper gentle on both -X and +X).
	eaveY := baseH + wallH
	halfW := w * 0.5
	midX := halfW * 0.56
	roofD := d + 0.28

	for _, side := range []float64{-1, 1} {
		// Lower steep roof plane from (side*(halfW+0.12), eaveY-0.08) to (side*midX, eaveY+midH).
		x0, y0 := side*(halfW+0.12), eaveY-0.08
		x1, y1 := side*midX, eaveY+midH
		mhnhAddRoofSlabX(b.roof, x0, y0, x1, y1, cz, roofD, 0.06)
		// White verge/bargeboard trim along front and back edges.
		mhnhAddRoofSlabX(b.trim, x0, y0-0.01, x1, y1-0.01, cz+roofD*0.5-0.02, 0.05, 0.07)
		mhnhAddRoofSlabX(b.trim, x0, y0-0.01, x1, y1-0.01, cz-roofD*0.5+0.02, 0.05, 0.07)

		// Upper roof plane from (side*midX, eaveY+midH) to (0, eaveY+peakH).
		x2, y2 := 0.0, eaveY+peakH
		mhnhAddRoofSlabX(b.roof, x1, y1, x2, y2, cz, roofD, 0.06)
		mhnhAddRoofSlabX(b.trim, x1, y1-0.01, x2, y2-0.01, cz+roofD*0.5-0.02, 0.05, 0.07)
		mhnhAddRoofSlabX(b.trim, x1, y1-0.01, x2, y2-0.01, cz-roofD*0.5+0.02, 0.05, 0.07)
	}
	// Ridge cap.
	mhnhAddBox(b.trim, cx, eaveY+peakH+0.03, cz, 0.12, 0.06, roofD+0.04)

	// Rooftop barn cupola ventilator with pyramidal cap and finial.
	cupY := eaveY + peakH + 0.02
	mhnhAddBox(b.trim, cx, cupY+0.16, cz, 0.34, 0.32, 0.34)
	mhnhAddBox(b.siding, cx, cupY+0.16, cz, 0.28, 0.24, 0.36)
	mhnhAddBox(b.siding, cx, cupY+0.16, cz, 0.36, 0.24, 0.28)
	// Pyramidal cupola roof.
	mhnhAddCylinder(b.roof, cx, cupY+0.32, cz, 0.27, 0.02, 0.22, 4, 1)
	// Weathervane finial post & crossbar.
	mhnhAddCylinder(b.metal, cx, cupY+0.52, cz, 0.012, 0.010, 0.24, 8, 1)
	mhnhAddBox(b.metal, cx, cupY+0.68, cz, 0.26, 0.018, 0.018)

	// Classic white X-braced barn door on front (+Z) + chicken pop-hole.
	doorX := cx + 0.26
	doorY := baseH + 0.44
	doorZ := cz + d*0.5 + 0.025
	mhnhAddBox(b.trim, doorX, doorY, doorZ, 0.62, 0.84, 0.03)
	mhnhAddBox(b.siding, doorX, doorY, doorZ+0.01, 0.52, 0.74, 0.025)
	mhnhAddRotBox(b.trim, doorX, doorY, doorZ+0.024, 0.72, 0.05, 0.02, 0, 0, 0.85)
	mhnhAddRotBox(b.trim, doorX, doorY, doorZ+0.024, 0.72, 0.05, 0.02, 0, 0, -0.85)
	// Iron strap hinges.
	mhnhAddBox(b.metal, doorX+0.24, doorY+0.22, doorZ+0.032, 0.14, 0.035, 0.016)
	mhnhAddBox(b.metal, doorX+0.24, doorY-0.22, doorZ+0.032, 0.14, 0.035, 0.016)

	// Chicken pop-hole on front-left and white-trimmed vent window.
	mhnhAddPopHoleDoor(b, cx-0.38, baseH+0.02, cz+d*0.5, 0.32, 0.38)
	mhnhAddVentWindow(b, cx, eaveY+midH*0.58, cz+d*0.5+0.02, 0.34, 0.28, 3, 3)

	// Side nesting box on -X side.
	mhnhAddNestingBox(b, rng, cx-w*0.5, baseH+0.12, cz, 0.42, 0.86, 0.44, withEggs)

	if withRamp {
		mhnhAddCleatedRamp(b, cx-0.38, baseH+0.03, cz+d*0.5+0.02, cx-0.38, 0.0, cz+d*0.5+0.68, 0.28, 5)
	}

	if withEggs {
		// Woven/wooden egg basket with straw and eggs next to barn door.
		mhnhAddEggBasket(b, rng, cx+0.55, 0.0, cz+d*0.5+0.42, 0.19, 0.16)
		mhnhAddFeedTrough(b, cx-0.02, 0.0, cz+d*0.5+0.62, 0.54, 0.15, 0.12)
		mhnhAddWaterer(b, cx-0.84, 0.0, cz+d*0.5+0.44, 0.14, 0.28)
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+d*0.5+0.45, 1.30, 0.72, 18)
	} else {
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+d*0.5+0.30, 0.90, 0.50, 8)
	}

	if withRun {
		mhnhAddAttachedRun(b, rng, cx+w*0.5, 0.0, cz, 2.00, d*0.92, 1.44, false)
	}
}

// mhnhBuildTractor builds a portable A-frame wheeled pasture chicken tractor.
func mhnhBuildTractor(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs, withRun bool) {
	totalL := 2.20
	w := 1.24
	peakH := 1.16
	shelterL := 0.88
	halfL := totalL * 0.5
	halfW := w * 0.5
	baseY := 0.06

	// Bottom longitudinal skids (rails).
	mhnhAddBox(b.trim, 0, baseY*0.5, -halfW+0.03, totalL, baseY, 0.06)
	mhnhAddBox(b.trim, 0, baseY*0.5, halfW-0.03, totalL, baseY, 0.06)
	// Cross ties at ends and divider.
	for _, x := range []float64{-halfL + 0.04, -halfL + shelterL, halfL - 0.04} {
		mhnhAddBox(b.trim, x, baseY*0.5, 0, 0.06, baseY, w)
	}

	// A-frame ribs along X.
	slopeLen := math.Hypot(halfW, peakH-baseY)
	slopeAngle := math.Atan2(peakH-baseY, halfW)
	ribXs := []float64{-halfL + 0.04, -halfL + shelterL, -halfL + shelterL + (totalL-shelterL)*0.5, halfL - 0.04}
	for _, x := range ribXs {
		for _, side := range []float64{-1, 1} {
			mhnhAddRotBox(b.trim, x, baseY+(peakH-baseY)*0.5, side*halfW*0.5, 0.06, 0.06, slopeLen, side*slopeAngle, 0, 0)
		}
	}
	// Ridge beam along full length.
	mhnhAddBox(b.trim, 0, peakH, 0, totalL+0.08, 0.07, 0.07)

	// Rear enclosed wooden A-frame roosting shelter (-halfL .. -halfL+shelterL).
	shelterCX := -halfL + shelterL*0.5
	for _, side := range []float64{-1, 1} {
		mhnhAddRotBox(b.roof, shelterCX, baseY+(peakH-baseY)*0.5, side*(halfW*0.5+0.02), shelterL+0.08, 0.04, slopeLen+0.10, side*slopeAngle, 0, 0)
	}
	// Rear gable solid wall (-halfL) and interior divider wall (-halfL+shelterL) with pop-hole.
	mhnhAddGablePrismX(b.siding, -halfL+0.04, baseY, 0, 0.05, w-0.06, peakH-baseY-0.02)
	mhnhAddGablePrismX(b.siding, -halfL+shelterL, baseY+0.34, 0, 0.04, w*0.68, peakH-baseY-0.36)
	// Elevated shelter floor deck.
	mhnhAddBox(b.siding, shelterCX, baseY+0.24, 0, shelterL-0.04, 0.04, w*0.76)

	// Forward grazing pen wire-mesh panels on sloped sides and front triangular end.
	penStartX := -halfL + shelterL
	penLen := totalL - shelterL
	penCX := penStartX + penLen*0.5
	for _, side := range []float64{-1, 1} {
		mhnhAddSlopedWirePanel(b.wire, penCX, baseY, peakH, side*halfW, side*0.03, penLen-0.08, 6, 8)
	}
	// Front wire bars across +halfL end.
	for i := 1; i <= 4; i++ {
		frac := float64(i) / 5.0
		y := baseY + frac*(peakH-baseY)
		span := w * (1.0 - frac)
		mhnhAddBox(b.wire, halfL-0.04, y, 0, 0.014, 0.014, span)
	}
	for i := -2; i <= 2; i++ {
		z := float64(i) * (halfW * 0.36)
		topY := baseY + (1.0-math.Abs(z)/halfW)*(peakH-baseY)
		mhnhAddBox(b.wire, halfL-0.04, (baseY+topY)*0.5, z, 0.014, topY-baseY, 0.014)
	}

	// Two rear pasture wheels with axles and metal rims at -halfL+0.18.
	wheelR := 0.22
	wheelX := -halfL + 0.20
	mhnhAddCylinder(b.metal, wheelX, wheelR, 0, 0.022, 0.022, w+0.24, 10, 2)
	for _, side := range []float64{-1, 1} {
		wz := side * (halfW + 0.09)
		mhnhAddCylinder(b.metal, wheelX, wheelR, wz, wheelR, wheelR, 0.05, 16, 2)
		mhnhAddCylinder(b.trim, wheelX, wheelR, wz, wheelR*0.76, wheelR*0.76, 0.056, 16, 2)
		mhnhAddCylinder(b.metal, wheelX, wheelR, wz, 0.045, 0.045, 0.075, 10, 2)
	}

	// Front wheelbarrow lift handles extending from +halfL.
	for _, side := range []float64{-1, 1} {
		mhnhAddBox(b.trim, halfL+0.26, baseY+0.12, side*(halfW-0.14), 0.56, 0.048, 0.048)
	}

	// Interior perch bar.
	mhnhAddCylinder(b.trim, penCX+0.18, baseY+0.24, 0, 0.022, 0.022, w*0.76, 8, 2)

	if withRamp {
		mhnhAddCleatedRamp(b, penStartX+0.02, baseY+0.24, 0, penStartX+0.56, 0.0, 0, 0.26, 4)
	}

	if withEggs {
		// Rear egg-access hatch tray with straw & eggs + portable feeder/waterer.
		mhnhAddNestingBox(b, rng, -halfL, baseY+0.20, 0, 0.34, 0.58, 0.32, true)
		mhnhAddFeedTrough(b, penCX+0.22, 0.0, 0.22, 0.44, 0.14, 0.10)
		mhnhAddWaterer(b, penCX+0.25, 0.0, -0.22, 0.12, 0.24)
		mhnhAddStrawScatter(b, rng, penCX, 0.0, 0, penLen*0.75, w*0.65, 14)
	}

	if withRun {
		mhnhAddAttachedRun(b, rng, halfL+0.04, 0.0, 0, 1.50, w, 1.12, false)
	}
}

// mhnhBuildMedieval builds a rustic wattle-and-daub village henhouse and thatched dovecote.
func mhnhBuildMedieval(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs, withRun bool) {
	w := 1.38
	d := 1.28
	stiltH := 0.44
	wallH := 1.06
	cx, cz := 0.0, 0.0

	// Chunky hand-hewn timber stilt posts and plinth beams.
	mhnhAddStiltBase(b, cx, cz, w, d, stiltH, 0.11)

	// Wattle-and-daub plastered main body.
	mhnhAddBox(b.siding, cx, stiltH+wallH*0.5, cz, w, wallH, d)

	// Exposed medieval half-timber posts, horizontal rails, and diagonal braces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhnhAddBox(b.trim, cx+sx*w*0.5, stiltH+wallH*0.5, cz+sz*d*0.5, 0.10, wallH+0.04, 0.10)
		}
		// Side diagonal braces.
		mhnhAddRotBox(b.trim, cx+sx*(w*0.5+0.015), stiltH+wallH*0.5, cz-d*0.24, 0.04, 0.08, 0.78, 0.78, 0, 0)
		mhnhAddRotBox(b.trim, cx+sx*(w*0.5+0.015), stiltH+wallH*0.5, cz+d*0.24, 0.04, 0.08, 0.78, -0.78, 0, 0)
	}
	for _, sz := range []float64{-1, 1} {
		mhnhAddBox(b.trim, cx, stiltH+wallH*0.5, cz+sz*(d*0.5+0.015), w+0.06, 0.08, 0.05)
		mhnhAddBox(b.trim, cx, stiltH+wallH-0.04, cz+sz*(d*0.5+0.015), w+0.08, 0.08, 0.06)
	}

	// Upper timber dovecote turret / pigeon loft above eaves.
	eaveY := stiltH + wallH
	loftH := 0.42
	loftW := w * 0.74
	loftD := d * 0.74
	mhnhAddBox(b.siding, cx, eaveY+loftH*0.5, cz, loftW, loftH, loftD)
	mhnhAddBox(b.trim, cx, eaveY+0.04, cz+loftD*0.5+0.06, loftW+0.10, 0.04, 0.14) // landing ledge
	// Three pigeonhole entry openings on front (+Z) of dovecote.
	for i := -1; i <= 1; i++ {
		px := cx + float64(i)*0.26
		mhnhAddBox(b.trim, px, eaveY+0.18, cz+loftD*0.5+0.015, 0.14, 0.18, 0.04)
	}

	// Thick tiered thatched roof over lower house eaves and upper dovecote cap.
	mhnhAddThatchTier(b, rng, cx, eaveY-0.06, cz, w+0.44, d+0.42, 0.34, 4)
	mhnhAddThatchCone(b, rng, cx, eaveY+loftH-0.02, cz, loftW*0.78, 0.68, 12)

	// Arched/framed wooden chicken pop-hole on front (+Z).
	mhnhAddPopHoleDoor(b, cx-0.20, stiltH+0.02, cz+d*0.5, 0.34, 0.42)
	mhnhAddVentWindow(b, cx+0.34, stiltH+wallH*0.64, cz+d*0.5+0.02, 0.30, 0.26, 3, 3)

	if withRamp {
		mhnhAddCleatedRamp(b, cx-0.20, stiltH+0.03, cz+d*0.5+0.02, cx-0.20, 0.0, cz+d*0.5+0.78, 0.30, 6)
	}

	if withEggs {
		// Side rustic nesting shelf with clay nesting bowls, straw, and eggs.
		shelfX := cx - w*0.5 - 0.22
		shelfY := stiltH + 0.18
		mhnhAddBox(b.trim, shelfX, shelfY, cz, 0.42, 0.05, 0.86)
		// Small thatched lean-to shelter over the nesting shelf.
		mhnhAddRotBox(b.roof, shelfX-0.02, shelfY+0.34, cz, 0.52, 0.08, 0.94, 0, 0, 0.30)
		for _, bz := range []float64{-0.24, 0.24} {
			mhnhAddClayNestBowl(b, rng, shelfX, shelfY+0.025, cz+bz, 0.16)
		}
		// Hollowed wooden feed trough & straw scatter.
		mhnhAddFeedTrough(b, cx+0.40, 0.0, cz+d*0.5+0.48, 0.56, 0.16, 0.12)
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+d*0.5+0.38, 1.25, 0.72, 20)
	} else {
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+d*0.5+0.28, 0.90, 0.52, 10)
	}

	if withRun {
		mhnhAddAttachedRun(b, rng, cx+w*0.5, 0.0, cz, 1.85, d*0.95, 1.38, false)
	}
}

// mhnhBuildModern builds a sleek suburban cedar-and-corrugated-metal backyard garden coop with planter roof.
func mhnhBuildModern(b *mhnhBuckets, rng *mhnhRNG, withRamp, withEggs, withRun bool) {
	w := 1.62
	d := 1.16
	stiltH := 0.52
	frontH := 1.12
	backH := 0.86
	cx, cz := 0.0, 0.0

	// Sleek dark architectural steel/timber leg frame.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			legH := stiltH + frontH
			if sz < 0 {
				legH = stiltH + backH
			}
			mhnhAddBox(b.trim, cx+sx*(w*0.5-0.03), legH*0.5, cz+sz*(d*0.5-0.03), 0.06, legH, 0.06)
		}
	}
	// Perimeter base rails & under-coop wire enclosure.
	mhnhAddBox(b.trim, cx, 0.03, cz+d*0.5-0.03, w, 0.06, 0.06)
	mhnhAddBox(b.trim, cx, 0.03, cz-d*0.5+0.03, w, 0.06, 0.06)
	mhnhAddBox(b.trim, cx-w*0.5+0.03, 0.03, cz, 0.06, 0.06, d)
	mhnhAddBox(b.trim, cx+w*0.5-0.03, 0.03, cz, 0.06, 0.06, d)
	mhnhAddWirePanel(b.wire, cx-w*0.5+0.06, 0.06, cz-d*0.5+0.03, cx+w*0.5-0.06, stiltH, cz-d*0.5+0.03, 4, 10, 0.010)
	mhnhAddWirePanel(b.wire, cx+w*0.5-0.03, 0.06, cz-d*0.5+0.06, cx+w*0.5-0.03, stiltH, cz+d*0.5-0.06, 4, 7, 0.010)

	// Horizontal slatted cedar coop cabin (monopitch profile).
	avgH := (frontH + backH) * 0.5
	mhnhAddBox(b.siding, cx, stiltH+avgH*0.5-0.04, cz, w-0.08, backH-0.04, d-0.08)
	// Horizontal architectural cedar slats on front/back/sides.
	slatCount := 8
	for i := 0; i < slatCount; i++ {
		sy := stiltH + 0.06 + float64(i)*((backH-0.10)/float64(slatCount))
		mhnhAddBox(b.siding, cx, sy, cz+d*0.5-0.015, w-0.06, 0.072, 0.025)
		mhnhAddBox(b.siding, cx, sy, cz-d*0.5+0.015, w-0.06, 0.072, 0.025)
		mhnhAddBox(b.siding, cx+w*0.5-0.015, sy, cz, 0.025, 0.072, d-0.06)
		mhnhAddBox(b.siding, cx-w*0.5+0.015, sy, cz, 0.025, 0.072, d-0.06)
	}

	// Clerestory wire-mesh vent strip across front top under monopitch overhang.
	mhnhAddWirePanel(b.wire, cx-w*0.44, stiltH+backH-0.02, cz+d*0.5-0.02, cx+w*0.44, stiltH+frontH-0.06, cz+d*0.5-0.02, 2, 10, 0.010)

	// Slanted corrugated metal monopitch roof with raised parallel ribs.
	roofAngle := math.Atan2(frontH-backH, d)
	roofLen := math.Hypot(d+0.26, frontH-backH)
	roofMidY := stiltH + (frontH+backH)*0.5 + 0.04
	mhnhAddRotBox(b.roof, cx, roofMidY, cz, w+0.26, 0.045, roofLen, -roofAngle, 0, 0)
	for i := -6; i <= 6; i++ {
		rx := cx + float64(i)*((w+0.20)/13.0)
		mhnhAddRotBox(b.roof, rx, roofMidY+0.032, cz, 0.032, 0.026, roofLen-0.02, -roofAngle, 0, 0)
	}

	// Integrated rooftop herb/succulent planter box on front half of roof!
	planterW := w * 0.76
	planterD := 0.36
	planterZ := cz + d*0.20
	planterY := roofMidY + 0.08 + (planterZ-cz)*math.Tan(roofAngle)
	mhnhAddBox(b.trim, cx, planterY+0.07, planterZ, planterW, 0.14, planterD)
	mhnhAddBox(b.siding, cx, planterY+0.07, planterZ, planterW-0.05, 0.12, planterD-0.05)
	// Lush green herb/plant tufts along planter box.
	for i := 0; i < 9; i++ {
		tx := cx - planterW*0.40 + float64(i)*(planterW*0.80/8.0) + rng.rangeF(-0.02, 0.02)
		tz := planterZ + rng.rangeF(-0.07, 0.07)
		tr := rng.rangeF(0.065, 0.105)
		th := rng.rangeF(0.08, 0.15)
		mhnhAddEllipsoid(b.foliage, tx, planterY+0.13+th*0.45, tz, tr, th*0.65, tr*0.92, 6, 8)
	}

	// Modern pop-hole doorway + sleek nesting box on -X side.
	mhnhAddPopHoleDoor(b, cx-0.30, stiltH+0.02, cz+d*0.5-0.01, 0.32, 0.38)
	mhnhAddNestingBox(b, rng, cx-w*0.5, stiltH+0.08, cz, 0.40, 0.78, 0.40, withEggs)

	if withRamp {
		mhnhAddCleatedRamp(b, cx-0.30, stiltH+0.03, cz+d*0.5+0.01, cx-0.30, 0.0, cz+d*0.5+0.86, 0.28, 6)
	}

	if withEggs {
		mhnhAddFeedTrough(b, cx+0.32, 0.0, cz+d*0.5+0.44, 0.50, 0.14, 0.11)
		mhnhAddWaterer(b, cx+0.68, 0.0, cz+d*0.5+0.42, 0.13, 0.26)
		mhnhAddStrawScatter(b, rng, cx, 0.0, cz+0.10, 1.20, 0.80, 12)
	}

	if withRun {
		mhnhAddAttachedRun(b, rng, cx+w*0.5, 0.0, cz, 1.95, d, 1.38, false)
	}
}

// --- Shared architectural component builders ---

func mhnhAddStiltBase(b *mhnhBuckets, cx, cz, w, d, h, postThick float64) {
	halfW := w*0.5 - postThick*0.5
	halfD := d*0.5 - postThick*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhnhAddBox(b.trim, cx+sx*halfW, h*0.5, cz+sz*halfD, postThick, h, postThick)
		}
	}
	// Floor joist frame & floor deck.
	mhnhAddBox(b.trim, cx, h-0.04, cz, w+0.04, 0.08, d+0.04)
	// Lower horizontal cross-rails on sides & back for structural stiffness.
	railY := h * 0.34
	mhnhAddBox(b.trim, cx-halfW, railY, cz, postThick*0.7, 0.055, d-postThick)
	mhnhAddBox(b.trim, cx+halfW, railY, cz, postThick*0.7, 0.055, d-postThick)
	mhnhAddBox(b.trim, cx, railY, cz-halfD, w-postThick, 0.055, postThick*0.7)
}

func mhnhAddClapboardHouse(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, w, d, wallH, peakH float64, courses int) {
	// Inner structural core so there are no gaps between clapboard planks.
	mhnhAddBox(b.siding, cx, baseY+wallH*0.5, cz, w-0.02, wallH, d-0.02)

	// Overlapping horizontal clapboard siding planks on all 4 sides.
	courseH := wallH / float64(courses)
	for i := 0; i < courses; i++ {
		py := baseY + (float64(i)+0.5)*courseH
		jit := rng.rangeF(-0.003, 0.003)
		mhnhAddRotBox(b.siding, cx, py, cz+d*0.5+0.006+jit, w-0.04, courseH*1.08, 0.022, 0.08, 0, 0)
		mhnhAddRotBox(b.siding, cx, py, cz-d*0.5-0.006-jit, w-0.04, courseH*1.08, 0.022, -0.08, 0, 0)
		mhnhAddRotBox(b.siding, cx+w*0.5+0.006+jit, py, cz, 0.022, courseH*1.08, d-0.04, 0, 0, -0.08)
		mhnhAddRotBox(b.siding, cx-w*0.5-0.006-jit, py, cz, 0.022, courseH*1.08, d-0.04, 0, 0, 0.08)
	}

	// Corner trim posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhnhAddBox(b.trim, cx+sx*w*0.5, baseY+wallH*0.5, cz+sz*d*0.5, 0.07, wallH+0.02, 0.07)
		}
	}

	// Triangular gable end walls along Z.
	mhnhAddGablePrismZ(b.siding, cx, baseY+wallH, cz, w, d, peakH)
}

func mhnhAddPitchedShingleRoof(b *mhnhBuckets, rng *mhnhRNG, cx, eaveY, cz, roofW, roofD, peakH float64, courses int) {
	halfW := roofW * 0.5
	slopeLen := math.Hypot(halfW, peakH)
	angle := math.Atan2(peakH, halfW)

	for _, side := range []float64{-1, 1} {
		midX := cx + side*halfW*0.5
		midY := eaveY + peakH*0.5
		// Roof deck sheathing.
		mhnhAddRotBox(b.roof, midX, midY, cz, slopeLen+0.04, 0.045, roofD, 0, 0, -side*angle)
		// Fascia / verge trim boards on front and back edges.
		mhnhAddRotBox(b.trim, midX, midY-0.02, cz+roofD*0.5-0.015, slopeLen+0.06, 0.055, 0.035, 0, 0, -side*angle)
		mhnhAddRotBox(b.trim, midX, midY-0.02, cz-roofD*0.5+0.015, slopeLen+0.06, 0.055, 0.035, 0, 0, -side*angle)

		// Layered shingle courses along the roof slope.
		for c := 0; c < courses; c++ {
			t := (float64(c) + 0.5) / float64(courses)
			sx := cx + side*halfW*(1.0-t)
			sy := eaveY + peakH*t + 0.032 + rng.rangeF(-0.002, 0.002)
			shingleLen := (slopeLen / float64(courses)) * 1.15
			mhnhAddRotBox(b.roof, sx, sy, cz, shingleLen, 0.020, roofD+0.01, 0, 0, -side*(angle+0.04))
		}
	}
	// Ridge cap beam.
	mhnhAddBox(b.trim, cx, eaveY+peakH+0.035, cz, 0.11, 0.06, roofD+0.03)
}

func mhnhAddPopHoleDoor(b *mhnhBuckets, cx, baseY, wallZ, w, h float64) {
	// Outer timber frame.
	t := 0.04
	mhnhAddBox(b.trim, cx-w*0.5, baseY+h*0.5, wallZ+0.02, t, h+t, 0.04)
	mhnhAddBox(b.trim, cx+w*0.5, baseY+h*0.5, wallZ+0.02, t, h+t, 0.04)
	mhnhAddBox(b.trim, cx, baseY+h, wallZ+0.02, w+t*2, t, 0.04)
	mhnhAddBox(b.trim, cx, baseY, wallZ+0.02, w+t*2, t, 0.04)
	// Slightly recessed dark interior backing / raised sliding door panel.
	mhnhAddBox(b.trim, cx, baseY+h*0.5, wallZ+0.005, w-0.02, h-0.02, 0.018)
	// Metal slide latch handle.
	mhnhAddBox(b.metal, cx+w*0.35, baseY+h*0.55, wallZ+0.042, 0.05, 0.022, 0.018)
}

func mhnhAddPopHoleDoorX(b *mhnhBuckets, wallX, baseY, cz, w, h float64) {
	t := 0.04
	mhnhAddBox(b.trim, wallX+0.02, baseY+h*0.5, cz-w*0.5, 0.04, h+t, t)
	mhnhAddBox(b.trim, wallX+0.02, baseY+h*0.5, cz+w*0.5, 0.04, h+t, t)
	mhnhAddBox(b.trim, wallX+0.02, baseY+h, cz, 0.04, t, w+t*2)
	mhnhAddBox(b.trim, wallX+0.02, baseY, cz, 0.04, t, w+t*2)
}

func mhnhAddVentWindow(b *mhnhBuckets, cx, cy, cz, w, h float64, rows, cols int) {
	t := 0.036
	mhnhAddBox(b.trim, cx-w*0.5, cy, cz, t, h+t, 0.04)
	mhnhAddBox(b.trim, cx+w*0.5, cy, cz, t, h+t, 0.04)
	mhnhAddBox(b.trim, cx, cy+h*0.5, cz, w+t, t, 0.04)
	mhnhAddBox(b.trim, cx, cy-h*0.5, cz, w+t, t, 0.04)
	mhnhAddWirePanel(b.wire, cx-w*0.5+0.02, cy-h*0.5+0.02, cz, cx+w*0.5-0.02, cy+h*0.5-0.02, cz, rows, cols, 0.008)
}

// mhnhAddNestingBox attaches a cantilevered side-mounted hinged egg-nesting box to a -X wall.
func mhnhAddNestingBox(b *mhnhBuckets, rng *mhnhRNG, wallX, baseY, cz, depth, length, height float64, withEggs bool) {
	boxCX := wallX - depth*0.5
	// Floor, front/back walls, and low outer wall so straw/eggs peek cleanly when lid is propped.
	mhnhAddBox(b.siding, boxCX, baseY+0.02, cz, depth, 0.04, length)
	mhnhAddBox(b.siding, boxCX, baseY+height*0.46, cz-length*0.5+0.02, depth, height*0.88, 0.04)
	mhnhAddBox(b.siding, boxCX, baseY+height*0.46, cz+length*0.5-0.02, depth, height*0.88, 0.04)
	mhnhAddBox(b.siding, wallX-depth+0.02, baseY+height*0.36, cz, 0.04, height*0.68, length)
	// Interior bay dividers (2 or 3 compartments).
	mhnhAddBox(b.trim, boxCX, baseY+height*0.34, cz-length*0.16, depth-0.06, height*0.58, 0.025)
	mhnhAddBox(b.trim, boxCX, baseY+height*0.34, cz+length*0.16, depth-0.06, height*0.58, 0.025)

	// Diagonal timber support brackets beneath nesting box.
	for _, bz := range []float64{-length * 0.36, length * 0.36} {
		mhnhAddRotBox(b.trim, wallX-depth*0.42, baseY-0.12, cz+bz, depth*0.85, 0.045, 0.045, 0, 0, 0.62)
	}

	// Hinged slanted roof lid (propped slightly open when eggs are shown).
	lidAngle := 0.24
	lidY := baseY + height - 0.02
	if withEggs {
		lidAngle = -0.32
		lidY += 0.09
	}
	mhnhAddRotBox(b.roof, boxCX-0.02, lidY, cz, depth+0.10, 0.036, length+0.08, 0, 0, lidAngle)
	// Metal strap hinges along wall edge.
	for _, hz := range []float64{-length * 0.30, length * 0.30} {
		mhnhAddBox(b.metal, wallX-0.03, baseY+height-0.02, cz+hz, 0.09, 0.022, 0.038)
	}

	if withEggs {
		// Golden straw bedding layer inside nesting box.
		mhnhAddBox(b.straw, boxCX+0.01, baseY+0.09, cz, depth-0.10, 0.09, length-0.08)
		for i := 0; i < 14; i++ {
			sx := boxCX + rng.rangeF(-depth*0.38, depth*0.30)
			sz := cz + rng.rangeF(-length*0.42, length*0.42)
			yaw := rng.rangeF(0, math.Pi)
			mhnhAddRotBox(b.straw, sx, baseY+0.145, sz, 0.14, 0.014, 0.018, 0.12, yaw, 0.08)
		}
		// Clusters of smooth ovoid eggs resting in the straw compartments.
		bayZs := []float64{cz - length*0.32, cz, cz + length*0.32}
		for _, bz := range bayZs {
			for e := 0; e < 2; e++ {
				ex := boxCX + rng.rangeF(-0.07, 0.06)
				ez := bz + rng.rangeF(-0.05, 0.05)
				mhnhAddEllipsoid(b.eggs, ex, baseY+0.165, ez, 0.028, 0.036, 0.028, 6, 8)
			}
		}
	}
}

// mhnhAddCleatedRamp builds a sloped wooden chicken ramp with side rails and evenly spaced grip cleats.
func mhnhAddCleatedRamp(b *mhnhBuckets, x0, y0, z0, x1, y1, z1, width float64, cleats int) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	horiz := math.Hypot(dx, dz)
	length := math.Hypot(horiz, dy)
	if length < 1e-4 {
		return
	}
	midX, midY, midZ := (x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5
	yaw := math.Atan2(dx, dz)
	pitch := -math.Atan2(dy, horiz)

	// Main ramp plank.
	mhnhAddRotBox(b.siding, midX, midY, midZ, width, 0.032, length, pitch, yaw, 0)

	// Side edge rails along the ramp.
	dirX, dirZ := dx/horiz, dz/horiz
	perpX, perpZ := dirZ, -dirX
	for _, side := range []float64{-1, 1} {
		rx := midX + side*perpX*(width*0.5-0.016)
		rz := midZ + side*perpZ*(width*0.5-0.016)
		mhnhAddRotBox(b.trim, rx, midY+0.022, rz, 0.028, 0.034, length, pitch, yaw, 0)
	}

	// Horizontal grip cleats spaced evenly down the ramp.
	for i := 1; i <= cleats; i++ {
		t := float64(i) / float64(cleats+1)
		cx := x0 + dx*t
		cy := y0 + dy*t + 0.024
		cz := z0 + dz*t
		mhnhAddRotBox(b.trim, cx, cy, cz, width-0.04, 0.022, 0.026, pitch, yaw, 0)
	}
}

// mhnhAddAttachedRun builds a framed wire-mesh poultry run extending in +X from startX.
func mhnhAddAttachedRun(b *mhnhBuckets, rng *mhnhRNG, startX, baseY, cz, length, width, height float64, pitchedRoof bool) {
	endX := startX + length
	halfW := width * 0.5
	postT := 0.065

	// Vertical corner and intermediate timber posts.
	bays := 2
	if length >= 1.9 {
		bays = 3
	}
	for i := 0; i <= bays; i++ {
		px := startX + float64(i)*(length/float64(bays))
		mhnhAddBox(b.trim, px, baseY+height*0.5, cz-halfW, postT, height, postT)
		mhnhAddBox(b.trim, px, baseY+height*0.5, cz+halfW, postT, height, postT)
	}

	// Bottom and top perimeter rails.
	midX := startX + length*0.5
	for _, ry := range []float64{baseY + 0.04, baseY + height - 0.03} {
		mhnhAddBox(b.trim, midX, ry, cz-halfW, length, 0.055, 0.055)
		mhnhAddBox(b.trim, midX, ry, cz+halfW, length, 0.055, 0.055)
		mhnhAddBox(b.trim, endX, ry, cz, 0.055, 0.055, width)
	}
	// Mid-height stiffening rails.
	midY := baseY + height*0.50
	mhnhAddBox(b.trim, midX, midY, cz-halfW, length, 0.04, 0.04)
	mhnhAddBox(b.trim, midX, midY, cz+halfW, length, 0.04, 0.04)

	// Wire-mesh side walls (front +Z, back -Z, and far end +X).
	mhnhAddWirePanel(b.wire, startX+0.04, baseY+0.07, cz+halfW, endX-0.04, baseY+height-0.06, cz+halfW, 7, 12, 0.009)
	mhnhAddWirePanel(b.wire, startX+0.04, baseY+0.07, cz-halfW, endX-0.04, baseY+height-0.06, cz-halfW, 7, 12, 0.009)
	mhnhAddWirePanel(b.wire, endX, baseY+0.07, cz-halfW+0.04, endX, baseY+height-0.06, cz+halfW-0.04, 7, 7, 0.009)

	// Access gate frame and metal latch on the +X end wall.
	gateW := width * 0.56
	gateH := height * 0.82
	mhnhAddBox(b.trim, endX+0.02, baseY+gateH*0.5+0.06, cz-gateW*0.5, 0.04, gateH, 0.04)
	mhnhAddBox(b.trim, endX+0.02, baseY+gateH*0.5+0.06, cz+gateW*0.5, 0.04, gateH, 0.04)
	mhnhAddBox(b.metal, endX+0.045, baseY+gateH*0.55, cz+gateW*0.5, 0.03, 0.06, 0.05)

	// Top enclosure: either pitched wire/rafter roof or flat wire mesh ceiling.
	if pitchedRoof {
		peakH := 0.36
		for i := 0; i <= bays; i++ {
			px := startX + float64(i)*(length/float64(bays))
			slopeLen := math.Hypot(halfW, peakH)
			ang := math.Atan2(peakH, halfW)
			for _, side := range []float64{-1, 1} {
				mhnhAddRotBox(b.trim, px, baseY+height+peakH*0.5, cz+side*halfW*0.5, 0.05, 0.05, slopeLen, side*ang, 0, 0)
			}
		}
		mhnhAddBox(b.trim, midX, baseY+height+peakH, cz, length+0.06, 0.06, 0.06)
		for _, side := range []float64{-1, 1} {
			mhnhAddSlopedWirePanel(b.wire, midX, baseY+height, baseY+height+peakH, cz+side*halfW, cz+side*0.02, length-0.08, 4, 10)
		}
	} else {
		mhnhAddHorizWirePanel(b.wire, startX+0.04, baseY+height-0.02, cz-halfW+0.04, endX-0.04, cz+halfW-0.04, 10, 6, 0.009)
	}
	_ = rng
}

func mhnhAddRoostingPerch(b *mhnhBuckets, cx, baseY, cz, width, height float64) {
	for _, side := range []float64{-1, 1} {
		mhnhAddRotBox(b.trim, cx, baseY+height*0.5, cz+side*width*0.45, 0.045, height*1.12, 0.045, 0, 0, 0.28)
	}
	for i := 1; i <= 2; i++ {
		frac := float64(i) / 2.6
		py := baseY + height*frac
		px := cx + (0.5-frac)*0.16
		mhnhAddCylinder(b.trim, px, py, cz, 0.020, 0.020, width, 8, 2)
	}
}

func mhnhAddFeedTrough(b *mhnhBuckets, cx, baseY, cz, length, width, height float64) {
	// Galvanized trough body with sloped side lips & end caps.
	mhnhAddBox(b.metal, cx, baseY+0.015, cz, length, 0.03, width*0.76)
	mhnhAddRotBox(b.metal, cx, baseY+height*0.5, cz+width*0.44, length, height, 0.018, 0.22, 0, 0)
	mhnhAddRotBox(b.metal, cx, baseY+height*0.5, cz-width*0.44, length, height, 0.018, -0.22, 0, 0)
	mhnhAddBox(b.metal, cx-length*0.5, baseY+height*0.5, cz, 0.022, height, width)
	mhnhAddBox(b.metal, cx+length*0.5, baseY+height*0.5, cz, 0.022, height, width)
	// Anti-roost spinner bar over the trough.
	mhnhAddCylinder(b.metal, cx, baseY+height+0.04, cz, 0.010, 0.010, length, 8, 0)
	// Golden grain/feed fill inside trough.
	mhnhAddBox(b.straw, cx, baseY+height*0.55, cz, length-0.05, height*0.42, width*0.66)
}

func mhnhAddWaterer(b *mhnhBuckets, cx, baseY, cz, radius, height float64) {
	// Wide circular drinking saucer pan + tapered cylindrical tank + conical cap.
	mhnhAddCylinder(b.metal, cx, baseY, cz, radius*1.15, radius*1.25, 0.045, 14, 1)
	mhnhAddCylinder(b.metal, cx, baseY+0.04, cz, radius*0.80, radius*0.76, height*0.68, 14, 1)
	mhnhAddCylinder(b.metal, cx, baseY+0.04+height*0.68, cz, radius*0.80, 0.02, height*0.28, 14, 1)
	// Top carrying ring handle.
	mhnhAddCylinder(b.metal, cx, baseY+0.04+height*0.95, cz, 0.032, 0.032, 0.014, 10, 0)
}

func mhnhAddEggBasket(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, radius, height float64) {
	mhnhAddCylinder(b.trim, cx, baseY, cz, radius*0.80, radius, height, 12, 1)
	mhnhAddCylinder(b.straw, cx, baseY+height*0.70, cz, radius*0.88, radius*0.92, height*0.28, 12, 1)
	// Curved basket handle arch.
	for i := 0; i < 6; i++ {
		t0 := math.Pi * float64(i) / 6.0
		t1 := math.Pi * float64(i+1) / 6.0
		tm := (t0 + t1) * 0.5
		ax := cx + math.Cos(tm)*radius*0.92
		ay := baseY + height + math.Sin(tm)*radius*0.88
		segLen := radius * 0.52
		mhnhAddRotBox(b.trim, ax, ay, cz, 0.020, segLen, 0.022, 0, 0, tm)
	}
	// Cluster of 5 eggs nestled in the basket straw.
	for i := 0; i < 5; i++ {
		ang := float64(i)*(2*math.Pi/5.0) + rng.rangeF(-0.2, 0.2)
		dist := radius * 0.36
		if i == 0 {
			dist = 0
		}
		ex := cx + math.Cos(ang)*dist
		ez := cz + math.Sin(ang)*dist
		mhnhAddEllipsoid(b.eggs, ex, baseY+height+0.015, ez, 0.028, 0.036, 0.028, 6, 8)
	}
}

func mhnhAddClayNestBowl(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, radius float64) {
	mhnhAddCylinder(b.trim, cx, baseY, cz, radius*0.72, radius, 0.09, 12, 1)
	mhnhAddCylinder(b.straw, cx, baseY+0.055, cz, radius*0.84, radius*0.88, 0.045, 12, 1)
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + rng.rangeF(-0.25, 0.25)
		ex := cx + math.Cos(ang)*radius*0.32
		ez := cz + math.Sin(ang)*radius*0.32
		mhnhAddEllipsoid(b.eggs, ex, baseY+0.105, ez, 0.026, 0.034, 0.026, 6, 8)
	}
}

func mhnhAddStrawScatter(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, spanX, spanZ float64, count int) {
	for i := 0; i < count; i++ {
		sx := cx + rng.rangeF(-spanX*0.5, spanX*0.5)
		sz := cz + rng.rangeF(-spanZ*0.5, spanZ*0.5)
		yaw := rng.rangeF(0, math.Pi)
		l := rng.rangeF(0.12, 0.26)
		mhnhAddRotBox(b.straw, sx, baseY+0.008, sz, l, 0.012, 0.018, 0, yaw, 0)
	}
}

func mhnhAddThatchTier(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, w, d, height float64, layers int) {
	for i := 0; i < layers; i++ {
		t := float64(i) / float64(layers)
		lw := w * (1.0 - t*0.24)
		ld := d * (1.0 - t*0.24)
		lh := height / float64(layers)
		ly := baseY + (float64(i)+0.5)*lh
		jit := rng.rangeF(-0.01, 0.01)
		mhnhAddBox(b.roof, cx+jit, ly, cz-jit, lw, lh*1.12, ld)
	}
}

func mhnhAddThatchCone(b *mhnhBuckets, rng *mhnhRNG, cx, baseY, cz, radius, height float64, segs int) {
	tiers := 4
	tierH := height / float64(tiers)
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		rBot := radius * (1.0 - t0*0.86) * (1.0 + rng.rangeF(-0.02, 0.02))
		rTop := radius * (1.0 - t1*0.92)
		if i == tiers-1 {
			rTop = 0.03
		}
		mhnhAddCylinder(b.roof, cx, baseY+float64(i)*tierH, cz, rBot, rTop, tierH*1.12, segs, 1)
	}
	// Bound straw ridge finial bundle.
	mhnhAddEllipsoid(b.straw, cx, baseY+height+0.03, cz, 0.09, 0.08, 0.09, 6, 8)
}

// --- Low-level procedural mesh primitives ---

func mhnhAddQuad(sm *mhnhSubmesh, p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	l := float32(math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z)))
	if l < 1e-7 {
		return
	}
	n = n.Scale(1.0 / l)

	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2, p3)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2, uv3)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mhnhAddTri(sm *mhnhSubmesh, p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	l := float32(math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z)))
	if l < 1e-7 {
		return
	}
	n = n.Scale(1.0 / l)

	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p0, p1, p2)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs, uv0, uv1, uv2)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

func mhnhAddBox(sm *mhnhSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mhnhAddRotBox(sm, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mhnhAddRotBox(sm *mhnhSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}

	sxr, cxr := math.Sin(rx), math.Cos(rx)
	syr, cyr := math.Sin(ry), math.Cos(ry)
	szr, czr := math.Sin(rz), math.Cos(rz)

	var v [8]math3d.Vec3
	for i, c := range corners {
		x, y, z := c[0], c[1], c[2]
		// Apply Z -> X -> Y Euler rotation.
		if rz != 0 {
			x, y = x*czr-y*szr, x*szr+y*czr
		}
		if rx != 0 {
			y, z = y*cxr-z*sxr, y*sxr+z*cxr
		}
		if ry != 0 {
			x, z = x*cyr+z*syr, -x*syr+z*cyr
		}
		v[i] = math3d.Vec3{X: float32(x + cx), Y: float32(y + cy), Z: float32(z + cz)}
	}

	u00 := math3d.Vec2{X: 0, Y: 0}
	u10 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	// +Z front
	mhnhAddQuad(sm, v[4], v[5], v[6], v[7], u00, u10, u11, u01)
	// -Z back
	mhnhAddQuad(sm, v[1], v[0], v[3], v[2], u00, u10, u11, u01)
	// +X right
	mhnhAddQuad(sm, v[5], v[1], v[2], v[6], u00, u10, u11, u01)
	// -X left
	mhnhAddQuad(sm, v[0], v[4], v[7], v[3], u00, u10, u11, u01)
	// +Y top
	mhnhAddQuad(sm, v[7], v[6], v[2], v[3], u00, u10, u11, u01)
	// -Y bottom
	mhnhAddQuad(sm, v[0], v[1], v[5], v[4], u00, u10, u11, u01)
}

func mhnhAddRoofSlabX(sm *mhnhSubmesh, x0, y0, x1, y1, cz, depth, thick float64) {
	dx, dy := x1-x0, y1-y0
	length := math.Hypot(dx, dy)
	if length < 1e-5 {
		return
	}
	midX := (x0 + x1) * 0.5
	midY := (y0 + y1) * 0.5
	ang := math.Atan2(dy, dx)
	mhnhAddRotBox(sm, midX, midY, cz, length+0.04, thick, depth, 0, 0, ang)
}

// mhnhAddGablePrismZ adds a triangular prism whose ridge runs along Z.
func mhnhAddGablePrismZ(sm *mhnhSubmesh, cx, baseY, cz, width, depth, peakH float64) {
	hw, hd := width*0.5, depth*0.5
	fL := math3d.Vec3{X: float32(cx - hw), Y: float32(baseY), Z: float32(cz + hd)}
	fR := math3d.Vec3{X: float32(cx + hw), Y: float32(baseY), Z: float32(cz + hd)}
	fT := math3d.Vec3{X: float32(cx), Y: float32(baseY + peakH), Z: float32(cz + hd)}

	bL := math3d.Vec3{X: float32(cx - hw), Y: float32(baseY), Z: float32(cz - hd)}
	bR := math3d.Vec3{X: float32(cx + hw), Y: float32(baseY), Z: float32(cz - hd)}
	bT := math3d.Vec3{X: float32(cx), Y: float32(baseY + peakH), Z: float32(cz - hd)}

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	u2 := math3d.Vec2{X: 0.5, Y: 1}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mhnhAddTri(sm, fL, fR, fT, u0, u1, u2)
	mhnhAddTri(sm, bR, bL, bT, u0, u1, u2)
	mhnhAddQuad(sm, fR, bR, bT, fT, u0, u1, u11, u01)
	mhnhAddQuad(sm, bL, fL, fT, bT, u0, u1, u11, u01)
}

// mhnhAddGablePrismX adds a thin triangular gable wall perpendicular to X.
func mhnhAddGablePrismX(sm *mhnhSubmesh, cx, baseY, cz, thick, width, peakH float64) {
	ht, hw := thick*0.5, width*0.5
	pL := math3d.Vec3{X: float32(cx + ht), Y: float32(baseY), Z: float32(cz + hw)}
	pR := math3d.Vec3{X: float32(cx + ht), Y: float32(baseY), Z: float32(cz - hw)}
	pT := math3d.Vec3{X: float32(cx + ht), Y: float32(baseY + peakH), Z: float32(cz)}

	mL := math3d.Vec3{X: float32(cx - ht), Y: float32(baseY), Z: float32(cz + hw)}
	mR := math3d.Vec3{X: float32(cx - ht), Y: float32(baseY), Z: float32(cz - hw)}
	mT := math3d.Vec3{X: float32(cx - ht), Y: float32(baseY + peakH), Z: float32(cz)}

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	u2 := math3d.Vec2{X: 0.5, Y: 1}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}

	mhnhAddTri(sm, pL, pR, pT, u0, u1, u2)
	mhnhAddTri(sm, mR, mL, mT, u0, u1, u2)
	mhnhAddQuad(sm, mL, pL, pT, mT, u0, u1, u11, u01)
	mhnhAddQuad(sm, pR, mR, mT, pT, u0, u1, u11, u01)
	mhnhAddQuad(sm, mR, pR, pL, mL, u0, u1, u11, u01)
}

// mhnhAddGambrelPrism adds a barn gambrel gable end prism along Z.
func mhnhAddGambrelPrism(sm *mhnhSubmesh, cx, baseY, cz, width, depth, midH, peakH, midFrac float64) {
	hw, hd := width*0.5, depth*0.5
	mw := hw * midFrac
	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	u11 := math3d.Vec2{X: 1, Y: 1}
	u01 := math3d.Vec2{X: 0, Y: 1}
	uT := math3d.Vec2{X: 0.5, Y: 1}

	for _, side := range []float64{1, -1} {
		z := float32(cz + side*hd)
		pBL := math3d.Vec3{X: float32(cx - hw), Y: float32(baseY), Z: z}
		pBR := math3d.Vec3{X: float32(cx + hw), Y: float32(baseY), Z: z}
		pML := math3d.Vec3{X: float32(cx - mw), Y: float32(baseY + midH), Z: z}
		pMR := math3d.Vec3{X: float32(cx + mw), Y: float32(baseY + midH), Z: z}
		pPeak := math3d.Vec3{X: float32(cx), Y: float32(baseY + peakH), Z: z}
		if side > 0 {
			mhnhAddQuad(sm, pBL, pBR, pMR, pML, u0, u1, u11, u01)
			mhnhAddTri(sm, pML, pMR, pPeak, u0, u1, uT)
		} else {
			mhnhAddQuad(sm, pBR, pBL, pML, pMR, u0, u1, u11, u01)
			mhnhAddTri(sm, pMR, pML, pPeak, u0, u1, uT)
		}
	}
}

// mhnhAddCylinder adds a closed cylinder/frustum along axis (0=X, 1=Y, 2=Z).
// For axis=1 (Y), cy is the bottom Y; for axis=0/2, (cx,cy,cz) is the center.
func mhnhAddCylinder(sm *mhnhSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int, axis int) {
	if segs < 3 {
		segs = 3
	}
	pt := func(r, ang, along float64) math3d.Vec3 {
		ca, sa := math.Cos(ang)*r, math.Sin(ang)*r
		switch axis {
		case 0:
			return math3d.Vec3{X: float32(cx + along - height*0.5), Y: float32(cy + ca), Z: float32(cz + sa)}
		case 2:
			return math3d.Vec3{X: float32(cx + ca), Y: float32(cy + sa), Z: float32(cz + along - height*0.5)}
		default:
			return math3d.Vec3{X: float32(cx + ca), Y: float32(cy + along), Z: float32(cz + sa)}
		}
	}

	cBot := pt(0, 0, 0)
	cTop := pt(0, 0, height)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := pt(rBot, a0, 0)
		b1 := pt(rBot, a1, 0)
		t0 := pt(rTop, a0, height)
		t1 := pt(rTop, a1, height)

		mhnhAddQuad(sm, b1, b0, t0, t1,
			math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		if rBot > 1e-5 {
			mhnhAddTri(sm, cBot, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0})
		}
		if rTop > 1e-5 {
			mhnhAddTri(sm, cTop, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
	}
}

func mhnhAddEllipsoid(sm *mhnhSubmesh, cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	pt := func(lat, lon int) math3d.Vec3 {
		phi := math.Pi * float64(lat) / float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		// Subtle egg-like taper toward the top pole.
		taper := 1.0 - 0.12*cp
		x := cx + rx*taper*sp*math.Cos(theta)
		y := cy + ry*cp
		z := cz + rz*taper*sp*math.Sin(theta)
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			p00 := pt(i, j)
			p01 := pt(i, j+1)
			p10 := pt(i+1, j)
			p11 := pt(i+1, j+1)
			u0 := math3d.Vec2{X: float32(j) / float32(lonSegs), Y: float32(i) / float32(latSegs)}
			u1 := math3d.Vec2{X: float32(j+1) / float32(lonSegs), Y: float32(i) / float32(latSegs)}
			u2 := math3d.Vec2{X: float32(j+1) / float32(lonSegs), Y: float32(i+1) / float32(latSegs)}
			u3 := math3d.Vec2{X: float32(j) / float32(lonSegs), Y: float32(i+1) / float32(latSegs)}
			if i == 0 {
				mhnhAddTri(sm, p00, p11, p10, u0, u2, u3)
			} else if i == latSegs-1 {
				mhnhAddTri(sm, p00, p01, p10, u0, u1, u3)
			} else {
				mhnhAddQuad(sm, p00, p01, p11, p10, u0, u1, u2, u3)
			}
		}
	}
}

// mhnhAddWirePanel builds a vertical crisscrossed chicken-wire lattice between (x0,y0,z0) and (x1,y1,z1).
func mhnhAddWirePanel(sm *mhnhSubmesh, x0, y0, z0, x1, y1, z1 float64, rows, cols int, thick float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	midX, midY, midZ := (x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5
	alongX := math.Abs(dx) >= math.Abs(dz)
	span := math.Hypot(dx, dz)

	for r := 0; r <= rows; r++ {
		y := y0 + dy*float64(r)/float64(rows)
		if alongX {
			mhnhAddBox(sm, midX, y, midZ, span, thick, thick)
		} else {
			mhnhAddBox(sm, midX, y, midZ, thick, thick, span)
		}
	}
	for c := 0; c <= cols; c++ {
		t := float64(c) / float64(cols)
		x := x0 + dx*t
		z := z0 + dz*t
		mhnhAddBox(sm, x, midY, z, thick, math.Abs(dy), thick)
	}
}

func mhnhAddHorizWirePanel(sm *mhnhSubmesh, x0, y, z0, x1, z1 float64, xDivs, zDivs int, thick float64) {
	dx, dz := x1-x0, z1-z0
	midX, midZ := (x0+x1)*0.5, (z0+z1)*0.5
	for i := 0; i <= xDivs; i++ {
		x := x0 + dx*float64(i)/float64(xDivs)
		mhnhAddBox(sm, x, y, midZ, thick, thick, math.Abs(dz))
	}
	for j := 0; j <= zDivs; j++ {
		z := z0 + dz*float64(j)/float64(zDivs)
		mhnhAddBox(sm, midX, y, z, math.Abs(dx), thick, thick)
	}
}

func mhnhAddSlopedWirePanel(sm *mhnhSubmesh, cx, y0, y1, z0, z1, length float64, rows, cols int) {
	dy, dz := y1-y0, z1-z0
	slopeLen := math.Hypot(dy, dz)
	ang := math.Atan2(dy, dz)
	thick := 0.009
	for r := 0; r <= rows; r++ {
		t := float64(r) / float64(rows)
		mhnhAddBox(sm, cx, y0+dy*t, z0+dz*t, length, thick, thick)
	}
	for c := 0; c <= cols; c++ {
		x := cx - length*0.5 + length*float64(c)/float64(cols)
		mhnhAddRotBox(sm, x, (y0+y1)*0.5, (z0+z1)*0.5, thick, thick, slopeLen, -ang, 0, 0)
	}
}
