package meshgy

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
	mgyrcDefaultStyle  = "sport"
	mgyrcDefaultHeight = 0.0
	mgyrcDefaultWidth  = 0.0
	mgyrcDefaultDepth  = 0.0
	mgyrcDefaultSpin   = 0.0
	mgyrcDefaultLit    = true
	mgyrcDefaultSeed   = int64(1)
)

var MeshgyrocopterCommand = &clikit.Command{
	Name:    "meshgyrocopter",
	Summary: "Generate procedural open-cockpit sport autogyro, enclosed tandem touring gyroplane, and scrapyard gyrocopter GLBs",
	Define:  mgyrcDefine,
}

type mgyrcOptions struct {
	Style  string
	Height float64
	Width  float64
	Depth  float64
	Spin   float64
	Lit    bool
	Seed   int64
}

type mgyrcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Spin        float64    `json:"spin"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgyrcResult struct {
	clikit.Result
	mgyrcReport
}

func mgyrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		height  float64
		width   float64
		depth   float64
		spin    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgyrcDefaultStyle, "gyrocopter `style`: sport, enclosed, or scrap")
	fs.Float64Var(&height, "height", mgyrcDefaultHeight, "overall aircraft `height` in metres (0 uses style default: 2.7 sport, 2.8 enclosed, 2.6 scrap)")
	fs.Float64Var(&width, "width", mgyrcDefaultWidth, "overall lateral `width` in metres (0 preserves style proportion)")
	fs.Float64Var(&depth, "depth", mgyrcDefaultDepth, "overall longitudinal `depth` in metres (0 preserves style proportion)")
	fs.Float64Var(&spin, "spin", mgyrcDefaultSpin, "overhead main rotor and rear pusher propeller phase `angle` in degrees")
	fs.BoolVar(&lit, "lit", mgyrcDefaultLit, "illuminate nose landing headlight and tail/mast anti-collision strobes")
	fs.Int64Var(&seed, "seed", mgyrcDefaultSeed, "deterministic PRNG `seed` for structural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gyrocopter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gyrocopter needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "sport", "enclosed", "scrap":
		default:
			return clikit.Usagef("-style must be sport, enclosed, or scrap, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(spin) || math.IsInf(spin, 0) {
			return clikit.Usagef("-spin must be finite, got %v", spin)
		}

		opts := mgyrcOptions{
			Style:  style,
			Height: height,
			Width:  width,
			Depth:  depth,
			Spin:   spin,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mgyrcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgyrcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgyrocopter"},
			mgyrcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, spin=%.1fdeg, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Spin, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgyrcDefaultStyleHeight(style string) float64 {
	switch style {
	case "enclosed":
		return 2.8
	case "scrap":
		return 2.6
	default:
		return 2.7
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mgyrcRNG struct {
	state uint64
}

func mgyrcNewRNG(seed int64) *mgyrcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgyrcRNG{state: s}
}

func (r *mgyrcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgyrcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mgyrcRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Vector Math Helpers
// ============================================================================

func mgyrcAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgyrcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgyrcScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgyrcDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgyrcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgyrcLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgyrcNorm3(a [3]float64) [3]float64 {
	l := mgyrcLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgyrcBasisFromDir(dir [3]float64) ([3]float64, [3]float64, [3]float64) {
	t := mgyrcNorm3(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgyrcDot3(t, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mgyrcNorm3(mgyrcCross3(ref, t))
	v := mgyrcNorm3(mgyrcCross3(t, u))
	return t, u, v
}

func mgyrcRotateAroundAxis(v, axis [3]float64, rad float64) [3]float64 {
	k := mgyrcNorm3(axis)
	c, s := math.Cos(rad), math.Sin(rad)
	// Rodrigues' rotation formula: v*cos + (k x v)*sin + k*(k.v)*(1-cos)
	kxv := mgyrcCross3(k, v)
	kv := mgyrcDot3(k, v)
	return mgyrcAdd3(
		mgyrcAdd3(mgyrcScale3(v, c), mgyrcScale3(kxv, s)),
		mgyrcScale3(k, kv*(1-c)),
	)
}

func mgyrcCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mgyrcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgyrcCleanFloat(v[0]), mgyrcCleanFloat(v[1]), mgyrcCleanFloat(v[2])}
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type mgyrcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgyrcMeshSet struct {
	body     *mgyrcSubmesh
	accent   *mgyrcSubmesh
	aluminum *mgyrcSubmesh
	carbon   *mgyrcSubmesh
	engine   *mgyrcSubmesh
	leather  *mgyrcSubmesh
	rubber   *mgyrcSubmesh
	glass    *mgyrcSubmesh
	lamp     *mgyrcSubmesh
	strobe   *mgyrcSubmesh
}

func mgyrcNewMeshSet() *mgyrcMeshSet {
	return &mgyrcMeshSet{
		body:     &mgyrcSubmesh{},
		accent:   &mgyrcSubmesh{},
		aluminum: &mgyrcSubmesh{},
		carbon:   &mgyrcSubmesh{},
		engine:   &mgyrcSubmesh{},
		leather:  &mgyrcSubmesh{},
		rubber:   &mgyrcSubmesh{},
		glass:    &mgyrcSubmesh{},
		lamp:     &mgyrcSubmesh{},
		strobe:   &mgyrcSubmesh{},
	}
}

func (ms *mgyrcMeshSet) allSubmeshes() []*mgyrcSubmesh {
	return []*mgyrcSubmesh{
		ms.body, ms.accent, ms.aluminum, ms.carbon, ms.engine,
		ms.leather, ms.rubber, ms.glass, ms.lamp, ms.strobe,
	}
}

func (s *mgyrcSubmesh) addTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	nv := mgyrcNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	s.normals = append(s.normals, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mgyrcSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := mgyrcNorm3(n)
	n32 := math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals, n32, n32, n32, n32)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mgyrcSubmesh) addSmoothQuad(p0, p1, p2, p3, n0, n1, n2, n3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv0, nv1, nv2, nv3 := mgyrcNorm3(n0), mgyrcNorm3(n1), mgyrcNorm3(n2), mgyrcNorm3(n3)
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	s.normals = append(s.normals,
		math3d.Vec3{X: float32(nv0[0]), Y: float32(nv0[1]), Z: float32(nv0[2])},
		math3d.Vec3{X: float32(nv1[0]), Y: float32(nv1[1]), Z: float32(nv1[2])},
		math3d.Vec3{X: float32(nv2[0]), Y: float32(nv2[1]), Z: float32(nv2[2])},
		math3d.Vec3{X: float32(nv3[0]), Y: float32(nv3[1]), Z: float32(nv3[2])},
	)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mgyrcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1}, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

func (s *mgyrcSubmesh) addOrientedBox(a, b [3]float64, w, d float64) {
	dir := mgyrcSub3(b, a)
	length := mgyrcLen3(dir)
	if length <= 1e-6 || w <= 1e-6 || d <= 1e-6 {
		return
	}
	t, u, v := mgyrcBasisFromDir(dir)
	hw, hd := w*0.5, d*0.5

	corner := func(base [3]float64, su, sv float64) [3]float64 {
		return mgyrcAdd3(base, mgyrcAdd3(mgyrcScale3(u, su*hw), mgyrcScale3(v, sv*hd)))
	}

	a00 := corner(a, -1, -1)
	a10 := corner(a, 1, -1)
	a11 := corner(a, 1, 1)
	a01 := corner(a, -1, 1)

	b00 := corner(b, -1, -1)
	b10 := corner(b, 1, -1)
	b11 := corner(b, 1, 1)
	b01 := corner(b, -1, 1)

	s.addQuad(a00, a10, b10, b00, mgyrcScale3(v, -1), [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a10, a11, b11, b10, u, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, length}, [2]float64{0, length})
	s.addQuad(a11, a01, b01, b11, v, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	s.addQuad(a01, a00, b00, b01, mgyrcScale3(u, -1), [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d, length}, [2]float64{0, length})
	s.addQuad(a01, a11, a10, a00, mgyrcScale3(t, -1), [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, d}, [2]float64{0, d})
	s.addQuad(b00, b10, b11, b01, t, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, d}, [2]float64{0, d})
}

func (s *mgyrcSubmesh) addTube(a, b [3]float64, r0, r1 float64, segs int, capA, capB bool) {
	dir := mgyrcSub3(b, a)
	length := mgyrcLen3(dir)
	if length <= 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	t, u, v := mgyrcBasisFromDir(dir)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		rad0 := mgyrcAdd3(mgyrcScale3(u, c0), mgyrcScale3(v, s0))
		rad1 := mgyrcAdd3(mgyrcScale3(u, c1), mgyrcScale3(v, s1))

		p0 := mgyrcAdd3(a, mgyrcScale3(rad0, r0))
		p1 := mgyrcAdd3(a, mgyrcScale3(rad1, r0))
		p2 := mgyrcAdd3(b, mgyrcScale3(rad1, r1))
		p3 := mgyrcAdd3(b, mgyrcScale3(rad0, r1))

		n0 := mgyrcNorm3(mgyrcAdd3(rad0, mgyrcScale3(t, slope)))
		n1 := mgyrcNorm3(mgyrcAdd3(rad1, mgyrcScale3(t, slope)))

		s.addSmoothQuad(p0, p1, p2, p3, n0, n1, n1, n0,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})

		if capA && r0 > 1e-6 {
			s.addTri(a, p1, p0, mgyrcScale3(t, -1),
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if capB && r1 > 1e-6 {
			s.addTri(b, p3, p2, t,
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

func (s *mgyrcSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segsU < 4 || segsV < 3 {
		return
	}
	pt := func(iu, iv int) ([3]float64, [3]float64, [2]float64) {
		u := float64(iu) / float64(segsU)
		v := float64(iv) / float64(segsV)
		theta := u * 2 * math.Pi
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		nx, ny, nz := cp*ct, sp, cp*st
		p := [3]float64{cx + rx*nx, cy + ry*ny, cz + rz*nz}
		n := mgyrcNorm3([3]float64{nx / rx, ny / ry, nz / rz})
		return p, n, [2]float64{u, v}
	}

	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			p0, n0, uv0 := pt(iu, iv)
			p1, n1, uv1 := pt(iu+1, iv)
			p2, n2, uv2 := pt(iu+1, iv+1)
			p3, n3, uv3 := pt(iu, iv+1)
			// Winding for outward normal on (+X, +Y, +Z) sphere: (p0, p3, p2, p1)
			s.addSmoothQuad(p0, p3, p2, p1, n0, n3, n2, n1, uv0, uv3, uv2, uv1)
		}
	}
}

func (s *mgyrcSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, segsMajor, segsMinor int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || segsMajor < 6 || segsMinor < 4 {
		return
	}
	t, u, v := mgyrcBasisFromDir(axis)
	pt := func(i, j int) ([3]float64, [3]float64, [2]float64) {
		fu := float64(i) / float64(segsMajor)
		fv := float64(j) / float64(segsMinor)
		a := fu * 2 * math.Pi
		b := fv * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		rad := mgyrcAdd3(mgyrcScale3(u, ca), mgyrcScale3(v, sa))
		ringCenter := mgyrcAdd3(center, mgyrcScale3(rad, majorR))
		normal := mgyrcNorm3(mgyrcAdd3(mgyrcScale3(rad, cb), mgyrcScale3(t, sb)))
		pos := mgyrcAdd3(ringCenter, mgyrcScale3(normal, minorR))
		return pos, normal, [2]float64{fu, fv}
	}
	for i := 0; i < segsMajor; i++ {
		for j := 0; j < segsMinor; j++ {
			p0, n0, uv0 := pt(i, j)
			p1, n1, uv1 := pt(i+1, j)
			p2, n2, uv2 := pt(i+1, j+1)
			p3, n3, uv3 := pt(i, j+1)
			s.addSmoothQuad(p0, p1, p2, p3, n0, n1, n2, n3, uv0, uv1, uv2, uv3)
		}
	}
}

// addLoft connects sequential cross-section rings with consistent outward normals.
// Rings should be ordered along the longitudinal axis; vertices in each ring are ordered
// counter-clockwise when viewed from the end towards the start.
func (s *mgyrcSubmesh) addLoft(rings [][][3]float64, closedRing, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nRings := len(rings)
	nPts := len(rings[0])
	segCount := nPts - 1
	if closedRing {
		segCount = nPts
	}

	for r := 0; r < nRings-1; r++ {
		v0 := float64(r) / float64(nRings-1)
		v1 := float64(r+1) / float64(nRings-1)
		for i := 0; i < segCount; i++ {
			j := (i + 1) % nPts
			u0 := float64(i) / float64(segCount)
			u1 := float64(i+1) / float64(segCount)

			p0 := rings[r][i]
			p1 := rings[r][j]
			p2 := rings[r+1][j]
			p3 := rings[r+1][i]

			e1 := mgyrcSub3(p1, p0)
			e2 := mgyrcSub3(p2, p0)
			n := mgyrcCross3(e1, e2)
			if mgyrcLen3(n) < 1e-10 {
				e3 := mgyrcSub3(p3, p0)
				n = mgyrcCross3(e2, e3)
			}
			if mgyrcLen3(n) < 1e-10 {
				continue
			}
			n = mgyrcNorm3(n)
			s.addQuad(p0, p1, p2, p3, n,
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	if capStart && closedRing {
		c := [3]float64{}
		for _, p := range rings[0] {
			c = mgyrcAdd3(c, p)
		}
		c = mgyrcScale3(c, 1.0/float64(nPts))
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			p0, p1 := rings[0][i], rings[0][j]
			n := mgyrcCross3(mgyrcSub3(p1, c), mgyrcSub3(p0, c))
			if mgyrcLen3(n) < 1e-10 {
				continue
			}
			s.addTri(c, p1, p0, n, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd && closedRing {
		last := rings[nRings-1]
		c := [3]float64{}
		for _, p := range last {
			c = mgyrcAdd3(c, p)
		}
		c = mgyrcScale3(c, 1.0/float64(nPts))
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			p0, p1 := last[i], last[j]
			n := mgyrcCross3(mgyrcSub3(p0, c), mgyrcSub3(p1, c))
			if mgyrcLen3(n) < 1e-10 {
				continue
			}
			s.addTri(c, p0, p1, n, [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// addAirfoilBlade lofts a realistic cambered NACA-style blade from origin along spanDir.
func (s *mgyrcSubmesh) addAirfoilBlade(
	origin, spanDir, chordDir, thickDir [3]float64,
	length, rootChord, tipChord, rootThick, tipThick, pitchRad, twistRad float64,
	segsSpan int,
) {
	if length <= 1e-6 || segsSpan < 2 {
		return
	}
	sDir := mgyrcNorm3(spanDir)
	cDir := mgyrcNorm3(chordDir)
	tDir := mgyrcNorm3(thickDir)
	// Ensure right-handed frame: cDir x tDir aligned with sDir
	if mgyrcDot3(mgyrcCross3(cDir, tDir), sDir) < 0 {
		tDir = mgyrcScale3(tDir, -1)
	}

	// 12-point airfoil profile (x along chord in [-0.5, 0.5], y along thickness in [-0.5, 0.5])
	profile := [][2]float64{
		{0.50, 0.00},
		{0.35, 0.34},
		{0.15, 0.50},
		{-0.08, 0.44},
		{-0.30, 0.28},
		{-0.50, 0.04},
		{-0.50, -0.04},
		{-0.30, -0.18},
		{-0.08, -0.26},
		{0.15, -0.30},
		{0.35, -0.22},
	}

	rings := make([][][3]float64, segsSpan+1)
	for i := 0; i <= segsSpan; i++ {
		f := float64(i) / float64(segsSpan)
		chord := rootChord + (tipChord-rootChord)*f
		thick := rootThick + (tipThick-rootThick)*f
		ang := pitchRad + twistRad*f
		ca, sa := math.Cos(ang), math.Sin(ang)
		lc := mgyrcAdd3(mgyrcScale3(cDir, ca), mgyrcScale3(tDir, sa))
		lt := mgyrcAdd3(mgyrcScale3(tDir, ca), mgyrcScale3(cDir, -sa))
		center := mgyrcAdd3(origin, mgyrcScale3(sDir, length*f))

		ring := make([][3]float64, len(profile))
		for k, pt := range profile {
			ring[k] = mgyrcAdd3(center, mgyrcAdd3(mgyrcScale3(lc, pt[0]*chord), mgyrcScale3(lt, pt[1]*thick)))
		}
		rings[i] = ring
	}
	s.addLoft(rings, true, true, true)
}

// addSweptFin builds a symmetric airfoil-section vertical or horizontal fin from station slices.
type mgyrcFinStation struct {
	pos   [3]float64 // leading-edge center
	chord float64    // extends along -Z
	thick float64    // thickness along lateral axis
}

func (s *mgyrcSubmesh) addVerticalFin(stations []mgyrcFinStation) {
	if len(stations) < 2 {
		return
	}
	// Profile in (zOffsetFrac in [0, 1] from LE to TE, xFrac in [-0.5, 0.5])
	prof := [][2]float64{
		{0.00, 0.00},
		{0.15, 0.42},
		{0.35, 0.50},
		{0.68, 0.30},
		{1.00, 0.04},
		{1.00, -0.04},
		{0.68, -0.30},
		{0.35, -0.50},
		{0.15, -0.42},
	}
	rings := make([][][3]float64, len(stations))
	for i, st := range stations {
		ring := make([][3]float64, len(prof))
		for k, p := range prof {
			ring[k] = [3]float64{
				st.pos[0] + p[1]*st.thick,
				st.pos[1],
				st.pos[2] - p[0]*st.chord,
			}
		}
		rings[i] = ring
	}
	s.addLoft(rings, true, true, true)
}

func (s *mgyrcSubmesh) addHorizontalWing(stations []mgyrcFinStation) {
	if len(stations) < 2 {
		return
	}
	// Stations run from -X to +X; ring goes CCW around +X axis
	prof := [][2]float64{
		{0.00, 0.00},
		{0.15, 0.42},
		{0.35, 0.50},
		{0.68, 0.30},
		{1.00, 0.04},
		{1.00, -0.04},
		{0.68, -0.30},
		{0.35, -0.50},
		{0.15, -0.42},
	}
	rings := make([][][3]float64, len(stations))
	for i, st := range stations {
		ring := make([][3]float64, len(prof))
		for k, p := range prof {
			ring[k] = [3]float64{
				st.pos[0],
				st.pos[1] + p[1]*st.thick,
				st.pos[2] - p[0]*st.chord,
			}
		}
		rings[i] = ring
	}
	s.addLoft(rings, true, true, true)
}

// ============================================================================
// Shared Gyrocopter Sub-Assemblies
// ============================================================================

func mgyrcAddWheel(ms *mgyrcMeshSet, cx, cy, cz, tireR, tireTubeR float64, knobby bool, rng *mgyrcRNG) {
	center := [3]float64{cx, cy, cz}
	axis := [3]float64{1, 0, 0}
	majorR := tireR - tireTubeR

	// Rubber tire torus
	ms.rubber.addTorus(center, axis, majorR, tireTubeR, 20, 10)

	// Optional off-road knobby tread lugs (scrap style)
	if knobby {
		lugs := 14
		phase := rng.rangeFloat(0, 2*math.Pi/float64(lugs))
		for i := 0; i < lugs; i++ {
			ang := phase + 2*math.Pi*float64(i)/float64(lugs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pIn := [3]float64{cx, cy + (tireR-0.015)*ca, cz + (tireR-0.015)*sa}
			pOut := [3]float64{cx, cy + (tireR+0.014)*ca, cz + (tireR+0.014)*sa}
			ms.rubber.addOrientedBox(pIn, pOut, tireTubeR*1.55, 0.045)
		}
	}

	// Metallic wheel rim and hub cap
	rimR := majorR * 0.72
	rimHalfW := tireTubeR * 0.65
	ms.aluminum.addTube([3]float64{cx - rimHalfW, cy, cz}, [3]float64{cx + rimHalfW, cy, cz}, rimR, rimR, 16, true, true)
	// Brake disc & axle boss
	ms.engine.addTube([3]float64{cx - rimHalfW*1.15, cy, cz}, [3]float64{cx + rimHalfW*1.15, cy, cz}, rimR*0.38, rimR*0.38, 12, true, true)
	// Lug bolts around hub
	for i := 0; i < 5; i++ {
		ang := 2 * math.Pi * float64(i) / 5.0
		bx := cx + rimHalfW*1.04
		by := cy + rimR*0.58*math.Cos(ang)
		bz := cz + rimR*0.58*math.Sin(ang)
		ms.engine.addTube([3]float64{bx - 0.01, by, bz}, [3]float64{bx + 0.012, by, bz}, 0.012, 0.012, 6, true, true)
		bxL := cx - rimHalfW*1.04
		ms.engine.addTube([3]float64{bxL - 0.012, by, bz}, [3]float64{bxL + 0.01, by, bz}, 0.012, 0.012, 6, true, true)
	}
}

func mgyrcAddWheelSpat(ms *mgyrcMeshSet, cx, cy, cz, tireR, tireW float64) {
	// Sleek aerodynamic teardrop wheel fairing covering upper 68% of the wheel
	nRings := 9
	nPts := 12
	zFront := cz + tireR*1.45
	zBack := cz - tireR*2.05
	rings := make([][][3]float64, nRings)
	for r := 0; r < nRings; r++ {
		f := float64(r) / float64(nRings-1) // 0 = front tip, 1 = rear tail
		z := zFront + (zBack-zFront)*f
		// Teardrop envelope
		env := math.Sin(math.Pow(f, 0.65) * math.Pi)
		if r == 0 || r == nRings-1 {
			env = 0.05
		}
		rx := tireW * 1.18 * env
		ryTop := tireR * 1.16 * env
		ryBot := tireR * 0.48 * env
		yMid := cy + tireR*0.14*(1.0-0.3*f)

		ring := make([][3]float64, nPts)
		for k := 0; k < nPts; k++ {
			a := 2 * math.Pi * float64(k) / float64(nPts)
			ca, sa := math.Cos(a), math.Sin(a)
			ry := ryTop
			if sa < 0 {
				ry = ryBot
			}
			// CCW when viewed from -Z towards +Z: (+X, +Y) -> (-X, +Y) -> (-X, -Y) -> (+X, -Y)
			ring[k] = [3]float64{cx + rx*ca, yMid + ry*sa, z}
		}
		rings[r] = ring
	}
	ms.body.addLoft(rings, true, true, true)
	// Accent stripe along top of spat
	ms.accent.addOrientedBox([3]float64{cx, cy + tireR*1.22, cz + tireR*0.8}, [3]float64{cx, cy + tireR*0.82, cz - tireR*1.4}, 0.045, 0.025)
}

func mgyrcAddBucketSeat(ms *mgyrcMeshSet, cx, baseY, cz, seatW float64, headrestTilt float64) {
	// Seat cushion pan
	ms.leather.addBox(cx, baseY+0.055, cz+0.12, seatW, 0.09, 0.42)
	// Side thigh bolsters
	ms.leather.addOrientedBox([3]float64{cx - seatW*0.46, baseY + 0.11, cz - 0.06}, [3]float64{cx - seatW*0.46, baseY + 0.11, cz + 0.30}, 0.08, 0.11)
	ms.leather.addOrientedBox([3]float64{cx + seatW*0.46, baseY + 0.11, cz - 0.06}, [3]float64{cx + seatW*0.46, baseY + 0.11, cz + 0.30}, 0.08, 0.11)
	// Reclined backrest
	backBot := [3]float64{cx, baseY + 0.07, cz - 0.08}
	backTop := [3]float64{cx, baseY + 0.58, cz - 0.24}
	ms.leather.addOrientedBox(backBot, backTop, seatW*0.92, 0.09)
	// Side shoulder bolsters
	for _, side := range []float64{-1, 1} {
		ms.leather.addOrientedBox(
			[3]float64{cx + side*seatW*0.44, baseY + 0.14, cz - 0.06},
			[3]float64{cx + side*seatW*0.44, baseY + 0.52, cz - 0.20},
			0.075, 0.11,
		)
	}
	// Headrest pad
	hrBot := [3]float64{cx, baseY + 0.60, cz - 0.24}
	hrTop := [3]float64{cx, baseY + 0.76, cz - 0.24 + headrestTilt}
	ms.leather.addOrientedBox(hrBot, hrTop, seatW*0.54, 0.085)
	// Aluminum seat frame rails
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube(
			[3]float64{cx + side*seatW*0.38, baseY - 0.02, cz - 0.06},
			[3]float64{cx + side*seatW*0.38, baseY - 0.02, cz + 0.30},
			0.016, 0.016, 8, true, true,
		)
	}
}

func mgyrcAddControlStick(ms *mgyrcMeshSet, cx, baseY, cz float64) {
	// Rubber dust boot
	ms.rubber.addTube([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + 0.08, cz}, 0.045, 0.022, 10, true, true)
	// Curved chrome cyclic column
	mid := [3]float64{cx, baseY + 0.26, cz - 0.04}
	top := [3]float64{cx, baseY + 0.44, cz - 0.08}
	ms.aluminum.addTube([3]float64{cx, baseY + 0.06, cz}, mid, 0.014, 0.014, 8, true, true)
	ms.aluminum.addTube(mid, top, 0.014, 0.013, 8, true, true)
	// Ergonomic leather grip
	ms.leather.addTube(top, [3]float64{cx, baseY + 0.55, cz - 0.06}, 0.020, 0.023, 10, true, true)
	// Red trim button cap on top of stick
	ms.accent.addEllipsoid(cx, baseY+0.56, cz-0.06, 0.016, 0.012, 0.016, 8, 6)
}

func mgyrcAddPusherEngineAndProp(
	ms *mgyrcMeshSet,
	centerY, engineZ, propZ float64,
	propRadius, spinDeg float64,
	enclosedCowl bool,
	rng *mgyrcRNG,
) {
	// Flat-four engine crankcase block
	ms.engine.addBox(0, centerY, engineZ, 0.30, 0.28, 0.42)
	// Top oil cooler / airbox
	ms.engine.addBox(0, centerY+0.19, engineZ+0.02, 0.22, 0.11, 0.28)
	// 4 horizontally opposed finned cylinder heads (2 port, 2 starboard)
	for _, side := range []float64{-1, 1} {
		for _, dz := range []float64{-0.10, 0.10} {
			cz := engineZ + dz
			ms.engine.addTube(
				[3]float64{side * 0.14, centerY, cz},
				[3]float64{side * 0.32, centerY, cz},
				0.072, 0.068, 12, true, true,
			)
			// Cooling fins
			for f := 0; f < 4; f++ {
				fx := side * (0.17 + 0.036*float64(f))
				ms.aluminum.addTube(
					[3]float64{fx, centerY, cz},
					[3]float64{fx + side*0.010, centerY, cz},
					0.088, 0.088, 12, true, true,
				)
			}
			// Valve cover cap
			ms.aluminum.addBox(side*0.335, centerY, cz, 0.032, 0.11, 0.11)
		}
	}

	// Twin exhaust headers & transverse muffler beneath engine
	mufflerY := centerY - 0.24
	mufflerZ := engineZ - 0.06
	exOffset := rng.rangeFloat(-0.012, 0.012)
	for _, side := range []float64{-1, 1} {
		ms.engine.addTube(
			[3]float64{side * 0.26, centerY - 0.05, engineZ + 0.08},
			[3]float64{side * 0.20, mufflerY + 0.04, mufflerZ + exOffset},
			0.024, 0.024, 8, true, true,
		)
		ms.engine.addTube(
			[3]float64{side * 0.26, centerY - 0.05, engineZ - 0.10},
			[3]float64{side * 0.16, mufflerY + 0.02, mufflerZ - 0.04},
			0.024, 0.024, 8, true, true,
		)
	}
	// Transverse muffler canister
	ms.aluminum.addTube(
		[3]float64{-0.26, mufflerY, mufflerZ},
		[3]float64{0.26, mufflerY, mufflerZ},
		0.062, 0.062, 12, true, true,
	)
	// Twin tailpipes angled aft-down
	for _, side := range []float64{-1, 1} {
		ms.engine.addTube(
			[3]float64{side * 0.18, mufflerY - 0.02, mufflerZ - 0.02},
			[3]float64{side * 0.22, mufflerY - 0.09, mufflerZ - 0.24},
			0.022, 0.026, 8, true, true,
		)
	}

	// Reduction gearbox & propeller drive shaft extending aft to propZ
	propY := centerY + 0.07
	ms.engine.addTube(
		[3]float64{0, centerY + 0.04, engineZ - 0.18},
		[3]float64{0, propY, propZ + 0.06},
		0.085, 0.065, 12, true, true,
	)

	// Optional enclosed engine cowl louvers / side cooling scoops
	if enclosedCowl {
		for _, side := range []float64{-1, 1} {
			ms.accent.addOrientedBox(
				[3]float64{side * 0.36, centerY + 0.08, engineZ + 0.16},
				[3]float64{side * 0.34, centerY + 0.08, engineZ - 0.16},
				0.04, 0.09,
			)
		}
	}

	// Propeller hub & aerodynamic cone spinner pointing aft (-Z)
	hubCenter := [3]float64{0, propY, propZ}
	ms.aluminum.addTube(
		[3]float64{0, propY, propZ + 0.05},
		[3]float64{0, propY, propZ - 0.05},
		0.088, 0.088, 16, true, true,
	)
	// Pointed carbon spinner cone
	ms.carbon.addTube(
		[3]float64{0, propY, propZ - 0.04},
		[3]float64{0, propY, propZ - 0.22},
		0.085, 0.012, 16, true, true,
	)

	// 3-blade carbon-fiber rear pusher propeller rotated by spinDeg * 1.5
	propPhaseRad := (spinDeg * 1.5) * math.Pi / 180.0
	propAxis := [3]float64{0, 0, -1}
	for b := 0; b < 3; b++ {
		ang := propPhaseRad + float64(b)*2.0*math.Pi/3.0
		spanDir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		chordDir := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		thickDir := propAxis

		rootOrigin := mgyrcAdd3(hubCenter, mgyrcScale3(spanDir, 0.065))
		bladeLen := propRadius - 0.065
		// Main carbon blade (88% of span)
		ms.carbon.addAirfoilBlade(
			rootOrigin, spanDir, chordDir, thickDir,
			bladeLen*0.88, 0.082, 0.095, 0.024, 0.012,
			0.42, -0.24, 7,
		)
		// High-visibility accent tip band (outer 12% of span)
		tipOrigin := mgyrcAdd3(rootOrigin, mgyrcScale3(spanDir, bladeLen*0.87))
		ms.accent.addAirfoilBlade(
			tipOrigin, spanDir, chordDir, thickDir,
			bladeLen*0.13, 0.095, 0.052, 0.012, 0.008,
			0.21, -0.04, 3,
		)
	}
}

func mgyrcAddOverheadRotorAndMast(
	ms *mgyrcMeshSet,
	mastBase, mastTop [3]float64,
	rotorRadius, spinDeg float64,
	scrap bool,
	rng *mgyrcRNG,
) {
	// Main aluminum/steel rotor mast tube
	mastR := 0.044
	if scrap {
		mastR = 0.050
	}
	ms.aluminum.addTube(mastBase, mastTop, mastR*1.08, mastR, 14, true, true)

	// Prerotator drive shaft running parallel behind the mast
	preBot := mgyrcAdd3(mastBase, [3]float64{0.055, 0.42, -0.075})
	preTop := mgyrcAdd3(mastTop, [3]float64{0.055, -0.14, -0.075})
	ms.engine.addTube(preBot, preTop, 0.016, 0.016, 8, true, true)
	// Prerotator Bendix gear collar at top
	ms.engine.addTube(
		mgyrcAdd3(mastTop, [3]float64{0, -0.16, 0}),
		mgyrcAdd3(mastTop, [3]float64{0, -0.09, 0}),
		0.075, 0.075, 14, true, true,
	)

	// Control pushrods flanking the mast
	for _, side := range []float64{-1, 1} {
		ms.engine.addTube(
			mgyrcAdd3(mastBase, [3]float64{side * 0.09, 0.15, 0.05}),
			mgyrcAdd3(mastTop, [3]float64{side * 0.09, -0.10, 0.04}),
			0.011, 0.011, 6, true, true,
		)
	}

	// Articulated teetering rotor head & gimbal block
	// Slight aft rotor disc tilt (5.5 deg nose-up autorotation pitch)
	tiltRad := 5.5 * math.Pi / 180.0
	rotorAxis := [3]float64{0, math.Cos(tiltRad), -math.Sin(tiltRad)}
	hubOrigin := mgyrcAdd3(mastTop, [3]float64{0, 0.08, 0})

	// Gimbal yoke cheeks
	ms.engine.addBox(mastTop[0], mastTop[1]+0.02, mastTop[2], 0.13, 0.12, 0.14)
	// Spinning rotor spindle & ring gear
	ms.aluminum.addTube(
		mgyrcSub3(hubOrigin, mgyrcScale3(rotorAxis, 0.05)),
		mgyrcAdd3(hubOrigin, mgyrcScale3(rotorAxis, 0.11)),
		0.068, 0.052, 16, true, true,
	)

	// Mast-top anti-collision strobe beacon sitting on the hub cap
	strobePos := mgyrcAdd3(hubOrigin, mgyrcScale3(rotorAxis, 0.145))
	ms.aluminum.addTube(
		mgyrcAdd3(hubOrigin, mgyrcScale3(rotorAxis, 0.105)),
		mgyrcAdd3(hubOrigin, mgyrcScale3(rotorAxis, 0.135)),
		0.036, 0.032, 10, true, true,
	)
	ms.strobe.addEllipsoid(strobePos[0], strobePos[1], strobePos[2], 0.034, 0.038, 0.034, 10, 8)
	ms.glass.addEllipsoid(strobePos[0], strobePos[1], strobePos[2], 0.044, 0.048, 0.044, 10, 8)

	// 2-blade teetering overhead main rotor rotated by spinDeg around rotorAxis
	spinRad := spinDeg * math.Pi / 180.0
	baseSpan := [3]float64{1, 0, 0}
	baseChord := mgyrcNorm3(mgyrcCross3(rotorAxis, baseSpan))

	// Teetering hub bar connecting both blades
	barDir := mgyrcRotateAroundAxis(baseSpan, rotorAxis, spinRad)
	ms.aluminum.addOrientedBox(
		mgyrcSub3(hubOrigin, mgyrcScale3(barDir, 0.34)),
		mgyrcAdd3(hubOrigin, mgyrcScale3(barDir, 0.34)),
		0.11, 0.045,
	)

	for b := 0; b < 2; b++ {
		ang := spinRad + float64(b)*math.Pi
		spanDir := mgyrcRotateAroundAxis(baseSpan, rotorAxis, ang)
		chordDir := mgyrcRotateAroundAxis(baseChord, rotorAxis, ang)

		// Root doubler plate + bolt bosses
		rootStart := mgyrcAdd3(hubOrigin, mgyrcScale3(spanDir, 0.16))
		rootEnd := mgyrcAdd3(hubOrigin, mgyrcScale3(spanDir, 0.42))
		ms.aluminum.addOrientedBox(rootStart, rootEnd, 0.145, 0.032)

		// Main carbon-fiber airfoil rotor blade
		bladeStart := mgyrcAdd3(hubOrigin, mgyrcScale3(spanDir, 0.34))
		bladeLen := rotorRadius - 0.34
		ms.carbon.addAirfoilBlade(
			bladeStart, spanDir, chordDir, rotorAxis,
			bladeLen*0.91, 0.175, 0.165, 0.030, 0.024,
			0.05, 0.02, 10,
		)

		// High-visibility accent tip band
		tipStart := mgyrcAdd3(bladeStart, mgyrcScale3(spanDir, bladeLen*0.90))
		ms.accent.addAirfoilBlade(
			tipStart, spanDir, chordDir, rotorAxis,
			bladeLen*0.10, 0.165, 0.150, 0.024, 0.020,
			0.07, 0.0, 3,
		)

		// Scrapyard riveted patch plates along the rotor blades
		if scrap {
			for p := 0; p < 2; p++ {
				frac := 0.28 + 0.34*float64(p) + rng.rangeFloat(-0.04, 0.04)
				pA := mgyrcAdd3(bladeStart, mgyrcScale3(spanDir, bladeLen*frac))
				pB := mgyrcAdd3(bladeStart, mgyrcScale3(spanDir, bladeLen*(frac+0.11)))
				ms.body.addOrientedBox(pA, pB, 0.165, 0.036)
			}
		}
	}
}

func mgyrcAddNoseHeadlight(ms *mgyrcMeshSet, cx, cy, cz, radius float64) {
	// Chrome bezel housing
	ms.aluminum.addTube(
		[3]float64{cx, cy, cz - 0.05},
		[3]float64{cx, cy, cz + 0.015},
		radius*1.20, radius*1.12, 14, true, true,
	)
	// Emissive lamp core
	ms.lamp.addEllipsoid(cx, cy, cz+0.012, radius*0.88, radius*0.88, radius*0.42, 12, 8)
	// Outer glass lens dome
	ms.glass.addEllipsoid(cx, cy, cz+0.022, radius*1.02, radius*1.02, radius*0.46, 12, 8)
}

// ============================================================================
// Style 1: Sport Open-Cockpit Tandem Autogyro
// ============================================================================

func mgyrcBuildSport(ms *mgyrcMeshSet, spinDeg float64, rng *mgyrcRNG) {
	rNose := 0.17
	rMain := 0.21
	noseZ := 1.56
	mainZ := -0.24
	mainX := 0.86

	// Tricycle landing gear wheels resting on y = 0
	mgyrcAddWheel(ms, 0, rNose, noseZ, rNose, 0.062, false, rng)
	mgyrcAddWheel(ms, -mainX, rMain, mainZ, rMain, 0.075, false, rng)
	mgyrcAddWheel(ms, mainX, rMain, mainZ, rMain, 0.075, false, rng)

	// Nose wheel steerable fork & shock strut
	forkTop := [3]float64{0, 0.50, noseZ - 0.06}
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.095, rNose, noseZ}, [3]float64{side * 0.075, rNose + 0.22, noseZ - 0.03}, 0.018, 0.018, 8, true, true)
		ms.aluminum.addTube([3]float64{side * 0.075, rNose + 0.22, noseZ - 0.03}, forkTop, 0.018, 0.020, 8, true, true)
	}
	ms.engine.addTube([3]float64{0, rNose + 0.18, noseZ - 0.02}, [3]float64{0, 0.62, noseZ - 0.12}, 0.028, 0.024, 10, true, true)

	// Swept composite/aluminum main gear bow + drag braces
	for _, side := range []float64{-1, 1} {
		hub := [3]float64{side * (mainX - 0.09), rMain, mainZ}
		knee := [3]float64{side * 0.56, 0.36, mainZ + 0.02}
		root := [3]float64{side * 0.20, 0.44, mainZ + 0.06}
		ms.aluminum.addOrientedBox(hub, knee, 0.085, 0.036)
		ms.aluminum.addOrientedBox(knee, root, 0.095, 0.040)
		// Forward drag strut
		ms.aluminum.addTube(knee, [3]float64{side * 0.18, 0.44, mainZ + 0.42}, 0.018, 0.018, 8, true, true)
	}

	// Structural aluminum keel beam (nose to tail boom)
	ms.aluminum.addOrientedBox([3]float64{0, 0.43, noseZ - 0.14}, [3]float64{0, 0.44, -2.14}, 0.085, 0.085)

	// Sculpted open-cockpit fiberglass nose fairing & bathtub pod
	// Lofted nose cone from z = +1.76 back to z = +0.86
	type mgyrcStation struct {
		z, yCenter, rx, ryTop, ryBot float64
	}
	noseStations := []mgyrcStation{
		{1.76, 0.62, 0.06, 0.05, 0.05},
		{1.66, 0.64, 0.19, 0.14, 0.13},
		{1.48, 0.68, 0.31, 0.22, 0.21},
		{1.22, 0.72, 0.38, 0.28, 0.26},
		{0.92, 0.74, 0.41, 0.31, 0.29},
	}
	nPts := 14
	noseRings := make([][][3]float64, len(noseStations))
	for r, st := range noseStations {
		ring := make([][3]float64, nPts)
		for k := 0; k < nPts; k++ {
			a := 2 * math.Pi * float64(k) / float64(nPts)
			ca, sa := math.Cos(a), math.Sin(a)
			ry := st.ryTop
			if sa < 0 {
				ry = st.ryBot
			}
			ring[k] = [3]float64{st.rx * ca, st.yCenter + ry*sa, st.z}
		}
		noseRings[r] = ring
	}
	ms.body.addLoft(noseRings, true, true, true)

	// Open-cockpit fiberglass tub walls & belly pan (z = +0.92 back to z = -0.58)
	ms.body.addBox(0, 0.46, 0.17, 0.76, 0.07, 1.50)
	for _, side := range []float64{-1, 1} {
		// Lower flank wall
		ms.body.addOrientedBox(
			[3]float64{side * 0.39, 0.66, 0.92},
			[3]float64{side * 0.38, 0.70, -0.52},
			0.07, 0.36,
		)
		// Rounded cockpit coaming rim
		ms.body.addTube(
			[3]float64{side * 0.39, 0.86, 0.92},
			[3]float64{side * 0.38, 0.90, -0.52},
			0.036, 0.034, 10, true, true,
		)
		// Yellow racing stripe along fuselage flanks
		ms.accent.addOrientedBox(
			[3]float64{side * 0.415, 0.67, 1.32},
			[3]float64{side * 0.405, 0.71, -0.48},
			0.025, 0.075,
		)
	}
	// Rear cockpit bulkhead fairing behind rear passenger
	ms.body.addBox(0, 0.76, -0.52, 0.76, 0.56, 0.14)

	// Instrument binnacle & 3 recessed gauge dials
	ms.leather.addBox(0, 0.94, 0.92, 0.54, 0.18, 0.22)
	for _, gx := range []float64{-0.14, 0.0, 0.14} {
		ms.aluminum.addTube([3]float64{gx, 0.95, 0.80}, [3]float64{gx, 0.95, 0.83}, 0.044, 0.044, 12, true, true)
		ms.glass.addTube([3]float64{gx, 0.95, 0.795}, [3]float64{gx, 0.95, 0.805}, 0.038, 0.038, 12, true, true)
	}

	// Short swept-back tinted polycarbonate windscreen
	wsRings := make([][][3]float64, 5)
	for r := 0; r < 5; r++ {
		f := float64(r) / 4.0
		z := 1.06 - 0.34*f
		yBase := 0.97 + 0.34*f
		rad := 0.35 - 0.07*f
		ring := make([][3]float64, 9)
		for k := 0; k < 9; k++ {
			a := math.Pi * float64(k) / 8.0 // 0 (+X) over top to pi (-X)
			ring[k] = [3]float64{rad * math.Cos(a), yBase + 0.18*math.Sin(a), z - 0.06*math.Sin(a)}
		}
		wsRings[r] = ring
	}
	ms.glass.addLoft(wsRings, false, false, false)
	// Aluminum windscreen arch rim
	for k := 0; k < 8; k++ {
		ms.aluminum.addTube(wsRings[4][k], wsRings[4][k+1], 0.011, 0.011, 6, true, true)
	}

	// Tandem black leather bucket seats & dual cyclic control sticks
	hrTilt := rng.rangeFloat(-0.02, 0.02)
	mgyrcAddBucketSeat(ms, 0, 0.52, 0.36, 0.54, hrTilt)
	mgyrcAddBucketSeat(ms, 0, 0.58, -0.22, 0.52, hrTilt)
	mgyrcAddControlStick(ms, 0, 0.50, 0.70)
	mgyrcAddControlStick(ms, 0, 0.55, 0.06)

	// Nose landing headlight & pitot probe
	mgyrcAddNoseHeadlight(ms, 0, 0.62, 1.75, 0.075)
	pitotLen := 0.24 + rng.rangeFloat(-0.02, 0.03)
	ms.aluminum.addTube([3]float64{0.18, 0.66, 1.56}, [3]float64{0.18, 0.66, 1.56 + pitotLen}, 0.008, 0.006, 6, true, true)

	// Overhead mast, bracing struts & 2-blade teetering main rotor
	mastBase := [3]float64{0, 0.46, -0.20}
	mastTop := [3]float64{0, 2.48, -0.36}
	mgyrcAddOverheadRotorAndMast(ms, mastBase, mastTop, 2.85, spinDeg, false, rng)
	// Side mast brace struts
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.32, 0.52, -0.44}, [3]float64{side * 0.04, 1.56, -0.29}, 0.020, 0.018, 8, true, true)
	}

	// Rear flat-four pusher engine & 3-blade propeller
	mgyrcAddPusherEngineAndProp(ms, 1.06, -0.78, -1.16, 0.78, spinDeg, false, rng)
	// Engine mount tubular truss
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.18, 0.50, -0.48}, [3]float64{side * 0.16, 1.04, -0.78}, 0.018, 0.018, 8, true, true)
		ms.aluminum.addTube([3]float64{side * 0.04, 1.48, -0.30}, [3]float64{side * 0.15, 1.12, -0.76}, 0.018, 0.018, 8, true, true)
	}

	// Tail assembly: swept fiberglass vertical stabilizer + rudder + horizontal tailplane + endplates
	ms.body.addVerticalFin([]mgyrcFinStation{
		{pos: [3]float64{0, 0.44, -1.62}, chord: 0.64, thick: 0.095},
		{pos: [3]float64{0, 1.08, -1.78}, chord: 0.52, thick: 0.075},
		{pos: [3]float64{0, 1.68, -1.94}, chord: 0.36, thick: 0.052},
	})
	// Yellow rudder accent stripe
	ms.accent.addVerticalFin([]mgyrcFinStation{
		{pos: [3]float64{0, 0.52, -2.06}, chord: 0.22, thick: 0.088},
		{pos: [3]float64{0, 1.62, -2.14}, chord: 0.18, thick: 0.058},
	})
	// Horizontal stabilizer
	ms.body.addHorizontalWing([]mgyrcFinStation{
		{pos: [3]float64{-0.68, 0.54, -1.84}, chord: 0.36, thick: 0.055},
		{pos: [3]float64{0.00, 0.54, -1.76}, chord: 0.44, thick: 0.070},
		{pos: [3]float64{0.68, 0.54, -1.84}, chord: 0.36, thick: 0.055},
	})
	// Endplate winglets
	for _, side := range []float64{-1, 1} {
		ms.accent.addVerticalFin([]mgyrcFinStation{
			{pos: [3]float64{side * 0.68, 0.36, -1.82}, chord: 0.40, thick: 0.036},
			{pos: [3]float64{side * 0.68, 0.74, -1.88}, chord: 0.34, thick: 0.030},
		})
	}
	// Tail skid & tailfin top strobe beacon
	ms.aluminum.addTube([3]float64{0, 0.44, -2.06}, [3]float64{0, 0.26, -2.16}, 0.016, 0.014, 8, true, true)
	ms.strobe.addEllipsoid(0, 1.72, -2.12, 0.032, 0.038, 0.032, 10, 8)
	ms.glass.addEllipsoid(0, 1.72, -2.12, 0.042, 0.048, 0.042, 10, 8)
}

// ============================================================================
// Style 2: Enclosed Sleek Aerodynamic Tandem Touring Gyroplane
// ============================================================================

func mgyrcBuildEnclosed(ms *mgyrcMeshSet, spinDeg float64, rng *mgyrcRNG) {
	rNose := 0.17
	rMain := 0.21
	noseZ := 1.62
	mainZ := -0.22
	mainX := 0.90

	// Tricycle landing gear + sleek teardrop wheel spats
	mgyrcAddWheel(ms, 0, rNose, noseZ, rNose, 0.060, false, rng)
	mgyrcAddWheel(ms, -mainX, rMain, mainZ, rMain, 0.072, false, rng)
	mgyrcAddWheel(ms, mainX, rMain, mainZ, rMain, 0.072, false, rng)
	mgyrcAddWheelSpat(ms, 0, rNose, noseZ, rNose, 0.078)
	mgyrcAddWheelSpat(ms, -mainX, rMain, mainZ, rMain, 0.092)
	mgyrcAddWheelSpat(ms, mainX, rMain, mainZ, rMain, 0.092)

	// Streamlined landing gear struts
	ms.aluminum.addTube([3]float64{0, rNose + 0.14, noseZ - 0.02}, [3]float64{0, 0.54, noseZ - 0.12}, 0.026, 0.028, 10, true, true)
	for _, side := range []float64{-1, 1} {
		ms.body.addOrientedBox([3]float64{side * (mainX - 0.06), rMain + 0.08, mainZ}, [3]float64{side * 0.24, 0.44, mainZ + 0.04}, 0.11, 0.042)
	}

	// Full aerodynamic teardrop composite fuselage lower hull & engine cowling
	type mgyrcFuseStation struct {
		z, yMid, rx, ryTop, ryBot float64
	}
	fuseStations := []mgyrcFuseStation{
		{1.84, 0.64, 0.05, 0.04, 0.04},
		{1.70, 0.66, 0.20, 0.14, 0.14},
		{1.44, 0.70, 0.34, 0.22, 0.22},
		{1.05, 0.74, 0.43, 0.26, 0.28},
		{0.50, 0.76, 0.46, 0.25, 0.30},
		{-0.05, 0.78, 0.46, 0.28, 0.31},
		{-0.52, 0.88, 0.42, 0.38, 0.34},
		{-0.88, 0.98, 0.34, 0.34, 0.32},
		{-1.10, 1.08, 0.18, 0.20, 0.20},
	}
	nPts := 16
	fuseRings := make([][][3]float64, len(fuseStations))
	for r, st := range fuseStations {
		ring := make([][3]float64, nPts)
		for k := 0; k < nPts; k++ {
			a := 2 * math.Pi * float64(k) / float64(nPts)
			ca, sa := math.Cos(a), math.Sin(a)
			ry := st.ryTop
			if sa < 0 {
				ry = st.ryBot
			}
			ring[k] = [3]float64{st.rx * ca, st.yMid + ry*sa, st.z}
		}
		fuseRings[r] = ring
	}
	ms.body.addLoft(fuseRings, true, true, true)

	// Metallic cobalt-blue touring livery stripe along both flanks
	for _, side := range []float64{-1, 1} {
		ms.accent.addOrientedBox([3]float64{side * 0.455, 0.72, 1.28}, [3]float64{side * 0.465, 0.78, -0.58}, 0.032, 0.105)
		ms.accent.addOrientedBox([3]float64{side * 0.44, 0.78, -0.56}, [3]float64{side * 0.30, 1.04, -1.04}, 0.030, 0.085)
	}

	// Panoramic bubble-glass teardrop canopy arching from z = +1.18 to z = -0.54
	type mgyrcCanopyStation struct {
		z, yBase, rx, ry float64
	}
	canStations := []mgyrcCanopyStation{
		{1.18, 0.94, 0.20, 0.04},
		{0.92, 0.95, 0.37, 0.34},
		{0.52, 0.95, 0.42, 0.48},
		{0.08, 0.96, 0.42, 0.50},
		{-0.28, 0.98, 0.39, 0.44},
		{-0.56, 1.08, 0.28, 0.24},
	}
	canRings := make([][][3]float64, len(canStations))
	for r, st := range canStations {
		ring := make([][3]float64, 13)
		for k := 0; k < 13; k++ {
			a := math.Pi * float64(k) / 12.0
			ring[k] = [3]float64{st.rx * math.Cos(a), st.yBase + st.ry*math.Sin(a), st.z}
		}
		canRings[r] = ring
	}
	ms.glass.addLoft(canRings, false, false, false)

	// Polished aluminum canopy sill rails & center roll arch
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.41, 0.95, 0.96}, [3]float64{side * 0.40, 0.98, -0.48}, 0.018, 0.018, 8, true, true)
	}
	for k := 0; k < 12; k++ {
		ms.aluminum.addTube(canRings[3][k], canRings[3][k+1], 0.015, 0.015, 8, true, true)
	}

	// Interior tandem touring seats & cyclic stick visible inside bubble canopy
	hrTilt := rng.rangeFloat(-0.02, 0.02)
	mgyrcAddBucketSeat(ms, 0, 0.54, 0.40, 0.54, hrTilt)
	mgyrcAddBucketSeat(ms, 0, 0.58, -0.14, 0.52, hrTilt)
	mgyrcAddControlStick(ms, 0, 0.52, 0.74)

	// Recessed nose landing headlight & ventral VHF antenna
	mgyrcAddNoseHeadlight(ms, 0, 0.64, 1.83, 0.072)
	antAng := rng.rangeFloat(-0.08, 0.08)
	ms.aluminum.addTube([3]float64{0, 0.46, 0.35}, [3]float64{antAng, 0.24, 0.22}, 0.009, 0.006, 6, true, true)

	// Aerodynamic faired rotor mast & 2-blade overhead main rotor
	mastBase := [3]float64{0, 0.68, -0.26}
	mastTop := [3]float64{0, 2.58, -0.42}
	mgyrcAddOverheadRotorAndMast(ms, mastBase, mastTop, 3.05, spinDeg, false, rng)
	// Streamlined mast fairing collar
	ms.body.addVerticalFin([]mgyrcFinStation{
		{pos: [3]float64{0, 1.18, -0.22}, chord: 0.26, thick: 0.14},
		{pos: [3]float64{0, 2.18, -0.34}, chord: 0.22, thick: 0.12},
	})

	// Rear pusher engine (cowled) & 3-blade propeller
	mgyrcAddPusherEngineAndProp(ms, 1.02, -0.82, -1.20, 0.80, spinDeg, true, rng)

	// Twin sleek tail booms & twin vertical stabilizers with high horizontal tailplane
	boomX := 0.50
	for _, side := range []float64{-1, 1} {
		// Twin booms sweeping back from rear fuselage flanks
		ms.body.addTube([3]float64{side * 0.36, 0.72, -0.48}, [3]float64{side * boomX, 0.66, -2.18}, 0.068, 0.044, 12, true, true)
		// Twin vertical stabilizers + rudders
		ms.body.addVerticalFin([]mgyrcFinStation{
			{pos: [3]float64{side * boomX, 0.48, -1.78}, chord: 0.52, thick: 0.068},
			{pos: [3]float64{side * boomX, 1.48, -1.96}, chord: 0.36, thick: 0.048},
		})
		ms.accent.addVerticalFin([]mgyrcFinStation{
			{pos: [3]float64{side * boomX, 0.58, -2.14}, chord: 0.16, thick: 0.062},
			{pos: [3]float64{side * boomX, 1.42, -2.20}, chord: 0.13, thick: 0.044},
		})
	}
	// High-mounted horizontal stabilizer bridging both vertical fins
	ms.body.addHorizontalWing([]mgyrcFinStation{
		{pos: [3]float64{-boomX - 0.18, 1.38, -1.94}, chord: 0.36, thick: 0.052},
		{pos: [3]float64{0.00, 1.38, -1.90}, chord: 0.40, thick: 0.058},
		{pos: [3]float64{boomX + 0.18, 1.38, -1.94}, chord: 0.36, thick: 0.052},
	})
	// Tail strobe beacons on both vertical fin tips
	for _, side := range []float64{-1, 1} {
		ms.strobe.addEllipsoid(side*boomX, 1.52, -2.14, 0.028, 0.034, 0.028, 10, 8)
		ms.glass.addEllipsoid(side*boomX, 1.52, -2.14, 0.038, 0.044, 0.038, 10, 8)
	}
}

// ============================================================================
// Style 3: Post-Apocalyptic Scrapyard Welded-Tube Gyrocopter
// ============================================================================

func mgyrcBuildScrap(ms *mgyrcMeshSet, spinDeg float64, rng *mgyrcRNG) {
	rNose := 0.21
	rMain := 0.26
	noseZ := 1.48
	mainZ := -0.26
	mainX := 0.94

	// Oversized knobby off-road tricycle tires resting on y = 0
	mgyrcAddWheel(ms, 0, rNose, noseZ, rNose, 0.082, true, rng)
	mgyrcAddWheel(ms, -mainX, rMain, mainZ, rMain, 0.098, true, rng)
	mgyrcAddWheel(ms, mainX, rMain, mainZ, rMain, 0.098, true, rng)

	// Heavy welded steel-tube A-arm landing gear & nose fork
	for _, side := range []float64{-1, 1} {
		// Nose fork
		ms.aluminum.addTube([3]float64{side * 0.12, rNose, noseZ}, [3]float64{side * 0.08, 0.56, noseZ - 0.10}, 0.022, 0.022, 8, true, true)
		// Main gear triangulated struts
		hub := [3]float64{side * (mainX - 0.12), rMain, mainZ}
		ms.aluminum.addTube(hub, [3]float64{side * 0.26, 0.48, mainZ + 0.32}, 0.026, 0.024, 8, true, true)
		ms.aluminum.addTube(hub, [3]float64{side * 0.26, 0.48, mainZ - 0.28}, 0.026, 0.024, 8, true, true)
		ms.aluminum.addTube(hub, [3]float64{side * 0.32, 0.98, mainZ - 0.04}, 0.024, 0.022, 8, true, true)
		// Welded sheet-metal mudguard over main tire
		ms.body.addOrientedBox(
			[3]float64{side * mainX, rMain + 0.30, mainZ + 0.16},
			[3]float64{side * mainX, rMain + 0.26, mainZ - 0.22},
			0.22, 0.025,
		)
	}

	// Exposed welded steel-tube bare-frame spaceframe chassis
	// Twin lower keel rails
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.24, 0.46, noseZ - 0.08}, [3]float64{side * 0.24, 0.46, -0.78}, 0.028, 0.028, 8, true, true)
		// Upper cockpit side rails
		ms.aluminum.addTube([3]float64{side * 0.28, 0.88, 1.10}, [3]float64{side * 0.34, 0.94, -0.44}, 0.024, 0.024, 8, true, true)
		// Diagonal side trusses
		ms.aluminum.addTube([3]float64{side * 0.24, 0.46, 1.24}, [3]float64{side * 0.28, 0.88, 1.10}, 0.022, 0.022, 8, true, true)
		ms.aluminum.addTube([3]float64{side * 0.24, 0.46, 0.44}, [3]float64{side * 0.28, 0.88, 1.10}, 0.020, 0.020, 8, true, true)
		ms.aluminum.addTube([3]float64{side * 0.24, 0.46, 0.44}, [3]float64{side * 0.34, 0.94, -0.44}, 0.022, 0.022, 8, true, true)
		ms.aluminum.addTube([3]float64{side * 0.24, 0.46, -0.44}, [3]float64{side * 0.34, 0.94, -0.44}, 0.022, 0.022, 8, true, true)
	}
	// Crossbars & floor grate
	for _, cz := range []float64{1.28, 0.84, 0.32, -0.18, -0.64} {
		ms.aluminum.addTube([3]float64{-0.26, 0.46, cz}, [3]float64{0.26, 0.46, cz}, 0.024, 0.024, 8, true, true)
	}
	// Belly skid plate (rusty sheet metal)
	ms.body.addBox(0, 0.42, 0.36, 0.56, 0.035, 1.72)

	// Riveted rusty sheet-metal nose blast shield & hazard-yellow patch plates
	ms.body.addOrientedBox([3]float64{0, 0.46, 1.48}, [3]float64{0, 0.94, 1.14}, 0.62, 0.032)
	patchShift := rng.rangeFloat(-0.04, 0.04)
	ms.accent.addOrientedBox([3]float64{0.10 + patchShift, 0.56, 1.43}, [3]float64{0.10 + patchShift, 0.82, 1.24}, 0.24, 0.042)
	// Side armor plates bolted to forward cockpit
	for _, side := range []float64{-1, 1} {
		ms.body.addOrientedBox([3]float64{side * 0.31, 0.68, 1.16}, [3]float64{side * 0.33, 0.70, 0.52}, 0.030, 0.34)
	}
	// Bolted side ammo/tool crate
	ms.accent.addBox(-0.42, 0.66, 0.10, 0.22, 0.24, 0.42)
	ms.engine.addBox(-0.42, 0.79, 0.10, 0.24, 0.035, 0.44)

	// Small framed scrap windshield glass plate
	ms.glass.addOrientedBox([3]float64{0, 0.94, 1.12}, [3]float64{0, 1.22, 0.92}, 0.44, 0.018)
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.23, 0.92, 1.12}, [3]float64{side * 0.23, 1.24, 0.91}, 0.014, 0.014, 6, true, true)
	}
	ms.aluminum.addTube([3]float64{-0.23, 1.24, 0.91}, [3]float64{0.23, 1.24, 0.91}, 0.014, 0.014, 6, true, true)

	// Rugged single worn-leather seat, control stick & roll-cage hoop
	mgyrcAddBucketSeat(ms, 0, 0.50, 0.22, 0.52, rng.rangeFloat(-0.02, 0.02))
	mgyrcAddControlStick(ms, 0, 0.48, 0.64)
	// Roll bar arch behind pilot
	ms.aluminum.addTube([3]float64{-0.34, 0.94, -0.34}, [3]float64{-0.26, 1.48, -0.30}, 0.024, 0.024, 8, true, true)
	ms.aluminum.addTube([3]float64{0.34, 0.94, -0.34}, [3]float64{0.26, 1.48, -0.30}, 0.024, 0.024, 8, true, true)
	ms.aluminum.addTube([3]float64{-0.26, 1.48, -0.30}, [3]float64{0.26, 1.48, -0.30}, 0.024, 0.024, 8, true, true)

	// Exposed cylindrical welded fuel keg strapped behind pilot seat
	kegY := 0.72
	kegZ := -0.44
	ms.body.addTube([3]float64{-0.28, kegY, kegZ}, [3]float64{0.28, kegY, kegZ}, 0.165, 0.165, 14, true, true)
	// Hazard yellow band & leather hold-down straps on fuel keg
	ms.accent.addTube([3]float64{-0.10, kegY, kegZ}, [3]float64{0.10, kegY, kegZ}, 0.169, 0.169, 14, false, false)
	for _, sx := range []float64{-0.18, 0.18} {
		ms.leather.addTube([3]float64{sx - 0.02, kegY, kegZ}, [3]float64{sx + 0.02, kegY, kegZ}, 0.174, 0.174, 14, false, false)
	}
	// Fuel filler cap on top of keg
	ms.aluminum.addTube([3]float64{0.12, kegY + 0.15, kegZ}, [3]float64{0.12, kegY + 0.22, kegZ}, 0.032, 0.036, 8, true, true)

	// Caged nose worklight
	mgyrcAddNoseHeadlight(ms, 0, 0.78, 1.40, 0.082)
	ms.engine.addTorus([3]float64{0, 0.78, 1.42}, [3]float64{0, 0, 1}, 0.095, 0.012, 12, 6)

	// Heavy welded mast & patched 2-blade overhead rotor
	mastBase := [3]float64{0, 0.46, -0.22}
	mastTop := [3]float64{0, 2.38, -0.36}
	mgyrcAddOverheadRotorAndMast(ms, mastBase, mastTop, 2.68, spinDeg, true, rng)
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{side * 0.30, 0.92, -0.38}, [3]float64{side * 0.04, 1.88, -0.32}, 0.022, 0.020, 8, true, true)
	}

	// Exposed pusher engine & 3-blade propeller
	mgyrcAddPusherEngineAndProp(ms, 1.08, -0.80, -1.18, 0.76, spinDeg, false, rng)

	// Welded lattice steel-tube tail boom + riveted sheet-metal angular rudder
	ms.aluminum.addTube([3]float64{-0.22, 0.46, -0.72}, [3]float64{0, 0.56, -2.06}, 0.024, 0.022, 8, true, true)
	ms.aluminum.addTube([3]float64{0.22, 0.46, -0.72}, [3]float64{0, 0.56, -2.06}, 0.024, 0.022, 8, true, true)
	ms.aluminum.addTube([3]float64{0, 0.92, -0.68}, [3]float64{0, 0.82, -2.06}, 0.022, 0.020, 8, true, true)
	// Angular rusty sheet-metal vertical rudder with hazard stripe
	ms.body.addBox(0, 1.02, -1.94, 0.042, 1.12, 0.56)
	ms.accent.addBox(0, 1.24, -2.08, 0.050, 0.24, 0.30)
	// Horizontal tailplane + brace struts
	ms.body.addBox(0, 0.62, -1.92, 1.24, 0.036, 0.36)
	for _, side := range []float64{-1, 1} {
		ms.aluminum.addTube([3]float64{0, 0.46, -1.86}, [3]float64{side * 0.52, 0.62, -1.92}, 0.014, 0.014, 6, true, true)
	}
	// Rear strobe beacon
	ms.strobe.addEllipsoid(0, 1.62, -1.96, 0.034, 0.040, 0.034, 10, 8)
	ms.glass.addEllipsoid(0, 1.62, -1.96, 0.044, 0.050, 0.044, 10, 8)
}

// ============================================================================
// Build, Scale, Ground, Materials & GLB Export
// ============================================================================

func mgyrcBuild(opts mgyrcOptions) (*scenemodel.Built, mgyrcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgyrcDefaultStyle
	}
	switch style {
	case "sport", "enclosed", "scrap":
	default:
		return nil, mgyrcReport{}, fmt.Errorf("gen mesh gyrocopter: unknown style %q", opts.Style)
	}

	rng := mgyrcNewRNG(opts.Seed)
	ms := mgyrcNewMeshSet()

	switch style {
	case "sport":
		mgyrcBuildSport(ms, opts.Spin, rng)
	case "enclosed":
		mgyrcBuildEnclosed(ms, opts.Spin, rng)
	case "scrap":
		mgyrcBuildScrap(ms, opts.Spin, rng)
	}

	subs := ms.allSubmeshes()

	// Measure natural bounding box
	natMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	natMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < natMin[0] {
				natMin[0] = x
			}
			if y < natMin[1] {
				natMin[1] = y
			}
			if z < natMin[2] {
				natMin[2] = z
			}
			if x > natMax[0] {
				natMax[0] = x
			}
			if y > natMax[1] {
				natMax[1] = y
			}
			if z > natMax[2] {
				natMax[2] = z
			}
		}
	}

	natW := math.Max(natMax[0]-natMin[0], 1e-6)
	natH := math.Max(natMax[1]-natMin[1], 1e-6)
	natD := math.Max(natMax[2]-natMin[2], 1e-6)

	targetH := opts.Height
	if targetH <= 0 {
		targetH = mgyrcDefaultStyleHeight(style)
	}
	scaleY := targetH / natH
	scaleX := scaleY
	scaleZ := scaleY
	if opts.Width > 0 {
		scaleX = opts.Width / natW
	}
	if opts.Depth > 0 {
		scaleZ = opts.Depth / natD
	}

	// Apply scaling (transforming normals by inverse transpose) and ground onto Y = 0
	minY := math.Inf(1)
	invSX, invSY, invSZ := 1.0/scaleX, 1.0/scaleY, 1.0/scaleZ
	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			p.X = float32(float64(p.X) * scaleX)
			p.Y = float32(float64(p.Y) * scaleY)
			p.Z = float32(float64(p.Z) * scaleZ)
			sub.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := sub.normals[i]
			nv := mgyrcNorm3([3]float64{float64(n.X) * invSX, float64(n.Y) * invSY, float64(n.Z) * invSZ})
			sub.normals[i] = math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sub := range subs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	// Style-specific PBR material palette
	var (
		bodyMat     scenemodel.Material
		accentMat   scenemodel.Material
		aluminumMat scenemodel.Material
		carbonMat   scenemodel.Material
		engineMat   scenemodel.Material
		leatherMat  scenemodel.Material
		rubberMat   scenemodel.Material
		glassMat    scenemodel.Material
	)

	switch style {
	case "sport":
		bodyMat = scenemodel.Material{
			Name:      "gyrocopter_racing_fiberglass",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.10, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.12,
		}
		accentMat = scenemodel.Material{
			Name:      "gyrocopter_racing_yellow",
			BaseColor: math3d.Vec4{X: 0.93, Y: 0.68, Z: 0.10, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.10,
		}
		aluminumMat = scenemodel.Material{
			Name:      "gyrocopter_anodized_aluminum",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.83, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		carbonMat = scenemodel.Material{
			Name:      "gyrocopter_carbon_rotor",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.15, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.18,
		}
		engineMat = scenemodel.Material{
			Name:      "gyrocopter_gunmetal_engine",
			BaseColor: math3d.Vec4{X: 0.23, Y: 0.25, Z: 0.28, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.84,
		}
		leatherMat = scenemodel.Material{
			Name:      "gyrocopter_black_leather",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.14, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.04,
		}
		rubberMat = scenemodel.Material{
			Name:      "gyrocopter_tire_rubber",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.02,
		}
		glassMat = scenemodel.Material{
			Name:        "gyrocopter_tinted_windscreen",
			BaseColor:   math3d.Vec4{X: 0.55, Y: 0.72, Z: 0.84, W: 0.34},
			Roughness:   0.08,
			Metallic:    0.08,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	case "enclosed":
		bodyMat = scenemodel.Material{
			Name:      "gyrocopter_pearl_composite",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.15,
		}
		accentMat = scenemodel.Material{
			Name:      "gyrocopter_cobalt_livery",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.36, Z: 0.68, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.45,
		}
		aluminumMat = scenemodel.Material{
			Name:      "gyrocopter_polished_chrome",
			BaseColor: math3d.Vec4{X: 0.83, Y: 0.86, Z: 0.90, W: 1.0},
			Roughness: 0.20,
			Metallic:  0.94,
		}
		carbonMat = scenemodel.Material{
			Name:      "gyrocopter_carbon_rotor",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.13, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.24,
		}
		engineMat = scenemodel.Material{
			Name:      "gyrocopter_titanium_engine",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.26, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.88,
		}
		leatherMat = scenemodel.Material{
			Name:      "gyrocopter_touring_leather",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.14, Z: 0.13, W: 1.0},
			Roughness: 0.60,
			Metallic:  0.05,
		}
		rubberMat = scenemodel.Material{
			Name:      "gyrocopter_tire_rubber",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.11, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		}
		glassMat = scenemodel.Material{
			Name:        "gyrocopter_bubble_canopy",
			BaseColor:   math3d.Vec4{X: 0.48, Y: 0.68, Z: 0.85, W: 0.32},
			Roughness:   0.06,
			Metallic:    0.10,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	case "scrap":
		bodyMat = scenemodel.Material{
			Name:      "gyrocopter_rusty_sheetmetal",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.24, Z: 0.14, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.35,
		}
		accentMat = scenemodel.Material{
			Name:      "gyrocopter_hazard_ochre",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.53, Z: 0.15, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.22,
		}
		aluminumMat = scenemodel.Material{
			Name:      "gyrocopter_welded_steel",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.40, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.80,
		}
		carbonMat = scenemodel.Material{
			Name:      "gyrocopter_patched_blades",
			BaseColor: math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.19, W: 1.0},
			Roughness: 0.64,
			Metallic:  0.42,
		}
		engineMat = scenemodel.Material{
			Name:      "gyrocopter_oily_iron",
			BaseColor: math3d.Vec4{X: 0.21, Y: 0.18, Z: 0.17, W: 1.0},
			Roughness: 0.66,
			Metallic:  0.74,
		}
		leatherMat = scenemodel.Material{
			Name:      "gyrocopter_worn_leather",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.17, Z: 0.11, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.03,
		}
		rubberMat = scenemodel.Material{
			Name:      "gyrocopter_knobby_tire",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.12, W: 1.0},
			Roughness: 0.92,
			Metallic:  0.02,
		}
		glassMat = scenemodel.Material{
			Name:        "gyrocopter_scratched_glass",
			BaseColor:   math3d.Vec4{X: 0.72, Y: 0.68, Z: 0.54, W: 0.38},
			Roughness:   0.24,
			Metallic:    0.06,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
	}

	lampMat := scenemodel.Material{
		Name:      "gyrocopter_landing_lamp",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.05,
	}
	strobeMat := scenemodel.Material{
		Name:      "gyrocopter_strobe_beacon",
		BaseColor: math3d.Vec4{X: 0.48, Y: 0.14, Z: 0.12, W: 1.0},
		Roughness: 0.25,
		Metallic:  0.05,
	}
	if opts.Lit {
		lampMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.85, W: 1.0}
		lampMat.Emissive = math3d.Vec3{X: 3.2, Y: 2.8, Z: 2.1}
		lampMat.Roughness = 0.12

		strobeMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.32, Z: 0.14, W: 1.0}
		strobeMat.Emissive = math3d.Vec3{X: 3.4, Y: 0.65, Z: 0.18}
		strobeMat.Roughness = 0.14
	}

	type mgyrcEntry struct {
		sub *mgyrcSubmesh
		mat scenemodel.Material
	}
	entries := []mgyrcEntry{
		{sub: ms.body, mat: bodyMat},
		{sub: ms.accent, mat: accentMat},
		{sub: ms.aluminum, mat: aluminumMat},
		{sub: ms.carbon, mat: carbonMat},
		{sub: ms.engine, mat: engineMat},
		{sub: ms.leather, mat: leatherMat},
		{sub: ms.rubber, mat: rubberMat},
		{sub: ms.glass, mat: glassMat},
		{sub: ms.lamp, mat: lampMat},
		{sub: ms.strobe, mat: strobeMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gyrocopter")
	if err := root.AddChild(node); err != nil {
		return nil, mgyrcReport{}, fmt.Errorf("gen mesh gyrocopter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gyrocopter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gyrocopter",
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

	rep := mgyrcReport{
		Style:       style,
		Height:      mgyrcCleanFloat(bMax[1] - bMin[1]),
		Width:       mgyrcCleanFloat(bMax[0] - bMin[0]),
		Depth:       mgyrcCleanFloat(bMax[2] - bMin[2]),
		Spin:        mgyrcCleanFloat(opts.Spin),
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mgyrcCleanVec3(bMin),
		BoundsMax:   mgyrcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgyrcWriteGLB(outPath string, opts mgyrcOptions) (mgyrcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgyrcReport{}, errors.New("gen mesh gyrocopter: output path is required")
	}
	built, rep, err := mgyrcBuild(opts)
	if err != nil {
		return mgyrcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgyrcReport{}, fmt.Errorf("gen mesh gyrocopter: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgyrcReport{}, fmt.Errorf("gen mesh gyrocopter: mkdir: %w", err)
	}
	if err := mgyrcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgyrcReport{}, fmt.Errorf("gen mesh gyrocopter: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgyrcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgyrocopter-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
