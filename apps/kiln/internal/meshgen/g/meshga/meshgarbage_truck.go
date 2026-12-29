package meshga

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
	mgrbtDefaultStyle = "rearloader"
	mgrbtDefaultSeed  = int64(1)
)

type mgrbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Active bool
	Lit    bool
	Seed   int64
}

type mgrbtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Active      bool       `json:"active"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgrbtResult struct {
	clikit.Result
	mgrbtReport
}

// mgrbtStyles maps the -style values of gen mesh garbage that build the 3-axle rear-loading refuse compactor, front-loading dumpster fork truck and automated side-arm truck kiln gen mesh garbagetruck made, before it was merged into garbage, to that builder's own style names.
var mgrbtStyles = map[string]string{"rear-compactor": "rearloader", "front-dumpster": "frontloader", "sideloader": "sideloader"}

// mgrbtOnly are the flags that only those presets read.
var mgrbtOnly = []string{"active", "lit"}

// mgrbtFlags are those presets' own flags.
type mgrbtFlags struct {
	active bool
	lit    bool
}

func (f *mgrbtFlags) define(fs *flag.FlagSet) {
	fs.BoolVar(&f.active, "active", false, "with -style rear-compactor, front-dumpster or sideloader, deploy the rear hopper blade, front forks or side grabber arm")
	fs.BoolVar(&f.lit, "lit", true, "with -style rear-compactor, front-dumpster or sideloader, light the headlights, taillights and amber roof strobe beacons")
}

// mgrbtArgs are the garbage flags those presets read besides their own.
type mgrbtArgs struct {
	preset                string
	width, length, height float64
	seed                  int64
	out                   string
	asJSON                bool
	flags                 mgrbtFlags
}

func mgrbtPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mgrbtRun builds -style rear-compactor, front-dumpster or sideloader with those builds' own defaults for every flag left unset: a size of 0, which takes each build's own size, and seed 1.
func mgrbtRun(a *clikit.IO, set map[string]bool, v mgrbtArgs) error {
	for _, name := range []string{"tailgate-angle", "arm-angle", "wheel-radius", "segments", "cab-color", "body-color", "steel-color", "tire-color", "glass-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	width := mgrbtPick(set, "width", v.width, 0)
	depth := mgrbtPick(set, "length", v.length, 0)
	height := mgrbtPick(set, "height", v.height, 0)
	seed := mgrbtPick(set, "seed", v.seed, mgrbtDefaultSeed)

	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return clikit.Usagef("-width must be finite and >= 0 with -style %s, got %v", v.preset, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return clikit.Usagef("-length must be finite and >= 0 with -style %s, got %v", v.preset, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0 with -style %s, got %v", v.preset, height)
	}

	opts := mgrbtOptions{
		Style:  mgrbtStyles[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Active: v.flags.active,
		Lit:    v.flags.lit,
		Seed:   seed,
	}

	rep, err := mgrbtWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mgrbtResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgarbage"},
		mgrbtReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, active=%t, lit=%t, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height,
			rep.Active, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mgrbtRNG is a deterministic splitmix64 PRNG.
type mgrbtRNG struct {
	state uint64
}

func mgrbtNewRNG(seed int64) *mgrbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mgrbtRNG{state: s}
}

func (r *mgrbtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mgrbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mgrbtRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// mgrbtVec3 is a double-precision 3D vector for geometry construction.
type mgrbtVec3 struct {
	x, y, z float64
}

func mgrbtAdd3(a, b mgrbtVec3) mgrbtVec3 {
	return mgrbtVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mgrbtSub3(a, b mgrbtVec3) mgrbtVec3 {
	return mgrbtVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mgrbtScale3(a mgrbtVec3, s float64) mgrbtVec3 {
	return mgrbtVec3{a.x * s, a.y * s, a.z * s}
}

func mgrbtCross3(a, b mgrbtVec3) mgrbtVec3 {
	return mgrbtVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mgrbtLen3(v mgrbtVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mgrbtNorm3(v mgrbtVec3) mgrbtVec3 {
	l := mgrbtLen3(v)
	if l < 1e-12 {
		return mgrbtVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mgrbtVec3{v.x * inv, v.y * inv, v.z * inv}
}

func mgrbtOrthoBasis(dir mgrbtVec3) (mgrbtVec3, mgrbtVec3) {
	d := mgrbtNorm3(dir)
	ref := mgrbtVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mgrbtVec3{1, 0, 0}
	}
	u := mgrbtNorm3(mgrbtCross3(ref, d))
	v := mgrbtNorm3(mgrbtCross3(d, u))
	return u, v
}

// mgrbtSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mgrbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgrbtSubmesh) addVertex(p, n mgrbtVec3, u, v float64) uint32 {
	n = mgrbtNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgrbtSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || a == c {
		return
	}
	m.indices = append(m.indices, a, b, c)
}

func (m *mgrbtSubmesh) addQuad(p0, p1, p2, p3 mgrbtVec3) {
	e1 := mgrbtSub3(p1, p0)
	e2 := mgrbtSub3(p3, p0)
	n := mgrbtNorm3(mgrbtCross3(e1, e2))
	uLen := mgrbtLen3(e1)
	vLen := mgrbtLen3(e2)
	if uLen < 1e-9 || vLen < 1e-9 {
		return
	}
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mgrbtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mgrbtVec3{x0, y0, z1}, mgrbtVec3{x1, y0, z1}, mgrbtVec3{x1, y1, z1}, mgrbtVec3{x0, y1, z1})
	// -Z back
	m.addQuad(mgrbtVec3{x1, y0, z0}, mgrbtVec3{x0, y0, z0}, mgrbtVec3{x0, y1, z0}, mgrbtVec3{x1, y1, z0})
	// +X right
	m.addQuad(mgrbtVec3{x1, y0, z1}, mgrbtVec3{x1, y0, z0}, mgrbtVec3{x1, y1, z0}, mgrbtVec3{x1, y1, z1})
	// -X left
	m.addQuad(mgrbtVec3{x0, y0, z0}, mgrbtVec3{x0, y0, z1}, mgrbtVec3{x0, y1, z1}, mgrbtVec3{x0, y1, z0})
	// +Y top
	m.addQuad(mgrbtVec3{x0, y1, z1}, mgrbtVec3{x1, y1, z1}, mgrbtVec3{x1, y1, z0}, mgrbtVec3{x0, y1, z0})
	// -Y bottom
	m.addQuad(mgrbtVec3{x0, y0, z0}, mgrbtVec3{x1, y0, z0}, mgrbtVec3{x1, y0, z1}, mgrbtVec3{x0, y0, z1})
}

// addFrustumBox builds a hexahedron from bottom quad b[0..3] and top quad t[0..3]
// ordered (-X,-Z), (+X,-Z), (+X,+Z), (-X,+Z).
func (m *mgrbtSubmesh) addFrustumBox(b, t [4]mgrbtVec3) {
	// Bottom (-Y)
	m.addQuad(b[0], b[1], b[2], b[3])
	// Top (+Y)
	m.addQuad(t[3], t[2], t[1], t[0])
	// Front (+Z)
	m.addQuad(b[3], b[2], t[2], t[3])
	// Back (-Z)
	m.addQuad(b[1], b[0], t[0], t[1])
	// Right (+X)
	m.addQuad(b[2], b[1], t[1], t[2])
	// Left (-X)
	m.addQuad(b[0], b[3], t[3], t[0])
}

func (m *mgrbtSubmesh) addOrientedBox(p0, p1 mgrbtVec3, width, thickness float64) {
	delta := mgrbtSub3(p1, p0)
	length := mgrbtLen3(delta)
	if length < 1e-6 || width <= 1e-6 || thickness <= 1e-6 {
		return
	}
	u, v := mgrbtOrthoBasis(delta)
	hw := mgrbtScale3(u, width*0.5)
	ht := mgrbtScale3(v, thickness*0.5)

	c00 := mgrbtSub3(mgrbtSub3(p0, hw), ht)
	c10 := mgrbtSub3(mgrbtAdd3(p0, hw), ht)
	c11 := mgrbtAdd3(mgrbtAdd3(p0, hw), ht)
	c01 := mgrbtAdd3(mgrbtSub3(p0, hw), ht)

	d00 := mgrbtSub3(mgrbtSub3(p1, hw), ht)
	d10 := mgrbtSub3(mgrbtAdd3(p1, hw), ht)
	d11 := mgrbtAdd3(mgrbtAdd3(p1, hw), ht)
	d01 := mgrbtAdd3(mgrbtSub3(p1, hw), ht)

	// Four side faces (outward normals)
	m.addQuad(c00, c10, d10, d00)
	m.addQuad(c10, c11, d11, d10)
	m.addQuad(c11, c01, d01, d11)
	m.addQuad(c01, c00, d00, d01)
	// End caps
	m.addQuad(c00, c01, c11, c10)
	m.addQuad(d00, d10, d11, d01)
}

func (m *mgrbtSubmesh) addCylinder(p0, p1 mgrbtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mgrbtSub3(p1, p0)
	length := mgrbtLen3(delta)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	d := mgrbtScale3(delta, 1.0/length)
	u, v := mgrbtOrthoBasis(d)
	slope := (r0 - r1) / length

	ring0 := make([]mgrbtVec3, segs)
	ring1 := make([]mgrbtVec3, segs)
	norms := make([]mgrbtVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgrbtAdd3(mgrbtScale3(u, ca), mgrbtScale3(v, sa))
		ring0[i] = mgrbtAdd3(p0, mgrbtScale3(radial, r0))
		ring1[i] = mgrbtAdd3(p1, mgrbtScale3(radial, r1))
		norms[i] = mgrbtNorm3(mgrbtAdd3(radial, mgrbtScale3(d, slope)))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := m.addVertex(ring0[i], norms[i], u0, 0)
		i10 := m.addVertex(ring0[j], norms[j], u1, 0)
		i11 := m.addVertex(ring1[j], norms[j], u1, length)
		i01 := m.addVertex(ring1[i], norms[i], u0, length)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mgrbtScale3(d, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring0[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capVerts[j], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := d
		cIdx := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = m.addVertex(ring1[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capVerts[i], capVerts[j])
		}
	}
}

// mgrbtMats holds one submesh per distinct PBR material.
type mgrbtMats struct {
	cab       *mgrbtSubmesh
	body      *mgrbtSubmesh
	gunmetal  *mgrbtSubmesh
	steel     *mgrbtSubmesh
	rubber    *mgrbtSubmesh
	glass     *mgrbtSubmesh
	hazard    *mgrbtSubmesh
	headlight *mgrbtSubmesh
	taillight *mgrbtSubmesh
	beacon    *mgrbtSubmesh
}

func mgrbtNewMats() *mgrbtMats {
	return &mgrbtMats{
		cab:       &mgrbtSubmesh{},
		body:      &mgrbtSubmesh{},
		gunmetal:  &mgrbtSubmesh{},
		steel:     &mgrbtSubmesh{},
		rubber:    &mgrbtSubmesh{},
		glass:     &mgrbtSubmesh{},
		hazard:    &mgrbtSubmesh{},
		headlight: &mgrbtSubmesh{},
		taillight: &mgrbtSubmesh{},
		beacon:    &mgrbtSubmesh{},
	}
}

func (ms *mgrbtMats) all() []*mgrbtSubmesh {
	return []*mgrbtSubmesh{
		ms.cab,
		ms.body,
		ms.gunmetal,
		ms.steel,
		ms.rubber,
		ms.glass,
		ms.hazard,
		ms.headlight,
		ms.taillight,
		ms.beacon,
	}
}

func mgrbtResolveDims(opts mgrbtOptions) (w, d, h float64) {
	switch opts.Style {
	case "frontloader":
		w, d, h = 2.60, 9.80, 3.65
	case "sideloader":
		w, d, h = 2.50, 8.60, 3.25
	default: // rearloader
		w, d, h = 2.55, 9.20, 3.35
	}
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	return w, d, h
}

// mgrbtAddWheel builds a heavy commercial truck wheel centered at (cx, cy, cz)
// with axle along X. If dual is true, builds a twin-tire rear wheel assembly.
func mgrbtAddWheel(ms *mgrbtMats, cx, cy, cz, radius, tireW float64, sideSign float64, dual bool) {
	if dual {
		gap := tireW * 0.16
		innerX := cx - sideSign*(tireW*0.5+gap*0.5)
		outerX := cx + sideSign*(tireW*0.5+gap*0.5)
		mgrbtAddSingleTire(ms, innerX, cy, cz, radius, tireW, sideSign, false)
		mgrbtAddSingleTire(ms, outerX, cy, cz, radius, tireW, sideSign, true)
		// Bridge hub drum between dual tires
		ms.gunmetal.addCylinder(
			mgrbtVec3{innerX, cy, cz},
			mgrbtVec3{outerX, cy, cz},
			radius*0.44, radius*0.44, 14, false, false,
		)
		return
	}
	mgrbtAddSingleTire(ms, cx, cy, cz, radius, tireW, sideSign, true)
}

func mgrbtAddSingleTire(ms *mgrbtMats, cx, cy, cz, radius, tireW float64, sideSign float64, outerHub bool) {
	segs := 20
	hw := tireW * 0.5
	bevelW := tireW * 0.13
	rimR := radius * 0.56
	shoulderR := radius * 0.94

	// Main tire tread barrel
	ms.rubber.addCylinder(
		mgrbtVec3{cx - hw + bevelW, cy, cz},
		mgrbtVec3{cx + hw - bevelW, cy, cz},
		radius, radius, segs, false, false,
	)
	// Left & right beveled shoulders
	ms.rubber.addCylinder(
		mgrbtVec3{cx - hw, cy, cz},
		mgrbtVec3{cx - hw + bevelW, cy, cz},
		shoulderR, radius, segs, true, false,
	)
	ms.rubber.addCylinder(
		mgrbtVec3{cx + hw - bevelW, cy, cz},
		mgrbtVec3{cx + hw, cy, cz},
		radius, shoulderR, segs, false, true,
	)

	// Molded tread ribs around circumference
	treadCount := 16
	for i := 0; i < treadCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(treadCount)
		ny := math.Cos(ang)
		nz := math.Sin(ang)
		py := cy + ny*(radius+0.008)
		pz := cz + nz*(radius+0.008)
		p0 := mgrbtVec3{cx - hw*0.76, py, pz}
		p1 := mgrbtVec3{cx + hw*0.76, py, pz}
		ms.rubber.addOrientedBox(p0, p1, radius*0.11, 0.022)
	}

	// Steel rim ring & dish
	rimX0 := cx - hw*0.92
	rimX1 := cx + hw*0.92
	ms.steel.addCylinder(
		mgrbtVec3{rimX0, cy, cz},
		mgrbtVec3{rimX1, cy, cz},
		rimR, rimR, 16, true, true,
	)

	// Center axle hub and lug nuts on outer face
	if outerHub {
		hubBaseX := cx + sideSign*hw*0.86
		hubTipX := cx + sideSign*(hw*1.04)
		ms.gunmetal.addCylinder(
			mgrbtVec3{hubBaseX, cy, cz},
			mgrbtVec3{hubTipX, cy, cz},
			rimR*0.42, rimR*0.34, 12, true, true,
		)
		lugR := rimR * 0.66
		for i := 0; i < 6; i++ {
			ang := 2.0 * math.Pi * float64(i) / 6.0
			ly := cy + math.Cos(ang)*lugR
			lz := cz + math.Sin(ang)*lugR
			ms.steel.addCylinder(
				mgrbtVec3{cx + sideSign*hw*0.88, ly, lz},
				mgrbtVec3{cx + sideSign*(hw*0.98), ly, lz},
				radius*0.045, radius*0.045, 6, true, true,
			)
		}
	}
}

// mgrbtAddHydraulicCyl builds a dark gunmetal cylinder barrel with a brushed steel piston rod.
func mgrbtAddHydraulicCyl(ms *mgrbtMats, p0, p1 mgrbtVec3, barrelR, rodR, barrelFrac float64) {
	delta := mgrbtSub3(p1, p0)
	length := mgrbtLen3(delta)
	if length < 1e-4 {
		return
	}
	if barrelFrac < 0.25 {
		barrelFrac = 0.25
	}
	if barrelFrac > 0.85 {
		barrelFrac = 0.85
	}
	pMid := mgrbtAdd3(p0, mgrbtScale3(delta, barrelFrac))
	// Mounting clevis collar at p0
	ms.gunmetal.addCylinder(p0, pMid, barrelR, barrelR, 12, true, true)
	// Gland nut collar
	pCollar := mgrbtAdd3(p0, mgrbtScale3(delta, math.Min(barrelFrac+0.05, 0.92)))
	ms.gunmetal.addCylinder(pMid, pCollar, barrelR*1.12, barrelR*1.12, 12, true, true)
	// Brushed chrome piston rod
	ms.steel.addCylinder(pMid, p1, rodR, rodR, 10, true, true)
}

// mgrbtAddChevronStrip adds alternating hazard-yellow and dark rubber diagonal warning bars across X.
func mgrbtAddChevronStrip(ms *mgrbtMats, xMin, xMax, yBot, yTop, zCenter, thickness float64, bars int) {
	if bars < 2 {
		bars = 2
	}
	span := xMax - xMin
	barW := span / float64(bars)
	cy := (yBot + yTop) * 0.5
	bh := yTop - yBot
	for i := 0; i < bars; i++ {
		cx := xMin + (float64(i)+0.5)*barW
		if i%2 == 0 {
			ms.hazard.addBox(cx, cy, zCenter, barW*0.96, bh, thickness)
		} else {
			ms.rubber.addBox(cx, cy, zCenter, barW*0.96, bh, thickness*0.92)
		}
	}
}

type mgrbtLayout struct {
	w, d, h    float64
	wheelR     float64
	frameY     float64
	frameH     float64
	cabFrontZ  float64
	cabBackZ   float64
	cabTopY    float64
	bodyFrontZ float64
	bodyBackZ  float64
	bodyTopY   float64
	frontAxleZ float64
	rearAxlesZ []float64
	trackHalfX float64
	dualRear   bool
}

func mgrbtComputeLayout(style string, w, d, h float64) mgrbtLayout {
	wheelR := math.Min(h*0.155, d*0.062)
	if wheelR < 0.36 {
		wheelR = 0.36
	}
	if wheelR > 0.58 {
		wheelR = 0.58
	}
	frameH := wheelR * 0.42
	frameY := wheelR*1.48 + frameH*0.5

	frontZ := d * 0.5
	rearZ := -d * 0.5

	cabLen := d * 0.215
	if style == "frontloader" {
		cabLen = d * 0.205
	} else if style == "sideloader" {
		cabLen = d * 0.225
	}
	cabFrontZ := frontZ - d*0.03
	cabBackZ := cabFrontZ - cabLen
	cabTopY := frameY + frameH*0.5 + (h-frameY-frameH*0.5)*0.82

	bodyGap := d * 0.025
	if style == "sideloader" {
		bodyGap = d * 0.035
	}
	bodyFrontZ := cabBackZ - bodyGap
	bodyBackZ := rearZ + d*0.18
	if style == "frontloader" {
		bodyBackZ = rearZ + d*0.11
	} else if style == "sideloader" {
		bodyBackZ = rearZ + d*0.10
	}

	frontAxleZ := cabFrontZ - cabLen*0.48
	var rearAxles []float64
	if style == "sideloader" {
		rearAxles = []float64{rearZ + d*0.26}
	} else {
		rearAxles = []float64{rearZ + d*0.35, rearZ + d*0.21}
	}

	return mgrbtLayout{
		w:          w,
		d:          d,
		h:          h,
		wheelR:     wheelR,
		frameY:     frameY,
		frameH:     frameH,
		cabFrontZ:  cabFrontZ,
		cabBackZ:   cabBackZ,
		cabTopY:    cabTopY,
		bodyFrontZ: bodyFrontZ,
		bodyBackZ:  bodyBackZ,
		bodyTopY:   h * 0.96,
		frontAxleZ: frontAxleZ,
		rearAxlesZ: rearAxles,
		trackHalfX: w * 0.415,
		dualRear:   true,
	}
}

// mgrbtAddChassisAndWheels builds the frame rails, axles, wheels, fuel/air tanks, and front bumper.
func mgrbtAddChassisAndWheels(ms *mgrbtMats, rng *mgrbtRNG, lo mgrbtLayout) {
	railSpanX := lo.w * 0.34
	railW := lo.w * 0.055
	frameFrontZ := lo.cabFrontZ + lo.d*0.022
	frameRearZ := lo.bodyBackZ - lo.d*0.03
	frameLen := frameFrontZ - frameRearZ
	frameMidZ := (frameFrontZ + frameRearZ) * 0.5

	// Twin longitudinal chassis rails
	for _, sx := range []float64{-1, 1} {
		ms.gunmetal.addBox(sx*railSpanX, lo.frameY, frameMidZ, railW, lo.frameH, frameLen)
	}
	// Transverse crossmembers
	crossCount := 6
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		cz := frameRearZ + t*frameLen
		ms.gunmetal.addBox(0, lo.frameY, cz, railSpanX*2.0, lo.frameH*0.72, railW*1.1)
	}

	// Front steer axle & wheels
	tireW := lo.w * 0.135
	axleY := lo.wheelR
	ms.gunmetal.addCylinder(
		mgrbtVec3{-lo.trackHalfX, axleY, lo.frontAxleZ},
		mgrbtVec3{lo.trackHalfX, axleY, lo.frontAxleZ},
		lo.wheelR*0.14, lo.wheelR*0.14, 10, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		mgrbtAddWheel(ms, sx*lo.trackHalfX, axleY, lo.frontAxleZ, lo.wheelR, tireW, sx, false)
	}

	// Rear drive axle(s), differential pumpkins, suspension leaf springs & dual wheels
	dualTireW := tireW * 0.86
	rearTrackX := lo.w * 0.385
	for _, az := range lo.rearAxlesZ {
		ms.gunmetal.addCylinder(
			mgrbtVec3{-rearTrackX, axleY, az},
			mgrbtVec3{rearTrackX, axleY, az},
			lo.wheelR*0.16, lo.wheelR*0.16, 10, true, true,
		)
		// Differential housing
		ms.gunmetal.addBox(0, axleY, az, lo.wheelR*0.56, lo.wheelR*0.52, lo.wheelR*0.54)
		for _, sx := range []float64{-1, 1} {
			mgrbtAddWheel(ms, sx*rearTrackX, axleY, az, lo.wheelR, dualTireW, sx, lo.dualRear)
			// Suspension hanger block
			ms.gunmetal.addBox(sx*railSpanX, (axleY+lo.frameY)*0.5, az, railW*1.4, lo.frameY-axleY, lo.wheelR*0.65)
		}
	}

	// Rear mudflaps behind rearmost axle
	lastRearZ := lo.rearAxlesZ[len(lo.rearAxlesZ)-1]
	flapZ := lastRearZ - lo.wheelR*1.12
	for _, sx := range []float64{-1, 1} {
		ms.rubber.addBox(sx*rearTrackX, lo.wheelR*0.72, flapZ, dualTireW*2.25, lo.wheelR*0.95, 0.03)
		ms.steel.addBox(sx*rearTrackX, lo.wheelR*1.20, flapZ, dualTireW*2.28, 0.04, 0.04)
	}

	// Under-chassis saddle fuel tank (street side, -X) & hydraulic oil tank (+X)
	midChassisZ := (lo.frontAxleZ + lo.rearAxlesZ[0]) * 0.5
	tankLen := math.Max(0.9, (lo.frontAxleZ-lo.rearAxlesZ[0])*0.34)
	tankR := lo.wheelR * 0.44
	tankY := lo.frameY - lo.frameH*0.25
	tankX := lo.w*0.39 + rng.rangeF(-0.02, 0.02)

	// Cylindrical aluminum/steel diesel fuel tank on -X
	ms.gunmetal.addCylinder(
		mgrbtVec3{-tankX, tankY, midChassisZ - tankLen*0.5},
		mgrbtVec3{-tankX, tankY, midChassisZ + tankLen*0.5},
		tankR, tankR, 14, true, true,
	)
	// Mounting straps
	for _, dz := range []float64{-tankLen * 0.30, tankLen * 0.30} {
		ms.steel.addCylinder(
			mgrbtVec3{-tankX, tankY, midChassisZ + dz - 0.03},
			mgrbtVec3{-tankX, tankY, midChassisZ + dz + 0.03},
			tankR*1.04, tankR*1.04, 14, false, false,
		)
	}

	// Rectangular hydraulic reservoir & twin air brake tanks on +X
	ms.gunmetal.addBox(tankX, tankY+0.02, midChassisZ-tankLen*0.12, tankR*1.6, tankR*1.7, tankLen*0.65)
	for _, dz := range []float64{tankLen * 0.35, tankLen * 0.52} {
		ms.gunmetal.addCylinder(
			mgrbtVec3{tankX - tankR*0.3, tankY - tankR*0.35, midChassisZ + dz},
			mgrbtVec3{tankX + tankR*0.45, tankY - tankR*0.35, midChassisZ + dz},
			tankR*0.34, tankR*0.34, 10, true, true,
		)
	}

	// Heavy front steel/rubber bumper with recessed tow hooks
	bumperZ := lo.cabFrontZ + lo.d*0.026
	bumperY := lo.frameY - lo.frameH*0.18
	ms.rubber.addBox(0, bumperY, bumperZ, lo.w*0.98, lo.frameH*1.35, lo.d*0.026)
	ms.gunmetal.addBox(0, bumperY+lo.frameH*0.62, bumperZ-lo.d*0.005, lo.w*0.94, 0.05, lo.d*0.024)
	// Tow hooks
	for _, sx := range []float64{-1, 1} {
		ms.steel.addBox(sx*lo.w*0.26, bumperY, bumperZ+lo.d*0.016, 0.08, 0.09, 0.08)
	}
	// Front license plate
	ms.steel.addBox(0, bumperY, bumperZ+lo.d*0.015, 0.34, 0.16, 0.02)
}

// mgrbtAddCab builds the flat-front municipal cab-over-engine (COE) cab with windshield,
// grille, headlights, mirrors, roof lightbar, and vertical exhaust stack.
func mgrbtAddCab(ms *mgrbtMats, rng *mgrbtRNG, lo mgrbtLayout, style string) {
	cabW := lo.w * 0.94
	cabBotY := lo.frameY + lo.frameH*0.25
	cabMidY := cabBotY + (lo.cabTopY-cabBotY)*0.52
	cabMidZ := (lo.cabFrontZ + lo.cabBackZ) * 0.5
	cabLen := lo.cabFrontZ - lo.cabBackZ

	// Lower vertical cab hull
	ms.cab.addBox(0, (cabBotY+cabMidY)*0.5, cabMidZ, cabW, cabMidY-cabBotY, cabLen)

	// Upper cab cabin with subtle aerodynamic windshield rake
	rakeZ := cabLen * 0.09
	hw := cabW * 0.5
	hwTop := cabW * 0.475
	bQuad := [4]mgrbtVec3{
		{-hw, cabMidY, lo.cabBackZ},
		{hw, cabMidY, lo.cabBackZ},
		{hw, cabMidY, lo.cabFrontZ},
		{-hw, cabMidY, lo.cabFrontZ},
	}
	tQuad := [4]mgrbtVec3{
		{-hwTop, lo.cabTopY, lo.cabBackZ},
		{hwTop, lo.cabTopY, lo.cabBackZ},
		{hwTop, lo.cabTopY, lo.cabFrontZ - rakeZ},
		{-hwTop, lo.cabTopY, lo.cabFrontZ - rakeZ},
	}
	ms.cab.addFrustumBox(bQuad, tQuad)

	// Sun visor brow above windshield
	ms.gunmetal.addBox(0, lo.cabTopY-0.06, lo.cabFrontZ-rakeZ+0.07, cabW*0.92, 0.10, 0.18)

	// Front wrap-around tinted windshield (two-pane split municipal glass)
	wsY0 := cabMidY + 0.08
	wsY1 := lo.cabTopY - 0.14
	wsFrac0 := (wsY0 - cabMidY) / (lo.cabTopY - cabMidY)
	wsFrac1 := (wsY1 - cabMidY) / (lo.cabTopY - cabMidY)
	wsZ0 := lo.cabFrontZ - rakeZ*wsFrac0 + 0.015
	wsZ1 := lo.cabFrontZ - rakeZ*wsFrac1 + 0.015
	wsHalfX := cabW * 0.43

	// Rubber gasket border
	ms.rubber.addQuad(
		mgrbtVec3{-wsHalfX - 0.04, wsY0 - 0.03, wsZ0 - 0.005},
		mgrbtVec3{wsHalfX + 0.04, wsY0 - 0.03, wsZ0 - 0.005},
		mgrbtVec3{wsHalfX + 0.02, wsY1 + 0.03, wsZ1 - 0.005},
		mgrbtVec3{-wsHalfX - 0.02, wsY1 + 0.03, wsZ1 - 0.005},
	)
	// Left & right split windshield panes
	for _, sx := range []float64{-1, 1} {
		xInner := sx * 0.025
		xOuter := sx * wsHalfX
		x0, x1 := xInner, xOuter
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		ms.glass.addQuad(
			mgrbtVec3{x0, wsY0, wsZ0 + 0.005},
			mgrbtVec3{x1, wsY0, wsZ0 + 0.005},
			mgrbtVec3{x1 * 0.98, wsY1, wsZ1 + 0.005},
			mgrbtVec3{x0 * 0.98, wsY1, wsZ1 + 0.005},
		)
	}
	// Twin windshield wipers
	for _, wx := range []float64{-cabW * 0.22, cabW * 0.16} {
		pBase := mgrbtVec3{wx, wsY0 - 0.01, wsZ0 + 0.025}
		pTip := mgrbtVec3{wx + 0.14, wsY0 + (wsY1-wsY0)*0.48, (wsZ0+wsZ1)*0.5 + 0.025}
		ms.gunmetal.addOrientedBox(pBase, pTip, 0.024, 0.02)
	}

	// Side cab door windows, door handles, entry steps & grab rails
	sideWinZ0 := lo.cabBackZ + cabLen*0.18
	sideWinZ1 := lo.cabFrontZ - cabLen*0.14
	for _, sx := range []float64{-1, 1} {
		xFace := sx * (cabW*0.5 + 0.008)
		ms.glass.addBox(xFace, (wsY0+wsY1)*0.5, (sideWinZ0+sideWinZ1)*0.5, 0.025, (wsY1-wsY0)*0.86, sideWinZ1-sideWinZ0)
		// Door handle
		ms.steel.addBox(sx*(cabW*0.5+0.02), cabMidY-0.14, lo.cabBackZ+cabLen*0.26, 0.04, 0.05, 0.16)
		// Lower cab entry steps
		ms.gunmetal.addBox(sx*(cabW*0.48), cabBotY-0.12, lo.frontAxleZ+lo.wheelR*0.65, 0.18, 0.04, 0.42)
		ms.gunmetal.addBox(sx*(cabW*0.48), cabBotY+0.12, lo.frontAxleZ+lo.wheelR*0.65, 0.14, 0.04, 0.38)
		// Vertical cab assist grab bar
		ms.steel.addCylinder(
			mgrbtVec3{sx * (cabW*0.5 + 0.045), cabBotY + 0.22, lo.cabBackZ + 0.14},
			mgrbtVec3{sx * (cabW*0.5 + 0.045), cabMidY + 0.48, lo.cabBackZ + 0.14},
			0.018, 0.018, 8, true, true,
		)
		// Wheel arch fender flare
		ms.rubber.addBox(sx*(cabW*0.5+0.03), lo.wheelR*1.62, lo.frontAxleZ, 0.10, 0.09, lo.wheelR*2.15)
	}

	// Front radiator grille with horizontal brushed steel slats
	grilleW := cabW * 0.56
	grilleH := (cabMidY - cabBotY) * 0.56
	grilleY := cabBotY + (cabMidY-cabBotY)*0.52
	grilleZ := lo.cabFrontZ + 0.015
	ms.gunmetal.addBox(0, grilleY, grilleZ, grilleW, grilleH, 0.04)
	slatCount := 4 + rng.intn(3)
	for i := 0; i < slatCount; i++ {
		t := float64(i+1) / float64(slatCount+1)
		sy := grilleY - grilleH*0.5 + t*grilleH
		ms.steel.addBox(0, sy, grilleZ+0.018, grilleW*0.92, 0.028, 0.025)
	}

	// Headlights (left & right) + turn signal pods
	hlY := cabBotY + (cabMidY-cabBotY)*0.26
	hlX := cabW * 0.36
	for _, sx := range []float64{-1, 1} {
		// Chrome bezel
		ms.steel.addBox(sx*hlX, hlY, lo.cabFrontZ+0.014, 0.28, 0.18, 0.04)
		// Emissive headlight lens
		ms.headlight.addBox(sx*hlX, hlY, lo.cabFrontZ+0.026, 0.22, 0.13, 0.028)
		// Amber corner turn indicator
		ms.beacon.addBox(sx*(hlX+0.15), hlY, lo.cabFrontZ+0.022, 0.07, 0.13, 0.028)
	}

	// Five cab roof clearance marker lights
	for i := -2; i <= 2; i++ {
		mx := float64(i) * cabW * 0.16
		ms.headlight.addBox(mx, lo.cabTopY+0.03, lo.cabFrontZ-rakeZ-0.06, 0.07, 0.04, 0.06)
	}

	// Roof amber LED warning strobe lightbar
	barW := cabW * (0.48 + rng.rangeF(-0.06, 0.08))
	barZ := cabMidZ + cabLen*0.08
	ms.gunmetal.addBox(0, lo.cabTopY+0.045, barZ, barW*1.04, 0.06, 0.22)
	ms.beacon.addBox(0, lo.cabTopY+0.105, barZ, barW, 0.09, 0.19)
	// Cab roof AC/vent unit behind lightbar
	ms.cab.addBox(0, lo.cabTopY+0.08, lo.cabBackZ+cabLen*0.26, cabW*0.36, 0.14, cabLen*0.28)

	// West-Coast style twin side mirrors
	for _, sx := range []float64{-1, 1} {
		mX := sx * (cabW*0.5 + 0.20)
		mZ := lo.cabFrontZ - cabLen*0.24
		// Upper & lower steel mirror arms
		ms.steel.addOrientedBox(
			mgrbtVec3{sx * cabW * 0.49, wsY1 - 0.05, mZ},
			mgrbtVec3{mX, wsY1 - 0.05, mZ},
			0.024, 0.024,
		)
		ms.steel.addOrientedBox(
			mgrbtVec3{sx * cabW * 0.49, wsY0 + 0.04, mZ},
			mgrbtVec3{mX, wsY0 + 0.04, mZ},
			0.024, 0.024,
		)
		// Mirror housing & glass
		ms.gunmetal.addBox(mX, (wsY0+wsY1)*0.5, mZ, 0.05, 0.36, 0.15)
		ms.steel.addBox(mX-sx*0.02, (wsY0+wsY1)*0.5, mZ-0.01, 0.02, 0.32, 0.13)
	}

	// Vertical chrome exhaust stack behind cab (street side, -X)
	stackX := -cabW * 0.44
	stackZ := lo.cabBackZ - 0.09
	stackTopY := lo.bodyTopY + 0.10
	if style == "frontloader" {
		stackX = -cabW * 0.38
		stackTopY = lo.cabTopY + 0.22
	}
	ms.steel.addCylinder(
		mgrbtVec3{stackX, lo.frameY, stackZ},
		mgrbtVec3{stackX, stackTopY, stackZ},
		0.058, 0.058, 12, true, true,
	)
	// Perforated heat shield sleeve
	ms.gunmetal.addCylinder(
		mgrbtVec3{stackX, lo.frameY + 0.55, stackZ},
		mgrbtVec3{stackX, lo.cabTopY - 0.15, stackZ},
		0.082, 0.082, 12, true, true,
	)
	// Angled exhaust turnout tip
	ms.steel.addCylinder(
		mgrbtVec3{stackX, stackTopY - 0.02, stackZ},
		mgrbtVec3{stackX - 0.12, stackTopY + 0.14, stackZ - 0.06},
		0.056, 0.052, 10, true, true,
	)
}

// mgrbtBuildRearLoader builds the classic 3-axle municipal rear-loading refuse compactor truck.
func mgrbtBuildRearLoader(ms *mgrbtMats, rng *mgrbtRNG, lo mgrbtLayout, active bool) {
	bodyBotY := lo.frameY + lo.frameH*0.5
	bodyH := lo.bodyTopY - bodyBotY
	bodyLen := lo.bodyFrontZ - lo.bodyBackZ
	bodyMidZ := (lo.bodyFrontZ + lo.bodyBackZ) * 0.5
	bodyW := lo.w * 0.96

	// Main refuse compactor box body
	ms.body.addBox(0, bodyBotY+bodyH*0.5, bodyMidZ, bodyW, bodyH, bodyLen)
	// Slight roof crown & longitudinal top stiffening rails
	ms.body.addBox(0, lo.bodyTopY+0.04, bodyMidZ, bodyW*0.86, 0.08, bodyLen*0.98)
	for _, sx := range []float64{-1, 1} {
		ms.gunmetal.addBox(sx*bodyW*0.46, lo.bodyTopY+0.04, bodyMidZ, 0.07, 0.08, bodyLen*0.99)
	}

	// External vertical structural stiffening ribs along both flanks
	ribCount := 6 + rng.intn(2)
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := lo.bodyBackZ + t*bodyLen
		for _, sx := range []float64{-1, 1} {
			ms.body.addBox(sx*(bodyW*0.5+0.028), bodyBotY+bodyH*0.5, rz, 0.06, bodyH*0.94, 0.11)
		}
	}

	// Horizontal municipal safety stripe along both sides
	stripeY := bodyBotY + bodyH*0.24
	for _, sx := range []float64{-1, 1} {
		ms.hazard.addBox(sx*(bodyW*0.5+0.015), stripeY, bodyMidZ, 0.025, 0.11, bodyLen*0.92)
	}

	// Sloped rear compactor tailgate & deep open loading hopper
	tailBackZ := -lo.d * 0.5
	tailLen := lo.bodyBackZ - tailBackZ
	hopperLipY := bodyBotY + bodyH*0.32
	tailTopZ := lo.bodyBackZ - tailLen*0.42
	hw := bodyW * 0.49

	// Upper sloped compactor tailgate housing (tapered frustum)
	tBot := [4]mgrbtVec3{
		{-hw, hopperLipY, tailBackZ + tailLen*0.14},
		{hw, hopperLipY, tailBackZ + tailLen*0.14},
		{hw, hopperLipY, lo.bodyBackZ},
		{-hw, hopperLipY, lo.bodyBackZ},
	}
	tTop := [4]mgrbtVec3{
		{-hw * 0.94, lo.bodyTopY - 0.04, tailTopZ},
		{hw * 0.94, lo.bodyTopY - 0.04, tailTopZ},
		{hw * 0.96, lo.bodyTopY, lo.bodyBackZ},
		{-hw * 0.96, lo.bodyTopY, lo.bodyBackZ},
	}
	ms.body.addFrustumBox(tBot, tTop)

	// Open lower rear loading hopper trough (gunmetal floor, side cheeks, and front lip)
	hopperFloorY := bodyBotY - 0.12
	cheekT := 0.11
	ms.gunmetal.addBox(0, hopperFloorY, (lo.bodyBackZ+tailBackZ)*0.5, bodyW*0.94, 0.12, tailLen)
	// Rear loading sill / lip
	ms.gunmetal.addBox(0, hopperFloorY+0.26, tailBackZ+0.06, bodyW*0.94, 0.46, 0.12)
	// Left & right hopper side cheeks
	for _, sx := range []float64{-1, 1} {
		ms.body.addBox(sx*(hw-cheekT*0.5), (hopperFloorY+hopperLipY)*0.5, (lo.bodyBackZ+tailBackZ)*0.5, cheekT, hopperLipY-hopperFloorY, tailLen)
	}

	// Hydraulic packer / sweep blade inside the rear hopper
	bladeY := hopperLipY + 0.12
	bladeZ := tailBackZ + tailLen*0.30
	bladeTiltZ := bladeZ - 0.18
	if active {
		// Active compaction stroke: blade swept deep into hopper trough
		bladeY = hopperFloorY + 0.28
		bladeZ = tailBackZ + tailLen*0.58
		bladeTiltZ = bladeZ + 0.22
	}
	ms.gunmetal.addOrientedBox(
		mgrbtVec3{-hw + cheekT + 0.04, bladeY, bladeZ},
		mgrbtVec3{hw - cheekT - 0.04, bladeY, bladeZ},
		0.14, 0.42,
	)
	// Safety yellow edge on packer blade
	ms.hazard.addOrientedBox(
		mgrbtVec3{-hw + cheekT + 0.05, bladeY - 0.18, bladeTiltZ},
		mgrbtVec3{hw - cheekT - 0.05, bladeY - 0.18, bladeTiltZ},
		0.05, 0.08,
	)

	// Twin rear bin-tipper lifter forks / cart dumper bar on rear sill
	for _, sx := range []float64{-0.26, 0.26} {
		bx := sx * bodyW
		pPivot := mgrbtVec3{bx, hopperFloorY + 0.34, tailBackZ + 0.02}
		pTip := mgrbtVec3{bx, hopperFloorY + 0.10, tailBackZ - 0.16}
		if active {
			// Tilted up dumping a wheelie bin into the hopper
			pTip = mgrbtVec3{bx, hopperFloorY + 0.72, tailBackZ + 0.26}
		}
		ms.gunmetal.addOrientedBox(pPivot, pTip, 0.12, 0.06)
	}

	// Twin tailgate lift hydraulic cylinders on both sides of the body-to-tailgate seam
	for _, sx := range []float64{-1, 1} {
		p0 := mgrbtVec3{sx * (hw + 0.06), bodyBotY + bodyH*0.55, lo.bodyBackZ + 0.52}
		p1 := mgrbtVec3{sx * (hw + 0.06), lo.bodyTopY - 0.18, lo.bodyBackZ - 0.38}
		mgrbtAddHydraulicCyl(ms, p0, p1, 0.075, 0.044, 0.60)
		// Flexible hydraulic hose loop
		ms.rubber.addCylinder(
			mgrbtVec3{sx * (hw + 0.05), bodyBotY + bodyH*0.42, lo.bodyBackZ + 0.18},
			mgrbtVec3{sx * (hw + 0.05), bodyBotY + bodyH*0.64, lo.bodyBackZ - 0.08},
			0.022, 0.022, 8, true, true,
		)
	}

	// Rear worker riding steps & safety grab handles at left and right rear corners
	for _, sx := range []float64{-1, 1} {
		stepX := sx * (hw + 0.11)
		stepZ := tailBackZ + 0.28
		// Diamond-plate standing platform
		ms.steel.addBox(stepX, hopperFloorY+0.06, stepZ, 0.24, 0.045, 0.48)
		ms.gunmetal.addBox(stepX, hopperFloorY+0.02, stepZ, 0.26, 0.04, 0.50)
		// Vertical rider grab rail
		ms.steel.addCylinder(
			mgrbtVec3{sx * (hw + 0.07), hopperFloorY + 0.30, tailBackZ + 0.44},
			mgrbtVec3{sx * (hw + 0.07), hopperLipY + 0.52, tailBackZ + 0.44},
			0.020, 0.020, 8, true, true,
		)
		// Hazard yellow grip sleeve
		ms.hazard.addCylinder(
			mgrbtVec3{sx * (hw + 0.07), hopperFloorY + 0.72, tailBackZ + 0.44},
			mgrbtVec3{sx * (hw + 0.07), hopperFloorY + 1.12, tailBackZ + 0.44},
			0.026, 0.026, 8, true, true,
		)
	}

	// Curbside (+X) packer control lever box
	ms.gunmetal.addBox(hw+0.07, hopperLipY+0.12, tailBackZ+0.68, 0.12, 0.22, 0.24)
	for _, dz := range []float64{-0.05, 0.05} {
		ms.hazard.addCylinder(
			mgrbtVec3{hw + 0.12, hopperLipY + 0.16, tailBackZ + 0.68 + dz},
			mgrbtVec3{hw + 0.20, hopperLipY + 0.28, tailBackZ + 0.68 + dz},
			0.012, 0.012, 6, true, true,
		)
	}

	// Rear hazard chevron warning strip, taillights, and twin top amber strobe beacons
	mgrbtAddChevronStrip(ms, -hw*0.90, hw*0.90, hopperFloorY+0.12, hopperFloorY+0.34, tailBackZ-0.015, 0.03, 10)
	for _, sx := range []float64{-1, 1} {
		// Rear taillight cluster
		ms.gunmetal.addBox(sx*hw*0.80, hopperLipY+0.20, tailBackZ+tailLen*0.13, 0.28, 0.14, 0.06)
		ms.taillight.addBox(sx*hw*0.80, hopperLipY+0.20, tailBackZ+tailLen*0.11, 0.22, 0.09, 0.04)
		// Upper tailgate amber strobe beacon
		ms.gunmetal.addCylinder(
			mgrbtVec3{sx * hw * 0.76, lo.bodyTopY - 0.04, tailTopZ + 0.12},
			mgrbtVec3{sx * hw * 0.76, lo.bodyTopY + 0.04, tailTopZ + 0.12},
			0.075, 0.075, 10, true, true,
		)
		ms.beacon.addCylinder(
			mgrbtVec3{sx * hw * 0.76, lo.bodyTopY + 0.04, tailTopZ + 0.12},
			mgrbtVec3{sx * hw * 0.76, lo.bodyTopY + 0.17, tailTopZ + 0.12},
			0.068, 0.055, 10, true, true,
		)
	}
}

// mgrbtBuildFrontLoader builds the commercial front-loading dumpster fork truck with
// twin overhead hydraulic arms, top sliding hopper hatch, and counterweight tailgate.
func mgrbtBuildFrontLoader(ms *mgrbtMats, rng *mgrbtRNG, lo mgrbtLayout, active bool) {
	bodyBotY := lo.frameY + lo.frameH*0.5
	bodyH := lo.bodyTopY - bodyBotY
	bodyLen := lo.bodyFrontZ - lo.bodyBackZ
	bodyMidZ := (lo.bodyFrontZ + lo.bodyBackZ) * 0.5
	bodyW := lo.w * 0.96
	hw := bodyW * 0.5

	// Main heavy commercial compactor body
	ms.body.addBox(0, bodyBotY+bodyH*0.5, bodyMidZ, bodyW, bodyH, bodyLen)

	// Heavy vertical & diagonal structural reinforcing ribs
	ribCount := 7 + rng.intn(2)
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := lo.bodyBackZ + t*bodyLen
		for _, sx := range []float64{-1, 1} {
			ms.body.addBox(sx*(hw+0.032), bodyBotY+bodyH*0.5, rz, 0.065, bodyH*0.95, 0.12)
		}
	}

	// Top loading hopper throat (behind cab) with angled guide walls and sliding roof hatch
	hopperLen := bodyLen * 0.34
	hopperFrontZ := lo.bodyFrontZ - 0.12
	hopperBackZ := hopperFrontZ - hopperLen
	hopperMidZ := (hopperFrontZ + hopperBackZ) * 0.5
	hopperRimH := 0.28

	// Gunmetal hopper throat surround
	ms.gunmetal.addBox(0, lo.bodyTopY+hopperRimH*0.5, hopperFrontZ, bodyW*0.92, hopperRimH, 0.10)
	ms.gunmetal.addBox(0, lo.bodyTopY+hopperRimH*0.5, hopperBackZ, bodyW*0.92, hopperRimH, 0.10)
	for _, sx := range []float64{-1, 1} {
		ms.gunmetal.addBox(sx*bodyW*0.44, lo.bodyTopY+hopperRimH*0.5, hopperMidZ, 0.10, hopperRimH, hopperLen)
		// Sliding hatch rails
		ms.steel.addBox(sx*bodyW*0.45, lo.bodyTopY+hopperRimH+0.03, hopperMidZ-hopperLen*0.35, 0.05, 0.05, hopperLen*1.85)
	}
	// Sliding top hopper cover hatch
	hatchZ := hopperMidZ
	if active {
		// Slid rearward to open top hopper for dumpster dumping
		hatchZ = hopperBackZ - hopperLen*0.46
	}
	ms.body.addBox(0, lo.bodyTopY+hopperRimH+0.05, hatchZ, bodyW*0.86, 0.06, hopperLen*0.92)

	// Cab roof steel debris-guard canopy protecting windshield
	guardY := lo.cabTopY + 0.26
	guardFrontZ := lo.cabFrontZ + 0.16
	guardBackZ := lo.cabBackZ - 0.05
	for _, sx := range []float64{-1, 1} {
		ms.gunmetal.addBox(sx*lo.w*0.45, guardY, (guardFrontZ+guardBackZ)*0.5, 0.07, 0.07, guardFrontZ-guardBackZ)
		// Front & rear support stanchions
		ms.gunmetal.addBox(sx*lo.w*0.45, (lo.cabTopY+guardY)*0.5, guardBackZ+0.12, 0.06, guardY-lo.cabTopY, 0.06)
	}
	barCount := 6
	for i := 0; i < barCount; i++ {
		t := float64(i) / float64(barCount-1)
		bz := guardBackZ + t*(guardFrontZ-guardBackZ)
		ms.steel.addBox(0, guardY, bz, lo.w*0.90, 0.04, 0.04)
	}

	// Twin massive front-loader overhead hydraulic lift arms & dumpster forks
	pivotZ := lo.bodyFrontZ - bodyLen*0.22
	pivotY := bodyBotY + bodyH*0.64
	armX := hw + 0.14
	armLen := (lo.cabFrontZ - pivotZ) + 0.68

	// Arm elevation angle: lowered forward when stowed, raised high over cab when active
	armAngle := -0.24 // radians (slightly downward toward front bumper)
	if active {
		armAngle = 0.88 // ~50 deg raised over cab roof
	}
	cosA, sinA := math.Cos(armAngle), math.Sin(armAngle)

	// Elbow & tip positions along Z-Y plane
	elbowZ := pivotZ + cosA*armLen*0.62
	elbowY := pivotY + sinA*armLen*0.62 + 0.18
	tipZ := pivotZ + cosA*armLen
	tipY := pivotY + sinA*armLen

	for _, sx := range []float64{-1, 1} {
		ax := sx * armX
		// Heavy side trunnion pivot boss
		ms.gunmetal.addCylinder(
			mgrbtVec3{sx * hw, pivotY, pivotZ},
			mgrbtVec3{ax + sx*0.08, pivotY, pivotZ},
			0.16, 0.16, 12, true, true,
		)
		// Rear arm segment (pivot -> elbow)
		ms.gunmetal.addOrientedBox(
			mgrbtVec3{ax, pivotY, pivotZ},
			mgrbtVec3{ax, elbowY, elbowZ},
			0.14, 0.22,
		)
		// Forward arm segment (elbow -> fork carriage)
		ms.gunmetal.addOrientedBox(
			mgrbtVec3{ax, elbowY, elbowZ},
			mgrbtVec3{ax, tipY, tipZ},
			0.14, 0.20,
		)
		// Hazard safety stripe on outer arm face
		ms.hazard.addOrientedBox(
			mgrbtVec3{ax + sx*0.075, elbowY, elbowZ},
			mgrbtVec3{ax + sx*0.075, tipY, tipZ},
			0.03, 0.09,
		)
		// Main lift hydraulic cylinder (lower body flank -> arm elbow)
		cylBase := mgrbtVec3{ax, bodyBotY + bodyH*0.20, pivotZ + 0.22}
		cylTop := mgrbtVec3{ax, elbowY - 0.08, elbowZ - 0.10}
		mgrbtAddHydraulicCyl(ms, cylBase, cylTop, 0.085, 0.050, 0.56)
	}

	// Heavy cross-torque tube connecting left and right lift arms
	ms.gunmetal.addCylinder(
		mgrbtVec3{-armX - 0.06, tipY, tipZ},
		mgrbtVec3{armX + 0.06, tipY, tipZ},
		0.11, 0.11, 14, true, true,
	)

	// Twin solid-steel dumpster lifting forks projecting from the torque tube
	forkLen := lo.d * 0.145
	forkAngle := 0.0 // horizontal forward when stowed
	if active {
		forkAngle = -1.15 // tilted downward to dump dumpster into top hopper
	}
	fCos, fSin := math.Cos(forkAngle), math.Sin(forkAngle)
	for _, sx := range []float64{-0.30, 0.30} {
		fx := sx * bodyW
		pRoot := mgrbtVec3{fx, tipY - 0.06, tipZ}
		pEnd := mgrbtVec3{fx, tipY - 0.06 + fSin*forkLen, tipZ + fCos*forkLen}
		pMid := mgrbtVec3{fx, tipY - 0.06 + fSin*forkLen*0.72, tipZ + fCos*forkLen*0.72}
		// Fork heel bracket
		ms.gunmetal.addBox(fx, tipY, tipZ, 0.14, 0.26, 0.22)
		// Tapered steel fork tine
		ms.gunmetal.addOrientedBox(pRoot, pMid, 0.11, 0.075)
		ms.hazard.addOrientedBox(pMid, pEnd, 0.09, 0.045)
		// Fork tilt hydraulic cylinder
		pTiltBase := mgrbtVec3{fx, elbowY + 0.10, elbowZ}
		pTiltEnd := mgrbtVec3{fx, tipY + 0.16, tipZ + 0.08}
		mgrbtAddHydraulicCyl(ms, pTiltBase, pTiltEnd, 0.055, 0.032, 0.58)
	}

	// Heavy sloped counterweight rear tailgate
	tailBackZ := -lo.d * 0.5
	tailLen := lo.bodyBackZ - tailBackZ
	tBot := [4]mgrbtVec3{
		{-hw, bodyBotY, tailBackZ},
		{hw, bodyBotY, tailBackZ},
		{hw, bodyBotY, lo.bodyBackZ},
		{-hw, bodyBotY, lo.bodyBackZ},
	}
	tTop := [4]mgrbtVec3{
		{-hw * 0.96, lo.bodyTopY, tailBackZ + tailLen*0.32},
		{hw * 0.96, lo.bodyTopY, tailBackZ + tailLen*0.32},
		{hw * 0.98, lo.bodyTopY, lo.bodyBackZ},
		{-hw * 0.98, lo.bodyTopY, lo.bodyBackZ},
	}
	ms.body.addFrustumBox(tBot, tTop)

	// Rear tailgate locking latches, chevron warning strip, taillights & strobe beacons
	mgrbtAddChevronStrip(ms, -hw*0.88, hw*0.88, bodyBotY+0.12, bodyBotY+0.36, tailBackZ-0.015, 0.03, 10)
	for _, sx := range []float64{-1, 1} {
		// Hydraulic tailgate latch
		ms.gunmetal.addBox(sx*(hw+0.05), bodyBotY+0.25, lo.bodyBackZ, 0.10, 0.22, 0.26)
		// Taillight cluster
		ms.gunmetal.addBox(sx*hw*0.76, bodyBotY+0.56, tailBackZ+0.02, 0.28, 0.14, 0.06)
		ms.taillight.addBox(sx*hw*0.76, bodyBotY+0.56, tailBackZ-0.005, 0.22, 0.09, 0.04)
		// Top amber strobe beacon
		ms.beacon.addCylinder(
			mgrbtVec3{sx * hw * 0.72, lo.bodyTopY, tailBackZ + tailLen*0.42},
			mgrbtVec3{sx * hw * 0.72, lo.bodyTopY + 0.16, tailBackZ + tailLen*0.42},
			0.068, 0.055, 10, true, true,
		)
	}
}

// mgrbtBuildSideLoader builds the suburban automated side-arm refuse truck with
// rounded compactor body and articulated curbside (+X) hydraulic grabber claw arm.
func mgrbtBuildSideLoader(ms *mgrbtMats, rng *mgrbtRNG, lo mgrbtLayout, active bool) {
	bodyBotY := lo.frameY + lo.frameH*0.5
	bodyH := lo.bodyTopY - bodyBotY
	hopperLen := (lo.bodyFrontZ - lo.bodyBackZ) * 0.24
	compFrontZ := lo.bodyFrontZ - hopperLen
	compLen := compFrontZ - lo.bodyBackZ
	compMidZ := (compFrontZ + lo.bodyBackZ) * 0.5
	bodyW := lo.w * 0.94
	hw := bodyW * 0.5

	// Sleek chamfered/rounded compactor body (lower vertical + upper tapered roof crown)
	lowerH := bodyH * 0.72
	ms.body.addBox(0, bodyBotY+lowerH*0.5, compMidZ, bodyW, lowerH, compLen)
	uBot := [4]mgrbtVec3{
		{-hw, bodyBotY + lowerH, lo.bodyBackZ},
		{hw, bodyBotY + lowerH, lo.bodyBackZ},
		{hw, bodyBotY + lowerH, compFrontZ},
		{-hw, bodyBotY + lowerH, compFrontZ},
	}
	uTop := [4]mgrbtVec3{
		{-hw * 0.78, lo.bodyTopY, lo.bodyBackZ},
		{hw * 0.78, lo.bodyTopY, lo.bodyBackZ},
		{hw * 0.78, lo.bodyTopY, compFrontZ},
		{-hw * 0.78, lo.bodyTopY, compFrontZ},
	}
	ms.body.addFrustumBox(uBot, uTop)

	// Longitudinal sleek stiffening ribs along compactor flanks
	for _, yf := range []float64{0.24, 0.56} {
		ry := bodyBotY + bodyH*yf
		for _, sx := range []float64{-1, 1} {
			ms.body.addBox(sx*(hw+0.025), ry, compMidZ, 0.05, 0.08, compLen*0.95)
		}
	}
	// Municipal teal/yellow safety stripe
	for _, sx := range []float64{-1, 1} {
		ms.hazard.addBox(sx*(hw+0.015), bodyBotY+bodyH*0.38, compMidZ, 0.024, 0.10, compLen*0.90)
	}

	// Open side-loading hopper bay directly behind the cab
	hopperMidZ := (lo.bodyFrontZ + compFrontZ) * 0.5
	hopperWallH := bodyH * 0.52
	ms.gunmetal.addBox(0, bodyBotY+0.10, hopperMidZ, bodyW*0.94, 0.20, hopperLen)
	// Front bulkhead & street-side (-X) tall hopper shield wall
	ms.body.addBox(0, bodyBotY+bodyH*0.44, lo.bodyFrontZ-0.06, bodyW*0.94, bodyH*0.88, 0.12)
	ms.body.addBox(-hw+0.06, bodyBotY+bodyH*0.44, hopperMidZ, 0.12, bodyH*0.88, hopperLen)
	// Lower curbside (+X) hopper guide lip
	ms.gunmetal.addBox(hw-0.06, bodyBotY+hopperWallH*0.5, hopperMidZ, 0.12, hopperWallH, hopperLen)
	ms.hazard.addBox(hw+0.01, bodyBotY+hopperWallH-0.05, hopperMidZ, 0.03, 0.09, hopperLen*0.92)

	// Automated curbside (+X) articulated hydraulic grabber arm assembly
	trackX := hw + 0.08
	trackY := bodyBotY + 0.26
	// Heavy slide carriage track mounted below curbside hopper
	ms.gunmetal.addBox(trackX, trackY, hopperMidZ, 0.18, 0.24, hopperLen*0.86)
	ms.steel.addCylinder(
		mgrbtVec3{trackX + 0.06, trackY + 0.06, compFrontZ + 0.08},
		mgrbtVec3{trackX + 0.06, trackY + 0.06, lo.bodyFrontZ - 0.08},
		0.030, 0.030, 10, true, true,
	)

	// Arm kinematics: stowed neatly against curbside flank vs. deployed outward to grab a bin
	pMount := mgrbtVec3{trackX + 0.06, trackY + 0.05, hopperMidZ}
	var pElbow, pWrist mgrbtVec3
	if active {
		// Extended outward to curbside (+X) and elevated to lift a wheeled bin
		pElbow = mgrbtVec3{trackX + 0.72, trackY + 0.42, hopperMidZ}
		pWrist = mgrbtVec3{trackX + 1.32, trackY + 0.18, hopperMidZ}
	} else {
		// Stowed folded upright alongside the hopper bay
		pElbow = mgrbtVec3{trackX + 0.24, trackY + 0.56, hopperMidZ - 0.12}
		pWrist = mgrbtVec3{trackX + 0.26, trackY + 0.16, hopperMidZ + 0.14}
	}

	// Articulated primary boom & forearm
	ms.gunmetal.addOrientedBox(pMount, pElbow, 0.14, 0.16)
	ms.hazard.addOrientedBox(pElbow, pWrist, 0.12, 0.14)
	// Pivot joint pins
	ms.steel.addCylinder(
		mgrbtVec3{pElbow.x, pElbow.y, pElbow.z - 0.10},
		mgrbtVec3{pElbow.x, pElbow.y, pElbow.z + 0.10},
		0.055, 0.055, 10, true, true,
	)
	// Hydraulic actuator cylinder driving the boom
	mgrbtAddHydraulicCyl(
		ms,
		mgrbtVec3{trackX + 0.04, trackY - 0.10, hopperMidZ - 0.18},
		mgrbtVec3{pElbow.x, pElbow.y - 0.04, pElbow.z - 0.06},
		0.052, 0.030, 0.58,
	)

	// Curved C-shaped rubber-padded bin grabber claws at wrist
	clawOpen := 0.22
	if active {
		clawOpen = 0.30
	}
	ms.gunmetal.addBox(pWrist.x, pWrist.y, pWrist.z, 0.14, 0.22, clawOpen*1.4)
	for _, sz := range []float64{-1, 1} {
		pJaw0 := mgrbtVec3{pWrist.x, pWrist.y, pWrist.z + sz*clawOpen*0.65}
		pJaw1 := mgrbtVec3{pWrist.x + 0.34, pWrist.y, pWrist.z + sz*clawOpen*1.05}
		pJaw2 := mgrbtVec3{pWrist.x + 0.54, pWrist.y, pWrist.z + sz*clawOpen*0.68}
		ms.gunmetal.addOrientedBox(pJaw0, pJaw1, 0.07, 0.14)
		ms.gunmetal.addOrientedBox(pJaw1, pJaw2, 0.06, 0.13)
		// Rubber grip belt pad inside claw
		ms.rubber.addOrientedBox(
			mgrbtVec3{pJaw1.x - 0.02, pJaw1.y, pJaw1.z - sz*0.035},
			mgrbtVec3{pJaw2.x - 0.02, pJaw2.y, pJaw2.z - sz*0.035},
			0.03, 0.11,
		)
	}

	// Street-side (-X) hydraulic service cabinet & access ladder
	ms.gunmetal.addBox(-hw-0.06, bodyBotY+0.42, hopperMidZ, 0.14, 0.55, hopperLen*0.58)
	ladderZ := compFrontZ - 0.35 + rng.rangeF(-0.08, 0.08)
	for _, dz := range []float64{-0.18, 0.18} {
		ms.steel.addCylinder(
			mgrbtVec3{-hw - 0.06, bodyBotY + 0.10, ladderZ + dz},
			mgrbtVec3{-hw - 0.06, bodyBotY + lowerH, ladderZ + dz},
			0.016, 0.016, 8, true, true,
		)
	}
	for i := 0; i < 5; i++ {
		ry := bodyBotY + 0.28 + float64(i)*((lowerH-0.40)/4.0)
		ms.steel.addCylinder(
			mgrbtVec3{-hw - 0.06, ry, ladderZ - 0.18},
			mgrbtVec3{-hw - 0.06, ry, ladderZ + 0.18},
			0.014, 0.014, 6, true, true,
		)
	}

	// Tapered rear ejection tailgate
	tailBackZ := -lo.d * 0.5
	tailLen := lo.bodyBackZ - tailBackZ
	tBot := [4]mgrbtVec3{
		{-hw, bodyBotY, tailBackZ},
		{hw, bodyBotY, tailBackZ},
		{hw, bodyBotY, lo.bodyBackZ},
		{-hw, bodyBotY, lo.bodyBackZ},
	}
	tTop := [4]mgrbtVec3{
		{-hw * 0.76, lo.bodyTopY, tailBackZ + tailLen*0.36},
		{hw * 0.76, lo.bodyTopY, tailBackZ + tailLen*0.36},
		{hw * 0.78, lo.bodyTopY, lo.bodyBackZ},
		{-hw * 0.78, lo.bodyTopY, lo.bodyBackZ},
	}
	ms.body.addFrustumBox(tBot, tTop)

	// Rear chevron strip, taillights & strobe beacons
	mgrbtAddChevronStrip(ms, -hw*0.86, hw*0.86, bodyBotY+0.12, bodyBotY+0.34, tailBackZ-0.015, 0.03, 10)
	for _, sx := range []float64{-1, 1} {
		ms.gunmetal.addBox(sx*hw*0.74, bodyBotY+0.52, tailBackZ+0.02, 0.26, 0.14, 0.06)
		ms.taillight.addBox(sx*hw*0.74, bodyBotY+0.52, tailBackZ-0.005, 0.20, 0.09, 0.04)
		ms.beacon.addCylinder(
			mgrbtVec3{sx * hw * 0.62, lo.bodyTopY, tailBackZ + tailLen*0.44},
			mgrbtVec3{sx * hw * 0.62, lo.bodyTopY + 0.15, tailBackZ + tailLen*0.44},
			0.065, 0.052, 10, true, true,
		)
	}
}

func mgrbtBuild(opts mgrbtOptions) (*scenemodel.Built, mgrbtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgrbtDefaultStyle
	}
	switch style {
	case "rearloader", "frontloader", "sideloader":
	default:
		return nil, mgrbtReport{}, fmt.Errorf("gen mesh garbage: unsupported style %q", style)
	}

	w, d, h := mgrbtResolveDims(mgrbtOptions{
		Style:  style,
		Width:  opts.Width,
		Depth:  opts.Depth,
		Height: opts.Height,
		Active: opts.Active,
		Lit:    opts.Lit,
		Seed:   opts.Seed,
	})
	rng := mgrbtNewRNG(opts.Seed)
	ms := mgrbtNewMats()
	lo := mgrbtComputeLayout(style, w, d, h)

	mgrbtAddChassisAndWheels(ms, rng, lo)
	mgrbtAddCab(ms, rng, lo, style)

	switch style {
	case "rearloader":
		mgrbtBuildRearLoader(ms, rng, lo, opts.Active)
	case "frontloader":
		mgrbtBuildFrontLoader(ms, rng, lo, opts.Active)
	case "sideloader":
		mgrbtBuildSideLoader(ms, rng, lo, opts.Active)
	}

	// Ground geometry cleanly so tires rest at y=0 and compute final bounds.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y += dy
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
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

	// Style-specific municipal livery colors.
	cabColor := math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.93, W: 1.0}  // municipal white
	bodyColor := math3d.Vec4{X: 0.14, Y: 0.36, Z: 0.22, W: 1.0} // municipal forest green
	switch style {
	case "frontloader":
		cabColor = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.91, W: 1.0}  // crisp white cab
		bodyColor = math3d.Vec4{X: 0.82, Y: 0.34, Z: 0.10, W: 1.0} // commercial safety orange
	case "sideloader":
		cabColor = math3d.Vec4{X: 0.12, Y: 0.42, Z: 0.36, W: 1.0}  // suburban municipal teal
		bodyColor = math3d.Vec4{X: 0.88, Y: 0.91, Z: 0.92, W: 1.0} // clean municipal white
	}

	headEmissive := math3d.Vec3{}
	tailEmissive := math3d.Vec3{}
	beaconEmissive := math3d.Vec3{}
	headColor := math3d.Vec4{X: 0.65, Y: 0.68, Z: 0.72, W: 1.0}
	tailColor := math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.06, W: 1.0}
	beaconColor := math3d.Vec4{X: 0.62, Y: 0.36, Z: 0.05, W: 1.0}
	if opts.Lit {
		headColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.86, W: 1.0}
		tailColor = math3d.Vec4{X: 0.95, Y: 0.12, Z: 0.10, W: 1.0}
		beaconColor = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.08, W: 1.0}
		headEmissive = math3d.Vec3{X: 2.20, Y: 2.05, Z: 1.65}
		tailEmissive = math3d.Vec3{X: 2.10, Y: 0.22, Z: 0.14}
		beaconEmissive = math3d.Vec3{X: 2.50, Y: 1.35, Z: 0.12}
	}

	matDefs := []struct {
		sub *mgrbtSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.cab,
			mat: scenemodel.Material{
				Name:      "garbagetruck_cab",
				BaseColor: cabColor,
				Roughness: 0.28,
				Metallic:  0.22,
			},
		},
		{
			sub: ms.body,
			mat: scenemodel.Material{
				Name:      "garbagetruck_body",
				BaseColor: bodyColor,
				Roughness: 0.42,
				Metallic:  0.26,
			},
		},
		{
			sub: ms.gunmetal,
			mat: scenemodel.Material{
				Name:      "garbagetruck_gunmetal",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.80,
			},
		},
		{
			sub: ms.steel,
			mat: scenemodel.Material{
				Name:      "garbagetruck_steel",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.92,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "garbagetruck_rubber",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.07, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "garbagetruck_glass",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.19, W: 1.0},
				Roughness: 0.10,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.hazard,
			mat: scenemodel.Material{
				Name:      "garbagetruck_hazard",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.08, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.10,
			},
		},
		{
			sub: ms.headlight,
			mat: scenemodel.Material{
				Name:      "garbagetruck_headlight",
				BaseColor: headColor,
				Emissive:  headEmissive,
				Roughness: 0.14,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.taillight,
			mat: scenemodel.Material{
				Name:      "garbagetruck_taillight",
				BaseColor: tailColor,
				Emissive:  tailEmissive,
				Roughness: 0.16,
				Metallic:  0.06,
			},
		},
		{
			sub: ms.beacon,
			mat: scenemodel.Material{
				Name:      "garbagetruck_beacon",
				BaseColor: beaconColor,
				Emissive:  beaconEmissive,
				Roughness: 0.15,
				Metallic:  0.06,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(def.sub.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("garbagetruck")
	if err := root.AddChild(node); err != nil {
		return nil, mgrbtReport{}, fmt.Errorf("gen mesh garbage: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"garbagetruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "garbagetruck",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mgrbtReport{
		Style:       style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Active:      opts.Active,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mgrbtWriteGLB(outPath string, opts mgrbtOptions) (mgrbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrbtReport{}, errors.New("gen mesh garbage: output path is required")
	}

	built, rep, err := mgrbtBuild(opts)
	if err != nil {
		return mgrbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrbtReport{}, fmt.Errorf("gen mesh garbage: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrbtReport{}, fmt.Errorf("gen mesh garbage: mkdir: %w", err)
	}
	if err := mgrbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrbtReport{}, fmt.Errorf("gen mesh garbage: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgrbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgarbagetruck-*.tmp")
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
