package meshsa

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
	mrddsDefaultStyle = "observatory"
	mrddsDefaultYaw   = 0.0
	mrddsDefaultElev  = 35.0
	mrddsDefaultRibs  = 12
	mrddsDefaultLit   = false
	mrddsDefaultSeed  = int64(1)

	mrddsMinElev = 0.0
	mrddsMaxElev = 90.0
	mrddsMinRibs = 6
	mrddsMaxRibs = 24
)

type mrddsOptions struct {
	Style    string
	Diameter float64
	Height   float64
	Yaw      float64
	Elev     float64
	Ribs     int
	Material string
	Lit      bool
	Seed     int64
}

type mrddsReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Diameter  float64    `json:"diameter"`
	Height    float64    `json:"height"`
	Yaw       float64    `json:"yaw"`
	Elev      float64    `json:"elev"`
	Ribs      int        `json:"ribs"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mrddsResult struct {
	clikit.Result
	mrddsReport
}

func mrddsStyleDefaults(style string) (diameter, height float64, material string) {
	switch style {
	case "tactical":
		return 3.6, 3.2, "olive"
	case "rooftop":
		return 1.8, 2.6, "industrial"
	default:
		return 12.0, 8.5, "white"
	}
}

func mrddsValidStyle(s string) bool {
	switch s {
	case "observatory", "tactical", "rooftop":
		return true
	default:
		return false
	}
}

func mrddsValidMaterial(m string) bool {
	switch m {
	case "white", "olive", "arctic", "weathered", "industrial":
		return true
	default:
		return false
	}
}

// mrddsPresets maps the -style values of gen mesh satellitedish that build the deep-space observatory, tactical uplink and sled-mounted rooftop telecom radio dishes kiln gen mesh radiodish made, before it was merged into satellitedish, to that builder's own style names.
var mrddsPresets = map[string]string{"observatory": "observatory", "tactical": "tactical", "rooftop-sled": "rooftop"}

// mrddsOnly are the flags that only those presets read; -diameter is also read by the presets of the former gen mesh radar dishes.
var mrddsOnly = []string{"height", "ribs", "lit"}

// mrddsFlags are those styles' own flags.
type mrddsFlags struct {
	diameter float64
	height   float64
	ribs     int
	lit      bool
}

func (f *mrddsFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.diameter, "diameter", 0, "with -style observatory, tactical or rooftop-sled, parabolic reflector `diameter` in meters (> 0; 0 uses style default); with -style pedestal, rooftop-plate or observatory-pier, dish diameter, twice its radius (0.3..50; style default when omitted)")
	fs.Float64Var(&f.height, "height", 0, "with -style observatory, tactical or rooftop-sled, pedestal elevation-pivot `height` in meters (> 0; 0 uses style default)")
	fs.IntVar(&f.ribs, "ribs", mrddsDefaultRibs, "with -style observatory, tactical or rooftop-sled, number of rear radial truss `ribs` (6..24)")
	fs.BoolVar(&f.lit, "lit", mrddsDefaultLit, "with -style observatory, tactical or rooftop-sled, enable glowing aviation warning strobe and transceiver status LEDs")
}

// mrddsArgs are the satellite dish flags those presets read besides their own.
type mrddsArgs struct {
	preset    string
	elevation float64
	azimuth   float64
	finish    string
	seed      int64
	out       string
	asJSON    bool
	flags     mrddsFlags
}

func mrddsPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mrddsRun builds -style observatory, tactical or rooftop-sled with those builds' own defaults for every flag left unset: -elev 35, -yaw 0, the style's own size and -finish, and seed 1; -yaw takes any finite angle and -elev 0 to 90 with them.
func mrddsRun(a *clikit.IO, set map[string]bool, v mrddsArgs) error {
	for _, name := range []string{"scale", "beacon", "dish-color", "base-color", "accent-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	styleNorm := mrddsPresets[v.preset]
	diameter, height, ribs := v.flags.diameter, v.flags.height, v.flags.ribs
	yaw := mrddsPick(set, "yaw", v.azimuth, mrddsDefaultYaw)
	elev := mrddsPick(set, "elev", v.elevation, mrddsDefaultElev)
	material := mrddsPick(set, "finish", v.finish, "")
	seed := mrddsPick(set, "seed", v.seed, mrddsDefaultSeed)

	defDiam, defHeight, defMat := mrddsStyleDefaults(styleNorm)
	if math.IsNaN(diameter) || math.IsInf(diameter, 0) || diameter < 0 {
		return clikit.Usagef("-diameter must be finite and >= 0, got %v", diameter)
	}
	if diameter == 0 {
		diameter = defDiam
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return clikit.Usagef("-height must be finite and >= 0, got %v", height)
	}
	if height == 0 {
		height = defHeight
	}
	if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
		return clikit.Usagef("-yaw must be finite with -style %s, got %v", v.preset, yaw)
	}
	if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < mrddsMinElev || elev > mrddsMaxElev {
		return clikit.Usagef("-elev must be in [%.0f, %.0f] with -style %s, got %v", mrddsMinElev, mrddsMaxElev, v.preset, elev)
	}
	if ribs < mrddsMinRibs || ribs > mrddsMaxRibs {
		return clikit.Usagef("-ribs must be in [%d, %d], got %d", mrddsMinRibs, mrddsMaxRibs, ribs)
	}

	matNorm := strings.ToLower(strings.TrimSpace(material))
	if matNorm == "" {
		matNorm = defMat
	} else if !mrddsValidMaterial(matNorm) {
		return clikit.Usagef("-finish must be white, olive, arctic, weathered, or industrial with -style %s, got %q", v.preset, material)
	}

	opts := mrddsOptions{
		Style:    styleNorm,
		Diameter: diameter,
		Height:   height,
		Yaw:      yaw,
		Elev:     elev,
		Ribs:     ribs,
		Material: matNorm,
		Lit:      v.flags.lit,
		Seed:     seed,
	}

	rep, err := mrddsWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mrddsResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsatellitedish"},
		mrddsReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, mat=%s, diam=%.2fm, height=%.2fm, yaw=%.1f, elev=%.1f, ribs=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Material, rep.Diameter, rep.Height, rep.Yaw, rep.Elev, rep.Ribs, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// mrddsRNG provides deterministic pseudo-random numbers without touching global state.
type mrddsRNG struct {
	state uint64
}

func mrddsNewRNG(seed int64) *mrddsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrddsRNG{state: s}
}

func (r *mrddsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrddsRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mrddsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mrddsVec3 struct {
	x, y, z float64
}

func mrddsAdd(a, b mrddsVec3) mrddsVec3           { return mrddsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mrddsSub(a, b mrddsVec3) mrddsVec3           { return mrddsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mrddsScale(a mrddsVec3, s float64) mrddsVec3 { return mrddsVec3{a.x * s, a.y * s, a.z * s} }
func mrddsDot(a, b mrddsVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrddsCross(a, b mrddsVec3) mrddsVec3 {
	return mrddsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrddsLen(a mrddsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mrddsNorm(a mrddsVec3) mrddsVec3 {
	l := mrddsLen(a)
	if l < 1e-12 {
		return mrddsVec3{0, 1, 0}
	}
	return mrddsVec3{a.x / l, a.y / l, a.z / l}
}

func mrddsOrthonormalBasis(axis mrddsVec3) (mrddsVec3, mrddsVec3, mrddsVec3) {
	w := mrddsNorm(axis)
	ref := mrddsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrddsVec3{1, 0, 0}
	}
	u := mrddsNorm(mrddsCross(ref, w))
	v := mrddsCross(w, u)
	return u, v, w
}

func mrddsRotateY(p mrddsVec3, rad float64) mrddsVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mrddsVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

func mrddsCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

// mrddsFrame represents an orthonormal coordinate frame (origin + right/up/fwd axes).
type mrddsFrame struct {
	origin mrddsVec3
	right  mrddsVec3
	up     mrddsVec3
	fwd    mrddsVec3
}

func mrddsIdentityFrame() mrddsFrame {
	return mrddsFrame{
		origin: mrddsVec3{0, 0, 0},
		right:  mrddsVec3{1, 0, 0},
		up:     mrddsVec3{0, 1, 0},
		fwd:    mrddsVec3{0, 0, 1},
	}
}

func mrddsYawFrame(origin mrddsVec3, yawRad float64) mrddsFrame {
	return mrddsFrame{
		origin: origin,
		right:  mrddsRotateY(mrddsVec3{1, 0, 0}, yawRad),
		up:     mrddsVec3{0, 1, 0},
		fwd:    mrddsRotateY(mrddsVec3{0, 0, 1}, yawRad),
	}
}

func mrddsDishFrame(pivot mrddsVec3, yawRad, elevRad float64) mrddsFrame {
	ce, se := math.Cos(elevRad), math.Sin(elevRad)
	rightLocal := mrddsVec3{1, 0, 0}
	upLocal := mrddsVec3{0, ce, -se}
	fwdLocal := mrddsVec3{0, se, ce}
	return mrddsFrame{
		origin: pivot,
		right:  mrddsRotateY(rightLocal, yawRad),
		up:     mrddsRotateY(upLocal, yawRad),
		fwd:    mrddsRotateY(fwdLocal, yawRad),
	}
}

func (f mrddsFrame) toWorld(local mrddsVec3) mrddsVec3 {
	return mrddsAdd(
		f.origin,
		mrddsAdd(
			mrddsScale(f.right, local.x),
			mrddsAdd(mrddsScale(f.up, local.y), mrddsScale(f.fwd, local.z)),
		),
	)
}

func (f mrddsFrame) dirToWorld(local mrddsVec3) mrddsVec3 {
	return mrddsAdd(
		mrddsScale(f.right, local.x),
		mrddsAdd(mrddsScale(f.up, local.y), mrddsScale(f.fwd, local.z)),
	)
}

type mrddsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrddsSubmesh) addVertex(p, n mrddsVec3, u, v float64) uint32 {
	nn := mrddsNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrddsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrddsSubmesh) addQuadFlat(p0, p1, p2, p3 mrddsVec3, uScale, vScale float64) {
	n := mrddsCross(mrddsSub(p1, p0), mrddsSub(p2, p0))
	if mrddsLen(n) < 1e-12 {
		n = mrddsCross(mrddsSub(p2, p0), mrddsSub(p3, p0))
		if mrddsLen(n) < 1e-12 {
			return
		}
	}
	nn := mrddsNorm(n)
	du := mrddsLen(mrddsSub(p1, p0)) * uScale
	dv := mrddsLen(mrddsSub(p3, p0)) * vScale
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, du, 0)
	i2 := s.addVertex(p2, nn, du, dv)
	i3 := s.addVertex(p3, nn, 0, dv)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mrddsSubmesh) addOrientedBox(c, ax, ay, az mrddsVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(dx, dy, dz float64) mrddsVec3 {
		return mrddsAdd(c, mrddsAdd(mrddsScale(ax, dx), mrddsAdd(mrddsScale(ay, dy), mrddsScale(az, dz))))
	}
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(+hx, -hy, -hz)
	c110 := pt(+hx, +hy, -hz)
	c010 := pt(-hx, +hy, -hz)
	c001 := pt(-hx, -hy, +hz)
	c101 := pt(+hx, -hy, +hz)
	c111 := pt(+hx, +hy, +hz)
	c011 := pt(-hx, +hy, +hz)

	s.addQuadFlat(c001, c101, c111, c011, 0.5, 0.5)
	s.addQuadFlat(c100, c000, c010, c110, 0.5, 0.5)
	s.addQuadFlat(c101, c100, c110, c111, 0.5, 0.5)
	s.addQuadFlat(c000, c001, c011, c010, 0.5, 0.5)
	s.addQuadFlat(c011, c111, c110, c010, 0.5, 0.5)
	s.addQuadFlat(c000, c100, c101, c001, 0.5, 0.5)
}

func (s *mrddsSubmesh) addFrameBox(f mrddsFrame, cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(f.toWorld(mrddsVec3{cx, cy, cz}), f.right, f.up, f.fwd, sx, sy, sz)
}

func (s *mrddsSubmesh) addBeam(p0, p1 mrddsVec3, width, height float64) {
	axis := mrddsSub(p1, p0)
	length := mrddsLen(axis)
	if length < 1e-7 || width <= 1e-7 || height <= 1e-7 {
		return
	}
	uAxis, vAxis, wAxis := mrddsOrthonormalBasis(axis)
	center := mrddsScale(mrddsAdd(p0, p1), 0.5)
	s.addOrientedBox(center, uAxis, vAxis, wAxis, width, height, length)
}

func (s *mrddsSubmesh) addFrustum(p0, p1 mrddsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mrddsSub(p1, p0)
	length := mrddsLen(axis)
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	uAxis, vAxis, wAxis := mrddsOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mrddsAdd(mrddsScale(uAxis, ca), mrddsScale(vAxis, sa))
		n := mrddsNorm(mrddsAdd(radDir, mrddsScale(wAxis, slope)))
		q0 := mrddsAdd(p0, mrddsScale(radDir, r0))
		q1 := mrddsAdd(p1, mrddsScale(radDir, r1))
		ring0[i] = s.addVertex(q0, n, t, 0)
		ring1[i] = s.addVertex(q1, n, t, length*0.5)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mrddsScale(wAxis, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mrddsAdd(mrddsScale(uAxis, ca), mrddsScale(vAxis, sa))
			q := mrddsAdd(p0, mrddsScale(radDir, r0))
			cRing[i] = s.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i+1], cRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := wAxis
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mrddsAdd(mrddsScale(uAxis, ca), mrddsScale(vAxis, sa))
			q := mrddsAdd(p1, mrddsScale(radDir, r1))
			cRing[i] = s.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i], cRing[i+1])
		}
	}
}

func (s *mrddsSubmesh) addRingTube(center, uAxis, vAxis, wAxis mrddsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 {
		return
	}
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
		radDir := mrddsAdd(mrddsScale(uAxis, ct), mrddsScale(vAxis, st))
		ringCenter := mrddsAdd(center, mrddsScale(radDir, majorR))
		rings[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mrddsAdd(mrddsScale(radDir, cp), mrddsScale(wAxis, sp))
			p := mrddsAdd(ringCenter, mrddsScale(n, minorR))
			rings[i][j] = s.addVertex(p, n, u*4, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mrddsSubmesh) addEllipsoid(c mrddsVec3, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	if stacks < 6 {
		stacks = 6
	}
	if slices < 8 {
		slices = 8
	}
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rings[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			p := mrddsVec3{x: c.x + rx*nx, y: c.y + ry*ny, z: c.z + rz*nz}
			n := mrddsNorm(mrddsVec3{x: nx / rx, y: ny / ry, z: nz / rz})
			rings[i][j] = s.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}
}

// addHollowCylinder adds a thick-walled cylindrical shroud (outer wall, inner wall, front/back annular rims).
func (s *mrddsSubmesh) addHollowCylinder(p0, p1 mrddsVec3, rInner, rOuter float64, segs int) {
	axis := mrddsSub(p1, p0)
	length := mrddsLen(axis)
	if length < 1e-7 || rOuter <= rInner+1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	uAxis, vAxis, wAxis := mrddsOrthonormalBasis(axis)

	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mrddsAdd(mrddsScale(uAxis, ca), mrddsScale(vAxis, sa))
		nOut := rad
		nIn := mrddsScale(rad, -1)
		out0[i] = s.addVertex(mrddsAdd(p0, mrddsScale(rad, rOuter)), nOut, t*2, 0)
		out1[i] = s.addVertex(mrddsAdd(p1, mrddsScale(rad, rOuter)), nOut, t*2, length)
		in0[i] = s.addVertex(mrddsAdd(p0, mrddsScale(rad, rInner)), nIn, t*2, 0)
		in1[i] = s.addVertex(mrddsAdd(p1, mrddsScale(rad, rInner)), nIn, t*2, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(out0[i], out0[i+1], out1[i+1])
		s.addTri(out0[i], out1[i+1], out1[i])
		s.addTri(in0[i], in1[i+1], in0[i+1])
		s.addTri(in0[i], in1[i], in1[i+1])
	}

	// Front and rear annular caps.
	capBack0 := make([]uint32, segs+1)
	capBack1 := make([]uint32, segs+1)
	capFront0 := make([]uint32, segs+1)
	capFront1 := make([]uint32, segs+1)
	nBack := mrddsScale(wAxis, -1)
	nFront := wAxis
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mrddsAdd(mrddsScale(uAxis, ca), mrddsScale(vAxis, sa))
		capBack0[i] = s.addVertex(mrddsAdd(p0, mrddsScale(rad, rInner)), nBack, t*2, 0)
		capBack1[i] = s.addVertex(mrddsAdd(p0, mrddsScale(rad, rOuter)), nBack, t*2, 1)
		capFront0[i] = s.addVertex(mrddsAdd(p1, mrddsScale(rad, rInner)), nFront, t*2, 0)
		capFront1[i] = s.addVertex(mrddsAdd(p1, mrddsScale(rad, rOuter)), nFront, t*2, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(capBack0[i], capBack1[i+1], capBack1[i])
		s.addTri(capBack0[i], capBack0[i+1], capBack1[i+1])
		s.addTri(capFront0[i], capFront1[i], capFront1[i+1])
		s.addTri(capFront0[i], capFront1[i+1], capFront0[i+1])
	}
}

type mrddsMeshSet struct {
	surface   mrddsSubmesh
	structure mrddsSubmesh
	steelDark mrddsSubmesh
	concrete  mrddsSubmesh
	feedMetal mrddsSubmesh
	cabinet   mrddsSubmesh
	accent    mrddsSubmesh
	strobeRed mrddsSubmesh
	ledGreen  mrddsSubmesh
	ledAmber  mrddsSubmesh
}

// mrddsAddParabolicDish builds the ribbed parabolic reflector shell, rear radial truss ribs,
// concentric rear stiffening rings, central backing hub, Cassegrain feed-horn receiver,
// quad-strut feed supports, sub-reflector assembly, and optional rooftop RF shroud.
func mrddsAddParabolicDish(ms *mrddsMeshSet, df mrddsFrame, opts mrddsOptions, rng *mrddsRNG) {
	R := opts.Diameter * 0.5
	focalRatio := 0.38
	if opts.Style == "tactical" {
		focalRatio = 0.36
	} else if opts.Style == "rooftop" {
		focalRatio = 0.34
	}
	f := opts.Diameter * focalRatio
	// Offset the dish vertex slightly forward of the elevation pivot so the backing truss
	// clears the yoke arms across the full 0..90 deg elevation sweep.
	zVertex := R * 0.22
	if opts.Style == "rooftop" {
		zVertex = R * 0.28
	}

	dishZ := func(r float64) float64 {
		return zVertex + (r*r)/(4.0*f)
	}
	shellThick := math.Max(0.025, R*0.022)

	// Parabolic shell resolution: angular sectors are a multiple of opts.Ribs so panel ribs align cleanly.
	angSegs := opts.Ribs * 3
	if angSegs < 36 {
		angSegs = 36
	}
	radSegs := 14

	// Build front parabolic reflector surface (facing +fwd) and rear backing skin (facing -fwd).
	frontRings := make([][]uint32, radSegs+1)
	backRings := make([][]uint32, radSegs+1)
	for ir := 0; ir <= radSegs; ir++ {
		tr := float64(ir) / float64(radSegs)
		// Avoid exact r=0 degenerate ring by starting at tiny inner radius.
		r := math.Max(R*0.02, tr*R)
		zf := dishZ(r)
		zb := zf - shellThick
		slope := r / (2.0 * f) // dz/dr

		frontRings[ir] = make([]uint32, angSegs+1)
		backRings[ir] = make([]uint32, angSegs+1)
		for ia := 0; ia <= angSegs; ia++ {
			ta := float64(ia) / float64(angSegs)
			ang := ta * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)

			// Outward front normal in dish local coords: (-slope*ca, -slope*sa, 1) normalized.
			nfLocal := mrddsNorm(mrddsVec3{-slope * ca, -slope * sa, 1.0})
			nbLocal := mrddsScale(nfLocal, -1)

			pf := df.toWorld(mrddsVec3{r * ca, r * sa, zf})
			pb := df.toWorld(mrddsVec3{r * ca, r * sa, zb})
			nf := df.dirToWorld(nfLocal)
			nb := df.dirToWorld(nbLocal)

			u := 0.5 + 0.5*tr*ca
			v := 0.5 + 0.5*tr*sa
			frontRings[ir][ia] = ms.surface.addVertex(pf, nf, u, v)
			backRings[ir][ia] = ms.structure.addVertex(pb, nb, u, v)
		}
	}

	for ir := 0; ir < radSegs; ir++ {
		for ia := 0; ia < angSegs; ia++ {
			// Front face (+fwd): verify CCW winding when viewed from +fwd.
			// Increasing ia goes CCW around +fwd, increasing ir goes radially outward.
			// (r0,a0) -> (r1,a0) -> (r1,a1) is CCW from +fwd.
			a := frontRings[ir][ia]
			b := frontRings[ir+1][ia]
			c := frontRings[ir+1][ia+1]
			d := frontRings[ir][ia+1]
			ms.surface.addTri(a, b, c)
			ms.surface.addTri(a, c, d)

			// Back face (-fwd): reversed winding.
			ba := backRings[ir][ia]
			bb := backRings[ir+1][ia]
			bc := backRings[ir+1][ia+1]
			bd := backRings[ir][ia+1]
			ms.structure.addTri(ba, bc, bb)
			ms.structure.addTri(ba, bd, bc)
		}
	}

	// Close center vertex cap on front and back.
	cFront := ms.surface.addVertex(df.toWorld(mrddsVec3{0, 0, zVertex}), df.fwd, 0.5, 0.5)
	cBack := ms.structure.addVertex(df.toWorld(mrddsVec3{0, 0, zVertex - shellThick}), mrddsScale(df.fwd, -1), 0.5, 0.5)
	for ia := 0; ia < angSegs; ia++ {
		ms.surface.addTri(cFront, frontRings[0][ia], frontRings[0][ia+1])
		ms.structure.addTri(cBack, backRings[0][ia+1], backRings[0][ia])
	}

	// Outer rim stiffening torus ring.
	zRim := dishZ(R)
	rimTubeR := math.Max(0.025, R*0.028)
	ms.structure.addRingTube(
		df.toWorld(mrddsVec3{0, 0, zRim - shellThick*0.5}),
		df.right, df.up, df.fwd,
		R, rimTubeR, angSegs, 10,
	)

	// Rooftop telecom microwave relay cylindrical RF drum shroud around the rim.
	if opts.Style == "rooftop" {
		shroudDepth := R * 0.42
		shroudThick := math.Max(0.02, R*0.03)
		p0 := df.toWorld(mrddsVec3{0, 0, zRim - shellThick})
		p1 := df.toWorld(mrddsVec3{0, 0, zRim + shroudDepth})
		ms.surface.addHollowCylinder(p0, p1, R-shroudThick*0.4, R+shroudThick, angSegs)
		// Subtle accent trim stripe near front edge of microwave shroud.
		pS0 := df.toWorld(mrddsVec3{0, 0, zRim + shroudDepth*0.72})
		pS1 := df.toWorld(mrddsVec3{0, 0, zRim + shroudDepth*0.86})
		ms.accent.addHollowCylinder(pS0, pS1, R+shroudThick*0.95, R+shroudThick*1.22, angSegs)
	}

	// Central cylindrical backing hub behind the vertex.
	hubR := R * 0.24
	if opts.Style == "rooftop" {
		hubR = R * 0.28
	}
	hubBackZ := zVertex - R*0.26
	hubFrontZ := zVertex - shellThick*0.5
	ms.structure.addFrustum(
		df.toWorld(mrddsVec3{0, 0, hubBackZ}),
		df.toWorld(mrddsVec3{0, 0, hubFrontZ}),
		hubR*0.88, hubR, 20, true, false,
	)
	// Bolted rear inspection flange cap on the backing hub.
	ms.steelDark.addFrustum(
		df.toWorld(mrddsVec3{0, 0, hubBackZ - R*0.04}),
		df.toWorld(mrddsVec3{0, 0, hubBackZ}),
		hubR*0.62, hubR*0.66, 16, true, true,
	)

	// Rear radial truss ribs + subtle front panel seam ribs.
	ribThick := math.Max(0.02, R*0.022)
	seamH := math.Max(0.008, R*0.008)
	ringR1 := R * 0.52
	ringR2 := R * 0.84
	ringZ1 := dishZ(ringR1) - R*0.14
	ringZ2 := dishZ(ringR2) - R*0.08

	for i := 0; i < opts.Ribs; i++ {
		ang := float64(i) / float64(opts.Ribs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Rear upper chord hugging the dish back surface in 3 segments.
		rPts := [4]float64{hubR * 0.92, ringR1, ringR2, R * 0.99}
		for seg := 0; seg < 3; seg++ {
			ra, rb := rPts[seg], rPts[seg+1]
			pa := df.toWorld(mrddsVec3{ra * ca, ra * sa, dishZ(ra) - shellThick - ribThick*0.4})
			pb := df.toWorld(mrddsVec3{rb * ca, rb * sa, dishZ(rb) - shellThick - ribThick*0.4})
			ms.structure.addBeam(pa, pb, ribThick, ribThick*1.2)
		}

		// Rear lower truss chord tapering from backing hub out to the outer rim.
		pHubBack := df.toWorld(mrddsVec3{hubR * 0.82 * ca, hubR * 0.82 * sa, hubBackZ + R*0.03})
		pMid1 := df.toWorld(mrddsVec3{ringR1 * ca, ringR1 * sa, ringZ1})
		pMid2 := df.toWorld(mrddsVec3{ringR2 * ca, ringR2 * sa, ringZ2})
		pRimBack := df.toWorld(mrddsVec3{R * 0.98 * ca, R * 0.98 * sa, zRim - shellThick - ribThick*0.5})

		ms.structure.addBeam(pHubBack, pMid1, ribThick*0.95, ribThick*0.95)
		ms.structure.addBeam(pMid1, pMid2, ribThick*0.85, ribThick*0.85)
		ms.structure.addBeam(pMid2, pRimBack, ribThick*0.75, ribThick*0.75)

		// Truss web diagonals between upper dish skin and lower chord.
		pSkin1 := df.toWorld(mrddsVec3{ringR1 * ca, ringR1 * sa, dishZ(ringR1) - shellThick})
		pSkin2 := df.toWorld(mrddsVec3{ringR2 * ca, ringR2 * sa, dishZ(ringR2) - shellThick})
		ms.steelDark.addBeam(pMid1, pSkin1, ribThick*0.65, ribThick*0.65)
		ms.steelDark.addBeam(pMid2, pSkin2, ribThick*0.60, ribThick*0.60)
		ms.steelDark.addBeam(pHubBack, pSkin1, ribThick*0.55, ribThick*0.55)
		ms.steelDark.addBeam(pMid1, pSkin2, ribThick*0.52, ribThick*0.52)

		// Front subtle radial panel seam rib (gives authentic segmented-dish look).
		if opts.Style != "rooftop" || i%2 == 0 {
			pF0 := df.toWorld(mrddsVec3{hubR * 0.7 * ca, hubR * 0.7 * sa, dishZ(hubR*0.7) + seamH*0.3})
			pF1 := df.toWorld(mrddsVec3{R * 0.62 * ca, R * 0.62 * sa, dishZ(R*0.62) + seamH*0.3})
			pF2 := df.toWorld(mrddsVec3{R * 0.97 * ca, R * 0.97 * sa, dishZ(R*0.97) + seamH*0.3})
			ms.steelDark.addBeam(pF0, pF1, seamH, seamH)
			ms.steelDark.addBeam(pF1, pF2, seamH, seamH)
		}

		// Concentric rear ring truss links to next rib.
		nextAng := float64(i+1) / float64(opts.Ribs) * 2 * math.Pi
		nca, nsa := math.Cos(nextAng), math.Sin(nextAng)
		pNext1 := df.toWorld(mrddsVec3{ringR1 * nca, ringR1 * nsa, ringZ1})
		pNext2 := df.toWorld(mrddsVec3{ringR2 * nca, ringR2 * nsa, ringZ2})
		ms.structure.addBeam(pMid1, pNext1, ribThick*0.85, ribThick*0.85)
		if opts.Style != "rooftop" {
			ms.structure.addBeam(pMid2, pNext2, ribThick*0.72, ribThick*0.72)
		}
	}

	// Central Cassegrain feed-horn receiver protruding from dish vertex.
	feedBaseZ := zVertex - shellThick*0.2
	feedLen := f * 0.42
	if opts.Style == "rooftop" {
		feedLen = f * 0.55
	}
	feedR0 := math.Max(0.05, R*0.095)
	feedR1 := math.Max(0.032, R*0.055)
	// Base mounting collar.
	ms.steelDark.addFrustum(
		df.toWorld(mrddsVec3{0, 0, feedBaseZ}),
		df.toWorld(mrddsVec3{0, 0, feedBaseZ + feedLen*0.18}),
		feedR0*1.25, feedR0*1.12, 16, false, true,
	)
	// Tapered metallic feed cone.
	ms.feedMetal.addFrustum(
		df.toWorld(mrddsVec3{0, 0, feedBaseZ + feedLen*0.16}),
		df.toWorld(mrddsVec3{0, 0, feedBaseZ + feedLen*0.82}),
		feedR0, feedR1, 16, false, true,
	)
	// Stepped corrugated choke rings at feed-horn mouth.
	for k := 0; k < 3; k++ {
		zRing := feedBaseZ + feedLen*(0.76+float64(k)*0.08)
		rChoke := feedR1 * (1.28 - float64(k)*0.08)
		ms.feedMetal.addFrustum(
			df.toWorld(mrddsVec3{0, 0, zRing}),
			df.toWorld(mrddsVec3{0, 0, zRing + feedLen*0.045}),
			rChoke, rChoke*0.96, 16, true, true,
		)
	}

	// Focal-point sub-reflector & quad-strut feed support legs.
	subZ := zVertex + f*0.92
	subR := math.Max(0.08, R*0.14)
	if opts.Style == "rooftop" {
		subR = math.Max(0.07, R*0.16)
	}
	// Sub-reflector backing shroud housing.
	ms.structure.addFrustum(
		df.toWorld(mrddsVec3{0, 0, subZ}),
		df.toWorld(mrddsVec3{0, 0, subZ + subR*0.65}),
		subR*1.05, subR*0.72, 18, true, true,
	)
	// Hyperbolic metallic sub-reflector face pointing back toward vertex feed-horn.
	ms.feedMetal.addFrustum(
		df.toWorld(mrddsVec3{0, 0, subZ - subR*0.24}),
		df.toWorld(mrddsVec3{0, 0, subZ}),
		subR*0.22, subR*0.96, 18, true, false,
	)
	// Small apex tuning cap / lightning rod on top of sub-reflector.
	apexTopZ := subZ + subR*0.65 + R*0.08
	ms.steelDark.addFrustum(
		df.toWorld(mrddsVec3{0, 0, subZ + subR*0.65}),
		df.toWorld(mrddsVec3{0, 0, apexTopZ}),
		math.Max(0.012, R*0.015), math.Max(0.006, R*0.008), 10, false, true,
	)
	// Aviation warning strobe on sub-reflector apex (for observatory & tactical).
	if opts.Style != "rooftop" {
		strobeR := math.Max(0.032, R*0.022)
		ms.strobeRed.addEllipsoid(
			df.toWorld(mrddsVec3{0, 0, apexTopZ + strobeR*0.85}),
			strobeR, strobeR, strobeR*1.15, 8, 12,
		)
	}

	// Quad-strut feed support legs anchored at ~64% dish radius (45, 135, 225, 315 deg).
	anchorR := R * 0.64
	anchorZ := dishZ(anchorR) - shellThick*0.3
	strutR := math.Max(0.018, R*0.020)
	if opts.Style == "rooftop" {
		strutR = math.Max(0.014, R*0.024)
	}
	for k := 0; k < 4; k++ {
		ang := (float64(k)*0.5 + 0.25) * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pAnchor := df.toWorld(mrddsVec3{anchorR * ca, anchorR * sa, anchorZ})
		pTop := df.toWorld(mrddsVec3{subR * 0.78 * ca, subR * 0.78 * sa, subZ + subR*0.28})
		ms.structure.addFrustum(pAnchor, pTop, strutR*1.18, strutR*0.85, 10, true, true)
		// Anchor foot flange bracket on dish face.
		ms.steelDark.addFrustum(
			df.toWorld(mrddsVec3{anchorR * ca, anchorR * sa, anchorZ - strutR*0.5}),
			df.toWorld(mrddsVec3{anchorR * ca, anchorR * sa, anchorZ + strutR*1.6}),
			strutR*1.9, strutR*1.5, 10, true, true,
		)
	}

	// Rear counterweight boom and geared elevation bull-gear sector attached to the dish frame.
	mrddsAddDishCradleAndCounterweight(ms, df, opts, hubR, hubBackZ, rng)
}

// mrddsAddDishCradleAndCounterweight builds the trunnion crossbar, curved toothed elevation
// bull-gear arc, and rear counterweight ballast assembly that pitch together with the dish.
func mrddsAddDishCradleAndCounterweight(ms *mrddsMeshSet, df mrddsFrame, opts mrddsOptions, hubR, hubBackZ float64, rng *mrddsRNG) {
	R := opts.Diameter * 0.5
	armHalfSpan := R * 0.34
	if opts.Style == "tactical" {
		armHalfSpan = R * 0.38
	} else if opts.Style == "rooftop" {
		armHalfSpan = R * 0.30
	}

	// Horizontal elevation trunnion axle through pivot (local origin (0,0,0)).
	axleR := math.Max(0.04, R*0.055)
	ms.steelDark.addFrustum(
		df.toWorld(mrddsVec3{-armHalfSpan * 1.18, 0, 0}),
		df.toWorld(mrddsVec3{+armHalfSpan * 1.18, 0, 0}),
		axleR, axleR, 16, true, true,
	)

	// Twin cradle side rails connecting the trunnion axle forward to the dish backing hub.
	railW := math.Max(0.04, R*0.055)
	for _, side := range []float64{-1, 1} {
		xOff := side * armHalfSpan * 0.78
		pAxle := df.toWorld(mrddsVec3{xOff, 0, 0})
		pHubTop := df.toWorld(mrddsVec3{side * hubR * 0.65, hubR * 0.45, hubBackZ + R*0.04})
		pHubBot := df.toWorld(mrddsVec3{side * hubR * 0.65, -hubR * 0.45, hubBackZ + R*0.04})
		ms.structure.addBeam(pAxle, pHubTop, railW, railW*1.15)
		ms.structure.addBeam(pAxle, pHubBot, railW, railW*1.15)
		ms.steelDark.addBeam(pHubTop, pHubBot, railW*0.8, railW*0.8)
	}

	// Curved toothed elevation bull-gear sector below/behind the trunnion axle.
	gearR := math.Max(0.18, R*0.30)
	if opts.Style == "rooftop" {
		gearR = math.Max(0.14, R*0.26)
	}
	gearThick := math.Max(0.025, R*0.045)
	gearSegs := 14
	angStart := -math.Pi * 0.72
	angEnd := -math.Pi * 0.08
	for i := 0; i < gearSegs; i++ {
		t0 := float64(i) / float64(gearSegs)
		t1 := float64(i+1) / float64(gearSegs)
		a0 := angStart + (angEnd-angStart)*t0
		a1 := angStart + (angEnd-angStart)*t1
		am := 0.5 * (a0 + a1)

		// Arc segment in local (Y, Z) plane at x = 0.
		p0 := df.toWorld(mrddsVec3{0, math.Sin(a0) * gearR, math.Cos(a0) * gearR})
		p1 := df.toWorld(mrddsVec3{0, math.Sin(a1) * gearR, math.Cos(a1) * gearR})
		ms.steelDark.addBeam(p0, p1, gearThick, gearThick*1.6)

		// Gear tooth protruding radially outward along the sector rim.
		pToothIn := df.toWorld(mrddsVec3{0, math.Sin(am) * gearR, math.Cos(am) * gearR})
		pToothOut := df.toWorld(mrddsVec3{0, math.Sin(am) * (gearR + gearThick*1.1), math.Cos(am) * (gearR + gearThick*1.1)})
		ms.steelDark.addBeam(pToothIn, pToothOut, gearThick*0.85, gearThick*0.55)

		// Radial spokes from axle to gear sector at ends and midpoint.
		if i == 0 || i == gearSegs/2 || i == gearSegs-1 {
			ms.structure.addBeam(df.toWorld(mrddsVec3{0, 0, 0}), p0, gearThick*0.75, gearThick*0.75)
		}
	}

	// Counterweight boom extending behind the pivot along -fwd.
	cwDist := R * 0.42
	if opts.Style == "rooftop" {
		cwDist = R * 0.34
	}
	cwW := math.Max(0.18, armHalfSpan*1.28)
	cwH := math.Max(0.12, R*0.14)
	cwD := math.Max(0.10, R*0.13)
	for _, side := range []float64{-1, 1} {
		xOff := side * armHalfSpan * 0.56
		ms.structure.addBeam(
			df.toWorld(mrddsVec3{xOff, 0, 0}),
			df.toWorld(mrddsVec3{xOff, -cwH * 0.15, -cwDist}),
			railW*0.95, railW*1.1,
		)
	}
	// Stacked cast-iron / concrete ballast counterweight block.
	ms.concrete.addFrameBox(df, 0, -cwH*0.15, -cwDist, cwW, cwH, cwD)
	// Safety accent stripe on the rear face of the counterweight.
	stripeOff := rng.rangeFloat(-0.02, 0.02)
	ms.accent.addFrameBox(df, stripeOff*cwW, -cwH*0.15, -cwDist-cwD*0.51, cwW*0.92, cwH*0.26, math.Max(0.012, cwD*0.08))
}

// mrddsAddObservatoryMount builds the large ground-mount radio telescope concrete foundation,
// flared steel pedestal tower, access door, ladder, catwalk gallery, azimuth slewing ring,
// electronics cabin, and twin A-frame elevation yoke arms.
func mrddsAddObservatoryMount(ms *mrddsMeshSet, yf mrddsFrame, opts mrddsOptions, rng *mrddsRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	// Scale pedestal geometry cleanly relative to both dish radius and pivot height.
	pedR := math.Max(0.65, math.Min(R*0.30, H*0.28))
	basePadR := pedR * 1.95
	padH := math.Max(0.35, H*0.075)
	slewY := H * 0.62
	if slewY < padH+0.6 {
		slewY = padH + 0.6
	}

	// 1. Heavy octagonal concrete foundation pad grounded at y=0.
	ms.concrete.addFrustum(
		mrddsVec3{0, 0, 0},
		mrddsVec3{0, padH * 0.72, 0},
		basePadR, basePadR*0.96, 8, true, true,
	)
	ms.concrete.addFrustum(
		mrddsVec3{0, padH * 0.72, 0},
		mrddsVec3{0, padH, 0},
		basePadR*0.92, pedR*1.28, 8, false, true,
	)
	// 8 anchor-bolt steel piers around the foundation apron.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		rBolt := pedR * 1.48
		ms.steelDark.addFrustum(
			mrddsVec3{rBolt * ca, padH * 0.72, rBolt * sa},
			mrddsVec3{rBolt * ca, padH * 1.18, rBolt * sa},
			pedR*0.10, pedR*0.09, 8, false, true,
		)
	}

	// 2. Flared cylindrical steel pedestal tower.
	ms.structure.addFrustum(
		mrddsVec3{0, padH, 0},
		mrddsVec3{0, slewY - H*0.04, 0},
		pedR*1.12, pedR*0.94, 24, false, true,
	)
	// Structural flange rings along tower height.
	for _, frac := range []float64{0.35, 0.70} {
		ry := padH + (slewY-padH)*frac
		rr := pedR * (1.12 - 0.18*frac)
		ms.steelDark.addFrustum(
			mrddsVec3{0, ry - 0.05, 0},
			mrddsVec3{0, ry + 0.05, 0},
			rr*1.06, rr*1.06, 24, true, true,
		)
	}

	// Access hatch door at base of pedestal (+Z side).
	doorH := math.Min(2.0, (slewY-padH)*0.55)
	doorW := math.Min(0.95, pedR*0.72)
	ms.steelDark.addOrientedBox(
		mrddsVec3{0, padH + doorH*0.5, pedR * 1.06},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
		doorW+0.12, doorH+0.12, 0.16,
	)
	ms.cabinet.addOrientedBox(
		mrddsVec3{0, padH + doorH*0.5, pedR * 1.11},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
		doorW, doorH, 0.09,
	)
	// Vertical service ladder on +X side of pedestal.
	ladX := pedR * 1.16
	ladW := math.Max(0.28, pedR*0.24)
	for _, sgn := range []float64{-1, 1} {
		ms.steelDark.addFrustum(
			mrddsVec3{ladX, padH, sgn * ladW * 0.5},
			mrddsVec3{ladX, slewY, sgn * ladW * 0.5},
			0.028, 0.028, 8, true, true,
		)
	}
	numRungs := int((slewY - padH) / 0.34)
	if numRungs < 4 {
		numRungs = 4
	}
	for r := 1; r < numRungs; r++ {
		ry := padH + (slewY-padH)*float64(r)/float64(numRungs)
		ms.steelDark.addFrustum(
			mrddsVec3{ladX, ry, -ladW * 0.5},
			mrddsVec3{ladX, ry, +ladW * 0.5},
			0.018, 0.018, 6, false, false,
		)
	}

	// Circular maintenance catwalk gallery just below slewing ring.
	catY := slewY - H*0.055
	catR := pedR * 1.38
	ms.steelDark.addFrustum(
		mrddsVec3{0, catY - 0.09, 0},
		mrddsVec3{0, catY, 0},
		catR, catR, 24, true, true,
	)
	railH := math.Min(1.05, H*0.12)
	ms.steelDark.addRingTube(
		mrddsVec3{0, catY + railH, 0},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 0, 1}, mrddsVec3{0, 1, 0},
		catR*0.97, 0.025, 24, 6,
	)
	ms.steelDark.addRingTube(
		mrddsVec3{0, catY + railH*0.52, 0},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 0, 1}, mrddsVec3{0, 1, 0},
		catR*0.97, 0.018, 24, 6,
	)
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2 * math.Pi
		px, pz := math.Cos(ang)*catR*0.97, math.Sin(ang)*catR*0.97
		ms.steelDark.addFrustum(
			mrddsVec3{px, catY, pz},
			mrddsVec3{px, catY + railH, pz},
			0.022, 0.022, 6, false, true,
		)
	}

	// 3. Azimuth slewing bearing ring + drive motors.
	ms.steelDark.addFrustum(
		mrddsVec3{0, slewY - H*0.04, 0},
		mrddsVec3{0, slewY + H*0.03, 0},
		pedR*1.04, pedR*1.04, 24, true, true,
	)
	// Accent hazard collar around slewing bearing.
	ms.accent.addFrustum(
		mrddsVec3{0, slewY - H*0.005, 0},
		mrddsVec3{0, slewY + H*0.012, 0},
		pedR*1.06, pedR*1.06, 24, true, true,
	)

	// 4. Rotating azimuth turret deck + twin A-frame yoke arms (in yaw frame yf, origin at (0, slewY, 0)).
	turretF := mrddsYawFrame(mrddsVec3{0, slewY, 0}, math.Atan2(yf.fwd.x, yf.fwd.z))
	turretW := math.Max(pedR*2.2, R*0.76)
	turretD := math.Max(pedR*2.0, R*0.58)
	turretH := math.Max(0.28, H*0.055)
	ms.structure.addFrameBox(turretF, 0, turretH*0.5, 0, turretW, turretH, turretD)

	// Twin A-frame yoke arms rising from turret deck to elevation pivot at y = H.
	armHalfSpan := R * 0.34
	armRise := H - (slewY + turretH)
	if armRise < 0.4 {
		armRise = 0.4
	}
	armW := math.Max(0.22, R*0.075)
	for _, side := range []float64{-1, 1} {
		xTop := side * armHalfSpan
		xBot := side * math.Max(armHalfSpan*1.12, pedR*0.85)
		pTop := turretF.toWorld(mrddsVec3{xTop, turretH + armRise, 0})
		pBotF := turretF.toWorld(mrddsVec3{xBot, turretH * 0.8, turretD * 0.36})
		pBotB := turretF.toWorld(mrddsVec3{xBot, turretH * 0.8, -turretD * 0.36})
		ms.structure.addBeam(pBotF, pTop, armW, armW*1.25)
		ms.structure.addBeam(pBotB, pTop, armW, armW*1.25)
		// Horizontal mid-brace between A-frame legs.
		pMidF := mrddsScale(mrddsAdd(pBotF, pTop), 0.5)
		pMidB := mrddsScale(mrddsAdd(pBotB, pTop), 0.5)
		ms.structure.addBeam(pMidF, pMidB, armW*0.75, armW*0.85)
		// Trunnion bearing pillow block at pivot.
		ms.steelDark.addFrustum(
			turretF.toWorld(mrddsVec3{xTop - armW*0.7, turretH + armRise, 0}),
			turretF.toWorld(mrddsVec3{xTop + armW*0.7, turretH + armRise, 0}),
			armW*0.95, armW*0.95, 16, true, true,
		)
	}

	// Elevation drive pinion gearbox housing centered on turret deck.
	gearBoxH := math.Min(armRise*0.42, R*0.18)
	ms.steelDark.addFrameBox(turretF, 0, turretH+gearBoxH*0.5, -turretD*0.12, armHalfSpan*0.65, gearBoxH, turretD*0.32)

	// Transceiver / telemetry electronics cabin mounted on rear of turret deck.
	cabW := turretW * 0.56
	cabH := math.Min(armRise*0.52, math.Max(0.65, R*0.16))
	cabD := turretD * 0.34
	cabZ := -turretD*0.5 - cabD*0.28
	ms.cabinet.addFrameBox(turretF, 0, turretH+cabH*0.5, cabZ, cabW, cabH, cabD)

	// Transceiver status LEDs (green + amber) on the electronics cabin rear panel.
	ledR := math.Max(0.028, cabH*0.06)
	ledZ := cabZ - cabD*0.5 - ledR*0.4
	ms.ledGreen.addEllipsoid(turretF.toWorld(mrddsVec3{-cabW * 0.22, turretH + cabH*0.72, ledZ}), ledR, ledR, ledR*0.6, 6, 10)
	ms.ledGreen.addEllipsoid(turretF.toWorld(mrddsVec3{-cabW * 0.10, turretH + cabH*0.72, ledZ}), ledR, ledR, ledR*0.6, 6, 10)
	ms.ledAmber.addEllipsoid(turretF.toWorld(mrddsVec3{+cabW * 0.14, turretH + cabH*0.72, ledZ}), ledR, ledR, ledR*0.6, 6, 10)

	// Secondary aviation warning beacon mast on left yoke shoulder.
	mastX := -armHalfSpan * (1.0 + rng.rangeFloat(0.02, 0.06))
	mastBase := turretF.toWorld(mrddsVec3{mastX, turretH + armRise + armW*0.6, 0})
	mastTop := turretF.toWorld(mrddsVec3{mastX, turretH + armRise + armW*0.6 + math.Max(0.45, R*0.10), 0})
	ms.steelDark.addFrustum(mastBase, mastTop, 0.022, 0.018, 8, true, true)
	bR := math.Max(0.045, R*0.022)
	ms.strobeRed.addEllipsoid(mrddsAdd(mastTop, mrddsVec3{0, bR * 0.9, 0}), bR, bR*1.2, bR, 8, 12)
}

// mrddsAddTacticalMount builds the military mobile satellite uplink skid base,
// 4 splayed hydraulic leveling outrigger legs with jack pads grounded at y=0,
// ruggedized transceiver rack, azimuth turret, yoke forks, and elevation actuator.
func mrddsAddTacticalMount(ms *mrddsMeshSet, yf mrddsFrame, opts mrddsOptions, rng *mrddsRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	skidR := math.Max(0.65, R*0.62)
	skidH := math.Max(0.16, H*0.08)
	slewY := H * 0.56
	if slewY < skidH+0.45 {
		slewY = skidH + 0.45
	}

	// 1. Heavy steel octagonal baseplate seated on ground clearance runners at y=0.
	ms.steelDark.addFrustum(
		mrddsVec3{0, 0, 0},
		mrddsVec3{0, skidH * 0.35, 0},
		skidR*0.92, skidR*0.95, 8, true, true,
	)
	ms.structure.addFrustum(
		mrddsVec3{0, skidH * 0.35, 0},
		mrddsVec3{0, skidH, 0},
		skidR*0.95, skidR*0.86, 8, false, true,
	)

	// 4 splayed hydraulic leveling outrigger legs with circular jack pads grounded at y=0.
	outR := skidR * 1.95
	padR := math.Max(0.16, skidR*0.24)
	padH := math.Max(0.06, skidH*0.42)
	for k := 0; k < 4; k++ {
		ang := (float64(k)*0.5 + 0.25) * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := mrddsVec3{skidR * 0.72 * ca, skidH * 0.85, skidR * 0.72 * sa}
		pOut := mrddsVec3{outR * ca, padH + skidH*0.55, outR * sa}
		ms.structure.addBeam(pIn, pOut, skidH*0.65, skidH*0.72)

		// Vertical screw-jack cylinder down to jack pad on y=0.
		ms.steelDark.addFrustum(
			mrddsVec3{outR * ca, padH, outR * sa},
			mrddsVec3{outR * ca, padH + skidH*1.45, outR * sa},
			padR*0.36, padR*0.36, 12, false, true,
		)
		ms.concrete.addFrustum(
			mrddsVec3{outR * ca, 0, outR * sa},
			mrddsVec3{outR * ca, padH, outR * sa},
			padR, padR*0.88, 12, true, true,
		)
		// Hazard accent ring on jack head.
		ms.accent.addFrustum(
			mrddsVec3{outR * ca, padH + skidH*1.25, outR * sa},
			mrddsVec3{outR * ca, padH + skidH*1.42, outR * sa},
			padR*0.42, padR*0.42, 12, true, true,
		)
	}

	// Ruggedized tactical transceiver / modem electronics rack bolted on the base deck.
	rackW := skidR * 0.72
	rackH := math.Min(slewY-skidH-0.12, math.Max(0.36, H*0.20))
	rackD := skidR * 0.46
	ms.cabinet.addOrientedBox(
		mrddsVec3{0, skidH + rackH*0.5, -skidR * 0.92},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
		rackW, rackH, rackD,
	)
	// Transceiver status LEDs on the ruggedized rack front face.
	ledR := math.Max(0.018, rackH*0.065)
	ledZ := -skidR*0.92 - rackD*0.5 - ledR*0.4
	ms.ledGreen.addEllipsoid(mrddsVec3{-rackW * 0.24, skidH + rackH*0.72, ledZ}, ledR, ledR, ledR*0.6, 6, 10)
	ms.ledGreen.addEllipsoid(mrddsVec3{-rackW * 0.12, skidH + rackH*0.72, ledZ}, ledR, ledR, ledR*0.6, 6, 10)
	ms.ledAmber.addEllipsoid(mrddsVec3{+rackW * 0.18, skidH + rackH*0.72, ledZ}, ledR, ledR, ledR*0.6, 6, 10)

	// 2. Compact armored pedestal column + slewing collar.
	pedR := skidR * 0.42
	ms.structure.addFrustum(
		mrddsVec3{0, skidH, 0},
		mrddsVec3{0, slewY - 0.08, 0},
		pedR*1.12, pedR*0.92, 16, false, true,
	)
	ms.steelDark.addFrustum(
		mrddsVec3{0, slewY - 0.08, 0},
		mrddsVec3{0, slewY + 0.06, 0},
		pedR*1.10, pedR*1.10, 18, true, true,
	)

	// 3. Rotating azimuth turret & twin box-beam yoke forks.
	turretF := mrddsYawFrame(mrddsVec3{0, slewY, 0}, math.Atan2(yf.fwd.x, yf.fwd.z))
	armHalfSpan := R * 0.38
	turretW := math.Max(armHalfSpan*2.2, pedR*2.2)
	turretD := math.Max(pedR*2.1, R*0.44)
	turretH := math.Max(0.14, H*0.06)
	ms.structure.addFrameBox(turretF, 0, turretH*0.5, 0, turretW, turretH, turretD)

	armRise := H - (slewY + turretH)
	if armRise < 0.28 {
		armRise = 0.28
	}
	armW := math.Max(0.10, R*0.09)
	for _, side := range []float64{-1, 1} {
		xOff := side * armHalfSpan
		ms.structure.addFrameBox(turretF, xOff, turretH+armRise*0.5, 0, armW, armRise, armW*1.6)
		// Gusset plate brace.
		ms.structure.addBeam(
			turretF.toWorld(mrddsVec3{xOff, turretH + armRise*0.45, 0}),
			turretF.toWorld(mrddsVec3{xOff * 0.65, turretH, 0}),
			armW*0.65, armW*0.85,
		)
		// Trunnion bearing cap.
		ms.steelDark.addFrustum(
			turretF.toWorld(mrddsVec3{xOff - armW*0.72, turretH + armRise, 0}),
			turretF.toWorld(mrddsVec3{xOff + armW*0.72, turretH + armRise, 0}),
			armW*0.95, armW*0.95, 14, true, true,
		)
	}

	// Hydraulic/ball-screw elevation linear actuator from rear turret to dish cradle.
	actBase := turretF.toWorld(mrddsVec3{0, turretH + 0.05, -turretD * 0.36})
	elevRad := opts.Elev * math.Pi / 180.0
	actAnchorLocal := mrddsVec3{0, -R * 0.24 * math.Cos(elevRad), -R*0.24*math.Sin(elevRad) - R*0.08}
	actTop := turretF.toWorld(mrddsVec3{actAnchorLocal.x, turretH + armRise + actAnchorLocal.y, actAnchorLocal.z})
	actMid := mrddsScale(mrddsAdd(actBase, actTop), 0.55)
	ms.steelDark.addFrustum(actBase, actMid, math.Max(0.04, R*0.032), math.Max(0.04, R*0.032), 10, true, true)
	ms.feedMetal.addFrustum(actMid, actTop, math.Max(0.022, R*0.018), math.Max(0.022, R*0.018), 10, false, true)

	// Tactical strobe beacon on right yoke shoulder.
	mastX := armHalfSpan * (1.0 + rng.rangeFloat(0.02, 0.05))
	mastBase := turretF.toWorld(mrddsVec3{mastX, turretH + armRise + armW*0.5, 0})
	mastTop := turretF.toWorld(mrddsVec3{mastX, turretH + armRise + armW*0.5 + math.Max(0.22, R*0.12), 0})
	ms.steelDark.addFrustum(mastBase, mastTop, 0.016, 0.014, 8, true, true)
	bR := math.Max(0.032, R*0.028)
	ms.strobeRed.addEllipsoid(mrddsAdd(mastTop, mrddsVec3{0, bR * 0.85, 0}), bR, bR*1.15, bR, 8, 10)
}

// mrddsAddRooftopMount builds a non-penetrating ballasted rooftop H-frame sled with
// 4 concrete ballast blocks grounded at y=0, braced galvanized monopole mast,
// weatherproof ODU telecom transceiver cabinet with status LEDs, azimuth collar,
// elevation clevis yoke, and mast-top aviation warning strobe.
func mrddsAddRooftopMount(ms *mrddsMeshSet, yf mrddsFrame, opts mrddsOptions, rng *mrddsRNG) {
	R := opts.Diameter * 0.5
	H := opts.Height

	sledHalfX := math.Max(0.55, R*0.88)
	sledHalfZ := math.Max(0.65, R*0.95)
	beamH := math.Max(0.06, H*0.032)

	// 1. Non-penetrating rooftop galvanized steel H-frame sled grounded at y=0.
	ms.steelDark.addOrientedBox(
		mrddsVec3{-sledHalfX, beamH * 0.5, 0},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
		beamH*1.2, beamH, sledHalfZ*2,
	)
	ms.steelDark.addOrientedBox(
		mrddsVec3{+sledHalfX, beamH * 0.5, 0},
		mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
		beamH*1.2, beamH, sledHalfZ*2,
	)
	for _, zOff := range []float64{-sledHalfZ * 0.65, 0, +sledHalfZ * 0.65} {
		ms.steelDark.addOrientedBox(
			mrddsVec3{0, beamH * 0.5, zOff},
			mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
			sledHalfX*2, beamH, beamH*1.2,
		)
	}

	// 4 concrete ballast blocks resting in the sled trays (also grounded cleanly at y=beamH).
	blkW := sledHalfX * 0.52
	blkH := math.Max(0.14, H*0.075)
	blkD := sledHalfZ * 0.55
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			jitter := rng.rangeFloat(-0.015, 0.015)
			ms.concrete.addOrientedBox(
				mrddsVec3{sx * sledHalfX * 0.62, beamH + blkH*0.5, sz*sledHalfZ*0.58 + jitter},
				mrddsVec3{1, 0, 0}, mrddsVec3{0, 1, 0}, mrddsVec3{0, 0, 1},
				blkW, blkH, blkD,
			)
		}
	}

	// 2. Central galvanized monopole mast rising above the elevation pivot.
	mastR := math.Max(0.055, math.Min(R*0.11, H*0.045))
	mastTopY := H + math.Max(0.45, R*0.55)
	ms.structure.addFrustum(
		mrddsVec3{0, beamH, 0},
		mrddsVec3{0, mastTopY, 0},
		mastR*1.12, mastR, 16, false, true,
	)
	// Base flange plate at mast root.
	ms.steelDark.addFrustum(
		mrddsVec3{0, beamH, 0},
		mrddsVec3{0, beamH + 0.06, 0},
		mastR*2.4, mastR*2.2, 12, false, true,
	)

	// 3 diagonal tubular guy-struts bracing the monopole mast to the sled corners.
	braceTopY := math.Min(H*0.62, mastTopY*0.55)
	for k := 0; k < 3; k++ {
		ang := float64(k)*2*math.Pi/3.0 + math.Pi/6.0
		pFoot := mrddsVec3{math.Cos(ang) * sledHalfX * 0.92, beamH, math.Sin(ang) * sledHalfZ * 0.92}
		pMast := mrddsVec3{math.Cos(ang) * mastR, braceTopY, math.Sin(ang) * mastR}
		ms.steelDark.addFrustum(pFoot, pMast, mastR*0.36, mastR*0.32, 8, true, true)
	}

	// Mast-top aviation obstruction warning strobe beacon.
	bR := math.Max(0.036, mastR*0.72)
	ms.accent.addFrustum(
		mrddsVec3{0, mastTopY, 0},
		mrddsVec3{0, mastTopY + bR*0.7, 0},
		mastR*1.15, bR*1.05, 12, true, true,
	)
	ms.strobeRed.addEllipsoid(
		mrddsVec3{0, mastTopY + bR*1.55, 0},
		bR, bR*1.25, bR, 8, 12,
	)

	// 3. Weatherproof outdoor ODU telecom transceiver cabinet strapped to the mast.
	yawRad := math.Atan2(yf.fwd.x, yf.fwd.z)
	collarF := mrddsYawFrame(mrddsVec3{0, H, 0}, yawRad)
	oduY := H * 0.56
	oduF := mrddsYawFrame(mrddsVec3{0, oduY, 0}, yawRad)
	oduW := math.Max(0.24, R*0.36)
	oduH := math.Max(0.32, H*0.18)
	oduD := math.Max(0.14, R*0.22)
	ms.cabinet.addFrameBox(oduF, 0, 0, -(mastR + oduD*0.55), oduW, oduH, oduD)
	// Transceiver status LEDs on ODU bottom-side / front telemetry strip.
	ledR := math.Max(0.014, oduH*0.05)
	ledZ := -(mastR + oduD*1.08 + ledR*0.3)
	ms.ledGreen.addEllipsoid(oduF.toWorld(mrddsVec3{-oduW * 0.24, oduH * 0.25, ledZ}), ledR, ledR, ledR*0.6, 6, 10)
	ms.ledGreen.addEllipsoid(oduF.toWorld(mrddsVec3{-oduW * 0.08, oduH * 0.25, ledZ}), ledR, ledR, ledR*0.6, 6, 10)
	ms.ledAmber.addEllipsoid(oduF.toWorld(mrddsVec3{+oduW * 0.16, oduH * 0.25, ledZ}), ledR, ledR, ledR*0.6, 6, 10)

	// 4. Azimuth U-bolt clamp collar & twin-plate elevation clevis yoke at y = H.
	ms.steelDark.addFrustum(
		mrddsVec3{0, H - mastR*2.2, 0},
		mrddsVec3{0, H + mastR*2.2, 0},
		mastR*1.45, mastR*1.45, 16, true, true,
	)
	armHalfSpan := R * 0.30
	clevisW := math.Max(0.04, R*0.055)
	for _, side := range []float64{-1, 1} {
		xOff := side * armHalfSpan
		ms.structure.addBeam(
			collarF.toWorld(mrddsVec3{side * mastR * 1.1, 0, 0}),
			collarF.toWorld(mrddsVec3{xOff, 0, 0}),
			clevisW*1.3, clevisW*1.6,
		)
		ms.steelDark.addFrustum(
			collarF.toWorld(mrddsVec3{xOff - clevisW*0.7, 0, 0}),
			collarF.toWorld(mrddsVec3{xOff + clevisW*0.7, 0, 0}),
			clevisW*1.1, clevisW*1.1, 12, true, true,
		)
	}
}

type mrddsPalette struct {
	surface      math3d.Vec4
	surfaceRough float32
	surfaceMetal float32
	structure    math3d.Vec4
	structRough  float32
	structMetal  float32
	steelDark    math3d.Vec4
	concrete     math3d.Vec4
	feedMetal    math3d.Vec4
	cabinet      math3d.Vec4
	accent       math3d.Vec4
}

func mrddsGetPalette(preset string) mrddsPalette {
	switch preset {
	case "olive":
		return mrddsPalette{
			surface:      math3d.Vec4{X: 0.31, Y: 0.34, Z: 0.24, W: 1},
			surfaceRough: 0.68,
			surfaceMetal: 0.18,
			structure:    math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.20, W: 1},
			structRough:  0.64,
			structMetal:  0.38,
			steelDark:    math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.14, W: 1},
			concrete:     math3d.Vec4{X: 0.36, Y: 0.35, Z: 0.32, W: 1},
			feedMetal:    math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.44, W: 1},
			cabinet:      math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.19, W: 1},
			accent:       math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.12, W: 1},
		}
	case "arctic":
		return mrddsPalette{
			surface:      math3d.Vec4{X: 0.90, Y: 0.93, Z: 0.96, W: 1},
			surfaceRough: 0.44,
			surfaceMetal: 0.14,
			structure:    math3d.Vec4{X: 0.72, Y: 0.78, Z: 0.84, W: 1},
			structRough:  0.50,
			structMetal:  0.34,
			steelDark:    math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.28, W: 1},
			concrete:     math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1},
			feedMetal:    math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.84, W: 1},
			cabinet:      math3d.Vec4{X: 0.56, Y: 0.64, Z: 0.72, W: 1},
			accent:       math3d.Vec4{X: 0.86, Y: 0.26, Z: 0.10, W: 1},
		}
	case "weathered":
		return mrddsPalette{
			surface:      math3d.Vec4{X: 0.72, Y: 0.69, Z: 0.64, W: 1},
			surfaceRough: 0.74,
			surfaceMetal: 0.22,
			structure:    math3d.Vec4{X: 0.44, Y: 0.36, Z: 0.30, W: 1},
			structRough:  0.76,
			structMetal:  0.48,
			steelDark:    math3d.Vec4{X: 0.22, Y: 0.18, Z: 0.16, W: 1},
			concrete:     math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.43, W: 1},
			feedMetal:    math3d.Vec4{X: 0.62, Y: 0.48, Z: 0.30, W: 1},
			cabinet:      math3d.Vec4{X: 0.38, Y: 0.40, Z: 0.38, W: 1},
			accent:       math3d.Vec4{X: 0.70, Y: 0.24, Z: 0.12, W: 1},
		}
	case "industrial":
		return mrddsPalette{
			surface:      math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.85, W: 1},
			surfaceRough: 0.46,
			surfaceMetal: 0.24,
			structure:    math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1},
			structRough:  0.48,
			structMetal:  0.66,
			steelDark:    math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1},
			concrete:     math3d.Vec4{X: 0.56, Y: 0.56, Z: 0.54, W: 1},
			feedMetal:    math3d.Vec4{X: 0.74, Y: 0.62, Z: 0.36, W: 1},
			cabinet:      math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.50, W: 1},
			accent:       math3d.Vec4{X: 0.88, Y: 0.34, Z: 0.08, W: 1},
		}
	default: // white
		return mrddsPalette{
			surface:      math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.90, W: 1},
			surfaceRough: 0.42,
			surfaceMetal: 0.16,
			structure:    math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1},
			structRough:  0.46,
			structMetal:  0.38,
			steelDark:    math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1},
			concrete:     math3d.Vec4{X: 0.58, Y: 0.58, Z: 0.56, W: 1},
			feedMetal:    math3d.Vec4{X: 0.78, Y: 0.74, Z: 0.66, W: 1},
			cabinet:      math3d.Vec4{X: 0.32, Y: 0.38, Z: 0.44, W: 1},
			accent:       math3d.Vec4{X: 0.84, Y: 0.22, Z: 0.10, W: 1},
		}
	}
}

func mrddsBuildScene(opts mrddsOptions) (*scenemodel.Built, mrddsReport, error) {
	rng := mrddsNewRNG(opts.Seed)
	var ms mrddsMeshSet

	yawRad := opts.Yaw * math.Pi / 180.0
	elevRad := opts.Elev * math.Pi / 180.0
	pivot := mrddsVec3{0, opts.Height, 0}

	yf := mrddsYawFrame(mrddsVec3{0, 0, 0}, yawRad)
	df := mrddsDishFrame(pivot, yawRad, elevRad)

	switch opts.Style {
	case "tactical":
		mrddsAddTacticalMount(&ms, yf, opts, rng)
	case "rooftop":
		mrddsAddRooftopMount(&ms, yf, opts, rng)
	default:
		mrddsAddObservatoryMount(&ms, yf, opts, rng)
	}
	mrddsAddParabolicDish(&ms, df, opts, rng)

	pal := mrddsGetPalette(opts.Material)
	var strobeEmissive, greenEmissive, amberEmissive math3d.Vec3
	if opts.Lit {
		strobeEmissive = math3d.Vec3{X: 3.4, Y: 0.25, Z: 0.12}
		greenEmissive = math3d.Vec3{X: 0.18, Y: 2.6, Z: 0.45}
		amberEmissive = math3d.Vec3{X: 2.8, Y: 1.5, Z: 0.12}
	}

	type mrddsMatDef struct {
		sub *mrddsSubmesh
		mat scenemodel.Material
	}
	matDefs := []mrddsMatDef{
		{
			sub: &ms.surface,
			mat: scenemodel.Material{
				Name:      "radiodish_surface",
				BaseColor: pal.surface,
				Roughness: pal.surfaceRough,
				Metallic:  pal.surfaceMetal,
			},
		},
		{
			sub: &ms.structure,
			mat: scenemodel.Material{
				Name:      "radiodish_structure",
				BaseColor: pal.structure,
				Roughness: pal.structRough,
				Metallic:  pal.structMetal,
			},
		},
		{
			sub: &ms.steelDark,
			mat: scenemodel.Material{
				Name:      "radiodish_steel_dark",
				BaseColor: pal.steelDark,
				Roughness: 0.48,
				Metallic:  0.76,
			},
		},
		{
			sub: &ms.concrete,
			mat: scenemodel.Material{
				Name:      "radiodish_concrete",
				BaseColor: pal.concrete,
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			sub: &ms.feedMetal,
			mat: scenemodel.Material{
				Name:      "radiodish_feed_metal",
				BaseColor: pal.feedMetal,
				Roughness: 0.28,
				Metallic:  0.86,
			},
		},
		{
			sub: &ms.cabinet,
			mat: scenemodel.Material{
				Name:      "radiodish_cabinet",
				BaseColor: pal.cabinet,
				Roughness: 0.54,
				Metallic:  0.34,
			},
		},
		{
			sub: &ms.accent,
			mat: scenemodel.Material{
				Name:      "radiodish_accent",
				BaseColor: pal.accent,
				Roughness: 0.44,
				Metallic:  0.14,
			},
		},
		{
			sub: &ms.strobeRed,
			mat: scenemodel.Material{
				Name:      "radiodish_strobe_red",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.08, W: 1},
				Roughness: 0.22,
				Metallic:  0.06,
				Emissive:  strobeEmissive,
			},
		},
		{
			sub: &ms.ledGreen,
			mat: scenemodel.Material{
				Name:      "radiodish_led_green",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.68, Z: 0.22, W: 1},
				Roughness: 0.24,
				Metallic:  0.06,
				Emissive:  greenEmissive,
			},
		},
		{
			sub: &ms.ledAmber,
			mat: scenemodel.Material{
				Name:      "radiodish_led_amber",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.54, Z: 0.08, W: 1},
				Roughness: 0.24,
				Metallic:  0.06,
				Emissive:  amberEmissive,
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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("radiodish")
	if err := root.AddChild(node); err != nil {
		return nil, mrddsReport{}, fmt.Errorf("gen mesh radiodish: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radiodish": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radiodish",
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

	rep := mrddsReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Diameter:  opts.Diameter,
		Height:    opts.Height,
		Yaw:       opts.Yaw,
		Elev:      opts.Elev,
		Ribs:      opts.Ribs,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrddsCleanVec3(bMin),
		BoundsMax: mrddsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrddsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshradiodish-*.tmp")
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

func mrddsWriteGLB(outPath string, opts mrddsOptions) (mrddsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrddsReport{}, errors.New("gen mesh radiodish: output path is required")
	}

	built, rep, err := mrddsBuildScene(opts)
	if err != nil {
		return mrddsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrddsReport{}, fmt.Errorf("gen mesh radiodish: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrddsReport{}, fmt.Errorf("gen mesh radiodish: mkdir: %w", err)
	}
	if err := mrddsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrddsReport{}, fmt.Errorf("gen mesh radiodish: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
