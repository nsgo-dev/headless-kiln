package meshdr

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
	mdwbDefaultStyle  = "castle"
	mdwbDefaultWidth  = 6.0
	mdwbDefaultDepth  = 5.0
	mdwbDefaultHeight = 6.5
	mdwbDefaultAngle  = 0.0
	mdwbDefaultSeed   = int64(1)
)

var MeshdrawbridgeCommand = &clikit.Command{
	Name:    "meshdrawbridge",
	Summary: "Generate a procedural medieval castle, counterweight bascule, or dungeon chain-lift drawbridge GLB",
	Define:  mdwbDefine,
}

type mdwbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Angle  float64
	Open   float64
	Seed   int64
}

type mdwbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Angle     float64    `json:"angle"`
	Open      float64    `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdwbResult struct {
	clikit.Result
	mdwbReport
}

func mdwbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		angle   float64
		open    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdwbDefaultStyle, "drawbridge `style`: castle, bascule, or dungeon")
	fs.Float64Var(&width, "width", mdwbDefaultWidth, "overall gatehouse/bridgehead width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mdwbDefaultDepth, "drawbridge deck span length in `metres` (> 0)")
	fs.Float64Var(&height, "height", mdwbDefaultHeight, "gatehouse or frame height in `metres` (> 0)")
	fs.Float64Var(&angle, "angle", mdwbDefaultAngle, "bridge lift angle in `degrees` in [0, 90] (0 = lowered, 90 = closed)")
	fs.Float64Var(&open, "open", -1, "optional normalized opening `factor` in [0, 1] (1 = lowered, 0 = closed; overrides -angle)")
	fs.Int64Var(&seed, "seed", mdwbDefaultSeed, "deterministic PRNG `seed` for stone and timber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh drawbridge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh drawbridge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "castle", "bascule", "dungeon":
		default:
			return clikit.Usagef("-style must be castle, bascule, or dungeon, got %q", style)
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

		resolvedAngle := angle
		resolvedOpen := 1.0 - angle/90.0
		if open != -1 {
			if math.IsNaN(open) || math.IsInf(open, 0) || open < 0 || open > 1 {
				return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
			}
			resolvedOpen = open
			resolvedAngle = (1.0 - open) * 90.0
		} else {
			if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < 0 || angle > 90 {
				return clikit.Usagef("-angle must be finite and in [0, 90], got %v", angle)
			}
		}

		opts := mdwbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Angle:  resolvedAngle,
			Open:   resolvedOpen,
			Seed:   seed,
		}

		rep, err := mdwbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdwbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdrawbridge"},
			mdwbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s drawbridge, %.4gm x %.4gm x %.4gm, angle=%.1f deg, open=%.2f, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Angle, rep.Open,
				len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mdwbRNG is a deterministic xorshift64* PRNG.
type mdwbRNG struct {
	state uint64
}

func mdwbNewRNG(seed int64) *mdwbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdwbRNG{state: s}
}

func (r *mdwbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mdwbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mdwbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mdwbVec3 struct {
	x, y, z float64
}

func mdwbAdd(a, b mdwbVec3) mdwbVec3           { return mdwbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdwbSub(a, b mdwbVec3) mdwbVec3           { return mdwbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdwbScale(a mdwbVec3, s float64) mdwbVec3 { return mdwbVec3{a.x * s, a.y * s, a.z * s} }
func mdwbDot(a, b mdwbVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mdwbCross(a, b mdwbVec3) mdwbVec3 {
	return mdwbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdwbLen(v mdwbVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mdwbNorm(v mdwbVec3) mdwbVec3 {
	l := mdwbLen(v)
	if l < 1e-12 {
		return mdwbVec3{0, 1, 0}
	}
	return mdwbVec3{v.x / l, v.y / l, v.z / l}
}

func mdwbOrthoBasis(axis mdwbVec3) (mdwbVec3, mdwbVec3, mdwbVec3) {
	n := mdwbNorm(axis)
	ref := mdwbVec3{0, 1, 0}
	if math.Abs(mdwbDot(n, ref)) > 0.92 {
		ref = mdwbVec3{1, 0, 0}
	}
	u := mdwbNorm(mdwbCross(ref, n))
	v := mdwbNorm(mdwbCross(n, u))
	return u, v, n
}

// mdwbPivot transforms local deck coordinates around a hinge at pivot,
// lifting +Z toward +Y by rad radians.
type mdwbPivot struct {
	origin mdwbVec3
	cosA   float64
	sinA   float64
}

func mdwbNewPivot(origin mdwbVec3, angleDeg float64) mdwbPivot {
	rad := angleDeg * math.Pi / 180.0
	return mdwbPivot{
		origin: origin,
		cosA:   math.Cos(rad),
		sinA:   math.Sin(rad),
	}
}

func (p mdwbPivot) point(local mdwbVec3) mdwbVec3 {
	ry := local.y*p.cosA + local.z*p.sinA
	rz := -local.y*p.sinA + local.z*p.cosA
	return mdwbVec3{p.origin.x + local.x, p.origin.y + ry, p.origin.z + rz}
}

func (p mdwbPivot) dir(local mdwbVec3) mdwbVec3 {
	ry := local.y*p.cosA + local.z*p.sinA
	rz := -local.y*p.sinA + local.z*p.cosA
	return mdwbNorm(mdwbVec3{local.x, ry, rz})
}

type mdwbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdwbSubmesh) addVert(p, n mdwbVec3, u, v float64) uint32 {
	nn := mdwbNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mdwbSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mdwbSubmesh) addQuad(p0, p1, p2, p3, n mdwbVec3, uScale, vScale float64) {
	v0 := s.addVert(p0, n, 0, 0)
	v1 := s.addVert(p1, n, uScale, 0)
	v2 := s.addVert(p2, n, uScale, vScale)
	v3 := s.addVert(p3, n, 0, vScale)
	s.addTri(v0, v1, v2)
	s.addTri(v0, v2, v3)
}

// addBox appends an axis-aligned box spanning [minX..maxX, minY..maxY, minZ..maxZ].
func (s *mdwbSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w, h, d := x1-x0, y1-y0, z1-z0
	// +Z front
	s.addQuad(mdwbVec3{x0, y0, z1}, mdwbVec3{x1, y0, z1}, mdwbVec3{x1, y1, z1}, mdwbVec3{x0, y1, z1}, mdwbVec3{0, 0, 1}, w, h)
	// -Z back
	s.addQuad(mdwbVec3{x1, y0, z0}, mdwbVec3{x0, y0, z0}, mdwbVec3{x0, y1, z0}, mdwbVec3{x1, y1, z0}, mdwbVec3{0, 0, -1}, w, h)
	// +X right
	s.addQuad(mdwbVec3{x1, y0, z1}, mdwbVec3{x1, y0, z0}, mdwbVec3{x1, y1, z0}, mdwbVec3{x1, y1, z1}, mdwbVec3{1, 0, 0}, d, h)
	// -X left
	s.addQuad(mdwbVec3{x0, y0, z0}, mdwbVec3{x0, y0, z1}, mdwbVec3{x0, y1, z1}, mdwbVec3{x0, y1, z0}, mdwbVec3{-1, 0, 0}, d, h)
	// +Y top
	s.addQuad(mdwbVec3{x0, y1, z1}, mdwbVec3{x1, y1, z1}, mdwbVec3{x1, y1, z0}, mdwbVec3{x0, y1, z0}, mdwbVec3{0, 1, 0}, w, d)
	// -Y bottom
	s.addQuad(mdwbVec3{x0, y0, z0}, mdwbVec3{x1, y0, z0}, mdwbVec3{x1, y0, z1}, mdwbVec3{x0, y0, z1}, mdwbVec3{0, -1, 0}, w, d)
}

// addPivotBox appends a local box transformed by pivot.
func (s *mdwbSubmesh) addPivotBox(pv mdwbPivot, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	w, h, d := x1-x0, y1-y0, z1-z0
	quad := func(a, b, c, e, n mdwbVec3, us, vs float64) {
		s.addQuad(pv.point(a), pv.point(b), pv.point(c), pv.point(e), pv.dir(n), us, vs)
	}
	quad(mdwbVec3{x0, y0, z1}, mdwbVec3{x1, y0, z1}, mdwbVec3{x1, y1, z1}, mdwbVec3{x0, y1, z1}, mdwbVec3{0, 0, 1}, w, h)
	quad(mdwbVec3{x1, y0, z0}, mdwbVec3{x0, y0, z0}, mdwbVec3{x0, y1, z0}, mdwbVec3{x1, y1, z0}, mdwbVec3{0, 0, -1}, w, h)
	quad(mdwbVec3{x1, y0, z1}, mdwbVec3{x1, y0, z0}, mdwbVec3{x1, y1, z0}, mdwbVec3{x1, y1, z1}, mdwbVec3{1, 0, 0}, d, h)
	quad(mdwbVec3{x0, y0, z0}, mdwbVec3{x0, y0, z1}, mdwbVec3{x0, y1, z1}, mdwbVec3{x0, y1, z0}, mdwbVec3{-1, 0, 0}, d, h)
	quad(mdwbVec3{x0, y1, z1}, mdwbVec3{x1, y1, z1}, mdwbVec3{x1, y1, z0}, mdwbVec3{x0, y1, z0}, mdwbVec3{0, 1, 0}, w, d)
	quad(mdwbVec3{x0, y0, z0}, mdwbVec3{x1, y0, z0}, mdwbVec3{x1, y0, z1}, mdwbVec3{x0, y0, z1}, mdwbVec3{0, -1, 0}, w, d)
}

// addBeam appends a rectangular timber or iron beam between p0 and p1 with cross-section (w x h).
func (s *mdwbSubmesh) addBeam(p0, p1 mdwbVec3, w, h float64) {
	axis := mdwbSub(p1, p0)
	length := mdwbLen(axis)
	if length < 1e-6 {
		return
	}
	u, v, n := mdwbOrthoBasis(axis)
	hw, hh := w*0.5, h*0.5
	corners := [4]mdwbVec3{
		mdwbAdd(mdwbScale(u, -hw), mdwbScale(v, -hh)),
		mdwbAdd(mdwbScale(u, hw), mdwbScale(v, -hh)),
		mdwbAdd(mdwbScale(u, hw), mdwbScale(v, hh)),
		mdwbAdd(mdwbScale(u, -hw), mdwbScale(v, hh)),
	}
	a := [4]mdwbVec3{}
	b := [4]mdwbVec3{}
	for i := 0; i < 4; i++ {
		a[i] = mdwbAdd(p0, corners[i])
		b[i] = mdwbAdd(p1, corners[i])
	}
	// 4 side faces
	sideNormals := [4]mdwbVec3{mdwbScale(v, -1), u, v, mdwbScale(u, -1)}
	sideWidths := [4]float64{w, h, w, h}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		s.addQuad(a[i], a[j], b[j], b[i], sideNormals[i], sideWidths[i], length)
	}
	// caps
	s.addQuad(a[3], a[2], a[1], a[0], mdwbScale(n, -1), w, h)
	s.addQuad(b[0], b[1], b[2], b[3], n, w, h)
}

// addCylinder appends a capped tapered cylinder/cone from p0 (radius r0) to p1 (radius r1).
func (s *mdwbSubmesh) addCylinder(p0, p1 mdwbVec3, r0, r1 float64, segs int) {
	axis := mdwbSub(p1, p0)
	length := mdwbLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, n := mdwbOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mdwbAdd(mdwbScale(u, ca), mdwbScale(v, sa))
		norm := mdwbNorm(mdwbAdd(radDir, mdwbScale(n, slope)))
		pt0 := mdwbAdd(p0, mdwbScale(radDir, r0))
		pt1 := mdwbAdd(p1, mdwbScale(radDir, r1))
		ring0[i] = s.addVert(pt0, norm, t, 0)
		ring1[i] = s.addVert(pt1, norm, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}
	if r0 > 1e-6 {
		c0 := s.addVert(p0, mdwbScale(n, -1), 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mdwbAdd(p0, mdwbAdd(mdwbScale(u, ca*r0), mdwbScale(v, sa*r0)))
			capRing[i] = s.addVert(pt, mdwbScale(n, -1), 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c0, capRing[i+1], capRing[i])
		}
	}
	if r1 > 1e-6 {
		c1 := s.addVert(p1, n, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mdwbAdd(p1, mdwbAdd(mdwbScale(u, ca*r1), mdwbScale(v, sa*r1)))
			capRing[i] = s.addVert(pt, n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

// addTorus appends a 3D torus centered at center, lying in the plane spanned by (u, v) with normal n.
func (s *mdwbSubmesh) addTorus(center, u, v, n mdwbVec3, majorR, minorR, elongU float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringPt := mdwbAdd(center, mdwbAdd(mdwbScale(u, ct*majorR*elongU), mdwbScale(v, st*majorR)))
		radOut := mdwbNorm(mdwbAdd(mdwbScale(u, ct/elongU), mdwbScale(v, st)))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			norm := mdwbNorm(mdwbAdd(mdwbScale(radOut, cp), mdwbScale(n, sp)))
			pt := mdwbAdd(ringPt, mdwbScale(norm, minorR))
			grid[i][j] = s.addVert(pt, norm, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addChain appends an alternating-link wrought-iron chain from start to end with realistic slight sag.
func (s *mdwbSubmesh) addChain(start, end mdwbVec3, linkLen, wireR, sag float64) {
	span := mdwbSub(end, start)
	dist := mdwbLen(span)
	if dist < 1e-4 || linkLen < 1e-3 {
		return
	}
	step := linkLen * 0.68
	count := int(math.Ceil(dist / step))
	if count < 2 {
		count = 2
	}
	if count > 96 {
		count = 96
	}
	for i := 0; i < count; i++ {
		t0 := (float64(i) + 0.5) / float64(count)
		tPrev := float64(i) / float64(count)
		tNext := float64(i+1) / float64(count)
		eval := func(t float64) mdwbVec3 {
			p := mdwbAdd(start, mdwbScale(span, t))
			p.y -= 4.0 * sag * t * (1.0 - t)
			return p
		}
		c := eval(t0)
		tan := mdwbNorm(mdwbSub(eval(tNext), eval(tPrev)))
		u, v, _ := mdwbOrthoBasis(tan)
		if i%2 == 0 {
			s.addTorus(c, tan, u, v, linkLen*0.36, wireR, 1.38, 10, 6)
		} else {
			s.addTorus(c, tan, v, mdwbScale(u, -1), linkLen*0.36, wireR, 1.38, 10, 6)
		}
	}
}

// addArchVoussoirs appends stone arch blocks along a semicircular arch spanning [-halfSpan..+halfSpan]
// centered at (0, springY, z0..z1).
func (s *mdwbSubmesh) addArchVoussoirs(halfSpan, springY, z0, z1, archThick float64, count int, rng *mdwbRNG) {
	if count < 5 {
		count = 5
	}
	for i := 0; i < count; i++ {
		a0 := math.Pi * float64(i) / float64(count)
		a1 := math.Pi * float64(i+1) / float64(count)
		isKeystone := i == count/2
		rIn := halfSpan
		rOut := halfSpan + archThick
		zExtra := 0.03
		if isKeystone {
			rOut += archThick * 0.28
			zExtra = 0.08
		} else if rng != nil {
			rOut += rng.rangeF(-0.02, 0.03)
		}
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		pIn0 := mdwbVec3{-rIn * c0, springY + rIn*s0, 0}
		pIn1 := mdwbVec3{-rIn * c1, springY + rIn*s1, 0}
		pOut0 := mdwbVec3{-rOut * c0, springY + rOut*s0, 0}
		pOut1 := mdwbVec3{-rOut * c1, springY + rOut*s1, 0}

		zf := z1 + zExtra
		zb := z0 - zExtra*0.5
		setZ := func(p mdwbVec3, z float64) mdwbVec3 { return mdwbVec3{p.x, p.y, z} }

		// Front & back faces
		s.addQuad(setZ(pIn0, zf), setZ(pIn1, zf), setZ(pOut1, zf), setZ(pOut0, zf), mdwbVec3{0, 0, 1}, archThick, archThick)
		s.addQuad(setZ(pIn1, zb), setZ(pIn0, zb), setZ(pOut0, zb), setZ(pOut1, zb), mdwbVec3{0, 0, -1}, archThick, archThick)
		// Inner intrados
		midA := 0.5 * (a0 + a1)
		inNorm := mdwbVec3{math.Cos(midA), -math.Sin(midA), 0}
		s.addQuad(setZ(pIn0, zb), setZ(pIn1, zb), setZ(pIn1, zf), setZ(pIn0, zf), inNorm, archThick, zf-zb)
		// Outer extrados
		outNorm := mdwbVec3{-math.Cos(midA), math.Sin(midA), 0}
		s.addQuad(setZ(pOut1, zb), setZ(pOut0, zb), setZ(pOut0, zf), setZ(pOut1, zf), outNorm, archThick, zf-zb)
		// Side joints
		n0 := mdwbVec3{-s0, -c0, 0}
		n1 := mdwbVec3{s1, c1, 0}
		s.addQuad(setZ(pIn0, zb), setZ(pIn0, zf), setZ(pOut0, zf), setZ(pOut0, zb), n0, zf-zb, archThick)
		s.addQuad(setZ(pOut1, zb), setZ(pOut1, zf), setZ(pIn1, zf), setZ(pIn1, zb), n1, zf-zb, archThick)
	}
}

// addFlame appends a stylized layered emissive flame plume at base.
func (s *mdwbSubmesh) addFlame(base mdwbVec3, radius, height float64, rng *mdwbRNG) {
	// Main tapered flame cone
	tip := mdwbVec3{base.x, base.y + height, base.z}
	mid := mdwbVec3{base.x, base.y + height*0.35, base.z}
	s.addCylinder(base, mid, radius*0.65, radius, 8)
	s.addCylinder(mid, tip, radius, 0.004, 8)
	// Two smaller licking flame tongues
	for i := 0; i < 2; i++ {
		ang := float64(i)*math.Pi + 0.5
		if rng != nil {
			ang += rng.rangeF(-0.4, 0.4)
		}
		ox := math.Cos(ang) * radius * 0.45
		oz := math.Sin(ang) * radius * 0.45
		b := mdwbVec3{base.x + ox, base.y + height*0.12, base.z + oz}
		t := mdwbVec3{base.x + ox*1.3, base.y + height*0.72, base.z + oz*1.3}
		s.addCylinder(b, t, radius*0.42, 0.003, 6)
	}
}

type mdwbRig struct {
	stone      *mdwbSubmesh
	stoneTrim  *mdwbSubmesh
	timber     *mdwbSubmesh
	timberDark *mdwbSubmesh
	iron       *mdwbSubmesh
	brass      *mdwbSubmesh
	flame      *mdwbSubmesh
}

func mdwbNewRig() *mdwbRig {
	return &mdwbRig{
		stone:      &mdwbSubmesh{},
		stoneTrim:  &mdwbSubmesh{},
		timber:     &mdwbSubmesh{},
		timberDark: &mdwbSubmesh{},
		iron:       &mdwbSubmesh{},
		brass:      &mdwbSubmesh{},
		flame:      &mdwbSubmesh{},
	}
}

func (r *mdwbRig) all() []*mdwbSubmesh {
	return []*mdwbSubmesh{r.stone, r.stoneTrim, r.timber, r.timberDark, r.iron, r.brass, r.flame}
}

// mdwbBuildDeck builds a hinged oak-plank drawbridge deck with iron straps, hinge pintles,
// and corner lifting rings, returning the world-space left and right chain attachment points.
func mdwbBuildDeck(rig *mdwbRig, pv mdwbPivot, deckW, deckLen, deckThick float64, spiked bool, rng *mdwbRNG) (mdwbVec3, mdwbVec3) {
	halfW := deckW * 0.5
	beamH := deckThick * 0.72
	beamW := math.Max(0.14, deckW*0.045)

	// Longitudinal sleeper beams underneath the planks
	numSleepers := 4
	for i := 0; i < numSleepers; i++ {
		t := float64(i) / float64(numSleepers-1)
		x := -halfW + beamW*0.8 + t*(deckW-beamW*1.6)
		rig.timberDark.addPivotBox(pv, x-beamW*0.5, -beamH, 0.04, x+beamW*0.5, 0.0, deckLen-0.06)
	}

	// Transverse heavy oak planks with deterministic seed jitter
	plankTarget := 0.28
	numPlanks := int(math.Max(6, math.Round(deckLen/plankTarget)))
	plankPitch := deckLen / float64(numPlanks)
	gap := plankPitch * 0.08
	for i := 0; i < numPlanks; i++ {
		z0 := float64(i)*plankPitch + gap*0.5
		z1 := float64(i+1)*plankPitch - gap*0.5
		dy := rng.rangeF(-0.008, 0.010)
		dx := rng.rangeF(-0.015, 0.015)
		rig.timber.addPivotBox(pv, -halfW+dx, 0.0, z0, halfW-dx, deckThick+dy, z1)
	}

	// Side timber curbs / wheel guards
	curbW := math.Max(0.14, deckW*0.045)
	curbH := deckThick * 0.85
	rig.timberDark.addPivotBox(pv, -halfW, deckThick, 0.05, -halfW+curbW, deckThick+curbH, deckLen-0.05)
	rig.timberDark.addPivotBox(pv, halfW-curbW, deckThick, 0.05, halfW, deckThick+curbH, deckLen-0.05)

	// Forged iron strap bands running along the deck + transverse end cap
	strapW := math.Max(0.08, deckW*0.025)
	strapH := 0.022
	strapXs := []float64{-halfW + curbW + strapW*1.4, halfW - curbW - strapW*1.4}
	for _, sx := range strapXs {
		rig.iron.addPivotBox(pv, sx-strapW*0.5, deckThick+0.006, 0.0, sx+strapW*0.5, deckThick+0.006+strapH, deckLen-0.04)
		// Rivet studs along straps
		for r := 1; r <= 5; r++ {
			rz := deckLen * float64(r) / 6.0
			p0 := pv.point(mdwbVec3{sx, deckThick + strapH, rz})
			p1 := pv.point(mdwbVec3{sx, deckThick + strapH + 0.024, rz})
			rig.brass.addCylinder(p0, p1, 0.024, 0.016, 6)
		}
	}
	// Front lip iron reinforcing bar
	rig.iron.addPivotBox(pv, -halfW-0.02, -0.02, deckLen-0.12, halfW+0.02, deckThick+0.028, deckLen+0.02)

	// Heavy cylindrical iron hinge pintles along z = 0
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - curbW*0.5)
		p0 := pv.point(mdwbVec3{hx - 0.18, 0.0, 0.0})
		p1 := pv.point(mdwbVec3{hx + 0.18, 0.0, 0.0})
		rig.iron.addCylinder(p0, p1, 0.085, 0.085, 10)
	}

	// Optional defensive iron grating & spikes (dungeon style)
	if spiked {
		barCount := 5
		for i := 0; i < barCount; i++ {
			t := float64(i) / float64(barCount-1)
			gx := -halfW + curbW + 0.15 + t*(deckW-2*curbW-0.30)
			rig.iron.addPivotBox(pv, gx-0.028, deckThick+0.012, 0.12, gx+0.028, deckThick+0.042, deckLen-0.12)
		}
		crossCount := int(math.Max(4, math.Round(deckLen/0.75)))
		for i := 1; i < crossCount; i++ {
			gz := deckLen * float64(i) / float64(crossCount)
			rig.iron.addPivotBox(pv, -halfW+curbW, deckThick+0.012, gz-0.025, halfW-curbW, deckThick+0.038, gz+0.025)
		}
		// Side spikes & underside spikes (visible when raised to block the chasm)
		spikeRows := 4
		for i := 1; i <= spikeRows; i++ {
			sz := deckLen * (float64(i) - 0.3) / float64(spikeRows)
			for _, side := range []float64{-1, 1} {
				b := pv.point(mdwbVec3{side * halfW, deckThick * 0.5, sz})
				tip := pv.point(mdwbVec3{side * (halfW + 0.24), deckThick * 0.5, sz})
				rig.iron.addCylinder(b, tip, 0.042, 0.005, 6)
			}
			for j := -1; j <= 1; j++ {
				sx := float64(j) * (halfW * 0.55)
				b := pv.point(mdwbVec3{sx, -beamH, sz})
				tip := pv.point(mdwbVec3{sx, -beamH - 0.22, sz})
				rig.iron.addCylinder(b, tip, 0.045, 0.005, 6)
			}
		}
	}

	// Corner forged-iron lifting rings for the chains
	ringZ := deckLen * 0.84
	ringX := halfW - curbW*0.5
	ringY := deckThick + curbH + 0.07
	leftAnchor := pv.point(mdwbVec3{-ringX, ringY, ringZ})
	rightAnchor := pv.point(mdwbVec3{ringX, ringY, ringZ})

	for _, side := range []float64{-1, 1} {
		rx := side * ringX
		postBase := pv.point(mdwbVec3{rx, deckThick + curbH - 0.02, ringZ})
		postTop := pv.point(mdwbVec3{rx, ringY, ringZ})
		rig.iron.addCylinder(postBase, postTop, 0.048, 0.040, 8)
		rig.iron.addTorus(postTop, pv.dir(mdwbVec3{0, 1, 0}), pv.dir(mdwbVec3{0, 0, 1}), pv.dir(mdwbVec3{1, 0, 0}), 0.09, 0.025, 1.0, 10, 6)
	}

	return leftAnchor, rightAnchor
}

// mdwbBuildCastle builds a stone castle gatehouse arch portal with hinged oak drawbridge,
// twin lift chains through stone chain-slots, crenellated parapet, and flanking wall torches.
func mdwbBuildCastle(rig *mdwbRig, opts mdwbOptions, rng *mdwbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	archW := W * 0.52
	halfArch := archW * 0.5
	pierW := (W - archW) * 0.5
	wallDepth := math.Max(1.6, math.Min(2.8, W*0.36))
	zBack := -wallDepth
	zFront := 0.0

	deckY := 0.55
	deckThick := 0.16
	springY := math.Min(H*0.52, deckY+archW*0.62)
	archTopY := springY + halfArch
	parapetY := math.Max(H*0.86, archTopY+0.65)
	battlementH := math.Max(0.55, H-parapetY)
	// The walls end inside the cornice that caps them.
	wallTop := parapetY - 0.02

	// Stone foundation plinth & threshold sill
	rig.stoneTrim.addBox(-halfW-0.18, 0.0, zBack-0.15, halfW+0.18, deckY-0.08, zFront+0.18)
	rig.stone.addBox(-halfArch-0.12, deckY-0.08, zBack, halfArch+0.12, deckY, zFront+0.04)

	// Left & right flanking gatehouse stone piers
	for _, side := range []float64{-1, 1} {
		var x0, x1 float64
		if side < 0 {
			x0, x1 = -halfW, -halfArch
		} else {
			x0, x1 = halfArch, halfW
		}
		rig.stone.addBox(x0, deckY-0.08, zBack, x1, wallTop, zFront)

		// Front battered buttress pilaster on outer edge
		bx0 := x0
		bx1 := x0 + pierW*0.42
		if side > 0 {
			bx0 = x1 - pierW*0.42
			bx1 = x1
		}
		rig.stoneTrim.addBox(bx0, deckY-0.08, zFront, bx1, deckY+H*0.26, zFront+0.24)
		rig.stone.addBox(bx0+0.04, deckY+H*0.26, zFront, bx1-0.04, parapetY-0.25, zFront+0.14)

		// Alternating corner quoins for authentic medieval masonry silhouette
		quoinCount := int(math.Max(4, math.Round((parapetY-deckY)/0.65)))
		quoinH := (parapetY - deckY - 0.3) / float64(quoinCount)
		for q := 0; q < quoinCount; q++ {
			qy0 := deckY + 0.1 + float64(q)*quoinH
			qy1 := qy0 + quoinH*0.82
			qw := pierW * 0.28
			if q%2 == 1 {
				qw *= 0.72
			}
			jit := rng.rangeF(-0.015, 0.02)
			if side < 0 {
				rig.stoneTrim.addBox(x0-0.05, qy0, zFront-0.02, x0+qw+jit, qy1, zFront+0.06)
			} else {
				rig.stoneTrim.addBox(x1-qw-jit, qy0, zFront-0.02, x1+0.05, qy1, zFront+0.06)
			}
		}

		// Recessed arrow slit on pier front
		slitX := 0.5 * (x0 + x1)
		slitY0 := deckY + (parapetY-deckY)*0.34
		slitY1 := slitY0 + math.Min(1.2, (parapetY-deckY)*0.24)
		rig.iron.addBox(slitX-0.045, slitY0, zFront-0.02, slitX+0.045, slitY1, zFront+0.03)
		rig.stoneTrim.addBox(slitX-0.14, slitY0-0.08, zFront, slitX+0.14, slitY0, zFront+0.07)
		rig.stoneTrim.addBox(slitX-0.14, slitY1, zFront, slitX+0.14, slitY1+0.08, zFront+0.07)
	}

	// Spandrel wall above the arch portal
	archThick := math.Max(0.28, archW*0.095)
	rig.stone.addBox(-halfArch, archTopY+archThick*0.45, zBack, halfArch, wallTop, zFront)
	// Arch spandrel corner fills
	spandrelSteps := 6
	for i := 0; i < spandrelSteps; i++ {
		t0 := float64(i) / float64(spandrelSteps)
		t1 := float64(i+1) / float64(spandrelSteps)
		a0 := t0 * math.Pi * 0.5
		a1 := t1 * math.Pi * 0.5
		yBot := springY + (halfArch+archThick*0.4)*math.Sin(a0)
		yTop := springY + (halfArch+archThick*0.4)*math.Sin(a1)
		xIn := (halfArch + archThick*0.35) * math.Cos(a0)
		if xIn < halfArch {
			rig.stone.addBox(-halfArch, yBot, zBack, -xIn, math.Min(wallTop, yTop+0.08), zFront)
			rig.stone.addBox(xIn, yBot, zBack, halfArch, math.Min(wallTop, yTop+0.08), zFront)
		}
	}

	// Dressed stone arch voussoirs + proud keystone
	mdwbAddArchVoussoirsToRig(rig, halfArch, springY, zBack, zFront, archThick, 11, rng)

	// Corbeled parapet cornice & crenellations (merlons + embrasures)
	rig.stoneTrim.addBox(-halfW-0.16, parapetY-0.22, zBack-0.14, halfW+0.16, parapetY, zFront+0.18)
	merlonCount := int(math.Max(4, math.Round(W/1.15)))
	merlonPitch := (W + 0.24) / float64(merlonCount)
	for i := 0; i < merlonCount; i++ {
		mx0 := -halfW - 0.12 + float64(i)*merlonPitch + merlonPitch*0.08
		mx1 := mx0 + merlonPitch*0.60
		// Front crenellation merlon + coping cap
		rig.stone.addBox(mx0, parapetY, zFront-0.36, mx1, parapetY+battlementH-0.10, zFront+0.14)
		rig.stoneTrim.addBox(mx0-0.04, parapetY+battlementH-0.10, zFront-0.40, mx1+0.04, parapetY+battlementH, zFront+0.18)
		// Rear parapet merlon
		rig.stone.addBox(mx0, parapetY, zBack-0.12, mx1, parapetY+battlementH*0.75, zBack+0.28)
	}
	// Side parapet walls
	rig.stone.addBox(-halfW-0.12, parapetY, zBack-0.12, -halfW+0.28, parapetY+battlementH*0.8, zFront+0.14)
	rig.stone.addBox(halfW-0.28, parapetY, zBack-0.12, halfW+0.12, parapetY+battlementH*0.8, zFront+0.14)

	// Hinged drawbridge deck
	deckW := archW - 0.24
	pv := mdwbNewPivot(mdwbVec3{0, deckY, zFront + 0.08}, opts.Angle)
	leftRing, rightRing := mdwbBuildDeck(rig, pv, deckW, D, deckThick, false, rng)

	// Stone chain-slot housings & twin wrought-iron lift chains
	slotY := math.Min(parapetY-0.55, archTopY+0.32)
	slotX := deckW*0.5 - 0.08
	for idx, side := range []float64{-1, 1} {
		sx := side * slotX
		rig.stoneTrim.addBox(sx-0.18, slotY-0.22, zFront-0.02, sx+0.18, slotY+0.22, zFront+0.12)
		rig.iron.addBox(sx-0.09, slotY-0.13, zFront+0.02, sx+0.09, slotY+0.13, zFront+0.14)
		// Guide pulley roller inside slot
		rig.iron.addCylinder(mdwbVec3{sx - 0.08, slotY, zFront + 0.11}, mdwbVec3{sx + 0.08, slotY, zFront + 0.11}, 0.065, 0.065, 8)
		slotPt := mdwbVec3{sx, slotY, zFront + 0.12}
		deckPt := leftRing
		if idx == 1 {
			deckPt = rightRing
		}
		sag := 0.16 * (1.0 - opts.Angle/90.0)
		rig.iron.addChain(deckPt, slotPt, 0.19, 0.026, sag)
	}

	// Flanking wall torches with iron brackets and emissive flames
	torchY := deckY + math.Min(2.3, (springY-deckY)*0.82)
	for _, side := range []float64{-1, 1} {
		tx := side * (halfArch + pierW*0.32)
		// Wall plate & angled bracket arm
		rig.iron.addBox(tx-0.08, torchY-0.16, zFront, tx+0.08, torchY+0.16, zFront+0.05)
		rig.iron.addBeam(mdwbVec3{tx, torchY - 0.05, zFront + 0.03}, mdwbVec3{tx, torchY + 0.18, zFront + 0.34}, 0.05, 0.05)
		// Torch handle & iron fire-basket
		rig.timberDark.addCylinder(mdwbVec3{tx, torchY - 0.10, zFront + 0.34}, mdwbVec3{tx, torchY + 0.32, zFront + 0.34}, 0.038, 0.055, 8)
		rig.iron.addCylinder(mdwbVec3{tx, torchY + 0.28, zFront + 0.34}, mdwbVec3{tx, torchY + 0.44, zFront + 0.34}, 0.065, 0.11, 8)
		// Emissive torch flame
		rig.flame.addFlame(mdwbVec3{tx, torchY + 0.42, zFront + 0.34}, 0.095, 0.34, rng)
	}
}

func mdwbAddArchVoussoirsToRig(rig *mdwbRig, halfSpan, springY, z0, z1, archThick float64, count int, rng *mdwbRNG) {
	rig.stoneTrim.addArchVoussoirs(halfSpan, springY, z0, z1, archThick, count, rng)
}

// mdwbBuildBascule builds a counterweight timber bascule drawbridge with stone abutment piers,
// twin overhead weighted gaff-arms (plyers), pivoting timber truss frame, plank roadbed, and lanterns.
func mdwbBuildBascule(rig *mdwbRig, opts mdwbOptions, rng *mdwbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	deckW := W * 0.62
	halfDeck := deckW * 0.5
	pierW := (W - deckW) * 0.5
	pierDepth := math.Max(1.8, D*0.42)
	zBack := -pierDepth
	zFront := 0.0
	deckY := 0.85
	deckThick := 0.16

	// Stone abutment piers on left & right + central roadbed stone approach
	rig.stoneTrim.addBox(-halfW-0.16, 0.0, zBack-0.16, halfW+0.16, 0.28, zFront+0.20)
	rig.stone.addBox(-halfDeck, 0.28, zBack, halfDeck, deckY, zFront+0.06)
	for _, side := range []float64{-1, 1} {
		var x0, x1 float64
		if side < 0 {
			x0, x1 = -halfW, -halfDeck
		} else {
			x0, x1 = halfDeck, halfW
		}
		rig.stone.addBox(x0, 0.28, zBack, x1, deckY+0.55, zFront+0.12)
		rig.stoneTrim.addBox(x0-0.06, deckY+0.55, zBack-0.06, x1+0.06, deckY+0.72, zFront+0.18)
	}

	// Far-side low stone rest abutment (catch pier across the moat)
	farZ0 := D + 0.04
	farZ1 := farZ0 + 0.85
	rig.stoneTrim.addBox(-halfW*0.82, 0.0, farZ0-0.08, halfW*0.82, 0.26, farZ1+0.08)
	rig.stone.addBox(-halfW*0.76, 0.26, farZ0, halfW*0.76, deckY, farZ1)
	rig.stoneTrim.addBox(-halfDeck-0.25, deckY-0.12, farZ0-0.05, halfDeck+0.25, deckY, farZ0+0.28)

	// Twin tall timber portal frames with diagonal bracing & overhead crossbeam
	postTopY := math.Max(H*0.82, deckY+3.2)
	postZ := -pierDepth * 0.28
	postW := math.Max(0.24, pierW*0.24)
	for _, side := range []float64{-1, 1} {
		px := side * (halfDeck + pierW*0.36)
		// Main vertical mast post
		rig.timberDark.addBox(px-postW*0.5, deckY+0.72, postZ-postW*0.5, px+postW*0.5, postTopY, postZ+postW*0.5)
		// Rear raking A-frame strut
		rig.timberDark.addBeam(mdwbVec3{px, deckY + 0.72, zBack + 0.22}, mdwbVec3{px, postTopY - 0.35, postZ}, postW*0.82, postW*0.82)
		// Front knee brace
		rig.timber.addBeam(mdwbVec3{px, deckY + 0.72, zFront - 0.05}, mdwbVec3{px, deckY + 2.1, postZ}, postW*0.65, postW*0.65)
		// Iron trunnion bearing bracket at top of post
		rig.iron.addBox(px-postW*0.7, postTopY-0.12, postZ-postW*0.7, px+postW*0.7, postTopY+0.22, postZ+postW*0.7)
		// Iron base shoe on stone pier
		rig.iron.addBox(px-postW*0.68, deckY+0.72, postZ-postW*0.68, px+postW*0.68, deckY+0.96, postZ+postW*0.68)
	}
	// Transverse portal tie-beam & knee braces
	tieY := postTopY - 0.55
	rig.timberDark.addBox(-halfDeck-pierW*0.42, tieY-0.16, postZ-postW*0.45, halfDeck+pierW*0.42, tieY+0.16, postZ+postW*0.45)
	for _, side := range []float64{-1, 1} {
		px := side * (halfDeck + pierW*0.36)
		rig.timber.addBeam(mdwbVec3{px, tieY - 0.9, postZ}, mdwbVec3{px - side*0.85, tieY, postZ}, 0.16, 0.16)
	}

	// Hinged drawbridge deck with timber side truss rails
	pv := mdwbNewPivot(mdwbVec3{0, deckY, zFront + 0.06}, opts.Angle)
	leftRing, rightRing := mdwbBuildDeck(rig, pv, deckW, D, deckThick, false, rng)

	// Side wooden truss balustrades attached to the pivoting deck
	trussH := 0.95
	for _, side := range []float64{-1, 1} {
		tx := side * (halfDeck - 0.09)
		// Top rail
		rig.timber.addPivotBox(pv, tx-0.06, deckThick+trussH-0.10, 0.15, tx+0.06, deckThick+trussH, D-0.15)
		// Vertical truss posts & diagonal X-braces
		bays := 4
		for i := 0; i <= bays; i++ {
			bz := 0.20 + (D-0.40)*float64(i)/float64(bays)
			rig.timberDark.addPivotBox(pv, tx-0.055, deckThick, bz-0.055, tx+0.055, deckThick+trussH, bz+0.055)
			if i < bays {
				bzNext := 0.20 + (D-0.40)*float64(i+1)/float64(bays)
				rig.timber.addBeam(
					pv.point(mdwbVec3{tx, deckThick + 0.08, bz}),
					pv.point(mdwbVec3{tx, deckThick + trussH - 0.08, bzNext}),
					0.07, 0.07,
				)
			}
		}
	}

	// Overhead pivoting counterweight gaff-arms (plyers) synchronized with deck lift angle
	trunnionY := postTopY + 0.14
	gaffPivot := mdwbNewPivot(mdwbVec3{0, trunnionY, postZ}, opts.Angle)
	gaffFrontLen := D*0.84 - postZ
	gaffBackLen := math.Max(1.6, pierDepth*1.15)
	armX := halfDeck - 0.08

	// Iron trunnion axle spanning between the two portal masts
	rig.iron.addCylinder(
		mdwbVec3{-halfDeck - pierW*0.48, trunnionY, postZ},
		mdwbVec3{halfDeck + pierW*0.48, trunnionY, postZ},
		0.085, 0.085, 10,
	)

	// Twin overhead gaff beams + crossbars + rear weighted ballast box
	for _, side := range []float64{-1, 1} {
		ax := side * armX
		rig.timberDark.addPivotBox(gaffPivot, ax-0.13, -0.14, -gaffBackLen, ax+0.13, 0.14, gaffFrontLen)
		// Iron nose bracket at front tip of gaff arm
		rig.iron.addPivotBox(gaffPivot, ax-0.15, -0.17, gaffFrontLen-0.24, ax+0.15, 0.17, gaffFrontLen+0.06)
	}
	// Front & mid cross-ties on overhead gaff frame
	rig.timber.addPivotBox(gaffPivot, -armX, -0.10, gaffFrontLen-0.30, armX, 0.10, gaffFrontLen-0.10)
	rig.timber.addPivotBox(gaffPivot, -armX, -0.10, gaffFrontLen*0.42, armX, 0.10, gaffFrontLen*0.42+0.18)

	// Heavy rear counterweight ballast box (iron-banded timber crate with stone/iron ballast)
	rig.timberDark.addPivotBox(gaffPivot, -armX-0.16, -0.34, -gaffBackLen-0.12, armX+0.16, 0.34, -gaffBackLen+0.68)
	rig.stoneTrim.addPivotBox(gaffPivot, -armX-0.06, -0.26, -gaffBackLen-0.04, armX+0.06, 0.40, -gaffBackLen+0.60)
	// Iron strapping on counterweight box
	for _, bx := range []float64{-armX * 0.65, 0.0, armX * 0.65} {
		rig.iron.addPivotBox(gaffPivot, bx-0.05, -0.37, -gaffBackLen-0.14, bx+0.05, 0.37, -gaffBackLen+0.70)
	}

	// Twin lift chains descending from gaff-arm tips to deck lifting rings
	leftTip := gaffPivot.point(mdwbVec3{-armX, -0.16, gaffFrontLen - 0.06})
	rightTip := gaffPivot.point(mdwbVec3{armX, -0.16, gaffFrontLen - 0.06})
	rig.iron.addChain(leftRing, leftTip, 0.18, 0.024, 0.05)
	rig.iron.addChain(rightRing, rightTip, 0.18, 0.024, 0.05)

	// Pier bollard lanterns with warm emissive cores
	for _, side := range []float64{-1, 1} {
		lx := side * (halfDeck + pierW*0.58)
		lz := zFront - 0.16
		ly := deckY + 0.72
		rig.iron.addCylinder(mdwbVec3{lx, ly, lz}, mdwbVec3{lx, ly + 0.78, lz}, 0.055, 0.042, 8)
		rig.brass.addBox(lx-0.13, ly+0.78, lz-0.13, lx+0.13, ly+0.84, lz+0.13)
		rig.flame.addBox(lx-0.09, ly+0.84, lz-0.09, lx+0.09, ly+1.10, lz+0.09)
		rig.iron.addCylinder(mdwbVec3{lx, ly + 1.10, lz}, mdwbVec3{lx, ly + 1.26, lz}, 0.17, 0.02, 6)
	}
}

// mdwbBuildDungeon builds a dark fortress chasm chain-lift iron-grated drawbridge with spiked deck,
// crank winch drum, dark basalt bridgehead pylons, and glowing ember braziers.
func mdwbBuildDungeon(rig *mdwbRig, opts mdwbOptions, rng *mdwbRNG) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	halfW := W * 0.5
	deckW := W * 0.56
	halfDeck := deckW * 0.5
	pylonW := (W - deckW) * 0.5
	pylonD := math.Max(1.8, W*0.32)
	zBack := -pylonD
	zFront := 0.0
	deckY := 0.65
	deckThick := 0.16

	// Stepped obsidian/basalt bridgehead foundation & approach apron
	rig.stoneTrim.addBox(-halfW-0.22, 0.0, zBack-0.20, halfW+0.22, 0.34, zFront+0.22)
	rig.stone.addBox(-halfDeck-0.10, 0.34, zBack, halfDeck+0.10, deckY, zFront+0.06)

	// Flanking dark fortress stone pylons with jagged corbels and iron crest spikes
	pylonH := math.Max(H*0.86, deckY+3.6)
	for _, side := range []float64{-1, 1} {
		var x0, x1 float64
		if side < 0 {
			x0, x1 = -halfW, -halfDeck
		} else {
			x0, x1 = halfDeck, halfW
		}
		rig.stone.addBox(x0, 0.34, zBack, x1, pylonH-0.02, zFront)
		// Stepped dark stone buttress bands
		rig.stoneTrim.addBox(x0-0.08, deckY+0.6, zBack-0.08, x1+0.08, deckY+0.92, zFront+0.10)
		rig.stoneTrim.addBox(x0-0.10, pylonH-0.36, zBack-0.12, x1+0.10, pylonH, zFront+0.14)

		// Forged iron crest spikes atop each pylon
		for k := 0; k < 3; k++ {
			sx := x0 + (x1-x0)*(float64(k)+0.5)/3.0
			rig.iron.addCylinder(mdwbVec3{sx, pylonH, zFront - 0.12}, mdwbVec3{sx, pylonH + 0.52, zFront - 0.12}, 0.055, 0.006, 6)
		}
	}

	// Heavy overhead stone lintel beam bridging the chasm pylons + iron grate teeth
	lintelBot := math.Max(deckY+2.6, pylonH-1.25)
	rig.stone.addBox(-halfDeck, lintelBot, zBack+0.15, halfDeck, pylonH-0.22, zFront-0.05)
	rig.stoneTrim.addBox(-halfDeck-0.12, lintelBot-0.14, zBack+0.08, halfDeck+0.12, lintelBot+0.08, zFront+0.08)
	// Iron portcullis teeth under the lintel
	teeth := int(math.Max(5, math.Round(deckW/0.52)))
	for i := 0; i < teeth; i++ {
		tx := -halfDeck + 0.25 + (deckW-0.50)*float64(i)/float64(teeth-1)
		rig.iron.addCylinder(mdwbVec3{tx, lintelBot - 0.12, zFront - 0.04}, mdwbVec3{tx, lintelBot - 0.56, zFront - 0.04}, 0.048, 0.006, 6)
	}

	// Hinged spiked iron-grated drawbridge deck
	pv := mdwbNewPivot(mdwbVec3{0, deckY, zFront + 0.08}, opts.Angle)
	leftRing, rightRing := mdwbBuildDeck(rig, pv, deckW, D, deckThick, true, rng)

	// Overhead crank winch drum spanning between the pylons
	winchY := pylonH - 0.58
	winchZ := zFront + 0.22
	winchSpan := halfDeck + pylonW*0.35
	// Winch timber-and-iron barrel drum
	rig.timberDark.addCylinder(mdwbVec3{-halfDeck + 0.12, winchY, winchZ}, mdwbVec3{halfDeck - 0.12, winchY, winchZ}, 0.22, 0.22, 12)
	// Iron end flanges & axle shaft
	rig.iron.addCylinder(mdwbVec3{-winchSpan - 0.25, winchY, winchZ}, mdwbVec3{winchSpan + 0.25, winchY, winchZ}, 0.075, 0.075, 10)
	for _, side := range []float64{-1, 1} {
		fx := side * (halfDeck - 0.16)
		rig.iron.addCylinder(mdwbVec3{fx - 0.05, winchY, winchZ}, mdwbVec3{fx + 0.05, winchY, winchZ}, 0.34, 0.34, 12)
		// Supporting iron wall corbel bracket
		rig.iron.addBox(side*halfDeck-0.08, winchY-0.24, zFront-0.06, side*halfDeck+0.08, winchY+0.24, winchZ+0.12)
		// Spoked crank handwheel outside the pylon
		wx := side * (winchSpan + 0.18)
		rig.iron.addTorus(mdwbVec3{wx, winchY, winchZ}, mdwbVec3{0, 1, 0}, mdwbVec3{0, 0, 1}, mdwbVec3{1, 0, 0}, 0.44, 0.036, 1.0, 14, 6)
		for sp := 0; sp < 4; sp++ {
			ang := float64(sp) * math.Pi * 0.5
			p0 := mdwbVec3{wx, winchY - 0.44*math.Cos(ang), winchZ - 0.44*math.Sin(ang)}
			p1 := mdwbVec3{wx, winchY + 0.44*math.Cos(ang), winchZ + 0.44*math.Sin(ang)}
			rig.iron.addCylinder(p0, p1, 0.026, 0.026, 6)
		}
		// Brass ratchet gear ring
		rig.brass.addCylinder(mdwbVec3{side*(halfDeck-0.04) - 0.03, winchY, winchZ}, mdwbVec3{side*(halfDeck-0.04) + 0.03, winchY, winchZ}, 0.28, 0.28, 12)
	}

	// Twin heavy wrought-iron lift chains from deck shackles up to the winch drum
	sag := 0.14 * (1.0 - opts.Angle/90.0)
	leftWinchPt := mdwbVec3{-halfDeck + 0.18, winchY - 0.18, winchZ}
	rightWinchPt := mdwbVec3{halfDeck - 0.18, winchY - 0.18, winchZ}
	rig.iron.addChain(leftRing, leftWinchPt, 0.21, 0.030, sag)
	rig.iron.addChain(rightRing, rightWinchPt, 0.21, 0.030, sag)

	// Glowing ember braziers mounted on stone plinths flanking the bridgehead
	for _, side := range []float64{-1, 1} {
		bx := side * (halfDeck + pylonW*0.52)
		bz := zFront + 0.48
		// Low stone brazier pedestal
		rig.stoneTrim.addBox(bx-0.36, 0.0, bz-0.36, bx+0.36, 0.72, bz+0.36)
		// Forged iron brazier bowl & tripod legs
		rig.iron.addCylinder(mdwbVec3{bx, 0.72, bz}, mdwbVec3{bx, 1.05, bz}, 0.18, 0.34, 8)
		rig.iron.addTorus(mdwbVec3{bx, 1.05, bz}, mdwbVec3{1, 0, 0}, mdwbVec3{0, 0, 1}, mdwbVec3{0, 1, 0}, 0.34, 0.04, 1.0, 10, 6)
		// Glowing ember mound + leaping flames
		rig.flame.addCylinder(mdwbVec3{bx, 0.96, bz}, mdwbVec3{bx, 1.12, bz}, 0.28, 0.18, 8)
		rig.flame.addFlame(mdwbVec3{bx, 1.08, bz}, 0.18, 0.48, rng)
	}
}

func mdwbBuildMaterials(style string) map[string]scenemodel.Material {
	stoneCol := [3]float32{0.48, 0.46, 0.42}
	trimCol := [3]float32{0.35, 0.34, 0.31}
	timberCol := [3]float32{0.38, 0.25, 0.15}
	darkTimberCol := [3]float32{0.22, 0.15, 0.09}
	ironCol := [3]float32{0.16, 0.17, 0.19}
	flameCol := [3]float32{1.0, 0.46, 0.10}

	switch style {
	case "bascule":
		stoneCol = [3]float32{0.52, 0.49, 0.44}
		trimCol = [3]float32{0.38, 0.36, 0.33}
		timberCol = [3]float32{0.44, 0.29, 0.16}
		darkTimberCol = [3]float32{0.26, 0.17, 0.10}
		flameCol = [3]float32{1.0, 0.68, 0.22}
	case "dungeon":
		stoneCol = [3]float32{0.22, 0.22, 0.25}
		trimCol = [3]float32{0.14, 0.14, 0.17}
		timberCol = [3]float32{0.24, 0.17, 0.12}
		darkTimberCol = [3]float32{0.15, 0.11, 0.08}
		ironCol = [3]float32{0.12, 0.13, 0.15}
		flameCol = [3]float32{1.0, 0.30, 0.06}
	}

	return map[string]scenemodel.Material{
		"drawbridge_stone": {
			Name:      "drawbridge_stone",
			BaseColor: math3d.Vec4{X: stoneCol[0], Y: stoneCol[1], Z: stoneCol[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.86,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_stone_trim": {
			Name:      "drawbridge_stone_trim",
			BaseColor: math3d.Vec4{X: trimCol[0], Y: trimCol[1], Z: trimCol[2], W: 1.0},
			Metallic:  0.02,
			Roughness: 0.80,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_timber": {
			Name:      "drawbridge_timber",
			BaseColor: math3d.Vec4{X: timberCol[0], Y: timberCol[1], Z: timberCol[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.78,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_timber_dark": {
			Name:      "drawbridge_timber_dark",
			BaseColor: math3d.Vec4{X: darkTimberCol[0], Y: darkTimberCol[1], Z: darkTimberCol[2], W: 1.0},
			Metallic:  0.0,
			Roughness: 0.74,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_iron": {
			Name:      "drawbridge_iron",
			BaseColor: math3d.Vec4{X: ironCol[0], Y: ironCol[1], Z: ironCol[2], W: 1.0},
			Metallic:  0.86,
			Roughness: 0.42,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_brass": {
			Name:      "drawbridge_brass",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.56, Z: 0.24, W: 1.0},
			Metallic:  0.88,
			Roughness: 0.34,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		"drawbridge_flame": {
			Name:      "drawbridge_flame",
			BaseColor: math3d.Vec4{X: flameCol[0], Y: flameCol[1], Z: flameCol[2], W: 1.0},
			Emissive:  math3d.Vec3{X: flameCol[0] * 2.4, Y: flameCol[1] * 2.2, Z: flameCol[2] * 1.8},
			Metallic:  0.0,
			Roughness: 0.25,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
	}
}

func mdwbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mdwbBuild(opts mdwbOptions) (*scenemodel.Built, mdwbReport, error) {
	rng := mdwbNewRNG(opts.Seed)
	rig := mdwbNewRig()

	switch opts.Style {
	case "castle":
		mdwbBuildCastle(rig, opts, rng)
	case "bascule":
		mdwbBuildBascule(rig, opts, rng)
	case "dungeon":
		mdwbBuildDungeon(rig, opts, rng)
	default:
		return nil, mdwbReport{}, fmt.Errorf("gen mesh drawbridge: unknown style %q", opts.Style)
	}

	// Ground cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mdwbReport{}, errors.New("gen mesh drawbridge: generated empty mesh")
	}
	if math.Abs(minY) > 1e-9 {
		for _, sub := range rig.all() {
			for i := range sub.positions {
				sub.positions[i].Y = float32(float64(sub.positions[i].Y) - minY)
			}
		}
	}

	mats := mdwbBuildMaterials(opts.Style)
	type mdwbSlot struct {
		name string
		sub  *mdwbSubmesh
	}
	slots := []mdwbSlot{
		{"drawbridge_stone", rig.stone},
		{"drawbridge_stone_trim", rig.stoneTrim},
		{"drawbridge_timber", rig.timber},
		{"drawbridge_timber_dark", rig.timberDark},
		{"drawbridge_iron", rig.iron},
		{"drawbridge_brass", rig.brass},
		{"drawbridge_flame", rig.flame},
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

	nodeName := "drawbridge_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mdwbReport{}, fmt.Errorf("gen mesh drawbridge: build scene graph: %w", err)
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

	rep := mdwbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Angle:     opts.Angle,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdwbCleanVec3(bMin),
		BoundsMax: mdwbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdwbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdrawbridge-*.glb")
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

func mdwbWriteGLB(outPath string, opts mdwbOptions) (mdwbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdwbReport{}, errors.New("gen mesh drawbridge: output path is required")
	}

	built, rep, err := mdwbBuild(opts)
	if err != nil {
		return mdwbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdwbReport{}, fmt.Errorf("gen mesh drawbridge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdwbReport{}, fmt.Errorf("gen mesh drawbridge: mkdir: %w", err)
	}
	if err := mdwbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdwbReport{}, fmt.Errorf("gen mesh drawbridge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
