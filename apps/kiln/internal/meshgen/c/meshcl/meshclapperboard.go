package meshcl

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
	mclbStyleClassic  = "classic"
	mclbStyleTimecode = "timecode"
	mclbStyleVintage  = "vintage"
	mclbStyleDirector = "director"

	mclbDefaultStyle  = mclbStyleClassic
	mclbDefaultWidth  = 0.30
	mclbDefaultHeight = 0.26
	mclbDefaultDepth  = 0.022
	mclbDefaultOpen   = 0.35
	mclbDefaultStand  = true
	mclbDefaultSeed   = int64(1)

	mclbMinWidth  = 0.15
	mclbMaxWidth  = 1.20
	mclbMinHeight = 0.12
	mclbMaxHeight = 1.00
	mclbMinDepth  = 0.008
	mclbMaxDepth  = 0.080
)

var MeshclapperboardCommand = &clikit.Command{
	Name:    "meshclapperboard",
	Summary: "Generate procedural cinema slate clapperboard, digital timecode LED slate, vintage studio slate, and director stand GLBs",
	Define:  mclbDefine,
}

type mclbOptions struct {
	Style  string
	Width  float64
	Height float64
	Depth  float64
	Open   float64
	Stand  bool
	Seed   int64
}

type mclbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Depth     float64    `json:"depth"`
	Open      float64    `json:"open"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Timecode  string     `json:"timecode,omitempty"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclbResult struct {
	clikit.Result
	mclbReport
}

func mclbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		height  float64
		depth   float64
		openAmt float64
		stand   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mclbDefaultStyle, "clapperboard `style`: classic, timecode, vintage, or director")
	fs.Float64Var(&width, "width", mclbDefaultWidth, "slate board `width` in meters (0.15..1.20)")
	fs.Float64Var(&height, "height", mclbDefaultHeight, "total slate `height` in meters (0.12..1.00)")
	fs.Float64Var(&depth, "depth", mclbDefaultDepth, "board `thickness` in meters (0.008..0.080)")
	fs.Float64Var(&openAmt, "open", mclbDefaultOpen, "clapper stick `opening` fraction (0..1)")
	fs.BoolVar(&stand, "stand", mclbDefaultStand, "include tabletop display easel or studio stand and chalk/marker")
	fs.Int64Var(&seed, "seed", mclbDefaultSeed, "deterministic PRNG `seed` for timecode digits and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh clapperboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh clapperboard needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case mclbStyleClassic, mclbStyleTimecode, mclbStyleVintage, mclbStyleDirector:
		default:
			return clikit.Usagef("-style must be classic, timecode, vintage, or director, got %q", style)
		}

		if !mclbIsFinite(width) || width < mclbMinWidth || width > mclbMaxWidth {
			return clikit.Usagef("-width must be in [%g, %g], got %v", mclbMinWidth, mclbMaxWidth, width)
		}
		if !mclbIsFinite(height) || height < mclbMinHeight || height > mclbMaxHeight {
			return clikit.Usagef("-height must be in [%g, %g], got %v", mclbMinHeight, mclbMaxHeight, height)
		}
		if !mclbIsFinite(depth) || depth < mclbMinDepth || depth > mclbMaxDepth {
			return clikit.Usagef("-depth must be in [%g, %g], got %v", mclbMinDepth, mclbMaxDepth, depth)
		}
		if !mclbIsFinite(openAmt) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openAmt)
		}

		opts := mclbOptions{
			Style:  styleNorm,
			Width:  width,
			Height: height,
			Depth:  depth,
			Open:   openAmt,
			Stand:  stand,
			Seed:   seed,
		}

		rep, err := mclbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshclapperboard"},
			mclbReport: rep,
		}
		if !asJSON {
			extra := ""
			if rep.Timecode != "" {
				extra = fmt.Sprintf(", timecode=%s", rep.Timecode)
			}
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.2f, stand=%t%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Open, rep.Stand, extra, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclbConfig struct {
	style  string
	width  float64
	height float64
	depth  float64
	open   float64
	stand  bool
	seed   int64
}

func mclbNormalizeOptions(opts mclbOptions) (mclbConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mclbDefaultStyle
	}
	switch style {
	case mclbStyleClassic, mclbStyleTimecode, mclbStyleVintage, mclbStyleDirector:
	default:
		return mclbConfig{}, fmt.Errorf("gen mesh clapperboard: unsupported style %q", opts.Style)
	}

	w := opts.Width
	if w == 0 {
		w = mclbDefaultWidth
	}
	if !mclbIsFinite(w) || w < mclbMinWidth || w > mclbMaxWidth {
		return mclbConfig{}, fmt.Errorf("gen mesh clapperboard: width must be in [%g, %g], got %v", mclbMinWidth, mclbMaxWidth, opts.Width)
	}

	h := opts.Height
	if h == 0 {
		h = mclbDefaultHeight
	}
	if !mclbIsFinite(h) || h < mclbMinHeight || h > mclbMaxHeight {
		return mclbConfig{}, fmt.Errorf("gen mesh clapperboard: height must be in [%g, %g], got %v", mclbMinHeight, mclbMaxHeight, opts.Height)
	}

	d := opts.Depth
	if d == 0 {
		d = mclbDefaultDepth
	}
	if !mclbIsFinite(d) || d < mclbMinDepth || d > mclbMaxDepth {
		return mclbConfig{}, fmt.Errorf("gen mesh clapperboard: depth must be in [%g, %g], got %v", mclbMinDepth, mclbMaxDepth, opts.Depth)
	}

	openAmt := opts.Open
	if !mclbIsFinite(openAmt) || openAmt < 0 || openAmt > 1 {
		return mclbConfig{}, fmt.Errorf("gen mesh clapperboard: open must be in [0, 1], got %v", opts.Open)
	}

	return mclbConfig{
		style:  style,
		width:  w,
		height: h,
		depth:  d,
		open:   openAmt,
		stand:  opts.Stand,
		seed:   opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Math & Rigid Transform Primitives
// -----------------------------------------------------------------------------

type mclbVec2 struct {
	x, y float64
}

type mclbVec3 struct {
	x, y, z float64
}

func mclbAdd(a, b mclbVec3) mclbVec3 { return mclbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mclbSub(a, b mclbVec3) mclbVec3 { return mclbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mclbMul(a mclbVec3, s float64) mclbVec3 {
	return mclbVec3{a.x * s, a.y * s, a.z * s}
}
func mclbCross(a, b mclbVec3) mclbVec3 {
	return mclbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mclbLen(a mclbVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mclbNorm(a mclbVec3) mclbVec3 {
	l := mclbLen(a)
	if l <= 1e-12 {
		return mclbVec3{0, 1, 0}
	}
	return mclbVec3{a.x / l, a.y / l, a.z / l}
}

func mclbRotX(p mclbVec3, rad float64) mclbVec3 {
	if rad == 0 {
		return p
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return mclbVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
}

func mclbRotY(p mclbVec3, rad float64) mclbVec3 {
	if rad == 0 {
		return p
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return mclbVec3{p.x*c + p.z*s, p.y, -p.x*s + p.z*c}
}

func mclbRotZ(p mclbVec3, rad float64) mclbVec3 {
	if rad == 0 {
		return p
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return mclbVec3{p.x*c - p.y*s, p.x*s + p.y*c, p.z}
}

// mclbXform represents a rigid body transform (local pivot Z-rotation, then board X-tilt + translation).
type mclbXform struct {
	hingePivot mclbVec3
	hingeRad   float64
	tiltRad    float64
	offset     mclbVec3
}

func (x mclbXform) point(p mclbVec3) mclbVec3 {
	q := p
	if x.hingeRad != 0 {
		q = mclbAdd(mclbRotZ(mclbSub(q, x.hingePivot), x.hingeRad), x.hingePivot)
	}
	if x.tiltRad != 0 {
		q = mclbRotX(q, x.tiltRad)
	}
	return mclbAdd(q, x.offset)
}

func (x mclbXform) dir(v mclbVec3) mclbVec3 {
	q := v
	if x.hingeRad != 0 {
		q = mclbRotZ(q, x.hingeRad)
	}
	if x.tiltRad != 0 {
		q = mclbRotX(q, x.tiltRad)
	}
	return mclbNorm(q)
}

// -----------------------------------------------------------------------------
// Submesh & Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mclbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mclbSubmesh) addVert(p, n mclbVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mclbNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mclbSubmesh) addTri(a, b, c mclbVec3, ua, va, ub, vb, uc, vc float64) {
	n := mclbCross(mclbSub(b, a), mclbSub(c, a))
	if mclbLen(n) <= 1e-12 {
		return
	}
	nn := mclbNorm(n)
	i0 := s.addVert(a, nn, ua, va)
	i1 := s.addVert(b, nn, ub, vb)
	i2 := s.addVert(c, nn, uc, vc)
	s.indices = append(s.indices, i0, i1, i2)
}

func (s *mclbSubmesh) addQuad(p0, p1, p2, p3 mclbVec3) {
	s.addTri(p0, p1, p2, 0, 0, 1, 0, 1, 1)
	s.addTri(p0, p2, p3, 0, 0, 1, 1, 0, 1)
}

// addBox appends an axis-aligned box in local space transformed by xf.
func (s *mclbSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64, xf mclbXform) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	p000 := xf.point(mclbVec3{x0, y0, z0})
	p100 := xf.point(mclbVec3{x1, y0, z0})
	p110 := xf.point(mclbVec3{x1, y1, z0})
	p010 := xf.point(mclbVec3{x0, y1, z0})
	p001 := xf.point(mclbVec3{x0, y0, z1})
	p101 := xf.point(mclbVec3{x1, y0, z1})
	p111 := xf.point(mclbVec3{x1, y1, z1})
	p011 := xf.point(mclbVec3{x0, y1, z1})

	// +Z front
	s.addQuad(p001, p101, p111, p011)
	// -Z back
	s.addQuad(p100, p000, p010, p110)
	// +X right
	s.addQuad(p101, p100, p110, p111)
	// -X left
	s.addQuad(p000, p001, p011, p010)
	// +Y top
	s.addQuad(p011, p111, p110, p010)
	// -Y bottom
	s.addQuad(p000, p100, p101, p001)
}

// addOrientedBox appends a box centered at center with half-extents (hx, hy, hz) and local XYZ Euler angles.
func (s *mclbSubmesh) addOrientedBox(center mclbVec3, hx, hy, hz, rx, ry, rz float64, xf mclbXform) {
	local := func(dx, dy, dz float64) mclbVec3 {
		v := mclbVec3{dx, dy, dz}
		v = mclbRotX(v, rx)
		v = mclbRotY(v, ry)
		v = mclbRotZ(v, rz)
		return xf.point(mclbAdd(center, v))
	}
	p000 := local(-hx, -hy, -hz)
	p100 := local(hx, -hy, -hz)
	p110 := local(hx, hy, -hz)
	p010 := local(-hx, hy, -hz)
	p001 := local(-hx, -hy, hz)
	p101 := local(hx, -hy, hz)
	p111 := local(hx, hy, hz)
	p011 := local(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011)
	s.addQuad(p100, p000, p010, p110)
	s.addQuad(p101, p100, p110, p111)
	s.addQuad(p000, p001, p011, p010)
	s.addQuad(p011, p111, p110, p010)
	s.addQuad(p000, p100, p101, p001)
}

// addCylinder appends a closed cylinder along the segment from a to b with radii rA and rB.
func (s *mclbSubmesh) addCylinder(a, b mclbVec3, rA, rB float64, segs int, xf mclbXform) {
	if segs < 6 {
		segs = 6
	}
	axis := mclbSub(b, a)
	length := mclbLen(axis)
	if length <= 1e-9 || (rA <= 0 && rB <= 0) {
		return
	}
	dir := mclbMul(axis, 1.0/length)
	up := mclbVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.9 {
		up = mclbVec3{1, 0, 0}
	}
	uAxis := mclbNorm(mclbCross(up, dir))
	vAxis := mclbNorm(mclbCross(dir, uAxis))

	ringA := make([]mclbVec3, segs)
	ringB := make([]mclbVec3, segs)
	radDirs := make([]mclbVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rd := mclbAdd(mclbMul(uAxis, ca), mclbMul(vAxis, sa))
		radDirs[i] = rd
		ringA[i] = xf.point(mclbAdd(a, mclbMul(rd, rA)))
		ringB[i] = xf.point(mclbAdd(b, mclbMul(rd, rB)))
	}

	cA := xf.point(a)
	cB := xf.point(b)
	nA := xf.dir(mclbMul(dir, -1))
	nB := xf.dir(dir)

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Smooth side wall normal adjusted for taper
		slope := (rA - rB) / length
		ns0 := xf.dir(mclbAdd(radDirs[i], mclbMul(dir, slope)))
		ns1 := xf.dir(mclbAdd(radDirs[ni], mclbMul(dir, slope)))

		i0 := s.addVert(ringA[i], ns0, u0, 0)
		i1 := s.addVert(ringA[ni], ns1, u1, 0)
		i2 := s.addVert(ringB[ni], ns1, u1, 1)
		i3 := s.addVert(ringB[i], ns0, u0, 1)
		s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)

		// Bottom cap (at a)
		if rA > 1e-9 {
			caIdx := s.addVert(cA, nA, 0.5, 0.5)
			b0 := s.addVert(ringA[ni], nA, 0.5+0.5*math.Cos(2*math.Pi*u1), 0.5+0.5*math.Sin(2*math.Pi*u1))
			b1 := s.addVert(ringA[i], nA, 0.5+0.5*math.Cos(2*math.Pi*u0), 0.5+0.5*math.Sin(2*math.Pi*u0))
			s.indices = append(s.indices, caIdx, b0, b1)
		}
		// Top cap (at b)
		if rB > 1e-9 {
			cbIdx := s.addVert(cB, nB, 0.5, 0.5)
			t0 := s.addVert(ringB[i], nB, 0.5+0.5*math.Cos(2*math.Pi*u0), 0.5+0.5*math.Sin(2*math.Pi*u0))
			t1 := s.addVert(ringB[ni], nB, 0.5+0.5*math.Cos(2*math.Pi*u1), 0.5+0.5*math.Sin(2*math.Pi*u1))
			s.indices = append(s.indices, cbIdx, t0, t1)
		}
	}
}

// addExtrudedPolyZ extrudes a CCW convex 2D polygon in the XY plane from z0 to z1 under xf.
func (s *mclbSubmesh) addExtrudedPolyZ(poly []mclbVec2, z0, z1 float64, xf mclbXform) {
	if len(poly) < 3 || z1 <= z0 {
		return
	}
	// Compute bounds for clean planar UVs.
	minX, maxX := poly[0].x, poly[0].x
	minY, maxY := poly[0].y, poly[0].y
	for _, p := range poly[1:] {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	dx := maxX - minX
	if dx < 1e-9 {
		dx = 1
	}
	dy := maxY - minY
	if dy < 1e-9 {
		dy = 1
	}

	front := make([]mclbVec3, len(poly))
	back := make([]mclbVec3, len(poly))
	uv := make([]mclbVec2, len(poly))
	for i, p := range poly {
		front[i] = xf.point(mclbVec3{p.x, p.y, z1})
		back[i] = xf.point(mclbVec3{p.x, p.y, z0})
		uv[i] = mclbVec2{(p.x - minX) / dx, (p.y - minY) / dy}
	}

	// Front (+Z) cap fan
	for i := 1; i+1 < len(poly); i++ {
		s.addTri(front[0], front[i], front[i+1], uv[0].x, uv[0].y, uv[i].x, uv[i].y, uv[i+1].x, uv[i+1].y)
	}
	// Back (-Z) cap fan (reversed winding)
	for i := 1; i+1 < len(poly); i++ {
		s.addTri(back[0], back[i+1], back[i], uv[0].x, uv[0].y, uv[i+1].x, uv[i+1].y, uv[i].x, uv[i].y)
	}
	// Side walls around perimeter
	for i := 0; i < len(poly); i++ {
		ni := (i + 1) % len(poly)
		s.addQuad(back[i], back[ni], front[ni], front[i])
	}
}

// mclbClipPolyX clips a CCW 2D polygon against the vertical strip xMin <= x <= xMax.
func mclbClipPolyX(poly []mclbVec2, xMin, xMax float64) []mclbVec2 {
	clipHalf := func(in []mclbVec2, inside func(mclbVec2) bool, xLine float64) []mclbVec2 {
		if len(in) == 0 {
			return nil
		}
		out := make([]mclbVec2, 0, len(in)+2)
		prev := in[len(in)-1]
		prevIn := inside(prev)
		for _, curr := range in {
			currIn := inside(curr)
			if currIn {
				if !prevIn {
					t := (xLine - prev.x) / (curr.x - prev.x)
					out = append(out, mclbVec2{xLine, prev.y + t*(curr.y-prev.y)})
				}
				out = append(out, curr)
			} else if prevIn {
				t := (xLine - prev.x) / (curr.x - prev.x)
				out = append(out, mclbVec2{xLine, prev.y + t*(curr.y-prev.y)})
			}
			prev = curr
			prevIn = currIn
		}
		return out
	}

	clipped := clipHalf(poly, func(p mclbVec2) bool { return p.x >= xMin-1e-9 }, xMin)
	clipped = clipHalf(clipped, func(p mclbVec2) bool { return p.x <= xMax+1e-9 }, xMax)
	// Deduplicate near-identical consecutive vertices.
	dedup := make([]mclbVec2, 0, len(clipped))
	for _, p := range clipped {
		if len(dedup) > 0 {
			last := dedup[len(dedup)-1]
			if math.Hypot(p.x-last.x, p.y-last.y) < 1e-7 {
				continue
			}
		}
		dedup = append(dedup, p)
	}
	if len(dedup) > 1 {
		first := dedup[0]
		last := dedup[len(dedup)-1]
		if math.Hypot(first.x-last.x, first.y-last.y) < 1e-7 {
			dedup = dedup[:len(dedup)-1]
		}
	}
	return dedup
}

// -----------------------------------------------------------------------------
// Material Buckets & Scene Construction
// -----------------------------------------------------------------------------

type mclbMats struct {
	board      *mclbSubmesh
	frame      *mclbSubmesh
	stripeDark *mclbSubmesh
	stripeLit  *mclbSubmesh
	hardware   *mclbSubmesh
	markings   *mclbSubmesh
	stand      *mclbSubmesh
	ledRed     *mclbSubmesh
	ledHousing *mclbSubmesh
	tool       *mclbSubmesh
	rubber     *mclbSubmesh
	barYellow  *mclbSubmesh
	barCyan    *mclbSubmesh
	barGreen   *mclbSubmesh
	barMagenta *mclbSubmesh
	barRed     *mclbSubmesh
	barBlue    *mclbSubmesh
}

func mclbNewMats() *mclbMats {
	return &mclbMats{
		board:      &mclbSubmesh{},
		frame:      &mclbSubmesh{},
		stripeDark: &mclbSubmesh{},
		stripeLit:  &mclbSubmesh{},
		hardware:   &mclbSubmesh{},
		markings:   &mclbSubmesh{},
		stand:      &mclbSubmesh{},
		ledRed:     &mclbSubmesh{},
		ledHousing: &mclbSubmesh{},
		tool:       &mclbSubmesh{},
		rubber:     &mclbSubmesh{},
		barYellow:  &mclbSubmesh{},
		barCyan:    &mclbSubmesh{},
		barGreen:   &mclbSubmesh{},
		barMagenta: &mclbSubmesh{},
		barRed:     &mclbSubmesh{},
		barBlue:    &mclbSubmesh{},
	}
}

func (m *mclbMats) all() []*mclbSubmesh {
	return []*mclbSubmesh{
		m.board, m.frame, m.stripeDark, m.stripeLit, m.hardware,
		m.markings, m.stand, m.ledRed, m.ledHousing, m.tool, m.rubber,
		m.barYellow, m.barCyan, m.barGreen, m.barMagenta, m.barRed, m.barBlue,
	}
}

// -----------------------------------------------------------------------------
// Clapperboard Geometry Assembly
// -----------------------------------------------------------------------------

func mclbBuildClapperboard(opts mclbOptions) (*scenemodel.Built, mclbReport, error) {
	cfg, err := mclbNormalizeOptions(opts)
	if err != nil {
		return nil, mclbReport{}, err
	}

	rng := mclbNewRNG(cfg.seed)
	mats := mclbNewMats()

	W := cfg.width
	H := cfg.height
	D := cfg.depth

	// Proportions: two clapper sticks take ~22% of total height, slate board takes ~78%.
	stickH := math.Max(0.018, H*0.11)
	if 2*stickH > H*0.36 {
		stickH = H * 0.18
	}
	boardH := H - 2*stickH
	stickD := D * 1.12
	boardD := D * 0.72
	if cfg.style == mclbStyleTimecode {
		boardD = D * 0.45
	}

	// Determine slate placement transform (tilted back on easel/stand when stand=true).
	slateXf := mclbXform{}
	tiltRad := 0.0
	if cfg.stand {
		tiltRad = -14.0 * math.Pi / 180.0
		ledgeY := math.Max(0.022, H*0.10)
		if cfg.style == mclbStyleDirector || cfg.style == mclbStyleTimecode {
			ledgeY = math.Max(0.016, H*0.075)
		}
		slateXf = mclbXform{
			tiltRad: tiltRad,
			offset:  mclbVec3{0, ledgeY, 0.012 * (W / mclbDefaultWidth)},
		}
	}

	// Hinge pivot on the left side between bottom stick and top stick.
	hingeInset := math.Min(W*0.055, stickH*0.55)
	pivot := mclbVec3{-W/2 + hingeInset, boardH + stickH, 0}
	openRad := cfg.open * (42.0 * math.Pi / 180.0)
	topStickXf := mclbXform{
		hingePivot: pivot,
		hingeRad:   openRad,
		tiltRad:    slateXf.tiltRad,
		offset:     slateXf.offset,
	}

	// 1. Main slate board and perimeter frame/trim.
	mclbAddSlateBoard(mats, cfg, W, boardH, boardD, D, slateXf)

	// 2. Bottom fixed clapper stick + top hinged clapper stick with diagonal chevron stripes.
	mclbAddClapperStick(mats, cfg, -W/2, W/2, boardH, boardH+stickH, -stickD/2, stickD/2, true, slateXf)
	mclbAddClapperStick(mats, cfg, -W/2, W/2, boardH+stickH, boardH+2*stickH, -stickD/2, stickD/2, false, topStickXf)

	// 3. Mechanical hinge assembly (fixed lower plate, rotating upper strap, pivot pin, bolts).
	mclbAddHingeAssembly(mats, cfg, W, boardH, stickH, stickD, hingeInset, slateXf, topStickXf)

	// 4. Style-specific face markings, LED timecode bar, rear hardware, corner brackets.
	timecodeStr := ""
	switch cfg.style {
	case mclbStyleTimecode:
		timecodeStr = mclbAddTimecodeDetails(mats, rng, W, boardH, boardD, slateXf)
	case mclbStyleVintage:
		mclbAddVintageDetails(mats, W, boardH, boardD, slateXf)
	default:
		mclbAddClassicGrid(mats, rng, W, boardH, boardD, slateXf)
	}

	// 5. Optional display easel or tabletop studio stand + writing tool (chalk / dry-erase marker).
	if cfg.stand {
		switch cfg.style {
		case mclbStyleTimecode, mclbStyleDirector:
			mclbAddStudioStand(mats, rng, cfg, W, H, D, slateXf)
		default:
			mclbAddWoodenEasel(mats, rng, cfg, W, H, D, slateXf)
		}
	}

	// Ground entire mesh cleanly onto Y = 0.
	mclbGroundSubmeshes(mats.all())

	// Build scenemodel parts with distinct PBR materials.
	parts, matNames := mclbBuildParts(mats, cfg)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("clapperboard")
	if err := root.AddChild(node); err != nil {
		return nil, mclbReport{}, fmt.Errorf("gen mesh clapperboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"clapperboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "clapperboard",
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

	rep := mclbReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Depth:     cfg.depth,
		Open:      cfg.open,
		Stand:     cfg.stand,
		Seed:      cfg.seed,
		Timecode:  timecodeStr,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mclbCleanVec3(bMin),
		BoundsMax: mclbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mclbAddSlateBoard(mats *mclbMats, cfg mclbConfig, W, boardH, boardD, D float64, xf mclbXform) {
	trim := math.Max(0.004, W*0.022)
	if cfg.style == mclbStyleTimecode {
		trim = math.Max(0.003, W*0.015)
	}
	frameD := boardD + math.Max(0.002, D*0.14)

	// Main central board panel.
	mats.board.addBox(-W/2+trim, trim, -boardD/2, W/2-trim, boardH, boardD/2, xf)

	// Left, right, and bottom perimeter frame rails.
	mats.frame.addBox(-W/2, 0, -frameD/2, -W/2+trim, boardH, frameD/2, xf)
	mats.frame.addBox(W/2-trim, 0, -frameD/2, W/2, boardH, frameD/2, xf)
	mats.frame.addBox(-W/2+trim, 0, -frameD/2, W/2-trim, trim, frameD/2, xf)

	// Rear structural reinforcement strip for classic/director/vintage boards.
	if cfg.style != mclbStyleTimecode {
		battenH := boardH * 0.08
		battenD := math.Max(0.002, D*0.14)
		mats.frame.addBox(-W*0.42, boardH*0.24, -boardD/2-battenD, W*0.42, boardH*0.24+battenH, -boardD/2, xf)
		mats.frame.addBox(-W*0.42, boardH*0.72, -boardD/2-battenD, W*0.42, boardH*0.72+battenH, -boardD/2, xf)
	}
}

func mclbAddClapperStick(mats *mclbMats, cfg mclbConfig, xMin, xMax, y0, y1, z0, z1 float64, isBottom bool, xf mclbXform) {
	W := xMax - xMin
	h := y1 - y0
	numBands := 8
	if cfg.style == mclbStyleTimecode {
		numBands = 8 // 8 SMPTE color bars
	} else if W < 0.22 {
		numBands = 6
	}
	bandW := W / float64(numBands)
	// Opposite slant on bottom vs top stick creates the classic diagonal chevron pattern.
	slant := h * 0.92
	if !isBottom {
		slant = -slant
	}

	// Extra bands on left and right to ensure full clipped coverage after slant shift.
	for i := -2; i < numBands+2; i++ {
		bx0 := xMin + float64(i)*bandW
		bx1 := bx0 + bandW
		var poly []mclbVec2
		if slant >= 0 {
			poly = []mclbVec2{
				{bx0, y0},
				{bx1, y0},
				{bx1 + slant, y1},
				{bx0 + slant, y1},
			}
		} else {
			poly = []mclbVec2{
				{bx0 - slant, y0},
				{bx1 - slant, y0},
				{bx1, y1},
				{bx0, y1},
			}
		}
		clipped := mclbClipPolyX(poly, xMin, xMax)
		if len(clipped) < 3 {
			continue
		}

		var target *mclbSubmesh
		if cfg.style == mclbStyleTimecode {
			idx := ((i % 8) + 8) % 8
			switch idx {
			case 0:
				target = mats.stripeLit
			case 1:
				target = mats.barYellow
			case 2:
				target = mats.barCyan
			case 3:
				target = mats.barGreen
			case 4:
				target = mats.barMagenta
			case 5:
				target = mats.barRed
			case 6:
				target = mats.barBlue
			default:
				target = mats.stripeDark
			}
		} else {
			if ((i%2)+2)%2 == 0 {
				target = mats.stripeDark
			} else {
				target = mats.stripeLit
			}
		}
		target.addExtrudedPolyZ(clipped, z0, z1, xf)
	}
}

func mclbAddHingeAssembly(mats *mclbMats, cfg mclbConfig, W, boardH, stickH, stickD, hingeInset float64, slateXf, topStickXf mclbXform) {
	plateW := math.Max(0.024, W*0.12)
	plateT := math.Max(0.0018, stickD*0.14)
	x0 := -W/2 - plateT*0.4
	x1 := -W/2 + plateW

	// Fixed lower hinge plates (front and back faces spanning board top and bottom stick).
	yLow0 := boardH - stickH*0.55
	yLow1 := boardH + stickH + stickH*0.18
	mats.hardware.addBox(x0, yLow0, stickD/2, x1, yLow1, stickD/2+plateT, slateXf)
	mats.hardware.addBox(x0, yLow0, -stickD/2-plateT, x1, yLow1, -stickD/2, slateXf)
	// Left spine wrap connecting front and back lower hinge plates.
	mats.hardware.addBox(x0, yLow0, -stickD/2-plateT, -W/2, yLow1, stickD/2+plateT, slateXf)

	// Rotating upper hinge straps attached to top stick.
	yTop0 := boardH + stickH - stickH*0.18
	yTop1 := boardH + 2*stickH + plateT*0.4
	mats.hardware.addBox(x0, yTop0, stickD/2+plateT*0.15, x1*0.92+(-W/2)*0.08, yTop1, stickD/2+plateT*1.15, topStickXf)
	mats.hardware.addBox(x0, yTop0, -stickD/2-plateT*1.15, x1*0.92+(-W/2)*0.08, yTop1, -stickD/2-plateT*0.15, topStickXf)

	// Central pivot knuckle pin cylinder running through Z at the hinge pivot.
	pinR := math.Max(0.0032, stickH*0.17)
	pinX := -W/2 + hingeInset
	pinY := boardH + stickH
	mats.hardware.addCylinder(
		mclbVec3{pinX, pinY, -stickD/2 - plateT*1.5},
		mclbVec3{pinX, pinY, stickD/2 + plateT*1.5},
		pinR, pinR, 14, slateXf,
	)

	// Rivets / bolts on fixed lower plate (front & back).
	boltR := math.Max(0.0020, stickH*0.095)
	boltPositions := [][2]float64{
		{-W/2 + plateW*0.32, boardH - stickH*0.22},
		{-W/2 + plateW*0.72, boardH - stickH*0.22},
		{-W/2 + plateW*0.72, boardH + stickH*0.48},
	}
	for _, bp := range boltPositions {
		mats.hardware.addCylinder(
			mclbVec3{bp[0], bp[1], stickD/2 + plateT},
			mclbVec3{bp[0], bp[1], stickD/2 + plateT + boltR*0.9},
			boltR, boltR*0.85, 10, slateXf,
		)
		mats.hardware.addCylinder(
			mclbVec3{bp[0], bp[1], -stickD/2 - plateT - boltR*0.9},
			mclbVec3{bp[0], bp[1], -stickD/2 - plateT},
			boltR*0.85, boltR, 10, slateXf,
		)
	}

	// Bolts on rotating upper strap.
	topBoltX := -W/2 + plateW*0.64
	topBoltY := boardH + stickH*1.52
	mats.hardware.addCylinder(
		mclbVec3{topBoltX, topBoltY, stickD/2 + plateT*1.15},
		mclbVec3{topBoltX, topBoltY, stickD/2 + plateT*1.15 + boltR*0.9},
		boltR, boltR*0.85, 10, topStickXf,
	)
	mats.hardware.addCylinder(
		mclbVec3{topBoltX, topBoltY, -stickD/2 - plateT*1.15 - boltR*0.9},
		mclbVec3{topBoltX, topBoltY, -stickD/2 - plateT*1.15},
		boltR*0.85, boltR, 10, topStickXf,
	)

	// Vintage style adds an extra brass decorative rivet on the right side of the bottom stick.
	if cfg.style == mclbStyleVintage {
		mats.hardware.addCylinder(
			mclbVec3{W/2 - plateW*0.35, boardH + stickH*0.5, -stickD/2 - plateT*0.4},
			mclbVec3{W/2 - plateW*0.35, boardH + stickH*0.5, stickD/2 + plateT*0.4},
			boltR, boltR, 10, slateXf,
		)
	}
}

func mclbAddClassicGrid(mats *mclbMats, rng *mclbRNG, W, boardH, boardD float64, xf mclbXform) {
	z0 := boardD / 2
	relief := math.Max(0.0005, boardD*0.045)
	z1 := z0 + relief
	lw := math.Max(0.0018, W*0.0075)
	marginX := W * 0.065
	marginY := boardH * 0.075
	xL, xR := -W/2+marginX, W/2-marginX
	yB, yT := marginY, boardH-marginY

	// Outer border rectangle.
	mats.markings.addBox(xL, yB, z0, xR, yB+lw, z1, xf)
	mats.markings.addBox(xL, yT-lw, z0, xR, yT, z1, xf)
	mats.markings.addBox(xL, yB, z0, xL+lw, yT, z1, xf)
	mats.markings.addBox(xR-lw, yB, z0, xR, yT, z1, xf)

	// Horizontal dividers: PROD | ROLL-SCENE-TAKE | DIRECTOR | CAMERA | DATE-INT/EXT
	hFracs := []float64{0.22, 0.42, 0.62, 0.80}
	for _, f := range hFracs {
		yy := yB + f*(yT-yB)
		mats.markings.addBox(xL, yy-lw*0.5, z0, xR, yy+lw*0.5, z1, xf)
	}

	// Vertical dividers in the ROLL | SCENE | TAKE row (0.62 .. 0.80).
	yRow0 := yB + 0.62*(yT-yB)
	yRow1 := yB + 0.80*(yT-yB)
	xCol1 := xL + 0.30*(xR-xL)
	xCol2 := xL + 0.68*(xR-xL)
	mats.markings.addBox(xCol1-lw*0.5, yRow0, z0, xCol1+lw*0.5, yRow1, z1, xf)
	mats.markings.addBox(xCol2-lw*0.5, yRow0, z0, xCol2+lw*0.5, yRow1, z1, xf)

	// Vertical divider in the bottom DATE | SYNC/MOS row (0 .. 0.22).
	yFoot1 := yB + 0.22*(yT-yB)
	xFoot := xL + 0.52*(xR-xL)
	mats.markings.addBox(xFoot-lw*0.5, yB, z0, xFoot+lw*0.5, yFoot1, z1, xf)

	// Subtle chalk-written horizontal stroke bars in PROD, SCENE, TAKE, DIRECTOR fields.
	strokeH := lw * 1.35
	// Production title chalk bar
	yProd := yB + 0.88*(yT-yB)
	mats.markings.addBox(xL+W*0.04, yProd, z0, xL+W*(0.42+0.14*rng.float64()), yProd+strokeH, z1, xf)
	// Roll, Scene, Take chalk numerals (rendered using 7-segment chalk strokes).
	rollDigit := int(rng.nextUint64()%9) + 1
	sceneDigit1 := int(rng.nextUint64()%9) + 1
	sceneDigit2 := int(rng.nextUint64() % 10)
	takeDigit := int(rng.nextUint64()%9) + 1
	digH := (yRow1 - yRow0) * 0.56
	digW := digH * 0.56
	digY := yRow0 + (yRow1-yRow0-digH)*0.45
	mclbAddSevenSegDigit(mats.markings, rollDigit, (xL+xCol1)*0.5-digW*0.5, digY, digW, digH, z0, z1, xf)
	mclbAddSevenSegDigit(mats.markings, sceneDigit1, (xCol1+xCol2)*0.5-digW*1.15, digY, digW, digH, z0, z1, xf)
	mclbAddSevenSegDigit(mats.markings, sceneDigit2, (xCol1+xCol2)*0.5+digW*0.15, digY, digW, digH, z0, z1, xf)
	mclbAddSevenSegDigit(mats.markings, takeDigit, (xCol2+xR)*0.5-digW*0.5, digY, digW, digH, z0, z1, xf)

	// Director & Camera chalk lines
	yDir := yB + 0.49*(yT-yB)
	mats.markings.addBox(xL+W*0.05, yDir, z0, xL+W*(0.36+0.12*rng.float64()), yDir+strokeH*0.85, z1, xf)
	yCam := yB + 0.30*(yT-yB)
	mats.markings.addBox(xL+W*0.05, yCam, z0, xL+W*(0.28+0.10*rng.float64()), yCam+strokeH*0.85, z1, xf)
}

func mclbAddVintageDetails(mats *mclbMats, W, boardH, boardD float64, xf mclbXform) {
	z0 := boardD / 2
	relief := math.Max(0.0005, boardD*0.045)
	z1 := z0 + relief
	lw := math.Max(0.0018, W*0.007)

	// Ornate brass corner L-brackets on front and back corners.
	bLen := math.Min(W, boardH) * 0.16
	bW := math.Max(0.009, W*0.038)
	bT := math.Max(0.0016, boardD*0.14)
	corners := [][4]float64{
		{-W / 2, 0, 1, 1},       // bottom-left
		{W / 2, 0, -1, 1},       // bottom-right
		{-W / 2, boardH, 1, -1}, // top-left
		{W / 2, boardH, -1, -1}, // top-right
	}
	for _, c := range corners {
		cx, cy, sx, sy := c[0], c[1], c[2], c[3]
		hx0, hx1 := math.Min(cx, cx+sx*bLen), math.Max(cx, cx+sx*bLen)
		hy0, hy1 := math.Min(cy, cy+sy*bW), math.Max(cy, cy+sy*bW)
		vx0, vx1 := math.Min(cx, cx+sx*bW), math.Max(cx, cx+sx*bW)
		vy0, vy1 := math.Min(cy, cy+sy*bLen), math.Max(cy, cy+sy*bLen)

		// Front and back bracket leaves
		mats.hardware.addBox(hx0, hy0, z0, hx1, hy1, z0+bT, xf)
		mats.hardware.addBox(vx0, vy0, z0, vx1, vy1, z0+bT, xf)
		mats.hardware.addBox(hx0, hy0, -z0-bT, hx1, hy1, -z0, xf)
		mats.hardware.addBox(vx0, vy0, -z0-bT, vx1, vy1, -z0, xf)

		// Brass dome rivet in corner
		rx := cx + sx*bW*0.5
		ry := cy + sy*bW*0.5
		rr := bW * 0.22
		mats.hardware.addCylinder(
			mclbVec3{rx, ry, z0 + bT},
			mclbVec3{rx, ry, z0 + bT + rr*0.7},
			rr, rr*0.75, 10, xf,
		)
	}

	// Double-line ivory vintage hand-lettered border.
	for step, inset := range []float64{0.085, 0.11} {
		xL := -W/2 + W*inset
		xR := W/2 - W*inset
		yB := boardH * (inset * 1.15)
		yT := boardH - boardH*(inset*1.15)
		t := lw
		if step == 1 {
			t = lw * 0.65
		}
		mats.markings.addBox(xL, yB, z0, xR, yB+t, z1, xf)
		mats.markings.addBox(xL, yT-t, z0, xR, yT, z1, xf)
		mats.markings.addBox(xL, yB, z0, xL+t, yT, z1, xf)
		mats.markings.addBox(xR-t, yB, z0, xR, yT, z1, xf)
	}

	// Vintage studio header rule and scene/take rules.
	xL, xR := -W*0.36, W*0.36
	for _, yf := range []float64{0.76, 0.52, 0.30} {
		yy := boardH * yf
		mats.markings.addBox(xL, yy-lw*0.5, z0, xR, yy+lw*0.5, z1, xf)
	}
	mats.markings.addBox(-lw*0.5, boardH*0.30, z0, lw*0.5, boardH*0.52, z1, xf)

	// Ornate studio placard bar in header.
	mats.markings.addBox(-W*0.24, boardH*0.81, z0, W*0.24, boardH*0.84, z1, xf)
}

func mclbAddTimecodeDetails(mats *mclbMats, rng *mclbRNG, W, boardH, boardD float64, xf mclbXform) string {
	zFront := boardD / 2
	zBack := -boardD / 2

	// Smoked dark LED timecode display housing inset near top of slate.
	ledBoxW := W * 0.84
	ledBoxH := boardH * 0.24
	ledY1 := boardH * 0.93
	ledY0 := ledY1 - ledBoxH
	ledDepth := math.Max(0.003, boardD*0.35)
	mats.ledHousing.addBox(-ledBoxW/2, ledY0, zFront-0.0005, ledBoxW/2, ledY1, zFront+ledDepth, xf)

	// Deterministic SMPTE timecode HH:MM:SS:FF from seed.
	hh := int(rng.nextUint64()%23) + 1
	mm := int(rng.nextUint64() % 60)
	ss := int(rng.nextUint64() % 60)
	ff := int(rng.nextUint64() % 24)
	tc := fmt.Sprintf("%02d:%02d:%02d:%02d", hh, mm, ss, ff)

	digits := []int{hh / 10, hh % 10, mm / 10, mm % 10, ss / 10, ss % 10, ff / 10, ff % 10}
	padX := ledBoxW * 0.055
	innerW := ledBoxW - 2*padX
	// 8 digits + 3 colon slots (each colon takes 0.45 digit width) + gaps.
	unitW := innerW / (8.0*1.18 + 3.0*0.55)
	digW := unitW * 0.96
	digH := ledBoxH * 0.68
	digY := ledY0 + (ledBoxH-digH)*0.5
	ledZ0 := zFront + ledDepth
	ledZ1 := ledZ0 + math.Max(0.0007, boardD*0.07)

	curX := -ledBoxW/2 + padX
	for i, d := range digits {
		mclbAddSevenSegDigit(mats.ledRed, d, curX, digY, digW, digH, ledZ0, ledZ1, xf)
		curX += unitW * 1.18
		if i == 1 || i == 3 || i == 5 {
			dotS := math.Max(0.0018, digH*0.13)
			dotX := curX + unitW*0.15
			mats.ledRed.addBox(dotX, digY+digH*0.25, ledZ0, dotX+dotS, digY+digH*0.25+dotS, ledZ1, xf)
			mats.ledRed.addBox(dotX, digY+digH*0.64, ledZ0, dotX+dotS, digY+digH*0.64+dotS, ledZ1, xf)
			curX += unitW * 0.55
		}
	}

	// Dry-erase printed dark grid lines below the LED bar.
	lw := math.Max(0.0016, W*0.0065)
	relief := math.Max(0.0004, boardD*0.04)
	xL, xR := -W*0.44, W*0.44
	yB, yT := boardH*0.08, ledY0-boardH*0.05
	mats.markings.addBox(xL, yB, zFront, xR, yB+lw, zFront+relief, xf)
	mats.markings.addBox(xL, yT-lw, zFront, xR, yT, zFront+relief, xf)
	mats.markings.addBox(xL, yB, zFront, xL+lw, yT, zFront+relief, xf)
	mats.markings.addBox(xR-lw, yB, zFront, xR, yT, zFront+relief, xf)

	for _, f := range []float64{0.32, 0.64} {
		yy := yB + f*(yT-yB)
		mats.markings.addBox(xL, yy-lw*0.5, zFront, xR, yy+lw*0.5, zFront+relief, xf)
	}
	yMid0 := yB + 0.64*(yT-yB)
	for _, xfCol := range []float64{0.33, 0.66} {
		xx := xL + xfCol*(xR-xL)
		mats.markings.addBox(xx-lw*0.5, yMid0, zFront, xx+lw*0.5, yT, zFront+relief, xf)
	}

	// Rear anodized aluminum electronics / AA battery pack housing.
	packW := W * 0.54
	packH := boardH * 0.42
	packD := math.Max(0.018, boardD*2.2)
	packY0 := boardH * 0.46
	mats.ledHousing.addBox(-packW/2, packY0, zBack-packD, packW/2, packY0+packH, zBack, xf)

	// Battery door bezel & latch on back of pack.
	doorW := packW * 0.62
	doorH := packH * 0.68
	mats.frame.addBox(-doorW/2, packY0+packH*0.14, zBack-packD-0.002, doorW/2, packY0+packH*0.14+doorH, zBack-packD, xf)

	// Metallic BNC timecode sync port + rotary selector knob on side/bottom of battery pack.
	bncR := math.Max(0.0045, packD*0.24)
	mats.hardware.addCylinder(
		mclbVec3{packW / 2, packY0 + packH*0.35, zBack - packD*0.5},
		mclbVec3{packW/2 + bncR*2.4, packY0 + packH*0.35, zBack - packD*0.5},
		bncR, bncR*0.88, 12, xf,
	)
	knobR := math.Max(0.006, packD*0.34)
	mats.rubber.addCylinder(
		mclbVec3{-packW * 0.36, packY0 + packH*0.76, zBack - packD - knobR*0.8},
		mclbVec3{-packW * 0.36, packY0 + packH*0.76, zBack - packD},
		knobR, knobR*0.95, 14, xf,
	)

	return tc
}

// mclbSevenSegMasks maps digits 0..9 to 7-segment bitmasks:
// bit 0: top, 1: top-right, 2: bottom-right, 3: bottom, 4: bottom-left, 5: top-left, 6: middle.
var mclbSevenSegMasks = [10]uint8{
	0b0111111, // 0
	0b0000110, // 1
	0b1011011, // 2
	0b1001111, // 3
	0b1100110, // 4
	0b1101101, // 5
	0b1111101, // 6
	0b0000111, // 7
	0b1111111, // 8
	0b1101111, // 9
}

func mclbAddSevenSegDigit(sub *mclbSubmesh, digit int, x0, y0, w, h, z0, z1 float64, xf mclbXform) {
	if digit < 0 || digit > 9 {
		return
	}
	mask := mclbSevenSegMasks[digit]
	t := math.Max(0.0014, math.Min(w, h)*0.16)
	gap := t * 0.25
	midY := y0 + h*0.5

	// 0: top
	if mask&(1<<0) != 0 {
		sub.addBox(x0+t*0.5+gap, y0+h-t, z0, x0+w-t*0.5-gap, y0+h, z1, xf)
	}
	// 1: top-right
	if mask&(1<<1) != 0 {
		sub.addBox(x0+w-t, midY+gap, z0, x0+w, y0+h-t*0.5-gap, z1, xf)
	}
	// 2: bottom-right
	if mask&(1<<2) != 0 {
		sub.addBox(x0+w-t, y0+t*0.5+gap, z0, x0+w, midY-gap, z1, xf)
	}
	// 3: bottom
	if mask&(1<<3) != 0 {
		sub.addBox(x0+t*0.5+gap, y0, z0, x0+w-t*0.5-gap, y0+t, z1, xf)
	}
	// 4: bottom-left
	if mask&(1<<4) != 0 {
		sub.addBox(x0, y0+t*0.5+gap, z0, x0+t, midY-gap, z1, xf)
	}
	// 5: top-left
	if mask&(1<<5) != 0 {
		sub.addBox(x0, midY+gap, z0, x0+t, y0+h-t*0.5-gap, z1, xf)
	}
	// 6: middle
	if mask&(1<<6) != 0 {
		sub.addBox(x0+t*0.5+gap, midY-t*0.5, z0, x0+w-t*0.5-gap, midY+t*0.5, z1, xf)
	}
}

func mclbAddWoodenEasel(mats *mclbMats, rng *mclbRNG, cfg mclbConfig, W, H, D float64, slateXf mclbXform) {
	idXf := mclbXform{}
	legW := math.Max(0.010, W*0.042)
	legT := math.Max(0.008, D*0.42)
	easelH := H * 0.92
	frontZ := slateXf.offset.z + D*0.45
	topZ := -easelH * 0.24
	rearZ := -easelH * 0.44
	baseHalfX := W * 0.36
	topHalfX := W * 0.14

	// Twin front angled easel legs (left & right).
	for _, side := range []float64{-1, 1} {
		bot := mclbVec3{side * baseHalfX, 0, frontZ}
		top := mclbVec3{side * topHalfX, easelH, topZ}
		mclbAddBeam(mats.stand, bot, top, legW, legT, idXf)
	}

	// Rear hinged prop leg + brass pivot pin at apex.
	mclbAddBeam(mats.stand, mclbVec3{0, 0, rearZ}, mclbVec3{0, easelH * 0.96, topZ - legT*0.6}, legW*0.95, legT*0.95, idXf)
	mats.hardware.addCylinder(
		mclbVec3{-topHalfX - legW*0.6, easelH * 0.95, topZ},
		mclbVec3{topHalfX + legW*0.6, easelH * 0.95, topZ},
		legW*0.24, legW*0.24, 12, idXf,
	)

	// Upper horizontal crossbar connecting the front legs.
	crossY := easelH * 0.62
	crossFrac := crossY / easelH
	crossHalfX := baseHalfX + (topHalfX-baseHalfX)*crossFrac
	crossZ := frontZ + (topZ-frontZ)*crossFrac
	mats.stand.addBox(-crossHalfX, crossY-legW*0.45, crossZ-legT*0.45, crossHalfX, crossY+legW*0.45, crossZ+legT*0.45, idXf)

	// Horizontal support ledge under the slate bottom edge + front retaining lip.
	ledgeY := slateXf.offset.y
	ledgeW := W * 0.92
	ledgeD := math.Max(0.026, D*1.55)
	ledgeZ0 := slateXf.offset.z - D*0.65
	ledgeZ1 := ledgeZ0 + ledgeD
	mats.stand.addBox(-ledgeW/2, ledgeY-legT, ledgeZ0, ledgeW/2, ledgeY, ledgeZ1, idXf)
	mats.stand.addBox(-ledgeW/2, ledgeY, ledgeZ1-legT*0.6, ledgeW/2, ledgeY+legT*0.85, ledgeZ1, idXf)

	// Rear stay bar linking front crossbar to rear leg.
	stayY := easelH * 0.30
	stayFrontZ := frontZ + (topZ-frontZ)*(stayY/easelH)
	stayRearZ := rearZ + (topZ-rearZ)*(stayY/easelH)
	mats.hardware.addBox(-legW*0.22, stayY-legT*0.22, stayRearZ, legW*0.22, stayY+legT*0.22, stayFrontZ, idXf)

	// Piece of white chalk resting on the front easel ledge.
	chalkR := math.Max(0.0042, D*0.20)
	chalkLen := math.Min(W*0.24, 0.072)
	chalkYaw := (rng.float64() - 0.5) * 0.14
	chalkX := W * 0.24
	chalkZ := ledgeZ1 - legT*0.6 - chalkR*1.15
	chalkY := ledgeY + chalkR
	cDir := mclbVec3{math.Cos(chalkYaw), 0, math.Sin(chalkYaw)}
	cA := mclbSub(mclbVec3{chalkX, chalkY, chalkZ}, mclbMul(cDir, chalkLen*0.5))
	cB := mclbAdd(mclbVec3{chalkX, chalkY, chalkZ}, mclbMul(cDir, chalkLen*0.5))
	mats.tool.addCylinder(cA, cB, chalkR, chalkR*0.84, 12, idXf)
}

func mclbAddStudioStand(mats *mclbMats, rng *mclbRNG, cfg mclbConfig, W, H, D float64, slateXf mclbXform) {
	idXf := mclbXform{}
	baseW := W * 0.88
	baseD := math.Max(0.11, H*0.46)
	baseH := math.Max(0.011, D*0.52)
	footH := math.Max(0.003, baseH*0.28)
	baseZ0 := -baseD * 0.58
	baseZ1 := baseD * 0.42

	// Weighted matte-black beveled studio base plate.
	mats.stand.addBox(-baseW/2, footH, baseZ0, baseW/2, footH+baseH, baseZ1, idXf)
	// Four rubber feet pads at corners.
	footR := math.Max(0.008, baseW*0.036)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{baseZ0 + footR*1.5, baseZ1 - footR*1.5} {
			mats.rubber.addCylinder(
				mclbVec3{sx * (baseW/2 - footR*1.5), 0, sz},
				mclbVec3{sx * (baseW/2 - footR*1.5), footH, sz},
				footR, footR, 12, idXf,
			)
		}
	}

	// Twin brushed-aluminum angled cradle arms + rubber channel grips.
	armW := math.Max(0.012, W*0.048)
	armD := math.Max(0.010, D*0.48)
	armH := H * 0.58
	for _, side := range []float64{-1, 1} {
		ax := side * (W * 0.28)
		bot := mclbVec3{ax, footH + baseH, slateXf.offset.z - D*0.45}
		top := mclbVec3{ax, footH + baseH + armH, slateXf.offset.z - D*0.45 - armH*math.Tan(-slateXf.tiltRad)}
		mclbAddBeam(mats.hardware, bot, top, armW, armD, idXf)

		// Front lower rubber U-cradle lip holding the slate bottom edge.
		cradleZ := slateXf.offset.z + D*0.55
		mats.rubber.addBox(ax-armW*0.65, footH+baseH, slateXf.offset.z-D*0.75, ax+armW*0.65, slateXf.offset.y, cradleZ+armD*0.7, idXf)
		mats.rubber.addBox(ax-armW*0.65, slateXf.offset.y, cradleZ, ax+armW*0.65, slateXf.offset.y+armD*0.95, cradleZ+armD*0.7, idXf)
	}

	// Front tray lip on base plate.
	trayZ := baseZ1 - armD*0.9
	mats.stand.addBox(-baseW*0.46, footH+baseH, trayZ, baseW*0.46, footH+baseH+armD*0.55, baseZ1, idXf)

	// Dry-erase marker (timecode) or chalk stick (director) resting in the front tray groove.
	toolY := footH + baseH + math.Max(0.0055, D*0.24)
	toolZ := trayZ - math.Max(0.007, D*0.32)
	toolYaw := (rng.float64() - 0.5) * 0.08
	dir := mclbVec3{math.Cos(toolYaw), 0, math.Sin(toolYaw)}
	if cfg.style == mclbStyleTimecode {
		r := math.Max(0.0055, D*0.25)
		bodyLen := math.Min(W*0.38, 0.115)
		capLen := bodyLen * 0.34
		center := mclbVec3{0, toolY, toolZ}
		pBodyA := mclbSub(center, mclbMul(dir, bodyLen*0.55))
		pBodyB := mclbAdd(center, mclbMul(dir, bodyLen*0.25))
		pCapB := mclbAdd(pBodyB, mclbMul(dir, capLen))
		mats.tool.addCylinder(pBodyA, pBodyB, r*0.92, r, 14, idXf)
		mats.rubber.addCylinder(pBodyB, pCapB, r*1.08, r*1.02, 14, idXf)
		// Pocket clip on marker cap.
		clipCenter := mclbAdd(pBodyB, mclbAdd(mclbMul(dir, capLen*0.4), mclbVec3{0, r * 1.15, 0}))
		mats.rubber.addOrientedBox(clipCenter, capLen*0.45, r*0.18, r*0.22, 0, -toolYaw, 0, idXf)
	} else {
		r := math.Max(0.0044, D*0.20)
		chalkLen := math.Min(W*0.26, 0.075)
		center := mclbVec3{W * 0.16, toolY, toolZ}
		cA := mclbSub(center, mclbMul(dir, chalkLen*0.5))
		cB := mclbAdd(center, mclbMul(dir, chalkLen*0.5))
		mats.tool.addCylinder(cA, cB, r, r*0.86, 12, idXf)
	}
}

// mclbAddBeam builds a rectangular beam connecting points a and b with cross-section (w along X, t perpendicular).
func mclbAddBeam(sub *mclbSubmesh, a, b mclbVec3, w, t float64, xf mclbXform) {
	axis := mclbSub(b, a)
	length := mclbLen(axis)
	if length <= 1e-9 {
		return
	}
	dir := mclbMul(axis, 1.0/length)
	side := mclbVec3{1, 0, 0}
	if math.Abs(dir.x) > 0.9 {
		side = mclbVec3{0, 0, 1}
	}
	u := mclbNorm(mclbCross(dir, side))
	v := mclbNorm(mclbCross(u, dir))
	hu := mclbMul(u, t*0.5)
	hv := mclbMul(v, w*0.5)

	c := func(base, du, dv mclbVec3) mclbVec3 {
		return xf.point(mclbAdd(base, mclbAdd(du, dv)))
	}
	a0 := c(a, mclbMul(hu, -1), mclbMul(hv, -1))
	a1 := c(a, hu, mclbMul(hv, -1))
	a2 := c(a, hu, hv)
	a3 := c(a, mclbMul(hu, -1), hv)
	b0 := c(b, mclbMul(hu, -1), mclbMul(hv, -1))
	b1 := c(b, hu, mclbMul(hv, -1))
	b2 := c(b, hu, hv)
	b3 := c(b, mclbMul(hu, -1), hv)

	sub.addQuad(a0, b0, b1, a1)
	sub.addQuad(a1, b1, b2, a2)
	sub.addQuad(a2, b2, b3, a3)
	sub.addQuad(a3, a0, b0, b3)
	sub.addQuad(a3, a2, a1, a0)
	sub.addQuad(b0, b3, b2, b1)
}

func mclbGroundSubmeshes(subs []*mclbSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// -----------------------------------------------------------------------------
// PBR Material Definitions & GLB Export
// -----------------------------------------------------------------------------

type mclbMatDef struct {
	sub *mclbSubmesh
	mat scenemodel.Material
}

func mclbBuildParts(mats *mclbMats, cfg mclbConfig) ([]scenemodel.Part, []string) {
	// Style-tuned PBR parameters.
	boardMat := scenemodel.Material{
		Name:      "clapperboard_board",
		BaseColor: mclbVec4(mclbHexLinear("#191b1e"), 1.0),
		Roughness: 0.90,
		Metallic:  0.02,
	}
	frameMat := scenemodel.Material{
		Name:      "clapperboard_frame",
		BaseColor: mclbVec4(mclbHexLinear("#26292e"), 1.0),
		Roughness: 0.62,
		Metallic:  0.08,
	}
	stripeDarkMat := scenemodel.Material{
		Name:      "clapperboard_stripe_dark",
		BaseColor: mclbVec4(mclbHexLinear("#141619"), 1.0),
		Roughness: 0.72,
		Metallic:  0.02,
	}
	stripeLitMat := scenemodel.Material{
		Name:      "clapperboard_stripe_light",
		BaseColor: mclbVec4(mclbHexLinear("#eceef0"), 1.0),
		Roughness: 0.68,
		Metallic:  0.02,
	}
	hardwareMat := scenemodel.Material{
		Name:      "clapperboard_hardware",
		BaseColor: mclbVec4(mclbHexLinear("#c2c8d0"), 1.0),
		Roughness: 0.30,
		Metallic:  0.88,
	}
	markingsMat := scenemodel.Material{
		Name:      "clapperboard_markings",
		BaseColor: mclbVec4(mclbHexLinear("#e6e8ea"), 1.0),
		Roughness: 0.86,
		Metallic:  0.0,
	}
	standMat := scenemodel.Material{
		Name:      "clapperboard_stand",
		BaseColor: mclbVec4(mclbHexLinear("#8c6239"), 1.0),
		Roughness: 0.76,
		Metallic:  0.02,
	}

	switch cfg.style {
	case mclbStyleTimecode:
		boardMat = scenemodel.Material{
			Name:      "clapperboard_acrylic",
			BaseColor: mclbVec4(mclbHexLinear("#dde6ee"), 0.76),
			Roughness: 0.20,
			Metallic:  0.02,
			AlphaMode: render3d.AlphaBlend,
		}
		frameMat = scenemodel.Material{
			Name:      "clapperboard_anodized_bezel",
			BaseColor: mclbVec4(mclbHexLinear("#22262c"), 1.0),
			Roughness: 0.38,
			Metallic:  0.76,
		}
		markingsMat = scenemodel.Material{
			Name:      "clapperboard_printed_grid",
			BaseColor: mclbVec4(mclbHexLinear("#1b1f24"), 1.0),
			Roughness: 0.55,
			Metallic:  0.02,
		}
		standMat = scenemodel.Material{
			Name:      "clapperboard_studio_base",
			BaseColor: mclbVec4(mclbHexLinear("#1f2226"), 1.0),
			Roughness: 0.48,
			Metallic:  0.62,
		}
	case mclbStyleVintage:
		boardMat = scenemodel.Material{
			Name:      "clapperboard_mahogany",
			BaseColor: mclbVec4(mclbHexLinear("#4b2015"), 1.0),
			Roughness: 0.42,
			Metallic:  0.04,
		}
		frameMat = scenemodel.Material{
			Name:      "clapperboard_mahogany_trim",
			BaseColor: mclbVec4(mclbHexLinear("#36150e"), 1.0),
			Roughness: 0.38,
			Metallic:  0.04,
		}
		stripeLitMat = scenemodel.Material{
			Name:      "clapperboard_aged_ivory",
			BaseColor: mclbVec4(mclbHexLinear("#dfd3b8"), 1.0),
			Roughness: 0.72,
			Metallic:  0.02,
		}
		hardwareMat = scenemodel.Material{
			Name:      "clapperboard_antique_brass",
			BaseColor: mclbVec4(mclbHexLinear("#c49a45"), 1.0),
			Roughness: 0.32,
			Metallic:  0.86,
		}
		markingsMat = scenemodel.Material{
			Name:      "clapperboard_ivory_lettering",
			BaseColor: mclbVec4(mclbHexLinear("#e8dcc2"), 1.0),
			Roughness: 0.78,
			Metallic:  0.02,
		}
		standMat = scenemodel.Material{
			Name:      "clapperboard_mahogany_easel",
			BaseColor: mclbVec4(mclbHexLinear("#562619"), 1.0),
			Roughness: 0.46,
			Metallic:  0.03,
		}
	case mclbStyleDirector:
		frameMat = scenemodel.Material{
			Name:      "clapperboard_aluminum_frame",
			BaseColor: mclbVec4(mclbHexLinear("#aeb5bd"), 1.0),
			Roughness: 0.34,
			Metallic:  0.84,
		}
		standMat = scenemodel.Material{
			Name:      "clapperboard_studio_base",
			BaseColor: mclbVec4(mclbHexLinear("#1d2024"), 1.0),
			Roughness: 0.46,
			Metallic:  0.66,
		}
	}

	defs := []mclbMatDef{
		{sub: mats.board, mat: boardMat},
		{sub: mats.frame, mat: frameMat},
		{sub: mats.stripeDark, mat: stripeDarkMat},
		{sub: mats.stripeLit, mat: stripeLitMat},
		{sub: mats.hardware, mat: hardwareMat},
		{sub: mats.markings, mat: markingsMat},
		{sub: mats.stand, mat: standMat},
		{
			sub: mats.ledRed,
			mat: scenemodel.Material{
				Name:      "clapperboard_led_red",
				BaseColor: mclbVec4(mclbHexLinear("#ff2b1a"), 1.0),
				Emissive:  math3d.Vec3{X: 2.4, Y: 0.14, Z: 0.08},
				Roughness: 0.25,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.ledHousing,
			mat: scenemodel.Material{
				Name:      "clapperboard_led_housing",
				BaseColor: mclbVec4(mclbHexLinear("#111317"), 1.0),
				Roughness: 0.32,
				Metallic:  0.42,
			},
		},
		{
			sub: mats.tool,
			mat: scenemodel.Material{
				Name:      "clapperboard_writing_tool",
				BaseColor: mclbVec4(mclbHexLinear("#f2f1ec"), 1.0),
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "clapperboard_rubber",
				BaseColor: mclbVec4(mclbHexLinear("#1c1e22"), 1.0),
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barYellow,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_yellow",
				BaseColor: mclbVec4(mclbHexLinear("#e6c925"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barCyan,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_cyan",
				BaseColor: mclbVec4(mclbHexLinear("#22c6d4"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barGreen,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_green",
				BaseColor: mclbVec4(mclbHexLinear("#2bbd4c"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barMagenta,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_magenta",
				BaseColor: mclbVec4(mclbHexLinear("#cf33a8"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barRed,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_red",
				BaseColor: mclbVec4(mclbHexLinear("#d42c24"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.barBlue,
			mat: scenemodel.Material{
				Name:      "clapperboard_bar_blue",
				BaseColor: mclbVec4(mclbHexLinear("#2452c7"), 1.0),
				Roughness: 0.45,
				Metallic:  0.02,
			},
		},
	}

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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}
	return parts, matNames
}

func mclbWriteGLB(outPath string, opts mclbOptions) (mclbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclbReport{}, errors.New("gen mesh clapperboard: output path is required")
	}
	built, rep, err := mclbBuildClapperboard(opts)
	if err != nil {
		return mclbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclbReport{}, fmt.Errorf("gen mesh clapperboard: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclbReport{}, fmt.Errorf("gen mesh clapperboard: mkdir: %w", err)
	}
	if err := mclbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclbReport{}, fmt.Errorf("gen mesh clapperboard: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Color, PRNG & File Helpers
// -----------------------------------------------------------------------------

func mclbVec4(rgb [3]float64, alpha float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: alpha,
	}
}

func mclbHexLinear(hex string) [3]float64 {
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
		return mclbSRGBToLinear(float64(v) / 255.0)
	}
	return [3]float64{parseByte(s[0:2]), parseByte(s[2:4]), parseByte(s[4:6])}
}

func mclbSRGBToLinear(c float64) float64 {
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

type mclbRNG struct {
	state uint64
}

func mclbNewRNG(seed int64) *mclbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclbRNG{state: s}
}

func (r *mclbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mclbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclbCleanZero(v[0]), mclbCleanZero(v[1]), mclbCleanZero(v[2])}
}

func mclbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mclbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshclapperboard-*.tmp")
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
