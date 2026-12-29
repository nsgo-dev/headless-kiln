package meshai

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
	malcDefaultPreset = "bulkhead"
	malcDefaultScale  = 1.0
	malcDefaultOpen   = 0.0
	malcDefaultLocked = false
	malcDefaultHazard = true
	malcDefaultFinish = "titanium"
	malcDefaultSeed   = int64(1)
)

var MeshairlockCommand = &clikit.Command{
	Name:    "meshairlock",
	Summary: "Generate procedural sci-fi bulkhead airlock, iris hatch, decon chamber, vault blast door, submarine hatch, breached airlock, pressurized starship door, wheel-dogged bulkhead, and bunker blast door GLBs",
	Define:  malcDefine,
}

type malcOptions struct {
	preset string
	scale  float64
	open   float64
	locked bool
	hazard bool
	finish string
	seed   int64
}

type malcReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	Open        float64    `json:"open"`
	Locked      bool       `json:"locked"`
	Hazard      bool       `json:"hazard"`
	Finish      string     `json:"finish"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type malcResult struct {
	clikit.Result
	malcReport
}

func malcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    float64
		locked  bool
		hazard  bool
		finish  string
		seed    int64
		asJSON  bool

		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", malcDefaultPreset, "airlock `style`: bulkhead, iris, chamber, vault, submarine, breached, or one of "+strings.Join(malkdPresetNames, ", ")+", the pressurized starship airlock, submarine wheel-dogged bulkhead and bunker blast vault door sized by -width, -depth and -height")
	fs.Float64Var(&scale, "scale", malcDefaultScale, "uniform `scale` multiplier (> 0); "+strings.Join(malkdPresetNames, ", ")+" take -width, -depth and -height")
	fs.Float64Var(&open, "open", malcDefaultOpen, "door leaf opening `fraction` (0.0..1.0)")
	fs.BoolVar(&locked, "locked", malcDefaultLocked, "set red locked status LEDs instead of green open status LEDs")
	fs.BoolVar(&hazard, "hazard", malcDefaultHazard, "include yellow/black caution threshold stripes")
	fs.StringVar(&finish, "finish", malcDefaultFinish, "armor surface `finish`: titanium, white, industrial, olive, or rusted")
	fs.StringVar(&material, "material", malkdDefaultMaterial, "surface `material` preset with "+strings.Join(malkdPresetNames, ", ")+": steel, titanium, naval, weathered, or ceramic; the other styles take -finish")
	fs.Float64Var(&width, "width", malkdDefaultWidth, "overall assembly `width` along X in meters with "+strings.Join(malkdPresetNames, ", ")+" (> 0)")
	fs.Float64Var(&depth, "depth", malkdDefaultDepth, "overall bulkhead frame `depth` along Z in meters with "+strings.Join(malkdPresetNames, ", ")+" (> 0)")
	fs.Float64Var(&height, "height", malkdDefaultHeight, "overall assembly `height` along Y in meters with "+strings.Join(malkdPresetNames, ", ")+" (> 0)")
	fs.BoolVar(&lit, "lit", malkdDefaultLit, "include glowing status indicator, keypad display, and hazard beacon with "+strings.Join(malkdPresetNames, ", "))
	fs.Int64Var(&seed, "seed", malcDefaultSeed, "deterministic PRNG `seed` for conduit, bolt, and breach variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airlock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airlock needs -o <output.glb>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		preset = strings.ToLower(strings.TrimSpace(preset))
		if malkdPresets[preset] != "" {
			return malkdRun(a, set, malkdArgs{preset: preset, material: material, width: width, depth: depth, height: height, open: open, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch preset {
		case "bulkhead", "iris", "chamber", "vault", "submarine", "breached":
		default:
			return clikit.Usagef("-style must be bulkhead, iris, chamber, vault, submarine, breached, or %s, got %q", strings.Join(malkdPresetNames, ", "), preset)
		}
		for _, name := range []string{"material", "width", "depth", "height", "lit"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, strings.Join(malkdPresetNames, ", "))
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "titanium", "white", "industrial", "olive", "rusted":
		default:
			return clikit.Usagef("-finish must be titanium, white, industrial, olive, or rusted, got %q", finish)
		}

		opts := malcOptions{
			preset: preset,
			scale:  scale,
			open:   open,
			locked: locked,
			hazard: hazard,
			finish: finish,
			seed:   seed,
		}

		rep, err := malcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := malcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshairlock"},
			malcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, open=%.2f, locked=%t, hazard=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Open, rep.Locked, rep.Hazard, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// malcRNG is a deterministic SplitMix64 PRNG.
type malcRNG struct {
	state uint64
}

func malcNewRNG(seed int64) *malcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &malcRNG{state: s}
}

func (r *malcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *malcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *malcRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type malcVec2 struct {
	x, y float64
}

type malcVec3 struct {
	x, y, z float64
}

func malcAdd(a, b malcVec3) malcVec3              { return malcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func malcSub(a, b malcVec3) malcVec3              { return malcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func malcScaleVec(a malcVec3, s float64) malcVec3 { return malcVec3{a.x * s, a.y * s, a.z * s} }

func malcDot(a, b malcVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func malcCross(a, b malcVec3) malcVec3 {
	return malcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func malcLen(a malcVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func malcNormalize(a malcVec3) malcVec3 {
	l := malcLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return malcVec3{0, 1, 0}
	}
	return malcVec3{a.x / l, a.y / l, a.z / l}
}

func malcOrthoBasis(axis malcVec3) (malcVec3, malcVec3) {
	u := malcNormalize(axis)
	ref := malcVec3{0, 1, 0}
	if math.Abs(malcDot(u, ref)) > 0.92 {
		ref = malcVec3{1, 0, 0}
	}
	t := malcNormalize(malcCross(ref, u))
	b := malcNormalize(malcCross(u, t))
	return t, b
}

func malcRotY(v malcVec3, angle float64) malcVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return malcVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func malcRotZ(v malcVec3, angle float64) malcVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return malcVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func malcRotX(v malcVec3, angle float64) malcVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return malcVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

// malcSubmesh accumulates indexed triangles with unit normals and UVs.
type malcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *malcSubmesh) addVertex(p, n malcVec3, u, v float64) uint32 {
	n = malcNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *malcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *malcSubmesh) addQuad(a, b, c, d, n malcVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *malcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		malcVec3{cx, cy, cz},
		malcVec3{1, 0, 0},
		malcVec3{0, 1, 0},
		malcVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *malcSubmesh) addOrientedBox(center, right, up, fwd malcVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	nr := malcNormalize(right)
	nu := malcNormalize(up)
	nf := malcNormalize(fwd)
	rx := malcScaleVec(nr, sx*0.5)
	uy := malcScaleVec(nu, sy*0.5)
	fz := malcScaleVec(nf, sz*0.5)

	p := func(sr, su, sf float64) malcVec3 {
		return malcAdd(center, malcAdd(malcScaleVec(rx, sr), malcAdd(malcScaleVec(uy, su), malcScaleVec(fz, sf))))
	}

	// +Z (front)
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), nf, 0, 0, sx, sy)
	// -Z (back)
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), malcScaleVec(nf, -1), 0, 0, sx, sy)
	// +X (right)
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), nr, 0, 0, sz, sy)
	// -X (left)
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), malcScaleVec(nr, -1), 0, 0, sz, sy)
	// +Y (top)
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), nu, 0, 0, sx, sz)
	// -Y (bottom)
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), malcScaleVec(nu, -1), 0, 0, sx, sz)
}

func (m *malcSubmesh) addCylinder(p0, p1 malcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := malcSub(p1, p0)
	length := malcLen(axis)
	if length < 1e-8 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u := malcNormalize(axis)
	t, b := malcOrthoBasis(u)
	dr := r0 - r1
	slope := dr / length

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := malcAdd(malcScaleVec(t, math.Cos(a0)), malcScaleVec(b, math.Sin(a0)))
		d1 := malcAdd(malcScaleVec(t, math.Cos(a1)), malcScaleVec(b, math.Sin(a1)))

		q00 := malcAdd(p0, malcScaleVec(d0, r0))
		q10 := malcAdd(p0, malcScaleVec(d1, r0))
		q11 := malcAdd(p1, malcScaleVec(d1, r1))
		q01 := malcAdd(p1, malcScaleVec(d0, r1))

		n0 := malcNormalize(malcAdd(d0, malcScaleVec(u, slope)))
		n1 := malcNormalize(malcAdd(d1, malcScaleVec(u, slope)))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i00 := m.addVertex(q00, n0, u0, 0)
		i10 := m.addVertex(q10, n1, u1, 0)
		i11 := m.addVertex(q11, n1, u1, length)
		i01 := m.addVertex(q01, n0, u0, length)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}

	if cap0 && r0 > 1e-6 {
		nCap := malcScaleVec(u, -1)
		cIdx := m.addVertex(p0, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			d := malcAdd(malcScaleVec(t, math.Cos(a)), malcScaleVec(b, math.Sin(a)))
			pt := malcAdd(p0, malcScaleVec(d, r0))
			ring[i] = m.addVertex(pt, nCap, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := u
		cIdx := m.addVertex(p1, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			d := malcAdd(malcScaleVec(t, math.Cos(a)), malcScaleVec(b, math.Sin(a)))
			pt := malcAdd(p1, malcScaleVec(d, r1))
			ring[i] = m.addVertex(pt, nCap, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

// addRing builds an extruded hollow ring centered at center along axis with given inner/outer radii and thickness.
func (m *malcSubmesh) addRing(center, axis malcVec3, innerR, outerR, thickness float64, segs int) {
	if segs < 6 || outerR <= innerR || thickness <= 0 {
		return
	}
	u := malcNormalize(axis)
	t, b := malcOrthoBasis(u)
	halfT := thickness * 0.5
	p0 := malcSub(center, malcScaleVec(u, halfT))
	p1 := malcAdd(center, malcScaleVec(u, halfT))
	negU := malcScaleVec(u, -1)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := malcAdd(malcScaleVec(t, math.Cos(a0)), malcScaleVec(b, math.Sin(a0)))
		d1 := malcAdd(malcScaleVec(t, math.Cos(a1)), malcScaleVec(b, math.Sin(a1)))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o00 := malcAdd(p0, malcScaleVec(d0, outerR))
		o10 := malcAdd(p0, malcScaleVec(d1, outerR))
		o11 := malcAdd(p1, malcScaleVec(d1, outerR))
		o01 := malcAdd(p1, malcScaleVec(d0, outerR))

		in00 := malcAdd(p0, malcScaleVec(d0, innerR))
		in10 := malcAdd(p0, malcScaleVec(d1, innerR))
		in11 := malcAdd(p1, malcScaleVec(d1, innerR))
		in01 := malcAdd(p1, malcScaleVec(d0, innerR))

		// Outer cylindrical wall
		io00 := m.addVertex(o00, d0, u0, 0)
		io10 := m.addVertex(o10, d1, u1, 0)
		io11 := m.addVertex(o11, d1, u1, thickness)
		io01 := m.addVertex(o01, d0, u0, thickness)
		m.addTri(io00, io10, io11)
		m.addTri(io00, io11, io01)

		// Inner cylindrical wall (normals point inward)
		ii00 := m.addVertex(in00, malcScaleVec(d0, -1), u0, 0)
		ii10 := m.addVertex(in10, malcScaleVec(d1, -1), u1, 0)
		ii11 := m.addVertex(in11, malcScaleVec(d1, -1), u1, thickness)
		ii01 := m.addVertex(in01, malcScaleVec(d0, -1), u0, thickness)
		m.addTri(ii00, ii11, ii10)
		m.addTri(ii00, ii01, ii11)

		// Front (+u) annulus face
		m.addQuad(in01, o01, o11, in11, u, u0, 0, u1, outerR-innerR)
		// Back (-u) annulus face
		m.addQuad(o00, in00, in10, o10, negU, u0, 0, u1, outerR-innerR)
	}
}

// addPolygonPrism extrudes a CCW 2D polygon in the XY plane from z0 to z1 with optional transform fn.
func (m *malcSubmesh) addPolygonPrism(pts []malcVec2, z0, z1 float64, xform func(malcVec3) malcVec3) {
	n := len(pts)
	if n < 3 || z1 <= z0 {
		return
	}
	xf := func(p malcVec3) malcVec3 {
		if xform == nil {
			return p
		}
		return xform(p)
	}
	xfNormal := func(v malcVec3) malcVec3 {
		if xform == nil {
			return malcNormalize(v)
		}
		o := xform(malcVec3{0, 0, 0})
		t := xform(v)
		return malcNormalize(malcSub(t, o))
	}

	// Compute centroid for fan triangulation (valid for convex and star-shaped polygons).
	var cx, cy float64
	for _, p := range pts {
		cx += p.x
		cy += p.y
	}
	cx /= float64(n)
	cy /= float64(n)

	// Front face (+Z)
	nf := xfNormal(malcVec3{0, 0, 1})
	fc := m.addVertex(xf(malcVec3{cx, cy, z1}), nf, cx, cy)
	frontRing := make([]uint32, n)
	for i, p := range pts {
		frontRing[i] = m.addVertex(xf(malcVec3{p.x, p.y, z1}), nf, p.x, p.y)
	}
	for i := 0; i < n; i++ {
		m.addTri(fc, frontRing[i], frontRing[(i+1)%n])
	}

	// Back face (-Z)
	nb := xfNormal(malcVec3{0, 0, -1})
	bc := m.addVertex(xf(malcVec3{cx, cy, z0}), nb, cx, cy)
	backRing := make([]uint32, n)
	for i, p := range pts {
		backRing[i] = m.addVertex(xf(malcVec3{p.x, p.y, z0}), nb, p.x, p.y)
	}
	for i := 0; i < n; i++ {
		m.addTri(bc, backRing[(i+1)%n], backRing[i])
	}

	// Side faces
	dz := z1 - z0
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		dx := p1.x - p0.x
		dy := p1.y - p0.y
		edgeLen := math.Hypot(dx, dy)
		if edgeLen < 1e-8 {
			continue
		}
		sn := xfNormal(malcVec3{dy, -dx, 0})
		a := xf(malcVec3{p0.x, p0.y, z0})
		b := xf(malcVec3{p1.x, p1.y, z0})
		c := xf(malcVec3{p1.x, p1.y, z1})
		d := xf(malcVec3{p0.x, p0.y, z1})
		m.addQuad(a, b, c, d, sn, 0, 0, edgeLen, dz)
	}
}

// malcMaterials holds all distinct submeshes for the procedural airlock.
type malcMaterials struct {
	hull      *malcSubmesh
	door      *malcSubmesh
	chrome    *malcSubmesh
	gasket    *malcSubmesh
	hazard    *malcSubmesh
	accent    *malcSubmesh
	status    *malcSubmesh
	keypadLED *malcSubmesh
}

func malcNewMaterials() *malcMaterials {
	return &malcMaterials{
		hull:      &malcSubmesh{},
		door:      &malcSubmesh{},
		chrome:    &malcSubmesh{},
		gasket:    &malcSubmesh{},
		hazard:    &malcSubmesh{},
		accent:    &malcSubmesh{},
		status:    &malcSubmesh{},
		keypadLED: &malcSubmesh{},
	}
}

// malcAddHazardSill adds a recessed floor grate threshold and optional alternating yellow/black caution stripes.
func malcAddHazardSill(mats *malcMaterials, cx, yBase, cz, width, depth float64, hazard bool) {
	// Main dark threshold plate
	mats.gasket.addBox(cx, yBase+0.025, cz, width, 0.05, depth)

	// Metal floor grate bars across the passage
	barCount := int(math.Max(6, math.Round(width/0.16)))
	span := width - 0.16
	for i := 0; i < barCount; i++ {
		t := 0.0
		if barCount > 1 {
			t = float64(i)/float64(barCount-1) - 0.5
		}
		bx := cx + t*span
		mats.chrome.addBox(bx, yBase+0.052, cz, 0.032, 0.012, depth*0.66)
	}

	if !hazard {
		return
	}

	// Alternating yellow and black caution stripes on front (+Z) and back (-Z) lip of sill
	stripeW := 0.14
	stripeCount := int(math.Max(4, math.Floor(width/stripeW)))
	actualW := width / float64(stripeCount)
	startX := cx - width*0.5 + actualW*0.5
	for _, zSide := range []float64{cz + depth*0.42, cz - depth*0.42} {
		for i := 0; i < stripeCount; i++ {
			sx := startX + float64(i)*actualW
			if i%2 == 0 {
				mats.hazard.addBox(sx, yBase+0.054, zSide, actualW*0.92, 0.012, depth*0.14)
			} else {
				mats.gasket.addBox(sx, yBase+0.054, zSide, actualW*0.92, 0.012, depth*0.14)
			}
		}
	}
}

// malcAddKeypad mounts a recessed sci-fi keypad lock panel on a jamb face.
func malcAddKeypad(mats *malcMaterials, x, y, z, zSign, tiltZ float64) {
	fwd := malcVec3{0, 0, zSign}
	right := malcVec3{zSign, 0, 0}
	up := malcVec3{0, 1, 0}
	if math.Abs(tiltZ) > 1e-6 {
		right = malcRotZ(right, tiltZ)
		up = malcRotZ(up, tiltZ)
	}

	// Outer metal bezel
	mats.hull.addOrientedBox(malcVec3{x, y, z}, right, up, fwd, 0.24, 0.34, 0.055)
	// Dark inner housing
	front := malcAdd(malcVec3{x, y, z}, malcScaleVec(fwd, 0.025))
	mats.gasket.addOrientedBox(front, right, up, fwd, 0.19, 0.28, 0.025)
	// Upper status LED strip
	ledPos := malcAdd(front, malcAdd(malcScaleVec(up, 0.105), malcScaleVec(fwd, 0.014)))
	mats.status.addOrientedBox(ledPos, right, up, fwd, 0.14, 0.032, 0.012)
	// Illuminated cyan display screen
	scrPos := malcAdd(front, malcAdd(malcScaleVec(up, 0.045), malcScaleVec(fwd, 0.014)))
	mats.keypadLED.addOrientedBox(scrPos, right, up, fwd, 0.14, 0.055, 0.010)
	// 3x3 keypad buttons
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			bx := (float64(col) - 1.0) * 0.042
			by := -0.028 - float64(row)*0.036
			bp := malcAdd(front, malcAdd(malcScaleVec(right, bx), malcAdd(malcScaleVec(up, by), malcScaleVec(fwd, 0.015))))
			mats.chrome.addOrientedBox(bp, right, up, fwd, 0.026, 0.022, 0.012)
		}
	}
}

// malcAddStatusHeader adds a glowing green/red status light bar recessed into the lintel.
func malcAddStatusHeader(mats *malcMaterials, cx, y, z, width, zSign float64) {
	mats.gasket.addBox(cx, y, z, width+0.08, 0.13, 0.07)
	mats.status.addBox(cx, y, z+zSign*0.022, width, 0.075, 0.04)
	// Flanking chrome sensor hoods
	for _, s := range []float64{-1, 1} {
		mats.chrome.addBox(cx+s*(width*0.5+0.07), y, z+zSign*0.015, 0.06, 0.11, 0.065)
	}
}

// malcAddBulkheadFrame builds a beveled octagonal sci-fi bulkhead door frame centered at (0, 0, zCenter).
func malcAddBulkheadFrame(mats *malcMaterials, zCenter, frameW, frameH, frameD, openW, openH float64, rng *malcRNG) {
	halfW := frameW * 0.5
	halfOW := openW * 0.5
	jambW := halfW - halfOW
	headerH := frameH - openH
	bevel := 0.36

	// Left and right main jamb pillars
	for _, s := range []float64{-1, 1} {
		jx := s * (halfOW + jambW*0.5)
		mats.hull.addBox(jx, frameH*0.5, zCenter, jambW, frameH, frameD)
		// Heavy beveled outer armor rib
		mats.hull.addBox(s*(halfW-0.10), frameH*0.5, zCenter, 0.16, frameH-0.30, frameD+0.08)
		// Inner dark gasket lining the vertical door pocket
		mats.gasket.addBox(s*(halfOW+0.022), openH*0.5+0.04, zCenter, 0.05, openH-0.08, frameD*0.72)

		// Diagonal upper corner chamfer blocks (octagonal sci-fi silhouette)
		ang := -s * math.Pi * 0.25
		right := malcRotZ(malcVec3{1, 0, 0}, ang)
		up := malcRotZ(malcVec3{0, 1, 0}, ang)
		fwd := malcVec3{0, 0, 1}
		cornerX := s * (halfOW - bevel*0.32)
		cornerY := openH - bevel*0.32
		mats.hull.addOrientedBox(malcVec3{cornerX, cornerY, zCenter}, right, up, fwd, bevel*1.35, 0.24, frameD*0.92)
		mats.gasket.addOrientedBox(malcVec3{cornerX - s*0.05, cornerY - 0.05, zCenter}, right, up, fwd, bevel*1.15, 0.05, frameD*0.66)

		// Structural bolt rivets along front and back jamb faces
		boltOffset := rng.rangeFloat(-0.015, 0.015)
		for _, zFace := range []float64{-1, 1} {
			bz := zCenter + zFace*(frameD*0.5+0.02)
			for k := 0; k < 5; k++ {
				by := 0.35 + float64(k)*(frameH-0.70)/4.0 + boltOffset
				mats.chrome.addCylinder(
					malcVec3{s * (halfW - 0.14), by, bz - zFace*0.02},
					malcVec3{s * (halfW - 0.14), by, bz + zFace*0.018},
					0.026, 0.022, 8, true, true,
				)
			}
		}

		// Side conduit pipe with deterministic offset
		pipeX := s * (halfW + 0.055)
		pipeZ := zCenter + rng.rangeFloat(-0.08, 0.08)
		mats.chrome.addCylinder(malcVec3{pipeX, 0.18, pipeZ}, malcVec3{pipeX, frameH - 0.22, pipeZ}, 0.032, 0.032, 10, true, true)
		// Conduit mounting clamps
		for _, cy := range []float64{0.55, frameH * 0.5, frameH - 0.55} {
			mats.gasket.addBox(pipeX-s*0.02, cy, pipeZ, 0.075, 0.06, 0.09)
		}
	}

	// Top armored header lintel
	mats.hull.addBox(0, openH+headerH*0.5, zCenter, frameW-0.28, headerH, frameD)
	// Crown armor cap
	mats.hull.addBox(0, frameH-0.08, zCenter, frameW-0.56, 0.16, frameD+0.08)
	// Top inner gasket strip
	mats.gasket.addBox(0, openH-0.02, zCenter, openW-0.20, 0.045, frameD*0.70)
}

// malcAddChevronLeaves adds twin interlocking chevron blast-door leaves with hydraulic piston rams.
func malcAddChevronLeaves(mats *malcMaterials, zCenter, openW, openH, openFrac float64) {
	halfOW := openW * 0.5
	slide := openFrac * (halfOW * 0.86)
	leafThick := 0.16
	z0 := zCenter - leafThick*0.5
	z1 := zCenter + leafThick*0.5
	midY := openH * 0.52
	tongue := 0.19

	// Left leaf polygon (protruding chevron tongue at center)
	leftPts := []malcVec2{
		{-halfOW - 0.08, 0.05},
		{-0.015, 0.05},
		{-0.015, midY - 0.36},
		{tongue, midY},
		{-0.015, midY + 0.36},
		{-0.015, openH - 0.04},
		{-halfOW - 0.08, openH - 0.04},
	}
	leftXF := func(p malcVec3) malcVec3 {
		return malcVec3{p.x - slide, p.y, p.z}
	}
	mats.door.addPolygonPrism(leftPts, z0, z1, leftXF)

	// Right leaf polygon (matching recessed chevron groove)
	rightPts := []malcVec2{
		{0.015, 0.05},
		{halfOW + 0.08, 0.05},
		{halfOW + 0.08, openH - 0.04},
		{0.015, openH - 0.04},
		{0.015, midY + 0.36},
		{tongue + 0.03, midY},
		{0.015, midY - 0.36},
	}
	rightXF := func(p malcVec3) malcVec3 {
		return malcVec3{p.x + slide, p.y, p.z}
	}
	mats.door.addPolygonPrism(rightPts, z0, z1, rightXF)

	// Recessed armor detail plates & rubber seam gaskets on both leaves
	for _, s := range []float64{-1, 1} {
		shift := s * slide
		panelCX := s*(halfOW*0.54) + shift
		for _, zFace := range []float64{-1, 1} {
			pz := zCenter + zFace*(leafThick*0.5+0.018)
			mats.hull.addBox(panelCX, openH*0.74, pz, halfOW*0.56, 0.44, 0.036)
			mats.hull.addBox(panelCX, openH*0.26, pz, halfOW*0.56, 0.44, 0.036)
			// Center locking bar rib
			mats.chrome.addBox(panelCX, midY, pz+zFace*0.006, halfOW*0.48, 0.075, 0.035)
		}

		// Pneumatic hydraulic piston rams (upper and lower)
		anchorX := s * (halfOW + 0.48)
		leafAttachX := s*(halfOW*0.58) + shift
		for _, py := range []float64{openH - 0.30, 0.34} {
			for _, zFace := range []float64{-1, 1} {
				pz := zCenter + zFace*(leafThick*0.5+0.09)
				// Outer hydraulic cylinder barrel
				barrelEndX := anchorX - s*0.36
				mats.hull.addCylinder(
					malcVec3{anchorX, py, pz},
					malcVec3{barrelEndX, py, pz},
					0.052, 0.048, 12, true, true,
				)
				// Inner chrome piston rod connecting barrel to leaf bracket
				mats.chrome.addCylinder(
					malcVec3{barrelEndX, py, pz},
					malcVec3{leafAttachX, py, pz},
					0.026, 0.026, 10, true, true,
				)
				// Mounting bracket on door leaf
				mats.gasket.addBox(leafAttachX, py, pz-zFace*0.035, 0.11, 0.11, 0.08)
			}
		}
	}
}

func malcBuildBulkhead(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	frameW := 3.20
	frameH := 2.90
	frameD := 0.72
	openW := 1.84
	openH := 2.34

	malcAddBulkheadFrame(mats, 0, frameW, frameH, frameD, openW, openH, rng)
	malcAddChevronLeaves(mats, 0, openW, openH, opts.open)
	malcAddHazardSill(mats, 0, 0, 0, openW+0.36, frameD+0.18, opts.hazard)

	// Status header light bar on front and back
	malcAddStatusHeader(mats, 0, openH+0.26, frameD*0.5+0.02, 1.10, 1)
	malcAddStatusHeader(mats, 0, openH+0.26, -frameD*0.5-0.02, 1.10, -1)

	// Recessed side keypad panels on right jamb (front and back)
	keypadX := openW*0.5 + (frameW-openW)*0.25
	malcAddKeypad(mats, keypadX, 1.32, frameD*0.5+0.02, 1, 0)
	malcAddKeypad(mats, -keypadX, 1.32, -frameD*0.5-0.02, -1, 0)

	// Emergency manual release lever on opposite jamb
	for _, zFace := range []float64{-1, 1} {
		lx := -zFace * keypadX
		lz := zFace * (frameD*0.5 + 0.04)
		mats.gasket.addBox(lx, 1.24, lz, 0.16, 0.24, 0.05)
		mats.accent.addCylinder(
			malcVec3{lx, 1.28, lz + zFace*0.02},
			malcVec3{lx, 1.12, lz + zFace*0.09},
			0.018, 0.018, 8, true, true,
		)
		mats.accent.addBox(lx, 1.12, lz+zFace*0.095, 0.12, 0.032, 0.032)
	}
}

func malcBuildIris(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	centerY := 1.62
	innerR := 1.06
	outerR := 1.54
	ringD := 0.72
	center := malcVec3{0, centerY, 0}

	// Grounded structural pedestal plinth supporting the circular docking ring
	mats.hull.addBox(0, 0.26, 0, 2.55, 0.52, ringD+0.16)
	mats.hull.addBox(-1.18, 0.62, 0, 0.42, 0.72, ringD+0.06)
	mats.hull.addBox(1.18, 0.62, 0, 0.42, 0.72, ringD+0.06)

	// Main circular docking bulkhead ring
	mats.hull.addRing(center, malcVec3{0, 0, 1}, innerR, outerR, ringD, 32)
	// Raised beveled collar rings on front and back
	mats.hull.addRing(malcVec3{0, centerY, ringD * 0.42}, malcVec3{0, 0, 1}, innerR+0.06, outerR-0.10, 0.16, 32)
	mats.hull.addRing(malcVec3{0, centerY, -ringD * 0.42}, malcVec3{0, 0, 1}, innerR+0.06, outerR-0.10, 0.16, 32)

	// Inner airtight black rubber O-ring gasket
	mats.gasket.addRing(center, malcVec3{0, 0, 1}, innerR-0.05, innerR+0.02, ringD*0.72, 32)

	// Glowing emissive rim ring around aperture (front & back)
	mats.status.addRing(malcVec3{0, centerY, ringD*0.5 + 0.015}, malcVec3{0, 0, 1}, innerR+0.01, innerR+0.075, 0.035, 32)
	mats.status.addRing(malcVec3{0, centerY, -ringD*0.5 - 0.015}, malcVec3{0, 0, 1}, innerR+0.01, innerR+0.075, 0.035, 32)

	// 8 radial docking clamps & hydraulic actuator pods around outer perimeter
	clampPhase := rng.rangeFloat(-0.04, 0.04)
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0 + clampPhase
		dir := malcVec3{math.Cos(ang), math.Sin(ang), 0}
		tan := malcVec3{-math.Sin(ang), math.Cos(ang), 0}
		pos := malcAdd(center, malcScaleVec(dir, outerR-0.04))
		mats.hull.addOrientedBox(pos, dir, tan, malcVec3{0, 0, 1}, 0.24, 0.22, ringD+0.12)
		// Chrome locking pin
		pinStart := malcAdd(center, malcScaleVec(dir, innerR+0.12))
		pinEnd := malcAdd(center, malcScaleVec(dir, outerR+0.08))
		mats.chrome.addCylinder(pinStart, pinEnd, 0.032, 0.032, 8, true, true)
	}

	// 8 overlapping rotating iris-petal blast blades
	petalCount := 8
	pivotR := innerR + 0.12
	openAngle := opts.open * 1.02 // radians (~58 deg full open)
	for i := 0; i < petalCount; i++ {
		baseAng := float64(i) * (2.0 * math.Pi / float64(petalCount))
		zLayer := (float64(i%2) - 0.5) * 0.048 // slight Z stagger so overlapping petals do not Z-fight
		pivot := malcVec3{pivotR * math.Cos(baseAng), centerY + pivotR*math.Sin(baseAng), zLayer}

		// Blade geometry in local space around pivot at (0,0), extending inward toward aperture center
		bladePts := []malcVec2{
			{-0.14, -0.14},
			{0.18, -0.12},
			{0.12, -innerR * 1.04},
			{-0.22, -innerR * 0.96},
			{-0.30, -innerR * 0.45},
		}
		rotAng := baseAng + math.Pi*0.5 + openAngle
		bladeXF := func(p malcVec3) malcVec3 {
			r := malcRotZ(p, rotAng)
			return malcAdd(pivot, r)
		}
		mats.door.addPolygonPrism(bladePts, -0.022, 0.022, bladeXF)

		// Chrome hinge pin at each petal pivot
		mats.chrome.addCylinder(
			malcVec3{pivot.x, pivot.y, -ringD * 0.36},
			malcVec3{pivot.x, pivot.y, ringD * 0.36},
			0.036, 0.036, 10, true, true,
		)
	}

	// Threshold step plate and hazard stripes at bottom passage
	malcAddHazardSill(mats, 0, 0.0, 0, 1.68, ringD+0.28, opts.hazard)

	// Side keypad console pedestal on the right
	mats.hull.addBox(1.52, 0.96, ringD*0.35, 0.32, 1.38, 0.28)
	malcAddKeypad(mats, 1.52, 1.26, ringD*0.35+0.15, 1, 0)
}

func malcBuildChamber(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	frameW := 3.20
	frameH := 2.95
	frameD := 0.56
	openW := 1.78
	openH := 2.28
	chamberLen := 3.20
	halfL := chamberLen * 0.5

	// Twin end bulkheads: front (+Z) and rear (-Z)
	malcAddBulkheadFrame(mats, halfL, frameW, frameH, frameD, openW, openH, rng)
	malcAddBulkheadFrame(mats, -halfL, frameW, frameH, frameD, openW, openH, rng)

	// Front door follows opts.open; rear airlock door stays sealed until opts.open > 0.75 (interlock realism)
	rearOpen := 0.0
	if opts.open > 0.75 {
		rearOpen = (opts.open - 0.75) * 1.4
		if rearOpen > 1.0 {
			rearOpen = 1.0
		}
	}
	malcAddChevronLeaves(mats, halfL, openW, openH, opts.open)
	malcAddChevronLeaves(mats, -halfL, openW, openH, rearOpen)

	// Exterior status headers and keypads on both ends
	malcAddStatusHeader(mats, 0, openH+0.28, halfL+frameD*0.5+0.02, 1.06, 1)
	malcAddStatusHeader(mats, 0, openH+0.28, -halfL-frameD*0.5-0.02, 1.06, -1)
	kpX := openW*0.5 + (frameW-openW)*0.25
	malcAddKeypad(mats, kpX, 1.30, halfL+frameD*0.5+0.02, 1, 0)
	malcAddKeypad(mats, -kpX, 1.30, -halfL-frameD*0.5-0.02, -1, 0)

	// Thresholds at both entryways
	malcAddHazardSill(mats, 0, 0, halfL, openW+0.34, frameD+0.20, opts.hazard)
	malcAddHazardSill(mats, 0, 0, -halfL, openW+0.34, frameD+0.20, opts.hazard)

	// Pressurization vestibule tunnel body: floor deck, ceiling roof, left & right armored walls
	innerLen := chamberLen - frameD
	mats.hull.addBox(0, 0.07, 0, frameW-0.12, 0.14, innerLen)
	mats.hull.addBox(0, frameH-0.12, 0, frameW-0.28, 0.24, innerLen)

	for _, s := range []float64{-1, 1} {
		wx := s * (frameW*0.5 - 0.14)
		mats.hull.addBox(wx, frameH*0.5, 0, 0.24, frameH-0.20, innerLen)
		// Chamfered upper ceiling-wall gusset
		ang := -s * math.Pi * 0.25
		mats.hull.addOrientedBox(
			malcVec3{s * (frameW*0.5 - 0.34), frameH - 0.34, 0},
			malcRotZ(malcVec3{1, 0, 0}, ang),
			malcRotZ(malcVec3{0, 1, 0}, ang),
			malcVec3{0, 0, 1},
			0.48, 0.18, innerLen,
		)

		// Interior chrome handrail along vestibule wall
		rx := s * (frameW*0.5 - 0.34)
		mats.chrome.addCylinder(malcVec3{rx, 1.04, -innerLen * 0.42}, malcVec3{rx, 1.04, innerLen * 0.42}, 0.022, 0.022, 8, true, true)
		for _, rz := range []float64{-0.85, 0.0, 0.85} {
			mats.chrome.addCylinder(malcVec3{wx - s*0.10, 1.04, rz}, malcVec3{rx, 1.04, rz}, 0.018, 0.018, 8, true, true)
		}
	}

	// Exterior structural hull ribs along the vestibule tunnel
	for _, rz := range []float64{-0.85, 0.0, 0.85} {
		mats.hull.addBox(0, frameH-0.02, rz, frameW-0.16, 0.14, 0.18)
		for _, s := range []float64{-1, 1} {
			mats.hull.addBox(s*(frameW*0.5+0.02), frameH*0.5, rz, 0.14, frameH-0.18, 0.18)
		}
	}

	// Interior floor grating runner
	grateBars := 14
	for i := 0; i < grateBars; i++ {
		gz := -innerLen*0.44 + float64(i)*(innerLen*0.88)/float64(grateBars-1)
		mats.chrome.addBox(0, 0.148, gz, openW-0.10, 0.016, 0.045)
	}

	// Overhead decontamination spray nozzle manifold
	pipeY := frameH - 0.34
	mats.chrome.addCylinder(malcVec3{-0.55, pipeY, -innerLen * 0.44}, malcVec3{-0.55, pipeY, innerLen * 0.44}, 0.032, 0.032, 10, true, true)
	mats.chrome.addCylinder(malcVec3{0.55, pipeY, -innerLen * 0.44}, malcVec3{0.55, pipeY, innerLen * 0.44}, 0.032, 0.032, 10, true, true)
	mats.chrome.addCylinder(malcVec3{-0.55, pipeY, 0}, malcVec3{0.55, pipeY, 0}, 0.028, 0.028, 10, true, true)

	for _, sx := range []float64{-0.55, 0.55} {
		for _, sz := range []float64{-0.62, 0.62} {
			// Conical spray nozzle pointing down and slightly inward
			p0 := malcVec3{sx, pipeY - 0.02, sz}
			p1 := malcVec3{sx * 0.82, pipeY - 0.18, sz}
			mats.chrome.addCylinder(p0, p1, 0.024, 0.052, 10, true, true)
			mats.gasket.addCylinder(p1, malcAdd(p1, malcVec3{0, -0.012, 0}), 0.044, 0.044, 10, true, true)
		}
	}

	// Interior atmospheric pressure gauge panel on left inner wall
	gaugeX := -frameW*0.5 + 0.28
	mats.gasket.addBox(gaugeX, 1.52, 0, 0.06, 0.46, 0.64)
	mats.keypadLED.addBox(gaugeX+0.032, 1.60, 0.14, 0.015, 0.18, 0.24)
	// Twin circular pressure dial bezels
	for _, gz := range []float64{-0.16, -0.02} {
		mats.chrome.addRing(malcVec3{gaugeX + 0.035, 1.44, gz}, malcVec3{1, 0, 0}, 0.048, 0.068, 0.025, 16)
		mats.accent.addBox(gaugeX+0.045, 1.45, gz, 0.010, 0.045, 0.010)
	}
	// Pressurized oxygen/decon cylinders on opposite interior wall
	tankOffset := rng.rangeFloat(-0.08, 0.08)
	for _, tz := range []float64{-0.26 + tankOffset, 0.26 + tankOffset} {
		tx := frameW*0.5 - 0.42
		mats.accent.addCylinder(malcVec3{tx, 0.22, tz}, malcVec3{tx, 1.18, tz}, 0.11, 0.11, 14, true, true)
		mats.chrome.addCylinder(malcVec3{tx, 1.18, tz}, malcVec3{tx, 1.32, tz}, 0.045, 0.032, 10, true, true)
	}
}

func malcBuildVault(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	centerY := 1.68
	openR := 1.12
	wallW := 3.60
	wallH := 3.40
	wallD := 0.84

	// Reinforced bunker bulkhead wall frame with circular doorway cut (composed of arch blocks + ring)
	mats.hull.addBox(-1.42, wallH*0.5, 0, 0.76, wallH, wallD)
	mats.hull.addBox(1.42, wallH*0.5, 0, 0.76, wallH, wallD)
	mats.hull.addBox(0, wallH-0.34, 0, wallW-0.40, 0.68, wallD)
	mats.hull.addBox(0, 0.24, 0, wallW-0.40, 0.48, wallD)

	// Heavy circular armored collar around the circular aperture
	mats.hull.addRing(malcVec3{0, centerY, 0}, malcVec3{0, 0, 1}, openR, openR+0.34, wallD+0.12, 32)
	mats.gasket.addRing(malcVec3{0, centerY, 0}, malcVec3{0, 0, 1}, openR-0.05, openR+0.02, wallD*0.76, 32)

	// Overhead steel rolling track rail extending to the right
	railY := wallH - 0.18
	railZ := wallD*0.5 + 0.28
	mats.chrome.addBox(0.85, railY, railZ, 3.60, 0.14, 0.14)
	mats.hull.addBox(0.85, railY+0.12, railZ-0.12, 3.60, 0.12, 0.34)

	// Massive gear-toothed rolling blast door
	rollX := opts.open * 1.48
	rollAngle := -opts.open*1.25 + rng.rangeFloat(-0.04, 0.04)
	doorZ := wallD*0.5 + 0.24
	doorCenter := malcVec3{rollX, centerY, doorZ}
	doorThick := 0.32
	doorR := openR + 0.14

	// Core circular vault slab
	mats.door.addCylinder(
		malcVec3{rollX, centerY, doorZ - doorThick*0.5},
		malcVec3{rollX, centerY, doorZ + doorThick*0.5},
		doorR, doorR*0.95, 32, true, true,
	)

	// 12 heavy gear teeth around the perimeter of the vault door
	teeth := 12
	for i := 0; i < teeth; i++ {
		ang := rollAngle + float64(i)*(2.0*math.Pi/float64(teeth))
		dir := malcVec3{math.Cos(ang), math.Sin(ang), 0}
		tan := malcVec3{-math.Sin(ang), math.Cos(ang), 0}
		toothPos := malcAdd(doorCenter, malcScaleVec(dir, doorR+0.08))
		mats.door.addOrientedBox(toothPos, dir, tan, malcVec3{0, 0, 1}, 0.22, 0.24, doorThick*0.86)
	}

	// Recessed face ring & central spoked locking wheel
	wheelZ := doorZ + doorThick*0.5 + 0.16
	mats.hull.addRing(malcVec3{rollX, centerY, doorZ + doorThick*0.5 + 0.02}, malcVec3{0, 0, 1}, doorR*0.55, doorR*0.78, 0.07, 24)
	// Locking wheel outer rim (chrome)
	mats.chrome.addRing(malcVec3{rollX, centerY, wheelZ}, malcVec3{0, 0, 1}, 0.44, 0.52, 0.065, 24)
	// Central wheel hub
	mats.chrome.addCylinder(
		malcVec3{rollX, centerY, doorZ + doorThick*0.5},
		malcVec3{rollX, centerY, wheelZ + 0.06},
		0.11, 0.09, 14, true, true,
	)
	// 6 spokes
	for i := 0; i < 6; i++ {
		ang := rollAngle + float64(i)*math.Pi/3.0
		p0 := malcVec3{rollX, centerY, wheelZ}
		p1 := malcVec3{rollX + 0.47*math.Cos(ang), centerY + 0.47*math.Sin(ang), wheelZ}
		mats.chrome.addCylinder(p0, p1, 0.028, 0.024, 8, true, true)
	}

	// Overhead rolling trolley hanger connecting vault door to track rail
	mats.hull.addBox(rollX, (centerY+doorR+railY)*0.5, railZ, 0.34, railY-(centerY+doorR)+0.28, 0.18)
	mats.chrome.addCylinder(malcVec3{rollX - 0.14, railY, railZ - 0.10}, malcVec3{rollX - 0.14, railY, railZ + 0.10}, 0.09, 0.09, 12, true, true)
	mats.chrome.addCylinder(malcVec3{rollX + 0.14, railY, railZ - 0.10}, malcVec3{rollX + 0.14, railY, railZ + 0.10}, 0.09, 0.09, 12, true, true)

	// Floor threshold ramp and hazard stripes
	malcAddHazardSill(mats, 0, 0, 0, 2.25, wallD+0.42, opts.hazard)

	// Glowing status header and side security keypad on left wall
	malcAddStatusHeader(mats, 0, wallH-0.46, wallD*0.5+0.02, 0.96, 1)
	malcAddStatusHeader(mats, 0, wallH-0.46, -wallD*0.5-0.02, 0.96, -1)
	malcAddKeypad(mats, -1.48, 1.38, wallD*0.5+0.02, 1, 0)
}

func malcRoundedRectPts(halfW, halfH, radius float64, cornerSegs int) []malcVec2 {
	if radius > halfW {
		radius = halfW
	}
	if radius > halfH {
		radius = halfH
	}
	if cornerSegs < 2 {
		cornerSegs = 2
	}
	pts := make([]malcVec2, 0, 4*cornerSegs)
	centers := [4]malcVec2{
		{halfW - radius, -halfH + radius},  // bottom-right (-pi/2 .. 0)
		{halfW - radius, halfH - radius},   // top-right (0 .. pi/2)
		{-halfW + radius, halfH - radius},  // top-left (pi/2 .. pi)
		{-halfW + radius, -halfH + radius}, // bottom-left (pi .. 3pi/2)
	}
	for c := 0; c < 4; c++ {
		aStart := -math.Pi*0.5 + float64(c)*math.Pi*0.5
		for s := 0; s < cornerSegs; s++ {
			a := aStart + (math.Pi*0.5)*float64(s)/float64(cornerSegs)
			pts = append(pts, malcVec2{
				x: centers[c].x + radius*math.Cos(a),
				y: centers[c].y + radius*math.Sin(a),
			})
		}
	}
	return pts
}

func malcBuildSubmarine(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	wallW := 2.24
	wallH := 2.52
	wallD := 0.44
	openW := 1.12
	openH := 1.82
	sillH := 0.28 // classic submarine step-over coaming height
	doorCY := sillH + openH*0.5

	// Marine bulkhead wall surround (left, right, top, step-over coaming bottom)
	sideW := (wallW - openW) * 0.5
	mats.hull.addBox(-openW*0.5-sideW*0.5, wallH*0.5, 0, sideW, wallH, wallD)
	mats.hull.addBox(openW*0.5+sideW*0.5, wallH*0.5, 0, sideW, wallH, wallD)
	topH := wallH - (sillH + openH)
	mats.hull.addBox(0, sillH+openH+topH*0.5, 0, openW+0.04, topH, wallD)
	mats.hull.addBox(0, sillH*0.5, 0, openW+0.04, sillH, wallD+0.12)

	// Rounded corner fillet blocks inside doorway + thick black rubber knife-edge gasket
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			ang := sx * sy * math.Pi * 0.25
			mats.hull.addOrientedBox(
				malcVec3{sx * (openW*0.5 - 0.08), doorCY + sy*(openH*0.5-0.08), 0},
				malcRotZ(malcVec3{1, 0, 0}, ang),
				malcRotZ(malcVec3{0, 1, 0}, ang),
				malcVec3{0, 0, 1},
				0.26, 0.14, wallD+0.06,
			)
		}
	}
	// Gasket coaming rim on front face
	mats.gasket.addBox(-openW*0.5-0.03, doorCY, wallD*0.5+0.02, 0.06, openH+0.08, 0.05)
	mats.gasket.addBox(openW*0.5+0.03, doorCY, wallD*0.5+0.02, 0.06, openH+0.08, 0.05)
	mats.gasket.addBox(0, sillH+openH+0.03, wallD*0.5+0.02, openW+0.12, 0.06, 0.05)
	mats.gasket.addBox(0, sillH-0.03, wallD*0.5+0.02, openW+0.12, 0.06, 0.05)

	// Heavy triple knuckle hinges on left jamb
	hingeX := -openW*0.5 - 0.08
	hingeZ := wallD*0.5 + 0.09
	for _, hy := range []float64{sillH + 0.34, doorCY, sillH + openH - 0.34} {
		mats.chrome.addCylinder(malcVec3{hingeX, hy - 0.09, hingeZ}, malcVec3{hingeX, hy + 0.09, hingeZ}, 0.042, 0.042, 10, true, true)
		mats.hull.addBox(hingeX-0.06, hy, hingeZ-0.05, 0.14, 0.12, 0.10)
	}

	// Rounded-corner watertight door leaf swinging around left hinge
	swingAng := -opts.open * (85.0 * math.Pi / 180.0)
	doorXF := func(p malcVec3) malcVec3 {
		// p is in door-local coordinates centered at (0,0,0)
		worldClosed := malcVec3{p.x, doorCY + p.y, wallD*0.5 + 0.09 + p.z}
		rel := malcSub(worldClosed, malcVec3{hingeX, doorCY, hingeZ})
		rot := malcRotY(rel, swingAng)
		return malcAdd(malcVec3{hingeX, doorCY, hingeZ}, rot)
	}
	doorPts := malcRoundedRectPts(openW*0.5+0.05, openH*0.5+0.05, 0.22, 5)
	mats.door.addPolygonPrism(doorPts, -0.055, 0.055, doorXF)
	// Raised inner stiffener plate on door face
	innerPts := malcRoundedRectPts(openW*0.5-0.10, openH*0.5-0.10, 0.16, 4)
	mats.hull.addPolygonPrism(innerPts, 0.055, 0.085, doorXF)

	// Central red spoked handwheel mounted on door front & back
	wheelAngle := opts.open*math.Pi*1.5 + rng.rangeFloat(-0.2, 0.2)
	for _, zSide := range []float64{-1, 1} {
		wLocalZ := zSide * 0.18
		// Hub spindle
		mats.chrome.addCylinder(
			doorXF(malcVec3{0, 0, zSide * 0.05}),
			doorXF(malcVec3{0, 0, wLocalZ + zSide*0.03}),
			0.055, 0.048, 12, true, true,
		)
		// Wheel rim approximated by 16 segments in door-local space
		rimR := 0.28
		segs := 16
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			p0 := doorXF(malcVec3{rimR * math.Cos(a0), rimR * math.Sin(a0), wLocalZ})
			p1 := doorXF(malcVec3{rimR * math.Cos(a1), rimR * math.Sin(a1), wLocalZ})
			mats.accent.addCylinder(p0, p1, 0.024, 0.024, 8, true, true)
		}
		// 6 spokes
		for i := 0; i < 6; i++ {
			ang := wheelAngle + float64(i)*math.Pi/3.0
			p0 := doorXF(malcVec3{0, 0, wLocalZ})
			p1 := doorXF(malcVec3{rimR * math.Cos(ang), rimR * math.Sin(ang), wLocalZ})
			mats.accent.addCylinder(p0, p1, 0.018, 0.018, 8, true, true)
		}
	}

	// 6 perimeter dogging clamps (steel dog levers) around door edge
	dogPositions := []malcVec2{
		{openW*0.5 + 0.01, 0.56},
		{openW*0.5 + 0.01, 0.0},
		{openW*0.5 + 0.01, -0.56},
		{0.0, openH*0.5 + 0.01},
		{0.0, -openH*0.5 - 0.01},
		{-openW*0.5 - 0.01, 0.0},
	}
	for _, dp := range dogPositions {
		p0 := doorXF(malcVec3{dp.x, dp.y, 0.05})
		p1 := doorXF(malcVec3{dp.x, dp.y, 0.14})
		mats.chrome.addCylinder(p0, p1, 0.022, 0.022, 8, true, true)
		handleEnd := doorXF(malcVec3{dp.x + 0.12, dp.y - 0.05, 0.14})
		mats.accent.addCylinder(p1, handleEnd, 0.018, 0.016, 8, true, true)
	}

	// Overhead caged marine bulkhead status lamp
	lampY := sillH + openH + 0.22
	for _, zFace := range []float64{-1, 1} {
		lz := zFace * (wallD*0.5 + 0.05)
		mats.gasket.addCylinder(malcVec3{0, lampY, zFace * wallD * 0.5}, malcVec3{0, lampY, lz}, 0.085, 0.085, 14, true, true)
		mats.status.addCylinder(malcVec3{0, lampY, lz}, malcVec3{0, lampY, lz + zFace*0.075}, 0.062, 0.048, 14, true, true)
		// Protective chrome cage ring
		mats.chrome.addRing(malcVec3{0, lampY, lz + zFace*0.04}, malcVec3{0, 0, 1}, 0.068, 0.082, 0.025, 14)
	}

	// Perimeter flange rivets
	rivetJitter := rng.rangeFloat(-0.01, 0.01)
	for _, s := range []float64{-1, 1} {
		for k := 0; k < 7; k++ {
			ry := 0.22 + float64(k)*(wallH-0.44)/6.0 + rivetJitter
			mats.chrome.addCylinder(
				malcVec3{s * (wallW*0.5 - 0.09), ry, wallD*0.5 - 0.01},
				malcVec3{s * (wallW*0.5 - 0.09), ry, wallD*0.5 + 0.022},
				0.022, 0.018, 8, true, true,
			)
		}
	}

	// Coaming caution stripes and floor step plate
	malcAddHazardSill(mats, 0, 0, 0, wallW-0.20, wallD+0.34, opts.hazard)
	if opts.hazard {
		// Additional hazard strip along the top of the step-over coaming
		mats.hazard.addBox(0, sillH+0.008, wallD*0.5+0.03, openW-0.16, 0.016, 0.06)
	}

	// Side marine intercom/keypad box
	malcAddKeypad(mats, openW*0.5+sideW*0.5, 1.38, wallD*0.5+0.02, 1, 0)
}

func malcBuildBreached(mats *malcMaterials, opts malcOptions, rng *malcRNG) {
	frameW := 3.20
	frameH := 2.90
	frameD := 0.72
	openW := 1.84
	openH := 2.34

	malcAddBulkheadFrame(mats, 0, frameW, frameH, frameD, openW, openH, rng)
	malcAddHazardSill(mats, 0, 0, 0, openW+0.42, frameD+0.26, opts.hazard)

	// Jammed and twisted blast-door leaves
	halfOW := openW * 0.5
	baseGap := 0.24 + opts.open*0.52
	leftTiltZ := rng.rangeFloat(0.10, 0.18)
	leftYawY := rng.rangeFloat(-0.16, -0.07)
	rightTiltZ := rng.rangeFloat(-0.14, -0.06)
	rightYawY := rng.rangeFloat(0.08, 0.19)
	midY := openH * 0.52

	leftPts := []malcVec2{
		{-halfOW, 0.08},
		{-0.02, 0.08},
		{-0.02, midY - 0.34},
		{0.18, midY},
		{-0.02, midY + 0.34},
		{-0.02, openH - 0.08},
		{-halfOW, openH - 0.08},
	}
	leftPivot := malcVec3{-halfOW * 0.5, midY, 0}
	leftXF := func(p malcVec3) malcVec3 {
		rel := malcSub(p, leftPivot)
		rel = malcRotZ(rel, leftTiltZ)
		rel = malcRotY(rel, leftYawY)
		return malcAdd(malcAdd(leftPivot, rel), malcVec3{-baseGap, 0.04, 0.05})
	}
	mats.door.addPolygonPrism(leftPts, -0.08, 0.08, leftXF)

	rightPts := []malcVec2{
		{0.02, 0.08},
		{halfOW, 0.08},
		{halfOW, openH - 0.08},
		{0.02, openH - 0.08},
		{0.02, midY + 0.34},
		{0.21, midY},
		{0.02, midY - 0.34},
	}
	rightPivot := malcVec3{halfOW * 0.5, midY, 0}
	rightXF := func(p malcVec3) malcVec3 {
		rel := malcSub(p, rightPivot)
		rel = malcRotZ(rel, rightTiltZ)
		rel = malcRotY(rel, rightYawY)
		return malcAdd(malcAdd(rightPivot, rel), malcVec3{baseGap * 0.72, 0.02, -0.04})
	}
	mats.door.addPolygonPrism(rightPts, -0.08, 0.08, rightXF)

	// Torn hydraulic piston hanging down from upper left jamb
	mats.hull.addCylinder(
		malcVec3{-halfOW - 0.34, openH - 0.24, frameD*0.5 + 0.08},
		malcVec3{-halfOW - 0.06, openH - 0.42, frameD*0.5 + 0.16},
		0.052, 0.048, 10, true, true,
	)
	mats.chrome.addCylinder(
		malcVec3{-halfOW - 0.06, openH - 0.42, frameD*0.5 + 0.16},
		malcVec3{-halfOW + 0.18, openH - 0.86, frameD*0.5 + 0.24},
		0.026, 0.024, 8, true, true,
	)

	// Exposed drooping overhead conduit cables across the breached opening
	for i := 0; i < 3; i++ {
		zOff := (float64(i) - 1.0) * 0.12
		sag := rng.rangeFloat(0.28, 0.46)
		p0 := malcVec3{-0.55, openH - 0.04, zOff}
		p1 := malcVec3{-0.10 + rng.rangeFloat(-0.12, 0.12), openH - sag, zOff + 0.06}
		p2 := malcVec3{0.48, openH - 0.10, zOff}
		mats.gasket.addCylinder(p0, p1, 0.022, 0.020, 8, true, true)
		mats.gasket.addCylinder(p1, p2, 0.020, 0.022, 8, true, true)
	}

	// Glowing red warning strobe beacon at top header (front & back)
	for _, zFace := range []float64{-1, 1} {
		sz := zFace * (frameD*0.5 + 0.06)
		mats.accent.addBox(0, openH+0.30, sz-zFace*0.03, 0.44, 0.18, 0.08)
		mats.status.addCylinder(
			malcVec3{0, openH + 0.30, sz},
			malcVec3{0, openH + 0.30, sz + zFace*0.11},
			0.085, 0.068, 16, true, true,
		)
		// Strobe protective guard bars
		mats.chrome.addRing(malcVec3{0, openH + 0.30, sz + zFace*0.055}, malcVec3{0, 0, 1}, 0.088, 0.105, 0.03, 14)
	}

	// Damaged tilted keypad on right jamb
	keypadX := openW*0.5 + (frameW-openW)*0.25
	malcAddKeypad(mats, keypadX, 1.24, frameD*0.5+0.04, 1, rng.rangeFloat(-0.34, -0.18))

	// Scattered metal armor debris plates on the threshold floor
	for i := 0; i < 4; i++ {
		dx := rng.rangeFloat(-0.82, 0.82)
		dz := rng.rangeFloat(-0.46, 0.48)
		dw := rng.rangeFloat(0.16, 0.34)
		dl := rng.rangeFloat(0.12, 0.26)
		yaw := rng.rangeFloat(0, math.Pi)
		right := malcRotY(malcVec3{1, 0, 0}, yaw)
		fwd := malcRotY(malcVec3{0, 0, 1}, yaw)
		mats.door.addOrientedBox(malcVec3{dx, 0.068, dz}, right, malcVec3{0, 1, 0}, fwd, dw, 0.026, dl)
	}
}

func malcFinishColors(finish string) (hullColor, doorColor math3d.Vec4, hullRough, hullMetal, doorRough, doorMetal float32) {
	switch finish {
	case "white":
		return math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0},
			math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.72, W: 1.0},
			0.36, 0.18, 0.42, 0.35
	case "industrial":
		return math3d.Vec4{X: 0.36, Y: 0.40, Z: 0.44, W: 1.0},
			math3d.Vec4{X: 0.25, Y: 0.28, Z: 0.32, W: 1.0},
			0.50, 0.68, 0.48, 0.74
	case "olive":
		return math3d.Vec4{X: 0.31, Y: 0.36, Z: 0.25, W: 1.0},
			math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.19, W: 1.0},
			0.58, 0.38, 0.54, 0.46
	case "rusted":
		return math3d.Vec4{X: 0.44, Y: 0.26, Z: 0.18, W: 1.0},
			math3d.Vec4{X: 0.32, Y: 0.20, Z: 0.15, W: 1.0},
			0.78, 0.42, 0.74, 0.48
	default: // titanium
		return math3d.Vec4{X: 0.56, Y: 0.60, Z: 0.65, W: 1.0},
			math3d.Vec4{X: 0.38, Y: 0.42, Z: 0.47, W: 1.0},
			0.34, 0.84, 0.38, 0.88
	}
}

func malcBuildScene(opts malcOptions) (*scenemodel.Built, malcReport, error) {
	mats := malcNewMaterials()
	rng := malcNewRNG(opts.seed)

	switch opts.preset {
	case "bulkhead":
		malcBuildBulkhead(mats, opts, rng)
	case "iris":
		malcBuildIris(mats, opts, rng)
	case "chamber":
		malcBuildChamber(mats, opts, rng)
	case "vault":
		malcBuildVault(mats, opts, rng)
	case "submarine":
		malcBuildSubmarine(mats, opts, rng)
	case "breached":
		malcBuildBreached(mats, opts, rng)
	default:
		return nil, malcReport{}, fmt.Errorf("gen mesh airlock: unsupported style %q", opts.preset)
	}

	hullCol, doorCol, hullRough, hullMetal, doorRough, doorMetal := malcFinishColors(opts.finish)

	// Red status LEDs when locked or breached; green when unlocked.
	statusRed := opts.locked || opts.preset == "breached"
	statusBase := math3d.Vec4{X: 0.14, Y: 0.92, Z: 0.36, W: 1.0}
	statusEmit := math3d.Vec3{X: 0.22, Y: 2.20, Z: 0.55}
	statusName := "airlock_status_green"
	if statusRed {
		statusBase = math3d.Vec4{X: 0.95, Y: 0.14, Z: 0.12, W: 1.0}
		statusEmit = math3d.Vec3{X: 2.40, Y: 0.22, Z: 0.18}
		statusName = "airlock_status_red"
	}

	matDefs := []struct {
		sub *malcSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "airlock_hull_" + opts.finish,
				BaseColor: hullCol,
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			sub: mats.door,
			mat: scenemodel.Material{
				Name:      "airlock_door_" + opts.finish,
				BaseColor: doorCol,
				Roughness: doorRough,
				Metallic:  doorMetal,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "airlock_hydraulic_chrome",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.88, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.gasket,
			mat: scenemodel.Material{
				Name:      "airlock_rubber_gasket",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name:      "airlock_hazard_yellow",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.08, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "airlock_safety_red",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.12, Z: 0.10, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.24,
			},
		},
		{
			sub: mats.status,
			mat: scenemodel.Material{
				Name:      statusName,
				BaseColor: statusBase,
				Roughness: 0.24,
				Metallic:  0.05,
				Emissive:  statusEmit,
			},
		},
		{
			sub: mats.keypadLED,
			mat: scenemodel.Material{
				Name:      "airlock_keypad_display",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.78, Z: 0.95, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.28, Y: 1.25, Z: 1.80},
			},
		},
	}

	// Apply uniform scale multiplier.
	if math.Abs(opts.scale-1.0) > 1e-9 {
		sc := float32(opts.scale)
		for _, def := range matDefs {
			for i := range def.sub.positions {
				def.sub.positions[i].X *= sc
				def.sub.positions[i].Y *= sc
				def.sub.positions[i].Z *= sc
			}
		}
	}

	// Ground entire mesh cleanly on y=0.
	minY := math.Inf(1)
	for _, def := range matDefs {
		for _, v := range def.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, def := range matDefs {
			for i := range def.sub.positions {
				def.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("airlock_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, malcReport{}, fmt.Errorf("gen mesh airlock: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"airlock_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "airlock_" + opts.preset,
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

	rep := malcReport{
		Preset:      opts.preset,
		Scale:       opts.scale,
		Open:        opts.open,
		Locked:      opts.locked,
		Hazard:      opts.hazard,
		Finish:      opts.finish,
		Seed:        opts.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   malcCleanVec3(bMin),
		BoundsMax:   malcCleanVec3(bMax),
	}
	return built, rep, nil
}

func malcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func malcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshairlock-*.tmp")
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

func malcWriteGLB(outPath string, opts malcOptions) (malcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return malcReport{}, errors.New("gen mesh airlock: output path is required")
	}
	built, rep, err := malcBuildScene(opts)
	if err != nil {
		return malcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return malcReport{}, fmt.Errorf("gen mesh airlock: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return malcReport{}, fmt.Errorf("gen mesh airlock: mkdir: %w", err)
	}
	if err := malcWriteFileAtomic(outPath, glbBytes); err != nil {
		return malcReport{}, fmt.Errorf("gen mesh airlock: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
