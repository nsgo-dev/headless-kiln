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
	mfndDefaultPreset = "ladle"
	mfndDefaultScale  = 1.0
	mfndDefaultMolten = true
	mfndDefaultIngots = 4
	mfndDefaultFinish = "iron"
	mfndDefaultSeed   = int64(1)

	mfndMinScale  = 0.05
	mfndMaxScale  = 100.0
	mfndMinIngots = 0
	mfndMaxIngots = 12
)

var MeshfoundryCommand = &clikit.Command{
	Name:    "meshfoundry",
	Summary: "Generate procedural industrial foundry ladle, smelter, ingot casting bench, electric-arc furnace, dwarven magma basin, and crucible GLBs",
	Define:  mfndDefine,
}

type mfndOptions struct {
	Preset string
	Scale  float64
	Molten bool
	Ingots int
	Finish string
	Seed   int64
}

type mfndReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Molten    bool       `json:"molten"`
	Ingots    int        `json:"ingots"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mfndResult struct {
	clikit.Result
	mfndReport
}

func mfndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		molten  bool
		ingots  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfndDefaultPreset, "foundry `style`: ladle, smelter, ingot, arc, dwarven, or crucible")
	fs.Float64Var(&scale, "scale", mfndDefaultScale, "uniform world `scale` multiplier (0.05..100)")
	fs.BoolVar(&molten, "molten", mfndDefaultMolten, "include glowing molten metal pool and pour stream")
	fs.IntVar(&ingots, "ingots", mfndDefaultIngots, "number of stacked cast metal `ingots` (0..12)")
	fs.StringVar(&finish, "finish", mfndDefaultFinish, "surface `finish`: iron, rusted, brick, dwarven, or industrial")
	fs.Int64Var(&seed, "seed", mfndDefaultSeed, "deterministic PRNG `seed` for brick, charcoal, and ingot variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh foundry takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh foundry needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ladle", "smelter", "ingot", "arc", "dwarven", "crucible":
		default:
			return clikit.Usagef("-style must be ladle, smelter, ingot, arc, dwarven, or crucible, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mfndMinScale || scale > mfndMaxScale {
			return clikit.Usagef("-scale must be finite and in [%g, %g], got %v", mfndMinScale, mfndMaxScale, scale)
		}
		if ingots < mfndMinIngots || ingots > mfndMaxIngots {
			return clikit.Usagef("-ingots must be in [%d, %d], got %d", mfndMinIngots, mfndMaxIngots, ingots)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "iron", "rusted", "brick", "dwarven", "industrial":
		default:
			return clikit.Usagef("-finish must be iron, rusted, brick, dwarven, or industrial, got %q", finish)
		}

		opts := mfndOptions{
			Preset: preset,
			Scale:  scale,
			Molten: molten,
			Ingots: ingots,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mfndWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfndResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfoundry"},
			mfndReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, molten=%v, ingots=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Molten, rep.Ingots, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mfndRNG is a deterministic splitmix64 PRNG so geometry is identical across platforms.
type mfndRNG struct {
	state uint64
}

func mfndNewRNG(seed int64) *mfndRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mfndRNG{state: s}
}

func (r *mfndRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfndRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfndRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mfndVec3 [3]float64

func mfndAdd(a, b mfndVec3) mfndVec3 {
	return mfndVec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mfndSub(a, b mfndVec3) mfndVec3 {
	return mfndVec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfndScale(a mfndVec3, s float64) mfndVec3 {
	return mfndVec3{a[0] * s, a[1] * s, a[2] * s}
}

func mfndCross(a, b mfndVec3) mfndVec3 {
	return mfndVec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfndLen(a mfndVec3) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mfndNorm(a mfndVec3) mfndVec3 {
	l := mfndLen(a)
	if l <= 1e-12 {
		return mfndVec3{0, 1, 0}
	}
	return mfndVec3{a[0] / l, a[1] / l, a[2] / l}
}

func mfndCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mfndCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfndCleanFloat(v[0]), mfndCleanFloat(v[1]), mfndCleanFloat(v[2])}
}

// mfndSubmesh accumulates indexed triangles for one material slot.
type mfndSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfndSubmesh) addVertex(p, n mfndVec3, u, v float64) uint32 {
	n = mfndNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfndSubmesh) addTri(a, b, c mfndVec3, ua, va, ub, vb, uc, vc float64) {
	n := mfndNorm(mfndCross(mfndSub(b, a), mfndSub(c, a)))
	i0 := m.addVertex(a, n, ua, va)
	i1 := m.addVertex(b, n, ub, vb)
	i2 := m.addVertex(c, n, uc, vc)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mfndSubmesh) addQuad(a, b, c, d mfndVec3, u0, v0, u1, v1 float64) {
	n := mfndNorm(mfndCross(mfndSub(b, a), mfndSub(c, a)))
	i0 := m.addVertex(a, n, u0, v0)
	i1 := m.addVertex(b, n, u1, v0)
	i2 := m.addVertex(c, n, u1, v1)
	i3 := m.addVertex(d, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfndSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mfndVec3{x0, y0, z1}, mfndVec3{x1, y0, z1}, mfndVec3{x1, y1, z1}, mfndVec3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z back
	m.addQuad(mfndVec3{x1, y0, z0}, mfndVec3{x0, y0, z0}, mfndVec3{x0, y1, z0}, mfndVec3{x1, y1, z0}, 0, 0, sx, sy)
	// +X right
	m.addQuad(mfndVec3{x1, y0, z1}, mfndVec3{x1, y0, z0}, mfndVec3{x1, y1, z0}, mfndVec3{x1, y1, z1}, 0, 0, sz, sy)
	// -X left
	m.addQuad(mfndVec3{x0, y0, z0}, mfndVec3{x0, y0, z1}, mfndVec3{x0, y1, z1}, mfndVec3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y top
	m.addQuad(mfndVec3{x0, y1, z1}, mfndVec3{x1, y1, z1}, mfndVec3{x1, y1, z0}, mfndVec3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mfndVec3{x0, y0, z0}, mfndVec3{x1, y0, z0}, mfndVec3{x1, y0, z1}, mfndVec3{x0, y0, z1}, 0, 0, sx, sz)
}

func mfndRotateEuler(v mfndVec3, rx, ry, rz float64) mfndVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mfndVec3{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mfndVec3{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mfndVec3{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
	}
	return v
}

func (m *mfndSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := mfndVec3{cx, cy, cz}
	pt := func(x, y, z float64) mfndVec3 {
		return mfndAdd(center, mfndRotateEuler(mfndVec3{x, y, z}, rx, ry, rz))
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	m.addQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	m.addQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	m.addQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	m.addQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	m.addQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

func (m *mfndSubmesh) addCylinder(cx, cz, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	h := y1 - y0
	slopeY := (rBot - rTop) / math.Max(math.Abs(h), 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Angle increases counter-clockwise in XZ when viewed from +Y if x=cos, z=-sin.
		p00 := mfndVec3{cx + rBot*c0, y0, cz - rBot*s0}
		p10 := mfndVec3{cx + rBot*c1, y0, cz - rBot*s1}
		p11 := mfndVec3{cx + rTop*c1, y1, cz - rTop*s1}
		p01 := mfndVec3{cx + rTop*c0, y1, cz - rTop*s0}

		n0 := mfndNorm(mfndVec3{c0, slopeY, -s0})
		n1 := mfndNorm(mfndVec3{c1, slopeY, -s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(p00, n0, u0, 0)
		i1 := m.addVertex(p10, n1, u1, 0)
		i2 := m.addVertex(p11, n1, u1, h)
		i3 := m.addVertex(p01, n0, u0, h)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)

		if capTop && rTop > 1e-6 {
			ct := mfndVec3{cx, y1, cz}
			m.addTri(ct, p01, p11, 0.5, 0.5, 0.5+0.5*c0, 0.5-0.5*s0, 0.5+0.5*c1, 0.5-0.5*s1)
		}
		if capBot && rBot > 1e-6 {
			cb := mfndVec3{cx, y0, cz}
			m.addTri(cb, p10, p00, 0.5, 0.5, 0.5+0.5*c1, 0.5-0.5*s1, 0.5+0.5*c0, 0.5-0.5*s0)
		}
	}
}

func (m *mfndSubmesh) addHollowCylinder(cx, cz, y0, y1, rOutBot, rOutTop, rInBot, rInTop, floorThick float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	// Outer wall
	m.addCylinder(cx, cz, y0, y1, rOutBot, rOutTop, segs, true, false)

	// Inner wall (inward normals, reversed winding)
	yIn0 := y0 + floorThick
	if yIn0 < y1 {
		h := y1 - yIn0
		slopeY := (rInTop - rInBot) / math.Max(math.Abs(h), 1e-6)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := mfndVec3{cx + rInBot*c0, yIn0, cz - rInBot*s0}
			p10 := mfndVec3{cx + rInBot*c1, yIn0, cz - rInBot*s1}
			p11 := mfndVec3{cx + rInTop*c1, y1, cz - rInTop*s1}
			p01 := mfndVec3{cx + rInTop*c0, y1, cz - rInTop*s0}

			n0 := mfndNorm(mfndVec3{-c0, slopeY, s0})
			n1 := mfndNorm(mfndVec3{-c1, slopeY, s1})
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			i0 := m.addVertex(p00, n0, u0, 0)
			i1 := m.addVertex(p01, n0, u0, h)
			i2 := m.addVertex(p11, n1, u1, h)
			i3 := m.addVertex(p10, n1, u1, 0)
			m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)

			// Inner floor cap facing +Y
			cf := mfndVec3{cx, yIn0, cz}
			m.addTri(cf, p00, p10, 0.5, 0.5, 0.5+0.5*c0, 0.5-0.5*s0, 0.5+0.5*c1, 0.5-0.5*s1)
		}
	}

	// Top rim annulus facing +Y
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0 := mfndVec3{cx + rOutTop*c0, y1, cz - rOutTop*s0}
		o1 := mfndVec3{cx + rOutTop*c1, y1, cz - rOutTop*s1}
		in1 := mfndVec3{cx + rInTop*c1, y1, cz - rInTop*s1}
		in0 := mfndVec3{cx + rInTop*c0, y1, cz - rInTop*s0}

		m.addQuad(o0, o1, in1, in0, 0, 0, 1, 1)
	}
}

func (m *mfndSubmesh) addBeam(p0, p1 mfndVec3, r0, r1 float64, segs int) {
	dir := mfndSub(p1, p0)
	length := mfndLen(dir)
	if length <= 1e-6 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	axis := mfndScale(dir, 1.0/length)
	ref := mfndVec3{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = mfndVec3{1, 0, 0}
	}
	uAxis := mfndNorm(mfndCross(ref, axis))
	vAxis := mfndNorm(mfndCross(axis, uAxis))

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := mfndAdd(mfndScale(uAxis, c0), mfndScale(vAxis, s0))
		rad1 := mfndAdd(mfndScale(uAxis, c1), mfndScale(vAxis, s1))

		q00 := mfndAdd(p0, mfndScale(rad0, r0))
		q10 := mfndAdd(p0, mfndScale(rad1, r0))
		q11 := mfndAdd(p1, mfndScale(rad1, r1))
		q01 := mfndAdd(p1, mfndScale(rad0, r1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(q00, rad0, u0, 0)
		i1 := m.addVertex(q10, rad1, u1, 0)
		i2 := m.addVertex(q11, rad1, u1, length)
		i3 := m.addVertex(q01, rad0, u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)

		m.addTri(p1, q01, q11, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
		m.addTri(p0, q10, q00, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
	}
}

func (m *mfndSubmesh) addTorusRing(cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 6 {
		segs = 6
	}
	if tubeSegs < 4 {
		tubeSegs = 4
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < tubeSegs; j++ {
			b0 := 2 * math.Pi * float64(j) / float64(tubeSegs)
			b1 := 2 * math.Pi * float64(j+1) / float64(tubeSegs)
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (mfndVec3, mfndVec3) {
				rr := majorR + minorR*cb
				p := mfndVec3{cx + rr*ca, cy + minorR*sb, cz - rr*sa}
				n := mfndNorm(mfndVec3{cb * ca, sb, -cb * sa})
				return p, n
			}

			p00, n00 := pt(ca0, sa0, cb0, sb0)
			p10, n10 := pt(ca1, sa1, cb0, sb0)
			p11, n11 := pt(ca1, sa1, cb1, sb1)
			p01, n01 := pt(ca0, sa0, cb1, sb1)

			u0, u1 := float64(i)/float64(segs), float64(i+1)/float64(segs)
			v0, v1 := float64(j)/float64(tubeSegs), float64(j+1)/float64(tubeSegs)

			i0 := m.addVertex(p00, n00, u0, v0)
			i1 := m.addVertex(p10, n10, u1, v0)
			i2 := m.addVertex(p11, n11, u1, v1)
			i3 := m.addVertex(p01, n01, u0, v1)
			m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

// addIngot builds a classic trapezoidal cast-metal bar grounded at yBase.
func (m *mfndSubmesh) addIngot(cx, yBase, cz, length, width, height, yaw float64) {
	hlBot, hwBot := length*0.5, width*0.5
	hlTop, hwTop := length*0.38, width*0.36
	pt := func(x, y, z float64) mfndVec3 {
		r := mfndRotateEuler(mfndVec3{x, 0, z}, 0, yaw, 0)
		return mfndVec3{cx + r[0], yBase + y, cz + r[2]}
	}

	b0 := pt(-hlBot, 0, hwBot)
	b1 := pt(hlBot, 0, hwBot)
	b2 := pt(hlBot, 0, -hwBot)
	b3 := pt(-hlBot, 0, -hwBot)

	t0 := pt(-hlTop, height, hwTop)
	t1 := pt(hlTop, height, hwTop)
	t2 := pt(hlTop, height, -hwTop)
	t3 := pt(-hlTop, height, -hwTop)

	// Sides
	m.addQuad(b0, b1, t1, t0, 0, 0, 1, 1)
	m.addQuad(b1, b2, t2, t1, 0, 0, 1, 1)
	m.addQuad(b2, b3, t3, t2, 0, 0, 1, 1)
	m.addQuad(b3, b0, t0, t3, 0, 0, 1, 1)
	// Top and bottom
	m.addQuad(t0, t1, t2, t3, 0, 0, 1, 1)
	m.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
}

func (m *mfndSubmesh) addIngotStack(cx, yBase, cz float64, count int, rng *mfndRNG) {
	if count <= 0 {
		return
	}
	const (
		ingotL = 0.34
		ingotW = 0.14
		ingotH = 0.085
		gap    = 0.025
	)
	for i := 0; i < count; i++ {
		layer := i / 3
		slot := i % 3
		offset := (float64(slot) - 1.0) * (ingotW + gap)
		y := yBase + float64(layer)*ingotH
		jitterX := rng.rangeFloat(-0.008, 0.008)
		jitterZ := rng.rangeFloat(-0.008, 0.008)
		jitterYaw := rng.rangeFloat(-0.05, 0.05)
		if layer%2 == 0 {
			m.addIngot(cx+jitterX, y, cz+offset+jitterZ, ingotL, ingotW, ingotH, jitterYaw)
		} else {
			m.addIngot(cx+offset+jitterX, y, cz+jitterZ, ingotL, ingotW, ingotH, math.Pi*0.5+jitterYaw)
		}
	}
}

func (m *mfndSubmesh) scaleAndGround(scale, shiftY float64) {
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * scale)
		m.positions[i].Y = float32((float64(m.positions[i].Y) + shiftY) * scale)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * scale)
	}
}

type mfndBuilder struct {
	shell    *mfndSubmesh
	brick    *mfndSubmesh
	molten   *mfndSubmesh
	ingot    *mfndSubmesh
	gantry   *mfndSubmesh
	graphite *mfndSubmesh
}

func mfndNewBuilder() *mfndBuilder {
	return &mfndBuilder{
		shell:    &mfndSubmesh{},
		brick:    &mfndSubmesh{},
		molten:   &mfndSubmesh{},
		ingot:    &mfndSubmesh{},
		gantry:   &mfndSubmesh{},
		graphite: &mfndSubmesh{},
	}
}

func (b *mfndBuilder) all() []*mfndSubmesh {
	return []*mfndSubmesh{b.shell, b.brick, b.molten, b.ingot, b.gantry, b.graphite}
}

func mfndCombinedBounds(subs ...*mfndSubmesh) ([3]float64, [3]float64, bool) {
	hasAny := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range subs {
		for _, p := range s.positions {
			hasAny = true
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
	}
	if !hasAny {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mfndBuildMaterials(finish string) [6]scenemodel.Material {
	shellCol := math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.24, W: 1.0}
	shellRough, shellMetal := float32(0.55), float32(0.78)

	brickCol := math3d.Vec4{X: 0.49, Y: 0.23, Z: 0.17, W: 1.0}
	brickRough, brickMetal := float32(0.88), float32(0.04)

	ingotCol := math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.75, W: 1.0}
	ingotRough, ingotMetal := float32(0.28), float32(0.92)

	gantryCol := math3d.Vec4{X: 0.29, Y: 0.31, Z: 0.35, W: 1.0}
	gantryRough, gantryMetal := float32(0.42), float32(0.84)

	graphiteCol := math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0}

	switch finish {
	case "rusted":
		shellCol = math3d.Vec4{X: 0.42, Y: 0.24, Z: 0.16, W: 1.0}
		shellRough, shellMetal = 0.78, 0.48
		brickCol = math3d.Vec4{X: 0.40, Y: 0.20, Z: 0.15, W: 1.0}
		ingotCol = math3d.Vec4{X: 0.54, Y: 0.49, Z: 0.45, W: 1.0}
		ingotRough, ingotMetal = 0.44, 0.80
		gantryCol = math3d.Vec4{X: 0.36, Y: 0.25, Z: 0.20, W: 1.0}
		gantryRough, gantryMetal = 0.68, 0.58
	case "brick":
		shellCol = math3d.Vec4{X: 0.55, Y: 0.26, Z: 0.17, W: 1.0}
		shellRough, shellMetal = 0.86, 0.06
		brickCol = math3d.Vec4{X: 0.71, Y: 0.55, Z: 0.38, W: 1.0}
		ingotCol = math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.53, W: 1.0}
		gantryCol = math3d.Vec4{X: 0.21, Y: 0.23, Z: 0.25, W: 1.0}
	case "dwarven":
		shellCol = math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.22, W: 1.0}
		shellRough, shellMetal = 0.76, 0.12
		brickCol = math3d.Vec4{X: 0.54, Y: 0.39, Z: 0.20, W: 1.0}
		brickRough, brickMetal = 0.36, 0.82
		ingotCol = math3d.Vec4{X: 0.83, Y: 0.65, Z: 0.27, W: 1.0}
		ingotRough, ingotMetal = 0.22, 0.94
		gantryCol = math3d.Vec4{X: 0.62, Y: 0.45, Z: 0.22, W: 1.0}
		gantryRough, gantryMetal = 0.32, 0.88
		graphiteCol = math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.13, W: 1.0}
	case "industrial":
		shellCol = math3d.Vec4{X: 0.24, Y: 0.31, Z: 0.37, W: 1.0}
		shellRough, shellMetal = 0.48, 0.70
		brickCol = math3d.Vec4{X: 0.61, Y: 0.48, Z: 0.36, W: 1.0}
		ingotCol = math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.81, W: 1.0}
		gantryCol = math3d.Vec4{X: 0.77, Y: 0.56, Z: 0.16, W: 1.0}
		gantryRough, gantryMetal = 0.44, 0.62
	}

	return [6]scenemodel.Material{
		{
			Name:        "foundry_shell",
			DoubleSided: true,
			BaseColor:   shellCol,
			Roughness:   shellRough,
			Metallic:    shellMetal,
		},
		{
			Name:      "foundry_brick",
			BaseColor: brickCol,
			Roughness: brickRough,
			Metallic:  brickMetal,
		},
		{
			Name:      "foundry_molten",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.48, Z: 0.08, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.05,
			Emissive:  math3d.Vec3{X: 3.2, Y: 1.35, Z: 0.22},
		},
		{
			Name:      "foundry_ingot",
			BaseColor: ingotCol,
			Roughness: ingotRough,
			Metallic:  ingotMetal,
		},
		{
			Name:      "foundry_gantry",
			BaseColor: gantryCol,
			Roughness: gantryRough,
			Metallic:  gantryMetal,
		},
		{
			Name:      "foundry_graphite",
			BaseColor: graphiteCol,
			Roughness: 0.82,
			Metallic:  0.18,
		},
	}
}

// mfndBuildLadle builds a massive cradled foundry pouring ladle with trunnions,
// tilted pouring lip, overhead gantry bail, and ingot mold bed below.
func mfndBuildLadle(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Grounded steel cradle rails and refractory ingot mold bed.
	b.shell.addBox(0, 0.08, 0, 2.8, 0.16, 2.2)
	b.brick.addBox(0.55, 0.24, 0, 1.35, 0.16, 1.35)
	// Twin mold trough walls on the mold bed.
	for _, zOff := range []float64{-0.34, 0.34} {
		b.shell.addBox(0.55, 0.36, zOff-0.18, 1.22, 0.14, 0.07)
		b.shell.addBox(0.55, 0.36, zOff+0.18, 1.22, 0.14, 0.07)
		b.shell.addBox(-0.04, 0.36, zOff, 0.08, 0.14, 0.42)
		b.shell.addBox(1.14, 0.36, zOff, 0.08, 0.14, 0.42)
	}

	// Heavy A-frame trunnion stanchions on -Z and +Z sides.
	for _, side := range []float64{-1.0, 1.0} {
		z := side * 0.96
		b.shell.addBeam(mfndVec3{-0.55, 0.16, z}, mfndVec3{-0.10, 1.95, z}, 0.11, 0.09, 8)
		b.shell.addBeam(mfndVec3{0.35, 0.16, z}, mfndVec3{-0.10, 1.95, z}, 0.11, 0.09, 8)
		b.gantry.addBox(-0.10, 1.95, z, 0.34, 0.28, 0.22)
		// Trunnion pivot axle connecting stanchion to ladle shell.
		b.gantry.addBeam(mfndVec3{-0.10, 1.95, side * 0.72}, mfndVec3{-0.10, 1.95, side * 1.14}, 0.12, 0.12, 12)
	}

	// Massive steel ladle vessel (centered at x=-0.10, y=1.12..2.62).
	const (
		ladleX = -0.10
		y0     = 1.12
		y1     = 2.62
	)
	b.shell.addHollowCylinder(ladleX, 0, y0, y1, 0.68, 0.84, 0.56, 0.70, 0.18, 20)
	// Refractory brick inner lip collar.
	b.brick.addHollowCylinder(ladleX, 0, y1-0.24, y1+0.02, 0.70, 0.71, 0.58, 0.62, 0.01, 20)

	// Reinforcing steel belly bands + rivet studs.
	for _, bandY := range []float64{1.34, 1.92, 2.48} {
		t := (bandY - y0) / (y1 - y0)
		r := 0.68 + t*(0.84-0.68) + 0.02
		b.gantry.addTorusRing(ladleX, bandY, 0, r, 0.045, 20, 8)
	}

	// Tilted pouring lip spout on +X rim.
	b.shell.addRotatedBox(0.80, 2.50, 0, 0.48, 0.12, 0.34, 0, 0, -0.24)
	b.shell.addRotatedBox(0.80, 2.59, -0.16, 0.48, 0.14, 0.06, 0, 0, -0.24)
	b.shell.addRotatedBox(0.80, 2.59, 0.16, 0.48, 0.14, 0.06, 0, 0, -0.24)

	// Overhead gantry bail yoke, hooks, and vertical chain links.
	b.gantry.addBeam(mfndVec3{ladleX, 1.95, -0.96}, mfndVec3{ladleX, 3.35, -0.96}, 0.07, 0.07, 10)
	b.gantry.addBeam(mfndVec3{ladleX, 1.95, 0.96}, mfndVec3{ladleX, 3.35, 0.96}, 0.07, 0.07, 10)
	b.gantry.addBox(ladleX, 3.42, 0, 0.28, 0.22, 2.16)
	b.gantry.addTorusRing(ladleX, 3.68, 0, 0.18, 0.055, 14, 8)
	// Chain links rising above crane hook.
	for k := 0; k < 3; k++ {
		cy := 3.92 + float64(k)*0.22
		b.gantry.addBox(ladleX, cy, 0, 0.10, 0.18, 0.10)
	}

	if opts.Molten {
		// Glowing molten pool inside ladle.
		b.molten.addCylinder(ladleX, 0, 2.38, 2.48, 0.65, 0.68, 18, false, true)
		// Glowing metal riding the pouring lip.
		b.molten.addRotatedBox(0.82, 2.55, 0, 0.46, 0.07, 0.20, 0, 0, -0.24)
		// Molten pour stream arcing down into the mold bed.
		b.molten.addBeam(mfndVec3{1.02, 2.46, 0}, mfndVec3{0.78, 0.36, 0}, 0.075, 0.055, 10)
		// Glowing molten pools in the twin mold troughs.
		for _, zOff := range []float64{-0.34, 0.34} {
			b.molten.addBox(0.55, 0.37, zOff, 1.08, 0.09, 0.28)
		}
		b.molten.addBox(0.75, 0.37, 0, 0.22, 0.08, 0.56)
	}

	if opts.Ingots > 0 {
		b.ingot.addIngotStack(-1.05, 0.16, 0.55, opts.Ingots, rng)
	}
}

// mfndBuildSmelter builds a tall cupola blast-furnace smelter tower with
// refractory brick lining, bustle ring, tuyere blast pipes, and molten tap spout.
func mfndBuildSmelter(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Octagonal refractory hearth plinth on y=0.
	b.brick.addCylinder(0, 0, 0.0, 0.42, 1.38, 1.26, 8, true, true)
	b.shell.addCylinder(0, 0, 0.42, 1.55, 1.12, 1.04, 16, true, true)
	// Tapered main cupola shaft + upper stack.
	b.shell.addHollowCylinder(0, 0, 1.55, 3.65, 1.02, 0.72, 0.80, 0.52, 0.20, 16)
	b.brick.addHollowCylinder(0, 0, 3.55, 3.72, 0.68, 0.68, 0.52, 0.52, 0.01, 16)
	// Top flue chimney and spark-arrestor hood.
	b.shell.addCylinder(0, 0, 3.65, 4.45, 0.54, 0.42, 14, false, false)
	b.gantry.addCylinder(0, 0, 4.58, 4.82, 0.68, 0.12, 14, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		px, pz := 0.40*math.Cos(ang), 0.40*math.Sin(ang)
		b.gantry.addBeam(mfndVec3{px, 4.38, pz}, mfndVec3{px, 4.60, pz}, 0.035, 0.035, 6)
	}

	// Steel reinforcing bands around tower.
	for _, bandY := range []float64{0.95, 1.60, 2.35, 3.10, 3.60} {
		r := 1.08 - (bandY-0.95)*0.11
		b.gantry.addTorusRing(0, bandY, 0, r, 0.045, 18, 8)
	}

	// Bustle air-blast manifold ring and 6 radial tuyere pipes.
	b.gantry.addTorusRing(0, 1.92, 0, 1.28, 0.11, 20, 10)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		c, s := math.Cos(ang), math.Sin(ang)
		pTop := mfndVec3{1.26 * c, 1.88, 1.26 * s}
		pBot := mfndVec3{0.98 * c, 1.15, 0.98 * s}
		b.gantry.addBeam(pTop, pBot, 0.065, 0.055, 8)
	}
	// Vertical hot-blast supply standpipe on -X side.
	b.gantry.addCylinder(-1.46, 0, 0.0, 2.05, 0.16, 0.16, 12, true, true)
	b.gantry.addBeam(mfndVec3{-1.46, 1.92, 0}, mfndVec3{-1.22, 1.92, 0}, 0.12, 0.12, 10)

	// Molten tap spout and brick slag trough extending +X.
	b.brick.addBox(1.48, 0.24, 0, 1.10, 0.48, 0.68)
	b.shell.addBox(1.50, 0.54, -0.22, 1.04, 0.16, 0.10)
	b.shell.addBox(1.50, 0.54, 0.22, 1.04, 0.16, 0.10)
	b.shell.addBox(1.98, 0.54, 0, 0.10, 0.16, 0.52)
	b.graphite.addBox(1.06, 0.96, 0, 0.16, 0.34, 0.34)

	if opts.Molten {
		// Glowing tap hole and molten stream running into the trough.
		b.molten.addBox(1.08, 0.92, 0, 0.18, 0.20, 0.20)
		b.molten.addBeam(mfndVec3{1.12, 0.88, 0}, mfndVec3{1.32, 0.52, 0}, 0.065, 0.055, 8)
		b.molten.addBox(1.52, 0.52, 0, 0.88, 0.08, 0.32)
		// Subtle ember glow inside upper throat.
		b.molten.addCylinder(0, 0, 3.45, 3.55, 0.48, 0.48, 12, false, true)
	}

	if opts.Ingots > 0 {
		b.ingot.addIngotStack(1.35, 0.0, 0.92, opts.Ingots, rng)
	}
}

// mfndBuildIngot builds an iron ingot casting bench with twin sand-cast mold troughs,
// overhead pour launder, glowing freshly-poured bars, and stacked cooled ingots.
func mfndBuildIngot(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Heavy industrial casting bench frame on 4 flanged legs.
	for _, x := range []float64{-1.25, 1.25} {
		for _, z := range []float64{-0.58, 0.58} {
			b.shell.addBox(x, 0.04, z, 0.24, 0.08, 0.24)
			b.shell.addBox(x, 0.44, z, 0.12, 0.72, 0.12)
		}
	}
	// Cross-braces and bench deck.
	b.shell.addBox(0, 0.26, -0.58, 2.50, 0.08, 0.08)
	b.shell.addBox(0, 0.26, 0.58, 2.50, 0.08, 0.08)
	b.shell.addBox(0, 0.84, 0, 2.86, 0.12, 1.44)

	// Roller conveyor bars along underside of bench.
	for i := 0; i < 6; i++ {
		rx := -1.05 + float64(i)*0.42
		b.gantry.addBeam(mfndVec3{rx, 0.74, -0.64}, mfndVec3{rx, 0.74, 0.64}, 0.04, 0.04, 8)
	}

	// Twin refractory sand-cast mold troughs on the bench top.
	for _, zOff := range []float64{-0.34, 0.34} {
		b.brick.addBox(-0.22, 0.98, zOff, 2.02, 0.16, 0.52)
		// Partition dividers forming 4 ingot mold cavities per trough.
		for k := 0; k <= 4; k++ {
			px := -1.18 + float64(k)*0.48
			b.shell.addBox(px, 1.08, zOff, 0.06, 0.10, 0.50)
		}
		b.shell.addBox(-0.22, 1.08, zOff-0.23, 2.00, 0.10, 0.06)
		b.shell.addBox(-0.22, 1.08, zOff+0.23, 2.00, 0.10, 0.06)
	}

	// Overhead pour launder gantry arch at -X end.
	b.gantry.addBox(-0.94, 1.46, -0.66, 0.10, 1.12, 0.10)
	b.gantry.addBox(-0.94, 1.46, 0.66, 0.10, 1.12, 0.10)
	b.gantry.addBox(-0.94, 1.98, 0, 0.14, 0.12, 1.44)
	b.shell.addHollowCylinder(-0.94, 0, 1.56, 2.06, 0.12, 0.24, 0.08, 0.19, 0.08, 12)

	if opts.Molten {
		// Glowing freshly-poured metal bars inside the mold cavities.
		for _, zOff := range []float64{-0.34, 0.34} {
			for k := 0; k < 4; k++ {
				cx := -0.94 + float64(k)*0.48
				b.molten.addIngot(cx, 1.04, zOff, 0.36, 0.26, 0.08, 0)
			}
		}
		// Pour stream from launder funnel into first mold cavity.
		b.molten.addBeam(mfndVec3{-0.94, 1.58, 0}, mfndVec3{-0.94, 1.10, -0.34}, 0.045, 0.04, 8)
	}

	if opts.Ingots > 0 {
		// Cooled ingots stacked on the +X discharge deck of the bench.
		b.ingot.addIngotStack(1.06, 0.90, 0.0, opts.Ingots, rng)
	}
}

// mfndBuildArc builds a modern electric-arc furnace drum with 3 massive vertical
// graphite electrodes on hydraulic mast arms.
func mfndBuildArc(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Tilting rocker cradle base grounded on y=0.
	for _, z := range []float64{-0.76, 0.76} {
		b.shell.addBox(0, 0.08, z, 2.25, 0.16, 0.26)
		b.shell.addBox(-0.65, 0.30, z, 0.32, 0.32, 0.22)
		b.shell.addBox(0.65, 0.30, z, 0.32, 0.32, 0.22)
	}
	b.shell.addBox(0, 0.42, 0, 2.05, 0.16, 1.72)

	// Main circular furnace drum shell + refractory lining.
	b.shell.addHollowCylinder(0, 0, 0.50, 1.98, 1.18, 1.18, 0.96, 0.96, 0.22, 24)
	b.brick.addHollowCylinder(0, 0, 0.72, 1.96, 0.96, 0.96, 0.84, 0.84, 0.02, 24)
	b.gantry.addTorusRing(0, 0.92, 0, 1.20, 0.05, 24, 8)
	b.gantry.addTorusRing(0, 1.88, 0, 1.22, 0.06, 24, 8)

	// Domed water-cooled furnace roof ring.
	b.shell.addCylinder(0, 0, 1.98, 2.28, 1.22, 0.88, 24, false, true)

	// Pouring spout (+X) and slag door (-X).
	b.shell.addRotatedBox(1.36, 1.38, 0, 0.62, 0.22, 0.42, 0, 0, -0.18)
	b.shell.addBox(-1.22, 1.34, 0, 0.24, 0.56, 0.56)

	// Heavy hydraulic mast tower on -Z side.
	b.gantry.addBox(0, 0.12, -1.62, 0.96, 0.24, 0.72)
	b.gantry.addCylinder(0, -1.62, 0.24, 4.10, 0.26, 0.22, 12, true, true)
	b.gantry.addCylinder(-0.34, -1.62, 0.24, 3.65, 0.12, 0.12, 10, true, true)
	b.gantry.addCylinder(0.34, -1.62, 0.24, 3.65, 0.12, 0.12, 10, true, true)

	// 3 massive vertical graphite electrodes arranged in a triangle on hydraulic cantilever arms.
	electrodes := [3][3]float64{
		{0.0, 3.85, 0.34},
		{-0.32, 3.55, -0.22},
		{0.32, 3.25, -0.22},
	}
	for _, e := range electrodes {
		ex, armY, ez := e[0], e[1], e[2]
		// Cantilever mast arm from tower to electrode clamp.
		b.gantry.addBeam(mfndVec3{ex * 0.4, armY, -1.62}, mfndVec3{ex, armY, ez}, 0.085, 0.075, 8)
		// Electrode collar clamp + roof port sleeve.
		b.gantry.addCylinder(ex, ez, armY-0.12, armY+0.12, 0.17, 0.17, 12, true, true)
		b.brick.addCylinder(ex, ez, 2.18, 2.38, 0.16, 0.16, 12, false, true)
		// Massive dark graphite electrode rod.
		b.graphite.addCylinder(ex, ez, 1.48, armY+0.55, 0.11, 0.11, 14, true, true)
		// Power bus bar cable.
		b.gantry.addBeam(mfndVec3{ex * 0.6, armY + 0.24, -1.62}, mfndVec3{ex, armY + 0.06, ez}, 0.035, 0.035, 6)
	}

	if opts.Molten {
		// Glowing molten bath and arc glow around electrode ports & spout.
		b.molten.addCylinder(0, 0, 1.38, 1.50, 0.82, 0.82, 20, false, true)
		b.molten.addRotatedBox(1.38, 1.48, 0, 0.56, 0.08, 0.24, 0, 0, -0.18)
		b.molten.addBox(-1.34, 1.30, 0, 0.08, 0.28, 0.32)
		for _, e := range electrodes {
			b.molten.addTorusRing(e[0], 2.34, e[2], 0.14, 0.025, 12, 6)
		}
	}

	if opts.Ingots > 0 {
		b.ingot.addIngotStack(1.52, 0.0, 0.92, opts.Ingots, rng)
	}
}

// mfndBuildDwarven builds a grand carved basalt-and-bronze dwarven magma foundry
// basin with geometric reliefs, pouring channels, and an anvil deck.
func mfndBuildDwarven(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Stepped octagonal basalt plinth grounded on y=0.
	b.shell.addCylinder(0, 0, 0.0, 0.26, 2.05, 1.96, 8, true, true)
	b.shell.addCylinder(0, 0, 0.26, 0.54, 1.72, 1.64, 8, true, true)

	// Carved octagonal magma basin with thick geometric walls.
	b.shell.addHollowCylinder(0, 0, 0.54, 1.46, 1.42, 1.48, 1.02, 1.06, 0.26, 8)
	// Bronze trim bands and geometric relief ribs around each of the 8 faces.
	b.brick.addTorusRing(0, 0.62, 0, 1.44, 0.06, 8, 6)
	b.brick.addTorusRing(0, 1.44, 0, 1.48, 0.07, 8, 6)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		c, s := math.Cos(ang), math.Sin(ang)
		b.shell.addRotatedBox(1.42*c, 1.02, 1.42*s, 0.22, 0.98, 0.26, 0, -ang, 0)
		b.gantry.addRotatedBox(1.54*c, 1.02, 1.54*s, 0.08, 0.72, 0.14, 0, -ang, 0)
	}

	// Twin rear monumental brazier/chimney pylons (-X side).
	for _, z := range []float64{-1.25, 1.25} {
		b.shell.addBox(-1.32, 1.40, z, 0.54, 2.28, 0.54)
		b.brick.addBox(-1.32, 2.58, z, 0.64, 0.16, 0.64)
		b.gantry.addBox(-1.32, 1.42, z, 0.60, 0.18, 0.60)
	}
	// Carved cross-lintel bridging the rear pylons.
	b.shell.addBox(-1.32, 2.28, 0, 0.42, 0.34, 2.50)
	b.gantry.addBox(-1.12, 2.28, 0, 0.10, 0.20, 1.85)

	// Radiant pouring channels extending +Z and -Z from the basin.
	for _, side := range []float64{-1.0, 1.0} {
		b.shell.addBox(0, 0.64, side*1.76, 0.52, 0.36, 0.78)
		b.gantry.addBox(0, 0.88, side*1.46, 0.44, 0.16, 0.18)
	}

	// Cantilevered anvil deck on +X side with dwarven horn anvil.
	b.shell.addBox(1.88, 0.27, 0, 1.18, 0.54, 1.48)
	b.brick.addBox(1.88, 0.58, 0, 1.10, 0.08, 1.38)
	// Anvil plinth + forged anvil body + tapered horn.
	b.shell.addBox(1.94, 0.84, 0, 0.44, 0.44, 0.44)
	b.graphite.addBox(1.94, 1.14, 0, 0.34, 0.16, 0.52)
	b.graphite.addBox(1.94, 1.28, 0, 0.24, 0.14, 0.38)
	b.graphite.addBox(1.94, 1.42, 0, 0.36, 0.16, 0.66)
	b.graphite.addBeam(mfndVec3{1.94, 1.42, 0.32}, mfndVec3{1.94, 1.44, 0.66}, 0.10, 0.025, 8)

	if opts.Molten {
		// Glowing magma pool inside the octagonal basin.
		b.molten.addCylinder(0, 0, 1.24, 1.34, 1.04, 1.04, 8, false, true)
		// Glowing magma flowing in side pouring channels.
		for _, side := range []float64{-1.0, 1.0} {
			b.molten.addBox(0, 0.84, side*1.76, 0.24, 0.06, 0.72)
		}
		// Glowing coals atop rear brazier pylons.
		for _, z := range []float64{-1.25, 1.25} {
			b.molten.addBox(-1.32, 2.70, z, 0.36, 0.10, 0.36)
		}
	}

	if opts.Ingots > 0 {
		b.ingot.addIngotStack(1.92, 0.62, -0.46, opts.Ingots, rng)
	}
}

// mfndBuildCrucible builds a compact workshop floor crucible furnace with glowing
// ceramic melting pot, long steel tongs, and a charcoal bin.
func mfndBuildCrucible(opts mfndOptions, rng *mfndRNG, b *mfndBuilder) {
	// Square cast-iron floor hearth plate grounded on y=0.
	b.shell.addBox(0, 0.04, 0, 1.88, 0.08, 1.56)

	// Cylindrical refractory brick furnace drum with steel jacket and reinforcing bands.
	b.shell.addHollowCylinder(0.18, 0, 0.08, 1.06, 0.56, 0.54, 0.40, 0.40, 0.16, 18)
	b.brick.addHollowCylinder(0.18, 0, 0.24, 1.07, 0.41, 0.41, 0.31, 0.31, 0.02, 18)
	for _, bandY := range []float64{0.24, 0.62, 0.98} {
		b.gantry.addTorusRing(0.18, bandY, 0, 0.565, 0.026, 18, 6)
	}

	// Slightly open hinged lid resting off to the rear (-Z).
	b.shell.addCylinder(0.18, -0.58, 1.04, 1.14, 0.48, 0.44, 16, true, true)
	b.gantry.addBox(0.18, 1.04, -0.52, 0.14, 0.10, 0.16)

	// Side air-blower intake pipe (+X side).
	b.gantry.addBeam(mfndVec3{0.72, 0.34, 0}, mfndVec3{1.04, 0.34, 0}, 0.07, 0.07, 10)
	b.shell.addCylinder(1.06, 0, 0.14, 0.54, 0.14, 0.14, 12, true, true)

	// Ceramic/graphite crucible melting pot seated inside the furnace chamber.
	b.graphite.addHollowCylinder(0.18, 0, 0.34, 1.18, 0.18, 0.24, 0.14, 0.20, 0.06, 16)

	// Long forged steel crucible tongs leaning against the front-right side.
	b.gantry.addBeam(mfndVec3{0.74, 0.08, 0.58}, mfndVec3{0.44, 1.32, 0.46}, 0.022, 0.022, 6)
	b.gantry.addBeam(mfndVec3{0.82, 0.08, 0.52}, mfndVec3{0.48, 1.32, 0.42}, 0.022, 0.022, 6)
	b.gantry.addTorusRing(0.56, 0.94, 0.48, 0.07, 0.018, 10, 6)

	// Open iron charcoal bin on -X side filled with chunky charcoal lumps.
	b.shell.addBox(-0.66, 0.26, -0.18, 0.48, 0.36, 0.54)
	b.shell.addBox(-0.66, 0.46, -0.43, 0.48, 0.08, 0.04)
	b.shell.addBox(-0.66, 0.46, 0.07, 0.48, 0.08, 0.04)
	b.shell.addBox(-0.88, 0.46, -0.18, 0.04, 0.08, 0.54)
	b.shell.addBox(-0.44, 0.46, -0.18, 0.04, 0.08, 0.54)
	for i := 0; i < 10; i++ {
		cx := -0.66 + rng.rangeFloat(-0.16, 0.16)
		cz := -0.18 + rng.rangeFloat(-0.18, 0.18)
		s := rng.rangeFloat(0.06, 0.11)
		b.graphite.addRotatedBox(cx, 0.46+s*0.35, cz, s, s*0.8, s*0.9,
			rng.rangeFloat(0, 1.2), rng.rangeFloat(0, 3.1), rng.rangeFloat(0, 1.2))
	}

	if opts.Molten {
		// Glowing molten pool inside crucible pot and hot firebox ring around base.
		b.molten.addCylinder(0.18, 0, 1.02, 1.12, 0.18, 0.19, 14, false, true)
		b.molten.addTorusRing(0.18, 0.82, 0, 0.28, 0.045, 16, 6)
	}

	if opts.Ingots > 0 {
		b.ingot.addIngotStack(-0.56, 0.08, 0.44, opts.Ingots, rng)
	}
}

func mfndBuild(opts mfndOptions) (*scenemodel.Built, mfndReport, error) {
	rng := mfndNewRNG(opts.Seed)
	b := mfndNewBuilder()

	switch opts.Preset {
	case "ladle":
		mfndBuildLadle(opts, rng, b)
	case "smelter":
		mfndBuildSmelter(opts, rng, b)
	case "ingot":
		mfndBuildIngot(opts, rng, b)
	case "arc":
		mfndBuildArc(opts, rng, b)
	case "dwarven":
		mfndBuildDwarven(opts, rng, b)
	case "crucible":
		mfndBuildCrucible(opts, rng, b)
	default:
		return nil, mfndReport{}, fmt.Errorf("gen mesh foundry: unsupported style %q", opts.Preset)
	}

	all := b.all()
	bMin, bMax, ok := mfndCombinedBounds(all...)
	if !ok || (bMax[1]-bMin[1]) <= 1e-9 {
		return nil, mfndReport{}, fmt.Errorf("gen mesh foundry: style %q produced degenerate geometry", opts.Preset)
	}

	// Ground strictly on y=0 and apply uniform scale.
	shiftY := -bMin[1]
	for _, sm := range all {
		sm.scaleAndGround(opts.Scale, shiftY)
	}

	mats := mfndBuildMaterials(opts.Finish)
	parts := make([]scenemodel.Part, 0, len(all))
	matNames := make([]string, 0, len(all))
	for i, sm := range all {
		if len(sm.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("foundry")
	if err := root.AddChild(node); err != nil {
		return nil, mfndReport{}, fmt.Errorf("gen mesh foundry: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"foundry": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "foundry",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax, _ = mfndCombinedBounds(all...)

	rep := mfndReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Molten:    opts.Molten,
		Ingots:    opts.Ingots,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfndCleanVec3(bMin),
		BoundsMax: mfndCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfoundry-*.tmp")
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

func mfndWriteGLB(outPath string, opts mfndOptions) (mfndReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfndReport{}, errors.New("gen mesh foundry: output path is required")
	}

	built, rep, err := mfndBuild(opts)
	if err != nil {
		return mfndReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfndReport{}, fmt.Errorf("gen mesh foundry: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfndReport{}, fmt.Errorf("gen mesh foundry: mkdir: %w", err)
	}
	if err := mfndWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfndReport{}, fmt.Errorf("gen mesh foundry: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
