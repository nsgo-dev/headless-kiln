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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mwktDefaultPreset  = "tactical"
	mwktDefaultScale   = 1.0
	mwktDefaultAntenna = 1.0
	mwktDefaultClip    = true
	mwktDefaultScreen  = true
	mwktDefaultColor   = ""
	mwktDefaultSeed    = int64(1)
)

var MeshwalkietalkieCommand = &clikit.Command{
	Name:    "meshwalkietalkie",
	Summary: "Generate procedural tactical, retro CB, military manpack, firefighter, sci-fi, and dual-charger walkie-talkie GLBs",
	Define:  mwktDefine,
}

type mwktOptions struct {
	Preset  string
	Scale   float64
	Antenna float64
	Clip    bool
	Screen  bool
	Color   string
	Seed    int64
}

type mwktReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Antenna   float64    `json:"antenna"`
	Clip      bool       `json:"clip"`
	Screen    bool       `json:"screen"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mwktResult struct {
	clikit.Result
	mwktReport
}

func mwktDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		antenna float64
		clip    bool
		screen  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwktDefaultPreset, "walkie-talkie `style`: tactical, retro, manpack, firefighter, scifi, or charger")
	fs.Float64Var(&scale, "scale", mwktDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&antenna, "antenna", mwktDefaultAntenna, "antenna length `multiplier` (0.5..2.0)")
	fs.BoolVar(&clip, "clip", mwktDefaultClip, "include belt clip, backpack bracket, or shoulder speaker-mic")
	fs.BoolVar(&screen, "screen", mwktDefaultScreen, "enable backlit LCD display and glowing status LEDs")
	fs.StringVar(&color, "color", mwktDefaultColor, "housing `color` scheme: black, olive, yellow, retro, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwktDefaultSeed, "deterministic PRNG `seed` for antenna flex and control variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh walkietalkie takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh walkietalkie needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tactical", "retro", "manpack", "firefighter", "scifi", "charger":
		default:
			return clikit.Usagef("-style must be tactical, retro, manpack, firefighter, scifi, or charger, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(antenna) || math.IsInf(antenna, 0) || antenna < 0.5 || antenna > 2.0 {
			return clikit.Usagef("-antenna must be in [0.5, 2.0], got %v", antenna)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "black", "olive", "yellow", "retro", "scifi":
			default:
				return clikit.Usagef("-color must be black, olive, yellow, retro, or scifi, got %q", color)
			}
		}

		opts := mwktOptions{
			Preset:  preset,
			Scale:   scale,
			Antenna: antenna,
			Clip:    clip,
			Screen:  screen,
			Color:   color,
			Seed:    seed,
		}

		rep, err := mwktWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwktResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwalkietalkie"},
			mwktReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, antenna=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Antenna, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mwktRNG provides deterministic pseudo-random numbers without touching global state.
type mwktRNG struct {
	state uint64
}

func mwktNewRNG(seed int64) *mwktRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwktRNG{state: s}
}

func (r *mwktRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwktRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mwktRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mwktVec3 struct {
	x, y, z float64
}

func mwktAdd(a, b mwktVec3) mwktVec3            { return mwktVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mwktSub(a, b mwktVec3) mwktVec3            { return mwktVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mwktScale3(a mwktVec3, s float64) mwktVec3 { return mwktVec3{a.x * s, a.y * s, a.z * s} }
func mwktDot(a, b mwktVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mwktCross(a, b mwktVec3) mwktVec3 {
	return mwktVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwktLen(a mwktVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mwktNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mwktUnit(a mwktVec3) mwktVec3 {
	nx, ny, nz := mwktNormalize3(a.x, a.y, a.z)
	return mwktVec3{nx, ny, nz}
}

func mwktOrthoBasis(axis mwktVec3) (mwktVec3, mwktVec3, mwktVec3) {
	w := mwktUnit(axis)
	ref := mwktVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mwktVec3{1, 0, 0}
	}
	u := mwktUnit(mwktCross(ref, w))
	v := mwktUnit(mwktCross(w, u))
	return u, v, w
}

// mwktSubmesh accumulates indexed triangles with unit normals and UVs.
type mwktSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwktSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwktNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwktSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwktSubmesh) addQuad(a, b, c, d mwktVec3, n mwktVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// mwktAddOrientedBox appends a closed 6-face box defined by center, orthonormal axes, and full extents.
func (m *mwktSubmesh) addOrientedBox(center, right, up, fwd mwktVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rx := mwktScale3(right, hx)
	uy := mwktScale3(up, hy)
	fz := mwktScale3(fwd, hz)

	pt := func(sxSign, sySign, szSign float64) mwktVec3 {
		return mwktAdd(center, mwktAdd(mwktScale3(rx, sxSign), mwktAdd(mwktScale3(uy, sySign), mwktScale3(fz, szSign))))
	}

	// +Z front
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), fwd, 0, 0, 1, 1)
	// -Z back
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mwktScale3(fwd, -1), 0, 0, 1, 1)
	// +X right
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), right, 0, 0, 1, 1)
	// -X left
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mwktScale3(right, -1), 0, 0, 1, 1)
	// +Y top
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), up, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mwktScale3(up, -1), 0, 0, 1, 1)
}

func (m *mwktSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mwktVec3{cx, cy, cz},
		mwktVec3{1, 0, 0},
		mwktVec3{0, 1, 0},
		mwktVec3{0, 0, 1},
		sx, sy, sz,
	)
}

// addChamferBox builds an 8-sided vertical chamfered enclosure with beveled top and bottom caps.
func (m *mwktSubmesh) addChamferBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	maxB := math.Min(math.Min(sx, sy), sz) * 0.35
	b := math.Min(bevel, maxB)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	// 8-point chamfered XY contour at a given inset (inset=0 for main body, inset=b for top/bottom cap).
	ringPts := func(y, inset float64) [8]mwktVec3 {
		ix := hx - inset
		iz := hz - inset
		ib := math.Max(b-inset*0.5, 1e-4)
		if ib > ix*0.8 {
			ib = ix * 0.8
		}
		if ib > iz*0.8 {
			ib = iz * 0.8
		}
		return [8]mwktVec3{
			{cx - ix + ib, y, cz + iz},
			{cx + ix - ib, y, cz + iz},
			{cx + ix, y, cz + iz - ib},
			{cx + ix, y, cz - iz + ib},
			{cx + ix - ib, y, cz - iz},
			{cx - ix + ib, y, cz - iz},
			{cx - ix, y, cz - iz + ib},
			{cx - ix, y, cz + iz - ib},
		}
	}

	r0 := ringPts(cy-hy, b*0.7)
	r1 := ringPts(cy-hy+b, 0)
	r2 := ringPts(cy+hy-b, 0)
	r3 := ringPts(cy+hy, b*0.7)

	connectRings := func(lo, hi [8]mwktVec3, v0, v1 float64) {
		for i := 0; i < 8; i++ {
			j := (i + 1) % 8
			e1 := mwktSub(lo[j], lo[i])
			e2 := mwktSub(hi[i], lo[i])
			n := mwktUnit(mwktCross(e1, e2))
			u0 := float64(i) / 8.0
			u1 := float64(i+1) / 8.0
			m.addQuad(lo[i], lo[j], hi[j], hi[i], n, u0, v0, u1, v1)
		}
	}

	connectRings(r0, r1, 0.0, 0.12)
	connectRings(r1, r2, 0.12, 0.88)
	connectRings(r2, r3, 0.88, 1.0)

	// Top cap (+Y).
	topC := m.addVertex(cx, cy+hy, cz, 0, 1, 0, 0.5, 0.5)
	var topIdx [8]uint32
	for i := 0; i < 8; i++ {
		p := r3[i]
		topIdx[i] = m.addVertex(p.x, p.y, p.z, 0, 1, 0, 0.5+(p.x-cx)/sx, 0.5+(p.z-cz)/sz)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(topC, topIdx[i], topIdx[j])
	}

	// Bottom cap (-Y).
	botC := m.addVertex(cx, cy-hy, cz, 0, -1, 0, 0.5, 0.5)
	var botIdx [8]uint32
	for i := 0; i < 8; i++ {
		p := r0[i]
		botIdx[i] = m.addVertex(p.x, p.y, p.z, 0, -1, 0, 0.5+(p.x-cx)/sx, 0.5+(p.z-cz)/sz)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(botC, botIdx[j], botIdx[i])
	}
}

// addCylinder appends a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mwktSubmesh) addCylinder(p0, p1 mwktVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mwktSub(p1, p0)
	h := mwktLen(axis)
	if h < 1e-6 {
		return
	}
	u, v, w := mwktOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
		n := mwktUnit(mwktAdd(radial, mwktScale3(w, slope)))
		q0 := mwktAdd(p0, mwktScale3(radial, r0))
		q1 := mwktAdd(p1, mwktScale3(radial, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n := mwktScale3(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
			q := mwktAdd(p0, mwktScale3(radial, r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n := w
		cIdx := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
			q := mwktAdd(p1, mwktScale3(radial, r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// addKnurledKnob builds a rotary dial with fluted grip ribs and an index pointer ridge.
func (m *mwktSubmesh) addKnurledKnob(base, axis mwktVec3, radius, height float64, flutes int, angleOffset float64) {
	u, v, w := mwktOrthoBasis(axis)
	top := mwktAdd(base, mwktScale3(w, height))
	m.addCylinder(base, top, radius*1.04, radius*0.92, 16, true, true)

	if flutes < 6 {
		flutes = 6
	}
	ribW := (2 * math.Pi * radius / float64(flutes)) * 0.36
	ribD := radius * 0.14
	ribH := height * 0.80
	for i := 0; i < flutes; i++ {
		ang := angleOffset + float64(i)/float64(flutes)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
		tang := mwktAdd(mwktScale3(u, -sa), mwktScale3(v, ca))
		c := mwktAdd(base, mwktAdd(mwktScale3(w, height*0.5), mwktScale3(radial, radius*0.95)))
		m.addOrientedBox(c, tang, w, radial, ribW, ribH, ribD)
	}

	// Top index pointer ridge.
	ca, sa := math.Cos(angleOffset), math.Sin(angleOffset)
	ptrDir := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
	ptrTan := mwktAdd(mwktScale3(u, -sa), mwktScale3(v, ca))
	ptrCenter := mwktAdd(top, mwktAdd(mwktScale3(w, height*0.07), mwktScale3(ptrDir, radius*0.28)))
	m.addOrientedBox(ptrCenter, ptrTan, w, ptrDir, radius*0.18, height*0.14, radius*0.56)
}

// addTubePath sweeps a circular tube with varying radii along a 3D polyline.
func (m *mwktSubmesh) addTubePath(pts []mwktVec3, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mwktVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = mwktUnit(mwktSub(pts[1], pts[0]))
		case i == len(pts)-1:
			tangents[i] = mwktUnit(mwktSub(pts[i], pts[i-1]))
		default:
			t := mwktAdd(mwktUnit(mwktSub(pts[i], pts[i-1])), mwktUnit(mwktSub(pts[i+1], pts[i])))
			if mwktLen(t) < 1e-6 {
				tangents[i] = mwktUnit(mwktSub(pts[i+1], pts[i]))
			} else {
				tangents[i] = mwktUnit(t)
			}
		}
	}

	uPrev, vPrev, _ := mwktOrthoBasis(tangents[0])
	rings := make([][]uint32, len(pts))
	us := make([]mwktVec3, len(pts))
	vs := make([]mwktVec3, len(pts))
	for i, p := range pts {
		t := tangents[i]
		u := mwktSub(uPrev, mwktScale3(t, mwktDot(uPrev, t)))
		if mwktLen(u) < 1e-5 {
			u, _, _ = mwktOrthoBasis(t)
		} else {
			u = mwktUnit(u)
		}
		v := mwktUnit(mwktCross(t, u))
		uPrev, vPrev = u, v
		us[i], vs[i] = u, v

		ring := make([]uint32, segs+1)
		vCoord := float64(i) / float64(len(pts)-1)
		r := radii[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mwktAdd(mwktScale3(u, ca), mwktScale3(v, sa))
			q := mwktAdd(p, mwktScale3(n, r))
			ring[j] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, uCoord, vCoord)
		}
		rings[i] = ring
	}
	_ = vPrev

	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < segs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > 1e-6 {
		n := mwktScale3(tangents[0], -1)
		cIdx := m.addVertex(pts[0].x, pts[0].y, pts[0].z, n.x, n.y, n.z, 0.5, 0.5)
		capR := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mwktAdd(mwktScale3(us[0], ca), mwktScale3(vs[0], sa))
			q := mwktAdd(pts[0], mwktScale3(rad, radii[0]))
			capR[j] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(cIdx, capR[(j+1)%segs], capR[j])
		}
	}

	if capEnd && radii[len(pts)-1] > 1e-6 {
		last := len(pts) - 1
		n := tangents[last]
		cIdx := m.addVertex(pts[last].x, pts[last].y, pts[last].z, n.x, n.y, n.z, 0.5, 0.5)
		capR := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mwktAdd(mwktScale3(us[last], ca), mwktScale3(vs[last], sa))
			q := mwktAdd(pts[last], mwktScale3(rad, radii[last]))
			capR[j] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(cIdx, capR[j], capR[(j+1)%segs])
		}
	}
}

// addHelixCoil generates a coiled cord between p0 and p1 with a gentle sag bow.
func (m *mwktSubmesh) addHelixCoil(p0, p1 mwktVec3, sag mwktVec3, coilRadius, wireRadius float64, turns, stepsPerTurn int) {
	total := turns * stepsPerTurn
	if total < 8 {
		total = 8
	}
	axis := mwktSub(p1, p0)
	u, v, _ := mwktOrthoBasis(axis)

	pts := make([]mwktVec3, total+1)
	rads := make([]float64, total+1)
	for i := 0; i <= total; i++ {
		t := float64(i) / float64(total)
		// Smoothly taper coil amplitude at ends so the cord plugs cleanly into connectors.
		env := math.Sin(math.Pi * t)
		env = math.Min(1.0, env*3.2)
		base := mwktAdd(p0, mwktScale3(axis, t))
		bow := mwktScale3(sag, 4*t*(1-t))
		ang := t * float64(turns) * 2 * math.Pi
		offset := mwktAdd(mwktScale3(u, math.Cos(ang)*coilRadius*env), mwktScale3(v, math.Sin(ang)*coilRadius*env))
		pts[i] = mwktAdd(mwktAdd(base, bow), offset)
		rads[i] = wireRadius
	}
	m.addTubePath(pts, rads, 6, true, true)
}

type mwktMaterials struct {
	housing mwktSubmesh
	rubber  mwktSubmesh
	grille  mwktSubmesh
	antenna mwktSubmesh
	screen  mwktSubmesh
	led     mwktSubmesh
	dock    mwktSubmesh
}

func (ms *mwktMaterials) all() []*mwktSubmesh {
	return []*mwktSubmesh{&ms.housing, &ms.rubber, &ms.grille, &ms.antenna, &ms.screen, &ms.led, &ms.dock}
}

// transformAll applies a uniform scale and translates vertically so minY == 0.
func (ms *mwktMaterials) finalize(scale float64) {
	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			sub.positions[i].X *= float32(scale)
			sub.positions[i].Y *= float32(scale)
			sub.positions[i].Z *= float32(scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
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
}

// translateAndTilt transforms vertices added after startIdx in each submesh by an X-axis tilt and translation.
func (ms *mwktMaterials) snapshotCounts() [7]int {
	subs := ms.all()
	var counts [7]int
	for i, s := range subs {
		counts[i] = len(s.positions)
	}
	return counts
}

func (ms *mwktMaterials) transformSince(counts [7]int, tiltXRad, dx, dy, dz float64) {
	c, s := math.Cos(tiltXRad), math.Sin(tiltXRad)
	subs := ms.all()
	for si, sub := range subs {
		for i := counts[si]; i < len(sub.positions); i++ {
			p := sub.positions[i]
			y := float64(p.Y)*c - float64(p.Z)*s
			z := float64(p.Y)*s + float64(p.Z)*c
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) + dx),
				Y: float32(y + dy),
				Z: float32(z + dz),
			}
			n := sub.normals[i]
			ny := float64(n.Y)*c - float64(n.Z)*s
			nz := float64(n.Y)*s + float64(n.Z)*c
			nx, ny, nz := mwktNormalize3(float64(n.X), ny, nz)
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

type mwktPalette struct {
	housingColor [3]float64
	housingRough float32
	housingMetal float32
	rubberColor  [3]float64
	grilleColor  [3]float64
	grilleMetal  float32
	antennaColor [3]float64
	antennaMetal float32
	antennaRough float32
	screenColor  [3]float64
	ledColor     [3]float64
	dockColor    [3]float64
}

func mwktResolveColorName(preset, colorOpt string) string {
	if colorOpt != "" {
		return colorOpt
	}
	switch preset {
	case "retro":
		return "retro"
	case "manpack":
		return "olive"
	case "firefighter":
		return "yellow"
	case "scifi":
		return "scifi"
	default:
		return "black"
	}
}

func mwktPaletteFor(colorName string) mwktPalette {
	switch colorName {
	case "olive":
		return mwktPalette{
			housingColor: [3]float64{0.26, 0.30, 0.20},
			housingRough: 0.60,
			housingMetal: 0.22,
			rubberColor:  [3]float64{0.10, 0.11, 0.10},
			grilleColor:  [3]float64{0.20, 0.22, 0.18},
			grilleMetal:  0.55,
			antennaColor: [3]float64{0.22, 0.25, 0.18},
			antennaMetal: 0.45,
			antennaRough: 0.48,
			screenColor:  [3]float64{0.42, 0.78, 0.36},
			ledColor:     [3]float64{0.95, 0.35, 0.12},
			dockColor:    [3]float64{0.14, 0.15, 0.13},
		}
	case "yellow":
		return mwktPalette{
			housingColor: [3]float64{0.92, 0.64, 0.08},
			housingRough: 0.42,
			housingMetal: 0.08,
			rubberColor:  [3]float64{0.11, 0.11, 0.12},
			grilleColor:  [3]float64{0.22, 0.23, 0.24},
			grilleMetal:  0.48,
			antennaColor: [3]float64{0.13, 0.13, 0.14},
			antennaMetal: 0.15,
			antennaRough: 0.55,
			screenColor:  [3]float64{0.88, 0.72, 0.22},
			ledColor:     [3]float64{1.00, 0.24, 0.10},
			dockColor:    [3]float64{0.16, 0.16, 0.17},
		}
	case "retro":
		return mwktPalette{
			housingColor: [3]float64{0.68, 0.70, 0.72},
			housingRough: 0.36,
			housingMetal: 0.62,
			rubberColor:  [3]float64{0.12, 0.12, 0.13},
			grilleColor:  [3]float64{0.20, 0.21, 0.23},
			grilleMetal:  0.65,
			antennaColor: [3]float64{0.82, 0.84, 0.86},
			antennaMetal: 0.90,
			antennaRough: 0.18,
			screenColor:  [3]float64{0.94, 0.66, 0.24},
			ledColor:     [3]float64{0.95, 0.18, 0.12},
			dockColor:    [3]float64{0.16, 0.16, 0.18},
		}
	case "scifi":
		return mwktPalette{
			housingColor: [3]float64{0.20, 0.23, 0.28},
			housingRough: 0.30,
			housingMetal: 0.58,
			rubberColor:  [3]float64{0.09, 0.10, 0.12},
			grilleColor:  [3]float64{0.34, 0.38, 0.44},
			grilleMetal:  0.72,
			antennaColor: [3]float64{0.28, 0.32, 0.38},
			antennaMetal: 0.75,
			antennaRough: 0.26,
			screenColor:  [3]float64{0.16, 0.86, 0.98},
			ledColor:     [3]float64{0.20, 0.95, 0.82},
			dockColor:    [3]float64{0.12, 0.14, 0.18},
		}
	default: // black
		return mwktPalette{
			housingColor: [3]float64{0.16, 0.17, 0.18},
			housingRough: 0.56,
			housingMetal: 0.16,
			rubberColor:  [3]float64{0.08, 0.09, 0.09},
			grilleColor:  [3]float64{0.28, 0.29, 0.31},
			grilleMetal:  0.58,
			antennaColor: [3]float64{0.11, 0.11, 0.12},
			antennaMetal: 0.22,
			antennaRough: 0.52,
			screenColor:  [3]float64{0.34, 0.86, 0.42},
			ledColor:     [3]float64{0.22, 0.96, 0.36},
			dockColor:    [3]float64{0.13, 0.14, 0.15},
		}
	}
}

// mwktBuildWhipAntenna builds a flexible rubberized whip antenna with subtle deterministic curve.
func mwktBuildWhipAntenna(ms *mwktMaterials, base mwktVec3, length, baseR, tipR float64, rng *mwktRNG) {
	// Metallic BNC/SMA connector collar.
	ms.grille.addCylinder(base, mwktAdd(base, mwktVec3{0, 0.012, 0}), baseR*1.55, baseR*1.38, 12, true, true)
	// Molded strain-relief boot.
	bootTop := mwktAdd(base, mwktVec3{0, 0.028, 0})
	ms.rubber.addCylinder(mwktAdd(base, mwktVec3{0, 0.011, 0}), bootTop, baseR*1.28, baseR*0.95, 12, false, true)

	bendX := rng.rangeF(-0.012, 0.012) * length
	bendZ := rng.rangeF(-0.010, 0.010) * length
	steps := 8
	pts := make([]mwktVec3, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = mwktVec3{
			x: base.x + bendX*t*t,
			y: bootTop.y + length*t,
			z: base.z + bendZ*t*t,
		}
		rads[i] = baseR*0.78*(1-t) + tipR*t
	}
	ms.antenna.addTubePath(pts, rads, 10, false, true)

	// Protective rubber tip cap.
	tipBase := pts[steps]
	tipTop := mwktAdd(tipBase, mwktVec3{bendX * 0.04, 0.008, bendZ * 0.04})
	ms.rubber.addCylinder(tipBase, tipTop, tipR*1.45, tipR*1.15, 10, true, true)
}

// mwktBuildBeltClip adds a spring-loaded rear belt clip mounted at -Z.
func mwktBuildBeltClip(ms *mwktMaterials, backZ, topY, clipW, clipH float64) {
	// Mounting plate screwed to rear housing.
	ms.rubber.addBox(0, topY-0.012, backZ-0.004, clipW*1.15, 0.026, 0.008)
	// Spring hinge barrel.
	ms.grille.addCylinder(
		mwktVec3{-clipW * 0.45, topY - 0.012, backZ - 0.010},
		mwktVec3{clipW * 0.45, topY - 0.012, backZ - 0.010},
		0.0045, 0.0045, 10, true, true,
	)
	// Top thumb-release tab.
	ms.grille.addOrientedBox(
		mwktVec3{0, topY + 0.005, backZ - 0.012},
		mwktVec3{1, 0, 0},
		mwktUnit(mwktVec3{0, 0.94, 0.34}),
		mwktUnit(mwktVec3{0, -0.34, 0.94}),
		clipW*0.88, 0.020, 0.004,
	)
	// Main clip arm angled gently toward the radio body.
	ms.grille.addOrientedBox(
		mwktVec3{0, topY - 0.012 - clipH*0.5, backZ - 0.012},
		mwktVec3{1, 0, 0},
		mwktUnit(mwktVec3{0, 0.995, -0.095}),
		mwktUnit(mwktVec3{0, 0.095, 0.995}),
		clipW*0.86, clipH, 0.004,
	)
	// Flared bottom lip to slide over a belt.
	ms.rubber.addOrientedBox(
		mwktVec3{0, topY - 0.012 - clipH - 0.005, backZ - 0.014},
		mwktVec3{1, 0, 0},
		mwktUnit(mwktVec3{0, 0.80, 0.60}),
		mwktUnit(mwktVec3{0, -0.60, 0.80}),
		clipW*0.90, 0.014, 0.005,
	)
}

// mwktBuildTactical constructs a PRC-152 style rugged military handheld transceiver.
func mwktBuildTactical(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		w = 0.068
		h = 0.184
		d = 0.040
	)
	// Lower rubberized battery pack boot (grounded at y = 0).
	ms.rubber.addChamferBox(0, 0.024, 0, w+0.004, 0.048, d+0.004, 0.005)
	// Main upper polymer/aluminum housing.
	ms.housing.addChamferBox(0, 0.044+(h-0.044)*0.5, 0, w, h-0.044, d, 0.006)
	// Battery release latches on left/right bottom seam.
	ms.grille.addBox(-w*0.5-0.002, 0.048, 0, 0.005, 0.014, 0.016)
	ms.grille.addBox(w*0.5+0.002, 0.048, 0, 0.005, 0.014, 0.016)

	// Ribbed rubber grip rails on left and right sides.
	for _, side := range []float64{-1, 1} {
		ms.rubber.addBox(side*(w*0.5+0.0015), 0.095, 0, 0.004, 0.088, d*0.72)
		for i := 0; i < 6; i++ {
			ry := 0.058 + float64(i)*0.013
			ms.rubber.addBox(side*(w*0.5+0.0035), ry, 0, 0.0035, 0.0055, d*0.64)
		}
	}

	// Front speaker grille housing (+Z).
	frontZ := d * 0.5
	ms.rubber.addBox(0, 0.148, frontZ+0.0015, w*0.78, 0.046, 0.004)
	for i := 0; i < 6; i++ {
		ly := 0.132 + float64(i)*0.0062
		ms.grille.addBox(0, ly, frontZ+0.0035, w*0.66, 0.0030, 0.003)
	}
	// Center microphone eyelet below speaker.
	ms.grille.addCylinder(
		mwktVec3{0.018, 0.122, frontZ},
		mwktVec3{0.018, 0.122, frontZ + 0.0035},
		0.0032, 0.0032, 10, false, true,
	)

	// Recessed LCD bezel and screen.
	ms.rubber.addBox(0, 0.100, frontZ+0.0018, w*0.76, 0.034, 0.004)
	ms.screen.addBox(0, 0.100, frontZ+0.0036, w*0.66, 0.025, 0.002)
	// Front status LED next to bezel.
	ms.led.addCylinder(
		mwktVec3{-0.020, 0.122, frontZ + 0.001},
		mwktVec3{-0.020, 0.122, frontZ + 0.0045},
		0.0028, 0.0022, 10, false, true,
	)

	// Tactile 4x3 keypad + navigation pad.
	ms.rubber.addBox(0, 0.056, frontZ+0.0012, w*0.76, 0.044, 0.003)
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			kx := -0.016 + float64(col)*0.016
			ky := 0.040 + float64(row)*0.0095
			ms.grille.addBox(kx, ky, frontZ+0.0032, 0.011, 0.0058, 0.0026)
		}
	}

	// Left-side PTT button with protective guard rails (-X).
	ms.housing.addBox(-w*0.5-0.0025, 0.165, 0.002, 0.006, 0.005, 0.022)
	ms.housing.addBox(-w*0.5-0.0025, 0.123, 0.002, 0.006, 0.005, 0.022)
	ms.rubber.addBox(-w*0.5-0.0042, 0.144, 0.002, 0.0065, 0.032, 0.016)
	// Secondary monitor button below PTT.
	ms.grille.addBox(-w*0.5-0.0032, 0.112, 0.002, 0.0045, 0.011, 0.011)

	// Right-side 6-pin tactical headset port with knurled dust cap (+X).
	ms.grille.addCylinder(
		mwktVec3{w * 0.5, 0.146, 0},
		mwktVec3{w*0.5 + 0.007, 0.146, 0},
		0.0085, 0.0080, 12, false, true,
	)
	ms.rubber.addCylinder(
		mwktVec3{w*0.5 + 0.006, 0.146, 0},
		mwktVec3{w*0.5 + 0.010, 0.146, 0},
		0.0072, 0.0065, 12, false, true,
	)

	// Top deck: whip antenna, two rotary knobs, top LED beacon, and protective crown.
	topY := h
	ms.housing.addBox(0, topY+0.003, 0, w*0.92, 0.006, d*0.86)
	mwktBuildWhipAntenna(ms, mwktVec3{-0.020, topY + 0.005, 0}, 0.21*opts.Antenna, 0.0055, 0.0022, rng)
	ms.rubber.addKnurledKnob(mwktVec3{0.004, topY + 0.005, 0}, mwktVec3{0, 1, 0}, 0.0092, 0.018, 12, rng.rangeF(0, 2*math.Pi))
	ms.rubber.addKnurledKnob(mwktVec3{0.023, topY + 0.005, 0}, mwktVec3{0, 1, 0}, 0.0076, 0.015, 10, rng.rangeF(0, 2*math.Pi))
	ms.led.addCylinder(
		mwktVec3{-0.008, topY + 0.005, 0.011},
		mwktVec3{-0.008, topY + 0.010, 0.011},
		0.0030, 0.0022, 10, false, true,
	)

	if opts.Clip {
		mwktBuildBeltClip(ms, -d*0.5, 0.150, 0.026, 0.088)
	}
}

// mwktBuildRetro constructs a chunky 1980s silver-and-black CB walkie-talkie.
func mwktBuildRetro(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		w = 0.080
		h = 0.208
		d = 0.050
	)
	// Dark main body shell with chamfered edges.
	ms.rubber.addChamferBox(0, h*0.5, -0.002, w, h, d-0.004, 0.005)
	// Brushed silver/metallic front faceplate & top bezel trim.
	ms.housing.addChamferBox(0, h*0.5, d*0.5-0.004, w*0.94, h*0.95, 0.010, 0.003)

	frontZ := d*0.5 + 0.001
	// Upper slotted speaker grille (9 deep horizontal bars).
	ms.rubber.addBox(0, 0.152, frontZ+0.001, w*0.80, 0.078, 0.004)
	for i := 0; i < 9; i++ {
		ly := 0.118 + float64(i)*0.0082
		ms.grille.addBox(0, ly, frontZ+0.0032, w*0.74, 0.0036, 0.0032)
	}
	// Chrome inner speaker ring emblem.
	ms.housing.addCylinder(
		mwktVec3{0, 0.152, frontZ + 0.002},
		mwktVec3{0, 0.152, frontZ + 0.0055},
		0.016, 0.015, 16, false, true,
	)

	// Analog signal/battery needle meter window.
	ms.rubber.addBox(0, 0.086, frontZ+0.0015, w*0.74, 0.032, 0.004)
	ms.screen.addBox(0, 0.086, frontZ+0.0035, w*0.64, 0.022, 0.002)
	// Tiny meter needle inside window.
	needleAngle := rng.rangeF(-0.45, 0.45)
	ms.rubber.addOrientedBox(
		mwktVec3{math.Sin(needleAngle) * 0.005, 0.085, frontZ + 0.0050},
		mwktUnit(mwktVec3{math.Cos(needleAngle), -math.Sin(needleAngle), 0}),
		mwktUnit(mwktVec3{math.Sin(needleAngle), math.Cos(needleAngle), 0}),
		mwktVec3{0, 0, 1},
		0.0016, 0.016, 0.0012,
	)

	// Red TX power LED indicator.
	ms.led.addCylinder(
		mwktVec3{0.022, 0.060, frontZ + 0.001},
		mwktVec3{0.022, 0.060, frontZ + 0.0055},
		0.0038, 0.0030, 12, false, true,
	)

	// Retro CB slide switch + Morse call button + metallic badge plate.
	ms.rubber.addBox(-0.018, 0.052, frontZ+0.002, 0.014, 0.024, 0.004)
	ms.grille.addBox(-0.018, 0.056, frontZ+0.005, 0.010, 0.009, 0.005)
	ms.grille.addBox(0.016, 0.036, frontZ+0.003, 0.020, 0.014, 0.004)
	ms.housing.addBox(0, 0.018, frontZ+0.0025, w*0.70, 0.010, 0.003)

	// Side oversized rectangular PTT paddle (-X).
	ms.rubber.addBox(-w*0.5-0.005, 0.132, 0.002, 0.010, 0.054, 0.022)
	// Side volume wheel (+X).
	ms.grille.addCylinder(
		mwktVec3{w*0.5 - 0.002, 0.148, 0.004},
		mwktVec3{w*0.5 + 0.005, 0.148, 0.004},
		0.011, 0.011, 14, false, true,
	)

	// Top deck: 5-stage chrome telescoping antenna + large rotary channel dial.
	topY := h
	antBase := mwktVec3{-0.022, topY, 0}
	ms.grille.addCylinder(antBase, mwktAdd(antBase, mwktVec3{0, 0.014, 0}), 0.0085, 0.0075, 14, true, true)
	totalLen := 0.26 * opts.Antenna
	stages := 5
	stageLen := totalLen / float64(stages)
	yCur := topY + 0.013
	for s := 0; s < stages; s++ {
		r := 0.0052 - float64(s)*0.00075
		ms.antenna.addCylinder(
			mwktVec3{antBase.x, yCur, antBase.z},
			mwktVec3{antBase.x, yCur + stageLen, antBase.z},
			r, r*0.95, 12, false, true,
		)
		yCur += stageLen
	}
	// Chrome ball tip.
	ms.antenna.addCylinder(
		mwktVec3{antBase.x, yCur - 0.001, antBase.z},
		mwktVec3{antBase.x, yCur + 0.007, antBase.z},
		0.0045, 0.0025, 12, true, true,
	)

	// Chunky retro channel dial on top right.
	ms.rubber.addKnurledKnob(mwktVec3{0.016, topY, 0}, mwktVec3{0, 1, 0}, 0.014, 0.020, 14, rng.rangeF(0, 2*math.Pi))

	if opts.Clip {
		mwktBuildBeltClip(ms, -d*0.5, 0.160, 0.030, 0.095)
	}
}

// mwktBuildManpack constructs a heavy military field backpack transceiver with coiled handset and blade antenna.
func mwktBuildManpack(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		w = 0.250
		h = 0.300
		d = 0.120
	)
	// Four rubber shock feet grounded at y = 0.
	footH := 0.014
	for _, fx := range []float64{-w*0.5 + 0.024, w*0.5 - 0.024} {
		for _, fz := range []float64{-d*0.5 + 0.020, d*0.5 - 0.020} {
			ms.rubber.addCylinder(
				mwktVec3{fx, 0, fz},
				mwktVec3{fx, footH, fz},
				0.014, 0.012, 10, true, true,
			)
		}
	}

	// Lower battery box + upper transceiver chassis separated by a gasket seam.
	batH := 0.095
	ms.housing.addChamferBox(0, footH+batH*0.5, 0, w, batH, d, 0.008)
	ms.rubber.addBox(0, footH+batH, 0, w+0.004, 0.008, d+0.004)
	mainH := h - batH
	ms.housing.addChamferBox(0, footH+batH+mainH*0.5, 0, w, mainH, d, 0.008)

	// Side toggle latches clamping battery box to main body.
	for _, side := range []float64{-1, 1} {
		ms.grille.addBox(side*(w*0.5+0.005), footH+batH, 0, 0.010, 0.034, 0.024)
		// Tubular steel protective roll-bar handles at top left & right shoulders.
		topY := footH + h
		pts := []mwktVec3{
			{side * (w*0.5 - 0.018), topY, d*0.5 - 0.018},
			{side * (w*0.5 - 0.018), topY + 0.032, d*0.5 - 0.018},
			{side * (w*0.5 - 0.018), topY + 0.032, -d*0.5 + 0.018},
			{side * (w*0.5 - 0.018), topY, -d*0.5 + 0.018},
		}
		rads := []float64{0.006, 0.006, 0.006, 0.006}
		ms.grille.addTubePath(pts, rads, 10, true, true)
	}

	// Front control faceplate (+Z).
	frontZ := d * 0.5
	panelY := footH + batH + mainH*0.5
	ms.grille.addBox(0, panelY, frontZ+0.002, w*0.86, mainH*0.82, 0.005)
	// Recessed frequency dial window & indicator jewel.
	ms.rubber.addBox(-0.042, panelY+0.046, frontZ+0.005, 0.095, 0.036, 0.005)
	ms.screen.addBox(-0.042, panelY+0.046, frontZ+0.0075, 0.084, 0.026, 0.002)
	ms.led.addCylinder(
		mwktVec3{0.026, panelY + 0.048, frontZ + 0.004},
		mwktVec3{0.026, panelY + 0.048, frontZ + 0.011},
		0.0055, 0.0045, 12, false, true,
	)

	// Twin large fluted frequency-tuning knobs on front face.
	ms.rubber.addKnurledKnob(mwktVec3{-0.062, panelY - 0.018, frontZ + 0.004}, mwktVec3{0, 0, 1}, 0.022, 0.022, 14, rng.rangeF(0, 2*math.Pi))
	ms.rubber.addKnurledKnob(mwktVec3{0.002, panelY - 0.018, frontZ + 0.004}, mwktVec3{0, 0, 1}, 0.020, 0.020, 14, rng.rangeF(0, 2*math.Pi))

	// Circular perforated speaker grille on front-right.
	ms.rubber.addCylinder(
		mwktVec3{0.066, panelY + 0.008, frontZ + 0.003},
		mwktVec3{0.066, panelY + 0.008, frontZ + 0.008},
		0.032, 0.030, 18, false, true,
	)
	for i := -2; i <= 2; i++ {
		ly := panelY + 0.008 + float64(i)*0.009
		lw := math.Sqrt(math.Max(0, 0.026*0.026-float64(i)*0.009*float64(i)*0.009)) * 1.8
		if lw > 0.008 {
			ms.grille.addBox(0.066, ly, frontZ+0.0085, lw, 0.0032, 0.0025)
		}
	}

	// Three guarded toggle switches along bottom of faceplate.
	for i := 0; i < 3; i++ {
		sx := -0.075 + float64(i)*0.038
		sy := panelY - 0.062
		ms.grille.addCylinder(
			mwktVec3{sx, sy, frontZ + 0.003},
			mwktVec3{sx, sy, frontZ + 0.010},
			0.0055, 0.0045, 10, false, true,
		)
		ms.grille.addCylinder(
			mwktVec3{sx, sy, frontZ + 0.009},
			mwktVec3{sx, sy + 0.007, frontZ + 0.020},
			0.0026, 0.0020, 8, false, true,
		)
	}

	// Top deck: heavy spring antenna base + tall foldable flat blade antenna.
	topY := footH + h
	antX := -0.068
	ms.grille.addCylinder(mwktVec3{antX, topY, 0}, mwktVec3{antX, topY + 0.024, 0}, 0.018, 0.015, 14, true, true)
	ms.rubber.addCylinder(mwktVec3{antX, topY + 0.024, 0}, mwktVec3{antX, topY + 0.056, 0}, 0.012, 0.012, 12, false, true)
	// Foldable steel blade antenna (flat tape profile with slight bend).
	bladeLen := 0.42 * opts.Antenna
	bladeBend := rng.rangeF(-0.025, 0.025)
	segs := 6
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ym := topY + 0.056 + bladeLen*(t0+t1)*0.5
		xm := antX + bladeBend*((t0+t1)*0.5)*((t0+t1)*0.5)
		ms.antenna.addBox(xm, ym, 0, 0.016*(1-0.25*t0), bladeLen/float64(segs)+0.002, 0.0032)
	}

	// Military H-250 handset docked on right-side cradle + coiled cord to top-right jack.
	hx := w*0.5 + 0.028
	ms.grille.addBox(w*0.5+0.008, footH+batH+0.11, 0, 0.018, 0.024, 0.026)
	// Handset spine.
	ms.rubber.addChamferBox(hx, footH+batH+0.105, 0, 0.026, 0.145, 0.026, 0.005)
	// Upper earpiece cup and lower mouthpiece cup pointing inward (-X).
	ms.rubber.addCylinder(
		mwktVec3{hx - 0.006, footH + batH + 0.168, 0},
		mwktVec3{hx - 0.028, footH + batH + 0.168, 0},
		0.022, 0.026, 14, true, true,
	)
	ms.rubber.addCylinder(
		mwktVec3{hx - 0.006, footH + batH + 0.042, 0},
		mwktVec3{hx - 0.028, footH + batH + 0.042, 0},
		0.020, 0.023, 14, true, true,
	)
	// Handset squeeze PTT bar.
	ms.grille.addBox(hx-0.014, footH+batH+0.105, 0, 0.007, 0.058, 0.014)

	// Top-right 5-pin handset jack + 3D helical coiled cord to bottom of handset.
	jackPos := mwktVec3{0.055, topY + 0.010, 0.018}
	ms.grille.addCylinder(mwktVec3{jackPos.x, topY, jackPos.z}, jackPos, 0.011, 0.010, 12, true, true)
	cordEnd := mwktVec3{hx, footH + batH + 0.032, 0.006}
	ms.rubber.addHelixCoil(jackPos, cordEnd, mwktVec3{0.045, -0.055, 0.040}, 0.0085, 0.0024, 14, 7)

	// Optional rear backpack frame rails & strap brackets (-Z).
	if opts.Clip {
		for _, rx := range []float64{-w*0.5 + 0.036, w*0.5 - 0.036} {
			ms.grille.addBox(rx, footH+h*0.5, -d*0.5-0.010, 0.014, h*0.92, 0.016)
		}
		ms.grille.addBox(0, footH+h*0.82, -d*0.5-0.012, w*0.78, 0.018, 0.012)
		ms.grille.addBox(0, footH+h*0.22, -d*0.5-0.012, w*0.78, 0.018, 0.012)
	}
}

// mwktBuildFirefighter constructs a high-visibility waterproof emergency radio with shoulder speaker-mic.
func mwktBuildFirefighter(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		w = 0.074
		h = 0.194
		d = 0.046
	)
	// High-visibility waterproof body.
	ms.housing.addChamferBox(0, h*0.5, 0, w, h, d, 0.007)

	// Thick black shock-absorbing rubber corner bumpers & bottom boot.
	ms.rubber.addChamferBox(0, 0.022, 0, w+0.008, 0.044, d+0.008, 0.006)
	ms.rubber.addBox(0, h-0.012, 0, w+0.006, 0.020, d+0.006)
	for _, side := range []float64{-1, 1} {
		ms.rubber.addBox(side*(w*0.5+0.003), h*0.52, 0, 0.008, h*0.66, d*0.86)
	}

	// Front waterproof speaker grille, high-contrast LCD, and gloved-hand buttons.
	frontZ := d * 0.5
	ms.rubber.addBox(0, 0.146, frontZ+0.002, w*0.80, 0.056, 0.005)
	for i := 0; i < 6; i++ {
		ly := 0.125 + float64(i)*0.0082
		ms.grille.addBox(0, ly, frontZ+0.0045, w*0.68, 0.0040, 0.003)
	}
	// Recessed backlit LCD.
	ms.rubber.addBox(0, 0.092, frontZ+0.002, w*0.78, 0.036, 0.005)
	ms.screen.addBox(0, 0.092, frontZ+0.0042, w*0.66, 0.026, 0.002)
	// Oversized 3-button gloved-hand control row.
	for col := -1; col <= 1; col++ {
		ms.grille.addBox(float64(col)*0.019, 0.058, frontZ+0.0035, 0.015, 0.013, 0.004)
	}

	// Oversized gloved-hand PTT paddle on left side (-X).
	ms.housing.addBox(-w*0.5-0.006, 0.136, 0.002, 0.010, 0.046, 0.024)
	ms.rubber.addBox(-w*0.5-0.009, 0.136, 0.002, 0.006, 0.038, 0.018)

	// Top deck: heavy-jacketed whip antenna, oversized gloved knobs, bright emergency distress button.
	topY := h
	mwktBuildWhipAntenna(ms, mwktVec3{-0.022, topY, 0}, 0.18*opts.Antenna, 0.0065, 0.0028, rng)
	ms.rubber.addKnurledKnob(mwktVec3{0.004, topY, 0}, mwktVec3{0, 1, 0}, 0.011, 0.022, 10, rng.rangeF(0, 2*math.Pi))
	ms.rubber.addKnurledKnob(mwktVec3{0.024, topY, 0}, mwktVec3{0, 1, 0}, 0.009, 0.018, 10, rng.rangeF(0, 2*math.Pi))
	// Glowing emergency distress button / beacon on top front.
	ms.led.addCylinder(
		mwktVec3{-0.008, topY, 0.014},
		mwktVec3{-0.008, topY + 0.010, 0.014},
		0.0062, 0.0055, 12, false, true,
	)

	// Optional belt clip + coiled shoulder speaker-mic resting upright beside the radio on y = 0.
	if opts.Clip {
		mwktBuildBeltClip(ms, -d*0.5, 0.156, 0.028, 0.090)

		// Side waterproof accessory connector (+X).
		port := mwktVec3{w*0.5 + 0.006, 0.138, 0}
		ms.grille.addBox(w*0.5+0.004, 0.138, 0, 0.010, 0.032, 0.018)

		// Shoulder speaker-mic grounded cleanly at y = 0 next to the radio.
		mx, mz := 0.098, 0.008
		mw, mh, md := 0.054, 0.078, 0.030
		ms.rubber.addChamferBox(mx, mh*0.5, mz, mw, mh, md, 0.005)
		ms.housing.addBox(mx, mh*0.5, mz+md*0.5+0.001, mw*0.78, mh*0.76, 0.004)
		for i := 0; i < 5; i++ {
			ms.grille.addBox(mx, 0.024+float64(i)*0.0085, mz+md*0.5+0.0035, mw*0.64, 0.0035, 0.0025)
		}
		// Side PTT on shoulder mic + top emergency LED.
		ms.housing.addBox(mx-mw*0.5-0.003, mh*0.55, mz, 0.006, 0.032, 0.014)
		ms.led.addCylinder(
			mwktVec3{mx + 0.012, mh, mz},
			mwktVec3{mx + 0.012, mh + 0.006, mz},
			0.0045, 0.0040, 10, false, true,
		)
		// Spring clip on rear of shoulder mic.
		ms.grille.addBox(mx, mh*0.55, mz-md*0.5-0.005, 0.022, 0.044, 0.008)

		// Coiled black rubber cord linking radio port to bottom of shoulder mic.
		ms.rubber.addHelixCoil(port, mwktVec3{mx, 0.008, mz}, mwktVec3{0.010, -0.028, 0.024}, 0.0065, 0.0020, 10, 6)
	}
}

// mwktBuildSciFi constructs a sleek ergonomic cyberpunk/sci-fi comm-link handset.
func mwktBuildSciFi(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		w = 0.062
		h = 0.176
		d = 0.030
	)
	// Tapered sleek chassis: lower ergonomic grip + wider upper display head.
	ms.housing.addChamferBox(0, 0.046, 0, w*0.86, 0.092, d*0.92, 0.006)
	ms.housing.addChamferBox(0, 0.132, 0, w, 0.088, d, 0.006)
	// Dark recessed side armor channels.
	for _, side := range []float64{-1, 1} {
		ms.rubber.addBox(side*(w*0.44+0.002), 0.056, 0, 0.005, 0.074, d*0.66)
		ms.grille.addBox(side*(w*0.5+0.0015), 0.132, 0, 0.004, 0.068, d*0.56)
	}

	frontZ := d * 0.5
	// Large glowing holographic/OLED display panel.
	ms.rubber.addBox(0, 0.128, frontZ+0.0015, w*0.84, 0.068, 0.004)
	ms.screen.addBox(0, 0.128, frontZ+0.0036, w*0.76, 0.058, 0.002)

	// Stylized 3D waveform equalizer bars across the holographic display.
	bars := 7
	for i := 0; i < bars; i++ {
		bx := -0.018 + float64(i)*0.006
		bh := 0.010 + rng.rangeF(0.006, 0.032)
		ms.led.addBox(bx, 0.128, frontZ+0.0054, 0.0032, bh, 0.0022)
	}

	// Side edge glowing status light strips.
	for _, side := range []float64{-1, 1} {
		ms.led.addBox(side*(w*0.5+0.0028), 0.132, frontZ*0.55, 0.0024, 0.048, 0.0030)
	}

	// Flush capacitive touch deck + micro speaker slits below display.
	ms.rubber.addBox(0, 0.060, frontZ+0.0012, w*0.74, 0.052, 0.003)
	for i := 0; i < 4; i++ {
		ms.grille.addBox(0, 0.042+float64(i)*0.0065, frontZ+0.0028, w*0.52, 0.0024, 0.002)
	}
	// Ergonomic thumb PTT ridge (-X).
	ms.grille.addOrientedBox(
		mwktVec3{-w*0.48 - 0.003, 0.095, 0.002},
		mwktVec3{1, 0, 0},
		mwktUnit(mwktVec3{-0.08, 0.996, 0}),
		mwktVec3{0, 0, 1},
		0.0055, 0.034, 0.012,
	)

	// Top deck: dual asymmetric micro-antennae with glowing micro-beacon tips.
	topY := h
	antL := 0.085 * opts.Antenna
	antR := 0.058 * opts.Antenna
	pL0 := mwktVec3{-0.018, topY, 0}
	pL1 := mwktVec3{-0.023, topY + antL, -0.003}
	ms.antenna.addCylinder(pL0, pL1, 0.0042, 0.0022, 10, true, true)
	ms.led.addCylinder(pL1, mwktAdd(pL1, mwktVec3{-0.0005, 0.006, 0}), 0.0026, 0.0018, 10, false, true)

	pR0 := mwktVec3{0.016, topY, 0}
	pR1 := mwktVec3{0.021, topY + antR, -0.002}
	ms.antenna.addCylinder(pR0, pR1, 0.0036, 0.0018, 10, true, true)
	ms.led.addCylinder(pR1, mwktAdd(pR1, mwktVec3{0.0005, 0.005, 0}), 0.0022, 0.0016, 10, false, true)

	// Center chamfered emitter fin.
	ms.grille.addBox(0, topY+0.008, 0, 0.014, 0.016, 0.012)

	if opts.Clip {
		// Sleek magnetic armor/belt clasp on rear (-Z).
		ms.grille.addChamferBox(0, 0.096, -d*0.5-0.005, 0.032, 0.056, 0.010, 0.003)
		ms.rubber.addBox(0, 0.096, -d*0.5-0.010, 0.022, 0.040, 0.004)
	}
}

// mwktBuildCharger constructs a dual-bay desktop charging cradle with twin docked tactical walkie-talkies.
func mwktBuildCharger(ms *mwktMaterials, opts mwktOptions, rng *mwktRNG) {
	const (
		cw = 0.206
		ch = 0.064
		cd = 0.094
	)
	// Four rubber base pads grounded at y = 0.
	footH := 0.006
	for _, fx := range []float64{-cw*0.5 + 0.020, cw*0.5 - 0.020} {
		for _, fz := range []float64{-cd*0.5 + 0.016, cd*0.5 - 0.016} {
			ms.rubber.addCylinder(mwktVec3{fx, 0, fz}, mwktVec3{fx, footH, fz}, 0.010, 0.010, 10, true, true)
		}
	}

	// Main charging cradle body (stepped profile: taller rear backrest, lower front apron).
	ms.dock.addChamferBox(0, footH+ch*0.36, 0, cw, ch*0.72, cd, 0.006)
	ms.dock.addChamferBox(0, footH+ch*0.72, -cd*0.18, cw*0.96, ch*0.56, cd*0.58, 0.005)
	// Center divider wall between left and right charging wells.
	ms.dock.addBox(0, footH+ch*0.60, 0.004, 0.016, ch*0.64, cd*0.76)

	// Bay trim, charging contact pins, and front charging status LEDs.
	bayXs := []float64{-0.050, 0.050}
	for _, bx := range bayXs {
		ms.rubber.addBox(bx, footH+ch*0.56, 0.006, 0.078, 0.012, 0.052)
		for p := -1; p <= 1; p++ {
			ms.grille.addBox(bx+float64(p)*0.012, footH+ch*0.42, 0.008, 0.004, 0.012, 0.004)
		}
		// Front status LED indicator per bay.
		ms.rubber.addBox(bx, footH+0.018, cd*0.5+0.001, 0.022, 0.010, 0.004)
		ms.led.addBox(bx, footH+0.018, cd*0.5+0.0032, 0.014, 0.0045, 0.0025)
	}

	// Rear DC power port & short strain-relief cable stub (-Z).
	ms.grille.addCylinder(
		mwktVec3{0, footH + 0.018, -cd * 0.5},
		mwktVec3{0, footH + 0.018, -cd*0.5 - 0.008},
		0.006, 0.0055, 10, false, true,
	)
	ms.rubber.addCylinder(
		mwktVec3{0, footH + 0.018, -cd*0.5 - 0.008},
		mwktVec3{0, footH + 0.018, -cd*0.5 - 0.028},
		0.0038, 0.0032, 8, false, true,
	)

	// Dock twin tactical walkie-talkies into the left and right bays, gently reclined.
	for i, bx := range bayXs {
		snap := ms.snapshotCounts()
		subRNG := mwktNewRNG(opts.Seed + int64(i+1)*7919)
		mwktBuildTactical(ms, opts, subRNG)
		ms.transformSince(snap, -0.10, bx, footH+0.018, 0.006)
	}
}

func mwktCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mwktBuildScene(opts mwktOptions) (*scenemodel.Built, mwktReport, error) {
	colorName := mwktResolveColorName(opts.Preset, opts.Color)
	pal := mwktPaletteFor(colorName)
	rng := mwktNewRNG(opts.Seed)

	var ms mwktMaterials
	switch opts.Preset {
	case "tactical":
		mwktBuildTactical(&ms, opts, rng)
	case "retro":
		mwktBuildRetro(&ms, opts, rng)
	case "manpack":
		mwktBuildManpack(&ms, opts, rng)
	case "firefighter":
		mwktBuildFirefighter(&ms, opts, rng)
	case "scifi":
		mwktBuildSciFi(&ms, opts, rng)
	case "charger":
		mwktBuildCharger(&ms, opts, rng)
	default:
		return nil, mwktReport{}, fmt.Errorf("gen mesh walkietalkie: unknown style %q", opts.Preset)
	}

	ms.finalize(opts.Scale)

	screenBase := pal.screenColor
	screenEmissive := math3d.Vec3{
		X: float32(pal.screenColor[0] * 1.15),
		Y: float32(pal.screenColor[1] * 1.15),
		Z: float32(pal.screenColor[2] * 1.15),
	}
	ledBase := pal.ledColor
	ledEmissive := math3d.Vec3{
		X: float32(pal.ledColor[0] * 1.85),
		Y: float32(pal.ledColor[1] * 1.85),
		Z: float32(pal.ledColor[2] * 1.85),
	}
	if !opts.Screen {
		screenBase = [3]float64{0.10, 0.12, 0.11}
		screenEmissive = math3d.Vec3{}
		ledBase = [3]float64{0.14, 0.14, 0.14}
		ledEmissive = math3d.Vec3{}
	}

	type mwktMatDef struct {
		sub *mwktSubmesh
		mat scenemodel.Material
	}
	matDefs := []mwktMatDef{
		{
			sub: &ms.housing,
			mat: scenemodel.Material{
				Name:      "walkietalkie_housing",
				BaseColor: math3d.Vec4{X: float32(pal.housingColor[0]), Y: float32(pal.housingColor[1]), Z: float32(pal.housingColor[2]), W: 1},
				Roughness: pal.housingRough,
				Metallic:  pal.housingMetal,
			},
		},
		{
			sub: &ms.rubber,
			mat: scenemodel.Material{
				Name:      "walkietalkie_rubber",
				BaseColor: math3d.Vec4{X: float32(pal.rubberColor[0]), Y: float32(pal.rubberColor[1]), Z: float32(pal.rubberColor[2]), W: 1},
				Roughness: 0.82,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.grille,
			mat: scenemodel.Material{
				Name:      "walkietalkie_grille",
				BaseColor: math3d.Vec4{X: float32(pal.grilleColor[0]), Y: float32(pal.grilleColor[1]), Z: float32(pal.grilleColor[2]), W: 1},
				Roughness: 0.38,
				Metallic:  pal.grilleMetal,
			},
		},
		{
			sub: &ms.antenna,
			mat: scenemodel.Material{
				Name:      "walkietalkie_antenna",
				BaseColor: math3d.Vec4{X: float32(pal.antennaColor[0]), Y: float32(pal.antennaColor[1]), Z: float32(pal.antennaColor[2]), W: 1},
				Roughness: pal.antennaRough,
				Metallic:  pal.antennaMetal,
			},
		},
		{
			sub: &ms.screen,
			mat: scenemodel.Material{
				Name:      "walkietalkie_screen",
				BaseColor: math3d.Vec4{X: float32(screenBase[0]), Y: float32(screenBase[1]), Z: float32(screenBase[2]), W: 1},
				Emissive:  screenEmissive,
				Roughness: 0.14,
				Metallic:  0.06,
			},
		},
		{
			sub: &ms.led,
			mat: scenemodel.Material{
				Name:      "walkietalkie_led",
				BaseColor: math3d.Vec4{X: float32(ledBase[0]), Y: float32(ledBase[1]), Z: float32(ledBase[2]), W: 1},
				Emissive:  ledEmissive,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: &ms.dock,
			mat: scenemodel.Material{
				Name:      "walkietalkie_dock",
				BaseColor: math3d.Vec4{X: float32(pal.dockColor[0]), Y: float32(pal.dockColor[1]), Z: float32(pal.dockColor[2]), W: 1},
				Roughness: 0.50,
				Metallic:  0.14,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("walkietalkie")
	if err := root.AddChild(node); err != nil {
		return nil, mwktReport{}, fmt.Errorf("gen mesh walkietalkie: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"walkietalkie": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "walkietalkie",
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

	rep := mwktReport{
		Preset:    opts.Preset,
		Color:     colorName,
		Scale:     opts.Scale,
		Antenna:   opts.Antenna,
		Clip:      opts.Clip,
		Screen:    opts.Screen,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mwktCleanVec3(bMin),
		BoundsMax: mwktCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwktWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwalkietalkie-*.tmp")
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

func mwktWriteGLB(outPath string, opts mwktOptions) (mwktReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwktReport{}, errors.New("gen mesh walkietalkie: output path is required")
	}

	built, rep, err := mwktBuildScene(opts)
	if err != nil {
		return mwktReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwktReport{}, fmt.Errorf("gen mesh walkietalkie: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwktReport{}, fmt.Errorf("gen mesh walkietalkie: mkdir: %w", err)
	}
	if err := mwktWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwktReport{}, fmt.Errorf("gen mesh walkietalkie: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
