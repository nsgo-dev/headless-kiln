package meshpu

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mpbgDefaultPreset = "heavy"
	mpbgDefaultScale  = 1.0
	mpbgDefaultBags   = 3
	mpbgDefaultGloves = true
	mpbgDefaultChains = true
	mpbgDefaultColor  = "black"
	mpbgDefaultSeed   = int64(1)

	mpbgMinScale = 0.05
	mpbgMaxScale = 20.0
	mpbgMinBags  = 1
	mpbgMaxBags  = 4
)

var MeshpunchingbagCommand = &clikit.Command{
	Name:    "meshpunchingbag",
	Summary: "Generate procedural boxing heavy bag, speed-bag platform, freestanding dummy, double-end bag, gym rack, and wooden Muk Yan Jong GLBs",
	Define:  mpbgDefine,
}

type mpbgOptions struct {
	Preset string
	Scale  float64
	Bags   int
	Gloves bool
	Chains bool
	Color  string
	Seed   int64
}

type mpbgReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Bags      int        `json:"bags"`
	Gloves    bool       `json:"gloves"`
	Chains    bool       `json:"chains"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpbgResult struct {
	clikit.Result
	mpbgReport
}

func mpbgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bags    int
		gloves  bool
		chains  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpbgDefaultPreset, "training prop `style`: heavy, speedbag, freestanding, doubleend, rack, or wooden")
	fs.Float64Var(&scale, "scale", mpbgDefaultScale, "uniform scale `factor` in [0.05, 20]")
	fs.IntVar(&bags, "bags", mpbgDefaultBags, "number of hanging heavy bags for rack style (1..4)")
	fs.BoolVar(&gloves, "gloves", mpbgDefaultGloves, "include a pair of hanging or resting boxing gloves")
	fs.BoolVar(&chains, "chains", mpbgDefaultChains, "include steel suspension chains and swivel links")
	fs.StringVar(&color, "color", mpbgDefaultColor, "leather and finish `color`: black, red, leather, or vintage")
	fs.Int64Var(&seed, "seed", mpbgDefaultSeed, "deterministic PRNG `seed` for creasing, chain twist, and stance variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh punchingbag takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh punchingbag needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "heavy", "speedbag", "freestanding", "doubleend", "rack", "wooden":
		default:
			return clikit.Usagef("-style must be heavy, speedbag, freestanding, doubleend, rack, or wooden, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mpbgMinScale || scale > mpbgMaxScale {
			return clikit.Usagef("-scale must be finite and in [%v, %v], got %v", mpbgMinScale, mpbgMaxScale, scale)
		}
		if bags < mpbgMinBags || bags > mpbgMaxBags {
			return clikit.Usagef("-bags must be in [%d, %d], got %d", mpbgMinBags, mpbgMaxBags, bags)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "black", "red", "leather", "vintage":
		default:
			return clikit.Usagef("-color must be black, red, leather, or vintage, got %q", color)
		}

		opts := mpbgOptions{
			Preset: preset,
			Scale:  scale,
			Bags:   bags,
			Gloves: gloves,
			Chains: chains,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mpbgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpbgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpunchingbag"},
			mpbgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG and color helpers
// -----------------------------------------------------------------------------

type mpbgRNG struct {
	state uint64
}

func mpbgNewRNG(seed int64) *mpbgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpbgRNG{state: s}
}

func (r *mpbgRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpbgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mpbgRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mpbgSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mpbgHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: mpbgSRGBToLinear(float64(r) / 255.0),
		Y: mpbgSRGBToLinear(float64(g) / 255.0),
		Z: mpbgSRGBToLinear(float64(b) / 255.0),
		W: 1.0,
	}
}

type mpbgPalette struct {
	bag    math3d.Vec4
	gloves math3d.Vec4
	steel  math3d.Vec4
	chrome math3d.Vec4
	wood   math3d.Vec4
	rubber math3d.Vec4
}

func mpbgPaletteForColor(color string) mpbgPalette {
	p := mpbgPalette{
		bag:    mpbgHexColor(30, 31, 35),
		gloves: mpbgHexColor(186, 34, 34),
		steel:  mpbgHexColor(42, 46, 52),
		chrome: mpbgHexColor(214, 219, 226),
		wood:   mpbgHexColor(156, 110, 64),
		rubber: mpbgHexColor(26, 27, 30),
	}
	switch color {
	case "red":
		p.bag = mpbgHexColor(172, 28, 34)
		p.gloves = mpbgHexColor(28, 29, 34)
	case "leather":
		p.bag = mpbgHexColor(126, 70, 36)
		p.gloves = mpbgHexColor(148, 36, 32)
		p.wood = mpbgHexColor(164, 118, 70)
	case "vintage":
		p.bag = mpbgHexColor(98, 64, 42)
		p.gloves = mpbgHexColor(122, 48, 34)
		p.steel = mpbgHexColor(62, 64, 68)
		p.wood = mpbgHexColor(122, 80, 44)
	}
	return p
}

// -----------------------------------------------------------------------------
// Procedural mesh builder and geometry primitives
// -----------------------------------------------------------------------------

type mpbgVec3 struct {
	x, y, z float64
}

func (v mpbgVec3) add(o mpbgVec3) mpbgVec3 { return mpbgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mpbgVec3) sub(o mpbgVec3) mpbgVec3 { return mpbgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mpbgVec3) mul(s float64) mpbgVec3  { return mpbgVec3{v.x * s, v.y * s, v.z * s} }
func (v mpbgVec3) dot(o mpbgVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mpbgVec3) len() float64            { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mpbgVec3) cross(o mpbgVec3) mpbgVec3 {
	return mpbgVec3{v.y*o.z - v.z*o.y, v.z*o.x - v.x*o.z, v.x*o.y - v.y*o.x}
}
func (v mpbgVec3) normalize() mpbgVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mpbgVec3{0, 1, 0}
	}
	return mpbgVec3{v.x / l, v.y / l, v.z / l}
}

func mpbgBasis(axis mpbgVec3) (mpbgVec3, mpbgVec3, mpbgVec3) {
	u := axis.normalize()
	ref := mpbgVec3{0, 1, 0}
	if math.Abs(u.y) > 0.92 {
		ref = mpbgVec3{1, 0, 0}
	}
	x := ref.cross(u).normalize()
	y := u.cross(x).normalize()
	return x, y, u
}

type mpbgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpbgSubmesh) addVertex(p, n mpbgVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.normalize()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpbgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpbgSubmesh) addQuad(p0, p1, p2, p3, n mpbgVec3, uScale, vScale float64) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uScale, 0)
	i2 := m.addVertex(p2, n, uScale, vScale)
	i3 := m.addVertex(p3, n, 0, vScale)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (m *mpbgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mpbgVec3{x0, y0, z1}, mpbgVec3{x1, y0, z1}, mpbgVec3{x1, y1, z1}, mpbgVec3{x0, y1, z1}, mpbgVec3{0, 0, 1}, sx, sy)
	// -Z back
	m.addQuad(mpbgVec3{x1, y0, z0}, mpbgVec3{x0, y0, z0}, mpbgVec3{x0, y1, z0}, mpbgVec3{x1, y1, z0}, mpbgVec3{0, 0, -1}, sx, sy)
	// +X right
	m.addQuad(mpbgVec3{x1, y0, z1}, mpbgVec3{x1, y0, z0}, mpbgVec3{x1, y1, z0}, mpbgVec3{x1, y1, z1}, mpbgVec3{1, 0, 0}, sz, sy)
	// -X left
	m.addQuad(mpbgVec3{x0, y0, z0}, mpbgVec3{x0, y0, z1}, mpbgVec3{x0, y1, z1}, mpbgVec3{x0, y1, z0}, mpbgVec3{-1, 0, 0}, sz, sy)
	// +Y top
	m.addQuad(mpbgVec3{x0, y1, z1}, mpbgVec3{x1, y1, z1}, mpbgVec3{x1, y1, z0}, mpbgVec3{x0, y1, z0}, mpbgVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	m.addQuad(mpbgVec3{x0, y0, z0}, mpbgVec3{x1, y0, z0}, mpbgVec3{x1, y0, z1}, mpbgVec3{x0, y0, z1}, mpbgVec3{0, -1, 0}, sx, sz)
}

// addBeam appends a rectangular strut from p0 to p1 with cross-section w x d.
func (m *mpbgSubmesh) addBeam(p0, p1 mpbgVec3, w, d float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length <= 1e-6 {
		return
	}
	bx, by, bz := mpbgBasis(dir)
	hw, hd := w*0.5, d*0.5

	c := func(p mpbgVec3, sx, sy float64) mpbgVec3 {
		return p.add(bx.mul(sx * hw)).add(by.mul(sy * hd))
	}
	a0, a1, a2, a3 := c(p0, -1, -1), c(p0, 1, -1), c(p0, 1, 1), c(p0, -1, 1)
	b0, b1, b2, b3 := c(p1, -1, -1), c(p1, 1, -1), c(p1, 1, 1), c(p1, -1, 1)

	// Side faces (outward CCW normals)
	m.addQuad(a0, a1, b1, b0, by.mul(-1), w, length)
	m.addQuad(a1, a2, b2, b1, bx, d, length)
	m.addQuad(a2, a3, b3, b2, by, w, length)
	m.addQuad(a3, a0, b0, b3, bx.mul(-1), d, length)
	// End caps
	m.addQuad(a0, a3, a2, a1, bz.mul(-1), w, d)
	m.addQuad(b0, b1, b2, b3, bz, w, d)
}

// addCylinder appends a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mpbgSubmesh) addCylinder(p0, p1 mpbgVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 4 {
		segs = 4
	}
	dir := p1.sub(p0)
	length := dir.len()
	if length <= 1e-6 {
		return
	}
	bx, by, bz := mpbgBasis(dir)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := bx.mul(ca).add(by.mul(sa))
		n := rad.add(bz.mul(slope)).normalize()
		m.addVertex(p0.add(rad.mul(r0)), n, u, 0)
		m.addVertex(p1.add(rad.mul(r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
	}

	if capBottom && r0 > 1e-6 {
		nBot := bz.mul(-1)
		center := m.addVertex(p0, nBot, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := bx.mul(ca).add(by.mul(sa))
			m.addVertex(p0.add(rad.mul(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capTop && r1 > 1e-6 {
		nTop := bz
		center := m.addVertex(p1, nTop, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := bx.mul(ca).add(by.mul(sa))
			m.addVertex(p1.add(rad.mul(r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addLathe revolves profile points [radius, yOffset] around the Y axis centered at (cx, cy, cz).
func (m *mpbgSubmesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, wobble func(ang, v float64) float64) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := len(profile)
	baseIdx := uint32(len(m.positions))

	for r := 0; r < rings; r++ {
		v := float64(r) / float64(rings-1)
		rad := profile[r][0]
		y := cy + profile[r][1]

		var dr, dy float64
		switch {
		case r == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case r == rings-1:
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		default:
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		// Outward normal in (r, y) plane for upward profile is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl <= 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}

		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			effR := rad
			if wobble != nil && rad > 1e-4 {
				effR = math.Max(1e-4, rad+wobble(ang, v))
			}
			px := cx + effR*ca
			pz := cz + effR*sa
			n := mpbgVec3{nr * ca, ny, nr * sa}
			m.addVertex(mpbgVec3{px, y, pz}, n, u, v)
		}
	}

	stride := uint32(segs + 1)
	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			a := baseIdx + uint32(r)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			// Counter-clockwise when viewed from outside (+radial): (a, c, d) and (a, d, b)
			// Wait: ang increases from +X toward +Z (right-hand around -Y), so moving +ang is clockwise from +Y.
			// Let's verify cross product:
			// p(a) = (R, y0, 0), p(b) = (R cos da, y0, R sin da) => b - a ≈ (0, 0, +R da)
			// p(c) = (R, y1, 0) => c - a = (0, +dy, 0)
			// (b - a) x (c - a) = (0,0,+1) x (0,+1,0) = (-1, 0, 0) (inward!).
			// Therefore outward CCW is (a, c, b) and (b, c, d)!
			m.addTri(a, c, b)
			m.addTri(b, c, d)
		}
	}
}

// addEllipsoid appends a UV sphere scaled by (rx, ry, rz) centered at c.
func (m *mpbgSubmesh) addEllipsoid(c mpbgVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	baseIdx := uint32(len(m.positions))
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v*math.Pi - math.Pi*0.5 // -pi/2 to +pi/2
		cp, sp := math.Cos(phi), math.Sin(phi)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, stt := math.Cos(theta), math.Sin(theta)
			p := mpbgVec3{
				x: c.x + rx*cp*ct,
				y: c.y + ry*sp,
				z: c.z + rz*cp*stt,
			}
			n := mpbgVec3{
				x: (cp * ct) / math.Max(rx, 1e-5),
				y: sp / math.Max(ry, 1e-5),
				z: (cp * stt) / math.Max(rz, 1e-5),
			}
			m.addVertex(p, n, u, v)
		}
	}
	stride := uint32(slices + 1)
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := baseIdx + uint32(st)*stride + uint32(sl)
			b := a + 1
			cc := a + stride
			d := cc + 1
			m.addTri(a, cc, b)
			m.addTri(b, cc, d)
		}
	}
}

// addTorus appends a torus centered at c with normal axis, majorR, minorR.
func (m *mpbgSubmesh) addTorus(c, axis mpbgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	bx, by, bz := mpbgBasis(axis)
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := bx.mul(ct).add(by.mul(st))
		ringCenter := c.add(ringDir.mul(majorR))
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := ringDir.mul(cp).add(bz.mul(sp))
			p := ringCenter.add(n.mul(minorR))
			m.addVertex(p, n, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := a + 1
			cc := a + stride
			d := cc + 1
			m.addTri(a, cc, d)
			m.addTri(a, d, b)
		}
	}
}

// addChain appends interlocking oval chain links along p0 -> p1.
func (m *mpbgSubmesh) addChain(p0, p1 mpbgVec3, linkStep, linkR, wireR float64, rng *mpbgRNG) {
	dir := p1.sub(p0)
	length := dir.len()
	if length <= 1e-4 {
		return
	}
	bx, by, bz := mpbgBasis(dir)
	count := int(math.Round(length / linkStep))
	if count < 2 {
		count = 2
	}
	step := length / float64(count)
	twistBase := rng.rangeFloat(0, math.Pi)
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) * step
		center := p0.add(bz.mul(t))
		ang := twistBase + float64(i%2)*math.Pi*0.5 + rng.rangeFloat(-0.08, 0.08)
		axis := bx.mul(math.Cos(ang)).add(by.mul(math.Sin(ang)))
		m.addTorus(center, axis, linkR, wireR, 10, 6)
	}
}

// -----------------------------------------------------------------------------
// Reusable gym / boxing prop component builders
// -----------------------------------------------------------------------------

type mpbgMeshes struct {
	bag    *mpbgSubmesh
	steel  *mpbgSubmesh
	chrome *mpbgSubmesh
	wood   *mpbgSubmesh
	gloves *mpbgSubmesh
	rubber *mpbgSubmesh
}

func mpbgNewMeshes() *mpbgMeshes {
	return &mpbgMeshes{
		bag:    &mpbgSubmesh{},
		steel:  &mpbgSubmesh{},
		chrome: &mpbgSubmesh{},
		wood:   &mpbgSubmesh{},
		gloves: &mpbgSubmesh{},
		rubber: &mpbgSubmesh{},
	}
}

func (ms *mpbgMeshes) all() []*mpbgSubmesh {
	return []*mpbgSubmesh{ms.bag, ms.steel, ms.chrome, ms.wood, ms.gloves, ms.rubber}
}

func (ms *mpbgMeshes) scaleAndGround(scale float64) {
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X *= float32(scale)
			sm.positions[i].Y *= float32(scale)
			sm.positions[i].Z *= float32(scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}
}

// mpbgAddHeavyBagAssembly builds a stitched leather heavy bag hanging from swivelPos down to bagBottomY,
// with 4 chains (or straps), top D-rings, and a floor tie-down anchor puck.
func mpbgAddHeavyBagAssembly(ms *mpbgMeshes, swivelPos mpbgVec3, bagBottomY, bagHeight, bagRadius float64, chains bool, rng *mpbgRNG) {
	cx, cz := swivelPos.x, swivelPos.z
	bagTopY := bagBottomY + bagHeight
	ringY := swivelPos.y - 0.055

	// Overhead swivel & central O-ring
	ms.chrome.addCylinder(swivelPos.add(mpbgVec3{0, 0.03, 0}), swivelPos.add(mpbgVec3{0, -0.02, 0}), 0.014, 0.014, 10, true, true)
	ms.chrome.addTorus(mpbgVec3{cx, ringY, cz}, mpbgVec3{0, 0, 1}, 0.032, 0.008, 12, 6)

	// Stitched leather heavy bag body with fuller bottom belly and seam ridges
	phase := rng.rangeFloat(0, 2*math.Pi)
	profile := [][2]float64{
		{0.002, 0.0},
		{bagRadius * 0.62, 0.018},
		{bagRadius * 0.94, 0.055},
		{bagRadius * 1.03, 0.14},
		{bagRadius * 1.05, bagHeight * 0.25},
		{bagRadius * 1.02, bagHeight * 0.48},
		{bagRadius * 1.035, bagHeight * 0.50}, // center stitched seam ridge
		{bagRadius * 1.00, bagHeight * 0.52},
		{bagRadius * 0.97, bagHeight * 0.78},
		{bagRadius * 0.99, bagHeight * 0.91}, // top collar seam band
		{bagRadius * 0.93, bagHeight * 0.96},
		{bagRadius * 0.60, bagHeight - 0.016},
		{0.002, bagHeight},
	}
	wobble := func(ang, v float64) float64 {
		if v < 0.08 || v > 0.92 {
			return 0
		}
		return 0.0035*math.Sin(4*ang+phase) + 0.002*math.Sin(7*ang-v*9.0+phase)
	}
	ms.bag.addLathe(cx, bagBottomY, cz, profile, 24, wobble)

	// Top reinforced collar band and 4 suspension straps/chains
	tabR := bagRadius * 0.84
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dx, dz := math.Cos(ang), math.Sin(ang)
		tabBase := mpbgVec3{cx + dx*tabR, bagTopY - 0.045, cz + dz*tabR}
		tabTop := mpbgVec3{cx + dx*tabR, bagTopY + 0.025, cz + dz*tabR}
		ms.rubber.addBeam(tabBase, tabTop, 0.036, 0.012)
		dRingPos := mpbgVec3{cx + dx*tabR, bagTopY + 0.035, cz + dz*tabR}
		ms.chrome.addTorus(dRingPos, mpbgVec3{-dz, 0, dx}, 0.022, 0.006, 10, 6)

		hookStart := mpbgVec3{cx + dx*0.026, ringY - 0.022, cz + dz*0.026}
		if chains {
			ms.chrome.addChain(hookStart, dRingPos, 0.036, 0.016, 0.0045, rng)
		} else {
			ms.rubber.addBeam(hookStart, dRingPos, 0.028, 0.008)
		}
	}

	// Bottom tie-down D-ring, elastic cord, and floor anchor puck
	botDRing := mpbgVec3{cx, bagBottomY - 0.018, cz}
	ms.chrome.addTorus(botDRing, mpbgVec3{1, 0, 0}, 0.020, 0.0055, 10, 6)
	ms.rubber.addCylinder(mpbgVec3{cx, 0.0, cz}, mpbgVec3{cx, 0.045, cz}, 0.14, 0.125, 18, true, true)
	ms.chrome.addTorus(mpbgVec3{cx, 0.055, cz}, mpbgVec3{0, 0, 1}, 0.020, 0.0055, 10, 6)
	ms.rubber.addCylinder(mpbgVec3{cx, 0.055, cz}, botDRing, 0.008, 0.008, 8, false, false)
}

// mpbgAddGlovePair adds a recognizable pair of boxing gloves hanging from hookPos (if hanging)
// or resting on surfacePos (if !hanging).
func mpbgAddGlovePair(ms *mpbgMeshes, anchor mpbgVec3, hanging bool, rng *mpbgRNG) {
	offsets := [2]float64{-0.095, 0.095}
	for i, ox := range offsets {
		tilt := rng.rangeFloat(-0.08, 0.08)
		sign := 1.0
		if i == 0 {
			sign = -1.0
		}
		if hanging {
			// Hanging lace cord from peg
			laceTop := anchor.add(mpbgVec3{ox * 0.25, 0.0, 0.0})
			cuffTop := anchor.add(mpbgVec3{ox + tilt*0.1, -0.14, 0.02 * sign})
			ms.rubber.addCylinder(laceTop, cuffTop, 0.0045, 0.0045, 6, false, false)
			// Wrist cuff
			cuffBot := cuffTop.add(mpbgVec3{0, -0.11, 0})
			ms.gloves.addCylinder(cuffTop, cuffBot, 0.042, 0.052, 12, true, true)
			// Main padded fist dome
			fistCenter := cuffBot.add(mpbgVec3{0, -0.075, 0.012})
			ms.gloves.addEllipsoid(fistCenter, 0.068, 0.092, 0.062, 10, 14)
			// Side thumb lobe
			thumbCenter := fistCenter.add(mpbgVec3{-sign * 0.055, 0.015, 0.028})
			ms.gloves.addEllipsoid(thumbCenter, 0.032, 0.052, 0.032, 8, 10)
			// Wrist strap band
			ms.rubber.addCylinder(cuffTop.add(mpbgVec3{0, -0.02, 0}), cuffTop.add(mpbgVec3{0, -0.055, 0}), 0.046, 0.049, 12, false, false)
		} else {
			// Resting flat on a surface at anchor.y
			cuffBack := anchor.add(mpbgVec3{ox, 0.048, -0.11})
			cuffFront := anchor.add(mpbgVec3{ox + tilt*0.08, 0.054, -0.01})
			ms.gloves.addCylinder(cuffBack, cuffFront, 0.042, 0.052, 12, true, true)
			ms.rubber.addCylinder(cuffBack.add(mpbgVec3{0, 0, 0.02}), cuffBack.add(mpbgVec3{0, 0, 0.055}), 0.046, 0.048, 12, false, false)
			fistCenter := cuffFront.add(mpbgVec3{0, 0.008, 0.08})
			ms.gloves.addEllipsoid(fistCenter, 0.066, 0.058, 0.090, 10, 14)
			thumbCenter := fistCenter.add(mpbgVec3{-sign * 0.054, -0.004, -0.018})
			ms.gloves.addEllipsoid(thumbCenter, 0.030, 0.028, 0.050, 8, 10)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mpbgBuildHeavy builds a heavy boxing bag suspended from a powder-coated steel A-frame stand.
func mpbgBuildHeavy(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		standH   = 2.24
		rearZ    = -0.78
		frontZ   = 0.56
		footW    = 0.62
		footPadH = 0.025
		railY    = 0.065
	)

	// Rubber floor foot pads (3 points of contact on y=0)
	footPts := []mpbgVec3{
		{-footW, footPadH * 0.5, frontZ},
		{footW, footPadH * 0.5, frontZ},
		{-0.36, footPadH * 0.5, rearZ},
		{0.36, footPadH * 0.5, rearZ},
	}
	for _, fp := range footPts {
		ms.rubber.addBox(fp.x, fp.y, fp.z, 0.11, footPadH, 0.14)
	}

	// Steel floor base rails (V/U-frame)
	ms.steel.addBeam(mpbgVec3{-0.36, railY, rearZ}, mpbgVec3{0.36, railY, rearZ}, 0.07, 0.07)
	ms.steel.addBeam(mpbgVec3{-0.34, railY, rearZ}, mpbgVec3{-footW, railY, frontZ}, 0.065, 0.065)
	ms.steel.addBeam(mpbgVec3{0.34, railY, rearZ}, mpbgVec3{footW, railY, frontZ}, 0.065, 0.065)
	// Rear stabilizer crossbar + weight-plate pegs
	ms.steel.addBeam(mpbgVec3{-0.46, railY, -0.28}, mpbgVec3{0.46, railY, -0.28}, 0.055, 0.055)
	for _, px := range []float64{-0.36, 0.36} {
		ms.chrome.addCylinder(mpbgVec3{px, railY + 0.03, rearZ}, mpbgVec3{px, railY + 0.28, rearZ}, 0.015, 0.015, 10, true, true)
	}
	ms.chrome.addCylinder(mpbgVec3{-footW, railY + 0.03, frontZ}, mpbgVec3{-footW, railY + 0.24, frontZ}, 0.015, 0.015, 10, true, true)
	ms.chrome.addCylinder(mpbgVec3{footW, railY + 0.03, frontZ}, mpbgVec3{footW, railY + 0.24, frontZ}, 0.015, 0.015, 10, true, true)

	// Main rear upright column + angled A-frame side struts
	rearBase := mpbgVec3{0, railY, rearZ}
	rearTop := mpbgVec3{0, standH, rearZ + 0.14}
	ms.steel.addBeam(rearBase, rearTop, 0.08, 0.08)
	ms.steel.addBeam(mpbgVec3{-footW * 0.85, railY, 0.22}, mpbgVec3{0, standH * 0.78, rearZ + 0.10}, 0.055, 0.055)
	ms.steel.addBeam(mpbgVec3{footW * 0.85, railY, 0.22}, mpbgVec3{0, standH * 0.78, rearZ + 0.10}, 0.055, 0.055)

	// Top cantilevered jib arm + diagonal knee brace
	jibTip := mpbgVec3{0, standH, 0.04}
	ms.steel.addBeam(rearTop.add(mpbgVec3{0, 0, -0.05}), jibTip, 0.08, 0.08)
	ms.steel.addBeam(mpbgVec3{0, standH - 0.42, rearZ + 0.12}, mpbgVec3{0, standH - 0.02, -0.22}, 0.055, 0.055)

	// Heavy bag assembly hanging at (0, standH-0.04, 0)
	mpbgAddHeavyBagAssembly(ms, mpbgVec3{0, standH - 0.04, 0}, 0.56, 1.18, 0.185, opts.Chains, rng)

	// Side glove hook peg and optional hanging gloves
	pegStart := mpbgVec3{0.04, 1.48, rearZ + 0.08}
	pegEnd := mpbgVec3{0.24, 1.50, rearZ + 0.08}
	ms.chrome.addCylinder(pegStart, pegEnd, 0.012, 0.012, 8, true, true)
	if opts.Gloves {
		mpbgAddGlovePair(ms, mpbgVec3{0.18, 1.50, rearZ + 0.08}, true, rng)
	}
}

// mpbgBuildSpeedBag builds a frame-mounted circular hardwood rebound drum with swivel and teardrop leather speed bag.
func mpbgBuildSpeedBag(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		frameH = 2.12
		backZ  = -0.48
		drumY  = 1.82
		drumR  = 0.34
		drumTh = 0.055
	)

	// Rubber floor pads and steel H-base grounded on y=0
	for _, x := range []float64{-0.38, 0.38} {
		for _, z := range []float64{backZ - 0.10, 0.36} {
			ms.rubber.addBox(x, 0.012, z, 0.09, 0.024, 0.10)
		}
		ms.steel.addBeam(mpbgVec3{x, 0.05, backZ - 0.10}, mpbgVec3{x, 0.05, 0.36}, 0.06, 0.06)
	}
	ms.steel.addBeam(mpbgVec3{-0.38, 0.05, backZ}, mpbgVec3{0.38, 0.05, backZ}, 0.06, 0.06)

	// Twin vertical steel uprights + wall-mount flange plates + crossbars
	for _, x := range []float64{-0.26, 0.26} {
		ms.steel.addBeam(mpbgVec3{x, 0.05, backZ}, mpbgVec3{x, frameH, backZ}, 0.055, 0.055)
		ms.steel.addBeam(mpbgVec3{x, 0.05, 0.12}, mpbgVec3{x, 0.85, backZ}, 0.045, 0.045)
		// Wall-mount bracket plates on rear face
		ms.steel.addBox(x, 1.50, backZ-0.032, 0.11, 0.14, 0.012)
		ms.steel.addBox(x, 1.98, backZ-0.032, 0.11, 0.14, 0.012)
		ms.chrome.addCylinder(mpbgVec3{x, 1.50, backZ - 0.042}, mpbgVec3{x, 1.50, backZ - 0.02}, 0.010, 0.010, 8, true, true)
		ms.chrome.addCylinder(mpbgVec3{x, 1.98, backZ - 0.042}, mpbgVec3{x, 1.98, backZ - 0.02}, 0.010, 0.010, 8, true, true)
		// Horizontal cantilever support arms holding the rebound drum
		ms.steel.addBeam(mpbgVec3{x, drumY + 0.045, backZ}, mpbgVec3{x, drumY + 0.045, 0.18}, 0.045, 0.045)
		ms.steel.addBeam(mpbgVec3{x, drumY - 0.30, backZ}, mpbgVec3{x, drumY + 0.02, -0.08}, 0.038, 0.038)
	}
	ms.steel.addBeam(mpbgVec3{-0.26, 1.20, backZ}, mpbgVec3{0.26, 1.20, backZ}, 0.045, 0.045)
	ms.steel.addBeam(mpbgVec3{-0.26, drumY + 0.045, backZ}, mpbgVec3{0.26, drumY + 0.045, backZ}, 0.045, 0.045)

	// Circular laminated hardwood rebound drum
	ms.wood.addCylinder(mpbgVec3{0, drumY - drumTh*0.5, 0}, mpbgVec3{0, drumY + drumTh*0.5, 0}, drumR, drumR*0.985, 28, true, true)
	// Steel top reinforcement ring on drum
	ms.steel.addTorus(mpbgVec3{0, drumY + drumTh*0.5 + 0.008, 0}, mpbgVec3{0, 1, 0}, drumR*0.86, 0.014, 24, 6)

	// Precision ball-hook swivel under drum center
	swivelTop := drumY - drumTh*0.5
	ms.chrome.addCylinder(mpbgVec3{0, swivelTop, 0}, mpbgVec3{0, swivelTop - 0.018, 0}, 0.048, 0.042, 16, true, true)
	ms.chrome.addEllipsoid(mpbgVec3{0, swivelTop - 0.032, 0}, 0.018, 0.018, 0.018, 8, 12)
	ms.chrome.addTorus(mpbgVec3{0, swivelTop - 0.056, 0}, mpbgVec3{0, 0, 1}, 0.014, 0.004, 10, 6)

	bagTopY := swivelTop - 0.068
	if opts.Chains {
		ms.chrome.addChain(mpbgVec3{0, swivelTop - 0.048, 0}, mpbgVec3{0, bagTopY - 0.01, 0}, 0.018, 0.009, 0.003, rng)
		bagTopY -= 0.025
	}

	// Teardrop leather speed bag
	const bagH = 0.27
	bagBotY := bagTopY - bagH
	phase := rng.rangeFloat(0, 2*math.Pi)
	tearProfile := [][2]float64{
		{0.002, 0.0},
		{0.038, 0.014},
		{0.074, 0.042},
		{0.095, 0.088},
		{0.092, 0.135},
		{0.072, 0.180},
		{0.044, 0.222},
		{0.024, 0.252},
		{0.016, bagH},
	}
	ms.bag.addLathe(0, bagBotY, 0, tearProfile, 22, func(ang, v float64) float64 {
		return 0.0018 * math.Sin(6*ang+phase)
	})
	// Top leather hanging loop
	ms.rubber.addTorus(mpbgVec3{0, bagTopY + 0.008, 0}, mpbgVec3{1, 0, 0}, 0.014, 0.005, 10, 6)

	// Side peg for boxing gloves
	ms.chrome.addCylinder(mpbgVec3{0.28, 1.32, backZ}, mpbgVec3{0.46, 1.34, backZ}, 0.011, 0.011, 8, true, true)
	if opts.Gloves {
		mpbgAddGlovePair(ms, mpbgVec3{0.40, 1.34, backZ}, true, rng)
	}
}

// mpbgBuildFreestanding builds a water-filled heavy cylindrical base with spring-neck foam kickboxing bag.
func mpbgBuildFreestanding(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		baseH   = 0.44
		baseR   = 0.34
		springH = 0.22
		bagH    = 1.18
		bagR    = 0.185
	)

	// Molded water-filled heavy cylindrical rubber/HDPE base resting flat on y=0
	baseProfile := [][2]float64{
		{0.002, 0.0},
		{baseR, 0.0},
		{baseR, 0.06},
		{baseR * 0.96, 0.08}, // grip groove
		{baseR * 0.99, 0.12},
		{baseR * 0.96, 0.34},
		{baseR * 0.90, 0.41},
		{baseR * 0.80, baseH},
		{0.002, baseH},
	}
	ms.rubber.addLathe(0, 0, 0, baseProfile, 28, nil)

	// Water fill port cap on base shoulder
	ms.chrome.addCylinder(mpbgVec3{0.21, baseH - 0.01, 0.08}, mpbgVec3{0.21, baseH + 0.022, 0.08}, 0.032, 0.030, 14, true, true)

	// Bolted steel mounting flange on base top
	ms.steel.addCylinder(mpbgVec3{0, baseH, 0}, mpbgVec3{0, baseH + 0.025, 0}, 0.15, 0.14, 18, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		bx, bz := 0.115*math.Cos(ang), 0.115*math.Sin(ang)
		ms.chrome.addCylinder(mpbgVec3{bx, baseH + 0.022, bz}, mpbgVec3{bx, baseH + 0.036, bz}, 0.009, 0.009, 6, true, true)
	}

	// Heavy flex-spring neck assembly (stacked chrome coil rings + inner rubber core)
	ms.rubber.addCylinder(mpbgVec3{0, baseH + 0.02, 0}, mpbgVec3{0, baseH + springH + 0.02, 0}, 0.055, 0.055, 14, true, true)
	coils := 6
	if !opts.Chains {
		// Smooth rubberized flex-neck boot when chains/hardware detail is disabled
		ms.rubber.addCylinder(mpbgVec3{0, baseH + 0.025, 0}, mpbgVec3{0, baseH + springH + 0.02, 0}, 0.095, 0.088, 18, true, true)
	} else {
		for i := 0; i < coils; i++ {
			y := baseH + 0.04 + float64(i)*(springH-0.04)/float64(coils-1)
			ms.chrome.addTorus(mpbgVec3{0, y, 0}, mpbgVec3{0, 1, 0}, 0.082, 0.014, 18, 8)
		}
	}

	// Tall high-density foam kickboxing striking column
	bagStartY := baseH + springH
	phase := rng.rangeFloat(0, 2*math.Pi)
	bagProfile := [][2]float64{
		{0.002, 0.0},
		{bagR * 0.85, 0.015},
		{bagR, 0.06},
		{bagR, bagH * 0.30},
		{bagR * 1.02, bagH * 0.32}, // lower target seam ring
		{bagR, bagH * 0.34},
		{bagR, bagH * 0.68},
		{bagR * 1.02, bagH * 0.70}, // upper target seam ring
		{bagR, bagH * 0.72},
		{bagR * 0.98, bagH - 0.09},
		{bagR * 0.82, bagH - 0.035},
		{bagR * 0.45, bagH - 0.008},
		{0.002, bagH},
	}
	ms.bag.addLathe(0, bagStartY, 0, bagProfile, 26, func(ang, v float64) float64 {
		if v < 0.06 || v > 0.90 {
			return 0
		}
		return 0.0022 * math.Sin(5*ang+phase)
	})

	// Optional boxing gloves resting on the base rim
	if opts.Gloves {
		mpbgAddGlovePair(ms, mpbgVec3{0, 0.0, baseR + 0.14}, false, rng)
	}
}

// mpbgBuildDoubleEnd builds a vertical floor-to-ceiling bungee rig with spherical leather reflex bag.
func mpbgBuildDoubleEnd(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		ceilY = 2.55
		bagY  = 1.40
		bagR  = 0.14
		bagRY = 0.155
	)

	// Floor weighted rubber/steel anchor plate at y=0
	ms.rubber.addCylinder(mpbgVec3{0, 0.0, 0}, mpbgVec3{0, 0.032, 0}, 0.17, 0.155, 22, true, true)
	ms.steel.addCylinder(mpbgVec3{0, 0.032, 0}, mpbgVec3{0, 0.044, 0}, 0.095, 0.090, 18, true, true)
	ms.chrome.addTorus(mpbgVec3{0, 0.056, 0}, mpbgVec3{0, 0, 1}, 0.022, 0.006, 12, 6)

	// Ceiling anchor plate at ceilY
	ms.steel.addCylinder(mpbgVec3{0, ceilY - 0.018, 0}, mpbgVec3{0, ceilY, 0}, 0.10, 0.11, 18, true, true)
	ms.chrome.addTorus(mpbgVec3{0, ceilY - 0.032, 0}, mpbgVec3{0, 0, 1}, 0.022, 0.006, 12, 6)

	// Spherical 8-panel stitched leather reflex bag
	phase := rng.rangeFloat(0, 2*math.Pi)
	stacks := 16
	profile := make([][2]float64, 0, stacks+1)
	for i := 0; i <= stacks; i++ {
		t := float64(i) / float64(stacks)
		phi := t*math.Pi - math.Pi*0.5
		r := bagR * math.Cos(phi)
		if r < 0.002 {
			r = 0.002
		}
		y := bagRY * math.Sin(phi)
		profile = append(profile, [2]float64{r, y})
	}
	ms.bag.addLathe(0, bagY, 0, profile, 24, func(ang, v float64) float64 {
		// 8-panel stitched seam indentation
		seam := math.Abs(math.Sin(4.0*ang + phase))
		return -0.003 * (1.0 - seam) * math.Sin(v*math.Pi)
	})

	// Top and bottom reinforced leather loops & chrome D-rings
	botLoopY := bagY - bagRY - 0.028
	topLoopY := bagY + bagRY + 0.028
	ms.rubber.addBox(0, bagY-bagRY-0.010, 0, 0.032, 0.030, 0.014)
	ms.rubber.addBox(0, bagY+bagRY+0.010, 0, 0.032, 0.030, 0.014)
	ms.chrome.addTorus(mpbgVec3{0, botLoopY, 0}, mpbgVec3{1, 0, 0}, 0.018, 0.005, 10, 6)
	ms.chrome.addTorus(mpbgVec3{0, topLoopY, 0}, mpbgVec3{1, 0, 0}, 0.018, 0.005, 10, 6)

	// Lower and upper bungee cords with optional short chrome adjustment chains
	if opts.Chains {
		ms.chrome.addChain(mpbgVec3{0, 0.065, 0}, mpbgVec3{0, 0.24, 0}, 0.030, 0.013, 0.004, rng)
		ms.rubber.addCylinder(mpbgVec3{0, 0.24, 0}, mpbgVec3{0, botLoopY - 0.01, 0}, 0.0085, 0.0085, 10, false, false)
		ms.rubber.addCylinder(mpbgVec3{0, topLoopY + 0.01, 0}, mpbgVec3{0, ceilY - 0.22, 0}, 0.0085, 0.0085, 10, false, false)
		ms.chrome.addChain(mpbgVec3{0, ceilY - 0.22, 0}, mpbgVec3{0, ceilY - 0.04, 0}, 0.030, 0.013, 0.004, rng)
	} else {
		ms.rubber.addCylinder(mpbgVec3{0, 0.062, 0}, mpbgVec3{0, botLoopY - 0.01, 0}, 0.0085, 0.0085, 10, false, false)
		ms.rubber.addCylinder(mpbgVec3{0, topLoopY + 0.01, 0}, mpbgVec3{0, ceilY - 0.038, 0}, 0.0085, 0.0085, 10, false, false)
	}

	// Optional boxing gloves resting next to the floor anchor
	if opts.Gloves {
		mpbgAddGlovePair(ms, mpbgVec3{0.34, 0.0, 0.08}, false, rng)
	}
}

// mpbgBuildRack builds a multi-station gym steel gantry rack hanging 1..4 heavy bags.
func mpbgBuildRack(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		rackH    = 2.34
		baySpan  = 1.12
		halfD    = 0.62
		footPadH = 0.026
		railY    = 0.068
	)
	totalW := math.Max(1.65, float64(opts.Bags)*baySpan+0.48)
	halfW := totalW * 0.5

	// Two end A-frame steel gantry legs with floor skids and rubber feet
	for _, side := range []float64{-1.0, 1.0} {
		x := side * halfW
		for _, z := range []float64{-halfD, halfD} {
			ms.rubber.addBox(x, footPadH*0.5, z, 0.12, footPadH, 0.14)
		}
		// Floor skid beam
		ms.steel.addBeam(mpbgVec3{x, railY, -halfD}, mpbgVec3{x, railY, halfD}, 0.08, 0.08)
		// A-frame sloped legs meeting at top crossbar
		ms.steel.addBeam(mpbgVec3{x, railY, -halfD + 0.08}, mpbgVec3{x, rackH, -0.05}, 0.075, 0.075)
		ms.steel.addBeam(mpbgVec3{x, railY, halfD - 0.08}, mpbgVec3{x, rackH, 0.05}, 0.075, 0.075)
		// Mid horizontal A-frame brace
		ms.steel.addBeam(mpbgVec3{x, rackH * 0.48, -halfD * 0.50}, mpbgVec3{x, rackH * 0.48, halfD * 0.50}, 0.055, 0.055)
		// Diagonal knee brace into overhead beam
		ms.steel.addBeam(mpbgVec3{x, rackH - 0.45, 0}, mpbgVec3{x - side*0.42, rackH - 0.02, 0}, 0.055, 0.055)
		// Weight plate pegs on floor skid ends
		ms.chrome.addCylinder(mpbgVec3{x, railY + 0.03, -halfD + 0.05}, mpbgVec3{x, railY + 0.25, -halfD + 0.05}, 0.015, 0.015, 10, true, true)
		ms.chrome.addCylinder(mpbgVec3{x, railY + 0.03, halfD - 0.05}, mpbgVec3{x, railY + 0.25, halfD - 0.05}, 0.015, 0.015, 10, true, true)
	}

	// Twin overhead steel gantry I-beam / box-section rails
	ms.steel.addBeam(mpbgVec3{-halfW - 0.08, rackH, -0.045}, mpbgVec3{halfW + 0.08, rackH, -0.045}, 0.085, 0.065)
	ms.steel.addBeam(mpbgVec3{-halfW - 0.08, rackH, 0.045}, mpbgVec3{halfW + 0.08, rackH, 0.045}, 0.085, 0.065)

	// Hang N heavy bags evenly spaced along the gantry beam
	for i := 0; i < opts.Bags; i++ {
		var bx float64
		if opts.Bags == 1 {
			bx = 0
		} else {
			span := float64(opts.Bags-1) * baySpan
			bx = -span*0.5 + float64(i)*baySpan
		}
		// Steel hanger bracket clamping the twin overhead beams
		ms.steel.addBox(bx, rackH-0.01, 0, 0.12, 0.11, 0.18)
		hVar := rng.rangeFloat(-0.04, 0.04)
		mpbgAddHeavyBagAssembly(ms, mpbgVec3{bx, rackH - 0.06, 0}, 0.56+hVar, 1.18, 0.185, opts.Chains, rng)
	}

	// Glove hooks on right end post
	pegStart := mpbgVec3{halfW + 0.04, 1.48, 0.0}
	pegEnd := mpbgVec3{halfW + 0.22, 1.50, 0.0}
	ms.chrome.addCylinder(pegStart, pegEnd, 0.012, 0.012, 8, true, true)
	if opts.Gloves {
		mpbgAddGlovePair(ms, mpbgVec3{halfW + 0.16, 1.50, 0.0}, true, rng)
	}
}

// mpbgBuildWooden builds a traditional hardwood Wing Chun Muk Yan Jong training dummy with slotted frame.
func mpbgBuildWooden(ms *mpbgMeshes, opts mpbgOptions, rng *mpbgRNG) {
	const (
		postX    = 0.66
		postH    = 1.56
		sledHalf = 0.36
		padH     = 0.018
		trunkR   = 0.112
		trunkBot = 0.22
		trunkTop = 1.70
	)

	// Slotted hardwood frame: floor sleds + rubber non-slip pads + vertical posts + mortise braces
	for _, side := range []float64{-1.0, 1.0} {
		x := side * postX
		// Non-slip rubber floor pads at y=0
		ms.rubber.addBox(x, padH*0.5, -sledHalf+0.07, 0.11, padH, 0.12)
		ms.rubber.addBox(x, padH*0.5, sledHalf-0.07, 0.11, padH, 0.12)
		// Horizontal hardwood floor sled
		ms.wood.addBox(x, padH+0.045, 0, 0.10, 0.09, sledHalf*2.0)
		// Vertical hardwood side post
		ms.wood.addBox(x, padH+0.09+postH*0.5, 0, 0.095, postH, 0.095)
		// Front and rear angled mortise knee braces
		ms.wood.addBeam(mpbgVec3{x, padH + 0.08, -sledHalf + 0.06}, mpbgVec3{x, 0.50, -0.02}, 0.06, 0.06)
		ms.wood.addBeam(mpbgVec3{x, padH + 0.08, sledHalf - 0.06}, mpbgVec3{x, 0.50, 0.02}, 0.06, 0.06)
	}

	// Two horizontal hardwood slats passing through the trunk and pinned at side posts
	for _, slatY := range []float64{0.56, 1.18} {
		ms.wood.addBox(0, slatY, 0, postX*2.0+0.20, 0.085, 0.042)
		// Locking pins / wedges outside each side post
		for _, side := range []float64{-1.0, 1.0} {
			px := side * (postX + 0.075)
			ms.chrome.addCylinder(mpbgVec3{px, slatY - 0.065, 0}, mpbgVec3{px, slatY + 0.065, 0}, 0.011, 0.009, 8, true, true)
		}
	}

	// Turned hardwood Muk Yan Jong trunk with chamfered top dome and carved neck rings
	trunkH := trunkTop - trunkBot
	trunkProfile := [][2]float64{
		{0.002, 0.0},
		{trunkR * 0.92, 0.012},
		{trunkR, 0.035},
		{trunkR, trunkH - 0.24},
		{trunkR * 0.94, trunkH - 0.22}, // decorative carved neck groove
		{trunkR, trunkH - 0.20},
		{trunkR, trunkH - 0.06},
		{trunkR * 0.90, trunkH - 0.025},
		{trunkR * 0.55, trunkH - 0.006},
		{0.002, trunkH},
	}
	grainPhase := rng.rangeFloat(0, 2*math.Pi)
	ms.wood.addLathe(0, trunkBot, 0, trunkProfile, 26, func(ang, v float64) float64 {
		return 0.0012 * math.Sin(3*ang+grainPhase)
	})

	// Two upper protruding tapered wooden arms (classic Wing Chun slight vertical stagger & inward angle)
	upperArmSpecs := []struct {
		x0, y0, x1, y1, z1 float64
	}{
		{-0.045, 1.32, -0.095, 1.30, 0.36},
		{0.045, 1.295, 0.095, 1.275, 0.36},
	}
	for _, arm := range upperArmSpecs {
		p0 := mpbgVec3{arm.x0, arm.y0, 0.05}
		p1 := mpbgVec3{arm.x1, arm.y1, arm.z1}
		ms.wood.addBox(arm.x0, arm.y0, 0.09, 0.048, 0.048, 0.05) // square mortise collar
		ms.wood.addCylinder(p0, p1, 0.034, 0.021, 14, true, true)
		ms.wood.addEllipsoid(p1, 0.021, 0.021, 0.021, 6, 10)
	}

	// Lower center protruding tapered wooden arm
	midP0 := mpbgVec3{0, 0.98, 0.05}
	midP1 := mpbgVec3{0, 0.96, 0.37}
	ms.wood.addBox(0, 0.98, 0.09, 0.052, 0.052, 0.05)
	ms.wood.addCylinder(midP0, midP1, 0.036, 0.022, 14, true, true)
	ms.wood.addEllipsoid(midP1, 0.022, 0.022, 0.022, 6, 10)

	// Traditional bent wooden leg emerging from lower trunk
	legRoot := mpbgVec3{0, 0.62, 0.06}
	legKnee := mpbgVec3{0, 0.42, 0.27}
	legFoot := mpbgVec3{0, 0.16, 0.36}
	ms.wood.addBox(0, 0.62, 0.09, 0.072, 0.082, 0.06)
	ms.wood.addBeam(legRoot, legKnee, 0.072, 0.078)
	ms.wood.addBeam(legKnee, legFoot, 0.068, 0.072)
	ms.wood.addEllipsoid(legKnee, 0.040, 0.042, 0.042, 8, 10)

	// Side wooden peg on right upright post + optional hanging training gloves
	if opts.Gloves {
		ms.wood.addCylinder(mpbgVec3{postX + 0.04, 1.34, 0}, mpbgVec3{postX + 0.22, 1.36, 0}, 0.013, 0.011, 8, true, true)
		mpbgAddGlovePair(ms, mpbgVec3{postX + 0.16, 1.36, 0}, true, rng)
	}
}

// -----------------------------------------------------------------------------
// Scene assembly and GLB export
// -----------------------------------------------------------------------------

func mpbgBuildScene(opts mpbgOptions) (*scenemodel.Built, mpbgReport, error) {
	ms := mpbgNewMeshes()
	rng := mpbgNewRNG(opts.Seed)

	switch opts.Preset {
	case "heavy":
		mpbgBuildHeavy(ms, opts, rng)
	case "speedbag":
		mpbgBuildSpeedBag(ms, opts, rng)
	case "freestanding":
		mpbgBuildFreestanding(ms, opts, rng)
	case "doubleend":
		mpbgBuildDoubleEnd(ms, opts, rng)
	case "rack":
		mpbgBuildRack(ms, opts, rng)
	case "wooden":
		mpbgBuildWooden(ms, opts, rng)
	default:
		return nil, mpbgReport{}, fmt.Errorf("gen mesh punchingbag: unsupported style %q", opts.Preset)
	}

	ms.scaleAndGround(opts.Scale)

	pal := mpbgPaletteForColor(opts.Color)
	type mpbgSpec struct {
		mesh *mpbgSubmesh
		mat  scenemodel.Material
	}
	specs := []mpbgSpec{
		{
			mesh: ms.bag,
			mat: scenemodel.Material{
				Name:      "bag_leather",
				BaseColor: pal.bag,
				Roughness: 0.48,
				Metallic:  0.04,
			},
		},
		{
			mesh: ms.steel,
			mat: scenemodel.Material{
				Name:      "stand_steel",
				BaseColor: pal.steel,
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			mesh: ms.chrome,
			mat: scenemodel.Material{
				Name:      "chrome_hardware",
				BaseColor: pal.chrome,
				Roughness: 0.20,
				Metallic:  0.92,
			},
		},
		{
			mesh: ms.wood,
			mat: scenemodel.Material{
				Name:      "hardwood",
				BaseColor: pal.wood,
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			mesh: ms.gloves,
			mat: scenemodel.Material{
				Name:      "boxing_gloves",
				BaseColor: pal.gloves,
				Roughness: 0.40,
				Metallic:  0.03,
			},
		},
		{
			mesh: ms.rubber,
			mat: scenemodel.Material{
				Name:      "rubber_base",
				BaseColor: pal.rubber,
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.WithArea(sp.mesh.positions, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("punchingbag")
	if err := root.AddChild(node); err != nil {
		return nil, mpbgReport{}, fmt.Errorf("gen mesh punchingbag: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"punchingbag": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "punchingbag",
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

	rep := mpbgReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Bags:      opts.Bags,
		Gloves:    opts.Gloves,
		Chains:    opts.Chains,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpbgCleanVec3(bMin),
		BoundsMax: mpbgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpbgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mpbgWriteGLB(outPath string, opts mpbgOptions) (mpbgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpbgReport{}, errors.New("gen mesh punchingbag: output path is required")
	}

	built, rep, err := mpbgBuildScene(opts)
	if err != nil {
		return mpbgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpbgReport{}, fmt.Errorf("gen mesh punchingbag: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mpbgReport{}, fmt.Errorf("gen mesh punchingbag: mkdir: %w", err)
	}
	if err := mpbgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpbgReport{}, fmt.Errorf("gen mesh punchingbag: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mpbgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-mpbg-*.tmp")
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
	if err := tmp.Chmod(0o644); err != nil {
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
