package meshban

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
	mbnqDefaultPreset = "royal"
	mbnqDefaultScale  = 1.0
	mbnqDefaultSeats  = 8
	mbnqDefaultSeed   = int64(1)
	mbnqMinSeats      = 4
	mbnqMaxSeats      = 12
	mbnqMaxScale      = 10.0
	mbnqEmissiveScale = float32(3.2)
)

var MeshbanquetCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbanquet",
	Summary: "Generate procedural laid table GLBs: great-hall banquet tables with a chosen number of seats (royal, viking, tavern, gothic, outdoor, round), and dining tables laid for one meal (medieval trestle, Victorian mahogany, tavern planks with benches)",
	Define:  mbnqDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"medieval", "medieval"}, {"victorian", "victorian"}, {"tavern-benches", "tavern"}},
	Command: mdnngCommand,
})

type mbnqOptions struct {
	Preset  string
	Scale   float64
	Seats   int
	Feast   bool
	Candles bool
	Cloth   bool
	Finish  string
	Seed    int64
}

type mbnqReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Seats       int        `json:"seats"`
	Feast       bool       `json:"feast"`
	Candles     bool       `json:"candles"`
	Cloth       bool       `json:"cloth"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbnqResult struct {
	clikit.Result
	mbnqReport
}

func mbnqDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		seats   int
		feast   bool
		candles bool
		cloth   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbnqDefaultPreset, "banquet `style`: royal, viking, tavern, gothic, outdoor, or round")
	fs.Float64Var(&scale, "scale", mbnqDefaultScale, "uniform `scale` factor (> 0, <= 10)")
	fs.IntVar(&seats, "seats", mbnqDefaultSeats, "number of place settings (4..12)")
	fs.BoolVar(&feast, "feast", true, "populate table with platters, goblets, tankards, and bread")
	fs.BoolVar(&candles, "candles", true, "include lit table candelabras")
	fs.BoolVar(&cloth, "cloth", true, "include draped table runner or tablecloth")
	fs.StringVar(&finish, "finish", "", "material `finish`: royal, oak, viking, gothic, or rustic (empty selects style default)")
	fs.Int64Var(&seed, "seed", mbnqDefaultSeed, "deterministic PRNG `seed` for prop placement and cloth variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh banquet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh banquet needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mbnqValidPreset(presetNorm) {
			return clikit.Usagef("-style must be royal, viking, tavern, gothic, outdoor, or round, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > mbnqMaxScale {
			return clikit.Usagef("-scale must be finite and in (0, %v], got %v", mbnqMaxScale, scale)
		}
		if seats < mbnqMinSeats || seats > mbnqMaxSeats {
			return clikit.Usagef("-seats must be in [%d, %d], got %d", mbnqMinSeats, mbnqMaxSeats, seats)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mbnqValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be royal, oak, viking, gothic, or rustic, got %q", finish)
		}

		opts := mbnqOptions{
			Preset:  presetNorm,
			Scale:   scale,
			Seats:   seats,
			Feast:   feast,
			Candles: candles,
			Cloth:   cloth,
			Finish:  finishNorm,
			Seed:    seed,
		}

		rep, err := mbnqWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbnqResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbanquet"},
			mbnqReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, seats=%d, scale=%.2f, feast=%v, candles=%v, cloth=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Seats, rep.Scale, rep.Feast, rep.Candles, rep.Cloth,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbnqValidPreset(p string) bool {
	switch p {
	case "royal", "viking", "tavern", "gothic", "outdoor", "round":
		return true
	default:
		return false
	}
}

func mbnqValidFinish(f string) bool {
	switch f {
	case "royal", "oak", "viking", "gothic", "rustic":
		return true
	default:
		return false
	}
}

func mbnqResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "royal":
		return "royal"
	case "viking":
		return "viking"
	case "tavern":
		return "rustic"
	case "gothic":
		return "gothic"
	case "outdoor":
		return "oak"
	case "round":
		return "oak"
	default:
		return "royal"
	}
}

type mbnqPalette struct {
	wood       [3]float64
	woodRough  float32
	cloth      [3]float64
	clothRough float32
	metal      [3]float64
	metalRough float32
	metalSpec  float32
	feast      [3]float64
	wax        [3]float64
	flame      [3]float64
}

func mbnqPaletteForFinish(finish string) mbnqPalette {
	switch finish {
	case "oak":
		return mbnqPalette{
			wood:       mbnqSRGB(0x6b, 0x46, 0x26),
			woodRough:  0.70,
			cloth:      mbnqSRGB(0xc8, 0xb8, 0x98),
			clothRough: 0.90,
			metal:      mbnqSRGB(0xc8, 0xa2, 0x48),
			metalRough: 0.28,
			metalSpec:  0.88,
			feast:      mbnqSRGB(0xa8, 0x62, 0x2c),
			wax:        mbnqSRGB(0xe8, 0xdc, 0xc2),
			flame:      mbnqSRGB(0xff, 0xb4, 0x38),
		}
	case "viking":
		return mbnqPalette{
			wood:       mbnqSRGB(0x4a, 0x32, 0x20),
			woodRough:  0.78,
			cloth:      mbnqSRGB(0x88, 0x38, 0x2a),
			clothRough: 0.94,
			metal:      mbnqSRGB(0x68, 0x6c, 0x70),
			metalRough: 0.42,
			metalSpec:  0.82,
			feast:      mbnqSRGB(0x9a, 0x52, 0x24),
			wax:        mbnqSRGB(0xdc, 0xce, 0xaa),
			flame:      mbnqSRGB(0xff, 0x9e, 0x2c),
		}
	case "gothic":
		return mbnqPalette{
			wood:       mbnqSRGB(0x26, 0x1c, 0x1a),
			woodRough:  0.58,
			cloth:      mbnqSRGB(0x4c, 0x0c, 0x18),
			clothRough: 0.88,
			metal:      mbnqSRGB(0xb8, 0xbe, 0xc8),
			metalRough: 0.22,
			metalSpec:  0.92,
			feast:      mbnqSRGB(0x88, 0x36, 0x24),
			wax:        mbnqSRGB(0x98, 0x18, 0x20),
			flame:      mbnqSRGB(0xff, 0xc4, 0x58),
		}
	case "rustic":
		return mbnqPalette{
			wood:       mbnqSRGB(0x7c, 0x56, 0x34),
			woodRough:  0.80,
			cloth:      mbnqSRGB(0xb8, 0xa8, 0x86),
			clothRough: 0.92,
			metal:      mbnqSRGB(0x86, 0x8a, 0x90),
			metalRough: 0.38,
			metalSpec:  0.84,
			feast:      mbnqSRGB(0xc4, 0x84, 0x36),
			wax:        mbnqSRGB(0xe6, 0xd8, 0xb8),
			flame:      mbnqSRGB(0xff, 0xb0, 0x34),
		}
	default: // royal
		return mbnqPalette{
			wood:       mbnqSRGB(0x52, 0x2f, 0x1b),
			woodRough:  0.62,
			cloth:      mbnqSRGB(0x7e, 0x14, 0x1c),
			clothRough: 0.88,
			metal:      mbnqSRGB(0xd8, 0xb0, 0x42),
			metalRough: 0.24,
			metalSpec:  0.92,
			feast:      mbnqSRGB(0xb0, 0x64, 0x28),
			wax:        mbnqSRGB(0xf0, 0xe6, 0xd0),
			flame:      mbnqSRGB(0xff, 0xbc, 0x40),
		}
	}
}

func mbnqSRGB(r, g, b uint8) [3]float64 {
	conv := func(c uint8) float64 {
		v := float64(c) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return [3]float64{conv(r), conv(g), conv(b)}
}

// mbnqRNG is a deterministic splitmix64 PRNG.
type mbnqRNG struct {
	state uint64
}

func mbnqNewRNG(seed int64) *mbnqRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbnqRNG{state: s}
}

func (r *mbnqRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbnqRNG) float() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mbnqRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float()
}

type mbnqSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbnqBuckets struct {
	wood  *mbnqSubmesh
	cloth *mbnqSubmesh
	metal *mbnqSubmesh
	feast *mbnqSubmesh
	wax   *mbnqSubmesh
	flame *mbnqSubmesh
}

func mbnqBuild(opts mbnqOptions) (*scenemodel.Built, mbnqReport, error) {
	if !mbnqValidPreset(opts.Preset) {
		return nil, mbnqReport{}, fmt.Errorf("gen mesh banquet: unknown style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 || opts.Scale > mbnqMaxScale {
		return nil, mbnqReport{}, fmt.Errorf("gen mesh banquet: invalid scale %v", opts.Scale)
	}
	if opts.Seats < mbnqMinSeats || opts.Seats > mbnqMaxSeats {
		return nil, mbnqReport{}, fmt.Errorf("gen mesh banquet: seats must be in [%d, %d], got %d", mbnqMinSeats, mbnqMaxSeats, opts.Seats)
	}
	if opts.Finish != "" && !mbnqValidFinish(opts.Finish) {
		return nil, mbnqReport{}, fmt.Errorf("gen mesh banquet: unknown finish %q", opts.Finish)
	}

	resolvedFinish := mbnqResolveFinish(opts.Preset, opts.Finish)
	b := mbnqBuckets{
		wood:  &mbnqSubmesh{},
		cloth: &mbnqSubmesh{},
		metal: &mbnqSubmesh{},
		feast: &mbnqSubmesh{},
		wax:   &mbnqSubmesh{},
		flame: &mbnqSubmesh{},
	}
	rng := mbnqNewRNG(opts.Seed)

	switch opts.Preset {
	case "royal":
		mbnqBuildRoyal(opts, rng, b)
	case "viking":
		mbnqBuildViking(opts, rng, b)
	case "tavern":
		mbnqBuildTavern(opts, rng, b)
	case "gothic":
		mbnqBuildGothic(opts, rng, b)
	case "outdoor":
		mbnqBuildOutdoor(opts, rng, b)
	case "round":
		mbnqBuildRound(opts, rng, b)
	}

	allBuckets := []*mbnqSubmesh{b.wood, b.cloth, b.metal, b.feast, b.wax, b.flame}
	if opts.Scale != 1.0 {
		s := float32(opts.Scale)
		for _, sm := range allBuckets {
			for i := range sm.positions {
				sm.positions[i].X *= s
				sm.positions[i].Y *= s
				sm.positions[i].Z *= s
			}
		}
	}

	// Ground cleanly on y=0.
	minY := math.Inf(1)
	for _, sm := range allBuckets {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allBuckets {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mbnqPaletteForFinish(resolvedFinish)
	type mbnqSlot struct {
		name string
		mesh *mbnqSubmesh
		mat  scenemodel.Material
		emis bool
	}
	slots := []mbnqSlot{
		{
			name: "banquet_wood",
			mesh: b.wood,
			mat: scenemodel.Material{
				Name:        "banquet_wood",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.wood[0]), Y: float32(pal.wood[1]), Z: float32(pal.wood[2]), W: 1.0},
				Roughness:   pal.woodRough,
				Metallic:    0.02,
			},
		},
		{
			name: "banquet_cloth",
			mesh: b.cloth,
			mat: scenemodel.Material{
				Name:        "banquet_cloth",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.cloth[0]), Y: float32(pal.cloth[1]), Z: float32(pal.cloth[2]), W: 1.0},
				Roughness:   pal.clothRough,
				Metallic:    0.0,
			},
		},
		{
			name: "banquet_metal",
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:        "banquet_metal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.metal[0]), Y: float32(pal.metal[1]), Z: float32(pal.metal[2]), W: 1.0},
				Roughness:   pal.metalRough,
				Metallic:    pal.metalSpec,
			},
		},
		{
			name: "banquet_feast",
			mesh: b.feast,
			mat: scenemodel.Material{
				Name:      "banquet_feast",
				BaseColor: math3d.Vec4{X: float32(pal.feast[0]), Y: float32(pal.feast[1]), Z: float32(pal.feast[2]), W: 1.0},
				Roughness: 0.66,
				Metallic:  0.02,
			},
		},
		{
			name: "banquet_wax",
			mesh: b.wax,
			mat: scenemodel.Material{
				Name:      "banquet_wax",
				BaseColor: math3d.Vec4{X: float32(pal.wax[0]), Y: float32(pal.wax[1]), Z: float32(pal.wax[2]), W: 1.0},
				Roughness: 0.54,
				Metallic:  0.0,
			},
		},
		{
			name: "banquet_flame",
			mesh: b.flame,
			mat: scenemodel.Material{
				Name:      "banquet_flame",
				BaseColor: math3d.Vec4{X: float32(pal.flame[0]), Y: float32(pal.flame[1]), Z: float32(pal.flame[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(pal.flame[0]) * mbnqEmissiveScale,
					Y: float32(pal.flame[1]) * mbnqEmissiveScale,
					Z: float32(pal.flame[2]) * mbnqEmissiveScale,
				},
				Roughness: 0.16,
				Metallic:  0.0,
			},
			emis: true,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		if sl.emis {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("banquet")
	if err := root.AddChild(node); err != nil {
		return nil, mbnqReport{}, fmt.Errorf("gen mesh banquet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"banquet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "banquet",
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

	rep := mbnqReport{
		Preset:      opts.Preset,
		Finish:      resolvedFinish,
		Scale:       opts.Scale,
		Seats:       opts.Seats,
		Feast:       opts.Feast,
		Candles:     opts.Candles,
		Cloth:       opts.Cloth,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mbnqCleanVec3(bMin),
		BoundsMax:   mbnqCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbnqWriteGLB(outPath string, opts mbnqOptions) (mbnqReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbnqReport{}, errors.New("gen mesh banquet: output path is required")
	}

	built, rep, err := mbnqBuild(opts)
	if err != nil {
		return mbnqReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbnqReport{}, fmt.Errorf("gen mesh banquet: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbnqReport{}, fmt.Errorf("gen mesh banquet: mkdir: %w", err)
	}
	if err := mbnqWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbnqReport{}, fmt.Errorf("gen mesh banquet: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbnqWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbanquet-*.tmp")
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

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

func mbnqBuildRoyal(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	sideSeats := opts.Seats - 2
	if sideSeats < 2 {
		sideSeats = opts.Seats
	}
	perSide := (sideSeats + 1) / 2
	tableLen := math.Max(2.6, float64(perSide)*0.74+0.68)
	tableW := 1.18
	tableH := 0.78
	topThick := 0.075

	// Carved oak trestle tabletop + molded edge trim.
	mbnqAddBox(b.wood, 0, tableH-topThick*0.5, 0, tableLen, topThick, tableW, 0)
	mbnqAddBox(b.wood, 0, tableH-topThick-0.03, 0, tableLen-0.10, 0.06, tableW-0.10, 0)

	// Carved trestle piers along X.
	trestleCount := 2
	if tableLen > 3.6 {
		trestleCount = 3
	}
	for i := 0; i < trestleCount; i++ {
		tx := 0.0
		if trestleCount == 2 {
			tx = (float64(i)*2 - 1) * (tableLen*0.5 - 0.42)
		} else {
			tx = (float64(i) - 1) * (tableLen*0.5 - 0.40)
		}
		mbnqAddRoyalTrestle(b.wood, b.metal, tx, tableH-topThick, tableW*0.82)
	}
	// Central stretcher beam with wedges.
	mbnqAddBox(b.wood, 0, 0.24, 0, tableLen-0.55, 0.08, 0.09, 0)
	mbnqAddBox(b.metal, -tableLen*0.5+0.26, 0.24, 0, 0.04, 0.13, 0.03, 0)
	mbnqAddBox(b.metal, tableLen*0.5-0.26, 0.24, 0, 0.04, 0.13, 0.03, 0)

	// Draped crimson runner cloth.
	clothTopY := tableH
	if opts.Cloth {
		mbnqAddDrapedRunner(b.cloth, tableLen, 0.42, tableH+0.006, 0.28, rng.rangeF(0, math.Pi*2))
		clothTopY = tableH + 0.012
	}

	// Place high-back carved chairs along sides + head/foot ends.
	seatsPlaced := 0
	if opts.Seats >= 6 {
		// Head and foot royal chairs.
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, -tableLen*0.5-0.36, 0, math.Pi*0.5, 1.16, opts.Cloth, false)
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, tableLen*0.5+0.36, 0, -math.Pi*0.5, 1.16, opts.Cloth, false)
		seatsPlaced += 2
	}
	rem := opts.Seats - seatsPlaced
	leftCount := (rem + 1) / 2
	rightCount := rem - leftCount
	mbnqPlaceSideChairs(leftCount, tableLen-0.56, tableW*0.5+0.34, 0, rng, func(x, z, yaw float64) {
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, x, z, yaw, 1.06, opts.Cloth, false)
	})
	mbnqPlaceSideChairs(rightCount, tableLen-0.56, -(tableW*0.5 + 0.34), math.Pi, rng, func(x, z, yaw float64) {
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, x, z, yaw, 1.06, opts.Cloth, false)
	})

	// Feast settings and centerpieces.
	if opts.Feast {
		// Place settings along both sides.
		mbnqPlaceSideSettings(leftCount, tableLen-0.56, tableW*0.5-0.22, 1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.135)
			mbnqAddGoblet(b.metal, x+0.15*dir, tableH, z-0.12*dir, 0.155)
		})
		mbnqPlaceSideSettings(rightCount, tableLen-0.56, -(tableW*0.5 - 0.22), -1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.135)
			mbnqAddGoblet(b.metal, x+0.15*dir, tableH, z-0.12*dir, 0.155)
		})
		if opts.Seats >= 6 {
			mbnqAddTrencherPlate(b.metal, -tableLen*0.5+0.24, clothTopY, 0, 0.145)
			mbnqAddGoblet(b.metal, -tableLen*0.5+0.34, clothTopY, 0.16, 0.165)
			mbnqAddTrencherPlate(b.metal, tableLen*0.5-0.24, clothTopY, 0, 0.145)
			mbnqAddGoblet(b.metal, tableLen*0.5-0.34, clothTopY, -0.16, 0.165)
		}

		// Roast platters, bread loaves, and wine decanters down the center.
		platterCount := 2
		if tableLen > 3.5 {
			platterCount = 3
		}
		for i := 0; i < platterCount; i++ {
			t := (float64(i) + 0.5) / float64(platterCount)
			px := (t - 0.5) * (tableLen - 1.2)
			mbnqAddRoastPlatter(b.metal, b.feast, px, clothTopY, rng.rangeF(-0.04, 0.04), 0.24, rng.rangeF(-0.2, 0.2))
			mbnqAddBreadLoaf(b.feast, px+0.26, clothTopY, rng.rangeF(0.14, 0.22), rng.rangeF(0, math.Pi))
			mbnqAddWineFlagon(b.metal, px-0.24, clothTopY, rng.rangeF(-0.22, -0.14), 0.26)
		}
	}

	// Lit brass candelabras.
	if opts.Candles {
		candCount := 2
		if tableLen > 3.6 {
			candCount = 3
		}
		for i := 0; i < candCount; i++ {
			cx := 0.0
			if candCount == 2 {
				cx = (float64(i)*2 - 1) * (tableLen * 0.26)
			} else {
				cx = (float64(i) - 1) * (tableLen * 0.30)
			}
			mbnqAddCandelabra(b.metal, b.wax, b.flame, cx, clothTopY, 0, 0.42, 3, 0)
		}
	}
}

func mbnqBuildViking(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	perSide := (opts.Seats + 1) / 2
	tableLen := math.Max(2.5, float64(perSide)*0.68+0.55)
	tableW := 1.12
	tableH := 0.76
	topThick := 0.095

	// Heavy planked tabletop (4 thick timber planks with subtle bevel gaps).
	planks := 4
	plankW := (tableW - 0.03) / float64(planks)
	for i := 0; i < planks; i++ {
		pz := -tableW*0.5 + (float64(i)+0.5)*plankW + float64(i)*0.008
		mbnqAddBox(b.wood, 0, tableH-topThick*0.5, pz, tableLen, topThick, plankW-0.006, 0)
	}
	// Cross cleats underneath + iron end bands.
	for _, ex := range []float64{-tableLen*0.5 + 0.05, tableLen*0.5 - 0.05} {
		mbnqAddBox(b.metal, ex, tableH-topThick*0.5, 0, 0.05, topThick+0.01, tableW+0.01, 0)
	}

	// Rugged X-trestle legs with floor skids.
	trestleCount := 2
	if tableLen > 3.6 {
		trestleCount = 3
	}
	for i := 0; i < trestleCount; i++ {
		tx := 0.0
		if trestleCount == 2 {
			tx = (float64(i)*2 - 1) * (tableLen*0.5 - 0.42)
		} else {
			tx = (float64(i) - 1) * (tableLen*0.5 - 0.40)
		}
		mbnqAddVikingTrestle(b.wood, b.metal, tx, tableH-topThick, tableW*0.84)
	}
	mbnqAddBox(b.wood, 0, 0.22, 0, tableLen-0.45, 0.11, 0.11, 0)

	// Long heavy-timber benches flanking both sides.
	benchLen := tableLen - 0.20
	for _, side := range []float64{-1, 1} {
		bz := side * (tableW*0.5 + 0.36)
		mbnqAddBench(b.wood, b.metal, 0, bz, benchLen, 0.34, 0.45)
	}

	clothTopY := tableH
	if opts.Cloth {
		mbnqAddDrapedRunner(b.cloth, tableLen, 0.34, tableH+0.006, 0.22, rng.rangeF(0, math.Pi*2))
		clothTopY = tableH + 0.012
	}

	if opts.Feast {
		leftCount := (opts.Seats + 1) / 2
		rightCount := opts.Seats - leftCount
		mbnqPlaceSideSettings(leftCount, tableLen-0.50, tableW*0.5-0.22, 1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.wood, x, tableH, z, 0.13)
			if rng.float() < 0.55 {
				mbnqAddDrinkingHorn(b.feast, b.metal, x+0.14*dir, tableH, z-0.08*dir, rng.rangeF(-0.5, 0.5))
			} else {
				mbnqAddTankard(b.wood, b.metal, b.feast, x+0.14*dir, tableH, z-0.08*dir, 0.14, false)
			}
		})
		mbnqPlaceSideSettings(rightCount, tableLen-0.50, -(tableW*0.5 - 0.22), -1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.wood, x, tableH, z, 0.13)
			if rng.float() < 0.55 {
				mbnqAddDrinkingHorn(b.feast, b.metal, x+0.14*dir, tableH, z-0.08*dir, rng.rangeF(-0.5, 0.5))
			} else {
				mbnqAddTankard(b.wood, b.metal, b.feast, x+0.14*dir, tableH, z-0.08*dir, 0.14, false)
			}
		})

		// Roast haunch platters along the center.
		platterCount := 2
		if tableLen > 3.5 {
			platterCount = 3
		}
		for i := 0; i < platterCount; i++ {
			t := (float64(i) + 0.5) / float64(platterCount)
			px := (t - 0.5) * (tableLen - 1.0)
			mbnqAddRoastPlatter(b.metal, b.feast, px, clothTopY, rng.rangeF(-0.04, 0.04), 0.25, rng.rangeF(-0.3, 0.3))
			mbnqAddBreadLoaf(b.feast, px+0.25, clothTopY, rng.rangeF(-0.18, 0.18), rng.rangeF(0, math.Pi))
		}
	}

	if opts.Candles {
		ringCount := 2
		if tableLen > 3.6 {
			ringCount = 3
		}
		for i := 0; i < ringCount; i++ {
			cx := 0.0
			if ringCount == 2 {
				cx = (float64(i)*2 - 1) * (tableLen * 0.28)
			} else {
				cx = (float64(i) - 1) * (tableLen * 0.31)
			}
			mbnqAddIronCandleRing(b.metal, b.wax, b.flame, cx, clothTopY, 0, 0.16)
		}
	}
}

func mbnqBuildTavern(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	perSide := (opts.Seats + 1) / 2
	tableLen := math.Max(1.65, float64(perSide)*0.56+0.42)
	tableW := 0.94
	tableH := 0.75
	topThick := 0.065

	// Rustic planked supper tabletop + perimeter apron + 4 sturdy square legs.
	mbnqAddBox(b.wood, 0, tableH-topThick*0.5, 0, tableLen, topThick, tableW, 0)
	mbnqAddBox(b.wood, 0, tableH-topThick-0.045, 0, tableLen-0.18, 0.09, tableW-0.18, 0)
	legX := tableLen*0.5 - 0.14
	legZ := tableW*0.5 - 0.14
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbnqAddBox(b.wood, sx*legX, (tableH-topThick)*0.5, sz*legZ, 0.09, tableH-topThick, 0.09, 0)
		}
	}
	// H-stretcher.
	mbnqAddBox(b.wood, -legX, 0.20, 0, 0.06, 0.06, legZ*2, 0)
	mbnqAddBox(b.wood, legX, 0.20, 0, 0.06, 0.06, legZ*2, 0)
	mbnqAddBox(b.wood, 0, 0.20, 0, legX*2, 0.06, 0.06, 0)

	clothTopY := tableH
	if opts.Cloth {
		mbnqAddDrapedRunner(b.cloth, tableLen*0.86, 0.32, tableH+0.005, 0.16, rng.rangeF(0, math.Pi*2))
		clothTopY = tableH + 0.011
	}

	// Mismatched rustic stools around the table.
	leftCount := (opts.Seats + 1) / 2
	rightCount := opts.Seats - leftCount
	mbnqPlaceSideChairs(leftCount, tableLen-0.38, tableW*0.5+0.30, 0, rng, func(x, z, yaw float64) {
		jx := rng.rangeF(-0.04, 0.04)
		jz := rng.rangeF(-0.03, 0.05)
		sh := 0.45 + rng.rangeF(-0.025, 0.025)
		mbnqAddTavernStool(b.wood, x+jx, z+jz, sh, rng.float() < 0.55, yaw+rng.rangeF(-0.4, 0.4))
	})
	mbnqPlaceSideChairs(rightCount, tableLen-0.38, -(tableW*0.5 + 0.30), math.Pi, rng, func(x, z, yaw float64) {
		jx := rng.rangeF(-0.04, 0.04)
		jz := rng.rangeF(-0.05, 0.03)
		sh := 0.45 + rng.rangeF(-0.025, 0.025)
		mbnqAddTavernStool(b.wood, x+jx, z+jz, sh, rng.float() < 0.55, yaw+rng.rangeF(-0.4, 0.4))
	})

	if opts.Feast {
		// Foaming ale mugs at seats.
		mbnqPlaceSideSettings(leftCount, tableLen-0.42, tableW*0.5-0.19, 1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.115)
			mbnqAddTankard(b.wood, b.metal, b.wax, x+0.13*dir, tableH, z-0.06*dir, 0.135, true)
		})
		mbnqPlaceSideSettings(rightCount, tableLen-0.42, -(tableW*0.5 - 0.19), -1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.115)
			mbnqAddTankard(b.wood, b.metal, b.wax, x+0.13*dir, tableH, z-0.06*dir, 0.135, true)
		})

		// Cheese wheel + bread loaf + flagon at center.
		mbnqAddCheeseWheel(b.feast, b.wood, -0.22, clothTopY, 0.04, 0.145)
		mbnqAddBreadLoaf(b.feast, 0.22, clothTopY, -0.05, 0.35)
		mbnqAddWineFlagon(b.metal, 0.02, clothTopY, -0.14, 0.22)
	}

	if opts.Candles {
		mbnqAddSaucerCandle(b.metal, b.wax, b.flame, 0, clothTopY, 0.08, 0.16)
		if tableLen > 2.4 {
			mbnqAddSaucerCandle(b.metal, b.wax, b.flame, -tableLen*0.30, clothTopY, -0.04, 0.14)
			mbnqAddSaucerCandle(b.metal, b.wax, b.flame, tableLen*0.30, clothTopY, -0.04, 0.15)
		}
	}
}

func mbnqBuildGothic(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	sideSeats := opts.Seats - 2
	if sideSeats < 2 {
		sideSeats = opts.Seats
	}
	perSide := (sideSeats + 1) / 2
	tableLen := math.Max(2.8, float64(perSide)*0.76+0.72)
	tableW := 1.24
	tableH := 0.80
	topThick := 0.08

	// Dark carved tabletop and molded skirt.
	mbnqAddBox(b.wood, 0, tableH-topThick*0.5, 0, tableLen, topThick, tableW, 0)
	mbnqAddBox(b.wood, 0, tableH-topThick-0.04, 0, tableLen-0.12, 0.08, tableW-0.12, 0)

	// Ornate carved pedestal columns.
	pedCount := 2
	if tableLen > 3.8 {
		pedCount = 3
	}
	for i := 0; i < pedCount; i++ {
		px := 0.0
		if pedCount == 2 {
			px = (float64(i)*2 - 1) * (tableLen*0.5 - 0.55)
		} else {
			px = (float64(i) - 1) * (tableLen*0.5 - 0.50)
		}
		mbnqAddGothicPedestal(b.wood, b.metal, px, tableH-topThick)
	}

	clothTopY := tableH
	if opts.Cloth {
		// Opulent full-width draped dark velvet tablecloth with pleated overhang.
		mbnqAddFullTablecloth(b.cloth, tableLen, tableW, tableH+0.006, 0.34, rng.rangeF(0, math.Pi*2))
		clothTopY = tableH + 0.012
	}

	// Tall carved gothic chairs.
	seatsPlaced := 0
	if opts.Seats >= 6 {
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, -tableLen*0.5-0.40, 0, math.Pi*0.5, 1.38, opts.Cloth, true)
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, tableLen*0.5+0.40, 0, -math.Pi*0.5, 1.38, opts.Cloth, true)
		seatsPlaced += 2
	}
	rem := opts.Seats - seatsPlaced
	leftCount := (rem + 1) / 2
	rightCount := rem - leftCount
	mbnqPlaceSideChairs(leftCount, tableLen-0.60, tableW*0.5+0.36, 0, rng, func(x, z, yaw float64) {
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, x, z, yaw, 1.28, opts.Cloth, true)
	})
	mbnqPlaceSideChairs(rightCount, tableLen-0.60, -(tableW*0.5 + 0.36), math.Pi, rng, func(x, z, yaw float64) {
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, x, z, yaw, 1.28, opts.Cloth, true)
	})

	if opts.Feast {
		mbnqPlaceSideSettings(leftCount, tableLen-0.60, tableW*0.5-0.23, 1, clothTopY, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, clothTopY, z, 0.14)
			mbnqAddGoblet(b.metal, x+0.15*dir, clothTopY, z-0.12*dir, 0.18)
		})
		mbnqPlaceSideSettings(rightCount, tableLen-0.60, -(tableW*0.5 - 0.23), -1, clothTopY, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, clothTopY, z, 0.14)
			mbnqAddGoblet(b.metal, x+0.15*dir, clothTopY, z-0.12*dir, 0.18)
		})
		mbnqAddRoastPlatter(b.metal, b.feast, 0, clothTopY, 0, 0.26, 0)
		mbnqAddWineFlagon(b.metal, -0.34, clothTopY, 0.12, 0.29)
		mbnqAddWineFlagon(b.metal, 0.34, clothTopY, -0.12, 0.29)
	}

	if opts.Candles {
		candCount := 2
		if tableLen > 3.6 {
			candCount = 3
		}
		for i := 0; i < candCount; i++ {
			cx := 0.0
			if candCount == 2 {
				cx = (float64(i)*2 - 1) * (tableLen * 0.28)
			} else {
				cx = (float64(i) - 1) * (tableLen * 0.32)
			}
			mbnqAddCandelabra(b.metal, b.wax, b.flame, cx, clothTopY, 0, 0.52, 5, 0)
		}
	}
}

func mbnqBuildOutdoor(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	perSide := (opts.Seats + 1) / 2
	tableLen := math.Max(2.6, float64(perSide)*0.68+0.50)
	tableW := 1.04
	tableH := 0.76
	topThick := 0.065

	// Planked festival picnic tabletop.
	for i := 0; i < 4; i++ {
		pz := -tableW*0.5 + (float64(i)+0.5)*(tableW/4.0)
		mbnqAddBox(b.wood, 0, tableH-topThick*0.5, pz, tableLen, topThick, tableW/4.0-0.012, 0)
	}

	// A-frame trestles with integrated benches.
	frameCount := 2
	if tableLen > 3.6 {
		frameCount = 3
	}
	for i := 0; i < frameCount; i++ {
		fx := 0.0
		if frameCount == 2 {
			fx = (float64(i)*2 - 1) * (tableLen*0.5 - 0.44)
		} else {
			fx = (float64(i) - 1) * (tableLen*0.5 - 0.42)
		}
		mbnqAddPicnicFrame(b.wood, b.metal, fx, tableH-topThick, tableW)
	}
	// Integrated side bench planks.
	for _, side := range []float64{-1, 1} {
		bz := side * (tableW*0.5 + 0.32)
		mbnqAddBox(b.wood, 0, 0.44, bz, tableLen, 0.055, 0.30, 0)
	}

	// Four corner canopy posts + top perimeter frame + festive triangular pennants.
	postH := 2.35
	postX := tableLen*0.5 - 0.10
	postZ := tableW*0.5 + 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mbnqAddBox(b.wood, sx*postX, postH*0.5, sz*postZ, 0.095, postH, 0.095, 0)
			mbnqAddCylinder(b.metal, sx*postX, postH, sz*postZ, 0.055, 0.015, 0.14, 8, true, true)
		}
	}
	// Top perimeter rails.
	mbnqAddBox(b.wood, 0, postH-0.05, postZ, postX*2+0.12, 0.08, 0.07, 0)
	mbnqAddBox(b.wood, 0, postH-0.05, -postZ, postX*2+0.12, 0.08, 0.07, 0)
	mbnqAddBox(b.wood, -postX, postH-0.05, 0, 0.07, 0.08, postZ*2+0.12, 0)
	mbnqAddBox(b.wood, postX, postH-0.05, 0, 0.07, 0.08, postZ*2+0.12, 0)

	// Pennant bunting along the two long rails.
	pennantCount := int(math.Max(4, math.Round(tableLen/0.38)))
	step := (postX*2 - 0.24) / float64(pennantCount)
	for _, sz := range []float64{-1, 1} {
		for i := 0; i < pennantCount; i++ {
			px := -postX + 0.12 + (float64(i)+0.5)*step
			mbnqAddPennant(b.cloth, px, postH-0.09, sz*postZ, step*0.72, 0.24)
		}
	}

	clothTopY := tableH
	if opts.Cloth {
		mbnqAddDrapedRunner(b.cloth, tableLen, 0.36, tableH+0.006, 0.22, rng.rangeF(0, math.Pi*2))
		clothTopY = tableH + 0.012
	}

	if opts.Feast {
		leftCount := (opts.Seats + 1) / 2
		rightCount := opts.Seats - leftCount
		mbnqPlaceSideSettings(leftCount, tableLen-0.46, tableW*0.5-0.20, 1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.125)
			mbnqAddTankard(b.wood, b.metal, b.wax, x+0.13*dir, tableH, z-0.08*dir, 0.135, true)
		})
		mbnqPlaceSideSettings(rightCount, tableLen-0.46, -(tableW*0.5 - 0.20), -1, tableH, rng, func(x, z, dir float64) {
			mbnqAddTrencherPlate(b.metal, x, tableH, z, 0.125)
			mbnqAddTankard(b.wood, b.metal, b.wax, x+0.13*dir, tableH, z-0.08*dir, 0.135, true)
		})
		mbnqAddRoastPlatter(b.metal, b.feast, -tableLen*0.18, clothTopY, 0, 0.23, 0.12)
		mbnqAddRoastPlatter(b.metal, b.feast, tableLen*0.18, clothTopY, 0, 0.23, -0.12)
		mbnqAddBreadLoaf(b.feast, 0, clothTopY, 0.08, 0.2)
		mbnqAddWineFlagon(b.metal, 0, clothTopY, -0.10, 0.24)
	}

	if opts.Candles {
		mbnqAddSaucerCandle(b.metal, b.wax, b.flame, -tableLen*0.32, clothTopY, 0, 0.18)
		mbnqAddSaucerCandle(b.metal, b.wax, b.flame, tableLen*0.32, clothTopY, 0, 0.18)
	}
}

func mbnqBuildRound(opts mbnqOptions, rng *mbnqRNG, b mbnqBuckets) {
	radius := math.Max(1.05, float64(opts.Seats)*0.155)
	tableH := 0.78
	topThick := 0.085

	// Carved circular oak tabletop with molded rim and stepped central pedestal.
	mbnqAddCylinder(b.wood, 0, tableH-topThick, 0, radius, radius, topThick, 32, true, true)
	mbnqAddCylinder(b.wood, 0, tableH-topThick-0.045, 0, radius-0.08, radius-0.06, 0.045, 32, true, true)
	// Decorative brass inlay ring near perimeter.
	mbnqAddCylinder(b.metal, 0, tableH+0.001, 0, radius-0.10, radius-0.10, 0.004, 32, false, true)
	mbnqAddCylinder(b.wood, 0, tableH+0.002, 0, radius-0.14, radius-0.14, 0.004, 32, false, true)

	// Stepped central pedestal + 4 radial buttress legs.
	pedProfile := []mbnqProfPt{
		{r: radius * 0.44, y: 0.0},
		{r: radius * 0.44, y: 0.08},
		{r: radius * 0.34, y: 0.14},
		{r: radius * 0.22, y: 0.24},
		{r: radius * 0.19, y: 0.42},
		{r: radius * 0.25, y: 0.56},
		{r: radius * 0.36, y: tableH - topThick - 0.04},
	}
	mbnqAddLathe(b.wood, 0, 0, 0, pedProfile, 20, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		cx := math.Cos(ang) * radius * 0.38
		cz := math.Sin(ang) * radius * 0.38
		mbnqAddBox(b.wood, cx, 0.10, cz, radius*0.42, 0.14, 0.11, -ang)
	}

	clothTopY := tableH + 0.006
	if opts.Cloth {
		// Circular center medallion cloth with scalloped drape.
		mbnqAddCylinder(b.cloth, 0, tableH+0.005, 0, radius*0.56, radius*0.56, 0.008, 28, true, true)
		clothTopY = tableH + 0.013
	}

	// Knightly chairs arranged radially around the perimeter.
	for i := 0; i < opts.Seats; i++ {
		ang := float64(i) * (2 * math.Pi / float64(opts.Seats))
		chairDist := radius + 0.36
		cx := math.Cos(ang) * chairDist
		cz := math.Sin(ang) * chairDist
		// Chair faces inward toward origin.
		yaw := math.Atan2(-cx, -cz)
		mbnqAddHighBackChair(b.wood, b.cloth, b.metal, cx, cz, yaw, 1.12, opts.Cloth, false)

		if opts.Feast {
			plateDist := radius - 0.24
			px := math.Cos(ang) * plateDist
			pz := math.Sin(ang) * plateDist
			mbnqAddTrencherPlate(b.metal, px, tableH+0.005, pz, 0.13)

			gAng := ang + 0.18
			gx := math.Cos(gAng) * (radius - 0.28)
			gz := math.Sin(gAng) * (radius - 0.28)
			mbnqAddGoblet(b.metal, gx, tableH+0.005, gz, 0.16)
		}
	}

	if opts.Feast {
		// Inner ring of roast platters, bread loaves, and wine flagons.
		innerR := radius * 0.36
		for i := 0; i < 3; i++ {
			ang := float64(i)*(2*math.Pi/3.0) + rng.rangeF(-0.1, 0.1)
			px := math.Cos(ang) * innerR
			pz := math.Sin(ang) * innerR
			mbnqAddRoastPlatter(b.metal, b.feast, px, clothTopY, pz, 0.20, ang)

			bAng := ang + math.Pi/3.0
			mbnqAddBreadLoaf(b.feast, math.Cos(bAng)*innerR*0.92, clothTopY, math.Sin(bAng)*innerR*0.92, bAng)
			mbnqAddWineFlagon(b.metal, math.Cos(bAng+0.28)*innerR*0.76, clothTopY, math.Sin(bAng+0.28)*innerR*0.76, 0.24)
		}
	}

	if opts.Candles {
		mbnqAddCandelabra(b.metal, b.wax, b.flame, 0, clothTopY, 0, 0.48, 5, 0)
	}
}

// ---------------------------------------------------------------------------
// Furniture & prop assemblies
// ---------------------------------------------------------------------------

func mbnqAddRoyalTrestle(wood, metal *mbnqSubmesh, x, underH, spanZ float64) {
	// Wide arched floor foot.
	mbnqAddBox(wood, x, 0.045, 0, 0.14, 0.09, spanZ, 0)
	mbnqAddBox(wood, x, 0.11, 0, 0.12, 0.06, spanZ*0.72, 0)
	// Twin carved columns.
	for _, sz := range []float64{-1, 1} {
		mbnqAddBox(wood, x, underH*0.5, sz*spanZ*0.28, 0.11, underH-0.12, 0.11, 0)
		mbnqAddBox(metal, x, underH*0.5, sz*spanZ*0.28, 0.125, 0.05, 0.125, 0)
	}
	// Top bolster beam.
	mbnqAddBox(wood, x, underH-0.05, 0, 0.13, 0.10, spanZ*0.92, 0)
}

func mbnqAddVikingTrestle(wood, metal *mbnqSubmesh, x, underH, spanZ float64) {
	// Heavy timber floor skid + top bolster.
	mbnqAddBox(wood, x, 0.055, 0, 0.15, 0.11, spanZ, 0)
	mbnqAddBox(wood, x, underH-0.055, 0, 0.14, 0.11, spanZ*0.94, 0)
	// Sturdy X-braced timber legs.
	mbnqAddStrut(wood, x, 0.09, -spanZ*0.36, x, underH-0.08, spanZ*0.36, 0.10, 0.10)
	mbnqAddStrut(wood, x, 0.09, spanZ*0.36, x, underH-0.08, -spanZ*0.36, 0.10, 0.10)
	// Iron center bolt plate.
	mbnqAddBox(metal, x, underH*0.5, 0, 0.13, 0.14, 0.14, 0)
}

func mbnqAddGothicPedestal(wood, metal *mbnqSubmesh, x, underH float64) {
	prof := []mbnqProfPt{
		{r: 0.34, y: 0.0},
		{r: 0.34, y: 0.07},
		{r: 0.25, y: 0.14},
		{r: 0.14, y: 0.24},
		{r: 0.12, y: underH * 0.56},
		{r: 0.17, y: underH * 0.72},
		{r: 0.28, y: underH - 0.02},
	}
	mbnqAddLathe(wood, x, 0, 0, prof, 14, true, true)
	mbnqAddCylinder(metal, x, underH*0.54, 0, 0.145, 0.145, 0.04, 14, true, true)
}

func mbnqAddPicnicFrame(wood, metal *mbnqSubmesh, x, underH, tableW float64) {
	benchSpan := tableW + 0.88
	// Horizontal bench support beam.
	mbnqAddBox(wood, x, 0.39, 0, 0.08, 0.08, benchSpan, 0)
	// A-frame angled legs.
	mbnqAddStrut(wood, x, 0.0, -tableW*0.48, x, underH, -tableW*0.26, 0.08, 0.08)
	mbnqAddStrut(wood, x, 0.0, tableW*0.48, x, underH, tableW*0.26, 0.08, 0.08)
	mbnqAddBox(wood, x, underH-0.04, 0, 0.08, 0.08, tableW*0.86, 0)
	// Iron gusset brackets.
	mbnqAddBox(metal, x, 0.39, -tableW*0.36, 0.095, 0.10, 0.06, 0)
	mbnqAddBox(metal, x, 0.39, tableW*0.36, 0.095, 0.10, 0.06, 0)
}

func mbnqAddBench(wood, metal *mbnqSubmesh, cx, cz, length, width, height float64) {
	mbnqAddBox(wood, cx, height-0.03, cz, length, 0.06, width, 0)
	legCount := 2
	if length > 3.2 {
		legCount = 3
	}
	for i := 0; i < legCount; i++ {
		lx := cx
		if legCount == 2 {
			lx = cx + (float64(i)*2-1)*(length*0.5-0.28)
		} else {
			lx = cx + (float64(i)-1)*(length*0.5-0.26)
		}
		mbnqAddBox(wood, lx, (height-0.06)*0.5, cz, 0.08, height-0.06, width*0.84, 0)
		mbnqAddBox(metal, lx, height-0.03, cz, 0.05, 0.068, width+0.01, 0)
	}
	mbnqAddBox(wood, cx, 0.16, cz, length-0.44, 0.055, 0.06, 0)
}

func mbnqAddHighBackChair(wood, cloth, metal *mbnqSubmesh, cx, cz, yaw, backH float64, withCushion, gothic bool) {
	seatW := 0.46
	seatD := 0.44
	seatH := 0.46
	cosY := math.Cos(yaw)
	sinY := math.Sin(yaw)

	local := func(lx, ly, lz float64) (float64, float64, float64) {
		wx := cx + lx*cosY + lz*sinY
		wz := cz - lx*sinY + lz*cosY
		return wx, ly, wz
	}

	// Four legs (local -Z is back of chair, +Z is front facing table).
	legOffX := seatW*0.5 - 0.035
	legOffZ := seatD*0.5 - 0.035
	// Front legs.
	for _, sx := range []float64{-1, 1} {
		wx, wy, wz := local(sx*legOffX, seatH*0.5, legOffZ)
		mbnqAddBox(wood, wx, wy, wz, 0.05, seatH, 0.05, yaw)
	}
	// Rear stiles extending full height to backrest top.
	for _, sx := range []float64{-1, 1} {
		wx, wy, wz := local(sx*legOffX, backH*0.5, -legOffZ)
		mbnqAddBox(wood, wx, wy, wz, 0.055, backH, 0.055, yaw)
		// Finials on top of stiles.
		fx, _, fz := local(sx*legOffX, backH, -legOffZ)
		if gothic {
			mbnqAddCylinder(metal, fx, backH, fz, 0.032, 0.005, 0.12, 6, true, true)
		} else {
			mbnqAddEllipsoid(metal, fx, backH+0.035, fz, 0.032, 0.04, 0.032, 8, 6, yaw)
		}
	}

	// Seat frame + optional upholstered cushion.
	wx, wy, wz := local(0, seatH-0.025, 0)
	mbnqAddBox(wood, wx, wy, wz, seatW, 0.05, seatD, yaw)
	if withCushion {
		ux, uy, uz := local(0, seatH+0.018, 0.01)
		mbnqAddBox(cloth, ux, uy, uz, seatW-0.06, 0.036, seatD-0.08, yaw)
	}

	// Lower stretchers.
	for _, sx := range []float64{-1, 1} {
		sxW, syW, szW := local(sx*legOffX, 0.16, 0)
		mbnqAddBox(wood, sxW, syW, szW, 0.035, 0.035, seatD-0.07, yaw)
	}
	bxW, byW, bzW := local(0, 0.16, -legOffZ)
	mbnqAddBox(wood, bxW, byW, bzW, seatW-0.07, 0.035, 0.035, yaw)

	// Backrest crest rail + vertical splat / gothic lancet arch.
	topRailY := backH - 0.06
	rx, ry, rz := local(0, topRailY, -legOffZ)
	mbnqAddBox(wood, rx, ry, rz, seatW-0.04, 0.08, 0.04, yaw)
	midRailY := seatH + 0.14
	mx, my, mz := local(0, midRailY, -legOffZ)
	mbnqAddBox(wood, mx, my, mz, seatW-0.06, 0.05, 0.035, yaw)

	panelH := topRailY - midRailY
	px, py, pz := local(0, midRailY+panelH*0.5, -legOffZ)
	if gothic {
		// Pointed spire crest + tall upholstered/carved panel.
		mbnqAddBox(wood, px, py, pz, seatW*0.42, panelH, 0.03, yaw)
		cxTop, _, czTop := local(0, backH, -legOffZ)
		mbnqAddCylinder(wood, cxTop, backH-0.02, czTop, 0.09, 0.01, 0.16, 4, true, true)
	} else {
		mbnqAddBox(wood, px, py, pz, seatW*0.52, panelH, 0.028, yaw)
		if withCushion {
			cxB, cyB, czB := local(0, midRailY+panelH*0.5, -legOffZ+0.02)
			mbnqAddBox(cloth, cxB, cyB, czB, seatW*0.44, panelH*0.78, 0.024, yaw)
		}
	}
}

func mbnqAddTavernStool(wood *mbnqSubmesh, cx, cz, height float64, roundSeat bool, yaw float64) {
	if roundSeat {
		mbnqAddCylinder(wood, cx, height-0.045, cz, 0.175, 0.18, 0.045, 12, true, true)
		for i := 0; i < 3; i++ {
			a := yaw + float64(i)*(2*math.Pi/3.0)
			mbnqAddStrut(wood,
				cx+math.Cos(a)*0.14, 0, cz+math.Sin(a)*0.14,
				cx+math.Cos(a)*0.09, height-0.04, cz+math.Sin(a)*0.09,
				0.038, 0.038)
		}
	} else {
		mbnqAddBox(wood, cx, height-0.024, cz, 0.34, 0.048, 0.34, yaw)
		cosY, sinY := math.Cos(yaw), math.Sin(yaw)
		for _, sx := range []float64{-0.11, 0.11} {
			for _, sz := range []float64{-0.11, 0.11} {
				bx := cx + sx*cosY + sz*sinY
				bz := cz - sx*sinY + sz*cosY
				mbnqAddBox(wood, bx, (height-0.045)*0.5, bz, 0.042, height-0.045, 0.042, yaw)
			}
		}
	}
}

func mbnqAddDrapedRunner(cloth *mbnqSubmesh, tableLen, runnerW, topY, dropH, phase float64) {
	// Subdivided cloth strip across top + curved overhanging ends at -X and +X.
	segZ := 8
	topSegX := 16
	dropSeg := 6
	thick := 0.008

	type pt struct{ x, y float64 }
	path := make([]pt, 0, topSegX+dropSeg*2+1)
	halfL := tableLen * 0.5
	// Left overhang (-X).
	for i := dropSeg; i >= 1; i-- {
		t := float64(i) / float64(dropSeg)
		x := -halfL - 0.015 - 0.012*math.Sin(t*math.Pi)
		y := topY - t*dropH
		path = append(path, pt{x, y})
	}
	// Top surface.
	for i := 0; i <= topSegX; i++ {
		t := float64(i) / float64(topSegX)
		x := -halfL + t*tableLen
		path = append(path, pt{x, topY})
	}
	// Right overhang (+X).
	for i := 1; i <= dropSeg; i++ {
		t := float64(i) / float64(dropSeg)
		x := halfL + 0.015 + 0.012*math.Sin(t*math.Pi)
		y := topY - t*dropH
		path = append(path, pt{x, y})
	}

	// Build top and bottom sheets of the thin cloth ribbon so it renders cleanly from all angles.
	cols := segZ + 1
	rows := len(path)
	topVerts := make([]uint32, rows*cols)
	botVerts := make([]uint32, rows*cols)

	for r := 0; r < rows; r++ {
		p := path[r]
		isDrop := r < dropSeg || r > dropSeg+topSegX
		for c := 0; c < cols; c++ {
			v := float64(c) / float64(segZ)
			z := (v - 0.5) * runnerW
			ripple := 0.0
			if isDrop {
				ripple = 0.009 * math.Sin(v*math.Pi*3.0+phase)
			}
			u := float64(r) / float64(rows-1)
			nx, ny, nz := 0.0, 1.0, 0.0
			ox, oy := 0.0, -thick
			if r < dropSeg {
				nx, ny = -1.0, 0.0
				ox, oy = thick, 0.0
			} else if r > dropSeg+topSegX {
				nx, ny = 1.0, 0.0
				ox, oy = -thick, 0.0
			}
			px := p.x + ripple*nx
			py := p.y
			topVerts[r*cols+c] = cloth.addVertex(px, py, z, nx, ny, nz, u, v)
			botVerts[r*cols+c] = cloth.addVertex(px+ox, py+oy, z, -nx, -ny, -nz, u, v)
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			a := topVerts[r*cols+c]
			b := topVerts[(r+1)*cols+c]
			d := topVerts[(r+1)*cols+(c+1)]
			e := topVerts[r*cols+(c+1)]
			cloth.addQuad(a, e, d, b)

			a2 := botVerts[r*cols+c]
			b2 := botVerts[(r+1)*cols+c]
			d2 := botVerts[(r+1)*cols+(c+1)]
			e2 := botVerts[r*cols+(c+1)]
			cloth.addQuad(a2, b2, d2, e2)
		}
	}
}

func mbnqAddFullTablecloth(cloth *mbnqSubmesh, tableLen, tableW, topY, dropH, phase float64) {
	// Top sheet slightly larger than tabletop.
	mbnqAddBox(cloth, 0, topY-0.004, 0, tableLen+0.03, 0.012, tableW+0.03, 0)
	// Four pleated hanging skirts around perimeter.
	mbnqAddPleatedSkirt(cloth, -tableLen*0.5-0.015, tableLen*0.5+0.015, tableW*0.5+0.015, topY, dropH, 16, true, 1, phase)
	mbnqAddPleatedSkirt(cloth, -tableLen*0.5-0.015, tableLen*0.5+0.015, -(tableW*0.5 + 0.015), topY, dropH, 16, true, -1, phase+1.1)
	mbnqAddPleatedSkirt(cloth, -tableW*0.5-0.015, tableW*0.5+0.015, tableLen*0.5+0.015, topY, dropH, 10, false, 1, phase+2.2)
	mbnqAddPleatedSkirt(cloth, -tableW*0.5-0.015, tableW*0.5+0.015, -(tableLen*0.5 + 0.015), topY, dropH, 10, false, -1, phase+3.3)
}

func mbnqAddPleatedSkirt(cloth *mbnqSubmesh, a0, a1, fixedCoord, topY, dropH float64, segs int, alongX bool, outSign, phase float64) {
	thick := 0.012
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		mid := (t0 + t1) * 0.5
		pleat := 0.014 * math.Sin(mid*math.Pi*float64(segs)*0.5+phase)
		span := (a1 - a0) / float64(segs)
		center := a0 + mid*(a1-a0)
		if alongX {
			mbnqAddBox(cloth, center, topY-dropH*0.5, fixedCoord+outSign*pleat, span+0.004, dropH, thick, 0)
		} else {
			mbnqAddBox(cloth, fixedCoord+outSign*pleat, topY-dropH*0.5, center, thick, dropH, span+0.004, 0)
		}
	}
}

func mbnqAddPennant(cloth *mbnqSubmesh, cx, topY, cz, width, drop float64) {
	hw := width * 0.5
	// Front and back faces of triangular pennant.
	p0 := cloth.addVertex(cx-hw, topY, cz+0.004, 0, 0, 1, 0, 0)
	p1 := cloth.addVertex(cx+hw, topY, cz+0.004, 0, 0, 1, 1, 0)
	p2 := cloth.addVertex(cx, topY-drop, cz+0.004, 0, 0, 1, 0.5, 1)
	cloth.addTri(p0, p2, p1)

	q0 := cloth.addVertex(cx-hw, topY, cz-0.004, 0, 0, -1, 0, 0)
	q1 := cloth.addVertex(cx+hw, topY, cz-0.004, 0, 0, -1, 1, 0)
	q2 := cloth.addVertex(cx, topY-drop, cz-0.004, 0, 0, -1, 0.5, 1)
	cloth.addTri(q0, q1, q2)
}

func mbnqAddTrencherPlate(mat *mbnqSubmesh, cx, y0, cz, radius float64) {
	prof := []mbnqProfPt{
		{r: radius * 0.70, y: 0.0},
		{r: radius * 0.78, y: 0.008},
		{r: radius, y: 0.022},
		{r: radius * 0.94, y: 0.024},
		{r: radius * 0.72, y: 0.010},
		{r: 0.002, y: 0.009},
	}
	mbnqAddLathe(mat, cx, y0, cz, prof, 14, true, false)
}

func mbnqAddGoblet(metal *mbnqSubmesh, cx, y0, cz, height float64) {
	s := height / 0.16
	prof := []mbnqProfPt{
		{r: 0.036 * s, y: 0.0},
		{r: 0.034 * s, y: 0.010 * s},
		{r: 0.012 * s, y: 0.028 * s},
		{r: 0.015 * s, y: 0.056 * s},
		{r: 0.011 * s, y: 0.082 * s},
		{r: 0.036 * s, y: 0.105 * s},
		{r: 0.044 * s, y: 0.145 * s},
		{r: 0.046 * s, y: 0.160 * s},
		{r: 0.040 * s, y: 0.160 * s},
		{r: 0.032 * s, y: 0.112 * s},
	}
	mbnqAddLathe(metal, cx, y0, cz, prof, 12, true, true)
}

func mbnqAddTankard(wood, metal, foam *mbnqSubmesh, cx, y0, cz, height float64, withFoam bool) {
	rBot := 0.052
	rTop := 0.044
	mbnqAddCylinder(wood, cx, y0, cz, rBot, rTop, height, 12, true, true)
	// Metal hoops.
	mbnqAddCylinder(metal, cx, y0+height*0.18, cz, rBot+0.003, rBot+0.002, 0.014, 12, false, false)
	mbnqAddCylinder(metal, cx, y0+height*0.74, cz, rTop+0.004, rTop+0.003, 0.014, 12, false, false)
	// Handle loop on +X side.
	mbnqAddBox(wood, cx+rBot+0.022, y0+height*0.50, cz, 0.016, height*0.52, 0.018, 0)
	mbnqAddBox(wood, cx+rBot+0.008, y0+height*0.74, cz, 0.032, 0.016, 0.018, 0)
	mbnqAddBox(wood, cx+rBot+0.008, y0+height*0.26, cz, 0.032, 0.016, 0.018, 0)
	if withFoam {
		mbnqAddEllipsoid(foam, cx, y0+height+0.012, cz, rTop*0.92, 0.024, rTop*0.92, 10, 6, 0)
	}
}

func mbnqAddDrinkingHorn(horn, metal *mbnqSubmesh, cx, y0, cz, yaw float64) {
	// Curved tapered horn resting on a small iron stand.
	mbnqAddBox(metal, cx, y0+0.025, cz, 0.09, 0.05, 0.03, yaw)
	segs := 10
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	prevX, prevY, prevZ := 0.0, 0.0, 0.0
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		lx := (t - 0.45) * 0.22
		ly := 0.055 + 0.045*t*t
		lz := 0.035 * math.Sin(t*math.Pi*0.85)
		wx := cx + lx*cosY + lz*sinY
		wz := cz - lx*sinY + lz*cosY
		if i > 0 {
			r := 0.036 * (1.0 - 0.78*t)
			mbnqAddStrut(horn, prevX, prevY, prevZ, wx, y0+ly, wz, r*2, r*2)
		}
		if i == 0 {
			mbnqAddCylinder(metal, wx, y0+ly-0.02, wz, 0.040, 0.040, 0.024, 10, true, true)
		}
		prevX, prevY, prevZ = wx, y0+ly, wz
	}
}

func mbnqAddWineFlagon(metal *mbnqSubmesh, cx, y0, cz, height float64) {
	s := height / 0.26
	prof := []mbnqProfPt{
		{r: 0.052 * s, y: 0.0},
		{r: 0.048 * s, y: 0.018 * s},
		{r: 0.072 * s, y: 0.095 * s},
		{r: 0.066 * s, y: 0.145 * s},
		{r: 0.026 * s, y: 0.195 * s},
		{r: 0.034 * s, y: 0.245 * s},
		{r: 0.040 * s, y: 0.260 * s},
		{r: 0.028 * s, y: 0.258 * s},
	}
	mbnqAddLathe(metal, cx, y0, cz, prof, 12, true, true)
}

func mbnqAddRoastPlatter(metal, feast *mbnqSubmesh, cx, y0, cz, radius, yaw float64) {
	// Oval/round serving platter.
	mbnqAddCylinder(metal, cx, y0, cz, radius*0.82, radius, 0.024, 16, true, true)
	// Roast centerpiece (main roast body + two drumsticks/garnishes).
	mbnqAddEllipsoid(feast, cx, y0+0.075, cz, radius*0.64, 0.068, radius*0.44, 12, 8, yaw)
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	for _, s := range []float64{-1, 1} {
		lx := s * radius * 0.34
		lz := radius * 0.30
		wx := cx + lx*cosY + lz*sinY
		wz := cz - lx*sinY + lz*cosY
		mbnqAddEllipsoid(feast, wx, y0+0.052, wz, radius*0.20, 0.036, radius*0.16, 8, 6, yaw)
	}
}

func mbnqAddBreadLoaf(feast *mbnqSubmesh, cx, y0, cz, yaw float64) {
	mbnqAddEllipsoid(feast, cx, y0+0.042, cz, 0.125, 0.048, 0.072, 12, 8, yaw)
}

func mbnqAddCheeseWheel(feast, wood *mbnqSubmesh, cx, y0, cz, radius float64) {
	// Wooden serving board + thick cheese wheel.
	mbnqAddCylinder(wood, cx, y0, cz, radius*1.16, radius*1.16, 0.016, 14, true, true)
	mbnqAddCylinder(feast, cx, y0+0.016, cz, radius, radius, 0.072, 16, true, true)
}

func mbnqAddCandelabra(metal, wax, flame *mbnqSubmesh, cx, y0, cz, height float64, arms int, yaw float64) {
	// Turned central pedestal and stem.
	prof := []mbnqProfPt{
		{r: 0.095, y: 0.0},
		{r: 0.088, y: 0.018},
		{r: 0.035, y: 0.055},
		{r: 0.020, y: height * 0.45},
		{r: 0.032, y: height * 0.54},
		{r: 0.018, y: height * 0.85},
		{r: 0.042, y: height * 0.94},
		{r: 0.046, y: height},
	}
	mbnqAddLathe(metal, cx, y0, cz, prof, 12, true, true)
	// Central taper candle + flame.
	mbnqAddCandle(wax, flame, cx, y0+height, cz, 0.016, 0.14)

	// Side arms.
	sideCount := arms - 1
	if sideCount < 2 {
		return
	}
	armR := 0.145
	armY := y0 + height*0.76
	cupY := y0 + height*0.92
	for i := 0; i < sideCount; i++ {
		ang := yaw + float64(i)*(2*math.Pi/float64(sideCount))
		ex := cx + math.Cos(ang)*armR
		ez := cz + math.Sin(ang)*armR
		midX := cx + math.Cos(ang)*armR*0.58
		midZ := cz + math.Sin(ang)*armR*0.58
		mbnqAddStrut(metal, cx, armY, cz, midX, armY-0.035, midZ, 0.016, 0.016)
		mbnqAddStrut(metal, midX, armY-0.035, midZ, ex, cupY, ez, 0.016, 0.016)
		mbnqAddCylinder(metal, ex, cupY-0.012, ez, 0.022, 0.036, 0.020, 10, true, true)
		mbnqAddCandle(wax, flame, ex, cupY+0.008, ez, 0.014, 0.115)
	}
}

func mbnqAddIronCandleRing(metal, wax, flame *mbnqSubmesh, cx, y0, cz, radius float64) {
	// Circular iron ring resting on 3 short feet with 4 pillar candles.
	mbnqAddCylinder(metal, cx, y0+0.03, cz, radius, radius, 0.024, 16, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		px := cx + math.Cos(ang)*radius*0.78
		pz := cz + math.Sin(ang)*radius*0.78
		mbnqAddCylinder(metal, px, y0, pz, 0.022, 0.026, 0.055, 8, true, true)
		mbnqAddCandle(wax, flame, px, y0+0.055, pz, 0.022, 0.11)
	}
}

func mbnqAddSaucerCandle(metal, wax, flame *mbnqSubmesh, cx, y0, cz, candleH float64) {
	mbnqAddCylinder(metal, cx, y0, cz, 0.055, 0.068, 0.018, 12, true, true)
	mbnqAddCandle(wax, flame, cx, y0+0.018, cz, 0.024, candleH)
}

func mbnqAddCandle(wax, flame *mbnqSubmesh, cx, y0, cz, r, h float64) {
	mbnqAddCylinder(wax, cx, y0, cz, r, r*0.92, h, 10, true, true)
	// Teardrop glowing flame above wick.
	mbnqAddEllipsoid(flame, cx, y0+h+0.028, cz, r*0.62, 0.028, r*0.62, 8, 6, 0)
}

func mbnqPlaceSideChairs(count int, usableLen, z, yaw float64, rng *mbnqRNG, fn func(x, z, yaw float64)) {
	if count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		x := (t - 0.5) * usableLen
		fn(x, z, yaw+rng.rangeF(-0.04, 0.04))
	}
}

func mbnqPlaceSideSettings(count int, usableLen, z, dir, tableH float64, rng *mbnqRNG, fn func(x, z, dir float64)) {
	if count <= 0 {
		return
	}
	_ = tableH
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		x := (t-0.5)*usableLen + rng.rangeF(-0.015, 0.015)
		fn(x, z, dir)
	}
}

// ---------------------------------------------------------------------------
// Low-level mesh primitives
// ---------------------------------------------------------------------------

type mbnqProfPt struct {
	r float64
	y float64
}

func (m *mbnqSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbnqNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbnqSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbnqSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mbnqNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbnqCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbnqAddBox(m *mbnqSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	rot := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, cy + ly, cz - lx*sinY + lz*cosY
	}
	rotN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY
	}

	faces := []struct {
		n [3]float64
		p [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := rotN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := rot(f.p[i][0], f.p[i][1], f.p[i][2])
			idx[i] = m.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mbnqAddStrut(m *mbnqSubmesh, x0, y0, z0, x1, y1, z1, wx, wz float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Pick a reference up vector not parallel to u.
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	// Right = normalize(cross(u, ref)).
	tx, ty, tz := mbnqNormalize3(uy*rz-uz*ry, uz*rx-ux*rz, ux*ry-uy*rx)
	// Binormal = cross(right, u).
	bx, by, bz := mbnqNormalize3(ty*uz-tz*uy, tz*ux-tx*uz, tx*uy-ty*ux)

	hwx, hwz := wx*0.5, wz*0.5
	pt := func(base [3]float64, sx, sz float64) [3]float64 {
		return [3]float64{
			base[0] + tx*sx + bx*sz,
			base[1] + ty*sx + by*sz,
			base[2] + tz*sx + bz*sz,
		}
	}
	b0 := [3]float64{x0, y0, z0}
	b1 := [3]float64{x1, y1, z1}
	c0 := [4][3]float64{pt(b0, -hwx, -hwz), pt(b0, hwx, -hwz), pt(b0, hwx, hwz), pt(b0, -hwx, hwz)}
	c1 := [4][3]float64{pt(b1, -hwx, -hwz), pt(b1, hwx, -hwz), pt(b1, hwx, hwz), pt(b1, -hwx, hwz)}

	sideN := [4][3]float64{
		{-bx, -by, -bz},
		{tx, ty, tz},
		{bx, by, bz},
		{-tx, -ty, -tz},
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		n := sideN[i]
		v0 := m.addVertex(c0[i][0], c0[i][1], c0[i][2], n[0], n[1], n[2], 0, 0)
		v1 := m.addVertex(c0[j][0], c0[j][1], c0[j][2], n[0], n[1], n[2], 1, 0)
		v2 := m.addVertex(c1[j][0], c1[j][1], c1[j][2], n[0], n[1], n[2], 1, 1)
		v3 := m.addVertex(c1[i][0], c1[i][1], c1[i][2], n[0], n[1], n[2], 0, 1)
		m.addQuad(v0, v3, v2, v1)
	}
	// End caps.
	d0 := m.addVertex(c0[0][0], c0[0][1], c0[0][2], -ux, -uy, -uz, 0, 0)
	d1 := m.addVertex(c0[3][0], c0[3][1], c0[3][2], -ux, -uy, -uz, 1, 0)
	d2 := m.addVertex(c0[2][0], c0[2][1], c0[2][2], -ux, -uy, -uz, 1, 1)
	d3 := m.addVertex(c0[1][0], c0[1][1], c0[1][2], -ux, -uy, -uz, 0, 1)
	m.addQuad(d0, d3, d2, d1)

	e0 := m.addVertex(c1[0][0], c1[0][1], c1[0][2], ux, uy, uz, 0, 0)
	e1 := m.addVertex(c1[1][0], c1[1][1], c1[1][2], ux, uy, uz, 1, 0)
	e2 := m.addVertex(c1[2][0], c1[2][1], c1[2][2], ux, uy, uz, 1, 1)
	e3 := m.addVertex(c1[3][0], c1[3][1], c1[3][2], ux, uy, uz, 0, 1)
	m.addQuad(e0, e3, e2, e1)
}

func mbnqAddCylinder(m *mbnqSubmesh, cx, y0, cz, r0, r1, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	slopeY := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mbnqNormalize3(ca, slopeY, sa)
		ring0[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, nx, ny, nz, u, 0)
		ring1[i] = m.addVertex(cx+ca*r1, y0+h, cz+sa*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}
	if capBot && r0 > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i+1], pts[i])
		}
	}
	if capTop && r1 > 1e-6 {
		center := m.addVertex(cx, y0+h, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[i] = m.addVertex(cx+ca*r1, y0+h, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, pts[i], pts[i+1])
		}
	}
}

func mbnqAddLathe(m *mbnqSubmesh, cx, y0, cz float64, profile []mbnqProfPt, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	cols := segs + 1
	grid := make([]uint32, rows*cols)

	for r := 0; r < rows; r++ {
		p := profile[r]
		var dr, dy float64
		if r == 0 {
			dr = profile[1].r - p.r
			dy = profile[1].y - p.y
		} else if r == rows-1 {
			dr = p.r - profile[r-1].r
			dy = p.y - profile[r-1].y
		} else {
			dr = profile[r+1].r - profile[r-1].r
			dy = profile[r+1].y - profile[r-1].y
		}
		// Outward profile normal in (r, y) plane is (dy, -dr).
		nr, ny := dy, -dr
		vCoord := float64(r) / float64(rows-1)
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			grid[r*cols+c] = m.addVertex(cx+ca*p.r, y0+p.y, cz+sa*p.r, ca*nr, ny, sa*nr, u, vCoord)
		}
	}
	for r := 0; r < rows-1; r++ {
		for c := 0; c < segs; c++ {
			a := grid[r*cols+c]
			b := grid[r*cols+(c+1)]
			d := grid[(r+1)*cols+(c+1)]
			e := grid[(r+1)*cols+c]
			m.addQuad(a, e, d, b)
		}
	}
	if capBot && profile[0].r > 1e-6 {
		p := profile[0]
		center := m.addVertex(cx, y0+p.y, cz, 0, -1, 0, 0.5, 0.5)
		pts := make([]uint32, cols)
		for c := 0; c < cols; c++ {
			ang := float64(c) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[c] = m.addVertex(cx+ca*p.r, y0+p.y, cz+sa*p.r, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for c := 0; c < segs; c++ {
			m.addTri(center, pts[c+1], pts[c])
		}
	}
	if capTop && profile[rows-1].r > 1e-6 {
		p := profile[rows-1]
		center := m.addVertex(cx, y0+p.y, cz, 0, 1, 0, 0.5, 0.5)
		pts := make([]uint32, cols)
		for c := 0; c < cols; c++ {
			ang := float64(c) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts[c] = m.addVertex(cx+ca*p.r, y0+p.y, cz+sa*p.r, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for c := 0; c < segs; c++ {
			m.addTri(center, pts[c], pts[c+1])
		}
	}
}

func mbnqAddEllipsoid(m *mbnqSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int, yaw float64) {
	if uSegs < 4 || vSegs < 3 {
		return
	}
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cols := uSegs + 1
	grid := make([]uint32, (vSegs+1)*cols)
	for iv := 0; iv <= vSegs; iv++ {
		v := float64(iv) / float64(vSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for iu := 0; iu <= uSegs; iu++ {
			u := float64(iu) / float64(uSegs)
			th := u * 2 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			lx, ly, lz := cp*ct*rx, sp*ry, cp*st*rz
			nx, ny, nz := cp*ct/rx, sp/ry, cp*st/rz
			wx := cx + lx*cosY + lz*sinY
			wz := cz - lx*sinY + lz*cosY
			wnx := nx*cosY + nz*sinY
			wnz := -nx*sinY + nz*cosY
			grid[iv*cols+iu] = m.addVertex(wx, cy+ly, wz, wnx, ny, wnz, u, v)
		}
	}
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := grid[iv*cols+iu]
			b := grid[iv*cols+(iu+1)]
			d := grid[(iv+1)*cols+(iu+1)]
			e := grid[(iv+1)*cols+iu]
			if iv > 0 {
				m.addTri(a, b, d)
			}
			if iv < vSegs-1 {
				m.addTri(a, d, e)
			}
		}
	}
}
