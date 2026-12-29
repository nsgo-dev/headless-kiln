package meshso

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

var MeshsolartowerCommand = &clikit.Command{
	Name:    "meshsolartower",
	Summary: "Generate procedural concentrated solar power tower, heliostat field, colony solar mast, parabolic trough, sun-beacon, and ruined solar spire GLBs",
	Define:  msltwDefine,
}

const (
	msltwDefaultPreset  = "csp"
	msltwDefaultFinish  = "concrete"
	msltwDefaultScale   = 1.0
	msltwDefaultMirrors = 12
	msltwDefaultGlow    = true
	msltwDefaultSeed    = int64(1)

	msltwMinMirrors = 4
	msltwMaxMirrors = 16

	msltwEmissiveScale = float32(4.2)
)

type msltwOptions struct {
	Preset  string
	Scale   float64
	Mirrors int
	Glow    bool
	Finish  string
	Seed    int64
}

type msltwReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Mirrors     int        `json:"mirrors"`
	Glow        bool       `json:"glow"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
	Bytes       int        `json:"bytes,omitempty"`
}

type msltwResult struct {
	clikit.Result
	msltwReport
}

func msltwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		mirrors int
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msltwDefaultPreset, "solar tower `style`: csp, heliostat, colony, parabolic, beacon, or ruined")
	fs.Float64Var(&scale, "scale", msltwDefaultScale, "uniform `scale` factor (> 0)")
	fs.IntVar(&mirrors, "mirrors", msltwDefaultMirrors, "number of heliostat mirror `panels` (4..16)")
	fs.BoolVar(&glow, "lit", msltwDefaultGlow, "include emissive superheated thermal receiver crown")
	fs.StringVar(&finish, "finish", msltwDefaultFinish, "architectural surface `finish`: concrete, steel, mars, rusted, or scifi")
	fs.Int64Var(&seed, "seed", msltwDefaultSeed, "deterministic PRNG `seed` for panel and damage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh solartower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh solartower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "csp", "heliostat", "colony", "parabolic", "beacon", "ruined":
		default:
			return clikit.Usagef("-style must be csp, heliostat, colony, parabolic, beacon, or ruined, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "concrete", "steel", "mars", "rusted", "scifi":
		default:
			return clikit.Usagef("-finish must be concrete, steel, mars, rusted, or scifi, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if mirrors < msltwMinMirrors || mirrors > msltwMaxMirrors {
			return clikit.Usagef("-mirrors must be in [%d, %d], got %d", msltwMinMirrors, msltwMaxMirrors, mirrors)
		}

		opts := msltwOptions{
			Preset:  preset,
			Scale:   scale,
			Mirrors: mirrors,
			Glow:    glow,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := msltwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msltwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsolartower"},
			msltwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, mirrors=%d, glow=%t, verts=%d, tris=%d, submeshes=%d, %d bytes)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Mirrors, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG (splitmix64 / xorshift64*)
// ---------------------------------------------------------------------------

type msltwRNG struct {
	state uint64
}

func msltwNewRNG(seed int64) *msltwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &msltwRNG{state: s}
}

func (r *msltwRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msltwRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *msltwRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Material slots & palette
// ---------------------------------------------------------------------------

type msltwMatSlot int

const (
	msltwMatTower msltwMatSlot = iota
	msltwMatReceiver
	msltwMatMirror
	msltwMatPV
	msltwMatSteel
	msltwMatPad
	msltwMatAccent
	msltwMatCount
)

type msltwPalette struct {
	tower       [3]float64
	towerRough  float32
	towerMetal  float32
	steel       [3]float64
	steelRough  float32
	steelMetal  float32
	pad         [3]float64
	padRough    float32
	accent      [3]float64
	accentRough float32
	accentMetal float32
	receiver    [3]float64
	mirror      [3]float64
	mirrorRough float32
	pv          [3]float64
}

func msltwSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msltwLinRGB(r, g, b float64) [3]float64 {
	return [3]float64{msltwSRGBToLinear(r), msltwSRGBToLinear(g), msltwSRGBToLinear(b)}
}

func msltwPaletteForFinish(finish string) msltwPalette {
	p := msltwPalette{
		tower:       msltwLinRGB(0.76, 0.73, 0.67),
		towerRough:  0.84,
		towerMetal:  0.04,
		steel:       msltwLinRGB(0.32, 0.35, 0.38),
		steelRough:  0.36,
		steelMetal:  0.84,
		pad:         msltwLinRGB(0.62, 0.56, 0.46),
		padRough:    0.90,
		accent:      msltwLinRGB(0.84, 0.66, 0.24),
		accentRough: 0.28,
		accentMetal: 0.78,
		receiver:    msltwLinRGB(1.00, 0.86, 0.54),
		mirror:      msltwLinRGB(0.90, 0.94, 0.97),
		mirrorRough: 0.07,
		pv:          msltwLinRGB(0.08, 0.14, 0.30),
	}

	switch finish {
	case "steel":
		p.tower = msltwLinRGB(0.62, 0.66, 0.70)
		p.towerRough = 0.32
		p.towerMetal = 0.86
		p.steel = msltwLinRGB(0.24, 0.27, 0.31)
		p.pad = msltwLinRGB(0.48, 0.50, 0.52)
		p.accent = msltwLinRGB(0.88, 0.52, 0.14)
	case "mars":
		p.tower = msltwLinRGB(0.82, 0.78, 0.74)
		p.towerRough = 0.56
		p.towerMetal = 0.28
		p.steel = msltwLinRGB(0.36, 0.30, 0.28)
		p.pad = msltwLinRGB(0.64, 0.33, 0.22)
		p.padRough = 0.92
		p.accent = msltwLinRGB(0.90, 0.44, 0.16)
		p.pv = msltwLinRGB(0.07, 0.12, 0.26)
	case "rusted":
		p.tower = msltwLinRGB(0.56, 0.46, 0.38)
		p.towerRough = 0.90
		p.towerMetal = 0.14
		p.steel = msltwLinRGB(0.42, 0.24, 0.16)
		p.steelRough = 0.74
		p.steelMetal = 0.48
		p.pad = msltwLinRGB(0.58, 0.48, 0.36)
		p.accent = msltwLinRGB(0.66, 0.38, 0.18)
		p.accentRough = 0.65
		p.mirror = msltwLinRGB(0.72, 0.74, 0.72)
		p.mirrorRough = 0.28
	case "scifi":
		p.tower = msltwLinRGB(0.84, 0.87, 0.91)
		p.towerRough = 0.26
		p.towerMetal = 0.62
		p.steel = msltwLinRGB(0.18, 0.21, 0.26)
		p.steelRough = 0.28
		p.steelMetal = 0.90
		p.pad = msltwLinRGB(0.30, 0.33, 0.38)
		p.padRough = 0.62
		p.accent = msltwLinRGB(0.20, 0.76, 0.92)
		p.accentRough = 0.22
		p.accentMetal = 0.85
		p.receiver = msltwLinRGB(0.96, 0.92, 0.74)
	}
	return p
}

// ---------------------------------------------------------------------------
// Mesh builder & geometry primitives
// ---------------------------------------------------------------------------

type msltwBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msltwBuilder struct {
	buckets [msltwMatCount]*msltwBucket
}

func msltwNewBuilder(opts msltwOptions) *msltwBuilder {
	pal := msltwPaletteForFinish(opts.Finish)

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive bool) *msltwBucket {
		mat := scenemodel.Material{
			Name:        name,
			DoubleSided: name == "solartower_mirror" || name == "solartower_steel", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
		if emissive {
			mat.Emissive = math3d.Vec3{
				X: float32(col[0]) * msltwEmissiveScale,
				Y: float32(col[1]) * msltwEmissiveScale,
				Z: float32(col[2]) * msltwEmissiveScale,
			}
		}
		return &msltwBucket{
			name:     name,
			material: mat,
		}
	}

	receiverCol := pal.receiver
	receiverRough := float32(0.14)
	receiverMetal := float32(0.08)
	if !opts.Glow {
		receiverCol = msltwLinRGB(0.14, 0.14, 0.16)
		receiverRough = 0.55
		receiverMetal = 0.42
	}

	b := &msltwBuilder{}
	b.buckets[msltwMatTower] = makeBucket("solartower_shaft", pal.tower, pal.towerRough, pal.towerMetal, false)
	b.buckets[msltwMatReceiver] = makeBucket("solartower_receiver", receiverCol, receiverRough, receiverMetal, opts.Glow)
	b.buckets[msltwMatMirror] = makeBucket("solartower_mirror", pal.mirror, pal.mirrorRough, 0.95, false)
	b.buckets[msltwMatPV] = makeBucket("solartower_pv_cell", pal.pv, 0.18, 0.35, false)
	b.buckets[msltwMatSteel] = makeBucket("solartower_steel", pal.steel, pal.steelRough, pal.steelMetal, false)
	b.buckets[msltwMatPad] = makeBucket("solartower_pad", pal.pad, pal.padRough, 0.04, false)
	b.buckets[msltwMatAccent] = makeBucket("solartower_accent", pal.accent, pal.accentRough, pal.accentMetal, false)
	return b
}

func msltwVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msltwNormalize(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(x * inv), Y: float32(y * inv), Z: float32(z * inv)}
}

func msltwCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msltwSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msltwAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func msltwMul(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func msltwUnit(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

// msltwAddQuad adds a CCW quad (v0, v1, v2, v3) with computed flat normal.
func (b *msltwBuilder) addQuad(slot msltwMatSlot, v0, v1, v2, v3 [3]float64, uScale, vScale float64) {
	bk := b.buckets[slot]
	e1 := msltwSub(v1, v0)
	e2 := msltwSub(v3, v0)
	c := msltwCross(e1, e2)
	n := msltwNormalize(c[0], c[1], c[2])

	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		msltwVec3(v0[0], v0[1], v0[2]),
		msltwVec3(v1[0], v1[1], v1[2]),
		msltwVec3(v2[0], v2[1], v2[2]),
		msltwVec3(v3[0], v3[1], v3[2]),
	)
	bk.normals = append(bk.normals, n, n, n, n)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
}

// addTri adds a single CCW triangle with computed flat normal.
func (b *msltwBuilder) addTri(slot msltwMatSlot, v0, v1, v2 [3]float64) {
	bk := b.buckets[slot]
	e1 := msltwSub(v1, v0)
	e2 := msltwSub(v2, v0)
	c := msltwCross(e1, e2)
	n := msltwNormalize(c[0], c[1], c[2])

	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		msltwVec3(v0[0], v0[1], v0[2]),
		msltwVec3(v1[0], v1[1], v1[2]),
		msltwVec3(v2[0], v2[1], v2[2]),
	)
	bk.normals = append(bk.normals, n, n, n)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (b *msltwBuilder) addBox(slot msltwMatSlot, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.addQuad(slot, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, sx, sy)
	// -Z back
	b.addQuad(slot, [3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, sx, sy)
	// +X right
	b.addQuad(slot, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, sz, sy)
	// -X left
	b.addQuad(slot, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, sz, sy)
	// +Y top
	b.addQuad(slot, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, sx, sz)
	// -Y bottom
	b.addQuad(slot, [3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, sx, sz)
}

// addOrientedBox adds a box centered at center with orthonormal local basis (ux, uy, uz) and extents (sx, sy, sz).
func (b *msltwBuilder) addOrientedBox(slot msltwMatSlot, center, ux, uy, uz [3]float64, sx, sy, sz float64) {
	hx := msltwMul(ux, sx*0.5)
	hy := msltwMul(uy, sy*0.5)
	hz := msltwMul(uz, sz*0.5)

	pt := func(ax, ay, az float64) [3]float64 {
		p := center
		p = msltwAdd(p, msltwMul(hx, ax))
		p = msltwAdd(p, msltwMul(hy, ay))
		p = msltwAdd(p, msltwMul(hz, az))
		return p
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// +uz
	b.addQuad(slot, p001, p101, p111, p011, sx, sy)
	// -uz
	b.addQuad(slot, p100, p000, p010, p110, sx, sy)
	// +ux
	b.addQuad(slot, p101, p100, p110, p111, sz, sy)
	// -ux
	b.addQuad(slot, p000, p001, p011, p010, sz, sy)
	// +uy
	b.addQuad(slot, p011, p111, p110, p010, sx, sz)
	// -uy
	b.addQuad(slot, p000, p100, p101, p001, sx, sz)
}

// addStrut adds a box-section beam connecting p0 to p1 with thickness w.
func (b *msltwBuilder) addStrut(slot msltwMatSlot, p0, p1 [3]float64, w float64) {
	d := msltwSub(p1, p0)
	length := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if length < 1e-6 {
		return
	}
	uy := msltwMul(d, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(uy[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	ux := msltwUnit(msltwCross(ref, uy))
	uz := msltwUnit(msltwCross(ux, uy))
	mid := msltwMul(msltwAdd(p0, p1), 0.5)
	b.addOrientedBox(slot, mid, ux, uy, uz, w, length, w)
}

// addFrustum adds a vertical tapered cylinder/frustum centered at (cx, cz) from y0 to y1.
func (b *msltwBuilder) addFrustum(slot msltwMatSlot, cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	bk := b.buckets[slot]
	height := y1 - y0
	slope := (r0 - r1) / height

	// Side ring
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := msltwVec3(cx+r0*c0, y0, cz+r0*s0)
		p10 := msltwVec3(cx+r0*c1, y0, cz+r0*s1)
		p11 := msltwVec3(cx+r1*c1, y1, cz+r1*s1)
		p01 := msltwVec3(cx+r1*c0, y1, cz+r1*s0)

		n0 := msltwNormalize(c0, slope, s0)
		n1 := msltwNormalize(c1, slope, s1)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v1 := float32(height)

		base := uint32(len(bk.positions))
		// Note: +angle in (cos, sin) goes from +X toward +Z (clockwise from +Y), so outward CCW is (p00, p01, p11, p10)
		bk.positions = append(bk.positions, p00, p01, p11, p10)
		bk.normals = append(bk.normals, n0, n0, n1, n1)
		bk.uvs = append(bk.uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: v1},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u1, Y: 0},
		)
		bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
	}

	if capTop && r1 > 1e-6 {
		centerIdx := uint32(len(bk.positions))
		bk.positions = append(bk.positions, msltwVec3(cx, y1, cz))
		bk.normals = append(bk.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		bk.uvs = append(bk.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(bk.positions))
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			bk.positions = append(bk.positions, msltwVec3(cx+r1*c, y1, cz+r1*s))
			bk.normals = append(bk.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			bk.uvs = append(bk.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			// CCW looking from +Y: center, next, current
			bk.indices = append(bk.indices, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if capBottom && r0 > 1e-6 {
		centerIdx := uint32(len(bk.positions))
		bk.positions = append(bk.positions, msltwVec3(cx, y0, cz))
		bk.normals = append(bk.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		bk.uvs = append(bk.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(bk.positions))
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			bk.positions = append(bk.positions, msltwVec3(cx+r0*c, y0, cz+r0*s))
			bk.normals = append(bk.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			bk.uvs = append(bk.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			// CCW looking from -Y: center, current, next
			bk.indices = append(bk.indices, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

// addTorusRing adds a horizontal circular ring (e.g. catwalk collar or golden collector ring).
func (b *msltwBuilder) addTorusRing(slot msltwMatSlot, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	bk := b.buckets[slot]
	for i := 0; i < majorSegs; i++ {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		cu0, su0 := math.Cos(u0), math.Sin(u0)
		cu1, su1 := math.Cos(u1), math.Sin(u1)

		for j := 0; j < minorSegs; j++ {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			cv0, sv0 := math.Cos(v0), math.Sin(v0)
			cv1, sv1 := math.Cos(v1), math.Sin(v1)

			pt := func(cu, su, cv, sv float64) (math3d.Vec3, math3d.Vec3) {
				r := majorR + minorR*cv
				p := msltwVec3(cx+r*cu, cy+minorR*sv, cz+r*su)
				n := msltwNormalize(cv*cu, sv, cv*su)
				return p, n
			}

			p00, n00 := pt(cu0, su0, cv0, sv0)
			p01, n01 := pt(cu0, su0, cv1, sv1)
			p11, n11 := pt(cu1, su1, cv1, sv1)
			p10, n10 := pt(cu1, su1, cv0, sv0)

			base := uint32(len(bk.positions))
			bk.positions = append(bk.positions, p00, p01, p11, p10)
			bk.normals = append(bk.normals, n00, n01, n11, n10)
			tu0, tu1 := float32(i)/float32(majorSegs), float32(i+1)/float32(majorSegs)
			tv0, tv1 := float32(j)/float32(minorSegs), float32(j+1)/float32(minorSegs)
			bk.uvs = append(bk.uvs,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addSphere adds a UV sphere centered at (cx, cy, cz) with radius r.
func (b *msltwBuilder) addSphere(slot msltwMatSlot, cx, cy, cz, r float64, rings, segs int) {
	if rings < 4 || segs < 6 || r <= 0 {
		return
	}
	bk := b.buckets[slot]
	for i := 0; i < rings; i++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for j := 0; j < segs; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(segs)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(segs)
			ct0, st0 := math.Cos(t0), math.Sin(t0)
			ct1, st1 := math.Cos(t1), math.Sin(t1)

			p00 := msltwVec3(cx+r*cp0*ct0, cy+r*sp0, cz+r*cp0*st0)
			p01 := msltwVec3(cx+r*cp1*ct0, cy+r*sp1, cz+r*cp1*st0)
			p11 := msltwVec3(cx+r*cp1*ct1, cy+r*sp1, cz+r*cp1*st1)
			p10 := msltwVec3(cx+r*cp0*ct1, cy+r*sp0, cz+r*cp0*st1)

			n00 := msltwNormalize(cp0*ct0, sp0, cp0*st0)
			n01 := msltwNormalize(cp1*ct0, sp1, cp1*st0)
			n11 := msltwNormalize(cp1*ct1, sp1, cp1*st1)
			n10 := msltwNormalize(cp0*ct1, sp0, cp0*st1)

			u0, u1 := float32(j)/float32(segs), float32(j+1)/float32(segs)
			v0, v1 := float32(i)/float32(rings), float32(i+1)/float32(rings)

			base := uint32(len(bk.positions))
			bk.positions = append(bk.positions, p00, p01, p11, p10)
			bk.normals = append(bk.normals, n00, n01, n11, n10)
			bk.uvs = append(bk.uvs,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addHeliostat adds a pedestal-mounted tracking heliostat mirror at (px, py, pz) aimed toward target.
// If broken is true, the mirror is tilted askew and may have a missing glass pane.
func (b *msltwBuilder) addHeliostat(px, py, pz float64, target [3]float64, panelW, panelH, pedH float64, broken bool, rng *msltwRNG) {
	// Concrete footing block
	b.addFrustum(msltwMatPad, px, pz, py, py+0.22, 0.36, 0.30, 8, true, true)

	// Steel pedestal post (possibly bent if broken)
	top := [3]float64{px, py + pedH, pz}
	if broken && rng != nil {
		top[0] += rng.rangeF(-0.22, 0.22)
		top[2] += rng.rangeF(-0.22, 0.22)
		top[1] -= rng.rangeF(0.05, 0.25)
		b.addStrut(msltwMatSteel, [3]float64{px, py + 0.18, pz}, top, 0.14)
	} else {
		b.addFrustum(msltwMatSteel, px, pz, py+0.18, py+pedH, 0.11, 0.09, 8, true, true)
	}

	// Azimuth-elevation actuator housing
	b.addBox(msltwMatSteel, top[0], top[1], top[2], 0.28, 0.22, 0.28)

	// Compute aiming normal: bisect vector to target and sun direction (high elevation sun)
	toTarget := msltwUnit(msltwSub(target, top))
	sunDir := msltwUnit([3]float64{0.32, 0.88, 0.35})
	normal := msltwUnit(msltwAdd(toTarget, sunDir))
	if broken && rng != nil {
		normal = msltwUnit([3]float64{
			normal[0] + rng.rangeF(-0.65, 0.65),
			math.Max(0.15, normal[1]+rng.rangeF(-0.45, 0.35)),
			normal[2] + rng.rangeF(-0.65, 0.65),
		})
	}

	worldUp := [3]float64{0, 1, 0}
	if math.Abs(normal[1]) > 0.96 {
		worldUp = [3]float64{1, 0, 0}
	}
	right := msltwUnit(msltwCross(worldUp, normal))
	up := msltwUnit(msltwCross(normal, right))

	// Backing frame slightly behind pivot along -normal
	frameCenter := msltwAdd(top, msltwMul(normal, 0.10))
	b.addOrientedBox(msltwMatSteel, frameCenter, right, up, normal, panelW+0.10, panelH+0.10, 0.07)

	// Horizontal & vertical structural backing ribs
	ribBack := msltwAdd(top, msltwMul(normal, 0.04))
	b.addOrientedBox(msltwMatSteel, ribBack, right, up, normal, panelW*0.92, 0.08, 0.08)
	b.addOrientedBox(msltwMatSteel, ribBack, right, up, normal, 0.08, panelH*0.92, 0.08)

	// Reflective silvered mirror surface (2x2 facets with thin seam)
	mirrorCenter := msltwAdd(top, msltwMul(normal, 0.15))
	if !broken || rng == nil || rng.float64() > 0.35 {
		facetW := panelW*0.48 - 0.02
		facetH := panelH*0.48 - 0.02
		for _, sx := range []float64{-1, 1} {
			for _, sy := range []float64{-1, 1} {
				if broken && rng != nil && rng.float64() < 0.38 {
					continue // shattered/missing mirror facet
				}
				fc := msltwAdd(mirrorCenter, msltwAdd(msltwMul(right, sx*(facetW*0.5+0.02)), msltwMul(up, sy*(facetH*0.5+0.02))))
				b.addOrientedBox(msltwMatMirror, fc, right, up, normal, facetW, facetH, 0.03)
			}
		}
	}
}

// addCatwalkRing adds a steel maintenance walkway with railing posts around a tower at height y.
func (b *msltwBuilder) addCatwalkRing(cx, cz, y, innerR, outerR float64, segs int) {
	b.addFrustum(msltwMatSteel, cx, cz, y-0.14, y, outerR, outerR, segs, true, true)
	b.addTorusRing(msltwMatSteel, cx, y+0.95, cz, outerR-0.05, 0.04, segs, 6)
	b.addTorusRing(msltwMatSteel, cx, y+0.50, cz, outerR-0.05, 0.03, segs, 6)

	postCount := segs / 2
	if postCount < 8 {
		postCount = 8
	}
	for i := 0; i < postCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(postCount)
		px := cx + (outerR-0.06)*math.Cos(a)
		pz := cz + (outerR-0.06)*math.Sin(a)
		b.addFrustum(msltwMatSteel, px, pz, y, y+0.98, 0.035, 0.035, 6, false, true)

		// Diagonal support knee brace under catwalk
		inX := cx + innerR*math.Cos(a)
		inZ := cz + innerR*math.Sin(a)
		b.addStrut(msltwMatSteel, [3]float64{inX, y - 0.85, inZ}, [3]float64{px, y - 0.10, pz}, 0.07)
	}
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// msltwBuildCSP builds a tall tapered concentrated-solar power tower with glowing molten-salt
// thermal receiver crown, radial heliostat mirror ring, and base control building.
func msltwBuildCSP(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Desert concrete foundation pad
	b.addFrustum(msltwMatPad, 0, 0, 0, 0.35, 13.5, 13.2, 24, true, true)

	// Flared architectural plinth
	b.addFrustum(msltwMatTower, 0, 0, 0.35, 2.2, 3.6, 2.55, 16, true, true)

	// Main tapered concrete tower shaft
	const shaftTop = 18.0
	b.addFrustum(msltwMatTower, 0, 0, 2.2, shaftTop, 2.45, 1.55, 16, false, true)

	// Architectural horizontal expansion bands along shaft
	for _, y := range []float64{5.5, 9.5, 13.5, 17.2} {
		t := (y - 2.2) / (shaftTop - 2.2)
		r := 2.45*(1-t) + 1.55*t
		b.addFrustum(msltwMatSteel, 0, 0, y-0.15, y+0.15, r+0.09, r+0.09, 16, true, true)
	}

	// 8 vertical structural ribs tapering up the shaft
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		c, s := math.Cos(a), math.Sin(a)
		p0 := [3]float64{2.48 * c, 2.0, 2.48 * s}
		p1 := [3]float64{1.58 * c, shaftTop, 1.58 * s}
		b.addStrut(msltwMatTower, p0, p1, 0.24)
	}

	// Observation / maintenance catwalk ring below receiver
	b.addCatwalkRing(0, 0, shaftTop, 1.52, 2.55, 20)

	// Superheated molten-salt thermal receiver crown (cylindrical tube array)
	const recY0 = 18.2
	const recY1 = 22.8
	b.addFrustum(msltwMatReceiver, 0, 0, recY0, recY1, 1.48, 1.48, 20, true, true)

	// Dark steel vertical structural mullions framing the glowing receiver panels
	for i := 0; i < 10; i++ {
		a := 2.0 * math.Pi * float64(i) / 10.0
		px := 1.54 * math.Cos(a)
		pz := 1.54 * math.Sin(a)
		b.addFrustum(msltwMatSteel, px, pz, recY0-0.1, recY1+0.1, 0.07, 0.07, 6, false, false)
	}
	// Upper and lower thermal expansion collars
	b.addTorusRing(msltwMatSteel, 0, recY0+0.15, 0, 1.56, 0.12, 20, 8)
	b.addTorusRing(msltwMatSteel, 0, recY1-0.15, 0, 1.56, 0.12, 20, 8)

	// Top thermal hood, maintenance crane ring, and aviation lightning mast
	b.addFrustum(msltwMatSteel, 0, 0, recY1, recY1+0.75, 1.85, 1.40, 16, true, true)
	b.addFrustum(msltwMatAccent, 0, 0, recY1+0.75, recY1+1.05, 1.10, 0.70, 16, true, true)
	b.addFrustum(msltwMatSteel, 0, 0, recY1+1.05, recY1+3.4, 0.10, 0.03, 8, false, true)
	b.addSphere(msltwMatReceiver, 0, recY1+3.45, 0, 0.14, 6, 10)

	// Base control building & thermal storage tank
	b.addBox(msltwMatTower, 4.6, 1.65, 0.0, 3.6, 2.6, 4.4)
	b.addBox(msltwMatSteel, 4.6, 3.05, 0.0, 3.85, 0.22, 4.65)
	b.addBox(msltwMatPV, 6.42, 1.85, 0.0, 0.08, 0.85, 2.8) // tinted control room window band
	b.addBox(msltwMatAccent, 4.6, 0.55, 2.25, 1.1, 0.4, 0.15)
	// Molten-salt thermal storage tanks on opposite side
	b.addFrustum(msltwMatSteel, -4.4, -1.6, 0.35, 3.2, 1.35, 1.35, 16, true, true)
	b.addFrustum(msltwMatSteel, -4.4, 1.6, 0.35, 3.2, 1.35, 1.35, 16, true, true)
	b.addStrut(msltwMatSteel, [3]float64{-4.4, 2.4, -1.6}, [3]float64{-2.2, 2.4, -0.6}, 0.22)
	b.addStrut(msltwMatSteel, [3]float64{-4.4, 2.4, 1.6}, [3]float64{-2.2, 2.4, 0.6}, 0.22)

	// Surrounding radial ring of heliostat mirrors aimed at the receiver crown
	target := [3]float64{0, (recY0 + recY1) * 0.5, 0}
	ringR := 10.6
	for i := 0; i < opts.Mirrors; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(opts.Mirrors)
		// Slight deterministic radial variation
		r := ringR + rng.rangeF(-0.35, 0.35)
		px := r * math.Cos(a)
		pz := r * math.Sin(a)
		b.addHeliostat(px, 0.35, pz, target, 2.3, 1.55, 1.65, false, rng)
	}
}

// msltwBuildHeliostat builds a dense concentric field of pedestal-mounted tracking heliostat mirrors
// aimed at a central focal pylon.
func msltwBuildHeliostat(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Graded gravel/concrete array pad
	b.addFrustum(msltwMatPad, 0, 0, 0, 0.25, 12.2, 12.0, 24, true, true)

	// Central focal pylon
	b.addFrustum(msltwMatPad, 0, 0, 0.25, 0.9, 1.4, 1.05, 12, true, true)
	b.addFrustum(msltwMatTower, 0, 0, 0.9, 8.6, 0.85, 0.55, 12, false, true)
	// Four guy-strut legs stabilizing the focal pylon
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		b.addStrut(msltwMatSteel,
			[3]float64{2.1 * math.Cos(a), 0.25, 2.1 * math.Sin(a)},
			[3]float64{0.65 * math.Cos(a), 4.8, 0.65 * math.Sin(a)},
			0.14)
	}
	// Focal target receiver globe & cooling collar
	b.addFrustum(msltwMatSteel, 0, 0, 8.6, 9.0, 1.05, 0.95, 16, true, true)
	b.addFrustum(msltwMatReceiver, 0, 0, 9.0, 10.6, 0.88, 0.88, 16, true, true)
	b.addFrustum(msltwMatSteel, 0, 0, 10.6, 11.1, 1.02, 0.50, 16, true, true)
	b.addFrustum(msltwMatAccent, 0, 0, 11.1, 12.4, 0.08, 0.03, 8, false, true)

	// Split mirrors across two staggered concentric rings
	target := [3]float64{0, 9.8, 0}
	innerCount := opts.Mirrors / 2
	if innerCount < 2 {
		innerCount = 2
	}
	outerCount := opts.Mirrors - innerCount

	for i := 0; i < innerCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(innerCount)
		r := 5.6 + rng.rangeF(-0.2, 0.2)
		b.addHeliostat(r*math.Cos(a), 0.25, r*math.Sin(a), target, 2.15, 1.45, 1.45, false, rng)
	}
	phase := math.Pi / float64(outerCount)
	for i := 0; i < outerCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(outerCount)
		r := 9.8 + rng.rangeF(-0.25, 0.25)
		b.addHeliostat(r*math.Cos(a), 0.25, r*math.Sin(a), target, 2.45, 1.65, 1.75, false, rng)
	}
}

// msltwBuildColony builds a compact Mars/sci-fi outpost deployable vertical solar-wing mast
// with 4 radial photovoltaic collector sails, armored battery base, and outrigger legs.
func msltwBuildColony(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Octagonal landing/outpost deck pad
	b.addFrustum(msltwMatPad, 0, 0, 0, 0.28, 5.4, 5.1, 8, true, true)

	// Armored octagonal battery & power-conditioning base
	b.addFrustum(msltwMatTower, 0, 0, 0.28, 2.15, 2.35, 2.05, 8, true, true)
	b.addFrustum(msltwMatSteel, 0, 0, 2.15, 2.45, 2.10, 1.75, 8, true, true)

	// 4 outrigger stabilizer legs with hydraulic pads & battery modules
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		c, s := math.Cos(a), math.Sin(a)
		// Footpad
		b.addFrustum(msltwMatSteel, 3.45*c, 3.45*s, 0.28, 0.55, 0.62, 0.48, 8, true, true)
		// Angled outrigger strut
		b.addStrut(msltwMatAccent, [3]float64{3.35 * c, 0.52, 3.35 * s}, [3]float64{1.95 * c, 1.85, 1.95 * s}, 0.24)
		// Battery cooling fin box on base face
		fa := float64(i) * math.Pi * 0.5
		fc, fs := math.Cos(fa), math.Sin(fa)
		b.addOrientedBox(msltwMatSteel, [3]float64{2.18 * fc, 1.18, 2.18 * fs},
			[3]float64{-fs, 0, fc}, [3]float64{0, 1, 0}, [3]float64{fc, 0, fs},
			1.10, 1.15, 0.35)
		b.addOrientedBox(msltwMatAccent, [3]float64{2.36 * fc, 1.55, 2.36 * fs},
			[3]float64{-fs, 0, fc}, [3]float64{0, 1, 0}, [3]float64{fc, 0, fs},
			0.80, 0.16, 0.08)
	}

	// Telescoping central mast (3 stepped segments)
	b.addFrustum(msltwMatSteel, 0, 0, 2.45, 5.2, 0.52, 0.44, 12, false, true)
	b.addFrustum(msltwMatTower, 0, 0, 5.2, 8.4, 0.38, 0.32, 12, false, true)
	b.addFrustum(msltwMatSteel, 0, 0, 8.4, 11.4, 0.26, 0.22, 12, false, true)

	// Collar hubs where the 4 radial solar sails deploy
	for _, hy := range []float64{4.2, 7.6, 10.6} {
		b.addFrustum(msltwMatAccent, 0, 0, hy-0.18, hy+0.18, 0.58, 0.58, 12, true, true)
	}

	// 4 radial deployable photovoltaic collector sails
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		radDir := [3]float64{math.Cos(a), 0, math.Sin(a)}
		tanDir := [3]float64{-math.Sin(a), 0, math.Cos(a)}
		// Cant sail slightly (18 deg) for sun capture
		pitch := 0.32
		sailNormal := msltwUnit(msltwAdd(msltwMul(tanDir, math.Cos(pitch)), [3]float64{0, math.Sin(pitch), 0}))
		sailUp := msltwUnit(msltwCross(radDir, sailNormal))

		// Deployment boom arm
		b.addStrut(msltwMatSteel,
			[3]float64{0.42 * radDir[0], 7.6, 0.42 * radDir[2]},
			[3]float64{4.65 * radDir[0], 7.6, 4.65 * radDir[2]},
			0.14)
		// Diagonal tension stays from upper and lower collars
		b.addStrut(msltwMatSteel,
			[3]float64{0.45 * radDir[0], 10.55, 0.45 * radDir[2]},
			[3]float64{3.6 * radDir[0], 7.75, 3.6 * radDir[2]},
			0.06)
		b.addStrut(msltwMatSteel,
			[3]float64{0.45 * radDir[0], 4.25, 0.45 * radDir[2]},
			[3]float64{3.6 * radDir[0], 7.45, 3.6 * radDir[2]},
			0.06)

		// Sail backing frame & segmented dark-blue PV cell arrays (3 panels per wing)
		wingCenter := [3]float64{2.75 * radDir[0], 7.6, 2.75 * radDir[2]}
		b.addOrientedBox(msltwMatSteel, wingCenter, radDir, sailUp, sailNormal, 3.85, 5.4, 0.08)
		for row := -1; row <= 1; row++ {
			for col := -1; col <= 1; col++ {
				pc := msltwAdd(wingCenter, msltwAdd(
					msltwMul(radDir, float64(col)*1.22),
					msltwMul(sailUp, float64(row)*1.72),
				))
				pcFront := msltwAdd(pc, msltwMul(sailNormal, 0.055))
				pcBack := msltwAdd(pc, msltwMul(sailNormal, -0.055))
				b.addOrientedBox(msltwMatPV, pcFront, radDir, sailUp, sailNormal, 1.12, 1.58, 0.03)
				b.addOrientedBox(msltwMatPV, pcBack, radDir, sailUp, sailNormal, 1.12, 1.58, 0.03)
			}
		}
	}

	// Top thermal beacon & communications receiver crown
	b.addFrustum(msltwMatSteel, 0, 0, 11.4, 11.75, 0.65, 0.52, 12, true, true)
	b.addFrustum(msltwMatReceiver, 0, 0, 11.75, 12.75, 0.44, 0.44, 12, true, true)
	b.addFrustum(msltwMatAccent, 0, 0, 12.75, 13.05, 0.50, 0.22, 12, true, true)
	b.addFrustum(msltwMatSteel, 0, 0, 13.05, 14.3, 0.05, 0.02, 6, false, true)

	// Auxiliary perimeter ground-mounted mirror boosters controlled by -mirrors
	auxCount := opts.Mirrors / 2
	if auxCount < 2 {
		auxCount = 2
	}
	target := [3]float64{0, 12.25, 0}
	for i := 0; i < auxCount; i++ {
		a := math.Pi/float64(auxCount) + 2.0*math.Pi*float64(i)/float64(auxCount)
		r := 6.6 + rng.rangeF(-0.15, 0.15)
		b.addHeliostat(r*math.Cos(a), 0.0, r*math.Sin(a), target, 1.5, 1.0, 1.1, false, rng)
	}
}

// msltwBuildParabolic builds a row of curved parabolic solar-trough mirror collectors
// with glowing central focal absorber tubes and a thermal manifold header.
func msltwBuildParabolic(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Number of parallel trough rows (derived from -mirrors: 4..16 -> 2..6 troughs)
	rows := (opts.Mirrors + 1) / 3
	if rows < 2 {
		rows = 2
	}
	if rows > 6 {
		rows = 6
	}

	const troughLen = 10.0
	const aperture = 3.2
	const focalLen = 1.05
	const spacing = 4.2
	const pivotY = 1.85

	totalW := float64(rows-1)*spacing + aperture + 2.6
	totalL := troughLen + 3.4

	// Desert concrete pad
	b.addBox(msltwMatPad, 0, 0.12, 0, totalW, 0.24, totalL)

	// Thermal header manifold pipe running along -Z end
	headerZ := -troughLen*0.5 - 0.85
	b.addBox(msltwMatSteel, 0, 0.85, headerZ, totalW-1.6, 0.30, 0.30)
	// End pump/control cabinet
	b.addBox(msltwMatTower, totalW*0.5-1.1, 1.15, headerZ, 1.5, 2.05, 1.35)
	b.addBox(msltwMatAccent, totalW*0.5-1.1, 2.22, headerZ, 1.58, 0.14, 1.42)

	// Build each parabolic trough collector
	tilt := 0.22 // slight sun-tracking roll angle
	ct, st := math.Cos(tilt), math.Sin(tilt)
	const curveSegs = 10

	for rIdx := 0; rIdx < rows; rIdx++ {
		cx := (float64(rIdx) - float64(rows-1)*0.5) * spacing
		rowTilt := tilt + rng.rangeF(-0.04, 0.04)
		ct, st = math.Cos(rowTilt), math.Sin(rowTilt)

		// Helper transforming local trough (lx, ly) around (cx, pivotY)
		xform := func(lx, ly, lz float64) [3]float64 {
			rx := lx*ct - ly*st
			ry := lx*st + ly*ct
			return [3]float64{cx + rx, pivotY + ry, lz}
		}

		// 3 A-frame support pylons along Z
		for _, pz := range []float64{-troughLen * 0.44, 0, troughLen * 0.44} {
			b.addBox(msltwMatPad, cx, 0.34, pz, 0.95, 0.22, 0.70)
			b.addStrut(msltwMatSteel, [3]float64{cx - 0.38, 0.42, pz}, [3]float64{cx, pivotY - 0.15, pz}, 0.14)
			b.addStrut(msltwMatSteel, [3]float64{cx + 0.38, 0.42, pz}, [3]float64{cx, pivotY - 0.15, pz}, 0.14)
			b.addBox(msltwMatSteel, cx, pivotY-0.12, pz, 0.32, 0.24, 0.32)
		}

		// Torque tube along underside of trough
		b.addStrut(msltwMatSteel, xform(0, -0.22, -troughLen*0.5), xform(0, -0.22, troughLen*0.5), 0.18)

		// Curved parabolic mirror facets: y = x^2 / (4 * focalLen)
		z0, z1 := -troughLen*0.5, troughLen*0.5
		for s := 0; s < curveSegs; s++ {
			t0 := -0.5 + float64(s)/float64(curveSegs)
			t1 := -0.5 + float64(s+1)/float64(curveSegs)
			x0, x1 := t0*aperture, t1*aperture
			y0 := (x0 * x0) / (4.0 * focalLen)
			y1 := (x1 * x1) / (4.0 * focalLen)

			// Front reflective face (concave upward)
			p00 := xform(x0, y0, z0)
			p01 := xform(x0, y0, z1)
			p11 := xform(x1, y1, z1)
			p10 := xform(x1, y1, z0)
			b.addQuad(msltwMatMirror, p00, p01, p11, p10, 1.0, troughLen*0.25)

			// Back steel shell slightly offset below parabola
			b00 := xform(x0, y0-0.08, z0)
			b01 := xform(x0, y0-0.08, z1)
			b11 := xform(x1, y1-0.08, z1)
			b10 := xform(x1, y1-0.08, z0)
			b.addQuad(msltwMatSteel, b10, b11, b01, b00, 1.0, troughLen*0.25)

			// End caps on the trough rim
			b.addQuad(msltwMatSteel, p00, p10, b10, b00, 0.5, 0.1)
			b.addQuad(msltwMatSteel, p11, p01, b01, b11, 0.5, 0.1)
		}

		// Glowing central focal absorber tube suspended along focal line (0, focalLen, z)
		fStart := xform(0, focalLen, -troughLen*0.5-0.15)
		fEnd := xform(0, focalLen, troughLen*0.5+0.15)
		b.addStrut(msltwMatReceiver, fStart, fEnd, 0.16)

		// Support brackets holding the focal absorber tube
		for _, bz := range []float64{-troughLen * 0.40, 0, troughLen * 0.40} {
			b.addStrut(msltwMatSteel, xform(0, 0.0, bz), xform(0, focalLen-0.06, bz), 0.06)
		}

		// Manifold connector riser from focal tube to header pipe
		b.addStrut(msltwMatSteel, fStart, [3]float64{cx, 0.85, headerZ}, 0.12)
	}
}

// msltwBuildBeacon builds an ancient/sci-fi desert sun-mirror tower with stepped plinth,
// golden parabolic collector rings, glowing solar lens core, and surrounding sun mirrors.
func msltwBuildBeacon(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Monumental stepped octagonal base plinth
	b.addFrustum(msltwMatPad, 0, 0, 0, 0.45, 9.8, 9.4, 8, true, true)
	b.addFrustum(msltwMatTower, 0, 0, 0.45, 1.35, 4.6, 4.1, 8, true, true)
	b.addFrustum(msltwMatTower, 0, 0, 1.35, 2.25, 3.6, 3.1, 8, true, true)
	b.addFrustum(msltwMatAccent, 0, 0, 2.25, 2.50, 3.2, 2.9, 8, true, true)

	// Fluted tapered spire shaft
	b.addFrustum(msltwMatTower, 0, 0, 2.50, 13.5, 2.45, 1.35, 8, false, true)
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi * 0.25
		c, s := math.Cos(a), math.Sin(a)
		b.addStrut(msltwMatAccent, [3]float64{2.50 * c, 2.45, 2.50 * s}, [3]float64{1.42 * c, 13.5, 1.42 * s}, 0.16)
	}

	// Decorative golden collar bands
	for _, y := range []float64{5.5, 9.0, 12.8} {
		t := (y - 2.5) / 11.0
		r := 2.45*(1-t) + 1.35*t
		b.addTorusRing(msltwMatAccent, 0, y, 0, r+0.12, 0.11, 16, 6)
	}

	// Upper cradle arms holding the suspended solar lens
	const lensY = 16.4
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		c, s := math.Cos(a), math.Sin(a)
		b.addStrut(msltwMatTower, [3]float64{1.35 * c, 13.2, 1.35 * s}, [3]float64{2.55 * c, 15.8, 2.55 * s}, 0.30)
		b.addStrut(msltwMatAccent, [3]float64{2.55 * c, 15.8, 2.55 * s}, [3]float64{1.90 * c, 19.2, 1.90 * s}, 0.22)
		b.addStrut(msltwMatAccent, [3]float64{1.90 * c, 19.2, 1.90 * s}, [3]float64{0, 20.6, 0}, 0.18)
	}

	// Nested golden parabolic collector rings around the lens
	b.addTorusRing(msltwMatAccent, 0, lensY-1.3, 0, 2.55, 0.18, 24, 8)
	b.addTorusRing(msltwMatMirror, 0, lensY-0.55, 0, 2.25, 0.12, 24, 8)
	b.addTorusRing(msltwMatAccent, 0, lensY+1.25, 0, 2.15, 0.15, 24, 8)

	// Glowing faceted solar lens core
	b.addSphere(msltwMatReceiver, 0, lensY, 0, 1.35, 10, 14)

	// Crown finial spire
	b.addFrustum(msltwMatAccent, 0, 0, 20.4, 22.6, 0.22, 0.03, 8, false, true)

	// Radial ring of sun-mirrors focusing upward onto the lens
	target := [3]float64{0, lensY, 0}
	for i := 0; i < opts.Mirrors; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(opts.Mirrors)
		r := 8.1 + rng.rangeF(-0.2, 0.2)
		b.addHeliostat(r*math.Cos(a), 0.45, r*math.Sin(a), target, 1.85, 1.35, 1.4, false, rng)
	}
}

// msltwBuildRuined builds a post-apocalyptic sand-blasted cracked solar receiver tower
// with jagged fractured crown, fallen rubble slabs, and tilted broken mirror panels.
func msltwBuildRuined(b *msltwBuilder, opts msltwOptions, rng *msltwRNG) {
	// Cracked desert concrete foundation pad
	b.addFrustum(msltwMatPad, 0, 0, 0, 0.30, 12.6, 12.2, 18, true, true)

	// Weathered concrete plinth
	b.addFrustum(msltwMatTower, 0, 0, 0.30, 2.1, 3.4, 2.5, 14, true, true)

	// Main shaft up to fracture line
	b.addFrustum(msltwMatTower, 0, 0, 2.1, 13.8, 2.40, 1.72, 14, false, true)

	// Jagged fractured upper wall segments (deterministic uneven heights)
	for i := 0; i < 10; i++ {
		a := 2.0 * math.Pi * float64(i) / 10.0
		if rng.float64() < 0.28 {
			continue // blasted-out gap in upper wall
		}
		segH := rng.rangeF(1.2, 3.4)
		px := 1.60 * math.Cos(a)
		pz := 1.60 * math.Sin(a)
		rad := [3]float64{math.Cos(a), 0, math.Sin(a)}
		tan := [3]float64{-math.Sin(a), 0, math.Cos(a)}
		b.addOrientedBox(msltwMatTower, [3]float64{px, 13.8 + segH*0.5, pz}, tan, [3]float64{0, 1, 0}, rad, 0.85, segH, 0.34)
		// Protruding bent steel rebar
		b.addStrut(msltwMatSteel,
			[3]float64{px, 13.8 + segH - 0.1, pz},
			[3]float64{px + rng.rangeF(-0.35, 0.35), 13.8 + segH + rng.rangeF(0.6, 1.4), pz + rng.rangeF(-0.35, 0.35)},
			0.06)
	}

	// Damaged catwalk ring (tilted slightly)
	b.addCatwalkRing(0.12, -0.08, 13.6, 1.65, 2.45, 16)

	// Tilted / partially collapsed receiver crown cage
	tiltUx := msltwUnit([3]float64{0.97, 0.22, 0.08})
	tiltUz := msltwUnit([3]float64{-0.08, -0.05, 0.99})
	tiltUy := msltwUnit(msltwCross(tiltUz, tiltUx))
	crownCenter := [3]float64{0.28, 16.5, -0.15}
	b.addOrientedBox(msltwMatReceiver, crownCenter, tiltUx, tiltUy, tiltUz, 2.15, 3.4, 2.15)
	// Bent steel cage bars around receiver
	for _, sx := range []float64{-1.15, 1.15} {
		for _, sz := range []float64{-1.15, 1.15} {
			p0 := msltwAdd(crownCenter, msltwAdd(msltwMul(tiltUx, sx), msltwAdd(msltwMul(tiltUy, -1.8), msltwMul(tiltUz, sz))))
			p1 := msltwAdd(crownCenter, msltwAdd(msltwMul(tiltUx, sx), msltwAdd(msltwMul(tiltUy, 1.9), msltwMul(tiltUz, sz))))
			b.addStrut(msltwMatSteel, p0, p1, 0.11)
		}
	}
	// Crooked top cap
	capCenter := msltwAdd(crownCenter, msltwMul(tiltUy, 1.95))
	b.addOrientedBox(msltwMatSteel, capCenter, tiltUx, tiltUy, tiltUz, 2.6, 0.38, 2.6)

	// Fallen concrete rubble slabs around tower base
	for i := 0; i < 8; i++ {
		a := rng.rangeF(0, 2*math.Pi)
		r := rng.rangeF(3.5, 6.2)
		sx := rng.rangeF(0.7, 1.6)
		sy := rng.rangeF(0.35, 0.85)
		sz := rng.rangeF(0.6, 1.4)
		yaw := rng.rangeF(0, math.Pi)
		ux := [3]float64{math.Cos(yaw), 0, math.Sin(yaw)}
		uz := [3]float64{-math.Sin(yaw), 0, math.Cos(yaw)}
		b.addOrientedBox(msltwMatTower, [3]float64{r * math.Cos(a), 0.30 + sy*0.45, r * math.Sin(a)},
			ux, [3]float64{0, 1, 0}, uz, sx, sy, sz)
	}

	// Broken / sand-blasted ring of heliostat mirrors
	target := crownCenter
	for i := 0; i < opts.Mirrors; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(opts.Mirrors)
		r := 9.6 + rng.rangeF(-0.55, 0.55)
		b.addHeliostat(r*math.Cos(a), 0.30, r*math.Sin(a), target, 2.2, 1.5, 1.55, true, rng)
	}
}

// ---------------------------------------------------------------------------
// Finalize, build & atomic GLB export
// ---------------------------------------------------------------------------

func (b *msltwBuilder) finalize(opts msltwOptions) (*scenemodel.Built, msltwReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	scale := float32(opts.Scale)

	for _, bk := range b.buckets {
		for i := range bk.positions {
			hasVerts = true
			bk.positions[i].X *= scale
			bk.positions[i].Y *= scale
			bk.positions[i].Z *= scale
			if float64(bk.positions[i].Y) < minY {
				minY = float64(bk.positions[i].Y)
			}
		}
	}
	if !hasVerts {
		return nil, msltwReport{}, errors.New("gen mesh solartower: generated empty geometry")
	}

	// Ground cleanly on Y = 0
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		if bk.material.Emissive.X > 0 || bk.material.Emissive.Y > 0 || bk.material.Emissive.Z > 0 {
			hasEmissive = true
		}
		for _, p := range bk.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   authorwinding.FaceOutward(bk.positions, bk.normals, bk.indices),
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("solartower")
	if err := root.AddChild(node); err != nil {
		return nil, msltwReport{}, fmt.Errorf("gen mesh solartower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"solartower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "solartower",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := msltwReport{
		Preset:      opts.Preset,
		Finish:      opts.Finish,
		Scale:       opts.Scale,
		Mirrors:     opts.Mirrors,
		Glow:        opts.Glow,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func msltwBuild(opts msltwOptions) (*scenemodel.Built, msltwReport, error) {
	b := msltwNewBuilder(opts)
	rng := msltwNewRNG(opts.Seed)

	switch opts.Preset {
	case "csp":
		msltwBuildCSP(b, opts, rng)
	case "heliostat":
		msltwBuildHeliostat(b, opts, rng)
	case "colony":
		msltwBuildColony(b, opts, rng)
	case "parabolic":
		msltwBuildParabolic(b, opts, rng)
	case "beacon":
		msltwBuildBeacon(b, opts, rng)
	case "ruined":
		msltwBuildRuined(b, opts, rng)
	default:
		return nil, msltwReport{}, fmt.Errorf("gen mesh solartower: unsupported style %q", opts.Preset)
	}

	return b.finalize(opts)
}

func msltwWriteGLB(outPath string, opts msltwOptions) (msltwReport, error) {
	built, rep, err := msltwBuild(opts)
	if err != nil {
		return msltwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msltwReport{}, fmt.Errorf("gen mesh solartower: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return msltwReport{}, fmt.Errorf("gen mesh solartower: mkdir: %w", err)
	}

	tmp, err := atomicfile.CreateTemp(dir, ".meshsolartower-*.tmp")
	if err != nil {
		return msltwReport{}, fmt.Errorf("gen mesh solartower: create temp: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return msltwReport{}, fmt.Errorf("gen mesh solartower: write temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return msltwReport{}, fmt.Errorf("gen mesh solartower: close temp: %w", err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return msltwReport{}, fmt.Errorf("gen mesh solartower: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
