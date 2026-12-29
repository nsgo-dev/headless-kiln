package meshcor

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
	mcrlDefaultStyle  = "western"
	mcrlDefaultWidth  = 8.0
	mcrlDefaultDepth  = 6.0
	mcrlDefaultHeight = 1.5
	mcrlDefaultOpen   = 0.0
	mcrlDefaultSeed   = int64(1)
	mcrlMaxDim        = 50.0
)

var MeshcorralCommand = &clikit.Command{
	Name:    "meshcorral",
	Summary: "Generate a procedural Old West split-rail horse corral, rodeo chute-gate arena pen, or medieval livestock paddock GLB",
	Define:  mcrlDefine,
}

type mcrlOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mcrlReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrlResult struct {
	clikit.Result
	mcrlReport
}

func mcrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrlDefaultStyle, "corral `style`: western, rodeo, or medieval")
	fs.Float64Var(&width, "width", mcrlDefaultWidth, "enclosure width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mcrlDefaultDepth, "enclosure depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", mcrlDefaultHeight, "fence rail height in `metres` (> 0)")
	fs.Float64Var(&open, "open", mcrlDefaultOpen, "gate swing opening `factor` in [0, 1] (0 = closed, 1 = fully open)")
	fs.Int64Var(&seed, "seed", mcrlDefaultSeed, "deterministic PRNG `seed` for timber, hay, and hurdle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh corral takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh corral needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mcrlValidStyle(styleNorm) {
			return clikit.Usagef("-style must be western, rodeo, or medieval, got %q", style)
		}

		if !mcrlIsFinite(width) || width <= 0 || width > mcrlMaxDim {
			return clikit.Usagef("-width must be finite and in (0, %v], got %v", mcrlMaxDim, width)
		}
		if !mcrlIsFinite(depth) || depth <= 0 || depth > mcrlMaxDim {
			return clikit.Usagef("-depth must be finite and in (0, %v], got %v", mcrlMaxDim, depth)
		}
		if !mcrlIsFinite(height) || height <= 0 || height > mcrlMaxDim {
			return clikit.Usagef("-height must be finite and in (0, %v], got %v", mcrlMaxDim, height)
		}
		if !mcrlIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mcrlOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mcrlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcorral"},
			mcrlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrlValidStyle(s string) bool {
	switch s {
	case "western", "rodeo", "medieval":
		return true
	default:
		return false
	}
}

type mcrlVec3 struct {
	x, y, z float64
}

func mcrlV3(x, y, z float64) mcrlVec3 {
	return mcrlVec3{x: x, y: y, z: z}
}

func (v mcrlVec3) add(o mcrlVec3) mcrlVec3 {
	return mcrlVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcrlVec3) sub(o mcrlVec3) mcrlVec3 {
	return mcrlVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcrlVec3) mul(s float64) mcrlVec3 {
	return mcrlVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcrlVec3) dot(o mcrlVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mcrlVec3) cross(o mcrlVec3) mcrlVec3 {
	return mcrlVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcrlVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcrlVec3) norm() mcrlVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcrlVec3{0, 1, 0}
	}
	return mcrlVec3{v.x / l, v.y / l, v.z / l}
}

// mcrlRotY rotates p around pivot by angle (radians) about the Y axis.
func mcrlRotY(p, pivot mcrlVec3, angle float64) mcrlVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	return mcrlVec3{
		x: pivot.x + dx*ca + dz*sa,
		y: p.y,
		z: pivot.z - dx*sa + dz*ca,
	}
}

func mcrlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mcrlRNG struct {
	state uint64
}

func mcrlNewRNG(seed int64) *mcrlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrlRNG{state: s}
}

func (r *mcrlRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrlRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrlRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcrlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrlSubmesh) addVertex(p, n mcrlVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrlSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad appends a CCW quad whose outward normal is (p1-p0) x (p2-p0).
func (m *mcrlSubmesh) addQuad(p0, p1, p2, p3 mcrlVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mcrlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addBoxRotY(cx, cy, cz, sx, sy, sz, mcrlV3(cx, cy, cz), 0)
}

func (m *mcrlSubmesh) addBoxRotY(cx, cy, cz, sx, sy, sz float64, pivot mcrlVec3, angle float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	rot := func(x, y, z float64) mcrlVec3 {
		return mcrlRotY(mcrlV3(x, y, z), pivot, angle)
	}

	// +Z front
	m.addQuad(rot(x0, y0, z1), rot(x1, y0, z1), rot(x1, y1, z1), rot(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(rot(x1, y0, z0), rot(x0, y0, z0), rot(x0, y1, z0), rot(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(rot(x1, y0, z1), rot(x1, y0, z0), rot(x1, y1, z0), rot(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(rot(x0, y0, z0), rot(x0, y0, z1), rot(x0, y1, z1), rot(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(rot(x0, y1, z1), rot(x1, y1, z1), rot(x1, y1, z0), rot(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(rot(x0, y0, z0), rot(x1, y0, z0), rot(x1, y0, z1), rot(x0, y0, z1), 0, 0, sx, sz)
}

func mcrlBasis(dir mcrlVec3) (mcrlVec3, mcrlVec3, mcrlVec3) {
	d := dir.norm()
	up := mcrlV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.95 {
		up = mcrlV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v, d
}

// addBeam creates a closed rectangular beam from p0 to p1 with cross-section w x h.
func (m *mcrlSubmesh) addBeam(p0, p1 mcrlVec3, w, h float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	u, v, _ := mcrlBasis(axis)
	hw, hh := w*0.5, h*0.5

	a0 := p0.add(u.mul(-hw)).add(v.mul(-hh))
	a1 := p0.add(u.mul(hw)).add(v.mul(-hh))
	a2 := p0.add(u.mul(hw)).add(v.mul(hh))
	a3 := p0.add(u.mul(-hw)).add(v.mul(hh))

	b0 := p1.add(u.mul(-hw)).add(v.mul(-hh))
	b1 := p1.add(u.mul(hw)).add(v.mul(-hh))
	b2 := p1.add(u.mul(hw)).add(v.mul(hh))
	b3 := p1.add(u.mul(-hw)).add(v.mul(hh))

	m.addQuad(a0, a1, b1, b0, 0, 0, w, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, h, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, h, length)
	m.addQuad(a0, a3, a2, a1, 0, 0, w, h)
	m.addQuad(b0, b1, b2, b3, 0, 0, w, h)
}

// addCylinder creates a closed cylinder or frustum along p0->p1 with radii r0 and r1.
func (m *mcrlSubmesh) addCylinder(p0, p1 mcrlVec3, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, d := mcrlBasis(axis)
	ring0 := make([]mcrlVec3, segs)
	ring1 := make([]mcrlVec3, segs)
	radDir := make([]mcrlVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := u.mul(ca).add(v.mul(sa))
		radDir[i] = rd
		ring0[i] = p0.add(rd.mul(r0))
		ring1[i] = p1.add(rd.mul(r1))
	}

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := radDir[i].add(d.mul(slope)).norm()
		n1 := radDir[j].add(d.mul(slope)).norm()

		if r0 > 1e-6 && r1 > 1e-6 {
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(ring1[j], n1, u1, length)
			v3 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
			m.addTri(v0, v2, v3)
		} else if r1 <= 1e-6 {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(ring0[i], n0, u0, 0)
			v1 := m.addVertex(ring0[j], n1, u1, 0)
			v2 := m.addVertex(p1, nMid, (u0+u1)*0.5, length)
			m.addTri(v0, v1, v2)
		} else {
			nMid := radDir[i].add(radDir[j]).mul(0.5).add(d.mul(slope)).norm()
			v0 := m.addVertex(p0, nMid, (u0+u1)*0.5, 0)
			v1 := m.addVertex(ring1[j], n1, u1, length)
			v2 := m.addVertex(ring1[i], n0, u0, length)
			m.addTri(v0, v1, v2)
		}
	}

	if r0 > 1e-6 {
		negD := d.mul(-1)
		cIdx := m.addVertex(p0, negD, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring0[i], negD, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[j], capRing[i])
		}
	}

	if r1 > 1e-6 {
		cIdx := m.addVertex(p1, d, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			capRing[i] = m.addVertex(ring1[i], d, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[j])
		}
	}
}

// addTorus adds a torus centered at center with axis normal to the ring plane.
func (m *mcrlSubmesh) addTorus(center, axis mcrlVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 5 {
		minSegs = 5
	}
	u, v, d := mcrlBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		phi := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := u.mul(cp).add(v.mul(sp))
		ringCenter := center.add(rad.mul(majorR))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(minSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			n := rad.mul(ct).add(d.mul(st)).norm()
			p := ringCenter.add(n.mul(minorR))
			grid[i][j] = m.addVertex(p, n, float64(i)/float64(majSegs)*2.0, float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			e := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, e)
		}
	}
}

// addTubePolyline sweeps a circular cross-section along a polyline of 3D points.
func (m *mcrlSubmesh) addTubePolyline(pts []mcrlVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i+1 < len(pts); i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs)
	}
}

// addOvalTank builds a hollow pill/oval trough resting on y=0 with translucent water fill.
func (m *mcrlSubmesh) addOvalRingWall(cx, cz, y0, y1, rx, rz, wallT float64, segs int) {
	if segs < 12 {
		segs = 12
	}
	irx := math.Max(rx-wallT, rx*0.5)
	irz := math.Max(rz-wallT, rz*0.5)

	outB := make([]mcrlVec3, segs)
	outT := make([]mcrlVec3, segs)
	inB := make([]mcrlVec3, segs)
	inT := make([]mcrlVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		outB[i] = mcrlV3(cx+rx*ca, y0, cz+rz*sa)
		outT[i] = mcrlV3(cx+rx*ca, y1, cz+rz*sa)
		inB[i] = mcrlV3(cx+irx*ca, y0, cz+irz*sa)
		inT[i] = mcrlV3(cx+irx*ca, y1, cz+irz*sa)
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outer wall
		m.addQuad(outB[j], outB[i], outT[i], outT[j], u1, 0, u0, y1-y0)
		// Inner wall
		m.addQuad(inB[j], inB[i], inT[i], inT[j], u0, 0, u1, y1-y0)
		// Top rim
		m.addQuad(outT[i], outT[j], inT[j], inT[i], u0, 0, u1, wallT)
		// Bottom rim
		m.addQuad(inB[i], inB[j], outB[j], outB[i], u0, 0, u1, wallT)
	}

	// Solid floor disc at y0 + 0.04
	floorY := y0 + 0.04
	up := mcrlV3(0, 1, 0)
	dn := mcrlV3(0, -1, 0)
	cTop := m.addVertex(mcrlV3(cx, floorY, cz), up, 0.5, 0.5)
	cBot := m.addVertex(mcrlV3(cx, y0, cz), dn, 0.5, 0.5)
	topRing := make([]uint32, segs)
	botRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		topRing[i] = m.addVertex(mcrlV3(cx+irx*ca, floorY, cz+irz*sa), up, 0.5+0.5*ca, 0.5+0.5*sa)
		botRing[i] = m.addVertex(mcrlV3(cx+irx*ca, y0, cz+irz*sa), dn, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		m.addTri(cTop, topRing[j], topRing[i])
		m.addTri(cBot, botRing[i], botRing[j])
	}
}

func (m *mcrlSubmesh) addOvalWaterDisc(cx, cz, y, rx, rz float64, segs int) {
	if segs < 12 {
		segs = 12
	}
	up := mcrlV3(0, 1, 0)
	cIdx := m.addVertex(mcrlV3(cx, y, cz), up, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring[i] = m.addVertex(mcrlV3(cx+rx*ca, y, cz+rz*sa), up, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		m.addTri(cIdx, ring[j], ring[i])
	}
}

type mcrlMeshSet struct {
	timber     *mcrlSubmesh
	wattle     *mcrlSubmesh
	paint      *mcrlSubmesh
	galvanized *mcrlSubmesh
	iron       *mcrlSubmesh
	stone      *mcrlSubmesh
	hay        *mcrlSubmesh
	rope       *mcrlSubmesh
	water      *mcrlSubmesh
	glow       *mcrlSubmesh
}

func mcrlNewMeshSet() *mcrlMeshSet {
	return &mcrlMeshSet{
		timber:     &mcrlSubmesh{},
		wattle:     &mcrlSubmesh{},
		paint:      &mcrlSubmesh{},
		galvanized: &mcrlSubmesh{},
		iron:       &mcrlSubmesh{},
		stone:      &mcrlSubmesh{},
		hay:        &mcrlSubmesh{},
		rope:       &mcrlSubmesh{},
		water:      &mcrlSubmesh{},
		glow:       &mcrlSubmesh{},
	}
}

// mcrlAddHayBale adds a rectangular twine-bound hay bale resting on baseY.
func mcrlAddHayBale(ms *mcrlMeshSet, cx, baseY, cz, bw, bh, bd, yaw float64) {
	pivot := mcrlV3(cx, baseY+bh*0.5, cz)
	ms.hay.addBoxRotY(cx, baseY+bh*0.5, cz, bw, bh, bd, pivot, yaw)
	// Two parallel twine binding bands wrapped around the bale
	bandT := 0.022
	for _, frac := range []float64{-0.26, 0.26} {
		bx := cx + bw*frac
		ms.rope.addBoxRotY(bx, baseY+bh+bandT*0.4, cz, bandT, bandT, bd+bandT, pivot, yaw)
		ms.rope.addBoxRotY(bx, baseY+bh*0.5, cz+bd*0.5+bandT*0.4, bandT, bh, bandT, pivot, yaw)
		ms.rope.addBoxRotY(bx, baseY+bh*0.5, cz-bd*0.5-bandT*0.4, bandT, bh, bandT, pivot, yaw)
	}
}

// mcrlAddHayStack places a grounded pyramid of 3 golden hay bales.
func mcrlAddHayStack(ms *mcrlMeshSet, cx, cz, scale float64, rng *mcrlRNG) {
	bw := 0.92 * scale
	bh := 0.44 * scale
	bd := 0.48 * scale
	yaw0 := rng.rangeF(-0.08, 0.08)
	yaw1 := rng.rangeF(-0.10, 0.10)
	yaw2 := rng.rangeF(-0.18, 0.18)

	mcrlAddHayBale(ms, cx, 0, cz-bd*0.56, bw, bh, bd, yaw0)
	mcrlAddHayBale(ms, cx+rng.rangeF(-0.04, 0.04), 0, cz+bd*0.56, bw, bh, bd, yaw1)
	mcrlAddHayBale(ms, cx+rng.rangeF(-0.05, 0.05), bh, cz+rng.rangeF(-0.04, 0.04), bw*0.98, bh, bd*0.98, yaw2)
}

// mcrlAddHangingLasso builds a coiled braided lasso hanging from a peg at anchor facing +Z or +X.
func mcrlAddHangingLasso(ms *mcrlMeshSet, anchor, faceDir mcrlVec3, pegOut float64) {
	d := faceDir.norm()
	pegEnd := anchor.add(d.mul(pegOut))
	ms.iron.addCylinder(anchor, pegEnd, 0.016, 0.014, 7)

	coilCenter := pegEnd.add(mcrlV3(0, -0.22, 0))
	for i := 0; i < 4; i++ {
		off := d.mul(float64(i-1) * 0.016)
		rMaj := 0.20 + float64(i%2)*0.012
		ms.rope.addTorus(coilCenter.add(off), d, rMaj, 0.013, 18, 6)
	}
	// Trailing honda knot & tail
	tailStart := coilCenter.add(mcrlV3(0.08, -0.18, 0)).add(d.mul(0.02))
	tailEnd := tailStart.add(mcrlV3(0.03, -0.24, 0))
	ms.rope.addCylinder(tailStart, tailEnd, 0.012, 0.010, 6)
}

// mcrlAddWoodenTrough builds a frontier planked wooden water trough with iron hoops and translucent water.
func mcrlAddWoodenTrough(ms *mcrlMeshSet, cx, cz, length, width, height float64) {
	legH := height * 0.28
	basinH := height - legH
	wallT := 0.065

	// Cradle legs resting on y = 0
	for _, sx := range []float64{-length * 0.34, length * 0.34} {
		ms.timber.addBox(cx+sx, legH*0.5, cz, 0.12, legH, width*0.96)
	}
	// Bottom floor planks
	floorY := legH
	ms.timber.addBox(cx, floorY+0.035, cz, length, 0.07, width)

	// Side & end walls
	wallCY := floorY + 0.07 + (basinH-0.07)*0.5
	wallH := basinH - 0.07
	ms.timber.addBox(cx, wallCY, cz+width*0.5-wallT*0.5, length, wallH, wallT)
	ms.timber.addBox(cx, wallCY, cz-width*0.5+wallT*0.5, length, wallH, wallT)
	ms.timber.addBox(cx-length*0.5+wallT*0.5, wallCY, cz, wallT, wallH, width-wallT*2)
	ms.timber.addBox(cx+length*0.5-wallT*0.5, wallCY, cz, wallT, wallH, width-wallT*2)

	// Two forged iron reinforcement straps wrapping the basin
	for _, frac := range []float64{0.30, 0.78} {
		sy := floorY + basinH*frac
		bt := 0.018
		bh := 0.038
		ms.iron.addBox(cx, sy, cz+width*0.5+bt*0.4, length+bt*2, bh, bt)
		ms.iron.addBox(cx, sy, cz-width*0.5-bt*0.4, length+bt*2, bh, bt)
		ms.iron.addBox(cx-length*0.5-bt*0.4, sy, cz, bt, bh, width+bt*2)
		ms.iron.addBox(cx+length*0.5+bt*0.4, sy, cz, bt, bh, width+bt*2)
	}

	// Translucent water fill recessed slightly below the rim
	waterY := floorY + basinH - 0.075
	iw := length - wallT*2 - 0.01
	id := width - wallT*2 - 0.01
	ms.water.addQuad(
		mcrlV3(cx-iw*0.5, waterY, cz+id*0.5),
		mcrlV3(cx+iw*0.5, waterY, cz+id*0.5),
		mcrlV3(cx+iw*0.5, waterY, cz-id*0.5),
		mcrlV3(cx-iw*0.5, waterY, cz-id*0.5),
		0, 0, iw, id,
	)
}

// mcrlBuildWestern builds the Old West split-rail timber horse corral.
func mcrlBuildWestern(ms *mcrlMeshSet, opts mcrlOptions, rng *mcrlRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hx, hz := W*0.5, D*0.5

	gateW := mcrlClamp(W*0.30, 1.3, math.Min(2.8, W*0.65))
	gateX0 := -gateW * 0.5
	gateX1 := gateW * 0.5

	railTiers := 3
	if H >= 1.35 {
		railTiers = 4
	}
	railYs := make([]float64, railTiers)
	for i := 0; i < railTiers; i++ {
		frac := 0.24 + 0.68*float64(i)/float64(railTiers-1)
		railYs[i] = H * frac
	}

	postR := mcrlClamp(H*0.062, 0.07, 0.11)
	railR := postR * 0.56

	addLogPost := func(x, z, h, r float64) {
		rTop := r * rng.rangeF(0.88, 0.96)
		p0 := mcrlV3(x, 0, z)
		p1 := mcrlV3(x, h, z)
		ms.timber.addCylinder(p0, p1, r, rTop, 9)
		// Chamfered weathered cap
		ms.wattle.addCylinder(p1, p1.add(mcrlV3(0, 0.04, 0)), rTop, rTop*0.68, 9)
	}

	addRailRun := func(p0, p1 mcrlVec3, outNormal mcrlVec3) {
		dir := p1.sub(p0)
		span := dir.len()
		if span < 0.2 {
			return
		}
		bays := int(math.Max(1, math.Round(span/2.0)))
		pts := make([]mcrlVec3, bays+1)
		for i := 0; i <= bays; i++ {
			t := float64(i) / float64(bays)
			pts[i] = p0.add(dir.mul(t))
		}
		// Intermediate posts (skip endpoints; caller places corner/gate posts)
		for i := 1; i < bays; i++ {
			addLogPost(pts[i].x, pts[i].z, H*rng.rangeF(1.04, 1.12), postR*0.92)
		}
		// Horizontal split-rail logs per bay
		for i := 0; i < bays; i++ {
			a, b := pts[i], pts[i+1]
			for ti, ry := range railYs {
				side := 1.0
				if (i+ti)%2 == 1 {
					side = -1.0
				}
				off := outNormal.mul(side * postR * 0.42)
				ra := railR * rng.rangeF(0.90, 1.08)
				rb := railR * rng.rangeF(0.90, 1.08)
				segDir := b.sub(a).norm()
				start := mcrlV3(a.x, ry+rng.rangeF(-0.018, 0.018), a.z).add(off).sub(segDir.mul(0.08))
				end := mcrlV3(b.x, ry+rng.rangeF(-0.018, 0.018), b.z).add(off).add(segDir.mul(0.08))
				ms.timber.addCylinder(start, end, ra, rb, 7)
			}
		}
	}

	// Four heavy corner posts
	cornerH := H * 1.14
	addLogPost(-hx, -hz, cornerH, postR*1.12)
	addLogPost(hx, -hz, cornerH, postR*1.12)
	addLogPost(hx, hz, cornerH, postR*1.12)
	addLogPost(-hx, hz, cornerH, postR*1.12)

	// Back, left, and right perimeter runs
	addRailRun(mcrlV3(-hx, 0, -hz), mcrlV3(hx, 0, -hz), mcrlV3(0, 0, -1))
	addRailRun(mcrlV3(-hx, 0, -hz), mcrlV3(-hx, 0, hz), mcrlV3(-1, 0, 0))
	addRailRun(mcrlV3(hx, 0, -hz), mcrlV3(hx, 0, hz), mcrlV3(1, 0, 0))

	// Front fence flanks left and right of gate opening
	addRailRun(mcrlV3(-hx, 0, hz), mcrlV3(gateX0, 0, hz), mcrlV3(0, 0, 1))
	addRailRun(mcrlV3(gateX1, 0, hz), mcrlV3(hx, 0, hz), mcrlV3(0, 0, 1))

	// Heavy overhead ranch portal gate posts & crossbeam header
	archH := math.Max(H*1.68, 2.35)
	gatePostR := postR * 1.25
	ms.timber.addCylinder(mcrlV3(gateX0, 0, hz), mcrlV3(gateX0, archH, hz), gatePostR, gatePostR*0.94, 10)
	ms.timber.addCylinder(mcrlV3(gateX1, 0, hz), mcrlV3(gateX1, archH, hz), gatePostR, gatePostR*0.94, 10)
	// Overhead header log extending past both posts
	ms.timber.addCylinder(mcrlV3(gateX0-0.38, archH-0.06, hz), mcrlV3(gateX1+0.38, archH-0.06, hz), gatePostR*0.86, gatePostR*0.86, 10)
	// Diagonal knee braces under the arch header
	braceDrop := math.Min(0.55, gateW*0.24)
	ms.timber.addBeam(mcrlV3(gateX0, archH-braceDrop, hz), mcrlV3(gateX0+braceDrop, archH-0.08, hz), 0.11, 0.11)
	ms.timber.addBeam(mcrlV3(gateX1, archH-braceDrop, hz), mcrlV3(gateX1-braceDrop, archH-0.08, hz), 0.11, 0.11)
	// Hanging wooden ranch sign board under header
	signW := gateW * 0.56
	signH := 0.24
	signY := archH - 0.34
	ms.wattle.addBox(0, signY, hz, signW, signH, 0.055)
	for _, sx := range []float64{-signW * 0.36, signW * 0.36} {
		ms.iron.addCylinder(mcrlV3(sx, signY+signH*0.5, hz), mcrlV3(sx, archH-0.06, hz), 0.012, 0.012, 6)
	}

	// Swinging braced timber entry gate (hinged at gateX0, swings outward toward +Z)
	pivot := mcrlV3(gateX0+gatePostR*0.75, 0, hz)
	swingAngle := -opts.Open * (100.0 * math.Pi / 180.0)
	gx0 := pivot.x + 0.05
	gx1 := gateX1 - gatePostR - 0.06
	if gx1 > gx0+0.25 {
		stileW := 0.09
		stileD := 0.08
		gateBot := H * 0.12
		gateTop := H * 0.96

		// Left and right vertical stiles
		ms.timber.addBoxRotY(gx0+stileW*0.5, (gateBot+gateTop)*0.5, hz, stileW, gateTop-gateBot, stileD, pivot, swingAngle)
		ms.timber.addBoxRotY(gx1-stileW*0.5, (gateBot+gateTop)*0.5, hz, stileW, gateTop-gateBot, stileD, pivot, swingAngle)

		// Horizontal gate rails
		for _, ry := range railYs {
			ms.timber.addBoxRotY((gx0+gx1)*0.5, ry, hz, gx1-gx0, 0.085, 0.055, pivot, swingAngle)
		}

		// Diagonal timber brace from bottom-hinge to top-latch
		diagA := mcrlRotY(mcrlV3(gx0+stileW*0.5, railYs[0], hz+0.03), pivot, swingAngle)
		diagB := mcrlRotY(mcrlV3(gx1-stileW*0.5, railYs[len(railYs)-1], hz+0.03), pivot, swingAngle)
		ms.timber.addBeam(diagA, diagB, 0.075, 0.045)

		// Forged iron strap hinges at bottom & top rail
		hingeYs := []float64{railYs[0], railYs[len(railYs)-1]}
		for _, hy := range hingeYs {
			// Collar around hinge post
			ms.iron.addCylinder(mcrlV3(gateX0, hy-0.03, hz), mcrlV3(gateX0, hy+0.03, hz), gatePostR+0.015, gatePostR+0.015, 10)
			// Pintle pin
			ms.iron.addCylinder(mcrlV3(pivot.x, hy-0.05, hz), mcrlV3(pivot.x, hy+0.05, hz), 0.018, 0.018, 7)
			// Strap across gate stile & rail
			strapLen := math.Min(0.45, (gx1-gx0)*0.30)
			ms.iron.addBoxRotY(gx0+strapLen*0.5, hy, hz+0.036, strapLen, 0.045, 0.014, pivot, swingAngle)
			ms.iron.addBoxRotY(gx0+strapLen*0.5, hy, hz-0.036, strapLen, 0.045, 0.014, pivot, swingAngle)
		}

		// Sliding iron latch bar on latch stile + striker loop on right gate post
		latchY := H * 0.62
		ms.iron.addBoxRotY(gx1-0.08, latchY, hz+0.045, 0.24, 0.032, 0.022, pivot, swingAngle)
		ms.iron.addBox(gateX1-gatePostR-0.01, latchY, hz+0.035, 0.08, 0.09, 0.04)
	}

	// Exterior hitching rail on the front-left side if room permits
	if hx+gateX0 > 1.8 {
		hitchX0 := -hx + 0.45
		hitchX1 := math.Min(gateX0-0.55, hitchX0+1.5)
		hitchZ := hz + 0.65
		hitchH := math.Min(H*0.68, 1.02)
		ms.timber.addCylinder(mcrlV3(hitchX0, 0, hitchZ), mcrlV3(hitchX0, hitchH, hitchZ), 0.065, 0.06, 8)
		ms.timber.addCylinder(mcrlV3(hitchX1, 0, hitchZ), mcrlV3(hitchX1, hitchH, hitchZ), 0.065, 0.06, 8)
		ms.timber.addCylinder(mcrlV3(hitchX0-0.12, hitchH-0.05, hitchZ), mcrlV3(hitchX1+0.12, hitchH-0.05, hitchZ), 0.048, 0.048, 8)
		ms.iron.addTorus(mcrlV3((hitchX0+hitchX1)*0.5, hitchH-0.11, hitchZ+0.05), mcrlV3(0, 0, 1), 0.045, 0.009, 12, 6)
	}

	// Interior wooden water trough along back-left wall
	troughL := mcrlClamp(W*0.26, 1.1, 2.2)
	troughW := mcrlClamp(D*0.14, 0.55, 0.85)
	troughH := mcrlClamp(H*0.44, 0.55, 0.72)
	tx := -hx + 0.45 + troughL*0.5
	tz := -hz + 0.35 + troughW*0.5
	mcrlAddWoodenTrough(ms, tx, tz, troughL, troughW, troughH)

	// Stacked golden hay bales in back-right corner
	hayScale := mcrlClamp(math.Min(W, D)/6.0, 0.65, 1.15)
	mcrlAddHayStack(ms, hx-0.95*hayScale, -hz+0.88*hayScale, hayScale, rng)

	// Hanging braided lasso rope on right gate post
	mcrlAddHangingLasso(ms, mcrlV3(gateX1, H*0.86, hz+gatePostR*0.85), mcrlV3(0, 0, 1), 0.14)
}

// mcrlBuildRodeo builds the steel-pipe rodeo arena holding pen & bucking-chute gate assembly.
func mcrlBuildRodeo(ms *mcrlMeshSet, opts mcrlOptions, rng *mcrlRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hx, hz := W*0.5, D*0.5

	gateW := mcrlClamp(W*0.32, 1.35, math.Min(3.0, W*0.65))
	gateX0 := -gateW * 0.5
	gateX1 := gateW * 0.5

	pipeR := mcrlClamp(H*0.036, 0.038, 0.062)
	railR := pipeR * 0.62
	railCount := 5
	if H >= 1.75 {
		railCount = 6
	}
	railYs := make([]float64, railCount)
	for i := 0; i < railCount; i++ {
		railYs[i] = H * (0.16 + 0.80*float64(i)/float64(railCount-1))
	}

	addSteelPost := func(x, z, h, r float64) {
		// Bolted square steel baseplate at y = 0
		ms.galvanized.addBox(x, 0.018, z, r*4.0, 0.036, r*4.0)
		// Main painted red tubular post
		ms.paint.addCylinder(mcrlV3(x, 0.036, z), mcrlV3(x, h, z), r, r, 10)
		// Domed galvanized pipe cap
		ms.galvanized.addCylinder(mcrlV3(x, h, z), mcrlV3(x, h+0.035, z), r*1.06, r*0.5, 10)
	}

	addPipeRun := func(p0, p1 mcrlVec3) {
		dir := p1.sub(p0)
		span := dir.len()
		if span < 0.2 {
			return
		}
		bays := int(math.Max(1, math.Round(span/2.2)))
		for i := 1; i < bays; i++ {
			t := float64(i) / float64(bays)
			pt := p0.add(dir.mul(t))
			addSteelPost(pt.x, pt.z, H*1.04, pipeR*0.92)
		}
		// Horizontal rails: top & bottom painted red, middle galvanized/red alternating for authentic rodeo look
		for ti, ry := range railYs {
			a := mcrlV3(p0.x, ry, p0.z)
			b := mcrlV3(p1.x, ry, p1.z)
			if ti == 0 || ti == railCount-1 || ti%2 == 0 {
				ms.paint.addCylinder(a, b, railR, railR, 8)
			} else {
				ms.galvanized.addCylinder(a, b, railR*0.92, railR*0.92, 8)
			}
		}
		// Mid-bay vertical galvanized stiffener bars
		for i := 0; i < bays; i++ {
			t := (float64(i) + 0.5) / float64(bays)
			pt := p0.add(dir.mul(t))
			ms.galvanized.addCylinder(mcrlV3(pt.x, railYs[0], pt.z), mcrlV3(pt.x, railYs[railCount-1], pt.z), railR*0.62, railR*0.62, 6)
		}
	}

	// Corner steel posts
	addSteelPost(-hx, -hz, H*1.06, pipeR*1.12)
	addSteelPost(hx, -hz, H*1.06, pipeR*1.12)
	addSteelPost(hx, hz, H*1.06, pipeR*1.12)
	addSteelPost(-hx, hz, H*1.06, pipeR*1.12)

	// Perimeter runs
	addPipeRun(mcrlV3(-hx, 0, -hz), mcrlV3(hx, 0, -hz))
	addPipeRun(mcrlV3(-hx, 0, -hz), mcrlV3(-hx, 0, hz))
	addPipeRun(mcrlV3(hx, 0, -hz), mcrlV3(hx, 0, hz))
	addPipeRun(mcrlV3(-hx, 0, hz), mcrlV3(gateX0, 0, hz))
	addPipeRun(mcrlV3(gateX1, 0, hz), mcrlV3(hx, 0, hz))

	// Heavy overhead chute-gate portal frame
	portalH := math.Max(H*1.65, 2.35)
	gpR := pipeR * 1.25
	addSteelPost(gateX0, hz, portalH, gpR)
	addSteelPost(gateX1, hz, portalH, gpR)
	ms.paint.addCylinder(mcrlV3(gateX0, portalH-0.06, hz), mcrlV3(gateX1, portalH-0.06, hz), gpR*0.92, gpR*0.92, 10)
	ms.galvanized.addCylinder(mcrlV3(gateX0, portalH-0.28, hz), mcrlV3(gateX1, portalH-0.28, hz), gpR*0.62, gpR*0.62, 8)
	// Portal gusset struts
	gus := math.Min(0.45, gateW*0.22)
	ms.galvanized.addCylinder(mcrlV3(gateX0, portalH-0.28-gus*0.7, hz), mcrlV3(gateX0+gus, portalH-0.06, hz), railR*0.75, railR*0.75, 6)
	ms.galvanized.addCylinder(mcrlV3(gateX1, portalH-0.28-gus*0.7, hz), mcrlV3(gateX1-gus, portalH-0.06, hz), railR*0.75, railR*0.75, 6)

	// Swinging tubular steel bucking-chute gate (hinged at gateX0, swings outward toward +Z)
	pivot := mcrlV3(gateX0+gpR+0.02, 0, hz)
	swingAngle := -opts.Open * (100.0 * math.Pi / 180.0)
	gx0 := pivot.x + 0.04
	gx1 := gateX1 - gpR - 0.06
	if gx1 > gx0+0.3 {
		gBot := railYs[0]
		gTop := railYs[railCount-1]
		// Outer tubular gate stiles
		pL0 := mcrlRotY(mcrlV3(gx0, gBot, hz), pivot, swingAngle)
		pL1 := mcrlRotY(mcrlV3(gx0, gTop, hz), pivot, swingAngle)
		pR0 := mcrlRotY(mcrlV3(gx1, gBot, hz), pivot, swingAngle)
		pR1 := mcrlRotY(mcrlV3(gx1, gTop, hz), pivot, swingAngle)
		ms.paint.addCylinder(pL0, pL1, railR*1.15, railR*1.15, 8)
		ms.paint.addCylinder(pR0, pR1, railR*1.15, railR*1.15, 8)

		// Horizontal tubular gate rails
		for ti, ry := range railYs {
			a := mcrlRotY(mcrlV3(gx0, ry, hz), pivot, swingAngle)
			b := mcrlRotY(mcrlV3(gx1, ry, hz), pivot, swingAngle)
			if ti == 0 || ti == railCount-1 {
				ms.paint.addCylinder(a, b, railR*1.1, railR*1.1, 8)
			} else {
				ms.galvanized.addCylinder(a, b, railR*0.9, railR*0.9, 8)
			}
		}

		// Lower-half vertical steel livestock-guard pickets
		pickets := int(math.Max(3, math.Round((gx1-gx0)/0.28)))
		midY := railYs[railCount/2]
		for i := 1; i < pickets; i++ {
			px := gx0 + (gx1-gx0)*float64(i)/float64(pickets)
			a := mcrlRotY(mcrlV3(px, gBot, hz), pivot, swingAngle)
			b := mcrlRotY(mcrlV3(px, midY, hz), pivot, swingAngle)
			ms.galvanized.addCylinder(a, b, railR*0.52, railR*0.52, 6)
		}

		// Heavy barrel hinges & lever latch assembly
		for _, hy := range []float64{railYs[0] + 0.08, railYs[railCount-1] - 0.08} {
			ms.iron.addCylinder(mcrlV3(pivot.x, hy-0.06, hz), mcrlV3(pivot.x, hy+0.06, hz), 0.028, 0.028, 8)
			ms.iron.addBox(gateX0+gpR*0.5, hy, hz, gpR+0.04, 0.05, 0.05)
		}
		// Quick-release chute lever latch handle
		latchY := H * 0.72
		hBase := mcrlRotY(mcrlV3(gx1-0.08, latchY, hz+0.05), pivot, swingAngle)
		hTip := mcrlRotY(mcrlV3(gx1-0.08, latchY+0.34, hz+0.12), pivot, swingAngle)
		ms.iron.addCylinder(hBase, hTip, 0.016, 0.016, 7)
		ms.paint.addCylinder(hTip.sub(mcrlV3(0, 0.08, 0)), hTip, 0.022, 0.022, 7)
		// Striker bracket on right portal post
		ms.iron.addBox(gateX1-gpR-0.01, latchY, hz+0.02, 0.07, 0.14, 0.07)
	}

	// Elevated timber announcer/handler catwalk platform along the right (+X) exterior flank
	catW := mcrlClamp(W*0.14, 0.75, 1.05)
	catL := D * 0.68
	catY := H * 0.56
	catCX := hx + catW*0.5 + pipeR
	catCZ := 0.0
	// Steel support legs grounded at y = 0
	legXs := []float64{hx + pipeR + 0.08, hx + catW + pipeR - 0.08}
	legZs := []float64{-catL * 0.45, 0, catL * 0.45}
	for _, lz := range legZs {
		for _, lx := range legXs {
			ms.galvanized.addCylinder(mcrlV3(lx, 0, lz), mcrlV3(lx, catY, lz), 0.032, 0.032, 8)
		}
		// Cross-bearer beam under deck
		ms.galvanized.addBeam(mcrlV3(hx+pipeR, catY-0.04, lz), mcrlV3(hx+catW+pipeR, catY-0.04, lz), 0.055, 0.065)
	}
	// Longitudinal stringers
	for _, lx := range legXs {
		ms.galvanized.addBeam(mcrlV3(lx, catY-0.04, -catL*0.5), mcrlV3(lx, catY-0.04, catL*0.5), 0.05, 0.06)
	}
	// Timber catwalk deck planks
	plankCount := 4
	plankW := (catW - 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := hx + pipeR + 0.04 + plankW*(float64(i)+0.5)
		ms.timber.addBox(px, catY+0.025, catCZ, plankW-0.02, 0.045, catL)
	}
	// Outer steel safety handrail along catwalk edge
	railX := hx + catW + pipeR - 0.04
	guardH := catY + 0.92
	for _, lz := range legZs {
		ms.paint.addCylinder(mcrlV3(railX, catY, lz), mcrlV3(railX, guardH, lz), 0.024, 0.024, 7)
	}
	ms.paint.addCylinder(mcrlV3(railX, guardH, -catL*0.5), mcrlV3(railX, guardH, catL*0.5), 0.024, 0.024, 7)
	ms.galvanized.addCylinder(mcrlV3(railX, catY+0.48, -catL*0.5), mcrlV3(railX, catY+0.48, catL*0.5), 0.018, 0.018, 7)
	// Access ladder at back end (-catL*0.5) of catwalk
	ladZ := -catL*0.5 - 0.03
	ladX0 := catCX - 0.20
	ladX1 := catCX + 0.20
	ms.galvanized.addCylinder(mcrlV3(ladX0, 0, ladZ), mcrlV3(ladX0, catY+0.15, ladZ), 0.02, 0.02, 6)
	ms.galvanized.addCylinder(mcrlV3(ladX1, 0, ladZ), mcrlV3(ladX1, catY+0.15, ladZ), 0.02, 0.02, 6)
	rungs := int(math.Max(2, math.Round(catY/0.28)))
	for r := 1; r <= rungs; r++ {
		ry := catY * float64(r) / float64(rungs+1)
		ms.galvanized.addCylinder(mcrlV3(ladX0, ry, ladZ), mcrlV3(ladX1, ry, ladZ), 0.014, 0.014, 6)
	}

	// Galvanized oval stock water tank in back-left corner
	tankRX := mcrlClamp(W*0.12, 0.55, 1.05)
	tankRZ := mcrlClamp(D*0.09, 0.38, 0.62)
	tankH := mcrlClamp(H*0.40, 0.52, 0.68)
	tankCX := -hx + tankRX + 0.35
	tankCZ := -hz + tankRZ + 0.32
	ms.galvanized.addOvalRingWall(tankCX, tankCZ, 0, tankH, tankRX, tankRZ, 0.04, 20)
	// Rolled top rim accent & water surface
	ms.iron.addOvalRingWall(tankCX, tankCZ, tankH-0.03, tankH+0.01, tankRX+0.015, tankRZ+0.015, 0.055, 20)
	ms.water.addOvalWaterDisc(tankCX, tankCZ, tankH-0.08, tankRX-0.045, tankRZ-0.045, 20)

	// Hay bales near back-right interior & hanging lariat on catwalk rail
	hayScale := mcrlClamp(math.Min(W, D)/6.5, 0.65, 1.1)
	mcrlAddHayStack(ms, hx-0.95*hayScale, -hz+0.88*hayScale, hayScale, rng)
	mcrlAddHangingLasso(ms, mcrlV3(railX+0.02, guardH-0.18, catL*0.25), mcrlV3(1, 0, 0), 0.12)
}

// mcrlBuildMedieval builds the rustic village wattle-and-post sheep/livestock paddock pen.
func mcrlBuildMedieval(ms *mcrlMeshSet, opts mcrlOptions, rng *mcrlRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	hx, hz := W*0.5, D*0.5

	gateW := mcrlClamp(W*0.28, 1.2, math.Min(2.4, W*0.62))
	gateX0 := -gateW * 0.5
	gateX1 := gateW * 0.5

	postR := mcrlClamp(H*0.052, 0.055, 0.095)

	addStakePost := func(x, z, h, r float64) {
		rTop := r * rng.rangeF(0.76, 0.84)
		p0 := mcrlV3(x, 0, z)
		p1 := mcrlV3(x, h, z)
		ms.timber.addCylinder(p0, p1, r, rTop, 8)
		// Hewn tapered stake point
		ms.timber.addCylinder(p1, p1.add(mcrlV3(0, 0.08, 0)), rTop, rTop*0.28, 8)
	}

	// addWattleRun constructs woven willow hurdle panels along p0 -> p1.
	addWattleRun := func(p0, p1 mcrlVec3, outNormal mcrlVec3) {
		dir := p1.sub(p0)
		span := dir.len()
		if span < 0.25 {
			return
		}
		unitDir := dir.norm()
		bays := int(math.Max(1, math.Round(span/1.65)))
		pts := make([]mcrlVec3, bays+1)
		for i := 0; i <= bays; i++ {
			pts[i] = p0.add(dir.mul(float64(i) / float64(bays)))
		}
		for i := 1; i < bays; i++ {
			addStakePost(pts[i].x, pts[i].z, H*rng.rangeF(1.02, 1.10), postR*0.92)
		}

		// Woven horizontal willow rods across each hurdle panel
		rodRows := int(mcrlClamp(math.Round(H/0.14), 5, 11))
		for bi := 0; bi < bays; bi++ {
			a, b := pts[bi], pts[bi+1]
			bayLen := b.sub(a).len()
			stakes := int(math.Max(3, math.Round(bayLen/0.32)))

			// Internal vertical hazel stakes for the hurdle weave
			for si := 1; si < stakes; si++ {
				t := float64(si) / float64(stakes)
				sp := a.add(b.sub(a).mul(t))
				ms.timber.addCylinder(mcrlV3(sp.x, 0, sp.z), mcrlV3(sp.x, H*0.97, sp.z), 0.022, 0.018, 6)
			}

			// Interlaced undulating willow weave rows
			weaveAmp := 0.028
			for ri := 0; ri < rodRows; ri++ {
				ry := 0.08 + (H*0.86-0.08)*float64(ri)/float64(rodRows-1)
				phase := 1.0
				if ri%2 == 1 {
					phase = -1.0
				}
				poly := make([]mcrlVec3, stakes+1)
				for si := 0; si <= stakes; si++ {
					t := float64(si) / float64(stakes)
					sp := a.add(b.sub(a).mul(t))
					sign := phase
					if si%2 == 1 {
						sign = -phase
					}
					if si == 0 || si == stakes {
						sign = 0
					}
					poly[si] = mcrlV3(sp.x, ry+rng.rangeF(-0.006, 0.006), sp.z).add(outNormal.mul(sign * weaveAmp))
				}
				ms.wattle.addTubePolyline(poly, 0.020, 6)
			}

			// Thicker braided top rail cap binding the hurdle
			topA := mcrlV3(a.x, H*0.92, a.z).sub(unitDir.mul(0.03))
			topB := mcrlV3(b.x, H*0.92, b.z).add(unitDir.mul(0.03))
			ms.wattle.addCylinder(topA, topB, 0.034, 0.034, 7)
		}
	}

	// Corner posts
	addStakePost(-hx, -hz, H*1.12, postR*1.15)
	addStakePost(hx, -hz, H*1.12, postR*1.15)
	addStakePost(hx, hz, H*1.12, postR*1.15)
	addStakePost(-hx, hz, H*1.12, postR*1.15)

	// Perimeter woven hurdle runs
	addWattleRun(mcrlV3(-hx, 0, -hz), mcrlV3(hx, 0, -hz), mcrlV3(0, 0, -1))
	addWattleRun(mcrlV3(-hx, 0, -hz), mcrlV3(-hx, 0, hz), mcrlV3(-1, 0, 0))
	addWattleRun(mcrlV3(hx, 0, -hz), mcrlV3(hx, 0, hz), mcrlV3(1, 0, 0))
	addWattleRun(mcrlV3(-hx, 0, hz), mcrlV3(gateX0, 0, hz), mcrlV3(0, 0, 1))
	addWattleRun(mcrlV3(gateX1, 0, hz), mcrlV3(hx, 0, hz), mcrlV3(0, 0, 1))

	// Heavy timber gate posts
	gpR := postR * 1.25
	addStakePost(gateX0, hz, H*1.20, gpR)
	addStakePost(gateX1, hz, H*1.20, gpR)

	// Swinging rustic timber paddock gate with vertical pales & forged iron strap hinges
	pivot := mcrlV3(gateX0+gpR*0.8, 0, hz)
	swingAngle := -opts.Open * (100.0 * math.Pi / 180.0)
	gx0 := pivot.x + 0.04
	gx1 := gateX1 - gpR - 0.05
	if gx1 > gx0+0.25 {
		gBot := H * 0.12
		gTop := H * 0.94
		ms.timber.addBoxRotY(gx0+0.04, (gBot+gTop)*0.5, hz, 0.08, gTop-gBot, 0.075, pivot, swingAngle)
		ms.timber.addBoxRotY(gx1-0.04, (gBot+gTop)*0.5, hz, 0.08, gTop-gBot, 0.075, pivot, swingAngle)
		// Top, mid, bottom rails
		for _, frac := range []float64{0.20, 0.56, 0.88} {
			ms.timber.addBoxRotY((gx0+gx1)*0.5, H*frac, hz, gx1-gx0, 0.08, 0.05, pivot, swingAngle)
		}
		// Diagonal brace
		da := mcrlRotY(mcrlV3(gx0+0.05, H*0.20, hz+0.025), pivot, swingAngle)
		db := mcrlRotY(mcrlV3(gx1-0.05, H*0.88, hz+0.025), pivot, swingAngle)
		ms.timber.addBeam(da, db, 0.065, 0.04)
		// Vertical rough wooden pale slats
		slats := int(math.Max(4, math.Round((gx1-gx0)/0.20)))
		for i := 1; i < slats; i++ {
			sx := gx0 + (gx1-gx0)*float64(i)/float64(slats)
			ms.wattle.addBoxRotY(sx, (gBot+gTop)*0.5, hz-0.02, 0.075, (gTop-gBot)*0.96, 0.028, pivot, swingAngle)
		}
		// Forged iron strap hinges & latch hook
		for _, hy := range []float64{H * 0.22, H * 0.86} {
			ms.iron.addCylinder(mcrlV3(pivot.x, hy-0.045, hz), mcrlV3(pivot.x, hy+0.045, hz), 0.018, 0.018, 7)
			strapLen := math.Min(0.44, (gx1-gx0)*0.34)
			ms.iron.addBoxRotY(gx0+strapLen*0.5, hy, hz+0.032, strapLen, 0.042, 0.014, pivot, swingAngle)
		}
		// Wooden latch bar + iron catch
		ms.iron.addBoxRotY(gx1-0.06, H*0.60, hz+0.04, 0.20, 0.03, 0.02, pivot, swingAngle)
		ms.iron.addBox(gateX1-gpR, H*0.60, hz+0.03, 0.07, 0.08, 0.04)
	}

	// Carved stone water trough in back-left interior
	stL := mcrlClamp(W*0.24, 1.0, 1.9)
	stW := mcrlClamp(D*0.14, 0.52, 0.80)
	stH := mcrlClamp(H*0.42, 0.50, 0.68)
	stWall := 0.11
	stX := -hx + 0.42 + stL*0.5
	stZ := -hz + 0.38 + stW*0.5
	// Stone base plinth at y = 0
	ms.stone.addBox(stX, 0.09, stZ, stL+0.08, 0.18, stW+0.08)
	// Basin walls
	wallH := stH - 0.18
	wallCY := 0.18 + wallH*0.5
	ms.stone.addBox(stX, wallCY, stZ+stW*0.5-stWall*0.5, stL, wallH, stWall)
	ms.stone.addBox(stX, wallCY, stZ-stW*0.5+stWall*0.5, stL, wallH, stWall)
	ms.stone.addBox(stX-stL*0.5+stWall*0.5, wallCY, stZ, stWall, wallH, stW-stWall*2)
	ms.stone.addBox(stX+stL*0.5-stWall*0.5, wallCY, stZ, stWall, wallH, stW-stWall*2)
	// Translucent water fill
	iw := stL - stWall*2 - 0.01
	id := stW - stWall*2 - 0.01
	wy := stH - 0.07
	ms.water.addQuad(
		mcrlV3(stX-iw*0.5, wy, stZ+id*0.5),
		mcrlV3(stX+iw*0.5, wy, stZ+id*0.5),
		mcrlV3(stX+iw*0.5, wy, stZ-id*0.5),
		mcrlV3(stX-iw*0.5, wy, stZ-id*0.5),
		0, 0, iw, id,
	)

	// V-shaped slatted wooden hay feeder rack (crib) along back-right wall
	rackL := mcrlClamp(W*0.24, 1.0, 1.8)
	rackH := mcrlClamp(H*0.72, 0.85, 1.15)
	rackX := hx - 0.45 - rackL*0.5
	rackZ := -hz + 0.68
	// Timber skid runners grounded at y = 0 with crossed X-frame legs at both ends
	for _, dx := range []float64{-rackL * 0.44, rackL * 0.44} {
		ms.timber.addBox(rackX+dx, 0.035, rackZ, 0.09, 0.07, 0.82)
		ms.timber.addBeam(mcrlV3(rackX+dx, 0.06, rackZ-0.34), mcrlV3(rackX+dx, rackH, rackZ+0.34), 0.07, 0.07)
		ms.timber.addBeam(mcrlV3(rackX+dx, 0.06, rackZ+0.34), mcrlV3(rackX+dx, rackH, rackZ-0.34), 0.07, 0.07)
	}
	// Top & bottom crib rails + slatted V-bars
	ms.timber.addBeam(mcrlV3(rackX-rackL*0.48, rackH, rackZ+0.34), mcrlV3(rackX+rackL*0.48, rackH, rackZ+0.34), 0.06, 0.06)
	ms.timber.addBeam(mcrlV3(rackX-rackL*0.48, rackH, rackZ-0.34), mcrlV3(rackX+rackL*0.48, rackH, rackZ-0.34), 0.06, 0.06)
	ms.timber.addBox(rackX, rackH*0.44, rackZ, rackL*0.92, 0.06, 0.26)
	bars := 7
	for i := 0; i < bars; i++ {
		bx := rackX - rackL*0.40 + rackL*0.80*float64(i)/float64(bars-1)
		ms.wattle.addCylinder(mcrlV3(bx, rackH*0.46, rackZ+0.06), mcrlV3(bx, rackH, rackZ+0.32), 0.018, 0.018, 6)
		ms.wattle.addCylinder(mcrlV3(bx, rackH*0.46, rackZ-0.06), mcrlV3(bx, rackH, rackZ-0.32), 0.018, 0.018, 6)
	}
	// Golden hay mound tucked inside the crib + 2 ground bales nearby
	ms.hay.addBox(rackX, rackH*0.66, rackZ, rackL*0.82, rackH*0.34, 0.42)
	mcrlAddHayBale(ms, rackX-rackL*0.18, 0, rackZ+0.82, 0.82, 0.40, 0.44, rng.rangeF(-0.12, 0.12))

	// Wooden lantern post beside the right gate post with hanging iron lantern & warm emissive glow
	lpX := gateX1 + 0.48
	if lpX > hx-0.25 {
		lpX = gateX1 + 0.25
	}
	lpZ := hz + 0.22
	lpH := math.Max(H*1.62, 2.25)
	ms.timber.addCylinder(mcrlV3(lpX, 0, lpZ), mcrlV3(lpX, lpH, lpZ), 0.075, 0.062, 8)
	// Cantilevered bracket arm pointing toward gate (+Z/-X)
	armEnd := mcrlV3(lpX-0.42, lpH-0.12, lpZ+0.12)
	ms.timber.addBeam(mcrlV3(lpX, lpH-0.12, lpZ), armEnd, 0.06, 0.06)
	ms.timber.addBeam(mcrlV3(lpX, lpH-0.44, lpZ), mcrlV3(lpX-0.24, lpH-0.12, lpZ+0.07), 0.045, 0.045)
	// Iron hanging chain & lantern cage
	lanTop := armEnd.add(mcrlV3(0, -0.18, 0))
	ms.iron.addCylinder(armEnd, lanTop, 0.010, 0.010, 6)
	// Lantern cap & base
	ms.iron.addCylinder(lanTop, lanTop.add(mcrlV3(0, -0.07, 0)), 0.04, 0.12, 8)
	lanBot := lanTop.add(mcrlV3(0, -0.32, 0))
	ms.iron.addCylinder(lanBot, lanBot.add(mcrlV3(0, -0.04, 0)), 0.10, 0.07, 8)
	// 4 iron corner mullions
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + math.Pi*0.5*float64(i)
		ox := 0.088 * math.Cos(ang)
		oz := 0.088 * math.Sin(ang)
		ms.iron.addCylinder(lanTop.add(mcrlV3(ox, -0.07, oz)), lanBot.add(mcrlV3(ox, 0, oz)), 0.010, 0.010, 5)
	}
	// Warm glowing amber lantern glass core
	ms.glow.addCylinder(lanBot.add(mcrlV3(0, 0.01, 0)), lanTop.add(mcrlV3(0, -0.08, 0)), 0.072, 0.076, 8)
}

func mcrlBuildScene(opts mcrlOptions) (*scenemodel.Built, mcrlReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrlDefaultStyle
	}
	if !mcrlValidStyle(style) {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: unknown style %q", opts.Style)
	}
	if !mcrlIsFinite(opts.Width) || opts.Width <= 0 || opts.Width > mcrlMaxDim {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: width must be in (0, %v], got %v", mcrlMaxDim, opts.Width)
	}
	if !mcrlIsFinite(opts.Depth) || opts.Depth <= 0 || opts.Depth > mcrlMaxDim {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: depth must be in (0, %v], got %v", mcrlMaxDim, opts.Depth)
	}
	if !mcrlIsFinite(opts.Height) || opts.Height <= 0 || opts.Height > mcrlMaxDim {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: height must be in (0, %v], got %v", mcrlMaxDim, opts.Height)
	}
	if !mcrlIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: open must be in [0, 1], got %v", opts.Open)
	}

	ms := mcrlNewMeshSet()
	rng := mcrlNewRNG(opts.Seed)

	switch style {
	case "western":
		mcrlBuildWestern(ms, opts, rng)
	case "rodeo":
		mcrlBuildRodeo(ms, opts, rng)
	case "medieval":
		mcrlBuildMedieval(ms, opts, rng)
	}

	// Style-tuned timber color (sun-bleached ranch wood vs weathered deck vs dark oak)
	timberColor := math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.15, W: 1}
	switch style {
	case "rodeo":
		timberColor = math3d.Vec4{X: 0.38, Y: 0.28, Z: 0.18, W: 1}
	case "medieval":
		timberColor = math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.11, W: 1}
	}

	matDefs := []struct {
		sub *mcrlSubmesh
		mat scenemodel.Material
	}{
		{
			sub: ms.timber,
			mat: scenemodel.Material{
				Name:      "corral_timber",
				BaseColor: timberColor,
				Metallic:  0.02,
				Roughness: 0.84,
			},
		},
		{
			sub: ms.wattle,
			mat: scenemodel.Material{
				Name:      "corral_wattle",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.20, Z: 0.12, W: 1},
				Metallic:  0.0,
				Roughness: 0.88,
			},
		},
		{
			sub: ms.paint,
			mat: scenemodel.Material{
				Name:      "corral_paint",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.07, Z: 0.06, W: 1},
				Metallic:  0.52,
				Roughness: 0.42,
			},
		},
		{
			sub: ms.galvanized,
			mat: scenemodel.Material{
				Name:      "corral_galvanized",
				BaseColor: math3d.Vec4{X: 0.60, Y: 0.63, Z: 0.65, W: 1},
				Metallic:  0.86,
				Roughness: 0.34,
			},
		},
		{
			sub: ms.iron,
			mat: scenemodel.Material{
				Name:      "corral_iron",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1},
				Metallic:  0.88,
				Roughness: 0.46,
			},
		},
		{
			sub: ms.stone,
			mat: scenemodel.Material{
				Name:      "corral_stone",
				BaseColor: math3d.Vec4{X: 0.40, Y: 0.39, Z: 0.36, W: 1},
				Metallic:  0.02,
				Roughness: 0.86,
			},
		},
		{
			sub: ms.hay,
			mat: scenemodel.Material{
				Name:      "corral_hay",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.50, Z: 0.16, W: 1},
				Metallic:  0.0,
				Roughness: 0.92,
			},
		},
		{
			sub: ms.rope,
			mat: scenemodel.Material{
				Name:      "corral_rope",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.41, Z: 0.24, W: 1},
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
		{
			sub: ms.water,
			mat: scenemodel.Material{
				Name:      "corral_water",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.34, Z: 0.42, W: 0.78},
				Metallic:  0.05,
				Roughness: 0.08,
			},
		},
		{
			sub: ms.glow,
			mat: scenemodel.Material{
				Name:      "corral_glow",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.72, Z: 0.28, W: 1},
				Emissive:  math3d.Vec3{X: 1.85, Y: 1.25, Z: 0.38},
				Metallic:  0.02,
				Roughness: 0.16,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("corral")
	if err := root.AddChild(node); err != nil {
		return nil, mcrlReport{}, fmt.Errorf("gen mesh corral: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"corral": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "corral",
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

	rep := mcrlReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcrlCleanVec3(bMin),
		BoundsMax: mcrlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrlWriteGLB(outPath string, opts mcrlOptions) (mcrlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrlReport{}, errors.New("gen mesh corral: output path is required")
	}
	built, rep, err := mcrlBuildScene(opts)
	if err != nil {
		return mcrlReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrlReport{}, fmt.Errorf("gen mesh corral: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrlReport{}, fmt.Errorf("gen mesh corral: mkdir: %w", err)
	}
	if err := mcrlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrlReport{}, fmt.Errorf("gen mesh corral: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mcrlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrlCleanZero(v[0]), mcrlCleanZero(v[1]), mcrlCleanZero(v[2])}
}

func mcrlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcorral-*.tmp")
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
