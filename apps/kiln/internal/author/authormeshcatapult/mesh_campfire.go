package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural campfire, brazier, bonfire, and firepit styles.
const (
	MeshCampfireStyleCampfire = "campfire"
	MeshCampfireStyleCookfire = "cookfire"
	MeshCampfireStyleBrazier  = "brazier"
	MeshCampfireStyleBonfire  = "bonfire"
	MeshCampfireStyleFirepit  = "firepit"
)

// Default parameters and validation limits for BuildMeshCampfireBuilt and BuildMeshCampfireGLB.
const (
	DefaultMeshCampfireStyle      = MeshCampfireStyleCampfire
	DefaultMeshCampfireRadius     = 0.65
	MinMeshCampfireRadius         = 0.15
	MaxMeshCampfireRadius         = 5.0
	DefaultMeshCampfireStones     = 12
	MinMeshCampfireStones         = 3
	MaxMeshCampfireStones         = 64
	DefaultMeshCampfireLogs       = 6
	MinMeshCampfireLogs           = 0
	MaxMeshCampfireLogs           = 32
	DefaultMeshCampfireLit        = true
	DefaultMeshCampfireStoneColor = "#7a756c"
	DefaultMeshCampfireWoodColor  = "#6e472b"
	DefaultMeshCampfireEmberColor = "#ff5511"
	DefaultMeshCampfireSeed       = int64(1)

	mcmpAshColor       = "#242220"
	mcmpIronColor      = "#2f3238"
	mcmpCharcoalColor  = "#1e1d1c"
	mcmpEmissiveScale  = float32(2.6)
	mcmpStoneRoughness = float32(0.88)
	mcmpWoodRoughness  = float32(0.82)
	mcmpAshRoughness   = float32(0.96)
	mcmpIronMetallic   = float32(0.85)
	mcmpIronRoughness  = float32(0.42)
	mcmpEmberRoughness = float32(0.35)
	mcmpUnlitRoughness = float32(0.95)
)

// MeshCampfireStyles returns the supported procedural campfire styles in canonical order.
func MeshCampfireStyles() []string {
	return []string{
		MeshCampfireStyleCampfire,
		MeshCampfireStyleCookfire,
		MeshCampfireStyleBrazier,
		MeshCampfireStyleBonfire,
		MeshCampfireStyleFirepit,
	}
}

// MeshCampfireOptions configures procedural campfire, cookfire, brazier, bonfire, and firepit generation.
type MeshCampfireOptions struct {
	Style      string
	Radius     float64
	Stones     int
	Logs       int
	Lit        bool
	StoneColor string
	WoodColor  string
	EmberColor string
	Seed       int64
}

// DefaultMeshCampfireOptions returns default parameters for BuildMeshCampfireBuilt and BuildMeshCampfireGLB.
func DefaultMeshCampfireOptions() MeshCampfireOptions {
	return MeshCampfireOptions{
		Style:      DefaultMeshCampfireStyle,
		Radius:     DefaultMeshCampfireRadius,
		Stones:     DefaultMeshCampfireStones,
		Logs:       DefaultMeshCampfireLogs,
		Lit:        DefaultMeshCampfireLit,
		StoneColor: DefaultMeshCampfireStoneColor,
		WoodColor:  DefaultMeshCampfireWoodColor,
		EmberColor: DefaultMeshCampfireEmberColor,
		Seed:       DefaultMeshCampfireSeed,
	}
}

// MeshCampfireReport summarizes the generated campfire GLB mesh, materials, and world bounds.
type MeshCampfireReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Radius      float64    `json:"radius"`
	Stones      int        `json:"stones"`
	Logs        int        `json:"logs"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
	Bytes       int        `json:"bytes,omitempty"`
}

type mcmpResolved struct {
	style      string
	radius     float64
	stones     int
	logs       int
	lit        bool
	seed       int64
	stoneColor math3d.Vec4
	woodColor  math3d.Vec4
	emberColor math3d.Vec4
}

func mcmpResolveOptions(opts MeshCampfireOptions) (mcmpResolved, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMeshCampfireStyle
	}
	validStyle := false
	for _, s := range MeshCampfireStyles() {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return mcmpResolved{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshCampfireStyles(), ", "), opts.Style)
	}

	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinMeshCampfireRadius || radius > MaxMeshCampfireRadius {
		return mcmpResolved{}, fmt.Errorf("gen mesh campfire: radius must be in [%g, %g], got %v", MinMeshCampfireRadius, MaxMeshCampfireRadius, opts.Radius)
	}

	if opts.Stones < MinMeshCampfireStones || opts.Stones > MaxMeshCampfireStones {
		return mcmpResolved{}, fmt.Errorf("gen mesh campfire: stones must be in [%d, %d], got %d", MinMeshCampfireStones, MaxMeshCampfireStones, opts.Stones)
	}
	if opts.Logs < MinMeshCampfireLogs || opts.Logs > MaxMeshCampfireLogs {
		return mcmpResolved{}, fmt.Errorf("gen mesh campfire: logs must be in [%d, %d], got %d", MinMeshCampfireLogs, MaxMeshCampfireLogs, opts.Logs)
	}

	stoneHex := strings.TrimSpace(opts.StoneColor)
	if stoneHex == "" {
		stoneHex = DefaultMeshCampfireStoneColor
	}
	stoneCol, err := mcmpParseHexColor(stoneHex, "stone-color")
	if err != nil {
		return mcmpResolved{}, err
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = DefaultMeshCampfireWoodColor
	}
	woodCol, err := mcmpParseHexColor(woodHex, "wood-color")
	if err != nil {
		return mcmpResolved{}, err
	}

	emberHex := strings.TrimSpace(opts.EmberColor)
	if emberHex == "" {
		emberHex = DefaultMeshCampfireEmberColor
	}
	emberCol, err := mcmpParseHexColor(emberHex, "ember-color")
	if err != nil {
		return mcmpResolved{}, err
	}

	return mcmpResolved{
		style:      style,
		radius:     radius,
		stones:     opts.Stones,
		logs:       opts.Logs,
		lit:        opts.Lit,
		seed:       opts.Seed,
		stoneColor: stoneCol,
		woodColor:  woodCol,
		emberColor: emberCol,
	}, nil
}

func mcmpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcmpParseHexColor(raw, label string) (math3d.Vec4, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return math3d.Vec4{
		X: float32(mcmpSRGBToLinear(r)),
		Y: float32(mcmpSRGBToLinear(g)),
		Z: float32(mcmpSRGBToLinear(b)),
		W: 1,
	}, nil
}

// mcmpRNG is a deterministic splitmix64 PRNG so outputs are identical across platforms.
type mcmpRNG struct {
	state uint64
}

func mcmpNewRNG(seed int64) *mcmpRNG {
	return &mcmpRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mcmpRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcmpRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcmpRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

type mcmpVec [3]float64

func mcmpAdd(a, b mcmpVec) mcmpVec { return mcmpVec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func mcmpSub(a, b mcmpVec) mcmpVec { return mcmpVec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func mcmpScale(a mcmpVec, s float64) mcmpVec {
	return mcmpVec{a[0] * s, a[1] * s, a[2] * s}
}

func mcmpDot(a, b mcmpVec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func mcmpCross(a, b mcmpVec) mcmpVec {
	return mcmpVec{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcmpLen(a mcmpVec) float64 { return math.Sqrt(mcmpDot(a, a)) }

func mcmpNorm(a mcmpVec) mcmpVec {
	l := mcmpLen(a)
	if l < 1e-12 {
		return mcmpVec{0, 1, 0}
	}
	return mcmpScale(a, 1.0/l)
}

func mcmpOrthoBasis(axis mcmpVec) (u, v mcmpVec) {
	w := mcmpNorm(axis)
	ref := mcmpVec{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = mcmpVec{1, 0, 0}
	}
	u = mcmpNorm(mcmpCross(ref, w))
	v = mcmpNorm(mcmpCross(w, u))
	return u, v
}

type mcmpMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mcmpMesh) Empty() bool { return len(m.idx) == 0 }

func (m *mcmpMesh) AddTri(p0, p1, p2, n mcmpVec) {
	nf := mcmpNorm(n)
	e1 := mcmpSub(p1, p0)
	e2 := mcmpSub(p2, p0)
	gn := mcmpCross(e1, e2)
	if mcmpLen(gn) < 1e-12 {
		return
	}
	if mcmpDot(gn, nf) < 0 {
		p1, p2 = p2, p1
	}
	uAxis, vAxis := mcmpOrthoBasis(nf)
	base := uint32(len(m.pos))
	vn := math3d.Vec3{X: float32(nf[0]), Y: float32(nf[1]), Z: float32(nf[2])}
	for _, p := range [3]mcmpVec{p0, p1, p2} {
		m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		m.nrm = append(m.nrm, vn)
		m.uv = append(m.uv, math3d.Vec2{X: float32(mcmpDot(p, uAxis)), Y: float32(mcmpDot(p, vAxis))})
	}
	m.idx = append(m.idx, base, base+1, base+2)
}

func (m *mcmpMesh) AddQuad(p0, p1, p2, p3, n mcmpVec) {
	nf := mcmpNorm(n)
	e1 := mcmpSub(p1, p0)
	e2 := mcmpSub(p2, p0)
	if mcmpDot(mcmpCross(e1, e2), nf) < 0 {
		p1, p3 = p3, p1
	}
	uAxis, vAxis := mcmpOrthoBasis(nf)
	base := uint32(len(m.pos))
	vn := math3d.Vec3{X: float32(nf[0]), Y: float32(nf[1]), Z: float32(nf[2])}
	for _, p := range [4]mcmpVec{p0, p1, p2, p3} {
		m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		m.nrm = append(m.nrm, vn)
		m.uv = append(m.uv, math3d.Vec2{X: float32(mcmpDot(p, uAxis)), Y: float32(mcmpDot(p, vAxis))})
	}
	m.idx = append(m.idx, base, base+1, base+2, base, base+2, base+3)
}

func (m *mcmpMesh) AddBox(center, ax, ay, az mcmpVec, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx := mcmpScale(ax, sx*0.5)
	hy := mcmpScale(ay, sy*0.5)
	hz := mcmpScale(az, sz*0.5)
	pt := func(ix, iy, iz float64) mcmpVec {
		return mcmpVec{
			center[0] + ix*hx[0] + iy*hy[0] + iz*hz[0],
			center[1] + ix*hx[1] + iy*hy[1] + iz*hz[1],
			center[2] + ix*hx[2] + iy*hy[2] + iz*hz[2],
		}
	}
	m.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), az)
	m.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcmpScale(az, -1))
	m.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ax)
	m.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcmpScale(ax, -1))
	m.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ay)
	m.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcmpScale(ay, -1))
}

func (m *mcmpMesh) AddCylinder(p0, p1 mcmpVec, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	diff := mcmpSub(p1, p0)
	length := mcmpLen(diff)
	if length < 1e-7 {
		return
	}
	axis := mcmpScale(diff, 1.0/length)
	u, v := mcmpOrthoBasis(axis)
	slope := (r0 - r1) / length
	circum := math.Pi * (r0 + r1)

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := mcmpAdd(mcmpScale(u, math.Cos(a0)), mcmpScale(v, math.Sin(a0)))
		d1 := mcmpAdd(mcmpScale(u, math.Cos(a1)), mcmpScale(v, math.Sin(a1)))

		q0 := mcmpAdd(p0, mcmpScale(d0, r0))
		q1 := mcmpAdd(p0, mcmpScale(d1, r0))
		q2 := mcmpAdd(p1, mcmpScale(d1, r1))
		q3 := mcmpAdd(p1, mcmpScale(d0, r1))

		n0 := mcmpNorm(mcmpAdd(d0, mcmpScale(axis, slope)))
		n1 := mcmpNorm(mcmpAdd(d1, mcmpScale(axis, slope)))

		// Verify winding matches outward normal.
		e1 := mcmpSub(q1, q0)
		e2 := mcmpSub(q2, q0)
		avgN := mcmpNorm(mcmpAdd(n0, n1))
		u0 := float32(circum * float64(i) / float64(segs))
		u1 := float32(circum * float64(i+1) / float64(segs))
		v1 := float32(length)

		base := uint32(len(m.pos))
		if mcmpDot(mcmpCross(e1, e2), avgN) >= 0 {
			m.pos = append(m.pos,
				math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
				math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
				math3d.Vec3{X: float32(q2[0]), Y: float32(q2[1]), Z: float32(q2[2])},
				math3d.Vec3{X: float32(q3[0]), Y: float32(q3[1]), Z: float32(q3[2])},
			)
			m.nrm = append(m.nrm,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			)
			m.uv = append(m.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
		} else {
			m.pos = append(m.pos,
				math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
				math3d.Vec3{X: float32(q3[0]), Y: float32(q3[1]), Z: float32(q3[2])},
				math3d.Vec3{X: float32(q2[0]), Y: float32(q2[1]), Z: float32(q2[2])},
				math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
			)
			m.nrm = append(m.nrm,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
			)
			m.uv = append(m.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: 0},
			)
		}
		m.idx = append(m.idx, base, base+1, base+2, base, base+2, base+3)

		if cap0 && r0 > 1e-6 {
			m.AddTri(p0, q1, q0, mcmpScale(axis, -1))
		}
		if cap1 && r1 > 1e-6 {
			m.AddTri(p1, q3, q2, axis)
		}
	}
}

type mcmpLatheRing struct {
	r float64
	y float64
}

func (m *mcmpMesh) AddLathe(center mcmpVec, rings []mcmpLatheRing, segs int, capBottom, capTop bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	vCoord := make([]float64, len(rings))
	for i := 1; i < len(rings); i++ {
		vCoord[i] = vCoord[i-1] + math.Hypot(rings[i].r-rings[i-1].r, rings[i].y-rings[i-1].y)
	}
	nr := make([]float64, len(rings))
	ny := make([]float64, len(rings))
	for i := range rings {
		var dr, dy float64
		switch {
		case i == 0:
			dr = rings[1].r - rings[0].r
			dy = rings[1].y - rings[0].y
		case i == len(rings)-1:
			dr = rings[i].r - rings[i-1].r
			dy = rings[i].y - rings[i-1].y
		default:
			dr = rings[i+1].r - rings[i-1].r
			dy = rings[i+1].y - rings[i-1].y
		}
		ln := math.Hypot(dr, dy)
		if ln > 1e-12 {
			nr[i] = dy / ln
			ny[i] = -dr / ln
		} else {
			nr[i] = 1
			ny[i] = 0
		}
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		r0, r1 := rings[ri], rings[ri+1]
		circum := 2.0 * math.Pi * max(0.5*(r0.r+r1.r), 1e-4)
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := mcmpVec{center[0] + r0.r*c0, center[1] + r0.y, center[2] - r0.r*s0}
			p1 := mcmpVec{center[0] + r0.r*c1, center[1] + r0.y, center[2] - r0.r*s1}
			p2 := mcmpVec{center[0] + r1.r*c1, center[1] + r1.y, center[2] - r1.r*s1}
			p3 := mcmpVec{center[0] + r1.r*c0, center[1] + r1.y, center[2] - r1.r*s0}

			n0 := mcmpNorm(mcmpVec{nr[ri] * c0, ny[ri], -nr[ri] * s0})
			n1 := mcmpNorm(mcmpVec{nr[ri] * c1, ny[ri], -nr[ri] * s1})
			n2 := mcmpNorm(mcmpVec{nr[ri+1] * c1, ny[ri+1], -nr[ri+1] * s1})
			n3 := mcmpNorm(mcmpVec{nr[ri+1] * c0, ny[ri+1], -nr[ri+1] * s0})

			u0 := float32(circum * float64(si) / float64(segs))
			u1 := float32(circum * float64(si+1) / float64(segs))
			v0 := float32(vCoord[ri])
			v1 := float32(vCoord[ri+1])

			base := uint32(len(m.pos))
			m.pos = append(m.pos,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			m.nrm = append(m.nrm,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
				math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])},
			)
			m.uv = append(m.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			m.idx = append(m.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	if capBottom && rings[0].r > 1e-6 {
		r, y := rings[0].r, center[1]+rings[0].y
		cPt := mcmpVec{center[0], y, center[2]}
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			p0 := mcmpVec{center[0] + r*math.Cos(a0), y, center[2] - r*math.Sin(a0)}
			p1 := mcmpVec{center[0] + r*math.Cos(a1), y, center[2] - r*math.Sin(a1)}
			m.AddTri(cPt, p1, p0, mcmpVec{0, -1, 0})
		}
	}
	if capTop && rings[len(rings)-1].r > 1e-6 {
		last := rings[len(rings)-1]
		r, y := last.r, center[1]+last.y
		cPt := mcmpVec{center[0], y, center[2]}
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			p0 := mcmpVec{center[0] + r*math.Cos(a0), y, center[2] - r*math.Sin(a0)}
			p1 := mcmpVec{center[0] + r*math.Cos(a1), y, center[2] - r*math.Sin(a1)}
			m.AddTri(cPt, p0, p1, mcmpVec{0, 1, 0})
		}
	}
}

// addRock emits an organic river stone or boulder resting flush on bottomY with outward normals.
func (m *mcmpMesh) AddRock(centerXZ [2]float64, bottomY, rx, ry, rz, yaw float64, rng *mcmpRNG) {
	const uSegs = 10
	const vSegs = 6

	p1 := rng.RangeF(0, 2*math.Pi)
	p2 := rng.RangeF(0, 2*math.Pi)
	p3 := rng.RangeF(0, 2*math.Pi)
	a1 := rng.RangeF(0.06, 0.14)
	a2 := rng.RangeF(0.04, 0.10)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	grid := make([][]mcmpVec, vSegs+1)
	minY := math.Inf(1)
	for vi := 0; vi <= vSegs; vi++ {
		phi := math.Pi*float64(vi)/float64(vSegs) - math.Pi*0.5
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		grid[vi] = make([]mcmpVec, uSegs)
		for ui := range uSegs {
			theta := 2.0 * math.Pi * float64(ui) / float64(uSegs)
			dx := cPhi * math.Cos(theta)
			dy := sPhi
			dz := -cPhi * math.Sin(theta)

			// Smooth organic harmonic displacement.
			disp := 1.0 +
				a1*math.Sin(2*theta+p1)*math.Cos(phi+p2) +
				a2*math.Cos(3*theta-p3)*math.Cos(2*phi+p1)
			lx := dx * rx * disp
			ly := dy * ry * disp
			lz := dz * rz * disp
			// Flatten underside slightly so stones seat naturally on terrain.
			if ly < -ry*0.42 {
				ly = -ry*0.42 + (ly+ry*0.42)*0.25
			}
			wx := centerXZ[0] + lx*cy - lz*sy
			wz := centerXZ[1] + lx*sy + lz*cy
			grid[vi][ui] = mcmpVec{wx, ly, wz}
			if ly < minY {
				minY = ly
			}
		}
	}

	shiftY := bottomY - minY
	for vi := 0; vi <= vSegs; vi++ {
		for ui := range uSegs {
			grid[vi][ui][1] += shiftY
		}
	}

	center := mcmpVec{centerXZ[0], bottomY + ry*0.45, centerXZ[1]}
	for vi := 0; vi < vSegs; vi++ {
		for ui := range uSegs {
			un := (ui + 1) % uSegs
			p00 := grid[vi][ui]
			p10 := grid[vi][un]
			p11 := grid[vi+1][un]
			p01 := grid[vi+1][ui]

			if vi == 0 {
				n := mcmpNorm(mcmpSub(mcmpScale(mcmpAdd(p00, mcmpAdd(p11, p01)), 1.0/3.0), center))
				m.AddTri(p00, p11, p01, n)
			} else if vi == vSegs-1 {
				n := mcmpNorm(mcmpSub(mcmpScale(mcmpAdd(p00, mcmpAdd(p10, p01)), 1.0/3.0), center))
				m.AddTri(p00, p10, p01, n)
			} else {
				e1 := mcmpSub(p10, p00)
				e2 := mcmpSub(p01, p00)
				n := mcmpNorm(mcmpCross(e1, e2))
				mid := mcmpScale(mcmpAdd(mcmpAdd(p00, p10), mcmpAdd(p11, p01)), 0.25)
				if mcmpDot(n, mcmpSub(mid, center)) < 0 {
					n = mcmpScale(n, -1)
				}
				m.AddQuad(p00, p10, p11, p01, n)
			}
		}
	}
}

// addCoalChunk emits a faceted irregular coal/ember chunk centered at center.
func (m *mcmpMesh) addCoalChunk(center mcmpVec, rad float64, rng *mcmpRNG) {
	yaw := rng.RangeF(0, 2*math.Pi)
	rx := rad * rng.RangeF(0.85, 1.35)
	ry := rad * rng.RangeF(0.55, 0.90)
	rz := rad * rng.RangeF(0.80, 1.25)
	m.AddRock([2]float64{center[0], center[2]}, center[1]-ry*0.5, rx, ry, rz, yaw, rng)
}

// addSplitLog emits a slightly tapered, organically rippled firewood log between p0 and p1.
func (m *mcmpMesh) addSplitLog(p0, p1 mcmpVec, r0, r1 float64, rng *mcmpRNG) {
	mid := mcmpScale(mcmpAdd(p0, p1), 0.5)
	rMid := 0.5 * (r0 + r1) * rng.RangeF(0.92, 1.08)
	m.AddCylinder(p0, mid, r0, rMid, 7, true, false)
	m.AddCylinder(mid, p1, rMid, r1, 7, false, true)
}

// addTorusArc emits a tubular arc in a plane spanned by (axisU, axisV) centered at center.
func (m *mcmpMesh) AddTorusArc(center, axisU, axisV mcmpVec, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	for i := range majorSegs {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(majorSegs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(majorSegs)
		p0 := mcmpAdd(center, mcmpAdd(mcmpScale(axisU, majorR*math.Cos(a0)), mcmpScale(axisV, majorR*math.Sin(a0))))
		p1 := mcmpAdd(center, mcmpAdd(mcmpScale(axisU, majorR*math.Cos(a1)), mcmpScale(axisV, majorR*math.Sin(a1))))
		m.AddCylinder(p0, p1, minorR, minorR, minorSegs, i == 0, i == majorSegs-1)
	}
}

type mcmpBuckets struct {
	stone mcmpMesh
	wood  mcmpMesh
	ash   mcmpMesh
	iron  mcmpMesh
	ember mcmpMesh
}

func (b *mcmpBuckets) All() []*mcmpMesh {
	return []*mcmpMesh{&b.stone, &b.wood, &b.ash, &b.iron, &b.ember}
}

func mcmpBuildAshAndEmberCore(b *mcmpBuckets, r, baseY float64, coalCount int, rng *mcmpRNG) {
	// Charred ash mound bed.
	b.ash.AddLathe(mcmpVec{0, baseY, 0}, []mcmpLatheRing{
		{r: r * 0.80, y: 0.0},
		{r: r * 0.72, y: r * 0.05},
		{r: r * 0.45, y: r * 0.11},
		{r: r * 0.08, y: r * 0.13},
	}, 18, true, true)

	// Glowing inner ember dome.
	b.ember.AddLathe(mcmpVec{0, baseY + r*0.03, 0}, []mcmpLatheRing{
		{r: r * 0.44, y: 0.0},
		{r: r * 0.36, y: r * 0.08},
		{r: r * 0.20, y: r * 0.14},
		{r: r * 0.04, y: r * 0.16},
	}, 14, false, true)

	// Scattered coal chunks around the ember core.
	for i := range coalCount {
		ang := 2.0*math.Pi*float64(i)/float64(max(coalCount, 1)) + rng.RangeF(-0.25, 0.25)
		dist := r * rng.RangeF(0.10, 0.52)
		cx := dist * math.Cos(ang)
		cz := -dist * math.Sin(ang)
		cy := baseY + r*0.12*(1.0-dist/(r*0.85))
		rad := r * rng.RangeF(0.055, 0.095)
		b.ember.addCoalChunk(mcmpVec{cx, cy, cz}, rad, rng)
	}
}

func mcmpBuildStoneRing(b *mcmpBuckets, r float64, stones int, boulderScale float64, rng *mcmpRNG) {
	ringR := r * 0.88
	circum := 2.0 * math.Pi * ringR
	baseSize := (circum / float64(stones)) * 0.56 * boulderScale
	baseSize = min(baseSize, r*0.36*boulderScale)
	baseSize = max(baseSize, r*0.08)

	for i := range stones {
		ang := 2.0*math.Pi*float64(i)/float64(stones) + rng.RangeF(-0.08, 0.08)
		radJ := ringR * rng.RangeF(0.93, 1.07)
		cx := radJ * math.Cos(ang)
		cz := -radJ * math.Sin(ang)

		rx := baseSize * rng.RangeF(0.88, 1.22)
		ry := baseSize * rng.RangeF(0.58, 0.92) * boulderScale
		rz := baseSize * rng.RangeF(0.75, 1.10)
		yaw := ang + rng.RangeF(-0.4, 0.4)
		b.stone.AddRock([2]float64{cx, cz}, 0, rx, ry, rz, yaw, rng)
	}
}

func mcmpBuildCampfireLogs(b *mcmpBuckets, r, baseY float64, logs int, rng *mcmpRNG) {
	if logs <= 0 {
		return
	}
	logRad := r * 0.072
	for i := range logs {
		ang := 2.0*math.Pi*float64(i)/float64(logs) + rng.RangeF(-0.18, 0.18)
		outerDist := r * rng.RangeF(0.52, 0.68)
		innerDist := r * rng.RangeF(0.05, 0.14)
		p0 := mcmpVec{
			outerDist * math.Cos(ang),
			baseY + logRad*rng.RangeF(0.85, 1.35),
			-outerDist * math.Sin(ang),
		}
		var p1 mcmpVec
		if i%2 == 0 {
			// Criss-crossed low log spanning across the ember bed.
			oppAng := ang + math.Pi + rng.RangeF(-0.35, 0.35)
			oppDist := r * rng.RangeF(0.35, 0.55)
			p1 = mcmpVec{
				oppDist * math.Cos(oppAng),
				baseY + r*rng.RangeF(0.18, 0.28),
				-oppDist * math.Sin(oppAng),
			}
		} else {
			// Leaning teepee log converging above the ember core.
			p1 = mcmpVec{
				innerDist * math.Cos(ang+math.Pi),
				baseY + r*rng.RangeF(0.42, 0.58),
				-innerDist * math.Sin(ang+math.Pi),
			}
		}
		b.wood.addSplitLog(p0, p1, logRad*rng.RangeF(0.95, 1.15), logRad*rng.RangeF(0.75, 0.95), rng)
	}
}

func mcmpBuildCampfire(b *mcmpBuckets, cfg mcmpResolved, rng *mcmpRNG) {
	mcmpBuildAshAndEmberCore(b, cfg.radius, 0, max(10, cfg.logs*2), rng)
	mcmpBuildStoneRing(b, cfg.radius, cfg.stones, 1.0, rng)
	mcmpBuildCampfireLogs(b, cfg.radius, 0, cfg.logs, rng)
}

func mcmpBuildCookfire(b *mcmpBuckets, cfg mcmpResolved, rng *mcmpRNG) {
	mcmpBuildCampfire(b, cfg, rng)
	r := cfg.radius

	// Twin Y-shaped wooden forked stakes outside the stone ring along X.
	stakeX := r * 1.14
	forkY := r * 1.16
	topY := r * 1.38
	stakeR := r * 0.052
	for _, side := range []float64{-1, 1} {
		sx := side * stakeX
		// Main vertical stake driven into the ground.
		b.wood.AddCylinder(mcmpVec{sx, 0, 0}, mcmpVec{sx, forkY, 0}, stakeR*1.12, stakeR*0.92, 8, true, true)
		// Twin Y-fork prongs cradling the crossbar.
		b.wood.AddCylinder(mcmpVec{sx, forkY - r*0.03, 0}, mcmpVec{sx, topY, r * 0.14}, stakeR*0.80, stakeR*0.58, 7, false, true)
		b.wood.AddCylinder(mcmpVec{sx, forkY - r*0.03, 0}, mcmpVec{sx, topY, -r * 0.14}, stakeR*0.80, stakeR*0.58, 7, false, true)
	}

	// Horizontal roasting spit / crossbar resting in the Y-forks.
	barY := r * 1.24
	barR := r * 0.038
	b.wood.AddCylinder(mcmpVec{-r * 1.32, barY, 0}, mcmpVec{r * 1.32, barY, 0}, barR, barR*0.95, 8, true, true)

	// Cast-iron hanging hook & bail handle.
	potTopY := r * 0.88
	potBotY := r * 0.44
	potBellyR := r * 0.30
	hookR := r * 0.016
	b.iron.AddCylinder(mcmpVec{0, barY + barR*0.6, 0}, mcmpVec{0, potTopY + r*0.18, 0}, hookR, hookR, 6, true, true)
	// Arched iron bail handle from rim to rim.
	b.iron.AddTorusArc(
		mcmpVec{0, potTopY, 0},
		mcmpVec{1, 0, 0},
		mcmpVec{0, 1, 0},
		potBellyR*0.86,
		hookR*0.85,
		0, math.Pi,
		12, 6,
	)

	// Suspended cast-iron cooking pot / kettle body.
	potRings := []mcmpLatheRing{
		{r: potBellyR * 0.55, y: potBotY},
		{r: potBellyR * 0.88, y: potBotY + r*0.06},
		{r: potBellyR, y: potBotY + r*0.18},
		{r: potBellyR * 0.94, y: potBotY + r*0.30},
		{r: potBellyR * 0.78, y: potTopY - r*0.05},
		{r: potBellyR * 0.88, y: potTopY},
		{r: potBellyR * 0.82, y: potTopY + r*0.02},
		{r: potBellyR * 0.74, y: potTopY - r*0.02},
	}
	b.iron.AddLathe(mcmpVec{0, 0, 0}, potRings, 18, true, false)
	// Fitted cast-iron lid with top knob.
	b.iron.AddLathe(mcmpVec{0, potTopY - r*0.01, 0}, []mcmpLatheRing{
		{r: potBellyR * 0.78, y: 0.0},
		{r: potBellyR * 0.58, y: r * 0.045},
		{r: potBellyR * 0.14, y: r * 0.065},
		{r: potBellyR * 0.08, y: r * 0.095},
		{r: potBellyR * 0.16, y: r * 0.115},
		{r: potBellyR * 0.04, y: r * 0.130},
	}, 16, false, true)
}

func mcmpBuildBrazier(b *mcmpBuckets, cfg mcmpResolved, rng *mcmpRNG) {
	r := cfg.radius
	legR := r * 0.048
	bowlBaseY := r * 0.56
	bowlRimY := r * 1.04
	midRingY := r * 0.42
	midRingR := r * 0.52

	// Wrought-iron tripod legs with foot pads.
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		c, s := math.Cos(ang), math.Sin(ang)
		foot := mcmpVec{r * 0.84 * c, 0.02 * r, -r * 0.84 * s}
		knee := mcmpVec{midRingR * c, midRingY, -midRingR * s}
		shoulder := mcmpVec{r * 0.86 * c, bowlRimY - r*0.14, -r * 0.86 * s}

		// Flared iron foot pad resting on Y = 0.
		b.iron.AddCylinder(mcmpVec{foot[0], 0, foot[2]}, mcmpVec{foot[0], r * 0.045, foot[2]}, legR*1.65, legR*1.25, 8, true, true)
		// Lower and upper leg struts.
		b.iron.AddCylinder(foot, knee, legR*1.05, legR*0.92, 8, false, true)
		b.iron.AddCylinder(knee, shoulder, legR*0.92, legR*0.85, 8, true, true)

		// Decorative drop-ring handle mounted between legs on the bowl exterior.
		hAng := ang + math.Pi/3.0
		hc, hs := math.Cos(hAng), math.Sin(hAng)
		ringPos := mcmpVec{r * 0.98 * hc, bowlRimY - r*0.16, -r * 0.98 * hs}
		tang := mcmpVec{-hs, 0, -hc}
		b.iron.AddTorusArc(ringPos, tang, mcmpVec{0, 1, 0}, r*0.11, r*0.022, 0, 2*math.Pi, 12, 6)
	}

	// Mid-height wrought-iron stabilizer ring.
	b.iron.AddTorusArc(mcmpVec{0, midRingY, 0}, mcmpVec{1, 0, 0}, mcmpVec{0, 0, 1}, midRingR, legR*0.62, 0, 2*math.Pi, 18, 6)

	// Revolved wrought-iron fire bowl with thick beveled rim.
	bowlRings := []mcmpLatheRing{
		{r: r * 0.24, y: bowlBaseY},
		{r: r * 0.56, y: bowlBaseY + r*0.08},
		{r: r * 0.84, y: bowlBaseY + r*0.24},
		{r: r * 0.98, y: bowlRimY - r*0.06},
		{r: r * 1.03, y: bowlRimY},
		{r: r * 0.95, y: bowlRimY + r*0.03},
		{r: r * 0.86, y: bowlRimY - r*0.02},
		{r: r * 0.68, y: bowlBaseY + r*0.22},
	}
	b.iron.AddLathe(mcmpVec{0, 0, 0}, bowlRings, 20, true, false)

	// Ash bed & glowing coal mound inside the fire bowl.
	coalBaseY := bowlRimY - r*0.14
	b.ash.AddLathe(mcmpVec{0, coalBaseY, 0}, []mcmpLatheRing{
		{r: r * 0.78, y: 0.0},
		{r: r * 0.62, y: r * 0.06},
		{r: r * 0.15, y: r * 0.09},
	}, 16, false, true)

	b.ember.AddLathe(mcmpVec{0, coalBaseY + r*0.04, 0}, []mcmpLatheRing{
		{r: r * 0.68, y: 0.0},
		{r: r * 0.52, y: r * 0.12},
		{r: r * 0.26, y: r * 0.20},
		{r: r * 0.05, y: r * 0.23},
	}, 16, false, true)

	coalCount := max(12, cfg.stones)
	for i := range coalCount {
		ang := 2.0*math.Pi*float64(i)/float64(coalCount) + rng.RangeF(-0.2, 0.2)
		dist := r * rng.RangeF(0.12, 0.58)
		cy := coalBaseY + r*0.08 + r*0.16*(1.0-dist/(r*0.75))
		b.ember.addCoalChunk(mcmpVec{dist * math.Cos(ang), cy, -dist * math.Sin(ang)}, r*rng.RangeF(0.06, 0.10), rng)
	}

	// Optional charred firewood chunks nestled in the brazier coals.
	for i := range min(cfg.logs, 6) {
		ang := 2.0*math.Pi*float64(i)/float64(min(cfg.logs, 6)) + rng.RangeF(-0.2, 0.2)
		p0 := mcmpVec{r * 0.52 * math.Cos(ang), coalBaseY + r*0.14, -r * 0.52 * math.Sin(ang)}
		p1 := mcmpVec{r * 0.10 * math.Cos(ang+math.Pi), coalBaseY + r*0.30, -r * 0.10 * math.Sin(ang+math.Pi)}
		b.wood.addSplitLog(p0, p1, r*0.055, r*0.042, rng)
	}
}

func mcmpBuildBonfire(b *mcmpBuckets, cfg mcmpResolved, rng *mcmpRNG) {
	r := cfg.radius

	// Large perimeter boulders.
	mcmpBuildStoneRing(b, r*1.05, cfg.stones, 1.32, rng)

	// Wide charred ash bed.
	b.ash.AddLathe(mcmpVec{0, 0, 0}, []mcmpLatheRing{
		{r: r * 0.88, y: 0.0},
		{r: r * 0.76, y: r * 0.07},
		{r: r * 0.48, y: r * 0.15},
		{r: r * 0.10, y: r * 0.18},
	}, 20, true, true)

	// Tall conical glowing ember core visible between the stacked timbers.
	b.ember.AddLathe(mcmpVec{0, r * 0.04, 0}, []mcmpLatheRing{
		{r: r * 0.50, y: 0.0},
		{r: r * 0.42, y: r * 0.22},
		{r: r * 0.28, y: r * 0.46},
		{r: r * 0.12, y: r * 0.64},
		{r: r * 0.03, y: r * 0.72},
	}, 16, false, true)

	for i := range max(14, cfg.logs*2) {
		ang := 2.0*math.Pi*float64(i)/float64(max(14, cfg.logs*2)) + rng.RangeF(-0.25, 0.25)
		dist := r * rng.RangeF(0.18, 0.62)
		cy := r * 0.15 * (1.0 - dist/(r*0.90))
		b.ember.addCoalChunk(mcmpVec{dist * math.Cos(ang), cy, -dist * math.Sin(ang)}, r*rng.RangeF(0.065, 0.11), rng)
	}

	// Tall conical teepee timber pyre.
	pyreLogs := max(6, cfg.logs*2)
	if cfg.logs == 0 {
		pyreLogs = 0
	}
	logR := r * 0.078
	for i := range pyreLogs {
		ang := 2.0*math.Pi*float64(i)/float64(pyreLogs) + rng.RangeF(-0.12, 0.12)
		baseDist := r * rng.RangeF(0.62, 0.78)
		peakH := r * rng.RangeF(1.78, 2.15)
		// Slightly cross past center at the apex for authentic teepee silhouette.
		crossDist := r * rng.RangeF(0.06, 0.15)
		p0 := mcmpVec{baseDist * math.Cos(ang), logR * 0.75, -baseDist * math.Sin(ang)}
		p1 := mcmpVec{crossDist * math.Cos(ang+math.Pi+0.35), peakH, -crossDist * math.Sin(ang+math.Pi+0.35)}
		b.wood.addSplitLog(p0, p1, logR*rng.RangeF(0.95, 1.20), logR*rng.RangeF(0.60, 0.80), rng)
	}

	// Base horizontal crib logs inside the teepee.
	cribCount := min(cfg.logs, 4)
	for i := range cribCount {
		ang := math.Pi * float64(i) / float64(max(cribCount, 1))
		c, s := math.Cos(ang), math.Sin(ang)
		y := r*0.18 + float64(i%2)*r*0.10
		halfL := r * 0.55
		b.wood.addSplitLog(mcmpVec{-halfL * c, y, halfL * s}, mcmpVec{halfL * c, y, -halfL * s}, logR*0.85, logR*0.80, rng)
	}
}

func mcmpBuildFirepit(b *mcmpBuckets, cfg mcmpResolved, rng *mcmpRNG) {
	r := cfg.radius
	wallH := r * 0.52
	courses := 3
	courseH := wallH / float64(courses)
	innerR := r * 0.72
	outerR := r * 0.96
	midR := 0.5 * (innerR + outerR)
	thick := outerR - innerR
	blocks := cfg.stones

	// Multi-course stacked ashlar stone courtyard enclosure with running-bond stagger.
	for ci := range courses {
		yCenter := (float64(ci) + 0.5) * courseH
		angOffset := 0.0
		if ci%2 == 1 {
			angOffset = math.Pi / float64(blocks)
		}
		segArc := 2.0 * math.Pi * midR / float64(blocks)
		for bi := range blocks {
			ang := 2.0*math.Pi*float64(bi)/float64(blocks) + angOffset
			c, s := math.Cos(ang), math.Sin(ang)
			radDir := mcmpVec{c, 0, -s}
			tanDir := mcmpVec{s, 0, c}
			upDir := mcmpVec{0, 1, 0}

			rJitter := midR + rng.RangeF(-0.012, 0.012)*r
			blockLen := segArc * rng.RangeF(0.90, 0.96)
			blockThick := thick * rng.RangeF(0.95, 1.05)
			blockH := courseH * rng.RangeF(0.92, 0.97)
			center := mcmpVec{rJitter * c, yCenter, -rJitter * s}
			b.stone.AddBox(center, tanDir, upDir, radDir, blockLen, blockH, blockThick)
		}
	}

	// Overhanging beveled stone coping rim.
	copingH := r * 0.095
	copingInR := r * 0.68
	copingOutR := r * 1.02
	copingMidR := 0.5 * (copingInR + copingOutR)
	copingThick := copingOutR - copingInR
	copingArc := 2.0 * math.Pi * copingMidR / float64(blocks)
	for bi := range blocks {
		ang := 2.0 * math.Pi * float64(bi) / float64(blocks)
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := mcmpVec{c, 0, -s}
		tanDir := mcmpVec{s, 0, c}
		upDir := mcmpVec{0, 1, 0}

		// Lower coping body.
		cLow := mcmpVec{copingMidR * c, wallH + copingH*0.35, -copingMidR * s}
		b.stone.AddBox(cLow, tanDir, upDir, radDir, copingArc*0.95, copingH*0.70, copingThick)
		// Slightly inset upper bevel cap.
		cTop := mcmpVec{copingMidR * c, wallH + copingH*0.85, -copingMidR * s}
		b.stone.AddBox(cTop, tanDir, upDir, radDir, copingArc*0.91, copingH*0.30, copingThick*0.86)
	}

	// Sunken ash bed floor inside the pit.
	ashY := r * 0.12
	b.ash.AddLathe(mcmpVec{0, 0, 0}, []mcmpLatheRing{
		{r: innerR * 1.02, y: 0.0},
		{r: innerR * 1.02, y: ashY},
		{r: innerR * 0.50, y: ashY + r*0.03},
		{r: r * 0.05, y: ashY + r*0.04},
	}, 20, true, true)

	// Inner wrought-iron fire grate (ring + 4 feet + parallel bars).
	grateY := r * 0.24
	grateR := r * 0.60
	barR := r * 0.022
	b.iron.AddTorusArc(mcmpVec{0, grateY, 0}, mcmpVec{1, 0, 0}, mcmpVec{0, 0, 1}, grateR, barR, 0, 2*math.Pi, 20, 6)
	for fi := range 4 {
		ang := math.Pi*0.25 + float64(fi)*math.Pi*0.5
		fx := grateR * 0.88 * math.Cos(ang)
		fz := -grateR * 0.88 * math.Sin(ang)
		b.iron.AddCylinder(mcmpVec{fx, ashY, fz}, mcmpVec{fx, grateY, fz}, barR*1.1, barR*1.1, 6, true, true)
	}
	const barCount = 5
	for bi := range barCount {
		t := -0.75 + 1.5*float64(bi)/float64(barCount-1)
		z := t * grateR
		halfX := math.Sqrt(max(grateR*grateR-z*z, 0.01))
		b.iron.AddCylinder(mcmpVec{-halfX, grateY, z}, mcmpVec{halfX, grateY, z}, barR*0.82, barR*0.82, 6, true, true)
	}

	// Glowing coals and stacked logs resting on the grate.
	b.ember.AddLathe(mcmpVec{0, grateY + barR*0.5, 0}, []mcmpLatheRing{
		{r: grateR * 0.80, y: 0.0},
		{r: grateR * 0.62, y: r * 0.09},
		{r: grateR * 0.28, y: r * 0.16},
		{r: r * 0.04, y: r * 0.18},
	}, 16, false, true)

	for i := range max(10, cfg.logs*2) {
		ang := 2.0*math.Pi*float64(i)/float64(max(10, cfg.logs*2)) + rng.RangeF(-0.25, 0.25)
		dist := grateR * rng.RangeF(0.10, 0.72)
		cy := grateY + barR + r*0.12*(1.0-dist/(grateR*0.90))
		b.ember.addCoalChunk(mcmpVec{dist * math.Cos(ang), cy, -dist * math.Sin(ang)}, r*rng.RangeF(0.055, 0.09), rng)
	}

	mcmpBuildCampfireLogs(b, r*0.86, grateY+barR, cfg.logs, rng)
}

func mcmpGroundAndBounds(b *mcmpBuckets) ([3]float64, [3]float64) {
	minY := math.Inf(1)
	for _, m := range b.All() {
		for _, p := range m.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return [3]float64{}, [3]float64{}
	}
	shiftY := float32(-minY)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, m := range b.All() {
		for i := range m.pos {
			m.pos[i].Y += shiftY
			p := m.pos[i]
			bMin[0] = min(bMin[0], float64(p.X))
			bMin[1] = min(bMin[1], float64(p.Y))
			bMin[2] = min(bMin[2], float64(p.Z))
			bMax[0] = max(bMax[0], float64(p.X))
			bMax[1] = max(bMax[1], float64(p.Y))
			bMax[2] = max(bMax[2], float64(p.Z))
		}
	}
	// Normalize -0.0 to 0.0 for deterministic JSON output.
	for i := range 3 {
		if math.Abs(bMin[i]) < 1e-7 {
			bMin[i] = 0
		}
		if math.Abs(bMax[i]) < 1e-7 {
			bMax[i] = 0
		}
	}
	return bMin, bMax
}

// BuildMeshCampfireBuilt generates a procedural campfire, cookfire, brazier, bonfire, or firepit
// as a grounded multi-material *scenemodel.Built ready for GLB export.
func BuildMeshCampfireBuilt(opts MeshCampfireOptions) (*scenemodel.Built, MeshCampfireReport, error) {
	cfg, err := mcmpResolveOptions(opts)
	if err != nil {
		return nil, MeshCampfireReport{}, err
	}

	rng := mcmpNewRNG(cfg.seed)
	var buckets mcmpBuckets
	switch cfg.style {
	case MeshCampfireStyleCampfire:
		mcmpBuildCampfire(&buckets, cfg, rng)
	case MeshCampfireStyleCookfire:
		mcmpBuildCookfire(&buckets, cfg, rng)
	case MeshCampfireStyleBrazier:
		mcmpBuildBrazier(&buckets, cfg, rng)
	case MeshCampfireStyleBonfire:
		mcmpBuildBonfire(&buckets, cfg, rng)
	case MeshCampfireStyleFirepit:
		mcmpBuildFirepit(&buckets, cfg, rng)
	}

	bMin, bMax := mcmpGroundAndBounds(&buckets)

	ashCol, _ := mcmpParseHexColor(mcmpAshColor, "ash")
	ironCol, _ := mcmpParseHexColor(mcmpIronColor, "iron")
	charcoalCol, _ := mcmpParseHexColor(mcmpCharcoalColor, "charcoal")

	emberMat := scenemodel.Material{
		Name:      "ember",
		BaseColor: charcoalCol,
		Metallic:  0,
		Roughness: mcmpUnlitRoughness,
	}
	hasEmissive := false
	if cfg.lit {
		emberMat.BaseColor = cfg.emberColor
		emberMat.Roughness = mcmpEmberRoughness
		emberMat.Emissive = math3d.Vec3{
			X: cfg.emberColor.X * mcmpEmissiveScale,
			Y: cfg.emberColor.Y * mcmpEmissiveScale,
			Z: cfg.emberColor.Z * mcmpEmissiveScale,
		}
		hasEmissive = true
	}

	type mcmpSlot struct {
		mesh *mcmpMesh
		mat  scenemodel.Material
	}
	slots := []mcmpSlot{
		{
			mesh: &buckets.stone,
			mat: scenemodel.Material{
				Name:        "stone",
				DoubleSided: true,
				BaseColor:   cfg.stoneColor,
				Metallic:    0,
				Roughness:   mcmpStoneRoughness,
			},
		},
		{
			mesh: &buckets.wood,
			mat: scenemodel.Material{
				Name:      "wood",
				BaseColor: cfg.woodColor,
				Metallic:  0,
				Roughness: mcmpWoodRoughness,
			},
		},
		{
			mesh: &buckets.ash,
			mat: scenemodel.Material{
				Name:      "ash",
				BaseColor: ashCol,
				Metallic:  0,
				Roughness: mcmpAshRoughness,
			},
		},
		{
			mesh: &buckets.iron,
			mat: scenemodel.Material{
				Name:        "iron",
				DoubleSided: true,
				BaseColor:   ironCol,
				Metallic:    mcmpIronMetallic,
				Roughness:   mcmpIronRoughness,
			},
		},
		{
			mesh: &buckets.ember,
			mat:  emberMat,
		},
	}

	var (
		parts     []scenemodel.Part
		matNames  []string
		totalVert int
		totalTris int
	)
	for _, sl := range slots {
		if sl.mesh.Empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.pos,
				Normals:   sl.mesh.nrm,
				UVs:       sl.mesh.uv,
				Indices:   authorwinding.FaceOutward(sl.mesh.pos, sl.mesh.nrm, sl.mesh.idx),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
		totalVert += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("root")
	nodeName := "campfire_" + cfg.style
	node := scene3d.NewNode(nodeName)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshCampfireReport{
		Style:       cfg.style,
		Radius:      cfg.radius,
		Stones:      cfg.stones,
		Logs:        cfg.logs,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Materials:   matNames,
		Vertices:    totalVert,
		Triangles:   totalTris,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// BuildMeshCampfireGLB generates a procedural campfire prop and writes it atomically to outPath as a GLB file.
func BuildMeshCampfireGLB(outPath string, opts MeshCampfireOptions) (MeshCampfireReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCampfireReport{}, errors.New("gen mesh campfire: output path is required")
	}
	built, rep, err := BuildMeshCampfireBuilt(opts)
	if err != nil {
		return MeshCampfireReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCampfireReport{}, fmt.Errorf("gen mesh campfire: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCampfireReport{}, fmt.Errorf("gen mesh campfire: mkdir: %w", err)
	}
	if err := mcmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCampfireReport{}, fmt.Errorf("gen mesh campfire: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mcmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mcmp-*.tmp")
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
