package meshn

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
	mnvgDefaultPreset = "quad"
	mnvgDefaultColor  = "black"
	mnvgDefaultScale  = 1.0
	mnvgDefaultSeed   = int64(1)
	mnvgMinScale      = 0.1
	mnvgMaxScale      = 20.0
)

var MeshnvgCommand = &clikit.Command{
	Name:    "meshnvg",
	Summary: "Generate procedural tactical night-vision goggles (quad GPNVG-18, dual PVS-31, mono PVS-14, stealth tri-lens, helmet rig, and cased kit) GLBs",
	Define:  mnvgDefine,
}

type mnvgOptions struct {
	Preset  string
	Scale   float64
	Glow    bool
	Flipped bool
	Color   string
	Seed    int64
}

type mnvgReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	Flipped   bool       `json:"flipped"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mnvgResult struct {
	clikit.Result
	mnvgReport
}

func mnvgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		glow    bool
		flipped bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mnvgDefaultPreset, "NVG `style`: quad, dual, mono, stealth, helmet, or cased")
	fs.Float64Var(&scale, "scale", mnvgDefaultScale, "uniform `scale` multiplier in [0.1, 20]")
	fs.BoolVar(&glow, "lit", true, "enable emissive phosphor-green or white-phosphor objective lens glow")
	fs.BoolVar(&flipped, "flipped", false, "stow NVGs in flipped-up position instead of deployed")
	fs.StringVar(&color, "color", mnvgDefaultColor, "colorway `palette`: black, tan, olive, stealth, or arctic")
	fs.Int64Var(&seed, "seed", mnvgDefaultSeed, "deterministic PRNG `seed` for cable, fastener, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh nvg takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh nvg needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "quad", "dual", "mono", "stealth", "helmet", "cased":
		default:
			return clikit.Usagef("-style must be quad, dual, mono, stealth, helmet, or cased, got %q", preset)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "black", "tan", "olive", "stealth", "arctic":
		default:
			return clikit.Usagef("-color must be black, tan, olive, stealth, or arctic, got %q", color)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mnvgMinScale || scale > mnvgMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mnvgMinScale, mnvgMaxScale, scale)
		}

		opts := mnvgOptions{
			Preset:  preset,
			Scale:   scale,
			Glow:    glow,
			Flipped: flipped,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mnvgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mnvgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshnvg"},
			mnvgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, glow=%t, flipped=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Glow, rep.Flipped, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mnvgPalette struct {
	housing [3]float64
	metal   [3]float64
	rubber  [3]float64
	lens    [3]float64
	glow    [3]float64
	shell   [3]float64
	foam    [3]float64
}

func mnvgColorPalette(name string) mnvgPalette {
	switch name {
	case "tan":
		return mnvgPalette{
			housing: [3]float64{0.62, 0.54, 0.41},
			metal:   [3]float64{0.46, 0.41, 0.34},
			rubber:  [3]float64{0.11, 0.11, 0.11},
			lens:    [3]float64{0.14, 0.36, 0.44},
			glow:    [3]float64{0.48, 0.94, 1.00}, // white-phosphor cyan-ice
			shell:   [3]float64{0.58, 0.50, 0.38},
			foam:    [3]float64{0.13, 0.13, 0.14},
		}
	case "olive":
		return mnvgPalette{
			housing: [3]float64{0.28, 0.33, 0.24},
			metal:   [3]float64{0.21, 0.23, 0.21},
			rubber:  [3]float64{0.09, 0.10, 0.09},
			lens:    [3]float64{0.08, 0.34, 0.18},
			glow:    [3]float64{0.22, 1.00, 0.36}, // phosphor green
			shell:   [3]float64{0.26, 0.31, 0.22},
			foam:    [3]float64{0.12, 0.13, 0.12},
		}
	case "stealth":
		return mnvgPalette{
			housing: [3]float64{0.08, 0.09, 0.10},
			metal:   [3]float64{0.14, 0.16, 0.18},
			rubber:  [3]float64{0.05, 0.05, 0.06},
			lens:    [3]float64{0.05, 0.42, 0.22},
			glow:    [3]float64{0.14, 1.00, 0.42}, // emerald spy green
			shell:   [3]float64{0.09, 0.10, 0.11},
			foam:    [3]float64{0.10, 0.10, 0.11},
		}
	case "arctic":
		return mnvgPalette{
			housing: [3]float64{0.80, 0.83, 0.86},
			metal:   [3]float64{0.52, 0.56, 0.60},
			rubber:  [3]float64{0.16, 0.17, 0.19},
			lens:    [3]float64{0.16, 0.38, 0.52},
			glow:    [3]float64{0.54, 0.92, 1.00}, // white-phosphor cyan
			shell:   [3]float64{0.84, 0.87, 0.90},
			foam:    [3]float64{0.16, 0.17, 0.19},
		}
	default: // black
		return mnvgPalette{
			housing: [3]float64{0.13, 0.14, 0.15},
			metal:   [3]float64{0.24, 0.26, 0.28},
			rubber:  [3]float64{0.07, 0.07, 0.08},
			lens:    [3]float64{0.07, 0.35, 0.19},
			glow:    [3]float64{0.22, 1.00, 0.35}, // phosphor green
			shell:   [3]float64{0.15, 0.16, 0.17},
			foam:    [3]float64{0.12, 0.12, 0.13},
		}
	}
}

type mnvgRNG struct {
	state uint64
}

func mnvgNewRNG(seed int64) *mnvgRNG {
	s := uint64(seed)*6364136223846793005 + 1442695040888963407
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mnvgRNG{state: s}
}

func (r *mnvgRNG) nextUint64() uint64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return r.state
}

func (r *mnvgRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mnvgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mnvgVec3 struct {
	x, y, z float64
}

func mnvgAdd(a, b mnvgVec3) mnvgVec3 {
	return mnvgVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mnvgSub(a, b mnvgVec3) mnvgVec3 {
	return mnvgVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mnvgScale(a mnvgVec3, s float64) mnvgVec3 {
	return mnvgVec3{a.x * s, a.y * s, a.z * s}
}

func mnvgCross(a, b mnvgVec3) mnvgVec3 {
	return mnvgVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mnvgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mnvgUnit(a mnvgVec3) mnvgVec3 {
	nx, ny, nz := mnvgNormalize3(a.x, a.y, a.z)
	return mnvgVec3{nx, ny, nz}
}

func mnvgOrthoBasis(axis mnvgVec3) (mnvgVec3, mnvgVec3, mnvgVec3) {
	w := mnvgUnit(axis)
	ref := mnvgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mnvgVec3{1, 0, 0}
	}
	u := mnvgUnit(mnvgCross(ref, w))
	v := mnvgUnit(mnvgCross(w, u))
	return u, v, w
}

func mnvgRotX(v mnvgVec3, rad float64) mnvgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mnvgVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mnvgRotY(v mnvgVec3, rad float64) mnvgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mnvgVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mnvgRotZ(v mnvgVec3, rad float64) mnvgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mnvgVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mnvgXform applies a rigid rotation around a pivot followed by translation.
type mnvgXform struct {
	pivot  mnvgVec3
	rotX   float64
	rotY   float64
	rotZ   float64
	offset mnvgVec3
}

func (xf mnvgXform) point(p mnvgVec3) mnvgVec3 {
	v := mnvgSub(p, xf.pivot)
	if xf.rotZ != 0 {
		v = mnvgRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mnvgRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mnvgRotY(v, xf.rotY)
	}
	return mnvgAdd(mnvgAdd(v, xf.pivot), xf.offset)
}

func (xf mnvgXform) dir(d mnvgVec3) mnvgVec3 {
	v := d
	if xf.rotZ != 0 {
		v = mnvgRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mnvgRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mnvgRotY(v, xf.rotY)
	}
	return mnvgUnit(v)
}

type mnvgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mnvgSubmesh) addVertex(p, n mnvgVec3, u, v float64) uint32 {
	nx, ny, nz := mnvgNormalize3(n.x, n.y, n.z)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mnvgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mnvgSubmesh) addQuad(a, b, c, d, n mnvgVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

type mnvgMats struct {
	housing *mnvgSubmesh
	metal   *mnvgSubmesh
	rubber  *mnvgSubmesh
	lens    *mnvgSubmesh
	shell   *mnvgSubmesh
	foam    *mnvgSubmesh
}

func mnvgNewMats() *mnvgMats {
	return &mnvgMats{
		housing: &mnvgSubmesh{},
		metal:   &mnvgSubmesh{},
		rubber:  &mnvgSubmesh{},
		lens:    &mnvgSubmesh{},
		shell:   &mnvgSubmesh{},
		foam:    &mnvgSubmesh{},
	}
}

func (ms *mnvgMats) all() []*mnvgSubmesh {
	return []*mnvgSubmesh{ms.housing, ms.metal, ms.rubber, ms.lens, ms.shell, ms.foam}
}

// mnvgAddBox adds an axis-aligned box centered at c with half-extents (hx, hy, hz), transformed by xf.
func mnvgAddBox(sub *mnvgSubmesh, c mnvgVec3, hx, hy, hz float64, xf mnvgXform) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	p := func(dx, dy, dz float64) mnvgVec3 {
		return xf.point(mnvgVec3{c.x + dx, c.y + dy, c.z + dz})
	}
	n := func(nx, ny, nz float64) mnvgVec3 {
		return xf.dir(mnvgVec3{nx, ny, nz})
	}
	// +Z
	sub.addQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), n(0, 0, 1), 0, 0, 1, 1)
	// -Z
	sub.addQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), n(0, 0, -1), 0, 0, 1, 1)
	// +X
	sub.addQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), n(1, 0, 0), 0, 0, 1, 1)
	// -X
	sub.addQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), n(-1, 0, 0), 0, 0, 1, 1)
	// +Y
	sub.addQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), n(0, 1, 0), 0, 0, 1, 1)
	// -Y
	sub.addQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), n(0, -1, 0), 0, 0, 1, 1)
}

// mnvgAddCylinder adds a closed or open frustum from p0 (r0) to p1 (r1) in local space, transformed by xf.
func mnvgAddCylinder(sub *mnvgSubmesh, p0, p1 mnvgVec3, r0, r1 float64, segs int, cap0, cap1 bool, xf mnvgXform) {
	axis := mnvgSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-7 || segs < 3 {
		return
	}
	u, v, w := mnvgOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mnvgAdd(mnvgScale(u, ca), mnvgScale(v, sa))
		nrm := mnvgUnit(mnvgAdd(radDir, mnvgScale(w, slope)))
		pt0 := mnvgAdd(p0, mnvgScale(radDir, r0))
		pt1 := mnvgAdd(p1, mnvgScale(radDir, r1))
		ring0[i] = sub.addVertex(xf.point(pt0), xf.dir(nrm), t, 0)
		ring1[i] = sub.addVertex(xf.point(pt1), xf.dir(nrm), t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := xf.dir(mnvgScale(w, -1))
		cIdx := sub.addVertex(xf.point(p0), n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mnvgAdd(p0, mnvgAdd(mnvgScale(u, ca*r0), mnvgScale(v, sa*r0)))
			capRing[i] = sub.addVertex(xf.point(pt), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := xf.dir(w)
		cIdx := sub.addVertex(xf.point(p1), n1, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mnvgAdd(p1, mnvgAdd(mnvgScale(u, ca*r1), mnvgScale(v, sa*r1)))
			capRing[i] = sub.addVertex(xf.point(pt), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mnvgAddKnurledRing adds a ribbed focus/diopter adjustment collar between p0 and p1.
func mnvgAddKnurledRing(sub *mnvgSubmesh, p0, p1 mnvgVec3, rInner, rOuter float64, teeth int, phase float64, xf mnvgXform) {
	if teeth < 6 {
		teeth = 6
	}
	axis := mnvgSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-7 {
		return
	}
	u, v, w := mnvgOrthoBasis(axis)
	steps := teeth * 2
	ring0 := make([]uint32, steps+1)
	ring1 := make([]uint32, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := phase + t*2*math.Pi
		r := rInner
		if i%2 == 0 {
			r = rOuter
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mnvgAdd(mnvgScale(u, ca), mnvgScale(v, sa))
		pt0 := mnvgAdd(p0, mnvgScale(radDir, r))
		pt1 := mnvgAdd(p1, mnvgScale(radDir, r))
		ring0[i] = sub.addVertex(xf.point(pt0), xf.dir(radDir), t, 0)
		ring1[i] = sub.addVertex(xf.point(pt1), xf.dir(radDir), t, 1)
	}
	for i := 0; i < steps; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}
	// Annular front and back rims
	n0 := xf.dir(mnvgScale(w, -1))
	n1 := xf.dir(w)
	for i := 0; i < steps; i++ {
		angA := phase + float64(i)/float64(steps)*2*math.Pi
		angB := phase + float64(i+1)/float64(steps)*2*math.Pi
		rA, rB := rInner, rInner
		if i%2 == 0 {
			rA = rOuter
		}
		if (i+1)%2 == 0 {
			rB = rOuter
		}
		dirA := mnvgAdd(mnvgScale(u, math.Cos(angA)), mnvgScale(v, math.Sin(angA)))
		dirB := mnvgAdd(mnvgScale(u, math.Cos(angB)), mnvgScale(v, math.Sin(angB)))
		// Back face at p0
		sub.addQuad(
			xf.point(mnvgAdd(p0, mnvgScale(dirA, rA))),
			xf.point(mnvgAdd(p0, mnvgScale(dirA, rInner*0.85))),
			xf.point(mnvgAdd(p0, mnvgScale(dirB, rInner*0.85))),
			xf.point(mnvgAdd(p0, mnvgScale(dirB, rB))),
			n0, 1, 0, 0, 1,
		)
		// Front face at p1
		sub.addQuad(
			xf.point(mnvgAdd(p1, mnvgScale(dirB, rInner*0.85))),
			xf.point(mnvgAdd(p1, mnvgScale(dirA, rInner*0.85))),
			xf.point(mnvgAdd(p1, mnvgScale(dirA, rA))),
			xf.point(mnvgAdd(p1, mnvgScale(dirB, rB))),
			n1, 1, 0, 0, 1,
		)
	}
}

// mnvgAddLensDome adds a convex coated glass lens cap facing along dir from center.
func mnvgAddLensDome(sub *mnvgSubmesh, center, dir mnvgVec3, radius, bulge float64, segs, rings int, xf mnvgXform) {
	u, v, w := mnvgOrthoBasis(dir)
	ringIdx := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		rad := radius * math.Sin(frac*math.Pi*0.5)
		lift := bulge * math.Cos(frac*math.Pi*0.5)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mnvgAdd(mnvgScale(u, ca), mnvgScale(v, sa))
			pt := mnvgAdd(center, mnvgAdd(mnvgScale(radDir, rad), mnvgScale(w, lift)))
			nrm := mnvgUnit(mnvgAdd(mnvgScale(radDir, math.Sin(frac*math.Pi*0.38)), mnvgScale(w, math.Cos(frac*math.Pi*0.38))))
			row[s] = sub.addVertex(xf.point(pt), xf.dir(nrm), 0.5+0.5*frac*ca, 0.5+0.5*frac*sa)
		}
		ringIdx[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sub.addTri(ringIdx[r][s], ringIdx[r+1][s], ringIdx[r+1][s+1])
			sub.addTri(ringIdx[r][s], ringIdx[r+1][s+1], ringIdx[r][s+1])
		}
	}
}

// mnvgAddTube sweeps a circular cross-section along a polyline of 3D points.
func mnvgAddTube(sub *mnvgSubmesh, pts []mnvgVec3, radius float64, segs int, xf mnvgXform) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	rings := make([][]uint32, len(pts))
	for i, p := range pts {
		var tan mnvgVec3
		switch {
		case i == 0:
			tan = mnvgSub(pts[1], pts[0])
		case i == len(pts)-1:
			tan = mnvgSub(pts[i], pts[i-1])
		default:
			tan = mnvgSub(pts[i+1], pts[i-1])
		}
		u, v, _ := mnvgOrthoBasis(tan)
		vCoord := float64(i) / float64(len(pts)-1)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mnvgAdd(mnvgScale(u, ca), mnvgScale(v, sa))
			pt := mnvgAdd(p, mnvgScale(radDir, radius))
			row[s] = sub.addVertex(xf.point(pt), xf.dir(radDir), t, vCoord)
		}
		rings[i] = row
	}
	for i := 0; i < len(pts)-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

// mnvgAddOpticalTube builds one detailed NVG optical intensifier tube along local +Z centered at base.
func mnvgAddOpticalTube(ms *mnvgMats, base mnvgVec3, yawRad, length, radius float64, phase float64, xf mnvgXform) {
	localPt := func(x, y, z float64) mnvgVec3 {
		v := mnvgRotY(mnvgVec3{x, y, z}, yawRad)
		return mnvgAdd(base, v)
	}
	localDir := func(x, y, z float64) mnvgVec3 {
		return mnvgUnit(mnvgRotY(mnvgVec3{x, y, z}, yawRad))
	}

	segs := 20
	// Rear rubber flared eyecup (z from -0.022 to 0)
	mnvgAddCylinder(ms.rubber, localPt(0, 0, -0.020), localPt(0, 0, -0.004), radius*1.12, radius*0.78, segs, false, true, xf)
	mnvgAddCylinder(ms.rubber, localPt(0, 0, -0.020), localPt(0, 0, -0.017), radius*1.12, radius*1.04, segs, true, false, xf)

	// Rear ocular lens seated inside eyecup
	mnvgAddLensDome(ms.lens, localPt(0, 0, -0.008), localDir(0, 0, -1), radius*0.58, 0.0025, 16, 3, xf)

	// Ocular metal diopter collar
	mnvgAddKnurledRing(ms.metal, localPt(0, 0, -0.004), localPt(0, 0, 0.008), radius*0.80, radius*0.88, 14, phase, xf)

	// Main intensifier polymer tube body
	mnvgAddCylinder(ms.housing, localPt(0, 0, 0.008), localPt(0, 0, length*0.64), radius*0.88, radius*0.96, segs, true, true, xf)

	// Mid structural reinforcement ring
	mnvgAddCylinder(ms.metal, localPt(0, 0, length*0.42), localPt(0, 0, length*0.48), radius*1.01, radius*1.01, segs, true, true, xf)

	// Front knurled objective focus ring
	mnvgAddKnurledRing(ms.metal, localPt(0, 0, length*0.64), localPt(0, 0, length*0.80), radius*0.95, radius*1.06, 16, phase+0.3, xf)

	// Objective lens hood / bezel
	mnvgAddCylinder(ms.housing, localPt(0, 0, length*0.80), localPt(0, 0, length), radius*1.02, radius*1.08, segs, true, true, xf)
	// Front metallic trim lip
	mnvgAddCylinder(ms.metal, localPt(0, 0, length-0.004), localPt(0, 0, length+0.002), radius*1.09, radius*1.05, segs, true, true, xf)

	// Glowing objective coated glass lens
	mnvgAddLensDome(ms.lens, localPt(0, 0, length-0.002), localDir(0, 0, 1), radius*0.88, 0.0055, 18, 4, xf)
}

// mnvgAddWilcoxMount builds a Wilcox-style G24 articulating dovetail mount arm behind the NVG bridge.
func mnvgAddWilcoxMount(ms *mnvgMats, bridgeTop mnvgVec3, xf mnvgXform) {
	// Dovetail shoe on top of bridge
	mnvgAddBox(ms.metal, mnvgAdd(bridgeTop, mnvgVec3{0, 0.007, -0.004}), 0.015, 0.006, 0.018, xf)
	// Fore-aft slide rail
	mnvgAddBox(ms.metal, mnvgAdd(bridgeTop, mnvgVec3{0, 0.016, -0.018}), 0.012, 0.006, 0.028, xf)
	// Side adjustment lever nub
	mnvgAddCylinder(ms.metal,
		mnvgAdd(bridgeTop, mnvgVec3{0.012, 0.016, -0.014}),
		mnvgAdd(bridgeTop, mnvgVec3{0.022, 0.016, -0.014}),
		0.0045, 0.0045, 10, true, true, xf)
	// Articulating vertical arm going up and back to shroud
	mnvgAddBox(ms.metal, mnvgAdd(bridgeTop, mnvgVec3{0, 0.032, -0.042}), 0.014, 0.019, 0.008, xf)
	// Angled strut connecting slide rail to vertical carriage
	mnvgAddCylinder(ms.metal,
		mnvgAdd(bridgeTop, mnvgVec3{0, 0.016, -0.026}),
		mnvgAdd(bridgeTop, mnvgVec3{0, 0.036, -0.042}),
		0.007, 0.007, 10, true, true, xf)
	// Shroud latch plate
	mnvgAddBox(ms.housing, mnvgAdd(bridgeTop, mnvgVec3{0, 0.036, -0.049}), 0.022, 0.024, 0.005, xf)
}

// mnvgAddBatteryPack builds a compact tactical counterweight battery pack with status LED and cable port.
func mnvgAddBatteryPack(ms *mnvgMats, center mnvgVec3, xf mnvgXform) {
	mnvgAddBox(ms.housing, center, 0.034, 0.020, 0.013, xf)
	// Protective corner ribs
	mnvgAddBox(ms.rubber, mnvgAdd(center, mnvgVec3{-0.035, 0, 0}), 0.003, 0.019, 0.014, xf)
	mnvgAddBox(ms.rubber, mnvgAdd(center, mnvgVec3{0.035, 0, 0}), 0.003, 0.019, 0.014, xf)
	// Top battery cap latch + metal screw
	mnvgAddBox(ms.metal, mnvgAdd(center, mnvgVec3{0, 0.021, 0}), 0.026, 0.003, 0.010, xf)
	mnvgAddCylinder(ms.metal,
		mnvgAdd(center, mnvgVec3{0.018, 0.022, 0}),
		mnvgAdd(center, mnvgVec3{0.018, 0.027, 0}),
		0.004, 0.004, 10, true, true, xf)
	// LEMO cable connector port
	mnvgAddCylinder(ms.metal,
		mnvgAdd(center, mnvgVec3{-0.016, 0.021, 0}),
		mnvgAdd(center, mnvgVec3{-0.016, 0.030, 0}),
		0.0045, 0.0040, 10, true, true, xf)
}

// mnvgBuildQuadAssembly constructs the iconic 4-tube panoramic GPNVG-18 assembly.
func mnvgBuildQuadAssembly(ms *mnvgMats, rng *mnvgRNG, origin mnvgVec3, flipped bool, includeMount bool, baseXf mnvgXform) {
	// Pivot at top Wilcox mount hinge so flipped=true swings tubes upward cleanly.
	pivot := mnvgAdd(origin, mnvgVec3{0, 0.042, 0.002})
	podXf := baseXf
	if flipped {
		podXf = mnvgXform{
			pivot:  baseXf.point(pivot),
			rotX:   baseXf.rotX - 95.0*math.Pi/180.0,
			rotY:   baseXf.rotY,
			rotZ:   baseXf.rotZ,
			offset: baseXf.offset,
		}
	}

	phase := rng.rangeF(0, math.Pi)
	tubeLen := 0.088
	tubeRad := 0.0185

	// Inner pair (straight ahead)
	mnvgAddOpticalTube(ms, mnvgAdd(origin, mnvgVec3{-0.032, 0, 0.004}), 0, tubeLen, tubeRad, phase, podXf)
	mnvgAddOpticalTube(ms, mnvgAdd(origin, mnvgVec3{0.032, 0, 0.004}), 0, tubeLen, tubeRad, phase+0.4, podXf)

	// Outer panoramic pair (splayed outward +/- 16 degrees)
	splay := 16.0 * math.Pi / 180.0
	mnvgAddOpticalTube(ms, mnvgAdd(origin, mnvgVec3{-0.076, 0.002, -0.002}), -splay, tubeLen*0.97, tubeRad*0.97, phase+0.8, podXf)
	mnvgAddOpticalTube(ms, mnvgAdd(origin, mnvgVec3{0.076, 0.002, -0.002}), splay, tubeLen*0.97, tubeRad*0.97, phase+1.2, podXf)

	// Left and right panoramic combiner bridges
	mnvgAddBox(ms.housing, mnvgAdd(origin, mnvgVec3{-0.054, 0.010, 0.022}), 0.030, 0.011, 0.020, podXf)
	mnvgAddBox(ms.housing, mnvgAdd(origin, mnvgVec3{0.054, 0.010, 0.022}), 0.030, 0.011, 0.020, podXf)
	// Metallic structural bridge straps
	mnvgAddBox(ms.metal, mnvgAdd(origin, mnvgVec3{-0.054, 0.022, 0.022}), 0.026, 0.003, 0.012, podXf)
	mnvgAddBox(ms.metal, mnvgAdd(origin, mnvgVec3{0.054, 0.022, 0.022}), 0.026, 0.003, 0.012, podXf)

	// Central bridge body + IPD slide rails
	mnvgAddBox(ms.housing, mnvgAdd(origin, mnvgVec3{0, 0.022, 0.020}), 0.044, 0.010, 0.018, podXf)
	mnvgAddCylinder(ms.metal,
		mnvgAdd(origin, mnvgVec3{-0.046, 0.020, 0.032}),
		mnvgAdd(origin, mnvgVec3{0.046, 0.020, 0.032}),
		0.0035, 0.0035, 10, true, true, podXf)
	// Central power/gain rotary dial
	mnvgAddKnurledRing(ms.metal,
		mnvgAdd(origin, mnvgVec3{0, 0.032, 0.026}),
		mnvgAdd(origin, mnvgVec3{0, 0.040, 0.026}),
		0.0065, 0.0080, 10, phase, podXf)

	// Rear LEMO port on bridge
	mnvgAddCylinder(ms.metal,
		mnvgAdd(origin, mnvgVec3{0.018, 0.022, 0.002}),
		mnvgAdd(origin, mnvgVec3{0.018, 0.022, -0.010}),
		0.004, 0.004, 10, true, true, podXf)

	if includeMount {
		mnvgAddWilcoxMount(ms, mnvgAdd(origin, mnvgVec3{0, 0.032, 0.018}), baseXf)
	}
}

func mnvgBuildQuadPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	mnvgBuildQuadAssembly(ms, rng, mnvgVec3{0, 0, 0}, flipped, true, id)

	// Standalone battery pack seated neatly behind mount with curved power cable
	packCenter := mnvgVec3{0, 0.008, -0.095}
	mnvgAddBatteryPack(ms, packCenter, id)

	sag := rng.rangeF(-0.004, 0.004)
	cablePts := []mnvgVec3{
		{0.018, 0.022, -0.008},
		{0.032, 0.018 + sag, -0.035},
		{0.024, 0.016, -0.068},
		{-0.002, 0.026, -0.088},
		{-0.016, 0.028, -0.095},
	}
	mnvgAddTube(ms.rubber, cablePts, 0.0032, 8, id)
}

func mnvgBuildDualPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	pivot := mnvgVec3{0, 0.038, 0.004}
	podXf := id
	if flipped {
		podXf = mnvgXform{
			pivot: pivot,
			rotX:  -75.0 * math.Pi / 180.0,
		}
	}

	phase := rng.rangeF(0, math.Pi)
	tubeLen := 0.094
	tubeRad := 0.0195

	// Articulating binocular pods (splayed slightly when stowed)
	splayRoll := 0.0
	if flipped {
		splayRoll = 14.0 * math.Pi / 180.0
	}
	leftXf := podXf
	rightXf := podXf
	if splayRoll != 0 {
		leftXf.rotZ = splayRoll
		rightXf.rotZ = -splayRoll
	}

	mnvgAddOpticalTube(ms, mnvgVec3{-0.033, 0, 0.006}, 0, tubeLen, tubeRad, phase, leftXf)
	mnvgAddOpticalTube(ms, mnvgVec3{0.033, 0, 0.006}, 0, tubeLen, tubeRad, phase+0.5, rightXf)

	// Sleek PVS-31 articulating central bridge + pod pivot arms
	mnvgAddBox(ms.housing, mnvgVec3{0, 0.022, 0.026}, 0.024, 0.012, 0.020, podXf)
	mnvgAddCylinder(ms.metal, mnvgVec3{-0.024, 0.016, 0.026}, mnvgVec3{-0.033, 0.008, 0.026}, 0.006, 0.006, 10, true, true, podXf)
	mnvgAddCylinder(ms.metal, mnvgVec3{0.024, 0.016, 0.026}, mnvgVec3{0.033, 0.008, 0.026}, 0.006, 0.006, 10, true, true, podXf)

	// Front IR illuminator emitter nub + miniature lens
	mnvgAddCylinder(ms.metal, mnvgVec3{0, 0.018, 0.044}, mnvgVec3{0, 0.018, 0.056}, 0.006, 0.0055, 12, true, true, podXf)
	mnvgAddLensDome(ms.lens, mnvgVec3{0, 0.018, 0.056}, mnvgVec3{0, 0, 1}, 0.0045, 0.0018, 12, 2, podXf)

	// Top rotary power/gain knob
	mnvgAddKnurledRing(ms.metal, mnvgVec3{0, 0.034, 0.034}, mnvgVec3{0, 0.043, 0.034}, 0.0065, 0.0082, 10, phase, podXf)

	// Wilcox dovetail bridge mount
	mnvgAddWilcoxMount(ms, mnvgVec3{0, 0.032, 0.016}, id)
}

func mnvgBuildMonoPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	pivot := mnvgVec3{0, 0.042, 0.002}
	podXf := id
	if flipped {
		podXf = mnvgXform{
			pivot: pivot,
			rotX:  -78.0 * math.Pi / 180.0,
		}
	}

	phase := rng.rangeF(0, math.Pi)
	// Single PVS-14 optical tube offset slightly right of mount centerline
	tubeBase := mnvgVec3{0.026, 0, 0.006}
	mnvgAddOpticalTube(ms, tubeBase, 0, 0.098, 0.0205, phase, podXf)

	// Iconic PVS-14 side/under battery & electronics pod
	mnvgAddBox(ms.housing, mnvgVec3{0.004, -0.012, 0.038}, 0.016, 0.015, 0.030, podXf)
	// Battery cap cylinder protruding forward
	mnvgAddCylinder(ms.metal, mnvgVec3{-0.003, -0.014, 0.066}, mnvgVec3{-0.003, -0.014, 0.076}, 0.009, 0.0085, 14, true, true, podXf)
	// Rotary mode switch + gain knob on rear of electronics pod
	mnvgAddKnurledRing(ms.metal, mnvgVec3{-0.002, -0.012, 0.008}, mnvgVec3{-0.002, -0.012, -0.002}, 0.0065, 0.0082, 10, phase, podXf)
	// IR illuminator diode on front face of pod
	mnvgAddCylinder(ms.metal, mnvgVec3{0.011, -0.014, 0.068}, mnvgVec3{0.011, -0.014, 0.074}, 0.0045, 0.004, 10, true, true, podXf)
	mnvgAddLensDome(ms.lens, mnvgVec3{0.011, -0.014, 0.074}, mnvgVec3{0, 0, 1}, 0.0035, 0.0014, 10, 2, podXf)

	// Curved J-arm swivel bracket joining electronics pod to central dovetail mount
	jArmPts := []mnvgVec3{
		{0.006, 0.004, 0.024},
		{-0.008, 0.016, 0.018},
		{-0.010, 0.028, 0.012},
		{0.000, 0.034, 0.010},
	}
	mnvgAddTube(ms.metal, jArmPts, 0.0052, 10, podXf)
	// Thumb-screw locking knob on J-arm
	mnvgAddKnurledRing(ms.metal, mnvgVec3{-0.010, 0.014, 0.018}, mnvgVec3{-0.020, 0.014, 0.018}, 0.0055, 0.0072, 10, phase+0.4, podXf)

	// Wilcox dovetail shoe + mount arm
	mnvgAddWilcoxMount(ms, mnvgVec3{0, 0.032, 0.010}, id)
}

func mnvgBuildStealthPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	// Brow hinge pivot so flipped=true tilts the tri-focal visor up onto the forehead band.
	visorXf := id
	if flipped {
		visorXf = mnvgXform{
			pivot: mnvgVec3{0, 0.056, -0.008},
			rotX:  -58.0 * math.Pi / 180.0,
		}
	}

	phase := rng.rangeF(0, math.Pi)

	// Classic stealth tri-focal triangular optic layout (2 lower + 1 centered upper)
	triCoords := []mnvgVec3{
		{-0.034, 0.000, 0.004},
		{0.034, 0.000, 0.004},
		{0.000, 0.044, 0.008},
	}
	for i, c := range triCoords {
		rad := 0.0195
		length := 0.072
		if i == 2 {
			rad = 0.0185
			length = 0.068
		}
		mnvgAddOpticalTube(ms, c, 0, length, rad, phase+float64(i)*0.7, visorXf)
	}

	// Sculpted triangular stealth chassis frame connecting all 3 tubes
	mnvgAddBox(ms.housing, mnvgVec3{0, 0.004, 0.024}, 0.046, 0.012, 0.020, visorXf)
	mnvgAddCylinder(ms.housing, mnvgVec3{-0.032, 0.006, 0.026}, mnvgVec3{0, 0.042, 0.028}, 0.012, 0.012, 12, true, true, visorXf)
	mnvgAddCylinder(ms.housing, mnvgVec3{0.032, 0.006, 0.026}, mnvgVec3{0, 0.042, 0.028}, 0.012, 0.012, 12, true, true, visorXf)
	// Central metallic nose-bridge accent & status bar
	mnvgAddBox(ms.metal, mnvgVec3{0, 0.020, 0.038}, 0.014, 0.006, 0.008, visorXf)

	// Molded rubber face gasket / brow pad behind twin oculars
	mnvgAddBox(ms.rubber, mnvgVec3{0, 0.014, -0.012}, 0.062, 0.024, 0.010, visorXf)

	// Wrap-around elastic head strap (horizontal loop around head)
	strapSteps := 24
	headRx, headRz := 0.088, 0.105
	headCz := -0.098
	horizPts := make([]mnvgVec3, 0, strapSteps+1)
	for i := 0; i <= strapSteps; i++ {
		ang := -math.Pi*0.42 + float64(i)/float64(strapSteps)*(math.Pi*1.84)
		x := headRx * math.Cos(ang)
		z := headCz + headRz*math.Sin(ang)
		y := 0.018 + 0.006*math.Cos(ang*2)
		horizPts = append(horizPts, mnvgVec3{x, y, z})
	}
	mnvgAddTube(ms.rubber, horizPts, 0.0085, 10, id)

	// Over-the-crown top strap
	crownPts := make([]mnvgVec3, 0, 15)
	for i := 0; i <= 14; i++ {
		t := float64(i) / 14.0
		ang := t * math.Pi
		z := headCz + headRz*math.Cos(ang)
		y := 0.026 + 0.082*math.Sin(ang)
		crownPts = append(crownPts, mnvgVec3{0, y, z})
	}
	mnvgAddTube(ms.rubber, crownPts, 0.0072, 8, id)

	// Side adjustment buckles
	mnvgAddBox(ms.metal, mnvgVec3{-0.082, 0.018, -0.036}, 0.006, 0.014, 0.012, id)
	mnvgAddBox(ms.metal, mnvgVec3{0.082, 0.018, -0.036}, 0.006, 0.014, 0.012, id)

	// Rear processor / battery pack mounted on back of elastic strap
	mnvgAddBatteryPack(ms, mnvgVec3{0, 0.022, headCz - headRz - 0.006}, id)
}

// mnvgAddHelmetShell generates a thickened high-cut tactical FAST ballistic helmet dome.
func mnvgAddHelmetShell(shellSub, foamSub *mnvgSubmesh, center mnvgVec3, rx, ry, rz, thick float64, xf mnvgXform) {
	latSteps := 14
	lonSteps := 28

	// High-cut lower rim profile: higher over the ears (+/-X), lower at brow (+Z) and nape (-Z).
	rimPhi := func(theta float64) float64 {
		// theta=0 is +X, pi/2 is +Z (front brow), pi is -X, 3pi/2 is -Z (rear nape)
		earFactor := math.Pow(math.Abs(math.Cos(theta)), 2.2)
		napeFactor := math.Max(0, -math.Sin(theta))
		// phi=0 is crown (+Y), phi=pi/2 is equator
		return 0.50*math.Pi - 0.14*math.Pi*earFactor + 0.10*math.Pi*napeFactor
	}

	outerGrid := make([][]uint32, latSteps+1)
	innerGrid := make([][]uint32, latSteps+1)
	outerPts := make([][]mnvgVec3, latSteps+1)
	innerPts := make([][]mnvgVec3, latSteps+1)

	for i := 0; i <= latSteps; i++ {
		vFrac := float64(i) / float64(latSteps)
		outerGrid[i] = make([]uint32, lonSteps+1)
		innerGrid[i] = make([]uint32, lonSteps+1)
		outerPts[i] = make([]mnvgVec3, lonSteps+1)
		innerPts[i] = make([]mnvgVec3, lonSteps+1)

		for j := 0; j <= lonSteps; j++ {
			uFrac := float64(j) / float64(lonSteps)
			theta := uFrac * 2 * math.Pi
			maxPhi := rimPhi(theta)
			phi := vFrac * maxPhi
			sp, cp := math.Sin(phi), math.Cos(phi)
			ct, st := math.Cos(theta), math.Sin(theta)

			// Slight brow flare at +Z near rim
			browFlare := 1.0 + 0.04*math.Max(0, st)*vFrac*vFrac
			ox := center.x + rx*sp*ct*browFlare
			oy := center.y + ry*cp
			oz := center.z + rz*sp*st*browFlare

			nrm := mnvgUnit(mnvgVec3{sp * ct / rx, cp / ry, sp * st / rz})
			op := mnvgVec3{ox, oy, oz}
			ip := mnvgSub(op, mnvgScale(nrm, thick))

			outerPts[i][j] = op
			innerPts[i][j] = ip
			outerGrid[i][j] = shellSub.addVertex(xf.point(op), xf.dir(nrm), uFrac, vFrac)
			innerGrid[i][j] = foamSub.addVertex(xf.point(ip), xf.dir(mnvgScale(nrm, -1)), uFrac, vFrac)
		}
	}

	for i := 0; i < latSteps; i++ {
		for j := 0; j < lonSteps; j++ {
			// Outer ballistic shell
			shellSub.addTri(outerGrid[i][j], outerGrid[i+1][j+1], outerGrid[i+1][j])
			shellSub.addTri(outerGrid[i][j], outerGrid[i][j+1], outerGrid[i+1][j+1])
			// Inner padded liner (reversed winding)
			foamSub.addTri(innerGrid[i][j], innerGrid[i+1][j], innerGrid[i+1][j+1])
			foamSub.addTri(innerGrid[i][j], innerGrid[i+1][j+1], innerGrid[i][j+1])
		}
	}

	// Rim edge cap closing outer and inner shells
	for j := 0; j < lonSteps; j++ {
		o0 := outerPts[latSteps][j]
		o1 := outerPts[latSteps][j+1]
		i0 := innerPts[latSteps][j]
		i1 := innerPts[latSteps][j+1]
		edgeNrm := mnvgUnit(mnvgCross(mnvgSub(o1, o0), mnvgSub(i0, o0)))
		shellSub.addQuad(xf.point(o0), xf.point(o1), xf.point(i1), xf.point(i0), xf.dir(edgeNrm), 0, 0, 1, 1)
	}
}

func mnvgBuildHelmetPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	helmetCenter := mnvgVec3{0, 0.080, -0.072}
	rx, ry, rz := 0.114, 0.122, 0.132

	// High-cut FAST ballistic shell + interior foam liner
	mnvgAddHelmetShell(ms.shell, ms.foam, helmetCenter, rx, ry, rz, 0.011, id)

	// Left & right ARC accessory rails
	for _, side := range []float64{-1, 1} {
		railX := side * (rx + 0.005)
		mnvgAddBox(ms.metal, mnvgVec3{railX, 0.098, -0.048}, 0.006, 0.014, 0.056, id)
		// Upper curved ARC rail extension
		mnvgAddBox(ms.metal, mnvgVec3{railX * 0.96, 0.120, -0.022}, 0.005, 0.008, 0.032, id)
		// Picatinny rail teeth
		for k := 0; k < 5; k++ {
			tz := -0.088 + float64(k)*0.018
			mnvgAddBox(ms.housing, mnvgVec3{railX + side*0.005, 0.098, tz}, 0.003, 0.009, 0.005, id)
		}
		// Chinstrap side suspension anchor + strap down toward base
		strapPts := []mnvgVec3{
			{side * (rx - 0.010), 0.062, -0.040},
			{side * (rx - 0.018), 0.028, -0.026},
			{side * 0.048, 0.006, -0.010},
		}
		mnvgAddTube(ms.rubber, strapPts, 0.0055, 8, id)
	}
	// Chin cup joining straps
	mnvgAddBox(ms.rubber, mnvgVec3{0, 0.006, -0.008}, 0.044, 0.006, 0.014, id)

	// Top Velcro loop strips & IR strobe beacon
	mnvgAddBox(ms.rubber, mnvgVec3{0, helmetCenter.y + ry + 0.002, helmetCenter.z + 0.004}, 0.028, 0.003, 0.068, id)
	strobeOffset := rng.rangeF(-0.004, 0.004)
	mnvgAddBox(ms.housing, mnvgVec3{0, helmetCenter.y + ry + 0.010, helmetCenter.z - 0.012 + strobeOffset}, 0.018, 0.008, 0.026, id)
	mnvgAddLensDome(ms.lens, mnvgVec3{0, helmetCenter.y + ry + 0.018, helmetCenter.z - 0.012 + strobeOffset}, mnvgVec3{0, 1, 0}, 0.008, 0.004, 12, 3, id)

	// Front 3-hole Wilcox NVG shroud bolted to helmet brow
	shroudZ := helmetCenter.z + rz + 0.004
	mnvgAddBox(ms.metal, mnvgVec3{0, 0.128, shroudZ}, 0.026, 0.028, 0.007, id)
	for _, bx := range []float64{-0.016, 0.016} {
		mnvgAddCylinder(ms.metal, mnvgVec3{bx, 0.140, shroudZ}, mnvgVec3{bx, 0.140, shroudZ + 0.006}, 0.0032, 0.0032, 8, true, true, id)
	}
	mnvgAddCylinder(ms.metal, mnvgVec3{0, 0.110, shroudZ}, mnvgVec3{0, 0.110, shroudZ + 0.006}, 0.0032, 0.0032, 8, true, true, id)

	// Mounted quad-tube NVG assembly on front of helmet
	nvgOrigin := mnvgVec3{0, 0.106, shroudZ + 0.036}
	mnvgBuildQuadAssembly(ms, rng, nvgOrigin, flipped, true, id)

	// Rear counterweight battery pouch mounted on nape
	pouchCenter := mnvgVec3{0, 0.088, helmetCenter.z - rz - 0.014}
	mnvgAddBatteryPack(ms, pouchCenter, id)

	// Routed power cable along right ARC rail from rear battery pack to NVG bridge
	cablePts := []mnvgVec3{
		{0.018, 0.128, shroudZ + 0.036},
		{0.068, 0.124, 0.012},
		{rx + 0.006, 0.110, -0.044},
		{rx - 0.004, 0.102, -0.120},
		{0.056, 0.100, helmetCenter.z - rz - 0.008},
		{-0.016, 0.114, helmetCenter.z - rz - 0.014},
	}
	mnvgAddTube(ms.rubber, cablePts, 0.0035, 8, id)
}

func mnvgBuildCasedPreset(ms *mnvgMats, rng *mnvgRNG, flipped bool) {
	id := mnvgXform{}
	// Pelican-style hard tactical case lower body: 0.34m wide (X), 0.25m deep (Z), 0.068m tall (Y)
	halfW, halfD := 0.170, 0.125
	baseH := 0.068
	wall := 0.012

	// Lower shell floor + 4 walls
	mnvgAddBox(ms.shell, mnvgVec3{0, 0.008, 0}, halfW, 0.008, halfD, id)
	mnvgAddBox(ms.shell, mnvgVec3{0, baseH * 0.5, halfD - wall*0.5}, halfW, baseH*0.5, wall*0.5, id)
	mnvgAddBox(ms.shell, mnvgVec3{0, baseH * 0.5, -halfD + wall*0.5}, halfW, baseH*0.5, wall*0.5, id)
	mnvgAddBox(ms.shell, mnvgVec3{-halfW + wall*0.5, baseH * 0.5, 0}, wall*0.5, baseH*0.5, halfD-wall, id)
	mnvgAddBox(ms.shell, mnvgVec3{halfW - wall*0.5, baseH * 0.5, 0}, wall*0.5, baseH*0.5, halfD-wall, id)

	// Exterior structural ribs on lower shell
	for _, rx := range []float64{-0.11, -0.04, 0.04, 0.11} {
		mnvgAddBox(ms.shell, mnvgVec3{rx, baseH * 0.5, halfD + 0.003}, 0.007, baseH*0.44, 0.004, id)
		mnvgAddBox(ms.shell, mnvgVec3{rx, baseH * 0.5, -halfD - 0.003}, 0.007, baseH*0.44, 0.004, id)
	}

	// Twin front double-throw metal latches + carry handle
	for _, lx := range []float64{-0.095, 0.095} {
		mnvgAddBox(ms.metal, mnvgVec3{lx, baseH * 0.55, halfD + 0.009}, 0.018, 0.022, 0.007, id)
	}
	mnvgAddBox(ms.rubber, mnvgVec3{0, baseH * 0.48, halfD + 0.026}, 0.056, 0.008, 0.008, id)
	mnvgAddBox(ms.metal, mnvgVec3{-0.048, baseH * 0.48, halfD + 0.015}, 0.008, 0.008, 0.014, id)
	mnvgAddBox(ms.metal, mnvgVec3{0.048, baseH * 0.48, halfD + 0.015}, 0.008, 0.008, 0.014, id)

	// Rear hinges
	for _, hx := range []float64{-0.105, 0.105} {
		mnvgAddCylinder(ms.metal,
			mnvgVec3{hx - 0.016, baseH, -halfD - 0.003},
			mnvgVec3{hx + 0.016, baseH, -halfD - 0.003},
			0.007, 0.007, 10, true, true, id)
	}

	// Die-cut pluck foam tray inside lower shell
	mnvgAddBox(ms.foam, mnvgVec3{0, 0.028, 0}, halfW-wall-0.002, 0.018, halfD-wall-0.002, id)
	// Raised foam perimeter bolsters framing the NVG & battery cavities
	mnvgAddBox(ms.foam, mnvgVec3{0, 0.050, halfD - wall - 0.014}, halfW-wall-0.002, 0.010, 0.012, id)
	mnvgAddBox(ms.foam, mnvgVec3{0, 0.050, -halfD + wall + 0.014}, halfW-wall-0.002, 0.010, 0.012, id)
	mnvgAddBox(ms.foam, mnvgVec3{0.072, 0.050, 0}, 0.009, 0.010, halfD-wall-0.026, id)

	// Hinged upper lid opened cleanly at ~104 deg (wider 112 deg when flipped=true)
	lidAngle := -104.0 * math.Pi / 180.0
	if flipped {
		lidAngle = -112.0 * math.Pi / 180.0
	}
	lidXf := mnvgXform{
		pivot: mnvgVec3{0, baseH, -halfD},
		rotX:  lidAngle,
	}
	lidH := 0.036
	mnvgAddBox(ms.shell, mnvgVec3{0, baseH + lidH - 0.006, 0}, halfW, 0.006, halfD, lidXf)
	mnvgAddBox(ms.shell, mnvgVec3{0, baseH + lidH*0.5, halfD - wall*0.5}, halfW, lidH*0.5, wall*0.5, lidXf)
	mnvgAddBox(ms.shell, mnvgVec3{0, baseH + lidH*0.5, -halfD + wall*0.5}, halfW, lidH*0.5, wall*0.5, lidXf)
	mnvgAddBox(ms.shell, mnvgVec3{-halfW + wall*0.5, baseH + lidH*0.5, 0}, wall*0.5, lidH*0.5, halfD-wall, lidXf)
	mnvgAddBox(ms.shell, mnvgVec3{halfW - wall*0.5, baseH + lidH*0.5, 0}, wall*0.5, lidH*0.5, halfD-wall, lidXf)
	// Exterior ribs on lid top
	for _, rx := range []float64{-0.11, -0.04, 0.04, 0.11} {
		mnvgAddBox(ms.shell, mnvgVec3{rx, baseH + lidH + 0.002, 0}, 0.009, 0.003, halfD-0.018, lidXf)
	}
	// Egg-crate foam liner inside upper lid
	mnvgAddBox(ms.foam, mnvgVec3{0, baseH + lidH*0.55, 0}, halfW-wall-0.004, 0.009, halfD-wall-0.004, lidXf)

	// Quad-tube NVGs nestled in the left/main foam cavity
	nvgOrigin := mnvgVec3{-0.038, 0.056, -0.022}
	mnvgBuildQuadAssembly(ms, rng, nvgOrigin, flipped, true, id)

	// Battery pack nestled in right foam compartment
	packCenter := mnvgVec3{0.118, 0.056, -0.036}
	mnvgAddBatteryPack(ms, packCenter, id)

	// Helical coiled LEMO power cable nestled in front-right cavity
	coilTurns := 5.0
	coilSteps := 42
	coilPhase := rng.rangeF(0, math.Pi)
	coilPts := make([]mnvgVec3, 0, coilSteps+1)
	for i := 0; i <= coilSteps; i++ {
		t := float64(i) / float64(coilSteps)
		ang := coilPhase + t*coilTurns*2*math.Pi
		cx := 0.095 + 0.026*math.Sin(t*math.Pi) + 0.008*math.Cos(ang)
		cy := 0.054 + 0.008*math.Sin(ang)
		cz := -0.016 + t*0.090
		coilPts = append(coilPts, mnvgVec3{cx, cy, cz})
	}
	mnvgAddTube(ms.rubber, coilPts, 0.0028, 8, id)
}

func mnvgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// mnvgBuildScene builds the procedural NVG scene, scales and grounds it at y=0, and computes its report.
func mnvgBuildScene(opts mnvgOptions) (*scenemodel.Built, mnvgReport, error) {
	ms := mnvgNewMats()
	rng := mnvgNewRNG(opts.Seed)
	pal := mnvgColorPalette(opts.Color)

	switch opts.Preset {
	case "quad":
		mnvgBuildQuadPreset(ms, rng, opts.Flipped)
	case "dual":
		mnvgBuildDualPreset(ms, rng, opts.Flipped)
	case "mono":
		mnvgBuildMonoPreset(ms, rng, opts.Flipped)
	case "stealth":
		mnvgBuildStealthPreset(ms, rng, opts.Flipped)
	case "helmet":
		mnvgBuildHelmetPreset(ms, rng, opts.Flipped)
	case "cased":
		mnvgBuildCasedPreset(ms, rng, opts.Flipped)
	default:
		return nil, mnvgReport{}, fmt.Errorf("gen mesh nvg: unknown style %q", opts.Preset)
	}

	// Compute raw minY so we can ground cleanly on y=0 after applying scale.
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mnvgReport{}, errors.New("gen mesh nvg: generated empty mesh")
	}

	scale := float32(opts.Scale)
	shiftY := float32(-minY)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y = (sub.positions[i].Y + shiftY) * scale
			sub.positions[i].Z *= scale
		}
	}

	emissive := math3d.Vec3{}
	if opts.Glow {
		emissive = math3d.Vec3{
			X: float32(pal.glow[0] * 1.8),
			Y: float32(pal.glow[1] * 1.8),
			Z: float32(pal.glow[2] * 1.8),
		}
	}

	type mnvgMatDef struct {
		sub *mnvgSubmesh
		mat scenemodel.Material
	}
	matDefs := []mnvgMatDef{
		{
			sub: ms.housing,
			mat: scenemodel.Material{
				Name:      "nvg_housing",
				BaseColor: math3d.Vec4{X: float32(pal.housing[0]), Y: float32(pal.housing[1]), Z: float32(pal.housing[2]), W: 1.0},
				Roughness: 0.48,
				Metallic:  0.25,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name:        "nvg_metal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.metal[0]), Y: float32(pal.metal[1]), Z: float32(pal.metal[2]), W: 1.0},
				Roughness:   0.30,
				Metallic:    0.84,
			},
		},
		{
			sub: ms.rubber,
			mat: scenemodel.Material{
				Name:      "nvg_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubber[0]), Y: float32(pal.rubber[1]), Z: float32(pal.rubber[2]), W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.lens,
			mat: scenemodel.Material{
				Name:      "nvg_lens",
				BaseColor: math3d.Vec4{X: float32(pal.lens[0]), Y: float32(pal.lens[1]), Z: float32(pal.lens[2]), W: 1.0},
				Emissive:  emissive,
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			sub: ms.shell,
			mat: scenemodel.Material{
				Name:      "nvg_shell",
				BaseColor: math3d.Vec4{X: float32(pal.shell[0]), Y: float32(pal.shell[1]), Z: float32(pal.shell[2]), W: 1.0},
				Roughness: 0.56,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.foam,
			mat: scenemodel.Material{
				Name:      "nvg_foam",
				BaseColor: math3d.Vec4{X: float32(pal.foam[0]), Y: float32(pal.foam[1]), Z: float32(pal.foam[2]), W: 1.0},
				Roughness: 0.92,
				Metallic:  0.00,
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("nvg")
	if err := root.AddChild(node); err != nil {
		return nil, mnvgReport{}, fmt.Errorf("gen mesh nvg: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"nvg": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "nvg",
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

	rep := mnvgReport{
		Preset:    opts.Preset,
		Color:     opts.Color,
		Scale:     opts.Scale,
		Glow:      opts.Glow,
		Flipped:   opts.Flipped,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mnvgCleanVec3(bMin),
		BoundsMax: mnvgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mnvgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshnvg-*.tmp")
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

func mnvgWriteGLB(outPath string, opts mnvgOptions) (mnvgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mnvgReport{}, errors.New("gen mesh nvg: output path is required")
	}

	built, rep, err := mnvgBuildScene(opts)
	if err != nil {
		return mnvgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mnvgReport{}, fmt.Errorf("gen mesh nvg: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mnvgReport{}, fmt.Errorf("gen mesh nvg: mkdir: %w", err)
	}
	if err := mnvgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mnvgReport{}, fmt.Errorf("gen mesh nvg: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
