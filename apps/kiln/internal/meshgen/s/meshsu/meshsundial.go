package meshsu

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

var MeshsundialCommand = &clikit.Command{
	Name:    "meshsundial",
	Summary: "Generate procedural sundial prop GLBs (garden, armillary, roman, ancient, plaza, puzzle)",
	Define:  msndDefine,
}

const (
	msndDefaultPreset   = "garden"
	msndDefaultScale    = 1.0
	msndDefaultLatitude = 45.0
	msndDefaultSteps    = 2
	msndDefaultFinish   = "stone"
	msndDefaultSeed     = int64(1)

	msndMinScale    = 0.1
	msndMaxScale    = 20.0
	msndMinLatitude = 15.0
	msndMaxLatitude = 65.0
	msndMinSteps    = 1
	msndMaxSteps    = 3
)

type msndOptions struct {
	Preset   string
	Scale    float64
	Latitude float64
	Steps    int
	Moss     bool
	Finish   string
	Seed     int64
}

type msndReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Latitude  float64    `json:"latitude"`
	Steps     int        `json:"steps"`
	Moss      bool       `json:"moss"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msndResult struct {
	clikit.Result
	msndReport
}

func msndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		latitude float64
		steps    int
		moss     bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msndDefaultPreset, "sundial `style`: garden, armillary, roman, ancient, plaza, or puzzle; kiln gen mesh sunclock makes the large celestial, Aztec calendar and equatorial monuments")
	fs.Float64Var(&scale, "scale", msndDefaultScale, "overall uniform `scale` multiplier (0.1..20)")
	fs.Float64Var(&latitude, "latitude", msndDefaultLatitude, "gnomon inclination `angle` in degrees (15..65)")
	fs.IntVar(&steps, "steps", msndDefaultSteps, "number of plinth `steps` (1..3)")
	fs.BoolVar(&moss, "moss", false, "include weathered moss trim on plinth and pedestal")
	fs.StringVar(&finish, "finish", msndDefaultFinish, "material `finish`: stone, marble, verdigris, bronze, or sandstone")
	fs.Int64Var(&seed, "seed", msndDefaultSeed, "deterministic PRNG `seed` for weathering and puzzle ring variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sundial takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sundial needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "garden", "armillary", "roman", "ancient", "plaza", "puzzle":
		default:
			return clikit.Usagef("-style must be garden, armillary, roman, ancient, plaza, or puzzle, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < msndMinScale || scale > msndMaxScale {
			return clikit.Usagef("-scale must be in [%.1f, %.1f], got %v", msndMinScale, msndMaxScale, scale)
		}
		if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < msndMinLatitude || latitude > msndMaxLatitude {
			return clikit.Usagef("-latitude must be in [%.0f, %.0f], got %v", msndMinLatitude, msndMaxLatitude, latitude)
		}
		if steps < msndMinSteps || steps > msndMaxSteps {
			return clikit.Usagef("-steps must be in [%d, %d], got %d", msndMinSteps, msndMaxSteps, steps)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "stone", "marble", "verdigris", "bronze", "sandstone":
		default:
			return clikit.Usagef("-finish must be stone, marble, verdigris, bronze, or sandstone, got %q", finish)
		}

		opts := msndOptions{
			Preset:   preset,
			Scale:    scale,
			Latitude: latitude,
			Steps:    steps,
			Moss:     moss,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := msndWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msndResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsundial"},
			msndReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, latitude=%.1f, steps=%d, moss=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Latitude, rep.Steps, rep.Moss, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and vector math helpers
// -----------------------------------------------------------------------------

type msndRNG struct {
	state uint64
}

func msndNewRNG(seed int64) *msndRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msndRNG{state: s}
}

func (r *msndRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msndRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msndRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

type msndVec3 struct {
	x, y, z float64
}

func (v msndVec3) add(o msndVec3) msndVec3 { return msndVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msndVec3) sub(o msndVec3) msndVec3 { return msndVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msndVec3) mul(s float64) msndVec3  { return msndVec3{v.x * s, v.y * s, v.z * s} }
func (v msndVec3) dot(o msndVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v msndVec3) cross(o msndVec3) msndVec3 {
	return msndVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v msndVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v msndVec3) normalize() msndVec3 {
	l := v.length()
	if l < 1e-12 {
		return msndVec3{0, 1, 0}
	}
	return msndVec3{v.x / l, v.y / l, v.z / l}
}

func (v msndVec3) rotX(rad float64) msndVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msndVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func (v msndVec3) rotY(rad float64) msndVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msndVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func (v msndVec3) rotZ(rad float64) msndVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msndVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func (v msndVec3) toF32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func msndCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func msndCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msndCleanZero(v[0]), msndCleanZero(v[1]), msndCleanZero(v[2])}
}

// -----------------------------------------------------------------------------
// Submesh accumulator and geometric primitives
// -----------------------------------------------------------------------------

type msndSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msndRig struct {
	pedestal *msndSubmesh
	dial     *msndSubmesh
	markers  *msndSubmesh
	moss     *msndSubmesh
	crystal  *msndSubmesh
}

func msndNewRig() *msndRig {
	return &msndRig{
		pedestal: &msndSubmesh{},
		dial:     &msndSubmesh{},
		markers:  &msndSubmesh{},
		moss:     &msndSubmesh{},
		crystal:  &msndSubmesh{},
	}
}

func (s *msndSubmesh) addVertex(p, n msndVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.toF32())
	s.normals = append(s.normals, n.normalize().toF32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msndSubmesh) addTriFlat(a, b, c msndVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-12 {
		return
	}
	n = n.normalize()
	i0 := s.addVertex(a, n, ua, va)
	i1 := s.addVertex(b, n, ub, vb)
	i2 := s.addVertex(c, n, uc, vc)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *msndSubmesh) addQuadFlat(a, b, c, d msndVec3, uScale, vScale float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.length() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.length() < 1e-12 {
		return
	}
	n = n.normalize()
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, uScale, 0)
	i2 := s.addVertex(c, n, uScale, vScale)
	i3 := s.addVertex(d, n, 0, vScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

// msndAddBox adds an axis-aligned box centered at (cx, cy, cz) rotated around Y by yaw.
func msndAddBox(s *msndSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := msndVec3{cx, cy, cz}
	pt := func(x, y, z float64) msndVec3 {
		return center.add(msndVec3{x, y, z}.rotY(yaw))
	}
	// 8 corners
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(+hx, -hy, -hz)
	p110 := pt(+hx, +hy, -hz)
	p010 := pt(-hx, +hy, -hz)
	p001 := pt(-hx, -hy, +hz)
	p101 := pt(+hx, -hy, +hz)
	p111 := pt(+hx, +hy, +hz)
	p011 := pt(-hx, +hy, +hz)

	// Outward-facing CCW quads
	s.addQuadFlat(p001, p101, p111, p011, sx, sy) // +Z front
	s.addQuadFlat(p100, p000, p010, p110, sx, sy) // -Z back
	s.addQuadFlat(p101, p100, p110, p111, sz, sy) // +X right
	s.addQuadFlat(p000, p001, p011, p010, sz, sy) // -X left
	s.addQuadFlat(p011, p111, p110, p010, sx, sz) // +Y top
	s.addQuadFlat(p000, p100, p101, p001, sx, sz) // -Y bottom
}

// msndAddOrientedBox adds a box centered at center with orthonormal basis (ux, uy, uz) and full sizes (sx, sy, sz).
func msndAddOrientedBox(s *msndSubmesh, center, ux, uy, uz msndVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) msndVec3 {
		return center.add(ux.mul(x)).add(uy.mul(y)).add(uz.mul(z))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(+hx, -hy, -hz)
	p110 := pt(+hx, +hy, -hz)
	p010 := pt(-hx, +hy, -hz)
	p001 := pt(-hx, -hy, +hz)
	p101 := pt(+hx, -hy, +hz)
	p111 := pt(+hx, +hy, +hz)
	p011 := pt(-hx, +hy, +hz)

	s.addQuadFlat(p001, p101, p111, p011, sx, sy)
	s.addQuadFlat(p100, p000, p010, p110, sx, sy)
	s.addQuadFlat(p101, p100, p110, p111, sz, sy)
	s.addQuadFlat(p000, p001, p011, p010, sz, sy)
	s.addQuadFlat(p011, p111, p110, p010, sx, sz)
	s.addQuadFlat(p000, p100, p101, p001, sx, sz)
}

// msndAddPrism adds an N-sided vertical frustum/cylinder from y0 to y1 centered at (cx, cz).
func msndAddPrism(s *msndSubmesh, cx, cz, y0, y1, r0, r1 float64, sides int, yawOffset float64, capBottom, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	bot := make([]msndVec3, sides)
	top := make([]msndVec3, sides)
	for i := 0; i < sides; i++ {
		ang := yawOffset + float64(i)*2.0*math.Pi/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = msndVec3{cx + r0*ca, y0, cz + r0*sa}
		top[i] = msndVec3{cx + r1*ca, y1, cz + r1*sa}
	}
	h := y1 - y0
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Notice: in right-handed Y-up, increasing angle in XZ (cos, sin) goes clockwise from +Y,
		// so (bot[j] - bot[i]) x (top[i] - bot[i]) points outward.
		s.addQuadFlat(bot[j], bot[i], top[i], top[j], (r0+r1)*math.Pi/float64(sides), h)
	}
	if capTop && r1 > 1e-6 {
		c := msndVec3{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(c, top[j], top[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capBottom && r0 > 1e-6 {
		c := msndVec3{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(c, bot[i], bot[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// msndAddCylinderAlong adds a cylinder/frustum between arbitrary endpoints a and b.
func msndAddCylinderAlong(s *msndSubmesh, a, b msndVec3, rA, rB float64, sides int, capA, capB bool) {
	axis := b.sub(a)
	length := axis.length()
	if sides < 3 || length < 1e-6 {
		return
	}
	uy := axis.mul(1.0 / length)
	ref := msndVec3{0, 1, 0}
	if math.Abs(uy.dot(ref)) > 0.95 {
		ref = msndVec3{1, 0, 0}
	}
	ux := ref.cross(uy).normalize()
	uz := uy.cross(ux).normalize()

	ringA := make([]msndVec3, sides)
	ringB := make([]msndVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		dir := ux.mul(math.Cos(ang)).add(uz.mul(math.Sin(ang)))
		ringA[i] = a.add(dir.mul(rA))
		ringB[i] = b.add(dir.mul(rB))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addQuadFlat(ringA[i], ringA[j], ringB[j], ringB[i], (rA+rB)*math.Pi/float64(sides), length)
	}
	if capB && rB > 1e-6 {
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(b, ringB[i], ringB[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
	if capA && rA > 1e-6 {
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			s.addTriFlat(a, ringA[j], ringA[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

type msndProfilePt struct {
	r, y float64
}

// msndAddLathe revolves a (radius, y) profile around the Y axis centered at (cx, cz).
func msndAddLathe(s *msndSubmesh, cx, cz float64, profile []msndProfilePt, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][]msndVec3, len(profile))
	for k, pt := range profile {
		ring := make([]msndVec3, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ring[i] = msndVec3{cx + pt.r*math.Cos(ang), pt.y, cz + pt.r*math.Sin(ang)}
		}
		rings[k] = ring
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, r1 := rings[k], rings[k+1]
		segH := math.Hypot(profile[k+1].r-profile[k].r, profile[k+1].y-profile[k].y)
		if segH < 1e-6 {
			continue
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addQuadFlat(r0[j], r0[i], r1[i], r1[j], (profile[k].r+profile[k+1].r)*math.Pi/float64(segs), segH)
		}
	}
	if capBottom && profile[0].r > 1e-6 {
		c := msndVec3{cx, profile[0].y, cz}
		r0 := rings[0]
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTriFlat(c, r0[i], r0[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
	last := len(profile) - 1
	if capTop && profile[last].r > 1e-6 {
		c := msndVec3{cx, profile[last].y, cz}
		rTop := rings[last]
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addTriFlat(c, rTop[j], rTop[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
}

// msndAddBandRing adds a rectangular-cross-section ring (armillary band or flat stone ring)
// in the local (ux, uz) plane centered at center, with normal uy.
func msndAddBandRing(s *msndSubmesh, center, ux, uy, uz msndVec3, innerR, outerR, halfH float64, segs int) {
	if segs < 6 || outerR <= innerR || halfH <= 0 {
		return
	}
	inBot := make([]msndVec3, segs)
	inTop := make([]msndVec3, segs)
	outBot := make([]msndVec3, segs)
	outTop := make([]msndVec3, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		radial := ux.mul(math.Cos(ang)).add(uz.mul(math.Sin(ang)))
		inBot[i] = center.add(radial.mul(innerR)).sub(uy.mul(halfH))
		inTop[i] = center.add(radial.mul(innerR)).add(uy.mul(halfH))
		outBot[i] = center.add(radial.mul(outerR)).sub(uy.mul(halfH))
		outTop[i] = center.add(radial.mul(outerR)).add(uy.mul(halfH))
	}

	stepOuter := 2.0 * math.Pi * outerR / float64(segs)
	stepInner := 2.0 * math.Pi * innerR / float64(segs)
	h := halfH * 2.0
	w := outerR - innerR

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// Outer wall
		s.addQuadFlat(outBot[j], outBot[i], outTop[i], outTop[j], stepOuter, h)
		// Inner wall
		s.addQuadFlat(inBot[i], inBot[j], inTop[j], inTop[i], stepInner, h)
		// Top face
		s.addQuadFlat(outTop[j], outTop[i], inTop[i], inTop[j], stepOuter, w)
		// Bottom face
		s.addQuadFlat(outBot[i], outBot[j], inBot[j], inBot[i], stepOuter, w)
	}
}

// msndAddExtrudedYZ extrudes a convex or star-shaped 2D polygon in the (z, y) plane
// along X from cx-halfT to cx+halfT. Points must be ordered CCW when viewed from +X.
func msndAddExtrudedYZ(s *msndSubmesh, cx, halfT float64, poly [][2]float64) {
	n := len(poly)
	if n < 3 || halfT <= 0 {
		return
	}
	posX := make([]msndVec3, n)
	negX := make([]msndVec3, n)
	var cz, cy float64
	for i, pt := range poly {
		posX[i] = msndVec3{cx + halfT, pt[1], pt[0]}
		negX[i] = msndVec3{cx - halfT, pt[1], pt[0]}
		cz += pt[0]
		cy += pt[1]
	}
	cz /= float64(n)
	cy /= float64(n)
	centerPos := msndVec3{cx + halfT, cy, cz}
	centerNeg := msndVec3{cx - halfT, cy, cz}

	// Ensure +X face points along +X by checking first fan triangle.
	flip := false
	testN := posX[0].sub(centerPos).cross(posX[1].sub(centerPos))
	if testN.x < 0 {
		flip = true
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		if !flip {
			s.addTriFlat(centerPos, posX[i], posX[j], 0.5, 0.5, 1, 0, 0, 1)
			s.addTriFlat(centerNeg, negX[j], negX[i], 0.5, 0.5, 0, 1, 1, 0)
			edgeLen := posX[j].sub(posX[i]).length()
			s.addQuadFlat(negX[i], negX[j], posX[j], posX[i], edgeLen, halfT*2.0)
		} else {
			s.addTriFlat(centerPos, posX[j], posX[i], 0.5, 0.5, 0, 1, 1, 0)
			s.addTriFlat(centerNeg, negX[i], negX[j], 0.5, 0.5, 1, 0, 0, 1)
			edgeLen := posX[j].sub(posX[i]).length()
			s.addQuadFlat(posX[i], posX[j], negX[j], negX[i], edgeLen, halfT*2.0)
		}
	}
}

// msndAddCrystal adds a faceted double-ended hexagonal crystal prism along axis uy.
func msndAddCrystal(s *msndSubmesh, center, ux, uy, uz msndVec3, radius, bodyHalfLen, tipLen float64) {
	const sides = 6
	botRing := make([]msndVec3, sides)
	topRing := make([]msndVec3, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(sides)
		radial := ux.mul(math.Cos(ang)).add(uz.mul(math.Sin(ang))).mul(radius)
		botRing[i] = center.sub(uy.mul(bodyHalfLen)).add(radial)
		topRing[i] = center.add(uy.mul(bodyHalfLen)).add(radial)
	}
	topTip := center.add(uy.mul(bodyHalfLen + tipLen))
	botTip := center.sub(uy.mul(bodyHalfLen + tipLen))

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.addQuadFlat(botRing[j], botRing[i], topRing[i], topRing[j], radius, bodyHalfLen*2)
		s.addTriFlat(topTip, topRing[j], topRing[i], 0.5, 1, 1, 0, 0, 0)
		s.addTriFlat(botTip, botRing[i], botRing[j], 0.5, 0, 0, 1, 1, 1)
	}
}

// msndAddMossCluster adds a low organic cushion of weathered moss at (cx, yBase, cz).
func msndAddMossCluster(s *msndSubmesh, cx, yBase, cz, rx, ry, rz float64, rng *msndRNG) {
	const segs = 7
	rings := [3][segs]msndVec3{}
	radii := [3]float64{1.0, 0.72, 0.25}
	heights := [3]float64{0.0, ry * 0.68, ry}
	for k := 0; k < 3; k++ {
		for i := 0; i < segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			jitter := 0.85 + 0.30*rng.nextFloat()
			rings[k][i] = msndVec3{
				cx + math.Cos(ang)*rx*radii[k]*jitter,
				yBase + heights[k]*(0.88+0.24*rng.nextFloat()),
				cz + math.Sin(ang)*rz*radii[k]*jitter,
			}
		}
	}
	for k := 0; k < 2; k++ {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			s.addQuadFlat(rings[k][j], rings[k][i], rings[k+1][i], rings[k+1][j], rx, ry*0.5)
		}
	}
	apex := msndVec3{cx, yBase + ry*1.08, cz}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.addTriFlat(apex, rings[2][j], rings[2][i], 0.5, 0.5, 1, 0, 0, 0)
	}
	baseC := msndVec3{cx, yBase, cz}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		s.addTriFlat(baseC, rings[0][i], rings[0][j], 0.5, 0.5, 0, 0, 1, 0)
	}
}

// msndAddSteppedPlinth adds 1..3 stepped plinth tiers and returns the top Y height.
func msndAddSteppedPlinth(s *msndSubmesh, steps int, baseRadius, stepHeight, taperPerStep float64, sides int, yawOffset float64) float64 {
	y := 0.0
	for i := 0; i < steps; i++ {
		r := baseRadius - float64(i)*taperPerStep
		rTop := r - 0.012
		if rTop < 0.08 {
			rTop = 0.08
		}
		msndAddPrism(s, 0, 0, y, y+stepHeight, r, rTop, sides, yawOffset, i == 0, true)
		y += stepHeight
	}
	return y
}

// msndAddMossTrim scatters deterministic weathered moss cushions around plinth steps and pedestal collar.
func msndAddMossTrim(rig *msndRig, rng *msndRNG, steps int, baseRadius, stepHeight, taperPerStep, collarY, collarR float64) {
	// Plinth step edges
	for st := 0; st < steps; st++ {
		r := baseRadius - float64(st)*taperPerStep
		y := float64(st+1) * stepHeight
		count := 3 + st
		for i := 0; i < count; i++ {
			ang := rng.rangeFloat(0, 2.0*math.Pi)
			rad := r * rng.rangeFloat(0.76, 0.94)
			rx := rng.rangeFloat(0.055, 0.11)
			ry := rng.rangeFloat(0.018, 0.038)
			rz := rng.rangeFloat(0.045, 0.095)
			msndAddMossCluster(rig.moss, math.Cos(ang)*rad, y-0.005, math.Sin(ang)*rad, rx, ry, rz, rng)
		}
	}
	// Pedestal collar / ledge moss tufts
	for i := 0; i < 4; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		rad := collarR * rng.rangeFloat(0.82, 0.98)
		msndAddMossCluster(rig.moss, math.Cos(ang)*rad, collarY-0.005, math.Sin(ang)*rad,
			rng.rangeFloat(0.04, 0.075), rng.rangeFloat(0.014, 0.028), rng.rangeFloat(0.04, 0.075), rng)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: garden
// Classic carved limestone baluster pedestal on octagonal stepped plinth topped
// with engraved verdigris bronze dial plate and pierced triangular gnomon.
// -----------------------------------------------------------------------------

func msndBuildGarden(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.105
	baseR := 0.56
	taper := 0.085
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 8, math.Pi/8.0)

	// Turned classical baluster pedestal via lathe.
	balusterH := 0.84
	profile := []msndProfilePt{
		{0.25, plinthTop},
		{0.25, plinthTop + 0.045},
		{0.21, plinthTop + 0.075},
		{0.155, plinthTop + 0.14},
		{0.205, plinthTop + 0.28},
		{0.225, plinthTop + 0.42},
		{0.175, plinthTop + 0.58},
		{0.125, plinthTop + 0.68},
		{0.145, plinthTop + 0.72},
		{0.135, plinthTop + 0.75},
		{0.22, plinthTop + 0.80},
		{0.26, plinthTop + balusterH},
	}
	msndAddLathe(rig.pedestal, 0, 0, profile, 20, false, true)

	// Carved octagonal stone capstone table.
	capY0 := plinthTop + balusterH
	capY1 := capY0 + 0.075
	msndAddPrism(rig.pedestal, 0, 0, capY0, capY1, 0.30, 0.32, 8, math.Pi/8.0, true, true)

	// Circular bronze dial plate with raised rim molding.
	dialY0 := capY1
	dialY1 := dialY0 + 0.026
	dialR := 0.265
	msndAddPrism(rig.dial, 0, 0, dialY0, dialY1, dialR, dialR*0.97, 24, 0, true, true)
	msndAddBandRing(rig.dial, msndVec3{0, dialY1 + 0.008, 0}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, dialR*0.86, dialR*0.97, 0.009, 24)

	// Engraved radial Roman hour markers (12 hours around dial) and 4 cardinal studs.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		isCardinal := i%3 == 0
		barLen := 0.045
		barW := 0.011
		if isCardinal {
			barLen = 0.062
			barW = 0.016
		}
		rad := dialR * 0.72
		msndAddBox(rig.markers, math.Sin(ang)*rad, dialY1+0.005, math.Cos(ang)*rad, barW, 0.008, barLen, ang)
	}
	// Decorative central compass rosette ring.
	msndAddBandRing(rig.markers, msndVec3{0, dialY1 + 0.004, 0}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, 0.055, 0.072, 0.004, 16)

	// Pierced triangular gnomon inclined at opts.Latitude degrees.
	latRad := opts.Latitude * math.Pi / 180.0
	gnomonBaseLen := 0.24
	zStart := -0.09
	zEnd := zStart + gnomonBaseLen
	gnomonTopY := dialY1 + gnomonBaseLen*math.Tan(latRad)
	if gnomonTopY > dialY1+0.34 {
		gnomonTopY = dialY1 + 0.34
	}
	// Outer frame built as 3 crisp triangular struts (pierced interior).
	pBaseBack := msndVec3{0, dialY1, zStart}
	pBaseFront := msndVec3{0, dialY1, zEnd}
	pApex := msndVec3{0, gnomonTopY, zEnd}
	pMidHyp := pBaseBack.add(pApex).mul(0.5)
	pMidBase := pBaseBack.add(pBaseFront).mul(0.5)

	// Base bar
	msndAddBox(rig.dial, 0, dialY1+0.011, (zStart+zEnd)*0.5, 0.018, 0.022, gnomonBaseLen, 0)
	// Vertical back spine (with subtle scalloped brace)
	msndAddCylinderAlong(rig.dial, pBaseFront, pApex, 0.011, 0.009, 8, true, true)
	// Hypotenuse shadow-casting blade
	msndAddCylinderAlong(rig.dial, pBaseBack, pApex, 0.012, 0.008, 8, true, true)
	// Pierced decorative interior scroll strut
	msndAddCylinderAlong(rig.dial, pMidBase, pMidHyp, 0.008, 0.008, 6, true, true)
	msndAddCylinderAlong(rig.dial, pMidHyp, msndVec3{0, (dialY1 + gnomonTopY) * 0.42, zEnd}, 0.008, 0.008, 6, true, true)
	// Finial bead at gnomon tip
	msndAddPrism(rig.markers, 0, zEnd, gnomonTopY-0.01, gnomonTopY+0.018, 0.014, 0.004, 8, 0, true, true)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR, stepH, taper, capY0, 0.25)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: armillary
// Ornate bronze equatorial armillary sundial with tilted arrow-shaft gnomon on
// fluted stone column.
// -----------------------------------------------------------------------------

func msndBuildArmillary(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.11
	baseR := 0.54
	taper := 0.08
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 12, 0)

	// Attic moulded column base.
	colY0 := plinthTop
	baseProfile := []msndProfilePt{
		{0.24, colY0},
		{0.24, colY0 + 0.04},
		{0.20, colY0 + 0.08},
		{0.215, colY0 + 0.11},
		{0.175, colY0 + 0.145},
	}
	msndAddLathe(rig.pedestal, 0, 0, baseProfile, 16, false, true)

	// Fluted stone column shaft.
	shaftY0 := colY0 + 0.14
	shaftH := 0.72
	shaftY1 := shaftY0 + shaftH
	msndAddPrism(rig.pedestal, 0, 0, shaftY0, shaftY1, 0.165, 0.148, 16, 0, false, false)
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		fx := math.Cos(ang) * 0.158
		fz := math.Sin(ang) * 0.158
		msndAddCylinderAlong(rig.pedestal, msndVec3{fx, shaftY0 + 0.02, fz}, msndVec3{fx * 0.91, shaftY1 - 0.02, fz * 0.91}, 0.017, 0.015, 6, true, true)
	}

	// Classical flared capital.
	capY1 := shaftY1 + 0.14
	capProfile := []msndProfilePt{
		{0.148, shaftY1},
		{0.175, shaftY1 + 0.04},
		{0.225, shaftY1 + 0.10},
		{0.25, capY1},
	}
	msndAddLathe(rig.pedestal, 0, 0, capProfile, 16, false, true)

	// Bronze mounting pedestal & 4 cradle struts.
	sphereR := 0.32
	sphereCenter := msndVec3{0, capY1 + sphereR + 0.075, 0}
	msndAddPrism(rig.dial, 0, 0, capY1, capY1+0.055, 0.14, 0.095, 12, 0, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		foot := msndVec3{math.Cos(ang) * 0.12, capY1 + 0.03, math.Sin(ang) * 0.12}
		rim := sphereCenter.add(msndVec3{math.Cos(ang) * sphereR * 0.72, -sphereR * 0.68, math.Sin(ang) * sphereR * 0.72})
		msndAddCylinderAlong(rig.dial, foot, rim, 0.014, 0.012, 8, true, true)
	}

	// Armillary rings:
	// 1. Horizontal horizon ring.
	msndAddBandRing(rig.dial, sphereCenter, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, sphereR-0.022, sphereR+0.008, 0.016, 28)
	// 2. Vertical meridian ring (in YZ plane, normal +X).
	msndAddBandRing(rig.dial, sphereCenter, msndVec3{0, 1, 0}, msndVec3{1, 0, 0}, msndVec3{0, 0, 1}, sphereR-0.032, sphereR-0.006, 0.014, 28)

	// 3. Equatorial hour ring tilted by latitude (polar axis is inclined at latitude above +Z).
	latRad := opts.Latitude * math.Pi / 180.0
	polarAxis := msndVec3{0, math.Sin(latRad), math.Cos(latRad)}.normalize()
	eqUx := msndVec3{1, 0, 0}
	eqUz := eqUx.cross(polarAxis).normalize()
	eqR := sphereR * 0.88
	msndAddBandRing(rig.dial, sphereCenter, eqUx, polarAxis, eqUz, eqR-0.024, eqR, 0.022, 28)

	// 12 raised hour boss markers on the equatorial ring.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		dir := eqUx.mul(math.Cos(ang)).add(eqUz.mul(math.Sin(ang)))
		pos := sphereCenter.add(dir.mul(eqR + 0.005))
		msndAddOrientedBox(rig.markers, pos, dir, polarAxis, polarAxis.cross(dir).normalize(), 0.012, 0.026, 0.014)
	}

	// 4. Oblique ecliptic zodiac band (tilted 23.5 deg relative to equatorial plane).
	obliq := 23.5 * math.Pi / 180.0
	eclNormal := polarAxis.rotZ(obliq).normalize()
	eclUx := msndVec3{0, 0, 1}.cross(eclNormal).normalize()
	eclUz := eclNormal.cross(eclUx).normalize()
	msndAddBandRing(rig.markers, sphereCenter, eclUx, eclNormal, eclUz, sphereR*0.74, sphereR*0.79, 0.024, 28)

	// Tilted arrow-shaft gnomon passing through polar axis.
	arrowHalf := sphereR * 1.38
	tailPos := sphereCenter.sub(polarAxis.mul(arrowHalf))
	tipPos := sphereCenter.add(polarAxis.mul(arrowHalf))
	msndAddCylinderAlong(rig.dial, tailPos, tipPos, 0.012, 0.012, 10, true, true)
	// Arrowhead cone at north tip.
	msndAddCylinderAlong(rig.markers, tipPos, tipPos.add(polarAxis.mul(0.095)), 0.032, 0.002, 8, true, false)
	// Feathered fletching fins at south tail.
	fletchCenter := tailPos.add(polarAxis.mul(0.045))
	msndAddOrientedBox(rig.markers, fletchCenter, eqUx, polarAxis, eqUz, 0.085, 0.085, 0.010)
	msndAddOrientedBox(rig.markers, fletchCenter, eqUz, polarAxis, eqUx, 0.085, 0.085, 0.010)

	// Small central brass globe at sphere center.
	msndAddPrism(rig.markers, sphereCenter.x, sphereCenter.z, sphereCenter.y-0.035, sphereCenter.y+0.035, 0.038, 0.038, 12, 0, true, true)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR, stepH, taper, capY1, 0.22)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: roman
// Grand classical marble courtyard sundial with concave hemispherical dial bowl
// (hemicyclium) and stepped base.
// -----------------------------------------------------------------------------

func msndBuildRoman(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.115
	baseR := 0.68
	taper := 0.095
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 4, math.Pi/4.0)

	// Twin classical carved console piers supporting the hemicyclium table.
	pierH := 0.62
	pierY := plinthTop + pierH*0.5
	for _, side := range []float64{-0.22, 0.22} {
		msndAddBox(rig.pedestal, side, pierY, 0, 0.16, pierH, 0.34, 0)
		// Moulded capital & foot trim on each pier.
		msndAddBox(rig.pedestal, side, plinthTop+0.045, 0, 0.20, 0.09, 0.39, 0)
		msndAddBox(rig.pedestal, side, plinthTop+pierH-0.04, 0, 0.20, 0.08, 0.39, 0)
	}
	// Recessed relief center panel between piers.
	msndAddBox(rig.pedestal, 0, pierY, 0, 0.28, pierH*0.86, 0.20, 0)

	// Heavy marble cornice table.
	tableY0 := plinthTop + pierH
	tableH := 0.085
	tableY1 := tableY0 + tableH
	msndAddBox(rig.pedestal, 0, tableY0+tableH*0.5, 0, 0.72, tableH, 0.52, 0)

	// Concave hemispherical dial bowl (hemicyclium) carved into a solid semicircular stone block.
	// Inner concave hemisphere radius = 0.26, outer shell radius = 0.34.
	bowlCenter := msndVec3{0, tableY1 + 0.32, 0.03}
	innerR := 0.25
	outerR := 0.33
	msndAddHemicycliumBowl(rig.pedestal, rig.dial, bowlCenter, innerR, outerR, 16, 8)

	// Engraved curved hour lines inside the concave bowl.
	for i := 1; i <= 11; i++ {
		phi := -math.Pi*0.44 + float64(i)*math.Pi*0.88/12.0
		prev := msndVec3{}
		for k := 0; k <= 6; k++ {
			theta := 0.12 + float64(k)*(math.Pi*0.44-0.12)/6.0
			p := bowlCenter.add(msndVec3{
				math.Sin(phi) * math.Cos(theta) * (innerR - 0.004),
				-math.Sin(theta) * (innerR - 0.004),
				-math.Cos(phi) * math.Cos(theta) * (innerR - 0.004),
			})
			if k > 0 {
				msndAddCylinderAlong(rig.markers, prev, p, 0.0045, 0.0045, 5, true, true)
			}
			prev = p
		}
	}

	// Bronze pointer gnomon projecting from top rim into bowl center, angled by latitude.
	latRad := opts.Latitude * math.Pi / 180.0
	gnomonRoot := bowlCenter.add(msndVec3{0, 0.015, -outerR + 0.02})
	gnomonDir := msndVec3{0, -math.Cos(latRad), math.Sin(latRad)}.normalize()
	gnomonTip := gnomonRoot.add(gnomonDir.mul(innerR * 0.92))
	msndAddCylinderAlong(rig.dial, gnomonRoot, gnomonTip, 0.012, 0.005, 8, true, true)
	// Bronze finial knob at gnomon tip & mounting plate at top rim.
	msndAddPrism(rig.markers, gnomonTip.x, gnomonTip.z, gnomonTip.y-0.012, gnomonTip.y+0.012, 0.015, 0.015, 8, 0, true, true)
	msndAddBox(rig.dial, gnomonRoot.x, gnomonRoot.y+0.012, gnomonRoot.z, 0.08, 0.025, 0.06, 0)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR*0.82, stepH, taper*0.8, tableY1, 0.30)
	}
}

// msndAddHemicycliumBowl builds a carved stone hemispherical bowl shell (outer stone, inner bronze/dial liner).
func msndAddHemicycliumBowl(stone, liner *msndSubmesh, center msndVec3, innerR, outerR float64, uSegs, vSegs int) {
	// Parametric quarter-sphere facing -Z (south): phi in [-pi/2, pi/2], theta in [0, pi/2].
	ptAt := func(r, phi, theta float64) msndVec3 {
		return center.add(msndVec3{
			math.Sin(phi) * math.Cos(theta) * r,
			-math.Sin(theta) * r,
			-math.Cos(phi) * math.Cos(theta) * r,
		})
	}
	for iu := 0; iu < uSegs; iu++ {
		phi0 := -math.Pi*0.5 + float64(iu)*math.Pi/float64(uSegs)
		phi1 := -math.Pi*0.5 + float64(iu+1)*math.Pi/float64(uSegs)
		for iv := 0; iv < vSegs; iv++ {
			th0 := float64(iv) * (math.Pi * 0.5) / float64(vSegs)
			th1 := float64(iv+1) * (math.Pi * 0.5) / float64(vSegs)

			// Outer convex stone shell
			o00 := ptAt(outerR, phi0, th0)
			o10 := ptAt(outerR, phi1, th0)
			o11 := ptAt(outerR, phi1, th1)
			o01 := ptAt(outerR, phi0, th1)
			stone.addQuadFlat(o00, o10, o11, o01, 0.1, 0.1)

			// Inner concave dial surface
			i00 := ptAt(innerR, phi0, th0)
			i10 := ptAt(innerR, phi1, th0)
			i11 := ptAt(innerR, phi1, th1)
			i01 := ptAt(innerR, phi0, th1)
			liner.addQuadFlat(i00, i01, i11, i10, 0.1, 0.1)
		}
		// Top rim cap connecting outer and inner at theta=0
		o0 := ptAt(outerR, phi0, 0)
		o1 := ptAt(outerR, phi1, 0)
		i1 := ptAt(innerR, phi1, 0)
		i0 := ptAt(innerR, phi0, 0)
		stone.addQuadFlat(o0, i0, i1, o1, outerR-innerR, 0.1)
	}
	// Flat rear backing wall at z = center.z (phi = +-pi/2)
	for iv := 0; iv < vSegs; iv++ {
		th0 := float64(iv) * (math.Pi * 0.5) / float64(vSegs)
		th1 := float64(iv+1) * (math.Pi * 0.5) / float64(vSegs)
		// Left cheek (+X = -pi/2) and right cheek (+X = +pi/2)
		for _, sidePhi := range []float64{-math.Pi * 0.5, math.Pi * 0.5} {
			o0 := ptAt(outerR, sidePhi, th0)
			o1 := ptAt(outerR, sidePhi, th1)
			i1 := ptAt(innerR, sidePhi, th1)
			i0 := ptAt(innerR, sidePhi, th0)
			if sidePhi > 0 {
				stone.addQuadFlat(o0, i0, i1, o1, 0.1, outerR-innerR)
			} else {
				stone.addQuadFlat(o1, i1, i0, o0, 0.1, outerR-innerR)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: ancient
// Weathered mossy temple solar-calendar stone disc with raised concentric rings
// and central monolith gnomon.
// -----------------------------------------------------------------------------

func msndBuildAncient(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.13
	baseR := 0.88
	taper := 0.12
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 8, math.Pi/8.0)

	// Massive carved circular solar-calendar stone disc.
	discR := 0.56
	discH := 0.11
	discTop := plinthTop + discH
	msndAddPrism(rig.pedestal, 0, 0, plinthTop, discTop, discR, discR*0.97, 24, 0, false, true)

	// Three raised concentric carved calendar rings.
	ringRadii := [][2]float64{
		{0.16, 0.21},
		{0.31, 0.36},
		{0.46, 0.53},
	}
	for idx, rr := range ringRadii {
		sub := rig.dial
		if idx == 1 {
			sub = rig.markers
		}
		msndAddBandRing(sub, msndVec3{0, discTop + 0.012, 0}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, rr[0], rr[1], 0.013, 24)
	}

	// 12 radial sun-ray dividers and 24 outer carved glyph blocks.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.0 * math.Pi / 12.0
		msndAddBox(rig.markers, math.Sin(ang)*0.33, discTop+0.011, math.Cos(ang)*0.33, 0.022, 0.022, 0.24, ang)
	}
	for i := 0; i < 24; i++ {
		ang := float64(i) * 2.0 * math.Pi / 24.0
		jitter := rng.rangeFloat(-0.004, 0.004)
		msndAddBox(rig.markers, math.Sin(ang)*(0.495+jitter), discTop+0.026, math.Cos(ang)*(0.495+jitter), 0.042, 0.016, 0.036, ang)
	}

	// Central carved stepped monolith gnomon inclined at latitude.
	latRad := opts.Latitude * math.Pi / 180.0
	monolithLen := 0.52
	uz := msndVec3{0, math.Sin(latRad), math.Cos(latRad)}.normalize()
	ux := msndVec3{1, 0, 0}
	uy := uz.cross(ux).normalize()
	baseCenter := msndVec3{0, discTop + 0.02, -0.06}

	// Lower broad monolith shaft
	msndAddOrientedBox(rig.pedestal, baseCenter.add(uz.mul(monolithLen*0.30)), ux, uy, uz, 0.14, 0.085, monolithLen*0.60)
	// Upper tapered crown block
	msndAddOrientedBox(rig.pedestal, baseCenter.add(uz.mul(monolithLen*0.76)), ux, uy, uz, 0.095, 0.062, monolithLen*0.38)
	// Bronze solar disc inlay embedded near top of monolith
	inlayCenter := baseCenter.add(uz.mul(monolithLen * 0.72))
	msndAddBandRing(rig.dial, inlayCenter, uy, ux, uz, 0.018, 0.042, 0.046, 14)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR, stepH, taper, discTop, discR*0.90)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: plaza
// Monumental modern steel-and-granite civic plaza sundial with sweeping
// cantilevered blade gnomon.
// -----------------------------------------------------------------------------

func msndBuildPlaza(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.09
	baseR := 1.15
	taper := 0.14
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 28, 0)

	// Broad dark granite dial plaza deck with brushed metallic outer bevel.
	deckR := baseR - float64(opts.Steps-1)*taper - 0.06
	if deckR < 0.70 {
		deckR = 0.70
	}
	deckTop := plinthTop + 0.045
	msndAddPrism(rig.pedestal, 0, 0, plinthTop, deckTop, deckR, deckR, 28, 0, false, true)
	msndAddBandRing(rig.dial, msndVec3{0, deckTop + 0.008, 0}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, deckR-0.06, deckR, 0.010, 28)

	// Semi-circular architectural fan of inlaid radial hour strips (13 markers from -90..+90 deg).
	for i := 0; i <= 12; i++ {
		ang := -math.Pi*0.5 + float64(i)*math.Pi/12.0
		isMajor := i%3 == 0
		stripLen := deckR * 0.42
		stripW := 0.016
		if isMajor {
			stripLen = deckR * 0.56
			stripW = 0.028
		}
		rad := deckR * 0.55
		msndAddBox(rig.markers, math.Sin(ang)*rad, deckTop+0.006, math.Cos(ang)*rad, stripW, 0.010, stripLen, ang)
		// Raised plaza hour plinth block at outer arc
		blockR := deckR * 0.86
		msndAddBox(rig.markers, math.Sin(ang)*blockR, deckTop+0.022, math.Cos(ang)*blockR, 0.042, 0.036, 0.055, ang)
	}

	// Sweeping cantilevered steel blade gnomon anchored in granite saddle.
	msndAddBox(rig.pedestal, 0, deckTop+0.075, -0.32, 0.24, 0.15, 0.46, 0)

	latRad := opts.Latitude * math.Pi / 180.0
	bladeLen := 1.45
	tipZ := -0.38 + bladeLen*math.Cos(latRad)
	tipY := deckTop + 0.12 + bladeLen*math.Sin(latRad)

	// Sweeping cantilevered blade profile in YZ plane (extruded along X).
	bladePoly := [][2]float64{
		{-0.46, deckTop + 0.06},
		{-0.18, deckTop + 0.06},
		{tipZ, tipY},
		{tipZ - 0.12, tipY + 0.06},
		{-0.44, deckTop + 0.34},
	}
	msndAddExtrudedYZ(rig.dial, 0, 0.024, bladePoly)

	// Structural brushed-steel dorsal spine & twin diagonal tension struts.
	msndAddCylinderAlong(rig.markers, msndVec3{0, deckTop + 0.14, -0.42}, msndVec3{0, tipY, tipZ}, 0.018, 0.010, 8, true, true)
	midBlade := msndVec3{0, (deckTop + 0.14 + tipY) * 0.5, (-0.30 + tipZ) * 0.5}
	msndAddCylinderAlong(rig.dial, msndVec3{-0.16, deckTop + 0.02, -0.05}, midBlade, 0.012, 0.010, 8, true, true)
	msndAddCylinderAlong(rig.dial, msndVec3{0.16, deckTop + 0.02, -0.05}, midBlade, 0.012, 0.010, 8, true, true)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR, stepH, taper, deckTop, deckR*0.92)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: puzzle
// RPG dungeon rotating stone-ring sundial mechanism with glowing crystal
// sun-prism gnomon.
// -----------------------------------------------------------------------------

func msndBuildPuzzle(opts msndOptions, rng *msndRNG, rig *msndRig) {
	stepH := 0.11
	baseR := 0.84
	taper := 0.10
	plinthTop := msndAddSteppedPlinth(rig.pedestal, opts.Steps, baseR, stepH, taper, 8, math.Pi/8.0)

	// Recessed circular mechanical basin.
	basinY := plinthTop + 0.055
	msndAddPrism(rig.pedestal, 0, 0, plinthTop, basinY, 0.58, 0.58, 24, 0, false, true)

	// Three concentric independently rotated stone mechanism rings with gear teeth and rune inlays.
	ringSpecs := []struct {
		innerR float64
		outerR float64
		h      float64
		teeth  int
	}{
		{0.44, 0.55, 0.055, 16},
		{0.30, 0.41, 0.070, 12},
		{0.16, 0.27, 0.085, 8},
	}

	for idx, rs := range ringSpecs {
		rot := rng.rangeFloat(0, 2.0*math.Pi)
		ringY := basinY + rs.h*0.5
		msndAddBandRing(rig.pedestal, msndVec3{0, ringY, 0}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, rs.innerR, rs.outerR, rs.h*0.5, 24)
		// Gear teeth lugs around outer rim of each rotating ring.
		for t := 0; t < rs.teeth; t++ {
			ang := rot + float64(t)*2.0*math.Pi/float64(rs.teeth)
			rad := rs.outerR + 0.012
			msndAddBox(rig.dial, math.Sin(ang)*rad, ringY, math.Cos(ang)*rad, 0.024, rs.h*0.72, 0.028, ang)
		}
		// Gold/brass alignment rune marker on each ring (player rotates rings to align these).
		runeAng := rot
		runeRad := (rs.innerR + rs.outerR) * 0.5
		msndAddBox(rig.markers, math.Sin(runeAng)*runeRad, basinY+rs.h+0.008, math.Cos(runeAng)*runeRad, 0.032, 0.016, 0.062, runeAng)
		// Glowing crystal alignment pip on outer and inner rings.
		if idx == 0 || idx == 2 {
			msndAddBox(rig.crystal, math.Sin(runeAng)*runeRad, basinY+rs.h+0.020, math.Cos(runeAng)*runeRad, 0.016, 0.014, 0.028, runeAng)
		}
	}

	// Four corner rune obelisk bollards with small glowing focus crystals.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := math.Cos(ang) * 0.62
		bz := math.Sin(ang) * 0.62
		bollardTop := plinthTop + 0.42
		msndAddPrism(rig.pedestal, bx, bz, plinthTop, bollardTop, 0.075, 0.052, 6, ang, false, true)
		msndAddBandRing(rig.dial, msndVec3{bx, bollardTop - 0.04, bz}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, 0.048, 0.062, 0.014, 12)
		msndAddCrystal(rig.crystal, msndVec3{bx, bollardTop + 0.065, bz}, msndVec3{1, 0, 0}, msndVec3{0, 1, 0}, msndVec3{0, 0, 1}, 0.032, 0.035, 0.042)
	}

	// Central bronze gimbal mount cradling a tilted glowing crystal sun-prism gnomon.
	gimbalBaseY := basinY + 0.085
	msndAddPrism(rig.dial, 0, 0, basinY, gimbalBaseY+0.06, 0.13, 0.095, 12, 0, true, true)
	gimbalCenter := msndVec3{0, gimbalBaseY + 0.28, 0}
	// Outer bronze gimbal ring
	msndAddBandRing(rig.dial, gimbalCenter, msndVec3{0, 1, 0}, msndVec3{1, 0, 0}, msndVec3{0, 0, 1}, 0.16, 0.19, 0.016, 20)
	msndAddCylinderAlong(rig.dial, msndVec3{0, gimbalBaseY + 0.05, 0}, msndVec3{0, gimbalCenter.y - 0.17, 0}, 0.025, 0.020, 8, true, true)

	// Glowing faceted crystal sun-prism inclined at opts.Latitude degrees.
	latRad := opts.Latitude * math.Pi / 180.0
	prismAxis := msndVec3{0, math.Sin(latRad), math.Cos(latRad)}.normalize()
	prismUx := msndVec3{1, 0, 0}
	prismUz := prismUx.cross(prismAxis).normalize()
	msndAddCrystal(rig.crystal, gimbalCenter, prismUx, prismAxis, prismUz, 0.068, 0.16, 0.12)
	// Bronze collar clasp wrapping the crystal waist.
	msndAddBandRing(rig.markers, gimbalCenter, prismUx, prismAxis, prismUz, 0.068, 0.088, 0.022, 12)

	if opts.Moss {
		msndAddMossTrim(rig, rng, opts.Steps, baseR, stepH, taper, basinY, 0.54)
	}
}

// -----------------------------------------------------------------------------
// Material palettes, scene assembly, grounding, and atomic GLB export
// -----------------------------------------------------------------------------

type msndPalette struct {
	pedestal scenemodel.Material
	dial     scenemodel.Material
	markers  scenemodel.Material
	moss     scenemodel.Material
	crystal  scenemodel.Material
}

func msndBuildPalette(preset, finish string) msndPalette {
	p := msndPalette{
		pedestal: scenemodel.Material{
			Name:      "sundial_pedestal",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.61, Z: 0.55, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		},
		dial: scenemodel.Material{
			Name:      "sundial_dial",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.48, Z: 0.42, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.72,
		},
		markers: scenemodel.Material{
			Name:      "sundial_markers",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.30, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.86,
		},
		moss: scenemodel.Material{
			Name:      "sundial_moss",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.31, Z: 0.13, W: 1.0},
			Roughness: 0.94,
			Metallic:  0.0,
		},
		crystal: scenemodel.Material{
			Name:      "sundial_crystal",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.32, W: 1.0},
			Emissive:  math3d.Vec3{X: 1.6, Y: 1.15, Z: 0.28},
			Roughness: 0.14,
			Metallic:  0.05,
		},
	}

	// Preset-specific subtle defaults before applying explicit finish overrides.
	switch preset {
	case "plaza":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.27, W: 1.0}
		p.pedestal.Roughness = 0.55
		p.dial.BaseColor = math3d.Vec4{X: 0.68, Y: 0.70, Z: 0.73, W: 1.0}
		p.dial.Roughness = 0.28
		p.dial.Metallic = 0.92
	case "ancient":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.37, W: 1.0}
		p.pedestal.Roughness = 0.92
	case "puzzle":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.30, Y: 0.31, Z: 0.34, W: 1.0}
		p.pedestal.Roughness = 0.84
	}

	// Finish overrides ensure each -finish value yields a distinct material character.
	switch finish {
	case "stone":
		// Keep carved limestone / preset stone base with aged verdigris-bronze dial.
	case "marble":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.82, W: 1.0}
		p.pedestal.Roughness = 0.32
		p.pedestal.Metallic = 0.0
		p.dial.BaseColor = math3d.Vec4{X: 0.64, Y: 0.50, Z: 0.28, W: 1.0}
		p.dial.Roughness = 0.30
		p.dial.Metallic = 0.88
	case "verdigris":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.50, Y: 0.52, Z: 0.48, W: 1.0}
		p.pedestal.Roughness = 0.88
		p.dial.BaseColor = math3d.Vec4{X: 0.22, Y: 0.52, Z: 0.44, W: 1.0}
		p.dial.Roughness = 0.58
		p.dial.Metallic = 0.54
		p.markers.BaseColor = math3d.Vec4{X: 0.38, Y: 0.66, Z: 0.56, W: 1.0}
		p.markers.Roughness = 0.48
		p.markers.Metallic = 0.62
	case "bronze":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.36, Y: 0.32, Z: 0.28, W: 1.0}
		p.pedestal.Roughness = 0.78
		p.dial.BaseColor = math3d.Vec4{X: 0.56, Y: 0.38, Z: 0.19, W: 1.0}
		p.dial.Roughness = 0.34
		p.dial.Metallic = 0.90
		p.markers.BaseColor = math3d.Vec4{X: 0.82, Y: 0.66, Z: 0.34, W: 1.0}
		p.markers.Roughness = 0.26
		p.markers.Metallic = 0.94
	case "sandstone":
		p.pedestal.BaseColor = math3d.Vec4{X: 0.76, Y: 0.60, Z: 0.40, W: 1.0}
		p.pedestal.Roughness = 0.90
		p.dial.BaseColor = math3d.Vec4{X: 0.42, Y: 0.30, Z: 0.18, W: 1.0}
		p.dial.Roughness = 0.48
		p.dial.Metallic = 0.78
		p.markers.BaseColor = math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.38, W: 1.0}
		p.markers.Roughness = 0.38
		p.markers.Metallic = 0.82
	}
	return p
}

func msndBuildSundial(opts msndOptions) (*scenemodel.Built, msndReport, error) {
	rng := msndNewRNG(opts.Seed)
	rig := msndNewRig()

	switch opts.Preset {
	case "garden":
		msndBuildGarden(opts, rng, rig)
	case "armillary":
		msndBuildArmillary(opts, rng, rig)
	case "roman":
		msndBuildRoman(opts, rng, rig)
	case "ancient":
		msndBuildAncient(opts, rng, rig)
	case "plaza":
		msndBuildPlaza(opts, rng, rig)
	case "puzzle":
		msndBuildPuzzle(opts, rng, rig)
	default:
		return nil, msndReport{}, fmt.Errorf("gen mesh sundial: unsupported style %q", opts.Preset)
	}

	allSubs := []*msndSubmesh{rig.pedestal, rig.dial, rig.markers, rig.moss, rig.crystal}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		scale := float32(opts.Scale)
		shiftY := float32(-minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].X *= scale
				s.positions[i].Y = (s.positions[i].Y + shiftY) * scale
				s.positions[i].Z *= scale
			}
		}
	}

	pal := msndBuildPalette(opts.Preset, opts.Finish)
	type matEntry struct {
		sub *msndSubmesh
		mat scenemodel.Material
	}
	ordered := []matEntry{
		{rig.pedestal, pal.pedestal},
		{rig.dial, pal.dial},
		{rig.markers, pal.markers},
		{rig.moss, pal.moss},
		{rig.crystal, pal.crystal},
	}

	parts := make([]scenemodel.Part, 0, len(ordered))
	matNames := make([]string, 0, len(ordered))
	for _, entry := range ordered {
		if len(entry.sub.positions) == 0 || len(entry.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.sub.positions,
				Normals:   entry.sub.normals,
				UVs:       entry.sub.uvs,
				Indices:   authorwinding.FaceOutward(entry.sub.positions, entry.sub.normals, entry.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
		matNames = append(matNames, entry.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sundial")
	if err := root.AddChild(node); err != nil {
		return nil, msndReport{}, fmt.Errorf("gen mesh sundial: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sundial": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sundial",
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

	rep := msndReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Latitude:  opts.Latitude,
		Steps:     opts.Steps,
		Moss:      opts.Moss,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msndCleanVec3(bMin),
		BoundsMax: msndCleanVec3(bMax),
	}
	return built, rep, nil
}

func msndWriteGLB(outPath string, opts msndOptions) (msndReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msndReport{}, errors.New("gen mesh sundial: output path is required")
	}

	built, rep, err := msndBuildSundial(opts)
	if err != nil {
		return msndReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msndReport{}, fmt.Errorf("gen mesh sundial: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return msndReport{}, fmt.Errorf("gen mesh sundial: mkdir: %w", err)
	}
	if err := msndWriteFileAtomic(outPath, glbBytes); err != nil {
		return msndReport{}, fmt.Errorf("gen mesh sundial: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsundial-*.tmp")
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
