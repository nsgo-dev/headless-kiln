package meshgr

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mphgDefaultStyle     = "gramophone"
	mphgDefaultHornAngle = 0.0
	mphgDefaultLidAngle  = 65.0
	mphgDefaultSegments  = 24
	mphgDefaultSeed      = int64(1)
)

// mphgCommand builds the morning-glory, edison-cylinder and record-cabinet styles of kiln gen mesh gramophone, the models kiln gen mesh phonograph made before it was merged into gramophone.
var mphgCommand = &clikit.Command{
	Name:   "meshgramophone",
	Define: mphgDefine,
}

type mphgOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	HornAngle float64
	LidAngle  float64
	Segments  int
	Seed      int64
}

type mphgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	HornAngle float64    `json:"hornAngle"`
	LidAngle  float64    `json:"lidAngle"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mphgResult struct {
	clikit.Result
	mphgReport
}

func mphgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		hornAngle float64
		lidAngle  float64
		segments  int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mphgDefaultStyle, "phonograph `style`: gramophone, cylinder, or victrola")
	fs.Float64Var(&width, "width", 0, "overall prop `width` in meters (> 0; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall prop `depth` in meters (> 0; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall prop `height` in meters (> 0; 0 uses style default)")
	fs.Float64Var(&hornAngle, "horn-angle", mphgDefaultHornAngle, "acoustic horn azimuth `angle` in degrees")
	fs.Float64Var(&lidAngle, "lid-angle", mphgDefaultLidAngle, "cabinet lid opening `angle` in degrees for victrola (0..105)")
	fs.IntVar(&segments, "segments", mphgDefaultSegments, "radial curve `segments` (8..48)")
	fs.Int64Var(&seed, "seed", mphgDefaultSeed, "deterministic PRNG `seed` for fine detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gramophone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gramophone needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mphgValidStyle(styleNorm) {
			return clikit.Usagef("-style must be gramophone, cylinder, or victrola, got %q", style)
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
		if math.IsNaN(hornAngle) || math.IsInf(hornAngle, 0) {
			return clikit.Usagef("-horn-angle must be finite, got %v", hornAngle)
		}
		if math.IsNaN(lidAngle) || math.IsInf(lidAngle, 0) || lidAngle < 0 || lidAngle > 105 {
			return clikit.Usagef("-lid-angle must be in [0, 105], got %v", lidAngle)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := mphgOptions{
			Style:     styleNorm,
			Width:     width,
			Depth:     depth,
			Height:    height,
			HornAngle: hornAngle,
			LidAngle:  lidAngle,
			Segments:  segments,
			Seed:      seed,
		}

		rep, err := mphgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mphgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgramophone"},
			mphgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mphgValidStyle(s string) bool {
	switch s {
	case "gramophone", "cylinder", "victrola":
		return true
	default:
		return false
	}
}

// mphgPRNG is a deterministic splitmix64 generator.
type mphgPRNG struct {
	state uint64
}

func mphgNewPRNG(seed int64) *mphgPRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mphgPRNG{state: s}
}

func (r *mphgPRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mphgPRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mphgPRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mphgVec3 struct {
	x, y, z float64
}

func mphgAdd(a, b mphgVec3) mphgVec3           { return mphgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mphgSub(a, b mphgVec3) mphgVec3           { return mphgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mphgScale(a mphgVec3, s float64) mphgVec3 { return mphgVec3{a.x * s, a.y * s, a.z * s} }
func mphgDot(a, b mphgVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mphgCross(a, b mphgVec3) mphgVec3 {
	return mphgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mphgLen(a mphgVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mphgNorm(a mphgVec3) mphgVec3 {
	l := mphgLen(a)
	if l <= 1e-12 {
		return mphgVec3{0, 1, 0}
	}
	return mphgVec3{a.x / l, a.y / l, a.z / l}
}
func mphgLerp(a, b mphgVec3, t float64) mphgVec3 {
	return mphgVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mphgBasisFromAxis(axis mphgVec3) (mphgVec3, mphgVec3, mphgVec3) {
	w := mphgNorm(axis)
	ref := mphgVec3{0, 1, 0}
	if math.Abs(mphgDot(w, ref)) > 0.92 {
		ref = mphgVec3{1, 0, 0}
	}
	u := mphgNorm(mphgCross(ref, w))
	v := mphgCross(w, u)
	return u, v, w
}

func mphgRotX(v mphgVec3, rad float64) mphgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mphgVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mphgRotY(v mphgVec3, rad float64) mphgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mphgVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mphgRotZ(v mphgVec3, rad float64) mphgVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mphgVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

// mphgSubmesh accumulates indexed triangles with unit normals and UVs.
type mphgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mphgSubmesh) addVertex(p, n mphgVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mphgNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mphgSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mphgSubmesh) addOrientedBox(center, size, ux, uy, uz mphgVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	ux = mphgNorm(ux)
	uy = mphgNorm(uy)
	uz = mphgNorm(uz)

	pt := func(sx, sy, sz float64) mphgVec3 {
		return mphgAdd(center, mphgAdd(mphgScale(ux, sx*hx), mphgAdd(mphgScale(uy, sy*hy), mphgScale(uz, sz*hz))))
	}

	faces := []struct {
		n    mphgVec3
		p    [4]mphgVec3
		uLen float64
		vLen float64
	}{
		{uz, [4]mphgVec3{pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1)}, size.x, size.y},
		{mphgScale(uz, -1), [4]mphgVec3{pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1)}, size.x, size.y},
		{ux, [4]mphgVec3{pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1)}, size.z, size.y},
		{mphgScale(ux, -1), [4]mphgVec3{pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1)}, size.z, size.y},
		{uy, [4]mphgVec3{pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1)}, size.x, size.z},
		{mphgScale(uy, -1), [4]mphgVec3{pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1)}, size.x, size.z},
	}

	for _, f := range faces {
		uMax := math.Max(0.25, f.uLen*2.0)
		vMax := math.Max(0.25, f.vLen*2.0)
		v0 := s.addVertex(f.p[0], f.n, 0, 0)
		v1 := s.addVertex(f.p[1], f.n, uMax, 0)
		v2 := s.addVertex(f.p[2], f.n, uMax, vMax)
		v3 := s.addVertex(f.p[3], f.n, 0, vMax)
		s.addQuad(v0, v1, v2, v3)
	}
}

func (s *mphgSubmesh) addBox(center, size mphgVec3) {
	s.addOrientedBox(center, size, mphgVec3{1, 0, 0}, mphgVec3{0, 1, 0}, mphgVec3{0, 0, 1})
}

func (s *mphgSubmesh) addCylinder(p0, p1 mphgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mphgSub(p1, p0)
	length := mphgLen(axis)
	if length <= 1e-9 {
		return
	}
	u, v, w := mphgBasisFromAxis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
		n := mphgNorm(mphgAdd(radial, mphgScale(w, slope)))
		q0 := mphgAdd(p0, mphgScale(radial, r0))
		q1 := mphgAdd(p1, mphgScale(radial, r1))
		ring0[i] = s.addVertex(q0, n, t, 0)
		ring1[i] = s.addVertex(q1, n, t, length*2.0)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mphgScale(w, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
			capVerts[i] = s.addVertex(mphgAdd(p0, mphgScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
			capVerts[i] = s.addVertex(mphgAdd(p1, mphgScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// addLathe revolves profile pairs [heightAlongAxis, radius] around axis from origin.
func (s *mphgSubmesh) addLathe(origin, axis mphgVec3, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	u, v, w := mphgBasisFromAxis(axis)
	rings := make([][]uint32, len(profile))
	for j, pr := range profile {
		h, r := pr[0], pr[1]
		var dh, dr float64
		switch {
		case j == 0:
			dh = profile[1][0] - profile[0][0]
			dr = profile[1][1] - profile[0][1]
		case j == len(profile)-1:
			dh = profile[j][0] - profile[j-1][0]
			dr = profile[j][1] - profile[j-1][1]
		default:
			dh = profile[j+1][0] - profile[j-1][0]
			dr = profile[j+1][1] - profile[j-1][1]
		}
		ring := make([]uint32, segs+1)
		vCoord := float64(j) / float64(len(profile)-1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
			pos := mphgAdd(origin, mphgAdd(mphgScale(w, h), mphgScale(radial, r)))
			n := mphgNorm(mphgAdd(mphgScale(radial, dh), mphgScale(w, -dr)))
			ring[i] = s.addVertex(pos, n, t, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			s.addQuad(rings[j][i], rings[j][i+1], rings[j+1][i+1], rings[j+1][i])
		}
	}
	if capBottom && profile[0][1] > 1e-6 {
		p0 := mphgAdd(origin, mphgScale(w, profile[0][0]))
		n0 := mphgScale(w, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		capV := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
			capV[i] = s.addVertex(mphgAdd(p0, mphgScale(radial, profile[0][1])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capV[i+1], capV[i])
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[1] > 1e-6 {
		p1 := mphgAdd(origin, mphgScale(w, last[0]))
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		capV := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(u, ca), mphgScale(v, sa))
			capV[i] = s.addVertex(mphgAdd(p1, mphgScale(radial, last[1])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capV[i], capV[i+1])
		}
	}
}

func (s *mphgSubmesh) addTorus(center, axis mphgVec3, majorR, minorR float64, segsMajor, segsMinor int) {
	if segsMajor < 6 {
		segsMajor = 6
	}
	if segsMinor < 4 {
		segsMinor = 4
	}
	u, v, w := mphgBasisFromAxis(axis)
	rings := make([][]uint32, segsMajor+1)
	for i := 0; i <= segsMajor; i++ {
		tu := float64(i) / float64(segsMajor)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := mphgAdd(mphgScale(u, cp), mphgScale(v, sp))
		ringCenter := mphgAdd(center, mphgScale(rad, majorR))
		ring := make([]uint32, segsMinor+1)
		for j := 0; j <= segsMinor; j++ {
			tv := float64(j) / float64(segsMinor)
			th := tv * 2 * math.Pi
			ct, st := math.Cos(th), math.Sin(th)
			n := mphgNorm(mphgAdd(mphgScale(rad, ct), mphgScale(w, st)))
			p := mphgAdd(ringCenter, mphgScale(n, minorR))
			ring[j] = s.addVertex(p, n, tu*2.0, tv)
		}
		rings[i] = ring
	}
	for i := 0; i < segsMajor; i++ {
		for j := 0; j < segsMinor; j++ {
			s.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// addSweptTube sweeps a circular cross-section along points using parallel transport frames.
func (s *mphgSubmesh) addSweptTube(points []mphgVec3, radii []float64, segs int, capStart, capEnd bool) {
	n := len(points)
	if n < 2 || len(radii) != n || segs < 3 {
		return
	}
	tangents := make([]mphgVec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = mphgNorm(mphgSub(points[1], points[0]))
		case i == n-1:
			tangents[i] = mphgNorm(mphgSub(points[n-1], points[n-2]))
		default:
			tangents[i] = mphgNorm(mphgSub(points[i+1], points[i-1]))
		}
	}

	uFrames := make([]mphgVec3, n)
	vFrames := make([]mphgVec3, n)
	u0, v0, _ := mphgBasisFromAxis(tangents[0])
	uFrames[0] = u0
	vFrames[0] = v0
	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uPrev := uFrames[i-1]
		// Project uPrev onto plane perpendicular to tCur for twist-free parallel transport.
		uProj := mphgSub(uPrev, mphgScale(tCur, mphgDot(uPrev, tCur)))
		if mphgLen(uProj) < 1e-6 {
			uProj, _, _ = mphgBasisFromAxis(tCur)
		} else {
			uProj = mphgNorm(uProj)
		}
		_ = tPrev
		uFrames[i] = uProj
		vFrames[i] = mphgNorm(mphgCross(tCur, uProj))
	}

	rings := make([][]uint32, n)
	for j := 0; j < n; j++ {
		ring := make([]uint32, segs+1)
		vCoord := float64(j) / float64(n-1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(uFrames[j], ca), mphgScale(vFrames[j], sa))
			p := mphgAdd(points[j], mphgScale(radial, radii[j]))
			ring[i] = s.addVertex(p, radial, uCoord, vCoord)
		}
		rings[j] = ring
	}
	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			s.addQuad(rings[j][i], rings[j][i+1], rings[j+1][i+1], rings[j+1][i])
		}
	}
	if capStart && radii[0] > 1e-6 {
		n0 := mphgScale(tangents[0], -1)
		cIdx := s.addVertex(points[0], n0, 0.5, 0.5)
		capV := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(uFrames[0], ca), mphgScale(vFrames[0], sa))
			capV[i] = s.addVertex(mphgAdd(points[0], mphgScale(radial, radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capV[i+1], capV[i])
		}
	}
	if capEnd && radii[n-1] > 1e-6 {
		n1 := tangents[n-1]
		cIdx := s.addVertex(points[n-1], n1, 0.5, 0.5)
		capV := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(uFrames[n-1], ca), mphgScale(vFrames[n-1], sa))
			capV[i] = s.addVertex(mphgAdd(points[n-1], mphgScale(radial, radii[n-1])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capV[i], capV[i+1])
		}
	}
}

// addFlutedHorn sweeps a double-walled, scalloped morning-glory acoustic horn with a rolled mouth rim.
func (s *mphgSubmesh) addFlutedHorn(points []mphgVec3, radii, fluteAmps []float64, flutes, segs int, wallThick float64) {
	n := len(points)
	if n < 2 || len(radii) != n || len(fluteAmps) != n {
		return
	}
	if segs < flutes*3 {
		segs = flutes * 3
	}
	tangents := make([]mphgVec3, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = mphgNorm(mphgSub(points[1], points[0]))
		case i == n-1:
			tangents[i] = mphgNorm(mphgSub(points[n-1], points[n-2]))
		default:
			tangents[i] = mphgNorm(mphgSub(points[i+1], points[i-1]))
		}
	}

	uFrames := make([]mphgVec3, n)
	vFrames := make([]mphgVec3, n)
	u0, v0, _ := mphgBasisFromAxis(tangents[0])
	uFrames[0] = u0
	vFrames[0] = v0
	for i := 1; i < n; i++ {
		uPrev := uFrames[i-1]
		uProj := mphgSub(uPrev, mphgScale(tangents[i], mphgDot(uPrev, tangents[i])))
		if mphgLen(uProj) < 1e-6 {
			uProj, _, _ = mphgBasisFromAxis(tangents[i])
		} else {
			uProj = mphgNorm(uProj)
		}
		uFrames[i] = uProj
		vFrames[i] = mphgNorm(mphgCross(tangents[i], uProj))
	}

	outerPos := make([][]mphgVec3, n)
	innerPos := make([][]mphgVec3, n)
	for j := 0; j < n; j++ {
		outerPos[j] = make([]mphgVec3, segs+1)
		innerPos[j] = make([]mphgVec3, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mphgAdd(mphgScale(uFrames[j], ca), mphgScale(vFrames[j], sa))
			// Scalloped morning-glory petal profile: sharp outward ribs between concave lobes.
			petal := math.Abs(math.Cos(float64(flutes) * 0.5 * ang))
			rOut := radii[j] + fluteAmps[j]*petal
			rIn := math.Max(0.002, rOut-wallThick)
			outerPos[j][i] = mphgAdd(points[j], mphgScale(radial, rOut))
			innerPos[j][i] = mphgAdd(points[j], mphgScale(radial, rIn))
		}
	}

	// Build outer shell with finite-difference smooth normals.
	outerRings := make([][]uint32, n)
	for j := 0; j < n; j++ {
		outerRings[j] = make([]uint32, segs+1)
		vCoord := float64(j) / float64(n-1)
		jPrev := j - 1
		if jPrev < 0 {
			jPrev = 0
		}
		jNext := j + 1
		if jNext >= n {
			jNext = n - 1
		}
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			iPrev := (i - 1 + segs) % segs
			iNext := (i + 1) % segs
			du := mphgSub(outerPos[j][iNext], outerPos[j][iPrev])
			dv := mphgSub(outerPos[jNext][i], outerPos[jPrev][i])
			norm := mphgNorm(mphgCross(du, dv))
			outerRings[j][i] = s.addVertex(outerPos[j][i], norm, uCoord, vCoord)
		}
	}
	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			s.addQuad(outerRings[j][i], outerRings[j][i+1], outerRings[j+1][i+1], outerRings[j+1][i])
		}
	}

	// Build inner shell with inverted winding and inward-pointing normals.
	innerRings := make([][]uint32, n)
	for j := 0; j < n; j++ {
		innerRings[j] = make([]uint32, segs+1)
		vCoord := float64(j) / float64(n-1)
		jPrev := j - 1
		if jPrev < 0 {
			jPrev = 0
		}
		jNext := j + 1
		if jNext >= n {
			jNext = n - 1
		}
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			iPrev := (i - 1 + segs) % segs
			iNext := (i + 1) % segs
			du := mphgSub(innerPos[j][iNext], innerPos[j][iPrev])
			dv := mphgSub(innerPos[jNext][i], innerPos[jPrev][i])
			norm := mphgNorm(mphgCross(dv, du))
			innerRings[j][i] = s.addVertex(innerPos[j][i], norm, uCoord, vCoord)
		}
	}
	for j := 0; j < n-1; j++ {
		for i := 0; i < segs; i++ {
			s.addQuad(innerRings[j][i], innerRings[j+1][i], innerRings[j+1][i+1], innerRings[j][i+1])
		}
	}

	// Close the bell mouth rim connecting outer last ring to inner last ring.
	rimOut := make([]uint32, segs+1)
	rimIn := make([]uint32, segs+1)
	tEnd := tangents[n-1]
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		rimOut[i] = s.addVertex(outerPos[n-1][i], tEnd, uCoord, 1.0)
		rimIn[i] = s.addVertex(innerPos[n-1][i], tEnd, uCoord, 0.96)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(rimOut[i], rimOut[i+1], rimIn[i+1], rimIn[i])
	}
}

func (s *mphgSubmesh) scaleXYZ(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)
		nx := float64(s.normals[i].X) * invX
		ny := float64(s.normals[i].Y) * invY
		nz := float64(s.normals[i].Z) * invZ
		nn := mphgNorm(mphgVec3{nx, ny, nz})
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

type mphgMaterials struct {
	woodCabinet *mphgSubmesh
	woodTrim    *mphgSubmesh
	brass       *mphgSubmesh
	darkIron    *mphgSubmesh
	shellac     *mphgSubmesh
	labelRed    *mphgSubmesh
	feltGreen   *mphgSubmesh
	paperCream  *mphgSubmesh
}

func mphgNewMaterials() *mphgMaterials {
	return &mphgMaterials{
		woodCabinet: &mphgSubmesh{},
		woodTrim:    &mphgSubmesh{},
		brass:       &mphgSubmesh{},
		darkIron:    &mphgSubmesh{},
		shellac:     &mphgSubmesh{},
		labelRed:    &mphgSubmesh{},
		feltGreen:   &mphgSubmesh{},
		paperCream:  &mphgSubmesh{},
	}
}

func (m *mphgMaterials) all() []*mphgSubmesh {
	return []*mphgSubmesh{
		m.woodCabinet,
		m.woodTrim,
		m.brass,
		m.darkIron,
		m.shellac,
		m.labelRed,
		m.feltGreen,
		m.paperCream,
	}
}

// mphgAddCrank builds a classic antique side-mounted winding crank at xSide (+X face).
func mphgAddCrank(m *mphgMaterials, mount mphgVec3, segs int, crankAngle float64) {
	// Brass escutcheon collar on cabinet side.
	m.brass.addCylinder(
		mphgVec3{mount.x - 0.002, mount.y, mount.z},
		mphgVec3{mount.x + 0.008, mount.y, mount.z},
		0.017, 0.013, segs, false, true,
	)
	// Horizontal drive shaft.
	shaftEnd := mphgVec3{mount.x + 0.048, mount.y, mount.z}
	m.darkIron.addCylinder(mount, shaftEnd, 0.0048, 0.0045, segs/2+4, false, true)

	// Offset crank arm rotated by crankAngle around +X.
	armLen := 0.068
	dirY := -math.Cos(crankAngle)
	dirZ := math.Sin(crankAngle)
	elbowEnd := mphgVec3{shaftEnd.x + 0.006, shaftEnd.y + dirY*armLen, shaftEnd.z + dirZ*armLen}
	m.darkIron.addCylinder(shaftEnd, elbowEnd, 0.0052, 0.0044, segs/2+4, true, true)
	m.darkIron.addTorus(shaftEnd, mphgVec3{1, 0, 0}, 0.0045, 0.0025, 10, 6)

	// Turned wooden handle grip extending outward in +X.
	handleProfile := [][2]float64{
		{0.000, 0.005},
		{0.008, 0.007},
		{0.022, 0.010},
		{0.036, 0.011},
		{0.048, 0.009},
		{0.056, 0.006},
	}
	m.woodTrim.addLathe(elbowEnd, mphgVec3{1, 0, 0}, handleProfile, segs/2+6, true, true)
	// Brass ferrule & tip cap on handle.
	m.brass.addCylinder(
		mphgVec3{elbowEnd.x + 0.055, elbowEnd.y, elbowEnd.z},
		mphgVec3{elbowEnd.x + 0.061, elbowEnd.y, elbowEnd.z},
		0.0062, 0.0045, segs/2+4, true, true,
	)
}

// mphgAddTurntable builds a brass platter, green felt mat, 78-rpm shellac record, crimson label, and spindle.
func mphgAddTurntable(m *mphgMaterials, center mphgVec3, platterR float64, segs int) {
	// Motor collar ring beneath platter.
	m.brass.addCylinder(
		mphgVec3{center.x, center.y, center.z},
		mphgVec3{center.x, center.y + 0.008, center.z},
		platterR*0.42, platterR*0.36, segs, false, true,
	)
	// Cast-brass turntable platter with beveled lip.
	platterProfile := [][2]float64{
		{0.006, platterR * 0.96},
		{0.010, platterR},
		{0.021, platterR},
		{0.024, platterR * 0.97},
	}
	m.brass.addLathe(center, mphgVec3{0, 1, 0}, platterProfile, segs, true, true)

	// Green baize felt mat.
	feltY := center.y + 0.024
	m.feltGreen.addCylinder(
		mphgVec3{center.x, feltY, center.z},
		mphgVec3{center.x, feltY + 0.003, center.z},
		platterR*0.95, platterR*0.945, segs, false, true,
	)

	// Glossy black 78-rpm shellac record with subtle concentric groove bands.
	recY := feltY + 0.003
	recR := platterR * 0.91
	m.shellac.addCylinder(
		mphgVec3{center.x, recY, center.z},
		mphgVec3{center.x, recY + 0.0032, center.z},
		recR, recR, segs, false, true,
	)
	for _, frac := range []float64{0.86, 0.76, 0.66, 0.56, 0.46} {
		m.shellac.addTorus(
			mphgVec3{center.x, recY + 0.0032, center.z},
			mphgVec3{0, 1, 0},
			recR*frac, 0.00055, segs, 4,
		)
	}

	// Vintage crimson center record label with brass ring accent.
	lblY := recY + 0.0033
	lblR := recR * 0.34
	m.labelRed.addCylinder(
		mphgVec3{center.x, lblY, center.z},
		mphgVec3{center.x, lblY + 0.0008, center.z},
		lblR, lblR, segs, false, true,
	)
	m.brass.addTorus(
		mphgVec3{center.x, lblY + 0.0008, center.z},
		mphgVec3{0, 1, 0},
		lblR*0.86, 0.0007, segs, 4,
	)

	// Brass center spindle pin.
	m.brass.addCylinder(
		mphgVec3{center.x, lblY, center.z},
		mphgVec3{center.x, lblY + 0.018, center.z},
		0.0036, 0.0024, segs/2+4, false, true,
	)
}

// mphgBuildGramophone builds the iconic Victorian tabletop mahogany cabinet gramophone with fluted brass horn.
func mphgBuildGramophone(m *mphgMaterials, opts mphgOptions, rng *mphgPRNG) {
	segs := opts.Segments
	cabW, cabD, cabH := 0.32, 0.32, 0.145
	footH := 0.020
	plinthH := 0.022
	corniceH := 0.020

	// 4 turned bun feet.
	footOffX := cabW*0.5 - 0.028
	footOffZ := cabD*0.5 - 0.028
	footProfile := [][2]float64{
		{0.000, 0.011},
		{0.006, 0.019},
		{0.014, 0.021},
		{0.020, 0.015},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.woodTrim.addLathe(mphgVec3{sx * footOffX, 0, sz * footOffZ}, mphgVec3{0, 1, 0}, footProfile, segs/2+4, true, true)
		}
	}

	// Stepped lower plinth moldings.
	yPlinth := footH
	m.woodTrim.addBox(mphgVec3{0, yPlinth + plinthH*0.32, 0}, mphgVec3{cabW + 0.026, plinthH * 0.64, cabD + 0.026})
	m.woodTrim.addBox(mphgVec3{0, yPlinth + plinthH*0.82, 0}, mphgVec3{cabW + 0.012, plinthH * 0.36, cabD + 0.012})

	// Main mahogany cabinet body.
	yBody := yPlinth + plinthH
	m.woodCabinet.addBox(mphgVec3{0, yBody + cabH*0.5, 0}, mphgVec3{cabW, cabH, cabD})

	// Recessed decorative panel molding frames on all 4 sides.
	frameThick := 0.006
	frameW := cabW - 0.075
	frameH := cabH - 0.036
	frameY := yBody + cabH*0.5
	// Front (+Z) and Back (-Z) frames.
	for _, sz := range []float64{-1, 1} {
		zFace := sz * (cabD*0.5 + frameThick*0.4)
		m.woodTrim.addBox(mphgVec3{0, frameY + frameH*0.5, zFace}, mphgVec3{frameW, 0.010, frameThick})
		m.woodTrim.addBox(mphgVec3{0, frameY - frameH*0.5, zFace}, mphgVec3{frameW, 0.010, frameThick})
		m.woodTrim.addBox(mphgVec3{-frameW * 0.5, frameY, zFace}, mphgVec3{0.010, frameH + 0.010, frameThick})
		m.woodTrim.addBox(mphgVec3{frameW * 0.5, frameY, zFace}, mphgVec3{0.010, frameH + 0.010, frameThick})
	}
	// Left (-X) and Right (+X) frames.
	for _, sx := range []float64{-1, 1} {
		xFace := sx * (cabW*0.5 + frameThick*0.4)
		m.woodTrim.addBox(mphgVec3{xFace, frameY + frameH*0.5, 0}, mphgVec3{frameThick, 0.010, frameW})
		m.woodTrim.addBox(mphgVec3{xFace, frameY - frameH*0.5, 0}, mphgVec3{frameThick, 0.010, frameW})
		m.woodTrim.addBox(mphgVec3{xFace, frameY, -frameW * 0.5}, mphgVec3{frameThick, frameH + 0.010, 0.010})
		m.woodTrim.addBox(mphgVec3{xFace, frameY, frameW * 0.5}, mphgVec3{frameThick, frameH + 0.010, 0.010})
	}

	// Brass maker's nameplate on front (+Z) panel.
	m.brass.addBox(mphgVec3{0, frameY, cabD*0.5 + 0.0025}, mphgVec3{0.068, 0.022, 0.003})

	// 4 decorative turned corner pilasters with capitals & bases.
	pilProfile := [][2]float64{
		{0.000, 0.017},
		{0.014, 0.016},
		{0.022, 0.012},
		{cabH * 0.5, 0.0135},
		{cabH - 0.022, 0.012},
		{cabH - 0.012, 0.017},
		{cabH, 0.018},
	}
	pilX := cabW*0.5 - 0.004
	pilZ := cabD*0.5 - 0.004
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.woodTrim.addLathe(mphgVec3{sx * pilX, yBody, sz * pilZ}, mphgVec3{0, 1, 0}, pilProfile, segs/2+4, true, true)
		}
	}

	// Stepped upper cornice molding.
	yTop := yBody + cabH
	m.woodTrim.addBox(mphgVec3{0, yTop + corniceH*0.30, 0}, mphgVec3{cabW + 0.016, corniceH * 0.60, cabD + 0.016})
	m.woodTrim.addBox(mphgVec3{0, yTop + corniceH*0.80, 0}, mphgVec3{cabW + 0.026, corniceH * 0.40, cabD + 0.026})
	deckY := yTop + corniceH

	// Side winding crank on right (+X) face.
	crankAngle := rng.rangeFloat(-0.35, 0.45)
	mphgAddCrank(m, mphgVec3{cabW * 0.5, yBody + cabH*0.52, 0.012}, segs, crankAngle)

	// Top-deck brass speed regulator dial and brake lever.
	m.brass.addCylinder(
		mphgVec3{cabW * 0.34, deckY, cabD * 0.34},
		mphgVec3{cabW * 0.34, deckY + 0.010, cabD * 0.34},
		0.012, 0.009, segs/2+4, false, true,
	)
	m.darkIron.addBox(mphgVec3{cabW * 0.34, deckY + 0.012, cabD * 0.34}, mphgVec3{0.022, 0.003, 0.005})
	m.brass.addCylinder(
		mphgVec3{-cabW * 0.34, deckY, cabD * 0.34},
		mphgVec3{-cabW * 0.34, deckY + 0.008, cabD * 0.34},
		0.009, 0.007, segs/2+4, false, true,
	)

	// Turntable platter & 78-rpm shellac record.
	platterR := 0.132
	mphgAddTurntable(m, mphgVec3{0, deckY, 0.010}, platterR, segs)
	recordTopY := deckY + 0.0305

	// Ornate rear back-bracket supporting horn elbow & tonearm pivot.
	bracketBase := mphgVec3{0, yBody + cabH*0.62, -cabD * 0.5}
	m.brass.addBox(mphgVec3{0, bracketBase.y, -cabD*0.5 - 0.006}, mphgVec3{0.048, 0.052, 0.012})
	bracketPts := []mphgVec3{
		{0, bracketBase.y, -cabD*0.5 - 0.008},
		{0, bracketBase.y + 0.035, -cabD*0.5 - 0.042},
		{0, deckY + 0.065, -cabD*0.5 - 0.048},
		{0, deckY + 0.125, -cabD*0.5 - 0.018},
		{0, deckY + 0.145, -cabD*0.5 + 0.012},
	}
	bracketRads := []float64{0.014, 0.012, 0.011, 0.011, 0.014}
	m.darkIron.addSweptTube(bracketPts, bracketRads, segs/2+4, true, true)

	// Brass horn-support collar ring at top of back bracket.
	hornPivot := mphgVec3{0, deckY + 0.145, -cabD*0.5 + 0.012}
	m.brass.addTorus(hornPivot, mphgVec3{0, 1, 0}, 0.022, 0.006, segs, 8)

	// Articulated gooseneck brass tonearm from bracket collar to record groove.
	needlePos := mphgVec3{0.048, recordTopY + 0.001, 0.048}
	reproducerCenter := mphgVec3{needlePos.x + 0.006, needlePos.y + 0.024, needlePos.z - 0.008}
	armPts := []mphgVec3{
		{0, hornPivot.y - 0.016, hornPivot.z},
		{0.012, hornPivot.y - 0.038, hornPivot.z + 0.036},
		{0.042, deckY + 0.072, -0.052},
		{0.064, deckY + 0.056, 0.004},
		reproducerCenter,
	}
	armRads := []float64{0.013, 0.011, 0.0095, 0.0082, 0.0072}
	m.brass.addSweptTube(armPts, armRads, segs/2+6, true, true)

	// Circular brass soundbox / reproducer diaphragm housing & playback needle.
	m.brass.addCylinder(
		mphgAdd(reproducerCenter, mphgVec3{-0.008, 0, 0.008}),
		mphgAdd(reproducerCenter, mphgVec3{0.008, 0, -0.008}),
		0.022, 0.022, segs, true, true,
	)
	m.darkIron.addTorus(
		mphgAdd(reproducerCenter, mphgVec3{-0.008, 0, 0.008}),
		mphgVec3{-1, 0, 1},
		0.017, 0.0022, segs, 6,
	)
	// Steel needle touching the shellac record.
	m.darkIron.addCylinder(
		mphgAdd(reproducerCenter, mphgVec3{-0.002, -0.016, 0.004}),
		needlePos,
		0.0018, 0.0007, 8, true, true,
	)

	// Sweeping fluted morning-glory brass acoustic horn.
	hornYaw := opts.HornAngle * math.Pi / 180.0
	hornSteps := 22
	hornPts := make([]mphgVec3, hornSteps)
	hornRads := make([]float64, hornSteps)
	hornFlutes := make([]float64, hornSteps)

	// Canonical horn curve rising from hornPivot upward and forward (+Z).
	p0 := mphgVec3{0, 0.000, 0.000}
	p1 := mphgVec3{0, 0.095, -0.045}
	p2 := mphgVec3{0, 0.215, 0.045}
	p3 := mphgVec3{0, 0.265, 0.215}

	for i := 0; i < hornSteps; i++ {
		t := float64(i) / float64(hornSteps-1)
		omt := 1.0 - t
		// Cubic Bezier centerline.
		local := mphgAdd(
			mphgScale(p0, omt*omt*omt),
			mphgAdd(
				mphgScale(p1, 3*omt*omt*t),
				mphgAdd(
					mphgScale(p2, 3*omt*t*t),
					mphgScale(p3, t*t*t),
				),
			),
		)
		rotated := mphgRotY(local, hornYaw)
		hornPts[i] = mphgAdd(hornPivot, rotated)
		// Exponential flare from 1.4cm throat to 17cm morning-glory bell mouth.
		hornRads[i] = 0.014 + 0.148*math.Pow(t, 2.45)
		hornFlutes[i] = 0.018 * math.Pow(t, 2.2)
	}
	m.brass.addFlutedHorn(hornPts, hornRads, hornFlutes, 10, segs*2, 0.0032)

	// Decorative brass throat collar ring where horn seats into bracket.
	m.brass.addTorus(hornPts[1], mphgSub(hornPts[2], hornPts[0]), hornRads[1]+0.002, 0.0045, segs, 6)
}

// mphgBuildCylinder builds the antique Edison oak-cased wax-cylinder phonograph.
func mphgBuildCylinder(m *mphgMaterials, opts mphgOptions, rng *mphgPRNG) {
	segs := opts.Segments
	cabW, cabD, cabH := 0.34, 0.22, 0.135
	footH := 0.014
	plinthH := 0.018

	// 4 low oak corner feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.woodTrim.addBox(
				mphgVec3{sx * (cabW*0.5 - 0.022), footH * 0.5, sz * (cabD*0.5 - 0.022)},
				mphgVec3{0.032, footH, 0.032},
			)
		}
	}

	// Stepped oak plinth base.
	yPlinth := footH
	m.woodTrim.addBox(mphgVec3{0, yPlinth + plinthH*0.5, 0}, mphgVec3{cabW + 0.022, plinthH, cabD + 0.022})

	// Main quarter-sawn oak case.
	yBody := yPlinth + plinthH
	m.woodCabinet.addBox(mphgVec3{0, yBody + cabH*0.5, 0}, mphgVec3{cabW, cabH, cabD})

	// Brass lid-latch clasps on left/right and maker's emblem on front.
	m.brass.addBox(mphgVec3{0, yBody + cabH*0.55, cabD*0.5 + 0.002}, mphgVec3{0.095, 0.024, 0.003})
	for _, sx := range []float64{-1, 1} {
		m.brass.addBox(mphgVec3{sx * (cabW*0.5 + 0.003), yBody + cabH*0.80, 0}, mphgVec3{0.006, 0.026, 0.018})
	}

	// Upper beveled oak deck frame.
	yTop := yBody + cabH
	m.woodTrim.addBox(mphgVec3{0, yTop + 0.008, 0}, mphgVec3{cabW + 0.014, 0.016, cabD + 0.014})
	deckY := yTop + 0.016

	// Glossy black-enamel cast-iron top bedplate with brass corner screws.
	bedW, bedD, bedH := cabW-0.032, cabD-0.030, 0.010
	m.darkIron.addBox(mphgVec3{0, deckY + bedH*0.5, 0}, mphgVec3{bedW, bedH, bedD})
	bedY := deckY + bedH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.brass.addCylinder(
				mphgVec3{sx * (bedW*0.5 - 0.012), bedY, sz * (bedD*0.5 - 0.012)},
				mphgVec3{sx * (bedW*0.5 - 0.012), bedY + 0.004, sz * (bedD*0.5 - 0.012)},
				0.0045, 0.0045, 10, false, true,
			)
		}
	}

	// Right-side winding crank.
	crankAngle := rng.rangeFloat(-0.3, 0.4)
	mphgAddCrank(m, mphgVec3{cabW * 0.5, yBody + cabH*0.55, 0.010}, segs, crankAngle)

	// Exposed cast-iron left and right mandrel standards (trunnion supports).
	axisY := bedY + 0.056
	axisZ := 0.012
	leftX := -0.095
	rightX := 0.088

	// Left heavy gearhead standard.
	m.darkIron.addBox(mphgVec3{leftX - 0.012, bedY + 0.036, axisZ}, mphgVec3{0.024, 0.072, 0.044})
	m.brass.addCylinder(
		mphgVec3{leftX - 0.028, axisY, axisZ},
		mphgVec3{leftX + 0.002, axisY, axisZ},
		0.014, 0.014, segs/2+4, true, true,
	)
	// Right swing-gate bearing standard.
	m.darkIron.addBox(mphgVec3{rightX + 0.012, bedY + 0.032, axisZ}, mphgVec3{0.018, 0.064, 0.036})
	m.brass.addCylinder(
		mphgVec3{rightX, axisY, axisZ},
		mphgVec3{rightX + 0.026, axisY, axisZ},
		0.011, 0.011, segs/2+4, true, true,
	)

	// Exposed brass mandrel shaft and tapered drum.
	m.brass.addCylinder(
		mphgVec3{leftX, axisY, axisZ},
		mphgVec3{rightX, axisY, axisZ},
		0.006, 0.006, segs/2+4, false, false,
	)
	mandrelX0 := -0.068
	mandrelX1 := 0.068
	m.brass.addCylinder(
		mphgVec3{mandrelX0 - 0.012, axisY, axisZ},
		mphgVec3{mandrelX1 + 0.008, axisY, axisZ},
		0.028, 0.025, segs, true, true,
	)

	// Black wax cylinder mounted snugly on the brass mandrel.
	cylX0 := mandrelX0 + 0.004
	cylX1 := mandrelX1 - 0.004
	m.shellac.addCylinder(
		mphgVec3{cylX0, axisY, axisZ},
		mphgVec3{cylX1, axisY, axisZ},
		0.0315, 0.0295, segs, true, true,
	)
	// Fine groove rings along the wax cylinder and crimson identification band at left edge.
	m.labelRed.addCylinder(
		mphgVec3{cylX0, axisY, axisZ},
		mphgVec3{cylX0 + 0.010, axisY, axisZ},
		0.0320, 0.0318, segs, false, false,
	)
	for i := 0; i < 7; i++ {
		fx := cylX0 + 0.018 + float64(i)*0.015
		r := 0.0315 - (fx-cylX0)/(cylX1-cylX0)*0.002
		m.shellac.addTorus(mphgVec3{fx, axisY, axisZ}, mphgVec3{1, 0, 0}, r, 0.0006, segs, 4)
	}

	// Exposed brass drive pulley & spur gears on left side.
	gearX := leftX - 0.026
	m.brass.addCylinder(
		mphgVec3{gearX - 0.008, axisY, axisZ},
		mphgVec3{gearX, axisY, axisZ},
		0.026, 0.026, segs, true, true,
	)
	// Secondary meshing gear on rear feed screw.
	feedZ := axisZ - 0.052
	feedY := axisY - 0.012
	m.brass.addCylinder(
		mphgVec3{gearX - 0.008, feedY, feedZ},
		mphgVec3{gearX, feedY, feedZ},
		0.018, 0.018, segs, true, true,
	)
	// Geared horizontal brass feed screw & rear cast-iron guide rod.
	m.brass.addCylinder(
		mphgVec3{leftX - 0.024, feedY, feedZ},
		mphgVec3{rightX + 0.016, feedY, feedZ},
		0.0055, 0.0055, segs/2+4, true, true,
	)
	for i := 0; i < 12; i++ {
		tx := leftX + 0.012 + float64(i)*0.014
		m.brass.addTorus(mphgVec3{tx, feedY, feedZ}, mphgVec3{1, 0, 0}, 0.0058, 0.0012, 12, 4)
	}
	m.darkIron.addCylinder(
		mphgVec3{leftX - 0.012, bedY + 0.024, feedZ - 0.018},
		mphgVec3{rightX + 0.012, bedY + 0.024, feedZ - 0.018},
		0.0042, 0.0042, 10, true, true,
	)

	// Sliding reproducer carriage & brass diaphragm resting atop the wax cylinder.
	carrX := rng.rangeFloat(-0.025, 0.025)
	m.darkIron.addBox(mphgVec3{carrX, feedY + 0.012, feedZ}, mphgVec3{0.028, 0.024, 0.026})
	m.darkIron.addBox(mphgVec3{carrX, axisY + 0.034, (axisZ + feedZ) * 0.5}, mphgVec3{0.022, 0.012, 0.062})
	reproTop := mphgVec3{carrX, axisY + 0.044, axisZ}
	m.brass.addCylinder(
		mphgVec3{carrX, axisY + 0.032, axisZ},
		reproTop,
		0.018, 0.018, segs, true, true,
	)
	// Stylus pin touching cylinder.
	m.darkIron.addCylinder(
		mphgVec3{carrX, axisY + 0.030, axisZ},
		mphgVec3{carrX, axisY + 0.033, axisZ},
		0.0022, 0.0012, 8, true, true,
	)

	// Curved dark-iron horn support crane mounted at rear of bedplate.
	craneBase := mphgVec3{-0.045, bedY, -bedD*0.5 + 0.016}
	m.brass.addCylinder(craneBase, mphgVec3{craneBase.x, craneBase.y + 0.018, craneBase.z}, 0.011, 0.008, 12, false, true)
	cranePts := []mphgVec3{
		craneBase,
		{craneBase.x, bedY + 0.145, craneBase.z},
		{craneBase.x + 0.015, bedY + 0.245, craneBase.z + 0.035},
		{carrX, bedY + 0.285, axisZ + 0.075},
	}
	craneRads := []float64{0.0045, 0.0042, 0.0038, 0.0032}
	m.darkIron.addSweptTube(cranePts, craneRads, 10, false, true)

	// Black-and-brass tapered cone horn coupled to the reproducer neck, rotated by -horn-angle.
	hornYaw := opts.HornAngle * math.Pi / 180.0
	neckStart := mphgVec3{carrX, reproTop.y, axisZ}
	neckDir := mphgRotY(mphgVec3{0, 0.58, 0.82}, hornYaw)
	neckDir = mphgNorm(neckDir)
	neckEnd := mphgAdd(neckStart, mphgScale(neckDir, 0.048))

	// Flexible elbow coupling tube.
	elbowPts := []mphgVec3{
		neckStart,
		mphgAdd(neckStart, mphgVec3{0, 0.028, 0}),
		neckEnd,
	}
	m.darkIron.addSweptTube(elbowPts, []float64{0.008, 0.0085, 0.011}, segs/2+4, true, true)

	// Long dark-enameled iron cone section + flared spun-brass bell section.
	coneLen := 0.21
	bellLen := 0.115
	coneEnd := mphgAdd(neckEnd, mphgScale(neckDir, coneLen))
	bellEnd := mphgAdd(coneEnd, mphgScale(neckDir, bellLen))

	// Black iron tapered cone.
	m.darkIron.addCylinder(neckEnd, coneEnd, 0.011, 0.048, segs, false, false)
	// Brass seam ring between cone and bell.
	m.brass.addTorus(coneEnd, neckDir, 0.049, 0.0032, segs, 6)

	// Double-walled spun-brass flared bell.
	bellSteps := 10
	bellPts := make([]mphgVec3, bellSteps)
	bellRads := make([]float64, bellSteps)
	bellFlutes := make([]float64, bellSteps)
	for i := 0; i < bellSteps; i++ {
		t := float64(i) / float64(bellSteps-1)
		bellPts[i] = mphgLerp(coneEnd, bellEnd, t)
		bellRads[i] = 0.048 + 0.068*math.Pow(t, 1.85)
		bellFlutes[i] = 0 // smooth spun brass bell on Edison cylinder phonograph
	}
	m.brass.addFlutedHorn(bellPts, bellRads, bellFlutes, 8, segs, 0.0028)

	// Vertical brass suspension rod from crane tip down to cone midpoint.
	coneMid := mphgLerp(neckEnd, coneEnd, 0.65)
	m.brass.addCylinder(cranePts[len(cranePts)-1], coneMid, 0.0022, 0.0022, 8, true, true)
	m.brass.addTorus(coneMid, neckDir, 0.036, 0.003, segs/2+4, 6)
}

// mphgBuildVictrola builds a freestanding parlor upright mahogany Victrola floor cabinet on cabriole legs.
func mphgBuildVictrola(m *mphgMaterials, opts mphgOptions, rng *mphgPRNG) {
	segs := opts.Segments
	cabW, cabD := 0.50, 0.46
	legH := 0.20
	lowerBayH := 0.36
	upperBayH := 0.34
	deckBoxH := 0.11

	// 4 curved S-profile cabriole legs grounded at Y = 0 with brass ferrules.
	legOffX := cabW*0.5 - 0.038
	legOffZ := cabD*0.5 - 0.038
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			footPos := mphgVec3{sx * (legOffX + 0.010), 0.008, sz * (legOffZ + 0.010)}
			// Brass caster foot pad.
			m.brass.addCylinder(
				mphgVec3{footPos.x, 0, footPos.z},
				mphgVec3{footPos.x, 0.016, footPos.z},
				0.015, 0.013, segs/2+4, true, true,
			)
			// Cabriole S-curve shaft.
			pts := []mphgVec3{
				{footPos.x, 0.015, footPos.z},
				{sx * (legOffX - 0.006), legH * 0.32, sz * (legOffZ - 0.006)},
				{sx * (legOffX + 0.014), legH * 0.68, sz * (legOffZ + 0.014)},
				{sx * legOffX, legH + 0.010, sz * legOffZ},
			}
			rads := []float64{0.014, 0.018, 0.025, 0.026}
			m.woodTrim.addSweptTube(pts, rads, segs/2+4, false, true)
		}
	}

	// Lower apron skirt & base shelf platform.
	yBase := legH
	m.woodTrim.addBox(mphgVec3{0, yBase + 0.018, 0}, mphgVec3{cabW + 0.024, 0.036, cabD + 0.024})
	yLower := yBase + 0.036

	// Lower record-sleeve storage cabinet bay (back wall, left/right walls, center divider, bottom/top shelves).
	wallT := 0.024
	m.woodCabinet.addBox(mphgVec3{-cabW*0.5 + wallT*0.5, yLower + lowerBayH*0.5, 0}, mphgVec3{wallT, lowerBayH, cabD})
	m.woodCabinet.addBox(mphgVec3{cabW*0.5 - wallT*0.5, yLower + lowerBayH*0.5, 0}, mphgVec3{wallT, lowerBayH, cabD})
	m.woodCabinet.addBox(mphgVec3{0, yLower + lowerBayH*0.5, -cabD*0.5 + wallT*0.5}, mphgVec3{cabW - 2*wallT, lowerBayH, wallT})
	// Center vertical divider in record shelf.
	m.woodCabinet.addBox(mphgVec3{0, yLower + lowerBayH*0.5, -0.01}, mphgVec3{0.018, lowerBayH, cabD - 0.04})

	// Upright vintage 78-rpm record sleeves stored on the lower shelf (left and right bays).
	sleeveDepth := cabD - 0.09
	sleeveH := lowerBayH - 0.045
	for _, baySide := range []float64{-1, 1} {
		bayCenterX := baySide * (cabW * 0.24)
		for k := -3; k <= 3; k++ {
			sx := bayCenterX + float64(k)*0.022
			hVar := sleeveH * rng.rangeFloat(0.88, 1.0)
			tilt := rng.rangeFloat(-0.045, 0.045)
			ux := mphgRotZ(mphgVec3{1, 0, 0}, tilt)
			uy := mphgRotZ(mphgVec3{0, 1, 0}, tilt)
			uz := mphgVec3{0, 0, 1}
			pos := mphgVec3{sx, yLower + hVar*0.5 + 0.004, 0.012}
			sz := mphgVec3{0.011, hVar, sleeveDepth}
			switch (k + 4) % 3 {
			case 0:
				m.paperCream.addOrientedBox(pos, sz, ux, uy, uz)
			case 1:
				m.labelRed.addOrientedBox(pos, sz, ux, uy, uz)
			default:
				m.woodTrim.addOrientedBox(pos, sz, ux, uy, uz)
			}
		}
	}

	// Mid waist molding shelf separating lower record bay and upper acoustic horn bay.
	yMid := yLower + lowerBayH
	m.woodTrim.addBox(mphgVec3{0, yMid + 0.016, 0}, mphgVec3{cabW + 0.020, 0.032, cabD + 0.020})
	yUpper := yMid + 0.032

	// Upper acoustic horn cabinet bay walls & dark internal horn throat recess.
	m.woodCabinet.addBox(mphgVec3{-cabW*0.5 + wallT*0.5, yUpper + upperBayH*0.5, 0}, mphgVec3{wallT, upperBayH, cabD})
	m.woodCabinet.addBox(mphgVec3{cabW*0.5 - wallT*0.5, yUpper + upperBayH*0.5, 0}, mphgVec3{wallT, upperBayH, cabD})
	m.woodCabinet.addBox(mphgVec3{0, yUpper + upperBayH*0.5, -cabD*0.5 + wallT*0.5}, mphgVec3{cabW - 2*wallT, upperBayH, wallT})
	// Internal dark acoustic horn throat baffle behind louvers.
	m.darkIron.addBox(mphgVec3{0, yUpper + upperBayH*0.5, 0.05}, mphgVec3{cabW - 0.07, upperBayH - 0.04, 0.04})

	// Horizontal acoustic louvers inside the upper horn mouth.
	louverCount := 6
	for i := 0; i < louverCount; i++ {
		ly := yUpper + 0.045 + float64(i)*(upperBayH-0.09)/float64(louverCount-1)
		ux := mphgVec3{1, 0, 0}
		uy := mphgRotX(mphgVec3{0, 1, 0}, -0.32)
		uz := mphgRotX(mphgVec3{0, 0, 1}, -0.32)
		m.woodTrim.addOrientedBox(mphgVec3{0, ly, cabD*0.5 - 0.045}, mphgVec3{cabW - 0.075, 0.010, 0.038}, ux, uy, uz)
	}

	// Louvered double acoustic front doors (slightly ajar for authentic visual silhouette).
	doorW := (cabW - 0.058) * 0.5
	doorH := upperBayH - 0.016
	doorThick := 0.018
	for _, side := range []float64{-1, 1} {
		hingeX := side * (cabW*0.5 - 0.026)
		hingeZ := cabD*0.5 - 0.008
		openRad := side * rng.rangeFloat(0.28, 0.55)
		// Door local X points inward from hinge toward center.
		inward := mphgRotY(mphgVec3{-side, 0, 0}, openRad)
		outwardZ := mphgRotY(mphgVec3{0, 0, 1}, openRad)
		doorCenter := mphgAdd(mphgVec3{hingeX, yUpper + upperBayH*0.5, hingeZ}, mphgScale(inward, doorW*0.5))
		m.woodCabinet.addOrientedBox(doorCenter, mphgVec3{doorW, doorH, doorThick}, inward, mphgVec3{0, 1, 0}, outwardZ)
		// Molded door trim border.
		m.woodTrim.addOrientedBox(
			mphgAdd(doorCenter, mphgScale(outwardZ, doorThick*0.45)),
			mphgVec3{doorW - 0.026, doorH - 0.028, 0.006},
			inward, mphgVec3{0, 1, 0}, outwardZ,
		)
		// Brass door knob near inner meeting edge.
		knobBase := mphgAdd(doorCenter, mphgAdd(mphgScale(inward, doorW*0.36), mphgScale(outwardZ, doorThick*0.55)))
		knobTip := mphgAdd(knobBase, mphgScale(outwardZ, 0.020))
		m.brass.addCylinder(knobBase, knobTip, 0.006, 0.011, 12, true, true)
		// Top & bottom brass hinges.
		for _, hy := range []float64{yUpper + 0.045, yUpper + upperBayH - 0.045} {
			m.brass.addCylinder(
				mphgVec3{hingeX, hy - 0.014, hingeZ + 0.004},
				mphgVec3{hingeX, hy + 0.014, hingeZ + 0.004},
				0.005, 0.005, 8, true, true,
			)
		}
	}

	// Decorative front corner pilasters running full cabinet height.
	pilStartY := yLower
	pilEndY := yUpper + upperBayH + deckBoxH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.woodTrim.addCylinder(
				mphgVec3{sx * (cabW*0.5 - 0.008), pilStartY, sz * (cabD*0.5 - 0.008)},
				mphgVec3{sx * (cabW*0.5 - 0.008), pilEndY, sz * (cabD*0.5 - 0.008)},
				0.016, 0.016, segs/2+4, true, true,
			)
		}
	}

	// Upper turntable motor compartment box & crown rim.
	yDeckBase := yUpper + upperBayH
	m.woodCabinet.addBox(mphgVec3{0, yDeckBase + deckBoxH*0.5, 0}, mphgVec3{cabW, deckBoxH, cabD})
	yRim := yDeckBase + deckBoxH
	m.woodTrim.addBox(mphgVec3{0, yRim + 0.010, 0}, mphgVec3{cabW + 0.024, 0.020, cabD + 0.024})
	deckY := yRim + 0.020

	// Side winding crank on right (+X) face of motor box.
	mphgAddCrank(m, mphgVec3{cabW * 0.5, yDeckBase + deckBoxH*0.5, 0.02}, segs, rng.rangeFloat(-0.3, 0.3))

	// Recessed turntable platter, green felt, shellac record, crimson label, and tonearm on top deck.
	mphgAddTurntable(m, mphgVec3{-0.015, deckY, 0.015}, 0.145, segs)
	recordTopY := deckY + 0.0305

	// Brass tonearm pivoting from rear-right corner onto record.
	armBase := mphgVec3{0.155, deckY, -0.135}
	m.brass.addCylinder(armBase, mphgVec3{armBase.x, deckY + 0.052, armBase.z}, 0.020, 0.015, segs/2+4, false, true)
	needlePos := mphgVec3{0.038, recordTopY + 0.001, 0.045}
	reproPos := mphgVec3{needlePos.x + 0.008, needlePos.y + 0.022, needlePos.z - 0.008}
	m.brass.addSweptTube(
		[]mphgVec3{
			{armBase.x, deckY + 0.048, armBase.z},
			{0.125, deckY + 0.056, -0.055},
			{0.082, deckY + 0.050, 0.008},
			reproPos,
		},
		[]float64{0.013, 0.011, 0.009, 0.0075},
		segs/2+4, true, true,
	)
	m.brass.addCylinder(
		mphgAdd(reproPos, mphgVec3{-0.007, 0, 0.007}),
		mphgAdd(reproPos, mphgVec3{0.007, 0, -0.007}),
		0.020, 0.020, segs, true, true,
	)
	m.darkIron.addCylinder(
		mphgAdd(reproPos, mphgVec3{-0.002, -0.014, 0.003}),
		needlePos,
		0.0018, 0.0007, 8, true, true,
	)
	// Brass needle cups at front-right corner of deck.
	m.brass.addCylinder(mphgVec3{0.175, deckY, 0.145}, mphgVec3{0.175, deckY + 0.010, 0.145}, 0.016, 0.016, 12, false, true)
	m.brass.addCylinder(mphgVec3{0.135, deckY, 0.155}, mphgVec3{0.135, deckY + 0.010, 0.155}, 0.014, 0.014, 12, false, true)

	// Hinged top lid propped open by opts.LidAngle degrees along rear edge (-Z).
	hingeY := deckY
	hingeZ := -cabD*0.5 - 0.004
	lidRad := opts.LidAngle * math.Pi / 180.0
	// Local lid axes rotated backward around +X (negative X rotation lifts front +Z edge upward).
	lidX := mphgVec3{1, 0, 0}
	lidY := mphgRotX(mphgVec3{0, 1, 0}, -lidRad)
	lidZ := mphgRotX(mphgVec3{0, 0, 1}, -lidRad)

	lidW := cabW + 0.022
	lidD := cabD + 0.022
	lidH := 0.056

	// Main lid skirt and stepped domed top crown.
	lidCenter := mphgAdd(
		mphgVec3{0, hingeY, hingeZ},
		mphgAdd(mphgScale(lidZ, lidD*0.5), mphgScale(lidY, lidH*0.5)),
	)
	m.woodCabinet.addOrientedBox(lidCenter, mphgVec3{lidW, lidH, lidD}, lidX, lidY, lidZ)
	lidCrownCenter := mphgAdd(lidCenter, mphgScale(lidY, lidH*0.5+0.011))
	m.woodTrim.addOrientedBox(lidCrownCenter, mphgVec3{lidW - 0.042, 0.022, lidD - 0.042}, lidX, lidY, lidZ)

	// Rear brass lid hinges.
	for _, hx := range []float64{-cabW * 0.34, cabW * 0.34} {
		m.brass.addCylinder(
			mphgVec3{hx - 0.018, hingeY, hingeZ},
			mphgVec3{hx + 0.018, hingeY, hingeZ},
			0.006, 0.006, 8, true, true,
		)
	}

	// Articulated brass lid-stay prop strut on the left (-X) side when lid is open.
	if opts.LidAngle > 5.0 {
		stayBase := mphgVec3{-cabW*0.5 + 0.022, deckY + 0.004, -0.02}
		stayTop := mphgAdd(
			mphgVec3{-cabW*0.5 + 0.022, hingeY, hingeZ},
			mphgAdd(mphgScale(lidZ, lidD*0.48), mphgScale(lidY, 0.008)),
		)
		m.brass.addCylinder(stayBase, stayTop, 0.0042, 0.0042, 8, true, true)
		m.brass.addTorus(stayBase, mphgVec3{1, 0, 0}, 0.006, 0.0022, 10, 6)
		m.brass.addTorus(stayTop, mphgVec3{1, 0, 0}, 0.006, 0.0022, 10, 6)
	}
}

func mphgBuild(opts mphgOptions) (*scenemodel.Built, mphgReport, error) {
	if !mphgValidStyle(opts.Style) {
		return nil, mphgReport{}, fmt.Errorf("gen mesh gramophone: invalid style %q", opts.Style)
	}

	rng := mphgNewPRNG(opts.Seed)
	mats := mphgNewMaterials()

	switch opts.Style {
	case "cylinder":
		mphgBuildCylinder(mats, opts, rng)
	case "victrola":
		mphgBuildVictrola(mats, opts, rng)
	default:
		mphgBuildGramophone(mats, opts, rng)
	}

	// Ground geometry at Y = 0 and measure canonical bounding box.
	minB, maxB := mphgComputeBounds(mats.all())
	if !math.IsInf(minB[1], 0) {
		shiftY := float32(-minB[1])
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
		maxB[1] -= minB[1]
		minB[1] = 0
	}

	// Scale to requested dimensions if specified (0 means keep canonical proportions).
	curW := maxB[0] - minB[0]
	curH := maxB[1] - minB[1]
	curD := maxB[2] - minB[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && curW > 1e-6 {
		sx = opts.Width / curW
	}
	if opts.Height > 0 && curH > 1e-6 {
		sy = opts.Height / curH
	}
	if opts.Depth > 0 && curD > 1e-6 {
		sz = opts.Depth / curD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, sub := range mats.all() {
			sub.scaleXYZ(sx, sy, sz)
		}
		minB, maxB = mphgComputeBounds(mats.all())
		if !math.IsInf(minB[1], 0) && math.Abs(minB[1]) > 1e-9 {
			shiftY := float32(-minB[1])
			for _, sub := range mats.all() {
				for i := range sub.positions {
					sub.positions[i].Y += shiftY
				}
			}
			minB, maxB = mphgComputeBounds(mats.all())
		}
	}

	// Style-specific wood tones (antique oak for Edison cylinder, polished mahogany for gramophone & victrola).
	woodBaseCol := mphgHexColor(0x5A, 0x24, 0x16)
	woodBaseRough := float32(0.34)
	woodTrimCol := mphgHexColor(0x3A, 0x16, 0x0D)
	woodTrimRough := float32(0.40)
	if opts.Style == "cylinder" {
		woodBaseCol = mphgHexColor(0x7E, 0x55, 0x2B)
		woodBaseRough = 0.48
		woodTrimCol = mphgHexColor(0x4D, 0x32, 0x19)
		woodTrimRough = 0.52
	}

	matDefs := []struct {
		sub *mphgSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.woodCabinet,
			mat: scenemodel.Material{
				Name:      "phonograph_wood_cabinet",
				BaseColor: woodBaseCol,
				Metallic:  0.02,
				Roughness: woodBaseRough,
			},
		},
		{
			sub: mats.woodTrim,
			mat: scenemodel.Material{
				Name:      "phonograph_wood_trim",
				BaseColor: woodTrimCol,
				Metallic:  0.02,
				Roughness: woodTrimRough,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "phonograph_brass",
				BaseColor: mphgHexColor(0xD4, 0xA4, 0x4A),
				Metallic:  0.90,
				Roughness: 0.26,
			},
		},
		{
			sub: mats.darkIron,
			mat: scenemodel.Material{
				Name:        "phonograph_dark_iron",
				DoubleSided: true,
				BaseColor:   mphgHexColor(0x23, 0x25, 0x2A),
				Metallic:    0.82,
				Roughness:   0.42,
			},
		},
		{
			sub: mats.shellac,
			mat: scenemodel.Material{
				Name:      "phonograph_shellac",
				BaseColor: mphgHexColor(0x12, 0x12, 0x15),
				Metallic:  0.06,
				Roughness: 0.18,
			},
		},
		{
			sub: mats.labelRed,
			mat: scenemodel.Material{
				Name:      "phonograph_label_crimson",
				BaseColor: mphgHexColor(0x9C, 0x1B, 0x22),
				Metallic:  0.02,
				Roughness: 0.58,
			},
		},
		{
			sub: mats.feltGreen,
			mat: scenemodel.Material{
				Name:      "phonograph_felt_green",
				BaseColor: mphgHexColor(0x1A, 0x4F, 0x2E),
				Metallic:  0.0,
				Roughness: 0.92,
			},
		},
		{
			sub: mats.paperCream,
			mat: scenemodel.Material{
				Name:      "phonograph_paper_cream",
				BaseColor: mphgHexColor(0xD8, 0xC8, 0xA6),
				Metallic:  0.0,
				Roughness: 0.85,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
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
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("phonograph")
	if err := root.AddChild(node); err != nil {
		return nil, mphgReport{}, fmt.Errorf("gen mesh gramophone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"phonograph": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "phonograph",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	if totalVerts == 0 {
		minB = [3]float64{}
		maxB = [3]float64{}
	}

	rep := mphgReport{
		Style:     opts.Style,
		Width:     mphgCleanZero(maxB[0] - minB[0]),
		Depth:     mphgCleanZero(maxB[2] - minB[2]),
		Height:    mphgCleanZero(maxB[1] - minB[1]),
		HornAngle: opts.HornAngle,
		LidAngle:  opts.LidAngle,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mphgCleanVec3(minB),
		BoundsMax: mphgCleanVec3(maxB),
	}
	return built, rep, nil
}

func mphgComputeBounds(subs []*mphgSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

func mphgWriteGLB(outPath string, opts mphgOptions) (mphgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mphgReport{}, errors.New("gen mesh gramophone: output path is required")
	}

	built, rep, err := mphgBuild(opts)
	if err != nil {
		return mphgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mphgReport{}, fmt.Errorf("gen mesh gramophone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mphgReport{}, fmt.Errorf("gen mesh gramophone: mkdir: %w", err)
	}
	if err := mphgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mphgReport{}, fmt.Errorf("gen mesh gramophone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mphgHexColor(r, g, b uint8) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mphgSRGBToLinear(float64(r) / 255.0)),
		Y: float32(mphgSRGBToLinear(float64(g) / 255.0)),
		Z: float32(mphgSRGBToLinear(float64(b) / 255.0)),
		W: 1.0,
	}
}

func mphgSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mphgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mphgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mphgCleanZero(v[0]), mphgCleanZero(v[1]), mphgCleanZero(v[2])}
}

func mphgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgramophone-*.tmp")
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
