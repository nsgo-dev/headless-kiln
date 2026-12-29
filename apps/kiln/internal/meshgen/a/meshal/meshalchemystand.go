package meshal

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
	malsDefaultStyle  = "workbench"
	malsDefaultWidth  = 1.6
	malsDefaultDepth  = 0.8
	malsDefaultHeight = 0.9
	malsDefaultSeed   = int64(1)

	malsMinWidth  = 0.6
	malsMaxWidth  = 4.0
	malsMinDepth  = 0.4
	malsMaxDepth  = 2.0
	malsMinHeight = 0.5
	malsMaxHeight = 2.4
)

var MeshalchemystandCommand = &clikit.Command{
	Name:    "meshalchemystand",
	Summary: "Generate procedural RPG fantasy alchemy workbench, glass alembic distillation rack, and apothecary potion shelf GLBs",
	Define:  malsDefine,
}

type malsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Seed   int64
}

type malsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type malsResult struct {
	clikit.Result
	malsReport
}

func malsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", malsDefaultStyle, "alchemy stand `style`: workbench, distiller, or apothecary")
	fs.Float64Var(&width, "width", malsDefaultWidth, "stand `width` in meters (0.6..4.0)")
	fs.Float64Var(&depth, "depth", malsDefaultDepth, "stand `depth` in meters (0.4..2.0)")
	fs.Float64Var(&height, "height", malsDefaultHeight, "worktop or counter `height` in meters (0.5..2.4)")
	fs.Int64Var(&seed, "seed", malsDefaultSeed, "deterministic PRNG `seed` for flask placement, liquid levels, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh alchemystand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh alchemystand needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !malsValidStyle(styleNorm) {
			return clikit.Usagef("-style must be workbench, distiller, or apothecary, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < malsMinWidth || width > malsMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", malsMinWidth, malsMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < malsMinDepth || depth > malsMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", malsMinDepth, malsMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < malsMinHeight || height > malsMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", malsMinHeight, malsMaxHeight, height)
		}

		opts := malsOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		rep, err := malsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := malsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshalchemystand"},
			malsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func malsValidStyle(s string) bool {
	switch s {
	case "workbench", "distiller", "apothecary":
		return true
	default:
		return false
	}
}

type malsNormOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	seed   int64
}

func malsNormalize(opts malsOptions) (malsNormOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = malsDefaultStyle
	}
	if !malsValidStyle(style) {
		return malsNormOpts{}, fmt.Errorf("gen mesh alchemystand: unknown style %q", style)
	}
	w := opts.Width
	if w == 0 {
		w = malsDefaultWidth
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w < malsMinWidth || w > malsMaxWidth {
		return malsNormOpts{}, fmt.Errorf("gen mesh alchemystand: invalid width %v", w)
	}
	d := opts.Depth
	if d == 0 {
		d = malsDefaultDepth
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < malsMinDepth || d > malsMaxDepth {
		return malsNormOpts{}, fmt.Errorf("gen mesh alchemystand: invalid depth %v", d)
	}
	h := opts.Height
	if h == 0 {
		h = malsDefaultHeight
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < malsMinHeight || h > malsMaxHeight {
		return malsNormOpts{}, fmt.Errorf("gen mesh alchemystand: invalid height %v", h)
	}
	return malsNormOpts{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		seed:   opts.Seed,
	}, nil
}

// malsRNG is a deterministic xorshift64* PRNG.
type malsRNG struct {
	state uint64
}

func malsNewRNG(seed int64) *malsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	r := &malsRNG{state: s}
	for i := 0; i < 4; i++ {
		r.next()
	}
	return r
}

func (r *malsRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *malsRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func (r *malsRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *malsRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.next() % uint64(n))
}

type malsVec3 struct {
	x, y, z float64
}

func (v malsVec3) add(o malsVec3) malsVec3 { return malsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v malsVec3) sub(o malsVec3) malsVec3 { return malsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v malsVec3) mul(s float64) malsVec3  { return malsVec3{v.x * s, v.y * s, v.z * s} }
func (v malsVec3) dot(o malsVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v malsVec3) len() float64            { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func malsCross(a, b malsVec3) malsVec3 {
	return malsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func malsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func malsNormVec(v malsVec3) malsVec3 {
	x, y, z := malsNormalize3(v.x, v.y, v.z)
	return malsVec3{x, y, z}
}

func malsBasis(axis malsVec3) (malsVec3, malsVec3) {
	up := malsVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.9 {
		up = malsVec3{1, 0, 0}
	}
	u := malsNormVec(malsCross(up, axis))
	v := malsNormVec(malsCross(axis, u))
	return u, v
}

type malsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *malsSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = malsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *malsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *malsSubmesh) addQuad(a, b, c, d, n malsVec3, uScale, vScale float64) {
	va := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	vb := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	vc := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	vd := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

func malsAddBox(m *malsSubmesh, c malsVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z front
	m.addQuad(malsVec3{x0, y0, z1}, malsVec3{x1, y0, z1}, malsVec3{x1, y1, z1}, malsVec3{x0, y1, z1}, malsVec3{0, 0, 1}, sx, sy)
	// -Z back
	m.addQuad(malsVec3{x1, y0, z0}, malsVec3{x0, y0, z0}, malsVec3{x0, y1, z0}, malsVec3{x1, y1, z0}, malsVec3{0, 0, -1}, sx, sy)
	// +X right
	m.addQuad(malsVec3{x1, y0, z1}, malsVec3{x1, y0, z0}, malsVec3{x1, y1, z0}, malsVec3{x1, y1, z1}, malsVec3{1, 0, 0}, sz, sy)
	// -X left
	m.addQuad(malsVec3{x0, y0, z0}, malsVec3{x0, y0, z1}, malsVec3{x0, y1, z1}, malsVec3{x0, y1, z0}, malsVec3{-1, 0, 0}, sz, sy)
	// +Y top
	m.addQuad(malsVec3{x0, y1, z1}, malsVec3{x1, y1, z1}, malsVec3{x1, y1, z0}, malsVec3{x0, y1, z0}, malsVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	m.addQuad(malsVec3{x0, y0, z0}, malsVec3{x1, y0, z0}, malsVec3{x1, y0, z1}, malsVec3{x0, y0, z1}, malsVec3{0, -1, 0}, sx, sz)
}

func malsAddRotBox(m *malsSubmesh, c malsVec3, sx, sy, sz, yaw float64) {
	cy, syw := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) malsVec3 {
		return malsVec3{
			x: c.x + lx*cy + lz*syw,
			y: c.y + ly,
			z: c.z - lx*syw + lz*cy,
		}
	}
	nf := func(nx, ny, nz float64) malsVec3 {
		return malsNormVec(malsVec3{
			x: nx*cy + nz*syw,
			y: ny,
			z: -nx*syw + nz*cy,
		})
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), sx, sy)
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), sx, sy)
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), sz, sy)
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), sz, sy)
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), sx, sz)
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), sx, sz)
}

func malsAddCylinder(m *malsSubmesh, p0, p1 malsVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	diff := p1.sub(p0)
	length := diff.len()
	if length < 1e-6 {
		return
	}
	axis := diff.mul(1.0 / length)
	u, v := malsBasis(axis)

	ring0 := make([]uint32, segs)
	ring1 := make([]uint32, segs)
	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		n := malsNormVec(radial.add(axis.mul(slope)))
		q0 := p0.add(radial.mul(r0))
		q1 := p1.add(radial.mul(r1))
		uf := float64(i) / float64(segs)
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, uf, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, uf, length)
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addTri(ring0[i], ring0[ni], ring1[ni])
		m.addTri(ring0[i], ring1[ni], ring1[i])
	}

	if capEnds {
		if r0 > 1e-6 {
			n0 := axis.mul(-1)
			c0 := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
			cap0 := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
				q0 := p0.add(radial.mul(r0))
				cap0[i] = m.addVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := 0; i < segs; i++ {
				ni := (i + 1) % segs
				m.addTri(c0, cap0[ni], cap0[i])
			}
		}
		if r1 > 1e-6 {
			c1 := m.addVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
			cap1 := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
				q1 := p1.add(radial.mul(r1))
				cap1[i] = m.addVertex(q1.x, q1.y, q1.z, axis.x, axis.y, axis.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := 0; i < segs; i++ {
				ni := (i + 1) % segs
				m.addTri(c1, cap1[i], cap1[ni])
			}
		}
	}
}

func malsAddSphere(m *malsSubmesh, c malsVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 8 {
		segs = 8
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := c.x + rx*nx
			py := c.y + ry*ny
			pz := c.z + rz*nz
			invNx, invNy, invNz := malsNormalize3(nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6))
			row[s] = m.addVertex(px, py, pz, invNx, invNy, invNz, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			a, b, cIdx, d := grid[r][s], grid[r+1][s], grid[r+1][ns], grid[r][ns]
			if r > 0 {
				m.addTri(a, b, d)
			}
			if r < rings-1 {
				m.addTri(b, cIdx, d)
			}
		}
	}
}

// malsAddLathe builds a rotational surface around the Y axis from profile points {radius, yOffset}.
func malsAddLathe(m *malsSubmesh, cx, yBase, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	nP := len(profile)
	rings := make([][]uint32, nP)

	for k := 0; k < nP; k++ {
		r := math.Max(profile[k][0], 1e-5)
		y := yBase + profile[k][1]
		var dr, dy float64
		switch {
		case k == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case k == nP-1:
			dr = profile[k][0] - profile[k-1][0]
			dy = profile[k][1] - profile[k-1][1]
		default:
			dr = profile[k+1][0] - profile[k-1][0]
			dy = profile[k+1][1] - profile[k-1][1]
		}
		// Outward radial normal in (r, y) plane: (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		vCoord := float64(k) / float64(nP-1)
		row := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := cx + r*ca
			pz := cz + r*sa
			row[s] = m.addVertex(px, y, pz, nr*ca, ny, nr*sa, float64(s)/float64(segs), vCoord)
		}
		rings[k] = row
	}

	for k := 0; k < nP-1; k++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			a, b, cIdx, d := rings[k][s], rings[k][ns], rings[k+1][ns], rings[k+1][s]
			m.addTri(a, cIdx, b)
			m.addTri(a, d, cIdx)
		}
	}

	if capBottom && profile[0][0] > 1e-5 {
		y0 := yBase + profile[0][1]
		r0 := profile[0][0]
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			m.addTri(center, capRing[s], capRing[ns])
		}
	}
	if capTop && profile[nP-1][0] > 1e-5 {
		y1 := yBase + profile[nP-1][1]
		r1 := profile[nP-1][0]
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[s] = m.addVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			m.addTri(center, capRing[ns], capRing[s])
		}
	}
}

func malsAddTorus(m *malsSubmesh, c, axis malsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ax := malsNormVec(axis)
	u, v := malsBasis(ax)

	grid := make([][]uint32, majorSegs)
	for i := 0; i < majorSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		radial := u.mul(math.Cos(a)).add(v.mul(math.Sin(a)))
		ringCenter := c.add(radial.mul(majorR))
		row := make([]uint32, minorSegs)
		for j := 0; j < minorSegs; j++ {
			b := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			n := malsNormVec(radial.mul(math.Cos(b)).add(ax.mul(math.Sin(b))))
			p := ringCenter.add(n.mul(minorR))
			row[j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			a, b, cIdx, d := grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj]
			m.addTri(a, b, cIdx)
			m.addTri(a, cIdx, d)
		}
	}
}

// malsAddTube sweeps a circular tube of given radius along a 3D polyline using parallel transport.
func malsAddTube(m *malsSubmesh, pts []malsVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	n := len(pts)
	tans := make([]malsVec3, n)
	for i := 0; i < n; i++ {
		var d malsVec3
		switch {
		case i == 0:
			d = pts[1].sub(pts[0])
		case i == n-1:
			d = pts[i].sub(pts[i-1])
		default:
			d = pts[i+1].sub(pts[i-1])
		}
		tans[i] = malsNormVec(d)
	}

	u, v := malsBasis(tans[0])
	rings := make([][]uint32, n)
	dist := 0.0
	for i := 0; i < n; i++ {
		if i > 0 {
			dist += pts[i].sub(pts[i-1]).len()
			// Parallel transport u onto plane perpendicular to tans[i].
			proj := u.sub(tans[i].mul(u.dot(tans[i])))
			if proj.len() > 1e-6 {
				u = malsNormVec(proj)
			} else {
				u, _ = malsBasis(tans[i])
			}
			v = malsNormVec(malsCross(tans[i], u))
		}
		row := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			p := pts[i].add(radial.mul(radius))
			row[s] = m.addVertex(p.x, p.y, p.z, radial.x, radial.y, radial.z, float64(s)/float64(segs), dist*4.0)
		}
		rings[i] = row
	}

	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			a, b, cIdx, d := rings[i][s], rings[i][ns], rings[i+1][ns], rings[i+1][s]
			m.addTri(a, b, cIdx)
			m.addTri(a, cIdx, d)
		}
	}

	if capEnds {
		n0 := tans[0].mul(-1)
		u0, v0 := malsBasis(tans[0])
		c0 := m.addVertex(pts[0].x, pts[0].y, pts[0].z, n0.x, n0.y, n0.z, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			radial := u0.mul(math.Cos(ang)).add(v0.mul(math.Sin(ang)))
			p := pts[0].add(radial.mul(radius))
			cap0[s] = m.addVertex(p.x, p.y, p.z, n0.x, n0.y, n0.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			m.addTri(c0, cap0[ns], cap0[s])
		}

		last := n - 1
		n1 := tans[last]
		c1 := m.addVertex(pts[last].x, pts[last].y, pts[last].z, n1.x, n1.y, n1.z, 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			p := pts[last].add(radial.mul(radius))
			cap1[s] = m.addVertex(p.x, p.y, p.z, n1.x, n1.y, n1.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			m.addTri(c1, cap1[s], cap1[ns])
		}
	}
}

// malsBuilder holds the distinct PBR submeshes of an alchemy stand.
type malsBuilder struct {
	oak       *malsSubmesh
	brass     *malsSubmesh
	copper    *malsSubmesh
	glass     *malsSubmesh
	cork      *malsSubmesh
	stone     *malsSubmesh
	leather   *malsSubmesh
	parchment *malsSubmesh
	herb      *malsSubmesh
	crimson   *malsSubmesh
	cobalt    *malsSubmesh
	emerald   *malsSubmesh
	flame     *malsSubmesh
	rng       *malsRNG
}

func malsNewBuilder(seed int64) *malsBuilder {
	return &malsBuilder{
		oak:       &malsSubmesh{},
		brass:     &malsSubmesh{},
		copper:    &malsSubmesh{},
		glass:     &malsSubmesh{},
		cork:      &malsSubmesh{},
		stone:     &malsSubmesh{},
		leather:   &malsSubmesh{},
		parchment: &malsSubmesh{},
		herb:      &malsSubmesh{},
		crimson:   &malsSubmesh{},
		cobalt:    &malsSubmesh{},
		emerald:   &malsSubmesh{},
		flame:     &malsSubmesh{},
		rng:       malsNewRNG(seed),
	}
}

func (b *malsBuilder) potionSubmesh(idx int) *malsSubmesh {
	switch idx % 3 {
	case 0:
		return b.crimson
	case 1:
		return b.cobalt
	default:
		return b.emerald
	}
}

func (b *malsBuilder) allSubmeshes() []*malsSubmesh {
	return []*malsSubmesh{
		b.oak, b.brass, b.copper, b.glass, b.cork, b.stone,
		b.leather, b.parchment, b.herb, b.crimson, b.cobalt, b.emerald, b.flame,
	}
}

// Shared prop builders used across styles.

// malsAddTurnedLeg builds a carved oak table leg from y=0 to y=topY.
func (b *malsBuilder) addTurnedLeg(cx, cz, topY, radius float64) {
	profile := [][2]float64{
		{radius * 0.92, 0.0},
		{radius * 1.08, topY * 0.04},
		{radius * 0.78, topY * 0.10},
		{radius * 0.72, topY * 0.24},
		{radius * 1.05, topY * 0.30},
		{radius * 0.80, topY * 0.36},
		{radius * 0.88, topY * 0.72},
		{radius * 1.12, topY * 0.80},
		{radius * 0.95, topY * 0.86},
		{radius * 1.05, topY},
	}
	malsAddLathe(b.oak, cx, 0, cz, profile, 12, true, true)
	// Brass foot ferrule.
	malsAddCylinder(b.brass, malsVec3{cx, 0, cz}, malsVec3{cx, topY * 0.035, cz}, radius*0.95, radius*1.04, 12, true)
}

// malsAddRoundFlask builds a spherical/round-bottomed glass flask with glowing liquid and optional cork.
func (b *malsBuilder) addRoundFlask(cx, yBase, cz, radius, fillRatio float64, potionIdx int, corked bool) {
	neckH := radius * 0.85
	neckR := radius * 0.30
	lipR := radius * 0.38
	glassProf := [][2]float64{
		{radius * 0.45, 0.0},
		{radius * 0.88, radius * 0.28},
		{radius * 1.00, radius * 0.72},
		{radius * 0.92, radius * 1.18},
		{radius * 0.56, radius * 1.56},
		{neckR, radius * 1.78},
		{neckR, radius*1.78 + neckH},
		{lipR, radius*1.78 + neckH + radius*0.10},
		{neckR * 1.05, radius*1.78 + neckH + radius*0.16},
	}
	malsAddLathe(b.glass, cx, yBase, cz, glassProf, 14, true, true)

	// Glowing liquid inside.
	if fillRatio > 0.05 {
		liqTop := radius * (0.30 + 1.15*math.Min(fillRatio, 0.95))
		liqProf := [][2]float64{
			{radius * 0.40, radius * 0.05},
			{radius * 0.80, math.Min(liqTop*0.35, radius*0.32)},
			{radius * 0.91, math.Min(liqTop*0.72, radius*0.74)},
			{radius * 0.84, liqTop},
		}
		malsAddLathe(b.potionSubmesh(potionIdx), cx, yBase, cz, liqProf, 12, true, true)
	}

	if corked {
		corkBase := yBase + radius*1.78 + neckH*0.72
		malsAddCylinder(b.cork,
			malsVec3{cx, corkBase, cz},
			malsVec3{cx, corkBase + radius*0.58, cz},
			neckR*0.86, neckR*1.12, 10, true)
	}
}

// malsAddConicalFlask builds an Erlenmeyer-style conical potion bottle with liquid and cork.
func (b *malsBuilder) addConicalFlask(cx, yBase, cz, radius, height, fillRatio float64, potionIdx int, corked bool) {
	neckR := radius * 0.28
	bodyH := height * 0.65
	glassProf := [][2]float64{
		{radius * 0.96, 0.0},
		{radius, height * 0.08},
		{radius * 0.65, bodyH * 0.55},
		{neckR * 1.15, bodyH},
		{neckR, height * 0.92},
		{neckR * 1.32, height * 0.97},
		{neckR * 1.05, height},
	}
	malsAddLathe(b.glass, cx, yBase, cz, glassProf, 14, true, true)

	if fillRatio > 0.05 {
		liqH := bodyH * math.Min(fillRatio, 0.9)
		topR := radius * (1.0 - 0.65*(liqH/bodyH)) * 0.88
		liqProf := [][2]float64{
			{radius * 0.88, height * 0.03},
			{radius * 0.90, math.Min(liqH*0.3, height*0.10)},
			{topR, liqH},
		}
		malsAddLathe(b.potionSubmesh(potionIdx), cx, yBase, cz, liqProf, 12, true, true)
	}

	if corked {
		corkBase := yBase + height*0.86
		malsAddCylinder(b.cork,
			malsVec3{cx, corkBase, cz},
			malsVec3{cx, corkBase + height*0.20, cz},
			neckR*0.82, neckR*1.08, 10, true)
	}
}

// malsAddVial builds a slim cylindrical potion vial with glowing fluid and cork.
func (b *malsBuilder) addVial(cx, yBase, cz, radius, height, fillRatio float64, potionIdx int, corked bool) {
	glassProf := [][2]float64{
		{radius * 0.85, 0.0},
		{radius, height * 0.06},
		{radius, height * 0.84},
		{radius * 0.78, height * 0.92},
		{radius * 1.06, height * 0.98},
		{radius * 0.84, height},
	}
	malsAddLathe(b.glass, cx, yBase, cz, glassProf, 10, true, true)

	if fillRatio > 0.05 {
		liqH := height * 0.78 * math.Min(fillRatio, 0.95)
		malsAddCylinder(b.potionSubmesh(potionIdx),
			malsVec3{cx, yBase + height*0.04, cz},
			malsVec3{cx, yBase + liqH, cz},
			radius*0.84, radius*0.84, 10, true)
	}
	if corked {
		malsAddCylinder(b.cork,
			malsVec3{cx, yBase + height*0.88, cz},
			malsVec3{cx, yBase + height*1.12, cz},
			radius*0.68, radius*0.86, 8, true)
	}
}

// malsAddMortarAndPestle builds a weathered stone mortar bowl and resting pestle.
func (b *malsBuilder) addMortarAndPestle(cx, yBase, cz, scale float64) {
	r := 0.085 * scale
	h := 0.095 * scale
	mortarProf := [][2]float64{
		{r * 0.62, 0.0},
		{r * 0.70, h * 0.14},
		{r * 0.96, h * 0.45},
		{r * 1.02, h * 0.88},
		{r * 1.06, h * 0.96},
		{r * 0.96, h},
		{r * 0.78, h * 0.95},
		{r * 0.68, h * 0.50},
		{r * 0.42, h * 0.24},
	}
	malsAddLathe(b.stone, cx, yBase, cz, mortarProf, 16, true, false)

	// Angled stone pestle resting inside the bowl.
	yaw := b.rng.rangeF(0.2, 1.1)
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	p0 := malsVec3{cx - dx*r*0.18, yBase + h*0.28, cz - dz*r*0.18}
	p1 := malsVec3{cx + dx*r*1.15, yBase + h*1.65, cz + dz*r*1.15}
	malsAddCylinder(b.stone, p0, p1, r*0.22, r*0.14, 10, true)
	malsAddSphere(b.stone, p0, r*0.22, r*0.22, r*0.22, 6, 10)
	malsAddSphere(b.stone, p1, r*0.15, r*0.15, r*0.15, 6, 10)
}

// malsAddBalanceScales builds a brass apothecary balance scale with hanging pans.
func (b *malsBuilder) addBalanceScales(cx, yBase, cz, scale float64) {
	baseR := 0.068 * scale
	postH := 0.28 * scale
	beamW := 0.22 * scale

	// Turned brass base.
	baseProf := [][2]float64{
		{baseR, 0.0},
		{baseR * 0.95, 0.014 * scale},
		{baseR * 0.55, 0.026 * scale},
		{baseR * 0.30, 0.044 * scale},
	}
	malsAddLathe(b.brass, cx, yBase, cz, baseProf, 14, true, true)
	// Upright column & finial.
	malsAddCylinder(b.brass, malsVec3{cx, yBase + 0.04*scale, cz}, malsVec3{cx, yBase + postH, cz}, 0.011*scale, 0.008*scale, 10, true)
	malsAddSphere(b.brass, malsVec3{cx, yBase + postH + 0.012*scale, cz}, 0.014*scale, 0.018*scale, 0.014*scale, 6, 10)

	// Slight deterministic tilt on the crossbeam.
	tilt := b.rng.rangeF(-0.08, 0.08)
	beamY := yBase + postH - 0.018*scale
	leftTip := malsVec3{cx - beamW*0.5*math.Cos(tilt), beamY - beamW*0.5*math.Sin(tilt), cz}
	rightTip := malsVec3{cx + beamW*0.5*math.Cos(tilt), beamY + beamW*0.5*math.Sin(tilt), cz}
	malsAddCylinder(b.brass, leftTip, rightTip, 0.006*scale, 0.006*scale, 8, true)

	// Hanging brass pans on 3 chains each.
	drop := 0.14 * scale
	panR := 0.044 * scale
	for _, tip := range []malsVec3{leftTip, rightTip} {
		panY := tip.y - drop
		panProf := [][2]float64{
			{panR * 0.55, 0.0},
			{panR * 0.95, 0.010 * scale},
			{panR, 0.016 * scale},
		}
		malsAddLathe(b.brass, tip.x, panY, tip.z, panProf, 12, true, true)
		for k := 0; k < 3; k++ {
			ang := float64(k) * 2.0 * math.Pi / 3.0
			rim := malsVec3{tip.x + panR*0.92*math.Cos(ang), panY + 0.014*scale, tip.z + panR*0.92*math.Sin(ang)}
			malsAddCylinder(b.brass, tip, rim, 0.0022*scale, 0.0022*scale, 6, false)
		}
	}
}

// malsAddOpenGrimoire builds an open leather-bound alchemy tome with parchment pages and brass clasps.
func (b *malsBuilder) addOpenGrimoire(cx, yBase, cz, scale, yaw float64) {
	bw := 0.32 * scale
	bd := 0.22 * scale
	coverT := 0.010 * scale
	pageH := 0.022 * scale

	// Leather cover boards + spine.
	malsAddRotBox(b.leather, malsVec3{cx, yBase + coverT*0.5, cz}, bw, coverT, bd, yaw)
	// Left & right parchment page blocks.
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	for _, side := range []float64{-1, 1} {
		offX := side * bw * 0.23
		px := cx + offX*cy
		pz := cz - offX*sy
		malsAddRotBox(b.parchment, malsVec3{px, yBase + coverT + pageH*0.5, pz}, bw*0.44, pageH, bd*0.90, yaw)
		// Slightly raised inner page curve.
		innerOff := side * bw * 0.14
		malsAddRotBox(b.parchment, malsVec3{cx + innerOff*cy, yBase + coverT + pageH + 0.004*scale, cz - innerOff*sy}, bw*0.24, 0.005*scale, bd*0.88, yaw)
	}
	// Brass spine rib and corner clasps.
	malsAddRotBox(b.brass, malsVec3{cx, yBase + coverT + pageH*0.35, cz}, 0.016*scale, pageH*0.7, bd*0.96, yaw)
	for _, sx := range []float64{-0.48, 0.48} {
		for _, sz := range []float64{-0.46, 0.46} {
			lx, lz := sx*bw, sz*bd
			wx := cx + lx*cy + lz*sy
			wz := cz - lx*sy + lz*cy
			malsAddRotBox(b.brass, malsVec3{wx, yBase + coverT*0.65, wz}, 0.024*scale, coverT*1.3, 0.024*scale, yaw)
		}
	}
}

// malsAddCandleholder builds a brass saucer candleholder with tallow candle and glowing flame.
func (b *malsBuilder) addCandleholder(cx, yBase, cz, scale float64) {
	r := 0.048 * scale
	saucer := [][2]float64{
		{r * 0.70, 0.0},
		{r, 0.012 * scale},
		{r * 0.92, 0.018 * scale},
		{r * 0.34, 0.014 * scale},
		{r * 0.36, 0.036 * scale},
	}
	malsAddLathe(b.brass, cx, yBase, cz, saucer, 12, true, true)
	// Finger loop handle.
	malsAddTorus(b.brass, malsVec3{cx + r*1.05, yBase + 0.022*scale, cz}, malsVec3{0, 0, 1}, 0.016*scale, 0.0035*scale, 10, 6)
	// Wax candle.
	candleH := b.rng.rangeF(0.08, 0.13) * scale
	malsAddCylinder(b.parchment,
		malsVec3{cx, yBase + 0.024*scale, cz},
		malsVec3{cx, yBase + 0.024*scale + candleH, cz},
		0.014*scale, 0.012*scale, 10, true)
	// Emissive teardrop flame.
	flameY := yBase + 0.024*scale + candleH + 0.018*scale
	malsAddSphere(b.flame, malsVec3{cx, flameY, cz}, 0.0075*scale, 0.019*scale, 0.0075*scale, 6, 8)
}

// malsAddHerbBundle builds a hanging dried herb bundle suspended from yTop downward.
func (b *malsBuilder) addHerbBundle(cx, yTop, cz, length, radius float64) {
	// Twine loop & stem tie.
	malsAddCylinder(b.cork, malsVec3{cx, yTop, cz}, malsVec3{cx, yTop - length*0.18, cz}, radius*0.14, radius*0.20, 6, true)
	malsAddTorus(b.cork, malsVec3{cx, yTop - length*0.22, cz}, malsVec3{0, 1, 0}, radius*0.30, radius*0.09, 10, 6)
	// Flared dried herb foliage cluster hanging downward.
	prof := [][2]float64{
		{radius * 0.22, -length},
		{radius * 0.85, -length * 0.76},
		{radius * 1.00, -length * 0.52},
		{radius * 0.62, -length * 0.28},
		{radius * 0.24, -length * 0.16},
	}
	malsAddLathe(b.herb, cx, yTop, cz, prof, 8, true, true)
}

// malsAddSpiritBurnerAlembic builds a tripod spirit burner, boiling flask, brass alembic head,
// coiled copper condenser tube, brass support rod/ring clamp, and catch flask.
func (b *malsBuilder) addSpiritBurnerAlembic(cx, yBase, cz, scale float64) {
	burnerR := 0.068 * scale
	tripodH := 0.13 * scale
	ringY := yBase + tripodH

	// Spirit lamp base & reservoir.
	lampProf := [][2]float64{
		{burnerR * 0.72, 0.0},
		{burnerR * 0.80, 0.026 * scale},
		{burnerR * 0.42, 0.050 * scale},
		{burnerR * 0.24, 0.062 * scale},
	}
	malsAddLathe(b.brass, cx, yBase, cz, lampProf, 12, true, true)
	// Glowing spirit flame.
	malsAddSphere(b.flame, malsVec3{cx, yBase + 0.086*scale, cz}, 0.018*scale, 0.032*scale, 0.018*scale, 8, 10)

	// Brass tripod ring + 3 splayed legs.
	malsAddTorus(b.brass, malsVec3{cx, ringY, cz}, malsVec3{0, 1, 0}, burnerR*1.05, 0.0065*scale, 16, 8)
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.0*math.Pi/3.0 + 0.35
		top := malsVec3{cx + burnerR*1.05*math.Cos(ang), ringY, cz + burnerR*1.05*math.Sin(ang)}
		bot := malsVec3{cx + burnerR*1.32*math.Cos(ang), yBase, cz + burnerR*1.32*math.Sin(ang)}
		malsAddCylinder(b.brass, bot, top, 0.006*scale, 0.006*scale, 8, true)
	}

	// Spherical glass boiling flask seated in the tripod ring.
	flaskR := 0.095 * scale
	flaskCenterY := ringY + flaskR*0.65
	malsAddSphere(b.glass, malsVec3{cx, flaskCenterY, cz}, flaskR, flaskR*0.95, flaskR, 12, 16)
	// Boiling glowing emerald elixir inside.
	malsAddSphere(b.emerald, malsVec3{cx, flaskCenterY - flaskR*0.24, cz}, flaskR*0.82, flaskR*0.58, flaskR*0.82, 10, 14)

	// Brass alembic collar and domed retort head.
	collarY := flaskCenterY + flaskR*0.84
	headProf := [][2]float64{
		{flaskR * 0.44, 0.0},
		{flaskR * 0.48, 0.024 * scale},
		{flaskR * 0.34, 0.055 * scale},
		{flaskR * 0.62, 0.115 * scale},
		{flaskR * 0.52, 0.175 * scale},
		{flaskR * 0.18, 0.215 * scale},
	}
	malsAddLathe(b.brass, cx, collarY, cz, headProf, 14, true, true)

	// Upright brass retort stand & clamp holding the condenser.
	coilX := cx + 0.24*scale
	coilZ := cz - 0.02*scale
	rodX := cx + 0.14*scale
	rodZ := cz - 0.09*scale
	rodH := 0.56 * scale
	malsAddBox(b.brass, malsVec3{rodX, yBase + 0.01*scale, rodZ}, 0.07*scale, 0.02*scale, 0.07*scale)
	malsAddCylinder(b.brass, malsVec3{rodX, yBase + 0.02*scale, rodZ}, malsVec3{rodX, yBase + rodH, rodZ}, 0.008*scale, 0.008*scale, 8, true)
	// Clamp arm to condenser coil.
	clampY := yBase + 0.34*scale
	malsAddCylinder(b.brass, malsVec3{rodX, clampY, rodZ}, malsVec3{coilX, clampY, coilZ}, 0.006*scale, 0.006*scale, 8, true)
	malsAddTorus(b.brass, malsVec3{coilX, clampY, coilZ}, malsVec3{0, 1, 0}, 0.055*scale, 0.006*scale, 14, 6)

	// Swan-neck copper vapor tube arching from alembic dome top into helical condenser coil.
	var tubePts []malsVec3
	domeTopY := collarY + 0.20*scale
	archSteps := 12
	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps)
		px := cx + (coilX+0.048*scale-cx)*t
		py := domeTopY + 0.08*scale*math.Sin(t*math.Pi) - 0.06*scale*t
		pz := cz + (coilZ-cz)*t
		tubePts = append(tubePts, malsVec3{px, py, pz})
	}
	// Helical copper condenser coil descending toward catch flask.
	coilTopY := tubePts[len(tubePts)-1].y
	coilBotY := yBase + 0.16*scale
	coilR := 0.048 * scale
	turns := 3.5
	coilSteps := 42
	for i := 1; i <= coilSteps; i++ {
		t := float64(i) / float64(coilSteps)
		ang := t * turns * 2.0 * math.Pi
		px := coilX + coilR*math.Cos(ang)
		py := coilTopY + (coilBotY-coilTopY)*t
		pz := coilZ + coilR*math.Sin(ang)
		tubePts = append(tubePts, malsVec3{px, py, pz})
	}
	// Final drip spout centered above catch flask.
	tubePts = append(tubePts,
		malsVec3{coilX, coilBotY - 0.025*scale, coilZ},
		malsVec3{coilX, coilBotY - 0.055*scale, coilZ},
	)
	malsAddTube(b.copper, tubePts, 0.0095*scale, 8, true)

	// Catch flask collecting glowing cobalt distillate.
	b.addConicalFlask(coilX, yBase, coilZ, 0.052*scale, 0.12*scale, 0.65, 1, false)
}

// Style 1: workbench — classic RPG alchemy crafting table.
func (b *malsBuilder) buildWorkbench(cfg malsNormOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Max(0.055, h*0.068)
	apronH := math.Max(0.09, h*0.115)
	legR := math.Min(w, d) * 0.046
	legTopY := h - topThick
	shelfY := h * 0.24
	shelfThick := 0.032

	// Beveled oak slab tabletop (main slab + underside lip).
	malsAddBox(b.oak, malsVec3{0, h - topThick*0.42, 0}, w, topThick*0.84, d)
	malsAddBox(b.oak, malsVec3{0, h - topThick*0.92, 0}, w-0.024, topThick*0.16, d-0.024)
	// Brass corner reinforcement brackets on tabletop.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			malsAddBox(b.brass, malsVec3{sx * (w*0.5 - 0.028), h - topThick*0.42, sz * (d*0.5 - 0.028)}, 0.062, topThick*0.90, 0.062)
		}
	}

	// Apron frame under tabletop.
	insetX := w*0.5 - legR*1.65
	insetZ := d*0.5 - legR*1.65
	apronY := legTopY - apronH*0.5
	malsAddBox(b.oak, malsVec3{0, apronY, insetZ}, insetX*2.0, apronH, 0.028)
	malsAddBox(b.oak, malsVec3{0, apronY, -insetZ}, insetX*2.0, apronH, 0.028)
	malsAddBox(b.oak, malsVec3{-insetX, apronY, 0}, 0.028, apronH, insetZ*2.0)
	malsAddBox(b.oak, malsVec3{insetX, apronY, 0}, 0.028, apronH, insetZ*2.0)

	// Two front drawers with brass ring pulls.
	drawerW := insetX * 0.82
	for _, side := range []float64{-1, 1} {
		dx := side * insetX * 0.48
		pullOut := b.rng.rangeF(0.0, 0.018)
		dz := insetZ + 0.016 + pullOut
		malsAddBox(b.oak, malsVec3{dx, apronY, dz}, drawerW, apronH*0.76, 0.022)
		malsAddCylinder(b.brass, malsVec3{dx, apronY, dz + 0.010}, malsVec3{dx, apronY, dz + 0.022}, 0.014, 0.012, 10, true)
		malsAddTorus(b.brass, malsVec3{dx, apronY - 0.012, dz + 0.022}, malsVec3{0, 0, 1}, 0.016, 0.0038, 12, 6)
	}

	// Four carved/turned oak legs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addTurnedLeg(sx*insetX, sz*insetZ, legTopY, legR)
		}
	}

	// Perimeter stretcher rails & slatted lower ingredient shelf.
	malsAddBox(b.oak, malsVec3{0, shelfY - 0.018, insetZ}, insetX*2.0, 0.036, 0.032)
	malsAddBox(b.oak, malsVec3{0, shelfY - 0.018, -insetZ}, insetX*2.0, 0.036, 0.032)
	malsAddBox(b.oak, malsVec3{-insetX, shelfY - 0.018, 0}, 0.032, 0.036, insetZ*2.0)
	malsAddBox(b.oak, malsVec3{insetX, shelfY - 0.018, 0}, 0.032, 0.036, insetZ*2.0)
	slats := 5
	slatD := (insetZ * 1.85) / float64(slats)
	for i := 0; i < slats; i++ {
		sz := -insetZ*0.92 + slatD*(float64(i)+0.5)
		malsAddBox(b.oak, malsVec3{0, shelfY + shelfThick*0.5, sz}, insetX*1.94, shelfThick, slatD*0.84)
	}

	// Lower shelf props: reagent crate, stoneware jars, spare flasks.
	shelfTop := shelfY + shelfThick
	propScale := math.Min(w/1.6, d/0.8)
	propScale = math.Max(0.65, math.Min(propScale, 1.35))

	// Wooden ingredient crate on left side of lower shelf.
	crateW, crateH, crateD := 0.34*propScale, 0.16*propScale, 0.26*propScale
	crateX := -w * 0.24
	malsAddRotBox(b.oak, malsVec3{crateX, shelfTop + crateH*0.5, 0.02}, crateW, crateH, crateD, b.rng.rangeF(-0.12, 0.12))
	malsAddRotBox(b.herb, malsVec3{crateX, shelfTop + crateH + 0.02*propScale, 0.02}, crateW*0.82, 0.045*propScale, crateD*0.78, 0.05)

	// Stoneware reagent jars on right side of lower shelf.
	for i := 0; i < 3; i++ {
		jx := w*0.10 + float64(i)*0.14*propScale
		jz := b.rng.rangeF(-0.08, 0.08) * d
		jr := (0.048 + b.rng.rangeF(-0.005, 0.008)) * propScale
		jh := (0.14 + b.rng.rangeF(-0.015, 0.025)) * propScale
		jarProf := [][2]float64{
			{jr * 0.82, 0.0},
			{jr, jh * 0.25},
			{jr * 0.96, jh * 0.72},
			{jr * 0.62, jh * 0.88},
			{jr * 0.74, jh},
		}
		malsAddLathe(b.stone, jx, shelfTop, jz, jarProf, 12, true, true)
		malsAddCylinder(b.cork, malsVec3{jx, shelfTop + jh*0.92, jz}, malsVec3{jx, shelfTop + jh*1.12, jz}, jr*0.52, jr*0.60, 8, true)
	}

	// Tabletop props (y = h):
	// 1. Spirit burner + glass alembic + coiled copper condenser on left-center.
	b.addSpiritBurnerAlembic(-w*0.26, h, -d*0.04, propScale)

	// 2. Stone mortar & pestle near center.
	b.addMortarAndPestle(w*0.06, h, d*0.16, propScale)

	// 3. Brass balance scales behind center-right.
	b.addBalanceScales(w*0.16, h, -d*0.18, propScale)

	// 4. Open leather grimoire on front-right.
	b.addOpenGrimoire(w*0.28, h, d*0.14, propScale, b.rng.rangeF(-0.22, -0.04))

	// 5. Brass candleholder on back-right.
	b.addCandleholder(w*0.38, h, -d*0.24, propScale)

	// 6. Cluster of glowing health/mana/emerald glass flasks on far-left & back edge.
	flaskOffsets := [][3]float64{
		{-w * 0.41, -d * 0.22, 0},
		{-w * 0.37, d * 0.22, 1},
		{-w * 0.43, d * 0.08, 2},
		{w * 0.02, -d * 0.28, 0},
		{w * 0.39, -d * 0.04, 1},
	}
	for i, fo := range flaskOffsets {
		fx := fo[0] + b.rng.rangeF(-0.015, 0.015)
		fz := fo[1] + b.rng.rangeF(-0.015, 0.015)
		pIdx := int(fo[2])
		fill := b.rng.rangeF(0.45, 0.85)
		switch i % 3 {
		case 0:
			b.addRoundFlask(fx, h, fz, 0.046*propScale, fill, pIdx, true)
		case 1:
			b.addConicalFlask(fx, h, fz, 0.045*propScale, 0.14*propScale, fill, pIdx, true)
		default:
			b.addVial(fx, h, fz, 0.022*propScale, 0.13*propScale, fill, pIdx, true)
		}
	}
}

// Style 2: distiller — towering brass-and-glass arcane distillation rack.
func (b *malsBuilder) buildDistiller(cfg malsNormOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Max(0.055, h*0.068)
	legR := math.Min(w, d) * 0.048
	insetX := w*0.5 - legR*1.6
	insetZ := d*0.5 - legR*1.6
	shelfY := h * 0.22

	// Reinforced oak & brass bench base.
	malsAddBox(b.oak, malsVec3{0, h - topThick*0.5, 0}, w, topThick, d)
	// Brass banding around tabletop perimeter.
	malsAddBox(b.brass, malsVec3{0, h - topThick*0.5, d*0.5 + 0.004}, w+0.012, topThick*0.72, 0.010)
	malsAddBox(b.brass, malsVec3{0, h - topThick*0.5, -d*0.5 - 0.004}, w+0.012, topThick*0.72, 0.010)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addTurnedLeg(sx*insetX, sz*insetZ, h-topThick, legR)
		}
	}
	// Lower oak shelf for large reagent carboys.
	malsAddBox(b.oak, malsVec3{0, shelfY, 0}, insetX*2.02, 0.034, insetZ*1.96)
	for i := 0; i < 3; i++ {
		cx := -w*0.26 + float64(i)*w*0.26
		b.addRoundFlask(cx, shelfY+0.017, b.rng.rangeF(-0.04, 0.04), 0.088*math.Min(w/1.6, 1.2), b.rng.rangeF(0.5, 0.85), i, true)
	}

	// Towering brass distillation rack rising above the bench.
	rackScale := math.Min(w/1.6, d/0.8)
	rackScale = math.Max(0.7, math.Min(rackScale, 1.35))
	rackH := h * 1.12
	colX := w * 0.40
	colZ := -d * 0.14
	colR := 0.022 * rackScale

	// Twin vertical brass columns with decorative bases & capitals.
	for _, sx := range []float64{-1, 1} {
		x := sx * colX
		malsAddCylinder(b.brass, malsVec3{x, h, colZ}, malsVec3{x, h + 0.045*rackScale, colZ}, colR*2.1, colR*1.4, 12, true)
		malsAddCylinder(b.brass, malsVec3{x, h + 0.04*rackScale, colZ}, malsVec3{x, h + rackH, colZ}, colR, colR*0.92, 12, true)
		malsAddSphere(b.brass, malsVec3{x, h + rackH + 0.025*rackScale, colZ}, colR*1.5, colR*1.8, colR*1.5, 8, 10)
	}

	// Horizontal brass crossbars at 3 tiers + arched top bridge.
	for _, frac := range []float64{0.32, 0.64, 0.94} {
		by := h + rackH*frac
		malsAddCylinder(b.brass, malsVec3{-colX, by, colZ}, malsVec3{colX, by, colZ}, 0.013*rackScale, 0.013*rackScale, 10, true)
	}
	var archPts []malsVec3
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16.0
		ang := math.Pi * (1.0 - t)
		px := colX * math.Cos(ang)
		py := h + rackH + 0.14*rackScale*math.Sin(ang)
		archPts = append(archPts, malsVec3{px, py, colZ})
	}
	malsAddTube(b.brass, archPts, 0.014*rackScale, 10, true)
	// Central arcane finial at arch apex.
	apexY := h + rackH + 0.14*rackScale
	malsAddSphere(b.brass, malsVec3{0, apexY + 0.03*rackScale, colZ}, 0.028*rackScale, 0.042*rackScale, 0.028*rackScale, 8, 10)

	// Glowing crucible brazier on left-center of bench.
	brazX := -w * 0.22
	brazZ := d * 0.04
	brazR := 0.12 * rackScale
	brazProf := [][2]float64{
		{brazR * 0.55, 0.0},
		{brazR * 0.45, 0.04 * rackScale},
		{brazR * 0.98, 0.09 * rackScale},
		{brazR * 1.05, 0.14 * rackScale},
		{brazR * 0.88, 0.145 * rackScale},
		{brazR * 0.72, 0.09 * rackScale},
	}
	malsAddLathe(b.stone, brazX, h, brazZ, brazProf, 16, true, true)
	malsAddTorus(b.brass, malsVec3{brazX, h + 0.135*rackScale, brazZ}, malsVec3{0, 1, 0}, brazR*1.04, 0.011*rackScale, 16, 8)
	// Glowing ember mound & flame core inside brazier.
	malsAddSphere(b.flame, malsVec3{brazX, h + 0.13*rackScale, brazZ}, brazR*0.72, 0.038*rackScale, brazR*0.72, 8, 12)
	malsAddSphere(b.flame, malsVec3{brazX, h + 0.18*rackScale, brazZ}, brazR*0.30, 0.065*rackScale, brazR*0.30, 8, 10)

	// Primary spherical glass boiling flask clamped above the brazier.
	f1Y := h + rackH*0.34
	f1R := 0.135 * rackScale
	malsAddTorus(b.brass, malsVec3{brazX, f1Y - f1R*0.45, brazZ}, malsVec3{0, 1, 0}, f1R*0.86, 0.009*rackScale, 16, 8)
	malsAddCylinder(b.brass, malsVec3{brazX, f1Y - f1R*0.45, colZ}, malsVec3{brazX, f1Y - f1R*0.45, brazZ - f1R*0.82}, 0.008*rackScale, 0.008*rackScale, 8, true)
	malsAddSphere(b.glass, malsVec3{brazX, f1Y, brazZ}, f1R, f1R*0.96, f1R, 14, 18)
	malsAddSphere(b.crimson, malsVec3{brazX, f1Y - f1R*0.22, brazZ}, f1R*0.84, f1R*0.58, f1R*0.84, 10, 14)
	malsAddCylinder(b.glass, malsVec3{brazX, f1Y + f1R*0.85, brazZ}, malsVec3{brazX, f1Y + f1R*1.45, brazZ}, f1R*0.26, f1R*0.28, 12, false)
	malsAddTorus(b.brass, malsVec3{brazX, f1Y + f1R*1.42, brazZ}, malsVec3{0, 1, 0}, f1R*0.30, 0.008*rackScale, 12, 6)

	// Secondary elevated spherical glass reflux flask at center-upper tier.
	f2X := 0.0
	f2Y := h + rackH*0.68
	f2Z := d * 0.02
	f2R := 0.115 * rackScale
	malsAddTorus(b.brass, malsVec3{f2X, f2Y - f2R*0.40, f2Z}, malsVec3{0, 1, 0}, f2R*0.88, 0.008*rackScale, 16, 8)
	malsAddCylinder(b.brass, malsVec3{f2X, f2Y - f2R*0.40, colZ}, malsVec3{f2X, f2Y - f2R*0.40, f2Z - f2R*0.84}, 0.008*rackScale, 0.008*rackScale, 8, true)
	malsAddSphere(b.glass, malsVec3{f2X, f2Y, f2Z}, f2R, f2R, f2R, 14, 18)
	malsAddSphere(b.cobalt, malsVec3{f2X, f2Y - f2R*0.25, f2Z}, f2R*0.82, f2R*0.52, f2R*0.82, 10, 14)
	malsAddCylinder(b.brass, malsVec3{f2X, f2Y + f2R*0.88, f2Z}, malsVec3{f2X, f2Y + f2R*1.32, f2Z}, f2R*0.24, f2R*0.20, 12, true)

	// Curved copper vapor bridge from primary boiler -> secondary reflux flask.
	var bridge1 []malsVec3
	for i := 0; i <= 14; i++ {
		t := float64(i) / 14.0
		px := brazX + (f2X-f2R*0.85-brazX)*t
		py := (f1Y + f1R*1.42) + ((f2Y+f2R*0.35)-(f1Y+f1R*1.42))*t + 0.10*rackScale*math.Sin(t*math.Pi)
		pz := brazZ + (f2Z-brazZ)*t
		bridge1 = append(bridge1, malsVec3{px, py, pz})
	}
	malsAddTube(b.copper, bridge1, 0.011*rackScale, 8, true)

	// Tall helical glass condenser coil on right side around a central brass cooling column.
	coilX := w * 0.24
	coilZ := d * 0.04
	coilTopY := h + rackH*0.82
	coilBotY := h + 0.22*rackScale
	coilR := 0.072 * rackScale
	malsAddCylinder(b.brass, malsVec3{coilX, coilBotY - 0.03*rackScale, coilZ}, malsVec3{coilX, coilTopY + 0.05*rackScale, coilZ}, 0.014*rackScale, 0.014*rackScale, 10, true)
	malsAddTorus(b.brass, malsVec3{coilX, coilTopY, coilZ}, malsVec3{0, 1, 0}, coilR*1.12, 0.008*rackScale, 16, 6)
	malsAddTorus(b.brass, malsVec3{coilX, coilBotY, coilZ}, malsVec3{0, 1, 0}, coilR*1.12, 0.008*rackScale, 16, 6)
	malsAddCylinder(b.brass, malsVec3{coilX, coilTopY, colZ}, malsVec3{coilX, coilTopY, coilZ - coilR*1.1}, 0.008*rackScale, 0.008*rackScale, 8, true)
	malsAddCylinder(b.brass, malsVec3{coilX, coilBotY, colZ}, malsVec3{coilX, coilBotY, coilZ - coilR*1.1}, 0.008*rackScale, 0.008*rackScale, 8, true)

	// Vapor bridge from reflux flask top into helical glass condenser.
	var coilPts []malsVec3
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		px := f2X + (coilX+coilR-f2X)*t
		py := (f2Y + f2R*1.28) + (coilTopY-(f2Y+f2R*1.28))*t + 0.06*rackScale*math.Sin(t*math.Pi)
		pz := f2Z + (coilZ-f2Z)*t
		coilPts = append(coilPts, malsVec3{px, py, pz})
	}
	turns := 5.0
	steps := 60
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2.0 * math.Pi
		px := coilX + coilR*math.Cos(ang)
		py := coilTopY + (coilBotY-coilTopY)*t
		pz := coilZ + coilR*math.Sin(ang)
		coilPts = append(coilPts, malsVec3{px, py, pz})
	}
	coilPts = append(coilPts, malsVec3{coilX, coilBotY - 0.06*rackScale, coilZ})
	malsAddTube(b.glass, coilPts, 0.011*rackScale, 8, true)

	// Wooden drip-collection vial rack under the condenser spout.
	rackW := 0.28 * rackScale
	rackD := 0.10 * rackScale
	rackBaseY := h
	malsAddBox(b.oak, malsVec3{coilX, rackBaseY + 0.012*rackScale, coilZ}, rackW, 0.024*rackScale, rackD)
	malsAddBox(b.oak, malsVec3{coilX, rackBaseY + 0.085*rackScale, coilZ}, rackW, 0.016*rackScale, rackD*0.85)
	for _, sx := range []float64{-0.46, 0.46} {
		malsAddBox(b.oak, malsVec3{coilX + sx*rackW, rackBaseY + 0.05*rackScale, coilZ}, 0.018*rackScale, 0.085*rackScale, rackD*0.85)
	}
	vialCount := 5
	for i := 0; i < vialCount; i++ {
		vx := coilX - rackW*0.36 + float64(i)*(rackW*0.72/float64(vialCount-1))
		fill := b.rng.rangeF(0.45, 0.90)
		b.addVial(vx, rackBaseY+0.024*rackScale, coilZ, 0.018*rackScale, 0.13*rackScale, fill, i, i != vialCount/2)
	}

	// Center bench valve wheel, pressure dial & spare flasks.
	malsAddTorus(b.brass, malsVec3{0, h + rackH*0.32, colZ + 0.04*rackScale}, malsVec3{0, 0, 1}, 0.042*rackScale, 0.007*rackScale, 14, 6)
	malsAddCylinder(b.brass, malsVec3{0, h + rackH*0.32, colZ}, malsVec3{0, h + rackH*0.32, colZ + 0.045*rackScale}, 0.008*rackScale, 0.008*rackScale, 8, true)
	b.addConicalFlask(0.0, h, d*0.22, 0.052*rackScale, 0.15*rackScale, b.rng.rangeF(0.5, 0.85), 2, true)
	b.addCandleholder(-w*0.38, h, d*0.22, rackScale)
}

// Style 3: apothecary — tall medieval apothecary cabinet stand with cubbyhole drawers,
// tiered potion shelves, hanging herb bundles, and brass candleholder.
func (b *malsBuilder) buildApothecary(cfg malsNormOpts) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Max(0.05, h*0.062)
	plinthH := math.Max(0.06, h*0.08)
	wallT := 0.036

	// Lower apothecary cabinet base (plinth, side panels, back panel, counter worktop).
	malsAddBox(b.oak, malsVec3{0, plinthH * 0.5, 0}, w*0.96, plinthH, d*0.92)
	bodyH := h - topThick - plinthH
	bodyY := plinthH + bodyH*0.5
	// Back & side cabinet walls.
	malsAddBox(b.oak, malsVec3{0, bodyY, -d*0.44 + wallT*0.5}, w*0.94, bodyH, wallT)
	malsAddBox(b.oak, malsVec3{-w*0.47 + wallT*0.5, bodyY, 0}, wallT, bodyH, d*0.88)
	malsAddBox(b.oak, malsVec3{w*0.47 - wallT*0.5, bodyY, 0}, wallT, bodyH, d*0.88)
	// Counter worktop with overhanging lip.
	malsAddBox(b.oak, malsVec3{0, h - topThick*0.5, 0}, w, topThick, d)

	// Cubbyhole drawer grid in the lower cabinet front.
	cols := 4
	if w < 1.1 {
		cols = 3
	}
	rows := 3
	innerW := w*0.94 - wallT*2.0
	cellW := innerW / float64(cols)
	cellH := bodyH / float64(rows)
	frontZ := d * 0.44

	// Internal horizontal & vertical dividers.
	for r := 1; r < rows; r++ {
		dy := plinthH + float64(r)*cellH
		malsAddBox(b.oak, malsVec3{0, dy, 0}, innerW, 0.018, d*0.84)
	}
	for c := 1; c < cols; c++ {
		dx := -innerW*0.5 + float64(c)*cellW
		malsAddBox(b.oak, malsVec3{dx, bodyY, 0}, 0.018, bodyH, d*0.84)
	}

	// Individual apothecary drawers with brass cup knobs (some slightly open per seed).
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			dx := -innerW*0.5 + (float64(c)+0.5)*cellW
			dy := plinthH + (float64(r)+0.5)*cellH
			pullOut := 0.0
			if b.rng.float64() < 0.28 {
				pullOut = b.rng.rangeF(0.015, 0.065)
			}
			// Drawer box recessed slightly + front face.
			malsAddBox(b.oak, malsVec3{dx, dy, frontZ - 0.02 + pullOut*0.5}, cellW*0.90, cellH*0.84, 0.06+pullOut)
			malsAddBox(b.oak, malsVec3{dx, dy, frontZ + 0.012 + pullOut}, cellW*0.92, cellH*0.86, 0.020)
			// Brass label plate + knob.
			malsAddBox(b.brass, malsVec3{dx, dy + cellH*0.16, frontZ + 0.024 + pullOut}, cellW*0.36, cellH*0.16, 0.006)
			malsAddSphere(b.brass, malsVec3{dx, dy - cellH*0.08, frontZ + 0.032 + pullOut}, 0.013, 0.013, 0.013, 6, 8)
		}
	}

	// Tall upper apothecary hutch / tiered potion shelf unit.
	hutchH := h * 1.28
	hutchD := d * 0.46
	hutchZ := -d*0.5 + hutchD*0.5 + 0.02
	hutchY := h + hutchH*0.5

	// Hutch back board & side pilasters.
	malsAddBox(b.oak, malsVec3{0, hutchY, hutchZ - hutchD*0.5 + 0.014}, w*0.94, hutchH, 0.028)
	malsAddBox(b.oak, malsVec3{-w*0.47 + wallT*0.5, hutchY, hutchZ}, wallT, hutchH, hutchD)
	malsAddBox(b.oak, malsVec3{w*0.47 - wallT*0.5, hutchY, hutchZ}, wallT, hutchH, hutchD)

	// Stepped crown molding at top of hutch.
	crownY := h + hutchH
	malsAddBox(b.oak, malsVec3{0, crownY + 0.022, hutchZ + 0.012}, w*0.98, 0.044, hutchD+0.04)
	malsAddBox(b.oak, malsVec3{0, crownY + 0.056, hutchZ + 0.022}, w*1.04, 0.034, hutchD+0.07)
	// Brass trim strip across crown.
	malsAddBox(b.brass, malsVec3{0, crownY + 0.022, hutchZ + hutchD*0.5 + 0.034}, w*0.98, 0.014, 0.008)

	// Three tiered potion shelves + vertical cubby dividers.
	shelfCount := 3
	propScale := math.Min(w/1.6, d/0.8)
	propScale = math.Max(0.65, math.Min(propScale, 1.30))
	shelfSpan := hutchH * 0.72
	for s := 0; s < shelfCount; s++ {
		sy := h + hutchH*0.18 + float64(s)*(shelfSpan/float64(shelfCount))
		malsAddBox(b.oak, malsVec3{0, sy, hutchZ + 0.006}, innerW, 0.026, hutchD-0.02)
		// Populate shelf with rows of varied corked potion bottles.
		shelfTop := sy + 0.013
		bottles := int(math.Max(5, math.Floor(innerW/(0.13*propScale))))
		for i := 0; i < bottles; i++ {
			bx := -innerW*0.44 + float64(i)*(innerW*0.88/float64(bottles-1)) + b.rng.rangeF(-0.008, 0.008)
			bz := hutchZ + b.rng.rangeF(-0.025, 0.035)
			pIdx := (s*2 + i + b.rng.intn(2)) % 3
			fill := b.rng.rangeF(0.45, 0.90)
			switch (i + s) % 3 {
			case 0:
				b.addRoundFlask(bx, shelfTop, bz, 0.038*propScale, fill, pIdx, true)
			case 1:
				b.addConicalFlask(bx, shelfTop, bz, 0.038*propScale, 0.125*propScale, fill, pIdx, true)
			default:
				b.addVial(bx, shelfTop, bz, 0.020*propScale, 0.12*propScale, fill, pIdx, true)
			}
		}
	}

	// Brass hanging rod under the top crown with suspended dried herb bundles.
	rodY := crownY - 0.055
	rodZ := hutchZ + hutchD*0.36
	malsAddCylinder(b.brass, malsVec3{-innerW * 0.48, rodY, rodZ}, malsVec3{innerW * 0.48, rodY, rodZ}, 0.009*propScale, 0.009*propScale, 8, true)
	herbCount := int(math.Max(4, math.Floor(innerW/(0.24*propScale))))
	for i := 0; i < herbCount; i++ {
		hx := -innerW*0.40 + float64(i)*(innerW*0.80/float64(herbCount-1))
		hLen := b.rng.rangeF(0.16, 0.23) * propScale
		hRad := b.rng.rangeF(0.036, 0.050) * propScale
		b.addHerbBundle(hx, rodY, rodZ, hLen, hRad)
	}

	// Counter worktop props in front of the hutch.
	workZ := d * 0.22
	b.addMortarAndPestle(-w*0.28, h, workZ, propScale)
	b.addOpenGrimoire(0.0, h, workZ, propScale*0.92, b.rng.rangeF(-0.10, 0.10))
	b.addCandleholder(w*0.34, h, workZ-0.02, propScale)
	b.addRoundFlask(w*0.22, h, workZ+0.04, 0.042*propScale, 0.72, 0, true)
	b.addConicalFlask(-w*0.14, h, workZ-0.04, 0.040*propScale, 0.125*propScale, 0.65, 1, true)
}

func malsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func malsBuildScene(opts malsOptions) (*scenemodel.Built, malsReport, error) {
	cfg, err := malsNormalize(opts)
	if err != nil {
		return nil, malsReport{}, err
	}

	b := malsNewBuilder(cfg.seed)
	switch cfg.style {
	case "workbench":
		b.buildWorkbench(cfg)
	case "distiller":
		b.buildDistiller(cfg)
	case "apothecary":
		b.buildApothecary(cfg)
	}

	// Ground cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.allSubmeshes() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		dy := float32(-minY)
		for _, sm := range b.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += dy
			}
		}
	}

	type malsGroup struct {
		mesh *malsSubmesh
		mat  scenemodel.Material
	}
	groups := []malsGroup{
		{
			mesh: b.oak,
			mat: scenemodel.Material{
				Name:      "alchemy_oak",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.14, Z: 0.08, W: 1},
				Roughness: 0.78,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.brass,
			mat: scenemodel.Material{
				Name:      "alchemy_brass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.24, W: 1},
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			mesh: b.copper,
			mat: scenemodel.Material{
				Name:      "alchemy_copper",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.38, Z: 0.22, W: 1},
				Roughness: 0.30,
				Metallic:  0.88,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:         "alchemy_glass",
				BaseColor:    math3d.Vec4{X: 0.82, Y: 0.92, Z: 0.96, W: 0.34},
				Roughness:    0.08,
				Metallic:     0.02,
				Transmission: 0.72,
				IOR:          1.50,
				AlphaMode:    render3d.AlphaBlend,
				DoubleSided:  true,
			},
		},
		{
			mesh: b.cork,
			mat: scenemodel.Material{
				Name:      "alchemy_cork",
				BaseColor: math3d.Vec4{X: 0.58, Y: 0.44, Z: 0.28, W: 1},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.stone,
			mat: scenemodel.Material{
				Name:      "alchemy_stone",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.41, Z: 0.39, W: 1},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.leather,
			mat: scenemodel.Material{
				Name:      "alchemy_leather",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.11, Z: 0.09, W: 1},
				Roughness: 0.72,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.parchment,
			mat: scenemodel.Material{
				Name:      "alchemy_parchment",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.62, W: 1},
				Roughness: 0.85,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.herb,
			mat: scenemodel.Material{
				Name:      "alchemy_herb",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.34, Z: 0.18, W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.crimson,
			mat: scenemodel.Material{
				Name:      "alchemy_potion_crimson",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.10, Z: 0.16, W: 1},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 1.50, Y: 0.14, Z: 0.22},
			},
		},
		{
			mesh: b.cobalt,
			mat: scenemodel.Material{
				Name:      "alchemy_potion_cobalt",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.36, Z: 0.92, W: 1},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.16, Y: 0.56, Z: 1.65},
			},
		},
		{
			mesh: b.emerald,
			mat: scenemodel.Material{
				Name:      "alchemy_potion_emerald",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.82, Z: 0.34, W: 1},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.18, Y: 1.45, Z: 0.48},
			},
		},
		{
			mesh: b.flame,
			mat: scenemodel.Material{
				Name:      "alchemy_flame",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.16, W: 1},
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: 2.40, Y: 1.15, Z: 0.24},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("alchemystand")
	if err := root.AddChild(node); err != nil {
		return nil, malsReport{}, fmt.Errorf("gen mesh alchemystand: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"alchemystand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "alchemystand",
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

	rep := malsReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: malsCleanVec3(bMin),
		BoundsMax: malsCleanVec3(bMax),
	}
	return built, rep, nil
}

func malsWriteGLB(outPath string, opts malsOptions) (malsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return malsReport{}, errors.New("gen mesh alchemystand: output path is required")
	}
	built, rep, err := malsBuildScene(opts)
	if err != nil {
		return malsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return malsReport{}, fmt.Errorf("gen mesh alchemystand: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return malsReport{}, fmt.Errorf("gen mesh alchemystand: mkdir: %w", err)
	}
	if err := malsWriteFileAtomic(outPath, glbBytes); err != nil {
		return malsReport{}, fmt.Errorf("gen mesh alchemystand: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func malsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshalchemystand-*.tmp")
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
