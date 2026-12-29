package meshpo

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
	mprcDefaultStyle  = "castle"
	mprcDefaultWidth  = 3.6
	mprcDefaultHeight = 4.4
	mprcDefaultDepth  = 1.3
	mprcDefaultOpen   = 0.25
	mprcDefaultSeed   = int64(1)

	mprcMinWidth  = 1.5
	mprcMaxWidth  = 16.0
	mprcMinHeight = 2.2
	mprcMaxHeight = 16.0
	mprcMinDepth  = 0.5
	mprcMaxDepth  = 6.0
)

var MeshportcullisCommand = &clikit.Command{
	Name:    "meshportcullis",
	Summary: "Generate procedural castle, dungeon, and fortress iron portcullis gatehouse GLBs",
	Define:  mprcDefine,
}

type mprcOptions struct {
	Style  string
	Width  float64
	Height float64
	Depth  float64
	Open   float64
	Seed   int64
}

type mprcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Depth     float64    `json:"depth"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprcResult struct {
	clikit.Result
	mprcReport
}

func mprcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		height  float64
		depth   float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprcDefaultStyle, "portcullis `style`: castle, dungeon, or fortress; kiln gen mesh gatehouse makes the building around one")
	fs.Float64Var(&width, "width", mprcDefaultWidth, "overall archway `width` in meters (1.5..16)")
	fs.Float64Var(&height, "height", mprcDefaultHeight, "overall archway `height` in meters (2.2..16)")
	fs.Float64Var(&depth, "depth", mprcDefaultDepth, "stone wall `depth` in meters (0.5..6)")
	fs.Float64Var(&open, "open", mprcDefaultOpen, "portcullis grate lift `factor` in [0, 1] (0 = sealed, 1 = raised)")
	fs.Int64Var(&seed, "seed", mprcDefaultSeed, "deterministic PRNG `seed` for masonry and iron variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh portcullis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh portcullis needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "castle", "dungeon", "fortress":
		default:
			return clikit.Usagef("-style must be castle, dungeon, or fortress, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mprcMinWidth || width > mprcMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mprcMinWidth, mprcMaxWidth, width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mprcMinHeight || height > mprcMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mprcMinHeight, mprcMaxHeight, height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mprcMinDepth || depth > mprcMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mprcMinDepth, mprcMaxDepth, depth)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mprcOptions{
			Style:  style,
			Width:  width,
			Height: height,
			Depth:  depth,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mprcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshportcullis"},
			mprcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2gm x %.2gm x %.2gm, open=%.2f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Open, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mprcRNG struct {
	state uint64
}

func mprcNewRNG(seed int64) *mprcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprcRNG{state: s}
}

func (r *mprcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mprcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mprcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mprcVec3 struct {
	x, y, z float64
}

func mprcAdd(a, b mprcVec3) mprcVec3           { return mprcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mprcSub(a, b mprcVec3) mprcVec3           { return mprcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mprcScale(a mprcVec3, s float64) mprcVec3 { return mprcVec3{a.x * s, a.y * s, a.z * s} }
func mprcDot(a, b mprcVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mprcCross(a, b mprcVec3) mprcVec3 {
	return mprcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mprcLen(v mprcVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mprcNorm(v mprcVec3) mprcVec3 {
	l := mprcLen(v)
	if l < 1e-12 {
		return mprcVec3{0, 1, 0}
	}
	return mprcVec3{v.x / l, v.y / l, v.z / l}
}

func mprcOrthoBasis(axis mprcVec3) (mprcVec3, mprcVec3, mprcVec3) {
	n := mprcNorm(axis)
	ref := mprcVec3{0, 1, 0}
	if math.Abs(mprcDot(n, ref)) > 0.92 {
		ref = mprcVec3{1, 0, 0}
	}
	u := mprcNorm(mprcCross(ref, n))
	v := mprcNorm(mprcCross(n, u))
	return u, v, n
}

type mprcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mprcSubmesh) addVertex(p, n mprcVec3, u, v float64) uint32 {
	nn := mprcNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mprcSubmesh) addTri(a, b, c mprcVec3) {
	ab := mprcSub(b, a)
	ac := mprcSub(c, a)
	n := mprcCross(ab, ac)
	if mprcLen(n) < 1e-12 {
		return
	}
	n = mprcNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mprcSubmesh) addQuad(a, b, c, d mprcVec3) {
	n := mprcCross(mprcSub(b, a), mprcSub(c, a))
	if mprcLen(n) < 1e-12 {
		n = mprcCross(mprcSub(c, a), mprcSub(d, a))
		if mprcLen(n) < 1e-12 {
			return
		}
	}
	n = mprcNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 1, 1)
	i3 := s.addVertex(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mprcSubmesh) addOrientedBox(center, ux, uy, uz mprcVec3, hx, hy, hz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	vx := mprcScale(mprcNorm(ux), hx)
	vy := mprcScale(mprcNorm(uy), hy)
	vz := mprcScale(mprcNorm(uz), hz)
	p := func(sx, sy, sz float64) mprcVec3 {
		return mprcAdd(center, mprcAdd(mprcAdd(mprcScale(vx, sx), mprcScale(vy, sy)), mprcScale(vz, sz)))
	}
	// +Y, -Y, +X, -X, +Z, -Z faces with outward CCW winding.
	s.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
	s.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	s.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	s.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
}

func (s *mprcSubmesh) addBox(center mprcVec3, sx, sy, sz float64) {
	s.addOrientedBox(center, mprcVec3{1, 0, 0}, mprcVec3{0, 1, 0}, mprcVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

// addTaperedBox adds a frustum box tapering from bottom (bx, bz) to top (tx, tz) over height sy.
func (s *mprcSubmesh) addTaperedBox(baseCenter mprcVec3, bx, bz, tx, tz, sy float64) {
	if sy <= 1e-9 || bx <= 1e-9 || bz <= 1e-9 || tx <= 1e-9 || tz <= 1e-9 {
		return
	}
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5
	y0, y1 := baseCenter.y, baseCenter.y+sy
	cx, cz := baseCenter.x, baseCenter.z

	b0 := mprcVec3{cx - hbx, y0, cz + hbz}
	b1 := mprcVec3{cx + hbx, y0, cz + hbz}
	b2 := mprcVec3{cx + hbx, y0, cz - hbz}
	b3 := mprcVec3{cx - hbx, y0, cz - hbz}

	t0 := mprcVec3{cx - htx, y1, cz + htz}
	t1 := mprcVec3{cx + htx, y1, cz + htz}
	t2 := mprcVec3{cx + htx, y1, cz - htz}
	t3 := mprcVec3{cx - htx, y1, cz - htz}

	s.addQuad(t0, t1, t2, t3) // +Y
	s.addQuad(b3, b2, b1, b0) // -Y
	s.addQuad(b0, b1, t1, t0) // +Z
	s.addQuad(b2, b3, t3, t2) // -Z
	s.addQuad(b1, b2, t2, t1) // +X
	s.addQuad(b3, b0, t0, t3) // -X
}

// addDownSpike builds a four-sided forged pyramid spike pointing downward (-Y) from baseCenter.
func (s *mprcSubmesh) addDownSpike(baseCenter mprcVec3, baseW, baseD, length float64) {
	if baseW <= 1e-9 || baseD <= 1e-9 || length <= 1e-9 {
		return
	}
	hw, hd := baseW*0.5, baseD*0.5
	y0 := baseCenter.y
	p0 := mprcVec3{baseCenter.x - hw, y0, baseCenter.z + hd}
	p1 := mprcVec3{baseCenter.x + hw, y0, baseCenter.z + hd}
	p2 := mprcVec3{baseCenter.x + hw, y0, baseCenter.z - hd}
	p3 := mprcVec3{baseCenter.x - hw, y0, baseCenter.z - hd}
	tip := mprcVec3{baseCenter.x, y0 - length, baseCenter.z}

	// Top cap (+Y) and four outward-facing triangular sides.
	s.addQuad(p0, p1, p2, p3)
	s.addTri(p1, p0, tip)
	s.addTri(p2, p1, tip)
	s.addTri(p3, p2, tip)
	s.addTri(p0, p3, tip)
}

// addUpSpike builds a four-sided forged pyramid finial pointing upward (+Y) from baseCenter.
func (s *mprcSubmesh) addUpSpike(baseCenter mprcVec3, baseW, baseD, length float64) {
	if baseW <= 1e-9 || baseD <= 1e-9 || length <= 1e-9 {
		return
	}
	hw, hd := baseW*0.5, baseD*0.5
	y0 := baseCenter.y
	p0 := mprcVec3{baseCenter.x - hw, y0, baseCenter.z + hd}
	p1 := mprcVec3{baseCenter.x + hw, y0, baseCenter.z + hd}
	p2 := mprcVec3{baseCenter.x + hw, y0, baseCenter.z - hd}
	p3 := mprcVec3{baseCenter.x - hw, y0, baseCenter.z - hd}
	tip := mprcVec3{baseCenter.x, y0 + length, baseCenter.z}

	s.addQuad(p3, p2, p1, p0)
	s.addTri(p0, p1, tip)
	s.addTri(p1, p2, tip)
	s.addTri(p2, p3, tip)
	s.addTri(p3, p0, tip)
}

func (s *mprcSubmesh) addCylinder(p0, p1 mprcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mprcSub(p1, p0)
	h := mprcLen(axis)
	if h < 1e-9 || segs < 3 {
		return
	}
	u, v, n := mprcOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mprcAdd(mprcScale(u, ca), mprcScale(v, sa))
		sideNorm := mprcNorm(mprcAdd(radDir, mprcScale(n, slope)))
		q0 := mprcAdd(p0, mprcScale(radDir, r0))
		q1 := mprcAdd(p1, mprcScale(radDir, r1))
		ring0[i] = s.addVertex(q0, sideNorm, t, 0)
		ring1[i] = s.addVertex(q1, sideNorm, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1])
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		cn := mprcScale(n, -1)
		cIdx := s.addVertex(p0, cn, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mprcAdd(mprcScale(u, ca), mprcScale(v, sa))
			cRing[i] = s.addVertex(mprcAdd(p0, mprcScale(radDir, r0)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cRing[i+1], cRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cn := n
		cIdx := s.addVertex(p1, cn, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mprcAdd(mprcScale(u, ca), mprcScale(v, sa))
			cRing[i] = s.addVertex(mprcAdd(p1, mprcScale(radDir, r1)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cRing[i], cRing[i+1])
		}
	}
}

func (s *mprcSubmesh) addTorus(center, axis mprcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, n := mprcOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mprcAdd(mprcScale(u, cp), mprcScale(v, sp))
		ringCenter := mprcAdd(center, mprcScale(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			norm := mprcAdd(mprcScale(radDir, ct), mprcScale(n, st))
			pos := mprcAdd(ringCenter, mprcScale(norm, minorR))
			row[j] = s.addVertex(pos, norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

func (s *mprcSubmesh) addSphere(center mprcVec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 || segs < 6 || rings < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		tv := float64(r) / float64(rings)
		lat := (tv - 0.5) * math.Pi
		clat, slat := math.Cos(lat), math.Sin(lat)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			lon := tu * 2 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			nx, ny, nz := clat*clon, slat, clat*slon
			pos := mprcVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
			norm := mprcNorm(mprcVec3{nx / rx, ny / ry, nz / rz})
			row[i] = s.addVertex(pos, norm, tu, tv)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r][i+1]
			c := grid[r+1][i+1]
			d := grid[r+1][i]
			if r > 0 {
				s.indices = append(s.indices, a, c, b)
			}
			if r < rings-1 {
				s.indices = append(s.indices, a, d, c)
			}
		}
	}
}

// addChain builds alternating interlocking forged chain links from p0 to p1.
func (s *mprcSubmesh) addChain(p0, p1 mprcVec3, linkR, wireR float64, rng *mprcRNG) {
	delta := mprcSub(p1, p0)
	dist := mprcLen(delta)
	if dist < linkR*0.6 {
		return
	}
	u, v, dir := mprcOrthoBasis(delta)
	step := linkR * 1.48
	count := int(math.Max(1, math.Round(dist/step)))
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		pos := mprcAdd(p0, mprcScale(dir, t*dist))
		axis := u
		if i%2 == 1 {
			axis = v
		}
		jitter := rng.rangeF(-0.18, 0.18)
		cj, sj := math.Cos(jitter), math.Sin(jitter)
		rotAxis := mprcNorm(mprcAdd(mprcScale(axis, cj), mprcScale(mprcCross(dir, axis), sj)))
		s.addTorus(pos, rotAxis, linkR, wireR, 10, 6)
	}
}

type mprcRig struct {
	stone      *mprcSubmesh
	stoneTrim  *mprcSubmesh
	iron       *mprcSubmesh
	ironAccent *mprcSubmesh
	wood       *mprcSubmesh
	chain      *mprcSubmesh
	glow       *mprcSubmesh
}

func mprcNewRig() *mprcRig {
	return &mprcRig{
		stone:      &mprcSubmesh{},
		stoneTrim:  &mprcSubmesh{},
		iron:       &mprcSubmesh{},
		ironAccent: &mprcSubmesh{},
		wood:       &mprcSubmesh{},
		chain:      &mprcSubmesh{},
		glow:       &mprcSubmesh{},
	}
}

func (r *mprcRig) all() []*mprcSubmesh {
	return []*mprcSubmesh{r.stone, r.stoneTrim, r.iron, r.ironAccent, r.wood, r.chain, r.glow}
}

// mprcAddGroovedPier builds a stone jamb pier with a recessed vertical portcullis guide groove on its inner face.
// innerSide = +1 means the archway opening is to the +X side of the pier (left pier);
// innerSide = -1 means the archway opening is to the -X side of the pier (right pier).
func mprcAddGroovedPier(rig *mprcRig, centerX, y0, y1, pierW, depth, grooveW, grooveD float64, innerSide float64, courses int, rng *mprcRNG, rough float64) {
	h := y1 - y0
	if h <= 1e-6 || courses < 1 {
		return
	}
	// Outer solid body (away from the inner groove).
	solidW := pierW - grooveD
	if solidW < pierW*0.45 {
		solidW = pierW * 0.45
		grooveD = pierW - solidW
	}
	solidCenterX := centerX - innerSide*(grooveD*0.5)
	cheekD := (depth - grooveW) * 0.5
	if cheekD < depth*0.18 {
		cheekD = depth * 0.18
	}
	cheekCenterX := centerX + innerSide*(pierW*0.5-grooveD*0.5)
	cheekZOff := (grooveW + cheekD) * 0.5

	courseH := h / float64(courses)
	for i := 0; i < courses; i++ {
		cy := y0 + (float64(i)+0.5)*courseH
		bh := courseH * 0.96
		// Subtle ashlar stone variation per course.
		dx := rng.rangeF(-rough, rough)
		dz := rng.rangeF(-rough*1.4, rough*1.4)
		target := rig.stone
		if i%3 == 0 && rough > 0.015 {
			target = rig.stoneTrim
		}
		target.addBox(mprcVec3{solidCenterX + dx, cy, dz}, solidW, bh, depth+math.Abs(dz)*0.5)
		// Front and back guide cheeks framing the vertical portcullis channel.
		rig.stone.addBox(mprcVec3{cheekCenterX, cy, cheekZOff}, grooveD, bh, cheekD)
		rig.stone.addBox(mprcVec3{cheekCenterX, cy, -cheekZOff}, grooveD, bh, cheekD)
	}
}

// mprcAddGothicArch builds a pointed gothic arch of stone voussoirs, proud keystone, and backing spandrel blocks.
func mprcAddGothicArch(rig *mprcRig, centerX, springY, spanW, archRise, depth, ringThick, topY float64, segs int, rng *mprcRNG) {
	halfSpan := spanW * 0.5
	// Build two symmetric curved ribs meeting at a pointed apex (centerX, springY + archRise).
	// Each half-arch uses a smooth quadratic arc from (centerX +/- halfSpan, springY) to (centerX, springY + archRise).
	evalSide := func(side, t float64) (float64, float64) {
		// side = -1 (left) or +1 (right), t in [0, 1] from springline to apex.
		ang := t * (math.Pi * 0.5)
		x := centerX + side*halfSpan*math.Pow(math.Cos(ang), 1.15)
		y := springY + archRise*math.Sin(ang)
		return x, y
	}

	for _, side := range []float64{-1, 1} {
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			tm := 0.5 * (t0 + t1)
			x0, y0 := evalSide(side, t0)
			x1, y1 := evalSide(side, t1)
			xm, ym := evalSide(side, tm)

			tangent := mprcNorm(mprcVec3{x1 - x0, y1 - y0, 0})
			// Outward normal pointing away from the arch opening.
			outN := mprcVec3{-tangent.y * side, tangent.x * side, 0}
			if outN.y < 0 {
				outN = mprcScale(outN, -1)
			}
			outN = mprcNorm(outN)
			segLen := mprcLen(mprcVec3{x1 - x0, y1 - y0, 0}) * 1.06

			// Voussoir stone proudly projecting slightly past the wall face.
			vCenter := mprcAdd(mprcVec3{xm, ym, 0}, mprcScale(outN, ringThick*0.5))
			proudD := depth + 0.08 + rng.rangeF(-0.012, 0.016)
			rig.stoneTrim.addOrientedBox(vCenter, tangent, outN, mprcVec3{0, 0, 1}, segLen*0.5, ringThick*0.5, proudD*0.5)

			// Spandrel masonry filling from the extrados up to topY (with a slot in the center for the portcullis).
			extradosY := vCenter.y + ringThick*0.42
			if topY > extradosY+0.02 {
				spandrelH := topY - extradosY
				spandrelW := math.Abs(x1-x0)*1.12 + 0.06
				// Split front/back spandrel cheeks so the portcullis can rise cleanly inside the wall.
				slotW := depth * 0.24
				cheekD := (depth - slotW) * 0.5
				cz := (slotW + cheekD) * 0.5
				rig.stone.addBox(mprcVec3{xm, extradosY + spandrelH*0.5, cz}, spandrelW, spandrelH, cheekD)
				rig.stone.addBox(mprcVec3{xm, extradosY + spandrelH*0.5, -cz}, spandrelW, spandrelH, cheekD)
			}
		}
	}

	// Prominent carved keystone at the pointed apex.
	apexY := springY + archRise + ringThick*0.46
	rig.stoneTrim.addTaperedBox(
		mprcVec3{centerX, apexY - ringThick*0.65, 0},
		ringThick*0.72, depth+0.16,
		ringThick*1.12, depth+0.20,
		ringThick*1.32,
	)
}

// mprcAddTorchSconce builds a medieval forged-iron wall torch bracket, wooden shaft, iron fire basket, and glowing flame.
func mprcAddTorchSconce(rig *mprcRig, mountPos mprcVec3, scale float64, rng *mprcRNG) {
	// Wall mounting backplate & rivets.
	rig.iron.addBox(mountPos, 0.14*scale, 0.34*scale, 0.03*scale)
	for _, dy := range []float64{-0.12, 0.12} {
		rig.ironAccent.addSphere(mprcVec3{mountPos.x, mountPos.y + dy*scale, mountPos.z + 0.02*scale}, 0.018*scale, 0.018*scale, 0.012*scale, 8, 5)
	}

	// Angled iron bracket arm & collar ring.
	collarPos := mprcVec3{mountPos.x, mountPos.y + 0.03*scale, mountPos.z + 0.22*scale}
	rig.iron.addCylinder(
		mprcVec3{mountPos.x, mountPos.y - 0.04*scale, mountPos.z + 0.01*scale},
		collarPos,
		0.018*scale, 0.016*scale, 8, true, true,
	)
	rig.iron.addTorus(collarPos, mprcVec3{0, 1, 0}, 0.055*scale, 0.014*scale, 12, 6)

	// Angled wooden torch shaft leaning slightly forward (+Z).
	shaftBot := mprcVec3{collarPos.x, collarPos.y - 0.26*scale, collarPos.z - 0.05*scale}
	shaftTop := mprcVec3{collarPos.x, collarPos.y + 0.22*scale, collarPos.z + 0.05*scale}
	rig.wood.addCylinder(shaftBot, shaftTop, 0.022*scale, 0.036*scale, 10, true, true)

	// Forged iron fire cage rings & vertical basket ribs.
	rig.iron.addTorus(mprcVec3{shaftTop.x, shaftTop.y + 0.02*scale, shaftTop.z}, mprcVec3{0, 1, 0}, 0.078*scale, 0.011*scale, 12, 6)
	rig.iron.addTorus(mprcVec3{shaftTop.x, shaftTop.y + 0.11*scale, shaftTop.z}, mprcVec3{0, 1, 0}, 0.095*scale, 0.010*scale, 12, 6)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2 * math.Pi / 6.0)
		b0 := mprcVec3{shaftTop.x + math.Cos(ang)*0.04*scale, shaftTop.y - 0.01*scale, shaftTop.z + math.Sin(ang)*0.04*scale}
		b1 := mprcVec3{shaftTop.x + math.Cos(ang)*0.095*scale, shaftTop.y + 0.13*scale, shaftTop.z + math.Sin(ang)*0.095*scale}
		rig.iron.addCylinder(b0, b1, 0.008*scale, 0.007*scale, 6, true, true)
	}

	// Emissive flame core & tongues.
	flameBase := mprcVec3{shaftTop.x, shaftTop.y + 0.10*scale, shaftTop.z}
	rig.glow.addSphere(flameBase, 0.068*scale, 0.115*scale, 0.068*scale, 10, 7)
	for i := 0; i < 3; i++ {
		ox := rng.rangeF(-0.028, 0.028) * scale
		oz := rng.rangeF(-0.028, 0.028) * scale
		rig.glow.addUpSpike(mprcVec3{flameBase.x + ox, flameBase.y + 0.05*scale, flameBase.z + oz}, 0.055*scale, 0.055*scale, rng.rangeF(0.12, 0.19)*scale)
	}
}

// mprcAddCoalBrazier builds a hammered-iron coal brazier on a stepped basalt pedestal with glowing embers.
func mprcAddCoalBrazier(rig *mprcRig, basePos mprcVec3, scale float64, rng *mprcRNG) {
	// Stepped basalt pedestal.
	rig.stoneTrim.addTaperedBox(basePos, 0.62*scale, 0.62*scale, 0.50*scale, 0.50*scale, 0.16*scale)
	rig.stone.addTaperedBox(mprcVec3{basePos.x, basePos.y + 0.16*scale, basePos.z}, 0.44*scale, 0.44*scale, 0.36*scale, 0.36*scale, 0.62*scale)
	rig.stoneTrim.addTaperedBox(mprcVec3{basePos.x, basePos.y + 0.78*scale, basePos.z}, 0.42*scale, 0.42*scale, 0.54*scale, 0.54*scale, 0.12*scale)

	bowlY := basePos.y + 0.90*scale
	// Iron tripod/ring stand & hammered fire bowl.
	rig.iron.addCylinder(mprcVec3{basePos.x, bowlY, basePos.z}, mprcVec3{basePos.x, bowlY + 0.24*scale, basePos.z}, 0.18*scale, 0.34*scale, 8, true, true)
	rig.ironAccent.addTorus(mprcVec3{basePos.x, bowlY + 0.24*scale, basePos.z}, mprcVec3{0, 1, 0}, 0.34*scale, 0.032*scale, 16, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*(math.Pi*0.5) + math.Pi*0.25
		cx := basePos.x + math.Cos(ang)*0.34*scale
		cz := basePos.z + math.Sin(ang)*0.34*scale
		rig.ironAccent.addUpSpike(mprcVec3{cx, bowlY + 0.25*scale, cz}, 0.055*scale, 0.055*scale, 0.14*scale)
	}

	// Glowing ember mound & hot coals.
	coalY := bowlY + 0.25*scale
	rig.glow.addSphere(mprcVec3{basePos.x, coalY, basePos.z}, 0.26*scale, 0.11*scale, 0.26*scale, 12, 6)
	for i := 0; i < 7; i++ {
		ang := float64(i) * (2 * math.Pi / 7.0)
		rad := rng.rangeF(0.06, 0.20) * scale
		rCoal := rng.rangeF(0.035, 0.065) * scale
		rig.glow.addSphere(
			mprcVec3{basePos.x + math.Cos(ang)*rad, coalY + rng.rangeF(0.02, 0.08)*scale, basePos.z + math.Sin(ang)*rad},
			rCoal, rCoal*0.8, rCoal, 8, 5,
		)
	}
}

// mprcBuildCastle constructs the monumental gothic carved-stone castle archway portcullis.
func mprcBuildCastle(rig *mprcRig, opts mprcOptions, rng *mprcRNG) {
	W, H, D := opts.Width, opts.Height, opts.Depth
	pierW := W * 0.21
	openW := W - 2*pierW
	plinthH := math.Min(0.38, H*0.09)
	springY := H * 0.56
	archRise := math.Min(openW*0.44, H*0.25)
	corniceY := H - math.Min(0.46, H*0.11)
	grooveW := D * 0.22
	grooveD := math.Min(0.14, pierW*0.26)

	// Ground threshold stone sill with subtle chamfered edge.
	rig.stoneTrim.addBox(mprcVec3{0, 0.04, 0}, W+0.12, 0.08, D+0.18)

	// Stepped plinth bases for left and right piers.
	leftX := -(openW*0.5 + pierW*0.5)
	rightX := openW*0.5 + pierW*0.5
	for _, px := range []float64{leftX, rightX} {
		rig.stoneTrim.addTaperedBox(mprcVec3{px, 0.08, 0}, pierW+0.18, D+0.20, pierW+0.06, D+0.08, plinthH)
		// Capital / impost molding at arch springline.
		rig.stoneTrim.addTaperedBox(mprcVec3{px, springY - 0.14, 0}, pierW+0.04, D+0.06, pierW+0.16, D+0.18, 0.16)
	}

	// Ashlar jamb piers with recessed vertical portcullis guide grooves.
	courses := int(math.Max(5, math.Round((springY-plinthH)/0.38)))
	mprcAddGroovedPier(rig, leftX, 0.08+plinthH, springY-0.14, pierW, D, grooveW, grooveD, +1, courses, rng, 0.012)
	mprcAddGroovedPier(rig, rightX, 0.08+plinthH, springY-0.14, pierW, D, grooveW, grooveD, -1, courses, rng, 0.012)

	// Upper flanking pier masonry above springline up to cornice.
	upperH := corniceY - (springY + 0.02)
	if upperH > 0.05 {
		upperCourses := int(math.Max(2, math.Round(upperH/0.40)))
		mprcAddGroovedPier(rig, leftX, springY+0.02, corniceY, pierW, D, grooveW, grooveD, +1, upperCourses, rng, 0.010)
		mprcAddGroovedPier(rig, rightX, springY+0.02, corniceY, pierW, D, grooveW, grooveD, -1, upperCourses, rng, 0.010)
	}

	// Pointed gothic arch voussoirs, proud keystone & split spandrel wall.
	ringThick := math.Min(0.32, pierW*0.42)
	mprcAddGothicArch(rig, 0, springY, openW, archRise, D, ringThick, corniceY, 9, rng)

	// Molded cornice lintel & crenelated castle battlements across the top.
	corniceH := math.Min(0.22, (H-corniceY)*0.48)
	rig.stoneTrim.addTaperedBox(mprcVec3{0, corniceY, 0}, W+0.08, D+0.10, W+0.26, D+0.26, corniceH)
	merlonY := corniceY + corniceH
	merlonH := math.Max(0.18, H-merlonY)
	merlonCount := int(math.Max(3, math.Round(W/0.78)))
	if merlonCount%2 == 0 {
		merlonCount++
	}
	pitch := (W + 0.12) / float64(merlonCount)
	for i := 0; i < merlonCount; i++ {
		if i%2 == 1 {
			continue
		}
		mx := -(W+0.12)*0.5 + (float64(i)+0.5)*pitch
		rig.stone.addBox(mprcVec3{mx, merlonY + merlonH*0.42, 0}, pitch*0.86, merlonH*0.84, D+0.10)
		rig.stoneTrim.addTaperedBox(mprcVec3{mx, merlonY + merlonH*0.84, 0}, pitch*0.94, D+0.18, pitch*0.80, D+0.06, merlonH*0.16)
	}

	// --- Heavy Oak-and-Iron Latticed Portcullis Grate ---
	grateW := openW + grooveD*1.55
	archClearH := springY + archRise*0.85
	grateH := archClearH * 0.84
	spikeLen := math.Min(0.24, grateH*0.09)
	maxLift := archClearH * 0.56
	baseBeamY := 0.08 + spikeLen + opts.Open*maxLift
	topBeamY := baseBeamY + grateH
	beamThick := math.Min(0.10, grooveW*0.42)

	vertBars := int(math.Max(5, math.Round(openW/0.38)))
	if vertBars%2 == 0 {
		vertBars++
	}
	horizBars := int(math.Max(4, math.Round(grateH/0.48)))

	// Vertical oak timbers clad with iron edge straps & bottom pyramid spikes.
	for i := 0; i < vertBars; i++ {
		t := float64(i) / float64(vertBars-1)
		bx := -grateW*0.5 + beamThick*0.6 + t*(grateW-beamThick*1.2)
		rig.wood.addBox(mprcVec3{bx, baseBeamY + grateH*0.5, 0}, beamThick*0.92, grateH, beamThick*0.86)
		// Front & rear vertical forged iron reinforcement straps.
		rig.iron.addBox(mprcVec3{bx, baseBeamY + grateH*0.5, beamThick * 0.47}, beamThick*0.56, grateH, beamThick*0.14)
		rig.iron.addBox(mprcVec3{bx, baseBeamY + grateH*0.5, -beamThick * 0.47}, beamThick*0.56, grateH, beamThick*0.14)

		// Forged pyramid spikes along the bottom edge (skipping the outer guide rails inside the groove).
		if i > 0 && i < vertBars-1 {
			rig.ironAccent.addDownSpike(mprcVec3{bx, baseBeamY - beamThick*0.48, 0}, beamThick*1.05, beamThick*0.95, spikeLen)
		}
	}

	// Horizontal oak crossbeams, iron banding & forged intersection rivets.
	for j := 0; j < horizBars; j++ {
		t := float64(j) / float64(horizBars-1)
		by := baseBeamY + t*grateH
		bh := beamThick * 0.96
		if j == 0 || j == horizBars-1 {
			bh = beamThick * 1.28
		}
		rig.wood.addBox(mprcVec3{0, by, 0}, grateW, bh, beamThick*0.92)
		rig.iron.addBox(mprcVec3{0, by, beamThick * 0.50}, grateW*0.98, bh*0.48, beamThick*0.12)
		rig.iron.addBox(mprcVec3{0, by, -beamThick * 0.50}, grateW*0.98, bh*0.48, beamThick*0.12)

		// Intersection forged iron collar plates and pyramid rivet heads.
		for i := 0; i < vertBars; i++ {
			ti := float64(i) / float64(vertBars-1)
			bx := -grateW*0.5 + beamThick*0.6 + ti*(grateW-beamThick*1.2)
			for _, sz := range []float64{-1, 1} {
				rig.ironAccent.addBox(mprcVec3{bx, by, sz * beamThick * 0.58}, beamThick*1.12, bh*0.86, beamThick*0.09)
				rig.ironAccent.addSphere(mprcVec3{bx, by, sz * beamThick * 0.65}, beamThick*0.24, beamThick*0.24, beamThick*0.14, 8, 5)
			}
		}
	}

	// --- Overhead Windlass Drum & Hoisting Chains ---
	windlassY := corniceY - 0.10
	windlassZ := -D*0.36 - 0.14
	drumSpan := openW * 0.72
	drumR := math.Min(0.16, D*0.14)

	// Stone corbel brackets supporting the rear windlass axle.
	for _, side := range []float64{-1, 1} {
		cx := side * (drumSpan*0.5 + 0.10)
		rig.stoneTrim.addBox(mprcVec3{cx, windlassY - 0.04, windlassZ + 0.14}, 0.18, 0.30, 0.34)
		rig.iron.addBox(mprcVec3{cx, windlassY, windlassZ}, 0.10, 0.14, 0.14)
	}
	// Timber windlass drum with iron banding & spoke handwheel.
	rig.wood.addCylinder(mprcVec3{-drumSpan * 0.5, windlassY, windlassZ}, mprcVec3{drumSpan * 0.5, windlassY, windlassZ}, drumR, drumR, 14, true, true)
	rig.iron.addCylinder(mprcVec3{-drumSpan*0.5 - 0.18, windlassY, windlassZ}, mprcVec3{drumSpan*0.5 + 0.18, windlassY, windlassZ}, drumR*0.32, drumR*0.32, 10, true, true)
	// Windlass handwheel on the right side (rotates with opts.Open).
	wheelX := drumSpan*0.5 + 0.22
	wheelR := drumR * 2.1
	rig.ironAccent.addTorus(mprcVec3{wheelX, windlassY, windlassZ}, mprcVec3{1, 0, 0}, wheelR, drumR*0.18, 16, 6)
	rotOffset := opts.Open * math.Pi * 2.5
	for k := 0; k < 6; k++ {
		ang := rotOffset + float64(k)*(math.Pi/3.0)
		spokeEnd := mprcVec3{wheelX, windlassY + math.Cos(ang)*wheelR*1.15, windlassZ + math.Sin(ang)*wheelR*1.15}
		rig.wood.addCylinder(mprcVec3{wheelX, windlassY, windlassZ}, spokeEnd, drumR*0.13, drumR*0.11, 8, true, true)
	}

	// Forged iron shackle rings on portcullis top beam & hoisting chains up to the windlass.
	chainXOff := openW * 0.32
	for _, side := range []float64{-1, 1} {
		cx := side * chainXOff
		shacklePos := mprcVec3{cx, topBeamY + beamThick*0.72, 0}
		rig.ironAccent.addTorus(shacklePos, mprcVec3{0, 0, 1}, beamThick*0.65, beamThick*0.18, 12, 6)
		// Pulley sheave at top of vertical channel.
		pulleyPos := mprcVec3{cx, windlassY, 0}
		rig.iron.addTorus(pulleyPos, mprcVec3{1, 0, 0}, drumR*0.72, drumR*0.16, 12, 6)
		// Vertical chain segment from shackle to pulley.
		if pulleyPos.y > shacklePos.y+0.08 {
			rig.chain.addChain(shacklePos, pulleyPos, 0.042, 0.013, rng)
		}
		// Horizontal chain segment from pulley to rear windlass drum.
		rig.chain.addChain(pulleyPos, mprcVec3{cx, windlassY, windlassZ + drumR*0.5}, 0.042, 0.013, rng)
	}

	// Flanking iron wall torch sconces on the front piers.
	torchY := springY * 0.72
	torchScale := math.Max(0.75, math.Min(1.25, H/4.4))
	mprcAddTorchSconce(rig, mprcVec3{leftX, torchY, D*0.5 + 0.015}, torchScale, rng)
	mprcAddTorchSconce(rig, mprcVec3{rightX, torchY, D*0.5 + 0.015}, torchScale, rng)
}

// mprcBuildDungeon constructs the gritty prison/catacomb iron-bar grate doorway with padlock chain & pull-lever.
func mprcBuildDungeon(rig *mprcRig, opts mprcOptions, rng *mprcRNG) {
	W, H, D := opts.Width, opts.Height, opts.Depth
	pierW := W * 0.22
	openW := W - 2*pierW
	lintelH := math.Min(0.68, H*0.19)
	clearH := H - lintelH - 0.08
	grooveW := D * 0.20
	grooveD := math.Min(0.11, pierW*0.24)

	// Worn stone threshold slab.
	rig.stone.addBox(mprcVec3{0, 0.04, 0}, W+0.08, 0.08, D+0.12)

	// Rough-hewn irregular stone block jambs with alternating protruding quoins.
	leftX := -(openW*0.5 + pierW*0.5)
	rightX := openW*0.5 + pierW*0.5
	courses := int(math.Max(6, math.Round(clearH/0.34)))
	mprcAddGroovedPier(rig, leftX, 0.08, 0.08+clearH, pierW, D, grooveW, grooveD, +1, courses, rng, 0.032)
	mprcAddGroovedPier(rig, rightX, 0.08, 0.08+clearH, pierW, D, grooveW, grooveD, -1, courses, rng, 0.032)

	// Heavy rough stone lintel blocks with segmented low barrel arch relief.
	lintelY := 0.08 + clearH
	lintelBlocks := 5
	blockW := (W + 0.14) / float64(lintelBlocks)
	slotW := D * 0.22
	cheekD := (D - slotW) * 0.5
	cz := (slotW + cheekD) * 0.5
	for i := 0; i < lintelBlocks; i++ {
		bx := -(W+0.14)*0.5 + (float64(i)+0.5)*blockW
		bh := lintelH * (0.94 + rng.rangeF(-0.04, 0.06))
		if i == lintelBlocks/2 {
			// Central keystone block slightly taller and proud.
			bh = lintelH * 1.10
		}
		target := rig.stone
		if i%2 == 0 {
			target = rig.stoneTrim
		}
		target.addBox(mprcVec3{bx, lintelY + bh*0.5, cz}, blockW*0.97, bh, cheekD+0.05)
		target.addBox(mprcVec3{bx, lintelY + bh*0.5, -cz}, blockW*0.97, bh, cheekD+0.05)
	}
	// Heavy cap slab across the top.
	rig.stoneTrim.addBox(mprcVec3{0, lintelY + lintelH + 0.05, 0}, W+0.20, 0.12, D+0.14)

	// --- Rusted Wrought-Iron Bar Portcullis Grate ---
	grateW := openW + grooveD*1.45
	grateH := clearH * 0.90
	spikeLen := math.Min(0.18, grateH*0.08)
	maxLift := clearH * 0.58
	grateBotY := 0.08 + spikeLen + opts.Open*maxLift
	grateTopY := grateBotY + grateH
	barR := math.Min(0.034, openW*0.018)

	barCount := int(math.Max(6, math.Round(openW/0.24)))
	for i := 0; i < barCount; i++ {
		t := float64(i) / float64(barCount-1)
		bx := -grateW*0.5 + barR*1.6 + t*(grateW-barR*3.2)
		rig.iron.addCylinder(
			mprcVec3{bx, grateBotY, 0},
			mprcVec3{bx, grateTopY, 0},
			barR, barR, 10, true, true,
		)
		// Forged pyramid lower spike tips.
		if i > 0 && i < barCount-1 {
			rig.ironAccent.addDownSpike(mprcVec3{bx, grateBotY, 0}, barR*2.2, barR*2.2, spikeLen)
		}
	}

	// Horizontal riveted crossbars & collar bands.
	crossCount := int(math.Max(3, math.Round(grateH/0.62)))
	for j := 0; j < crossCount; j++ {
		t := float64(j) / float64(crossCount-1)
		by := grateBotY + t*grateH
		ch := barR * 2.4
		if j == 0 || j == crossCount-1 {
			ch = barR * 3.1
		}
		rig.iron.addBox(mprcVec3{0, by, 0}, grateW, ch, barR*2.5)
		for i := 0; i < barCount; i++ {
			ti := float64(i) / float64(barCount-1)
			bx := -grateW*0.5 + barR*1.6 + ti*(grateW-barR*3.2)
			for _, sz := range []float64{-1, 1} {
				rig.ironAccent.addSphere(mprcVec3{bx, by, sz * barR * 1.35}, barR*0.55, barR*0.55, barR*0.35, 8, 5)
			}
		}
	}

	// Overhead hoisting chains rising into the lintel slot.
	for _, side := range []float64{-1, 1} {
		cx := side * openW * 0.30
		p0 := mprcVec3{cx, grateTopY + barR*1.8, 0}
		p1 := mprcVec3{cx, lintelY + lintelH*0.5, 0}
		rig.ironAccent.addTorus(p0, mprcVec3{0, 0, 1}, barR*1.7, barR*0.45, 10, 6)
		if p1.y > p0.y+0.06 {
			rig.chain.addChain(p0, p1, 0.036, 0.011, rng)
		}
	}

	// Heavy padlock & security chain anchored to the left jamb wall ring.
	wallRingPos := mprcVec3{leftX + pierW*0.46, 0.95, D * 0.34}
	rig.iron.addBox(mprcVec3{leftX + pierW*0.49, 0.95, D * 0.34}, 0.05, 0.14, 0.14)
	rig.ironAccent.addTorus(wallRingPos, mprcVec3{0, 0, 1}, 0.055, 0.014, 10, 6)
	lockAnchor := mprcVec3{-openW*0.5 + openW*0.18, math.Min(grateBotY+0.42, clearH*0.75), barR * 1.9}
	rig.chain.addChain(wallRingPos, lockAnchor, 0.032, 0.010, rng)
	// Heavy iron padlock body & shackle loop.
	rig.ironAccent.addBox(mprcVec3{lockAnchor.x, lockAnchor.y - 0.07, lockAnchor.z + 0.03}, 0.11, 0.14, 0.055)
	rig.iron.addTorus(mprcVec3{lockAnchor.x, lockAnchor.y + 0.01, lockAnchor.z + 0.03}, mprcVec3{0, 0, 1}, 0.036, 0.010, 10, 6)

	// Side wall-mounted pull-lever box on the right jamb (lever angle tracks opts.Open).
	leverBoxPos := mprcVec3{rightX, 1.25, D*0.5 + 0.06}
	rig.iron.addBox(leverBoxPos, 0.24, 0.42, 0.12)
	// Quadrant ratchet arc.
	rig.ironAccent.addBox(mprcVec3{leverBoxPos.x, leverBoxPos.y, leverBoxPos.z + 0.07}, 0.06, 0.34, 0.05)
	// Lever arm pivots from -40 deg (closed) to +40 deg (open).
	leverAng := (-0.70 + opts.Open*1.40)
	leverLen := 0.56
	pivot := mprcVec3{leverBoxPos.x, leverBoxPos.y, leverBoxPos.z + 0.06}
	leverTip := mprcVec3{
		pivot.x,
		pivot.y + math.Sin(leverAng)*leverLen,
		pivot.z + math.Cos(leverAng)*leverLen,
	}
	rig.ironAccent.addCylinder(pivot, leverTip, 0.018, 0.015, 8, true, true)
	handleDir := mprcNorm(mprcSub(leverTip, pivot))
	rig.wood.addCylinder(
		mprcAdd(leverTip, mprcScale(handleDir, -0.14)),
		mprcAdd(leverTip, mprcScale(handleDir, 0.06)),
		0.026, 0.028, 10, true, true,
	)

	// Dim catacomb wall torch sconce on the left pier front face.
	mprcAddTorchSconce(rig, mprcVec3{leftX, clearH * 0.72, D*0.5 + 0.015}, 0.78, rng)
}

// mprcBuildFortress constructs the massive dark-fantasy spiked iron double-archway portcullis with coal braziers.
func mprcBuildFortress(rig *mprcRig, opts mprcOptions, rng *mprcRNG) {
	W, H, D := opts.Width, opts.Height, opts.Depth
	outerPierW := W * 0.18
	midPierW := W * 0.12
	bayW := (W - 2*outerPierW - midPierW) * 0.5
	plinthH := math.Min(0.46, H*0.11)
	springY := H * 0.54
	archRise := math.Min(bayW*0.48, H*0.20)
	corniceY := H - math.Min(0.54, H*0.13)
	grooveW := D * 0.22
	grooveD := math.Min(0.11, midPierW*0.26)

	// Heavy basalt foundation threshold slab.
	rig.stoneTrim.addBox(mprcVec3{0, 0.05, 0}, W+0.34, 0.10, D+0.34)

	leftOuterX := -(midPierW*0.5 + bayW + outerPierW*0.5)
	rightOuterX := midPierW*0.5 + bayW + outerPierW*0.5
	leftBayX := -(midPierW*0.5 + bayW*0.5)
	rightBayX := midPierW*0.5 + bayW*0.5

	// Flanking chamfered/sloped basalt buttresses on outer edges.
	for _, side := range []float64{-1, 1} {
		px := side * (midPierW*0.5 + bayW + outerPierW*0.5)
		rig.stoneTrim.addTaperedBox(mprcVec3{px, 0.10, 0}, outerPierW+0.26, D+0.28, outerPierW+0.08, D+0.12, plinthH)
		// Heavy sloped front & side buttress spurs.
		buttX := px + side*(outerPierW*0.36)
		rig.stone.addTaperedBox(mprcVec3{buttX, 0.10, 0}, outerPierW*0.64, D+0.32, outerPierW*0.26, D+0.04, corniceY*0.86)
		// Armored iron corner plates on outer piers.
		rig.iron.addBox(mprcVec3{px, springY * 0.52, D*0.5 + 0.03}, outerPierW*0.72, 0.16, 0.06)
		rig.iron.addBox(mprcVec3{px, springY * 0.88, D*0.5 + 0.03}, outerPierW*0.72, 0.16, 0.06)
	}

	// Outer grooved piers and central twin-grooved basalt pier.
	courses := int(math.Max(5, math.Round((springY-plinthH)/0.42)))
	mprcAddGroovedPier(rig, leftOuterX, 0.10+plinthH, corniceY, outerPierW, D, grooveW, grooveD, +1, courses+2, rng, 0.015)
	mprcAddGroovedPier(rig, rightOuterX, 0.10+plinthH, corniceY, outerPierW, D, grooveW, grooveD, -1, courses+2, rng, 0.015)

	// Central pier plinth, shaft (with front/back cheeks framing grooves on both sides), and armored collar.
	rig.stoneTrim.addTaperedBox(mprcVec3{0, 0.10, 0}, midPierW+0.14, D+0.22, midPierW+0.04, D+0.08, plinthH)
	cheekD := (D - grooveW) * 0.5
	cz := (grooveW + cheekD) * 0.5
	rig.stone.addBox(mprcVec3{0, 0.10 + plinthH + (corniceY-0.10-plinthH)*0.5, 0}, midPierW-grooveD*1.2, corniceY-0.10-plinthH, D)
	rig.stone.addBox(mprcVec3{0, 0.10 + plinthH + (corniceY-0.10-plinthH)*0.5, cz}, midPierW, corniceY-0.10-plinthH, cheekD)
	rig.stone.addBox(mprcVec3{0, 0.10 + plinthH + (corniceY-0.10-plinthH)*0.5, -cz}, midPierW, corniceY-0.10-plinthH, cheekD)
	rig.ironAccent.addBox(mprcVec3{0, springY, 0}, midPierW+0.08, 0.18, D+0.14)

	// Twin gothic basalt archways.
	ringThick := math.Min(0.26, midPierW*0.62)
	mprcAddGothicArch(rig, leftBayX, springY, bayW, archRise, D, ringThick, corniceY, 7, rng)
	mprcAddGothicArch(rig, rightBayX, springY, bayW, archRise, D, ringThick, corniceY, 7, rng)

	// Heavy dark cornice & iron-spiked fortress battlements.
	corniceH := math.Min(0.24, (H-corniceY)*0.45)
	rig.stoneTrim.addTaperedBox(mprcVec3{0, corniceY, 0}, W+0.16, D+0.16, W+0.36, D+0.32, corniceH)
	parapetY := corniceY + corniceH
	parapetH := math.Max(0.22, H-parapetY)
	merlons := int(math.Max(5, math.Round(W/0.72)))
	if merlons%2 == 0 {
		merlons++
	}
	pitch := (W + 0.20) / float64(merlons)
	for i := 0; i < merlons; i++ {
		if i%2 == 1 {
			continue
		}
		mx := -(W+0.20)*0.5 + (float64(i)+0.5)*pitch
		rig.stone.addBox(mprcVec3{mx, parapetY + parapetH*0.36, 0}, pitch*0.84, parapetH*0.72, D+0.14)
		rig.iron.addBox(mprcVec3{mx, parapetY + parapetH*0.74, 0}, pitch*0.88, parapetH*0.10, D+0.18)
		// Forged iron parapet spikes along the fortress crown.
		rig.ironAccent.addUpSpike(mprcVec3{mx, parapetY + parapetH*0.79, D * 0.34}, 0.09, 0.09, parapetH*0.52)
		rig.ironAccent.addUpSpike(mprcVec3{mx, parapetY + parapetH*0.79, -D * 0.34}, 0.09, 0.09, parapetH*0.52)
	}

	// --- Dual Heavy Riveted Steel Lattice Portcullis Grates ---
	archClearH := springY + archRise*0.85
	grateH := archClearH * 0.84
	spikeLen := math.Min(0.30, grateH*0.12)
	maxLift := archClearH * 0.56
	grateBotY := 0.10 + spikeLen + opts.Open*maxLift
	grateTopY := grateBotY + grateH
	barThick := math.Min(0.085, grooveW*0.38)

	for _, bayX := range []float64{leftBayX, rightBayX} {
		grateW := bayW + grooveD*1.40
		vBars := int(math.Max(4, math.Round(bayW/0.32)))
		hBars := int(math.Max(4, math.Round(grateH/0.46)))

		// Vertical steel bars & double-length forged pyramid spikes.
		for i := 0; i < vBars; i++ {
			t := float64(i) / float64(vBars-1)
			bx := bayX - grateW*0.5 + barThick*0.6 + t*(grateW-barThick*1.2)
			rig.iron.addBox(mprcVec3{bx, grateBotY + grateH*0.5, 0}, barThick, grateH, barThick*0.92)
			if i > 0 && i < vBars-1 {
				rig.ironAccent.addDownSpike(mprcVec3{bx, grateBotY - barThick*0.45, 0}, barThick*1.25, barThick*1.15, spikeLen)
			}
		}

		// Horizontal riveted steel plates & studs.
		for j := 0; j < hBars; j++ {
			t := float64(j) / float64(hBars-1)
			by := grateBotY + t*grateH
			bh := barThick * 1.12
			if j == 0 || j == hBars-1 {
				bh = barThick * 1.48
			}
			rig.iron.addBox(mprcVec3{bayX, by, 0}, grateW, bh, barThick*1.08)
			for i := 0; i < vBars; i++ {
				ti := float64(i) / float64(vBars-1)
				bx := bayX - grateW*0.5 + barThick*0.6 + ti*(grateW-barThick*1.2)
				for _, sz := range []float64{-1, 1} {
					rig.ironAccent.addSphere(mprcVec3{bx, by, sz * barThick * 0.62}, barThick*0.34, barThick*0.34, barThick*0.20, 8, 5)
				}
			}
		}

		// Diagonal forged steel X-brace on the lower half of each portcullis leaf.
		diagH := grateH * 0.42
		diagW := grateW * 0.80
		diagLen := math.Hypot(diagW, diagH)
		diagMidY := grateBotY + grateH*0.30
		for _, dirSign := range []float64{-1, 1} {
			ux := mprcNorm(mprcVec3{diagW, dirSign * diagH, 0})
			uy := mprcNorm(mprcVec3{-ux.y, ux.x, 0})
			rig.ironAccent.addOrientedBox(
				mprcVec3{bayX, diagMidY, 0},
				ux, uy, mprcVec3{0, 0, 1},
				diagLen*0.5, barThick*0.36, barThick*0.62,
			)
		}

		// Overhead twin hoisting chains & iron pulley sheaves.
		for _, cSide := range []float64{-1, 1} {
			cx := bayX + cSide*bayW*0.26
			p0 := mprcVec3{cx, grateTopY + barThick*0.8, 0}
			p1 := mprcVec3{cx, corniceY - 0.08, 0}
			rig.ironAccent.addTorus(p0, mprcVec3{0, 0, 1}, barThick*0.75, barThick*0.22, 10, 6)
			rig.iron.addTorus(p1, mprcVec3{1, 0, 0}, 0.11, 0.024, 12, 6)
			if p1.y > p0.y+0.08 {
				rig.chain.addChain(p0, p1, 0.044, 0.014, rng)
			}
		}
	}

	// Flanking glowing coal braziers in front of the outer buttresses.
	brazierScale := math.Max(0.75, math.Min(1.25, H/4.6))
	brazierZ := D*0.5 + 0.48*brazierScale
	mprcAddCoalBrazier(rig, mprcVec3{leftOuterX, 0, brazierZ}, brazierScale, rng)
	mprcAddCoalBrazier(rig, mprcVec3{rightOuterX, 0, brazierZ}, brazierScale, rng)
}

func mprcBuildMaterials(style string) map[string]scenemodel.Material {
	opaque := func(name string, rgb [3]float64, metallic, roughness float64) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0},
			Metallic:  float32(metallic),
			Roughness: float32(roughness),
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		}
	}

	stoneCol := [3]float64{0.44, 0.43, 0.41}
	trimCol := [3]float64{0.55, 0.53, 0.49}
	ironCol := [3]float64{0.16, 0.17, 0.19}
	ironAccCol := [3]float64{0.34, 0.36, 0.39}
	woodCol := [3]float64{0.26, 0.17, 0.11}
	chainCol := [3]float64{0.20, 0.21, 0.23}
	glowCol := [3]float64{1.00, 0.56, 0.14}
	ironRough := 0.42

	switch style {
	case "dungeon":
		stoneCol = [3]float64{0.31, 0.30, 0.28}
		trimCol = [3]float64{0.39, 0.37, 0.34}
		ironCol = [3]float64{0.24, 0.18, 0.14}
		ironAccCol = [3]float64{0.36, 0.27, 0.21}
		woodCol = [3]float64{0.22, 0.15, 0.10}
		chainCol = [3]float64{0.26, 0.21, 0.18}
		glowCol = [3]float64{1.00, 0.48, 0.12}
		ironRough = 0.56
	case "fortress":
		stoneCol = [3]float64{0.18, 0.19, 0.21}
		trimCol = [3]float64{0.27, 0.28, 0.31}
		ironCol = [3]float64{0.13, 0.14, 0.16}
		ironAccCol = [3]float64{0.42, 0.44, 0.48}
		woodCol = [3]float64{0.19, 0.13, 0.09}
		chainCol = [3]float64{0.18, 0.19, 0.22}
		glowCol = [3]float64{1.00, 0.34, 0.08}
		ironRough = 0.36
	}

	return map[string]scenemodel.Material{
		"portcullis_stone":       opaque("portcullis_stone", stoneCol, 0.0, 0.88),
		"portcullis_stone_trim":  opaque("portcullis_stone_trim", trimCol, 0.0, 0.80),
		"portcullis_iron":        opaque("portcullis_iron", ironCol, 0.86, ironRough),
		"portcullis_iron_accent": opaque("portcullis_iron_accent", ironAccCol, 0.92, ironRough*0.78),
		"portcullis_wood":        opaque("portcullis_wood", woodCol, 0.0, 0.76),
		"portcullis_chain":       opaque("portcullis_chain", chainCol, 0.88, 0.40),
		"portcullis_glow": {
			Name:      "portcullis_glow",
			BaseColor: math3d.Vec4{X: float32(glowCol[0]), Y: float32(glowCol[1]), Z: float32(glowCol[2]), W: 1.0},
			Emissive:  math3d.Vec3{X: float32(glowCol[0] * 2.4), Y: float32(glowCol[1] * 2.4), Z: float32(glowCol[2] * 2.4)},
			Metallic:  0.0,
			Roughness: 0.25,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
	}
}

func mprcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mprcBuild(opts mprcOptions) (*scenemodel.Built, mprcReport, error) {
	rng := mprcNewRNG(opts.Seed)
	rig := mprcNewRig()

	switch opts.Style {
	case "castle":
		mprcBuildCastle(rig, opts, rng)
	case "dungeon":
		mprcBuildDungeon(rig, opts, rng)
	case "fortress":
		mprcBuildFortress(rig, opts, rng)
	default:
		return nil, mprcReport{}, fmt.Errorf("gen mesh portcullis: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mprcReport{}, errors.New("gen mesh portcullis: generated empty mesh")
	}
	if math.Abs(minY) > 1e-9 {
		for _, sub := range rig.all() {
			for i := range sub.positions {
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
			}
		}
	}

	mats := mprcBuildMaterials(opts.Style)
	type mprcSlot struct {
		name string
		sub  *mprcSubmesh
	}
	slots := []mprcSlot{
		{"portcullis_stone", rig.stone},
		{"portcullis_stone_trim", rig.stoneTrim},
		{"portcullis_iron", rig.iron},
		{"portcullis_iron_accent", rig.ironAccent},
		{"portcullis_wood", rig.wood},
		{"portcullis_chain", rig.chain},
		{"portcullis_glow", rig.glow},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[sl.name],
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "portcullis_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mprcReport{}, fmt.Errorf("gen mesh portcullis: build scene graph: %w", err)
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

	rep := mprcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Height:    opts.Height,
		Depth:     opts.Depth,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprcCleanVec3(bMin),
		BoundsMax: mprcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshportcullis-*.glb")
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

func mprcWriteGLB(outPath string, opts mprcOptions) (mprcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprcReport{}, errors.New("gen mesh portcullis: output path is required")
	}

	built, rep, err := mprcBuild(opts)
	if err != nil {
		return mprcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprcReport{}, fmt.Errorf("gen mesh portcullis: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprcReport{}, fmt.Errorf("gen mesh portcullis: mkdir: %w", err)
	}
	if err := mprcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprcReport{}, fmt.Errorf("gen mesh portcullis: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
