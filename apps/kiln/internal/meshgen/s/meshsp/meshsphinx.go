package meshsp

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

const (
	msphxDefaultStyle = "great"
	msphxDefaultLit   = true
	msphxDefaultSeed  = int64(1)
	msphxMinWidth     = 0.5
	msphxMaxWidth     = 40.0
	msphxMinDepth     = 0.8
	msphxMaxDepth     = 80.0
	msphxMinHeight    = 0.5
	msphxMaxHeight    = 40.0
)

var MeshsphinxCommand = &clikit.Command{
	Name:    "meshsphinx",
	Summary: "Generate procedural ancient desert sphinx monument GLBs (great, guardian, ruined)",
	Define:  msphxDefine,
}

type msphxOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type msphxReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msphxResult struct {
	clikit.Result
	msphxReport
}

func msphxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", msphxDefaultStyle, "sphinx monument `style`: great, guardian, or ruined")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0.5..40.0; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0.8..80.0; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0.5..40.0; 0 uses style default)")
	fs.BoolVar(&lit, "lit", msphxDefaultLit, "illuminate glowing temple brazier bowls and guardian eyes (false = extinguished)")
	fs.Int64Var(&seed, "seed", msphxDefaultSeed, "deterministic PRNG `seed` for weathering, sandbank, and rubble variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sphinx takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sphinx needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msphxValidStyle(styleNorm) {
			return clikit.Usagef("-style must be great, guardian, or ruined, got %q", style)
		}

		if err := msphxValidateDim("width", width, msphxMinWidth, msphxMaxWidth); err != nil {
			return err
		}
		if err := msphxValidateDim("depth", depth, msphxMinDepth, msphxMaxDepth); err != nil {
			return err
		}
		if err := msphxValidateDim("height", height, msphxMinHeight, msphxMaxHeight); err != nil {
			return err
		}

		opts := msphxOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msphxWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msphxResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsphinx"},
			msphxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msphxValidStyle(style string) bool {
	switch style {
	case "great", "guardian", "ruined":
		return true
	default:
		return false
	}
}

func msphxValidateDim(name string, val, lo, hi float64) error {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, val)
	}
	if val != 0 && (val < lo || val > hi) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, lo, hi, val)
	}
	return nil
}

func msphxDefaultDims(style string) (float64, float64, float64) {
	switch style {
	case "guardian":
		return 3.80, 8.60, 5.20
	case "ruined":
		return 4.80, 10.40, 4.90
	default: // great
		return 4.20, 10.80, 5.60
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type msphxRNG struct {
	state uint64
}

func msphxNewRNG(seed int64) *msphxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msphxRNG{state: s}
}

func (r *msphxRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msphxRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msphxRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// 3D Vector Math
// -----------------------------------------------------------------------------

type msphxVec3 struct {
	x, y, z float64
}

func msphxAdd(a, b msphxVec3) msphxVec3           { return msphxVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msphxSub(a, b msphxVec3) msphxVec3           { return msphxVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msphxScale(a msphxVec3, s float64) msphxVec3 { return msphxVec3{a.x * s, a.y * s, a.z * s} }
func msphxDot(a, b msphxVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func msphxCross(a, b msphxVec3) msphxVec3 {
	return msphxVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func msphxLen(a msphxVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func msphxNorm(a msphxVec3) msphxVec3 {
	l := msphxLen(a)
	if l <= 1e-12 {
		return msphxVec3{0, 1, 0}
	}
	return msphxVec3{a.x / l, a.y / l, a.z / l}
}

func msphxRotX(v msphxVec3, rad float64) msphxVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msphxVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func msphxRotY(v msphxVec3, rad float64) msphxVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msphxVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func msphxRotZ(v msphxVec3, rad float64) msphxVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return msphxVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func msphxRotEuler(v msphxVec3, rx, ry, rz float64) msphxVec3 {
	return msphxRotY(msphxRotX(msphxRotZ(v, rz), rx), ry)
}

func msphxBasisFromAxis(axis msphxVec3) (msphxVec3, msphxVec3, msphxVec3) {
	w := msphxNorm(axis)
	ref := msphxVec3{0, 1, 0}
	if math.Abs(msphxDot(w, ref)) > 0.92 {
		ref = msphxVec3{1, 0, 0}
	}
	u := msphxNorm(msphxCross(ref, w))
	v := msphxCross(w, u)
	return u, v, w
}

func msphxHexColor(r, g, b uint8) math3d.Vec4 {
	toLinear := func(c uint8) float32 {
		s := float64(c) / 255.0
		if s <= 0.04045 {
			return float32(s / 12.92)
		}
		return float32(math.Pow((s+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: toLinear(r), Y: toLinear(g), Z: toLinear(b), W: 1.0}
}

// -----------------------------------------------------------------------------
// Procedural Submesh & Primitive Builders
// -----------------------------------------------------------------------------

type msphxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msphxSubmesh) addVertex(p, n msphxVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := msphxNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msphxSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msphxSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *msphxSubmesh) addBox(center, size msphxVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *msphxSubmesh) addOrientedBox(center, size msphxVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type faceDef struct {
		n    msphxVec3
		pts  [4]msphxVec3
		uLen float64
		vLen float64
	}
	faces := [6]faceDef{
		{msphxVec3{1, 0, 0}, [4]msphxVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, size.z, size.y},
		{msphxVec3{-1, 0, 0}, [4]msphxVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, size.z, size.y},
		{msphxVec3{0, 1, 0}, [4]msphxVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, size.x, size.z},
		{msphxVec3{0, -1, 0}, [4]msphxVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, size.x, size.z},
		{msphxVec3{0, 0, 1}, [4]msphxVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, size.x, size.y},
		{msphxVec3{0, 0, -1}, [4]msphxVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, size.x, size.y},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := msphxRotEuler(f.n, rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rp := msphxAdd(center, msphxRotEuler(f.pts[i], rx, ry, rz))
			idx[i] = s.addVertex(rp, rn, uvs[i][0]*f.uLen, uvs[i][1]*f.vLen)
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// addTrapezoidBox builds a frustum/tapered box with bottom size (bw, bd) at -h/2 and top size (tw, td) at +h/2.
func (s *msphxSubmesh) addTrapezoidBox(center msphxVec3, bw, bd, tw, td, h, rx, ry, rz float64) {
	bhx, bhz := bw*0.5, bd*0.5
	thx, thz := tw*0.5, td*0.5
	hy := h * 0.5

	v := [8]msphxVec3{
		{-bhx, -hy, bhz},  // 0: bot front-left
		{bhx, -hy, bhz},   // 1: bot front-right
		{bhx, -hy, -bhz},  // 2: bot back-right
		{-bhx, -hy, -bhz}, // 3: bot back-left
		{-thx, hy, thz},   // 4: top front-left
		{thx, hy, thz},    // 5: top front-right
		{thx, hy, -thz},   // 6: top back-right
		{-thx, hy, -thz},  // 7: top back-left
	}
	quads := [6][4]int{
		{0, 1, 5, 4}, // +Z front
		{1, 2, 6, 5}, // +X right
		{2, 3, 7, 6}, // -Z back
		{3, 0, 4, 7}, // -X left
		{4, 5, 6, 7}, // +Y top
		{3, 2, 1, 0}, // -Y bottom
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, q := range quads {
		p0 := msphxAdd(center, msphxRotEuler(v[q[0]], rx, ry, rz))
		p1 := msphxAdd(center, msphxRotEuler(v[q[1]], rx, ry, rz))
		p2 := msphxAdd(center, msphxRotEuler(v[q[2]], rx, ry, rz))
		p3 := msphxAdd(center, msphxRotEuler(v[q[3]], rx, ry, rz))
		fn := msphxNorm(msphxCross(msphxSub(p1, p0), msphxSub(p2, p0)))
		uLen := msphxLen(msphxSub(p1, p0))
		vLen := msphxLen(msphxSub(p3, p0))
		i0 := s.addVertex(p0, fn, uvs[0][0]*uLen, uvs[0][1]*vLen)
		i1 := s.addVertex(p1, fn, uvs[1][0]*uLen, uvs[1][1]*vLen)
		i2 := s.addVertex(p2, fn, uvs[2][0]*uLen, uvs[2][1]*vLen)
		i3 := s.addVertex(p3, fn, uvs[3][0]*uLen, uvs[3][1]*vLen)
		s.addQuad(i0, i1, i2, i3)
	}
}

func (s *msphxSubmesh) addCylinder(p0, p1 msphxVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := msphxSub(p1, p0)
	length := msphxLen(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	u, v, w := msphxBasisFromAxis(axis)
	slope := (r0 - r1) / length

	bRing := make([]uint32, segs+1)
	tRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := msphxAdd(msphxScale(u, ca), msphxScale(v, sa))
		nrm := msphxNorm(msphxAdd(rad, msphxScale(w, slope)))
		pb := msphxAdd(p0, msphxScale(rad, r0))
		pt := msphxAdd(p1, msphxScale(rad, r1))
		bRing[i] = s.addVertex(pb, nrm, t, 0)
		tRing[i] = s.addVertex(pt, nrm, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(bRing[i], bRing[i+1], tRing[i+1], tRing[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := msphxScale(w, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msphxAdd(msphxScale(u, ca), msphxScale(v, sa))
			p := msphxAdd(p0, msphxScale(rad, r0))
			ring[i] = s.addVertex(p, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msphxAdd(msphxScale(u, ca), msphxScale(v, sa))
			p := msphxAdd(p1, msphxScale(rad, r1))
			ring[i] = s.addVertex(p, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

func (s *msphxSubmesh) addEllipsoid(center msphxVec3, rx, ry, rz float64, rings, segs int, rotX, rotY, rotZ float64) {
	if rings < 4 || segs < 6 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		tv := float64(j) / float64(rings)
		lat := (tv - 0.5) * math.Pi
		cl, sl := math.Cos(lat), math.Sin(lat)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			phi := tu * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			// Unit sphere point with CCW phi when viewed from +Y.
			ux := cl * cp
			uy := sl
			uz := -cl * sp
			localP := msphxVec3{ux * rx, uy * ry, uz * rz}
			localN := msphxNorm(msphxVec3{ux / rx, uy / ry, uz / rz})
			p := msphxAdd(center, msphxRotEuler(localP, rotX, rotY, rotZ))
			n := msphxRotEuler(localN, rotX, rotY, rotZ)
			grid[j][i] = s.addVertex(p, n, tu, tv)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			if j == 0 {
				s.addTri(grid[j][i], grid[j+1][i+1], grid[j+1][i])
			} else if j == rings-1 {
				s.addTri(grid[j][i], grid[j][i+1], grid[j+1][i])
			} else {
				s.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
			}
		}
	}
}

// addLathe revolves a profile of [radius, y] points (bottom to top) around the Y axis.
func (s *msphxSubmesh) addLathe(center msphxVec3, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	vDist := make([]float64, len(profile))
	for i := 1; i < len(profile); i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vDist[i] = vDist[i-1] + math.Hypot(dr, dy)
	}

	for j := 0; j < len(profile)-1; j++ {
		r0, y0 := profile[j][0], profile[j][1]
		r1, y1 := profile[j+1][0], profile[j+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen <= 1e-8 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen

		row0 := make([]uint32, segs+1)
		row1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, rz := ca, -sa
			nrm := msphxNorm(msphxVec3{rx * nr, ny, rz * nr})
			p0 := msphxVec3{center.x + rx*r0, center.y + y0, center.z + rz*r0}
			p1 := msphxVec3{center.x + rx*r1, center.y + y1, center.z + rz*r1}
			row0[i] = s.addVertex(p0, nrm, t, vDist[j])
			row1[i] = s.addVertex(p1, nrm, t, vDist[j+1])
		}
		for i := 0; i < segs; i++ {
			if r0 > 1e-7 && r1 > 1e-7 {
				s.addQuad(row0[i], row0[i+1], row1[i+1], row1[i])
			} else if r0 <= 1e-7 && r1 > 1e-7 {
				s.addTri(row0[i], row1[i+1], row1[i])
			} else if r0 > 1e-7 && r1 <= 1e-7 {
				s.addTri(row0[i], row0[i+1], row1[i])
			}
		}
	}
}

// addTube sweeps a circular cross-section along a polyline with parallel-transport frames.
func (s *msphxSubmesh) addTube(pts []msphxVec3, radii []float64, segs int, cap0, cap1 bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || segs < 4 {
		return
	}
	tangents := make([]msphxVec3, n)
	for k := 0; k < n; k++ {
		if k == 0 {
			tangents[k] = msphxNorm(msphxSub(pts[1], pts[0]))
		} else if k == n-1 {
			tangents[k] = msphxNorm(msphxSub(pts[n-1], pts[n-2]))
		} else {
			tangents[k] = msphxNorm(msphxSub(pts[k+1], pts[k-1]))
		}
	}

	uArr := make([]msphxVec3, n)
	vArr := make([]msphxVec3, n)
	u0, v0, _ := msphxBasisFromAxis(tangents[0])
	uArr[0], vArr[0] = u0, v0
	for k := 1; k < n; k++ {
		w := tangents[k]
		proj := msphxSub(uArr[k-1], msphxScale(w, msphxDot(uArr[k-1], w)))
		if msphxLen(proj) < 1e-6 {
			uArr[k], vArr[k], _ = msphxBasisFromAxis(w)
		} else {
			uArr[k] = msphxNorm(proj)
			vArr[k] = msphxCross(w, uArr[k])
		}
	}

	rings := make([][]uint32, n)
	dist := 0.0
	for k := 0; k < n; k++ {
		if k > 0 {
			dist += msphxLen(msphxSub(pts[k], pts[k-1]))
		}
		rings[k] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msphxAdd(msphxScale(uArr[k], ca), msphxScale(vArr[k], sa))
			p := msphxAdd(pts[k], msphxScale(rad, radii[k]))
			rings[k][i] = s.addVertex(p, rad, t, dist)
		}
	}

	for k := 0; k < n-1; k++ {
		for i := 0; i < segs; i++ {
			s.addQuad(rings[k][i], rings[k][i+1], rings[k+1][i+1], rings[k+1][i])
		}
	}

	if cap0 && radii[0] > 1e-6 {
		n0 := msphxScale(tangents[0], -1)
		cIdx := s.addVertex(pts[0], n0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msphxAdd(msphxScale(uArr[0], ca), msphxScale(vArr[0], sa))
			p := msphxAdd(pts[0], msphxScale(rad, radii[0]))
			ring[i] = s.addVertex(p, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if cap1 && radii[n-1] > 1e-6 {
		n1 := tangents[n-1]
		cIdx := s.addVertex(pts[n-1], n1, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msphxAdd(msphxScale(uArr[n-1], ca), msphxScale(vArr[n-1], sa))
			p := msphxAdd(pts[n-1], msphxScale(rad, radii[n-1]))
			ring[i] = s.addVertex(p, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

// addOvalLoft lofts elliptical cross-sections along Z (ordered from -Z to +Z).
type msphxLoftSlice struct {
	z     float64
	cy    float64
	rx    float64
	ry    float64
	flatB float64 // bottom flattening factor in [0, 1] (0 = pure ellipse, 1 = flat base at cy-ry)
}

func (s *msphxSubmesh) addOvalLoft(slices []msphxLoftSlice, segs int, cap0, cap1 bool) {
	n := len(slices)
	if n < 2 || segs < 6 {
		return
	}
	// Precompute positions on each ring.
	// Using (x = rx*cos(a), y = cy + ry*sin(a), z = sl.z): as a increases 0..2pi,
	// tangent T_a = (-rx*sin, ry*cos, 0), tangent T_k = (0, 0, +1).
	// T_a x T_k = (ry*cos, rx*sin, 0), which points outward!
	pos := make([][]msphxVec3, n)
	for k := 0; k < n; k++ {
		sl := slices[k]
		pos[k] = make([]msphxVec3, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			x := sl.rx * ca
			yOff := sl.ry * sa
			if sa < 0 && sl.flatB > 0 {
				// Softly flatten underside where lion belly rests on plinth.
				yOff = yOff*(1.0-sl.flatB) + (-sl.ry)*sl.flatB*math.Pow(-sa, 0.35)
			}
			pos[k][i] = msphxVec3{x, sl.cy + yOff, sl.z}
		}
	}

	// Accumulate smooth outward normals from quads.
	nrm := make([][]msphxVec3, n)
	for k := 0; k < n; k++ {
		nrm[k] = make([]msphxVec3, segs+1)
	}
	for k := 0; k < n-1; k++ {
		for i := 0; i < segs; i++ {
			p00 := pos[k][i]
			p01 := pos[k][i+1]
			p11 := pos[k+1][i+1]
			p10 := pos[k+1][i]
			fn := msphxCross(msphxSub(p01, p00), msphxSub(p11, p00))
			if msphxLen(fn) < 1e-10 {
				fn = msphxCross(msphxSub(p11, p00), msphxSub(p10, p00))
			}
			fn = msphxNorm(fn)
			nrm[k][i] = msphxAdd(nrm[k][i], fn)
			nrm[k][i+1] = msphxAdd(nrm[k][i+1], fn)
			nrm[k+1][i+1] = msphxAdd(nrm[k+1][i+1], fn)
			nrm[k+1][i] = msphxAdd(nrm[k+1][i], fn)
		}
	}
	// Seam average between i=0 and i=segs.
	for k := 0; k < n; k++ {
		seam := msphxNorm(msphxAdd(nrm[k][0], nrm[k][segs]))
		nrm[k][0] = seam
		nrm[k][segs] = seam
		for i := 1; i < segs; i++ {
			nrm[k][i] = msphxNorm(nrm[k][i])
		}
	}

	vIdx := make([][]uint32, n)
	for k := 0; k < n; k++ {
		vIdx[k] = make([]uint32, segs+1)
		tv := float64(k) / float64(n-1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			vIdx[k][i] = s.addVertex(pos[k][i], nrm[k][i], tu, tv)
		}
	}
	for k := 0; k < n-1; k++ {
		for i := 0; i < segs; i++ {
			s.addQuad(vIdx[k][i], vIdx[k][i+1], vIdx[k+1][i+1], vIdx[k+1][i])
		}
	}

	if cap0 {
		sl := slices[0]
		cPos := msphxVec3{0, sl.cy, sl.z}
		n0 := msphxVec3{0, 0, -1}
		cIdx := s.addVertex(cPos, n0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ring[i] = s.addVertex(pos[0][i], n0, 0.5+0.5*math.Cos(float64(i)/float64(segs)*2*math.Pi), 0.5+0.5*math.Sin(float64(i)/float64(segs)*2*math.Pi))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i+1], ring[i])
		}
	}
	if cap1 {
		sl := slices[n-1]
		cPos := msphxVec3{0, sl.cy, sl.z}
		n1 := msphxVec3{0, 0, 1}
		cIdx := s.addVertex(cPos, n1, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ring[i] = s.addVertex(pos[n-1][i], n1, 0.5+0.5*math.Cos(float64(i)/float64(segs)*2*math.Pi), 0.5+0.5*math.Sin(float64(i)/float64(segs)*2*math.Pi))
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Part Containers
// -----------------------------------------------------------------------------

type msphxParts struct {
	primaryStone   *msphxSubmesh
	secondaryStone *msphxSubmesh
	trimGold       *msphxSubmesh
	lapisAccent    *msphxSubmesh
	sandDrift      *msphxSubmesh
	brazierBronze  *msphxSubmesh
	steleStone     *msphxSubmesh
	emissiveFire   *msphxSubmesh
	emissiveEyes   *msphxSubmesh
	charcoalAsh    *msphxSubmesh
}

func msphxNewParts() *msphxParts {
	return &msphxParts{
		primaryStone:   &msphxSubmesh{},
		secondaryStone: &msphxSubmesh{},
		trimGold:       &msphxSubmesh{},
		lapisAccent:    &msphxSubmesh{},
		sandDrift:      &msphxSubmesh{},
		brazierBronze:  &msphxSubmesh{},
		steleStone:     &msphxSubmesh{},
		emissiveFire:   &msphxSubmesh{},
		emissiveEyes:   &msphxSubmesh{},
		charcoalAsh:    &msphxSubmesh{},
	}
}

func (p *msphxParts) all() []*msphxSubmesh {
	return []*msphxSubmesh{
		p.primaryStone,
		p.secondaryStone,
		p.trimGold,
		p.lapisAccent,
		p.sandDrift,
		p.brazierBronze,
		p.steleStone,
		p.emissiveFire,
		p.emissiveEyes,
		p.charcoalAsh,
	}
}

// -----------------------------------------------------------------------------
// Shared Monument Components
// -----------------------------------------------------------------------------

func msphxBuildPedestal(p *msphxParts, style string, rng *msphxRNG) {
	// Lower broad plinth slab (y = 0.00..0.30).
	p.secondaryStone.addTrapezoidBox(msphxVec3{0, 0.15, 0.15}, 4.10, 10.40, 3.92, 10.16, 0.30, 0, 0, 0)
	// Upper stepped platform (y = 0.30..0.64).
	p.primaryStone.addTrapezoidBox(msphxVec3{0, 0.47, 0.12}, 3.64, 9.72, 3.48, 9.52, 0.34, 0, 0, 0)

	// Ceremonial approach steps at +Z front.
	p.secondaryStone.addBox(msphxVec3{0, 0.11, 5.42}, msphxVec3{2.10, 0.22, 0.46})
	p.primaryStone.addBox(msphxVec3{0, 0.33, 5.14}, msphxVec3{1.84, 0.22, 0.44})
	p.primaryStone.addBox(msphxVec3{0, 0.54, 4.86}, msphxVec3{1.62, 0.20, 0.36})

	switch style {
	case "great":
		// Layered limestone masonry course blocks along both pedestal flanks.
		for _, side := range []float64{-1, 1} {
			for i := 0; i < 8; i++ {
				z := -4.0 + float64(i)*1.16 + rng.rangeF(-0.02, 0.02)
				wBlock := 0.14 + rng.rangeF(-0.015, 0.015)
				p.secondaryStone.addBox(msphxVec3{side * 1.84, 0.45, z}, msphxVec3{wBlock, 0.24, 1.04})
			}
		}
		// Subtle desert sand aprons tucked against the base corners.
		for _, sx := range []float64{-1, 1} {
			p.sandDrift.addEllipsoid(msphxVec3{sx * 1.98, 0.10, 3.85 + rng.rangeF(-0.15, 0.15)}, 0.46, 0.14, 1.05, 8, 12, 0, sx*0.14, 0)
			p.sandDrift.addEllipsoid(msphxVec3{sx * 1.94, 0.10, -3.75 + rng.rangeF(-0.15, 0.15)}, 0.44, 0.13, 1.15, 8, 12, 0, -sx*0.12, 0)
		}
	case "guardian":
		// Gilded upper cornice molding trim wrapping the temple plinth.
		p.trimGold.addBox(msphxVec3{0, 0.635, 0.12}, msphxVec3{3.56, 0.055, 9.60})
		// Four corner lotus-cap temple bollards flanking the plinth.
		corners := [][2]float64{{-1.86, 4.92}, {1.86, 4.92}, {-1.86, -4.62}, {1.86, -4.62}}
		for _, c := range corners {
			p.secondaryStone.addTrapezoidBox(msphxVec3{c[0], 0.46, c[1]}, 0.34, 0.34, 0.24, 0.24, 0.92, 0, 0, 0)
			p.trimGold.addBox(msphxVec3{c[0], 0.94, c[1]}, msphxVec3{0.28, 0.07, 0.28})
			p.lapisAccent.addEllipsoid(msphxVec3{c[0], 1.03, c[1]}, 0.10, 0.12, 0.10, 8, 10, 0, 0, 0)
		}
		// Fine golden temple sand accents in step corners.
		p.sandDrift.addEllipsoid(msphxVec3{-1.22, 0.06, 5.26}, 0.30, 0.07, 0.32, 6, 10, 0, 0, 0)
		p.sandDrift.addEllipsoid(msphxVec3{1.22, 0.06, 5.26}, 0.30, 0.07, 0.32, 6, 10, 0, 0, 0)
	case "ruined":
		// Cracked/eroded flank blocks shifted slightly out of alignment.
		for _, side := range []float64{-1, 1} {
			for i := 0; i < 6; i++ {
				z := -3.5 + float64(i)*1.38
				p.secondaryStone.addOrientedBox(
					msphxVec3{side * (1.82 + rng.rangeF(-0.04, 0.08)), 0.44 + rng.rangeF(-0.03, 0.02), z},
					msphxVec3{0.18, 0.24, 1.08},
					rng.rangeF(-0.04, 0.04), rng.rangeF(-0.06, 0.06), rng.rangeF(-0.04, 0.04),
				)
			}
		}
	}
}

func msphxBuildLionBody(p *msphxParts, style string, rng *msphxRNG) {
	// Lofted recumbent lion torso resting on the pedestal (y = 0.64).
	slices := []msphxLoftSlice{
		{z: -4.15, cy: 1.15, rx: 0.56, ry: 0.50, flatB: 0.72},
		{z: -3.70, cy: 1.38, rx: 0.96, ry: 0.74, flatB: 0.76},
		{z: -2.95, cy: 1.52, rx: 1.10, ry: 0.88, flatB: 0.80},
		{z: -2.00, cy: 1.44, rx: 0.96, ry: 0.80, flatB: 0.82},
		{z: -0.95, cy: 1.46, rx: 0.94, ry: 0.82, flatB: 0.82},
		{z: 0.05, cy: 1.62, rx: 1.12, ry: 0.98, flatB: 0.78},
		{z: 0.88, cy: 1.72, rx: 1.22, ry: 1.06, flatB: 0.74},
		{z: 1.42, cy: 1.64, rx: 1.04, ry: 0.92, flatB: 0.72},
		{z: 1.68, cy: 1.44, rx: 0.72, ry: 0.64, flatB: 0.65},
	}
	p.primaryStone.addOvalLoft(slices, 20, true, true)

	// Spine ridge accent along the back.
	p.primaryStone.addEllipsoid(msphxVec3{0, 2.26, -1.60}, 0.52, 0.24, 2.05, 10, 14, 0.04, 0, 0)
	// Proud sculpted chest ribcage swell.
	p.primaryStone.addEllipsoid(msphxVec3{0, 1.76, 1.26}, 1.08, 0.92, 0.74, 12, 16, -0.10, 0, 0)

	// Sculpted rear haunches and folded hind legs on both sides.
	for _, side := range []float64{-1, 1} {
		// Upper muscular thigh haunch.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.08, 1.48, -2.92}, 0.52, 0.74, 1.06, 12, 16, 0.12, side*0.08, side*-0.08)
		// Tucked lower hind leg resting along the plinth.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.26, 0.96, -2.28}, 0.36, 0.34, 1.18, 10, 14, 0, side*0.06, 0)
		// Resting hind paw pad.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.26, 0.80, -1.24}, 0.34, 0.18, 0.42, 8, 12, 0, 0, 0)
		for t := -1; t <= 1; t++ {
			p.secondaryStone.addEllipsoid(msphxVec3{side*1.26 + float64(t)*0.10, 0.74, -0.94}, 0.07, 0.08, 0.15, 6, 8, 0, 0, 0)
		}
	}

	// Wrapped lion tail curving from rump around the right haunch (+X).
	tailBias := rng.rangeF(-0.05, 0.05)
	tailPts := []msphxVec3{
		{0.0, 1.24, -4.08},
		{0.58, 1.08, -4.22},
		{1.22, 0.92, -3.96},
		{1.56, 0.84, -3.32},
		{1.62 + tailBias, 0.80, -2.52},
		{1.58 + tailBias, 0.80, -1.78},
		{1.48 + tailBias, 0.82, -1.32},
	}
	tailRadii := []float64{0.16, 0.13, 0.115, 0.105, 0.095, 0.09, 0.12}
	p.primaryStone.addTube(tailPts, tailRadii, 10, true, true)
	// Tufted tail tip.
	p.secondaryStone.addEllipsoid(msphxVec3{1.46 + tailBias, 0.83, -1.16}, 0.14, 0.12, 0.24, 8, 10, 0, -0.22, 0)

	// Long outstretched forward forepaws flanking the central Dream Stele.
	for _, side := range []float64{-1, 1} {
		// Broad lion shoulder & upper arm.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.12, 1.54, 1.02}, 0.48, 0.68, 0.74, 10, 14, -0.18, 0, side*-0.06)
		// Elbow resting on plinth.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.14, 0.96, 1.48}, 0.42, 0.36, 0.56, 10, 12, 0, 0, 0)
		// Long sculpted forearm extending straight forward.
		p.primaryStone.addTrapezoidBox(msphxVec3{side * 1.12, 0.92, 2.72}, 0.74, 2.48, 0.62, 2.38, 0.56, 0, 0, 0)
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.12, 1.04, 2.68}, 0.36, 0.24, 1.24, 10, 14, 0, 0, 0)
		// Sculpted wide lion paw cushion.
		p.primaryStone.addEllipsoid(msphxVec3{side * 1.12, 0.88, 4.04}, 0.46, 0.26, 0.52, 10, 14, 0, 0, 0)
		// Four distinct sculpted toes with claw ridges.
		for ti := 0; ti < 4; ti++ {
			tx := side*1.12 + (float64(ti)-1.5)*0.19
			tz := 4.38 - math.Abs(float64(ti)-1.5)*0.05
			p.primaryStone.addEllipsoid(msphxVec3{tx, 0.82, tz}, 0.095, 0.14, 0.22, 8, 10, 0.12, 0, 0)
			p.secondaryStone.addEllipsoid(msphxVec3{tx, 0.74, tz + 0.16}, 0.055, 0.07, 0.10, 6, 8, 0.25, 0, 0)
		}
	}

	// Style-specific torso detailing.
	switch style {
	case "great":
		// Horizontal stratified limestone masonry courses carved along flanks.
		for _, yCourse := range []float64{0.84, 1.14, 1.44, 1.74} {
			for _, side := range []float64{-1, 1} {
				p.secondaryStone.addBox(msphxVec3{side * 0.98, yCourse, -1.42}, msphxVec3{0.10, 0.045, 3.65})
			}
		}
		// Masonry restoration casing strips along forepaw sides.
		for _, side := range []float64{-1, 1} {
			p.secondaryStone.addBox(msphxVec3{side * 1.47, 0.82, 2.74}, msphxVec3{0.06, 0.18, 2.24})
		}
	case "guardian":
		// Gilded royal forearm bracers/cuffs with lapis inlays.
		for _, side := range []float64{-1, 1} {
			p.trimGold.addBox(msphxVec3{side * 1.12, 0.98, 3.54}, msphxVec3{0.76, 0.42, 0.28})
			p.lapisAccent.addBox(msphxVec3{side * 1.12, 1.00, 3.54}, msphxVec3{0.79, 0.14, 0.12})
		}
		// Gilded saddle cloth / ceremonial back mantle across the lion's back.
		p.lapisAccent.addTrapezoidBox(msphxVec3{0, 2.28, -1.55}, 1.48, 2.40, 1.18, 2.20, 0.12, 0, 0, 0)
		p.trimGold.addBox(msphxVec3{0, 2.34, -1.55}, msphxVec3{1.22, 0.05, 2.26})
	}
}

func msphxBuildDreamStele(p *msphxParts, style string, lit bool, rng *msphxRNG) {
	tiltX, tiltZ := 0.0, 0.0
	steleH := 1.48
	if style == "ruined" {
		tiltX = rng.rangeF(0.05, 0.10)
		tiltZ = rng.rangeF(-0.07, 0.07)
		steleH = 1.26
	}

	// Stepped offering altar block between the forepaws.
	p.secondaryStone.addBox(msphxVec3{0, 0.78, 2.28}, msphxVec3{1.16, 0.28, 0.68})

	// Arched-top Dream Stele tablet resting against the chest.
	baseY := 0.92
	steleCenter := msphxVec3{0, baseY + steleH*0.5, 2.02}
	p.steleStone.addOrientedBox(steleCenter, msphxVec3{0.92, steleH, 0.22}, tiltX, 0, tiltZ)
	// Semicircular lunette arch crown of the stele.
	archCenter := msphxVec3{0, baseY + steleH, 2.02}
	p.steleStone.addCylinder(
		msphxAdd(archCenter, msphxVec3{0, 0, -0.11}),
		msphxAdd(archCenter, msphxVec3{0, 0, 0.11}),
		0.46, 0.46, 16, true, true,
	)

	// Carved raised border and horizontal hieroglyphic register bands.
	borderSub := p.trimGold
	if style == "ruined" {
		borderSub = p.secondaryStone
	}
	borderSub.addOrientedBox(msphxVec3{-0.43, baseY + steleH*0.5, 2.13}, msphxVec3{0.06, steleH * 0.92, 0.04}, tiltX, 0, tiltZ)
	borderSub.addOrientedBox(msphxVec3{0.43, baseY + steleH*0.5, 2.13}, msphxVec3{0.06, steleH * 0.92, 0.04}, tiltX, 0, tiltZ)
	// Winged solar disk emblem near the stele lunette.
	borderSub.addEllipsoid(msphxVec3{0, baseY + steleH - 0.02, 2.15}, 0.10, 0.10, 0.05, 8, 10, 0, 0, 0)
	borderSub.addOrientedBox(msphxVec3{0, baseY + steleH - 0.02, 2.14}, msphxVec3{0.62, 0.07, 0.03}, tiltX, 0, tiltZ)
	// Horizontal carved text registers.
	for r := 0; r < 5; r++ {
		ry := baseY + 0.22 + float64(r)*0.22
		if ry > baseY+steleH-0.18 {
			break
		}
		borderSub.addOrientedBox(msphxVec3{0, ry, 2.135}, msphxVec3{0.68, 0.035, 0.025}, tiltX, 0, tiltZ)
	}

	// Front offering table / ritual fire bowls on great style.
	if style == "great" {
		p.secondaryStone.addBox(msphxVec3{0, 0.78, 3.04}, msphxVec3{0.96, 0.28, 0.62})
		for _, sx := range []float64{-0.32, 0.32} {
			msphxBuildSmallOfferingBowl(p, msphxVec3{sx, 0.92, 3.04}, lit)
		}
	}
}

func msphxBuildSmallOfferingBowl(p *msphxParts, base msphxVec3, lit bool) {
	profile := [][2]float64{
		{0.0, 0.0},
		{0.11, 0.0},
		{0.08, 0.06},
		{0.16, 0.14},
		{0.18, 0.19},
		{0.14, 0.19},
		{0.10, 0.12},
		{0.0, 0.11},
	}
	p.brazierBronze.addLathe(base, profile, 14)
	if lit {
		p.emissiveFire.addEllipsoid(msphxAdd(base, msphxVec3{0, 0.16, 0}), 0.12, 0.06, 0.12, 8, 10, 0, 0, 0)
		p.emissiveFire.addCylinder(
			msphxAdd(base, msphxVec3{0, 0.17, 0}),
			msphxAdd(base, msphxVec3{0, 0.36, 0}),
			0.08, 0.005, 8, false, true,
		)
	} else {
		p.charcoalAsh.addEllipsoid(msphxAdd(base, msphxVec3{0, 0.14, 0}), 0.12, 0.04, 0.12, 6, 10, 0, 0, 0)
	}
}

func msphxBuildPharaonicHead(p *msphxParts, style string, lit bool, rng *msphxRNG) {
	// Broad ceremonial pectoral collar (Usekh) draped over chest and shoulders.
	collarCenter := msphxVec3{0, 2.52, 1.32}
	for tier := 0; tier < 4; tier++ {
		rOuter := 0.98 - float64(tier)*0.12
		yTier := collarCenter.y + float64(tier)*0.11
		sub := p.trimGold
		if tier%2 == 1 {
			sub = p.lapisAccent
		}
		if style == "ruined" && tier%2 == 0 {
			sub = p.secondaryStone
		}
		sub.addEllipsoid(msphxVec3{0, yTier, collarCenter.z + 0.06}, rOuter, 0.10, 0.62-float64(tier)*0.06, 8, 18, 0.24, 0, 0)
	}

	// Strong columnar neck rising from the chest.
	p.primaryStone.addCylinder(msphxVec3{0, 2.60, 1.18}, msphxVec3{0, 3.45, 1.24}, 0.56, 0.48, 16, true, true)

	// Sculpted pharaonic head & face.
	headC := msphxVec3{0, 3.92, 1.34}
	// Cranium & cheeks.
	p.primaryStone.addEllipsoid(headC, 0.58, 0.72, 0.64, 14, 18, 0, 0, 0)
	// Brow ridge.
	p.primaryStone.addBox(msphxVec3{0, 4.18, 1.84}, msphxVec3{0.78, 0.14, 0.20})
	// Cheekbones.
	for _, side := range []float64{-1, 1} {
		p.primaryStone.addEllipsoid(msphxVec3{side * 0.30, 3.88, 1.82}, 0.20, 0.18, 0.18, 8, 10, 0, 0, 0)
	}
	// Strong royal jawline & chin.
	p.primaryStone.addTrapezoidBox(msphxVec3{0, 3.48, 1.66}, 0.42, 0.40, 0.68, 0.56, 0.46, 0.06, 0, 0)
	// Sculpted lips.
	p.primaryStone.addEllipsoid(msphxVec3{0, 3.62, 1.94}, 0.20, 0.065, 0.10, 8, 10, 0, 0, 0)
	p.primaryStone.addEllipsoid(msphxVec3{0, 3.55, 1.92}, 0.17, 0.055, 0.09, 8, 10, 0, 0, 0)

	// Nose bridge (intact on guardian & great, weathered/chipped on ruined).
	if style != "ruined" {
		p.primaryStone.addTrapezoidBox(msphxVec3{0, 3.88, 1.96}, 0.18, 0.18, 0.11, 0.10, 0.38, -0.14, 0, 0)
	} else {
		// Eroded broken nose stub characteristic of weathered desert sphinxes.
		p.secondaryStone.addTrapezoidBox(msphxVec3{0, 3.96, 1.90}, 0.17, 0.10, 0.11, 0.08, 0.20, -0.06, 0, 0)
	}

	// Almond eyes with kohl rims.
	for _, side := range []float64{-1, 1} {
		rimSub := p.lapisAccent
		if style == "guardian" {
			rimSub = p.trimGold
		}
		rimSub.addEllipsoid(msphxVec3{side * 0.22, 4.02, 1.89}, 0.125, 0.068, 0.06, 8, 10, 0, side*-0.16, 0)
		eyeSub := p.emissiveEyes
		if !lit {
			eyeSub = p.lapisAccent
			if style == "ruined" {
				eyeSub = p.secondaryStone
			}
		}
		eyeSub.addEllipsoid(msphxVec3{side * 0.22, 4.02, 1.92}, 0.088, 0.048, 0.055, 8, 10, 0, side*-0.16, 0)
	}

	// Flared striped Nemes headdress.
	msphxBuildNemesHeaddress(p, style, rng)

	// Uraeus sacred cobra crest on the forehead brow band.
	msphxBuildUraeusCobra(p, style, lit)

	// Ceremonial braided pharaonic chin beard (intact on great & guardian; broken/fallen on ruined).
	if style != "ruined" {
		beardSub := p.lapisAccent
		if style == "great" {
			beardSub = p.secondaryStone
		}
		beardSub.addTrapezoidBox(msphxVec3{0, 3.12, 1.80}, 0.15, 0.16, 0.20, 0.18, 0.62, 0.10, 0, 0)
		// Curled tip of royal beard.
		beardSub.addEllipsoid(msphxVec3{0, 2.81, 1.87}, 0.09, 0.08, 0.12, 8, 10, 0.25, 0, 0)
		// Horizontal braided gold/stone rings along beard.
		for b := 0; b < 4; b++ {
			by := 2.94 + float64(b)*0.12
			p.trimGold.addBox(msphxVec3{0, by, 1.81}, msphxVec3{0.21, 0.025, 0.19})
		}
	} else {
		// Short broken beard stump at chin; fallen fragment placed in sand later.
		p.secondaryStone.addBox(msphxVec3{0, 3.30, 1.78}, msphxVec3{0.18, 0.16, 0.16})
	}
}

func msphxBuildNemesHeaddress(p *msphxParts, style string, rng *msphxRNG) {
	// Crown dome & horizontal brow band across forehead.
	p.primaryStone.addEllipsoid(msphxVec3{0, 4.42, 1.24}, 0.68, 0.44, 0.78, 12, 18, -0.06, 0, 0)
	bandSub := p.trimGold
	if style == "ruined" {
		bandSub = p.secondaryStone
	}
	bandSub.addBox(msphxVec3{0, 4.34, 1.88}, msphxVec3{1.16, 0.16, 0.22})

	// Flared side wings of the Nemes cloth framing the face.
	for _, side := range []float64{-1, 1} {
		// On ruined style, chip away the outer lower corner of the left (-X) wing.
		wingH := 1.48
		wingW := 0.72
		yCenter := 3.88
		if style == "ruined" && side < 0 {
			wingH = 1.12
			wingW = 0.56
			yCenter = 4.04
		}
		p.primaryStone.addTrapezoidBox(
			msphxVec3{side * 0.84, yCenter, 1.22},
			wingW*1.12, 0.84,
			wingW*0.72, 0.72,
			wingH,
			0.04, side*0.18, side*-0.24,
		)

		// Forward pleated lappets draping over the collar onto the chest.
		if !(style == "ruined" && side < 0) {
			p.primaryStone.addTrapezoidBox(
				msphxVec3{side * 0.62, 2.94, 1.62},
				0.30, 0.26,
				0.42, 0.34,
				0.84,
				0.18, side*0.10, side*0.06,
			)
		}

		// Raised horizontal Nemes headdress stripes.
		numStripes := 7
		if style == "ruined" && side < 0 {
			numStripes = 4
		}
		for si := 0; si < numStripes; si++ {
			sy := 4.46 - float64(si)*0.18
			sx := side * (0.68 + float64(si)*0.065)
			stripeSub := p.lapisAccent
			if style == "guardian" && si%2 == 0 {
				stripeSub = p.trimGold
			} else if style == "ruined" && si%2 == 1 {
				stripeSub = p.secondaryStone
			}
			stripeSub.addOrientedBox(
				msphxVec3{sx, sy, 1.56 - float64(si)*0.02},
				msphxVec3{0.58 + float64(si)*0.04, 0.055, 0.14},
				0.04, side*0.18, side*-0.20,
			)
		}
	}

	// Back of headdress converging into a royal queue/braid down the nape.
	p.primaryStone.addTrapezoidBox(msphxVec3{0, 3.82, 0.56}, 1.38, 0.44, 1.52, 0.56, 1.24, -0.14, 0, 0)
	queuePts := []msphxVec3{
		{0, 3.42, 0.46},
		{0, 2.96, 0.28},
		{0, 2.52, 0.06},
		{0, 2.26, -0.18},
	}
	queueR := []float64{0.24, 0.18, 0.14, 0.11}
	p.primaryStone.addTube(queuePts, queueR, 10, true, true)
	for qi := 0; qi < 3; qi++ {
		band := p.lapisAccent
		if style == "guardian" {
			band = p.trimGold
		}
		band.addCylinder(queuePts[qi], queuePts[qi+1], queueR[qi]+0.012, queueR[qi+1]+0.012, 10, false, false)
	}

	// Guardian style adds a tall double-crown (Pschent) finial atop the nemes.
	if style == "guardian" {
		crownProfile := [][2]float64{
			{0.0, 0.0},
			{0.34, 0.0},
			{0.32, 0.14},
			{0.24, 0.36},
			{0.20, 0.62},
			{0.25, 0.80},
			{0.16, 0.94},
			{0.0, 1.00},
		}
		p.trimGold.addLathe(msphxVec3{0, 4.74, 1.22}, crownProfile, 16)
		p.lapisAccent.addCylinder(msphxVec3{0, 4.76, 1.22}, msphxVec3{0, 4.92, 1.22}, 0.36, 0.34, 16, true, true)
	} else if style == "great" {
		// Subtle weathered crown socket at top of nemes.
		p.secondaryStone.addCylinder(msphxVec3{0, 4.78, 1.24}, msphxVec3{0, 4.92 + rng.rangeF(-0.02, 0.02), 1.24}, 0.26, 0.22, 12, true, true)
	}
}

func msphxBuildUraeusCobra(p *msphxParts, style string, lit bool) {
	cobraSub := p.trimGold
	if style == "great" {
		cobraSub = p.secondaryStone
	} else if style == "ruined" {
		cobraSub = p.secondaryStone
	}

	// Sinuous rearing cobra neck emerging from brow band.
	pts := []msphxVec3{
		{0, 4.38, 1.92},
		{0, 4.54, 2.02},
		{0, 4.78, 1.98},
		{0, 4.96, 2.06},
	}
	radii := []float64{0.075, 0.068, 0.062, 0.055}
	if style == "ruined" {
		// Partially eroded cobra crest.
		pts = pts[:3]
		radii = radii[:3]
	}
	cobraSub.addTube(pts, radii, 10, true, true)

	if style != "ruined" {
		// Flared cobra hood.
		cobraSub.addEllipsoid(msphxVec3{0, 4.76, 1.97}, 0.16, 0.18, 0.07, 8, 12, 0.10, 0, 0)
		// Cobra head.
		cobraSub.addEllipsoid(msphxVec3{0, 4.98, 2.10}, 0.07, 0.065, 0.11, 8, 10, 0.18, 0, 0)
		// Glowing or inlaid brow gem on the cobra hood.
		gemSub := p.lapisAccent
		if lit && style == "guardian" {
			gemSub = p.emissiveEyes
		}
		gemSub.addEllipsoid(msphxVec3{0, 4.76, 2.04}, 0.055, 0.07, 0.04, 6, 8, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style-Specific Setpieces
// -----------------------------------------------------------------------------

func msphxBuildGuardianDetails(p *msphxParts, lit bool, rng *msphxRNG) {
	// Folded eagle wings sweeping back and upward along both flanks.
	for _, side := range []float64{-1, 1} {
		// Wing shoulder joint & leading arch.
		wingPts := []msphxVec3{
			{side * 1.18, 2.04, 0.88},
			{side * 1.38, 2.48, 0.08},
			{side * 1.44, 2.74, -1.08},
			{side * 1.38, 2.86, -2.35},
			{side * 1.24, 2.80, -3.38},
		}
		wingR := []float64{0.20, 0.18, 0.16, 0.13, 0.09}
		p.trimGold.addTube(wingPts, wingR, 10, true, true)

		// Main sculpted wing plate backing.
		p.primaryStone.addTrapezoidBox(
			msphxVec3{side * 1.34, 2.28, -1.18},
			0.16, 4.10,
			0.12, 3.60,
			0.96,
			-0.10, side*-0.04, side*0.14,
		)

		// Layered primary & secondary feather pinions (alternating obsidian, lapis, gold).
		for fi := 0; fi < 8; fi++ {
			t := float64(fi) / 7.0
			fz := 0.42 - t*3.65
			fy := 2.04 + t*0.56
			fLen := 1.05 + t*0.42
			fSub := p.primaryStone
			if fi%3 == 0 {
				fSub = p.trimGold
			} else if fi%3 == 1 {
				fSub = p.lapisAccent
			}
			fSub.addOrientedBox(
				msphxVec3{side * (1.42 + t*0.04), fy, fz},
				msphxVec3{0.08, 0.16, fLen},
				-0.22-t*0.08, side*-0.05, side*0.12,
			)
		}
	}

	// Twin temple offering braziers standing between the outstretched forepaws.
	for _, sx := range []float64{-0.54, 0.54} {
		bBase := msphxVec3{sx, 0.64, 3.44}
		msphxBuildTempleBrazier(p, bBase, lit, rng)
	}
}

func msphxBuildTempleBrazier(p *msphxParts, base msphxVec3, lit bool, rng *msphxRNG) {
	// Circular plinth base.
	p.secondaryStone.addCylinder(base, msphxAdd(base, msphxVec3{0, 0.08, 0}), 0.28, 0.24, 14, true, true)
	// Tripod bronze legs.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := msphxAdd(base, msphxVec3{ca * 0.20, 0.07, sa * 0.20})
		p1 := msphxAdd(base, msphxVec3{ca * 0.14, 0.64, sa * 0.14})
		p.brazierBronze.addCylinder(p0, p1, 0.036, 0.028, 8, true, true)
	}
	// Central bronze ring collar.
	p.trimGold.addCylinder(
		msphxAdd(base, msphxVec3{0, 0.34, 0}),
		msphxAdd(base, msphxVec3{0, 0.40, 0}),
		0.17, 0.17, 14, true, true,
	)

	// Fluted bronze fire bowl.
	bowlProfile := [][2]float64{
		{0.0, 0.56},
		{0.14, 0.58},
		{0.26, 0.68},
		{0.34, 0.80},
		{0.36, 0.88},
		{0.31, 0.88},
		{0.22, 0.74},
		{0.0, 0.70},
	}
	p.brazierBronze.addLathe(base, bowlProfile, 16)
	// Gilded upper rim ring.
	p.trimGold.addCylinder(
		msphxAdd(base, msphxVec3{0, 0.84, 0}),
		msphxAdd(base, msphxVec3{0, 0.89, 0}),
		0.365, 0.365, 16, true, true,
	)

	if lit {
		// Glowing ember bed + multi-tongue sculpted flame.
		p.emissiveFire.addEllipsoid(msphxAdd(base, msphxVec3{0, 0.84, 0}), 0.25, 0.11, 0.25, 8, 12, 0, 0, 0)
		// Central flame tongue.
		p.emissiveFire.addCylinder(
			msphxAdd(base, msphxVec3{0, 0.86, 0}),
			msphxAdd(base, msphxVec3{rng.rangeF(-0.03, 0.03), 1.38 + rng.rangeF(-0.04, 0.05), rng.rangeF(-0.03, 0.03)}),
			0.17, 0.01, 10, false, true,
		)
		// Secondary licking flame tongues.
		for fi := 0; fi < 3; fi++ {
			ang := float64(fi)*2*math.Pi/3.0 + rng.rangeF(-0.2, 0.2)
			offX := math.Cos(ang) * 0.11
			offZ := math.Sin(ang) * 0.11
			p.emissiveFire.addCylinder(
				msphxAdd(base, msphxVec3{offX, 0.84, offZ}),
				msphxAdd(base, msphxVec3{offX * 1.45, 1.18 + rng.rangeF(-0.04, 0.05), offZ * 1.45}),
				0.095, 0.008, 8, false, true,
			)
		}
	} else {
		// Extinguished dark charcoal ash bed.
		p.charcoalAsh.addEllipsoid(msphxAdd(base, msphxVec3{0, 0.82, 0}), 0.25, 0.08, 0.25, 8, 12, 0, 0, 0)
	}
}

func msphxBuildRuinedDetails(p *msphxParts, rng *msphxRNG) {
	// Sweeping wind-drifted sandbanks piled high against both flanks, rear haunches, and front steps.
	p.sandDrift.addEllipsoid(msphxVec3{-1.88, 0.56, -1.65 + rng.rangeF(-0.2, 0.2)}, 1.05, 0.72, 3.40, 12, 16, 0, 0.08, -0.18)
	p.sandDrift.addEllipsoid(msphxVec3{1.94, 0.48, -0.55 + rng.rangeF(-0.2, 0.2)}, 0.96, 0.62, 3.10, 12, 16, 0, -0.10, 0.16)
	p.sandDrift.addEllipsoid(msphxVec3{-1.62, 0.44, 2.85 + rng.rangeF(-0.2, 0.2)}, 0.88, 0.52, 1.95, 10, 14, 0, -0.14, -0.14)
	p.sandDrift.addEllipsoid(msphxVec3{0.42, 0.34, 4.42 + rng.rangeF(-0.15, 0.15)}, 1.38, 0.44, 1.25, 10, 14, 0.12, 0.10, 0)
	p.sandDrift.addEllipsoid(msphxVec3{-0.35, 0.42, -4.35 + rng.rangeF(-0.15, 0.15)}, 1.65, 0.56, 1.18, 10, 14, -0.14, -0.06, 0)

	// Fallen ceremonial chin beard resting half-buried in the sand between the forepaws.
	p.secondaryStone.addOrientedBox(
		msphxVec3{-0.28 + rng.rangeF(-0.08, 0.08), 0.76, 3.18 + rng.rangeF(-0.12, 0.12)},
		msphxVec3{0.20, 0.18, 0.64},
		0.14, 0.48+rng.rangeF(-0.2, 0.2), 0.18,
	)

	// Scattered fallen weathered masonry blocks around the monument perimeter.
	blocks := []struct {
		pos  msphxVec3
		size msphxVec3
		rot  msphxVec3
	}{
		{msphxVec3{-2.24, 0.34, 1.65}, msphxVec3{0.62, 0.44, 0.78}, msphxVec3{0.18, 0.42, -0.22}},
		{msphxVec3{-2.32, 0.26, 2.75}, msphxVec3{0.48, 0.36, 0.54}, msphxVec3{-0.14, 0.85, 0.12}},
		{msphxVec3{2.26, 0.32, 2.35}, msphxVec3{0.68, 0.42, 0.62}, msphxVec3{0.12, -0.55, 0.24}},
		{msphxVec3{2.18, 0.28, -2.95}, msphxVec3{0.56, 0.38, 0.72}, msphxVec3{-0.20, 0.32, -0.16}},
		{msphxVec3{-1.98, 0.28, -4.45}, msphxVec3{0.72, 0.40, 0.54}, msphxVec3{0.16, -0.78, 0.14}},
		{msphxVec3{0.82, 0.26, 5.22}, msphxVec3{0.52, 0.34, 0.48}, msphxVec3{0.22, 0.64, -0.18}},
	}
	for i, b := range blocks {
		sub := p.secondaryStone
		if i%2 == 0 {
			sub = p.primaryStone
		}
		pos := msphxAdd(b.pos, msphxVec3{rng.rangeF(-0.08, 0.08), 0, rng.rangeF(-0.08, 0.08)})
		sub.addOrientedBox(pos, b.size, b.rot.x, b.rot.y+rng.rangeF(-0.15, 0.15), b.rot.z)
	}

	// Fallen fractured headdress wing chunk resting near the left forepaw.
	p.lapisAccent.addOrientedBox(
		msphxVec3{-2.02, 0.42, 0.55 + rng.rangeF(-0.1, 0.1)},
		msphxVec3{0.52, 0.24, 0.68},
		0.24, 0.35, -0.32,
	)
}

// -----------------------------------------------------------------------------
// Grounding, Scaling & Scene Assembly
// -----------------------------------------------------------------------------

func msphxComputeBounds(subs []*msphxSubmesh) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, sub := range subs {
		for _, v := range sub.positions {
			anyVert = true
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
	if !anyVert {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func msphxNormalizeAndScale(subs []*msphxSubmesh, targetW, targetD, targetH float64) {
	bMin, bMax, ok := msphxComputeBounds(subs)
	if !ok {
		return
	}
	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
	minY := bMin[1]

	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 && targetW > 0 {
		sx = targetW / curW
	}
	if curH > 1e-6 && targetH > 0 {
		sy = targetH / curH
	}
	if curD > 1e-6 && targetD > 0 {
		sz = targetD / curD
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range subs {
		for i := range sub.positions {
			px := (float64(sub.positions[i].X) - cx) * sx
			py := (float64(sub.positions[i].Y) - minY) * sy
			pz := (float64(sub.positions[i].Z) - cz) * sz
			sub.positions[i] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}

			// Inverse-transpose normal scaling for non-uniform dimensions.
			nx := float64(sub.normals[i].X) * invX
			ny := float64(sub.normals[i].Y) * invY
			nz := float64(sub.normals[i].Z) * invZ
			nn := msphxNorm(msphxVec3{nx, ny, nz})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

func msphxStyleMaterials(p *msphxParts, style string, lit bool) []struct {
	sub *msphxSubmesh
	mat scenemodel.Material
} {
	var (
		primaryMat   scenemodel.Material
		secondaryMat scenemodel.Material
		trimMat      scenemodel.Material
		lapisMat     scenemodel.Material
		sandMat      scenemodel.Material
		eyeEmissive  math3d.Vec3
		eyeColor     math3d.Vec4
	)

	switch style {
	case "guardian":
		primaryMat = scenemodel.Material{
			Name:      "sphinx_basalt_obsidian",
			BaseColor: msphxHexColor(0x1f, 0x22, 0x28),
			Metallic:  0.14,
			Roughness: 0.24,
		}
		secondaryMat = scenemodel.Material{
			Name:      "sphinx_temple_granite",
			BaseColor: msphxHexColor(0x36, 0x3b, 0x44),
			Metallic:  0.08,
			Roughness: 0.46,
		}
		trimMat = scenemodel.Material{
			Name:      "sphinx_gilded_gold",
			BaseColor: msphxHexColor(0xdc, 0xae, 0x3c),
			Metallic:  0.90,
			Roughness: 0.22,
		}
		lapisMat = scenemodel.Material{
			Name:      "sphinx_lapis_lazuli",
			BaseColor: msphxHexColor(0x1b, 0x42, 0x92),
			Metallic:  0.08,
			Roughness: 0.28,
		}
		sandMat = scenemodel.Material{
			Name:      "sphinx_temple_sand",
			BaseColor: msphxHexColor(0xc9, 0xae, 0x7a),
			Metallic:  0.0,
			Roughness: 0.88,
		}
		eyeColor = msphxHexColor(0xff, 0xd8, 0x5c)
		if lit {
			eyeEmissive = math3d.Vec3{X: 2.2, Y: 1.55, Z: 0.32}
		}
	case "ruined":
		primaryMat = scenemodel.Material{
			Name:      "sphinx_eroded_sandstone",
			BaseColor: msphxHexColor(0xb8, 0x93, 0x65),
			Metallic:  0.0,
			Roughness: 0.90,
		}
		secondaryMat = scenemodel.Material{
			Name:      "sphinx_weathered_rock",
			BaseColor: msphxHexColor(0x8c, 0x6b, 0x43),
			Metallic:  0.0,
			Roughness: 0.92,
		}
		trimMat = scenemodel.Material{
			Name:      "sphinx_tarnished_ochre",
			BaseColor: msphxHexColor(0x94, 0x74, 0x46),
			Metallic:  0.18,
			Roughness: 0.78,
		}
		lapisMat = scenemodel.Material{
			Name:      "sphinx_faded_pigment",
			BaseColor: msphxHexColor(0x5a, 0x67, 0x6e),
			Metallic:  0.0,
			Roughness: 0.86,
		}
		sandMat = scenemodel.Material{
			Name:      "sphinx_drifted_sand",
			BaseColor: msphxHexColor(0xd9, 0xbe, 0x8b),
			Metallic:  0.0,
			Roughness: 0.95,
		}
		eyeColor = msphxHexColor(0x54, 0xd8, 0xc8)
		if lit {
			eyeEmissive = math3d.Vec3{X: 0.30, Y: 1.75, Z: 1.60}
		}
	default: // great
		primaryMat = scenemodel.Material{
			Name:      "sphinx_ochre_limestone",
			BaseColor: msphxHexColor(0xc9, 0xa9, 0x76),
			Metallic:  0.0,
			Roughness: 0.84,
		}
		secondaryMat = scenemodel.Material{
			Name:      "sphinx_limestone_strata",
			BaseColor: msphxHexColor(0xa3, 0x82, 0x52),
			Metallic:  0.0,
			Roughness: 0.88,
		}
		trimMat = scenemodel.Material{
			Name:      "sphinx_carved_ochre",
			BaseColor: msphxHexColor(0x96, 0x5a, 0x3a),
			Metallic:  0.04,
			Roughness: 0.74,
		}
		lapisMat = scenemodel.Material{
			Name:      "sphinx_mineral_blue",
			BaseColor: msphxHexColor(0x4a, 0x63, 0x74),
			Metallic:  0.02,
			Roughness: 0.78,
		}
		sandMat = scenemodel.Material{
			Name:      "sphinx_desert_sand",
			BaseColor: msphxHexColor(0xd8, 0xbe, 0x8e),
			Metallic:  0.0,
			Roughness: 0.94,
		}
		eyeColor = msphxHexColor(0xf4, 0xc8, 0x58)
		if lit {
			eyeEmissive = math3d.Vec3{X: 1.5, Y: 1.05, Z: 0.25}
		}
	}

	return []struct {
		sub *msphxSubmesh
		mat scenemodel.Material
	}{
		{sub: p.primaryStone, mat: primaryMat},
		{sub: p.secondaryStone, mat: secondaryMat},
		{sub: p.trimGold, mat: trimMat},
		{sub: p.lapisAccent, mat: lapisMat},
		{sub: p.sandDrift, mat: sandMat},
		{
			sub: p.brazierBronze,
			mat: scenemodel.Material{
				Name:      "sphinx_brazier_bronze",
				BaseColor: msphxHexColor(0x4a, 0x37, 0x26),
				Metallic:  0.78,
				Roughness: 0.36,
			},
		},
		{
			sub: p.steleStone,
			mat: scenemodel.Material{
				Name:      "sphinx_dream_stele_granite",
				BaseColor: msphxHexColor(0x94, 0x63, 0x54),
				Metallic:  0.02,
				Roughness: 0.62,
			},
		},
		{
			sub: p.emissiveFire,
			mat: scenemodel.Material{
				Name:      "sphinx_brazier_fire",
				BaseColor: msphxHexColor(0xff, 0x8c, 0x24),
				Metallic:  0.0,
				Roughness: 0.35,
				Emissive:  math3d.Vec3{X: 2.6, Y: 1.05, Z: 0.18},
			},
		},
		{
			sub: p.emissiveEyes,
			mat: scenemodel.Material{
				Name:      "sphinx_guardian_eyes",
				BaseColor: eyeColor,
				Metallic:  0.10,
				Roughness: 0.20,
				Emissive:  eyeEmissive,
			},
		},
		{
			sub: p.charcoalAsh,
			mat: scenemodel.Material{
				Name:      "sphinx_brazier_ash",
				BaseColor: msphxHexColor(0x26, 0x23, 0x20),
				Metallic:  0.0,
				Roughness: 0.95,
			},
		},
	}
}

func msphxBuild(opts msphxOptions) (*scenemodel.Built, msphxReport, error) {
	defW, defD, defH := msphxDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := msphxNewRNG(opts.Seed)
	p := msphxNewParts()

	switch opts.Style {
	case "great", "guardian", "ruined":
		msphxBuildPedestal(p, opts.Style, rng)
		msphxBuildLionBody(p, opts.Style, rng)
		msphxBuildDreamStele(p, opts.Style, opts.Lit, rng)
		msphxBuildPharaonicHead(p, opts.Style, opts.Lit, rng)
		if opts.Style == "guardian" {
			msphxBuildGuardianDetails(p, opts.Lit, rng)
		} else if opts.Style == "ruined" {
			msphxBuildRuinedDetails(p, rng)
		}
	default:
		return nil, msphxReport{}, fmt.Errorf("gen mesh sphinx: unsupported style %q", opts.Style)
	}

	msphxNormalizeAndScale(p.all(), targetW, targetD, targetH)

	defs := msphxStyleMaterials(p, opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, def := range defs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sphinx")
	if err := root.AddChild(node); err != nil {
		return nil, msphxReport{}, fmt.Errorf("gen mesh sphinx: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphinx": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sphinx",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
	}
	bMin, bMax, _ := msphxComputeBounds(p.all())

	rep := msphxReport{
		Style:     opts.Style,
		Width:     msphxCleanZero(bMax[0] - bMin[0]),
		Depth:     msphxCleanZero(bMax[2] - bMin[2]),
		Height:    msphxCleanZero(bMax[1] - bMin[1]),
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msphxCleanVec3(bMin),
		BoundsMax: msphxCleanVec3(bMax),
	}
	return built, rep, nil
}

func msphxWriteGLB(outPath string, opts msphxOptions) (msphxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msphxReport{}, errors.New("gen mesh sphinx: output path is required")
	}

	built, rep, err := msphxBuild(opts)
	if err != nil {
		return msphxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msphxReport{}, fmt.Errorf("gen mesh sphinx: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msphxReport{}, fmt.Errorf("gen mesh sphinx: mkdir: %w", err)
	}
	if err := msphxWriteFileAtomic(outPath, glbBytes); err != nil {
		return msphxReport{}, fmt.Errorf("gen mesh sphinx: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func msphxCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msphxCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msphxCleanZero(v[0]), msphxCleanZero(v[1]), msphxCleanZero(v[2])}
}

func msphxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsphinx-*.tmp")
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
