package meshro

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

const (
	mrvrDefaultStyle    = "science"
	mrvrDefaultWidth    = 2.2
	mrvrDefaultDepth    = 3.0
	mrvrDefaultHeight   = 2.1
	mrvrDefaultSegments = 18
	mrvrDefaultSeed     = int64(1)
	mrvrMinSegments     = 8
	mrvrMaxSegments     = 48
)

var MeshroverCommand = &clikit.Command{
	Name:    "meshrover",
	Summary: "Generate procedural planetary Mars/lunar exploration rover, pressurized buggy, and mining rover GLBs (science, buggy, mining)",
	Define:  mrvrDefine,
}

type mrvrOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	segments int
	seed     int64
}

type mrvrReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrvrResult struct {
	clikit.Result
	mrvrReport
}

func mrvrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrvrDefaultStyle, "rover `style`: science, buggy, or mining")
	fs.Float64Var(&width, "width", mrvrDefaultWidth, "overall rover track `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mrvrDefaultDepth, "overall rover chassis `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mrvrDefaultHeight, "overall rover `height` in meters (> 0)")
	fs.IntVar(&segments, "segments", mrvrDefaultSegments, "radial wheel and cylinder `segments` (8..48)")
	fs.Int64Var(&seed, "seed", mrvrDefaultSeed, "deterministic PRNG `seed` for surface detail and ore variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rover takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rover needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "science", "buggy", "mining":
		default:
			return clikit.Usagef("-style must be science, buggy, or mining, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if segments < mrvrMinSegments || segments > mrvrMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mrvrMinSegments, mrvrMaxSegments, segments)
		}

		opts := mrvrOptions{
			style:    style,
			width:    width,
			depth:    depth,
			height:   height,
			segments: segments,
			seed:     seed,
		}

		rep, err := mrvrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrvrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrover"},
			mrvrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.2f, d=%.2f, h=%.2f, segs=%d, seed=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Segments, rep.Seed,
				rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Math & deterministic PRNG helpers
// ---------------------------------------------------------------------------

type mrvrVec3 struct {
	x, y, z float64
}

func mrvrAdd(a, b mrvrVec3) mrvrVec3           { return mrvrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mrvrSub(a, b mrvrVec3) mrvrVec3           { return mrvrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mrvrScale(a mrvrVec3, s float64) mrvrVec3 { return mrvrVec3{a.x * s, a.y * s, a.z * s} }
func mrvrDot(a, b mrvrVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrvrCross(a, b mrvrVec3) mrvrVec3 {
	return mrvrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrvrLen(a mrvrVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mrvrNorm(a mrvrVec3) mrvrVec3 {
	l := mrvrLen(a)
	if l < 1e-12 {
		return mrvrVec3{0, 1, 0}
	}
	return mrvrVec3{a.x / l, a.y / l, a.z / l}
}

func mrvrBasis(dir mrvrVec3) (mrvrVec3, mrvrVec3, mrvrVec3) {
	fwd := mrvrNorm(dir)
	up := mrvrVec3{0, 1, 0}
	if math.Abs(mrvrDot(fwd, up)) > 0.96 {
		up = mrvrVec3{1, 0, 0}
	}
	right := mrvrNorm(mrvrCross(up, fwd))
	orthoUp := mrvrNorm(mrvrCross(fwd, right))
	return right, orthoUp, fwd
}

type mrvrRNG struct {
	state uint64
}

func mrvrNewRNG(seed int64) *mrvrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mrvrRNG{state: s}
}

func (r *mrvrRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mrvrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mrvrRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ---------------------------------------------------------------------------
// Mesh builder & primitives
// ---------------------------------------------------------------------------

type mrvrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrvrSubmesh) addVert(p, n mrvrVec3, u, v float64) uint32 {
	nn := mrvrNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mrvrSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrvrSubmesh) addQuad(p0, p1, p2, p3 mrvrVec3, uScale, vScale float64) {
	n := mrvrNorm(mrvrCross(mrvrSub(p1, p0), mrvrSub(p2, p0)))
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, uScale, 0)
	i2 := s.addVert(p2, n, uScale, vScale)
	i3 := s.addVert(p3, n, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// mrvrAddBox adds an axis-aligned box centered at c with full dimensions (dx, dy, dz).
func mrvrAddBox(s *mrvrSubmesh, c mrvrVec3, dx, dy, dz float64) {
	hx, hy, hz := dx*0.5, dy*0.5, dz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z front
	s.addQuad(mrvrVec3{x0, y0, z1}, mrvrVec3{x1, y0, z1}, mrvrVec3{x1, y1, z1}, mrvrVec3{x0, y1, z1}, dx, dy)
	// -Z back
	s.addQuad(mrvrVec3{x1, y0, z0}, mrvrVec3{x0, y0, z0}, mrvrVec3{x0, y1, z0}, mrvrVec3{x1, y1, z0}, dx, dy)
	// +X right
	s.addQuad(mrvrVec3{x1, y0, z1}, mrvrVec3{x1, y0, z0}, mrvrVec3{x1, y1, z0}, mrvrVec3{x1, y1, z1}, dz, dy)
	// -X left
	s.addQuad(mrvrVec3{x0, y0, z0}, mrvrVec3{x0, y0, z1}, mrvrVec3{x0, y1, z1}, mrvrVec3{x0, y1, z0}, dz, dy)
	// +Y top
	s.addQuad(mrvrVec3{x0, y1, z1}, mrvrVec3{x1, y1, z1}, mrvrVec3{x1, y1, z0}, mrvrVec3{x0, y1, z0}, dx, dz)
	// -Y bottom
	s.addQuad(mrvrVec3{x0, y0, z0}, mrvrVec3{x1, y0, z0}, mrvrVec3{x1, y0, z1}, mrvrVec3{x0, y0, z1}, dx, dz)
}

// mrvrAddTrapezoidBox adds a box whose top face is inset along X and Z, ideal for faceted rover hulls.
func mrvrAddTrapezoidBox(s *mrvrSubmesh, c mrvrVec3, bx, bz, tx, tz, h float64) {
	y0, y1 := c.y-h*0.5, c.y+h*0.5
	b0 := mrvrVec3{c.x - bx*0.5, y0, c.z + bz*0.5}
	b1 := mrvrVec3{c.x + bx*0.5, y0, c.z + bz*0.5}
	b2 := mrvrVec3{c.x + bx*0.5, y0, c.z - bz*0.5}
	b3 := mrvrVec3{c.x - bx*0.5, y0, c.z - bz*0.5}

	t0 := mrvrVec3{c.x - tx*0.5, y1, c.z + tz*0.5}
	t1 := mrvrVec3{c.x + tx*0.5, y1, c.z + tz*0.5}
	t2 := mrvrVec3{c.x + tx*0.5, y1, c.z - tz*0.5}
	t3 := mrvrVec3{c.x - tx*0.5, y1, c.z - tz*0.5}

	s.addQuad(b0, b1, t1, t0, bx, h)
	s.addQuad(b2, b3, t3, t2, bx, h)
	s.addQuad(b1, b2, t2, t1, bz, h)
	s.addQuad(b3, b0, t0, t3, bz, h)
	s.addQuad(t0, t1, t2, t3, tx, tz)
	s.addQuad(b3, b2, b1, b0, bx, bz)
}

// mrvrAddBeam adds a rectangular strut connecting p0 to p1 with thickness (w, t).
func mrvrAddBeam(s *mrvrSubmesh, p0, p1 mrvrVec3, w, t float64) {
	d := mrvrSub(p1, p0)
	length := mrvrLen(d)
	if length < 1e-6 {
		return
	}
	right, up, _ := mrvrBasis(d)
	hw := mrvrScale(right, w*0.5)
	ht := mrvrScale(up, t*0.5)

	a0 := mrvrAdd(mrvrSub(p0, hw), mrvrScale(ht, -1))
	a1 := mrvrAdd(mrvrAdd(p0, hw), mrvrScale(ht, -1))
	a2 := mrvrAdd(mrvrAdd(p0, hw), ht)
	a3 := mrvrAdd(mrvrSub(p0, hw), ht)

	b0 := mrvrAdd(mrvrSub(p1, hw), mrvrScale(ht, -1))
	b1 := mrvrAdd(mrvrAdd(p1, hw), mrvrScale(ht, -1))
	b2 := mrvrAdd(mrvrAdd(p1, hw), ht)
	b3 := mrvrAdd(mrvrSub(p1, hw), ht)

	// Four sides
	s.addQuad(a0, a1, b1, b0, w, length)
	s.addQuad(a1, a2, b2, b1, t, length)
	s.addQuad(a2, a3, b3, b2, w, length)
	s.addQuad(a3, a0, b0, b3, t, length)
	// Caps
	s.addQuad(a3, a2, a1, a0, w, t)
	s.addQuad(b0, b1, b2, b3, w, t)
}

// mrvrAddFrustum adds a capped cylinder or tapered frustum from p0 (r0) to p1 (r1).
func mrvrAddFrustum(s *mrvrSubmesh, p0, p1 mrvrVec3, r0, r1 float64, segs int) {
	d := mrvrSub(p1, p0)
	length := mrvrLen(d)
	if length < 1e-6 || segs < 3 {
		return
	}
	right, up, axis := mrvrBasis(d)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mrvrAdd(mrvrScale(right, ca), mrvrScale(up, sa))
		n := mrvrNorm(mrvrAdd(radial, mrvrScale(axis, slope)))

		v0 := mrvrAdd(p0, mrvrScale(radial, r0))
		v1 := mrvrAdd(p1, mrvrScale(radial, r1))
		ring0[i] = s.addVert(v0, n, u, 0)
		ring1[i] = s.addVert(v1, n, u, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// Bottom cap at p0 (normal -axis)
	if r0 > 1e-6 {
		nBot := mrvrScale(axis, -1)
		cIdx := s.addVert(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrvrAdd(mrvrScale(right, ca), mrvrScale(up, sa))
			capRing[i] = s.addVert(mrvrAdd(p0, mrvrScale(radial, r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	// Top cap at p1 (normal +axis)
	if r1 > 1e-6 {
		nTop := axis
		cIdx := s.addVert(p1, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mrvrAdd(mrvrScale(right, ca), mrvrScale(up, sa))
			capRing[i] = s.addVert(mrvrAdd(p1, mrvrScale(radial, r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mrvrAddEllipsoid adds a full or dome ellipsoid centered at c with radii (rx, ry, rz).
// If halfTop is true, only the upper hemisphere (y >= c.y) is generated.
func mrvrAddEllipsoid(s *mrvrSubmesh, c mrvrVec3, rx, ry, rz float64, segs, rings int, halfTop bool) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	latStart := -math.Pi * 0.5
	if halfTop {
		latStart = 0
	}
	latEnd := math.Pi * 0.5

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		lat := latStart + (latEnd-latStart)*v
		cl, sl := math.Cos(lat), math.Sin(lat)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			lon := u * 2 * math.Pi
			ca, sa := math.Cos(lon), math.Sin(lon)
			nx, ny, nz := cl*ca, sl, cl*sa
			p := mrvrVec3{c.x + rx*nx, c.y + ry*ny, c.z + rz*nz}
			n := mrvrNorm(mrvrVec3{nx / math.Max(rx, 1e-5), ny / math.Max(ry, 1e-5), nz / math.Max(rz, 1e-5)})
			row[i] = s.addVert(p, n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r][i+1]
			cIdx := grid[r+1][i+1]
			d := grid[r+1][i]
			s.addTri(a, cIdx, b)
			s.addTri(a, d, cIdx)
		}
	}
}

// mrvrAddDish adds a parabolic high-gain dish centered at base, aiming along dir.
func mrvrAddDish(s *mrvrSubmesh, base, dir mrvrVec3, radius, depth float64, segs int) {
	right, up, axis := mrvrBasis(dir)
	rings := 5
	thickness := radius * 0.05

	// Front concave surface and back convex surface
	for side := 0; side < 2; side++ {
		grid := make([][]uint32, rings+1)
		for r := 0; r <= rings; r++ {
			t := float64(r) / float64(rings)
			rad := radius * t
			zOff := depth * t * t
			if side == 1 {
				zOff -= thickness
			}
			row := make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				u := float64(i) / float64(segs)
				ang := u * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := mrvrAdd(mrvrScale(right, ca), mrvrScale(up, sa))
				p := mrvrAdd(mrvrAdd(base, mrvrScale(radial, rad)), mrvrScale(axis, zOff))
				slope := 2 * depth * t / math.Max(radius, 1e-5)
				n := mrvrNorm(mrvrSub(axis, mrvrScale(radial, slope)))
				if side == 1 {
					n = mrvrScale(n, -1)
				}
				row[i] = s.addVert(p, n, u, t)
			}
			grid[r] = row
		}
		for r := 0; r < rings; r++ {
			for i := 0; i < segs; i++ {
				a := grid[r][i]
				b := grid[r][i+1]
				cIdx := grid[r+1][i+1]
				d := grid[r+1][i]
				if side == 0 {
					s.addTri(a, cIdx, b)
					s.addTri(a, d, cIdx)
				} else {
					s.addTri(a, b, cIdx)
					s.addTri(a, cIdx, d)
				}
			}
		}
	}

	// Rim ring closing front and back edges
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		r0 := mrvrAdd(mrvrScale(right, math.Cos(a0)), mrvrScale(up, math.Sin(a0)))
		r1 := mrvrAdd(mrvrScale(right, math.Cos(a1)), mrvrScale(up, math.Sin(a1)))
		p0f := mrvrAdd(mrvrAdd(base, mrvrScale(r0, radius)), mrvrScale(axis, depth))
		p1f := mrvrAdd(mrvrAdd(base, mrvrScale(r1, radius)), mrvrScale(axis, depth))
		p0b := mrvrAdd(mrvrAdd(base, mrvrScale(r0, radius)), mrvrScale(axis, depth-thickness))
		p1b := mrvrAdd(mrvrAdd(base, mrvrScale(r1, radius)), mrvrScale(axis, depth-thickness))
		s.addQuad(p0b, p1b, p1f, p0f, 0.2, thickness)
	}
}

// mrvrAddWheel adds a detailed planetary rover wheel with outer tire, grouser cleats, rim, hub, and spokes.
// Wheel axle runs along X; center is at c; radius is outer radius (including cleats).
func mrvrAddWheel(tread, rim, hub *mrvrSubmesh, c mrvrVec3, radius, width float64, segs, cleats int) {
	cleatH := radius * 0.065
	tireR := radius - cleatH
	pL := mrvrVec3{c.x - width*0.5, c.y, c.z}
	pR := mrvrVec3{c.x + width*0.5, c.y, c.z}

	// Outer tire drum
	mrvrAddFrustum(tread, pL, pR, tireR, tireR, segs)

	// Grouser / chevron tread cleats around the circumference
	cleatW := width * 0.94
	cleatThick := (2 * math.Pi * tireR / float64(cleats)) * 0.34
	for i := 0; i < cleats; i++ {
		ang := float64(i) / float64(cleats) * 2 * math.Pi
		cy := math.Sin(ang)
		cz := math.Cos(ang)
		pIn := mrvrVec3{c.x, c.y + cy*(tireR-cleatH*0.2), c.z + cz*(tireR-cleatH*0.2)}
		pOut := mrvrVec3{c.x, c.y + cy*radius, c.z + cz*radius}
		mrvrAddBeam(tread, pIn, pOut, cleatThick, cleatW)
	}

	// Inner metallic wheel rim protruding slightly on both sides
	rimR := tireR * 0.68
	mrvrAddFrustum(rim, mrvrVec3{c.x - width*0.52, c.y, c.z}, mrvrVec3{c.x + width*0.52, c.y, c.z}, rimR, rimR, segs)

	// Central hub cap
	hubR := tireR * 0.30
	mrvrAddFrustum(hub, mrvrVec3{c.x - width*0.58, c.y, c.z}, mrvrVec3{c.x + width*0.58, c.y, c.z}, hubR, hubR, segs)

	// 5 structural spokes on both outer and inner faces
	for _, side := range []float64{-1, 1} {
		xFace := c.x + side*(width*0.52)
		for k := 0; k < 5; k++ {
			ang := float64(k)/5.0*2*math.Pi + 0.2
			p0 := mrvrVec3{xFace, c.y + math.Sin(ang)*hubR*0.7, c.z + math.Cos(ang)*hubR*0.7}
			p1 := mrvrVec3{xFace, c.y + math.Sin(ang)*rimR*0.95, c.z + math.Cos(ang)*rimR*0.95}
			mrvrAddBeam(hub, p0, p1, tireR*0.08, width*0.07)
		}
	}
}

// mrvrAddRock adds a deterministic faceted regolith/ore chunk.
func mrvrAddRock(s *mrvrSubmesh, c mrvrVec3, rx, ry, rz float64, rng *mrvrRNG) {
	segs := 7
	rings := 4
	grid := make([][]mrvrVec3, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		lat := -math.Pi*0.5 + math.Pi*v
		cl, sl := math.Cos(lat), math.Sin(lat)
		row := make([]mrvrVec3, segs)
		for i := 0; i < segs; i++ {
			lon := float64(i) / float64(segs) * 2 * math.Pi
			jitter := rng.rangeFloat(0.76, 1.18)
			if r == 0 || r == rings {
				jitter = 0.92
			}
			row[i] = mrvrVec3{
				x: c.x + rx*cl*math.Cos(lon)*jitter,
				y: c.y + ry*sl*jitter,
				z: c.z + rz*cl*math.Sin(lon)*jitter,
			}
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			p0 := grid[r][i]
			p1 := grid[r][ni]
			p2 := grid[r+1][ni]
			p3 := grid[r+1][i]
			s.addQuad(p0, p3, p2, p1, 0.5, 0.5)
		}
	}
}

// ---------------------------------------------------------------------------
// Material buckets
// ---------------------------------------------------------------------------

type mrvrMaterials struct {
	titaniumHull     *mrvrSubmesh
	foilGold         *mrvrSubmesh
	chassisDark      *mrvrSubmesh
	rubberTread      *mrvrSubmesh
	canopyTinted     *mrvrSubmesh
	solarPanel       *mrvrSubmesh
	industrialYellow *mrvrSubmesh
	chromeSteel      *mrvrSubmesh
	regolithOre      *mrvrSubmesh
	lightEmissive    *mrvrSubmesh
	beaconAmber      *mrvrSubmesh
}

func mrvrNewMaterials() *mrvrMaterials {
	return &mrvrMaterials{
		titaniumHull:     &mrvrSubmesh{},
		foilGold:         &mrvrSubmesh{},
		chassisDark:      &mrvrSubmesh{},
		rubberTread:      &mrvrSubmesh{},
		canopyTinted:     &mrvrSubmesh{},
		solarPanel:       &mrvrSubmesh{},
		industrialYellow: &mrvrSubmesh{},
		chromeSteel:      &mrvrSubmesh{},
		regolithOre:      &mrvrSubmesh{},
		lightEmissive:    &mrvrSubmesh{},
		beaconAmber:      &mrvrSubmesh{},
	}
}

func (m *mrvrMaterials) allSubmeshes() []*mrvrSubmesh {
	return []*mrvrSubmesh{
		m.titaniumHull,
		m.foilGold,
		m.chassisDark,
		m.rubberTread,
		m.canopyTinted,
		m.solarPanel,
		m.industrialYellow,
		m.chromeSteel,
		m.regolithOre,
		m.lightEmissive,
		m.beaconAmber,
	}
}

// ---------------------------------------------------------------------------
// Style 1: Science — 6-wheel Mars Exploration Rover
// ---------------------------------------------------------------------------

func mrvrBuildScience(m *mrvrMaterials, opts mrvrOptions, rng *mrvrRNG) {
	segs := opts.segments
	w := opts.width
	d := opts.depth
	h := opts.height

	wheelR := math.Min(h*0.145, d*0.105)
	wheelW := math.Min(w*0.16, wheelR*0.92)
	trackX := w*0.5 - wheelW*0.5

	// 6 wheels along Z: front, mid, rear
	zFront := d * 0.36
	zMid := -d * 0.02
	zRear := -d * 0.36
	wheelZs := []float64{zFront, zMid, zRear}

	for _, side := range []float64{-1, 1} {
		wx := side * trackX
		for _, wz := range wheelZs {
			mrvrAddWheel(m.rubberTread, m.titaniumHull, m.chassisDark, mrvrVec3{wx, wheelR, wz}, wheelR, wheelW, segs, 12)
		}

		// Rocker-bogie suspension linkage
		strutR := wheelR * 0.14
		bogiePivot := mrvrVec3{side * (trackX * 0.80), wheelR * 2.15, (zMid + zRear) * 0.5}
		rockerPivot := mrvrVec3{side * (trackX * 0.64), wheelR * 2.55, zFront * 0.18}
		frontKnee := mrvrVec3{side * (trackX * 0.86), wheelR * 2.10, zFront * 0.88}

		// Vertical wheel steering forks
		for _, wz := range wheelZs {
			forkTopY := wheelR * 1.65
			mrvrAddFrustum(m.chromeSteel, mrvrVec3{wx, wheelR, wz}, mrvrVec3{wx, forkTopY, wz}, strutR*0.85, strutR*0.85, 8)
			mrvrAddFrustum(m.chassisDark, mrvrVec3{wx, forkTopY - strutR, wz}, mrvrVec3{wx, forkTopY + strutR*1.2, wz}, strutR*1.45, strutR*1.45, 8)
		}

		// Bogie arm connecting mid & rear wheel forks to bogiePivot
		mrvrAddBeam(m.chassisDark, mrvrVec3{wx, wheelR * 1.65, zMid}, bogiePivot, strutR*1.5, strutR*1.5)
		mrvrAddBeam(m.chassisDark, mrvrVec3{wx, wheelR * 1.65, zRear}, bogiePivot, strutR*1.5, strutR*1.5)
		// Rocker arm connecting front knee to rockerPivot and down to bogiePivot
		mrvrAddBeam(m.chassisDark, mrvrVec3{wx, wheelR * 1.65, zFront}, frontKnee, strutR*1.6, strutR*1.6)
		mrvrAddBeam(m.chassisDark, frontKnee, rockerPivot, strutR*1.7, strutR*1.7)
		mrvrAddBeam(m.chassisDark, rockerPivot, bogiePivot, strutR*1.6, strutR*1.6)

		// Pivot joints
		mrvrAddFrustum(m.foilGold, mrvrVec3{bogiePivot.x - strutR, bogiePivot.y, bogiePivot.z}, mrvrVec3{bogiePivot.x + strutR, bogiePivot.y, bogiePivot.z}, strutR*1.6, strutR*1.6, 10)
		mrvrAddFrustum(m.foilGold, mrvrVec3{rockerPivot.x - strutR*1.2, rockerPivot.y, rockerPivot.z}, mrvrVec3{rockerPivot.x + strutR*1.2, rockerPivot.y, rockerPivot.z}, strutR*1.8, strutR*1.8, 10)
	}

	// Main Warm Electronics Box (WEB) chassis
	hullW := w * 0.56
	hullD := d * 0.62
	hullH := h * 0.24
	hullY := wheelR*2.35 + hullH*0.5

	// Main titanium upper body
	mrvrAddTrapezoidBox(m.titaniumHull, mrvrVec3{0, hullY, -d * 0.02}, hullW, hullD, hullW*0.92, hullD*0.90, hullH)
	// Gold thermal foil belly pan & side blankets
	mrvrAddBox(m.foilGold, mrvrVec3{0, hullY - hullH*0.52, -d * 0.02}, hullW*0.86, hullH*0.14, hullD*0.88)
	for _, side := range []float64{-1, 1} {
		mrvrAddBox(m.foilGold, mrvrVec3{side * (hullW * 0.49), hullY - hullH*0.05, -d * 0.02}, hullW*0.04, hullH*0.62, hullD*0.64)
	}

	// Top deck plate & differential bar
	deckY := hullY + hullH*0.5
	mrvrAddBox(m.chassisDark, mrvrVec3{0, deckY + hullH*0.05, -d * 0.02}, hullW*0.96, hullH*0.10, hullD*0.94)
	// Differential crossbar across top deck
	mrvrAddBeam(m.chromeSteel, mrvrVec3{-hullW * 0.56, deckY + hullH*0.16, d * 0.04}, mrvrVec3{hullW * 0.56, deckY + hullH*0.16, d * 0.04}, hullW*0.045, hullW*0.045)
	mrvrAddFrustum(m.chassisDark, mrvrVec3{0, deckY + hullH*0.08, d * 0.04}, mrvrVec3{0, deckY + hullH*0.24, d * 0.04}, hullW*0.06, hullW*0.06, 10)

	// Side solar / radiator trim panels flanking the upper deck
	for _, side := range []float64{-1, 1} {
		px := side * (hullW * 0.56)
		mrvrAddBox(m.solarPanel, mrvrVec3{px, deckY + hullH*0.04, -d * 0.08}, hullW*0.18, hullH*0.06, hullD*0.52)
		mrvrAddBox(m.chassisDark, mrvrVec3{px, deckY + hullH*0.01, -d * 0.08}, hullW*0.20, hullH*0.03, hullD*0.55)
	}

	// Remote Sensing Mast (MastCam + ChemCam head)
	mastBase := mrvrVec3{hullW * 0.22, deckY + hullH*0.08, hullD * 0.26}
	mastTopY := h - hullH*0.16
	if mastTopY < deckY+h*0.25 {
		mastTopY = deckY + h*0.25
	}
	mastTop := mrvrVec3{mastBase.x, mastTopY, mastBase.z}
	mastR := math.Min(w, d) * 0.028
	mrvrAddFrustum(m.titaniumHull, mastBase, mastTop, mastR*1.25, mastR, 12)
	// Mast collar rings
	mrvrAddFrustum(m.foilGold, mrvrVec3{mastBase.x, mastBase.y, mastBase.z}, mrvrVec3{mastBase.x, mastBase.y + mastR*2.2, mastBase.z}, mastR*1.8, mastR*1.6, 12)
	mrvrAddFrustum(m.chassisDark, mrvrVec3{mastTop.x, mastTop.y - mastR*1.8, mastTop.z}, mrvrVec3{mastTop.x, mastTop.y + mastR*0.6, mastTop.z}, mastR*1.6, mastR*1.6, 12)

	// MastCam head box
	headW := hullW * 0.34
	headH := hullH * 0.32
	headD := hullD * 0.14
	headC := mrvrVec3{mastTop.x, mastTop.y + headH*0.55, mastTop.z + headD*0.1}
	mrvrAddBox(m.titaniumHull, headC, headW, headH, headD)
	mrvrAddBox(m.chassisDark, mrvrVec3{headC.x, headC.y, headC.z + headD*0.48}, headW*0.86, headH*0.72, headD*0.10)
	// Central ChemCam cyclops lens & stereo NavCam lenses
	mrvrAddFrustum(m.chromeSteel, mrvrVec3{headC.x, headC.y, headC.z + headD*0.46}, mrvrVec3{headC.x, headC.y, headC.z + headD*0.66}, headH*0.28, headH*0.24, 14)
	mrvrAddFrustum(m.lightEmissive, mrvrVec3{headC.x, headC.y, headC.z + headD*0.64}, mrvrVec3{headC.x, headC.y, headC.z + headD*0.69}, headH*0.20, headH*0.18, 14)
	for _, side := range []float64{-1, 1} {
		lx := headC.x + side*headW*0.32
		mrvrAddFrustum(m.lightEmissive, mrvrVec3{lx, headC.y + headH*0.08, headC.z + headD*0.50}, mrvrVec3{lx, headC.y + headH*0.08, headC.z + headD*0.58}, headH*0.11, headH*0.10, 10)
	}

	// High-Gain Dish Antenna on rear-left deck
	dishPedestal := mrvrVec3{-hullW * 0.28, deckY + hullH*0.08, -hullD * 0.24}
	dishPivot := mrvrVec3{dishPedestal.x, deckY + hullH*0.48, dishPedestal.z}
	mrvrAddFrustum(m.chassisDark, dishPedestal, dishPivot, mastR*0.9, mastR*0.7, 10)
	dishAim := mrvrNorm(mrvrVec3{-0.25 + rng.rangeFloat(-0.08, 0.08), 0.85, -0.35})
	dishR := math.Min(w, d) * 0.14
	mrvrAddDish(m.titaniumHull, dishPivot, dishAim, dishR, dishR*0.24, segs)
	// Feed horn spike
	feedTip := mrvrAdd(dishPivot, mrvrScale(dishAim, dishR*0.52))
	mrvrAddFrustum(m.foilGold, dishPivot, feedTip, dishR*0.07, dishR*0.03, 8)
	mrvrAddFrustum(m.chassisDark, feedTip, mrvrAdd(feedTip, mrvrScale(dishAim, dishR*0.12)), dishR*0.12, dishR*0.09, 8)

	// UHF omnidirectional whip antenna on rear-right deck
	uhfBase := mrvrVec3{hullW * 0.30, deckY + hullH*0.08, -hullD * 0.32}
	uhfTop := mrvrVec3{uhfBase.x, deckY + h*0.30, uhfBase.z}
	mrvrAddFrustum(m.chromeSteel, uhfBase, uhfTop, mastR*0.42, mastR*0.24, 8)
	mrvrAddEllipsoid(m.beaconAmber, uhfTop, mastR*0.75, mastR*0.75, mastR*0.75, 8, 4, false)

	// Rear MMRTG nuclear power generator angled upward with 8 cooling fins
	rtgBase := mrvrVec3{0, hullY + hullH*0.06, -hullD*0.50 - d*0.02}
	rtgDir := mrvrNorm(mrvrVec3{0, 0.48, -0.88})
	rtgLen := d * 0.22
	rtgR := hullH * 0.24
	rtgTip := mrvrAdd(rtgBase, mrvrScale(rtgDir, rtgLen))
	mrvrAddFrustum(m.chassisDark, rtgBase, rtgTip, rtgR, rtgR*0.86, 12)
	mrvrAddFrustum(m.foilGold, rtgBase, mrvrAdd(rtgBase, mrvrScale(rtgDir, rtgLen*0.16)), rtgR*1.12, rtgR*1.08, 12)
	rtgRight, rtgUp, _ := mrvrBasis(rtgDir)
	for f := 0; f < 8; f++ {
		ang := float64(f) / 8.0 * 2 * math.Pi
		rad := mrvrAdd(mrvrScale(rtgRight, math.Cos(ang)), mrvrScale(rtgUp, math.Sin(ang)))
		f0 := mrvrAdd(mrvrAdd(rtgBase, mrvrScale(rtgDir, rtgLen*0.18)), mrvrScale(rad, rtgR*1.28))
		f1 := mrvrAdd(mrvrAdd(rtgBase, mrvrScale(rtgDir, rtgLen*0.92)), mrvrScale(rad, rtgR*1.22))
		mrvrAddBeam(m.titaniumHull, f0, f1, rtgR*0.14, rtgR*0.58)
	}

	// Front articulated 5-DOF robotic sampling arm
	armShoulder := mrvrVec3{-hullW * 0.24, hullY + hullH*0.04, hullD*0.48 - d*0.02}
	armElbow := mrvrVec3{-hullW * 0.14, hullY + hullH*0.16, hullD*0.48 + d*0.18}
	armWrist := mrvrVec3{hullW * 0.08, hullY - hullH*0.12, hullD*0.48 + d*0.30}
	armTurret := mrvrVec3{hullW * 0.12, hullY - hullH*0.26, hullD*0.48 + d*0.34}
	armR := mastR * 0.95

	mrvrAddBeam(m.titaniumHull, armShoulder, armElbow, armR*1.6, armR*1.6)
	mrvrAddBeam(m.titaniumHull, armElbow, armWrist, armR*1.4, armR*1.4)
	mrvrAddBeam(m.chromeSteel, armWrist, armTurret, armR*1.2, armR*1.2)
	for _, jt := range []mrvrVec3{armShoulder, armElbow, armWrist} {
		mrvrAddFrustum(m.foilGold, mrvrVec3{jt.x - armR*1.3, jt.y, jt.z}, mrvrVec3{jt.x + armR*1.3, jt.y, jt.z}, armR*1.35, armR*1.35, 10)
	}
	// Coring drill turret at tip of robotic arm
	mrvrAddFrustum(m.chassisDark, mrvrVec3{armTurret.x, armTurret.y + armR*1.6, armTurret.z}, mrvrVec3{armTurret.x, armTurret.y - armR*1.8, armTurret.z}, armR*2.0, armR*1.8, 12)
	mrvrAddFrustum(m.chromeSteel, mrvrVec3{armTurret.x, armTurret.y - armR*1.8, armTurret.z}, mrvrVec3{armTurret.x, armTurret.y - armR*4.2, armTurret.z}, armR*0.65, armR*0.12, 10)
}

// ---------------------------------------------------------------------------
// Style 2: Buggy — Pressurized 4-wheel Lunar/Planetary Crew Buggy
// ---------------------------------------------------------------------------

func mrvrBuildBuggy(m *mrvrMaterials, opts mrvrOptions, rng *mrvrRNG) {
	segs := opts.segments
	w := opts.width
	d := opts.depth
	h := opts.height

	wheelR := math.Min(h*0.20, d*0.145)
	wheelW := math.Min(w*0.20, wheelR*0.95)
	trackX := w*0.5 - wheelW*0.5
	zFront := d * 0.32
	zRear := -d * 0.32

	// 4 large off-road planetary wheels + wishbone suspension + arched fenders
	for _, side := range []float64{-1, 1} {
		wx := side * trackX
		for _, wz := range []float64{zFront, zRear} {
			mrvrAddWheel(m.rubberTread, m.titaniumHull, m.chassisDark, mrvrVec3{wx, wheelR, wz}, wheelR, wheelW, segs, 14)

			// Upper and lower suspension wishbone struts
			hubIn := mrvrVec3{side * (trackX - wheelW*0.55), wheelR, wz}
			frameLo := mrvrVec3{side * (w * 0.22), wheelR * 0.85, wz}
			frameHi := mrvrVec3{side * (w * 0.24), wheelR * 1.48, wz}
			strutR := wheelR * 0.10
			mrvrAddBeam(m.chassisDark, hubIn, frameLo, strutR*1.4, strutR*1.2)
			mrvrAddBeam(m.chromeSteel, mrvrVec3{hubIn.x, hubIn.y + wheelR*0.22, wz}, frameHi, strutR*1.1, strutR*1.1)

			// Arched wheel fender over top of each tire
			fenderY := wheelR * 2.12
			mrvrAddBox(m.titaniumHull, mrvrVec3{wx, fenderY, wz}, wheelW*1.12, wheelR*0.12, wheelR*1.45)
			mrvrAddBox(m.chassisDark, mrvrVec3{wx, fenderY - wheelR*0.16, wz + wheelR*0.86}, wheelW*1.10, wheelR*0.10, wheelR*0.42)
			mrvrAddBox(m.chassisDark, mrvrVec3{wx, fenderY - wheelR*0.16, wz - wheelR*0.86}, wheelW*1.10, wheelR*0.10, wheelR*0.42)
		}
	}

	// Lower armored chassis frame & skid plates
	chassisW := w * 0.56
	chassisD := d * 0.78
	chassisH := h * 0.14
	chassisY := wheelR*1.15 + chassisH*0.5
	mrvrAddTrapezoidBox(m.chassisDark, mrvrVec3{0, chassisY, 0}, chassisW*0.92, chassisD, chassisW, chassisD*0.94, chassisH)
	mrvrAddBox(m.foilGold, mrvrVec3{0, chassisY - chassisH*0.52, 0}, chassisW*0.74, chassisH*0.12, chassisD*0.76)

	// Pressurized cabin lower tub
	tubW := w * 0.64
	tubD := d * 0.56
	tubH := h * 0.24
	tubY := chassisY + chassisH*0.5 + tubH*0.5
	mrvrAddTrapezoidBox(m.titaniumHull, mrvrVec3{0, tubY, d * 0.04}, tubW, tubD, tubW*0.94, tubD*0.88, tubH)

	// Beveled front nose fairing & bumper
	noseD := d * 0.18
	noseC := mrvrVec3{0, tubY - tubH*0.12, d*0.04 + tubD*0.5 + noseD*0.42}
	mrvrAddTrapezoidBox(m.titaniumHull, noseC, tubW*0.86, noseD, tubW*0.72, noseD*0.65, tubH*0.72)
	mrvrAddBox(m.chassisDark, mrvrVec3{0, chassisY + chassisH*0.1, noseC.z + noseD*0.52}, tubW*0.94, chassisH*0.45, noseD*0.20)

	// Twin front floodlight pods
	for _, side := range []float64{-1, 1} {
		lx := side * tubW * 0.30
		ly := noseC.y + tubH*0.10
		lz := noseC.z + noseD*0.46
		mrvrAddFrustum(m.chassisDark, mrvrVec3{lx, ly, lz - 0.06}, mrvrVec3{lx, ly, lz + 0.04}, wheelR*0.24, wheelR*0.22, 12)
		mrvrAddFrustum(m.lightEmissive, mrvrVec3{lx, ly, lz + 0.02}, mrvrVec3{lx, ly, lz + 0.06}, wheelR*0.19, wheelR*0.18, 12)
	}

	// Interior seats and HUD console visible through the tinted bubble canopy
	seatY := tubY + tubH*0.32
	for _, side := range []float64{-1, 1} {
		sx := side * tubW * 0.21
		// Seat cushion and backrest
		mrvrAddBox(m.chassisDark, mrvrVec3{sx, seatY, -d * 0.04}, tubW*0.26, tubH*0.18, tubD*0.22)
		mrvrAddBox(m.chassisDark, mrvrVec3{sx, seatY + tubH*0.42, -d * 0.11}, tubW*0.24, tubH*0.68, tubD*0.07)
	}
	// Center dashboard console & glowing instrument panel
	mrvrAddBox(m.chassisDark, mrvrVec3{0, seatY + tubH*0.20, d * 0.19}, tubW*0.68, tubH*0.36, tubD*0.14)
	mrvrAddBox(m.lightEmissive, mrvrVec3{0, seatY + tubH*0.28, d * 0.15}, tubW*0.34, tubH*0.16, tubD*0.03)

	// Panoramic tinted bubble canopy dome
	canopyBaseY := tubY + tubH*0.46
	canopyRy := math.Max(h-canopyBaseY-h*0.08, h*0.24)
	mrvrAddEllipsoid(m.canopyTinted, mrvrVec3{0, canopyBaseY, d * 0.04}, tubW*0.45, canopyRy, tubD*0.44, segs, 8, true)

	// External tubular roll cage framing the bubble canopy
	cageR := math.Min(w, d) * 0.022
	roofY := canopyBaseY + canopyRy*1.04
	for _, side := range []float64{-1, 1} {
		cx := side * tubW * 0.45
		rx := side * tubW * 0.34
		frontBase := mrvrVec3{cx, canopyBaseY, d*0.04 + tubD*0.44}
		frontTop := mrvrVec3{rx, roofY, d*0.04 + tubD*0.20}
		rearTop := mrvrVec3{rx, roofY, d*0.04 - tubD*0.24}
		rearBase := mrvrVec3{cx, canopyBaseY, d*0.04 - tubD*0.44}

		mrvrAddFrustum(m.chassisDark, frontBase, frontTop, cageR, cageR, 8)
		mrvrAddFrustum(m.chassisDark, frontTop, rearTop, cageR, cageR, 8)
		mrvrAddFrustum(m.chassisDark, rearTop, rearBase, cageR, cageR, 8)
	}
	// Crossbars on roof rack
	mrvrAddFrustum(m.chassisDark, mrvrVec3{-tubW * 0.34, roofY, d*0.04 + tubD*0.20}, mrvrVec3{tubW * 0.34, roofY, d*0.04 + tubD*0.20}, cageR, cageR, 8)
	mrvrAddFrustum(m.chassisDark, mrvrVec3{-tubW * 0.34, roofY, d*0.04 - tubD*0.24}, mrvrVec3{tubW * 0.34, roofY, d*0.04 - tubD*0.24}, cageR, cageR, 8)
	// Roof solar auxiliary strip & lightbar
	mrvrAddBox(m.solarPanel, mrvrVec3{0, roofY + cageR*0.8, d * 0.02}, tubW*0.58, cageR*0.9, tubD*0.32)
	mrvrAddBox(m.lightEmissive, mrvrVec3{0, roofY + cageR*1.1, d*0.04 + tubD*0.22}, tubW*0.44, cageR*1.1, cageR*1.2)

	// Rear pressurized life-support & battery module with gold foil thermal shield
	rearModD := d * 0.24
	rearModZ := d*0.04 - tubD*0.5 - rearModD*0.42
	mrvrAddBox(m.titaniumHull, mrvrVec3{0, tubY + tubH*0.22, rearModZ}, tubW*0.78, tubH*1.15, rearModD)
	mrvrAddBox(m.foilGold, mrvrVec3{0, tubY + tubH*0.22, rearModZ - rearModD*0.51}, tubW*0.64, tubH*0.82, rearModD*0.06)
	// Dual rear oxygen/propellant tanks
	for _, side := range []float64{-1, 1} {
		tx := side * tubW * 0.24
		mrvrAddFrustum(m.chromeSteel, mrvrVec3{tx, tubY - tubH*0.18, rearModZ - rearModD*0.56}, mrvrVec3{tx, tubY + tubH*0.62, rearModZ - rearModD*0.56}, tubW*0.09, tubW*0.09, 12)
	}
	// Rear taillight bar
	mrvrAddBox(m.beaconAmber, mrvrVec3{0, tubY + tubH*0.64, rearModZ - rearModD*0.54}, tubW*0.56, tubH*0.12, rearModD*0.06)

	// Rear comms whip antenna
	antX := tubW * 0.34
	antBase := mrvrVec3{antX, tubY + tubH*0.78, rearModZ}
	antTop := mrvrVec3{antX + rng.rangeFloat(-0.04, 0.04), roofY + h*0.10, rearModZ - 0.05}
	mrvrAddFrustum(m.chromeSteel, antBase, antTop, cageR*0.45, cageR*0.20, 8)
}

// ---------------------------------------------------------------------------
// Style 3: Mining — Heavy 6-wheel Industrial Regolith Extractor Rover
// ---------------------------------------------------------------------------

func mrvrBuildMining(m *mrvrMaterials, opts mrvrOptions, rng *mrvrRNG) {
	segs := opts.segments
	w := opts.width
	d := opts.depth
	h := opts.height

	wheelR := math.Min(h*0.165, d*0.115)
	wheelW := math.Min(w*0.20, wheelR*1.05)
	trackX := w*0.5 - wheelW*0.5
	zFront := d * 0.26
	zMid := -d * 0.04
	zRear := -d * 0.34
	wheelZs := []float64{zFront, zMid, zRear}

	// 6 heavy wide-track mining wheels + bogie beams + industrial mudguards
	for _, side := range []float64{-1, 1} {
		wx := side * trackX
		for _, wz := range wheelZs {
			mrvrAddWheel(m.rubberTread, m.industrialYellow, m.chassisDark, mrvrVec3{wx, wheelR, wz}, wheelR, wheelW, segs, 14)
		}
		// Heavy bogie side rail & vertical hydraulic shock columns
		railX := side * (trackX - wheelW*0.58)
		mrvrAddBeam(m.chassisDark, mrvrVec3{railX, wheelR * 1.15, zFront}, mrvrVec3{railX, wheelR * 1.15, zRear}, wheelR*0.32, wheelR*0.28)
		for _, wz := range wheelZs {
			mrvrAddFrustum(m.chromeSteel, mrvrVec3{railX, wheelR * 1.15, wz}, mrvrVec3{railX, wheelR * 1.95, wz}, wheelR*0.14, wheelR*0.14, 8)
		}
		// Full-length top mudguard skirt
		mrvrAddBox(m.industrialYellow, mrvrVec3{wx, wheelR * 2.15, (zFront + zRear) * 0.5}, wheelW*1.08, wheelR*0.14, (zFront-zRear)+wheelR*1.9)
	}

	// Heavy armored lower chassis bed
	hullW := w * 0.62
	hullD := d * 0.72
	hullH := h * 0.22
	hullY := wheelR*1.55 + hullH*0.5
	mrvrAddBox(m.chassisDark, mrvrVec3{0, hullY, -d * 0.04}, hullW, hullH, hullD)
	mrvrAddBox(m.industrialYellow, mrvrVec3{0, hullY + hullH*0.08, d * 0.14}, hullW*1.04, hullH*0.76, hullD*0.38)
	// Thermal foil power core shielding on underside and mid-deck
	mrvrAddBox(m.foilGold, mrvrVec3{0, hullY - hullH*0.52, -d * 0.04}, hullW*0.80, hullH*0.12, hullD*0.74)

	// Forward armored sensor cab / processor housing
	cabW := hullW * 0.86
	cabH := h * 0.20
	cabD := hullD * 0.28
	cabY := hullY + hullH*0.5 + cabH*0.5
	cabZ := d * 0.16
	mrvrAddTrapezoidBox(m.titaniumHull, mrvrVec3{0, cabY, cabZ}, cabW, cabD, cabW*0.88, cabD*0.82, cabH)
	// Tinted armored visor slit on cab front
	mrvrAddBox(m.canopyTinted, mrvrVec3{0, cabY + cabH*0.10, cabZ + cabD*0.46}, cabW*0.72, cabH*0.32, cabD*0.10)
	// Twin work floodlights on cab brow
	for _, side := range []float64{-1, 1} {
		mrvrAddBox(m.lightEmissive, mrvrVec3{side * cabW * 0.30, cabY + cabH*0.38, cabZ + cabD*0.44}, cabW*0.16, cabH*0.14, cabD*0.10)
	}

	// Rear open-top angled ore hopper bin
	hopW := hullW * 0.96
	hopD := hullD * 0.56
	hopH := h * 0.26
	hopY := hullY + hullH*0.5 + hopH*0.5
	hopZ := -d * 0.16
	wallT := hopW * 0.06

	// Hopper floor + 4 walls (open top)
	mrvrAddBox(m.chassisDark, mrvrVec3{0, hopY - hopH*0.44, hopZ}, hopW, wallT, hopD)
	mrvrAddBox(m.industrialYellow, mrvrVec3{-hopW*0.5 + wallT*0.5, hopY, hopZ}, wallT, hopH, hopD)
	mrvrAddBox(m.industrialYellow, mrvrVec3{hopW*0.5 - wallT*0.5, hopY, hopZ}, wallT, hopH, hopD)
	mrvrAddBox(m.industrialYellow, mrvrVec3{0, hopY, hopZ + hopD*0.5 - wallT*0.5}, hopW, hopH, wallT)
	mrvrAddBox(m.industrialYellow, mrvrVec3{0, hopY - hopH*0.08, hopZ - hopD*0.5 + wallT*0.5}, hopW, hopH*0.84, wallT)

	// Exterior structural ribs on hopper sides
	for _, side := range []float64{-1, 1} {
		for r := -1; r <= 1; r++ {
			rz := hopZ + float64(r)*hopD*0.30
			mrvrAddBox(m.chassisDark, mrvrVec3{side * (hopW*0.5 + wallT*0.25), hopY, rz}, wallT*0.7, hopH*0.92, wallT*1.1)
		}
	}

	// Deterministic regolith / ore rock chunks piled inside hopper
	mrvrAddTrapezoidBox(m.regolithOre, mrvrVec3{0, hopY - hopH*0.05, hopZ}, hopW*0.84, hopD*0.84, hopW*0.58, hopD*0.62, hopH*0.68)
	for k := 0; k < 10; k++ {
		rx := rng.rangeFloat(-hopW*0.32, hopW*0.32)
		rz := hopZ + rng.rangeFloat(-hopD*0.30, hopD*0.30)
		rad := math.Min(hopW, hopD) * rng.rangeFloat(0.11, 0.20)
		ry := hopY + hopH*0.26 + rng.rangeFloat(0.0, hopH*0.18)
		mrvrAddRock(m.regolithOre, mrvrVec3{rx, ry, rz}, rad, rad*0.72, rad*0.88, rng)
	}

	// Front articulated hydraulic excavator scoop + central rotary auger drill
	armMountZ := hullD*0.5 - d*0.04
	scoopZ := d * 0.46
	scoopY := wheelR * 0.72
	for _, side := range []float64{-1, 1} {
		ax := side * hullW * 0.42
		mount := mrvrVec3{ax, hullY + hullH*0.18, armMountZ}
		elbow := mrvrVec3{ax, hullY + hullH*0.34, armMountZ + d*0.10}
		wrist := mrvrVec3{ax, scoopY + wheelR*0.24, scoopZ - d*0.04}
		mrvrAddBeam(m.industrialYellow, mount, elbow, wheelR*0.22, wheelR*0.28)
		mrvrAddBeam(m.industrialYellow, elbow, wrist, wheelR*0.20, wheelR*0.26)
		// Chrome hydraulic piston cylinder driving the lift arm
		pistonBase := mrvrVec3{ax, hullY - hullH*0.22, armMountZ + d*0.02}
		pistonMid := mrvrVec3{ax, hullY + hullH*0.06, armMountZ + d*0.08}
		mrvrAddFrustum(m.chassisDark, pistonBase, pistonMid, wheelR*0.13, wheelR*0.13, 10)
		mrvrAddFrustum(m.chromeSteel, pistonMid, elbow, wheelR*0.08, wheelR*0.08, 10)
	}

	// Excavator scoop bucket with serrated teeth
	scoopW := w * 0.74
	scoopH := wheelR * 1.10
	scoopD := d * 0.14
	mrvrAddBox(m.chassisDark, mrvrVec3{0, scoopY + scoopH*0.35, scoopZ - scoopD*0.35}, scoopW, scoopH, scoopD*0.18)
	mrvrAddBox(m.chassisDark, mrvrVec3{0, scoopY - scoopH*0.12, scoopZ}, scoopW, scoopD*0.18, scoopD)
	for _, side := range []float64{-1, 1} {
		mrvrAddBox(m.industrialYellow, mrvrVec3{side * scoopW * 0.49, scoopY + scoopH*0.28, scoopZ - scoopD*0.05}, scoopD*0.16, scoopH*0.92, scoopD*0.85)
	}
	// 6 hardened steel excavator teeth along leading edge
	for t := 0; t < 6; t++ {
		tx := -scoopW*0.40 + float64(t)*(scoopW*0.80/5.0)
		mrvrAddFrustum(m.chromeSteel, mrvrVec3{tx, scoopY - scoopH*0.12, scoopZ + scoopD*0.45}, mrvrVec3{tx, scoopY - scoopH*0.18, scoopZ + scoopD*0.88}, wheelR*0.09, wheelR*0.02, 6)
	}

	// Central rotary core drill auger mounted above the scoop
	drillBase := mrvrVec3{0, cabY - cabH*0.12, cabZ + cabD*0.48}
	drillTip := mrvrVec3{0, scoopY + scoopH*0.72, scoopZ + scoopD*0.65}
	mrvrAddFrustum(m.chassisDark, drillBase, mrvrAdd(drillBase, mrvrScale(mrvrSub(drillTip, drillBase), 0.35)), wheelR*0.28, wheelR*0.24, 12)
	mrvrAddFrustum(m.chromeSteel, mrvrAdd(drillBase, mrvrScale(mrvrSub(drillTip, drillBase), 0.35)), drillTip, wheelR*0.20, wheelR*0.04, 12)

	// Tall industrial safety beacon mast with glowing amber strobe
	mastBase := mrvrVec3{cabW * 0.34, cabY + cabH*0.48, cabZ - cabD*0.12}
	mastTopY := math.Max(h-wheelR*0.24, cabY+cabH*0.48+h*0.22)
	mastTop := mrvrVec3{mastBase.x, mastTopY, mastBase.z}
	mastR := math.Min(w, d) * 0.022
	mrvrAddFrustum(m.chassisDark, mastBase, mastTop, mastR*1.2, mastR*0.85, 10)
	mrvrAddFrustum(m.beaconAmber, mastTop, mrvrVec3{mastTop.x, mastTop.y + mastR*3.4, mastTop.z}, mastR*2.0, mastR*1.8, 12)
	mrvrAddFrustum(m.chassisDark, mrvrVec3{mastTop.x, mastTop.y + mastR*3.4, mastTop.z}, mrvrVec3{mastTop.x, mastTop.y + mastR*4.1, mastTop.z}, mastR*2.1, mastR*1.6, 12)

	// Side solar auxiliary radiator panel on rear cab flank
	mrvrAddBox(m.solarPanel, mrvrVec3{-cabW * 0.50, cabY, cabZ}, cabW*0.06, cabH*0.65, cabD*0.68)
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func mrvrGroundAll(subs []*mrvrSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y -= shift
		}
	}
}

func mrvrBuildScene(opts mrvrOptions) (*scenemodel.Built, mrvrReport, error) {
	mats := mrvrNewMaterials()
	rng := mrvrNewRNG(opts.seed)

	switch opts.style {
	case "science":
		mrvrBuildScience(mats, opts, rng)
	case "buggy":
		mrvrBuildBuggy(mats, opts, rng)
	case "mining":
		mrvrBuildMining(mats, opts, rng)
	default:
		return nil, mrvrReport{}, fmt.Errorf("gen mesh rover: unsupported style %q", opts.style)
	}

	mrvrGroundAll(mats.allSubmeshes())

	type mrvrMatDef struct {
		sub *mrvrSubmesh
		mat scenemodel.Material
	}
	matDefs := []mrvrMatDef{
		{
			sub: mats.titaniumHull,
			mat: scenemodel.Material{
				Name:      "rover_titanium_hull",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.87, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.55,
			},
		},
		{
			sub: mats.foilGold,
			mat: scenemodel.Material{
				Name:      "rover_foil_gold",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.18, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.92,
			},
		},
		{
			sub: mats.chassisDark,
			mat: scenemodel.Material{
				Name:      "rover_chassis_dark",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.rubberTread,
			mat: scenemodel.Material{
				Name:      "rover_rubber_tread",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.canopyTinted,
			mat: scenemodel.Material{
				Name:        "rover_canopy_tinted",
				BaseColor:   math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.48, W: 0.42},
				Roughness:   0.08,
				Metallic:    0.18,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.solarPanel,
			mat: scenemodel.Material{
				Name:      "rover_solar_panel",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.36, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.65,
			},
		},
		{
			sub: mats.industrialYellow,
			mat: scenemodel.Material{
				Name:      "rover_industrial_yellow",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.12, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.18,
			},
		},
		{
			sub: mats.chromeSteel,
			mat: scenemodel.Material{
				Name:      "rover_chrome_steel",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.regolithOre,
			mat: scenemodel.Material{
				Name:      "rover_regolith_ore",
				BaseColor: math3d.Vec4{X: 0.42, Y: 0.33, Z: 0.28, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.lightEmissive,
			mat: scenemodel.Material{
				Name:      "rover_light_emissive",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.4, Y: 2.3, Z: 1.9},
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.beaconAmber,
			mat: scenemodel.Material{
				Name:      "rover_beacon_amber",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.52, Z: 0.08, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.6, Y: 1.1, Z: 0.12},
				Roughness: 0.15,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "rover_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mrvrReport{}, fmt.Errorf("gen mesh rover: build scene graph: %w", err)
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

	rep := mrvrReport{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Segments:  opts.segments,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mrvrCleanVec3(bMin),
		BoundsMax: mrvrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrvrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mrvrWriteGLB(outPath string, opts mrvrOptions) (mrvrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrvrReport{}, errors.New("gen mesh rover: output path is required")
	}

	built, rep, err := mrvrBuildScene(opts)
	if err != nil {
		return mrvrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrvrReport{}, fmt.Errorf("gen mesh rover: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrvrReport{}, fmt.Errorf("gen mesh rover: mkdir: %w", err)
	}
	if err := mrvrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrvrReport{}, fmt.Errorf("gen mesh rover: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrvrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrover-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
