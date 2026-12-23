package meshgo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const (
	mglpsStyleSoccer   = "soccer"
	mglpsStyleFootball = "football"
	mglpsStyleHockey   = "hockey"

	mglpsDefaultStyle = mglpsStyleSoccer
	mglpsDefaultSeed  = int64(1)

	mglpsMinWidth  = 1.0
	mglpsMaxWidth  = 12.0
	mglpsMinDepth  = 0.5
	mglpsMaxDepth  = 5.0
	mglpsMinHeight = 0.8
	mglpsMaxHeight = 15.0
)

var MeshgoalpostCommand = &clikit.Command{
	Name:    "meshgoalpost",
	Summary: "Generate procedural stadium soccer goal, American football uprights, and ice hockey goal cage GLBs",
	Define:  mglpsDefine,
}

type mglpsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Ball   bool
	Seed   int64
}

type mglpsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Ball      bool       `json:"ball"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mglpsResult struct {
	clikit.Result
	mglpsReport
}

func mglpsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		ball    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mglpsDefaultStyle, "goalpost `style`: soccer, football, or hockey")
	fs.Float64Var(&width, "width", 0, "goal mouth or upright `width` in meters (0 uses style default; 1.0..12.0)")
	fs.Float64Var(&depth, "depth", 0, "goal net or gooseneck `depth` in meters (0 uses style default; 0.5..5.0)")
	fs.Float64Var(&height, "height", 0, "overall goal or upright `height` in meters (0 uses style default; 0.8..15.0)")
	fs.BoolVar(&ball, "ball", true, "include sport-appropriate soccer ball, football, or hockey puck near goal mouth")
	fs.Int64Var(&seed, "seed", mglpsDefaultSeed, "deterministic PRNG `seed` for subtle net, ribbon, and ball variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh goalpost takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh goalpost needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case mglpsStyleSoccer, mglpsStyleFootball, mglpsStyleHockey:
		default:
			return clikit.Usagef("-style must be soccer, football, or hockey, got %q", style)
		}

		if !mglpsIsFinite(width) || (width != 0 && (width < mglpsMinWidth || width > mglpsMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mglpsMinWidth, mglpsMaxWidth, width)
		}
		if !mglpsIsFinite(depth) || (depth != 0 && (depth < mglpsMinDepth || depth > mglpsMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mglpsMinDepth, mglpsMaxDepth, depth)
		}
		if !mglpsIsFinite(height) || (height != 0 && (height < mglpsMinHeight || height > mglpsMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mglpsMinHeight, mglpsMaxHeight, height)
		}

		opts := mglpsOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Ball:   ball,
			Seed:   seed,
		}

		rep, err := mglpsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mglpsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgoalpost"},
			mglpsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, ball=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Ball, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mglpsConfig struct {
	style  string
	width  float64
	depth  float64
	height float64
	ball   bool
	seed   int64
}

func mglpsStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mglpsStyleFootball:
		return 5.64, 2.20, 10.67
	case mglpsStyleHockey:
		return 1.83, 1.12, 1.22
	default: // soccer
		return 7.32, 2.40, 2.44
	}
}

func mglpsNormalizeOptions(opts mglpsOptions) (mglpsConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mglpsDefaultStyle
	}
	switch style {
	case mglpsStyleSoccer, mglpsStyleFootball, mglpsStyleHockey:
	default:
		return mglpsConfig{}, fmt.Errorf("gen mesh goalpost: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mglpsStyleDefaults(style)
	w := opts.Width
	if w == 0 {
		w = defW
	}
	if !mglpsIsFinite(w) || w < mglpsMinWidth || w > mglpsMaxWidth {
		return mglpsConfig{}, fmt.Errorf("gen mesh goalpost: width must be in [%.1f, %.1f], got %v", mglpsMinWidth, mglpsMaxWidth, opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	}
	if !mglpsIsFinite(d) || d < mglpsMinDepth || d > mglpsMaxDepth {
		return mglpsConfig{}, fmt.Errorf("gen mesh goalpost: depth must be in [%.1f, %.1f], got %v", mglpsMinDepth, mglpsMaxDepth, opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	}
	if !mglpsIsFinite(h) || h < mglpsMinHeight || h > mglpsMaxHeight {
		return mglpsConfig{}, fmt.Errorf("gen mesh goalpost: height must be in [%.1f, %.1f], got %v", mglpsMinHeight, mglpsMaxHeight, opts.Height)
	}

	return mglpsConfig{
		style:  style,
		width:  w,
		depth:  d,
		height: h,
		ball:   opts.Ball,
		seed:   opts.Seed,
	}, nil
}

// --- Geometry primitives & math helpers ---

type mglpsVec3 struct {
	x, y, z float64
}

func mglpsAdd(a, b mglpsVec3) mglpsVec3 { return mglpsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mglpsSub(a, b mglpsVec3) mglpsVec3 { return mglpsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mglpsMul(a mglpsVec3, s float64) mglpsVec3 {
	return mglpsVec3{a.x * s, a.y * s, a.z * s}
}
func mglpsDot(a, b mglpsVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mglpsCross(a, b mglpsVec3) mglpsVec3 {
	return mglpsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mglpsLen(a mglpsVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mglpsNorm(a mglpsVec3) mglpsVec3 {
	l := mglpsLen(a)
	if l <= 1e-12 || !mglpsIsFinite(l) {
		return mglpsVec3{0, 1, 0}
	}
	return mglpsVec3{a.x / l, a.y / l, a.z / l}
}
func mglpsLerp(a, b mglpsVec3, t float64) mglpsVec3 {
	return mglpsVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mglpsOrthoBasis(dir mglpsVec3) (right, up mglpsVec3) {
	d := mglpsNorm(dir)
	ref := mglpsVec3{0, 1, 0}
	if math.Abs(mglpsDot(d, ref)) > 0.92 {
		ref = mglpsVec3{1, 0, 0}
	}
	right = mglpsNorm(mglpsCross(ref, d))
	up = mglpsNorm(mglpsCross(d, right))
	return right, up
}

type mglpsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mglpsSubmesh) addVert(p, n mglpsVec3, u, v float64) uint32 {
	nn := mglpsNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mglpsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mglpsSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

// addBox adds an oriented rectangular prism centered at center with half-extents hx, hy, hz along axes ax, ay, az.
func (s *mglpsSubmesh) addBox(center, ax, ay, az mglpsVec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	ax = mglpsNorm(ax)
	ay = mglpsNorm(ay)
	az = mglpsNorm(az)
	ex := mglpsMul(ax, hx)
	ey := mglpsMul(ay, hy)
	ez := mglpsMul(az, hz)

	faces := []struct {
		n              mglpsVec3
		p0, p1, p2, p3 mglpsVec3
	}{
		// +Z
		{az,
			mglpsAdd(mglpsSub(mglpsSub(center, ex), ey), ez),
			mglpsAdd(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsAdd(mglpsAdd(mglpsAdd(center, ex), ey), ez),
			mglpsAdd(mglpsAdd(mglpsSub(center, ex), ey), ez),
		},
		// -Z
		{mglpsMul(az, -1),
			mglpsSub(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsSub(mglpsSub(mglpsSub(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsSub(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsAdd(center, ex), ey), ez),
		},
		// +X
		{ax,
			mglpsAdd(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsSub(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsAdd(center, ex), ey), ez),
			mglpsAdd(mglpsAdd(mglpsAdd(center, ex), ey), ez),
		},
		// -X
		{mglpsMul(ax, -1),
			mglpsSub(mglpsSub(mglpsSub(center, ex), ey), ez),
			mglpsAdd(mglpsSub(mglpsSub(center, ex), ey), ez),
			mglpsAdd(mglpsAdd(mglpsSub(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsSub(center, ex), ey), ez),
		},
		// +Y
		{ay,
			mglpsAdd(mglpsAdd(mglpsSub(center, ex), ey), ez),
			mglpsAdd(mglpsAdd(mglpsAdd(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsAdd(center, ex), ey), ez),
			mglpsSub(mglpsAdd(mglpsSub(center, ex), ey), ez),
		},
		// -Y
		{mglpsMul(ay, -1),
			mglpsSub(mglpsSub(mglpsSub(center, ex), ey), ez),
			mglpsSub(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsAdd(mglpsSub(mglpsAdd(center, ex), ey), ez),
			mglpsAdd(mglpsSub(mglpsSub(center, ex), ey), ez),
		},
	}

	for _, f := range faces {
		v0 := s.addVert(f.p0, f.n, 0, 0)
		v1 := s.addVert(f.p1, f.n, 1, 0)
		v2 := s.addVert(f.p2, f.n, 1, 1)
		v3 := s.addVert(f.p3, f.n, 0, 1)
		s.addQuad(v0, v1, v2, v3)
	}
}

func (s *mglpsSubmesh) addAABox(center mglpsVec3, hx, hy, hz float64) {
	s.addBox(center, mglpsVec3{1, 0, 0}, mglpsVec3{0, 1, 0}, mglpsVec3{0, 0, 1}, hx, hy, hz)
}

// addCylinder adds a tapered or uniform cylinder from p0 to p1 with optional end caps.
func (s *mglpsSubmesh) addCylinder(p0, p1 mglpsVec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	axis := mglpsSub(p1, p0)
	length := mglpsLen(axis)
	if length <= 1e-6 || sides < 3 {
		return
	}
	dir := mglpsMul(axis, 1.0/length)
	right, up := mglpsOrthoBasis(dir)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, sides+1)
	ring1 := make([]uint32, sides+1)

	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mglpsAdd(mglpsMul(right, ca), mglpsMul(up, sa))
		n := mglpsNorm(mglpsAdd(radial, mglpsMul(dir, slope)))

		q0 := mglpsAdd(p0, mglpsMul(radial, r0))
		q1 := mglpsAdd(p1, mglpsMul(radial, r1))
		ring0[i] = s.addVert(q0, n, u, 0)
		ring1[i] = s.addVert(q1, n, u, length)
	}

	for i := 0; i < sides; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mglpsMul(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglpsAdd(mglpsMul(right, ca), mglpsMul(up, sa))
			capRing[i] = s.addVert(mglpsAdd(p0, mglpsMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			s.addTri(cIdx, capRing[(i+1)%sides], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, dir, 0.5, 0.5)
		capRing := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := float64(i) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglpsAdd(mglpsMul(right, ca), mglpsMul(up, sa))
			capRing[i] = s.addVert(mglpsAdd(p1, mglpsMul(radial, r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			s.addTri(cIdx, capRing[i], capRing[(i+1)%sides])
		}
	}
}

// addTubePath sweeps a circular cross-section along pts using parallel transport frames.
func (s *mglpsSubmesh) addTubePath(pts []mglpsVec3, radii []float64, sides int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || sides < 3 {
		return
	}
	getR := func(i int) float64 {
		if len(radii) == 1 {
			return radii[0]
		}
		if i < len(radii) {
			return radii[i]
		}
		return radii[len(radii)-1]
	}

	// Compute smooth tangents at each polyline vertex.
	tangents := make([]mglpsVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mglpsVec3
		switch {
		case i == 0:
			t = mglpsSub(pts[1], pts[0])
		case i == nPts-1:
			t = mglpsSub(pts[nPts-1], pts[nPts-2])
		default:
			t1 := mglpsNorm(mglpsSub(pts[i], pts[i-1]))
			t2 := mglpsNorm(mglpsSub(pts[i+1], pts[i]))
			t = mglpsAdd(t1, t2)
			if mglpsLen(t) < 1e-6 {
				t = t2
			}
		}
		tangents[i] = mglpsNorm(t)
	}

	// Parallel transport frame along polyline.
	rights := make([]mglpsVec3, nPts)
	ups := make([]mglpsVec3, nPts)
	rights[0], ups[0] = mglpsOrthoBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		prevT := tangents[i-1]
		currT := tangents[i]
		r := rights[i-1]
		// Project previous right onto plane perpendicular to currT.
		r = mglpsSub(r, mglpsMul(currT, mglpsDot(r, currT)))
		if mglpsLen(r) < 1e-6 {
			r, _ = mglpsOrthoBasis(currT)
		} else {
			r = mglpsNorm(r)
		}
		u := mglpsNorm(mglpsCross(currT, r))
		if mglpsDot(prevT, currT) < -0.99 {
			r, u = mglpsOrthoBasis(currT)
		}
		rights[i] = r
		ups[i] = u
	}

	rings := make([][]uint32, nPts)
	dist := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dist += mglpsLen(mglpsSub(pts[i], pts[i-1]))
		}
		r := getR(i)
		ring := make([]uint32, sides+1)
		for j := 0; j <= sides; j++ {
			u := float64(j) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglpsAdd(mglpsMul(rights[i], ca), mglpsMul(ups[i], sa))
			pos := mglpsAdd(pts[i], mglpsMul(radial, r))
			ring[j] = s.addVert(pos, radial, u, dist)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < sides; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && getR(0) > 1e-6 {
		n0 := mglpsMul(tangents[0], -1)
		cIdx := s.addVert(pts[0], n0, 0.5, 0.5)
		capR := make([]uint32, sides)
		r0 := getR(0)
		for j := 0; j < sides; j++ {
			ang := float64(j) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglpsAdd(mglpsMul(rights[0], ca), mglpsMul(ups[0], sa))
			capR[j] = s.addVert(mglpsAdd(pts[0], mglpsMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < sides; j++ {
			s.addTri(cIdx, capR[(j+1)%sides], capR[j])
		}
	}

	if capEnd && getR(nPts-1) > 1e-6 {
		n1 := tangents[nPts-1]
		cIdx := s.addVert(pts[nPts-1], n1, 0.5, 0.5)
		capR := make([]uint32, sides)
		r1 := getR(nPts - 1)
		for j := 0; j < sides; j++ {
			ang := float64(j) / float64(sides) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mglpsAdd(mglpsMul(rights[nPts-1], ca), mglpsMul(ups[nPts-1], sa))
			capR[j] = s.addVert(mglpsAdd(pts[nPts-1], mglpsMul(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < sides; j++ {
			s.addTri(cIdx, capR[j], capR[(j+1)%sides])
		}
	}
}

// addEllipsoid adds an oriented UV ellipsoid centered at center with semi-axes rx, ry, rz along ax, ay, az.
func (s *mglpsSubmesh) addEllipsoid(center, ax, ay, az mglpsVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	ax = mglpsNorm(ax)
	ay = mglpsNorm(ay)
	az = mglpsNorm(az)

	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			lx := cp * ct
			ly := sp
			lz := cp * st

			pos := mglpsAdd(center, mglpsAdd(mglpsMul(ax, lx*rx), mglpsAdd(mglpsMul(ay, ly*ry), mglpsMul(az, lz*rz))))
			// Ellipsoid surface normal in local frame is (lx/rx, ly/ry, lz/rz).
			n := mglpsAdd(mglpsMul(ax, lx/rx), mglpsAdd(mglpsMul(ay, ly/ry), mglpsMul(az, lz/rz)))
			row[j] = s.addVert(pos, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			s.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// addRibbon adds a thin solid ribbon strip defined by top and bottom edge polylines of equal length.
func (s *mglpsSubmesh) addRibbon(topPts, botPts []mglpsVec3, halfThick float64) {
	n := len(topPts)
	if n < 2 || len(botPts) != n {
		return
	}
	if halfThick < 1e-4 {
		halfThick = 0.002
	}

	frontTop := make([]uint32, n)
	frontBot := make([]uint32, n)
	backTop := make([]uint32, n)
	backBot := make([]uint32, n)

	for i := 0; i < n; i++ {
		u := float64(i) / float64(n-1)
		var tang mglpsVec3
		if i == 0 {
			tang = mglpsSub(topPts[1], topPts[0])
		} else if i == n-1 {
			tang = mglpsSub(topPts[n-1], topPts[n-2])
		} else {
			tang = mglpsSub(topPts[i+1], topPts[i-1])
		}
		vert := mglpsSub(topPts[i], botPts[i])
		nrm := mglpsNorm(mglpsCross(tang, vert))
		off := mglpsMul(nrm, halfThick)

		frontTop[i] = s.addVert(mglpsAdd(topPts[i], off), nrm, u, 1)
		frontBot[i] = s.addVert(mglpsAdd(botPts[i], off), nrm, u, 0)
		backTop[i] = s.addVert(mglpsSub(topPts[i], off), mglpsMul(nrm, -1), u, 1)
		backBot[i] = s.addVert(mglpsSub(botPts[i], off), mglpsMul(nrm, -1), u, 0)
	}

	for i := 0; i < n-1; i++ {
		s.addQuad(frontBot[i], frontBot[i+1], frontTop[i+1], frontTop[i])
		s.addQuad(backBot[i+1], backBot[i], backTop[i], backTop[i+1])
	}
}

// --- Material buckets ---

type mglpsMaterials struct {
	frame         *mglpsSubmesh
	hardware      *mglpsSubmesh
	net           *mglpsSubmesh
	padding       *mglpsSubmesh
	accent        *mglpsSubmesh
	ballPrimary   *mglpsSubmesh
	ballSecondary *mglpsSubmesh
}

func mglpsNewMaterials() *mglpsMaterials {
	return &mglpsMaterials{
		frame:         &mglpsSubmesh{},
		hardware:      &mglpsSubmesh{},
		net:           &mglpsSubmesh{},
		padding:       &mglpsSubmesh{},
		accent:        &mglpsSubmesh{},
		ballPrimary:   &mglpsSubmesh{},
		ballSecondary: &mglpsSubmesh{},
	}
}

// --- Style 1: Pro Stadium Soccer Goal ---

func mglpsBuildSoccer(cfg mglpsConfig, rng *mglpsRNG, mats *mglpsMaterials) {
	halfW := cfg.width * 0.5
	depth := cfg.depth
	height := cfg.height

	postR := math.Max(0.045, math.Min(0.075, cfg.height*0.025))
	elbowR := postR * 2.2
	baseR := postR * 0.55
	netCordR := math.Max(0.005, math.Min(0.009, cfg.width*0.00095))

	// Front goal mouth frame: left post -> rounded elbow -> crossbar -> rounded elbow -> right post (all at z = 0).
	var framePts []mglpsVec3
	framePts = append(framePts, mglpsVec3{-halfW, 0, 0})
	framePts = append(framePts, mglpsVec3{-halfW, height - elbowR, 0})
	const elbowSegs = 6
	for i := 1; i < elbowSegs; i++ {
		ang := math.Pi - float64(i)/float64(elbowSegs)*(math.Pi*0.5)
		framePts = append(framePts, mglpsVec3{
			-halfW + elbowR + elbowR*math.Cos(ang),
			height - elbowR + elbowR*math.Sin(ang),
			0,
		})
	}
	framePts = append(framePts, mglpsVec3{-halfW + elbowR, height, 0})
	framePts = append(framePts, mglpsVec3{halfW - elbowR, height, 0})
	for i := 1; i < elbowSegs; i++ {
		ang := math.Pi*0.5 - float64(i)/float64(elbowSegs)*(math.Pi*0.5)
		framePts = append(framePts, mglpsVec3{
			halfW - elbowR + elbowR*math.Cos(ang),
			height - elbowR + elbowR*math.Sin(ang),
			0,
		})
	}
	framePts = append(framePts, mglpsVec3{halfW, height - elbowR, 0})
	framePts = append(framePts, mglpsVec3{halfW, 0, 0})
	mats.frame.addTubePath(framePts, []float64{postR}, 14, true, true)

	// Ground socket collars and stadium accent rings at left & right front post bases.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mats.padding.addCylinder(mglpsVec3{x, 0, 0}, mglpsVec3{x, 0.055, 0}, postR*1.48, postR*1.36, 14, true, true)
		mats.accent.addCylinder(mglpsVec3{x, 0.055, 0}, mglpsVec3{x, 0.10, 0}, postR*1.12, postR*1.12, 14, false, true)
	}

	// Ground frame U-bar resting cleanly on Y = 0 (at y = baseR) connecting front posts around rear perimeter.
	backZ := -depth
	cornerR := math.Min(0.22, depth*0.18)
	var basePts []mglpsVec3
	basePts = append(basePts, mglpsVec3{-halfW, baseR, -postR * 0.6})
	basePts = append(basePts, mglpsVec3{-halfW, baseR, backZ + cornerR})
	for i := 1; i < 5; i++ {
		ang := math.Pi + float64(i)/5.0*(math.Pi*0.5)
		basePts = append(basePts, mglpsVec3{
			-halfW + cornerR + cornerR*math.Cos(ang),
			baseR,
			backZ + cornerR + cornerR*math.Sin(ang),
		})
	}
	basePts = append(basePts, mglpsVec3{-halfW + cornerR, baseR, backZ})
	basePts = append(basePts, mglpsVec3{halfW - cornerR, baseR, backZ})
	for i := 1; i < 5; i++ {
		ang := 1.5*math.Pi + float64(i)/5.0*(math.Pi*0.5)
		basePts = append(basePts, mglpsVec3{
			halfW - cornerR + cornerR*math.Cos(ang),
			baseR,
			backZ + cornerR + cornerR*math.Sin(ang),
		})
	}
	basePts = append(basePts, mglpsVec3{halfW, baseR, backZ + cornerR})
	basePts = append(basePts, mglpsVec3{halfW, baseR, -postR * 0.6})
	mats.hardware.addTubePath(basePts, []float64{baseR}, 10, true, true)

	// Weighted rear anchor plates & ground cleats along the back base bar.
	for _, frac := range []float64{-0.75, -0.25, 0.25, 0.75} {
		ax := frac * halfW
		mats.padding.addAABox(mglpsVec3{ax, 0.025, backZ}, 0.14, 0.025, 0.085)
		mats.hardware.addCylinder(mglpsVec3{ax, 0.05, backZ}, mglpsVec3{ax, 0.075, backZ}, 0.022, 0.018, 8, false, true)
	}

	// Curved upper D-brackets (pro stadium top net support arms) and rear free-hanging tension stanchions.
	topDepth := depth * 0.78
	stanchionZ := backZ - math.Min(0.45, depth*0.20)
	stanchionTopY := height + 0.36
	stanchionR := postR * 0.58

	for _, side := range []float64{-1, 1} {
		x := side * halfW
		// Upper D-bracket connecting front post to top-rear net corner.
		dPts := []mglpsVec3{
			{x, height - postR*1.6, -postR * 0.6},
			{x, height - postR*0.6, -topDepth * 0.45},
			{x, height - postR*0.2, -topDepth},
			{x, height * 0.72, -topDepth - (depth-topDepth)*0.45},
			{x, baseR, backZ + cornerR*0.5},
		}
		mats.hardware.addTubePath(dPts, []float64{baseR * 0.78}, 10, true, true)

		// Rear stadium stanchion pole behind back corner with tension pulley head.
		sx := side * (halfW + 0.18)
		mats.padding.addCylinder(mglpsVec3{sx, 0, stanchionZ}, mglpsVec3{sx, 0.05, stanchionZ}, stanchionR*1.6, stanchionR*1.4, 12, true, true)
		mats.hardware.addCylinder(mglpsVec3{sx, 0.04, stanchionZ}, mglpsVec3{sx, stanchionTopY, stanchionZ}, stanchionR, stanchionR*0.86, 12, false, true)
		mats.accent.addCylinder(mglpsVec3{sx, stanchionTopY - 0.06, stanchionZ}, mglpsVec3{sx, stanchionTopY + 0.03, stanchionZ}, stanchionR*1.25, stanchionR*1.0, 12, true, true)

		// Tension cable from stanchion pulley to top-rear net corner.
		mats.hardware.addCylinder(
			mglpsVec3{sx, stanchionTopY - 0.02, stanchionZ},
			mglpsVec3{x, height - postR*0.2, -topDepth},
			0.008, 0.008, 6, true, true,
		)
	}

	// Subtle seed-driven net sag parameters.
	roofSag := 0.05 + rng.float64()*0.04
	backSag := 0.06 + rng.float64()*0.05

	// Helper to evaluate a point on the roof net (u in [0,1] across X, v in [0,1] from front z=0 to rear z=-topDepth).
	roofPt := func(u, v float64) mglpsVec3 {
		x := -halfW + u*cfg.width
		z := -v * topDepth
		sag := math.Sin(u*math.Pi) * math.Sin(v*math.Pi) * roofSag
		y := height - postR*0.2*v - sag
		return mglpsVec3{x, y, z}
	}

	// Helper to evaluate a point on the back net (u in [0,1] across X, v in [0,1] from top to bottom).
	backPt := func(u, v float64) mglpsVec3 {
		x := -halfW + u*cfg.width
		y := (height-postR*0.2)*(1.0-v) + baseR*v
		zTop := -topDepth
		zBot := backZ
		// Smooth catenary drape from top-back bar to ground back bar.
		z := zTop*(1.0-v) + zBot*v - math.Sin(v*math.Pi)*backSag*(0.4+0.6*math.Sin(u*math.Pi))
		return mglpsVec3{x, y, z}
	}

	// Helper to evaluate side net point (side = -1 or +1, u in [0,1] front-to-back, v in [0,1] top-to-bottom).
	sidePt := func(side, u, v float64) mglpsVec3 {
		zMax := -(topDepth*(1.0-v) + depth*v)
		z := u * zMax
		y := height*(1.0-v) + baseR*v
		inward := math.Sin(u*math.Pi) * math.Sin(v*math.Pi) * 0.035
		x := side * (halfW - inward)
		return mglpsVec3{x, y, z}
	}

	// Woven-grid mesh net: roof strands.
	colsX := mglpsClampInt(int(math.Round(cfg.width/0.30)), 10, 28)
	rowsD := mglpsClampInt(int(math.Round(topDepth/0.28)), 4, 12)
	rowsH := mglpsClampInt(int(math.Round(height/0.26)), 6, 14)

	for i := 0; i <= colsX; i++ {
		u := float64(i) / float64(colsX)
		pts := make([]mglpsVec3, rowsD+1)
		for j := 0; j <= rowsD; j++ {
			pts[j] = roofPt(u, float64(j)/float64(rowsD))
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}
	for j := 1; j <= rowsD; j++ {
		v := float64(j) / float64(rowsD)
		pts := make([]mglpsVec3, colsX+1)
		for i := 0; i <= colsX; i++ {
			pts[i] = roofPt(float64(i)/float64(colsX), v)
		}
		r := netCordR
		if j == rowsD {
			r = netCordR * 1.45 // Reinforced top-rear tension rope.
		}
		mats.net.addTubePath(pts, []float64{r}, 4, false, false)
	}

	// Woven-grid mesh net: back wall strands.
	for i := 0; i <= colsX; i++ {
		u := float64(i) / float64(colsX)
		pts := make([]mglpsVec3, rowsH+1)
		for j := 0; j <= rowsH; j++ {
			pts[j] = backPt(u, float64(j)/float64(rowsH))
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}
	for j := 1; j <= rowsH; j++ {
		v := float64(j) / float64(rowsH)
		pts := make([]mglpsVec3, colsX+1)
		for i := 0; i <= colsX; i++ {
			pts[i] = backPt(float64(i)/float64(colsX), v)
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}

	// Woven-grid mesh net: left & right side walls.
	sideCols := mglpsClampInt(int(math.Round(depth/0.28)), 5, 12)
	for _, side := range []float64{-1, 1} {
		for i := 1; i <= sideCols; i++ {
			u := float64(i) / float64(sideCols)
			pts := make([]mglpsVec3, rowsH+1)
			for j := 0; j <= rowsH; j++ {
				pts[j] = sidePt(side, u, float64(j)/float64(rowsH))
			}
			mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
		}
		for j := 1; j <= rowsH; j++ {
			v := float64(j) / float64(rowsH)
			pts := make([]mglpsVec3, sideCols+1)
			for i := 0; i <= sideCols; i++ {
				pts[i] = sidePt(side, float64(i)/float64(sideCols), v)
			}
			mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
		}
	}

	// Optional paneled soccer ball resting near the goal mouth.
	if cfg.ball {
		ballR := 0.11 // FIFA size 5 radius (~11 cm)
		bx := (rng.float64()*2.0 - 1.0) * math.Min(1.2, halfW*0.45)
		bz := 0.65 + rng.float64()*0.55
		center := mglpsVec3{bx, ballR, bz}

		mats.ballPrimary.addEllipsoid(center, mglpsVec3{1, 0, 0}, mglpsVec3{0, 1, 0}, mglpsVec3{0, 0, 1}, ballR, ballR, ballR, 12, 18)

		// Classic dark pentagon accent patches arranged on icosahedral vertex directions.
		phi := (1.0 + math.Sqrt(5.0)) * 0.5
		patchDirs := []mglpsVec3{
			{0, 1, phi}, {0, -1, phi}, {0, 1, -phi}, {0, -1, -phi},
			{1, phi, 0}, {-1, phi, 0}, {1, -phi, 0}, {-1, -phi, 0},
			{phi, 0, 1}, {-phi, 0, 1}, {phi, 0, -1}, {-phi, 0, -1},
		}
		yaw := rng.float64() * 2.0 * math.Pi
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		for _, d := range patchDirs {
			rd := mglpsNorm(mglpsVec3{d.x*cy - d.z*sy, d.y, d.x*sy + d.z*cy})
			p0 := mglpsAdd(center, mglpsMul(rd, ballR*0.92))
			p1 := mglpsAdd(center, mglpsMul(rd, ballR*1.018))
			mats.ballSecondary.addCylinder(p0, p1, ballR*0.34, ballR*0.30, 5, false, true)
		}
	}
}

// --- Style 2: American Football Yellow Gooseneck Uprights ---

func mglpsBuildFootball(cfg mglpsConfig, rng *mglpsRNG, mats *mglpsMaterials) {
	halfW := cfg.width * 0.5
	depth := cfg.depth
	height := cfg.height

	// Regulation NFL crossbar is 3.05 m (10 ft) out of 10.67 m (35 ft); scale cleanly for custom heights.
	crossbarY := math.Min(3.05, height*0.34)
	if height-crossbarY < 0.45 {
		crossbarY = height * 0.35
	}

	mastR := math.Max(0.065, math.Min(0.11, cfg.width*0.017))
	barR := mastR * 0.72
	uprightR := mastR * 0.58
	elbowR := math.Min(0.28, halfW*0.18)

	// Bolted steel baseplate & anchor flange grounded at Y = 0 at z = -depth.
	baseZ := -depth
	mats.hardware.addCylinder(mglpsVec3{0, 0, baseZ}, mglpsVec3{0, 0.045, baseZ}, mastR*3.1, mastR*2.9, 16, true, true)
	mats.hardware.addCylinder(mglpsVec3{0, 0.045, baseZ}, mglpsVec3{0, 0.14, baseZ}, mastR*1.55, mastR*1.25, 16, false, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2.0 * math.Pi
		bx := math.Cos(ang) * mastR * 2.35
		bz := baseZ + math.Sin(ang)*mastR*2.35
		mats.hardware.addCylinder(mglpsVec3{bx, 0.045, bz}, mglpsVec3{bx, 0.085, bz}, 0.024, 0.024, 6, false, true)
	}

	// Cylindrical protective foam padding wrap around lower vertical mast.
	padBottom := 0.12
	padTop := math.Min(crossbarY*0.72, 2.25)
	padR := mastR * 2.05
	if padTop > padBottom+0.2 {
		mats.padding.addCylinder(mglpsVec3{0, padBottom, baseZ}, mglpsVec3{0, padTop, baseZ}, padR, padR, 18, true, true)
		// Strapped crimson collar bands around the foam pad.
		for _, frac := range []float64{0.15, 0.50, 0.85} {
			sy := padBottom + (padTop-padBottom)*frac
			mats.accent.addCylinder(mglpsVec3{0, sy - 0.03, baseZ}, mglpsVec3{0, sy + 0.03, baseZ}, padR*1.04, padR*1.04, 18, true, true)
		}
	}

	// Optic-yellow single-gooseneck support post sweeping smoothly from baseZ forward to z=0, y=crossbarY.
	const neckSegs = 22
	var neckPts []mglpsVec3
	var neckRadii []float64
	neckStartY := math.Max(0.10, padTop*0.85)
	neckPts = append(neckPts, mglpsVec3{0, 0.04, baseZ})
	neckRadii = append(neckRadii, mastR)
	// Cubic Bezier for authentic NFL gooseneck curve: rises vertically, curves forward, enters crossbar from below.
	p0 := mglpsVec3{0, neckStartY, baseZ}
	p1 := mglpsVec3{0, crossbarY * 0.96, baseZ}
	p2 := mglpsVec3{0, crossbarY * 0.82, -depth * 0.08}
	p3 := mglpsVec3{0, crossbarY, 0}
	for i := 0; i <= neckSegs; i++ {
		t := float64(i) / float64(neckSegs)
		u := 1.0 - t
		pt := mglpsAdd(
			mglpsMul(p0, u*u*u),
			mglpsAdd(
				mglpsMul(p1, 3*u*u*t),
				mglpsAdd(mglpsMul(p2, 3*u*t*t), mglpsMul(p3, t*t*t)),
			),
		)
		neckPts = append(neckPts, pt)
		neckRadii = append(neckRadii, mastR*(1.0-0.18*t))
	}
	mats.frame.addTubePath(neckPts, neckRadii, 16, true, true)

	// Reinforced center junction collar where gooseneck meets crossbar.
	mats.hardware.addCylinder(mglpsVec3{-0.22, crossbarY, 0}, mglpsVec3{0.22, crossbarY, 0}, barR*1.32, barR*1.32, 16, true, true)
	mats.hardware.addCylinder(mglpsVec3{0, crossbarY - 0.16, 0}, mglpsVec3{0, crossbarY + 0.02, 0}, mastR*1.08, mastR*0.92, 14, true, true)

	// Horizontal optic-yellow crossbar + curved 90-degree elbows + towering twin vertical uprights.
	var goalPts []mglpsVec3
	var goalRadii []float64
	goalPts = append(goalPts, mglpsVec3{-halfW, height, 0})
	goalRadii = append(goalRadii, uprightR)
	goalPts = append(goalPts, mglpsVec3{-halfW, crossbarY + elbowR, 0})
	goalRadii = append(goalRadii, uprightR)

	const bendSegs = 6
	for i := 1; i < bendSegs; i++ {
		t := float64(i) / float64(bendSegs)
		ang := math.Pi + t*(math.Pi*0.5)
		goalPts = append(goalPts, mglpsVec3{
			-halfW + elbowR + elbowR*math.Cos(ang),
			crossbarY + elbowR + elbowR*math.Sin(ang),
			0,
		})
		goalRadii = append(goalRadii, uprightR+(barR-uprightR)*t)
	}
	goalPts = append(goalPts, mglpsVec3{-halfW + elbowR, crossbarY, 0})
	goalRadii = append(goalRadii, barR)
	goalPts = append(goalPts, mglpsVec3{halfW - elbowR, crossbarY, 0})
	goalRadii = append(goalRadii, barR)
	for i := 1; i < bendSegs; i++ {
		t := float64(i) / float64(bendSegs)
		ang := 1.5*math.Pi + t*(math.Pi*0.5)
		goalPts = append(goalPts, mglpsVec3{
			halfW - elbowR + elbowR*math.Cos(ang),
			crossbarY + elbowR + elbowR*math.Sin(ang),
			0,
		})
		goalRadii = append(goalRadii, barR+(uprightR-barR)*t)
	}
	goalPts = append(goalPts, mglpsVec3{halfW, crossbarY + elbowR, 0})
	goalRadii = append(goalRadii, uprightR)
	goalPts = append(goalPts, mglpsVec3{halfW, height, 0})
	goalRadii = append(goalRadii, uprightR)
	mats.frame.addTubePath(goalPts, goalRadii, 14, true, true)

	// Domed end caps, swivel rings, and fluttering crimson wind ribbons at upright tips.
	windYaw := -0.35 + rng.float64()*0.70
	windDir := mglpsVec3{math.Cos(windYaw), 0, math.Sin(windYaw)}
	windSide := mglpsVec3{-math.Sin(windYaw), 0, math.Cos(windYaw)}
	ribbonLen := math.Max(0.45, math.Min(0.95, height*0.085))
	ribbonW := math.Max(0.055, math.Min(0.11, ribbonLen*0.13))

	for idx, side := range []float64{-1, 1} {
		ux := side * halfW
		mats.hardware.addCylinder(mglpsVec3{ux, height - 0.04, 0}, mglpsVec3{ux, height + 0.05, 0}, uprightR*1.18, uprightR*0.95, 12, true, true)
		mats.frame.addEllipsoid(mglpsVec3{ux, height + 0.05, 0}, mglpsVec3{1, 0, 0}, mglpsVec3{0, 1, 0}, mglpsVec3{0, 0, 1}, uprightR*0.95, uprightR*0.95, uprightR*0.95, 6, 10)

		phase := rng.float64()*2.0*math.Pi + float64(idx)*1.1
		const ribSegs = 12
		topPts := make([]mglpsVec3, ribSegs+1)
		botPts := make([]mglpsVec3, ribSegs+1)
		anchor := mglpsVec3{ux, height + 0.02, 0}
		for i := 0; i <= ribSegs; i++ {
			t := float64(i) / float64(ribSegs)
			dist := uprightR + t*ribbonLen
			wave := math.Sin(t*2.6*math.Pi+phase) * 0.075 * t
			droop := -0.14 * t * t
			wHalf := ribbonW * 0.5 * (1.0 - 0.42*t)

			center := mglpsAdd(anchor, mglpsAdd(mglpsMul(windDir, dist), mglpsAdd(mglpsMul(windSide, wave), mglpsVec3{0, droop, 0})))
			topPts[i] = mglpsAdd(center, mglpsVec3{0, wHalf, 0})
			botPts[i] = mglpsSub(center, mglpsVec3{0, wHalf, 0})
		}
		mats.accent.addRibbon(topPts, botPts, 0.004)
	}

	// Optional prolate leather American football resting grounded near the front.
	if cfg.ball {
		fbLen := 0.142 // half-length (~28.4 cm total)
		fbRad := 0.088 // equatorial radius (~17.6 cm diameter)
		fx := (rng.float64()*2.0 - 1.0) * math.Min(1.0, halfW*0.38)
		fz := 0.65 + rng.float64()*0.55
		yaw := (rng.float64()*2.0 - 1.0) * 0.65
		ax := mglpsVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		ay := mglpsVec3{0, 1, 0}
		az := mglpsVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
		center := mglpsVec3{fx, fbRad, fz}

		mats.ballPrimary.addEllipsoid(center, ax, ay, az, fbLen, fbRad, fbRad, 12, 18)

		// White painted end-stripes around both tapered tips.
		for _, endSign := range []float64{-1, 1} {
			s0 := endSign * fbLen * 0.58
			s1 := endSign * fbLen * 0.68
			r0 := fbRad * math.Sqrt(math.Max(0.05, 1.0-(s0/fbLen)*(s0/fbLen))) * 1.015
			r1 := fbRad * math.Sqrt(math.Max(0.05, 1.0-(s1/fbLen)*(s1/fbLen))) * 1.015
			mats.ballSecondary.addCylinder(
				mglpsAdd(center, mglpsMul(ax, s0)),
				mglpsAdd(center, mglpsMul(ax, s1)),
				r0, r1, 16, false, false,
			)
		}

		// Raised white center seam and cross-laces on top of the football.
		laceY := fbRad * 1.015
		mats.ballSecondary.addBox(mglpsAdd(center, mglpsVec3{0, laceY, 0}), ax, ay, az, fbLen*0.34, 0.005, 0.006)
		for i := -3; i <= 3; i++ {
			ox := float64(i) * (fbLen * 0.095)
			lY := fbRad*math.Sqrt(math.Max(0.1, 1.0-(ox/fbLen)*(ox/fbLen))) + 0.004
			mats.ballSecondary.addBox(mglpsAdd(center, mglpsAdd(mglpsMul(ax, ox), mglpsVec3{0, lY, 0})), ax, ay, az, 0.005, 0.005, 0.022)
		}
	}
}

// --- Style 3: NHL-Style Ice Hockey Goal Cage ---

func mglpsBuildHockey(cfg mglpsConfig, rng *mglpsRNG, mats *mglpsMaterials) {
	halfW := cfg.width * 0.5
	depth := cfg.depth
	height := cfg.height

	postR := math.Max(0.024, math.Min(0.042, cfg.height*0.025))
	baseR := postR * 0.85
	elbowR := math.Min(0.14, halfW*0.16)
	netCordR := math.Max(0.0038, math.Min(0.0065, cfg.width*0.0026))

	// Front crimson tubular steel frame (left post -> rounded corner -> crossbar -> rounded corner -> right post).
	var frontPts []mglpsVec3
	frontPts = append(frontPts, mglpsVec3{-halfW, 0, 0})
	frontPts = append(frontPts, mglpsVec3{-halfW, height - elbowR, 0})
	const elbowSegs = 6
	for i := 1; i < elbowSegs; i++ {
		ang := math.Pi - float64(i)/float64(elbowSegs)*(math.Pi*0.5)
		frontPts = append(frontPts, mglpsVec3{
			-halfW + elbowR + elbowR*math.Cos(ang),
			height - elbowR + elbowR*math.Sin(ang),
			0,
		})
	}
	frontPts = append(frontPts, mglpsVec3{-halfW + elbowR, height, 0})
	frontPts = append(frontPts, mglpsVec3{halfW - elbowR, height, 0})
	for i := 1; i < elbowSegs; i++ {
		ang := math.Pi*0.5 - float64(i)/float64(elbowSegs)*(math.Pi*0.5)
		frontPts = append(frontPts, mglpsVec3{
			halfW - elbowR + elbowR*math.Cos(ang),
			height - elbowR + elbowR*math.Sin(ang),
			0,
		})
	}
	frontPts = append(frontPts, mglpsVec3{halfW, height - elbowR, 0})
	frontPts = append(frontPts, mglpsVec3{halfW, 0, 0})
	mats.frame.addTubePath(frontPts, []float64{postR}, 14, true, true)

	// Ice anchor pegs / base collars under front posts.
	for _, side := range []float64{-1, 1} {
		mats.hardware.addCylinder(mglpsVec3{side * halfW, 0, 0}, mglpsVec3{side * halfW, 0.032, 0}, postR*1.32, postR*1.15, 12, true, true)
	}

	// Curved hockey cage contour helper: theta in [0, pi] sweeps from left post (-halfW, 0) around back to right post (+halfW, 0).
	// NHL cages have a wider rounded stadium-D curve at the bottom and a shallower curved arch at the top.
	topDepth := depth * 0.56
	botContour := func(u float64) (x, z float64) {
		ang := u * math.Pi // 0 = left, 0.5*pi = back center, pi = right
		x = -math.Cos(ang) * halfW
		// Slightly squared superellipse curve for authentic NHL base frame.
		s := math.Sin(ang)
		z = -math.Pow(math.Max(0, s), 0.78) * depth
		return x, z
	}
	topContour := func(u float64) (x, z float64) {
		ang := u * math.Pi
		x = -math.Cos(ang) * (halfW - postR*0.2)
		s := math.Sin(ang)
		z = -math.Pow(math.Max(0, s), 0.85) * topDepth
		return x, z
	}

	// Bottom crimson curved steel base tube grounded cleanly at Y = baseR.
	const curveSegs = 24
	botPts := make([]mglpsVec3, curveSegs+1)
	for i := 0; i <= curveSegs; i++ {
		u := float64(i) / float64(curveSegs)
		x, z := botContour(u)
		botPts[i] = mglpsVec3{x, baseR, z}
	}
	mats.frame.addTubePath(botPts, []float64{baseR}, 12, true, true)

	// Top crimson curved rear arch bar at Y = height.
	topPts := make([]mglpsVec3, curveSegs+1)
	for i := 0; i <= curveSegs; i++ {
		u := float64(i) / float64(curveSegs)
		x, z := topContour(u)
		topPts[i] = mglpsVec3{x, height, z}
	}
	mats.frame.addTubePath(topPts, []float64{postR * 0.82}, 12, true, true)

	// Center vertical/curved rear spine post connecting top arch center to bottom base center.
	const spineSegs = 10
	spinePts := make([]mglpsVec3, spineSegs+1)
	for i := 0; i <= spineSegs; i++ {
		v := float64(i) / float64(spineSegs)
		y := height*(1.0-v) + baseR*v
		// Smooth outward bulge transitioning from topDepth to depth.
		z := -(topDepth*(1.0-v) + depth*v) - math.Sin(v*math.Pi)*depth*0.05
		spinePts[i] = mglpsVec3{0, y, z}
	}
	mats.frame.addTubePath(spinePts, []float64{postR * 0.78}, 12, true, true)

	// Padded white protective foam bottom skirt wrapping the lower rear base bar + center spine bumper.
	skirtH := math.Min(0.18, height*0.16)
	skirtR := baseR * 1.45
	skirtPts := make([]mglpsVec3, curveSegs+1)
	for i := 0; i <= curveSegs; i++ {
		u := float64(i) / float64(curveSegs)
		x, z := botContour(u)
		skirtPts[i] = mglpsVec3{x, baseR + skirtH*0.42, z * 0.96}
	}
	mats.padding.addTubePath(skirtPts, []float64{skirtR}, 10, true, true)
	mats.padding.addCylinder(
		mglpsVec3{0, baseR + 0.04, -depth * 0.95},
		mglpsVec3{0, baseR + skirtH*1.45, -depth * 0.93},
		postR*1.45, postR*1.30, 12, true, true,
	)

	// Woven white nylon net following the curved hockey cage profile (side/back wall + top roof).
	netSag := 0.015 + rng.float64()*0.012
	cagePt := func(u, v float64) mglpsVec3 {
		tx, tz := topContour(u)
		bx, bz := botContour(u)
		x := tx*(1.0-v) + bx*v
		z := tz*(1.0-v) + bz*v - math.Sin(v*math.Pi)*(depth*0.04+netSag)
		y := height*(1.0-v) + (baseR+skirtH*0.25)*v
		return mglpsVec3{x, y, z}
	}

	wallCols := mglpsClampInt(int(math.Round(cfg.width*11.0)), 14, 28)
	wallRows := mglpsClampInt(int(math.Round(height*9.5)), 8, 16)
	for i := 1; i < wallCols; i++ {
		u := float64(i) / float64(wallCols)
		pts := make([]mglpsVec3, wallRows+1)
		for j := 0; j <= wallRows; j++ {
			pts[j] = cagePt(u, float64(j)/float64(wallRows))
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}
	for j := 1; j < wallRows; j++ {
		v := float64(j) / float64(wallRows)
		pts := make([]mglpsVec3, wallCols+1)
		for i := 0; i <= wallCols; i++ {
			pts[i] = cagePt(float64(i)/float64(wallCols), v)
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}

	// Top roof nylon net spanning from crossbar (z = 0) back to curved top arch.
	roofRows := mglpsClampInt(int(math.Round(topDepth*10.0)), 5, 10)
	for i := 1; i < wallCols; i++ {
		u := float64(i) / float64(wallCols)
		tx, tz := topContour(u)
		pts := make([]mglpsVec3, roofRows+1)
		for j := 0; j <= roofRows; j++ {
			t := float64(j) / float64(roofRows)
			sag := math.Sin(u*math.Pi) * math.Sin(t*math.Pi) * netSag
			pts[j] = mglpsVec3{tx, height - sag, tz * t}
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}
	for j := 1; j < roofRows; j++ {
		t := float64(j) / float64(roofRows)
		pts := make([]mglpsVec3, wallCols+1)
		for i := 0; i <= wallCols; i++ {
			u := float64(i) / float64(wallCols)
			tx, tz := topContour(u)
			sag := math.Sin(u*math.Pi) * math.Sin(t*math.Pi) * netSag
			pts[i] = mglpsVec3{tx, height - sag, tz * t}
		}
		mats.net.addTubePath(pts, []float64{netCordR}, 4, false, false)
	}

	// Squeeze water bottle perched upright on the top net roof.
	bx := (rng.float64()*2.0 - 1.0) * math.Min(0.28, halfW*0.32)
	bz := -topDepth * (0.38 + rng.float64()*0.18)
	by := height - netSag*0.35
	bottleR := 0.036
	bottleH := 0.21
	mats.accent.addCylinder(mglpsVec3{bx, by, bz}, mglpsVec3{bx, by + bottleH*0.52, bz}, bottleR, bottleR*0.98, 14, true, false)
	// Ergonomic grip waist indentation.
	mats.accent.addCylinder(mglpsVec3{bx, by + bottleH*0.52, bz}, mglpsVec3{bx, by + bottleH*0.64, bz}, bottleR*0.98, bottleR*0.84, 14, false, false)
	mats.accent.addCylinder(mglpsVec3{bx, by + bottleH*0.64, bz}, mglpsVec3{bx, by + bottleH*0.76, bz}, bottleR*0.84, bottleR*0.96, 14, false, false)
	mats.accent.addCylinder(mglpsVec3{bx, by + bottleH*0.76, bz}, mglpsVec3{bx, by + bottleH*0.84, bz}, bottleR*0.96, bottleR*0.76, 14, false, true)
	// White screw cap & sports squeeze nozzle.
	mats.ballSecondary.addCylinder(mglpsVec3{bx, by + bottleH*0.84, bz}, mglpsVec3{bx, by + bottleH*0.96, bz}, bottleR*0.82, bottleR*0.78, 14, true, true)
	mats.ballSecondary.addCylinder(mglpsVec3{bx, by + bottleH*0.96, bz}, mglpsVec3{bx + 0.008, by + bottleH*1.12, bz + 0.005}, bottleR*0.26, bottleR*0.18, 10, false, true)

	// Optional black vulcanized rubber hockey puck resting flat on Y = 0 in front of the goal mouth.
	if cfg.ball {
		puckR := 0.0381 // NHL regulation 3 in diameter
		puckH := 0.0254 // NHL regulation 1 in thick
		px := (rng.float64()*2.0 - 1.0) * math.Min(0.45, halfW*0.48)
		pz := 0.42 + rng.float64()*0.38
		bevel := 0.003
		mats.ballPrimary.addCylinder(mglpsVec3{px, 0, pz}, mglpsVec3{px, bevel, pz}, puckR-bevel, puckR, 20, true, false)
		mats.ballPrimary.addCylinder(mglpsVec3{px, bevel, pz}, mglpsVec3{px, puckH - bevel, pz}, puckR, puckR, 20, false, false)
		mats.ballPrimary.addCylinder(mglpsVec3{px, puckH - bevel, pz}, mglpsVec3{px, puckH, pz}, puckR, puckR-bevel, 20, false, true)
	}
}

// --- Scene assembly & material definitions ---

type mglpsMatDef struct {
	sub *mglpsSubmesh
	mat scenemodel.Material
}

func mglpsMaterialSpecs(style string, mats *mglpsMaterials) []mglpsMatDef {
	switch style {
	case mglpsStyleFootball:
		return []mglpsMatDef{
			{
				sub: mats.frame,
				mat: scenemodel.Material{
					Name:      "optic_yellow_steel",
					BaseColor: mglpsVec4(mglpsHexLinear("#f5cc00")),
					Roughness: 0.28,
					Metallic:  0.45,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "galvanized_base_steel",
					BaseColor: mglpsVec4(mglpsHexLinear("#7a828a")),
					Roughness: 0.42,
					Metallic:  0.85,
				},
			},
			{
				sub: mats.padding,
				mat: scenemodel.Material{
					Name:      "post_foam_pad_navy",
					BaseColor: mglpsVec4(mglpsHexLinear("#162447")),
					Roughness: 0.76,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "wind_ribbon_crimson",
					BaseColor: mglpsVec4(mglpsHexLinear("#c81420")),
					Roughness: 0.68,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.ballPrimary,
				mat: scenemodel.Material{
					Name:      "football_leather_brown",
					BaseColor: mglpsVec4(mglpsHexLinear("#6e3618")),
					Roughness: 0.62,
					Metallic:  0.03,
				},
			},
			{
				sub: mats.ballSecondary,
				mat: scenemodel.Material{
					Name:      "football_laces_white",
					BaseColor: mglpsVec4(mglpsHexLinear("#f2f3f5")),
					Roughness: 0.55,
					Metallic:  0.02,
				},
			},
		}

	case mglpsStyleHockey:
		return []mglpsMatDef{
			{
				sub: mats.frame,
				mat: scenemodel.Material{
					Name:      "crimson_steel_cage",
					BaseColor: mglpsVec4(mglpsHexLinear("#cc141c")),
					Roughness: 0.28,
					Metallic:  0.52,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "steel_base_hardware",
					BaseColor: mglpsVec4(mglpsHexLinear("#8a9099")),
					Roughness: 0.38,
					Metallic:  0.84,
				},
			},
			{
				sub: mats.net,
				mat: scenemodel.Material{
					Name:      "hockey_nylon_net",
					BaseColor: mglpsVec4(mglpsHexLinear("#eceef0")),
					Roughness: 0.84,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.padding,
				mat: scenemodel.Material{
					Name:      "foam_base_skirt_white",
					BaseColor: mglpsVec4(mglpsHexLinear("#dfe3e8")),
					Roughness: 0.74,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "water_bottle_blue",
					BaseColor: mglpsVec4(mglpsHexLinear("#1678d4")),
					Roughness: 0.24,
					Metallic:  0.05,
				},
			},
			{
				sub: mats.ballPrimary,
				mat: scenemodel.Material{
					Name:      "puck_vulcanized_rubber",
					BaseColor: mglpsVec4(mglpsHexLinear("#16181c")),
					Roughness: 0.58,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.ballSecondary,
				mat: scenemodel.Material{
					Name:      "bottle_cap_white",
					BaseColor: mglpsVec4(mglpsHexLinear("#f2f4f7")),
					Roughness: 0.34,
					Metallic:  0.04,
				},
			},
		}

	default: // soccer
		return []mglpsMatDef{
			{
				sub: mats.frame,
				mat: scenemodel.Material{
					Name:      "aluminum_frame_white",
					BaseColor: mglpsVec4(mglpsHexLinear("#f0f2f5")),
					Roughness: 0.26,
					Metallic:  0.35,
				},
			},
			{
				sub: mats.hardware,
				mat: scenemodel.Material{
					Name:      "galvanized_steel_stanchion",
					BaseColor: mglpsVec4(mglpsHexLinear("#8f969e")),
					Roughness: 0.38,
					Metallic:  0.86,
				},
			},
			{
				sub: mats.net,
				mat: scenemodel.Material{
					Name:      "woven_nylon_net",
					BaseColor: mglpsVec4(mglpsHexLinear("#e4e6e8")),
					Roughness: 0.86,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.padding,
				mat: scenemodel.Material{
					Name:      "rubber_ground_collar",
					BaseColor: mglpsVec4(mglpsHexLinear("#1f2328")),
					Roughness: 0.78,
					Metallic:  0.04,
				},
			},
			{
				sub: mats.accent,
				mat: scenemodel.Material{
					Name:      "stadium_trim_navy",
					BaseColor: mglpsVec4(mglpsHexLinear("#1a3a6b")),
					Roughness: 0.42,
					Metallic:  0.15,
				},
			},
			{
				sub: mats.ballPrimary,
				mat: scenemodel.Material{
					Name:      "soccer_ball_white",
					BaseColor: mglpsVec4(mglpsHexLinear("#f4f5f7")),
					Roughness: 0.36,
					Metallic:  0.02,
				},
			},
			{
				sub: mats.ballSecondary,
				mat: scenemodel.Material{
					Name:      "soccer_ball_black",
					BaseColor: mglpsVec4(mglpsHexLinear("#1c1e22")),
					Roughness: 0.42,
					Metallic:  0.04,
				},
			},
		}
	}
}

func mglpsBuildGoalpost(opts mglpsOptions) (*scenemodel.Built, mglpsReport, error) {
	cfg, err := mglpsNormalizeOptions(opts)
	if err != nil {
		return nil, mglpsReport{}, err
	}

	rng := mglpsNewRNG(cfg.seed)
	mats := mglpsNewMaterials()

	switch cfg.style {
	case mglpsStyleFootball:
		mglpsBuildFootball(cfg, rng, mats)
	case mglpsStyleHockey:
		mglpsBuildHockey(cfg, rng, mats)
	default:
		mglpsBuildSoccer(cfg, rng, mats)
	}

	allSubs := []*mglpsSubmesh{
		mats.frame,
		mats.hardware,
		mats.net,
		mats.padding,
		mats.accent,
		mats.ballPrimary,
		mats.ballSecondary,
	}

	// Ground the entire assembly cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 0 {
		shiftY := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	matDefs := mglpsMaterialSpecs(cfg.style, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("goalpost")
	if err := root.AddChild(node); err != nil {
		return nil, mglpsReport{}, fmt.Errorf("gen mesh goalpost: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"goalpost": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "goalpost",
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

	rep := mglpsReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Ball:      cfg.ball,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mglpsCleanVec3(bMin),
		BoundsMax: mglpsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mglpsWriteGLB(outPath string, opts mglpsOptions) (mglpsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mglpsReport{}, errors.New("gen mesh goalpost: output path is required")
	}
	built, rep, err := mglpsBuildGoalpost(opts)
	if err != nil {
		return mglpsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mglpsReport{}, fmt.Errorf("gen mesh goalpost: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mglpsReport{}, fmt.Errorf("gen mesh goalpost: mkdir: %w", err)
	}
	if err := mglpsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mglpsReport{}, fmt.Errorf("gen mesh goalpost: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Color, PRNG & IO helpers ---

func mglpsVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: 1.0,
	}
}

func mglpsHexLinear(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	parseByte := func(sub string) float64 {
		var v uint8
		for i := 0; i < 2; i++ {
			c := sub[i]
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		return mglpsSRGBToLinear(float64(v) / 255.0)
	}
	return [3]float64{parseByte(s[0:2]), parseByte(s[2:4]), parseByte(s[4:6])}
}

func mglpsSRGBToLinear(c float64) float64 {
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

type mglpsRNG struct {
	state uint64
}

func mglpsNewRNG(seed int64) *mglpsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mglpsRNG{state: s}
}

func (r *mglpsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mglpsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mglpsClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mglpsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mglpsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mglpsCleanZero(v[0]), mglpsCleanZero(v[1]), mglpsCleanZero(v[2])}
}

func mglpsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mglpsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshgoalpost-*.tmp")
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
