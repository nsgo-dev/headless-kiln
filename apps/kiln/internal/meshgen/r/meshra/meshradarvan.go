package meshra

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
	mrdrvDefaultStyle   = "news"
	mrdrvDefaultWidth   = 2.3
	mrdrvDefaultDepth   = 6.4
	mrdrvDefaultHeight  = 3.6
	mrdrvDefaultAzimuth = 25.0
	mrdrvDefaultElev    = 30.0
	mrdrvDefaultLit     = true
	mrdrvDefaultSeed    = int64(1)

	mrdrvMinAzimuth = -180.0
	mrdrvMaxAzimuth = 180.0
	mrdrvMinElev    = 0.0
	mrdrvMaxElev    = 75.0
)

var MeshradarvanCommand = &clikit.Command{
	Name:    "meshradarvan",
	Summary: "Generate procedural mobile satellite broadcast news van, Doppler weather radar truck, and military EW telemetry command truck GLBs (news, weather, military)",
	Define:  mrdrvDefine,
}

type mrdrvOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Azimuth float64
	Elev    float64
	Lit     bool
	Seed    int64
}

type mrdrvReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Azimuth     float64    `json:"azimuth"`
	Elev        float64    `json:"elev"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mrdrvResult struct {
	clikit.Result
	mrdrvReport
}

func mrdrvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		azimuth float64
		elev    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrdrvDefaultStyle, "radar van `style`: news, weather, or military")
	fs.Float64Var(&width, "width", mrdrvDefaultWidth, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mrdrvDefaultDepth, "overall vehicle `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mrdrvDefaultHeight, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&azimuth, "yaw", mrdrvDefaultAzimuth, "radar dish `azimuth` rotation in degrees (-180..180)")
	fs.Float64Var(&elev, "elev", mrdrvDefaultElev, "radar dish `elevation` tilt in degrees (0..75)")
	fs.BoolVar(&lit, "lit", mrdrvDefaultLit, "enable glowing headlights, amber roof beacons, mast obstruction light, and dish transceiver LEDs")
	fs.Int64Var(&seed, "seed", mrdrvDefaultSeed, "deterministic PRNG `seed` for antenna, louver, and equipment detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh radarvan takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radarvan needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "news", "weather", "military":
		default:
			return clikit.Usagef("-style must be news, weather, or military, got %q", style)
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
		if math.IsNaN(azimuth) || math.IsInf(azimuth, 0) || azimuth < mrdrvMinAzimuth || azimuth > mrdrvMaxAzimuth {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mrdrvMinAzimuth, mrdrvMaxAzimuth, azimuth)
		}
		if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mrdrvMinElev || elev > mrdrvMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mrdrvMinElev, mrdrvMaxElev, elev)
		}

		opts := mrdrvOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Azimuth: azimuth,
			Elev:    elev,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mrdrvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdrvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshradarvan"},
			mrdrvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, azimuth=%.1f, elev=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Azimuth, rep.Elev, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mrdrvRNG struct {
	state uint64
}

func mrdrvNewRNG(seed int64) *mrdrvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mrdrvRNG{state: s}
}

func (r *mrdrvRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mrdrvRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrdrvRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mrdrvVec3 struct {
	x, y, z float64
}

func (v mrdrvVec3) add(o mrdrvVec3) mrdrvVec3 { return mrdrvVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrdrvVec3) sub(o mrdrvVec3) mrdrvVec3 { return mrdrvVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrdrvVec3) scale(s float64) mrdrvVec3 { return mrdrvVec3{v.x * s, v.y * s, v.z * s} }
func (v mrdrvVec3) dot(o mrdrvVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrdrvVec3) cross(o mrdrvVec3) mrdrvVec3 {
	return mrdrvVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mrdrvVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrdrvVec3) norm() mrdrvVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrdrvVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mrdrvOrthoBasis(d mrdrvVec3) (mrdrvVec3, mrdrvVec3) {
	ref := mrdrvVec3{0, 1, 0}
	if math.Abs(d.dot(ref)) > 0.92 {
		ref = mrdrvVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mrdrvRotateEuler(p mrdrvVec3, yaw, pitch, roll float64) mrdrvVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mrdrvVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

// mrdrvAimVec rotates a local vector where +Z is the boresight and +Y is up,
// applying elevation tilt upward around X then azimuth rotation around Y.
func mrdrvAimVec(p mrdrvVec3, azRad, elRad float64) mrdrvVec3 {
	// Pitch up around X: +Z tilts toward +Y (negative pitch in right-hand X rule).
	cp, sp := math.Cos(-elRad), math.Sin(-elRad)
	x1 := p.x
	y1 := p.y*cp - p.z*sp
	z1 := p.y*sp + p.z*cp

	cy, sy := math.Cos(azRad), math.Sin(azRad)
	return mrdrvVec3{
		x: x1*cy + z1*sy,
		y: y1,
		z: -x1*sy + z1*cy,
	}
}

func mrdrvCleanVec3(v [3]float64) [3]float64 {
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

type mrdrvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrdrvSubmesh) addVert(p, n mrdrvVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrdrvSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrdrvSubmesh) addQuad(p0, p1, p2, p3, n mrdrvVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mrdrvSubmesh) addBox(center, size mrdrvVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mrdrvSubmesh) addOrientedBox(center, size mrdrvVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mrdrvVec3
		n   mrdrvVec3
		u   float64
		v   float64
	}
	faces := []face{
		// +Z front
		{pts: [4]mrdrvVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: mrdrvVec3{0, 0, 1}, u: size.x, v: size.y},
		// -Z back
		{pts: [4]mrdrvVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: mrdrvVec3{0, 0, -1}, u: size.x, v: size.y},
		// +X right
		{pts: [4]mrdrvVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: mrdrvVec3{1, 0, 0}, u: size.z, v: size.y},
		// -X left
		{pts: [4]mrdrvVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: mrdrvVec3{-1, 0, 0}, u: size.z, v: size.y},
		// +Y top
		{pts: [4]mrdrvVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: mrdrvVec3{0, 1, 0}, u: size.x, v: size.z},
		// -Y bottom
		{pts: [4]mrdrvVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: mrdrvVec3{0, -1, 0}, u: size.x, v: size.z},
	}

	for _, f := range faces {
		rn := mrdrvRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mrdrvVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mrdrvRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

// addAimedBox adds a box positioned at localOffset relative to pivot, rotated by azRad and elRad.
func (s *mrdrvSubmesh) addAimedBox(pivot, localOffset, size mrdrvVec3, azRad, elRad float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mrdrvVec3
		n   mrdrvVec3
		u   float64
		v   float64
	}
	faces := []face{
		{pts: [4]mrdrvVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, n: mrdrvVec3{0, 0, 1}, u: size.x, v: size.y},
		{pts: [4]mrdrvVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, n: mrdrvVec3{0, 0, -1}, u: size.x, v: size.y},
		{pts: [4]mrdrvVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, n: mrdrvVec3{1, 0, 0}, u: size.z, v: size.y},
		{pts: [4]mrdrvVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, n: mrdrvVec3{-1, 0, 0}, u: size.z, v: size.y},
		{pts: [4]mrdrvVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, n: mrdrvVec3{0, 1, 0}, u: size.x, v: size.z},
		{pts: [4]mrdrvVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, n: mrdrvVec3{0, -1, 0}, u: size.x, v: size.z},
	}

	for _, f := range faces {
		rn := mrdrvAimVec(f.n, azRad, elRad).norm()
		var wp [4]mrdrvVec3
		for i := 0; i < 4; i++ {
			lp := localOffset.add(f.pts[i])
			wp[i] = pivot.add(mrdrvAimVec(lp, azRad, elRad))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mrdrvSubmesh) addBeam(p0, p1 mrdrvVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mrdrvOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mrdrvVec3) [4]mrdrvVec3 {
		return [4]mrdrvVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, h, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, w, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, h, length)
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, w, h)
}

func (s *mrdrvSubmesh) addCylinder(p0, p1 mrdrvVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mrdrvOrthoBasis(d)
	dr := r0 - r1

	ring0 := make([]mrdrvVec3, segs+1)
	ring1 := make([]mrdrvVec3, segs+1)
	norms := make([]mrdrvVec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(radial.scale(r0))
		ring1[i] = p1.add(radial.scale(r1))
		norms[i] = radial.scale(length).add(d.scale(dr)).norm()
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := s.addVert(ring0[i], norms[i], u0, 0)
		i1 := s.addVert(ring0[i+1], norms[i+1], u1, 0)
		i2 := s.addVert(ring1[i+1], norms[i+1], u1, length)
		i3 := s.addVert(ring1[i], norms[i], u0, length)
		s.addTri(i0, i1, i2)
		s.addTri(i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		dn := d.scale(-1)
		cIdx := s.addVert(p0, dn, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = s.addVert(ring0[i], dn, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capVerts[next], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, d, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capVerts[i] = s.addVert(ring1[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.addTri(cIdx, capVerts[i], capVerts[next])
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets & Scene Assembly
// ---------------------------------------------------------------------------

type mrdrvMats struct {
	body      mrdrvSubmesh
	accent    mrdrvSubmesh
	aluminum  mrdrvSubmesh
	gunmetal  mrdrvSubmesh
	rubber    mrdrvSubmesh
	glass     mrdrvSubmesh
	headlight mrdrvSubmesh
	amber     mrdrvSubmesh
	statusLED mrdrvSubmesh
}

func (m *mrdrvMats) allSubmeshes() []*mrdrvSubmesh {
	return []*mrdrvSubmesh{
		&m.body, &m.accent, &m.aluminum, &m.gunmetal,
		&m.rubber, &m.glass, &m.headlight, &m.amber, &m.statusLED,
	}
}

// mrdrvAddWheel builds a grounded rubber tire with aluminum rim, hubcap, and lug nuts.
// center.y should equal radius so the bottom of the tire rests at y = 0.
func mrdrvAddWheel(m *mrdrvMats, center mrdrvVec3, radius, width float64, segs int, isRight bool) {
	hw := width * 0.5
	pL := mrdrvVec3{center.x - hw, center.y, center.z}
	pR := mrdrvVec3{center.x + hw, center.y, center.z}
	// Main tire carcass.
	m.rubber.addCylinder(pL, pR, radius, radius, segs, true, true)
	// Slight chamfered tread shoulders.
	shoulderW := width * 0.14
	m.rubber.addCylinder(
		mrdrvVec3{center.x - hw - shoulderW*0.35, center.y, center.z},
		mrdrvVec3{center.x - hw + shoulderW, center.y, center.z},
		radius*0.92, radius*1.005, segs, true, false,
	)
	m.rubber.addCylinder(
		mrdrvVec3{center.x + hw - shoulderW, center.y, center.z},
		mrdrvVec3{center.x + hw + shoulderW*0.35, center.y, center.z},
		radius*1.005, radius*0.92, segs, false, true,
	)

	// Brushed aluminum rim & outer hub.
	rimR := radius * 0.58
	outSign := -1.0
	if isRight {
		outSign = 1.0
	}
	rimInner := mrdrvVec3{center.x + outSign*(hw*0.55), center.y, center.z}
	rimOuter := mrdrvVec3{center.x + outSign*(hw*1.04), center.y, center.z}
	m.aluminum.addCylinder(rimInner, rimOuter, rimR, rimR*0.94, segs, true, true)

	// Center axle hub & lug nuts in gunmetal.
	hubInner := mrdrvVec3{center.x + outSign*(hw*0.95), center.y, center.z}
	hubOuter := mrdrvVec3{center.x + outSign*(hw*1.16), center.y, center.z}
	m.gunmetal.addCylinder(hubInner, hubOuter, rimR*0.34, rimR*0.28, 12, true, true)

	lugRingR := rimR * 0.62
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		ly := center.y + math.Sin(ang)*lugRingR
		lz := center.z + math.Cos(ang)*lugRingR
		m.gunmetal.addCylinder(
			mrdrvVec3{center.x + outSign*(hw*1.00), ly, lz},
			mrdrvVec3{center.x + outSign*(hw*1.10), ly, lz},
			radius*0.04, radius*0.035, 6, false, true,
		)
	}
}

// mrdrvAddStabilizerJack adds a hydraulic outrigger leveling jack whose footpad rests on y = 0.
func mrdrvAddStabilizerJack(m *mrdrvMats, mountPos mrdrvVec3, outX, footR float64) {
	outerPos := mrdrvVec3{mountPos.x + outX, mountPos.y, mountPos.z}
	// Horizontal outrigger box beam from chassis to jack cylinder.
	if math.Abs(outX) > 0.02 {
		m.gunmetal.addBeam(mountPos, outerPos, 0.11, 0.11)
	}
	// Upper hydraulic cylinder housing.
	topY := outerPos.y + 0.16
	midY := outerPos.y * 0.45
	if midY < 0.14 {
		midY = 0.14
	}
	m.gunmetal.addCylinder(
		mrdrvVec3{outerPos.x, midY, outerPos.z},
		mrdrvVec3{outerPos.x, topY, outerPos.z},
		footR*0.46, footR*0.46, 12, true, true,
	)
	// Chrome/aluminum extending piston rod down to footpad.
	padH := 0.045
	m.aluminum.addCylinder(
		mrdrvVec3{outerPos.x, padH, outerPos.z},
		mrdrvVec3{outerPos.x, midY + 0.02, outerPos.z},
		footR*0.28, footR*0.28, 12, true, true,
	)
	// Grounded footpad resting at y = 0.
	m.gunmetal.addCylinder(
		mrdrvVec3{outerPos.x, 0.018, outerPos.z},
		mrdrvVec3{outerPos.x, padH, outerPos.z},
		footR*0.92, footR*0.72, 12, true, true,
	)
	m.rubber.addCylinder(
		mrdrvVec3{outerPos.x, 0.0, outerPos.z},
		mrdrvVec3{outerPos.x, 0.020, outerPos.z},
		footR, footR*0.96, 12, true, true,
	)
}

// mrdrvAddTelescopingMast adds a multi-stage brushed aluminum pneumatic mast with collar clamps and top beacon.
func mrdrvAddTelescopingMast(m *mrdrvMats, basePos mrdrvVec3, totalH float64, stages int, baseR float64, withHead string) {
	if stages < 2 {
		stages = 2
	}
	stageH := totalH / float64(stages)
	// Base flange mount.
	m.gunmetal.addCylinder(
		basePos,
		basePos.add(mrdrvVec3{0, 0.10, 0}),
		baseR*1.85, baseR*1.65, 14, true, true,
	)

	y := basePos.y + 0.08
	for i := 0; i < stages; i++ {
		r := baseR * (1.0 - 0.16*float64(i))
		if r < 0.022 {
			r = 0.022
		}
		p0 := mrdrvVec3{basePos.x, y, basePos.z}
		p1 := mrdrvVec3{basePos.x, y + stageH, basePos.z}
		m.aluminum.addCylinder(p0, p1, r, r*0.97, 14, true, true)
		// Pneumatic collar clamp at top of each stage.
		m.gunmetal.addCylinder(
			mrdrvVec3{basePos.x, y + stageH - 0.04, basePos.z},
			mrdrvVec3{basePos.x, y + stageH + 0.03, basePos.z},
			r*1.28, r*1.24, 14, true, true,
		)
		y += stageH
	}

	topPos := mrdrvVec3{basePos.x, y + 0.02, basePos.z}
	switch withHead {
	case "microwave":
		// Compact microwave relay horn + crossbar.
		m.gunmetal.addBox(topPos.add(mrdrvVec3{0, 0.06, 0}), mrdrvVec3{0.26, 0.10, 0.12})
		m.aluminum.addCylinder(
			topPos.add(mrdrvVec3{0, 0.08, 0.04}),
			topPos.add(mrdrvVec3{0, 0.08, 0.24}),
			0.05, 0.14, 14, true, true,
		)
		m.statusLED.addCylinder(
			topPos.add(mrdrvVec3{0, 0.12, 0}),
			topPos.add(mrdrvVec3{0, 0.20, 0}),
			0.038, 0.028, 10, true, true,
		)
	case "weather":
		// Crossbar with anemometer cups & wind vane.
		m.gunmetal.addBox(topPos.add(mrdrvVec3{0, 0.04, 0}), mrdrvVec3{0.44, 0.04, 0.04})
		for _, sx := range []float64{-0.20, 0.20} {
			m.aluminum.addCylinder(
				topPos.add(mrdrvVec3{sx, 0.04, 0}),
				topPos.add(mrdrvVec3{sx, 0.14, 0}),
				0.012, 0.012, 8, true, true,
			)
			m.aluminum.addCylinder(
				topPos.add(mrdrvVec3{sx - 0.05, 0.14, 0}),
				topPos.add(mrdrvVec3{sx + 0.05, 0.14, 0}),
				0.028, 0.028, 8, true, true,
			)
		}
		m.amber.addCylinder(
			topPos.add(mrdrvVec3{0, 0.06, 0}),
			topPos.add(mrdrvVec3{0, 0.14, 0}),
			0.035, 0.025, 10, true, true,
		)
	case "ew":
		// Military omni-directional EW cage antenna + red obstruction beacon.
		m.gunmetal.addCylinder(
			topPos,
			topPos.add(mrdrvVec3{0, 0.36, 0}),
			0.03, 0.025, 10, true, true,
		)
		for i := 0; i < 4; i++ {
			ang := float64(i) * math.Pi * 0.5
			dx, dz := math.Cos(ang)*0.14, math.Sin(ang)*0.14
			m.aluminum.addBeam(
				topPos.add(mrdrvVec3{dx, 0.04, dz}),
				topPos.add(mrdrvVec3{dx, 0.32, dz}),
				0.016, 0.016,
			)
		}
		m.statusLED.addCylinder(
			topPos.add(mrdrvVec3{0, 0.36, 0}),
			topPos.add(mrdrvVec3{0, 0.44, 0}),
			0.036, 0.026, 10, true, true,
		)
	}
}

// mrdrvAddParabolicDish builds a double-sided parabolic dish reflector with backing ribs,
// 3-strut feed-horn tripod, cylindrical waveguide feed horn, and transceiver LED.
func mrdrvAddParabolicDish(m *mrdrvMats, pivot mrdrvVec3, azRad, elRad, radius, depth, thickness float64, segsR, segsA int, heavyBacking bool) {
	if segsR < 3 {
		segsR = 3
	}
	if segsA < 12 {
		segsA = 12
	}

	// Build front concave paraboloid (z = depth * (r/R)^2) and back convex shell (z - thickness).
	// Local +Z is boresight.
	toWorld := func(p mrdrvVec3) mrdrvVec3 {
		return pivot.add(mrdrvAimVec(p, azRad, elRad))
	}
	toWorldN := func(n mrdrvVec3) mrdrvVec3 {
		return mrdrvAimVec(n, azRad, elRad).norm()
	}

	frontPts := make([][]mrdrvVec3, segsR+1)
	frontNrm := make([][]mrdrvVec3, segsR+1)
	backPts := make([][]mrdrvVec3, segsR+1)
	backNrm := make([][]mrdrvVec3, segsR+1)

	for ir := 0; ir <= segsR; ir++ {
		fr := float64(ir) / float64(segsR)
		r := radius * fr
		z := depth * fr * fr
		// dz/dr = 2 * depth * r / R^2 -> surface normal points inward/forward (-dz/dr * radial + k)
		slope := 2.0 * depth * r / (radius * radius)

		frontPts[ir] = make([]mrdrvVec3, segsA+1)
		frontNrm[ir] = make([]mrdrvVec3, segsA+1)
		backPts[ir] = make([]mrdrvVec3, segsA+1)
		backNrm[ir] = make([]mrdrvVec3, segsA+1)

		for ia := 0; ia <= segsA; ia++ {
			ang := 2.0 * math.Pi * float64(ia) / float64(segsA)
			ca, sa := math.Cos(ang), math.Sin(ang)
			lpF := mrdrvVec3{r * ca, r * sa, z}
			lpB := mrdrvVec3{r * ca, r * sa, z - thickness}
			lnF := mrdrvVec3{-slope * ca, -slope * sa, 1.0}.norm()
			lnB := lnF.scale(-1)

			frontPts[ir][ia] = toWorld(lpF)
			frontNrm[ir][ia] = toWorldN(lnF)
			backPts[ir][ia] = toWorld(lpB)
			backNrm[ir][ia] = toWorldN(lnB)
		}
	}

	for ir := 0; ir < segsR; ir++ {
		v0 := float64(ir) / float64(segsR)
		v1 := float64(ir+1) / float64(segsR)
		for ia := 0; ia < segsA; ia++ {
			u0 := float64(ia) / float64(segsA)
			u1 := float64(ia+1) / float64(segsA)

			// Front concave surface (+Z normal).
			f0 := m.aluminum.addVert(frontPts[ir][ia], frontNrm[ir][ia], u0, v0)
			f1 := m.aluminum.addVert(frontPts[ir+1][ia], frontNrm[ir+1][ia], u0, v1)
			f2 := m.aluminum.addVert(frontPts[ir+1][ia+1], frontNrm[ir+1][ia+1], u1, v1)
			f3 := m.aluminum.addVert(frontPts[ir][ia+1], frontNrm[ir][ia+1], u1, v0)
			m.aluminum.addTri(f0, f1, f2)
			m.aluminum.addTri(f0, f2, f3)

			// Back convex surface (-Z normal, reversed winding).
			b0 := m.aluminum.addVert(backPts[ir][ia], backNrm[ir][ia], u0, v0)
			b1 := m.aluminum.addVert(backPts[ir+1][ia], backNrm[ir+1][ia], u0, v1)
			b2 := m.aluminum.addVert(backPts[ir+1][ia+1], backNrm[ir+1][ia+1], u1, v1)
			b3 := m.aluminum.addVert(backPts[ir][ia+1], backNrm[ir][ia+1], u1, v0)
			m.aluminum.addTri(b0, b2, b1)
			m.aluminum.addTri(b0, b3, b2)
		}
	}

	// Outer rim edge joining front and back shells.
	for ia := 0; ia < segsA; ia++ {
		ang := 2.0 * math.Pi * (float64(ia) + 0.5) / float64(segsA)
		rn := toWorldN(mrdrvVec3{math.Cos(ang), math.Sin(ang), 0})
		u0 := float64(ia) / float64(segsA)
		u1 := float64(ia+1) / float64(segsA)
		m.gunmetal.addQuad(
			frontPts[segsR][ia],
			backPts[segsR][ia],
			backPts[segsR][ia+1],
			frontPts[segsR][ia+1],
			rn, u0, 0, u1, 1,
		)
	}

	// Rear structural mounting hub & radial ribs.
	hubP0 := toWorld(mrdrvVec3{0, 0, -thickness - 0.16})
	hubP1 := toWorld(mrdrvVec3{0, 0, -thickness + 0.01})
	m.gunmetal.addCylinder(hubP0, hubP1, radius*0.24, radius*0.28, 14, true, true)

	ribCount := 4
	if heavyBacking {
		ribCount = 8
	}
	for i := 0; i < ribCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rIn := radius * 0.20
		rOut := radius * 0.90
		pIn := toWorld(mrdrvVec3{rIn * ca, rIn * sa, depth*(0.20*0.20) - thickness - 0.04})
		pOut := toWorld(mrdrvVec3{rOut * ca, rOut * sa, depth*(0.90*0.90) - thickness - 0.02})
		m.gunmetal.addBeam(pIn, pOut, 0.035, 0.045)
	}

	// Feed-horn focal point, 3 tripod struts, waveguide horn & transceiver LED.
	focalZ := depth + radius*0.58
	feedBase := toWorld(mrdrvVec3{0, 0, focalZ})
	feedTip := toWorld(mrdrvVec3{0, 0, focalZ - radius*0.22})
	feedBack := toWorld(mrdrvVec3{0, 0, focalZ + radius*0.14})
	m.gunmetal.addCylinder(feedTip, feedBase, radius*0.095, radius*0.065, 12, true, true)
	m.gunmetal.addCylinder(feedBase, feedBack, radius*0.075, radius*0.06, 12, true, true)
	m.statusLED.addCylinder(
		toWorld(mrdrvVec3{0, 0, focalZ + radius*0.13}),
		toWorld(mrdrvVec3{0, 0, focalZ + radius*0.17}),
		radius*0.042, radius*0.032, 10, true, true,
	)

	strutR := radius * 0.86
	strutZ := depth * (0.86 * 0.86)
	for i := 0; i < 3; i++ {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi*0.5
		pRim := toWorld(mrdrvVec3{strutR * math.Cos(ang), strutR * math.Sin(ang), strutZ})
		m.gunmetal.addBeam(pRim, feedBase, 0.026, 0.026)
	}
}

// ---------------------------------------------------------------------------
// Style Builders
// ---------------------------------------------------------------------------

// mrdrvBuildChassis builds the shared ladder frame, bumpers, axles, and wheels.
func mrdrvBuildChassis(m *mrdrvMats, w, d, wheelR, wheelW float64, axleZs []float64, dualRear bool) (chassisY float64) {
	chassisY = wheelR * 1.08
	railHalfX := w * 0.30
	// Dual longitudinal ladder frame rails.
	for _, sx := range []float64{-railHalfX, railHalfX} {
		m.gunmetal.addBox(mrdrvVec3{sx, chassisY, 0}, mrdrvVec3{0.12, 0.16, d * 0.92})
	}
	// Crossmembers along chassis.
	for _, z := range axleZs {
		m.gunmetal.addBox(mrdrvVec3{0, chassisY, z}, mrdrvVec3{w * 0.68, 0.12, 0.14})
		// Axle tube & differential housing.
		m.gunmetal.addCylinder(
			mrdrvVec3{-w * 0.44, wheelR, z},
			mrdrvVec3{w * 0.44, wheelR, z},
			wheelR*0.16, wheelR*0.16, 10, true, true,
		)
		m.gunmetal.addCylinder(
			mrdrvVec3{-0.10, wheelR, z},
			mrdrvVec3{0.10, wheelR, z},
			wheelR*0.28, wheelR*0.28, 10, true, true,
		)
	}

	// Wheels resting at y = 0.
	wheelX := w*0.5 - wheelW*0.52
	for idx, z := range axleZs {
		mrdrvAddWheel(m, mrdrvVec3{-wheelX, wheelR, z}, wheelR, wheelW, 18, false)
		mrdrvAddWheel(m, mrdrvVec3{wheelX, wheelR, z}, wheelR, wheelW, 18, true)
		if dualRear && idx > 0 {
			innerX := wheelX - wheelW*1.04
			mrdrvAddWheel(m, mrdrvVec3{-innerX, wheelR, z}, wheelR, wheelW*0.92, 16, false)
			mrdrvAddWheel(m, mrdrvVec3{innerX, wheelR, z}, wheelR, wheelW*0.92, 16, true)
		}
	}

	// Front and rear steel bumpers.
	m.gunmetal.addBox(mrdrvVec3{0, chassisY + 0.04, d*0.5 - 0.06}, mrdrvVec3{w * 0.96, 0.22, 0.18})
	m.gunmetal.addBox(mrdrvVec3{0, chassisY + 0.02, -d*0.5 + 0.06}, mrdrvVec3{w * 0.94, 0.20, 0.18})
	return chassisY
}

// mrdrvBuildNewsVan builds the mobile TV satellite uplink broadcast van.
func mrdrvBuildNewsVan(m *mrdrvMats, opts mrdrvOptions, rng *mrdrvRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	wheelR := math.Min(0.42, h*0.125)
	wheelW := math.Min(0.26, w*0.12)
	axleZs := []float64{d * 0.30, -d * 0.28}
	chassisY := mrdrvBuildChassis(m, w, d, wheelR, wheelW, axleZs, false)

	bodyBaseY := chassisY + 0.10
	roofY := math.Min(h*0.66, bodyBaseY+1.95)
	bodyH := roofY - bodyBaseY

	// Main enclosed high-roof broadcast van cargo body (rear 72% of vehicle).
	cargoD := d * 0.72
	cargoZ := -d*0.5 + cargoD*0.5 + 0.06
	m.body.addBox(mrdrvVec3{0, bodyBaseY + bodyH*0.5, cargoZ}, mrdrvVec3{w * 0.94, bodyH, cargoD})

	// High-roof aerodynamic crown fairing above cab/cargo.
	crownH := 0.20
	m.body.addBox(mrdrvVec3{0, roofY + crownH*0.45, cargoZ + 0.05}, mrdrvVec3{w * 0.86, crownH, cargoD * 0.94})

	// Cab lower section & hood (+Z front).
	cabD := d * 0.26
	cabZ := d*0.5 - cabD*0.5 - 0.06
	hoodH := bodyH * 0.44
	m.body.addBox(mrdrvVec3{0, bodyBaseY + hoodH*0.5, cabZ + cabD*0.10}, mrdrvVec3{w * 0.92, hoodH, cabD * 0.86})
	// Cab upper greenhouse behind sloped windshield.
	upperCabH := bodyH * 0.52
	m.body.addBox(mrdrvVec3{0, bodyBaseY + hoodH + upperCabH*0.5, cabZ - cabD*0.16}, mrdrvVec3{w * 0.88, upperCabH, cabD * 0.56})

	// Sloped windshield glass.
	wsCenter := mrdrvVec3{0, bodyBaseY + hoodH + upperCabH*0.48, cabZ + cabD*0.14}
	m.glass.addOrientedBox(wsCenter, mrdrvVec3{w * 0.80, upperCabH * 0.92, 0.05}, 0, -0.36, 0)
	// Side cab windows.
	for _, sx := range []float64{-1, 1} {
		m.glass.addBox(mrdrvVec3{sx * (w*0.455 + 0.01), bodyBaseY + hoodH + upperCabH*0.48, cabZ - cabD*0.14}, mrdrvVec3{0.04, upperCabH * 0.72, cabD * 0.46})
		// Side mirrors on brackets.
		m.gunmetal.addBeam(
			mrdrvVec3{sx * w * 0.46, bodyBaseY + hoodH + 0.16, cabZ + cabD*0.02},
			mrdrvVec3{sx * (w*0.5 + 0.14), bodyBaseY + hoodH + 0.18, cabZ + cabD*0.04},
			0.03, 0.03,
		)
		m.gunmetal.addBox(mrdrvVec3{sx * (w*0.5 + 0.15), bodyBaseY + hoodH + 0.24, cabZ + cabD*0.04}, mrdrvVec3{0.05, 0.24, 0.13})
	}

	// Front grille, headlights, and taillights.
	grilleZ := d*0.5 - 0.04
	m.gunmetal.addBox(mrdrvVec3{0, bodyBaseY + hoodH*0.42, grilleZ}, mrdrvVec3{w * 0.54, hoodH * 0.46, 0.06})
	for i := 0; i < 3; i++ {
		slatY := bodyBaseY + hoodH*(0.28+0.14*float64(i))
		m.aluminum.addBox(mrdrvVec3{0, slatY, grilleZ + 0.035}, mrdrvVec3{w * 0.50, 0.025, 0.02})
	}
	for _, sx := range []float64{-1, 1} {
		m.headlight.addBox(mrdrvVec3{sx * w * 0.36, bodyBaseY + hoodH*0.44, grilleZ + 0.01}, mrdrvVec3{0.22, 0.14, 0.05})
		m.statusLED.addBox(mrdrvVec3{sx * w * 0.40, bodyBaseY + 0.42, -d*0.5 + 0.04}, mrdrvVec3{0.14, 0.28, 0.05})
	}

	// Broadcast livery accent stripe along both sides and rear.
	stripeY := bodyBaseY + bodyH*0.42
	for _, sx := range []float64{-1, 1} {
		m.accent.addBox(mrdrvVec3{sx * (w*0.472 + 0.008), stripeY, cargoZ + 0.15}, mrdrvVec3{0.02, 0.22, cargoD * 0.94})
	}
	// Rear double doors seam & handles.
	rearZ := -d*0.5 + 0.05
	m.gunmetal.addBox(mrdrvVec3{0, bodyBaseY + bodyH*0.50, rearZ}, mrdrvVec3{0.03, bodyH * 0.86, 0.04})
	for _, sx := range []float64{-0.10, 0.10} {
		m.gunmetal.addBox(mrdrvVec3{sx, bodyBaseY + bodyH*0.44, rearZ - 0.02}, mrdrvVec3{0.04, 0.14, 0.04})
	}

	// Side generator louver compartment (left side) and cable reel hatch (right side).
	louverCount := 5 + int(rng.rangeF(0, 2.9))
	louverZ := cargoZ - cargoD*0.18
	m.gunmetal.addBox(mrdrvVec3{-w * 0.475, bodyBaseY + 0.46, louverZ}, mrdrvVec3{0.04, 0.62, 1.05})
	for i := 0; i < louverCount; i++ {
		ly := bodyBaseY + 0.24 + float64(i)*(0.44/float64(louverCount))
		m.aluminum.addBox(mrdrvVec3{-w * 0.488, ly, louverZ}, mrdrvVec3{0.02, 0.025, 0.90})
	}
	m.gunmetal.addBox(mrdrvVec3{w * 0.475, bodyBaseY + 0.48, louverZ}, mrdrvVec3{0.04, 0.56, 0.82})

	// Roof equipment rails, non-slip walkway deck, and AC unit pod.
	deckY := roofY + crownH*0.95
	m.gunmetal.addBox(mrdrvVec3{0, deckY + 0.025, cargoZ}, mrdrvVec3{w * 0.72, 0.05, cargoD * 0.88})
	for _, sx := range []float64{-w * 0.40, w * 0.40} {
		m.aluminum.addBeam(
			mrdrvVec3{sx, deckY + 0.14, cargoZ - cargoD*0.42},
			mrdrvVec3{sx, deckY + 0.14, cargoZ + cargoD*0.42},
			0.035, 0.035,
		)
		for _, pz := range []float64{-0.40, -0.14, 0.14, 0.40} {
			m.gunmetal.addBeam(
				mrdrvVec3{sx, deckY, cargoZ + cargoD*pz},
				mrdrvVec3{sx, deckY + 0.14, cargoZ + cargoD*pz},
				0.032, 0.032,
			)
		}
	}
	// Front roof AC pod & amber strobe lightbar.
	m.body.addBox(mrdrvVec3{0, deckY + 0.14, cargoZ + cargoD*0.30}, mrdrvVec3{w * 0.48, 0.24, 0.76})
	m.gunmetal.addBox(mrdrvVec3{0, roofY + 0.06, cabZ - 0.10}, mrdrvVec3{w * 0.56, 0.07, 0.16})
	for _, sx := range []float64{-w * 0.20, 0, w * 0.20} {
		m.amber.addBox(mrdrvVec3{sx, roofY + 0.12, cabZ - 0.10}, mrdrvVec3{0.16, 0.09, 0.14})
	}

	// Rear roof turntable + unfolding parabolic satellite dish.
	azRad := opts.Azimuth * math.Pi / 180.0
	elRad := opts.Elev * math.Pi / 180.0
	dishBase := mrdrvVec3{0.08, deckY + 0.05, cargoZ - cargoD*0.04}
	m.gunmetal.addCylinder(dishBase, dishBase.add(mrdrvVec3{0, 0.16, 0}), 0.36, 0.34, 18, true, true)

	// Rotating yoke arms & hydraulic elevation actuator.
	yokePivot := dishBase.add(mrdrvVec3{0, 0.46, 0})
	for _, sx := range []float64{-0.18, 0.18} {
		pBot := dishBase.add(mrdrvAimVec(mrdrvVec3{sx, 0.14, 0}, azRad, 0))
		pTop := dishBase.add(mrdrvAimVec(mrdrvVec3{sx, 0.48, 0}, azRad, 0))
		m.gunmetal.addBeam(pBot, pTop, 0.06, 0.08)
	}
	actBot := dishBase.add(mrdrvAimVec(mrdrvVec3{0, 0.16, -0.22}, azRad, 0))
	actTop := yokePivot.add(mrdrvAimVec(mrdrvVec3{0, -0.18, -0.12}, azRad, elRad))
	m.aluminum.addCylinder(actBot, actTop, 0.032, 0.026, 10, true, true)

	dishR := math.Min(w*0.42, math.Max(0.55, (h-deckY)*0.52))
	dishOrigin := yokePivot.add(mrdrvAimVec(mrdrvVec3{0, 0.04, 0.14}, azRad, elRad))
	mrdrvAddParabolicDish(m, dishOrigin, azRad, elRad, dishR, dishR*0.26, 0.045, 6, 22, false)

	// Telescoping pneumatic microwave mast at rear-left corner of roof.
	mastH := math.Max(0.95, h-deckY-0.18)
	mastBase := mrdrvVec3{-w * 0.28, deckY + 0.04, cargoZ - cargoD*0.36}
	mrdrvAddTelescopingMast(m, mastBase, mastH, 4, 0.068, "microwave")

	// 4 corner compact hydraulic stabilizer jacks grounded at y = 0.
	jackX := w * 0.40
	for _, jz := range []float64{d * 0.14, -d * 0.42} {
		mrdrvAddStabilizerJack(m, mrdrvVec3{-jackX, chassisY, jz}, -0.10, 0.10)
		mrdrvAddStabilizerJack(m, mrdrvVec3{jackX, chassisY, jz}, 0.10, 0.10)
	}
}

// mrdrvBuildWeatherTruck builds the storm-chaser mobile Doppler radar truck.
func mrdrvBuildWeatherTruck(m *mrdrvMats, opts mrdrvOptions, rng *mrdrvRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	wheelR := math.Min(0.46, h*0.135)
	wheelW := math.Min(0.28, w*0.13)
	axleZs := []float64{d * 0.30, -d * 0.26}
	chassisY := mrdrvBuildChassis(m, w, d, wheelR, wheelW, axleZs, true)

	deckY := chassisY + 0.14
	cabTopY := math.Min(h*0.60, deckY+1.52)
	cabH := cabTopY - deckY

	// Front pickup/medium-duty truck cab (+Z).
	hoodD := d * 0.19
	hoodZ := d*0.5 - hoodD*0.5 - 0.10
	hoodH := cabH * 0.48
	m.body.addBox(mrdrvVec3{0, deckY + hoodH*0.5, hoodZ}, mrdrvVec3{w * 0.88, hoodH, hoodD})

	cabD := d * 0.22
	cabZ := hoodZ - hoodD*0.5 - cabD*0.5 + 0.04
	m.body.addBox(mrdrvVec3{0, deckY + cabH*0.5, cabZ}, mrdrvVec3{w * 0.90, cabH, cabD})

	// Sloped windshield & cab windows.
	m.glass.addOrientedBox(mrdrvVec3{0, deckY + hoodH + cabH*0.26, cabZ + cabD*0.50}, mrdrvVec3{w * 0.78, cabH * 0.46, 0.05}, 0, -0.32, 0)
	m.glass.addBox(mrdrvVec3{0, deckY + hoodH + cabH*0.24, cabZ - cabD*0.50 - 0.01}, mrdrvVec3{w * 0.70, cabH * 0.36, 0.04})
	for _, sx := range []float64{-1, 1} {
		m.glass.addBox(mrdrvVec3{sx * (w*0.455 + 0.01), deckY + hoodH + cabH*0.25, cabZ}, mrdrvVec3{0.04, cabH * 0.38, cabD * 0.68})
		// Side steps.
		m.gunmetal.addBox(mrdrvVec3{sx * (w * 0.48), chassisY - 0.04, cabZ}, mrdrvVec3{0.16, 0.05, cabD * 0.86})
		// Side mirrors.
		m.gunmetal.addBeam(
			mrdrvVec3{sx * w * 0.45, deckY + hoodH + 0.12, cabZ + cabD*0.32},
			mrdrvVec3{sx * (w*0.5 + 0.16), deckY + hoodH + 0.14, cabZ + cabD*0.34},
			0.03, 0.03,
		)
		m.gunmetal.addBox(mrdrvVec3{sx * (w*0.5 + 0.17), deckY + hoodH + 0.20, cabZ + cabD*0.34}, mrdrvVec3{0.05, 0.24, 0.12})
	}

	// Storm-chaser accent stripe on hood and cab doors.
	for _, sx := range []float64{-1, 1} {
		m.accent.addBox(mrdrvVec3{sx * (w*0.454 + 0.006), deckY + hoodH*0.62, (hoodZ + cabZ) * 0.5}, mrdrvVec3{0.02, 0.18, hoodD + cabD*0.92})
	}

	// Aggressive front bull-bar / brush guard + headlights & dual floodlights.
	frontZ := d*0.5 - 0.04
	m.gunmetal.addBox(mrdrvVec3{0, deckY + hoodH*0.45, frontZ}, mrdrvVec3{w * 0.56, hoodH * 0.44, 0.06})
	for _, sx := range []float64{-w * 0.34, w * 0.34} {
		m.gunmetal.addBeam(
			mrdrvVec3{sx, chassisY + 0.08, frontZ + 0.06},
			mrdrvVec3{sx, deckY + hoodH*0.86, frontZ + 0.06},
			0.05, 0.05,
		)
		m.headlight.addBox(mrdrvVec3{sx, deckY + hoodH*0.48, frontZ + 0.01}, mrdrvVec3{0.20, 0.14, 0.05})
	}
	m.gunmetal.addBeam(
		mrdrvVec3{-w * 0.36, deckY + hoodH*0.82, frontZ + 0.06},
		mrdrvVec3{w * 0.36, deckY + hoodH*0.82, frontZ + 0.06},
		0.05, 0.05,
	)
	for _, sx := range []float64{-0.18, 0.18} {
		m.headlight.addCylinder(
			mrdrvVec3{sx, deckY + hoodH*0.82, frontZ + 0.06},
			mrdrvVec3{sx, deckY + hoodH*0.82, frontZ + 0.14},
			0.08, 0.08, 12, true, true,
		)
	}

	// Cab roof amber strobe lightbar.
	m.gunmetal.addBox(mrdrvVec3{0, cabTopY + 0.05, cabZ + 0.08}, mrdrvVec3{w * 0.66, 0.06, 0.18})
	for _, sx := range []float64{-w * 0.24, -w * 0.08, w * 0.08, w * 0.24} {
		m.amber.addBox(mrdrvVec3{sx, cabTopY + 0.12, cabZ + 0.08}, mrdrvVec3{0.15, 0.10, 0.16})
	}

	// Heavy-duty rear flatbed deck with side equipment lockers & generator cabinet.
	bedD := d * 0.56
	bedZ := -d*0.5 + bedD*0.5 + 0.06
	m.gunmetal.addBox(mrdrvVec3{0, deckY + 0.06, bedZ}, mrdrvVec3{w * 0.96, 0.12, bedD})

	// Forward flatbed electronics & generator cabinet behind cab.
	genD := bedD * 0.26
	genZ := bedZ + bedD*0.5 - genD*0.5 - 0.06
	m.body.addBox(mrdrvVec3{0, deckY + 0.52, genZ}, mrdrvVec3{w * 0.88, 0.84, genD})
	m.accent.addBox(mrdrvVec3{0, deckY + 0.82, genZ}, mrdrvVec3{w * 0.90, 0.14, genD * 0.96})
	// Generator cooling louvers.
	for i := 0; i < 4; i++ {
		ly := deckY + 0.26 + float64(i)*0.11
		m.gunmetal.addBox(mrdrvVec3{w * 0.448, ly, genZ}, mrdrvVec3{0.03, 0.04, genD * 0.72})
	}

	// Side tool lockers & perimeter safety rails along rear bed.
	for _, sx := range []float64{-1, 1} {
		m.body.addBox(mrdrvVec3{sx * w * 0.42, deckY + 0.30, bedZ - bedD*0.14}, mrdrvVec3{0.22, 0.38, bedD * 0.58})
		m.gunmetal.addBeam(
			mrdrvVec3{sx * w * 0.46, deckY + 0.66, bedZ - bedD*0.46},
			mrdrvVec3{sx * w * 0.46, deckY + 0.66, bedZ + bedD*0.18},
			0.035, 0.035,
		)
		m.statusLED.addBox(mrdrvVec3{sx * w * 0.38, deckY + 0.06, -d*0.5 + 0.04}, mrdrvVec3{0.20, 0.10, 0.05})
	}

	// Central heavy-duty Doppler radar pedestal & rotating slotted parabolic dish.
	azRad := opts.Azimuth * math.Pi / 180.0
	elRad := opts.Elev * math.Pi / 180.0
	pedBase := mrdrvVec3{0, deckY + 0.12, bedZ - bedD*0.14}
	pedH := math.Max(0.70, (h-deckY)*0.34)
	m.gunmetal.addCylinder(pedBase, pedBase.add(mrdrvVec3{0, 0.14, 0}), 0.58, 0.50, 20, true, true)
	m.body.addCylinder(pedBase.add(mrdrvVec3{0, 0.14, 0}), pedBase.add(mrdrvVec3{0, pedH, 0}), 0.42, 0.36, 18, true, true)
	// Geared azimuth turret ring.
	turretY := pedBase.y + pedH
	m.gunmetal.addCylinder(mrdrvVec3{0, turretY, pedBase.z}, mrdrvVec3{0, turretY + 0.18, pedBase.z}, 0.44, 0.44, 20, true, true)

	// Twin trunnion arms holding the large Doppler dish.
	trunnionPivot := mrdrvVec3{0, turretY + 0.52, pedBase.z}
	for _, sx := range []float64{-0.28, 0.28} {
		p0 := mrdrvVec3{0, turretY + 0.16, pedBase.z}.add(mrdrvAimVec(mrdrvVec3{sx, 0, 0}, azRad, 0))
		p1 := mrdrvVec3{0, turretY + 0.56, pedBase.z}.add(mrdrvAimVec(mrdrvVec3{sx, 0, 0}, azRad, 0))
		m.gunmetal.addBeam(p0, p1, 0.10, 0.12)
	}
	// Elevation drive box.
	m.accent.addAimedBox(trunnionPivot, mrdrvVec3{0, 0, -0.22}, mrdrvVec3{0.46, 0.34, 0.30}, azRad, elRad)

	dishR := math.Min(w*0.50, math.Max(0.75, (h-trunnionPivot.y)*0.82))
	dishOrigin := trunnionPivot.add(mrdrvAimVec(mrdrvVec3{0, 0, 0.16}, azRad, elRad))
	mrdrvAddParabolicDish(m, dishOrigin, azRad, elRad, dishR, dishR*0.30, 0.055, 7, 24, true)

	// Secondary weather-station telescoping mast with anemometer on front-left of flatbed.
	wxMastH := math.Max(0.90, h-deckY-0.96) + rng.rangeF(-0.06, 0.06)
	mrdrvAddTelescopingMast(m, mrdrvVec3{-w * 0.34, deckY + 0.94, genZ}, wxMastH, 3, 0.048, "weather")

	// 4 heavy corner hydraulic outrigger stabilizer jacks resting at y = 0.
	for _, jz := range []float64{bedZ + bedD*0.42, bedZ - bedD*0.44} {
		mrdrvAddStabilizerJack(m, mrdrvVec3{-w * 0.42, chassisY + 0.04, jz}, -0.26, 0.15)
		mrdrvAddStabilizerJack(m, mrdrvVec3{w * 0.42, chassisY + 0.04, jz}, 0.26, 0.15)
	}
}

// mrdrvBuildMilitaryTruck builds the armored mobile EW / air-defense telemetry command truck.
func mrdrvBuildMilitaryTruck(m *mrdrvMats, opts mrdrvOptions, rng *mrdrvRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	wheelR := math.Min(0.50, h*0.145)
	wheelW := math.Min(0.30, w*0.14)
	// 6x6 tactical truck with 3 axles.
	axleZs := []float64{d * 0.32, -d * 0.14, -d * 0.34}
	chassisY := mrdrvBuildChassis(m, w, d, wheelR, wheelW, axleZs, false)

	baseY := chassisY + 0.14
	cabTopY := math.Min(h*0.64, baseY+1.65)
	cabH := cabTopY - baseY

	// Armored cab-over-engine (COE) front cab.
	cabD := d * 0.28
	cabZ := d*0.5 - cabD*0.5 - 0.08
	m.body.addBox(mrdrvVec3{0, baseY + cabH*0.5, cabZ}, mrdrvVec3{w * 0.92, cabH, cabD})
	// Sloped armored nose glacis & heavy front tow shackles.
	m.body.addOrientedBox(mrdrvVec3{0, baseY + cabH*0.28, cabZ + cabD*0.50}, mrdrvVec3{w * 0.90, cabH * 0.48, 0.16}, 0, -0.22, 0)
	for _, sx := range []float64{-w * 0.30, w * 0.30} {
		m.gunmetal.addBox(mrdrvVec3{sx, chassisY + 0.04, d*0.5 + 0.03}, mrdrvVec3{0.08, 0.12, 0.12})
		// Recessed armored headlight pods.
		m.gunmetal.addBox(mrdrvVec3{sx * 1.18, baseY + 0.28, d*0.5 - 0.04}, mrdrvVec3{0.22, 0.16, 0.08})
		m.headlight.addCylinder(
			mrdrvVec3{sx * 1.18, baseY + 0.28, d*0.5 - 0.02},
			mrdrvVec3{sx * 1.18, baseY + 0.28, d*0.5 + 0.02},
			0.06, 0.06, 10, false, true,
		)
	}

	// Split armored windshield panes with central armor pillar & sun visor.
	for _, sx := range []float64{-w * 0.20, w * 0.20} {
		m.glass.addBox(mrdrvVec3{sx, baseY + cabH*0.66, cabZ + cabD*0.50 + 0.01}, mrdrvVec3{w * 0.34, cabH * 0.34, 0.04})
	}
	m.gunmetal.addBox(mrdrvVec3{0, baseY + cabH*0.86, cabZ + cabD*0.52}, mrdrvVec3{w * 0.86, 0.06, 0.14})
	// Cab side windows & armored roof hatch.
	for _, sx := range []float64{-1, 1} {
		m.glass.addBox(mrdrvVec3{sx * (w*0.465 + 0.01), baseY + cabH*0.66, cabZ + cabD*0.06}, mrdrvVec3{0.04, cabH * 0.32, cabD * 0.52})
	}
	m.gunmetal.addCylinder(mrdrvVec3{w * 0.18, cabTopY, cabZ}, mrdrvVec3{w * 0.18, cabTopY + 0.08, cabZ}, 0.26, 0.24, 14, true, true)
	// Convoy amber beacon on cab roof.
	m.amber.addCylinder(mrdrvVec3{-w * 0.24, cabTopY, cabZ + 0.12}, mrdrvVec3{-w * 0.24, cabTopY + 0.14, cabZ + 0.12}, 0.065, 0.055, 12, true, true)

	// Boxy armored EW / telemetry command shelter on rear 65%.
	shelterD := d * 0.64
	shelterZ := -d*0.5 + shelterD*0.5 + 0.08
	shelterTopY := math.Min(h*0.72, baseY+1.96)
	shelterH := shelterTopY - baseY
	m.body.addBox(mrdrvVec3{0, baseY + shelterH*0.5, shelterZ}, mrdrvVec3{w * 0.96, shelterH, shelterD})

	// Armored corner bumper rails & tactical stencil panels.
	for _, sx := range []float64{-1, 1} {
		m.gunmetal.addBox(mrdrvVec3{sx * w * 0.485, shelterTopY - 0.06, shelterZ}, mrdrvVec3{0.06, 0.10, shelterD * 0.98})
		m.accent.addBox(mrdrvVec3{sx * (w*0.484 + 0.008), baseY + shelterH*0.54, shelterZ + 0.18}, mrdrvVec3{0.02, 0.36, shelterD * 0.44})
		// Side cooling intake louvers.
		for i := 0; i < 4; i++ {
			ly := baseY + 0.40 + float64(i)*0.12
			m.gunmetal.addBox(mrdrvVec3{sx * w * 0.486, ly, shelterZ - shelterD*0.26}, mrdrvVec3{0.03, 0.05, 0.72})
		}
	}

	// Side-mounted auxiliary generator pod & vertical exhaust stack behind cab.
	podZ := cabZ - cabD*0.5 - 0.22
	m.gunmetal.addBox(mrdrvVec3{-w * 0.34, baseY + 0.42, podZ}, mrdrvVec3{w * 0.42, 0.72, 0.42})
	m.aluminum.addCylinder(
		mrdrvVec3{w * 0.38, baseY + 0.10, podZ},
		mrdrvVec3{w * 0.38, shelterTopY + 0.24, podZ},
		0.055, 0.055, 12, true, true,
	)

	// Rear access door & fold-down ladder steps.
	rearZ := -d*0.5 + 0.07
	m.gunmetal.addBox(mrdrvVec3{0, baseY + shelterH*0.48, rearZ}, mrdrvVec3{0.76, shelterH * 0.78, 0.06})
	for i := 0; i < 3; i++ {
		sy := chassisY + 0.08 + float64(i)*0.22
		m.gunmetal.addBox(mrdrvVec3{0, sy, rearZ - 0.10}, mrdrvVec3{0.44, 0.035, 0.12})
	}
	for _, sx := range []float64{-w * 0.38, w * 0.38} {
		m.statusLED.addBox(mrdrvVec3{sx, baseY + 0.28, rearZ}, mrdrvVec3{0.14, 0.14, 0.05})
	}

	// Rotating rectangular phased-array radar bar on armored roof turntable.
	azRad := opts.Azimuth * math.Pi / 180.0
	elRad := opts.Elev * math.Pi / 180.0
	turretBase := mrdrvVec3{0, shelterTopY, shelterZ + shelterD*0.08}
	m.gunmetal.addCylinder(turretBase, turretBase.add(mrdrvVec3{0, 0.20, 0}), 0.50, 0.46, 18, true, true)
	m.body.addCylinder(turretBase.add(mrdrvVec3{0, 0.20, 0}), turretBase.add(mrdrvVec3{0, 0.46, 0}), 0.36, 0.32, 16, true, true)

	// Hydraulic tilt cradle & phased-array radar bar.
	arrayPivot := turretBase.add(mrdrvVec3{0, 0.68, 0})
	for _, sx := range []float64{-0.26, 0.26} {
		p0 := turretBase.add(mrdrvAimVec(mrdrvVec3{sx, 0.42, 0}, azRad, 0))
		p1 := turretBase.add(mrdrvAimVec(mrdrvVec3{sx, 0.70, 0}, azRad, 0))
		m.gunmetal.addBeam(p0, p1, 0.08, 0.10)
	}
	barW := math.Min(w*0.92, 2.05)
	barH := math.Min(0.62, math.Max(0.36, (h-shelterTopY)*0.48))
	// Main armored radar housing.
	m.body.addAimedBox(arrayPivot, mrdrvVec3{0, 0.10, -0.04}, mrdrvVec3{barW, barH, 0.24}, azRad, elRad)
	// Phased-array emitter face plate in accent/aluminum grid.
	m.accent.addAimedBox(arrayPivot, mrdrvVec3{0, 0.10, 0.09}, mrdrvVec3{barW * 0.90, barH * 0.78, 0.04}, azRad, elRad)
	cols := 6
	for c := 0; c < cols; c++ {
		fx := -barW*0.38 + float64(c)*(barW*0.76/float64(cols-1))
		m.aluminum.addAimedBox(arrayPivot, mrdrvVec3{fx, 0.10, 0.115}, mrdrvVec3{0.035, barH * 0.72, 0.025}, azRad, elRad)
	}
	// Top IFF dipole array bar & transceiver status LEDs.
	m.gunmetal.addAimedBox(arrayPivot, mrdrvVec3{0, 0.10 + barH*0.62, 0.02}, mrdrvVec3{barW * 0.76, 0.08, 0.08}, azRad, elRad)
	for _, sx := range []float64{-barW * 0.42, barW * 0.42} {
		m.statusLED.addAimedBox(arrayPivot, mrdrvVec3{sx, 0.10 + barH*0.36, 0.10}, mrdrvVec3{0.06, 0.06, 0.04}, azRad, elRad)
	}

	// Dual tall flexible whip antennas with spring bases on shelter corners.
	whipH := math.Max(1.05, (h-shelterTopY)*0.95) + rng.rangeF(-0.08, 0.08)
	for _, sx := range []float64{-w * 0.40, w * 0.40} {
		wBase := mrdrvVec3{sx, shelterTopY, shelterZ + shelterD*0.42}
		m.gunmetal.addCylinder(wBase, wBase.add(mrdrvVec3{0, 0.12, 0}), 0.045, 0.038, 10, true, true)
		m.aluminum.addCylinder(wBase.add(mrdrvVec3{0, 0.12, 0}), wBase.add(mrdrvVec3{sx * 0.05, whipH, -0.06}), 0.016, 0.006, 8, true, true)
	}

	// Rear telescoping EW telemetry mast.
	ewMastH := math.Max(0.85, h-shelterTopY-0.36)
	mrdrvAddTelescopingMast(m, mrdrvVec3{-w * 0.30, shelterTopY, shelterZ - shelterD*0.38}, ewMastH, 3, 0.056, "ew")

	// 4 armored hydraulic stabilizer jacks resting at y = 0.
	for _, jz := range []float64{shelterZ + shelterD*0.40, shelterZ - shelterD*0.42} {
		mrdrvAddStabilizerJack(m, mrdrvVec3{-w * 0.44, chassisY + 0.04, jz}, -0.20, 0.14)
		mrdrvAddStabilizerJack(m, mrdrvVec3{w * 0.44, chassisY + 0.04, jz}, 0.20, 0.14)
	}
}

// ---------------------------------------------------------------------------
// Scene Construction & GLB Export
// ---------------------------------------------------------------------------

type mrdrvPalette struct {
	bodyColor   math3d.Vec4
	bodyMetal   float32
	bodyRough   float32
	accentColor math3d.Vec4
	accentMetal float32
	accentRough float32
}

func mrdrvStylePalette(style string) mrdrvPalette {
	switch style {
	case "weather":
		return mrdrvPalette{
			bodyColor:   math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			bodyMetal:   0.15,
			bodyRough:   0.34,
			accentColor: math3d.Vec4{X: 0.90, Y: 0.34, Z: 0.08, W: 1.0},
			accentMetal: 0.16,
			accentRough: 0.38,
		}
	case "military":
		return mrdrvPalette{
			bodyColor:   math3d.Vec4{X: 0.25, Y: 0.29, Z: 0.19, W: 1.0},
			bodyMetal:   0.10,
			bodyRough:   0.68,
			accentColor: math3d.Vec4{X: 0.38, Y: 0.36, Z: 0.24, W: 1.0},
			accentMetal: 0.12,
			accentRough: 0.72,
		}
	default: // news
		return mrdrvPalette{
			bodyColor:   math3d.Vec4{X: 0.12, Y: 0.22, Z: 0.42, W: 1.0},
			bodyMetal:   0.22,
			bodyRough:   0.36,
			accentColor: math3d.Vec4{X: 0.82, Y: 0.18, Z: 0.14, W: 1.0},
			accentMetal: 0.18,
			accentRough: 0.38,
		}
	}
}

func mrdrvBuildScene(opts mrdrvOptions) (*scenemodel.Built, mrdrvReport, error) {
	rng := mrdrvNewRNG(opts.Seed)
	var m mrdrvMats

	switch opts.Style {
	case "news":
		mrdrvBuildNewsVan(&m, opts, rng)
	case "weather":
		mrdrvBuildWeatherTruck(&m, opts, rng)
	case "military":
		mrdrvBuildMilitaryTruck(&m, opts, rng)
	default:
		return nil, mrdrvReport{}, fmt.Errorf("gen mesh radarvan: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := float32(math.Inf(1))
	for _, sub := range m.allSubmeshes() {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-6 {
		for _, sub := range m.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	pal := mrdrvStylePalette(opts.Style)
	headlightEmiss := math3d.Vec3{}
	amberEmiss := math3d.Vec3{}
	ledEmiss := math3d.Vec3{}
	if opts.Lit {
		headlightEmiss = math3d.Vec3{X: 1.60, Y: 1.50, Z: 1.25}
		amberEmiss = math3d.Vec3{X: 1.80, Y: 0.85, Z: 0.08}
		ledEmiss = math3d.Vec3{X: 1.60, Y: 0.18, Z: 0.12}
	}

	type mrdrvMatDef struct {
		sub *mrdrvSubmesh
		mat scenemodel.Material
	}
	matDefs := []mrdrvMatDef{
		{
			sub: &m.body,
			mat: scenemodel.Material{
				Name:      "radarvan_body",
				BaseColor: pal.bodyColor,
				Metallic:  pal.bodyMetal,
				Roughness: pal.bodyRough,
			},
		},
		{
			sub: &m.accent,
			mat: scenemodel.Material{
				Name:      "radarvan_accent",
				BaseColor: pal.accentColor,
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: &m.aluminum,
			mat: scenemodel.Material{
				Name:      "radarvan_aluminum",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0},
				Metallic:  0.86,
				Roughness: 0.26,
			},
		},
		{
			sub: &m.gunmetal,
			mat: scenemodel.Material{
				Name:      "radarvan_gunmetal",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0},
				Metallic:  0.72,
				Roughness: 0.44,
			},
		},
		{
			sub: &m.rubber,
			mat: scenemodel.Material{
				Name:      "radarvan_rubber",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: &m.glass,
			mat: scenemodel.Material{
				Name:      "radarvan_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.22, W: 1.0},
				Metallic:  0.18,
				Roughness: 0.08,
			},
		},
		{
			sub: &m.headlight,
			mat: scenemodel.Material{
				Name:      "radarvan_headlight",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.86, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.16,
				Emissive:  headlightEmiss,
			},
		},
		{
			sub: &m.amber,
			mat: scenemodel.Material{
				Name:      "radarvan_amber",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.62, Z: 0.08, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.18,
				Emissive:  amberEmiss,
			},
		},
		{
			sub: &m.statusLED,
			mat: scenemodel.Material{
				Name:      "radarvan_status_led",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.14, Z: 0.12, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.20,
				Emissive:  ledEmiss,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 || len(md.sub.indices) == 0 {
			continue
		}
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	nodeName := "radarvan_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrdrvReport{}, fmt.Errorf("gen mesh radarvan: build scene graph: %w", err)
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

	rep := mrdrvReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Azimuth:     opts.Azimuth,
		Elev:        opts.Elev,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mrdrvCleanVec3(bMin),
		BoundsMax:   mrdrvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrdrvWriteGLB(outPath string, opts mrdrvOptions) (mrdrvReport, error) {
	built, rep, err := mrdrvBuildScene(opts)
	if err != nil {
		return mrdrvReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrdrvReport{}, fmt.Errorf("gen mesh radarvan: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrdrvReport{}, fmt.Errorf("gen mesh radarvan: mkdir: %w", err)
	}
	if err := mrdrvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrdrvReport{}, fmt.Errorf("gen mesh radarvan: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrdrvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshradarvan-*.tmp")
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
