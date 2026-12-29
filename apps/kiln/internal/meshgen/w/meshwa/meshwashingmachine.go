package meshwa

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
	mwsmDefaultPreset = "frontload"
	mwsmDefaultScale  = 1.0
	mwsmDefaultSeed   = int64(1)
)

var MeshwashingmachineCommand = &clikit.Command{
	Name:    "meshwashingmachine",
	Summary: "Generate procedural washing machine and laundromat prop GLBs (frontload, laundromat, stacked, topload, vintage, abandoned)",
	Define:  mwsmDefine,
}

type mwsmOptions struct {
	preset string
	scale  float64
	open   bool
	basket bool
	lit    bool
	color  string
	seed   int64
}

type mwsmReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Color       string     `json:"color"`
	Scale       float64    `json:"scale"`
	Open        bool       `json:"open"`
	Basket      bool       `json:"basket"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mwsmResult struct {
	clikit.Result
	mwsmReport
}

func mwsmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		basket  bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwsmDefaultPreset, "washing machine `style`: frontload, laundromat, stacked, topload, vintage, or abandoned")
	fs.Float64Var(&scale, "scale", mwsmDefaultScale, "uniform `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: open porthole door or top lid to reveal stainless inner drum")
	fs.BoolVar(&basket, "basket", false, "include plastic laundry basket and detergent jug prop")
	fs.BoolVar(&lit, "lit", true, "include glowing LED cycle timer display")
	fs.StringVar(&color, "color", "", "cabinet finish `color`: white, silver, black, mint, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwsmDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh washingmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh washingmachine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "frontload", "laundromat", "stacked", "topload", "vintage", "abandoned":
		default:
			return clikit.Usagef("-style must be frontload, laundromat, stacked, topload, vintage, or abandoned, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "white", "silver", "black", "mint", "rusted":
		default:
			return clikit.Usagef("-color must be white, silver, black, mint, or rusted, got %q", color)
		}

		opts := mwsmOptions{
			preset: preset,
			scale:  scale,
			open:   open,
			basket: basket,
			lit:    lit,
			color:  color,
			seed:   seed,
		}

		rep, err := mwsmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwsmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwashingmachine"},
			mwsmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, open=%t, basket=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Open, rep.Basket, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mwsmRNG struct {
	state uint64
}

func mwsmNewRNG(seed int64) *mwsmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mwsmRNG{state: s}
}

func (r *mwsmRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwsmRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mwsmRNG) floatRange(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Geometry builder
// -----------------------------------------------------------------------------

type mwsmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwsmBuilders struct {
	cabinet   *mwsmSubmesh
	chrome    *mwsmSubmesh
	glass     *mwsmSubmesh
	drum      *mwsmSubmesh
	rubber    *mwsmSubmesh
	led       *mwsmSubmesh
	basket    *mwsmSubmesh
	detergent *mwsmSubmesh
}

func mwsmNewBuilders() *mwsmBuilders {
	return &mwsmBuilders{
		cabinet:   &mwsmSubmesh{},
		chrome:    &mwsmSubmesh{},
		glass:     &mwsmSubmesh{},
		drum:      &mwsmSubmesh{},
		rubber:    &mwsmSubmesh{},
		led:       &mwsmSubmesh{},
		basket:    &mwsmSubmesh{},
		detergent: &mwsmSubmesh{},
	}
}

func (b *mwsmBuilders) all() []*mwsmSubmesh {
	return []*mwsmSubmesh{b.cabinet, b.chrome, b.glass, b.drum, b.rubber, b.led, b.basket, b.detergent}
}

type mwsmXform func([3]float64) [3]float64

func mwsmIdentity(p [3]float64) [3]float64 { return p }

func mwsmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwsmAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mwsmScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mwsmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwsmNorm3(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mwsmRotateYAt(pivot [3]float64, angleRad float64) mwsmXform {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	return func(p [3]float64) [3]float64 {
		dx := p[0] - pivot[0]
		dz := p[2] - pivot[2]
		return [3]float64{
			pivot[0] + dx*c + dz*s,
			p[1],
			pivot[2] - dx*s + dz*c,
		}
	}
}

func mwsmRotateXAt(pivot [3]float64, angleRad float64) mwsmXform {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	return func(p [3]float64) [3]float64 {
		dy := p[1] - pivot[1]
		dz := p[2] - pivot[2]
		return [3]float64{
			p[0],
			pivot[1] + dy*c - dz*s,
			pivot[2] + dy*s + dz*c,
		}
	}
}

func mwsmRotateZAt(pivot [3]float64, angleRad float64) mwsmXform {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	return func(p [3]float64) [3]float64 {
		dx := p[0] - pivot[0]
		dy := p[1] - pivot[1]
		return [3]float64{
			pivot[0] + dx*c - dy*s,
			pivot[1] + dx*s + dy*c,
			p[2],
		}
	}
}

func mwsmCompose(first, second mwsmXform) mwsmXform {
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return func(p [3]float64) [3]float64 {
		return second(first(p))
	}
}

func (m *mwsmSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwsmSubmesh) addQuad(p0, p1, p2, p3 [3]float64) {
	n := mwsmNorm3(mwsmCross3(mwsmSub3(p1, p0), mwsmSub3(p2, p0)))
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, 1, 0)
	i2 := m.addVertex(p2, n, 1, 1)
	i3 := m.addVertex(p3, n, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mwsmSubmesh) addBoxXform(cx, cy, cz, sx, sy, sz float64, xf mwsmXform) {
	if xf == nil {
		xf = mwsmIdentity
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8][3]float64{
		xf([3]float64{cx - hx, cy - hy, cz - hz}), // 0: ---
		xf([3]float64{cx + hx, cy - hy, cz - hz}), // 1: +--
		xf([3]float64{cx + hx, cy + hy, cz - hz}), // 2: ++-
		xf([3]float64{cx - hx, cy + hy, cz - hz}), // 3: -+-
		xf([3]float64{cx - hx, cy - hy, cz + hz}), // 4: --+
		xf([3]float64{cx + hx, cy - hy, cz + hz}), // 5: +-+
		xf([3]float64{cx + hx, cy + hy, cz + hz}), // 6: +++
		xf([3]float64{cx - hx, cy + hy, cz + hz}), // 7: -++
	}
	// +Z front
	m.addQuad(c[4], c[5], c[6], c[7])
	// -Z back
	m.addQuad(c[1], c[0], c[3], c[2])
	// +X right
	m.addQuad(c[5], c[1], c[2], c[6])
	// -X left
	m.addQuad(c[0], c[4], c[7], c[3])
	// +Y top
	m.addQuad(c[7], c[6], c[2], c[3])
	// -Y bottom
	m.addQuad(c[0], c[1], c[5], c[4])
}

func (m *mwsmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxXform(cx, cy, cz, sx, sy, sz, nil)
}

func (m *mwsmSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool, xf mwsmXform) {
	if segs < 6 {
		segs = 6
	}
	if xf == nil {
		xf = mwsmIdentity
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := xf([3]float64{cx + r0*c0, y0, cz + r0*s0})
		p1 := xf([3]float64{cx + r0*c1, y0, cz + r0*s1})
		p2 := xf([3]float64{cx + r1*c1, y1, cz + r1*s1})
		p3 := xf([3]float64{cx + r1*c0, y1, cz + r1*s0})
		// Outward winding around Y (a increases from +X toward +Z): p0 -> p3 -> p2 -> p1
		m.addQuad(p0, p3, p2, p1)
	}
	if capBot && r0 > 1e-6 {
		center := xf([3]float64{cx, y0, cz})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf([3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)})
			p1 := xf([3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)})
			n := mwsmNorm3(mwsmCross3(mwsmSub3(p0, center), mwsmSub3(p1, center)))
			ic := m.addVertex(center, n, 0.5, 0.5)
			i0 := m.addVertex(p0, n, 0, 0)
			i1 := m.addVertex(p1, n, 1, 0)
			m.indices = append(m.indices, ic, i0, i1)
		}
	}
	if capTop && r1 > 1e-6 {
		center := xf([3]float64{cx, y1, cz})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf([3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)})
			p1 := xf([3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)})
			n := mwsmNorm3(mwsmCross3(mwsmSub3(p1, center), mwsmSub3(p0, center)))
			ic := m.addVertex(center, n, 0.5, 0.5)
			i1 := m.addVertex(p1, n, 1, 0)
			i0 := m.addVertex(p0, n, 0, 0)
			m.indices = append(m.indices, ic, i1, i0)
		}
	}
}

func (m *mwsmSubmesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, capBack, capFront bool, xf mwsmXform) {
	if segs < 6 {
		segs = 6
	}
	if xf == nil {
		xf = mwsmIdentity
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := xf([3]float64{cx + r0*c0, cy + r0*s0, z0})
		p1 := xf([3]float64{cx + r0*c1, cy + r0*s1, z0})
		p2 := xf([3]float64{cx + r1*c1, cy + r1*s1, z1})
		p3 := xf([3]float64{cx + r1*c0, cy + r1*s0, z1})
		// Outward around Z: (c1-c0, s1-s0, 0) x (0, 0, z1-z0) = (+s, -c, 0) -> reverse to p0, p3, p2, p1 for outward?
		// Let's check: at a=0, p0=(r,0,z0), p1=(r,da,z0), p3=(r,0,z1).
		// (p3-p0) x (p1-p0) = (0,0,dz) x (0,da,0) = (-dz*da, 0, 0) inward!
		// So (p1-p0) x (p3-p0) = (+dz*da, 0, 0) outward! -> quad(p0, p1, p2, p3).
		m.addQuad(p0, p1, p2, p3)
	}
	if capBack && r0 > 1e-6 {
		center := xf([3]float64{cx, cy, z0})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf([3]float64{cx + r0*math.Cos(a0), cy + r0*math.Sin(a0), z0})
			p1 := xf([3]float64{cx + r0*math.Cos(a1), cy + r0*math.Sin(a1), z0})
			n := mwsmNorm3(mwsmCross3(mwsmSub3(p1, center), mwsmSub3(p0, center)))
			ic := m.addVertex(center, n, 0.5, 0.5)
			i1 := m.addVertex(p1, n, 1, 0)
			i0 := m.addVertex(p0, n, 0, 0)
			m.indices = append(m.indices, ic, i1, i0)
		}
	}
	if capFront && r1 > 1e-6 {
		center := xf([3]float64{cx, cy, z1})
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := xf([3]float64{cx + r1*math.Cos(a0), cy + r1*math.Sin(a0), z1})
			p1 := xf([3]float64{cx + r1*math.Cos(a1), cy + r1*math.Sin(a1), z1})
			n := mwsmNorm3(mwsmCross3(mwsmSub3(p0, center), mwsmSub3(p1, center)))
			ic := m.addVertex(center, n, 0.5, 0.5)
			i0 := m.addVertex(p0, n, 0, 0)
			i1 := m.addVertex(p1, n, 1, 0)
			m.indices = append(m.indices, ic, i0, i1)
		}
	}
}

func (m *mwsmSubmesh) addCylinderAxis(a, b [3]float64, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 6 {
		segs = 6
	}
	axis := mwsmSub3(b, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 {
		return
	}
	w := mwsmScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mwsmNorm3(mwsmCross3(ref, w))
	v := mwsmCross3(w, u)

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return mwsmAdd3(base, mwsmAdd3(mwsmScale3(u, r*c), mwsmScale3(v, r*s)))
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := ringPt(a, r0, a0)
		p1 := ringPt(a, r0, a1)
		p2 := ringPt(b, r1, a1)
		p3 := ringPt(b, r1, a0)
		m.addQuad(p0, p1, p2, p3)
	}
	if capA && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := ringPt(a, r0, a0)
			p1 := ringPt(a, r0, a1)
			n := mwsmScale3(w, -1)
			ic := m.addVertex(a, n, 0.5, 0.5)
			i1 := m.addVertex(p1, n, 1, 0)
			i0 := m.addVertex(p0, n, 0, 0)
			m.indices = append(m.indices, ic, i1, i0)
		}
	}
	if capB && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := ringPt(b, r1, a0)
			p1 := ringPt(b, r1, a1)
			ic := m.addVertex(b, w, 0.5, 0.5)
			i0 := m.addVertex(p0, w, 0, 0)
			i1 := m.addVertex(p1, w, 1, 0)
			m.indices = append(m.indices, ic, i0, i1)
		}
	}
}

func (m *mwsmSubmesh) addRingZ(cx, cy, z0, z1, rInner, rOuter float64, segs int, xf mwsmXform) {
	if segs < 8 {
		segs = 8
	}
	if xf == nil {
		xf = mwsmIdentity
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0b := xf([3]float64{cx + rOuter*c0, cy + rOuter*s0, z0})
		o1b := xf([3]float64{cx + rOuter*c1, cy + rOuter*s1, z0})
		o1f := xf([3]float64{cx + rOuter*c1, cy + rOuter*s1, z1})
		o0f := xf([3]float64{cx + rOuter*c0, cy + rOuter*s0, z1})

		i0b := xf([3]float64{cx + rInner*c0, cy + rInner*s0, z0})
		i1b := xf([3]float64{cx + rInner*c1, cy + rInner*s1, z0})
		i1f := xf([3]float64{cx + rInner*c1, cy + rInner*s1, z1})
		i0f := xf([3]float64{cx + rInner*c0, cy + rInner*s0, z1})

		// Outer wall
		m.addQuad(o0b, o1b, o1f, o0f)
		// Inner wall (facing inward)
		m.addQuad(i1b, i0b, i0f, i1f)
		// Front face (+Z)
		m.addQuad(i0f, o0f, o1f, i1f)
		// Back face (-Z)
		m.addQuad(o0b, i0b, i1b, o1b)
	}
}

func (m *mwsmSubmesh) addRingY(cx, y0, y1, cz, rInner0, rOuter0, rInner1, rOuter1 float64, segs int, xf mwsmXform) {
	if segs < 8 {
		segs = 8
	}
	if xf == nil {
		xf = mwsmIdentity
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o0b := xf([3]float64{cx + rOuter0*c0, y0, cz + rOuter0*s0})
		o1b := xf([3]float64{cx + rOuter0*c1, y0, cz + rOuter0*s1})
		o1t := xf([3]float64{cx + rOuter1*c1, y1, cz + rOuter1*s1})
		o0t := xf([3]float64{cx + rOuter1*c0, y1, cz + rOuter1*s0})

		i0b := xf([3]float64{cx + rInner0*c0, y0, cz + rInner0*s0})
		i1b := xf([3]float64{cx + rInner0*c1, y0, cz + rInner0*s1})
		i1t := xf([3]float64{cx + rInner1*c1, y1, cz + rInner1*s1})
		i0t := xf([3]float64{cx + rInner1*c0, y1, cz + rInner1*s0})

		// Outer wall
		m.addQuad(o0b, o0t, o1t, o1b)
		// Inner wall
		m.addQuad(i1b, i1t, i0t, i0b)
		// Top rim
		m.addQuad(o0t, i0t, i1t, o1t)
		// Bottom rim
		m.addQuad(i0b, o0b, o1b, i1b)
	}
}

func (m *mwsmSubmesh) addDomeZ(cx, cy, zBase, radius, depth float64, rings, segs int, xf mwsmXform) {
	if rings < 2 {
		rings = 2
	}
	if segs < 8 {
		segs = 8
	}
	if xf == nil {
		xf = mwsmIdentity
	}
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		phi0 := t0 * math.Pi * 0.5
		phi1 := t1 * math.Pi * 0.5
		rad0 := radius * math.Cos(phi0)
		rad1 := radius * math.Cos(phi1)
		z0 := zBase + depth*math.Sin(phi0)
		z1 := zBase + depth*math.Sin(phi1)

		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := xf([3]float64{cx + rad0*c0, cy + rad0*s0, z0})
			p1 := xf([3]float64{cx + rad0*c1, cy + rad0*s1, z0})
			p2 := xf([3]float64{cx + rad1*c1, cy + rad1*s1, z1})
			p3 := xf([3]float64{cx + rad1*c0, cy + rad1*s0, z1})
			if r == rings-1 {
				apex := xf([3]float64{cx, cy, zBase + depth})
				n := mwsmNorm3(mwsmCross3(mwsmSub3(p1, p0), mwsmSub3(apex, p0)))
				i0 := m.addVertex(p0, n, 0, 0)
				i1 := m.addVertex(p1, n, 1, 0)
				ia := m.addVertex(apex, n, 0.5, 1)
				m.indices = append(m.indices, i0, i1, ia)
			} else {
				m.addQuad(p0, p1, p2, p3)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared washing machine sub-assemblies
// -----------------------------------------------------------------------------

// mwsmAddFrontLoadUnit adds a complete front-loading washing machine unit centered
// horizontally at (ox, oz) with feet resting on baseY.
func mwsmAddFrontLoadUnit(
	b *mwsmBuilders,
	ox, baseY, oz float64,
	w, h, d float64,
	doorOpenAngle float64,
	isDryer bool,
	isCommercial bool,
	isAbandoned bool,
	lit bool,
	rng *mwsmRNG,
) {
	footH := 0.025
	cabY0 := baseY + footH
	cabH := h - footH
	cabCy := cabY0 + cabH*0.5

	// 4 rubber leveling feet.
	footInsetX := w*0.5 - 0.06
	footInsetZ := d*0.5 - 0.06
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.rubber.addCylinderY(ox+sx*footInsetX, baseY, cabY0+0.004, oz+sz*footInsetZ, 0.024, 0.020, 10, true, true, nil)
		}
	}

	// Main steel cabinet shell (recessed slightly at bottom toe-kick, beveled top lid).
	panelH := 0.14
	bodyH := cabH - panelH
	b.cabinet.addBox(ox, cabY0+bodyH*0.5, oz-0.005, w, bodyH, d-0.01)
	// Upper fascia housing.
	b.cabinet.addBox(ox, cabY0+bodyH+panelH*0.5, oz, w, panelH, d)
	// Top countertop overhang plate.
	b.cabinet.addBox(ox, baseY+h-0.012, oz+0.004, w+0.008, 0.024, d+0.012)

	// Side vertical seam grooves / trim strips.
	b.chrome.addBox(ox-w*0.5-0.001, cabCy, oz, 0.002, cabH*0.92, 0.008)
	b.chrome.addBox(ox+w*0.5+0.001, cabCy, oz, 0.002, cabH*0.92, 0.008)

	// Bottom front lint/drain filter access flap.
	b.cabinet.addBox(ox+w*0.28, cabY0+0.055, oz+d*0.5+0.002, 0.11, 0.075, 0.006)
	b.rubber.addBox(ox+w*0.28, cabY0+0.055, oz+d*0.5+0.005, 0.095, 0.004, 0.004)

	// Rear water intake & drain hose stubs.
	b.rubber.addCylinderZ(ox-w*0.22, cabY0+0.12, oz-d*0.5-0.035, oz-d*0.5, 0.014, 0.014, 8, true, false, nil)
	b.rubber.addCylinderZ(ox+w*0.22, cabY0+0.20, oz-d*0.5-0.030, oz-d*0.5, 0.012, 0.012, 8, true, false, nil)

	// Upper control fascia details (zFront = oz + d*0.5).
	zFront := oz + d*0.5
	fasciaCy := cabY0 + bodyH + panelH*0.5

	// Dark control bezel strip across upper front.
	b.rubber.addBox(ox+w*0.08, fasciaCy, zFront+0.003, w*0.76, panelH*0.66, 0.008)

	// Slide-out detergent drawer on left (skipped on dryer).
	if !isDryer {
		drawerPull := 0.008
		drawerTilt := 0.0
		if isAbandoned {
			drawerPull = 0.085
			drawerTilt = 0.12
		}
		dXf := mwsmRotateZAt([3]float64{ox - w*0.30, fasciaCy, zFront}, drawerTilt)
		b.cabinet.addBoxXform(ox-w*0.30, fasciaCy, zFront+drawerPull*0.5, w*0.28, panelH*0.72, 0.018+drawerPull, dXf)
		b.chrome.addBoxXform(ox-w*0.30, fasciaCy-0.016, zFront+drawerPull+0.012, w*0.18, 0.012, 0.008, dXf)
		if isAbandoned {
			// Inner soap tray compartment visible when pulled out.
			b.rubber.addBoxXform(ox-w*0.30, fasciaCy+0.004, zFront+drawerPull*0.45, w*0.24, panelH*0.46, drawerPull*0.85, dXf)
		}
	}

	// Central rotary cycle selector dial.
	dialX := ox + 0.01
	if isDryer {
		dialX = ox - 0.04
	}
	b.chrome.addCylinderZ(dialX, fasciaCy, zFront+0.005, zFront+0.024, 0.034, 0.030, 18, false, true, nil)
	b.rubber.addCylinderZ(dialX, fasciaCy, zFront+0.023, zFront+0.032, 0.024, 0.022, 16, false, true, nil)
	// Dial indicator notch.
	b.chrome.addBox(dialX, fasciaCy+0.014, zFront+0.034, 0.005, 0.014, 0.005)

	// Glowing LED timer display screen on right side of fascia.
	ledX := ox + w*0.26
	b.rubber.addBox(ledX, fasciaCy+0.006, zFront+0.006, 0.135, 0.052, 0.006)
	b.led.addBox(ledX, fasciaCy+0.006, zFront+0.010, 0.118, 0.036, 0.004)
	// Status indicator LEDs and tactile buttons underneath.
	for i := 0; i < 4; i++ {
		bx := ledX - 0.045 + float64(i)*0.030
		b.chrome.addCylinderZ(bx, fasciaCy-0.030, zFront+0.005, zFront+0.014, 0.007, 0.007, 10, false, true, nil)
	}
	if lit && !isAbandoned {
		// Power button ring glow.
		b.led.addCylinderZ(ox+w*0.41, fasciaCy, zFront+0.007, zFront+0.014, 0.009, 0.009, 10, false, true, nil)
	}

	// Porthole opening & stainless inner drum assembly.
	doorCy := cabY0 + bodyH*0.54
	outerR := math.Min(w, bodyH) * 0.37
	innerR := outerR * 0.72
	drumR := innerR * 0.98
	drumDepth := d * 0.52

	// Recessed dark rubber door boot / gasket ring seated on cabinet front.
	b.rubber.addRingZ(ox, doorCy, zFront-0.045, zFront+0.008, innerR*0.92, outerR*0.96, 28, nil)

	// Perforated stainless inner drum (hollow cylinder + rear plate + 3 tumbling baffles + dimple rings).
	b.drum.addRingZ(ox, doorCy, zFront-drumDepth, zFront-0.020, drumR-0.012, drumR, 24, nil)
	b.drum.addCylinderZ(ox, doorCy, zFront-drumDepth-0.015, zFront-drumDepth, drumR, drumR, 24, true, true, nil)
	// Center drum rear hub & spider arms.
	b.chrome.addCylinderZ(ox, doorCy, zFront-drumDepth, zFront-drumDepth+0.022, drumR*0.22, drumR*0.16, 14, false, true, nil)
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.0*math.Pi/3.0 + rng.floatRange(-0.15, 0.15)
		c, s := math.Cos(ang), math.Sin(ang)
		// Lifter baffle fin along drum inner wall.
		bx := ox + (drumR-0.026)*c
		by := doorCy + (drumR-0.026)*s
		bXf := mwsmRotateZAt([3]float64{bx, by, zFront - drumDepth*0.5}, ang)
		b.drum.addBoxXform(bx, by, zFront-drumDepth*0.52, 0.028, 0.036, drumDepth*0.76, bXf)
	}
	// Perforation rings (raised dimple studs around interior wall for visual texture).
	for ring := 0; ring < 3; ring++ {
		rz := zFront - 0.08 - float64(ring)*(drumDepth-0.14)/2.0
		for p := 0; p < 12; p++ {
			ang := float64(p) * 2.0 * math.Pi / 12.0
			px := ox + (drumR-0.013)*math.Cos(ang)
			py := doorCy + (drumR-0.013)*math.Sin(ang)
			b.chrome.addBox(px, py, rz, 0.007, 0.007, 0.007)
		}
	}

	// Door assembly (hinged on left side at ox - outerR, doorCy, zFront + 0.012).
	hingePivot := [3]float64{ox - outerR - 0.005, doorCy, zFront + 0.012}
	var doorXf mwsmXform
	if math.Abs(doorOpenAngle) > 1e-4 {
		doorXf = mwsmRotateYAt(hingePivot, -doorOpenAngle)
		if isAbandoned {
			// Sagging hinge tilt on abandoned door.
			doorXf = mwsmCompose(doorXf, mwsmRotateZAt(hingePivot, -0.14))
		}
	}

	// Hinge knuckles on left edge.
	b.chrome.addBox(ox-outerR-0.010, doorCy+0.05, zFront+0.012, 0.024, 0.036, 0.022)
	b.chrome.addBox(ox-outerR-0.010, doorCy-0.05, zFront+0.012, 0.024, 0.036, 0.022)

	// Outer chrome porthole bezel ring.
	b.chrome.addRingZ(ox, doorCy, zFront+0.004, zFront+0.036, innerR, outerR, 28, doorXf)
	// Inner rubber glass-retention ring.
	b.rubber.addRingZ(ox, doorCy, zFront+0.002, zFront+0.026, innerR*0.92, innerR+0.004, 24, doorXf)
	// Clear convex porthole glass dome (bulging outward slightly and concave bowl inside).
	b.glass.addDomeZ(ox, doorCy, zFront+0.022, innerR*0.94, 0.048, 5, 24, doorXf)
	b.glass.addDomeZ(ox, doorCy, zFront+0.018, innerR*0.90, -0.042, 4, 24, doorXf)
	// Right-side chrome door latch handle.
	b.chrome.addBoxXform(ox+outerR*0.86, doorCy, zFront+0.036, 0.034, 0.088, 0.022, doorXf)
	b.rubber.addBoxXform(ox+outerR*0.86, doorCy, zFront+0.044, 0.018, 0.064, 0.010, doorXf)

	// Commercial coin-op top box if laundromat mode.
	if isCommercial {
		boxH := 0.16
		boxY := baseY + h + boxH*0.5
		// Stainless coin-slide housing on top-right.
		b.cabinet.addBox(ox+w*0.18, boxY, oz+d*0.10, w*0.44, boxH, d*0.58)
		// Coin slide bar + quarter slots.
		b.chrome.addBox(ox+w*0.18, boxY+0.015, oz+d*0.39+0.018, 0.095, 0.028, 0.042)
		b.rubber.addBox(ox+w*0.18, boxY+0.022, oz+d*0.39+0.036, 0.072, 0.008, 0.008)
		// Lower coin vault lock + return cup.
		b.chrome.addCylinderZ(ox+w*0.18, boxY-0.038, oz+d*0.39, oz+d*0.39+0.012, 0.012, 0.012, 10, false, true, nil)
		// Top-left stainless soap dispenser tray.
		b.chrome.addBox(ox-w*0.24, baseY+h+0.028, oz+d*0.12, w*0.32, 0.056, d*0.48)
		b.rubber.addBox(ox-w*0.24, baseY+h+0.056, oz+d*0.12, w*0.26, 0.010, d*0.40)
	}
}

// mwsmAddLaundryBasket adds a ribbed oval/rectangular plastic laundry basket
// with side cutout handles and a bright detergent jug with cap and pour handle.
func mwsmAddLaundryBasket(b *mwsmBuilders, cx, baseY, cz float64, tipped bool, rng *mwsmRNG) {
	bw, bh, bd := 0.44, 0.27, 0.34
	var xf mwsmXform
	if tipped {
		// Tip the basket onto its side and rotate slightly in Y.
		rotY := rng.floatRange(0.35, 0.85)
		xf = mwsmCompose(
			mwsmRotateZAt([3]float64{cx, baseY + bh*0.5, cz}, math.Pi*0.48),
			mwsmRotateYAt([3]float64{cx, baseY + bh*0.5, cz}, rotY),
		)
	}

	// Solid bottom tray.
	b.basket.addBoxXform(cx, baseY+0.010, cz, bw*0.86, 0.020, bd*0.86, xf)
	// Four tapered slatted walls via perimeter pillars + horizontal ribs + rolled top rim.
	rimY := baseY + bh - 0.014
	// Top rolled rim (4 bars).
	b.basket.addBoxXform(cx, rimY, cz+bd*0.5, bw, 0.028, 0.024, xf)
	b.basket.addBoxXform(cx, rimY, cz-bd*0.5, bw, 0.028, 0.024, xf)
	b.basket.addBoxXform(cx-bw*0.5, rimY, cz, 0.024, 0.028, bd, xf)
	b.basket.addBoxXform(cx+bw*0.5, rimY, cz, 0.024, 0.028, bd, xf)

	// Side grip handles raised slightly on left/right rims.
	b.basket.addBoxXform(cx-bw*0.5, rimY+0.022, cz, 0.022, 0.018, bd*0.36, xf)
	b.basket.addBoxXform(cx+bw*0.5, rimY+0.022, cz, 0.022, 0.018, bd*0.36, xf)

	// Horizontal mid ribs.
	for _, frac := range []float64{0.34, 0.66} {
		ry := baseY + bh*frac
		rw := bw * (0.86 + 0.14*frac)
		rd := bd * (0.86 + 0.14*frac)
		b.basket.addBoxXform(cx, ry, cz+rd*0.5, rw, 0.018, 0.012, xf)
		b.basket.addBoxXform(cx, ry, cz-rd*0.5, rw, 0.018, 0.012, xf)
		b.basket.addBoxXform(cx-rw*0.5, ry, cz, 0.012, 0.018, rd, xf)
		b.basket.addBoxXform(cx+rw*0.5, ry, cz, 0.012, 0.018, rd, xf)
	}

	// Vertical slats along front/back and left/right walls.
	for i := 0; i <= 5; i++ {
		t := -0.44 + 0.88*float64(i)/5.0
		b.basket.addBoxXform(cx+t*bw, baseY+bh*0.5, cz+bd*0.465, 0.018, bh*0.92, 0.012, xf)
		b.basket.addBoxXform(cx+t*bw, baseY+bh*0.5, cz-bd*0.465, 0.018, bh*0.92, 0.012, xf)
	}
	for i := 0; i <= 3; i++ {
		t := -0.42 + 0.84*float64(i)/3.0
		b.basket.addBoxXform(cx-bw*0.465, baseY+bh*0.5, cz+t*bd, 0.012, bh*0.92, 0.018, xf)
		b.basket.addBoxXform(cx+bw*0.465, baseY+bh*0.5, cz+t*bd, 0.012, bh*0.92, 0.018, xf)
	}

	// Detergent jug (upright beside/inside basket, or knocked over when tipped).
	jx := cx + bw*0.22
	jy := baseY + 0.022
	jz := cz - bd*0.08
	var jXf mwsmXform
	if tipped {
		jx = cx + 0.30
		jy = baseY + 0.06
		jz = cz + 0.16
		jXf = mwsmCompose(
			mwsmRotateXAt([3]float64{jx, jy, jz}, math.Pi*0.48),
			mwsmRotateYAt([3]float64{jx, jy, jz}, -0.4),
		)
	}
	// Main jug body.
	b.detergent.addBoxXform(jx, jy+0.10, jz, 0.13, 0.20, 0.085, jXf)
	// Tapered shoulder + pouring spout cap.
	b.detergent.addBoxXform(jx-0.015, jy+0.215, jz, 0.095, 0.032, 0.072, jXf)
	b.chrome.addCylinderY(jx-0.028, jy+0.23, jy+0.275, jz, 0.024, 0.021, 12, false, true, jXf)
	// Side pouring handle loop.
	b.detergent.addBoxXform(jx+0.078, jy+0.135, jz, 0.020, 0.10, 0.026, jXf)
	b.detergent.addBoxXform(jx+0.062, jy+0.180, jz, 0.038, 0.018, 0.026, jXf)
	b.detergent.addBoxXform(jx+0.062, jy+0.090, jz, 0.038, 0.018, 0.026, jXf)
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

func mwsmBuildFrontLoad(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	w, h, d := 0.60, 0.85, 0.62
	openAng := 0.0
	if opts.open {
		openAng = 1.48 // ~85 degrees open
	}
	mwsmAddFrontLoadUnit(b, 0, 0, 0, w, h, d, openAng, false, false, false, opts.lit, rng)
	if opts.basket {
		mwsmAddLaundryBasket(b, 0, h, 0, false, rng)
	}
}

func mwsmBuildLaundromat(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	// 2 or 3 linked heavy-duty coin-op machines depending on seed (seed=1 -> 3).
	count := 3
	if rng.nextUint64()%2 == 0 {
		count = 2
	}
	unitW, unitH, unitD := 0.66, 0.90, 0.68
	gap := 0.035
	totalW := float64(count)*unitW + float64(count-1)*gap
	plinthH := 0.12

	// Shared commercial steel base plinth with kickplate.
	b.rubber.addBox(0, plinthH*0.5, -0.01, totalW+0.06, plinthH, unitD+0.04)
	b.chrome.addBox(0, plinthH-0.012, unitD*0.5+0.012, totalW+0.06, 0.024, 0.010)

	// Shared rear commercial plumbing manifold bar.
	b.chrome.addCylinderAxis(
		[3]float64{-totalW * 0.48, plinthH + unitH*0.42, -unitD*0.5 - 0.045},
		[3]float64{totalW * 0.48, plinthH + unitH*0.42, -unitD*0.5 - 0.045},
		0.020, 0.020, 12, true, true,
	)

	startX := -totalW*0.5 + unitW*0.5
	for i := 0; i < count; i++ {
		ox := startX + float64(i)*(unitW+gap)
		openAng := 0.0
		if opts.open && (i == 0 || i == count-1) {
			openAng = 1.35 + rng.floatRange(-0.1, 0.15)
		}
		mwsmAddFrontLoadUnit(b, ox, plinthH, 0, unitW, unitH, unitD, openAng, false, true, false, opts.lit, rng)
	}

	if opts.basket {
		// Place basket beside the bank on the floor (top has coin-slide boxes).
		mwsmAddLaundryBasket(b, totalW*0.5+0.28, 0, 0.06, false, rng)
	}
}

func mwsmBuildStacked(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	w, unitH, d := 0.60, 0.85, 0.62
	kitH := 0.045

	washerOpen := 0.0
	dryerOpen := 0.0
	if opts.open {
		washerOpen = 1.35
		dryerOpen = 1.15
	}

	// Lower front-load washer.
	mwsmAddFrontLoadUnit(b, 0, 0, 0, w, unitH, d, washerOpen, false, false, false, opts.lit, rng)

	// Intermediate stacking kit trim & slide-out folding shelf.
	b.rubber.addBox(0, unitH+kitH*0.5, 0, w+0.01, kitH, d+0.01)
	b.chrome.addBox(0, unitH+kitH*0.5, d*0.5+0.008, w*0.72, 0.014, 0.012)

	// Upper front-load dryer.
	mwsmAddFrontLoadUnit(b, 0, unitH+kitH, 0, w, unitH, d, dryerOpen, true, false, false, opts.lit, rng)

	if opts.basket {
		// Place basket on top of tower or beside it; on floor beside tower is natural for a 1.75m stack.
		mwsmAddLaundryBasket(b, w*0.5+0.28, 0, 0.04, false, rng)
	}
}

func mwsmBuildTopLoad(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	w, cabH, d := 0.68, 0.90, 0.68
	footH := 0.026
	bodyH := cabH - footH

	// 4 rubber leveling feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.rubber.addCylinderY(sx*(w*0.5-0.06), 0, footH+0.004, sz*(d*0.5-0.06), 0.025, 0.020, 10, true, true, nil)
		}
	}

	// Hollow top rim cabinet (4 side walls + bottom base so inner tub is recessed cleanly).
	wallT := 0.055
	b.cabinet.addBox(0, footH+0.12, 0, w, 0.24, d)                                  // lower motor base
	b.cabinet.addBox(0, footH+bodyH*0.5, d*0.5-wallT*0.5, w, bodyH, wallT)          // front wall
	b.cabinet.addBox(0, footH+bodyH*0.5, -d*0.5+wallT*0.5, w, bodyH, wallT)         // back wall
	b.cabinet.addBox(-w*0.5+wallT*0.5, footH+bodyH*0.5, 0, wallT, bodyH, d-wallT*2) // left wall
	b.cabinet.addBox(w*0.5-wallT*0.5, footH+bodyH*0.5, 0, wallT, bodyH, d-wallT*2)  // right wall
	b.cabinet.addBox(0, cabH-0.015, d*0.5-0.045, w, 0.030, 0.09)                    // front top deck lip
	b.cabinet.addBox(0, cabH-0.015, -d*0.5+0.075, w, 0.030, 0.15)                   // rear top deck lip
	b.cabinet.addBox(-w*0.5+0.055, cabH-0.015, 0.015, 0.11, 0.030, d-0.24)          // left deck lip
	b.cabinet.addBox(w*0.5-0.055, cabH-0.015, 0.015, 0.11, 0.030, d-0.24)           // right deck lip

	// Stainless perforated top-load inner drum basket + central spiral agitator.
	tubR := 0.245
	tubY0 := footH + 0.26
	tubY1 := cabH - 0.035
	b.drum.addRingY(0, tubY0, tubY1, 0.02, tubR-0.012, tubR, tubR-0.012, tubR, 28, nil)
	b.drum.addCylinderY(0, tubY0-0.01, tubY0+0.01, 0.02, tubR, tubR, 28, true, true, nil)
	// Balance ring on top of tub.
	b.rubber.addRingY(0, tubY1, tubY1+0.022, 0.02, tubR-0.022, tubR+0.008, tubR-0.022, tubR+0.008, 28, nil)
	// Central agitator column + 4 spiral fins + fabric softener cup cap.
	b.cabinet.addCylinderY(0, tubY0, tubY1-0.04, 0.02, 0.068, 0.036, 16, false, true, nil)
	b.chrome.addCylinderY(0, tubY1-0.04, tubY1-0.015, 0.02, 0.036, 0.032, 14, false, true, nil)
	for f := 0; f < 4; f++ {
		ang := float64(f)*math.Pi*0.5 + 0.25
		fx := 0.055 * math.Cos(ang)
		fz := 0.02 + 0.055*math.Sin(ang)
		fXf := mwsmRotateYAt([3]float64{fx, (tubY0 + tubY1) * 0.5, fz}, ang)
		b.cabinet.addBoxXform(fx, tubY0+0.18, fz, 0.062, 0.30, 0.012, fXf)
	}

	// Hinged top lid.
	lidW, lidD := w-0.12, d-0.19
	lidPivot := [3]float64{0, cabH + 0.004, -d*0.5 + 0.14}
	var lidXf mwsmXform
	if opts.open {
		lidXf = mwsmRotateXAt(lidPivot, -1.32) // ~75 degrees open toward backsplash
	}
	b.cabinet.addBoxXform(0, cabH+0.012, 0.035, lidW, 0.022, lidD, lidXf)
	b.chrome.addBoxXform(0, cabH+0.024, 0.035+lidD*0.44, 0.16, 0.012, 0.022, lidXf)
	// Rear lid hinges.
	b.chrome.addBox(-lidW*0.36, cabH+0.010, -d*0.5+0.135, 0.036, 0.018, 0.028)
	b.chrome.addBox(lidW*0.36, cabH+0.010, -d*0.5+0.135, 0.036, 0.018, 0.028)

	// Raised angled rear dial backsplash console.
	bsH := 0.17
	bsD := 0.12
	bsZ := -d*0.5 + bsD*0.5
	bsY := cabH + bsH*0.5
	b.cabinet.addBox(0, bsY, bsZ, w, bsH, bsD)
	// Slanted metallic control face.
	faceXf := mwsmRotateXAt([3]float64{0, bsY, bsZ + bsD*0.5}, -0.22)
	b.chrome.addBoxXform(0, bsY, bsZ+bsD*0.5+0.003, w-0.04, bsH-0.035, 0.010, faceXf)
	// Main rotary cycle timer knob (right-center).
	b.rubber.addCylinderZ(0.14, bsY+0.005, bsZ+bsD*0.5+0.006, bsZ+bsD*0.5+0.038, 0.034, 0.028, 16, false, true, faceXf)
	b.chrome.addBoxXform(0.14, bsY+0.005, bsZ+bsD*0.5+0.040, 0.012, 0.056, 0.010, faceXf)
	// Two secondary selector knobs (load size, water temp).
	for _, kx := range []float64{-0.20, -0.08} {
		b.rubber.addCylinderZ(kx, bsY+0.005, bsZ+bsD*0.5+0.006, bsZ+bsD*0.5+0.032, 0.022, 0.018, 14, false, true, faceXf)
		b.chrome.addBoxXform(kx, bsY+0.005, bsZ+bsD*0.5+0.034, 0.008, 0.034, 0.008, faceXf)
	}
	// LED status bar on backsplash.
	b.rubber.addBoxXform(0.02, bsY+0.022, bsZ+bsD*0.5+0.008, 0.075, 0.026, 0.006, faceXf)
	b.led.addBoxXform(0.02, bsY+0.022, bsZ+bsD*0.5+0.012, 0.062, 0.016, 0.004, faceXf)

	if opts.basket {
		if opts.open {
			mwsmAddLaundryBasket(b, w*0.5+0.26, 0, 0.04, false, rng)
		} else {
			mwsmAddLaundryBasket(b, 0, cabH+0.023, 0.05, false, rng)
		}
	}
}

func mwsmBuildVintage(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	// Retro 1950s round enameled wringer-washer tub on 4 splayed tubular legs with casters.
	tubR := 0.285
	tubY0 := 0.34
	tubY1 := 0.86

	// 4 splayed legs with rubber caster wheels.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		c, s := math.Cos(ang), math.Sin(ang)
		topPt := [3]float64{(tubR - 0.03) * c, tubY0 + 0.04, (tubR - 0.03) * s}
		botPt := [3]float64{(tubR + 0.045) * c, 0.042, (tubR + 0.045) * s}
		b.cabinet.addCylinderAxis(botPt, topPt, 0.020, 0.022, 10, true, true)
		// Caster wheel & fork at bottom.
		b.chrome.addCylinderY(botPt[0], 0.022, 0.046, botPt[2], 0.014, 0.014, 8, false, true, nil)
		b.rubber.addCylinderZ(botPt[0], 0.022, botPt[2]-0.012, botPt[2]+0.012, 0.022, 0.022, 12, true, true, nil)
	}
	// Under-tub motor housing & drain pump.
	b.rubber.addCylinderY(0, 0.22, tubY0+0.02, 0, 0.14, 0.16, 16, true, true, nil)

	// Main enameled round wash tub (hollow so interior + agitator are visible when open).
	b.cabinet.addRingY(0, tubY0, tubY1, 0, tubR-0.022, tubR, tubR-0.022, tubR, 32, nil)
	b.cabinet.addCylinderY(0, tubY0, tubY0+0.028, 0, tubR, tubR, 32, true, true, nil)
	// Decorative chrome waist bands around tub.
	b.chrome.addRingY(0, tubY0+0.08, tubY0+0.11, 0, tubR-0.002, tubR+0.007, tubR-0.002, tubR+0.007, 32, nil)
	b.chrome.addRingY(0, tubY1-0.03, tubY1+0.008, 0, tubR-0.024, tubR+0.008, tubR-0.024, tubR+0.008, 32, nil)

	// Stainless inner drum liner + vintage 3-vane agitator.
	b.drum.addRingY(0, tubY0+0.03, tubY1-0.02, 0, tubR-0.028, tubR-0.023, tubR-0.028, tubR-0.023, 28, nil)
	b.drum.addCylinderY(0, tubY0+0.03, tubY1-0.08, 0, 0.042, 0.026, 14, false, true, nil)
	for f := 0; f < 3; f++ {
		ang := float64(f) * 2.0 * math.Pi / 3.0
		fx := 0.072 * math.Cos(ang)
		fz := 0.072 * math.Sin(ang)
		fXf := mwsmRotateYAt([3]float64{fx, tubY0 + 0.20, fz}, ang)
		b.drum.addBoxXform(fx, tubY0+0.20, fz, 0.10, 0.26, 0.014, fXf)
	}

	// Removable domed enameled lid with central chrome handle knob.
	var lidXf mwsmXform
	if opts.open {
		// Tilt and rest lid aside on the front-right rim.
		lidXf = mwsmCompose(
			mwsmRotateZAt([3]float64{tubR * 0.85, tubY1 + 0.02, 0}, -1.10),
			func(p [3]float64) [3]float64 { return [3]float64{p[0] + 0.14, p[1] - 0.04, p[2]} },
		)
	}
	b.cabinet.addCylinderY(0, tubY1+0.008, tubY1+0.034, 0, tubR+0.004, tubR*0.86, 28, true, true, lidXf)
	b.chrome.addCylinderY(0, tubY1+0.034, tubY1+0.068, 0, 0.012, 0.026, 14, false, true, lidXf)

	// Side vertical wringer drive column + twin rubber wringer rollers in cast yoke + hand crank.
	postX := -tubR - 0.035
	b.chrome.addCylinderY(postX, tubY0+0.04, tubY1+0.26, 0, 0.028, 0.026, 14, true, true, nil)
	// Wringer yoke housing spanning over rear-left of tub.
	wringerY := tubY1 + 0.21
	wringerZ := -0.02
	rollerLen := 0.34
	rollerX0 := postX + 0.03
	rollerX1 := rollerX0 + rollerLen
	rollerMidX := (rollerX0 + rollerX1) * 0.5

	// Twin rubber compression rollers (lower & upper).
	b.rubber.addCylinderAxis([3]float64{rollerX0, wringerY - 0.034, wringerZ}, [3]float64{rollerX1, wringerY - 0.034, wringerZ}, 0.032, 0.032, 16, true, true)
	b.rubber.addCylinderAxis([3]float64{rollerX0, wringerY + 0.034, wringerZ}, [3]float64{rollerX1, wringerY + 0.034, wringerZ}, 0.032, 0.032, 16, true, true)
	// Cast chrome side end-caps, bottom drain board, and top pressure-release bar.
	b.chrome.addBox(rollerX0-0.018, wringerY, wringerZ, 0.036, 0.16, 0.095)
	b.chrome.addBox(rollerX1+0.018, wringerY, wringerZ, 0.036, 0.16, 0.095)
	b.chrome.addBox(rollerMidX, wringerY+0.088, wringerZ, rollerLen+0.06, 0.026, 0.052)
	b.chrome.addBox(rollerMidX, wringerY-0.082, wringerZ, rollerLen+0.02, 0.016, 0.13)

	// Hand-crank lever & wooden/rubber grip on outer right end of wringer.
	crankX := rollerX1 + 0.045
	b.chrome.addCylinderAxis([3]float64{rollerX1, wringerY + 0.034, wringerZ}, [3]float64{crankX, wringerY + 0.034, wringerZ}, 0.010, 0.010, 10, false, true)
	b.chrome.addCylinderAxis([3]float64{crankX, wringerY + 0.034, wringerZ}, [3]float64{crankX, wringerY - 0.065, wringerZ + 0.055}, 0.009, 0.009, 10, true, true)
	b.rubber.addCylinderAxis([3]float64{crankX, wringerY - 0.065, wringerZ + 0.055}, [3]float64{crankX + 0.075, wringerY - 0.065, wringerZ + 0.055}, 0.014, 0.012, 10, true, true)

	// Side drain hose clipped to tub + vintage pilot light indicator.
	b.rubber.addCylinderAxis([3]float64{tubR, tubY0 + 0.05, 0.05}, [3]float64{tubR + 0.06, tubY1 - 0.06, 0.05}, 0.015, 0.015, 10, true, true)
	b.chrome.addCylinderZ(0, tubY0+0.26, tubR-0.002, tubR+0.016, 0.018, 0.016, 12, false, true, nil)
	b.led.addCylinderZ(0, tubY0+0.26, tubR+0.014, tubR+0.024, 0.011, 0.009, 12, false, true, nil)

	if opts.basket {
		mwsmAddLaundryBasket(b, tubR+0.30, 0, 0.05, false, rng)
	}
}

func mwsmBuildAbandoned(b *mwsmBuilders, opts mwsmOptions, rng *mwsmRNG) {
	w, h, d := 0.60, 0.85, 0.62
	// Abandoned machine always has its porthole door hanging open & sagging; -open swings it even wider.
	openAng := 1.05 + rng.floatRange(-0.12, 0.18)
	if opts.open {
		openAng = 1.75
	}
	mwsmAddFrontLoadUnit(b, 0, 0, 0, w, h, d, openAng, false, false, true, opts.lit, rng)

	// Loose corrugated drain hose sprawled out beside the cabinet.
	b.rubber.addCylinderAxis([3]float64{-w * 0.45, 0.03, -d * 0.45}, [3]float64{-w*0.5 - 0.16, 0.025, -0.05}, 0.016, 0.016, 10, true, true)
	b.rubber.addCylinderAxis([3]float64{-w*0.5 - 0.16, 0.025, -0.05}, [3]float64{-w*0.5 - 0.10, 0.022, 0.24}, 0.016, 0.016, 10, true, true)

	// Tipped-over plastic laundry basket & knocked-over detergent jug beside machine.
	mwsmAddLaundryBasket(b, w*0.5+0.24, 0, 0.14, true, rng)
}

// -----------------------------------------------------------------------------
// Scene assembly, materials, grounding, and GLB export
// -----------------------------------------------------------------------------

func mwsmResolveColor(preset, color string) string {
	if color != "" {
		return color
	}
	switch preset {
	case "laundromat":
		return "silver"
	case "vintage":
		return "mint"
	case "abandoned":
		return "rusted"
	default:
		return "white"
	}
}

func mwsmCabinetMaterial(color string) scenemodel.Material {
	switch color {
	case "silver":
		return scenemodel.Material{
			Name:      "washer_cabinet_silver",
			BaseColor: math3d.Vec4{X: 0.66, Y: 0.68, Z: 0.71, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.82,
		}
	case "black":
		return scenemodel.Material{
			Name:      "washer_cabinet_black",
			BaseColor: math3d.Vec4{X: 0.06, Y: 0.065, Z: 0.075, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.38,
		}
	case "mint":
		return scenemodel.Material{
			Name:      "washer_cabinet_mint",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.76, Z: 0.66, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.12,
		}
	case "rusted":
		return scenemodel.Material{
			Name:      "washer_cabinet_rusted",
			BaseColor: math3d.Vec4{X: 0.28, Y: 0.13, Z: 0.07, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.35,
		}
	default:
		return scenemodel.Material{
			Name:      "washer_cabinet_white",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.89, Z: 0.90, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.10,
		}
	}
}

func mwsmBuildScene(opts mwsmOptions) (*scenemodel.Built, mwsmReport, error) {
	resolvedColor := mwsmResolveColor(opts.preset, opts.color)
	rng := mwsmNewRNG(opts.seed)
	b := mwsmNewBuilders()

	switch opts.preset {
	case "frontload":
		mwsmBuildFrontLoad(b, opts, rng)
	case "laundromat":
		mwsmBuildLaundromat(b, opts, rng)
	case "stacked":
		mwsmBuildStacked(b, opts, rng)
	case "topload":
		mwsmBuildTopLoad(b, opts, rng)
	case "vintage":
		mwsmBuildVintage(b, opts, rng)
	case "abandoned":
		mwsmBuildAbandoned(b, opts, rng)
	default:
		return nil, mwsmReport{}, fmt.Errorf("gen mesh washingmachine: unknown style %q", opts.preset)
	}

	// Ground cleanly on y=0 and apply uniform scale across all submeshes.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		sc := float32(opts.scale)
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].X *= sc
				sub.positions[i].Y = (sub.positions[i].Y - shiftY) * sc
				sub.positions[i].Z *= sc
			}
		}
	}

	// Material palette.
	chromeRough := float32(0.14)
	chromeColor := math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0}
	drumColor := math3d.Vec4{X: 0.54, Y: 0.57, Z: 0.60, W: 1.0}
	if opts.preset == "abandoned" || resolvedColor == "rusted" {
		chromeRough = 0.52
		chromeColor = math3d.Vec4{X: 0.52, Y: 0.46, Z: 0.42, W: 1.0}
		drumColor = math3d.Vec4{X: 0.36, Y: 0.31, Z: 0.27, W: 1.0}
	}

	ledMat := scenemodel.Material{
		Name:      "washer_led_display",
		BaseColor: math3d.Vec4{X: 0.03, Y: 0.04, Z: 0.05, W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
	}
	if opts.lit {
		if opts.preset == "vintage" || opts.preset == "abandoned" {
			ledMat.BaseColor = math3d.Vec4{X: 0.95, Y: 0.58, Z: 0.14, W: 1.0}
			ledMat.Emissive = math3d.Vec3{X: 1.75, Y: 0.85, Z: 0.18}
		} else {
			ledMat.BaseColor = math3d.Vec4{X: 0.12, Y: 0.82, Z: 0.95, W: 1.0}
			ledMat.Emissive = math3d.Vec3{X: 0.25, Y: 1.65, Z: 2.10}
		}
	}

	// Seed-varied plastic basket color.
	basketPalette := [][3]float32{
		{0.18, 0.48, 0.78}, // laundry blue
		{0.78, 0.28, 0.30}, // coral red
		{0.20, 0.62, 0.52}, // teal
		{0.82, 0.64, 0.18}, // ochre yellow
	}
	bc := basketPalette[int(rng.nextUint64()%uint64(len(basketPalette)))]

	type partSpec struct {
		sub *mwsmSubmesh
		mat scenemodel.Material
	}
	specs := []partSpec{
		{sub: b.cabinet, mat: mwsmCabinetMaterial(resolvedColor)},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "washer_chrome",
				BaseColor: chromeColor,
				Roughness: chromeRough,
				Metallic:  0.94,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        "washer_porthole_glass",
				BaseColor:   math3d.Vec4{X: 0.72, Y: 0.84, Z: 0.90, W: 0.32},
				Roughness:   0.06,
				Metallic:    0.0,
				IOR:         1.5,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: b.drum,
			mat: scenemodel.Material{
				Name:      "washer_inner_drum",
				BaseColor: drumColor,
				Roughness: 0.36,
				Metallic:  0.85,
			},
		},
		{
			sub: b.rubber,
			mat: scenemodel.Material{
				Name:      "washer_rubber_trim",
				BaseColor: math3d.Vec4{X: 0.05, Y: 0.055, Z: 0.06, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.04,
			},
		},
		{sub: b.led, mat: ledMat},
		{
			sub: b.basket,
			mat: scenemodel.Material{
				Name:      "laundry_basket_plastic",
				BaseColor: math3d.Vec4{X: bc[0], Y: bc[1], Z: bc[2], W: 1.0},
				Roughness: 0.48,
				Metallic:  0.02,
			},
		},
		{
			sub: b.detergent,
			mat: scenemodel.Material{
				Name:      "detergent_jug_plastic",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.34, Z: 0.08, W: 1.0},
				Roughness: 0.35,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.sub.positions,
				Normals:   s.sub.normals,
				UVs:       s.sub.uvs,
				Indices:   s.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("washingmachine")
	if err := root.AddChild(node); err != nil {
		return nil, mwsmReport{}, fmt.Errorf("gen mesh washingmachine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"washingmachine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "washingmachine",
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

	rep := mwsmReport{
		Preset:      opts.preset,
		Color:       resolvedColor,
		Scale:       opts.scale,
		Open:        opts.open,
		Basket:      opts.basket || opts.preset == "abandoned",
		Lit:         opts.lit,
		Seed:        opts.seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mwsmCleanVec3(bMin),
		BoundsMax:   mwsmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwsmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mwsmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mwsm-*.tmp")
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

func mwsmWriteGLB(outPath string, opts mwsmOptions) (mwsmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwsmReport{}, errors.New("gen mesh washingmachine: output path is required")
	}
	built, rep, err := mwsmBuildScene(opts)
	if err != nil {
		return mwsmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwsmReport{}, fmt.Errorf("gen mesh washingmachine: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwsmReport{}, fmt.Errorf("gen mesh washingmachine: mkdir: %w", err)
	}
	if err := mwsmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwsmReport{}, fmt.Errorf("gen mesh washingmachine: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
