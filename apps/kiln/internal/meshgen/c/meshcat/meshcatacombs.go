package meshcat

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
	mctcPresetCorridor    = "corridor"
	mctcPresetOssuary     = "ossuary"
	mctcPresetCrossroad   = "crossroad"
	mctcPresetSarcophagus = "sarcophagus"
	mctcPresetStairs      = "stairs"
	mctcPresetCollapsed   = "collapsed"

	mctcFinishLimestone = "limestone"
	mctcFinishDamp      = "damp"
	mctcFinishSandstone = "sandstone"
	mctcFinishBasalt    = "basalt"
	mctcFinishMossy     = "mossy"

	mctcDefaultPreset  = mctcPresetCorridor
	mctcDefaultScale   = 1.0
	mctcDefaultBays    = 2
	mctcDefaultAlcoves = true
	mctcDefaultGate    = false
	mctcDefaultLit     = true
	mctcDefaultFinish  = mctcFinishLimestone
	mctcDefaultSeed    = int64(1)
)

var MeshcatacombsCommand = &clikit.Command{
	Name:    "meshcatacombs",
	Summary: "Generate procedural underground catacombs corridor, ossuary wall, crossroad vault, sarcophagus alcove, staircase, and collapsed tunnel GLBs",
	Define:  mctcDefine,
}

type mctcOptions struct {
	Preset  string
	Scale   float64
	Bays    int
	Alcoves bool
	Gate    bool
	Lit     bool
	Finish  string
	Seed    int64
}

type mctcReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Bays      int        `json:"bays"`
	Alcoves   bool       `json:"alcoves"`
	Gate      bool       `json:"gate"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctcResult struct {
	clikit.Result
	mctcReport
}

func mctcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bays    int
		alcoves bool
		gate    bool
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&preset, "style", mctcDefaultPreset, "catacombs `style`: corridor, ossuary, crossroad, sarcophagus, stairs, or collapsed; kiln gen mesh crypt makes a single burial chamber")
	fs.Float64Var(&scale, "scale", mctcDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&bays, "bays", mctcDefaultBays, "number of repeating tunnel or wall `bays` (1..5)")
	fs.BoolVar(&alcoves, "alcoves", mctcDefaultAlcoves, "populate side wall burial niches with skulls, bones, urns, and candles")
	fs.BoolVar(&gate, "gate", mctcDefaultGate, "include wrought-iron portcullis bar gate (enabled by default for sarcophagus)")
	fs.BoolVar(&lit, "lit", mctcDefaultLit, "include lit wall torches and vigil candles with emissive flames")
	fs.StringVar(&finish, "finish", mctcDefaultFinish, "stone material `finish`: limestone, damp, sandstone, basalt, or mossy")
	fs.Int64Var(&seed, "seed", mctcDefaultSeed, "deterministic PRNG `seed` for masonry, bone, and rubble variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh catacombs takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh catacombs needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mctcPresetCorridor, mctcPresetOssuary, mctcPresetCrossroad, mctcPresetSarcophagus, mctcPresetStairs, mctcPresetCollapsed:
		default:
			return clikit.Usagef("-style must be corridor, ossuary, crossroad, sarcophagus, stairs, or collapsed, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case mctcFinishLimestone, mctcFinishDamp, mctcFinishSandstone, mctcFinishBasalt, mctcFinishMossy:
		default:
			return clikit.Usagef("-finish must be limestone, damp, sandstone, basalt, or mossy, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite and in (0, 100], got %v", scale)
		}
		if bays < 1 || bays > 5 {
			return clikit.Usagef("-bays must be in [1, 5], got %d", bays)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})

		effectiveGate := gate
		if preset == mctcPresetSarcophagus && !set["gate"] {
			effectiveGate = true
		}

		opts := mctcOptions{
			Preset:  preset,
			Scale:   scale,
			Bays:    bays,
			Alcoves: alcoves,
			Gate:    effectiveGate,
			Lit:     lit,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mctcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcatacombs"},
			mctcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, bays=%d, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Bays, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// ---------------------------------------------------------------------------

type mctcRNG struct {
	state uint64
}

func mctcNewRNG(seed int64) *mctcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mctcRNG{state: s}
}

func (r *mctcRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctcRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mctcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// ---------------------------------------------------------------------------
// Material Palette
// ---------------------------------------------------------------------------

type mctcPalette struct {
	stoneColor    [3]float64
	stoneRough    float32
	floorColor    [3]float64
	floorRough    float32
	boneColor     [3]float64
	boneRough     float32
	ironColor     [3]float64
	ironRough     float32
	ironMetal     float32
	flameColor    [3]float64
	flameEmissive math3d.Vec3
}

func mctcFinishPalette(finish string) mctcPalette {
	switch finish {
	case mctcFinishDamp:
		return mctcPalette{
			stoneColor:    [3]float64{0.27, 0.29, 0.30},
			stoneRough:    0.48,
			floorColor:    [3]float64{0.20, 0.22, 0.23},
			floorRough:    0.38,
			boneColor:     [3]float64{0.68, 0.64, 0.54},
			boneRough:     0.68,
			ironColor:     [3]float64{0.18, 0.15, 0.14},
			ironRough:     0.58,
			ironMetal:     0.78,
			flameColor:    [3]float64{1.00, 0.64, 0.22},
			flameEmissive: math3d.Vec3{X: 1.00, Y: 0.52, Z: 0.12},
		}
	case mctcFinishSandstone:
		return mctcPalette{
			stoneColor:    [3]float64{0.66, 0.54, 0.39},
			stoneRough:    0.86,
			floorColor:    [3]float64{0.52, 0.42, 0.30},
			floorRough:    0.82,
			boneColor:     [3]float64{0.82, 0.77, 0.66},
			boneRough:     0.74,
			ironColor:     [3]float64{0.21, 0.18, 0.15},
			ironRough:     0.52,
			ironMetal:     0.82,
			flameColor:    [3]float64{1.00, 0.74, 0.30},
			flameEmissive: math3d.Vec3{X: 1.00, Y: 0.64, Z: 0.16},
		}
	case mctcFinishBasalt:
		return mctcPalette{
			stoneColor:    [3]float64{0.19, 0.19, 0.21},
			stoneRough:    0.78,
			floorColor:    [3]float64{0.14, 0.14, 0.16},
			floorRough:    0.72,
			boneColor:     [3]float64{0.74, 0.71, 0.65},
			boneRough:     0.70,
			ironColor:     [3]float64{0.13, 0.13, 0.15},
			ironRough:     0.44,
			ironMetal:     0.88,
			flameColor:    [3]float64{1.00, 0.58, 0.18},
			flameEmissive: math3d.Vec3{X: 1.00, Y: 0.46, Z: 0.10},
		}
	case mctcFinishMossy:
		return mctcPalette{
			stoneColor:    [3]float64{0.36, 0.41, 0.34},
			stoneRough:    0.88,
			floorColor:    [3]float64{0.26, 0.31, 0.25},
			floorRough:    0.80,
			boneColor:     [3]float64{0.71, 0.70, 0.59},
			boneRough:     0.76,
			ironColor:     [3]float64{0.19, 0.18, 0.16},
			ironRough:     0.60,
			ironMetal:     0.75,
			flameColor:    [3]float64{1.00, 0.68, 0.24},
			flameEmissive: math3d.Vec3{X: 1.00, Y: 0.56, Z: 0.14},
		}
	default: // limestone
		return mctcPalette{
			stoneColor:    [3]float64{0.58, 0.55, 0.49},
			stoneRough:    0.84,
			floorColor:    [3]float64{0.42, 0.40, 0.36},
			floorRough:    0.78,
			boneColor:     [3]float64{0.79, 0.75, 0.65},
			boneRough:     0.72,
			ironColor:     [3]float64{0.16, 0.16, 0.17},
			ironRough:     0.48,
			ironMetal:     0.85,
			flameColor:    [3]float64{1.00, 0.68, 0.24},
			flameEmissive: math3d.Vec3{X: 1.00, Y: 0.56, Z: 0.14},
		}
	}
}

// ---------------------------------------------------------------------------
// Mesh Buffer & Geometry Primitives
// ---------------------------------------------------------------------------

type mctcMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mctcBuffers struct {
	stone mctcMeshBuf
	floor mctcMeshBuf
	bone  mctcMeshBuf
	iron  mctcMeshBuf
	flame mctcMeshBuf
}

func mctcVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mctcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mctcAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mctcScale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mctcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mctcNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mctcCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mctcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mctcCleanFloat(v[0]), mctcCleanFloat(v[1]), mctcCleanFloat(v[2])}
}

func (b *mctcMeshBuf) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mctcNormalize(mctcCross(mctcSub(p1, p0), mctcSub(p2, p0)))
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2)
	b.normals = append(b.normals, n, n, n)
	b.uvs = append(b.uvs, uv0, uv1, uv2)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mctcMeshBuf) addQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n := mctcNormalize(mctcCross(mctcSub(p1, p0), mctcSub(p2, p0)))
	base := uint32(len(b.positions))
	b.positions = append(b.positions, p0, p1, p2, p3)
	b.normals = append(b.normals, n, n, n, n)
	b.uvs = append(b.uvs, uv0, uv1, uv2, uv3)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mctcMeshBuf) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	u00 := math3d.Vec2{X: 0, Y: 0}
	ux := float32(sx)
	uy := float32(sy)
	uz := float32(sz)

	// +Z front
	b.addQuad(mctcVec3(x0, y0, z1), mctcVec3(x1, y0, z1), mctcVec3(x1, y1, z1), mctcVec3(x0, y1, z1),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// -Z back
	b.addQuad(mctcVec3(x1, y0, z0), mctcVec3(x0, y0, z0), mctcVec3(x0, y1, z0), mctcVec3(x1, y1, z0),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// +X right
	b.addQuad(mctcVec3(x1, y0, z1), mctcVec3(x1, y0, z0), mctcVec3(x1, y1, z0), mctcVec3(x1, y1, z1),
		u00, math3d.Vec2{X: uz, Y: 0}, math3d.Vec2{X: uz, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// -X left
	b.addQuad(mctcVec3(x0, y0, z0), mctcVec3(x0, y0, z1), mctcVec3(x0, y1, z1), mctcVec3(x0, y1, z0),
		u00, math3d.Vec2{X: uz, Y: 0}, math3d.Vec2{X: uz, Y: uy}, math3d.Vec2{X: 0, Y: uy})
	// +Y top
	b.addQuad(mctcVec3(x0, y1, z1), mctcVec3(x1, y1, z1), mctcVec3(x1, y1, z0), mctcVec3(x0, y1, z0),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uz}, math3d.Vec2{X: 0, Y: uz})
	// -Y bottom
	b.addQuad(mctcVec3(x0, y0, z0), mctcVec3(x1, y0, z0), mctcVec3(x1, y0, z1), mctcVec3(x0, y0, z1),
		u00, math3d.Vec2{X: ux, Y: 0}, math3d.Vec2{X: ux, Y: uz}, math3d.Vec2{X: 0, Y: uz})
}

func (b *mctcMeshBuf) addOrientedBox(center, ux, uy, uz math3d.Vec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	vx := mctcScale(mctcNormalize(ux), sx*0.5)
	vy := mctcScale(mctcNormalize(uy), sy*0.5)
	vz := mctcScale(mctcNormalize(uz), sz*0.5)

	corner := func(dx, dy, dz float64) math3d.Vec3 {
		return mctcAdd(center, mctcAdd(mctcAdd(mctcScale(vx, dx), mctcScale(vy, dy)), mctcScale(vz, dz)))
	}

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p110 := corner(1, 1, -1)
	p010 := corner(-1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p111 := corner(1, 1, 1)
	p011 := corner(-1, 1, 1)

	u00 := math3d.Vec2{X: 0, Y: 0}
	fx, fy, fz := float32(sx), float32(sy), float32(sz)

	b.addQuad(p001, p101, p111, p011, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fy}, math3d.Vec2{X: 0, Y: fy})
	b.addQuad(p100, p000, p010, p110, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fy}, math3d.Vec2{X: 0, Y: fy})
	b.addQuad(p101, p100, p110, p111, u00, math3d.Vec2{X: fz, Y: 0}, math3d.Vec2{X: fz, Y: fy}, math3d.Vec2{X: 0, Y: fy})
	b.addQuad(p000, p001, p011, p010, u00, math3d.Vec2{X: fz, Y: 0}, math3d.Vec2{X: fz, Y: fy}, math3d.Vec2{X: 0, Y: fy})
	b.addQuad(p011, p111, p110, p010, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fz}, math3d.Vec2{X: 0, Y: fz})
	b.addQuad(p000, p100, p101, p001, u00, math3d.Vec2{X: fx, Y: 0}, math3d.Vec2{X: fx, Y: fz}, math3d.Vec2{X: 0, Y: fz})
}

func (b *mctcMeshBuf) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mctcSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-7 {
		return
	}
	up := mctcNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(up.Y)) > 0.95 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := mctcNormalize(mctcCross(ref, up))
	fwd := mctcNormalize(mctcCross(up, right))

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		dir := mctcAdd(mctcScale(right, c), mctcScale(fwd, s))
		ring0[i] = mctcAdd(p0, mctcScale(dir, r0))
		ring1[i] = mctcAdd(p1, mctcScale(dir, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vLen := float32(length)
		b.addQuad(ring0[i], ring0[j], ring1[j], ring1[i],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vLen}, math3d.Vec2{X: u0, Y: vLen})
		if cap0 && r0 > 1e-6 {
			b.addTri(p0, ring0[j], ring0[i],
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		}
		if cap1 && r1 > 1e-6 {
			b.addTri(p1, ring1[i], ring1[j],
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
		}
	}
}

func (b *mctcMeshBuf) addLathe(cx, cy, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], cy+profile[k][1]
		r1, y1 := profile[k+1][0], cy+profile[k+1][1]
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := mctcVec3(cx+r0*c0, y0, cz+r0*s0)
			p10 := mctcVec3(cx+r0*c1, y0, cz+r0*s1)
			p11 := mctcVec3(cx+r1*c1, y1, cz+r1*s1)
			p01 := mctcVec3(cx+r1*c0, y1, cz+r1*s0)
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)
			if r0 < 1e-5 && r1 >= 1e-5 {
				b.addTri(p00, p11, p01,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
			} else if r1 < 1e-5 && r0 >= 1e-5 {
				b.addTri(p00, p10, p11,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: u1, Y: v1})
			} else if r0 >= 1e-5 && r1 >= 1e-5 {
				b.addQuad(p00, p01, p11, p10,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u1, Y: v0})
			}
		}
	}
}

func (b *mctcMeshBuf) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 2 {
		rings = 2
	}
	if segs < 3 {
		segs = 3
	}
	pt := func(phi, theta float64) math3d.Vec3 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return mctcVec3(cx+rx*sp*ct, cy+ry*cp, cz+rz*sp*st)
	}
	for r := 0; r < rings; r++ {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		v0 := float32(r) / float32(rings)
		v1 := float32(r+1) / float32(rings)
		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			p00 := pt(phi0, th0)
			p10 := pt(phi0, th1)
			p11 := pt(phi1, th1)
			p01 := pt(phi1, th0)
			if r == 0 {
				b.addTri(p00, p01, p11,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v1})
			} else if r == rings-1 {
				b.addTri(p00, p01, p10,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v0})
			} else {
				b.addQuad(p00, p10, p11, p01,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Architectural & Prop Helpers
// ---------------------------------------------------------------------------

// mctcAddFlagstoneFloor builds a grounded subfloor slab topped by slightly varied stone tiles.
func mctcAddFlagstoneFloor(floorBuf *mctcMeshBuf, x0, x1, z0, z1, yBase, slabThick float64, rng *mctcRNG) {
	w := x1 - x0
	d := z1 - z0
	if w <= 0 || d <= 0 {
		return
	}
	subH := slabThick * 0.65
	floorBuf.addBox((x0+x1)*0.5, yBase+subH*0.5, (z0+z1)*0.5, w, subH, d)

	tileSize := 0.62
	nx := int(math.Max(2, math.Round(w/tileSize)))
	nz := int(math.Max(2, math.Round(d/tileSize)))
	tw := w / float64(nx)
	td := d / float64(nz)
	gap := 0.025
	tileH := slabThick * 0.35

	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			cx := x0 + (float64(ix)+0.5)*tw
			cz := z0 + (float64(iz)+0.5)*td
			jitterH := rng.rangeF(-0.006, 0.008)
			th := math.Max(0.015, tileH+jitterH)
			floorBuf.addBox(cx, yBase+subH+th*0.5, cz, tw-gap, th, td-gap)
		}
	}
}

// mctcAddArchRib builds a semicircular stone arch rib made of distinct voussoir blocks.
// When spanAlongX is true, the arch spans across X at position cz; otherwise across Z at cx.
func mctcAddArchRib(stoneBuf *mctcMeshBuf, cx, springY, cz, innerRadius, radialThick, depth float64, segs int, spanAlongX bool) {
	if segs < 4 {
		segs = 4
	}
	midR := innerRadius + radialThick*0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		chord := 2.0 * midR * math.Sin(0.5*(a1-a0)) * 1.06

		ca, sa := math.Cos(am), math.Sin(am)
		if spanAlongX {
			pos := mctcVec3(cx+midR*ca, springY+midR*sa, cz)
			tangent := mctcVec3(-sa, ca, 0)
			radial := mctcVec3(ca, sa, 0)
			axis := mctcVec3(0, 0, 1)
			stoneBuf.addOrientedBox(pos, tangent, radial, axis, chord, radialThick, depth)
		} else {
			pos := mctcVec3(cx, springY+midR*sa, cz+midR*ca)
			tangent := mctcVec3(0, ca, -sa)
			radial := mctcVec3(0, sa, ca)
			axis := mctcVec3(1, 0, 0)
			stoneBuf.addOrientedBox(pos, axis, radial, tangent, depth, radialThick, chord)
		}
	}
}

// mctcAddBarrelVaultShell adds a thick stone barrel-vault shell spanning along Z from z0 to z1.
func mctcAddBarrelVaultShell(stoneBuf *mctcMeshBuf, cx, springY, z0, z1, innerR, thick float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	outerR := innerR + thick
	vLen := float32(z1 - z0)
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		in00 := mctcVec3(cx+innerR*math.Cos(a0), springY+innerR*math.Sin(a0), z0)
		in10 := mctcVec3(cx+innerR*math.Cos(a1), springY+innerR*math.Sin(a1), z0)
		in11 := mctcVec3(cx+innerR*math.Cos(a1), springY+innerR*math.Sin(a1), z1)
		in01 := mctcVec3(cx+innerR*math.Cos(a0), springY+innerR*math.Sin(a0), z1)

		out00 := mctcVec3(cx+outerR*math.Cos(a0), springY+outerR*math.Sin(a0), z0)
		out10 := mctcVec3(cx+outerR*math.Cos(a1), springY+outerR*math.Sin(a1), z0)
		out11 := mctcVec3(cx+outerR*math.Cos(a1), springY+outerR*math.Sin(a1), z1)
		out01 := mctcVec3(cx+outerR*math.Cos(a0), springY+outerR*math.Sin(a0), z1)

		// Inner soffit (facing inward toward tunnel center).
		stoneBuf.addQuad(in00, in01, in11, in10,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u0, Y: vLen},
			math3d.Vec2{X: u1, Y: vLen}, math3d.Vec2{X: u1, Y: 0})
		// Outer extrados (facing outward).
		stoneBuf.addQuad(out00, out10, out11, out01,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: vLen}, math3d.Vec2{X: u0, Y: vLen})
		// End caps at z0 and z1.
		stoneBuf.addQuad(in00, in10, out10, out00,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		stoneBuf.addQuad(in01, out01, out11, in11,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u0, Y: 1},
			math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u1, Y: 0})
	}
}

// mctcAddSkull builds a stylized low-poly skull with cranium, brow, and jaw.
func mctcAddSkull(boneBuf *mctcMeshBuf, cx, cy, cz, radius, yaw float64) {
	// Cranium dome.
	boneBuf.addEllipsoid(cx, cy+radius*0.18, cz, radius*0.92, radius*1.02, radius*1.06, 5, 8)
	// Maxilla / jaw projecting along local +Z rotated by yaw.
	fx, fz := math.Sin(yaw), math.Cos(yaw)
	rx, rz := math.Cos(yaw), -math.Sin(yaw)
	ux := mctcVec3(rx, 0, rz)
	uy := mctcVec3(0, 1, 0)
	uz := mctcVec3(fx, 0, fz)
	jawCenter := mctcVec3(cx+fx*radius*0.56, cy-radius*0.42, cz+fz*radius*0.56)
	boneBuf.addOrientedBox(jawCenter, ux, uy, uz, radius*0.95, radius*0.62, radius*0.68)
	// Brow ridge.
	browCenter := mctcVec3(cx+fx*radius*0.62, cy+radius*0.20, cz+fz*radius*0.62)
	boneBuf.addOrientedBox(browCenter, ux, uy, uz, radius*1.12, radius*0.26, radius*0.32)
}

// mctcAddUrn builds a lathe-turned funerary urn with foot, belly, neck, rim, and lid knob.
func mctcAddUrn(boneBuf *mctcMeshBuf, cx, baseY, cz, radius, height float64) {
	profile := [][2]float64{
		{0.0, 0.0},
		{radius * 0.52, 0.0},
		{radius * 0.56, height * 0.08},
		{radius * 0.36, height * 0.16},
		{radius * 0.96, height * 0.44},
		{radius * 1.00, height * 0.62},
		{radius * 0.44, height * 0.78},
		{radius * 0.58, height * 0.86},
		{radius * 0.42, height * 0.91},
		{radius * 0.18, height * 0.96},
		{0.0, height},
	}
	boneBuf.addLathe(cx, baseY, cz, profile, 10)
}

// mctcAddCandleCluster adds melted tallow candles with optional glowing emissive flames.
func mctcAddCandleCluster(boneBuf, flameBuf *mctcMeshBuf, cx, baseY, cz float64, count int, lit bool, rng *mctcRNG) {
	for i := 0; i < count; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(count)
		dist := 0.0
		if count > 1 {
			dist = 0.055
		}
		x := cx + math.Cos(ang)*dist
		z := cz + math.Sin(ang)*dist
		h := rng.rangeF(0.11, 0.24)
		r := rng.rangeF(0.022, 0.032)
		boneBuf.addCylinder(mctcVec3(x, baseY, z), mctcVec3(x, baseY+h, z), r*1.08, r*0.92, 6, true, true)
		if lit {
			mctcAddFlame(flameBuf, x, baseY+h+0.008, z, 0.024, 0.075)
		}
	}
}

// mctcAddFlame adds a teardrop emissive flame mesh.
func mctcAddFlame(flameBuf *mctcMeshBuf, cx, baseY, cz, radius, height float64) {
	profile := [][2]float64{
		{0.0, 0.0},
		{radius * 0.85, height * 0.22},
		{radius * 1.00, height * 0.42},
		{radius * 0.62, height * 0.72},
		{0.0, height},
	}
	flameBuf.addLathe(cx, baseY, cz, profile, 6)
}

// mctcAddWallSconce mounts a wrought-iron wall torch bracket on a wall at wallX.
// inwardX is +1 if the sconce projects toward +X (left wall), or -1 toward -X (right wall).
func mctcAddWallSconce(ironBuf, flameBuf *mctcMeshBuf, wallX, y, z, inwardX float64, lit bool) {
	// Wall backplate.
	ironBuf.addBox(wallX+inwardX*0.02, y, z, 0.04, 0.34, 0.12)
	// Angled bracket arm.
	p0 := mctcVec3(wallX+inwardX*0.03, y-0.06, z)
	p1 := mctcVec3(wallX+inwardX*0.26, y+0.08, z)
	ironBuf.addCylinder(p0, p1, 0.018, 0.016, 6, true, true)
	// Torch cage cup.
	cupBase := mctcVec3(wallX+inwardX*0.26, y+0.04, z)
	cupTop := mctcVec3(wallX+inwardX*0.28, y+0.24, z)
	ironBuf.addCylinder(cupBase, cupTop, 0.042, 0.075, 8, true, true)
	// Lower handle spike.
	ironBuf.addCylinder(mctcVec3(wallX+inwardX*0.24, y-0.16, z), cupBase, 0.014, 0.028, 6, true, false)

	if lit {
		mctcAddFlame(flameBuf, wallX+inwardX*0.28, y+0.23, z, 0.068, 0.24)
	}
}

// mctcAddWallSconceZ mounts a wrought-iron wall torch bracket projecting along inwardZ (+1 or -1).
func mctcAddWallSconceZ(ironBuf, flameBuf *mctcMeshBuf, x, y, wallZ, inwardZ float64, lit bool) {
	ironBuf.addBox(x, y, wallZ+inwardZ*0.02, 0.12, 0.34, 0.04)
	p0 := mctcVec3(x, y-0.06, wallZ+inwardZ*0.03)
	p1 := mctcVec3(x, y+0.08, wallZ+inwardZ*0.26)
	ironBuf.addCylinder(p0, p1, 0.018, 0.016, 6, true, true)
	cupBase := mctcVec3(x, y+0.04, wallZ+inwardZ*0.26)
	cupTop := mctcVec3(x, y+0.24, wallZ+inwardZ*0.28)
	ironBuf.addCylinder(cupBase, cupTop, 0.042, 0.075, 8, true, true)
	ironBuf.addCylinder(mctcVec3(x, y-0.16, wallZ+inwardZ*0.24), cupBase, 0.014, 0.028, 6, true, false)

	if lit {
		mctcAddFlame(flameBuf, x, y+0.23, wallZ+inwardZ*0.28, 0.068, 0.24)
	}
}

// mctcAddPortcullisGate builds a wrought-iron arched bar gate spanning X at position cz.
func mctcAddPortcullisGate(ironBuf *mctcMeshBuf, cx, baseY, cz, width, height float64) {
	halfW := width * 0.5
	archR := halfW
	springY := baseY + height - archR
	if springY < baseY+0.6 {
		springY = baseY + height*0.65
		archR = height - (springY - baseY)
	}

	// Side jamb posts.
	postW := 0.07
	ironBuf.addBox(cx-halfW+postW*0.5, baseY+(springY-baseY)*0.5, cz, postW, springY-baseY, 0.08)
	ironBuf.addBox(cx+halfW-postW*0.5, baseY+(springY-baseY)*0.5, cz, postW, springY-baseY, 0.08)

	// Arched top frame bar.
	mctcAddArchRib(ironBuf, cx, springY, cz, archR-0.06, 0.06, 0.07, 12, true)

	// Horizontal crossbars.
	rails := []float64{baseY + 0.16, baseY + (springY-baseY)*0.48, springY - 0.04}
	for _, ry := range rails {
		ironBuf.addBox(cx, ry, cz, width-postW, 0.055, 0.055)
	}

	// Vertical iron bars trimmed to the arch curve with spear-tip finials.
	barCount := int(math.Max(5, math.Round(width/0.22)))
	if barCount%2 == 0 {
		barCount++
	}
	for i := 0; i < barCount; i++ {
		t := (float64(i) + 0.5) / float64(barCount)
		bx := cx - (halfW - postW) + t*(width-2*postW)
		dx := bx - cx
		barTop := springY
		if math.Abs(dx) < archR {
			barTop = springY + math.Sqrt(math.Max(0, archR*archR-dx*dx)) - 0.05
		}
		ironBuf.addCylinder(mctcVec3(bx, baseY+0.04, cz), mctcVec3(bx, barTop, cz), 0.018, 0.018, 6, true, true)
		// Decorative finial collar at mid-rail.
		ironBuf.addBox(bx, rails[1], cz, 0.048, 0.065, 0.065)
	}

	// Central iron lock plate.
	ironBuf.addBox(cx, rails[1]+0.18, cz, 0.18, 0.24, 0.07)
}

// mctcAddBoneRow fills a rectangular recess along X (at zFront, depth toward -Z) with stacked
// femurs and a row of skulls facing +Z.
func mctcAddBoneWallFill(boneBuf *mctcMeshBuf, x0, x1, y0, y1, zFront, depth float64, rng *mctcRNG) {
	w := x1 - x0
	h := y1 - y0
	if w <= 0.2 || h <= 0.2 {
		return
	}
	rows := int(math.Max(3, math.Floor(h/0.24)))
	rowH := h / float64(rows)

	for r := 0; r < rows; r++ {
		ry := y0 + (float64(r)+0.5)*rowH
		if r%3 == 1 {
			// Row of skulls facing +Z.
			cols := int(math.Max(2, math.Floor(w/0.24)))
			step := w / float64(cols)
			for c := 0; c < cols; c++ {
				sx := x0 + (float64(c)+0.5)*step + rng.rangeF(-0.012, 0.012)
				yaw := rng.rangeF(-0.18, 0.18)
				mctcAddSkull(boneBuf, sx, ry, zFront-0.08, 0.088, yaw)
			}
		} else {
			// Dense stack of femur ends protruding toward +Z.
			cols := int(math.Max(4, math.Floor(w/0.11)))
			step := w / float64(cols)
			for c := 0; c < cols; c++ {
				bx := x0 + (float64(c)+0.5)*step + rng.rangeF(-0.01, 0.01)
				by := ry + rng.rangeF(-0.025, 0.025)
				pBack := mctcVec3(bx, by, zFront-depth*0.85)
				pFront := mctcVec3(bx, by, zFront-rng.rangeF(0.01, 0.04))
				boneBuf.addCylinder(pBack, pFront, 0.022, 0.024, 5, false, true)
				// Epiphysis knuckle knob at front end.
				boneBuf.addEllipsoid(float64(pFront.X), float64(pFront.Y), float64(pFront.Z), 0.036, 0.028, 0.026, 3, 5)
			}
		}
	}
}

// mctcAddSideLoculus builds a recessed burial niche along a side wall at innerWallX (side = -1 for left wall, +1 for right wall).
func mctcAddSideLoculus(bufs *mctcBuffers, innerWallX, floorY, cz, bayLen, springY, wallThick float64, side int, alcoves, lit bool, rng *mctcRNG) {
	inward := -float64(side) // points toward tunnel center (X=0)
	nicheW := bayLen * 0.64
	nicheDepth := wallThick * 0.55
	outerBackX := innerWallX + float64(side)*(wallThick*0.82)
	backThick := wallThick * 0.36
	sillY := floorY + 0.58
	topY := springY - 0.16

	// Solid backing wall behind the niche.
	bufs.stone.addBox(outerBackX, floorY+(springY-floorY)*0.5, cz, backThick, springY-floorY, bayLen)
	// Lower dado wall below the niche sill.
	bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.5, floorY+(sillY-floorY)*0.5, cz, nicheDepth, sillY-floorY, bayLen)
	// Protruding sill ledge.
	bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.42, sillY+0.04, cz, nicheDepth+0.08, 0.08, nicheW+0.16)
	// Upper spandrel lintel above the niche.
	if springY > topY {
		bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.5, (topY+springY)*0.5, cz, nicheDepth, springY-topY, bayLen)
	}
	// Flanking piers on -Z and +Z sides of the niche.
	pierLen := (bayLen - nicheW) * 0.5
	if pierLen > 0.05 {
		bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.5, (sillY+topY)*0.5, cz-nicheW*0.5-pierLen*0.5, nicheDepth, topY-sillY, pierLen)
		bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.5, (sillY+topY)*0.5, cz+nicheW*0.5+pierLen*0.5, nicheDepth, topY-sillY, pierLen)
	}
	// Decorative arch hood over the niche opening.
	mctcAddArchRib(&bufs.stone, innerWallX+float64(side)*0.08, topY-nicheW*0.24, cz, nicheW*0.42, 0.12, 0.18, 8, false)

	// Mid-shelf dividing the loculus into two tiers.
	midShelfY := sillY + (topY-sillY)*0.48
	bufs.stone.addBox(innerWallX+float64(side)*nicheDepth*0.55, midShelfY, cz, nicheDepth*0.85, 0.06, nicheW)

	if !alcoves {
		return
	}

	// Populate lower and upper shelves with skulls, urns, and vigil candles.
	itemX := innerWallX + float64(side)*nicheDepth*0.52
	facingYaw := math.Pi * 0.5 * inward

	// Lower tier: stacked skulls + urn.
	skullCount := 4
	for i := 0; i < skullCount; i++ {
		sz := cz - nicheW*0.36 + float64(i)*(nicheW*0.72/float64(skullCount-1))
		if i == 1 || i == 2 {
			mctcAddSkull(&bufs.bone, itemX, sillY+0.17, sz, 0.085, facingYaw+rng.rangeF(-0.2, 0.2))
			mctcAddSkull(&bufs.bone, itemX+float64(side)*0.05, sillY+0.34, sz+rng.rangeF(-0.02, 0.02), 0.080, facingYaw+rng.rangeF(-0.25, 0.25))
		} else {
			mctcAddUrn(&bufs.bone, itemX, sillY+0.08, sz, 0.11, 0.36)
		}
	}

	// Upper tier: bone stack & vigil candles.
	for i := 0; i < 3; i++ {
		sz := cz - nicheW*0.28 + float64(i)*nicheW*0.28
		mctcAddSkull(&bufs.bone, itemX, midShelfY+0.12, sz, 0.082, facingYaw+rng.rangeF(-0.25, 0.25))
	}
	if lit {
		mctcAddCandleCluster(&bufs.bone, &bufs.flame, innerWallX+float64(side)*0.12, sillY+0.08, cz+rng.rangeF(-0.25, 0.25), 2, true, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mctcBuildCorridor generates a ribbed barrel-vaulted subterranean catacomb tunnel.
func mctcBuildCorridor(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	bayLen := 3.0
	innerW := 3.2
	halfW := innerW * 0.5
	wallThick := 0.65
	floorThick := 0.14
	springY := 2.15
	totalLen := float64(opts.Bays) * bayLen
	zStart := -totalLen * 0.5

	// Flagstone floor spanning the full tunnel width including wall footings.
	mctcAddFlagstoneFloor(&bufs.floor, -halfW-wallThick, halfW+wallThick, zStart, zStart+totalLen, 0, floorThick, rng)

	// Continuous barrel vault overhead.
	mctcAddBarrelVaultShell(&bufs.stone, 0, springY, zStart, zStart+totalLen, halfW, 0.34, 14)

	// Per-bay loculi walls and pilasters.
	for b := 0; b < opts.Bays; b++ {
		cz := zStart + (float64(b)+0.5)*bayLen
		mctcAddSideLoculus(bufs, -halfW, floorThick, cz, bayLen, springY, wallThick, -1, opts.Alcoves, opts.Lit, rng)
		mctcAddSideLoculus(bufs, halfW, floorThick, cz, bayLen, springY, wallThick, 1, opts.Alcoves, opts.Lit, rng)
	}

	// Transverse stone arch ribs, pilasters, and wall sconces between bays and at ends.
	for b := 0; b <= opts.Bays; b++ {
		rz := zStart + float64(b)*bayLen
		ribDepth := 0.30
		// Pilasters with molded bases and capitals.
		for _, side := range []float64{-1, 1} {
			px := side * (halfW - 0.10)
			bufs.stone.addBox(px, floorThick+(springY-floorThick)*0.5, rz, 0.22, springY-floorThick, ribDepth)
			bufs.stone.addBox(px, floorThick+0.12, rz, 0.30, 0.24, ribDepth+0.08)
			bufs.stone.addBox(px, springY-0.08, rz, 0.32, 0.16, ribDepth+0.10)
		}
		mctcAddArchRib(&bufs.stone, 0, springY, rz, halfW-0.14, 0.24, ribDepth, 12, true)

		// Mount wall sconces on interior pilasters (or at ends if 1 bay).
		if (opts.Bays == 1 && b == 0) || (b > 0 && b < opts.Bays) {
			mctcAddWallSconce(&bufs.iron, &bufs.flame, -halfW+0.21, 1.72, rz, 1, opts.Lit)
			mctcAddWallSconce(&bufs.iron, &bufs.flame, halfW-0.21, 1.72, rz, -1, opts.Lit)
		}
	}

	if opts.Gate {
		mctcAddPortcullisGate(&bufs.iron, 0, floorThick, zStart+totalLen-0.18, innerW-0.28, springY+halfW-floorThick-0.18)
	}
}

// mctcBuildOssuary generates a Paris-catacombs style dense bone-and-skull lined stone wall bay.
func mctcBuildOssuary(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	bayW := 2.6
	totalW := float64(opts.Bays) * bayW
	xStart := -totalW * 0.5
	floorThick := 0.14
	dadoH := 0.72
	springY := 2.25
	archR := bayW * 0.40
	topY := springY + archR + 0.42
	wallDepth := 1.10
	apronDepth := 1.40

	// Flagstone floor apron in front of the ossuary wall.
	mctcAddFlagstoneFloor(&bufs.floor, xStart-0.35, xStart+totalW+0.35, -wallDepth, apronDepth, 0, floorThick, rng)

	// Continuous rear backing wall.
	bufs.stone.addBox(0, floorThick+(topY-floorThick)*0.5, -wallDepth+0.20, totalW+0.70, topY-floorThick, 0.40)

	// Continuous stepped stone dado plinth.
	bufs.stone.addBox(0, floorThick+dadoH*0.5, -wallDepth*0.42, totalW+0.64, dadoH, wallDepth*0.86)
	bufs.stone.addBox(0, floorThick+dadoH+0.05, -wallDepth*0.36, totalW+0.74, 0.10, wallDepth*0.98)

	// Continuous stepped cornice & vaulted overhang at top.
	bufs.stone.addBox(0, topY+0.14, -wallDepth*0.34, totalW+0.86, 0.22, wallDepth+0.34)
	bufs.stone.addBox(0, topY+0.32, -wallDepth*0.28, totalW+1.02, 0.16, wallDepth+0.52)

	// Arched piers and bone-filled bays.
	for b := 0; b <= opts.Bays; b++ {
		px := xStart + float64(b)*bayW
		// Pier column.
		bufs.stone.addBox(px, floorThick+(topY-floorThick)*0.5, -wallDepth*0.36, 0.42, topY-floorThick, wallDepth*0.96)
		// Pier capital.
		bufs.stone.addBox(px, springY, -wallDepth*0.32, 0.52, 0.16, wallDepth*1.06)
		// Wall sconce on pier front face.
		mctcAddWallSconceZ(&bufs.iron, &bufs.flame, px, 1.85, 0.12, 1, opts.Lit)
	}

	for b := 0; b < opts.Bays; b++ {
		cx := xStart + (float64(b)+0.5)*bayW
		bayX0 := cx - bayW*0.5 + 0.24
		bayX1 := cx + bayW*0.5 - 0.24

		// Arch hood over bay.
		mctcAddArchRib(&bufs.stone, cx, springY, -0.06, archR, 0.22, 0.42, 10, true)
		// Spandrel infill above arch corners.
		bufs.stone.addBox(cx, topY-0.14, -0.22, bayW-0.36, 0.28, 0.52)

		if opts.Alcoves {
			// Dense bone-and-skull ossuary wall fill.
			mctcAddBoneWallFill(&bufs.bone, bayX0, bayX1, floorThick+dadoH+0.10, springY+archR*0.65, -0.08, 0.55, rng)
			// Central skull-and-urn shrine accent on the dado ledge.
			mctcAddUrn(&bufs.bone, cx-0.55, floorThick+dadoH+0.10, 0.04, 0.12, 0.34)
			mctcAddUrn(&bufs.bone, cx+0.55, floorThick+dadoH+0.10, 0.04, 0.12, 0.34)
			mctcAddCandleCluster(&bufs.bone, &bufs.flame, cx, floorThick+dadoH+0.10, 0.06, 3, opts.Lit, rng)
		} else if opts.Lit {
			mctcAddCandleCluster(&bufs.bone, &bufs.flame, cx, floorThick+dadoH+0.10, 0.06, 2, true, rng)
		}
	}

	if opts.Gate {
		// Protective wrought-iron ossuary grille along the front of the walkway.
		mctcAddPortcullisGate(&bufs.iron, 0, floorThick, apronDepth-0.35, totalW, 1.35)
	}
}

// mctcBuildCrossroad generates a 4-way groin-vaulted intersection chamber with central floor grate.
func mctcBuildCrossroad(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	span := 3.4
	halfSpan := span * 0.5
	pierSize := 1.05
	outerHalf := halfSpan + pierSize
	floorThick := 0.16
	springY := 2.35
	archR := halfSpan

	// Flagstone floor around central grate pit.
	grateHalf := 0.72
	// Four perimeter floor strips around the central grate.
	mctcAddFlagstoneFloor(&bufs.floor, -outerHalf, outerHalf, grateHalf, outerHalf, 0, floorThick, rng)
	mctcAddFlagstoneFloor(&bufs.floor, -outerHalf, outerHalf, -outerHalf, -grateHalf, 0, floorThick, rng)
	mctcAddFlagstoneFloor(&bufs.floor, -outerHalf, -grateHalf, -grateHalf, grateHalf, 0, floorThick, rng)
	mctcAddFlagstoneFloor(&bufs.floor, grateHalf, outerHalf, -grateHalf, grateHalf, 0, floorThick, rng)
	// Pit subfloor beneath the grate.
	bufs.floor.addBox(0, 0.03, 0, grateHalf*2.0, 0.06, grateHalf*2.0)

	// Central wrought-iron drainage grate.
	grateY := floorThick - 0.02
	bufs.iron.addBox(0, grateY, -grateHalf+0.04, grateHalf*2, 0.05, 0.08)
	bufs.iron.addBox(0, grateY, grateHalf-0.04, grateHalf*2, 0.05, 0.08)
	bufs.iron.addBox(-grateHalf+0.04, grateY, 0, 0.08, 0.05, grateHalf*2)
	bufs.iron.addBox(grateHalf-0.04, grateY, 0, 0.08, 0.05, grateHalf*2)
	for i := -3; i <= 3; i++ {
		off := float64(i) * (grateHalf * 2.0 / 8.0)
		bufs.iron.addBox(off, grateY, 0, 0.032, 0.042, grateHalf*1.92)
		bufs.iron.addBox(0, grateY, off, grateHalf*1.92, 0.036, 0.032)
	}

	// Four massive corner stone piers with bases, capitals, niches, and sconces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfSpan + pierSize*0.5)
			pz := sz * (halfSpan + pierSize*0.5)
			// Pier shaft.
			bufs.stone.addBox(px, floorThick+(springY-floorThick)*0.5, pz, pierSize, springY-floorThick, pierSize)
			// Stepped plinth base.
			bufs.stone.addBox(px, floorThick+0.14, pz, pierSize+0.18, 0.28, pierSize+0.18)
			// Molded capital.
			bufs.stone.addBox(px, springY-0.08, pz, pierSize+0.22, 0.18, pierSize+0.22)
			// Upper spandrel block rising to crown.
			bufs.stone.addBox(px, springY+archR*0.52, pz, pierSize, archR*1.04, pierSize)

			// Wall sconce facing inward toward the intersection.
			sconceX := sx * halfSpan
			sconceZ := sz * (halfSpan + 0.35)
			mctcAddWallSconce(&bufs.iron, &bufs.flame, sconceX, 1.80, sconceZ, -sx, opts.Lit)

			// Corner urns/skulls on pier base ledges when alcoves is enabled.
			if opts.Alcoves {
				ux := sx * (halfSpan - 0.16)
				uz := sz * (halfSpan - 0.16)
				mctcAddUrn(&bufs.bone, ux, floorThick, uz, 0.14, 0.42)
				mctcAddSkull(&bufs.bone, sx*(halfSpan+0.02), floorThick+0.36, sz*(halfSpan+0.02), 0.09, math.Atan2(-sx, -sz))
			}
		}
	}

	// Four cardinal entry arches (North, South, East, West).
	mctcAddArchRib(&bufs.stone, 0, springY, outerHalf-0.24, archR, 0.28, 0.48, 12, true)
	mctcAddArchRib(&bufs.stone, 0, springY, -outerHalf+0.24, archR, 0.28, 0.48, 12, true)
	mctcAddArchRib(&bufs.stone, outerHalf-0.24, springY, 0, archR, 0.28, 0.48, 12, false)
	mctcAddArchRib(&bufs.stone, -outerHalf+0.24, springY, 0, archR, 0.28, 0.48, 12, false)

	// Two intersecting groin-vault barrel shells (Z-axis and X-axis).
	mctcAddBarrelVaultShell(&bufs.stone, 0, springY, -outerHalf, outerHalf, archR, 0.26, 12)
	// Transverse crown slab & diagonal groin ribs.
	diagSpan := math.Sqrt2 * halfSpan
	diagSegs := 12
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < diagSegs; i++ {
			a0 := math.Pi * float64(i) / float64(diagSegs)
			a1 := math.Pi * float64(i+1) / float64(diagSegs)
			am := 0.5 * (a0 + a1)
			rMid := diagSpan + 0.08
			chord := 2.0 * rMid * math.Sin(0.5*(a1-a0)) * 1.06
			ca, sa := math.Cos(am), math.Sin(am)
			// Diagonal axis along (1, 0, sign)/sqrt(2).
			dx := ca / math.Sqrt2
			dz := sign * ca / math.Sqrt2
			pos := mctcVec3(rMid*dx, springY+archR*sa, rMid*dz)
			tangent := mctcNormalize(mctcVec3(-sa/math.Sqrt2, ca*(archR/rMid), -sign*sa/math.Sqrt2))
			perp := mctcNormalize(mctcVec3(-sign/math.Sqrt2, 0, 1/math.Sqrt2))
			normal := mctcNormalize(mctcCross(perp, tangent))
			bufs.stone.addOrientedBox(pos, tangent, normal, perp, chord, 0.22, 0.24)
		}
	}
	// Carved central keystone boss.
	bufs.stone.addCylinder(mctcVec3(0, springY+archR-0.18, 0), mctcVec3(0, springY+archR+0.22, 0), 0.34, 0.42, 8, true, true)

	// Optional extra corridor stubs along ±Z when bays > 1.
	extraBays := opts.Bays - 1
	if extraBays > 0 {
		stubLen := 2.2
		for e := 0; e < extraBays; e++ {
			dir := 1.0
			stepIdx := e/2 + 1
			if e%2 == 1 {
				dir = -1.0
			}
			z0 := dir * (outerHalf + float64(stepIdx-1)*stubLen)
			z1 := dir * (outerHalf + float64(stepIdx)*stubLen)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			cz := 0.5 * (z0 + z1)
			mctcAddFlagstoneFloor(&bufs.floor, -outerHalf, outerHalf, z0, z1, 0, floorThick, rng)
			mctcAddBarrelVaultShell(&bufs.stone, 0, springY, z0, z1, archR, 0.28, 12)
			mctcAddSideLoculus(bufs, -halfSpan, floorThick, cz, stubLen, springY, pierSize, -1, opts.Alcoves, opts.Lit, rng)
			mctcAddSideLoculus(bufs, halfSpan, floorThick, cz, stubLen, springY, pierSize, 1, opts.Alcoves, opts.Lit, rng)
			ribZ := z1
			if dir < 0 {
				ribZ = z0
			}
			mctcAddArchRib(&bufs.stone, 0, springY, ribZ, archR-0.10, 0.24, 0.28, 12, true)
		}
	}

	if opts.Gate {
		mctcAddPortcullisGate(&bufs.iron, 0, floorThick, outerHalf-0.14, span-0.20, springY+archR-floorThick-0.16)
	}
}

// mctcBuildSarcophagus generates an arched burial vault housing a carved stone sarcophagus
// behind a wrought-iron portcullis gate.
func mctcBuildSarcophagus(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	innerW := 3.6
	halfW := innerW * 0.5
	wallThick := 0.62
	floorThick := 0.14
	springY := 2.30
	chamberLen := 3.8 + float64(opts.Bays-1)*1.4
	zBack := -chamberLen * 0.5
	zFront := chamberLen * 0.5

	// Flagstone floor.
	mctcAddFlagstoneFloor(&bufs.floor, -halfW-wallThick, halfW+wallThick, zBack-0.45, zFront, 0, floorThick, rng)

	// Rear solid apse wall with decorative blind arch.
	bufs.stone.addBox(0, floorThick+(springY+halfW-floorThick)*0.5, zBack-0.22, innerW+wallThick*2, springY+halfW-floorThick, 0.46)
	mctcAddArchRib(&bufs.stone, 0, springY, zBack+0.08, halfW-0.12, 0.26, 0.30, 12, true)

	// Barrel vault ceiling.
	mctcAddBarrelVaultShell(&bufs.stone, 0, springY, zBack, zFront, halfW, 0.34, 14)

	// Side walls with loculi niches.
	nicheBays := opts.Bays
	if nicheBays < 1 {
		nicheBays = 1
	}
	segLen := chamberLen / float64(nicheBays)
	for b := 0; b < nicheBays; b++ {
		cz := zBack + (float64(b)+0.5)*segLen
		mctcAddSideLoculus(bufs, -halfW, floorThick, cz, segLen, springY, wallThick, -1, opts.Alcoves, opts.Lit, rng)
		mctcAddSideLoculus(bufs, halfW, floorThick, cz, segLen, springY, wallThick, 1, opts.Alcoves, opts.Lit, rng)
	}

	// Front portal pilasters and arch rib.
	for _, side := range []float64{-1, 1} {
		px := side * (halfW - 0.10)
		bufs.stone.addBox(px, floorThick+(springY-floorThick)*0.5, zFront-0.18, 0.26, springY-floorThick, 0.36)
		bufs.stone.addBox(px, floorThick+0.12, zFront-0.18, 0.34, 0.24, 0.44)
		bufs.stone.addBox(px, springY-0.08, zFront-0.18, 0.36, 0.16, 0.46)
	}
	mctcAddArchRib(&bufs.stone, 0, springY, zFront-0.18, halfW-0.14, 0.28, 0.36, 12, true)

	// Stepped stone dais in the center of the alcove.
	daisZ := zBack + chamberLen*0.44
	bufs.stone.addBox(0, floorThick+0.10, daisZ, 1.95, 0.20, 2.75)
	bufs.stone.addBox(0, floorThick+0.26, daisZ, 1.55, 0.12, 2.35)
	sarcBaseY := floorThick + 0.32

	// Carved stone sarcophagus body.
	sarcW, sarcH, sarcL := 1.06, 0.78, 2.08
	// Molded base footing.
	bufs.stone.addBox(0, sarcBaseY+0.07, daisZ, sarcW+0.14, 0.14, sarcL+0.14)
	// Main stone coffin chest.
	bufs.stone.addBox(0, sarcBaseY+0.14+sarcH*0.5, daisZ, sarcW, sarcH, sarcL)
	// Corner fluted pilasters on the coffin.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bufs.stone.addBox(sx*(sarcW*0.5+0.02), sarcBaseY+0.14+sarcH*0.5, daisZ+sz*(sarcL*0.5+0.02), 0.12, sarcH+0.02, 0.12)
		}
		// Wrought-iron carrying rings on the sides.
		for _, rz := range []float64{-0.52, 0.52} {
			bufs.iron.addBox(sx*(sarcW*0.5+0.03), sarcBaseY+0.14+sarcH*0.55, daisZ+rz, 0.05, 0.14, 0.14)
			bufs.iron.addCylinder(
				mctcVec3(sx*(sarcW*0.5+0.06), sarcBaseY+0.14+sarcH*0.48, daisZ+rz-0.06),
				mctcVec3(sx*(sarcW*0.5+0.06), sarcBaseY+0.14+sarcH*0.48, daisZ+rz+0.06),
				0.022, 0.022, 6, true, true)
		}
	}

	// Beveled gabled stone sarcophagus lid.
	lidY := sarcBaseY + 0.14 + sarcH
	bufs.stone.addBox(0, lidY+0.05, daisZ, sarcW+0.16, 0.10, sarcL+0.16)
	bufs.stone.addBox(0, lidY+0.14, daisZ, sarcW*0.86, 0.10, sarcL*0.92)
	bufs.stone.addBox(0, lidY+0.22, daisZ, sarcW*0.64, 0.08, sarcL*0.84)
	// Raised carved cross relief on top of lid.
	bufs.stone.addBox(0, lidY+0.28, daisZ, 0.12, 0.05, sarcL*0.62)
	bufs.stone.addBox(0, lidY+0.28, daisZ-0.28, 0.46, 0.05, 0.12)

	// Flanking wall sconces and dais vigil candles.
	mctcAddWallSconce(&bufs.iron, &bufs.flame, -halfW+0.04, 1.85, daisZ, 1, opts.Lit)
	mctcAddWallSconce(&bufs.iron, &bufs.flame, halfW-0.04, 1.85, daisZ, -1, opts.Lit)
	if opts.Lit {
		mctcAddCandleCluster(&bufs.bone, &bufs.flame, -0.78, floorThick+0.20, daisZ+1.16, 3, true, rng)
		mctcAddCandleCluster(&bufs.bone, &bufs.flame, 0.78, floorThick+0.20, daisZ+1.16, 3, true, rng)
	}

	if opts.Gate {
		mctcAddPortcullisGate(&bufs.iron, 0, floorThick, zFront-0.18, innerW-0.30, springY+halfW-floorThick-0.18)
	}
}

// mctcBuildStairs generates a descending vaulted stone catacomb staircase.
func mctcBuildStairs(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	innerW := 2.8
	halfW := innerW * 0.5
	wallThick := 0.58
	stepsPerBay := 6
	stepRun := 0.38
	stepRise := 0.20
	bayLen := float64(stepsPerBay) * stepRun
	bayDrop := float64(stepsPerBay) * stepRise
	totalSteps := opts.Bays * stepsPerBay
	totalLen := float64(totalSteps) * stepRun
	totalDrop := float64(totalSteps) * stepRise
	zStart := -totalLen * 0.5
	landingLen := 1.10
	springOffset := 2.05

	// Top landing at zStart - landingLen .. zStart, height = totalDrop + 0.14.
	topY := totalDrop + 0.14
	bufs.floor.addBox(0, topY*0.5, zStart-landingLen*0.5, innerW+0.02, topY, landingLen)
	mctcAddFlagstoneFloor(&bufs.floor, -halfW, halfW, zStart-landingLen, zStart, topY-0.12, 0.12, rng)

	// Stepped descending treads supported by solid masonry beneath down to y = 0.
	for i := 0; i < totalSteps; i++ {
		z0 := zStart + float64(i)*stepRun
		z1 := z0 + stepRun
		cz := 0.5 * (z0 + z1)
		treadTop := totalDrop - float64(i+1)*stepRise + 0.14
		wear := rng.rangeF(-0.008, 0.008)
		h := math.Max(0.10, treadTop+wear)
		// Solid stair foundation block.
		bufs.floor.addBox(0, h*0.5, cz, innerW+0.02, h, stepRun+0.01)
		// Worn stone tread nosing cap.
		bufs.floor.addBox(0, h+0.02, cz+0.015, innerW-0.06, 0.045, stepRun+0.03)
	}

	// Bottom landing at zStart + totalLen .. zStart + totalLen + landingLen.
	zEnd := zStart + totalLen
	mctcAddFlagstoneFloor(&bufs.floor, -halfW-wallThick, halfW+wallThick, zEnd, zEnd+landingLen, 0, 0.14, rng)

	// Stepped side walls, barrel vault segments, arch ribs, and wall sconces per bay.
	for b := 0; b < opts.Bays; b++ {
		bz0 := zStart + float64(b)*bayLen
		bz1 := bz0 + bayLen
		if b == 0 {
			bz0 -= landingLen
		}
		if b == opts.Bays-1 {
			bz1 += landingLen
		}
		bcz := 0.5 * (bz0 + bz1)
		bLen := bz1 - bz0
		bayBaseY := totalDrop - float64(b+1)*bayDrop + 0.14
		baySpringY := totalDrop - float64(b)*bayDrop + springOffset

		// Side walls extending from y=0 to baySpringY.
		for _, side := range []float64{-1, 1} {
			wx := side * (halfW + wallThick*0.5)
			bufs.stone.addBox(wx, baySpringY*0.5, bcz, wallThick, baySpringY, bLen)
			// Stringer curb along stairs.
			bufs.stone.addBox(side*(halfW-0.08), bayBaseY+0.45, bcz, 0.16, 0.36, bLen)
		}

		// Stepped barrel vault segment overhead.
		mctcAddBarrelVaultShell(&bufs.stone, 0, baySpringY, bz0, bz1, halfW, 0.30, 12)
		// Transverse arch rib at the head of each bay.
		mctcAddArchRib(&bufs.stone, 0, baySpringY, bz0+0.16, halfW-0.12, 0.24, 0.30, 12, true)

		// Wall sconce along stair wall.
		sconceY := totalDrop - (float64(b)+0.5)*bayDrop + 1.75
		mctcAddWallSconce(&bufs.iron, &bufs.flame, -halfW+0.04, sconceY, bcz, 1, opts.Lit)
		mctcAddWallSconce(&bufs.iron, &bufs.flame, halfW-0.04, sconceY, bcz, -1, opts.Lit)

		if opts.Alcoves {
			// Niche ledge with skulls/urns at stair midpoint.
			shelfY := totalDrop - (float64(b)+0.5)*bayDrop + 1.15
			bufs.stone.addBox(-halfW+0.12, shelfY, bcz, 0.24, 0.08, 0.72)
			mctcAddSkull(&bufs.bone, -halfW+0.12, shelfY+0.12, bcz-0.18, 0.082, math.Pi*0.5)
			mctcAddUrn(&bufs.bone, -halfW+0.12, shelfY+0.04, bcz+0.18, 0.095, 0.28)
		}
	}
	// Final arch rib at the bottom portal.
	mctcAddArchRib(&bufs.stone, 0, springOffset, zEnd+landingLen-0.16, halfW-0.12, 0.24, 0.30, 12, true)

	if opts.Gate {
		mctcAddPortcullisGate(&bufs.iron, 0, topY, zStart-landingLen+0.18, innerW-0.24, springOffset+halfW-0.20)
	}
}

// mctcBuildCollapsed generates a partially caved-in catacomb tunnel choked with fallen rubble
// and shattered arch ribs.
func mctcBuildCollapsed(opts mctcOptions, rng *mctcRNG, bufs *mctcBuffers) {
	bayLen := 3.0
	innerW := 3.2
	halfW := innerW * 0.5
	wallThick := 0.65
	floorThick := 0.14
	springY := 2.15
	totalLen := float64(opts.Bays) * bayLen
	zStart := -totalLen * 0.5

	// Grounded flagstone floor.
	mctcAddFlagstoneFloor(&bufs.floor, -halfW-wallThick, halfW+wallThick, zStart, zStart+totalLen, 0, floorThick, rng)

	// Intact front portion vs collapsed rear portion.
	intactBays := opts.Bays / 2
	if intactBays < 1 && opts.Bays > 1 {
		intactBays = 1
	}

	for b := 0; b < opts.Bays; b++ {
		bz0 := zStart + float64(b)*bayLen
		bz1 := bz0 + bayLen
		cz := 0.5 * (bz0 + bz1)

		if b < intactBays {
			// Intact bay with barrel vault, loculi, and sconces.
			mctcAddBarrelVaultShell(&bufs.stone, 0, springY, bz0, bz1, halfW, 0.34, 14)
			mctcAddSideLoculus(bufs, -halfW, floorThick, cz, bayLen, springY, wallThick, -1, opts.Alcoves, opts.Lit, rng)
			mctcAddSideLoculus(bufs, halfW, floorThick, cz, bayLen, springY, wallThick, 1, opts.Alcoves, opts.Lit, rng)
			mctcAddArchRib(&bufs.stone, 0, springY, bz0+0.15, halfW-0.14, 0.24, 0.30, 12, true)
			mctcAddWallSconce(&bufs.iron, &bufs.flame, -halfW+0.04, 1.72, cz, 1, opts.Lit)
			mctcAddWallSconce(&bufs.iron, &bufs.flame, halfW-0.04, 1.72, cz, -1, opts.Lit)
		} else {
			// Cracked partial side walls (shorter and jagged).
			leftH := springY * rng.rangeF(0.65, 0.92)
			rightH := springY * rng.rangeF(0.58, 0.88)
			bufs.stone.addBox(-halfW-wallThick*0.5, floorThick+leftH*0.5, cz, wallThick, leftH, bayLen)
			bufs.stone.addBox(halfW+wallThick*0.5, floorThick+rightH*0.5, cz, wallThick, rightH, bayLen)

			// Broken jagged arch rib stubs jutting from both walls.
			for _, side := range []float64{-1, 1} {
				for seg := 0; seg < 4; seg++ {
					ang := float64(seg) * (math.Pi / 12.0)
					if side < 0 {
						ang = math.Pi - ang
					}
					rMid := halfW
					pos := mctcVec3(rMid*math.Cos(ang), springY+rMid*math.Sin(ang), bz0+0.25)
					tangent := mctcVec3(-math.Sin(ang), math.Cos(ang), 0)
					radial := mctcVec3(math.Cos(ang), math.Sin(ang), 0)
					bufs.stone.addOrientedBox(pos, tangent, radial, mctcVec3(0, 0, 1), 0.48, 0.26, 0.32)
				}
			}

			// Massive rubble mound choking the tunnel passage.
			moundZ := cz + bayLen*0.10
			bufs.stone.addEllipsoid(0, floorThick+0.42, moundZ, halfW*0.96, 0.85, bayLen*0.46, 5, 10)

			// Fallen stone slabs, broken voussoirs, and angular rubble blocks.
			blockCount := 18
			for k := 0; k < blockCount; k++ {
				bx := rng.rangeF(-halfW+0.25, halfW-0.25)
				bz := rng.rangeF(bz0+0.25, bz1-0.25)
				distCenter := math.Abs(bx) / halfW
				by := floorThick + rng.rangeF(0.18, 1.35*(1.0-0.45*distCenter))
				sx := rng.rangeF(0.32, 0.82)
				sy := rng.rangeF(0.22, 0.56)
				sz := rng.rangeF(0.28, 0.78)
				yaw := rng.rangeF(0, 2*math.Pi)
				pitch := rng.rangeF(-0.55, 0.55)
				ux := mctcVec3(math.Cos(yaw)*math.Cos(pitch), math.Sin(pitch), math.Sin(yaw)*math.Cos(pitch))
				uy := mctcVec3(-math.Cos(yaw)*math.Sin(pitch), math.Cos(pitch), -math.Sin(yaw)*math.Sin(pitch))
				uz := mctcNormalize(mctcCross(ux, uy))
				bufs.stone.addOrientedBox(mctcVec3(bx, by, bz), ux, uy, uz, sx, sy, sz)
			}

			// Scattered skulls and broken bones spilled onto the rubble.
			if opts.Alcoves {
				for k := 0; k < 5; k++ {
					sx := rng.rangeF(-halfW+0.35, halfW-0.35)
					sz := rng.rangeF(bz0+0.30, bz1-0.30)
					sy := floorThick + rng.rangeF(0.14, 0.92)
					mctcAddSkull(&bufs.bone, sx, sy, sz, 0.088, rng.rangeF(0, 2*math.Pi))
				}
			}
		}
	}

	// Front portal arch rib at zStart.
	mctcAddArchRib(&bufs.stone, 0, springY, zStart+0.15, halfW-0.14, 0.24, 0.30, 12, true)

	if opts.Gate {
		mctcAddPortcullisGate(&bufs.iron, 0, floorThick, zStart+0.18, innerW-0.28, springY+halfW-floorThick-0.18)
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mctcBuild(opts mctcOptions) (*scenemodel.Built, mctcReport, error) {
	rng := mctcNewRNG(opts.Seed)
	bufs := &mctcBuffers{}

	switch opts.Preset {
	case mctcPresetCorridor:
		mctcBuildCorridor(opts, rng, bufs)
	case mctcPresetOssuary:
		mctcBuildOssuary(opts, rng, bufs)
	case mctcPresetCrossroad:
		mctcBuildCrossroad(opts, rng, bufs)
	case mctcPresetSarcophagus:
		mctcBuildSarcophagus(opts, rng, bufs)
	case mctcPresetStairs:
		mctcBuildStairs(opts, rng, bufs)
	case mctcPresetCollapsed:
		mctcBuildCollapsed(opts, rng, bufs)
	default:
		return nil, mctcReport{}, fmt.Errorf("gen mesh catacombs: unknown style %q", opts.Preset)
	}

	pal := mctcFinishPalette(opts.Finish)
	type mctcSlot struct {
		name      string
		buf       *mctcMeshBuf
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mctcSlot{
		{name: "catacombs_stone", buf: &bufs.stone, color: pal.stoneColor, roughness: pal.stoneRough, metallic: 0.0},
		{name: "catacombs_floor", buf: &bufs.floor, color: pal.floorColor, roughness: pal.floorRough, metallic: 0.0},
		{name: "catacombs_bone", buf: &bufs.bone, color: pal.boneColor, roughness: pal.boneRough, metallic: 0.0},
		{name: "catacombs_iron", buf: &bufs.iron, color: pal.ironColor, roughness: pal.ironRough, metallic: pal.ironMetal},
		{name: "catacombs_flame", buf: &bufs.flame, color: pal.flameColor, roughness: 0.20, metallic: 0.0, emissive: pal.flameEmissive},
	}

	// Ground cleanly onto y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.buf.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	scaleF := float32(opts.Scale)
	shiftY := float32(-minY)
	for _, sl := range slots {
		for i := range sl.buf.positions {
			v := sl.buf.positions[i]
			sl.buf.positions[i] = math3d.Vec3{
				X: v.X * scaleF,
				Y: (v.Y + shiftY) * scaleF,
				Z: v.Z * scaleF,
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.buf.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.buf.positions,
				Normals:   sl.buf.normals,
				UVs:       sl.buf.uvs,
				Indices:   authorwinding.FaceOutward(sl.buf.positions, sl.buf.normals, sl.buf.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("catacombs")
	if err := root.AddChild(node); err != nil {
		return nil, mctcReport{}, fmt.Errorf("gen mesh catacombs: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"catacombs": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "catacombs",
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

	rep := mctcReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Bays:      opts.Bays,
		Alcoves:   opts.Alcoves,
		Gate:      opts.Gate,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mctcCleanVec3(bMin),
		BoundsMax: mctcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mctcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcatacombs-*.tmp")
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

func mctcWriteGLB(outPath string, opts mctcOptions) (mctcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mctcReport{}, errors.New("gen mesh catacombs: output path is required")
	}
	built, rep, err := mctcBuild(opts)
	if err != nil {
		return mctcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctcReport{}, fmt.Errorf("gen mesh catacombs: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctcReport{}, fmt.Errorf("gen mesh catacombs: mkdir: %w", err)
	}
	if err := mctcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctcReport{}, fmt.Errorf("gen mesh catacombs: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
