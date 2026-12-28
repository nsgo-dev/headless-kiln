package meshpi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mprgtDefaultStyle = "marina"
	mprgtDefaultOpen  = 0.0
	mprgtDefaultSeed  = int64(1)
)

var MeshpiergateCommand = &clikit.Command{
	Name:    "meshpiergate",
	Summary: "Generate procedural harbor marina security pier gates, Victorian boardwalk archways, and coastal customs checkpoints",
	Define:  mprgtDefine,
}

type mprgtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Seed   int64
}

type mprgtReport struct {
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

type mprgtResult struct {
	clikit.Result
	mprgtReport
}

type mprgtStyleSpec struct {
	defaultWidth  float64
	defaultDepth  float64
	defaultHeight float64
}

func mprgtStyleSpecFor(style string) (mprgtStyleSpec, bool) {
	switch style {
	case "marina":
		return mprgtStyleSpec{defaultWidth: 5.2, defaultDepth: 2.0, defaultHeight: 3.9}, true
	case "boardwalk":
		return mprgtStyleSpec{defaultWidth: 7.4, defaultDepth: 2.6, defaultHeight: 5.0}, true
	case "customs":
		return mprgtStyleSpec{defaultWidth: 6.8, defaultDepth: 2.8, defaultHeight: 4.6}, true
	default:
		return mprgtStyleSpec{}, false
	}
}

func mprgtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprgtDefaultStyle, "pier gate `style`: marina, boardwalk, or customs")
	fs.Float64Var(&width, "width", 0, "overall gate `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall gate `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall gate `height` along +Y in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", mprgtDefaultOpen, "gate or barrier opening `fraction` in [0, 1] (0 closed, 1 fully open)")
	fs.Int64Var(&seed, "seed", mprgtDefaultSeed, "deterministic PRNG `seed` for subtle weathering and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh piergate takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh piergate needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mprgtStyleSpecFor(style); !ok {
			return clikit.Usagef("-style must be marina, boardwalk, or customs, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", openAmt)
		}

		opts := mprgtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Seed:   seed,
		}

		built, rep, err := mprgtBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh piergate: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh piergate: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh piergate: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mprgtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpiergate"},
			mprgtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mprgtVec3 struct {
	x, y, z float64
}

func mprgtV3(x, y, z float64) mprgtVec3 { return mprgtVec3{x: x, y: y, z: z} }

func (v mprgtVec3) add(o mprgtVec3) mprgtVec3 { return mprgtVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mprgtVec3) sub(o mprgtVec3) mprgtVec3 { return mprgtVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mprgtVec3) scale(s float64) mprgtVec3 { return mprgtVec3{v.x * s, v.y * s, v.z * s} }
func (v mprgtVec3) dot(o mprgtVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mprgtVec3) len() float64              { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mprgtVec3) cross(o mprgtVec3) mprgtVec3 {
	return mprgtVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mprgtVec3) norm() mprgtVec3 {
	l := v.len()
	if l < 1e-12 {
		return mprgtVec3{0, 1, 0}
	}
	return mprgtVec3{v.x / l, v.y / l, v.z / l}
}
func (v mprgtVec3) rotY(rad float64) mprgtVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mprgtVec3{x: v.x*c + v.z*s, y: v.y, z: -v.x*s + v.z*c}
}
func (v mprgtVec3) rotZ(rad float64) mprgtVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mprgtVec3{x: v.x*c - v.y*s, y: v.x*s + v.y*c, z: v.z}
}

// mprgtRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mprgtRNG struct {
	state uint64
}

func mprgtNewRNG(seed int64) *mprgtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mprgtRNG{state: s}
}

func (r *mprgtRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprgtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mprgtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mprgtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mprgtSubmesh) addVertex(p, n mprgtVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprgtSubmesh) addTri(p0, p1, p2 mprgtVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mprgtSubmesh) addQuad(p0, p1, p2, p3 mprgtVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mprgtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mprgtV3(x0, y0, z1), mprgtV3(x1, y0, z1), mprgtV3(x1, y1, z1), mprgtV3(x0, y1, z1), 0, 0, sx, sy)
	m.addQuad(mprgtV3(x1, y0, z0), mprgtV3(x0, y0, z0), mprgtV3(x0, y1, z0), mprgtV3(x1, y1, z0), 0, 0, sx, sy)
	m.addQuad(mprgtV3(x1, y0, z1), mprgtV3(x1, y0, z0), mprgtV3(x1, y1, z0), mprgtV3(x1, y1, z1), 0, 0, sz, sy)
	m.addQuad(mprgtV3(x0, y0, z0), mprgtV3(x0, y0, z1), mprgtV3(x0, y1, z1), mprgtV3(x0, y1, z0), 0, 0, sz, sy)
	m.addQuad(mprgtV3(x0, y1, z1), mprgtV3(x1, y1, z1), mprgtV3(x1, y1, z0), mprgtV3(x0, y1, z0), 0, 0, sx, sz)
	m.addQuad(mprgtV3(x0, y0, z0), mprgtV3(x1, y0, z0), mprgtV3(x1, y0, z1), mprgtV3(x0, y0, z1), 0, 0, sx, sz)
}

func (m *mprgtSubmesh) addTransformedBox(xform func(mprgtVec3) mprgtVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8]mprgtVec3{
		xform(mprgtV3(-hx, -hy, hz)),
		xform(mprgtV3(hx, -hy, hz)),
		xform(mprgtV3(hx, hy, hz)),
		xform(mprgtV3(-hx, hy, hz)),
		xform(mprgtV3(-hx, -hy, -hz)),
		xform(mprgtV3(hx, -hy, -hz)),
		xform(mprgtV3(hx, hy, -hz)),
		xform(mprgtV3(-hx, hy, -hz)),
	}
	m.addQuad(c[0], c[1], c[2], c[3], 0, 0, sx, sy)
	m.addQuad(c[5], c[4], c[7], c[6], 0, 0, sx, sy)
	m.addQuad(c[1], c[5], c[6], c[2], 0, 0, sz, sy)
	m.addQuad(c[4], c[0], c[3], c[7], 0, 0, sz, sy)
	m.addQuad(c[3], c[2], c[6], c[7], 0, 0, sx, sz)
	m.addQuad(c[4], c[5], c[1], c[0], 0, 0, sx, sz)
}

func (m *mprgtSubmesh) addRotYBox(pivot, localCenter mprgtVec3, sx, sy, sz, yawRad float64) {
	m.addTransformedBox(func(p mprgtVec3) mprgtVec3 {
		return pivot.add(localCenter.add(p).rotY(yawRad))
	}, sx, sy, sz)
}

func (m *mprgtSubmesh) addRotZBox(pivot, localCenter mprgtVec3, sx, sy, sz, pitchRad float64) {
	m.addTransformedBox(func(p mprgtVec3) mprgtVec3 {
		return pivot.add(localCenter.add(p).rotZ(pitchRad))
	}, sx, sy, sz)
}

func mprgtOrthoBasis(dir mprgtVec3) (mprgtVec3, mprgtVec3) {
	d := dir.norm()
	up := mprgtV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.94 {
		up = mprgtV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func (m *mprgtSubmesh) addBeam(p0, p1 mprgtVec3, w, d float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || w <= 0 || d <= 0 {
		return
	}
	u, v := mprgtOrthoBasis(diff)
	hu := u.scale(w * 0.5)
	hv := v.scale(d * 0.5)

	a0 := p0.sub(hu).sub(hv)
	a1 := p0.add(hu).sub(hv)
	a2 := p0.add(hu).add(hv)
	a3 := p0.sub(hu).add(hv)

	b0 := p1.sub(hu).sub(hv)
	b1 := p1.add(hu).sub(hv)
	b2 := p1.add(hu).add(hv)
	b3 := p1.sub(hu).add(hv)

	m.addQuad(a0, a1, b1, b0, 0, 0, w, length)
	m.addQuad(a1, a2, b2, b1, 0, 0, d, length)
	m.addQuad(a2, a3, b3, b2, 0, 0, w, length)
	m.addQuad(a3, a0, b0, b3, 0, 0, d, length)
	m.addQuad(a3, a2, a1, a0, 0, 0, w, d)
	m.addQuad(b0, b1, b2, b3, 0, 0, w, d)
}

func (m *mprgtSubmesh) addCylinder(p0, p1 mprgtVec3, r0, r1 float64, segs int) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	axis := diff.scale(1.0 / length)
	u, v := mprgtOrthoBasis(axis)
	ring0 := make([]mprgtVec3, segs)
	ring1 := make([]mprgtVec3, segs)
	radDir := make([]mprgtVec3, segs)

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.scale(ca).add(v.scale(sa))
		radDir[i] = dir
		ring0[i] = p0.add(dir.scale(r0))
		ring1[i] = p1.add(dir.scale(r1))
	}

	dr := r0 - r1
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0 := radDir[i].scale(length).add(axis.scale(dr)).norm()
		n1 := radDir[ni].scale(length).add(axis.scale(dr)).norm()
		i0 := m.addVertex(ring0[i], n0, u0, 0)
		i1 := m.addVertex(ring0[ni], n1, u1, 0)
		i2 := m.addVertex(ring1[ni], n1, u1, length)
		i3 := m.addVertex(ring1[i], n0, u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}

	if r0 > 1e-6 {
		bn := axis.scale(-1)
		cIdx := m.addVertex(p0, bn, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			v0 := m.addVertex(ring0[i], bn, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(ring0[ni], bn, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.indices = append(m.indices, cIdx, v1, v0)
		}
	}
	if r1 > 1e-6 {
		tn := axis
		cIdx := m.addVertex(p1, tn, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			v0 := m.addVertex(ring1[i], tn, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(ring1[ni], tn, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.indices = append(m.indices, cIdx, v0, v1)
		}
	}
}

func (m *mprgtSubmesh) addSphere(center mprgtVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 0 || latSegs < 3 || lonSegs < 4 {
		return
	}
	for i := 0; i < latSegs; i++ {
		t0 := math.Pi * float64(i) / float64(latSegs)
		t1 := math.Pi * float64(i+1) / float64(latSegs)
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			p0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			p1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)

			n00 := mprgtV3(math.Sin(t0)*math.Cos(p0), math.Cos(t0), math.Sin(t0)*math.Sin(p0))
			n10 := mprgtV3(math.Sin(t1)*math.Cos(p0), math.Cos(t1), math.Sin(t1)*math.Sin(p0))
			n11 := mprgtV3(math.Sin(t1)*math.Cos(p1), math.Cos(t1), math.Sin(t1)*math.Sin(p1))
			n01 := mprgtV3(math.Sin(t0)*math.Cos(p1), math.Cos(t0), math.Sin(t0)*math.Sin(p1))

			q00 := center.add(n00.scale(radius))
			q10 := center.add(n10.scale(radius))
			q11 := center.add(n11.scale(radius))
			q01 := center.add(n01.scale(radius))

			if i > 0 {
				ia := m.addVertex(q00, n00, u0, v0)
				ib := m.addVertex(q10, n10, u0, v1)
				ic := m.addVertex(q01, n01, u1, v0)
				m.indices = append(m.indices, ia, ic, ib)
			}
			if i < latSegs-1 {
				ia := m.addVertex(q01, n01, u1, v0)
				ib := m.addVertex(q10, n10, u0, v1)
				ic := m.addVertex(q11, n11, u1, v1)
				m.indices = append(m.indices, ia, ic, ib)
			}
		}
	}
}

// addTorusArc adds a torus or partial torus segment around axis normal.
func (m *mprgtSubmesh) addTorusArc(center, axis mprgtVec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 2 || minorSegs < 4 {
		return
	}
	n := axis.norm()
	u, v := mprgtOrthoBasis(n)
	for i := 0; i < majorSegs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(majorSegs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(majorSegs)
		r0 := u.scale(math.Cos(a0)).add(v.scale(math.Sin(a0)))
		r1 := u.scale(math.Cos(a1)).add(v.scale(math.Sin(a1)))
		c0 := center.add(r0.scale(majorR))
		c1 := center.add(r1.scale(majorR))

		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)

			n00 := r0.scale(math.Cos(b0)).add(n.scale(math.Sin(b0))).norm()
			n10 := r1.scale(math.Cos(b0)).add(n.scale(math.Sin(b0))).norm()
			n11 := r1.scale(math.Cos(b1)).add(n.scale(math.Sin(b1))).norm()
			n01 := r0.scale(math.Cos(b1)).add(n.scale(math.Sin(b1))).norm()

			p00 := c0.add(n00.scale(minorR))
			p10 := c1.add(n10.scale(minorR))
			p11 := c1.add(n11.scale(minorR))
			p01 := c0.add(n01.scale(minorR))

			u0 := float64(i) / float64(majorSegs)
			u1 := float64(i+1) / float64(majorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			i0 := m.addVertex(p00, n00, u0, v0)
			i1 := m.addVertex(p10, n10, u1, v0)
			i2 := m.addVertex(p11, n11, u1, v1)
			i3 := m.addVertex(p01, n01, u0, v1)
			m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (m *mprgtSubmesh) addPyramidRoof(cx, baseY, cz, w, d, h float64) {
	if w <= 0 || d <= 0 || h <= 0 {
		return
	}
	hx, hz := w*0.5, d*0.5
	apex := mprgtV3(cx, baseY+h, cz)
	fl := mprgtV3(cx-hx, baseY, cz+hz)
	fr := mprgtV3(cx+hx, baseY, cz+hz)
	br := mprgtV3(cx+hx, baseY, cz-hz)
	bl := mprgtV3(cx-hx, baseY, cz-hz)

	m.addTri(fl, fr, apex, 0, 0, w, 0, w*0.5, h)
	m.addTri(fr, br, apex, 0, 0, d, 0, d*0.5, h)
	m.addTri(br, bl, apex, 0, 0, w, 0, w*0.5, h)
	m.addTri(bl, fl, apex, 0, 0, d, 0, d*0.5, h)
	m.addQuad(bl, br, fr, fl, 0, 0, w, d)
}

func (m *mprgtSubmesh) addGablePrism(cx, baseY, cz, w, d, ridgeH float64) {
	if w <= 0 || d <= 0 || ridgeH <= 0 {
		return
	}
	hx, hz := w*0.5, d*0.5
	fl := mprgtV3(cx-hx, baseY, cz+hz)
	fr := mprgtV3(cx+hx, baseY, cz+hz)
	ft := mprgtV3(cx, baseY+ridgeH, cz+hz)
	bl := mprgtV3(cx-hx, baseY, cz-hz)
	br := mprgtV3(cx+hx, baseY, cz-hz)
	bt := mprgtV3(cx, baseY+ridgeH, cz-hz)

	// Front and back gable triangles
	m.addTri(fl, fr, ft, 0, 0, w, 0, w*0.5, ridgeH)
	m.addTri(br, bl, bt, 0, 0, w, 0, w*0.5, ridgeH)
	// Left and right sloped roof faces
	slopeLen := math.Hypot(hx, ridgeH)
	m.addQuad(bl, fl, ft, bt, 0, 0, d, slopeLen)
	m.addQuad(fr, br, bt, ft, 0, 0, d, slopeLen)
	// Bottom face
	m.addQuad(bl, br, fr, fl, 0, 0, w, d)
}

func (m *mprgtSubmesh) addArchRib(cx, springY, cz, innerR, thickness, depth float64, segs int) {
	if innerR <= 0 || thickness <= 0 || depth <= 0 || segs < 4 {
		return
	}
	outerR := innerR + thickness
	hz := depth * 0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		// Sweep from left (-X, a=Pi) to right (+X, a=0) -> use cos(Pi - a)
		c0, s0 := -math.Cos(a0), math.Sin(a0)
		c1, s1 := -math.Cos(a1), math.Sin(a1)

		fi0 := mprgtV3(cx+c0*innerR, springY+s0*innerR, cz+hz)
		fo0 := mprgtV3(cx+c0*outerR, springY+s0*outerR, cz+hz)
		fi1 := mprgtV3(cx+c1*innerR, springY+s1*innerR, cz+hz)
		fo1 := mprgtV3(cx+c1*outerR, springY+s1*outerR, cz+hz)

		bi0 := mprgtV3(cx+c0*innerR, springY+s0*innerR, cz-hz)
		bo0 := mprgtV3(cx+c0*outerR, springY+s0*outerR, cz-hz)
		bi1 := mprgtV3(cx+c1*innerR, springY+s1*innerR, cz-hz)
		bo1 := mprgtV3(cx+c1*outerR, springY+s1*outerR, cz-hz)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Front face (+Z)
		m.addQuad(fi0, fi1, fo1, fo0, u0, 0, u1, thickness)
		// Back face (-Z)
		m.addQuad(bi1, bi0, bo0, bo1, u0, 0, u1, thickness)
		// Outer rim
		m.addQuad(fo0, fo1, bo1, bo0, u0, 0, u1, depth)
		// Inner soffit
		m.addQuad(bi0, bi1, fi1, fi0, u0, 0, u1, depth)
	}
}

func (m *mprgtSubmesh) addCatenaryCable(p0, p1 mprgtVec3, sag, radius float64, segs int) {
	if segs < 3 || radius <= 0 {
		return
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		cur := mprgtVec3{
			x: p0.x + (p1.x-p0.x)*t,
			y: p0.y + (p1.y-p0.y)*t - 4.0*sag*t*(1.0-t),
			z: p0.z + (p1.z-p0.z)*t,
		}
		m.addCylinder(prev, cur, radius, radius, 6)
		prev = cur
	}
}

type mprgtGeom struct {
	timber      mprgtSubmesh
	trim        mprgtSubmesh
	metal       mprgtSubmesh
	accentRed   mprgtSubmesh
	accentWhite mprgtSubmesh
	hazard      mprgtSubmesh
	emissive    mprgtSubmesh
}

func (g *mprgtGeom) all() []*mprgtSubmesh {
	return []*mprgtSubmesh{
		&g.timber,
		&g.trim,
		&g.metal,
		&g.accentRed,
		&g.accentWhite,
		&g.hazard,
		&g.emissive,
	}
}

func mprgtBuildMarina(g *mprgtGeom, w, d, h, openAmt float64, rng *mprgtRNG) {
	deckH := 0.14
	// Weathered timber pier deck planks across the gate threshold.
	plankCount := int(math.Max(6, math.Round(d/0.22)))
	plankD := (d * 0.94) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -d*0.47 + (float64(i)+0.5)*plankD
		jitter := rng.rangeF(-0.004, 0.004)
		g.timber.addBox(0, deckH*0.5+jitter*0.5, pz, w*0.98, deckH-0.02, plankD*0.86)
	}
	// Heavy under-deck stringer beams along X and side timber curbs.
	g.timber.addBox(0, deckH*0.25, -d*0.36, w, deckH*0.5, 0.16)
	g.timber.addBox(0, deckH*0.25, d*0.36, w, deckH*0.5, 0.16)
	g.trim.addBox(-w*0.47, deckH+0.05, 0, 0.14, 0.10, d*0.94)
	g.trim.addBox(w*0.47, deckH+0.05, 0, 0.14, 0.10, d*0.94)

	// Four heavy round harbor pilings (front & back pairs on left and right).
	pilingX := w * 0.36
	pilingZ := d * 0.28
	pilingR := math.Min(0.16, w*0.032)
	headerY := h * 0.78
	pilingTop := h * 0.93

	for _, sx := range []float64{-1, 1} {
		px := sx * pilingX
		for _, sz := range []float64{-1, 1} {
			pz := sz * pilingZ
			hVar := rng.rangeF(-0.03, 0.03)
			topY := pilingTop + hVar
			// Main round piling
			g.timber.addCylinder(mprgtV3(px, 0, pz), mprgtV3(px, topY, pz), pilingR*1.06, pilingR*0.96, 14)
			// Galvanized steel base collar & anchor bolts
			g.metal.addCylinder(mprgtV3(px, deckH, pz), mprgtV3(px, deckH+0.20, pz), pilingR*1.18, pilingR*1.16, 12)
			g.metal.addBox(px, deckH+0.03, pz, pilingR*2.7, 0.05, pilingR*2.7)
			// Conical galvanized piling cap to shed seagull/rain water
			g.metal.addCylinder(mprgtV3(px, topY, pz), mprgtV3(px, topY+0.14, pz), pilingR*1.04, 0.015, 14)
		}
		// Side timber cross-rails & diagonal bracing between front and back pilings
		g.timber.addBox(px, headerY-0.15, 0, 0.12, 0.16, pilingZ*2.0)
		g.timber.addBox(px, deckH+0.95, 0, 0.10, 0.12, pilingZ*2.0)
		g.timber.addBeam(mprgtV3(px, deckH+0.95, -pilingZ), mprgtV3(px, headerY-0.15, pilingZ), 0.08, 0.08)
		g.timber.addBeam(mprgtV3(px, deckH+0.95, pilingZ), mprgtV3(px, headerY-0.15, -pilingZ), 0.08, 0.08)
	}

	// Overhead timber signboard header beam with steel gusset brackets & crest plaque.
	beamSpan := pilingX*2.0 + pilingR*3.4
	beamH := h * 0.13
	beamD := pilingZ*2.0 + pilingR*2.4
	g.timber.addBox(0, headerY, 0, beamSpan, beamH, beamD)
	// Pitched top weather cap on overhead header
	g.trim.addGablePrism(0, headerY+beamH*0.5, 0, beamSpan+0.20, beamD+0.18, h*0.09)
	// Steel corner knee-braces supporting the header
	for _, sx := range []float64{-1, 1} {
		g.metal.addBeam(
			mprgtV3(sx*(pilingX-pilingR*0.6), headerY-0.55, 0),
			mprgtV3(sx*(pilingX-0.65), headerY-beamH*0.45, 0),
			0.09, 0.09,
		)
	}

	// Front & back marina signboard panels with white raised lettering bars & maritime crest.
	signW := pilingX * 1.48
	signH := beamH * 0.72
	for _, sz := range []float64{-1, 1} {
		faceZ := sz * (beamD*0.5 + 0.03)
		g.trim.addBox(0, headerY, faceZ, signW, signH, 0.05)
		// White signboard border trim & stylized harbor lettering blocks
		g.accentWhite.addBox(0, headerY+signH*0.42, faceZ+sz*0.03, signW*0.94, 0.03, 0.02)
		g.accentWhite.addBox(0, headerY-signH*0.42, faceZ+sz*0.03, signW*0.94, 0.03, 0.02)
		letterBars := 7
		barSpan := signW * 0.64
		for i := 0; i < letterBars; i++ {
			bx := -barSpan*0.5 + (float64(i)+0.5)*(barSpan/float64(letterBars))
			bh := signH * (0.28 + 0.14*float64((i+1)%2))
			g.accentWhite.addBox(bx, headerY, faceZ+sz*0.035, barSpan/float64(letterBars)*0.56, bh, 0.025)
		}
		// Maritime red accent emblem diamond at signboard center-top
		g.accentRed.addBox(0, headerY+beamH*0.55, faceZ+sz*0.02, 0.28, 0.24, 0.06)
		g.accentWhite.addBox(0, headerY+beamH*0.55, faceZ+sz*0.055, 0.16, 0.12, 0.02)
	}

	// Hinged double-leaf aluminum picket security gate (swings smoothly with openAmt).
	clearSpan := (pilingX - pilingR - 0.08) * 2.0
	leafW := clearSpan*0.5 - 0.03
	gateBottom := deckH + 0.08
	gateH := math.Min(headerY-beamH*0.5-gateBottom-0.18, h*0.52)
	if gateH < 1.1 {
		gateH = 1.1
	}
	swingAngle := openAmt * (math.Pi * 0.48) // Up to ~86 deg open
	picketCount := int(math.Max(5, math.Round(leafW/0.16)))

	for _, side := range []float64{-1, 1} {
		hingeX := side * (clearSpan * 0.5)
		pivot := mprgtV3(hingeX, 0, 0)
		// Left leaf (side=-1) swings inward (-Z) with +yaw, right leaf (side=+1) with -yaw
		yaw := side * swingAngle
		inwardDir := -side // points from hinge toward center

		// Hinge barrels mounted on inner piling face
		for _, hy := range []float64{gateBottom + 0.22, gateBottom + gateH - 0.22} {
			g.metal.addCylinder(mprgtV3(hingeX, hy-0.06, 0), mprgtV3(hingeX, hy+0.06, 0), 0.032, 0.032, 8)
		}

		// Top, middle, and bottom horizontal aluminum rails
		midX := inwardDir * (leafW * 0.5)
		g.metal.addRotYBox(pivot, mprgtV3(midX, gateBottom+0.06, 0), leafW, 0.06, 0.05, yaw)
		g.metal.addRotYBox(pivot, mprgtV3(midX, gateBottom+gateH*0.52, 0), leafW, 0.05, 0.045, yaw)
		g.metal.addRotYBox(pivot, mprgtV3(midX, gateBottom+gateH-0.04, 0), leafW, 0.06, 0.05, yaw)

		// Outer hinge stile & inner latch stile
		g.metal.addRotYBox(pivot, mprgtV3(inwardDir*0.03, gateBottom+gateH*0.5, 0), 0.06, gateH, 0.055, yaw)
		g.metal.addRotYBox(pivot, mprgtV3(inwardDir*(leafW-0.03), gateBottom+gateH*0.5, 0), 0.06, gateH, 0.055, yaw)

		// Vertical aluminum pickets with pointed security finials
		for i := 1; i < picketCount; i++ {
			px := inwardDir * (leafW * float64(i) / float64(picketCount))
			g.metal.addRotYBox(pivot, mprgtV3(px, gateBottom+gateH*0.52, 0), 0.026, gateH+0.08, 0.026, yaw)
		}

		// Security kickplate & magnetic lock push-bar
		g.trim.addRotYBox(pivot, mprgtV3(midX, gateBottom+0.28, 0), leafW-0.10, 0.34, 0.025, yaw)
		g.accentRed.addRotYBox(pivot, mprgtV3(inwardDir*(leafW*0.72), gateBottom+gateH*0.52, 0.045), leafW*0.36, 0.07, 0.03, yaw)
	}

	// Keycard access control pedestal on the front-right side.
	pedX := pilingX + pilingR + 0.34
	pedZ := pilingZ + 0.24
	pedH := 1.18
	g.hazard.addBox(pedX, deckH+0.03, pedZ, 0.26, 0.06, 0.26)
	g.metal.addCylinder(mprgtV3(pedX, deckH+0.06, pedZ), mprgtV3(pedX, deckH+pedH, pedZ), 0.045, 0.045, 10)
	// Reader head box with weather hood
	g.hazard.addBox(pedX, deckH+pedH+0.08, pedZ, 0.20, 0.24, 0.14)
	g.metal.addBox(pedX, deckH+pedH+0.21, pedZ+0.03, 0.22, 0.03, 0.20)
	// Glowing RFID card reader pad & status LED
	g.emissive.addBox(pedX, deckH+pedH+0.09, pedZ+0.078, 0.11, 0.12, 0.02)
	g.accentWhite.addBox(pedX, deckH+pedH+0.01, pedZ+0.076, 0.12, 0.04, 0.015)

	// Classic red-and-white lifebuoy ring mounted on the front-left piling.
	buoyCenter := mprgtV3(-pilingX, deckH+1.45, pilingZ+pilingR+0.08)
	buoyAxis := mprgtV3(0, 0, 1)
	buoyR := 0.34
	buoyTube := 0.068
	// 4 red arcs and 4 white reflective band arcs
	for k := 0; k < 4; k++ {
		baseA := float64(k) * (math.Pi * 0.5)
		g.accentRed.addTorusArc(buoyCenter, buoyAxis, buoyR, buoyTube, baseA, baseA+math.Pi*0.34, 6, 10)
		g.accentWhite.addTorusArc(buoyCenter, buoyAxis, buoyR, buoyTube*1.03, baseA+math.Pi*0.34, baseA+math.Pi*0.5, 4, 10)
	}
	// Stainless steel lifebuoy mounting hook
	g.metal.addBox(-pilingX, deckH+1.78, pilingZ+pilingR+0.04, 0.08, 0.12, 0.12)

	// Twin glowing marine bulkhead cage lamps on the front pilings.
	lampY := headerY - 0.58
	for _, sx := range []float64{-1, 1} {
		lx := sx * pilingX
		lz := pilingZ + pilingR + 0.07
		g.metal.addCylinder(mprgtV3(lx, lampY, pilingZ+pilingR-0.02), mprgtV3(lx, lampY, lz), 0.10, 0.09, 10)
		g.emissive.addSphere(mprgtV3(lx, lampY, lz+0.03), 0.085, 6, 10)
		// Protective cross-cage bars over lamp lens
		g.metal.addBox(lx, lampY, lz+0.115, 0.17, 0.018, 0.018)
		g.metal.addBox(lx, lampY, lz+0.115, 0.018, 0.17, 0.018)
	}
}

func mprgtBuildBoardwalk(g *mprgtGeom, w, d, h, openAmt float64, rng *mprgtRNG) {
	deckH := 0.16
	// Wide painted boardwalk plank deck with raised side curbs.
	plankCount := int(math.Max(8, math.Round(d/0.24)))
	plankD := (d * 0.96) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -d*0.48 + (float64(i)+0.5)*plankD
		g.timber.addBox(0, deckH*0.5, pz, w*0.99, deckH-0.02, plankD*0.88)
	}
	g.trim.addBox(0, deckH*0.25, -d*0.42, w, deckH*0.5, 0.18)
	g.trim.addBox(0, deckH*0.25, d*0.42, w, deckH*0.5, 0.18)

	// Twin Victorian ticket-booth kiosks flanking the central promenade.
	kioskW := w * 0.21
	kioskD := d * 0.72
	kioskH := h * 0.56
	kioskX := w*0.5 - kioskW*0.5 - 0.16
	passageHalf := kioskX - kioskW*0.5

	for _, sx := range []float64{-1, 1} {
		kx := sx * kioskX
		// Paneled wainscot lower body
		lowerH := kioskH * 0.44
		g.accentWhite.addBox(kx, deckH+lowerH*0.5, 0, kioskW, lowerH, kioskD)
		// Decorative navy wainscot panels on front and inner faces
		g.trim.addBox(kx, deckH+lowerH*0.5, kioskD*0.5+0.015, kioskW*0.76, lowerH*0.66, 0.03)
		g.trim.addBox(kx, deckH+lowerH*0.5, -kioskD*0.5-0.015, kioskW*0.76, lowerH*0.66, 0.03)
		// Ticket counter sill ledge
		g.timber.addBox(kx, deckH+lowerH+0.04, 0, kioskW+0.14, 0.08, kioskD+0.16)

		// Upper windowed section with corner pilasters and dark glass
		upperY := deckH + lowerH + 0.08
		upperH := kioskH - lowerH - 0.08
		g.hazard.addBox(kx, upperY+upperH*0.5, 0, kioskW*0.84, upperH*0.88, kioskD*0.84)
		// Corner white pilasters
		for _, cx := range []float64{-1, 1} {
			for _, cz := range []float64{-1, 1} {
				g.accentWhite.addBox(
					kx+cx*(kioskW*0.45),
					upperY+upperH*0.5,
					cz*(kioskD*0.45),
					0.13, upperH, 0.13,
				)
			}
		}
		// Window muntin crossbars
		g.accentWhite.addBox(kx, upperY+upperH*0.5, kioskD*0.44, kioskW*0.86, 0.045, 0.04)
		g.accentWhite.addBox(kx, upperY+upperH*0.5, kioskD*0.44, 0.045, upperH*0.86, 0.04)
		// Crown cornice molding
		eaveY := deckH + kioskH
		g.accentWhite.addBox(kx, eaveY+0.06, 0, kioskW+0.26, 0.12, kioskD+0.26)
		// Striped/painted Victorian pyramidal pavilion roof & brass finial
		roofH := h * 0.20
		g.trim.addPyramidRoof(kx, eaveY+0.12, 0, kioskW+0.34, kioskD+0.34, roofH)
		g.accentRed.addBox(kx, eaveY+0.12, 0, kioskW+0.36, 0.06, kioskD+0.36)

		// Roof flagpole + fluttering triangular resort burgee flag
		poleBase := eaveY + 0.12 + roofH
		poleTop := poleBase + h*0.18
		g.metal.addCylinder(mprgtV3(kx, poleBase-0.04, 0), mprgtV3(kx, poleTop, 0), 0.025, 0.018, 8)
		g.metal.addSphere(mprgtV3(kx, poleTop+0.03, 0), 0.045, 5, 8)
		flutter := rng.rangeF(-0.08, 0.08)
		flagLen := 0.58
		flagH := 0.24
		pTop := mprgtV3(kx, poleTop-0.04, 0)
		pBot := mprgtV3(kx, poleTop-0.04-flagH, 0)
		pTip := mprgtV3(kx+sx*flagLen, poleTop-0.04-flagH*0.5, flutter)
		// Two-sided pennant triangle
		g.accentRed.addTri(pTop, pBot, pTip, 0, 1, 0, 0, 1, 0.5)
		g.accentRed.addTri(pBot, pTop, pTip, 0, 0, 0, 1, 1, 0.5)
	}

	// Grand painted boardwalk archway spanning between the two kiosks.
	archSpringY := deckH + kioskH*0.76
	archInnerR := passageHalf - 0.16
	if archInnerR < 0.8 {
		archInnerR = 0.8
	}
	archThick := 0.22
	archDepth := d * 0.34
	g.accentWhite.addArchRib(0, archSpringY, 0, archInnerR, archThick, archDepth, 16)
	g.trim.addArchRib(0, archSpringY, 0, archInnerR+archThick, 0.09, archDepth+0.08, 16)

	// Overhead scalloped Victorian gable fascia above the archway.
	fasciaBaseY := archSpringY + archInnerR*0.62
	fasciaW := passageHalf*2.0 + 0.55
	fasciaH := h * 0.16
	g.accentWhite.addBox(0, fasciaBaseY+fasciaH*0.42, 0, fasciaW, fasciaH*0.84, archDepth+0.10)
	// Peaked Victorian gable crest
	g.trim.addGablePrism(0, fasciaBaseY+fasciaH*0.84, 0, fasciaW+0.24, archDepth+0.24, h*0.14)
	// Decorative scalloped valance tabs along the lower fascia front & back
	scallopCount := int(math.Max(8, math.Round(fasciaW/0.34)))
	scallopStep := fasciaW / float64(scallopCount)
	for i := 0; i < scallopCount; i++ {
		sx := -fasciaW*0.5 + (float64(i)+0.5)*scallopStep
		for _, sz := range []float64{-1, 1} {
			g.accentRed.addCylinder(
				mprgtV3(sx, fasciaBaseY-0.02, sz*(archDepth*0.5+0.06)),
				mprgtV3(sx, fasciaBaseY-0.02, sz*(archDepth*0.5+0.09)),
				scallopStep*0.42, scallopStep*0.42, 10,
			)
		}
	}

	// Ornate resort signboard plaque centered on the fascia.
	signW := fasciaW * 0.68
	signH := fasciaH * 0.62
	for _, sz := range []float64{-1, 1} {
		fz := sz * (archDepth*0.5 + 0.08)
		g.trim.addBox(0, fasciaBaseY+fasciaH*0.44, fz, signW, signH, 0.05)
		g.accentWhite.addBox(0, fasciaBaseY+fasciaH*0.44, fz+sz*0.03, signW*0.86, signH*0.26, 0.025)
		g.accentRed.addBox(0, fasciaBaseY+fasciaH*0.44+signH*0.32, fz+sz*0.03, signW*0.54, 0.04, 0.02)
	}
	// Central gable peak finial spire
	peakY := fasciaBaseY + fasciaH*0.84 + h*0.14
	g.metal.addCylinder(mprgtV3(0, peakY-0.02, 0), mprgtV3(0, peakY+0.42, 0), 0.032, 0.012, 8)
	g.metal.addSphere(mprgtV3(0, peakY+0.44, 0), 0.055, 6, 8)

	// Hinged double-leaf white picket boardwalk entry gates (swing open with openAmt).
	gateSpan := passageHalf*2.0 - 0.12
	leafW := gateSpan*0.5 - 0.03
	gateBottom := deckH + 0.06
	gateH := 1.18
	swingAngle := openAmt * (math.Pi * 0.48)
	pickets := int(math.Max(5, math.Round(leafW/0.17)))

	for _, side := range []float64{-1, 1} {
		hingeX := side * (gateSpan * 0.5)
		pivot := mprgtV3(hingeX, 0, 0)
		yaw := side * swingAngle
		inwardDir := -side
		midX := inwardDir * (leafW * 0.5)

		// Brass hinges
		g.metal.addCylinder(mprgtV3(hingeX, gateBottom+0.20, 0), mprgtV3(hingeX, gateBottom+0.32, 0), 0.028, 0.028, 8)
		g.metal.addCylinder(mprgtV3(hingeX, gateBottom+gateH-0.32, 0), mprgtV3(hingeX, gateBottom+gateH-0.20, 0), 0.028, 0.028, 8)

		// White wooden rails & stiles
		g.accentWhite.addRotYBox(pivot, mprgtV3(midX, gateBottom+0.12, 0), leafW, 0.07, 0.05, yaw)
		g.accentWhite.addRotYBox(pivot, mprgtV3(midX, gateBottom+gateH-0.14, 0), leafW, 0.07, 0.05, yaw)
		g.accentWhite.addRotYBox(pivot, mprgtV3(inwardDir*0.035, gateBottom+gateH*0.5, 0), 0.07, gateH, 0.055, yaw)
		g.accentWhite.addRotYBox(pivot, mprgtV3(inwardDir*(leafW-0.035), gateBottom+gateH*0.5, 0), 0.07, gateH, 0.055, yaw)

		// Arched-top picket profile
		for i := 1; i < pickets; i++ {
			frac := float64(i) / float64(pickets)
			px := inwardDir * (leafW * frac)
			pH := gateH - 0.08 + 0.14*math.Sin(math.Pi*frac)
			g.accentWhite.addRotYBox(pivot, mprgtV3(px, gateBottom+pH*0.5, 0), 0.045, pH, 0.028, yaw)
		}
		// Brass top handrail bar
		g.metal.addRotYBox(pivot, mprgtV3(midX, gateBottom+gateH+0.02, 0), leafW, 0.032, 0.036, yaw)
	}

	// Festive catenary string lights draped across the archway with warm emissive bulbs.
	stringY := archSpringY + 0.12
	sag := 0.34 + rng.rangeF(-0.04, 0.04)
	for _, sz := range []float64{-1, 1} {
		lz := sz * (archDepth*0.5 + 0.14)
		p0 := mprgtV3(-passageHalf, stringY, lz)
		p1 := mprgtV3(passageHalf, stringY, lz)
		g.metal.addCatenaryCable(p0, p1, sag, 0.012, 12)

		bulbCount := 9
		for i := 1; i < bulbCount; i++ {
			t := float64(i) / float64(bulbCount)
			bx := p0.x + (p1.x-p0.x)*t
			by := p0.y - 4.0*sag*t*(1.0-t) - 0.055
			g.metal.addCylinder(mprgtV3(bx, by+0.035, lz), mprgtV3(bx, by+0.07, lz), 0.014, 0.014, 6)
			g.emissive.addSphere(mprgtV3(bx, by, lz), 0.044, 5, 8)
		}
	}
}

func mprgtBuildCustoms(g *mprgtGeom, w, d, h, openAmt float64, rng *mprgtRNG) {
	// Concrete checkpoint apron & raised curb island on the left for the guard booth.
	apronH := 0.08
	g.timber.addBox(0, apronH*0.5, 0, w*0.99, apronH, d*0.96)
	// Steel drainage grate strip across the vehicle lane
	g.metal.addBox(w*0.08, apronH+0.008, d*0.30, w*0.52, 0.016, 0.24)
	g.metal.addBox(w*0.08, apronH+0.008, -d*0.30, w*0.52, 0.016, 0.24)

	// Guard booth on the left side.
	boothW := w * 0.27
	boothD := d * 0.72
	boothH := math.Min(h*0.62, 2.85)
	boothX := -w*0.5 + boothW*0.5 + 0.28
	curbH := 0.14
	g.accentWhite.addBox(boothX, apronH+curbH*0.5, 0, boothW+0.44, curbH, boothD+0.42)

	boothBaseY := apronH + curbH
	lowerH := boothH * 0.44
	// Lower solid corrugated steel booth body
	g.trim.addBox(boothX, boothBaseY+lowerH*0.5, 0, boothW, lowerH, boothD)
	// Corrugated vertical steel ribs around the lower walls
	ribStep := 0.16
	frontRibs := int(math.Max(4, math.Round(boothW/ribStep)))
	for i := 0; i < frontRibs; i++ {
		rx := boothX - boothW*0.46 + float64(i)*(boothW*0.92/float64(frontRibs-1))
		g.metal.addBox(rx, boothBaseY+lowerH*0.5, boothD*0.5+0.018, 0.032, lowerH*0.94, 0.025)
		g.metal.addBox(rx, boothBaseY+lowerH*0.5, -boothD*0.5-0.018, 0.032, lowerH*0.94, 0.025)
	}
	// Wrap-around dark tinted observation window & corner steel columns
	winY := boothBaseY + lowerH
	winH := boothH * 0.40
	g.timber.addBox(boothX, winY+winH*0.5, 0, boothW*0.88, winH*0.92, boothD*0.88)
	for _, cx := range []float64{-1, 1} {
		for _, cz := range []float64{-1, 1} {
			g.metal.addBox(boothX+cx*(boothW*0.46), boothBaseY+boothH*0.5, cz*(boothD*0.46), 0.11, boothH, 0.11)
		}
	}
	// Upper fascia band & overhanging corrugated metal roof canopy
	fasciaY := winY + winH
	fasciaH := boothH - lowerH - winH
	g.trim.addBox(boothX, fasciaY+fasciaH*0.5, 0, boothW+0.08, fasciaH, boothD+0.08)
	roofY := boothBaseY + boothH
	g.metal.addBox(boothX+0.12, roofY+0.06, 0, boothW+0.56, 0.12, boothD+0.46)
	g.accentRed.addBox(boothX+0.12, roofY+0.06, boothD*0.5+0.24, boothW+0.56, 0.07, 0.03)
	// Rooftop AC unit & radio antenna mast
	g.accentWhite.addBox(boothX-boothW*0.18, roofY+0.28, -boothD*0.12, 0.54, 0.32, 0.48)
	g.metal.addCylinder(
		mprgtV3(boothX+boothW*0.26, roofY+0.12, -boothD*0.22),
		mprgtV3(boothX+boothW*0.26, roofY+0.92+rng.rangeF(-0.05, 0.05), -boothD*0.22),
		0.022, 0.008, 8,
	)

	// Heavy industrial steel overhead gantry truss spanning across the checkpoint lane.
	leftColX := boothX + boothW*0.5 + 0.18
	rightColX := w*0.5 - 0.36
	gantryTopY := h * 0.92
	gantryBotY := h * 0.78
	colZ := d * 0.24

	// Twin steel stanchion columns on right & paired support posts beside booth
	for _, sz := range []float64{-1, 1} {
		g.metal.addBox(leftColX, gantryTopY*0.5, sz*colZ, 0.16, gantryTopY, 0.16)
		g.metal.addBox(rightColX, gantryTopY*0.5, sz*colZ, 0.18, gantryTopY, 0.18)
		// Baseplates
		g.metal.addBox(rightColX, apronH+0.03, sz*colZ, 0.36, 0.06, 0.36)
	}
	// Right stanchion cross-bracing
	g.metal.addBeam(mprgtV3(rightColX, apronH+0.5, -colZ), mprgtV3(rightColX, gantryBotY, colZ), 0.07, 0.07)
	g.metal.addBeam(mprgtV3(rightColX, apronH+0.5, colZ), mprgtV3(rightColX, gantryBotY, -colZ), 0.07, 0.07)

	// Overhead steel truss chords & diagonal lattice web
	trussSpan := rightColX - leftColX + 0.40
	trussMidX := (leftColX + rightColX) * 0.5
	for _, sz := range []float64{-1, 1} {
		tz := sz * colZ
		g.metal.addBox(trussMidX, gantryTopY, tz, trussSpan, 0.11, 0.11)
		g.metal.addBox(trussMidX, gantryBotY, tz, trussSpan, 0.11, 0.11)
		bays := 6
		bayW := (rightColX - leftColX) / float64(bays)
		for i := 0; i < bays; i++ {
			x0 := leftColX + float64(i)*bayW
			x1 := x0 + bayW
			if i%2 == 0 {
				g.metal.addBeam(mprgtV3(x0, gantryBotY, tz), mprgtV3(x1, gantryTopY, tz), 0.06, 0.06)
			} else {
				g.metal.addBeam(mprgtV3(x0, gantryTopY, tz), mprgtV3(x1, gantryBotY, tz), 0.06, 0.06)
			}
		}
	}
	// Top and bottom lateral cross-ties connecting front & back chords
	for i := 0; i <= 4; i++ {
		tx := leftColX + (rightColX-leftColX)*float64(i)/4.0
		g.metal.addBox(tx, gantryTopY, 0, 0.08, 0.08, colZ*2.0)
		g.metal.addBox(tx, gantryBotY, 0, 0.08, 0.08, colZ*2.0)
	}

	// Customs signage panel & twin overhead floodlight housings with bright emissive lenses.
	signW := (rightColX - leftColX) * 0.62
	signH := (gantryTopY - gantryBotY) * 0.86
	signY := (gantryTopY + gantryBotY) * 0.5
	g.trim.addBox(trussMidX, signY, colZ+0.09, signW, signH, 0.06)
	g.accentWhite.addBox(trussMidX, signY+signH*0.10, colZ+0.13, signW*0.84, signH*0.22, 0.02)
	g.accentRed.addBox(trussMidX, signY-signH*0.24, colZ+0.13, signW*0.64, signH*0.18, 0.02)

	for _, fx := range []float64{trussMidX - signW*0.44, trussMidX + signW*0.44} {
		g.metal.addBox(fx, gantryBotY-0.12, colZ+0.16, 0.34, 0.16, 0.22)
		g.emissive.addBox(fx, gantryBotY-0.19, colZ+0.17, 0.28, 0.04, 0.16)
	}

	// Motorized barrier pedestal & striped steel drop-arm barrier boom (raises cleanly with openAmt).
	pedX := leftColX + 0.30
	pedZ := 0.0
	pedH := 1.06
	g.hazard.addBox(pedX, apronH+pedH*0.5, pedZ, 0.38, pedH, 0.34)
	g.metal.addBox(pedX, apronH+pedH+0.03, pedZ, 0.42, 0.06, 0.38)
	// Pivot drum on barrier pedestal
	pivotY := apronH + pedH*0.78
	pivot := mprgtV3(pedX, pivotY, pedZ+0.18)
	g.metal.addCylinder(mprgtV3(pedX, pivotY, pedZ+0.10), mprgtV3(pedX, pivotY, pedZ+0.25), 0.11, 0.11, 12)

	// Striped drop-arm barrier boom: 0 = horizontal (0 rad), 1 = raised (84 deg)
	armPitch := openAmt * (math.Pi * 0.467)
	boomLen := (rightColX - pedX) - 0.16
	if boomLen < 1.2 {
		boomLen = 1.2
	}
	stripes := 8
	segLen := boomLen / float64(stripes)
	for i := 0; i < stripes; i++ {
		cx := (float64(i) + 0.5) * segLen
		if i%2 == 0 {
			g.accentRed.addRotZBox(pivot, mprgtV3(cx, 0, 0), segLen*0.99, 0.095, 0.05, armPitch)
		} else {
			g.accentWhite.addRotZBox(pivot, mprgtV3(cx, 0, 0), segLen*0.99, 0.095, 0.05, armPitch)
		}
	}
	// Counterweight tail extending left of the pivot
	g.metal.addRotZBox(pivot, mprgtV3(-0.34, 0, 0), 0.52, 0.12, 0.07, armPitch)
	// Receiving rest fork on the right column
	g.metal.addBox(rightColX-0.18, apronH+(pivotY-apronH)*0.5, pedZ+0.18, 0.09, pivotY-apronH, 0.09)
	g.metal.addBox(rightColX-0.18, pivotY-0.06, pedZ+0.18, 0.16, 0.05, 0.16)

	// Amber warning beacons on barrier pedestal top & guard booth front-right corner.
	for _, bp := range []mprgtVec3{
		mprgtV3(pedX, apronH+pedH+0.10, pedZ),
		mprgtV3(boothX+boothW*0.38, roofY+0.16, boothD*0.36),
	} {
		g.metal.addCylinder(bp.sub(mprgtV3(0, 0.04, 0)), bp.add(mprgtV3(0, 0.02, 0)), 0.075, 0.07, 10)
		g.emissive.addCylinder(bp.add(mprgtV3(0, 0.02, 0)), bp.add(mprgtV3(0, 0.15, 0)), 0.062, 0.058, 10)
		g.emissive.addSphere(bp.add(mprgtV3(0, 0.15, 0)), 0.058, 5, 10)
	}

	// Protective yellow-and-black steel crash bollards guarding the booth and right stanchion.
	bollardPts := [][2]float64{
		{boothX - boothW*0.5 - 0.14, boothD*0.5 + 0.16},
		{boothX + boothW*0.5 + 0.14, boothD*0.5 + 0.16},
		{rightColX, colZ + 0.28},
		{rightColX, -colZ - 0.28},
	}
	for _, pt := range bollardPts {
		g.hazard.addCylinder(mprgtV3(pt[0], apronH, pt[1]), mprgtV3(pt[0], apronH+0.84, pt[1]), 0.085, 0.082, 10)
		g.accentWhite.addCylinder(mprgtV3(pt[0], apronH+0.58, pt[1]), mprgtV3(pt[0], apronH+0.72, pt[1]), 0.087, 0.087, 10)
		g.hazard.addSphere(mprgtV3(pt[0], apronH+0.84, pt[1]), 0.082, 5, 10)
	}
}

func mprgtMaterialsForStyle(style string, openAmt float64) [7]scenemodel.Material {
	switch style {
	case "boardwalk":
		return [7]scenemodel.Material{
			{
				Name:      "piergate_timber",
				BaseColor: math3d.Vec4{X: 0.60, Y: 0.49, Z: 0.37, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
			{
				Name:      "piergate_trim",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.22, Z: 0.38, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.06,
			},
			{
				Name:      "piergate_metal",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.30, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.82,
			},
			{
				Name:      "piergate_accent_red",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.04,
			},
			{
				Name:      "piergate_accent_white",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.92, Z: 0.87, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.02,
			},
			{
				Name:      "piergate_hazard",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.15, Z: 0.20, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.20,
			},
			{
				Name:      "piergate_emissive",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.92, Z: 0.70, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.2, Y: 1.65, Z: 0.78},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		}
	case "customs":
		return [7]scenemodel.Material{
			{
				Name:      "piergate_timber",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.34, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.04,
			},
			{
				Name:      "piergate_trim",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.28, Z: 0.36, W: 1.0},
				Roughness: 0.54,
				Metallic:  0.48,
			},
			{
				Name:      "piergate_metal",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.64, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.84,
			},
			{
				Name:      "piergate_accent_red",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.14, Z: 0.12, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.12,
			},
			{
				Name:      "piergate_accent_white",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.88, Z: 0.86, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.08,
			},
			{
				Name:      "piergate_hazard",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.10, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.22,
			},
			{
				Name:      "piergate_emissive",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.78, Z: 0.28, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.4, Y: 1.45, Z: 0.28},
				Roughness: 0.16,
				Metallic:  0.08,
			},
		}
	default: // marina
		lampEmissive := math3d.Vec3{X: 1.9, Y: 1.45, Z: 0.72}
		if openAmt >= 0.5 {
			lampEmissive = math3d.Vec3{X: 1.45, Y: 1.95, Z: 0.85}
		}
		return [7]scenemodel.Material{
			{
				Name:      "piergate_timber",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.36, Z: 0.28, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			{
				Name:      "piergate_trim",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.34, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.08,
			},
			{
				Name:      "piergate_metal",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.76, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.86,
			},
			{
				Name:      "piergate_accent_red",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.18, Z: 0.14, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.05,
			},
			{
				Name:      "piergate_accent_white",
				BaseColor: math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.95, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.04,
			},
			{
				Name:      "piergate_hazard",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.52,
			},
			{
				Name:      "piergate_emissive",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.74, W: 1.0},
				Emissive:  lampEmissive,
				Roughness: 0.18,
				Metallic:  0.05,
			},
		}
	}
}

func mprgtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}

func mprgtBuildScene(opts mprgtOptions) (*scenemodel.Built, mprgtReport, error) {
	spec, ok := mprgtStyleSpecFor(opts.Style)
	if !ok {
		return nil, mprgtReport{}, fmt.Errorf("gen mesh piergate: unknown style %q", opts.Style)
	}
	w := opts.Width
	if w <= 0 {
		w = spec.defaultWidth
	}
	d := opts.Depth
	if d <= 0 {
		d = spec.defaultDepth
	}
	h := opts.Height
	if h <= 0 {
		h = spec.defaultHeight
	}

	rng := mprgtNewRNG(opts.Seed)
	var geom mprgtGeom

	switch opts.Style {
	case "marina":
		mprgtBuildMarina(&geom, w, d, h, opts.Open, rng)
	case "boardwalk":
		mprgtBuildBoardwalk(&geom, w, d, h, opts.Open, rng)
	case "customs":
		mprgtBuildCustoms(&geom, w, d, h, opts.Open, rng)
	}

	// Ground the entire assembly on y = 0.
	minY := math.Inf(1)
	for _, sm := range geom.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		for _, sm := range geom.all() {
			for i := range sm.positions {
				sm.positions[i].Y = float32(float64(sm.positions[i].Y) - minY)
			}
		}
	}

	mats := mprgtMaterialsForStyle(opts.Style, opts.Open)
	submeshes := geom.all()
	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for i, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mats[i],
		})
		matNames = append(matNames, mats[i].Name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sm.indices) / 3
		for _, v := range sm.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("piergate")
	if err := root.AddChild(node); err != nil {
		return nil, mprgtReport{}, fmt.Errorf("gen mesh piergate: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"piergate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "piergate",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mprgtReport{
		Style:     opts.Style,
		Width:     w,
		Depth:     d,
		Height:    h,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprgtCleanVec3(bMin),
		BoundsMax: mprgtCleanVec3(bMax),
	}
	return built, rep, nil
}
