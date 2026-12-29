package meshst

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
	msttrDefaultStyle = "highstriker"
	msttrDefaultScore = 0.72
	msttrDefaultLit   = true
	msttrDefaultSeed  = int64(1)
)

var MeshstrengthtesterCommand = &clikit.Command{
	Name:    "meshstrengthtester",
	Summary: "Generate procedural carnival high-striker, arcade boxing punch-bag, and vintage grip-strength tester GLBs (highstriker, boxing, grip)",
	Define:  msttrDefine,
}

type msttrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Score  float64
	Lit    bool
	Seed   int64
}

type msttrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Score       float64    `json:"score"`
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

type msttrResult struct {
	clikit.Result
	msttrReport
}

func msttrDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "boxing":
		return 0.92, 1.35, 2.28
	case "grip":
		return 0.68, 0.62, 1.48
	default: // highstriker
		return 1.15, 1.55, 4.20
	}
}

func msttrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		score   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msttrDefaultStyle, "strength-tester `style`: highstriker, boxing, or grip")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default)")
	fs.Float64Var(&score, "score", msttrDefaultScore, "normalized `score` reading in [0, 1] positioning the sliding puck, LED gauge, or dial needle")
	fs.BoolVar(&lit, "lit", msttrDefaultLit, "enable emissive carnival marquee bulbs, arcade LED score display, and dial backlight")
	fs.Int64Var(&seed, "seed", msttrDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh strengthtester takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh strengthtester needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "highstriker", "boxing", "grip":
		default:
			return clikit.Usagef("-style must be highstriker, boxing, or grip, got %q", style)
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
		if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 1 {
			return clikit.Usagef("-score must be finite and in [0, 1], got %v", score)
		}

		defW, defD, defH := msttrDefaultDims(style)
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		opts := msttrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Score:  score,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msttrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msttrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstrengthtester"},
			msttrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, score=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Score, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msttrRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type msttrRNG struct {
	state uint64
}

func msttrNewRNG(seed int64) *msttrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &msttrRNG{state: s}
}

func (r *msttrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msttrRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *msttrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type msttrVec3 struct {
	x, y, z float64
}

func msttrAdd3(a, b msttrVec3) msttrVec3 { return msttrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msttrSub3(a, b msttrVec3) msttrVec3 { return msttrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msttrScale3(a msttrVec3, s float64) msttrVec3 {
	return msttrVec3{a.x * s, a.y * s, a.z * s}
}
func msttrCross3(a, b msttrVec3) msttrVec3 {
	return msttrVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msttrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func msttrNormVec(v msttrVec3) msttrVec3 {
	nx, ny, nz := msttrNormalize3(v.x, v.y, v.z)
	return msttrVec3{nx, ny, nz}
}

func msttrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msttrNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func msttrRotateXYZ(v msttrVec3, rx, ry, rz float64) msttrVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v.y, v.z = v.y*c-v.z*s, v.y*s+v.z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v.x, v.z = v.x*c+v.z*s, -v.x*s+v.z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v.x, v.y = v.x*c-v.y*s, v.x*s+v.y*c
	}
	return v
}

func msttrCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

// msttrSubmesh accumulates indexed triangles with unit normals and UVs.
type msttrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msttrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msttrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msttrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msttrSubmesh) addQuad(a, b, c, d msttrVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := msttrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *msttrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *msttrSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]msttrVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		r := msttrRotateXYZ(corners[i], rx, ry, rz)
		corners[i] = msttrVec3{r.x + cx, r.y + cy, r.z + cz}
	}
	// Six outward-facing CCW quads.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		m.addQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func (m *msttrSubmesh) addCylinder(cx, y0, y1, cz, rBottom, rTop float64, segs int, capBottom, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBottom, rTop = rTop, rBottom
	}
	dy := y1 - y0
	if dy < 1e-6 {
		return
	}
	dr := rBottom - rTop
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(cx+rBottom*c0, y0, cz+rBottom*s0, c0*nr, ny, s0*nr, u0, 0)
		v1 := m.addVertex(cx+rBottom*c1, y0, cz+rBottom*s1, c1*nr, ny, s1*nr, u1, 0)
		v2 := m.addVertex(cx+rTop*c1, y1, cz+rTop*s1, c1*nr, ny, s1*nr, u1, 1)
		v3 := m.addVertex(cx+rTop*c0, y1, cz+rTop*s0, c0*nr, ny, s0*nr, u0, 1)
		// Outward winding around Y axis.
		m.addTri(v0, v2, v1)
		m.addTri(v0, v3, v2)
	}

	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+rTop*c0, y1, cz+rTop*s0, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+rTop*c1, y1, cz+rTop*s1, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p1, p0)
		}
	}
	if capBottom && rBottom > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+rBottom*c0, y0, cz+rBottom*s0, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+rBottom*c1, y0, cz+rBottom*s1, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p0, p1)
		}
	}
}

func (m *msttrSubmesh) addCylinderBetween(p0, p1 msttrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := msttrSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 {
		return
	}
	dir := msttrScale3(axis, 1.0/length)
	ref := msttrVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = msttrVec3{1, 0, 0}
	}
	uAxis := msttrNormVec(msttrCross3(ref, dir))
	vAxis := msttrNormVec(msttrCross3(dir, uAxis))

	dr := r0 - r1
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		rad0 := msttrAdd3(msttrScale3(uAxis, c0), msttrScale3(vAxis, s0))
		rad1 := msttrAdd3(msttrScale3(uAxis, c1), msttrScale3(vAxis, s1))

		q0 := msttrAdd3(p0, msttrScale3(rad0, r0))
		q1 := msttrAdd3(p0, msttrScale3(rad1, r0))
		q2 := msttrAdd3(p1, msttrScale3(rad1, r1))
		q3 := msttrAdd3(p1, msttrScale3(rad0, r1))

		n0 := msttrAdd3(msttrScale3(rad0, nRadial), msttrScale3(dir, nAxial))
		n1 := msttrAdd3(msttrScale3(rad1, nRadial), msttrScale3(dir, nAxial))
		tu0 := float64(i) / float64(segs)
		tu1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, tu0, 0)
		i1 := m.addVertex(q1.x, q1.y, q1.z, n1.x, n1.y, n1.z, tu1, 0)
		i2 := m.addVertex(q2.x, q2.y, q2.z, n1.x, n1.y, n1.z, tu1, 1)
		i3 := m.addVertex(q3.x, q3.y, q3.z, n0.x, n0.y, n0.z, tu0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	if cap0 && r0 > 1e-6 {
		neg := msttrScale3(dir, -1)
		center := m.addVertex(p0.x, p0.y, p0.z, neg.x, neg.y, neg.z, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			rad0 := msttrAdd3(msttrScale3(uAxis, c0), msttrScale3(vAxis, s0))
			rad1 := msttrAdd3(msttrScale3(uAxis, c1), msttrScale3(vAxis, s1))
			q0 := msttrAdd3(p0, msttrScale3(rad0, r0))
			q1 := msttrAdd3(p0, msttrScale3(rad1, r0))
			i0 := m.addVertex(q0.x, q0.y, q0.z, neg.x, neg.y, neg.z, 0.5+0.5*c0, 0.5+0.5*s0)
			i1 := m.addVertex(q1.x, q1.y, q1.z, neg.x, neg.y, neg.z, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, i1, i0)
		}
	}
	if cap1 && r1 > 1e-6 {
		center := m.addVertex(p1.x, p1.y, p1.z, dir.x, dir.y, dir.z, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			rad0 := msttrAdd3(msttrScale3(uAxis, c0), msttrScale3(vAxis, s0))
			rad1 := msttrAdd3(msttrScale3(uAxis, c1), msttrScale3(vAxis, s1))
			q0 := msttrAdd3(p1, msttrScale3(rad0, r1))
			q1 := msttrAdd3(p1, msttrScale3(rad1, r1))
			i0 := m.addVertex(q0.x, q0.y, q0.z, dir.x, dir.y, dir.z, 0.5+0.5*c0, 0.5+0.5*s0)
			i1 := m.addVertex(q1.x, q1.y, q1.z, dir.x, dir.y, dir.z, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, i0, i1)
		}
	}
}

func (m *msttrSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	ringStart := make([]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := math.Pi * v
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		ringStart[lat] = uint32(len(m.positions))
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sinP*cosT, cosP, sinP*sinT
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			m.addVertex(px, py, pz, nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6), u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := ringStart[lat] + uint32(lon)
			b := a + 1
			c := ringStart[lat+1] + uint32(lon)
			d := c + 1
			if lat > 0 {
				m.addTri(a, b, d)
			}
			if lat < latSegs-1 {
				m.addTri(a, d, c)
			}
		}
		_ = stride
	}
}

// addLathe revolves a 2D (radius, yOffset) profile around the Y axis centered at (cx, baseY, cz).
func (m *msttrSubmesh) addLathe(cx, baseY, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	n := len(profile)
	// Compute smooth outward normals in (r, y) plane.
	nr := make([]float64, n)
	ny := make([]float64, n)
	for i := 0; i < n; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == n-1 {
			dr = profile[n-1][0] - profile[n-2][0]
			dy = profile[n-1][1] - profile[n-2][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		l := math.Sqrt(dr*dr + dy*dy)
		if l < 1e-9 {
			nr[i], ny[i] = 1, 0
		} else {
			nr[i] = dy / l
			ny[i] = -dr / l
		}
	}

	ringStart := make([]uint32, n)
	for i := 0; i < n; i++ {
		r, y := profile[i][0], baseY+profile[i][1]
		v := float64(i) / float64(n-1)
		ringStart[i] = uint32(len(m.positions))
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := 2.0 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+r*ca, y, cz+r*sa, nr[i]*ca, ny[i], nr[i]*sa, u, v)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := ringStart[i] + uint32(s)
			b := a + 1
			c := ringStart[i+1] + uint32(s)
			d := c + 1
			m.addTri(a, d, b)
			m.addTri(a, c, d)
		}
	}
	if capBottom && profile[0][0] > 1e-6 {
		r := profile[0][0]
		y := baseY + profile[0][1]
		center := m.addVertex(cx, y, cz, 0, -1, 0, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+r*c0, y, cz+r*s0, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+r*c1, y, cz+r*s1, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p0, p1)
		}
	}
	if capTop && profile[n-1][0] > 1e-6 {
		r := profile[n-1][0]
		y := baseY + profile[n-1][1]
		center := m.addVertex(cx, y, cz, 0, 1, 0, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p0 := m.addVertex(cx+r*c0, y, cz+r*s0, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			p1 := m.addVertex(cx+r*c1, y, cz+r*s1, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(center, p1, p0)
		}
	}
}

// addTorus adds a torus centered at (cx, cy, cz) with its hole axis along "x", "y", or "z".
func (m *msttrSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ringStart := make([]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		phi := 2.0 * math.Pi * u
		cp, sp := math.Cos(phi), math.Sin(phi)
		ringStart[i] = uint32(len(m.positions))
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			theta := 2.0 * math.Pi * v
			ct, st := math.Cos(theta), math.Sin(theta)
			r := majorR + minorR*ct
			// Local torus around Z axis: (r*cp, r*sp, minorR*st)
			lx, ly, lz := r*cp, r*sp, minorR*st
			nx, ny, nz := ct*cp, ct*sp, st
			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case "y":
				px, py, pz = lx, lz, ly
				rnx, rny, rnz = nx, nz, ny
			case "x":
				px, py, pz = lz, lx, ly
				rnx, rny, rnz = nz, nx, ny
			default: // "z"
				px, py, pz = lx, ly, lz
				rnx, rny, rnz = nx, ny, nz
			}
			m.addVertex(cx+px, cy+py, cz+pz, rnx, rny, rnz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := ringStart[i] + uint32(j)
			b := a + 1
			c := ringStart[i+1] + uint32(j)
			d := c + 1
			m.addTri(a, b, d)
			m.addTri(a, d, c)
		}
	}
}

// addHelixSpring sweeps a coiled cylindrical spring between p0 and p1.
func (m *msttrSubmesh) addHelixSpring(p0, p1 msttrVec3, coilR, wireR float64, turns, segsPerTurn, tubeSegs int) {
	if turns < 1 {
		turns = 1
	}
	if segsPerTurn < 6 {
		segsPerTurn = 6
	}
	axis := msttrSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 {
		return
	}
	dir := msttrScale3(axis, 1.0/length)
	ref := msttrVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = msttrVec3{1, 0, 0}
	}
	uAxis := msttrNormVec(msttrCross3(ref, dir))
	vAxis := msttrNormVec(msttrCross3(dir, uAxis))

	steps := turns * segsPerTurn
	prev := msttrVec3{}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := 2.0 * math.Pi * float64(turns) * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		pt := msttrAdd3(p0, msttrScale3(dir, t*length))
		pt = msttrAdd3(pt, msttrScale3(uAxis, coilR*ca))
		pt = msttrAdd3(pt, msttrScale3(vAxis, coilR*sa))
		if i > 0 {
			m.addCylinderBetween(prev, pt, wireR, wireR, tubeSegs, i == 1, i == steps)
		}
		prev = pt
	}
}

// msttrBuilder holds the distinct PBR material submeshes for strength-tester assets.
type msttrBuilder struct {
	redWood      msttrSubmesh
	creamWood    msttrSubmesh
	oakWood      msttrSubmesh
	brass        msttrSubmesh
	darkIron     msttrSubmesh
	chrome       msttrSubmesh
	leather      msttrSubmesh
	darkEnamel   msttrSubmesh
	glassLens    msttrSubmesh
	marqueeBulbs msttrSubmesh
	ledScore     msttrSubmesh
}

func (b *msttrBuilder) allSubmeshes() []*msttrSubmesh {
	return []*msttrSubmesh{
		&b.redWood,
		&b.creamWood,
		&b.oakWood,
		&b.brass,
		&b.darkIron,
		&b.chrome,
		&b.leather,
		&b.darkEnamel,
		&b.glassLens,
		&b.marqueeBulbs,
		&b.ledScore,
	}
}

// msttrBuildHighStriker generates the iconic vintage carnival red-and-cream wooden high-striker tower.
func msttrBuildHighStriker(b *msttrBuilder, opts msttrOptions, rng *msttrRNG) {
	// Natural coordinate system: tower centered at x=0, z=-0.18, extending forward toward +Z for striker lever.
	// Stepped fairground base platform.
	b.redWood.addBox(0, 0.055, 0.08, 1.06, 0.11, 1.38)
	b.creamWood.addBox(0, 0.145, 0.04, 0.94, 0.07, 1.22)
	b.redWood.addBox(0, 0.210, -0.02, 0.80, 0.06, 0.96)

	// Decorative brass corner studs around the stepped platform.
	for _, sx := range []float64{-0.48, 0.48} {
		for _, sz := range []float64{-0.56, 0.72} {
			b.brass.addCylinder(sx, 0.11, 0.135, sz, 0.024, 0.020, 10, false, true)
		}
	}

	// Front heavy iron bumper apron protecting the platform nose.
	b.darkIron.addBox(0, 0.08, 0.785, 0.88, 0.13, 0.03)
	b.brass.addBox(0, 0.155, 0.775, 0.92, 0.02, 0.04)

	// Pivoting heavy steel striker lever assembly extending forward from tower base.
	// Twin dark-iron fulcrum cheeks bolted onto the platform.
	for _, fx := range []float64{-0.11, 0.11} {
		b.darkIron.addBox(fx, 0.29, 0.18, 0.035, 0.18, 0.22)
		b.brass.addCylinderBetween(
			msttrVec3{fx - 0.025, 0.33, 0.18},
			msttrVec3{fx + 0.025, 0.33, 0.18},
			0.024, 0.024, 10, true, true,
		)
	}
	// Fulcrum axle shaft.
	b.chrome.addCylinderBetween(
		msttrVec3{-0.15, 0.33, 0.18},
		msttrVec3{0.15, 0.33, 0.18},
		0.018, 0.018, 12, true, true,
	)

	// Lever beam tilts slightly down at the front when score is higher (as if just struck).
	leverTilt := -0.08 + 0.22*opts.Score // radians around X
	pivot := msttrVec3{0, 0.33, 0.18}
	// Heavy forged iron lever arm from rear push-pin (z=-0.16) to front striker pad (z=0.58).
	beamLocalMid := msttrRotateXYZ(msttrVec3{0, 0, 0.04}, leverTilt, 0, 0)
	b.darkIron.addRotatedBox(
		pivot.x+beamLocalMid.x,
		pivot.y+beamLocalMid.y,
		pivot.z+beamLocalMid.z,
		0.14, 0.055, 0.76,
		leverTilt, 0, 0,
	)
	// Front heavy steel/rubber circular striker target pad at the front tip of the lever.
	padPos := msttrAdd3(pivot, msttrRotateXYZ(msttrVec3{0, 0.055, 0.36}, leverTilt, 0, 0))
	b.darkIron.addCylinder(padPos.x, padPos.y-0.035, padPos.y+0.035, padPos.z, 0.145, 0.135, 20, true, true)
	b.leather.addCylinder(padPos.x, padPos.y+0.035, padPos.y+0.068, padPos.z, 0.128, 0.120, 20, false, true)
	b.brass.addTorus(padPos.x, padPos.y+0.035, padPos.z, 0.138, 0.012, 20, 8, "y")

	// Rear striker plunger lug under the guide wire.
	rearPos := msttrAdd3(pivot, msttrRotateXYZ(msttrVec3{0, 0.03, -0.32}, leverTilt, 0, 0))
	b.brass.addCylinder(rearPos.x, rearPos.y-0.03, rearPos.y+0.05, rearPos.z, 0.045, 0.045, 12, true, true)

	// Tall vertical graduated wooden scoreboard backboard & tower column.
	towerZ := -0.26
	towerBaseY := 0.24
	towerTopY := 3.72
	towerH := towerTopY - towerBaseY

	// Main red painted wooden outer frame and rear structural spine.
	b.redWood.addBox(0, towerBaseY+towerH*0.5, towerZ-0.04, 0.56, towerH, 0.10)
	// Side red trim molding rails.
	for _, sx := range []float64{-0.265, 0.265} {
		b.redWood.addBox(sx, towerBaseY+towerH*0.5, towerZ+0.02, 0.05, towerH, 0.06)
	}
	// Cream painted graduated scoreboard face recessed slightly inside the frame.
	b.creamWood.addBox(0, towerBaseY+towerH*0.5, towerZ+0.015, 0.46, towerH-0.08, 0.03)

	// Graduated strength scale markings & alternating carnival red/brass score bars.
	tickCount := 16
	for i := 0; i < tickCount; i++ {
		frac := float64(i) / float64(tickCount-1)
		ty := towerBaseY + 0.18 + frac*(towerH-0.38)
		isMajor := i%3 == 0 || i == tickCount-1
		barW := 0.12
		barH := 0.018
		if isMajor {
			barW = 0.18
			barH = 0.028
		}
		// Left and right graduated ticks flanking the central guide rail.
		for _, sx := range []float64{-0.145, 0.145} {
			if isMajor {
				b.brass.addBox(sx, ty, towerZ+0.036, barW, barH, 0.014)
			} else {
				b.redWood.addBox(sx, ty, towerZ+0.034, barW, barH, 0.010)
			}
		}
	}

	// Diagonal wooden side buttress struts bracing the tall tower to the platform.
	for _, sx := range []float64{-0.33, 0.33} {
		b.redWood.addCylinderBetween(
			msttrVec3{sx, 0.24, 0.18},
			msttrVec3{sx * 0.82, 1.65, towerZ + 0.01},
			0.036, 0.032, 8, true, true,
		)
		// Rear stabilizing diagonal strut.
		b.redWood.addCylinderBetween(
			msttrVec3{sx * 0.85, 0.24, -0.52},
			msttrVec3{sx * 0.78, 1.35, towerZ - 0.06},
			0.032, 0.028, 8, true, true,
		)
	}

	// Arched carnival crest marquee header at the top of the backboard.
	crestY := towerTopY + 0.02
	b.redWood.addBox(0, crestY+0.08, towerZ-0.02, 0.72, 0.18, 0.10)
	b.creamWood.addBox(0, crestY+0.08, towerZ+0.035, 0.62, 0.11, 0.02)
	b.brass.addBox(0, crestY+0.18, towerZ-0.01, 0.76, 0.03, 0.12)
	// Decorative curved side scrolls on the crest.
	for _, sx := range []float64{-0.37, 0.37} {
		b.brass.addSphere(sx, crestY+0.08, towerZ+0.01, 0.045, 0.075, 0.045, 8, 12)
	}

	// Glowing carnival marquee bulbs running up both vertical edges and across the top crest.
	bulbCountSide := 14
	for i := 0; i < bulbCountSide; i++ {
		frac := float64(i) / float64(bulbCountSide-1)
		by := towerBaseY + 0.16 + frac*(towerH-0.28)
		for _, sx := range []float64{-0.275, 0.275} {
			b.brass.addCylinderBetween(
				msttrVec3{sx, by, towerZ + 0.042},
				msttrVec3{sx, by, towerZ + 0.058},
				0.016, 0.014, 8, false, true,
			)
			b.marqueeBulbs.addSphere(sx, by, towerZ+0.074, 0.020, 0.020, 0.022, 6, 10)
		}
	}
	for i := -3; i <= 3; i++ {
		bx := float64(i) * 0.095
		by := crestY + 0.155
		b.brass.addCylinderBetween(
			msttrVec3{bx, by, towerZ + 0.035},
			msttrVec3{bx, by, towerZ + 0.055},
			0.016, 0.014, 8, false, true,
		)
		b.marqueeBulbs.addSphere(bx, by, towerZ+0.072, 0.022, 0.022, 0.024, 6, 10)
	}

	// Central chrome-steel vertical guide wire/rod and mounting brackets.
	wireZ := towerZ + 0.12
	wireBotY := 0.36
	wireTopY := towerTopY + 0.24
	b.chrome.addCylinder(0, wireBotY, wireTopY, wireZ, 0.011, 0.011, 12, true, true)
	// Twin chrome guide rail standoff brackets (bottom and top).
	b.darkIron.addBox(0, wireBotY+0.02, towerZ+0.06, 0.12, 0.04, 0.15)
	b.darkIron.addBox(0, wireTopY-0.02, towerZ+0.06, 0.12, 0.04, 0.15)

	// Sliding burnished-brass weight puck positioned along the guide wire by -score (0..1).
	puckMinY := wireBotY + 0.10
	puckMaxY := wireTopY - 0.16
	puckY := puckMinY + opts.Score*(puckMaxY-puckMinY)
	puckProfile := [][2]float64{
		{0.022, 0.00},
		{0.068, 0.00},
		{0.074, 0.025},
		{0.062, 0.065},
		{0.040, 0.115},
		{0.028, 0.135},
	}
	b.brass.addLathe(0, puckY, wireZ, puckProfile, 18, true, true)
	b.darkIron.addTorus(0, puckY+0.032, wireZ, 0.071, 0.008, 18, 8, "y")

	// Crowning spun-brass gong bell at the top of the tower.
	bellBaseY := wireTopY + 0.03
	// Ornate curved brass crown arch supporting the bell.
	b.brass.addCylinderBetween(
		msttrVec3{-0.16, crestY + 0.18, towerZ + 0.01},
		msttrVec3{0, bellBaseY + 0.22, wireZ},
		0.018, 0.016, 10, true, true,
	)
	b.brass.addCylinderBetween(
		msttrVec3{0.16, crestY + 0.18, towerZ + 0.01},
		msttrVec3{0, bellBaseY + 0.22, wireZ},
		0.018, 0.016, 10, true, true,
	)
	// Spun-brass gong bell dome profile.
	bellProfile := [][2]float64{
		{0.165, 0.00},
		{0.172, 0.015},
		{0.155, 0.045},
		{0.135, 0.095},
		{0.095, 0.145},
		{0.042, 0.175},
		{0.018, 0.190},
	}
	b.brass.addLathe(0, bellBaseY, wireZ, bellProfile, 24, false, true)
	// Bell finial spire and bottom clapper lug.
	b.brass.addSphere(0, bellBaseY+0.22, wireZ, 0.032, 0.038, 0.032, 10, 14)
	b.chrome.addCylinder(0, bellBaseY-0.025, bellBaseY+0.03, wireZ, 0.016, 0.016, 10, true, true)

	// Oversized wooden carnival mallet leaning casually beside the right edge of the base platform.
	leanJitter := rng.rangeF(-0.04, 0.04)
	malletFoot := msttrVec3{0.62, 0.11, 0.22 + leanJitter}
	malletTop := msttrVec3{0.41, 0.96, 0.10 + leanJitter*0.5}
	// Turned oak mallet handle.
	b.oakWood.addCylinderBetween(malletFoot, malletTop, 0.024, 0.021, 12, true, true)
	// Heavy barrel-shaped wooden mallet head resting near the platform (upside-down lean for stability).
	headAxis := msttrNormVec(msttrVec3{0.35, 0.12, 0.92})
	headCenter := msttrAdd3(malletFoot, msttrVec3{0.0, 0.05, 0.02})
	headP0 := msttrAdd3(headCenter, msttrScale3(headAxis, -0.15))
	headP1 := msttrAdd3(headCenter, msttrScale3(headAxis, 0.15))
	b.oakWood.addCylinderBetween(headP0, headP1, 0.088, 0.088, 16, true, true)
	// Brass reinforcement hoops around both ends of the mallet head.
	band0A := msttrAdd3(headCenter, msttrScale3(headAxis, -0.13))
	band0B := msttrAdd3(headCenter, msttrScale3(headAxis, -0.105))
	band1A := msttrAdd3(headCenter, msttrScale3(headAxis, 0.105))
	band1B := msttrAdd3(headCenter, msttrScale3(headAxis, 0.13))
	b.brass.addCylinderBetween(band0A, band0B, 0.092, 0.092, 16, true, true)
	b.brass.addCylinderBetween(band1A, band1B, 0.092, 0.092, 16, true, true)
	// Brass handle end cap.
	b.brass.addSphere(malletTop.x, malletTop.y, malletTop.z, 0.026, 0.026, 0.026, 8, 10)
}

// msttrBuildBoxing generates a modern arcade electronic boxing punch-speed/strength cabinet.
func msttrBuildBoxing(b *msttrBuilder, opts msttrOptions, rng *msttrRNG) {
	// Heavy dark-enamel arcade floor base with bolted side flanges.
	b.darkIron.addBox(0, 0.03, 0.04, 0.88, 0.06, 1.24)
	for _, sx := range []float64{-0.40, 0.40} {
		for _, sz := range []float64{-0.52, 0.56} {
			b.chrome.addCylinder(sx, 0.06, 0.082, sz, 0.018, 0.018, 8, false, true)
		}
	}

	// Main lower cabinet chassis (sleek dark enamel with carnival-red racing trim).
	b.darkEnamel.addBox(0, 0.48, -0.04, 0.78, 0.84, 0.98)
	// Side racing accent panels.
	for _, sx := range []float64{-0.398, 0.398} {
		b.redWood.addBox(sx, 0.50, -0.02, 0.022, 0.66, 0.82)
		b.chrome.addBox(sx*1.02, 0.50, -0.02, 0.008, 0.04, 0.78)
	}

	// Front padded red-leather bumper apron (protects player knees/shins).
	b.leather.addBox(0, 0.40, 0.49, 0.74, 0.56, 0.10)
	b.leather.addCylinderBetween(
		msttrVec3{-0.37, 0.68, 0.49},
		msttrVec3{0.37, 0.68, 0.49},
		0.052, 0.052, 12, true, true,
	)
	b.darkIron.addBox(0, 0.10, 0.50, 0.76, 0.08, 0.10)

	// Front coin-door assembly & angled arcade control console.
	b.darkIron.addBox(0, 0.42, 0.545, 0.28, 0.34, 0.025)
	// Twin chrome coin insertion slots & return bezel.
	for _, cx := range []float64{-0.06, 0.06} {
		b.chrome.addBox(cx, 0.49, 0.562, 0.042, 0.065, 0.016)
		b.ledScore.addBox(cx, 0.50, 0.571, 0.026, 0.022, 0.008)
	}
	b.chrome.addBox(0, 0.33, 0.562, 0.11, 0.07, 0.020)

	// Angled player control deck above the bumper apron.
	b.darkEnamel.addRotatedBox(0, 0.86, 0.34, 0.76, 0.10, 0.34, 0.28, 0, 0)
	// Arcade start/mode buttons on the sloped deck.
	b.ledScore.addCylinder(-0.14, 0.90, 0.93, 0.36, 0.032, 0.028, 12, false, true)
	b.marqueeBulbs.addCylinder(0.14, 0.90, 0.93, 0.36, 0.032, 0.028, 12, false, true)

	// Tall rear upright stanchion column rising to the overhead boom & scoreboard.
	b.darkEnamel.addBox(0, 1.46, -0.34, 0.66, 1.32, 0.36)
	for _, sx := range []float64{-0.34, 0.34} {
		b.redWood.addBox(sx, 1.44, -0.34, 0.028, 1.18, 0.28)
		// Chrome side grab rails.
		b.chrome.addCylinder(sx*1.12, 0.92, 1.72, -0.26, 0.016, 0.016, 10, true, true)
		b.darkIron.addBox(sx*1.06, 0.96, -0.26, 0.07, 0.03, 0.04)
		b.darkIron.addBox(sx*1.06, 1.68, -0.26, 0.07, 0.03, 0.04)
	}

	// Overhead curved gooseneck boom arm extending forward to hold the speed-bag.
	b.darkEnamel.addBox(0, 2.02, -0.02, 0.42, 0.22, 0.82)
	b.redWood.addBox(0, 2.08, 0.02, 0.46, 0.08, 0.86)
	// Underside steel reinforcement channel for the punch-bag hinge.
	b.darkIron.addBox(0, 1.88, 0.14, 0.22, 0.06, 0.56)

	// Hinged overhead steel pivot arm & teardrop stitched red-leather boxing speed-bag.
	hingePivot := msttrVec3{0, 1.85, 0.30}
	// Twin steel hinge clevis cheeks & pivot pin.
	for _, hx := range []float64{-0.055, 0.055} {
		b.darkIron.addBox(hx, hingePivot.y+0.01, hingePivot.z, 0.024, 0.09, 0.10)
	}
	b.chrome.addCylinderBetween(
		msttrVec3{-0.085, hingePivot.y, hingePivot.z},
		msttrVec3{0.085, hingePivot.y, hingePivot.z},
		0.014, 0.014, 10, true, true,
	)

	// Higher score swings the speed-bag slightly backward (up into the housing) as if struck.
	bagSwing := -0.05 - 0.55*opts.Score + rng.rangeF(-0.02, 0.02)
	swivelEnd := msttrAdd3(hingePivot, msttrRotateXYZ(msttrVec3{0, -0.14, 0}, bagSwing, 0, 0))
	b.chrome.addCylinderBetween(hingePivot, swivelEnd, 0.018, 0.022, 12, true, true)

	// Pear-shaped stitched leather speed-bag built as rotated rings along its swung axis.
	bagProfile := [][2]float64{
		{0.024, 0.00},
		{0.058, -0.04},
		{0.102, -0.11},
		{0.128, -0.19},
		{0.132, -0.26},
		{0.112, -0.33},
		{0.068, -0.38},
		{0.020, -0.405},
	}
	bagSegs := 20
	// Build speed-bag along swung frame.
	bagDir := msttrNormVec(msttrRotateXYZ(msttrVec3{0, 1, 0}, bagSwing, 0, 0))
	bagRight := msttrVec3{1, 0, 0}
	bagFwd := msttrNormVec(msttrCross3(bagRight, bagDir))
	nProf := len(bagProfile)
	ringStart := make([]uint32, nProf)
	for i := 0; i < nProf; i++ {
		r, dy := bagProfile[i][0], bagProfile[i][1]
		center := msttrAdd3(swivelEnd, msttrScale3(bagDir, dy))
		v := float64(i) / float64(nProf-1)
		ringStart[i] = uint32(len(b.leather.positions))
		// Approximate outward radial/axial normal.
		var dr, dl float64
		if i == 0 {
			dr = bagProfile[1][0] - bagProfile[0][0]
			dl = bagProfile[1][1] - bagProfile[0][1]
		} else if i == nProf-1 {
			dr = bagProfile[nProf-1][0] - bagProfile[nProf-2][0]
			dl = bagProfile[nProf-1][1] - bagProfile[nProf-2][1]
		} else {
			dr = bagProfile[i+1][0] - bagProfile[i-1][0]
			dl = bagProfile[i+1][1] - bagProfile[i-1][1]
		}
		l := math.Sqrt(dr*dr + dl*dl)
		nr, nl := 1.0, 0.0
		if l > 1e-9 {
			nr = -dl / l
			nl = dr / l
		}
		for s := 0; s <= bagSegs; s++ {
			u := float64(s) / float64(bagSegs)
			ang := 2.0 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msttrAdd3(msttrScale3(bagRight, ca), msttrScale3(bagFwd, sa))
			pt := msttrAdd3(center, msttrScale3(rad, r))
			nrm := msttrAdd3(msttrScale3(rad, nr), msttrScale3(bagDir, nl))
			b.leather.addVertex(pt.x, pt.y, pt.z, nrm.x, nrm.y, nrm.z, u, v)
		}
	}
	for i := 0; i < nProf-1; i++ {
		for s := 0; s < bagSegs; s++ {
			a := ringStart[i] + uint32(s)
			c := a + 1
			d := ringStart[i+1] + uint32(s)
			e := d + 1
			b.leather.addTri(a, c, e)
			b.leather.addTri(a, e, d)
		}
	}
	// Leather crown collar & white/cream target stripe band around the speed-bag belly.
	bellyCenter := msttrAdd3(swivelEnd, msttrScale3(bagDir, -0.23))
	b.creamWood.addCylinderBetween(
		msttrAdd3(bellyCenter, msttrScale3(bagDir, -0.02)),
		msttrAdd3(bellyCenter, msttrScale3(bagDir, 0.02)),
		0.135, 0.135, 20, false, false,
	)

	// Wide overhead glowing LED digital score header cabinet.
	headerY := 2.08
	headerZ := -0.24
	b.darkEnamel.addBox(0, headerY, headerZ, 0.86, 0.38, 0.28)
	b.redWood.addBox(0, headerY+0.20, headerZ, 0.90, 0.045, 0.30)
	b.redWood.addBox(0, headerY-0.20, headerZ, 0.90, 0.045, 0.30)
	// Dark tinted display glass window on the front face of the scoreboard.
	b.glassLens.addBox(0, headerY, headerZ+0.145, 0.78, 0.28, 0.012)

	// Glowing LED digital 3-digit score readout bars (7-segment aesthetic) on the upper display.
	digitVal := int(math.Round(opts.Score * 999))
	digits := [3]int{(digitVal / 100) % 10, (digitVal / 10) % 10, digitVal % 10}
	for idx, d := range digits {
		dx := -0.20 + float64(idx)*0.20
		msttrAddSevenSegDigit(&b.ledScore, dx, headerY+0.04, headerZ+0.156, 0.11, 0.14, d)
	}

	// Illuminated strength power-meter bar graph along the bottom of the LED scoreboard.
	barCount := 12
	activeBars := int(math.Round(opts.Score * float64(barCount)))
	for i := 0; i < barCount; i++ {
		bx := -0.33 + float64(i)*0.06
		by := headerY - 0.095
		if i < activeBars {
			b.ledScore.addBox(bx, by, headerZ+0.156, 0.042, 0.045, 0.012)
		} else {
			b.darkIron.addBox(bx, by, headerZ+0.153, 0.042, 0.045, 0.008)
		}
	}

	// Emissive arcade marquee crown strips flanking the top header.
	for _, sx := range []float64{-0.415, 0.415} {
		b.marqueeBulbs.addBox(sx, headerY, headerZ+0.142, 0.024, 0.32, 0.018)
	}
}

// msttrAddSevenSegDigit adds a clean 3D LED 7-segment digit (0..9) facing +Z.
func msttrAddSevenSegDigit(m *msttrSubmesh, cx, cy, cz, w, h float64, digit int) {
	// Segment order: top, top-left, top-right, mid, bot-left, bot-right, bot.
	masks := [10][7]bool{
		{true, true, true, false, true, true, true},     // 0
		{false, false, true, false, false, true, false}, // 1
		{true, false, true, true, true, false, true},    // 2
		{true, false, true, true, false, true, true},    // 3
		{false, true, true, true, false, true, false},   // 4
		{true, true, false, true, false, true, true},    // 5
		{true, true, false, true, true, true, true},     // 6
		{true, false, true, false, false, true, false},  // 7
		{true, true, true, true, true, true, true},      // 8
		{true, true, true, true, false, true, true},     // 9
	}
	if digit < 0 || digit > 9 {
		digit = 0
	}
	seg := masks[digit]
	t := math.Min(w, h) * 0.18
	hw := w * 0.42
	hh := h * 0.46
	d := 0.010

	if seg[0] {
		m.addBox(cx, cy+hh, cz, w*0.78, t, d)
	}
	if seg[1] {
		m.addBox(cx-hw, cy+hh*0.5, cz, t, h*0.42, d)
	}
	if seg[2] {
		m.addBox(cx+hw, cy+hh*0.5, cz, t, h*0.42, d)
	}
	if seg[3] {
		m.addBox(cx, cy, cz, w*0.78, t, d)
	}
	if seg[4] {
		m.addBox(cx-hw, cy-hh*0.5, cz, t, h*0.42, d)
	}
	if seg[5] {
		m.addBox(cx+hw, cy-hh*0.5, cz, t, h*0.42, d)
	}
	if seg[6] {
		m.addBox(cx, cy-hh, cz, w*0.78, t, d)
	}
}

// msttrBuildGrip generates a Victorian boardwalk brass-and-oak coin-op grip-strength dynamometer pedestal.
func msttrBuildGrip(b *msttrBuilder, opts msttrOptions, rng *msttrRNG) {
	// Stepped molded Victorian oak plinth base.
	b.oakWood.addBox(0, 0.045, 0, 0.64, 0.09, 0.56)
	b.brass.addBox(0, 0.098, 0, 0.60, 0.018, 0.52)
	b.oakWood.addBox(0, 0.145, 0, 0.54, 0.08, 0.46)

	// Corner cast-iron claw feet under the plinth.
	for _, sx := range []float64{-0.28, 0.28} {
		for _, sz := range []float64{-0.24, 0.24} {
			b.darkIron.addSphere(sx, 0.028, sz, 0.042, 0.028, 0.042, 8, 10)
		}
	}

	// Tall fluted/paneled Victorian oak pedestal cabinet body.
	b.oakWood.addBox(0, 0.56, -0.02, 0.44, 0.76, 0.36)
	// Decorative raised oak front/side waist panels & brass corner trim strips.
	b.oakWood.addBox(0, 0.56, 0.168, 0.34, 0.60, 0.024)
	for _, sx := range []float64{-0.222, 0.222} {
		for _, sz := range []float64{-0.202, 0.162} {
			b.brass.addCylinder(sx, 0.19, 0.94, sz, 0.016, 0.016, 10, true, true)
		}
	}

	// Ornate upper pedestal cornice molding.
	b.oakWood.addBox(0, 0.965, -0.02, 0.52, 0.055, 0.44)
	b.brass.addBox(0, 0.998, -0.02, 0.54, 0.018, 0.46)

	// Front recessed brass coin-slot escutcheon plate & coin-box pull knob.
	b.brass.addBox(0, 0.72, 0.186, 0.12, 0.15, 0.016)
	b.darkIron.addBox(0, 0.74, 0.196, 0.014, 0.055, 0.008)
	b.chrome.addCylinder(0, 0.66, 0.68, 0.195, 0.014, 0.014, 10, true, true)
	// Lower coin collection drawer pull knob.
	b.brass.addSphere(0, 0.40, 0.195, 0.024, 0.024, 0.024, 8, 10)

	// Cast-iron scrollwork collar supporting the circular pressure dial housing.
	b.darkIron.addCylinder(0, 1.005, 1.09, -0.03, 0.14, 0.10, 16, true, true)
	for _, sx := range []float64{-0.16, 0.16} {
		b.darkIron.addCylinderBetween(
			msttrVec3{sx, 1.005, -0.03},
			msttrVec3{sx * 0.68, 1.18, -0.03},
			0.018, 0.016, 10, true, true,
		)
	}

	// Large circular burnished-brass pressure-dial housing on top of the pedestal.
	dialCenter := msttrVec3{0, 1.27, -0.03}
	dialR := 0.21
	// Cylindrical brass drum case oriented along Z axis.
	b.brass.addCylinderBetween(
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z - 0.065},
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z + 0.055},
		dialR, dialR, 28, true, true,
	)
	// Ornate stepped brass front bezel ring.
	b.brass.addTorus(dialCenter.x, dialCenter.y, dialCenter.z+0.058, dialR-0.005, 0.020, 28, 10, "z")
	// Crowning Victorian brass crest finial atop the dial housing.
	b.brass.addSphere(dialCenter.x, dialCenter.y+dialR+0.035, dialCenter.z, 0.028, 0.042, 0.028, 10, 12)
	b.brass.addCylinder(dialCenter.x, dialCenter.y+dialR-0.01, dialCenter.y+dialR+0.025, dialCenter.z, 0.045, 0.020, 12, false, true)

	// Cream enamel pressure-dial face & radial graduation ticks.
	b.creamWood.addCylinderBetween(
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z + 0.048},
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z + 0.056},
		dialR-0.024, dialR-0.024, 28, false, true,
	)
	// Subtle warm backlit ring inside the dial bezel when lit.
	b.marqueeBulbs.addTorus(dialCenter.x, dialCenter.y, dialCenter.z+0.060, dialR-0.032, 0.008, 24, 6, "z")

	// Radial graduation ticks across a 240-degree sweep (-120 deg to +120 deg from top).
	tickN := 13
	for i := 0; i < tickN; i++ {
		frac := float64(i) / float64(tickN-1)
		ang := (210.0 - frac*240.0) * math.Pi / 180.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		innerR := dialR - 0.068
		if i%3 == 0 {
			innerR = dialR - 0.082
		}
		outerR := dialR - 0.038
		p0 := msttrVec3{dialCenter.x + innerR*ca, dialCenter.y + innerR*sa, dialCenter.z + 0.061}
		p1 := msttrVec3{dialCenter.x + outerR*ca, dialCenter.y + outerR*sa, dialCenter.z + 0.061}
		if i >= tickN-3 {
			b.redWood.addCylinderBetween(p0, p1, 0.005, 0.005, 6, true, true)
		} else {
			b.darkIron.addCylinderBetween(p0, p1, 0.004, 0.004, 6, true, true)
		}
	}

	// Sweeping pressure indicator needle rotated by -score (0 = left/min, 1 = right/max).
	needleAng := (210.0 - opts.Score*240.0) * math.Pi / 180.0
	nc, ns := math.Cos(needleAng), math.Sin(needleAng)
	needleTail := msttrVec3{dialCenter.x - 0.038*nc, dialCenter.y - 0.038*ns, dialCenter.z + 0.068}
	needleTip := msttrVec3{dialCenter.x + (dialR-0.048)*nc, dialCenter.y + (dialR-0.048)*ns, dialCenter.z + 0.068}
	b.redWood.addCylinderBetween(needleTail, needleTip, 0.008, 0.0025, 8, true, true)
	// Central brass needle cap hub.
	b.brass.addSphere(dialCenter.x, dialCenter.y, dialCenter.z+0.072, 0.022, 0.022, 0.014, 8, 12)

	// Glass pressure-dial cover lens slightly in front of the needle.
	b.glassLens.addCylinderBetween(
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z + 0.078},
		msttrVec3{dialCenter.x, dialCenter.y, dialCenter.z + 0.083},
		dialR-0.018, dialR-0.018, 28, false, true,
	)

	// Twin spring-loaded iron squeeze handles projecting ergonomically forward from the pedestal waist.
	handleY := 0.90
	// Cast-iron mounting bracket housing on front of the pedestal cornice.
	b.darkIron.addBox(0, handleY, 0.21, 0.24, 0.08, 0.09)

	// Fixed rear iron grip bar (anchored to the pedestal bracket).
	fixedZ := 0.28
	b.darkIron.addCylinderBetween(
		msttrVec3{-0.18, handleY, fixedZ},
		msttrVec3{0.18, handleY, fixedZ},
		0.019, 0.019, 14, true, true,
	)
	for _, sx := range []float64{-0.11, 0.11} {
		b.darkIron.addCylinderBetween(
			msttrVec3{sx, handleY, 0.20},
			msttrVec3{sx, handleY, fixedZ},
			0.014, 0.014, 10, true, true,
		)
	}

	// Movable front squeeze bar pulled closer to the fixed bar as -score increases (0 = relaxed, 1 = fully squeezed).
	squeezeGap := 0.145 - 0.065*opts.Score + rng.rangeF(-0.003, 0.003)
	moveZ := fixedZ + squeezeGap
	b.darkIron.addCylinderBetween(
		msttrVec3{-0.19, handleY, moveZ},
		msttrVec3{0.19, handleY, moveZ},
		0.021, 0.021, 14, true, true,
	)
	// Brass end pommels on both grip bars.
	for _, sx := range []float64{-0.195, 0.195} {
		b.brass.addSphere(sx, handleY, moveZ, 0.024, 0.024, 0.024, 8, 10)
		b.brass.addSphere(sx*0.95, handleY, fixedZ, 0.022, 0.022, 0.022, 8, 10)
	}

	// Twin exposed coiled chrome-steel compression springs between the fixed and movable bars.
	for _, sx := range []float64{-0.105, 0.105} {
		b.chrome.addHelixSpring(
			msttrVec3{sx, handleY, fixedZ + 0.015},
			msttrVec3{sx, handleY, moveZ - 0.015},
			0.018, 0.0042, 5, 10, 6,
		)
		// Central chrome guide rod inside each spring.
		b.chrome.addCylinderBetween(
			msttrVec3{sx, handleY, 0.18},
			msttrVec3{sx, handleY, moveZ},
			0.007, 0.007, 8, true, true,
		)
	}
	// Central brass linkage rod transmitting squeeze travel into the pedestal dynamometer.
	b.brass.addCylinderBetween(
		msttrVec3{0, handleY, 0.17},
		msttrVec3{0, handleY, moveZ},
		0.010, 0.010, 10, true, true,
	)
}

type msttrMatSlot struct {
	name      string
	sub       *msttrSubmesh
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

func msttrBuild(opts msttrOptions) (*scenemodel.Built, msttrReport, error) {
	rng := msttrNewRNG(opts.Seed)
	var b msttrBuilder

	switch opts.Style {
	case "highstriker":
		msttrBuildHighStriker(&b, opts, rng)
	case "boxing":
		msttrBuildBoxing(&b, opts, rng)
	case "grip":
		msttrBuildGrip(&b, opts, rng)
	default:
		return nil, msttrReport{}, fmt.Errorf("gen mesh strengthtester: unknown style %q", opts.Style)
	}

	// Measure raw bounds, then scale to requested (Width, Depth, Height) and ground minY = 0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range b.allSubmeshes() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)
	sx := opts.Width / rawW
	sy := opts.Height / rawH
	sz := opts.Depth / rawD
	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5

	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			// Inverse-transpose normal correction for non-uniform scale.
			n := sub.normals[i]
			nx, ny, nz := msttrNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	marqueeColor := math3d.Vec4{X: 0.96, Y: 0.88, Z: 0.62, W: 1}
	marqueeEmissive := math3d.Vec3{X: 3.1, Y: 2.2, Z: 0.85}
	ledColor := math3d.Vec4{X: 0.96, Y: 0.24, Z: 0.12, W: 1}
	ledEmissive := math3d.Vec3{X: 3.6, Y: 0.72, Z: 0.18}
	if !opts.Lit {
		marqueeColor = math3d.Vec4{X: 0.58, Y: 0.56, Z: 0.50, W: 1}
		marqueeEmissive = math3d.Vec3{}
		ledColor = math3d.Vec4{X: 0.30, Y: 0.10, Z: 0.08, W: 1}
		ledEmissive = math3d.Vec3{}
	}

	slots := []msttrMatSlot{
		{
			name:      "carnival_red_wood",
			sub:       &b.redWood,
			color:     math3d.Vec4{X: 0.72, Y: 0.11, Z: 0.10, W: 1},
			roughness: 0.42,
			metallic:  0.05,
		},
		{
			name:      "carnival_cream_wood",
			sub:       &b.creamWood,
			color:     math3d.Vec4{X: 0.93, Y: 0.88, Z: 0.76, W: 1},
			roughness: 0.45,
			metallic:  0.04,
		},
		{
			name:      "oak_wood",
			sub:       &b.oakWood,
			color:     math3d.Vec4{X: 0.42, Y: 0.25, Z: 0.13, W: 1},
			roughness: 0.48,
			metallic:  0.02,
		},
		{
			name:      "burnished_brass",
			sub:       &b.brass,
			color:     math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.26, W: 1},
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "dark_iron",
			sub:       &b.darkIron,
			color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
			roughness: 0.52,
			metallic:  0.78,
		},
		{
			name:      "chrome_steel",
			sub:       &b.chrome,
			color:     math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1},
			roughness: 0.16,
			metallic:  0.96,
		},
		{
			name:      "stitched_leather",
			sub:       &b.leather,
			color:     math3d.Vec4{X: 0.56, Y: 0.09, Z: 0.08, W: 1},
			roughness: 0.54,
			metallic:  0.04,
		},
		{
			name:      "dark_enamel",
			sub:       &b.darkEnamel,
			color:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.15, W: 1},
			roughness: 0.30,
			metallic:  0.28,
		},
		{
			name:      "glass_lens",
			sub:       &b.glassLens,
			color:     math3d.Vec4{X: 0.72, Y: 0.82, Z: 0.86, W: 0.38},
			roughness: 0.10,
			metallic:  0.12,
		},
		{
			name:      "marquee_bulb_emissive",
			sub:       &b.marqueeBulbs,
			color:     marqueeColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  marqueeEmissive,
		},
		{
			name:      "led_score_emissive",
			sub:       &b.ledScore,
			color:     ledColor,
			roughness: 0.20,
			metallic:  0.04,
			emissive:  ledEmissive,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "strengthtester_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, msttrReport{}, fmt.Errorf("gen mesh strengthtester: build scene graph: %w", err)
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

	rep := msttrReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Score:       opts.Score,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   msttrCleanVec3(bMin),
		BoundsMax:   msttrCleanVec3(bMax),
	}
	return built, rep, nil
}

func msttrWriteGLB(outPath string, opts msttrOptions) (msttrReport, error) {
	built, rep, err := msttrBuild(opts)
	if err != nil {
		return msttrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msttrReport{}, fmt.Errorf("gen mesh strengthtester: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return msttrReport{}, fmt.Errorf("gen mesh strengthtester: mkdir: %w", err)
	}
	if err := msttrWriteFileAtomic(outPath, glbBytes); err != nil {
		return msttrReport{}, fmt.Errorf("gen mesh strengthtester: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msttrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshstrengthtester-*.tmp")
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
