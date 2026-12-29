package meshpe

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mpdtDefaultStyle  = "axe"
	mpdtDefaultWidth  = 3.6
	mpdtDefaultDepth  = 1.8
	mpdtDefaultHeight = 4.4
	mpdtDefaultSwing  = 12.0
	mpdtDefaultSeed   = int64(1)

	mpdtMinSwing = -75.0
	mpdtMaxSwing = 75.0
)

var MeshpendulumtrapCommand = &clikit.Command{
	Name:    "meshpendulumtrap",
	Summary: "Generate procedural dungeon swinging pendulum trap GLBs (axe, scythe, flail)",
	Define:  mpdtDefine,
}

type mpdtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Swing  float64
	Seed   int64
}

type mpdtReport struct {
	Output string  `json:"output"`
	Style  string  `json:"style"`
	Width  float64 `json:"width"`
	Depth  float64 `json:"depth"`
	Height float64 `json:"height"`
	Swing  float64 `json:"swing"`
	// ClearSwing is how far, in degrees, the pendulum swings to the side of Swing without reaching into the frame.
	ClearSwing float64    `json:"clear_swing"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"bounds_min"`
	BoundsMax  [3]float64 `json:"bounds_max"`
}

type mpdtResult struct {
	clikit.Result
	mpdtReport
}

func mpdtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		swing   float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpdtDefaultStyle, "pendulum trap `style`: axe, scythe, or flail")
	fs.Float64Var(&width, "width", mpdtDefaultWidth, "overall corridor archway span `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mpdtDefaultDepth, "overall trap corridor `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mpdtDefaultHeight, "overall trap structure `height` in meters (> 0)")
	fs.Float64Var(&swing, "swing", mpdtDefaultSwing, "pendulum swing pose `degrees` (-75..75); the pendulum clears the frame at the default and reaches into it further out, which a warning tells")
	fs.Int64Var(&seed, "seed", mpdtDefaultSeed, "deterministic PRNG `seed` for masonry and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pendulumtrap takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pendulumtrap needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "axe", "scythe", "flail":
		default:
			return clikit.Usagef("-style must be axe, scythe, or flail, got %q", style)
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
		if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < mpdtMinSwing || swing > mpdtMaxSwing {
			return clikit.Usagef("-swing must be finite and in [%.0f, %.0f], got %v", mpdtMinSwing, mpdtMaxSwing, swing)
		}

		opts := mpdtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Swing:  swing,
			Seed:   seed,
		}

		rep, err := mpdtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpdtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpendulumtrap"},
			mpdtReport: rep,
		}
		if math.Abs(swing) > rep.ClearSwing {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				File:     rep.Output,
				Severity: diag.Warning,
				Code:     diag.CodePartsIntersect,
				Stage:    diag.StageMesh,
				Message:  fmt.Sprintf("at -swing %g the pendulum reaches into the frame, which is %g m wide", swing, width),
				Fix:      fmt.Sprintf("swing it at most %g degrees to that side, or pass a larger -width", rep.ClearSwing),
			})
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, swing=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Swing, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mpdtRNG provides deterministic pseudo-random numbers without touching global state.
type mpdtRNG struct {
	state uint64
}

func mpdtNewRNG(seed int64) *mpdtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpdtRNG{state: s}
}

func (r *mpdtRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpdtRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mpdtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mpdtVec3 struct {
	x, y, z float64
}

func mpdtAdd(a, b mpdtVec3) mpdtVec3           { return mpdtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mpdtSub(a, b mpdtVec3) mpdtVec3           { return mpdtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mpdtScale(a mpdtVec3, s float64) mpdtVec3 { return mpdtVec3{a.x * s, a.y * s, a.z * s} }
func mpdtDot(a, b mpdtVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mpdtCross(a, b mpdtVec3) mpdtVec3 {
	return mpdtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpdtLen(a mpdtVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mpdtNorm(a mpdtVec3) mpdtVec3 {
	l := mpdtLen(a)
	if l < 1e-12 {
		return mpdtVec3{0, 1, 0}
	}
	return mpdtVec3{a.x / l, a.y / l, a.z / l}
}

func mpdtOrthonormalBasis(axis mpdtVec3) (mpdtVec3, mpdtVec3, mpdtVec3) {
	w := mpdtNorm(axis)
	ref := mpdtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpdtVec3{1, 0, 0}
	}
	u := mpdtNorm(mpdtCross(ref, w))
	v := mpdtCross(w, u)
	return u, v, w
}

type mpdtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mpdtSubmesh) addVertex(p, n mpdtVec3, u, v float64) uint32 {
	nn := mpdtNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mpdtSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mpdtSubmesh) addQuadFlat(p0, p1, p2, p3 mpdtVec3, uScale, vScale float64) {
	n := mpdtCross(mpdtSub(p1, p0), mpdtSub(p2, p0))
	if mpdtLen(n) < 1e-12 {
		return
	}
	nn := mpdtNorm(n)
	du := mpdtLen(mpdtSub(p1, p0)) * uScale
	dv := mpdtLen(mpdtSub(p3, p0)) * vScale
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, du, 0)
	i2 := s.addVertex(p2, nn, du, dv)
	i3 := s.addVertex(p3, nn, 0, dv)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mpdtSubmesh) addTriFlat(p0, p1, p2 mpdtVec3, uvScale float64) {
	n := mpdtCross(mpdtSub(p1, p0), mpdtSub(p2, p0))
	if mpdtLen(n) < 1e-12 {
		return
	}
	nn := mpdtNorm(n)
	e1 := mpdtSub(p1, p0)
	e2 := mpdtSub(p2, p0)
	uAxis := mpdtNorm(e1)
	vAxis := mpdtNorm(mpdtCross(nn, uAxis))
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, mpdtDot(e1, uAxis)*uvScale, mpdtDot(e1, vAxis)*uvScale)
	i2 := s.addVertex(p2, nn, mpdtDot(e2, uAxis)*uvScale, mpdtDot(e2, vAxis)*uvScale)
	s.addTri(i0, i1, i2)
}

// addBox adds an axis-aligned box with outward normals and box-projected UVs.
func (s *mpdtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(mpdtVec3{cx, cy, cz}, mpdtVec3{1, 0, 0}, mpdtVec3{0, 1, 0}, mpdtVec3{0, 0, 1}, sx, sy, sz)
}

// addOrientedBox adds a box defined by center, orthonormal axes (ax, ay, az), and full dimensions (sx, sy, sz).
func (s *mpdtSubmesh) addOrientedBox(c, ax, ay, az mpdtVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(dx, dy, dz float64) mpdtVec3 {
		return mpdtAdd(c, mpdtAdd(mpdtScale(ax, dx), mpdtAdd(mpdtScale(ay, dy), mpdtScale(az, dz))))
	}
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(+hx, -hy, -hz)
	c110 := pt(+hx, +hy, -hz)
	c010 := pt(-hx, +hy, -hz)
	c001 := pt(-hx, -hy, +hz)
	c101 := pt(+hx, -hy, +hz)
	c111 := pt(+hx, +hy, +hz)
	c011 := pt(-hx, +hy, +hz)

	// +Z, -Z, +X, -X, +Y, -Y faces (CCW outward).
	s.addQuadFlat(c001, c101, c111, c011, 1, 1)
	s.addQuadFlat(c100, c000, c010, c110, 1, 1)
	s.addQuadFlat(c101, c100, c110, c111, 1, 1)
	s.addQuadFlat(c000, c001, c011, c010, 1, 1)
	s.addQuadFlat(c011, c111, c110, c010, 1, 1)
	s.addQuadFlat(c000, c100, c101, c001, 1, 1)
}

// addFrustum adds a smooth cylinder/frustum/cone from p0 (radius r0) to p1 (radius r1).
func (s *mpdtSubmesh) addFrustum(p0, p1 mpdtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mpdtSub(p1, p0)
	length := mpdtLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	u, v, w := mpdtOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	// Side wall.
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mpdtAdd(mpdtScale(u, ca), mpdtScale(v, sa))
		n := mpdtNorm(mpdtAdd(radial, mpdtScale(w, slope)))

		v0 := mpdtAdd(p0, mpdtScale(radial, r0))
		v1 := mpdtAdd(p1, mpdtScale(radial, r1))
		s.addVertex(v0, n, t, 0)
		s.addVertex(v1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		if r0 > 1e-7 {
			s.addTri(i0, i2, i1)
		}
		if r1 > 1e-7 {
			s.addTri(i2, i3, i1)
		}
	}

	// Bottom cap (facing -w).
	if cap0 && r0 > 1e-7 {
		negW := mpdtScale(w, -1)
		centerIdx := s.addVertex(p0, negW, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpdtAdd(mpdtScale(u, ca), mpdtScale(v, sa))
			s.addVertex(mpdtAdd(p0, mpdtScale(radial, r0)), negW, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	// Top cap (facing +w).
	if cap1 && r1 > 1e-7 {
		centerIdx := s.addVertex(p1, w, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpdtAdd(mpdtScale(u, ca), mpdtScale(v, sa))
			s.addVertex(mpdtAdd(p1, mpdtScale(radial, r1)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// addSphere adds a UV sphere centered at c with radius r.
func (s *mpdtSubmesh) addSphere(c mpdtVec3, r float64, stacks, slices int) {
	if r <= 1e-7 || stacks < 3 || slices < 4 {
		return
	}
	base := uint32(len(s.positions))
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := mpdtVec3{sp * ct, cp, sp * st}
			p := mpdtAdd(c, mpdtScale(n, r))
			s.addVertex(p, n, u, v)
		}
	}
	stride := uint32(slices + 1)
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if i > 0 {
				s.addTri(i0, i1, i2)
			}
			if i < stacks-1 {
				s.addTri(i1, i3, i2)
			}
		}
	}
}

// addTorus adds a torus centered at c with normal axis, major radius R, minor radius r.
func (s *mpdtSubmesh) addTorus(c, axis mpdtVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majSegs < 6 || minSegs < 4 {
		return
	}
	u, v, w := mpdtOrthonormalBasis(axis)
	base := uint32(len(s.positions))
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		a := tu * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mpdtAdd(mpdtScale(u, ca), mpdtScale(v, sa))
		ringCenter := mpdtAdd(c, mpdtScale(radDir, majorR))
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mpdtAdd(mpdtScale(radDir, cb), mpdtScale(w, sb))
			p := mpdtAdd(ringCenter, mpdtScale(n, minorR))
			s.addVertex(p, n, tu, tv)
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.addTri(i0, i2, i1)
			s.addTri(i1, i2, i3)
		}
	}
}

// addChainLink adds an elongated oval/stadium link centered at c, elongated along dir, lying in plane (dir, perp).
func (s *mpdtSubmesh) addChainLink(c, dir, perp mpdtVec3, linkLen, linkWidth, wireR float64, segs int) {
	d := mpdtNorm(dir)
	p := mpdtNorm(perp)
	nAxis := mpdtNorm(mpdtCross(d, p))
	straight := math.Max(0, linkLen-linkWidth) * 0.5
	endR := linkWidth * 0.5

	// Build a closed loop of centerline points around the stadium curve.
	arcSegs := segs / 2
	if arcSegs < 4 {
		arcSegs = 4
	}
	ringPts := make([]mpdtVec3, 0, arcSegs*2+2)
	// Top semicircle (around +straight*d).
	for i := 0; i <= arcSegs; i++ {
		ang := float64(i) / float64(arcSegs) * math.Pi
		pt := mpdtAdd(c, mpdtAdd(mpdtScale(d, straight+endR*math.Sin(ang)), mpdtScale(p, endR*math.Cos(ang))))
		ringPts = append(ringPts, pt)
	}
	// Bottom semicircle (around -straight*d).
	for i := 0; i <= arcSegs; i++ {
		ang := math.Pi + float64(i)/float64(arcSegs)*math.Pi
		pt := mpdtAdd(c, mpdtAdd(mpdtScale(d, -straight+endR*math.Sin(ang)), mpdtScale(p, endR*math.Cos(ang))))
		ringPts = append(ringPts, pt)
	}

	tubeSegs := 8
	nPts := len(ringPts)
	base := uint32(len(s.positions))
	for i := 0; i <= nPts; i++ {
		cur := ringPts[i%nPts]
		prev := ringPts[(i-1+nPts)%nPts]
		next := ringPts[(i+1)%nPts]
		tang := mpdtNorm(mpdtSub(next, prev))
		out := mpdtNorm(mpdtCross(tang, nAxis))
		tu := float64(i) / float64(nPts)
		for j := 0; j <= tubeSegs; j++ {
			tv := float64(j) / float64(tubeSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			norm := mpdtAdd(mpdtScale(out, cb), mpdtScale(nAxis, sb))
			pos := mpdtAdd(cur, mpdtScale(norm, wireR))
			s.addVertex(pos, norm, tu, tv)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < nPts; i++ {
		for j := 0; j < tubeSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			s.addTri(i0, i2, i1)
			s.addTri(i1, i2, i3)
		}
	}
}

// addGear builds a toothed cogwheel centered at c with axle along axis.
func (s *mpdtSubmesh) addGear(c, axis mpdtVec3, pitchR, thickness float64, teeth int) {
	u, v, w := mpdtOrthonormalBasis(axis)
	p0 := mpdtAdd(c, mpdtScale(w, -thickness*0.5))
	p1 := mpdtAdd(c, mpdtScale(w, +thickness*0.5))
	s.addFrustum(p0, p1, pitchR*0.86, pitchR*0.86, teeth*2, true, true)
	// Raised central boss hub.
	hub0 := mpdtAdd(c, mpdtScale(w, -thickness*0.75))
	hub1 := mpdtAdd(c, mpdtScale(w, +thickness*0.75))
	s.addFrustum(hub0, hub1, pitchR*0.34, pitchR*0.34, 14, true, true)
	// Extruded gear teeth around rim.
	toothH := pitchR * 0.22
	toothW := (2 * math.Pi * pitchR / float64(teeth)) * 0.46
	for i := 0; i < teeth; i++ {
		ang := float64(i) / float64(teeth) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mpdtAdd(mpdtScale(u, ca), mpdtScale(v, sa))
		tan := mpdtAdd(mpdtScale(u, -sa), mpdtScale(v, ca))
		tc := mpdtAdd(c, mpdtScale(rad, pitchR*0.84+toothH*0.42))
		s.addOrientedBox(tc, rad, tan, w, toothH, toothW, thickness*0.92)
	}
}

// addTaperedBladeArc extrudes a double-beveled curved blade between inner and outer arc curves in the XY plane
// centered at zCenter, tapering from thick spine (innerHalfZ) to sharp honed edge (outerHalfZ).
func (s *mpdtSubmesh) addTaperedBladeArc(innerPts, outerPts []mpdtVec3, zCenter, innerHalfZ, outerHalfZ float64) {
	n := len(innerPts)
	if n < 2 || len(outerPts) != n {
		return
	}
	for i := 0; i < n-1; i++ {
		in0F := mpdtVec3{innerPts[i].x, innerPts[i].y, zCenter + innerHalfZ}
		in1F := mpdtVec3{innerPts[i+1].x, innerPts[i+1].y, zCenter + innerHalfZ}
		out0F := mpdtVec3{outerPts[i].x, outerPts[i].y, zCenter + outerHalfZ}
		out1F := mpdtVec3{outerPts[i+1].x, outerPts[i+1].y, zCenter + outerHalfZ}

		in0B := mpdtVec3{innerPts[i].x, innerPts[i].y, zCenter - innerHalfZ}
		in1B := mpdtVec3{innerPts[i+1].x, innerPts[i+1].y, zCenter - innerHalfZ}
		out0B := mpdtVec3{outerPts[i].x, outerPts[i].y, zCenter - outerHalfZ}
		out1B := mpdtVec3{outerPts[i+1].x, outerPts[i+1].y, zCenter - outerHalfZ}

		// Ensure front face normal points roughly +Z, back face -Z.
		testN := mpdtCross(mpdtSub(out0F, in0F), mpdtSub(out1F, in0F))
		if testN.z >= 0 {
			s.addQuadFlat(in0F, out0F, out1F, in1F, 1, 1)
			s.addQuadFlat(in1B, out1B, out0B, in0B, 1, 1)
			s.addQuadFlat(out0B, out1B, out1F, out0F, 1, 1)
			s.addQuadFlat(in0F, in1F, in1B, in0B, 1, 1)
		} else {
			s.addQuadFlat(in1F, out1F, out0F, in0F, 1, 1)
			s.addQuadFlat(in0B, out0B, out1B, in1B, 1, 1)
			s.addQuadFlat(out0F, out1F, out1B, out0B, 1, 1)
			s.addQuadFlat(in0B, in1B, in1F, in0F, 1, 1)
		}
	}
	// End caps at i=0 and i=n-1.
	capEnd := func(inP, outP mpdtVec3, flip bool) {
		inF := mpdtVec3{inP.x, inP.y, zCenter + innerHalfZ}
		inB := mpdtVec3{inP.x, inP.y, zCenter - innerHalfZ}
		outF := mpdtVec3{outP.x, outP.y, zCenter + outerHalfZ}
		outB := mpdtVec3{outP.x, outP.y, zCenter - outerHalfZ}
		if flip {
			s.addQuadFlat(inB, outB, outF, inF, 1, 1)
		} else {
			s.addQuadFlat(inF, outF, outB, inB, 1, 1)
		}
	}
	testN := mpdtCross(mpdtSub(outerPts[0], innerPts[0]), mpdtSub(outerPts[1], innerPts[0]))
	capEnd(innerPts[0], outerPts[0], testN.z < 0)
	capEnd(innerPts[n-1], outerPts[n-1], testN.z >= 0)
}

type mpdtMeshSet struct {
	stone  mpdtSubmesh
	iron   mpdtSubmesh
	steel  mpdtSubmesh
	bronze mpdtSubmesh
	timber mpdtSubmesh
}

type mpdtMark struct {
	stone  int
	iron   int
	steel  int
	bronze int
	timber int
}

func (m *mpdtMeshSet) mark() mpdtMark {
	return mpdtMark{
		stone:  len(m.stone.positions),
		iron:   len(m.iron.positions),
		steel:  len(m.steel.positions),
		bronze: len(m.bronze.positions),
		timber: len(m.timber.positions),
	}
}

// swingXYFromMark swings the pendulum added after mk around pivot (0, pivotY) and returns how many degrees it swings to that side before it reaches past x = reach on either side, below the pivot.
func (m *mpdtMeshSet) swingXYFromMark(mk mpdtMark, pivotY, degrees, reach float64) (clear float64) {
	starts := []int{mk.stone, mk.iron, mk.steel, mk.bronze, mk.timber}
	sign := math.Copysign(1, degrees)
	fits := func(deg float64) bool {
		sa, ca := math.Sincos(sign * deg * math.Pi / 180)
		for i, s := range m.allSubmeshes() {
			for _, p := range s.positions[starts[i]:] {
				dx, dy := float64(p.X), float64(p.Y)-pivotY
				if dy < 0 && math.Abs(dx*ca-dy*sa) > reach {
					return false
				}
			}
		}
		return true
	}
	for clear < mpdtMaxSwing && fits(clear+0.5) {
		clear += 0.5
	}
	m.rotateXYFromMark(mk, pivotY, degrees*math.Pi/180)
	return clear
}

// mpdtShaftFor shortens a pendulum's shaft so that at the default swing its head, which spans head to each side and hangs drop below the shaft's end, stays within x = reach.
func mpdtShaftFor(shaft, head, drop, reach float64) float64 {
	sa, ca := math.Sincos(mpdtDefaultSwing * math.Pi / 180)
	return math.Min(shaft, (reach-head*ca)/sa-drop)
}

// rotateXYFromMark rotates all vertices and normals added after mk around pivot (0, pivotY) in the XY plane.
func (m *mpdtMeshSet) rotateXYFromMark(mk mpdtMark, pivotY, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	rotSub := func(s *mpdtSubmesh, start int) {
		for i := start; i < len(s.positions); i++ {
			p := s.positions[i]
			dx := float64(p.X)
			dy := float64(p.Y) - pivotY
			s.positions[i] = math3d.Vec3{
				X: float32(dx*ca - dy*sa),
				Y: float32(pivotY + dx*sa + dy*ca),
				Z: p.Z,
			}
			n := s.normals[i]
			nx, ny := float64(n.X), float64(n.Y)
			s.normals[i] = math3d.Vec3{
				X: float32(nx*ca - ny*sa),
				Y: float32(nx*sa + ny*ca),
				Z: n.Z,
			}
		}
	}
	rotSub(&m.stone, mk.stone)
	rotSub(&m.iron, mk.iron)
	rotSub(&m.steel, mk.steel)
	rotSub(&m.bronze, mk.bronze)
	rotSub(&m.timber, mk.timber)
}

func (m *mpdtMeshSet) allSubmeshes() []*mpdtSubmesh {
	return []*mpdtSubmesh{&m.stone, &m.iron, &m.steel, &m.bronze, &m.timber}
}

func (m *mpdtMeshSet) groundToZero() {
	minY := math.Inf(1)
	for _, s := range m.allSubmeshes() {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range m.allSubmeshes() {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// mpdtBuildAxeTrap builds the classic dungeon stone archway with a swinging crescent double-bladed battleaxe,
// bronze gear drive housing, counterweights, ceiling slot track, and floor pressure trigger plate.
func mpdtBuildAxeTrap(ms *mpdtMeshSet, opts mpdtOptions, rng *mpdtRNG) (clearSwing float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	floorH := math.Min(0.16, H*0.04)
	pierW := W * 0.20
	innerSpan := W - 2*pierW
	archSpringY := H * 0.62
	archRadius := innerSpan * 0.5
	archCrownY := math.Min(H*0.88, archSpringY+archRadius)
	effectiveArchR := archCrownY - archSpringY
	pivotY := archCrownY - math.Min(0.18, effectiveArchR*0.18)

	// 1. Flagstone corridor floor with recessed blade-sweep channel and pressure trigger plate.
	ms.stone.addBox(0, floorH*0.5, 0, W, floorH, D)
	// Raised flagstone curb slabs flanking the central blade slot.
	slotW := math.Min(0.24, D*0.16)
	curbD := (D - slotW) * 0.5
	if curbD > 0.08 {
		for _, sz := range []float64{-1, 1} {
			cz := sz * (slotW*0.5 + curbD*0.5)
			tiles := 4
			tileW := innerSpan / float64(tiles)
			for i := 0; i < tiles; i++ {
				tx := -innerSpan*0.5 + (float64(i)+0.5)*tileW
				jitter := rng.rangeF(-0.008, 0.008)
				ms.stone.addBox(tx, floorH+0.025+jitter*0.5, cz, tileW*0.95, 0.05, curbD*0.94)
			}
		}
	}
	// Iron blade-sweep slot liners in the floor.
	for _, sz := range []float64{-1, 1} {
		ms.iron.addBox(0, floorH+0.02, sz*(slotW*0.5+0.02), innerSpan*0.96, 0.04, 0.04)
	}

	// Floor pressure trigger plate offset slightly in front of the blade path (+Z).
	trigZ := math.Min(D*0.30, slotW*0.5+curbD*0.52)
	trigW := innerSpan * 0.44
	trigD := math.Min(0.42, curbD*0.68)
	if trigD > 0.08 {
		// Outer bronze pressure frame.
		ms.bronze.addBox(0, floorH+0.055, trigZ, trigW+0.08, 0.03, trigD+0.08)
		// Slightly raised iron tread plate.
		ms.iron.addBox(0, floorH+0.072, trigZ, trigW, 0.028, trigD)
		// Tread ribs across pressure plate.
		for i := -2; i <= 2; i++ {
			rx := float64(i) * (trigW * 0.17)
			ms.bronze.addBox(rx, floorH+0.088, trigZ, 0.03, 0.014, trigD*0.82)
		}
		// Corner rivets.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.iron.addSphere(mpdtVec3{sx * trigW * 0.44, floorH + 0.088, trigZ + sz*trigD*0.40}, 0.018, 6, 8)
			}
		}
	}

	// 2. Left and right stepped stone piers with ashlar courses and iron reinforcing straps.
	for _, side := range []float64{-1, 1} {
		px := side * (innerSpan*0.5 + pierW*0.5)
		// Wide stepped plinth base.
		ms.stone.addBox(px, floorH+0.14, 0, pierW*1.16, 0.28, D*1.04)
		ms.stone.addBox(px, floorH+0.34, 0, pierW*1.06, 0.14, D*0.98)

		// Ashlar stone courses up to arch spring line.
		courseStart := floorH + 0.41
		courseSpan := archSpringY - courseStart
		courses := 6
		courseH := courseSpan / float64(courses)
		for c := 0; c < courses; c++ {
			cy := courseStart + (float64(c)+0.5)*courseH
			jw := rng.rangeF(-0.015, 0.015) * pierW
			jd := rng.rangeF(-0.015, 0.015) * D
			ms.stone.addBox(px, cy, 0, pierW*0.96+jw, courseH*0.96, D*0.92+jd)
		}

		// Moulded stone impost capital at spring line.
		ms.stone.addBox(px, archSpringY+0.06, 0, pierW*1.14, 0.12, D*1.02)

		// Iron structural reinforcing bands with corner rivets on the piers.
		for _, frac := range []float64{0.34, 0.72} {
			by := courseStart + courseSpan*frac
			ms.iron.addBox(px, by, 0, pierW*1.02, 0.075, D*0.97)
			for _, sz := range []float64{-1, 1} {
				for _, bx := range []float64{-0.32, 0.32} {
					ms.iron.addSphere(mpdtVec3{px + bx*pierW, by, sz * D * 0.495}, 0.024, 6, 8)
				}
			}
		}

		// Upper spandrel masonry piers flanking the arch up to top cornice.
		spandrelH := H - archSpringY - 0.22
		if spandrelH > 0.1 {
			ms.stone.addBox(px, archSpringY+0.12+spandrelH*0.5, 0, pierW*0.98, spandrelH, D*0.92)
		}
	}

	// 3. Voussoir stone arch with proud carved keystone and recessed ceiling slot track.
	voussoirs := 11
	archThick := math.Min(0.42, (H-archCrownY)*0.85+0.18)
	// Two arch rings (front +Z and back -Z) leaving a central ceiling slot track for the pendulum shaft.
	slotTrackW := math.Min(0.28, D*0.22)
	ringD := (D*0.90 - slotTrackW) * 0.5
	for _, sz := range []float64{-1, 1} {
		rz := sz * (slotTrackW*0.5 + ringD*0.5)
		for i := 0; i < voussoirs; i++ {
			t0 := float64(i) / float64(voussoirs)
			t1 := float64(i+1) / float64(voussoirs)
			tm := (t0 + t1) * 0.5
			ang := math.Pi * (1.0 - tm) // pi (left) to 0 (right)
			ca, sa := math.Cos(ang), math.Sin(ang)

			isKeystone := i == voussoirs/2
			rMid := effectiveArchR + archThick*0.48
			vH := archThick * 0.96
			vD := ringD
			if isKeystone {
				vH *= 1.24
				vD *= 1.12
				rMid += archThick * 0.08
			}
			chord := (math.Pi / float64(voussoirs)) * (effectiveArchR + archThick*0.55) * 0.96
			vc := mpdtVec3{ca * rMid, archSpringY + sa*rMid, rz}
			radAxis := mpdtVec3{ca, sa, 0}
			tanAxis := mpdtVec3{-sa, ca, 0}
			ms.stone.addOrientedBox(vc, radAxis, tanAxis, mpdtVec3{0, 0, 1}, vH, chord, vD)
		}
	}

	// Top lintel entablature cornice spanning the archway.
	lintelH := math.Max(0.20, H-archCrownY-archThick*0.45)
	if lintelH > 0.36 {
		lintelH = 0.36
	}
	ms.stone.addBox(0, H-lintelH*0.5, 0, W*1.06, lintelH, D*1.04)
	// Ceiling slot track iron guide rails along the soffit.
	for _, sz := range []float64{-1, 1} {
		ms.iron.addBox(0, archCrownY+0.06, sz*(slotTrackW*0.5+0.03), innerSpan*0.86, 0.08, 0.05)
	}

	// 4. Pivot axle, bearing blocks, and bronze gear drive housing.
	axleHalfZ := D * 0.54
	ms.iron.addFrustum(mpdtVec3{0, pivotY, -axleHalfZ}, mpdtVec3{0, pivotY, axleHalfZ}, 0.085, 0.085, 16, true, true)
	// Front & back pillow-block bearing brackets.
	for _, sz := range []float64{-1, 1} {
		bz := sz * (D * 0.46)
		ms.iron.addBox(0, pivotY+0.06, bz, 0.34, 0.30, 0.14)
		ms.bronze.addFrustum(mpdtVec3{0, pivotY, bz - sz*0.08}, mpdtVec3{0, pivotY, bz + sz*0.08}, 0.125, 0.125, 16, true, true)
	}
	// Bronze gear drive housing on the front/upper-right of the arch.
	gearZ := D*0.50 + 0.06
	mainGearR := math.Min(0.32, archThick*0.78)
	ms.bronze.addGear(mpdtVec3{0, pivotY, gearZ}, mpdtVec3{0, 0, 1}, mainGearR, 0.08, 14)
	// Secondary meshing drive pinion to the right of the main gear.
	pinionR := mainGearR * 0.62
	pinionC := mpdtVec3{mainGearR + pinionR*0.88, pivotY + mainGearR*0.32, gearZ}
	ms.bronze.addGear(pinionC, mpdtVec3{0, 0, 1}, pinionR, 0.08, 10)
	ms.iron.addFrustum(mpdtVec3{pinionC.x, pinionC.y, gearZ - 0.14}, mpdtVec3{pinionC.x, pinionC.y, gearZ + 0.09}, 0.045, 0.045, 12, true, true)
	// Mirror smaller idler gear on the back face.
	ms.bronze.addGear(mpdtVec3{0, pivotY, -gearZ}, mpdtVec3{0, 0, 1}, mainGearR*0.82, 0.07, 12)

	// 5. Swinging Double-Bladed Crescent Battleaxe Pendulum (rotated by opts.Swing around (0, pivotY)).
	pendMark := ms.mark()
	clearanceY := floorH + 0.24
	shaftLen := pivotY - clearanceY - 0.26
	if shaftLen < 0.8 {
		shaftLen = 0.8
	}
	shaftR := math.Min(0.065, W*0.018)
	bladeSpan := math.Min(innerSpan*0.20, shaftLen*0.58)
	bladeH := math.Min(0.86, shaftLen*0.42)
	reach := innerSpan * 0.485
	shaftLen = mpdtShaftFor(shaftLen, shaftR*1.5+bladeSpan, bladeH*0.46, reach)
	axeCenterY := pivotY - shaftLen

	// Upper counterweight extension above pivot.
	cwTopY := math.Min(H-0.08, pivotY+0.55)
	ms.iron.addFrustum(mpdtVec3{0, pivotY, 0}, mpdtVec3{0, cwTopY, 0}, shaftR*1.1, shaftR*0.95, 12, true, true)
	ms.bronze.addFrustum(mpdtVec3{0, cwTopY - 0.22, 0}, mpdtVec3{0, cwTopY - 0.02, 0}, shaftR*2.5, shaftR*2.5, 16, true, true)
	ms.iron.addSphere(mpdtVec3{0, cwTopY, 0}, shaftR*1.4, 8, 12)

	// Pivot hub collar.
	ms.iron.addFrustum(mpdtVec3{0, pivotY, -slotTrackW * 0.42}, mpdtVec3{0, pivotY, slotTrackW * 0.42}, shaftR*2.2, shaftR*2.2, 16, true, true)

	// Main forged iron pendulum shaft with decorative collar rings.
	ms.iron.addFrustum(mpdtVec3{0, axeCenterY - 0.12, 0}, mpdtVec3{0, pivotY, 0}, shaftR*0.95, shaftR*1.12, 14, true, true)
	for _, frac := range []float64{0.25, 0.55, 0.82} {
		ry := axeCenterY + shaftLen*frac
		ms.bronze.addTorus(mpdtVec3{0, ry, 0}, mpdtVec3{0, 1, 0}, shaftR*1.28, shaftR*0.30, 16, 8)
	}

	// Central axe head socket & mounting straps.
	ms.iron.addBox(0, axeCenterY, 0, shaftR*3.4, bladeH*0.52, shaftR*2.6)
	// Bottom finial spike below axe socket.
	ms.iron.addFrustum(mpdtVec3{0, axeCenterY - bladeH*0.26, 0}, mpdtVec3{0, axeCenterY - bladeH*0.42, 0}, shaftR*1.2, 0.008, 10, true, false)
	// Rivets on axe head socket.
	for _, sy := range []float64{-0.14, 0.0, 0.14} {
		for _, sz := range []float64{-1, 1} {
			ms.bronze.addSphere(mpdtVec3{0, axeCenterY + sy*bladeH, sz * shaftR * 1.35}, 0.022, 6, 8)
		}
	}

	// Twin crescent battleaxe blades (left and right of shaft).
	segs := 14
	for _, side := range []float64{-1, 1} {
		innerPts := make([]mpdtVec3, segs+1)
		midPts := make([]mpdtVec3, segs+1)
		outerPts := make([]mpdtVec3, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i)/float64(segs)*2.0 - 1.0 // -1 (bottom horn) to +1 (top horn)
			ang := t * 0.92
			// Inner spine attaches near the shaft, flaring outward near the tips.
			inX := side * (shaftR*1.5 + bladeSpan*0.18*t*t)
			inY := axeCenterY + bladeH*0.30*t
			// Mid-blade transition from dark forged iron body to honed steel cutting bevel.
			midX := side * (shaftR*1.5 + bladeSpan*0.74*math.Cos(ang*0.55))
			midY := axeCenterY + bladeH*0.50*math.Sin(ang)
			// Sweeping curved crescent cutting edge.
			outX := side * (shaftR*1.5 + bladeSpan*math.Cos(ang*0.48))
			outY := axeCenterY + bladeH*0.58*math.Sin(ang)

			innerPts[i] = mpdtVec3{inX, inY, 0}
			midPts[i] = mpdtVec3{midX, midY, 0}
			outerPts[i] = mpdtVec3{outX, outY, 0}
		}
		// Forged iron axe body (inner -> mid).
		ms.iron.addTaperedBladeArc(innerPts, midPts, 0, shaftR*0.75, shaftR*0.34)
		// Honed steel beveled cutting edge (mid -> outer).
		ms.steel.addTaperedBladeArc(midPts, outerPts, 0, shaftR*0.34, 0.006)
	}

	return ms.swingXYFromMark(pendMark, pivotY, opts.Swing, innerSpan*0.5)
}

// mpdtBuildScytheTrap builds an ancient temple tomb twin-pendulum curved reaper-scythe corridor trap
// with stepped stone piers, carved skull/warning reliefs, chain-driven pivot hubs, and recessed floor slits.
func mpdtBuildScytheTrap(ms *mpdtMeshSet, opts mpdtOptions, rng *mpdtRNG) (clearSwing float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	floorH := math.Min(0.18, H*0.045)
	pierW := W * 0.19
	innerSpan := W - 2*pierW
	lintelH := H * 0.14
	pierTopY := H - lintelH
	pivotY := pierTopY - 0.16

	zOffsets := []float64{-D * 0.24, +D * 0.24}

	// 1. Stepped temple corridor floor with twin recessed blade slits and bronze warning thresholds.
	ms.stone.addBox(0, floorH*0.5, 0, W, floorH, D)
	slitW := math.Min(0.14, D*0.09)
	// Build raised stone deck strips between and outside the two blade slits.
	deckY := floorH + 0.025
	zEdges := []float64{
		-D * 0.5, zOffsets[0] - slitW*0.5,
		zOffsets[0] + slitW*0.5, zOffsets[1] - slitW*0.5,
		zOffsets[1] + slitW*0.5, D * 0.5,
	}
	for i := 0; i < len(zEdges); i += 2 {
		za, zb := zEdges[i], zEdges[i+1]
		if zb-za > 0.04 {
			ms.stone.addBox(0, deckY, (za+zb)*0.5, innerSpan*0.98, 0.05, (zb-za)*0.96)
		}
	}
	// Iron wear plates lining both floor slits.
	for _, zp := range zOffsets {
		for _, sz := range []float64{-1, 1} {
			ms.iron.addBox(0, floorH+0.028, zp+sz*(slitW*0.5+0.02), innerSpan*0.96, 0.045, 0.036)
		}
	}
	// Bronze warning threshold strips at corridor entry/exit with chevron teeth.
	for _, sz := range []float64{-1, 1} {
		tz := sz * (D*0.5 - 0.09)
		ms.bronze.addBox(0, floorH+0.055, tz, innerSpan*0.90, 0.02, 0.09)
		for i := -3; i <= 3; i++ {
			cx := float64(i) * (innerSpan * 0.11)
			ms.bronze.addOrientedBox(mpdtVec3{cx, floorH + 0.068, tz},
				mpdtVec3{0.707, 0, 0.707}, mpdtVec3{0, 1, 0}, mpdtVec3{-0.707, 0, 0.707},
				0.07, 0.014, 0.07)
		}
	}

	// 2. Stepped temple stone piers (4 piers: left/right x front/back) with carved skull/warning reliefs.
	pierD := D * 0.36
	for _, side := range []float64{-1, 1} {
		px := side * (innerSpan*0.5 + pierW*0.5)
		// Continuous side plinth.
		ms.stone.addBox(px, floorH+0.15, 0, pierW*1.16, 0.30, D*1.04)

		for _, zp := range zOffsets {
			// Stepped obelisk-like pier tiers.
			tiers := 4
			tierStart := floorH + 0.30
			tierSpan := pierTopY - tierStart
			tierH := tierSpan / float64(tiers)
			for t := 0; t < tiers; t++ {
				taper := 1.0 - float64(t)*0.05
				cy := tierStart + (float64(t)+0.5)*tierH
				jitter := rng.rangeF(-0.01, 0.01) * pierW
				ms.stone.addBox(px, cy, zp, pierW*taper+jitter, tierH*0.96, pierD*taper)
			}
			// Pier capital collar.
			ms.stone.addBox(px, pierTopY-0.06, zp, pierW*1.08, 0.12, pierD*1.08)

			// Carved skull/warning relief medallion on the corridor-facing inner pier face.
			faceX := px - side*(pierW*0.48)
			medY := floorH + (pierTopY-floorH)*0.52
			// Bronze medallion frame ring.
			ms.bronze.addFrustum(mpdtVec3{faceX - side*0.03, medY, zp}, mpdtVec3{faceX + side*0.03, medY, zp}, 0.20, 0.18, 12, true, true)
			// Stylized carved stone skull cranium & jaw relief inside medallion.
			ms.stone.addSphere(mpdtVec3{faceX - side*0.035, medY + 0.04, zp}, 0.095, 8, 10)
			ms.stone.addBox(faceX-side*0.04, medY-0.06, zp, 0.06, 0.08, 0.09)
			// Deep iron eye sockets for dramatic tomb warning contrast.
			for _, ez := range []float64{-0.038, 0.038} {
				ms.iron.addSphere(mpdtVec3{faceX - side*0.105, medY + 0.045, zp + ez}, 0.024, 6, 8)
			}
		}

		// Side tension pulley & vertical drive chain housing along inner-upper pier wall.
		pulleyX := px - side*(pierW*0.52)
		pulleyY := floorH + (pierTopY-floorH)*0.76
		for _, zp := range zOffsets {
			ms.bronze.addFrustum(mpdtVec3{pulleyX - side*0.04, pulleyY, zp}, mpdtVec3{pulleyX + side*0.04, pulleyY, zp}, 0.11, 0.11, 12, true, true)
			ms.iron.addFrustum(mpdtVec3{pulleyX - side*0.02, floorH + 0.30, zp}, mpdtVec3{pulleyX - side*0.02, pulleyY, zp}, 0.022, 0.022, 8, true, true)
		}
	}

	// 3. Temple lintel entablature & dentil cornice spanning the top.
	ms.stone.addBox(0, H-lintelH*0.5, 0, W*1.08, lintelH, D*1.06)
	ms.stone.addBox(0, H-0.05, 0, W*1.12, 0.10, D*1.10)
	// Dentil cornice blocks along front and back facades.
	dentils := 9
	for _, sz := range []float64{-1, 1} {
		dz := sz * (D*0.53 + 0.03)
		for i := 0; i < dentils; i++ {
			dx := -W*0.46 + float64(i)/float64(dentils-1)*(W*0.92)
			ms.stone.addBox(dx, H-lintelH+0.04, dz, W*0.055, 0.09, 0.08)
		}
	}

	// 4. Twin counter-swinging chain-driven pivot hubs and curved reaper-scythe pendulums.
	clearanceY := floorH + 0.24
	armLen := pivotY - clearanceY - 0.18
	if armLen < 0.85 {
		armLen = 0.85
	}
	scytheR := math.Min(innerSpan*0.27, armLen*0.58)
	armLen = mpdtShaftFor(armLen, scytheR, 0, innerSpan*0.485)
	clearSwing = mpdtMaxSwing

	for idx, zp := range zOffsets {
		// Overhead iron mounting beam & bronze sprocket hub.
		ms.iron.addBox(0, pivotY+0.09, zp, innerSpan*0.96, 0.10, 0.14)
		ms.bronze.addGear(mpdtVec3{0, pivotY, zp}, mpdtVec3{0, 0, 1}, 0.20, 0.09, 12)
		ms.iron.addFrustum(mpdtVec3{0, pivotY, zp - 0.14}, mpdtVec3{0, pivotY, zp + 0.14}, 0.065, 0.065, 14, true, true)

		// Diagonal drive chain rods from hub out to side tension pulleys.
		for _, side := range []float64{-1, 1} {
			pStart := mpdtVec3{side * 0.16, pivotY, zp}
			pEnd := mpdtVec3{side * (innerSpan*0.5 - 0.04), floorH + (pierTopY-floorH)*0.76, zp}
			ms.iron.addFrustum(pStart, pEnd, 0.02, 0.02, 8, true, true)
		}

		// Swinging scythe assembly (counter-phased: +swing for first, -swing for second).
		pendMark := ms.mark()
		dirSign := 1.0
		swingDeg := opts.Swing
		if idx == 1 {
			dirSign = -1.0
			swingDeg = -opts.Swing
		}

		// Counterweight finial above pivot.
		ms.iron.addFrustum(mpdtVec3{0, pivotY, zp}, mpdtVec3{0, pivotY + 0.34, zp}, 0.048, 0.036, 10, true, true)
		ms.bronze.addSphere(mpdtVec3{0, pivotY + 0.36, zp}, 0.085, 8, 12)

		// Tapered forged iron pendulum arm.
		tipY := pivotY - armLen
		ms.iron.addFrustum(mpdtVec3{0, tipY, zp}, mpdtVec3{0, pivotY, zp}, 0.042, 0.058, 12, true, true)
		ms.bronze.addTorus(mpdtVec3{0, tipY + armLen*0.35, zp}, mpdtVec3{0, 1, 0}, 0.068, 0.018, 14, 8)
		// Blade-socket collar at bottom of arm.
		ms.bronze.addBox(0, tipY+0.08, zp, 0.15, 0.18, 0.11)

		// Sweeping curved reaper-scythe blade curving across the corridor.
		bSegs := 16
		spinePts := make([]mpdtVec3, bSegs+1)
		midPts := make([]mpdtVec3, bSegs+1)
		edgePts := make([]mpdtVec3, bSegs+1)
		for i := 0; i <= bSegs; i++ {
			t := float64(i) / float64(bSegs) // 0 at socket, 1 at needle tip
			ang := -0.25 + t*1.45
			// Curve sweeps outward along dirSign*X and arches upward at the tip.
			sx := dirSign * scytheR * math.Sin(ang) * (0.20 + 0.85*t)
			sy := tipY + 0.08 + scytheR*0.42*(1.0-math.Cos(ang))
			bladeW := (0.24 * (1.0 - 0.78*t*t)) + 0.015
			// Inner concave cutting edge sits lower/inward from the spine.
			nx := -dirSign * math.Sin(ang*0.55)
			ny := -math.Cos(ang * 0.55)
			spinePts[i] = mpdtVec3{sx, sy, 0}
			midPts[i] = mpdtVec3{sx + nx*bladeW*0.48, sy + ny*bladeW*0.48, 0}
			edgePts[i] = mpdtVec3{sx + nx*bladeW, sy + ny*bladeW, 0}
		}
		// Dark forged iron scythe spine & back.
		ms.iron.addTaperedBladeArc(spinePts, midPts, zp, 0.032, 0.016)
		// Honed steel razor cutting edge.
		ms.steel.addTaperedBladeArc(midPts, edgePts, zp, 0.016, 0.004)

		clearSwing = math.Min(clearSwing, ms.swingXYFromMark(pendMark, pivotY, swingDeg, innerSpan*0.5))
	}
	return clearSwing
}

// mpdtBuildFlailTrap builds a medieval dungeon swinging spiked iron wrecking-ball / mace pendulum
// suspended on heavy forged link chains from an iron-braced timber & stone gantry.
func mpdtBuildFlailTrap(ms *mpdtMeshSet, opts mpdtOptions, rng *mpdtRNG) (clearSwing float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	floorH := math.Min(0.16, H*0.04)
	postX := W * 0.40
	postW := math.Min(0.32, W*0.095)
	beamY := H - postW*1.15
	pivotY := beamY - postW*0.65

	// 1. Dungeon flagstone footings & recessed iron floor grating pit.
	ms.stone.addBox(0, floorH*0.5, 0, W, floorH, D)
	// Sunken iron floor grating frame in the center.
	pitW := W * 0.56
	pitD := D * 0.58
	ms.iron.addBox(0, floorH+0.02, 0, pitW, 0.04, 0.06)
	ms.iron.addBox(0, floorH+0.02, pitD*0.5, pitW, 0.04, 0.06)
	ms.iron.addBox(0, floorH+0.02, -pitD*0.5, pitW, 0.04, 0.06)
	for i := -3; i <= 3; i++ {
		gx := float64(i) * (pitW / 7.0)
		ms.iron.addBox(gx, floorH+0.022, 0, 0.035, 0.035, pitD)
	}

	// 2. Heavy stone pier footings & iron-braced rough oak timber gantry.
	footH := H * 0.22
	postZOff := D * 0.28
	for _, side := range []float64{-1, 1} {
		sx := side * postX
		// Stepped stone footing block supporting the timber A-frame legs.
		ms.stone.addBox(sx, floorH+footH*0.5, 0, postW*2.2, footH, D*0.92)
		ms.stone.addBox(sx, floorH+footH+0.06, 0, postW*1.9, 0.12, D*0.84)

		// Twin heavy oak timber upright posts per side (front and back).
		postBotY := floorH + footH + 0.12
		postTopY := beamY + postW*0.45
		postH := postTopY - postBotY
		for _, sz := range []float64{-1, 1} {
			pz := sz * postZOff
			jw := rng.rangeF(-0.008, 0.008)
			ms.timber.addBox(sx, postBotY+postH*0.5, pz, postW+jw, postH, postW+jw)
			// Iron base shoe bracket and top collar strap.
			ms.iron.addBox(sx, postBotY+0.12, pz, postW*1.16, 0.22, postW*1.16)
			ms.iron.addBox(sx, beamY, pz, postW*1.18, postW*0.90, postW*1.18)
		}
		// Side horizontal timber tie-beam connecting front & back posts.
		ms.timber.addBox(sx, postBotY+postH*0.52, 0, postW*0.86, postW*0.86, postZOff*2+postW)

		// Diagonal oak knee-braces supporting the overhead cross-gantry.
		braceLen := math.Min(W*0.24, postH*0.36)
		for _, sz := range []float64{-1, 1} {
			pz := sz * postZOff
			p0 := mpdtVec3{sx - side*postW*0.35, beamY - braceLen*0.75, pz}
			p1 := mpdtVec3{sx - side*braceLen*0.75, beamY - postW*0.25, pz}
			mid := mpdtScale(mpdtAdd(p0, p1), 0.5)
			dir := mpdtNorm(mpdtSub(p1, p0))
			zAx := mpdtVec3{0, 0, 1}
			perp := mpdtNorm(mpdtCross(zAx, dir))
			ms.timber.addOrientedBox(mid, dir, perp, zAx, mpdtLen(mpdtSub(p1, p0)), postW*0.62, postW*0.68)
			// Forged iron joint bolt plates at brace ends.
			ms.iron.addSphere(p0, postW*0.22, 6, 8)
			ms.iron.addSphere(p1, postW*0.22, 6, 8)
		}
	}

	// Twin overhead oak gantry cross-beams spanning between left and right frames.
	for _, sz := range []float64{-1, 1} {
		pz := sz * postZOff
		ms.timber.addBox(0, beamY, pz, W*0.98, postW*1.15, postW*1.05)
		// End iron cap straps.
		for _, side := range []float64{-1, 1} {
			ms.iron.addBox(side*W*0.47, beamY, pz, 0.08, postW*1.24, postW*1.14)
		}
	}
	// Central timber & iron saddle bridge holding the pivot trunnion.
	ms.timber.addBox(0, beamY+postW*0.32, 0, postW*2.2, postW*0.72, postZOff*2+postW*1.1)
	ms.iron.addBox(0, beamY-postW*0.10, 0, postW*1.6, postW*0.50, postZOff*1.4)

	// Side-mounted bronze winch drum with ratchet cogwheel on the right gantry post.
	winchX := postX + postW*0.95
	winchY := floorH + footH + (beamY-floorH-footH)*0.45
	ms.bronze.addFrustum(mpdtVec3{winchX - 0.12, winchY, -postZOff * 0.85}, mpdtVec3{winchX - 0.12, winchY, postZOff * 0.85}, 0.14, 0.14, 16, true, true)
	ms.bronze.addGear(mpdtVec3{winchX - 0.12, winchY, postZOff * 0.96}, mpdtVec3{0, 0, 1}, 0.22, 0.06, 12)
	ms.iron.addFrustum(mpdtVec3{winchX - 0.12, winchY, postZOff * 0.96}, mpdtVec3{winchX - 0.12, winchY + 0.24, postZOff * 1.12}, 0.025, 0.025, 8, true, true)

	// 3. Pivot trunnion yoke & swinging chain-suspended spiked iron wrecking-ball pendulum.
	ms.iron.addFrustum(mpdtVec3{0, pivotY, -postZOff * 0.85}, mpdtVec3{0, pivotY, postZOff * 0.85}, 0.075, 0.075, 14, true, true)
	ms.bronze.addTorus(mpdtVec3{0, pivotY, -0.14}, mpdtVec3{0, 0, 1}, 0.11, 0.028, 14, 8)
	ms.bronze.addTorus(mpdtVec3{0, pivotY, +0.14}, mpdtVec3{0, 0, 1}, 0.11, 0.028, 14, 8)

	pendMark := ms.mark()
	ballR := math.Min(W*0.10, H*0.11)
	spikeLen := ballR * 0.48
	clearanceY := floorH + 0.22
	ballCenterY := clearanceY + ballR + spikeLen
	if ballCenterY > pivotY-0.85 {
		ballCenterY = pivotY - 0.85
	}
	footingX := postX - postW*1.1 // inner side of the stone footings
	ballCenterY = pivotY - mpdtShaftFor(pivotY-ballCenterY, ballR+spikeLen, 0, footingX*0.97)

	// Pivot shackle ring.
	ms.iron.addTorus(mpdtVec3{0, pivotY - 0.06, 0}, mpdtVec3{0, 0, 1}, 0.12, 0.032, 16, 8)

	// Heavy forged iron link chain descending from pivot shackle to wrecking ball shackle.
	chainTopY := pivotY - 0.16
	chainBotY := ballCenterY + ballR + 0.10
	chainSpan := chainTopY - chainBotY
	linkPitch := math.Max(0.11, ballR*0.36)
	linkCount := int(math.Round(chainSpan / linkPitch))
	if linkCount < 4 {
		linkCount = 4
	}
	actualPitch := chainSpan / float64(linkCount)
	linkLen := actualPitch * 1.38
	linkW := actualPitch * 0.78
	wireR := actualPitch * 0.16

	for i := 0; i < linkCount; i++ {
		ly := chainTopY - (float64(i)+0.5)*actualPitch
		perp := mpdtVec3{1, 0, 0}
		if i%2 == 1 {
			perp = mpdtVec3{0, 0, 1}
		}
		ms.iron.addChainLink(mpdtVec3{0, ly, 0}, mpdtVec3{0, 1, 0}, perp, linkLen, linkW, wireR, 12)
	}

	// Bronze collar & iron shackle lug atop the wrecking ball.
	ms.bronze.addFrustum(mpdtVec3{0, ballCenterY + ballR*0.86, 0}, mpdtVec3{0, ballCenterY + ballR*1.12, 0}, ballR*0.34, ballR*0.24, 14, true, true)
	ms.iron.addTorus(mpdtVec3{0, ballCenterY + ballR*1.16, 0}, mpdtVec3{1, 0, 0}, ballR*0.20, wireR*1.05, 14, 8)

	// Massive forged iron wrecking ball with equatorial & meridian riveted bands.
	ballC := mpdtVec3{0, ballCenterY, 0}
	ms.iron.addSphere(ballC, ballR, 14, 20)
	ms.iron.addTorus(ballC, mpdtVec3{0, 1, 0}, ballR*0.99, ballR*0.075, 22, 8)
	ms.iron.addTorus(ballC, mpdtVec3{1, 0, 0}, ballR*0.99, ballR*0.065, 22, 8)
	ms.iron.addTorus(ballC, mpdtVec3{0, 0, 1}, ballR*0.99, ballR*0.065, 22, 8)

	// Radiating honed steel spikes arranged in 3 latitude rings + bottom nadir spike.
	spikeBaseR := ballR * 0.17
	addSpike := func(dir mpdtVec3) {
		d := mpdtNorm(dir)
		pBase := mpdtAdd(ballC, mpdtScale(d, ballR*0.92))
		pCollar := mpdtAdd(ballC, mpdtScale(d, ballR*1.02))
		pTip := mpdtAdd(ballC, mpdtScale(d, ballR+spikeLen))
		ms.iron.addFrustum(pBase, pCollar, spikeBaseR*1.18, spikeBaseR*0.92, 10, false, false)
		ms.steel.addFrustum(pCollar, pTip, spikeBaseR*0.90, 0.008, 10, false, false)
	}
	// Equatorial ring (8 spikes).
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2 * math.Pi / 8.0)
		addSpike(mpdtVec3{math.Cos(ang), 0, math.Sin(ang)})
	}
	// Upper & lower 45-degree rings (6 spikes each).
	for _, elev := range []float64{-0.72, 0.72} {
		ce, se := math.Cos(elev), math.Sin(elev)
		for i := 0; i < 6; i++ {
			ang := float64(i)*(2*math.Pi/6.0) + 0.26
			addSpike(mpdtVec3{ce * math.Cos(ang), se, ce * math.Sin(ang)})
		}
	}
	// Bottom nadir spike.
	addSpike(mpdtVec3{0, -1, 0})

	return ms.swingXYFromMark(pendMark, pivotY, opts.Swing, footingX)
}

func mpdtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpdtBuildScene(opts mpdtOptions) (*scenemodel.Built, mpdtReport, error) {
	rng := mpdtNewRNG(opts.Seed)
	var ms mpdtMeshSet

	var clearSwing float64
	stoneColor := math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.37, W: 1}
	switch opts.Style {
	case "axe":
		clearSwing = mpdtBuildAxeTrap(&ms, opts, rng)
	case "scythe":
		stoneColor = math3d.Vec4{X: 0.44, Y: 0.40, Z: 0.33, W: 1}
		clearSwing = mpdtBuildScytheTrap(&ms, opts, rng)
	case "flail":
		stoneColor = math3d.Vec4{X: 0.31, Y: 0.32, Z: 0.33, W: 1}
		clearSwing = mpdtBuildFlailTrap(&ms, opts, rng)
	default:
		return nil, mpdtReport{}, fmt.Errorf("gen mesh pendulumtrap: unsupported style %q", opts.Style)
	}

	ms.groundToZero()

	type mpdtMatDef struct {
		sub *mpdtSubmesh
		mat scenemodel.Material
	}
	matDefs := []mpdtMatDef{
		{
			sub: &ms.stone,
			mat: scenemodel.Material{
				Name:      "pendulumtrap_stone",
				BaseColor: stoneColor,
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: &ms.iron,
			mat: scenemodel.Material{
				Name:      "pendulumtrap_iron",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
				Roughness: 0.48,
				Metallic:  0.86,
			},
		},
		{
			sub: &ms.steel,
			mat: scenemodel.Material{
				Name:      "pendulumtrap_steel",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1},
				Roughness: 0.22,
				Metallic:  0.95,
			},
		},
		{
			sub: &ms.bronze,
			mat: scenemodel.Material{
				Name:      "pendulumtrap_bronze",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.22, W: 1},
				Roughness: 0.38,
				Metallic:  0.84,
			},
		},
		{
			sub: &ms.timber,
			mat: scenemodel.Material{
				Name:      "pendulumtrap_timber",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.12, W: 1},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pendulumtrap")
	if err := root.AddChild(node); err != nil {
		return nil, mpdtReport{}, fmt.Errorf("gen mesh pendulumtrap: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pendulumtrap": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pendulumtrap",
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

	rep := mpdtReport{
		Style:      opts.Style,
		Width:      opts.Width,
		Depth:      opts.Depth,
		Height:     opts.Height,
		Swing:      opts.Swing,
		ClearSwing: clearSwing,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mpdtCleanVec3(bMin),
		BoundsMax:  mpdtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpdtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpendulumtrap-*.tmp")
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

func mpdtWriteGLB(outPath string, opts mpdtOptions) (mpdtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpdtReport{}, errors.New("gen mesh pendulumtrap: output path is required")
	}

	built, rep, err := mpdtBuildScene(opts)
	if err != nil {
		return mpdtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpdtReport{}, fmt.Errorf("gen mesh pendulumtrap: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpdtReport{}, fmt.Errorf("gen mesh pendulumtrap: mkdir: %w", err)
	}
	if err := mpdtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpdtReport{}, fmt.Errorf("gen mesh pendulumtrap: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
