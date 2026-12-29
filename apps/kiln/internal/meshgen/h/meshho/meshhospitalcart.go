package meshho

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhspcDefaultStyle  = "crash"
	mhspcDefaultWidth  = 0.78
	mhspcDefaultDepth  = 0.56
	mhspcDefaultHeight = 1.38
	mhspcDefaultOpen   = 0.35
	mhspcDefaultLit    = true
	mhspcDefaultSeed   = int64(1)
)

var MeshhospitalcartCommand = &clikit.Command{
	Name:    "meshhospitalcart",
	Summary: "Generate procedural hospital medical crash cart and surgical trolley GLBs (crash, surgical, scifi) with drawer bank, defibrillator ECG monitor, oxygen tank, sharps bin, and IV pole",
	Define:  mhspcDefine,
}

type mhspcOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mhspcReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mhspcResult struct {
	clikit.Result
	mhspcReport
}

func mhspcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		openFrac float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhspcDefaultStyle, "hospital cart `style`: crash, surgical, or scifi")
	fs.StringVar(&material, "material", "", "material `preset`: er-red, stainless, scifi-white, icu-blue, or worn (default: style preset)")
	fs.Float64Var(&width, "width", mhspcDefaultWidth, "overall cart `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mhspcDefaultDepth, "overall closed cart `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mhspcDefaultHeight, "overall cart `height` in meters (> 0)")
	fs.Float64Var(&openFrac, "open", mhspcDefaultOpen, "pull-out fraction of the active supply drawer (0..1)")
	fs.BoolVar(&lit, "lit", mhspcDefaultLit, "illuminate defibrillator ECG readout, status LEDs, and sci-fi accent strips")
	fs.Int64Var(&seed, "seed", mhspcDefaultSeed, "deterministic PRNG `seed` for instrument, vial, and caster variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hospitalcart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hospitalcart needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "crash", "surgical", "scifi":
		default:
			return clikit.Usagef("-style must be crash, surgical, or scifi, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mhspcDefaultMaterialForStyle(style)
		} else {
			switch material {
			case "er-red", "stainless", "scifi-white", "icu-blue", "worn":
			default:
				return clikit.Usagef("-material must be er-red, stainless, scifi-white, icu-blue, or worn, got %q", material)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openFrac)
		}

		opts := mhspcOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openFrac,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mhspcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhspcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhospitalcart"},
			mhspcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhspcDefaultMaterialForStyle(style string) string {
	switch style {
	case "surgical":
		return "stainless"
	case "scifi":
		return "scifi-white"
	default:
		return "er-red"
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mhspcRNG struct {
	state uint64
}

func mhspcNewRNG(seed int64) *mhspcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mhspcRNG{state: s}
}

func (r *mhspcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhspcRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mhspcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mhspcVec3 struct {
	x, y, z float64
}

func (v mhspcVec3) add(o mhspcVec3) mhspcVec3 { return mhspcVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mhspcVec3) sub(o mhspcVec3) mhspcVec3 { return mhspcVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mhspcVec3) scale(s float64) mhspcVec3 { return mhspcVec3{v.x * s, v.y * s, v.z * s} }
func (v mhspcVec3) cross(o mhspcVec3) mhspcVec3 {
	return mhspcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mhspcVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mhspcVec3) norm() mhspcVec3 {
	l := v.len()
	if l < 1e-12 {
		return mhspcVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mhspcOrthoBasis(dir mhspcVec3) (mhspcVec3, mhspcVec3) {
	d := dir.norm()
	ref := mhspcVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mhspcVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mhspcRotateEuler(p mhspcVec3, yaw, pitch, roll float64) mhspcVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mhspcVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mhspcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mhspcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mhspcSubmesh) addVert(p, n mhspcVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mhspcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mhspcSubmesh) addQuad(p0, p1, p2, p3, n mhspcVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mhspcSubmesh) addBox(center, size mhspcVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mhspcSubmesh) addOrientedBox(center, size mhspcVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mhspcVec3
		n   mhspcVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{
			pts: [4]mhspcVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mhspcVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		// -Z back
		{
			pts: [4]mhspcVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mhspcVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		// +X right
		{
			pts: [4]mhspcVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mhspcVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		// -X left
		{
			pts: [4]mhspcVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mhspcVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		// +Y top
		{
			pts: [4]mhspcVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mhspcVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		// -Y bottom
		{
			pts: [4]mhspcVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mhspcVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mhspcRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mhspcVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mhspcRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mhspcSubmesh) addBeam(p0, p1 mhspcVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mhspcOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mhspcVec3) [4]mhspcVec3 {
		return [4]mhspcVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	a := corners(p0)
	b := corners(p1)

	s.addQuad(a[0], a[1], b[1], b[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(a[1], a[2], b[2], b[1], u, 0, 0, h, length)
	s.addQuad(a[2], a[3], b[3], b[2], v, 0, 0, w, length)
	s.addQuad(a[3], a[0], b[0], b[3], u.scale(-1), 0, 0, h, length)
	s.addQuad(a[3], a[2], a[1], a[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(b[0], b[1], b[2], b[3], d, 0, 0, w, h)
}

func (s *mhspcSubmesh) addCylinder(p0, p1 mhspcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	d := axis.scale(1.0 / length)
	u, v := mhspcOrthoBasis(d)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi

		rad0 := u.scale(math.Cos(a0)).add(v.scale(math.Sin(a0)))
		rad1 := u.scale(math.Cos(a1)).add(v.scale(math.Sin(a1)))

		n0 := rad0.add(d.scale(slope)).norm()
		n1 := rad1.add(d.scale(slope)).norm()

		q0 := p0.add(rad0.scale(r0))
		q1 := p0.add(rad1.scale(r0))
		q2 := p1.add(rad1.scale(r1))
		q3 := p1.add(rad0.scale(r1))

		i0 := s.addVert(q0, n0, t0, 0)
		i1 := s.addVert(q1, n1, t1, 0)
		i2 := s.addVert(q2, n1, t1, length)
		i3 := s.addVert(q3, n0, t0, length)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		nCap := d.scale(-1)
		cIdx := s.addVert(p0, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			pt := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			ring[i] = s.addVert(pt, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, ring[next], ring[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := d
		cIdx := s.addVert(p1, nCap, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			pt := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			ring[i] = s.addVert(pt, nCap, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, ring[i], ring[next])
		}
	}
}

func (s *mhspcSubmesh) addSphere(center mhspcVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 4 {
		slices = 4
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		vFrac := float64(st) / float64(stacks)
		phi := vFrac * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			uFrac := float64(sl) / float64(slices)
			theta := uFrac * 2 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT

			pos := mhspcVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mhspcVec3{x: nx / rx, y: ny / ry, z: nz / rz}.norm()
			row[sl] = s.addVert(pos, n, uFrac, vFrac)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := grid[st][sl]
			b := grid[st+1][sl]
			c := grid[st+1][sl+1]
			d := grid[st][sl+1]
			if st != 0 {
				s.addTri(a, c, b)
			}
			if st != stacks-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

func (s *mhspcSubmesh) addPolylineTube(pts []mhspcVec3, radius float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		s.addCylinder(pts[i], pts[i+1], radius, radius, segs, i == 0, i+2 == len(pts))
	}
}

// ---------------------------------------------------------------------------
// Material Bucket Collection
// ---------------------------------------------------------------------------

type mhspcMats struct {
	body    *mhspcSubmesh
	chrome  *mhspcSubmesh
	rubber  *mhspcSubmesh
	plastic *mhspcSubmesh
	oxygen  *mhspcSubmesh
	accent  *mhspcSubmesh
	glass   *mhspcSubmesh
	ecg     *mhspcSubmesh
	led     *mhspcSubmesh
}

func mhspcNewMats() *mhspcMats {
	return &mhspcMats{
		body:    &mhspcSubmesh{},
		chrome:  &mhspcSubmesh{},
		rubber:  &mhspcSubmesh{},
		plastic: &mhspcSubmesh{},
		oxygen:  &mhspcSubmesh{},
		accent:  &mhspcSubmesh{},
		glass:   &mhspcSubmesh{},
		ecg:     &mhspcSubmesh{},
		led:     &mhspcSubmesh{},
	}
}

func (m *mhspcMats) all() []*mhspcSubmesh {
	return []*mhspcSubmesh{
		m.body, m.chrome, m.rubber, m.plastic,
		m.oxygen, m.accent, m.glass, m.ecg, m.led,
	}
}

func mhspcComputeBounds(subs []*mhspcSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mhspcApplyScaleAndGround(subs []*mhspcSubmesh, refMin, refMax [3]float64, targetW, targetD, targetH float64) {
	curW := refMax[0] - refMin[0]
	curH := refMax[1] - refMin[1]
	curD := refMax[2] - refMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD
	cx := (refMin[0] + refMax[0]) * 0.5
	cz := (refMin[2] + refMax[2]) * 0.5
	baseY := refMin[1]

	for _, sub := range subs {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - baseY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nn := mhspcVec3{
				x: float64(n.X) / sx,
				y: float64(n.Y) / sy,
				z: float64(n.Z) / sz,
			}.norm()
			sub.normals[i] = math3d.Vec3{
				X: float32(nn.x),
				Y: float32(nn.y),
				Z: float32(nn.z),
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Cart Sub-Assemblies
// ---------------------------------------------------------------------------

// mhspcBuildCasters builds 4 locking swivel casters resting on y = 0.
func mhspcBuildCasters(m *mhspcMats, style string, halfX, halfZ, deckY float64, rng *mhspcRNG) {
	wheelR := 0.056
	wheelW := 0.032
	if style == "surgical" {
		wheelR = 0.050
		wheelW = 0.026
	}
	plateY := deckY - 0.008

	corners := [4]struct {
		x, z     float64
		hasBrake bool
	}{
		{-halfX, halfZ, true},
		{halfX, halfZ, true},
		{-halfX, -halfZ, false},
		{halfX, -halfZ, false},
	}

	for _, c := range corners {
		yaw := rng.rangeF(-0.35, 0.35)
		if style == "scifi" {
			yaw *= 0.4
		}
		// Top mounting plate and swivel bearing race.
		m.chrome.addBox(mhspcVec3{c.x, plateY, c.z}, mhspcVec3{0.072, 0.010, 0.072})
		m.chrome.addCylinder(
			mhspcVec3{c.x, plateY - 0.022, c.z},
			mhspcVec3{c.x, plateY - 0.004, c.z},
			0.024, 0.026, 12, true, true,
		)

		// Trailing wheel center offset behind swivel stem.
		trail := 0.020
		off := mhspcRotateEuler(mhspcVec3{0, 0, -trail}, yaw, 0, 0)
		wCenter := mhspcVec3{c.x + off.x, wheelR, c.z + off.z}

		// Wheel axle vector along local X.
		axleDir := mhspcRotateEuler(mhspcVec3{1, 0, 0}, yaw, 0, 0).norm()
		pL := wCenter.add(axleDir.scale(-wheelW * 0.5))
		pR := wCenter.add(axleDir.scale(wheelW * 0.5))

		// Rubber tire and chrome hubcap.
		m.rubber.addCylinder(pL, pR, wheelR, wheelR, 18, true, true)
		m.chrome.addCylinder(
			wCenter.add(axleDir.scale(-wheelW*0.54)),
			wCenter.add(axleDir.scale(wheelW*0.54)),
			wheelR*0.48, wheelR*0.48, 12, true, true,
		)
		m.chrome.addCylinder(
			wCenter.add(axleDir.scale(-wheelW*0.68)),
			wCenter.add(axleDir.scale(wheelW*0.68)),
			0.006, 0.006, 8, true, true,
		)

		// Left & right caster fork yokes from bearing race down to axle.
		stemBase := mhspcVec3{c.x, plateY - 0.020, c.z}
		for _, side := range []float64{-1, 1} {
			forkTop := stemBase.add(axleDir.scale(side * (wheelW*0.5 + 0.008)))
			forkBot := wCenter.add(axleDir.scale(side * (wheelW*0.5 + 0.008)))
			m.chrome.addBeam(forkTop, forkBot, 0.006, 0.022)
		}

		if style == "scifi" {
			// Aerodynamic caster shroud and cyan status ring.
			shroudCenter := wCenter.add(mhspcVec3{0, wheelR * 0.45, 0})
			m.body.addOrientedBox(shroudCenter, mhspcVec3{wheelW + 0.024, wheelR * 1.1, wheelR * 2.15}, yaw, 0, 0)
			m.led.addOrientedBox(wCenter.add(mhspcVec3{0, wheelR * 0.15, 0}), mhspcVec3{wheelW + 0.028, 0.009, wheelR * 1.65}, yaw, 0, 0)
		}

		// Step-on locking brake lever on front casters.
		if c.hasBrake {
			leverDir := mhspcRotateEuler(mhspcVec3{0, 0, 1}, yaw, 0, 0)
			leverBase := stemBase.add(leverDir.scale(0.022)).add(mhspcVec3{0, -0.024, 0})
			leverTip := leverBase.add(leverDir.scale(0.044)).add(mhspcVec3{0, -0.012, 0})
			m.chrome.addBeam(leverBase, leverTip, 0.018, 0.006)
			m.accent.addOrientedBox(leverTip, mhspcVec3{0.026, 0.010, 0.022}, yaw, 0.25, 0)
		}
	}
}

// mhspcBuildCornerBumpers builds perimeter rubber bumper rails and rounded corner guards.
func mhspcBuildCornerBumpers(m *mhspcMats, cartW, cartD, baseY float64, includeUpper bool, topY float64) {
	bh := 0.036
	bt := 0.022
	hx := cartW*0.5 + bt*0.5
	hz := cartD*0.5 + bt*0.5

	// Perimeter base bumper rails.
	m.rubber.addBox(mhspcVec3{0, baseY, hz}, mhspcVec3{cartW, bh, bt})
	m.rubber.addBox(mhspcVec3{0, baseY, -hz}, mhspcVec3{cartW, bh, bt})
	m.rubber.addBox(mhspcVec3{hx, baseY, 0}, mhspcVec3{bt, bh, cartD})
	m.rubber.addBox(mhspcVec3{-hx, baseY, 0}, mhspcVec3{bt, bh, cartD})

	// Rounded corner donut-style rubber bumpers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (cartW*0.5 + 0.006)
			cz := sz * (cartD*0.5 + 0.006)
			m.rubber.addCylinder(
				mhspcVec3{cx, baseY - bh*0.55, cz},
				mhspcVec3{cx, baseY + bh*0.55, cz},
				0.034, 0.034, 14, true, true,
			)
			if includeUpper {
				m.rubber.addCylinder(
					mhspcVec3{cx, topY - 0.022, cz},
					mhspcVec3{cx, topY + 0.022, cz},
					0.024, 0.024, 12, true, true,
				)
			}
		}
	}
}

// mhspcBuildDrawerContents populates an open supply drawer with dividers, vials, and tools.
func mhspcBuildDrawerContents(m *mhspcMats, style string, cx, baseY, cz, innerW, innerH, innerD float64, rng *mhspcRNG) {
	// Divider grid inside the drawer.
	divH := innerH * 0.65
	divY := baseY + divH*0.5 + 0.006
	m.plastic.addBox(mhspcVec3{cx, divY, cz}, mhspcVec3{0.007, divH, innerD - 0.012})
	m.plastic.addBox(mhspcVec3{cx - innerW*0.24, divY, cz}, mhspcVec3{0.007, divH, innerD - 0.012})
	m.plastic.addBox(mhspcVec3{cx + innerW*0.24, divY, cz}, mhspcVec3{0.007, divH, innerD - 0.012})
	m.plastic.addBox(mhspcVec3{cx, divY, cz}, mhspcVec3{innerW - 0.012, divH, 0.007})

	// Left compartment: color-coded medication vials (epinephrine / lidocaine / cryo ampoules).
	vialBaseY := baseY + 0.008
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			vx := cx - innerW*0.37 + float64(col)*0.036 + rng.rangeF(-0.003, 0.003)
			vz := cz + innerD*0.18 + float64(row)*0.044 + rng.rangeF(-0.003, 0.003)
			vh := innerH * (0.56 + rng.rangeF(0, 0.14))
			m.glass.addCylinder(
				mhspcVec3{vx, vialBaseY, vz},
				mhspcVec3{vx, vialBaseY + vh, vz},
				0.011, 0.011, 10, true, true,
			)
			// Vial cap.
			capMat := m.accent
			if style == "scifi" {
				capMat = m.ecg
			}
			capMat.addCylinder(
				mhspcVec3{vx, vialBaseY + vh, vz},
				mhspcVec3{vx, vialBaseY + vh + 0.010, vz},
				0.009, 0.009, 10, true, true,
			)
		}
	}

	// Center compartment: pre-filled syringes / auto-injectors.
	for i := 0; i < 3; i++ {
		sx := cx - innerW*0.12 + float64(i)*0.042
		sz := cz + innerD*0.15 + rng.rangeF(-0.012, 0.012)
		sy := vialBaseY + 0.012
		m.plastic.addCylinder(
			mhspcVec3{sx, sy, sz - 0.055},
			mhspcVec3{sx, sy, sz + 0.045},
			0.008, 0.008, 8, true, true,
		)
		m.chrome.addCylinder(
			mhspcVec3{sx, sy, sz + 0.045},
			mhspcVec3{sx, sy, sz + 0.082},
			0.0025, 0.002, 6, true, true,
		)
		m.accent.addBox(mhspcVec3{sx, sy, sz - 0.062}, mhspcVec3{0.020, 0.008, 0.010})
	}

	// Right compartment: sterile gauze packs and airway / surgical instruments.
	for i := 0; i < 2; i++ {
		px := cx + innerW*0.33
		pz := cz + innerD*0.16 + float64(i)*0.058
		m.plastic.addOrientedBox(
			mhspcVec3{px, vialBaseY + 0.014, pz},
			mhspcVec3{0.095, 0.022, 0.046},
			rng.rangeF(-0.08, 0.08), 0, 0,
		)
	}
	// Stainless forceps lying across the front-center tray.
	m.chrome.addBeam(
		mhspcVec3{cx + innerW*0.04, vialBaseY + 0.012, cz + innerD*0.32},
		mhspcVec3{cx + innerW*0.21, vialBaseY + 0.012, cz + innerD*0.14},
		0.010, 0.005,
	)
}

// mhspcBuildDefibrillator builds the cardiac defibrillator monitor with glowing ECG trace and paddles.
func mhspcBuildDefibrillator(m *mhspcMats, style string, cx, baseY, cz float64, scale float64) {
	w := 0.34 * scale
	h := 0.25 * scale
	d := 0.23 * scale

	// Main defibrillator housing.
	m.plastic.addBox(mhspcVec3{cx, baseY + h*0.5, cz}, mhspcVec3{w, h, d})
	// Top beveled brow and carry handle.
	m.plastic.addBox(mhspcVec3{cx, baseY + h + 0.010*scale, cz - 0.01*scale}, mhspcVec3{w * 0.94, 0.020 * scale, d * 0.88})
	handleH := 0.045 * scale
	m.chrome.addCylinder(
		mhspcVec3{cx - w*0.24, baseY + h + 0.016*scale, cz},
		mhspcVec3{cx - w*0.24, baseY + h + handleH, cz},
		0.008*scale, 0.008*scale, 8, true, true,
	)
	m.chrome.addCylinder(
		mhspcVec3{cx + w*0.24, baseY + h + 0.016*scale, cz},
		mhspcVec3{cx + w*0.24, baseY + h + handleH, cz},
		0.008*scale, 0.008*scale, 8, true, true,
	)
	m.rubber.addCylinder(
		mhspcVec3{cx - w*0.26, baseY + h + handleH, cz},
		mhspcVec3{cx + w*0.26, baseY + h + handleH, cz},
		0.011*scale, 0.011*scale, 10, true, true,
	)

	// Recessed monitor bezel & dark glass screen on front (+Z) face.
	scrW := w * 0.62
	scrH := h * 0.62
	scrX := cx - w*0.13
	scrY := baseY + h*0.55
	frontZ := cz + d*0.5

	m.rubber.addBox(mhspcVec3{scrX, scrY, frontZ + 0.004*scale}, mhspcVec3{scrW + 0.016*scale, scrH + 0.016*scale, 0.010 * scale})
	m.glass.addBox(mhspcVec3{scrX, scrY, frontZ + 0.009*scale}, mhspcVec3{scrW, scrH, 0.004 * scale})

	// 3D glowing ECG P-QRS-T cardiac waveform trace across screen.
	ecgZ := frontZ + 0.013*scale
	ecgPts := []mhspcVec3{
		{scrX - scrW*0.44, scrY - scrH*0.04, ecgZ},
		{scrX - scrW*0.32, scrY - scrH*0.04, ecgZ},
		{scrX - scrW*0.27, scrY + scrH*0.05, ecgZ}, // P wave
		{scrX - scrW*0.22, scrY - scrH*0.04, ecgZ},
		{scrX - scrW*0.17, scrY - scrH*0.14, ecgZ}, // Q dip
		{scrX - scrW*0.12, scrY + scrH*0.34, ecgZ}, // R spike
		{scrX - scrW*0.07, scrY - scrH*0.22, ecgZ}, // S dip
		{scrX - scrW*0.01, scrY - scrH*0.04, ecgZ},
		{scrX + scrW*0.06, scrY + scrH*0.11, ecgZ}, // T wave
		{scrX + scrW*0.13, scrY - scrH*0.04, ecgZ},
		{scrX + scrW*0.22, scrY - scrH*0.04, ecgZ},
		{scrX + scrW*0.27, scrY + scrH*0.28, ecgZ}, // Second R spike
		{scrX + scrW*0.32, scrY - scrH*0.16, ecgZ},
		{scrX + scrW*0.38, scrY - scrH*0.04, ecgZ},
		{scrX + scrW*0.44, scrY - scrH*0.04, ecgZ},
	}
	m.ecg.addPolylineTube(ecgPts, 0.0038*scale, 6)

	// Secondary SpO2 plethysmograph bar and HR readout blocks on upper-right of screen.
	m.ecg.addBox(mhspcVec3{scrX + scrW*0.28, scrY + scrH*0.34, ecgZ}, mhspcVec3{scrW * 0.28, 0.014 * scale, 0.004 * scale})
	m.ecg.addBox(mhspcVec3{scrX - scrW*0.26, scrY - scrH*0.32, ecgZ}, mhspcVec3{scrW * 0.36, 0.008 * scale, 0.004 * scale})

	// Right-side control panel: rotary joule selector dial, shock button, status LEDs.
	ctrlX := cx + w*0.33
	m.chrome.addCylinder(
		mhspcVec3{ctrlX, baseY + h*0.66, frontZ},
		mhspcVec3{ctrlX, baseY + h*0.66, frontZ + 0.022*scale},
		0.022*scale, 0.020*scale, 14, true, true,
	)
	m.rubber.addBox(mhspcVec3{ctrlX, baseY + h*0.66, frontZ + 0.024*scale}, mhspcVec3{0.007 * scale, 0.032 * scale, 0.006 * scale})

	// Charge & Shock tactile buttons.
	m.accent.addBox(mhspcVec3{ctrlX, baseY + h*0.38, frontZ + 0.008*scale}, mhspcVec3{0.044 * scale, 0.026 * scale, 0.012 * scale})
	m.led.addBox(mhspcVec3{ctrlX, baseY + h*0.21, frontZ + 0.008*scale}, mhspcVec3{0.044 * scale, 0.018 * scale, 0.010 * scale})
	// Row of 3 status LEDs below screen.
	for i := 0; i < 3; i++ {
		lx := scrX - scrW*0.35 + float64(i)*0.028*scale
		m.led.addCylinder(
			mhspcVec3{lx, baseY + h*0.14, frontZ},
			mhspcVec3{lx, baseY + h*0.14, frontZ + 0.009*scale},
			0.006*scale, 0.006*scale, 8, true, true,
		)
	}

	// External defibrillator paddles docked in side holsters (for crash & scifi styles).
	if style != "surgical" {
		for _, side := range []float64{-1, 1} {
			px := cx + side*(w*0.5+0.026*scale)
			py := baseY + h*0.54
			pz := cz + 0.01*scale
			// Holster cradle pocket.
			m.plastic.addBox(mhspcVec3{px - side*0.006*scale, py - 0.03*scale, pz}, mhspcVec3{0.034 * scale, 0.09 * scale, 0.11 * scale})
			// Stainless electrode contact plate.
			m.chrome.addBox(mhspcVec3{px + side*0.012*scale, py, pz}, mhspcVec3{0.010 * scale, 0.095 * scale, 0.072 * scale})
			// Molded paddle guard & ergonomic rubber handle.
			m.plastic.addBox(mhspcVec3{px + side*0.024*scale, py, pz}, mhspcVec3{0.018 * scale, 0.088 * scale, 0.068 * scale})
			m.rubber.addBox(mhspcVec3{px + side*0.048*scale, py + 0.006*scale, pz}, mhspcVec3{0.024 * scale, 0.072 * scale, 0.026 * scale})
			// Thumb discharge button.
			m.accent.addBox(mhspcVec3{px + side*0.048*scale, py + 0.045*scale, pz}, mhspcVec3{0.016 * scale, 0.012 * scale, 0.016 * scale})

			// Coiled cord loop connecting paddle back to defibrillator side.
			cordPts := []mhspcVec3{
				{px + side*0.030*scale, py - 0.048*scale, pz},
				{px + side*0.042*scale, py - 0.088*scale, pz - 0.02*scale},
				{px + side*0.020*scale, py - 0.105*scale, pz - 0.05*scale},
				{cx + side*(w*0.48), baseY + 0.03*scale, cz - 0.04*scale},
			}
			m.rubber.addPolylineTube(cordPts, 0.0055*scale, 6)
		}
	}
}

// mhspcBuildOxygenCylinder builds a green medical E-size oxygen tank with regulator & gauge.
func mhspcBuildOxygenCylinder(m *mhspcMats, cx, baseY, cz, tankH, tankR float64, sideSign float64) {
	bodyH := tankH * 0.78
	// Mounting collar brackets attached to cart side.
	for _, frac := range []float64{0.24, 0.66} {
		by := baseY + bodyH*frac
		m.chrome.addCylinder(
			mhspcVec3{cx, by - 0.012, cz},
			mhspcVec3{cx, by + 0.012, cz},
			tankR+0.007, tankR+0.007, 14, true, true,
		)
		m.chrome.addBox(
			mhspcVec3{cx - sideSign*(tankR+0.018), by, cz},
			mhspcVec3{0.036, 0.024, 0.042},
		)
	}
	// Bottom support cup.
	m.chrome.addCylinder(
		mhspcVec3{cx, baseY - 0.012, cz},
		mhspcVec3{cx, baseY + 0.018, cz},
		tankR+0.008, tankR+0.008, 14, true, true,
	)

	// Main green oxygen cylinder body and domed shoulder.
	m.oxygen.addCylinder(
		mhspcVec3{cx, baseY, cz},
		mhspcVec3{cx, baseY + bodyH, cz},
		tankR, tankR, 18, true, false,
	)
	m.oxygen.addSphere(mhspcVec3{cx, baseY + bodyH, cz}, tankR, tankR*0.95, tankR, 8, 16)

	// Neck valve, regulator block, pressure gauge, and flow knob.
	neckY := baseY + bodyH + tankR*0.85
	m.chrome.addCylinder(
		mhspcVec3{cx, neckY, cz},
		mhspcVec3{cx, neckY + 0.055, cz},
		tankR*0.32, tankR*0.28, 12, true, true,
	)
	m.chrome.addBox(mhspcVec3{cx, neckY + 0.068, cz}, mhspcVec3{0.044, 0.036, 0.038})
	// Pressure gauge dial facing +Z.
	m.chrome.addCylinder(
		mhspcVec3{cx, neckY + 0.070, cz + 0.018},
		mhspcVec3{cx, neckY + 0.070, cz + 0.034},
		0.020, 0.020, 12, true, true,
	)
	m.glass.addCylinder(
		mhspcVec3{cx, neckY + 0.070, cz + 0.033},
		mhspcVec3{cx, neckY + 0.070, cz + 0.037},
		0.017, 0.017, 12, true, true,
	)
	// Top green flowmeter handwheel.
	m.oxygen.addCylinder(
		mhspcVec3{cx, neckY + 0.092, cz},
		mhspcVec3{cx, neckY + 0.108, cz},
		0.022, 0.022, 10, true, true,
	)
}

// mhspcBuildSharpsBin builds a side-mounted crimson biohazard sharps disposal container.
func mhspcBuildSharpsBin(m *mhspcMats, cx, baseY, cz, sideSign float64) {
	binW := 0.105
	binH := 0.21
	binD := 0.16
	// Side wall mount bracket.
	m.chrome.addBox(mhspcVec3{cx - sideSign*(binW*0.5+0.012), baseY + binH*0.52, cz}, mhspcVec3{0.024, 0.11, 0.09})
	// Biohazard red container body.
	m.accent.addBox(mhspcVec3{cx, baseY + binH*0.5, cz}, mhspcVec3{binW, binH, binD})
	// White/gray safety lid with mail-slot drop chute.
	m.plastic.addBox(mhspcVec3{cx, baseY + binH + 0.014, cz}, mhspcVec3{binW + 0.012, 0.028, binD + 0.012})
	m.rubber.addBox(mhspcVec3{cx, baseY + binH + 0.028, cz}, mhspcVec3{binW * 0.65, 0.008, binD * 0.45})
	// Biohazard caution stripe band.
	m.plastic.addBox(mhspcVec3{cx + sideSign*(binW*0.5+0.002), baseY + binH*0.58, cz}, mhspcVec3{0.004, 0.042, binD * 0.72})
}

// mhspcBuildIVPole builds a telescoping stainless IV pole with twin hooks and hanging saline bag.
func mhspcBuildIVPole(m *mhspcMats, style string, px, baseY, topY, pz float64) {
	// Mounting clamp collar at cart frame.
	m.chrome.addCylinder(
		mhspcVec3{px, baseY, pz},
		mhspcVec3{px, baseY + 0.06, pz},
		0.018, 0.018, 10, true, true,
	)
	midY := baseY + (topY-baseY)*0.52
	// Lower thicker tube, locking collar, upper telescoping rod.
	m.chrome.addCylinder(
		mhspcVec3{px, baseY + 0.05, pz},
		mhspcVec3{px, midY, pz},
		0.012, 0.012, 12, true, true,
	)
	m.rubber.addCylinder(
		mhspcVec3{px, midY - 0.018, pz},
		mhspcVec3{px, midY + 0.018, pz},
		0.017, 0.017, 12, true, true,
	)
	m.chrome.addCylinder(
		mhspcVec3{px, midY + 0.015, pz},
		mhspcVec3{px, topY - 0.02, pz},
		0.0085, 0.0085, 10, true, true,
	)

	// Twin curved ram's-horn hooks at the top.
	hookY := topY - 0.02
	for _, side := range []float64{-1, 1} {
		hookPts := []mhspcVec3{
			{px, hookY, pz},
			{px + side*0.042, hookY + 0.018, pz},
			{px + side*0.068, hookY + 0.004, pz},
			{px + side*0.060, hookY - 0.018, pz},
		}
		m.chrome.addPolylineTube(hookPts, 0.0042, 8)
	}

	// Hanging IV saline / plasma bag on the +X hook.
	bagX := px + 0.060
	bagTop := hookY - 0.018
	bagH := 0.145
	m.chrome.addCylinder(
		mhspcVec3{bagX, bagTop - 0.018, pz},
		mhspcVec3{bagX, bagTop, pz},
		0.0025, 0.0025, 6, true, true,
	)
	bagMat := m.glass
	m.plastic.addBox(mhspcVec3{bagX, bagTop - 0.022, pz}, mhspcVec3{0.062, 0.014, 0.014})
	bagMat.addBox(mhspcVec3{bagX, bagTop - 0.028 - bagH*0.5, pz}, mhspcVec3{0.072, bagH, 0.032})
	if style == "scifi" {
		m.ecg.addBox(mhspcVec3{bagX, bagTop - 0.028 - bagH*0.5, pz}, mhspcVec3{0.052, bagH * 0.72, 0.036})
	} else {
		m.plastic.addBox(mhspcVec3{bagX, bagTop - 0.028 - bagH*0.35, pz + 0.017}, mhspcVec3{0.048, 0.048, 0.003})
	}
	// Drip chamber and IV tubing descending toward cart worktop.
	dripTop := bagTop - 0.028 - bagH
	m.plastic.addCylinder(
		mhspcVec3{bagX, dripTop - 0.045, pz},
		mhspcVec3{bagX, dripTop, pz},
		0.007, 0.007, 8, true, true,
	)
	tubePts := []mhspcVec3{
		{bagX, dripTop - 0.045, pz},
		{bagX + 0.012, dripTop - 0.14, pz + 0.015},
		{bagX - 0.025, dripTop - 0.24, pz + 0.022},
		{px + 0.015, baseY + 0.16, pz + 0.010},
	}
	m.plastic.addPolylineTube(tubePts, 0.0032, 6)
}

// ---------------------------------------------------------------------------
// Style 1: Crash Cart (ER Emergency Defibrillator Cart)
// ---------------------------------------------------------------------------

func mhspcBuildCrashCart(m *mhspcMats, opts mhspcOptions, rng *mhspcRNG) {
	cartW := 0.68
	cartD := 0.50
	deckY := 0.145
	topY := 0.96

	// 4 locking swivel casters + corner rubber bumpers.
	mhspcBuildCasters(m, opts.Style, cartW*0.40, cartD*0.38, deckY, rng)
	mhspcBuildCornerBumpers(m, cartW, cartD, deckY+0.020, true, topY-0.02)

	// Main steel cabinet enclosure (back, sides, top, bottom; open front for drawer bay).
	wallT := 0.024
	cabH := topY - deckY
	cabMidY := deckY + cabH*0.5
	m.body.addBox(mhspcVec3{0, deckY + wallT*0.5, 0}, mhspcVec3{cartW, wallT, cartD})
	m.body.addBox(mhspcVec3{0, topY - wallT*0.5, 0}, mhspcVec3{cartW, wallT, cartD})
	m.body.addBox(mhspcVec3{0, cabMidY, -cartD*0.5 + wallT*0.5}, mhspcVec3{cartW, cabH, wallT})
	m.body.addBox(mhspcVec3{-cartW*0.5 + wallT*0.5, cabMidY, 0}, mhspcVec3{wallT, cabH, cartD})
	m.body.addBox(mhspcVec3{cartW*0.5 - wallT*0.5, cabMidY, 0}, mhspcVec3{wallT, cabH, cartD})

	// Molded ABS worktop with 3-sided spill guard rim.
	m.plastic.addBox(mhspcVec3{0, topY + 0.014, 0}, mhspcVec3{cartW + 0.024, 0.028, cartD + 0.024})
	rimH := 0.036
	rimY := topY + 0.028 + rimH*0.5
	m.plastic.addBox(mhspcVec3{0, rimY, -cartD*0.5 - 0.002}, mhspcVec3{cartW + 0.024, rimH, 0.020})
	m.plastic.addBox(mhspcVec3{-cartW*0.5 - 0.002, rimY, 0}, mhspcVec3{0.020, rimH, cartD + 0.024})
	m.plastic.addBox(mhspcVec3{cartW*0.5 + 0.002, rimY, 0}, mhspcVec3{0.020, rimH, cartD + 0.024})

	// 5 graduated supply drawers (top-to-bottom heights summing to interior bay).
	drawerHeights := []float64{0.105, 0.115, 0.135, 0.155, 0.220}
	innerW := cartW - wallT*2 - 0.010
	drawerD := cartD - wallT - 0.024
	gap := 0.008
	curY := topY - wallT - 0.008

	for i, dh := range drawerHeights {
		dy := curY - dh*0.5
		curY -= dh + gap

		pullZ := 0.0
		if i == 1 {
			pullZ = opts.Open * 0.24
		}
		frontZ := cartD*0.5 + pullZ

		// Drawer front panel with recessed label holder & chrome pull handle.
		m.body.addBox(mhspcVec3{0, dy, frontZ - 0.008}, mhspcVec3{innerW, dh - 0.004, 0.022})
		// Full-width chrome pull bar with standoffs.
		pullY := dy + dh*0.24
		m.chrome.addBox(mhspcVec3{0, pullY, frontZ + 0.022}, mhspcVec3{innerW * 0.78, 0.012, 0.010})
		for _, sx := range []float64{-1, 1} {
			m.chrome.addBox(mhspcVec3{sx * innerW * 0.35, pullY, frontZ + 0.010}, mhspcVec3{0.014, 0.012, 0.020})
		}
		// Color-coded drawer label card bezel.
		m.plastic.addBox(mhspcVec3{0, dy - dh*0.18, frontZ + 0.005}, mhspcVec3{0.11, 0.024, 0.004})

		// If this is the active drawer and open > 0, build open hollow box & supplies.
		if i == 1 && opts.Open > 0.01 {
			boxD := drawerD
			boxCenterZ := frontZ - 0.018 - boxD*0.5
			boxH := dh - 0.016
			// Floor and side walls of drawer tray.
			m.plastic.addBox(mhspcVec3{0, dy - boxH*0.5 + 0.005, boxCenterZ}, mhspcVec3{innerW - 0.016, 0.010, boxD})
			m.plastic.addBox(mhspcVec3{-innerW*0.5 + 0.012, dy, boxCenterZ}, mhspcVec3{0.010, boxH, boxD})
			m.plastic.addBox(mhspcVec3{innerW*0.5 - 0.012, dy, boxCenterZ}, mhspcVec3{0.010, boxH, boxD})
			m.plastic.addBox(mhspcVec3{0, dy, boxCenterZ - boxD*0.5 + 0.006}, mhspcVec3{innerW - 0.016, boxH, 0.010})
			// Telescoping chrome drawer slide rails.
			for _, sx := range []float64{-1, 1} {
				m.chrome.addBox(mhspcVec3{sx * (innerW*0.5 - 0.004), dy, boxCenterZ + 0.03}, mhspcVec3{0.008, 0.022, boxD * 0.85})
			}
			mhspcBuildDrawerContents(m, opts.Style, 0, dy-boxH*0.5+0.008, boxCenterZ, innerW-0.032, boxH, boxD-0.020, rng)
		} else {
			// Recessed dark interior shadow face behind closed drawer front.
			m.rubber.addBox(mhspcVec3{0, dy, frontZ - 0.020}, mhspcVec3{innerW - 0.008, dh - 0.008, 0.010})
		}
	}

	// Central vertical chrome breakaway lock bar on right front edge.
	lockX := cartW*0.5 - 0.012
	m.chrome.addBox(mhspcVec3{lockX, cabMidY, cartD*0.5 + 0.008}, mhspcVec3{0.016, cabH - 0.04, 0.012})
	// Top pivot latch & red breakaway tamper seal.
	m.chrome.addBox(mhspcVec3{lockX, topY - 0.016, cartD*0.5 + 0.018}, mhspcVec3{0.026, 0.026, 0.022})
	m.accent.addBox(mhspcVec3{lockX, topY - 0.042, cartD*0.5 + 0.018}, mhspcVec3{0.014, 0.024, 0.014})

	// Left-side tubular push handle.
	hx := -cartW*0.5 - 0.068
	hy := topY - 0.035
	m.chrome.addCylinder(mhspcVec3{hx, hy, -cartD * 0.34}, mhspcVec3{-cartW * 0.5, hy, -cartD * 0.34}, 0.011, 0.011, 10, true, true)
	m.chrome.addCylinder(mhspcVec3{hx, hy, cartD * 0.34}, mhspcVec3{-cartW * 0.5, hy, cartD * 0.34}, 0.011, 0.011, 10, true, true)
	m.rubber.addCylinder(mhspcVec3{hx, hy, -cartD * 0.36}, mhspcVec3{hx, hy, cartD * 0.36}, 0.015, 0.015, 12, true, true)

	// Top cardiac defibrillator monitor & paddles.
	mhspcBuildDefibrillator(m, opts.Style, -0.05, topY+0.028, -0.02, 1.0)

	// Small glove box dispenser & clipboard on top-right worktop.
	m.plastic.addBox(mhspcVec3{0.23, topY + 0.065, -0.06}, mhspcVec3{0.11, 0.072, 0.21})
	m.accent.addBox(mhspcVec3{0.23, topY + 0.102, -0.06}, mhspcVec3{0.055, 0.006, 0.11})

	// Right-side green medical oxygen cylinder.
	mhspcBuildOxygenCylinder(m, cartW*0.5+0.068, deckY+0.06, -0.06, 0.64, 0.052, 1.0)

	// Left-side biohazard sharps disposal bin.
	mhspcBuildSharpsBin(m, -cartW*0.5-0.062, deckY+0.34, 0.04, -1.0)

	// Rear-left telescoping IV pole with hanging saline bag.
	mhspcBuildIVPole(m, opts.Style, -cartW*0.5-0.028, topY-0.18, 1.38, -cartD*0.42)
}

// ---------------------------------------------------------------------------
// Style 2: Surgical Instrument Tray Trolley (Operating Room Stainless Trolley)
// ---------------------------------------------------------------------------

func mhspcBuildSurgicalTrolley(m *mhspcMats, opts mhspcOptions, rng *mhspcRNG) {
	cartW := 0.72
	cartD := 0.50
	deckY := 0.140
	shelfY := 0.24
	topY := 0.90

	mhspcBuildCasters(m, opts.Style, cartW*0.42, cartD*0.40, deckY, rng)
	mhspcBuildCornerBumpers(m, cartW, cartD, deckY+0.016, false, topY)

	// 4 vertical brushed stainless corner posts.
	postR := 0.015
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cartW*0.5 - 0.022)
			pz := sz * (cartD*0.5 - 0.022)
			m.chrome.addCylinder(mhspcVec3{px, deckY, pz}, mhspcVec3{px, topY + 0.055, pz}, postR, postR, 12, true, true)
		}
	}

	// Lower stainless storage shelf with guard rails.
	m.body.addBox(mhspcVec3{0, shelfY, 0}, mhspcVec3{cartW - 0.02, 0.022, cartD - 0.02})
	railY := shelfY + 0.048
	m.chrome.addCylinder(mhspcVec3{-cartW*0.5 + 0.022, railY, -cartD*0.5 + 0.022}, mhspcVec3{cartW*0.5 - 0.022, railY, -cartD*0.5 + 0.022}, 0.006, 0.006, 8, true, true)
	m.chrome.addCylinder(mhspcVec3{-cartW*0.5 + 0.022, railY, -cartD*0.5 + 0.022}, mhspcVec3{-cartW*0.5 + 0.022, railY, cartD*0.5 - 0.022}, 0.006, 0.006, 8, true, true)
	m.chrome.addCylinder(mhspcVec3{cartW*0.5 - 0.022, railY, -cartD*0.5 + 0.022}, mhspcVec3{cartW*0.5 - 0.022, railY, cartD*0.5 - 0.022}, 0.006, 0.006, 8, true, true)

	// Folded sterile surgical wrap packs & stainless kidney basin on lower shelf.
	m.accent.addBox(mhspcVec3{-0.16, shelfY + 0.046, 0.02}, mhspcVec3{0.24, 0.068, 0.28})
	m.plastic.addBox(mhspcVec3{-0.16, shelfY + 0.098, 0.02}, mhspcVec3{0.20, 0.036, 0.24})
	m.chrome.addCylinder(mhspcVec3{0.16, shelfY + 0.012, 0.04}, mhspcVec3{0.16, shelfY + 0.068, 0.04}, 0.075, 0.092, 16, true, true)
	m.chrome.addCylinder(mhspcVec3{0.16, shelfY + 0.012, -0.14}, mhspcVec3{0.16, shelfY + 0.056, -0.14}, 0.052, 0.064, 14, true, true)

	// Under-counter suspended 2-drawer stainless instrument cabinet.
	cabTop := topY - 0.014
	cabBot := topY - 0.29
	cabH := cabTop - cabBot
	cabMidY := (cabTop + cabBot) * 0.5
	cabW := cartW - 0.06
	cabD := cartD - 0.05
	m.body.addBox(mhspcVec3{0, cabMidY, -cabD*0.5 + 0.010}, mhspcVec3{cabW, cabH, 0.020})
	m.body.addBox(mhspcVec3{-cabW*0.5 + 0.010, cabMidY, 0}, mhspcVec3{0.020, cabH, cabD})
	m.body.addBox(mhspcVec3{cabW*0.5 - 0.010, cabMidY, 0}, mhspcVec3{0.020, cabH, cabD})
	m.body.addBox(mhspcVec3{0, cabBot + 0.010, 0}, mhspcVec3{cabW, 0.020, cabD})

	// 2 drawers with chrome pulls and central lock bar.
	dh := (cabH - 0.030) * 0.5
	innerW := cabW - 0.044
	for i := 0; i < 2; i++ {
		dy := cabTop - 0.010 - dh*0.5 - float64(i)*(dh+0.008)
		pullZ := 0.0
		if i == 0 {
			pullZ = opts.Open * 0.22
		}
		frontZ := cabD*0.5 + pullZ
		m.body.addBox(mhspcVec3{0, dy, frontZ - 0.008}, mhspcVec3{innerW, dh - 0.004, 0.020})
		m.chrome.addBox(mhspcVec3{0, dy + dh*0.18, frontZ + 0.020}, mhspcVec3{innerW * 0.65, 0.011, 0.009})
		for _, sx := range []float64{-1, 1} {
			m.chrome.addBox(mhspcVec3{sx * innerW * 0.28, dy + dh*0.18, frontZ + 0.009}, mhspcVec3{0.012, 0.011, 0.018})
		}
		if i == 0 && opts.Open > 0.01 {
			boxD := cabD - 0.036
			boxCenterZ := frontZ - 0.016 - boxD*0.5
			boxH := dh - 0.016
			m.chrome.addBox(mhspcVec3{0, dy - boxH*0.5 + 0.004, boxCenterZ}, mhspcVec3{innerW - 0.014, 0.008, boxD})
			m.chrome.addBox(mhspcVec3{-innerW*0.5 + 0.010, dy, boxCenterZ}, mhspcVec3{0.008, boxH, boxD})
			m.chrome.addBox(mhspcVec3{innerW*0.5 - 0.010, dy, boxCenterZ}, mhspcVec3{0.008, boxH, boxD})
			mhspcBuildDrawerContents(m, opts.Style, 0, dy-boxH*0.5+0.006, boxCenterZ, innerW-0.028, boxH, boxD-0.018, rng)
		}
	}
	// Central lock bar on right of drawer bank.
	m.chrome.addBox(mhspcVec3{cabW*0.5 - 0.008, cabMidY, cabD*0.5 + 0.008}, mhspcVec3{0.014, cabH - 0.02, 0.010})

	// Top rolled stainless worktop + sterile surgical blue drape + perimeter guard rails.
	m.body.addBox(mhspcVec3{0, topY, 0}, mhspcVec3{cartW, 0.024, cartD})
	m.accent.addBox(mhspcVec3{-0.06, topY + 0.016, 0.02}, mhspcVec3{cartW * 0.68, 0.008, cartD * 0.78})
	topRailY := topY + 0.052
	m.chrome.addCylinder(mhspcVec3{-cartW*0.5 + 0.022, topRailY, -cartD*0.5 + 0.022}, mhspcVec3{cartW*0.5 - 0.022, topRailY, -cartD*0.5 + 0.022}, 0.007, 0.007, 8, true, true)
	m.chrome.addCylinder(mhspcVec3{-cartW*0.5 + 0.022, topRailY, -cartD*0.5 + 0.022}, mhspcVec3{-cartW*0.5 + 0.022, topRailY, cartD*0.5 - 0.022}, 0.007, 0.007, 8, true, true)
	m.chrome.addCylinder(mhspcVec3{cartW*0.5 - 0.022, topRailY, -cartD*0.5 + 0.022}, mhspcVec3{cartW*0.5 - 0.022, topRailY, cartD*0.5 - 0.022}, 0.007, 0.007, 8, true, true)

	// Mayo stainless surgical instrument tray with scalpels, clamps, scissors & medicine cups.
	trayX, trayY, trayZ := -0.10, topY+0.026, 0.03
	trayW, trayD := 0.34, 0.24
	m.chrome.addBox(mhspcVec3{trayX, trayY, trayZ}, mhspcVec3{trayW, 0.008, trayD})
	m.chrome.addBox(mhspcVec3{trayX, trayY + 0.012, trayZ + trayD*0.5}, mhspcVec3{trayW, 0.018, 0.006})
	m.chrome.addBox(mhspcVec3{trayX, trayY + 0.012, trayZ - trayD*0.5}, mhspcVec3{trayW, 0.018, 0.006})
	m.chrome.addBox(mhspcVec3{trayX - trayW*0.5, trayY + 0.012, trayZ}, mhspcVec3{0.006, 0.018, trayD})
	m.chrome.addBox(mhspcVec3{trayX + trayW*0.5, trayY + 0.012, trayZ}, mhspcVec3{0.006, 0.018, trayD})

	// Row of 6 surgical instruments (scalpels, forceps, hemostat clamps) on the tray.
	for i := 0; i < 6; i++ {
		ix := trayX - trayW*0.36 + float64(i)*0.048
		iz := trayZ + rng.rangeF(-0.014, 0.014)
		yaw := rng.rangeF(-0.07, 0.07)
		m.chrome.addOrientedBox(mhspcVec3{ix, trayY + 0.010, iz}, mhspcVec3{0.009, 0.004, 0.165}, yaw, 0, 0)
		if i%2 == 0 {
			// Finger rings on surgical scissors/hemostats.
			m.chrome.addCylinder(mhspcVec3{ix - 0.008, trayY + 0.008, iz + 0.078}, mhspcVec3{ix - 0.008, trayY + 0.013, iz + 0.078}, 0.009, 0.009, 8, true, true)
			m.chrome.addCylinder(mhspcVec3{ix + 0.008, trayY + 0.008, iz + 0.078}, mhspcVec3{ix + 0.008, trayY + 0.013, iz + 0.078}, 0.009, 0.009, 8, true, true)
		}
	}
	// Stainless medicine cups.
	m.chrome.addCylinder(mhspcVec3{trayX + 0.11, trayY + 0.004, trayZ - 0.055}, mhspcVec3{trayX + 0.11, trayY + 0.044, trayZ - 0.055}, 0.022, 0.028, 12, true, true)
	m.glass.addCylinder(mhspcVec3{trayX + 0.11, trayY + 0.004, trayZ + 0.055}, mhspcVec3{trayX + 0.11, trayY + 0.058, trayZ + 0.055}, 0.018, 0.018, 12, true, true)

	// Compact vital-signs ECG monitor on rear-right articulated post.
	m.chrome.addCylinder(mhspcVec3{0.23, topY + 0.012, -0.14}, mhspcVec3{0.23, topY + 0.12, -0.14}, 0.014, 0.014, 10, true, true)
	mhspcBuildDefibrillator(m, opts.Style, 0.21, topY+0.11, -0.11, 0.72)

	// Side accessories: left sharps bin, right compact backup oxygen cylinder, rear-left IV pole.
	mhspcBuildSharpsBin(m, -cartW*0.5-0.062, shelfY+0.26, 0.02, -1.0)
	mhspcBuildOxygenCylinder(m, cartW*0.5+0.062, deckY+0.06, -0.08, 0.56, 0.046, 1.0)
	mhspcBuildIVPole(m, opts.Style, -cartW*0.5-0.026, topY-0.14, 1.38, -cartD*0.42)
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Automated Med-Drone Supply Cart
// ---------------------------------------------------------------------------

func mhspcBuildScifiMedCart(m *mhspcMats, opts mhspcOptions, rng *mhspcRNG) {
	cartW := 0.70
	cartD := 0.52
	deckY := 0.145
	topY := 0.94

	// Shrouded omni-casters & futuristic corner shock bumpers.
	mhspcBuildCasters(m, opts.Style, cartW*0.40, cartD*0.38, deckY, rng)
	mhspcBuildCornerBumpers(m, cartW, cartD, deckY+0.022, true, topY-0.02)

	// Faceted white/titanium modular med-bay chassis.
	cabH := topY - deckY
	cabMidY := deckY + cabH*0.5
	wallT := 0.028
	m.body.addBox(mhspcVec3{0, deckY + wallT*0.5, 0}, mhspcVec3{cartW, wallT, cartD})
	m.body.addBox(mhspcVec3{0, topY - wallT*0.5, 0}, mhspcVec3{cartW + 0.02, wallT, cartD + 0.02})
	m.body.addBox(mhspcVec3{0, cabMidY, -cartD*0.5 + wallT*0.5}, mhspcVec3{cartW, cabH, wallT})
	m.body.addBox(mhspcVec3{-cartW*0.5 + wallT*0.5, cabMidY, 0}, mhspcVec3{wallT, cabH, cartD})
	m.body.addBox(mhspcVec3{cartW*0.5 - wallT*0.5, cabMidY, 0}, mhspcVec3{wallT, cabH, cartD})

	// Chamfered side armor panels with illuminated cyan status strips.
	for _, sx := range []float64{-1, 1} {
		m.plastic.addBox(mhspcVec3{sx * (cartW*0.5 + 0.010), cabMidY, 0}, mhspcVec3{0.014, cabH * 0.72, cartD * 0.76})
		m.led.addBox(mhspcVec3{sx * (cartW*0.5 + 0.018), cabMidY + 0.14, 0}, mhspcVec3{0.008, 0.018, cartD * 0.64})
		m.led.addBox(mhspcVec3{sx * (cartW*0.5 + 0.018), cabMidY - 0.18, 0}, mhspcVec3{0.008, 0.014, cartD * 0.56})
	}

	// 4 smart-lock modular supply drawers with glowing status strips.
	drawerHeights := []float64{0.125, 0.145, 0.175, 0.245}
	innerW := cartW - wallT*2 - 0.012
	drawerD := cartD - wallT - 0.024
	gap := 0.012
	curY := topY - wallT - 0.010

	for i, dh := range drawerHeights {
		dy := curY - dh*0.5
		curY -= dh + gap

		pullZ := 0.0
		if i == 1 {
			pullZ = opts.Open * 0.24
		}
		frontZ := cartD*0.5 + pullZ

		// Beveled drawer face.
		m.body.addBox(mhspcVec3{0, dy, frontZ - 0.008}, mhspcVec3{innerW, dh - 0.006, 0.024})
		// Recessed horizontal chrome grip & glowing biometric lock strip.
		m.chrome.addBox(mhspcVec3{0, dy + dh*0.22, frontZ + 0.016}, mhspcVec3{innerW * 0.72, 0.012, 0.014})
		m.led.addBox(mhspcVec3{-innerW * 0.28, dy - dh*0.18, frontZ + 0.006}, mhspcVec3{0.10, 0.010, 0.006})
		m.plastic.addBox(mhspcVec3{innerW * 0.22, dy - dh*0.18, frontZ + 0.006}, mhspcVec3{0.12, 0.016, 0.006})

		if i == 1 && opts.Open > 0.01 {
			boxD := drawerD
			boxCenterZ := frontZ - 0.018 - boxD*0.5
			boxH := dh - 0.018
			m.plastic.addBox(mhspcVec3{0, dy - boxH*0.5 + 0.005, boxCenterZ}, mhspcVec3{innerW - 0.016, 0.010, boxD})
			m.plastic.addBox(mhspcVec3{-innerW*0.5 + 0.012, dy, boxCenterZ}, mhspcVec3{0.010, boxH, boxD})
			m.plastic.addBox(mhspcVec3{innerW*0.5 - 0.012, dy, boxCenterZ}, mhspcVec3{0.010, boxH, boxD})
			m.plastic.addBox(mhspcVec3{0, dy, boxCenterZ - boxD*0.5 + 0.006}, mhspcVec3{innerW - 0.016, boxH, 0.010})
			mhspcBuildDrawerContents(m, opts.Style, 0, dy-boxH*0.5+0.008, boxCenterZ, innerW-0.032, boxH, boxD-0.020, rng)
		} else {
			m.rubber.addBox(mhspcVec3{0, dy, frontZ - 0.020}, mhspcVec3{innerW - 0.008, dh - 0.008, 0.010})
		}
	}

	// Vertical electronic central lock spine on right front edge.
	lockX := cartW*0.5 - 0.014
	m.chrome.addBox(mhspcVec3{lockX, cabMidY, cartD*0.5 + 0.010}, mhspcVec3{0.018, cabH - 0.04, 0.014})
	m.led.addBox(mhspcVec3{lockX, topY - 0.045, cartD*0.5 + 0.019}, mhspcVec3{0.012, 0.042, 0.008})

	// Top molded bio-bay deck with illuminated perimeter trim.
	m.plastic.addBox(mhspcVec3{0, topY + 0.016, 0}, mhspcVec3{cartW + 0.03, 0.030, cartD + 0.03})
	m.led.addBox(mhspcVec3{0, topY + 0.018, cartD*0.5 + 0.017}, mhspcVec3{cartW * 0.80, 0.008, 0.006})

	// Sleek cardiac bio-monitor & pulse defibrillator console on top deck.
	mhspcBuildDefibrillator(m, opts.Style, -0.04, topY+0.032, -0.02, 0.96)

	// Docking pad on top-right for autonomous med-scanner drone puck.
	m.plastic.addCylinder(mhspcVec3{0.23, topY + 0.032, 0.04}, mhspcVec3{0.23, topY + 0.050, 0.04}, 0.072, 0.068, 16, true, true)
	m.body.addCylinder(mhspcVec3{0.23, topY + 0.050, 0.04}, mhspcVec3{0.23, topY + 0.088, 0.04}, 0.058, 0.046, 16, true, true)
	m.glass.addSphere(mhspcVec3{0.23, topY + 0.088, 0.04}, 0.034, 0.020, 0.034, 6, 12)
	m.led.addCylinder(mhspcVec3{0.23, topY + 0.058, 0.04}, mhspcVec3{0.23, topY + 0.066, 0.04}, 0.060, 0.060, 16, false, false)

	// Armored cryo-O2 cylinder on right, sealed bio-disposal pod on left, overhead IV gantry at rear-left.
	mhspcBuildOxygenCylinder(m, cartW*0.5+0.072, deckY+0.06, -0.04, 0.64, 0.052, 1.0)
	mhspcBuildSharpsBin(m, -cartW*0.5-0.066, deckY+0.34, 0.04, -1.0)
	mhspcBuildIVPole(m, opts.Style, -cartW*0.5-0.028, topY-0.16, 1.38, -cartD*0.42)
}

// ---------------------------------------------------------------------------
// Material Palettes & Scene Assembly
// ---------------------------------------------------------------------------

type mhspcPalette struct {
	bodyColor    math3d.Vec4
	bodyMetal    float32
	bodyRough    float32
	accentColor  math3d.Vec4
	plasticColor math3d.Vec4
	oxygenColor  math3d.Vec4
	ecgLitColor  math3d.Vec4
	ecgEmissive  math3d.Vec3
	ledLitColor  math3d.Vec4
	ledEmissive  math3d.Vec3
}

func mhspcResolvePalette(style, material string) mhspcPalette {
	p := mhspcPalette{
		bodyColor:    math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.12, W: 1.0}, // ER crash cart crimson red
		bodyMetal:    0.26,
		bodyRough:    0.34,
		accentColor:  math3d.Vec4{X: 0.84, Y: 0.14, Z: 0.12, W: 1.0}, // Biohazard red
		plasticColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0}, // Clinical light-gray ABS
		oxygenColor:  math3d.Vec4{X: 0.10, Y: 0.52, Z: 0.24, W: 1.0}, // Medical oxygen green
		ecgLitColor:  math3d.Vec4{X: 0.18, Y: 1.00, Z: 0.44, W: 1.0}, // Phosphor ECG emerald
		ecgEmissive:  math3d.Vec3{X: 0.15, Y: 1.10, Z: 0.40},
		ledLitColor:  math3d.Vec4{X: 1.00, Y: 0.64, Z: 0.12, W: 1.0}, // Warm amber alert LED
		ledEmissive:  math3d.Vec3{X: 1.00, Y: 0.58, Z: 0.08},
	}

	if style == "surgical" {
		p.accentColor = math3d.Vec4{X: 0.14, Y: 0.44, Z: 0.68, W: 1.0} // Sterile surgical blue drape
	} else if style == "scifi" {
		p.accentColor = math3d.Vec4{X: 0.12, Y: 0.42, Z: 0.86, W: 1.0} // Med-bay cobalt accent
		p.ledLitColor = math3d.Vec4{X: 0.16, Y: 0.88, Z: 1.00, W: 1.0} // Sci-fi cyan strip
		p.ledEmissive = math3d.Vec3{X: 0.12, Y: 0.92, Z: 1.15}
	}

	switch material {
	case "er-red":
		p.bodyColor = math3d.Vec4{X: 0.78, Y: 0.11, Z: 0.12, W: 1.0}
		p.bodyMetal = 0.26
		p.bodyRough = 0.34
	case "stainless":
		p.bodyColor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0}
		p.bodyMetal = 0.90
		p.bodyRough = 0.24
	case "scifi-white":
		p.bodyColor = math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1.0}
		p.bodyMetal = 0.18
		p.bodyRough = 0.22
		p.plasticColor = math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.30, W: 1.0}
	case "icu-blue":
		p.bodyColor = math3d.Vec4{X: 0.15, Y: 0.46, Z: 0.72, W: 1.0}
		p.bodyMetal = 0.24
		p.bodyRough = 0.34
	case "worn":
		p.bodyColor = math3d.Vec4{X: 0.56, Y: 0.20, Z: 0.19, W: 1.0}
		p.bodyMetal = 0.32
		p.bodyRough = 0.68
		p.plasticColor = math3d.Vec4{X: 0.72, Y: 0.71, Z: 0.66, W: 1.0}
	}

	return p
}

func mhspcBuildGeometry(opts mhspcOptions) *mhspcMats {
	mats := mhspcNewMats()
	rng := mhspcNewRNG(opts.Seed)
	switch opts.Style {
	case "surgical":
		mhspcBuildSurgicalTrolley(mats, opts, rng)
	case "scifi":
		mhspcBuildScifiMedCart(mats, opts, rng)
	default:
		mhspcBuildCrashCart(mats, opts, rng)
	}
	return mats
}

func mhspcBuildScene(opts mhspcOptions) (*scenemodel.Built, mhspcReport, error) {
	if opts.Material == "" {
		opts.Material = mhspcDefaultMaterialForStyle(opts.Style)
	}

	// Measure canonical closed envelope so pulling out a drawer extends naturally
	// without squashing the cabinet depth.
	closedOpts := opts
	closedOpts.Open = 0
	closedMats := mhspcBuildGeometry(closedOpts)
	refMin, refMax := mhspcComputeBounds(closedMats.all())

	mats := mhspcBuildGeometry(opts)
	mhspcApplyScaleAndGround(mats.all(), refMin, refMax, opts.Width, opts.Depth, opts.Height)

	pal := mhspcResolvePalette(opts.Style, opts.Material)

	ecgColor := math3d.Vec4{X: 0.08, Y: 0.22, Z: 0.14, W: 1.0}
	ecgEmissive := math3d.Vec3{}
	ledColor := math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1.0}
	ledEmissive := math3d.Vec3{}
	if opts.Lit {
		ecgColor = pal.ecgLitColor
		ecgEmissive = pal.ecgEmissive
		ledColor = pal.ledLitColor
		ledEmissive = pal.ledEmissive
	}

	type matDef struct {
		sub *mhspcSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.body,
			mat: scenemodel.Material{
				Name:      "hospitalcart_body",
				BaseColor: pal.bodyColor,
				Metallic:  pal.bodyMetal,
				Roughness: pal.bodyRough,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "hospitalcart_chrome",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.88, Z: 0.91, W: 1.0},
				Metallic:  0.95,
				Roughness: 0.16,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "hospitalcart_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.plastic,
			mat: scenemodel.Material{
				Name:      "hospitalcart_plastic",
				BaseColor: pal.plasticColor,
				Metallic:  0.04,
				Roughness: 0.44,
			},
		},
		{
			sub: mats.oxygen,
			mat: scenemodel.Material{
				Name:      "hospitalcart_oxygen",
				BaseColor: pal.oxygenColor,
				Metallic:  0.42,
				Roughness: 0.30,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "hospitalcart_accent",
				BaseColor: pal.accentColor,
				Metallic:  0.08,
				Roughness: 0.46,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "hospitalcart_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.22, W: 0.82},
				Metallic:  0.10,
				Roughness: 0.08,
			},
		},
		{
			sub: mats.ecg,
			mat: scenemodel.Material{
				Name:      "hospitalcart_ecg",
				BaseColor: ecgColor,
				Metallic:  0.04,
				Roughness: 0.18,
				Emissive:  ecgEmissive,
			},
		},
		{
			sub: mats.led,
			mat: scenemodel.Material{
				Name:      "hospitalcart_led",
				BaseColor: ledColor,
				Metallic:  0.06,
				Roughness: 0.18,
				Emissive:  ledEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.WithArea(md.sub.positions, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "hospitalcart_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mhspcReport{}, fmt.Errorf("gen mesh hospitalcart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mhspcComputeBounds(mats.all())

	rep := mhspcReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhspcCleanVec3(bMin),
		BoundsMax: mhspcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhspcWriteGLB(outPath string, opts mhspcOptions) (mhspcReport, error) {
	built, rep, err := mhspcBuildScene(opts)
	if err != nil {
		return mhspcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhspcReport{}, fmt.Errorf("gen mesh hospitalcart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhspcReport{}, fmt.Errorf("gen mesh hospitalcart: mkdir: %w", err)
	}
	if err := mhspcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhspcReport{}, fmt.Errorf("gen mesh hospitalcart: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mhspcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhospitalcart-*.tmp")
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
