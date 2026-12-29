package meshfi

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

var MeshfishrackCommand = &clikit.Command{
	Name:    "meshfishrack",
	Summary: "Generate procedural coastal fish drying rack, fishmonger ice market stall, and wooden fishing-rod dock stand GLBs (drying, market, rods)",
	Define:  mfsrkDefine,
}

const (
	mfsrkDefaultStyle = "drying"
	mfsrkDefaultSeed  = int64(1)
	mfsrkMaxCount     = 32
)

type mfsrkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Count  int
	Props  bool
	Seed   int64
}

type mfsrkReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Count     int        `json:"count"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfsrkResult struct {
	clikit.Result
	mfsrkReport
}

func mfsrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		count   int
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mfsrkDefaultStyle, "fish rack `style`: drying (Nordic stockfish A-frame), market (harbor ice stall), or rods (pier rod stand)")
	fs.Float64Var(&width, "width", 0, "overall rack or stall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall rack or stall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default)")
	fs.IntVar(&count, "count", 0, "fish per spar, market display fish per row, or fishing rod `count` (0 uses style default, max 32)")
	fs.BoolVar(&props, "props", true, "include companion props (barrel, salt bucket, brass scale, tackle box, landing net, bait bucket)")
	fs.Int64Var(&seed, "seed", mfsrkDefaultSeed, "deterministic PRNG `seed` for organic placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fishrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fishrack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mfsrkValidStyle(style) {
			return clikit.Usagef("-style must be drying, market, or rods, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || width > 20 {
			return clikit.Usagef("-width must be in [0, 20], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || depth > 20 {
			return clikit.Usagef("-depth must be in [0, 20], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || height > 20 {
			return clikit.Usagef("-height must be in [0, 20], got %v", height)
		}
		if count < 0 || count > mfsrkMaxCount {
			return clikit.Usagef("-count must be in [0, %d], got %d", mfsrkMaxCount, count)
		}

		opts := mfsrkOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Count:  count,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mfsrkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfsrkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfishrack"},
			mfsrkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, count=%d, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Count, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfsrkValidStyle(style string) bool {
	switch style {
	case "drying", "market", "rods":
		return true
	default:
		return false
	}
}

func mfsrkResolveOptions(opts mfsrkOptions) mfsrkOptions {
	if opts.Style == "" {
		opts.Style = mfsrkDefaultStyle
	}
	switch opts.Style {
	case "market":
		if opts.Width <= 0 {
			opts.Width = 2.4
		}
		if opts.Depth <= 0 {
			opts.Depth = 1.2
		}
		if opts.Height <= 0 {
			opts.Height = 2.35
		}
		if opts.Count <= 0 {
			opts.Count = 7
		}
	case "rods":
		if opts.Width <= 0 {
			opts.Width = 1.5
		}
		if opts.Depth <= 0 {
			opts.Depth = 0.72
		}
		if opts.Height <= 0 {
			opts.Height = 1.95
		}
		if opts.Count <= 0 {
			opts.Count = 5
		}
	default: // drying
		if opts.Width <= 0 {
			opts.Width = 3.2
		}
		if opts.Depth <= 0 {
			opts.Depth = 1.5
		}
		if opts.Height <= 0 {
			opts.Height = 2.4
		}
		if opts.Count <= 0 {
			opts.Count = 9
		}
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mfsrkRNG struct {
	state uint64
}

func mfsrkNewRNG(seed int64) *mfsrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfsrkRNG{state: s}
}

func (r *mfsrkRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfsrkRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfsrkRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette & Submesh Buckets
// -----------------------------------------------------------------------------

type mfsrkMatSpec struct {
	color     [3]float32
	roughness float32
	metallic  float32
}

type mfsrkMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfsrkParts struct {
	spruce       *mfsrkMesh
	darkTimber   *mfsrkMesh
	twine        *mfsrkMesh
	fishSilver   *mfsrkMesh
	fishSalmon   *mfsrkMesh
	ice          *mfsrkMesh
	awningStripe *mfsrkMesh
	awningCream  *mfsrkMesh
	brass        *mfsrkMesh
	iron         *mfsrkMesh
}

func mfsrkNewParts() *mfsrkParts {
	return &mfsrkParts{
		spruce:       &mfsrkMesh{},
		darkTimber:   &mfsrkMesh{},
		twine:        &mfsrkMesh{},
		fishSilver:   &mfsrkMesh{},
		fishSalmon:   &mfsrkMesh{},
		ice:          &mfsrkMesh{},
		awningStripe: &mfsrkMesh{},
		awningCream:  &mfsrkMesh{},
		brass:        &mfsrkMesh{},
		iron:         &mfsrkMesh{},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

func mfsrkSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfsrkAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mfsrkScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mfsrkCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfsrkDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mfsrkLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mfsrkNorm(a [3]float64) [3]float64 {
	l := mfsrkLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

// mfsrkBasis returns orthonormal u, v such that u x v = axis (assuming axis is unit length).
func mfsrkBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mfsrkDot(axis, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mfsrkNorm(mfsrkCross(ref, axis))
	v := mfsrkNorm(mfsrkCross(axis, u))
	return u, v
}

func (m *mfsrkMesh) addTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := mfsrkSub(p1, p0)
	e2 := mfsrkSub(p2, p0)
	cr := mfsrkCross(e1, e2)
	nLen := mfsrkLen(cr)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(cr[0] / nLen), Y: float32(cr[1] / nLen), Z: float32(cr[2] / nLen)}
	base := uint32(len(m.positions))
	pts := [3][3]float64{p0, p1, p2}
	uvs := [3][2]float64{uv0, uv1, uv2}
	for i := 0; i < 3; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mfsrkMesh) addQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mfsrkSub(p1, p0)
	e2 := mfsrkSub(p2, p0)
	cr := mfsrkCross(e1, e2)
	nLen := mfsrkLen(cr)
	if nLen < 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(cr[0] / nLen), Y: float32(cr[1] / nLen), Z: float32(cr[2] / nLen)}
	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float64{uv0, uv1, uv2, uv3}
	for i := 0; i < 4; i++ {
		m.positions = append(m.positions, math3d.Vec3{
			X: float32(pts[i][0]),
			Y: float32(pts[i][1]),
			Z: float32(pts[i][2]),
		})
		m.normals = append(m.normals, n)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(uvs[i][0]), Y: float32(uvs[i][1])})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mfsrkMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

func (m *mfsrkMesh) addBoxRot(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	crx, srx := math.Cos(rx), math.Sin(rx)
	cry, sry := math.Cos(ry), math.Sin(ry)
	crz, srz := math.Cos(rz), math.Sin(rz)

	xform := func(lx, ly, lz float64) [3]float64 {
		x1 := lx*crz - ly*srz
		y1 := lx*srz + ly*crz
		z1 := lz

		y2 := y1*crx - z1*srx
		z2 := y1*srx + z1*crx
		x2 := x1

		x3 := x2*cry + z2*sry
		z3 := -x2*sry + z2*cry
		y3 := y2
		return [3]float64{cx + x3, cy + y3, cz + z3}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	m.addQuad(c001, c101, c111, c011, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c100, c000, c010, c110, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	m.addQuad(c101, c100, c110, c111, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c000, c001, c011, c010, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	m.addQuad(c011, c111, c110, c010, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	m.addQuad(c000, c100, c101, c001, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// addCylBetween builds a capped tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (m *mfsrkMesh) addCylBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := mfsrkSub(p1, p0)
	length := mfsrkLen(diff)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := mfsrkScale(diff, 1.0/length)
	u, v := mfsrkBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := mfsrkAdd(mfsrkScale(u, ca), mfsrkScale(v, sa))
		ring0[i] = mfsrkAdd(p0, mfsrkScale(dir, r0))
		ring1[i] = mfsrkAdd(p1, mfsrkScale(dir, r1))
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(ni) / float64(segs)
			m.addTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
	if r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(ni) / float64(segs)
			m.addTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
}

// addLatheY builds a surface of revolution around a vertical Y axis at (cx, cz).
// Each profile entry is [radius, y], ordered from bottom to top.
func (m *mfsrkMesh) addLatheY(cx, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][][3]float64, len(profile))
	for k, pr := range profile {
		r, y := pr[0], pr[1]
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ring[i] = [3]float64{cx + r*math.Cos(ang), y, cz + r*math.Sin(ang)}
		}
		rings[k] = ring
	}
	for k := 0; k < len(profile)-1; k++ {
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			m.addQuad(rings[k][ni], rings[k][i], rings[k+1][i], rings[k+1][ni],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		c := [3]float64{cx, profile[0][1], cz}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c, rings[0][i], rings[0][ni], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
	last := len(profile) - 1
	if capTop && profile[last][0] > 1e-6 {
		c := [3]float64{cx, profile[last][1], cz}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c, rings[last][ni], rings[last][i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		}
	}
}

// addTorus builds a 3D torus centered at center, lying in the plane perpendicular to axis.
func (m *mfsrkMesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 5 {
		return
	}
	ax := mfsrkNorm(axis)
	u, v := mfsrkBasis(ax)

	rings := make([][][3]float64, majorSegs)
	for i := 0; i < majorSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mfsrkAdd(mfsrkScale(u, ct), mfsrkScale(v, st))
		ringCenter := mfsrkAdd(center, mfsrkScale(radDir, majorR))
		ring := make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			offset := mfsrkAdd(mfsrkScale(radDir, minorR*cp), mfsrkScale(ax, minorR*sp))
			ring[j] = mfsrkAdd(ringCenter, offset)
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			m.addQuad(rings[i][j], rings[ni][j], rings[ni][nj], rings[i][nj],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// addFish constructs a sculpted 3D fish oriented from headPos along headToTail (unit dir)
// with dorsal direction dorsalDir. Total length runs from t=0 (snout) to t=1 (tail tip).
func (m *mfsrkMesh) addFish(headPos, headToTail, dorsalDir [3]float64, length, bodyHeight, bodyWidth float64) {
	if length <= 1e-4 {
		return
	}
	fwd := mfsrkNorm(headToTail)
	side := mfsrkNorm(mfsrkCross(dorsalDir, fwd))
	up := mfsrkNorm(mfsrkCross(fwd, side))

	// Spine stations: {t, halfHeightFactor, halfWidthFactor}
	stations := [][3]float64{
		{0.00, 0.08, 0.06},
		{0.07, 0.36, 0.30},
		{0.18, 0.48, 0.44},
		{0.34, 0.50, 0.50},
		{0.52, 0.42, 0.40},
		{0.68, 0.25, 0.22},
		{0.81, 0.11, 0.10},
	}

	const ringSegs = 8
	rings := make([][][3]float64, len(stations))
	for k, st := range stations {
		t, hf, wf := st[0], st[1], st[2]
		center := mfsrkAdd(headPos, mfsrkScale(fwd, t*length))
		ry := hf * bodyHeight
		rx := wf * bodyWidth
		ring := make([][3]float64, ringSegs)
		for i := 0; i < ringSegs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(ringSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Slightly sharper dorsal ridge (+up)
			off := mfsrkAdd(mfsrkScale(side, rx*ca), mfsrkScale(up, ry*sa))
			ring[i] = mfsrkAdd(center, off)
		}
		rings[k] = ring
	}

	// Loft body rings (side x up = fwd, so (ring[k][i], ring[k][ni], ring[k+1][ni], ring[k+1][i]) faces outward).
	for k := 0; k < len(stations)-1; k++ {
		v0 := stations[k][0]
		v1 := stations[k+1][0]
		for i := 0; i < ringSegs; i++ {
			ni := (i + 1) % ringSegs
			u0 := float64(i) / float64(ringSegs)
			u1 := float64(i+1) / float64(ringSegs)
			m.addQuad(rings[k][i], rings[k][ni], rings[k+1][ni], rings[k+1][i],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}

	// Snout cap and peduncle cap.
	snoutCenter := headPos
	for i := 0; i < ringSegs; i++ {
		ni := (i + 1) % ringSegs
		m.addTri(snoutCenter, rings[0][ni], rings[0][i], [2]float64{0.5, 0}, [2]float64{1, 0.1}, [2]float64{0, 0.1})
	}
	pedCenter := mfsrkAdd(headPos, mfsrkScale(fwd, stations[len(stations)-1][0]*length))
	lastRing := rings[len(rings)-1]
	for i := 0; i < ringSegs; i++ {
		ni := (i + 1) % ringSegs
		m.addTri(pedCenter, lastRing[i], lastRing[ni], [2]float64{0.5, 0.8}, [2]float64{1, 0.8}, [2]float64{0, 0.8})
	}

	// Forked V-tail fin with real thickness (upper and lower lobes).
	tailBase := mfsrkAdd(headPos, mfsrkScale(fwd, 0.79*length))
	tailNotch := mfsrkAdd(headPos, mfsrkScale(fwd, 0.90*length))
	lobeUpTip := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 1.00*length)), mfsrkScale(up, 0.50*bodyHeight))
	lobeDnTip := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 1.00*length)), mfsrkScale(up, -0.50*bodyHeight))
	finThick := bodyWidth * 0.08

	addFinBlade := func(a, b, c [3]float64) {
		posOff := mfsrkScale(side, finThick)
		negOff := mfsrkScale(side, -finThick)
		ap, bp, cp := mfsrkAdd(a, posOff), mfsrkAdd(b, posOff), mfsrkAdd(c, posOff)
		an, bn, cn := mfsrkAdd(a, negOff), mfsrkAdd(b, negOff), mfsrkAdd(c, negOff)
		m.addTri(ap, bp, cp, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		m.addTri(an, cn, bn, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		m.addQuad(ap, an, bn, bp, [2]float64{0, 0}, [2]float64{0.1, 0}, [2]float64{0.1, 1}, [2]float64{0, 1})
		m.addQuad(bp, bn, cn, cp, [2]float64{0, 0}, [2]float64{0.1, 0}, [2]float64{0.1, 1}, [2]float64{0, 1})
		m.addQuad(cp, cn, an, ap, [2]float64{0, 0}, [2]float64{0.1, 0}, [2]float64{0.1, 1}, [2]float64{0, 1})
	}
	addFinBlade(tailBase, lobeUpTip, tailNotch)
	addFinBlade(tailBase, tailNotch, lobeDnTip)

	// Dorsal fin along back.
	d0 := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.27*length)), mfsrkScale(up, 0.44*bodyHeight))
	d1 := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.44*length)), mfsrkScale(up, 0.74*bodyHeight))
	d2 := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.58*length)), mfsrkScale(up, 0.34*bodyHeight))
	addFinBlade(d0, d1, d2)

	// Pectoral fins on both flanks.
	for _, sgn := range []float64{-1, 1} {
		pBase := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.24*length)), mfsrkScale(side, sgn*0.42*bodyWidth))
		pTip := mfsrkAdd(
			mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.40*length)), mfsrkScale(side, sgn*0.72*bodyWidth)),
			mfsrkScale(up, -0.22*bodyHeight),
		)
		pRear := mfsrkAdd(mfsrkAdd(headPos, mfsrkScale(fwd, 0.34*length)), mfsrkScale(side, sgn*0.40*bodyWidth))
		m.addCylBetween(pBase, pTip, bodyWidth*0.07, bodyWidth*0.025, 5)
		m.addCylBetween(pRear, pTip, bodyWidth*0.05, bodyWidth*0.02, 5)
	}
}

// -----------------------------------------------------------------------------
// Shared Coastal Props (Barrel, Salt/Bait Bucket, Crate)
// -----------------------------------------------------------------------------

func mfsrkAddBarrel(p *mfsrkParts, cx, y0, cz, radius, height float64) {
	profile := [][2]float64{
		{radius * 0.84, y0},
		{radius * 0.94, y0 + height*0.20},
		{radius * 1.00, y0 + height*0.50},
		{radius * 0.94, y0 + height*0.80},
		{radius * 0.85, y0 + height},
	}
	p.darkTimber.addLatheY(cx, cz, profile, 16, true, true)

	// Recessed top chime rim.
	p.spruce.addTorus([3]float64{cx, y0 + height - 0.015, cz}, [3]float64{0, 1, 0}, radius*0.83, 0.018, 16, 6)

	// Three weathered iron barrel hoops.
	for _, frac := range []float64{0.16, 0.50, 0.84} {
		hoopR := radius * (0.86 + 0.15*math.Sin(frac*math.Pi))
		p.iron.addTorus([3]float64{cx, y0 + height*frac, cz}, [3]float64{0, 1, 0}, hoopR+0.004, 0.012, 16, 6)
	}
}

func mfsrkAddBucket(p *mfsrkParts, cx, y0, cz, rBot, rTop, height float64, withSalt bool) {
	profile := [][2]float64{
		{rBot, y0},
		{rTop, y0 + height},
	}
	p.spruce.addLatheY(cx, cz, profile, 14, true, !withSalt)
	p.spruce.addTorus([3]float64{cx, y0 + height, cz}, [3]float64{0, 1, 0}, rTop, 0.012, 14, 6)

	// Two iron hoops.
	for _, frac := range []float64{0.22, 0.78} {
		r := rBot + (rTop-rBot)*frac
		p.iron.addTorus([3]float64{cx, y0 + height*frac, cz}, [3]float64{0, 1, 0}, r+0.004, 0.009, 14, 6)
	}

	// Curved wire bail handle arching over the bucket.
	const bailSegs = 10
	prev := [3]float64{cx - rTop*1.02, y0 + height*0.95, cz}
	for i := 1; i <= bailSegs; i++ {
		ang := math.Pi * float64(i) / float64(bailSegs)
		cur := [3]float64{
			cx - math.Cos(ang)*rTop*1.02,
			y0 + height*0.95 + math.Sin(ang)*rTop*0.95,
			cz,
		}
		p.iron.addCylBetween(prev, cur, 0.006, 0.006, 6)
		prev = cur
	}
	// Wooden grip sleeve at apex of bail.
	p.darkTimber.addCylBetween(
		[3]float64{cx - 0.045, y0 + height*0.95 + rTop*0.95, cz},
		[3]float64{cx + 0.045, y0 + height*0.95 + rTop*0.95, cz},
		0.014, 0.014, 8,
	)

	// Optional mound of coarse sea salt inside.
	if withSalt {
		saltProfile := [][2]float64{
			{rTop * 0.92, y0 + height*0.86},
			{rTop * 0.65, y0 + height*0.98},
			{rTop * 0.25, y0 + height*1.07},
			{0.005, y0 + height*1.11},
		}
		p.ice.addLatheY(cx, cz, saltProfile, 12, false, false)
	}
}

func mfsrkAddFishCrate(p *mfsrkParts, cx, y0, cz, w, d, h float64, rng *mfsrkRNG) {
	// Corner posts.
	post := 0.032
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p.darkTimber.addBox(cx+sx*(w*0.5-post*0.5), y0+h*0.5, cz+sz*(d*0.5-post*0.5), post, h, post)
		}
	}
	// Floor planks.
	p.darkTimber.addBox(cx, y0+0.015, cz, w-0.02, 0.024, d-0.02)
	// Horizontal side slats (3 tiers).
	for i := 0; i < 3; i++ {
		sy := y0 + 0.055 + float64(i)*(h-0.09)/2.0
		slatH := (h - 0.09) / 3.2
		p.spruce.addBox(cx, sy, cz+d*0.5-0.008, w, slatH, 0.016)
		p.spruce.addBox(cx, sy, cz-d*0.5+0.008, w, slatH, 0.016)
		p.spruce.addBox(cx+w*0.5-0.008, sy, cz, 0.016, slatH, d)
		p.spruce.addBox(cx-w*0.5+0.008, sy, cz, 0.016, slatH, d)
	}
	// Freshly packed fish resting inside crate.
	for i := 0; i < 3; i++ {
		fz := cz + (float64(i)-1.0)*(d*0.24)
		fx := cx - w*0.34 + rng.rangeF(-0.02, 0.02)
		fy := y0 + h*0.64 + float64(i%2)*0.025
		target := p.fishSilver
		if i == 1 {
			target = p.fishSalmon
		}
		target.addFish(
			[3]float64{fx, fy, fz},
			[3]float64{1, 0.06, rng.rangeF(-0.15, 0.15)},
			[3]float64{0, 1, 0},
			w*0.68, 0.085, 0.048,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Nordic Viking Stockfish Drying A-Frame Rack ("drying")
// -----------------------------------------------------------------------------

func mfsrkBuildDrying(p *mfsrkParts, opts mfsrkOptions, rng *mfsrkRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	poleR := math.Max(0.036, math.Min(0.065, h*0.022))
	sparR := poleR * 0.72
	apexY := h * 0.88
	collarY := h * 0.58
	footTieY := h * 0.14

	// Determine A-frame bent X positions (2 outer frames, plus center frame for wide racks).
	bentXs := []float64{-w * 0.44, w * 0.44}
	if w >= 2.6 {
		bentXs = []float64{-w * 0.45, 0, w * 0.45}
	}

	// Half-span at any height along the A-frame legs.
	halfZAt := func(y float64) float64 {
		t := y / apexY
		return (d * 0.5) * (1.0 - t)
	}

	for _, bx := range bentXs {
		// Front and rear pitched spruce A-frame poles crossing near apexY and extending to h.
		frontFoot := [3]float64{bx - poleR*0.45, 0, d * 0.5}
		frontTop := [3]float64{bx - poleR*0.45, h, -d * 0.5 * (h - apexY) / apexY}
		rearFoot := [3]float64{bx + poleR*0.45, 0, -d * 0.5}
		rearTop := [3]float64{bx + poleR*0.45, h, d * 0.5 * (h - apexY) / apexY}

		p.spruce.addCylBetween(frontFoot, frontTop, poleR*1.08, poleR*0.82, 10)
		p.spruce.addCylBetween(rearFoot, rearTop, poleR*1.08, poleR*0.82, 10)

		// Horizontal collar tie-beam across the A-frame.
		cz := halfZAt(collarY) + poleR*1.6
		p.spruce.addCylBetween(
			[3]float64{bx, collarY, -cz},
			[3]float64{bx, collarY, cz},
			sparR, sparR, 8,
		)

		// Lower foot stretcher tie near ground.
		fz := halfZAt(footTieY) + poleR*1.2
		p.darkTimber.addCylBetween(
			[3]float64{bx, footTieY, -fz},
			[3]float64{bx, footTieY, fz},
			sparR*0.88, sparR*0.88, 8,
		)

		// Braided twine lashing wraps at the A-frame apex crossing.
		for k := -1; k <= 1; k++ {
			p.twine.addTorus(
				[3]float64{bx, apexY + float64(k)*0.022, 0},
				[3]float64{0, 1, 0},
				poleR*1.65, 0.014, 12, 6,
			)
		}
		p.twine.addTorus([3]float64{bx, apexY, 0}, [3]float64{1, 0, 0}, poleR*1.55, 0.013, 12, 6)

		// Twine lashings at collar beam joints.
		czJoint := halfZAt(collarY)
		for _, sgn := range []float64{-1, 1} {
			p.twine.addTorus([3]float64{bx, collarY, sgn * czJoint}, [3]float64{0, 1, 0}, poleR*1.25, 0.011, 10, 5)
			p.twine.addTorus([3]float64{bx, collarY, sgn * czJoint}, [3]float64{0, 0, 1}, poleR*1.20, 0.011, 10, 5)
		}
	}

	// Main ridge pole resting in the upper V-crotch of the A-frames.
	ridgeY := apexY + poleR*1.15
	p.spruce.addCylBetween(
		[3]float64{-w*0.5 - 0.16, ridgeY, 0},
		[3]float64{w*0.5 + 0.16, ridgeY, 0},
		sparR*1.10, sparR*1.05, 10,
	)

	// Two lower parallel horizontal hanging cross-spars resting on the collar beams.
	sparZ := halfZAt(collarY) * 0.76
	sparY := collarY + sparR*1.75
	for _, sgn := range []float64{-1, 1} {
		p.spruce.addCylBetween(
			[3]float64{-w*0.5 - 0.12, sparY, sgn * sparZ},
			[3]float64{w*0.5 + 0.12, sparY, sgn * sparZ},
			sparR, sparR, 10,
		)
		// Lash each spar to each A-frame collar beam.
		for _, bx := range bentXs {
			p.twine.addTorus([3]float64{bx, sparY - sparR*0.6, sgn * sparZ}, [3]float64{0, 1, 0}, sparR*1.35, 0.010, 10, 5)
		}
	}

	// Diagonal wind-brace pole along the back plane.
	p.darkTimber.addCylBetween(
		[3]float64{bentXs[0], footTieY, -halfZAt(footTieY)},
		[3]float64{bentXs[len(bentXs)-1], collarY, -halfZAt(collarY)},
		sparR*0.78, sparR*0.78, 8,
	)

	// Hang rows of stylized dried stockfish (cod & cured salmon) tied by tail twine.
	hangFishRow := func(yBar, zBar float64, fishCount int, scaleLen float64) {
		if fishCount <= 0 {
			return
		}
		xStart := -w * 0.40
		xEnd := w * 0.40
		for i := 0; i < fishCount; i++ {
			frac := 0.5
			if fishCount > 1 {
				frac = float64(i) / float64(fishCount-1)
			}
			fx := xStart + frac*(xEnd-xStart) + rng.rangeF(-0.025, 0.025)
			fz := zBar + rng.rangeF(-0.02, 0.02)

			cordLen := rng.rangeF(0.14, 0.24)
			fishLen := scaleLen * rng.rangeF(0.86, 1.14)
			bodyH := fishLen * rng.rangeF(0.24, 0.29)
			bodyW := fishLen * rng.rangeF(0.11, 0.15)

			// Twine loop around spar and vertical cord to fish tail.
			p.twine.addTorus([3]float64{fx, yBar, zBar}, [3]float64{1, 0, 0}, sparR*1.12, 0.007, 8, 5)
			tailY := yBar - cordLen
			p.twine.addCylBetween([3]float64{fx, yBar - sparR, zBar}, [3]float64{fx, tailY, fz}, 0.0045, 0.0045, 5)
			// Twine knot around caudal peduncle.
			p.twine.addTorus([3]float64{fx, tailY - fishLen*0.16, fz}, [3]float64{0, 1, 0}, bodyW*0.42, 0.006, 8, 5)

			// Fish hangs head-down: headPos is below tailY, headToTail points upward (+Y) with gentle sway.
			swayX := rng.rangeF(-0.07, 0.07)
			swayZ := rng.rangeF(-0.07, 0.07)
			headToTail := mfsrkNorm([3]float64{swayX, 1.0, swayZ})
			yaw := rng.rangeF(-0.7, 0.7)
			dorsal := [3]float64{math.Cos(yaw), 0, math.Sin(yaw)}
			headPos := mfsrkSub([3]float64{fx, tailY, fz}, mfsrkScale(headToTail, fishLen*0.92))

			target := p.fishSilver
			if (i+int(opts.Seed))%4 == 0 {
				target = p.fishSalmon
			}
			target.addFish(headPos, headToTail, dorsal, fishLen, bodyH, bodyW)
		}
	}

	fishBaseLen := math.Max(0.32, math.Min(0.56, h*0.21))
	// Upper ridge row + front and rear lower spar rows.
	hangFishRow(ridgeY, 0, opts.Count, fishBaseLen*1.04)
	lowerCount := opts.Count
	if lowerCount > 2 {
		lowerCount--
	}
	hangFishRow(sparY, sparZ, lowerCount, fishBaseLen*0.92)
	hangFishRow(sparY, -sparZ, lowerCount, fishBaseLen*0.90)

	// Companion ground props under the rack: fish barrel, salt bucket, and wooden crate.
	if opts.Props {
		barrelR := math.Min(0.24, d*0.18)
		barrelH := math.Min(0.68, h*0.30)
		mfsrkAddBarrel(p, -w*0.24, 0, 0.08, barrelR, barrelH)

		bucketH := math.Min(0.34, h*0.16)
		mfsrkAddBucket(p, -w*0.24+barrelR+0.24, 0, 0.22, 0.13, 0.17, bucketH, true)

		crateW := math.Min(0.62, w*0.22)
		crateD := math.Min(0.42, d*0.30)
		crateH := math.Min(0.28, h*0.13)
		mfsrkAddFishCrate(p, w*0.22, 0, 0.04, crateW, crateD, crateH, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Harbor Fishmonger Ice Market Stall ("market")
// -----------------------------------------------------------------------------

func mfsrkBuildMarket(p *mfsrkParts, opts mfsrkOptions, rng *mfsrkRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	postW := 0.075
	frontH := h
	rearH := h * 0.86
	counterFrontY := 0.82
	counterRearY := 1.02
	troughSlope := math.Atan2(counterRearY-counterFrontY, d*0.86)

	// Four corner structural posts.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - postW*0.5)
		p.darkTimber.addBox(px, frontH*0.5, d*0.5-postW*0.5, postW, frontH, postW)
		p.darkTimber.addBox(px, rearH*0.5, -d*0.5+postW*0.5, postW, rearH, postW)
		// Side top rafters connecting front and rear posts.
		p.darkTimber.addCylBetween(
			[3]float64{px, frontH - 0.03, d*0.5 + 0.16},
			[3]float64{px, rearH - 0.03, -d*0.5 - 0.14},
			0.036, 0.036, 8,
		)
	}

	// Front and rear overhead header beams.
	p.darkTimber.addBox(0, frontH-0.04, d*0.5-postW*0.5, w+0.12, 0.07, 0.065)
	p.darkTimber.addBox(0, rearH-0.04, -d*0.5+postW*0.5, w+0.12, 0.07, 0.065)

	// Lower storage shelf and slatted counter cabinet apron.
	shelfY := 0.24
	p.darkTimber.addBox(0, shelfY, 0, w-postW*2, 0.035, d-postW*2)
	// Front vertical fascia planks.
	plankCount := int(math.Max(6, math.Round(w/0.18)))
	plankW := (w - postW*2) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -w*0.5 + postW + (float64(i)+0.5)*plankW
		p.spruce.addBox(px, (counterFrontY+0.04)*0.5, d*0.5-0.02, plankW*0.92, counterFrontY-0.04, 0.028)
	}
	// Side and back counter skirts.
	p.spruce.addBox(-w*0.5+0.02, counterFrontY*0.5, 0, 0.028, counterFrontY, d-postW*2)
	p.spruce.addBox(w*0.5-0.02, counterFrontY*0.5, 0, 0.028, counterFrontY, d-postW*2)
	p.spruce.addBox(0, counterRearY*0.48, -d*0.5+0.02, w-postW*2, counterRearY*0.92, 0.028)

	// Angled wooden display trough (sloped down toward customer at +Z).
	troughMidY := (counterFrontY + counterRearY) * 0.5
	troughW := w - postW*1.6
	troughLen := math.Hypot(d*0.90, counterRearY-counterFrontY)
	// Trough floor.
	p.darkTimber.addBoxRot(0, troughMidY-0.025, 0, troughW, 0.04, troughLen, troughSlope, 0, 0)
	// Raised trough rim walls (front lip, rear lip, left & right cheeks).
	rimH := 0.13
	p.spruce.addBoxRot(0, counterFrontY+rimH*0.35, d*0.44, troughW+0.04, rimH, 0.036, troughSlope, 0, 0)
	p.spruce.addBoxRot(0, counterRearY+rimH*0.35, -d*0.44, troughW+0.04, rimH, 0.036, troughSlope, 0, 0)
	p.spruce.addBoxRot(-troughW*0.5, troughMidY+rimH*0.35, 0, 0.036, rimH, troughLen, troughSlope, 0, 0)
	p.spruce.addBoxRot(troughW*0.5, troughMidY+rimH*0.35, 0, 0.036, rimH, troughLen, troughSlope, 0, 0)

	// Glistening crushed ice bed filling the trough.
	iceW := troughW - 0.07
	iceLen := troughLen - 0.08
	p.ice.addBoxRot(0, troughMidY+0.022, 0, iceW, 0.075, iceLen, troughSlope, 0, 0)

	// Helper: surface Y on the sloped ice bed at a given Z.
	iceSurfaceY := func(z float64) float64 {
		// z = +d*0.44 -> counterFrontY + 0.06, z = -d*0.44 -> counterRearY + 0.06
		t := (d*0.44 - z) / (d * 0.88)
		return counterFrontY + 0.06 + t*(counterRearY-counterFrontY)
	}

	// Faceted crushed ice chunks scattered across the bed.
	chunkCount := int(math.Max(24, w*16))
	for i := 0; i < chunkCount; i++ {
		cx := rng.rangeF(-iceW*0.46, iceW*0.46)
		cz := rng.rangeF(-d*0.38, d*0.38)
		cy := iceSurfaceY(cz) + rng.rangeF(-0.005, 0.015)
		s := rng.rangeF(0.035, 0.078)
		p.ice.addBoxRot(cx, cy, cz, s*1.2, s*0.55, s,
			rng.rangeF(-0.4, 0.4), rng.rangeF(0, math.Pi), rng.rangeF(-0.4, 0.4))
	}

	// Arranged rows of silver cod and salmon fish nestled on the ice bed.
	rows := 2
	if d >= 1.4 {
		rows = 3
	}
	fishLen := math.Max(0.24, math.Min(0.42, (d*0.78)/float64(rows)*0.88))
	cols := opts.Count
	for r := 0; r < rows; r++ {
		rz := -d*0.26 + float64(r)*(d*0.52)/math.Max(1, float64(rows-1))
		if rows == 1 {
			rz = 0
		}
		for c := 0; c < cols; c++ {
			frac := 0.5
			if cols > 1 {
				frac = float64(c) / float64(cols-1)
			}
			fx := -iceW*0.42 + frac*(iceW*0.84) + rng.rangeF(-0.015, 0.015)
			fz := rz + rng.rangeF(-0.018, 0.018)
			fy := iceSurfaceY(fz) + 0.022

			// Fish lie along the sloped ice bed pointing toward the front customer (+Z, slightly downward).
			yaw := rng.rangeF(-0.18, 0.18)
			fwd := mfsrkNorm([3]float64{math.Sin(yaw), -math.Sin(troughSlope), math.Cos(yaw) * math.Cos(troughSlope)})
			dorsal := mfsrkNorm([3]float64{math.Cos(yaw), 0.35, -math.Sin(yaw)})
			headPos := mfsrkSub([3]float64{fx, fy, fz}, mfsrkScale(fwd, fishLen*0.45))

			target := p.fishSilver
			if (r+c)%2 == 1 {
				target = p.fishSalmon
			}
			fl := fishLen * rng.rangeF(0.90, 1.10)
			target.addFish(headPos, fwd, dorsal, fl, fl*0.27, fl*0.14)
		}
	}

	// Overhead striped canvas sun awning with sloped panels and front scalloped valance.
	awningPitch := math.Atan2(frontH-rearH, d)
	awningSpanZ := math.Hypot(d+0.34, frontH-rearH)
	awningMidY := (frontH+rearH)*0.5 + 0.03
	awningW := w + 0.24
	stripes := int(math.Max(5, math.Round(awningW/0.24)))
	if stripes%2 == 0 {
		stripes++
	}
	stripeW := awningW / float64(stripes)

	for i := 0; i < stripes; i++ {
		sx := -awningW*0.5 + (float64(i)+0.5)*stripeW
		target := p.awningStripe
		if i%2 == 1 {
			target = p.awningCream
		}
		// Main sloped awning panel.
		target.addBoxRot(sx, awningMidY, 0.01, stripeW*0.995, 0.022, awningSpanZ, -awningPitch, 0, 0)
		// Front hanging valance flap.
		valanceH := 0.16
		target.addBox(sx, frontH+0.01-valanceH*0.5, d*0.5+0.17, stripeW*0.995, valanceH, 0.018)
		// Back hanging eave trim.
		target.addBox(sx, rearH-0.02-0.06, -d*0.5-0.14, stripeW*0.995, 0.10, 0.016)
	}

	// Companion props: hanging brass scale, side chopping board, lower-shelf crate & bucket.
	if opts.Props {
		// Hanging brass scale suspended from front header beam.
		scaleX := w * 0.26
		scaleZ := d*0.5 + 0.02
		hookY := frontH - 0.08
		dialY := hookY - 0.22

		// Top suspension ring and vertical rod.
		p.brass.addTorus([3]float64{scaleX, hookY - 0.02, scaleZ}, [3]float64{0, 0, 1}, 0.026, 0.007, 10, 5)
		p.brass.addCylBetween([3]float64{scaleX, hookY - 0.04, scaleZ}, [3]float64{scaleX, dialY + 0.075, scaleZ}, 0.008, 0.008, 6)
		// Circular brass dial housing.
		p.brass.addCylBetween([3]float64{scaleX, dialY, scaleZ - 0.022}, [3]float64{scaleX, dialY, scaleZ + 0.022}, 0.082, 0.082, 14)
		p.awningCream.addCylBetween([3]float64{scaleX, dialY, scaleZ + 0.021}, [3]float64{scaleX, dialY, scaleZ + 0.026}, 0.068, 0.068, 14)
		// Dial pointer needle.
		p.iron.addBoxRot(scaleX+0.018, dialY+0.015, scaleZ+0.029, 0.055, 0.007, 0.005, 0, 0, 0.65)

		// Twin angled suspension chains down to concave brass weighing pan.
		panY := dialY - 0.36
		panR := 0.145
		p.brass.addCylBetween([3]float64{scaleX, dialY - 0.08, scaleZ}, [3]float64{scaleX, dialY - 0.14, scaleZ}, 0.007, 0.007, 6)
		for _, sx := range []float64{-1, 1} {
			p.brass.addCylBetween(
				[3]float64{scaleX, dialY - 0.14, scaleZ},
				[3]float64{scaleX + sx*panR*0.92, panY + 0.02, scaleZ},
				0.005, 0.005, 5,
			)
		}
		panProfile := [][2]float64{
			{0.01, panY - 0.032},
			{panR * 0.55, panY - 0.024},
			{panR * 0.92, panY},
			{panR, panY + 0.024},
		}
		p.brass.addLatheY(scaleX, scaleZ, panProfile, 14, false, false)
		p.brass.addTorus([3]float64{scaleX, panY + 0.024, scaleZ}, [3]float64{0, 1, 0}, panR, 0.007, 14, 5)

		// Lower-shelf fish crate and wooden ice bucket.
		mfsrkAddFishCrate(p, -w*0.20, shelfY+0.018, 0.0, math.Min(0.56, w*0.28), math.Min(0.40, d*0.42), 0.25, rng)
		mfsrkAddBucket(p, w*0.24, shelfY+0.018, 0.04, 0.12, 0.155, 0.30, true)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Lakeside Pier Wooden Fishing-Rod & Tackle Storage Stand ("rods")
// -----------------------------------------------------------------------------

func mfsrkBuildRods(p *mfsrkParts, opts mfsrkOptions, rng *mfsrkRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	// Reserve right ~28% for tackle side shelf if props enabled and stand is wide enough.
	rackW := w
	hasCubby := opts.Props && w >= 1.2
	if hasCubby {
		rackW = w * 0.72
	}
	rackLeft := -w * 0.5
	rackRight := rackLeft + rackW
	rackMidX := (rackLeft + rackRight) * 0.5

	// Grounded pier base skids (y=0) and planked deck.
	skidH := 0.055
	deckH := 0.038
	for _, sx := range []float64{-0.44, 0.44} {
		p.darkTimber.addBox(sx*w, skidH*0.5, 0, 0.08, skidH, d)
	}
	p.spruce.addBox(0, skidH+deckH*0.5, 0, w, deckH, d*0.94)
	deckTopY := skidH + deckH

	// Upright side trestle frames (slightly A-tapered for pier stability).
	frameH := math.Min(1.06, h*0.56)
	postW := 0.058
	frameXs := []float64{rackLeft + 0.08, rackRight - 0.08}
	for _, fx := range frameXs {
		// Front and rear slightly angled legs meeting at a cap rail.
		p.darkTimber.addCylBetween([3]float64{fx, deckTopY, d * 0.36}, [3]float64{fx, deckTopY + frameH, d * 0.14}, 0.032, 0.028, 8)
		p.darkTimber.addCylBetween([3]float64{fx, deckTopY, -d * 0.36}, [3]float64{fx, deckTopY + frameH, -d * 0.14}, 0.032, 0.028, 8)
		// Top side cap rail.
		p.spruce.addBox(fx, deckTopY+frameH+0.02, 0, postW, 0.044, d*0.42)
		// Mid side stretcher.
		p.spruce.addBox(fx, deckTopY+frameH*0.45, 0, 0.036, 0.05, d*0.56)
	}

	// Lower rod butt-rest bar with carved circular butt cups.
	buttBarY := deckTopY + 0.06
	buttBarZ := d * 0.16
	p.spruce.addBox(rackMidX, buttBarY, buttBarZ, rackW-0.12, 0.045, 0.11)

	// Upper notched rod-holder rail with divider pegs.
	upperBarY := deckTopY + frameH - 0.04
	upperBarZ := -d * 0.12
	p.spruce.addBox(rackMidX, upperBarY, upperBarZ, rackW-0.10, 0.055, 0.095)
	// Rear brace rail.
	p.darkTimber.addBox(rackMidX, deckTopY+frameH*0.45, -d*0.24, rackW-0.14, 0.06, 0.032)

	// Populate angled fishing rods with reels, line guides, and fishing line.
	rodCount := opts.Count
	usableW := rackW - 0.28
	for i := 0; i < rodCount; i++ {
		frac := 0.5
		if rodCount > 1 {
			frac = float64(i) / float64(rodCount-1)
		}
		rx := (rackLeft + 0.14) + frac*usableW

		// Wooden butt cup collar on lower rail.
		p.darkTimber.addTorus([3]float64{rx, buttBarY + 0.026, buttBarZ}, [3]float64{0, 1, 0}, 0.026, 0.007, 10, 5)
		// Divider peg on upper notched rail.
		if i < rodCount-1 {
			pegX := rx + usableW/float64(rodCount-1)*0.5
			p.spruce.addCylBetween([3]float64{pegX, upperBarY, upperBarZ + 0.03}, [3]float64{pegX, upperBarY, upperBarZ + 0.10}, 0.009, 0.008, 6)
		}

		// Rod geometry leaning backward from butt cup through upper notch up to ~height.
		buttPos := [3]float64{rx, buttBarY + 0.02, buttBarZ}
		notchPos := [3]float64{rx + rng.rangeF(-0.008, 0.008), upperBarY, upperBarZ + 0.05}
		rodDir := mfsrkNorm(mfsrkSub(notchPos, buttPos))
		rodLen := (h - buttPos[1]) * rng.rangeF(0.92, 1.03)
		tipPos := mfsrkAdd(buttPos, mfsrkScale(rodDir, rodLen))

		// Cork/spruce grip handle.
		gripEnd := mfsrkAdd(buttPos, mfsrkScale(rodDir, 0.24))
		p.spruce.addCylBetween(buttPos, gripEnd, 0.018, 0.017, 8)
		// Brass butt cap & reel seat.
		seatStart := mfsrkAdd(buttPos, mfsrkScale(rodDir, 0.24))
		seatEnd := mfsrkAdd(buttPos, mfsrkScale(rodDir, 0.34))
		p.brass.addCylBetween(seatStart, seatEnd, 0.019, 0.019, 8)

		// Tapered rod blank (dark bamboo/wood) from reel seat to flexible tip.
		midPos := mfsrkAdd(buttPos, mfsrkScale(rodDir, rodLen*0.62))
		p.darkTimber.addCylBetween(seatEnd, midPos, 0.012, 0.0075, 8)
		p.darkTimber.addCylBetween(midPos, tipPos, 0.0075, 0.0032, 6)

		// Brass spinning/fly reel mounted forward of the reel seat.
		reelBase := mfsrkAdd(buttPos, mfsrkScale(rodDir, 0.29))
		reelCenter := mfsrkAdd(reelBase, [3]float64{0, -0.02, 0.062})
		p.brass.addCylBetween(reelBase, reelCenter, 0.008, 0.008, 6)
		// Spool cylinder oriented sideways (+X).
		p.brass.addCylBetween(
			mfsrkAdd(reelCenter, [3]float64{-0.026, 0, 0}),
			mfsrkAdd(reelCenter, [3]float64{0.026, 0, 0}),
			0.032, 0.032, 10,
		)
		// Wound fishing line on spool.
		p.twine.addCylBetween(
			mfsrkAdd(reelCenter, [3]float64{-0.018, 0, 0}),
			mfsrkAdd(reelCenter, [3]float64{0.018, 0, 0}),
			0.027, 0.027, 10,
		)
		// Side crank arm and handle knob.
		crankEnd := mfsrkAdd(reelCenter, [3]float64{0.044, 0.032, 0.01})
		p.iron.addCylBetween(mfsrkAdd(reelCenter, [3]float64{0.028, 0, 0}), crankEnd, 0.004, 0.004, 5)
		p.darkTimber.addCylBetween(crankEnd, mfsrkAdd(crankEnd, [3]float64{0.018, 0, 0}), 0.009, 0.009, 6)

		// Line guide rings along the rod shaft.
		for _, gf := range []float64{0.34, 0.52, 0.70, 0.86, 0.99} {
			gp := mfsrkAdd(buttPos, mfsrkScale(rodDir, rodLen*gf))
			gOff := mfsrkAdd(gp, [3]float64{0, 0, 0.014})
			p.brass.addTorus(gOff, rodDir, 0.009*(1.1-gf*0.4), 0.0022, 8, 4)
		}

		// Taught fishing line descending from rod tip to hook keeper near reel.
		keeperPos := mfsrkAdd(buttPos, mfsrkScale(rodDir, 0.42))
		p.twine.addCylBetween(
			mfsrkAdd(tipPos, [3]float64{0, 0, 0.012}),
			mfsrkAdd(keeperPos, [3]float64{0, 0, 0.018}),
			0.0018, 0.0018, 4,
		)
	}

	// Companion props: side tackle shelf + tackle box, leaning landing net, bait bucket, coiled rope.
	if opts.Props {
		// Side tackle shelf on the right end (or on the deck if narrow).
		boxX := rackRight + (w*0.5-rackRight)*0.5
		boxY := deckTopY
		if hasCubby {
			shelfH := frameH * 0.48
			cubbyW := w - rackW
			p.darkTimber.addBox(w*0.5-0.04, deckTopY+shelfH*0.5, d*0.26, 0.048, shelfH, 0.048)
			p.darkTimber.addBox(w*0.5-0.04, deckTopY+shelfH*0.5, -d*0.26, 0.048, shelfH, 0.048)
			p.spruce.addBox(rackRight+cubbyW*0.5-0.02, deckTopY+shelfH, 0, cubbyW, 0.036, d*0.72)
			boxY = deckTopY + shelfH + 0.018
		} else {
			boxX = rackMidX + rackW*0.25
		}

		// Two-tone wooden/painted tackle box with brass clasps & carry handle.
		tbW, tbD, tbH := math.Min(0.34, w*0.24), math.Min(0.22, d*0.34), 0.16
		p.awningStripe.addBox(boxX, boxY+tbH*0.35, 0, tbW, tbH*0.70, tbD)
		p.spruce.addBox(boxX, boxY+tbH*0.84, 0, tbW+0.01, tbH*0.28, tbD+0.01)
		// Twin brass clasps on front.
		for _, sx := range []float64{-0.28, 0.28} {
			p.brass.addBox(boxX+sx*tbW, boxY+tbH*0.70, tbD*0.5+0.008, 0.028, 0.036, 0.012)
		}
		// Arch carry handle on top.
		p.brass.addCylBetween([3]float64{boxX - 0.06, boxY + tbH, 0}, [3]float64{boxX - 0.06, boxY + tbH + 0.045, 0}, 0.007, 0.007, 6)
		p.brass.addCylBetween([3]float64{boxX + 0.06, boxY + tbH, 0}, [3]float64{boxX + 0.06, boxY + tbH + 0.045, 0}, 0.007, 0.007, 6)
		p.darkTimber.addCylBetween([3]float64{boxX - 0.065, boxY + tbH + 0.045, 0}, [3]float64{boxX + 0.065, boxY + tbH + 0.045, 0}, 0.011, 0.011, 8)

		// Bait bucket sitting on the right side of the deck (below the tackle shelf if cubby exists).
		bucketX := w*0.5 - 0.19
		if !hasCubby {
			bucketX = w*0.5 + 0.20
		}
		mfsrkAddBucket(p, bucketX, deckTopY, 0.05, 0.11, 0.145, 0.26, false)

		// Landing net leaning against the left side trestle frame.
		netFoot := [3]float64{rackLeft - 0.16, 0, d * 0.18}
		netTop := [3]float64{rackLeft + 0.03, deckTopY + frameH*1.12, -d * 0.04}
		netAxis := mfsrkNorm(mfsrkSub(netTop, netFoot))
		hoopCenter := mfsrkAdd(netTop, mfsrkScale(netAxis, 0.22))
		// Wooden handle shaft.
		p.spruce.addCylBetween(netFoot, netTop, 0.016, 0.014, 8)
		// Bent-wood hoop frame.
		hoopNormal := mfsrkNorm([3]float64{-0.25, 0.15, 0.95})
		hoopR := 0.21
		p.darkTimber.addTorus(hoopCenter, hoopNormal, hoopR, 0.012, 16, 6)
		// Braided twine net cone sagging behind hoop.
		u, v := mfsrkBasis(hoopNormal)
		bagTip := mfsrkAdd(hoopCenter, mfsrkScale(hoopNormal, -0.34))
		const netStrands = 10
		for i := 0; i < netStrands; i++ {
			ang := 2 * math.Pi * float64(i) / float64(netStrands)
			rimPt := mfsrkAdd(hoopCenter, mfsrkScale(mfsrkAdd(mfsrkScale(u, math.Cos(ang)), mfsrkScale(v, math.Sin(ang))), hoopR*0.96))
			midPt := mfsrkAdd(mfsrkScale(mfsrkAdd(rimPt, bagTip), 0.5), mfsrkScale(hoopNormal, -0.05))
			p.twine.addCylBetween(rimPt, midPt, 0.004, 0.0035, 4)
			p.twine.addCylBetween(midPt, bagTip, 0.0035, 0.003, 4)
		}
		// Concentric twine ring midway down the net bag.
		p.twine.addTorus(mfsrkAdd(hoopCenter, mfsrkScale(hoopNormal, -0.17)), hoopNormal, hoopR*0.58, 0.0045, 12, 4)

		// Coiled dock rope hanging on a peg on the left side post.
		pegY := deckTopY + frameH*0.72
		p.darkTimber.addCylBetween([3]float64{rackLeft + 0.05, pegY, 0}, [3]float64{rackLeft - 0.05, pegY, 0}, 0.012, 0.011, 6)
		for k := 0; k < 3; k++ {
			p.twine.addTorus([3]float64{rackLeft - 0.02 - float64(k)*0.014, pegY - 0.11, 0}, [3]float64{1, 0, 0}, 0.11, 0.012, 14, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mfsrkBuild(opts mfsrkOptions) (*scenemodel.Built, mfsrkReport, error) {
	opts = mfsrkResolveOptions(opts)
	rng := mfsrkNewRNG(opts.Seed)
	p := mfsrkNewParts()

	switch opts.Style {
	case "market":
		mfsrkBuildMarket(p, opts, rng)
	case "rods":
		mfsrkBuildRods(p, opts, rng)
	default:
		mfsrkBuildDrying(p, opts, rng)
	}

	type entry struct {
		name string
		spec mfsrkMatSpec
		sub  *mfsrkMesh
	}
	entries := []entry{
		{"spruce_timber", mfsrkMatSpec{color: [3]float32{0.66, 0.58, 0.47}, roughness: 0.78, metallic: 0.0}, p.spruce},
		{"dark_timber", mfsrkMatSpec{color: [3]float32{0.37, 0.27, 0.19}, roughness: 0.82, metallic: 0.0}, p.darkTimber},
		{"braided_twine", mfsrkMatSpec{color: [3]float32{0.78, 0.69, 0.52}, roughness: 0.90, metallic: 0.0}, p.twine},
		{"fish_silver", mfsrkMatSpec{color: [3]float32{0.47, 0.56, 0.64}, roughness: 0.36, metallic: 0.28}, p.fishSilver},
		{"fish_salmon", mfsrkMatSpec{color: [3]float32{0.82, 0.45, 0.35}, roughness: 0.34, metallic: 0.15}, p.fishSalmon},
		{"crushed_ice", mfsrkMatSpec{color: [3]float32{0.84, 0.94, 0.98}, roughness: 0.12, metallic: 0.04}, p.ice},
		{"awning_stripe", mfsrkMatSpec{color: [3]float32{0.12, 0.31, 0.45}, roughness: 0.86, metallic: 0.0}, p.awningStripe},
		{"awning_cream", mfsrkMatSpec{color: [3]float32{0.93, 0.90, 0.82}, roughness: 0.88, metallic: 0.0}, p.awningCream},
		{"brass_hardware", mfsrkMatSpec{color: [3]float32{0.81, 0.64, 0.27}, roughness: 0.26, metallic: 0.88}, p.brass},
		{"weathered_iron", mfsrkMatSpec{color: [3]float32{0.21, 0.23, 0.25}, roughness: 0.58, metallic: 0.76}, p.iron},
	}

	// Ground cleanly at y = 0.
	minY := math.Inf(1)
	for _, e := range entries {
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	if math.Abs(minY) > 1e-6 {
		yOff := float32(minY)
		for _, e := range entries {
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= yOff
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        e.name,
			DoubleSided: e.name == "brass_hardware", // seen from both sides
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fishrack")
	if err := root.AddChild(node); err != nil {
		return nil, mfsrkReport{}, fmt.Errorf("gen mesh fishrack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fishrack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fishrack",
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

	rep := mfsrkReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Count:     opts.Count,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfsrkCleanVec3(bMin),
		BoundsMax: mfsrkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfsrkCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mfsrkWriteGLB(outPath string, opts mfsrkOptions) (mfsrkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfsrkReport{}, errors.New("gen mesh fishrack: output path is required")
	}

	built, rep, err := mfsrkBuild(opts)
	if err != nil {
		return mfsrkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfsrkReport{}, fmt.Errorf("gen mesh fishrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfsrkReport{}, fmt.Errorf("gen mesh fishrack: mkdir: %w", err)
	}
	if err := mfsrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfsrkReport{}, fmt.Errorf("gen mesh fishrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfsrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfishrack-*.tmp")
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
