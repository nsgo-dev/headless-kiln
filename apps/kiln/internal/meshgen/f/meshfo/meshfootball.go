package meshfo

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
	mfblDefaultPreset   = "goalpost"
	mfblDefaultPads     = 5
	mfblDefaultSeed     = int64(1)
	mfblMaxBalls        = 24
	mfblMinPads         = 1
	mfblMaxPads         = 8
	mfblRadialSegs      = 16
	mfblTubeSegs        = 12
	mfblFootballRings   = 12
	mfblFootballSectors = 16
)

var MeshfootballCommand = &clikit.Command{
	Name:    "meshfootball",
	Summary: "Generate procedural American football goalpost, college upright, down-marker chain set, blocking sled, endzone, and rugby post GLBs",
	Define:  mfblDefine,
}

type mfblResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Crossbar  float64    `json:"crossbar"`
	Upright   float64    `json:"upright"`
	Pylons    bool       `json:"pylons"`
	Balls     int        `json:"balls"`
	Pads      int        `json:"pads"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfblOptions struct {
	preset   string
	width    float64
	crossbar float64
	upright  float64
	pylons   bool
	balls    int
	pads     int
	seed     int64
}

type mfblReport struct {
	vertices  int
	triangles int
	submeshes int
	materials int
	boundsMin [3]float64
	boundsMax [3]float64
}

func mfblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		width    float64
		crossbar float64
		upright  float64
		pylons   bool
		balls    int
		pads     int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfblDefaultPreset, "football prop `style`: goalpost, college, downmarker, sled, endzone, or rugby")
	fs.Float64Var(&width, "width", 0, "crossbar, chain span, or sled `width` in meters (0 uses style default)")
	fs.Float64Var(&crossbar, "crossbar", 0, "crossbar `height` above ground in meters (0 uses style default)")
	fs.Float64Var(&upright, "upright", 0, "upright `height` above crossbar in meters (0 uses style default)")
	fs.BoolVar(&pylons, "pylons", false, "include weighted orange endzone corner pylons (enabled by default for college and endzone)")
	fs.IntVar(&balls, "balls", 0, "number of footballs to include (0..24; endzone style defaults to 3)")
	fs.IntVar(&pads, "pads", mfblDefaultPads, "number of blocking sled `pads` for sled style (1..8)")
	fs.Int64Var(&seed, "seed", mfblDefaultSeed, "deterministic PRNG `seed` for wind ribbons, down number, and ball placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh football takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh football needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "goalpost", "college", "downmarker", "sled", "endzone", "rugby":
		default:
			return clikit.Usagef("-style must be goalpost, college, downmarker, sled, endzone, or rugby, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(crossbar) || math.IsInf(crossbar, 0) || crossbar < 0 {
			return clikit.Usagef("-crossbar must be finite and >= 0, got %v", crossbar)
		}
		if math.IsNaN(upright) || math.IsInf(upright, 0) || upright < 0 {
			return clikit.Usagef("-upright must be finite and >= 0, got %v", upright)
		}
		if balls < 0 || balls > mfblMaxBalls {
			return clikit.Usagef("-balls must be in [0, %d], got %d", mfblMaxBalls, balls)
		}
		if pads < mfblMinPads || pads > mfblMaxPads {
			return clikit.Usagef("-pads must be in [%d, %d], got %d", mfblMinPads, mfblMaxPads, pads)
		}

		// Detect explicit flag overrides so presets can supply sensible defaults
		// without preventing callers from explicitly disabling pylons or balls.
		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		effPylons := pylons
		if !setFlags["pylons"] && (preset == "college" || preset == "endzone") {
			effPylons = true
		}
		effBalls := balls
		if !setFlags["balls"] && preset == "endzone" {
			effBalls = 3
		}

		opts := mfblResolveOptions(mfblOptions{
			preset:   preset,
			width:    width,
			crossbar: crossbar,
			upright:  upright,
			pylons:   effPylons,
			balls:    effBalls,
			pads:     pads,
			seed:     seed,
		})

		rep, err := mfblWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfblResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshfootball"},
			Output:    outPath,
			Preset:    opts.preset,
			Width:     mfblRound4(opts.width),
			Crossbar:  mfblRound4(opts.crossbar),
			Upright:   mfblRound4(opts.upright),
			Pylons:    opts.pylons,
			Balls:     opts.balls,
			Pads:      opts.pads,
			Seed:      opts.seed,
			Vertices:  rep.vertices,
			Triangles: rep.triangles,
			Submeshes: rep.submeshes,
			Materials: rep.materials,
			BoundsMin: rep.boundsMin,
			BoundsMax: rep.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, crossbar=%.2f, upright=%.2f, pylons=%t, balls=%d, pads=%d, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Width, doc.Crossbar, doc.Upright, doc.Pylons, doc.Balls, doc.Pads,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfblResolveOptions(opts mfblOptions) mfblOptions {
	switch opts.preset {
	case "goalpost", "endzone":
		if opts.width == 0 {
			opts.width = 5.64 // NFL 18'6"
		}
		if opts.crossbar == 0 {
			opts.crossbar = 3.05 // 10'0"
		}
		if opts.upright == 0 {
			opts.upright = 7.62 // 25'0" above crossbar
		}
	case "college":
		if opts.width == 0 {
			opts.width = 7.11 // NCAA 23'4"
		}
		if opts.crossbar == 0 {
			opts.crossbar = 3.05
		}
		if opts.upright == 0 {
			opts.upright = 6.10 // 20'0" above crossbar
		}
	case "rugby":
		if opts.width == 0 {
			opts.width = 5.60 // World Rugby 5.6m
		}
		if opts.crossbar == 0 {
			opts.crossbar = 3.00
		}
		if opts.upright == 0 {
			opts.upright = 5.50
		}
	case "downmarker":
		if opts.width == 0 {
			opts.width = 9.14 // 10 yards
		}
		if opts.crossbar == 0 {
			opts.crossbar = 2.25 // pole height
		}
		if opts.upright == 0 {
			opts.upright = 0.55 // flip-box / target height
		}
	case "sled":
		if opts.width == 0 {
			opts.width = float64(opts.pads) * 1.05
		}
		if opts.crossbar == 0 {
			opts.crossbar = 1.45 // pad top height
		}
		if opts.upright == 0 {
			opts.upright = 0.90 // pad body height
		}
	}
	return opts
}

// mfblRNG is a deterministic splitmix64 PRNG.
type mfblRNG struct {
	state uint64
}

func mfblNewRNG(seed int64) *mfblRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mfblRNG{state: s}
}

func (r *mfblRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfblRNG) float01() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mfblRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

func (r *mfblRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

// mfblSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mfblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfblSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfblNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfblSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfblSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mfblMatSet struct {
	post    *mfblSubmesh // optic-yellow painted steel posts (white for rugby)
	pad     *mfblSubmesh // team-color vinyl-wrapped foam padding
	pylon   *mfblSubmesh // bright safety-orange pylons, wind ribbons, target rings
	leather *mfblSubmesh // pebbled leather footballs
	white   *mfblSubmesh // white laces, stripes, numerals, trim
	steel   *mfblSubmesh // galvanized steel frame, runners, chains, poles
	rubber  *mfblSubmesh // dark rubber bases, down-box housing, straps, tee block
}

func mfblNewMatSet() *mfblMatSet {
	return &mfblMatSet{
		post:    &mfblSubmesh{},
		pad:     &mfblSubmesh{},
		pylon:   &mfblSubmesh{},
		leather: &mfblSubmesh{},
		white:   &mfblSubmesh{},
		steel:   &mfblSubmesh{},
		rubber:  &mfblSubmesh{},
	}
}

func (ms *mfblMatSet) all() []*mfblSubmesh {
	return []*mfblSubmesh{ms.post, ms.pad, ms.pylon, ms.leather, ms.white, ms.steel, ms.rubber}
}

func mfblBuildScene(opts mfblOptions) (*scenemodel.Built, mfblReport, error) {
	rng := mfblNewRNG(opts.seed)
	ms := mfblNewMatSet()

	switch opts.preset {
	case "goalpost":
		mfblBuildProGoalpost(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 1.8, false, rng)
		}
	case "college":
		mfblBuildCollegeGoalpost(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 1.8, false, rng)
		}
	case "endzone":
		mfblBuildProGoalpost(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 2.1, true, rng)
		}
	case "rugby":
		mfblBuildRugbyPosts(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 1.6, false, rng)
		}
	case "downmarker":
		mfblBuildDownMarkerSet(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width*0.65)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 1.5, false, rng)
		}
	case "sled":
		mfblBuildTacklingSled(ms, opts, rng)
		if opts.pylons {
			mfblBuildEndzonePylons(ms, opts.width+1.6)
		}
		if opts.balls > 0 {
			mfblBuildFootballCluster(ms, opts.balls, 0, 2.2, false, rng)
		}
	default:
		return nil, mfblReport{}, fmt.Errorf("gen mesh football: unsupported style %q", opts.preset)
	}

	// Ground all submeshes cleanly on y = 0.
	mfblGroundAll(ms)

	postColor := math3d.Vec4{X: 0.949, Y: 0.784, Z: 0.067, W: 1.0} // optic yellow #F2C811
	if opts.preset == "rugby" {
		postColor = math3d.Vec4{X: 0.925, Y: 0.937, Z: 0.949, W: 1.0} // rugby white #ECEFF2
	}

	type mfblMatDef struct {
		sub *mfblSubmesh
		mat scenemodel.Material
	}
	matDefs := []mfblMatDef{
		{
			sub: ms.post,
			mat: scenemodel.Material{
				Name:      "football_post",
				BaseColor: postColor,
				Roughness: 0.32,
				Metallic:  0.35,
			},
		},
		{
			sub: ms.pad,
			mat: scenemodel.Material{
				Name:      "football_base_pad",
				BaseColor: math3d.Vec4{X: 0.106, Y: 0.227, Z: 0.478, W: 1.0}, // team navy #1B3A7A
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.pylon,
			mat: scenemodel.Material{
				Name:      "football_pylon",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.353, Z: 0.078, W: 1.0}, // safety orange #FF5A14
				Roughness: 0.42,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.leather,
			mat: scenemodel.Material{
				Name:      "football_leather",
				BaseColor: math3d.Vec4{X: 0.431, Y: 0.208, Z: 0.106, W: 1.0}, // pebbled leather #6E351B
				Roughness: 0.55,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.white,
			mat: scenemodel.Material{
				Name:      "football_white_trim",
				BaseColor: math3d.Vec4{X: 0.949, Y: 0.957, Z: 0.969, W: 1.0}, // crisp white #F2F4F7
				Roughness: 0.48,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "football_steel_frame",
				BaseColor: math3d.Vec4{X: 0.463, Y: 0.494, Z: 0.525, W: 1.0}, // galvanized steel #767E86
				Roughness: 0.36,
				Metallic:  0.80,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "football_dark_rubber",
				BaseColor: math3d.Vec4{X: 0.114, Y: 0.129, Z: 0.149, W: 1.0}, // matte charcoal #1D2126
				Roughness: 0.64,
				Metallic:  0.14,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}
	if len(parts) == 0 {
		return nil, mfblReport{}, errors.New("gen mesh football: generated empty scene")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("football_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mfblReport{}, fmt.Errorf("gen mesh football: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"football_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "football_" + opts.preset,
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

	rep := mfblReport{
		vertices:  totalVerts,
		triangles: totalTris,
		submeshes: len(parts),
		materials: len(parts),
		boundsMin: mfblCleanVec3(bMin),
		boundsMax: mfblCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfblWriteGLB(outPath string, opts mfblOptions) (mfblReport, error) {
	built, rep, err := mfblBuildScene(opts)
	if err != nil {
		return mfblReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfblReport{}, fmt.Errorf("gen mesh football: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfblReport{}, fmt.Errorf("gen mesh football: mkdir: %w", err)
	}
	if err := mfblWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfblReport{}, fmt.Errorf("gen mesh football: write %s: %w", outPath, err)
	}
	return rep, nil
}

func mfblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfootball-*.tmp")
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

func mfblGroundAll(ms *mfblMatSet) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].Y -= shift
		}
	}
}

// --- Preset Builders ---

// mfblBuildProGoalpost builds an NFL-style single-gooseneck yellow upright
// with a padded vertical stem, steel anchor flange, crossbar, dual tall
// uprights, and fluttering orange wind ribbons.
func mfblBuildProGoalpost(ms *mfblMatSet, opts mfblOptions, rng *mfblRNG) {
	halfW := opts.width * 0.5
	cbY := opts.crossbar
	topY := cbY + opts.upright
	offsetZ := -math.Max(1.2, math.Min(2.2, cbY*0.60))

	stemR := 0.115
	barR := 0.085
	upR := 0.068

	// Ground steel base plate and four anchor bolts at (0, 0, offsetZ).
	mfblAddBox(ms.steel, 0, 0.03, offsetZ, 0.72, 0.06, 0.72)
	for _, sx := range []float64{-0.26, 0.26} {
		for _, sz := range []float64{-0.26, 0.26} {
			mfblAddCylinderY(ms.rubber, sx, 0.06, offsetZ+sz, 0.032, 0.04, 8)
		}
	}
	// Rubber ground collar.
	mfblAddCylinderY(ms.rubber, 0, 0.06, offsetZ, stemR+0.06, 0.08, mfblRadialSegs)

	// Lower vertical stem rising to bend start.
	bendStartY := cbY * 0.58
	if bendStartY < 0.8 {
		bendStartY = cbY * 0.5
	}
	mfblAddCylinderY(ms.post, 0, 0.06, offsetZ, stemR, bendStartY-0.06, mfblRadialSegs)

	// Team-color cylindrical safety pad wrapping the lower stem.
	padBottom := 0.12
	padTop := math.Min(2.15, bendStartY+0.15)
	if padTop > padBottom+0.2 {
		padR := stemR + 0.13
		mfblAddCylinderY(ms.pad, 0, padBottom, offsetZ, padR, padTop-padBottom, mfblRadialSegs)
		// White trim bands and dark Velcro straps around the pad.
		mfblAddCylinderY(ms.white, 0, padBottom+0.08, offsetZ, padR+0.008, 0.07, mfblRadialSegs)
		mfblAddCylinderY(ms.white, 0, padTop-0.15, offsetZ, padR+0.008, 0.07, mfblRadialSegs)
		mfblAddCylinderY(ms.rubber, 0, padBottom, offsetZ, padR+0.01, 0.04, mfblRadialSegs)
		mfblAddCylinderY(ms.rubber, 0, padTop-0.04, offsetZ, padR+0.01, 0.04, mfblRadialSegs)
	}

	// Curved gooseneck sweeping from (0, bendStartY, offsetZ) to (0, cbY, 0).
	const neckSegs = 12
	neckPts := make([][3]float64, neckSegs+1)
	p0 := [3]float64{0, bendStartY, offsetZ}
	p1 := [3]float64{0, cbY, offsetZ}
	p2 := [3]float64{0, cbY, offsetZ * 0.35}
	p3 := [3]float64{0, cbY, 0}
	for i := 0; i <= neckSegs; i++ {
		t := float64(i) / float64(neckSegs)
		neckPts[i] = mfblCubicBezier(p0, p1, p2, p3, t)
	}
	mfblAddTube(ms.post, neckPts, stemR*0.92, mfblTubeSegs)

	// Steel junction collar where gooseneck meets crossbar.
	mfblAddCylinderX(ms.steel, -0.18, cbY, 0, barR+0.032, 0.36, mfblRadialSegs)

	// Horizontal crossbar.
	mfblAddCylinderX(ms.post, -halfW, cbY, 0, barR, opts.width, mfblRadialSegs)

	// Rounded elbow hubs + vertical uprights + top caps + wind ribbons.
	windYaw := rng.rangeF(-0.6, 0.6)
	for _, side := range []float64{-1, 1} {
		ux := side * halfW
		mfblAddSphere(ms.post, ux, cbY, 0, barR*1.08, 8, 12)
		mfblAddCylinderY(ms.post, ux, cbY, 0, upR, opts.upright, mfblRadialSegs)
		mfblAddCylinderY(ms.rubber, ux, topY, 0, upR*1.08, 0.05, mfblRadialSegs)
		mfblAddWindRibbon(ms.pylon, ux, topY+0.02, 0, 0.95, 0.08, windYaw+side*0.08, rng)
	}
}

// mfblBuildCollegeGoalpost builds a wider dual-post college goalpost with two
// padded lower legs, angled forward necks, a tie bar, crossbar, and uprights.
func mfblBuildCollegeGoalpost(ms *mfblMatSet, opts mfblOptions, rng *mfblRNG) {
	halfW := opts.width * 0.5
	cbY := opts.crossbar
	topY := cbY + opts.upright
	legX := halfW * 0.68
	offsetZ := -math.Max(0.9, math.Min(1.5, cbY*0.42))

	legR := 0.095
	barR := 0.082
	upR := 0.065

	bendY := cbY * 0.60
	for _, side := range []float64{-1, 1} {
		lx := side * legX
		// Ground base plate & bolts.
		mfblAddBox(ms.steel, lx, 0.025, offsetZ, 0.54, 0.05, 0.54)
		mfblAddCylinderY(ms.rubber, lx, 0.05, offsetZ, legR+0.045, 0.07, mfblRadialSegs)
		mfblAddCylinderY(ms.post, lx, 0.05, offsetZ, legR, bendY-0.05, mfblRadialSegs)

		// Lower leg safety padding.
		padBottom := 0.10
		padTop := math.Min(2.0, bendY+0.10)
		if padTop > padBottom+0.2 {
			padR := legR + 0.105
			mfblAddCylinderY(ms.pad, lx, padBottom, offsetZ, padR, padTop-padBottom, mfblRadialSegs)
			mfblAddCylinderY(ms.white, lx, padTop-0.16, offsetZ, padR+0.007, 0.06, mfblRadialSegs)
		}

		// Curved neck joining the crossbar at (lx, cbY, 0).
		const neckSegs = 10
		pts := make([][3]float64, neckSegs+1)
		p0 := [3]float64{lx, bendY, offsetZ}
		p1 := [3]float64{lx, cbY, offsetZ}
		p2 := [3]float64{lx, cbY, offsetZ * 0.3}
		p3 := [3]float64{lx, cbY, 0}
		for i := 0; i <= neckSegs; i++ {
			t := float64(i) / float64(neckSegs)
			pts[i] = mfblCubicBezier(p0, p1, p2, p3, t)
		}
		mfblAddTube(ms.post, pts, legR*0.92, mfblTubeSegs)
		mfblAddCylinderX(ms.steel, lx-0.14, cbY, 0, barR+0.028, 0.28, mfblRadialSegs)
	}

	// Rear horizontal tie bar between the two legs.
	mfblAddCylinderX(ms.steel, -legX, cbY*0.35, offsetZ, 0.045, legX*2, 10)

	// Crossbar + uprights + wind ribbons.
	mfblAddCylinderX(ms.post, -halfW, cbY, 0, barR, opts.width, mfblRadialSegs)
	windYaw := rng.rangeF(-0.5, 0.5)
	for _, side := range []float64{-1, 1} {
		ux := side * halfW
		mfblAddSphere(ms.post, ux, cbY, 0, barR*1.08, 8, 12)
		mfblAddCylinderY(ms.post, ux, cbY, 0, upR, opts.upright, mfblRadialSegs)
		mfblAddCylinderY(ms.rubber, ux, topY, 0, upR*1.08, 0.05, mfblRadialSegs)
		mfblAddWindRibbon(ms.pylon, ux, topY+0.02, 0, 0.85, 0.075, windYaw+side*0.06, rng)
	}
}

// mfblBuildRugbyPosts builds classic H-shaped white rugby posts with padded
// lower uprights, steel ground sockets, and crossbar collars.
func mfblBuildRugbyPosts(ms *mfblMatSet, opts mfblOptions, rng *mfblRNG) {
	halfW := opts.width * 0.5
	cbY := opts.crossbar
	totalH := cbY + opts.upright
	postR := 0.072
	barR := 0.062

	windYaw := rng.rangeF(-0.5, 0.5)
	for _, side := range []float64{-1, 1} {
		ux := side * halfW
		// Steel ground socket & rubber collar.
		mfblAddCylinderY(ms.steel, ux, 0, 0, postR+0.055, 0.06, mfblRadialSegs)
		mfblAddCylinderY(ms.rubber, ux, 0.06, 0, postR+0.04, 0.05, mfblRadialSegs)

		// Full vertical post from ground to top.
		mfblAddCylinderY(ms.post, ux, 0.04, 0, postR, totalH-0.04, mfblRadialSegs)

		// Thick lower upright safety pad (box/cylinder cushion).
		padBottom := 0.08
		padTop := math.Min(2.05, cbY*0.72)
		if padTop > padBottom+0.25 {
			padR := postR + 0.115
			mfblAddCylinderY(ms.pad, ux, padBottom, 0, padR, padTop-padBottom, mfblRadialSegs)
			// White sponsor/trim bands and dark straps.
			midY := 0.5 * (padBottom + padTop)
			mfblAddCylinderY(ms.white, ux, midY-0.12, 0, padR+0.007, 0.24, mfblRadialSegs)
			mfblAddCylinderY(ms.rubber, ux, padBottom+0.05, 0, padR+0.01, 0.04, mfblRadialSegs)
			mfblAddCylinderY(ms.rubber, ux, padTop-0.09, 0, padR+0.01, 0.04, mfblRadialSegs)
		}

		// Crossbar T-joint collar.
		mfblAddCylinderY(ms.steel, ux, cbY-0.12, 0, postR+0.025, 0.24, mfblRadialSegs)

		// Top cap & flag streamer.
		mfblAddSphere(ms.post, ux, totalH, 0, postR*1.06, 8, 12)
		mfblAddWindRibbon(ms.pylon, ux, totalH+0.02, 0, 0.65, 0.065, windYaw+side*0.05, rng)
	}

	// Horizontal crossbar.
	mfblAddCylinderX(ms.post, -halfW, cbY, 0, barR, opts.width, mfblRadialSegs)
}

// mfblBuildDownMarkerSet builds a sideline flip-card down box plus a pair of
// 10-yard chain-crew marker poles connected by a catenary steel chain.
func mfblBuildDownMarkerSet(ms *mfblMatSet, opts mfblOptions, rng *mfblRNG) {
	halfSpan := opts.width * 0.5
	poleH := opts.crossbar
	if poleH < 1.2 {
		poleH = 2.25
	}
	boxH := opts.upright
	if boxH < 0.25 {
		boxH = 0.55
	}
	poleR := 0.024

	// 1. Center sideline flip-card down box pole at (0, 0, 0.65).
	dmZ := 0.65
	mfblAddCylinderY(ms.rubber, 0, 0, dmZ, 0.085, 0.05, 12) // weighted rubber foot
	mfblAddCylinderY(ms.steel, 0, 0.05, dmZ, poleR, poleH-0.05, 12)
	// Alternating high-visibility white/orange grip bands on the pole.
	for i := 0; i < 4; i++ {
		bandY := 0.35 + float64(i)*0.36
		if bandY+0.14 < poleH-0.15 {
			mfblAddCylinderY(ms.white, 0, bandY, dmZ, poleR+0.004, 0.12, 12)
		}
	}
	// Flip-card down-box housing mounted at top of pole.
	boxW := boxH * 0.78
	boxD := 0.14
	boxCenterY := poleH + boxH*0.5
	mfblAddBox(ms.rubber, 0, boxCenterY, dmZ, boxW, boxH, boxD)
	// Optic-yellow protective trim frame around the flip box.
	frameT := 0.032
	mfblAddBox(ms.post, 0, boxCenterY+boxH*0.5+frameT*0.5, dmZ, boxW+frameT*2, frameT, boxD+0.02)
	mfblAddBox(ms.post, 0, boxCenterY-boxH*0.5-frameT*0.5, dmZ, boxW+frameT*2, frameT, boxD+0.02)
	mfblAddBox(ms.post, -boxW*0.5-frameT*0.5, boxCenterY, dmZ, frameT, boxH, boxD+0.02)
	mfblAddBox(ms.post, boxW*0.5+frameT*0.5, boxCenterY, dmZ, frameT, boxH, boxD+0.02)
	// Twin steel flip-card rings on top.
	for _, rx := range []float64{-boxW * 0.25, boxW * 0.25} {
		mfblAddCylinderY(ms.steel, rx, boxCenterY+boxH*0.5+frameT, dmZ, 0.024, 0.045, 10)
	}
	// Geometric numeral (1..4) on both front and back faces of the down box.
	downNum := 1 + rng.intN(4)
	for _, faceZ := range []float64{dmZ + boxD*0.5 + 0.008, dmZ - boxD*0.5 - 0.008} {
		mfblAddDownNumeral(ms.white, downNum, 0, boxCenterY, faceZ, boxW*0.56, boxH*0.68)
	}

	// 2. Two 10-yard chain-crew marker poles at x = ±halfSpan, z = 0.
	targetR := math.Max(0.18, boxH*0.42)
	for _, side := range []float64{-1, 1} {
		px := side * halfSpan
		mfblAddCylinderY(ms.rubber, px, 0, 0, 0.075, 0.05, 12)
		mfblAddCylinderY(ms.steel, px, 0.05, 0, poleR, poleH-0.05, 12)
		// Orange and white alternating pole sleeves.
		for i := 0; i < 5; i++ {
			by := 0.25 + float64(i)*0.32
			if by+0.14 < poleH-0.12 {
				sub := ms.pylon
				if i%2 == 1 {
					sub = ms.white
				}
				mfblAddCylinderY(sub, px, by, 0, poleR+0.004, 0.14, 12)
			}
		}
		// Circular bullseye target disc facing ±Z at top of pole.
		ty := poleH + targetR*0.92
		mfblAddCylinderZ(ms.pylon, px, ty, -0.022, targetR, 0.044, 20)
		mfblAddCylinderZ(ms.white, px, ty, -0.026, targetR*0.64, 0.052, 18)
		mfblAddCylinderZ(ms.rubber, px, ty, -0.030, targetR*0.28, 0.060, 14)

		// Lower steel chain attachment ring.
		mfblAddCylinderY(ms.steel, px, 0.12, 0, poleR+0.025, 0.04, 12)
	}

	// 3. 10-yard catenary steel chain connecting the two marker poles.
	linkCount := int(math.Max(16, math.Min(64, math.Round(opts.width*4.5))))
	for i := 0; i < linkCount; i++ {
		t := (float64(i) + 0.5) / float64(linkCount)
		x := -halfSpan + t*opts.width
		// Gentle catenary drooping close to the turf.
		s := 2.0*t - 1.0
		y := 0.035 + 0.085*s*s
		linkLen := (opts.width / float64(linkCount)) * 1.12
		if i%2 == 0 {
			mfblAddBox(ms.steel, x, y, 0, linkLen, 0.022, 0.034)
		} else {
			mfblAddBox(ms.steel, x, y, 0, linkLen, 0.034, 0.022)
		}
	}
	// Mid-chain 5-yard orange clip marker at x = 0.
	mfblAddBox(ms.pylon, 0, 0.06, 0, 0.12, 0.09, 0.07)
}

// mfblBuildTacklingSled builds a multi-pad steel blocking/tackling sled with
// curved turf runners, coach platform, coil-spring shock arms, and angled pads.
func mfblBuildTacklingSled(ms *mfblMatSet, opts mfblOptions, _ *mfblRNG) {
	pads := opts.pads
	sledW := opts.width
	padTopY := opts.crossbar
	if padTopY < 1.0 {
		padTopY = 1.45
	}
	padH := opts.upright
	if padH < 0.45 {
		padH = 0.90
	}
	if padH > padTopY-0.35 {
		padH = padTopY - 0.35
	}

	halfW := sledW * 0.5
	runnerLen := 2.25
	runnerZBack := -1.35
	runnerZFront := runnerZBack + runnerLen

	// Determine runner X positions (at least 2 runners, up to 4 for wide sleds).
	runnerCount := 2
	if pads >= 4 {
		runnerCount = 3
	}
	if pads >= 7 {
		runnerCount = 4
	}
	for r := 0; r < runnerCount; r++ {
		var rx float64
		if runnerCount == 2 {
			rx = (float64(r)*2 - 1) * math.Max(0.35, halfW-0.25)
		} else {
			t := float64(r) / float64(runnerCount-1)
			rx = -math.Max(0.35, halfW-0.25) + t*2*math.Max(0.35, halfW-0.25)
		}
		// Dark rubber/wear skid shoe resting on y = 0.
		mfblAddBox(ms.rubber, rx, 0.02, 0.5*(runnerZBack+runnerZFront)-0.12, 0.14, 0.04, runnerLen-0.24)
		// Galvanized steel turf runner rail.
		mfblAddBox(ms.steel, rx, 0.07, 0.5*(runnerZBack+runnerZFront)-0.12, 0.12, 0.06, runnerLen-0.24)
		// Upturned front ski tip.
		skiPts := [][3]float64{
			{rx, 0.07, runnerZFront - 0.24},
			{rx, 0.12, runnerZFront - 0.08},
			{rx, 0.26, runnerZFront + 0.06},
		}
		mfblAddTube(ms.steel, skiPts, 0.048, 8)
		// Vertical frame gussets from runner to main beam.
		mfblAddBox(ms.steel, rx, 0.28, 0.20, 0.09, 0.38, 0.12)
		mfblAddBox(ms.steel, rx, 0.22, -0.75, 0.09, 0.26, 0.10)
	}

	// Main horizontal steel I-beam chassis across all pads.
	beamY := 0.48
	beamZ := 0.20
	mfblAddBox(ms.steel, 0, beamY, beamZ, sledW, 0.14, 0.16)
	mfblAddBox(ms.steel, 0, beamY+0.08, beamZ, sledW+0.06, 0.03, 0.20)
	mfblAddBox(ms.steel, 0, beamY-0.08, beamZ, sledW+0.06, 0.03, 0.20)

	// Rear coach's standing platform deck & safety handrail.
	deckW := math.Min(sledW, math.Max(1.1, sledW*0.72))
	deckY := 0.36
	deckZ := -0.78
	mfblAddBox(ms.steel, 0, deckY, deckZ, deckW, 0.06, 0.68)
	mfblAddBox(ms.rubber, 0, deckY+0.038, deckZ, deckW-0.08, 0.016, 0.58)
	// Rear handrail posts and top bar.
	railH := 0.92
	for _, side := range []float64{-1, 1} {
		hx := side * (deckW*0.5 - 0.08)
		mfblAddCylinderY(ms.steel, hx, deckY+0.03, deckZ-0.28, 0.026, railH, 10)
	}
	mfblAddCylinderX(ms.steel, -(deckW*0.5 - 0.08), deckY+0.03+railH, deckZ-0.28, 0.026, deckW-0.16, 10)

	// Blocking pad stations with coil-spring shock arms.
	padW := math.Min(0.46, (sledW/float64(pads))*0.62)
	padD := 0.24
	for i := 0; i < pads; i++ {
		var px float64
		if pads == 1 {
			px = 0
		} else {
			span := sledW - padW*1.4
			if span < 0.2 {
				span = sledW * 0.7
			}
			px = -span*0.5 + (float64(i)/float64(pads-1))*span
		}

		// Heavy spring-loaded steel shock arm from main beam forward and upward.
		armPts := [][3]float64{
			{px, beamY + 0.04, beamZ + 0.06},
			{px, beamY + 0.22, beamZ + 0.34},
			{px, padTopY - padH*0.52, beamZ + 0.52},
		}
		mfblAddTube(ms.steel, armPts, 0.042, 10)

		// Stacked coil-spring rings along the mid shock section.
		for c := 0; c < 4; c++ {
			t := 0.22 + float64(c)*0.16
			sy := beamY + 0.08 + t*(padTopY-padH*0.52-beamY)
			sz := beamZ + 0.14 + t*0.36
			mfblAddCylinderY(ms.rubber, px, sy, sz, 0.068, 0.026, 12)
		}

		// Steel backing plate behind pad.
		padCenterY := padTopY - padH*0.5
		padZ := beamZ + 0.62
		mfblAddBox(ms.rubber, px, padCenterY, padZ-padD*0.5-0.02, padW*0.86, padH*0.88, 0.04)

		// Contoured team-color vinyl blocking pad (main torso + upper bolster).
		mfblAddBox(ms.pad, px, padCenterY, padZ, padW, padH, padD)
		// Rounded upper shoulder bolster.
		mfblAddCylinderX(ms.pad, px-padW*0.5, padTopY, padZ, padD*0.5, padW, 12)
		// Lower bevel cap.
		mfblAddCylinderX(ms.pad, px-padW*0.5, padTopY-padH, padZ, padD*0.46, padW, 12)

		// White target stripe across the chest zone.
		mfblAddBox(ms.white, px, padCenterY+padH*0.08, padZ+padD*0.5+0.008, padW*0.92, padH*0.14, 0.016)
		// Optic-yellow center strike dot.
		mfblAddBox(ms.post, px, padCenterY+padH*0.08, padZ+padD*0.5+0.018, padW*0.24, padH*0.10, 0.012)
	}
}

// mfblBuildEndzonePylons places 4 weighted safety-orange corner pylons on y = 0.
func mfblBuildEndzonePylons(ms *mfblMatSet, spanW float64) {
	px := math.Max(2.2, spanW*0.5+1.1)
	zCoords := []float64{-0.9, 2.4}
	for _, sx := range []float64{-px, px} {
		for _, sz := range zCoords {
			mfblAddPylon(ms, sx, sz)
		}
	}
}

func mfblAddPylon(ms *mfblMatSet, x, z float64) {
	// Weighted dark rubber base block.
	mfblAddBox(ms.rubber, x, 0.02, z, 0.125, 0.04, 0.125)
	// Standard 18-inch (0.457m) tall 4x4-inch (0.102m) bright orange foam pylon.
	mfblAddBox(ms.pylon, x, 0.04+0.21, z, 0.102, 0.42, 0.102)
	// Slightly chamfered top cap.
	mfblAddBox(ms.pylon, x, 0.46+0.012, z, 0.088, 0.024, 0.088)
}

// mfblBuildFootballCluster places one or more American footballs grounded on y = 0.
// When withTee is true, the first ball sits tilted on a kicking tee at (cx, 0, cz).
func mfblBuildFootballCluster(ms *mfblMatSet, count int, cx, cz float64, withTee bool, rng *mfblRNG) {
	if count <= 0 {
		return
	}
	rx := 0.142 // half-length ~11.2 inches
	ry := 0.086 // half-diameter ~6.8 inches

	startIdx := 0
	if withTee {
		// Kicking tee resting on y = 0.
		mfblAddBox(ms.rubber, cx, 0.025, cz, 0.16, 0.05, 0.16)
		mfblAddCylinderY(ms.pylon, cx, 0.05, cz, 0.055, 0.04, 12)
		// Tilted ball sitting in the tee cradle.
		mfblAddFootball(ms, cx, 0.075+rx*0.86, cz, rx, ry, 0.25, 1.32)
		startIdx = 1
	}

	for i := startIdx; i < count; i++ {
		ring := (i - startIdx) / 6
		slot := (i - startIdx) % 6
		angle := float64(slot)*(2*math.Pi/6.0) + float64(ring)*0.52 + rng.rangeF(-0.18, 0.18)
		dist := 0.55 + float64(ring)*0.48 + rng.rangeF(-0.08, 0.12)
		if !withTee && i == 0 {
			dist = 0
		}
		bx := cx + math.Cos(angle)*dist
		bz := cz + math.Sin(angle)*dist
		yaw := rng.rangeF(0, 2*math.Pi)
		// Resting horizontally on turf (center at y = ry).
		mfblAddFootball(ms, bx, ry, bz, rx, ry, yaw, 0)
	}
}

// mfblAddFootball builds a prolate-spheroid American football with two white
// end stripes and stitched white laces, rotated by yaw (around Y) and tilt
// (around local Z).
func mfblAddFootball(ms *mfblMatSet, cx, cy, cz, rx, ry, yaw, tilt float64) {
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		// Tilt around Z, then yaw around Y.
		tx := lx*cosT - ly*sinT
		ty := lx*sinT + ly*cosT
		tz := lz
		wx := tx*cosY + tz*sinY
		wy := ty
		wz := -tx*sinY + tz*cosY
		return cx + wx, cy + wy, cz + wz
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		tx := nx*cosT - ny*sinT
		ty := nx*sinT + ny*cosT
		tz := nz
		wx := tx*cosY + tz*sinY
		wy := ty
		wz := -tx*sinY + tz*cosY
		return mfblNormalize3(wx, wy, wz)
	}

	// Prolate spheroid body with pointed football tips along local X.
	rings := mfblFootballRings
	sectors := mfblFootballSectors
	baseIdx := uint32(len(ms.leather.positions))

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := (v - 0.5) * math.Pi // -pi/2 .. +pi/2
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		// Slight football taper toward the tips.
		taper := math.Pow(math.Max(0, cosP), 1.15)
		lx := rx * sinP
		rad := ry * taper

		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2 * math.Pi
			ly := rad * math.Cos(theta)
			lz := rad * math.Sin(theta)

			lnx := sinP / math.Max(rx, 1e-6)
			lny := (cosP * math.Cos(theta)) / math.Max(ry, 1e-6)
			lnz := (cosP * math.Sin(theta)) / math.Max(ry, 1e-6)
			px, py, pz := xform(lx, ly, lz)
			nx, ny, nz := xformN(lnx, lny, lnz)
			ms.leather.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}

	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := baseIdx + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			ms.leather.addTri(a, c, b)
			ms.leather.addTri(a, d, c)
		}
	}

	// Two white collegiate end-stripe rings near local x = ±0.58*rx.
	for _, side := range []float64{-1, 1} {
		lx := side * rx * 0.58
		sinP := side * 0.58
		cosP := math.Sqrt(math.Max(0, 1-sinP*sinP))
		ringR := ry*math.Pow(cosP, 1.15) + 0.0025
		halfBand := 0.0085
		sBase := uint32(len(ms.white.positions))
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2 * math.Pi
			cT, sT := math.Cos(theta), math.Sin(theta)
			p0x, p0y, p0z := xform(lx-halfBand, ringR*cT, ringR*sT)
			p1x, p1y, p1z := xform(lx+halfBand, ringR*cT, ringR*sT)
			nx, ny, nz := xformN(0, cT, sT)
			ms.white.addVertex(p0x, p0y, p0z, nx, ny, nz, u, 0)
			ms.white.addVertex(p1x, p1y, p1z, nx, ny, nz, u, 1)
		}
		for s := 0; s < sectors; s++ {
			a := sBase + uint32(s*2)
			b := a + 1
			c := a + 3
			d := a + 2
			ms.white.addQuad(a, d, c, b)
		}
	}

	// White center lace spine + 6 cross-stitches along the top (+Y) ridge.
	mfblAddOrientedBox(ms.white, xform, xformN, 0, ry+0.003, 0, rx*0.56, 0.005, 0.006)
	for i := 0; i < 6; i++ {
		t := -0.22 + float64(i)*(0.44/5.0)
		lx := t * rx
		sinP := math.Max(-0.95, math.Min(0.95, t))
		cosP := math.Sqrt(math.Max(0, 1-sinP*sinP))
		ly := ry*math.Pow(cosP, 1.15) + 0.004
		mfblAddOrientedBox(ms.white, xform, xformN, lx, ly, 0, 0.0055, 0.0055, 0.032)
	}
}

// mfblAddDownNumeral emits simple crisp 3D bar numerals (1..4) on a down-box face.
func mfblAddDownNumeral(sub *mfblSubmesh, num int, cx, cy, cz, w, h float64) {
	t := math.Min(w, h) * 0.20
	d := 0.012
	switch num {
	case 1:
		mfblAddBox(sub, cx, cy, cz, t, h, d)
		mfblAddBox(sub, cx-w*0.18, cy+h*0.35, cz, w*0.32, t*0.85, d)
		mfblAddBox(sub, cx, cy-h*0.5+t*0.5, cz, w*0.65, t*0.85, d)
	case 2:
		mfblAddBox(sub, cx, cy+h*0.5-t*0.5, cz, w, t, d)
		mfblAddBox(sub, cx+w*0.5-t*0.5, cy+h*0.25, cz, t, h*0.5, d)
		mfblAddBox(sub, cx, cy, cz, w, t, d)
		mfblAddBox(sub, cx-w*0.5+t*0.5, cy-h*0.25, cz, t, h*0.5, d)
		mfblAddBox(sub, cx, cy-h*0.5+t*0.5, cz, w, t, d)
	case 3:
		mfblAddBox(sub, cx, cy+h*0.5-t*0.5, cz, w, t, d)
		mfblAddBox(sub, cx, cy, cz, w*0.85, t, d)
		mfblAddBox(sub, cx, cy-h*0.5+t*0.5, cz, w, t, d)
		mfblAddBox(sub, cx+w*0.5-t*0.5, cy, cz, t, h, d)
	default: // 4
		mfblAddBox(sub, cx-w*0.5+t*0.5, cy+h*0.25, cz, t, h*0.5, d)
		mfblAddBox(sub, cx, cy, cz, w, t, d)
		mfblAddBox(sub, cx+w*0.5-t*0.5, cy, cz, t, h, d)
	}
}

// mfblAddWindRibbon builds a thin, fluttering 3D ribbon strip attached at (x, y, z).
func mfblAddWindRibbon(sub *mfblSubmesh, x, y, z, length, width, yaw float64, rng *mfblRNG) {
	const segs = 8
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	phase := rng.rangeF(0, 2*math.Pi)
	halfT := 0.004

	pts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		along := t * length
		drop := -0.18 * t * t * length
		wave := math.Sin(t*math.Pi*2.2+phase) * 0.07 * t
		wx := x + along*cosY - wave*sinY
		wy := y + drop
		wz := z + along*sinY + wave*cosY
		pts[i] = [3]float64{wx, wy, wz}
	}

	for i := 0; i < segs; i++ {
		p0, p1 := pts[i], pts[i+1]
		mx := 0.5 * (p0[0] + p1[0])
		my := 0.5 * (p0[1] + p1[1])
		mz := 0.5 * (p0[2] + p1[2])
		dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		segLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if segLen < 1e-6 {
			continue
		}
		// Taper width toward the free tip.
		t := (float64(i) + 0.5) / float64(segs)
		w := width * (1.0 - 0.35*t)
		tx, ty, tz := dx/segLen, dy/segLen, dz/segLen
		// Side normal perpendicular to tangent and up.
		sx, sy, sz := mfblNormalize3(tz, 0, -tx)
		ux, uy, uz := mfblCross3(sx, sy, sz, tx, ty, tz)
		ux, uy, uz = mfblNormalize3(ux, uy, uz)

		xform := func(lx, ly, lz float64) (float64, float64, float64) {
			return mx + lx*tx + ly*ux + lz*sx,
				my + lx*ty + ly*uy + lz*sy,
				mz + lx*tz + ly*uz + lz*sz
		}
		xformN := func(nx, ny, nz float64) (float64, float64, float64) {
			return mfblNormalize3(
				nx*tx+ny*ux+nz*sx,
				nx*ty+ny*uy+nz*sy,
				nx*tz+ny*uz+nz*sz,
			)
		}
		mfblAddOrientedBox(sub, xform, xformN, 0, 0, 0, segLen*1.04, w, halfT*2)
	}
}

// --- Geometry Primitives ---

func mfblAddBox(sub *mfblSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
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
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = sub.addVertex(
				cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2],
				f.n[0], f.n[1], f.n[2],
				uvs[i][0], uvs[i][1],
			)
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mfblAddOrientedBox(
	sub *mfblSubmesh,
	xform func(lx, ly, lz float64) (float64, float64, float64),
	xformN func(nx, ny, nz float64) (float64, float64, float64),
	cx, cy, cz, sx, sy, sz float64,
) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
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
		nx, ny, nz := xformN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xform(cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2])
			idx[i] = sub.addVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mfblAddCylinderY adds a closed vertical cylinder from y0 to y0+height.
func mfblAddCylinderY(sub *mfblSubmesh, cx, y0, cz, radius, height float64, segs int) {
	if height <= 0 || radius <= 0 || segs < 3 {
		return
	}
	y1 := y0 + height
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+radius*ca, y0, cz+radius*sa, ca, 0, sa, u, 0)
		sub.addVertex(cx+radius*ca, y1, cz+radius*sa, ca, 0, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, b, c, d)
	}
	// Bottom cap (-Y) and top cap (+Y).
	botCenter := sub.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topCenter := sub.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botRing := make([]uint32, segs)
	topRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botRing[i] = sub.addVertex(cx+radius*ca, y0, cz+radius*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		topRing[i] = sub.addVertex(cx+radius*ca, y1, cz+radius*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addTri(botCenter, botRing[i], botRing[next])
		sub.addTri(topCenter, topRing[next], topRing[i])
	}
}

// mfblAddCylinderX adds a closed horizontal cylinder along +X from x0 to x0+length.
func mfblAddCylinderX(sub *mfblSubmesh, x0, cy, cz, radius, length float64, segs int) {
	if length <= 0 || radius <= 0 || segs < 3 {
		return
	}
	x1 := x0 + length
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(x0, cy+radius*ca, cz+radius*sa, 0, ca, sa, u, 0)
		sub.addVertex(x1, cy+radius*ca, cz+radius*sa, 0, ca, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, d, c, b)
	}
	leftC := sub.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	rightC := sub.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	leftRing := make([]uint32, segs)
	rightRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		leftRing[i] = sub.addVertex(x0, cy+radius*ca, cz+radius*sa, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		rightRing[i] = sub.addVertex(x1, cy+radius*ca, cz+radius*sa, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addTri(leftC, leftRing[next], leftRing[i])
		sub.addTri(rightC, rightRing[i], rightRing[next])
	}
}

// mfblAddCylinderZ adds a closed horizontal cylinder along +Z from z0 to z0+length.
func mfblAddCylinderZ(sub *mfblSubmesh, cx, cy, z0, radius, length float64, segs int) {
	if length <= 0 || radius <= 0 || segs < 3 {
		return
	}
	z1 := z0 + length
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+radius*ca, cy+radius*sa, z0, ca, sa, 0, u, 0)
		sub.addVertex(cx+radius*ca, cy+radius*sa, z1, ca, sa, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, d, c, b)
	}
	backC := sub.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	frontC := sub.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	backRing := make([]uint32, segs)
	frontRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		backRing[i] = sub.addVertex(cx+radius*ca, cy+radius*sa, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		frontRing[i] = sub.addVertex(cx+radius*ca, cy+radius*sa, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sub.addTri(backC, backRing[next], backRing[i])
		sub.addTri(frontC, frontRing[i], frontRing[next])
	}
}

// mfblAddSphere adds a UV sphere centered at (cx, cy, cz).
func mfblAddSphere(sub *mfblSubmesh, cx, cy, cz, radius float64, rings, sectors int) {
	if radius <= 0 || rings < 3 || sectors < 4 {
		return
	}
	base := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			sub.addVertex(cx+radius*nx, cy+radius*ny, cz+radius*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addTri(a, c, b)
			sub.addTri(a, d, c)
		}
	}
}

// mfblAddTube sweeps a circular cross-section along polyline pts.
func mfblAddTube(sub *mfblSubmesh, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	n := len(pts)
	base := uint32(len(sub.positions))

	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		switch {
		case i == 0:
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		case i == n-1:
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		default:
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mfblNormalize3(tx, ty, tz)

		// Stable reference vector not parallel to tangent.
		rx, ry, rz := 1.0, 0.0, 0.0
		if math.Abs(tx) > 0.9 {
			rx, ry, rz = 0.0, 1.0, 0.0
		}
		bx, by, bz := mfblCross3(tx, ty, tz, rx, ry, rz)
		bx, by, bz = mfblNormalize3(bx, by, bz)
		nx, ny, nz := mfblCross3(bx, by, bz, tx, ty, tz)
		nx, ny, nz = mfblNormalize3(nx, ny, nz)

		v := float64(i) / float64(n-1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			vx := ca*nx + sa*bx
			vy := ca*ny + sa*by
			vz := ca*nz + sa*bz
			sub.addVertex(
				pts[i][0]+radius*vx, pts[i][1]+radius*vy, pts[i][2]+radius*vz,
				vx, vy, vz, u, v,
			)
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, d, c, b)
		}
	}
}

func mfblCubicBezier(p0, p1, p2, p3 [3]float64, t float64) [3]float64 {
	u := 1.0 - t
	b0 := u * u * u
	b1 := 3 * u * u * t
	b2 := 3 * u * t * t
	b3 := t * t * t
	return [3]float64{
		b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
		b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
		b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
	}
}

func mfblNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfblCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mfblRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mfblCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfblRound4(v[0]), mfblRound4(v[1]), mfblRound4(v[2])}
}
