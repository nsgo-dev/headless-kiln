package meshho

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

var MeshhouseboatCommand = &clikit.Command{
	Name:    "meshhouseboat",
	Summary: "Generate procedural floating houseboat GLBs (canal, bayou, modern)",
	Define:  mhsbtDefine,
}

const (
	mhsbtDefaultStyle  = "canal"
	mhsbtDefaultWidth  = 4.6
	mhsbtDefaultDepth  = 12.0
	mhsbtDefaultHeight = 3.8
	mhsbtDefaultLit    = true
	mhsbtDefaultSeed   = int64(1)
)

type mhsbtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mhsbtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	MinY      float64    `json:"minY"`
	MaxY      float64    `json:"maxY"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhsbtResult struct {
	clikit.Result
	mhsbtReport
}

func mhsbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mhsbtDefaultStyle, "houseboat `style`: canal, bayou, or modern")
	fs.Float64Var(&width, "width", mhsbtDefaultWidth, "overall hull beam `width` in meters (2.4..14)")
	fs.Float64Var(&depth, "depth", mhsbtDefaultDepth, "overall hull length `depth` in meters (5..32)")
	fs.Float64Var(&height, "height", mhsbtDefaultHeight, "overall houseboat `height` in meters (2.2..10)")
	fs.BoolVar(&lit, "lit", mhsbtDefaultLit, "emit warm glowing cabin windows and porch lanterns")
	fs.Int64Var(&seed, "seed", mhsbtDefaultSeed, "deterministic PRNG `seed` for plank, foliage, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh houseboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh houseboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mhsbtValidStyle(style) {
			return clikit.Usagef("-style must be canal, bayou, or modern, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 2.4 || width > 14.0 {
			return clikit.Usagef("-width must be finite and in [2.4, 14], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 5.0 || depth > 32.0 {
			return clikit.Usagef("-depth must be finite and in [5, 32], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 2.2 || height > 10.0 {
			return clikit.Usagef("-height must be finite and in [2.2, 10], got %v", height)
		}

		opts := mhsbtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhsbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhsbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshhouseboat"},
			mhsbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, mats=%d, verts=%d, tris=%d, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhsbtValidStyle(s string) bool {
	switch s {
	case "canal", "bayou", "modern":
		return true
	default:
		return false
	}
}

// mhsbtRNG is a deterministic xorshift64* PRNG.
type mhsbtRNG struct {
	state uint64
}

func mhsbtNewRNG(seed int64) *mhsbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mhsbtRNG{state: s}
}

func (r *mhsbtRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mhsbtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mhsbtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mhsbtVec is a float64 3D vector for procedural geometry construction.
type mhsbtVec struct {
	x, y, z float64
}

func mhsbtV(x, y, z float64) mhsbtVec {
	return mhsbtVec{x: x, y: y, z: z}
}

func (v mhsbtVec) add(o mhsbtVec) mhsbtVec {
	return mhsbtVec{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mhsbtVec) sub(o mhsbtVec) mhsbtVec {
	return mhsbtVec{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mhsbtVec) scale(s float64) mhsbtVec {
	return mhsbtVec{v.x * s, v.y * s, v.z * s}
}

func (v mhsbtVec) dot(o mhsbtVec) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mhsbtVec) cross(o mhsbtVec) mhsbtVec {
	return mhsbtVec{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mhsbtVec) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mhsbtVec) norm() mhsbtVec {
	l := v.length()
	if l < 1e-12 {
		return mhsbtVec{0, 1, 0}
	}
	return mhsbtVec{v.x / l, v.y / l, v.z / l}
}

func (v mhsbtVec) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mhsbtUV(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

// mhsbtSubmesh accumulates triangle geometry for one material slot.
type mhsbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhsbtSubmesh) addTri(p0, p1, p2 mhsbtVec, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-10 {
		return
	}
	n32 := n.norm().to32()
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32())
	m.normals = append(m.normals, n32, n32, n32)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mhsbtSubmesh) addTriSmooth(p0, p1, p2, n0, n1, n2 mhsbtVec, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	if e1.cross(e2).length() < 1e-10 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32())
	m.normals = append(m.normals, n0.norm().to32(), n1.norm().to32(), n2.norm().to32())
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mhsbtSubmesh) addQuad(p0, p1, p2, p3 mhsbtVec, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := p1.sub(p0)
	e2 := p2.sub(p0)
	n := e1.cross(e2)
	if n.length() < 1e-10 {
		n = p2.sub(p0).cross(p3.sub(p0))
		if n.length() < 1e-10 {
			return
		}
	}
	n32 := n.norm().to32()
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0.to32(), p1.to32(), p2.to32(), p3.to32())
	m.normals = append(m.normals, n32, n32, n32, n32)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mhsbtSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}

	p000 := mhsbtV(x0, y0, z0)
	p100 := mhsbtV(x1, y0, z0)
	p110 := mhsbtV(x1, y1, z0)
	p010 := mhsbtV(x0, y1, z0)
	p001 := mhsbtV(x0, y0, z1)
	p101 := mhsbtV(x1, y0, z1)
	p111 := mhsbtV(x1, y1, z1)
	p011 := mhsbtV(x0, y1, z1)

	// +Z front
	m.addQuad(p001, p101, p111, p011, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dy), mhsbtUV(0, dy))
	// -Z back
	m.addQuad(p100, p000, p010, p110, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dy), mhsbtUV(0, dy))
	// +X right
	m.addQuad(p101, p100, p110, p111, mhsbtUV(0, 0), mhsbtUV(dz, 0), mhsbtUV(dz, dy), mhsbtUV(0, dy))
	// -X left
	m.addQuad(p000, p001, p011, p010, mhsbtUV(0, 0), mhsbtUV(dz, 0), mhsbtUV(dz, dy), mhsbtUV(0, dy))
	// +Y top
	m.addQuad(p011, p111, p110, p010, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dz), mhsbtUV(0, dz))
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dz), mhsbtUV(0, dz))
}

// addOrientedBox emits a box centered at center with orthonormal axes ux, uy, uz and half-extents hx, hy, hz.
func (m *mhsbtSubmesh) addOrientedBox(center, ux, uy, uz mhsbtVec, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	ex := ux.scale(hx)
	ey := uy.scale(hy)
	ez := uz.scale(hz)

	pt := func(sx, sy, sz float64) mhsbtVec {
		return center.add(ex.scale(sx)).add(ey.scale(sy)).add(ez.scale(sz))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	dx, dy, dz := 2*hx, 2*hy, 2*hz
	m.addQuad(p001, p101, p111, p011, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dy), mhsbtUV(0, dy))
	m.addQuad(p100, p000, p010, p110, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dy), mhsbtUV(0, dy))
	m.addQuad(p101, p100, p110, p111, mhsbtUV(0, 0), mhsbtUV(dz, 0), mhsbtUV(dz, dy), mhsbtUV(0, dy))
	m.addQuad(p000, p001, p011, p010, mhsbtUV(0, 0), mhsbtUV(dz, 0), mhsbtUV(dz, dy), mhsbtUV(0, dy))
	m.addQuad(p011, p111, p110, p010, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dz), mhsbtUV(0, dz))
	m.addQuad(p000, p100, p101, p001, mhsbtUV(0, 0), mhsbtUV(dx, 0), mhsbtUV(dx, dz), mhsbtUV(0, dz))
}

// addTaperedCyl emits a tapered cylinder between a and b with radii rA and rB.
func (m *mhsbtSubmesh) addTaperedCyl(a, b mhsbtVec, rA, rB float64, segs int, capA, capB bool) {
	axis := b.sub(a)
	length := axis.length()
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mhsbtV(0, 1, 0)
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mhsbtV(1, 0, 0)
	}
	uAxis := up.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ringA := make([]mhsbtVec, segs)
	ringB := make([]mhsbtVec, segs)
	norms := make([]mhsbtVec, segs)

	dr := rA - rB
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := uAxis.scale(ca).add(vAxis.scale(sa))
		ringA[i] = a.add(radDir.scale(rA))
		ringB[i] = b.add(radDir.scale(rB))
		norms[i] = radDir.scale(length).add(dir.scale(dr)).norm()
	}

	circ := math.Pi * (rA + rB)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := circ * float64(i) / float64(segs)
		u1 := circ * float64(i+1) / float64(segs)
		m.addTriSmooth(ringA[i], ringA[j], ringB[j], norms[i], norms[j], norms[j],
			mhsbtUV(u0, 0), mhsbtUV(u1, 0), mhsbtUV(u1, length))
		m.addTriSmooth(ringA[i], ringB[j], ringB[i], norms[i], norms[j], norms[i],
			mhsbtUV(u0, 0), mhsbtUV(u1, length), mhsbtUV(u0, length))
	}

	if capA && rA > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(a, ringA[j], ringA[i], mhsbtUV(0.5, 0.5), mhsbtUV(1, 0.5), mhsbtUV(0.5, 1))
		}
	}
	if capB && rB > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			m.addTri(b, ringB[i], ringB[j], mhsbtUV(0.5, 0.5), mhsbtUV(1, 0.5), mhsbtUV(0.5, 1))
		}
	}
}

// addTorus emits a torus centered at center with normal along axis.
func (m *mhsbtSubmesh) addTorus(center, axis mhsbtVec, majorR, minorR float64, majSegs, minSegs int) {
	dir := axis.norm()
	ref := mhsbtV(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = mhsbtV(1, 0, 0)
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	ring := func(i, j int) (mhsbtVec, mhsbtVec) {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := uAxis.scale(ct).add(vAxis.scale(st))
		n := rad.scale(cp).add(dir.scale(sp)).norm()
		p := center.add(rad.scale(majorR + minorR*cp)).add(dir.scale(minorR * sp))
		return p, n
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			p00, n00 := ring(i, j)
			p10, n10 := ring(i+1, j)
			p11, n11 := ring(i+1, j+1)
			p01, n01 := ring(i, j+1)
			u0, u1 := float64(i)/float64(majSegs), float64(i+1)/float64(majSegs)
			v0, v1 := float64(j)/float64(minSegs), float64(j+1)/float64(minSegs)
			m.addTriSmooth(p00, p10, p11, n00, n10, n11, mhsbtUV(u0, v0), mhsbtUV(u1, v0), mhsbtUV(u1, v1))
			m.addTriSmooth(p00, p11, p01, n00, n11, n01, mhsbtUV(u0, v0), mhsbtUV(u1, v1), mhsbtUV(u0, v1))
		}
	}
}

// addSphere emits a UV sphere or ellipsoid centered at center.
func (m *mhsbtSubmesh) addSphere(center mhsbtVec, rx, ry, rz float64, rings, slices int) {
	if rings < 3 || slices < 4 {
		return
	}
	ptNorm := func(i, j int) (mhsbtVec, mhsbtVec) {
		phi := math.Pi * float64(i) / float64(rings)
		theta := 2.0 * math.Pi * float64(j) / float64(slices)
		sp, cp := math.Sin(phi), math.Cos(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		nx, ny, nz := sp*ct, cp, sp*st
		p := mhsbtV(center.x+rx*nx, center.y+ry*ny, center.z+rz*nz)
		n := mhsbtV(nx/math.Max(rx, 1e-4), ny/math.Max(ry, 1e-4), nz/math.Max(rz, 1e-4)).norm()
		return p, n
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < slices; j++ {
			p00, n00 := ptNorm(i, j)
			p10, n10 := ptNorm(i+1, j)
			p11, n11 := ptNorm(i+1, j+1)
			p01, n01 := ptNorm(i, j+1)
			u0, u1 := float64(j)/float64(slices), float64(j+1)/float64(slices)
			v0, v1 := float64(i)/float64(rings), float64(i+1)/float64(rings)
			if i > 0 {
				m.addTriSmooth(p00, p01, p11, n00, n01, n11, mhsbtUV(u0, v0), mhsbtUV(u1, v0), mhsbtUV(u1, v1))
			}
			if i < rings-1 {
				m.addTriSmooth(p00, p11, p10, n00, n11, n10, mhsbtUV(u0, v0), mhsbtUV(u1, v1), mhsbtUV(u0, v1))
			}
		}
	}
}

// addHullLoft builds a closed lofted hull from ordered Z-stations.
// Each station is a slice of (x, y) cross-section points ordered counter-clockwise when looking toward -Z.
func (m *mhsbtSubmesh) addHullLoft(stations []struct {
	z   float64
	pts [][2]float64
}) {
	if len(stations) < 2 {
		return
	}
	nPts := len(stations[0].pts)
	if nPts < 3 {
		return
	}
	for s := 0; s < len(stations)-1; s++ {
		st0, st1 := stations[s], stations[s+1]
		dz := math.Abs(st1.z - st0.z)
		vDist := 0.0
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			p0 := mhsbtV(st0.pts[i][0], st0.pts[i][1], st0.z)
			p1 := mhsbtV(st0.pts[j][0], st0.pts[j][1], st0.z)
			p2 := mhsbtV(st1.pts[j][0], st1.pts[j][1], st1.z)
			p3 := mhsbtV(st1.pts[i][0], st1.pts[i][1], st1.z)
			seg := p1.sub(p0).length()
			m.addQuad(p0, p1, p2, p3,
				mhsbtUV(0, vDist), mhsbtUV(0, vDist+seg),
				mhsbtUV(dz, vDist+seg), mhsbtUV(dz, vDist))
			vDist += seg
		}
	}

	// Cap aft (-Z, stations[0]) and bow (+Z, stations[last]) transoms.
	capEnd := func(st struct {
		z   float64
		pts [][2]float64
	}, flip bool) {
		cx, cy := 0.0, 0.0
		for _, p := range st.pts {
			cx += p[0]
			cy += p[1]
		}
		cx /= float64(nPts)
		cy /= float64(nPts)
		c := mhsbtV(cx, cy, st.z)
		for i := 0; i < nPts; i++ {
			j := (i + 1) % nPts
			a := mhsbtV(st.pts[i][0], st.pts[i][1], st.z)
			b := mhsbtV(st.pts[j][0], st.pts[j][1], st.z)
			if flip {
				m.addTri(c, a, b, mhsbtUV(cx, cy), mhsbtUV(a.x, a.y), mhsbtUV(b.x, b.y))
			} else {
				m.addTri(c, b, a, mhsbtUV(cx, cy), mhsbtUV(b.x, b.y), mhsbtUV(a.x, a.y))
			}
		}
	}
	capEnd(stations[0], false)
	capEnd(stations[len(stations)-1], true)
}

// mhsbtGeom holds all material-separated submeshes for a houseboat.
type mhsbtGeom struct {
	hull    mhsbtSubmesh
	deck    mhsbtSubmesh
	wall    mhsbtSubmesh
	trim    mhsbtSubmesh
	roof    mhsbtSubmesh
	metal   mhsbtSubmesh
	glass   mhsbtSubmesh
	glow    mhsbtSubmesh
	accent  mhsbtSubmesh
	foliage mhsbtSubmesh
}

// mhsbtPalette defines style-specific PBR materials.
type mhsbtPalette struct {
	hull    scenemodel.Material
	deck    scenemodel.Material
	wall    scenemodel.Material
	trim    scenemodel.Material
	roof    scenemodel.Material
	metal   scenemodel.Material
	glass   scenemodel.Material
	glow    scenemodel.Material
	accent  scenemodel.Material
	foliage scenemodel.Material
}

func mhsbtBuildPalette(style string, lit bool) mhsbtPalette {
	var p mhsbtPalette
	switch style {
	case "canal":
		p.hull = scenemodel.Material{
			Name:      "houseboat_barge_steel",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.16, W: 1},
			Roughness: 0.58,
			Metallic:  0.65,
		}
		p.deck = scenemodel.Material{
			Name:      "houseboat_teak_deck",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.29, Z: 0.16, W: 1},
			Roughness: 0.72,
			Metallic:  0.02,
		}
		p.wall = scenemodel.Material{
			Name:      "houseboat_canal_timber",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.24, W: 1},
			Roughness: 0.62,
			Metallic:  0.03,
		}
		p.trim = scenemodel.Material{
			Name:      "houseboat_cream_trim",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.78, W: 1},
			Roughness: 0.48,
			Metallic:  0.02,
		}
		p.roof = scenemodel.Material{
			Name:      "houseboat_tar_roof",
			BaseColor: math3d.Vec4{X: 0.21, Y: 0.22, Z: 0.24, W: 1},
			Roughness: 0.84,
			Metallic:  0.08,
		}
		p.metal = scenemodel.Material{
			Name:      "houseboat_iron_hardware",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1},
			Roughness: 0.42,
			Metallic:  0.86,
		}
		p.glass = scenemodel.Material{
			Name:      "houseboat_window_glass",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.20, Z: 0.26, W: 1},
			Roughness: 0.12,
			Metallic:  0.18,
		}
		p.accent = scenemodel.Material{
			Name:      "houseboat_dutch_terracotta",
			BaseColor: math3d.Vec4{X: 0.68, Y: 0.24, Z: 0.16, W: 1},
			Roughness: 0.66,
			Metallic:  0.02,
		}
		p.foliage = scenemodel.Material{
			Name:      "houseboat_planter_foliage",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.42, Z: 0.16, W: 1},
			Roughness: 0.82,
			Metallic:  0.0,
		}
	case "bayou":
		p.hull = scenemodel.Material{
			Name:      "houseboat_pontoon_cypress",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.20, Z: 0.15, W: 1},
			Roughness: 0.88,
			Metallic:  0.04,
		}
		p.deck = scenemodel.Material{
			Name:      "houseboat_weathered_deck",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.37, Z: 0.30, W: 1},
			Roughness: 0.86,
			Metallic:  0.0,
		}
		p.wall = scenemodel.Material{
			Name:      "houseboat_cypress_shack",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.28, Z: 0.20, W: 1},
			Roughness: 0.88,
			Metallic:  0.0,
		}
		p.trim = scenemodel.Material{
			Name:      "houseboat_bayou_trim",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.21, Z: 0.16, W: 1},
			Roughness: 0.84,
			Metallic:  0.02,
		}
		p.roof = scenemodel.Material{
			Name:      "houseboat_corrugated_tin",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.44, W: 1},
			Roughness: 0.54,
			Metallic:  0.74,
		}
		p.metal = scenemodel.Material{
			Name:      "houseboat_rusted_iron",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.20, Z: 0.13, W: 1},
			Roughness: 0.68,
			Metallic:  0.62,
		}
		p.glass = scenemodel.Material{
			Name:      "houseboat_shack_glass",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.22, Z: 0.22, W: 1},
			Roughness: 0.22,
			Metallic:  0.12,
		}
		p.accent = scenemodel.Material{
			Name:      "houseboat_bayou_accent",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.44, Z: 0.44, W: 1},
			Roughness: 0.72,
			Metallic:  0.04,
		}
		p.foliage = scenemodel.Material{
			Name:      "houseboat_swamp_reeds",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.36, Z: 0.15, W: 1},
			Roughness: 0.86,
			Metallic:  0.0,
		}
	default: // modern
		p.hull = scenemodel.Material{
			Name:      "houseboat_composite_hull",
			BaseColor: math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1},
			Roughness: 0.36,
			Metallic:  0.52,
		}
		p.deck = scenemodel.Material{
			Name:      "houseboat_cedar_deck",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.38, Z: 0.22, W: 1},
			Roughness: 0.64,
			Metallic:  0.02,
		}
		p.wall = scenemodel.Material{
			Name:      "houseboat_modern_cedar",
			BaseColor: math3d.Vec4{X: 0.50, Y: 0.31, Z: 0.18, W: 1},
			Roughness: 0.58,
			Metallic:  0.02,
		}
		p.trim = scenemodel.Material{
			Name:      "houseboat_anodized_frame",
			BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1},
			Roughness: 0.32,
			Metallic:  0.84,
		}
		p.roof = scenemodel.Material{
			Name:      "houseboat_modern_fascia",
			BaseColor: math3d.Vec4{X: 0.86, Y: 0.87, Z: 0.89, W: 1},
			Roughness: 0.42,
			Metallic:  0.06,
		}
		p.metal = scenemodel.Material{
			Name:      "houseboat_brushed_steel",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		p.glass = scenemodel.Material{
			Name:      "houseboat_architectural_glass",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.22, Z: 0.30, W: 1},
			Roughness: 0.08,
			Metallic:  0.22,
		}
		p.accent = scenemodel.Material{
			Name:      "houseboat_solar_cell",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.28, W: 1},
			Roughness: 0.18,
			Metallic:  0.48,
		}
		p.foliage = scenemodel.Material{
			Name:      "houseboat_terrace_shrub",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.44, Z: 0.20, W: 1},
			Roughness: 0.78,
			Metallic:  0.0,
		}
	}

	if lit {
		switch style {
		case "bayou":
			p.glow = scenemodel.Material{
				Name:      "houseboat_warm_glow",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.44, W: 1},
				Roughness: 0.20,
				Metallic:  0.02,
				Emissive:  math3d.Vec3{X: 2.6, Y: 1.45, Z: 0.42},
			}
		case "modern":
			p.glow = scenemodel.Material{
				Name:      "houseboat_warm_glow",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.70, W: 1},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.2, Y: 1.75, Z: 1.05},
			}
		default:
			p.glow = scenemodel.Material{
				Name:      "houseboat_warm_glow",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.86, Z: 0.56, W: 1},
				Roughness: 0.18,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: 2.5, Y: 1.65, Z: 0.62},
			}
		}
	} else {
		p.glow = scenemodel.Material{
			Name:      "houseboat_unlit_window",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.26, W: 1},
			Roughness: 0.14,
			Metallic:  0.18,
		}
	}
	return p
}

// Shared architectural & nautical prop helpers.

// mhsbtAddCleat adds a nautical horn mooring cleat oriented along Z.
func mhsbtAddCleat(m *mhsbtSubmesh, x, y, z, scale float64) {
	// Base plate.
	m.addBox(x-0.055*scale, y, z-0.11*scale, x+0.055*scale, y+0.024*scale, z+0.11*scale)
	// Twin stanchion legs.
	m.addBox(x-0.026*scale, y+0.022*scale, z-0.065*scale, x+0.026*scale, y+0.085*scale, z-0.022*scale)
	m.addBox(x-0.026*scale, y+0.022*scale, z+0.022*scale, x+0.026*scale, y+0.085*scale, z+0.065*scale)
	// Swept horn bar.
	m.addTaperedCyl(mhsbtV(x, y+0.095*scale, z-0.18*scale), mhsbtV(x, y+0.095*scale, z+0.18*scale),
		0.018*scale, 0.018*scale, 8, true, true)
	m.addBox(x-0.032*scale, y+0.075*scale, z-0.15*scale, x+0.032*scale, y+0.115*scale, z+0.15*scale)
}

// mhsbtAddFender adds a cylindrical hanging hull fender on the port (-1) or starboard (+1) side.
func mhsbtAddFender(g *mhsbtGeom, x, yTop, z, sideSign float64) {
	fx := x + sideSign*0.10
	g.metal.addTaperedCyl(mhsbtV(x, yTop+0.04, z), mhsbtV(fx, yTop-0.12, z), 0.012, 0.012, 6, false, false)
	g.hull.addTaperedCyl(mhsbtV(fx, yTop-0.56, z), mhsbtV(fx, yTop-0.12, z), 0.09, 0.09, 10, true, true)
	g.hull.addSphere(mhsbtV(fx, yTop-0.12, z), 0.09, 0.07, 0.09, 4, 8)
	g.hull.addSphere(mhsbtV(fx, yTop-0.56, z), 0.09, 0.07, 0.09, 4, 8)
}

// mhsbtAddPlankDeck lays individual timber planks running along Z with subtle seed variation.
func mhsbtAddPlankDeck(m *mhsbtSubmesh, x0, x1, yTop, thick, z0, z1, plankW float64, rng *mhsbtRNG) {
	span := x1 - x0
	if span < 0.05 || z1-z0 < 0.05 {
		return
	}
	count := int(math.Max(2, math.Round(span/plankW)))
	step := span / float64(count)
	gap := math.Min(0.012, step*0.08)
	for i := 0; i < count; i++ {
		px0 := x0 + float64(i)*step + gap*0.5
		px1 := x0 + float64(i+1)*step - gap*0.5
		jitter := rng.rangeFloat(-0.004, 0.004)
		m.addBox(px0, yTop-thick, z0, px1, yTop+jitter, z1)
	}
}

// mhsbtAddRailingSegment builds a vertical-post railing between (x0,z0) and (x1,z1).
func mhsbtAddRailingSegment(postMesh, railMesh *mhsbtSubmesh, x0, z0, x1, z1, yBase, height float64, posts int, midRail bool) {
	if posts < 2 {
		posts = 2
	}
	dx := x1 - x0
	dz := z1 - z0
	segLen := math.Hypot(dx, dz)
	if segLen < 0.05 {
		return
	}
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := x0 + dx*t
		pz := z0 + dz*t
		postMesh.addBox(px-0.032, yBase, pz-0.032, px+0.032, yBase+height, pz+0.032)
	}
	// Top rail.
	dir := mhsbtV(dx/segLen, 0, dz/segLen)
	perp := mhsbtV(-dir.z, 0, dir.x)
	center := mhsbtV((x0+x1)*0.5, yBase+height-0.025, (z0+z1)*0.5)
	railMesh.addOrientedBox(center, dir, mhsbtV(0, 1, 0), perp, segLen*0.5+0.03, 0.028, 0.038)
	if midRail {
		midC := mhsbtV((x0+x1)*0.5, yBase+height*0.52, (z0+z1)*0.5)
		railMesh.addOrientedBox(midC, dir, mhsbtV(0, 1, 0), perp, segLen*0.5, 0.020, 0.024)
		lowC := mhsbtV((x0+x1)*0.5, yBase+height*0.18, (z0+z1)*0.5)
		railMesh.addOrientedBox(lowC, dir, mhsbtV(0, 1, 0), perp, segLen*0.5, 0.018, 0.022)
	}
}

// mhsbtAddWindowX mounts a framed multi-pane window on an X-facing wall (sideSign = -1 port, +1 starboard).
func mhsbtAddWindowX(g *mhsbtGeom, wallX, y0, y1, z0, z1, sideSign float64, panesZ, panesY int, withShutters bool) {
	frameT := 0.055
	depth := 0.075
	outX := wallX + sideSign*depth
	inX := wallX - sideSign*0.02

	// Perimeter frame.
	g.trim.addBox(inX, y0, z0, outX, y0+frameT, z1)
	g.trim.addBox(inX, y1-frameT, z0, outX, y1, z1)
	g.trim.addBox(inX, y0, z0, outX, y1, z0+frameT)
	g.trim.addBox(inX, y0, z1-frameT, outX, y1, z1)
	// Projecting sill.
	g.trim.addBox(inX, y0-0.03, z0-0.05, wallX+sideSign*(depth+0.04), y0+0.02, z1+0.05)

	// Mullions.
	for i := 1; i < panesZ; i++ {
		mz := z0 + (z1-z0)*float64(i)/float64(panesZ)
		g.trim.addBox(inX, y0+frameT, mz-0.018, outX-sideSign*0.01, y1-frameT, mz+0.018)
	}
	for j := 1; j < panesY; j++ {
		my := y0 + (y1-y0)*float64(j)/float64(panesY)
		g.trim.addBox(inX, my-0.018, z0+frameT, outX-sideSign*0.01, my+0.018, z1-frameT)
	}

	// Window pane routed to glow material (emissive when lit, dark glass when unlit).
	paneX0 := wallX + sideSign*0.012
	paneX1 := wallX + sideSign*0.042
	g.glow.addBox(paneX0, y0+frameT*0.8, z0+frameT*0.8, paneX1, y1-frameT*0.8, z1-frameT*0.8)

	if withShutters {
		shW := math.Min(0.26, (z1-z0)*0.32)
		sx0 := wallX + sideSign*0.015
		sx1 := wallX + sideSign*0.055
		g.accent.addBox(sx0, y0+0.02, z0-shW-0.02, sx1, y1-0.02, z0-0.02)
		g.accent.addBox(sx0, y0+0.02, z1+0.02, sx1, y1-0.02, z1+shW+0.02)
	}
}

// mhsbtAddWindowZ mounts a framed multi-pane window on a Z-facing bulkhead (frontSign = +1 bow, -1 stern).
func mhsbtAddWindowZ(g *mhsbtGeom, x0, x1, y0, y1, wallZ, frontSign float64, panesX, panesY int) {
	frameT := 0.055
	depth := 0.075
	outZ := wallZ + frontSign*depth
	inZ := wallZ - frontSign*0.02

	g.trim.addBox(x0, y0, inZ, x1, y0+frameT, outZ)
	g.trim.addBox(x0, y1-frameT, inZ, x1, y1, outZ)
	g.trim.addBox(x0, y0, inZ, x0+frameT, y1, outZ)
	g.trim.addBox(x1-frameT, y0, inZ, x1, y1, outZ)
	g.trim.addBox(x0-0.04, y0-0.03, inZ, x1+0.04, y0+0.02, wallZ+frontSign*(depth+0.04))

	for i := 1; i < panesX; i++ {
		mx := x0 + (x1-x0)*float64(i)/float64(panesX)
		g.trim.addBox(mx-0.018, y0+frameT, inZ, mx+0.018, y1-frameT, outZ-frontSign*0.01)
	}
	for j := 1; j < panesY; j++ {
		my := y0 + (y1-y0)*float64(j)/float64(panesY)
		g.trim.addBox(x0+frameT, my-0.018, inZ, x1-frameT, my+0.018, outZ-frontSign*0.01)
	}

	paneZ0 := wallZ + frontSign*0.012
	paneZ1 := wallZ + frontSign*0.042
	g.glow.addBox(x0+frameT*0.8, y0+frameT*0.8, paneZ0, x1-frameT*0.8, y1-frameT*0.8, paneZ1)
}

// mhsbtAddDoorZ mounts an entry door with frame, upper glazing, and handle on a Z-facing bulkhead.
func mhsbtAddDoorZ(g *mhsbtGeom, cx, y0, y1, width, wallZ, frontSign float64, doorMesh *mhsbtSubmesh) {
	x0, x1 := cx-width*0.5, cx+width*0.5
	frameT := 0.065
	outZ := wallZ + frontSign*0.08
	inZ := wallZ - frontSign*0.02

	// Jambs, header, threshold.
	g.trim.addBox(x0-frameT, y0, inZ, x0, y1+frameT, outZ)
	g.trim.addBox(x1, y0, inZ, x1+frameT, y1+frameT, outZ)
	g.trim.addBox(x0-frameT, y1, inZ, x1+frameT, y1+frameT, outZ)
	g.trim.addBox(x0-frameT, y0, inZ, x1+frameT, y0+0.04, outZ+frontSign*0.03)

	// Door leaf.
	leafZ0 := wallZ + frontSign*0.005
	leafZ1 := wallZ + frontSign*0.055
	doorMesh.addBox(x0+0.01, y0+0.04, leafZ0, x1-0.01, y1-0.01, leafZ1)

	// Upper window lite.
	midY := y0 + (y1-y0)*0.56
	g.glow.addBox(x0+width*0.18, midY, wallZ+frontSign*0.02, x1-width*0.18, y1-0.14, wallZ+frontSign*0.068)
	g.trim.addBox(cx-0.014, midY, wallZ+frontSign*0.03, cx+0.014, y1-0.14, wallZ+frontSign*0.074)

	// Handle.
	hx := x1 - 0.14
	hy := y0 + (y1-y0)*0.48
	g.metal.addBox(hx-0.018, hy-0.06, leafZ1, hx+0.018, hy+0.06, leafZ1+frontSign*0.045)
}

// mhsbtAddLantern mounts a wall-bracket or hanging porch lantern.
func mhsbtAddLantern(g *mhsbtGeom, x, y, z, attachX, attachY, attachZ float64) {
	// Bracket arm or suspension chain.
	g.metal.addTaperedCyl(mhsbtV(attachX, attachY, attachZ), mhsbtV(x, y+0.13, z), 0.012, 0.012, 6, true, true)
	// Top hood & bottom base.
	g.metal.addTaperedCyl(mhsbtV(x, y+0.09, z), mhsbtV(x, y+0.15, z), 0.095, 0.025, 8, true, true)
	g.metal.addTaperedCyl(mhsbtV(x, y-0.11, z), mhsbtV(x, y-0.08, z), 0.068, 0.08, 8, true, true)
	// Glowing glass cylinder.
	g.glow.addTaperedCyl(mhsbtV(x, y-0.08, z), mhsbtV(x, y+0.09, z), 0.058, 0.064, 8, true, true)
	// 4 protective cage rods.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := x + math.Cos(ang)*0.072
		rz := z + math.Sin(ang)*0.072
		g.metal.addTaperedCyl(mhsbtV(rx, y-0.09, rz), mhsbtV(rx, y+0.10, rz), 0.008, 0.008, 5, false, false)
	}
}

// mhsbtAddLadder adds a vertical access ladder facing -Z or +Z.
func mhsbtAddLadder(railMesh, rungMesh *mhsbtSubmesh, cx, y0, y1, z, width float64) {
	if y1-y0 < 0.4 {
		return
	}
	lx := cx - width*0.5
	rx := cx + width*0.5
	railMesh.addTaperedCyl(mhsbtV(lx, y0, z), mhsbtV(lx, y1+0.25, z), 0.022, 0.022, 8, true, true)
	railMesh.addTaperedCyl(mhsbtV(rx, y0, z), mhsbtV(rx, y1+0.25, z), 0.022, 0.022, 8, true, true)
	rungs := int(math.Max(3, math.Round((y1-y0)/0.30)))
	for i := 1; i <= rungs; i++ {
		ry := y0 + (y1-y0)*float64(i)/float64(rungs+1)
		rungMesh.addTaperedCyl(mhsbtV(lx, ry, z), mhsbtV(rx, ry, z), 0.015, 0.015, 8, false, false)
	}
}

// mhsbtAddFlowerBox adds a planter box with clustered foliage spheres on an X-facing wall.
func mhsbtAddFlowerBox(g *mhsbtGeom, wallX, yTop, z0, z1, sideSign float64, rng *mhsbtRNG) {
	bx0 := wallX + sideSign*0.03
	bx1 := wallX + sideSign*0.25
	g.accent.addBox(bx0, yTop-0.19, z0, bx1, yTop, z1)
	g.trim.addBox(bx0-sideSign*0.01, yTop-0.02, z0-0.01, bx1+sideSign*0.01, yTop+0.015, z1+0.01)

	cx := (bx0 + bx1) * 0.5
	count := int(math.Max(3, math.Round((z1-z0)/0.22)))
	for i := 0; i < count; i++ {
		fz := z0 + 0.09 + (z1-z0-0.18)*float64(i)/float64(math.Max(1, float64(count-1)))
		r := rng.rangeFloat(0.085, 0.125)
		g.foliage.addSphere(mhsbtV(cx+rng.rangeFloat(-0.02, 0.02), yTop+r*0.55, fz), r, r*0.85, r, 4, 7)
		if i%2 == 0 {
			// Small flower blossom accent.
			g.accent.addSphere(mhsbtV(cx+sideSign*0.04, yTop+r*0.95, fz+rng.rangeFloat(-0.03, 0.03)), 0.035, 0.032, 0.035, 3, 6)
		}
	}
}

// mhsbtAddBicycle builds a compact Dutch bicycle parked on the canal deck.
func mhsbtAddBicycle(g *mhsbtGeom, cx, yBase, cz, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	loc := func(lx, ly, lz float64) mhsbtVec {
		return mhsbtV(cx+lx*cy-lz*sy, yBase+ly, cz+lx*sy+lz*cy)
	}
	wheelAxis := mhsbtV(-sy, 0, cy)

	wheelR := 0.30
	// Rear & front wheels (tire + rim).
	rearHub := loc(-0.52, wheelR, 0)
	frontHub := loc(0.52, wheelR, 0)
	g.hull.addTorus(rearHub, wheelAxis, wheelR, 0.028, 16, 8)
	g.hull.addTorus(frontHub, wheelAxis, wheelR, 0.028, 16, 8)
	g.metal.addTorus(rearHub, wheelAxis, wheelR-0.03, 0.012, 14, 6)
	g.metal.addTorus(frontHub, wheelAxis, wheelR-0.03, 0.012, 14, 6)

	// Diamond frame + forks.
	bb := loc(-0.06, 0.28, 0)
	seatTop := loc(-0.22, 0.78, 0)
	headBot := loc(0.38, 0.62, 0)
	headTop := loc(0.35, 0.84, 0)

	g.accent.addTaperedCyl(rearHub, bb, 0.014, 0.014, 6, true, true)
	g.accent.addTaperedCyl(rearHub, seatTop, 0.014, 0.014, 6, true, true)
	g.accent.addTaperedCyl(bb, seatTop, 0.016, 0.016, 6, true, true)
	g.accent.addTaperedCyl(bb, headBot, 0.016, 0.016, 6, true, true)
	g.accent.addTaperedCyl(seatTop, headTop, 0.015, 0.015, 6, true, true)
	g.accent.addTaperedCyl(headBot, headTop, 0.017, 0.017, 6, true, true)
	g.accent.addTaperedCyl(frontHub, headBot, 0.014, 0.014, 6, true, true)

	// Handlebars & stem.
	stemTop := loc(0.33, 0.96, 0)
	g.metal.addTaperedCyl(headTop, stemTop, 0.013, 0.013, 6, true, true)
	g.metal.addTaperedCyl(loc(0.28, 0.96, -0.26), loc(0.28, 0.96, 0.26), 0.013, 0.013, 6, true, true)

	// Saddle.
	g.metal.addTaperedCyl(seatTop, loc(-0.24, 0.88, 0), 0.013, 0.013, 6, true, true)
	g.deck.addOrientedBox(loc(-0.25, 0.90, 0), mhsbtV(cy, 0, sy), mhsbtV(0, 1, 0), wheelAxis, 0.12, 0.03, 0.075)
}

// Style 1: Amsterdam Canal Barge Houseboat ("canal").
func mhsbtBuildCanal(g *mhsbtGeom, opts mhsbtOptions, rng *mhsbtRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	hullH := math.Min(1.05, h*0.27)
	deckY := hullH * 0.88
	coamingY := hullH + 0.14
	cabinWallH := math.Max(1.65, h*0.54)
	eaveY := deckY + cabinWallH
	roofCrown := math.Min(0.42, h*0.10)

	// 1. Dark steel Dutch barge hull (lofted flared stations with tapered bow & stern).
	makeStation := func(z, widthScale, botScale, sheerLift float64) struct {
		z   float64
		pts [][2]float64
	} {
		tw := halfW * widthScale
		bw := halfW * botScale
		y0 := sheerLift * 0.45
		yChine := hullH*0.36 + sheerLift*0.3
		yTop := hullH + sheerLift
		return struct {
			z   float64
			pts [][2]float64
		}{
			z: z,
			pts: [][2]float64{
				{-bw, y0},
				{bw, y0},
				{tw * 0.96, yChine},
				{tw, yTop},
				{-tw, yTop},
				{-tw * 0.96, yChine},
			},
		}
	}
	stations := []struct {
		z   float64
		pts [][2]float64
	}{
		makeStation(-halfD, 0.64, 0.46, 0.10),
		makeStation(-halfD*0.84, 0.94, 0.78, 0.03),
		makeStation(-halfD*0.55, 1.00, 0.86, 0.0),
		makeStation(halfD*0.55, 1.00, 0.86, 0.0),
		makeStation(halfD*0.84, 0.92, 0.74, 0.04),
		makeStation(halfD, 0.52, 0.34, 0.14),
	}
	g.hull.addHullLoft(stations)

	// Keel rubbing strakes on underside.
	g.hull.addBox(-halfW*0.42, -0.05, -halfD*0.78, -halfW*0.35, 0.04, halfD*0.78)
	g.hull.addBox(halfW*0.35, -0.05, -halfD*0.78, halfW*0.42, 0.04, halfD*0.78)

	// Perimeter steel gunwale coaming & heavy rub-rail.
	railZ0, railZ1 := -halfD*0.84, halfD*0.84
	g.hull.addBox(-halfW-0.06, hullH-0.14, railZ0, -halfW+0.02, hullH-0.02, railZ1)
	g.hull.addBox(halfW-0.02, hullH-0.14, railZ0, halfW+0.06, hullH-0.02, railZ1)
	g.hull.addBox(-halfW+0.02, hullH, railZ0, -halfW+0.12, coamingY, railZ1)
	g.hull.addBox(halfW-0.12, hullH, railZ0, halfW-0.02, coamingY, railZ1)

	// Mooring cleats & hanging fenders along both gunwales.
	for _, sx := range []float64{-1.0, 1.0} {
		cx := sx * (halfW - 0.07)
		for _, cz := range []float64{-halfD * 0.76, 0, halfD * 0.76} {
			mhsbtAddCleat(&g.metal, cx, coamingY, cz, 0.95)
		}
		for _, fz := range []float64{-halfD * 0.42, halfD * 0.42} {
			mhsbtAddFender(g, sx*halfW, hullH-0.05, fz, sx)
		}
	}

	// 2. Fore and aft teak veranda decks.
	cabZ0 := -halfD * 0.56
	cabZ1 := halfD * 0.50
	cabHalfW := halfW - 0.24
	mhsbtAddPlankDeck(&g.deck, -halfW*0.86, halfW*0.86, deckY, 0.08, cabZ1, halfD*0.86, 0.18, rng)
	mhsbtAddPlankDeck(&g.deck, -halfW*0.86, halfW*0.86, deckY, 0.08, -halfD*0.86, cabZ0, 0.18, rng)
	// Narrow side walkways.
	g.deck.addBox(-halfW+0.12, deckY-0.06, cabZ0, -cabHalfW, deckY, cabZ1)
	g.deck.addBox(cabHalfW, deckY-0.06, cabZ0, halfW-0.12, deckY, cabZ1)

	// Fore and aft deck safety railings.
	railH := 0.88
	mhsbtAddRailingSegment(&g.metal, &g.deck, -halfW*0.84, cabZ1, -halfW*0.84, halfD*0.82, deckY, railH, 3, true)
	mhsbtAddRailingSegment(&g.metal, &g.deck, halfW*0.84, cabZ1, halfW*0.84, halfD*0.82, deckY, railH, 3, true)
	mhsbtAddRailingSegment(&g.metal, &g.deck, -halfW*0.84, halfD*0.82, halfW*0.84, halfD*0.82, deckY, railH, 4, true)

	mhsbtAddRailingSegment(&g.metal, &g.deck, -halfW*0.84, -halfD*0.82, -halfW*0.84, cabZ0, deckY, railH, 3, true)
	mhsbtAddRailingSegment(&g.metal, &g.deck, halfW*0.84, -halfD*0.82, halfW*0.84, cabZ0, deckY, railH, 3, true)
	mhsbtAddRailingSegment(&g.metal, &g.deck, -halfW*0.84, -halfD*0.82, halfW*0.84, -halfD*0.82, deckY, railH, 4, true)

	// 3. Main painted timber cabin with clapboard strakes & cream trim.
	g.wall.addBox(-cabHalfW, deckY, cabZ0, cabHalfW, eaveY, cabZ1)
	// Horizontal clapboard siding courses.
	courses := int(math.Max(6, math.Round(cabinWallH/0.22)))
	for i := 0; i < courses; i++ {
		cy0 := deckY + cabinWallH*float64(i)/float64(courses)
		cy1 := cy0 + 0.035
		g.wall.addBox(-cabHalfW-0.025, cy0, cabZ0-0.015, cabHalfW+0.025, cy1, cabZ1+0.015)
	}
	// Cream corner pilasters & top cornice band.
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{cabZ0, cabZ1} {
			g.trim.addBox(sx*cabHalfW-0.065, deckY, sz-0.065, sx*cabHalfW+0.065, eaveY+0.04, sz+0.065)
		}
	}
	g.trim.addBox(-cabHalfW-0.10, eaveY-0.06, cabZ0-0.10, cabHalfW+0.10, eaveY+0.08, cabZ1+0.10)

	// Side Dutch casement windows with shutters & flower boxes.
	cabLen := cabZ1 - cabZ0
	winCount := int(math.Max(2, math.Min(5, math.Round(cabLen/2.1))))
	winY0 := deckY + cabinWallH*0.30
	winY1 := deckY + cabinWallH*0.80
	for i := 0; i < winCount; i++ {
		seg0 := cabZ0 + 0.35 + (cabLen-0.70)*float64(i)/float64(winCount)
		seg1 := cabZ0 + 0.35 + (cabLen-0.70)*float64(i+1)/float64(winCount)
		wc := (seg0 + seg1) * 0.5
		ww := math.Min(1.05, (seg1-seg0)*0.58)
		for _, sx := range []float64{-1.0, 1.0} {
			mhsbtAddWindowX(g, sx*cabHalfW, winY0, winY1, wc-ww*0.5, wc+ww*0.5, sx, 2, 2, true)
			mhsbtAddFlowerBox(g, sx*cabHalfW, winY0-0.04, wc-ww*0.48, wc+ww*0.48, sx, rng)
		}
	}

	// Front entry door, bow window, & warm porch lanterns.
	doorW := math.Min(0.96, cabHalfW*0.55)
	doorCX := -cabHalfW * 0.32
	mhsbtAddDoorZ(g, doorCX, deckY, deckY+math.Min(1.92, cabinWallH*0.88), doorW, cabZ1, 1.0, &g.accent)
	if cabHalfW > 1.25 {
		mhsbtAddWindowZ(g, cabHalfW*0.08, cabHalfW*0.76, winY0, winY1, cabZ1, 1.0, 2, 2)
	}
	mhsbtAddLantern(g, doorCX+doorW*0.5+0.22, deckY+cabinWallH*0.72, cabZ1+0.18,
		doorCX+doorW*0.5+0.22, deckY+cabinWallH*0.78, cabZ1)

	// Aft cabin window & lantern.
	mhsbtAddWindowZ(g, -cabHalfW*0.48, cabHalfW*0.48, winY0, winY1, cabZ0, -1.0, 3, 2)
	mhsbtAddLantern(g, -cabHalfW*0.64, deckY+cabinWallH*0.72, cabZ0-0.18,
		-cabHalfW*0.64, deckY+cabinWallH*0.78, cabZ0)

	// 4. Cambered barge roof with skylight, sun-deck slats, stovepipe chimney, & access ladder.
	roofW := cabHalfW + 0.14
	roofZ0, roofZ1 := cabZ0-0.16, cabZ1+0.16
	g.roof.addBox(-roofW, eaveY+0.04, roofZ0, roofW, eaveY+0.16, roofZ1)
	g.roof.addBox(-roofW*0.82, eaveY+0.16, roofZ0+0.12, roofW*0.82, eaveY+0.16+roofCrown*0.55, roofZ1-0.12)
	roofTopY := eaveY + 0.16 + roofCrown*0.55

	// Sun-deck slatted platform on aft half of roof.
	mhsbtAddPlankDeck(&g.deck, -roofW*0.66, roofW*0.66, roofTopY+0.07, 0.05, cabZ0+0.25, cabZ0+cabLen*0.52, 0.16, rng)
	// Raised Dutch skylight hatch on forward roof.
	skyZ0 := cabZ0 + cabLen*0.60
	skyZ1 := cabZ1 - 0.45
	if skyZ1-skyZ0 > 0.55 {
		g.trim.addBox(-roofW*0.42, roofTopY, skyZ0, roofW*0.42, roofTopY+0.24, skyZ1)
		g.glow.addBox(-roofW*0.36, roofTopY+0.23, skyZ0+0.08, roofW*0.36, roofTopY+0.27, skyZ1-0.08)
	}

	// Cast-iron stovepipe chimney with rain cap.
	chimX := -roofW * 0.58
	chimZ := cabZ0 + cabLen*0.72
	chimTop := roofTopY + math.Max(0.68, h*0.18)
	g.metal.addTaperedCyl(mhsbtV(chimX, roofTopY-0.02, chimZ), mhsbtV(chimX, chimTop, chimZ), 0.105, 0.092, 12, true, true)
	g.metal.addTaperedCyl(mhsbtV(chimX, chimTop+0.06, chimZ), mhsbtV(chimX, chimTop+0.18, chimZ), 0.18, 0.02, 12, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		sx := chimX + math.Cos(ang)*0.08
		sz := chimZ + math.Sin(ang)*0.08
		g.metal.addTaperedCyl(mhsbtV(sx, chimTop-0.02, sz), mhsbtV(sx, chimTop+0.08, sz), 0.01, 0.01, 5, false, false)
	}

	// Stern roof access ladder.
	mhsbtAddLadder(&g.metal, &g.metal, cabHalfW*0.66, deckY, roofTopY+0.04, cabZ0-0.14, 0.40)

	// 5. Canal houseboat deck props: Dutch bicycle, planters, life ring, coiled rope.
	bikeX := cabHalfW * 0.36
	bikeZ := cabZ1 + (halfD*0.80-cabZ1)*0.52
	if halfD*0.80-cabZ1 > 0.9 {
		mhsbtAddBicycle(g, bikeX, deckY, bikeZ, rng.rangeFloat(-0.22, 0.22))
	}
	// Potted boxwood planters flanking bow deck.
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * (halfW*0.66 + rng.rangeFloat(-0.04, 0.04))
		pz := halfD*0.76 - 0.28
		g.accent.addTaperedCyl(mhsbtV(px, deckY, pz), mhsbtV(px, deckY+0.36, pz), 0.14, 0.20, 10, true, true)
		g.foliage.addSphere(mhsbtV(px, deckY+0.52, pz), 0.22, 0.24, 0.22, 5, 8)
	}
	// Life ring mounted on port cabin wall.
	g.accent.addTorus(mhsbtV(-cabHalfW-0.07, deckY+cabinWallH*0.52, cabZ1-0.42), mhsbtV(1, 0, 0), 0.24, 0.065, 16, 8)
	// Coiled mooring rope on aft deck.
	for i := 0; i < 3; i++ {
		g.deck.addTorus(mhsbtV(-cabHalfW*0.35, deckY+0.03+float64(i)*0.032, -halfD*0.68), mhsbtV(0, 1, 0), 0.22-float64(i)*0.03, 0.02, 14, 6)
	}
}

// Style 2: Bayou Cypress Swamp Houseboat ("bayou").
func mhsbtBuildBayou(g *mhsbtGeom, opts mhsbtOptions, rng *mhsbtRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	pontoonR := math.Min(0.42, h*0.115)
	pontoonCY := pontoonR
	deckY := pontoonR*2.0 + 0.18
	cabinWallH := math.Max(1.55, h*0.44)
	eaveY := deckY + cabinWallH
	gableH := math.Max(0.65, h*0.24)

	// 1. Twin buoyant cypress log / steel-drum pontoons with tapered nose cones & iron hoops.
	pontoonOffX := halfW - pontoonR - 0.14
	bodyZ0, bodyZ1 := -halfD*0.86, halfD*0.86
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * pontoonOffX
		g.hull.addTaperedCyl(mhsbtV(px, pontoonCY, bodyZ0), mhsbtV(px, pontoonCY, bodyZ1), pontoonR, pontoonR, 14, true, true)
		// Tapered bow & stern nose cones.
		g.hull.addTaperedCyl(mhsbtV(px, pontoonCY, bodyZ1), mhsbtV(px, pontoonCY+pontoonR*0.25, halfD), pontoonR, pontoonR*0.22, 12, false, true)
		g.hull.addTaperedCyl(mhsbtV(px, pontoonCY, bodyZ0), mhsbtV(px, pontoonCY+pontoonR*0.20, -halfD), pontoonR, pontoonR*0.26, 12, false, true)
		// Rusted iron drum hoops spaced along each pontoon.
		hoops := int(math.Max(5, math.Round(d/1.6)))
		for i := 0; i <= hoops; i++ {
			hz := bodyZ0 + (bodyZ1-bodyZ0)*float64(i)/float64(hoops)
			g.metal.addTaperedCyl(mhsbtV(px, pontoonCY, hz-0.03), mhsbtV(px, pontoonCY, hz+0.03), pontoonR+0.025, pontoonR+0.025, 14, true, true)
		}
	}

	// Heavy cypress cross-beams & perimeter rub-rails tying pontoons together.
	beams := int(math.Max(6, math.Round(d/1.5)))
	for i := 0; i <= beams; i++ {
		bz := -halfD*0.88 + (halfD*1.76)*float64(i)/float64(beams)
		g.trim.addBox(-halfW+0.04, pontoonR*1.82, bz-0.075, halfW-0.04, deckY-0.07, bz+0.075)
	}
	g.trim.addBox(-halfW, deckY-0.14, -halfD*0.90, -halfW+0.10, deckY+0.03, halfD*0.90)
	g.trim.addBox(halfW-0.10, deckY-0.14, -halfD*0.90, halfW, deckY+0.03, halfD*0.90)
	g.trim.addBox(-halfW, deckY-0.14, halfD*0.88, halfW, deckY+0.03, halfD*0.94)
	g.trim.addBox(-halfW, deckY-0.14, -halfD*0.94, halfW, deckY+0.03, -halfD*0.88)

	// 4 mooring cleats on deck corners.
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-halfD * 0.84, halfD * 0.84} {
			mhsbtAddCleat(&g.metal, sx*(halfW-0.16), deckY+0.02, sz, 0.90)
		}
	}

	// 2. Weathered cypress deck planking with generous front porch & aft utility deck.
	mhsbtAddPlankDeck(&g.deck, -halfW+0.08, halfW-0.08, deckY, 0.07, -halfD*0.90, halfD*0.90, 0.21, rng)

	cabZ0 := -halfD * 0.56
	cabZ1 := halfD * 0.36
	cabHalfW := halfW - 0.32
	porchZ1 := halfD * 0.86

	// Rustic timber porch railings with X-bracing & porch posts supporting lean-to roof.
	railH := 0.86
	mhsbtAddRailingSegment(&g.trim, &g.trim, -halfW+0.12, cabZ1, -halfW+0.12, porchZ1, deckY, railH, 3, true)
	mhsbtAddRailingSegment(&g.trim, &g.trim, halfW-0.12, cabZ1, halfW-0.12, porchZ1, deckY, railH, 3, true)
	// Front porch railing left & right with central boarding gap.
	mhsbtAddRailingSegment(&g.trim, &g.trim, -halfW+0.12, porchZ1, -0.55, porchZ1, deckY, railH, 2, true)
	mhsbtAddRailingSegment(&g.trim, &g.trim, 0.55, porchZ1, halfW-0.12, porchZ1, deckY, railH, 2, true)
	// Aft deck railing.
	mhsbtAddRailingSegment(&g.trim, &g.trim, -halfW+0.12, -halfD*0.86, -halfW+0.12, cabZ0, deckY, railH, 2, true)
	mhsbtAddRailingSegment(&g.trim, &g.trim, halfW-0.12, -halfD*0.86, halfW-0.12, cabZ0, deckY, railH, 2, true)

	// 3. Weathered cypress board-and-batten shack cabin.
	g.wall.addBox(-cabHalfW, deckY, cabZ0, cabHalfW, eaveY, cabZ1)
	// Vertical board-and-batten strips with seed jitter.
	battensZ := int(math.Max(8, math.Round((cabZ1-cabZ0)/0.32)))
	for i := 0; i <= battensZ; i++ {
		bz := cabZ0 + (cabZ1-cabZ0)*float64(i)/float64(battensZ)
		jt := rng.rangeFloat(-0.008, 0.008)
		g.trim.addBox(-cabHalfW-0.032, deckY, bz-0.025+jt, -cabHalfW, eaveY, bz+0.025+jt)
		g.trim.addBox(cabHalfW, deckY, bz-0.025+jt, cabHalfW+0.032, eaveY, bz+0.025+jt)
	}
	// Front & back gable triangles.
	mhsbtAddGableWall(&g.wall, -cabHalfW, cabHalfW, eaveY, eaveY+gableH, cabZ0, cabZ1)

	// Shack windows with rustic shutters.
	cabLen := cabZ1 - cabZ0
	winCount := int(math.Max(2, math.Min(4, math.Round(cabLen/2.2))))
	winY0 := deckY + cabinWallH*0.32
	winY1 := deckY + cabinWallH*0.78
	for i := 0; i < winCount; i++ {
		seg0 := cabZ0 + 0.35 + (cabLen-0.70)*float64(i)/float64(winCount)
		seg1 := cabZ0 + 0.35 + (cabLen-0.70)*float64(i+1)/float64(winCount)
		wc := (seg0 + seg1) * 0.5
		ww := math.Min(0.95, (seg1-seg0)*0.55)
		for _, sx := range []float64{-1.0, 1.0} {
			mhsbtAddWindowX(g, sx*cabHalfW, winY0, winY1, wc-ww*0.5, wc+ww*0.5, sx, 2, 2, true)
		}
	}
	// Front shack door (weathered teal accent) & window.
	doorW := math.Min(0.92, cabHalfW*0.54)
	mhsbtAddDoorZ(g, -cabHalfW*0.30, deckY, deckY+math.Min(1.88, cabinWallH*0.88), doorW, cabZ1, 1.0, &g.accent)
	if cabHalfW > 1.2 {
		mhsbtAddWindowZ(g, cabHalfW*0.10, cabHalfW*0.74, winY0, winY1, cabZ1, 1.0, 2, 2)
	}
	mhsbtAddWindowZ(g, -cabHalfW*0.42, cabHalfW*0.42, winY0, winY1, cabZ0, -1.0, 2, 2)

	// 4. Corrugated galvanized tin gable roof + front porch lean-to awning.
	overhangX := 0.34
	overhangZ := 0.32
	roofZ0, roofZ1 := cabZ0-overhangZ, cabZ1+overhangZ
	ridgeY := eaveY + gableH
	mhsbtAddCorrugatedSlope(&g.roof, 0, ridgeY, -(cabHalfW + overhangX), eaveY-0.12, roofZ0, roofZ1, 14)
	mhsbtAddCorrugatedSlope(&g.roof, 0, ridgeY, cabHalfW+overhangX, eaveY-0.12, roofZ0, roofZ1, 14)
	// Ridge cap beam.
	g.roof.addBox(-0.11, ridgeY-0.02, roofZ0-0.03, 0.11, ridgeY+0.08, roofZ1+0.03)

	// Porch lean-to corrugated tin roof + notched cypress support posts.
	porchRoofY0 := eaveY + 0.08
	porchRoofY1 := eaveY - 0.24
	mhsbtAddCorrugatedPorch(&g.roof, -(cabHalfW + 0.26), cabHalfW+0.26, porchRoofY0, porchRoofY1, cabZ1, porchZ1+0.12, 12)
	for _, px := range []float64{-cabHalfW - 0.14, -0.58, 0.58, cabHalfW + 0.14} {
		g.trim.addTaperedCyl(mhsbtV(px, deckY, porchZ1-0.06), mhsbtV(px, porchRoofY1+0.02, porchZ1-0.06), 0.062, 0.056, 8, true, true)
	}
	// Porch header beam.
	g.trim.addBox(-cabHalfW-0.22, porchRoofY1-0.06, porchZ1-0.12, cabHalfW+0.22, porchRoofY1+0.04, porchZ1)

	// Rusted stovepipe chimney piercing the roof slope.
	chimX := cabHalfW * 0.45
	chimZ := cabZ0 + cabLen*0.38
	chimBaseY := eaveY + gableH*0.45
	chimTopY := ridgeY + 0.62
	g.metal.addTaperedCyl(mhsbtV(chimX, chimBaseY, chimZ), mhsbtV(chimX, chimTopY, chimZ), 0.095, 0.085, 10, true, true)
	g.metal.addTaperedCyl(mhsbtV(chimX, chimTopY+0.06, chimZ), mhsbtV(chimX, chimTopY+0.16, chimZ), 0.16, 0.02, 10, true, true)

	// Stern wooden access ladder.
	mhsbtAddLadder(&g.trim, &g.trim, cabHalfW*0.64, deckY, eaveY+0.15, cabZ0-0.12, 0.42)

	// 5. Bayou props: hanging porch oil lanterns, rocking bench, fishing traps, & buoy floats.
	// Two hanging lanterns under front porch eaves.
	for _, lx := range []float64{-cabHalfW * 0.66, cabHalfW * 0.66} {
		mhsbtAddLantern(g, lx, porchRoofY1-0.34, porchZ1-0.22, lx, porchRoofY1, porchZ1-0.22)
	}
	// Aft utility lantern.
	mhsbtAddLantern(g, -cabHalfW*0.60, deckY+cabinWallH*0.72, cabZ0-0.18, -cabHalfW*0.60, deckY+cabinWallH*0.78, cabZ0)

	// Porch wooden rocking bench on starboard side of front veranda.
	if porchZ1-cabZ1 > 1.15 && cabHalfW > 1.05 {
		mhsbtAddRockingBench(g, cabHalfW*0.48, deckY, cabZ1+(porchZ1-cabZ1)*0.48)
	}

	// Crawfish / fishing traps stacked on aft deck.
	trapZ := -halfD*0.74 + rng.rangeFloat(-0.06, 0.06)
	mhsbtAddFishingTrap(g, -cabHalfW*0.44, deckY, trapZ, 0.62, 0.42, 0.48)
	mhsbtAddFishingTrap(g, -cabHalfW*0.44+0.10, deckY+0.42, trapZ-0.04, 0.56, 0.36, 0.44)
	// Buoy floats & wooden crate on aft starboard deck.
	g.accent.addSphere(mhsbtV(cabHalfW*0.32, deckY+0.14, trapZ+0.18), 0.14, 0.14, 0.14, 5, 8)
	g.accent.addSphere(mhsbtV(cabHalfW*0.52, deckY+0.12, trapZ-0.05), 0.12, 0.12, 0.12, 5, 8)
	// Potted swamp reeds/herbs near porch corner.
	g.hull.addTaperedCyl(mhsbtV(-cabHalfW*0.72, deckY, porchZ1-0.38), mhsbtV(-cabHalfW*0.72, deckY+0.34, porchZ1-0.38), 0.16, 0.18, 10, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		bx := -cabHalfW*0.72 + math.Cos(ang)*0.07
		bz := porchZ1 - 0.38 + math.Sin(ang)*0.07
		g.foliage.addTaperedCyl(mhsbtV(bx, deckY+0.30, bz),
			mhsbtV(bx+math.Cos(ang)*0.12, deckY+rng.rangeFloat(0.75, 1.05), bz+math.Sin(ang)*0.12),
			0.024, 0.005, 5, false, true)
	}
}

func mhsbtAddGableWall(m *mhsbtSubmesh, x0, x1, yEave, yPeak, z0, z1 float64) {
	cx := (x0 + x1) * 0.5
	// Front gable (+Z).
	m.addTri(mhsbtV(x0, yEave, z1), mhsbtV(x1, yEave, z1), mhsbtV(cx, yPeak, z1),
		mhsbtUV(0, 0), mhsbtUV(x1-x0, 0), mhsbtUV((x1-x0)*0.5, yPeak-yEave))
	// Back gable (-Z).
	m.addTri(mhsbtV(x1, yEave, z0), mhsbtV(x0, yEave, z0), mhsbtV(cx, yPeak, z0),
		mhsbtUV(0, 0), mhsbtUV(x1-x0, 0), mhsbtUV((x1-x0)*0.5, yPeak-yEave))
}

func mhsbtAddCorrugatedSlope(m *mhsbtSubmesh, xTop, yTop, xBot, yBot, z0, z1 float64, ribs int) {
	if ribs < 4 {
		ribs = 4
	}
	slopeVec := mhsbtV(xBot-xTop, yBot-yTop, 0)
	slopeLen := slopeVec.length()
	if slopeLen < 0.05 {
		return
	}
	dir := slopeVec.scale(1.0 / slopeLen)
	// Upward normal perpendicular to slope.
	upN := mhsbtV(-dir.y, dir.x, 0)
	if upN.y < 0 {
		upN = upN.scale(-1)
	}
	thick := upN.scale(0.035)
	dz := (z1 - z0) / float64(ribs)
	amp := 0.028

	for i := 0; i < ribs; i++ {
		za := z0 + float64(i)*dz
		zm := za + dz*0.5
		zb := za + dz
		ridgeOff := upN.scale(amp)

		aTop := mhsbtV(xTop, yTop, za)
		aBot := mhsbtV(xBot, yBot, za)
		mTop := mhsbtV(xTop, yTop, zm).add(ridgeOff)
		mBot := mhsbtV(xBot, yBot, zm).add(ridgeOff)
		bTop := mhsbtV(xTop, yTop, zb)
		bBot := mhsbtV(xBot, yBot, zb)

		// Top faces of corrugation wave.
		if xBot > xTop {
			m.addQuad(aTop, mTop, mBot, aBot, mhsbtUV(za, 0), mhsbtUV(zm, 0), mhsbtUV(zm, slopeLen), mhsbtUV(za, slopeLen))
			m.addQuad(mTop, bTop, bBot, mBot, mhsbtUV(zm, 0), mhsbtUV(zb, 0), mhsbtUV(zb, slopeLen), mhsbtUV(zm, slopeLen))
			// Underside.
			m.addQuad(aBot.sub(thick), aTop.sub(thick), mTop.sub(thick), mBot.sub(thick), mhsbtUV(za, slopeLen), mhsbtUV(za, 0), mhsbtUV(zm, 0), mhsbtUV(zm, slopeLen))
			m.addQuad(mBot.sub(thick), mTop.sub(thick), bTop.sub(thick), bBot.sub(thick), mhsbtUV(zm, slopeLen), mhsbtUV(zm, 0), mhsbtUV(zb, 0), mhsbtUV(zb, slopeLen))
		} else {
			m.addQuad(aTop, aBot, mBot, mTop, mhsbtUV(za, 0), mhsbtUV(za, slopeLen), mhsbtUV(zm, slopeLen), mhsbtUV(zm, 0))
			m.addQuad(mTop, mBot, bBot, bTop, mhsbtUV(zm, 0), mhsbtUV(zm, slopeLen), mhsbtUV(zb, slopeLen), mhsbtUV(zb, 0))
			// Underside.
			m.addQuad(aTop.sub(thick), aBot.sub(thick), mBot.sub(thick), mTop.sub(thick), mhsbtUV(za, 0), mhsbtUV(za, slopeLen), mhsbtUV(zm, slopeLen), mhsbtUV(zm, 0))
			m.addQuad(mTop.sub(thick), mBot.sub(thick), bBot.sub(thick), bTop.sub(thick), mhsbtUV(zm, 0), mhsbtUV(zm, slopeLen), mhsbtUV(zb, slopeLen), mhsbtUV(zb, 0))
		}
	}
}

func mhsbtAddCorrugatedPorch(m *mhsbtSubmesh, x0, x1, yBack, yFront, zBack, zFront float64, ribs int) {
	if ribs < 4 {
		ribs = 4
	}
	slopeLen := math.Hypot(zFront-zBack, yFront-yBack)
	dx := (x1 - x0) / float64(ribs)
	amp := 0.024
	for i := 0; i < ribs; i++ {
		xa := x0 + float64(i)*dx
		xm := xa + dx*0.5
		xb := xa + dx
		pA0 := mhsbtV(xa, yBack, zBack)
		pA1 := mhsbtV(xa, yFront, zFront)
		pM0 := mhsbtV(xm, yBack+amp, zBack)
		pM1 := mhsbtV(xm, yFront+amp, zFront)
		pB0 := mhsbtV(xb, yBack, zBack)
		pB1 := mhsbtV(xb, yFront, zFront)

		m.addQuad(pA0, pA1, pM1, pM0, mhsbtUV(xa, 0), mhsbtUV(xa, slopeLen), mhsbtUV(xm, slopeLen), mhsbtUV(xm, 0))
		m.addQuad(pM0, pM1, pB1, pB0, mhsbtUV(xm, 0), mhsbtUV(xm, slopeLen), mhsbtUV(xb, slopeLen), mhsbtUV(xb, 0))
		// Underside.
		off := mhsbtV(0, -0.03, 0)
		m.addQuad(pA0.add(off), pA1.add(off), pM1.add(off), pM0.add(off), mhsbtUV(xa, 0), mhsbtUV(xa, slopeLen), mhsbtUV(xm, slopeLen), mhsbtUV(xm, 0))
		m.addQuad(pM0.add(off), pM1.add(off), pB1.add(off), pB0.add(off), mhsbtUV(xm, 0), mhsbtUV(xm, slopeLen), mhsbtUV(xb, slopeLen), mhsbtUV(xb, 0))
	}
}

func mhsbtAddRockingBench(g *mhsbtGeom, cx, yBase, cz float64) {
	bw := 1.05
	// Curved rocker runners (approximated by 3 angled segments per side).
	for _, sx := range []float64{-bw * 0.46, bw * 0.46} {
		rx := cx + sx
		g.trim.addBox(rx-0.025, yBase, cz-0.28, rx+0.025, yBase+0.055, cz+0.28)
		// Front & back legs.
		g.trim.addBox(rx-0.025, yBase+0.04, cz-0.20, rx+0.025, yBase+0.44, cz-0.14)
		g.trim.addBox(rx-0.025, yBase+0.04, cz+0.14, rx+0.025, yBase+0.92, cz+0.20)
		// Armrest.
		g.trim.addBox(rx-0.035, yBase+0.62, cz-0.22, rx+0.035, yBase+0.67, cz+0.20)
		g.trim.addBox(rx-0.022, yBase+0.42, cz-0.19, rx+0.022, yBase+0.64, cz-0.14)
	}
	// Slatted seat.
	for i := 0; i < 4; i++ {
		sz := cz - 0.19 + float64(i)*0.115
		g.deck.addBox(cx-bw*0.5, yBase+0.42, sz, cx+bw*0.5, yBase+0.46, sz+0.085)
	}
	// Slatted backrest.
	for i := 0; i < 3; i++ {
		sy := yBase + 0.56 + float64(i)*0.125
		g.deck.addBox(cx-bw*0.5, sy, cz+0.15, cx+bw*0.5, sy+0.085, cz+0.20)
	}
}

func mhsbtAddFishingTrap(g *mhsbtGeom, cx, yBase, cz, w, h, d float64) {
	x0, x1 := cx-w*0.5, cx+w*0.5
	z0, z1 := cz-d*0.5, cz+d*0.5
	y1 := yBase + h
	t := 0.022
	// Corner frame rods.
	for _, x := range []float64{x0, x1} {
		for _, z := range []float64{z0, z1} {
			g.metal.addBox(x-t, yBase, z-t, x+t, y1, z+t)
		}
	}
	// Top & bottom perimeter frames.
	for _, y := range []float64{yBase, y1 - t} {
		g.metal.addBox(x0, y, z0, x1, y+t, z0+t)
		g.metal.addBox(x0, y, z1-t, x1, y+t, z1)
		g.metal.addBox(x0, y, z0, x0+t, y+t, z1)
		g.metal.addBox(x1-t, y, z0, x1, y+t, z1)
	}
	// Slatted wire/wood ribs.
	for i := 1; i <= 3; i++ {
		fx := x0 + w*float64(i)/4.0
		g.metal.addBox(fx-0.008, yBase, z0, fx+0.008, y1, z0+0.016)
		g.metal.addBox(fx-0.008, yBase, z1-0.016, fx+0.008, y1, z1)
		g.metal.addBox(fx-0.008, y1-0.016, z0, fx+0.008, y1, z1)
	}
	// Tapered funnel entry cone inside.
	g.trim.addTaperedCyl(mhsbtV(x0+0.02, yBase+h*0.5, cz), mhsbtV(cx, yBase+h*0.5, cz), h*0.32, h*0.12, 8, false, false)
}

// Style 3: Modern Glass-Walled Lake Houseboat ("modern").
func mhsbtBuildModern(g *mhsbtGeom, opts mhsbtOptions, rng *mhsbtRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	hullH := math.Min(0.86, h*0.21)
	deckY := hullH
	lowerH := math.Max(1.85, h*0.48)
	roofSlabY0 := deckY + lowerH
	roofSlabY1 := roofSlabY0 + 0.22
	pergolaH := math.Max(1.15, h-roofSlabY1)

	// 1. Sleek twin catamaran box-pontoons with chamfered bow/stern sponsons.
	sponsonW := math.Min(1.05, w*0.28)
	sponsonOffX := halfW - sponsonW*0.5
	makePontoonStations := func(cx float64) []struct {
		z   float64
		pts [][2]float64
	} {
		hw := sponsonW * 0.5
		st := func(z, yBot, wScale float64) struct {
			z   float64
			pts [][2]float64
		} {
			sw := hw * wScale
			return struct {
				z   float64
				pts [][2]float64
			}{
				z: z,
				pts: [][2]float64{
					{cx - sw*0.85, yBot},
					{cx + sw*0.85, yBot},
					{cx + sw, hullH * 0.85},
					{cx - sw, hullH * 0.85},
				},
			}
		}
		return []struct {
			z   float64
			pts [][2]float64
		}{
			st(-halfD, hullH*0.25, 0.72),
			st(-halfD*0.88, 0, 1.0),
			st(halfD*0.85, 0, 1.0),
			st(halfD, hullH*0.32, 0.55),
		}
	}
	g.hull.addHullLoft(makePontoonStations(-sponsonOffX))
	g.hull.addHullLoft(makePontoonStations(sponsonOffX))

	// Structural aluminum deck chassis & perimeter brushed steel rub-rail.
	g.hull.addBox(-halfW, hullH*0.66, -halfD*0.92, halfW, deckY-0.06, halfD*0.92)
	g.metal.addBox(-halfW-0.04, deckY-0.14, -halfD*0.92, -halfW+0.02, deckY-0.02, halfD*0.92)
	g.metal.addBox(halfW-0.02, deckY-0.14, -halfD*0.92, halfW+0.04, deckY-0.02, halfD*0.92)
	g.metal.addBox(-halfW-0.04, deckY-0.14, halfD*0.90, halfW+0.04, deckY-0.02, halfD*0.94)
	g.metal.addBox(-halfW-0.04, deckY-0.14, -halfD*0.94, halfW+0.04, deckY-0.02, -halfD*0.90)

	// 6 flush stainless cleats.
	for _, sx := range []float64{-1.0, 1.0} {
		for _, cz := range []float64{-halfD * 0.84, 0, halfD * 0.84} {
			mhsbtAddCleat(&g.metal, sx*(halfW-0.10), deckY, cz, 0.85)
		}
	}

	// 2. Honey-cedar full-beam deck & frameless tempered-glass deck balustrades.
	mhsbtAddPlankDeck(&g.deck, -halfW+0.04, halfW-0.04, deckY, 0.06, -halfD*0.90, halfD*0.90, 0.16, rng)

	cabZ0 := -halfD * 0.54
	cabZ1 := halfD * 0.44
	cabHalfW := halfW - 0.26

	// Frameless glass balustrades on fore lounge deck & aft swim deck.
	mhsbtAddGlassRail(g, -halfW+0.08, cabZ1, -halfW+0.08, halfD*0.86, deckY, 0.92)
	mhsbtAddGlassRail(g, halfW-0.08, cabZ1, halfW-0.08, halfD*0.86, deckY, 0.92)
	mhsbtAddGlassRail(g, -halfW+0.08, halfD*0.86, -0.65, halfD*0.86, deckY, 0.92)
	mhsbtAddGlassRail(g, 0.65, halfD*0.86, halfW-0.08, halfD*0.86, deckY, 0.92)

	mhsbtAddGlassRail(g, -halfW+0.08, -halfD*0.86, -halfW+0.08, cabZ0, deckY, 0.92)
	mhsbtAddGlassRail(g, halfW-0.08, -halfD*0.86, halfW-0.08, cabZ0, deckY, 0.92)

	// 3. Lower level: glass-walled floating villa with architectural vertical cedar cladding & charcoal mullions.
	// Solid core cedar walls on aft third of cabin; expansive floor-to-ceiling curtain-wall glass on forward two-thirds.
	cedarSplitZ := cabZ0 + (cabZ1-cabZ0)*0.34
	g.wall.addBox(-cabHalfW, deckY, cabZ0, cabHalfW, roofSlabY0, cedarSplitZ)
	// Vertical cedar slat ribs on solid rear core.
	slats := int(math.Max(6, math.Round((cedarSplitZ-cabZ0)/0.16)))
	for i := 0; i <= slats; i++ {
		sz := cabZ0 + (cedarSplitZ-cabZ0)*float64(i)/float64(slats)
		g.wall.addBox(-cabHalfW-0.03, deckY+0.05, sz-0.02, -cabHalfW, roofSlabY0-0.04, sz+0.02)
		g.wall.addBox(cabHalfW, deckY+0.05, sz-0.02, cabHalfW+0.03, roofSlabY0-0.04, sz+0.02)
	}

	// Curtain-wall glass sides from cedarSplitZ to cabZ1.
	glassLen := cabZ1 - cedarSplitZ
	bays := int(math.Max(3, math.Round(glassLen/1.55)))
	for _, sx := range []float64{-1.0, 1.0} {
		wx := sx * cabHalfW
		// Top & bottom aluminum tracks.
		g.trim.addBox(wx-0.04, deckY, cedarSplitZ, wx+0.04, deckY+0.08, cabZ1)
		g.trim.addBox(wx-0.04, roofSlabY0-0.08, cedarSplitZ, wx+0.04, roofSlabY0, cabZ1)
		// Continuous glowing/glass curtain wall pane.
		g.glow.addBox(wx-0.018, deckY+0.08, cedarSplitZ+0.04, wx+0.018, roofSlabY0-0.08, cabZ1-0.04)
		// Vertical mullions.
		for i := 0; i <= bays; i++ {
			mz := cedarSplitZ + glassLen*float64(i)/float64(bays)
			g.trim.addBox(wx-0.045, deckY, mz-0.03, wx+0.045, roofSlabY0, mz+0.03)
		}
	}

	// Front sliding glass patio doors (full width) with charcoal frames & vertical handle bars.
	g.trim.addBox(-cabHalfW, deckY, cabZ1-0.05, cabHalfW, deckY+0.08, cabZ1+0.05)
	g.trim.addBox(-cabHalfW, roofSlabY0-0.08, cabZ1-0.05, cabHalfW, roofSlabY0, cabZ1+0.05)
	g.glow.addBox(-cabHalfW+0.05, deckY+0.08, cabZ1-0.018, cabHalfW-0.05, roofSlabY0-0.08, cabZ1+0.018)
	for i := 0; i <= 3; i++ {
		mx := -cabHalfW + (2.0*cabHalfW)*float64(i)/3.0
		g.trim.addBox(mx-0.035, deckY, cabZ1-0.045, mx+0.035, roofSlabY0, cabZ1+0.045)
	}
	// Brushed steel vertical door pulls.
	g.metal.addTaperedCyl(mhsbtV(-0.12, deckY+0.78, cabZ1+0.08), mhsbtV(-0.12, deckY+1.38, cabZ1+0.08), 0.014, 0.014, 8, true, true)
	g.metal.addTaperedCyl(mhsbtV(0.12, deckY+0.78, cabZ1+0.08), mhsbtV(0.12, deckY+1.38, cabZ1+0.08), 0.014, 0.014, 8, true, true)

	// Aft panoramic window on rear cedar wall.
	mhsbtAddWindowZ(g, -cabHalfW*0.64, cabHalfW*0.64, deckY+lowerH*0.26, deckY+lowerH*0.80, cabZ0, -1.0, 3, 1)

	// 4. Cantilevered crisp white roof slab + upper cedar rooftop sun-deck + pergola + solar panels.
	overhangZ := 0.55
	roofW := halfW - 0.06
	roofZ0, roofZ1 := cabZ0-0.30, cabZ1+overhangZ
	g.roof.addBox(-roofW, roofSlabY0, roofZ0, roofW, roofSlabY1, roofZ1)
	g.trim.addBox(-roofW-0.02, roofSlabY1-0.04, roofZ0-0.02, roofW+0.02, roofSlabY1+0.04, roofZ1+0.02)

	// Recessed warm LED soffit downlights under the cantilevered front overhang.
	for _, lx := range []float64{-cabHalfW * 0.65, 0, cabHalfW * 0.65} {
		g.glow.addTaperedCyl(mhsbtV(lx, roofSlabY0-0.015, cabZ1+overhangZ*0.52),
			mhsbtV(lx, roofSlabY0+0.01, cabZ1+overhangZ*0.52), 0.075, 0.075, 10, true, true)
	}

	// Upper rooftop cedar terrace decking + frameless glass terrace railing.
	mhsbtAddPlankDeck(&g.deck, -roofW+0.10, roofW-0.10, roofSlabY1+0.05, 0.05, roofZ0+0.12, roofZ1-0.12, 0.16, rng)
	topDeckY := roofSlabY1 + 0.05
	mhsbtAddGlassRail(g, -roofW+0.12, roofZ0+0.12, -roofW+0.12, roofZ1-0.12, topDeckY, 0.88)
	mhsbtAddGlassRail(g, roofW-0.12, roofZ0+0.12, roofW-0.12, roofZ1-0.12, topDeckY, 0.88)
	mhsbtAddGlassRail(g, -roofW+0.12, roofZ1-0.12, roofW-0.12, roofZ1-0.12, topDeckY, 0.88)

	// Architectural rooftop terrace pergola over the forward lounge area.
	pergZ0 := cabZ0 + (cabZ1-cabZ0)*0.36
	pergZ1 := roofZ1 - 0.32
	pergW := roofW - 0.24
	pergTopY := topDeckY + pergolaH
	for _, px := range []float64{-pergW, pergW} {
		for _, pz := range []float64{pergZ0, pergZ1} {
			g.trim.addBox(px-0.055, topDeckY, pz-0.055, px+0.055, pergTopY, pz+0.055)
		}
		// Longitudinal pergola beams.
		g.trim.addBox(px-0.06, pergTopY-0.10, pergZ0-0.08, px+0.06, pergTopY+0.02, pergZ1+0.08)
	}
	// Slatted shade louvers across pergola.
	louvers := int(math.Max(6, math.Round((pergZ1-pergZ0)/0.34)))
	for i := 0; i <= louvers; i++ {
		lz := pergZ0 + (pergZ1-pergZ0)*float64(i)/float64(louvers)
		g.wall.addBox(-pergW-0.06, pergTopY-0.06, lz-0.024, pergW+0.06, pergTopY+0.03, lz+0.024)
	}

	// Angled solar panel array on aft rooftop terrace.
	solarZ0 := roofZ0 + 0.35
	solarZ1 := pergZ0 - 0.35
	if solarZ1-solarZ0 > 0.75 {
		panelCount := int(math.Max(2, math.Min(4, math.Round((2*pergW)/1.15))))
		pw := (2*pergW - 0.24) / float64(panelCount)
		tilt := 0.22
		ux := mhsbtV(1, 0, 0)
		uz := mhsbtV(0, math.Sin(tilt), math.Cos(tilt)).norm()
		uy := uz.cross(ux).norm()
		for i := 0; i < panelCount; i++ {
			px := -pergW + 0.12 + pw*(float64(i)+0.5)
			pz := (solarZ0 + solarZ1) * 0.5
			phz := math.Min(0.55, (solarZ1-solarZ0)*0.44)
			// Mounting struts.
			g.metal.addBox(px-pw*0.32, topDeckY, pz-phz*0.7, px-pw*0.28, topDeckY+0.26, pz-phz*0.64)
			g.metal.addBox(px+pw*0.28, topDeckY, pz-phz*0.7, px+pw*0.32, topDeckY+0.26, pz-phz*0.64)
			g.metal.addBox(px-pw*0.32, topDeckY, pz+phz*0.64, px-pw*0.28, topDeckY+0.12, pz+phz*0.7)
			g.metal.addBox(px+pw*0.28, topDeckY, pz+phz*0.64, px+pw*0.32, topDeckY+0.12, pz+phz*0.7)
			// Frame & deep blue photovoltaic cell surface.
			center := mhsbtV(px, topDeckY+0.22, pz)
			g.metal.addOrientedBox(center, ux, uy, uz, pw*0.45, 0.022, phz)
			g.accent.addOrientedBox(center.add(uy.scale(0.018)), ux, uy, uz, pw*0.41, 0.012, phz*0.92)
		}
	}

	// Compact rooftop HVAC/AC condenser unit on aft corner.
	acX := -roofW + 0.52
	acZ := roofZ0 + 0.50
	g.metal.addBox(acX-0.32, topDeckY, acZ-0.24, acX+0.32, topDeckY+0.44, acZ+0.24)
	g.trim.addTaperedCyl(mhsbtV(acX, topDeckY+0.44, acZ), mhsbtV(acX, topDeckY+0.47, acZ), 0.18, 0.18, 12, true, true)

	// Exterior stainless & cedar access ladder on aft side.
	mhsbtAddLadder(&g.metal, &g.deck, cabHalfW*0.68, deckY, topDeckY+0.02, cabZ0-0.14, 0.44)

	// 5. Modern terrace props: minimalist lounge sofa, coffee table, architectural planters, deck path lights.
	loungeZ := (pergZ0 + pergZ1) * 0.5
	if pergZ1-pergZ0 > 1.2 && pergW > 1.0 {
		// Low-profile terrace sofa facing +Z.
		g.trim.addBox(-pergW*0.58, topDeckY, loungeZ-0.55, pergW*0.58, topDeckY+0.22, loungeZ+0.08)
		g.roof.addBox(-pergW*0.54, topDeckY+0.22, loungeZ-0.50, pergW*0.54, topDeckY+0.38, loungeZ+0.06)
		g.roof.addBox(-pergW*0.54, topDeckY+0.36, loungeZ-0.54, pergW*0.54, topDeckY+0.72, loungeZ-0.36)
		// Low cedar coffee table.
		g.deck.addBox(-0.48, topDeckY+0.24, loungeZ+0.32, 0.48, topDeckY+0.30, loungeZ+0.82)
		for _, lx := range []float64{-0.42, 0.42} {
			for _, lz := range []float64{loungeZ + 0.38, loungeZ + 0.76} {
				g.trim.addBox(lx-0.02, topDeckY, lz-0.02, lx+0.02, topDeckY+0.25, lz+0.02)
			}
		}
	}

	// Architectural rectangular planter boxes & low bollard path lights on fore deck.
	foreZ := cabZ1 + (halfD*0.84-cabZ1)*0.55
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * (halfW - 0.42)
		g.trim.addBox(px-0.22, deckY, foreZ-0.38, px+0.22, deckY+0.38, foreZ+0.38)
		for k := -1; k <= 1; k++ {
			r := rng.rangeFloat(0.14, 0.18)
			g.foliage.addSphere(mhsbtV(px, deckY+0.48, foreZ+float64(k)*0.22), r, r*0.95, r, 4, 8)
		}
		// Modern deck bollard light.
		bx := sx * (halfW - 0.22)
		bz := halfD*0.80 - 0.14
		g.trim.addBox(bx-0.045, deckY, bz-0.045, bx+0.045, deckY+0.42, bz+0.045)
		g.glow.addBox(bx-0.04, deckY+0.42, bz-0.04, bx+0.04, deckY+0.54, bz+0.04)
		g.trim.addBox(bx-0.05, deckY+0.54, bz-0.05, bx+0.05, deckY+0.58, bz+0.05)
	}
}

// mhsbtAddGlassRail builds a frameless tempered-glass balustrade with stainless spigots and slim top cap.
func mhsbtAddGlassRail(g *mhsbtGeom, x0, z0, x1, z1, yBase, height float64) {
	dx, dz := x1-x0, z1-z0
	segLen := math.Hypot(dx, dz)
	if segLen < 0.15 {
		return
	}
	dir := mhsbtV(dx/segLen, 0, dz/segLen)
	perp := mhsbtV(-dir.z, 0, dir.x)
	center := mhsbtV((x0+x1)*0.5, yBase+height*0.5+0.03, (z0+z1)*0.5)

	// Tempered glass panel.
	g.glass.addOrientedBox(center, dir, mhsbtV(0, 1, 0), perp, segLen*0.5-0.02, height*0.46, 0.012)
	// Slim stainless top handrail.
	topC := mhsbtV((x0+x1)*0.5, yBase+height, (z0+z1)*0.5)
	g.metal.addOrientedBox(topC, dir, mhsbtV(0, 1, 0), perp, segLen*0.5, 0.018, 0.026)

	// Stainless base spigots.
	spigots := int(math.Max(2, math.Round(segLen/1.1)+1))
	for i := 0; i < spigots; i++ {
		t := float64(i) / float64(spigots-1)
		sx := x0 + dx*t
		sz := z0 + dz*t
		g.metal.addBox(sx-0.026, yBase, sz-0.026, sx+0.026, yBase+0.16, sz+0.026)
	}
}

func mhsbtBuildModel(opts mhsbtOptions) (*scenemodel.Built, mhsbtReport, error) {
	if !mhsbtValidStyle(opts.Style) {
		return nil, mhsbtReport{}, fmt.Errorf("gen mesh houseboat: unsupported style %q", opts.Style)
	}

	rng := mhsbtNewRNG(opts.Seed)
	var g mhsbtGeom

	switch opts.Style {
	case "canal":
		mhsbtBuildCanal(&g, opts, rng)
	case "bayou":
		mhsbtBuildBayou(&g, opts, rng)
	case "modern":
		mhsbtBuildModern(&g, opts, rng)
	}

	pal := mhsbtBuildPalette(opts.Style, opts.Lit)
	slots := []struct {
		mesh *mhsbtSubmesh
		mat  scenemodel.Material
	}{
		{&g.hull, pal.hull},
		{&g.deck, pal.deck},
		{&g.wall, pal.wall},
		{&g.trim, pal.trim},
		{&g.roof, pal.roof},
		{&g.metal, pal.metal},
		{&g.glass, pal.glass},
		{&g.glow, pal.glow},
		{&g.accent, pal.accent},
		{&g.foliage, pal.foliage},
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.mesh.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.mesh.positions {
				sl.mesh.positions[i].Y += shiftY
			}
		}
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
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
	if totalVerts == 0 {
		return nil, mhsbtReport{}, errors.New("gen mesh houseboat: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("houseboat")
	if err := root.AddChild(node); err != nil {
		return nil, mhsbtReport{}, fmt.Errorf("gen mesh houseboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"houseboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "houseboat",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mhsbtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		MinY:      bMin[1],
		MaxY:      bMax[1],
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mhsbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhouseboat-*.tmp")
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

func mhsbtWriteGLB(outPath string, opts mhsbtOptions) (mhsbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhsbtReport{}, errors.New("gen mesh houseboat: output path is required")
	}

	built, rep, err := mhsbtBuildModel(opts)
	if err != nil {
		return mhsbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhsbtReport{}, fmt.Errorf("gen mesh houseboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhsbtReport{}, fmt.Errorf("gen mesh houseboat: mkdir: %w", err)
	}
	if err := mhsbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhsbtReport{}, fmt.Errorf("gen mesh houseboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
