package meshgl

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
	mgldpDefaultStyle = "sailplane"
	mgldpDefaultSeed  = int64(1)
	mgldpMinDim       = 0.5
	mgldpMaxDim       = 40.0
	mgldpMinBank      = -15.0
	mgldpMaxBank      = 15.0
)

type mgldpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Bank   float64
	Seed   int64
}

type mgldpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bank      float64    `json:"bank"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgldpResult struct {
	clikit.Result
	mgldpReport
}

func mgldpDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "vintage":
		return 10.6, 5.4, 1.95
	case "trike":
		return 9.6, 3.4, 2.85
	default: // sailplane
		return 15.0, 6.8, 1.55
	}
}

func mgldpValidStyle(style string) bool {
	switch style {
	case "sailplane", "vintage", "trike":
		return true
	default:
		return false
	}
}

// mgldpStyles maps the -style values of gen mesh glider that build the fiberglass competition sailplane, 1930s wooden primary glider and flex-wing hang-glider trike kiln gen mesh gliderplane made, before it was merged into glider, to that builder's own style names.
var mgldpStyles = map[string]string{"competition": "sailplane", "vintage": "vintage", "trike": "trike"}

// mgldpOnly are the flags that only those presets read.
var mgldpOnly = []string{"height", "bank"}

// mgldpFlags are those presets' own flags.
type mgldpFlags struct {
	height float64
	bank   float64
}

func (f *mgldpFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.height, "height", 0, "with -style competition, vintage or trike, overall `height` in metres (0 uses the style's own)")
	fs.Float64Var(&f.bank, "bank", 0, "with -style competition, vintage or trike, wing bank roll `angle` in degrees (-15..15)")
}

// mgldpArgs are the glider flags those presets read besides their own.
type mgldpArgs struct {
	preset           string
	wingspan, length float64
	seed             int64
	out              string
	asJSON           bool
	flags            mgldpFlags
}

func mgldpPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mgldpRun builds -style competition, vintage or trike with those builds' own defaults for every flag left unset: a size of 0, which takes each build's own size, no bank and seed 1.
func mgldpRun(a *clikit.IO, set map[string]bool, v mgldpArgs) error {
	for _, name := range []string{"dihedral", "sweep-angle", "winglets", "segments", "wing-color", "accent-color", "frame-color", "glass-color", "glow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	width := mgldpPick(set, "wingspan", v.wingspan, 0)
	depth := mgldpPick(set, "length", v.length, 0)
	height := v.flags.height
	bank := v.flags.bank
	seed := mgldpPick(set, "seed", v.seed, mgldpDefaultSeed)

	for _, dim := range []struct {
		name string
		val  float64
	}{
		{"-wingspan", width},
		{"-length", depth},
		{"-height", height},
	} {
		if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) {
			return clikit.Usagef("%s must be finite, got %v", dim.name, dim.val)
		}
		if dim.val != 0 && (dim.val < mgldpMinDim || dim.val > mgldpMaxDim) {
			return clikit.Usagef("%s must be 0 or in [%v, %v] with -style %s, got %v", dim.name, mgldpMinDim, mgldpMaxDim, v.preset, dim.val)
		}
	}

	if math.IsNaN(bank) || math.IsInf(bank, 0) || bank < mgldpMinBank || bank > mgldpMaxBank {
		return clikit.Usagef("-bank must be finite and in [%v, %v], got %v", mgldpMinBank, mgldpMaxBank, bank)
	}

	opts := mgldpOptions{
		Style:  mgldpStyles[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Bank:   bank,
		Seed:   seed,
	}

	rep, err := mgldpWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mgldpResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshglider"},
		mgldpReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, wingspan=%.2fm, length=%.2fm, height=%.2fm, bank=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Bank,
			rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mgldpRNG struct {
	state uint64
}

func mgldpNewRNG(seed int64) *mgldpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgldpRNG{state: s}
}

func (r *mgldpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgldpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgldpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & Submesh Accumulator
// -----------------------------------------------------------------------------

type mgldpMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mgldpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgldpEntry struct {
	name string
	spec mgldpMatSpec
	sub  *mgldpSubmesh
}

type mgldpBuilder struct {
	entries map[string]*mgldpEntry
	order   []string
}

func mgldpNewBuilder() *mgldpBuilder {
	return &mgldpBuilder{
		entries: make(map[string]*mgldpEntry),
	}
}

func (b *mgldpBuilder) mat(name string, spec mgldpMatSpec) *mgldpSubmesh {
	if e, ok := b.entries[name]; ok {
		return e.sub
	}
	sub := &mgldpSubmesh{}
	b.entries[name] = &mgldpEntry{
		name: name,
		spec: spec,
		sub:  sub,
	}
	b.order = append(b.order, name)
	return sub
}

// -----------------------------------------------------------------------------
// Vector & Geometry Primitives
// -----------------------------------------------------------------------------

func mgldpV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mgldpV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mgldpAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mgldpSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mgldpScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func mgldpCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mgldpDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mgldpLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
}

func mgldpNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mgldpLen(v)
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mgldpRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	return mgldpV3(x, y, z)
}

func (s *mgldpSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	gn := mgldpCross(mgldpSub(p1, p0), mgldpSub(p2, p0))
	if mgldpLen(gn) < 1e-10 {
		return
	}
	n = mgldpNormalize(n)
	if mgldpDot(gn, n) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mgldpSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n = mgldpNormalize(n)
	gn := mgldpCross(mgldpSub(p1, p0), mgldpSub(p2, p0))
	if mgldpDot(gn, n) < 0 {
		p1, p3 = p3, p1
		uv1, uv3 = uv3, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mgldpSubmesh) addQuadSmooth(p0, p1, p2, p3, n0, n1, n2, n3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n0 = mgldpNormalize(n0)
	n1 = mgldpNormalize(n1)
	n2 = mgldpNormalize(n2)
	n3 = mgldpNormalize(n3)
	avgN := mgldpNormalize(mgldpAdd(mgldpAdd(n0, n1), mgldpAdd(n2, n3)))
	gn := mgldpCross(mgldpSub(p1, p0), mgldpSub(p2, p0))
	if mgldpLen(gn) < 1e-10 {
		gn = mgldpCross(mgldpSub(p2, p0), mgldpSub(p3, p0))
	}
	if mgldpDot(gn, avgN) < 0 {
		p1, p3 = p3, p1
		n1, n3 = n3, n1
		uv1, uv3 = uv3, uv1
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n0, n1, n2, n3)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mgldpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (s *mgldpSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := mgldpV3(cx, cy, cz)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return mgldpAdd(center, mgldpRotateEuler(mgldpV3(lx, ly, lz), rx, ry, rz))
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		return mgldpNormalize(mgldpRotateEuler(mgldpV3(nx, ny, nz), rx, ry, rz))
	}

	u00, u10, u11, u01 := mgldpV2(0, 0), mgldpV2(1, 0), mgldpV2(1, 1), mgldpV2(0, 1)
	// +X
	s.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), u00, u10, u11, u01)
	// -X
	s.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), u00, u10, u11, u01)
	// +Y
	s.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), u00, u10, u11, u01)
	// -Y
	s.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), u00, u10, u11, u01)
	// +Z
	s.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), u00, u10, u11, u01)
	// -Z
	s.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), u00, u10, u11, u01)
}

// addTube creates a tapered cylinder between p0 and p1 with radii r0 and r1.
func (s *mgldpSubmesh) addTube(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 || (r0 <= 0 && r1 <= 0) {
		return
	}
	axis := mgldpSub(p1, p0)
	length := mgldpLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mgldpScale(axis, float32(1.0/length))

	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	uAxis := mgldpNormalize(mgldpCross(ref, dir))
	vAxis := mgldpNormalize(mgldpCross(dir, uAxis))

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	norms := make([]math3d.Vec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := mgldpAdd(mgldpScale(uAxis, ca), mgldpScale(vAxis, sa))
		ring0[i] = mgldpAdd(p0, mgldpScale(radial, float32(r0)))
		ring1[i] = mgldpAdd(p1, mgldpScale(radial, float32(r1)))
		norms[i] = mgldpNormalize(mgldpAdd(radial, mgldpScale(dir, float32(slope))))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addQuadSmooth(
			ring0[i], ring0[j], ring1[j], ring1[i],
			norms[i], norms[j], norms[j], norms[i],
			mgldpV2(u0, 0), mgldpV2(u1, 0), mgldpV2(u1, 1), mgldpV2(u0, 1),
		)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mgldpScale(dir, -1)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(p0, ring0[j], ring0[i], n0, mgldpV2(0.5, 0.5), mgldpV2(1, 0.5), mgldpV2(0.5, 1))
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTri(p1, ring1[i], ring1[j], dir, mgldpV2(0.5, 0.5), mgldpV2(1, 0.5), mgldpV2(0.5, 1))
		}
	}
}

// addWheelX creates a wheel centered at (cx, cy, cz) whose axle lies along the X axis.
func (s *mgldpSubmesh) addWheelX(cx, cy, cz, radius, width float64, segs int) {
	p0 := mgldpV3(cx-width*0.5, cy, cz)
	p1 := mgldpV3(cx+width*0.5, cy, cz)
	s.addTube(p0, p1, radius, radius, segs, true, true)
}

// addLoft connects a sequence of closed cross-section rings into a smooth manifold surface.
// Each ring must have the same vertex count >= 3.
func (s *mgldpSubmesh) addLoft(rings [][]math3d.Vec3, capStart, capEnd bool) {
	nRings := len(rings)
	if nRings < 2 {
		return
	}
	nPts := len(rings[0])
	if nPts < 3 {
		return
	}

	// Compute ring centers for outward radial reference normals.
	centers := make([]math3d.Vec3, nRings)
	for r := 0; r < nRings; r++ {
		var sum math3d.Vec3
		for _, p := range rings[r] {
			sum = mgldpAdd(sum, p)
		}
		centers[r] = mgldpScale(sum, float32(1.0/float64(nPts)))
	}

	// Estimate per-vertex smooth outward normals.
	normals := make([][]math3d.Vec3, nRings)
	for r := 0; r < nRings; r++ {
		normals[r] = make([]math3d.Vec3, nPts)
		rPrev := r - 1
		if rPrev < 0 {
			rPrev = 0
		}
		rNext := r + 1
		if rNext >= nRings {
			rNext = nRings - 1
		}
		// The normals of a ring all turn to the same side of the skin, the one most of them face the outside on: under a cambered wing the skin near the trailing edge faces the ring's center.
		var outward float32
		for i := 0; i < nPts; i++ {
			iPrev := (i - 1 + nPts) % nPts
			iNext := (i + 1) % nPts
			tRing := mgldpSub(rings[r][iNext], rings[r][iPrev])
			tLong := mgldpSub(rings[rNext][i], rings[rPrev][i])
			n := mgldpCross(tLong, tRing)
			outward += mgldpDot(n, mgldpSub(rings[r][i], centers[r]))
			normals[r][i] = n
		}
		for i, n := range normals[r] {
			if mgldpLen(n) < 1e-8 {
				n = mgldpSub(rings[r][i], centers[r])
			} else if outward < 0 {
				n = mgldpScale(n, -1)
			}
			normals[r][i] = mgldpNormalize(n)
		}
	}

	for r := 0; r < nRings-1; r++ {
		v0 := float64(r) / float64(nRings-1)
		v1 := float64(r+1) / float64(nRings-1)
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			u0 := float64(i) / float64(nPts)
			u1 := float64(i+1) / float64(nPts)
			s.addQuadSmooth(
				rings[r][i], rings[r][j], rings[r+1][j], rings[r+1][i],
				normals[r][i], normals[r][j], normals[r+1][j], normals[r+1][i],
				mgldpV2(u0, v0), mgldpV2(u1, v0), mgldpV2(u1, v1), mgldpV2(u0, v1),
			)
		}
	}

	if capStart {
		c := centers[0]
		dir := mgldpNormalize(mgldpSub(centers[0], centers[1]))
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			s.addTri(c, rings[0][i], rings[0][j], dir, mgldpV2(0.5, 0.5), mgldpV2(1, 0.5), mgldpV2(0.5, 1))
		}
	}
	if capEnd {
		last := nRings - 1
		c := centers[last]
		dir := mgldpNormalize(mgldpSub(centers[last], centers[last-1]))
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			s.addTri(c, rings[last][i], rings[last][j], dir, mgldpV2(0.5, 0.5), mgldpV2(1, 0.5), mgldpV2(0.5, 1))
		}
	}
}

// mgldpEllipseRing builds a closed ring in the XY plane centered at (0, cy, z) with semi-axes rx, ry.
func mgldpEllipseRing(cy, z, rx, ry float64, segs int) []math3d.Vec3 {
	ring := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		ring[i] = mgldpV3(rx*math.Cos(a), cy+ry*math.Sin(a), z)
	}
	return ring
}

// mgldpAirfoilProfile returns closed 2D airfoil coordinates (dz along chord +Z=LE, -Z=TE; dy vertical)
// for a NACA-like cambered airfoil of given chord, thickness, and camber ratio.
func mgldpAirfoilProfile(chord, thickness, camber float64, halfSegs int) [][2]float64 {
	// Upper surface from LE (t=0) to TE (t=1), then lower surface from TE back to LE.
	pts := make([][2]float64, 0, halfSegs*2)
	eval := func(t float64) (yt, yc float64) {
		// NACA 4-digit thickness distribution (blunted slightly at TE for clean shading).
		yt = 5.0 * thickness * (0.2969*math.Sqrt(t) - 0.1260*t - 0.3516*t*t + 0.2843*t*t*t - 0.1015*t*t*t*t)
		if yt < 0.002*chord {
			yt = 0.002 * chord
		}
		yc = 4.0 * camber * chord * t * (1.0 - t)
		return yt, yc
	}
	// Upper surface LE -> TE (exclude duplicate TE)
	for i := 0; i < halfSegs; i++ {
		theta := math.Pi * float64(i) / float64(halfSegs)
		t := 0.5 * (1.0 - math.Cos(theta))
		yt, yc := eval(t)
		dz := (0.28 - t) * chord // quarter-chord near z=0
		pts = append(pts, [2]float64{dz, yc + yt})
	}
	// Lower surface TE -> LE
	for i := halfSegs; i > 0; i-- {
		theta := math.Pi * float64(i) / float64(halfSegs)
		t := 0.5 * (1.0 - math.Cos(theta))
		yt, yc := eval(t)
		dz := (0.28 - t) * chord
		pts = append(pts, [2]float64{dz, yc - yt})
	}
	return pts
}

type mgldpWingStation struct {
	x         float64
	y         float64
	z         float64
	chord     float64
	thickness float64
	camber    float64
	twistRad  float64 // pitch washout around X
	rollRad   float64 // local dihedral/winglet cant around Z
}

// addAirfoilLoft builds a lofted wing or stabilizer from spanwise stations.
func (s *mgldpSubmesh) addAirfoilLoft(stations []mgldpWingStation, halfSegs int, capStart, capEnd bool) {
	if len(stations) < 2 {
		return
	}
	rings := make([][]math3d.Vec3, len(stations))
	for si, st := range stations {
		prof := mgldpAirfoilProfile(st.chord, st.thickness, st.camber, halfSegs)
		ring := make([]math3d.Vec3, len(prof))
		ct, stw := math.Cos(st.twistRad), math.Sin(st.twistRad)
		cr, sr := math.Cos(st.rollRad), math.Sin(st.rollRad)
		for pi, pt := range prof {
			// Local chord in Z, thickness in Y; twist around X, then cant around Z.
			lz := pt[0]*ct - pt[1]*stw
			ly := pt[0]*stw + pt[1]*ct
			rx := -ly * sr
			ry := ly * cr
			ring[pi] = mgldpV3(st.x+rx, st.y+ry, st.z+lz)
		}
		rings[si] = ring
	}
	s.addLoft(rings, capStart, capEnd)
}

// addVerticalAirfoilLoft builds a vertical fin/rudder lofted along Y.
func (s *mgldpSubmesh) addVerticalAirfoilLoft(stations []mgldpWingStation, halfSegs int, capStart, capEnd bool) {
	if len(stations) < 2 {
		return
	}
	rings := make([][]math3d.Vec3, len(stations))
	for si, st := range stations {
		prof := mgldpAirfoilProfile(st.chord, st.thickness, 0, halfSegs)
		ring := make([]math3d.Vec3, len(prof))
		for pi, pt := range prof {
			ring[pi] = mgldpV3(st.x+pt[1], st.y, st.z+pt[0])
		}
		rings[si] = ring
	}
	s.addLoft(rings, capStart, capEnd)
}

// -----------------------------------------------------------------------------
// Style 1: Modern High-Aspect Fiberglass Competition Sailplane
// -----------------------------------------------------------------------------

func mgldpBuildSailplane(b *mgldpBuilder, span, length, height float64, rng *mgldpRNG) {
	gelcoat := b.mat("gelcoat_white", mgldpMatSpec{
		color: [3]float32{0.95, 0.96, 0.98}, roughness: 0.16, metallic: 0.02,
	})
	trimOrange := b.mat("trim_neon_orange", mgldpMatSpec{
		color: [3]float32{0.98, 0.27, 0.06}, roughness: 0.22, metallic: 0.05,
	})
	canopy := b.mat("canopy_acrylic", mgldpMatSpec{
		color: [3]float32{0.13, 0.24, 0.36}, roughness: 0.08, metallic: 0.18,
	})
	coaming := b.mat("cockpit_coaming", mgldpMatSpec{
		color: [3]float32{0.12, 0.13, 0.15}, roughness: 0.78, metallic: 0.08,
	})
	rubber := b.mat("tire_rubber", mgldpMatSpec{
		color: [3]float32{0.09, 0.09, 0.10}, roughness: 0.85, metallic: 0.0,
	})
	alloy := b.mat("alloy_hardware", mgldpMatSpec{
		color: [3]float32{0.73, 0.76, 0.80}, roughness: 0.28, metallic: 0.86,
	})

	// Subtle deterministic seed variations (within realistic competition bounds).
	wingFlex := rng.rangeF(0.025, 0.042)
	wingletCant := rng.rangeF(0.72, 0.82)

	// Reference vertical datum: monowheel rests at y=0; fuselage belly clears ground by wheel drop.
	wheelR := math.Max(0.14, height*0.115)
	fuseBaseY := wheelR * 1.45
	fuseMaxRx := math.Max(0.24, length*0.047)
	fuseMaxRy := math.Max(0.32, height*0.24)
	fuseCenterY := fuseBaseY + fuseMaxRy

	// Nose is at +0.44*length, tail end at -0.56*length.
	zNose := 0.44 * length
	zTail := -0.56 * length

	// 1. High-visibility nose cone tip (neon orange).
	const fuseSegs = 20
	noseRings := [][]math3d.Vec3{
		mgldpEllipseRing(fuseCenterY-fuseMaxRy*0.18, zNose, 0.015, 0.015, fuseSegs),
		mgldpEllipseRing(fuseCenterY-fuseMaxRy*0.16, zNose-0.025*length, fuseMaxRx*0.30, fuseMaxRy*0.26, fuseSegs),
		mgldpEllipseRing(fuseCenterY-fuseMaxRy*0.12, zNose-0.060*length, fuseMaxRx*0.54, fuseMaxRy*0.46, fuseSegs),
	}
	trimOrange.addLoft(noseRings, true, false)

	// 2. Main fiberglass fuselage pod + slender circular tailboom.
	type fStation struct {
		t  float64 // 0 at nose cone join, 1 at tail
		cy float64
		rx float64
		ry float64
	}
	stations := []fStation{
		{0.060, fuseCenterY - fuseMaxRy*0.12, fuseMaxRx * 0.54, fuseMaxRy * 0.46},
		{0.120, fuseCenterY - fuseMaxRy*0.06, fuseMaxRx * 0.80, fuseMaxRy * 0.72},
		{0.200, fuseCenterY - fuseMaxRy*0.01, fuseMaxRx * 0.96, fuseMaxRy * 0.92},
		{0.300, fuseCenterY, fuseMaxRx * 1.00, fuseMaxRy * 1.00},
		{0.400, fuseCenterY + fuseMaxRy*0.02, fuseMaxRx * 0.94, fuseMaxRy * 0.94},
		{0.500, fuseCenterY + fuseMaxRy*0.06, fuseMaxRx * 0.66, fuseMaxRy * 0.68},
		{0.620, fuseCenterY + fuseMaxRy*0.14, fuseMaxRx * 0.42, fuseMaxRy * 0.46},
		{0.760, fuseCenterY + fuseMaxRy*0.22, fuseMaxRx * 0.32, fuseMaxRy * 0.36},
		{0.900, fuseCenterY + fuseMaxRy*0.28, fuseMaxRx * 0.25, fuseMaxRy * 0.30},
		{1.000, fuseCenterY + fuseMaxRy*0.31, fuseMaxRx * 0.18, fuseMaxRy * 0.24},
	}
	fuseRings := make([][]math3d.Vec3, len(stations))
	for i, st := range stations {
		z := zNose - st.t*length
		fuseRings[i] = mgldpEllipseRing(st.cy, z, st.rx, st.ry, fuseSegs)
	}
	gelcoat.addLoft(fuseRings, false, true)

	// 3. Flush teardrop bubble canopy crowning the forward cockpit.
	canopyRings := make([][]math3d.Vec3, 0, 8)
	canopyProfile := []struct {
		t  float64
		cy float64
		rx float64
		ry float64
	}{
		{0.125, fuseCenterY + fuseMaxRy*0.36, fuseMaxRx * 0.18, fuseMaxRy * 0.10},
		{0.175, fuseCenterY + fuseMaxRy*0.46, fuseMaxRx * 0.62, fuseMaxRy * 0.36},
		{0.245, fuseCenterY + fuseMaxRy*0.54, fuseMaxRx * 0.84, fuseMaxRy * 0.56},
		{0.320, fuseCenterY + fuseMaxRy*0.56, fuseMaxRx * 0.86, fuseMaxRy * 0.58},
		{0.390, fuseCenterY + fuseMaxRy*0.50, fuseMaxRx * 0.72, fuseMaxRy * 0.46},
		{0.445, fuseCenterY + fuseMaxRy*0.40, fuseMaxRx * 0.44, fuseMaxRy * 0.26},
		{0.485, fuseCenterY + fuseMaxRy*0.32, fuseMaxRx * 0.14, fuseMaxRy * 0.08},
	}
	for _, cp := range canopyProfile {
		z := zNose - cp.t*length
		canopyRings = append(canopyRings, mgldpEllipseRing(cp.cy, z, cp.rx, cp.ry, 16))
	}
	canopy.addLoft(canopyRings, true, true)

	// Cockpit glare shield / instrument coaming & pilot headrest inside canopy silhouette.
	coaming.addRotatedBox(0, fuseCenterY+fuseMaxRy*0.54, zNose-0.21*length, fuseMaxRx*0.82, fuseMaxRy*0.26, length*0.07, -0.22, 0, 0)
	coaming.addRotatedBox(0, fuseCenterY+fuseMaxRy*0.48, zNose-0.36*length, fuseMaxRx*0.56, fuseMaxRy*0.48, length*0.05, 0.32, 0, 0)
	// Canopy sill frame rails along both sides.
	for _, side := range []float64{-1, 1} {
		alloy.addTube(
			mgldpV3(side*fuseMaxRx*0.72, fuseCenterY+fuseMaxRy*0.34, zNose-0.16*length),
			mgldpV3(side*fuseMaxRx*0.84, fuseCenterY+fuseMaxRy*0.36, zNose-0.38*length),
			0.014, 0.014, 8, true, true,
		)
	}

	// 4. High-aspect-ratio slender tapered wings with upturned neon-orange winglets.
	wingY := fuseCenterY + fuseMaxRy*0.28
	wingZ := zNose - 0.39*length
	halfSpan := span * 0.5
	rootChord := math.Max(0.45, length*0.125)
	midChord := rootChord * 0.74
	tipChord := rootChord * 0.42
	wingletH := math.Max(0.28, span*0.036)

	for _, side := range []float64{-1, 1} {
		// Main composite wing panels (root -> inner -> mid -> outer tip).
		mainStations := []mgldpWingStation{
			{x: side * fuseMaxRx * 0.65, y: wingY, z: wingZ, chord: rootChord, thickness: rootChord * 0.14, camber: 0.025, twistRad: 0.02},
			{x: side * halfSpan * 0.35, y: wingY + halfSpan*0.018, z: wingZ - 0.04*rootChord, chord: rootChord * 0.90, thickness: rootChord * 0.12, camber: 0.022, twistRad: 0.01},
			{x: side * halfSpan * 0.70, y: wingY + halfSpan*0.044, z: wingZ - 0.14*rootChord, chord: midChord, thickness: midChord * 0.115, camber: 0.020, twistRad: -0.01},
			{x: side * halfSpan * 0.94, y: wingY + halfSpan*(0.052+wingFlex), z: wingZ - 0.28*rootChord, chord: tipChord, thickness: tipChord * 0.11, camber: 0.018, twistRad: -0.025},
		}
		gelcoat.addAirfoilLoft(mainStations, 10, true, false)

		// Swept upturned high-visibility winglet in neon orange.
		tipX := side * halfSpan * 0.94
		tipY := wingY + halfSpan*(0.052+wingFlex)
		tipZ := wingZ - 0.28*rootChord
		wingletStations := []mgldpWingStation{
			{x: tipX, y: tipY, z: tipZ, chord: tipChord, thickness: tipChord * 0.11, camber: 0.015, rollRad: 0},
			{x: side * halfSpan * 0.975, y: tipY + wingletH*0.24, z: tipZ - tipChord*0.18, chord: tipChord * 0.82, thickness: tipChord * 0.09, camber: 0.01, rollRad: side * wingletCant * 0.55},
			{x: side * halfSpan * 1.00, y: tipY + wingletH*0.65, z: tipZ - tipChord*0.42, chord: tipChord * 0.60, thickness: tipChord * 0.07, camber: 0.005, rollRad: side * wingletCant},
			{x: side * halfSpan * 1.01, y: tipY + wingletH, z: tipZ - tipChord*0.64, chord: tipChord * 0.36, thickness: tipChord * 0.05, camber: 0.0, rollRad: side * wingletCant},
		}
		trimOrange.addAirfoilLoft(wingletStations, 8, false, true)

		// Subtle aileron actuator fairing pod under outer wing.
		alloy.addTube(
			mgldpV3(side*halfSpan*0.62, wingY+halfSpan*0.030-0.03, wingZ-rootChord*0.32),
			mgldpV3(side*halfSpan*0.62, wingY+halfSpan*0.030-0.03, wingZ-rootChord*0.50),
			0.018, 0.012, 8, true, true,
		)
	}

	// 5. Tall T-Tail Empennage (swept vertical fin + high-mounted horizontal stabilizer).
	tailBaseY := fuseCenterY + fuseMaxRy*0.30
	finH := math.Max(0.75, height-tailBaseY)
	finRootChord := length * 0.145
	finTipChord := finRootChord * 0.62
	finZ := zTail + finRootChord*0.48

	finStations := []mgldpWingStation{
		{x: 0, y: tailBaseY - 0.04, z: finZ, chord: finRootChord, thickness: finRootChord * 0.12},
		{x: 0, y: tailBaseY + finH*0.55, z: finZ - finRootChord*0.22, chord: finRootChord * 0.82, thickness: finRootChord * 0.10},
		{x: 0, y: tailBaseY + finH*0.86, z: finZ - finRootChord*0.36, chord: finTipChord * 1.08, thickness: finTipChord * 0.10},
	}
	gelcoat.addVerticalAirfoilLoft(finStations, 8, true, false)

	// High-visibility orange cap on top of vertical fin.
	finCapStations := []mgldpWingStation{
		{x: 0, y: tailBaseY + finH*0.86, z: finZ - finRootChord*0.36, chord: finTipChord * 1.08, thickness: finTipChord * 0.10},
		{x: 0, y: tailBaseY + finH, z: finZ - finRootChord*0.42, chord: finTipChord, thickness: finTipChord * 0.09},
	}
	trimOrange.addVerticalAirfoilLoft(finCapStations, 8, false, true)

	// High T-tail horizontal stabilizer spanning ~17% of main wingspan.
	hStabHalfSpan := math.Max(0.85, span*0.095)
	hStabY := tailBaseY + finH*0.97
	hStabZ := finZ - finRootChord*0.38
	hStabRootC := finTipChord * 0.82
	hStabTipC := hStabRootC * 0.56
	for _, side := range []float64{-1, 1} {
		hStations := []mgldpWingStation{
			{x: 0, y: hStabY, z: hStabZ, chord: hStabRootC, thickness: hStabRootC * 0.11},
			{x: side * hStabHalfSpan * 0.65, y: hStabY + 0.01, z: hStabZ - hStabRootC*0.08, chord: hStabRootC * 0.82, thickness: hStabRootC * 0.095},
			{x: side * hStabHalfSpan, y: hStabY + 0.02, z: hStabZ - hStabRootC*0.18, chord: hStabTipC, thickness: hStabTipC * 0.09},
		}
		gelcoat.addAirfoilLoft(hStations, 8, true, true)
	}

	// Total-energy pitot probe mounted forward of the T-tail fin.
	alloy.addTube(
		mgldpV3(0, tailBaseY+finH*0.72, finZ-finRootChord*0.02),
		mgldpV3(0, tailBaseY+finH*0.72, finZ+finRootChord*0.36),
		0.010, 0.007, 8, true, true,
	)

	// 6. Central Monowheel Landing Gear + Tailwheel.
	wheelZ := zNose - 0.37*length
	wheelW := wheelR * 0.56
	rubber.addWheelX(0, wheelR, wheelZ, wheelR, wheelW, 18)
	alloy.addWheelX(0, wheelR, wheelZ, wheelR*0.52, wheelW*1.08, 14)
	// Landing gear strut forks & open bay doors.
	for _, side := range []float64{-1, 1} {
		alloy.addTube(
			mgldpV3(side*wheelW*0.65, wheelR, wheelZ),
			mgldpV3(side*wheelW*0.55, fuseBaseY+0.12, wheelZ+0.04),
			0.016, 0.016, 8, true, true,
		)
		gelcoat.addRotatedBox(side*(wheelW*0.75+0.03), fuseBaseY+0.02, wheelZ, 0.015, wheelR*0.85, wheelR*2.1, 0, 0, side*0.28)
	}
	// Small rubber tailwheel under the tailboom skid.
	tailWheelR := wheelR * 0.34
	rubber.addWheelX(0, tailBaseY-fuseMaxRy*0.24-tailWheelR*0.45, zTail+0.26, tailWheelR, tailWheelR*0.7, 12)
}

// -----------------------------------------------------------------------------
// Style 2: Vintage 1930s Wood-and-Fabric Primary Training Glider
// -----------------------------------------------------------------------------

func mgldpBuildVintage(b *mgldpBuilder, span, length, height float64, rng *mgldpRNG) {
	spruce := b.mat("spruce_varnished", mgldpMatSpec{
		color: [3]float32{0.58, 0.36, 0.16}, roughness: 0.42, metallic: 0.0,
	})
	linen := b.mat("doped_linen", mgldpMatSpec{
		color: [3]float32{0.91, 0.86, 0.74}, roughness: 0.68, metallic: 0.0,
	})
	trimRed := b.mat("vintage_trim_red", mgldpMatSpec{
		color: [3]float32{0.72, 0.14, 0.12}, roughness: 0.48, metallic: 0.0,
	})
	leather := b.mat("leather_seat", mgldpMatSpec{
		color: [3]float32{0.34, 0.19, 0.10}, roughness: 0.62, metallic: 0.0,
	})
	rigging := b.mat("steel_rigging", mgldpMatSpec{
		color: [3]float32{0.28, 0.30, 0.33}, roughness: 0.38, metallic: 0.82,
	})
	skidSteel := b.mat("skid_shoe", mgldpMatSpec{
		color: [3]float32{0.42, 0.44, 0.46}, roughness: 0.45, metallic: 0.75,
	})

	ribBump := rng.rangeF(0.010, 0.015)

	zNose := 0.42 * length
	zTail := -0.58 * length
	skidY := 0.045
	keelY := 0.24
	wingY := height * 0.74
	pylonTopY := height * 0.98

	// 1. Curved laminated wooden belly skid with steel runner shoe.
	skidPts := []math3d.Vec3{
		mgldpV3(0, skidY+0.26, zNose),
		mgldpV3(0, skidY+0.08, zNose-0.12*length),
		mgldpV3(0, skidY, zNose-0.25*length),
		mgldpV3(0, skidY, zNose-0.46*length),
		mgldpV3(0, skidY+0.06, zNose-0.56*length),
	}
	for i := 0; i < len(skidPts)-1; i++ {
		spruce.addTube(skidPts[i], skidPts[i+1], 0.045, 0.045, 8, true, true)
		p0 := mgldpAdd(skidPts[i], mgldpV3(0, -0.040, 0))
		p1 := mgldpAdd(skidPts[i+1], mgldpV3(0, -0.040, 0))
		skidSteel.addTube(p0, p1, 0.016, 0.016, 6, true, true)
	}

	// 2. Open wooden Warren-truss fuselage boom (upper & lower spruce longerons + truss struts).
	trussUpperStart := mgldpV3(0, wingY-0.06, zNose-0.32*length)
	trussUpperEnd := mgldpV3(0, wingY-0.28, zTail+0.12)
	trussLowerStart := mgldpV3(0, keelY, zNose-0.36*length)
	trussLowerEnd := mgldpV3(0, wingY-0.46, zTail+0.12)

	spruce.addTube(trussUpperStart, trussUpperEnd, 0.036, 0.026, 8, true, true)
	spruce.addTube(trussLowerStart, trussLowerEnd, 0.036, 0.026, 8, true, true)
	// Forward nose-to-wing cabane & seat keel beam.
	nosePostTop := mgldpV3(0, wingY-0.04, zNose-0.24*length)
	noseTipPt := mgldpV3(0, skidY+0.26, zNose)
	spruce.addTube(noseTipPt, nosePostTop, 0.034, 0.032, 8, true, true)
	spruce.addTube(noseTipPt, trussLowerStart, 0.036, 0.036, 8, true, true)
	spruce.addTube(mgldpV3(0, skidY+0.02, zNose-0.25*length), mgldpV3(0, keelY, zNose-0.25*length), 0.030, 0.030, 8, true, true)
	spruce.addTube(mgldpV3(0, skidY+0.02, zNose-0.44*length), mgldpV3(0, keelY+0.06, zNose-0.44*length), 0.030, 0.030, 8, true, true)

	// Exposed truss bays (5 vertical + diagonal spruce struts).
	const trussBays = 5
	lerpV := func(a, b math3d.Vec3, t float64) math3d.Vec3 {
		ft := float32(t)
		return mgldpV3(
			float64(a.X+(b.X-a.X)*ft),
			float64(a.Y+(b.Y-a.Y)*ft),
			float64(a.Z+(b.Z-a.Z)*ft),
		)
	}
	for i := 0; i <= trussBays; i++ {
		t := float64(i) / float64(trussBays)
		uPt := lerpV(trussUpperStart, trussUpperEnd, t)
		lPt := lerpV(trussLowerStart, trussLowerEnd, t)
		spruce.addTube(lPt, uPt, 0.022, 0.022, 6, true, true)
		if i < trussBays {
			tNext := float64(i+1) / float64(trussBays)
			uNext := lerpV(trussUpperStart, trussUpperEnd, tNext)
			lNext := lerpV(trussLowerStart, trussLowerEnd, tNext)
			if i%2 == 0 {
				spruce.addTube(lPt, uNext, 0.018, 0.018, 6, true, true)
			} else {
				spruce.addTube(uPt, lNext, 0.018, 0.018, 6, true, true)
			}
		}
	}

	// Open pilot seat, seatback, footrest bar & control stick.
	seatZ := zNose - 0.24*length
	seatY := keelY + 0.14
	leather.addBox(0, seatY, seatZ, 0.42, 0.08, 0.40)
	leather.addRotatedBox(0, seatY+0.26, seatZ-0.18, 0.40, 0.48, 0.07, -0.18, 0, 0)
	spruce.addBox(0, seatY-0.05, seatZ, 0.44, 0.04, 0.42)
	// Rudder pedal bar & control stick.
	spruce.addTube(mgldpV3(-0.22, seatY-0.02, zNose-0.08*length), mgldpV3(0.22, seatY-0.02, zNose-0.08*length), 0.016, 0.016, 8, true, true)
	skidSteel.addTube(mgldpV3(0, seatY+0.02, seatZ+0.16), mgldpV3(0, seatY+0.42, seatZ+0.12), 0.014, 0.012, 8, true, true)
	// Classic crimson nose fairing plate.
	trimRed.addRotatedBox(0, seatY+0.12, zNose-0.04*length, 0.26, 0.22, 0.03, 0.45, 0, 0)

	// 3. High-mounted braced rectangular wing with doped-linen skin & exposed spruce rib caps.
	halfSpan := span * 0.5
	chord := math.Max(1.05, length*0.245)
	wingZ := zNose - 0.34*length
	wingThick := chord * 0.135

	// Main doped-linen wing across full span.
	for _, side := range []float64{-1, 1} {
		wStations := []mgldpWingStation{
			{x: 0, y: wingY, z: wingZ, chord: chord, thickness: wingThick, camber: 0.048},
			{x: side * halfSpan * 0.45, y: wingY + 0.04, z: wingZ, chord: chord, thickness: wingThick, camber: 0.048},
			{x: side * halfSpan * 0.88, y: wingY + 0.08, z: wingZ, chord: chord * 0.98, thickness: wingThick * 0.96, camber: 0.045},
		}
		linen.addAirfoilLoft(wStations, 10, true, false)

		// Rounded crimson-painted wingtips.
		tipStations := []mgldpWingStation{
			{x: side * halfSpan * 0.88, y: wingY + 0.08, z: wingZ, chord: chord * 0.98, thickness: wingThick * 0.96, camber: 0.045},
			{x: side * halfSpan * 0.96, y: wingY + 0.09, z: wingZ - chord*0.02, chord: chord * 0.82, thickness: wingThick * 0.78, camber: 0.038},
			{x: side * halfSpan, y: wingY + 0.095, z: wingZ - chord*0.06, chord: chord * 0.48, thickness: wingThick * 0.45, camber: 0.02},
		}
		trimRed.addAirfoilLoft(tipStations, 8, false, true)

		// Exposed varnished spruce rib battens along the upper wing surface.
		const ribsPerSide = 7
		for r := 1; r <= ribsPerSide; r++ {
			rx := side * halfSpan * (0.11 * float64(r))
			ry := wingY + 0.08*(float64(r)/float64(ribsPerSide+1)) + wingThick*0.58 + ribBump
			spruce.addBox(rx, ry, wingZ-chord*0.18, 0.024, 0.018, chord*0.86)
		}

		// Diagonal spruce lift struts from lower fuselage keel to mid-wing spar.
		strutWingPt := mgldpV3(side*halfSpan*0.46, wingY+0.02, wingZ+chord*0.06)
		strutWingRear := mgldpV3(side*halfSpan*0.46, wingY+0.02, wingZ-chord*0.30)
		keelAnchor := mgldpV3(side*0.06, keelY+0.04, zNose-0.36*length)
		spruce.addTube(keelAnchor, strutWingPt, 0.024, 0.022, 8, true, true)
		spruce.addTube(keelAnchor, strutWingRear, 0.020, 0.018, 8, true, true)

		// Upper cabane kingpost bracing wires (steel rigging).
		pylonPt := mgldpV3(0, pylonTopY, wingZ+chord*0.04)
		rigging.addTube(pylonPt, mgldpV3(side*halfSpan*0.64, wingY+0.09, wingZ+chord*0.04), 0.006, 0.006, 6, true, true)
		rigging.addTube(pylonPt, mgldpV3(side*halfSpan*0.64, wingY+0.09, wingZ-chord*0.32), 0.006, 0.006, 6, true, true)
		// Lower flying wires from nose to wing.
		rigging.addTube(noseTipPt, strutWingPt, 0.006, 0.006, 6, true, true)
	}

	// Central wooden A-frame kingpost pylon rising above the wing center section.
	pylonTop := mgldpV3(0, pylonTopY, wingZ+chord*0.04)
	spruce.addTube(mgldpV3(-0.14, wingY+0.04, wingZ+chord*0.04), pylonTop, 0.024, 0.020, 8, true, true)
	spruce.addTube(mgldpV3(0.14, wingY+0.04, wingZ+chord*0.04), pylonTop, 0.024, 0.020, 8, true, true)
	spruce.addTube(mgldpV3(0, wingY+0.04, wingZ-chord*0.28), pylonTop, 0.020, 0.018, 8, true, true)

	// 4. Cruciform doped-linen wooden tailplane & tall rounded rudder.
	tailY := wingY - 0.30
	hTailHalf := math.Max(1.05, span*0.13)
	hTailChord := chord * 0.62
	hTailZ := zTail + hTailChord*0.52
	for _, side := range []float64{-1, 1} {
		htStations := []mgldpWingStation{
			{x: 0, y: tailY, z: hTailZ, chord: hTailChord, thickness: hTailChord * 0.09},
			{x: side * hTailHalf * 0.78, y: tailY, z: hTailZ - 0.04, chord: hTailChord * 0.88, thickness: hTailChord * 0.08},
			{x: side * hTailHalf, y: tailY, z: hTailZ - 0.12, chord: hTailChord * 0.50, thickness: hTailChord * 0.06},
		}
		linen.addAirfoilLoft(htStations, 6, true, true)
		// Tail bracing wires.
		rigging.addTube(mgldpV3(0, tailY+0.42, hTailZ-0.10), mgldpV3(side*hTailHalf*0.65, tailY+0.02, hTailZ-0.06), 0.005, 0.005, 6, true, true)
	}

	// Tall vertical fin & crimson-tipped rudder.
	finBaseY := tailY - 0.18
	finTopY := height * 0.92
	vFinChord := hTailChord * 1.05
	vFinStations := []mgldpWingStation{
		{x: 0, y: finBaseY, z: hTailZ - 0.04, chord: vFinChord, thickness: vFinChord * 0.08},
		{x: 0, y: tailY + (finTopY-tailY)*0.65, z: hTailZ - 0.10, chord: vFinChord * 0.85, thickness: vFinChord * 0.075},
	}
	linen.addVerticalAirfoilLoft(vFinStations, 6, true, false)
	vCapStations := []mgldpWingStation{
		{x: 0, y: tailY + (finTopY-tailY)*0.65, z: hTailZ - 0.10, chord: vFinChord * 0.85, thickness: vFinChord * 0.075},
		{x: 0, y: finTopY, z: hTailZ - 0.18, chord: vFinChord * 0.52, thickness: vFinChord * 0.06},
	}
	trimRed.addVerticalAirfoilLoft(vCapStations, 6, false, true)
}

// -----------------------------------------------------------------------------
// Style 3: Modern Ultralight Flex-Wing Delta Hang-Glider Trike
// -----------------------------------------------------------------------------

func mgldpBuildTrike(b *mgldpBuilder, span, length, height float64, rng *mgldpRNG) {
	sailWhite := b.mat("dacron_sail_white", mgldpMatSpec{
		color: [3]float32{0.93, 0.94, 0.96}, roughness: 0.50, metallic: 0.0,
	})
	sailAccent := b.mat("dacron_sail_accent", mgldpMatSpec{
		color: [3]float32{0.10, 0.46, 0.86}, roughness: 0.46, metallic: 0.0,
	})
	aluminum := b.mat("anodized_aluminum", mgldpMatSpec{
		color: [3]float32{0.76, 0.79, 0.83}, roughness: 0.26, metallic: 0.88,
	})
	podOrange := b.mat("pod_composite", mgldpMatSpec{
		color: [3]float32{0.95, 0.30, 0.08}, roughness: 0.20, metallic: 0.06,
	})
	windscreen := b.mat("windscreen_tint", mgldpMatSpec{
		color: [3]float32{0.15, 0.25, 0.36}, roughness: 0.09, metallic: 0.16,
	})
	rubber := b.mat("tire_rubber", mgldpMatSpec{
		color: [3]float32{0.10, 0.10, 0.11}, roughness: 0.84, metallic: 0.0,
	})
	rigging := b.mat("rigging_steel", mgldpMatSpec{
		color: [3]float32{0.55, 0.58, 0.62}, roughness: 0.32, metallic: 0.90,
	})

	sweepFactor := rng.rangeF(0.46, 0.54)

	wheelR := math.Max(0.16, height*0.072)
	wheelW := wheelR * 0.55
	podCenterY := wheelR*1.65 + 0.32
	wingHangY := height * 0.76
	kingpostTopY := height

	halfSpan := span * 0.5
	rootChord := math.Max(1.65, length*0.62)
	sweepBack := halfSpan * sweepFactor
	wingApexZ := 0.38 * length

	// 1. Swept Delta Dacron Sail Wing (inner white panels + outer cobalt-blue swept wingtip cuffs).
	for _, side := range []float64{-1, 1} {
		// Inner white sail wing.
		innerStations := []mgldpWingStation{
			{x: 0, y: wingHangY + 0.08, z: wingApexZ - rootChord*0.25, chord: rootChord, thickness: rootChord * 0.075, camber: 0.045, twistRad: 0.04},
			{x: side * halfSpan * 0.32, y: wingHangY + 0.12, z: wingApexZ - rootChord*0.25 - sweepBack*0.32, chord: rootChord * 0.82, thickness: rootChord * 0.065, camber: 0.040, twistRad: 0.01},
			{x: side * halfSpan * 0.64, y: wingHangY + 0.16, z: wingApexZ - rootChord*0.25 - sweepBack*0.64, chord: rootChord * 0.60, thickness: rootChord * 0.052, camber: 0.032, twistRad: -0.02},
		}
		sailWhite.addAirfoilLoft(innerStations, 8, true, false)

		// Outer cobalt-blue sail tip panels with washout.
		outerStations := []mgldpWingStation{
			{x: side * halfSpan * 0.64, y: wingHangY + 0.16, z: wingApexZ - rootChord*0.25 - sweepBack*0.64, chord: rootChord * 0.60, thickness: rootChord * 0.052, camber: 0.032, twistRad: -0.02},
			{x: side * halfSpan * 0.88, y: wingHangY + 0.19, z: wingApexZ - rootChord*0.25 - sweepBack*0.88, chord: rootChord * 0.40, thickness: rootChord * 0.038, camber: 0.022, twistRad: -0.05},
			{x: side * halfSpan, y: wingHangY + 0.22, z: wingApexZ - rootChord*0.25 - sweepBack, chord: rootChord * 0.22, thickness: rootChord * 0.025, camber: 0.010, twistRad: -0.07},
		}
		sailAccent.addAirfoilLoft(outerStations, 8, false, true)

		// Leading-edge anodized aluminum spar tube along the delta sweep.
		leApex := mgldpV3(0, wingHangY+0.07, wingApexZ+rootChord*0.03)
		leTip := mgldpV3(side*halfSpan*0.98, wingHangY+0.21, wingApexZ+rootChord*0.03-sweepBack*0.98)
		aluminum.addTube(leApex, leTip, 0.032, 0.024, 10, true, true)
	}

	// Central aluminum keel tube & kingpost mast.
	hangPt := mgldpV3(0, wingHangY+0.04, wingApexZ-rootChord*0.32)
	aluminum.addTube(
		mgldpV3(0, wingHangY+0.06, wingApexZ+rootChord*0.02),
		mgldpV3(0, wingHangY+0.05, wingApexZ-rootChord*0.96),
		0.030, 0.026, 10, true, true,
	)
	kingTop := mgldpV3(0, kingpostTopY, wingApexZ-rootChord*0.34)
	aluminum.addTube(hangPt, kingTop, 0.024, 0.018, 10, true, true)

	// 2. Triangular Anodized Aluminum A-Frame Control Bar & Rigging Wires.
	ctrlBarY := podCenterY + 0.56
	ctrlBarZ := wingApexZ - rootChord*0.20
	ctrlHalfW := 0.62
	ctrlLeft := mgldpV3(-ctrlHalfW, ctrlBarY, ctrlBarZ)
	ctrlRight := mgldpV3(ctrlHalfW, ctrlBarY, ctrlBarZ)
	aluminum.addTube(hangPt, ctrlLeft, 0.022, 0.022, 8, true, true)
	aluminum.addTube(hangPt, ctrlRight, 0.022, 0.022, 8, true, true)
	aluminum.addTube(ctrlLeft, ctrlRight, 0.022, 0.022, 8, true, true)

	// Kingpost top luff lines & lower flying wires.
	for _, side := range []float64{-1, 1} {
		ctrlCorner := ctrlRight
		if side < 0 {
			ctrlCorner = ctrlLeft
		}
		midLE := mgldpV3(side*halfSpan*0.58, wingHangY+0.15, wingApexZ-sweepBack*0.58)
		rigging.addTube(kingTop, midLE, 0.006, 0.006, 6, true, true)
		rigging.addTube(ctrlCorner, midLE, 0.006, 0.006, 6, true, true)
		rigging.addTube(kingTop, mgldpV3(0, wingHangY+0.06, wingApexZ+rootChord*0.02), 0.006, 0.006, 6, true, true)
		rigging.addTube(kingTop, mgldpV3(0, wingHangY+0.05, wingApexZ-rootChord*0.90), 0.006, 0.006, 6, true, true)
	}

	// 3. Central Mast Pylon & Suspended Aerodynamic 3-Wheel Cockpit Pod.
	podZCenter := wingApexZ - rootChord*0.28
	podLen := math.Max(1.65, length*0.62)
	podNoseZ := podZCenter + podLen*0.58
	podTailZ := podZCenter - podLen*0.42
	podRx := 0.34
	podRy := 0.28

	// Main mast pylon connecting trike chassis up to the wing hang-point.
	mastBase := mgldpV3(0, podCenterY-0.06, podZCenter-podLen*0.18)
	aluminum.addTube(mastBase, hangPt, 0.036, 0.032, 10, true, true)
	// Forward diagonal brace strut from nose frame to mast.
	aluminum.addTube(mgldpV3(0, podCenterY-0.10, podNoseZ-0.25), mgldpV3(0, wingHangY-0.42, podZCenter-podLen*0.10), 0.024, 0.022, 8, true, true)

	// Lofted composite cockpit pod fairing.
	const podSegs = 16
	podRings := [][]math3d.Vec3{
		mgldpEllipseRing(podCenterY-0.06, podNoseZ, 0.02, 0.02, podSegs),
		mgldpEllipseRing(podCenterY-0.04, podNoseZ-0.12*podLen, podRx*0.52, podRy*0.48, podSegs),
		mgldpEllipseRing(podCenterY, podNoseZ-0.30*podLen, podRx*0.88, podRy*0.86, podSegs),
		mgldpEllipseRing(podCenterY+0.02, podNoseZ-0.55*podLen, podRx, podRy, podSegs),
		mgldpEllipseRing(podCenterY+0.01, podNoseZ-0.80*podLen, podRx*0.82, podRy*0.84, podSegs),
		mgldpEllipseRing(podCenterY-0.02, podTailZ, podRx*0.36, podRy*0.42, podSegs),
	}
	podOrange.addLoft(podRings, true, true)

	// Tinted polycarbonate windscreen visor on nose fairing.
	wsRings := [][]math3d.Vec3{
		mgldpEllipseRing(podCenterY+podRy*0.55, podNoseZ-0.18*podLen, podRx*0.32, podRy*0.16, 12),
		mgldpEllipseRing(podCenterY+podRy*0.82, podNoseZ-0.34*podLen, podRx*0.66, podRy*0.40, 12),
		mgldpEllipseRing(podCenterY+podRy*0.92, podNoseZ-0.48*podLen, podRx*0.60, podRy*0.32, 12),
	}
	windscreen.addLoft(wsRings, true, true)

	// Pilot bucket seat & backrest inside open trike cockpit.
	rubber.addBox(0, podCenterY+0.12, podZCenter-0.05, 0.44, 0.10, 0.44)
	rubber.addRotatedBox(0, podCenterY+0.40, podZCenter-0.28, 0.42, 0.50, 0.10, -0.22, 0, 0)

	// 4. Wide-Track 3-Wheel Tricycle Landing Gear.
	// Steerable nose wheel.
	noseWheelZ := podNoseZ - 0.18*podLen
	rubber.addWheelX(0, wheelR, noseWheelZ, wheelR, wheelW, 16)
	aluminum.addWheelX(0, wheelR, noseWheelZ, wheelR*0.50, wheelW*1.10, 12)
	aluminum.addTube(mgldpV3(0, wheelR, noseWheelZ), mgldpV3(0, podCenterY-0.10, noseWheelZ-0.04), 0.022, 0.022, 8, true, true)

	// Twin wide-track main rear wheels on angled aluminum struts + wheel spats.
	mainTrackHalf := math.Max(0.68, span*0.082)
	mainWheelZ := podTailZ + 0.12*podLen
	for _, side := range []float64{-1, 1} {
		wx := side * mainTrackHalf
		rubber.addWheelX(wx, wheelR, mainWheelZ, wheelR*1.08, wheelW*1.10, 16)
		aluminum.addWheelX(wx, wheelR, mainWheelZ, wheelR*0.52, wheelW*1.18, 12)
		// Angled suspension leg + horizontal axle brace.
		aluminum.addTube(
			mgldpV3(wx, wheelR, mainWheelZ),
			mgldpV3(side*podRx*0.55, podCenterY+0.04, mainWheelZ+0.06),
			0.024, 0.022, 8, true, true,
		)
		aluminum.addTube(
			mgldpV3(wx, wheelR, mainWheelZ),
			mgldpV3(0, podCenterY-0.16, mainWheelZ),
			0.020, 0.020, 8, true, true,
		)
		// Aerodynamic composite wheel fairing spat.
		podOrange.addRotatedBox(wx, wheelR+wheelR*0.55, mainWheelZ, wheelW*1.25, wheelR*0.65, wheelR*2.35, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Build, Bank Roll, Grounding & GLB Export
// -----------------------------------------------------------------------------

func mgldpBuild(opts mgldpOptions) (*scenemodel.Built, mgldpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgldpDefaultStyle
	}
	if !mgldpValidStyle(style) {
		return nil, mgldpReport{}, fmt.Errorf("gen mesh glider: invalid style %q", style)
	}

	defW, defD, defH := mgldpDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if w < mgldpMinDim || w > mgldpMaxDim || d < mgldpMinDim || d > mgldpMaxDim || h < mgldpMinDim || h > mgldpMaxDim {
		return nil, mgldpReport{}, fmt.Errorf("gen mesh glider: dimensions must be in [%v, %v]", mgldpMinDim, mgldpMaxDim)
	}
	if math.IsNaN(opts.Bank) || math.IsInf(opts.Bank, 0) || opts.Bank < mgldpMinBank || opts.Bank > mgldpMaxBank {
		return nil, mgldpReport{}, fmt.Errorf("gen mesh glider: bank must be in [%v, %v]", mgldpMinBank, mgldpMaxBank)
	}

	rng := mgldpNewRNG(opts.Seed)
	builder := mgldpNewBuilder()

	switch style {
	case "sailplane":
		mgldpBuildSailplane(builder, w, d, h, rng)
	case "vintage":
		mgldpBuildVintage(builder, w, d, h, rng)
	case "trike":
		mgldpBuildTrike(builder, w, d, h, rng)
	}

	// Apply wing bank roll around the longitudinal Z axis before grounding.
	if math.Abs(opts.Bank) > 1e-6 {
		rad := opts.Bank * math.Pi / 180.0
		c, s := math.Cos(rad), math.Sin(rad)
		pivotY := h * 0.45
		for _, name := range builder.order {
			e := builder.entries[name]
			for i, p := range e.sub.positions {
				x := float64(p.X)
				y := float64(p.Y) - pivotY
				nx := x*c - y*s
				ny := x*s + y*c + pivotY
				e.sub.positions[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: p.Z}
			}
			for i, n := range e.sub.normals {
				x := float64(n.X)
				y := float64(n.Y)
				e.sub.normals[i] = mgldpNormalize(math3d.Vec3{
					X: float32(x*c - y*s),
					Y: float32(x*s + y*c),
					Z: n.Z,
				})
			}
		}
	}

	// Ground mesh cleanly at y = 0.
	minY := math.Inf(1)
	for _, name := range builder.order {
		e := builder.entries[name]
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		yOff := float32(minY)
		for _, name := range builder.order {
			e := builder.entries[name]
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= yOff
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(builder.order))
	matNames := make([]string, 0, len(builder.order))
	for _, name := range builder.order {
		e := builder.entries[name]
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: e.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: e.spec.emissive[0],
				Y: e.spec.emissive[1],
				Z: e.spec.emissive[2],
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gliderplane")
	if err := root.AddChild(node); err != nil {
		return nil, mgldpReport{}, fmt.Errorf("gen mesh glider: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gliderplane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gliderplane",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mgldpReport{
		Style:     style,
		Width:     mgldpRound5(w),
		Depth:     mgldpRound5(d),
		Height:    mgldpRound5(h),
		Bank:      mgldpRound5(opts.Bank),
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgldpCleanVec3(bMin),
		BoundsMax: mgldpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgldpRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func mgldpCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		v[i] = mgldpRound5(v[i])
	}
	return v
}

func mgldpWriteGLB(outPath string, opts mgldpOptions) (mgldpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgldpReport{}, errors.New("gen mesh glider: output path is required")
	}

	built, rep, err := mgldpBuild(opts)
	if err != nil {
		return mgldpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgldpReport{}, fmt.Errorf("gen mesh glider: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgldpReport{}, fmt.Errorf("gen mesh glider: mkdir: %w", err)
	}
	if err := mgldpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgldpReport{}, fmt.Errorf("gen mesh glider: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgldpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgliderplane-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
