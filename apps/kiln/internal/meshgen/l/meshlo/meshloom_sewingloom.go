package meshlo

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
	mslmDefaultStyle = "quilt"
	mslmDefaultTilt  = 0.35
	mslmDefaultSeed  = int64(1)
)

// mslmCommand builds the quilt-frame, silk and tapestry-pictorial styles of kiln gen mesh loom, the models kiln gen mesh sewingloom made before it was merged into loom.
var mslmCommand = &clikit.Command{
	Name:   "meshloom",
	Define: mslmDefine,
}

type mslmOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Tilt   float64
	Seed   int64
}

type mslmReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Tilt      float64    `json:"tilt"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslmResult struct {
	clikit.Result
	mslmReport
}

func mslmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		tilt    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mslmDefaultStyle, "loom or frame `style`: quilt, silk, or tapestry")
	fs.Float64Var(&width, "width", 0, "overall frame `width` in meters (0 uses style default: 1.40 quilt, 1.15 silk, 1.38 tapestry)")
	fs.Float64Var(&depth, "depth", 0, "overall frame `depth` in meters (0 uses style default: 0.82 quilt, 1.45 silk, 0.78 tapestry)")
	fs.Float64Var(&height, "height", 0, "overall frame `height` in meters (0 uses style default: 1.08 quilt, 1.22 silk, 1.95 tapestry)")
	fs.BoolVar(&props, "props", true, "include craft accessories (spools, pincushion, shears, shuttles, seat cushion, or bobbin rack)")
	fs.Float64Var(&tilt, "tilt", mslmDefaultTilt, "frame tilt or warp-angle `factor` in [0, 1]")
	fs.Int64Var(&seed, "seed", mslmDefaultSeed, "deterministic PRNG `seed` for textile pattern and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh loom takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh loom needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mslmValidStyle(style) {
			return clikit.Usagef("-style must be quilt, silk, or tapestry, got %q", style)
		}

		if !mslmIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mslmIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mslmIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mslmIsFinite(tilt) || tilt < 0 || tilt > 1 {
			return clikit.Usagef("-tilt must be finite and in [0, 1], got %v", tilt)
		}

		opts := mslmOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Tilt:   tilt,
			Seed:   seed,
		}

		rep, err := mslmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshloom"},
			mslmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, props=%t, tilt=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Props, rep.Tilt, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mslmValidStyle(s string) bool {
	switch s {
	case "quilt", "silk", "tapestry":
		return true
	default:
		return false
	}
}

func mslmDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "silk":
		return 1.15, 1.45, 1.22
	case "tapestry":
		return 1.38, 0.78, 1.95
	default:
		return 1.40, 0.82, 1.08
	}
}

// mslmVec3 is a 64-bit 3D vector for procedural geometry construction.
type mslmVec3 struct {
	x, y, z float64
}

func mslmV3(x, y, z float64) mslmVec3 {
	return mslmVec3{x: x, y: y, z: z}
}

func (v mslmVec3) add(o mslmVec3) mslmVec3 {
	return mslmVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mslmVec3) sub(o mslmVec3) mslmVec3 {
	return mslmVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mslmVec3) mul(s float64) mslmVec3 {
	return mslmVec3{v.x * s, v.y * s, v.z * s}
}

func (v mslmVec3) dot(o mslmVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mslmVec3) cross(o mslmVec3) mslmVec3 {
	return mslmVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mslmVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mslmVec3) norm() mslmVec3 {
	l := v.len()
	if l < 1e-12 {
		return mslmVec3{0, 1, 0}
	}
	return mslmVec3{v.x / l, v.y / l, v.z / l}
}

func mslmLerpV3(a, b mslmVec3, t float64) mslmVec3 {
	return mslmVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

// mslmBasis constructs a right-handed orthonormal basis (u, v, d) for axis dir.
func mslmBasis(dir mslmVec3) (mslmVec3, mslmVec3, mslmVec3) {
	d := dir.norm()
	up := mslmV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.95 {
		up = mslmV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v, d
}

// mslmRNG is a deterministic SplitMix64 PRNG.
type mslmRNG struct {
	state uint64
}

func mslmNewRNG(seed int64) *mslmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mslmRNG{state: s}
}

func (r *mslmRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mslmRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mslmRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mslmRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// mslmSubmesh collects vertices and triangles for a single PBR material.
type mslmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mslmSubmesh) addVertex(p, n mslmVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mslmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad appends a CCW quad whose outward normal is (p1-p0) x (p2-p0).
func (m *mslmSubmesh) addQuad(p0, p1, p2, p3 mslmVec3, u0, v0, u1, v1 float64) {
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

func (m *mslmSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mslmV3(x0, y0, z1), mslmV3(x1, y0, z1), mslmV3(x1, y1, z1), mslmV3(x0, y1, z1), 0, 0, sx, sy)
	m.addQuad(mslmV3(x1, y0, z0), mslmV3(x0, y0, z0), mslmV3(x0, y1, z0), mslmV3(x1, y1, z0), 0, 0, sx, sy)
	m.addQuad(mslmV3(x1, y0, z1), mslmV3(x1, y0, z0), mslmV3(x1, y1, z0), mslmV3(x1, y1, z1), 0, 0, sz, sy)
	m.addQuad(mslmV3(x0, y0, z0), mslmV3(x0, y0, z1), mslmV3(x0, y1, z1), mslmV3(x0, y1, z0), 0, 0, sz, sy)
	m.addQuad(mslmV3(x0, y1, z1), mslmV3(x1, y1, z1), mslmV3(x1, y1, z0), mslmV3(x0, y1, z0), 0, 0, sx, sz)
	m.addQuad(mslmV3(x0, y0, z0), mslmV3(x1, y0, z0), mslmV3(x1, y0, z1), mslmV3(x0, y0, z1), 0, 0, sx, sz)
}

// addOrientedBox adds a closed box centered at center with orthonormal axes (ax, ay, az) and dimensions (sx, sy, sz).
func (m *mslmSubmesh) addOrientedBox(center, ax, ay, az mslmVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	u := ax.norm()
	v := ay.norm()
	w := az.norm()
	if u.cross(v).dot(w) < 0 {
		w = w.mul(-1)
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(px, py, pz float64) mslmVec3 {
		return center.add(u.mul(px)).add(v.mul(py)).add(w.mul(pz))
	}

	// +W front
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx, sy)
	// -W back
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx, sy)
	// +U right
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz, sy)
	// -U left
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz, sy)
	// +V top
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx, sz)
	// -V bottom
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx, sz)
}

// addTaperedBeam creates a closed 4-sided beam from p0 (w0 x h0) to p1 (w1 x h1).
func (m *mslmSubmesh) addTaperedBeam(p0, p1 mslmVec3, w0, h0, w1, h1 float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 {
		return
	}
	u, v, _ := mslmBasis(axis)
	hw0, hh0 := w0*0.5, h0*0.5
	hw1, hh1 := w1*0.5, h1*0.5

	a0 := p0.add(u.mul(-hw0)).add(v.mul(-hh0))
	a1 := p0.add(u.mul(hw0)).add(v.mul(-hh0))
	a2 := p0.add(u.mul(hw0)).add(v.mul(hh0))
	a3 := p0.add(u.mul(-hw0)).add(v.mul(hh0))

	b0 := p1.add(u.mul(-hw1)).add(v.mul(-hh1))
	b1 := p1.add(u.mul(hw1)).add(v.mul(-hh1))
	b2 := p1.add(u.mul(hw1)).add(v.mul(hh1))
	b3 := p1.add(u.mul(-hw1)).add(v.mul(hh1))

	m.addQuad(a0, a1, b1, b0, 0, 0, w0, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, h0, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w0, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, h0, length)
	m.addQuad(a0, a3, a2, a1, 0, 0, w0, h0)
	m.addQuad(b0, b1, b2, b3, 0, 0, w1, h1)
}

func (m *mslmSubmesh) addBeam(p0, p1 mslmVec3, w, h float64) {
	m.addTaperedBeam(p0, p1, w, h, w, h)
}

// addCylinder creates a closed cylinder or frustum along p0->p1.
func (m *mslmSubmesh) addCylinder(p0, p1 mslmVec3, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	u, v, d := mslmBasis(axis)
	ring0 := make([]mslmVec3, segs)
	ring1 := make([]mslmVec3, segs)
	radDir := make([]mslmVec3, segs)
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

// mslmLatheRing specifies an axial offset and radius for a turned lathe profile.
type mslmLatheRing struct {
	t float64
	r float64
}

// addLathe builds a turned spindle/post along base->base+axis*t using a sequence of (t, radius) rings.
func (m *mslmSubmesh) addLathe(base, axis mslmVec3, rings []mslmLatheRing, segs int) {
	if len(rings) < 2 {
		return
	}
	d := axis.norm()
	for i := 0; i < len(rings)-1; i++ {
		p0 := base.add(d.mul(rings[i].t))
		p1 := base.add(d.mul(rings[i+1].t))
		m.addCylinder(p0, p1, rings[i].r, rings[i+1].r, segs)
	}
}

// addEllipsoid builds a UV-mapped ellipsoid centered at center with semi-axes (rx, ry, rz).
func (m *mslmSubmesh) addEllipsoid(center mslmVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		vFrac := float64(i) / float64(latSegs)
		phi := math.Pi * vFrac
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			uFrac := float64(j) / float64(lonSegs)
			theta := 2.0 * math.Pi * uFrac
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			px := center.x + rx*sinP*cosT
			py := center.y + ry*cosP
			pz := center.z + rz*sinP*sinT
			nx := (sinP * cosT) / rx
			ny := cosP / ry
			nz := (sinP * sinT) / rz
			row[j] = m.addVertex(mslmV3(px, py, pz), mslmV3(nx, ny, nz), uFrac, vFrac)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < latSegs-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// addRatchetGear builds a toothed brass ratchet wheel along axis centered at center.
func (m *mslmSubmesh) addRatchetGear(center, axis mslmVec3, innerR, outerR, thickness float64, teeth int) {
	if teeth < 6 {
		teeth = 6
	}
	u, v, d := mslmBasis(axis)
	half := thickness * 0.5
	p0 := center.add(d.mul(-half))
	p1 := center.add(d.mul(half))
	m.addCylinder(p0, p1, innerR, innerR, teeth*2)

	toothW := 2.0 * math.Pi * innerR / float64(teeth) * 0.42
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		rad := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
		tan := u.mul(-math.Sin(ang)).add(v.mul(math.Cos(ang)))
		tBase := center.add(rad.mul(innerR * 0.92))
		tTip := center.add(rad.mul(outerR)).add(tan.mul(toothW * 0.35))
		m.addTaperedBeam(tBase, tTip, toothW, thickness*0.88, toothW*0.35, thickness*0.82)
	}
}

// addArchTube sweeps a tubular arch through a sequence of centerline points.
func (m *mslmSubmesh) addArchTube(pts []mslmVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], radius, radius, segs)
	}
}

// addClothSlab adds a slightly sagged thick cloth sheet between two parallel edge bars.
func (m *mslmSubmesh) addClothSlab(p00, p10, p11, p01, sagDir mslmVec3, sagAmount, thickness float64, segU, segV int) {
	if segU < 1 {
		segU = 1
	}
	if segV < 1 {
		segV = 1
	}
	nSag := sagDir.norm()
	halfT := thickness * 0.5
	eval := func(u, v float64) mslmVec3 {
		a := mslmLerpV3(p00, p10, u)
		b := mslmLerpV3(p01, p11, u)
		p := mslmLerpV3(a, b, v)
		sag := math.Sin(math.Pi*u) * math.Sin(math.Pi*v) * sagAmount
		return p.add(nSag.mul(sag))
	}

	// Build thick quads per cell so both sides render cleanly with outward normals.
	for iv := 0; iv < segV; iv++ {
		v0 := float64(iv) / float64(segV)
		v1 := float64(iv+1) / float64(segV)
		for iu := 0; iu < segU; iu++ {
			u0 := float64(iu) / float64(segU)
			u1 := float64(iu+1) / float64(segU)

			c00 := eval(u0, v0)
			c10 := eval(u1, v0)
			c11 := eval(u1, v1)
			c01 := eval(u0, v1)

			n := c10.sub(c00).cross(c11.sub(c00)).norm()
			off := n.mul(halfT)

			t00, t10, t11, t01 := c00.add(off), c10.add(off), c11.add(off), c01.add(off)
			b00, b10, b11, b01 := c00.sub(off), c10.sub(off), c11.sub(off), c01.sub(off)

			// Top surface
			m.addQuad(t00, t10, t11, t01, u0, v0, u1, v1)
			// Bottom surface
			m.addQuad(b01, b11, b10, b00, u0, v0, u1, v1)

			// Perimeter edge caps
			if iv == 0 {
				m.addQuad(b00, b10, t10, t00, u0, 0, u1, 1)
			}
			if iv == segV-1 {
				m.addQuad(b11, b01, t01, t11, u0, 0, u1, 1)
			}
			if iu == 0 {
				m.addQuad(b01, b00, t00, t01, v0, 0, v1, 1)
			}
			if iu == segU-1 {
				m.addQuad(b10, b11, t11, t10, v0, 0, v1, 1)
			}
		}
	}
}

// mslmParts holds all material-grouped submeshes for a loom/frame.
type mslmParts struct {
	woodPrimary  *mslmSubmesh
	woodAccent   *mslmSubmesh
	bamboo       *mslmSubmesh
	brass        *mslmSubmesh
	steel        *mslmSubmesh
	clothPrimary *mslmSubmesh
	clothIndigo  *mslmSubmesh
	clothGold    *mslmSubmesh
	clothCrimson *mslmSubmesh
	stone        *mslmSubmesh
	cord         *mslmSubmesh
}

func mslmNewParts() *mslmParts {
	return &mslmParts{
		woodPrimary:  &mslmSubmesh{},
		woodAccent:   &mslmSubmesh{},
		bamboo:       &mslmSubmesh{},
		brass:        &mslmSubmesh{},
		steel:        &mslmSubmesh{},
		clothPrimary: &mslmSubmesh{},
		clothIndigo:  &mslmSubmesh{},
		clothGold:    &mslmSubmesh{},
		clothCrimson: &mslmSubmesh{},
		stone:        &mslmSubmesh{},
		cord:         &mslmSubmesh{},
	}
}

func (p *mslmParts) all() []*mslmSubmesh {
	return []*mslmSubmesh{
		p.woodPrimary, p.woodAccent, p.bamboo, p.brass, p.steel,
		p.clothPrimary, p.clothIndigo, p.clothGold, p.clothCrimson,
		p.stone, p.cord,
	}
}

func (p *mslmParts) clothBucket(idx int) *mslmSubmesh {
	switch ((idx % 4) + 4) % 4 {
	case 0:
		return p.clothPrimary
	case 1:
		return p.clothIndigo
	case 2:
		return p.clothCrimson
	default:
		return p.clothGold
	}
}

// mslmAddSpool adds a turned wooden thread spool with wound yarn cylinder at basePos.
func mslmAddSpool(wood, yarn *mslmSubmesh, basePos mslmVec3, radius, height float64) {
	flangeH := height * 0.14
	coreR := radius * 0.78
	// Bottom flange
	wood.addCylinder(basePos, basePos.add(mslmV3(0, flangeH, 0)), radius, radius*0.92, 12)
	// Top flange
	wood.addCylinder(basePos.add(mslmV3(0, height-flangeH, 0)), basePos.add(mslmV3(0, height, 0)), radius*0.92, radius, 12)
	// Center wooden core protruding slightly
	wood.addCylinder(basePos, basePos.add(mslmV3(0, height*1.04, 0)), radius*0.28, radius*0.28, 10)
	// Wound thread body
	yarn.addCylinder(basePos.add(mslmV3(0, flangeH*0.95, 0)), basePos.add(mslmV3(0, height-flangeH*0.95, 0)), coreR, coreR, 12)
}

// mslmAddShuttle adds a pointed boat-shaped weaving shuttle with an internal silk bobbin.
func mslmAddShuttle(wood, yarn *mslmSubmesh, center, dir, up mslmVec3, length, width, height float64) {
	fwd := dir.norm()
	u := up.norm()
	side := u.cross(fwd).norm()
	u = fwd.cross(side).norm()

	halfL := length * 0.5
	// Pointed ends (tapered beams)
	pBackTip := center.add(fwd.mul(-halfL))
	pBackShoulder := center.add(fwd.mul(-halfL * 0.55))
	pFrontShoulder := center.add(fwd.mul(halfL * 0.55))
	pFrontTip := center.add(fwd.mul(halfL))

	wood.addTaperedBeam(pBackTip, pBackShoulder, width*0.18, height*0.55, width, height)
	wood.addTaperedBeam(pFrontShoulder, pFrontTip, width, height, width*0.18, height*0.55)

	// Hollowed center rails (left & right walls + bottom floor)
	wallW := width * 0.22
	midLen := halfL * 1.1
	wood.addOrientedBox(center.add(side.mul(width*0.39)), side, u, fwd, wallW, height, midLen)
	wood.addOrientedBox(center.add(side.mul(-width*0.39)), side, u, fwd, wallW, height, midLen)
	wood.addOrientedBox(center.add(u.mul(-height*0.36)), side, u, fwd, width, height*0.28, midLen)

	// Wound silk quill inside the shuttle cavity
	quillA := center.add(fwd.mul(-halfL * 0.36))
	quillB := center.add(fwd.mul(halfL * 0.36))
	yarn.addCylinder(quillA, quillB, height*0.36, height*0.36, 10)
}

// mslmBuildQuilt constructs Style 1: Victorian Tailor's Tilting Floor Quilting & Embroidery Frame.
func mslmBuildQuilt(parts *mslmParts, opts mslmOptions, rng *mslmRNG) {
	halfSpan := 0.56
	postY := 0.84

	// Left and right turned trestle bases
	for _, sign := range []float64{-1, 1} {
		x := sign * halfSpan

		// Arched trestle foot bar resting on y = 0
		parts.woodPrimary.addBox(x, 0.032, 0, 0.072, 0.064, 0.66)
		// Carved scrolled toe pads at front and back
		for _, zs := range []float64{-1, 1} {
			parts.woodPrimary.addBox(x, 0.022, zs*0.34, 0.088, 0.044, 0.085)
			parts.woodAccent.addCylinder(mslmV3(x, 0.044, zs*0.34), mslmV3(x, 0.068, zs*0.34), 0.032, 0.022, 10)
		}

		// Turned Victorian baluster upright post
		lathe := []mslmLatheRing{
			{t: 0.05, r: 0.038},
			{t: 0.14, r: 0.034},
			{t: 0.19, r: 0.044},
			{t: 0.25, r: 0.026},
			{t: 0.42, r: 0.038},
			{t: 0.55, r: 0.024},
			{t: 0.64, r: 0.036},
			{t: 0.70, r: 0.028},
			{t: 0.80, r: 0.032},
		}
		parts.woodPrimary.addLathe(mslmV3(x, 0.0, 0), mslmV3(0, 1, 0), lathe, 12)

		// Upper yoke head housing the frame tilt pivot
		parts.woodPrimary.addBox(x, postY, 0, 0.076, 0.095, 0.095)
		// Decorative finial cap above pivot
		parts.woodAccent.addEllipsoid(mslmV3(x, postY+0.068, 0), 0.024, 0.028, 0.024, 6, 10)

		// Diagonal knee braces from upright to trestle foot
		for _, zs := range []float64{-1, 1} {
			parts.woodPrimary.addBeam(mslmV3(x, 0.26, zs*0.02), mslmV3(x, 0.055, zs*0.24), 0.034, 0.034)
		}

		// Brass pivot trunnion bolt and tension wing-nut
		parts.brass.addCylinder(mslmV3(x-sign*0.04, postY, 0), mslmV3(x+sign*0.065, postY, 0), 0.014, 0.014, 10)
		parts.brass.addBox(x+sign*0.062, postY, 0, 0.018, 0.058, 0.016)
	}

	// Lower stretcher rail and turned decorative spindle bar between trestles
	parts.woodPrimary.addBox(0, 0.19, 0, halfSpan*2.0+0.12, 0.056, 0.044)
	// Mortise wedge pins on outside of stretcher
	for _, sign := range []float64{-1, 1} {
		parts.woodAccent.addBox(sign*(halfSpan+0.055), 0.19, 0, 0.018, 0.078, 0.022)
	}
	parts.woodAccent.addCylinder(mslmV3(-halfSpan, 0.28, 0), mslmV3(halfSpan, 0.28, 0), 0.014, 0.014, 10)

	// Tilted quilting frame coordinate system pivoted at y = postY
	theta := 0.14 + opts.Tilt*0.56 // ~8 deg to 40 deg
	ax := mslmV3(1, 0, 0)
	ay := mslmV3(0, math.Cos(theta), -math.Sin(theta))
	az := mslmV3(0, math.Sin(theta), math.Cos(theta))
	pivot := mslmV3(0, postY+0.02, 0)

	framePt := func(lx, ly, lz float64) mslmVec3 {
		return pivot.add(ax.mul(lx)).add(ay.mul(ly)).add(az.mul(lz))
	}

	rollerZ := 0.27
	sideX := halfSpan - 0.055

	// Twin hardwood side cheeks
	for _, sign := range []float64{-1, 1} {
		c := framePt(sign*sideX, 0, 0)
		parts.woodPrimary.addOrientedBox(c, ax, ay, az, 0.042, 0.058, rollerZ*2.38)
	}

	// Twin cylindrical roller beams (front + back) with wrapped cloth layers and brass ratchet gears
	for _, zs := range []float64{-1, 1} {
		zLoc := zs * rollerZ
		pL := framePt(-sideX-0.065, 0, zLoc)
		pR := framePt(sideX+0.065, 0, zLoc)
		parts.woodAccent.addCylinder(pL, pR, 0.022, 0.022, 12)

		// Rolled backing cloth wrapped around each roller
		cL := framePt(-sideX+0.04, 0, zLoc)
		cR := framePt(sideX-0.04, 0, zLoc)
		parts.clothPrimary.addCylinder(cL, cR, 0.036, 0.036, 14)

		// Brass ratchet wheel on right end + wooden hand crank knob
		gearCenter := framePt(sideX+0.036, 0, zLoc)
		parts.brass.addRatchetGear(gearCenter, ax, 0.038, 0.052, 0.014, 12)
		// Brass pawl arm mounted on side cheek
		pawlBase := framePt(sideX+0.036, 0.032, zLoc-zs*0.065)
		pawlTip := framePt(sideX+0.036, 0.046, zLoc-zs*0.008)
		parts.brass.addBeam(pawlBase, pawlTip, 0.012, 0.010)
		// Wooden crank handle peg
		parts.woodPrimary.addCylinder(framePt(sideX+0.065, 0, zLoc), framePt(sideX+0.115, 0, zLoc), 0.013, 0.016, 10)
		// Left end brass cap
		parts.brass.addCylinder(framePt(-sideX-0.072, 0, zLoc), framePt(-sideX-0.055, 0, zLoc), 0.025, 0.025, 10)
	}

	// Stretched quilt backing sheet between front and back rollers
	clothHalfX := sideX - 0.045
	clothHalfZ := rollerZ - 0.01
	p00 := framePt(-clothHalfX, 0.026, -clothHalfZ)
	p10 := framePt(clothHalfX, 0.026, -clothHalfZ)
	p11 := framePt(clothHalfX, 0.026, clothHalfZ)
	p01 := framePt(-clothHalfX, 0.026, clothHalfZ)
	parts.clothPrimary.addClothSlab(p00, p10, p11, p01, ay.mul(-1), 0.014, 0.010, 6, 4)

	// Patterned Victorian patchwork squares on top of the stretched quilt
	cols, rows := 6, 4
	tileW := (clothHalfX * 1.92) / float64(cols)
	tileD := (clothHalfZ * 1.90) / float64(rows)
	patternOffset := rng.intn(4)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			u := (float64(c) + 0.5) / float64(cols)
			v := (float64(r) + 0.5) / float64(rows)
			lx := -clothHalfX*0.96 + (float64(c)+0.5)*tileW
			lz := -clothHalfZ*0.95 + (float64(r)+0.5)*tileD
			sag := math.Sin(math.Pi*u) * math.Sin(math.Pi*v) * 0.014
			center := framePt(lx, 0.032-sag, lz)

			colorIdx := (r*3 + c + patternOffset) % 4
			if (r+c)%2 == 0 {
				colorIdx = (colorIdx + 1) % 4
			}
			bucket := parts.clothBucket(colorIdx)
			bucket.addOrientedBox(center, ax, ay, az, tileW*0.88, 0.008, tileD*0.88)
		}
	}

	// Decorative gold embroidery border trim strips along left and right edges
	for _, sign := range []float64{-1, 1} {
		trimC := framePt(sign*(clothHalfX-0.012), 0.032, 0)
		parts.clothGold.addOrientedBox(trimC, ax, ay, az, 0.016, 0.009, clothHalfZ*1.94)
	}

	if !opts.Props {
		return
	}

	// Cantilevered hardwood side tailor's tray on right trestle
	trayX := halfSpan + 0.155
	trayY := 0.62
	trayW, trayD := 0.25, 0.34
	parts.woodAccent.addBox(trayX, trayY, 0, trayW, 0.018, trayD)
	// Raised tray lip rails
	parts.woodPrimary.addBox(trayX, trayY+0.018, trayD*0.5-0.009, trayW, 0.024, 0.018)
	parts.woodPrimary.addBox(trayX, trayY+0.018, -trayD*0.5+0.009, trayW, 0.024, 0.018)
	parts.woodPrimary.addBox(trayX+trayW*0.5-0.009, trayY+0.018, 0, 0.018, 0.024, trayD)
	parts.woodPrimary.addBox(trayX-trayW*0.5+0.009, trayY+0.018, 0, 0.018, 0.024, trayD)
	// Brass support bracket under tray
	parts.brass.addBeam(mslmV3(halfSpan+0.025, trayY-0.14, 0), mslmV3(trayX+0.06, trayY-0.009, 0), 0.016, 0.016)

	surfaceY := trayY + 0.009

	// Wooden thread spools with colorful wound yarn on the back half of the tray
	spoolOffsets := [][2]float64{
		{-0.065, -0.105},
		{0.005, -0.115},
		{0.070, -0.095},
		{-0.045, -0.042},
	}
	for i, off := range spoolOffsets {
		jx := rng.rangeF(-0.006, 0.006)
		jz := rng.rangeF(-0.006, 0.006)
		spPos := mslmV3(trayX+off[0]+jx, surfaceY, off[1]+jz)
		mslmAddSpool(parts.woodAccent, parts.clothBucket(i+1), spPos, 0.021, 0.052+float64(i%2)*0.012)
	}

	// Domed velvet pincushion in a turned wooden dish with steel pins & brass pinheads
	pinC := mslmV3(trayX+0.055, surfaceY, 0.025)
	parts.woodPrimary.addCylinder(pinC, pinC.add(mslmV3(0, 0.016, 0)), 0.036, 0.044, 12)
	parts.clothCrimson.addEllipsoid(pinC.add(mslmV3(0, 0.026, 0)), 0.040, 0.026, 0.040, 6, 12)
	for i := 0; i < 6; i++ {
		ang := float64(i)*1.05 + rng.rangeF(-0.15, 0.15)
		dir := mslmV3(math.Cos(ang)*0.45, 0.88, math.Sin(ang)*0.45).norm()
		pStart := pinC.add(mslmV3(0, 0.034, 0)).add(dir.mul(0.012))
		pEnd := pStart.add(dir.mul(0.034))
		parts.steel.addCylinder(pStart, pEnd, 0.0016, 0.0012, 6)
		parts.brass.addEllipsoid(pEnd, 0.0042, 0.0042, 0.0042, 4, 6)
	}

	// Tailor's shears resting diagonally on the front of the tray
	shPivot := mslmV3(trayX-0.015, surfaceY+0.008, 0.105)
	shY := mslmV3(0, 1, 0)
	for _, bs := range []float64{-1, 1} {
		ang := 0.25 + bs*0.14
		bladeDir := mslmV3(math.Cos(ang), 0, math.Sin(ang)).norm()
		// Tapered steel blade
		parts.steel.addTaperedBeam(
			shPivot.add(bladeDir.mul(-0.025)),
			shPivot.add(bladeDir.mul(0.105)),
			0.012, 0.0045, 0.0025, 0.0025,
		)
		// Handle shank
		hEnd := shPivot.add(bladeDir.mul(-0.088))
		parts.steel.addBeam(shPivot.add(bladeDir.mul(-0.02)), hEnd, 0.007, 0.005)
		// Finger loop ring built as 6-segment polygon ring
		loopCenter := hEnd.add(mslmV3(0, 0, bs*0.014))
		loopR := 0.016
		var prev mslmVec3
		for k := 0; k <= 6; k++ {
			a := 2.0 * math.Pi * float64(k) / 6.0
			pt := loopCenter.add(mslmV3(math.Cos(a)*loopR, 0, math.Sin(a)*loopR))
			if k > 0 {
				parts.brass.addCylinder(prev, pt, 0.0032, 0.0032, 6)
			}
			prev = pt
		}
	}
	// Brass pivot screw on shears
	parts.brass.addCylinder(shPivot.add(shY.mul(-0.005)), shPivot.add(shY.mul(0.006)), 0.005, 0.005, 8)
}

// mslmBuildSilk constructs Style 2: Traditional Japanese Low Timber Kimono Silk-Weaving Frame (Takahata).
func mslmBuildSilk(parts *mslmParts, opts mslmOptions, rng *mslmRNG) {
	halfW := 0.45
	sillLen := 1.38

	// Left and right low timber floor sill beams (y = 0..0.062)
	for _, sign := range []float64{-1, 1} {
		x := sign * halfW
		parts.woodPrimary.addBox(x, 0.031, 0, 0.068, 0.062, sillLen)
		// Stepped mortise end caps
		parts.woodAccent.addBox(x, 0.036, -sillLen*0.5-0.015, 0.074, 0.052, 0.032)
		parts.woodAccent.addBox(x, 0.036, sillLen*0.5+0.015, 0.074, 0.052, 0.032)
	}
	// Transverse floor tie beams
	for _, z := range []float64{-0.56, -0.05, 0.36} {
		parts.woodPrimary.addBox(0, 0.026, z, halfW*2.0-0.04, 0.046, 0.054)
	}

	// Front weaver's breast-beam uprights (z = +0.34)
	frontZ := 0.34
	rearZ := -0.52
	for _, sign := range []float64{-1, 1} {
		x := sign * halfW
		// Front upright post
		parts.woodPrimary.addBox(x, 0.30, frontZ, 0.062, 0.56, 0.062)
		// Tall rear warp-beam upright post
		parts.woodPrimary.addBox(x, 0.55, rearZ, 0.068, 1.06, 0.068)
		// Lacquered timber capital block atop rear post
		parts.woodAccent.addBox(x, 1.08, rearZ, 0.082, 0.042, 0.088)
		// Angled upper side rail connecting front post to rear post
		parts.woodPrimary.addBeam(mslmV3(x, 0.54, frontZ), mslmV3(x, 0.80, rearZ), 0.048, 0.054)
		// Mid horizontal side rail
		parts.woodPrimary.addBeam(mslmV3(x, 0.34, frontZ), mslmV3(x, 0.42, rearZ), 0.038, 0.042)
		// Rear diagonal stay brace
		parts.woodPrimary.addBeam(mslmV3(x, 0.055, -0.66), mslmV3(x, 0.52, rearZ), 0.038, 0.038)
	}

	// Top mortised crossbeam spanning the rear uprights
	parts.woodPrimary.addBox(0, 1.04, rearZ, halfW*2.0+0.18, 0.058, 0.062)

	// Floor foot treadles (2 wooden pedals pivoted near z = -0.25 extending toward weaver)
	for i, tx := range []float64{-0.11, 0.11} {
		pedalLift := 0.02 + float64(i)*0.035*opts.Tilt
		parts.woodAccent.addBeam(mslmV3(tx, 0.045, -0.32), mslmV3(tx, 0.075+pedalLift, 0.24), 0.068, 0.024)
		// Hemp cord tying treadle up to heddle shaft
		parts.cord.addCylinder(mslmV3(tx, 0.075+pedalLift, -0.02+float64(i)*0.08), mslmV3(tx, 0.52, -0.08+float64(i)*0.07), 0.005, 0.005, 6)
	}

	// Rear warp beam (y = 0.76, z = -0.52) with thick wound crimson silk bolt
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.06, 0.76, rearZ), mslmV3(halfW+0.06, 0.76, rearZ), 0.032, 0.032, 14)
	parts.clothPrimary.addCylinder(mslmV3(-halfW+0.08, 0.76, rearZ), mslmV3(halfW-0.08, 0.76, rearZ), 0.082, 0.082, 18)
	// Gold brocade end bands on the wound silk bolt
	for _, sign := range []float64{-1, 1} {
		x0 := sign * (halfW - 0.085)
		x1 := sign * (halfW - 0.115)
		parts.clothGold.addCylinder(mslmV3(x0, 0.76, rearZ), mslmV3(x1, 0.76, rearZ), 0.085, 0.085, 18)
	}
	// Lacquered ratchet wheel on rear warp beam
	parts.brass.addRatchetGear(mslmV3(halfW+0.042, 0.76, rearZ), mslmV3(1, 0, 0), 0.048, 0.064, 0.016, 12)

	// Front breast beam (y = 0.55) and lower cloth take-up roller (y = 0.42) with wound finished kimono bolt
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.04, 0.55, frontZ), mslmV3(halfW+0.04, 0.55, frontZ), 0.026, 0.026, 12)
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.05, 0.42, frontZ-0.02), mslmV3(halfW+0.05, 0.42, frontZ-0.02), 0.024, 0.024, 12)
	parts.clothCrimson.addCylinder(mslmV3(-halfW+0.08, 0.42, frontZ-0.02), mslmV3(halfW-0.08, 0.42, frontZ-0.02), 0.058, 0.058, 16)

	// Stretched crimson silk warp & woven kimono cloth sheet from rear warp beam to front breast beam
	clothHalfX := halfW - 0.09
	pRearL := mslmV3(-clothHalfX, 0.76, rearZ+0.04)
	pRearR := mslmV3(clothHalfX, 0.76, rearZ+0.04)
	pMidL := mslmV3(-clothHalfX, 0.65, 0.02)
	pMidR := mslmV3(clothHalfX, 0.65, 0.02)
	pFrontL := mslmV3(-clothHalfX, 0.57, frontZ-0.02)
	pFrontR := mslmV3(clothHalfX, 0.57, frontZ-0.02)

	// Unwoven rear warp threads (spaced fine crimson silk strands)
	warpCount := 18
	for i := 0; i < warpCount; i++ {
		t := float64(i) / float64(warpCount-1)
		a := mslmLerpV3(pRearL, pRearR, t)
		b := mslmLerpV3(pMidL, pMidR, t)
		// Alternate upper and lower shed slight split
		shedOff := 0.018
		if i%2 == 1 {
			shedOff = -0.018
		}
		mid := mslmLerpV3(a, b, 0.55).add(mslmV3(0, shedOff, 0))
		parts.clothPrimary.addCylinder(a, mid, 0.0038, 0.0038, 5)
		parts.clothPrimary.addCylinder(mid, b, 0.0038, 0.0038, 5)
	}

	// Woven front kimono silk cloth panel with indigo & gold brocade stripes
	parts.clothCrimson.addClothSlab(pMidL, pMidR, pFrontR, pFrontL, mslmV3(0, -1, 0), 0.006, 0.008, 4, 4)
	for i := 0; i < 4; i++ {
		frac := 0.16 + float64(i)*0.22 + rng.rangeF(-0.02, 0.02)
		sL := mslmLerpV3(pMidL, pFrontL, frac).add(mslmV3(0, 0.005, 0))
		sR := mslmLerpV3(pMidR, pFrontR, frac).add(mslmV3(0, 0.005, 0))
		stripeBucket := parts.clothGold
		if i%2 == 1 {
			stripeBucket = parts.clothIndigo
		}
		stripeBucket.addBeam(sL, sR, 0.028, 0.005)
	}

	// Iconic arched bamboo reed comb suspension arch (Osa) rising gracefully over mid-frame
	archZ := 0.03 + (opts.Tilt-0.35)*0.12
	archSegs := 14
	archPts := make([]mslmVec3, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		u := float64(i) / float64(archSegs)
		ang := math.Pi * u
		ax := -math.Cos(ang) * (halfW + 0.02)
		ay := 0.68 + math.Sin(ang)*0.52
		archPts[i] = mslmV3(ax, ay, archZ)
	}
	parts.bamboo.addArchTube(archPts, 0.018, 10)
	// Secondary parallel bamboo bow rib for structural richness
	for i := 0; i <= archSegs; i++ {
		archPts[i].y -= 0.045
	}
	parts.bamboo.addArchTube(archPts, 0.011, 8)

	// Hanging bamboo reed comb frame (batten / kamachi) suspended from the arch
	combTopY := 0.80
	combBotY := 0.56
	combW := clothHalfX * 2.08
	parts.woodAccent.addBox(0, combTopY, archZ, combW+0.06, 0.032, 0.034)
	parts.woodAccent.addBox(0, combBotY, archZ, combW+0.08, 0.038, 0.044)
	// Bamboo side arms suspending the comb from the arch
	for _, sign := range []float64{-1, 1} {
		parts.bamboo.addCylinder(mslmV3(sign*(clothHalfX+0.02), combBotY, archZ), mslmV3(sign*(clothHalfX+0.02), 0.94, archZ), 0.012, 0.012, 8)
	}
	// Fine vertical bamboo reed comb teeth
	reedTeeth := 20
	for i := 0; i < reedTeeth; i++ {
		rx := -clothHalfX + float64(i)/float64(reedTeeth-1)*(clothHalfX*2.0)
		parts.bamboo.addBox(rx, (combTopY+combBotY)*0.5, archZ, 0.005, combTopY-combBotY-0.02, 0.018)
	}

	// Twin bamboo heddle shafts behind the reed comb
	for idx, hz := range []float64{-0.14, -0.22} {
		hy := 0.84 + float64(idx)*0.04
		parts.bamboo.addCylinder(mslmV3(-clothHalfX-0.03, hy, hz), mslmV3(clothHalfX+0.03, hy, hz), 0.011, 0.011, 8)
		parts.bamboo.addCylinder(mslmV3(-clothHalfX-0.03, hy-0.30, hz), mslmV3(clothHalfX+0.03, hy-0.30, hz), 0.010, 0.010, 8)
		// Overhead hemp suspension cords up to top beam
		for _, sign := range []float64{-1, 1} {
			parts.cord.addCylinder(mslmV3(sign*clothHalfX*0.72, hy, hz), mslmV3(sign*clothHalfX*0.72, 1.04, rearZ+0.04), 0.004, 0.004, 6)
		}
	}

	if !opts.Props {
		return
	}

	// Weaver's low timber bench seat with plump woven brocade cushion (zabuton)
	seatZ := 0.56
	parts.woodPrimary.addBox(0, 0.25, seatZ, halfW*2.0+0.08, 0.036, 0.24)
	for _, sign := range []float64{-1, 1} {
		parts.woodPrimary.addBox(sign*halfW, 0.14, seatZ, 0.054, 0.22, 0.18)
	}
	// Plump woven indigo & gold cushion
	parts.clothIndigo.addEllipsoid(mslmV3(0, 0.305, seatZ), 0.24, 0.042, 0.145, 7, 14)
	parts.clothGold.addBox(0, 0.305, seatZ, 0.44, 0.016, 0.25)
	// Four crimson corner tassels on the zabuton cushion
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			parts.clothCrimson.addEllipsoid(mslmV3(sx*0.22, 0.295, seatZ+sz*0.125), 0.016, 0.014, 0.016, 4, 6)
		}
	}

	// Lacquered wooden shuttles (hi): one resting on the woven cloth, two on a right-side bamboo tray
	mslmAddShuttle(parts.woodAccent, parts.clothGold, mslmV3(rng.rangeF(-0.08, 0.08), 0.625, 0.16), mslmV3(0.96, 0, 0.28), mslmV3(0, 1, 0), 0.24, 0.042, 0.026)

	// Side bamboo shuttle & spool tray attached to right front upright
	trayX := halfW + 0.11
	trayY := 0.44
	parts.bamboo.addBox(trayX, trayY, 0.18, 0.18, 0.016, 0.34)
	parts.woodPrimary.addBox(trayX, trayY+0.014, 0.345, 0.18, 0.020, 0.014)
	parts.woodPrimary.addBox(trayX, trayY+0.014, 0.015, 0.18, 0.020, 0.014)
	mslmAddShuttle(parts.woodAccent, parts.clothCrimson, mslmV3(trayX-0.02, trayY+0.021, 0.18), mslmV3(0.08, 0, 1.0), mslmV3(0, 1, 0), 0.22, 0.038, 0.024)
	mslmAddSpool(parts.woodAccent, parts.clothGold, mslmV3(trayX+0.045, trayY+0.008, 0.10), 0.020, 0.054)
	mslmAddSpool(parts.woodAccent, parts.clothIndigo, mslmV3(trayX+0.045, trayY+0.008, 0.25), 0.020, 0.050)
}

// mslmBuildTapestry constructs Style 3: Medieval Castle Solar Upright Weighted Warp-Loom Frame.
func mslmBuildTapestry(parts *mslmParts, opts mslmOptions, rng *mslmRNG) {
	halfW := 0.56
	topY := 1.88
	leanZ := -0.08 - opts.Tilt*0.16 // Slight backward lean for authentic warp-weighted loom

	// Heavy chamfered medieval oak base skids & crossbeam
	for _, sign := range []float64{-1, 1} {
		x := sign * halfW
		parts.woodPrimary.addBox(x, 0.038, 0, 0.092, 0.076, 0.72)
		// Tall upright leaning timber posts
		pBot := mslmV3(x, 0.06, 0.08)
		pTop := mslmV3(x, topY, 0.08+leanZ)
		parts.woodPrimary.addTaperedBeam(pBot, pTop, 0.084, 0.084, 0.068, 0.068)

		// Rear angled timber prop leg bracing the upright post
		parts.woodPrimary.addBeam(mslmV3(x, 0.055, -0.30), mslmV3(x, 1.18, 0.08+leanZ*0.62), 0.058, 0.058)
		// Front short toe brace
		parts.woodPrimary.addBeam(mslmV3(x, 0.055, 0.30), mslmV3(x, 0.42, 0.08+leanZ*0.20), 0.048, 0.048)

		// Iron/steel reinforcement strap & forked capital bracket at top of upright
		capP := mslmLerpV3(pBot, pTop, 0.94)
		parts.steel.addBox(capP.x, capP.y, capP.z, 0.082, 0.044, 0.082)
		parts.brass.addEllipsoid(mslmV3(capP.x+sign*0.044, capP.y, capP.z), 0.008, 0.008, 0.008, 4, 6)

		// Forward-projecting pegged heddle rod support bracket at y = 1.15
		brP := mslmLerpV3(pBot, pTop, 0.60)
		parts.woodAccent.addBeam(brP, brP.add(mslmV3(0, 0.02, 0.16)), 0.038, 0.038)
	}

	// Lower rear tie beam connecting the two base skids
	parts.woodPrimary.addBox(0, 0.042, -0.26, halfW*2.0+0.04, 0.058, 0.064)

	// Heavy cylindrical top cloth beam with wooden turning spokes & iron pin stops
	beamY := topY - 0.08
	beamZ := 0.08 + leanZ*0.95
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.12, beamY, beamZ), mslmV3(halfW+0.12, beamY, beamZ), 0.042, 0.042, 16)
	// Rolled finished tapestry cloth wrapped around the top beam
	clothHalfX := halfW - 0.09
	parts.clothPrimary.addCylinder(mslmV3(-clothHalfX, beamY, beamZ), mslmV3(clothHalfX, beamY, beamZ), 0.064, 0.064, 16)
	// Turning spokes on right end of top cloth beam
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		spokeEnd := mslmV3(halfW+0.095, beamY+math.Cos(ang)*0.11, beamZ+math.Sin(ang)*0.11)
		parts.woodPrimary.addCylinder(mslmV3(halfW+0.095, beamY, beamZ), spokeEnd, 0.012, 0.010, 8)
	}
	parts.brass.addRatchetGear(mslmV3(-halfW-0.068, beamY, beamZ), mslmV3(1, 0, 0), 0.048, 0.064, 0.018, 10)

	// Lower fixed shed rod & mid-height heddle bar
	shedY := 0.62
	shedZ := 0.08 + leanZ*(shedY/topY)
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.04, shedY, shedZ), mslmV3(halfW+0.04, shedY, shedZ), 0.022, 0.022, 12)

	heddleY := 1.15
	heddleZ := 0.08 + leanZ*(heddleY/topY) + 0.13
	parts.woodAccent.addCylinder(mslmV3(-halfW-0.04, heddleY, heddleZ), mslmV3(halfW+0.04, heddleY, heddleZ), 0.018, 0.018, 12)

	// Helper for point on the leaning tapestry plane at height y
	planeZ := func(y float64) float64 {
		return 0.08 + leanZ*(y/topY) + 0.045
	}

	// Half-woven heraldic tapestry from top beam (y = 1.80) down to active stepped weaving edge (y ~ 1.06..1.14)
	bandYs := []float64{1.80, 1.66, 1.52, 1.38, 1.24, 1.12}
	for b := 0; b < len(bandYs)-1; b++ {
		yTop := bandYs[b]
		yBot := bandYs[b+1]
		zTop := planeZ(yTop)
		zBot := planeZ(yBot)

		p00 := mslmV3(-clothHalfX, yBot, zBot)
		p10 := mslmV3(clothHalfX, yBot, zBot)
		p11 := mslmV3(clothHalfX, yTop, zTop)
		p01 := mslmV3(-clothHalfX, yTop, zTop)

		bucket := parts.clothBucket(b + rng.intn(2))
		if b == 0 {
			bucket = parts.clothCrimson
		} else if b == 1 {
			bucket = parts.clothGold
		} else if b == 2 {
			bucket = parts.clothIndigo
		} else if b == 3 {
			bucket = parts.clothCrimson
		} else {
			bucket = parts.clothPrimary
		}
		bucket.addClothSlab(p00, p10, p11, p01, mslmV3(0, 0, 1), 0.005, 0.014, 6, 2)

		// Heraldic diamond / chevron emblem inlays across middle bands
		if b == 1 || b == 2 || b == 3 {
			motifCount := 5
			for m := 0; m < motifCount; m++ {
				mx := -clothHalfX*0.76 + float64(m)/float64(motifCount-1)*(clothHalfX*1.52)
				my := (yTop + yBot) * 0.5
				mz := planeZ(my) + 0.008
				inlay := parts.clothGold
				if b == 1 {
					inlay = parts.clothIndigo
				}
				inlay.addBox(mx, my, mz, 0.072, 0.072, 0.008)
			}
		}
	}

	// Stepped active weaving frontier along the bottom of the tapestry
	stepCols := 8
	colW := (clothHalfX * 2.0) / float64(stepCols)
	for c := 0; c < stepCols; c++ {
		drop := 0.03 + float64((c+rng.intn(3))%3)*0.025
		cx := -clothHalfX + (float64(c)+0.5)*colW
		yTop := 1.125
		yBot := 1.125 - drop
		bucket := parts.clothBucket(c)
		bucket.addBeam(mslmV3(cx, yTop, planeZ(yTop)), mslmV3(cx, yBot, planeZ(yBot)), colW*0.92, 0.014)
	}

	// Vertical taut warp thread bundles & hanging carved stone loom weights (front & back sheds)
	weightCount := 10
	for i := 0; i < weightCount; i++ {
		t := (float64(i) + 0.5) / float64(weightCount)
		wx := -clothHalfX*0.92 + t*(clothHalfX*1.84)
		isFront := i%2 == 0
		wZ := shedZ + 0.042
		wY := 0.24 + rng.rangeF(-0.025, 0.025)
		if !isFront {
			wZ = shedZ - 0.048
			wY = 0.29 + rng.rangeF(-0.025, 0.025)
		}

		// Warp bundle from weaving edge down past shed rod to stone weight
		topP := mslmV3(wx, 1.10, planeZ(1.10))
		midP := mslmV3(wx, shedY, wZ)
		botP := mslmV3(wx, wY+0.045, wZ)
		parts.cord.addCylinder(topP, midP, 0.0055, 0.0055, 6)
		parts.cord.addCylinder(midP, botP, 0.0055, 0.0055, 6)

		// Carved ovoid river-stone loom weight with slight organic variation
		rx := 0.032 + rng.rangeF(-0.004, 0.005)
		ry := 0.048 + rng.rangeF(-0.005, 0.006)
		rz := 0.024 + rng.rangeF(-0.003, 0.004)
		parts.stone.addEllipsoid(mslmV3(wx, wY, wZ), rx, ry, rz, 6, 10)
		// Cord collar knot around neck of stone weight
		parts.cord.addCylinder(mslmV3(wx, wY+ry*0.72, wZ), mslmV3(wx, wY+ry*1.08, wZ), 0.011, 0.007, 8)
	}

	if !opts.Props {
		return
	}

	// Side wooden bobbin rack attached along the right upright & base skid
	rackX := halfW + 0.16
	rackW := 0.24
	// Two small vertical rack uprights standing on the floor
	parts.woodPrimary.addBox(rackX-rackW*0.42, 0.34, 0.04, 0.036, 0.68, 0.044)
	parts.woodPrimary.addBox(rackX+rackW*0.42, 0.34, 0.04, 0.036, 0.68, 0.044)
	// Rack feet
	parts.woodPrimary.addBox(rackX-rackW*0.42, 0.022, 0.04, 0.048, 0.044, 0.32)
	parts.woodPrimary.addBox(rackX+rackW*0.42, 0.022, 0.04, 0.048, 0.044, 0.32)
	// Top tie rail
	parts.woodPrimary.addBox(rackX, 0.66, 0.04, rackW+0.04, 0.036, 0.044)

	// Two horizontal bobbin dowels loaded with colorful wool tapestry bobbins
	for tier, ty := range []float64{0.28, 0.50} {
		parts.woodAccent.addCylinder(mslmV3(rackX-rackW*0.45, ty, 0.04), mslmV3(rackX+rackW*0.45, ty, 0.04), 0.009, 0.009, 8)
		for b := 0; b < 3; b++ {
			bx := rackX - 0.068 + float64(b)*0.068
			bucket := parts.clothBucket(tier*2 + b + 1)
			bucket.addCylinder(mslmV3(bx-0.024, ty, 0.04), mslmV3(bx+0.024, ty, 0.04), 0.026, 0.026, 12)
			// Wooden bobbin flanges
			parts.woodAccent.addCylinder(mslmV3(bx-0.028, ty, 0.04), mslmV3(bx-0.023, ty, 0.04), 0.031, 0.031, 10)
			parts.woodAccent.addCylinder(mslmV3(bx+0.023, ty, 0.04), mslmV3(bx+0.028, ty, 0.04), 0.031, 0.031, 10)
		}
	}

	// Wooden weaving sword / beater blade resting diagonally against the left upright
	parts.woodAccent.addTaperedBeam(mslmV3(-halfW-0.14, 0.04, 0.16), mslmV3(-halfW-0.04, 0.72, 0.09), 0.042, 0.012, 0.018, 0.008)
}

type mslmMatPalette struct {
	woodPrimary  [3]float64
	woodPrimaryR float64
	woodAccent   [3]float64
	woodAccentR  float64
	bamboo       [3]float64
	clothPrimary [3]float64
	clothPrimR   float64
	clothIndigo  [3]float64
	clothGold    [3]float64
	clothCrimson [3]float64
}

func mslmPaletteForStyle(style string) mslmMatPalette {
	switch style {
	case "silk":
		return mslmMatPalette{
			woodPrimary:  [3]float64{0.62, 0.44, 0.25}, // Warm hinoki / zelkova timber
			woodPrimaryR: 0.48,
			woodAccent:   [3]float64{0.18, 0.07, 0.05}, // Dark urushi lacquer wood
			woodAccentR:  0.24,
			bamboo:       [3]float64{0.76, 0.65, 0.36}, // Natural golden bamboo
			clothPrimary: [3]float64{0.72, 0.12, 0.16}, // Lustrous crimson silk
			clothPrimR:   0.42,
			clothIndigo:  [3]float64{0.11, 0.18, 0.36}, // Deep aizome indigo
			clothGold:    [3]float64{0.84, 0.66, 0.22}, // Gold obi brocade
			clothCrimson: [3]float64{0.64, 0.09, 0.13}, // Vermilion woven silk
		}
	case "tapestry":
		return mslmMatPalette{
			woodPrimary:  [3]float64{0.34, 0.23, 0.14}, // Aged medieval oak
			woodPrimaryR: 0.68,
			woodAccent:   [3]float64{0.48, 0.35, 0.21}, // Turned ash / pine
			woodAccentR:  0.58,
			bamboo:       [3]float64{0.72, 0.62, 0.38},
			clothPrimary: [3]float64{0.82, 0.77, 0.66}, // Natural unbleached wool
			clothPrimR:   0.86,
			clothIndigo:  [3]float64{0.14, 0.22, 0.42}, // Heraldic royal blue
			clothGold:    [3]float64{0.78, 0.58, 0.18}, // Heraldic ochre gold
			clothCrimson: [3]float64{0.58, 0.11, 0.14}, // Medieval madder crimson
		}
	default: // quilt
		return mslmMatPalette{
			woodPrimary:  [3]float64{0.30, 0.18, 0.11}, // Polished Victorian walnut
			woodPrimaryR: 0.40,
			woodAccent:   [3]float64{0.54, 0.36, 0.20}, // Warm turned maple/cherry
			woodAccentR:  0.44,
			bamboo:       [3]float64{0.74, 0.63, 0.38},
			clothPrimary: [3]float64{0.88, 0.84, 0.75}, // Ivory linen quilt backing
			clothPrimR:   0.84,
			clothIndigo:  [3]float64{0.16, 0.24, 0.40}, // Patchwork indigo cotton
			clothGold:    [3]float64{0.80, 0.60, 0.22}, // Mustard gold patchwork
			clothCrimson: [3]float64{0.62, 0.13, 0.17}, // Crimson velvet & patchwork
		}
	}
}

func mslmBuildScene(opts mslmOptions) (*scenemodel.Built, mslmReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mslmDefaultStyle
	}
	if !mslmValidStyle(style) {
		return nil, mslmReport{}, fmt.Errorf("gen mesh loom: unknown style %q", opts.Style)
	}
	if !mslmIsFinite(opts.Width) || opts.Width < 0 ||
		!mslmIsFinite(opts.Depth) || opts.Depth < 0 ||
		!mslmIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mslmReport{}, errors.New("gen mesh loom: width, depth, and height must be finite and >= 0")
	}
	if !mslmIsFinite(opts.Tilt) || opts.Tilt < 0 || opts.Tilt > 1 {
		return nil, mslmReport{}, errors.New("gen mesh loom: tilt must be finite and in [0, 1]")
	}

	rng := mslmNewRNG(opts.Seed)
	parts := mslmNewParts()

	switch style {
	case "silk":
		mslmBuildSilk(parts, opts, rng)
	case "tapestry":
		mslmBuildTapestry(parts, opts, rng)
	default:
		mslmBuildQuilt(parts, opts, rng)
	}

	// Ground mesh so minY == 0 and center X/Z, then scale to requested target dimensions.
	bMin, bMax := mslmBounds(parts.all())
	rawW := bMax[0] - bMin[0]
	rawH := bMax[1] - bMin[1]
	rawD := bMax[2] - bMin[2]
	if rawW < 1e-6 || rawH < 1e-6 || rawD < 1e-6 {
		return nil, mslmReport{}, errors.New("gen mesh loom: generated degenerate geometry")
	}

	defW, defD, defH := mslmDefaultDims(style)
	targetW := defW
	if opts.Width > 0 {
		targetW = opts.Width
	}
	targetD := defD
	if opts.Depth > 0 {
		targetD = opts.Depth
	}
	targetH := defH
	if opts.Height > 0 {
		targetH = opts.Height
	}

	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	minY := bMin[1]

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range parts.all() {
		for i, v := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
		}
		for i, n := range sub.normals {
			nn := mslmV3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ).norm()
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	pal := mslmPaletteForStyle(style)
	matDefs := []struct {
		sub *mslmSubmesh
		mat scenemodel.Material
	}{
		{
			sub: parts.woodPrimary,
			mat: scenemodel.Material{
				Name:      "loom_wood_primary",
				BaseColor: math3d.Vec4{X: float32(pal.woodPrimary[0]), Y: float32(pal.woodPrimary[1]), Z: float32(pal.woodPrimary[2]), W: 1},
				Metallic:  0.04,
				Roughness: float32(pal.woodPrimaryR),
			},
		},
		{
			sub: parts.woodAccent,
			mat: scenemodel.Material{
				Name:      "loom_wood_accent",
				BaseColor: math3d.Vec4{X: float32(pal.woodAccent[0]), Y: float32(pal.woodAccent[1]), Z: float32(pal.woodAccent[2]), W: 1},
				Metallic:  0.05,
				Roughness: float32(pal.woodAccentR),
			},
		},
		{
			sub: parts.bamboo,
			mat: scenemodel.Material{
				Name:      "loom_bamboo",
				BaseColor: math3d.Vec4{X: float32(pal.bamboo[0]), Y: float32(pal.bamboo[1]), Z: float32(pal.bamboo[2]), W: 1},
				Metallic:  0.02,
				Roughness: 0.46,
			},
		},
		{
			sub: parts.brass,
			mat: scenemodel.Material{
				Name:      "loom_brass",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.64, Z: 0.28, W: 1},
				Metallic:  0.88,
				Roughness: 0.28,
			},
		},
		{
			sub: parts.steel,
			mat: scenemodel.Material{
				Name:      "loom_steel",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1},
				Metallic:  0.92,
				Roughness: 0.22,
			},
		},
		{
			sub: parts.clothPrimary,
			mat: scenemodel.Material{
				Name:      "loom_cloth_primary",
				BaseColor: math3d.Vec4{X: float32(pal.clothPrimary[0]), Y: float32(pal.clothPrimary[1]), Z: float32(pal.clothPrimary[2]), W: 1},
				Metallic:  0.0,
				Roughness: float32(pal.clothPrimR),
			},
		},
		{
			sub: parts.clothIndigo,
			mat: scenemodel.Material{
				Name:      "loom_cloth_indigo",
				BaseColor: math3d.Vec4{X: float32(pal.clothIndigo[0]), Y: float32(pal.clothIndigo[1]), Z: float32(pal.clothIndigo[2]), W: 1},
				Metallic:  0.0,
				Roughness: 0.80,
			},
		},
		{
			sub: parts.clothGold,
			mat: scenemodel.Material{
				Name:      "loom_cloth_gold",
				BaseColor: math3d.Vec4{X: float32(pal.clothGold[0]), Y: float32(pal.clothGold[1]), Z: float32(pal.clothGold[2]), W: 1},
				Metallic:  0.12,
				Roughness: 0.52,
			},
		},
		{
			sub: parts.clothCrimson,
			mat: scenemodel.Material{
				Name:      "loom_cloth_crimson",
				BaseColor: math3d.Vec4{X: float32(pal.clothCrimson[0]), Y: float32(pal.clothCrimson[1]), Z: float32(pal.clothCrimson[2]), W: 1},
				Metallic:  0.0,
				Roughness: 0.78,
			},
		},
		{
			sub: parts.stone,
			mat: scenemodel.Material{
				Name:      "loom_stone",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.42, W: 1},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: parts.cord,
			mat: scenemodel.Material{
				Name:      "loom_cord",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.65, Z: 0.50, W: 1},
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
	}

	modelParts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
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
	node := scene3d.NewNode("sewing_loom")
	if err := root.AddChild(node); err != nil {
		return nil, mslmReport{}, fmt.Errorf("gen mesh loom: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sewing_loom": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sewing_loom",
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range modelParts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	fMin, fMax := mslmBounds(parts.all())

	rep := mslmReport{
		Style:     style,
		Width:     targetW,
		Depth:     targetD,
		Height:    targetH,
		Props:     opts.Props,
		Tilt:      opts.Tilt,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(modelParts),
		Materials: matNames,
		BoundsMin: mslmCleanVec3(fMin),
		BoundsMax: mslmCleanVec3(fMax),
	}
	return built, rep, nil
}

func mslmBounds(subs []*mslmSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasAny := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			hasAny = true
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
	if !hasAny {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mslmWriteGLB(outPath string, opts mslmOptions) (mslmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslmReport{}, errors.New("gen mesh loom: output path is required")
	}
	built, rep, err := mslmBuildScene(opts)
	if err != nil {
		return mslmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslmReport{}, fmt.Errorf("gen mesh loom: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslmReport{}, fmt.Errorf("gen mesh loom: mkdir: %w", err)
	}
	if err := mslmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslmReport{}, fmt.Errorf("gen mesh loom: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mslmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mslmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mslmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mslmCleanZero(v[0]), mslmCleanZero(v[1]), mslmCleanZero(v[2])}
}

func mslmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshloom-*.tmp")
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
