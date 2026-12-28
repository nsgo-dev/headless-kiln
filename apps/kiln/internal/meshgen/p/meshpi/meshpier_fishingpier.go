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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfprDefaultStyle  = "coastal"
	mfprDefaultScale  = 1.0
	mfprDefaultProps  = true
	mfprDefaultLights = true
	mfprDefaultSeed   = int64(1)
)

// mfprCommand builds the coastal, bait-shack and lake styles of kiln gen mesh pier, the models kiln gen mesh fishingpier made before it was merged into pier.
var mfprCommand = &clikit.Command{
	Name:   "meshpier",
	Define: mfprDefine,
}

type mfprOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Scale  float64
	Props  bool
	Lights bool
	Seed   int64
}

type mfprReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Scale       float64    `json:"scale"`
	Props       bool       `json:"props"`
	Lights      bool       `json:"lights"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfprResult struct {
	clikit.Result
	mfprReport
}

func mfprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		scale   float64
		props   bool
		lights  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfprDefaultStyle, "fishing pier `style`: coastal, boardwalk, or lake")
	fs.Float64Var(&width, "width", 0, "overall pier deck `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall pier `depth` along water in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "deck elevation `height` above base Y=0 in meters (0 uses style default)")
	fs.Float64Var(&scale, "scale", mfprDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&props, "props", mfprDefaultProps, "include fishing props (bait bench, lifebuoy, rope, crates, telescope, or rowboat)")
	fs.BoolVar(&lights, "lit", mfprDefaultLights, "include dock lamp post, overhead string lights, or hanging oil lantern")
	fs.Int64Var(&seed, "seed", mfprDefaultSeed, "deterministic PRNG `seed` for plank weathering and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pier needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if _, ok := mfprStyleSpecFor(style); !ok {
			return clikit.Usagef("-style must be coastal, boardwalk, or lake, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		opts := mfprOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Scale:  scale,
			Props:  props,
			Lights: lights,
			Seed:   seed,
		}

		built, rep, err := mfprBuildScene(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh pier: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh pier: mkdir: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh pier: write %s: %w", outPath, err)
		}
		rep.Output = outPath

		doc := mfprResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpier"},
			mfprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, scale=%.2f, props=%t, lights=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Scale, rep.Props, rep.Lights, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfprStyleSpec struct {
	defaultWidth  float64
	defaultDepth  float64
	defaultHeight float64
}

func mfprStyleSpecFor(style string) (mfprStyleSpec, bool) {
	switch style {
	case "coastal":
		return mfprStyleSpec{defaultWidth: 4.2, defaultDepth: 10.5, defaultHeight: 2.4}, true
	case "boardwalk":
		return mfprStyleSpec{defaultWidth: 6.8, defaultDepth: 11.5, defaultHeight: 2.6}, true
	case "lake":
		return mfprStyleSpec{defaultWidth: 6.4, defaultDepth: 9.5, defaultHeight: 1.65}, true
	default:
		return mfprStyleSpec{}, false
	}
}

type mfprVec3 struct {
	x, y, z float64
}

func mfprV3(x, y, z float64) mfprVec3 { return mfprVec3{x: x, y: y, z: z} }

func (v mfprVec3) add(o mfprVec3) mfprVec3  { return mfprVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mfprVec3) sub(o mfprVec3) mfprVec3  { return mfprVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mfprVec3) scale(s float64) mfprVec3 { return mfprVec3{v.x * s, v.y * s, v.z * s} }
func (v mfprVec3) dot(o mfprVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mfprVec3) cross(o mfprVec3) mfprVec3 {
	return mfprVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mfprVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mfprVec3) norm() mfprVec3 {
	l := v.len()
	if l < 1e-12 {
		return mfprVec3{0, 1, 0}
	}
	return mfprVec3{v.x / l, v.y / l, v.z / l}
}
func mfprLerp3(a, b mfprVec3, t float64) mfprVec3 {
	return mfprVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

// mfprRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mfprRNG struct {
	state uint64
}

func mfprNewRNG(seed int64) *mfprRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mfprRNG{state: s}
}

func (r *mfprRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfprRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mfprRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mfprSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfprSubmesh) addVertex(p, n mfprVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfprSubmesh) addQuad(p0, p1, p2, p3 mfprVec3, u0, v0, u1, v1 float64) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mfprSubmesh) addTri(p0, p1, p2 mfprVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mfprSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad(mfprV3(x0, y0, z1), mfprV3(x1, y0, z1), mfprV3(x1, y1, z1), mfprV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	m.addQuad(mfprV3(x1, y0, z0), mfprV3(x0, y0, z0), mfprV3(x0, y1, z0), mfprV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	m.addQuad(mfprV3(x1, y0, z1), mfprV3(x1, y0, z0), mfprV3(x1, y1, z0), mfprV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	m.addQuad(mfprV3(x0, y0, z0), mfprV3(x0, y0, z1), mfprV3(x0, y1, z1), mfprV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	m.addQuad(mfprV3(x0, y1, z1), mfprV3(x1, y1, z1), mfprV3(x1, y1, z0), mfprV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	m.addQuad(mfprV3(x0, y0, z0), mfprV3(x1, y0, z0), mfprV3(x1, y0, z1), mfprV3(x0, y0, z1), 0, 0, sx, sz)
}

func (m *mfprSubmesh) addRotYBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mfprVec3 {
		return mfprV3(cx+lx*c-lz*s, cy+ly, cz+lx*s+lz*c)
	}
	// +Z
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx, sy)
	// -Z
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx, sy)
	// +X
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz, sy)
	// -X
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz, sy)
	// +Y
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx, sz)
	// -Y
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx, sz)
}

func mfprOrthoBasis(dir mfprVec3) (mfprVec3, mfprVec3) {
	d := dir.norm()
	up := mfprV3(0, 1, 0)
	if math.Abs(d.dot(up)) > 0.94 {
		up = mfprV3(1, 0, 0)
	}
	u := up.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func (m *mfprSubmesh) addBeam(p0, p1 mfprVec3, w, d float64) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || w <= 0 || d <= 0 {
		return
	}
	u, v := mfprOrthoBasis(diff)
	hu := u.scale(w * 0.5)
	hv := v.scale(d * 0.5)

	c0 := p0.sub(hu).sub(hv)
	c1 := p0.add(hu).sub(hv)
	c2 := p0.add(hu).add(hv)
	c3 := p0.sub(hu).add(hv)

	c4 := p1.sub(hu).sub(hv)
	c5 := p1.add(hu).sub(hv)
	c6 := p1.add(hu).add(hv)
	c7 := p1.sub(hu).add(hv)

	m.addQuad(c0, c1, c5, c4, 0, 0, w, length)
	m.addQuad(c1, c2, c6, c5, 0, 0, d, length)
	m.addQuad(c2, c3, c7, c6, 0, 0, w, length)
	m.addQuad(c3, c0, c4, c7, 0, 0, d, length)
	m.addQuad(c3, c2, c1, c0, 0, 0, w, d)
	m.addQuad(c4, c5, c6, c7, 0, 0, w, d)
}

func (m *mfprSubmesh) addCylinder(p0, p1 mfprVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	axis := diff.norm()
	u, v := mfprOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.add(axis.scale(slope)).norm()
		uf := float64(i) / float64(segs)

		m.addVertex(p0.add(radDir.scale(r0)), n, uf, 0)
		m.addVertex(p1.add(radDir.scale(r1)), n, uf, length)
	}

	for i := 0; i < segs; i++ {
		b0 := baseIdx + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.indices = append(m.indices, b0, b1, t1, b0, t1, t0)
	}

	if capBottom && r0 > 1e-6 {
		bn := axis.scale(-1)
		cIdx := m.addVertex(p0, bn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p0.add(radDir.scale(r0)), bn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capTop && r1 > 1e-6 {
		tn := axis
		cIdx := m.addVertex(p1, tn, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.scale(ca).add(v.scale(sa))
			m.addVertex(p1.add(radDir.scale(r1)), tn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (m *mfprSubmesh) addTorusArc(center, axis mfprVec3, majorR, minorR, startAng, endAng float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || endAng <= startAng {
		return
	}
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	ax := axis.norm()
	u, v := mfprOrthoBasis(ax)

	baseIdx := uint32(len(m.positions))
	stride := minorSegs + 1
	for i := 0; i <= majorSegs; i++ {
		t := float64(i) / float64(majorSegs)
		phi := startAng + (endAng-startAng)*t
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(rad.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			s := float64(j) / float64(minorSegs)
			theta := 2.0 * math.Pi * s
			ct, st := math.Cos(theta), math.Sin(theta)
			n := rad.scale(ct).add(ax.scale(st)).norm()
			p := ringCenter.add(n.scale(minorR))
			m.addVertex(p, n, t, s)
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func (m *mfprSubmesh) addSphere(center mfprVec3, radius float64, stacks, slices int) {
	if radius <= 0 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	baseIdx := uint32(len(m.positions))
	stride := slices + 1
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2.0 * math.Pi * u
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			n := mfprV3(nx, ny, nz).norm()
			p := center.add(n.scale(radius))
			m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, c, b, a, d, c)
		}
	}
}

func (m *mfprSubmesh) addTubePath(pts []mfprVec3, radius float64, radialSegs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}
	nPts := len(pts)
	baseIdx := uint32(len(m.positions))
	stride := radialSegs + 1

	var prevU mfprVec3
	for i := 0; i < nPts; i++ {
		var tangent mfprVec3
		switch {
		case i == 0:
			tangent = pts[1].sub(pts[0]).norm()
		case i == nPts-1:
			tangent = pts[nPts-1].sub(pts[nPts-2]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		var u, v mfprVec3
		if i == 0 {
			u, v = mfprOrthoBasis(tangent)
		} else {
			u = prevU.sub(tangent.scale(prevU.dot(tangent)))
			if u.len() < 1e-6 {
				u, v = mfprOrthoBasis(tangent)
			} else {
				u = u.norm()
				v = tangent.cross(u).norm()
			}
		}
		prevU = u

		vf := float64(i) / float64(nPts-1)
		for j := 0; j <= radialSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			n := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
			p := pts[i].add(n.scale(radius))
			m.addVertex(p, n, float64(j)/float64(radialSegs), vf)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.indices = append(m.indices, a, b, c, a, c, d)
		}
	}
}

func (m *mfprSubmesh) addCatenaryCable(p0, p1 mfprVec3, sag, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	pts := make([]mfprVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := mfprLerp3(p0, p1, t)
		p.y -= 4.0 * sag * t * (1.0 - t)
		pts[i] = p
	}
	m.addTubePath(pts, radius, radialSegs)
}

func (m *mfprSubmesh) addRopeCoil(cx, baseY, cz, outerR, ropeR float64, turns int, layers int) {
	if turns < 2 {
		turns = 2
	}
	if layers < 1 {
		layers = 1
	}
	for l := 0; l < layers; l++ {
		layerY := baseY + ropeR + float64(l)*ropeR*1.68
		innerR := outerR * 0.42
		rStep := (outerR - innerR) / float64(turns)
		stepsPerTurn := 14
		totalSteps := turns * stepsPerTurn
		pts := make([]mfprVec3, totalSteps+1)
		for i := 0; i <= totalSteps; i++ {
			t := float64(i) / float64(stepsPerTurn)
			ang := 2.0 * math.Pi * t
			rad := outerR - rStep*t
			if rad < ropeR*1.5 {
				rad = ropeR * 1.5
			}
			pts[i] = mfprV3(cx+rad*math.Cos(ang), layerY, cz+rad*math.Sin(ang))
		}
		m.addTubePath(pts, ropeR, 6)
	}
}

type mfprGeometry struct {
	planks    mfprSubmesh
	pilings   mfprSubmesh
	trim      mfprSubmesh
	rope      mfprSubmesh
	buoyRed   mfprSubmesh
	buoyWhite mfprSubmesh
	metal     mfprSubmesh
	darkMetal mfprSubmesh
	lampGlow  mfprSubmesh
}

// mfprAddPiling adds a heavy round tarred timber piling with a subtle weathered bevel top and waterline collar.
func (g *mfprGeometry) addPiling(x, z, baseY, topY, radius float64, rng *mfprRNG) {
	leanX := rng.rangeF(-0.02, 0.02)
	leanZ := rng.rangeF(-0.02, 0.02)
	p0 := mfprV3(x, baseY, z)
	p1 := mfprV3(x+leanX, topY, z+leanZ)
	g.pilings.addCylinder(p0, p1, radius*1.06, radius*0.95, 12, true, true)
	// Slight chamfered top cap ring.
	capP := mfprV3(x+leanX, topY+0.03, z+leanZ)
	g.pilings.addCylinder(p1, capP, radius*0.95, radius*0.78, 12, false, true)
	// Wet waterline growth collar near lower third.
	collarY := baseY + (topY-baseY)*0.24
	g.pilings.addCylinder(
		mfprV3(x+leanX*0.24, collarY-0.14, z+leanZ*0.24),
		mfprV3(x+leanX*0.24, collarY+0.14, z+leanZ*0.24),
		radius*1.09, radius*1.08, 10, false, false,
	)
}

// mfprAddPlankDeck lays weathered transverse planks across [x0, x1] along [z0, z1] at deckY (top surface).
func (g *mfprGeometry) addPlankDeck(x0, x1, z0, z1, deckY, plankW, plankThick, gap float64, rng *mfprRNG) {
	spanX := x1 - x0
	cx := (x0 + x1) * 0.5
	step := plankW + gap
	for z := z0 + plankW*0.5; z <= z1-plankW*0.25; z += step {
		w := plankW
		if z+w*0.5 > z1 {
			w = (z1 - (z - w*0.5))
			if w < 0.05 {
				break
			}
			z = z1 - w*0.5
		}
		yJitter := rng.rangeF(-0.005, 0.005)
		xJitter := rng.rangeF(-0.012, 0.012)
		g.planks.addBox(cx+xJitter, deckY-plankThick*0.5+yJitter, z, spanX+rng.rangeF(-0.015, 0.015), plankThick, w)
	}
}

// mfprAddCleat adds a galvanized nautical horn cleat bolted to a curb or deck.
func (g *mfprGeometry) addCleat(cx, baseY, cz, yaw, scale float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	dir := mfprV3(c, 0, s)
	// Base plate.
	g.metal.addRotYBox(cx, baseY+0.014*scale, cz, 0.24*scale, 0.028*scale, 0.09*scale, yaw)
	// Two riser necks.
	for _, off := range []float64{-0.055 * scale, 0.055 * scale} {
		p0 := mfprV3(cx+dir.x*off, baseY+0.024*scale, cz+dir.z*off)
		p1 := mfprV3(cx+dir.x*off*0.9, baseY+0.10*scale, cz+dir.z*off*0.9)
		g.metal.addCylinder(p0, p1, 0.024*scale, 0.020*scale, 8, false, true)
	}
	// Double-ended tapered horn bar.
	hornCenter := mfprV3(cx, baseY+0.105*scale, cz)
	g.metal.addCylinder(hornCenter.sub(dir.scale(0.18*scale)), hornCenter, 0.012*scale, 0.026*scale, 8, true, false)
	g.metal.addCylinder(hornCenter, hornCenter.add(dir.scale(0.18*scale)), 0.026*scale, 0.012*scale, 8, false, true)
}

// mfprAddRodHolder adds an angled galvanized fishing-rod holder tube clamped to a railing post.
func (g *mfprGeometry) addRodHolder(postX, mountY, postZ, outwardDirX, outwardDirZ float64) {
	outDir := mfprV3(outwardDirX, 0, outwardDirZ).norm()
	clampP := mfprV3(postX+outDir.x*0.07, mountY, postZ+outDir.z*0.07)
	// Mounting bracket bar.
	g.metal.addBeam(mfprV3(postX, mountY, postZ), clampP, 0.04, 0.04)
	// Angled rod tube tilting outward and upward.
	tubeAxis := mfprV3(outDir.x*0.42, 0.91, outDir.z*0.42).norm()
	p0 := clampP.sub(tubeAxis.scale(0.14))
	p1 := clampP.add(tubeAxis.scale(0.24))
	g.metal.addCylinder(p0, p1, 0.032, 0.035, 10, true, false)
	// Flared top lip ring.
	g.metal.addTorusArc(p1, tubeAxis, 0.035, 0.008, 0, 2.0*math.Pi, 12, 6)
}

// mfprAddLifebuoy adds a classic red-and-white segmented rescue lifebuoy with grab-line rope.
func (g *mfprGeometry) addLifebuoy(center, axis mfprVec3, majorR, minorR float64) {
	// 4 alternating red and white quadrants.
	for q := 0; q < 4; q++ {
		a0 := float64(q) * math.Pi * 0.5
		a1 := float64(q+1) * math.Pi * 0.5
		if q%2 == 0 {
			g.buoyRed.addTorusArc(center, axis, majorR, minorR, a0, a1, 8, 8)
		} else {
			g.buoyWhite.addTorusArc(center, axis, majorR, minorR, a0, a1, 8, 8)
		}
	}
	// Outer grab-line rope ring with 4 lashing bands.
	ax := axis.norm()
	u, v := mfprOrthoBasis(ax)
	pts := make([]mfprVec3, 25)
	for i := 0; i <= 24; i++ {
		ang := 2.0 * math.Pi * float64(i) / 24.0
		sag := 0.025 * math.Abs(math.Sin(ang*2.0))
		rad := majorR + minorR + 0.018 + sag
		pts[i] = center.add(u.scale(math.Cos(ang) * rad)).add(v.scale(math.Sin(ang) * rad))
	}
	g.rope.addTubePath(pts, 0.011, 5)
}

// mfprAddFishCrate adds a slatted wooden fish/tackle crate resting on baseY.
func (g *mfprGeometry) addFishCrate(cx, baseY, cz, w, h, d, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) mfprVec3 {
		return mfprV3(cx+lx*c-lz*s, baseY+ly, cz+lx*s+lz*c)
	}
	// Bottom boards.
	g.trim.addRotYBox(cx, baseY+0.015, cz, w-0.02, 0.03, d-0.02, yaw)
	// Four corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p := toWorld(sx*(w*0.5-0.025), h*0.5, sz*(d*0.5-0.025))
			g.trim.addRotYBox(p.x, p.y, p.z, 0.045, h, 0.045, yaw)
		}
	}
	// Horizontal side slats (3 rows).
	for row := 0; row < 3; row++ {
		ry := 0.07 + float64(row)*(h-0.11)/2.0
		slatH := (h - 0.14) / 3.0
		if slatH < 0.045 {
			slatH = 0.045
		}
		for _, sz := range []float64{-1, 1} {
			p := toWorld(0, ry, sz*(d*0.5-0.012))
			g.trim.addRotYBox(p.x, p.y, p.z, w, slatH, 0.022, yaw)
		}
		for _, sx := range []float64{-1, 1} {
			p := toWorld(sx*(w*0.5-0.012), ry, 0)
			g.trim.addRotYBox(p.x, p.y, p.z, 0.022, slatH, d-0.04, yaw)
		}
	}
	// Rope carry handles on ends.
	for _, sx := range []float64{-1, 1} {
		p0 := toWorld(sx*(w*0.5+0.015), h*0.72, -d*0.18)
		p1 := toWorld(sx*(w*0.5+0.015), h*0.72, d*0.18)
		g.rope.addCatenaryCable(p0, p1, 0.045, 0.011, 6, 5)
	}
}

// mfprAddBaitBench adds a slatted wooden bait-cutting bench with splash rim, bucket, and metal knife.
func (g *mfprGeometry) addBaitBench(cx, baseY, cz, length, depth, height, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) mfprVec3 {
		return mfprV3(cx+lx*c-lz*s, baseY+ly, cz+lx*s+lz*c)
	}
	// Four timber legs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p := toWorld(sx*(length*0.5-0.06), height*0.5, sz*(depth*0.5-0.06))
			g.trim.addRotYBox(p.x, p.y, p.z, 0.08, height, 0.08, yaw)
		}
	}
	// Lower slatted shelf.
	shelfY := height * 0.28
	for i := 0; i < 4; i++ {
		lz := -depth*0.36 + float64(i)*(depth*0.72/3.0)
		p := toWorld(0, shelfY, lz)
		g.trim.addRotYBox(p.x, p.y, p.z, length-0.14, 0.028, depth*0.16, yaw)
	}
	// Thick tabletop cutting board.
	topP := toWorld(0, height+0.025, 0)
	g.planks.addRotYBox(topP.x, topP.y, topP.z, length, 0.05, depth, yaw)
	// Raised back and side splash guards.
	backP := toWorld(0, height+0.11, -depth*0.5+0.02)
	g.trim.addRotYBox(backP.x, backP.y, backP.z, length, 0.14, 0.035, yaw)
	for _, sx := range []float64{-1, 1} {
		sideP := toWorld(sx*(length*0.5-0.02), height+0.095, 0)
		g.trim.addRotYBox(sideP.x, sideP.y, sideP.z, 0.035, 0.11, depth-0.04, yaw)
	}
	// Bait knife resting on cutting board.
	bladeP := toWorld(0.18, height+0.058, 0.05)
	g.metal.addRotYBox(bladeP.x, bladeP.y, bladeP.z, 0.22, 0.008, 0.038, yaw+0.25)
	handleP := toWorld(0.02, height+0.062, 0.01)
	g.pilings.addRotYBox(handleP.x, handleP.y, handleP.z, 0.11, 0.022, 0.028, yaw+0.25)
	// Galvanized bait bucket sitting on the lower shelf.
	bBase := toWorld(-length*0.24, shelfY+0.015, 0)
	bTop := toWorld(-length*0.24, shelfY+0.30, 0)
	g.metal.addCylinder(bBase, bTop, 0.11, 0.14, 12, true, true)
}

// mfprAddDockLampPost adds a coastal dock lamp post with bracket arm, tiered hood, cage, and emissive globe.
func (g *mfprGeometry) addDockLampPost(x, baseY, z, postH, armDirX, armDirZ float64) {
	dir := mfprV3(armDirX, 0, armDirZ).norm()
	// Base flange and tapered dark iron/timber post.
	g.darkMetal.addCylinder(mfprV3(x, baseY, z), mfprV3(x, baseY+0.18, z), 0.14, 0.10, 10, true, true)
	g.darkMetal.addCylinder(mfprV3(x, baseY+0.16, z), mfprV3(x, baseY+postH, z), 0.075, 0.052, 10, false, true)
	// Post finial ball.
	g.darkMetal.addSphere(mfprV3(x, baseY+postH+0.06, z), 0.065, 6, 8)
	// Bracket arm + diagonal scroll brace.
	armY := baseY + postH - 0.12
	armEnd := mfprV3(x+dir.x*0.58, armY, z+dir.z*0.58)
	g.darkMetal.addBeam(mfprV3(x, armY, z), armEnd, 0.045, 0.045)
	g.darkMetal.addBeam(mfprV3(x, armY-0.42, z), mfprV3(x+dir.x*0.42, armY-0.02, z+dir.z*0.42), 0.032, 0.032)
	// Tiered lantern hood.
	hoodTop := armEnd.add(mfprV3(0, -0.02, 0))
	hoodBot := armEnd.add(mfprV3(0, -0.16, 0))
	g.darkMetal.addCylinder(hoodBot, hoodTop, 0.20, 0.055, 12, true, true)
	// Warm emissive lantern globe.
	globeCenter := hoodBot.add(mfprV3(0, -0.13, 0))
	g.lampGlow.addSphere(globeCenter, 0.115, 8, 12)
	// Protective metal cage ribs and bottom ring.
	cageBot := globeCenter.add(mfprV3(0, -0.13, 0))
	g.darkMetal.addTorusArc(cageBot, mfprV3(0, 1, 0), 0.11, 0.012, 0, 2.0*math.Pi, 12, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		rx, rz := math.Cos(ang)*0.125, math.Sin(ang)*0.125
		g.darkMetal.addBeam(
			hoodBot.add(mfprV3(rx*1.1, 0, rz*1.1)),
			cageBot.add(mfprV3(rx*0.88, 0, rz*0.88)),
			0.014, 0.014,
		)
	}
}

// mfprAddPierBench adds a seaside slatted wooden bench with galvanized iron leg frames.
func (g *mfprGeometry) addPierBench(cx, baseY, cz, length, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) mfprVec3 {
		return mfprV3(cx+lx*c-lz*s, baseY+ly, cz+lx*s+lz*c)
	}
	seatY := 0.44
	// Two iron leg frames.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (length*0.5 - 0.16)
		// Front and back legs.
		g.darkMetal.addBeam(toWorld(lx, 0, 0.22), toWorld(lx, seatY, 0.20), 0.045, 0.045)
		g.darkMetal.addBeam(toWorld(lx, 0, -0.22), toWorld(lx, seatY+0.44, -0.26), 0.045, 0.045)
		// Seat support bar & armrest.
		g.darkMetal.addBeam(toWorld(lx, seatY, 0.22), toWorld(lx, seatY, -0.22), 0.04, 0.04)
		g.darkMetal.addBeam(toWorld(lx, seatY+0.20, 0.18), toWorld(lx, seatY+0.20, -0.22), 0.032, 0.032)
		g.darkMetal.addBeam(toWorld(lx, seatY, 0.18), toWorld(lx, seatY+0.20, 0.18), 0.032, 0.032)
	}
	// 4 seat slats.
	for i := 0; i < 4; i++ {
		lz := -0.16 + float64(i)*0.115
		p := toWorld(0, seatY+0.025, lz)
		g.trim.addRotYBox(p.x, p.y, p.z, length, 0.032, 0.085, yaw)
	}
	// 3 backrest slats.
	for i := 0; i < 3; i++ {
		ly := seatY + 0.14 + float64(i)*0.125
		lz := -0.21 - float64(i)*0.022
		p := toWorld(0, ly, lz)
		g.trim.addRotYBox(p.x, p.y, p.z, length, 0.085, 0.030, yaw)
	}
}

// mfprAddTelescopeViewer adds a coin-operated coastal boardwalk binocular viewer post.
func (g *mfprGeometry) addTelescopeViewer(cx, baseY, cz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	fwd := mfprV3(c, 0, s)
	side := mfprV3(-s, 0, c)

	// Circular base plate + tapered column + coin box.
	g.darkMetal.addCylinder(mfprV3(cx, baseY, cz), mfprV3(cx, baseY+0.06, cz), 0.22, 0.18, 12, true, true)
	g.metal.addCylinder(mfprV3(cx, baseY+0.05, cz), mfprV3(cx, baseY+1.26, cz), 0.075, 0.055, 12, false, true)
	// Coin-slot collar box.
	g.darkMetal.addRotYBox(cx, baseY+0.88, cz, 0.16, 0.22, 0.14, yaw)
	// Pivot yoke.
	yokeY := baseY + 1.32
	g.darkMetal.addCylinder(mfprV3(cx, baseY+1.24, cz), mfprV3(cx, yokeY+0.06, cz), 0.065, 0.065, 10, true, true)
	// Dual binocular barrels angled slightly upward toward the horizon.
	aim := mfprV3(fwd.x*0.98, 0.18, fwd.z*0.98).norm()
	headCenter := mfprV3(cx, yokeY+0.11, cz)
	for _, off := range []float64{-0.065, 0.065} {
		bc := headCenter.add(side.scale(off))
		pBack := bc.sub(aim.scale(0.18))
		pFront := bc.add(aim.scale(0.24))
		g.metal.addCylinder(pBack, pFront, 0.046, 0.062, 12, true, true)
		// Dark eyepiece cup & front lens hood rim.
		g.darkMetal.addCylinder(pBack.sub(aim.scale(0.04)), pBack, 0.028, 0.036, 10, true, true)
		g.darkMetal.addTorusArc(pFront, aim, 0.060, 0.010, 0, 2.0*math.Pi, 12, 6)
	}
	// Bridge bar joining twin barrels.
	g.darkMetal.addRotYBox(headCenter.x, headCenter.y, headCenter.z, 0.20, 0.07, 0.14, yaw)
}

// mfprAddUpturnedRowboat adds an upturned rustic wooden clinker rowboat resting on baseY with two oars beside it.
func (g *mfprGeometry) addUpturnedRowboat(cx, baseY, cz, length, beam, hullH, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) mfprVec3 {
		return mfprV3(cx+lx*c-lz*s, baseY+ly, cz+lx*s+lz*c)
	}

	stations := 12
	crossSegs := 10
	// Build outer shell of upturned hull: gunwales rest at ly=0, keel ridge peaks at ly=hullH.
	grid := make([][]mfprVec3, stations+1)
	for i := 0; i <= stations; i++ {
		u := float64(i) / float64(stations) // 0=stern, 1=bow
		lz := (u - 0.5) * length
		// Boat beam taper: fuller aft, sharper bow.
		var wFactor float64
		if u < 0.25 {
			wFactor = 0.52 + 0.48*math.Sin((u/0.25)*math.Pi*0.5)
		} else {
			t := (u - 0.25) / 0.75
			wFactor = math.Pow(math.Cos(t*math.Pi*0.5), 0.72)
		}
		if wFactor < 0.04 {
			wFactor = 0.04
		}
		halfW := beam * 0.5 * wFactor
		// Slight rocker curve along keel height.
		localH := hullH * (0.82 + 0.18*math.Sin(u*math.Pi))

		row := make([]mfprVec3, crossSegs+1)
		for j := 0; j <= crossSegs; j++ {
			v := float64(j) / float64(crossSegs) // 0=port gunwale, 0.5=keel, 1=starboard gunwale
			ang := math.Pi * v
			lx := -halfW * math.Cos(ang)
			ly := localH * math.Pow(math.Sin(ang), 0.85)
			row[j] = toWorld(lx, ly, lz)
		}
		grid[i] = row
	}

	for i := 0; i < stations; i++ {
		u0 := float64(i) / float64(stations)
		u1 := float64(i+1) / float64(stations)
		for j := 0; j < crossSegs; j++ {
			v0 := float64(j) / float64(crossSegs)
			v1 := float64(j+1) / float64(crossSegs)
			// Outward-facing normals on upturned hull.
			g.trim.addQuad(grid[i][j+1], grid[i][j], grid[i+1][j], grid[i+1][j+1], u1*3, v0*2, u0*3, v1*2)
		}
	}

	// Stern transom flat cap.
	sternCenter := toWorld(0, hullH*0.28, -length*0.5)
	for j := 0; j < crossSegs; j++ {
		g.trim.addTri(sternCenter, grid[0][j], grid[0][j+1], 0.5, 0.5, 0, 0, 1, 0)
	}

	// External keel spine along the top of the upturned boat.
	keelPts := make([]mfprVec3, stations+1)
	for i := 0; i <= stations; i++ {
		keelPts[i] = grid[i][crossSegs/2].add(mfprV3(0, 0.025, 0))
	}
	g.pilings.addTubePath(keelPts, 0.032, 6)

	// Gunwale trim rails resting on the deck.
	portPts := make([]mfprVec3, stations+1)
	stbdPts := make([]mfprVec3, stations+1)
	for i := 0; i <= stations; i++ {
		portPts[i] = grid[i][0].add(mfprV3(0, 0.02, 0))
		stbdPts[i] = grid[i][crossSegs].add(mfprV3(0, 0.02, 0))
	}
	g.pilings.addTubePath(portPts, 0.028, 6)
	g.pilings.addTubePath(stbdPts, 0.028, 6)

	// Pair of wooden oars resting alongside the boat.
	for k, sideOff := range []float64{beam*0.5 + 0.14, beam*0.5 + 0.25} {
		zShift := float64(k) * 0.16
		p0 := toWorld(sideOff, 0.025, -length*0.42+zShift)
		p1 := toWorld(sideOff, 0.025, length*0.28+zShift)
		g.planks.addCylinder(p0, p1, 0.020, 0.018, 8, true, true)
		bladeP := toWorld(sideOff, 0.020, length*0.40+zShift)
		g.planks.addRotYBox(bladeP.x, bladeP.y, bladeP.z, 0.11, 0.016, 0.44, yaw)
	}
}

// mfprAddCoolerBox adds a red-and-white insulated fishing cooler box with lid and metal latch.
func (g *mfprGeometry) addCoolerBox(cx, baseY, cz, w, h, d, yaw float64) {
	bodyH := h * 0.78
	lidH := h * 0.22
	g.buoyRed.addRotYBox(cx, baseY+bodyH*0.5, cz, w, bodyH, d, yaw)
	g.buoyWhite.addRotYBox(cx, baseY+bodyH+lidH*0.5, cz, w+0.02, lidH, d+0.02, yaw)
	c, s := math.Cos(yaw), math.Sin(yaw)
	// Front latch.
	latchX := cx - s*(d*0.5+0.012)
	latchZ := cz + c*(d*0.5+0.012)
	g.metal.addRotYBox(latchX, baseY+bodyH, latchZ, 0.07, 0.06, 0.02, yaw)
	// Side handles.
	for _, sx := range []float64{-1, 1} {
		hx := cx + c*(sx*(w*0.5+0.015))
		hz := cz + s*(sx*(w*0.5+0.015))
		g.buoyWhite.addRotYBox(hx, baseY+bodyH*0.65, hz, 0.03, 0.04, d*0.36, yaw)
	}
}

// mfprAddHangingOilLantern adds a rustic cedar post with cantilevered arm and glowing oil lantern.
func (g *mfprGeometry) addHangingOilLantern(x, baseY, z, postH, armDirX, armDirZ float64) {
	dir := mfprV3(armDirX, 0, armDirZ).norm()
	// Rustic cedar vertical post.
	g.pilings.addCylinder(mfprV3(x, baseY, z), mfprV3(x, baseY+postH, z), 0.085, 0.072, 10, true, true)
	// Cantilevered horizontal timber arm & diagonal brace.
	armY := baseY + postH - 0.14
	armTip := mfprV3(x+dir.x*0.62, armY, z+dir.z*0.62)
	g.trim.addBeam(mfprV3(x-dir.x*0.14, armY, z-dir.z*0.14), armTip, 0.075, 0.075)
	g.trim.addBeam(mfprV3(x, armY-0.46, z), mfprV3(x+dir.x*0.40, armY-0.02, z+dir.z*0.40), 0.055, 0.055)
	// Hanging metal hook/chain.
	hangX, hangZ := x+dir.x*0.52, z+dir.z*0.52
	g.darkMetal.addCylinder(mfprV3(hangX, armY-0.02, hangZ), mfprV3(hangX, armY-0.24, hangZ), 0.010, 0.010, 6, true, true)
	// Oil lantern body: conical cap, glowing glass chimney, oil reservoir base, and side bail tubes.
	capTop := mfprV3(hangX, armY-0.24, hangZ)
	capBot := mfprV3(hangX, armY-0.34, hangZ)
	g.darkMetal.addCylinder(capBot, capTop, 0.115, 0.032, 10, true, true)
	glassBot := mfprV3(hangX, armY-0.52, hangZ)
	g.lampGlow.addCylinder(glassBot, capBot, 0.068, 0.072, 10, true, true)
	resBot := mfprV3(hangX, armY-0.61, hangZ)
	g.darkMetal.addCylinder(resBot, glassBot, 0.105, 0.082, 10, true, true)
	// Side air-draft tubes.
	side := mfprV3(-dir.z, 0, dir.x)
	for _, sgn := range []float64{-1, 1} {
		off := side.scale(sgn * 0.095)
		g.darkMetal.addBeam(resBot.add(mfprV3(0, 0.06, 0)).add(off), capBot.add(off.scale(0.85)), 0.014, 0.014)
	}
}

// mfprBuildCoastal constructs a weathered coastal ocean fishing pier section on heavy tarred pilings.
func mfprBuildCoastal(g *mfprGeometry, width, depth, height float64, props, lights bool, rng *mfprRNG) {
	halfW := width * 0.5
	halfD := depth * 0.5
	deckThick := 0.075
	stringerH := 0.22
	capH := 0.24
	pilingR := 0.17

	// Number of piling bents along depth.
	bents := int(math.Round(depth/2.6)) + 1
	if bents < 3 {
		bents = 3
	}
	if bents > 10 {
		bents = 10
	}

	pilingTopY := height - deckThick - stringerH - capH*0.5
	if pilingTopY < 0.5 {
		pilingTopY = 0.5
	}
	braceLowY := height * 0.22
	braceHighY := pilingTopY - 0.18

	// Piling bents, pile caps, and X cross-bracing.
	pilingX := []float64{-halfW + 0.34, halfW - 0.34}
	if width >= 5.0 {
		pilingX = []float64{-halfW + 0.34, 0, halfW - 0.34}
	}
	bentZ := make([]float64, bents)
	for i := 0; i < bents; i++ {
		z := -halfD + 0.55 + float64(i)*(depth-1.10)/float64(bents-1)
		bentZ[i] = z
		for _, px := range pilingX {
			g.addPiling(px, z, 0, pilingTopY+0.12, pilingR, rng)
		}
		// Transverse heavy pile cap timber beam.
		capY := height - deckThick - stringerH - capH*0.5
		g.pilings.addBox(0, capY, z, width+0.12, capH, 0.26)
		// Diagonal X-bracing between outer pilings.
		if braceHighY > braceLowY+0.35 {
			lx, rx := pilingX[0], pilingX[len(pilingX)-1]
			g.pilings.addBeam(mfprV3(lx, braceLowY, z+0.14), mfprV3(rx, braceHighY, z+0.14), 0.11, 0.08)
			g.pilings.addBeam(mfprV3(rx, braceLowY, z-0.14), mfprV3(lx, braceHighY, z-0.14), 0.11, 0.08)
		}
	}

	// Longitudinal stringers under the deck planks.
	stringerCount := int(math.Max(3, math.Round(width/1.05)+1))
	stringerY := height - deckThick - stringerH*0.5
	for i := 0; i < stringerCount; i++ {
		sx := -halfW + 0.28 + float64(i)*(width-0.56)/float64(stringerCount-1)
		g.pilings.addBox(sx, stringerY, 0, 0.15, stringerH, depth-0.18)
	}

	// Longitudinal knee braces between bents on outer pilings.
	for i := 0; i < bents-1; i++ {
		zMid := (bentZ[i] + bentZ[i+1]) * 0.5
		for _, sx := range []float64{pilingX[0], pilingX[len(pilingX)-1]} {
			g.pilings.addBeam(mfprV3(sx, braceLowY+0.25, bentZ[i]), mfprV3(sx, pilingTopY-0.1, zMid), 0.09, 0.09)
			g.pilings.addBeam(mfprV3(sx, braceLowY+0.25, bentZ[i+1]), mfprV3(sx, pilingTopY-0.1, zMid), 0.09, 0.09)
		}
	}

	// Salt-bleached transverse planked deck walkway.
	g.addPlankDeck(-halfW, halfW, -halfD, halfD, height, 0.22, deckThick, 0.025, rng)

	// Side bullnose curb timbers (wheel guards).
	for _, sx := range []float64{-1, 1} {
		g.trim.addBox(sx*(halfW-0.10), height+0.055, 0, 0.16, 0.11, depth-0.08)
	}
	// Seaward end curb.
	g.trim.addBox(0, height+0.055, halfD-0.10, width-0.16, 0.11, 0.16)

	// Wooden side railings with posts, top cap rail, mid rail, and fishing-rod holder tubes.
	railH := 1.06
	railPosts := bents
	for _, sx := range []float64{-1, 1} {
		rx := sx * (halfW - 0.12)
		for i := 0; i < railPosts; i++ {
			rz := bentZ[i]
			g.trim.addBox(rx, height+railH*0.5, rz, 0.13, railH, 0.13)
			// Galvanized post base bracket.
			g.metal.addBox(rx, height+0.12, rz, 0.155, 0.06, 0.155)
			// Built-in angled fishing-rod holder tubes on alternating posts.
			if i%2 == 1 || i == railPosts-1 {
				g.addRodHolder(rx, height+railH*0.66, rz, sx, 0)
			}
		}
		// Top hand-rest cap rail & mid rail.
		g.trim.addBox(rx, height+railH+0.03, 0, 0.18, 0.065, depth-0.40)
		g.trim.addBox(rx, height+railH*0.52, 0, 0.09, 0.08, depth-0.44)
	}
	// Seaward end railing across +Z.
	g.trim.addBox(0, height+railH+0.03, halfD-0.12, width-0.10, 0.065, 0.18)
	g.trim.addBox(0, height+railH*0.52, halfD-0.12, width-0.16, 0.08, 0.09)
	g.addRodHolder(-halfW*0.35, height+railH*0.66, halfD-0.12, 0, 1)
	g.addRodHolder(halfW*0.35, height+railH*0.66, halfD-0.12, 0, 1)

	// Corner mooring bollards rising slightly above the deck at seaward corners.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (halfW + 0.10)
		bz := halfD - 0.25
		g.addPiling(bx, bz, 0, height+0.55, 0.19, rng)
		// Rope wraps around the mooring bollard.
		g.addRopeCoilOnPost(bx, height+0.14, bz, 0.20, 0.022, 4)
	}

	// Galvanized mooring cleats bolted along side curbs.
	for _, zPos := range []float64{-halfD * 0.45, halfD * 0.30} {
		g.addCleat(-halfW+0.10, height+0.11, zPos, math.Pi*0.5, 1.0)
		g.addCleat(halfW-0.10, height+0.11, zPos, math.Pi*0.5, 1.0)
	}

	if props {
		// Slatted bait-cutting bench on the starboard (+X) side.
		benchLen := math.Min(1.65, depth*0.24)
		g.addBaitBench(halfW-0.56, height, -halfD*0.10, benchLen, 0.68, 0.86, math.Pi*0.5)

		// Wooden fish crate sitting beside the bait bench.
		g.addFishCrate(halfW-0.55, height, halfD*0.20, 0.64, 0.40, 0.44, rng.rangeF(-0.18, 0.18))

		// Coiled mooring rope on the port (-X) side near a cleat.
		g.rope.addRopeCoil(-halfW+0.68, height, halfD*0.32, 0.34, 0.024, 4, 2)

		// Red-and-white lifebuoy mounted on a port railing post.
		buoyZ := bentZ[len(bentZ)/2]
		g.addLifebuoy(mfprV3(-halfW+0.25, height+0.62, buoyZ), mfprV3(1, 0, 0), 0.32, 0.075)
	}

	if lights {
		// Warm dock lamp post near the seaward port corner.
		g.addDockLampPost(-halfW+0.24, height, halfD-0.75, 2.85, 0.85, -0.25)
	}
}

func (g *mfprGeometry) addRopeCoilOnPost(cx, baseY, cz, postR, ropeR float64, wraps int) {
	stepsPerTurn := 14
	total := wraps * stepsPerTurn
	pts := make([]mfprVec3, total+1)
	for i := 0; i <= total; i++ {
		t := float64(i) / float64(stepsPerTurn)
		ang := 2.0 * math.Pi * t
		rad := postR + ropeR*0.95
		pts[i] = mfprV3(cx+rad*math.Cos(ang), baseY+t*ropeR*2.05, cz+rad*math.Sin(ang))
	}
	g.rope.addTubePath(pts, ropeR, 6)
}

// mfprBuildBoardwalk constructs a grand seaside boardwalk pier head with timber bait-shack awning, bench, telescope, and string lights.
func mfprBuildBoardwalk(g *mfprGeometry, width, depth, height float64, props, lights bool, rng *mfprRNG) {
	halfW := width * 0.5
	halfD := depth * 0.5
	deckThick := 0.08
	stringerH := 0.24
	capH := 0.26
	pilingR := 0.18

	// Approach walkway occupies back 42% of depth, widening into grand pier head platform in front 58%.
	approachW := math.Max(3.2, width*0.56)
	halfAppW := approachW * 0.5
	splitZ := -halfD + depth*0.42

	pilingTopY := height - deckThick - stringerH - capH*0.5
	if pilingTopY < 0.5 {
		pilingTopY = 0.5
	}
	braceLowY := height * 0.24
	braceHighY := pilingTopY - 0.18

	// Approach bents (2 bents).
	appBents := []float64{-halfD + 0.55, splitZ - 0.35}
	for _, z := range appBents {
		xs := []float64{-halfAppW + 0.36, 0, halfAppW - 0.36}
		for _, px := range xs {
			g.addPiling(px, z, 0, pilingTopY+0.12, pilingR, rng)
		}
		g.pilings.addBox(0, pilingTopY, z, approachW+0.14, capH, 0.26)
		if braceHighY > braceLowY+0.35 {
			g.pilings.addBeam(mfprV3(xs[0], braceLowY, z+0.14), mfprV3(xs[2], braceHighY, z+0.14), 0.11, 0.08)
			g.pilings.addBeam(mfprV3(xs[2], braceLowY, z-0.14), mfprV3(xs[0], braceHighY, z-0.14), 0.11, 0.08)
		}
	}

	// Pier head bents (3 bents across full width).
	headBents := []float64{splitZ + 0.45, (splitZ + halfD) * 0.5, halfD - 0.55}
	headXs := []float64{-halfW + 0.42, -halfW * 0.34, halfW * 0.34, halfW - 0.42}
	for _, z := range headBents {
		for _, px := range headXs {
			g.addPiling(px, z, 0, pilingTopY+0.12, pilingR, rng)
		}
		g.pilings.addBox(0, pilingTopY, z, width+0.16, capH, 0.28)
		if braceHighY > braceLowY+0.35 {
			for k := 0; k < len(headXs)-1; k++ {
				g.pilings.addBeam(mfprV3(headXs[k], braceLowY, z+0.15), mfprV3(headXs[k+1], braceHighY, z+0.15), 0.10, 0.08)
				g.pilings.addBeam(mfprV3(headXs[k+1], braceLowY, z-0.15), mfprV3(headXs[k], braceHighY, z-0.15), 0.10, 0.08)
			}
		}
	}

	// Longitudinal stringers under approach and pier head.
	stringerY := height - deckThick - stringerH*0.5
	for i := 0; i < 4; i++ {
		sx := -halfAppW + 0.30 + float64(i)*(approachW-0.60)/3.0
		g.pilings.addBox(sx, stringerY, (-halfD+splitZ)*0.5, 0.16, stringerH, splitZ+halfD)
	}
	for i := 0; i < 6; i++ {
		sx := -halfW + 0.32 + float64(i)*(width-0.64)/5.0
		g.pilings.addBox(sx, stringerY, (splitZ+halfD)*0.5, 0.16, stringerH, halfD-splitZ)
	}

	// Planked deck surfaces.
	g.addPlankDeck(-halfAppW, halfAppW, -halfD, splitZ, height, 0.22, deckThick, 0.022, rng)
	g.addPlankDeck(-halfW, halfW, splitZ, halfD, height, 0.22, deckThick, 0.022, rng)

	// Perimeter bullnose curbs & ornamental railings.
	railH := 1.08
	// Approach side railings.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (halfAppW - 0.12)
		g.trim.addBox(rx, height+0.055, (-halfD+splitZ)*0.5, 0.16, 0.11, splitZ+halfD)
		g.trim.addBox(rx, height+railH+0.03, (-halfD+splitZ)*0.5, 0.18, 0.065, splitZ+halfD)
		g.trim.addBox(rx, height+railH*0.50, (-halfD+splitZ)*0.5, 0.09, 0.08, splitZ+halfD)
		for _, pz := range []float64{-halfD + 0.20, (-halfD + splitZ) * 0.5, splitZ - 0.08} {
			g.trim.addBox(rx, height+railH*0.5, pz, 0.14, railH, 0.14)
		}
		// Wing return railings from approach to pier head corners.
		wingMidX := sx * (halfAppW + halfW) * 0.5
		wingLen := halfW - halfAppW
		g.trim.addBox(wingMidX, height+0.055, splitZ+0.10, wingLen, 0.11, 0.16)
		g.trim.addBox(wingMidX, height+railH+0.03, splitZ+0.10, wingLen, 0.065, 0.18)
		g.trim.addBox(wingMidX, height+railH*0.50, splitZ+0.10, wingLen, 0.08, 0.09)
	}

	// Pier head outer side & seaward railings with balusters.
	headDepth := halfD - splitZ
	headMidZ := (splitZ + halfD) * 0.5
	for _, sx := range []float64{-1, 1} {
		rx := sx * (halfW - 0.12)
		g.trim.addBox(rx, height+0.055, headMidZ, 0.16, 0.11, headDepth)
		g.trim.addBox(rx, height+railH+0.03, headMidZ, 0.18, 0.065, headDepth)
		g.trim.addBox(rx, height+railH*0.50, headMidZ, 0.09, 0.08, headDepth)
		for i := 0; i < 4; i++ {
			pz := splitZ + 0.15 + float64(i)*(headDepth-0.30)/3.0
			g.trim.addBox(rx, height+railH*0.5, pz, 0.14, railH, 0.14)
		}
	}
	// Seaward railing (+Z).
	g.trim.addBox(0, height+0.055, halfD-0.12, width-0.10, 0.11, 0.16)
	g.trim.addBox(0, height+railH+0.03, halfD-0.12, width-0.08, 0.065, 0.18)
	g.trim.addBox(0, height+railH*0.50, halfD-0.12, width-0.14, 0.08, 0.09)
	for i := 0; i < 5; i++ {
		px := -halfW + 0.14 + float64(i)*(width-0.28)/4.0
		g.trim.addBox(px, height+railH*0.5, halfD-0.12, 0.14, railH, 0.14)
	}

	// Heavy corner fender dolphins (3-piling clusters lashed with rope at seaward corners).
	for _, sx := range []float64{-1, 1} {
		dx := sx * (halfW + 0.24)
		dz := halfD + 0.08
		g.addPiling(dx, dz, 0, height+0.80, 0.17, rng)
		g.addPiling(dx-sx*0.24, dz+0.18, 0, height+0.68, 0.15, rng)
		g.addPiling(dx+sx*0.10, dz-0.26, 0, height+0.72, 0.15, rng)
		g.addRopeCoilOnPost(dx, height+0.22, dz, 0.26, 0.026, 4)
	}

	// Timber gazebo / bait-shack awning pavilion on the port (-X) side of the pier head.
	shackW := math.Min(2.5, width*0.38)
	shackD := math.Min(2.9, headDepth*0.52)
	shackCX := -halfW + 0.38 + shackW*0.5
	shackCZ := splitZ + 0.48 + shackD*0.5
	eaveY := height + 2.45
	ridgeY := eaveY + 0.85

	// 4 heavy pavilion posts + diagonal knee braces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := shackCX + sx*(shackW*0.5-0.09)
			pz := shackCZ + sz*(shackD*0.5-0.09)
			g.trim.addBox(px, height+(eaveY-height)*0.5, pz, 0.16, eaveY-height, 0.16)
			g.trim.addBeam(mfprV3(px, eaveY-0.55, pz), mfprV3(px-sx*0.48, eaveY-0.05, pz), 0.09, 0.09)
			g.trim.addBeam(mfprV3(px, eaveY-0.55, pz), mfprV3(px, eaveY-0.05, pz-sz*0.48), 0.09, 0.09)
		}
	}
	// Top perimeter header beams.
	for _, sz := range []float64{-1, 1} {
		g.trim.addBox(shackCX, eaveY-0.08, shackCZ+sz*(shackD*0.5-0.09), shackW+0.16, 0.16, 0.14)
	}
	for _, sx := range []float64{-1, 1} {
		g.trim.addBox(shackCX+sx*(shackW*0.5-0.09), eaveY-0.08, shackCZ, 0.14, 0.16, shackD+0.16)
	}

	// Bait counter wainscoting along the inner (+X) & back (-Z) sides of the shack.
	counterH := 0.98
	g.trim.addBox(shackCX+shackW*0.5-0.12, height+counterH*0.5, shackCZ, 0.12, counterH, shackD-0.24)
	g.planks.addBox(shackCX+shackW*0.5-0.08, height+counterH+0.03, shackCZ, 0.48, 0.06, shackD-0.10)
	g.trim.addBox(shackCX, height+counterH*0.5, shackCZ-shackD*0.5+0.12, shackW-0.24, counterH, 0.12)

	// Gabled striped coastal awning roof (alternating red & white panels along Z).
	overhang := 0.34
	roofW := shackW + overhang*2
	roofD := shackD + overhang*2
	stripes := 6
	stripeD := roofD / float64(stripes)
	for i := 0; i < stripes; i++ {
		sz0 := shackCZ - roofD*0.5 + float64(i)*stripeD
		sz1 := sz0 + stripeD
		target := &g.buoyRed
		if i%2 == 1 {
			target = &g.buoyWhite
		}
		// Left and right sloped roof panels (thickened via top+bottom quads).
		for _, side := range []float64{-1, 1} {
			xEave := shackCX + side*roofW*0.5
			xRidge := shackCX
			p0 := mfprV3(xEave, eaveY, sz0)
			p1 := mfprV3(xEave, eaveY, sz1)
			p2 := mfprV3(xRidge, ridgeY, sz1)
			p3 := mfprV3(xRidge, ridgeY, sz0)
			if side < 0 {
				target.addQuad(p0, p1, p2, p3, 0, 0, 1, 1)
				// Underside slightly offset down.
				off := mfprV3(0, -0.05, 0)
				target.addQuad(p2.add(off), p3.add(off), p0.add(off), p1.add(off), 1, 0, 0, 1)
			} else {
				target.addQuad(p3, p2, p1, p0, 0, 0, 1, 1)
				off := mfprV3(0, -0.05, 0)
				target.addQuad(p1.add(off), p0.add(off), p3.add(off), p2.add(off), 1, 0, 0, 1)
			}
		}
	}
	// Timber ridge beam and gable end triangles.
	g.trim.addBox(shackCX, ridgeY-0.04, shackCZ, 0.14, 0.14, roofD+0.06)
	for _, sz := range []float64{-1, 1} {
		gz := shackCZ + sz*(shackD*0.5-0.06)
		pL := mfprV3(shackCX-shackW*0.5, eaveY, gz)
		pR := mfprV3(shackCX+shackW*0.5, eaveY, gz)
		pT := mfprV3(shackCX, ridgeY-0.04, gz)
		if sz > 0 {
			g.buoyWhite.addTri(pL, pR, pT, 0, 0, 1, 0, 0.5, 1)
		} else {
			g.buoyWhite.addTri(pR, pL, pT, 0, 0, 1, 0, 0.5, 1)
		}
	}
	// Hanging wooden bait signboard under the front eave.
	signZ := shackCZ + shackD*0.5 + 0.08
	g.trim.addBox(shackCX, eaveY-0.36, signZ, 1.05, 0.28, 0.05)
	for _, sx := range []float64{-0.38, 0.38} {
		g.darkMetal.addCylinder(mfprV3(shackCX+sx, eaveY-0.22, signZ), mfprV3(shackCX+sx, eaveY-0.05, signZ), 0.010, 0.010, 6, true, true)
	}

	// Mooring cleats along outer edges.
	g.addCleat(halfW-0.12, height+0.11, headMidZ, math.Pi*0.5, 1.05)
	g.addCleat(-halfW+0.12, height+0.11, halfD-0.85, math.Pi*0.5, 1.05)

	if props {
		// Wooden seaside bench on the starboard (+X) side facing out.
		g.addPierBench(halfW-0.78, height, headMidZ-0.35, 1.85, -math.Pi*0.5)

		// Coin-operated telescope viewer post at the seaward overlook.
		g.addTelescopeViewer(halfW*0.32, height, halfD-0.68, math.Pi*0.42)

		// Stacked wooden fish crates near the bait shack counter.
		g.addFishCrate(shackCX+shackW*0.5+0.42, height, shackCZ-0.35, 0.66, 0.42, 0.46, 0.08)
		g.addFishCrate(shackCX+shackW*0.5+0.44, height+0.42, shackCZ-0.33, 0.60, 0.36, 0.42, -0.14)

		// Coiled rope & red-and-white lifebuoy mounted on the front shack post.
		g.rope.addRopeCoil(halfW-0.75, height, halfD-0.95, 0.36, 0.025, 4, 2)
		g.addLifebuoy(mfprV3(shackCX+shackW*0.5+0.02, height+1.32, shackCZ+shackD*0.5-0.09), mfprV3(1, 0, 0), 0.32, 0.075)
	}

	if lights {
		// 4 corner timber string-light poles around the pier head with sagging catenary cables and glowing bulbs.
		poleH := 3.15
		poleCoords := []mfprVec3{
			mfprV3(-halfW+0.20, height, splitZ+0.25),
			mfprV3(halfW-0.20, height, splitZ+0.25),
			mfprV3(halfW-0.20, height, halfD-0.25),
			mfprV3(-halfW+0.20, height, halfD-0.25),
		}
		for _, pc := range poleCoords {
			g.pilings.addCylinder(pc, pc.add(mfprV3(0, poleH, 0)), 0.085, 0.068, 10, true, true)
			g.darkMetal.addSphere(pc.add(mfprV3(0, poleH+0.04, 0)), 0.075, 6, 8)
		}
		// Connect perimeter & diagonal overhead string light strands.
		strands := [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {1, 3}}
		for _, pair := range strands {
			p0 := poleCoords[pair[0]].add(mfprV3(0, poleH-0.10, 0))
			p1 := poleCoords[pair[1]].add(mfprV3(0, poleH-0.10, 0))
			sag := 0.42
			g.darkMetal.addCatenaryCable(p0, p1, sag, 0.014, 14, 5)
			bulbs := 6
			for b := 1; b <= bulbs; b++ {
				t := float64(b) / float64(bulbs+1)
				bp := mfprLerp3(p0, p1, t)
				bp.y -= 4.0 * sag * t * (1.0 - t)
				g.darkMetal.addCylinder(bp.add(mfprV3(0, -0.05, 0)), bp, 0.018, 0.014, 6, true, true)
				g.lampGlow.addSphere(bp.add(mfprV3(0, -0.10, 0)), 0.055, 6, 8)
			}
		}
	}
}

// mfprBuildLake constructs a rustic mountain lake T-shaped wooden fishing dock on cedar posts.
func mfprBuildLake(g *mfprGeometry, width, depth, height float64, props, lights bool, rng *mfprRNG) {
	halfW := width * 0.5
	halfD := depth * 0.5
	deckThick := 0.065
	stringerH := 0.18
	capH := 0.18
	postR := 0.13

	// Narrower shore walkway leading into a wider T-head fishing platform at +Z.
	walkW := math.Max(2.0, width*0.36)
	halfWalkW := walkW * 0.5
	tDepth := math.Max(2.6, depth*0.34)
	tStartZ := halfD - tDepth

	postTopY := height - deckThick - stringerH - capH*0.5
	if postTopY < 0.35 {
		postTopY = 0.35
	}

	// Walkway cedar posts & cross-caps.
	walkBents := 3
	for i := 0; i < walkBents; i++ {
		z := -halfD + 0.45 + float64(i)*(tStartZ+halfD-0.85)/float64(walkBents-1)
		for _, sx := range []float64{-halfWalkW + 0.24, halfWalkW - 0.24} {
			g.addPiling(sx, z, 0, postTopY+0.10, postR, rng)
		}
		g.pilings.addBox(0, postTopY, z, walkW+0.08, capH, 0.20)
		if postTopY > 0.75 {
			g.pilings.addBeam(mfprV3(-halfWalkW+0.24, height*0.28, z+0.10), mfprV3(halfWalkW-0.24, postTopY-0.10, z+0.10), 0.08, 0.06)
		}
	}

	// T-head cedar posts (2 rows across full width).
	tBents := []float64{tStartZ + 0.35, halfD - 0.38}
	tXs := []float64{-halfW + 0.32, -halfW * 0.34, halfW * 0.34, halfW - 0.32}
	for _, z := range tBents {
		for _, px := range tXs {
			g.addPiling(px, z, 0, postTopY+0.10, postR, rng)
		}
		g.pilings.addBox(0, postTopY, z, width+0.10, capH, 0.20)
	}

	// Corner mooring posts rising above the T-head deck as rustic timber bollards.
	for _, sx := range []float64{-1, 1} {
		for _, bz := range []float64{tStartZ + 0.14, halfD - 0.14} {
			g.addPiling(sx*(halfW+0.08), bz, 0, height+0.62, 0.14, rng)
		}
	}
	// Rope wrap on one corner post.
	g.addRopeCoilOnPost(halfW+0.08, height+0.15, halfD-0.14, 0.145, 0.020, 4)

	// Longitudinal stringers.
	stringerY := height - deckThick - stringerH*0.5
	for i := 0; i < 3; i++ {
		sx := -halfWalkW + 0.22 + float64(i)*(walkW-0.44)/2.0
		g.pilings.addBox(sx, stringerY, (-halfD+tStartZ)*0.5, 0.12, stringerH, tStartZ+halfD)
	}
	for i := 0; i < 5; i++ {
		sx := -halfW + 0.24 + float64(i)*(width-0.48)/4.0
		g.pilings.addBox(sx, stringerY, (tStartZ+halfD)*0.5, 0.12, stringerH, tDepth)
	}

	// Rustic cedar plank decks.
	g.addPlankDeck(-halfWalkW, halfWalkW, -halfD, tStartZ, height, 0.20, deckThick, 0.024, rng)
	g.addPlankDeck(-halfW, halfW, tStartZ, halfD, height, 0.20, deckThick, 0.024, rng)

	// Perimeter fascia trim boards along dock edges.
	for _, sx := range []float64{-1, 1} {
		g.trim.addBox(sx*(halfWalkW+0.02), height-0.06, (-halfD+tStartZ)*0.5, 0.045, 0.18, tStartZ+halfD)
		g.trim.addBox(sx*(halfW+0.02), height-0.06, (tStartZ+halfD)*0.5, 0.045, 0.18, tDepth)
	}
	g.trim.addBox(0, height-0.06, halfD+0.02, width+0.08, 0.18, 0.045)

	// Timber & galvanized mooring cleats along the T-head and walkway.
	g.addCleat(-halfW+0.18, height, (tStartZ+halfD)*0.5, math.Pi*0.5, 0.95)
	g.addCleat(halfW-0.18, height, (tStartZ+halfD)*0.5, math.Pi*0.5, 0.95)
	g.addCleat(0, height, halfD-0.18, 0, 0.95)
	g.addCleat(halfWalkW-0.16, height, -halfD*0.18, math.Pi*0.5, 0.85)

	// Pair of simple fishing-rod holder tubes mounted on the seaward edge.
	g.addRodHolder(-halfW*0.18, height+0.18, halfD-0.06, 0, 1)
	g.addRodHolder(halfW*0.18, height+0.18, halfD-0.06, 0, 1)

	if props {
		// Upturned rustic wooden rowboat resting on the port (-X) wing of the T-head.
		boatLen := math.Min(2.85, tDepth*0.92)
		boatBeam := math.Min(1.22, width*0.24)
		g.addUpturnedRowboat(-halfW+0.35+boatBeam*0.5, height, (tStartZ+halfD)*0.5, boatLen, boatBeam, 0.44, 0.06)

		// Red-and-white fishing cooler box on the starboard (+X) wing.
		g.addCoolerBox(halfW-0.88, height, (tStartZ+halfD)*0.5-0.18, 0.72, 0.44, 0.42, -0.22)

		// Small wooden tackle crate & coiled rope.
		g.addFishCrate(halfW-0.95, height, halfD-0.68, 0.56, 0.34, 0.38, 0.15)
		g.rope.addRopeCoil(halfW-0.45, height, halfD-0.55, 0.30, 0.022, 4, 2)

		// Red-and-white lifebuoy leaning against a corner mooring post.
		g.addLifebuoy(mfprV3(-halfWalkW+0.34, height+0.36, tStartZ+0.14), mfprV3(0.18, 0.18, 0.96), 0.30, 0.070)
	}

	if lights {
		// Hanging oil lantern on a rustic crooked cedar post at the starboard seaward corner.
		g.addHangingOilLantern(halfW-0.22, height, halfD-0.22, 2.35, -0.78, -0.62)
	}
}

func mfprPlanksMaterial(style string) scenemodel.Material {
	switch style {
	case "boardwalk":
		return scenemodel.Material{
			Name:      "pier_planks",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.53, Z: 0.42, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.0,
		}
	case "lake":
		return scenemodel.Material{
			Name:      "pier_planks",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.22, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.0,
		}
	default: // coastal salt-bleached driftwood planks
		return scenemodel.Material{
			Name:      "pier_planks",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.52, Z: 0.46, W: 1.0},
			Roughness: 0.85,
			Metallic:  0.0,
		}
	}
}

func mfprCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mfprBuildScene(opts mfprOptions) (*scenemodel.Built, mfprReport, error) {
	spec, ok := mfprStyleSpecFor(opts.Style)
	if !ok {
		return nil, mfprReport{}, fmt.Errorf("gen mesh pier: unknown style %q", opts.Style)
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
	scale := opts.Scale
	if scale <= 0 {
		scale = mfprDefaultScale
	}

	rng := mfprNewRNG(opts.Seed)
	var geom mfprGeometry

	switch opts.Style {
	case "coastal":
		mfprBuildCoastal(&geom, w, d, h, opts.Props, opts.Lights, rng)
	case "boardwalk":
		mfprBuildBoardwalk(&geom, w, d, h, opts.Props, opts.Lights, rng)
	case "lake":
		mfprBuildLake(&geom, w, d, h, opts.Props, opts.Lights, rng)
	}

	allSubmeshes := []*mfprSubmesh{
		&geom.planks,
		&geom.pilings,
		&geom.trim,
		&geom.rope,
		&geom.buoyRed,
		&geom.buoyWhite,
		&geom.metal,
		&geom.darkMetal,
		&geom.lampGlow,
	}

	// Ground strictly on Y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for _, sm := range allSubmeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * scale)
			sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * scale)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * scale)
		}
	}

	type mfprSlot struct {
		name string
		mesh *mfprSubmesh
		mat  scenemodel.Material
	}

	slots := []mfprSlot{
		{
			name: "pier_planks",
			mesh: &geom.planks,
			mat:  mfprPlanksMaterial(opts.Style),
		},
		{
			name: "pier_pilings",
			mesh: &geom.pilings,
			mat: scenemodel.Material{
				Name:      "pier_pilings",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.13, Z: 0.11, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			name: "pier_trim",
			mesh: &geom.trim,
			mat: scenemodel.Material{
				Name:      "pier_trim",
				BaseColor: math3d.Vec4{X: 0.44, Y: 0.34, Z: 0.25, W: 1.0},
				Roughness: 0.80,
				Metallic:  0.0,
			},
		},
		{
			name: "pier_rope",
			mesh: &geom.rope,
			mat: scenemodel.Material{
				Name:      "pier_rope",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.40, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			name: "pier_buoy_red",
			mesh: &geom.buoyRed,
			mat: scenemodel.Material{
				Name:      "pier_buoy_red",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.14, Z: 0.12, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.04,
			},
		},
		{
			name: "pier_buoy_white",
			mesh: &geom.buoyWhite,
			mat: scenemodel.Material{
				Name:      "pier_buoy_white",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.91, Z: 0.88, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.04,
			},
		},
		{
			name: "pier_metal",
			mesh: &geom.metal,
			mat: scenemodel.Material{
				Name:      "pier_metal",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.78,
			},
		},
		{
			name: "pier_dark_metal",
			mesh: &geom.darkMetal,
			mat: scenemodel.Material{
				Name:      "pier_dark_metal",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0},
				Roughness: 0.50,
				Metallic:  0.65,
			},
		},
		{
			name: "pier_lamp_glow",
			mesh: &geom.lampGlow,
			mat: scenemodel.Material{
				Name:      "pier_lamp_glow",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.52, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.6, Y: 1.95, Z: 0.95},
				Roughness: 0.18,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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
	node := scene3d.NewNode("fishing_pier")
	if err := root.AddChild(node); err != nil {
		return nil, mfprReport{}, fmt.Errorf("gen mesh pier: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fishing_pier": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fishing_pier",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mfprReport{
		Style:       opts.Style,
		Width:       w * scale,
		Depth:       d * scale,
		Height:      h * scale,
		Scale:       scale,
		Props:       opts.Props,
		Lights:      opts.Lights,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mfprCleanVec3(bMin),
		BoundsMax:   mfprCleanVec3(bMax),
	}
	return built, rep, nil
}
