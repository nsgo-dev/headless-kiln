package meshme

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
	mmdkDefaultPreset = "classic"
	mmdkDefaultScale  = 1.0
	mmdkDefaultEmblem = "cross"
	mmdkDefaultSeed   = int64(1)

	mmdkMinScale = 0.1
	mmdkMaxScale = 20.0
)

var MeshmedkitCommand = &clikit.Command{
	Name:    "meshmedkit",
	Summary: "Generate procedural health-pickup medkit prop GLBs (classic, military, scifi, open, aed, wallstation)",
	Define:  mmdkDefine,
}

type mmdkOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Emblem string
	Color  string
	Seed   int64
}

type mmdkReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Emblem    string     `json:"emblem"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mmdkResult struct {
	clikit.Result
	mmdkReport
}

func mmdkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		emblem  string
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmdkDefaultPreset, "medkit `style`: classic, military, scifi, open, aed, or wallstation")
	fs.Float64Var(&scale, "scale", mmdkDefaultScale, "uniform `scale` factor (0.1..20.0)")
	clikit.OpenSwitchVar(fs, &openLid, "open", false, "open `fraction`, 0 or 1: open lid or cabinet door with interior medical supplies (defaults true for -style open)")
	fs.StringVar(&emblem, "emblem", mmdkDefaultEmblem, "medical `emblem` relief: cross, caduceus, heart, or plus")
	fs.StringVar(&color, "color", "", "case `color` theme: white, red, olive, yellow, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmdkDefaultSeed, "deterministic PRNG `seed` for interior supply and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh medkit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh medkit needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classic", "military", "scifi", "open", "aed", "wallstation":
		default:
			return clikit.Usagef("-style must be classic, military, scifi, open, aed, or wallstation, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mmdkMinScale || scale > mmdkMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mmdkMinScale, mmdkMaxScale, scale)
		}

		emblem = strings.ToLower(strings.TrimSpace(emblem))
		switch emblem {
		case "cross", "caduceus", "heart", "plus":
		default:
			return clikit.Usagef("-emblem must be cross, caduceus, heart, or plus, got %q", emblem)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color == "" {
			color = mmdkPresetDefaultColor(preset)
		} else {
			switch color {
			case "white", "red", "olive", "yellow", "scifi":
			default:
				return clikit.Usagef("-color must be white, red, olive, yellow, or scifi, got %q", color)
			}
		}

		openExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "open" {
				openExplicit = true
			}
		})
		isOpen := openLid
		if !openExplicit && preset == "open" {
			isOpen = true
		}

		opts := mmdkOptions{
			Preset: preset,
			Scale:  scale,
			Open:   isOpen,
			Emblem: emblem,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mmdkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmdkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmedkit"},
			mmdkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, emblem=%s, open=%v, scale=%.2f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Emblem, rep.Open, rep.Scale, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmdkPresetDefaultColor(preset string) string {
	switch preset {
	case "military":
		return "olive"
	case "scifi":
		return "scifi"
	case "aed":
		return "yellow"
	case "classic", "open", "wallstation":
		return "white"
	default:
		return "white"
	}
}

type mmdkRNG struct {
	state uint64
}

func mmdkNewRNG(seed int64) *mmdkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x6a09e667f3bcc909
	}
	return &mmdkRNG{state: s}
}

func (r *mmdkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmdkRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmdkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mmdkVec3 struct {
	x, y, z float64
}

func mmdkV3(x, y, z float64) mmdkVec3 { return mmdkVec3{x: x, y: y, z: z} }

func (a mmdkVec3) add(b mmdkVec3) mmdkVec3  { return mmdkVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a mmdkVec3) sub(b mmdkVec3) mmdkVec3  { return mmdkVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a mmdkVec3) scale(s float64) mmdkVec3 { return mmdkVec3{a.x * s, a.y * s, a.z * s} }

func (a mmdkVec3) cross(b mmdkVec3) mmdkVec3 {
	return mmdkVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func (a mmdkVec3) norm() mmdkVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mmdkVec3{0, 1, 0}
	}
	return mmdkVec3{a.x / l, a.y / l, a.z / l}
}

// mmdkTransform applies an optional rigid rotation around an axis pivot (X or Y).
type mmdkTransform struct {
	active bool
	axis   byte // 'x' or 'y'
	pivot  mmdkVec3
	cosA   float64
	sinA   float64
}

func mmdkRotX(pivot mmdkVec3, angleRad float64) mmdkTransform {
	return mmdkTransform{
		active: true,
		axis:   'x',
		pivot:  pivot,
		cosA:   math.Cos(angleRad),
		sinA:   math.Sin(angleRad),
	}
}

func mmdkRotY(pivot mmdkVec3, angleRad float64) mmdkTransform {
	return mmdkTransform{
		active: true,
		axis:   'y',
		pivot:  pivot,
		cosA:   math.Cos(angleRad),
		sinA:   math.Sin(angleRad),
	}
}

func (t mmdkTransform) applyPoint(p mmdkVec3) mmdkVec3 {
	if !t.active {
		return p
	}
	rel := p.sub(t.pivot)
	var out mmdkVec3
	switch t.axis {
	case 'x':
		out = mmdkVec3{
			x: rel.x,
			y: rel.y*t.cosA - rel.z*t.sinA,
			z: rel.y*t.sinA + rel.z*t.cosA,
		}
	case 'y':
		out = mmdkVec3{
			x: rel.x*t.cosA + rel.z*t.sinA,
			y: rel.y,
			z: -rel.x*t.sinA + rel.z*t.cosA,
		}
	default:
		out = rel
	}
	return out.add(t.pivot)
}

func (t mmdkTransform) applyNormal(n mmdkVec3) mmdkVec3 {
	if !t.active {
		return n.norm()
	}
	var out mmdkVec3
	switch t.axis {
	case 'x':
		out = mmdkVec3{
			x: n.x,
			y: n.y*t.cosA - n.z*t.sinA,
			z: n.y*t.sinA + n.z*t.cosA,
		}
	case 'y':
		out = mmdkVec3{
			x: n.x*t.cosA + n.z*t.sinA,
			y: n.y,
			z: -n.x*t.sinA + n.z*t.cosA,
		}
	default:
		out = n
	}
	return out.norm()
}

type mmdkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	xform     mmdkTransform
}

func (m *mmdkSubmesh) addVertex(p, n mmdkVec3, u, v float64) uint32 {
	tp := m.xform.applyPoint(p)
	tn := m.xform.applyNormal(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(tp.x), Y: float32(tp.y), Z: float32(tp.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(tn.x), Y: float32(tn.y), Z: float32(tn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmdkSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmdkSubmesh) addQuad(a, b, c, d, n mmdkVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mmdkSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mmdkV3(x0, y0, z1), mmdkV3(x1, y0, z1), mmdkV3(x1, y1, z1), mmdkV3(x0, y1, z1), mmdkV3(0, 0, 1), 0, 0, 1, 1)
	// -Z back
	m.addQuad(mmdkV3(x1, y0, z0), mmdkV3(x0, y0, z0), mmdkV3(x0, y1, z0), mmdkV3(x1, y1, z0), mmdkV3(0, 0, -1), 0, 0, 1, 1)
	// +X right
	m.addQuad(mmdkV3(x1, y0, z1), mmdkV3(x1, y0, z0), mmdkV3(x1, y1, z0), mmdkV3(x1, y1, z1), mmdkV3(1, 0, 0), 0, 0, 1, 1)
	// -X left
	m.addQuad(mmdkV3(x0, y0, z0), mmdkV3(x0, y0, z1), mmdkV3(x0, y1, z1), mmdkV3(x0, y1, z0), mmdkV3(-1, 0, 0), 0, 0, 1, 1)
	// +Y top
	m.addQuad(mmdkV3(x0, y1, z1), mmdkV3(x1, y1, z1), mmdkV3(x1, y1, z0), mmdkV3(x0, y1, z0), mmdkV3(0, 1, 0), 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(mmdkV3(x0, y0, z0), mmdkV3(x1, y0, z0), mmdkV3(x1, y0, z1), mmdkV3(x0, y0, z1), mmdkV3(0, -1, 0), 0, 0, 1, 1)
}

// addBeveledBox builds a box with chamfered top and bottom perimeter edges.
func (m *mmdkSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.28)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core body
	m.addBox(cx, cy, cz, sx, sy-2*b, sz)
	// Inset top & bottom slabs
	m.addBox(cx, cy+sy*0.5-b*0.5, cz, sx-2*b, b, sz-2*b)
	m.addBox(cx, cy-sy*0.5+b*0.5, cz, sx-2*b, b, sz-2*b)

	// Four upper and four lower chamfer quads
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iy, iz := hx-b, hy-b, hz-b
	for _, signY := range []float64{1, -1} {
		yOuter := cy + signY*hy
		yInner := cy + signY*iy
		// +Z chamfer
		if signY > 0 {
			m.addQuad(
				mmdkV3(cx-hx, yInner, cz+hz), mmdkV3(cx+hx, yInner, cz+hz),
				mmdkV3(cx+ix, yOuter, cz+iz), mmdkV3(cx-ix, yOuter, cz+iz),
				mmdkV3(0, 1, 1), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx+hx, yInner, cz-hz), mmdkV3(cx-hx, yInner, cz-hz),
				mmdkV3(cx-ix, yOuter, cz-iz), mmdkV3(cx+ix, yOuter, cz-iz),
				mmdkV3(0, 1, -1), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx+hx, yInner, cz+hz), mmdkV3(cx+hx, yInner, cz-hz),
				mmdkV3(cx+ix, yOuter, cz-iz), mmdkV3(cx+ix, yOuter, cz+iz),
				mmdkV3(1, 1, 0), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx-hx, yInner, cz-hz), mmdkV3(cx-hx, yInner, cz+hz),
				mmdkV3(cx-ix, yOuter, cz+iz), mmdkV3(cx-ix, yOuter, cz-iz),
				mmdkV3(-1, 1, 0), 0, 0, 1, 1,
			)
		} else {
			m.addQuad(
				mmdkV3(cx-ix, yOuter, cz+iz), mmdkV3(cx+ix, yOuter, cz+iz),
				mmdkV3(cx+hx, yInner, cz+hz), mmdkV3(cx-hx, yInner, cz+hz),
				mmdkV3(0, -1, 1), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx+ix, yOuter, cz-iz), mmdkV3(cx-ix, yOuter, cz-iz),
				mmdkV3(cx-hx, yInner, cz-hz), mmdkV3(cx+hx, yInner, cz-hz),
				mmdkV3(0, -1, -1), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx+ix, yOuter, cz+iz), mmdkV3(cx+ix, yOuter, cz-iz),
				mmdkV3(cx+hx, yInner, cz-hz), mmdkV3(cx+hx, yInner, cz+hz),
				mmdkV3(1, -1, 0), 0, 0, 1, 1,
			)
			m.addQuad(
				mmdkV3(cx-ix, yOuter, cz-iz), mmdkV3(cx-ix, yOuter, cz+iz),
				mmdkV3(cx-hx, yInner, cz+hz), mmdkV3(cx-hx, yInner, cz-hz),
				mmdkV3(-1, -1, 0), 0, 0, 1, 1,
			)
		}
	}
}

// addHollowBox builds a 5-sided open-top container with wall thickness.
func (m *mmdkSubmesh) addHollowBox(cx, y0, cz, sx, height, sz, wall, floorThick float64) {
	// Floor
	m.addBox(cx, y0+floorThick*0.5, cz, sx, floorThick, sz)
	wallH := height - floorThick
	if wallH <= 0 {
		return
	}
	wallCY := y0 + floorThick + wallH*0.5
	// Front & back walls
	m.addBox(cx, wallCY, cz+sz*0.5-wall*0.5, sx, wallH, wall)
	m.addBox(cx, wallCY, cz-sz*0.5+wall*0.5, sx, wallH, wall)
	// Left & right walls
	innerZ := sz - 2*wall
	if innerZ > 0 {
		m.addBox(cx-sx*0.5+wall*0.5, wallCY, cz, wall, wallH, innerZ)
		m.addBox(cx+sx*0.5-wall*0.5, wallCY, cz, wall, wallH, innerZ)
	}
}

// addCylinder builds a capped cylinder along the given axis ('x', 'y', or 'z').
func (m *mmdkSubmesh) addCylinder(cx, cy, cz, rBot, rTop, length float64, segs int, axis byte) {
	if segs < 6 {
		segs = 6
	}
	half := length * 0.5
	toWorld := func(ax, rad1, rad2 float64) mmdkVec3 {
		switch axis {
		case 'x':
			return mmdkV3(cx+ax, cy+rad1, cz+rad2)
		case 'z':
			return mmdkV3(cx+rad1, cy+rad2, cz+ax)
		default: // 'y'
			return mmdkV3(cx+rad1, cy+ax, cz+rad2)
		}
	}
	toNorm := func(ax, rad1, rad2 float64) mmdkVec3 {
		switch axis {
		case 'x':
			return mmdkV3(ax, rad1, rad2).norm()
		case 'z':
			return mmdkV3(rad1, rad2, ax).norm()
		default:
			return mmdkV3(rad1, ax, rad2).norm()
		}
	}

	slope := (rBot - rTop) / math.Max(length, 1e-6)
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := toWorld(-half, rBot*c0, rBot*s0)
		p10 := toWorld(-half, rBot*c1, rBot*s1)
		p11 := toWorld(half, rTop*c1, rTop*s1)
		p01 := toWorld(half, rTop*c0, rTop*s0)

		n0 := toNorm(slope, c0, s0)
		n1 := toNorm(slope, c1, s1)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i00 := m.addVertex(p00, n0, u0, 0)
		i10 := m.addVertex(p10, n1, u1, 0)
		i11 := m.addVertex(p11, n1, u1, 1)
		i01 := m.addVertex(p01, n0, u0, 1)
		if axis == 'y' {
			m.addTri(i00, i01, i11)
			m.addTri(i00, i11, i10)
		} else {
			m.addTri(i00, i10, i11)
			m.addTri(i00, i11, i01)
		}

		// Top cap
		if rTop > 1e-6 {
			nTop := toNorm(1, 0, 0)
			ct := m.addVertex(toWorld(half, 0, 0), nTop, 0.5, 0.5)
			t0 := m.addVertex(p01, nTop, 0.5+0.5*c0, 0.5+0.5*s0)
			t1 := m.addVertex(p11, nTop, 0.5+0.5*c1, 0.5+0.5*s1)
			if axis == 'y' {
				m.addTri(ct, t1, t0)
			} else {
				m.addTri(ct, t0, t1)
			}
		}
		// Bottom cap
		if rBot > 1e-6 {
			nBot := toNorm(-1, 0, 0)
			cb := m.addVertex(toWorld(-half, 0, 0), nBot, 0.5, 0.5)
			b0 := m.addVertex(p00, nBot, 0.5+0.5*c0, 0.5+0.5*s0)
			b1 := m.addVertex(p10, nBot, 0.5+0.5*c1, 0.5+0.5*s1)
			if axis == 'y' {
				m.addTri(cb, b0, b1)
			} else {
				m.addTri(cb, b1, b0)
			}
		}
	}
}

// addSphere builds a UV sphere.
func (m *mmdkSubmesh) addSphere(cx, cy, cz, r float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	for j := 0; j < stacks; j++ {
		phi0 := math.Pi * float64(j) / float64(stacks)
		phi1 := math.Pi * float64(j+1) / float64(stacks)
		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)
		for i := 0; i < slices; i++ {
			th0 := 2 * math.Pi * float64(i) / float64(slices)
			th1 := 2 * math.Pi * float64(i+1) / float64(slices)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			n00 := mmdkV3(sp0*ct0, cp0, sp0*st0)
			n10 := mmdkV3(sp0*ct1, cp0, sp0*st1)
			n11 := mmdkV3(sp1*ct1, cp1, sp1*st1)
			n01 := mmdkV3(sp1*ct0, cp1, sp1*st0)

			p00 := mmdkV3(cx+r*n00.x, cy+r*n00.y, cz+r*n00.z)
			p10 := mmdkV3(cx+r*n10.x, cy+r*n10.y, cz+r*n10.z)
			p11 := mmdkV3(cx+r*n11.x, cy+r*n11.y, cz+r*n11.z)
			p01 := mmdkV3(cx+r*n01.x, cy+r*n01.y, cz+r*n01.z)

			u0, u1 := float64(i)/float64(slices), float64(i+1)/float64(slices)
			v0, v1 := float64(j)/float64(stacks), float64(j+1)/float64(stacks)

			i00 := m.addVertex(p00, n00, u0, v0)
			i10 := m.addVertex(p10, n10, u1, v0)
			i11 := m.addVertex(p11, n11, u1, v1)
			i01 := m.addVertex(p01, n01, u0, v1)
			if j > 0 {
				m.addTri(i00, i10, i11)
			}
			if j < stacks-1 {
				m.addTri(i00, i11, i01)
			}
		}
	}
}

// addTube sweeps a circular tube along a 3D polyline.
func (m *mmdkSubmesh) addTube(pts []mmdkVec3, radius float64, radialSegs int) {
	if len(pts) < 2 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	rings := make([][]mmdkVec3, len(pts))
	norms := make([][]mmdkVec3, len(pts))
	for i, p := range pts {
		var tangent mmdkVec3
		if i == 0 {
			tangent = pts[1].sub(pts[0]).norm()
		} else if i == len(pts)-1 {
			tangent = pts[i].sub(pts[i-1]).norm()
		} else {
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		up := mmdkV3(0, 1, 0)
		if math.Abs(tangent.y) > 0.92 {
			up = mmdkV3(1, 0, 0)
		}
		side := tangent.cross(up).norm()
		binorm := side.cross(tangent).norm()

		ring := make([]mmdkVec3, radialSegs)
		nrm := make([]mmdkVec3, radialSegs)
		for k := 0; k < radialSegs; k++ {
			a := 2 * math.Pi * float64(k) / float64(radialSegs)
			dir := side.scale(math.Cos(a)).add(binorm.scale(math.Sin(a))).norm()
			ring[k] = p.add(dir.scale(radius))
			nrm[k] = dir
		}
		rings[i] = ring
		norms[i] = nrm
	}

	for i := 0; i < len(pts)-1; i++ {
		v0 := float64(i) / float64(len(pts)-1)
		v1 := float64(i+1) / float64(len(pts)-1)
		for k := 0; k < radialSegs; k++ {
			kn := (k + 1) % radialSegs
			u0 := float64(k) / float64(radialSegs)
			u1 := float64(k+1) / float64(radialSegs)
			a := m.addVertex(rings[i][k], norms[i][k], u0, v0)
			b := m.addVertex(rings[i][kn], norms[i][kn], u1, v0)
			c := m.addVertex(rings[i+1][kn], norms[i+1][kn], u1, v1)
			d := m.addVertex(rings[i+1][k], norms[i+1][k], u0, v1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

type mmdkMeshSet struct {
	caseMat  *mmdkSubmesh
	trim     *mmdkSubmesh
	emblem   *mmdkSubmesh
	metal    *mmdkSubmesh
	gauze    *mmdkSubmesh
	vial     *mmdkSubmesh
	emissive *mmdkSubmesh
}

func mmdkNewMeshSet() *mmdkMeshSet {
	return &mmdkMeshSet{
		caseMat:  &mmdkSubmesh{},
		trim:     &mmdkSubmesh{},
		emblem:   &mmdkSubmesh{},
		metal:    &mmdkSubmesh{},
		gauze:    &mmdkSubmesh{},
		vial:     &mmdkSubmesh{},
		emissive: &mmdkSubmesh{},
	}
}

func (ms *mmdkMeshSet) setTransform(xf mmdkTransform) {
	ms.caseMat.xform = xf
	ms.trim.xform = xf
	ms.emblem.xform = xf
	ms.metal.xform = xf
	ms.gauze.xform = xf
	ms.vial.xform = xf
	ms.emissive.xform = xf
}

func (ms *mmdkMeshSet) clearTransform() {
	ms.setTransform(mmdkTransform{})
}

func (ms *mmdkMeshSet) all() []*mmdkSubmesh {
	return []*mmdkSubmesh{ms.caseMat, ms.trim, ms.emblem, ms.metal, ms.gauze, ms.vial, ms.emissive}
}

// mmdkAddEmblem places a 3D relief medical emblem on either a top face (normalAxis='y') or front face (normalAxis='z').
func mmdkAddEmblem(sub *mmdkSubmesh, emblem string, center mmdkVec3, normalAxis byte, size, depth float64) {
	placeBox := func(u, v, w, su, sv, sw float64) {
		if normalAxis == 'y' {
			// u -> +X, v -> -Z (up on top face), w -> +Y
			sub.addBox(center.x+u, center.y+w, center.z-v, su, sw, sv)
		} else {
			// u -> +X, v -> +Y, w -> +Z
			sub.addBox(center.x+u, center.y+v, center.z+w, su, sv, sw)
		}
	}
	placeCyl := func(u, v, w, r, l float64, axisUV byte) {
		if normalAxis == 'y' {
			ax := axisUV
			if axisUV == 'v' {
				ax = 'z'
			} else if axisUV == 'u' {
				ax = 'x'
			} else {
				ax = 'y'
			}
			sub.addCylinder(center.x+u, center.y+w, center.z-v, r, r, l, 12, ax)
		} else {
			ax := axisUV
			if axisUV == 'v' {
				ax = 'y'
			} else if axisUV == 'u' {
				ax = 'x'
			} else {
				ax = 'z'
			}
			sub.addCylinder(center.x+u, center.y+v, center.z+w, r, r, l, 12, ax)
		}
	}

	switch emblem {
	case "plus":
		// Bold plus inside a segmented circular badge ring.
		barLen := size * 0.72
		barThick := size * 0.24
		placeBox(0, 0, depth*0.5, barLen, barThick, depth)
		placeBox(0, 0, depth*0.5, barThick, barLen, depth)
		ringR := size * 0.50
		ringSegs := 16
		for i := 0; i < ringSegs; i++ {
			a := 2 * math.Pi * float64(i) / float64(ringSegs)
			u := ringR * math.Cos(a)
			v := ringR * math.Sin(a)
			placeBox(u, v, depth*0.42, size*0.14, size*0.14, depth*0.84)
		}

	case "heart":
		// Stylized 3D heart silhouette: two upper lobes + stepped lower point + pulse bar.
		lobeR := size * 0.23
		placeCyl(-lobeR*0.78, size*0.14, depth*0.5, lobeR, depth, 'w')
		placeCyl(lobeR*0.78, size*0.14, depth*0.5, lobeR, depth, 'w')
		steps := 5
		for i := 0; i < steps; i++ {
			t := float64(i) / float64(steps-1)
			w := size * (0.86 - 0.72*t)
			v := size * (0.06 - 0.44*t)
			h := size * 0.14
			placeBox(0, v, depth*0.5, w, h, depth)
		}
		// Subtle raised ECG horizontal pulse accent
		placeBox(0, size*0.02, depth*0.95, size*0.52, size*0.07, depth*0.45)

	case "caduceus":
		// Central staff + finial + twin angled wing bars + twin helical coils.
		staffR := size * 0.055
		placeCyl(0, 0, depth*0.5, staffR, size*0.92, 'v')
		placeCyl(0, size*0.44, depth*0.55, staffR*1.9, depth*1.1, 'w')
		// Wings
		placeBox(-size*0.24, size*0.30, depth*0.5, size*0.38, size*0.10, depth)
		placeBox(size*0.24, size*0.30, depth*0.5, size*0.38, size*0.10, depth)
		placeBox(-size*0.18, size*0.20, depth*0.45, size*0.24, size*0.08, depth*0.85)
		placeBox(size*0.18, size*0.20, depth*0.45, size*0.24, size*0.08, depth*0.85)
		// Twin serpent coils
		coilPts := 14
		for _, sign := range []float64{-1, 1} {
			pts := make([]mmdkVec3, coilPts)
			for i := 0; i < coilPts; i++ {
				t := float64(i) / float64(coilPts-1)
				v := size * (0.28 - 0.68*t)
				amp := size * (0.18 * (1.0 - 0.45*t))
				u := sign * amp * math.Sin(t*3.0*math.Pi)
				w := depth * (0.65 + 0.25*math.Cos(t*3.0*math.Pi))
				if normalAxis == 'y' {
					pts[i] = mmdkV3(center.x+u, center.y+w, center.z-v)
				} else {
					pts[i] = mmdkV3(center.x+u, center.y+v, center.z+w)
				}
			}
			sub.addTube(pts, size*0.036, 8)
		}

	default: // "cross"
		barLen := size * 0.88
		barThick := size * 0.28
		placeBox(0, 0, depth*0.5, barLen, barThick, depth)
		placeBox(0, 0, depth*0.5, barThick, barLen, depth)
	}
}

// mmdkAddInteriorSupplies populates an open first-aid box floor with dividers, rolled bandages, medicine bottles, syringe, and pill tray.
func mmdkAddInteriorSupplies(ms *mmdkMeshSet, floorY, innerW, innerD, trayH float64, rng *mmdkRNG) {
	divThick := 0.006
	// Interior compartment dividers
	ms.trim.addBox(-innerW*0.16, floorY+trayH*0.45, 0, divThick, trayH*0.9, innerD*0.96)
	ms.trim.addBox(innerW*0.18, floorY+trayH*0.45, 0, divThick, trayH*0.9, innerD*0.96)
	ms.trim.addBox(innerW*0.01, floorY+trayH*0.45, 0, innerW*0.33, trayH*0.9, divThick)

	// Left bay: two rolled white gauze bandages
	rGauze := math.Min(innerD*0.18, 0.032)
	lenGauze := math.Min(innerW*0.26, 0.078)
	jitter1 := rng.rangeF(-0.005, 0.005)
	jitter2 := rng.rangeF(-0.005, 0.005)
	ms.gauze.addCylinder(-innerW*0.33+jitter1, floorY+rGauze, -innerD*0.22, rGauze, rGauze, lenGauze, 14, 'x')
	ms.gauze.addCylinder(-innerW*0.33+jitter2, floorY+rGauze, innerD*0.20, rGauze*0.92, rGauze*0.92, lenGauze*0.92, 14, 'x')
	// Inner cardboard cores of gauze rolls
	ms.trim.addCylinder(-innerW*0.33+jitter1, floorY+rGauze, -innerD*0.22, rGauze*0.35, rGauze*0.35, lenGauze+0.002, 10, 'x')
	ms.trim.addCylinder(-innerW*0.33+jitter2, floorY+rGauze, innerD*0.20, rGauze*0.32, rGauze*0.32, lenGauze*0.92+0.002, 10, 'x')

	// Center-back bay: two translucent amber medicine bottles with caps
	bR := math.Min(innerW*0.065, 0.020)
	bH := math.Min(trayH*0.85, 0.056)
	for i, ox := range []float64{-0.026, 0.026} {
		bx := innerW*0.01 + ox + rng.rangeF(-0.003, 0.003)
		bz := -innerD*0.24 + rng.rangeF(-0.004, 0.004)
		scaleH := 1.0 - 0.12*float64(i)
		h := bH * scaleH
		ms.vial.addCylinder(bx, floorY+h*0.42, bz, bR, bR, h*0.84, 14, 'y')
		ms.vial.addCylinder(bx, floorY+h*0.88, bz, bR, bR*0.58, h*0.14, 12, 'y')
		ms.metal.addCylinder(bx, floorY+h*0.99, bz, bR*0.64, bR*0.64, h*0.16, 12, 'y')
		// White label band
		ms.gauze.addCylinder(bx, floorY+h*0.42, bz, bR*1.03, bR*1.03, h*0.36, 14, 'y')
	}

	// Center-front bay: medical syringe lying along X
	syrY := floorY + 0.013
	syrZ := innerD*0.24 + rng.rangeF(-0.004, 0.004)
	syrX := innerW * 0.01
	ms.vial.addCylinder(syrX-0.005, syrY, syrZ, 0.0085, 0.0085, 0.055, 12, 'x')
	ms.gauze.addCylinder(syrX-0.036, syrY, syrZ, 0.0038, 0.0038, 0.026, 8, 'x')
	ms.gauze.addCylinder(syrX-0.049, syrY, syrZ, 0.011, 0.011, 0.003, 10, 'x')
	ms.metal.addCylinder(syrX+0.026, syrY, syrZ, 0.0045, 0.0022, 0.009, 10, 'x')
	ms.metal.addCylinder(syrX+0.040, syrY, syrZ, 0.0012, 0.0008, 0.022, 8, 'x')

	// Right bay: pill organizer tray with 2x3 blister cells
	trayX := innerW * 0.34
	trayW := innerW * 0.25
	trayD := innerD * 0.72
	ms.caseMat.addBox(trayX, floorY+0.008, 0, trayW, 0.016, trayD)
	for r := 0; r < 3; r++ {
		for c := 0; c < 2; c++ {
			px := trayX + (float64(c)-0.5)*trayW*0.44
			pz := (float64(r) - 1.0) * trayD * 0.28
			ms.gauze.addBox(px, floorY+0.018, pz, trayW*0.32, 0.008, trayD*0.20)
			if (r+c)%2 == 0 {
				ms.emblem.addSphere(px, floorY+0.022, pz, 0.0055, 8, 6)
			} else {
				ms.vial.addSphere(px, floorY+0.022, pz, 0.0055, 8, 6)
			}
		}
	}
}

func mmdkBuildClassic(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	w, d, baseH, lidH := 0.34, 0.24, 0.095, 0.042
	footH := 0.008
	wall := 0.012
	floorT := 0.012

	// Four rubber feet grounded at y=0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.trim.addCylinder(sx*(w*0.5-0.028), footH*0.5, sz*(d*0.5-0.024), 0.014, 0.016, footH, 10, 'y')
		}
	}

	// Lower steel box (hollow when open, beveled solid when closed)
	if opts.Open {
		ms.caseMat.addHollowBox(0, footH, 0, w, baseH, d, wall, floorT)
		mmdkAddInteriorSupplies(ms, footH+floorT, w-2*wall, d-2*wall, baseH-floorT, rng)
	} else {
		ms.caseMat.addBeveledBox(0, footH+baseH*0.5, 0, w, baseH, d, 0.010)
	}
	// Rim gasket trim around seam
	ms.trim.addBox(0, footH+baseH, 0, w+0.003, 0.006, d+0.003)

	// Dual chrome rear barrel hinges
	hingeY := footH + baseH
	hingeZ := -d * 0.5
	for _, hx := range []float64{-w * 0.28, w * 0.28} {
		ms.metal.addCylinder(hx, hingeY, hingeZ-0.004, 0.0065, 0.0065, 0.036, 10, 'x')
		ms.metal.addBox(hx, hingeY-0.012, hingeZ-0.002, 0.030, 0.016, 0.004)
	}

	// Lower latch catch plates on front face
	for _, lx := range []float64{-w * 0.28, w * 0.28} {
		ms.metal.addBox(lx, footH+baseH*0.72, d*0.5+0.005, 0.028, 0.026, 0.010)
		ms.metal.addCylinder(lx, footH+baseH*0.76, d*0.5+0.011, 0.004, 0.004, 0.022, 8, 'x')
	}

	// Hinged lid group
	if opts.Open {
		ms.setTransform(mmdkRotX(mmdkV3(0, hingeY, hingeZ), -102.0*math.Pi/180.0))
	}
	lidCY := hingeY + lidH*0.5 + 0.002
	ms.caseMat.addBeveledBox(0, lidCY, 0, w+0.004, lidH, d+0.004, 0.010)

	// Raised emblem plaque on top of lid
	plaqueY := hingeY + lidH + 0.002
	ms.trim.addBox(0, plaqueY+0.002, 0, 0.125, 0.004, 0.125)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0, plaqueY+0.004, 0), 'y', 0.095, 0.008)

	// Upper toggle latch clasps on front of lid
	for _, lx := range []float64{-w * 0.28, w * 0.28} {
		ms.metal.addBox(lx, lidCY-0.004, d*0.5+0.008, 0.024, 0.024, 0.010)
		ms.metal.addBox(lx, lidCY-0.018, d*0.5+0.012, 0.018, 0.012, 0.006)
	}

	// Front carry handle mounted on front face of box/lid (classic lunchbox/first-aid handle)
	handleZ := d*0.5 + 0.010
	handleY := lidCY + lidH*0.20
	for _, hx := range []float64{-0.055, 0.055} {
		ms.metal.addBox(hx, handleY, handleZ, 0.014, 0.014, 0.018)
	}
	ms.metal.addTube([]mmdkVec3{
		mmdkV3(-0.055, handleY, handleZ+0.004),
		mmdkV3(-0.052, handleY, handleZ+0.030),
		mmdkV3(0.052, handleY, handleZ+0.030),
		mmdkV3(0.055, handleY, handleZ+0.004),
	}, 0.0055, 10)
	// Rubber grip sleeve on handle
	ms.trim.addCylinder(0, handleY, handleZ+0.030, 0.0095, 0.0095, 0.072, 12, 'x')

	// Interior lid sterile pad pouch when open
	if opts.Open {
		ms.gauze.addBox(0, hingeY+0.004, 0, w*0.58, 0.012, d*0.52)
		ms.trim.addBox(0, hingeY+0.001, 0, w*0.62, 0.004, 0.022)
	}
	ms.clearTransform()
}

func mmdkBuildMilitary(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	w, d, h := 0.25, 0.13, 0.22
	baseY := 0.006

	// Rugged base pads
	ms.trim.addBox(-w*0.32, baseY*0.5, 0, 0.06, baseY, d*0.82)
	ms.trim.addBox(w*0.32, baseY*0.5, 0, 0.06, baseY, d*0.82)

	// Main canvas/polymer trauma pouch body
	if opts.Open {
		// Back shell + side walls, open front
		ms.caseMat.addBox(0, baseY+h*0.5, -d*0.22, w, h, d*0.56)
		// Interior supplies tucked in pouch
		ms.gauze.addCylinder(-w*0.24, baseY+h*0.34, 0.01, 0.026, 0.026, 0.10, 12, 'y')
		ms.gauze.addBox(w*0.18, baseY+h*0.32, 0.008, 0.075, 0.11, 0.036)
		ms.vial.addCylinder(0, baseY+h*0.68, 0.012, 0.014, 0.014, 0.072, 12, 'x')
		ms.metal.addCylinder(0.038, baseY+h*0.68, 0.012, 0.006, 0.006, 0.012, 10, 'x')
		// Elastic retention straps across interior
		ms.trim.addBox(0, baseY+h*0.36, 0.032, w*0.82, 0.018, 0.005)
		ms.trim.addBox(0, baseY+h*0.68, 0.026, w*0.82, 0.016, 0.005)
	} else {
		ms.caseMat.addBeveledBox(0, baseY+h*0.5, 0, w, h, d, 0.016)
	}

	// Perimeter heavy zipper seam ridge
	ms.trim.addBox(0, baseY+h+0.002, 0, w*0.92, 0.007, 0.014)
	ms.metal.addBox(w*0.18+rng.rangeF(-0.02, 0.02), baseY+h+0.008, 0, 0.018, 0.010, 0.012)

	// Top reinforced webbing grab handle
	ms.trim.addTube([]mmdkVec3{
		mmdkV3(-0.055, baseY+h-0.004, -0.01),
		mmdkV3(-0.050, baseY+h+0.034, -0.01),
		mmdkV3(0.050, baseY+h+0.034, -0.01),
		mmdkV3(0.055, baseY+h-0.004, -0.01),
	}, 0.007, 10)

	// Side D-rings on left side
	for _, dy := range []float64{baseY + h*0.30, baseY + h*0.72} {
		ms.trim.addBox(-w*0.5-0.004, dy, 0, 0.008, 0.024, 0.026)
		ms.metal.addCylinder(-w*0.5-0.012, dy, 0, 0.011, 0.011, 0.005, 10, 'y')
	}

	// Right-side mounted tourniquet clip & windlass rod holster
	tqX := w*0.5 + 0.018
	ms.trim.addBox(tqX, baseY+h*0.48, 0, 0.026, 0.125, 0.034)
	ms.trim.addBox(tqX, baseY+h*0.64, 0, 0.032, 0.018, 0.042)
	ms.trim.addBox(tqX, baseY+h*0.32, 0, 0.032, 0.018, 0.042)
	ms.metal.addCylinder(tqX+0.012, baseY+h*0.48, 0, 0.0055, 0.0055, 0.115, 10, 'y')
	ms.emblem.addBox(tqX+0.014, baseY+h*0.74, 0, 0.006, 0.018, 0.022)

	// Front flap (hinged forward at bottom edge when open)
	if opts.Open {
		ms.setTransform(mmdkRotX(mmdkV3(0, baseY+0.012, d*0.5), 82.0*math.Pi/180.0))
		ms.caseMat.addBeveledBox(0, baseY+h*0.5, d*0.36, w*0.96, h*0.94, 0.028, 0.008)
	}
	frontZ := d*0.5 + 0.002
	// Three horizontal MOLLE webbing straps with stitched bar-tacks
	for row := 0; row < 3; row++ {
		sy := baseY + 0.038 + float64(row)*0.034
		ms.trim.addBox(0, sy, frontZ+0.003, w*0.86, 0.019, 0.006)
		for col := -2; col <= 2; col++ {
			ms.metal.addBox(float64(col)*0.040, sy, frontZ+0.0065, 0.004, 0.018, 0.002)
		}
	}
	// Upper Velcro morale patch panel with matte medical emblem
	patchY := baseY + h*0.74
	ms.trim.addBox(0, patchY, frontZ+0.003, 0.092, 0.068, 0.006)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0, patchY, frontZ+0.006), 'z', 0.056, 0.006)
	ms.clearTransform()
}

func mmdkBuildScifi(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	w, d, h := 0.36, 0.18, 0.44

	// Chamfered armored base plinth grounded at y=0
	ms.trim.addBeveledBox(0, 0.022, 0, w*0.96, 0.044, d*1.04, 0.008)

	// Main armored dispenser pod housing
	ms.caseMat.addBeveledBox(0, 0.044+h*0.44, -0.015, w*0.88, h*0.88, d*0.76, 0.016)

	// Armored side wing fins
	for _, sx := range []float64{-1, 1} {
		ms.trim.addBeveledBox(sx*(w*0.46), 0.044+h*0.44, 0.005, 0.036, h*0.74, d*0.88, 0.006)
		ms.metal.addCylinder(sx*(w*0.49), 0.044+h*0.74, 0.02, 0.009, 0.009, 0.018, 10, 'x')
		ms.metal.addCylinder(sx*(w*0.49), 0.044+h*0.18, 0.02, 0.009, 0.009, 0.018, 10, 'x')
	}

	// Ergonomic top carry / dock grip
	topY := 0.044 + h*0.88
	ms.trim.addBox(-0.085, topY+0.022, -0.01, 0.024, 0.044, 0.044)
	ms.trim.addBox(0.085, topY+0.022, -0.01, 0.024, 0.044, 0.044)
	ms.metal.addCylinder(0, topY+0.042, -0.01, 0.013, 0.013, 0.17, 12, 'x')

	// Central recessed health-vial bay (3 glowing cyan/green vials)
	bayY := 0.044 + h*0.40
	ms.trim.addBox(0, bayY, 0.050, w*0.64, h*0.36, 0.012)
	for i := -1; i <= 1; i++ {
		vx := float64(i) * 0.068
		vz := 0.068
		vialH := 0.115 + rng.rangeF(-0.004, 0.004)
		// Outer glass cylinder
		ms.vial.addCylinder(vx, bayY, vz, 0.021, 0.021, vialH, 14, 'y')
		// Inner emissive bio-gel core
		ms.emissive.addCylinder(vx, bayY, vz, 0.013, 0.013, vialH*0.78, 12, 'y')
		// Chrome top & bottom vial caps
		ms.metal.addCylinder(vx, bayY+vialH*0.5+0.008, vz, 0.023, 0.020, 0.016, 12, 'y')
		ms.metal.addCylinder(vx, bayY-vialH*0.5-0.008, vz, 0.020, 0.023, 0.016, 12, 'y')
	}

	// Upper digital vitals screen & emissive status bars
	scrY := 0.044 + h*0.72
	ms.trim.addBox(0, scrY, 0.056, w*0.66, 0.082, 0.020)
	ms.emissive.addBox(-0.032, scrY+0.012, 0.068, 0.115, 0.014, 0.004)
	ms.emissive.addBox(-0.045, scrY-0.014, 0.068, 0.088, 0.010, 0.004)
	// Medical emblem beside vitals readout
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0.072, scrY, 0.066), 'z', 0.054, 0.007)

	// Lower dispensing port & status strip
	ms.trim.addBox(0, 0.044+h*0.12, 0.058, w*0.52, 0.042, 0.018)
	ms.emissive.addBox(0, 0.044+h*0.12, 0.069, w*0.36, 0.008, 0.004)

	// Armored front protective visor (hinged upward when open, seated over bay when closed)
	if opts.Open {
		ms.setTransform(mmdkRotX(mmdkV3(0, bayY+h*0.18, 0.078), -78.0*math.Pi/180.0))
	}
	ms.vial.addBox(0, bayY, 0.094, w*0.58, h*0.30, 0.008)
	ms.trim.addBox(-w*0.29, bayY, 0.094, 0.014, h*0.32, 0.014)
	ms.trim.addBox(w*0.29, bayY, 0.094, 0.014, h*0.32, 0.014)
	ms.clearTransform()
}

func mmdkBuildOpen(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	// Slightly wider classic first-aid steel case designed for rich open-box presentation.
	w, d, baseH, lidH := 0.36, 0.25, 0.105, 0.044
	footH := 0.008
	wall := 0.012
	floorT := 0.012

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.trim.addCylinder(sx*(w*0.5-0.028), footH*0.5, sz*(d*0.5-0.024), 0.014, 0.016, footH, 10, 'y')
		}
	}

	ms.caseMat.addHollowBox(0, footH, 0, w, baseH, d, wall, floorT)
	mmdkAddInteriorSupplies(ms, footH+floorT, w-2*wall, d-2*wall, baseH-floorT, rng)
	ms.trim.addBox(0, footH+baseH, 0, w+0.003, 0.006, d+0.003)

	hingeY := footH + baseH
	hingeZ := -d * 0.5
	for _, hx := range []float64{-w * 0.30, w * 0.30} {
		ms.metal.addCylinder(hx, hingeY, hingeZ-0.004, 0.0065, 0.0065, 0.038, 10, 'x')
		ms.metal.addBox(hx, hingeY-0.012, hingeZ-0.002, 0.032, 0.016, 0.004)
	}
	for _, lx := range []float64{-w * 0.30, w * 0.30} {
		ms.metal.addBox(lx, footH+baseH*0.72, d*0.5+0.005, 0.028, 0.026, 0.010)
	}

	if opts.Open {
		ms.setTransform(mmdkRotX(mmdkV3(0, hingeY, hingeZ), -105.0*math.Pi/180.0))
	}
	lidCY := hingeY + lidH*0.5 + 0.002
	ms.caseMat.addBeveledBox(0, lidCY, 0, w+0.004, lidH, d+0.004, 0.010)
	plaqueY := hingeY + lidH + 0.002
	ms.trim.addBox(0, plaqueY+0.002, 0, 0.132, 0.004, 0.132)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0, plaqueY+0.004, 0), 'y', 0.102, 0.008)

	for _, lx := range []float64{-w * 0.30, w * 0.30} {
		ms.metal.addBox(lx, lidCY-0.004, d*0.5+0.008, 0.024, 0.024, 0.010)
	}
	// Interior lid sterile bandage pack & scissors
	ms.gauze.addBox(-0.04, hingeY+0.004, 0, 0.15, 0.014, 0.11)
	ms.metal.addCylinder(0.085, hingeY+0.004, 0, 0.004, 0.004, 0.10, 8, 'z')
	ms.trim.addBox(0, hingeY+0.001, 0, w*0.72, 0.004, 0.020)

	// Carry handle
	handleZ := d*0.5 + 0.010
	handleY := lidCY + lidH*0.20
	ms.metal.addTube([]mmdkVec3{
		mmdkV3(-0.058, handleY, handleZ+0.004),
		mmdkV3(-0.054, handleY, handleZ+0.032),
		mmdkV3(0.054, handleY, handleZ+0.032),
		mmdkV3(0.058, handleY, handleZ+0.004),
	}, 0.0055, 10)
	ms.trim.addCylinder(0, handleY, handleZ+0.032, 0.0095, 0.0095, 0.076, 12, 'x')
	ms.clearTransform()
}

func mmdkBuildAED(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	w, d, h := 0.30, 0.11, 0.27
	baseY := 0.010

	// Protective rubber corner bumpers (bottom two ground at y=0)
	for _, sx := range []float64{-1, 1} {
		ms.trim.addBeveledBox(sx*(w*0.44), baseY+0.022, 0, 0.052, 0.064, d+0.014, 0.008)
		ms.trim.addBeveledBox(sx*(w*0.44), baseY+h-0.028, 0, 0.052, 0.064, d+0.014, 0.008)
	}

	// Main AED high-visibility housing
	ms.caseMat.addBeveledBox(0, baseY+h*0.5, 0, w, h, d, 0.014)

	// Top integrated arch carry handle
	topY := baseY + h
	ms.trim.addBox(-0.070, topY+0.022, 0, 0.026, 0.044, 0.034)
	ms.trim.addBox(0.070, topY+0.022, 0, 0.026, 0.044, 0.034)
	ms.trim.addBeveledBox(0, topY+0.046, 0, 0.168, 0.024, 0.038, 0.005)

	// Front control & status face
	frontZ := d * 0.5
	// Emissive readiness status LED + speaker grille
	ms.emissive.addCylinder(w*0.30, baseY+h*0.82, frontZ+0.004, 0.011, 0.011, 0.008, 12, 'z')
	ms.trim.addBox(-w*0.28, baseY+h*0.82, frontZ+0.003, 0.055, 0.028, 0.006)
	// Illuminated Shock button
	ms.emblem.addCylinder(0, baseY+h*0.26, frontZ+0.007, 0.028, 0.024, 0.014, 16, 'z')
	ms.emissive.addCylinder(0, baseY+h*0.26, frontZ+0.014, 0.015, 0.015, 0.003, 14, 'z')

	// Coiled electrode cable along right side + two electrode pads
	coilPts := make([]mmdkVec3, 28)
	for i := 0; i < len(coilPts); i++ {
		t := float64(i) / float64(len(coilPts)-1)
		ang := t * 4.0 * 2.0 * math.Pi
		cx := w*0.5 + 0.022 + 0.010*math.Cos(ang)
		cy := baseY + h*0.76 - t*h*0.52
		cz := 0.010*math.Sin(ang) + rng.rangeF(-0.001, 0.001)
		coilPts[i] = mmdkV3(cx, cy, cz)
	}
	ms.trim.addTube(coilPts, 0.0042, 8)
	// Electrode pads clipped to side/back
	ms.gauze.addBox(w*0.5+0.018, baseY+h*0.22, -0.020, 0.010, 0.072, 0.056)
	ms.gauze.addBox(w*0.5+0.018, baseY+h*0.22, 0.026, 0.010, 0.072, 0.056)
	ms.metal.addCylinder(w*0.5+0.023, baseY+h*0.22, -0.020, 0.007, 0.007, 0.004, 10, 'x')
	ms.metal.addCylinder(w*0.5+0.023, baseY+h*0.22, 0.026, 0.007, 0.007, 0.004, 10, 'x')

	// Front cover flap (hinged downward when open)
	if opts.Open {
		ms.setTransform(mmdkRotX(mmdkV3(0, baseY+0.015, frontZ+0.008), 88.0*math.Pi/180.0))
	}
	ms.caseMat.addBeveledBox(0, baseY+h*0.54, frontZ+0.012, w*0.78, h*0.54, 0.014, 0.004)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0, baseY+h*0.56, frontZ+0.019), 'z', 0.092, 0.007)
	ms.clearTransform()
}

func mmdkBuildWallStation(ms *mmdkMeshSet, opts mmdkOptions, rng *mmdkRNG) {
	w, d, h := 0.44, 0.18, 0.52
	wall := 0.014

	// Base plinth / floor stand so it grounds cleanly at y=0
	ms.trim.addBox(0, 0.012, 0, w+0.024, 0.024, d+0.010)
	baseY := 0.024

	// Wall mounting flanges along back left/right
	for _, sx := range []float64{-1, 1} {
		ms.metal.addBox(sx*(w*0.5+0.018), baseY+h*0.5, -d*0.5+0.006, 0.036, h*0.86, 0.008)
		for _, fy := range []float64{baseY + h*0.18, baseY + h*0.82} {
			ms.trim.addCylinder(sx*(w*0.5+0.020), fy, -d*0.5+0.012, 0.007, 0.007, 0.006, 8, 'z')
		}
	}

	// Open-front cabinet body (back, top, bottom, left, right)
	ms.caseMat.addBox(0, baseY+h*0.5, -d*0.5+wall*0.5, w, h, wall)
	ms.caseMat.addBox(0, baseY+wall*0.5, 0, w, wall, d)
	ms.caseMat.addBox(0, baseY+h-wall*0.5, 0, w, wall, d)
	ms.caseMat.addBox(-w*0.5+wall*0.5, baseY+h*0.5, 0, wall, h-2*wall, d)
	ms.caseMat.addBox(w*0.5-wall*0.5, baseY+h*0.5, 0, wall, h-2*wall, d)

	// Upper header sign bar with medical emblem and emissive status strip
	hdrY := baseY + h + 0.044
	ms.caseMat.addBeveledBox(0, hdrY, -0.01, w, 0.088, d*0.65, 0.006)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(-w*0.24, hdrY, d*0.325-0.01), 'z', 0.062, 0.007)
	ms.emissive.addBox(w*0.14, hdrY, d*0.325-0.006, w*0.42, 0.016, 0.006)

	// Two interior shelves
	shelf1Y := baseY + h*0.36
	shelf2Y := baseY + h*0.68
	ms.trim.addBox(0, shelf1Y, -0.006, w-2*wall, 0.010, d-wall-0.016)
	ms.trim.addBox(0, shelf2Y, -0.006, w-2*wall, 0.010, d-wall-0.016)

	// Bottom compartment: dual emergency eyewash squeeze bottles
	for _, bx := range []float64{-0.095, 0.095} {
		x := bx + rng.rangeF(-0.005, 0.005)
		ms.vial.addCylinder(x, baseY+wall+0.058, 0, 0.036, 0.036, 0.116, 14, 'y')
		ms.gauze.addCylinder(x, baseY+wall+0.058, 0, 0.037, 0.037, 0.048, 14, 'y')
		// Ergonomic eye-cup nozzle
		ms.trim.addCylinder(x, baseY+wall+0.128, 0, 0.016, 0.026, 0.028, 12, 'y')
	}

	// Middle shelf: rolled gauze bandages + first-aid tray
	ms.gauze.addCylinder(-0.10, shelf1Y+0.032, 0, 0.026, 0.026, 0.075, 12, 'x')
	ms.gauze.addCylinder(-0.10, shelf1Y+0.082, 0, 0.024, 0.024, 0.072, 12, 'x')
	ms.caseMat.addBox(0.08, shelf1Y+0.032, 0, 0.14, 0.054, 0.095)
	mmdkAddEmblem(ms.emblem, opts.Emblem, mmdkV3(0.08, shelf1Y+0.032, 0.048), 'z', 0.036, 0.005)

	// Upper shelf: 4 glass medicine vials
	for i := 0; i < 4; i++ {
		vx := -0.12 + float64(i)*0.08 + rng.rangeF(-0.004, 0.004)
		ms.vial.addCylinder(vx, shelf2Y+0.042, 0, 0.018, 0.018, 0.074, 12, 'y')
		ms.metal.addCylinder(vx, shelf2Y+0.084, 0, 0.012, 0.012, 0.014, 10, 'y')
	}

	// Hinged front framed glass door (swings around left vertical hinge at x=-w*0.5, z=d*0.5)
	if opts.Open {
		ms.setTransform(mmdkRotY(mmdkV3(-w*0.5, baseY+h*0.5, d*0.5), -95.0*math.Pi/180.0))
	}
	doorZ := d*0.5 + 0.008
	frameT := 0.026
	// Perimeter steel door frame
	ms.caseMat.addBox(-w*0.5+frameT*0.5, baseY+h*0.5, doorZ, frameT, h, 0.016)
	ms.caseMat.addBox(w*0.5-frameT*0.5, baseY+h*0.5, doorZ, frameT, h, 0.016)
	ms.caseMat.addBox(0, baseY+h-frameT*0.5, doorZ, w-2*frameT, frameT, 0.016)
	ms.caseMat.addBox(0, baseY+frameT*0.5, doorZ, w-2*frameT, frameT, 0.016)
	// Translucent glass pane
	ms.vial.addBox(0, baseY+h*0.5, doorZ, w-2*frameT, h-2*frameT, 0.006)
	// Chrome door handle & latch on right stile
	ms.metal.addCylinder(w*0.5-frameT*0.5, baseY+h*0.5, doorZ+0.022, 0.0065, 0.0065, 0.095, 10, 'y')
	ms.metal.addBox(w*0.5-frameT*0.5, baseY+h*0.5+0.042, doorZ+0.014, 0.010, 0.010, 0.018)
	ms.metal.addBox(w*0.5-frameT*0.5, baseY+h*0.5-0.042, doorZ+0.014, 0.010, 0.010, 0.018)
	ms.clearTransform()
}

type mmdkPalette struct {
	caseRGB     [3]float32
	caseRough   float32
	caseMetal   float32
	trimRGB     [3]float32
	emblemRGB   [3]float32
	vialRGBA    [4]float32
	emissiveRGB [3]float32
}

func mmdkResolvePalette(preset, color string) mmdkPalette {
	p := mmdkPalette{
		caseRGB:     [3]float32{0.93, 0.94, 0.95},
		caseRough:   0.26,
		caseMetal:   0.18,
		trimRGB:     [3]float32{0.18, 0.20, 0.22},
		emblemRGB:   [3]float32{0.82, 0.11, 0.14},
		vialRGBA:    [4]float32{0.82, 0.48, 0.16, 0.72},
		emissiveRGB: [3]float32{0.18, 0.92, 0.45},
	}

	switch color {
	case "red":
		p.caseRGB = [3]float32{0.76, 0.13, 0.14}
		p.emblemRGB = [3]float32{0.96, 0.96, 0.96}
	case "olive":
		p.caseRGB = [3]float32{0.30, 0.35, 0.22}
		p.caseRough = 0.78
		p.caseMetal = 0.02
		p.trimRGB = [3]float32{0.17, 0.19, 0.13}
		p.emblemRGB = [3]float32{0.72, 0.16, 0.16}
	case "yellow":
		p.caseRGB = [3]float32{0.92, 0.74, 0.10}
		p.caseRough = 0.32
		p.caseMetal = 0.08
		p.trimRGB = [3]float32{0.14, 0.15, 0.16}
		p.emblemRGB = [3]float32{0.84, 0.12, 0.14}
	case "scifi":
		p.caseRGB = [3]float32{0.18, 0.22, 0.28}
		p.caseRough = 0.30
		p.caseMetal = 0.45
		p.trimRGB = [3]float32{0.10, 0.13, 0.17}
		p.emblemRGB = [3]float32{0.16, 0.90, 0.56}
		p.vialRGBA = [4]float32{0.20, 0.88, 0.96, 0.68}
		p.emissiveRGB = [3]float32{0.15, 0.95, 0.85}
	}

	if preset == "scifi" && color != "scifi" {
		p.vialRGBA = [4]float32{0.20, 0.88, 0.96, 0.68}
		p.emissiveRGB = [3]float32{0.15, 0.95, 0.85}
	}
	if preset == "wallstation" && color != "scifi" {
		p.vialRGBA = [4]float32{0.76, 0.88, 0.92, 0.55}
	}
	return p
}

func mmdkBuildScene(opts mmdkOptions) (*scenemodel.Built, mmdkReport, error) {
	ms := mmdkNewMeshSet()
	rng := mmdkNewRNG(opts.Seed)

	switch opts.Preset {
	case "classic":
		mmdkBuildClassic(ms, opts, rng)
	case "military":
		mmdkBuildMilitary(ms, opts, rng)
	case "scifi":
		mmdkBuildScifi(ms, opts, rng)
	case "open":
		mmdkBuildOpen(ms, opts, rng)
	case "aed":
		mmdkBuildAED(ms, opts, rng)
	case "wallstation":
		mmdkBuildWallStation(ms, opts, rng)
	default:
		return nil, mmdkReport{}, fmt.Errorf("gen mesh medkit: unsupported style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}
	sc := float32(opts.Scale)
	yOff := float32(minY)
	for _, sub := range ms.all() {
		for i, v := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: v.X * sc,
				Y: (v.Y - yOff) * sc,
				Z: v.Z * sc,
			}
		}
	}

	pal := mmdkResolvePalette(opts.Preset, opts.Color)
	matDefs := []struct {
		sub *mmdkSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.caseMat,
			mat: scenemodel.Material{
				Name:      "medkit_case",
				BaseColor: math3d.Vec4{X: pal.caseRGB[0], Y: pal.caseRGB[1], Z: pal.caseRGB[2], W: 1.0},
				Roughness: pal.caseRough,
				Metallic:  pal.caseMetal,
			},
		},
		{
			sub: ms.trim,
			mat: scenemodel.Material{
				Name:      "medkit_trim",
				BaseColor: math3d.Vec4{X: pal.trimRGB[0], Y: pal.trimRGB[1], Z: pal.trimRGB[2], W: 1.0},
				Roughness: 0.72,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.emblem,
			mat: scenemodel.Material{
				Name:      "medkit_emblem",
				BaseColor: math3d.Vec4{X: pal.emblemRGB[0], Y: pal.emblemRGB[1], Z: pal.emblemRGB[2], W: 1.0},
				Roughness: 0.32,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name:      "medkit_metal",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.82, Z: 0.85, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.90,
			},
		},
		{
			sub: ms.gauze,
			mat: scenemodel.Material{
				Name:      "medkit_gauze",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.90, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.vial,
			mat: scenemodel.Material{
				Name:      "medkit_vial",
				BaseColor: math3d.Vec4{X: pal.vialRGBA[0], Y: pal.vialRGBA[1], Z: pal.vialRGBA[2], W: pal.vialRGBA[3]},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name:      "medkit_emissive",
				BaseColor: math3d.Vec4{X: pal.emissiveRGB[0], Y: pal.emissiveRGB[1], Z: pal.emissiveRGB[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.emissiveRGB[0] * 1.5, Y: pal.emissiveRGB[1] * 1.5, Z: pal.emissiveRGB[2] * 1.5},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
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
	node := scene3d.NewNode("medkit")
	if err := root.AddChild(node); err != nil {
		return nil, mmdkReport{}, fmt.Errorf("gen mesh medkit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"medkit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "medkit",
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

	rep := mmdkReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Emblem:    opts.Emblem,
		Scale:     opts.Scale,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmdkCleanVec3(bMin),
		BoundsMax: mmdkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmdkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mmdkWriteGLB(outPath string, opts mmdkOptions) (mmdkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmdkReport{}, errors.New("gen mesh medkit: output path is required")
	}

	built, rep, err := mmdkBuildScene(opts)
	if err != nil {
		return mmdkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmdkReport{}, fmt.Errorf("gen mesh medkit: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmdkReport{}, fmt.Errorf("gen mesh medkit: mkdir: %w", err)
	}
	if err := mmdkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmdkReport{}, fmt.Errorf("gen mesh medkit: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmdkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmedkit-*.tmp")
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
