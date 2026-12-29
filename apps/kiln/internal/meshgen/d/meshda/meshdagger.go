package meshda

import (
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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshdaggerCommand = &clikit.Command{
	Name:    "meshdagger",
	Summary: "Generate procedural RPG/stealth dagger, stiletto, kris, kukri, kunai, and ritual athame GLBs",
	Define:  mdgrDefine,
}

const (
	mdgrDefaultPreset = "rondel"
	mdgrDefaultFinish = "steel"
	mdgrDefaultScale  = 1.0
	mdgrDefaultCount  = 1
	mdgrDefaultSeed   = int64(1)
	mdgrMinCount      = 1
	mdgrMaxCount      = 3
)

type mdgrOptions struct {
	Preset string
	Finish string
	Scale  float64
	Count  int
	Sheath bool
	Stand  bool
	Seed   int64
}

type mdgrReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Count     int        `json:"count"`
	Sheath    bool       `json:"sheath"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mdgrResult struct {
	clikit.Result
	mdgrReport
}

func mdgrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		sheath  bool
		stand   bool
		count   int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdgrDefaultPreset, "dagger `style`: rondel, stiletto, kris, kukri, kunai, or ritual")
	fs.Float64Var(&scale, "scale", mdgrDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&sheath, "sheath", false, "include a fitted leather and metal scabbard beside the blade")
	fs.BoolVar(&stand, "stand", false, "include a tabletop dagger display stand")
	fs.IntVar(&count, "count", mdgrDefaultCount, "number of daggers in a fanned set (1..3, suited for kunai)")
	fs.StringVar(&finish, "finish", mdgrDefaultFinish, "material `finish`: steel, obsidian, silver, gilded, or arcane")
	fs.Int64Var(&seed, "seed", mdgrDefaultSeed, "deterministic PRNG `seed` for subtle silhouette and rune variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dagger takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dagger needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mdgrValidPreset(preset) {
			return clikit.Usagef("-style must be rondel, stiletto, kris, kukri, kunai, or ritual, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mdgrValidFinish(finish) {
			return clikit.Usagef("-finish must be steel, obsidian, silver, gilded, or arcane, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if count < mdgrMinCount || count > mdgrMaxCount {
			return clikit.Usagef("-count must be in [%d, %d], got %d", mdgrMinCount, mdgrMaxCount, count)
		}

		opts := mdgrOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Count:  count,
			Sheath: sheath,
			Stand:  stand,
			Seed:   seed,
		}

		rep, err := mdgrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdgrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdagger"},
			mdgrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, count=%d, sheath=%t, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Count, rep.Sheath, rep.Stand, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdgrValidPreset(p string) bool {
	switch p {
	case "rondel", "stiletto", "kris", "kukri", "kunai", "ritual":
		return true
	default:
		return false
	}
}

func mdgrValidFinish(f string) bool {
	switch f {
	case "steel", "obsidian", "silver", "gilded", "arcane":
		return true
	default:
		return false
	}
}

// mdgrVec3 is an internal float64 3D vector for deterministic geometry construction.
type mdgrVec3 struct {
	x, y, z float64
}

func mdgrV(x, y, z float64) mdgrVec3 { return mdgrVec3{x: x, y: y, z: z} }

func mdgrAdd(a, b mdgrVec3) mdgrVec3 { return mdgrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdgrSub(a, b mdgrVec3) mdgrVec3 { return mdgrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdgrMul(a mdgrVec3, s float64) mdgrVec3 {
	return mdgrVec3{a.x * s, a.y * s, a.z * s}
}
func mdgrDot(a, b mdgrVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mdgrCross(a, b mdgrVec3) mdgrVec3 {
	return mdgrVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mdgrLen(a mdgrVec3) float64 { return math.Sqrt(mdgrDot(a, a)) }
func mdgrNorm(a mdgrVec3) mdgrVec3 {
	l := mdgrLen(a)
	if l < 1e-12 {
		return mdgrVec3{0, 1, 0}
	}
	return mdgrVec3{a.x / l, a.y / l, a.z / l}
}
func mdgrLerp(a, b mdgrVec3, t float64) mdgrVec3 {
	return mdgrVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mdgrRotY(v mdgrVec3, rad float64) mdgrVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdgrVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func mdgrRotX(v mdgrVec3, rad float64) mdgrVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdgrVec3{
		x: v.x,
		y: v.y*c - v.z*s,
		z: v.y*s + v.z*c,
	}
}

func mdgrRotZ(v mdgrVec3, rad float64) mdgrVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mdgrVec3{
		x: v.x*c - v.y*s,
		y: v.x*s + v.y*c,
		z: v.z,
	}
}

// mdgrXform applies local rotation (Z then X then Y) followed by translation.
type mdgrXform struct {
	pos  mdgrVec3
	rotX float64
	rotY float64
	rotZ float64
}

func (xf mdgrXform) applyPoint(p mdgrVec3) mdgrVec3 {
	v := p
	if xf.rotZ != 0 {
		v = mdgrRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mdgrRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mdgrRotY(v, xf.rotY)
	}
	return mdgrAdd(v, xf.pos)
}

func (xf mdgrXform) applyDir(d mdgrVec3) mdgrVec3 {
	v := d
	if xf.rotZ != 0 {
		v = mdgrRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mdgrRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mdgrRotY(v, xf.rotY)
	}
	return mdgrNorm(v)
}

// mdgrRNG is a deterministic SplitMix64-based PRNG.
type mdgrRNG struct {
	state uint64
}

func mdgrNewRNG(seed int64) *mdgrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mdgrRNG{state: s}
}

func (r *mdgrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdgrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdgrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mdgrSubmesh accumulates indexed triangles for a single material slot.
type mdgrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdgrSubmesh) addVertex(p, n mdgrVec3, u, v float64) uint32 {
	nn := mdgrNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdgrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addFlatQuad appends a flat-shaded quad (p0, p1, p2, p3 in CCW order).
func (m *mdgrSubmesh) addFlatQuad(p0, p1, p2, p3 mdgrVec3, u0, v0, u1, v1 float64) {
	e1 := mdgrSub(p1, p0)
	e2 := mdgrSub(p2, p0)
	n := mdgrCross(e1, e2)
	if mdgrLen(n) < 1e-12 {
		n = mdgrCross(mdgrSub(p2, p0), mdgrSub(p3, p0))
	}
	if mdgrLen(n) < 1e-12 {
		return
	}
	n = mdgrNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	if mdgrLen(mdgrCross(mdgrSub(p1, p0), mdgrSub(p2, p0))) > 1e-12 {
		m.addTri(i0, i1, i2)
	}
	if mdgrLen(mdgrCross(mdgrSub(p2, p0), mdgrSub(p3, p0))) > 1e-12 {
		m.addTri(i0, i2, i3)
	}
}

// addFlatTri appends a flat-shaded triangle (p0, p1, p2 in CCW order).
func (m *mdgrSubmesh) addFlatTri(p0, p1, p2 mdgrVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := mdgrCross(mdgrSub(p1, p0), mdgrSub(p2, p0))
	if mdgrLen(n) < 1e-12 {
		return
	}
	n = mdgrNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.addTri(i0, i1, i2)
}

// mdgrMatSlots holds the five PBR material submeshes for a dagger scene.
type mdgrMatSlots struct {
	blade    *mdgrSubmesh
	metal    *mdgrSubmesh
	grip     *mdgrSubmesh
	scabbard *mdgrSubmesh
	accent   *mdgrSubmesh
}

func mdgrNewMatSlots() *mdgrMatSlots {
	return &mdgrMatSlots{
		blade:    &mdgrSubmesh{},
		metal:    &mdgrSubmesh{},
		grip:     &mdgrSubmesh{},
		scabbard: &mdgrSubmesh{},
		accent:   &mdgrSubmesh{},
	}
}

func (s *mdgrMatSlots) all() []*mdgrSubmesh {
	return []*mdgrSubmesh{s.blade, s.metal, s.grip, s.scabbard, s.accent}
}

// mdgrAddLoftFaceted lofts a sequence of cross-section rings with crisp faceted shading.
// Each ring must have the same number of vertices ordered CCW when viewed from the end toward start.
func mdgrAddLoftFaceted(sub *mdgrSubmesh, xf mdgrXform, rings [][]mdgrVec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	worldRings := make([][]mdgrVec3, len(rings))
	for i, r := range rings {
		wr := make([]mdgrVec3, nSeg)
		for j := 0; j < nSeg; j++ {
			wr[j] = xf.applyPoint(r[j])
		}
		worldRings[i] = wr
	}
	for i := 0; i < len(worldRings)-1; i++ {
		v0 := float64(i) / float64(len(worldRings)-1)
		v1 := float64(i+1) / float64(len(worldRings)-1)
		r0, r1 := worldRings[i], worldRings[i+1]
		for j := 0; j < nSeg; j++ {
			jn := (j + 1) % nSeg
			u0 := float64(j) / float64(nSeg)
			u1 := float64(j+1) / float64(nSeg)
			sub.addFlatQuad(r0[j], r1[j], r1[jn], r0[jn], u0, v0, u1, v1)
		}
	}
	if capStart {
		mdgrCapRing(sub, worldRings[0], false)
	}
	if capEnd {
		mdgrCapRing(sub, worldRings[len(worldRings)-1], true)
	}
}

// mdgrAddLoftSmooth lofts a sequence of cross-section rings with smooth vertex normals.
func mdgrAddLoftSmooth(sub *mdgrSubmesh, xf mdgrXform, rings [][]mdgrVec3, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSeg := len(rings[0])
	if nSeg < 3 {
		return
	}
	worldRings := make([][]mdgrVec3, len(rings))
	centers := make([]mdgrVec3, len(rings))
	for i, r := range rings {
		wr := make([]mdgrVec3, nSeg)
		var c mdgrVec3
		for j := 0; j < nSeg; j++ {
			wr[j] = xf.applyPoint(r[j])
			c = mdgrAdd(c, wr[j])
		}
		worldRings[i] = wr
		centers[i] = mdgrMul(c, 1.0/float64(nSeg))
	}

	ringIdx := make([][]uint32, len(worldRings))
	for i, wr := range worldRings {
		v := float64(i) / float64(len(worldRings)-1)
		var tangent mdgrVec3
		if i == 0 {
			tangent = mdgrSub(centers[1], centers[0])
		} else if i == len(worldRings)-1 {
			tangent = mdgrSub(centers[i], centers[i-1])
		} else {
			tangent = mdgrSub(centers[i+1], centers[i-1])
		}
		ringIdx[i] = make([]uint32, nSeg+1)
		for j := 0; j <= nSeg; j++ {
			jj := j % nSeg
			prev := (jj + nSeg - 1) % nSeg
			next := (jj + 1) % nSeg
			edgeCirc := mdgrSub(wr[next], wr[prev])
			n := mdgrCross(tangent, edgeCirc)
			if mdgrLen(n) < 1e-12 {
				n = mdgrSub(wr[jj], centers[i])
			}
			u := float64(j) / float64(nSeg)
			ringIdx[i][j] = sub.addVertex(wr[jj], n, u, v)
		}
	}

	for i := 0; i < len(worldRings)-1; i++ {
		for j := 0; j < nSeg; j++ {
			a := ringIdx[i][j]
			b := ringIdx[i+1][j]
			c := ringIdx[i+1][j+1]
			d := ringIdx[i][j+1]
			sub.addTri(a, b, c)
			sub.addTri(a, c, d)
		}
	}
	if capStart {
		mdgrCapRing(sub, worldRings[0], false)
	}
	if capEnd {
		mdgrCapRing(sub, worldRings[len(worldRings)-1], true)
	}
}

func mdgrCapRing(sub *mdgrSubmesh, ring []mdgrVec3, reverse bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	var c mdgrVec3
	for _, p := range ring {
		c = mdgrAdd(c, p)
	}
	c = mdgrMul(c, 1.0/float64(n))
	for j := 0; j < n; j++ {
		jn := (j + 1) % n
		if reverse {
			sub.addFlatTri(c, ring[jn], ring[j], 0.5, 0.5, 1, 0, 0, 0)
		} else {
			sub.addFlatTri(c, ring[j], ring[jn], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// mdgrAddBox appends an axis-aligned box in local space transformed by xf.
func mdgrAddBox(sub *mdgrSubmesh, xf mdgrXform, center, size mdgrVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	c := center
	p := [8]mdgrVec3{
		xf.applyPoint(mdgrV(c.x-hx, c.y-hy, c.z-hz)), // 0: ---
		xf.applyPoint(mdgrV(c.x+hx, c.y-hy, c.z-hz)), // 1: +--
		xf.applyPoint(mdgrV(c.x+hx, c.y+hy, c.z-hz)), // 2: ++-
		xf.applyPoint(mdgrV(c.x-hx, c.y+hy, c.z-hz)), // 3: -+-
		xf.applyPoint(mdgrV(c.x-hx, c.y-hy, c.z+hz)), // 4: --+
		xf.applyPoint(mdgrV(c.x+hx, c.y-hy, c.z+hz)), // 5: +-+
		xf.applyPoint(mdgrV(c.x+hx, c.y+hy, c.z+hz)), // 6: +++
		xf.applyPoint(mdgrV(c.x-hx, c.y+hy, c.z+hz)), // 7: -++
	}
	// Outward CCW faces.
	sub.addFlatQuad(p[4], p[5], p[6], p[7], 0, 0, 1, 1) // +Z
	sub.addFlatQuad(p[1], p[0], p[3], p[2], 0, 0, 1, 1) // -Z
	sub.addFlatQuad(p[5], p[1], p[2], p[6], 0, 0, 1, 1) // +X
	sub.addFlatQuad(p[0], p[4], p[7], p[3], 0, 0, 1, 1) // -X
	sub.addFlatQuad(p[3], p[7], p[6], p[2], 0, 0, 1, 1) // +Y
	sub.addFlatQuad(p[0], p[1], p[5], p[4], 0, 0, 1, 1) // -Y
}

// mdgrBasisFromAxis builds two orthonormal vectors perpendicular to axis.
func mdgrBasisFromAxis(axis mdgrVec3) (u, v mdgrVec3) {
	ax := mdgrNorm(axis)
	ref := mdgrV(0, 1, 0)
	if math.Abs(mdgrDot(ax, ref)) > 0.92 {
		ref = mdgrV(0, 0, 1)
	}
	u = mdgrNorm(mdgrCross(ref, ax))
	v = mdgrNorm(mdgrCross(ax, u))
	return u, v
}

// mdgrAddCylinder appends a tapered cylinder between p0 and p1 in local space.
func mdgrAddCylinder(sub *mdgrSubmesh, xf mdgrXform, p0, p1 mdgrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mdgrSub(p1, p0)
	if mdgrLen(axis) < 1e-9 || segs < 3 {
		return
	}
	u, v := mdgrBasisFromAxis(axis)
	ring0 := make([]mdgrVec3, segs)
	ring1 := make([]mdgrVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mdgrAdd(mdgrMul(u, ca), mdgrMul(v, sa))
		ring0[i] = mdgrAdd(p0, mdgrMul(dir, r0))
		ring1[i] = mdgrAdd(p1, mdgrMul(dir, r1))
	}
	mdgrAddLoftSmooth(sub, xf, [][]mdgrVec3{ring0, ring1}, cap0, cap1)
}

// mdgrAddTubePath sweeps an elliptical or circular tube along a 3D polyline.
func mdgrAddTubePath(sub *mdgrSubmesh, xf mdgrXform, pts []mdgrVec3, rx, ry []float64, segs int, capStart, capEnd, faceted bool) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	rings := make([][]mdgrVec3, len(pts))
	for i, p := range pts {
		var tangent mdgrVec3
		if i == 0 {
			tangent = mdgrSub(pts[1], pts[0])
		} else if i == len(pts)-1 {
			tangent = mdgrSub(pts[i], pts[i-1])
		} else {
			tangent = mdgrSub(pts[i+1], pts[i-1])
		}
		if mdgrLen(tangent) < 1e-9 {
			tangent = mdgrV(1, 0, 0)
		}
		u, v := mdgrBasisFromAxis(tangent)
		ring := make([]mdgrVec3, segs)
		radX := rx[i]
		radY := ry[i]
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			off := mdgrAdd(mdgrMul(u, math.Cos(ang)*radX), mdgrMul(v, math.Sin(ang)*radY))
			ring[j] = mdgrAdd(p, off)
		}
		rings[i] = ring
	}
	if faceted {
		mdgrAddLoftFaceted(sub, xf, rings, capStart, capEnd)
	} else {
		mdgrAddLoftSmooth(sub, xf, rings, capStart, capEnd)
	}
}

// mdgrAddTorus appends a torus centered at center with hole axis along axis.
func mdgrAddTorus(sub *mdgrSubmesh, xf mdgrXform, center, axis mdgrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v := mdgrBasisFromAxis(axis)
	ax := mdgrNorm(axis)
	rings := make([][]mdgrVec3, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2 * math.Pi * float64(i%majorSegs) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := mdgrAdd(mdgrMul(u, ct), mdgrMul(v, st))
		ringCenter := mdgrAdd(center, mdgrMul(radial, majorR))
		ring := make([]mdgrVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			off := mdgrAdd(mdgrMul(radial, cp*minorR), mdgrMul(ax, sp*minorR))
			ring[j] = mdgrAdd(ringCenter, off)
		}
		rings[i] = ring
	}
	mdgrAddLoftSmooth(sub, xf, rings, false, false)
}

// mdgrAddEllipsoid appends a smooth or faceted ellipsoid/gemstone centered at center.
func mdgrAddEllipsoid(sub *mdgrSubmesh, xf mdgrXform, center mdgrVec3, rx, ry, rz float64, latSegs, lonSegs int, faceted bool) {
	if latSegs < 2 || lonSegs < 3 {
		return
	}
	rings := make([][]mdgrVec3, 0, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		// Clamp polar latitude slightly away from exact pole to keep loft non-degenerate.
		t := float64(i) / float64(latSegs)
		phi := -math.Pi*0.495 + t*math.Pi*0.99
		cp, sp := math.Cos(phi), math.Sin(phi)
		ring := make([]mdgrVec3, lonSegs)
		for j := 0; j < lonSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(lonSegs)
			ring[j] = mdgrV(
				center.x+rx*sp,
				center.y+ry*cp*math.Sin(theta),
				center.z+rz*cp*math.Cos(theta),
			)
		}
		rings = append(rings, ring)
	}
	if faceted {
		mdgrAddLoftFaceted(sub, xf, rings, true, true)
	} else {
		mdgrAddLoftSmooth(sub, xf, rings, true, true)
	}
}

// mdgrDiamondRing creates a 4-vertex diamond blade cross-section at station x.
// Order is CCW looking from +X toward -X: +Z edge, +Y ridge, -Z edge, -Y ridge.
func mdgrDiamondRing(x, centerY, centerZ, halfWidthZ, halfThickY float64) []mdgrVec3 {
	hw := math.Max(halfWidthZ, 0.00035)
	ht := math.Max(halfThickY, 0.00025)
	return []mdgrVec3{
		mdgrV(x, centerY, centerZ+hw),
		mdgrV(x, centerY+ht, centerZ),
		mdgrV(x, centerY, centerZ-hw),
		mdgrV(x, centerY-ht, centerZ),
	}
}

// mdgrHexBladeRing creates a 6-vertex flattened hexagonal/fullered blade cross-section.
func mdgrHexBladeRing(x, centerY, centerZ, halfWidthZ, halfThickY, flatRatio float64) []mdgrVec3 {
	hw := math.Max(halfWidthZ, 0.0004)
	ht := math.Max(halfThickY, 0.00025)
	fw := hw * flatRatio
	return []mdgrVec3{
		mdgrV(x, centerY, centerZ+hw),
		mdgrV(x, centerY+ht, centerZ+fw),
		mdgrV(x, centerY+ht, centerZ-fw),
		mdgrV(x, centerY, centerZ-hw),
		mdgrV(x, centerY-ht, centerZ-fw),
		mdgrV(x, centerY-ht, centerZ+fw),
	}
}

// mdgrSingleEdgeRing creates a 5-vertex single-edged blade cross-section (thick flat spine on +Z, sharp cutting edge on -Z).
func mdgrSingleEdgeRing(x, centerY, spineZ, edgeZ, spineHalfThick, bellyHalfThick float64) []mdgrVec3 {
	if spineZ <= edgeZ+0.0008 {
		spineZ = edgeZ + 0.0008
	}
	st := math.Max(spineHalfThick, 0.0003)
	bt := math.Max(bellyHalfThick, 0.00035)
	midZ := edgeZ + (spineZ-edgeZ)*0.68
	return []mdgrVec3{
		mdgrV(x, centerY-st, spineZ),
		mdgrV(x, centerY+st, spineZ),
		mdgrV(x, centerY+bt, midZ),
		mdgrV(x, centerY, edgeZ),
		mdgrV(x, centerY-bt, midZ),
	}
}

// mdgrAddSpiralWrap adds a coiled leather or cord grip wrap along X from x0 to x1.
func mdgrAddSpiralWrap(sub *mdgrSubmesh, xf mdgrXform, x0, x1, radiusY, radiusZ float64, bands int) {
	if bands < 2 {
		bands = 2
	}
	dx := (x1 - x0) / float64(bands)
	for i := 0; i < bands; i++ {
		bx0 := x0 + float64(i)*dx
		bx1 := bx0 + dx
		mid := (bx0 + bx1) * 0.5
		// Subtle barrel profile along the grip.
		t := (float64(i) + 0.5) / float64(bands)
		swell := 1.0 + 0.09*math.Sin(t*math.Pi)
		ry := radiusY * swell
		rz := radiusZ * swell
		segs := 12
		rA := make([]mdgrVec3, segs)
		rM := make([]mdgrVec3, segs)
		rB := make([]mdgrVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			skew := 0.22 * dx * sa
			rA[j] = mdgrV(bx0+skew, ry*0.92*sa, rz*0.92*ca)
			rM[j] = mdgrV(mid+skew, ry*1.06*sa, rz*1.06*ca)
			rB[j] = mdgrV(bx1+skew, ry*0.92*sa, rz*0.92*ca)
		}
		mdgrAddLoftSmooth(sub, xf, [][]mdgrVec3{rA, rM, rB}, false, false)
	}
}

// mdgrBuildRondel builds a medieval armor-piercing rondel dagger with twin circular disc guards.
func mdgrBuildRondel(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.265 + rng.rangeF(-0.01, 0.015)
	bladeHalfW = 0.0155
	gripLen := 0.112
	discR := 0.027 + rng.rangeF(-0.0015, 0.002)
	pommelR := discR * 0.90

	// Tapered diamond-section armor-piercing blade (+X from 0 to bladeLen).
	steps := 14
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.004 + t*(bladeLen-0.004)
		// Slightly convex stiff taper.
		taper := math.Pow(1.0-t, 0.82)
		hw := bladeHalfW * taper
		ht := 0.0062 * math.Pow(1.0-t, 0.72)
		rings = append(rings, mdgrDiamondRing(x, 0, 0, hw, ht))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, true, true)

	// Short beveled ricasso collar at blade root.
	mdgrAddCylinder(slots.metal, xf, mdgrV(0.002, 0, 0), mdgrV(0.012, 0, 0), 0.011, 0.009, 10, true, true)

	// Fore rondel disc guard (x in [-0.004, +0.004]).
	mdgrAddRondelDisc(slots.metal, xf, 0.0, discR, 0.0085)

	// Leather-wrapped grip (x in [-gripLen, -0.004]).
	mdgrAddCylinder(slots.grip, xf, mdgrV(-gripLen, 0, 0), mdgrV(-0.004, 0, 0), 0.0105, 0.0115, 14, true, true)
	mdgrAddSpiralWrap(slots.grip, xf, -gripLen+0.008, -0.008, 0.0112, 0.0122, 8)

	// Brass ferrule rings at grip ends.
	mdgrAddCylinder(slots.metal, xf, mdgrV(-0.011, 0, 0), mdgrV(-0.004, 0, 0), 0.0128, 0.0138, 14, true, true)
	mdgrAddCylinder(slots.metal, xf, mdgrV(-gripLen, 0, 0), mdgrV(-gripLen+0.008, 0, 0), 0.0132, 0.0122, 14, true, true)

	// Rear rondel pommel disc + domed cap + finial button.
	mdgrAddRondelDisc(slots.metal, xf, -gripLen-0.004, pommelR, 0.008)
	mdgrAddEllipsoid(slots.metal, xf, mdgrV(-gripLen-0.011, 0, 0), 0.007, 0.009, 0.009, 6, 12, false)
	mdgrAddEllipsoid(slots.accent, xf, mdgrV(-gripLen-0.016, 0, 0), 0.0038, 0.0045, 0.0045, 4, 8, true)

	return bladeLen, bladeHalfW
}

func mdgrAddRondelDisc(sub *mdgrSubmesh, xf mdgrXform, cx, radius, thick float64) {
	ht := thick * 0.5
	segs := 20
	// Beveled 4-ring circular disc.
	stations := [][2]float64{
		{cx - ht, radius * 0.86},
		{cx - ht*0.55, radius},
		{cx + ht*0.55, radius},
		{cx + ht, radius * 0.86},
	}
	rings := make([][]mdgrVec3, len(stations))
	for i, st := range stations {
		ring := make([]mdgrVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ring[j] = mdgrV(st[0], st[1]*math.Sin(ang), st[1]*math.Cos(ang))
		}
		rings[i] = ring
	}
	mdgrAddLoftSmooth(sub, xf, rings, true, true)
}

// mdgrBuildStiletto builds a slender Renaissance thrusting stiletto with downturned S-quillon crossguard.
func mdgrBuildStiletto(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.255 + rng.rangeF(-0.01, 0.012)
	bladeHalfW = 0.0085
	gripLen := 0.105

	// Reinforced square ricasso.
	mdgrAddBox(slots.blade, xf, mdgrV(0.014, 0, 0), mdgrV(0.024, 0.0075, 0.011))

	// Slender needle-like thrusting diamond blade.
	steps := 14
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.024 + t*(bladeLen-0.024)
		taper := math.Pow(1.0-t, 0.90)
		hw := bladeHalfW * taper
		ht := 0.0052 * math.Pow(1.0-t, 0.85)
		rings = append(rings, mdgrDiamondRing(x, 0, 0, hw, ht))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, true, true)

	// Central crossguard ecusson block.
	mdgrAddBox(slots.metal, xf, mdgrV(0, 0, 0), mdgrV(0.013, 0.013, 0.022))

	// Downturned S-quillon crossguard arms sweeping symmetrically in +Z and -Z.
	for _, sign := range []float64{-1, 1} {
		qPts := make([]mdgrVec3, 9)
		qRad := make([]float64, 9)
		for i := 0; i < 9; i++ {
			t := float64(i) / 8.0
			z := sign * (0.008 + t*0.044)
			// Graceful S-curve forward toward blade on one side, swept back on the other.
			x := sign*0.018*math.Sin(t*math.Pi*1.05) + 0.008*t*t
			y := -0.006 * math.Sin(t*math.Pi*0.8)
			qPts[i] = mdgrV(x, y, z)
			qRad[i] = 0.0046*(1.0-0.42*t) + 0.0012*math.Sin(t*math.Pi)
		}
		mdgrAddTubePath(slots.metal, xf, qPts, qRad, qRad, 10, true, true, false)
		// Spherical finial ball at quillon tip.
		tip := qPts[len(qPts)-1]
		mdgrAddEllipsoid(slots.metal, xf, tip, 0.0055, 0.0055, 0.0055, 6, 10, false)
	}

	// Slender spiraled grip.
	mdgrAddCylinder(slots.grip, xf, mdgrV(-gripLen, 0, 0), mdgrV(-0.006, 0, 0), 0.0085, 0.0095, 14, true, true)
	mdgrAddSpiralWrap(slots.grip, xf, -gripLen+0.010, -0.010, 0.0092, 0.0098, 10)
	mdgrAddCylinder(slots.metal, xf, mdgrV(-0.012, 0, 0), mdgrV(-0.006, 0, 0), 0.0105, 0.0115, 12, true, true)
	mdgrAddCylinder(slots.metal, xf, mdgrV(-gripLen, 0, 0), mdgrV(-gripLen+0.009, 0, 0), 0.0108, 0.0098, 12, true, true)

	// Faceted octahedral/urn pommel + finial spike.
	mdgrAddEllipsoid(slots.metal, xf, mdgrV(-gripLen-0.013, 0, 0), 0.014, 0.0125, 0.0125, 4, 8, true)
	mdgrAddCylinder(slots.metal, xf, mdgrV(-gripLen-0.025, 0, 0), mdgrV(-gripLen-0.034, 0, 0), 0.0042, 0.0008, 8, true, true)

	return bladeLen, bladeHalfW
}

// mdgrBuildKris builds a wavy flame-bladed ceremonial/assassin kris dagger with sculpted curved hilt.
func mdgrBuildKris(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.295 + rng.rangeF(-0.012, 0.015)
	bladeHalfW = 0.0195
	// Traditional kris has an odd number of waves (luk), 7 or 9.
	waves := 7.0
	if rng.float64() > 0.5 {
		waves = 9.0
	}
	waveAmp := 0.0135

	// Asymmetric widened base (ganja) with ornamental spurs.
	ganjaPts := [][]mdgrVec3{
		mdgrHexBladeRing(0.0, 0, 0.004, 0.031, 0.0052, 0.45),
		mdgrHexBladeRing(0.014, 0, 0.002, 0.026, 0.0048, 0.40),
		mdgrHexBladeRing(0.028, 0, 0.0, 0.019, 0.0044, 0.35),
	}
	mdgrAddLoftFaceted(slots.blade, xf, ganjaPts, true, false)

	// Flame-wavy undulating double-edged blade.
	steps := 36
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.026 + t*(bladeLen-0.026)
		// Sinusoidal envelope decays smoothly at base and tip.
		env := math.Sin(t * math.Pi)
		cz := waveAmp * math.Pow(env, 0.65) * math.Sin(t*waves*math.Pi)
		taper := math.Pow(1.0-t, 0.72)
		hw := bladeHalfW * taper
		ht := 0.0046 * math.Pow(1.0-t, 0.68)
		rings = append(rings, mdgrDiamondRing(x, 0, cz, hw, ht))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, false, true)

	// Ornate stacked brass collar (mendak).
	mdgrAddCylinder(slots.metal, xf, mdgrV(-0.010, 0, 0), mdgrV(0.002, 0, 0), 0.012, 0.0155, 16, true, true)
	mdgrAddTorus(slots.metal, xf, mdgrV(-0.005, 0, 0), mdgrV(1, 0, 0), 0.0145, 0.0028, 16, 8)
	mdgrAddTorus(slots.accent, xf, mdgrV(-0.009, 0, 0), mdgrV(1, 0, 0), 0.0128, 0.0018, 14, 6)

	// Sculpted pistol-grip curved hardwood hilt (ukiran).
	hiltN := 11
	hPts := make([]mdgrVec3, hiltN)
	hRx := make([]float64, hiltN)
	hRy := make([]float64, hiltN)
	for i := 0; i < hiltN; i++ {
		t := float64(i) / float64(hiltN-1)
		// Curves smoothly toward -Z like a traditional pistol-grip kris handle.
		x := -0.010 - 0.095*t - 0.010*math.Sin(t*math.Pi)
		z := -0.042 * math.Pow(t, 1.65)
		y := 0.002 * math.Sin(t*math.Pi)
		hPts[i] = mdgrV(x, y, z)
		swell := 0.0115 + 0.0045*math.Sin(t*math.Pi*0.85) + 0.0035*t
		hRx[i] = swell * 0.85
		hRy[i] = swell * 1.05
	}
	mdgrAddTubePath(slots.grip, xf, hPts, hRx, hRy, 14, true, true, false)

	// Carved brass pommel cap on hilt butt.
	endPt := hPts[len(hPts)-1]
	mdgrAddEllipsoid(slots.metal, xf, endPt, 0.011, 0.012, 0.014, 6, 12, false)

	return bladeLen, bladeHalfW + waveAmp
}

// mdgrBuildKukri builds an inward-curving Nepalese kukri blade with cho notch and riveted hardwood handle.
func mdgrBuildKukri(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.285 + rng.rangeF(-0.01, 0.012)
	bladeHalfW = 0.032
	gripLen := 0.125

	// Kukri blade profile: spine (+Z) curves forward/inward toward -Z, belly (-Z) swells wide then sweeps to tip.
	steps := 28
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.006 + t*(bladeLen-0.006)
		// Forward knee bend around t=0.35.
		spineZ := 0.015 + 0.012*math.Sin(t*math.Pi*0.85) - 0.036*math.Pow(t, 1.55)
		// Belly width expands past the knee (t in 0.45..0.75), then sweeps smoothly to the tip.
		width := 0.025 + 0.026*math.Sin(math.Pow(t, 0.85)*math.Pi*0.92)
		if t > 0.82 {
			u := (t - 0.82) / 0.18
			width *= (1.0 - u*0.96)
		}
		edgeZ := spineZ - width
		// Semicircular cho (Kaudi) notch cut into the cutting edge near the bolster (t in 0.06..0.15).
		if t >= 0.06 && t <= 0.15 {
			nt := (t - 0.06) / 0.09
			notchDepth := 0.010 * math.Sin(nt*math.Pi)
			edgeZ += notchDepth
		}
		spineHalfT := 0.0046 * (1.0 - 0.70*t)
		bellyHalfT := 0.0052 * (1.0 - 0.72*t)
		rings = append(rings, mdgrSingleEdgeRing(x, 0, spineZ, edgeZ, spineHalfT, bellyHalfT))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, true, true)

	// Brass bolster collar at blade heel.
	mdgrAddCylinder(slots.metal, xf, mdgrV(-0.014, 0, 0.003), mdgrV(0.008, 0, 0.003), 0.0135, 0.0145, 14, true, true)

	// Flared riveted hardwood handle curving slightly downward toward -Z.
	hN := 11
	hPts := make([]mdgrVec3, hN)
	hRx := make([]float64, hN)
	hRy := make([]float64, hN)
	for i := 0; i < hN; i++ {
		t := float64(i) / float64(hN-1)
		x := -0.012 - t*gripLen
		z := 0.003 - 0.014*t*t
		hPts[i] = mdgrV(x, 0, z)
		// Characteristic kukri central ring ridge and flared butt.
		centerRidge := 0.0032 * math.Exp(-math.Pow((t-0.48)/0.10, 2))
		buttFlare := 0.0065 * math.Pow(t, 2.2)
		hRx[i] = 0.011 + centerRidge*0.7 + buttFlare*0.5
		hRy[i] = 0.014 + centerRidge + buttFlare
	}
	mdgrAddTubePath(slots.grip, xf, hPts, hRx, hRy, 14, true, true, false)

	// Three transverse brass rivet pins visible on both +Y and -Y sides of the handle.
	for _, rt := range []float64{0.22, 0.50, 0.78} {
		rx := -0.012 - rt*gripLen
		rz := 0.003 - 0.014*rt*rt
		mdgrAddCylinder(slots.metal, xf, mdgrV(rx, -0.0135, rz), mdgrV(rx, 0.0135, rz), 0.0026, 0.0026, 10, true, true)
	}

	// Brass buttcap plate + lanyard boss.
	buttPt := hPts[len(hPts)-1]
	mdgrAddEllipsoid(slots.metal, xf, mdgrV(buttPt.x-0.004, 0, buttPt.z), 0.006, 0.014, 0.019, 6, 12, false)
	mdgrAddEllipsoid(slots.metal, xf, mdgrV(buttPt.x-0.010, 0, buttPt.z), 0.004, 0.0045, 0.0045, 4, 8, false)

	return bladeLen, bladeHalfW
}

// mdgrBuildKunai builds a shinobi leaf-bladed throwing kunai with cord-wrapped shaft and ring pommel.
func mdgrBuildKunai(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.145 + rng.rangeF(-0.006, 0.008)
	bladeHalfW = 0.0235
	gripLen := 0.088

	// Broad leaf-shaped diamond-section throwing blade.
	steps := 14
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.008 + t*(bladeLen-0.008)
		var widthFactor float64
		if t < 0.28 {
			// Rapid flare from neck to leaf shoulder.
			u := t / 0.28
			widthFactor = 0.22 + 0.78*math.Sin(u*math.Pi*0.5)
		} else {
			// Clean taper from shoulder to needle tip.
			u := (t - 0.28) / 0.72
			widthFactor = math.Pow(1.0-u, 0.88)
		}
		hw := bladeHalfW * widthFactor
		ht := 0.0056 * (0.35 + 0.65*widthFactor)
		rings = append(rings, mdgrDiamondRing(x, 0, 0, hw, ht))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, true, true)

	// Forged narrow neck & shaft core.
	mdgrAddCylinder(slots.metal, xf, mdgrV(-gripLen, 0, 0), mdgrV(0.010, 0, 0), 0.0062, 0.0068, 12, true, true)
	// Small forged shoulder collar.
	mdgrAddCylinder(slots.metal, xf, mdgrV(-0.002, 0, 0), mdgrV(0.008, 0, 0), 0.0085, 0.0072, 12, true, true)

	// Cord-wrapped grip along shaft.
	mdgrAddSpiralWrap(slots.grip, xf, -gripLen+0.012, -0.008, 0.0082, 0.0086, 7)

	// Forged circular ring pommel lying in the X-Z plane (hole axis along Y).
	ringCenter := mdgrV(-gripLen-0.016, 0, 0)
	mdgrAddTorus(slots.metal, xf, ringCenter, mdgrV(0, 1, 0), 0.0155, 0.0036, 18, 10)

	return bladeLen, bladeHalfW
}

// mdgrBuildRitual builds an ornate dark-fantasy sacrificial/arcane dagger with glowing rune fuller,
// horned crossguard, and gemmed pommel.
func mdgrBuildRitual(slots *mdgrMatSlots, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	bladeLen = 0.288 + rng.rangeF(-0.01, 0.014)
	bladeHalfW = 0.022
	gripLen := 0.112

	// Broad double-edged occult blade with stepped ricasso barbs and gentle leaf swell.
	steps := 20
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := 0.006 + t*(bladeLen-0.006)
		var wf float64
		switch {
		case t < 0.14:
			// Narrowed notched ricasso.
			wf = 0.62
		case t < 0.22:
			// Flared ritual wing barb.
			u := (t - 0.14) / 0.08
			wf = 0.62 + 0.48*math.Sin(u*math.Pi*0.5)
		default:
			// Sweeping curved taper to sharp point.
			u := (t - 0.22) / 0.78
			wf = 1.10 * math.Pow(1.0-u, 0.85)
		}
		hw := bladeHalfW * wf
		ht := 0.0055 * (0.30 + 0.70*math.Pow(1.0-t, 0.65))
		rings = append(rings, mdgrHexBladeRing(x, 0, 0, hw, ht, 0.32))
	}
	mdgrAddLoftFaceted(slots.blade, xf, rings, true, true)

	// Glowing rune fuller strip and inlaid rune diamonds along both +Y and -Y faces of the blade.
	runeStart := 0.032
	runeEnd := bladeLen * 0.74
	for _, ySign := range []float64{-1, 1} {
		// Thin glowing fuller channel bar.
		mdgrAddBox(slots.accent, xf,
			mdgrV((runeStart+runeEnd)*0.5, ySign*0.0046, 0),
			mdgrV(runeEnd-runeStart, 0.0018, 0.0038),
		)
		// Discrete glowing rune nodes along the fuller.
		runeCount := 5
		for r := 0; r < runeCount; r++ {
			rt := (float64(r) + 0.5) / float64(runeCount)
			rx := runeStart + rt*(runeEnd-runeStart)
			sz := 0.0065 * (1.0 - 0.35*rt)
			mdgrAddEllipsoid(slots.accent, xf, mdgrV(rx, ySign*0.0052, 0), sz*1.3, 0.0018, sz, 3, 4, true)
		}
	}

	// Sweeping horned/crescent crossguard with occult forward horns.
	mdgrAddBox(slots.metal, xf, mdgrV(0, 0, 0), mdgrV(0.016, 0.015, 0.026))
	// Central glowing inset sigil gem on guard faces.
	for _, ySign := range []float64{-1, 1} {
		mdgrAddEllipsoid(slots.accent, xf, mdgrV(0, ySign*0.0085, 0), 0.0065, 0.0028, 0.0065, 3, 6, true)
	}
	for _, sign := range []float64{-1, 1} {
		hPts := make([]mdgrVec3, 10)
		hRad := make([]float64, 10)
		for i := 0; i < 10; i++ {
			t := float64(i) / 9.0
			z := sign * (0.010 + t*0.056)
			// Sweeps forward toward the blade like ritual bull/crescent horns.
			x := -0.006*math.Sin(t*math.Pi*0.5) + 0.046*math.Pow(t, 1.55)
			y := 0.003 * math.Sin(t*math.Pi)
			hPts[i] = mdgrV(x, y, z)
			hRad[i] = 0.0058 * (1.0 - 0.78*t)
		}
		mdgrAddTubePath(slots.metal, xf, hPts, hRad, hRad, 10, true, true, false)
	}

	// Ribbed/twisted occult grip with metallic bands.
	mdgrAddCylinder(slots.grip, xf, mdgrV(-gripLen, 0, 0), mdgrV(-0.007, 0, 0), 0.0098, 0.0112, 14, true, true)
	mdgrAddSpiralWrap(slots.grip, xf, -gripLen+0.012, -0.012, 0.0108, 0.0118, 7)
	for _, bx := range []float64{-0.012, -gripLen * 0.5, -gripLen + 0.010} {
		mdgrAddTorus(slots.metal, xf, mdgrV(bx, 0, 0), mdgrV(1, 0, 0), 0.0118, 0.0024, 14, 8)
	}

	// Gemmed pommel: faceted glowing arcane crystal cradled by 4 curved metal claws.
	gemCenter := mdgrV(-gripLen-0.020, 0, 0)
	mdgrAddEllipsoid(slots.accent, xf, gemCenter, 0.017, 0.012, 0.013, 4, 8, true)
	for c := 0; c < 4; c++ {
		ang := math.Pi*0.25 + float64(c)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		cPts := []mdgrVec3{
			mdgrV(-gripLen-0.002, 0.009*sa, 0.009*ca),
			mdgrV(-gripLen-0.015, 0.015*sa, 0.015*ca),
			mdgrV(-gripLen-0.030, 0.011*sa, 0.011*ca),
			mdgrV(-gripLen-0.037, 0.004*sa, 0.004*ca),
		}
		cRad := []float64{0.0032, 0.0028, 0.0022, 0.0010}
		mdgrAddTubePath(slots.metal, xf, cPts, cRad, cRad, 8, true, true, false)
	}

	return bladeLen, bladeHalfW
}

// mdgrBuildDagger dispatches to the requested preset builder and returns its blade length and half-width.
func mdgrBuildDagger(slots *mdgrMatSlots, preset string, xf mdgrXform, rng *mdgrRNG) (bladeLen, bladeHalfW float64) {
	switch preset {
	case "rondel":
		return mdgrBuildRondel(slots, xf, rng)
	case "stiletto":
		return mdgrBuildStiletto(slots, xf, rng)
	case "kris":
		return mdgrBuildKris(slots, xf, rng)
	case "kukri":
		return mdgrBuildKukri(slots, xf, rng)
	case "kunai":
		return mdgrBuildKunai(slots, xf, rng)
	case "ritual":
		return mdgrBuildRitual(slots, xf, rng)
	default:
		return mdgrBuildRondel(slots, xf, rng)
	}
}

// mdgrBuildSheath builds a fitted leather scabbard with metal locket, suspension ring, and chape tip.
func mdgrBuildSheath(slots *mdgrMatSlots, preset string, xf mdgrXform, bladeLen, bladeHalfW float64) {
	sheathLen := bladeLen + 0.018
	baseHW := math.Max(bladeHalfW+0.005, 0.015)
	baseHT := 0.0095

	// Main leather scabbard body lofted with elliptical cross-section.
	steps := 14
	segs := 14
	rings := make([][]mdgrVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := t * (sheathLen - 0.042)
		var cz float64
		if preset == "kukri" {
			cz = 0.004 - 0.024*math.Pow(t, 1.55)
		}
		taper := 1.0 - 0.45*math.Pow(t, 1.15)
		hw := baseHW * taper
		ht := baseHT * (1.0 - 0.30*t)
		ring := make([]mdgrVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ring[j] = mdgrV(x, ht*math.Sin(ang), cz+hw*math.Cos(ang))
		}
		rings = append(rings, ring)
	}
	mdgrAddLoftSmooth(slots.scabbard, xf, rings, true, true)

	// Metal locket collar at scabbard throat (x in [0, 0.032]).
	locketRings := make([][]mdgrVec3, 3)
	for i, lx := range []float64{-0.002, 0.014, 0.030} {
		hw := baseHW * 1.08
		ht := baseHT * 1.10
		ring := make([]mdgrVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ring[j] = mdgrV(lx, ht*math.Sin(ang), hw*math.Cos(ang))
		}
		locketRings[i] = ring
	}
	mdgrAddLoftSmooth(slots.metal, xf, locketRings, true, true)

	// Belt suspension ring attached to locket side.
	mdgrAddTorus(slots.metal, xf, mdgrV(0.016, 0, baseHW+0.010), mdgrV(0, 1, 0), 0.0085, 0.0020, 14, 8)

	// Tapered metal chape tip at scabbard point + finial ball.
	chapeStart := sheathLen - 0.045
	chapeRings := make([][]mdgrVec3, 5)
	for i := 0; i < 5; i++ {
		u := float64(i) / 4.0
		x := chapeStart + u*(sheathLen-chapeStart)
		var cz float64
		if preset == "kukri" {
			t := x / sheathLen
			cz = 0.004 - 0.024*math.Pow(t, 1.55)
		}
		hw := baseHW * 0.58 * (1.0 - 0.78*u)
		ht := baseHT * 0.74 * (1.0 - 0.65*u)
		ring := make([]mdgrVec3, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ring[j] = mdgrV(x, ht*math.Sin(ang), cz+hw*math.Cos(ang))
		}
		chapeRings[i] = ring
	}
	mdgrAddLoftSmooth(slots.metal, xf, chapeRings, true, true)
	tipZ := 0.0
	if preset == "kukri" {
		tipZ = 0.004 - 0.024
	}
	mdgrAddEllipsoid(slots.metal, xf, mdgrV(sheathLen+0.004, 0, tipZ), 0.0055, 0.0055, 0.0055, 6, 10, false)
}

// mdgrBuildStand builds a tabletop wooden and metal display stand supporting one or more daggers.
func mdgrBuildStand(slots *mdgrMatSlots, bladeLen float64, count int, cradleY float64) {
	spanX := math.Max(bladeLen*0.58, 0.14)
	baseLenX := spanX + 0.09
	baseDepthZ := 0.085 + float64(count-1)*0.055
	centerX := bladeLen*0.24 - 0.03

	// Stepped hardwood plinth base.
	mdgrAddBox(slots.grip, mdgrXform{}, mdgrV(centerX, 0.008, 0), mdgrV(baseLenX, 0.016, baseDepthZ))
	mdgrAddBox(slots.grip, mdgrXform{}, mdgrV(centerX, 0.019, 0), mdgrV(baseLenX-0.016, 0.008, baseDepthZ-0.014))

	// Decorative brass corner trim strips on plinth.
	mdgrAddBox(slots.metal, mdgrXform{}, mdgrV(centerX, 0.0165, baseDepthZ*0.5-0.004), mdgrV(baseLenX-0.010, 0.003, 0.004))
	mdgrAddBox(slots.metal, mdgrXform{}, mdgrV(centerX, 0.0165, -baseDepthZ*0.5+0.004), mdgrV(baseLenX-0.010, 0.003, 0.004))

	// Front and rear upright cradle pillars for each dagger slot.
	frontX := bladeLen * 0.36
	rearX := -0.055
	for idx := 0; idx < count; idx++ {
		zOff := (float64(idx) - float64(count-1)*0.5) * 0.052
		for _, px := range []float64{rearX, frontX} {
			// Vertical turned pillar from plinth top (0.022) up to cradle fork base.
			forkY := cradleY - 0.012
			mdgrAddCylinder(slots.grip, mdgrXform{}, mdgrV(px, 0.022, zOff), mdgrV(px, forkY, zOff), 0.0085, 0.0068, 12, true, true)
			mdgrAddTorus(slots.metal, mdgrXform{}, mdgrV(px, 0.026, zOff), mdgrV(0, 1, 0), 0.0095, 0.0022, 12, 8)

			// U-shaped metal cradle fork opening upward in +Y.
			uPts := []mdgrVec3{
				mdgrV(px, forkY+0.014, zOff-0.016),
				mdgrV(px, forkY+0.003, zOff-0.012),
				mdgrV(px, forkY, zOff),
				mdgrV(px, forkY+0.003, zOff+0.012),
				mdgrV(px, forkY+0.014, zOff+0.016),
			}
			uRad := []float64{0.0032, 0.0036, 0.0042, 0.0036, 0.0032}
			mdgrAddTubePath(slots.metal, mdgrXform{}, uPts, uRad, uRad, 8, true, true, false)

			// Leather/felt rest pad inside the cradle seat.
			mdgrAddBox(slots.scabbard, mdgrXform{}, mdgrV(px, forkY+0.0035, zOff), mdgrV(0.011, 0.0035, 0.016))
		}
	}
}

// mdgrMaterialPalette returns the 5 PBR materials for the requested finish and preset.
func mdgrMaterialPalette(finish, preset string) [5]scenemodel.Material {
	type matSpec struct {
		bladeColor    [3]float32
		bladeMetal    float32
		bladeRough    float32
		metalColor    [3]float32
		metalMetal    float32
		metalRough    float32
		gripColor     [3]float32
		gripRough     float32
		scabbardColor [3]float32
		scabbardRough float32
		accentColor   [3]float32
		accentEmit    float32
	}

	var sp matSpec
	switch finish {
	case "obsidian":
		sp = matSpec{
			bladeColor: [3]float32{0.11, 0.09, 0.14}, bladeMetal: 0.15, bladeRough: 0.10,
			metalColor: [3]float32{0.18, 0.19, 0.22}, metalMetal: 0.82, metalRough: 0.40,
			gripColor: [3]float32{0.14, 0.13, 0.15}, gripRough: 0.82,
			scabbardColor: [3]float32{0.12, 0.11, 0.14}, scabbardRough: 0.80,
			accentColor: [3]float32{1.0, 0.35, 0.12}, accentEmit: 1.4,
		}
	case "silver":
		sp = matSpec{
			bladeColor: [3]float32{0.89, 0.90, 0.93}, bladeMetal: 0.96, bladeRough: 0.15,
			metalColor: [3]float32{0.75, 0.78, 0.82}, metalMetal: 0.90, metalRough: 0.24,
			gripColor: [3]float32{0.14, 0.17, 0.23}, gripRough: 0.72,
			scabbardColor: [3]float32{0.16, 0.14, 0.17}, scabbardRough: 0.75,
			accentColor: [3]float32{0.30, 0.79, 1.0}, accentEmit: 0.6,
		}
	case "gilded":
		sp = matSpec{
			bladeColor: [3]float32{0.84, 0.81, 0.75}, bladeMetal: 0.92, bladeRough: 0.20,
			metalColor: [3]float32{0.88, 0.71, 0.28}, metalMetal: 0.94, metalRough: 0.20,
			gripColor: [3]float32{0.36, 0.11, 0.14}, gripRough: 0.70,
			scabbardColor: [3]float32{0.30, 0.11, 0.12}, scabbardRough: 0.72,
			accentColor: [3]float32{0.16, 0.85, 0.47}, accentEmit: 0.4,
		}
	case "arcane":
		sp = matSpec{
			bladeColor: [3]float32{0.23, 0.20, 0.33}, bladeMetal: 0.88, bladeRough: 0.22,
			metalColor: [3]float32{0.49, 0.45, 0.60}, metalMetal: 0.86, metalRough: 0.28,
			gripColor: [3]float32{0.14, 0.11, 0.22}, gripRough: 0.74,
			scabbardColor: [3]float32{0.12, 0.10, 0.19}, scabbardRough: 0.76,
			accentColor: [3]float32{0.61, 0.36, 1.0}, accentEmit: 2.0,
		}
	default: // steel
		sp = matSpec{
			bladeColor: [3]float32{0.78, 0.82, 0.85}, bladeMetal: 0.92, bladeRough: 0.22,
			metalColor: [3]float32{0.72, 0.58, 0.28}, metalMetal: 0.85, metalRough: 0.32,
			gripColor: [3]float32{0.29, 0.20, 0.13}, gripRough: 0.78,
			scabbardColor: [3]float32{0.24, 0.16, 0.10}, scabbardRough: 0.80,
			accentColor: [3]float32{0.78, 0.14, 0.23}, accentEmit: 0.2,
		}
	}

	// Ritual daggers always boost emissive glow on their rune fuller and pommel gem.
	if preset == "ritual" && sp.accentEmit < 1.5 {
		sp.accentEmit = 1.6
	}

	return [5]scenemodel.Material{
		{
			Name:        "dagger_blade",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: sp.bladeColor[0], Y: sp.bladeColor[1], Z: sp.bladeColor[2], W: 1.0},
			Metallic:    sp.bladeMetal,
			Roughness:   sp.bladeRough,
		},
		{
			Name:      "dagger_metal",
			BaseColor: math3d.Vec4{X: sp.metalColor[0], Y: sp.metalColor[1], Z: sp.metalColor[2], W: 1.0},
			Metallic:  sp.metalMetal,
			Roughness: sp.metalRough,
		},
		{
			Name:        "dagger_grip",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: sp.gripColor[0], Y: sp.gripColor[1], Z: sp.gripColor[2], W: 1.0},
			Metallic:    0.0,
			Roughness:   sp.gripRough,
		},
		{
			Name:      "dagger_scabbard",
			BaseColor: math3d.Vec4{X: sp.scabbardColor[0], Y: sp.scabbardColor[1], Z: sp.scabbardColor[2], W: 1.0},
			Metallic:  0.0,
			Roughness: sp.scabbardRough,
		},
		{
			Name:      "dagger_accent",
			BaseColor: math3d.Vec4{X: sp.accentColor[0], Y: sp.accentColor[1], Z: sp.accentColor[2], W: 1.0},
			Emissive: math3d.Vec3{
				X: sp.accentColor[0] * sp.accentEmit,
				Y: sp.accentColor[1] * sp.accentEmit,
				Z: sp.accentColor[2] * sp.accentEmit,
			},
			Metallic:  0.10,
			Roughness: 0.16,
		},
	}
}

// mdgrBuildScene constructs the full procedural dagger scene, applies scale, and grounds on y=0.
func mdgrBuildScene(opts mdgrOptions) (*scenemodel.Built, mdgrReport, error) {
	rng := mdgrNewRNG(opts.Seed)
	slots := mdgrNewMatSlots()

	cradleY := 0.085
	var bladeLen, bladeHalfW float64

	if opts.Stand {
		// On a stand, daggers rest side-by-side horizontally inside elevated cradles.
		for idx := 0; idx < opts.Count; idx++ {
			zOff := (float64(idx) - float64(opts.Count-1)*0.5) * 0.052
			xf := mdgrXform{pos: mdgrV(0, cradleY, zOff)}
			bl, bw := mdgrBuildDagger(slots, opts.Preset, xf, rng)
			if idx == 0 {
				bladeLen, bladeHalfW = bl, bw
			}
		}
		mdgrBuildStand(slots, bladeLen, opts.Count, cradleY)
	} else {
		// Resting flat on tabletop y=0; count > 1 fans daggers cleanly without overlap.
		for idx := 0; idx < opts.Count; idx++ {
			var xf mdgrXform
			if opts.Count > 1 {
				offset := float64(idx) - float64(opts.Count-1)*0.5
				spacing := 0.068
				if opts.Preset == "kunai" {
					spacing = 0.055
				}
				xf = mdgrXform{
					pos:  mdgrV(math.Abs(offset)*-0.012, 0, offset*spacing),
					rotY: offset * 0.24,
				}
			}
			bl, bw := mdgrBuildDagger(slots, opts.Preset, xf, rng)
			if idx == 0 {
				bladeLen, bladeHalfW = bl, bw
			}
		}
	}

	if opts.Sheath {
		// Place fitted scabbard cleanly beside the dagger(s) or stand on y=0.
		sheathZ := bladeHalfW + 0.065
		if opts.Count > 1 {
			sheathZ += float64(opts.Count-1) * 0.040
		}
		if opts.Stand {
			sheathZ += 0.045
		}
		sheathY := 0.011
		if opts.Stand {
			sheathY = 0.011
		}
		mdgrBuildSheath(slots, opts.Preset, mdgrXform{pos: mdgrV(0, sheathY, sheathZ)}, bladeLen, bladeHalfW)
	}

	// Apply uniform scale and ground cleanly on y=0.
	scaleF := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range slots.all() {
		for i := range sub.positions {
			sub.positions[i].X *= scaleF
			sub.positions[i].Y *= scaleF
			sub.positions[i].Z *= scaleF
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && !math.IsNaN(float64(minY)) {
		for _, sub := range slots.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	palette := mdgrMaterialPalette(opts.Finish, opts.Preset)
	subs := slots.all()
	parts := make([]scenemodel.Part, 0, len(subs))
	matNames := make([]string, 0, len(subs))
	for i, sub := range subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   palette[i],
		})
		matNames = append(matNames, palette[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dagger")
	if err := root.AddChild(node); err != nil {
		return nil, mdgrReport{}, fmt.Errorf("gen mesh dagger: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dagger": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dagger",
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

	rep := mdgrReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Count:     opts.Count,
		Sheath:    opts.Sheath,
		Stand:     opts.Stand,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdgrCleanVec3(bMin),
		BoundsMax: mdgrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdgrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

// mdgrWriteGLB generates the procedural dagger GLB and writes it atomically to outPath.
func mdgrWriteGLB(outPath string, opts mdgrOptions) (mdgrReport, error) {
	built, rep, err := mdgrBuildScene(opts)
	if err != nil {
		return mdgrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdgrReport{}, fmt.Errorf("gen mesh dagger: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdgrReport{}, fmt.Errorf("gen mesh dagger: mkdir: %w", err)
	}
	if err := mdgrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdgrReport{}, fmt.Errorf("gen mesh dagger: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdgrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdagger-*.tmp")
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
