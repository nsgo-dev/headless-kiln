package meshto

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
	mtrcwDefaultStyle = "dungeon"
	mtrcwDefaultLit   = true
	mtrcwDefaultSeed  = int64(1)

	mtrcwEmberEmissive = float32(3.2)
	mtrcwFlameOuterEm  = float32(4.2)
	mtrcwFlameInnerEm  = float32(5.8)
)

// mtrcwCommand builds the dungeon, gothic and dwarven styles of kiln gen mesh torch, the models kiln gen mesh torchwall made before it was merged into torch.
var mtrcwCommand = &clikit.Command{
	Name:   "meshtorch",
	Define: mtrcwDefine,
}

type mtrcwOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mtrcwReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Bytes       int        `json:"bytes,omitempty"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtrcwResult struct {
	clikit.Result
	mtrcwReport
}

func mtrcwStyles() []string {
	return []string{"dungeon", "gothic", "dwarven"}
}

func mtrcwValidStyle(s string) bool {
	switch s {
	case "dungeon", "gothic", "dwarven":
		return true
	default:
		return false
	}
}

func mtrcwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mtrcwDefaultStyle,
		fmt.Sprintf("wall torch sconce `style`: %s", strings.Join(mtrcwStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "target sconce `width` in meters along X (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "target sconce `depth` in meters along Z (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "target sconce `height` in meters along Y (0 uses style default)")
	fs.BoolVar(&lit, "lit", mtrcwDefaultLit, "include glowing multi-layer sculpted flame and hot ember core")
	fs.Int64Var(&seed, "seed", mtrcwDefaultSeed, "deterministic PRNG `seed` for flame, ember, and forging variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh torch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh torch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtrcwValidStyle(style) {
			return clikit.Usagef("-style must be %s, got %q", strings.Join(mtrcwStyles(), ", "), style)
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

		opts := mtrcwOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mtrcwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrcwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtorch"},
			mtrcwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mtrcwRNG struct {
	state uint64
}

func mtrcwNewRNG(seed int64) *mtrcwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrcwRNG{state: s}
}

func (r *mtrcwRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mtrcwRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mtrcwRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Math & Geometry Primitives ---

type mtrcwVec2 struct {
	x, y float64
}

type mtrcwVec3 struct {
	x, y, z float64
}

func mtrcwAdd3(a, b mtrcwVec3) mtrcwVec3 { return mtrcwVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtrcwSub3(a, b mtrcwVec3) mtrcwVec3 { return mtrcwVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtrcwMul3(a mtrcwVec3, s float64) mtrcwVec3 {
	return mtrcwVec3{a.x * s, a.y * s, a.z * s}
}
func mtrcwLerp3(a, b mtrcwVec3, t float64) mtrcwVec3 {
	return mtrcwVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}
func mtrcwDot3(a, b mtrcwVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mtrcwCross3(a, b mtrcwVec3) mtrcwVec3 {
	return mtrcwVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mtrcwLen3(a mtrcwVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}
func mtrcwNorm3(a mtrcwVec3) mtrcwVec3 {
	l := mtrcwLen3(a)
	if l < 1e-12 {
		return mtrcwVec3{0, 1, 0}
	}
	return mtrcwVec3{a.x / l, a.y / l, a.z / l}
}
func mtrcwV3(v mtrcwVec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}
func mtrcwV2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mtrcwOrthoBasis(dir mtrcwVec3) (mtrcwVec3, mtrcwVec3) {
	up := mtrcwVec3{0, 1, 0}
	if math.Abs(mtrcwDot3(dir, up)) > 0.96 {
		up = mtrcwVec3{1, 0, 0}
	}
	u := mtrcwNorm3(mtrcwCross3(up, dir))
	v := mtrcwNorm3(mtrcwCross3(dir, u))
	return u, v
}

type mtrcwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtrcwSubmesh) addVertex(p, n mtrcwVec3, u, v float64) uint32 {
	nn := mtrcwNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, mtrcwV3(p))
	s.normals = append(s.normals, mtrcwV3(nn))
	s.uvs = append(s.uvs, mtrcwV2(u, v))
	return idx
}

func (s *mtrcwSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtrcwSubmesh) addQuad(p0, p1, p2, p3, n mtrcwVec3, uScale, vScale float64) {
	nn := mtrcwNorm3(n)
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, uScale, 0)
	i2 := s.addVertex(p2, nn, uScale, vScale)
	i3 := s.addVertex(p3, nn, 0, vScale)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mtrcwAddBox(s *mtrcwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mtrcwVec3{x0, y0, z1}, mtrcwVec3{x1, y0, z1}, mtrcwVec3{x1, y1, z1}, mtrcwVec3{x0, y1, z1}, mtrcwVec3{0, 0, 1}, sx, sy)
	// -Z back
	s.addQuad(mtrcwVec3{x1, y0, z0}, mtrcwVec3{x0, y0, z0}, mtrcwVec3{x0, y1, z0}, mtrcwVec3{x1, y1, z0}, mtrcwVec3{0, 0, -1}, sx, sy)
	// +X right
	s.addQuad(mtrcwVec3{x1, y0, z1}, mtrcwVec3{x1, y0, z0}, mtrcwVec3{x1, y1, z0}, mtrcwVec3{x1, y1, z1}, mtrcwVec3{1, 0, 0}, sz, sy)
	// -X left
	s.addQuad(mtrcwVec3{x0, y0, z0}, mtrcwVec3{x0, y0, z1}, mtrcwVec3{x0, y1, z1}, mtrcwVec3{x0, y1, z0}, mtrcwVec3{-1, 0, 0}, sz, sy)
	// +Y top
	s.addQuad(mtrcwVec3{x0, y1, z1}, mtrcwVec3{x1, y1, z1}, mtrcwVec3{x1, y1, z0}, mtrcwVec3{x0, y1, z0}, mtrcwVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	s.addQuad(mtrcwVec3{x0, y0, z0}, mtrcwVec3{x1, y0, z0}, mtrcwVec3{x1, y0, z1}, mtrcwVec3{x0, y0, z1}, mtrcwVec3{0, -1, 0}, sx, sz)
}

func mtrcwAddBeam(s *mtrcwSubmesh, p0, p1 mtrcwVec3, w, h float64) {
	delta := mtrcwSub3(p1, p0)
	length := mtrcwLen3(delta)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	dir := mtrcwMul3(delta, 1.0/length)
	u, v := mtrcwOrthoBasis(dir)
	hw, hh := w*0.5, h*0.5

	c00 := mtrcwAdd3(mtrcwMul3(u, -hw), mtrcwMul3(v, -hh))
	c10 := mtrcwAdd3(mtrcwMul3(u, hw), mtrcwMul3(v, -hh))
	c11 := mtrcwAdd3(mtrcwMul3(u, hw), mtrcwMul3(v, hh))
	c01 := mtrcwAdd3(mtrcwMul3(u, -hw), mtrcwMul3(v, hh))

	a0, a1, a2, a3 := mtrcwAdd3(p0, c00), mtrcwAdd3(p0, c10), mtrcwAdd3(p0, c11), mtrcwAdd3(p0, c01)
	b0, b1, b2, b3 := mtrcwAdd3(p1, c00), mtrcwAdd3(p1, c10), mtrcwAdd3(p1, c11), mtrcwAdd3(p1, c01)

	s.addQuad(a0, a1, b1, b0, mtrcwMul3(v, -1), w, length)
	s.addQuad(a1, a2, b2, b1, u, h, length)
	s.addQuad(a2, a3, b3, b2, v, w, length)
	s.addQuad(a3, a0, b0, b3, mtrcwMul3(u, -1), h, length)
	s.addQuad(a3, a2, a1, a0, mtrcwMul3(dir, -1), h, w)
	s.addQuad(b0, b1, b2, b3, dir, h, w)
}

func mtrcwAddCylinder(s *mtrcwSubmesh, p0, p1 mtrcwVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mtrcwSub3(p1, p0)
	length := mtrcwLen3(delta)
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := mtrcwMul3(delta, 1.0/length)
	u, v := mtrcwOrthoBasis(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mtrcwAdd3(mtrcwMul3(u, ca), mtrcwMul3(v, sa))
		n := mtrcwNorm3(mtrcwAdd3(rad, mtrcwMul3(dir, slope)))
		q0 := mtrcwAdd3(p0, mtrcwMul3(rad, r0))
		q1 := mtrcwAdd3(p1, mtrcwMul3(rad, r1))
		ring0[i] = s.addVertex(q0, n, t*2.0*math.Pi*math.Max(r0, r1), 0)
		ring1[i] = s.addVertex(q1, n, t*2.0*math.Pi*math.Max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i+1], ring1[i])
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mtrcwMul3(dir, -1)
		center := s.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mtrcwAdd3(mtrcwMul3(u, ca), mtrcwMul3(v, sa))
			capVerts[i] = s.addVertex(mtrcwAdd3(p0, mtrcwMul3(rad, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capVerts[(i+1)%segs], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		center := s.addVertex(p1, dir, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mtrcwAdd3(mtrcwMul3(u, ca), mtrcwMul3(v, sa))
			capVerts[i] = s.addVertex(mtrcwAdd3(p1, mtrcwMul3(rad, r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(center, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

// mtrcwAddPrismAxis builds an N-sided flat-faceted frustum along an arbitrary axis p0->p1.
func mtrcwAddPrismAxis(s *mtrcwSubmesh, p0, p1 mtrcwVec3, r0, r1 float64, sides int, rotOffset float64, cap0, cap1 bool) {
	delta := mtrcwSub3(p1, p0)
	length := mtrcwLen3(delta)
	if sides < 3 || length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := mtrcwMul3(delta, 1.0/length)
	u, v := mtrcwOrthoBasis(dir)

	pt := func(base mtrcwVec3, r, ang float64) mtrcwVec3 {
		rad := mtrcwAdd3(mtrcwMul3(u, math.Cos(ang)), mtrcwMul3(v, math.Sin(ang)))
		return mtrcwAdd3(base, mtrcwMul3(rad, r))
	}

	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
		a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
		q00 := pt(p0, r0, a0)
		q10 := pt(p0, r0, a1)
		q11 := pt(p1, r1, a1)
		q01 := pt(p1, r1, a0)

		e1 := mtrcwSub3(q10, q00)
		e2 := mtrcwSub3(q01, q00)
		n := mtrcwNorm3(mtrcwCross3(e1, e2))
		// Ensure outward normal
		mid := mtrcwMul3(mtrcwAdd3(mtrcwAdd3(q00, q10), mtrcwAdd3(q11, q01)), 0.25)
		center := mtrcwLerp3(p0, p1, 0.5)
		if mtrcwDot3(n, mtrcwSub3(mid, center)) < 0 {
			n = mtrcwMul3(n, -1)
		}
		w := mtrcwLen3(e1)
		if r1 <= 1e-5 {
			i0 := s.addVertex(q00, n, 0, 0)
			i1 := s.addVertex(q10, n, w, 0)
			i2 := s.addVertex(q01, n, w*0.5, length)
			s.addTri(i0, i1, i2)
		} else {
			s.addQuad(q00, q10, q11, q01, n, w, length)
		}
	}

	if cap0 && r0 > 1e-6 {
		n0 := mtrcwMul3(dir, -1)
		center := s.addVertex(p0, n0, 0.5, 0.5)
		vs := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			vs[i] = s.addVertex(pt(p0, r0, a), n0, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < sides; i++ {
			s.addTri(center, vs[(i+1)%sides], vs[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		center := s.addVertex(p1, dir, 0.5, 0.5)
		vs := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			vs[i] = s.addVertex(pt(p1, r1, a), dir, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < sides; i++ {
			s.addTri(center, vs[i], vs[(i+1)%sides])
		}
	}
}

func mtrcwAddEllipsoid(s *mtrcwSubmesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			theta := u * 2.0 * math.Pi
			dx := sp * math.Cos(theta)
			dy := cp
			dz := sp * math.Sin(theta)
			p := mtrcwVec3{cx + rx*dx, cy + ry*dy, cz + rz*dz}
			n := mtrcwNorm3(mtrcwVec3{dx / rx, dy / ry, dz / rz})
			row[ix] = s.addVertex(p, n, u, v)
		}
		grid[iy] = row
	}
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			c := grid[iy+1][ix+1]
			d := grid[iy][ix+1]
			if iy > 0 {
				s.addTri(a, c, b)
			}
			if iy < rings-1 {
				s.addTri(a, d, c)
			}
		}
	}
}

func mtrcwAddSphere(s *mtrcwSubmesh, cx, cy, cz, r float64, rings, segs int) {
	mtrcwAddEllipsoid(s, cx, cy, cz, r, r, r, rings, segs)
}

func mtrcwAddTorus(s *mtrcwSubmesh, center, axis mtrcwVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mtrcwNorm3(axis)
	u, v := mtrcwOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mtrcwAdd3(mtrcwMul3(u, ct), mtrcwMul3(v, st))
		ringCenter := mtrcwAdd3(center, mtrcwMul3(rad, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mtrcwNorm3(mtrcwAdd3(mtrcwMul3(rad, cp), mtrcwMul3(ax, sp)))
			p := mtrcwAdd3(ringCenter, mtrcwMul3(n, minorR))
			row[j] = s.addVertex(p, n, tu*2.0*math.Pi*majorR, tv*2.0*math.Pi*minorR)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// mtrcwAddTube sweeps a circular cross-section along a 3D polyline with optional radius per point.
func mtrcwAddTube(s *mtrcwSubmesh, pts []mtrcwVec3, radii []float64, segs int, capEnds bool) {
	if len(pts) < 2 || len(radii) != len(pts) {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	rings := make([][]uint32, nPts)
	var prevU, prevV, prevT mtrcwVec3

	for k := 0; k < nPts; k++ {
		var tangent mtrcwVec3
		switch {
		case k == 0:
			tangent = mtrcwSub3(pts[1], pts[0])
		case k == nPts-1:
			tangent = mtrcwSub3(pts[k], pts[k-1])
		default:
			tangent = mtrcwSub3(pts[k+1], pts[k-1])
		}
		tangent = mtrcwNorm3(tangent)

		var u, v mtrcwVec3
		if k == 0 {
			u, v = mtrcwOrthoBasis(tangent)
		} else {
			// Parallel transport to minimize twist
			proj := mtrcwSub3(prevU, mtrcwMul3(tangent, mtrcwDot3(prevU, tangent)))
			if mtrcwLen3(proj) < 1e-6 {
				u, v = mtrcwOrthoBasis(tangent)
			} else {
				u = mtrcwNorm3(proj)
				v = mtrcwNorm3(mtrcwCross3(tangent, u))
			}
		}
		prevU, prevV, prevT = u, v, tangent
		_ = prevV
		_ = prevT

		r := radii[k]
		row := make([]uint32, segs+1)
		tv := float64(k) / float64(nPts-1)
		for j := 0; j <= segs; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mtrcwNorm3(mtrcwAdd3(mtrcwMul3(u, ca), mtrcwMul3(v, sa)))
			p := mtrcwAdd3(pts[k], mtrcwMul3(n, r))
			row[j] = s.addVertex(p, n, tu, tv)
		}
		rings[k] = row
	}

	for k := 0; k < nPts-1; k++ {
		for j := 0; j < segs; j++ {
			a := rings[k][j]
			b := rings[k+1][j]
			c := rings[k+1][j+1]
			d := rings[k][j+1]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}

	if capEnds {
		if radii[0] > 1e-6 {
			t0 := mtrcwNorm3(mtrcwSub3(pts[0], pts[1]))
			u0, v0 := mtrcwOrthoBasis(mtrcwMul3(t0, -1))
			c0 := s.addVertex(pts[0], t0, 0.5, 0.5)
			vs := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2.0 * math.Pi
				rad := mtrcwAdd3(mtrcwMul3(u0, math.Cos(ang)), mtrcwMul3(v0, math.Sin(ang)))
				vs[j] = s.addVertex(mtrcwAdd3(pts[0], mtrcwMul3(rad, radii[0])), t0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for j := 0; j < segs; j++ {
				s.addTri(c0, vs[(j+1)%segs], vs[j])
			}
		}
		if radii[nPts-1] > 1e-6 {
			t1 := mtrcwNorm3(mtrcwSub3(pts[nPts-1], pts[nPts-2]))
			u1, v1 := mtrcwOrthoBasis(t1)
			c1 := s.addVertex(pts[nPts-1], t1, 0.5, 0.5)
			vs := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := float64(j) / float64(segs) * 2.0 * math.Pi
				rad := mtrcwAdd3(mtrcwMul3(u1, math.Cos(ang)), mtrcwMul3(v1, math.Sin(ang)))
				vs[j] = s.addVertex(mtrcwAdd3(pts[nPts-1], mtrcwMul3(rad, radii[nPts-1])), t1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for j := 0; j < segs; j++ {
				s.addTri(c1, vs[j], vs[(j+1)%segs])
			}
		}
	}
}

// mtrcwAddExtrudedStarPlate extrudes a star-convex 2D XY polygon (CCW around center) from z0 to z1 with optional front bevel.
func mtrcwAddExtrudedStarPlate(s *mtrcwSubmesh, poly []mtrcwVec2, cx, cy, z0, z1, bevel float64) {
	n := len(poly)
	if n < 3 || z1 <= z0+1e-6 {
		return
	}
	frontZ := z1
	bevelInset := 0.0
	if bevel > 1e-6 && bevel < (z1-z0)*0.48 {
		frontZ = z1 - bevel
		bevelInset = bevel * 0.75
	}

	// Compute inset front polygon for bevel
	inner := make([]mtrcwVec2, n)
	for i, p := range poly {
		dx, dy := p.x-cx, p.y-cy
		l := math.Hypot(dx, dy)
		if l > bevelInset*1.5 && bevelInset > 0 {
			scale := (l - bevelInset) / l
			inner[i] = mtrcwVec2{cx + dx*scale, cy + dy*scale}
		} else {
			inner[i] = p
		}
	}

	// Front cap (+Z)
	frontN := mtrcwVec3{0, 0, 1}
	fc := s.addVertex(mtrcwVec3{cx, cy, z1}, frontN, 0.5, 0.5)
	fVerts := make([]uint32, n)
	for i, p := range inner {
		fVerts[i] = s.addVertex(mtrcwVec3{p.x, p.y, z1}, frontN, p.x, p.y)
	}
	for i := 0; i < n; i++ {
		s.addTri(fc, fVerts[i], fVerts[(i+1)%n])
	}

	// Back cap (-Z)
	backN := mtrcwVec3{0, 0, -1}
	bc := s.addVertex(mtrcwVec3{cx, cy, z0}, backN, 0.5, 0.5)
	bVerts := make([]uint32, n)
	for i, p := range poly {
		bVerts[i] = s.addVertex(mtrcwVec3{p.x, p.y, z0}, backN, p.x, p.y)
	}
	for i := 0; i < n; i++ {
		s.addTri(bc, bVerts[(i+1)%n], bVerts[i])
	}

	// Side walls & optional bevel ring
	for i := 0; i < n; i++ {
		p0 := poly[i]
		p1 := poly[(i+1)%n]
		edgeX, edgeY := p1.x-p0.x, p1.y-p0.y
		edgeLen := math.Hypot(edgeX, edgeY)
		if edgeLen < 1e-7 {
			continue
		}
		// Outward normal for CCW polygon in XY
		sideN := mtrcwNorm3(mtrcwVec3{edgeY / edgeLen, -edgeX / edgeLen, 0})
		s.addQuad(
			mtrcwVec3{p0.x, p0.y, z0},
			mtrcwVec3{p1.x, p1.y, z0},
			mtrcwVec3{p1.x, p1.y, frontZ},
			mtrcwVec3{p0.x, p0.y, frontZ},
			sideN, edgeLen, frontZ-z0,
		)
		if bevelInset > 0 {
			q0 := inner[i]
			q1 := inner[(i+1)%n]
			a := mtrcwVec3{p0.x, p0.y, frontZ}
			b := mtrcwVec3{p1.x, p1.y, frontZ}
			c := mtrcwVec3{q1.x, q1.y, z1}
			d := mtrcwVec3{q0.x, q0.y, z1}
			bn := mtrcwNorm3(mtrcwCross3(mtrcwSub3(b, a), mtrcwSub3(d, a)))
			s.addQuad(a, b, c, d, bn, edgeLen, bevel)
		}
	}
}

// mtrcwAddChain builds a catenary-draped decorative iron chain between p0 and p1.
func mtrcwAddChain(s *mtrcwSubmesh, p0, p1 mtrcwVec3, sag float64, links int, linkR, wireR float64) {
	if links < 2 {
		links = 2
	}
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		t0 := float64(i) / float64(links)
		t1 := float64(i+1) / float64(links)

		pos := mtrcwLerp3(p0, p1, t)
		pos.y -= sag * 4.0 * t * (1.0 - t)

		q0 := mtrcwLerp3(p0, p1, t0)
		q0.y -= sag * 4.0 * t0 * (1.0 - t0)
		q1 := mtrcwLerp3(p0, p1, t1)
		q1.y -= sag * 4.0 * t1 * (1.0 - t1)

		tang := mtrcwNorm3(mtrcwSub3(q1, q0))
		u, v := mtrcwOrthoBasis(tang)
		axis := u
		if i%2 == 1 {
			axis = v
		}
		mtrcwAddTorus(s, pos, axis, linkR, wireR, 8, 5)
	}
}

// mtrcwAddFlameTongue sculpts an organic swaying teardrop flame tongue.
func mtrcwAddFlameTongue(s *mtrcwSubmesh, base mtrcwVec3, height, maxR, leanX, leanZ, twist float64, rings, segs int) {
	if height <= 1e-6 || maxR <= 1e-6 {
		return
	}
	if rings < 6 {
		rings = 6
	}
	if segs < 8 {
		segs = 8
	}

	grid := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		t := float64(iy) / float64(rings)
		// Teardrop profile: swells near t=0.25, tapers smoothly to a fine point at t=1.0
		profile := math.Sin(math.Pow(t, 0.72) * math.Pi)
		if t < 0.15 {
			profile = math.Max(profile, 0.45+t*3.0)
		}
		r := maxR * profile * (1.0 - 0.12*t)
		if iy == rings {
			r = 0.001
		}
		// S-curve organic flame sway
		swayX := leanX*t*t + math.Sin(t*math.Pi*1.7+twist)*maxR*0.28*t
		swayZ := leanZ*t*t + math.Cos(t*math.Pi*1.4+twist)*maxR*0.22*t
		cy := base.y + height*t
		cx := base.x + swayX
		cz := base.z + swayZ

		row := make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			ang := u*2.0*math.Pi + twist*t
			// Subtle organic fluting along the flame
			flute := 1.0 + 0.14*math.Sin(3.0*ang+t*4.0)*math.Sin(t*math.Pi)
			rr := r * flute
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mtrcwVec3{cx + rr*ca, cy, cz + rr*sa}
			// Approximate outward normal tilted slightly upward toward tip
			upSlope := 0.25 + 0.55*t
			n := mtrcwNorm3(mtrcwVec3{ca, upSlope, sa})
			row[ix] = s.addVertex(p, n, u, t)
		}
		grid[iy] = row
	}

	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			c := grid[iy+1][ix+1]
			d := grid[iy][ix+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// --- Material Container ---

type mtrcwMats struct {
	metalPrimary *mtrcwSubmesh
	metalAccent  *mtrcwSubmesh
	wood         *mtrcwSubmesh
	wrap         *mtrcwSubmesh
	char         *mtrcwSubmesh
	ember        *mtrcwSubmesh
	flameOuter   *mtrcwSubmesh
	flameInner   *mtrcwSubmesh
}

func mtrcwNewMats() *mtrcwMats {
	return &mtrcwMats{
		metalPrimary: &mtrcwSubmesh{},
		metalAccent:  &mtrcwSubmesh{},
		wood:         &mtrcwSubmesh{},
		wrap:         &mtrcwSubmesh{},
		char:         &mtrcwSubmesh{},
		ember:        &mtrcwSubmesh{},
		flameOuter:   &mtrcwSubmesh{},
		flameInner:   &mtrcwSubmesh{},
	}
}

func (m *mtrcwMats) all() []*mtrcwSubmesh {
	return []*mtrcwSubmesh{
		m.metalPrimary,
		m.metalAccent,
		m.wood,
		m.wrap,
		m.char,
		m.ember,
		m.flameOuter,
		m.flameInner,
	}
}

// --- Shared Flame & Ember Cluster Builder ---

func mtrcwAddFireCluster(mats *mtrcwMats, center mtrcwVec3, radius, height float64, lit bool, rng *mtrcwRNG) {
	if !lit {
		// Charred blackened coal/rag crown when unlit
		mtrcwAddEllipsoid(mats.char, center.x, center.y+radius*0.32, center.z, radius*0.92, radius*0.58, radius*0.92, 6, 10)
		for i := 0; i < 6; i++ {
			ang := float64(i)/6.0*2.0*math.Pi + rng.rangeF(-0.2, 0.2)
			dist := radius * rng.rangeF(0.35, 0.68)
			cr := radius * rng.rangeF(0.22, 0.34)
			mtrcwAddEllipsoid(mats.char,
				center.x+math.Cos(ang)*dist,
				center.y+radius*rng.rangeF(0.20, 0.55),
				center.z+math.Sin(ang)*dist,
				cr, cr*0.72, cr*0.88, 5, 8)
		}
		return
	}

	// Glowing ember coals mound at the base of the flame
	mtrcwAddEllipsoid(mats.char, center.x, center.y+radius*0.14, center.z, radius*0.95, radius*0.34, radius*0.95, 6, 10)
	mtrcwAddEllipsoid(mats.ember, center.x, center.y+radius*0.30, center.z, radius*0.82, radius*0.42, radius*0.82, 6, 10)
	for i := 0; i < 7; i++ {
		ang := float64(i)/7.0*2.0*math.Pi + rng.rangeF(-0.18, 0.18)
		dist := radius * rng.rangeF(0.32, 0.72)
		cr := radius * rng.rangeF(0.20, 0.30)
		mtrcwAddEllipsoid(mats.ember,
			center.x+math.Cos(ang)*dist,
			center.y+radius*rng.rangeF(0.18, 0.48),
			center.z+math.Sin(ang)*dist,
			cr, cr*0.78, cr*0.92, 5, 8)
	}

	// Primary central outer flame tongue
	leanX := rng.rangeF(-0.015, 0.015)
	leanZ := rng.rangeF(0.005, 0.024)
	mtrcwAddFlameTongue(mats.flameOuter, mtrcwVec3{center.x, center.y + radius*0.20, center.z},
		height, radius*0.86, leanX, leanZ, rng.rangeF(0, 2.0*math.Pi), 10, 12)

	// Bright inner flame core
	mtrcwAddFlameTongue(mats.flameInner, mtrcwVec3{center.x, center.y + radius*0.24, center.z},
		height*0.64, radius*0.50, leanX*0.5, leanZ*0.5, rng.rangeF(0, 2.0*math.Pi), 8, 10)

	// Secondary licking outer flame tongues around the core
	for i := 0; i < 3; i++ {
		ang := float64(i)/3.0*2.0*math.Pi + rng.rangeF(-0.35, 0.35)
		dist := radius * rng.rangeF(0.32, 0.50)
		subBase := mtrcwVec3{
			center.x + math.Cos(ang)*dist,
			center.y + radius*0.18,
			center.z + math.Sin(ang)*dist,
		}
		subH := height * rng.rangeF(0.55, 0.78)
		subR := radius * rng.rangeF(0.36, 0.48)
		mtrcwAddFlameTongue(mats.flameOuter, subBase, subH, subR,
			math.Cos(ang)*0.025+leanX*0.6, math.Sin(ang)*0.025+leanZ*0.6,
			rng.rangeF(0, 2.0*math.Pi), 8, 10)
	}

	// Floating ember sparks rising near the flame tip
	for i := 0; i < 3; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		dist := radius * rng.rangeF(0.22, 0.62)
		spY := center.y + height*rng.rangeF(0.68, 1.06)
		spR := radius * rng.rangeF(0.06, 0.10)
		mtrcwAddSphere(mats.flameInner,
			center.x+math.Cos(ang)*dist, spY, center.z+math.Sin(ang)*dist,
			spR, 4, 6)
	}
}

// --- Style 1: Dungeon (Rugged Wrought-Iron Strap & Pitch-Wrapped Timber Torch) ---

func mtrcwBuildDungeon(mats *mtrcwMats, opts mtrcwOptions, rng *mtrcwRNG) {
	// 1. Rugged hammered black-iron strap backplate with pointed diamond finials (z = 0..0.018)
	platePoly := []mtrcwVec2{
		{0.000, 0.000}, // bottom spear tip
		{0.042, 0.055},
		{0.036, 0.110},
		{0.058, 0.165}, // lower flare
		{0.048, 0.230},
		{0.058, 0.305}, // upper flare
		{0.036, 0.360},
		{0.042, 0.415},
		{0.000, 0.470}, // top spear tip
		{-0.042, 0.415},
		{-0.036, 0.360},
		{-0.058, 0.305},
		{-0.048, 0.230},
		{-0.058, 0.165},
		{-0.036, 0.110},
		{-0.042, 0.055},
	}
	mtrcwAddExtrudedStarPlate(mats.metalPrimary, platePoly, 0, 0.235, 0.0, 0.018, 0.004)

	// Hammered iron strap reinforcement cross-bands on the backplate
	mtrcwAddBox(mats.metalPrimary, 0, 0.155, 0.020, 0.120, 0.026, 0.012)
	mtrcwAddBox(mats.metalPrimary, 0, 0.315, 0.020, 0.120, 0.026, 0.012)

	// Forged square-head iron bolts / rivets securing the backplate
	boltCoords := [][2]float64{
		{0, 0.068}, {0, 0.402},
		{-0.042, 0.155}, {0.042, 0.155},
		{-0.042, 0.315}, {0.042, 0.315},
	}
	for _, bc := range boltCoords {
		mtrcwAddPrismAxis(mats.metalAccent,
			mtrcwVec3{bc[0], bc[1], 0.018},
			mtrcwVec3{bc[0], bc[1], 0.032},
			0.011, 0.0085, 4, math.Pi*0.25+rng.rangeF(-0.08, 0.08), false, true)
	}

	// 2. Cantilevered wrought-iron ring-holder bracket arm + lower scroll strut
	// Upper horizontal bracket bar
	mtrcwAddBeam(mats.metalPrimary, mtrcwVec3{0, 0.315, 0.016}, mtrcwVec3{0, 0.315, 0.145}, 0.024, 0.018)
	// Lower curved support strut from y=0.155 up to the ring collar
	strutPts := []mtrcwVec3{
		{0, 0.155, 0.018},
		{0, 0.175, 0.068},
		{0, 0.225, 0.105},
		{0, 0.285, 0.132},
		{0, 0.315, 0.145},
	}
	strutRad := []float64{0.011, 0.010, 0.0095, 0.0095, 0.010}
	mtrcwAddTube(mats.metalPrimary, strutPts, strutRad, 8, true)

	// Lower secondary stabilizing cup ring (holds bottom of angled torch shaft)
	mtrcwAddBeam(mats.metalPrimary, mtrcwVec3{0, 0.155, 0.016}, mtrcwVec3{0, 0.155, 0.082}, 0.020, 0.014)
	mtrcwAddTorus(mats.metalPrimary, mtrcwVec3{0, 0.155, 0.108}, mtrcwVec3{0, 0.90, -0.43}, 0.028, 0.0085, 16, 8)

	// Coiled wrought-iron upper ring-holder gripping the torch shaft
	ringCenter := mtrcwVec3{0, 0.315, 0.186}
	torchAxis := mtrcwNorm3(mtrcwVec3{0, 0.90, 0.436}) // angled ~26 deg forward from wall
	mtrcwAddTorus(mats.metalPrimary, ringCenter, torchAxis, 0.044, 0.011, 18, 8)
	mtrcwAddTorus(mats.metalAccent, mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, -0.018)), torchAxis, 0.041, 0.007, 16, 6)

	// 3. Angled rough-hewn oak timber torch handle
	handleBot := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, -0.24))
	handleTop := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, 0.16))
	mtrcwAddPrismAxis(mats.wood, handleBot, handleTop, 0.017, 0.031, 8, 0.2, true, true)

	// Forged iron pommel cap at bottom of timber handle
	pommelTip := mtrcwAdd3(handleBot, mtrcwMul3(torchAxis, -0.032))
	mtrcwAddCylinder(mats.metalAccent, handleBot, pommelTip, 0.020, 0.005, 8, true, true)
	mtrcwAddSphere(mats.metalAccent, pommelTip.x, pommelTip.y, pommelTip.z, 0.009, 6, 8)

	// Forged iron collar band below the pitch-soaked rag head
	collarBot := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, 0.115))
	collarTop := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, 0.155))
	mtrcwAddCylinder(mats.metalPrimary, collarBot, collarTop, 0.033, 0.039, 12, true, true)

	// 4. Pitch-soaked rag binding wrapped in overlapping coils around torch head
	ragBase := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, 0.150))
	ragTop := mtrcwAdd3(ringCenter, mtrcwMul3(torchAxis, 0.275))
	mtrcwAddCylinder(mats.wrap, ragBase, ragTop, 0.038, 0.048, 12, true, true)
	for i := 0; i < 4; i++ {
		t := 0.18 + float64(i)*0.22
		c := mtrcwLerp3(ragBase, ragTop, t)
		rad := 0.039 + t*0.010 + rng.rangeF(-0.002, 0.002)
		mtrcwAddTorus(mats.wrap, c, torchAxis, rad, 0.010, 14, 7)
	}
	// Charred soot rim at the top of the rag binding
	mtrcwAddTorus(mats.char, ragTop, torchAxis, 0.044, 0.012, 14, 7)

	// 5. Glowing sculpted multi-tongue flame & embers (or unlit charred crown)
	mtrcwAddFireCluster(mats, ragTop, 0.056, 0.21, opts.Lit, rng)
}

// --- Style 2: Gothic (Pointed Trefoil Escutcheon, Scrollwork Bracket, Spiked Fire-Cage & Chains) ---

func mtrcwBuildGothic(mats *mtrcwMats, opts mtrcwOptions, rng *mtrcwRNG) {
	// 1. Pointed trefoil cathedral escutcheon backplate (z = 0..0.020)
	var platePoly []mtrcwVec2
	// Bottom pointed finial -> right waist -> right trefoil lobe -> top gothic lancet spire -> left mirror
	rightHalf := []mtrcwVec2{
		{0.000, 0.000}, // bottom lancet tip
		{0.028, 0.055},
		{0.052, 0.115}, // lower lobe
		{0.040, 0.175}, // waist
		{0.068, 0.255}, // mid flare
		{0.082, 0.345}, // right trefoil lobe outer
		{0.064, 0.415}, // trefoil cusp
		{0.042, 0.445},
		{0.026, 0.495},
		{0.000, 0.560}, // top cathedral spire
	}
	platePoly = append(platePoly, rightHalf...)
	for i := len(rightHalf) - 2; i >= 1; i-- {
		platePoly = append(platePoly, mtrcwVec2{-rightHalf[i].x, rightHalf[i].y})
	}
	mtrcwAddExtrudedStarPlate(mats.metalPrimary, platePoly, 0, 0.275, 0.0, 0.020, 0.005)

	// Inner raised gothic pointed arch relief rib on the escutcheon
	var archPts []mtrcwVec3
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		// Pointed gothic arch from (-0.045, 0.17) up to (0, 0.47) and down to (0.045, 0.17)
		s := (t - 0.5) * 2.0 // -1..1
		ax := s * 0.048
		ay := 0.175 + (1.0-math.Pow(math.Abs(s), 1.35))*0.295
		archPts = append(archPts, mtrcwVec3{ax, ay, 0.022})
	}
	archR := make([]float64, len(archPts))
	for i := range archR {
		archR[i] = 0.0055
	}
	mtrcwAddTube(mats.metalAccent, archPts, archR, 6, true)

	// Ornamental cathedral studs & trefoil rivets
	studs := [][2]float64{
		{0, 0.060}, {0, 0.495},
		{-0.058, 0.345}, {0.058, 0.345},
		{-0.036, 0.115}, {0.036, 0.115},
	}
	for _, st := range studs {
		mtrcwAddSphere(mats.metalAccent, st[0], st[1], 0.022, 0.009, 6, 8)
	}

	// 2. Twin C-scrollwork wrought-iron bracket arms
	// Main cantilevered arm from backplate to fire-cage support collar
	collarPos := mtrcwVec3{0, 0.340, 0.215}
	mtrcwAddBeam(mats.metalPrimary, mtrcwVec3{0, 0.340, 0.018}, collarPos, 0.024, 0.020)

	// Lower graceful S-scroll brace from y=0.140 up to the collar
	scrollPts := []mtrcwVec3{
		{0, 0.135, 0.020},
		{0, 0.145, 0.075},
		{0, 0.195, 0.115},
		{0, 0.265, 0.135},
		{0, 0.315, 0.175},
		{0, 0.340, 0.215},
	}
	scrollR := []float64{0.009, 0.008, 0.0075, 0.0075, 0.008, 0.009}
	mtrcwAddTube(mats.metalPrimary, scrollPts, scrollR, 8, true)

	// Side decorative C-scroll volutes flanking the main bracket arm
	for _, side := range []float64{-1.0, 1.0} {
		volute := []mtrcwVec3{
			{side * 0.035, 0.395, 0.020},
			{side * 0.042, 0.405, 0.070},
			{side * 0.036, 0.380, 0.120},
			{side * 0.022, 0.350, 0.165},
			{side * 0.012, 0.340, 0.205},
		}
		vr := []float64{0.006, 0.0065, 0.006, 0.0055, 0.006}
		mtrcwAddTube(mats.metalAccent, volute, vr, 6, true)
	}

	// Bracket collar ring
	torchAxis := mtrcwNorm3(mtrcwVec3{0, 0.94, 0.34}) // stately ~20 deg gothic tilt
	mtrcwAddTorus(mats.metalPrimary, collarPos, torchAxis, 0.038, 0.010, 18, 8)
	mtrcwAddTorus(mats.metalAccent, mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, 0.016)), torchAxis, 0.036, 0.006, 16, 6)

	// 3. Angled fluted gothic shaft with leather grip & pointed iron finial tail
	shaftBot := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, -0.23))
	shaftMid := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, 0.08))
	mtrcwAddCylinder(mats.wood, shaftBot, shaftMid, 0.018, 0.024, 10, true, true)
	// Decorative grip wrap near lower handle
	grip0 := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, -0.17))
	grip1 := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, -0.07))
	mtrcwAddCylinder(mats.wrap, grip0, grip1, 0.021, 0.022, 10, true, true)
	// Pointed gothic finial at bottom of shaft
	finialTip := mtrcwAdd3(shaftBot, mtrcwMul3(torchAxis, -0.065))
	mtrcwAddPrismAxis(mats.metalAccent, shaftBot, finialTip, 0.022, 0.003, 6, 0, true, true)

	// 4. Spiked fire-cage basket (vertical curved iron ribs, rings, upward spikes)
	cageBot := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, 0.075))
	cageTop := mtrcwAdd3(collarPos, mtrcwMul3(torchAxis, 0.255))
	u, v := mtrcwOrthoBasis(torchAxis)

	// Base iron dish of the fire-cage
	mtrcwAddCylinder(mats.metalPrimary, cageBot, mtrcwAdd3(cageBot, mtrcwMul3(torchAxis, 0.032)), 0.026, 0.056, 12, true, true)
	// Lower, mid, and upper fire-cage horizontal iron hoops
	mtrcwAddTorus(mats.metalPrimary, mtrcwLerp3(cageBot, cageTop, 0.22), torchAxis, 0.058, 0.007, 18, 6)
	mtrcwAddTorus(mats.metalPrimary, mtrcwLerp3(cageBot, cageTop, 0.62), torchAxis, 0.076, 0.007, 18, 6)
	mtrcwAddTorus(mats.metalAccent, cageTop, torchAxis, 0.086, 0.0085, 20, 7)

	// 8 curved vertical iron fire-cage ribs + upward-pointing lance spikes
	const ribCount = 8
	for i := 0; i < ribCount; i++ {
		ang := float64(i) / float64(ribCount) * 2.0 * math.Pi
		rad := mtrcwAdd3(mtrcwMul3(u, math.Cos(ang)), mtrcwMul3(v, math.Sin(ang)))
		ribPts := []mtrcwVec3{
			mtrcwAdd3(cageBot, mtrcwMul3(rad, 0.028)),
			mtrcwAdd3(mtrcwLerp3(cageBot, cageTop, 0.28), mtrcwMul3(rad, 0.062)),
			mtrcwAdd3(mtrcwLerp3(cageBot, cageTop, 0.65), mtrcwMul3(rad, 0.079)),
			mtrcwAdd3(cageTop, mtrcwMul3(rad, 0.088)),
		}
		ribR := []float64{0.006, 0.0065, 0.006, 0.0055}
		mtrcwAddTube(mats.metalPrimary, ribPts, ribR, 6, true)

		// Upward gothic spike crowning each rib
		spikeBase := ribPts[len(ribPts)-1]
		spikeTip := mtrcwAdd3(spikeBase, mtrcwAdd3(mtrcwMul3(torchAxis, 0.042), mtrcwMul3(rad, 0.012)))
		mtrcwAddPrismAxis(mats.metalAccent, spikeBase, spikeTip, 0.008, 0.001, 4, ang, true, true)
	}

	// 5. Twin hanging iron chains draping from the fire-cage rim down to the lower backplate
	for _, side := range []float64{-1.0, 1.0} {
		hookCage := mtrcwAdd3(mtrcwLerp3(cageBot, cageTop, 0.45), mtrcwVec3{side * 0.072, 0, -0.015})
		hookWall := mtrcwVec3{side * 0.044, 0.130, 0.026}
		mtrcwAddTorus(mats.metalAccent, hookWall, mtrcwVec3{1, 0, 0}, 0.011, 0.0035, 10, 5)
		mtrcwAddChain(mats.metalAccent, hookWall, hookCage, 0.055, 9, 0.0085, 0.0028)
	}

	// 6. Glowing fire-cage coals & tall gothic flame (or unlit charred coal mound)
	fireBase := mtrcwLerp3(cageBot, cageTop, 0.36)
	mtrcwAddFireCluster(mats, fireBase, 0.068, 0.25, opts.Lit, rng)
}

// --- Style 3: Dwarven (Stepped Runic Bronze Mount, Octagonal Brazier Cup & Geometric Chevrons) ---

func mtrcwBuildDwarven(mats *mtrcwMats, opts mtrcwOptions, rng *mtrcwRNG) {
	// 1. Angular stepped runic bronze wall-mount backplate (z = 0..0.024)
	outerPlate := []mtrcwVec2{
		{-0.055, 0.000},
		{0.055, 0.000},
		{0.095, 0.055},
		{0.080, 0.135},
		{0.115, 0.195},
		{0.115, 0.335},
		{0.080, 0.395},
		{0.095, 0.465},
		{0.055, 0.515},
		{-0.055, 0.515},
		{-0.095, 0.465},
		{-0.080, 0.395},
		{-0.115, 0.335},
		{-0.115, 0.195},
		{-0.080, 0.135},
		{-0.095, 0.055},
	}
	mtrcwAddExtrudedStarPlate(mats.metalPrimary, outerPlate, 0, 0.258, 0.0, 0.022, 0.006)

	// Stepped inner basalt/ironwood recessed tablet
	innerPlate := []mtrcwVec2{
		{-0.040, 0.048},
		{0.040, 0.048},
		{0.072, 0.095},
		{0.072, 0.420},
		{0.040, 0.468},
		{-0.040, 0.468},
		{-0.072, 0.420},
		{-0.072, 0.095},
	}
	mtrcwAddExtrudedStarPlate(mats.wood, innerPlate, 0, 0.258, 0.020, 0.030, 0.003)

	// Embossed geometric gold chevrons & runic trim bars on the backplate
	for _, yBase := range []float64{0.095, 0.385} {
		dirY := 1.0
		if yBase > 0.25 {
			dirY = -1.0
		}
		apex := mtrcwVec3{0, yBase + dirY*0.038, 0.033}
		left := mtrcwVec3{-0.052, yBase, 0.033}
		right := mtrcwVec3{0.052, yBase, 0.033}
		mtrcwAddBeam(mats.metalAccent, left, apex, 0.011, 0.009)
		mtrcwAddBeam(mats.metalAccent, apex, right, 0.011, 0.009)
	}
	// Vertical runic gold side borders
	for _, side := range []float64{-1.0, 1.0} {
		mtrcwAddBox(mats.metalAccent, side*0.086, 0.265, 0.026, 0.012, 0.135, 0.010)
	}

	// Heavy bolted hexagonal bronze rivets
	hexBolts := [][2]float64{
		{-0.068, 0.058}, {0.068, 0.058},
		{-0.068, 0.458}, {0.068, 0.458},
		{-0.096, 0.265}, {0.096, 0.265},
	}
	for _, hb := range hexBolts {
		mtrcwAddPrismAxis(mats.metalAccent,
			mtrcwVec3{hb[0], hb[1], 0.020},
			mtrcwVec3{hb[0], hb[1], 0.036},
			0.012, 0.010, 6, 0, false, true)
	}

	// 2. Heavy cantilevered stepped architectural bronze bracket arm & angular gusset
	mtrcwAddBox(mats.metalPrimary, 0, 0.265, 0.115, 0.054, 0.044, 0.185)
	mtrcwAddBox(mats.metalAccent, 0, 0.289, 0.115, 0.062, 0.009, 0.190)
	// Stepped underside architectural corbel blocks
	mtrcwAddBox(mats.metalPrimary, 0, 0.222, 0.082, 0.044, 0.044, 0.118)
	mtrcwAddBox(mats.metalPrimary, 0, 0.178, 0.055, 0.036, 0.046, 0.065)
	// Diagonal angular gusset brace
	mtrcwAddBeam(mats.metalAccent, mtrcwVec3{0, 0.140, 0.030}, mtrcwVec3{0, 0.255, 0.195}, 0.020, 0.022)

	// 3. Faceted octagonal bronze pillar & octagonal coal-brazier cup
	cupCenterX := 0.0
	cupCenterZ := 0.215
	// Lower octagonal counterweight finial below the bracket arm
	mtrcwAddPrismAxis(mats.metalPrimary,
		mtrcwVec3{cupCenterX, 0.245, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.155, cupCenterZ},
		0.038, 0.018, 8, math.Pi/8.0, true, true)
	mtrcwAddPrismAxis(mats.metalAccent,
		mtrcwVec3{cupCenterX, 0.155, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.118, cupCenterZ},
		0.020, 0.004, 8, math.Pi/8.0, true, true)

	// Upper octagonal pedestal stem rising from the bracket
	mtrcwAddPrismAxis(mats.metalPrimary,
		mtrcwVec3{cupCenterX, 0.285, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.345, cupCenterZ},
		0.044, 0.036, 8, math.Pi/8.0, true, true)
	mtrcwAddPrismAxis(mats.metalAccent,
		mtrcwVec3{cupCenterX, 0.340, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.362, cupCenterZ},
		0.048, 0.048, 8, math.Pi/8.0, true, true)

	// Flared octagonal coal-brazier cup
	mtrcwAddPrismAxis(mats.metalPrimary,
		mtrcwVec3{cupCenterX, 0.360, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.455, cupCenterZ},
		0.048, 0.108, 8, math.Pi/8.0, true, true)
	// Dark forged iron inner bowl recessed slightly inside the rim
	mtrcwAddPrismAxis(mats.wrap,
		mtrcwVec3{cupCenterX, 0.440, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.468, cupCenterZ},
		0.088, 0.094, 8, math.Pi/8.0, true, true)
	// Heavy gold rim crown collar around the octagonal brazier
	mtrcwAddPrismAxis(mats.metalAccent,
		mtrcwVec3{cupCenterX, 0.452, cupCenterZ},
		mtrcwVec3{cupCenterX, 0.478, cupCenterZ},
		0.114, 0.116, 8, math.Pi/8.0, true, true)

	// Embossed geometric gold chevron plates & crenellations on each of the 8 faces
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Crenellated gold tooth on rim
		toothBase := mtrcwVec3{cupCenterX + ca*0.104, 0.476, cupCenterZ + sa*0.104}
		toothTop := mtrcwVec3{cupCenterX + ca*0.108, 0.506, cupCenterZ + sa*0.108}
		mtrcwAddBeam(mats.metalAccent, toothBase, toothTop, 0.026, 0.012)

		// Geometric chevron bar on the sloped octagonal bowl facet
		pLow := mtrcwVec3{cupCenterX + ca*0.072, 0.388, cupCenterZ + sa*0.072}
		tX, tZ := -sa*0.024, ca*0.024
		pL := mtrcwVec3{cupCenterX + ca*0.094 + tX, 0.432, cupCenterZ + sa*0.094 + tZ}
		pR := mtrcwVec3{cupCenterX + ca*0.094 - tX, 0.432, cupCenterZ + sa*0.094 - tZ}
		mtrcwAddBeam(mats.metalAccent, pLow, pL, 0.008, 0.008)
		mtrcwAddBeam(mats.metalAccent, pLow, pR, 0.008, 0.008)
	}

	// 4. Glowing forge-hot ember coals & multi-layer flame (or unlit charred coal bed)
	mtrcwAddFireCluster(mats, mtrcwVec3{cupCenterX, 0.466, cupCenterZ}, 0.082, 0.24, opts.Lit, rng)
}

// --- Bounds, Scaling, Grounding, and Assembly ---

func mtrcwComputeBounds(mats *mtrcwMats) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			hasVerts = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !hasVerts {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func mtrcwScaleAndGround(mats *mtrcwMats, targetW, targetD, targetH float64) {
	bMin, bMax, ok := mtrcwComputeBounds(mats)
	if !ok {
		return
	}
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}

	sx, sy, sz := 1.0, 1.0, 1.0
	setCount := 0
	scaleSum := 0.0
	if targetW > 0 {
		sx = targetW / curW
		setCount++
		scaleSum += sx
	}
	if targetH > 0 {
		sy = targetH / curH
		setCount++
		scaleSum += sy
	}
	if targetD > 0 {
		sz = targetD / curD
		setCount++
		scaleSum += sz
	}
	if setCount > 0 && setCount < 3 {
		avg := scaleSum / float64(setCount)
		if targetW == 0 {
			sx = avg
		}
		if targetH == 0 {
			sy = avg
		}
		if targetD == 0 {
			sz = avg
		}
	}

	minY := bMin[1]
	minZ := bMin[2]
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range mats.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32(float64(p.X) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - minZ) * sz),
			}
			n := sub.normals[i]
			nn := mtrcwNorm3(mtrcwVec3{
				x: float64(n.X) * invX,
				y: float64(n.Y) * invY,
				z: float64(n.Z) * invZ,
			})
			sub.normals[i] = mtrcwV3(nn)
		}
	}
}

type mtrcwMatSlot struct {
	name      string
	sub       *mtrcwSubmesh
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

func mtrcwBuild(opts mtrcwOptions) (*scenemodel.Built, mtrcwReport, error) {
	if !mtrcwValidStyle(opts.Style) {
		return nil, mtrcwReport{}, fmt.Errorf("gen mesh torch: invalid style %q", opts.Style)
	}

	rng := mtrcwNewRNG(opts.Seed)
	mats := mtrcwNewMats()

	switch opts.Style {
	case "dungeon":
		mtrcwBuildDungeon(mats, opts, rng)
	case "gothic":
		mtrcwBuildGothic(mats, opts, rng)
	case "dwarven":
		mtrcwBuildDwarven(mats, opts, rng)
	}

	mtrcwScaleAndGround(mats, opts.Width, opts.Depth, opts.Height)

	// Style-authentic PBR material palettes
	metalPrimaryCol := [3]float64{0.14, 0.14, 0.15}
	metalPrimaryRough := float32(0.56)
	metalPrimaryMetal := float32(0.84)

	metalAccentCol := [3]float64{0.25, 0.24, 0.23}
	metalAccentRough := float32(0.46)
	metalAccentMetal := float32(0.82)

	woodCol := [3]float64{0.28, 0.19, 0.12}
	woodRough := float32(0.82)
	woodMetal := float32(0.0)

	wrapCol := [3]float64{0.22, 0.17, 0.12}
	wrapRough := float32(0.90)
	wrapMetal := float32(0.0)

	switch opts.Style {
	case "gothic":
		metalPrimaryCol = [3]float64{0.12, 0.12, 0.14}
		metalPrimaryRough = 0.44
		metalPrimaryMetal = 0.88
		metalAccentCol = [3]float64{0.34, 0.34, 0.38}
		metalAccentRough = 0.34
		metalAccentMetal = 0.86
		woodCol = [3]float64{0.16, 0.11, 0.09}
		woodRough = 0.72
		wrapCol = [3]float64{0.26, 0.09, 0.09}
		wrapRough = 0.80
	case "dwarven":
		metalPrimaryCol = [3]float64{0.54, 0.37, 0.18}
		metalPrimaryRough = 0.36
		metalPrimaryMetal = 0.88
		metalAccentCol = [3]float64{0.82, 0.64, 0.22}
		metalAccentRough = 0.26
		metalAccentMetal = 0.94
		woodCol = [3]float64{0.20, 0.18, 0.17}
		woodRough = 0.76
		woodMetal = 0.12
		wrapCol = [3]float64{0.14, 0.13, 0.14}
		wrapRough = 0.62
		wrapMetal = 0.78
	}

	slots := []mtrcwMatSlot{
		{
			name:      "torch_metal_primary",
			sub:       mats.metalPrimary,
			color:     metalPrimaryCol,
			roughness: metalPrimaryRough,
			metallic:  metalPrimaryMetal,
		},
		{
			name:      "torch_metal_accent",
			sub:       mats.metalAccent,
			color:     metalAccentCol,
			roughness: metalAccentRough,
			metallic:  metalAccentMetal,
		},
		{
			name:      "torch_wood",
			sub:       mats.wood,
			color:     woodCol,
			roughness: woodRough,
			metallic:  woodMetal,
		},
		{
			name:      "torch_wrap",
			sub:       mats.wrap,
			color:     wrapCol,
			roughness: wrapRough,
			metallic:  wrapMetal,
		},
		{
			name:      "torch_char",
			sub:       mats.char,
			color:     [3]float64{0.06, 0.05, 0.05},
			roughness: 0.95,
			metallic:  0.0,
		},
		{
			name:      "torch_ember",
			sub:       mats.ember,
			color:     [3]float64{1.0, 0.26, 0.04},
			roughness: 0.35,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: 1.0 * mtrcwEmberEmissive,
				Y: 0.26 * mtrcwEmberEmissive,
				Z: 0.04 * mtrcwEmberEmissive,
			},
		},
		{
			name:      "torch_flame_outer",
			sub:       mats.flameOuter,
			color:     [3]float64{1.0, 0.42, 0.06},
			roughness: 0.20,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: 1.0 * mtrcwFlameOuterEm,
				Y: 0.40 * mtrcwFlameOuterEm,
				Z: 0.05 * mtrcwFlameOuterEm,
			},
		},
		{
			name:      "torch_flame_inner",
			sub:       mats.flameInner,
			color:     [3]float64{1.0, 0.92, 0.55},
			roughness: 0.12,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: 1.0 * mtrcwFlameInnerEm,
				Y: 0.86 * mtrcwFlameInnerEm,
				Z: 0.38 * mtrcwFlameInnerEm,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "torch_char", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("torchwall")
	if err := root.AddChild(node); err != nil {
		return nil, mtrcwReport{}, fmt.Errorf("gen mesh torch: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"torchwall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "torchwall",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax, _ := mtrcwComputeBounds(mats)
	bMin = mtrcwCleanVec3(bMin)
	bMax = mtrcwCleanVec3(bMax)

	rep := mtrcwReport{
		Style:       opts.Style,
		Width:       bMax[0] - bMin[0],
		Depth:       bMax[2] - bMin[2],
		Height:      bMax[1] - bMin[1],
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mtrcwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtrcwWriteGLB(outPath string, opts mtrcwOptions) (mtrcwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrcwReport{}, errors.New("gen mesh torch: output path is required")
	}

	built, rep, err := mtrcwBuild(opts)
	if err != nil {
		return mtrcwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrcwReport{}, fmt.Errorf("gen mesh torch: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mtrcwReport{}, fmt.Errorf("gen mesh torch: mkdir: %w", err)
	}
	if err := mtrcwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrcwReport{}, fmt.Errorf("gen mesh torch: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

func mtrcwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtorch-*.tmp")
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
