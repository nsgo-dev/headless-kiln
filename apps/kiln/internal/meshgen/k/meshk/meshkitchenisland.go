package meshk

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

var MeshkitchenislandCommand = &clikit.Command{
	Name:    "meshkitchenisland",
	Summary: "Generate procedural kitchen and commercial chef prep island GLBs (modern, farmhouse, chef)",
	Define:  mktsiDefine,
}

const (
	mktsiDefaultStyle  = "modern"
	mktsiDefaultWidth  = 2.20
	mktsiDefaultDepth  = 1.00
	mktsiDefaultHeight = 0.92
	mktsiDefaultSeed   = int64(1)

	mktsiMinWidth  = 1.20
	mktsiMaxWidth  = 4.50
	mktsiMinDepth  = 0.65
	mktsiMaxDepth  = 1.80
	mktsiMinHeight = 0.75
	mktsiMaxHeight = 1.20
	mktsiCylSegs   = 16
)

type mktsiOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Seed   int64
}

type mktsiResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mktsiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mktsiDefaultStyle, "kitchen island `style`: modern, farmhouse, or chef")
	fs.Float64Var(&width, "width", mktsiDefaultWidth, "island `width` in meters (1.2..4.5)")
	fs.Float64Var(&depth, "depth", mktsiDefaultDepth, "island `depth` in meters (0.65..1.8)")
	fs.Float64Var(&height, "height", mktsiDefaultHeight, "countertop `height` in meters (0.75..1.2)")
	fs.BoolVar(&props, "props", true, "include cutting board, knife block, fruit bowl, copper pots, and barstools")
	fs.Int64Var(&seed, "seed", mktsiDefaultSeed, "deterministic PRNG `seed` for prop placement and cookware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh kitchenisland takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kitchenisland needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mktsiValidStyle(styleNorm) {
			return clikit.Usagef("-style must be modern, farmhouse, or chef, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mktsiMinWidth || width > mktsiMaxWidth {
			return clikit.Usagef("-width must be in [%v, %v], got %v", mktsiMinWidth, mktsiMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mktsiMinDepth || depth > mktsiMaxDepth {
			return clikit.Usagef("-depth must be in [%v, %v], got %v", mktsiMinDepth, mktsiMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mktsiMinHeight || height > mktsiMaxHeight {
			return clikit.Usagef("-height must be in [%v, %v], got %v", mktsiMinHeight, mktsiMaxHeight, height)
		}

		opts := mktsiOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mktsiWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshkitchenisland"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Props,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mktsiValidStyle(style string) bool {
	switch style {
	case "modern", "farmhouse", "chef":
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type mktsiRNG struct {
	state uint64
}

func mktsiNewRNG(seed int64) *mktsiRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mktsiRNG{state: s}
}

func (r *mktsiRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mktsiRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *mktsiRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mktsiRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func mktsiCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mktsiCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mktsiCleanFloat(v[0]), mktsiCleanFloat(v[1]), mktsiCleanFloat(v[2])}
}

func mktsiRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func mktsiNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type mktsiSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mktsiSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *mktsiSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, mktsiNormalize3(nx, ny, nz))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mktsiSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *mktsiSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *mktsiSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (sm *mktsiSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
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
		nx, ny, nz := mktsiRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			vx, vy, vz := mktsiRotateEuler(f.vs[i][0], f.vs[i][1], f.vs[i][2], rx, ry, rz)
			idx[i] = sm.addVertex(cx+vx, cy+vy, cz+vz, nx, ny, nz, f.uv[i][0], f.uv[i][1])
		}
		sm.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (sm *mktsiSubmesh) addCylinder(cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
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

	if capBottom && rBottom > 0 {
		center := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+rBottom*c, y0, cz+rBottom*s, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}

	if capTop && rTop > 0 {
		center := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+rTop*c, y1, cz+rTop*s, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

func (sm *mktsiSubmesh) addTube(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux := ay*refZ - az*refY
	uy := az*refX - ax*refZ
	uz := ax*refY - ay*refX
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul

	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nr := length / slopeLen
	na := dr / slopeLen

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2 * math.Pi
		a1 := u1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0x, d0y, d0z := c0*ux+s0*vx, c0*uy+s0*vy, c0*uz+s0*vz
		d1x, d1y, d1z := c1*ux+s1*vx, c1*uy+s1*vy, c1*uz+s1*vz

		n0x, n0y, n0z := d0x*nr+ax*na, d0y*nr+ay*na, d0z*nr+az*na
		n1x, n1y, n1z := d1x*nr+ax*na, d1y*nr+ay*na, d1z*nr+az*na

		i0 := sm.addVertex(p0[0]+r0*d0x, p0[1]+r0*d0y, p0[2]+r0*d0z, n0x, n0y, n0z, u0, 0)
		i1 := sm.addVertex(p0[0]+r0*d1x, p0[1]+r0*d1y, p0[2]+r0*d1z, n1x, n1y, n1z, u1, 0)
		i2 := sm.addVertex(p1[0]+r1*d1x, p1[1]+r1*d1y, p1[2]+r1*d1z, n1x, n1y, n1z, u1, length)
		i3 := sm.addVertex(p1[0]+r1*d0x, p1[1]+r1*d0y, p1[2]+r1*d0z, n0x, n0y, n0z, u0, length)
		sm.addQuad(i0, i1, i2, i3)
	}

	if capEnds && r0 > 0 {
		center := sm.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dxr, dyr, dzr := c*ux+s*vx, c*uy+s*vy, c*uz+s*vz
			ring[i] = sm.addVertex(p0[0]+r0*dxr, p0[1]+r0*dyr, p0[2]+r0*dzr, -ax, -ay, -az, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if capEnds && r1 > 0 {
		center := sm.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dxr, dyr, dzr := c*ux+s*vx, c*uy+s*vy, c*uz+s*vz
			ring[i] = sm.addVertex(p1[0]+r1*dxr, p1[1]+r1*dyr, p1[2]+r1*dzr, ax, ay, az, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (sm *mktsiSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || stacks < 3 || slices < 4 {
		return
	}
	ringStart := make([]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ringStart[st] = uint32(len(sm.positions))
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2 * math.Pi
			stheta, ctheta := math.Sin(theta), math.Cos(theta)
			nx := sp * ctheta
			ny := cp
			nz := sp * stheta
			sm.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			a := ringStart[st] + uint32(sl)
			b := a + 1
			c := ringStart[st+1] + uint32(sl) + 1
			d := ringStart[st+1] + uint32(sl)
			if st > 0 {
				sm.addTri(a, b, c)
			}
			if st < stacks-1 {
				sm.addTri(a, c, d)
			}
		}
	}
}

// addLathe sweeps a 2D (radius, y) profile around the Y axis centered at (cx, cz).
func (sm *mktsiSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	n := len(profile)
	for p := 0; p < n-1; p++ {
		r0, y0 := profile[p][0], profile[p][1]
		r1, y1 := profile[p+1][0], profile[p+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-8 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float64(p) / float64(n-1)
		v1 := float64(p+1) / float64(n-1)

		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a0 := u0 * 2 * math.Pi
			a1 := u1 * 2 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			i0 := sm.addVertex(cx+r0*c0, y0, cz+r0*s0, nr*c0, ny, nr*s0, u0, v0)
			i1 := sm.addVertex(cx+r0*c1, y0, cz+r0*s1, nr*c1, ny, nr*s1, u1, v0)
			i2 := sm.addVertex(cx+r1*c1, y1, cz+r1*s1, nr*c1, ny, nr*s1, u1, v1)
			i3 := sm.addVertex(cx+r1*c0, y1, cz+r1*s0, nr*c0, ny, nr*s0, u0, v1)
			sm.addQuad(i0, i3, i2, i1)
		}
	}
}

// -----------------------------------------------------------------------------
// Material Pools
// -----------------------------------------------------------------------------

type mktsiMatPools struct {
	cabinet    *mktsiSubmesh
	counter    *mktsiSubmesh
	metalTrim  *mktsiSubmesh
	steelSink  *mktsiSubmesh
	woodProp   *mktsiSubmesh
	ceramic    *mktsiSubmesh
	copper     *mktsiSubmesh
	upholstery *mktsiSubmesh
	darkIron   *mktsiSubmesh
	fruitRed   *mktsiSubmesh
	fruitGold  *mktsiSubmesh
	fruitGreen *mktsiSubmesh
}

func mktsiNewMatPools() *mktsiMatPools {
	return &mktsiMatPools{
		cabinet:    &mktsiSubmesh{},
		counter:    &mktsiSubmesh{},
		metalTrim:  &mktsiSubmesh{},
		steelSink:  &mktsiSubmesh{},
		woodProp:   &mktsiSubmesh{},
		ceramic:    &mktsiSubmesh{},
		copper:     &mktsiSubmesh{},
		upholstery: &mktsiSubmesh{},
		darkIron:   &mktsiSubmesh{},
		fruitRed:   &mktsiSubmesh{},
		fruitGold:  &mktsiSubmesh{},
		fruitGreen: &mktsiSubmesh{},
	}
}

func (mp *mktsiMatPools) all() []*mktsiSubmesh {
	return []*mktsiSubmesh{
		mp.cabinet, mp.counter, mp.metalTrim, mp.steelSink,
		mp.woodProp, mp.ceramic, mp.copper, mp.upholstery,
		mp.darkIron, mp.fruitRed, mp.fruitGold, mp.fruitGreen,
	}
}

// -----------------------------------------------------------------------------
// Shared Architectural & Prop Builders
// -----------------------------------------------------------------------------

// mktsiAddSlabWithSink builds a rectangular countertop slab with a clean cutout
// for a recessed undermount sink, plus the inner basin walls, bottom, and drain.
func mktsiAddSlabWithSink(
	slabSM, sinkSM, drainSM *mktsiSubmesh,
	w, d, topY, thick float64,
	sinkCX, sinkCZ, sinkW, sinkD, sinkDepth float64,
) {
	cy := topY - thick*0.5
	xMin, xMax := -w*0.5, w*0.5
	zMin, zMax := -d*0.5, d*0.5

	sx0, sx1 := sinkCX-sinkW*0.5, sinkCX+sinkW*0.5
	sz0, sz1 := sinkCZ-sinkD*0.5, sinkCZ+sinkD*0.5

	// Left slab strip
	if leftW := sx0 - xMin; leftW > 1e-4 {
		slabSM.addBox(xMin+leftW*0.5, cy, 0, leftW, thick, d)
	}
	// Right slab strip
	if rightW := xMax - sx1; rightW > 1e-4 {
		slabSM.addBox(sx1+rightW*0.5, cy, 0, rightW, thick, d)
	}
	// Back strip (-Z) between sx0 and sx1
	if backD := sz0 - zMin; backD > 1e-4 {
		slabSM.addBox(sinkCX, cy, zMin+backD*0.5, sinkW, thick, backD)
	}
	// Front strip (+Z) between sx0 and sx1
	if frontD := zMax - sz1; frontD > 1e-4 {
		slabSM.addBox(sinkCX, cy, sz1+frontD*0.5, sinkW, thick, frontD)
	}

	// Recessed undermount sink basin walls & floor
	wallT := 0.012
	rimY := topY - 0.008
	floorY := topY - sinkDepth
	wallH := rimY - floorY

	// Basin bottom
	sinkSM.addBox(sinkCX, floorY+wallT*0.5, sinkCZ, sinkW+wallT*2, wallT, sinkD+wallT*2)
	// Basin 4 walls
	sinkSM.addBox(sx0-wallT*0.5, floorY+wallH*0.5, sinkCZ, wallT, wallH, sinkD+wallT*2)
	sinkSM.addBox(sx1+wallT*0.5, floorY+wallH*0.5, sinkCZ, wallT, wallH, sinkD+wallT*2)
	sinkSM.addBox(sinkCX, floorY+wallH*0.5, sz0-wallT*0.5, sinkW, wallH, wallT)
	sinkSM.addBox(sinkCX, floorY+wallH*0.5, sz1+wallT*0.5, sinkW, wallH, wallT)

	// Thin top lip flange tucked under slab
	sinkSM.addBox(sinkCX, rimY, sz0-0.012, sinkW+0.04, 0.006, 0.024)
	sinkSM.addBox(sinkCX, rimY, sz1+0.012, sinkW+0.04, 0.006, 0.024)

	// Drain collar & center strainer
	drainSM.addCylinder(sinkCX, floorY+wallT, sinkCZ, 0.042, 0.044, 0.006, 14, false, true)
	drainSM.addCylinder(sinkCX, floorY+wallT+0.006, sinkCZ, 0.026, 0.026, 0.004, 12, false, true)
}

// mktsiAddGooseneckFaucet builds a curved gooseneck kitchen faucet facing +Z.
func mktsiAddGooseneckFaucet(sm *mktsiSubmesh, fx, topY, fz, riseH, reachZ float64, dualHandles bool) {
	// Base escutcheon plate
	sm.addCylinder(fx, topY, fz, 0.026, 0.022, 0.016, 14, false, true)
	// Vertical riser tube
	sm.addCylinder(fx, topY+0.014, fz, 0.013, 0.012, riseH, 14, false, false)

	// Smooth 180-degree gooseneck arch in YZ plane curving toward +Z
	arcR := reachZ * 0.5
	arcCenterY := topY + 0.014 + riseH
	arcCenterZ := fz + arcR
	arcSegs := 14
	tubeR := 0.011
	prev := [3]float64{fx, arcCenterY, fz}
	for i := 1; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		ang := math.Pi - t*math.Pi // pi -> 0
		py := arcCenterY + arcR*math.Sin(ang)
		pz := arcCenterZ + arcR*math.Cos(ang)
		curr := [3]float64{fx, py, pz}
		sm.addTube(prev, curr, tubeR, tubeR, 10, i == arcSegs)
		prev = curr
	}
	// Downward spout tip & aerator collar
	tipZ := fz + reachZ
	sm.addCylinder(fx, arcCenterY-0.045, tipZ, 0.013, 0.011, 0.045, 12, true, false)

	if dualHandles {
		// Vintage dual side valves (farmhouse / chef)
		for _, sx := range []float64{-0.075, 0.075} {
			sm.addCylinder(fx+sx, topY, fz, 0.016, 0.014, 0.042, 12, false, true)
			sm.addBox(fx+sx, topY+0.046, fz, 0.056, 0.008, 0.010)
			sm.addBox(fx+sx, topY+0.046, fz, 0.010, 0.008, 0.056)
		}
		// Bridge bar connecting valves to riser
		sm.addTube([3]float64{fx - 0.075, topY + 0.028, fz}, [3]float64{fx + 0.075, topY + 0.028, fz}, 0.009, 0.009, 10, true)
	} else {
		// Modern single side lever handle
		sm.addTube([3]float64{fx + 0.012, topY + 0.055, fz}, [3]float64{fx + 0.042, topY + 0.055, fz}, 0.010, 0.012, 10, true)
		sm.addTube([3]float64{fx + 0.040, topY + 0.055, fz}, [3]float64{fx + 0.044, topY + 0.125, fz + 0.018}, 0.007, 0.005, 10, true)
	}
}

// mktsiAddShakerDoor adds a recessed shaker-style cabinet door panel on the +Z face.
func mktsiAddShakerDoor(cabSM, pullSM *mktsiSubmesh, cx, cy, zFace, dw, dh float64, pullOnLeft bool) {
	frameT := 0.018
	stileW := math.Min(0.055, dw*0.18)
	railH := math.Min(0.055, dh*0.14)

	// Recessed inner panel
	cabSM.addBox(cx, cy, zFace+0.004, dw-stileW*1.6, dh-railH*1.6, 0.008)
	// Left & right stiles
	cabSM.addBox(cx-(dw-stileW)*0.5, cy, zFace+frameT*0.5, stileW, dh, frameT)
	cabSM.addBox(cx+(dw-stileW)*0.5, cy, zFace+frameT*0.5, stileW, dh, frameT)
	// Top & bottom rails
	cabSM.addBox(cx, cy+(dh-railH)*0.5, zFace+frameT*0.5, dw-stileW*2, railH, frameT)
	cabSM.addBox(cx, cy-(dh-railH)*0.5, zFace+frameT*0.5, dw-stileW*2, railH, frameT)

	// Vertical bar pull
	px := cx + dw*0.5 - stileW*0.55
	if pullOnLeft {
		px = cx - dw*0.5 + stileW*0.55
	}
	py := cy + dh*0.28
	pullLen := math.Min(0.14, dh*0.26)
	pullSM.addCylinder(px, py-pullLen*0.5, zFace+frameT+0.022, 0.005, 0.005, pullLen, 10, true, true)
	pullSM.addTube([3]float64{px, py - pullLen*0.38, zFace + frameT}, [3]float64{px, py - pullLen*0.38, zFace + frameT + 0.022}, 0.004, 0.004, 8, true)
	pullSM.addTube([3]float64{px, py + pullLen*0.38, zFace + frameT}, [3]float64{px, py + pullLen*0.38, zFace + frameT + 0.022}, 0.004, 0.004, 8, true)
}

// mktsiAddShakerDrawer adds a top drawer front with a horizontal handle pull on the +Z face.
func mktsiAddShakerDrawer(cabSM, pullSM *mktsiSubmesh, cx, cy, zFace, dw, dh float64) {
	frameT := 0.018
	border := math.Min(0.032, dh*0.22)
	cabSM.addBox(cx, cy, zFace+0.004, dw-border*1.5, dh-border*1.5, 0.008)
	cabSM.addBox(cx-(dw-border)*0.5, cy, zFace+frameT*0.5, border, dh, frameT)
	cabSM.addBox(cx+(dw-border)*0.5, cy, zFace+frameT*0.5, border, dh, frameT)
	cabSM.addBox(cx, cy+(dh-border)*0.5, zFace+frameT*0.5, dw-border*2, border, frameT)
	cabSM.addBox(cx, cy-(dh-border)*0.5, zFace+frameT*0.5, dw-border*2, border, frameT)

	// Horizontal bar pull
	pullW := math.Min(0.16, dw*0.35)
	pullSM.addTube([3]float64{cx - pullW*0.5, cy, zFace + frameT + 0.022}, [3]float64{cx + pullW*0.5, cy, zFace + frameT + 0.022}, 0.005, 0.005, 10, true)
	pullSM.addTube([3]float64{cx - pullW*0.38, cy, zFace + frameT}, [3]float64{cx - pullW*0.38, cy, zFace + frameT + 0.022}, 0.004, 0.004, 8, true)
	pullSM.addTube([3]float64{cx + pullW*0.38, cy, zFace + frameT}, [3]float64{cx + pullW*0.38, cy, zFace + frameT + 0.022}, 0.004, 0.004, 8, true)
}

// mktsiAddCuttingBoardAndKnife builds a thick end-grain cutting board and a resting chef knife.
func mktsiAddCuttingBoardAndKnife(mp *mktsiMatPools, cx, topY, cz, yaw float64) {
	bw, bh, bd := 0.38, 0.026, 0.27
	mp.woodProp.addRotatedBox(cx, topY+bh*0.5, cz, bw, bh, bd, 0, yaw, 0)
	// Handle tab on one side
	hx, _, hz := mktsiRotateEuler(bw*0.5+0.032, 0, 0, 0, yaw, 0)
	mp.woodProp.addRotatedBox(cx+hx, topY+bh*0.42, cz+hz, 0.068, bh*0.75, 0.075, 0, yaw, 0)

	// Chef knife resting diagonally across board
	ky := topY + bh + 0.008
	kyaw := yaw + 0.42
	// Handle
	khx, _, khz := mktsiRotateEuler(-0.08, 0, 0.02, 0, kyaw, 0)
	mp.darkIron.addRotatedBox(cx+khx, ky, cz+khz, 0.115, 0.016, 0.022, 0, kyaw, 0)
	// Steel blade
	kbx, _, kbz := mktsiRotateEuler(0.065, 0, 0.02, 0, kyaw, 0)
	mp.steelSink.addRotatedBox(cx+kbx, ky-0.002, cz+kbz, 0.185, 0.004, 0.042, 0, kyaw, 0)
}

// mktsiAddKnifeBlock builds an angled wooden countertop knife block with protruding knife handles.
func mktsiAddKnifeBlock(mp *mktsiMatPools, cx, topY, cz, yaw float64) {
	// Tilted main wooden block
	tilt := -0.36
	mp.woodProp.addRotatedBox(cx, topY+0.105, cz, 0.11, 0.21, 0.17, tilt, yaw, 0)
	// Grounded flat wooden base foot
	mp.woodProp.addRotatedBox(cx, topY+0.012, cz+0.015, 0.114, 0.024, 0.19, 0, yaw, 0)

	// 4 knife handles emerging from the angled top slots
	for i := 0; i < 4; i++ {
		ox := -0.033 + float64(i)*0.022
		oz := -0.025 + float64(i%2)*0.036
		lx, ly, lz := mktsiRotateEuler(ox, 0.145, oz, tilt, yaw, 0)
		mp.darkIron.addRotatedBox(cx+lx, topY+0.105+ly, cz+lz, 0.014, 0.095, 0.022, tilt, yaw, 0)
		// Steel bolster collar
		bx, by, bz := mktsiRotateEuler(ox, 0.098, oz, tilt, yaw, 0)
		mp.steelSink.addRotatedBox(cx+bx, topY+0.105+by, cz+bz, 0.016, 0.012, 0.024, tilt, yaw, 0)
	}
}

// mktsiAddFruitBowl builds a glazed ceramic fruit bowl filled with deterministic apples and citrus.
func mktsiAddFruitBowl(mp *mktsiMatPools, cx, topY, cz float64, rng *mktsiRNG) {
	// Ceramic bowl via lathe profile (outer + rim + inner cavity)
	profile := [][2]float64{
		{0.000, topY},
		{0.075, topY},
		{0.088, topY + 0.012},
		{0.135, topY + 0.055},
		{0.155, topY + 0.105},
		{0.144, topY + 0.108},
		{0.122, topY + 0.060},
		{0.074, topY + 0.020},
		{0.000, topY + 0.018},
	}
	mp.ceramic.addLathe(cx, cz, profile, 18)

	// Populate 7 deterministic fruits nestled inside the bowl
	fruits := []struct {
		ox, oy, oz float64
		rx, ry, rz float64
		kind       int
	}{
		{0.00, 0.055, 0.00, 0.038, 0.036, 0.038, 0},
		{-0.062, 0.064, 0.025, 0.036, 0.035, 0.036, 1},
		{0.064, 0.064, 0.020, 0.037, 0.034, 0.037, 2},
		{-0.035, 0.066, -0.055, 0.035, 0.034, 0.035, 0},
		{0.042, 0.068, -0.050, 0.039, 0.032, 0.032, 1},
		{0.002, 0.098, 0.032, 0.035, 0.034, 0.035, 0},
		{-0.018, 0.104, -0.018, 0.034, 0.030, 0.030, 2},
	}
	for _, f := range fruits {
		jx := rng.rangeFloat(-0.008, 0.008)
		jz := rng.rangeFloat(-0.008, 0.008)
		var target *mktsiSubmesh
		switch (f.kind + rng.intn(3)) % 3 {
		case 0:
			target = mp.fruitRed
		case 1:
			target = mp.fruitGold
		default:
			target = mp.fruitGreen
		}
		target.addEllipsoid(cx+f.ox+jx, topY+f.oy, cz+f.oz+jz, f.rx, f.ry, f.rz, 8, 12)
	}
}

// mktsiAddCastIronSkillet builds a heavy seasoned cast-iron skillet resting on the counter.
func mktsiAddCastIronSkillet(mp *mktsiMatPools, cx, topY, cz, yaw float64) {
	rBot, rTop, panH := 0.115, 0.132, 0.046
	profile := [][2]float64{
		{0.000, topY},
		{rBot, topY},
		{rTop, topY + panH},
		{rTop - 0.009, topY + panH},
		{rBot - 0.009, topY + 0.009},
		{0.000, topY + 0.009},
	}
	mp.darkIron.addLathe(cx, cz, profile, 18)

	// Long handle angled slightly upward
	hx0, hz0 := math.Cos(yaw)*(rTop-0.006), math.Sin(yaw)*(rTop-0.006)
	hx1, hz1 := math.Cos(yaw)*(rTop+0.155), math.Sin(yaw)*(rTop+0.155)
	mp.darkIron.addTube([3]float64{cx + hx0, topY + panH - 0.006, cz + hz0}, [3]float64{cx + hx1, topY + panH + 0.016, cz + hz1}, 0.013, 0.010, 8, true)

	// Opposite helper tab handle
	tx, tz := -math.Cos(yaw)*(rTop+0.018), -math.Sin(yaw)*(rTop+0.018)
	mp.darkIron.addRotatedBox(cx+tx, topY+panH-0.006, cz+tz, 0.036, 0.012, 0.054, 0, -yaw, 0)
}

// mktsiAddCopperSaucepan builds a copper saucepan either standing (hanging=false) or hanging vertically (hanging=true).
func mktsiAddCopperSaucepan(mp *mktsiMatPools, cx, yRef, cz, radius, panH, yaw float64, hanging bool) {
	if !hanging {
		// Standing pot on shelf or counter (yRef = bottom Y)
		profile := [][2]float64{
			{0.000, yRef},
			{radius, yRef},
			{radius * 1.02, yRef + panH},
			{radius * 0.94, yRef + panH},
			{radius * 0.92, yRef + 0.008},
			{0.000, yRef + 0.008},
		}
		mp.copper.addLathe(cx, cz, profile, 16)
		// Domed copper lid with brass knob
		lidProfile := [][2]float64{
			{radius * 1.03, yRef + panH},
			{radius * 0.72, yRef + panH + 0.022},
			{0.000, yRef + panH + 0.028},
		}
		mp.copper.addLathe(cx, cz, lidProfile, 16)
		mp.metalTrim.addCylinder(cx, yRef+panH+0.026, cz, 0.008, 0.014, 0.018, 10, false, true)
		// Side loop handles
		for _, sign := range []float64{-1, 1} {
			lx := sign * (radius + 0.022)
			mp.metalTrim.addTube([3]float64{cx + sign*radius, yRef + panH*0.72, cz - 0.024}, [3]float64{cx + lx, yRef + panH*0.80, cz - 0.014}, 0.005, 0.005, 6, true)
			mp.metalTrim.addTube([3]float64{cx + lx, yRef + panH*0.80, cz - 0.014}, [3]float64{cx + lx, yRef + panH*0.80, cz + 0.014}, 0.005, 0.005, 6, true)
			mp.metalTrim.addTube([3]float64{cx + lx, yRef + panH*0.80, cz + 0.014}, [3]float64{cx + sign*radius, yRef + panH*0.72, cz + 0.024}, 0.005, 0.005, 6, true)
		}
		return
	}

	// Hanging saucepan from overhead rack hook at (cx, yRef, cz).
	// S-hook
	mp.metalTrim.addCylinder(cx, yRef-0.055, cz, 0.004, 0.004, 0.065, 8, true, true)
	// Handle descending downward to pan rim
	handleLen := 0.145
	panCenterY := yRef - 0.055 - handleLen - radius
	mp.metalTrim.addCylinder(cx, panCenterY+radius-0.01, cz, 0.008, 0.007, handleLen+0.015, 8, true, true)

	// Pan body oriented sideways (flat face along Z, rotated by yaw)
	// Approximate hanging cylinder pan using rotated tube along local Z axis
	nx, nz := math.Sin(yaw), math.Cos(yaw)
	p0 := [3]float64{cx - nx*panH*0.5, panCenterY, cz - nz*panH*0.5}
	p1 := [3]float64{cx + nx*panH*0.5, panCenterY, cz + nz*panH*0.5}
	mp.copper.addTube(p0, p1, radius, radius*1.03, 16, true)
	// Inner steel lining disc on the open side
	pIn0 := [3]float64{cx + nx*(panH*0.5-0.004), panCenterY, cz + nz*(panH*0.5-0.004)}
	pIn1 := [3]float64{cx + nx*(panH*0.5+0.003), panCenterY, cz + nz*(panH*0.5+0.003)}
	mp.steelSink.addTube(pIn0, pIn1, radius*0.92, radius*0.92, 14, true)
}

// mktsiAddModernBarstool builds a sleek upholstered breakfast barstool grounded at y = 0.
func mktsiAddModernBarstool(mp *mktsiMatPools, sx, sz, seatH float64) {
	legSpreadBot := 0.185
	legSpreadTop := 0.145
	footRingY := seatH * 0.34

	// 4 tapered slender dark-metal legs grounded at y = 0
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		pBot := [3]float64{sx + c[0]*legSpreadBot, 0.0, sz + c[1]*legSpreadBot}
		pTop := [3]float64{sx + c[0]*legSpreadTop, seatH - 0.035, sz + c[1]*legSpreadTop}
		mp.darkIron.addTube(pBot, pTop, 0.011, 0.014, 8, true)
	}

	// Brass footrest perimeter bars at footRingY
	t := footRingY / (seatH - 0.035)
	ringSpread := legSpreadBot + (legSpreadTop-legSpreadBot)*t
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		mp.metalTrim.addTube(
			[3]float64{sx + c0[0]*ringSpread, footRingY, sz + c0[1]*ringSpread},
			[3]float64{sx + c1[0]*ringSpread, footRingY, sz + c1[1]*ringSpread},
			0.007, 0.007, 8, true,
		)
	}

	// Upholstered seat cushion & curved low backrest (facing +Z toward island)
	mp.upholstery.addBox(sx, seatH, sz, 0.38, 0.075, 0.36)
	mp.upholstery.addRotatedBox(sx, seatH+0.125, sz-0.165, 0.37, 0.18, 0.055, -0.14, 0, 0)
	// Rear support brackets for backrest
	for _, ox := range []float64{-0.11, 0.11} {
		mp.darkIron.addTube(
			[3]float64{sx + ox, seatH - 0.02, sz - 0.14},
			[3]float64{sx + ox, seatH + 0.11, sz - 0.185},
			0.009, 0.008, 8, true,
		)
	}
}

// mktsiAddRusticStool builds a farmhouse wooden saddle-seat stool grounded at y = 0.
func mktsiAddRusticStool(mp *mktsiMatPools, sx, sz, seatH float64) {
	legBot := 0.19
	legTop := 0.135
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		pBot := [3]float64{sx + c[0]*legBot, 0.0, sz + c[1]*legBot}
		pTop := [3]float64{sx + c[0]*legTop, seatH - 0.028, sz + c[1]*legTop}
		mp.cabinet.addTube(pBot, pTop, 0.017, 0.021, 10, true)
	}

	// Cross stretchers
	for _, ry := range []float64{seatH * 0.28, seatH * 0.36} {
		t := ry / (seatH - 0.028)
		sp := legBot + (legTop-legBot)*t
		if ry < seatH*0.32 {
			mp.cabinet.addTube([3]float64{sx - sp, ry, sz - sp}, [3]float64{sx - sp, ry, sz + sp}, 0.011, 0.011, 8, true)
			mp.cabinet.addTube([3]float64{sx + sp, ry, sz - sp}, [3]float64{sx + sp, ry, sz + sp}, 0.011, 0.011, 8, true)
		} else {
			mp.cabinet.addTube([3]float64{sx - sp, ry, sz - sp}, [3]float64{sx + sp, ry, sz - sp}, 0.011, 0.011, 8, true)
			mp.cabinet.addTube([3]float64{sx - sp, ry, sz + sp}, [3]float64{sx + sp, ry, sz + sp}, 0.011, 0.011, 8, true)
		}
	}

	// Thick oak seat slab with sculpted side wings
	mp.woodProp.addBox(sx, seatH, sz, 0.40, 0.046, 0.30)
	mp.woodProp.addRotatedBox(sx-0.16, seatH+0.010, sz, 0.10, 0.038, 0.295, 0, 0, -0.18)
	mp.woodProp.addRotatedBox(sx+0.16, seatH+0.010, sz, 0.10, 0.038, 0.295, 0, 0, 0.18)
}

// -----------------------------------------------------------------------------
// Style 1: Modern Marble Waterfall Kitchen Island
// -----------------------------------------------------------------------------

func mktsiBuildModern(mp *mktsiMatPools, opts mktsiOptions, rng *mktsiRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	slabT := 0.055
	toeH := 0.10
	overhangZ := math.Min(0.32, d*0.30)
	cabW := w - slabT*2.0
	cabD := d - overhangZ
	cabCZ := overhangZ * 0.5 // shift cabinetry toward +Z so -Z has breakfast knee overhang
	cabH := h - slabT - toeH

	// Recessed toe-kick plinth grounded at y = 0
	mp.cabinet.addBox(0, toeH*0.5, cabCZ-0.02, cabW-0.02, toeH, cabD-0.07)

	// Main matte-navy cabinetry carcass
	mp.cabinet.addBox(0, toeH+cabH*0.5, cabCZ, cabW, cabH, cabD)

	// Front (+Z) shaker cabinetry doors & top drawers
	bays := 3
	if w >= 2.8 {
		bays = 4
	}
	zFront := cabCZ + cabD*0.5
	bayGap := 0.010
	bayW := (cabW - float64(bays+1)*bayGap) / float64(bays)
	drawerH := math.Min(0.16, cabH*0.23)
	doorH := cabH - drawerH - 0.022
	doorCY := toeH + 0.008 + doorH*0.5
	drawerCY := toeH + cabH - 0.008 - drawerH*0.5

	for i := 0; i < bays; i++ {
		bx := -cabW*0.5 + bayGap + bayW*0.5 + float64(i)*(bayW+bayGap)
		mktsiAddShakerDoor(mp.cabinet, mp.metalTrim, bx, doorCY, zFront, bayW, doorH, i%2 == 1)
		mktsiAddShakerDrawer(mp.cabinet, mp.metalTrim, bx, drawerCY, zFront, bayW, drawerH)
	}

	// Waterfall marble end panels descending to y = 0 on -X and +X
	mp.counter.addBox(-w*0.5+slabT*0.5, (h-slabT)*0.5, 0, slabT, h-slabT, d)
	mp.counter.addBox(w*0.5-slabT*0.5, (h-slabT)*0.5, 0, slabT, h-slabT, d)

	// Marble countertop slab with recessed undermount sink on left-center
	sinkW := math.Min(0.62, w*0.30)
	sinkD := math.Min(0.42, cabD*0.62)
	sinkCX := -w * 0.20
	sinkCZ := cabCZ + 0.02
	mktsiAddSlabWithSink(mp.counter, mp.steelSink, mp.metalTrim, w, d, h, slabT, sinkCX, sinkCZ, sinkW, sinkD, 0.21)

	// Brass gooseneck faucet behind sink
	mktsiAddGooseneckFaucet(mp.metalTrim, sinkCX, h, sinkCZ-sinkD*0.5-0.055, 0.24, 0.18, false)

	if opts.Props {
		// Ceramic fruit bowl on right-center
		mktsiAddFruitBowl(mp, w*0.18+rng.rangeFloat(-0.04, 0.04), h, cabCZ-0.04+rng.rangeFloat(-0.03, 0.03), rng)
		// Cutting board & knife near center-right front
		mktsiAddCuttingBoardAndKnife(mp, w*0.02+rng.rangeFloat(-0.03, 0.03), h, cabCZ+0.12, rng.rangeFloat(-0.08, 0.08))
		// Knife block on far right
		mktsiAddKnifeBlock(mp, w*0.34, h, cabCZ-0.08, rng.rangeFloat(-0.25, -0.08))

		// 2 upholstered breakfast barstools tucked under the -Z overhang
		stoolSeatH := h - 0.26
		stoolZ := -d*0.5 - 0.14
		stoolCount := 2
		if w >= 3.0 {
			stoolCount = 3
		}
		span := w * 0.56
		for i := 0; i < stoolCount; i++ {
			t := 0.5
			if stoolCount > 1 {
				t = float64(i) / float64(stoolCount-1)
			}
			sx := -span*0.5 + t*span + rng.rangeFloat(-0.03, 0.03)
			mktsiAddModernBarstool(mp, sx, stoolZ+rng.rangeFloat(-0.02, 0.02), stoolSeatH)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Farmhouse Butcher-Block Prep Island
// -----------------------------------------------------------------------------

func mktsiBuildFarmhouse(mp *mktsiMatPools, opts mktsiOptions, rng *mktsiRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	slabT := 0.068
	overhangX := 0.06
	overhangZ := math.Min(0.26, d*0.25)

	frameW := w - overhangX*2
	frameD := d - overhangZ - 0.04
	frameCZ := overhangZ * 0.45
	postS := 0.085
	postH := h - slabT

	// 4 sturdy chamfered corner legs grounded at y = 0
	px0, px1 := -frameW*0.5+postS*0.5, frameW*0.5-postS*0.5
	pz0, pz1 := frameCZ-frameD*0.5+postS*0.5, frameCZ+frameD*0.5-postS*0.5
	for _, px := range []float64{px0, px1} {
		for _, pz := range []float64{pz0, pz1} {
			mp.cabinet.addBox(px, postH*0.5, pz, postS, postH, postS)
			// Base plinth collar
			mp.cabinet.addBox(px, 0.04, pz, postS+0.014, 0.08, postS+0.014)
		}
	}

	// Upper apron box (cream painted cabinet housing drawers & sink cradle)
	apronH := math.Min(0.28, postH*0.34)
	apronY := postH - apronH*0.5
	mp.cabinet.addBox(0, apronY, frameCZ, frameW-postS*0.4, apronH, frameD-postS*0.4)

	// Side beadboard end panels on -X and +X (upper half) + wooden towel bar on +X end
	mp.cabinet.addBox(-frameW*0.5+0.022, apronY, frameCZ, 0.024, apronH, frameD-postS*1.6)
	mp.cabinet.addBox(frameW*0.5-0.022, apronY, frameCZ, 0.024, apronH, frameD-postS*1.6)

	// Towel bar on right (+X) end
	tbX := frameW*0.5 + 0.042
	tbY := postH - 0.14
	tbSpan := frameD * 0.55
	mp.darkIron.addTube([3]float64{tbX, tbY, frameCZ - tbSpan*0.5}, [3]float64{tbX, tbY, frameCZ + tbSpan*0.5}, 0.008, 0.008, 10, true)
	mp.darkIron.addTube([3]float64{frameW * 0.5, tbY, frameCZ - tbSpan*0.42}, [3]float64{tbX, tbY, frameCZ - tbSpan*0.42}, 0.007, 0.007, 8, true)
	mp.darkIron.addTube([3]float64{frameW * 0.5, tbY, frameCZ + tbSpan*0.42}, [3]float64{tbX, tbY, frameCZ + tbSpan*0.42}, 0.007, 0.007, 8, true)

	// Front (+Z) upper drawers with dark wrought-iron pulls
	bays := 3
	if w >= 2.8 {
		bays = 4
	}
	innerW := frameW - postS*2.0
	zFront := frameCZ + frameD*0.5 - 0.015
	gap := 0.012
	bayW := (innerW - float64(bays+1)*gap) / float64(bays)
	for i := 0; i < bays; i++ {
		bx := -innerW*0.5 + gap + bayW*0.5 + float64(i)*(bayW+gap)
		mktsiAddShakerDrawer(mp.cabinet, mp.darkIron, bx, apronY, zFront, bayW, apronH-0.035)
	}

	// Lower slatted oak pot shelf at y = 0.19
	shelfY := 0.19
	// Perimeter support rails
	mp.cabinet.addBox(0, shelfY-0.018, pz0, frameW-postS, 0.036, 0.034)
	mp.cabinet.addBox(0, shelfY-0.018, pz1, frameW-postS, 0.036, 0.034)
	mp.cabinet.addBox(px0, shelfY-0.018, frameCZ, 0.034, 0.036, frameD-postS)
	mp.cabinet.addBox(px1, shelfY-0.018, frameCZ, 0.034, 0.036, frameD-postS)

	// Slatted shelf planks running along X
	slatCount := 6
	slatSpace := (frameD - postS*1.4) / float64(slatCount)
	slatW := slatSpace * 0.72
	for s := 0; s < slatCount; s++ {
		sz := frameCZ - (frameD-postS*1.4)*0.5 + (float64(s)+0.5)*slatSpace
		mp.counter.addBox(0, shelfY+0.010, sz, frameW-postS*1.2, 0.020, slatW)
	}

	// Thick warm oak butcher-block countertop with recessed farmhouse sink
	sinkW := math.Min(0.58, w*0.28)
	sinkD := math.Min(0.40, frameD*0.58)
	sinkCX := -w * 0.22
	sinkCZ := frameCZ + 0.02
	mktsiAddSlabWithSink(mp.counter, mp.ceramic, mp.darkIron, w, d, h, slabT, sinkCX, sinkCZ, sinkW, sinkD, 0.20)

	// Vintage dual-handle wrought-iron bridge faucet
	mktsiAddGooseneckFaucet(mp.darkIron, sinkCX, h, sinkCZ-sinkD*0.5-0.055, 0.22, 0.17, true)

	if opts.Props {
		// Heavy cast-iron skillet on right-front counter
		mktsiAddCastIronSkillet(mp, w*0.24+rng.rangeFloat(-0.03, 0.03), h, frameCZ+0.06, rng.rangeFloat(0.25, 0.65))
		// Wooden cutting board & chef knife in center
		mktsiAddCuttingBoardAndKnife(mp, w*0.02+rng.rangeFloat(-0.02, 0.02), h, frameCZ+0.08, rng.rangeFloat(-0.08, 0.08))
		// Knife block toward back-right
		mktsiAddKnifeBlock(mp, w*0.33, h, frameCZ-0.14, rng.rangeFloat(-0.30, -0.05))
		// Ceramic fruit bowl on back-center
		mktsiAddFruitBowl(mp, w*0.08, h, frameCZ-0.16, rng)

		// Copper saucepan & ceramic crock resting on lower slatted shelf
		shelfTopY := shelfY + 0.020
		mktsiAddCopperSaucepan(mp, -w*0.18, shelfTopY, frameCZ, 0.125, 0.13, 0, false)
		mktsiAddCopperSaucepan(mp, w*0.16, shelfTopY, frameCZ+0.03, 0.105, 0.10, 0, false)
		// Ceramic crock
		mp.ceramic.addCylinder(0.0, shelfTopY, frameCZ-0.02, 0.075, 0.082, 0.17, 14, true, true)

		// 2 rustic wooden farmhouse stools along the -Z overhang
		stoolSeatH := h - 0.26
		stoolZ := -d*0.5 - 0.13
		stoolCount := 2
		if w >= 3.0 {
			stoolCount = 3
		}
		span := w * 0.56
		for i := 0; i < stoolCount; i++ {
			t := 0.5
			if stoolCount > 1 {
				t = float64(i) / float64(stoolCount-1)
			}
			sx := -span*0.5 + t*span + rng.rangeFloat(-0.03, 0.03)
			mktsiAddRusticStool(mp, sx, stoolZ+rng.rangeFloat(-0.02, 0.02), stoolSeatH)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Commercial Stainless-Steel Chef Prep Island + Overhead Pot Rack
// -----------------------------------------------------------------------------

func mktsiAddGastronormPan(sm *mktsiSubmesh, cx, y0, cz, pw, pd, ph float64) {
	// Outer rolled rim flange
	sm.addBox(cx, y0+ph-0.004, cz, pw+0.020, 0.008, pd+0.020)
	// Tapered pan walls & floor
	wt := 0.006
	sm.addBox(cx, y0+wt*0.5, cz, pw, wt, pd)
	sm.addBox(cx-pw*0.5+wt*0.5, y0+ph*0.5, cz, wt, ph, pd)
	sm.addBox(cx+pw*0.5-wt*0.5, y0+ph*0.5, cz, wt, ph, pd)
	sm.addBox(cx, y0+ph*0.5, cz-pd*0.5+wt*0.5, pw-wt*2, ph, wt)
	sm.addBox(cx, y0+ph*0.5, cz+pd*0.5-wt*0.5, pw-wt*2, ph, wt)
}

func mktsiBuildChef(mp *mktsiMatPools, opts mktsiOptions, rng *mktsiRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	topT := 0.050
	legInsetX := 0.08
	legInsetZ := 0.08
	legR := 0.026
	underShelfY := 0.22

	lx0, lx1 := -w*0.5+legInsetX, w*0.5-legInsetX
	lz0, lz1 := -d*0.5+legInsetZ, d*0.5-legInsetZ

	// 4 heavy tubular stainless legs with flanged leveling feet grounded at y = 0
	for _, lx := range []float64{lx0, lx1} {
		for _, lz := range []float64{lz0, lz1} {
			// Adjustable bullet/flange foot at y = 0
			mp.darkIron.addCylinder(lx, 0.0, lz, 0.036, 0.030, 0.018, 12, true, true)
			mp.metalTrim.addCylinder(lx, 0.018, lz, legR, legR, h-topT-0.018, mktsiCylSegs, false, false)
			// Undershelf corner gusset collar
			mp.metalTrim.addCylinder(lx, underShelfY-0.022, lz, legR+0.010, legR+0.010, 0.048, 12, true, true)
		}
	}

	// Heavy stainless-steel undershelf with downturned sanitary flanges
	shelfW := w - legInsetX*1.4
	shelfD := d - legInsetZ*1.4
	mp.cabinet.addBox(0, underShelfY, 0, shelfW, 0.032, shelfD)

	// Under-counter stainless slide-out utility drawer on right half
	drawerW := math.Min(0.55, w*0.28)
	drawerH := 0.13
	mp.cabinet.addBox(w*0.22, h-topT-drawerH*0.5, 0.04, drawerW, drawerH, d*0.62)
	// Stainless tubular drawer pull on +Z
	dzFront := 0.04 + d*0.31
	mp.metalTrim.addTube(
		[3]float64{w*0.22 - drawerW*0.28, h - topT - drawerH*0.5, dzFront + 0.025},
		[3]float64{w*0.22 + drawerW*0.28, h - topT - drawerH*0.5, dzFront + 0.025},
		0.006, 0.006, 8, true,
	)

	// Brushed stainless-steel commercial prep worktop with recessed prep sink on left
	sinkW := math.Min(0.50, w*0.24)
	sinkD := math.Min(0.38, d*0.44)
	sinkCX := -w * 0.27
	sinkCZ := 0.04
	mktsiAddSlabWithSink(mp.counter, mp.steelSink, mp.metalTrim, w, d, h, topT, sinkCX, sinkCZ, sinkW, sinkD, 0.22)

	// Commercial tall pre-rinse gooseneck faucet with wrist-blade handles
	mktsiAddGooseneckFaucet(mp.metalTrim, sinkCX, h, sinkCZ-sinkD*0.5-0.05, 0.30, 0.19, true)

	// Double-post steel overhead pot rack rising from left & right ends of table
	rackRise := 0.86
	rackY := h + rackRise
	postX0, postX1 := -w*0.43, w*0.43
	for _, px := range []float64{postX0, postX1} {
		// Mounting flange bolted to worktop
		mp.metalTrim.addCylinder(px, h, 0, 0.045, 0.036, 0.018, 12, false, true)
		// Vertical riser column
		mp.metalTrim.addCylinder(px, h+0.016, 0, 0.022, 0.022, rackRise, 14, false, true)
		// Diagonal top Y-brace arms supporting front/back rack rails
		mp.metalTrim.addTube([3]float64{px, rackY - 0.16, 0}, [3]float64{px, rackY, -0.18}, 0.013, 0.013, 10, true)
		mp.metalTrim.addTube([3]float64{px, rackY - 0.16, 0}, [3]float64{px, rackY, 0.18}, 0.013, 0.013, 10, true)
	}

	// Overhead pot rack perimeter bar frame & cross-rails
	rackW := postX1 - postX0 + 0.16
	rackD := 0.36
	barH := 0.042
	barT := 0.010
	// Front & back flat steel bands
	mp.metalTrim.addBox(0, rackY, -rackD*0.5, rackW, barH, barT)
	mp.metalTrim.addBox(0, rackY, rackD*0.5, rackW, barH, barT)
	// Left & right end bands
	mp.metalTrim.addBox(-rackW*0.5, rackY, 0, barT, barH, rackD)
	mp.metalTrim.addBox(rackW*0.5, rackY, 0, barT, barH, rackD)
	// Center longitudinal hanging rail + cross-bars
	mp.metalTrim.addTube([3]float64{-rackW * 0.5, rackY, 0}, [3]float64{rackW * 0.5, rackY, 0}, 0.008, 0.008, 10, true)
	crossBars := 5
	for i := 0; i < crossBars; i++ {
		cx := -rackW*0.42 + float64(i)/(float64(crossBars-1))*rackW*0.84
		mp.metalTrim.addTube([3]float64{cx, rackY, -rackD * 0.5}, [3]float64{cx, rackY, rackD * 0.5}, 0.007, 0.007, 8, true)
	}

	if opts.Props {
		// Thick commercial cutting board & chef knife in center-front
		mktsiAddCuttingBoardAndKnife(mp, 0.02+rng.rangeFloat(-0.03, 0.03), h, 0.12, rng.rangeFloat(-0.05, 0.05))
		// Knife block on right-back
		mktsiAddKnifeBlock(mp, w*0.34, h, -0.18, rng.rangeFloat(-0.20, -0.05))

		// Stacked stainless-steel gastronorm pans on right side of worktop
		gnX := w * 0.24
		gnZ := 0.08
		mktsiAddGastronormPan(mp.steelSink, gnX, h, gnZ, 0.26, 0.16, 0.065)
		mktsiAddGastronormPan(mp.steelSink, gnX, h+0.025, gnZ, 0.26, 0.16, 0.065)
		mktsiAddGastronormPan(mp.steelSink, gnX-0.02, h, gnZ-0.22, 0.17, 0.15, 0.055)

		// Bain-marie utensil cylinder with wooden spoon
		utX, utZ := -w*0.03, -0.22
		mp.steelSink.addCylinder(utX, h, utZ, 0.055, 0.058, 0.155, 14, true, true)
		mp.woodProp.addTube([3]float64{utX - 0.015, h + 0.04, utZ}, [3]float64{utX - 0.045, h + 0.26, utZ - 0.01}, 0.007, 0.006, 8, true)
		mp.woodProp.addEllipsoid(utX-0.047, h+0.275, utZ-0.012, 0.022, 0.032, 0.009, 6, 10)

		// Hanging copper saucepans & sauté pans suspended from overhead pot rack
		panCount := 4
		if w >= 2.8 {
			panCount = 5
		}
		panSpan := rackW * 0.68
		for i := 0; i < panCount; i++ {
			t := float64(i) / float64(panCount-1)
			px := -panSpan*0.5 + t*panSpan + rng.rangeFloat(-0.02, 0.02)
			pz := 0.0
			if i%2 == 0 {
				pz = -rackD * 0.32
			} else {
				pz = rackD * 0.32
			}
			rad := 0.095 + float64(i%3)*0.018
			panH := 0.052 + float64((i+1)%2)*0.022
			yaw := rng.rangeFloat(-0.35, 0.35)
			mktsiAddCopperSaucepan(mp, px, rackY-barH*0.4, pz, rad, panH, yaw, true)
		}

		// Undershelf cookware: stacked gastronorm pans & large copper stockpot
		shelfTopY := underShelfY + 0.016
		mktsiAddCopperSaucepan(mp, -w*0.20, shelfTopY, 0.0, 0.145, 0.16, 0, false)
		mktsiAddGastronormPan(mp.steelSink, w*0.18, shelfTopY, 0.0, 0.32, 0.26, 0.085)
		mktsiAddGastronormPan(mp.steelSink, w*0.18, shelfTopY+0.030, 0.0, 0.32, 0.26, 0.085)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mktsiMaterialsForStyle(style string) (
	cabinet, counter, metalTrim, steelSink, woodProp, ceramic, copper, upholstery, darkIron, fruitRed, fruitGold, fruitGreen scenemodel.Material,
) {
	switch style {
	case "farmhouse":
		cabinet = scenemodel.Material{
			Name:      "ki_cabinet_cream",
			BaseColor: math3d.Vec4{X: 0.91, Y: 0.88, Z: 0.81, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.0,
		}
		counter = scenemodel.Material{
			Name:      "ki_butcherblock_oak",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.43, Z: 0.24, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.0,
		}
		metalTrim = scenemodel.Material{
			Name:      "ki_brass_aged",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.26, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.88,
		}
	case "chef":
		cabinet = scenemodel.Material{
			Name:      "ki_steel_frame",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.90,
		}
		counter = scenemodel.Material{
			Name:      "ki_steel_worktop",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.94,
		}
		metalTrim = scenemodel.Material{
			Name:      "ki_steel_chrome",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.96,
		}
	default: // modern
		cabinet = scenemodel.Material{
			Name:      "ki_cabinet_navy",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.19, Z: 0.29, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.04,
		}
		counter = scenemodel.Material{
			Name:               "ki_marble_white",
			BaseColor:          math3d.Vec4{X: 0.94, Y: 0.94, Z: 0.92, W: 1.0},
			Roughness:          0.16,
			Metallic:           0.0,
			Clearcoat:          0.72,
			ClearcoatRoughness: 0.08,
		}
		metalTrim = scenemodel.Material{
			Name:      "ki_brass_satin",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.32, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.92,
		}
	}

	steelSink = scenemodel.Material{
		Name:      "ki_steel_sink",
		BaseColor: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.92,
	}
	woodProp = scenemodel.Material{
		Name:      "ki_walnut_wood",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.28, Z: 0.16, W: 1.0},
		Roughness: 0.52,
		Metallic:  0.0,
	}
	ceramic = scenemodel.Material{
		Name:               "ki_ceramic_glaze",
		BaseColor:          math3d.Vec4{X: 0.93, Y: 0.91, Z: 0.87, W: 1.0},
		Roughness:          0.20,
		Metallic:           0.0,
		Clearcoat:          0.80,
		ClearcoatRoughness: 0.06,
	}
	copper = scenemodel.Material{
		Name:      "ki_copper_cookware",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.47, Z: 0.28, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.94,
	}
	upholstery = scenemodel.Material{
		Name:      "ki_boucle_fabric",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.78, Z: 0.71, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	darkIron = scenemodel.Material{
		Name:      "ki_cast_iron",
		BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1.0},
		Roughness: 0.48,
		Metallic:  0.82,
	}
	fruitRed = scenemodel.Material{
		Name:      "ki_fruit_red",
		BaseColor: math3d.Vec4{X: 0.76, Y: 0.14, Z: 0.13, W: 1.0},
		Roughness: 0.30,
		Metallic:  0.0,
	}
	fruitGold = scenemodel.Material{
		Name:      "ki_fruit_gold",
		BaseColor: math3d.Vec4{X: 0.93, Y: 0.73, Z: 0.14, W: 1.0},
		Roughness: 0.34,
		Metallic:  0.0,
	}
	fruitGreen = scenemodel.Material{
		Name:      "ki_fruit_green",
		BaseColor: math3d.Vec4{X: 0.32, Y: 0.64, Z: 0.18, W: 1.0},
		Roughness: 0.36,
		Metallic:  0.0,
	}
	return
}

func mktsiBuildScene(opts mktsiOptions) (*scenemodel.Built, mktsiResult, error) {
	mp := mktsiNewMatPools()
	rng := mktsiNewRNG(opts.Seed)

	switch opts.Style {
	case "modern":
		mktsiBuildModern(mp, opts, rng)
	case "farmhouse":
		mktsiBuildFarmhouse(mp, opts, rng)
	case "chef":
		mktsiBuildChef(mp, opts, rng)
	default:
		return nil, mktsiResult{}, fmt.Errorf("gen mesh kitchenisland: unsupported style %q", opts.Style)
	}

	// Enforce exact grounding at y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, sm := range mp.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range mp.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	cabinetMat, counterMat, metalTrimMat, steelSinkMat, woodPropMat, ceramicMat,
		copperMat, upholsteryMat, darkIronMat, fruitRedMat, fruitGoldMat, fruitGreenMat := mktsiMaterialsForStyle(opts.Style)

	entries := []struct {
		sm  *mktsiSubmesh
		mat scenemodel.Material
	}{
		{mp.cabinet, cabinetMat},
		{mp.counter, counterMat},
		{mp.metalTrim, metalTrimMat},
		{mp.steelSink, steelSinkMat},
		{mp.woodProp, woodPropMat},
		{mp.ceramic, ceramicMat},
		{mp.copper, copperMat},
		{mp.upholstery, upholsteryMat},
		{mp.darkIron, darkIronMat},
		{mp.fruitRed, fruitRedMat},
		{mp.fruitGold, fruitGoldMat},
		{mp.fruitGreen, fruitGreenMat},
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
				Indices:   authorwinding.WithArea(e.sm.positions, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	objName := "kitchen_island_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, mktsiResult{}, fmt.Errorf("gen mesh kitchenisland: build scene graph: %w", err)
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

	rep := mktsiResult{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mktsiCleanVec3(bMin),
		BoundsMax: mktsiCleanVec3(bMax),
	}
	return built, rep, nil
}

func mktsiWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshkitchenisland-*.tmp")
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

func mktsiWriteGLB(outPath string, opts mktsiOptions) (mktsiResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mktsiResult{}, errors.New("gen mesh kitchenisland: output path is required")
	}
	built, rep, err := mktsiBuildScene(opts)
	if err != nil {
		return mktsiResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mktsiResult{}, fmt.Errorf("gen mesh kitchenisland: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mktsiResult{}, fmt.Errorf("gen mesh kitchenisland: mkdir: %w", err)
	}
	if err := mktsiWriteFileAtomic(outPath, glbBytes); err != nil {
		return mktsiResult{}, fmt.Errorf("gen mesh kitchenisland: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
