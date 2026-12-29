package meshq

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
	matvqDefaultWidth  = 0.0
	matvqDefaultDepth  = 0.0
	matvqDefaultHeight = 0.0
	matvqDefaultSteer  = 0.0
	matvqDefaultLit    = true
	matvqDefaultSeed   = int64(1)
)

type matvqOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steer  float64
	Lit    bool
	Seed   int64
}

type matvqReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Steer       float64    `json:"steer"`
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

type matvqResult struct {
	clikit.Result
	matvqReport
}

// matvqStyles maps the -style values of gen mesh quadbike that build the 4x4 utility quad, motocross sport quad and tactical recon 4-wheeler kiln gen mesh atv made, before it was merged into quadbike, to that builder's own style names.
var matvqStyles = map[string]string{"ranch": "utility", "motocross": "sport", "tactical": "tactical"}

// matvqOnly are the flags that only those presets read.
var matvqOnly = []string{"lit"}

// matvqFlags are those presets' own flags.
type matvqFlags struct {
	lit bool
}

func (f *matvqFlags) define(fs *flag.FlagSet) {
	fs.BoolVar(&f.lit, "lit", matvqDefaultLit, "with -style ranch, motocross or tactical, light the twin front LED headlights and rear brake taillight")
}

// matvqArgs are the quadbike flags those presets read besides their own.
type matvqArgs struct {
	preset                       string
	width, length, height, steer float64
	seed                         int64
	out                          string
	asJSON                       bool
	flags                        matvqFlags
}

func matvqPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// matvqRun builds -style ranch, motocross or tactical with those builds' own defaults for every flag left unset: a size of 0, which keeps each build's proportions, no steering and seed 1.
func matvqRun(a *clikit.IO, set map[string]bool, v matvqArgs) error {
	for _, name := range []string{"wheel-radius", "racks", "segments", "paint-color", "frame-color", "tire-color", "seat-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	width := matvqPick(set, "width", v.width, matvqDefaultWidth)
	depth := matvqPick(set, "length", v.length, matvqDefaultDepth)
	height := matvqPick(set, "height", v.height, matvqDefaultHeight)
	steer := matvqPick(set, "steer-angle", v.steer, matvqDefaultSteer)
	seed := matvqPick(set, "seed", v.seed, matvqDefaultSeed)

	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0 with -style %s, got %v", v.preset, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-length must be finite and >= 0 with -style %s, got %v", v.preset, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0 with -style %s, got %v", v.preset, height)
	}
	if math.IsNaN(steer) || math.IsInf(steer, 0) || steer < -30 || steer > 30 {
		return clikit.Usagef("-steer-angle must be finite and in [-30, 30] with -style %s, got %v", v.preset, steer)
	}

	opts := matvqOptions{
		Style:  matvqStyles[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Steer:  steer,
		Lit:    v.flags.lit,
		Seed:   seed,
	}

	rep, err := matvqWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := matvqResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshquadbike"},
		matvqReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, steer=%.1fdeg, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Steer, rep.Lit,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type matvqRNG struct {
	state uint64
}

func matvqNewRNG(seed int64) *matvqRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &matvqRNG{state: s}
}

func (r *matvqRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *matvqRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *matvqRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// ============================================================================
// Vector & Transform Helpers
// ============================================================================

func matvqAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func matvqSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func matvqScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func matvqDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func matvqCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func matvqLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func matvqNorm3(a [3]float64) [3]float64 {
	l := matvqLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func matvqBasisFromDir(dir [3]float64) ([3]float64, [3]float64, [3]float64) {
	t := matvqNorm3(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(matvqDot3(t, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := matvqNorm3(matvqCross3(ref, t))
	v := matvqNorm3(matvqCross3(t, u))
	return t, u, v
}

func matvqRotYAround(p, pivot [3]float64, rad float64) [3]float64 {
	c, s := math.Cos(rad), math.Sin(rad)
	dx := p[0] - pivot[0]
	dz := p[2] - pivot[2]
	return [3]float64{
		pivot[0] + dx*c + dz*s,
		p[1],
		pivot[2] - dx*s + dz*c,
	}
}

func matvqRotYVec(v [3]float64, rad float64) [3]float64 {
	c, s := math.Cos(rad), math.Sin(rad)
	return [3]float64{
		v[0]*c + v[2]*s,
		v[1],
		-v[0]*s + v[2]*c,
	}
}

func matvqCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-7 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func matvqCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{matvqCleanFloat(v[0]), matvqCleanFloat(v[1]), matvqCleanFloat(v[2])}
}

// ============================================================================
// Submesh & Primitive Builders
// ============================================================================

type matvqSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type matvqMeshSet struct {
	body      *matvqSubmesh
	accent    *matvqSubmesh
	steel     *matvqSubmesh
	alloy     *matvqSubmesh
	spring    *matvqSubmesh
	seat      *matvqSubmesh
	tire      *matvqSubmesh
	glass     *matvqSubmesh
	headlight *matvqSubmesh
	taillight *matvqSubmesh
}

func matvqNewMeshSet() *matvqMeshSet {
	return &matvqMeshSet{
		body:      &matvqSubmesh{},
		accent:    &matvqSubmesh{},
		steel:     &matvqSubmesh{},
		alloy:     &matvqSubmesh{},
		spring:    &matvqSubmesh{},
		seat:      &matvqSubmesh{},
		tire:      &matvqSubmesh{},
		glass:     &matvqSubmesh{},
		headlight: &matvqSubmesh{},
		taillight: &matvqSubmesh{},
	}
}

func (ms *matvqMeshSet) allSubmeshes() []*matvqSubmesh {
	return []*matvqSubmesh{
		ms.body, ms.accent, ms.steel, ms.alloy, ms.spring,
		ms.seat, ms.tire, ms.glass, ms.headlight, ms.taillight,
	}
}

func (s *matvqSubmesh) addTri(p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	base := uint32(len(s.positions))
	nv := matvqNorm3(n)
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

func (s *matvqSubmesh) addQuad(p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(s.positions))
	nv := matvqNorm3(n)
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

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (s *matvqSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox adds an oriented box centered at c with orthonormal axes (ax, ay, az) and full extents (sx, sy, sz).
func (s *matvqSubmesh) addOrientedBox(c, ax, ay, az [3]float64, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	rx := matvqNorm3(ax)
	ry := matvqNorm3(ay)
	rz := matvqNorm3(az)
	hx := matvqScale3(rx, sx*0.5)
	hy := matvqScale3(ry, sy*0.5)
	hz := matvqScale3(rz, sz*0.5)

	pt := func(ix, iy, iz float64) [3]float64 {
		return [3]float64{
			c[0] + hx[0]*ix + hy[0]*iy + hz[0]*iz,
			c[1] + hx[1]*ix + hy[1]*iy + hz[1]*iz,
			c[2] + hx[2]*ix + hy[2]*iy + hz[2]*iz,
		}
	}

	// +Y top
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ry,
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), matvqScale3(ry, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z front
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), rz,
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), matvqScale3(rz, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), rx,
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), matvqScale3(rx, -1),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
}

// addCylinder adds a tapered cylinder from p0 to p1 with radii r0, r1.
func (s *matvqSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := matvqSub3(p1, p0)
	length := matvqLen3(axis)
	if length < 1e-6 {
		return
	}
	t, u, v := matvqBasisFromDir(axis)
	slope := (r0 - r1) / length

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := matvqAdd3(matvqScale3(u, ca), matvqScale3(v, sa))
		n := matvqNorm3(matvqAdd3(radial, matvqScale3(t, slope)))
		n32 := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

		q0 := matvqAdd3(p0, matvqScale3(radial, r0))
		q1 := matvqAdd3(p1, matvqScale3(radial, r1))
		uCoord := float32(i) / float32(segs)

		s.positions = append(s.positions,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
		)
		s.normals = append(s.normals, n32, n32)
		s.uvs = append(s.uvs,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}

	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 2
		d := a + 3
		s.indices = append(s.indices, a, c, d, a, d, b)
	}

	if cap0 && r0 > 1e-6 {
		negT := matvqScale3(t, -1)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			rA := matvqAdd3(matvqScale3(u, math.Cos(a0)*r0), matvqScale3(v, math.Sin(a0)*r0))
			rB := matvqAdd3(matvqScale3(u, math.Cos(a1)*r0), matvqScale3(v, math.Sin(a1)*r0))
			s.addTri(p0, matvqAdd3(p0, rB), matvqAdd3(p0, rA), negT,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			rA := matvqAdd3(matvqScale3(u, math.Cos(a0)*r1), matvqScale3(v, math.Sin(a0)*r1))
			rB := matvqAdd3(matvqScale3(u, math.Cos(a1)*r1), matvqScale3(v, math.Sin(a1)*r1))
			s.addTri(p1, matvqAdd3(p1, rA), matvqAdd3(p1, rB), t,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

// addTube sweeps a circular tube of radius r along a polyline with parallel-transport framing.
func (s *matvqSubmesh) addTube(pts [][3]float64, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = matvqNorm3(matvqSub3(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = matvqNorm3(matvqSub3(pts[nPts-1], pts[nPts-2]))
		} else {
			d0 := matvqNorm3(matvqSub3(pts[i], pts[i-1]))
			d1 := matvqNorm3(matvqSub3(pts[i+1], pts[i]))
			sum := matvqAdd3(d0, d1)
			if matvqLen3(sum) < 1e-6 {
				tangents[i] = d1
			} else {
				tangents[i] = matvqNorm3(sum)
			}
		}
	}

	us := make([][3]float64, nPts)
	vs := make([][3]float64, nPts)
	_, us[0], vs[0] = matvqBasisFromDir(tangents[0])
	for i := 1; i < nPts; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uPrev := us[i-1]
		proj := matvqSub3(uPrev, matvqScale3(tCur, matvqDot3(uPrev, tCur)))
		if matvqLen3(proj) < 1e-5 {
			_, us[i], vs[i] = matvqBasisFromDir(tCur)
		} else {
			us[i] = matvqNorm3(proj)
			vs[i] = matvqNorm3(matvqCross3(tCur, us[i]))
		}
		_ = tPrev
	}

	base := uint32(len(s.positions))
	vAccum := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			vAccum += matvqLen3(matvqSub3(pts[i], pts[i-1]))
		}
		for j := 0; j <= segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := matvqAdd3(matvqScale3(us[i], ca), matvqScale3(vs[i], sa))
			p := matvqAdd3(pts[i], matvqScale3(n, r))
			s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			s.normals = append(s.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(j) / float32(segs), Y: float32(vAccum)})
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < nPts-1; i++ {
		row0 := base + uint32(i)*stride
		row1 := base + uint32(i+1)*stride
		for j := 0; j < segs; j++ {
			a := row0 + uint32(j)
			b := row1 + uint32(j)
			c := row0 + uint32(j+1)
			d := row1 + uint32(j+1)
			s.indices = append(s.indices, a, c, d, a, d, b)
		}
	}

	if capEnds {
		negT := matvqScale3(tangents[0], -1)
		for j := 0; j < segs; j++ {
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(j+1) / float64(segs)
			pA := matvqAdd3(pts[0], matvqAdd3(matvqScale3(us[0], math.Cos(a0)*r), matvqScale3(vs[0], math.Sin(a0)*r)))
			pB := matvqAdd3(pts[0], matvqAdd3(matvqScale3(us[0], math.Cos(a1)*r), matvqScale3(vs[0], math.Sin(a1)*r)))
			s.addTri(pts[0], pB, pA, negT, [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
		last := nPts - 1
		for j := 0; j < segs; j++ {
			a0 := 2 * math.Pi * float64(j) / float64(segs)
			a1 := 2 * math.Pi * float64(j+1) / float64(segs)
			pA := matvqAdd3(pts[last], matvqAdd3(matvqScale3(us[last], math.Cos(a0)*r), matvqScale3(vs[last], math.Sin(a0)*r)))
			pB := matvqAdd3(pts[last], matvqAdd3(matvqScale3(us[last], math.Cos(a1)*r), matvqScale3(vs[last], math.Sin(a1)*r)))
			s.addTri(pts[last], pA, pB, tangents[last], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

// addCoilSpring builds a 3D helical coil spring between p0 and p1.
func (s *matvqSubmesh) addCoilSpring(p0, p1 [3]float64, coilR, wireR float64, turns float64, steps int) {
	axis := matvqSub3(p1, p0)
	length := matvqLen3(axis)
	if length < 1e-5 || steps < 8 {
		return
	}
	t, u, v := matvqBasisFromDir(axis)
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		frac := float64(i) / float64(steps)
		ang := 2 * math.Pi * turns * frac
		center := matvqAdd3(p0, matvqScale3(t, length*frac))
		off := matvqAdd3(matvqScale3(u, math.Cos(ang)*coilR), matvqScale3(v, math.Sin(ang)*coilR))
		pts[i] = matvqAdd3(center, off)
	}
	s.addTube(pts, wireR, 6, true)
}

// matvqSection defines a symmetric cross-section in the XY plane at a given Z coordinate.
type matvqSection struct {
	z        float64
	yBot     float64
	yTop     float64
	halfWBot float64
	halfWTop float64
	crown    float64 // vertical crown arch at center top
}

// addLoftSections lofts a closed sculpted hull across a sequence of cross-sections ordered by increasing or decreasing Z.
func (s *matvqSubmesh) addLoftSections(secs []matvqSection) {
	if len(secs) < 2 {
		return
	}
	// Each section ring has 6 vertices around the perimeter (CCW looking from +Z):
	// 0: bottom-left, 1: bottom-right, 2: top-right, 3: top-center-crown, 4: top-left
	ringOf := func(sec matvqSection) [5][3]float64 {
		return [5][3]float64{
			{-sec.halfWBot, sec.yBot, sec.z},
			{sec.halfWBot, sec.yBot, sec.z},
			{sec.halfWTop, sec.yTop, sec.z},
			{0, sec.yTop + sec.crown, sec.z},
			{-sec.halfWTop, sec.yTop, sec.z},
		}
	}

	// Ensure section ordering progresses in +Z for consistent outward winding.
	ordered := make([]matvqSection, len(secs))
	copy(ordered, secs)
	if ordered[len(ordered)-1].z < ordered[0].z {
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}

	for i := 0; i < len(ordered)-1; i++ {
		r0 := ringOf(ordered[i])
		r1 := ringOf(ordered[i+1])
		v0 := float64(i) / float64(len(ordered)-1)
		v1 := float64(i+1) / float64(len(ordered)-1)
		for k := 0; k < 5; k++ {
			kn := (k + 1) % 5
			p0, p1, p2, p3 := r0[k], r0[kn], r1[kn], r1[k]
			// Outward normal: (p3 - p0) x (p1 - p0) when ring is CCW in XY looking from +Z
			e1 := matvqSub3(p3, p0)
			e2 := matvqSub3(p1, p0)
			n := matvqCross3(e1, e2)
			if matvqLen3(n) < 1e-8 {
				continue
			}
			u0 := float64(k) / 5.0
			u1 := float64(k+1) / 5.0
			s.addQuad(p0, p3, p2, p1, n,
				[2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Rear cap (-Z) at ordered[0]
	rStart := ringOf(ordered[0])
	cStart := [3]float64{0, 0.5 * (ordered[0].yBot + ordered[0].yTop), ordered[0].z}
	for k := 0; k < 5; k++ {
		kn := (k + 1) % 5
		s.addTri(cStart, rStart[kn], rStart[k], [3]float64{0, 0, -1},
			[2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
	}

	// Front cap (+Z) at ordered[last]
	rEnd := ringOf(ordered[len(ordered)-1])
	cEnd := [3]float64{0, 0.5 * (ordered[len(ordered)-1].yBot + ordered[len(ordered)-1].yTop), ordered[len(ordered)-1].z}
	for k := 0; k < 5; k++ {
		kn := (k + 1) % 5
		s.addTri(cEnd, rEnd[k], rEnd[kn], [3]float64{0, 0, 1},
			[2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
	}
}

// ============================================================================
// Style Specifications
// ============================================================================

type matvqSpec struct {
	wheelbase      float64
	frontTrackHalf float64
	rearTrackHalf  float64
	frontWheelR    float64
	rearWheelR     float64
	frontTireW     float64
	rearTireW      float64
	chassisY       float64
	bodyY          float64
	seatY          float64
	steerHeadZ     float64
	steerHeadY     float64
	barWidth       float64
	barY           float64
	barZ           float64
	lugCount       int
	defaultH       float64
}

func matvqSpecForStyle(style string) matvqSpec {
	switch style {
	case "sport":
		return matvqSpec{
			wheelbase:      1.26,
			frontTrackHalf: 0.49,
			rearTrackHalf:  0.48,
			frontWheelR:    0.265,
			rearWheelR:     0.255,
			frontTireW:     0.185,
			rearTireW:      0.235,
			chassisY:       0.27,
			bodyY:          0.62,
			seatY:          0.77,
			steerHeadZ:     0.42,
			steerHeadY:     0.78,
			barWidth:       0.78,
			barY:           1.04,
			barZ:           0.34,
			lugCount:       16,
			defaultH:       1.12,
		}
	case "tactical":
		return matvqSpec{
			wheelbase:      1.34,
			frontTrackHalf: 0.47,
			rearTrackHalf:  0.47,
			frontWheelR:    0.315,
			rearWheelR:     0.315,
			frontTireW:     0.235,
			rearTireW:      0.265,
			chassisY:       0.33,
			bodyY:          0.73,
			seatY:          0.88,
			steerHeadZ:     0.44,
			steerHeadY:     0.90,
			barWidth:       0.80,
			barY:           1.17,
			barZ:           0.35,
			lugCount:       18,
			defaultH:       1.72,
		}
	default: // utility
		return matvqSpec{
			wheelbase:      1.32,
			frontTrackHalf: 0.46,
			rearTrackHalf:  0.46,
			frontWheelR:    0.310,
			rearWheelR:     0.310,
			frontTireW:     0.230,
			rearTireW:      0.260,
			chassisY:       0.32,
			bodyY:          0.72,
			seatY:          0.87,
			steerHeadZ:     0.43,
			steerHeadY:     0.89,
			barWidth:       0.80,
			barY:           1.16,
			barZ:           0.34,
			lugCount:       16,
			defaultH:       1.28,
		}
	}
}

// ============================================================================
// Wheel & Suspension Assembly
// ============================================================================

// matvqAddWheel builds a chunky deep-lugged off-road balloon tire, dished alloy rim, hub, lugs, and brake rotor.
// side is -1 for left, +1 for right. steerRad rotates the entire wheel around its vertical center axis.
func matvqAddWheel(ms *matvqMeshSet, cx, cy, cz, outerR, width float64, side int, steerRad float64, lugCount int, phase float64, beadlock bool) {
	pivot := [3]float64{cx, cy, cz}
	rotPt := func(lx, ly, lz float64) [3]float64 {
		p := [3]float64{cx + lx, cy + ly, cz + lz}
		if math.Abs(steerRad) > 1e-7 {
			return matvqRotYAround(p, pivot, steerRad)
		}
		return p
	}
	rotVec := func(vx, vy, vz float64) [3]float64 {
		v := [3]float64{vx, vy, vz}
		if math.Abs(steerRad) > 1e-7 {
			return matvqRotYVec(v, steerRad)
		}
		return v
	}

	lugH := outerR * 0.068
	carcassR := outerR - lugH
	rimR := outerR * 0.48
	hw := width * 0.5

	// Balloon tire profile revolved around the wheel X axis: (localX, radius)
	profile := [][2]float64{
		{-hw * 0.78, rimR},
		{-hw * 0.98, rimR + (carcassR-rimR)*0.42},
		{-hw, carcassR * 0.94},
		{-hw * 0.80, carcassR},
		{hw * 0.80, carcassR},
		{hw, carcassR * 0.94},
		{hw * 0.98, rimR + (carcassR-rimR)*0.42},
		{hw * 0.78, rimR},
	}

	radialSegs := 24
	pCount := len(profile)
	base := uint32(len(ms.tire.positions))

	for i := 0; i <= radialSegs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(radialSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		uCoord := float32(i) / float32(radialSegs)

		for j := 0; j < pCount; j++ {
			lx := profile[j][0]
			r := profile[j][1]
			ly := r * sa
			lz := r * ca

			// Compute smooth profile normal in (x, r) plane
			var dx, dr float64
			if j == 0 {
				dx = profile[1][0] - profile[0][0]
				dr = profile[1][1] - profile[0][1]
			} else if j == pCount-1 {
				dx = profile[j][0] - profile[j-1][0]
				dr = profile[j][1] - profile[j-1][1]
			} else {
				dx = profile[j+1][0] - profile[j-1][0]
				dr = profile[j+1][1] - profile[j-1][1]
			}
			// Profile runs from -x to +x along outer surface, so outward normal in (x,r) is (-dr, dx)
			nx := -dr
			nr := dx
			nLen := math.Sqrt(nx*nx + nr*nr)
			if nLen < 1e-8 {
				nx, nr = 0, 1
			} else {
				nx /= nLen
				nr /= nLen
			}

			wp := rotPt(lx, ly, lz)
			wn := matvqNorm3(rotVec(nx, nr*sa, nr*ca))
			ms.tire.positions = append(ms.tire.positions, math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])})
			ms.tire.normals = append(ms.tire.normals, math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])})
			ms.tire.uvs = append(ms.tire.uvs, math3d.Vec2{X: uCoord, Y: float32(j) / float32(pCount-1)})
		}
	}

	stride := uint32(pCount)
	for i := 0; i < radialSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := base + uint32(i+1)*stride
		for j := 0; j < pCount-1; j++ {
			a := row0 + uint32(j)
			b := row0 + uint32(j+1)
			c := row1 + uint32(j)
			d := row1 + uint32(j+1)
			ms.tire.indices = append(ms.tire.indices, a, b, d, a, d, c)
		}
	}

	// Deep-lugged staggered chevron tread blocks around the circumference
	lugThick := 2 * math.Pi * outerR / float64(lugCount) * 0.42
	lugSpanW := width * 0.44
	for i := 0; i < lugCount; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(lugCount)
		for _, half := range []float64{-1, 1} {
			a := ang + half*0.11
			ca, sa := math.Cos(a), math.Sin(a)
			rMid := carcassR + lugH*0.42
			lx := half * (width * 0.21)
			ly := rMid * sa
			lz := rMid * ca

			center := rotPt(lx, ly, lz)
			radDir := rotVec(0, sa, ca)
			tanDir := rotVec(0, ca, -sa)
			axDir := rotVec(1, 0, 0)
			// Slight chevron skew
			skew := half * 0.26
			lugAxisX := matvqNorm3(matvqAdd3(axDir, matvqScale3(tanDir, skew)))
			lugAxisZ := matvqNorm3(matvqCross3(lugAxisX, radDir))
			lugAxisX = matvqNorm3(matvqCross3(radDir, lugAxisZ))

			ms.tire.addOrientedBox(center, lugAxisX, radDir, lugAxisZ, lugSpanW, lugH*1.12, lugThick)
		}
	}

	// Dished alloy wheel rim barrel + outer lip + recessed hub plate
	sF := float64(side)
	innerRimPt := rotPt(-sF*hw*0.72, 0, 0)
	outerRimPt := rotPt(sF*hw*0.72, 0, 0)
	ms.alloy.addCylinder(innerRimPt, outerRimPt, rimR*1.02, rimR*1.02, 18, false, false)

	// Recessed center hub disc
	hubIn := rotPt(-sF*hw*0.25, 0, 0)
	hubOut := rotPt(sF*hw*0.22, 0, 0)
	ms.alloy.addCylinder(hubIn, hubOut, rimR*0.86, rimR*0.86, 16, true, true)

	// Center axle cap + 4 wheel spokes + lug bolts
	capStart := rotPt(sF*hw*0.18, 0, 0)
	capEnd := rotPt(sF*hw*0.46, 0, 0)
	ms.steel.addCylinder(capStart, capEnd, rimR*0.26, rimR*0.20, 12, true, true)

	for k := 0; k < 4; k++ {
		a := phase + float64(k)*math.Pi*0.5
		ca, sa := math.Cos(a), math.Sin(a)
		spStart := rotPt(sF*hw*0.24, rimR*0.20*sa, rimR*0.20*ca)
		spEnd := rotPt(sF*hw*0.58, rimR*0.92*sa, rimR*0.92*ca)
		ms.alloy.addCylinder(spStart, spEnd, rimR*0.10, rimR*0.08, 6, true, true)

		// Lug bolt
		boltA := a + math.Pi*0.25
		b0 := rotPt(sF*hw*0.20, rimR*0.38*math.Sin(boltA), rimR*0.38*math.Cos(boltA))
		b1 := rotPt(sF*hw*0.34, rimR*0.38*math.Sin(boltA), rimR*0.38*math.Cos(boltA))
		ms.steel.addCylinder(b0, b1, rimR*0.045, rimR*0.045, 6, false, true)
	}

	// Optional beadlock ring on outer rim edge
	if beadlock {
		bl0 := rotPt(sF*hw*0.64, 0, 0)
		bl1 := rotPt(sF*hw*0.76, 0, 0)
		ms.steel.addCylinder(bl0, bl1, rimR*1.05, rimR*1.03, 18, false, false)
	}

	// Inner brake rotor disc
	rot0 := rotPt(-sF*hw*0.66, 0, 0)
	rot1 := rotPt(-sF*hw*0.74, 0, 0)
	ms.alloy.addCylinder(rot0, rot1, rimR*0.68, rimR*0.68, 16, true, true)
}

// ============================================================================
// Core ATV Builders
// ============================================================================

func matvqBuildCore(ms *matvqMeshSet, opts matvqOptions, spec matvqSpec, rng *matvqRNG) {
	steerRad := opts.Steer * math.Pi / 180.0
	frontZ := spec.wheelbase * 0.5
	rearZ := -spec.wheelbase * 0.5
	isSport := opts.Style == "sport"
	isTactical := opts.Style == "tactical"
	beadlock := isSport || isTactical

	// 1. Four off-road balloon tires & rims (grounded so lowest point is y = 0)
	for _, side := range []int{-1, 1} {
		sF := float64(side)
		fPhase := rng.rangeFloat(0, 0.35)
		rPhase := rng.rangeFloat(0, 0.35)
		matvqAddWheel(ms, sF*spec.frontTrackHalf, spec.frontWheelR, frontZ, spec.frontWheelR, spec.frontTireW, side, steerRad, spec.lugCount, fPhase, beadlock)
		matvqAddWheel(ms, sF*spec.rearTrackHalf, spec.rearWheelR, rearZ, spec.rearWheelR, spec.rearTireW, side, 0, spec.lugCount, rPhase, beadlock)
	}

	// 2. Tubular Steel Chassis Frame, Skid Plate & Engine Block
	railX := 0.165
	railR := 0.020
	for _, side := range []float64{-1, 1} {
		// Lower main frame rail
		ms.steel.addTube([][3]float64{
			{side * railX, spec.chassisY + 0.06, rearZ - 0.08},
			{side * railX, spec.chassisY, rearZ + 0.14},
			{side * railX, spec.chassisY, frontZ - 0.12},
			{side * (railX * 0.85), spec.chassisY + 0.14, frontZ + 0.06},
		}, railR, 8, true)

		// Upper cradle rail
		ms.steel.addTube([][3]float64{
			{side * (railX * 0.90), spec.bodyY - 0.06, rearZ - 0.14},
			{side * (railX * 0.92), spec.bodyY - 0.03, 0.0},
			{side * (railX * 0.85), spec.bodyY - 0.02, frontZ - 0.05},
			{side * (railX * 0.85), spec.chassisY + 0.14, frontZ + 0.06},
		}, railR*0.88, 8, true)

		// Vertical chassis gusset posts
		ms.steel.addCylinder(
			[3]float64{side * railX, spec.chassisY, -0.22},
			[3]float64{side * (railX * 0.92), spec.bodyY - 0.03, -0.22},
			railR*0.75, railR*0.75, 6, true, true,
		)
		ms.steel.addCylinder(
			[3]float64{side * railX, spec.chassisY, 0.28},
			[3]float64{side * (railX * 0.88), spec.bodyY - 0.02, 0.28},
			railR*0.75, railR*0.75, 6, true, true,
		)
	}

	// Crossmembers
	for _, cz := range []float64{rearZ + 0.14, -0.18, 0.22, frontZ - 0.06} {
		ms.steel.addCylinder(
			[3]float64{-railX, spec.chassisY, cz},
			[3]float64{railX, spec.chassisY, cz},
			railR*0.85, railR*0.85, 6, true, true,
		)
	}

	// Underbody skid plate
	ms.accent.addBox(0, spec.chassisY-0.022, 0.02, railX*2.15, 0.018, spec.wheelbase*0.76)

	// Engine crankcase, cylinder head & cooling fins
	engY := spec.chassisY + 0.14
	ms.alloy.addBox(0, engY, 0.04, 0.27, 0.21, 0.34)
	ms.steel.addBox(0, engY+0.13, 0.06, 0.19, 0.13, 0.22)
	for f := 0; f < 4; f++ {
		fy := engY + 0.08 + float64(f)*0.032
		ms.alloy.addBox(0, fy, 0.06, 0.23, 0.010, 0.25)
	}
	// Side clutch & stator covers
	ms.alloy.addCylinder([3]float64{-0.14, engY - 0.02, 0.02}, [3]float64{-0.18, engY - 0.02, 0.02}, 0.095, 0.085, 12, true, true)
	ms.alloy.addCylinder([3]float64{0.14, engY - 0.02, 0.02}, [3]float64{0.18, engY - 0.02, 0.02}, 0.095, 0.085, 12, true, true)

	// Front differential & rear axle / swingarm housing
	ms.alloy.addBox(0, spec.frontWheelR, frontZ, 0.18, 0.14, 0.18)
	ms.steel.addCylinder(
		[3]float64{-spec.rearTrackHalf + spec.rearTireW*0.45, spec.rearWheelR, rearZ},
		[3]float64{spec.rearTrackHalf - spec.rearTireW*0.45, spec.rearWheelR, rearZ},
		0.032, 0.032, 10, true, true,
	)
	ms.alloy.addBox(0, spec.rearWheelR, rearZ, 0.20, 0.16, 0.18)

	// 3. Double A-Arm Front Suspension, Coil-Over Shocks & Rear Suspension
	armSub := ms.steel
	if isSport {
		armSub = ms.alloy
	}
	for _, side := range []float64{-1, 1} {
		// Front wheel knuckle center (inner edge of hub)
		knuckleX := side * (spec.frontTrackHalf - spec.frontTireW*0.52)
		knuckleLo := [3]float64{knuckleX, spec.frontWheelR - 0.05, frontZ}
		knuckleHi := [3]float64{knuckleX, spec.frontWheelR + 0.07, frontZ}

		// Lower A-arm (two converging tubes)
		armSub.addCylinder([3]float64{side * railX, spec.chassisY + 0.01, frontZ - 0.13}, knuckleLo, 0.016, 0.014, 8, true, true)
		armSub.addCylinder([3]float64{side * railX, spec.chassisY + 0.01, frontZ + 0.11}, knuckleLo, 0.016, 0.014, 8, true, true)

		// Upper A-arm
		armSub.addCylinder([3]float64{side * railX, spec.chassisY + 0.15, frontZ - 0.11}, knuckleHi, 0.014, 0.012, 8, true, true)
		armSub.addCylinder([3]float64{side * railX, spec.chassisY + 0.15, frontZ + 0.09}, knuckleHi, 0.014, 0.012, 8, true, true)

		// Steering knuckle upright
		ms.alloy.addCylinder(knuckleLo, knuckleHi, 0.022, 0.022, 8, true, true)

		// Front drive half-shaft (CV axle) for 4x4 utility/tactical
		if !isSport {
			ms.steel.addCylinder(
				[3]float64{side * 0.09, spec.frontWheelR, frontZ},
				[3]float64{knuckleX, spec.frontWheelR, frontZ},
				0.018, 0.018, 8, true, true,
			)
		}

		// Tie-rod connecting steering stem pitman to front knuckle (follows steer angle)
		pivot := [3]float64{side * spec.frontTrackHalf, spec.frontWheelR, frontZ}
		tieOuter := matvqRotYAround([3]float64{knuckleX, spec.frontWheelR + 0.02, frontZ - 0.06}, pivot, steerRad)
		tieInner := [3]float64{side * 0.06, spec.chassisY + 0.08, frontZ - 0.14}
		ms.alloy.addCylinder(tieInner, tieOuter, 0.010, 0.010, 6, true, true)

		// Front coil-over shock absorber
		shockTop := [3]float64{side * (railX + 0.03), spec.bodyY - 0.02, frontZ}
		shockBot := [3]float64{side * (railX + (spec.frontTrackHalf-spec.frontTireW*0.52-railX)*0.68), spec.frontWheelR - 0.02, frontZ}
		ms.alloy.addCylinder(shockTop, shockBot, 0.014, 0.012, 8, true, true)
		springTop := matvqAdd3(shockTop, matvqScale3(matvqSub3(shockBot, shockTop), 0.14))
		springBot := matvqAdd3(shockTop, matvqScale3(matvqSub3(shockBot, shockTop), 0.84))
		ms.spring.addCoilSpring(springTop, springBot, 0.032, 0.0085, 6.5, 42)
		if isSport {
			// Piggyback anodized shock reservoir
			resTop := matvqAdd3(shockTop, [3]float64{side * 0.025, -0.02, 0.045})
			resBot := matvqAdd3(resTop, [3]float64{0, -0.11, 0})
			ms.alloy.addCylinder(resTop, resBot, 0.020, 0.020, 8, true, true)
		}

		// Rear swingarm / independent rear trailing arms & rear coil-over shocks
		rAxleOuter := [3]float64{side * (spec.rearTrackHalf - spec.rearTireW*0.52), spec.rearWheelR, rearZ}
		armSub.addCylinder([3]float64{side * railX, spec.chassisY + 0.02, -0.15}, rAxleOuter, 0.020, 0.018, 8, true, true)
		if !isSport {
			// Independent rear upper arm + dual rear coil-over shocks
			armSub.addCylinder(
				[3]float64{side * railX, spec.chassisY + 0.14, rearZ + 0.06},
				[3]float64{rAxleOuter[0], spec.rearWheelR + 0.06, rearZ},
				0.015, 0.013, 8, true, true,
			)
			rShockTop := [3]float64{side * (railX + 0.04), spec.bodyY - 0.04, rearZ + 0.04}
			rShockBot := [3]float64{side * (spec.rearTrackHalf - spec.rearTireW*0.62), spec.rearWheelR + 0.02, rearZ}
			ms.alloy.addCylinder(rShockTop, rShockBot, 0.014, 0.012, 8, true, true)
			rs0 := matvqAdd3(rShockTop, matvqScale3(matvqSub3(rShockBot, rShockTop), 0.16))
			rs1 := matvqAdd3(rShockTop, matvqScale3(matvqSub3(rShockBot, rShockTop), 0.84))
			ms.spring.addCoilSpring(rs0, rs1, 0.032, 0.0085, 6.0, 38)
		}
	}

	if isSport {
		// Sport central mono-shock rear suspension
		mTop := [3]float64{0, spec.bodyY - 0.04, rearZ + 0.24}
		mBot := [3]float64{0, spec.rearWheelR + 0.06, rearZ + 0.08}
		ms.alloy.addCylinder(mTop, mBot, 0.018, 0.015, 8, true, true)
		ms0 := matvqAdd3(mTop, matvqScale3(matvqSub3(mBot, mTop), 0.16))
		ms1 := matvqAdd3(mTop, matvqScale3(matvqSub3(mBot, mTop), 0.84))
		ms.spring.addCoilSpring(ms0, ms1, 0.042, 0.010, 6.0, 38)
	}

	// 4. Sculpted Fuel Tank Fairing, Center Body & Saddle Seat
	matvqBuildBodywork(ms, opts, spec)

	// 5. Steering Column, Handlebars, Grips, Levers & Instrument Dash (rotated by -steer)
	matvqBuildSteering(ms, opts, spec, steerRad)

	// 6. Exhaust Header & Brushed Aluminum Muffler(s)
	matvqBuildExhaust(ms, opts, spec)

	// 7. Footwells / Nerf Bars
	matvqBuildFootrests(ms, opts, spec)

	// 8. Style-Specific Equipment (Racks, Bull-Bar, Winch, Snorkel, Hitch, Ammo Cases, Whip Antenna)
	switch opts.Style {
	case "utility":
		matvqBuildUtilityEquipment(ms, spec)
	case "sport":
		matvqBuildSportEquipment(ms, spec)
	case "tactical":
		matvqBuildTacticalEquipment(ms, spec)
	}
}

func matvqBuildBodywork(ms *matvqMeshSet, opts matvqOptions, spec matvqSpec) {
	frontZ := spec.wheelbase * 0.5
	rearZ := -spec.wheelbase * 0.5
	isSport := opts.Style == "sport"

	// Sculpted central body & fuel tank fairing (lofted spine from rear tail to front nose)
	noseZ := frontZ + 0.30
	tailZ := rearZ - 0.26
	if isSport {
		noseZ = frontZ + 0.24
		tailZ = rearZ - 0.20
	}

	hullSecs := []matvqSection{
		{z: tailZ, yBot: spec.bodyY - 0.06, yTop: spec.bodyY + 0.05, halfWBot: 0.18, halfWTop: 0.20, crown: 0.02},
		{z: rearZ + 0.05, yBot: spec.bodyY - 0.12, yTop: spec.bodyY + 0.08, halfWBot: 0.21, halfWTop: 0.23, crown: 0.03},
		{z: -0.10, yBot: spec.chassisY + 0.22, yTop: spec.bodyY + 0.09, halfWBot: 0.17, halfWTop: 0.19, crown: 0.03},
		{z: 0.16, yBot: spec.chassisY + 0.24, yTop: spec.bodyY + 0.19, halfWBot: 0.18, halfWTop: 0.21, crown: 0.05}, // fuel tank crest
		{z: 0.42, yBot: spec.chassisY + 0.26, yTop: spec.bodyY + 0.17, halfWBot: 0.20, halfWTop: 0.23, crown: 0.04}, // front cowl shoulder
		{z: frontZ + 0.12, yBot: spec.chassisY + 0.28, yTop: spec.bodyY + 0.11, halfWBot: 0.19, halfWTop: 0.21, crown: 0.03},
		{z: noseZ, yBot: spec.chassisY + 0.30, yTop: spec.bodyY + 0.02, halfWBot: 0.14, halfWTop: 0.15, crown: 0.015},
	}
	if isSport {
		// Lower, sharper racing tank & nose profile
		hullSecs[3].yTop = spec.bodyY + 0.15
		hullSecs[5].halfWTop = 0.17
		hullSecs[6].halfWTop = 0.10
		hullSecs[6].halfWBot = 0.11
	}
	ms.body.addLoftSections(hullSecs)

	// Fuel filler cap on tank top
	capY := spec.bodyY + 0.235
	if isSport {
		capY = spec.bodyY + 0.195
	}
	ms.steel.addCylinder([3]float64{0, capY - 0.02, 0.21}, [3]float64{0, capY + 0.018, 0.21}, 0.036, 0.034, 12, false, true)

	// Front radiator grille inset at nose
	ms.steel.addOrientedBox(
		[3]float64{0, spec.chassisY + 0.34, noseZ - 0.01},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.96, 0.28},
		[3]float64{0, -0.28, 0.96},
		0.22, 0.13, 0.03,
	)

	// Front and Rear Mudguard Fenders
	fenderOuterX := spec.frontTrackHalf + spec.frontTireW*0.44
	rearFenderOuterX := spec.rearTrackHalf + spec.rearTireW*0.44
	if isSport {
		// Sport: sharp swept-back wing fenders (narrower, tapered, angled)
		for _, side := range []float64{-1, 1} {
			// Front racing hawk-wing fender
			ms.body.addOrientedBox(
				[3]float64{side * 0.34, spec.bodyY + 0.08, frontZ - 0.05},
				[3]float64{0.96, -0.18 * side, -0.20 * side},
				[3]float64{0.18 * side, 0.98, 0.06},
				[3]float64{0.20 * side, -0.04, 0.98},
				0.34, 0.028, 0.42,
			)
			// Racing white accent stripe on front fender
			ms.accent.addOrientedBox(
				[3]float64{side * 0.24, spec.bodyY + 0.11, frontZ - 0.10},
				[3]float64{0.98, -0.10 * side, 0},
				[3]float64{0.10 * side, 0.99, 0},
				[3]float64{0, 0, 1},
				0.12, 0.014, 0.34,
			)
			// Compact swept rear fender
			ms.body.addOrientedBox(
				[3]float64{side * 0.33, spec.bodyY + 0.05, rearZ + 0.06},
				[3]float64{0.97, -0.15 * side, 0.15 * side},
				[3]float64{0.15 * side, 0.98, -0.06},
				[3]float64{-0.15 * side, 0.06, 0.98},
				0.32, 0.028, 0.48,
			)
		}
	} else {
		// Utility & Tactical: wide flat-topped mudguard fenders with downward outer lips & splash flaps
		fDeckW := fenderOuterX - 0.18
		rDeckW := rearFenderOuterX - 0.18
		for _, side := range []float64{-1, 1} {
			// Front fender top deck
			ms.body.addBox(side*(0.18+fDeckW*0.5), spec.bodyY+0.07, frontZ+0.04, fDeckW, 0.032, 0.62)
			// Front fender front lip (angled down)
			ms.body.addOrientedBox(
				[3]float64{side * (0.18 + fDeckW*0.5), spec.bodyY + 0.01, frontZ + 0.35},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.72, 0.69},
				[3]float64{0, -0.69, 0.72},
				fDeckW, 0.030, 0.16,
			)
			// Front outer flare skirt
			ms.seat.addBox(side*(fenderOuterX+0.01), spec.bodyY+0.04, frontZ+0.04, 0.024, 0.065, 0.60)

			// Rear fender top deck
			ms.body.addBox(side*(0.18+rDeckW*0.5), spec.bodyY+0.06, rearZ-0.02, rDeckW, 0.032, 0.64)
			// Rear fender back drop skirt
			ms.body.addOrientedBox(
				[3]float64{side * (0.18 + rDeckW*0.5), spec.bodyY - 0.01, rearZ - 0.34},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.78, -0.62},
				[3]float64{0, 0.62, 0.78},
				rDeckW, 0.030, 0.18,
			)
			// Rear outer flare skirt & rubber mudflap
			ms.seat.addBox(side*(rearFenderOuterX+0.01), spec.bodyY+0.03, rearZ-0.02, 0.024, 0.065, 0.62)
			ms.seat.addBox(side*(0.18+rDeckW*0.5), spec.bodyY-0.13, rearZ-0.37, rDeckW*0.82, 0.16, 0.018)
		}
	}

	// Twin Front LED Headlights + Clear Lenses + Bezels
	hlZ := noseZ - 0.04
	hlY := spec.bodyY + 0.06
	hlX := 0.21
	if isSport {
		hlX = 0.14
		hlY = spec.bodyY + 0.05
	}
	for _, side := range []float64{-1, 1} {
		// Housing bezel
		ms.steel.addBox(side*hlX, hlY, hlZ-0.015, 0.13, 0.075, 0.07)
		// Glowing LED emitter face
		ms.headlight.addBox(side*hlX, hlY, hlZ+0.018, 0.105, 0.052, 0.014)
		// Clear protective lens
		ms.glass.addBox(side*hlX, hlY, hlZ+0.029, 0.115, 0.060, 0.008)
	}

	// Rear Red LED Brake Taillight
	tlZ := tailZ - 0.008
	tlY := spec.bodyY + 0.02
	ms.steel.addBox(0, tlY, tlZ+0.012, 0.17, 0.062, 0.04)
	ms.taillight.addBox(0, tlY, tlZ-0.008, 0.145, 0.044, 0.014)
	ms.glass.addBox(0, tlY, tlZ-0.018, 0.152, 0.050, 0.008)

	// Ergonomic Stitched Black Vinyl Saddle Seat
	seatSecs := []matvqSection{
		{z: rearZ - 0.06, yBot: spec.bodyY + 0.04, yTop: spec.seatY + 0.03, halfWBot: 0.16, halfWTop: 0.15, crown: 0.025},
		{z: rearZ + 0.20, yBot: spec.bodyY + 0.04, yTop: spec.seatY, halfWBot: 0.18, halfWTop: 0.17, crown: 0.025},
		{z: -0.14, yBot: spec.bodyY + 0.05, yTop: spec.seatY - 0.02, halfWBot: 0.15, halfWTop: 0.14, crown: 0.022},
		{z: 0.06, yBot: spec.bodyY + 0.09, yTop: spec.seatY + 0.02, halfWBot: 0.12, halfWTop: 0.10, crown: 0.020},
	}
	if isSport {
		// Flatter, slimmer motocross seat
		seatSecs[0].yTop = spec.seatY - 0.01
		seatSecs[0].halfWTop = 0.12
		seatSecs[1].halfWTop = 0.13
	}
	ms.seat.addLoftSections(seatSecs)
}

func matvqBuildSteering(ms *matvqMeshSet, opts matvqOptions, spec matvqSpec, steerRad float64) {
	pivot := [3]float64{0, spec.steerHeadY, spec.steerHeadZ}
	rotPt := func(p [3]float64) [3]float64 {
		if math.Abs(steerRad) > 1e-7 {
			return matvqRotYAround(p, pivot, steerRad)
		}
		return p
	}
	rotVec := func(v [3]float64) [3]float64 {
		if math.Abs(steerRad) > 1e-7 {
			return matvqRotYVec(v, steerRad)
		}
		return v
	}

	// Steering column stem (chassis mount up to handlebar clamp)
	stemBot := [3]float64{0, spec.chassisY + 0.12, spec.steerHeadZ + 0.14}
	stemTop := [3]float64{0, spec.barY - 0.06, spec.barZ + 0.04}
	ms.steel.addCylinder(stemBot, rotPt(stemTop), 0.020, 0.018, 10, true, true)

	// Handlebar triple clamp & riser
	clampC := rotPt([3]float64{0, spec.barY - 0.045, spec.barZ + 0.03})
	ms.alloy.addOrientedBox(clampC, rotVec([3]float64{1, 0, 0}), [3]float64{0, 1, 0}, rotVec([3]float64{0, 0, 1}), 0.09, 0.05, 0.05)

	// Swept tubular steel handlebars (left to right)
	hw := spec.barWidth * 0.5
	barPts := [][3]float64{
		rotPt([3]float64{-hw, spec.barY + 0.03, spec.barZ - 0.06}),
		rotPt([3]float64{-hw * 0.62, spec.barY + 0.04, spec.barZ + 0.01}),
		rotPt([3]float64{-0.08, spec.barY - 0.03, spec.barZ + 0.03}),
		rotPt([3]float64{0.08, spec.barY - 0.03, spec.barZ + 0.03}),
		rotPt([3]float64{hw * 0.62, spec.barY + 0.04, spec.barZ + 0.01}),
		rotPt([3]float64{hw, spec.barY + 0.03, spec.barZ - 0.06}),
	}
	ms.steel.addTube(barPts, 0.013, 8, true)

	// Crossbar brace & pad
	cbL := rotPt([3]float64{-hw * 0.44, spec.barY + 0.025, spec.barZ + 0.015})
	cbR := rotPt([3]float64{hw * 0.44, spec.barY + 0.025, spec.barZ + 0.015})
	ms.steel.addCylinder(cbL, cbR, 0.008, 0.008, 6, true, true)
	if opts.Style == "sport" {
		padC := rotPt([3]float64{0, spec.barY + 0.028, spec.barZ + 0.015})
		ms.accent.addOrientedBox(padC, rotVec([3]float64{1, 0, 0}), [3]float64{0, 1, 0}, rotVec([3]float64{0, 0, 1}), 0.18, 0.045, 0.045)
	}

	// Textured rubber handlebar grips & brake levers
	for _, side := range []float64{-1, 1} {
		g0 := rotPt([3]float64{side * (hw * 0.68), spec.barY + 0.038, spec.barZ - 0.004})
		g1 := rotPt([3]float64{side * (hw + 0.01), spec.barY + 0.029, spec.barZ - 0.063})
		ms.seat.addCylinder(g0, g1, 0.018, 0.018, 10, true, true)

		// Brake/clutch lever
		l0 := rotPt([3]float64{side * (hw * 0.66), spec.barY + 0.025, spec.barZ + 0.025})
		l1 := rotPt([3]float64{side * (hw * 0.94), spec.barY + 0.018, spec.barZ - 0.015})
		ms.alloy.addCylinder(l0, l1, 0.006, 0.005, 6, true, true)

		// Handguards for sport & tactical; mirrors for utility
		if opts.Style == "sport" || opts.Style == "tactical" {
			hgC := rotPt([3]float64{side * (hw * 0.85), spec.barY + 0.04, spec.barZ + 0.035})
			ms.body.addOrientedBox(hgC, rotVec([3]float64{0.94, 0, -0.34 * side}), [3]float64{0, 1, 0}, rotVec([3]float64{0.34 * side, 0, 0.94}), 0.14, 0.075, 0.018)
		} else {
			// Utility side mirrors on stalks
			mBase := rotPt([3]float64{side * (hw * 0.60), spec.barY + 0.04, spec.barZ + 0.015})
			mTop := rotPt([3]float64{side * (hw * 0.72), spec.barY + 0.15, spec.barZ + 0.025})
			ms.steel.addCylinder(mBase, mTop, 0.005, 0.005, 6, true, true)
			ms.steel.addOrientedBox(mTop, rotVec([3]float64{1, 0, 0}), [3]float64{0, 1, 0}, rotVec([3]float64{0, 0, 1}), 0.11, 0.075, 0.020)
		}
	}

	// Digital instrument dash pod
	dashC := rotPt([3]float64{0, spec.barY + 0.02, spec.barZ + 0.075})
	ms.steel.addOrientedBox(dashC, rotVec([3]float64{1, 0, 0}), rotVec([3]float64{0, 0.78, 0.62}), rotVec([3]float64{0, -0.62, 0.78}), 0.14, 0.085, 0.045)
	scrC := rotPt([3]float64{0, spec.barY + 0.035, spec.barZ + 0.055})
	ms.glass.addOrientedBox(scrC, rotVec([3]float64{1, 0, 0}), rotVec([3]float64{0, 0.78, 0.62}), rotVec([3]float64{0, -0.62, 0.78}), 0.11, 0.060, 0.010)
}

func matvqBuildExhaust(ms *matvqMeshSet, opts matvqOptions, spec matvqSpec) {
	rearZ := -spec.wheelbase * 0.5
	sides := []float64{1} // Right-side single exhaust for utility & tactical
	if opts.Style == "sport" {
		sides = []float64{-1, 1} // Twin dual-exit swept race exhausts
	}

	for _, side := range sides {
		// Swept header pipe from engine cylinder back to muffler
		pts := [][3]float64{
			{side * 0.08, spec.chassisY + 0.24, 0.18},
			{side * 0.19, spec.chassisY + 0.20, 0.20},
			{side * 0.21, spec.chassisY + 0.17, -0.05},
			{side * 0.20, spec.bodyY - 0.13, rearZ + 0.22},
		}
		ms.alloy.addTube(pts, 0.020, 8, true)

		// Brushed aluminum muffler canister
		m0 := [3]float64{side * 0.20, spec.bodyY - 0.13, rearZ + 0.22}
		m1 := [3]float64{side * 0.21, spec.bodyY - 0.07, rearZ - 0.22}
		ms.alloy.addCylinder(m0, m1, 0.048, 0.052, 12, true, true)

		// Black exhaust end-cap & tailpipe tip
		tipEnd := [3]float64{side * 0.21, spec.bodyY - 0.06, rearZ - 0.27}
		ms.steel.addCylinder(m1, tipEnd, 0.036, 0.024, 10, false, true)
	}
}

func matvqBuildFootrests(ms *matvqMeshSet, opts matvqOptions, spec matvqSpec) {
	for _, side := range []float64{-1, 1} {
		if opts.Style == "sport" {
			// Aluminum nerf-bar foot guards + serrated footpegs + heel webbing
			ms.alloy.addTube([][3]float64{
				{side * 0.16, spec.chassisY + 0.01, 0.22},
				{side * 0.44, spec.chassisY + 0.02, 0.18},
				{side * 0.44, spec.chassisY + 0.02, -0.24},
				{side * 0.16, spec.chassisY + 0.01, -0.22},
			}, 0.016, 8, true)
			// Footpeg
			ms.alloy.addBox(side*0.29, spec.chassisY+0.03, -0.08, 0.18, 0.024, 0.045)
			// Black webbing straps inside nerf bar
			for _, sz := range []float64{-0.16, -0.02, 0.10} {
				ms.seat.addBox(side*0.30, spec.chassisY+0.012, sz, 0.25, 0.008, 0.028)
			}
			ms.seat.addBox(side*0.30, spec.chassisY+0.012, -0.03, 0.028, 0.008, 0.36)
		} else {
			// Enclosed utility/tactical plastic floorboards with raised lip & footpeg bar
			ms.seat.addBox(side*0.31, spec.chassisY+0.02, -0.02, 0.28, 0.026, 0.56)
			ms.seat.addBox(side*0.44, spec.chassisY+0.055, -0.02, 0.024, 0.065, 0.56)
			// Splash walls connecting floorboards to front & rear fenders
			ms.seat.addBox(side*0.31, spec.chassisY+0.18, 0.25, 0.26, 0.30, 0.024)
			ms.seat.addBox(side*0.31, spec.chassisY+0.18, -0.29, 0.26, 0.30, 0.024)
			// Steel serrated footpeg bar
			ms.steel.addBox(side*0.31, spec.chassisY+0.042, -0.04, 0.20, 0.018, 0.040)
		}
	}
}

// ============================================================================
// Style-Specific Equipment
// ============================================================================

func matvqAddCargoRack(ms *matvqMeshSet, y, z0, z1, halfW float64, railH float64) {
	rMain := 0.014
	rSlat := 0.010

	// Perimeter rectangle
	ms.steel.addCylinder([3]float64{-halfW, y, z0}, [3]float64{halfW, y, z0}, rMain, rMain, 8, true, true)
	ms.steel.addCylinder([3]float64{-halfW, y, z1}, [3]float64{halfW, y, z1}, rMain, rMain, 8, true, true)
	ms.steel.addCylinder([3]float64{-halfW, y, z0}, [3]float64{-halfW, y, z1}, rMain, rMain, 8, true, true)
	ms.steel.addCylinder([3]float64{halfW, y, z0}, [3]float64{halfW, y, z1}, rMain, rMain, 8, true, true)

	// Raised tie-down perimeter rail
	if railH > 0 {
		ry := y + railH
		ms.steel.addCylinder([3]float64{-halfW, ry, z0}, [3]float64{halfW, ry, z0}, rSlat, rSlat, 8, true, true)
		ms.steel.addCylinder([3]float64{-halfW, ry, z1}, [3]float64{halfW, ry, z1}, rSlat, rSlat, 8, true, true)
		ms.steel.addCylinder([3]float64{-halfW, ry, z0}, [3]float64{-halfW, ry, z1}, rSlat, rSlat, 8, true, true)
		ms.steel.addCylinder([3]float64{halfW, ry, z0}, [3]float64{halfW, ry, z1}, rSlat, rSlat, 8, true, true)
		for _, sx := range []float64{-halfW, halfW} {
			for _, sz := range []float64{z0, z1} {
				ms.steel.addCylinder([3]float64{sx, y, sz}, [3]float64{sx, ry, sz}, rSlat, rSlat, 6, true, true)
			}
		}
	}

	// Longitudinal cargo slats
	for i := 1; i <= 5; i++ {
		fx := -halfW + (2*halfW)*float64(i)/6.0
		ms.steel.addCylinder([3]float64{fx, y, z0}, [3]float64{fx, y, z1}, rSlat, rSlat, 6, true, true)
	}

	// Vertical mounting stanchions down into fenders/body
	for _, sx := range []float64{-halfW * 0.72, halfW * 0.72} {
		for _, sz := range []float64{z0 + 0.06, z1 - 0.06} {
			ms.steel.addCylinder([3]float64{sx, y - 0.09, sz}, [3]float64{sx, y, sz}, rSlat, rSlat, 6, true, true)
		}
	}
}

func matvqBuildUtilityEquipment(ms *matvqMeshSet, spec matvqSpec) {
	frontZ := spec.wheelbase * 0.5
	rearZ := -spec.wheelbase * 0.5

	// Heavy-duty front & rear tubular steel cargo racks
	matvqAddCargoRack(ms, spec.bodyY+0.15, frontZ-0.16, frontZ+0.32, 0.50, 0.055)
	matvqAddCargoRack(ms, spec.bodyY+0.15, rearZ-0.30, rearZ+0.18, 0.52, 0.065)

	// Front wrap-around tubular steel brush-guard / bull-bar
	bbZ := frontZ + 0.36
	for _, by := range []float64{spec.chassisY + 0.16, spec.bodyY + 0.04} {
		ms.steel.addTube([][3]float64{
			{-0.46, by, frontZ + 0.24},
			{-0.38, by, bbZ},
			{0.38, by, bbZ},
			{0.46, by, frontZ + 0.24},
		}, 0.018, 8, true)
	}
	for _, bx := range []float64{-0.26, 0.26} {
		ms.steel.addCylinder([3]float64{bx, spec.chassisY + 0.12, bbZ}, [3]float64{bx, spec.bodyY + 0.08, bbZ}, 0.017, 0.017, 8, true, true)
	}
	// Struts back to chassis
	for _, side := range []float64{-1, 1} {
		ms.steel.addCylinder([3]float64{side * 0.16, spec.chassisY + 0.12, frontZ + 0.06}, [3]float64{side * 0.26, spec.chassisY + 0.16, bbZ}, 0.016, 0.016, 6, true, true)
	}

	// Front electric winch drum & fairlead hook
	ms.steel.addBox(0, spec.chassisY+0.14, frontZ+0.26, 0.24, 0.11, 0.12)
	ms.alloy.addCylinder([3]float64{-0.08, spec.chassisY + 0.14, frontZ + 0.28}, [3]float64{0.08, spec.chassisY + 0.14, frontZ + 0.28}, 0.042, 0.042, 12, true, true)
	ms.spring.addBox(0, spec.chassisY+0.14, bbZ+0.025, 0.045, 0.055, 0.032)

	// High-mounted air intake snorkel (right side of front cowl)
	ms.seat.addTube([][3]float64{
		{0.18, spec.bodyY + 0.05, frontZ - 0.14},
		{0.22, spec.bodyY + 0.18, frontZ - 0.14},
		{0.22, spec.barY + 0.05, frontZ - 0.12},
		{0.22, spec.barY + 0.08, frontZ - 0.19},
	}, 0.028, 10, true)
	ms.steel.addBox(0.22, spec.barY+0.08, frontZ-0.21, 0.075, 0.070, 0.04)

	// Rear 2-inch receiver tow hitch & hitch ball
	ms.steel.addBox(0, spec.rearWheelR+0.02, rearZ-0.24, 0.075, 0.075, 0.18)
	ms.alloy.addCylinder([3]float64{0, spec.rearWheelR + 0.05, rearZ - 0.31}, [3]float64{0, spec.rearWheelR + 0.11, rearZ - 0.31}, 0.016, 0.026, 10, true, true)
}

func matvqBuildSportEquipment(ms *matvqMeshSet, spec matvqSpec) {
	frontZ := spec.wheelbase * 0.5
	rearZ := -spec.wheelbase * 0.5

	// Compact tubular racing front grab-bumper
	fbZ := frontZ + 0.30
	ms.steel.addTube([][3]float64{
		{-0.16, spec.chassisY + 0.10, frontZ + 0.05},
		{-0.22, spec.chassisY + 0.14, fbZ},
		{-0.16, spec.bodyY - 0.04, fbZ - 0.02},
		{0.16, spec.bodyY - 0.04, fbZ - 0.02},
		{0.22, spec.chassisY + 0.14, fbZ},
		{0.16, spec.chassisY + 0.10, frontZ + 0.05},
	}, 0.016, 8, true)
	ms.steel.addCylinder([3]float64{-0.21, spec.chassisY + 0.14, fbZ}, [3]float64{0.21, spec.chassisY + 0.14, fbZ}, 0.015, 0.015, 8, true, true)

	// Front racing number plate
	ms.accent.addOrientedBox(
		[3]float64{0, spec.bodyY + 0.06, frontZ + 0.25},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.86, 0.51},
		[3]float64{0, -0.51, 0.86},
		0.20, 0.15, 0.018,
	)

	// Rear wheelie grab-bar
	ms.alloy.addTube([][3]float64{
		{-0.17, spec.bodyY - 0.02, rearZ - 0.06},
		{-0.18, spec.bodyY + 0.04, rearZ - 0.30},
		{0.18, spec.bodyY + 0.04, rearZ - 0.30},
		{0.17, spec.bodyY - 0.02, rearZ - 0.06},
	}, 0.015, 8, true)
}

func matvqBuildTacticalEquipment(ms *matvqMeshSet, spec matvqSpec) {
	frontZ := spec.wheelbase * 0.5
	rearZ := -spec.wheelbase * 0.5

	// Heavy-duty front & rear tactical steel cargo racks
	fRackY := spec.bodyY + 0.15
	rRackY := spec.bodyY + 0.15
	matvqAddCargoRack(ms, fRackY, frontZ-0.16, frontZ+0.34, 0.52, 0.065)
	matvqAddCargoRack(ms, rRackY, rearZ-0.32, rearZ+0.18, 0.54, 0.075)

	// Strapped tan military supply & ammo cases on front rack
	ms.accent.addBox(0, fRackY+0.085, frontZ+0.10, 0.56, 0.15, 0.30)
	// Case lid rim & steel latches
	ms.accent.addBox(0, fRackY+0.165, frontZ+0.10, 0.58, 0.024, 0.32)
	for _, lx := range []float64{-0.18, 0.18} {
		ms.steel.addBox(lx, fRackY+0.14, frontZ+0.258, 0.045, 0.055, 0.018)
		// Black tie-down lashing straps
		ms.seat.addBox(lx, fRackY+0.09, frontZ+0.10, 0.032, 0.185, 0.335)
	}

	// Rear rack dual ammo crates + compact comms radio pack
	ms.accent.addBox(0.18, rRackY+0.105, rearZ-0.07, 0.42, 0.19, 0.34)
	ms.accent.addBox(0.18, rRackY+0.205, rearZ-0.07, 0.44, 0.024, 0.36)
	ms.seat.addBox(0.18, rRackY+0.11, rearZ-0.07, 0.036, 0.22, 0.375)
	ms.steel.addBox(0.18, rRackY+0.17, rearZ-0.245, 0.050, 0.060, 0.020)

	// Left rear tactical comms radio unit
	ms.accent.addBox(-0.26, rRackY+0.12, rearZ-0.08, 0.24, 0.22, 0.26)
	ms.steel.addBox(-0.26, rRackY+0.18, rearZ-0.08, 0.25, 0.025, 0.27)
	ms.seat.addBox(-0.26, rRackY+0.125, rearZ-0.08, 0.032, 0.245, 0.285)

	// Tall rear comms whip antenna on spring mount (left rear corner)
	antX := -0.44
	antZ := rearZ - 0.26
	antBaseY := rRackY + 0.07
	ms.spring.addCoilSpring(
		[3]float64{antX, antBaseY, antZ},
		[3]float64{antX, antBaseY + 0.09, antZ},
		0.018, 0.005, 5.0, 24,
	)
	// Slight natural wind/flex sweep backward on the whip antenna
	ms.steel.addTube([][3]float64{
		{antX, antBaseY + 0.09, antZ},
		{antX - 0.01, antBaseY + 0.36, antZ - 0.02},
		{antX - 0.02, antBaseY + 0.62, antZ - 0.07},
		{antX - 0.03, antBaseY + 0.84, antZ - 0.14},
	}, 0.006, 6, true)

	// Reinforced front military ramming bull-bar & headlight cages
	bbZ := frontZ + 0.38
	for _, by := range []float64{spec.chassisY + 0.14, spec.bodyY - 0.02, spec.bodyY + 0.10} {
		ms.steel.addTube([][3]float64{
			{-0.48, by, frontZ + 0.24},
			{-0.40, by, bbZ},
			{0.40, by, bbZ},
			{0.48, by, frontZ + 0.24},
		}, 0.019, 8, true)
	}
	for _, bx := range []float64{-0.32, -0.14, 0.14, 0.32} {
		ms.steel.addCylinder([3]float64{bx, spec.chassisY + 0.12, bbZ}, [3]float64{bx, spec.bodyY + 0.12, bbZ}, 0.016, 0.016, 8, true, true)
	}
	// Rear tow bumper
	ms.steel.addCylinder([3]float64{-0.42, spec.rearWheelR + 0.10, rearZ - 0.32}, [3]float64{0.42, spec.rearWheelR + 0.10, rearZ - 0.32}, 0.018, 0.018, 8, true, true)
}

// ============================================================================
// Scene Assembly, Normalization & GLB Export
// ============================================================================

func matvqMaterials(opts matvqOptions) (bodyMat, accentMat, steelMat, alloyMat, springMat, seatMat, tireMat, glassMat, headMat, tailMat scenemodel.Material) {
	steelMat = scenemodel.Material{
		Name:      "atv_tubular_steel",
		BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
		Roughness: 0.42,
		Metallic:  0.84,
	}
	seatMat = scenemodel.Material{
		Name:      "atv_vinyl_seat",
		BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
		Roughness: 0.68,
		Metallic:  0.03,
	}
	tireMat = scenemodel.Material{
		Name:      "atv_offroad_tire",
		BaseColor: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.07, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.02,
	}
	glassMat = scenemodel.Material{
		Name:        "atv_lens_glass",
		BaseColor:   math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.96, W: 0.32},
		Roughness:   0.08,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	switch opts.Style {
	case "sport":
		bodyMat = scenemodel.Material{
			Name:      "atv_racing_red_body",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.10, Z: 0.08, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.08,
		}
		accentMat = scenemodel.Material{
			Name:      "atv_racing_white_trim",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.89, Z: 0.90, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.05,
		}
		alloyMat = scenemodel.Material{
			Name:        "atv_brushed_aluminum",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.81, W: 1.0},
			Roughness:   0.26,
			Metallic:    0.92,
		}
		springMat = scenemodel.Material{
			Name:      "atv_racing_coil_spring",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.42, Z: 0.05, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.22,
		}
	case "tactical":
		bodyMat = scenemodel.Material{
			Name:      "atv_matte_olive_body",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.17, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.04,
		}
		accentMat = scenemodel.Material{
			Name:      "atv_coyote_gear_case",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.29, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.05,
		}
		alloyMat = scenemodel.Material{
			Name:      "atv_blackout_alloy",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.18, W: 1.0},
			Roughness: 0.52,
			Metallic:  0.78,
		}
		springMat = scenemodel.Material{
			Name:      "atv_tactical_coil_spring",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.30, Z: 0.18, W: 1.0},
			Roughness: 0.55,
			Metallic:  0.35,
		}
	default: // utility
		bodyMat = scenemodel.Material{
			Name:      "atv_forest_green_body",
			BaseColor: math3d.Vec4{X: 0.11, Y: 0.28, Z: 0.14, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.06,
		}
		accentMat = scenemodel.Material{
			Name:      "atv_graphite_skidplate",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.20, W: 1.0},
			Roughness: 0.55,
			Metallic:  0.15,
		}
		alloyMat = scenemodel.Material{
			Name:        "atv_brushed_aluminum",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
			Roughness:   0.28,
			Metallic:    0.90,
		}
		springMat = scenemodel.Material{
			Name:      "atv_amber_coil_spring",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.62, Z: 0.08, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.25,
		}
	}

	if opts.Lit {
		headMat = scenemodel.Material{
			Name:      "atv_led_headlight",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.99, Z: 1.0, W: 1.0},
			Emissive:  math3d.Vec3{X: 3.2, Y: 3.1, Z: 2.8},
			Roughness: 0.12,
			Metallic:  0.05,
		}
		tailMat = scenemodel.Material{
			Name:      "atv_brake_taillight",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.12, Z: 0.08, W: 1.0},
			Emissive:  math3d.Vec3{X: 2.8, Y: 0.25, Z: 0.12},
			Roughness: 0.15,
			Metallic:  0.04,
		}
	} else {
		headMat = scenemodel.Material{
			Name:      "atv_led_headlight",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0},
			Roughness: 0.25,
			Metallic:  0.12,
		}
		tailMat = scenemodel.Material{
			Name:      "atv_brake_taillight",
			BaseColor: math3d.Vec4{X: 0.38, Y: 0.05, Z: 0.04, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.04,
		}
	}
	return
}

func matvqBuild(opts matvqOptions) (*scenemodel.Built, matvqReport, error) {
	switch opts.Style {
	case "utility", "sport", "tactical":
	default:
		return nil, matvqReport{}, fmt.Errorf("gen mesh quadbike: unknown style %q", opts.Style)
	}

	ms := matvqNewMeshSet()
	rng := matvqNewRNG(opts.Seed)
	spec := matvqSpecForStyle(opts.Style)
	matvqBuildCore(ms, opts, spec, rng)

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
		targetH = spec.defaultH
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

	// Scale vertices (transforming normals by inverse transpose) and ground onto Y = 0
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
			nv := matvqNorm3([3]float64{float64(n.X) * invSX, float64(n.Y) * invSY, float64(n.Z) * invSZ})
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

	bodyMat, accentMat, steelMat, alloyMat, springMat, seatMat, tireMat, glassMat, headMat, tailMat := matvqMaterials(opts)

	type matvqEntry struct {
		sub *matvqSubmesh
		mat scenemodel.Material
	}
	entries := []matvqEntry{
		{sub: ms.body, mat: bodyMat},
		{sub: ms.accent, mat: accentMat},
		{sub: ms.steel, mat: steelMat},
		{sub: ms.alloy, mat: alloyMat},
		{sub: ms.spring, mat: springMat},
		{sub: ms.seat, mat: seatMat},
		{sub: ms.tire, mat: tireMat},
		{sub: ms.glass, mat: glassMat},
		{sub: ms.headlight, mat: headMat},
		{sub: ms.taillight, mat: tailMat},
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
	node := scene3d.NewNode("atv")
	if err := root.AddChild(node); err != nil {
		return nil, matvqReport{}, fmt.Errorf("gen mesh quadbike: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"atv": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "atv",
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

	rep := matvqReport{
		Style:       opts.Style,
		Width:       matvqCleanFloat(bMax[0] - bMin[0]),
		Depth:       matvqCleanFloat(bMax[2] - bMin[2]),
		Height:      matvqCleanFloat(bMax[1] - bMin[1]),
		Steer:       matvqCleanFloat(opts.Steer),
		Lit:         opts.Lit,
		HasEmissive: opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   matvqCleanVec3(bMin),
		BoundsMax:   matvqCleanVec3(bMax),
	}
	return built, rep, nil
}

func matvqWriteGLB(outPath string, opts matvqOptions) (matvqReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return matvqReport{}, errors.New("gen mesh quadbike: output path is required")
	}
	built, rep, err := matvqBuild(opts)
	if err != nil {
		return matvqReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return matvqReport{}, fmt.Errorf("gen mesh quadbike: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return matvqReport{}, fmt.Errorf("gen mesh quadbike: mkdir: %w", err)
	}
	if err := matvqWriteFileAtomic(outPath, glbBytes); err != nil {
		return matvqReport{}, fmt.Errorf("gen mesh quadbike: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func matvqWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshatv-*.tmp")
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
