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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshgreenhousebenchCommand = &clikit.Command{
	Name:    "meshgreenhousebench",
	Summary: "Generate procedural botanical greenhouse potting and seedling bench GLBs (potting, nursery, victorian)",
	Define:  mghbnDefine,
}

const (
	mghbnDefaultStyle  = "potting"
	mghbnDefaultWidth  = 1.60
	mghbnDefaultDepth  = 0.70
	mghbnDefaultHeight = 0.85
	mghbnDefaultPots   = 6
	mghbnDefaultSeed   = int64(1)

	mghbnMinWidth  = 0.60
	mghbnMaxWidth  = 4.00
	mghbnMinDepth  = 0.40
	mghbnMaxDepth  = 2.00
	mghbnMinHeight = 0.50
	mghbnMaxHeight = 1.40
	mghbnMinPots   = 0
	mghbnMaxPots   = 24
	mghbnCylSegs   = 16
)

type mghbnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Pots   int
	Lit    bool
	Seed   int64
}

type mghbnResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pots      int        `json:"pots"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mghbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pots    int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mghbnDefaultStyle, "greenhouse bench `style`: potting, nursery, or victorian")
	fs.Float64Var(&width, "width", mghbnDefaultWidth, "bench `width` in meters (0.6..4.0)")
	fs.Float64Var(&depth, "depth", mghbnDefaultDepth, "bench `depth` in meters (0.4..2.0)")
	fs.Float64Var(&height, "height", mghbnDefaultHeight, "work surface `height` in meters (0.5..1.4)")
	fs.IntVar(&pots, "pots", mghbnDefaultPots, "number of clay pots or planters (0..24)")
	fs.BoolVar(&lit, "lit", false, "include overhead LED grow-light bar with warm illumination")
	fs.Int64Var(&seed, "seed", mghbnDefaultSeed, "deterministic PRNG `seed` for pot, foliage, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh greenhousebench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh greenhousebench needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mghbnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be potting, nursery, or victorian, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mghbnMinWidth || width > mghbnMaxWidth {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mghbnMinWidth, mghbnMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mghbnMinDepth || depth > mghbnMaxDepth {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mghbnMinDepth, mghbnMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mghbnMinHeight || height > mghbnMaxHeight {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mghbnMinHeight, mghbnMaxHeight, height)
		}
		if pots < mghbnMinPots || pots > mghbnMaxPots {
			return clikit.Usagef("-pots must be in [%d, %d], got %d", mghbnMinPots, mghbnMaxPots, pots)
		}

		opts := mghbnOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Pots:   pots,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mghbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshgreenhousebench"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, pots=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Pots, doc.Lit,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mghbnValidStyle(style string) bool {
	switch style {
	case "potting", "nursery", "victorian":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type mghbnRNG struct {
	state uint64
}

func mghbnNewRNG(seed int64) *mghbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mghbnRNG{state: s}
}

func (r *mghbnRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mghbnRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mghbnRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mghbnRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func mghbnCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mghbnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mghbnCleanFloat(v[0]), mghbnCleanFloat(v[1]), mghbnCleanFloat(v[2])}
}

func mghbnRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mghbnNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type mghbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mghbnSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *mghbnSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, mghbnNormalize3(nx, ny, nz))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mghbnSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mghbnSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mghbnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (sm *mghbnSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n  [3]float64
		vs [4][3]float64
		uv [4][2]float64
	}{
		// +Z front
		{
			n:  [3]float64{0, 0, 1},
			vs: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			uv: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
		// -Z back
		{
			n:  [3]float64{0, 0, -1},
			vs: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			uv: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
		// +X right
		{
			n:  [3]float64{1, 0, 0},
			vs: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			uv: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// -X left
		{
			n:  [3]float64{-1, 0, 0},
			vs: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			uv: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// +Y top
		{
			n:  [3]float64{0, 1, 0},
			vs: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			uv: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
		// -Y bottom
		{
			n:  [3]float64{0, -1, 0},
			vs: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			uv: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
	}

	for _, f := range faces {
		nx, ny, nz := mghbnRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			vx, vy, vz := mghbnRotateEuler(f.vs[i][0], f.vs[i][1], f.vs[i][2], rx, ry, rz)
			idx[i] = sm.addVertex(cx+vx, cy+vy, cz+vz, nx, ny, nz, f.uv[i][0], f.uv[i][1])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (sm *mghbnSubmesh) addCylinder(cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	if height <= 0 || segs < 3 || (rBottom <= 0 && rTop <= 0) {
		return
	}
	y1 := y0 + height
	dr := rBottom - rTop
	slopeLen := math.Hypot(height, dr)
	nySlope := dr / slopeLen
	nrSlope := height / slopeLen

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		v0 := sm.addVertex(cx+rBottom*c0, y0, cz+rBottom*s0, c0*nrSlope, nySlope, s0*nrSlope, u0, 0)
		v1 := sm.addVertex(cx+rBottom*c1, y0, cz+rBottom*s1, c1*nrSlope, nySlope, s1*nrSlope, u1, 0)
		v2 := sm.addVertex(cx+rTop*c1, y1, cz+rTop*s1, c1*nrSlope, nySlope, s1*nrSlope, u1, 1)
		v3 := sm.addVertex(cx+rTop*c0, y1, cz+rTop*s0, c0*nrSlope, nySlope, s0*nrSlope, u0, 1)
		sm.addQuad(v0, v3, v2, v1)
	}

	if capTop && rTop > 1e-6 {
		center := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+rTop*c, y1, cz+rTop*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(center, ring[next], ring[i])
		}
	}

	if capBottom && rBottom > 1e-6 {
		center := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+rBottom*c, y0, cz+rBottom*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(center, ring[i], ring[next])
		}
	}
}

func (sm *mghbnSubmesh) addRotatedCylinder(cx, cy, cz, rBottom, rTop, length float64, segs int, rx, ry, rz float64) {
	if length <= 0 || segs < 3 || (rBottom <= 0 && rTop <= 0) {
		return
	}
	hy := length * 0.5
	dr := rBottom - rTop
	slopeLen := math.Hypot(length, dr)
	nySlope := dr / slopeLen
	nrSlope := length / slopeLen

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pts := [4][3]float64{
			{rBottom * c0, -hy, rBottom * s0},
			{rBottom * c1, -hy, rBottom * s1},
			{rTop * c1, hy, rTop * s1},
			{rTop * c0, hy, rTop * s0},
		}
		nrms := [4][3]float64{
			{c0 * nrSlope, nySlope, s0 * nrSlope},
			{c1 * nrSlope, nySlope, s1 * nrSlope},
			{c1 * nrSlope, nySlope, s1 * nrSlope},
			{c0 * nrSlope, nySlope, s0 * nrSlope},
		}
		uvs := [4][2]float64{{u0, 0}, {u1, 0}, {u1, 1}, {u0, 1}}
		var idx [4]uint32
		for k := 0; k < 4; k++ {
			px, py, pz := mghbnRotateEuler(pts[k][0], pts[k][1], pts[k][2], rx, ry, rz)
			nx, ny, nz := mghbnRotateEuler(nrms[k][0], nrms[k][1], nrms[k][2], rx, ry, rz)
			idx[k] = sm.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[k][0], uvs[k][1])
		}
		sm.addQuad(idx[0], idx[3], idx[2], idx[1])
	}

	if rTop > 1e-6 {
		tx, ty, tz := mghbnRotateEuler(0, hy, 0, rx, ry, rz)
		nx, ny, nz := mghbnRotateEuler(0, 1, 0, rx, ry, rz)
		center := sm.addVertex(cx+tx, cy+ty, cz+tz, nx, ny, nz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			px, py, pz := mghbnRotateEuler(rTop*c, hy, rTop*s, rx, ry, rz)
			ring[i] = sm.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(center, ring[next], ring[i])
		}
	}
	if rBottom > 1e-6 {
		bx, by, bz := mghbnRotateEuler(0, -hy, 0, rx, ry, rz)
		nx, ny, nz := mghbnRotateEuler(0, -1, 0, rx, ry, rz)
		center := sm.addVertex(cx+bx, cy+by, cz+bz, nx, ny, nz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			px, py, pz := mghbnRotateEuler(rBottom*c, -hy, rBottom*s, rx, ry, rz)
			ring[i] = sm.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.addTri(center, ring[i], ring[next])
		}
	}
}

func (sm *mghbnSubmesh) addHollowRim(cx, y0, cz, rOuter, rInner, height float64, segs int) {
	if height <= 0 || segs < 3 || rOuter <= rInner || rInner <= 0 {
		return
	}
	y1 := y0 + height
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer wall
		o0 := sm.addVertex(cx+rOuter*c0, y0, cz+rOuter*s0, c0, 0, s0, u0, 0)
		o1 := sm.addVertex(cx+rOuter*c1, y0, cz+rOuter*s1, c1, 0, s1, u1, 0)
		o2 := sm.addVertex(cx+rOuter*c1, y1, cz+rOuter*s1, c1, 0, s1, u1, 1)
		o3 := sm.addVertex(cx+rOuter*c0, y1, cz+rOuter*s0, c0, 0, s0, u0, 1)
		sm.addQuad(o0, o3, o2, o1)

		// Inner wall
		i0 := sm.addVertex(cx+rInner*c0, y0, cz+rInner*s0, -c0, 0, -s0, u0, 0)
		i1 := sm.addVertex(cx+rInner*c1, y0, cz+rInner*s1, -c1, 0, -s1, u1, 0)
		i2 := sm.addVertex(cx+rInner*c1, y1, cz+rInner*s1, -c1, 0, -s1, u1, 1)
		i3 := sm.addVertex(cx+rInner*c0, y1, cz+rInner*s0, -c0, 0, -s0, u0, 1)
		sm.addQuad(i0, i1, i2, i3)

		// Top rim face
		t0 := sm.addVertex(cx+rOuter*c0, y1, cz+rOuter*s0, 0, 1, 0, u0, 0)
		t1 := sm.addVertex(cx+rOuter*c1, y1, cz+rOuter*s1, 0, 1, 0, u1, 0)
		t2 := sm.addVertex(cx+rInner*c1, y1, cz+rInner*s1, 0, 1, 0, u1, 1)
		t3 := sm.addVertex(cx+rInner*c0, y1, cz+rInner*s0, 0, 1, 0, u0, 1)
		sm.addQuad(t0, t3, t2, t1)

		// Bottom rim face
		b0 := sm.addVertex(cx+rOuter*c0, y0, cz+rOuter*s0, 0, -1, 0, u0, 0)
		b1 := sm.addVertex(cx+rOuter*c1, y0, cz+rOuter*s1, 0, -1, 0, u1, 0)
		b2 := sm.addVertex(cx+rInner*c1, y0, cz+rInner*s1, 0, -1, 0, u1, 1)
		b3 := sm.addVertex(cx+rInner*c0, y0, cz+rInner*s0, 0, -1, 0, u0, 1)
		sm.addQuad(b0, b1, b2, b3)
	}
}

func (sm *mghbnSubmesh) addLatheProfile(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for p := 0; p < len(profile)-1; p++ {
		r0, h0 := profile[p][0], profile[p][1]
		r1, h1 := profile[p+1][0], profile[p+1][1]
		dy := h1 - h0
		dr := r0 - r1
		segLen := math.Hypot(dy, dr)
		if segLen < 1e-8 {
			continue
		}
		nr := dy / segLen
		ny := dr / segLen
		v0Coord := float64(p) / float64(len(profile)-1)
		v1Coord := float64(p+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a0 := u0 * 2 * math.Pi
			a1 := u1 * 2 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			q0 := sm.addVertex(cx+r0*c0, y0+h0, cz+r0*s0, c0*nr, ny, s0*nr, u0, v0Coord)
			q1 := sm.addVertex(cx+r0*c1, y0+h0, cz+r0*s1, c1*nr, ny, s1*nr, u1, v0Coord)
			q2 := sm.addVertex(cx+r1*c1, y0+h1, cz+r1*s1, c1*nr, ny, s1*nr, u1, v1Coord)
			q3 := sm.addVertex(cx+r1*c0, y0+h1, cz+r1*s0, c0*nr, ny, s0*nr, u0, v1Coord)
			if r1 < 1e-6 {
				sm.addTri(q0, q3, q1)
			} else if r0 < 1e-6 {
				sm.addTri(q0, q3, q2)
			} else {
				sm.addQuad(q0, q3, q2, q1)
			}
		}
	}
}

func (sm *mghbnSubmesh) addArcTube(cx, cy, cz, radius, tubeR, startAng, endAng float64, segs, tubeSegs int, planeXY bool) {
	if segs < 2 || tubeSegs < 3 || radius <= 0 || tubeR <= 0 {
		return
	}
	ring := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*t
		ca, sa := math.Cos(ang), math.Sin(ang)

		var pcx, pcy, pcz float64
		var rx, ry, rz float64
		var bx, by, bz float64
		if planeXY {
			pcx, pcy, pcz = cx+radius*ca, cy+radius*sa, cz
			rx, ry, rz = ca, sa, 0
			bx, by, bz = 0, 0, 1
		} else {
			// YZ plane
			pcx, pcy, pcz = cx, cy+radius*sa, cz+radius*ca
			rx, ry, rz = 0, sa, ca
			bx, by, bz = 1, 0, 0
		}

		ring[i] = make([]uint32, tubeSegs)
		for j := 0; j < tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := rx*cp + bx*sp
			ny := ry*cp + by*sp
			nz := rz*cp + bz*sp
			ring[i][j] = sm.addVertex(pcx+tubeR*nx, pcy+tubeR*ny, pcz+tubeR*nz, nx, ny, nz, t, v)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			jn := (j + 1) % tubeSegs
			sm.addQuad(ring[i][j], ring[i+1][j], ring[i+1][jn], ring[i][jn])
		}
	}
}

// addLeaf adds a gently cupped 3D botanical leaf blade with upper and lower faces.
func (sm *mghbnSubmesh) addLeaf(cx, cy, cz, length, width, yaw, pitch float64) {
	if length <= 0 || width <= 0 {
		return
	}
	hw := width * 0.5
	arch := length * 0.14
	pts := [4][3]float64{
		{0, 0, 0},                  // stem base
		{-hw, arch, length * 0.42}, // left mid
		{0, arch * 0.35, length},   // leaf tip
		{hw, arch, length * 0.42},  // right mid
	}
	uvs := [4][2]float64{{0.5, 0}, {0, 0.45}, {0.5, 1}, {1, 0.45}}

	var topIdx, botIdx [4]uint32
	tnx, tny, tnz := mghbnRotateEuler(0, 1, 0, pitch, yaw, 0)
	bnx, bny, bnz := mghbnRotateEuler(0, -1, 0, pitch, yaw, 0)
	for i := 0; i < 4; i++ {
		px, py, pz := mghbnRotateEuler(pts[i][0], pts[i][1], pts[i][2], pitch, yaw, 0)
		topIdx[i] = sm.addVertex(cx+px, cy+py, cz+pz, tnx, tny, tnz, uvs[i][0], uvs[i][1])
		botIdx[i] = sm.addVertex(cx+px, cy+py-0.0015, cz+pz, bnx, bny, bnz, uvs[i][0], uvs[i][1])
	}
	sm.addQuad(topIdx[0], topIdx[1], topIdx[2], topIdx[3])
	sm.addQuad(botIdx[0], botIdx[3], botIdx[2], botIdx[1])
}

// -----------------------------------------------------------------------------
// Material Buckets
// -----------------------------------------------------------------------------

type mghbnParts struct {
	wood       *mghbnSubmesh
	zinc       *mghbnSubmesh
	iron       *mghbnSubmesh
	terracotta *mghbnSubmesh
	ceramic    *mghbnSubmesh
	soil       *mghbnSubmesh
	foliage    *mghbnSubmesh
	steel      *mghbnSubmesh
	twine      *mghbnSubmesh
	glass      *mghbnSubmesh
	growlight  *mghbnSubmesh
}

func mghbnNewParts() *mghbnParts {
	return &mghbnParts{
		wood:       &mghbnSubmesh{},
		zinc:       &mghbnSubmesh{},
		iron:       &mghbnSubmesh{},
		terracotta: &mghbnSubmesh{},
		ceramic:    &mghbnSubmesh{},
		soil:       &mghbnSubmesh{},
		foliage:    &mghbnSubmesh{},
		steel:      &mghbnSubmesh{},
		twine:      &mghbnSubmesh{},
		glass:      &mghbnSubmesh{},
		growlight:  &mghbnSubmesh{},
	}
}

// -----------------------------------------------------------------------------
// Reusable Botanical Props (Pots, Seedlings, Watering Can, Trowel, Twine, Cloche, Grow Light)
// -----------------------------------------------------------------------------

func mghbnAddClayPot(mp *mghbnParts, cx, y0, cz, radius, height float64, glazed bool, withPlant bool, rng *mghbnRNG) {
	body := mp.terracotta
	if glazed {
		body = mp.ceramic
	}
	rBot := radius * 0.68
	rimH := height * 0.17
	bodyH := height - rimH

	// Main tapered pot wall + base
	body.addCylinder(cx, y0, cz, rBot, radius, bodyH, mghbnCylSegs, true, false)
	// Thickened upper collar rim
	body.addHollowRim(cx, y0+bodyH, cz, radius*1.08, radius*0.86, rimH, mghbnCylSegs)

	if !withPlant {
		// Inner floor visible for empty pot
		body.addCylinder(cx, y0+bodyH*0.2, cz, radius*0.72, radius*0.85, bodyH*0.75, mghbnCylSegs, true, false)
		return
	}

	// Dark potting soil mound inside pot
	soilY := y0 + height - rimH*0.55
	soilR := radius * 0.87
	mp.soil.addCylinder(cx, soilY-0.015, cz, soilR*0.95, soilR, 0.015, mghbnCylSegs, false, true)
	mp.soil.addCylinder(cx, soilY, cz, soilR*0.72, soilR*0.20, 0.014, 12, false, true)

	// Sprouting green seedling / foliage cluster
	stemCount := 2 + rng.intn(3)
	for s := 0; s < stemCount; s++ {
		ang := float64(s)/float64(stemCount)*2*math.Pi + rng.rangeFloat(-0.35, 0.35)
		offR := radius * rng.rangeFloat(0.05, 0.28)
		sx := cx + offR*math.Cos(ang)
		sz := cz + offR*math.Sin(ang)
		stemH := height * rng.rangeFloat(0.55, 1.15)
		stemR := math.Max(0.0035, radius*0.045)
		leanX := rng.rangeFloat(-0.18, 0.18)
		leanZ := rng.rangeFloat(-0.18, 0.18)

		mp.foliage.addRotatedCylinder(sx, soilY+stemH*0.5, sz, stemR, stemR*0.65, stemH, 8, leanX, 0, leanZ)

		leafCount := 3 + rng.intn(3)
		for l := 0; l < leafCount; l++ {
			frac := 0.45 + 0.55*float64(l)/float64(math.Max(1, float64(leafCount-1)))
			ly := soilY + stemH*frac
			yaw := float64(l)*2.39996 + rng.rangeFloat(-0.25, 0.25) // golden angle spiral
			pitch := rng.rangeFloat(-0.45, -0.15)
			leafLen := radius * rng.rangeFloat(0.65, 1.15)
			leafW := leafLen * rng.rangeFloat(0.42, 0.62)
			mp.foliage.addLeaf(sx, ly, sz, leafLen, leafW, yaw, pitch)
		}
	}
}

func mghbnAddStackedPots(mp *mghbnParts, cx, y0, cz, radius, height float64, count int) {
	if count < 1 {
		return
	}
	step := height * 0.34
	for i := 0; i < count; i++ {
		py := y0 + float64(i)*step
		rBot := radius * 0.68
		rimH := height * 0.17
		bodyH := height - rimH
		mp.terracotta.addCylinder(cx, py, cz, rBot, radius, bodyH, mghbnCylSegs, true, false)
		mp.terracotta.addHollowRim(cx, py+bodyH, cz, radius*1.08, radius*0.86, rimH, mghbnCylSegs)
	}
}

func mghbnAddWateringCan(mp *mghbnParts, cx, y0, cz, scale, yaw float64) {
	rBot := 0.085 * scale
	rTop := 0.072 * scale
	bodyH := 0.19 * scale

	// Galvanized cylindrical can body
	mp.zinc.addCylinder(cx, y0, cz, rBot, rTop, bodyH, mghbnCylSegs, true, true)
	// Top splash guard collar
	mp.zinc.addHollowRim(cx, y0+bodyH, cz, rTop*1.04, rTop*0.82, 0.018*scale, mghbnCylSegs)

	// Angled pouring spout along +X rotated by yaw
	spoutLen := 0.22 * scale
	spoutPitch := -0.82 // tilted upward
	dxSpout, dySpout, dzSpout := mghbnRotateEuler(0, spoutLen*0.5, 0, 0, yaw, spoutPitch)
	sx := cx + (rBot*0.75)*math.Cos(yaw) + dxSpout
	sy := y0 + bodyH*0.24 + dySpout
	sz := cz - (rBot*0.75)*math.Sin(yaw) + dzSpout
	mp.zinc.addRotatedCylinder(sx, sy, sz, 0.018*scale, 0.011*scale, spoutLen, 10, 0, yaw, spoutPitch)

	// Flared sprinkler rose head at spout tip
	tipDX, tipDY, tipDZ := mghbnRotateEuler(0, spoutLen+0.012*scale, 0, 0, yaw, spoutPitch)
	rx := cx + (rBot*0.75)*math.Cos(yaw) + tipDX
	ry := y0 + bodyH*0.24 + tipDY
	rz := cz - (rBot*0.75)*math.Sin(yaw) + tipDZ
	mp.zinc.addRotatedCylinder(rx, ry, rz, 0.011*scale, 0.032*scale, 0.026*scale, 12, 0, yaw, spoutPitch)

	// Top curved carry handle
	mp.zinc.addArcTube(cx, y0+bodyH*0.92, cz, rTop*0.98, 0.008*scale, 0.15, math.Pi-0.15, 12, 8, true)

	// Rear D-handle opposite spout
	hx := cx - (rBot+0.032*scale)*math.Cos(yaw)
	hz := cz + (rBot+0.032*scale)*math.Sin(yaw)
	mp.zinc.addRotatedBox(hx, y0+bodyH*0.50, hz, 0.014*scale, bodyH*0.68, 0.014*scale, 0, yaw, 0)
	mp.zinc.addRotatedBox(cx-(rBot+0.016*scale)*math.Cos(yaw), y0+bodyH*0.80, cz+(rBot+0.016*scale)*math.Sin(yaw), 0.04*scale, 0.014*scale, 0.014*scale, 0, yaw, 0)
	mp.zinc.addRotatedBox(cx-(rBot+0.016*scale)*math.Cos(yaw), y0+bodyH*0.20, cz+(rBot+0.016*scale)*math.Sin(yaw), 0.04*scale, 0.014*scale, 0.014*scale, 0, yaw, 0)
}

func mghbnAddTrowel(mp *mghbnParts, cx, y0, cz, yaw float64) {
	// Wooden grip handle lying flat on worktop
	hLen := 0.11
	hR := 0.013
	hx, _, hz := mghbnRotateEuler(-0.075, 0, 0, 0, yaw, 0)
	mp.wood.addRotatedCylinder(cx+hx, y0+hR, cz+hz, hR*0.85, hR, hLen, 10, 0, yaw, math.Pi*0.5)
	// Steel ferrule + neck
	nx, _, nz := mghbnRotateEuler(-0.005, 0, 0, 0, yaw, 0)
	mp.steel.addRotatedCylinder(cx+nx, y0+hR, cz+nz, 0.007, 0.007, 0.045, 8, 0, yaw, math.Pi*0.5)
	// Curved/tapered steel scoop blade
	bx, _, bz := mghbnRotateEuler(0.068, 0, 0, 0, yaw, 0)
	mp.steel.addRotatedBox(cx+bx, y0+0.006, cz+bz, 0.115, 0.004, 0.056, 0, yaw, 0)
	// Slight side walls for scoop feel
	sx1, _, sz1 := mghbnRotateEuler(0.062, 0, 0.028, 0, yaw, 0)
	sx2, _, sz2 := mghbnRotateEuler(0.062, 0, -0.028, 0, yaw, 0)
	mp.steel.addRotatedBox(cx+sx1, y0+0.012, cz+sz1, 0.095, 0.012, 0.004, 0.25, yaw, 0)
	mp.steel.addRotatedBox(cx+sx2, y0+0.012, cz+sz2, 0.095, 0.012, 0.004, -0.25, yaw, 0)
}

func mghbnAddTwineSpool(mp *mghbnParts, cx, y0, cz float64) {
	// Wooden spindle flanges
	mp.wood.addCylinder(cx, y0, cz, 0.036, 0.036, 0.010, 14, true, true)
	mp.wood.addCylinder(cx, y0+0.010, cz, 0.010, 0.010, 0.080, 10, false, false)
	mp.wood.addCylinder(cx, y0+0.090, cz, 0.036, 0.036, 0.010, 14, true, true)
	// Wound jute twine cylinder
	mp.twine.addCylinder(cx, y0+0.010, cz, 0.031, 0.031, 0.080, 16, true, true)
}

func mghbnAddGlassCloche(mp *mghbnParts, cx, y0, cz, radius, height float64) {
	profile := [][2]float64{
		{radius, 0},
		{radius, height * 0.52},
		{radius * 0.94, height * 0.68},
		{radius * 0.78, height * 0.82},
		{radius * 0.50, height * 0.91},
		{radius * 0.16, height * 0.95},
		{radius * 0.11, height * 0.98},
		{radius * 0.20, height * 1.04},
		{radius * 0.16, height * 1.09},
		{0.001, height * 1.12},
	}
	mp.glass.addLatheProfile(cx, y0, cz, profile, 18)
}

func mghbnAddGrowLightBar(mp *mghbnParts, width, depth, baseY, barY float64, ornate bool) {
	frameMat := mp.zinc
	if ornate {
		frameMat = mp.iron
	}
	postR := 0.014
	barW := width * 0.84
	postX := width*0.5 - 0.06
	postZ := -depth*0.5 + 0.05

	// Upright gantry posts from bench frame to overhead bar
	postH := barY - baseY
	if postH > 0.05 {
		frameMat.addCylinder(-postX, baseY, postZ, postR, postR, postH, 10, true, true)
		frameMat.addCylinder(postX, baseY, postZ, postR, postR, postH, 10, true, true)
		// Forward cantilever arms from rear posts to center above worktop
		armLen := depth * 0.48
		frameMat.addBox(-postX, barY, postZ+armLen*0.5, postR*1.8, postR*1.8, armLen)
		frameMat.addBox(postX, barY, postZ+armLen*0.5, postR*1.8, postR*1.8, armLen)
		// Crossbar connecting both arms
		frameMat.addBox(0, barY, postZ+armLen, postX*2+postR*2, postR*1.8, postR*1.8)
	}

	// Hanging suspension wires/rods
	hangZ := postZ + depth*0.48
	drop := 0.06
	lampY := barY - drop
	frameMat.addCylinder(-barW*0.36, lampY, hangZ, 0.004, 0.004, drop, 6, false, false)
	frameMat.addCylinder(barW*0.36, lampY, hangZ, 0.004, 0.004, drop, 6, false, false)

	// Reflector hood housing
	frameMat.addBox(0, lampY+0.014, hangZ, barW, 0.022, 0.095)
	// Angled reflector wings
	frameMat.addRotatedBox(0, lampY, hangZ+0.052, barW, 0.006, 0.036, 0.45, 0, 0)
	frameMat.addRotatedBox(0, lampY, hangZ-0.052, barW, 0.006, 0.036, -0.45, 0, 0)

	// Warm full-spectrum LED diffuser bar
	mp.growlight.addBox(0, lampY-0.002, hangZ, barW*0.92, 0.012, 0.056)
}

// -----------------------------------------------------------------------------
// Style 1: Potting — Classic Wooden Garden Potting Bench
// -----------------------------------------------------------------------------

func mghbnBuildPotting(mp *mghbnParts, opts mghbnOptions, rng *mghbnRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	legW := 0.055
	topThick := 0.032
	rackY := math.Min(0.22, H*0.28)
	backH := 0.56
	shelfY := H + 0.42
	shelfD := math.Min(0.22, D*0.32)

	xLeg := W*0.5 - legW*0.5 - 0.03
	zFront := D*0.5 - legW*0.5 - 0.03
	zBack := -D*0.5 + legW*0.5 + 0.03

	// Front legs (grounded at y=0 to tabletop underside)
	frontLegH := H - topThick
	mp.wood.addBox(-xLeg, frontLegH*0.5, zFront, legW, frontLegH, legW)
	mp.wood.addBox(xLeg, frontLegH*0.5, zFront, legW, frontLegH, legW)

	// Rear legs (grounded at y=0, extending up to support splashback & upper shelf)
	rearLegH := H + backH
	mp.wood.addBox(-xLeg, rearLegH*0.5, zBack, legW, rearLegH, legW)
	mp.wood.addBox(xLeg, rearLegH*0.5, zBack, legW, rearLegH, legW)

	// Under-tabletop apron rails
	apronH := 0.075
	apronY := H - topThick - apronH*0.5
	mp.wood.addBox(0, apronY, zFront, xLeg*2, apronH, 0.024)
	mp.wood.addBox(0, apronY, zBack, xLeg*2, apronH, 0.024)
	mp.wood.addBox(-xLeg, apronY, 0, 0.024, apronH, zFront-zBack)
	mp.wood.addBox(xLeg, apronY, 0, 0.024, apronH, zFront-zBack)

	// Lower slatted storage rack
	mp.wood.addBox(0, rackY-0.018, zFront, xLeg*2, 0.032, 0.026)
	mp.wood.addBox(0, rackY-0.018, zBack, xLeg*2, 0.032, 0.026)
	mp.wood.addBox(-xLeg, rackY-0.018, 0, 0.026, 0.032, zFront-zBack)
	mp.wood.addBox(xLeg, rackY-0.018, 0, 0.026, 0.032, zFront-zBack)

	slatCount := int(math.Max(4, math.Round(D/0.095)))
	slatSpanZ := (zFront - zBack) - 0.02
	slatD := (slatSpanZ / float64(slatCount)) * 0.78
	for i := 0; i < slatCount; i++ {
		frac := (float64(i) + 0.5) / float64(slatCount)
		sz := zBack + 0.01 + frac*slatSpanZ
		mp.wood.addBox(0, rackY+0.008, sz, W-0.12, 0.018, slatD)
	}

	// Tabletop with recessed galvanized zinc soil-mixing bin on left side
	binW := math.Min(0.46, W*0.32)
	binD := math.Min(0.38, D*0.58)
	binDepth := 0.13
	binCX := -W*0.5 + binW*0.5 + 0.14
	binCZ := 0.02

	// Left plank border, right slatted worktop, front/back strips around soil bin
	leftEdgeW := (binCX - binW*0.5) - (-W * 0.5)
	if leftEdgeW > 0.01 {
		mp.wood.addBox(-W*0.5+leftEdgeW*0.5, H-topThick*0.5, 0, leftEdgeW, topThick, D)
	}
	rightStart := binCX + binW*0.5
	rightW := W*0.5 - rightStart
	if rightW > 0.01 {
		topSlats := int(math.Max(4, math.Round(D/0.11)))
		for i := 0; i < topSlats; i++ {
			frac := (float64(i) + 0.5) / float64(topSlats)
			sz := -D*0.5 + frac*D
			mp.wood.addBox(rightStart+rightW*0.5, H-topThick*0.5, sz, rightW, topThick, (D/float64(topSlats))*0.92)
		}
	}
	frontBandD := D*0.5 - (binCZ + binD*0.5)
	if frontBandD > 0.01 {
		mp.wood.addBox(binCX, H-topThick*0.5, D*0.5-frontBandD*0.5, binW, topThick, frontBandD)
	}
	backBandD := (binCZ - binD*0.5) - (-D * 0.5)
	if backBandD > 0.01 {
		mp.wood.addBox(binCX, H-topThick*0.5, -D*0.5+backBandD*0.5, binW, topThick, backBandD)
	}

	// Galvanized zinc recessed soil basin + lip flange
	wallT := 0.010
	flangeW := 0.022
	mp.zinc.addBox(binCX, H+0.004, binCZ-binD*0.5, binW+flangeW*2, 0.008, flangeW)
	mp.zinc.addBox(binCX, H+0.004, binCZ+binD*0.5, binW+flangeW*2, 0.008, flangeW)
	mp.zinc.addBox(binCX-binW*0.5, H+0.004, binCZ, flangeW, 0.008, binD)
	mp.zinc.addBox(binCX+binW*0.5, H+0.004, binCZ, flangeW, 0.008, binD)

	mp.zinc.addBox(binCX, H-binDepth, binCZ, binW, wallT, binD)
	mp.zinc.addBox(binCX, H-binDepth*0.5, binCZ-binD*0.5+wallT*0.5, binW, binDepth, wallT)
	mp.zinc.addBox(binCX, H-binDepth*0.5, binCZ+binD*0.5-wallT*0.5, binW, binDepth, wallT)
	mp.zinc.addBox(binCX-binW*0.5+wallT*0.5, H-binDepth*0.5, binCZ, wallT, binDepth, binD)
	mp.zinc.addBox(binCX+binW*0.5-wallT*0.5, H-binDepth*0.5, binCZ, wallT, binDepth, binD)

	// Rich dark potting soil filling inside the zinc bin
	soilFillH := binDepth * 0.72
	mp.soil.addBox(binCX, H-binDepth+soilFillH*0.5+wallT*0.5, binCZ, binW-wallT*2.2, soilFillH, binD-wallT*2.2)
	// Organic mound in center of soil bin
	mp.soil.addCylinder(binCX+0.02, H-binDepth+soilFillH, binCZ-0.01, math.Min(binW, binD)*0.32, 0.02, 0.032, 12, false, true)

	// High slatted splashback behind tabletop
	backBoards := 5
	boardH := (backH - 0.04) / float64(backBoards)
	for i := 0; i < backBoards; i++ {
		by := H + 0.02 + (float64(i)+0.5)*boardH
		mp.wood.addBox(0, by, zBack-0.012, W-0.04, boardH*0.88, 0.018)
	}
	// Top crest rail
	mp.wood.addBox(0, H+backH+0.012, zBack, W, 0.026, 0.068)

	// Upper narrow potting shelf + side support brackets + retaining lip
	shelfZ := zBack + shelfD*0.5 + 0.01
	mp.wood.addBox(0, shelfY, shelfZ, W-0.06, 0.022, shelfD)
	mp.wood.addBox(0, shelfY+0.022, shelfZ+shelfD*0.5-0.008, W-0.06, 0.026, 0.014)
	// Corbel brackets under upper shelf
	mp.wood.addRotatedBox(-xLeg, shelfY-0.055, shelfZ-0.02, 0.026, 0.11, 0.026, 0.65, 0, 0)
	mp.wood.addRotatedBox(xLeg, shelfY-0.055, shelfZ-0.02, 0.026, 0.11, 0.026, 0.65, 0, 0)

	// Side wrought-iron tool hooks on right side apron
	for i := 0; i < 3; i++ {
		hz := -D*0.24 + float64(i)*D*0.24
		mp.iron.addBox(xLeg+legW*0.5+0.018, apronY, hz, 0.036, 0.010, 0.010)
		mp.iron.addBox(xLeg+legW*0.5+0.036, apronY+0.014, hz, 0.010, 0.032, 0.010)
	}

	// Props: watering can on lower rack, trowel near soil bin, twine spool on upper shelf
	mghbnAddWateringCan(mp, -W*0.28, rackY+0.017, 0.02, 1.0, 0.35+rng.rangeFloat(-0.2, 0.2))
	mghbnAddTrowel(mp, rightStart+math.Min(0.16, rightW*0.28), H, 0.12, -0.45+rng.rangeFloat(-0.2, 0.2))
	mghbnAddTwineSpool(mp, -W*0.38, shelfY+0.011, shelfZ)

	// Populate clay pots across worktop, upper shelf, and stacked pots on lower rack
	if opts.Pots > 0 {
		// Reserve up to 3 stacked empty pots on the lower rack when opts.Pots >= 4
		stackedCount := 0
		if opts.Pots >= 4 {
			stackedCount = 3
		}
		activePots := opts.Pots - stackedCount
		if stackedCount > 0 {
			mghbnAddStackedPots(mp, W*0.26, rackY+0.017, 0.0, 0.068, 0.115, stackedCount)
		}

		// Split active pots between right worktop and upper shelf
		shelfPots := activePots / 2
		tablePots := activePots - shelfPots

		if tablePots > 0 && rightW > 0.18 {
			cols := int(math.Ceil(math.Sqrt(float64(tablePots) * (rightW / math.Max(0.25, D*0.75)))))
			if cols < 1 {
				cols = 1
			}
			rows := int(math.Ceil(float64(tablePots) / float64(cols)))
			for i := 0; i < tablePots; i++ {
				r := i / cols
				c := i % cols
				fx := (float64(c) + 0.5) / float64(cols)
				fz := (float64(r) + 0.5) / float64(rows)
				px := rightStart + 0.08 + fx*math.Max(0.08, rightW-0.16) + rng.rangeFloat(-0.015, 0.015)
				pz := -D*0.26 + fz*(D*0.52) + rng.rangeFloat(-0.015, 0.015)
				rad := rng.rangeFloat(0.048, 0.068)
				ph := rad * rng.rangeFloat(1.65, 1.95)
				mghbnAddClayPot(mp, px, H, pz, rad, ph, false, true, rng)
			}
		}

		if shelfPots > 0 {
			usableW := W - 0.36
			startX := -W*0.5 + 0.26
			for i := 0; i < shelfPots; i++ {
				fx := (float64(i) + 0.5) / float64(shelfPots)
				px := startX + fx*usableW + rng.rangeFloat(-0.012, 0.012)
				pz := shelfZ + rng.rangeFloat(-0.012, 0.012)
				rad := rng.rangeFloat(0.040, 0.054)
				ph := rad * rng.rangeFloat(1.60, 1.85)
				mghbnAddClayPot(mp, px, shelfY+0.011, pz, rad, ph, false, true, rng)
			}
		}
	}

	if opts.Lit {
		mghbnAddGrowLightBar(mp, W, D, H+backH-0.05, H+backH+0.26, false)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Nursery — Multi-Tier Galvanized Steel Greenhouse Staging Bench
// -----------------------------------------------------------------------------

func mghbnBuildNursery(mp *mghbnParts, opts mghbnOptions, rng *mghbnRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	postR := 0.018
	footH := 0.016
	lowerY := math.Min(0.24, H*0.30)
	trayH := 0.044

	xPost := W*0.5 - 0.035
	zPost := D*0.5 - 0.035

	// 4 vertical galvanized steel tubular legs + dark iron leveling feet grounded at y=0
	corners := [4][2]float64{
		{-xPost, -zPost},
		{xPost, -zPost},
		{-xPost, zPost},
		{xPost, zPost},
	}
	for _, c := range corners {
		mp.iron.addCylinder(c[0], 0, c[1], postR*1.45, postR*1.35, footH, 12, true, true)
		mp.zinc.addCylinder(c[0], footH, c[1], postR, postR, H-footH+0.02, 12, true, true)
	}

	// Cross-braces on left and right sides for commercial rigidity
	diagLen := math.Hypot(H-lowerY-0.06, zPost*2)
	diagPitch := math.Atan2(zPost*2, H-lowerY-0.06)
	midY := (H + lowerY) * 0.5
	mp.zinc.addRotatedCylinder(-xPost, midY, 0, 0.008, 0.008, diagLen, 8, diagPitch, 0, 0)
	mp.zinc.addRotatedCylinder(xPost, midY, 0, 0.008, 0.008, diagLen, 8, -diagPitch, 0, 0)

	// Helper to build galvanized flanged drainage tray with welded mesh slats
	addStagingTray := func(ty float64) {
		rimT := 0.016
		// Perimeter tray rim
		mp.zinc.addBox(0, ty, -D*0.5+rimT*0.5, W, trayH, rimT)
		mp.zinc.addBox(0, ty, D*0.5-rimT*0.5, W, trayH, rimT)
		mp.zinc.addBox(-W*0.5+rimT*0.5, ty, 0, rimT, trayH, D)
		mp.zinc.addBox(W*0.5-rimT*0.5, ty, 0, rimT, trayH, D)

		// Longitudinal support bars
		for _, frac := range []float64{-0.30, 0.0, 0.30} {
			mp.zinc.addBox(0, ty-trayH*0.28, frac*D, W-rimT*2, 0.012, 0.014)
		}
		// Transverse welded wire / expanded mesh drainage slats
		meshCount := int(math.Max(10, math.Round(W/0.075)))
		innerW := W - rimT*2
		innerD := D - rimT*2
		for i := 0; i < meshCount; i++ {
			fx := (float64(i) + 0.5) / float64(meshCount)
			mx := -innerW*0.5 + fx*innerW
			mp.zinc.addBox(mx, ty-0.004, 0, 0.010, 0.008, innerD)
		}
		// Cross wire ribs
		ribCount := int(math.Max(4, math.Round(D/0.11)))
		for j := 0; j < ribCount; j++ {
			fz := (float64(j) + 0.5) / float64(ribCount)
			mz := -innerD*0.5 + fz*innerD
			mp.zinc.addBox(0, ty-0.008, mz, innerW, 0.006, 0.008)
		}
	}

	addStagingTray(lowerY)
	addStagingTray(H - trayH*0.5)

	mainSurfaceY := H - trayH*0.5
	lowerSurfaceY := lowerY

	// Nursery propagation seedling flat (black/iron tray with soil cells) on lower tier left
	flatW := math.Min(0.42, W*0.30)
	flatD := math.Min(0.30, D*0.55)
	flatX := -W*0.5 + flatW*0.5 + 0.08
	mp.iron.addBox(flatX, lowerSurfaceY+0.022, 0, flatW, 0.044, flatD)
	mp.soil.addBox(flatX, lowerSurfaceY+0.036, 0, flatW-0.024, 0.022, flatD-0.024)
	// Tiny nursery sprouts in propagation flat
	for r := 0; r < 2; r++ {
		for c := 0; c < 3; c++ {
			sx := flatX - flatW*0.30 + float64(c)*flatW*0.30
			sz := -flatD*0.22 + float64(r)*flatD*0.44
			mp.foliage.addCylinder(sx, lowerSurfaceY+0.046, sz, 0.003, 0.002, 0.035, 6, false, true)
			mp.foliage.addLeaf(sx, lowerSurfaceY+0.076, sz, 0.038, 0.022, rng.rangeFloat(0, 6.28), -0.3)
			mp.foliage.addLeaf(sx, lowerSurfaceY+0.076, sz, 0.036, 0.020, rng.rangeFloat(0, 6.28)+2.4, -0.25)
		}
	}

	// Watering can and hand trowel on lower tray right
	mghbnAddWateringCan(mp, W*0.5-0.18, lowerSurfaceY+0.002, 0.0, 0.92, 2.4+rng.rangeFloat(-0.2, 0.2))
	mghbnAddTrowel(mp, W*0.5-0.16, mainSurfaceY+0.002, D*0.32, 0.25)

	// Rows of nursery seedling pots on main staging tray (and overflow to lower tray center)
	if opts.Pots > 0 {
		mainCount := opts.Pots
		lowerCount := 0
		if opts.Pots > 12 {
			mainCount = 12
			lowerCount = opts.Pots - 12
		}

		if mainCount > 0 {
			cols := int(math.Ceil(math.Sqrt(float64(mainCount) * (W / D))))
			if cols < 1 {
				cols = 1
			}
			rows := int(math.Ceil(float64(mainCount) / float64(cols)))
			usableW := W - 0.22
			usableD := D - 0.18
			for i := 0; i < mainCount; i++ {
				r := i / cols
				c := i % cols
				fx := (float64(c) + 0.5) / float64(cols)
				fz := (float64(r) + 0.5) / float64(rows)
				px := -usableW*0.5 + fx*usableW + rng.rangeFloat(-0.01, 0.01)
				pz := -usableD*0.5 + fz*usableD + rng.rangeFloat(-0.01, 0.01)
				rad := rng.rangeFloat(0.044, 0.060)
				ph := rad * rng.rangeFloat(1.55, 1.85)
				mghbnAddClayPot(mp, px, mainSurfaceY+0.002, pz, rad, ph, false, true, rng)
			}
		}

		if lowerCount > 0 {
			centerW := math.Max(0.24, W-flatW-0.46)
			for i := 0; i < lowerCount; i++ {
				fx := (float64(i) + 0.5) / float64(lowerCount)
				px := -centerW*0.5 + fx*centerW + 0.04
				pz := rng.rangeFloat(-D*0.18, D*0.18)
				rad := rng.rangeFloat(0.042, 0.055)
				ph := rad * 1.65
				mghbnAddClayPot(mp, px, lowerSurfaceY+0.002, pz, rad, ph, false, true, rng)
			}
		}
	}

	if opts.Lit {
		mghbnAddGrowLightBar(mp, W, D, H, H+0.58, false)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Victorian — Ornate Cast-Iron & Cedar Conservatory Staging Stand
// -----------------------------------------------------------------------------

func mghbnBuildVictorian(mp *mghbnParts, opts mghbnOptions, rng *mghbnRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	tier1Y := math.Min(0.24, H*0.30)
	tier2Y := H * 0.68
	tier3Y := H

	xSide := W*0.5 - 0.07
	zFront := D*0.5 - 0.05
	zBack := -D*0.5 + 0.05

	// Ornate cast-iron side standards (left & right), grounded at y=0
	for _, sx := range []float64{-xSide, xSide} {
		// Flared cast-iron scroll feet
		mp.iron.addBox(sx, 0.014, zFront, 0.048, 0.028, 0.080)
		mp.iron.addBox(sx, 0.014, zBack, 0.048, 0.028, 0.080)
		mp.iron.addBox(sx, 0.014, 0, 0.032, 0.024, zFront-zBack)

		// Front and rear stepped vertical standards
		mp.iron.addCylinder(sx, 0.024, zFront, 0.016, 0.014, tier2Y-0.024, 10, true, true)
		mp.iron.addCylinder(sx, 0.024, zBack, 0.018, 0.015, tier3Y+0.24-0.024, 10, true, true)
		// Decorative finial ball atop rear standards
		mp.iron.addCylinder(sx, tier3Y+0.24, zBack, 0.024, 0.006, 0.038, 10, true, true)

		// Mid vertical support for stepped upper tier
		zMid := (zFront + zBack) * 0.5
		mp.iron.addCylinder(sx, tier1Y, zMid, 0.014, 0.013, tier3Y-tier1Y, 10, true, true)

		// Horizontal iron tier bearers
		mp.iron.addBox(sx, tier1Y-0.014, 0, 0.026, 0.024, zFront-zBack)
		mp.iron.addBox(sx, tier2Y-0.014, zFront*0.5, 0.024, 0.022, (zFront-zBack)*0.56)
		mp.iron.addBox(sx, tier3Y-0.014, zBack*0.5, 0.024, 0.022, (zFront-zBack)*0.52)

		// Ornate curved cast-iron scroll brackets (YZ plane)
		mp.iron.addArcTube(sx, tier2Y-0.11, zFront-0.09, 0.085, 0.008, 0.1, math.Pi*0.95, 12, 8, false)
		mp.iron.addArcTube(sx, tier3Y-0.11, zBack+0.09, 0.085, 0.008, 0.1, math.Pi*0.95, 12, 8, false)
	}

	// Ornate cast-iron rear gallery rail along top crest
	railTopY := tier3Y + 0.20
	mp.iron.addBox(0, railTopY, zBack, xSide*2, 0.016, 0.016)
	mp.iron.addBox(0, tier3Y+0.04, zBack, xSide*2, 0.014, 0.014)
	picketCount := int(math.Max(6, math.Round(W/0.14)))
	for i := 0; i < picketCount; i++ {
		fx := (float64(i) + 0.5) / float64(picketCount)
		px := -xSide + fx*(xSide*2)
		mp.iron.addCylinder(px, tier3Y+0.04, zBack, 0.006, 0.006, 0.16, 8, false, false)
	}

	// Helper to build slatted cedar display tier
	addCedarTier := func(ty, zCenter, tierD float64) {
		slats := int(math.Max(3, math.Round(tierD/0.075)))
		for i := 0; i < slats; i++ {
			fz := (float64(i) + 0.5) / float64(slats)
			sz := zCenter - tierD*0.5 + fz*tierD
			mp.wood.addBox(0, ty, sz, W-0.04, 0.020, (tierD/float64(slats))*0.82)
		}
	}

	tier1D := D * 0.90
	tier2D := D * 0.48
	tier3D := D * 0.44
	tier2Z := D*0.5 - tier2D*0.5 - 0.02
	tier3Z := -D*0.5 + tier3D*0.5 + 0.03

	addCedarTier(tier1Y, 0, tier1D)
	addCedarTier(tier2Y, tier2Z, tier2D)
	addCedarTier(tier3Y, tier3Z, tier3D)

	// Conservatory props on lower tier: vintage watering can & twine spool
	mghbnAddWateringCan(mp, -W*0.30, tier1Y+0.010, 0.04, 0.95, 0.4)
	mghbnAddTwineSpool(mp, W*0.32, tier1Y+0.010, 0.08)

	// Distribute glazed ceramic planters & terracotta pots across stepped tiers + glass cloche bell jars
	if opts.Pots > 0 {
		upperCount := (opts.Pots + 1) / 2
		midCount := opts.Pots - upperCount
		usableW := W - 0.24

		for i := 0; i < upperCount; i++ {
			fx := (float64(i) + 0.5) / float64(upperCount)
			px := -usableW*0.5 + fx*usableW + rng.rangeFloat(-0.012, 0.012)
			pz := tier3Z + rng.rangeFloat(-0.015, 0.015)
			rad := rng.rangeFloat(0.046, 0.062)
			ph := rad * rng.rangeFloat(1.65, 1.95)
			glazed := i%2 == 0
			mghbnAddClayPot(mp, px, tier3Y+0.010, pz, rad, ph, glazed, true, rng)

			// Place a clear glass cloche bell jar over select tender plants on upper tier
			if i == 0 || (upperCount >= 3 && i == upperCount-1) {
				mghbnAddGlassCloche(mp, px, tier3Y+0.010, pz, rad*1.45, ph*2.15)
			}
		}

		for i := 0; i < midCount; i++ {
			fx := (float64(i) + 0.5) / float64(midCount)
			px := -usableW*0.5 + fx*usableW + rng.rangeFloat(-0.012, 0.012)
			pz := tier2Z + rng.rangeFloat(-0.015, 0.015)
			rad := rng.rangeFloat(0.048, 0.066)
			ph := rad * rng.rangeFloat(1.60, 1.90)
			glazed := i%2 == 1
			mghbnAddClayPot(mp, px, tier2Y+0.010, pz, rad, ph, glazed, true, rng)
		}
	} else {
		// Even with 0 pots, include one conservatory glass cloche display on top tier
		mghbnAddGlassCloche(mp, 0, tier3Y+0.010, tier3Z, 0.095, 0.22)
	}

	if opts.Lit {
		mghbnAddGrowLightBar(mp, W, D, tier3Y+0.20, tier3Y+0.62, true)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mghbnBuildScene(opts mghbnOptions) (*scenemodel.Built, mghbnResult, error) {
	mp := mghbnNewParts()
	rng := mghbnNewRNG(opts.Seed)

	switch opts.Style {
	case "potting":
		mghbnBuildPotting(mp, opts, rng)
	case "nursery":
		mghbnBuildNursery(mp, opts, rng)
	case "victorian":
		mghbnBuildVictorian(mp, opts, rng)
	default:
		return nil, mghbnResult{}, fmt.Errorf("gen mesh greenhousebench: unsupported style %q", opts.Style)
	}

	woodMat := scenemodel.Material{
		Name:      "ghb_wood",
		BaseColor: math3d.Vec4{X: 0.52, Y: 0.34, Z: 0.20, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.0,
	}
	zincMat := scenemodel.Material{
		Name:      "ghb_zinc",
		BaseColor: math3d.Vec4{X: 0.68, Y: 0.71, Z: 0.74, W: 1.0},
		Roughness: 0.42,
		Metallic:  0.86,
	}
	ironMat := scenemodel.Material{
		Name:      "ghb_iron",
		BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0},
		Roughness: 0.62,
		Metallic:  0.82,
	}
	terracottaMat := scenemodel.Material{
		Name:      "ghb_terracotta",
		BaseColor: math3d.Vec4{X: 0.74, Y: 0.36, Z: 0.22, W: 1.0},
		Roughness: 0.76,
		Metallic:  0.0,
	}
	ceramicMat := scenemodel.Material{
		Name:               "ghb_ceramic",
		BaseColor:          math3d.Vec4{X: 0.26, Y: 0.48, Z: 0.44, W: 1.0},
		Roughness:          0.24,
		Metallic:           0.05,
		Clearcoat:          0.85,
		ClearcoatRoughness: 0.08,
	}
	soilMat := scenemodel.Material{
		Name:      "ghb_soil",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.09, Z: 0.06, W: 1.0},
		Roughness: 0.94,
		Metallic:  0.0,
	}
	foliageMat := scenemodel.Material{
		Name:        "ghb_foliage",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.22, Y: 0.56, Z: 0.20, W: 1.0},
		Roughness:   0.58,
		Metallic:    0.0,
	}
	steelMat := scenemodel.Material{
		Name:      "ghb_steel",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
		Roughness: 0.28,
		Metallic:  0.92,
	}
	twineMat := scenemodel.Material{
		Name:      "ghb_twine",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.62, Z: 0.44, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	glassMat := scenemodel.Material{
		Name:               "ghb_glass",
		BaseColor:          math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.92, W: 0.28},
		Roughness:          0.06,
		Metallic:           0.02,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.04,
		AlphaMode:          render3d.AlphaBlend,
	}
	growlightMat := scenemodel.Material{
		Name:      "ghb_growlight",
		BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.82, W: 1.0},
		Roughness: 0.15,
		Metallic:  0.0,
		Emissive:  math3d.Vec3{X: 2.4, Y: 2.0, Z: 1.45},
	}

	entries := []struct {
		sm  *mghbnSubmesh
		mat scenemodel.Material
	}{
		{mp.wood, woodMat},
		{mp.zinc, zincMat},
		{mp.iron, ironMat},
		{mp.terracotta, terracottaMat},
		{mp.ceramic, ceramicMat},
		{mp.soil, soilMat},
		{mp.foliage, foliageMat},
		{mp.steel, steelMat},
		{mp.twine, twineMat},
		{mp.glass, glassMat},
		{mp.growlight, growlightMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.sm.empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	objName := "greenhouse_bench_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mghbnResult{}, fmt.Errorf("gen mesh greenhousebench: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{objName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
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

	rep := mghbnResult{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Pots:      opts.Pots,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mghbnCleanVec3(bMin),
		BoundsMax: mghbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mghbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgreenhousebench-*.tmp")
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

func mghbnWriteGLB(outPath string, opts mghbnOptions) (mghbnResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mghbnResult{}, errors.New("gen mesh greenhousebench: output path is required")
	}
	built, rep, err := mghbnBuildScene(opts)
	if err != nil {
		return mghbnResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mghbnResult{}, fmt.Errorf("gen mesh greenhousebench: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mghbnResult{}, fmt.Errorf("gen mesh greenhousebench: mkdir: %w", err)
	}
	if err := mghbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mghbnResult{}, fmt.Errorf("gen mesh greenhousebench: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
