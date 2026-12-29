package meshcom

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
	mcmpDefaultPreset  = "pocket"
	mcmpDefaultScale   = 1.0
	mcmpDefaultHeading = 0.0
	mcmpDefaultOpen    = true
	mcmpDefaultSeed    = int64(1)

	mcmpMinScale = 0.01
	mcmpMaxScale = 100.0
)

var MeshcompassCommand = &clikit.Command{
	Name:    "meshcompass",
	Summary: "Generate procedural nautical, binnacle, lensatic, arcane, sundial, and chart compass prop GLBs",
	Define:  mcmpCompassDefine,
}

type mcmpOptions struct {
	Preset  string
	Scale   float64
	Heading float64
	Open    bool
	Finish  string
	Seed    int64
}

type mcmpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Heading   float64    `json:"heading"`
	Open      bool       `json:"open"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcmpCompassResult struct {
	clikit.Result
	mcmpReport
}

func mcmpCompassDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		heading float64
		open    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcmpDefaultPreset, "compass `style`: pocket, binnacle, lensatic, arcane, sundial, or chart; kiln gen mesh sundial is the full version of sundial")
	fs.Float64Var(&scale, "scale", mcmpDefaultScale, "uniform `scale` multiplier (0.01..100)")
	fs.Float64Var(&heading, "heading", mcmpDefaultHeading, "magnetic needle bearing `degrees` (0..360)")
	clikit.OpenSwitchVar(fs, &open, "open", mcmpDefaultOpen, "open `fraction`, 0 or 1: open hinged lid, hood shutter, gnomon, or astrolabe rings")
	fs.StringVar(&finish, "finish", "", "surface `finish`: brass, aged, olive, silver, or arcane (default: style finish)")
	fs.Int64Var(&seed, "seed", mcmpDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh compass takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh compass needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pocket", "binnacle", "lensatic", "arcane", "sundial", "chart":
		default:
			return clikit.Usagef("-style must be pocket, binnacle, lensatic, arcane, sundial, or chart, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mcmpMinScale || scale > mcmpMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.0f], got %v", mcmpMinScale, mcmpMaxScale, scale)
		}
		if math.IsNaN(heading) || math.IsInf(heading, 0) || heading < 0 || heading > 360 {
			return clikit.Usagef("-heading must be finite and in [0, 360], got %v", heading)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "brass", "aged", "olive", "silver", "arcane":
			default:
				return clikit.Usagef("-finish must be brass, aged, olive, silver, or arcane, got %q", finish)
			}
		}

		opts := mcmpOptions{
			Preset:  preset,
			Scale:   scale,
			Heading: heading,
			Open:    open,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mcmpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmpCompassResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcompass"},
			mcmpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, heading=%.1f, open=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Heading, rep.Open, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcmpResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "lensatic":
		return "olive"
	case "arcane":
		return "arcane"
	default:
		return "brass"
	}
}

type mcmpRNG struct {
	state uint64
}

func mcmpNewRNG(seed int64) *mcmpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcmpRNG{state: s}
}

func (r *mcmpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mcmpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mcmpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mcmpVec3 struct {
	x, y, z float64
}

func mcmpAdd(a, b mcmpVec3) mcmpVec3           { return mcmpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcmpSub(a, b mcmpVec3) mcmpVec3           { return mcmpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcmpScale(a mcmpVec3, s float64) mcmpVec3 { return mcmpVec3{a.x * s, a.y * s, a.z * s} }
func mcmpDot(a, b mcmpVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcmpCross(a, b mcmpVec3) mcmpVec3 {
	return mcmpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcmpLen(v mcmpVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mcmpNorm(v mcmpVec3) mcmpVec3 {
	l := mcmpLen(v)
	if l < 1e-12 {
		return mcmpVec3{0, 1, 0}
	}
	return mcmpVec3{v.x / l, v.y / l, v.z / l}
}

func mcmpRotX(v mcmpVec3, rad float64) mcmpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mcmpRotY(v mcmpVec3, rad float64) mcmpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mcmpRotZ(v mcmpVec3, rad float64) mcmpVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmpVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mcmpOrthoBasis(axis mcmpVec3) (mcmpVec3, mcmpVec3, mcmpVec3) {
	n := mcmpNorm(axis)
	ref := mcmpVec3{0, 1, 0}
	if math.Abs(mcmpDot(n, ref)) > 0.92 {
		ref = mcmpVec3{1, 0, 0}
	}
	u := mcmpNorm(mcmpCross(ref, n))
	v := mcmpNorm(mcmpCross(n, u))
	return u, v, n
}

type mcmpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcmpSubmesh) addVertex(p, n mcmpVec3, u, v float64) uint32 {
	nn := mcmpNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcmpSubmesh) addTri(a, b, c mcmpVec3) {
	ab := mcmpSub(b, a)
	ac := mcmpSub(c, a)
	n := mcmpCross(ab, ac)
	if mcmpLen(n) < 1e-12 {
		return
	}
	n = mcmpNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mcmpSubmesh) addQuad(a, b, c, d mcmpVec3) {
	n := mcmpCross(mcmpSub(b, a), mcmpSub(c, a))
	if mcmpLen(n) < 1e-12 {
		n = mcmpCross(mcmpSub(c, a), mcmpSub(d, a))
		if mcmpLen(n) < 1e-12 {
			return
		}
	}
	n = mcmpNorm(n)
	i0 := s.addVertex(a, n, 0, 0)
	i1 := s.addVertex(b, n, 1, 0)
	i2 := s.addVertex(c, n, 1, 1)
	i3 := s.addVertex(d, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mcmpSubmesh) addOrientedBox(center, ux, uy, uz mcmpVec3, hx, hy, hz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	vx := mcmpScale(mcmpNorm(ux), hx)
	vy := mcmpScale(mcmpNorm(uy), hy)
	vz := mcmpScale(mcmpNorm(uz), hz)
	p := func(sx, sy, sz float64) mcmpVec3 {
		return mcmpAdd(center, mcmpAdd(mcmpAdd(mcmpScale(vx, sx), mcmpScale(vy, sy)), mcmpScale(vz, sz)))
	}
	// +Y, -Y, +X, -X, +Z, -Z faces with outward CCW winding.
	s.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
	s.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	s.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	s.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	s.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
}

func (s *mcmpSubmesh) addBox(center mcmpVec3, sx, sy, sz float64) {
	s.addOrientedBox(center, mcmpVec3{1, 0, 0}, mcmpVec3{0, 1, 0}, mcmpVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

func (s *mcmpSubmesh) addCylinder(p0, p1 mcmpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcmpSub(p1, p0)
	h := mcmpLen(axis)
	if h < 1e-9 || segs < 3 {
		return
	}
	u, v, n := mcmpOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mcmpAdd(mcmpScale(u, ca), mcmpScale(v, sa))
		sideNorm := mcmpNorm(mcmpAdd(radDir, mcmpScale(n, slope)))
		q0 := mcmpAdd(p0, mcmpScale(radDir, r0))
		q1 := mcmpAdd(p1, mcmpScale(radDir, r1))
		ring0[i] = s.addVertex(q0, sideNorm, t, 0)
		ring1[i] = s.addVertex(q1, sideNorm, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1])
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		cn := mcmpScale(n, -1)
		cIdx := s.addVertex(p0, cn, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mcmpAdd(mcmpScale(u, ca), mcmpScale(v, sa))
			cRing[i] = s.addVertex(mcmpAdd(p0, mcmpScale(radDir, r0)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mcmpAdd(mcmpScale(u, ca), mcmpScale(v, sa))
			cRing[i] = s.addVertex(mcmpAdd(p1, mcmpScale(radDir, r1)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cRing[i], cRing[i+1])
		}
	}
}

func (s *mcmpSubmesh) addHollowCylinder(p0, p1 mcmpVec3, rIn, rOut float64, segs int) {
	axis := mcmpSub(p1, p0)
	if mcmpLen(axis) < 1e-9 || segs < 3 || rOut <= rIn+1e-9 {
		return
	}
	u, v, n := mcmpOrthoBasis(axis)
	out0 := make([]uint32, segs+1)
	out1 := make([]uint32, segs+1)
	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	topIn := make([]uint32, segs+1)
	topOut := make([]uint32, segs+1)
	botIn := make([]uint32, segs+1)
	botOut := make([]uint32, segs+1)
	negN := mcmpScale(n, -1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mcmpAdd(mcmpScale(u, ca), mcmpScale(v, sa))
		negRad := mcmpScale(radDir, -1)

		po0 := mcmpAdd(p0, mcmpScale(radDir, rOut))
		po1 := mcmpAdd(p1, mcmpScale(radDir, rOut))
		pi0 := mcmpAdd(p0, mcmpScale(radDir, rIn))
		pi1 := mcmpAdd(p1, mcmpScale(radDir, rIn))

		out0[i] = s.addVertex(po0, radDir, t, 0)
		out1[i] = s.addVertex(po1, radDir, t, 1)
		in0[i] = s.addVertex(pi0, negRad, t, 0)
		in1[i] = s.addVertex(pi1, negRad, t, 1)

		topIn[i] = s.addVertex(pi1, n, t, 0)
		topOut[i] = s.addVertex(po1, n, t, 1)
		botIn[i] = s.addVertex(pi0, negN, t, 0)
		botOut[i] = s.addVertex(po0, negN, t, 1)
	}
	for i := 0; i < segs; i++ {
		// Outer wall
		s.indices = append(s.indices, out0[i], out0[i+1], out1[i+1], out0[i], out1[i+1], out1[i])
		// Inner wall (reversed winding)
		s.indices = append(s.indices, in0[i], in1[i+1], in0[i+1], in0[i], in1[i], in1[i+1])
		// Top annulus
		s.indices = append(s.indices, topIn[i], topOut[i], topOut[i+1], topIn[i], topOut[i+1], topIn[i+1])
		// Bottom annulus
		s.indices = append(s.indices, botIn[i], botOut[i+1], botOut[i], botIn[i], botIn[i+1], botOut[i+1])
	}
}

func (s *mcmpSubmesh) addTorus(center, axis mcmpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, n := mcmpOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mcmpAdd(mcmpScale(u, cp), mcmpScale(v, sp))
		ringCenter := mcmpAdd(center, mcmpScale(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			norm := mcmpAdd(mcmpScale(radDir, ct), mcmpScale(n, st))
			pos := mcmpAdd(ringCenter, mcmpScale(norm, minorR))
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

func (s *mcmpSubmesh) addSphere(center mcmpVec3, rx, ry, rz float64, segs, rings int) {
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
			pos := mcmpVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
			norm := mcmpNorm(mcmpVec3{nx / rx, ny / ry, nz / rz})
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

func (s *mcmpSubmesh) addDome(center mcmpVec3, radius, height float64, segs, rings int) {
	if radius <= 1e-9 || height <= 1e-9 || segs < 6 || rings < 2 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		tv := float64(r) / float64(rings)
		phi := tv * (math.Pi * 0.5)
		cphi, sphi := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			lon := tu * 2 * math.Pi
			clon, slon := math.Cos(lon), math.Sin(lon)
			px := center.x + radius*cphi*clon
			py := center.y + height*sphi
			pz := center.z + radius*cphi*slon
			norm := mcmpNorm(mcmpVec3{cphi * clon / radius, sphi / height, cphi * slon / radius})
			row[i] = s.addVertex(mcmpVec3{px, py, pz}, norm, tu, tv)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			a := grid[r][i]
			b := grid[r][i+1]
			c := grid[r+1][i+1]
			d := grid[r+1][i]
			s.indices = append(s.indices, a, c, b)
			if r < rings-1 {
				s.indices = append(s.indices, a, d, c)
			}
		}
	}
}

// addTransform applies a rigid/linear transform to all vertices in submesh (used for hinged lids & grounding).
func (s *mcmpSubmesh) transform(fn func(p, n mcmpVec3) (mcmpVec3, mcmpVec3)) {
	for i := range s.positions {
		p := mcmpVec3{float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)}
		n := mcmpVec3{float64(s.normals[i].X), float64(s.normals[i].Y), float64(s.normals[i].Z)}
		np, nn := fn(p, n)
		nn = mcmpNorm(nn)
		s.positions[i] = math3d.Vec3{X: float32(np.x), Y: float32(np.y), Z: float32(np.z)}
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

func (s *mcmpSubmesh) appendFrom(other *mcmpSubmesh) {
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

type mcmpRig struct {
	housing     *mcmpSubmesh
	accent      *mcmpSubmesh
	dial        *mcmpSubmesh
	needleNorth *mcmpSubmesh
	needleSouth *mcmpSubmesh
	glass       *mcmpSubmesh
	wood        *mcmpSubmesh
	parchment   *mcmpSubmesh
	glow        *mcmpSubmesh
}

func mcmpNewRig() *mcmpRig {
	return &mcmpRig{
		housing:     &mcmpSubmesh{},
		accent:      &mcmpSubmesh{},
		dial:        &mcmpSubmesh{},
		needleNorth: &mcmpSubmesh{},
		needleSouth: &mcmpSubmesh{},
		glass:       &mcmpSubmesh{},
		wood:        &mcmpSubmesh{},
		parchment:   &mcmpSubmesh{},
		glow:        &mcmpSubmesh{},
	}
}

func (r *mcmpRig) all() []*mcmpSubmesh {
	return []*mcmpSubmesh{
		r.housing, r.accent, r.dial, r.needleNorth, r.needleSouth,
		r.glass, r.wood, r.parchment, r.glow,
	}
}

// mcmpAddCompassInterior builds the dial plate, 8-point sculpted rose star, degree ticks,
// central pivot pin, heading-rotated magnetic needle, and domed crystal glass lens.
func mcmpAddCompassInterior(rig *mcmpRig, center mcmpVec3, dialR, wellH, headingDeg float64, segs int, glowNeedle bool) {
	// Ivory dial disk.
	dialTopY := center.y + wellH*0.22
	rig.dial.addCylinder(
		mcmpVec3{center.x, center.y, center.z},
		mcmpVec3{center.x, dialTopY, center.z},
		dialR, dialR, segs, false, true,
	)

	// Degree tick ring (16 radial markers: 4 cardinal, 4 intercardinal, 8 minor).
	tickY := dialTopY + wellH*0.04
	for i := 0; i < 16; i++ {
		ang := float64(i) * (2 * math.Pi / 16.0)
		isCard := i%4 == 0
		isInter := i%2 == 0 && !isCard
		tLen := dialR * 0.11
		tWid := dialR * 0.022
		if isCard {
			tLen = dialR * 0.22
			tWid = dialR * 0.036
		} else if isInter {
			tLen = dialR * 0.16
			tWid = dialR * 0.028
		}
		dir := mcmpVec3{math.Sin(ang), 0, -math.Cos(ang)}
		perp := mcmpVec3{math.Cos(ang), 0, math.Sin(ang)}
		midR := dialR*0.92 - tLen*0.5
		tc := mcmpAdd(mcmpVec3{center.x, tickY, center.z}, mcmpScale(dir, midR))
		target := rig.needleSouth
		if i == 0 {
			// North cardinal marker in crimson/glow accent.
			target = rig.needleNorth
		}
		target.addOrientedBox(tc, perp, mcmpVec3{0, 1, 0}, dir, tWid*0.5, wellH*0.035, tLen*0.5)
	}

	// Sculpted 8-point compass rose star in the center of the dial.
	starBaseY := dialTopY + wellH*0.02
	starPeakY := dialTopY + wellH*0.09
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		rTip := dialR * 0.56
		if i%2 == 1 {
			rTip = dialR * 0.38
		}
		rSide := dialR * 0.12
		tip := mcmpVec3{center.x + math.Sin(ang)*rTip, starBaseY, center.z - math.Cos(ang)*rTip}
		leftAng := ang - math.Pi/8.0
		rightAng := ang + math.Pi/8.0
		leftPt := mcmpVec3{center.x + math.Sin(leftAng)*rSide, starBaseY, center.z - math.Cos(leftAng)*rSide}
		rightPt := mcmpVec3{center.x + math.Sin(rightAng)*rSide, starBaseY, center.z - math.Cos(rightAng)*rSide}
		apex := mcmpVec3{center.x, starPeakY, center.z}
		// Alternating dark steel and housing metal facets for crisp visual readability.
		rig.needleSouth.addTri(apex, leftPt, tip)
		rig.housing.addTri(apex, tip, rightPt)
	}

	// Central pivot post & jewel cap.
	needleY := dialTopY + wellH*0.32
	rig.housing.addCylinder(
		mcmpVec3{center.x, dialTopY, center.z},
		mcmpVec3{center.x, needleY + wellH*0.18, center.z},
		dialR*0.055, dialR*0.035, 12, false, true,
	)

	// Magnetic needle rotated clockwise by headingDeg around Y (0 deg = -Z north).
	headRad := -headingDeg * math.Pi / 180.0
	nLen := dialR * 0.78
	nWid := dialR * 0.115
	nThick := wellH * 0.11

	northMat := rig.needleNorth
	if glowNeedle {
		northMat = rig.glow
	}
	mcmpAddNeedleHalf(northMat, center, needleY, headRad, nLen, nWid, nThick, true)
	mcmpAddNeedleHalf(rig.needleSouth, center, needleY, headRad, nLen, nWid, nThick, false)

	// Center pivot cap nut over needle hub.
	rig.accent.addSphere(mcmpVec3{center.x, needleY + nThick*0.8, center.z}, dialR*0.065, nThick*0.75, dialR*0.065, 12, 6)

	// Domed crystal glass lens sitting above the needle.
	glassY := center.y + wellH*0.86
	rig.glass.addDome(mcmpVec3{center.x, glassY, center.z}, dialR*0.99, wellH*0.32, segs, 6)
}

func mcmpAddNeedleHalf(dst *mcmpSubmesh, center mcmpVec3, y, rotY, length, width, thick float64, north bool) {
	sign := -1.0
	if !north {
		sign = 1.0
	}
	xform := func(lx, ly, lz float64) mcmpVec3 {
		v := mcmpRotY(mcmpVec3{lx, ly, lz}, rotY)
		return mcmpVec3{center.x + v.x, y + v.y, center.z + v.z}
	}
	tip := xform(0, 0, sign*length)
	left := xform(-width, 0, 0)
	right := xform(width, 0, 0)
	top := xform(0, thick, 0)
	bot := xform(0, -thick*0.45, 0)

	if north {
		dst.addTri(top, left, tip)
		dst.addTri(top, tip, right)
		dst.addTri(bot, tip, left)
		dst.addTri(bot, right, tip)
	} else {
		dst.addTri(top, tip, left)
		dst.addTri(top, right, tip)
		dst.addTri(bot, left, tip)
		dst.addTri(bot, tip, right)
	}
}

// mcmpBuildPocket builds a hinged antique brass pocket compass with optional open cover lid,
// hinge knuckle, clasp, pendant stem, and suspension bow ring.
func mcmpBuildPocket(rig *mcmpRig, center mcmpVec3, opts mcmpOptions, rng *mcmpRNG, yawOffset float64) {
	segs := 28
	caseR := 0.042
	caseH := 0.015
	bezelIn := caseR * 0.84

	// Stepped base bowl and outer casing.
	rig.housing.addCylinder(
		mcmpVec3{center.x, center.y, center.z},
		mcmpVec3{center.x, center.y + caseH*0.25, center.z},
		caseR*0.92, caseR, segs, true, false,
	)
	rig.housing.addHollowCylinder(
		mcmpVec3{center.x, center.y + caseH*0.25, center.z},
		mcmpVec3{center.x, center.y + caseH, center.z},
		bezelIn, caseR, segs,
	)
	// Decorative beaded bezel lip.
	rig.accent.addTorus(mcmpVec3{center.x, center.y + caseH, center.z}, mcmpVec3{0, 1, 0}, (caseR+bezelIn)*0.5, (caseR-bezelIn)*0.38, segs, 8)

	// Interior dial, rose star, needle, and crystal lens.
	mcmpAddCompassInterior(rig, mcmpVec3{center.x, center.y + caseH*0.24, center.z}, bezelIn*0.98, caseH*0.78, opts.Heading+yawOffset, segs, opts.Finish == "arcane")

	// Pendant crown stem & suspension bow ring at -Z (12 o'clock).
	stemZ := center.z - caseR - 0.004
	stemY := center.y + caseH*0.56
	rig.housing.addCylinder(
		mcmpVec3{center.x, stemY, center.z - caseR*0.92},
		mcmpVec3{center.x, stemY, stemZ - 0.006},
		0.0055, 0.0042, 12, true, true,
	)
	rig.accent.addSphere(mcmpVec3{center.x, stemY, stemZ - 0.007}, 0.005, 0.005, 0.005, 12, 6)
	bowTilt := rng.rangeF(-0.08, 0.08)
	bowAxis := mcmpRotX(mcmpVec3{0, 1, 0}, bowTilt)
	rig.housing.addTorus(mcmpVec3{center.x, stemY, stemZ - 0.017}, bowAxis, 0.0115, 0.0020, 20, 8)

	// Hinge knuckle at +Z (6 o'clock).
	hingePivot := mcmpVec3{center.x, center.y + caseH, center.z + caseR}
	rig.accent.addCylinder(
		mcmpVec3{hingePivot.x - 0.011, hingePivot.y, hingePivot.z},
		mcmpVec3{hingePivot.x + 0.011, hingePivot.y, hingePivot.z},
		0.0032, 0.0032, 12, true, true,
	)

	// Hinged cover lid (built in closed local space, then rotated around hingePivot.x).
	lidMesh := &mcmpSubmesh{}
	lidAccent := &mcmpSubmesh{}
	lidRimH := 0.0045
	lidMesh.addHollowCylinder(
		mcmpVec3{center.x, center.y + caseH, center.z},
		mcmpVec3{center.x, center.y + caseH + lidRimH, center.z},
		caseR*0.86, caseR*1.01, segs,
	)
	lidMesh.addDome(mcmpVec3{center.x, center.y + caseH + lidRimH, center.z}, caseR*0.99, 0.0065, segs, 6)
	// Engraved center medallion ring on outer lid.
	lidAccent.addTorus(mcmpVec3{center.x, center.y + caseH + lidRimH + 0.0055, center.z}, mcmpVec3{0, 1, 0}, caseR*0.42, 0.0011, 20, 6)
	// Clasp thumb tab at -Z.
	lidAccent.addBox(mcmpVec3{center.x, center.y + caseH + lidRimH*0.5, center.z - caseR*1.02}, 0.009, 0.0035, 0.005)

	if opts.Open {
		openAngle := -(104.0 + rng.rangeF(-3.0, 3.0)) * math.Pi / 180.0
		rotAroundHinge := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, hingePivot)
			rot := mcmpRotX(rel, openAngle)
			return mcmpAdd(hingePivot, rot), mcmpRotX(n, openAngle)
		}
		lidMesh.transform(rotAroundHinge)
		lidAccent.transform(rotAroundHinge)
	}
	rig.housing.appendFrom(lidMesh)
	rig.accent.appendFrom(lidAccent)
}

// mcmpBuildBinnacle builds a tall mahogany-and-brass ship's helm pedestal binnacle with
// hooded brass dome, twin iron Kelvin correcting spheres, and gimbaled compass bowl.
func mcmpBuildBinnacle(rig *mcmpRig, opts mcmpOptions, rng *mcmpRNG) {
	segs := 28

	// Flared octagonal/circular mahogany plinth base.
	rig.wood.addCylinder(mcmpVec3{0, 0, 0}, mcmpVec3{0, 0.07, 0}, 0.24, 0.22, 8, true, true)
	rig.housing.addCylinder(mcmpVec3{0, 0.07, 0}, mcmpVec3{0, 0.10, 0}, 0.215, 0.19, segs, false, true)

	// Tapered mahogany pedestal column with brass collars.
	rig.wood.addCylinder(mcmpVec3{0, 0.10, 0}, mcmpVec3{0, 0.78, 0}, 0.155, 0.125, segs, false, true)
	rig.housing.addTorus(mcmpVec3{0, 0.14, 0}, mcmpVec3{0, 1, 0}, 0.158, 0.012, segs, 8)
	rig.housing.addTorus(mcmpVec3{0, 0.74, 0}, mcmpVec3{0, 1, 0}, 0.132, 0.012, segs, 8)

	// Four vertical mahogany corner pilasters / flutes.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px, pz := math.Cos(ang)*0.142, math.Sin(ang)*0.142
		rig.wood.addCylinder(mcmpVec3{px, 0.10, pz}, mcmpVec3{px * 0.85, 0.76, pz * 0.85}, 0.022, 0.018, 10, true, true)
	}

	// Upper brass binnacle deck & compass bowl gallery.
	deckY := 0.78
	rig.wood.addCylinder(mcmpVec3{0, deckY, 0}, mcmpVec3{0, deckY + 0.06, 0}, 0.16, 0.19, segs, true, true)
	bowlY := deckY + 0.06
	rig.housing.addHollowCylinder(mcmpVec3{0, bowlY, 0}, mcmpVec3{0, bowlY + 0.09, 0}, 0.135, 0.175, segs)

	// Gimbal ring + internal compass rose, needle, and glass lens.
	rig.accent.addTorus(mcmpVec3{0, bowlY + 0.06, 0}, mcmpVec3{0, 1, 0}, 0.145, 0.008, segs, 8)
	mcmpAddCompassInterior(rig, mcmpVec3{0, bowlY + 0.02, 0}, 0.132, 0.075, opts.Heading, segs, opts.Finish == "arcane")

	// Twin iron Kelvin correcting spheres mounted on port (-X) and starboard (+X) brass arms.
	armY := deckY + 0.04
	for _, side := range []float64{-1, 1} {
		rig.housing.addCylinder(
			mcmpVec3{side * 0.15, armY, 0},
			mcmpVec3{side * 0.34, armY + 0.04, 0},
			0.024, 0.018, 12, true, true,
		)
		rig.housing.addCylinder(
			mcmpVec3{side * 0.34, armY + 0.02, 0},
			mcmpVec3{side * 0.34, armY + 0.09, 0},
			0.022, 0.026, 12, true, true,
		)
		// Port sphere in crimson/red (needleNorth material), starboard in dark iron (accent material).
		sphereMat := rig.accent
		if side < 0 {
			sphereMat = rig.needleNorth
		}
		sphereMat.addSphere(mcmpVec3{side * 0.34, armY + 0.17, 0}, 0.088, 0.088, 0.088, 20, 12)
	}

	// Hooded brass binnacle dome with side lamp chimney & top ventilator cap.
	hoodBaseY := bowlY + 0.09
	hoodMesh := &mcmpSubmesh{}
	hoodAccent := &mcmpSubmesh{}
	// Rear/side cylindrical collar + hemispherical brass hood.
	hoodMesh.addHollowCylinder(mcmpVec3{0, hoodBaseY, 0}, mcmpVec3{0, hoodBaseY + 0.08, 0}, 0.158, 0.172, segs)
	hoodMesh.addDome(mcmpVec3{0, hoodBaseY + 0.08, 0}, 0.172, 0.17, segs, 10)
	// Ventilator finial chimney on top of hood.
	hoodAccent.addCylinder(mcmpVec3{0, hoodBaseY + 0.24, 0}, mcmpVec3{0, hoodBaseY + 0.29, 0}, 0.032, 0.026, 14, false, true)
	hoodAccent.addDome(mcmpVec3{0, hoodBaseY + 0.29, 0}, 0.040, 0.022, 14, 5)
	// Side oil-lamp lantern box on +X/-X of hood.
	hoodAccent.addCylinder(mcmpVec3{0.165, hoodBaseY + 0.04, 0}, mcmpVec3{0.21, hoodBaseY + 0.04, 0}, 0.032, 0.028, 12, true, true)

	// When open, tilt the brass hood backward around rear hinge so the compass bowl is clearly visible.
	if opts.Open {
		hinge := mcmpVec3{0, hoodBaseY, -0.172}
		tilt := (52.0 + rng.rangeF(-2.0, 2.0)) * math.Pi / 180.0
		xf := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, hinge)
			return mcmpAdd(hinge, mcmpRotX(rel, tilt)), mcmpRotX(n, tilt)
		}
		hoodMesh.transform(xf)
		hoodAccent.transform(xf)
	}
	rig.housing.appendFrom(hoodMesh)
	rig.accent.appendFrom(hoodAccent)
}

// mcmpBuildLensatic builds a military folding lensatic field compass with thumb loop,
// knurled luminous bezel, hinged sighting wire lid, and rear magnifying lens arm.
func mcmpBuildLensatic(rig *mcmpRig, opts mcmpOptions, rng *mcmpRNG) {
	segs := 28
	baseW := 0.062
	baseL := 0.076
	baseH := 0.018

	// Rugged rectangular military housing body.
	rig.housing.addBox(mcmpVec3{0, baseH * 0.5, 0}, baseW, baseH, baseL)
	// Side protective bumper rails.
	for _, sx := range []float64{-1, 1} {
		rig.accent.addBox(mcmpVec3{sx * (baseW*0.5 + 0.002), baseH * 0.52, 0}, 0.004, baseH*0.8, baseL*0.86)
	}

	// Knurled rotating luminous bezel ring on top of base.
	bezelR := 0.0265
	bezelY := baseH
	rig.accent.addHollowCylinder(mcmpVec3{0, bezelY, 0}, mcmpVec3{0, bezelY + 0.0055, 0}, bezelR*0.84, bezelR, segs)
	// Luminous index pip on bezel.
	rig.glow.addBox(mcmpVec3{0, bezelY + 0.0062, -bezelR * 0.92}, 0.0045, 0.0018, 0.006)
	// Knurling ribs around bezel perimeter.
	for i := 0; i < 24; i++ {
		ang := float64(i) * (2 * math.Pi / 24.0)
		kx, kz := math.Cos(ang)*bezelR, math.Sin(ang)*bezelR
		rig.accent.addCylinder(mcmpVec3{kx, bezelY, kz}, mcmpVec3{kx, bezelY + 0.0052, kz}, 0.0012, 0.0012, 6, true, true)
	}

	// Interior dial, needle, and glass crystal.
	mcmpAddCompassInterior(rig, mcmpVec3{0, bezelY - 0.003, 0}, bezelR*0.83, 0.0085, opts.Heading, segs, true)

	// Rear thumb loop ring extending from +Z.
	loopCenter := mcmpVec3{0, baseH * 0.36, baseL*0.5 + 0.017}
	rig.accent.addTorus(loopCenter, mcmpVec3{0, 1, 0}, 0.016, 0.0026, 20, 8)
	// Hinge pin for thumb loop.
	rig.housing.addCylinder(mcmpVec3{-0.015, baseH * 0.4, baseL * 0.5}, mcmpVec3{0.015, baseH * 0.4, baseL * 0.5}, 0.003, 0.003, 10, true, true)

	// Hinged rear magnifying lens bracket at +Z.
	lensPivot := mcmpVec3{0, baseH + 0.002, baseL * 0.44}
	lensArm := &mcmpSubmesh{}
	lensGlass := &mcmpSubmesh{}
	lensArm.addBox(mcmpVec3{0, lensPivot.y + 0.003, lensPivot.z - 0.014}, 0.014, 0.004, 0.028)
	lensArm.addHollowCylinder(mcmpVec3{0, lensPivot.y + 0.001, lensPivot.z - 0.025}, mcmpVec3{0, lensPivot.y + 0.006, lensPivot.z - 0.025}, 0.006, 0.0085, 16)
	lensGlass.addCylinder(mcmpVec3{0, lensPivot.y + 0.0025, lensPivot.z - 0.025}, mcmpVec3{0, lensPivot.y + 0.0045, lensPivot.z - 0.025}, 0.006, 0.006, 16, true, true)
	if opts.Open {
		lensAng := (52.0 + rng.rangeF(-2.0, 2.0)) * math.Pi / 180.0
		xf := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, lensPivot)
			return mcmpAdd(lensPivot, mcmpRotX(rel, lensAng)), mcmpRotX(n, lensAng)
		}
		lensArm.transform(xf)
		lensGlass.transform(xf)
	}
	rig.accent.appendFrom(lensArm)
	rig.glass.appendFrom(lensGlass)

	// Hinged front sighting cover lid at -Z with sighting slot and vertical hairline wire.
	lidPivot := mcmpVec3{0, baseH + 0.004, -baseL * 0.48}
	lidBody := &mcmpSubmesh{}
	lidWire := &mcmpSubmesh{}
	lidY := lidPivot.y + 0.003
	// Frame sides around central sighting window.
	lidBody.addBox(mcmpVec3{-baseW * 0.34, lidY, 0}, baseW*0.30, 0.005, baseL*0.96)
	lidBody.addBox(mcmpVec3{baseW * 0.34, lidY, 0}, baseW*0.30, 0.005, baseL*0.96)
	lidBody.addBox(mcmpVec3{0, lidY, -baseL * 0.38}, baseW*0.42, 0.005, baseL*0.20)
	lidBody.addBox(mcmpVec3{0, lidY, baseL * 0.36}, baseW*0.42, 0.005, baseL*0.24)
	// Sighting wire spanning the central slot.
	lidWire.addCylinder(mcmpVec3{0, lidY, -baseL * 0.28}, mcmpVec3{0, lidY, baseL * 0.24}, 0.0008, 0.0008, 6, true, true)
	// Luminous sighting dots above/below slot.
	lidGlow := &mcmpSubmesh{}
	lidGlow.addBox(mcmpVec3{0, lidY + 0.003, -baseL * 0.34}, 0.003, 0.0014, 0.003)
	lidGlow.addBox(mcmpVec3{0, lidY + 0.003, baseL * 0.30}, 0.003, 0.0014, 0.003)

	if opts.Open {
		lidAng := (90.0 + rng.rangeF(-2.5, 2.5)) * math.Pi / 180.0
		xf := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, lidPivot)
			return mcmpAdd(lidPivot, mcmpRotX(rel, lidAng)), mcmpRotX(n, lidAng)
		}
		lidBody.transform(xf)
		lidWire.transform(xf)
		lidGlow.transform(xf)
	}
	rig.housing.appendFrom(lidBody)
	rig.accent.appendFrom(lidWire)
	rig.glow.appendFrom(lidGlow)
}

// mcmpBuildArcane builds an ornate gilded fantasy wayfinder compass with stepped octagonal base,
// concentric tilted astrolabe gimbal rings, glowing rune inlays, and glowing rune needle.
func mcmpBuildArcane(rig *mcmpRig, opts mcmpOptions, rng *mcmpRNG) {
	segs := 32
	baseR := 0.082
	baseH := 0.020

	// Stepped octagonal ornate gilded base.
	rig.housing.addCylinder(mcmpVec3{0, 0, 0}, mcmpVec3{0, baseH * 0.45, 0}, baseR*1.04, baseR*0.96, 8, true, true)
	rig.accent.addHollowCylinder(mcmpVec3{0, baseH * 0.45, 0}, mcmpVec3{0, baseH, 0}, baseR*0.76, baseR*0.92, segs)

	// Glowing arcane rune inlay ring around outer bevel.
	rig.glow.addTorus(mcmpVec3{0, baseH * 0.96, 0}, mcmpVec3{0, 1, 0}, baseR*0.84, 0.0022, segs, 8)

	// Eight cardinal/intercardinal ornamental claws & rune nodes.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi / 4.0)
		cx, cz := math.Cos(ang)*baseR*0.94, math.Sin(ang)*baseR*0.94
		rig.housing.addSphere(mcmpVec3{cx, baseH * 0.85, cz}, 0.0085, 0.011, 0.0085, 10, 6)
		if i%2 == 0 {
			rig.glow.addSphere(mcmpVec3{cx * 1.03, baseH * 1.05, cz * 1.03}, 0.0042, 0.0042, 0.0042, 8, 6)
		}
	}

	// Recessed arcane dial, compass rose, glowing needle, and crystal dome.
	mcmpAddCompassInterior(rig, mcmpVec3{0, baseH * 0.42, 0}, baseR*0.75, baseH*0.72, opts.Heading, segs, true)

	// Concentric rotating astrolabe gimbal rings.
	ringCenter := mcmpVec3{0, baseH + 0.012, 0}
	if opts.Open {
		ringCenter.y = baseH + 0.058
	}
	ringConfigs := []struct {
		r      float64
		tube   float64
		tiltX  float64
		tiltZ  float64
		isGlow bool
	}{
		{baseR * 0.88, 0.0038, 0.42, 0.18, false},
		{baseR * 0.72, 0.0032, -0.58, 0.46, true},
		{baseR * 0.54, 0.0028, 0.74, -0.52, false},
	}
	for _, rc := range ringConfigs {
		axis := mcmpVec3{0, 1, 0}
		if opts.Open {
			tx := rc.tiltX + rng.rangeF(-0.08, 0.08)
			tz := rc.tiltZ + rng.rangeF(-0.08, 0.08)
			axis = mcmpRotZ(mcmpRotX(axis, tx), tz)
		}
		target := rig.housing
		if rc.isGlow {
			target = rig.glow
		}
		target.addTorus(ringCenter, axis, rc.r, rc.tube, segs, 8)
	}

	// Floating arcane crystal focus above center when open.
	if opts.Open {
		apexY := ringCenter.y + 0.014
		rig.glow.addSphere(mcmpVec3{0, apexY, 0}, 0.009, 0.016, 0.009, 8, 6)
	}
}

// mcmpBuildSundial builds an engraved brass pocket sundial-compass with three leveling feet,
// stepped hour chapter ring, recessed compass rose well, and hinged folding triangular gnomon.
func mcmpBuildSundial(rig *mcmpRig, opts mcmpOptions, rng *mcmpRNG) {
	segs := 32
	caseR := 0.048
	footH := 0.005
	plateH := 0.013

	// Three knurled brass leveling feet.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		fx, fz := math.Cos(ang)*caseR*0.78, math.Sin(ang)*caseR*0.78
		rig.accent.addCylinder(mcmpVec3{fx, 0, fz}, mcmpVec3{fx, footH, fz}, 0.0045, 0.0055, 10, true, true)
	}

	// Main circular sundial plate & outer chapter ring.
	plateY := footH
	rig.housing.addCylinder(mcmpVec3{0, plateY, 0}, mcmpVec3{0, plateY + plateH*0.55, 0}, caseR, caseR*1.02, segs, true, true)
	rig.housing.addHollowCylinder(mcmpVec3{0, plateY + plateH*0.55, 0}, mcmpVec3{0, plateY + plateH, 0}, caseR*0.64, caseR, segs)

	// 12 engraved hour radial markers around outer chapter ring.
	hourY := plateY + plateH + 0.0008
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2 * math.Pi / 12.0)
		dir := mcmpVec3{math.Sin(ang), 0, -math.Cos(ang)}
		perp := mcmpVec3{math.Cos(ang), 0, math.Sin(ang)}
		hc := mcmpAdd(mcmpVec3{0, hourY, 0}, mcmpScale(dir, caseR*0.82))
		rig.accent.addOrientedBox(hc, perp, mcmpVec3{0, 1, 0}, dir, 0.0014, 0.0009, 0.0065)
	}

	// Recessed inner compass well, dial, needle, and glass lens.
	mcmpAddCompassInterior(rig, mcmpVec3{0, plateY + plateH*0.50, 0}, caseR*0.63, plateH*0.62, opts.Heading, segs, opts.Finish == "arcane")

	// Hinged triangular gnomon & latitude arc at +Z/-Z axis.
	gnomonPivot := mcmpVec3{0, plateY + plateH, caseR * 0.68}
	gnomonMesh := &mcmpSubmesh{}
	gnomonAccent := &mcmpSubmesh{}

	// Hinge barrel on south edge of chapter ring.
	rig.accent.addCylinder(
		mcmpVec3{-0.008, gnomonPivot.y, gnomonPivot.z},
		mcmpVec3{0.008, gnomonPivot.y, gnomonPivot.z},
		0.0024, 0.0024, 10, true, true,
	)

	// Build triangular gnomon flat in XZ, then raise to latitude angle when open.
	gThick := 0.0022
	gLen := caseR * 1.25
	gH := caseR * 0.78
	// Gnomon base bar + angled hypotenuse strut + vertical support strut (in YZ plane when upright).
	// Built upright first relative to gnomonPivot, then folded flat if !opts.Open.
	pA := mcmpVec3{0, gnomonPivot.y, gnomonPivot.z}
	pB := mcmpVec3{0, gnomonPivot.y, gnomonPivot.z - gLen}
	pC := mcmpVec3{0, gnomonPivot.y + gH, gnomonPivot.z - gLen*0.85}

	// Thickened triangular gnomon blade (two faces + rim bars).
	gnomonMesh.addCylinder(pA, pC, gThick, gThick*0.85, 8, true, true)
	gnomonMesh.addCylinder(pB, pC, gThick*0.85, gThick*0.85, 8, true, true)
	gnomonMesh.addCylinder(pA, pB, gThick*0.75, gThick*0.75, 8, true, true)
	// Inner pierced web triangles (left and right faces).
	offL := mcmpVec3{-gThick * 0.45, 0, 0}
	offR := mcmpVec3{gThick * 0.45, 0, 0}
	gnomonAccent.addTri(mcmpAdd(pA, offL), mcmpAdd(pC, offL), mcmpAdd(pB, offL))
	gnomonAccent.addTri(mcmpAdd(pA, offR), mcmpAdd(pB, offR), mcmpAdd(pC, offR))

	if !opts.Open {
		// Fold gnomon flat (+88 deg around Z/X so it lies across the dial).
		foldAng := -86.0 * math.Pi / 180.0
		xf := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, gnomonPivot)
			return mcmpAdd(gnomonPivot, mcmpRotZ(rel, foldAng)), mcmpRotZ(n, foldAng)
		}
		gnomonMesh.transform(xf)
		gnomonAccent.transform(xf)
	} else {
		// Subtle latitude calibration angle jitter.
		latJitter := rng.rangeF(-0.04, 0.04)
		xf := func(p, n mcmpVec3) (mcmpVec3, mcmpVec3) {
			rel := mcmpSub(p, gnomonPivot)
			return mcmpAdd(gnomonPivot, mcmpRotX(rel, latJitter)), mcmpRotX(n, latJitter)
		}
		gnomonMesh.transform(xf)
		gnomonAccent.transform(xf)
	}
	rig.housing.appendFrom(gnomonMesh)
	rig.accent.appendFrom(gnomonAccent)
}

// mcmpBuildChart builds a brass pocket compass resting on an unrolled parchment nautical chart
// with rolled scroll ends and a pair of brass nautical dividers alongside it.
func mcmpBuildChart(rig *mcmpRig, opts mcmpOptions, rng *mcmpRNG) {
	sheetW := 0.36
	sheetD := 0.26
	sheetThick := 0.0028
	scrollR := 0.016

	// Central flat parchment sheet raised slightly so rolled scrolls rest on y=0.
	sheetY := scrollR * 0.25
	rig.parchment.addBox(mcmpVec3{0, sheetY + sheetThick*0.5, 0}, sheetW, sheetThick, sheetD)

	// Left and right rolled scroll cylinders along -X and +X edges.
	for _, side := range []float64{-1, 1} {
		sx := side * (sheetW*0.5 + scrollR*0.65)
		rig.parchment.addHollowCylinder(
			mcmpVec3{sx, scrollR, -sheetD * 0.51},
			mcmpVec3{sx, scrollR, sheetD * 0.51},
			scrollR*0.62, scrollR, 20,
		)
		// Inner curled paper spiral core.
		rig.parchment.addCylinder(
			mcmpVec3{sx, scrollR, -sheetD * 0.50},
			mcmpVec3{sx, scrollR, sheetD * 0.50},
			scrollR*0.42, scrollR*0.42, 14, true, true,
		)
	}

	// Decorative compass rose & rhumb line ink strips on parchment (subtle raised accents).
	inkY := sheetY + sheetThick + 0.0004
	rig.wood.addBox(mcmpVec3{0, inkY, -sheetD * 0.44}, sheetW*0.92, 0.0005, 0.003)
	rig.wood.addBox(mcmpVec3{0, inkY, sheetD * 0.44}, sheetW*0.92, 0.0005, 0.003)

	// Brass pocket compass resting on the left-center of the chart.
	compassPos := mcmpVec3{-0.055 + rng.rangeF(-0.008, 0.008), sheetY + sheetThick, 0.01 + rng.rangeF(-0.008, 0.008)}
	mcmpBuildPocket(rig, compassPos, opts, rng, 0)

	// Pair of hinged brass nautical dividers resting diagonally on the right side of the chart.
	divY := sheetY + sheetThick + 0.004
	divOrigin := mcmpVec3{0.075, divY, -0.055}
	divYaw := 0.35 + rng.rangeF(-0.12, 0.12)
	legSpread := 0.22 + rng.rangeF(-0.03, 0.03)
	legLen := 0.135

	// Circular pivot head + handle finial.
	rig.housing.addCylinder(
		mcmpVec3{divOrigin.x, divY - 0.0035, divOrigin.z},
		mcmpVec3{divOrigin.x, divY + 0.0035, divOrigin.z},
		0.0085, 0.0085, 16, true, true,
	)
	rig.accent.addSphere(mcmpVec3{divOrigin.x, divY + 0.0035, divOrigin.z}, 0.004, 0.003, 0.004, 10, 6)

	for _, sgn := range []float64{-1, 1} {
		ang := divYaw + sgn*legSpread
		dir := mcmpVec3{math.Sin(ang), 0, math.Cos(ang)}
		mid := mcmpAdd(divOrigin, mcmpScale(dir, legLen*0.72))
		tip := mcmpAdd(divOrigin, mcmpScale(dir, legLen))
		// Upper brass leg.
		rig.housing.addCylinder(divOrigin, mid, 0.0036, 0.0022, 10, true, true)
		// Steel needle point tip.
		rig.accent.addCylinder(mid, tip, 0.0020, 0.0004, 8, true, true)
	}
}

func mcmpSRGB(r, g, b float64) [3]float64 {
	conv := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return [3]float64{conv(r), conv(g), conv(b)}
}

func mcmpBuildMaterials(finish string) map[string]scenemodel.Material {
	var housingCol, accentCol [3]float64
	var housingMetal, housingRough, accentMetal, accentRough float32

	switch finish {
	case "aged":
		housingCol = mcmpSRGB(0.55, 0.44, 0.25)
		housingMetal, housingRough = 0.78, 0.46
		accentCol = mcmpSRGB(0.28, 0.30, 0.25)
		accentMetal, accentRough = 0.65, 0.55
	case "olive":
		housingCol = mcmpSRGB(0.26, 0.31, 0.21)
		housingMetal, housingRough = 0.22, 0.62
		accentCol = mcmpSRGB(0.16, 0.17, 0.18)
		accentMetal, accentRough = 0.75, 0.44
	case "silver":
		housingCol = mcmpSRGB(0.80, 0.82, 0.85)
		housingMetal, housingRough = 0.94, 0.20
		accentCol = mcmpSRGB(0.32, 0.35, 0.40)
		accentMetal, accentRough = 0.85, 0.34
	case "arcane":
		housingCol = mcmpSRGB(0.84, 0.67, 0.28)
		housingMetal, housingRough = 0.92, 0.24
		accentCol = mcmpSRGB(0.20, 0.16, 0.28)
		accentMetal, accentRough = 0.80, 0.35
	default: // "brass"
		housingCol = mcmpSRGB(0.79, 0.62, 0.27)
		housingMetal, housingRough = 0.90, 0.26
		accentCol = mcmpSRGB(0.34, 0.27, 0.18)
		accentMetal, accentRough = 0.82, 0.38
	}

	dialCol := mcmpSRGB(0.92, 0.88, 0.78)
	if finish == "olive" {
		dialCol = mcmpSRGB(0.12, 0.13, 0.14)
	} else if finish == "arcane" {
		dialCol = mcmpSRGB(0.14, 0.13, 0.22)
	}

	northCol := mcmpSRGB(0.76, 0.12, 0.11)
	southCol := mcmpSRGB(0.18, 0.22, 0.30)
	glassCol := mcmpSRGB(0.84, 0.93, 0.98)
	woodCol := mcmpSRGB(0.36, 0.16, 0.09)
	parchCol := mcmpSRGB(0.83, 0.75, 0.58)

	glowCol := mcmpSRGB(0.35, 0.92, 0.55)
	if finish == "arcane" {
		glowCol = mcmpSRGB(0.32, 0.78, 1.00)
	}

	opaque := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "compass_housing" || name == "compass_needle_north" || name == "compass_needle_south", // seen from both sides
			BaseColor:   math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
			Metallic:    metal,
			Roughness:   rough,
			IOR:         1.5,
			AlphaMode:   render3d.AlphaOpaque,
		}
	}

	return map[string]scenemodel.Material{
		"compass_housing":      opaque("compass_housing", housingCol, housingMetal, housingRough),
		"compass_accent":       opaque("compass_accent", accentCol, accentMetal, accentRough),
		"compass_dial":         opaque("compass_dial", dialCol, 0.0, 0.68),
		"compass_needle_north": opaque("compass_needle_north", northCol, 0.35, 0.35),
		"compass_needle_south": opaque("compass_needle_south", southCol, 0.85, 0.28),
		"compass_glass": {
			Name:        "compass_glass",
			BaseColor:   math3d.Vec4{X: float32(glassCol[0]), Y: float32(glassCol[1]), Z: float32(glassCol[2]), W: 0.26},
			Metallic:    0.0,
			Roughness:   0.05,
			IOR:         1.52,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		"compass_wood":      opaque("compass_wood", woodCol, 0.0, 0.42),
		"compass_parchment": opaque("compass_parchment", parchCol, 0.0, 0.86),
		"compass_glow": {
			Name:        "compass_glow",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: float32(glowCol[0]), Y: float32(glowCol[1]), Z: float32(glowCol[2]), W: 1.0},
			Emissive:    math3d.Vec3{X: float32(glowCol[0] * 2.0), Y: float32(glowCol[1] * 2.0), Z: float32(glowCol[2] * 2.0)},
			Metallic:    0.1,
			Roughness:   0.22,
			IOR:         1.5,
			AlphaMode:   render3d.AlphaOpaque,
		},
	}
}

func mcmpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mcmpBuild(opts mcmpOptions) (*scenemodel.Built, mcmpReport, error) {
	finish := mcmpResolveFinish(opts.Preset, opts.Finish)
	opts.Finish = finish
	rng := mcmpNewRNG(opts.Seed)
	rig := mcmpNewRig()

	switch opts.Preset {
	case "pocket":
		mcmpBuildPocket(rig, mcmpVec3{0, 0, 0}, opts, rng, 0)
	case "binnacle":
		mcmpBuildBinnacle(rig, opts, rng)
	case "lensatic":
		mcmpBuildLensatic(rig, opts, rng)
	case "arcane":
		mcmpBuildArcane(rig, opts, rng)
	case "sundial":
		mcmpBuildSundial(rig, opts, rng)
	case "chart":
		mcmpBuildChart(rig, opts, rng)
	default:
		return nil, mcmpReport{}, fmt.Errorf("gen mesh compass: unknown style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mcmpReport{}, errors.New("gen mesh compass: generated empty mesh")
	}

	scale := opts.Scale
	for _, sub := range rig.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * scale)
			sub.positions[i].Y = float32((float64(sub.positions[i].Y) - minY) * scale)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * scale)
		}
	}

	mats := mcmpBuildMaterials(finish)
	type mcmpSlot struct {
		name string
		sub  *mcmpSubmesh
	}
	slots := []mcmpSlot{
		{"compass_housing", rig.housing},
		{"compass_accent", rig.accent},
		{"compass_dial", rig.dial},
		{"compass_needle_north", rig.needleNorth},
		{"compass_needle_south", rig.needleSouth},
		{"compass_glass", rig.glass},
		{"compass_wood", rig.wood},
		{"compass_parchment", rig.parchment},
		{"compass_glow", rig.glow},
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

	nodeName := "compass_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcmpReport{}, fmt.Errorf("gen mesh compass: build scene graph: %w", err)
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

	rep := mcmpReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Heading:   opts.Heading,
		Open:      opts.Open,
		Finish:    finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcmpCleanVec3(bMin),
		BoundsMax: mcmpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcompass-*.glb")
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

func mcmpWriteGLB(outPath string, opts mcmpOptions) (mcmpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcmpReport{}, errors.New("gen mesh compass: output path is required")
	}

	built, rep, err := mcmpBuild(opts)
	if err != nil {
		return mcmpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcmpReport{}, fmt.Errorf("gen mesh compass: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcmpReport{}, fmt.Errorf("gen mesh compass: mkdir: %w", err)
	}
	if err := mcmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcmpReport{}, fmt.Errorf("gen mesh compass: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
