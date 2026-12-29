package meshmi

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
	mmmcDefaultStyle  = "classic"
	mmmcDefaultWidth  = 1.10
	mmmcDefaultDepth  = 0.72
	mmmcDefaultHeight = 0.78
	mmmcDefaultMouth  = 0.68
	mmmcDefaultSeed   = int64(1)

	mmmcMinDim = 0.2
	mmmcMaxDim = 20.0
)

var MeshmimicchestCommand = &clikit.Command{
	Name:    "meshmimicchest",
	Summary: "Generate procedural RPG mimic monster treasure chest GLBs (classic, ironbound, eldritch)",
	Define:  mmmcDefine,
}

type mmmcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Mouth  float64
	Seed   int64
}

type mmmcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Mouth     float64    `json:"mouth"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmmcResult struct {
	clikit.Result
	mmmcReport
}

func mmmcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		mouth   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmmcDefaultStyle, "mimic chest `style`: classic, ironbound, or eldritch")
	fs.Float64Var(&width, "width", mmmcDefaultWidth, "overall chest `width` in meters (0.2..20)")
	fs.Float64Var(&depth, "depth", mmmcDefaultDepth, "overall chest `depth` in meters (0.2..20)")
	fs.Float64Var(&height, "height", mmmcDefaultHeight, "overall closed chest `height` in meters (0.2..20)")
	fs.Float64Var(&mouth, "mouth", mmmcDefaultMouth, "jaw openness `ratio` (0..1; 0 closed disguise, 1 wide lunging maw)")
	fs.Int64Var(&seed, "seed", mmmcDefaultSeed, "deterministic PRNG `seed` for fangs, coins, eyes, and tentacles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mimicchest takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mimicchest needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "ironbound", "eldritch":
		default:
			return clikit.Usagef("-style must be classic, ironbound, or eldritch, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mmmcMinDim || width > mmmcMaxDim {
			return clikit.Usagef("-width must be finite and in [%.1f, %.0f], got %v", mmmcMinDim, mmmcMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mmmcMinDim || depth > mmmcMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.0f], got %v", mmmcMinDim, mmmcMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mmmcMinDim || height > mmmcMaxDim {
			return clikit.Usagef("-height must be finite and in [%.1f, %.0f], got %v", mmmcMinDim, mmmcMaxDim, height)
		}
		if math.IsNaN(mouth) || math.IsInf(mouth, 0) || mouth < 0 || mouth > 1 {
			return clikit.Usagef("-mouth must be finite and in [0, 1], got %v", mouth)
		}

		opts := mmmcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Mouth:  mouth,
			Seed:   seed,
		}

		rep, err := mmmcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmmcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmimicchest"},
			mmmcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, mouth=%.2f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Mouth, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type mmmcRNG struct {
	state uint64
}

func mmmcNewRNG(seed int64) *mmmcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmmcRNG{state: s}
}

func (r *mmmcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mmmcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmmcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mmmcVec3 struct {
	x, y, z float64
}

func mmmcAdd(a, b mmmcVec3) mmmcVec3           { return mmmcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mmmcSub(a, b mmmcVec3) mmmcVec3           { return mmmcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mmmcScale(a mmmcVec3, s float64) mmmcVec3 { return mmmcVec3{a.x * s, a.y * s, a.z * s} }
func mmmcDot(a, b mmmcVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mmmcCross(a, b mmmcVec3) mmmcVec3 {
	return mmmcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmmcLen(v mmmcVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mmmcNorm(v mmmcVec3) mmmcVec3 {
	l := mmmcLen(v)
	if l < 1e-12 {
		return mmmcVec3{0, 1, 0}
	}
	return mmmcVec3{v.x / l, v.y / l, v.z / l}
}

func mmmcRotX(v mmmcVec3, rad float64) mmmcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmmcVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mmmcRotY(v mmmcVec3, rad float64) mmmcVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmmcVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mmmcOrthoBasis(axis mmmcVec3) (mmmcVec3, mmmcVec3, mmmcVec3) {
	n := mmmcNorm(axis)
	ref := mmmcVec3{0, 1, 0}
	if math.Abs(mmmcDot(n, ref)) > 0.92 {
		ref = mmmcVec3{1, 0, 0}
	}
	u := mmmcNorm(mmmcCross(ref, n))
	v := mmmcNorm(mmmcCross(n, u))
	return u, v, n
}

func mmmcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmmcSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mmmcSRGBToLinear(r), mmmcSRGBToLinear(g), mmmcSRGBToLinear(b)}
}

type mmmcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmmcSubmesh) addVertex(p, n mmmcVec3, u, v float64) uint32 {
	nn := mmmcNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmmcSubmesh) addQuad(a, b, c, d mmmcVec3) {
	n := mmmcCross(mmmcSub(b, a), mmmcSub(c, a))
	if mmmcLen(n) < 1e-12 {
		n = mmmcCross(mmmcSub(c, a), mmmcSub(d, a))
		if mmmcLen(n) < 1e-12 {
			return
		}
	}
	n = mmmcNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 1, 1)
	i3 := s.addVertex(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mmmcSubmesh) addTri(a, b, c mmmcVec3) {
	n := mmmcCross(mmmcSub(b, a), mmmcSub(c, a))
	if mmmcLen(n) < 1e-12 {
		return
	}
	n = mmmcNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mmmcSubmesh) addOrientedBox(center, ux, uy, uz mmmcVec3, hx, hy, hz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	vx := mmmcScale(mmmcNorm(ux), hx)
	vy := mmmcScale(mmmcNorm(uy), hy)
	vz := mmmcScale(mmmcNorm(uz), hz)
	p := func(sx, sy, sz float64) mmmcVec3 {
		return mmmcAdd(center, mmmcAdd(mmmcAdd(mmmcScale(vx, sx), mmmcScale(vy, sy)), mmmcScale(vz, sz)))
	}
	// Outward CCW winding on all 6 faces.
	s.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
	s.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	s.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	s.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
}

func (s *mmmcSubmesh) addBox(center mmmcVec3, sx, sy, sz float64) {
	s.addOrientedBox(center, mmmcVec3{1, 0, 0}, mmmcVec3{0, 1, 0}, mmmcVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

func (s *mmmcSubmesh) addCylinder(p0, p1 mmmcVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mmmcSub(p1, p0)
	h := mmmcLen(axis)
	if h < 1e-9 || segs < 3 {
		return
	}
	u, v, n := mmmcOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mmmcAdd(mmmcScale(u, ca), mmmcScale(v, sa))
		sideNorm := mmmcNorm(mmmcAdd(radDir, mmmcScale(n, slope)))
		q0 := mmmcAdd(p0, mmmcScale(radDir, r0))
		q1 := mmmcAdd(p1, mmmcScale(radDir, r1))
		ring0[i] = s.addVertex(q0, sideNorm, t, 0)
		ring1[i] = s.addVertex(q1, sideNorm, t, 1)
	}
	for i := 0; i < segs; i++ {
		if r0 > 1e-9 {
			s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1])
		}
		if r1 > 1e-9 {
			s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i])
		}
	}

	if cap0 && r0 > 1e-9 {
		negN := mmmcScale(n, -1)
		cIdx := s.addVertex(p0, negN, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmmcAdd(mmmcScale(u, ca), mmmcScale(v, sa))
			capRing[i] = s.addVertex(mmmcAdd(p0, mmmcScale(radDir, r0)), negN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := s.addVertex(p1, n, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmmcAdd(mmmcScale(u, ca), mmmcScale(v, sa))
			capRing[i] = s.addVertex(mmmcAdd(p1, mmmcScale(radDir, r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (s *mmmcSubmesh) addSphere(center mmmcVec3, rx, ry, rz float64, segs, rings int) {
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
			dx, dy, dz := clat*clon, slat, clat*slon
			pos := mmmcVec3{center.x + rx*dx, center.y + ry*dy, center.z + rz*dz}
			norm := mmmcNorm(mmmcVec3{dx / rx, dy / ry, dz / rz})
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

func (s *mmmcSubmesh) addTorus(center, axis mmmcVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, n := mmmcOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mmmcAdd(mmmcScale(u, cp), mmmcScale(v, sp))
		ringCenter := mmmcAdd(center, mmmcScale(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			norm := mmmcAdd(mmmcScale(radDir, ct), mmmcScale(n, st))
			pos := mmmcAdd(ringCenter, mmmcScale(norm, minorR))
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

// addSweptTube sweeps an elliptical cross-section along spine points with radii (rx, ry).
func (s *mmmcSubmesh) addSweptTube(pts []mmmcVec3, rxList, ryList []float64, radialSegs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || radialSegs < 4 {
		return
	}
	// Parallel-transport frame along the curve to avoid sudden twists.
	tangents := make([]mmmcVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mmmcVec3
		switch i {
		case 0:
			t = mmmcSub(pts[1], pts[0])
		case nPts - 1:
			t = mmmcSub(pts[nPts-1], pts[nPts-2])
		default:
			t = mmmcSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mmmcNorm(t)
	}
	u0, v0, _ := mmmcOrthoBasis(tangents[0])
	us := make([]mmmcVec3, nPts)
	vs := make([]mmmcVec3, nPts)
	us[0], vs[0] = u0, v0
	for i := 1; i < nPts; i++ {
		// Project previous u onto plane perpendicular to tangents[i].
		ti := tangents[i]
		proj := mmmcSub(us[i-1], mmmcScale(ti, mmmcDot(us[i-1], ti)))
		if mmmcLen(proj) < 1e-6 {
			us[i], vs[i], _ = mmmcOrthoBasis(ti)
		} else {
			us[i] = mmmcNorm(proj)
			vs[i] = mmmcNorm(mmmcCross(ti, us[i]))
		}
	}

	grid := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		tv := float64(i) / float64(nPts-1)
		rx, ry := rxList[i], ryList[i]
		if rx < 1e-5 {
			rx = 1e-5
		}
		if ry < 1e-5 {
			ry = 1e-5
		}
		row := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			tu := float64(j) / float64(radialSegs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			offset := mmmcAdd(mmmcScale(us[i], ca*rx), mmmcScale(vs[i], sa*ry))
			norm := mmmcNorm(mmmcAdd(mmmcScale(us[i], ca/rx), mmmcScale(vs[i], sa/ry)))
			row[j] = s.addVertex(mmmcAdd(pts[i], offset), norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
	if capStart && rxList[0] > 1e-5 && ryList[0] > 1e-5 {
		negT := mmmcScale(tangents[0], -1)
		cIdx := s.addVertex(pts[0], negT, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			offset := mmmcAdd(mmmcScale(us[0], ca*rxList[0]), mmmcScale(vs[0], sa*ryList[0]))
			ring[j] = s.addVertex(mmmcAdd(pts[0], offset), negT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, cIdx, ring[j+1], ring[j])
		}
	}
	if capEnd && rxList[nPts-1] > 1e-5 && ryList[nPts-1] > 1e-5 {
		last := nPts - 1
		posT := tangents[last]
		cIdx := s.addVertex(pts[last], posT, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			offset := mmmcAdd(mmmcScale(us[last], ca*rxList[last]), mmmcScale(vs[last], sa*ryList[last]))
			ring[j] = s.addVertex(mmmcAdd(pts[last], offset), posT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, cIdx, ring[j], ring[j+1])
		}
	}
}

// addCurvedFang builds a slightly curved conical tooth from base toward tip.
func (s *mmmcSubmesh) addCurvedFang(base, dir, bendDir mmmcVec3, baseR, length, bendAmt float64, segs int) {
	if baseR <= 1e-6 || length <= 1e-6 {
		return
	}
	dirN := mmmcNorm(dir)
	bendN := mmmcNorm(bendDir)
	steps := 5
	pts := make([]mmmcVec3, steps)
	rxs := make([]float64, steps)
	rys := make([]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		along := mmmcScale(dirN, length*t)
		curve := mmmcScale(bendN, bendAmt*t*t)
		pts[i] = mmmcAdd(mmmcAdd(base, along), curve)
		r := baseR * math.Pow(1.0-t, 0.85)
		if i == steps-1 {
			r = baseR * 0.04
		}
		rxs[i] = r
		rys[i] = r * 0.86
	}
	s.addSweptTube(pts, rxs, rys, segs, true, true)
}

// addArchShell extrudes an arched vault shell along X from -halfW to +halfW with thickness wallT.
func (s *mmmcSubmesh) addArchShell(x0, x1, baseY, halfD, archH, wallT float64, segs int, style string) {
	if x1 <= x0 || segs < 4 {
		return
	}
	archPoint := func(t, inset float64) (float64, float64) {
		// t in [0..1] goes from back (-halfD) to front (+halfD).
		ang := math.Pi * (1.0 - t)
		zRad := math.Max(1e-4, halfD-inset)
		yRad := math.Max(1e-4, archH-inset)
		switch style {
		case "ironbound":
			// Chamfered trapezoid war-chest profile.
			u := (t - 0.5) * 2.0 // -1..1
			au := math.Abs(u)
			z := u * zRad
			var y float64
			if au < 0.55 {
				y = yRad
			} else {
				f := (au - 0.55) / 0.45
				y = yRad * (1.0 - 0.82*f*f)
			}
			return baseY + y, z
		case "eldritch":
			// Tall pointed/ogee royal vault profile.
			z := math.Cos(ang) * zRad
			sy := math.Sin(ang)
			y := (math.Pow(sy, 0.82) + 0.14*math.Pow(sy, 4.0)) * yRad
			return baseY + y, z
		default:
			// Classic rounded barrel vault.
			z := math.Cos(ang) * zRad
			y := math.Sin(ang) * yRad
			return baseY + y, z
		}
	}

	outY := make([]float64, segs+1)
	outZ := make([]float64, segs+1)
	inY := make([]float64, segs+1)
	inZ := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		outY[i], outZ[i] = archPoint(t, 0)
		inY[i], inZ[i] = archPoint(t, wallT)
	}

	// Outer & inner vault faces along X.
	for i := 0; i < segs; i++ {
		// Outer face: outward normal points up/outward.
		o00 := mmmcVec3{x0, outY[i], outZ[i]}
		o10 := mmmcVec3{x1, outY[i], outZ[i]}
		o11 := mmmcVec3{x1, outY[i+1], outZ[i+1]}
		o01 := mmmcVec3{x0, outY[i+1], outZ[i+1]}
		s.addQuad(o00, o01, o11, o10)

		// Inner face: inward normal points into cavity.
		i00 := mmmcVec3{x0, inY[i], inZ[i]}
		i10 := mmmcVec3{x1, inY[i], inZ[i]}
		i11 := mmmcVec3{x1, inY[i+1], inZ[i+1]}
		i01 := mmmcVec3{x0, inY[i+1], inZ[i+1]}
		s.addQuad(i00, i10, i11, i01)
	}

	// Bottom rim strips at back (i=0) and front (i=segs).
	s.addQuad(
		mmmcVec3{x0, outY[0], outZ[0]},
		mmmcVec3{x1, outY[0], outZ[0]},
		mmmcVec3{x1, inY[0], inZ[0]},
		mmmcVec3{x0, inY[0], inZ[0]},
	)
	s.addQuad(
		mmmcVec3{x0, inY[segs], inZ[segs]},
		mmmcVec3{x1, inY[segs], inZ[segs]},
		mmmcVec3{x1, outY[segs], outZ[segs]},
		mmmcVec3{x0, outY[segs], outZ[segs]},
	)

	// Left (x0) and right (x1) closed arch end-walls.
	for i := 0; i < segs; i++ {
		// Left end-wall outer face (-X normal).
		s.addQuad(
			mmmcVec3{x0, inY[i], inZ[i]},
			mmmcVec3{x0, inY[i+1], inZ[i+1]},
			mmmcVec3{x0, outY[i+1], outZ[i+1]},
			mmmcVec3{x0, outY[i], outZ[i]},
		)
		// Right end-wall outer face (+X normal).
		s.addQuad(
			mmmcVec3{x1, outY[i], outZ[i]},
			mmmcVec3{x1, outY[i+1], outZ[i+1]},
			mmmcVec3{x1, inY[i+1], inZ[i+1]},
			mmmcVec3{x1, inY[i], inZ[i]},
		)
	}
}

// addArchEndCap fills the solid end gable of the lid at xPos (facing -X if normalSign < 0, +X if > 0).
func (s *mmmcSubmesh) addArchEndCap(xPos, baseY, halfD, archH float64, segs int, normalSign float64, style string) {
	center := mmmcVec3{xPos, baseY, 0}
	archPoint := func(t float64) mmmcVec3 {
		ang := math.Pi * (1.0 - t)
		switch style {
		case "ironbound":
			u := (t - 0.5) * 2.0
			au := math.Abs(u)
			z := u * halfD
			var y float64
			if au < 0.55 {
				y = archH
			} else {
				f := (au - 0.55) / 0.45
				y = archH * (1.0 - 0.82*f*f)
			}
			return mmmcVec3{xPos, baseY + y, z}
		case "eldritch":
			z := math.Cos(ang) * halfD
			sy := math.Sin(ang)
			y := (math.Pow(sy, 0.82) + 0.14*math.Pow(sy, 4.0)) * archH
			return mmmcVec3{xPos, baseY + y, z}
		default:
			return mmmcVec3{xPos, baseY + math.Sin(ang)*archH, math.Cos(ang) * halfD}
		}
	}
	for i := 0; i < segs; i++ {
		p0 := archPoint(float64(i) / float64(segs))
		p1 := archPoint(float64(i+1) / float64(segs))
		if normalSign > 0 {
			s.addTri(center, p1, p0)
		} else {
			s.addTri(center, p0, p1)
		}
	}
}

// addGem creates a faceted diamond/bipyramid crystal gem.
func (s *mmmcSubmesh) addGem(center mmmcVec3, radius, height float64, facets int) {
	if radius <= 1e-6 || height <= 1e-6 || facets < 4 {
		return
	}
	top := mmmcVec3{center.x, center.y + height*0.55, center.z}
	bot := mmmcVec3{center.x, center.y - height*0.45, center.z}
	ring := make([]mmmcVec3, facets)
	for i := 0; i < facets; i++ {
		ang := float64(i) / float64(facets) * 2 * math.Pi
		ring[i] = mmmcVec3{center.x + radius*math.Cos(ang), center.y, center.z + radius*math.Sin(ang)}
	}
	for i := 0; i < facets; i++ {
		j := (i + 1) % facets
		s.addTri(ring[i], top, ring[j])
		s.addTri(ring[j], bot, ring[i])
	}
}

func (s *mmmcSubmesh) transform(fn func(p, n mmmcVec3) (mmmcVec3, mmmcVec3)) {
	for i := range s.positions {
		p := mmmcVec3{float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)}
		n := mmmcVec3{float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)}
		np, nn := fn(p, n)
		nn = mmmcNorm(nn)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

func (s *mmmcSubmesh) appendFrom(other *mmmcSubmesh) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

type mmmcRig struct {
	wood     *mmmcSubmesh
	metal    *mmmcSubmesh
	flesh    *mmmcSubmesh
	fang     *mmmcSubmesh
	eye      *mmmcSubmesh
	pupil    *mmmcSubmesh
	gold     *mmmcSubmesh
	tentacle *mmmcSubmesh
	gem      *mmmcSubmesh
}

func mmmcNewRig() *mmmcRig {
	return &mmmcRig{
		wood:     &mmmcSubmesh{},
		metal:    &mmmcSubmesh{},
		flesh:    &mmmcSubmesh{},
		fang:     &mmmcSubmesh{},
		eye:      &mmmcSubmesh{},
		pupil:    &mmmcSubmesh{},
		gold:     &mmmcSubmesh{},
		tentacle: &mmmcSubmesh{},
		gem:      &mmmcSubmesh{},
	}
}

func (r *mmmcRig) all() []*mmmcSubmesh {
	return []*mmmcSubmesh{
		r.wood, r.metal, r.flesh, r.fang, r.eye, r.pupil, r.gold, r.tentacle, r.gem,
	}
}

func (r *mmmcRig) appendFrom(other *mmmcRig) {
	r.wood.appendFrom(other.wood)
	r.metal.appendFrom(other.metal)
	r.flesh.appendFrom(other.flesh)
	r.fang.appendFrom(other.fang)
	r.eye.appendFrom(other.eye)
	r.pupil.appendFrom(other.pupil)
	r.gold.appendFrom(other.gold)
	r.tentacle.appendFrom(other.tentacle)
	r.gem.appendFrom(other.gem)
}

func (r *mmmcRig) rotateAroundHinge(hingeY, hingeZ, rad float64) {
	fn := func(p, n mmmcVec3) (mmmcVec3, mmmcVec3) {
		rel := mmmcVec3{p.x, p.y - hingeY, p.z - hingeZ}
		rotP := mmmcRotX(rel, rad)
		rotN := mmmcRotX(n, rad)
		return mmmcVec3{rotP.x, rotP.y + hingeY, rotP.z + hingeZ}, rotN
	}
	for _, sub := range r.all() {
		sub.transform(fn)
	}
}

// mmmcAddEye places a glowing monster eye orb with a dark vertical slit pupil and fleshy/metal bezel.
func mmmcAddEye(rig *mmmcRig, center, lookDir mmmcVec3, radius float64, rimSub *mmmcSubmesh) {
	if radius <= 1e-6 {
		return
	}
	u, v, n := mmmcOrthoBasis(lookDir)
	// Eyeball sphere.
	rig.eye.addSphere(center, radius, radius, radius, 14, 10)
	// Vertical slit pupil protruding slightly along lookDir.
	pupilCenter := mmmcAdd(center, mmmcScale(n, radius*0.86))
	rig.pupil.addOrientedBox(pupilCenter, u, v, n, radius*0.14, radius*0.58, radius*0.24)
	// Eyelid / socket bezel ring.
	if rimSub != nil {
		rimCenter := mmmcAdd(center, mmmcScale(n, -radius*0.18))
		rimSub.addTorus(rimCenter, n, radius*0.95, radius*0.26, 16, 8)
	}
}

// mmmcAddChainLoop builds a short hanging chain of interlocking torus links.
func mmmcAddChainLoop(sub *mmmcSubmesh, p0, p1 mmmcVec3, sag, linkR, wireR float64, links int) {
	if links < 2 {
		return
	}
	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		pos := mmmcAdd(mmmcScale(p0, 1.0-t), mmmcScale(p1, t))
		pos.y -= sag * 4.0 * t * (1.0 - t)
		axis := mmmcVec3{0, 0, 1}
		if i%2 == 1 {
			axis = mmmcVec3{1, 0, 0}
		}
		sub.addTorus(pos, axis, linkR, wireR, 12, 6)
	}
}

// mmmcAddClawedLeg builds a hunched wooden/iron mimic leg with 3 forged claws for the ironbound style.
func mmmcAddClawedLeg(rig *mmmcRig, hip mmmcVec3, sideX, sideZ, legH, scale float64) {
	knee := mmmcVec3{
		x: hip.x + sideX*0.16*scale,
		y: hip.y - legH*0.42,
		z: hip.z + sideZ*0.12*scale,
	}
	ankle := mmmcVec3{
		x: hip.x + sideX*0.10*scale,
		y: hip.y - legH*0.92,
		z: hip.z + sideZ*0.16*scale,
	}
	footY := hip.y - legH

	// Upper wooden thigh + lower shin.
	rig.wood.addCylinder(hip, knee, 0.068*scale, 0.056*scale, 10, true, true)
	rig.wood.addCylinder(knee, ankle, 0.054*scale, 0.042*scale, 10, true, true)
	// Iron knee cap & ankle cuff.
	rig.metal.addSphere(knee, 0.066*scale, 0.064*scale, 0.066*scale, 10, 8)
	rig.metal.addCylinder(
		mmmcVec3{ankle.x, ankle.y + 0.03*scale, ankle.z},
		mmmcVec3{ankle.x, footY + 0.02*scale, ankle.z},
		0.050*scale, 0.058*scale, 10, true, true,
	)

	// Three splayed forged claws gripping the floor.
	baseDir := mmmcNorm(mmmcVec3{sideX * 0.65, 0, sideZ * 0.85})
	for _, yaw := range []float64{-0.48, 0.0, 0.48} {
		dir := mmmcRotY(baseDir, yaw)
		clawBase := mmmcVec3{ankle.x + dir.x*0.03*scale, footY + 0.032*scale, ankle.z + dir.z*0.03*scale}
		clawDir := mmmcNorm(mmmcVec3{dir.x, -0.22, dir.z})
		rig.metal.addCurvedFang(clawBase, clawDir, mmmcVec3{0, -1, 0}, 0.022*scale, 0.11*scale, 0.025*scale, 7)
	}
}

// mmmcAddTongue builds the iconic sinuous curling crimson mimic tongue.
func mmmcAddTongue(rig *mmmcRig, w, d, baseTopY, mouth float64, rng *mmmcRNG) {
	if mouth < 0.12 {
		return
	}
	unfurl := math.Min(1.0, (mouth-0.10)/0.65)
	halfD := d * 0.5
	sway := rng.rangeF(-0.08, 0.08) * w

	const nPts = 14
	pts := make([]mmmcVec3, nPts)
	rxs := make([]float64, nPts)
	rys := make([]float64, nPts)
	for i := 0; i < nPts; i++ {
		t := float64(i) / float64(nPts-1)
		// Emerge from deep inside throat, arch up over front rim, then curl down and forward.
		z := -halfD*0.30 + t*(halfD*0.30+halfD*0.58+d*0.58*unfurl)
		archY := baseTopY - 0.10*d + math.Sin(t*math.Pi*0.85)*(0.18*d*unfurl+0.08*d)
		droopY := -math.Pow(math.Max(0, t-0.38)/0.62, 1.75) * (0.46 * d * unfurl)
		curlUp := math.Pow(math.Max(0, t-0.75)/0.25, 2.0) * (0.08 * d * unfurl)
		y := archY + droopY + curlUp
		x := sway*math.Sin(t*math.Pi*1.4) + 0.045*w*math.Sin(t*math.Pi*2.1)*unfurl

		pts[i] = mmmcVec3{x, y, z}
		// Wide flattened fleshy ribbon tapering to a curled tip.
		widthFactor := (1.0 - 0.68*math.Pow(t, 1.35)) * (0.85 + 0.15*math.Sin(t*math.Pi))
		rxs[i] = w * 0.135 * widthFactor
		rys[i] = d * 0.058 * (1.0 - 0.55*math.Pow(t, 1.2))
	}
	rig.flesh.addSweptTube(pts, rxs, rys, 12, true, true)
}

// mmmcAddTentacle builds a sinuous curling eldritch tentacle with underside suckers.
func mmmcAddTentacle(rig *mmmcRig, root, initDir mmmcVec3, length, baseR float64, rng *mmmcRNG) {
	const nPts = 12
	pts := make([]mmmcVec3, nPts)
	rxs := make([]float64, nPts)
	rys := make([]float64, nPts)

	dirN := mmmcNorm(initDir)
	side := mmmcNorm(mmmcCross(dirN, mmmcVec3{0, 1, 0}))
	if mmmcLen(side) < 1e-4 {
		side = mmmcVec3{1, 0, 0}
	}
	phase := rng.rangeF(0, 2*math.Pi)
	curlLift := rng.rangeF(0.28, 0.55)
	swayAmp := rng.rangeF(0.14, 0.28) * length

	for i := 0; i < nPts; i++ {
		t := float64(i) / float64(nPts-1)
		along := mmmcScale(dirN, length*t)
		wave := mmmcScale(side, math.Sin(t*math.Pi*1.7+phase)*swayAmp*t)
		up := (math.Sin(t*math.Pi*1.15)*curlLift - 0.18*t*t) * length
		p := mmmcAdd(mmmcAdd(root, along), wave)
		p.y += up
		pts[i] = p
		r := baseR * math.Pow(1.0-t, 0.78)
		if i == nPts-1 {
			r = baseR * 0.10
		}
		rxs[i] = r
		rys[i] = r
	}
	rig.tentacle.addSweptTube(pts, rxs, rys, 10, true, true)

	// Add small fleshy sucker rings along the underside of the tentacle.
	for i := 2; i < nPts-2; i += 2 {
		r := rxs[i]
		p := pts[i]
		suckerPos := mmmcVec3{p.x, p.y - r*0.82, p.z}
		rig.flesh.addTorus(suckerPos, mmmcVec3{0, 1, 0}, r*0.42, r*0.18, 8, 5)
	}
}

// mmmcAddGoldHoard populates the inner chest cavity with coin mounds and spills coins on the floor.
func mmmcAddGoldHoard(rig *mmmcRig, w, d, floorY, baseTopY, groundY float64, style string, rng *mmmcRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	coinR := math.Min(w, d) * 0.042
	coinH := coinR * 0.24

	// Inner treasure mound (sits behind the front gums).
	moundY := floorY + (baseTopY-floorY)*0.52
	rig.gold.addSphere(mmmcVec3{0, moundY, -halfD * 0.08}, halfW*0.76, (baseTopY-floorY)*0.34, halfD*0.62, 16, 8)

	// Stacked coin piles inside the chest.
	for i := 0; i < 18; i++ {
		cx := rng.rangeF(-halfW*0.68, halfW*0.68)
		cz := rng.rangeF(-halfD*0.58, halfD*0.35)
		cy := moundY + rng.rangeF(0.02, 0.14)*(baseTopY-floorY)
		rig.gold.addCylinder(
			mmmcVec3{cx, cy, cz},
			mmmcVec3{cx, cy + coinH*rng.rangeF(1.0, 2.5), cz},
			coinR, coinR, 10, true, true,
		)
	}

	// Scattered spilled gold coins on the floor in front of the chest.
	spillCount := 14
	if style == "eldritch" {
		spillCount = 10
	}
	for i := 0; i < spillCount; i++ {
		cx := rng.rangeF(-halfW*0.95, halfW*0.95)
		cz := halfD + rng.rangeF(0.06*d, 0.52*d)
		tiltX := rng.rangeF(-0.18, 0.18)
		tiltZ := rng.rangeF(-0.18, 0.18)
		p0 := mmmcVec3{cx, groundY + coinH*0.5, cz}
		p1 := mmmcVec3{cx + tiltX*coinH, groundY + coinH*1.6, cz + tiltZ*coinH}
		rig.gold.addCylinder(p0, p1, coinR, coinR, 10, true, true)
	}

	// Glittering gems nestled in the hoard and spilled out front.
	gemCount := 4
	if style == "eldritch" {
		gemCount = 8
	}
	for i := 0; i < gemCount; i++ {
		var gx, gy, gz float64
		if i%2 == 0 {
			gx = rng.rangeF(-halfW*0.58, halfW*0.58)
			gz = rng.rangeF(-halfD*0.42, halfD*0.28)
			gy = moundY + (baseTopY-floorY)*0.22
		} else {
			gx = rng.rangeF(-halfW*0.80, halfW*0.80)
			gz = halfD + rng.rangeF(0.10*d, 0.44*d)
			gy = groundY + coinR*0.65
		}
		rig.gem.addGem(mmmcVec3{gx, gy, gz}, coinR*1.05, coinR*1.65, 6)
	}
}

// mmmcAddJawFangs adds rows of conical fangs along the front and sides of either lower (dirY=+1) or upper (dirY=-1) jaw.
func mmmcAddJawFangs(rig *mmmcRig, w, d, jawY, dirY, mouth float64, style string, rng *mmmcRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	scale := math.Min(w, d)

	// Scale fang visibility slightly when closed so disguise looks tighter.
	vis := 0.42 + 0.58*math.Min(1.0, mouth*1.6)
	baseLen := scale * 0.16 * vis
	baseRad := scale * 0.036
	if style == "ironbound" {
		baseLen *= 1.15
		baseRad *= 1.12
	}

	// Front row of teeth along +Z rim.
	frontCount := 7
	if style == "ironbound" {
		frontCount = 6
	}
	for i := 0; i < frontCount; i++ {
		t := float64(i) / float64(frontCount-1) // 0..1
		x := -halfW*0.76 + t*(w*0.76)
		z := halfD - scale*0.085
		// Larger canines near the front corners.
		cornerBoost := 1.0
		if i == 1 || i == frontCount-2 {
			cornerBoost = 1.42
		} else if i == 0 || i == frontCount-1 {
			cornerBoost = 1.12
		}
		fLen := baseLen * cornerBoost * rng.rangeF(0.84, 1.18)
		fRad := baseRad * (0.85 + 0.25*cornerBoost) * rng.rangeF(0.88, 1.12)
		leanX := rng.rangeF(-0.18, 0.18)
		leanZ := rng.rangeF(0.05, 0.22)
		dir := mmmcNorm(mmmcVec3{leanX, dirY, leanZ})
		bend := mmmcVec3{0, 0, -1} // Curve slightly inward like a predator's fangs.
		rig.fang.addCurvedFang(mmmcVec3{x, jawY, z}, dir, bend, fRad, fLen, fLen*0.22, 8)
	}

	// Side rows of teeth along -X and +X rims.
	sideCount := 4
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < sideCount; i++ {
			t := float64(i+1) / float64(sideCount+1)
			z := halfD*0.72 - t*(d*0.92)
			x := sx * (halfW - scale*0.085)
			taper := 1.0 - 0.35*t
			fLen := baseLen * taper * rng.rangeF(0.82, 1.15)
			fRad := baseRad * taper * rng.rangeF(0.85, 1.10)
			dir := mmmcNorm(mmmcVec3{sx * 0.14, dirY, rng.rangeF(-0.10, 0.12)})
			bend := mmmcVec3{-sx, 0, 0}
			rig.fang.addCurvedFang(mmmcVec3{x, jawY, z}, dir, bend, fRad, fLen, fLen*0.18, 7)
		}
	}
}

func mmmcBuildMaterials(style string) map[string]scenemodel.Material {
	var woodCol, metalCol, fangCol, eyeCol, gemCol [3]float64
	var metalRough, fangMetal, fangRough float32
	var eyeEmissiveScale float32

	switch style {
	case "ironbound":
		woodCol = mmmcSRGB(0.19, 0.14, 0.11)  // Charred dark ironwood
		metalCol = mmmcSRGB(0.24, 0.26, 0.29) // Dark riveted forged steel
		metalRough = 0.44
		fangCol = mmmcSRGB(0.36, 0.38, 0.42) // Crooked forged iron teeth
		fangMetal, fangRough = 0.82, 0.38
		eyeCol = mmmcSRGB(1.00, 0.34, 0.08) // Fiery furnace orange-red eyes
		eyeEmissiveScale = 2.6
		gemCol = mmmcSRGB(0.85, 0.14, 0.18) // Blood ruby
	case "eldritch":
		woodCol = mmmcSRGB(0.20, 0.10, 0.18)  // Deep royal purple-mahogany
		metalCol = mmmcSRGB(0.86, 0.68, 0.24) // Ornate gilded royal brass/gold
		metalRough = 0.24
		fangCol = mmmcSRGB(0.90, 0.86, 0.74) // Pale ivory bone fangs
		fangMetal, fangRough = 0.0, 0.34
		eyeCol = mmmcSRGB(0.76, 0.26, 1.00) // Glowing arcane violet eye-orbs
		eyeEmissiveScale = 2.8
		gemCol = mmmcSRGB(0.24, 0.92, 0.78) // Arcane aquamarine/emerald gems
	default: // "classic"
		woodCol = mmmcSRGB(0.32, 0.19, 0.10)  // Aged dark oak
		metalCol = mmmcSRGB(0.30, 0.31, 0.34) // Wrought dungeon iron bands
		metalRough = 0.40
		fangCol = mmmcSRGB(0.92, 0.87, 0.72) // Yellowed conical ivory fangs
		fangMetal, fangRough = 0.0, 0.32
		eyeCol = mmmcSRGB(1.00, 0.84, 0.14) // Glowing yellow predator eyes
		eyeEmissiveScale = 2.4
		gemCol = mmmcSRGB(0.88, 0.14, 0.26) // Treasure ruby
	}

	fleshCol := mmmcSRGB(0.56, 0.11, 0.14)    // Wet fleshy crimson tongue & gums
	pupilCol := mmmcSRGB(0.03, 0.02, 0.03)    // Obsidian slit pupils
	goldCol := mmmcSRGB(0.95, 0.76, 0.22)     // Bright gold coins
	tentacleCol := mmmcSRGB(0.34, 0.14, 0.46) // Curling eldritch purple tentacles

	opaque := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "mimic_wood", // seen from both sides
			BaseColor:   math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
			Metallic:    metal,
			Roughness:   rough,
			IOR:         1.5,
			AlphaMode:   render3d.AlphaOpaque,
		}
	}

	return map[string]scenemodel.Material{
		"mimic_wood":     opaque("mimic_wood", woodCol, 0.0, 0.76),
		"mimic_metal":    opaque("mimic_metal", metalCol, 0.88, metalRough),
		"mimic_flesh":    opaque("mimic_flesh", fleshCol, 0.02, 0.28),
		"mimic_fang":     opaque("mimic_fang", fangCol, fangMetal, fangRough),
		"mimic_pupil":    opaque("mimic_pupil", pupilCol, 0.05, 0.12),
		"mimic_gold":     opaque("mimic_gold", goldCol, 0.96, 0.20),
		"mimic_tentacle": opaque("mimic_tentacle", tentacleCol, 0.04, 0.34),
		"mimic_eye": {
			Name:      "mimic_eye",
			BaseColor: math3d.Vec4{X: float32(eyeCol[0]), Y: float32(eyeCol[1]), Z: float32(eyeCol[2]), W: 1.0},
			Emissive:  math3d.Vec3{X: float32(eyeCol[0]) * eyeEmissiveScale, Y: float32(eyeCol[1]) * eyeEmissiveScale, Z: float32(eyeCol[2]) * eyeEmissiveScale},
			Metallic:  0.05,
			Roughness: 0.14,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"mimic_gem": {
			Name:      "mimic_gem",
			BaseColor: math3d.Vec4{X: float32(gemCol[0]), Y: float32(gemCol[1]), Z: float32(gemCol[2]), W: 1.0},
			Emissive:  math3d.Vec3{X: float32(gemCol[0]) * 0.45, Y: float32(gemCol[1]) * 0.45, Z: float32(gemCol[2]) * 0.45},
			Metallic:  0.15,
			Roughness: 0.10,
			IOR:       1.75,
			AlphaMode: render3d.AlphaOpaque,
		},
	}
}

func mmmcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mmmcBuild(opts mmmcOptions) (*scenemodel.Built, mmmcReport, error) {
	rng := mmmcNewRNG(opts.Seed)
	rig := mmmcNewRig()
	lid := mmmcNewRig()

	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW, halfD := w*0.5, d*0.5
	scale := math.Min(w, d)

	legLift := 0.0
	if opts.Style == "ironbound" {
		legLift = h * 0.24
	}
	baseH := h * 0.58
	lidArchH := h * 0.42
	if opts.Style == "eldritch" {
		lidArchH = h * 0.48
	}
	baseBotY := legLift
	baseTopY := baseBotY + baseH
	wallT := math.Max(0.035, scale*0.085)

	// 1. Lower Chest Body (hollow walls + plank relief).
	// Floor slab.
	rig.wood.addBox(mmmcVec3{0, baseBotY + wallT*0.5, 0}, w-wallT*0.4, wallT, d-wallT*0.4)
	// Front & back walls.
	rig.wood.addBox(mmmcVec3{0, baseBotY + baseH*0.5, halfD - wallT*0.5}, w, baseH, wallT)
	rig.wood.addBox(mmmcVec3{0, baseBotY + baseH*0.5, -halfD + wallT*0.5}, w, baseH, wallT)
	// Left & right walls.
	rig.wood.addBox(mmmcVec3{-halfW + wallT*0.5, baseBotY + baseH*0.5, 0}, wallT, baseH, d-wallT*1.8)
	rig.wood.addBox(mmmcVec3{halfW - wallT*0.5, baseBotY + baseH*0.5, 0}, wallT, baseH, d-wallT*1.8)

	// Horizontal wooden plank relief slats on front, back, and sides.
	plankRows := 4
	plankH := (baseH * 0.86) / float64(plankRows)
	plankGap := plankH * 0.14
	for i := 0; i < plankRows; i++ {
		py := baseBotY + baseH*0.07 + (float64(i)+0.5)*plankH
		rig.wood.addBox(mmmcVec3{0, py, halfD + 0.008*scale}, w*0.96, plankH-plankGap, 0.016*scale)
		rig.wood.addBox(mmmcVec3{0, py, -halfD - 0.008*scale}, w*0.96, plankH-plankGap, 0.016*scale)
		rig.wood.addBox(mmmcVec3{-halfW - 0.008*scale, py, 0}, 0.016*scale, plankH-plankGap, d*0.94)
		rig.wood.addBox(mmmcVec3{halfW + 0.008*scale, py, 0}, 0.016*scale, plankH-plankGap, d*0.94)
	}

	// Base plinth skids (classic & eldritch) or 4 crouched clawed legs (ironbound).
	if opts.Style == "ironbound" {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				hip := mmmcVec3{sx * halfW * 0.78, baseBotY + 0.04*scale, sz * halfD * 0.72}
				mmmcAddClawedLeg(rig, hip, sx, sz, legLift+0.04*scale, scale*1.15)
			}
		}
	} else {
		skidH := 0.045 * scale
		for _, sx := range []float64{-1, 1} {
			rig.metal.addBox(mmmcVec3{sx * (halfW - 0.08*scale), baseBotY - skidH*0.4, 0}, 0.11*scale, skidH, d*1.04)
		}
	}

	// 2. Metal Reinforcement Straps, Corner Brackets, Rivets, Lockplate & Handles.
	bandW := 0.085 * scale
	bandT := 0.026 * scale
	strapXs := []float64{-halfW + bandW*0.55, 0, halfW - bandW*0.55}
	if opts.Style == "ironbound" {
		bandW *= 1.18
		bandT *= 1.25
		strapXs = []float64{-halfW + bandW*0.5, -halfW * 0.34, halfW * 0.34, halfW - bandW*0.5}
	}

	for _, bx := range strapXs {
		// Vertical front & back iron straps.
		rig.metal.addBox(mmmcVec3{bx, baseBotY + baseH*0.5, halfD + bandT*0.65}, bandW, baseH+0.01*scale, bandT)
		rig.metal.addBox(mmmcVec3{bx, baseBotY + baseH*0.5, -halfD - bandT*0.65}, bandW, baseH+0.01*scale, bandT)
		// Domed rivets on straps.
		for _, ry := range []float64{0.18, 0.50, 0.82} {
			y := baseBotY + baseH*ry
			rig.metal.addSphere(mmmcVec3{bx, y, halfD + bandT*1.18}, bandT*0.55, bandT*0.55, bandT*0.40, 8, 6)
			rig.metal.addSphere(mmmcVec3{bx, y, -halfD - bandT*1.18}, bandT*0.55, bandT*0.55, bandT*0.40, 8, 6)
		}
	}

	// Horizontal rim & bottom bands wrapping the lower box.
	for _, yBand := range []float64{baseBotY + bandW*0.42, baseTopY - bandW*0.42} {
		rig.metal.addBox(mmmcVec3{0, yBand, halfD + bandT*0.5}, w+bandT*1.6, bandW*0.72, bandT)
		rig.metal.addBox(mmmcVec3{0, yBand, -halfD - bandT*0.5}, w+bandT*1.6, bandW*0.72, bandT)
		rig.metal.addBox(mmmcVec3{-halfW - bandT*0.5, yBand, 0}, bandT, bandW*0.72, d+bandT*1.6)
		rig.metal.addBox(mmmcVec3{halfW + bandT*0.5, yBand, 0}, bandT, bandW*0.72, d+bandT*1.6)
	}

	// Corner iron angle posts & ironbound corner war-spikes.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW + bandT*0.35)
			cz := sz * (halfD + bandT*0.35)
			rig.metal.addBox(mmmcVec3{cx, baseBotY + baseH*0.5, cz}, bandW*0.78, baseH+0.02*scale, bandW*0.78)
			if opts.Style == "ironbound" {
				for _, ry := range []float64{0.28, 0.72} {
					spBase := mmmcVec3{cx, baseBotY + baseH*ry, cz}
					spDir := mmmcNorm(mmmcVec3{sx, 0.12, sz})
					rig.metal.addCylinder(spBase, mmmcAdd(spBase, mmmcScale(spDir, 0.13*scale)), 0.030*scale, 0.002*scale, 7, true, false)
				}
			}
		}
	}

	// Front keyhole lockplate escutcheon on the lower box.
	lockW := 0.17 * scale
	lockH := 0.21 * scale
	lockY := baseTopY - lockH*0.55
	rig.metal.addBox(mmmcVec3{0, lockY, halfD + bandT*1.3}, lockW, lockH, bandT*1.1)
	rig.pupil.addBox(mmmcVec3{0, lockY - lockH*0.08, halfD + bandT*1.92}, lockW*0.18, lockH*0.34, bandT*0.3)
	rig.pupil.addSphere(mmmcVec3{0, lockY + lockH*0.10, halfD + bandT*1.90}, lockW*0.16, lockW*0.16, bandT*0.3, 8, 6)

	// Side handles (ring handles for classic, chained handles for ironbound, gilded scroll handles for eldritch).
	handleY := baseBotY + baseH*0.54
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW + bandT*1.1)
		rig.metal.addBox(mmmcVec3{px, handleY, 0}, bandT*0.9, 0.14*scale, 0.18*scale)
		switch opts.Style {
		case "ironbound":
			p0 := mmmcVec3{px + sx*0.03*scale, handleY + 0.02*scale, -0.14 * scale}
			p1 := mmmcVec3{px + sx*0.03*scale, handleY + 0.02*scale, 0.14 * scale}
			mmmcAddChainLoop(rig.metal, p0, p1, 0.14*scale, 0.030*scale, 0.011*scale, 7)
		case "eldritch":
			rig.metal.addTorus(mmmcVec3{px + sx*0.035*scale, handleY - 0.05*scale, 0}, mmmcVec3{1, 0, 0}, 0.095*scale, 0.020*scale, 16, 8)
			rig.gem.addGem(mmmcVec3{px + sx*0.02*scale, handleY + 0.02*scale, 0}, 0.034*scale, 0.055*scale, 6)
		default:
			rig.metal.addTorus(mmmcVec3{px + sx*0.03*scale, handleY - 0.055*scale, 0}, mmmcVec3{1, 0, 0}, 0.085*scale, 0.018*scale, 14, 7)
		}
	}

	// Back strap hinges at (y = baseTopY, z = -halfD).
	for _, hx := range []float64{-halfW * 0.62, halfW * 0.62} {
		rig.metal.addCylinder(
			mmmcVec3{hx - 0.065*scale, baseTopY, -halfD - bandT*0.9},
			mmmcVec3{hx + 0.065*scale, baseTopY, -halfD - bandT*0.9},
			0.026*scale, 0.026*scale, 10, true, true,
		)
	}

	// 3. Interior Lower Maw: Fleshy Throat, Lower Gum Ridge & Lower Fangs.
	// Inner dark crimson throat lining.
	rig.flesh.addBox(mmmcVec3{0, baseBotY + wallT + 0.02*scale, 0}, w-wallT*2.1, 0.04*scale, d-wallT*2.1)
	// Lower gum ridges along front, left, right.
	gumH := 0.055 * scale
	gumW := 0.065 * scale
	rig.flesh.addBox(mmmcVec3{0, baseTopY - gumH*0.25, halfD - wallT - gumW*0.35}, w-wallT*1.6, gumH, gumW)
	rig.flesh.addBox(mmmcVec3{-halfW + wallT + gumW*0.35, baseTopY - gumH*0.25, 0}, gumW, gumH, d-wallT*1.8)
	rig.flesh.addBox(mmmcVec3{halfW - wallT - gumW*0.35, baseTopY - gumH*0.25, 0}, gumW, gumH, d-wallT*1.8)
	// Lower jaw fangs pointing upward (+Y).
	mmmcAddJawFangs(rig, w, d, baseTopY-0.01*scale, 1.0, opts.Mouth, opts.Style, rng)

	// 4. Upper Arched Lid (built in lid-local space, then rotated around back hinge).
	lidSegs := 14
	lid.wood.addArchShell(-halfW, halfW, baseTopY, halfD, lidArchH, wallT, lidSegs, opts.Style)
	// Solid wooden end-gable caps on left and right of lid.
	lid.wood.addArchEndCap(-halfW, baseTopY, halfD, lidArchH, lidSegs, -1, opts.Style)
	lid.wood.addArchEndCap(halfW, baseTopY, halfD, lidArchH, lidSegs, 1, opts.Style)

	// Metal arch bands hugging the lid exterior.
	for _, bx := range strapXs {
		lid.metal.addArchShell(bx-bandW*0.52, bx+bandW*0.52, baseTopY, halfD+bandT*0.72, lidArchH+bandT*0.72, bandT*0.95, lidSegs, opts.Style)
		if opts.Style == "ironbound" {
			// Dorsal war-chest spikes along each lid steel strap.
			for _, ang := range []float64{0.30 * math.Pi, 0.50 * math.Pi, 0.70 * math.Pi} {
				sz := math.Cos(ang) * (halfD + bandT*0.72)
				sy := baseTopY + math.Sin(ang)*(lidArchH+bandT*0.72)
				spDir := mmmcNorm(mmmcVec3{0, math.Sin(ang), math.Cos(ang)})
				lid.metal.addCylinder(mmmcVec3{bx, sy, sz}, mmmcAdd(mmmcVec3{bx, sy, sz}, mmmcScale(spDir, 0.14*scale)), 0.028*scale, 0.002*scale, 7, true, false)
			}
		}
	}
	// Front & back lid rim metal trim.
	lid.metal.addBox(mmmcVec3{0, baseTopY + bandW*0.36, halfD + bandT*0.55}, w+bandT*1.6, bandW*0.72, bandT)
	lid.metal.addBox(mmmcVec3{0, baseTopY + bandW*0.36, -halfD - bandT*0.55}, w+bandT*1.6, bandW*0.72, bandT)
	// Upper hinged hasp tongue overhanging front lockplate.
	lid.metal.addBox(mmmcVec3{0, baseTopY - 0.015*scale, halfD + bandT*1.45}, lockW*0.52, lockH*0.52, bandT*0.9)

	// Eldritch gilded royal crown crest & inlaid gems along top ridge of lid.
	if opts.Style == "eldritch" {
		crestY := baseTopY + lidArchH*1.12
		lid.metal.addBox(mmmcVec3{0, crestY, 0}, w*0.86, 0.045*scale, 0.045*scale)
		for i := -2; i <= 2; i++ {
			cx := float64(i) * w * 0.18
			lid.metal.addCylinder(mmmcVec3{cx, crestY, 0}, mmmcVec3{cx, crestY + 0.11*scale, 0}, 0.024*scale, 0.004*scale, 6, true, false)
			if i%2 == 0 {
				lid.gem.addGem(mmmcVec3{cx, crestY + 0.04*scale, 0.03 * scale}, 0.035*scale, 0.060*scale, 6)
			}
		}
	}

	// Upper fleshy palate, upper gum ridge & upper fangs pointing downward (-Y).
	lid.flesh.addBox(mmmcVec3{0, baseTopY + lidArchH*0.42, 0}, w-wallT*2.2, 0.045*scale, d-wallT*2.4)
	lid.flesh.addBox(mmmcVec3{0, baseTopY + gumH*0.25, halfD - wallT - gumW*0.35}, w-wallT*1.6, gumH, gumW)
	lid.flesh.addBox(mmmcVec3{-halfW + wallT + gumW*0.35, baseTopY + gumH*0.25, 0}, gumW, gumH, d-wallT*1.8)
	lid.flesh.addBox(mmmcVec3{halfW - wallT - gumW*0.35, baseTopY + gumH*0.25, 0}, gumW, gumH, d-wallT*1.8)
	mmmcAddJawFangs(lid, w, d, baseTopY+0.01*scale, -1.0, opts.Mouth, opts.Style, rng)

	// 5. Glowing Monster Eyes under the Lid Brow / Seam.
	switch opts.Style {
	case "eldritch":
		// 5 glowing arcane eye-orbs studded across the lid brow seam, plus 2 eye-stalks.
		eyeXs := []float64{-0.36, -0.18, 0.0, 0.18, 0.36}
		for i, fx := range eyeXs {
			er := scale * 0.056
			if i == 2 {
				er = scale * 0.076 // Larger central cyclops eye.
			}
			ex := fx * w
			ey := baseTopY + lidArchH*0.26 + math.Abs(fx)*0.04*scale
			ez := halfD + bandT*0.45
			look := mmmcNorm(mmmcVec3{fx * 0.45, -0.08, 1.0})
			mmmcAddEye(lid, mmmcVec3{ex, ey, ez}, look, er, lid.metal)
		}
		// Two fleshy eye-stalks rising from the upper lid corners.
		for _, sx := range []float64{-1, 1} {
			stalkRoot := mmmcVec3{sx * halfW * 0.62, baseTopY + lidArchH*0.72, halfD * 0.35}
			stalkTip := mmmcVec3{sx * halfW * 0.88, baseTopY + lidArchH*1.22, halfD * 0.72}
			mid := mmmcVec3{sx * halfW * 0.80, baseTopY + lidArchH*1.04, halfD * 0.46}
			lid.tentacle.addSweptTube(
				[]mmmcVec3{stalkRoot, mid, stalkTip},
				[]float64{0.036 * scale, 0.026 * scale, 0.022 * scale},
				[]float64{0.036 * scale, 0.026 * scale, 0.022 * scale},
				8, true, true,
			)
			mmmcAddEye(lid, stalkTip, mmmcNorm(mmmcVec3{sx * 0.3, 0.05, 1.0}), 0.055*scale, lid.flesh)
		}
	case "ironbound":
		// Fierce recessed glowing furnace eyes under the heavy steel brow.
		for _, sx := range []float64{-1, 1} {
			ePos := mmmcVec3{sx * halfW * 0.42, baseTopY + lidArchH*0.18, halfD - wallT*0.35}
			look := mmmcNorm(mmmcVec3{sx * 0.18, -0.18, 1.0})
			mmmcAddEye(lid, ePos, look, 0.058*scale, lid.flesh)
		}
	default: // "classic"
		// Iconic yellow predator eyes peeking menacingly under the lid brow.
		for _, sx := range []float64{-1, 1} {
			ePos := mmmcVec3{sx * halfW * 0.36, baseTopY + lidArchH*0.16, halfD - wallT*0.20}
			look := mmmcNorm(mmmcVec3{sx * 0.15, -0.15, 1.0})
			mmmcAddEye(lid, ePos, look, 0.062*scale, lid.flesh)
		}
	}

	// Rotate the entire hinged lid assembly around the back hinge (y = baseTopY, z = -halfD).
	openRad := opts.Mouth * (72.0 * math.Pi / 180.0)
	lid.rotateAroundHinge(baseTopY, -halfD, -openRad)
	rig.appendFrom(lid)

	// 6. Curling Sinuous Crimson Tongue.
	mmmcAddTongue(rig, w, d, baseTopY, opts.Mouth, rng)

	// 7. Eldritch Curling Tentacles bursting from the maw corners & sides.
	if opts.Style == "eldritch" {
		tentScale := 0.38 + 0.62*opts.Mouth
		tentRoots := []struct {
			pos mmmcVec3
			dir mmmcVec3
			len float64
		}{
			{mmmcVec3{-halfW * 0.72, baseTopY - 0.02*scale, halfD * 0.65}, mmmcVec3{-0.75, 0.25, 0.65}, 0.68 * scale * tentScale},
			{mmmcVec3{halfW * 0.72, baseTopY - 0.02*scale, halfD * 0.65}, mmmcVec3{0.75, 0.25, 0.65}, 0.68 * scale * tentScale},
			{mmmcVec3{-halfW * 0.82, baseTopY - 0.04*scale, 0.05 * d}, mmmcVec3{-0.92, 0.35, 0.18}, 0.62 * scale * tentScale},
			{mmmcVec3{halfW * 0.82, baseTopY - 0.04*scale, 0.05 * d}, mmmcVec3{0.92, 0.35, 0.18}, 0.62 * scale * tentScale},
			{mmmcVec3{-halfW * 0.45, baseTopY - 0.03*scale, halfD * 0.80}, mmmcVec3{-0.40, -0.10, 0.90}, 0.56 * scale * tentScale},
			{mmmcVec3{halfW * 0.45, baseTopY - 0.03*scale, halfD * 0.80}, mmmcVec3{0.40, -0.10, 0.90}, 0.56 * scale * tentScale},
		}
		for _, tr := range tentRoots {
			mmmcAddTentacle(rig, tr.pos, tr.dir, tr.len, 0.048*scale, rng)
		}
	}

	// 8. Treasure Hoard & Spilling Gold Coins (classic & eldritch).
	if opts.Style == "classic" || opts.Style == "eldritch" {
		groundY := baseBotY - 0.045*scale*0.9
		mmmcAddGoldHoard(rig, w, d, baseBotY+wallT, baseTopY, groundY, opts.Style, rng)
	}

	// Ground the entire mimic cleanly at y = 0.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mmmcReport{}, errors.New("gen mesh mimicchest: generated empty mesh")
	}
	for _, sub := range rig.all() {
		for i := range sub.positions {
			sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
		}
	}

	mats := mmmcBuildMaterials(opts.Style)
	type mmmcSlot struct {
		name string
		sub  *mmmcSubmesh
	}
	slots := []mmmcSlot{
		{"mimic_wood", rig.wood},
		{"mimic_metal", rig.metal},
		{"mimic_flesh", rig.flesh},
		{"mimic_fang", rig.fang},
		{"mimic_eye", rig.eye},
		{"mimic_pupil", rig.pupil},
		{"mimic_gold", rig.gold},
		{"mimic_tentacle", rig.tentacle},
		{"mimic_gem", rig.gem},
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

	nodeName := "mimic_chest_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mmmcReport{}, fmt.Errorf("gen mesh mimicchest: build scene graph: %w", err)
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

	rep := mmmcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Mouth:     opts.Mouth,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmmcCleanVec3(bMin),
		BoundsMax: mmmcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmmcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmimicchest-*.glb")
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

func mmmcWriteGLB(outPath string, opts mmmcOptions) (mmmcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmmcReport{}, errors.New("gen mesh mimicchest: output path is required")
	}

	built, rep, err := mmmcBuild(opts)
	if err != nil {
		return mmmcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmmcReport{}, fmt.Errorf("gen mesh mimicchest: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmmcReport{}, fmt.Errorf("gen mesh mimicchest: mkdir: %w", err)
	}
	if err := mmmcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmmcReport{}, fmt.Errorf("gen mesh mimicchest: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
