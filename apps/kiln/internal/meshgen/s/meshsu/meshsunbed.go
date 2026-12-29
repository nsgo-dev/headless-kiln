package meshsu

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

var MeshsunbedCommand = &clikit.Command{
	Name:    "meshsunbed",
	Summary: "Generate procedural beach resort and poolside sun lounger, cushion, and side table GLBs (teak, resort, cabana)",
	Define:  msnbtDefine,
}

const (
	msnbtDefaultStyle   = "teak"
	msnbtDefaultWidth   = 0.78
	msnbtDefaultDepth   = 2.05
	msnbtDefaultHeight  = 0.34
	msnbtDefaultRecline = 32.0
	msnbtDefaultSeed    = int64(1)
)

type msnbtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Recline float64
	Towel   bool
	Seed    int64
}

type msnbtResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Recline   float64    `json:"recline"`
	Towel     bool       `json:"towel"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func msnbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		recline float64
		towel   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msnbtDefaultStyle, "sunbed `style`: teak, resort, or cabana")
	fs.Float64Var(&width, "width", msnbtDefaultWidth, "lounger `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", msnbtDefaultDepth, "lounger `depth` / length in meters (> 0)")
	fs.Float64Var(&height, "height", msnbtDefaultHeight, "seat frame `height` in meters (> 0)")
	fs.Float64Var(&recline, "recline", msnbtDefaultRecline, "backrest recline `angle` in degrees (0..75)")
	fs.BoolVar(&towel, "towel", true, "include draped striped beach towel and chilled side drink prop")
	fs.Int64Var(&seed, "seed", msnbtDefaultSeed, "deterministic PRNG `seed` for subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sunbed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sunbed needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "teak", "resort", "cabana":
		default:
			return clikit.Usagef("-style must be teak, resort, or cabana, got %q", style)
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
		if math.IsNaN(recline) || math.IsInf(recline, 0) || recline < 0 || recline > 75 {
			return clikit.Usagef("-recline must be finite and in [0, 75], got %v", recline)
		}

		opts := msnbtOptions{
			Style:   styleNorm,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Recline: recline,
			Towel:   towel,
			Seed:    seed,
		}

		rep, err := msnbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshsunbed"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, recline=%.1f, towel=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Recline, doc.Towel,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type msnbtRNG struct {
	state uint64
}

func msnbtNewRNG(seed int64) *msnbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msnbtRNG{state: s}
}

func (r *msnbtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msnbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *msnbtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func msnbtCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func msnbtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msnbtCleanFloat(v[0]), msnbtCleanFloat(v[1]), msnbtCleanFloat(v[2])}
}

func msnbtRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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

func msnbtNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type msnbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *msnbtSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *msnbtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, msnbtNormalize3(nx, ny, nz))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *msnbtSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *msnbtSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *msnbtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (sm *msnbtSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n  [3]float64
		vs [4][3]float64
	}{
		// +Z front
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := msnbtRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var ids [4]uint32
		for i, v := range f.vs {
			px, py, pz := msnbtRotateEuler(v[0], v[1], v[2], rx, ry, rz)
			ids[i] = sm.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sm.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (sm *msnbtSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 4 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	h := y1 - y0
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(cx+c0*r0, y0, cz+s0*r0, c0, slope, s0, u0, 0)
		v1 := sm.addVertex(cx+c1*r0, y0, cz+s1*r0, c1, slope, s1, u1, 0)
		v2 := sm.addVertex(cx+c1*r1, y1, cz+s1*r1, c1, slope, s1, u1, 1)
		v3 := sm.addVertex(cx+c0*r1, y1, cz+s0*r1, c0, slope, s0, u0, 1)
		sm.addQuad(v0, v3, v2, v1)
	}
	if r1 > 0 {
		center := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r1, y1, cz+s*r1, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if r0 > 0 {
		center := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r0, y0, cz+s*r0, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (sm *msnbtSubmesh) addCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 4 || x1 <= x0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	l := x1 - x0
	slope := (r0 - r1) / l
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(x0, cy+c0*r0, cz+s0*r0, slope, c0, s0, u0, 0)
		v1 := sm.addVertex(x0, cy+c1*r0, cz+s1*r0, slope, c1, s1, u1, 0)
		v2 := sm.addVertex(x1, cy+c1*r1, cz+s1*r1, slope, c1, s1, u1, 1)
		v3 := sm.addVertex(x1, cy+c0*r1, cz+s0*r1, slope, c0, s0, u0, 1)
		sm.addQuad(v0, v1, v2, v3)
	}
	if r1 > 0 {
		center := sm.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(x1, cy+c*r1, cz+s*r1, 1, 0, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
	if r0 > 0 {
		center := sm.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(x0, cy+c*r0, cz+s*r0, -1, 0, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

func (sm *msnbtSubmesh) addTorusX(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + minorR*sp
			py := cy + r*ct
			pz := cz + r*st
			nx := sp
			ny := cp * ct
			nz := cp * st
			grid[i][j] = sm.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sm.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (sm *msnbtSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := 2 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			grid[i][j] = sm.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			sm.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// addTubeSegment adds a cylindrical rod between p0 and p1.
func (sm *msnbtSubmesh) addTubeSegment(x0, y0, z0, x1, y1, z1, r float64, segs int) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || r <= 0 || segs < 4 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Pick an arbitrary vector not parallel to u.
	ax, ay, az := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		ax, ay, az = 1.0, 0.0, 0.0
	}
	// b = normalize(u x a)
	bx := uy*az - uz*ay
	by := uz*ax - ux*az
	bz := ux*ay - uy*ax
	bl := math.Sqrt(bx*bx + by*by + bz*bz)
	bx, by, bz = bx/bl, by/bl, bz/bl
	// c = u x b
	cx := uy*bz - uz*by
	cy := uz*bx - ux*bz
	cz := ux*by - uy*bx

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		n0x, n0y, n0z := c0*bx+s0*cx, c0*by+s0*cy, c0*bz+s0*cz
		n1x, n1y, n1z := c1*bx+s1*cx, c1*by+s1*cy, c1*bz+s1*cz
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(x0+r*n0x, y0+r*n0y, z0+r*n0z, n0x, n0y, n0z, u0, 0)
		v1 := sm.addVertex(x0+r*n1x, y0+r*n1y, z0+r*n1z, n1x, n1y, n1z, u1, 0)
		v2 := sm.addVertex(x1+r*n1x, y1+r*n1y, z1+r*n1z, n1x, n1y, n1z, u1, 1)
		v3 := sm.addVertex(x1+r*n0x, y1+r*n0y, z1+r*n0z, n0x, n0y, n0z, u0, 1)
		sm.addQuad(v0, v1, v2, v3)
	}
}

// -----------------------------------------------------------------------------
// Material Slots Container
// -----------------------------------------------------------------------------

type msnbtParts struct {
	teak     *msnbtSubmesh
	rattan   *msnbtSubmesh
	aluminum *msnbtSubmesh
	rubber   *msnbtSubmesh
	cushion  *msnbtSubmesh
	stripe   *msnbtSubmesh
	towel    *msnbtSubmesh
	canopy   *msnbtSubmesh
	glass    *msnbtSubmesh
	drink    *msnbtSubmesh
}

func msnbtNewParts() *msnbtParts {
	return &msnbtParts{
		teak:     &msnbtSubmesh{},
		rattan:   &msnbtSubmesh{},
		aluminum: &msnbtSubmesh{},
		rubber:   &msnbtSubmesh{},
		cushion:  &msnbtSubmesh{},
		stripe:   &msnbtSubmesh{},
		towel:    &msnbtSubmesh{},
		canopy:   &msnbtSubmesh{},
		glass:    &msnbtSubmesh{},
		drink:    &msnbtSubmesh{},
	}
}

func (p *msnbtParts) allSubmeshes() []*msnbtSubmesh {
	return []*msnbtSubmesh{
		p.teak, p.rattan, p.aluminum, p.rubber, p.cushion,
		p.stripe, p.towel, p.canopy, p.glass, p.drink,
	}
}

// -----------------------------------------------------------------------------
// Backrest Coordinate Helper
// -----------------------------------------------------------------------------

// msnbtBackPoint transforms a backrest-local coordinate (lx, ly, u) where u >= 0
// is distance from the hinge toward the headrest (-Z when flat) and ly is offset
// perpendicular to the backrest surface (+Y when flat) into world coordinates.
func msnbtBackPoint(hingeY, hingeZ, theta, lx, ly, u float64) (float64, float64, float64) {
	c, s := math.Cos(theta), math.Sin(theta)
	wy := hingeY + u*s + ly*c
	wz := hingeZ - u*c + ly*s
	return lx, wy, wz
}

// -----------------------------------------------------------------------------
// Shared Prop Builders (Cushion, Bolster, Towel, Drink Glass, Wheels)
// -----------------------------------------------------------------------------

func msnbtAddSpokedWheel(mp *msnbtParts, wheelX, wheelY, wheelZ, radius, width float64, spokes int) {
	// Outer rubber tire ring.
	tireR := radius * 0.14
	mp.rubber.addTorusX(wheelX, wheelY, wheelZ, radius-tireR, tireR, 20, 8)
	// Teak rim band.
	rimHalf := width * 0.45
	mp.teak.addCylinderX(wheelX-rimHalf, wheelX+rimHalf, wheelY, wheelZ, radius*0.82, radius*0.82, 18)
	// Central aluminum hub cap.
	mp.aluminum.addCylinderX(wheelX-width*0.58, wheelX+width*0.58, wheelY, wheelZ, radius*0.24, radius*0.24, 12)
	// Radial spokes.
	if spokes < 4 {
		spokes = 6
	}
	for i := 0; i < spokes; i++ {
		ang := 2 * math.Pi * float64(i) / float64(spokes)
		ey := wheelY + math.Cos(ang)*(radius*0.80)
		ez := wheelZ + math.Sin(ang)*(radius*0.80)
		mp.teak.addTubeSegment(wheelX, wheelY, wheelZ, wheelX, ey, ez, radius*0.06, 6)
	}
}

func msnbtAddDrinkGlass(mp *msnbtParts, cx, baseY, cz, scale float64, rng *msnbtRNG) {
	h := 0.135 * scale
	rBot := 0.032 * scale
	rTop := 0.042 * scale
	// Coaster pad under glass.
	mp.teak.addCylinderY(cx, baseY, baseY+0.008*scale, cz, rBot*1.28, rBot*1.28, 16)
	gBase := baseY + 0.008*scale
	// Glass tumbler body.
	mp.glass.addCylinderY(cx, gBase, gBase+h, cz, rBot, rTop, 16)
	// Chilled tropical drink fill inside glass.
	mp.drink.addCylinderY(cx, gBase+0.014*scale, gBase+h*0.76, cz, rBot*0.84, rTop*0.86, 14)
	// Floating ice cubes.
	iceY := gBase + h*0.73
	mp.glass.addRotatedBox(cx-0.010*scale, iceY, cz+0.007*scale, 0.018*scale, 0.016*scale, 0.018*scale, 0.25, 0.4, 0.15)
	mp.glass.addRotatedBox(cx+0.011*scale, iceY+0.003*scale, cz-0.008*scale, 0.017*scale, 0.016*scale, 0.017*scale, -0.2, 0.9, 0.22)
	// Tilted drinking straw.
	tiltX := rng.rangeFloat(0.018, 0.030) * scale
	tiltZ := rng.rangeFloat(-0.018, 0.018) * scale
	mp.stripe.addTubeSegment(
		cx-tiltX*0.3, gBase+0.02*scale, cz-tiltZ*0.3,
		cx+tiltX*1.3, gBase+h*1.32, cz+tiltZ*1.3,
		0.0036*scale, 8,
	)
	// Citrus garnish wheel perched on rim.
	mp.drink.addCylinderX(cx+rTop*0.78, cx+rTop*1.02, gBase+h*0.98, cz, 0.018*scale, 0.018*scale, 12)
}

func msnbtAddTuftedMattress(mp *msnbtParts, w, seatY, zHinge, zFoot, backLen, theta, thick float64, striped bool) {
	seatLen := zFoot - zHinge
	seatCZ := (zHinge + zFoot) * 0.5
	cy := seatY + thick*0.5

	// Main lower seat mattress body.
	mp.cushion.addBox(0, cy, seatCZ, w, thick, seatLen)

	// Side piping rails along the cushion perimeter.
	pipeR := thick * 0.12
	mp.stripe.addTubeSegment(-w*0.5, cy+thick*0.38, zHinge, -w*0.5, cy+thick*0.38, zFoot, pipeR, 6)
	mp.stripe.addTubeSegment(w*0.5, cy+thick*0.38, zHinge, w*0.5, cy+thick*0.38, zFoot, pipeR, 6)
	mp.stripe.addTubeSegment(-w*0.5, cy+thick*0.38, zFoot, w*0.5, cy+thick*0.38, zFoot, pipeR, 6)

	// Optional resort stripes along the seat top.
	if striped {
		stripeW := w * 0.085
		for _, sx := range []float64{-w * 0.30, 0, w * 0.30} {
			mp.stripe.addBox(sx, seatY+thick+0.0025, seatCZ, stripeW, 0.005, seatLen*0.97)
		}
	}

	// Tufting dimple buttons on seat cushion.
	tuftRows := 3
	for r := 0; r < tuftRows; r++ {
		fz := zHinge + seatLen*float64(r+1)/float64(tuftRows+1)
		for _, fx := range []float64{-w * 0.24, w * 0.24} {
			mp.stripe.addSphere(fx, seatY+thick+0.003, fz, 0.016, 0.008, 0.016, 5, 8)
		}
	}

	// Hinged backrest mattress section.
	bx, by, bz := msnbtBackPoint(seatY, zHinge, theta, 0, thick*0.5, backLen*0.5)
	mp.cushion.addRotatedBox(bx, by, bz, w, thick, backLen, theta, 0, 0)

	// Piping along backrest edges.
	p0x, p0y, p0z := msnbtBackPoint(seatY, zHinge, theta, -w*0.5, thick*0.88, 0)
	p1x, p1y, p1z := msnbtBackPoint(seatY, zHinge, theta, -w*0.5, thick*0.88, backLen)
	mp.stripe.addTubeSegment(p0x, p0y, p0z, p1x, p1y, p1z, pipeR, 6)
	p2x, p2y, p2z := msnbtBackPoint(seatY, zHinge, theta, w*0.5, thick*0.88, 0)
	p3x, p3y, p3z := msnbtBackPoint(seatY, zHinge, theta, w*0.5, thick*0.88, backLen)
	mp.stripe.addTubeSegment(p2x, p2y, p2z, p3x, p3y, p3z, pipeR, 6)
	mp.stripe.addTubeSegment(p1x, p1y, p1z, p3x, p3y, p3z, pipeR, 6)

	if striped {
		stripeW := w * 0.085
		for _, sx := range []float64{-w * 0.30, 0, w * 0.30} {
			sbx, sby, sbz := msnbtBackPoint(seatY, zHinge, theta, sx, thick+0.0025, backLen*0.5)
			mp.stripe.addRotatedBox(sbx, sby, sbz, stripeW, 0.005, backLen*0.96, theta, 0, 0)
		}
	}

	// Tuft buttons on backrest.
	for r := 0; r < 2; r++ {
		u := backLen * float64(r+1) / 3.0
		for _, fx := range []float64{-w * 0.24, w * 0.24} {
			tx, ty, tz := msnbtBackPoint(seatY, zHinge, theta, fx, thick+0.003, u)
			mp.stripe.addSphere(tx, ty, tz, 0.016, 0.008, 0.016, 5, 8)
		}
	}

	// Rolled bolster headrest pillow near top of backrest.
	bolsterR := math.Min(w*0.095, 0.072)
	bolsterW := w * 0.78
	hx, hy, hz := msnbtBackPoint(seatY, zHinge, theta, 0, thick+bolsterR*0.82, backLen*0.82)
	mp.stripe.addCylinderX(hx-bolsterW*0.5, hx+bolsterW*0.5, hy, hz, bolsterR, bolsterR, 14)
	// Cream end caps on bolster.
	mp.cushion.addSphere(hx-bolsterW*0.5, hy, hz, bolsterR*0.42, bolsterR*0.95, bolsterR*0.95, 6, 10)
	mp.cushion.addSphere(hx+bolsterW*0.5, hy, hz, bolsterR*0.42, bolsterR*0.95, bolsterR*0.95, 6, 10)
	// Elastic headrest retention strap.
	sx, sy, sz := msnbtBackPoint(seatY, zHinge, theta, 0, thick*0.5, backLen*0.82)
	mp.cushion.addRotatedBox(sx, sy, sz, w+0.016, thick+0.014, 0.032, theta, 0, 0)
}

func msnbtAddDrapedTowel(mp *msnbtParts, w, topY, zFoot, dropH float64, rng *msnbtRNG) {
	towelW := w * 0.86
	towelLen := 0.34
	towelThick := 0.018
	jitterX := rng.rangeFloat(-0.018, 0.018)
	jitterYaw := rng.rangeFloat(-0.04, 0.04)

	// Top folded section resting on the foot of the cushion.
	topCZ := zFoot - towelLen*0.46
	mp.towel.addRotatedBox(jitterX, topY+towelThick*0.5, topCZ, towelW, towelThick, towelLen, 0, jitterYaw, 0)
	// Decorative towel stripes across the folded top.
	for _, dz := range []float64{-towelLen * 0.28, 0, towelLen * 0.28} {
		mp.stripe.addRotatedBox(jitterX, topY+towelThick+0.002, topCZ+dz, towelW*0.98, 0.004, 0.028, 0, jitterYaw, 0)
	}

	// Curved overhang draping over the foot edge of the sunbed.
	drapeH := math.Min(dropH*0.72, 0.28)
	if drapeH > 0.05 {
		mp.towel.addRotatedBox(jitterX, topY-drapeH*0.46, zFoot+towelThick*0.55, towelW, drapeH, towelThick, -0.06, jitterYaw, 0)
		mp.stripe.addRotatedBox(jitterX, topY-drapeH*0.72, zFoot+towelThick*1.12, towelW*0.98, 0.032, 0.004, -0.06, jitterYaw, 0)
		// Rounded fold lip at the foot edge.
		mp.towel.addCylinderX(jitterX-towelW*0.5, jitterX+towelW*0.5, topY+towelThick*0.2, zFoot+towelThick*0.2, towelThick*0.65, towelThick*0.65, 10)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Teak (Luxury Resort Slatted Teakwood Chaise Lounger)
// -----------------------------------------------------------------------------

func msnbtBuildTeak(mp *msnbtParts, opts msnbtOptions, rng *msnbtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	theta := opts.Recline * math.Pi / 180.0

	railH := math.Max(0.055, h*0.17)
	railW := 0.046
	deckTopY := h
	railCY := deckTopY - railH*0.5
	outerHalfX := w * 0.5
	innerHalfX := outerHalfX - railW
	zHead := -d * 0.5
	zFoot := d * 0.5

	// Backrest occupies ~37% of total depth.
	backLen := d * 0.37
	zHinge := zHead + backLen

	// Side teakwood rails.
	mp.teak.addBox(-outerHalfX+railW*0.5, railCY, 0, railW, railH, d)
	mp.teak.addBox(outerHalfX-railW*0.5, railCY, 0, railW, railH, d)
	// Front and rear end stretchers.
	mp.teak.addBox(0, railCY, zFoot-railW*0.5, w-2*railW, railH, railW)
	mp.teak.addBox(0, railCY, zHead+railW*0.5, w-2*railW, railH, railW)
	// Mid cross stretcher under hinge.
	mp.teak.addBox(0, railCY-0.008, zHinge, w-2*railW, railH*0.8, 0.044)

	// Tapered front legs with rubber foot pads resting on y = 0.
	legW := 0.052
	legZ := zFoot - 0.14
	padH := 0.012
	legH := deckTopY - railH*0.4 - padH
	for _, sign := range []float64{-1, 1} {
		lx := sign * (outerHalfX - legW*0.55)
		mp.teak.addBox(lx, padH+legH*0.5, legZ, legW, legH, legW)
		mp.rubber.addBox(lx, padH*0.5, legZ, legW*1.04, padH, legW*1.04)
	}
	// Front lower stretcher bar between front legs.
	mp.teak.addBox(0, h*0.35, legZ, w-legW*1.6, 0.030, 0.032)

	// Rear wheel support legs & rolling spoked wheels touching y = 0.
	wheelR := math.Min(h*0.36, 0.115)
	wheelW := 0.034
	rearZ := zHead + 0.18
	// Axle rod connecting both rear wheels.
	mp.aluminum.addCylinderX(-outerHalfX-wheelW*0.5, outerHalfX+wheelW*0.5, wheelR, rearZ, 0.011, 0.011, 10)
	for _, sign := range []float64{-1, 1} {
		lx := sign * (outerHalfX - legW*0.55)
		strutH := deckTopY - railH*0.4 - wheelR
		if strutH > 0.02 {
			mp.teak.addBox(lx, wheelR+strutH*0.5, rearZ, legW, strutH, legW)
		}
		wheelX := sign * (outerHalfX + wheelW*0.55)
		msnbtAddSpokedWheel(mp, wheelX, wheelR, rearZ, wheelR, wheelW, 6)
	}
	// Rear cross brace above axle.
	mp.teak.addBox(0, wheelR+0.04, rearZ, w-legW*1.6, 0.032, 0.032)

	// Slatted teak seat deck (from zHinge to zFoot).
	seatLen := zFoot - zHinge - railW
	slatCount := int(math.Max(8, math.Round(seatLen/0.068)))
	slatW := innerHalfX * 2
	slatThick := 0.018
	slatDepth := (seatLen / float64(slatCount)) * 0.72
	for i := 0; i < slatCount; i++ {
		sz := zHinge + 0.02 + (float64(i)+0.5)*(seatLen/float64(slatCount))
		jitter := rng.rangeFloat(-0.001, 0.001)
		mp.teak.addBox(0, deckTopY-slatThick*0.5+jitter, sz, slatW, slatThick, slatDepth)
	}

	// Adjustable hinged teak backrest frame with slats.
	backInnerW := (innerHalfX - 0.012) * 2
	backRailW := 0.036
	backRailH := 0.032
	for _, sign := range []float64{-1, 1} {
		rx := sign * (backInnerW*0.5 - backRailW*0.5)
		bx, by, bz := msnbtBackPoint(deckTopY, zHinge, theta, rx, backRailH*0.5, backLen*0.5)
		mp.teak.addRotatedBox(bx, by, bz, backRailW, backRailH, backLen, theta, 0, 0)
	}
	// Top & bottom backrest crossbars.
	for _, u := range []float64{0.025, backLen - 0.025} {
		bx, by, bz := msnbtBackPoint(deckTopY, zHinge, theta, 0, backRailH*0.5, u)
		mp.teak.addRotatedBox(bx, by, bz, backInnerW-backRailW*2, backRailH, 0.036, theta, 0, 0)
	}
	// Backrest teak slats.
	backSlats := int(math.Max(5, math.Round(backLen/0.08)))
	for i := 0; i < backSlats; i++ {
		u := 0.05 + (float64(i)+0.5)*((backLen-0.10)/float64(backSlats))
		bx, by, bz := msnbtBackPoint(deckTopY, zHinge, theta, 0, backRailH*0.55, u)
		mp.teak.addRotatedBox(bx, by, bz, backInnerW-backRailW*2, 0.016, 0.044, theta, 0, 0)
	}

	// Brass/aluminum hinge pins & notched recline ratchet support bar.
	mp.aluminum.addCylinderX(-outerHalfX-0.004, outerHalfX+0.004, deckTopY+0.008, zHinge, 0.009, 0.009, 10)
	if opts.Recline > 4.0 {
		uProp := backLen * 0.56
		notchZ := zHinge - backLen*0.52
		for _, sign := range []float64{-1, 1} {
			px := sign * (backInnerW*0.5 - backRailW*0.7)
			tx, ty, tz := msnbtBackPoint(deckTopY, zHinge, theta, px, 0.0, uProp)
			mp.aluminum.addTubeSegment(px, deckTopY-0.01, notchZ, tx, ty, tz, 0.008, 8)
		}
		// Horizontal notched rack bar on main frame.
		for k := 0; k < 4; k++ {
			nz := zHead + 0.14 + float64(k)*0.075
			mp.teak.addBox(0, deckTopY-0.012, nz, backInnerW*0.9, 0.014, 0.016)
		}
	}

	// Pull-out teak drink tray sliding out on the +X side.
	trayW := 0.24
	trayD := 0.28
	trayZ := zHinge + 0.22
	trayY := deckTopY - railH*0.55
	trayCX := outerHalfX + trayW*0.44
	mp.teak.addBox(trayCX, trayY, trayZ, trayW, 0.020, trayD)
	// Raised rim lip on pull-out tray.
	mp.teak.addBox(trayCX+trayW*0.5-0.008, trayY+0.014, trayZ, 0.016, 0.014, trayD)
	mp.teak.addBox(trayCX, trayY+0.014, trayZ+trayD*0.5-0.008, trayW, 0.014, 0.016)
	mp.teak.addBox(trayCX, trayY+0.014, trayZ-trayD*0.5+0.008, trayW, 0.014, 0.016)
	// Slide guide rails beneath seat.
	mp.aluminum.addBox(outerHalfX-0.04, trayY-0.014, trayZ-trayD*0.36, 0.24, 0.012, 0.016)
	mp.aluminum.addBox(outerHalfX-0.04, trayY-0.014, trayZ+trayD*0.36, 0.24, 0.012, 0.016)

	// Tufted cream/turquoise striped resort mattress + rolled bolster headrest.
	cushionThick := 0.068
	msnbtAddTuftedMattress(mp, w*0.92, deckTopY+0.002, zHinge, zFoot-0.03, backLen-0.03, theta, cushionThick, true)

	// Optional draped striped beach towel & chilled drink glass on pull-out tray.
	if opts.Towel {
		msnbtAddDrapedTowel(mp, w*0.92, deckTopY+cushionThick+0.002, zFoot-0.03, h, rng)
		msnbtAddDrinkGlass(mp, trayCX+0.01, trayY+0.010, trayZ, 1.0, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Resort (Woven Rattan Poolside Daybed & Matching Low Side Table)
// -----------------------------------------------------------------------------

func msnbtBuildResort(mp *msnbtParts, opts msnbtOptions, rng *msnbtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	theta := opts.Recline * math.Pi / 180.0

	zHead := -d * 0.5
	zFoot := d * 0.5
	backLen := d * 0.38
	zHinge := zHead + backLen

	// Recessed brushed aluminum feet resting at y = 0.
	footH := math.Min(0.055, h*0.18)
	footW := 0.055
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w*0.5 - 0.08)
			fz := sz * (d*0.5 - 0.12)
			mp.aluminum.addBox(fx, footH*0.5, fz, footW, footH, footW)
			mp.rubber.addBox(fx, 0.005, fz, footW*1.06, 0.010, footW*1.06)
		}
	}

	// Woven rattan plinth body.
	bodyH := h - footH
	bodyCY := footH + bodyH*0.5
	mp.rattan.addBox(0, bodyCY, 0, w, bodyH, d)

	// Woven horizontal rattan rib bands around the skirt for crisp silhouette.
	bandCount := 4
	for i := 0; i < bandCount; i++ {
		by := footH + (float64(i)+0.5)*(bodyH/float64(bandCount))
		mp.rattan.addBox(0, by, zFoot+0.005, w+0.012, 0.016, 0.012)
		mp.rattan.addBox(0, by, zHead-0.005, w+0.012, 0.016, 0.012)
		mp.rattan.addBox(-w*0.5-0.005, by, 0, 0.012, 0.016, d+0.012)
		mp.rattan.addBox(w*0.5+0.005, by, 0, 0.012, 0.016, d+0.012)
	}

	// Vertical corner rattan weave posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.rattan.addCylinderY(sx*(w*0.5), footH, h+0.012, sz*(d*0.5), 0.022, 0.022, 10)
		}
	}

	// Low curved woven rattan side armrests flanking the middle section.
	armH := 0.13
	armW := 0.068
	armLen := d * 0.44
	armCZ := zHinge + armLen*0.26
	for _, sign := range []float64{-1, 1} {
		ax := sign * (w*0.5 - armW*0.42)
		mp.rattan.addBox(ax, h+armH*0.5, armCZ, armW, armH, armLen)
		// Rounded top cap along armrest.
		mp.rattan.addTubeSegment(ax, h+armH, armCZ-armLen*0.48, ax, h+armH, armCZ+armLen*0.48, armW*0.52, 10)
	}

	// Woven rattan backrest shell angled at recline.
	backW := w * 0.92
	backThick := 0.044
	bx, by, bz := msnbtBackPoint(h, zHinge, theta, 0, backThick*0.5, backLen*0.5)
	mp.rattan.addRotatedBox(bx, by, bz, backW, backThick, backLen, theta, 0, 0)
	// Rear aluminum prop strut behind backrest.
	if opts.Recline > 4.0 {
		px0, py0, pz0 := msnbtBackPoint(h, zHinge, theta, 0, 0, backLen*0.62)
		mp.aluminum.addTubeSegment(-backW*0.28, h, zHead+0.12, -backW*0.28, py0, pz0, 0.010, 8)
		mp.aluminum.addTubeSegment(backW*0.28, h, zHead+0.12, backW*0.28, py0, pz0, 0.010, 8)
		_ = px0
	}

	// Thick luxury resort piped mattress + bolster.
	cushionW := w - armW*1.6
	cushionThick := 0.105
	msnbtAddTuftedMattress(mp, cushionW, h+0.004, zHinge, zFoot-0.03, backLen-0.04, theta, cushionThick, false)

	// Matching low woven rattan side table beside the sunbed (+X).
	tblW := 0.44
	tblD := 0.44
	tblH := math.Max(0.32, h*0.98)
	tblCX := w*0.5 + 0.14 + tblW*0.5
	tblCZ := zHinge + 0.18

	// Table feet on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.aluminum.addBox(tblCX+sx*(tblW*0.5-0.045), 0.02, tblCZ+sz*(tblD*0.5-0.045), 0.034, 0.04, 0.034)
		}
	}
	// Table woven rattan frame & recessed shelf.
	mp.rattan.addBox(tblCX, 0.04+(tblH-0.055)*0.5, tblCZ, tblW, tblH-0.055, tblD)
	// Woven perimeter trim around table.
	mp.rattan.addBox(tblCX, tblH-0.03, tblCZ, tblW+0.018, 0.032, tblD+0.018)
	// Tempered glass tabletop inset.
	mp.glass.addBox(tblCX, tblH-0.008, tblCZ, tblW-0.03, 0.014, tblD-0.03)

	// Optional folded striped beach towel & chilled drink glass on the side table.
	if opts.Towel {
		// Folded towel stack on side table.
		foldW := 0.22
		foldD := 0.18
		foldH := 0.042
		foldX := tblCX - 0.07
		foldZ := tblCZ + 0.07
		yaw := rng.rangeFloat(-0.08, 0.08)
		mp.towel.addRotatedBox(foldX, tblH+foldH*0.5, foldZ, foldW, foldH, foldD, 0, yaw, 0)
		mp.stripe.addRotatedBox(foldX, tblH+foldH+0.002, foldZ, foldW*0.96, 0.005, 0.044, 0, yaw, 0)
		// Also drape a second accent towel across the foot of the daybed.
		msnbtAddDrapedTowel(mp, cushionW, h+cushionThick+0.004, zFoot-0.03, h, rng)
		// Chilled drink glass on the side table.
		msnbtAddDrinkGlass(mp, tblCX+0.10, tblH, tblCZ-0.09, 1.05, rng)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Cabana (Beach Club Twin-Post Shaded Sun Lounger & Slatted Deck)
// -----------------------------------------------------------------------------

func msnbtBuildCabana(mp *msnbtParts, opts msnbtOptions, rng *msnbtRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	theta := opts.Recline * math.Pi / 180.0

	// Slatted timber deck platform base resting at y = 0.
	deckW := w + 0.34
	deckD := d + 0.24
	deckH := 0.095
	joistH := 0.055
	planksY := joistH + (deckH-joistH)*0.5

	// Perimeter ground joists resting at y = 0.
	mp.teak.addBox(-deckW*0.5+0.04, joistH*0.5, 0, 0.08, joistH, deckD)
	mp.teak.addBox(deckW*0.5-0.04, joistH*0.5, 0, 0.08, joistH, deckD)
	mp.teak.addBox(0, joistH*0.5, 0, 0.08, joistH, deckD-0.12)
	mp.teak.addBox(0, joistH*0.5, -deckD*0.5+0.04, deckW-0.16, joistH, 0.08)
	mp.teak.addBox(0, joistH*0.5, deckD*0.5-0.04, deckW-0.16, joistH, 0.08)

	// Transverse timber deck planks.
	plankCount := int(math.Max(10, math.Round(deckD/0.14)))
	plankD := (deckD / float64(plankCount)) * 0.86
	for i := 0; i < plankCount; i++ {
		pz := -deckD*0.5 + (float64(i)+0.5)*(deckD/float64(plankCount))
		mp.teak.addBox(0, planksY, pz, deckW, deckH-joistH, plankD)
	}

	// Brushed aluminum folding lounger frame mounted atop the timber deck.
	loungerY := math.Max(h, deckH+0.18)
	zHead := -d * 0.5
	zFoot := d * 0.5
	backLen := d * 0.38
	zHinge := zHead + backLen
	frameHalfX := w * 0.46
	tubeR := 0.016

	// Main aluminum side rails.
	mp.aluminum.addTubeSegment(-frameHalfX, loungerY, zHinge, -frameHalfX, loungerY, zFoot, tubeR, 10)
	mp.aluminum.addTubeSegment(frameHalfX, loungerY, zHinge, frameHalfX, loungerY, zFoot, tubeR, 10)
	mp.aluminum.addTubeSegment(-frameHalfX, loungerY, zFoot, frameHalfX, loungerY, zFoot, tubeR, 10)
	mp.aluminum.addTubeSegment(-frameHalfX, loungerY, zHinge, frameHalfX, loungerY, zHinge, tubeR, 10)

	// Angled folding A-frame legs connecting rails down to deck top.
	for _, lz := range []float64{zHead + 0.24, zHinge + 0.24, zFoot - 0.20} {
		for _, sign := range []float64{-1, 1} {
			rx := sign * frameHalfX
			mp.aluminum.addTubeSegment(rx, loungerY, lz, rx*1.04, deckH, lz+0.04, tubeR*0.85, 8)
			mp.rubber.addCylinderY(rx*1.04, deckH, deckH+0.012, lz+0.04, 0.020, 0.020, 8)
		}
		mp.aluminum.addTubeSegment(-frameHalfX*1.04, deckH+0.02, lz+0.04, frameHalfX*1.04, deckH+0.02, lz+0.04, tubeR*0.75, 8)
	}

	// Hinged aluminum backrest U-frame.
	bL0x, bL0y, bL0z := msnbtBackPoint(loungerY, zHinge, theta, -frameHalfX, 0, 0)
	bL1x, bL1y, bL1z := msnbtBackPoint(loungerY, zHinge, theta, -frameHalfX, 0, backLen)
	bR0x, bR0y, bR0z := msnbtBackPoint(loungerY, zHinge, theta, frameHalfX, 0, 0)
	bR1x, bR1y, bR1z := msnbtBackPoint(loungerY, zHinge, theta, frameHalfX, 0, backLen)
	mp.aluminum.addTubeSegment(bL0x, bL0y, bL0z, bL1x, bL1y, bL1z, tubeR, 10)
	mp.aluminum.addTubeSegment(bR0x, bR0y, bR0z, bR1x, bR1y, bR1z, tubeR, 10)
	mp.aluminum.addTubeSegment(bL1x, bL1y, bL1z, bR1x, bR1y, bR1z, tubeR, 10)
	if opts.Recline > 4.0 {
		pLx, pLy, pLz := msnbtBackPoint(loungerY, zHinge, theta, -frameHalfX, 0, backLen*0.58)
		pRx, pRy, pRz := msnbtBackPoint(loungerY, zHinge, theta, frameHalfX, 0, backLen*0.58)
		mp.aluminum.addTubeSegment(-frameHalfX, deckH+0.02, zHead+0.26, pLx, pLy, pLz, tubeR*0.75, 8)
		mp.aluminum.addTubeSegment(frameHalfX, deckH+0.02, zHead+0.26, pRx, pRy, pRz, tubeR*0.75, 8)
	}

	// Breathable sling cushion & bolster on aluminum frame.
	cushionThick := 0.056
	msnbtAddTuftedMattress(mp, w*0.86, loungerY+tubeR*0.6, zHinge, zFoot-0.02, backLen-0.02, theta, cushionThick, true)

	// Twin-post shaded canopy frame rising from the rear-mid deck sides.
	canopyH := math.Max(1.62, loungerY+1.25)
	postX := deckW*0.5 - 0.075
	postZFront := zHinge + 0.36
	postZRear := zHead - 0.02
	postW := 0.068
	for _, sign := range []float64{-1, 1} {
		px := sign * postX
		// Twin vertical teak posts per side (4 corner posts total for cabana rigidity).
		mp.teak.addBox(px, deckH+(canopyH-deckH)*0.5, postZRear, postW, canopyH-deckH, postW)
		mp.teak.addBox(px, deckH+(canopyH-deckH)*0.5, postZFront, postW, canopyH-deckH, postW)
		// Aluminum base brackets bolting posts to deck.
		mp.aluminum.addBox(px, deckH+0.035, postZRear, postW+0.024, 0.07, postW+0.024)
		mp.aluminum.addBox(px, deckH+0.035, postZFront, postW+0.024, 0.07, postW+0.024)
		// Upper longitudinal eave beam.
		mp.teak.addBox(px, canopyH, (postZRear+postZFront)*0.5, postW*0.85, 0.06, (postZFront-postZRear)+0.22)
	}
	// Cross tension battens at roof height.
	battenCount := 4
	canopyZ0 := postZRear - 0.14
	canopyZ1 := postZFront + 0.16
	canopySpanZ := canopyZ1 - canopyZ0
	canopyPeakH := 0.12
	for i := 0; i < battenCount; i++ {
		bz := canopyZ0 + float64(i)*canopySpanZ/float64(battenCount-1)
		// Gentle center-peaked canopy pitch.
		t := 1.0 - math.Abs(2.0*float64(i)/float64(battenCount-1)-1.0)
		by := canopyH + 0.03 + t*canopyPeakH
		mp.aluminum.addCylinderX(-postX-0.06, postX+0.06, by, bz, 0.012, 0.012, 8)
	}

	// Overhead canvas sun-canopy shade (two pitched panels + side valance flaps).
	canopyW := deckW + 0.08
	halfSpanZ := canopySpanZ * 0.52
	pitch := math.Atan2(canopyPeakH, halfSpanZ)
	panelLen := math.Hypot(halfSpanZ, canopyPeakH)
	midZ := (canopyZ0 + canopyZ1) * 0.5
	panelCY := canopyH + 0.04 + canopyPeakH*0.5
	mp.canopy.addRotatedBox(0, panelCY, midZ-halfSpanZ*0.5, canopyW, 0.016, panelLen, pitch, 0, 0)
	mp.canopy.addRotatedBox(0, panelCY, midZ+halfSpanZ*0.5, canopyW, 0.016, panelLen, -pitch, 0, 0)
	// Decorative stripe across canopy center ridge.
	mp.stripe.addBox(0, canopyH+0.048+canopyPeakH, midZ, canopyW*0.99, 0.012, 0.09)
	// Front & rear hanging canvas valance flaps.
	valanceH := 0.13
	mp.canopy.addBox(0, canopyH+0.03-valanceH*0.5, canopyZ0, canopyW, valanceH, 0.012)
	mp.canopy.addBox(0, canopyH+0.03-valanceH*0.5, canopyZ1, canopyW, valanceH, 0.012)
	mp.stripe.addBox(0, canopyH+0.03-valanceH+0.015, canopyZ0-0.007, canopyW, 0.024, 0.005)
	mp.stripe.addBox(0, canopyH+0.03-valanceH+0.015, canopyZ1+0.007, canopyW, 0.024, 0.005)

	// Built-in timber side drink ledge mounted to the +X front post.
	ledgeY := loungerY + 0.04
	ledgeW := 0.20
	ledgeD := 0.24
	ledgeX := postX - ledgeW*0.35
	mp.teak.addBox(ledgeX, ledgeY, postZFront, ledgeW, 0.024, ledgeD)
	mp.aluminum.addTubeSegment(postX, ledgeY-0.14, postZFront, ledgeX-ledgeW*0.25, ledgeY-0.01, postZFront, 0.009, 6)

	// Optional draped striped beach towel & chilled drink glass on the deck ledge.
	if opts.Towel {
		msnbtAddDrapedTowel(mp, w*0.86, loungerY+tubeR*0.6+cushionThick, zFoot-0.02, loungerY-deckH, rng)
		msnbtAddDrinkGlass(mp, ledgeX-0.01, ledgeY+0.012, postZFront, 0.96, rng)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func msnbtBuildScene(opts msnbtOptions) (*scenemodel.Built, msnbtResult, error) {
	rng := msnbtNewRNG(opts.Seed)
	mp := msnbtNewParts()

	switch opts.Style {
	case "teak":
		msnbtBuildTeak(mp, opts, rng)
	case "resort":
		msnbtBuildResort(mp, opts, rng)
	case "cabana":
		msnbtBuildCabana(mp, opts, rng)
	default:
		return nil, msnbtResult{}, fmt.Errorf("gen mesh sunbed: unsupported style %q", opts.Style)
	}

	// Ground all geometry exactly to y = 0.
	minY := math.Inf(1)
	for _, sm := range mp.allSubmeshes() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range mp.allSubmeshes() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	teakMat := scenemodel.Material{
		Name:      "sunbed_teak",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.34, Z: 0.17, W: 1.0},
		Roughness: 0.58,
		Metallic:  0.0,
	}
	rattanMat := scenemodel.Material{
		Name:      "sunbed_rattan",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.12, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.0,
	}
	aluminumMat := scenemodel.Material{
		Name:      "sunbed_aluminum",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
		Roughness: 0.28,
		Metallic:  0.86,
	}
	rubberMat := scenemodel.Material{
		Name:      "sunbed_rubber",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	cushionMat := scenemodel.Material{
		Name:      "sunbed_cushion",
		BaseColor: math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.84, W: 1.0},
		Roughness: 0.85,
		Metallic:  0.0,
	}
	stripeMat := scenemodel.Material{
		Name:      "sunbed_stripe",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.56, Z: 0.64, W: 1.0},
		Roughness: 0.82,
		Metallic:  0.0,
	}
	towelMat := scenemodel.Material{
		Name:      "sunbed_towel",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.44, Z: 0.32, W: 1.0},
		Roughness: 0.90,
		Metallic:  0.0,
	}
	canopyMat := scenemodel.Material{
		Name:      "sunbed_canopy",
		BaseColor: math3d.Vec4{X: 0.95, Y: 0.93, Z: 0.88, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	glassMat := scenemodel.Material{
		Name:               "sunbed_glass",
		BaseColor:          math3d.Vec4{X: 0.84, Y: 0.93, Z: 0.96, W: 0.34},
		Roughness:          0.06,
		Metallic:           0.04,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.04,
		AlphaMode:          render3d.AlphaBlend,
	}
	drinkMat := scenemodel.Material{
		Name:      "sunbed_drink",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.18, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.0,
	}

	entries := []struct {
		sm  *msnbtSubmesh
		mat scenemodel.Material
	}{
		{mp.teak, teakMat},
		{mp.rattan, rattanMat},
		{mp.aluminum, aluminumMat},
		{mp.rubber, rubberMat},
		{mp.cushion, cushionMat},
		{mp.stripe, stripeMat},
		{mp.towel, towelMat},
		{mp.canopy, canopyMat},
		{mp.glass, glassMat},
		{mp.drink, drinkMat},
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
	objName := "sunbed_" + opts.Style
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, msnbtResult{}, fmt.Errorf("gen mesh sunbed: build scene graph: %w", err)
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

	rep := msnbtResult{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Recline:   opts.Recline,
		Towel:     opts.Towel,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msnbtCleanVec3(bMin),
		BoundsMax: msnbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func msnbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsunbed-*.tmp")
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

func msnbtWriteGLB(outPath string, opts msnbtOptions) (msnbtResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return msnbtResult{}, errors.New("gen mesh sunbed: output path is required")
	}
	built, rep, err := msnbtBuildScene(opts)
	if err != nil {
		return msnbtResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msnbtResult{}, fmt.Errorf("gen mesh sunbed: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msnbtResult{}, fmt.Errorf("gen mesh sunbed: mkdir: %w", err)
	}
	if err := msnbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return msnbtResult{}, fmt.Errorf("gen mesh sunbed: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
