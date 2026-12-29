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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mskiDefaultPreset = "alpine"
	mskiDefaultTheme  = "alpine"
	mskiDefaultScale  = 1.0
	mskiDefaultPoles  = true
	mskiDefaultPairs  = 3
	mskiDefaultSeats  = 4
	mskiDefaultSeed   = int64(1)

	mskiMinScale = 0.1
	mskiMaxScale = 10.0
	mskiMinPairs = 1
	mskiMaxPairs = 5
	mskiMinSeats = 2
	mskiMaxSeats = 4
)

var MeshskiCommand = &clikit.Command{
	Name:    "meshski",
	Summary: "Generate procedural alpine skis, vintage wooden skis, chairlift carrier, ski rack, slalom gate, and jump ramp GLBs",
	Define:  mskiDefine,
}

type mskiOptions struct {
	Preset string
	Scale  float64
	Poles  bool
	Pairs  int
	Seats  int
	Theme  string
	Seed   int64
}

type mskiReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Theme     string     `json:"theme"`
	Scale     float64    `json:"scale"`
	Poles     bool       `json:"poles"`
	Pairs     int        `json:"pairs"`
	Seats     int        `json:"seats"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mskiResult struct {
	clikit.Result
	mskiReport
}

func mskiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		poles   bool
		pairs   int
		seats   int
		theme   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mskiDefaultPreset, "ski prop `style`: alpine, vintage, chairlift, rack, slalom, or jumpramp; kiln gen mesh skirack is the full version of rack and kiln gen mesh chairlift of chairlift")
	fs.Float64Var(&scale, "scale", mskiDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&poles, "poles", mskiDefaultPoles, "include ski poles, twin slalom gate poles, or jump guide flags")
	fs.IntVar(&pairs, "pairs", mskiDefaultPairs, "number of ski `pairs` in rack style (1..5)")
	fs.IntVar(&seats, "seats", mskiDefaultSeats, "number of `seats` in chairlift style (2..4)")
	fs.StringVar(&theme, "theme", mskiDefaultTheme, "color `theme`: racing, alpine, vintage, or neon")
	fs.Int64Var(&seed, "seed", mskiDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ski takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ski needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "alpine", "vintage", "chairlift", "rack", "slalom", "jumpramp":
		default:
			return clikit.Usagef("-style must be alpine, vintage, chairlift, rack, slalom, or jumpramp, got %q", preset)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		switch theme {
		case "racing", "alpine", "vintage", "neon":
		default:
			return clikit.Usagef("-theme must be racing, alpine, vintage, or neon, got %q", theme)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mskiMinScale || scale > mskiMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mskiMinScale, mskiMaxScale, scale)
		}
		if pairs < mskiMinPairs || pairs > mskiMaxPairs {
			return clikit.Usagef("-pairs must be in [%d, %d], got %d", mskiMinPairs, mskiMaxPairs, pairs)
		}
		if seats < mskiMinSeats || seats > mskiMaxSeats {
			return clikit.Usagef("-seats must be in [%d, %d], got %d", mskiMinSeats, mskiMaxSeats, seats)
		}

		opts := mskiOptions{
			Preset: preset,
			Scale:  scale,
			Poles:  poles,
			Pairs:  pairs,
			Seats:  seats,
			Theme:  theme,
			Seed:   seed,
		}

		rep, err := mskiWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskiResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshski"},
			mskiReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, scale=%.2f, poles=%t, pairs=%d, seats=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Scale, rep.Poles, rep.Pairs, rep.Seats,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Material Slots & Themes
// ============================================================================

const (
	mskiMatTopsheet = iota
	mskiMatBase
	mskiMatHardware
	mskiMatFrame
	mskiMatVinyl
	mskiMatFabric
	mskiMatTimber
	mskiMatSnow
	mskiMatCount
)

type mskiPalette struct {
	topsheet [3]float32
	base     [3]float32
	hardware [3]float32
	frame    [3]float32
	vinyl    [3]float32
	fabric   [3]float32
	timber   [3]float32
	snow     [3]float32
}

func mskiThemePalette(theme, preset string) mskiPalette {
	var p mskiPalette
	switch theme {
	case "racing":
		p = mskiPalette{
			topsheet: [3]float32{0.82, 0.14, 0.14},
			base:     [3]float32{0.08, 0.09, 0.10},
			hardware: [3]float32{0.76, 0.78, 0.82},
			frame:    [3]float32{0.20, 0.22, 0.28},
			vinyl:    [3]float32{0.12, 0.13, 0.15},
			fabric:   [3]float32{0.96, 0.56, 0.06},
			timber:   [3]float32{0.46, 0.30, 0.17},
			snow:     [3]float32{0.92, 0.95, 0.98},
		}
	case "vintage":
		p = mskiPalette{
			topsheet: [3]float32{0.58, 0.36, 0.19},
			base:     [3]float32{0.24, 0.15, 0.08},
			hardware: [3]float32{0.72, 0.58, 0.32},
			frame:    [3]float32{0.68, 0.54, 0.30},
			vinyl:    [3]float32{0.34, 0.20, 0.11},
			fabric:   [3]float32{0.18, 0.42, 0.29},
			timber:   [3]float32{0.42, 0.26, 0.14},
			snow:     [3]float32{0.91, 0.93, 0.95},
		}
	case "neon":
		p = mskiPalette{
			topsheet: [3]float32{0.04, 0.78, 0.94},
			base:     [3]float32{0.07, 0.08, 0.11},
			hardware: [3]float32{0.82, 0.85, 0.90},
			frame:    [3]float32{0.16, 0.19, 0.24},
			vinyl:    [3]float32{0.11, 0.12, 0.18},
			fabric:   [3]float32{0.96, 0.14, 0.54},
			timber:   [3]float32{0.48, 0.34, 0.22},
			snow:     [3]float32{0.90, 0.95, 0.99},
		}
	default: // alpine
		p = mskiPalette{
			topsheet: [3]float32{0.12, 0.38, 0.72},
			base:     [3]float32{0.08, 0.09, 0.11},
			hardware: [3]float32{0.78, 0.81, 0.85},
			frame:    [3]float32{0.64, 0.70, 0.76},
			vinyl:    [3]float32{0.12, 0.18, 0.28},
			fabric:   [3]float32{0.88, 0.20, 0.24},
			timber:   [3]float32{0.48, 0.31, 0.18},
			snow:     [3]float32{0.93, 0.96, 0.99},
		}
	}

	// Ensure the vintage style always reads as warm hickory wood and bamboo poles.
	if preset == "vintage" {
		p.topsheet = [3]float32{0.60, 0.38, 0.20}
		p.base = [3]float32{0.26, 0.16, 0.09}
		p.frame = [3]float32{0.74, 0.60, 0.34}
		p.vinyl = [3]float32{0.36, 0.21, 0.11}
	}
	return p
}

func mskiBuildMaterials(theme, preset string) [mskiMatCount]scenemodel.Material {
	p := mskiThemePalette(theme, preset)

	topRough := float32(0.22)
	topMetal := float32(0.08)
	frameMetal := float32(0.78)
	frameRough := float32(0.32)
	if preset == "vintage" || theme == "vintage" {
		topRough = 0.54
		topMetal = 0.03
	}
	if preset == "vintage" {
		frameMetal = 0.05
		frameRough = 0.62
	}

	return [mskiMatCount]scenemodel.Material{
		mskiMatTopsheet: {
			Name:      "ski_topsheet",
			BaseColor: math3d.Vec4{X: p.topsheet[0], Y: p.topsheet[1], Z: p.topsheet[2], W: 1},
			Metallic:  topMetal,
			Roughness: topRough,
		},
		mskiMatBase: {
			Name:      "ski_base",
			BaseColor: math3d.Vec4{X: p.base[0], Y: p.base[1], Z: p.base[2], W: 1},
			Metallic:  0.05,
			Roughness: 0.34,
		},
		mskiMatHardware: {
			Name:      "binding_hardware",
			BaseColor: math3d.Vec4{X: p.hardware[0], Y: p.hardware[1], Z: p.hardware[2], W: 1},
			Metallic:  0.84,
			Roughness: 0.26,
		},
		mskiMatFrame: {
			Name:      "anodized_frame",
			BaseColor: math3d.Vec4{X: p.frame[0], Y: p.frame[1], Z: p.frame[2], W: 1},
			Metallic:  frameMetal,
			Roughness: frameRough,
		},
		mskiMatVinyl: {
			Name:      "padded_vinyl",
			BaseColor: math3d.Vec4{X: p.vinyl[0], Y: p.vinyl[1], Z: p.vinyl[2], W: 1},
			Metallic:  0.04,
			Roughness: 0.62,
		},
		mskiMatFabric: {
			Name:        "gate_fabric",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: p.fabric[0], Y: p.fabric[1], Z: p.fabric[2], W: 1},
			Metallic:    0.02,
			Roughness:   0.78,
		},
		mskiMatTimber: {
			Name:      "timber_rack",
			BaseColor: math3d.Vec4{X: p.timber[0], Y: p.timber[1], Z: p.timber[2], W: 1},
			Metallic:  0.03,
			Roughness: 0.82,
		},
		mskiMatSnow: {
			Name:      "packed_snow",
			BaseColor: math3d.Vec4{X: p.snow[0], Y: p.snow[1], Z: p.snow[2], W: 1},
			Metallic:  0.02,
			Roughness: 0.86,
		},
	}
}

// ============================================================================
// Build & Export Pipeline
// ============================================================================

func mskiBuild(opts mskiOptions) (*scenemodel.Built, mskiReport, error) {
	var subs [mskiMatCount]mskiSubmesh
	rng := mskiNewRNG(opts.Seed)

	switch opts.Preset {
	case "alpine":
		mskiBuildAlpine(&subs, opts, rng)
	case "vintage":
		mskiBuildVintage(&subs, opts, rng)
	case "chairlift":
		mskiBuildChairlift(&subs, opts, rng)
	case "rack":
		mskiBuildRack(&subs, opts, rng)
	case "slalom":
		mskiBuildSlalom(&subs, opts, rng)
	case "jumpramp":
		mskiBuildJumpRamp(&subs, opts, rng)
	default:
		return nil, mskiReport{}, fmt.Errorf("gen mesh ski: unsupported style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for i := range subs {
		for _, p := range subs[i].pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mskiReport{}, errors.New("gen mesh ski: generated empty geometry")
	}

	s32 := float32(opts.Scale)
	yOff := float32(minY)
	for i := range subs {
		for j := range subs[i].pos {
			subs[i].pos[j].X *= s32
			subs[i].pos[j].Y = (subs[i].pos[j].Y - yOff) * s32
			subs[i].pos[j].Z *= s32
		}
	}

	mats := mskiBuildMaterials(opts.Theme, opts.Preset)
	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range subs {
		if len(subs[i].idx) == 0 {
			continue
		}
		m := subs[i].toMesh()
		slot := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     slot,
			MaterialID: slot,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ski_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mskiReport{}, fmt.Errorf("gen mesh ski: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ski_" + opts.Preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ski_" + opts.Preset,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mskiReport{
		Preset:    opts.Preset,
		Theme:     opts.Theme,
		Scale:     opts.Scale,
		Poles:     opts.Poles,
		Pairs:     opts.Pairs,
		Seats:     opts.Seats,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mskiCleanVec3(bMin),
		BoundsMax: mskiCleanVec3(bMax),
	}
	return built, rep, nil
}

func mskiWriteGLB(outPath string, opts mskiOptions) (mskiReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mskiReport{}, errors.New("gen mesh ski: output path is required")
	}

	built, rep, err := mskiBuild(opts)
	if err != nil {
		return mskiReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mskiReport{}, fmt.Errorf("gen mesh ski: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mskiReport{}, fmt.Errorf("gen mesh ski: mkdir: %w", err)
	}
	if err := mskiWriteFileAtomic(outPath, glbBytes); err != nil {
		return mskiReport{}, fmt.Errorf("gen mesh ski: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mskiWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshski-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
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

// ============================================================================
// Deterministic PRNG & Math Helpers
// ============================================================================

type mskiRNG struct {
	state uint64
}

func mskiNewRNG(seed int64) *mskiRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mskiRNG{state: s}
}

func (r *mskiRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mskiRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mskiRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mskiVec3 struct {
	x, y, z float64
}

func mskiAdd3(a, b mskiVec3) mskiVec3           { return mskiVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mskiSub3(a, b mskiVec3) mskiVec3           { return mskiVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mskiScale3(a mskiVec3, s float64) mskiVec3 { return mskiVec3{a.x * s, a.y * s, a.z * s} }

func mskiCross3(a, b mskiVec3) mskiVec3 {
	return mskiVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mskiLen3(a mskiVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mskiUnit3(a mskiVec3) mskiVec3 {
	l := mskiLen3(a)
	if l < 1e-12 {
		return mskiVec3{0, 1, 0}
	}
	return mskiVec3{a.x / l, a.y / l, a.z / l}
}

func mskiBasisFromAxis(axis mskiVec3) (mskiVec3, mskiVec3, mskiVec3) {
	w := mskiUnit3(axis)
	ref := mskiVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mskiVec3{1, 0, 0}
	}
	u := mskiUnit3(mskiCross3(ref, w))
	v := mskiUnit3(mskiCross3(w, u))
	return u, v, w
}

func mskiCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mskiXform represents a rigid transform (XYZ Euler rotation followed by translation).
type mskiXform struct {
	pos  mskiVec3
	rotX float64
	rotY float64
	rotZ float64
}

func (xf mskiXform) applyPoint(p mskiVec3) mskiVec3 {
	q := xf.applyDir(p)
	return mskiAdd3(q, xf.pos)
}

func (xf mskiXform) applyDir(v mskiVec3) mskiVec3 {
	// Rotate around X.
	if xf.rotX != 0 {
		c, s := math.Cos(xf.rotX), math.Sin(xf.rotX)
		v = mskiVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	// Rotate around Y.
	if xf.rotY != 0 {
		c, s := math.Cos(xf.rotY), math.Sin(xf.rotY)
		v = mskiVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	// Rotate around Z.
	if xf.rotZ != 0 {
		c, s := math.Cos(xf.rotZ), math.Sin(xf.rotZ)
		v = mskiVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

// ============================================================================
// Submesh Builder Primitives
// ============================================================================

type mskiSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (m *mskiSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.norm,
		UVs:       m.uv,
		Indices:   m.idx,
	})
}

func (m *mskiSubmesh) addVertex(p, n mskiVec3, u, v float64) uint32 {
	n = mskiUnit3(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.norm = append(m.norm, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mskiSubmesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mskiSubmesh) addQuad(a, b, c, d mskiVec3, u0, v0, u1, v1 float64) {
	n := mskiUnit3(mskiCross3(mskiSub3(b, a), mskiSub3(c, a)))
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mskiSubmesh) addFlatTri(a, b, c mskiVec3, au, av, bu, bv, cu, cv float64) {
	n := mskiUnit3(mskiCross3(mskiSub3(b, a), mskiSub3(c, a)))
	ia := m.addVertex(a, n, au, av)
	ib := m.addVertex(b, n, bu, bv)
	ic := m.addVertex(c, n, cu, cv)
	m.addTri(ia, ib, ic)
}

func (m *mskiSubmesh) addBoxXform(xf mskiXform, center, size mskiVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mskiVec3{
		{center.x - hx, center.y - hy, center.z - hz},
		{center.x + hx, center.y - hy, center.z - hz},
		{center.x + hx, center.y + hy, center.z - hz},
		{center.x - hx, center.y + hy, center.z - hz},
		{center.x - hx, center.y - hy, center.z + hz},
		{center.x + hx, center.y - hy, center.z + hz},
		{center.x + hx, center.y + hy, center.z + hz},
		{center.x - hx, center.y + hy, center.z + hz},
	}
	for i := range corners {
		corners[i] = xf.applyPoint(corners[i])
	}
	// Six outward-facing CCW faces.
	m.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, 1, 1) // +Z
	m.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, 1, 1) // -Z
	m.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, 1, 1) // +X
	m.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, 1, 1) // -X
	m.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, 1, 1) // +Y
	m.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, 1, 1) // -Y
}

func (m *mskiSubmesh) addBox(center, size mskiVec3) {
	m.addBoxXform(mskiXform{}, center, size)
}

func (m *mskiSubmesh) addCylinder(p0, p1 mskiVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	axis := mskiSub3(p1, p0)
	if mskiLen3(axis) < 1e-7 {
		return
	}
	u, v, w := mskiBasisFromAxis(axis)

	ring0 := make([]mskiVec3, segs)
	ring1 := make([]mskiVec3, segs)
	norms := make([]mskiVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mskiAdd3(mskiScale3(u, ca), mskiScale3(v, sa))
		norms[i] = dir
		ring0[i] = mskiAdd3(p0, mskiScale3(dir, r0))
		ring1[i] = mskiAdd3(p1, mskiScale3(dir, r1))
	}

	// Side wall quads.
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := m.addVertex(ring0[i], norms[i], u0, 0)
		b := m.addVertex(ring0[ni], norms[ni], u1, 0)
		c := m.addVertex(ring1[ni], norms[ni], u1, 1)
		d := m.addVertex(ring1[i], norms[i], u0, 1)
		m.addTri(a, b, c)
		m.addTri(a, c, d)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mskiScale3(w, -1)
		ci := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(ci, capVerts[ni], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		ci := m.addVertex(p1, w, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring1[i], w, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(ci, capVerts[i], capVerts[ni])
		}
	}
}

func (m *mskiSubmesh) addTube(pts []mskiVec3, radius float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	nPts := len(pts)
	rings := make([][]mskiVec3, nPts)
	norms := make([][]mskiVec3, nPts)

	// Parallel-transport frame along the polyline.
	t0 := mskiUnit3(mskiSub3(pts[1], pts[0]))
	u, v, _ := mskiBasisFromAxis(t0)

	for i := 0; i < nPts; i++ {
		var tan mskiVec3
		if i == 0 {
			tan = mskiUnit3(mskiSub3(pts[1], pts[0]))
		} else if i == nPts-1 {
			tan = mskiUnit3(mskiSub3(pts[nPts-1], pts[nPts-2]))
		} else {
			tan = mskiUnit3(mskiAdd3(
				mskiUnit3(mskiSub3(pts[i], pts[i-1])),
				mskiUnit3(mskiSub3(pts[i+1], pts[i])),
			))
		}
		// Re-orthogonalize u against tan.
		dot := u.x*tan.x + u.y*tan.y + u.z*tan.z
		uProj := mskiSub3(u, mskiScale3(tan, dot))
		if mskiLen3(uProj) < 1e-5 {
			u, v, _ = mskiBasisFromAxis(tan)
		} else {
			u = mskiUnit3(uProj)
			v = mskiUnit3(mskiCross3(tan, u))
		}

		rings[i] = make([]mskiVec3, segs)
		norms[i] = make([]mskiVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			dir := mskiAdd3(mskiScale3(u, math.Cos(ang)), mskiScale3(v, math.Sin(ang)))
			norms[i][j] = dir
			rings[i][j] = mskiAdd3(pts[i], mskiScale3(dir, radius))
		}
	}

	for i := 0; i < nPts-1; i++ {
		v0 := float64(i) / float64(nPts-1)
		v1 := float64(i+1) / float64(nPts-1)
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			a := m.addVertex(rings[i][j], norms[i][j], u0, v0)
			b := m.addVertex(rings[i][nj], norms[i][nj], u1, v0)
			c := m.addVertex(rings[i+1][nj], norms[i+1][nj], u1, v1)
			d := m.addVertex(rings[i+1][j], norms[i+1][j], u0, v1)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}

	if capStart {
		n0 := mskiScale3(mskiUnit3(mskiSub3(pts[1], pts[0])), -1)
		ci := m.addVertex(pts[0], n0, 0.5, 0.5)
		cv := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			cv[j] = m.addVertex(rings[0][j], n0, 0.5, 0.5)
		}
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(ci, cv[nj], cv[j])
		}
	}
	if capEnd {
		n1 := mskiUnit3(mskiSub3(pts[nPts-1], pts[nPts-2]))
		ci := m.addVertex(pts[nPts-1], n1, 0.5, 0.5)
		cv := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			cv[j] = m.addVertex(rings[nPts-1][j], n1, 0.5, 0.5)
		}
		for j := 0; j < segs; j++ {
			nj := (j + 1) % segs
			m.addTri(ci, cv[j], cv[nj])
		}
	}
}

// ============================================================================
// Reusable Ski & Pole Component Builders
// ============================================================================

type mskiSkiSpec struct {
	length    float64
	waistW    float64
	tipW      float64
	tailW     float64
	thickness float64
	camber    float64
	tipRise   float64
	vintage   bool
	topMat    int
}

func mskiAddSkiPlank(subs *[mskiMatCount]mskiSubmesh, xf mskiXform, spec mskiSkiSpec) {
	const stations = 24
	topSub := &subs[spec.topMat]
	baseSub := &subs[mskiMatBase]
	edgeSub := &subs[mskiMatHardware]
	if spec.vintage {
		edgeSub = &subs[spec.topMat]
	}

	type cross struct {
		tl, tr, bl, br mskiVec3
		v              float64
	}
	xs := make([]cross, stations+1)
	for i := 0; i <= stations; i++ {
		t := float64(i) / float64(stations) // 0 = tail, 1 = shovel tip
		z := (t - 0.5) * spec.length

		// Parabolic or touring width profile.
		var w float64
		if spec.vintage {
			// Subtle taper with long pointed shovel tip.
			if t < 0.06 {
				u := t / 0.06
				w = spec.tailW * (0.45 + 0.55*math.Sqrt(u))
			} else if t < 0.78 {
				u := (t - 0.06) / 0.72
				w = spec.tailW*(1-u) + spec.tipW*u - (spec.tipW-spec.waistW)*math.Sin(u*math.Pi)*0.55
			} else {
				u := (t - 0.78) / 0.22
				w = spec.tipW * math.Pow(math.Max(0.06, 1.0-u*0.92), 0.75)
			}
		} else {
			// Modern parabolic carving sidecut.
			if t < 0.07 {
				u := t / 0.07
				w = spec.tailW * (0.35 + 0.65*math.Sqrt(u))
			} else if t < 0.84 {
				u := (t - 0.07) / 0.77
				linear := spec.tailW*(1-u) + spec.tipW*u
				sidecut := (0.5*(spec.tailW+spec.tipW) - spec.waistW) * math.Sin(u*math.Pi)
				w = linear - sidecut
			} else {
				u := (t - 0.84) / 0.16
				w = spec.tipW * math.Sqrt(math.Max(0.04, 1.0-u*u*0.92))
			}
		}

		// Elevation: slight camber underfoot + upturned shovel tip + slight tail kick.
		y := 0.0
		if t >= 0.12 && t <= 0.78 {
			u := (t - 0.12) / 0.66
			y += spec.camber * math.Sin(u*math.Pi)
		}
		if t > 0.78 {
			u := (t - 0.78) / 0.22
			y += spec.tipRise * u * u
		}
		if !spec.vintage && t < 0.10 {
			u := (0.10 - t) / 0.10
			y += 0.022 * u * u
		}

		// Thickness tapers from binding zone toward tip and tail.
		thick := spec.thickness * (0.42 + 0.58*math.Sin(t*math.Pi))
		hw := w * 0.5

		xs[i] = cross{
			tl: xf.applyPoint(mskiVec3{-hw, y + thick, z}),
			tr: xf.applyPoint(mskiVec3{hw, y + thick, z}),
			bl: xf.applyPoint(mskiVec3{-hw, y, z}),
			br: xf.applyPoint(mskiVec3{hw, y, z}),
			v:  t,
		}
	}

	for i := 0; i < stations; i++ {
		c0, c1 := xs[i], xs[i+1]
		// Top sheet (+Y).
		topSub.addQuad(c0.tl, c1.tl, c1.tr, c0.tr, 0, c0.v, 1, c1.v)
		// Sintered base (-Y).
		baseSub.addQuad(c0.br, c1.br, c1.bl, c0.bl, 0, c0.v, 1, c1.v)
		// Left & right beveled metal edges.
		edgeSub.addQuad(c0.bl, c1.bl, c1.tl, c0.tl, 0, c0.v, 1, c1.v)
		edgeSub.addQuad(c0.tr, c1.tr, c1.br, c0.br, 0, c0.v, 1, c1.v)
	}
	// End caps (tail and tip).
	edgeSub.addQuad(xs[0].bl, xs[0].tl, xs[0].tr, xs[0].br, 0, 0, 1, 1)
	edgeSub.addQuad(xs[stations].br, xs[stations].tr, xs[stations].tl, xs[stations].bl, 0, 0, 1, 1)

	// Bindings mounted at the waist.
	if spec.vintage {
		mskiAddVintageBinding(subs, xf, spec.camber+spec.thickness)
	} else {
		mskiAddAlpineBinding(subs, xf, spec.camber+spec.thickness)
	}
}

func mskiAddAlpineBinding(subs *[mskiMatCount]mskiSubmesh, xf mskiXform, deckY float64) {
	hw := &subs[mskiMatHardware]
	vn := &subs[mskiMatVinyl]
	fb := &subs[mskiMatFabric]

	// Binding riser plate.
	vn.addBoxXform(xf, mskiVec3{0, deckY + 0.008, -0.02}, mskiVec3{0.056, 0.016, 0.38})

	// Toe piece housing and retention wings.
	hw.addBoxXform(xf, mskiVec3{0, deckY + 0.028, 0.14}, mskiVec3{0.058, 0.032, 0.095})
	vn.addBoxXform(xf, mskiVec3{0, deckY + 0.044, 0.155}, mskiVec3{0.044, 0.014, 0.055})
	hw.addBoxXform(xf, mskiVec3{-0.034, deckY + 0.028, 0.12}, mskiVec3{0.016, 0.022, 0.040})
	hw.addBoxXform(xf, mskiVec3{0.034, deckY + 0.028, 0.12}, mskiVec3{0.016, 0.022, 0.040})
	fb.addBoxXform(xf, mskiVec3{0, deckY + 0.052, 0.165}, mskiVec3{0.036, 0.006, 0.026})

	// Heel piece tower & step-in lever.
	hw.addBoxXform(xf, mskiVec3{0, deckY + 0.036, -0.17}, mskiVec3{0.054, 0.046, 0.085})
	vn.addBoxXform(xf, mskiVec3{0, deckY + 0.052, -0.215}, mskiVec3{0.042, 0.020, 0.065})
	fb.addBoxXform(xf, mskiVec3{0, deckY + 0.062, -0.175}, mskiVec3{0.038, 0.008, 0.032})

	// Twin metal ski brake arms.
	for _, side := range []float64{-1, 1} {
		p0 := xf.applyPoint(mskiVec3{side * 0.036, deckY + 0.025, -0.12})
		p1 := xf.applyPoint(mskiVec3{side * 0.050, deckY + 0.012, -0.17})
		hw.addCylinder(p0, p1, 0.004, 0.004, 6, true, true)
	}
}

func mskiAddVintageBinding(subs *[mskiMatCount]mskiSubmesh, xf mskiXform, deckY float64) {
	hw := &subs[mskiMatHardware]
	vn := &subs[mskiMatVinyl]

	// Brass/iron toe clamp plate and side irons.
	hw.addBoxXform(xf, mskiVec3{0, deckY + 0.006, 0.07}, mskiVec3{0.056, 0.010, 0.09})
	hw.addBoxXform(xf, mskiVec3{-0.032, deckY + 0.022, 0.07}, mskiVec3{0.008, 0.028, 0.055})
	hw.addBoxXform(xf, mskiVec3{0.032, deckY + 0.022, 0.07}, mskiVec3{0.008, 0.028, 0.055})

	// Leather toe strap arched over boot toe.
	strapPts := []mskiVec3{
		xf.applyPoint(mskiVec3{-0.032, deckY + 0.028, 0.075}),
		xf.applyPoint(mskiVec3{-0.022, deckY + 0.058, 0.075}),
		xf.applyPoint(mskiVec3{0.0, deckY + 0.066, 0.075}),
		xf.applyPoint(mskiVec3{0.022, deckY + 0.058, 0.075}),
		xf.applyPoint(mskiVec3{0.032, deckY + 0.028, 0.075}),
	}
	vn.addTube(strapPts, 0.007, 6, true, true)

	// Heel cable & leather ankle strap.
	cablePts := []mskiVec3{
		xf.applyPoint(mskiVec3{-0.032, deckY + 0.018, 0.05}),
		xf.applyPoint(mskiVec3{-0.034, deckY + 0.018, -0.15}),
		xf.applyPoint(mskiVec3{0.0, deckY + 0.020, -0.20}),
		xf.applyPoint(mskiVec3{0.034, deckY + 0.018, -0.15}),
		xf.applyPoint(mskiVec3{0.032, deckY + 0.018, 0.05}),
	}
	hw.addTube(cablePts, 0.0035, 6, true, true)

	// Leather heel pad.
	vn.addBoxXform(xf, mskiVec3{0, deckY + 0.006, -0.11}, mskiVec3{0.052, 0.008, 0.08})
}

// mskiAddSkiPole builds a ski pole from tip (pTip) to grip top (pGrip).
func mskiAddSkiPole(subs *[mskiMatCount]mskiSubmesh, pTip, pGrip mskiVec3, vintage bool) {
	frame := &subs[mskiMatFrame]
	vn := &subs[mskiMatVinyl]
	hw := &subs[mskiMatHardware]
	fb := &subs[mskiMatFabric]

	axis := mskiSub3(pGrip, pTip)
	totalLen := mskiLen3(axis)
	if totalLen < 0.2 {
		return
	}
	dir := mskiUnit3(axis)
	u, v, _ := mskiBasisFromAxis(dir)

	at := func(d float64) mskiVec3 {
		return mskiAdd3(pTip, mskiScale3(dir, d))
	}

	// Carbide steel tip (0..0.05m).
	hw.addCylinder(pTip, at(0.05), 0.0025, 0.0065, 8, true, true)

	// Main shaft (0.05..totalLen-0.14).
	shaftR0, shaftR1 := 0.0065, 0.009
	if vintage {
		shaftR0, shaftR1 = 0.008, 0.011
	}
	frame.addCylinder(at(0.05), at(totalLen-0.14), shaftR0, shaftR1, 10, true, true)

	// Bamboo node rings on vintage poles.
	if vintage {
		for k := 1; k <= 5; k++ {
			d := 0.16 + float64(k)*(totalLen-0.36)/6.0
			frame.addCylinder(at(d-0.006), at(d+0.006), shaftR1+0.0025, shaftR1+0.0025, 10, true, true)
		}
	}

	// Snow basket at 0.075m from tip.
	basketC := at(0.075)
	if vintage {
		// Ringed cane/leather basket with 4 spokes.
		basketR := 0.058
		ringPts := make([]mskiVec3, 13)
		for i := 0; i <= 12; i++ {
			ang := 2 * math.Pi * float64(i) / 12.0
			off := mskiAdd3(mskiScale3(u, math.Cos(ang)*basketR), mskiScale3(v, math.Sin(ang)*basketR))
			ringPts[i] = mskiAdd3(basketC, off)
		}
		vn.addTube(ringPts, 0.0045, 6, false, false)
		for k := 0; k < 4; k++ {
			ang := math.Pi * float64(k) / 4.0
			off := mskiAdd3(mskiScale3(u, math.Cos(ang)*basketR), mskiScale3(v, math.Sin(ang)*basketR))
			vn.addCylinder(mskiSub3(basketC, off), mskiAdd3(basketC, off), 0.0025, 0.0025, 5, true, true)
		}
	} else {
		// Molded alpine snow basket.
		fb.addCylinder(at(0.068), at(0.080), 0.042, 0.036, 12, true, true)
	}

	// Ergonomic grip & pommel.
	vn.addCylinder(at(totalLen-0.15), at(totalLen-0.015), 0.013, 0.015, 10, true, true)
	vn.addCylinder(at(totalLen-0.018), pGrip, 0.018, 0.015, 10, true, true)

	// Wrist strap loop hanging from top of grip.
	strapSub := fb
	if vintage {
		strapSub = vn
	}
	strapPts := []mskiVec3{
		at(totalLen - 0.025),
		mskiAdd3(at(totalLen-0.06), mskiScale3(u, 0.045)),
		mskiAdd3(at(totalLen-0.14), mskiScale3(u, 0.055)),
		mskiAdd3(at(totalLen-0.17), mskiScale3(u, 0.020)),
		at(totalLen - 0.13),
	}
	strapSub.addTube(strapPts, 0.004, 6, true, true)
}

// ============================================================================
// Preset Builders
// ============================================================================

func mskiBuildAlpine(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, rng *mskiRNG) {
	spec := mskiSkiSpec{
		length:    1.72,
		waistW:    0.078,
		tipW:      0.118,
		tailW:     0.104,
		thickness: 0.018,
		camber:    0.014,
		tipRise:   0.135,
		vintage:   false,
		topMat:    mskiMatTopsheet,
	}

	for idx, side := range []float64{-1, 1} {
		yaw := rng.rangeF(-0.02, 0.02)
		zOff := rng.rangeF(-0.02, 0.02)
		xf := mskiXform{
			pos:  mskiVec3{side * 0.135, 0, zOff},
			rotY: yaw,
		}
		mskiAddSkiPlank(subs, xf, spec)
		// Subtle accent tip protector on shovel.
		subs[mskiMatFabric].addBoxXform(xf, mskiVec3{0, spec.tipRise + 0.012, spec.length * 0.48}, mskiVec3{0.055, 0.010, 0.030})
		_ = idx
	}

	if opts.Poles {
		for _, side := range []float64{-1, 1} {
			xBase := side * 0.32
			xSkew := rng.rangeF(-0.015, 0.015)
			pTip := mskiVec3{xBase + xSkew, 0.042, -0.60}
			pGrip := mskiVec3{xBase - xSkew, 0.042, 0.62}
			mskiAddSkiPole(subs, pTip, pGrip, false)
		}
	}
}

func mskiBuildVintage(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, rng *mskiRNG) {
	spec := mskiSkiSpec{
		length:    1.92,
		waistW:    0.068,
		tipW:      0.092,
		tailW:     0.078,
		thickness: 0.020,
		camber:    0.018,
		tipRise:   0.185,
		vintage:   true,
		topMat:    mskiMatTopsheet,
	}

	for _, side := range []float64{-1, 1} {
		yaw := rng.rangeF(-0.022, 0.022)
		zOff := rng.rangeF(-0.025, 0.025)
		xf := mskiXform{
			pos:  mskiVec3{side * 0.13, 0, zOff},
			rotY: yaw,
		}
		mskiAddSkiPlank(subs, xf, spec)
	}

	if opts.Poles {
		for _, side := range []float64{-1, 1} {
			xBase := side * 0.31
			xSkew := rng.rangeF(-0.015, 0.015)
			pTip := mskiVec3{xBase + xSkew, 0.060, -0.64}
			pGrip := mskiVec3{xBase - xSkew, 0.060, 0.64}
			mskiAddSkiPole(subs, pTip, pGrip, true)
		}
	}
}

func mskiBuildChairlift(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, _ *mskiRNG) {
	frame := &subs[mskiMatFrame]
	vn := &subs[mskiMatVinyl]
	hw := &subs[mskiMatHardware]
	fb := &subs[mskiMatFabric]

	seats := opts.Seats
	seatPitch := 0.50
	benchW := float64(seats)*seatPitch + 0.14
	halfW := benchW * 0.5

	// Vertical reference levels (will be grounded so footrest sits at y=0).
	footY := 0.02
	seatY := 0.58
	backTopY := 1.18
	gripY := 2.48

	// Seat frame perimeter tubing.
	frameR := 0.022
	frame.addCylinder(mskiVec3{-halfW, seatY - 0.04, 0.24}, mskiVec3{halfW, seatY - 0.04, 0.24}, frameR, frameR, 10, true, true)
	frame.addCylinder(mskiVec3{-halfW, seatY - 0.04, -0.22}, mskiVec3{halfW, seatY - 0.04, -0.22}, frameR, frameR, 10, true, true)
	frame.addCylinder(mskiVec3{-halfW, backTopY, -0.28}, mskiVec3{halfW, backTopY, -0.28}, frameR, frameR, 10, true, true)

	// Side frames & curved armrests.
	for _, side := range []float64{-1, 1} {
		sx := side * halfW
		sideLoop := []mskiVec3{
			{sx, seatY - 0.04, 0.24},
			{sx, seatY - 0.04, -0.22},
			{sx, backTopY, -0.28},
		}
		frame.addTube(sideLoop, frameR, 10, true, true)

		// Armrest rail.
		armPts := []mskiVec3{
			{sx, seatY + 0.22, -0.24},
			{sx, seatY + 0.22, 0.20},
			{sx, seatY - 0.04, 0.24},
		}
		frame.addTube(armPts, 0.018, 8, true, true)
	}

	// Individual padded vinyl seat and backrest cushions.
	for i := 0; i < seats; i++ {
		cx := -0.5*float64(seats-1)*seatPitch + float64(i)*seatPitch
		// Seat cushion.
		vn.addBox(mskiVec3{cx, seatY + 0.02, 0.01}, mskiVec3{seatPitch - 0.04, 0.08, 0.46})
		// Backrest cushion (slightly reclined).
		backXf := mskiXform{pos: mskiVec3{cx, seatY + 0.34, -0.23}, rotX: -0.10}
		vn.addBoxXform(backXf, mskiVec3{0, 0, 0}, mskiVec3{seatPitch - 0.04, 0.50, 0.075})
		// Support rib behind each seat.
		frame.addCylinder(mskiVec3{cx, seatY - 0.04, -0.22}, mskiVec3{cx, backTopY, -0.28}, 0.014, 0.014, 8, true, true)
	}

	// Numbered carrier sign plate on the backrest.
	fb.addBox(mskiVec3{0, backTopY - 0.16, -0.32}, mskiVec3{0.34, 0.20, 0.016})
	subs[mskiMatTopsheet].addBox(mskiVec3{0, backTopY - 0.16, -0.332}, mskiVec3{0.26, 0.12, 0.008})

	// Overhead safety bar (lowered position) with footrest T-bars grounded at y=0.
	barY := seatY + 0.30
	barZ := 0.34
	for _, side := range []float64{-1, 1} {
		sx := side * (halfW - 0.03)
		pivotPts := []mskiVec3{
			{sx, backTopY - 0.04, -0.27},
			{sx, backTopY + 0.10, -0.02},
			{sx, barY + 0.04, barZ},
			{sx, barY, barZ},
		}
		frame.addTube(pivotPts, 0.016, 8, true, true)
		// Pivot hinge hardware.
		hw.addCylinder(mskiVec3{sx - 0.03, backTopY - 0.04, -0.27}, mskiVec3{sx + 0.03, backTopY - 0.04, -0.27}, 0.026, 0.026, 10, true, true)
	}
	// Horizontal lap safety bar + padded grip sleeve.
	frame.addCylinder(mskiVec3{-(halfW - 0.03), barY, barZ}, mskiVec3{halfW - 0.03, barY, barZ}, 0.016, 0.016, 10, true, true)
	vn.addCylinder(mskiVec3{-(halfW - 0.12), barY, barZ}, mskiVec3{halfW - 0.12, barY, barZ}, 0.022, 0.022, 10, true, true)

	// Vertical footrest struts and ski-rest pedals between seats.
	numStruts := seats - 1
	if numStruts < 1 {
		numStruts = 1
	}
	for i := 0; i < numStruts; i++ {
		sx := -0.5*float64(numStruts-1)*seatPitch + float64(i)*seatPitch
		frame.addCylinder(mskiVec3{sx, barY, barZ}, mskiVec3{sx, footY + 0.015, barZ}, 0.013, 0.013, 8, true, true)
		// Horizontal footrest T-bar (lowest element, sits on y=0).
		hw.addBox(mskiVec3{sx, footY, barZ}, mskiVec3{0.34, 0.024, 0.048})
	}

	// Main swept overhead hanger arm from under seat center up to cable grip.
	hangerPts := []mskiVec3{
		{0, seatY - 0.05, 0.12},
		{0, seatY - 0.06, -0.26},
		{0, seatY + 0.14, -0.44},
		{0, backTopY + 0.25, -0.42},
		{0, gripY - 0.42, -0.18},
		{0, gripY - 0.10, 0.0},
	}
	frame.addTube(hangerPts, 0.034, 12, true, true)

	// Gusset brace from hanger arm to backrest top bar.
	frame.addCylinder(mskiVec3{-0.28, backTopY, -0.28}, mskiVec3{0, backTopY + 0.22, -0.42}, 0.018, 0.018, 8, true, true)
	frame.addCylinder(mskiVec3{0.28, backTopY, -0.28}, mskiVec3{0, backTopY + 0.22, -0.42}, 0.018, 0.018, 8, true, true)

	// Overhead haul-rope cable grip clamp assembly.
	hw.addBox(mskiVec3{0, gripY, 0}, mskiVec3{0.28, 0.14, 0.14})
	hw.addCylinder(mskiVec3{-0.18, gripY + 0.04, 0}, mskiVec3{0.18, gripY + 0.04, 0}, 0.026, 0.026, 12, true, true)
	// Spring housing & guide rollers.
	hw.addCylinder(mskiVec3{0, gripY - 0.06, 0.04}, mskiVec3{0, gripY - 0.06, 0.16}, 0.034, 0.034, 10, true, true)
	for _, side := range []float64{-1, 1} {
		vn.addCylinder(mskiVec3{side * 0.11, gripY + 0.10, -0.02}, mskiVec3{side * 0.11, gripY + 0.10, 0.02}, 0.038, 0.038, 12, true, true)
	}
}

func mskiBuildRack(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, rng *mskiRNG) {
	timber := &subs[mskiMatTimber]
	hw := &subs[mskiMatHardware]

	pairs := opts.Pairs
	bayPitch := 0.36
	rackW := float64(pairs)*bayPitch + 0.38
	halfW := rackW * 0.5
	depth := 0.84
	halfD := depth * 0.5
	height := 1.28

	// Twin chalet timber A-frame end trestles.
	for _, side := range []float64{-1, 1} {
		tx := side * halfW
		// Base skid resting flat on y=0.
		timber.addBox(mskiVec3{tx, 0.04, 0}, mskiVec3{0.09, 0.08, depth})
		// Front & rear angled A-frame legs.
		timber.addCylinder(mskiVec3{tx, 0.06, halfD - 0.06}, mskiVec3{tx, height, 0}, 0.046, 0.042, 6, true, true)
		timber.addCylinder(mskiVec3{tx, 0.06, -(halfD - 0.06)}, mskiVec3{tx, height, 0}, 0.046, 0.042, 6, true, true)
		// Mid horizontal tie beam.
		timber.addBox(mskiVec3{tx, 0.62, 0}, mskiVec3{0.07, 0.07, depth * 0.56})
		// Metal corner gusset brackets.
		hw.addBox(mskiVec3{tx, height - 0.04, 0}, mskiVec3{0.10, 0.09, 0.10})
		hw.addBox(mskiVec3{tx, 0.07, halfD - 0.08}, mskiVec3{0.10, 0.06, 0.08})
		hw.addBox(mskiVec3{tx, 0.07, -(halfD - 0.08)}, mskiVec3{0.10, 0.06, 0.08})
	}

	// Top ridge beam & upper slotted ski rail.
	timber.addBox(mskiVec3{0, height, 0}, mskiVec3{rackW + 0.12, 0.08, 0.09})
	timber.addBox(mskiVec3{0, 1.02, 0.11}, mskiVec3{rackW + 0.06, 0.07, 0.07})
	// Lower base deck tray with front lip to cradle ski tails.
	timber.addBox(mskiVec3{0, 0.055, 0.18}, mskiVec3{rackW, 0.05, 0.34})
	timber.addBox(mskiVec3{0, 0.10, 0.33}, mskiVec3{rackW, 0.06, 0.04})

	// Divider pegs along the upper rail.
	for i := 0; i <= pairs; i++ {
		px := -0.5*float64(pairs)*bayPitch + float64(i)*bayPitch
		timber.addCylinder(mskiVec3{px, 1.02, 0.14}, mskiVec3{px, 1.02, 0.28}, 0.016, 0.014, 8, true, true)
	}

	// Load pairs of skis leaning into the A-frame slots.
	for i := 0; i < pairs; i++ {
		bayX := -0.5*float64(pairs-1)*bayPitch + float64(i)*bayPitch
		skiLen := 1.62 + rng.rangeF(-0.08, 0.08)
		topMat := mskiMatTopsheet
		if i%2 == 1 {
			topMat = mskiMatFabric
		}
		spec := mskiSkiSpec{
			length:    skiLen,
			waistW:    0.076,
			tipW:      0.114,
			tailW:     0.100,
			thickness: 0.017,
			camber:    0.012,
			tipRise:   0.125,
			vintage:   false,
			topMat:    topMat,
		}

		// Stand each pair upright (rotX = -pi/2 + lean) leaning against upper rail.
		lean := 0.20 + rng.rangeF(-0.02, 0.02)
		for _, subSide := range []float64{-1, 1} {
			sx := bayX + subSide*0.062
			// Center of upright ski so its tail rests on the lower tray (y ~ 0.09, z ~ 0.27).
			cy := 0.09 + 0.5*skiLen*math.Cos(lean)
			cz := 0.27 - 0.5*skiLen*math.Sin(lean)
			xf := mskiXform{
				pos:  mskiVec3{sx, cy, cz},
				rotX: -math.Pi*0.5 + lean,
				rotY: rng.rangeF(-0.03, 0.03),
			}
			mskiAddSkiPlank(subs, xf, spec)
		}

		// Optional ski poles leaning beside each pair.
		if opts.Poles {
			poleX := bayX + 0.135
			pTip := mskiVec3{poleX, 0.08, 0.29}
			pGrip := mskiVec3{poleX - 0.02, 1.24, 0.06}
			mskiAddSkiPole(subs, pTip, pGrip, false)
		}
	}
}

func mskiBuildSlalom(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, _ *mskiRNG) {
	snow := &subs[mskiMatSnow]
	fb := &subs[mskiMatFabric]
	top := &subs[mskiMatTopsheet]
	hw := &subs[mskiMatHardware]
	vn := &subs[mskiMatVinyl]

	// Sculpted compact packed-snow mound base grounded on y=0.
	baseW := 1.60
	if !opts.Poles {
		baseW = 0.72
	}
	mskiAddSnowMound(snow, mskiVec3{0, 0, 0}, baseW, 0.62, 0.14, 12, 8)

	poleH := 1.85
	poleXs := []float64{-0.44, 0.44}
	if !opts.Poles {
		poleXs = []float64{0}
	}

	for idx, px := range poleXs {
		// Spring-loaded flex hinge snow-drill base.
		hw.addCylinder(mskiVec3{px, 0.08, 0}, mskiVec3{px, 0.22, 0}, 0.024, 0.022, 10, true, true)
		vn.addCylinder(mskiVec3{px, 0.22, 0}, mskiVec3{px, 0.30, 0}, 0.020, 0.017, 10, true, true)

		// Alternating race-striped polycarbonate slalom pole shaft.
		poleSub := fb
		if idx == 1 {
			poleSub = top
		}
		poleSub.addCylinder(mskiVec3{px, 0.30, 0}, mskiVec3{px, poleH - 0.04, 0}, 0.016, 0.015, 10, true, true)
		// White/metallic collar bands & top cap.
		hw.addCylinder(mskiVec3{px, 0.78, 0}, mskiVec3{px, 0.88, 0}, 0.017, 0.017, 10, true, true)
		vn.addCylinder(mskiVec3{px, poleH - 0.04, 0}, mskiVec3{px, poleH, 0}, 0.018, 0.016, 10, true, true)
	}

	if opts.Poles {
		// Giant-slalom fabric panel stretched between the two hinged poles (subtle billow).
		const cols = 8
		y0, y1 := 0.96, 1.56
		x0, x1 := -0.42, 0.42
		thick := 0.008
		for i := 0; i < cols; i++ {
			t0 := float64(i) / float64(cols)
			t1 := float64(i+1) / float64(cols)
			xa := x0 + (x1-x0)*t0
			xb := x0 + (x1-x0)*t1
			za := 0.025 * math.Sin(t0*math.Pi)
			zb := 0.025 * math.Sin(t1*math.Pi)

			// Front & back faces of the gate panel.
			fb.addQuad(
				mskiVec3{xa, y0, za + thick*0.5},
				mskiVec3{xb, y0, zb + thick*0.5},
				mskiVec3{xb, y1, zb + thick*0.5},
				mskiVec3{xa, y1, za + thick*0.5},
				t0, 0, t1, 1,
			)
			fb.addQuad(
				mskiVec3{xb, y0, zb - thick*0.5},
				mskiVec3{xa, y0, za - thick*0.5},
				mskiVec3{xa, y1, za - thick*0.5},
				mskiVec3{xb, y1, zb - thick*0.5},
				t0, 0, t1, 1,
			)

			// Horizontal accent race stripe across the center of the panel.
			sy0, sy1 := 1.20, 1.32
			top.addQuad(
				mskiVec3{xa, sy0, za + thick*0.5 + 0.003},
				mskiVec3{xb, sy0, zb + thick*0.5 + 0.003},
				mskiVec3{xb, sy1, zb + thick*0.5 + 0.003},
				mskiVec3{xa, sy1, za + thick*0.5 + 0.003},
				t0, 0, t1, 1,
			)
			top.addQuad(
				mskiVec3{xb, sy0, zb - thick*0.5 - 0.003},
				mskiVec3{xa, sy0, za - thick*0.5 - 0.003},
				mskiVec3{xa, sy1, za - thick*0.5 - 0.003},
				mskiVec3{xb, sy1, zb - thick*0.5 - 0.003},
				t0, 0, t1, 1,
			)
		}

		// Corner tie sleeves attaching panel to poles.
		for _, px := range poleXs {
			for _, py := range []float64{y0 + 0.03, y1 - 0.03} {
				vn.addCylinder(mskiVec3{px, py - 0.02, 0}, mskiVec3{px, py + 0.02, 0}, 0.022, 0.022, 10, true, true)
			}
		}
	} else {
		// Single-pole slalom pennant flag.
		p0 := mskiVec3{0.016, 1.48, 0}
		p1 := mskiVec3{0.016, 1.78, 0}
		p2 := mskiVec3{0.44, 1.63, 0.02}
		fb.addFlatTri(p0, p2, p1, 0, 0, 1, 0.5, 0, 1)
		fb.addFlatTri(p0, p1, p2, 0, 0, 0, 1, 1, 0.5)
	}
}

func mskiBuildJumpRamp(subs *[mskiMatCount]mskiSubmesh, opts mskiOptions, _ *mskiRNG) {
	snow := &subs[mskiMatSnow]
	timber := &subs[mskiMatTimber]
	hw := &subs[mskiMatHardware]
	fb := &subs[mskiMatFabric]
	top := &subs[mskiMatTopsheet]

	// Compact freestyle ski jump kicker profile along Z:
	// z in [-1.70, +1.15] concave launch transition, z in [+1.15, +1.70] rear drop-off.
	const zSegs = 18
	deckHalfW := 0.90
	baseHalfW := 1.18
	lipH := 1.05

	type slice struct {
		z, y float64
	}
	profile := make([]slice, zSegs+1)
	for i := 0; i <= zSegs; i++ {
		t := float64(i) / float64(zSegs)
		if t <= 0.80 {
			u := t / 0.80
			z := -1.70 + u*2.85
			// Smooth concave quadratic/cubic transition lip.
			y := 0.02 + (lipH-0.02)*(0.35*u*u+0.65*u*u*u)
			profile[i] = slice{z: z, y: y}
		} else {
			u := (t - 0.80) / 0.20
			z := 1.15 + u*0.55
			y := lipH * (1.0 - u*u)
			if y < 0.02 {
				y = 0.02
			}
			profile[i] = slice{z: z, y: y}
		}
	}

	// Build main snow kicker body (top deck, sloped side banks, flat bottom).
	for i := 0; i < zSegs; i++ {
		s0, s1 := profile[i], profile[i+1]
		u0 := float64(i) / float64(zSegs)
		u1 := float64(i+1) / float64(zSegs)

		// Deck corners.
		tl0 := mskiVec3{-deckHalfW, s0.y, s0.z}
		tr0 := mskiVec3{deckHalfW, s0.y, s0.z}
		tl1 := mskiVec3{-deckHalfW, s1.y, s1.z}
		tr1 := mskiVec3{deckHalfW, s1.y, s1.z}

		// Base outer bank corners at y=0.
		bl0 := mskiVec3{-baseHalfW, 0, s0.z}
		br0 := mskiVec3{baseHalfW, 0, s0.z}
		bl1 := mskiVec3{-baseHalfW, 0, s1.z}
		br1 := mskiVec3{baseHalfW, 0, s1.z}

		// Top deck surface.
		snow.addQuad(tl0, tl1, tr1, tr0, 0, u0, 1, u1)
		// Left & right sloped snow banks.
		snow.addQuad(bl0, bl1, tl1, tl0, 0, u0, 1, u1)
		snow.addQuad(tr0, tr1, br1, br0, 0, u0, 1, u1)
		// Flat bottom.
		snow.addQuad(br0, br1, bl1, bl0, 0, u0, 1, u1)
	}
	// Front & back end caps.
	sStart := profile[0]
	sEnd := profile[zSegs]
	snow.addQuad(
		mskiVec3{-baseHalfW, 0, sStart.z},
		mskiVec3{-deckHalfW, sStart.y, sStart.z},
		mskiVec3{deckHalfW, sStart.y, sStart.z},
		mskiVec3{baseHalfW, 0, sStart.z},
		0, 0, 1, 1,
	)
	snow.addQuad(
		mskiVec3{baseHalfW, 0, sEnd.z},
		mskiVec3{deckHalfW, sEnd.y, sEnd.z},
		mskiVec3{-deckHalfW, sEnd.y, sEnd.z},
		mskiVec3{-baseHalfW, 0, sEnd.z},
		0, 0, 1, 1,
	)

	// Timber side retaining boards and metal stake brackets along both flanks.
	for _, side := range []float64{-1, 1} {
		rx := side * (baseHalfW + 0.03)
		timber.addBox(mskiVec3{rx, 0.11, 0}, mskiVec3{0.06, 0.22, 3.36})
		for _, sz := range []float64{-1.40, -0.45, 0.50, 1.40} {
			hw.addBox(mskiVec3{rx + side*0.03, 0.14, sz}, mskiVec3{0.03, 0.28, 0.05})
		}
	}

	// High-visibility takeoff lip warning stripe & center alignment marker.
	lipZ := 1.08
	fb.addBox(mskiVec3{0, lipH - 0.02, lipZ}, mskiVec3{deckHalfW*2 - 0.08, 0.018, 0.14})
	top.addBox(mskiVec3{0, 0.19, -0.35}, mskiVec3{0.18, 0.014, 0.55})

	// Optional side guide poles with flags flanking the takeoff ramp.
	if opts.Poles {
		polePositions := []struct {
			z    float64
			base float64
		}{
			{z: 0.15, base: 0.22},
			{z: 1.12, base: 0.45},
		}
		for _, pp := range polePositions {
			for _, side := range []float64{-1, 1} {
				px := side * (deckHalfW + 0.14)
				p0 := mskiVec3{px, 0.0, pp.z}
				p1 := mskiVec3{px, pp.base + 1.25, pp.z}
				hw.addCylinder(p0, mskiVec3{px, pp.base + 0.08, pp.z}, 0.022, 0.020, 8, true, true)
				subs[mskiMatFrame].addCylinder(mskiVec3{px, pp.base + 0.08, pp.z}, p1, 0.014, 0.013, 8, true, true)

				// Triangular guide pennant pointing outward.
				f0 := mskiVec3{px, p1.y - 0.30, pp.z}
				f1 := mskiVec3{px, p1.y - 0.02, pp.z}
				f2 := mskiVec3{px + side*0.34, p1.y - 0.16, pp.z + 0.02}
				fb.addFlatTri(f0, f2, f1, 0, 0, 1, 0.5, 0, 1)
				fb.addFlatTri(f0, f1, f2, 0, 0, 0, 1, 1, 0.5)
			}
		}
	}
}

func mskiAddSnowMound(sub *mskiSubmesh, center mskiVec3, width, depth, height float64, segX, segZ int) {
	if segX < 4 {
		segX = 4
	}
	if segZ < 4 {
		segZ = 4
	}
	grid := make([][]mskiVec3, segZ+1)
	for iz := 0; iz <= segZ; iz++ {
		vz := float64(iz)/float64(segZ)*2.0 - 1.0
		grid[iz] = make([]mskiVec3, segX+1)
		for ix := 0; ix <= segX; ix++ {
			ux := float64(ix)/float64(segX)*2.0 - 1.0
			r2 := ux*ux + vz*vz
			h := 0.0
			if r2 < 1.0 {
				h = height * math.Pow(1.0-r2, 0.75)
			}
			grid[iz][ix] = mskiVec3{
				x: center.x + ux*width*0.5,
				y: center.y + h,
				z: center.z + vz*depth*0.5,
			}
		}
	}

	// Top domed snow surface.
	for iz := 0; iz < segZ; iz++ {
		for ix := 0; ix < segX; ix++ {
			a := grid[iz][ix]
			b := grid[iz][ix+1]
			c := grid[iz+1][ix+1]
			d := grid[iz+1][ix]
			u0, u1 := float64(ix)/float64(segX), float64(ix+1)/float64(segX)
			v0, v1 := float64(iz)/float64(segZ), float64(iz+1)/float64(segZ)
			sub.addQuad(a, d, c, b, u0, v0, u1, v1)
		}
	}

	// Flat underside plate at y = center.y.
	hw, hd := width*0.5, depth*0.5
	sub.addQuad(
		mskiVec3{center.x - hw, center.y, center.z - hd},
		mskiVec3{center.x + hw, center.y, center.z - hd},
		mskiVec3{center.x + hw, center.y, center.z + hd},
		mskiVec3{center.x - hw, center.y, center.z + hd},
		0, 0, 1, 1,
	)
}
