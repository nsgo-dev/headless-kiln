package meshgr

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

var MeshgranaryCommand = &clikit.Command{
	Name:    "meshgranary",
	Summary: "Generate procedural agricultural granary storehouse GLBs (staddle, takayuka, corncrib)",
	Define:  mgrnyDefine,
}

const (
	mgrnyDefaultStyle = "staddle"
	mgrnyDefaultScale = 1.0
	mgrnyDefaultProps = true
	mgrnyDefaultSeed  = int64(1)
)

type mgrnyOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Scale  float64
	Roof   string
	Props  bool
	Seed   int64
}

type mgrnyReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Roof      string     `json:"roof"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Scale     float64    `json:"scale"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrnyResult struct {
	clikit.Result
	mgrnyReport
}

func mgrnyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		scale   float64
		roof    string
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgrnyDefaultStyle, "granary `style`: staddle, takayuka, or corncrib")
	fs.Float64Var(&width, "width", 0, "optional footprint width in `metres` (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "optional footprint depth in `metres` (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "optional overall ridge height in `metres` (0 uses style default)")
	fs.Float64Var(&scale, "scale", mgrnyDefaultScale, "uniform output `scale` multiplier (> 0)")
	fs.StringVar(&roof, "roof", "", "optional roof covering override: thatch, tile, or metal (empty uses style default)")
	fs.BoolVar(&props, "props", mgrnyDefaultProps, "include exterior grain sacks, rice bales, or corn crates")
	fs.Int64Var(&seed, "seed", mgrnyDefaultSeed, "deterministic PRNG `seed` for structural and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh granary takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh granary needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgrnyValidStyle(style) {
			return clikit.Usagef("-style must be staddle, takayuka, or corncrib, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		roof = strings.ToLower(strings.TrimSpace(roof))
		if roof != "" && !mgrnyValidRoof(roof) {
			return clikit.Usagef("-roof must be thatch, tile, or metal, got %q", roof)
		}

		opts := mgrnyOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Scale:  scale,
			Roof:   roof,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mgrnyWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrnyResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgranary"},
			mgrnyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s granary, roof=%s, %.4g×%.4g×%.4gm, scale=%.3g, props=%t, mats=%d, verts=%d, tris=%d, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Roof, rep.Width, rep.Depth, rep.Height, rep.Scale, rep.Props,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgrnyValidStyle(s string) bool {
	switch s {
	case "staddle", "takayuka", "corncrib":
		return true
	default:
		return false
	}
}

func mgrnyValidRoof(r string) bool {
	switch r {
	case "thatch", "tile", "metal":
		return true
	default:
		return false
	}
}

func mgrnyDefaultDims(style string) (width, depth, height float64, roof string) {
	switch style {
	case "takayuka":
		return 4.4, 5.6, 5.6, "thatch"
	case "corncrib":
		return 3.2, 5.6, 4.6, "metal"
	default: // staddle
		return 4.6, 6.0, 5.4, "thatch"
	}
}

// mgrnyRNG is a deterministic xorshift64* PRNG.
type mgrnyRNG struct {
	state uint64
}

func mgrnyNewRNG(seed int64) *mgrnyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mgrnyRNG{state: s}
}

func (r *mgrnyRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgrnyRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mgrnyRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mgrnySubmesh accumulates triangle geometry for one material slot.
type mgrnySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mgrnyVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mgrnyVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mgrnySub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mgrnyAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mgrnyScaleVec(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mgrnyCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mgrnyNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mgrnyDist(a, b math3d.Vec3) float64 {
	dx := float64(a.X - b.X)
	dy := float64(a.Y - b.Y)
	dz := float64(a.Z - b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func (m *mgrnySubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mgrnySubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mgrnySubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	n := mgrnyNormalize(mgrnyCross(mgrnySub(p1, p0), mgrnySub(p2, p0)))
	w := mgrnyDist(p0, p1) * uScale
	h := mgrnyDist(p0, p3) * vScale
	m.addQuad(p0, p1, p2, p3, n,
		mgrnyVec2(0, 0), mgrnyVec2(w, 0), mgrnyVec2(w, h), mgrnyVec2(0, h))
}

func (m *mgrnySubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, uvScale float64) {
	n := mgrnyNormalize(mgrnyCross(mgrnySub(p1, p0), mgrnySub(p2, p0)))
	w := mgrnyDist(p0, p1) * uvScale
	h := mgrnyDist(p0, p2) * uvScale
	m.addTri(p0, p1, p2, n,
		mgrnyVec2(0, 0), mgrnyVec2(w, 0), mgrnyVec2(w*0.5, h))
}

// addBox appends an axis-aligned box with min=(x0,y0,z0) and max=(x1,y1,z1).
func (m *mgrnySubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	p000 := mgrnyVec3(x0, y0, z0)
	p100 := mgrnyVec3(x1, y0, z0)
	p110 := mgrnyVec3(x1, y1, z0)
	p010 := mgrnyVec3(x0, y1, z0)
	p001 := mgrnyVec3(x0, y0, z1)
	p101 := mgrnyVec3(x1, y0, z1)
	p111 := mgrnyVec3(x1, y1, z1)
	p011 := mgrnyVec3(x0, y1, z1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, mgrnyVec3(0, 0, 1),
		mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dy), mgrnyVec2(0, dy))
	// -Z back
	m.addQuad(p100, p000, p010, p110, mgrnyVec3(0, 0, -1),
		mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dy), mgrnyVec2(0, dy))
	// +X right
	m.addQuad(p101, p100, p110, p111, mgrnyVec3(1, 0, 0),
		mgrnyVec2(0, 0), mgrnyVec2(dz, 0), mgrnyVec2(dz, dy), mgrnyVec2(0, dy))
	// -X left
	m.addQuad(p000, p001, p011, p010, mgrnyVec3(-1, 0, 0),
		mgrnyVec2(0, 0), mgrnyVec2(dz, 0), mgrnyVec2(dz, dy), mgrnyVec2(0, dy))
	// +Y top
	m.addQuad(p011, p111, p110, p010, mgrnyVec3(0, 1, 0),
		mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dz), mgrnyVec2(0, dz))
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mgrnyVec3(0, -1, 0),
		mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dz), mgrnyVec2(0, dz))
}

// addOrientedBox adds a box centered at c with orthonormal axes ux, uy, uz and half-extents hx, hy, hz.
func (m *mgrnySubmesh) addOrientedBox(c, ux, uy, uz math3d.Vec3, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	vx := mgrnyScaleVec(ux, hx)
	vy := mgrnyScaleVec(uy, hy)
	vz := mgrnyScaleVec(uz, hz)
	pt := func(sx, sy, sz float64) math3d.Vec3 {
		return mgrnyAdd(c, mgrnyAdd(mgrnyScaleVec(vx, sx), mgrnyAdd(mgrnyScaleVec(vy, sy), mgrnyScaleVec(vz, sz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	dx, dy, dz := 2*hx, 2*hy, 2*hz
	m.addQuad(p001, p101, p111, p011, uz, mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dy), mgrnyVec2(0, dy))
	m.addQuad(p100, p000, p010, p110, mgrnyScaleVec(uz, -1), mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dy), mgrnyVec2(0, dy))
	m.addQuad(p101, p100, p110, p111, ux, mgrnyVec2(0, 0), mgrnyVec2(dz, 0), mgrnyVec2(dz, dy), mgrnyVec2(0, dy))
	m.addQuad(p000, p001, p011, p010, mgrnyScaleVec(ux, -1), mgrnyVec2(0, 0), mgrnyVec2(dz, 0), mgrnyVec2(dz, dy), mgrnyVec2(0, dy))
	m.addQuad(p011, p111, p110, p010, uy, mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dz), mgrnyVec2(0, dz))
	m.addQuad(p000, p100, p101, p001, mgrnyScaleVec(uy, -1), mgrnyVec2(0, 0), mgrnyVec2(dx, 0), mgrnyVec2(dx, dz), mgrnyVec2(0, dz))
}

// addBeam adds a rectangular beam from a to b with width w and thickness t.
func (m *mgrnySubmesh) addBeam(a, b math3d.Vec3, w, t float64) {
	d := mgrnySub(b, a)
	length := math.Sqrt(float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y) + float64(d.Z)*float64(d.Z))
	if length < 1e-5 {
		return
	}
	uz := mgrnyNormalize(d)
	ref := mgrnyVec3(0, 1, 0)
	if math.Abs(float64(uz.Y)) > 0.95 {
		ref = mgrnyVec3(1, 0, 0)
	}
	ux := mgrnyNormalize(mgrnyCross(ref, uz))
	uy := mgrnyNormalize(mgrnyCross(uz, ux))
	mid := mgrnyScaleVec(mgrnyAdd(a, b), 0.5)
	m.addOrientedBox(mid, ux, uy, uz, w*0.5, t*0.5, length*0.5)
}

// addCylinderY adds a vertical (Y-axis) frustum/cylinder from y0 to y1 with radii r0, r1.
func (m *mgrnySubmesh) addCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	h := y1 - y0
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		p0 := mgrnyVec3(cx+r0*c0, y0, cz+r0*s0)
		p1 := mgrnyVec3(cx+r0*c1, y0, cz+r0*s1)
		p2 := mgrnyVec3(cx+r1*c1, y1, cz+r1*s1)
		p3 := mgrnyVec3(cx+r1*c0, y1, cz+r1*s0)
		// Outward normal for CCW winding when looking from outside:
		// Note: as angle increases from a0 to a1 in (cos, sin) = (X, Z), (p1-p0) points along (-sin, 0, cos),
		// and (p3-p0) points along +Y, so cross(p1-p0, p3-p0) points inward; therefore swap order p0,p3,p2,p1.
		n := mgrnyNormalize(mgrnyVec3(cm, slope, sm))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(p0, p3, p2, p1, n,
			mgrnyVec2(u0, 0), mgrnyVec2(u0, h), mgrnyVec2(u1, h), mgrnyVec2(u1, 0))

		if capTop && r1 > 1e-6 {
			ct := mgrnyVec3(cx, y1, cz)
			m.addTri(ct, p2, p3, mgrnyVec3(0, 1, 0),
				mgrnyVec2(0.5, 0.5), mgrnyVec2(0.5+0.5*c1, 0.5+0.5*s1), mgrnyVec2(0.5+0.5*c0, 0.5+0.5*s0))
		}
		if capBot && r0 > 1e-6 {
			cb := mgrnyVec3(cx, y0, cz)
			m.addTri(cb, p0, p1, mgrnyVec3(0, -1, 0),
				mgrnyVec2(0.5, 0.5), mgrnyVec2(0.5+0.5*c0, 0.5+0.5*s0), mgrnyVec2(0.5+0.5*c1, 0.5+0.5*s1))
		}
	}
}

// addCylinderAxis adds a cylinder along an arbitrary axis from a to b with radii r0, r1.
func (m *mgrnySubmesh) addCylinderAxis(a, b math3d.Vec3, r0, r1 float64, segs int, capEnds bool) {
	d := mgrnySub(b, a)
	h := math.Sqrt(float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y) + float64(d.Z)*float64(d.Z))
	if h < 1e-5 || segs < 3 {
		return
	}
	uz := mgrnyNormalize(d)
	ref := mgrnyVec3(0, 1, 0)
	if math.Abs(float64(uz.Y)) > 0.95 {
		ref = mgrnyVec3(1, 0, 0)
	}
	ux := mgrnyNormalize(mgrnyCross(ref, uz))
	uy := mgrnyNormalize(mgrnyCross(uz, ux))
	slope := (r0 - r1) / h

	ringPt := func(origin math3d.Vec3, rad, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return mgrnyAdd(origin, mgrnyAdd(mgrnyScaleVec(ux, rad*c), mgrnyScaleVec(uy, rad*s)))
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		p0 := ringPt(a, r0, a0)
		p1 := ringPt(a, r0, a1)
		p2 := ringPt(b, r1, a1)
		p3 := ringPt(b, r1, a0)

		radial := mgrnyAdd(mgrnyScaleVec(ux, cm), mgrnyScaleVec(uy, sm))
		n := mgrnyNormalize(mgrnyAdd(radial, mgrnyScaleVec(uz, slope)))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(p0, p1, p2, p3, n,
			mgrnyVec2(u0, 0), mgrnyVec2(u1, 0), mgrnyVec2(u1, h), mgrnyVec2(u0, h))

		if capEnds {
			if r1 > 1e-6 {
				m.addTri(b, p3, p2, uz,
					mgrnyVec2(0.5, 0.5), mgrnyVec2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)),
					mgrnyVec2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)))
			}
			if r0 > 1e-6 {
				m.addTri(a, p1, p0, mgrnyScaleVec(uz, -1),
					mgrnyVec2(0.5, 0.5), mgrnyVec2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)),
					mgrnyVec2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)))
			}
		}
	}
}

// addLatheY builds a revolved profile (rings of (y, radius)) around (cx, cz).
func (m *mgrnySubmesh) addLatheY(cx, cz float64, rings [][2]float64, segs int, scaleX, scaleZ float64) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	for r := 0; r < len(rings)-1; r++ {
		y0, rad0 := rings[r][0], rings[r][1]
		y1, rad1 := rings[r+1][0], rings[r+1][1]
		dy := y1 - y0
		dr := rad0 - rad1
		if math.Abs(dy) < 1e-6 && math.Abs(dr) < 1e-6 {
			continue
		}
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := mgrnyVec3(cx+rad0*c0*scaleX, y0, cz+rad0*s0*scaleZ)
			p1 := mgrnyVec3(cx+rad0*c1*scaleX, y0, cz+rad0*s1*scaleZ)
			p2 := mgrnyVec3(cx+rad1*c1*scaleX, y1, cz+rad1*s1*scaleZ)
			p3 := mgrnyVec3(cx+rad1*c0*scaleX, y1, cz+rad1*s0*scaleZ)

			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			v0 := float64(r) / float64(len(rings)-1)
			v1 := float64(r+1) / float64(len(rings)-1)

			if rad0 < 1e-6 && rad1 > 1e-6 {
				n := mgrnyNormalize(mgrnyCross(mgrnySub(p3, p0), mgrnySub(p2, p0)))
				m.addTri(p0, p3, p2, n, mgrnyVec2(0.5, v0), mgrnyVec2(u0, v1), mgrnyVec2(u1, v1))
			} else if rad1 < 1e-6 && rad0 > 1e-6 {
				n := mgrnyNormalize(mgrnyCross(mgrnySub(p3, p0), mgrnySub(p1, p0)))
				m.addTri(p0, p3, p1, n, mgrnyVec2(u0, v0), mgrnyVec2(0.5, v1), mgrnyVec2(u1, v0))
			} else if rad0 > 1e-6 && rad1 > 1e-6 {
				n := mgrnyNormalize(mgrnyCross(mgrnySub(p3, p0), mgrnySub(p1, p0)))
				m.addQuad(p0, p3, p2, p1, n,
					mgrnyVec2(u0, v0), mgrnyVec2(u0, v1), mgrnyVec2(u1, v1), mgrnyVec2(u1, v0))
			}
		}
	}
}

// mgrnyGroups holds material-grouped submeshes.
type mgrnyGroups struct {
	stone    *mgrnySubmesh
	timber   *mgrnySubmesh
	siding   *mgrnySubmesh
	roof     *mgrnySubmesh
	iron     *mgrnySubmesh
	burlap   *mgrnySubmesh
	corn     *mgrnySubmesh
	rope     *mgrnySubmesh
	interior *mgrnySubmesh
}

func mgrnyNewGroups() *mgrnyGroups {
	return &mgrnyGroups{
		stone:    &mgrnySubmesh{},
		timber:   &mgrnySubmesh{},
		siding:   &mgrnySubmesh{},
		roof:     &mgrnySubmesh{},
		iron:     &mgrnySubmesh{},
		burlap:   &mgrnySubmesh{},
		corn:     &mgrnySubmesh{},
		rope:     &mgrnySubmesh{},
		interior: &mgrnySubmesh{},
	}
}

func mgrnyHexToLinear(hex string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	hexVal := func(b byte) int {
		switch {
		case b >= '0' && b <= '9':
			return int(b - '0')
		case b >= 'a' && b <= 'f':
			return int(b-'a') + 10
		case b >= 'A' && b <= 'F':
			return int(b-'A') + 10
		default:
			return 0
		}
	}
	toLin := func(hi, lo byte) float32 {
		v := float64(hexVal(hi)*16+hexVal(lo)) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(s[0], s[1]), toLin(s[2], s[3]), toLin(s[4], s[5])}
}

func mgrnyColor(hex string) math3d.Vec4 {
	c := mgrnyHexToLinear(hex)
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
}

type mgrnyPalette struct {
	stone    scenemodel.Material
	timber   scenemodel.Material
	siding   scenemodel.Material
	roof     scenemodel.Material
	iron     scenemodel.Material
	burlap   scenemodel.Material
	corn     scenemodel.Material
	rope     scenemodel.Material
	interior scenemodel.Material
}

func mgrnyBuildPalette(style, roof string) mgrnyPalette {
	stoneHex := "#7D7A73"
	timberHex := "#4A3421"
	sidingHex := "#78583B"
	burlapHex := "#C2A675"
	ropeHex := "#9B7E4C"

	switch style {
	case "takayuka":
		stoneHex = "#6D7072"
		timberHex = "#5A3F26"
		sidingHex = "#8A6742"
		burlapHex = "#C6AF7C"
		ropeHex = "#8C6F3F"
	case "corncrib":
		stoneHex = "#7A766E"
		timberHex = "#563D27"
		sidingHex = "#8D6A46"
	}

	roofHex := "#B89550"
	roofRough := float32(0.94)
	roofMetal := float32(0.0)
	switch roof {
	case "tile":
		roofHex = "#8B442E"
		roofRough = 0.78
		roofMetal = 0.02
	case "metal":
		roofHex = "#6B737A"
		roofRough = 0.46
		roofMetal = 0.74
	}

	return mgrnyPalette{
		stone: scenemodel.Material{
			Name:      "granary_stone",
			BaseColor: mgrnyColor(stoneHex),
			Roughness: 0.92,
			Metallic:  0.0,
		},
		timber: scenemodel.Material{
			Name:      "granary_timber",
			BaseColor: mgrnyColor(timberHex),
			Roughness: 0.85,
			Metallic:  0.0,
		},
		siding: scenemodel.Material{
			Name:      "granary_siding",
			BaseColor: mgrnyColor(sidingHex),
			Roughness: 0.84,
			Metallic:  0.0,
		},
		roof: scenemodel.Material{
			Name:      "granary_roof",
			BaseColor: mgrnyColor(roofHex),
			Roughness: roofRough,
			Metallic:  roofMetal,
		},
		iron: scenemodel.Material{
			Name:      "granary_iron",
			BaseColor: mgrnyColor("#2E3237"),
			Roughness: 0.42,
			Metallic:  0.85,
		},
		burlap: scenemodel.Material{
			Name:      "granary_burlap",
			BaseColor: mgrnyColor(burlapHex),
			Roughness: 0.92,
			Metallic:  0.0,
		},
		corn: scenemodel.Material{
			Name:      "granary_corn",
			BaseColor: mgrnyColor("#DFA92E"),
			Roughness: 0.68,
			Metallic:  0.0,
		},
		rope: scenemodel.Material{
			Name:      "granary_rope",
			BaseColor: mgrnyColor(ropeHex),
			Roughness: 0.90,
			Metallic:  0.0,
		},
		interior: scenemodel.Material{
			Name:      "granary_interior",
			BaseColor: mgrnyColor("#221A13"),
			Roughness: 0.95,
			Metallic:  0.0,
		},
	}
}

// ---------------------------------------------------------------------------
// Shared prop helpers: grain sacks, rice bales, corn cobs, crates
// ---------------------------------------------------------------------------

// mgrnyAddGrainSack adds a plump burlap wheat sack with tied neck at (cx, yBase, cz).
func mgrnyAddGrainSack(g *mgrnyGroups, cx, yBase, cz, radius, height, yaw float64) {
	rings := [][2]float64{
		{yBase, 0},
		{yBase + height*0.04, radius * 0.88},
		{yBase + height*0.24, radius * 1.05},
		{yBase + height*0.55, radius * 0.96},
		{yBase + height*0.78, radius * 0.64},
		{yBase + height*0.86, radius * 0.30},
		{yBase + height*0.95, radius * 0.44},
		{yBase + height, 0},
	}
	sx := 1.08
	sz := 0.86
	if math.Abs(math.Sin(yaw)) > 0.7 {
		sx, sz = sz, sx
	}
	g.burlap.addLatheY(cx, cz, rings, 12, sx, sz)

	// Hemp rope tie around the cinched neck.
	neckY := yBase + height*0.85
	g.rope.addCylinderY(cx, cz, neckY-0.018, neckY+0.018, radius*0.35, radius*0.35, 10, true, true)
}

// mgrnyAddRiceBale adds a horizontal woven straw rice bale (komedawara) bound with hemp ropes.
func mgrnyAddRiceBale(g *mgrnyGroups, cx, cy, cz, length, radius, yaw float64) {
	ux := mgrnyVec3(math.Cos(yaw), 0, math.Sin(yaw))
	a := mgrnyAdd(mgrnyVec3(cx, cy, cz), mgrnyScaleVec(ux, -length*0.5))
	b := mgrnyAdd(mgrnyVec3(cx, cy, cz), mgrnyScaleVec(ux, length*0.5))
	g.burlap.addCylinderAxis(a, b, radius, radius, 12, true)

	// Three circumferential hemp binding ropes.
	for _, frac := range []float64{-0.34, 0.0, 0.34} {
		p0 := mgrnyAdd(mgrnyVec3(cx, cy, cz), mgrnyScaleVec(ux, length*frac-0.018))
		p1 := mgrnyAdd(mgrnyVec3(cx, cy, cz), mgrnyScaleVec(ux, length*frac+0.018))
		g.rope.addCylinderAxis(p0, p1, radius*1.045, radius*1.045, 12, false)
	}
}

// mgrnyAddCornEar adds a single tapered golden corn cob between a and b.
func mgrnyAddCornEar(g *mgrnyGroups, a, b math3d.Vec3, rBase, rTip float64) {
	g.corn.addCylinderAxis(a, b, rBase, rTip, 6, true)
}

// mgrnyAddStrapHinge adds a medieval forged-iron strap hinge on the +Z face.
func mgrnyAddStrapHinge(g *mgrnyGroups, xStart, xEnd, y, z float64) {
	x0, x1 := xStart, xEnd
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	g.iron.addBox(x0, y-0.025, z, x1, y+0.025, z+0.018)
	// Rounded knuckle pintle at xStart.
	g.iron.addCylinderY(xStart, z+0.012, y-0.042, y+0.042, 0.018, 0.018, 8, true, true)
	// Decorative spade finial at xEnd.
	g.iron.addBox(xEnd-0.032, y-0.042, z, xEnd+0.032, y+0.042, z+0.020)
}

// ---------------------------------------------------------------------------
// Style 1: Medieval English Staddle-Stone Timber Granary Barn
// ---------------------------------------------------------------------------

func mgrnyBuildStaddle(g *mgrnyGroups, w, d, h float64, roofStyle string, props bool, rng *mgrnyRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Proportional heights: staddle stones ~0.78m, wall height ~46% of remaining height.
	staddleH := math.Min(0.82, math.Max(0.58, h*0.145))
	sillH := 0.18
	floorY := staddleH + sillH
	eaveY := floorY + math.Max(1.6, (h-floorY)*0.52)
	ridgeY := h

	// 1. Mushroom-shaped carved granite staddle stones (3x3 or 3x4 grid).
	colsX := 3
	rowsZ := 3
	if d >= 5.2 {
		rowsZ = 4
	}
	insetX := math.Min(0.42, w*0.10)
	insetZ := math.Min(0.46, d*0.09)
	for ix := 0; ix < colsX; ix++ {
		fx := -1.0 + 2.0*float64(ix)/float64(colsX-1)
		sx := fx * (hw - insetX)
		for iz := 0; iz < rowsZ; iz++ {
			fz := -1.0 + 2.0*float64(iz)/float64(rowsZ-1)
			sz := fz * (hd - insetZ)
			mgrnyAddStaddleStone(g, sx, sz, staddleH, rng.rangeFloat(0.96, 1.04))
		}
	}

	// 2. Heavy oak sill beams & floor joists resting on staddle caps.
	beamW := 0.18
	// Longitudinal beams along Z under each column.
	for ix := 0; ix < colsX; ix++ {
		fx := -1.0 + 2.0*float64(ix)/float64(colsX-1)
		sx := fx * (hw - insetX)
		g.timber.addBox(sx-beamW*0.5, staddleH, -hd+0.06, sx+beamW*0.5, floorY, hd-0.06)
	}
	// Transverse cross-joists along X.
	nJoists := rowsZ*2 - 1
	for i := 0; i < nJoists; i++ {
		fz := -1.0 + 2.0*float64(i)/float64(nJoists-1)
		jz := fz * (hd - 0.14)
		g.timber.addBox(-hw+0.02, staddleH+0.04, jz-0.065, hw-0.02, floorY, jz+0.065)
	}
	// Floor deck slab.
	g.timber.addBox(-hw, floorY-0.05, -hd, hw, floorY+0.02, hd)

	// 3. Timber-framed granary walls with horizontal lapped weatherboards.
	wallT := 0.14
	postW := 0.17
	// Corner posts.
	for _, sx := range []float64{-hw + postW*0.5, hw - postW*0.5} {
		for _, sz := range []float64{-hd + postW*0.5, hd - postW*0.5} {
			g.timber.addBox(sx-postW*0.5, floorY, sz-postW*0.5, sx+postW*0.5, eaveY, sz+postW*0.5)
		}
	}
	// Intermediate side studs and diagonal knee braces.
	for _, sideX := range []float64{-hw + postW*0.48, hw - postW*0.48} {
		for iz := 1; iz < rowsZ-1; iz++ {
			fz := -1.0 + 2.0*float64(iz)/float64(rowsZ-1)
			sz := fz * (hd - insetZ)
			g.timber.addBox(sideX-0.07, floorY, sz-0.07, sideX+0.07, eaveY, sz+0.07)
		}
		// Top wall plate along Z.
		g.timber.addBox(sideX-0.09, eaveY-0.14, -hd-0.04, sideX+0.09, eaveY+0.04, hd+0.04)
		// Corner knee braces.
		g.timber.addBeam(mgrnyVec3(sideX, eaveY-0.65, -hd+0.12), mgrnyVec3(sideX, eaveY-0.08, -hd+0.70), 0.10, 0.10)
		g.timber.addBeam(mgrnyVec3(sideX, eaveY-0.65, hd-0.12), mgrnyVec3(sideX, eaveY-0.08, hd-0.70), 0.10, 0.10)
	}
	// Front and back top wall plates.
	for _, endZ := range []float64{-hd + 0.08, hd - 0.08} {
		g.timber.addBox(-hw-0.04, eaveY-0.14, endZ-0.09, hw+0.04, eaveY+0.04, endZ+0.09)
	}

	// Dark interior backing core (recessed slightly inside walls).
	g.interior.addBox(-hw+wallT, floorY+0.02, -hd+wallT, hw-wallT, eaveY-0.02, hd-wallT)

	// Overlapping horizontal weatherboard siding courses.
	wallH := eaveY - floorY
	nCourses := int(math.Max(7, math.Round(wallH/0.22)))
	courseH := wallH / float64(nCourses)
	doorW := math.Min(1.48, w*0.34)
	doorH := math.Min(wallH-0.28, 1.92)
	for i := 0; i < nCourses; i++ {
		y0 := floorY + float64(i)*courseH
		y1 := y0 + courseH + 0.022
		if y1 > eaveY {
			y1 = eaveY
		}
		flare := 0.018 * float64(i%2) // subtle clapboard relief
		// Back (-Z) full width.
		g.siding.addBox(-hw+0.04, y0, -hd-flare, hw-0.04, y1, -hd+wallT)
		// Left (-X) and Right (+X) full depth.
		g.siding.addBox(-hw-flare, y0, -hd+0.04, -hw+wallT, y1, hd-0.04)
		g.siding.addBox(hw-wallT, y0, -hd+0.04, hw+flare, y1, hd-0.04)
		// Front (+Z) split around doorway when below door top.
		if y0 < floorY+doorH {
			g.siding.addBox(-hw+0.04, y0, hd-wallT, -doorW*0.5, y1, hd+flare)
			g.siding.addBox(doorW*0.5, y0, hd-wallT, hw-0.04, y1, hd+flare)
		} else {
			g.siding.addBox(-hw+0.04, y0, hd-wallT, hw-0.04, y1, hd+flare)
		}
	}

	// Small louvered ventilation windows on left and right walls.
	ventY0 := floorY + wallH*0.54
	ventY1 := floorY + wallH*0.80
	for _, signX := range []float64{-1, 1} {
		vx := signX * (hw + 0.015)
		g.timber.addBox(vx-0.03, ventY0-0.05, -0.45, vx+0.03, ventY0, 0.45)
		g.timber.addBox(vx-0.03, ventY1, -0.45, vx+0.03, ventY1+0.05, 0.45)
		g.timber.addBox(vx-0.03, ventY0, -0.45, vx+0.03, ventY1, -0.39)
		g.timber.addBox(vx-0.03, ventY0, 0.39, vx+0.03, ventY1, 0.45)
		for k := 0; k < 4; k++ {
			ly := ventY0 + 0.06 + float64(k)*(ventY1-ventY0-0.12)/3.0
			g.interior.addBox(vx-0.025, ly-0.02, -0.39, vx+0.025, ly+0.02, 0.39)
		}
	}

	// 4. Double iron-hinged front granary doors (+Z face).
	doorZ := hd + 0.015
	// Outer timber door surround.
	g.timber.addBox(-doorW*0.5-0.09, floorY, doorZ-0.06, -doorW*0.5, floorY+doorH+0.09, doorZ+0.05)
	g.timber.addBox(doorW*0.5, floorY, doorZ-0.06, doorW*0.5+0.09, floorY+doorH+0.09, doorZ+0.05)
	g.timber.addBox(-doorW*0.5-0.12, floorY+doorH, doorZ-0.06, doorW*0.5+0.12, floorY+doorH+0.11, doorZ+0.06)

	// Left and right door leaves with vertical plank seams & Z-braces.
	leafW := doorW*0.5 - 0.012
	for _, side := range []float64{-1, 1} {
		x0 := side * 0.012
		x1 := side * (0.012 + leafW)
		if x1 < x0 {
			x0, x1 = x1, x0
		}
		g.timber.addBox(x0, floorY+0.02, doorZ-0.03, x1, floorY+doorH-0.01, doorZ+0.025)
		// Horizontal ledges on door leaf.
		g.siding.addBox(x0+0.02, floorY+doorH*0.18, doorZ+0.02, x1-0.02, floorY+doorH*0.24, doorZ+0.045)
		g.siding.addBox(x0+0.02, floorY+doorH*0.76, doorZ+0.02, x1-0.02, floorY+doorH*0.82, doorZ+0.045)
		// Forged iron strap hinges (upper & lower).
		hingeOuter := side * (doorW*0.5 - 0.02)
		hingeInner := side * (doorW*0.5 - leafW*0.72)
		mgrnyAddStrapHinge(g, hingeOuter, hingeInner, floorY+doorH*0.21, doorZ+0.042)
		mgrnyAddStrapHinge(g, hingeOuter, hingeInner, floorY+doorH*0.79, doorZ+0.042)
	}
	// Central forged iron latch bar & ring handles.
	g.iron.addBox(-0.14, floorY+doorH*0.48, doorZ+0.03, 0.14, floorY+doorH*0.52, doorZ+0.065)
	g.iron.addCylinderY(-0.08, doorZ+0.065, floorY+doorH*0.44, floorY+doorH*0.49, 0.028, 0.028, 8, true, true)
	g.iron.addCylinderY(0.08, doorZ+0.065, floorY+doorH*0.44, floorY+doorH*0.49, 0.028, 0.028, 8, true, true)

	// 5. Steep hipped roof (thatch, tile, or metal).
	overhangX := 0.56
	overhangZ := 0.56
	ridgeHalfZ := math.Max(0.45, hd-hw*0.55)
	mgrnyBuildHipRoof(g, hw+overhangX, hd+overhangZ, eaveY-0.12, ridgeY, ridgeHalfZ, roofStyle)

	// 6. Detachable wooden entry steps leading up to front door.
	stepW := math.Min(1.42, doorW+0.06)
	stepStartZ := hd + 0.18 // small rodent-gap clearance before threshold
	stepEndZ := stepStartZ + 1.12
	nSteps := 4
	// Ground stone pad under steps.
	g.stone.addBox(-stepW*0.5-0.12, 0, stepEndZ-0.25, stepW*0.5+0.12, 0.08, stepEndZ+0.22)
	// Twin angled wooden stringers.
	for _, sx := range []float64{-stepW*0.5 + 0.06, stepW*0.5 - 0.06} {
		g.timber.addBeam(mgrnyVec3(sx, 0.08, stepEndZ), mgrnyVec3(sx, floorY-0.06, stepStartZ), 0.08, 0.16)
		// Handrail posts and sloped handrail.
		g.timber.addBox(sx-0.04, 0.08, stepEndZ-0.04, sx+0.04, 0.96, stepEndZ+0.04)
		g.timber.addBox(sx-0.04, floorY-0.08, stepStartZ-0.04, sx+0.04, floorY+0.86, stepStartZ+0.04)
		g.timber.addBeam(mgrnyVec3(sx, 0.94, stepEndZ), mgrnyVec3(sx, floorY+0.84, stepStartZ), 0.07, 0.06)
	}
	// Step treads.
	for i := 0; i < nSteps; i++ {
		t := float64(i+1) / float64(nSteps+1)
		ty := t * floorY
		tz := stepEndZ - t*(stepEndZ-stepStartZ)
		g.siding.addBox(-stepW*0.5, ty-0.035, tz-0.13, stepW*0.5, ty+0.015, tz+0.13)
	}

	// 7. Stacked burlap wheat sacks & wooden grain crate.
	if props {
		sackBaseX := -hw*0.58 - rng.rangeFloat(0.0, 0.15)
		sackBaseZ := hd + 0.42
		mgrnyAddGrainSack(g, sackBaseX, 0, sackBaseZ, 0.27, 0.62, rng.rangeFloat(0, math.Pi))
		mgrnyAddGrainSack(g, sackBaseX+0.48, 0, sackBaseZ+0.12, 0.25, 0.56, rng.rangeFloat(0, math.Pi))
		mgrnyAddGrainSack(g, sackBaseX+0.22, 0.48, sackBaseZ+0.05, 0.24, 0.52, rng.rangeFloat(0, math.Pi))

		// Wooden bushel crate on opposite side of steps.
		crateX := hw * 0.62
		crateZ := hd + 0.45
		g.timber.addBox(crateX-0.30, 0, crateZ-0.26, crateX+0.30, 0.52, crateZ+0.26)
		g.siding.addBox(crateX-0.32, 0.08, crateZ-0.28, crateX+0.32, 0.18, crateZ+0.28)
		g.siding.addBox(crateX-0.32, 0.34, crateZ-0.28, crateX+0.32, 0.44, crateZ+0.28)
		mgrnyAddGrainSack(g, crateX+0.44, 0, crateZ-0.06, 0.24, 0.55, rng.rangeFloat(0, math.Pi))
	}
}

// mgrnyAddStaddleStone builds a single carved mushroom-shaped granite staddle stone at (cx, cz).
func mgrnyAddStaddleStone(g *mgrnyGroups, cx, cz, height, jitter float64) {
	plinthH := height * 0.16
	shaftH := height * 0.56
	capH := height - plinthH - shaftH

	// Square stone base plinth.
	pw := 0.26 * jitter
	g.stone.addBox(cx-pw, 0, cz-pw, cx+pw, plinthH, cz+pw)

	// Tapered octagonal stone shaft.
	g.stone.addCylinderY(cx, cz, plinthH, plinthH+shaftH, 0.20*jitter, 0.13*jitter, 8, false, true)

	// Overhanging beveled mushroom cap (rodent guard).
	capBaseY := plinthH + shaftH
	rings := [][2]float64{
		{capBaseY - 0.02, 0.13 * jitter},
		{capBaseY, 0.35 * jitter},
		{capBaseY + capH*0.38, 0.37 * jitter},
		{capBaseY + capH*0.78, 0.29 * jitter},
		{capBaseY + capH, 0.22 * jitter},
		{capBaseY + capH, 0},
	}
	g.stone.addLatheY(cx, cz, rings, 12, 1.0, 1.0)
}

// mgrnyBuildHipRoof constructs a steep hipped roof with eaves and style-appropriate ridge treatment.
func mgrnyBuildHipRoof(g *mgrnyGroups, eaveHX, eaveHZ, eaveY, ridgeY, ridgeHZ float64, roofStyle string) {
	if ridgeHZ >= eaveHZ-0.15 {
		ridgeHZ = eaveHZ - 0.35
	}
	if ridgeHZ < 0.1 {
		ridgeHZ = 0.1
	}

	thick := 0.22
	if roofStyle == "thatch" {
		thick = 0.34
	} else if roofStyle == "metal" {
		thick = 0.10
	}

	// Build main hip roof as 2 stepped outer shells for thatch, or crisp hip planes + soffit.
	layers := 1
	if roofStyle == "thatch" {
		layers = 3
	}
	for l := 0; l < layers; l++ {
		frac := float64(l) / float64(layers)
		yBot := eaveY + frac*(ridgeY-eaveY)*0.55
		yTop := ridgeY
		if l < layers-1 {
			yTop = eaveY + (float64(l+1)/float64(layers))*0.65*(ridgeY-eaveY) + 0.35*(ridgeY-eaveY)
		}
		if layers == 1 {
			yBot = eaveY
			yTop = ridgeY
		}
		tBot := (yBot - eaveY) / math.Max(0.01, ridgeY-eaveY)
		tTop := (yTop - eaveY) / math.Max(0.01, ridgeY-eaveY)
		pad := 0.0
		if roofStyle == "thatch" {
			pad = 0.055 * float64(layers-l)
		}
		bx := eaveHX*(1.0-tBot) + pad
		bz := eaveHZ*(1.0-tBot) + ridgeHZ*tBot + pad
		tx := eaveHX * (1.0 - tTop)
		tz := eaveHZ*(1.0-tTop) + ridgeHZ*tTop
		if tTop > 0.99 {
			tx = 0.04
			tz = ridgeHZ
		}

		// 4 hip slope faces (outer surface).
		bFL := mgrnyVec3(-bx, yBot, bz)
		bFR := mgrnyVec3(bx, yBot, bz)
		bBR := mgrnyVec3(bx, yBot, -bz)
		bBL := mgrnyVec3(-bx, yBot, -bz)
		tFL := mgrnyVec3(-tx, yTop, tz)
		tFR := mgrnyVec3(tx, yTop, tz)
		tBR := mgrnyVec3(tx, yTop, -tz)
		tBL := mgrnyVec3(-tx, yTop, -tz)

		// Front (+Z) hip slope
		g.roof.addQuadAuto(bFL, bFR, tFR, tFL, 0.5, 0.5)
		// Back (-Z) hip slope
		g.roof.addQuadAuto(bBR, bBL, tBL, tBR, 0.5, 0.5)
		// Right (+X) slope
		g.roof.addQuadAuto(bFR, bBR, tBR, tFR, 0.5, 0.5)
		// Left (-X) slope
		g.roof.addQuadAuto(bBL, bFL, tFL, tBL, 0.5, 0.5)
		// Under-eave fascia / soffit ring.
		g.roof.addQuadAuto(bFL, bBL, bBR, bFR, 0.4, 0.4)
	}

	// Ridge cap beam.
	g.roof.addBox(-0.14, ridgeY-0.06, -ridgeHZ-0.08, 0.14, ridgeY+thick*0.42, ridgeHZ+0.08)

	// Style details: thatch ridge spar pegs, tile hip caps, or metal ribs.
	switch roofStyle {
	case "thatch":
		// Woven straw ridge bolster and wooden spar pegs.
		g.rope.addCylinderAxis(mgrnyVec3(0, ridgeY+0.08, -ridgeHZ), mgrnyVec3(0, ridgeY+0.08, ridgeHZ), 0.13, 0.13, 8, true)
		nPegs := int(math.Max(3, math.Round(ridgeHZ*3.0)))
		for i := 0; i < nPegs; i++ {
			fz := -1.0 + 2.0*float64(i)/float64(nPegs-1)
			pz := fz * (ridgeHZ * 0.85)
			g.timber.addBeam(mgrnyVec3(-0.22, ridgeY-0.06, pz), mgrnyVec3(0.22, ridgeY+0.20, pz), 0.04, 0.04)
			g.timber.addBeam(mgrnyVec3(0.22, ridgeY-0.06, pz), mgrnyVec3(-0.22, ridgeY+0.20, pz), 0.04, 0.04)
		}
	case "tile":
		// Hip ridge cap tiles along the 4 hip edges.
		corners := [][2]float64{
			{-eaveHX, eaveHZ}, {eaveHX, eaveHZ}, {eaveHX, -eaveHZ}, {-eaveHX, -eaveHZ},
		}
		ridgeEnds := [][2]float64{
			{0, ridgeHZ}, {0, ridgeHZ}, {0, -ridgeHZ}, {0, -ridgeHZ},
		}
		for i := 0; i < 4; i++ {
			a := mgrnyVec3(corners[i][0], eaveY+0.04, corners[i][1])
			b := mgrnyVec3(ridgeEnds[i][0], ridgeY+0.04, ridgeEnds[i][1])
			g.roof.addBeam(a, b, 0.14, 0.10)
		}
	case "metal":
		// Standing-seam corrugated ribs along left and right slopes.
		nRibs := int(math.Max(5, math.Round(eaveHZ*2.8)))
		for i := 1; i < nRibs; i++ {
			fz := -1.0 + 2.0*float64(i)/float64(nRibs)
			rz := fz * ridgeHZ
			ez := fz * eaveHZ
			g.roof.addBeam(mgrnyVec3(-eaveHX, eaveY+0.03, ez), mgrnyVec3(-0.04, ridgeY+0.03, rz), 0.045, 0.045)
			g.roof.addBeam(mgrnyVec3(eaveHX, eaveY+0.03, ez), mgrnyVec3(0.04, ridgeY+0.03, rz), 0.045, 0.045)
		}
	}

	// Timber soffit fascia under eaves.
	g.timber.addBox(-eaveHX+0.12, eaveY-0.12, -eaveHZ+0.12, eaveHX-0.12, eaveY, eaveHZ-0.12)
}

// ---------------------------------------------------------------------------
// Style 2: Japanese Raised-Floor Takayuka-soko Rice Granary
// ---------------------------------------------------------------------------

func mgrnyBuildTakayuka(g *mgrnyGroups, w, d, h float64, roofStyle string, props bool, rng *mgrnyRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Tall stilts ~30% of height so the granary clearly reads as raised-floor takayuka.
	stiltH := math.Min(1.85, math.Max(1.20, h*0.30))
	floorY := stiltH + 0.18
	eaveY := floorY + math.Max(1.40, (h-floorY)*0.40)
	ridgeY := h

	// Front veranda deck extends +0.85m forward.
	verandaZ := hd + 0.85

	// 1. Tall round timber stilts on river-stone footings + circular rat-guard collars (nezumigaeshi).
	stiltX := []float64{-hw + 0.42, 0, hw - 0.42}
	stiltZ := []float64{-hd + 0.48, 0, hd - 0.48, verandaZ - 0.22}
	stiltR := 0.135
	guardY := stiltH - 0.24
	guardR := 0.36

	for iz, sz := range stiltZ {
		for ix, sx := range stiltX {
			// Skip center stilt on the front veranda row for cleaner ladder approach.
			if iz == len(stiltZ)-1 && ix == 1 {
				continue
			}
			// River-stone footing pad at y=0.
			g.stone.addCylinderY(sx, sz, 0, 0.14, 0.26, 0.22, 10, true, true)
			// Tall round cedar stilt pillar.
			g.timber.addCylinderY(sx, sz, 0.12, stiltH, stiltR*1.06, stiltR, 12, false, true)
			// Iconic circular wooden rat-guard collar (nezumigaeshi).
			rings := [][2]float64{
				{guardY - 0.04, stiltR},
				{guardY - 0.02, guardR},
				{guardY + 0.03, guardR * 0.98},
				{guardY + 0.06, guardR * 0.65},
				{guardY + 0.08, stiltR},
			}
			g.timber.addLatheY(sx, sz, rings, 14, 1.0, 1.0)
		}
	}

	// Horizontal cross tie-beams (nuki) bracing the stilts.
	tieY := stiltH * 0.42
	for _, sz := range stiltZ[:3] {
		g.timber.addBox(-hw+0.30, tieY-0.06, sz-0.05, hw-0.30, tieY+0.06, sz+0.05)
	}
	for _, sx := range []float64{stiltX[0], stiltX[2]} {
		g.timber.addBox(sx-0.05, tieY-0.06, -hd+0.36, sx+0.05, tieY+0.06, verandaZ-0.18)
	}

	// 2. Raised timber floor frame and veranda planks.
	for _, sx := range stiltX {
		g.timber.addBox(sx-0.10, stiltH, -hd-0.12, sx+0.10, floorY-0.04, verandaZ+0.08)
	}
	for _, sz := range stiltZ {
		g.timber.addBox(-hw-0.14, stiltH+0.04, sz-0.09, hw+0.14, floorY-0.02, sz+0.09)
	}
	// Planked floor deck & front veranda.
	nPlanks := int(math.Max(10, math.Round((d+0.95)/0.24)))
	plankD := (verandaZ + hd) / float64(nPlanks)
	for i := 0; i < nPlanks; i++ {
		z0 := -hd + float64(i)*plankD + 0.01
		z1 := -hd + float64(i+1)*plankD - 0.01
		g.siding.addBox(-hw-0.12, floorY-0.04, z0, hw+0.12, floorY+0.02, z1)
	}
	// Veranda corner posts supporting deep front gable overhang.
	for _, sx := range []float64{-hw + 0.42, hw - 0.42} {
		g.timber.addCylinderY(sx, verandaZ-0.22, floorY, eaveY, 0.10, 0.095, 10, false, true)
	}

	// 3. Interlocking azekura-zukuri log-cabin walls with projecting crossed corners.
	wallH := eaveY - floorY
	nLogs := int(math.Max(7, math.Round(wallH/0.20)))
	logH := wallH / float64(nLogs)
	logR := logH * 0.52
	over := 0.24 // projecting notched log tails at corners
	doorW := math.Min(1.16, w*0.28)
	doorH := math.Min(wallH-0.22, 1.48)

	// Dark interior backing.
	g.interior.addBox(-hw+0.14, floorY+0.02, -hd+0.14, hw-0.14, eaveY-0.02, hd-0.14)

	for i := 0; i < nLogs; i++ {
		ly := floorY + (float64(i)+0.5)*logH
		// Left (-X) and right (+X) longitudinal logs.
		g.siding.addCylinderAxis(mgrnyVec3(-hw+0.06, ly, -hd-over), mgrnyVec3(-hw+0.06, ly, hd+over), logR, logR, 6, true)
		g.siding.addCylinderAxis(mgrnyVec3(hw-0.06, ly, -hd-over), mgrnyVec3(hw-0.06, ly, hd+over), logR, logR, 6, true)

		// Half-step offset for transverse logs (true interlocking log joinery).
		ty := ly + logH*0.5
		if ty > eaveY-logR*0.4 {
			continue
		}
		// Back (-Z) log.
		g.siding.addCylinderAxis(mgrnyVec3(-hw-over, ty, -hd+0.06), mgrnyVec3(hw+over, ty, -hd+0.06), logR, logR, 6, true)
		// Front (+Z) log split around doorway.
		if ty-logR < floorY+doorH {
			g.siding.addCylinderAxis(mgrnyVec3(-hw-over, ty, hd-0.06), mgrnyVec3(-doorW*0.5, ty, hd-0.06), logR, logR, 6, true)
			g.siding.addCylinderAxis(mgrnyVec3(doorW*0.5, ty, hd-0.06), mgrnyVec3(hw+over, ty, hd-0.06), logR, logR, 6, true)
		} else {
			g.siding.addCylinderAxis(mgrnyVec3(-hw-over, ty, hd-0.06), mgrnyVec3(hw+over, ty, hd-0.06), logR, logR, 6, true)
		}
	}

	// Front doorway frame, timber plank door & forged iron ring handle.
	doorZ := hd - 0.02
	g.timber.addBox(-doorW*0.5-0.09, floorY, doorZ-0.08, -doorW*0.5, floorY+doorH+0.09, doorZ+0.08)
	g.timber.addBox(doorW*0.5, floorY, doorZ-0.08, doorW*0.5+0.09, floorY+doorH+0.09, doorZ+0.08)
	g.timber.addBox(-doorW*0.5-0.12, floorY+doorH, doorZ-0.09, doorW*0.5+0.12, floorY+doorH+0.11, doorZ+0.09)
	g.timber.addBox(-doorW*0.5+0.02, floorY+0.02, doorZ-0.04, doorW*0.5-0.02, floorY+doorH-0.01, doorZ+0.02)
	g.iron.addBox(doorW*0.24, floorY+doorH*0.44, doorZ+0.02, doorW*0.36, floorY+doorH*0.56, doorZ+0.05)
	g.iron.addCylinderY(doorW*0.30, doorZ+0.055, floorY+doorH*0.46, floorY+doorH*0.54, 0.032, 0.032, 8, true, true)

	// 4. Deeply overhanging gabled thatch roof (kirizuma-zukuri) with chigi & katsuogi.
	roofHalfX := hw + 0.92
	roofBackZ := -hd - 0.85
	roofFrontZ := verandaZ + 0.55
	mgrnyBuildGableRoof(g, roofHalfX, roofBackZ, roofFrontZ, eaveY-0.16, ridgeY, roofStyle, true)

	// Gable-end timber infill triangles at front (+hd) and back (-hd).
	for _, gz := range []float64{-hd + 0.06, hd - 0.06} {
		// Vertical gable boards.
		nBoards := 7
		for i := 0; i < nBoards; i++ {
			t0 := -1.0 + 2.0*float64(i)/float64(nBoards)
			t1 := -1.0 + 2.0*float64(i+1)/float64(nBoards)
			xm := 0.5 * (t0 + t1) * (hw - 0.10)
			peakFrac := 1.0 - math.Abs(xm)/roofHalfX
			if peakFrac < 0.05 {
				continue
			}
			yTop := eaveY + peakFrac*(ridgeY-eaveY) - 0.08
			x0 := t0 * (hw - 0.10)
			x1 := t1 * (hw - 0.10)
			g.siding.addBox(x0+0.01, eaveY-0.04, gz-0.05, x1-0.01, yTop, gz+0.05)
		}
	}

	// Ornamental crossed gable finials (chigi) and horizontal ridge logs (katsuogi).
	for _, endZ := range []float64{roofBackZ + 0.25, roofFrontZ - 0.25} {
		g.timber.addBeam(mgrnyVec3(-0.78, ridgeY-0.78, endZ), mgrnyVec3(0.46, ridgeY+0.52, endZ), 0.10, 0.09)
		g.timber.addBeam(mgrnyVec3(0.78, ridgeY-0.78, endZ), mgrnyVec3(-0.46, ridgeY+0.52, endZ), 0.10, 0.09)
	}
	nKatsuogi := 5
	for i := 0; i < nKatsuogi; i++ {
		frac := float64(i+1) / float64(nKatsuogi+1)
		kz := roofBackZ + 0.45 + frac*(roofFrontZ-roofBackZ-0.90)
		g.timber.addCylinderAxis(mgrnyVec3(-0.48, ridgeY+0.16, kz), mgrnyVec3(0.48, ridgeY+0.16, kz), 0.09, 0.09, 8, true)
		g.rope.addBox(-0.14, ridgeY+0.04, kz-0.04, 0.14, ridgeY+0.27, kz+0.04)
	}

	// 5. Traditional notched log ladder leaning up to the front veranda.
	ladBotZ := verandaZ + 1.05
	ladTopZ := verandaZ - 0.06
	g.stone.addCylinderY(0, ladBotZ, 0, 0.09, 0.34, 0.30, 10, true, true)
	// Main broad notched cedar trunk.
	g.timber.addBeam(mgrnyVec3(0, 0.08, ladBotZ), mgrnyVec3(0, floorY+0.06, ladTopZ), 0.38, 0.16)
	nNotches := 6
	for i := 0; i < nNotches; i++ {
		t := float64(i+1) / float64(nNotches+1)
		ny := 0.08 + t*(floorY-0.02)
		nz := ladBotZ + t*(ladTopZ-ladBotZ)
		g.siding.addBox(-0.21, ny-0.03, nz-0.08, 0.21, ny+0.02, nz+0.10)
	}

	// 6. Woven straw rice bales (komedawara) on veranda and beside ladder.
	if props {
		// On raised veranda beside doorway.
		mgrnyAddRiceBale(g, -hw*0.54, floorY+0.20, hd+0.36, 0.78, 0.20, 0.08)
		mgrnyAddRiceBale(g, -hw*0.54, floorY+0.20, hd+0.72, 0.76, 0.20, -0.05)
		mgrnyAddRiceBale(g, -hw*0.54, floorY+0.54, hd+0.54, 0.76, 0.19, 0.04)

		// Ground stack on wooden pallet beside ladder.
		px := hw * 0.56
		pz := verandaZ + 0.45
		g.timber.addBox(px-0.55, 0, pz-0.46, px+0.55, 0.08, pz+0.46)
		mgrnyAddRiceBale(g, px, 0.28, pz-0.22, 0.80, 0.20, rng.rangeFloat(-0.08, 0.08))
		mgrnyAddRiceBale(g, px, 0.28, pz+0.20, 0.80, 0.20, rng.rangeFloat(-0.08, 0.08))
		mgrnyAddRiceBale(g, px, 0.62, pz, 0.78, 0.19, rng.rangeFloat(-0.08, 0.08))
	}
}

// ---------------------------------------------------------------------------
// Style 3: Rustic American Farm Slatted-Crib Tapered Corncrib
// ---------------------------------------------------------------------------

func mgrnyBuildCorncrib(g *mgrnyGroups, w, d, h float64, roofStyle string, props bool, rng *mgrnyRNG) {
	hwBot := w * 0.5
	hwTop := hwBot * 1.16 // iconic outward-flaring tapered crib walls
	hd := d * 0.5

	pierH := 0.42
	floorY := pierH + 0.16
	eaveY := floorY + math.Max(1.85, (h-floorY)*0.62)
	ridgeY := h

	// 1. Fieldstone pier footings and heavy timber floor skids.
	pierZ := []float64{-hd + 0.32, 0, hd - 0.32}
	for _, pz := range pierZ {
		for _, sx := range []float64{-hwBot + 0.24, hwBot - 0.24} {
			g.stone.addBox(sx-0.22, 0, pz-0.22, sx+0.22, pierH*0.55, pz+0.22)
			g.stone.addBox(sx-0.18, pierH*0.55, pz-0.18, sx+0.18, pierH, pz+0.18)
		}
		// Transverse floor joist.
		g.timber.addBox(-hwBot, pierH+0.02, pz-0.08, hwBot, floorY, pz+0.08)
	}
	// Longitudinal skids.
	for _, sx := range []float64{-hwBot + 0.24, 0, hwBot - 0.24} {
		g.timber.addBox(sx-0.08, pierH, -hd, sx+0.08, floorY-0.02, hd)
	}
	// Crib floor deck.
	g.timber.addBox(-hwBot-0.04, floorY-0.04, -hd-0.04, hwBot+0.04, floorY+0.02, hd+0.04)

	// 2. Tapered timber frame posts (flaring outward from hwBot to hwTop).
	postZs := []float64{-hd + 0.09, -hd * 0.33, hd * 0.33, hd - 0.09}
	for _, pz := range postZs {
		g.timber.addBeam(mgrnyVec3(-hwBot+0.07, floorY, pz), mgrnyVec3(-hwTop+0.07, eaveY, pz), 0.13, 0.13)
		g.timber.addBeam(mgrnyVec3(hwBot-0.07, floorY, pz), mgrnyVec3(hwTop-0.07, eaveY, pz), 0.13, 0.13)
	}
	// Top wall plates along flared eaves.
	g.timber.addBox(-hwTop, eaveY-0.12, -hd-0.06, -hwTop+0.14, eaveY+0.02, hd+0.06)
	g.timber.addBox(hwTop-0.14, eaveY-0.12, -hd-0.06, hwTop, eaveY+0.02, hd+0.06)
	// End cross-ties at eaves.
	g.timber.addBox(-hwTop, eaveY-0.12, -hd-0.04, hwTop, eaveY+0.02, -hd+0.12)
	g.timber.addBox(-hwTop, eaveY-0.12, hd-0.12, hwTop, eaveY+0.02, hd+0.04)

	// 3. Golden corn fill mound & visible corn ears inside the vented crib!
	cornTopY := floorY + (eaveY-floorY)*0.78
	// Tapered interior golden corn pile recessed slightly behind slats.
	cbFL := mgrnyVec3(-hwBot+0.16, floorY+0.03, hd-0.20)
	cbFR := mgrnyVec3(hwBot-0.16, floorY+0.03, hd-0.20)
	cbBR := mgrnyVec3(hwBot-0.16, floorY+0.03, -hd+0.20)
	cbBL := mgrnyVec3(-hwBot+0.16, floorY+0.03, -hd+0.20)
	cornFrac := (cornTopY - floorY) / (eaveY - floorY)
	hwCorn := hwBot + (hwTop-hwBot)*cornFrac - 0.16
	ctFL := mgrnyVec3(-hwCorn, cornTopY, hd-0.22)
	ctFR := mgrnyVec3(hwCorn, cornTopY, hd-0.22)
	ctBR := mgrnyVec3(hwCorn, cornTopY, -hd+0.22)
	ctBL := mgrnyVec3(-hwCorn, cornTopY, -hd+0.22)
	g.corn.addQuadAuto(cbFL, cbFR, ctFR, ctFL, 1.0, 1.0)
	g.corn.addQuadAuto(cbBR, cbBL, ctBL, ctBR, 1.0, 1.0)
	g.corn.addQuadAuto(cbFR, cbBR, ctBR, ctFR, 1.0, 1.0)
	g.corn.addQuadAuto(cbBL, cbFL, ctFL, ctBL, 1.0, 1.0)
	g.corn.addQuadAuto(ctFL, ctFR, ctBR, ctBL, 1.0, 1.0)

	// Individual golden corn cobs pressed along both slatted sides so they peek through the vents.
	nCobRows := 6
	nCobCols := int(math.Max(6, math.Round(d*1.6)))
	for r := 0; r < nCobRows; r++ {
		tf := (float64(r) + 0.5) / float64(nCobRows)
		cy := floorY + 0.18 + tf*(cornTopY-floorY-0.26)
		hwAtY := hwBot + (hwTop-hwBot)*((cy-floorY)/(eaveY-floorY)) - 0.14
		for c := 0; c < nCobCols; c++ {
			cz := -hd + 0.36 + (float64(c)+0.5)*(d-0.72)/float64(nCobCols)
			for _, side := range []float64{-1, 1} {
				tilt := rng.rangeFloat(-0.07, 0.07)
				a := mgrnyVec3(side*hwAtY, cy+tilt, cz-0.11)
				b := mgrnyVec3(side*hwAtY, cy-tilt, cz+0.11)
				mgrnyAddCornEar(g, a, b, 0.042, 0.032)
			}
		}
	}

	// 4. Horizontal vented wooden slats on left, right, back, and front walls.
	wallH := eaveY - floorY
	nSlats := int(math.Max(12, math.Round(wallH/0.165)))
	slatPitch := wallH / float64(nSlats)
	slatH := slatPitch * 0.62 // ~38% open vent gap between slats!
	doorW := math.Min(1.06, w*0.36)
	doorH := math.Min(wallH-0.20, 1.82)

	for i := 0; i < nSlats; i++ {
		y0 := floorY + float64(i)*slatPitch + 0.02
		y1 := y0 + slatH
		if y1 > eaveY-0.02 {
			y1 = eaveY - 0.02
		}
		t0 := (y0 - floorY) / wallH
		t1 := (y1 - floorY) / wallH
		xBot := hwBot + (hwTop-hwBot)*t0
		xTop := hwBot + (hwTop-hwBot)*t1
		xm := 0.5 * (xBot + xTop)
		ym := 0.5 * (y0 + y1)

		// Left (-X) and right (+X) tapered horizontal slats.
		g.siding.addBox(-xm-0.035, y0, -hd+0.02, -xm+0.02, y1, hd-0.02)
		g.siding.addBox(xm-0.02, y0, -hd+0.02, xm+0.035, y1, hd-0.02)

		// Back (-Z) horizontal slats.
		g.siding.addBox(-xm+0.02, y0, -hd-0.02, xm-0.02, y1, -hd+0.04)

		// Front (+Z) horizontal slats split around entry door.
		if ym < floorY+doorH {
			g.siding.addBox(-xm+0.02, y0, hd-0.04, -doorW*0.5, y1, hd+0.02)
			g.siding.addBox(doorW*0.5, y0, hd-0.04, xm-0.02, y1, hd+0.02)
		} else {
			g.siding.addBox(-xm+0.02, y0, hd-0.04, xm-0.02, y1, hd+0.02)
		}
	}

	// Front slatted access door (+Z) with iron strap hinges.
	doorZ := hd + 0.02
	g.timber.addBox(-doorW*0.5-0.07, floorY, doorZ-0.05, -doorW*0.5, floorY+doorH+0.07, doorZ+0.05)
	g.timber.addBox(doorW*0.5, floorY, doorZ-0.05, doorW*0.5+0.07, floorY+doorH+0.07, doorZ+0.05)
	g.timber.addBox(-doorW*0.5-0.09, floorY+doorH, doorZ-0.05, doorW*0.5+0.09, floorY+doorH+0.08, doorZ+0.05)
	g.timber.addBox(-doorW*0.5+0.02, floorY+0.02, doorZ-0.02, doorW*0.5-0.02, floorY+doorH-0.01, doorZ+0.025)
	mgrnyAddStrapHinge(g, -doorW*0.5+0.02, -doorW*0.5+0.44, floorY+doorH*0.24, doorZ+0.03)
	mgrnyAddStrapHinge(g, -doorW*0.5+0.02, -doorW*0.5+0.44, floorY+doorH*0.76, doorZ+0.03)
	g.iron.addBox(doorW*0.28, floorY+doorH*0.48, doorZ+0.025, doorW*0.44, floorY+doorH*0.52, doorZ+0.06)

	// 5. Side unloading chute door on lower +X wall.
	chuteZ := hd * 0.25
	chuteW := 0.86
	chuteY0 := floorY + 0.06
	chuteY1 := floorY + 0.72
	cxBase := hwBot + 0.05
	// Angled wooden chute trough & hinged flap.
	g.timber.addBox(cxBase-0.06, chuteY0-0.04, chuteZ-chuteW*0.5-0.05, cxBase+0.44, chuteY0+0.04, chuteZ+chuteW*0.5+0.05)
	g.siding.addBox(cxBase-0.04, chuteY0, chuteZ-chuteW*0.5-0.04, cxBase+0.42, chuteY0+0.26, chuteZ-chuteW*0.5+0.02)
	g.siding.addBox(cxBase-0.04, chuteY0, chuteZ+chuteW*0.5-0.02, cxBase+0.42, chuteY0+0.26, chuteZ+chuteW*0.5+0.04)
	g.timber.addBeam(mgrnyVec3(cxBase+0.04, chuteY1, chuteZ), mgrnyVec3(cxBase+0.36, chuteY0+0.24, chuteZ), chuteW*0.92, 0.06)
	// Iron chute hinges.
	g.iron.addBox(cxBase, chuteY1-0.04, chuteZ-0.28, cxBase+0.12, chuteY1+0.04, chuteZ-0.22)
	g.iron.addBox(cxBase, chuteY1-0.04, chuteZ+0.22, cxBase+0.12, chuteY1+0.04, chuteZ+0.28)
	// Spilled golden corn ears resting inside the chute trough.
	for i := 0; i < 6; i++ {
		ez := chuteZ + rng.rangeFloat(-0.30, 0.30)
		ex := cxBase + 0.12 + rng.rangeFloat(0.0, 0.22)
		mgrnyAddCornEar(g, mgrnyVec3(ex-0.08, chuteY0+0.08, ez-0.06), mgrnyVec3(ex+0.08, chuteY0+0.10, ez+0.06), 0.040, 0.030)
	}

	// 6. Gable-end infill & upper corn-loading hatch door (+Z gable).
	roofHalfX := hwTop + 0.44
	for _, gz := range []float64{-hd + 0.03, hd - 0.03} {
		nBoards := 7
		for i := 0; i < nBoards; i++ {
			t0 := -1.0 + 2.0*float64(i)/float64(nBoards)
			t1 := -1.0 + 2.0*float64(i+1)/float64(nBoards)
			xm := 0.5 * (t0 + t1) * (hwTop - 0.04)
			peakFrac := 1.0 - math.Abs(xm)/roofHalfX
			if peakFrac < 0.04 {
				continue
			}
			yTop := eaveY + peakFrac*(ridgeY-eaveY) - 0.05
			g.siding.addBox(t0*(hwTop-0.04)+0.01, eaveY-0.02, gz-0.04, t1*(hwTop-0.04)-0.01, yTop, gz+0.04)
		}
	}
	// Upper loading hatch in front gable.
	hatchY0 := eaveY + (ridgeY-eaveY)*0.18
	hatchY1 := eaveY + (ridgeY-eaveY)*0.62
	if hatchY1-hatchY0 > 0.35 {
		g.timber.addBox(-0.36, hatchY0, hd+0.01, 0.36, hatchY1, hd+0.07)
		mgrnyAddStrapHinge(g, -0.35, -0.08, hatchY0+0.10, hd+0.075)
		mgrnyAddStrapHinge(g, -0.35, -0.08, hatchY1-0.10, hd+0.075)
	}

	// 7. Corrugated gable roof.
	mgrnyBuildGableRoof(g, roofHalfX, -hd-0.46, hd+0.46, eaveY-0.06, ridgeY, roofStyle, false)

	// 8. Props: wooden bushel basket overflowing with corn ears & feed sacks.
	if props {
		bx := hwBot + 0.58
		bz := chuteZ
		// Wooden bushel crate under the side chute.
		g.timber.addBox(bx-0.30, 0, bz-0.30, bx+0.30, 0.44, bz+0.30)
		g.siding.addBox(bx-0.32, 0.07, bz-0.32, bx+0.32, 0.16, bz+0.32)
		g.siding.addBox(bx-0.32, 0.28, bz-0.32, bx+0.32, 0.37, bz+0.32)
		// Mound of golden corn ears on top of the crate.
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4.0
			cx := bx + 0.11*math.Cos(ang)
			cz := bz + 0.11*math.Sin(ang)
			a := mgrnyVec3(cx-0.10*math.Sin(ang), 0.44+rng.rangeFloat(0.0, 0.08), cz+0.10*math.Cos(ang))
			b := mgrnyVec3(cx+0.10*math.Sin(ang), 0.48+rng.rangeFloat(0.0, 0.08), cz-0.10*math.Cos(ang))
			mgrnyAddCornEar(g, a, b, 0.042, 0.032)
		}

		// Two burlap grain sacks near the front entry.
		mgrnyAddGrainSack(g, -hwBot*0.62, 0, hd+0.42, 0.24, 0.54, rng.rangeFloat(0, math.Pi))
		mgrnyAddGrainSack(g, -hwBot*0.62+0.42, 0, hd+0.52, 0.22, 0.48, rng.rangeFloat(0, math.Pi))
	}
}

// mgrnyBuildGableRoof constructs a pitched gable roof with thick thatch, tiles, or corrugated metal ribs.
func mgrnyBuildGableRoof(g *mgrnyGroups, halfX, zBack, zFront, eaveY, ridgeY float64, roofStyle string, deepThatch bool) {
	thick := 0.14
	if roofStyle == "thatch" {
		thick = 0.28
		if deepThatch {
			thick = 0.34
		}
	} else if roofStyle == "metal" {
		thick = 0.08
	}

	slopeLen := math.Hypot(halfX, ridgeY-eaveY)
	slopeCos := halfX / math.Max(1e-5, slopeLen)
	slopeSin := (ridgeY - eaveY) / math.Max(1e-5, slopeLen)
	// Outward roof normal magnitudes for right (+X) and left (-X) planes.
	nx := slopeSin
	ny := slopeCos

	addSlopeSlab := func(signX, yOff, t float64) {
		pEaveB := mgrnyVec3(signX*halfX, eaveY+yOff, zBack)
		pEaveF := mgrnyVec3(signX*halfX, eaveY+yOff, zFront)
		pRidgeB := mgrnyVec3(0, ridgeY+yOff, zBack)
		pRidgeF := mgrnyVec3(0, ridgeY+yOff, zFront)

		off := mgrnyVec3(signX*nx*t, ny*t, 0)
		oEaveB := mgrnyAdd(pEaveB, off)
		oEaveF := mgrnyAdd(pEaveF, off)
		oRidgeB := mgrnyAdd(pRidgeB, off)
		oRidgeF := mgrnyAdd(pRidgeF, off)

		if signX > 0 {
			// Right (+X) outer face.
			g.roof.addQuadAuto(oEaveF, oEaveB, oRidgeB, oRidgeF, 0.5, 0.5)
			// Underside soffit.
			g.roof.addQuadAuto(pEaveB, pEaveF, pRidgeF, pRidgeB, 0.5, 0.5)
			// Eave fascia edge.
			g.roof.addQuadAuto(pEaveF, pEaveB, oEaveB, oEaveF, 0.5, 0.5)
			// Front gable edge.
			g.roof.addQuadAuto(pEaveF, oEaveF, oRidgeF, pRidgeF, 0.5, 0.5)
			// Back gable edge.
			g.roof.addQuadAuto(pEaveB, pRidgeB, oRidgeB, oEaveB, 0.5, 0.5)
		} else {
			// Left (-X) outer face.
			g.roof.addQuadAuto(oEaveB, oEaveF, oRidgeF, oRidgeB, 0.5, 0.5)
			// Underside soffit.
			g.roof.addQuadAuto(pEaveF, pEaveB, pRidgeB, pRidgeF, 0.5, 0.5)
			// Eave fascia edge.
			g.roof.addQuadAuto(pEaveB, pEaveF, oEaveF, oEaveB, 0.5, 0.5)
			// Front gable edge.
			g.roof.addQuadAuto(pEaveF, pRidgeF, oRidgeF, oEaveF, 0.5, 0.5)
			// Back gable edge.
			g.roof.addQuadAuto(pEaveB, oEaveB, oRidgeB, pRidgeB, 0.5, 0.5)
		}
	}

	addSlopeSlab(-1, 0, thick)
	addSlopeSlab(1, 0, thick)

	// Ridge cap beam.
	g.roof.addBox(-0.15, ridgeY+thick*0.35, zBack-0.04, 0.15, ridgeY+thick*1.12, zFront+0.04)

	// Exposed underside timber rafters.
	depthLen := zFront - zBack
	nRafters := int(math.Max(5, math.Round(depthLen/0.85)))
	for i := 0; i < nRafters; i++ {
		rz := zBack + 0.12 + float64(i)*(depthLen-0.24)/float64(nRafters-1)
		g.timber.addBeam(mgrnyVec3(-halfX+0.06, eaveY-0.06, rz), mgrnyVec3(0, ridgeY-0.06, rz), 0.08, 0.10)
		g.timber.addBeam(mgrnyVec3(halfX-0.06, eaveY-0.06, rz), mgrnyVec3(0, ridgeY-0.06, rz), 0.08, 0.10)
	}

	// Corrugated metal standing-seam ribs or horizontal tile battens.
	switch roofStyle {
	case "metal":
		nRibs := int(math.Max(9, math.Round(depthLen*2.6)))
		for i := 0; i < nRibs; i++ {
			rz := zBack + 0.06 + float64(i)*(depthLen-0.12)/float64(nRibs-1)
			off := mgrnyVec3(nx*(thick+0.018), ny*(thick+0.018), 0)
			g.roof.addBeam(mgrnyAdd(mgrnyVec3(halfX, eaveY, rz), off), mgrnyAdd(mgrnyVec3(0, ridgeY, rz), off), 0.038, 0.036)
			offL := mgrnyVec3(-nx*(thick+0.018), ny*(thick+0.018), 0)
			g.roof.addBeam(mgrnyAdd(mgrnyVec3(-halfX, eaveY, rz), offL), mgrnyAdd(mgrnyVec3(0, ridgeY, rz), offL), 0.038, 0.036)
		}
	case "tile":
		nCourses := 6
		for i := 0; i < nCourses; i++ {
			frac := float64(i) / float64(nCourses)
			cx := halfX * (1.0 - frac)
			cy := eaveY + (ridgeY-eaveY)*frac + thick + 0.02
			g.roof.addBox(cx-0.06, cy-0.03, zBack, cx+0.06, cy+0.03, zFront)
			g.roof.addBox(-cx-0.06, cy-0.03, zBack, -cx+0.06, cy+0.03, zFront)
		}
	case "thatch":
		// Layered thatch eave step courses for rich silhouette.
		for _, frac := range []float64{0.25, 0.55} {
			cx := halfX * (1.0 - frac)
			cy := eaveY + (ridgeY-eaveY)*frac
			g.roof.addBeam(mgrnyVec3(cx+0.06, cy+thick*0.75, zBack), mgrnyVec3(cx+0.06, cy+thick*0.75, zFront), 0.14, 0.10)
			g.roof.addBeam(mgrnyVec3(-cx-0.06, cy+thick*0.75, zBack), mgrnyVec3(-cx-0.06, cy+thick*0.75, zFront), 0.14, 0.10)
		}
	}
}

// ---------------------------------------------------------------------------
// Assembly, grounding, GLB export
// ---------------------------------------------------------------------------

func mgrnyBuildModel(opts mgrnyOptions) (*scenemodel.Built, mgrnyReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgrnyDefaultStyle
	}
	if !mgrnyValidStyle(style) {
		return nil, mgrnyReport{}, fmt.Errorf("gen mesh granary: unknown style %q", opts.Style)
	}

	defW, defD, defH, defRoof := mgrnyDefaultDims(style)
	w := opts.Width
	if w <= 0 {
		w = defW
	}
	d := opts.Depth
	if d <= 0 {
		d = defD
	}
	h := opts.Height
	if h <= 0 {
		h = defH
	}
	scale := opts.Scale
	if scale <= 0 {
		scale = mgrnyDefaultScale
	}
	roof := strings.ToLower(strings.TrimSpace(opts.Roof))
	if roof == "" {
		roof = defRoof
	}
	if !mgrnyValidRoof(roof) {
		return nil, mgrnyReport{}, fmt.Errorf("gen mesh granary: unknown roof %q", opts.Roof)
	}

	rng := mgrnyNewRNG(opts.Seed)
	g := mgrnyNewGroups()

	switch style {
	case "staddle":
		mgrnyBuildStaddle(g, w, d, h, roof, opts.Props, rng)
	case "takayuka":
		mgrnyBuildTakayuka(g, w, d, h, roof, opts.Props, rng)
	case "corncrib":
		mgrnyBuildCorncrib(g, w, d, h, roof, opts.Props, rng)
	}

	pal := mgrnyBuildPalette(style, roof)
	type slot struct {
		mesh *mgrnySubmesh
		mat  scenemodel.Material
	}
	slots := []slot{
		{g.stone, pal.stone},
		{g.timber, pal.timber},
		{g.siding, pal.siding},
		{g.roof, pal.roof},
		{g.iron, pal.iron},
		{g.burlap, pal.burlap},
		{g.corn, pal.corn},
		{g.rope, pal.rope},
		{g.interior, pal.interior},
	}

	// Compute raw minY so we can ground cleanly at y=0 and apply uniform scale.
	rawMinY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.mesh.positions {
			if float64(v.Y) < rawMinY {
				rawMinY = float64(v.Y)
			}
		}
	}
	if math.IsInf(rawMinY, 1) {
		return nil, mgrnyReport{}, errors.New("gen mesh granary: generated empty mesh")
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	sf := float32(scale)
	yShift := float32(rawMinY)

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		for i := range sl.mesh.positions {
			p := sl.mesh.positions[i]
			p.X *= sf
			p.Y = (p.Y - yShift) * sf
			p.Z *= sf
			sl.mesh.positions[i] = p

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

		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
	}

	if totalVerts == 0 {
		return nil, mgrnyReport{}, errors.New("gen mesh granary: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("granary")
	if err := root.AddChild(node); err != nil {
		return nil, mgrnyReport{}, fmt.Errorf("gen mesh granary: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"granary": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "granary",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mgrnyReport{
		Style:     style,
		Roof:      roof,
		Width:     w,
		Depth:     d,
		Height:    h,
		Scale:     scale,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		MinY:      bMin[1],
		MaxY:      bMax[1],
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mgrnyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgranary-*.tmp")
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

func mgrnyWriteGLB(outPath string, opts mgrnyOptions) (mgrnyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrnyReport{}, errors.New("gen mesh granary: output path is required")
	}

	built, rep, err := mgrnyBuildModel(opts)
	if err != nil {
		return mgrnyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrnyReport{}, fmt.Errorf("gen mesh granary: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrnyReport{}, fmt.Errorf("gen mesh granary: mkdir: %w", err)
	}
	if err := mgrnyWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrnyReport{}, fmt.Errorf("gen mesh granary: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
