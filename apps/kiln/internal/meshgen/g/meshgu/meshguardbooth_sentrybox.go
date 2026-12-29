package meshgu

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

// msnbCommand builds the royal, boom-checkpoint and bartizan styles of kiln gen mesh guardbooth, the models kiln gen mesh sentrybox made before it was merged into guardbooth.
var msnbCommand = &clikit.Command{
	Name:   "meshguardbooth",
	Define: msnbDefine,
}

const (
	msnbDefaultStyle = "royal"
	msnbDefaultSeed  = int64(1)
	msnbMinDim       = 0.4
	msnbMaxDim       = 20.0
)

type msnbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Detail bool
	Seed   int64
}

type msnbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Detail    bool       `json:"detail"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msnbResult struct {
	clikit.Result
	msnbReport
}

func msnbDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "military":
		return 1.40, 1.35, 2.60
	case "stone":
		return 1.60, 1.60, 3.40
	default: // royal
		return 1.25, 1.15, 2.85
	}
}

func msnbValidStyle(style string) bool {
	switch style {
	case "royal", "military", "stone":
		return true
	default:
		return false
	}
}

func msnbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		detail  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msnbDefaultStyle, "sentry box `style`: royal, military, or stone")
	fs.Float64Var(&width, "width", 0, "footprint `width` in metres (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "footprint `depth` in metres (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in metres (0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "illuminate lantern, warning beacon, or iron wall torch")
	fs.BoolVar(&detail, "detail", true, "include architectural ornaments and accessories (crest, barrier post, corbel brackets)")
	fs.Int64Var(&seed, "seed", msnbDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh guardbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh guardbooth needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !msnbValidStyle(style) {
			return clikit.Usagef("-style must be royal, military, or stone, got %q", style)
		}

		for _, dim := range []struct {
			name string
			val  float64
		}{
			{"-width", width},
			{"-depth", depth},
			{"-height", height},
		} {
			if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) {
				return clikit.Usagef("%s must be finite, got %v", dim.name, dim.val)
			}
			if dim.val != 0 && (dim.val < msnbMinDim || dim.val > msnbMaxDim) {
				return clikit.Usagef("%s must be 0 or in [%v, %v], got %v", dim.name, msnbMinDim, msnbMaxDim, dim.val)
			}
		}

		opts := msnbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Detail: detail,
			Seed:   seed,
		}

		rep, err := msnbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msnbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshguardbooth"},
			msnbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, detail=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Detail,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type msnbRNG struct {
	state uint64
}

func msnbNewRNG(seed int64) *msnbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msnbRNG{state: s}
}

func (r *msnbRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msnbRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msnbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Materials & Submesh Accumulator
// -----------------------------------------------------------------------------

type msnbMatSpec struct {
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type msnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msnbEntry struct {
	name string
	spec msnbMatSpec
	sub  *msnbSubmesh
}

type msnbBuilder struct {
	entries map[string]*msnbEntry
	order   []string
}

func msnbNewBuilder() *msnbBuilder {
	return &msnbBuilder{
		entries: make(map[string]*msnbEntry),
	}
}

func (b *msnbBuilder) mat(name string, spec msnbMatSpec) *msnbSubmesh {
	if e, ok := b.entries[name]; ok {
		return e.sub
	}
	sub := &msnbSubmesh{}
	b.entries[name] = &msnbEntry{
		name: name,
		spec: spec,
		sub:  sub,
	}
	b.order = append(b.order, name)
	return sub
}

func msnbNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-9 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func msnbSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msnbAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msnbScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func msnbCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msnbDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func msnbV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func msnbV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func (s *msnbSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n = msnbNormalize(n)
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *msnbSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	n = msnbNormalize(n)
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *msnbSubmesh) addQuadSmooth(p0, p1, p2, p3, n0, n1, n2, n3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, msnbNormalize(n0), msnbNormalize(n1), msnbNormalize(n2), msnbNormalize(n3))
	s.uvs = append(s.uvs, uv0, uv1, uv2, uv3)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func msnbRotateEuler(v math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return msnbV3(x, y, z)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (s *msnbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addRotatedBox appends a box centered at (cx, cy, cz) rotated by Euler angles (rx, ry, rz) in radians.
func (s *msnbSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := msnbV3(cx, cy, cz)

	xf := func(lx, ly, lz float64) math3d.Vec3 {
		return msnbAdd(center, msnbRotateEuler(msnbV3(lx, ly, lz), rx, ry, rz))
	}
	nf := func(nx, ny, nz float64) math3d.Vec3 {
		return msnbNormalize(msnbRotateEuler(msnbV3(nx, ny, nz), rx, ry, rz))
	}

	// +Z front
	s.addQuad(
		xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz),
		nf(0, 0, 1),
		msnbV2(0, 0), msnbV2(sx, 0), msnbV2(sx, sy), msnbV2(0, sy),
	)
	// -Z back
	s.addQuad(
		xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz),
		nf(0, 0, -1),
		msnbV2(0, 0), msnbV2(sx, 0), msnbV2(sx, sy), msnbV2(0, sy),
	)
	// +X right
	s.addQuad(
		xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz),
		nf(1, 0, 0),
		msnbV2(0, 0), msnbV2(sz, 0), msnbV2(sz, sy), msnbV2(0, sy),
	)
	// -X left
	s.addQuad(
		xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz),
		nf(-1, 0, 0),
		msnbV2(0, 0), msnbV2(sz, 0), msnbV2(sz, sy), msnbV2(0, sy),
	)
	// +Y top
	s.addQuad(
		xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz),
		nf(0, 1, 0),
		msnbV2(0, 0), msnbV2(sx, 0), msnbV2(sx, sz), msnbV2(0, sz),
	)
	// -Y bottom
	s.addQuad(
		xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz),
		nf(0, -1, 0),
		msnbV2(0, 0), msnbV2(sx, 0), msnbV2(sx, sz), msnbV2(0, sz),
	)
}

// addCylinder appends a vertical cylinder, frustum, or cone from y0 to y0+height.
func (s *msnbSubmesh) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 0 || segs < 3 || (rBot <= 0 && rTop <= 0) {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height
	nScale := 1.0 / math.Sqrt(1.0+slopeY*slopeY)
	ny := slopeY * nScale

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		pb0 := msnbV3(cx+rBot*c0, y0, cz+rBot*s0)
		pb1 := msnbV3(cx+rBot*c1, y0, cz+rBot*s1)
		pt0 := msnbV3(cx+rTop*c0, y1, cz+rTop*s0)
		pt1 := msnbV3(cx+rTop*c1, y1, cz+rTop*s1)

		n0 := msnbV3(c0*nScale, ny, s0*nScale)
		n1 := msnbV3(c1*nScale, ny, s1*nScale)

		// Outward winding: looking from outside (+r), a0 -> a1 moves clockwise around +Y in right-handed XZ (x=cos, z=sin).
		// Cross(pb0-pb1, pt1-pb1) points outward.
		if rTop <= 1e-6 {
			nMid := msnbNormalize(msnbAdd(n0, n1))
			s.addTri(pb1, pb0, pt0, nMid, msnbV2(u1, 0), msnbV2(u0, 0), msnbV2(0.5*(u0+u1), height))
		} else if rBot <= 1e-6 {
			nMid := msnbNormalize(msnbAdd(n0, n1))
			s.addTri(pt0, pt1, pb0, nMid, msnbV2(u0, height), msnbV2(u1, height), msnbV2(0.5*(u0+u1), 0))
		} else {
			s.addQuadSmooth(
				pb1, pb0, pt0, pt1,
				n1, n0, n0, n1,
				msnbV2(u1, 0), msnbV2(u0, 0), msnbV2(u0, height), msnbV2(u1, height),
			)
		}

		if capBot && rBot > 1e-6 {
			center := msnbV3(cx, y0, cz)
			s.addTri(center, pb0, pb1, msnbV3(0, -1, 0), msnbV2(0.5, 0.5), msnbV2(0.5+0.5*c0, 0.5+0.5*s0), msnbV2(0.5+0.5*c1, 0.5+0.5*s1))
		}
		if capTop && rTop > 1e-6 {
			center := msnbV3(cx, y1, cz)
			s.addTri(center, pt1, pt0, msnbV3(0, 1, 0), msnbV2(0.5, 0.5), msnbV2(0.5+0.5*c1, 0.5+0.5*s1), msnbV2(0.5+0.5*c0, 0.5+0.5*s0))
		}
	}
}

// addCylinderAlong appends a cylinder or tapered cone between arbitrary 3D points p0 and p1.
func (s *msnbSubmesh) addCylinderAlong(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msnbSub(p1, p0)
	length := math.Sqrt(float64(msnbDot(axis, axis)))
	if length < 1e-6 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dir := msnbScale(axis, float32(1.0/length))
	up := msnbV3(0, 1, 0)
	if math.Abs(float64(msnbDot(dir, up))) > 0.98 {
		up = msnbV3(1, 0, 0)
	}
	uAxis := msnbNormalize(msnbCross(up, dir))
	vAxis := msnbNormalize(msnbCross(dir, uAxis))

	slope := (r0 - r1) / length
	nScale := 1.0 / math.Sqrt(1.0+slope*slope)

	ringPt := func(base math3d.Vec3, r, angle float64) math3d.Vec3 {
		c, sn := float32(math.Cos(angle)*r), float32(math.Sin(angle)*r)
		return msnbAdd(base, msnbAdd(msnbScale(uAxis, c), msnbScale(vAxis, sn)))
	}
	ringNorm := func(angle float64) math3d.Vec3 {
		c, sn := float32(math.Cos(angle)*nScale), float32(math.Sin(angle)*nScale)
		radial := msnbAdd(msnbScale(uAxis, c), msnbScale(vAxis, sn))
		return msnbNormalize(msnbAdd(radial, msnbScale(dir, float32(slope*nScale))))
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		pb0 := ringPt(p0, r0, a0)
		pb1 := ringPt(p0, r0, a1)
		pt0 := ringPt(p1, r1, a0)
		pt1 := ringPt(p1, r1, a1)
		n0 := ringNorm(a0)
		n1 := ringNorm(a1)

		if r1 <= 1e-6 {
			nMid := msnbNormalize(msnbAdd(n0, n1))
			s.addTri(pb0, pb1, p1, nMid, msnbV2(u0, 0), msnbV2(u1, 0), msnbV2(0.5*(u0+u1), length))
		} else if r0 <= 1e-6 {
			nMid := msnbNormalize(msnbAdd(n0, n1))
			s.addTri(pt1, pt0, p0, nMid, msnbV2(u1, length), msnbV2(u0, length), msnbV2(0.5*(u0+u1), 0))
		} else {
			s.addQuadSmooth(
				pb0, pb1, pt1, pt0,
				n0, n1, n1, n0,
				msnbV2(u0, 0), msnbV2(u1, 0), msnbV2(u1, length), msnbV2(u0, length),
			)
		}

		if cap0 && r0 > 1e-6 {
			negDir := msnbScale(dir, -1)
			s.addTri(p0, pb1, pb0, negDir, msnbV2(0.5, 0.5), msnbV2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)), msnbV2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)))
		}
		if cap1 && r1 > 1e-6 {
			s.addTri(p1, pt0, pt1, dir, msnbV2(0.5, 0.5), msnbV2(0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0)), msnbV2(0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1)))
		}
	}
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (s *msnbSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || latSegs < 3 || lonSegs < 4 {
		return
	}
	pt := func(lat, lon float64) (math3d.Vec3, math3d.Vec3) {
		clat, slat := math.Cos(lat), math.Sin(lat)
		clon, slon := math.Cos(lon), math.Sin(lon)
		p := msnbV3(cx+rx*clat*clon, cy+ry*slat, cz+rz*clat*slon)
		n := msnbNormalize(msnbV3((clat*clon)/rx, slat/ry, (clat*slon)/rz))
		return p, n
	}

	for i := 0; i < latSegs; i++ {
		lat0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(latSegs)
		lat1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(latSegs)
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)

		for j := 0; j < lonSegs; j++ {
			lon0 := 2 * math.Pi * float64(j) / float64(lonSegs)
			lon1 := 2 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)

			p00, n00 := pt(lat0, lon0)
			p10, n10 := pt(lat0, lon1)
			p11, n11 := pt(lat1, lon1)
			p01, n01 := pt(lat1, lon0)

			if i == 0 {
				s.addTri(p00, p01, p11, msnbNormalize(msnbAdd(n01, n11)), msnbV2(u0, v0), msnbV2(u0, v1), msnbV2(u1, v1))
			} else if i == latSegs-1 {
				s.addTri(p00, p01, p10, msnbNormalize(msnbAdd(n00, n10)), msnbV2(u0, v0), msnbV2(u0, v1), msnbV2(u1, v0))
			} else {
				s.addQuadSmooth(
					p10, p00, p01, p11,
					n10, n00, n01, n11,
					msnbV2(u1, v0), msnbV2(u0, v0), msnbV2(u0, v1), msnbV2(u1, v1),
				)
			}
		}
	}
}

// addGablePrism appends a triangular pediment prism along Z from z0 to z1 with base yBase, half-width hw, and apex yApex.
func (s *msnbSubmesh) addGablePrism(cx, yBase, yApex, hw, z0, z1 float64) {
	if hw <= 0 || yApex <= yBase || z1 <= z0 {
		return
	}
	fL := msnbV3(cx-hw, yBase, z1)
	fR := msnbV3(cx+hw, yBase, z1)
	fT := msnbV3(cx, yApex, z1)

	bL := msnbV3(cx-hw, yBase, z0)
	bR := msnbV3(cx+hw, yBase, z0)
	bT := msnbV3(cx, yApex, z0)

	// Front triangle (+Z)
	s.addTri(fL, fR, fT, msnbV3(0, 0, 1), msnbV2(0, 0), msnbV2(2*hw, 0), msnbV2(hw, yApex-yBase))
	// Back triangle (-Z)
	s.addTri(bR, bL, bT, msnbV3(0, 0, -1), msnbV2(0, 0), msnbV2(2*hw, 0), msnbV2(hw, yApex-yBase))
	// Bottom (-Y)
	s.addQuad(bL, bR, fR, fL, msnbV3(0, -1, 0), msnbV2(0, 0), msnbV2(2*hw, 0), msnbV2(2*hw, z1-z0), msnbV2(0, z1-z0))
	// Left slope
	nL := msnbNormalize(msnbCross(msnbSub(fT, fL), msnbSub(bL, fL)))
	s.addQuad(bL, fL, fT, bT, nL, msnbV2(0, 0), msnbV2(z1-z0, 0), msnbV2(z1-z0, yApex-yBase), msnbV2(0, yApex-yBase))
	// Right slope
	nR := msnbNormalize(msnbCross(msnbSub(bR, fR), msnbSub(fT, fR)))
	s.addQuad(fR, bR, bT, fT, nR, msnbV2(0, 0), msnbV2(z1-z0, 0), msnbV2(z1-z0, yApex-yBase), msnbV2(0, yApex-yBase))
}

// addArchSpandrel builds a solid wall header with a semicircular arched cutout underneath.
// The opening spans [-rOpen, +rOpen] centered at cx, springing at ySpring, up to yTop, with thickness along Z in [zBack, zFront].
func (s *msnbSubmesh) addArchSpandrel(cx, ySpring, yTop, rOpen, halfWallW, zBack, zFront float64, segs int) {
	if segs < 6 || rOpen <= 0 || yTop <= ySpring+rOpen*0.5 || halfWallW <= rOpen {
		return
	}
	zLen := zFront - zBack
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		// a=0 is right (+rOpen), a=Pi is left (-rOpen).
		x0 := cx + rOpen*math.Cos(a0)
		y0 := ySpring + rOpen*math.Sin(a0)
		x1 := cx + rOpen*math.Cos(a1)
		y1 := ySpring + rOpen*math.Sin(a1)

		// Clamp outer top-edge projection so corners extend cleanly to [-halfWallW, +halfWallW].
		tx0 := x0
		tx1 := x1
		if i == 0 {
			tx0 = cx + halfWallW
		}
		if i == segs-1 {
			tx1 = cx - halfWallW
		}

		// Front face (+Z): quad (x1,y1) -> (x0,y0) -> (tx0,yTop) -> (tx1,yTop)
		s.addQuad(
			msnbV3(x1, y1, zFront), msnbV3(x0, y0, zFront), msnbV3(tx0, yTop, zFront), msnbV3(tx1, yTop, zFront),
			msnbV3(0, 0, 1),
			msnbV2(x1, y1), msnbV2(x0, y0), msnbV2(tx0, yTop), msnbV2(tx1, yTop),
		)
		// Back face (-Z)
		s.addQuad(
			msnbV3(x0, y0, zBack), msnbV3(x1, y1, zBack), msnbV3(tx1, yTop, zBack), msnbV3(tx0, yTop, zBack),
			msnbV3(0, 0, -1),
			msnbV2(x0, y0), msnbV2(x1, y1), msnbV2(tx1, yTop), msnbV2(tx0, yTop),
		)
		// Underside arch soffit (inward/downward normal toward arch center)
		n0 := msnbV3(-math.Cos(a0), -math.Sin(a0), 0)
		n1 := msnbV3(-math.Cos(a1), -math.Sin(a1), 0)
		s.addQuadSmooth(
			msnbV3(x0, y0, zFront), msnbV3(x1, y1, zFront), msnbV3(x1, y1, zBack), msnbV3(x0, y0, zBack),
			n0, n1, n1, n0,
			msnbV2(float64(i)/float64(segs), 0), msnbV2(float64(i+1)/float64(segs), 0),
			msnbV2(float64(i+1)/float64(segs), zLen), msnbV2(float64(i)/float64(segs), zLen),
		)
		// Top strip (+Y)
		s.addQuad(
			msnbV3(tx1, yTop, zFront), msnbV3(tx0, yTop, zFront), msnbV3(tx0, yTop, zBack), msnbV3(tx1, yTop, zBack),
			msnbV3(0, 1, 0),
			msnbV2(tx1, 0), msnbV2(tx0, 0), msnbV2(tx0, zLen), msnbV2(tx1, zLen),
		)
	}
	// Close right and left triangular side spandrels between ySpring and yTop
	// Right side (+X)
	s.addQuad(
		msnbV3(cx+halfWallW, ySpring, zFront), msnbV3(cx+halfWallW, ySpring, zBack),
		msnbV3(cx+halfWallW, yTop, zBack), msnbV3(cx+halfWallW, yTop, zFront),
		msnbV3(1, 0, 0),
		msnbV2(0, ySpring), msnbV2(zLen, ySpring), msnbV2(zLen, yTop), msnbV2(0, yTop),
	)
	s.addTri(
		msnbV3(cx+rOpen, ySpring, zFront), msnbV3(cx+halfWallW, ySpring, zFront), msnbV3(cx+halfWallW, yTop, zFront),
		msnbV3(0, 0, 1), msnbV2(rOpen, ySpring), msnbV2(halfWallW, ySpring), msnbV2(halfWallW, yTop),
	)
	s.addTri(
		msnbV3(cx+halfWallW, ySpring, zBack), msnbV3(cx+rOpen, ySpring, zBack), msnbV3(cx+halfWallW, yTop, zBack),
		msnbV3(0, 0, -1), msnbV2(halfWallW, ySpring), msnbV2(rOpen, ySpring), msnbV2(halfWallW, yTop),
	)
	// Left side (-X)
	s.addQuad(
		msnbV3(cx-halfWallW, ySpring, zBack), msnbV3(cx-halfWallW, ySpring, zFront),
		msnbV3(cx-halfWallW, yTop, zFront), msnbV3(cx-halfWallW, yTop, zBack),
		msnbV3(-1, 0, 0),
		msnbV2(0, ySpring), msnbV2(zLen, ySpring), msnbV2(zLen, yTop), msnbV2(0, yTop),
	)
	s.addTri(
		msnbV3(cx-halfWallW, ySpring, zFront), msnbV3(cx-rOpen, ySpring, zFront), msnbV3(cx-halfWallW, yTop, zFront),
		msnbV3(0, 0, 1), msnbV2(-halfWallW, ySpring), msnbV2(-rOpen, ySpring), msnbV2(-halfWallW, yTop),
	)
	s.addTri(
		msnbV3(cx-rOpen, ySpring, zBack), msnbV3(cx-halfWallW, ySpring, zBack), msnbV3(cx-halfWallW, yTop, zBack),
		msnbV3(0, 0, -1), msnbV2(-rOpen, ySpring), msnbV2(-halfWallW, ySpring), msnbV2(-halfWallW, yTop),
	)
}

// -----------------------------------------------------------------------------
// Material Palette Definitions
// -----------------------------------------------------------------------------

func msnbMatTimberPaint() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.80, 0.77, 0.70}, roughness: 0.62, metallic: 0.0}
}

func msnbMatTimberTrim() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.16, 0.18, 0.20}, roughness: 0.54, metallic: 0.04}
}

func msnbMatTimberWainscot() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.39, 0.25, 0.16}, roughness: 0.66, metallic: 0.0}
}

func msnbMatEnamelRed() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.74, 0.11, 0.10}, roughness: 0.36, metallic: 0.10}
}

func msnbMatEnamelWhite() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.87, 0.86, 0.82}, roughness: 0.42, metallic: 0.06}
}

func msnbMatMilitarySteel() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.23, 0.27, 0.21}, roughness: 0.48, metallic: 0.68}
}

func msnbMatCastleStone() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.47, 0.46, 0.42}, roughness: 0.86, metallic: 0.02}
}

func msnbMatStoneDark() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.30, 0.30, 0.28}, roughness: 0.90, metallic: 0.02}
}

func msnbMatSlateRoof() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.19, 0.21, 0.25}, roughness: 0.68, metallic: 0.08}
}

func msnbMatBrassGold() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.84, 0.67, 0.24}, roughness: 0.26, metallic: 0.90}
}

func msnbMatDarkIron() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.14, 0.15, 0.16}, roughness: 0.50, metallic: 0.84}
}

func msnbMatGlassWindow() msnbMatSpec {
	return msnbMatSpec{color: [3]float32{0.14, 0.20, 0.24}, roughness: 0.12, metallic: 0.16}
}

func msnbMatGlow(style string, lit bool) msnbMatSpec {
	if !lit {
		switch style {
		case "military":
			return msnbMatSpec{color: [3]float32{0.34, 0.08, 0.08}, roughness: 0.22, metallic: 0.05}
		case "stone":
			return msnbMatSpec{color: [3]float32{0.18, 0.14, 0.12}, roughness: 0.88, metallic: 0.0}
		default:
			return msnbMatSpec{color: [3]float32{0.58, 0.56, 0.50}, roughness: 0.24, metallic: 0.0}
		}
	}
	switch style {
	case "military":
		return msnbMatSpec{color: [3]float32{0.96, 0.15, 0.10}, emissive: [3]float32{2.00, 0.24, 0.12}, roughness: 0.18, metallic: 0.0}
	case "stone":
		return msnbMatSpec{color: [3]float32{1.00, 0.60, 0.18}, emissive: [3]float32{2.10, 1.05, 0.20}, roughness: 0.25, metallic: 0.0}
	default:
		return msnbMatSpec{color: [3]float32{1.00, 0.90, 0.64}, emissive: [3]float32{1.65, 1.30, 0.68}, roughness: 0.20, metallic: 0.0}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Royal Palace Wooden Sentry Box
// -----------------------------------------------------------------------------

func msnbBuildRoyal(b *msnbBuilder, w, d, h float64, lit, detail bool, rng *msnbRNG) {
	timber := b.mat("timber_paint", msnbMatTimberPaint())
	trim := b.mat("timber_trim", msnbMatTimberTrim())
	wainscot := b.mat("timber_wainscot", msnbMatTimberWainscot())
	slate := b.mat("slate_roof", msnbMatSlateRoof())
	gold := b.mat("brass_gold", msnbMatBrassGold())
	iron := b.mat("dark_iron", msnbMatDarkIron())
	glow := b.mat("emissive_glow", msnbMatGlow("royal", lit))

	// Vertical layout proportions so overall height matches h accurately.
	plinthH := h * 0.065
	finialH := h * 0.105
	gableH := h * 0.175
	corniceH := h * 0.042
	wallH := h - plinthH - corniceH - gableH - finialH
	if wallH < h*0.45 {
		wallH = h * 0.45
	}
	wallBot := plinthH
	wallTop := wallBot + wallH
	corniceTop := wallTop + corniceH
	gableApex := corniceTop + gableH

	wallT := math.Max(0.055, math.Min(w, d)*0.065)

	// 1. Raised 2-tier threshold plinth + front step slab.
	trim.addBox(0, plinthH*0.28, 0, w+0.12, plinthH*0.56, d+0.12)
	timber.addBox(0, plinthH*0.78, 0, w+0.04, plinthH*0.44, d+0.04)
	// Front entry threshold step extending slightly forward (+Z).
	trim.addBox(0, plinthH*0.26, d*0.5+0.11, w*0.84, plinthH*0.52, 0.16)
	wainscot.addBox(0, plinthH*0.56, d*0.5+0.08, w*0.76, plinthH*0.14, 0.12)

	// 2. Interior wooden floor deck.
	wainscot.addBox(0, wallBot+0.015, 0, w-wallT*1.6, 0.03, d-wallT*1.6)

	// 3. Back, Left, and Right solid walls.
	timber.addBox(0, wallBot+wallH*0.5, -d*0.5+wallT*0.5, w, wallH, wallT)
	timber.addBox(-w*0.5+wallT*0.5, wallBot+wallH*0.5, 0, wallT, wallH, d-wallT*2)
	timber.addBox(w*0.5-wallT*0.5, wallBot+wallH*0.5, 0, wallT, wallH, d-wallT*2)

	// 4. Front wall with arched doorway cutout and fluted pilasters.
	doorW := w * 0.64
	if doorW > w-wallT*2.6 {
		doorW = w - wallT*2.6
	}
	jambW := (w - doorW) * 0.5
	archR := doorW * 0.5
	archSpring := wallTop - archR - math.Max(0.09, wallH*0.07)
	if archSpring < wallBot+wallH*0.52 {
		archSpring = wallBot + wallH*0.52
		archR = math.Min(archR, wallTop-archSpring-0.06)
	}

	// Left and right front jamb piers up to archSpring.
	jambH := archSpring - wallBot
	timber.addBox(-w*0.5+jambW*0.5, wallBot+jambH*0.5, d*0.5-wallT*0.5, jambW, jambH, wallT)
	timber.addBox(w*0.5-jambW*0.5, wallBot+jambH*0.5, d*0.5-wallT*0.5, jambW, jambH, wallT)

	// Arched doorway header spandrel.
	timber.addArchSpandrel(0, archSpring, wallTop, archR, w*0.5, d*0.5-wallT, d*0.5, 16)

	// Curved dark trim molding outlining the front arch.
	archSegs := 16
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := 0.5 * (a0 + a1)
		rm := archR + 0.018
		p0 := msnbV3(rm*math.Cos(a0), archSpring+rm*math.Sin(a0), d*0.5+0.014)
		p1 := msnbV3(rm*math.Cos(a1), archSpring+rm*math.Sin(a1), d*0.5+0.014)
		segLen := math.Hypot(float64(p1.X-p0.X), float64(p1.Y-p0.Y))
		trim.addRotatedBox(
			0.5*float64(p0.X+p1.X), 0.5*float64(p0.Y+p1.Y), d*0.5+0.012,
			segLen+0.012, 0.036, 0.028,
			0, 0, am-math.Pi*0.5,
		)
	}

	// Front corner pilasters with bases and capitals.
	for _, side := range []float64{-1, 1} {
		px := side * (w*0.5 - jambW*0.42)
		pz := d*0.5 + 0.014
		trim.addBox(px, wallBot+wallH*0.5, pz, jambW*0.52, wallH-0.02, 0.032)
		trim.addBox(px, wallBot+0.05, pz+0.008, jambW*0.66, 0.10, 0.044)
		trim.addBox(px, wallTop-0.045, pz+0.008, jambW*0.68, 0.09, 0.048)
	}

	// 5. Vertical tongue-and-groove wainscoting planks (when detail=true).
	if detail {
		wainH := wallH * 0.44
		wainY := wallBot + wainH*0.5
		plankT := 0.018

		// Left and right side wainscoting planks.
		sidePlanks := 7
		plankSpan := (d - wallT*1.4) / float64(sidePlanks)
		for i := 0; i < sidePlanks; i++ {
			zc := -d*0.5 + wallT*0.7 + (float64(i)+0.5)*plankSpan
			relief := rng.rangeF(-0.002, 0.003)
			wainscot.addBox(-w*0.5-plankT*0.45-relief, wainY, zc, plankT, wainH, plankSpan*0.86)
			wainscot.addBox(w*0.5+plankT*0.45+relief, wainY, zc, plankT, wainH, plankSpan*0.86)
		}
		// Back wainscoting planks.
		backPlanks := 8
		bSpan := (w - wallT*1.2) / float64(backPlanks)
		for i := 0; i < backPlanks; i++ {
			xc := -w*0.5 + wallT*0.6 + (float64(i)+0.5)*bSpan
			relief := rng.rangeF(-0.002, 0.003)
			wainscot.addBox(xc, wainY, -d*0.5-plankT*0.45-relief, bSpan*0.86, wainH, plankT)
		}
		// Horizontal chair-rail trim above wainscoting.
		trim.addBox(-w*0.5-0.015, wallBot+wainH+0.018, 0, 0.034, 0.036, d+0.01)
		trim.addBox(w*0.5+0.015, wallBot+wainH+0.018, 0, 0.034, 0.036, d+0.01)
		trim.addBox(0, wallBot+wainH+0.018, -d*0.5-0.015, w+0.03, 0.036, 0.034)

		// Interior back guard bench ledge.
		wainscot.addBox(0, wallBot+0.52, -d*0.5+wallT+0.14, w-wallT*2.2, 0.045, 0.26)
		trim.addBox(-w*0.32, wallBot+0.44, -d*0.5+wallT+0.11, 0.04, 0.14, 0.20)
		trim.addBox(w*0.32, wallBot+0.44, -d*0.5+wallT+0.11, 0.04, 0.14, 0.20)
	}

	// 6. Molded stepped cornice around all four sides.
	trim.addBox(0, wallTop+corniceH*0.28, 0, w+0.10, corniceH*0.56, d+0.10)
	trim.addBox(0, wallTop+corniceH*0.78, 0, w+0.20, corniceH*0.44, d+0.20)

	// 7. Pediment gable roof (tympanum + overhanging pitched slate slopes + ridge cap).
	roofOverX := 0.15
	roofOverZ := 0.14
	timber.addGablePrism(0, corniceTop, gableApex, w*0.5+0.02, -d*0.5-0.01, d*0.5+0.01)

	slopeSpan := math.Hypot(w*0.5+roofOverX, gableH)
	slopeAngle := math.Atan2(gableH, w*0.5+roofOverX)
	roofThick := 0.042
	roofLenZ := d + roofOverZ*2

	// Left roof slope
	midLX := -(w*0.5 + roofOverX) * 0.5
	midLY := corniceTop + gableH*0.5 + roofThick*0.45
	slate.addRotatedBox(midLX, midLY, 0, slopeSpan+0.04, roofThick, roofLenZ, 0, 0, slopeAngle)
	// Right roof slope
	midRX := (w*0.5 + roofOverX) * 0.5
	slate.addRotatedBox(midRX, midLY, 0, slopeSpan+0.04, roofThick, roofLenZ, 0, 0, -slopeAngle)
	// Front raking cornice trim strips
	trim.addRotatedBox(midLX, midLY-0.015, d*0.5+roofOverZ*0.55, slopeSpan+0.03, 0.036, 0.045, 0, 0, slopeAngle)
	trim.addRotatedBox(midRX, midLY-0.015, d*0.5+roofOverZ*0.55, slopeSpan+0.03, 0.036, 0.045, 0, 0, -slopeAngle)
	// Ridge cap beam
	trim.addBox(0, gableApex+0.025, 0, 0.08, 0.055, roofLenZ+0.02)

	// 8. Turned wooden finial crowning the front gable apex.
	finZ := d*0.5 + 0.03
	finBaseY := gableApex + 0.03
	trim.addBox(0, finBaseY+finialH*0.14, finZ, 0.075, finialH*0.28, 0.075)
	gold.addCylinder(0, finBaseY+finialH*0.28, finZ, 0.036, 0.026, finialH*0.14, 12, true, true)
	trim.addSphere(0, finBaseY+finialH*0.54, finZ, 0.046, finialH*0.18, 0.046, 8, 12)
	gold.addCylinder(0, finBaseY+finialH*0.68, finZ, 0.022, 0.002, finialH*0.32, 12, true, false)

	// 9. Gilded crest plaque in the front pediment tympanum (when detail=true).
	if detail {
		crestY := corniceTop + gableH*0.42
		crestZ := d*0.5 + 0.026
		crestW := math.Min(w*0.26, 0.30)
		crestH := math.Min(gableH*0.52, 0.24)
		// Shield backing & tapered lower point
		gold.addBox(0, crestY+crestH*0.10, crestZ, crestW, crestH*0.65, 0.024)
		gold.addRotatedBox(0, crestY-crestH*0.24, crestZ, crestW*0.62, crestW*0.62, 0.022, 0, 0, math.Pi*0.25)
		// Central heraldic boss & miniature crown bar
		gold.addSphere(0, crestY+crestH*0.04, crestZ+0.016, crestW*0.24, crestH*0.22, 0.018, 6, 10)
		gold.addBox(0, crestY+crestH*0.46, crestZ+0.006, crestW*0.72, 0.028, 0.026)
		for _, sx := range []float64{-0.26, 0, 0.26} {
			gold.addSphere(sx*crestW, crestY+crestH*0.54, crestZ+0.008, 0.016, 0.018, 0.016, 6, 8)
		}
	}

	// 10. Hanging carriage lantern beneath the front arch soffit.
	lanTopY := archSpring + archR - 0.02
	lanZ := d*0.5 - wallT*0.5
	iron.addCylinder(0, lanTopY-0.06, lanZ, 0.010, 0.010, 0.06, 8, true, true)
	gold.addCylinder(0, lanTopY-0.09, lanZ, 0.062, 0.024, 0.035, 8, true, true)
	glow.addCylinder(0, lanTopY-0.18, lanZ, 0.042, 0.050, 0.09, 8, true, true)
	gold.addCylinder(0, lanTopY-0.20, lanZ, 0.024, 0.044, 0.022, 8, true, true)
}

// -----------------------------------------------------------------------------
// Style 2: Military Checkpoint Guard Booth
// -----------------------------------------------------------------------------

func msnbBuildMilitary(b *msnbBuilder, w, d, h float64, lit, detail bool, rng *msnbRNG) {
	red := b.mat("enamel_red", msnbMatEnamelRed())
	white := b.mat("enamel_white", msnbMatEnamelWhite())
	steel := b.mat("military_steel", msnbMatMilitarySteel())
	iron := b.mat("dark_iron", msnbMatDarkIron())
	glass := b.mat("glass_window", msnbMatGlassWindow())
	glow := b.mat("emissive_glow", msnbMatGlow("military", lit))

	baseH := h * 0.05
	beaconH := h * 0.11
	roofRise := h * 0.075
	roofThick := 0.055
	cabinH := h - baseH - roofRise - roofThick - beaconH
	if cabinH < h*0.58 {
		cabinH = h * 0.58
	}
	wallBot := baseH
	backEaveY := wallBot + cabinH
	frontEaveY := backEaveY + roofRise

	wallT := math.Max(0.055, math.Min(w, d)*0.055)
	postW := wallT * 1.45

	// 1. Heavy steel base deck & front threshold ramp.
	steel.addBox(0, baseH*0.5, 0, w+0.10, baseH, d+0.10)
	steel.addBox(0, baseH*0.26, d*0.5+0.10, w*0.76, baseH*0.52, 0.14)

	// 2. Corner structural steel posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ph := cabinH
			if sz > 0 {
				ph = cabinH + roofRise
			}
			steel.addBox(sx*(w*0.5-postW*0.35), wallBot+ph*0.5, sz*(d*0.5-postW*0.35), postW, ph, postW)
		}
	}

	// 3. Kiosk cabin shell:
	// Back wall (solid white enamel upper + striped lower)
	dadoH := cabinH * 0.48
	upperH := cabinH - dadoH
	white.addBox(0, wallBot+dadoH+upperH*0.5, -d*0.5+wallT*0.5, w-postW, upperH, wallT)
	steel.addBox(0, wallBot+dadoH, -d*0.5, w+0.02, 0.045, wallT+0.02)

	// Left and right side walls with small peep-windows.
	winW := d * 0.34
	winH := upperH * 0.44
	winY := wallBot + dadoH + upperH*0.52
	sidePillarZ := (d - postW*2 - winW) * 0.5
	for _, sx := range []float64{-1, 1} {
		wx := sx * (w*0.5 - wallT*0.5)
		// Lower solid backing behind diagonal stripes
		white.addBox(wx, wallBot+dadoH*0.5, 0, wallT, dadoH, d-postW)
		// Upper wall around peep-window
		belowWinH := (winY - winH*0.5) - (wallBot + dadoH)
		if belowWinH > 0.01 {
			white.addBox(wx, wallBot+dadoH+belowWinH*0.5, 0, wallT, belowWinH, d-postW)
		}
		aboveWinH := (wallBot + cabinH) - (winY + winH*0.5)
		if aboveWinH > 0.01 {
			white.addBox(wx, winY+winH*0.5+aboveWinH*0.5, 0, wallT, aboveWinH, d-postW)
		}
		if sidePillarZ > 0.01 {
			white.addBox(wx, winY, -winW*0.5-sidePillarZ*0.5, wallT, winH, sidePillarZ)
			white.addBox(wx, winY, winW*0.5+sidePillarZ*0.5, wallT, winH, sidePillarZ)
		}

		// Recessed peep-window glass + steel frame + sill.
		glass.addBox(wx, winY, 0, wallT*0.35, winH-0.02, winW-0.02)
		frameX := sx * (w*0.5 + 0.008)
		steel.addBox(frameX, winY-winH*0.5-0.018, 0, 0.052, 0.036, winW+0.06)
		steel.addBox(frameX, winY+winH*0.5+0.015, 0, 0.040, 0.030, winW+0.05)
		steel.addBox(frameX, winY, -winW*0.5-0.015, 0.038, winH+0.04, 0.030)
		steel.addBox(frameX, winY, winW*0.5+0.015, 0.038, winH+0.04, 0.030)
		// Vertical mullion bar
		steel.addBox(frameX, winY, 0, 0.022, winH, 0.022)

		// Hinged storm visor hood above side peep-windows when detail=true.
		if detail {
			steel.addRotatedBox(sx*(w*0.5+0.07), winY+winH*0.5+0.04, 0, 0.15, 0.022, winW+0.08, 0, 0, -sx*0.42)
		}
		// Side horizontal dado rail
		steel.addBox(sx*(w*0.5+0.006), wallBot+dadoH, 0, 0.036, 0.044, d+0.02)
	}

	// Front face: lower counter apron + guard pass-through opening + upper header beam.
	apronH := dadoH * 0.92
	white.addBox(0, wallBot+apronH*0.5, d*0.5-wallT*0.5, w-postW, apronH, wallT)
	// Exterior guard inspection counter shelf
	steel.addBox(0, wallBot+apronH+0.022, d*0.5+0.065, w-postW*0.4, 0.044, 0.22)
	// Upper front header fascia above guard window
	headerH := (frontEaveY - (wallBot + dadoH + upperH*0.68))
	if headerH < 0.16 {
		headerH = 0.16
	}
	white.addBox(0, frontEaveY-headerH*0.5, d*0.5-wallT*0.5, w-postW, headerH, wallT)

	// 4. Red-and-white diagonal warning stripes wrapping lower front, left, right, and back panels.
	msnbAddDiagonalStripes(red, white, 0, wallBot+0.04, d*0.5+0.008, w-postW*1.3, apronH-0.08, 0.018, 0, rng)
	msnbAddDiagonalStripes(red, white, 0, wallBot+0.04, -d*0.5-0.008, w-postW*1.3, dadoH-0.08, 0.018, math.Pi, rng)
	msnbAddDiagonalStripes(red, white, w*0.5+0.008, wallBot+0.04, 0, d-postW*1.3, dadoH-0.08, 0.018, math.Pi*0.5, rng)
	msnbAddDiagonalStripes(red, white, -w*0.5-0.008, wallBot+0.04, 0, d-postW*1.3, dadoH-0.08, 0.018, -math.Pi*0.5, rng)

	// 5. Slanted overhang roof pitching downward from front (+Z) to rear (-Z).
	roofOverFront := 0.34
	roofOverBack := 0.14
	roofOverSide := 0.14
	roofLenZ := d + roofOverFront + roofOverBack
	roofSlope := math.Atan2(roofRise, d)
	roofMidZ := (roofOverFront - roofOverBack) * 0.5
	roofMidY := 0.5*(frontEaveY+backEaveY) + roofThick*0.5 + math.Tan(roofSlope)*roofMidZ

	steel.addRotatedBox(0, roofMidY, roofMidZ, w+roofOverSide*2, roofThick, roofLenZ, -roofSlope, 0, 0)
	// Corrugated steel roof ribs
	ribCount := 7
	for i := 0; i < ribCount; i++ {
		rx := -w*0.5 - roofOverSide*0.6 + (w+roofOverSide*1.2)*float64(i)/float64(ribCount-1)
		steel.addRotatedBox(rx, roofMidY+roofThick*0.5+0.012, roofMidZ, 0.032, 0.024, roofLenZ-0.04, -roofSlope, 0, 0)
	}
	// Front red fascia warning strip under overhang edge
	red.addBox(0, frontEaveY+roofThick*0.15, d*0.5+roofOverFront-0.02, w+roofOverSide*2, 0.065, 0.036)

	// 6. Rooftop red beacon light with steel mast and protective cage.
	beaconZ := d * 0.22
	beaconBaseY := roofMidY + roofThick*0.5 + math.Tan(roofSlope)*(beaconZ-roofMidZ)
	mastH := beaconH * 0.42
	steel.addCylinder(0, beaconBaseY-0.01, beaconZ, 0.042, 0.032, mastH+0.01, 10, true, true)
	red.addCylinder(0, beaconBaseY+mastH, beaconZ, 0.066, 0.060, beaconH*0.18, 12, true, true)
	domeR := 0.056
	domeH := beaconH * 0.38
	glow.addCylinder(0, beaconBaseY+mastH+beaconH*0.18, beaconZ, domeR, domeR*0.86, domeH*0.55, 12, true, false)
	glow.addSphere(0, beaconBaseY+mastH+beaconH*0.18+domeH*0.55, beaconZ, domeR*0.86, domeH*0.45, domeR*0.86, 6, 12)
	// Protective wire cage posts around beacon
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + math.Pi*0.5*float64(i)
		cx := math.Cos(ang) * (domeR + 0.014)
		cz := beaconZ + math.Sin(ang)*(domeR+0.014)
		iron.addCylinder(cx, beaconBaseY+mastH+beaconH*0.16, cz, 0.006, 0.006, domeH+0.02, 6, true, true)
	}

	// 7. Hinged barrier-gate post and striped boom arm beside the booth (+X side, when detail=true).
	if detail {
		postX := w*0.5 + 0.26
		postZ := d * 0.15
		postH := math.Min(1.08, h*0.42)
		// Bolted steel pedestal & pivot housing
		steel.addBox(postX, 0.03, postZ, 0.28, 0.06, 0.28)
		steel.addBox(postX, postH*0.5, postZ, 0.18, postH, 0.18)
		iron.addBox(postX, postH+0.05, postZ, 0.22, 0.10, 0.22)

		// Boom pivot angle (partially raised, deterministic via seed)
		boomAngle := rng.rangeF(0.20, 0.34)
		pivot := msnbV3(postX, postH+0.05, postZ)
		cosA, sinA := math.Cos(boomAngle), math.Sin(boomAngle)

		// Counterweight box behind pivot (-X)
		cwLen := 0.34
		iron.addRotatedBox(
			float64(pivot.X)-cwLen*0.5*cosA, float64(pivot.Y)-cwLen*0.5*sinA, postZ,
			cwLen, 0.12, 0.12, 0, 0, boomAngle,
		)

		// Striped boom arm extending outward (+X) in alternating red & white segments.
		armSegs := 6
		segLen := 0.24
		for i := 0; i < armSegs; i++ {
			dist := 0.10 + (float64(i)+0.5)*segLen
			sx := float64(pivot.X) + dist*cosA
			sy := float64(pivot.Y) + dist*sinA
			target := red
			if i%2 == 1 {
				target = white
			}
			target.addRotatedBox(sx, sy, postZ, segLen-0.004, 0.072, 0.044, 0, 0, boomAngle)
		}
	}
}

// msnbAddDiagonalStripes creates alternating red and white diagonal warning slats across a rectangular wall panel.
func msnbAddDiagonalStripes(red, white *msnbSubmesh, cx, y0, cz, panelW, panelH, thick, rotY float64, rng *msnbRNG) {
	if panelW <= 0.1 || panelH <= 0.1 {
		return
	}
	// Build clipped diagonal strips along u in [-panelW/2, +panelW/2], v in [0, panelH]
	// where each stripe is defined by u - v in [s0, s1].
	stripeW := math.Max(0.11, math.Min(0.18, panelW/6.5))
	offset := rng.rangeF(0, stripeW*0.35)
	minD := -panelW*0.5 - panelH - offset
	maxD := panelW*0.5 + offset

	cosY, sinY := math.Cos(rotY), math.Sin(rotY)
	toWorld := func(lu, lv, lz float64) math3d.Vec3 {
		wx := cx + lu*cosY + lz*sinY
		wz := cz - lu*sinY + lz*cosY
		return msnbV3(wx, y0+lv, wz)
	}
	normWorld := msnbNormalize(msnbV3(sinY, 0, cosY))

	idx := 0
	for d0 := minD; d0 < maxD; d0 += stripeW {
		d1 := d0 + stripeW
		target := red
		if idx%2 == 1 {
			target = white
		}
		idx++

		// Clip the band d0 <= u - v <= d1 against rectangle [-hw, hw] x [0, panelH]
		// using Sutherland-Hodgman on the 4-vertex rectangle.
		hw := panelW * 0.5
		poly := [][2]float64{{-hw, 0}, {hw, 0}, {hw, panelH}, {-hw, panelH}}
		poly = msnbClipHalfPlane(poly, 1, -1, d0)  // u - v >= d0
		poly = msnbClipHalfPlane(poly, -1, 1, -d1) // -(u - v) >= -d1  => u - v <= d1
		if len(poly) < 3 {
			continue
		}

		// Extrude polygon forward by thick (front cap + perimeter rim).
		p0 := toWorld(poly[0][0], poly[0][1], thick)
		uv0 := msnbV2(poly[0][0], poly[0][1])
		for k := 1; k+1 < len(poly); k++ {
			p1 := toWorld(poly[k][0], poly[k][1], thick)
			p2 := toWorld(poly[k+1][0], poly[k+1][1], thick)
			target.addTri(p0, p1, p2, normWorld, uv0, msnbV2(poly[k][0], poly[k][1]), msnbV2(poly[k+1][0], poly[k+1][1]))
		}
		for k := 0; k < len(poly); k++ {
			a := poly[k]
			b := poly[(k+1)%len(poly)]
			q0 := toWorld(a[0], a[1], 0)
			q1 := toWorld(b[0], b[1], 0)
			q2 := toWorld(b[0], b[1], thick)
			q3 := toWorld(a[0], a[1], thick)
			edgeN := msnbNormalize(msnbCross(msnbSub(q1, q0), msnbSub(q3, q0)))
			target.addQuad(q0, q1, q2, q3, edgeN, msnbV2(0, 0), msnbV2(1, 0), msnbV2(1, thick), msnbV2(0, thick))
		}
	}
}

// msnbClipHalfPlane clips a 2D convex polygon against ax*x + ay*y >= c.
func msnbClipHalfPlane(poly [][2]float64, ax, ay, c float64) [][2]float64 {
	if len(poly) == 0 {
		return nil
	}
	out := make([][2]float64, 0, len(poly)+1)
	eval := func(p [2]float64) float64 {
		return ax*p[0] + ay*p[1] - c
	}
	prev := poly[len(poly)-1]
	prevV := eval(prev)
	for _, cur := range poly {
		curV := eval(cur)
		if curV >= -1e-7 {
			if prevV < -1e-7 {
				t := prevV / (prevV - curV)
				out = append(out, [2]float64{prev[0] + t*(cur[0]-prev[0]), prev[1] + t*(cur[1]-prev[1])})
			}
			out = append(out, cur)
		} else if prevV >= -1e-7 {
			t := prevV / (prevV - curV)
			out = append(out, [2]float64{prev[0] + t*(cur[0]-prev[0]), prev[1] + t*(cur[1]-prev[1])})
		}
		prev = cur
		prevV = curV
	}
	return out
}

// -----------------------------------------------------------------------------
// Style 3: Medieval Stone Gatehouse Sentry Alcove / Bartizan Turret
// -----------------------------------------------------------------------------

func msnbBuildStone(b *msnbBuilder, w, d, h float64, lit, detail bool, rng *msnbRNG) {
	stone := b.mat("castle_stone", msnbMatCastleStone())
	darkStone := b.mat("stone_dark", msnbMatStoneDark())
	slate := b.mat("slate_roof", msnbMatSlateRoof())
	iron := b.mat("dark_iron", msnbMatDarkIron())
	gold := b.mat("brass_gold", msnbMatBrassGold())
	glow := b.mat("emissive_glow", msnbMatGlow("stone", lit))

	rad := 0.5 * math.Min(w, d)
	if rad < 0.45 {
		rad = 0.45
	}

	corbelH := h * 0.16
	finialH := h * 0.08
	roofH := h * 0.28
	corniceH := h * 0.055
	bodyH := h - corbelH - corniceH - roofH - finialH
	if bodyH < h*0.38 {
		bodyH = h * 0.38
	}

	bodyBot := corbelH
	bodyTop := bodyBot + bodyH
	corniceTop := bodyTop + corniceH
	roofApex := corniceTop + roofH

	// 1. Carved stepped hexagonal corbel base (tapered concentric tiers grounded at y=0).
	tiers := 4
	tierH := corbelH / float64(tiers)
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		rBot := rad * (0.64 + 0.36*t0)
		rTop := rad * (0.64 + 0.36*t1)
		target := stone
		if i%2 == 1 {
			target = darkStone
		}
		target.addCylinder(0, float64(i)*tierH, 0, rBot, rTop, tierH, 6, i == 0, i == tiers-1)
	}

	// Radial carved stone corbel brackets around the underside when detail=true.
	if detail {
		for i := 0; i < 6; i++ {
			ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
			bx := math.Cos(ang) * (rad * 0.80)
			bz := math.Sin(ang) * (rad * 0.80)
			stone.addRotatedBox(bx, corbelH*0.58, bz, 0.12, corbelH*0.72, 0.24, 0, -ang+math.Pi*0.5, 0)
			darkStone.addRotatedBox(bx*1.04, corbelH*0.86, bz*1.04, 0.15, 0.08, 0.28, 0, -ang+math.Pi*0.5, 0)
		}
	}

	// 2. Hexagonal stone turret body built from 6 discrete masonry wall panels so the front (+Z)
	// can open into a recessed arched sentry alcove and side faces hold narrow arrow-slit windows.
	// Hexagon vertices sit at angles k*Pi/3 + Pi/6? No: put flat faces perpendicular to +Z and -Z:
	// Face normals at ang = Pi/2 (+Z), Pi/6, -Pi/6, -Pi/2 (-Z), -5Pi/6, 5Pi/6.
	apothem := rad * math.Cos(math.Pi/6.0)
	faceW := 2.0 * rad * math.Sin(math.Pi/6.0)
	wallT := math.Max(0.12, rad*0.20)

	// Solid interior floor slab inside turret.
	darkStone.addCylinder(0, bodyBot, 0, rad*0.92, rad*0.92, 0.06, 6, false, true)

	for f := 0; f < 6; f++ {
		// Face 0 is front (+Z, normal angle = 0 around Y with local +Z pointing outward).
		rotY := float64(f) * math.Pi / 3.0
		nx := math.Sin(rotY)
		nz := math.Cos(rotY)
		cx := nx * (apothem - wallT*0.5)
		cz := nz * (apothem - wallT*0.5)

		if f == 0 {
			// Front face (+Z): arched sentry alcove entrance.
			openW := faceW * 0.62
			jambW := (faceW - openW) * 0.5
			archR := openW * 0.5
			archSpring := bodyTop - archR - 0.14
			if archSpring < bodyBot+bodyH*0.52 {
				archSpring = bodyBot + bodyH*0.52
				archR = math.Min(archR, bodyTop-archSpring-0.08)
			}
			jambH := archSpring - bodyBot
			stone.addBox(-faceW*0.5+jambW*0.5, bodyBot+jambH*0.5, cz, jambW, jambH, wallT)
			stone.addBox(faceW*0.5-jambW*0.5, bodyBot+jambH*0.5, cz, jambW, jambH, wallT)
			stone.addArchSpandrel(0, archSpring, bodyTop, archR, faceW*0.5, cz-wallT*0.5, cz+wallT*0.5, 12)
			// Chamfered dark stone door jamb trim & threshold stone.
			darkStone.addBox(-openW*0.5-0.025, bodyBot+jambH*0.5, cz+wallT*0.42, 0.055, jambH, 0.05)
			darkStone.addBox(openW*0.5+0.025, bodyBot+jambH*0.5, cz+wallT*0.42, 0.055, jambH, 0.05)
			darkStone.addBox(0, bodyBot+0.04, apothem+0.04, openW+0.14, 0.08, 0.16)
		} else {
			// Side/rear wall panels with narrow arrow-slit windows on faces 1, 2, 4, 5.
			hasSlit := f == 1 || f == 2 || f == 4 || f == 5
			if !hasSlit {
				stone.addRotatedBox(cx, bodyBot+bodyH*0.5, cz, faceW+0.02, bodyH, wallT, 0, rotY, 0)
			} else {
				slitW := math.Max(0.085, faceW*0.13)
				slitH := bodyH * 0.44
				slitY := bodyBot + bodyH*0.56
				sideW := (faceW - slitW) * 0.5

				// Left & right masonry cheeks around the arrow slit.
				tx := math.Cos(rotY)
				tz := -math.Sin(rotY)
				off := slitW*0.5 + sideW*0.5
				stone.addRotatedBox(cx-tx*off, slitY, cz-tz*off, sideW+0.02, slitH, wallT, 0, rotY, 0)
				stone.addRotatedBox(cx+tx*off, slitY, cz+tz*off, sideW+0.02, slitH, wallT, 0, rotY, 0)

				// Below and above the arrow slit.
				lowH := (slitY - slitH*0.5) - bodyBot
				if lowH > 0.01 {
					stone.addRotatedBox(cx, bodyBot+lowH*0.5, cz, faceW+0.02, lowH, wallT, 0, rotY, 0)
				}
				hiH := bodyTop - (slitY + slitH*0.5)
				if hiH > 0.01 {
					stone.addRotatedBox(cx, slitY+slitH*0.5+hiH*0.5, cz, faceW+0.02, hiH, wallT, 0, rotY, 0)
				}

				// Dark stone embrasure reveal frame + crosslet oillet sill & iron grille bar.
				outX := nx * (apothem + 0.008)
				outZ := nz * (apothem + 0.008)
				darkStone.addRotatedBox(outX, slitY-slitH*0.5-0.02, outZ, slitW+0.12, 0.045, 0.05, 0, rotY, 0)
				darkStone.addRotatedBox(outX, slitY+slitH*0.5+0.02, outZ, slitW+0.12, 0.045, 0.05, 0, rotY, 0)
				iron.addCylinder(cx, slitY-slitH*0.5, cz, 0.009, 0.009, slitH, 6, true, true)
			}
		}

		// Corner ashlar quoin stones along vertical edges with deterministic relief.
		qAng := rotY + math.Pi/6.0
		qx := math.Sin(qAng) * (rad - 0.02)
		qz := math.Cos(qAng) * (rad - 0.02)
		quoinCount := 6
		qH := bodyH / float64(quoinCount)
		for q := 0; q < quoinCount; q++ {
			jitter := rng.rangeF(-0.006, 0.012)
			qw := 0.14
			if q%2 == 1 {
				qw = 0.18
			}
			stone.addRotatedBox(qx, bodyBot+(float64(q)+0.5)*qH, qz, qw+jitter, qH*0.86, 0.12+jitter, 0, qAng, 0)
		}
	}

	// 3. Upper machicolated cornice ring + dentil corbels beneath the eaves.
	darkStone.addCylinder(0, bodyTop, 0, rad*0.99, rad*1.08, corniceH*0.48, 6, true, true)
	stone.addCylinder(0, bodyTop+corniceH*0.48, 0, rad*1.08, rad*1.12, corniceH*0.52, 6, true, true)
	for i := 0; i < 12; i++ {
		ang := float64(i) * math.Pi / 6.0
		dx := math.Sin(ang) * (rad * 1.03)
		dz := math.Cos(ang) * (rad * 1.03)
		darkStone.addRotatedBox(dx, bodyTop+corniceH*0.25, dz, 0.075, corniceH*0.48, 0.085, 0, ang, 0)
	}

	// 4. Steep conical slate turret roof with overhanging eaves, ridge ribs & iron finial.
	roofR := rad * 1.24
	slate.addCylinder(0, corniceTop-0.02, 0, roofR, 0.02, roofH+0.02, 12, true, false)
	// Six raised slate hip ribs running from eave corners to apex.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		p0 := msnbV3(math.Sin(ang)*(roofR-0.02), corniceTop, math.Cos(ang)*(roofR-0.02))
		p1 := msnbV3(0, roofApex, 0)
		darkStone.addCylinderAlong(p0, p1, 0.024, 0.012, 6, true, true)
	}
	// Wrought-iron spire finial with brass orb at peak.
	iron.addCylinder(0, roofApex-0.02, 0, 0.048, 0.028, finialH*0.24, 8, true, true)
	gold.addSphere(0, roofApex+finialH*0.34, 0, 0.044, 0.044, 0.044, 8, 10)
	iron.addCylinder(0, roofApex+finialH*0.42, 0, 0.016, 0.003, finialH*0.58, 8, true, false)

	// 5. Forged iron wall torch sconce beside the front entrance alcove (when detail=true or lit=true).
	if detail || lit {
		tx := faceW*0.5 - 0.08
		ty := bodyBot + bodyH*0.58
		tz := apothem + 0.01
		// Wall mounting plate & horizontal bracket arm
		iron.addBox(tx, ty, tz, 0.07, 0.18, 0.024)
		iron.addCylinderAlong(msnbV3(tx, ty, tz+0.01), msnbV3(tx+0.02, ty+0.04, tz+0.13), 0.014, 0.012, 8, true, true)
		// Angled iron torch handle & ember basket cup
		tBot := msnbV3(tx+0.01, ty-0.12, tz+0.07)
		tTop := msnbV3(tx+0.04, ty+0.15, tz+0.19)
		iron.addCylinderAlong(tBot, tTop, 0.014, 0.024, 8, true, true)
		iron.addCylinder(float64(tTop.X), float64(tTop.Y)-0.02, float64(tTop.Z), 0.026, 0.052, 0.065, 8, true, true)
		// Flame / charred ember crown
		glow.addSphere(float64(tTop.X), float64(tTop.Y)+0.085, float64(tTop.Z), 0.042, 0.072, 0.042, 8, 10)
		if lit {
			glow.addCylinder(float64(tTop.X), float64(tTop.Y)+0.12, float64(tTop.Z), 0.032, 0.002, 0.095, 8, false, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Build & Export Pipeline
// -----------------------------------------------------------------------------

func msnbBuild(opts msnbOptions) (*scenemodel.Built, msnbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msnbDefaultStyle
	}
	if !msnbValidStyle(style) {
		return nil, msnbReport{}, fmt.Errorf("gen mesh guardbooth: invalid style %q", style)
	}

	defW, defD, defH := msnbDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if w < msnbMinDim || w > msnbMaxDim || d < msnbMinDim || d > msnbMaxDim || h < msnbMinDim || h > msnbMaxDim {
		return nil, msnbReport{}, fmt.Errorf("gen mesh guardbooth: dimensions must be in [%v, %v]", msnbMinDim, msnbMaxDim)
	}

	rng := msnbNewRNG(opts.Seed)
	builder := msnbNewBuilder()

	switch style {
	case "royal":
		msnbBuildRoyal(builder, w, d, h, opts.Lit, opts.Detail, rng)
	case "military":
		msnbBuildMilitary(builder, w, d, h, opts.Lit, opts.Detail, rng)
	case "stone":
		msnbBuildStone(builder, w, d, h, opts.Lit, opts.Detail, rng)
	}

	// Ground mesh cleanly at y = 0.
	minY := math.Inf(1)
	for _, name := range builder.order {
		e := builder.entries[name]
		for _, v := range e.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		yOff := float32(minY)
		for _, name := range builder.order {
			e := builder.entries[name]
			for i := range e.sub.positions {
				e.sub.positions[i].Y -= yOff
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(builder.order))
	matNames := make([]string, 0, len(builder.order))
	for _, name := range builder.order {
		e := builder.entries[name]
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        e.name,
			DoubleSided: e.name == "enamel_red" || e.name == "enamel_white", // seen from both sides
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1,
			},
			Emissive: math3d.Vec3{
				X: e.spec.emissive[0],
				Y: e.spec.emissive[1],
				Z: e.spec.emissive[2],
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
	node := scene3d.NewNode("sentrybox")
	if err := root.AddChild(node); err != nil {
		return nil, msnbReport{}, fmt.Errorf("gen mesh guardbooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sentrybox": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sentrybox",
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

	rep := msnbReport{
		Style:     style,
		Width:     msnbRound5(w),
		Depth:     msnbRound5(d),
		Height:    msnbRound5(h),
		Lit:       opts.Lit,
		Detail:    opts.Detail,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msnbCleanVec3(bMin),
		BoundsMax: msnbCleanVec3(bMax),
	}
	return built, rep, nil
}

func msnbRound5(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e5) / 1e5
}

func msnbCleanVec3(v [3]float64) [3]float64 {
	for i := 0; i < 3; i++ {
		v[i] = msnbRound5(v[i])
	}
	return v
}

func msnbWriteGLB(outPath string, opts msnbOptions) (msnbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msnbReport{}, errors.New("gen mesh guardbooth: output path is required")
	}

	built, rep, err := msnbBuild(opts)
	if err != nil {
		return msnbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msnbReport{}, fmt.Errorf("gen mesh guardbooth: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msnbReport{}, fmt.Errorf("gen mesh guardbooth: mkdir: %w", err)
	}
	if err := msnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return msnbReport{}, fmt.Errorf("gen mesh guardbooth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshguardbooth-*.tmp")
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
