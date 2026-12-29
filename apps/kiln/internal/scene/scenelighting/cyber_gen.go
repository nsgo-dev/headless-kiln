package scenelighting

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural cyberpunk urban preset types for BuildCyber.
const (
	CyberTypeNeonBillboard  = "neon-billboard"
	CyberTypeVendingKiosk   = "vending-kiosk"
	CyberTypeHVACUnit       = "hvac-unit"
	CyberTypeHoloTerminal   = "holo-terminal"
	CyberTypeCyberBarricade = "cyber-barricade"
	CyberTypeRooftopDish    = "rooftop-dish"
	CyberTypeNoodleBar      = "noodle-bar"
	CyberTypeNeonAlley      = "neon-alley"
)

// Supported neon emissive color palettes for BuildCyber.
const (
	CyberNeonCyan    = "cyan"
	CyberNeonMagenta = "magenta"
	CyberNeonAmber   = "amber"
	CyberNeonLime    = "lime"
	CyberNeonCrimson = "crimson"
	CyberNeonDuo     = "duo"
)

// Defaults for procedural cyberpunk urban asset generation.
const (
	DefaultCyberType = CyberTypeNeonBillboard
	DefaultCyberNeon = CyberNeonDuo
	DefaultCyberGlow = 1.8
	DefaultCyberSeed = int64(1)
)

// CyberTypes returns all 8 supported cyberpunk urban presets in canonical order.
func CyberTypes() []string {
	return []string{
		CyberTypeNeonBillboard,
		CyberTypeVendingKiosk,
		CyberTypeHVACUnit,
		CyberTypeHoloTerminal,
		CyberTypeCyberBarricade,
		CyberTypeRooftopDish,
		CyberTypeNoodleBar,
		CyberTypeNeonAlley,
	}
}

// CyberNeons returns all 6 supported neon accent palettes in canonical order.
func CyberNeons() []string {
	return []string{
		CyberNeonCyan,
		CyberNeonMagenta,
		CyberNeonAmber,
		CyberNeonLime,
		CyberNeonCrimson,
		CyberNeonDuo,
	}
}

// CyberSpec configures procedural cyberpunk urban and rooftop asset generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type CyberSpec struct {
	Type         string  `json:"type,omitempty"`
	Neon         string  `json:"neon,omitempty"`
	Glow         float64 `json:"glow,omitempty"`
	GlowExplicit bool    `json:"-"`
	Width        float64 `json:"width,omitempty"`
	Depth        float64 `json:"depth,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Seed         int64   `json:"seed,omitempty"`
}

// CyberStats summarizes a generated procedural cyberpunk urban asset.
type CyberStats struct {
	Type        string         `json:"type"`
	Neon        string         `json:"neon"`
	Glow        float64        `json:"glow"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type cyberDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func cyberDefaultDims(preset string) (cyberDefaults, bool) {
	switch preset {
	case CyberTypeNeonBillboard:
		return cyberDefaults{Width: 4.20, Depth: 1.60, Height: 5.60}, true
	case CyberTypeVendingKiosk:
		return cyberDefaults{Width: 1.55, Depth: 1.15, Height: 2.45}, true
	case CyberTypeHVACUnit:
		return cyberDefaults{Width: 2.10, Depth: 1.35, Height: 1.45}, true
	case CyberTypeHoloTerminal:
		return cyberDefaults{Width: 1.20, Depth: 1.05, Height: 2.30}, true
	case CyberTypeCyberBarricade:
		return cyberDefaults{Width: 2.60, Depth: 0.95, Height: 1.75}, true
	case CyberTypeRooftopDish:
		return cyberDefaults{Width: 2.20, Depth: 2.20, Height: 4.40}, true
	case CyberTypeNoodleBar:
		return cyberDefaults{Width: 3.20, Depth: 2.20, Height: 2.95}, true
	case CyberTypeNeonAlley:
		return cyberDefaults{Width: 7.60, Depth: 6.80, Height: 5.60}, true
	default:
		return cyberDefaults{}, false
	}
}

type cyberNeonPalette struct {
	primaryRGB   [3]float32
	secondaryRGB [3]float32
	screenRGB    [3]float32
	primaryHex   string
	secondaryHex string
}

func cyberResolveNeon(neon string) (string, cyberNeonPalette, error) {
	n := strings.ToLower(strings.TrimSpace(neon))
	if n == "" {
		n = DefaultCyberNeon
	}
	switch n {
	case CyberNeonCyan:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{0.05, 0.94, 1.00},
			secondaryRGB: [3]float32{0.22, 0.56, 1.00},
			screenRGB:    [3]float32{0.20, 0.90, 1.00},
			primaryHex:   "#00f0ff",
			secondaryHex: "#388eff",
		}, nil
	case CyberNeonMagenta:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{1.00, 0.12, 0.78},
			secondaryRGB: [3]float32{0.62, 0.24, 1.00},
			screenRGB:    [3]float32{1.00, 0.36, 0.84},
			primaryHex:   "#ff1ec8",
			secondaryHex: "#9e3dff",
		}, nil
	case CyberNeonAmber:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{1.00, 0.66, 0.08},
			secondaryRGB: [3]float32{1.00, 0.32, 0.06},
			screenRGB:    [3]float32{1.00, 0.76, 0.28},
			primaryHex:   "#ffa814",
			secondaryHex: "#ff5210",
		}, nil
	case CyberNeonLime:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{0.34, 1.00, 0.16},
			secondaryRGB: [3]float32{0.04, 0.86, 0.56},
			screenRGB:    [3]float32{0.50, 1.00, 0.34},
			primaryHex:   "#57ff29",
			secondaryHex: "#0adb8f",
		}, nil
	case CyberNeonCrimson:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{1.00, 0.12, 0.22},
			secondaryRGB: [3]float32{1.00, 0.42, 0.12},
			screenRGB:    [3]float32{1.00, 0.28, 0.38},
			primaryHex:   "#ff1f38",
			secondaryHex: "#ff6b1f",
		}, nil
	case CyberNeonDuo:
		return n, cyberNeonPalette{
			primaryRGB:   [3]float32{0.04, 0.94, 1.00},
			secondaryRGB: [3]float32{1.00, 0.14, 0.76},
			screenRGB:    [3]float32{0.18, 0.84, 1.00},
			primaryHex:   "#0af0ff",
			secondaryHex: "#ff24c2",
		}, nil
	default:
		return "", cyberNeonPalette{}, fmt.Errorf("scene: unsupported cyber neon palette %q (want one of: %s)", neon, strings.Join(CyberNeons(), ", "))
	}
}

type cyberResolvedSpec struct {
	preset  string
	neon    string
	palette cyberNeonPalette
	glow    float64
	width   float64
	depth   float64
	height  float64
	defDims cyberDefaults
	seed    int64
}

func cyberIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func cyberResolveSpec(spec CyberSpec) (cyberResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultCyberType
	}
	defs, ok := cyberDefaultDims(preset)
	if !ok {
		return cyberResolvedSpec{}, fmt.Errorf("scene: unsupported cyber type %q (want one of: %s)", spec.Type, strings.Join(CyberTypes(), ", "))
	}

	neon, palette, err := cyberResolveNeon(spec.Neon)
	if err != nil {
		return cyberResolvedSpec{}, err
	}

	glow := spec.Glow
	if !spec.GlowExplicit && glow == 0 {
		glow = DefaultCyberGlow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 || glow > 4 {
		return cyberResolvedSpec{}, fmt.Errorf("scene: cyber glow must be in [0, 4], got %v", spec.Glow)
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	} else if !cyberIsPosFinite(w) {
		return cyberResolvedSpec{}, fmt.Errorf("scene: cyber width must be positive, got %v", spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	} else if !cyberIsPosFinite(d) {
		return cyberResolvedSpec{}, fmt.Errorf("scene: cyber depth must be positive, got %v", spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defs.Height
	} else if !cyberIsPosFinite(h) {
		return cyberResolvedSpec{}, fmt.Errorf("scene: cyber height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultCyberSeed
	}

	return cyberResolvedSpec{
		preset:  preset,
		neon:    neon,
		palette: palette,
		glow:    glow,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// cyberRNG is a deterministic xorshift64* PRNG for cyberpunk asset generation.
type cyberRNG struct {
	state uint64
}

func cyberNewRNG(seed int64) *cyberRNG {
	s := uint64(seed) ^ 0x435942455250554e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &cyberRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *cyberRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *cyberRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *cyberRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *cyberRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *cyberRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// cyberMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type cyberMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type cyberBuilderSet struct {
	steel   cyberMeshBuilder
	asphalt cyberMeshBuilder
	chassis cyberMeshBuilder
	neonPri cyberMeshBuilder
	neonSec cyberMeshBuilder
	screen  cyberMeshBuilder
	copper  cyberMeshBuilder
}

func cyberVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cyberVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cyberVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func cyberVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cyberVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cyberVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func cyberVecNorm(a [3]float64) [3]float64 {
	l := cyberVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func cyberToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func cyberClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// cyberRotEuler rotates p by X, then Y, then Z Euler angles (radians).
func cyberRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func cyberOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(cyberVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := cyberVecNorm(cyberVecCross(up, axis))
	v := cyberVecNorm(cyberVecCross(axis, u))
	return u, v
}

func (b *cyberMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := cyberVecSub(bPt, a)
	e2 := cyberVecSub(d, a)
	n := cyberVecNorm(cyberVecCross(e1, e2))
	uLen := cyberVecLen(e1) * uvScale
	vLen := cyberVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	base := uint32(len(b.Pos))
	nv := cyberToVec3(n)
	b.Pos = append(b.Pos, cyberToVec3(a), cyberToVec3(bPt), cyberToVec3(c), cyberToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *cyberMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := cyberVecSub(bPt, a)
	e2 := cyberVecSub(c, a)
	n := cyberVecNorm(cyberVecCross(e1, e2))
	uLen := cyberVecLen(e1) * uvScale
	vLen := cyberVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := cyberToVec3(n)
	b.Pos = append(b.Pos, cyberToVec3(a), cyberToVec3(bPt), cyberToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *cyberMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-5 || y1-y0 < 1e-5 || z1-z0 < 1e-5 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	// +Z front
	b.AddQuad(p001, p101, p111, p011, 1.0)
	// -Z back
	b.AddQuad(p100, p000, p010, p110, 1.0)
	// +X right
	b.AddQuad(p101, p100, p110, p111, 1.0)
	// -X left
	b.AddQuad(p000, p001, p011, p010, 1.0)
	// +Y top
	b.AddQuad(p011, p111, p110, p010, 1.0)
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *cyberMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return cyberVecAdd(center, cyberRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *cyberMeshBuilder) AddTaperedBox(cx, cz, y0, y1, w0, d0, w1, d1 float64) {
	if y1-y0 < 1e-5 {
		return
	}
	hw0, hd0 := w0*0.5, d0*0.5
	hw1, hd1 := w1*0.5, d1*0.5
	p000 := [3]float64{cx - hw0, y0, cz - hd0}
	p100 := [3]float64{cx + hw0, y0, cz - hd0}
	p101 := [3]float64{cx + hw0, y0, cz + hd0}
	p001 := [3]float64{cx - hw0, y0, cz + hd0}
	p010 := [3]float64{cx - hw1, y1, cz - hd1}
	p110 := [3]float64{cx + hw1, y1, cz - hd1}
	p111 := [3]float64{cx + hw1, y1, cz + hd1}
	p011 := [3]float64{cx - hw1, y1, cz + hd1}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *cyberMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := cyberVecSub(p1, p0)
	length := cyberVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := cyberVecScale(diff, 1.0/length)
	u, v := cyberOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := cyberVecAdd(cyberVecScale(u, ca), cyberVecScale(v, sa))
		ring0[i] = cyberVecAdd(p0, cyberVecScale(dir, r0))
		ring1[i] = cyberVecAdd(p1, cyberVecScale(dir, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1.0)
	}
	if r0 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring0[0], ring0[i+1], ring0[i], 1.0)
		}
	}
	if r1 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring1[0], ring1[i], ring1[i+1], 1.0)
		}
	}
}

func (b *cyberMeshBuilder) AddRing(center, axis [3]float64, rInner, rOuter, depth float64, segs int) {
	if segs < 8 || rOuter <= rInner || depth < 1e-5 {
		return
	}
	ax := cyberVecNorm(axis)
	u, v := cyberOrthoBasis(ax)
	half := cyberVecScale(ax, depth*0.5)
	cBack := cyberVecSub(center, half)
	cFront := cyberVecAdd(center, half)

	outB := make([][3]float64, segs)
	outF := make([][3]float64, segs)
	inB := make([][3]float64, segs)
	inF := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		dir := cyberVecAdd(cyberVecScale(u, math.Cos(ang)), cyberVecScale(v, math.Sin(ang)))
		outB[i] = cyberVecAdd(cBack, cyberVecScale(dir, rOuter))
		outF[i] = cyberVecAdd(cFront, cyberVecScale(dir, rOuter))
		inB[i] = cyberVecAdd(cBack, cyberVecScale(dir, rInner))
		inF[i] = cyberVecAdd(cFront, cyberVecScale(dir, rInner))
	}
	for i := range segs {
		j := (i + 1) % segs
		// Outer wall
		b.AddQuad(outB[i], outB[j], outF[j], outF[i], 1.0)
		// Inner wall
		b.AddQuad(inF[i], inF[j], inB[j], inB[i], 1.0)
		// Front face
		b.AddQuad(outF[i], outF[j], inF[j], inF[i], 1.0)
		// Back face
		b.AddQuad(inB[i], inB[j], outB[j], outB[i], 1.0)
	}
}

func (b *cyberMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][][3]float64, rings+1)
	for r := range rings + 1 {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([][3]float64, segs)
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			row[s] = [3]float64{
				center[0] + rx*sp*math.Cos(theta),
				center[1] + ry*cp,
				center[2] + rz*sp*math.Sin(theta),
			}
		}
		grid[r] = row
	}
	for r := range rings {
		for s := range segs {
			s2 := (s + 1) % segs
			p00 := grid[r][s]
			p10 := grid[r][s2]
			p11 := grid[r+1][s2]
			p01 := grid[r+1][s]
			if r == 0 {
				b.AddTri(p00, p11, p01, 1.0)
			} else if r == rings-1 {
				b.AddTri(p00, p10, p01, 1.0)
			} else {
				b.AddQuad(p00, p10, p11, p01, 1.0)
			}
		}
	}
}

func (b *cyberMeshBuilder) AddParabolicDish(center, axis [3]float64, radius, depth, thickness float64, segs, rings int) {
	if segs < 10 {
		segs = 10
	}
	if rings < 3 {
		rings = 3
	}
	ax := cyberVecNorm(axis)
	u, v := cyberOrthoBasis(ax)

	front := make([][][3]float64, rings+1)
	back := make([][][3]float64, rings+1)
	for r := range rings + 1 {
		t := float64(r) / float64(rings)
		rad := radius * t
		zOff := depth * t * t
		fRow := make([][3]float64, segs)
		bRow := make([][3]float64, segs)
		for s := range segs {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			dir := cyberVecAdd(cyberVecScale(u, math.Cos(ang)), cyberVecScale(v, math.Sin(ang)))
			fPt := cyberVecAdd(cyberVecAdd(center, cyberVecScale(dir, rad)), cyberVecScale(ax, zOff))
			bPt := cyberVecSub(fPt, cyberVecScale(ax, thickness))
			fRow[s] = fPt
			bRow[s] = bPt
		}
		front[r] = fRow
		back[r] = bRow
	}
	for r := range rings {
		for s := range segs {
			s2 := (s + 1) % segs
			if r == 0 {
				b.AddTri(front[0][0], front[1][s], front[1][s2], 1.0)
				b.AddTri(back[0][0], back[1][s2], back[1][s], 1.0)
			} else {
				b.AddQuad(front[r][s], front[r+1][s], front[r+1][s2], front[r][s2], 1.0)
				b.AddQuad(back[r][s], back[r][s2], back[r+1][s2], back[r+1][s], 1.0)
			}
		}
	}
	// Outer rim cap
	for s := range segs {
		s2 := (s + 1) % segs
		b.AddQuad(front[rings][s], back[rings][s], back[rings][s2], front[rings][s2], 1.0)
	}
}

func (b *cyberMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		n := cyberVecNorm([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = cyberToVec3(n)
	}
}

func (b *cyberMeshBuilder) InternalAppendFrom(src *cyberMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		p = cyberVecAdd(cyberRotEuler(p, rx, ry, rz), offset)
		b.Pos = append(b.Pos, cyberToVec3(p))

		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = cyberVecNorm(cyberRotEuler(n, rx, ry, rz))
		b.Nrm = append(b.Nrm, cyberToVec3(n))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func cyberAppendSet(dst, src *cyberBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dst.steel.InternalAppendFrom(&src.steel, offset, rx, ry, rz, scale)
	dst.asphalt.InternalAppendFrom(&src.asphalt, offset, rx, ry, rz, scale)
	dst.chassis.InternalAppendFrom(&src.chassis, offset, rx, ry, rz, scale)
	dst.neonPri.InternalAppendFrom(&src.neonPri, offset, rx, ry, rz, scale)
	dst.neonSec.InternalAppendFrom(&src.neonSec, offset, rx, ry, rz, scale)
	dst.screen.InternalAppendFrom(&src.screen, offset, rx, ry, rz, scale)
	dst.copper.InternalAppendFrom(&src.copper, offset, rx, ry, rz, scale)
}

func cyberSetBoundsY(bs *cyberBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range []*cyberMeshBuilder{
		&bs.steel, &bs.asphalt, &bs.chassis, &bs.neonPri, &bs.neonSec, &bs.screen, &bs.copper,
	} {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// BuildCyber generates a deterministic procedural cyberpunk urban or rooftop prop/diorama
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and PBR materials.
func BuildCyber(spec CyberSpec) (*sceneclothedit1.Scene, CyberStats, error) {
	norm, err := cyberResolveSpec(spec)
	if err != nil {
		return nil, CyberStats{}, err
	}

	rng := cyberNewRNG(norm.seed)
	var bs cyberBuilderSet

	switch norm.preset {
	case CyberTypeNeonBillboard:
		cyberBuildNeonBillboard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeVendingKiosk:
		cyberBuildVendingKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeHVACUnit:
		cyberBuildHVACUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeHoloTerminal:
		cyberBuildHoloTerminal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeCyberBarricade:
		cyberBuildBarricade(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeRooftopDish:
		cyberBuildRooftopDish(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeNoodleBar:
		cyberBuildNoodleBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CyberTypeNeonAlley:
		cyberBuildNeonAlley(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := cyberSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	builders := []*cyberMeshBuilder{
		&bs.steel, &bs.asphalt, &bs.chassis, &bs.neonPri, &bs.neonSec, &bs.screen, &bs.copper,
	}
	for _, b := range builders {
		b.ScaleShift(sx, sy, sz, dy)
	}

	g := float32(norm.glow)
	pal := norm.palette

	type cyberSlot struct {
		name      string
		builder   *cyberMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []cyberSlot{
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0},
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "wet_asphalt",
			builder:   &bs.asphalt,
			color:     math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1.0},
			roughness: 0.26,
			metallic:  0.06,
		},
		{
			name:      "anodized_chassis",
			builder:   &bs.chassis,
			color:     math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.28, W: 1.0},
			roughness: 0.42,
			metallic:  0.64,
		},
		{
			name:      "neon_primary",
			builder:   &bs.neonPri,
			color:     math3d.Vec4{X: pal.primaryRGB[0], Y: pal.primaryRGB[1], Z: pal.primaryRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.primaryRGB[0] * g,
				Y: pal.primaryRGB[1] * g,
				Z: pal.primaryRGB[2] * g,
			},
		},
		{
			name:      "neon_secondary",
			builder:   &bs.neonSec,
			color:     math3d.Vec4{X: pal.secondaryRGB[0], Y: pal.secondaryRGB[1], Z: pal.secondaryRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.secondaryRGB[0] * g,
				Y: pal.secondaryRGB[1] * g,
				Z: pal.secondaryRGB[2] * g,
			},
		},
		{
			name:      "holo_screen",
			builder:   &bs.screen,
			color:     math3d.Vec4{X: pal.screenRGB[0], Y: pal.screenRGB[1], Z: pal.screenRGB[2], W: 0.88},
			roughness: 0.08,
			metallic:  0.08,
			emissive: math3d.Vec3{
				X: pal.screenRGB[0] * g * 0.72,
				Y: pal.screenRGB[1] * g * 0.72,
				Z: pal.screenRGB[2] * g * 0.72,
			},
		},
		{
			name:      "copper_hazard",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: 0.74, Y: 0.44, Z: 0.16, W: 1.0},
			roughness: 0.28,
			metallic:  0.84,
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CyberStats{}, fmt.Errorf("scene: cyber %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, CyberStats{}, fmt.Errorf("scene: cyber %q produced no geometry", norm.preset)
	}

	nodeName := "cyber_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CyberStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	stats := CyberStats{
		Type:        norm.preset,
		Neon:        norm.neon,
		Glow:        scenescatter.Round6(norm.glow),
		Width:       scenescatter.Round6(norm.width),
		Depth:       scenescatter.Round6(norm.depth),
		Height:      scenescatter.Round6(norm.height),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// -----------------------------------------------------------------------------
// 1. neon-billboard: steel truss frame, angled illuminated display, neon tube
//    border strips, catwalk maintenance grate, and power conduit boxes.
// -----------------------------------------------------------------------------

func cyberBuildNeonBillboard(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	colX := w * 0.34
	trussW := 0.34
	trussD := d * 0.44
	baseH := 0.24
	catY := h * 0.44
	boardBotY := h * 0.48
	boardTopY := h * 0.94
	boardH := boardTopY - boardBotY
	boardTilt := -0.07 + rng.Signed(0.03)

	// Concrete anchor plinths and steel base plates under both truss columns.
	for _, side := range []float64{-1, 1} {
		cx := side * colX
		bs.asphalt.AddTaperedBox(cx, 0, 0, baseH, trussW+0.34, trussD+0.34, trussW+0.20, trussD+0.20)
		bs.steel.AddBox(cx-trussW*0.5-0.06, baseH, -trussD*0.5-0.06, cx+trussW*0.5+0.06, baseH+0.05, trussD*0.5+0.06)

		// Four vertical corner chords per truss leg.
		lx0, lx1 := cx-trussW*0.5, cx+trussW*0.5
		lz0, lz1 := -trussD*0.5, trussD*0.5
		topY := boardTopY - 0.18
		for _, vx := range []float64{lx0, lx1} {
			for _, vz := range []float64{lz0, lz1} {
				bs.steel.AddCylinderBetween([3]float64{vx, baseH + 0.05, vz}, [3]float64{vx, topY, vz}, 0.036, 0.032, 6)
			}
		}

		// Cross-bracing bays along the truss leg.
		bays := 7
		bayH := (topY - (baseH + 0.05)) / float64(bays)
		for i := range bays {
			y0 := baseH + 0.05 + float64(i)*bayH
			y1 := y0 + bayH
			// Front & back horizontal + diagonal
			bs.steel.AddCylinderBetween([3]float64{lx0, y1, lz1}, [3]float64{lx1, y1, lz1}, 0.02, 0.02, 5)
			bs.steel.AddCylinderBetween([3]float64{lx0, y1, lz0}, [3]float64{lx1, y1, lz0}, 0.02, 0.02, 5)
			bs.steel.AddCylinderBetween([3]float64{lx0, y0, lz1}, [3]float64{lx1, y1, lz1}, 0.018, 0.018, 5)
			bs.steel.AddCylinderBetween([3]float64{lx1, y0, lz0}, [3]float64{lx0, y1, lz0}, 0.018, 0.018, 5)
			// Side bracing
			bs.steel.AddCylinderBetween([3]float64{lx0, y0, lz0}, [3]float64{lx0, y1, lz1}, 0.016, 0.016, 5)
			bs.steel.AddCylinderBetween([3]float64{lx1, y0, lz1}, [3]float64{lx1, y1, lz0}, 0.016, 0.016, 5)
		}
	}

	// Horizontal structural crossbeams tying the twin truss towers together.
	for _, yFrac := range []float64{0.26, 0.44, 0.72, 0.90} {
		y := h * yFrac
		bs.steel.AddBox(-colX, y-0.06, -trussD*0.42, colX, y+0.06, -trussD*0.24)
	}

	// Catwalk maintenance deck projecting in front of the billboard base.
	catZ0 := trussD * 0.32
	catZ1 := d * 0.50
	catW := w * 0.48
	bs.steel.AddBox(-catW, catY-0.06, catZ0, catW, catY, catZ0+0.06)
	bs.steel.AddBox(-catW, catY-0.06, catZ1-0.06, catW, catY, catZ1)
	// Slatted grate deck bars
	grateCount := 16
	for i := range grateCount {
		t := float64(i) / float64(grateCount-1)
		gx := -catW + 0.06 + t*(2*catW-0.12)
		bs.steel.AddBox(gx-0.018, catY-0.025, catZ0+0.04, gx+0.018, catY+0.01, catZ1-0.04)
	}
	// Cantilever support struts under catwalk
	for _, sx := range []float64{-colX, 0, colX} {
		bs.steel.AddCylinderBetween([3]float64{sx, catY - 0.55, trussD * 0.45}, [3]float64{sx, catY - 0.04, catZ1 - 0.05}, 0.026, 0.024, 6)
	}
	// Safety handrail posts and double rails
	railH := 0.88
	postCount := 6
	for i := range postCount {
		t := float64(i) / float64(postCount-1)
		px := -catW + t*(2*catW)
		bs.steel.AddCylinderBetween([3]float64{px, catY, catZ1 - 0.03}, [3]float64{px, catY + railH, catZ1 - 0.03}, 0.02, 0.02, 5)
	}
	bs.steel.AddCylinderBetween([3]float64{-catW, catY + railH, catZ1 - 0.03}, [3]float64{catW, catY + railH, catZ1 - 0.03}, 0.022, 0.022, 6)
	bs.steel.AddCylinderBetween([3]float64{-catW, catY + railH*0.52, catZ1 - 0.03}, [3]float64{catW, catY + railH*0.52, catZ1 - 0.03}, 0.018, 0.018, 6)

	// Angled billboard backing chassis and illuminated display screen.
	boardCenterY := 0.5 * (boardBotY + boardTopY)
	boardZ := trussD*0.26 + 0.14
	bs.chassis.AddOrientedBox([3]float64{0, boardCenterY, boardZ}, w*0.96, boardH, 0.24, boardTilt, 0, 0)

	// Recessed glowing display screen on the front face.
	screenOff := cyberRotEuler([3]float64{0, 0, 0.13}, boardTilt, 0, 0)
	screenCenter := cyberVecAdd([3]float64{0, boardCenterY, boardZ}, screenOff)
	bs.screen.AddOrientedBox(screenCenter, w*0.88, boardH*0.84, 0.04, boardTilt, 0, 0)

	// Neon tube border strips around the screen perimeter.
	hw := w * 0.46
	hh := boardH * 0.45
	toBoard := func(lx, ly, lz float64) [3]float64 {
		return cyberVecAdd([3]float64{0, boardCenterY, boardZ}, cyberRotEuler([3]float64{lx, ly, lz}, boardTilt, 0, 0))
	}
	bs.neonPri.AddCylinderBetween(toBoard(-hw, hh, 0.16), toBoard(hw, hh, 0.16), 0.032, 0.032, 6)
	bs.neonPri.AddCylinderBetween(toBoard(-hw, -hh, 0.16), toBoard(hw, -hh, 0.16), 0.032, 0.032, 6)
	bs.neonPri.AddCylinderBetween(toBoard(-hw, -hh, 0.16), toBoard(-hw, hh, 0.16), 0.032, 0.032, 6)
	bs.neonPri.AddCylinderBetween(toBoard(hw, -hh, 0.16), toBoard(hw, hh, 0.16), 0.032, 0.032, 6)

	// Secondary neon accent graphic bars & top crown tubes (seed-varied).
	barCount := 3 + rng.Intn(3)
	for i := range barCount {
		frac := -0.30 + float64(i)*(0.60/float64(max(1, barCount-1)))
		lx0 := -hw*0.72 + rng.RangeF(0, 0.35)
		lx1 := hw*0.72 - rng.RangeF(0, 0.35)
		if lx1 > lx0+0.3 {
			bs.neonSec.AddCylinderBetween(toBoard(lx0, frac*boardH, 0.175), toBoard(lx1, frac*boardH, 0.175), 0.024, 0.024, 6)
		}
	}
	// Top crown accent rail above billboard
	bs.steel.AddBox(-w*0.36, boardTopY+0.02, boardZ-0.06, w*0.36, boardTopY+0.12, boardZ+0.06)
	bs.neonSec.AddCylinderBetween([3]float64{-w * 0.34, boardTopY + 0.16, boardZ + 0.04}, [3]float64{w * 0.34, boardTopY + 0.16, boardZ + 0.04}, 0.028, 0.028, 6)

	// Rear power conduit boxes and copper supply cables running down the right truss.
	boxY := baseH + 0.55
	bs.chassis.AddBox(colX-0.22, boxY, -trussD*0.5-0.26, colX+0.22, boxY+0.62, -trussD*0.5+0.02)
	bs.chassis.AddBox(-colX-0.18, boxY+0.20, -trussD*0.5-0.22, -colX+0.18, boxY+0.68, -trussD*0.5+0.02)
	bs.neonSec.AddBox(colX-0.08, boxY+0.46, -trussD*0.5-0.27, colX+0.08, boxY+0.52, -trussD*0.5-0.25)
	bs.copper.AddCylinderBetween([3]float64{colX + 0.10, boxY + 0.62, -trussD*0.5 - 0.12}, [3]float64{colX + 0.10, boardCenterY, -trussD*0.5 - 0.12}, 0.026, 0.026, 6)
	bs.copper.AddCylinderBetween([3]float64{colX - 0.06, boxY + 0.62, -trussD*0.5 - 0.12}, [3]float64{colX - 0.06, boardCenterY - 0.3, -trussD*0.5 - 0.12}, 0.020, 0.020, 6)
}

// -----------------------------------------------------------------------------
// 2. vending-kiosk: futuristic glowing cyber vending machine / street kiosk
//    with backlit display glass, touch panel, dispense slot, roof overhang,
//    and neon header sign.
// -----------------------------------------------------------------------------

func cyberBuildVendingKiosk(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	plinthH := 0.12
	bodyH := h * 0.78
	bodyW := w * 0.88
	bodyD := d * 0.76
	zBack := -bodyD * 0.5
	zFront := bodyD * 0.5

	// Wet asphalt curb slab + steel leveling feet.
	bs.asphalt.AddBox(-w*0.5, 0, -d*0.5, w*0.5, plinthH, d*0.5)
	for _, fx := range []float64{-bodyW * 0.42, bodyW * 0.42} {
		for _, fz := range []float64{zBack + 0.10, zFront - 0.10} {
			bs.steel.AddBox(fx-0.06, plinthH, fz-0.06, fx+0.06, plinthH+0.06, fz+0.06)
		}
	}

	// Main anodized cabinet chassis.
	y0 := plinthH + 0.06
	y1 := y0 + bodyH
	bs.chassis.AddBox(-bodyW*0.5, y0, zBack, bodyW*0.5, y1, zFront)

	// Armored vertical side bumpers.
	bs.steel.AddBox(-bodyW*0.5-0.05, y0+0.04, zBack+0.04, -bodyW*0.5, y1-0.04, zFront+0.02)
	bs.steel.AddBox(bodyW*0.5, y0+0.04, zBack+0.04, bodyW*0.5+0.05, y1-0.04, zFront+0.02)

	// Left-center backlit product display window.
	winX0 := -bodyW * 0.43
	winX1 := bodyW * 0.14
	winY0 := y0 + bodyH*0.30
	winY1 := y1 - bodyH*0.10
	bs.steel.AddBox(winX0-0.03, winY0-0.03, zFront-0.01, winX1+0.03, winY1+0.03, zFront+0.03)
	bs.screen.AddBox(winX0, winY0, zFront+0.01, winX1, winY1, zFront+0.045)

	// Glowing product shelf bars & miniature cans behind/along display window.
	shelves := 4
	for i := range shelves {
		sy := winY0 + 0.08 + float64(i)*((winY1-winY0-0.16)/float64(shelves-1))
		bs.steel.AddBox(winX0+0.02, sy-0.015, zFront+0.035, winX1-0.02, sy+0.01, zFront+0.055)
		items := 4 + rng.Intn(2)
		for k := range items {
			ix := winX0 + 0.08 + float64(k)*((winX1-winX0-0.16)/float64(max(1, items-1)))
			if (i+k)%3 == 0 {
				bs.neonSec.AddBox(ix-0.025, sy+0.01, zFront+0.04, ix+0.025, sy+0.11, zFront+0.062)
			} else if (i+k)%3 == 1 {
				bs.copper.AddBox(ix-0.025, sy+0.01, zFront+0.04, ix+0.025, sy+0.10, zFront+0.062)
			} else {
				bs.neonPri.AddBox(ix-0.025, sy+0.01, zFront+0.04, ix+0.025, sy+0.12, zFront+0.062)
			}
		}
	}

	// Right-side touch interface console & credchip scanner.
	panX0 := bodyW * 0.20
	panX1 := bodyW * 0.44
	bs.steel.AddBox(panX0-0.02, y0+bodyH*0.42, zFront, panX1+0.02, y0+bodyH*0.78, zFront+0.04)
	bs.screen.AddBox(panX0, y0+bodyH*0.50, zFront+0.02, panX1, y0+bodyH*0.75, zFront+0.055)
	bs.neonPri.AddBox(panX0+0.02, y0+bodyH*0.44, zFront+0.03, panX1-0.02, y0+bodyH*0.47, zFront+0.06)

	// Dispense slot & pickup tray at bottom front.
	bs.steel.AddBox(winX0-0.02, y0+0.08, zFront-0.01, winX1+0.02, y0+bodyH*0.24, zFront+0.07)
	bs.asphalt.AddBox(winX0+0.03, y0+0.12, zFront+0.02, winX1-0.03, y0+bodyH*0.21, zFront+0.08)
	bs.neonPri.AddBox(winX0+0.04, y0+bodyH*0.215, zFront+0.05, winX1-0.04, y0+bodyH*0.232, zFront+0.08)

	// Cantilevered metal roof overhang with under-lit neon strip.
	roofZ1 := d * 0.50
	bs.steel.AddBox(-w*0.48, y1, zBack-0.04, w*0.48, y1+0.08, roofZ1)
	bs.neonSec.AddCylinderBetween([3]float64{-w * 0.44, y1 - 0.015, roofZ1 - 0.04}, [3]float64{w * 0.44, y1 - 0.015, roofZ1 - 0.04}, 0.018, 0.018, 6)

	// Neon header sign box atop the roof overhang.
	hdrY0 := y1 + 0.08
	hdrY1 := h
	bs.chassis.AddBox(-w*0.44, hdrY0, zFront-0.18, w*0.44, hdrY1-0.04, roofZ1-0.06)
	bs.screen.AddBox(-w*0.40, hdrY0+0.04, roofZ1-0.07, w*0.40, hdrY1-0.08, roofZ1-0.04)
	bs.neonPri.AddCylinderBetween([3]float64{-w * 0.42, hdrY1 - 0.04, roofZ1 - 0.03}, [3]float64{w * 0.42, hdrY1 - 0.04, roofZ1 - 0.03}, 0.024, 0.024, 6)
	bs.neonSec.AddCylinderBetween([3]float64{-w * 0.42, hdrY0 + 0.03, roofZ1 - 0.03}, [3]float64{w * 0.42, hdrY0 + 0.03, roofZ1 - 0.03}, 0.020, 0.020, 6)

	// Side copper power conduit & rear exhaust grille.
	bs.copper.AddCylinderBetween([3]float64{bodyW*0.5 + 0.07, y0 + 0.15, zBack + 0.16}, [3]float64{bodyW*0.5 + 0.07, y1 - 0.12, zBack + 0.16}, 0.022, 0.022, 6)
	bs.steel.AddBox(-bodyW*0.36, y0+0.25, zBack-0.03, bodyW*0.36, y0+bodyH*0.55, zBack)
}

// -----------------------------------------------------------------------------
// 3. hvac-unit: industrial rooftop air-conditioning / condenser unit with
//    louvered vent housing, twin spinning fan shrouds, insulated copper pipes,
//    and electrical junction box.
// -----------------------------------------------------------------------------

func cyberBuildHVACUnit(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	skidH := 0.14
	boxW := w * 0.78
	boxD := d * 0.78
	boxY0 := skidH
	boxY1 := h * 0.86
	boxX0 := -boxW * 0.56
	boxX1 := boxW * 0.44

	// Twin rooftop mounting skids and steel isolation pads.
	for _, sz := range []float64{-boxD * 0.38, boxD * 0.38} {
		bs.asphalt.AddBox(boxX0-0.06, 0, sz-0.10, boxX1+0.06, skidH*0.65, sz+0.10)
		bs.steel.AddBox(boxX0-0.04, skidH*0.65, sz-0.07, boxX1+0.04, skidH, sz+0.07)
	}

	// Main sheet-metal condenser housing with top lip flange.
	bs.chassis.AddBox(boxX0, boxY0, -boxD*0.5, boxX1, boxY1, boxD*0.5)
	bs.steel.AddBox(boxX0-0.03, boxY1-0.04, -boxD*0.5-0.03, boxX1+0.03, boxY1+0.02, boxD*0.5+0.03)

	// Angled front & back louver vent slats.
	louverCount := 7
	louverY0 := boxY0 + 0.12
	louverY1 := boxY1 - 0.14
	for i := range louverCount {
		t := float64(i) / float64(louverCount-1)
		ly := louverY0 + t*(louverY1-louverY0)
		bs.steel.AddOrientedBox([3]float64{0.5 * (boxX0 + boxX1), ly, boxD*0.5 + 0.025}, boxW*0.84, 0.055, 0.03, 0.42, 0, 0)
		bs.steel.AddOrientedBox([3]float64{0.5 * (boxX0 + boxX1), ly, -boxD*0.5 - 0.025}, boxW*0.84, 0.055, 0.03, -0.42, 0, 0)
	}

	// Twin top fan shrouds with hubs, angled fan blades, and protective grille rings.
	fanR := min(boxW*0.21, boxD*0.36)
	shroudH := h - boxY1
	fanCenterY := boxY1 + shroudH*0.5
	fanSpan := boxW * 0.24
	midX := 0.5 * (boxX0 + boxX1)
	for fi, side := range []float64{-1, 1} {
		fx := midX + side*fanSpan
		bs.steel.AddRing([3]float64{fx, fanCenterY, 0}, [3]float64{0, 1, 0}, fanR*0.86, fanR, shroudH, 16)
		// Central rotor hub
		bs.chassis.AddCylinderBetween([3]float64{fx, boxY1, 0}, [3]float64{fx, boxY1 + shroudH*0.68, 0}, fanR*0.20, fanR*0.16, 8)
		// Five angled rotor blades
		phase := rng.RangeF(0, 2*math.Pi) + float64(fi)*0.7
		for bIdx := range 5 {
			ang := phase + float64(bIdx)*(2*math.Pi/5.0)
			bx := fx + math.Cos(ang)*fanR*0.48
			bz := math.Sin(ang) * fanR * 0.48
			bs.steel.AddOrientedBox([3]float64{bx, boxY1 + shroudH*0.45, bz}, fanR*0.62, 0.018, fanR*0.22, 0.35, -ang, 0)
		}
		// Top protective grille crossbars
		bs.steel.AddCylinderBetween([3]float64{fx - fanR*0.92, h - 0.015, 0}, [3]float64{fx + fanR*0.92, h - 0.015, 0}, 0.012, 0.012, 5)
		bs.steel.AddCylinderBetween([3]float64{fx, h - 0.015, -fanR * 0.92}, [3]float64{fx, h - 0.015, fanR * 0.92}, 0.012, 0.012, 5)
	}

	// Side electrical junction box with neon status indicators & hazard plate.
	jX0 := boxX1
	jX1 := boxX1 + w*0.16
	jY0 := boxY0 + 0.22
	jY1 := boxY1 - 0.16
	bs.chassis.AddBox(jX0, jY0, -boxD*0.30, jX1, jY1, boxD*0.12)
	bs.copper.AddBox(jX1-0.01, jY0+0.06, -boxD*0.24, jX1+0.015, jY0+0.14, boxD*0.06)
	bs.neonPri.AddBox(jX1-0.01, jY1-0.14, -boxD*0.20, jX1+0.02, jY1-0.08, -boxD*0.10)
	bs.neonSec.AddBox(jX1-0.01, jY1-0.14, -boxD*0.04, jX1+0.02, jY1-0.08, boxD*0.04)

	// Insulated copper refrigerant pipes exiting the right manifold down to floor level.
	for pi, pz := range []float64{boxD * 0.24, boxD * 0.36} {
		pr := 0.036 - float64(pi)*0.008
		py := boxY0 + 0.28 + float64(pi)*0.22
		pOut := [3]float64{boxX1 + w*0.19, py, pz}
		pDrop := [3]float64{boxX1 + w*0.19, skidH * 0.5, pz}
		bs.copper.AddCylinderBetween([3]float64{boxX1 - 0.02, py, pz}, pOut, pr, pr, 8)
		bs.copper.AddCylinderBetween(pOut, pDrop, pr, pr, 8)
		bs.steel.AddSphere(pOut, pr*1.25, pr*1.25, pr*1.25, 8, 5)
	}
}

// -----------------------------------------------------------------------------
// 4. holo-terminal: street-side holographic data terminal / netrunner kiosk
//    with armored pedestal, angled keyboard console, and floating emissive
//    hologram projection panels.
// -----------------------------------------------------------------------------

func cyberBuildHoloTerminal(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	baseH := 0.14
	pedH := h * 0.44
	pedW := w * 0.54
	pedD := d * 0.56

	// Heavy grounded base plinth + tapered armored pedestal.
	bs.asphalt.AddTaperedBox(0, 0, 0, baseH, w*0.76, d*0.76, w*0.66, d*0.66)
	bs.chassis.AddTaperedBox(0, -d*0.04, baseH, baseH+pedH, pedW, pedD, pedW*0.84, pedD*0.82)

	// Corner brushed-steel armor ribs & side copper data ports.
	for _, sx := range []float64{-1, 1} {
		bs.steel.AddBox(sx*pedW*0.46-0.03, baseH, -pedD*0.36, sx*pedW*0.46+0.03, baseH+pedH, pedD*0.26)
		bs.copper.AddCylinderBetween([3]float64{sx * pedW * 0.48, baseH + pedH*0.55, 0}, [3]float64{sx * (pedW*0.48 + 0.06), baseH + pedH*0.55, 0}, 0.026, 0.022, 6)
	}
	// Vertical front accent strip on pedestal
	bs.neonSec.AddBox(-0.025, baseH+0.08, pedD*0.41, 0.025, baseH+pedH-0.08, pedD*0.44)

	// Angled keyboard & trackpad console deck.
	consY := baseH + pedH + 0.06
	consZ := d * 0.14
	bs.chassis.AddOrientedBox([3]float64{0, consY, consZ}, w*0.74, 0.10, d*0.52, 0.34, 0, 0)
	// Glowing keyboard rows & trackpad
	for row := range 3 {
		rz := consZ - 0.08 + float64(row)*0.075
		ry := consY + 0.055 - float64(row)*0.026
		bs.neonPri.AddOrientedBox([3]float64{-w * 0.08, ry, rz}, w*0.44, 0.018, 0.032, 0.34, 0, 0)
	}
	bs.screen.AddOrientedBox([3]float64{w * 0.24, consY + 0.04, consZ + 0.02}, w*0.16, 0.018, d*0.20, 0.34, 0, 0)

	// Holo-projector emitter housing & glowing emitter ring.
	emitY := baseH + pedH + 0.16
	emitZ := -d * 0.14
	bs.steel.AddRing([3]float64{0, emitY, emitZ}, [3]float64{0, 1, 0}, 0.12, 0.20, 0.09, 14)
	bs.neonPri.AddCylinderBetween([3]float64{0, emitY - 0.02, emitZ}, [3]float64{0, emitY + 0.04, emitZ}, 0.11, 0.11, 12)

	// Floating main hologram projection panel + angled flanking side wing panels.
	holoY := h * 0.74
	holoH := h * 0.36
	holoW := w * 0.80
	mainTilt := -0.06 + rng.Signed(0.03)
	bs.screen.AddOrientedBox([3]float64{0, holoY, emitZ}, holoW, holoH, 0.022, mainTilt, 0, 0)

	// Crisp glowing neon frame bars around the main hologram.
	bs.neonPri.AddOrientedBox([3]float64{0, holoY + holoH*0.52, emitZ}, holoW+0.04, 0.026, 0.028, mainTilt, 0, 0)
	bs.neonPri.AddOrientedBox([3]float64{0, holoY - holoH*0.52, emitZ}, holoW+0.04, 0.026, 0.028, mainTilt, 0, 0)

	// Flanking angled hologram wing panels.
	wingW := w * 0.34
	wingH := holoH * 0.72
	for _, side := range []float64{-1, 1} {
		wx := side * (holoW*0.5 + wingW*0.42)
		wz := emitZ + 0.12
		wy := holoY + rng.Signed(0.05)
		bs.screen.AddOrientedBox([3]float64{wx, wy, wz}, wingW, wingH, 0.018, mainTilt, -side*0.42, 0)
		bs.neonSec.AddOrientedBox([3]float64{wx, wy + wingH*0.53, wz}, wingW, 0.02, 0.022, mainTilt, -side*0.42, 0)
		bs.neonSec.AddOrientedBox([3]float64{wx, wy - wingH*0.53, wz}, wingW, 0.02, 0.022, mainTilt, -side*0.42, 0)
	}

	// Floating data readout bars in front of main hologram.
	for i := range 3 {
		by := holoY - holoH*0.26 + float64(i)*holoH*0.24
		bw := holoW * rng.RangeF(0.32, 0.68)
		bs.neonSec.AddOrientedBox([3]float64{rng.Signed(0.08), by, emitZ + 0.035}, bw, 0.022, 0.015, mainTilt, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// 5. cyber-barricade: heavy modular riot/checkpoint security barrier with
//    sloped concrete/composite armor base, glowing warning light strip, and
//    extendable energy/steel fence frame.
// -----------------------------------------------------------------------------

func cyberBuildBarricade(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	footH := 0.16
	baseH := h * 0.46
	topW := w * 0.90
	topD := d * 0.36

	// Heavy sloped concrete/composite Jersey-style armor base.
	bs.asphalt.AddBox(-w*0.5, 0, -d*0.5, w*0.5, footH, d*0.5)
	bs.asphalt.AddTaperedBox(0, 0, footH, baseH, w*0.96, d*0.86, topW, topD)

	// Side steel interlocking bumper plates & heavy anchor feet.
	for _, side := range []float64{-1, 1} {
		bs.steel.AddBox(side*w*0.48-0.04, 0, -d*0.46, side*w*0.48+0.04, baseH+0.04, d*0.46)
	}

	// Recessed glowing warning light strip + copper/hazard chevron blocks on front & rear.
	stripY := footH + (baseH-footH)*0.62
	stripZ := d * 0.34
	bs.neonPri.AddBox(-w*0.40, stripY-0.03, stripZ-0.02, w*0.40, stripY+0.03, stripZ+0.03)
	bs.neonPri.AddBox(-w*0.40, stripY-0.03, -stripZ-0.03, w*0.40, stripY+0.03, -stripZ+0.02)

	chevrons := 5
	for i := range chevrons {
		t := -0.36 + float64(i)*(0.72/float64(chevrons-1))
		cx := t * w
		bs.copper.AddOrientedBox([3]float64{cx, footH + (baseH-footH)*0.26, d * 0.42}, 0.12, 0.18, 0.04, -0.32, 0, 0.25)
	}

	// Vertical steel stanchion posts rising from the armor crown.
	postX := w * 0.42
	for _, px := range []float64{-postX, 0, postX} {
		bs.chassis.AddBox(px-0.07, baseH-0.02, -0.09, px+0.07, baseH+0.14, 0.09)
		bs.steel.AddCylinderBetween([3]float64{px, baseH + 0.12, 0}, [3]float64{px, h - 0.08, 0}, 0.042, 0.038, 8)
		// Top beacon cap
		bs.chassis.AddBox(px-0.06, h-0.10, -0.06, px+0.06, h-0.04, 0.06)
		bs.neonPri.AddSphere([3]float64{px, h - 0.025, 0}, 0.045, 0.03, 0.045, 8, 5)
	}

	// Upper & lower steel fence rails + vertical security pickets.
	railBotY := baseH + 0.18
	railTopY := h - 0.14
	bs.steel.AddBox(-postX, railBotY-0.025, -0.03, postX, railBotY+0.025, 0.03)
	bs.steel.AddBox(-postX, railTopY-0.025, -0.03, postX, railTopY+0.025, 0.03)

	pickets := 6 + rng.Intn(3)
	for i := range pickets {
		t := float64(i+1) / float64(pickets+1)
		px := -postX + t*(2*postX)
		if math.Abs(px) < 0.08 {
			continue
		}
		bs.steel.AddCylinderBetween([3]float64{px, railBotY, 0}, [3]float64{px, railTopY, 0}, 0.014, 0.014, 5)
	}

	// Horizontal glowing energy barrier plasma rods between stanchions.
	rods := 3
	for i := range rods {
		ry := railBotY + 0.14 + float64(i)*((railTopY-railBotY-0.28)/float64(rods-1))
		bs.neonSec.AddCylinderBetween([3]float64{-postX + 0.04, ry, 0.032}, [3]float64{postX - 0.04, ry, 0.032}, 0.016, 0.016, 6)
		bs.neonSec.AddCylinderBetween([3]float64{-postX + 0.04, ry, -0.032}, [3]float64{postX - 0.04, ry, -0.032}, 0.016, 0.016, 6)
	}
}

// -----------------------------------------------------------------------------
// 6. rooftop-dish: sci-fi rooftop communications relay tower with parabolic
//    dish, mast lattice, blinking red/secondary beacon, and armored base cabinet.
// -----------------------------------------------------------------------------

func cyberBuildRooftopDish(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	padH := 0.16
	cabW := w * 0.56
	cabD := d * 0.56
	cabH := h * 0.22
	mastTopY := h * 0.78

	// Grounded concrete rooftop pad & armored base equipment cabinet.
	bs.asphalt.AddBox(-w*0.42, 0, -d*0.42, w*0.42, padH, d*0.42)
	bs.chassis.AddBox(-cabW*0.5, padH, -cabD*0.5, cabW*0.5, padH+cabH, cabD*0.5)
	bs.steel.AddBox(-cabW*0.5-0.03, padH+cabH-0.04, -cabD*0.5-0.03, cabW*0.5+0.03, padH+cabH+0.04, cabD*0.5+0.03)

	// Cabinet front access panel, cooling fins, and status LED strip.
	bs.steel.AddBox(-cabW*0.36, padH+0.12, cabD*0.5, cabW*0.36, padH+cabH-0.14, cabD*0.5+0.04)
	bs.neonPri.AddBox(-cabW*0.28, padH+cabH-0.22, cabD*0.5+0.03, cabW*0.28, padH+cabH-0.17, cabD*0.5+0.055)
	bs.copper.AddCylinderBetween([3]float64{cabW*0.5 + 0.05, padH + 0.15, 0}, [3]float64{cabW*0.5 + 0.05, padH + cabH + 0.40, 0}, 0.028, 0.026, 6)

	// Four-legged tapered steel lattice mast tower rising from the cabinet roof.
	mastY0 := padH + cabH + 0.04
	botR := min(cabW, cabD) * 0.36
	topR := botR * 0.42
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		p0 := [3]float64{c[0] * botR, mastY0, c[1] * botR}
		p1 := [3]float64{c[0] * topR, mastTopY, c[1] * topR}
		bs.steel.AddCylinderBetween(p0, p1, 0.034, 0.024, 6)
	}

	bays := 5
	for i := range bays {
		t0 := float64(i) / float64(bays)
		t1 := float64(i+1) / float64(bays)
		y0 := mastY0 + t0*(mastTopY-mastY0)
		y1 := mastY0 + t1*(mastTopY-mastY0)
		r0 := botR + t0*(topR-botR)
		r1 := botR + t1*(topR-botR)
		for ci := range 4 {
			cj := (ci + 1) % 4
			a0 := [3]float64{corners[ci][0] * r0, y0, corners[ci][1] * r0}
			b0 := [3]float64{corners[cj][0] * r0, y0, corners[cj][1] * r0}
			a1 := [3]float64{corners[ci][0] * r1, y1, corners[ci][1] * r1}
			b1 := [3]float64{corners[cj][0] * r1, y1, corners[cj][1] * r1}
			bs.steel.AddCylinderBetween(a1, b1, 0.018, 0.018, 5)
			bs.steel.AddCylinderBetween(a0, b1, 0.015, 0.015, 5)
			bs.steel.AddCylinderBetween(b0, a1, 0.015, 0.015, 5)
		}
	}

	// Gimbal platform and angled parabolic communications dish.
	bs.steel.AddBox(-topR*1.3, mastTopY-0.04, -topR*1.3, topR*1.3, mastTopY+0.04, topR*1.3)
	dishAz := rng.Signed(0.35)
	dishEl := 0.42 + rng.Signed(0.10)
	dishAxis := cyberVecNorm([3]float64{
		math.Sin(dishAz) * math.Cos(dishEl),
		math.Sin(dishEl),
		math.Cos(dishAz) * math.Cos(dishEl),
	})
	dishCenter := [3]float64{0, mastTopY + 0.22, topR * 1.15}
	dishR := min(w, d) * 0.38
	dishDepth := dishR * 0.34

	bs.chassis.AddParabolicDish(dishCenter, dishAxis, dishR, dishDepth, 0.04, 18, 4)
	bs.steel.AddRing(cyberVecAdd(dishCenter, cyberVecScale(dishAxis, dishDepth)), dishAxis, dishR*0.94, dishR*1.03, 0.05, 18)

	// Feedhorn tripod struts & glowing receiver emitter at focal point.
	focusPt := cyberVecAdd(dishCenter, cyberVecScale(dishAxis, dishR*0.72))
	u, v := cyberOrthoBasis(dishAxis)
	for s := range 3 {
		ang := float64(s) * (2.0 * math.Pi / 3.0)
		rimDir := cyberVecAdd(cyberVecScale(u, math.Cos(ang)), cyberVecScale(v, math.Sin(ang)))
		rimPt := cyberVecAdd(cyberVecAdd(dishCenter, cyberVecScale(rimDir, dishR*0.86)), cyberVecScale(dishAxis, dishDepth*0.76))
		bs.steel.AddCylinderBetween(rimPt, focusPt, 0.016, 0.014, 5)
	}
	bs.chassis.AddSphere(focusPt, 0.08, 0.08, 0.08, 10, 6)
	bs.neonPri.AddSphere(cyberVecSub(focusPt, cyberVecScale(dishAxis, 0.06)), 0.055, 0.055, 0.055, 8, 5)

	// Top lightning/relay spire with glowing beacon pod.
	bs.steel.AddCylinderBetween([3]float64{0, mastTopY + 0.04, 0}, [3]float64{0, h - 0.14, 0}, 0.032, 0.016, 6)
	bs.neonSec.AddSphere([3]float64{0, h - 0.09, 0}, 0.09, 0.09, 0.09, 10, 6)
	bs.steel.AddRing([3]float64{0, h - 0.18, 0}, [3]float64{0, 1, 0}, 0.05, 0.11, 0.03, 10)
}

// -----------------------------------------------------------------------------
// 7. noodle-bar: compact cyberpunk street food stall / ramen kiosk with metal
//    awning, neon kanji-style light bars, counter with stools, steam vents,
//    and hanging lantern pods.
// -----------------------------------------------------------------------------

func cyberBuildNoodleBar(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	curbH := 0.10
	boothW := w * 0.84
	boothD := d * 0.56
	boothZ0 := -d * 0.46
	boothZ1 := boothZ0 + boothD
	boothH := h * 0.78
	counterY := curbH + 0.96

	// Rain-slicked sidewalk base & front metal drainage grate.
	bs.asphalt.AddBox(-w*0.5, 0, -d*0.5, w*0.5, curbH, d*0.5)
	bs.steel.AddBox(-w*0.44, curbH-0.01, d*0.36, w*0.44, curbH+0.012, d*0.46)

	// Kiosk booth walls: lower front base, back wall, side walls, and roof deck.
	bs.chassis.AddBox(-boothW*0.5, curbH, boothZ0, boothW*0.5, curbH+boothH, boothZ0+0.12)
	bs.chassis.AddBox(-boothW*0.5, curbH, boothZ0, -boothW*0.5+0.12, curbH+boothH, boothZ1)
	bs.chassis.AddBox(boothW*0.5-0.12, curbH, boothZ0, boothW*0.5, curbH+boothH, boothZ1)
	bs.chassis.AddBox(-boothW*0.5, curbH, boothZ1-0.12, boothW*0.5, counterY, boothZ1)
	bs.chassis.AddBox(-boothW*0.5-0.04, curbH+boothH, boothZ0-0.04, boothW*0.5+0.04, curbH+boothH+0.10, boothZ1+0.04)

	// Warm illuminated interior back menu board & serving window header.
	bs.screen.AddBox(-boothW*0.38, counterY+0.25, boothZ0+0.13, boothW*0.38, curbH+boothH-0.25, boothZ0+0.16)
	bs.neonPri.AddBox(-boothW*0.42, curbH+boothH-0.14, boothZ1-0.06, boothW*0.42, curbH+boothH-0.08, boothZ1+0.02)

	// Stainless steel serving counter ledge projecting forward.
	counterZ1 := boothZ1 + 0.30
	bs.steel.AddBox(-boothW*0.52, counterY, boothZ1-0.16, boothW*0.52, counterY+0.07, counterZ1)
	// Countertop steam pot & condiment cylinders
	bs.copper.AddCylinderBetween([3]float64{-boothW * 0.24, counterY + 0.07, boothZ1 - 0.02}, [3]float64{-boothW * 0.24, counterY + 0.28, boothZ1 - 0.02}, 0.14, 0.14, 10)
	bs.steel.AddCylinderBetween([3]float64{boothW * 0.18, counterY + 0.07, boothZ1}, [3]float64{boothW * 0.18, counterY + 0.22, boothZ1}, 0.09, 0.09, 8)

	// Three pedestal bar stools in front of the counter.
	stoolZ := counterZ1 + 0.24
	for i := range 3 {
		sx := (-0.30+float64(i)*0.30)*boothW + rng.Signed(0.03)
		bs.steel.AddCylinderBetween([3]float64{sx, curbH, stoolZ}, [3]float64{sx, curbH + 0.04, stoolZ}, 0.16, 0.14, 10)
		bs.steel.AddCylinderBetween([3]float64{sx, curbH + 0.04, stoolZ}, [3]float64{sx, curbH + 0.62, stoolZ}, 0.032, 0.032, 8)
		bs.chassis.AddCylinderBetween([3]float64{sx, curbH + 0.62, stoolZ}, [3]float64{sx, curbH + 0.69, stoolZ}, 0.17, 0.17, 10)
	}

	// Sloped corrugated metal awning overhanging the counter.
	awnY := curbH + boothH - 0.04
	awnZ := boothZ1 + 0.42
	bs.steel.AddOrientedBox([3]float64{0, awnY, awnZ}, w*0.92, 0.07, d*0.44, 0.22, 0, 0)
	for _, sx := range []float64{-boothW * 0.44, boothW * 0.44} {
		bs.steel.AddCylinderBetween([3]float64{sx, counterY + 0.45, boothZ1}, [3]float64{sx, awnY - 0.05, awnZ + 0.22}, 0.022, 0.022, 6)
	}

	// Neon kanji-style segmented light bars on the awning fascia & vertical side blade sign.
	fasciaZ := awnZ + d*0.23
	fasciaY := awnY - 0.06
	bs.chassis.AddBox(-w*0.42, fasciaY-0.16, fasciaZ-0.04, w*0.42, fasciaY+0.16, fasciaZ+0.02)
	// Horizontal and vertical stroke segments simulating stylized neon kanji glyphs
	glyphs := 4
	for gIdx := range glyphs {
		gx := (-0.30 + float64(gIdx)*0.20) * w
		bs.neonPri.AddCylinderBetween([3]float64{gx - 0.12, fasciaY + 0.08, fasciaZ + 0.04}, [3]float64{gx + 0.12, fasciaY + 0.08, fasciaZ + 0.04}, 0.018, 0.018, 5)
		bs.neonPri.AddCylinderBetween([3]float64{gx, fasciaY - 0.10, fasciaZ + 0.04}, [3]float64{gx, fasciaY + 0.10, fasciaZ + 0.04}, 0.018, 0.018, 5)
		if (gIdx+rng.Intn(2))%2 == 0 {
			bs.neonSec.AddCylinderBetween([3]float64{gx - 0.10, fasciaY - 0.04, fasciaZ + 0.04}, [3]float64{gx + 0.10, fasciaY - 0.04, fasciaZ + 0.04}, 0.016, 0.016, 5)
		}
	}

	// Vertical blade sign mounted on the right side wall.
	bladeX := boothW*0.5 + 0.24
	bs.chassis.AddBox(bladeX-0.04, counterY+0.20, boothZ1-0.08, bladeX+0.04, curbH+boothH-0.10, boothZ1+0.26)
	bs.steel.AddCylinderBetween([3]float64{boothW * 0.5, curbH + boothH - 0.25, boothZ1 + 0.06}, [3]float64{bladeX, curbH + boothH - 0.25, boothZ1 + 0.06}, 0.02, 0.02, 5)
	bs.steel.AddCylinderBetween([3]float64{boothW * 0.5, counterY + 0.35, boothZ1 + 0.06}, [3]float64{bladeX, counterY + 0.35, boothZ1 + 0.06}, 0.02, 0.02, 5)
	bs.neonSec.AddCylinderBetween([3]float64{bladeX + 0.055, counterY + 0.28, boothZ1 + 0.09}, [3]float64{bladeX + 0.055, curbH + boothH - 0.18, boothZ1 + 0.09}, 0.022, 0.022, 6)
	bs.neonSec.AddCylinderBetween([3]float64{bladeX - 0.055, counterY + 0.28, boothZ1 + 0.09}, [3]float64{bladeX - 0.055, curbH + boothH - 0.18, boothZ1 + 0.09}, 0.022, 0.022, 6)

	// Hanging glowing lantern pods suspended under the awning.
	lanterns := 4
	for i := range lanterns {
		lx := (-0.33 + float64(i)*0.22) * boothW
		lz := boothZ1 + 0.34
		lyTop := awnY - 0.08
		bs.steel.AddCylinderBetween([3]float64{lx, lyTop, lz}, [3]float64{lx, lyTop - 0.16, lz}, 0.008, 0.008, 5)
		bs.neonSec.AddSphere([3]float64{lx, lyTop - 0.28, lz}, 0.10, 0.14, 0.10, 8, 6)
		bs.chassis.AddCylinderBetween([3]float64{lx, lyTop - 0.15, lz}, [3]float64{lx, lyTop - 0.18, lz}, 0.06, 0.06, 8)
		bs.chassis.AddCylinderBetween([3]float64{lx, lyTop - 0.40, lz}, [3]float64{lx, lyTop - 0.43, lz}, 0.05, 0.05, 8)
	}

	// Rooftop stainless steam exhaust hood & twin vent stacks.
	roofY := curbH + boothH + 0.10
	bs.steel.AddBox(-boothW*0.36, roofY, boothZ0+0.16, boothW*0.24, roofY+0.26, boothZ0+0.62)
	for i, vx := range []float64{-boothW * 0.22, boothW * 0.08} {
		vh := h - roofY - float64(i)*0.10
		bs.steel.AddCylinderBetween([3]float64{vx, roofY + 0.24, boothZ0 + 0.38}, [3]float64{vx, roofY + vh - 0.06, boothZ0 + 0.38}, 0.11, 0.10, 10)
		bs.copper.AddRing([3]float64{vx, roofY + 0.34, boothZ0 + 0.38}, [3]float64{0, 1, 0}, 0.09, 0.13, 0.06, 10)
		bs.steel.AddCylinderBetween([3]float64{vx, roofY + vh - 0.06, boothZ0 + 0.38}, [3]float64{vx, roofY + vh, boothZ0 + 0.38}, 0.16, 0.04, 10)
	}
}

// -----------------------------------------------------------------------------
// 8. neon-alley: complete miniature cyberpunk rain-slicked alley diorama
//    combining wet asphalt/grate ground, neon billboard, vending kiosk,
//    noodle bar, HVAC unit, holo terminal, and cyber barricade.
// -----------------------------------------------------------------------------

func cyberBuildNeonAlley(bs *cyberBuilderSet, w, d, h float64, rng *cyberRNG) {
	groundH := 0.14

	// Rain-slicked wet asphalt roadbed + raised left/right sidewalks.
	bs.asphalt.AddBox(-w*0.5, 0, -d*0.5, w*0.5, groundH, d*0.5)
	bs.asphalt.AddBox(-w*0.5, groundH, -d*0.5, -w*0.26, groundH+0.10, d*0.5)
	bs.asphalt.AddBox(w*0.26, groundH, -d*0.5, w*0.5, groundH+0.10, d*0.5)

	// Center recessed drainage grates & glowing cyber lane guide strips.
	for i := range 5 {
		gz := -d*0.36 + float64(i)*(d*0.18)
		bs.steel.AddBox(-0.42, groundH-0.01, gz-0.18, 0.42, groundH+0.015, gz+0.18)
	}
	bs.neonPri.AddBox(-w*0.25, groundH+0.005, -d*0.46, -w*0.23, groundH+0.025, d*0.46)
	bs.neonSec.AddBox(w*0.23, groundH+0.005, -d*0.46, w*0.25, groundH+0.025, d*0.46)

	// Overhead steel utility pipe gantry spanning the alley.
	gantryY := h * 0.72
	for _, gz := range []float64{-d * 0.18, d * 0.16} {
		bs.steel.AddCylinderBetween([3]float64{-w * 0.46, groundH + 0.10, gz}, [3]float64{-w * 0.46, gantryY, gz}, 0.06, 0.055, 8)
		bs.steel.AddCylinderBetween([3]float64{w * 0.46, groundH + 0.10, gz}, [3]float64{w * 0.46, gantryY, gz}, 0.06, 0.055, 8)
		bs.steel.AddCylinderBetween([3]float64{-w * 0.46, gantryY, gz}, [3]float64{w * 0.46, gantryY, gz}, 0.05, 0.05, 8)
		bs.copper.AddCylinderBetween([3]float64{-w * 0.44, gantryY - 0.14, gz}, [3]float64{w * 0.44, gantryY - 0.14, gz}, 0.032, 0.032, 6)
		bs.neonPri.AddCylinderBetween([3]float64{-w * 0.28, gantryY - 0.24, gz}, [3]float64{w * 0.28, gantryY - 0.24, gz}, 0.022, 0.022, 6)
	}

	// 1. Tall neon billboard dominating the rear of the alley.
	var billboard cyberBuilderSet
	cyberBuildNeonBillboard(&billboard, 3.80, 1.35, h-groundH, rng)
	cyberAppendSet(bs, &billboard, [3]float64{-w * 0.08, groundH, -d * 0.36}, 0, rng.Signed(0.06), 0, 1.0)

	// 2. Noodle bar tucked along the right sidewalk.
	var noodle cyberBuilderSet
	cyberBuildNoodleBar(&noodle, 2.60, 1.75, 2.55, rng)
	cyberAppendSet(bs, &noodle, [3]float64{w * 0.34, groundH + 0.10, -d * 0.02}, 0, -math.Pi*0.5, 0, 1.0)

	// 3. Glowing vending kiosk on the left sidewalk.
	var vending cyberBuilderSet
	cyberBuildVendingKiosk(&vending, 1.35, 0.95, 2.20, rng)
	cyberAppendSet(bs, &vending, [3]float64{-w * 0.36, groundH + 0.10, d * 0.06}, 0, math.Pi*0.5, 0, 1.0)

	// 4. Industrial HVAC unit mounted on a raised steel platform on the left-rear sidewalk.
	platY := groundH + 0.10 + 1.35
	bs.steel.AddBox(-w*0.46, platY-0.06, -d*0.26, -w*0.26, platY, -d*0.04)
	bs.steel.AddCylinderBetween([3]float64{-w * 0.44, groundH + 0.10, -d * 0.24}, [3]float64{-w * 0.44, platY, -d * 0.24}, 0.04, 0.04, 6)
	bs.steel.AddCylinderBetween([3]float64{-w * 0.28, groundH + 0.10, -d * 0.06}, [3]float64{-w * 0.28, platY, -d * 0.06}, 0.04, 0.04, 6)
	var hvac cyberBuilderSet
	cyberBuildHVACUnit(&hvac, 1.45, 0.95, 1.05, rng)
	cyberAppendSet(bs, &hvac, [3]float64{-w * 0.36, platY, -d * 0.15}, 0, math.Pi*0.5, 0, 1.0)

	// 5. Cyber barricade angled near the front-left alley checkpoint.
	var barricade cyberBuilderSet
	cyberBuildBarricade(&barricade, 1.95, 0.78, 1.45, rng)
	cyberAppendSet(bs, &barricade, [3]float64{-w * 0.14, groundH, d * 0.34}, 0, 0.22+rng.Signed(0.08), 0, 1.0)

	// 6. Holo terminal on the front-right sidewalk.
	var holo cyberBuilderSet
	cyberBuildHoloTerminal(&holo, 0.98, 0.88, 1.95, rng)
	cyberAppendSet(bs, &holo, [3]float64{w * 0.34, groundH + 0.10, d * 0.32}, 0, -0.65, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with dark neon-night cyber lighting
// -----------------------------------------------------------------------------

// BuildCyberSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// cyberpunk GLB asset under dark neon-night lighting with automatic hero camera framing.
func BuildCyberSceneDoc(glbRelPath string, stats CyberStats) *sceneformat.SceneDoc {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.75)

	az := 0.44 // ~25 deg front-right
	el := 0.24 // ~14 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := cyberLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := cyberResolveNeon(stats.Neon)
	if err != nil {
		_, pal, _ = cyberResolveNeon(DefaultCyberNeon)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := float32(0.18)
	iblInt := float32(0.32)
	expVal := float32(1.12)
	fogDensity := float32(0.022)
	fogMaxOp := float32(0.84)

	keyInt := float32(1.35)
	priInt := float32(max(1.2, 2.2*stats.Glow))
	secInt := float32(max(1.0, 1.8*stats.Glow))

	modelID := "cyber_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    cyberRoundF32(camX),
			Y:    cyberRoundF32(camY),
			PosZ: cyberRoundF32(camZ),
			RotX: cyberRoundF32(camPitch),
			RotY: cyberRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "night_key",
			Name: "Night Skyline Key",
			X:    cyberRoundF32(cx - dist*0.7),
			Y:    cyberRoundF32(cy + dist*1.3),
			PosZ: cyberRoundF32(cz + dist*0.5),
			RotX: -0.78,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#5c78c8",
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_key",
			Name: "Primary Neon Glow",
			X:    cyberRoundF32(cx - spanX*0.55),
			Y:    cyberRoundF32(max(1.4, spanY*0.68)),
			PosZ: cyberRoundF32(cz + spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.primaryHex,
				Intensity: &priInt,
				Range:     cyberRoundF32(max(7.0, radius*3.5)),
			},
		},
		{
			ID:   "neon_rim",
			Name: "Secondary Neon Rim",
			X:    cyberRoundF32(cx + spanX*0.60),
			Y:    cyberRoundF32(max(1.2, spanY*0.52)),
			PosZ: cyberRoundF32(cz - spanZ*0.50),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.secondaryHex,
				Intensity: &secInt,
				Range:     cyberRoundF32(max(7.0, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Cyber " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Cyberpunk Neon - " + stats.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  "#04060e",
				Horizon: "#12162b",
				Ground:  "#06070d",
			},
			AmbientColor:     "#242d52",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         "#0e1326",
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.22,
				HeightDensity: fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildCyberSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated cyberpunk urban asset.
func BuildCyberSceneYAML(glbRelPath string, stats CyberStats) ([]byte, error) {
	doc := BuildCyberSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate cyber scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode cyber scene: %w", err)
	}
	return raw, nil
}

func cyberLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(cyberClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func cyberRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
