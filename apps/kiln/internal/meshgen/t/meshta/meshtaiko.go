package meshta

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtkoPresetOdaiko   = "odaiko"
	mtkoPresetNagado   = "nagado"
	mtkoPresetShime    = "shime"
	mtkoPresetWar      = "war"
	mtkoPresetEnsemble = "ensemble"
	mtkoPresetFestival = "festival"

	mtkoFinishKeyaki   = "keyaki"
	mtkoFinishCrimson  = "crimson"
	mtkoFinishBlack    = "black"
	mtkoFinishAged     = "aged"
	mtkoFinishFestival = "festival"

	mtkoDefaultPreset = mtkoPresetOdaiko
	mtkoDefaultFinish = mtkoFinishKeyaki
	mtkoDefaultScale  = 1.0
	mtkoDefaultSticks = true
	mtkoDefaultStuds  = 24
	mtkoDefaultSeed   = int64(1)

	mtkoMinStuds = 16
	mtkoMaxStuds = 40
	mtkoMinScale = 0.1
	mtkoMaxScale = 10.0
)

var MeshtaikoCommand = &clikit.Command{
	Name:    "meshtaiko",
	Summary: "Generate procedural Japanese Taiko drum GLBs (odaiko, nagado, shime, war, ensemble, festival)",
	Define:  mtkoDefine,
}

type mtkoOptions struct {
	Preset string
	Finish string
	Scale  float64
	Sticks bool
	Studs  int
	Seed   int64
}

type mtkoReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Sticks    bool       `json:"sticks"`
	Studs     int        `json:"studs"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtkoResult struct {
	clikit.Result
	mtkoReport
}

func mtkoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		sticks  bool
		studs   int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtkoDefaultPreset, "taiko drum `style`: odaiko, nagado, shime, war, ensemble, or festival")
	fs.Float64Var(&scale, "scale", mtkoDefaultScale, "uniform `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&sticks, "sticks", mtkoDefaultSticks, "include paired wooden bachi drumsticks")
	fs.IntVar(&studs, "studs", mtkoDefaultStuds, "brass rim `studs` count per row (16..40)")
	fs.StringVar(&finish, "finish", mtkoDefaultFinish, "barrel wood `finish`: keyaki, crimson, black, aged, or festival")
	fs.Int64Var(&seed, "seed", mtkoDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh taiko takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh taiko needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mtkoValidPreset(preset) {
			return clikit.Usagef("-style must be odaiko, nagado, shime, war, ensemble, or festival, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mtkoValidFinish(finish) {
			return clikit.Usagef("-finish must be keyaki, crimson, black, aged, or festival, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mtkoMinScale || scale > mtkoMaxScale {
			return clikit.Usagef("-scale must be finite in [%.1f, %.1f], got %v", mtkoMinScale, mtkoMaxScale, scale)
		}
		if studs < mtkoMinStuds || studs > mtkoMaxStuds {
			return clikit.Usagef("-studs must be in [%d, %d], got %d", mtkoMinStuds, mtkoMaxStuds, studs)
		}

		opts := mtkoOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Sticks: sticks,
			Studs:  studs,
			Seed:   seed,
		}

		rep, err := mtkoWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtkoResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtaiko"},
			mtkoReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, sticks=%t, studs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Sticks, rep.Studs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtkoValidPreset(p string) bool {
	switch p {
	case mtkoPresetOdaiko, mtkoPresetNagado, mtkoPresetShime, mtkoPresetWar, mtkoPresetEnsemble, mtkoPresetFestival:
		return true
	default:
		return false
	}
}

func mtkoValidFinish(f string) bool {
	switch f {
	case mtkoFinishKeyaki, mtkoFinishCrimson, mtkoFinishBlack, mtkoFinishAged, mtkoFinishFestival:
		return true
	default:
		return false
	}
}

// mtkoRNG is a deterministic splitmix64 PRNG.
type mtkoRNG struct {
	state uint64
}

func mtkoNewRNG(seed int64) *mtkoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mtkoRNG{state: s}
}

func (r *mtkoRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtkoRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtkoRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mtkoVec3 is a 64-bit 3D vector for geometry construction.
type mtkoVec3 struct {
	x, y, z float64
}

func mtkoAdd(a, b mtkoVec3) mtkoVec3            { return mtkoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtkoSub(a, b mtkoVec3) mtkoVec3            { return mtkoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtkoScaleV(a mtkoVec3, s float64) mtkoVec3 { return mtkoVec3{a.x * s, a.y * s, a.z * s} }
func mtkoDot(a, b mtkoVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mtkoCross(a, b mtkoVec3) mtkoVec3 {
	return mtkoVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtkoLen(a mtkoVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mtkoUnit(a mtkoVec3) mtkoVec3 {
	l := mtkoLen(a)
	if l < 1e-12 {
		return mtkoVec3{0, 1, 0}
	}
	return mtkoVec3{a.x / l, a.y / l, a.z / l}
}

// mtkoXform is a rigid local-to-world transform (orthonormal basis + origin).
type mtkoXform struct {
	origin mtkoVec3
	right  mtkoVec3
	up     mtkoVec3
	fwd    mtkoVec3
}

func mtkoIdentity() mtkoXform {
	return mtkoXform{
		right: mtkoVec3{1, 0, 0},
		up:    mtkoVec3{0, 1, 0},
		fwd:   mtkoVec3{0, 0, 1},
	}
}

func mtkoRotateX(rad float64) mtkoXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtkoXform{
		right: mtkoVec3{1, 0, 0},
		up:    mtkoVec3{0, c, s},
		fwd:   mtkoVec3{0, -s, c},
	}
}

func mtkoRotateY(rad float64) mtkoXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtkoXform{
		right: mtkoVec3{c, 0, -s},
		up:    mtkoVec3{0, 1, 0},
		fwd:   mtkoVec3{s, 0, c},
	}
}

func mtkoRotateZ(rad float64) mtkoXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtkoXform{
		right: mtkoVec3{c, s, 0},
		up:    mtkoVec3{-s, c, 0},
		fwd:   mtkoVec3{0, 0, 1},
	}
}

func (xf mtkoXform) point(p mtkoVec3) mtkoVec3 {
	return mtkoVec3{
		x: xf.origin.x + xf.right.x*p.x + xf.up.x*p.y + xf.fwd.x*p.z,
		y: xf.origin.y + xf.right.y*p.x + xf.up.y*p.y + xf.fwd.y*p.z,
		z: xf.origin.z + xf.right.z*p.x + xf.up.z*p.y + xf.fwd.z*p.z,
	}
}

func (xf mtkoXform) dir(d mtkoVec3) mtkoVec3 {
	return mtkoUnit(mtkoVec3{
		x: xf.right.x*d.x + xf.up.x*d.y + xf.fwd.x*d.z,
		y: xf.right.y*d.x + xf.up.y*d.y + xf.fwd.y*d.z,
		z: xf.right.z*d.x + xf.up.z*d.y + xf.fwd.z*d.z,
	})
}

func (xf mtkoXform) compose(child mtkoXform) mtkoXform {
	return mtkoXform{
		origin: xf.point(child.origin),
		right:  xf.dir(child.right),
		up:     xf.dir(child.up),
		fwd:    xf.dir(child.fwd),
	}
}

func mtkoTranslate(x, y, z float64) mtkoXform {
	xf := mtkoIdentity()
	xf.origin = mtkoVec3{x, y, z}
	return xf
}

// mtkoSubmesh accumulates indexed triangles for one material slot.
type mtkoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtkoSubmesh) addVertex(p, n mtkoVec3, u, v float64) uint32 {
	n = mtkoUnit(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtkoSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtkoSubmesh) addFlatQuad(a, b, c, d mtkoVec3, u0, v0, u1, v1 float64) {
	n := mtkoUnit(mtkoCross(mtkoSub(b, a), mtkoSub(c, a)))
	va := m.addVertex(a, n, u0, v0)
	vb := m.addVertex(b, n, u1, v0)
	vc := m.addVertex(c, n, u1, v1)
	vd := m.addVertex(d, n, u0, v1)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

// addBox adds an axis-aligned box in xf's local frame, centered at center with half-extents (hx, hy, hz).
func (m *mtkoSubmesh) addBox(xf mtkoXform, center mtkoVec3, hx, hy, hz float64) {
	p := func(sx, sy, sz float64) mtkoVec3 {
		return xf.point(mtkoVec3{center.x + sx*hx, center.y + sy*hy, center.z + sz*hz})
	}
	// +Z front
	m.addFlatQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), 0, 0, 1, 1)
	// -Z back
	m.addFlatQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), 0, 0, 1, 1)
	// +X right
	m.addFlatQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), 0, 0, 1, 1)
	// -X left
	m.addFlatQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), 0, 0, 1, 1)
	// +Y top
	m.addFlatQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), 0, 0, 1, 1)
	// -Y bottom
	m.addFlatQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), 0, 0, 1, 1)
}

// addBeam adds a rectangular timber beam from a to b (in xf local space) with width w and thickness t.
func (m *mtkoSubmesh) addBeam(xf mtkoXform, a, b mtkoVec3, w, t float64) {
	dir := mtkoSub(b, a)
	length := mtkoLen(dir)
	if length < 1e-6 {
		return
	}
	axis := mtkoScaleV(dir, 1.0/length)
	ref := mtkoVec3{0, 1, 0}
	if math.Abs(mtkoDot(axis, ref)) > 0.95 {
		ref = mtkoVec3{1, 0, 0}
	}
	u := mtkoUnit(mtkoCross(ref, axis))
	v := mtkoUnit(mtkoCross(axis, u))
	mid := mtkoScaleV(mtkoAdd(a, b), 0.5)
	beamXF := mtkoXform{
		origin: mid,
		right:  u,
		up:     axis,
		fwd:    v,
	}
	m.addBox(xf.compose(beamXF), mtkoVec3{}, w*0.5, length*0.5, t*0.5)
}

// addCylinderZ adds a tapered cylinder aligned along local Z from z0 to z1 with radii r0, r1.
func (m *mtkoSubmesh) addCylinderZ(xf mtkoXform, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	if z1 < z0 {
		z0, z1 = z1, z0
		r0, r1 = r1, r0
		cap0, cap1 = cap1, cap0
	}
	dz := z1 - z0
	dr := r0 - r1
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ln := mtkoUnit(mtkoVec3{ca * dz, sa * dz, dr})
		wn := xf.dir(ln)
		p0 := xf.point(mtkoVec3{r0 * ca, r0 * sa, z0})
		p1 := xf.point(mtkoVec3{r1 * ca, r1 * sa, z1})
		ring0[i] = m.addVertex(p0, wn, u, 0)
		ring1[i] = m.addVertex(p1, wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}
	if cap0 && r0 > 1e-6 {
		wn := xf.dir(mtkoVec3{0, 0, -1})
		cIdx := m.addVertex(xf.point(mtkoVec3{0, 0, z0}), wn, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(xf.point(mtkoVec3{r0 * ca, r0 * sa, z0}), wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rim[i+1], rim[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		wn := xf.dir(mtkoVec3{0, 0, 1})
		cIdx := m.addVertex(xf.point(mtkoVec3{0, 0, z1}), wn, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = m.addVertex(xf.point(mtkoVec3{r1 * ca, r1 * sa, z1}), wn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, rim[i], rim[i+1])
		}
	}
}

// addCylinderBetween adds a cylinder from local point a to b with radii ra, rb.
func (m *mtkoSubmesh) addCylinderBetween(xf mtkoXform, a, b mtkoVec3, ra, rb float64, segs int, capEnds bool) {
	dir := mtkoSub(b, a)
	length := mtkoLen(dir)
	if length < 1e-6 {
		return
	}
	axis := mtkoScaleV(dir, 1.0/length)
	ref := mtkoVec3{0, 1, 0}
	if math.Abs(mtkoDot(axis, ref)) > 0.95 {
		ref = mtkoVec3{1, 0, 0}
	}
	u := mtkoUnit(mtkoCross(ref, axis))
	v := mtkoUnit(mtkoCross(axis, u))
	cXF := mtkoXform{
		origin: a,
		right:  u,
		up:     v,
		fwd:    axis,
	}
	m.addCylinderZ(xf.compose(cXF), 0, length, ra, rb, segs, capEnds, capEnds)
}

// addLatheZ revolves a 2D profile (z, r) around the local Z axis.
func (m *mtkoSubmesh) addLatheZ(xf mtkoXform, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][]uint32, len(profile))
	for j, pt := range profile {
		z, r := pt[0], pt[1]
		var dz, dr float64
		switch {
		case j == 0:
			dz = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		case j == len(profile)-1:
			dz = profile[j][0] - profile[j-1][0]
			dr = profile[j][1] - profile[j-1][1]
		default:
			dz = profile[j+1][0] - profile[j-1][0]
			dr = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(len(profile)-1)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Outward normal for profile going from -Z to +Z: (dz*ca, dz*sa, -dr)
			ln := mtkoUnit(mtkoVec3{dz * ca, dz * sa, -dr})
			p := xf.point(mtkoVec3{r * ca, r * sa, z})
			ring[i] = m.addVertex(p, xf.dir(ln), u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			m.addTri(rings[j][i], rings[j][i+1], rings[j+1][i+1])
			m.addTri(rings[j][i], rings[j+1][i+1], rings[j+1][i])
		}
	}
}

// addTorusZ adds a torus lying in the local XY plane centered at (0,0,zOffset).
func (m *mtkoSubmesh) addTorusZ(xf mtkoXform, zOffset, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := mtkoVec3{r * ct, r * st, zOffset + minorR*sp}
			ln := mtkoVec3{cp * ct, cp * st, sp}
			ring[j] = m.addVertex(xf.point(lp), xf.dir(ln), u, v)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addTri(rings[i][j], rings[i+1][j], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// addSphere adds a UV sphere at local center with radius r.
func (m *mtkoSubmesh) addSphere(xf mtkoXform, center mtkoVec3, r float64, lonSegs, latSegs int) {
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	rings := make([][]uint32, latSegs+1)
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([]uint32, lonSegs+1)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			ln := mtkoVec3{sp * ct, cp, sp * st}
			lp := mtkoAdd(center, mtkoScaleV(ln, r))
			ring[i] = m.addVertex(xf.point(lp), xf.dir(ln), u, v)
		}
		rings[j] = ring
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			m.addTri(rings[j][i], rings[j+1][i+1], rings[j+1][i])
			m.addTri(rings[j][i], rings[j][i+1], rings[j+1][i+1])
		}
	}
}

// addDiscRingZ adds a thin flat ring in the local XY plane at z facing +Z (dir=+1) or -Z (dir=-1).
func (m *mtkoSubmesh) addDiscRingZ(xf mtkoXform, z, rInner, rOuter, dirZ float64, segs int) {
	wn := xf.dir(mtkoVec3{0, 0, dirZ})
	inRing := make([]uint32, segs+1)
	outRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		inRing[i] = m.addVertex(xf.point(mtkoVec3{rInner * ca, rInner * sa, z}), wn, u, 0)
		outRing[i] = m.addVertex(xf.point(mtkoVec3{rOuter * ca, rOuter * sa, z}), wn, u, 1)
	}
	for i := 0; i < segs; i++ {
		if dirZ >= 0 {
			m.addTri(inRing[i], outRing[i], outRing[i+1])
			m.addTri(inRing[i], outRing[i+1], inRing[i+1])
		} else {
			m.addTri(inRing[i], outRing[i+1], outRing[i])
			m.addTri(inRing[i], inRing[i+1], outRing[i+1])
		}
	}
}

// mtkoPalette defines PBR material colors for the taiko drum and stand.
type mtkoPalette struct {
	body    [3]float64
	bodyRgh float32
	head    [3]float64
	crest   [3]float64
	brass   [3]float64
	iron    [3]float64
	rope    [3]float64
	stand   [3]float64
	bachi   [3]float64
	lantern [3]float64
}

func mtkoResolvePalette(preset, finish string) mtkoPalette {
	pal := mtkoPalette{
		body:    [3]float64{0.42, 0.21, 0.09}, // varnished keyaki wood
		bodyRgh: 0.34,
		head:    [3]float64{0.89, 0.83, 0.70}, // stretched cream cowskin rawhide
		crest:   [3]float64{0.10, 0.08, 0.08}, // sumi ink tomoe accent
		brass:   [3]float64{0.84, 0.68, 0.28}, // polished brass dome studs
		iron:    [3]float64{0.20, 0.21, 0.23}, // forged dark iron rings
		rope:    [3]float64{0.68, 0.11, 0.11}, // crimson braided hemp rope
		stand:   [3]float64{0.19, 0.12, 0.08}, // dark lacquered / charred timber stand
		bachi:   [3]float64{0.82, 0.71, 0.52}, // pale hinoki cypress drumsticks
		lantern: [3]float64{0.98, 0.78, 0.42}, // warm festival chochin paper glow
	}

	switch finish {
	case mtkoFinishKeyaki:
		pal.body = [3]float64{0.44, 0.22, 0.09}
		pal.bodyRgh = 0.34
	case mtkoFinishCrimson:
		pal.body = [3]float64{0.56, 0.09, 0.08}
		pal.bodyRgh = 0.26
		pal.stand = [3]float64{0.15, 0.08, 0.07}
	case mtkoFinishBlack:
		pal.body = [3]float64{0.09, 0.08, 0.09}
		pal.bodyRgh = 0.22
		pal.crest = [3]float64{0.78, 0.61, 0.20} // gilded crest on black lacquer
		pal.stand = [3]float64{0.11, 0.09, 0.09}
	case mtkoFinishAged:
		pal.body = [3]float64{0.28, 0.17, 0.10}
		pal.bodyRgh = 0.58
		pal.head = [3]float64{0.78, 0.70, 0.56}
		pal.brass = [3]float64{0.62, 0.50, 0.24}
		pal.rope = [3]float64{0.52, 0.16, 0.14}
		pal.stand = [3]float64{0.22, 0.16, 0.11}
	case mtkoFinishFestival:
		pal.body = [3]float64{0.64, 0.13, 0.10}
		pal.bodyRgh = 0.28
		pal.rope = [3]float64{0.82, 0.14, 0.12}
		pal.stand = [3]float64{0.24, 0.11, 0.08}
	}

	if preset == mtkoPresetWar && finish == mtkoFinishKeyaki {
		// Feudal samurai war jindaiko defaults to deep crimson-black lacquer with gilded accents.
		pal.body = [3]float64{0.34, 0.07, 0.06}
		pal.bodyRgh = 0.24
		pal.crest = [3]float64{0.14, 0.09, 0.07}
		pal.stand = [3]float64{0.14, 0.10, 0.08}
	}
	return pal
}

// mtkoBuilder holds all material submeshes for a taiko assembly.
type mtkoBuilder struct {
	body    mtkoSubmesh
	head    mtkoSubmesh
	crest   mtkoSubmesh
	brass   mtkoSubmesh
	iron    mtkoSubmesh
	rope    mtkoSubmesh
	stand   mtkoSubmesh
	bachi   mtkoSubmesh
	lantern mtkoSubmesh
}

// mtkoDrumParams configures one barrel drum shell + heads + hardware.
type mtkoDrumParams struct {
	halfLen    float64 // half barrel length along local Z
	headR      float64 // drumhead radius at ends
	bellyR     float64 // maximum barrel belly radius at center
	studs      int     // brass studs per row
	doubleRow  bool    // two staggered rows of brass studs per end
	carryRings bool    // side iron carry rings (kan)
	ropeLaced  bool    // shime-daiko zigzag crimson tension cords
	gildedRim  bool    // samurai war gilded rim rings
	radialSegs int
}

// addBarrelDrum builds a taiko drum centered at xf's origin with its playing axis along local Z.
func (b *mtkoBuilder) addBarrelDrum(xf mtkoXform, p mtkoDrumParams, rng *mtkoRNG) {
	segs := p.radialSegs
	if segs < 16 {
		segs = 28
	}

	// 1. Barrel body (lathe profile with authentic curved belly).
	const steps = 14
	profile := make([][2]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := -p.halfLen + 2*p.halfLen*t
		bulge := math.Pow(math.Sin(math.Pi*t), 0.82)
		r := p.headR + (p.bellyR-p.headR)*bulge
		profile[i] = [2]float64{z, r}
	}
	b.body.addLatheZ(xf, profile, segs)

	// 2. Stretched rawhide drumheads + lip overlap on both ends (+Z and -Z).
	headThick := math.Max(0.012, p.headR*0.032)
	lipLen := p.halfLen * 0.24
	if p.ropeLaced {
		// Shime-daiko has wider overhanging rawhide iron-cored rim collars.
		rimR := p.headR * 1.13
		for _, side := range []float64{-1, 1} {
			zOuter := side * (p.halfLen + headThick)
			zInner := side * (p.halfLen - headThick*1.6)
			if side > 0 {
				b.head.addCylinderZ(xf, zInner, zOuter, rimR, rimR, segs, false, true)
			} else {
				b.head.addCylinderZ(xf, zOuter, zInner, rimR, rimR, segs, true, false)
			}
			// Rim edge hoop.
			b.iron.addTorusZ(xf, side*(p.halfLen+headThick*0.15), rimR, headThick*0.55, segs, 8)
		}
	} else {
		// Tacked cowskin rawhide wrapping over the barrel ends.
		for _, side := range []float64{-1, 1} {
			zFace := side * (p.halfLen + headThick*0.45)
			zLip := side * (p.halfLen - lipLen)
			tLip := (zLip + p.halfLen) / (2 * p.halfLen)
			rLip := p.headR + (p.bellyR-p.headR)*math.Pow(math.Sin(math.Pi*tLip), 0.82) + 0.004
			rEnd := p.headR + 0.004
			if side > 0 {
				b.head.addCylinderZ(xf, zLip, zFace, rLip, rEnd, segs, false, true)
			} else {
				b.head.addCylinderZ(xf, zFace, zLip, rEnd, rLip, segs, true, false)
			}
		}
	}

	// 3. Painted tomoe crest & concentric ring accent on both drumheads.
	for _, side := range []float64{-1, 1} {
		zCrest := side * (p.halfLen + headThick*0.45 + 0.002)
		if p.ropeLaced {
			zCrest = side * (p.halfLen + headThick + 0.002)
		}
		// Outer painted ring.
		b.crest.addDiscRingZ(xf, zCrest, p.headR*0.62, p.headR*0.68, side, segs)
		// Stylized mitsudomoe (3 comma heads + curved tails at 120-degree intervals).
		for k := 0; k < 3; k++ {
			baseAng := float64(k)*2*math.Pi/3.0 + 0.25
			headDist := p.headR * 0.24
			cx := math.Cos(baseAng) * headDist
			cy := math.Sin(baseAng) * headDist
			// Comma head disc.
			commaXF := xf.compose(mtkoTranslate(cx, cy, 0))
			b.crest.addDiscRingZ(commaXF, zCrest, 0.001, p.headR*0.11, side, 12)
			// Sweeping tail arc.
			const tailSegs = 6
			for s := 0; s < tailSegs; s++ {
				t0 := float64(s) / float64(tailSegs)
				t1 := float64(s+1) / float64(tailSegs)
				a0 := baseAng + 0.25 + t0*1.15
				a1 := baseAng + 0.25 + t1*1.15
				r0 := p.headR * (0.28 + 0.14*t0)
				r1 := p.headR * (0.28 + 0.14*t1)
				w0 := p.headR * 0.065 * (1.0 - 0.65*t0)
				w1 := p.headR * 0.065 * (1.0 - 0.65*t1)
				p00 := xf.point(mtkoVec3{(r0 - w0) * math.Cos(a0), (r0 - w0) * math.Sin(a0), zCrest})
				p01 := xf.point(mtkoVec3{(r0 + w0) * math.Cos(a0), (r0 + w0) * math.Sin(a0), zCrest})
				p10 := xf.point(mtkoVec3{(r1 - w1) * math.Cos(a1), (r1 - w1) * math.Sin(a1), zCrest})
				p11 := xf.point(mtkoVec3{(r1 + w1) * math.Cos(a1), (r1 + w1) * math.Sin(a1), zCrest})
				if side > 0 {
					b.crest.addFlatQuad(p00, p01, p11, p10, 0, 0, 1, 1)
				} else {
					b.crest.addFlatQuad(p00, p10, p11, p01, 0, 0, 1, 1)
				}
			}
		}
	}

	// 4. Brass dome studs (byo) around both rims (for non-laced tacked drums).
	if !p.ropeLaced && p.studs > 0 {
		studR := math.Max(0.008, p.headR*0.024)
		rows := 1
		if p.doubleRow {
			rows = 2
		}
		for _, side := range []float64{-1, 1} {
			for row := 0; row < rows; row++ {
				zFrac := 0.12 + float64(row)*0.085
				zPos := side * p.halfLen * (1.0 - zFrac)
				tPos := (zPos + p.halfLen) / (2 * p.halfLen)
				rSurf := p.headR + (p.bellyR-p.headR)*math.Pow(math.Sin(math.Pi*tPos), 0.82) + 0.004
				phase := 0.0
				if row == 1 {
					phase = math.Pi / float64(p.studs)
				}
				for i := 0; i < p.studs; i++ {
					ang := float64(i)/float64(p.studs)*2*math.Pi + phase + rng.rangeF(-0.006, 0.006)
					c := mtkoVec3{rSurf * math.Cos(ang), rSurf * math.Sin(ang), zPos}
					b.brass.addSphere(xf, c, studR, 6, 4)
				}
			}
		}
	}

	// 5. Optional gilded brass rim bands (samurai war jindaiko).
	if p.gildedRim {
		for _, side := range []float64{-1, 1} {
			zBand := side * p.halfLen * 0.96
			b.brass.addTorusZ(xf, zBand, p.headR+0.010, math.Max(0.009, p.headR*0.026), segs, 8)
		}
		// Central gilded belly collar.
		b.brass.addTorusZ(xf, 0, p.bellyR+0.006, math.Max(0.008, p.headR*0.022), segs, 8)
	}

	// 6. Side forged iron carrying rings (kan) mounted on chrysanthemum backing plates.
	if p.carryRings {
		plateR := math.Max(0.032, p.bellyR*0.11)
		ringR := math.Max(0.036, p.bellyR*0.125)
		ringTube := math.Max(0.008, ringR*0.19)
		for _, sideX := range []float64{-1, 1} {
			// Backing plate on barrel belly (+/- X).
			plateXF := xf.compose(mtkoTranslate(sideX*(p.bellyR+0.004), 0, 0)).compose(mtkoRotateY(sideX * math.Pi * 0.5))
			b.brass.addCylinderZ(plateXF, -0.005, 0.010, plateR, plateR*0.86, 12, true, true)
			// Iron loop pin.
			b.iron.addSphere(xf, mtkoVec3{sideX * (p.bellyR + 0.014), 0, 0}, ringTube*1.3, 6, 4)
			// Hanging iron ring in YZ plane (drops downward in -Y).
			ringXF := xf.compose(mtkoTranslate(sideX*(p.bellyR+0.018), -ringR*0.85, 0)).compose(mtkoRotateY(math.Pi * 0.5))
			b.iron.addTorusZ(ringXF, 0, ringR, ringTube, 14, 7)
		}
	}

	// 7. Rope-laced crimson hemp tension cords (shime-daiko shirabe).
	if p.ropeLaced {
		cordPairs := p.studs / 2
		if cordPairs < 8 {
			cordPairs = 8
		}
		if cordPairs > 16 {
			cordPairs = 16
		}
		rimR := p.headR * 1.11
		zA := -p.halfLen - headThick*0.1
		zB := p.halfLen + headThick*0.1
		cordR := math.Max(0.007, p.headR*0.034)
		for i := 0; i < cordPairs; i++ {
			a0 := float64(i) / float64(cordPairs) * 2 * math.Pi
			aMid := (float64(i) + 0.5) / float64(cordPairs) * 2 * math.Pi
			a1 := float64(i+1) / float64(cordPairs) * 2 * math.Pi
			p0 := mtkoVec3{rimR * math.Cos(a0), rimR * math.Sin(a0), zA}
			pMid := mtkoVec3{rimR * math.Cos(aMid), rimR * math.Sin(aMid), zB}
			p1 := mtkoVec3{rimR * math.Cos(a1), rimR * math.Sin(a1), zA}
			b.rope.addCylinderBetween(xf, p0, pMid, cordR, cordR, 6, true)
			b.rope.addCylinderBetween(xf, pMid, p1, cordR, cordR, 6, true)
		}
		// Central waist cinch rope (do-jime) squeezing the cords inward.
		b.rope.addTorusZ(xf, 0, rimR*0.97, cordR*1.45, segs, 8)
		b.rope.addTorusZ(xf, cordR*2.2, rimR*0.98, cordR*1.25, segs, 8)
		b.rope.addTorusZ(xf, -cordR*2.2, rimR*0.98, cordR*1.25, segs, 8)
	}
}

// addBachiPair adds two pale hinoki tapered wooden drumsticks in xf's local frame.
func (b *mtkoBuilder) addBachiPair(xf mtkoXform, length, baseR, tipR, spread float64, rng *mtkoRNG) {
	for _, side := range []float64{-1, 1} {
		jitterYaw := rng.rangeF(-0.04, 0.04)
		stickXF := xf.compose(mtkoTranslate(side*spread*0.5, 0, 0)).compose(mtkoRotateY(side*0.12 + jitterYaw))
		b.bachi.addCylinderZ(stickXF, -length*0.5, length*0.5, baseR, tipR, 10, true, true)
		b.bachi.addSphere(stickXF, mtkoVec3{0, 0, length * 0.5}, tipR, 8, 5)
		b.bachi.addSphere(stickXF, mtkoVec3{0, 0, -length * 0.5}, baseR, 8, 5)
	}
}

// buildOdaiko builds a massive temple barrel drum on a tall mortised timber yagura stand.
func (b *mtkoBuilder) buildOdaiko(opts mtkoOptions, rng *mtkoRNG) {
	const (
		drumCenterY = 1.48
		halfLen     = 0.66
		headR       = 0.54
		bellyR      = 0.68
	)

	drumXF := mtkoTranslate(0, drumCenterY, 0)
	b.addBarrelDrum(drumXF, mtkoDrumParams{
		halfLen:    halfLen,
		headR:      headR,
		bellyR:     bellyR,
		studs:      opts.Studs,
		doubleRow:  true,
		carryRings: true,
		radialSegs: 32,
	}, rng)

	// Tall mortised timber yagura pedestal stand.
	id := mtkoIdentity()
	postX := 0.58
	postZ := 0.44
	postTopY := 1.24
	postW := 0.11

	// Longitudinal base runners (sleds) on y=0.
	for _, sx := range []float64{-1, 1} {
		b.stand.addBox(id, mtkoVec3{sx * postX, 0.06, 0}, 0.08, 0.06, 0.78)
		// Tapered end blocks on runners.
		b.stand.addBox(id, mtkoVec3{sx * postX, 0.045, 0.84}, 0.075, 0.045, 0.07)
		b.stand.addBox(id, mtkoVec3{sx * postX, 0.045, -0.84}, 0.075, 0.045, 0.07)
	}
	// Transverse lower crossbeams joining runners.
	for _, sz := range []float64{-postZ, postZ} {
		b.stand.addBox(id, mtkoVec3{0, 0.14, sz}, postX+0.12, 0.055, 0.06)
	}

	// Four tall vertical mortised posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.stand.addBox(id, mtkoVec3{sx * postX, postTopY*0.5 + 0.06, sz * postZ}, postW*0.5, postTopY*0.5, postW*0.5)
			// Iron corner bracket at base.
			b.iron.addBox(id, mtkoVec3{sx * postX, 0.19, sz * postZ}, postW*0.56, 0.035, postW*0.56)
		}
	}

	// Mid-height tie beams & diagonal X-bracing.
	midY := 0.62
	for _, sx := range []float64{-1, 1} {
		b.stand.addBox(id, mtkoVec3{sx * postX, midY, 0}, 0.045, 0.05, postZ)
		b.stand.addBeam(id, mtkoVec3{sx * postX, 0.16, -postZ}, mtkoVec3{sx * postX, midY, postZ}, 0.055, 0.055)
		b.stand.addBeam(id, mtkoVec3{sx * postX, 0.16, postZ}, mtkoVec3{sx * postX, midY, -postZ}, 0.055, 0.055)
	}
	for _, sz := range []float64{-1, 1} {
		b.stand.addBox(id, mtkoVec3{0, midY, sz * postZ}, postX, 0.05, 0.045)
	}

	// Upper saddle cradle beams supporting the barrel belly.
	for _, sz := range []float64{-1, 1} {
		// Horizontal cradle crossbeam under drum.
		b.stand.addBox(id, mtkoVec3{0, 0.90, sz * postZ}, postX+0.09, 0.06, 0.06)
		// Angled cradle cheeks hugging the barrel curvature.
		for _, sx := range []float64{-1, 1} {
			b.stand.addBeam(id, mtkoVec3{sx * 0.24, 0.88, sz * postZ}, mtkoVec3{sx * postX, 1.18, sz * postZ}, 0.09, 0.09)
		}
	}
	// Side longitudinal cradle rails.
	for _, sx := range []float64{-1, 1} {
		b.stand.addBox(id, mtkoVec3{sx * postX, 1.16, 0}, 0.06, 0.055, postZ+0.12)
	}

	// Crimson braided tie ropes lashing the iron carry rings to the yagura upper rails.
	for _, sx := range []float64{-1, 1} {
		ringPt := mtkoVec3{sx * (bellyR + 0.02), drumCenterY - 0.12, 0}
		for _, sz := range []float64{-1, 1} {
			railPt := mtkoVec3{sx * postX, 1.16, sz * postZ * 0.65}
			b.rope.addCylinderBetween(id, ringPt, railPt, 0.018, 0.018, 7, true)
		}
		// Decorative hanging tassel drop.
		b.rope.addCylinderBetween(id, ringPt, mtkoVec3{sx * (bellyR + 0.03), drumCenterY - 0.42, 0}, 0.020, 0.028, 7, true)
	}

	// Paired wooden bachi drumsticks resting on the front mid-rail.
	if opts.Sticks {
		bachiXF := mtkoTranslate(0, midY+0.07, postZ+0.06).compose(mtkoRotateY(math.Pi * 0.5))
		b.addBachiPair(bachiXF, 0.48, 0.017, 0.014, 0.09, rng)
	}
}

// buildNagado builds a classic stage nagado-daiko tilted on an X-frame naname stand.
func (b *mtkoBuilder) buildNagado(opts mtkoOptions, rng *mtkoRNG) {
	b.buildNagadoAt(mtkoIdentity(), opts, rng, 1.0, true)
}

func (b *mtkoBuilder) buildNagadoAt(baseXF mtkoXform, opts mtkoOptions, rng *mtkoRNG, s float64, includeSticks bool) {
	halfLen := 0.34 * s
	headR := 0.28 * s
	bellyR := 0.34 * s
	drumY := 0.72 * s
	tiltRad := -0.62 // tilted upward toward the player (+Z)

	drumXF := baseXF.compose(mtkoTranslate(0, drumY, 0)).compose(mtkoRotateX(tiltRad))
	b.addBarrelDrum(drumXF, mtkoDrumParams{
		halfLen:    halfLen,
		headR:      headR,
		bellyR:     bellyR,
		studs:      opts.Studs,
		doubleRow:  true,
		carryRings: true,
		radialSegs: 28,
	}, rng)

	// X-frame wooden naname stand.
	legX := 0.31 * s
	legW := 0.055 * s
	for _, sx := range []float64{-1, 1} {
		// Front-to-rear diagonal leg.
		b.stand.addBeam(baseXF, mtkoVec3{sx * legX, 0.02 * s, 0.40 * s}, mtkoVec3{sx * legX, 0.84 * s, -0.34 * s}, legW, legW)
		// Rear-to-front diagonal leg (shorter front support under tilted drum).
		b.stand.addBeam(baseXF, mtkoVec3{sx * legX, 0.02 * s, -0.38 * s}, mtkoVec3{sx * legX, 0.62 * s, 0.30 * s}, legW, legW)
		// Ground foot shoe connecting leg tips.
		b.stand.addBox(baseXF, mtkoVec3{sx * legX, 0.025 * s, 0.01 * s}, 0.036*s, 0.025*s, 0.44*s)
	}
	// Cross stretcher bars joining left and right X-frames.
	b.stand.addBox(baseXF, mtkoVec3{0, 0.36 * s, -0.02 * s}, legX+0.04*s, 0.03*s, 0.035*s)
	b.stand.addBox(baseXF, mtkoVec3{0, 0.14 * s, -0.26 * s}, legX+0.03*s, 0.026*s, 0.03*s)
	b.stand.addBox(baseXF, mtkoVec3{0, 0.14 * s, 0.28 * s}, legX+0.03*s, 0.026*s, 0.03*s)
	// Padded front cradle bar catching the lower rim.
	b.rope.addBox(baseXF, mtkoVec3{0, 0.56 * s, 0.24 * s}, legX-0.02*s, 0.024*s, 0.03*s)
	// Rear high rest bar.
	b.rope.addBox(baseXF, mtkoVec3{0, 0.78 * s, -0.28 * s}, legX-0.02*s, 0.024*s, 0.03*s)

	if includeSticks && opts.Sticks {
		bachiXF := baseXF.compose(mtkoTranslate(0, 0.19*s, 0.28*s)).compose(mtkoRotateY(math.Pi * 0.5))
		b.addBachiPair(bachiXF, 0.40*s, 0.013*s, 0.011*s, 0.065*s, rng)
	}
}

// buildShime builds a compact rope-laced shime-daiko on a folding low timber stand.
func (b *mtkoBuilder) buildShime(opts mtkoOptions, rng *mtkoRNG) {
	b.buildShimeAt(mtkoIdentity(), opts, rng, 1.0, true)
}

func (b *mtkoBuilder) buildShimeAt(baseXF mtkoXform, opts mtkoOptions, rng *mtkoRNG, s float64, includeSticks bool) {
	halfLen := 0.085 * s
	headR := 0.19 * s
	bellyR := 0.205 * s
	drumY := 0.34 * s
	tiltRad := -1.18 // nearly flat, gently angled toward player

	drumXF := baseXF.compose(mtkoTranslate(0, drumY, 0)).compose(mtkoRotateX(tiltRad))
	b.addBarrelDrum(drumXF, mtkoDrumParams{
		halfLen:    halfLen,
		headR:      headR,
		bellyR:     bellyR,
		studs:      opts.Studs,
		ropeLaced:  true,
		radialSegs: 26,
	}, rng)

	// Folding low timber stand (suwari-dai).
	w := 0.20 * s
	barT := 0.032 * s
	for _, sx := range []float64{-1, 1} {
		// Ground runner.
		b.stand.addBox(baseXF, mtkoVec3{sx * w, 0.018 * s, 0}, 0.02*s, 0.018*s, 0.26*s)
		// Rear taller post.
		b.stand.addBeam(baseXF, mtkoVec3{sx * w, 0.02 * s, -0.18 * s}, mtkoVec3{sx * w, 0.34 * s, -0.14 * s}, barT, barT)
		// Front shorter post.
		b.stand.addBeam(baseXF, mtkoVec3{sx * w, 0.02 * s, 0.18 * s}, mtkoVec3{sx * w, 0.22 * s, 0.14 * s}, barT, barT)
		// Sloped cradle arm.
		b.stand.addBeam(baseXF, mtkoVec3{sx * w, 0.33 * s, -0.14 * s}, mtkoVec3{sx * w, 0.21 * s, 0.14 * s}, barT, barT)
	}
	// Crossbars.
	b.stand.addBox(baseXF, mtkoVec3{0, 0.10 * s, -0.15 * s}, w+0.02*s, 0.018*s, 0.018*s)
	b.stand.addBox(baseXF, mtkoVec3{0, 0.09 * s, 0.15 * s}, w+0.02*s, 0.018*s, 0.018*s)

	if includeSticks && opts.Sticks {
		bachiXF := baseXF.compose(mtkoTranslate(0, 0.025*s, 0.32*s)).compose(mtkoRotateY(math.Pi * 0.5))
		b.addBachiPair(bachiXF, 0.34*s, 0.010*s, 0.009*s, 0.05*s, rng)
	}
}

// buildWar builds a feudal samurai battlefield jindaiko war drum suspended in a camp tripod.
func (b *mtkoBuilder) buildWar(opts mtkoOptions, rng *mtkoRNG) {
	const (
		drumY   = 0.96
		halfLen = 0.24
		headR   = 0.34
		bellyR  = 0.39
		apexY   = 1.88
	)

	drumXF := mtkoTranslate(0, drumY, 0)
	b.addBarrelDrum(drumXF, mtkoDrumParams{
		halfLen:    halfLen,
		headR:      headR,
		bellyR:     bellyR,
		studs:      opts.Studs,
		doubleRow:  true,
		carryRings: true,
		gildedRim:  true,
		radialSegs: 28,
	}, rng)

	id := mtkoIdentity()
	// Rugged samurai camp tripod: 3 splayed timber poles lashed at the apex.
	const footR = 0.82
	const poleR = 0.038
	apex := mtkoVec3{0, apexY, 0}
	for k := 0; k < 3; k++ {
		ang := float64(k)*2*math.Pi/3.0 + math.Pi/6.0
		foot := mtkoVec3{footR * math.Cos(ang), 0.0, footR * math.Sin(ang)}
		// Extend slightly past apex for lashed pole tips.
		tipDir := mtkoUnit(mtkoSub(apex, foot))
		topTip := mtkoAdd(apex, mtkoScaleV(tipDir, 0.26))
		b.stand.addCylinderBetween(id, foot, topTip, poleR*1.12, poleR*0.82, 10, true)
		// Iron foot ferrule spike/collar at base.
		ferruleTop := mtkoAdd(foot, mtkoScaleV(tipDir, 0.14))
		b.iron.addCylinderBetween(id, foot, ferruleTop, poleR*1.24, poleR*1.18, 10, true)
	}

	// Crimson rope lashing collar around the tripod apex.
	for i := -2; i <= 2; i++ {
		b.rope.addTorusZ(mtkoTranslate(0, apexY+float64(i)*0.028, 0).compose(mtkoRotateX(math.Pi*0.5)), 0, 0.095, 0.018, 16, 7)
	}

	// Iron hanging hook & suspension ropes holding the war drum from its carry rings.
	b.iron.addCylinderBetween(id, mtkoVec3{0, apexY - 0.04, 0}, mtkoVec3{0, apexY - 0.24, 0}, 0.016, 0.016, 8, true)
	b.iron.addTorusZ(mtkoTranslate(0, apexY-0.28, 0), 0, 0.048, 0.012, 14, 7)
	hookPt := mtkoVec3{0, apexY - 0.32, 0}
	for _, sx := range []float64{-1, 1} {
		ringPt := mtkoVec3{sx * (bellyR + 0.02), drumY - 0.02, 0}
		b.rope.addCylinderBetween(id, hookPt, ringPt, 0.015, 0.015, 7, true)
	}

	// Lower stabilizing triangle cross-bars near ground.
	for k := 0; k < 3; k++ {
		a0 := float64(k)*2*math.Pi/3.0 + math.Pi/6.0
		a1 := float64((k+1)%3)*2*math.Pi/3.0 + math.Pi/6.0
		p0 := mtkoVec3{footR * 0.80 * math.Cos(a0), 0.36, footR * 0.80 * math.Sin(a0)}
		p1 := mtkoVec3{footR * 0.80 * math.Cos(a1), 0.36, footR * 0.80 * math.Sin(a1)}
		b.stand.addCylinderBetween(id, p0, p1, 0.022, 0.022, 8, true)
	}

	// Paired war bachi sticks resting on the front cross-bar.
	if opts.Sticks {
		bachiXF := mtkoTranslate(0, 0.40, 0.42).compose(mtkoRotateY(math.Pi * 0.5))
		b.addBachiPair(bachiXF, 0.44, 0.016, 0.013, 0.075, rng)
	}
}

// buildEnsemble builds a 3-piece stage taiko trio: central nagado flanked by two angled shime drums.
func (b *mtkoBuilder) buildEnsemble(opts mtkoOptions, rng *mtkoRNG) {
	// Central nagado drum.
	b.buildNagadoAt(mtkoIdentity(), opts, rng, 1.0, opts.Sticks)

	// Left and right angled shime-daiko drums flanking the nagado.
	leftXF := mtkoTranslate(-0.76, 0, 0.20).compose(mtkoRotateY(0.38))
	rightXF := mtkoTranslate(0.76, 0, 0.20).compose(mtkoRotateY(-0.38))
	b.buildShimeAt(leftXF, opts, rng, 1.0, opts.Sticks)
	b.buildShimeAt(rightXF, opts, rng, 1.0, opts.Sticks)
}

// buildFestival builds a matsuri parade cart taiko with spoked wheels and corner paper lanterns.
func (b *mtkoBuilder) buildFestival(opts mtkoOptions, rng *mtkoRNG) {
	const (
		wheelR    = 0.26
		deckY     = 0.34
		cartHalfW = 0.52
		cartHalfL = 0.68
		drumY     = 1.02
		halfLen   = 0.46
		headR     = 0.38
		bellyR    = 0.46
	)
	id := mtkoIdentity()

	// Drum mounted horizontally along Z on the parade cart.
	b.addBarrelDrum(mtkoTranslate(0, drumY, 0), mtkoDrumParams{
		halfLen:    halfLen,
		headR:      headR,
		bellyR:     bellyR,
		studs:      opts.Studs,
		doubleRow:  true,
		carryRings: true,
		gildedRim:  true,
		radialSegs: 30,
	}, rng)

	// Timber cart deck & side rails.
	b.stand.addBox(id, mtkoVec3{0, deckY, 0}, cartHalfW, 0.045, cartHalfL)
	// Decorative perimeter frame rails.
	for _, sx := range []float64{-1, 1} {
		b.stand.addBox(id, mtkoVec3{sx * (cartHalfW - 0.04), deckY + 0.07, 0}, 0.04, 0.04, cartHalfL+0.04)
		// Front pulling shafts extending toward +Z.
		b.stand.addBeam(id, mtkoVec3{sx * (cartHalfW - 0.14), deckY, cartHalfL}, mtkoVec3{sx * (cartHalfW - 0.18), deckY + 0.12, cartHalfL + 0.78}, 0.055, 0.055)
	}
	// Front crossbar between pulling handles.
	b.stand.addBox(id, mtkoVec3{0, deckY + 0.12, cartHalfL + 0.70}, cartHalfW-0.14, 0.025, 0.025)

	// Cradle saddle blocks holding the drum on the cart deck.
	for _, sz := range []float64{-0.26, 0.26} {
		b.stand.addBox(id, mtkoVec3{0, deckY + 0.14, sz}, 0.34, 0.10, 0.065)
		for _, sx := range []float64{-1, 1} {
			b.stand.addBeam(id, mtkoVec3{sx * 0.22, deckY + 0.20, sz}, mtkoVec3{sx * 0.42, deckY + 0.48, sz}, 0.075, 0.075)
		}
	}

	// Four spoked wooden wheels with iron tires + axles.
	axleZ := [2]float64{-0.44, 0.44}
	for _, az := range axleZ {
		b.iron.addCylinderBetween(id, mtkoVec3{-(cartHalfW + 0.12), wheelR, az}, mtkoVec3{cartHalfW + 0.12, wheelR, az}, 0.024, 0.024, 10, true)
		for _, sx := range []float64{-1, 1} {
			wx := sx * (cartHalfW + 0.07)
			wheelXF := mtkoTranslate(wx, wheelR, az).compose(mtkoRotateY(math.Pi * 0.5))
			// Wooden hub.
			b.stand.addCylinderZ(wheelXF, -0.055, 0.055, 0.055, 0.055, 12, true, true)
			// Wooden felloe rim.
			b.stand.addTorusZ(wheelXF, 0, wheelR-0.028, 0.028, 20, 8)
			// Outer forged iron tire.
			b.iron.addTorusZ(wheelXF, 0, wheelR-0.008, 0.011, 20, 7)
			// 8 radial wooden spokes.
			spokePhase := rng.rangeF(0, math.Pi/4.0)
			for sp := 0; sp < 8; sp++ {
				ang := float64(sp)*math.Pi/4.0 + spokePhase
				p0 := mtkoVec3{0.04 * math.Cos(ang), 0.04 * math.Sin(ang), 0}
				p1 := mtkoVec3{(wheelR - 0.03) * math.Cos(ang), (wheelR - 0.03) * math.Sin(ang), 0}
				b.stand.addCylinderBetween(wheelXF, p0, p1, 0.014, 0.012, 6, true)
			}
		}
	}

	// Four corner lantern posts with hanging warm chochin paper lanterns.
	postH := 1.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cartHalfW - 0.05)
			pz := sz * (cartHalfL - 0.06)
			// Vertical corner post.
			b.stand.addBox(id, mtkoVec3{px, deckY + postH*0.5, pz}, 0.03, postH*0.5, 0.03)
			// Outward curved bracket arm at top.
			armEnd := mtkoVec3{px + sx*0.16, deckY + postH - 0.04, pz}
			b.stand.addBeam(id, mtkoVec3{px, deckY + postH - 0.04, pz}, armEnd, 0.032, 0.032)
			// Hanging rope.
			lanternTopY := deckY + postH - 0.14
			b.rope.addCylinderBetween(id, armEnd, mtkoVec3{armEnd.x, lanternTopY, armEnd.z}, 0.007, 0.007, 6, true)
			// Paper lantern (chochin) vertical lathe body.
			lanternXF := mtkoTranslate(armEnd.x, lanternTopY-0.14, armEnd.z).compose(mtkoRotateX(math.Pi * 0.5))
			lProfile := [][2]float64{
				{-0.12, 0.045},
				{-0.09, 0.088},
				{-0.04, 0.105},
				{0.0, 0.110},
				{0.04, 0.105},
				{0.09, 0.088},
				{0.12, 0.045},
			}
			b.lantern.addLatheZ(lanternXF, lProfile, 14)
			// Top and bottom dark timber caps on lantern.
			b.stand.addCylinderZ(lanternXF, -0.14, -0.115, 0.052, 0.052, 12, true, true)
			b.stand.addCylinderZ(lanternXF, 0.115, 0.14, 0.052, 0.052, 12, true, true)
		}
	}

	// Decorative crimson festival rope swag along both sides between posts.
	for _, sx := range []float64{-1, 1} {
		px := sx * (cartHalfW - 0.05)
		z0 := -(cartHalfL - 0.06)
		z1 := cartHalfL - 0.06
		const swagSegs = 8
		for i := 0; i < swagSegs; i++ {
			t0 := float64(i) / float64(swagSegs)
			t1 := float64(i+1) / float64(swagSegs)
			za := z0 + (z1-z0)*t0
			zb := z0 + (z1-z0)*t1
			ya := deckY + postH - 0.08 - 0.18*math.Sin(math.Pi*t0)
			yb := deckY + postH - 0.08 - 0.18*math.Sin(math.Pi*t1)
			b.rope.addCylinderBetween(id, mtkoVec3{px, ya, za}, mtkoVec3{px, yb, zb}, 0.015, 0.015, 6, true)
		}
	}

	// Paired bachi drumsticks resting on the front deck.
	if opts.Sticks {
		bachiXF := mtkoTranslate(0, deckY+0.07, cartHalfL-0.14).compose(mtkoRotateY(math.Pi * 0.5))
		b.addBachiPair(bachiXF, 0.42, 0.015, 0.012, 0.07, rng)
	}
}

func mtkoBuild(opts mtkoOptions) (*scenemodel.Built, mtkoReport, error) {
	rng := mtkoNewRNG(opts.Seed)
	var b mtkoBuilder

	switch opts.Preset {
	case mtkoPresetOdaiko:
		b.buildOdaiko(opts, rng)
	case mtkoPresetNagado:
		b.buildNagado(opts, rng)
	case mtkoPresetShime:
		b.buildShime(opts, rng)
	case mtkoPresetWar:
		b.buildWar(opts, rng)
	case mtkoPresetEnsemble:
		b.buildEnsemble(opts, rng)
	case mtkoPresetFestival:
		b.buildFestival(opts, rng)
	default:
		return nil, mtkoReport{}, fmt.Errorf("gen mesh taiko: unsupported style %q", opts.Preset)
	}

	pal := mtkoResolvePalette(opts.Preset, opts.Finish)
	type matSpec struct {
		name      string
		sub       *mtkoSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	specs := []matSpec{
		{name: "taiko_body", sub: &b.body, color: pal.body, roughness: pal.bodyRgh, metallic: 0.02},
		{name: "taiko_head", sub: &b.head, color: pal.head, roughness: 0.62, metallic: 0.0},
		{name: "taiko_crest", sub: &b.crest, color: pal.crest, roughness: 0.50, metallic: 0.05},
		{name: "taiko_brass", sub: &b.brass, color: pal.brass, roughness: 0.28, metallic: 0.88},
		{name: "taiko_iron", sub: &b.iron, color: pal.iron, roughness: 0.42, metallic: 0.82},
		{name: "taiko_rope", sub: &b.rope, color: pal.rope, roughness: 0.82, metallic: 0.0},
		{name: "taiko_stand", sub: &b.stand, color: pal.stand, roughness: 0.66, metallic: 0.0},
		{name: "taiko_bachi", sub: &b.bachi, color: pal.bachi, roughness: 0.52, metallic: 0.0},
		{
			name:      "taiko_lantern",
			sub:       &b.lantern,
			color:     pal.lantern,
			roughness: 0.45,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(pal.lantern[0]) * 0.85,
				Y: float32(pal.lantern[1]) * 0.75,
				Z: float32(pal.lantern[2]) * 0.45,
			},
		},
	}

	// Apply uniform scale and ground cleanly on y=0.
	scaleF32 := float32(opts.Scale)
	minY := math.Inf(1)
	for _, sp := range specs {
		for i := range sp.sub.positions {
			sp.sub.positions[i].X *= scaleF32
			sp.sub.positions[i].Y *= scaleF32
			sp.sub.positions[i].Z *= scaleF32
			if float64(sp.sub.positions[i].Y) < minY {
				minY = float64(sp.sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shiftY := float32(minY)
		for _, sp := range specs {
			for i := range sp.sub.positions {
				sp.sub.positions[i].Y -= shiftY
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        sp.name,
			DoubleSided: sp.name == "taiko_head", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("taiko")
	if err := root.AddChild(node); err != nil {
		return nil, mtkoReport{}, fmt.Errorf("gen mesh taiko: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"taiko": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "taiko",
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

	rep := mtkoReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Sticks:    opts.Sticks,
		Studs:     opts.Studs,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtkoCleanVec3(bMin),
		BoundsMax: mtkoCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtkoCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mtkoWriteGLB(outPath string, opts mtkoOptions) (mtkoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtkoReport{}, errors.New("gen mesh taiko: output path is required")
	}

	built, rep, err := mtkoBuild(opts)
	if err != nil {
		return mtkoReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtkoReport{}, fmt.Errorf("gen mesh taiko: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtkoReport{}, fmt.Errorf("gen mesh taiko: mkdir: %w", err)
	}
	if err := mtkoWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtkoReport{}, fmt.Errorf("gen mesh taiko: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtkoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtaiko-*.tmp")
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
